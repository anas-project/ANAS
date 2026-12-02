#!/usr/bin/env python3
# TEST_CASES: GPPOC-T-001, GPPOC-T-002, GPPOC-T-003, GPPOC-T-004
"""Fixed-artifact, two-instance Gopeed experiment; no production IAM changes.
TEST_CASES: GPPOC-T-001, GPPOC-T-002, GPPOC-T-003, GPPOC-T-004
"""
import argparse
import base64
import hashlib
import http.client
import json
import os
from pathlib import Path
import secrets
import shutil
import ssl
import subprocess
import sys
import time
import urllib.parse
import xml.etree.ElementTree as ET


def digest(data):
    return hashlib.sha256(data).hexdigest()


def private(path, data):
    path.write_bytes(data if isinstance(data, bytes) else data.encode())
    path.chmod(0o600)


def bencode(x):
    if isinstance(x, int):
        return b'i' + str(x).encode() + b'e'
    if isinstance(x, str):
        x = x.encode()
    if isinstance(x, bytes):
        return str(len(x)).encode() + b':' + x
    return b'd' + b''.join(bencode(k) + bencode(v) for k, v in sorted(x.items())) + b'e'


class Suite:
    def __init__(self, args):
        self.args = args
        self.root = Path(args.workspace).resolve()
        if not self.root.name.startswith('anas-gopeed-test-') or self.root.parent != Path.home():
            raise RuntimeError('explicit owned home-directory workspace required')
        self.ev = self.root / 'evidence'
        self.ev.mkdir(mode=0o700, exist_ok=True)
        docker_config = self.root / 'docker-config'
        docker_config.mkdir(mode=0o700, exist_ok=True)
        os.environ['DOCKER_CONFIG'] = str(docker_config)
        self.report = {'status': 'running', 'checks': {}, 'observations': {}, 'started': time.time(),
                       'scope': 'two independent Gopeed instances; synthetic identities, no ANAS IAM acceptance'}
        if args.action != 'prepare' and (self.ev/'result.json').exists():
            previous = json.loads((self.ev/'result.json').read_text())
            self.report['artifact'] = previous.get('artifact', {})
        self.project = 'anas_gpd_' + self.root.name.rsplit('-', 1)[-1]
        if not os.environ.get('DOCKER_HOST', '').startswith('unix:///run/anas-gopeed-test-'):
            raise RuntimeError('explicit dedicated test daemon required')
        guard = self.root / 'inputs/server-require-isolated-docker.sh'
        self.cmd(['sh', str(guard)])
        self.compose = ['docker', 'compose', '-p', self.project, '-f', str(self.root / 'compose.json')]
        self.secret = {}

    def cmd(self, argv, data=None, timeout=180, success=True):
        p = subprocess.run(list(map(str, argv)), input=data, capture_output=True, timeout=timeout)
        if success and p.returncode:
            raise RuntimeError('command failed: ' + str(argv[:3]) + ': ' + p.stderr.decode(errors='replace')[-1200:])
        return p

    def save(self):
        private(self.ev / 'result.json', json.dumps(self.report, indent=2))

    def mark(self, name, detail=True):
        self.report['checks'][name] = detail
        self.save()
        print('PASS ' + name, flush=True)

    def own_containers(self):
        ids = self.cmd(['docker', 'ps', '-aq', '--filter', 'label=com.docker.compose.project='+self.project]).stdout.split()
        if ids:
            rows = json.loads(self.cmd(['docker', 'inspect', *[x.decode() for x in ids]]).stdout)
            for row in rows:
                if row['Config']['Labels'].get('com.docker.compose.project.working_dir') != str(self.root):
                    raise RuntimeError('foreign Compose project refused')
        return ids

    def prepare(self):
        self.own_containers()
        if (self.root / 'compose.json').exists():
            raise RuntimeError('fresh workspace configuration required')
        for name in ['alice', 'bob', 'source', 'proxy', 'build']:
            (self.root / name).mkdir(mode=0o700)
        for who in ['alice', 'bob']:
            for name in ['state', 'downloads']:
                (self.root / who / name).mkdir(mode=0o700)
        self.secret = {who: {'password': secrets.token_urlsafe(24), 'token': secrets.token_hex(32)} for who in ['alice', 'bob']}
        private(self.root / 'secrets.json', json.dumps(self.secret))
        source = self.root / 'source'
        expected = {}
        for name in ['alice-http.bin', 'bob-http.bin', 'alice-https.bin', 'bob-https.bin', 'torrent.bin', 'magnet.bin']:
            data = (hashlib.sha256(name.encode()).digest() * 16384)[:524288]
            private(source / name, data)
            expected[name] = digest(data)
            if name in ['torrent.bin', 'magnet.bin']:
                info = bencode({'length': len(data), 'name': name, 'piece length': 16384,
                                'pieces': b''.join(hashlib.sha1(data[i:i+16384]).digest() for i in range(0, len(data), 16384)), 'private': 1})
                private(source / (name+'.info'), info)
                private(source / (name+'.torrent'), bencode({'announce': 'http://source:8080/announce', 'info': self.info_dict(data, name)}))
        private(self.ev / 'expected.json', json.dumps(expected, indent=2))
        self.cmd(['openssl', 'req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '2', '-subj', '/CN=Gopeed isolation fixture',
                  '-addext', 'subjectAltName=DNS:source,IP:10.253.73.2', '-addext', 'basicConstraints=critical,CA:TRUE',
                  '-keyout', source/'server.key', '-out', source/'ca.crt'])
        (source/'server.key').chmod(0o600)
        proxy_servers = []
        services = {}
        for index, who in enumerate(['alice', 'bob']):
            net = who + '_net'
            subnet = f'10.247.{74+index}'
            cfg = {'address':'0.0.0.0', 'port':9999, 'username':who, 'password':self.secret[who]['password'],
                   'apiToken':self.secret[who]['token'], 'storageDir':'/state', 'whiteDownloadDirs':['/downloads'],
                   'downloadConfig':{'downloadDir':'/downloads', 'maxRunning':3, 'autoTorrent':{'enable':False}}}
            private(self.root/who/'config.json', json.dumps(cfg))
            hashed = self.cmd(['openssl', 'passwd', '-apr1', '-stdin'], (self.secret[who]['password']+'\n').encode()).stdout.strip().decode()
            private(self.root/'proxy'/(who+'.htpasswd'), who+':'+hashed+'\n')
            (self.root/'proxy'/(who+'.htpasswd')).chmod(0o644)
            services[who] = {'image':'alpine:3.22.1', 'entrypoint':['/usr/local/bin/gopeed'], 'command':['-c','/config.json'], 'user':'1000:1000',
                             'read_only':True, 'cap_drop':['ALL'], 'security_opt':['no-new-privileges:true'],
                             'mem_limit':'320m', 'pids_limit':128, 'tmpfs':['/tmp:rw,nosuid,nodev,noexec,size=32m'],
                             'environment':{'SSL_CERT_FILE':'/fixture/ca.crt'},
                             'volumes':[f'./{who}/config.json:/config.json:ro', f'./{who}/state:/state',
                                        f'./{who}/downloads:/downloads', './source/ca.crt:/fixture/ca.crt:ro',
                                        './inputs/gopeed-web-v1.9.3-linux-amd64/gopeed:/usr/local/bin/gopeed:ro'],
                             'networks':{net:{'ipv4_address':subnet+'.21'}}}
            proxy_servers.append(f'''server {{ listen {19081+index} ssl; ssl_certificate /fixture/ca.crt; ssl_certificate_key /fixture/server.key;
                auth_basic "Gopeed isolated PoC"; auth_basic_user_file /auth/{who}.htpasswd;
                location / {{ proxy_pass http://{who}:9999; proxy_set_header Authorization "";
                  proxy_set_header X-Api-Token "{self.secret[who]['token']}"; proxy_read_timeout 30s;
                  proxy_set_header Host $host; }} }}''')
        private(self.root/'proxy/nginx.conf', 'events {}\nhttp { access_log off; '+ '\n'.join(proxy_servers) +' }\n')
        (self.root/'proxy').chmod(0o755)
        services['proxy'] = {'image':'nginx:alpine', 'entrypoint':['nginx','-g','daemon off;'],
                             'ports':['19081:19081','19082:19082'], 'mem_limit':'96m',
                             'volumes':['./proxy/nginx.conf:/etc/nginx/nginx.conf:ro','./proxy:/auth:ro','./source:/fixture:ro'],
                             'networks':['alice_net','bob_net','edge']}
        services['source'] = {'image':'alpine:3.22.1', 'entrypoint':['/usr/local/bin/poc-source','/fixture'], 'user':'1000:1000',
                             'read_only':True, 'cap_drop':['ALL'], 'mem_limit':'96m', 'pids_limit':64,
                             'volumes':['./source:/fixture:ro','./inputs/source:/usr/local/bin/poc-source:ro'], 'networks':{who+'_net':{'ipv4_address':f'10.247.{74+i}.10'} for i,who in enumerate(['alice','bob'])}}
        spec = {'services':services, 'networks':{who+'_net':{'internal':True,'ipam':{'config':[{'subnet':f'10.247.{74+i}.0/24'}]}} for i,who in enumerate(['alice','bob'])}}
        spec['networks']['edge'] = {'ipam':{'config':[{'subnet':'10.247.76.0/24'}]}}
        private(self.root/'compose.json', json.dumps(spec, indent=2))
        self.cmd(self.compose+['up','-d'],timeout=180)
        self.report['artifact'] = {'zip_sha256':digest((self.root/'inputs/gopeed.zip').read_bytes()),
                                   'binary_sha256':digest((self.root/'inputs/gopeed-web-v1.9.3-linux-amd64/gopeed').read_bytes()),
                                   'source_sha256':digest((self.root/'inputs/source').read_bytes()),
                                   'test_script_sha256':digest(Path(__file__).read_bytes())}
        self.save()

    @staticmethod
    def info_dict(data, name):
        return {'length':len(data), 'name':name, 'piece length':16384,
                'pieces':b''.join(hashlib.sha1(data[i:i+16384]).digest() for i in range(0,len(data),16384)), 'private':1}

    def request(self, who, path, method='GET', body=None, auth='own', timeout=20, port_owner=None):
        owner = port_owner or who
        ctx = ssl.create_default_context(cafile=str(self.root/'source/ca.crt'))
        conn = http.client.HTTPSConnection('10.253.73.2', 19081 + (owner=='bob'), context=ctx, timeout=timeout)
        headers = {}
        if auth != 'none':
            login = who if auth == 'own' else auth
            headers['Authorization'] = 'Basic '+base64.b64encode((login+':'+self.secret[login]['password']).encode()).decode()
        if body is not None:
            headers['Content-Type']='application/json'
            body=json.dumps(body).encode()
        try:
            conn.request(method, path, body, headers)
            r = conn.getresponse()
            return r.status, r.read()
        finally:
            conn.close()

    def api(self, who, path='', method='GET', body=None):
        status,raw=self.request(who, '/api/v1/'+path, method, body)
        if status != 200:
            raise AssertionError('API HTTP status '+str(status))
        return json.loads(raw)

    def wait(self, who, tid, expected, name, timeout=150):
        end=time.monotonic()+timeout
        while time.monotonic()<end:
            result=self.api(who, 'tasks/'+tid)
            task=result.get('data') or {}
            target=self.root/who/'downloads'/name
            if task.get('status')=='done' and target.is_file() and digest(target.read_bytes())==expected:
                return task
            if task.get('status')=='error':
                raise AssertionError('Gopeed task error: '+json.dumps(task.get('meta',{}).get('error','unknown')))
            time.sleep(1)
        raise AssertionError('download did not complete: '+name+' / '+str(task.get('status')))

    def create(self, who, url, name, path='/downloads'):
        result=self.api(who, 'tasks', 'POST', {'req':{'url':url},'opts':{'path':path,'name':name}})
        if result.get('code') != 0:
            raise AssertionError('task creation rejected: '+str(result.get('msg')))
        return result['data']

    def run(self):
        self.own_containers()
        self.secret=json.loads((self.root/'secrets.json').read_text())
        expected=json.loads((self.ev/'expected.json').read_text())
        for _ in range(45):
            try:
                if all(self.api(w,'info')['data']['version'].lstrip('v')=='1.9.3' for w in ['alice','bob']): break
            except (OSError,AssertionError,KeyError): pass
            time.sleep(1)
        else: raise AssertionError('Gopeed not ready')
        ids={}
        for who in ['alice','bob']:
            ids[who]={}
            for proto in ['http','https']:
                name=who+'-'+proto+'.bin'
                url=f'{proto}://source:'+('8080' if proto=='http' else '8443')+'/'+name
                tid=self.create(who,url,'same-'+proto+'.bin')
                self.wait(who,tid,expected[name],'same-'+proto+'.bin')
                ids[who][proto]=tid
            ip='10.247.'+('74' if who=='alice' else '75')+'.10'
            invalid=self.api(who,'tasks','POST',{'req':{'url':'https://'+ip+':8443/'+who+'-https.bin'},'opts':{'path':'/downloads','name':'invalid-tls.bin'}})
            if invalid.get('code')==0:
                for _ in range(30):
                    bad=self.api(who,'tasks/'+invalid['data']).get('data') or {}
                    if bad.get('status')=='error': break
                    time.sleep(1)
                else: raise AssertionError('invalid certificate host was accepted')
            assert not (self.root/who/'downloads/invalid-tls.bin').exists()
        self.mark('http_https_both_users')
        # The original fixed version's native /fs endpoint is deliberately probed
        # without credentials. This is a counterexample, not a passing auth test.
        tid=ids['bob']['http']
        raw=self.cmd(self.compose+['exec','-T','bob','wget','-qO-','http://127.0.0.1:9999/fs/tasks/'+tid+'/same-http.bin'], success=False).stdout
        self.report['observations']['native_unauthenticated_file_exposure'] = digest(raw)==expected['bob-http.bin']
        assert self.report['observations']['native_unauthenticated_file_exposure'], 'expected source observation changed; review fixed-version baseline'
        self.save()
        for who in ['alice','bob']:
            for kind in ['torrent','magnet']:
                name=kind+'.bin'
                if kind=='torrent':
                    url='data:application/x-bittorrent;base64,'+base64.b64encode((self.root/'source'/(name+'.torrent')).read_bytes()).decode()
                else:
                    info=(self.root/'source'/(name+'.info')).read_bytes()
                    peer='10.247.'+('74' if who=='alice' else '75')+'.10:6881'
                    url='magnet:?xt=urn:btih:'+hashlib.sha1(info).hexdigest()+'&dn='+name+'&tr='+urllib.parse.quote('http://source:8080/announce',safe='')+'&x.pe='+peer
                tid=self.create(who,url,name)
                task=self.wait(who,tid,expected[name],name)
                assert task.get('protocol')=='bt', 'not a BitTorrent task'
                ids[who][kind]=tid
        stats=self.cmd(self.compose+['exec','-T','alice','wget','-qO-','http://source:8080/stats']).stdout.decode()
        seed_stats = [{k:int(v) for k,v in (cell.split('=') for cell in line.split())} for line in stats.splitlines()]
        assert len(seed_stats)==2 and all(x['pieces']>0 for x in seed_stats) and sum(x['metadata'] for x in seed_stats)>=2, 'metadata/piece delivery not observed'
        self.report['observations']['controlled_seed']=stats.strip().splitlines()
        self.mark('torrent_magnet_both_users')
        for who,other in [('alice','bob'),('bob','alice')]:
            own={x['id'] for x in self.api(who,'tasks')['data']}
            assert set(ids[other].values()).isdisjoint(own)
            assert set(ids[who].values()).issubset(own)
            status,_=self.request(who,'/api/v1/tasks',port_owner=other)
            assert status==401
            for verb,path in [('GET','tasks/'),('PUT','tasks/'),('DELETE','tasks/')]:
                route=path+ids[other]['http']+('/pause' if verb=='PUT' else '')
                result=self.api(who,route,verb)
                if verb=='GET': assert result.get('code')!=0
            assert self.api(other,'tasks/'+ids[other]['http'])['data']['status']=='done'
        self.mark('cross_user_task_access')
        for who,other in [('alice','bob'),('bob','alice')]:
            ownfile='/fs/tasks/'+ids[who]['http']+'/same-http.bin'
            otherfile='/fs/tasks/'+ids[other]['http']+'/same-http.bin'
            status,raw=self.request(who,ownfile)
            assert status==200 and digest(raw)==expected[who+'-http.bin']
            assert self.request(who,ownfile,auth='none')[0]==401
            assert self.request(who,otherfile,port_owner=other)[0]==401
            status,raw=self.request(who,otherfile)
            assert status!=200 and digest(raw)!=expected[other+'-http.bin']
            # Directory traversal includes URL-encoded components. The oracle is
            # the other user's bytes and unchanged real files, not status alone.
            for tail in ['../bob/downloads/same-http.bin','%2e%2e/%2e%2e/bob/downloads/same-http.bin','%2e%2e/%2e%2e/state/bolt.db']:
                _,raw=self.request(who,'/fs/tasks/'+ids[who]['http']+'/'+tail)
                assert digest(raw)!=expected[other+'-http.bin']
            result=self.api(who,'tasks','POST',{'req':{'url':'http://source:8080/'+who+'-http.bin'},'opts':{'path':'/bob/downloads','name':'escape.bin'}})
            assert result.get('code')!=0, 'outside whitelist task accepted'
            cid=self.cmd(self.compose+['ps','-q',who]).stdout.decode().strip()
            row=json.loads(self.cmd(['docker','inspect',cid]).stdout)[0]
            mounts=row['Mounts']
            ownroot=str(self.root/who)
            for m in mounts:
                if m['Type']=='bind' and m.get('RW'):
                    assert m['Source'].startswith(ownroot+'/')
                assert m['Type']!='volume', 'anonymous durable volume'
            assert row['Config']['User']=='1000:1000'
            assert row['HostConfig']['ReadonlyRootfs'] and not row['HostConfig']['Privileged']
            assert len(row['NetworkSettings']['Networks'])==1
            assert not row['NetworkSettings']['Ports'], 'native port published'
            otherip='10.247.'+('75' if who=='alice' else '74')+'.21'
            unreachable=self.cmd(self.compose+['exec','-T',who,'wget','-T','2','-qO-','http://'+otherip+':9999/api/v1/info'],success=False)
            assert unreachable.returncode!=0 and not unreachable.stdout, 'other backend reachable'
            before=(self.root/other/'downloads/same-http.bin').read_bytes()
            probe=self.cmd(self.compose+['exec','-T',who,'sh','-c','test ! -e /bob/downloads/same-http.bin && test ! -e /alice/downloads/same-http.bin'],success=False)
            assert probe.returncode==0
            assert before==(self.root/other/'downloads/same-http.bin').read_bytes()
        self.mark('file_paths_mounts_and_entry_auth')
        self.cmd(self.compose+['restart','alice'],timeout=45)
        for _ in range(30):
            try:
                assert set(ids['alice'].values()).issubset({x['id'] for x in self.api('alice','tasks')['data']})
                break
            except (OSError,AssertionError): time.sleep(1)
        else: raise AssertionError('restart state lost')
        self.report['observations']['restart_preserves_task_ids']=True
        self.report['image_ids']=[json.loads(x) for x in self.cmd(['docker','image','inspect','alpine:3.22.1','nginx:alpine','--format','{{json .Id}}']).stdout.decode().splitlines()]
        private(self.ev/'task-ids.json',json.dumps(ids,indent=2))
        private(self.ev/'stats.txt',self.cmd(['docker','stats','--no-stream','--format','{{.Name}} {{.MemUsage}} {{.CPUPerc}}']).stdout)
        private(self.ev/'inspect.json',self.cmd(['docker','inspect',*[x.decode() for x in self.own_containers()]]).stdout)
        self.report['status']='passed'
        self.report['finished']=time.time()
        self.save()

    def cleanup(self):
        self.own_containers()
        self.cmd(self.compose+['down','--remove-orphans'],timeout=90)
        assert not self.own_containers()
        result=json.loads((self.ev/'result.json').read_text())
        result['cleanup']='compose containers and networks removed; daemon cleanup pending'
        private(self.ev/'result.json',json.dumps(result,indent=2))


def main():
    p=argparse.ArgumentParser()
    p.add_argument('--workspace',required=True)
    p.add_argument('action',choices=['prepare','run','cleanup'])
    args=p.parse_args()
    suite=Suite(args)
    try:
        getattr(suite,args.action)()
    except Exception as e:
        suite.report['status']='failed'
        suite.report['error']=str(e)
        suite.save()
        raise


if __name__=='__main__':
    main()
