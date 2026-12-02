#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-101
"""Owned actual direct MX/TCP25 delivery, with opportunistic TLS and plaintext.

Uses the frozen T098 r1 official Core/CAS/Secret/lease primitives unchanged.
Only a private guest bridge SMTP listener receives DATA. A temporary resolver
inside the exact owned DMS answers the one controlled.invalid fixture domain;
all other DNS queries go to that container's original Docker resolver. No
public DNS, host resolver, firewall, production timer or external recipient is
changed. A changed container or resolver preimage defers cleanup to its owner.
"""
import argparse
import base64
import copy
import hashlib
import importlib.util
import ipaddress
import json
import os
from pathlib import Path
import re
import signal
import stat
import subprocess
import sys
import time


OUTBOUND_HELPER = '18c68392a7e6a06165e6dd85963d65e575fe4524289db95a08b05edc73e5508b'


RESOLVER = r'''
import base64,json,os,stat,sys
from pathlib import Path
j=json.load(sys.stdin);p=Path('/etc/resolv.conf')
fd=os.open(p,os.O_RDWR|os.O_NOFOLLOW)
try:
 def observe():
  info=os.fstat(fd);link=os.lstat(p)
  assert stat.S_ISREG(info.st_mode) and info.st_nlink==1
  assert (info.st_dev,info.st_ino)==(link.st_dev,link.st_ino)
  assert info.st_uid==0 and info.st_mode&0o022==0
  os.lseek(fd,0,os.SEEK_SET);raw=os.read(fd,65537);assert len(raw)<=65536
  return {'device':info.st_dev,'inode':info.st_ino,'uid':info.st_uid,'gid':info.st_gid,
          'mode':stat.S_IMODE(info.st_mode),'bytes':base64.b64encode(raw).decode()}
 before=observe()
 if j['operation']=='observe':print(json.dumps(before))
 else:
  assert j['operation'] in ['install','restore']
  assert before==j['expected'],'resolver differs from the last exact owned preimage'
  raw=base64.b64decode(j['replacement'],validate=True);assert len(raw)<=65536
  os.lseek(fd,0,os.SEEK_SET)
  view=memoryview(raw)
  while view:
   count=os.write(fd,view);assert count>0;view=view[count:]
  os.ftruncate(fd,len(raw));os.fsync(fd)
  after=observe();wanted=dict(before,bytes=j['replacement']);assert after==wanted
  print(json.dumps(after))
finally:os.close(fd)
'''


