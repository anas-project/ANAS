#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-093
"""Real production Mail journal recovery with lossless owned-file restoration.

The independent Samba anchor producer is paused, never restarted. Its original
audit follower and in-memory sequence survive. Only actual previously emitted
records are duplicated, split, rotated, or temporarily retained. Before editing
the producer's files, its exact cgroup is frozen and all journal file descriptors
are closed. Recovery merges every real new record with the saved original
files, refusing conflicting bytes for a sequence instead of dropping events.
"""
import argparse
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import stat
import time


class GateError(RuntimeError):pass
def require(value,message):
    if not value:raise GateError(message)
def canonical(path):
    path=Path(path);require(path.is_absolute() and path.resolve()==path and not any(p.is_symlink() for p in [path,*path.parents]),'canonical non-symlink path required')
def private(path):
    canonical(path);info=path.stat()
    require(stat.S_ISREG(info.st_mode) and info.st_uid==0 and stat.S_IMODE(info.st_mode)==0o600
            and info.st_nlink==1 and info.st_size<=1048576,'private fixture identity differs')
    return json.loads(path.read_text())
def put(path,value):
    with path.open('x') as stream:os.fchmod(stream.fileno(),0o600);json.dump(value,stream,indent=2);stream.write('\n')


LDAP=r'''
import base64,json,os,re,sys,time,uuid,ldb
from samba import gensec
from samba.credentials import Credentials,DONT_USE_KERBEROS
from samba.param import LoadParm
from samba.samdb import SamDB
j=json.load(sys.stdin);assert os.environ['SAMBA_DC_REALM']=='NAN.HLONG.WANG'
lp=LoadParm();lp.load_default();c=Credentials();c.guess(lp);c.set_domain(lp.get('workgroup'));c.set_realm('NAN.HLONG.WANG')
c.set_username(os.environ['SAMBA_DC_ADMINISTRATOR_NAME']);c.set_password(os.environ['SAMBA_DC_ADMINISTRATOR_PASSWORD'])
c.set_kerberos_state(DONT_USE_KERBEROS);c.set_gensec_features(c.get_gensec_features()|gensec.FEATURE_SEAL)
db=SamDB(url='ldap://127.0.0.1',credentials=c,lp=lp);base='DC=nan,DC=hlong,DC=wang'
assert str(db.domain_dn()).lower()==base.lower();names=['nan_mail_peer','nan_mail_user']
def text(value):return bytes(value).decode('utf-8') if isinstance(value,(bytes,bytearray)) else str(value)
def person(name):
 assert name in names
 rows=db.search(base='OU=People,'+base,expression='(&(objectClass=user)(sAMAccountName='+name+'))',
  attrs=['objectGUID','anasIdentityAnchor','displayName','department'])
 assert len(rows)==1;return rows[0]
def snapshot(name):
 row=person(name);anchor=text(row['anasIdentityAnchor'][0]);assert re.fullmatch(r'[a-f0-9-]{36}',anchor)
 values={key:[base64.b64encode(bytes(v)).decode() for v in row.get(key,[])] for key in ['displayName','department']}
 return {'dn':str(row.dn),'anchor':anchor,'guid':str(uuid.UUID(bytes_le=bytes(row['objectGUID'][0]))),'attributes':values,
  'public':{'name':text(row['displayName'][0]) if row.get('displayName') else name,
            'department':text(row['department'][0]) if row.get('department') else ''}}
phase=j['phase']
if phase=='snapshot':print(json.dumps({'people':{name:snapshot(name) for name in names}}));sys.exit(0)
before=j['before']['people']
def replace(name,values):
 row=person(name);assert str(row.dn)==before[name]['dn'] and text(row['anasIdentityAnchor'][0])==before[name]['anchor']
 assert str(uuid.UUID(bytes_le=bytes(row['objectGUID'][0])))==before[name]['guid']
 change=ldb.Message();change.dn=row.dn
 for attr,valueset in values.items():
  assert attr in ['displayName','department'];change[attr]=ldb.MessageElement(valueset,ldb.FLAG_MOD_REPLACE,attr)
 db.modify(change)
if phase=='change':
 assert 1<=len(j['changes'])<=8
 for change in j['changes']:
  assert change['name'] in names and change['attribute'] in ['displayName','department']
  value=change['value'];assert re.fullmatch(r'ANAS Journal [a-z0-9 -]{1,90}',value)
  replace(change['name'],{change['attribute']:[value]})
elif phase=='restore':
 for name in names:replace(name,{attr:[base64.b64decode(v) for v in values] for attr,values in before[name]['attributes'].items()})
else:raise RuntimeError('unsupported LDAP phase')
after={name:snapshot(name) for name in names}
if phase=='restore':assert after==before
print(json.dumps({'people':after,'committed_monotonic_ns':time.monotonic_ns()}))
'''


