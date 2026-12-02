#!/usr/bin/env python3
# TEST_CASES: GPPOC-T-001, GPPOC-T-002, GPPOC-T-003, GPPOC-T-004
"""Run Gopeed in unprivileged mount/PID/network namespaces; Docker is read-only.

Reuses the existing experiment's HTTP client/byte-check helpers. No Docker
deployment, exec, restart, pull, or cleanup operation is used by this driver.
"""
import argparse
import base64
import fcntl
import hashlib
import http.client
import importlib.util
import json
import os
from pathlib import Path
import secrets
import signal
import socket
import ssl
import subprocess
import time
import urllib.parse
import zipfile

spec=importlib.util.spec_from_file_location('gopeed_helpers',Path(__file__).with_name('server-gopeed-isolation-poc.py'))
base=importlib.util.module_from_spec(spec)
spec.loader.exec_module(base)
private,digest,bencode=base.private,base.digest,base.bencode


class Suite(base.Suite):
    def __init__(self,args):
        self.args=args
        self.root=Path(args.workspace).resolve()
        if self.root.parent!=Path.home() or not self.root.name.startswith('anas-gopeed-process-test-'):
            raise RuntimeError('owned home-directory process test workspace required')
        self.ev=self.root/'evidence';self.ev.mkdir(mode=0o700,exist_ok=True)
        self.report={'status':'running','checks':{},'observations':{},'scope':'unprivileged process isolation; Docker read-only; synthetic users','started':time.time()}
        self.secret=json.loads((self.root/'secrets.json').read_text()) if (self.root/'secrets.json').exists() else {}
        self.processes=json.loads((self.root/'processes.json').read_text()) if (self.root/'processes.json').exists() else {}
        self.nginx=self.root/'tools/usr/sbin/nginx'
        self.bwrap=self.root/'tools/usr/bin/bwrap'

    def docker_snapshot(self):
        # Only these two read-only Docker commands are permitted in this driver.
        ids=self.cmd(['docker','ps','-aq']).stdout.decode().split()
        rows=json.loads(self.cmd(['docker','inspect',*ids]).stdout) if ids else []
        return sorted([{'id':x['Id'],'name':x['Name'],'image':x['Image'],'started':x['State']['StartedAt'],'restarts':x['RestartCount']} for x in rows],key=lambda x:x['id'])

    @staticmethod
    def birth(pid):
        return Path(f'/proc/{pid}/stat').read_text().rsplit(')',1)[1].split()[19]

    def spawn(self,name,argv,pass_fds=()):
        log=open(self.ev/(name+'.log'),'ab',buffering=0)
        proc=subprocess.Popen(list(map(str,argv)),stdout=log,stderr=log,stdin=subprocess.DEVNULL,start_new_session=True,pass_fds=pass_fds)
        self.processes[name]={'pid':proc.pid,'birth':self.birth(proc.pid)}
        private(self.root/'processes.json',json.dumps(self.processes,indent=2))
        log.close()
        return proc

    def native(self,who,code):
        info=json.loads((self.root/who/'ns-info.json').read_text())
        pid=info['child-pid']
        # Bubblewrap's network/mount namespace belongs to its outer user
        # namespace. Enter that owner first, then the inner application user.
        netfd=os.open(f'/proc/{pid}/ns/net',os.O_RDONLY)
        owner=fcntl.ioctl(netfd,0xb701)  # NS_GET_USERNS from linux/nsfs.h
        try:
            argv=['nsenter',f'--user=/proc/self/fd/{owner}','--preserve-credentials',
                  f'--mount=/proc/{pid}/ns/mnt',f'--net=/proc/{pid}/ns/net',f'--pid=/proc/{pid}/ns/pid',
                  '--','nsenter','--user=/proc/1/ns/user','--preserve-credentials','--','python3','-']
            result=subprocess.run(argv,input=code.encode(),capture_output=True,pass_fds=(owner,),timeout=20)
            if result.returncode:raise RuntimeError('namespace probe failed: '+result.stderr.decode())
            return json.loads(result.stdout)
        finally:os.close(owner);os.close(netfd)

    def request(self,who,path,method='GET',body=None,auth='own',timeout=20,port_owner=None):
        owner=port_owner or who
        c=http.client.HTTPSConnection('127.0.0.1',28481+(owner=='bob'),context=ssl.create_default_context(cafile=str(self.root/'source/ca.crt')),timeout=timeout)
        h={}
        if auth!='none':
            login=who if auth=='own' else auth
            h['Authorization']='Basic '+base64.b64encode((login+':'+self.secret[login]['password']).encode()).decode()
        if body is not None:h['Content-Type']='application/json';body=json.dumps(body).encode()
        try:
            c.request(method,path,body,h);r=c.getresponse();return r.status,r.read()
        finally:c.close()

    def prepare(self):
        if self.processes:raise RuntimeError('fresh process workspace required')
        for port in [28481,28482]:
            with socket.socket() as s:s.bind(('127.0.0.1',port))
        before=self.docker_snapshot();private(self.ev/'docker-before.json',json.dumps(before,indent=2))
        assert digest((self.root/'inputs/gopeed.zip').read_bytes())=='52444c86ffb5152c89d1c3a3b074285c4ef6dd3dabc9d4ae097cc703e0fa3e15'
        binary=self.root/'inputs/gopeed-web-v1.9.3-linux-amd64/gopeed'
        if not binary.is_file():zipfile.ZipFile(self.root/'inputs/gopeed.zip').extractall(self.root/'inputs')
        assert digest(binary.read_bytes())=='8a581d66d1420f9cd188a0cfe1324e26bbaf3270aa251e08158deb685066f208'
        binary.chmod(0o755)
        (self.root/'inputs/source').chmod(0o755)
        for n in ['source','proxy','alice','bob']:(self.root/n).mkdir(mode=0o700)
        src=self.root/'source';expected={}
        for name in ['alice-http.bin','bob-http.bin','alice-https.bin','bob-https.bin','torrent.bin','magnet.bin']:
            data=hashlib.sha256(name.encode()).digest()*16384;private(src/name,data);expected[name]=digest(data)
            if name in ['torrent.bin','magnet.bin']:
                info=self.info_dict(data,name);private(src/(name+'.info'),bencode(info));private(src/(name+'.torrent'),bencode({'announce':'http://source:8080/announce','info':info}))
        private(self.ev/'expected.json',json.dumps(expected,indent=2))
        self.cmd(['openssl','req','-x509','-newkey','rsa:2048','-nodes','-days','2','-subj','/CN=Gopeed process test',
                  '-addext','subjectAltName=DNS:source,IP:127.0.0.1','-addext','basicConstraints=critical,CA:TRUE',
                  '-keyout',src/'server.key','-out',src/'ca.crt'])
        (src/'server.key').chmod(0o600)
        self.secret={w:{'password':secrets.token_urlsafe(24),'token':secrets.token_hex(32)} for w in ['alice','bob']}
        private(self.root/'secrets.json',json.dumps(self.secret))
        servers=[]
        for i,who in enumerate(['alice','bob']):
            home=self.root/who
            for n in ['state','downloads','ipc']:(home/n).mkdir(mode=0o700)
            private(home/'hosts','127.0.0.1 localhost source\n')
            private(home/'config.json',json.dumps({'address':'127.0.0.1','port':9999,'username':who,'password':self.secret[who]['password'],
                    'apiToken':self.secret[who]['token'],'storageDir':'/state','whiteDownloadDirs':['/downloads'],
                    'downloadConfig':{'downloadDir':'/downloads','maxRunning':3,'autoTorrent':{'enable':False}}}))
            hashed=self.cmd(['openssl','passwd','-apr1','-stdin'],(self.secret[who]['password']+'\n').encode()).stdout.decode().strip()
            private(self.root/'proxy'/(who+'.htpasswd'),who+':'+hashed+'\n')
            args=[self.bwrap,'--unshare-user','--uid','1000','--gid','1000','--unshare-pid','--unshare-net','--unshare-ipc','--unshare-uts','--hostname','gopeed-'+who,
                  '--ro-bind','/usr','/usr','--ro-bind','/bin','/bin','--ro-bind','/lib','/lib','--ro-bind','/lib64','/lib64','--proc','/proc','--dev','/dev','--tmpfs','/tmp',
                  '--dir','/etc','--ro-bind',home/'hosts','/etc/hosts','--ro-bind',binary,'/gopeed','--ro-bind',self.root/'inputs/source','/source',
                  '--ro-bind',src,'/fixture','--ro-bind',home/'config.json','/config.json','--bind',home/'state','/state','--bind',home/'downloads','/downloads',
                  '--bind',home/'ipc','/ipc','--setenv','SSL_CERT_FILE','/fixture/ca.crt','--setenv','POC_SEED_IP','127.0.0.1','--setenv','POC_RELAY_SOCKET','/ipc/api.sock',
                  '--setenv','HOME','/state','--chdir','/state','--remount-ro','/']
            with open(home/'ns-info.json','wb') as info:
                args+=['--info-fd',str(info.fileno()),'/bin/sh','-c','/source /fixture & /gopeed -c /config.json & wait']
                self.spawn(who,args,(info.fileno(),))
            servers.append(f'''server {{ listen 127.0.0.1:{28481+i} ssl; ssl_certificate {src}/ca.crt; ssl_certificate_key {src}/server.key;
                auth_basic "Isolated Gopeed"; auth_basic_user_file {self.root}/proxy/{who}.htpasswd;
                location / {{ proxy_pass http://unix:{home}/ipc/api.sock:; proxy_set_header Authorization "";
                proxy_set_header X-Api-Token "{self.secret[who]['token']}"; }} }}''')
        cfg=f'pid {self.root}/proxy/nginx.pid; error_log {self.ev}/nginx.log warn; events {{}} http {{ access_log off; client_body_temp_path {self.root}/proxy/body; proxy_temp_path {self.root}/proxy/temp; fastcgi_temp_path {self.root}/proxy/fastcgi; uwsgi_temp_path {self.root}/proxy/uwsgi; scgi_temp_path {self.root}/proxy/scgi; '+''.join(servers)+' }'
        private(self.root/'proxy/nginx.conf',cfg)
        self.spawn('proxy',[self.nginx,'-p',self.root/'proxy','-c',self.root/'proxy/nginx.conf','-g','daemon off;'])
        self.report['artifact']={'gopeed_zip_sha256':digest((self.root/'inputs/gopeed.zip').read_bytes()),'gopeed_binary_sha256':digest(binary.read_bytes()),
                                 'source_binary_sha256':digest((self.root/'inputs/source').read_bytes()),'test_script_sha256':digest(Path(__file__).read_bytes())}
        private(self.ev/'artifact.json',json.dumps(self.report['artifact'],indent=2));self.save()

    def run(self):
        self.report['artifact']=json.loads((self.ev/'artifact.json').read_text())
        expected=json.loads((self.ev/'expected.json').read_text());ids={}
        for _ in range(40):
            try:
                if all(self.api(w,'info')['data']['version']=='1.9.3' for w in ['alice','bob']):break
            except (OSError,AssertionError,KeyError):pass
            time.sleep(.5)
        else:raise AssertionError('process entries not ready')
        for who in ['alice','bob']:
            ids[who]={}
            for proto in ['http','https']:
                name=who+'-'+proto+'.bin';tid=self.create(who,f'{proto}://source:'+('8080' if proto=='http' else '8443')+'/'+name,'same-'+proto+'.bin')
                self.wait(who,tid,expected[name],'same-'+proto+'.bin');ids[who][proto]=tid
            invalid=self.api(who,'tasks','POST',{'req':{'url':'https://localhost:8443/'+who+'-https.bin'},'opts':{'path':'/downloads','name':'invalid-tls.bin'}})
            if invalid.get('code')==0:
                for _ in range(30):
                    if (self.api(who,'tasks/'+invalid['data']).get('data') or {}).get('status')=='error':break
                    time.sleep(.3)
                else:raise AssertionError('invalid certificate host accepted')
            assert not (self.root/who/'downloads/invalid-tls.bin').exists()
        self.mark('http_https_both_users')
        for who in ['alice','bob']:
            for kind in ['torrent','magnet']:
                name=kind+'.bin'
                if kind=='torrent':url='data:application/x-bittorrent;base64,'+base64.b64encode((self.root/'source'/(name+'.torrent')).read_bytes()).decode()
                else:url='magnet:?xt=urn:btih:'+hashlib.sha1((self.root/'source'/(name+'.info')).read_bytes()).hexdigest()+'&dn='+name+'&tr='+urllib.parse.quote('http://source:8080/announce',safe='')+'&x.pe=127.0.0.1:6881'
                tid=self.create(who,url,name);task=self.wait(who,tid,expected[name],name);assert task['protocol']=='bt';ids[who][kind]=tid
        self.mark('torrent_magnet_both_users')
        for who,other in [('alice','bob'),('bob','alice')]:
            own={t['id'] for t in self.api(who,'tasks')['data']};assert set(ids[who].values())<=own and own.isdisjoint(ids[other].values())
            assert self.request(who,'/api/v1/tasks',port_owner=other)[0]==401
            assert self.api(who,'tasks/'+ids[other]['http'])['code']!=0
            self.api(who,'tasks/'+ids[other]['http']+'/pause','PUT');self.api(who,'tasks/'+ids[other]['http'],'DELETE')
            assert self.api(other,'tasks/'+ids[other]['http'])['data']['status']=='done'
        self.mark('cross_user_task_access')
        namespace={}
        for who,other in [('alice','bob'),('bob','alice')]:
            info=json.loads((self.root/who/'ns-info.json').read_text());pid=info['child-pid']
            namespace[who]={n:os.readlink(f'/proc/{pid}/ns/{n}') for n in ['mnt','net','pid','user']}
            ownfile='/fs/tasks/'+ids[who]['http']+'/same-http.bin';otherfile='/fs/tasks/'+ids[other]['http']+'/same-http.bin'
            status,raw=self.request(who,ownfile);assert status==200 and digest(raw)==expected[who+'-http.bin']
            assert self.request(who,ownfile,auth='none')[0]==401 and self.request(who,otherfile,port_owner=other)[0]==401
            assert self.request(who,otherfile)[0]!=200
            for tail in ['../bob/downloads/same-http.bin','%2e%2e/%2e%2e/bob/downloads/same-http.bin']:
                assert digest(self.request(who,'/fs/tasks/'+ids[who]['http']+'/'+tail)[1])!=expected[other+'-http.bin']
            rejected=self.api(who,'tasks','POST',{'req':{'url':'http://source:8080/'+who+'-http.bin'},'opts':{'path':str(self.root/other/'downloads'),'name':'escape.bin'}})
            assert rejected['code']!=0
            probe=self.native(who,'''import os,json,urllib.request,hashlib
u="http://127.0.0.1:9999"+'''+repr(ownfile)+'''
b=urllib.request.urlopen(u).read()
print(json.dumps({"native_file_sha256":hashlib.sha256(b).hexdigest(),"uid":os.getuid(),"host_home_visible":os.path.exists("/home/whl"),"docker_socket_visible":os.path.exists("/var/run/docker.sock"),"other_path_visible":os.path.exists('''+repr(str(self.root/other))+'''),"stats":urllib.request.urlopen("http://source:8080/stats").read().decode()}))
''')
            assert probe['native_file_sha256']==expected[who+'-http.bin']
            assert probe['uid']==1000 and not probe['host_home_visible'] and not probe['docker_socket_visible'] and not probe['other_path_visible']
            stats=[{k:int(v) for k,v in (x.split('=') for x in line.split())} for line in probe['stats'].splitlines()]
            assert all(x['pieces']>0 for x in stats) and sum(x['metadata'] for x in stats)>=1
            self.report['observations'][who]=probe
            assert digest((self.root/other/'downloads/same-http.bin').read_bytes())==expected[other+'-http.bin']
        for n in ['mnt','net','pid','user']:assert namespace['alice'][n]!=namespace['bob'][n]
        self.report['observations']['namespaces']=namespace
        self.mark('file_paths_and_namespace_isolation')
        after=self.docker_snapshot();before=json.loads((self.ev/'docker-before.json').read_text());private(self.ev/'docker-after.json',json.dumps(after,indent=2))
        assert before==after,'existing Docker container baseline changed'
        self.mark('docker_containers_unchanged')
        private(self.ev/'task-ids.json',json.dumps(ids,indent=2));self.report['status']='passed';self.report['finished']=time.time();self.save()

    def cleanup(self):
        for name in ['proxy','alice','bob']:
            identity=self.processes.get(name)
            if not identity:continue
            pid=identity['pid']
            try:
                command=Path(f'/proc/{pid}/cmdline').read_bytes()
                if not command:continue
                assert self.birth(pid)==identity['birth'] and str(self.root).encode() in command,'process ownership mismatch'
                os.killpg(pid,signal.SIGTERM)
            except FileNotFoundError:pass
            except ProcessLookupError:pass
        time.sleep(1)
        for identity in self.processes.values():
            pid=identity['pid']
            if Path(f'/proc/{pid}/cmdline').exists() and Path(f'/proc/{pid}/cmdline').read_bytes():
                if self.birth(pid)==identity['birth']:os.killpg(pid,signal.SIGKILL)
        after=self.docker_snapshot();before=json.loads((self.ev/'docker-before.json').read_text());assert before==after
        result=json.loads((self.ev/'result.json').read_text());result['cleanup']='owned process groups stopped; Docker baseline unchanged';private(self.ev/'result.json',json.dumps(result,indent=2))


def main():
    p=argparse.ArgumentParser();p.add_argument('--workspace',required=True);p.add_argument('action',choices=['prepare','run','cleanup']);args=p.parse_args();suite=Suite(args)
    try:getattr(suite,args.action)()
    except Exception as e:suite.report['status']='failed';suite.report['error']=str(e);suite.save();raise


if __name__=='__main__':main()