DNS = r'''
import hashlib,ipaddress,json,os,re,signal,socket,struct,sys,threading,time
from pathlib import Path
j=json.load(sys.stdin);root=Path(j['root'])
assert re.fullmatch(r'/run/anas-t101-[a-f0-9]{24}',str(root)) and not root.exists()
assert j['domain']=='controlled.invalid' and re.fullmatch(r'mx-t101-[a-f0-9]{24}\.controlled\.invalid',j['mx'])
assert ipaddress.ip_address(j['address']).is_private and not ipaddress.ip_address(j['address']).is_loopback
assert j['original_dns']=='127.0.0.11'
os.umask(0o077);root.mkdir(mode=0o700);done=threading.Event();lock=threading.Lock();threads=[]
def identity():
 p=Path('/proc')/str(os.getpid())
 return {'pid':os.getpid(),'starttime':p.joinpath('stat').read_text().rsplit(')',1)[1].split()[19],
         'exe':os.readlink(p/'exe'),'cmdline_sha256':hashlib.sha256((p/'cmdline').read_bytes()).hexdigest()}
def record(value):
 with lock:
  with (root/'events.jsonl').open('a') as f:f.write(json.dumps(value)+'\n');f.flush();os.fsync(f.fileno())
def question(data):
 assert 12<=len(data)<=65535 and struct.unpack('!H',data[4:6])[0]==1 and not data[2]&0x80
 labels=[];offset=12
 while True:
  count=data[offset];offset+=1
  if not count:break
  assert count<=63 and offset+count<=len(data);labels.append(data[offset:offset+count].decode('ascii'));offset+=count
 assert offset+4<=len(data)
 kind,cls=struct.unpack('!HH',data[offset:offset+4]);assert cls==1
 return '.'.join(labels).lower(),kind,offset+4
def encode(name):return b''.join(bytes([len(p)])+p.encode('ascii') for p in name.split('.'))+b'\x00'
def answer(data):
 name,kind,end=question(data)
 if name==j['domain'] or name.endswith('.'+j['domain']):
  answers=[];rcode=0
  if name==j['domain'] and kind==15:
   value=struct.pack('!H',10)+encode(j['mx']);answers.append(b'\xc0\x0c'+struct.pack('!HHIH',15,1,0,len(value))+value)
  elif name==j['mx'] and kind==1:
   value=socket.inet_aton(j['address']);answers.append(b'\xc0\x0c'+struct.pack('!HHIH',1,1,0,4)+value)
  elif name not in [j['domain'],j['mx']]:rcode=3
  flags=0x8480|(struct.unpack('!H',data[2:4])[0]&0x0100)|rcode
  result=data[:2]+struct.pack('!HHHHH',flags,1,len(answers),0,0)+data[12:end]+b''.join(answers)
  record({'event':'controlled-query','name':name,'type':kind,'answers':len(answers),'rcode':rcode})
  return result
 # Preserve the original Docker DNS behavior for all actual application names.
 with socket.socket(socket.AF_INET,socket.SOCK_DGRAM) as upstream:
  upstream.settimeout(4);upstream.connect((j['original_dns'],53));upstream.send(data)
  result=upstream.recv(65535);assert result[:2]==data[:2];return result
def udp_loop(listener):
 while not done.is_set():
  try:data,peer=listener.recvfrom(65535)
  except socket.timeout:continue
  except OSError:return
  try:listener.sendto(answer(data),peer)
  except Exception as error:record({'event':'query-error','error_type':type(error).__name__})
def exact(stream,size):
 data=b''
 while len(data)<size:
  part=stream.recv(size-len(data));assert part;data+=part
 return data
def tcp_session(conn):
 try:
  conn.settimeout(5);size=struct.unpack('!H',exact(conn,2))[0];assert size<=65535
  result=answer(exact(conn,size));conn.sendall(struct.pack('!H',len(result))+result)
 except Exception as error:record({'event':'query-error','error_type':type(error).__name__})
 finally:conn.close()
def tcp_loop(listener):
 while not done.is_set():
  try:conn,_=listener.accept()
  except socket.timeout:continue
  except OSError:return
  thread=threading.Thread(target=tcp_session,args=(conn,),daemon=True);thread.start();threads.append(thread)
sockets=[]
for kind,target in [(socket.SOCK_DGRAM,udp_loop),(socket.SOCK_STREAM,tcp_loop)]:
 listener=socket.socket(socket.AF_INET,kind);listener.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1)
 listener.bind(('127.0.0.53',53));listener.settimeout(.5)
 if kind==socket.SOCK_STREAM:listener.listen(8)
 sockets.append(listener);thread=threading.Thread(target=target,args=(listener,),daemon=True);thread.start()
with (root/'ready.tmp').open('x') as f:json.dump(identity(),f);f.flush();os.fsync(f.fileno())
os.rename(root/'ready.tmp',root/'ready.json')
signal.signal(signal.SIGTERM,lambda *_:done.set());signal.signal(signal.SIGINT,lambda *_:done.set())
while not done.wait(.2):pass
for listener in sockets:listener.close()
for thread in threads:thread.join(timeout=1)
'''