COMPANY=r'''
$x=json_decode(stream_get_contents(STDIN),true,16,JSON_THROW_ON_ERROR);
if(!is_string($x['refresh_token'])||!preg_match('/^ref_[a-f0-9]{64}$/D',$x['refresh_token']))throw new RuntimeException('invalid actual credential');
$p='/run/anas/mail-webmail/config.json';$s=lstat($p);
if(!$s||is_link($p)||!is_file($p)||($s['mode']&0077)!==0||$s['size']>32768)throw new RuntimeException('private binding absent');
$b=json_decode(file_get_contents($p),true,16,JSON_THROW_ON_ERROR);
if($b['internal_url']!=='https://mail.nan.hlong.wang:8443'||$b['go_origin']!=='https://mail.nan.hlong.wang:10000'||!preg_match('/^[a-f0-9]{64}$/D',$b['service_token'])||!str_starts_with($b['ca_file'],'/certs/'))throw new RuntimeException('binding differs');
$data=['refresh_token'=>$x['refresh_token'],'source'=>'company','query'=>'*','group'=>'all','offset'=>'0','limit'=>'100'];
$c=curl_init($b['internal_url'].'/internal/directory/search');$body='';
curl_setopt_array($c,[CURLOPT_POST=>true,CURLOPT_POSTFIELDS=>http_build_query($data,'','&',PHP_QUERY_RFC3986),
 CURLOPT_HTTPHEADER=>['Authorization: Bearer '.$b['service_token'],'Accept: application/json'],
 CURLOPT_CONNECTTIMEOUT=>2,CURLOPT_TIMEOUT=>8,CURLOPT_FOLLOWLOCATION=>false,CURLOPT_PROTOCOLS=>CURLPROTO_HTTPS,
 CURLOPT_SSL_VERIFYPEER=>true,CURLOPT_SSL_VERIFYHOST=>2,CURLOPT_CAINFO=>$b['ca_file'],
 CURLOPT_WRITEFUNCTION=>function($c,$part)use(&$body){if(strlen($body)+strlen($part)>1048576)return 0;$body.=$part;return strlen($part);}]);
$ok=curl_exec($c);$status=curl_getinfo($c,CURLINFO_HTTP_CODE);curl_close($c);
if($ok===false)throw new RuntimeException('verified actual company request failed');
echo json_encode(['status'=>$status,'body'=>json_decode($body,true,32,JSON_THROW_ON_ERROR)],JSON_THROW_ON_ERROR);
'''


def records(raw):
    output={};end=raw.rfind(b'\n');complete=raw[:end+1] if end>=0 else b'';tail=raw[end+1:]
    previous=0
    for line in complete.splitlines():
        if not line:continue
        event=json.loads(line)
        require(isinstance(event,dict) and set(event)=={'seq','ts','op','dn','attributes'} and isinstance(event['seq'],int)
                and event['seq']>=1 and event['seq']>=previous,'unexpected actual normalized event shape/order')
        require(event['op'] in ['Add','Modify','Delete'] and isinstance(event['dn'],str) and isinstance(event['attributes'],list),
                'unexpected actual directory event')
        previous=event['seq']
        require(event['seq'] not in output or output[event['seq']]==line,'different real bytes share an event sequence')
        output[event['seq']]=line
    return output,tail


class Journal:
    def __init__(self,run):
        self.run=run;run.pause_producer();self.before=run.read_files();self.dirty=False
        self.original={};self.maximum=0
        for name,entry in self.before.items():
            if entry is None:continue
            raw=entry['raw'];found,tail=records(raw);require(not tail,'producer quiescent journal has an incomplete original tail')
            for sequence,line in found.items():
                require(sequence not in self.original or self.original[sequence]==line,'original cross-file sequence conflict')
                self.original[sequence]=line
            with (run.secret/('journal-original-'+name)).open('xb') as output:os.fchmod(output.fileno(),0o600);output.write(raw)
        require(self.original,'actual journal is empty');self.maximum=max(self.original)
        put(run.secret/'journal-original-metadata.json',{key:None if entry is None else {k:v for k,v in entry.items() if k!='raw'} for key,entry in self.before.items()})

    def write(self,name,raw,metadata):
        self.dirty=True;path=self.run.journal if name=='active' else self.run.rotated
        require(len(raw)<2*1024*1024,'test journal restoration exceeds its bounded fixture size')
        temporary=path.with_name('.anas-t093-'+os.urandom(8).hex())
        fd=os.open(temporary,os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o600)
        try:
            with os.fdopen(fd,'wb') as target:
                os.fchown(target.fileno(),metadata['uid'],metadata['gid']);os.fchmod(target.fileno(),metadata['mode'])
                target.write(raw);target.flush();os.fsync(target.fileno())
            os.replace(temporary,path)
            directory=os.open(path.parent,os.O_RDONLY|os.O_DIRECTORY)
            try:os.fsync(directory)
            finally:os.close(directory)
        finally:
            if temporary.exists():temporary.unlink()

    def restore(self):
        if not self.dirty:return
        self.run.pause_producer();current=self.run.read_files();merged=dict(self.original)
        for name,entry in current.items():
            if entry is None:continue
            with (self.run.secret/('journal-recovery-'+name+'-'+str(time.monotonic_ns()))).open('xb') as output:
                os.fchmod(output.fileno(),0o600);output.write(entry['raw'])
            found,tail=records(entry['raw'])
            require(not tail or tail in self.original.values(),'unknown incomplete real event cannot be discarded')
            for sequence,line in found.items():
                require(sequence not in merged or merged[sequence]==line,'conflicting real event sequence; retain all evidence and do not overwrite')
                require(sequence in self.original or sequence>self.maximum,'previously unseen old sequence cannot be merged without changing the original layout')
                merged[sequence]=line
        extra=[merged[sequence]+b'\n' for sequence in sorted(merged) if sequence>self.maximum]
        active=self.before['active'];require(active is not None,'original active journal absent')
        self.write('active',active['raw']+b''.join(extra),active)
        if self.before['rotated'] is not None:
            self.write('rotated',self.before['rotated']['raw'],self.before['rotated'])
        elif self.run.rotated.exists():
            canonical(self.run.rotated);self.run.rotated.unlink()
        restored=self.run.read_files();actual={}
        for entry in restored.values():
            if entry is not None:
                part,tail=records(entry['raw']);require(not tail,'restored journal tail is incomplete');actual.update(part)
        require(actual==merged,'lossless journal merge did not preserve every known actual record')
        self.run.summary['journal_restoration']={'all_original_and_concurrent_records_preserved':True,'conflicting_sequences':False,
             'original_unique_records':len(self.original),'real_new_records_preserved':len(extra),'maximum_sequence':max(merged)}
        self.dirty=False