SMTP = r'''
import email,email.policy,hashlib,ipaddress,json,os,re,signal,socket,ssl,sys,threading
from pathlib import Path
j=json.load(sys.stdin);root=Path(j['root']);os.umask(0o077)
assert root.is_absolute() and root.is_dir() and root.resolve()==root
assert ipaddress.ip_address(j['ip']).is_private and not ipaddress.ip_address(j['ip']).is_loopback
assert ipaddress.ip_address(j['client']).is_private
assert re.fullmatch(r'[a-z0-9._+-]+@nan\.hlong\.wang',j['sender'])
assert re.fullmatch(r't098-[a-f0-9]{24}@controlled\.invalid',j['recipient'])
ctx=ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER);ctx.minimum_version=ssl.TLSVersion.TLSv1_2
ctx.load_cert_chain(j['cert'],j['key']);done=threading.Event();lock=threading.Lock();threads=[];count=0
def identity():
 p=Path('/proc')/str(os.getpid())
 return {'pid':os.getpid(),'starttime':p.joinpath('stat').read_text().rsplit(')',1)[1].split()[19],
         'exe':os.readlink(p/'exe'),'cmdline_sha256':hashlib.sha256((p/'cmdline').read_bytes()).hexdigest()}
def record(row):
 with lock:
  with (root/'events.jsonl').open('a') as f:f.write(json.dumps(row)+'\n');f.flush();os.fsync(f.fileno())
def session(conn,peer):
 global count
 secure=False;sender=None;recipient=None
 try:
  assert peer[0]==j['client'],'unowned SMTP source'
  conn.settimeout(20);stream=conn.makefile('rb')
  def send(value):conn.sendall(value.encode()+b'\r\n')
  send('220 owned direct MX')
  while not done.is_set():
   raw=stream.readline(65537);assert raw and len(raw)<=65536
   line=raw.rstrip(b'\r\n').decode('ascii')
   if line.startswith(('EHLO ','HELO ')):
    send('250-owned-direct\r\n250 STARTTLS' if j['offer_tls'] and not secure else '250 owned-direct')
   elif line=='STARTTLS' and j['offer_tls'] and not secure:
    send('220 begin TLS');stream.close();conn=ctx.wrap_socket(conn,server_side=True);stream=conn.makefile('rb');secure=True
   elif line.startswith('AUTH'):
    record({'event':'unexpected-authentication'});send('503 no upstream credentials for direct mode');return
   elif line.startswith('MAIL FROM:'):
    sender=line.removeprefix('MAIL FROM:').split(' ',1)[0];assert sender=='<'+j['sender']+'>';send('250 sender')
   elif line.startswith('RCPT TO:'):
    recipient=line.removeprefix('RCPT TO:').split(' ',1)[0]
    assert recipient=='<'+j['recipient']+'>';send('250 recipient')
   elif line=='DATA' and sender and recipient:
    send('354 original');body=bytearray()
    while True:
     part=stream.readline(65537);assert part and len(part)<=65536
     if part==b'.\r\n':break
     if part.startswith(b'..'):part=part[1:]
     body.extend(part);assert len(body)<131072
    msg=email.message_from_bytes(body,policy=email.policy.default)
    assert msg['From']==j['sender'] and msg['To']==j['recipient'] and msg['Subject']=='ANAS T098 '+j['marker']
    assert msg['Message-ID']=='<t098-'+j['marker']+'@nan.hlong.wang>'
    assert msg.get_body(preferencelist=('plain',)).get_content().strip()=='Controlled outbound '+j['marker']
    assert secure==j['offer_tls']
    with lock:
     count+=1;number=count
     with (root/('accepted-'+str(number)+'.eml')).open('xb') as f:f.write(body);f.flush();os.fsync(f.fileno())
    record({'event':'accepted','number':number,'sender_exact':True,'recipient_exact':True,'body_exact':True,
            'tcp_port':conn.getsockname()[1],'tls':conn.version() if secure else None,'smtp_auth_used':False})
    send('250 2.0.0 owned direct received');sender=None;recipient=None
   elif line=='RSET':sender=None;recipient=None;send('250 reset')
   elif line=='NOOP':send('250 ok')
   elif line=='QUIT':send('221 bye');return
   else:send('503 unsupported owned fixture transaction')
 except Exception as error:record({'event':'session-error','error_type':type(error).__name__})
 finally:
  try:conn.close()
  except Exception:pass
listener=socket.socket();listener.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1)
listener.bind((j['ip'],25));listener.listen(8);listener.settimeout(.5)
with (root/'ready.tmp').open('x') as f:json.dump(identity(),f);f.flush();os.fsync(f.fileno())
os.rename(root/'ready.tmp',root/'ready.json')
signal.signal(signal.SIGTERM,lambda *_:done.set());signal.signal(signal.SIGINT,lambda *_:done.set())
while not done.is_set():
 try:conn,peer=listener.accept()
 except socket.timeout:continue
 except OSError:break
 thread=threading.Thread(target=session,args=(conn,peer),daemon=True);thread.start();threads.append(thread)
listener.close()
for thread in threads:thread.join(timeout=1)
'''