class Run:
    def __init__(self,args):
        self.a=args;require(os.geteuid()==0,'root in the exact owned guest required');config=private(args.fixture)
        vm=config.get('vm_id','');require(re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}',vm),'owned guest identity required')
        suffix=vm.removeprefix('anas-mail-lab-');self.scope=Path('/var/lib/anas-mail-go-test-'+suffix)
        expected={'scope':str(self.scope),'workspace':str(self.scope/'formal-r1/casdoor/workspace'),
                  'prefix':'mfc'+suffix[:6]+'_','docker':'/opt/anas-mail-go-test-'+suffix+'/bin/docker',
                  'docker_host':'unix:///run/anas-mail-test-'+suffix+'.sock','docker_root':str(self.scope/'docker'),
                  'core':'/opt/anas-mail-formal-'+suffix+'/bin/anas','provider':'casdoor','domain':'nan.hlong.wang'}
        require(all(config.get(k)==v for k,v in expected.items()),'formal fixture ownership differs')
        for path in [args.fixture,args.state,args.output,args.helper]:canonical(path)
        require(args.fixture.is_relative_to(self.scope) and args.state.is_relative_to(self.scope) and args.output.is_relative_to(self.scope/'r093'),
                'private input/output outside owned scope')
        require(args.helper.is_relative_to(self.scope) or args.helper.is_relative_to(Path('/opt/anas-mail-formal-'+suffix)),
                'shared helper outside owned frozen inputs')
        require(re.fullmatch(r'[a-f0-9]{64}',args.helper_sha256) and hashlib.sha256(args.helper.read_bytes()).hexdigest()==args.helper_sha256,'shared helper changed')
        spec=importlib.util.spec_from_file_location('journal_mail_shared',args.helper);self.helper=importlib.util.module_from_spec(spec);spec.loader.exec_module(self.helper)
        self.fixture=self.helper.Fixture(config,args.output);self.secret=self.fixture.private;self.counter=0
        self.state=private(args.state)
        require(self.state['source_workspace']==config['workspace'] and self.state['core_sha256']==config['core_sha256']
                and self.state['mail_sha256']==config['mail_sha256'],'actual credential baseline differs')
        self.helper.validate_browser(self.state['browser'],'casdoor')
        self.saved={name:self.fixture.inspect(name) for name in ['mail','samba_dc_anchor','samba_dc']}
        require(len({x['Id'] for x in self.saved.values()})==3,'producer, consumer and LDAP must be independent containers')
        for name,item in self.saved.items():
            require(item['Image']==config['images'][name] and item['State']['Running'] and not item['State'].get('Paused'),
                    'actual producer/consumer/directory image or running state differs')
        mounted=[m for m in self.saved['mail']['Mounts'] if m['Destination']=='/run/anas/directory-events']
        producer=[m for m in self.saved['samba_dc_anchor']['Mounts'] if m['Destination']=='/var/lib/anas-directory-events']
        require(len(mounted)==len(producer)==1 and mounted[0]['Type']==producer[0]['Type']=='bind'
                and mounted[0]['RW'] is False and producer[0]['RW'] is True and mounted[0]['Source']==producer[0]['Source'],
                'actual Mail read-only and producer writable journal mounts differ')
        self.journal=Path(mounted[0]['Source'])/'events.jsonl';self.rotated=self.journal.with_name('events.jsonl.1')
        canonical(self.journal);canonical(self.rotated);require(self.journal.is_relative_to(self.fixture.workspace/'data'),'journal outside saved workspace data')
        env=dict(value.split('=',1) for value in self.saved['samba_dc_anchor']['Config']['Env'] if '=' in value)
        require(env.get('ANCHOR_EVENT_FILE')=='/var/lib/anas-directory-events/events.jsonl','producer journal destination differs')
        require(int(env.get('ANCHOR_EVENT_MAX_BYTES',str(5*1024*1024)))>=4*1024*1024,
                'actual producer rotation size is below the bounded lossless fixture')
        self.paused_producer=False;self.paused_mail=False;self.stopped_mail=False;self.transaction=None;self.before=None
        self.ldap_changed=False
        self.summary={'schema':'anas.mail-journal-recovery/v1','test_case':'MAILMOD-T-093','case':args.case,
                      'core_sha256':config['core_sha256'],'mail_sha256':config['mail_sha256'],'passed':False,'checks':{}}

    def owner(self,name):
        item=json.loads(self.fixture.command(['inspect',self.saved[name]['Id']]))[0]
        require(item['Id']==self.saved[name]['Id'] and item['Image']==self.saved[name]['Image'],'owned immutable container identity changed')
        directory=Path((item['Config'].get('Labels') or {}).get('com.docker.compose.project.working_dir','/'))
        canonical(directory);require(directory.is_relative_to(self.fixture.workspace/'.anas/deployments'),'owned container workspace changed')
        return item

    def read_files(self):
        # Retry only a concurrent read/stat race. Product convergence and all
        # fault assertions retain their own unchanged deadlines and outcomes.
        def identity(info):return info.st_dev,info.st_ino,info.st_size,info.st_mtime_ns
        for attempt in range(8):
            output={};changed=False;observed={}
            for name,path in [('active',self.journal),('rotated',self.rotated)]:
                canonical(path)
                try:info=path.lstat()
                except FileNotFoundError:output[name]=None;observed[path]=None;continue
                require(stat.S_ISREG(info.st_mode) and info.st_nlink==1 and info.st_size<2*1024*1024,'journal is outside bounded isolated fixture')
                try:fd=os.open(path,os.O_RDONLY|os.O_NOFOLLOW)
                except FileNotFoundError:changed=True;break
                with os.fdopen(fd,'rb') as source:
                    opened=os.fstat(source.fileno());raw=source.read(2*1024*1024)
                require(stat.S_ISREG(opened.st_mode) and opened.st_nlink==1 and len(raw)<2*1024*1024,
                        'journal opened object is outside bounded isolated fixture')
                try:after=path.lstat()
                except FileNotFoundError:changed=True;break
                if identity(info)!=identity(opened) or identity(info)!=identity(after):changed=True;break
                observed[path]=identity(after)
                output[name]={'raw':raw,'uid':info.st_uid,'gid':info.st_gid,'mode':stat.S_IMODE(info.st_mode),'device':info.st_dev,'inode':info.st_ino}
            for path,old in observed.items():
                try:now=identity(path.lstat())
                except FileNotFoundError:now=None
                if now!=old:changed=True
            if not changed:return output
            require(not self.paused_producer,'quiescent producer journal changed unexpectedly')
            time.sleep(.05)
        raise GateError('journal changed repeatedly while taking a bounded stable view')

    def events(self):
        result={}
        for entry in self.read_files().values():
            if entry is None:continue
            values,tail=records(entry['raw'])
            for sequence,line in values.items():
                require(sequence not in result or result[sequence]==line,'different event bytes share a sequence');result[sequence]=line
        return result

    def pause_producer(self):
        if not self.paused_producer:
            self.paused_producer=True;self.fixture.command(['pause',self.saved['samba_dc_anchor']['Id']],timeout=15)
        for attempt in range(8):
            item=self.owner('samba_dc_anchor');require(item['State'].get('Paused'),'producer did not pause')
            root=Path('/proc')/str(item['State']['Pid']);require(item['Id'] in (root/'cgroup').read_text(),'producer process cgroup differs')
            require(b'anchor_worker.py' in (root/'cmdline').read_bytes(),'actual producer process differs')
            require(item['Id'] not in (Path('/proc')/str(self.owner('samba_dc')['State']['Pid'])/'cgroup').read_text(),
                    'LDAP shares the producer cgroup and would be paused too')
            inodes={(entry['device'],entry['inode']) for entry in self.read_files().values() if entry is not None};opened=[];processes=[]
            for proc in Path('/proc').iterdir():
                if not proc.name.isdigit():continue
                try:
                    if item['Id'] not in (proc/'cgroup').read_text():continue
                    processes.append({'pid':int(proc.name),'starttime':(proc/'stat').read_text().rsplit(')',1)[1].split()[19],
                                      'exe':os.readlink(proc/'exe')})
                    for descriptor in (proc/'fd').iterdir():
                        try:
                            info=descriptor.stat();target=os.readlink(descriptor)
                            if (info.st_dev,info.st_ino) in inodes or '/events.jsonl' in target:opened.append([int(proc.name),descriptor.name])
                        except FileNotFoundError:continue
                except (FileNotFoundError,ProcessLookupError):continue
            if not opened:
                self.counter+=1;put(self.secret/(f'producer-quiescent-{self.counter:02d}.json'),{'processes':processes,'open_journal_descriptors':0})
                return
            # Keep the original audit-following process alive, but let an
            # in-flight append close its descriptor before trying to freeze it.
            self.fixture.command(['unpause',item['Id']],timeout=15);self.paused_producer=False;time.sleep(.15)
            self.paused_producer=True;self.fixture.command(['pause',item['Id']],timeout=15)
        raise GateError('producer did not reach a safe closed-journal-descriptor point')

    def resume(self):
        errors=[]
        for name,flag in [('samba_dc_anchor','paused_producer'),('mail','paused_mail')]:
            if getattr(self,flag):
                try:
                    item=self.owner(name)
                    if item['State'].get('Paused'):self.fixture.command(['unpause',item['Id']],timeout=15)
                    setattr(self,flag,False)
                except BaseException as error:errors.append(type(error).__name__)
        if self.stopped_mail:
            try:
                item=self.owner('mail')
                if not item['State']['Running']:self.fixture.command(['start',item['Id']],timeout=30)
                self.stopped_mail=False
            except BaseException as error:errors.append(type(error).__name__)
        require(not errors,'owned producer or consumer could not be resumed')

    def ldap(self,phase,changes=None):
        payload={'phase':phase}
        if self.before is not None:payload['before']=self.before
        if changes is not None:payload['changes']=changes
        if phase=='change':self.ldap_changed=True
        result=json.loads(self.fixture.command(['exec','-i',self.saved['samba_dc']['Id'],'python3','-c',LDAP],stdin=json.dumps(payload).encode(),timeout=30))
        self.counter+=1;put(self.secret/(f'ldap-{self.counter:02d}-'+phase+'.json'),result)
        if phase=='snapshot':self.before=result
        return result

    def change(self,name,attribute,value):
        result=self.ldap('change',[{'name':name,'attribute':attribute,'value':value}])
        self.expected={key:row['public'] for key,row in result['people'].items()};return result

    def sql(self):
        return self.fixture.sql(self.fixture.config['mail_db'],"""SELECT json_build_object(
          'cursor',(SELECT sequence FROM mail.directory_cursor WHERE consumer='samba-mail-v1'),
          'snapshot',(SELECT snapshot FROM mail.company_directory WHERE source='company'),
          'refreshed_at',(SELECT refreshed_at FROM mail.company_directory WHERE source='company'),
          'pg_now',clock_timestamp());""")

    def matches(self,snapshot):
        if not isinstance(snapshot,dict):return False
        contacts={p['id']:p for p in snapshot.get('people',[])}
        return all(anchor['anchor'] in contacts and contacts[anchor['anchor']].get('name')==self.expected[name]['name']
                   and contacts[anchor['anchor']].get('department','')==self.expected[name]['department'] for name,anchor in self.before['people'].items())

    def company_api(self):
        result=json.loads(self.fixture.command(['exec','-i','--user','33:33',self.fixture.prefix+'mail_webmail','php','-r',COMPANY],
                         stdin=json.dumps({'refresh_token':self.state['credential']['refresh_token']}).encode(),timeout=12))
        self.counter+=1;put(self.secret/(f'company-api-{self.counter:02d}.json'),result)
        require(result['status']==200 and result['body'].get('source')=='company' and self.matches({'people':result['body'].get('records',[])}),
                'actual authenticated company API did not expose the authoritative final public facts')

    def converge(self,cursor=None,seconds=45,api=True):
        deadline=time.monotonic()+seconds
        while time.monotonic()<deadline:
            value=self.sql()
            if self.matches(value['snapshot']) and (cursor is None or value['cursor']>=cursor):
                self.counter+=1;put(self.secret/(f'converged-{self.counter:02d}.json'),value)
                if api:self.company_api()
                return value
            time.sleep(.3)
        raise GateError('actual Mail cursor or authoritative company facts did not converge')

    def emitted(self,after,count=1):
        deadline=time.monotonic()+30;dns={row['dn'].casefold() for row in self.before['people'].values()}
        while time.monotonic()<deadline:
            all_events=self.events();owned=[sequence for sequence,line in all_events.items() if sequence>after and json.loads(line)['dn'].casefold() in dns]
            if len(owned)>=count:return max(all_events)
            time.sleep(.2)
        raise GateError('actual LDAP audit changes were not emitted by the original producer')

    def stable_baseline(self):
        self.fixture.healthy_dependencies();self.ldap('snapshot')
        self.expected={name:value['public'] for name,value in self.before['people'].items()}
        require(sum(len(entry['raw']) for entry in self.read_files().values() if entry is not None)<1024*1024,
                'fresh isolated fixture journal is too large for bounded lossless manipulation')
        latest=max(self.events());self.converge(latest)
        return latest

    def restart_duplicate_burst(self,baseline):
        self.stopped_mail=True;self.fixture.command(['stop','--time','15',self.saved['mail']['Id']],timeout=35)
        require(not self.owner('mail')['State']['Running'],'actual consumer did not stop')
        baseline=self.sql()['cursor']
        changes=[{'name':'nan_mail_peer','attribute':'displayName','value':'ANAS Journal burst '+str(n)+' '+self.a.case} for n in range(8)]
        value=self.ldap('change',changes);self.expected={name:row['public'] for name,row in value['people'].items()}
        maximum=self.emitted(baseline,8);require(self.sql()['cursor']==baseline,'stopped consumer changed its persistent cursor')
        self.transaction=Journal(self);tx=self.transaction;last=tx.original[tx.maximum]
        tx.write('active',tx.before['active']['raw']+(last+b'\n')*8,tx.before['active'])
        self.fixture.command(['start',self.saved['mail']['Id']],timeout=30);self.stopped_mail=False
        require(self.owner('mail')['State']['StartedAt']!=self.saved['mail']['State']['StartedAt'],'same production consumer did not actually restart')
        reached=self.converge(tx.maximum);sample=[];until=time.monotonic()+6
        while time.monotonic()<until:
            current=self.sql();require(current['cursor']==tx.maximum and current['refreshed_at']==reached['refreshed_at'],
                'identical replay caused repeated reconciliation after the real burst was consumed')
            sample.append({'cursor':current['cursor'],'refreshed_at':current['refreshed_at']});time.sleep(.3)
        put(self.secret/'duplicate-no-storm-observation.json',sample)
        self.change('nan_mail_peer','department','ANAS Journal queued while producer paused')
        tx.restore();self.resume();next_sequence=self.emitted(tx.maximum);self.converge(next_sequence)
        self.summary['checks']={'same_actual_consumer_restarted_with_persistent_cursor':True,'actual_LDAP_burst_events':8,
            'identical_actual_event_duplicates':8,'final_authoritative_facts_visible':True,
            'no_reconcile_storm_while_unchanged_duplicates_present':True,'actual_audit_event_queued_during_pause_preserved':True}

    def incomplete_periodic(self,baseline):
        self.paused_mail=True;self.fixture.command(['pause',self.saved['mail']['Id']],timeout=15)
        baseline=self.sql()['cursor']
        self.change('nan_mail_peer','displayName','ANAS Journal incomplete first')
        self.emitted(baseline);self.transaction=Journal(self);tx=self.transaction
        next_sequence=min(n for n in tx.original if n>baseline)
        require(next_sequence==baseline+1 and baseline in tx.original,'actual contiguous cursor boundary required for periodic-only observation')
        visible=b''.join(tx.original[n]+b'\n' for n in sorted(tx.original) if n<=baseline)+tx.original[next_sequence]
        tx.write('active',visible,tx.before['active'])
        if self.rotated.exists():self.rotated.unlink()
        require(max(self.events())==baseline,'a complete unconsumed event would confound the periodic reconciliation proof')
        self.fixture.command(['unpause',self.saved['mail']['Id']],timeout=15);self.paused_mail=False
        self.change('nan_mail_peer','displayName','ANAS Journal periodic authoritative recovery')
        deadline=time.monotonic()+35;observations=[]
        while time.monotonic()<deadline:
            value=self.sql();require(value['cursor']==baseline,'consumer committed the actual incomplete tail record')
            observations.append({'cursor':value['cursor'],'refreshed_at':value['refreshed_at']})
            if self.matches(value['snapshot']):break
            time.sleep(.3)
        else:raise GateError('actual periodic LDAP reconciliation did not repair state while the event tail was incomplete')
        self.company_api();put(self.secret/'incomplete-periodic-observations.json',observations)
        current=self.read_files()['active'];require(current['raw']==visible,'incomplete tail changed during producer pause')
        tx.restore();self.resume()
        latest=self.emitted(tx.maximum);self.converge(latest)
        self.summary['checks']={'actual_real_record_without_newline_not_committed':True,'periodic_authoritative_LDAP_reconcile_without_new_complete_event':True,
            'actual_company_API_converged_while_tail_incomplete':True,'completed_tail_and_queued_real_event_caught_up':True}

    def rotation(self,baseline):
        self.transaction=Journal(self);tx=self.transaction
        tx.dirty=True;os.replace(self.journal,self.rotated);tx.write('active',b'',tx.before['active'])
        require(self.journal.stat().st_ino!=tx.before['active']['inode'] and self.rotated.stat().st_ino==tx.before['active']['inode'],
                'actual journal inode rotation not established')
        self.change('nan_mail_peer','displayName','ANAS Journal real inode rotation')
        self.resume();latest=self.emitted(tx.maximum);self.converge(latest)
        self.summary['checks']={'actual_active_to_dot1_inode_rotation':True,'original_producer_continued_sequence':True,
                               'same_running_consumer_read_rotated_journal':True,'actual_company_API_converged':True}

    def retention_gap(self,baseline):
        self.paused_mail=True;self.fixture.command(['pause',self.saved['mail']['Id']],timeout=15)
        baseline=self.sql()['cursor']
        self.change('nan_mail_peer','displayName','ANAS Journal omitted person event')
        first=self.emitted(baseline)
        self.change('nan_mail_user','department','ANAS Journal retained other person event')
        self.emitted(first);self.transaction=Journal(self);tx=self.transaction
        last=tx.original[tx.maximum];require(tx.maximum>baseline+1,'real retention gap is not wider than the consumer cursor')
        require(json.loads(last)['dn'].casefold()==self.before['people']['nan_mail_user']['dn'].casefold(),
                'retained last record is not the deliberately different actual person')
        tx.write('active',last+b'\n',tx.before['active']);tx.dirty=True
        if self.rotated.exists():self.rotated.unlink()
        require(min(self.events())>baseline+1 and self.sql()['cursor']==baseline,'actual retention window/cursor gap not established')
        self.fixture.command(['unpause',self.saved['mail']['Id']],timeout=15);self.paused_mail=False
        self.converge(tx.maximum)
        self.change('nan_mail_peer','department','ANAS Journal concurrent retained gap recovery')
        tx.restore();self.resume();latest=self.emitted(tx.maximum);self.converge(latest)
        self.summary['checks']={'actual_retention_window_ahead_of_persistent_cursor':True,'same_consumer_process_resumed':True,
            'omitted_person_and_retained_other_person_both_reconciled':True,'new_cursor_committed_after_final_authoritative_state':True,
            'actual_concurrent_audit_event_preserved':True}

    def execute(self):
        failure=None
        try:
            baseline=self.stable_baseline()
            {'restart-duplicate-burst':self.restart_duplicate_burst,'incomplete-periodic':self.incomplete_periodic,
             'rotation':self.rotation,'retention-gap':self.retention_gap}[self.a.case](baseline)
            self.summary['passed']=True
        except BaseException as error:
            failure=error;self.summary['passed']=False
            self.summary['failure']=str(error) if isinstance(error,(GateError,self.helper.GateError)) else type(error).__name__
        finally:
            try:
                if self.transaction is not None:self.transaction.restore()
            except BaseException as error:
                failure=failure or error;self.summary['journal_cleanup_failure']=str(error) if isinstance(error,GateError) else type(error).__name__
            # Resume exact immutable owners even when a fuller file/content
            # check failed. Volatile inspect fields never prevent unpause.
            try:self.resume()
            except BaseException as error:
                failure=failure or error;self.summary['resume_failure']=str(error) if isinstance(error,GateError) else type(error).__name__
            if self.before is not None:
                try:
                    before_restore=max(self.events())
                    result=self.ldap('restore');self.expected={name:row['public'] for name,row in result['people'].items()}
                    latest=self.emitted(before_restore) if self.ldap_changed else max(self.events())
                    self.converge(latest)
                    self.summary['original_directory_fields_restored_and_visible']=True
                except BaseException as error:
                    failure=failure or error;self.summary['directory_cleanup_failure']=str(error) if isinstance(error,(GateError,self.helper.GateError)) else type(error).__name__
            try:
                for name in self.saved:
                    item=self.owner(name);require(item['State']['Running'] and not item['State'].get('Paused'),'owned container remained paused or stopped')
                require(self.owner('samba_dc_anchor')['State']['StartedAt']==self.saved['samba_dc_anchor']['State']['StartedAt']
                        and self.owner('samba_dc')['State']['StartedAt']==self.saved['samba_dc']['State']['StartedAt'],
                        'producer or directory restarted and invalidated preservation proof')
                self.summary['producer_and_LDAP_never_restarted']=True
                self.summary['all_owned_test_containers_resumed']=True
                deadline=time.monotonic()+90
                while True:
                    health=[self.owner(name)['State'] for name in self.saved]
                    if all(item['Running'] and not item.get('Paused') and item.get('Health',{}).get('Status','healthy')=='healthy' for item in health):break
                    require(time.monotonic()<deadline,'resumed owned services did not become healthy');time.sleep(.5)
                self.summary['all_owned_test_containers_healthy']=True
            except BaseException as error:
                failure=failure or error;self.summary['final_runtime_failure']=str(error) if isinstance(error,GateError) else type(error).__name__
            if failure:self.summary['passed']=False
            put(self.a.output/'summary.json',self.summary)
        print(json.dumps(self.summary),flush=True);return 1 if failure else 0


def main():
    os.umask(0o077);parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--case',choices=['restart-duplicate-burst','incomplete-periodic','rotation','retention-gap'],required=True)
    for name in ['fixture','state','output','helper']:parser.add_argument('--'+name,type=Path,required=True)
    parser.add_argument('--helper-sha256',required=True);args=parser.parse_args()
    try:return Run(args).execute()
    except BaseException as error:
        print(json.dumps({'passed':False,'phase':'fixture-guard','error_type':type(error).__name__}),flush=True);return 1


if __name__=='__main__':raise SystemExit(main())