def build_runner(base):
    require = base.require
    put = base.put

    class Direct(base.Run):
        def __init__(self, args):
            super().__init__(args)
            self.resolver = None
            self.dns = None
            self.smtp = None
            self.summary.update(schema='anas.mail-direct-mx/v1', test_case='MAILMOD-T-101',
                                requirements=['MAILMOD-R-069'],
                                boundary='Actual normal Core direct default/domain configuration and private native MX/TCP25, opportunistic untrusted-peer TLS and plaintext. Public reachability, sender reputation and external delivery are not asserted.')

        def topology(self):
            row = self.dms()
            networks = [(name, value) for name, value in row['NetworkSettings']['Networks'].items()
                        if 'mailstore.nan.hlong.wang' in (value.get('Aliases') or [])]
            require(len(networks) == 1, 'native private mail network ambiguous')
            name, net = networks[0]
            details = json.loads(self.docker('owned-private-network', 'network', 'inspect', net['NetworkID']))
            require(len(details) == 1 and details[0]['Id'] == net['NetworkID'] and details[0]['Name'] == name
                    and details[0]['Driver'] == 'bridge', 'exact owned bridge network differs')
            network = details[0]
            require(row['Id'] in network['Containers'] and
                    all(value['Name'].startswith(self.f.prefix) for value in network['Containers'].values()),
                    'private mail bridge contains unowned containers')
            for value in [net['IPAddress'], net['Gateway']]:
                require(ipaddress.ip_address(value).is_private and not ipaddress.ip_address(value).is_loopback,
                        'bridge endpoint is not private')
            require(any(value.get('Gateway') == net['Gateway'] and
                        ipaddress.ip_address(net['IPAddress']) in ipaddress.ip_network(value['Subnet'])
                        for value in network['IPAM']['Config']), 'actual native address/gateway differs from owned network')
            _, raw = self.command('guest-owned-bridge-address', ['ip', '-json', 'address', 'show'])
            matches = [entry for entry in json.loads(raw) if any(
                address.get('local') == net['Gateway'] for address in entry.get('addr_info', []))]
            require(len(matches) == 1 and matches[0]['ifname'].startswith(('br-', 'docker')),
                    'SMTP listener address is not an actual owned Docker bridge gateway')
            return row, net

        def resolver_call(self, label, value):
            row = self.dms()
            if self.resolver:
                require(row['Id'] == self.resolver['container']['Id'] and
                        row['Image'] == self.resolver['container']['Image'],
                        'resolver container changed; owner inspection required')
            raw = self.docker(label, 'exec', '-i', row['Id'], 'python3', '-c', RESOLVER,
                              stdin=json.dumps(value).encode())
            return json.loads(raw)

        def start_worker(self, kind, argv, source, data, container=None):
            out = (self.secret/(kind+'-'+data['marker']+'.stdout')).open('xb')
            err = (self.secret/(kind+'-'+data['marker']+'.stderr')).open('xb')
            for stream in [out, err]: os.fchmod(stream.fileno(), 0o600)
            process = subprocess.Popen([*map(str, argv), source], stdin=subprocess.PIPE,
                                       stdout=out, stderr=err, env=self.env, start_new_session=True)
            worker = {'process': process, 'out': out, 'err': err, 'root': data['root'],
                      'container': container, 'identity': None, 'kind': kind}
            setattr(self, kind, worker)
            process.stdin.write(json.dumps(data).encode()); process.stdin.close()
            end = time.monotonic()+15
            while True:
                require(process.poll() is None, 'owned '+kind+' exited before listening')
                if container:
                    value = json.loads(self.docker(kind+'-ready', 'exec', '-i', container['Id'],
                        'python3', '-c', base.READ_PEER,
                        stdin=json.dumps({'root': data['root'], 'operation': 'ready'}).encode()))
                else:
                    path = Path(data['root'])/'ready.json'
                    value = base.private(path) if path.exists() else None
                if value:
                    worker['identity'] = value
                    if not container: require(value == self.process_identity(process.pid), 'host peer PID differs')
                    put(self.secret/(kind+'-'+data['marker']+'-identity.json'),
                        {'container_id': container['Id'] if container else None, 'identity': value})
                    return
                require(time.monotonic() < end, 'owned '+kind+' readiness deadline')
                time.sleep(.2)

        def start_direct_endpoints(self, marker, offer_tls):
            row, network = self.topology()
            before = self.resolver_call('native-resolver-preimage', {'operation': 'observe'})
            original = base64.b64decode(before['bytes'], validate=True)
            lines = original.decode('ascii').splitlines(keepends=True)
            nameservers = [line.split('#', 1)[0].split()[1:] for line in lines
                           if line.split('#', 1)[0].split()[:1] == ['nameserver']]
            require(nameservers == [['127.0.0.11']], 'native resolver is not the exact original Docker DNS')
            updated = ''.join('nameserver 127.0.0.53\n' if line.split('#', 1)[0].split()[:1] == ['nameserver']
                              else line for line in lines).encode('ascii')
            self.resolver = {'container': row, 'before': before,
                             'installed': dict(before, bytes=base64.b64encode(updated).decode()),
                             'attempted': False, 'marker': marker}
            put(self.secret/('resolver-'+marker+'-original.json'), self.resolver)
            smtp_root = self.secret/('direct-peer-'+marker); smtp_root.mkdir(mode=0o700)
            data = {'root': str(smtp_root), 'marker': marker, 'ip': network['Gateway'],
                    'client': network['IPAddress'], 'sender': self.state['credential']['default_address'],
                    'recipient': 't098-'+marker+'@controlled.invalid', 'offer_tls': offer_tls,
                    'cert': str(self.secret/'direct-peer-cert.pem'), 'key': str(self.secret/'direct-peer-key.pem')}
            self.start_worker('smtp', [sys.executable, '-u', '-c'], SMTP, data)
            dns_data = {'root': '/run/anas-t101-'+marker, 'marker': marker, 'domain': 'controlled.invalid',
                        'mx': 'mx-t101-'+marker+'.controlled.invalid', 'address': network['Gateway'],
                        'original_dns': '127.0.0.11'}
            self.start_worker('dns', [self.f.docker, 'exec', '-i', row['Id'], 'python3', '-u', '-c'],
                              DNS, dns_data, row)
            self.resolver['attempted'] = True
            actual = self.resolver_call('install-only-owned-container-resolver',
                {'operation': 'install', 'expected': before, 'replacement': self.resolver['installed']['bytes']})
            require(actual == self.resolver['installed'], 'owned resolver installation differs')
            put(self.secret/('resolver-'+marker+'-installed.json'), actual)
            return data, dns_data

        def worker_events(self, kind):
            worker = getattr(self, kind)
            if worker['container']:
                row = self.dms()
                require(row['Id'] == worker['container']['Id'], 'DNS container changed')
                return json.loads(self.docker(kind+'-events', 'exec', '-i', row['Id'], 'python3', '-c', base.READ_PEER,
                    stdin=json.dumps({'root': worker['root'], 'operation': 'events'}).encode()))
            path = Path(worker['root'])/'events.jsonl'
            return [json.loads(line) for line in path.read_text().splitlines()] if path.exists() else []

        def stop_worker(self, kind):
            worker = getattr(self, kind)
            if not worker: return
            process = worker['process']
            if process.poll() is None:
                require(worker['identity'] is not None, 'owned '+kind+' identity unavailable; owner inspection required')
                if worker['container']:
                    row = self.dms()
                    require(row['Id'] == worker['container']['Id'] and row['Image'] == worker['container']['Image'],
                            'DNS container changed before cleanup')
                    self.docker('stop-exact-owned-DNS-process', 'exec', '-i', row['Id'], 'python3', '-c', base.PEER_CONTROL,
                                stdin=json.dumps(worker['identity']).encode())
                else:
                    require(self.process_identity(process.pid) == worker['identity'], 'SMTP peer process identity changed')
                    os.killpg(process.pid, signal.SIGTERM)
                try: process.wait(timeout=15)
                except subprocess.TimeoutExpired:
                    self.summary['owner_inspection_required'] = True
                    raise base.GateError('exact owned '+kind+' did not stop; retained for owner inspection')
            worker['out'].close(); worker['err'].close()
            require(process.returncode == 0, 'owned '+kind+' stopped abnormally')
            setattr(self, kind, None)

        def close_direct_endpoints(self):
            if self.resolver:
                value = self.resolver
                current = self.resolver_call('resolver-pre-restore-read', {'operation': 'observe'})
                if current == value['before']:
                    pass
                else:
                    require(value['attempted'] and current == value['installed'],
                            'resolver changed outside this fixture; no blind reset, owner inspection required')
                    restored = self.resolver_call('restore-exact-original-container-resolver',
                        {'operation': 'restore', 'expected': value['installed'], 'replacement': value['before']['bytes']})
                    require(restored == value['before'], 'native resolver original bytes/owner/mode/inode not restored')
                put(self.secret/('resolver-'+value['marker']+'-restored.json'), value['before'])
                self.resolver = None
            # Restore the original resolver before stopping its exact temporary DNS server.
            self.stop_worker('dns')
            self.stop_worker('smtp')
            self.stop_peers()

        def map_value(self, marker, path, key, expected):
            code, raw = self.command(marker, [self.f.docker, 'exec', self.dms()['Id'], 'postmap', '-q', key,
                                             'texthash:/etc/postfix/'+path], timeout=30, check=False)
            stderr = (self.secret/(f'{self.counter:03d}-'+marker+'.stderr')).read_bytes()
            require(raw.decode().strip() == expected and not stderr and
                    (code == 0 if expected else code in [0, 1]), 'actual direct map differs or native query failed')

        def direct_readback(self, routing, override):
            row = self.dms()
            expected = {'relayhost': '', 'default_transport': 'anas_starttls:[mailstore.nan.hlong.wang]:2587' if override else 'anas_direct',
                        'relay_transport': 'anas_starttls:[mailstore.nan.hlong.wang]:2587' if override else 'anas_direct',
                        'smtp_tls_security_level': 'verify'}
            for key, value in expected.items():
                require(self.docker('direct-postconf-'+key, 'exec', row['Id'], 'postconf', '-h', key).decode().strip() == value,
                        'actual direct native setting differs: '+key)
            raw = self.docker('direct-service-overrides', 'exec', row['Id'], 'postconf', '-P').decode()
            values = {line.split('=', 1)[0].strip(): line.split('=', 1)[1].strip()
                      for line in raw.splitlines() if '=' in line}
            for key, value in {'smtp_tls_security_level': 'may', 'smtp_tls_wrappermode': 'no', 'smtp_sasl_auth_enable': 'no'}.items():
                require(values.get('anas_direct/unix/'+key) == value, 'direct service TLS/AUTH override differs')
            self.map_value('direct-domain-transport-map', 'anas-transport', '@nan.hlong.wang', 'anas_direct' if override else '')
            self.map_value('direct-domain-relay-map', 'anas-relayhost', '@nan.hlong.wang', '')
            self.map_value('direct-domain-credential-map', 'anas-sasl-password', '@nan.hlong.wang', '')
            path = base.canonical(self.f.workspace/'data/mail/mailstate/anas-outbound/public.json')
            # Preserve the exact bytes used by the unchanged full-object equality.
            # Direct Profile's four public zero fields are emitted by the product.
            actual_public = path.read_bytes()
            self.counter += 1
            evidence = self.secret/(f'actual-direct-public-{self.counter:03d}')
            with evidence.with_suffix('.bin').open('xb') as target:
                os.fchmod(target.fileno(), 0o600)
                target.write(actual_public)
            parsed_public = json.loads(actual_public)
            put(evidence.with_suffix('.json'), parsed_public)
            require(parsed_public == routing, 'persistent actual direct configuration differs')
            if not override:
                self.docker('direct-without-upstream-credential', 'exec', row['Id'], 'python3', '-c',
                            "from pathlib import Path; assert Path('/etc/postfix/anas-sasl-password').read_bytes()==b''")

        def direct_phase(self, override, offer_tls):
            self.admit(base.CASE_BUDGET_SECONDS)
            label = 'domain-plaintext' if override else 'default-opportunistic-tls'
            routing = {'default': 'relay_a' if override else 'direct_a',
                       'profiles': [{'id': 'direct_a', 'provider': 'direct', 'host': '', 'port': 0, 'tls': '', 'username': ''}],
                       'domains': {'nan.hlong.wang': 'direct_a'} if override else {}}
            mutation = {'operation': 'unset'}
            if override:
                routing['profiles'].append({'id': 'relay_a', 'provider': 'smtp', 'host': 'mailstore.nan.hlong.wang',
                    'port': 2587, 'tls': 'starttls', 'username': 't098-relay_a'})
                mutation = {'operation': 'set', 'value': json.dumps({'relay_a': self.passwords['relay_a']}, separators=(',', ':'))}
            document = copy.deepcopy(self.original['config'])
            document.setdefault('modules', {}).setdefault('mail', {}).setdefault('config', {})['outbound_routing'] = json.dumps(routing, separators=(',', ':'))
            self.save_config(document, mutation); self.apply(label); self.direct_readback(routing, override); self.refresh()
            marker = os.urandom(12).hex()
            if override: self.start_peers(marker)  # Observe any alternate default acceptance or recorded failure.
            peer, dns = self.start_direct_endpoints(marker, offer_tls)
            raw = self.docker('actual-direct-OAuth-submission', 'exec', '-i', '--user', '65532:65532', self.dms()['Id'],
                              'python3', '-c', base.SUBMIT, stdin=json.dumps({'credential': self.state['credential'],
                              'transport': self.state['transport'], 'marker': marker, 'recipient': peer['recipient']}).encode(), timeout=45)
            require(json.loads(raw) == {'verified_submission_TLS': True, 'actual_OAuth_AUTH': True, 'accepted_DATA': True},
                    'native direct client submission failed')
            end = time.monotonic()+60
            while True:
                events = self.worker_events('smtp')
                require(not any(row['event'] in ['session-error', 'unexpected-authentication'] for row in events),
                        'owned direct peer saw a protocol/TLS/authentication failure')
                accepted = [row for row in events if row['event'] == 'accepted']
                if accepted:
                    require(len(accepted) == 1 and accepted[0]['tcp_port'] == 25 and accepted[0]['body_exact']
                            and accepted[0]['sender_exact'] and accepted[0]['recipient_exact']
                            and bool(accepted[0]['tls']) == offer_tls and not accepted[0]['smtp_auth_used'],
                            'actual direct delivery mode/body/envelope differs or duplicate received')
                    break
                require(time.monotonic() < end, 'native direct MX message was not received at the owned TCP25 peer')
                time.sleep(.5)
            self.queue_empty(wait=15)
            queries = self.worker_events('dns')
            require(not any(row['event'] == 'query-error' for row in queries), 'owned resolver observed an error')
            require(any(row.get('name') == 'controlled.invalid' and row.get('type') == 15 and row.get('answers') == 1 for row in queries)
                    and any(row.get('name') == dns['mx'] and row.get('type') == 1 and row.get('answers') == 1 for row in queries),
                    'actual native route did not resolve the controlled MX and address')
            if override: require(not self.peer_events(), 'alternate default relay recorded message acceptance or a failure during direct delivery')
            require(len([row for row in self.worker_events('smtp') if row['event'] == 'accepted']) == 1,
                    'direct message delivered more than once')
            self.close_direct_endpoints()
            self.summary['checks'][label] = {'normal_protected_configuration_and_Core_apply': True,
                'actual_domain_MX_and_host_A_queries': True, 'actual_TCP25': True, 'actual_OAuth_submission': True,
                'upstream_AUTH_not_used': True, 'opportunistic_TLS': offer_tls,
                'fresh_untrusted_wrong_hostname_certificate_accepted_only_by_direct_may_transport': offer_tls,
                'plaintext_when_STARTTLS_not_advertised': not offer_tls,
                'alternate_default_no_message_acceptance_or_failure_recorded': override,
                'exact_body_and_envelope': True, 'accepted_count': 1, 'queue_empty': True,
                'container_resolver_exactly_restored': True, 'host_resolver_and_public_DNS_unchanged': True}

        def execute(self):
            failure = None; began = time.monotonic()
            try:
                self.admit(2*base.CASE_BUDGET_SECONDS+base.NATIVE_CAPTURE_PHASES*base.NATIVE_CAPTURE_BUDGET_SECONDS
                           +base.NATIVE_SERVING_PAIR_PHASES*base.NATIVE_SERVING_PAIR_EXTRA_SECONDS); self.healthy(); self.queue_empty(); self.start_daemon()
                self.original, etag = self.read_config()
                field = next(value for value in self.original['fields'] if value['path'] == 'mail.outbound_passwords')
                self.original_secret_state = field['sensitive_state']
                if self.original_secret_state == 'set':
                    self.original_secret = self.core('direct-original-managed-input', 'config', 'secret', 'get',
                        'MAIL_OUTBOUND_PASSWORDS', '-w', self.f.workspace, '--json')['value']
                self.last_owned_config = copy.deepcopy(self.original['config']); self.last_owned_etag = etag
                self.last_owned_secret_state = self.original_secret_state; self.last_owned_secret_value = self.original_secret
                put(self.secret/'direct-original-config.json', self.original)
                self.command('owned-direct-self-signed-peer-certificate', ['openssl', 'req', '-x509', '-newkey', 'rsa:2048',
                    '-nodes', '-days', '1', '-subj', '/CN=owned-t101.invalid', '-addext', 'subjectAltName=DNS:owned-t101.invalid',
                    '-keyout', self.secret/'direct-peer-key.pem', '-out', self.secret/'direct-peer-cert.pem'], timeout=30)
                for path in [self.secret/'direct-peer-key.pem', self.secret/'direct-peer-cert.pem']:
                    require(path.is_file() and not path.is_symlink() and path.stat().st_nlink == 1 and
                            stat.S_IMODE(path.stat().st_mode) == 0o600, 'owned certificate/key is not private')
                self.direct_phase(False, True); self.direct_phase(True, False)
                self.summary['passed'] = True
            except BaseException as error:
                failure = error
                self.summary['failure'] = str(error) if isinstance(error, (base.GateError, self.h.GateError)) else type(error).__name__
            finally:
                self.cleaning = True
                try:
                    self.close_direct_endpoints()
                    if self.indeterminate:
                        self.summary.update(transaction_cleanup_deferred_to_owner=True, owner_inspection_required=True)
                    elif self.changed and self.original:
                        self.queue_empty(wait=15)
                        mutation = {'operation': 'unset'} if self.original_secret_state == 'unset' else {'operation': 'set', 'value': self.original_secret}
                        self.save_config(self.original['config'], mutation); self.apply('restore-original-after-direct')
                        restored, _ = self.read_config()
                        require(restored['config'] == self.original['config'], 'original public document not restored')
                        field = next(value for value in restored['fields'] if value['path'] == 'mail.outbound_passwords')
                        require(field['sensitive_state'] == self.original_secret_state, 'original Secret state not restored')
                        if self.original_secret_state == 'set':
                            value = self.core('direct-restored-managed-input', 'config', 'secret', 'get',
                                'MAIL_OUTBOUND_PASSWORDS', '-w', self.f.workspace, '--json')['value']
                            require(value == self.original_secret, 'original Secret bytes not restored')
                        self.healthy(); self.queue_empty()
                        self.summary['checks']['original_public_config_and_exact_Secret_restored_healthy'] = True
                except BaseException as error:
                    failure = failure or error; self.summary['owner_inspection_required'] = True
                    self.summary['cleanup_failure'] = str(error) if isinstance(error, (base.GateError, self.h.GateError)) else type(error).__name__
                    self.summary['resolver_or_peer_may_remain_for_exact_owner_inspection'] = bool(self.resolver or self.dns or self.smtp)
                try: self.stop_daemon()
                except BaseException as error:
                    failure = failure or error; self.summary['owner_inspection_required'] = True
                    self.summary['daemon_cleanup_failure'] = type(error).__name__
                if failure: self.summary['passed'] = False
                self.summary['elapsed_seconds'] = round(time.monotonic()-began, 3)
                self.summary['credential_values_or_hashes_emitted'] = False
                self.state['schema'] = 'anas.mail-protocol-state/v1'
                put(self.secret/'current-state.json', self.state); put(self.a.output/'summary.json', self.summary)
            print(json.dumps(self.summary), flush=True)
            return 0 if self.summary['passed'] else 1
    return Direct


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ['fixture', 'state', 'output', 'helper', 'anasd', 'outbound-helper']:
        parser.add_argument('--'+name, type=Path, required=True)
    parser.add_argument('--fixture-sha256', required=True)
    parser.add_argument('--expected-vm-id', required=True)
    parser.add_argument('--hard-deadline-utc', required=True)
    args = parser.parse_args()
    path = args.outbound_helper
    assert path.is_absolute() and path.resolve() == path and path.is_file() and not path.is_symlink()
    assert re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}', args.expected_vm_id)
    inputs = Path('/opt/anas-mail-formal-'+args.expected_vm_id.removeprefix('anas-mail-lab-'))
    assert path.is_relative_to(inputs)
    assert all(not entry.is_symlink() for entry in [path, *path.parents])
    assert hashlib.sha256(path.read_bytes()).hexdigest() == OUTBOUND_HELPER
    spec = importlib.util.spec_from_file_location('t101_frozen_core_primitives', path)
    module = importlib.util.module_from_spec(spec); spec.loader.exec_module(module)
    return build_runner(module)(args).execute()


if __name__ == '__main__':
    raise SystemExit(main())
