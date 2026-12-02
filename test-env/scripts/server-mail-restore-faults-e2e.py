#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-086
"""Faults in a real, isolated Mail backup restore; never change the source backup.

Runtime owns the guest and the exclusive service lease. Every case receives a
new backup clone and target workspace. Raw command output and Docker inspection
are private. A structural restore result is retained separately from activation
and Mail authorization results; it is never silently relabelled as usable mail.
"""
from pathlib import Path
import argparse
import hashlib
import importlib.util
import json
import os
import re
import signal
import stat
import subprocess
import sys
import threading
import time
import yaml


class GateError(RuntimeError):
    pass


def require(condition, message):
    if not condition:
        raise GateError(message)


def digest(path):
    value = hashlib.sha256()
    with Path(path).open('rb') as source:
        for part in iter(lambda: source.read(1024 * 1024), b''):
            value.update(part)
    return value.hexdigest()


def no_symlinks(path):
    for parent in [Path(path), *Path(path).parents]:
        require(not parent.is_symlink(), 'symlink in guarded control path')


def write_json(path, value):
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    os.fchmod(fd, 0o600)
    with os.fdopen(fd, 'w') as output:
        json.dump(value, output, indent=2)
        output.write('\n')


def private_json(path):
    no_symlinks(path)
    info = path.stat()
    require(stat.S_ISREG(info.st_mode) and info.st_uid == os.geteuid()
            and info.st_mode & 0o077 == 0 and info.st_nlink == 1 and info.st_size <= 1048576,
            'unsafe private fixture input')
    return json.loads(path.read_text())


def tree_signature(root):
    """Private in-memory comparison only; never publish hashes of saved secrets."""
    info = root.lstat()
    rows = [('.', stat.S_IFMT(info.st_mode), stat.S_IMODE(info.st_mode), info.st_uid, info.st_gid, None)]
    for directory, dirs, files in os.walk(root, followlinks=False):
        for name in sorted(dirs + files):
            path = Path(directory) / name
            info = path.lstat()
            kind = stat.S_IFMT(info.st_mode)
            content = digest(path) if stat.S_ISREG(info.st_mode) else os.readlink(path) if stat.S_ISLNK(info.st_mode) else None
            rows.append((str(path.relative_to(root)), kind, stat.S_IMODE(info.st_mode), info.st_uid, info.st_gid, content))
    return sorted(rows)


def public_command(code, doc, elapsed):
    verify=doc.get('verify')
    safe_verify=None if not isinstance(verify,dict) else {
        'ok':verify.get('ok'),'checked':verify.get('checked'),
        'problem_codes':[p.get('code') for p in verify.get('problems',[]) if isinstance(p,dict)]}
    return {'exit_code': code, 'ok': doc.get('ok'),
            'error_code': (doc.get('error') or {}).get('code'),
            'verify': safe_verify, 'elapsed_seconds': round(elapsed, 3)}


IDENTITY_WRAPPER = r'''#!/usr/bin/python3
from pathlib import Path
import json,os,subprocess,sys
root=Path(__file__).resolve().parent
cfg=json.loads((root/'identity-config.json').read_text())
args=sys.argv[1:]
project=''
for index,arg in enumerate(args[:-1]):
    if arg in ('-p','--project-name'):project=args[index+1]
if project==cfg['prefix']+'mail' and 'compose' in args and 'up' in args and not (root/'injected.json').exists():
    # Only the target's first real Mail start is intercepted. PostgreSQL and AD
    # were restored and started by Core; this does not fabricate authorization.
    dbname=cfg['database']
    docker=cfg['docker']
    p=subprocess.run([docker,'inspect',cfg['prefix']+'postgres'],capture_output=True)
    if p.returncode:sys.exit(91)
    records=json.loads(p.stdout)
    item=records[0]
    owner=(item['Config'].get('Labels') or {}).get('com.docker.compose.project.working_dir','')
    if not item['State']['Running'] or not owner.startswith(cfg['workspace']+'/.anas/deployments/'):sys.exit(92)
    identity=cfg['identity']
    sql="""BEGIN;
LOCK TABLE mail.mailbox IN EXCLUSIVE MODE;
DO $fault$
BEGIN
 IF (SELECT count(*) FROM mail.mailbox WHERE id='%s' AND kind='additional' AND owner_anchor='%s' AND state='active')<>1 THEN
  RAISE EXCEPTION 'restore fixture mailbox binding changed';
 END IF;
 IF (SELECT count(*) FROM mail.person WHERE anchor IN ('%s','%s') AND directory_state='enabled')<>2 THEN
  RAISE EXCEPTION 'restore fixture needs two enabled real persons';
 END IF;
 UPDATE mail.mailbox SET owner_anchor='%s' WHERE id='%s';
END $fault$;
COMMIT;
"""%(identity['mailbox_id'],identity['owner_anchor'],identity['owner_anchor'],identity['other_owner_anchor'],identity['other_owner_anchor'],identity['mailbox_id'])
    p=subprocess.run([docker,'exec','-i',cfg['prefix']+'postgres','sh','-c',
        'PGPASSWORD="$POSTGRES_PASSWORD" exec psql -X -w -v ON_ERROR_STOP=1 -h 127.0.0.1 -U "$POSTGRES_USER" -d "$1"','sh',dbname],input=sql.encode(),capture_output=True)
    (root/'identity-inject.stdout').write_bytes(p.stdout)
    (root/'identity-inject.stderr').write_bytes(p.stderr)
    if p.returncode:sys.exit(93)
    fd=os.open(root/'injected.json',os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o600)
    with os.fdopen(fd,'w') as f:json.dump({'target_mail_up_reached':True,'one_existing_additional_owner_changed':True,'directory_unchanged':True},f)
os.execv(cfg['docker'],[cfg['docker'],*args])
'''


class Run:
    def __init__(self, args):
        self.a = args
        self.suffix = args.vm_id.removeprefix('anas-mail-lab-')
        self.scope = Path('/var/lib/anas-mail-go-test-' + self.suffix)
        self.fsroot = self.scope / 'formal-r1'
        self.source = self.fsroot / 'casdoor/workspace'
        self.prefix = 'mfc' + self.suffix[:6] + '_'
        self.case = args.case
        self.attempt = args.attempt
        require(re.fullmatch(r'r[1-9][0-9]{0,2}',self.attempt),'invalid restore attempt identifier')
        retry_suffix = '' if self.attempt == 'r1' else '-' + self.attempt
        self.root = self.fsroot / 'casdoor' / ('restore-r036-' + self.case + retry_suffix)
        self.target = self.root / 'workspace'
        self.target_prefix = 'mf36' + {'secret':'s','file':'f','database':'d','identity':'i'}[self.case] + self.suffix[:6] + ('_' if self.attempt == 'r1' else '_' + self.attempt + '_')
        self.original = args.backup_dest / args.backup_id
        self.clone_dest = self.root / 'backups'
        self.clone = self.clone_dest / args.backup_id
        self.env = {k:v for k,v in os.environ.items() if not k.startswith(('ANAS_','MAIL_','DOCKER_'))
                    and k.lower() not in ('http_proxy','https_proxy','all_proxy')}
        self.env.update(DOCKER_HOST='unix://' + str(args.docker_socket),
                        DOCKER_CONFIG=str(self.fsroot / 'casdoor/docker-client'),
                        PATH=str(args.docker.parent) + ':/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin',
                        ANAS_RUNTIME_ENTRY_IP='10.0.2.15')
        self.counter = 0
        self.clone_subvolumes = {}
        self.expected_fault_changes = {}
        self.guard()
        if args.verify_identity:
            require(self.case=='identity' and self.root.is_dir(),'identity preparation is required first')
            self.summary=private_json(self.root/'summary.json')
            require(self.summary.get('passed') is None and self.summary.get('core_sha256')==args.core_sha256
                    and self.summary.get('workspace')==str(self.target) and self.summary.get('attempt','r1')==self.attempt,
                    'identity preparation does not match this probe')
            self.private=self.root/'private-verify'
            require(not self.private.exists(),'identity verification already attempted; preserve its evidence')
            self.private.mkdir(mode=0o700)
        else:
            require(not self.root.exists(), 'case directory already exists; preserve it and select a separately reviewed retry')
            self.root.mkdir(mode=0o700)
            self.private = self.root / 'private'
            self.private.mkdir(mode=0o700)
            self.summary = {'schema':'anas.mail-restore-faults/v1','case':self.case,'vm_id':args.vm_id,
                            'attempt':self.attempt,'core_sha256':args.core_sha256,'workspace':str(self.target),
                            'source_backup_unchanged':False,'passed':False,'failure':None,'observations':{}}

    def read_command(self, args, timeout=30):
        proc = subprocess.run([str(x) for x in args], env=self.env, capture_output=True, timeout=timeout)
        require(proc.returncode == 0, 'read-only fixture guard failed')
        return proc.stdout

    def docker(self, *args):
        return self.read_command([self.a.docker, *args])

    def guard(self):
        require(sys.platform == 'linux' and os.geteuid() == 0, 'root in owned Linux guest required')
        require(re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}', self.a.vm_id), 'invalid guest identity')
        require(Path('/var/lib/cloud/data/instance-id').read_text().strip() == self.a.vm_id,
                'wrong cloud-init guest identity')
        require(Path('/sys/firmware/qemu_fw_cfg').exists(), 'QEMU guest required')
        expected_inputs = Path('/opt/anas-mail-formal-' + self.suffix)
        require(self.a.core == expected_inputs / 'bin/anas' and self.a.module_root == expected_inputs / 'modules',
                'Core and modules must be this guest frozen inputs')
        require(self.a.docker == Path('/opt/anas-mail-go-test-' + self.suffix + '/bin/docker'), 'wrong Docker wrapper')
        require(self.a.docker_socket == Path('/run/anas-mail-test-' + self.suffix + '.sock')
                and self.a.docker_socket.is_socket(), 'wrong isolated Docker socket')
        require(re.fullmatch(r'[a-f0-9]{64}', self.a.core_sha256) and digest(self.a.core) == self.a.core_sha256,
                'Core ELF changed from frozen input')
        require(re.fullmatch(r'[a-f0-9]{64}', self.a.docker_sha256) and digest(self.a.docker) == self.a.docker_sha256,
                'Docker wrapper changed from frozen input')
        require(self.a.backup_dest.is_absolute() and self.a.backup_dest.is_relative_to(self.fsroot)
                and re.fullmatch(r'[A-Za-z0-9._:-]{1,128}',self.a.backup_id)
                and self.a.backup_id not in {'.','..'}, 'backup outside owned filesystem')
        require(all(path.resolve()==path for path in [self.a.backup_dest,self.original,self.root,self.clone_dest,self.clone]),
                'backup or clone path is not canonical')
        for path in [self.a.core,self.a.module_root,self.a.docker,self.a.docker_socket,self.a.backup_dest,
                     self.original,self.source,self.root,self.target]:no_symlinks(path)
        require(self.original.is_dir() and self.source.is_dir(), 'source backup or workspace missing')
        info=json.loads(self.docker('info','--format','{{json .}}'))
        require(Path(info['DockerRootDir']) == self.scope / 'docker', 'wrong isolated Docker data root')
        fs=json.loads(self.read_command(['findmnt','--json','--target',self.fsroot,'-o','TARGET,SOURCE,FSTYPE']))['filesystems'][0]
        require(fs['target']==str(self.fsroot) and fs['fstype']=='btrfs' and re.fullmatch(r'/dev/loop[0-9]+',fs['source']),
                'exact owned Btrfs loop mount required')
        backing=self.read_command(['losetup','--noheadings','--output','BACK-FILE',fs['source']]).decode().strip()
        require(Path(backing)==self.scope/'formal-r1.btrfs','loop backing belongs to another scope')
        if self.a.verify_identity:
            names=self.docker('ps','--format','{{.Names}}').decode().split()
            require(names and all(n.startswith(self.target_prefix) for n in names),'identity target must hold the exclusive running lease')
        else:
            require(not self.docker('ps','-q').strip(), 'exclusive restore lease requires all source services stopped')
            require(not any(n.startswith(self.target_prefix) for n in self.docker('ps','-a','--format','{{.Names}}').decode().split()),
                    'target container prefix already exists')

    def save(self):
        write_json(self.root/'summary.json',self.summary)

    def command(self,label,args,timeout=900,env=None,stdin=None):
        self.counter+=1
        stem=self.private/(f'{self.counter:02d}-'+label)
        print(json.dumps({'case':self.case,'phase':label}),flush=True)
        began=time.monotonic()
        with stem.with_suffix('.stdout').open('wb') as out, stem.with_suffix('.stderr').open('wb') as err:
            proc=subprocess.Popen([str(x) for x in args],env=env or self.env,cwd=self.root,
                                  stdin=subprocess.PIPE,stdout=out,stderr=err,start_new_session=True)
            timed_out=False
            try:proc.communicate(input=stdin,timeout=timeout)
            except subprocess.TimeoutExpired:
                timed_out=True;os.killpg(proc.pid,signal.SIGTERM)
                try:proc.wait(timeout=10)
                except subprocess.TimeoutExpired:os.killpg(proc.pid,signal.SIGKILL);proc.wait(timeout=10)
        elapsed=time.monotonic()-began
        write_json(stem.with_suffix('.execution.json'),{'exit_code':proc.returncode,'elapsed_seconds':round(elapsed,3),'timed_out':timed_out})
        require(not timed_out,'outer command timeout; retain failed result and inspect owned processes')
        return proc.returncode,stem.with_suffix('.stdout').read_bytes(),elapsed

    def core(self,label,*args,check=True,env=None,timeout=900):
        code,raw,elapsed=self.command(label,[self.a.core,*args],timeout=timeout,env=env)
        doc=json.loads(raw)
        require(isinstance(doc,dict),'Core did not return its JSON object')
        if check:require(code==0 and doc.get('ok') is True,label+' failed; see private command output')
        return code,doc,elapsed

    def records(self):
        ids=self.docker('ps','-aq').decode().split()
        if not ids:return []
        rows=json.loads(self.docker('inspect',*ids))
        selected=[]
        for item in rows:
            name=item['Name'].removeprefix('/')
            if not name.startswith(self.target_prefix):continue
            directory=Path((item['Config'].get('Labels') or {}).get('com.docker.compose.project.working_dir','/'))
            require(directory.resolve()==directory and directory.is_relative_to(self.target/'.anas/deployments'),
                    'target container ownership does not match target workspace')
            selected.append(item)
        return selected

    def no_mail_access(self):
        rows=self.records()
        running=[r['Name'].removeprefix('/') for r in rows if r['State']['Running']]
        require(not any(n in {self.target_prefix+'mail',self.target_prefix+'mail_dms',self.target_prefix+'mail_webmail'} for n in running),
                'failed restoration left Mail access services running')
        return {'mail_service_running':False,'dms_running':False,'webmail_running':False}

    def subvolume_info(self,path):
        no_symlinks(path)
        require(path.is_dir() and path.resolve()==path and path.is_relative_to(self.fsroot),
                'saved subvolume is outside the exact owned filesystem')
        raw=self.read_command(['btrfs','subvolume','show',path]).decode()
        fields={}
        for line in raw.splitlines():
            match=re.fullmatch(r'\s*(UUID|Parent UUID|Subvolume ID):\s*(\S+)\s*',line)
            if match:
                require(match[1] not in fields,'duplicate Btrfs subvolume metadata field')
                fields[match[1]]=match[2]
        uuid_pattern=r'[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}'
        require(re.fullmatch(uuid_pattern,fields.get('UUID',''))
                and (fields.get('Parent UUID')=='-' or re.fullmatch(uuid_pattern,fields.get('Parent UUID','')))
                and fields.get('Subvolume ID','').isdigit() and int(fields['Subvolume ID'])>=256,
                'unrecognized actual Btrfs subvolume identity')
        ro=self.read_command(['btrfs','property','get','-ts',path,'ro']).decode().strip()
        require(ro in {'ro=true','ro=false'},'unrecognized Btrfs read-only property')
        return {'id':int(fields['Subvolume ID']),'uuid':fields['UUID'],
                'parent_uuid':fields['Parent UUID'],'readonly':ro=='ro=true'}

    def clone_boundary(self,name,readonly=None):
        pair=self.clone_subvolumes[name]
        source=self.subvolume_info(self.original/name)
        clone=self.subvolume_info(self.clone/name)
        require(source==pair['source'],'original saved subvolume metadata changed')
        require(all(clone[key]==pair['clone'][key] for key in ['id','uuid','parent_uuid'])
                and clone['id']!=source['id'] and clone['uuid']!=source['uuid']
                and clone['parent_uuid']==source['uuid'],'fault clone is not the independently owned snapshot')
        if readonly is not None:require(clone['readonly'] is readonly,'fault clone read-only property differs')
        return clone

    def clone_backup(self):
        self.clone_dest.mkdir(mode=0o700)
        self.clone.mkdir(mode=0o700)
        for child in sorted(self.original.iterdir()):
            if child.name in {'data','userdata'}:continue
            code,_,_=self.command('clone-metadata-'+child.name,
                ['cp','-a','--reflink=always','--',child,self.clone/child.name])
            require(code==0,'reflink backup metadata clone failed')
        for name in ['data','userdata']:
            source=self.subvolume_info(self.original/name)
            require(source['readonly'],'actual saved data must remain a read-only Btrfs subvolume')
            code,_,_=self.command('snapshot-clone-'+name,
                ['btrfs','subvolume','snapshot',self.original/name,self.clone/name])
            require(code==0,'independent Btrfs backup clone failed')
            self.clone_subvolumes[name]={'source':source,'clone':self.subvolume_info(self.clone/name)}
            self.clone_boundary(name,readonly=False)
        info=self.original.stat()
        os.chown(self.clone,info.st_uid,info.st_gid)
        self.clone.chmod(stat.S_IMODE(info.st_mode))
        require(tree_signature(self.clone)==tree_signature(self.original),
                'fault clone differs before injection in saved bytes, types, modes or owners')
        self.summary['observations']['backup_clone']={'method':'ordinary metadata copy plus independent Btrfs data/userdata snapshots',
            'saved_tree_equal_before_injection':True,'subvolumes_before_injection':self.clone_subvolumes}
        self.save()
        self.core('target-init','init',self.target,'--module-root',self.a.module_root,'-y','--json')

    def mutate_file(self,relative,content):
        relative=Path(relative)
        source=self.original/relative;target=self.clone/relative
        no_symlinks(source);no_symlinks(target)
        require(source.is_file() and target.is_file(),'fault target is not a regular backup file')
        if relative.parts[0] in {'data','userdata'}:
            # Btrfs preserves inode numbers across independent snapshots. The
            # independently observed subvolume ID/UUID is the boundary here.
            self.clone_boundary(relative.parts[0],readonly=False)
        else:
            require((source.stat().st_dev,source.stat().st_ino)!=(target.stat().st_dev,target.stat().st_ino),
                    'fault clone aliases the original inode')
        old=stat.S_IMODE(target.stat().st_mode)
        target.chmod(0o600);target.write_bytes(content);target.chmod(old)
        self.expected_fault_changes[str(relative)]={'operation':'replace','content':hashlib.sha256(content).hexdigest()}

    def verify_fault_only(self):
        source={row[0]:row for row in tree_signature(self.original)}
        clone={row[0]:row for row in tree_signature(self.clone)}
        changed={path for path in source.keys()|clone.keys() if source.get(path)!=clone.get(path)}
        require(changed==set(self.expected_fault_changes),'backup clone has an unexpected or missing injected difference')
        for path,expected in self.expected_fault_changes.items():
            if expected['operation']=='delete':
                require(path in source and path not in clone,'selected fault file was not removed')
            else:
                require(path in source and path in clone and source[path][:5]==clone[path][:5]
                        and clone[path][5]==expected['content'],'selected fault changed more than its intended file bytes')
        self.summary['observations']['backup_clone']['only_requested_fault_differs_before_restore']=True
        self.summary['observations']['backup_clone']['faults']=[{'path':path,'operation':item['operation']}
            for path,item in sorted(self.expected_fault_changes.items())]

    def restore(self):
        self.verify_fault_only()
        for name in ['data','userdata']:
            self.clone_boundary(name,readonly=False)
            code,_,_=self.command('seal-clone-'+name,['btrfs','property','set','-ts',self.clone/name,'ro','true'])
            require(code==0,'fault clone could not restore the original read-only subvolume semantics')
            self.clone_boundary(name,readonly=True)
        self.summary['observations']['backup_clone']['data_readonly_before_restore']=True
        self.summary['observations']['backup_clone']['userdata_readonly_before_restore']=True
        result=self.core('restore','backup','restore','--from',self.clone_dest,'--backup-id',self.a.backup_id,
                         '-w',self.target,'-y','--json',check=False,timeout=1800)
        self.summary['observations']['restore']=public_command(*result)
        self.save()
        return result

    def rebind(self):
        for key in ['container_prefix','network_prefix']:
            self.core('target-'+key,'config','set','-w',self.target,'--root',self.a.module_root,'--defer',
                      'global.'+key,self.target_prefix,'--json')
        for phase in ['lock','plan','render']:
            self.core('target-'+phase,phase,'-w',self.target,'--module-root',self.a.module_root,'--json')

    def apply(self,env=None):
        result=self.core('target-apply','apply','-w',self.target,'--module-root',self.a.module_root,
                         '--no-snapshot','--allow-risky','-y','--json',check=False,env=env,timeout=1800)
        self.summary['observations']['apply']=public_command(*result);self.save()
        return result

    def missing_secret(self):
        before=tree_signature(self.target)
        path=self.clone/'meta/secrets.yml';no_symlinks(path);require(path.is_file(),'Secret metadata absent before injection')
        parent_mode=stat.S_IMODE(path.parent.stat().st_mode)
        try:path.parent.chmod(0o700);path.unlink()
        finally:path.parent.chmod(parent_mode)
        self.expected_fault_changes['meta/secrets.yml']={'operation':'delete'}
        code,doc,_=self.restore()
        require(code!=0 and (doc.get('error') or {}).get('code')=='meta_incomplete','missing Secret was not rejected at metadata preflight')
        # Runtime lock bookkeeping is not saved application state.
        paths=['config.yml','config.lock.yml','.anas/secrets.yml','.anas/local-admins.yml','.anas/state/active.yml']
        selected=lambda rows:[r for r in rows if r[0] in paths or r[0]=='data' or r[0].startswith(('data/','userdata/'))]
        require(selected(before)==selected(tree_signature(self.target)),'preflight rejection changed target saved state')
        self.summary['observations']['gate']=self.no_mail_access()
        self.summary['passed']=True

    def corrupt_state(self):
        self.mutate_file('meta/deployment-state.yml',b'\x00invalid restored deployment state\n')
        code,doc,_=self.restore()
        error=doc.get('error') or {}
        require(code!=0 and error.get('code')=='restore_failed' and 'commit restored deployment state' in error.get('message',''),
                'corrupt state did not reach the expected late restoration failure')
        require((self.target/'config.yml').is_file() and any((self.target/'data').iterdir()),'fault did not occur after actual data restoration')
        guards=[p for p in (self.target/'.anas/state/deployments').glob('*.yml') if 'data_restore_source:' in p.read_text()]
        require(guards,'failed restoration has no persistent start guard')
        code,start,_=self.core('guarded-start','start','-w',self.target,'--json',check=False)
        require(code!=0 and (start.get('error') or {}).get('code')=='data_restore_incomplete','start did not report the restoration guard')
        blocked_at=None
        commands=[('target-'+key,['config','set','-w',self.target,'--root',self.a.module_root,'--defer','global.'+key,self.target_prefix,'--json'])
                  for key in ['container_prefix','network_prefix']]
        commands += [(phase,[phase,'-w',self.target,'--module-root',self.a.module_root,'--json']) for phase in ['lock','plan','render']]
        for label,arguments in commands:
            code,result,elapsed=self.core(label,*arguments,check=False)
            self.summary['observations'][label]=public_command(code,result,elapsed)
            if code!=0:
                require((result.get('error') or {}).get('code')=='data_restore_incomplete','activation preparation failed for a reason other than the restoration guard')
                blocked_at=label;break
        if blocked_at is None:
            code,applied,_=self.apply()
            require(code!=0 and (applied.get('error') or {}).get('code')=='data_restore_incomplete','apply bypassed the restoration guard')
            blocked_at='apply'
        self.summary['observations']['gate']={**self.no_mail_access(),'persistent_guard':True,'start_code':'data_restore_incomplete',
                                               'activation_blocked_at':blocked_at,'activation_error_code':'data_restore_incomplete'}
        self.summary['passed']=True

    def pg_relative(self):
        # Formal Core stop uses Compose down: the source containers no longer
        # exist. Preserve the actual pre-stop layout and bind its immutable
        # image to the independently captured backup inventory instead.
        path=self.a.source_pg_info
        require(path is not None and path.is_absolute() and path.resolve()==path
                and path.is_relative_to(self.scope/'r037'),'actual private pre-stop PG observation required')
        info=private_json(path)
        require(info.get('source_workspace')==str(self.source) and info.get('source_relative')=='postgres'
                and info.get('destination')=='/var/lib/postgresql'
                and re.fullmatch(r'[a-f0-9]{64}',info.get('source_container_id','')),
                'actual pre-stop PG ownership differs')
        image=info.get('image','');require(re.fullmatch(r'sha256:[a-f0-9]{64}',image),'actual pre-stop PG image absent')
        pgdata=Path(info['settings']['data_directory']);destination=Path(info['destination'])
        require(pgdata.is_absolute() and '..' not in pgdata.parts and pgdata.is_relative_to(destination),'actual PG data path escapes its saved mount')
        inventory_path=self.original/'meta/compose-images.yml';no_symlinks(inventory_path)
        require(inventory_path.is_file() and inventory_path.stat().st_size<=1048576,'actual Core image inventory absent')
        inventory=yaml.safe_load(inventory_path.read_text());require(isinstance(inventory,dict) and isinstance(inventory.get('services'),list),'invalid actual image inventory')
        rows={}
        for row in inventory['services']:
            key=(row['module'],row['service']);require(key not in rows,'duplicate saved image identity');rows[key]=row['id']
        require(rows.get(('postgres','anas_postgres'))==image and rows.get(('postgres','anas_postgres_provision'))==image,
                'actual saved PG image differs from pre-stop observation')
        relative=Path('data')/info['source_relative']/pgdata.relative_to(destination)/'PG_VERSION'
        no_symlinks(self.original/relative);require((self.original/relative).resolve()==self.original/relative,'saved PG_VERSION path differs')
        self.database_observation_context={'image':image,'source':str(self.target/'data'/info['source_relative']),
                                           'destination':info['destination']}
        self.summary['observations']['database_layout_from_actual_pre_stop_and_saved_image_chain']=True
        return relative

    def observe_database_apply(self):
        # Core deliberately removes a failed candidate during compensation.
        # Capture only the exact target PG while it exists, without sharing the
        # foreground command counter or mutating its lifecycle.
        private=self.private/'database-lifecycle';private.mkdir(mode=0o700)
        expected=self.database_observation_context
        stopped=threading.Event()
        observed={'container_ids':[],'version_mismatch':False,'last_health':None,
                  'mail_access_observed':False,'guard_failure':False,'read_races':0}
        def watch():
            sequence=0;previous={}
            while not stopped.is_set():
                try:
                    rows=self.records()
                    if any(row['State']['Running'] and row['Name'].removeprefix('/') in
                           {self.target_prefix+'mail',self.target_prefix+'mail_dms',self.target_prefix+'mail_webmail'} for row in rows):
                        observed['mail_access_observed']=True
                    for row in rows:
                        if row['Name'].removeprefix('/')!=self.target_prefix+'postgres':continue
                        labels=row['Config'].get('Labels') or {}
                        require(labels.get('com.docker.compose.service')=='anas_postgres'
                                and row['Image']==expected['image'],'observed PostgreSQL service or immutable image differs')
                        mounts=[item for item in row['Mounts'] if item['Destination']==expected['destination']]
                        require(len(mounts)==1 and mounts[0]['Type']=='bind'
                                and mounts[0]['Source']==expected['source'] and mounts[0]['RW'] is True,
                                'observed PostgreSQL does not use this exact restored data mount')
                        no_symlinks(Path(mounts[0]['Source']))
                        container=row['Id']
                        if container not in observed['container_ids']:observed['container_ids'].append(container)
                        health=row['State'].get('Health',{}).get('Status')
                        observed['last_health']=health
                        result=subprocess.run([str(self.a.docker),'logs','--tail','300',container],env=self.env,
                                              capture_output=True,timeout=10)
                        if result.returncode:
                            observed['read_races']+=1
                            continue
                        native=result.stdout+result.stderr
                        mismatch=(b'database files are incompatible with server' in native
                                  or b'initialized by PostgreSQL version 0' in native)
                        observed['version_mismatch']=observed['version_mismatch'] or mismatch
                        current=(row['State']['Running'],health,result.stdout,result.stderr)
                        if previous.get(container)!=current:
                            sequence+=1;stem=private/f'{sequence:04d}'
                            stem.with_suffix('.stdout').write_bytes(result.stdout)
                            stem.with_suffix('.stderr').write_bytes(result.stderr)
                            write_json(stem.with_suffix('.observation.json'),{'container_id':container,
                                'service':'anas_postgres','image':row['Image'],'workspace':str(self.target),
                                'data_mount':mounts[0],'running':row['State']['Running'],'health':health,
                                'version_mismatch':mismatch,'observed_monotonic_ns':time.monotonic_ns()})
                            previous[container]=current
                except GateError as error:
                    if str(error)=='read-only fixture guard failed':observed['read_races']+=1
                    else:
                        observed['guard_failure']=True
                        write_json(private/'guard-failure.json',{'reason':str(error)})
                        return
                except subprocess.TimeoutExpired:
                    observed['read_races']+=1
                except BaseException as error:
                    observed['guard_failure']=True
                    write_json(private/'guard-failure.json',{'type':type(error).__name__})
                    return
                stopped.wait(0.2)
        watcher=threading.Thread(target=watch,name='r036-owned-pg-observer',daemon=True)
        watcher.start()
        try:result=self.apply()
        finally:
            stopped.set();watcher.join(timeout=45)
            write_json(private/'summary.json',observed)
            require(not watcher.is_alive(),'read-only database observer did not stop within its bound')
        require(not observed['guard_failure'],'live database observation crossed its ownership boundary')
        return result,observed

    def corrupt_database(self):
        relative=self.pg_relative();require(re.fullmatch(rb'[0-9]+\n?',(self.original/relative).read_bytes()),'unexpected original PG_VERSION')
        self.mutate_file(relative,b'0\n')
        code,doc,_=self.restore()
        self.summary['observations']['corrupted_pg_version_restored']=(self.target/relative).read_bytes()==b'0\n'
        if code==0:
            require(doc.get('ok') is True and (doc.get('verify') or {}).get('ok') is True,'structural restore did not report its documented verification result')
            require(self.summary['observations']['corrupted_pg_version_restored'],'actual corrupted PG_VERSION was not installed in the target')
            require(not self.docker('ps','-q').strip(),'structural restore unexpectedly started a service')
            self.rebind();(apply_code,applied,_),observed=self.observe_database_apply()
            self.summary['observations']['activation_rejected']=apply_code!=0 and applied.get('ok') is not True
            require(self.summary['observations']['activation_rejected'],'database validation failed but actual activation reported success')
            error=applied.get('error') or {};detail=error.get('detail') or {};primary=detail.get('primary') or {}
            require(error.get('code')=='start_failed' and primary.get('module')=='postgres'
                    and 'postgres hook credential_probe failed for credential postgres.superuser' in primary.get('message',''),
                    'actual Core activation did not fail at the observed PostgreSQL credential barrier')
            require(observed['container_ids'],'database fault did not reach the exact restored PostgreSQL service')
            mismatch=observed['version_mismatch']
            self.summary['observations']['database_fault_reached']=mismatch
            self.summary['observations']['postgres_health']=observed['last_health']
            require(mismatch,'target PostgreSQL did not report the injected version mismatch')
            require(not observed['mail_access_observed'],'Mail access services started during failed database activation')
            self.summary['observations']['database_lifecycle']={'exact_restored_data_mount_and_saved_image_observed':True,
                'version_mismatch_captured_before_Core_compensation':True,'observed_postgres_container_count':len(observed['container_ids']),
                'core_failure_phase':'postgres credential_probe','core_error_code':'start_failed',
                'mail_access_observed_during_activation':False,'observer_read_races':observed['read_races'],
                'core_candidate_stop_succeeded':any(item.get('phase')=='candidate_stop' and item.get('status')=='succeeded'
                    for item in detail.get('recovery',[]) if isinstance(item,dict))}
            self.summary['observations']['gate']=self.no_mail_access()
            self.summary['observations']['restore_semantics']={'structural_restore_completed':True,
                'structural_restore_started_services':False,'database_checked_at':'actual supported Core apply',
                'business_recovery_available':False,'actual_database_load_failed_and_Mail_access_blocked':True}
            self.summary['assessment_basis']='Core backup contract defines restore as structural installation without service startup; actual database verification fails at apply, which must report failure and leave dependent Mail unavailable. This does not claim successful business recovery.'
            self.summary['passed']=True
            return
        self.summary['observations']['gate']=self.no_mail_access()
        raise GateError('database restore rejected before activation; confirm that the selected corruption caused this result')

    def identity_prepare(self):
        require(self.a.identity_input is not None and self.a.database is not None,'identity case needs private actual-person bindings and database name')
        require(self.a.identity_input.is_absolute() and self.a.identity_input.resolve()==self.a.identity_input
                and self.a.identity_input.is_relative_to(self.scope),'identity input outside owned scope')
        identity=private_json(self.a.identity_input)
        require(identity.get('schema')=='anas.mail-restore-identity-input/v1','invalid identity fixture schema')
        for field in ['mailbox_id','owner_anchor','other_owner_anchor']:
            require(re.fullmatch(r'[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}',identity.get(field,'')),'invalid identity fixture binding')
        require(identity['owner_anchor']!=identity['other_owner_anchor'],'identity fixture needs two different real persons')
        require(re.fullmatch(r'[a-z][a-z0-9_]{0,62}',self.a.database),'invalid fixture database')
        code,_,_=self.restore();require(code==0,'uncorrupted identity fixture could not restore')
        self.rebind()
        wrapper=self.private/'identity-wrapper';wrapper.mkdir(mode=0o700)
        write_json(wrapper/'identity-config.json',{'docker':str(self.a.docker),'prefix':self.target_prefix,'workspace':str(self.target),
                   'database':self.a.database,'identity':{k:identity[k] for k in ['mailbox_id','owner_anchor','other_owner_anchor']}})
        (wrapper/'docker').write_text(IDENTITY_WRAPPER);(wrapper/'docker').chmod(0o700)
        env=dict(self.env,PATH=str(wrapper)+os.pathsep+self.env['PATH'])
        self.apply(env=env)
        require((wrapper/'injected.json').is_file(),'identity fault did not reach restored PostgreSQL before first Mail start')
        self.summary['observations']['identity_injection']=json.loads((wrapper/'injected.json').read_text())
        self.summary['passed']=None
        self.summary['next']='Fresh actual IAM sessions for both persons and native/issuance probes required; this phase is not an R036 pass.'

    def identity_verify(self):
        args=self.a
        for path in [args.fixture,args.owner_state,args.other_state,args.source_state]:
            require(path is not None and path.is_absolute() and path.resolve()==path
                    and path.is_relative_to(self.scope),'private identity evidence outside owned scope')
        helper_path=args.replay_helper
        inputs=Path('/opt/anas-mail-formal-'+self.suffix)
        require(helper_path is not None and helper_path.is_absolute() and helper_path.resolve()==helper_path
                and (helper_path.is_relative_to(self.scope) or helper_path.is_relative_to(inputs)),
                'shared protocol helper outside frozen guest inputs')
        no_symlinks(helper_path)
        require(re.fullmatch(r'[a-f0-9]{64}',args.replay_helper_sha256 or '')
                and digest(helper_path)==args.replay_helper_sha256,'shared protocol helper changed')
        spec=importlib.util.spec_from_file_location('mail_restore_protocol_probe',helper_path)
        require(spec is not None and spec.loader is not None,'shared protocol helper unavailable')
        helper=importlib.util.module_from_spec(spec);spec.loader.exec_module(helper)
        config=private_json(args.fixture)
        expected={'vm_id':args.vm_id,'scope':str(self.scope),'workspace':str(self.target),'prefix':self.target_prefix,
                  'docker':str(args.docker),'docker_sha256':args.docker_sha256,'core':str(args.core),
                  'core_sha256':args.core_sha256,'docker_host':'unix://'+str(args.docker_socket),
                  'docker_root':str(self.scope/'docker'),'provider':'casdoor','domain':'nan.hlong.wang'}
        require(all(config.get(key)==value for key,value in expected.items()),'identity fixture does not bind this restored target')
        injection=private_json(self.root/'private/identity-wrapper/identity-config.json')
        identity=injection['identity']
        require(config.get('mail_db')==injection['database'],'identity database differs from injected target')
        fixture=helper.Fixture(config,self.root/'identity-api-probes')
        states=[private_json(args.owner_state),private_json(args.other_state)]
        old=private_json(args.source_state)
        for state in states+[old]:
            require(state.get('schema')=='anas.mail-restore-state/v1' and state.get('provider')=='casdoor'
                    and state.get('core_sha256')==args.core_sha256 and state.get('mail_sha256')==config['mail_sha256'],
                    'protocol evidence does not use this frozen production baseline')
            helper.validate_browser(state['browser'],'casdoor')
            control=state['native_source_control']
            require(control['imap']['authenticated'] and control['imap']['inbox_selected'] and control['smtp']['authenticated'],
                    'actual native protocol positive source control is missing')
        require(all(s['source_workspace']==str(self.target) and s['source_prefix']==self.target_prefix for s in states),
                'healthy controls must come from fresh real sessions on the restored target')
        require(old['source_workspace']==str(self.source) and old['source_prefix']==self.prefix
                and old['credential']['mailbox_id']==identity['mailbox_id'],'affected old credential was not captured from the source')
        require(len({s['credential']['mailbox_id'] for s in states+[old]})==3,
                'two unaffected primary controls and one affected additional mailbox required')
        before=fixture.sql(config['mail_db'],"SELECT json_build_object('pg_now',clock_timestamp());")
        began=helper.moment(before['pg_now']).isoformat()
        health=fixture.healthy_dependencies()
        results=[]
        for state,owner,label in zip(states,[identity['owner_anchor'],identity['other_owner_anchor']],['original-owner','other-person']):
            browser=state['browser']
            me=fixture.public(browser,'mail','/api/me')
            require(me['status']==200 and isinstance(me['body'],dict) and me['body'].get('anchor')==owner,
                    label+' fresh actual IAM session does not identify the intended real person')
            response=fixture.public(browser,'mail','/api/mailboxes')
            require(response['status']==200 and isinstance(response['body'],dict),'fresh mailbox list unavailable')
            boxes=response['body'].get('mailboxes')
            require(isinstance(boxes,list),'actual mailbox list shape differs')
            primary=[b for b in boxes if b.get('id')==state['credential']['mailbox_id']]
            require(len(primary)==1 and primary[0].get('kind')=='primary' and primary[0].get('status')=='ready',
                    label+' unaffected primary mailbox is not ready')
            affected=[b for b in boxes if b.get('id')==identity['mailbox_id']]
            if label=='original-owner':
                require(len(affected)==1 and affected[0].get('status')=='pending','inconsistent additional binding was reported ready')
            else:
                require(not affected,'database-only wrong owner gained a mailbox absent from directory authority')
            native=fixture.native(state['credential'],state['transport'])
            write_json(self.private/(label+'-native-control.json'),native)
            require(native['imap']['tls_verified'] and native['imap']['authenticated'] and native['imap']['inbox_selected']
                    and native['smtp']['tls_verified'] and native['smtp']['authenticated'] and native['actual_message_sent'] is False,
                    label+' real native protocol health control failed')
            denied=fixture.public(browser,'mail','/api/webmail/start',{'mailbox_id':identity['mailbox_id']})
            write_json(self.private/(label+'-issuance-denial.json'),denied)
            require(isinstance(denied['body'],dict) and set(denied['body'])=={'error'}
                    and (denied['status'],denied['body']['error']) in [(401,'credential-denied'),(503,'authorization-unavailable')],
                    label+' inconsistent additional mailbox was not denied at production credential admission')
            results.append({'person':label,'fresh_session_identified':True,'unaffected_primary_ready':True,
                            'actual_imap_readonly_select_passed':True,'actual_smtp_auth_passed':True,
                            'affected_mailbox_pending' if label=='original-owner' else 'affected_mailbox_absent':True,
                            'issuance_status':denied['status'],'issuance_error':denied['body']['error']})
        mailbox=identity['mailbox_id']
        issued=fixture.sql(config['mail_db'],"""SELECT json_build_object(
          'new_credentials',(SELECT count(*) FROM mail.protocol_credential WHERE mailbox_id='%s' AND created_at>='%s'::timestamptz),
          'new_handoffs',(SELECT count(*) FROM mail.webmail_handoff WHERE mailbox_id='%s' AND created_at>='%s'::timestamptz));
        """%(mailbox,began,mailbox,began))
        require(issued=={'new_credentials':0,'new_handoffs':0},'denied probes nevertheless created an affected protocol grant or handoff')
        native=fixture.native(old['credential'],old['transport'])
        write_json(self.private/'affected-old-native.json',native)
        require(all(native[p]['connected'] and native[p]['tls_verified'] and not native[p]['authenticated']
                    and native[p]['denial']=='authentication-failed' for p in ['imap','smtp'])
                and native['actual_message_sent'] is False,'old affected native credential remained usable')
        observed=fixture.metadata(old);write_json(self.private/'affected-old-metadata.json',observed)
        credential=observed['mail']['credential'];session=observed['mail']['session']
        now=helper.moment(observed['mail']['pg_now'])
        remaining={key:(helper.moment(old['credential'][field])-now).total_seconds()
                   for key,field in [('access','expires_at'),('smtp','expires_at'),('refresh','refresh_expires_at')]}
        self.summary['observations']['identity_gate']={'fresh_people':results,'no_affected_issuance_rows':True,
            'dependencies_healthy':all(item['healthy'] for item in health.values()),'directory_authority_unchanged':True,
            'old_native_rejected':True,'old_credential_remaining_seconds':remaining,
            'old_session_explicitly_revoked':session is not None and session['revoked_at'] is not None,
            'old_protocol_parent_revoked':credential is not None and (credential['revoked_at'] is not None or credential['session_revoked_at'] is not None),
            'old_native_is_supplemental_only':'Fresh two-person admission and unaffected native controls establish the identity gate; old-token expiry or restart revocation is recorded separately.'}
        self.summary['shared_protocol_helper_sha256']=args.replay_helper_sha256
        self.summary.pop('next',None);self.summary['passed']=True

    def stop_target(self):
        rows=self.records();running=[r for r in rows if r['State']['Running']]
        if not running:return
        try:self.core('cleanup-target-stop','stop','-w',self.target,'--json',check=False,timeout=300)
        except BaseException:
            self.summary['cleanup_core_stop_unavailable']=True
        remaining=[r['Id'] for r in self.records() if r['State']['Running']]
        if remaining:
            code,_,_=self.command('cleanup-owned-containers',[self.a.docker,'stop','--time','30',*remaining],timeout=180)
            require(code==0,'scoped target cleanup failed')
            self.summary['cleanup_used_exact_container_ids']=True
        require(not any(r['State']['Running'] for r in self.records()),'target still running after scoped cleanup')

    def execute(self):
        original=tree_signature(self.original)
        original_subvolumes={name:self.subvolume_info(self.original/name) for name in ['data','userdata']}
        failure=None
        try:
            if self.a.verify_identity:self.identity_verify()
            else:
                self.clone_backup()
                {'secret':self.missing_secret,'file':self.corrupt_state,'database':self.corrupt_database,'identity':self.identity_prepare}[self.case]()
        except BaseException as error:
            self.summary['passed']=False
            self.summary['failure']=str(error) if isinstance(error,GateError) else type(error).__name__
            failure=error
        finally:
            try:
                unchanged=tree_signature(self.original)==original
                self.summary['source_backup_unchanged']=unchanged
                require(unchanged,'original backup changed during fault injection')
                subvolumes_unchanged=all(self.subvolume_info(self.original/name)==info for name,info in original_subvolumes.items())
                self.summary['source_subvolumes_unchanged']=subvolumes_unchanged
                require(subvolumes_unchanged,'original subvolume identity or read-only property changed during fault injection')
            except BaseException as error:
                self.summary['passed']=False
                self.summary['source_check_failure']=str(error) if isinstance(error,GateError) else type(error).__name__
                failure=failure or error
            # Attempt cleanup even if the source-integrity check itself failed.
            # Only successful preparation deliberately hands the live target to
            # the browser probe owner; verification always closes the lease.
            if not(self.case=='identity' and not self.a.verify_identity and self.summary['passed'] is None):
                try:self.stop_target()
                except BaseException as error:
                    self.summary['passed']=False
                    self.summary['cleanup_failure']=str(error) if isinstance(error,GateError) else type(error).__name__
                    failure=failure or error
            self.save()
        if failure is not None:raise failure


def main():
    os.umask(0o077)
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--case',choices=['secret','file','database','identity'],required=True)
    parser.add_argument('--attempt',default='r1',help='r1 keeps the original target names; r2 and later use separate retained targets')
    parser.add_argument('--vm-id',required=True)
    parser.add_argument('--core',type=Path,required=True);parser.add_argument('--core-sha256',required=True)
    parser.add_argument('--module-root',type=Path,required=True)
    parser.add_argument('--docker',type=Path,required=True);parser.add_argument('--docker-sha256',required=True)
    parser.add_argument('--docker-socket',type=Path,required=True)
    parser.add_argument('--backup-dest',type=Path,required=True);parser.add_argument('--backup-id',required=True)
    parser.add_argument('--database');parser.add_argument('--identity-input',type=Path)
    parser.add_argument('--verify-identity',action='store_true')
    parser.add_argument('--fixture',type=Path)
    parser.add_argument('--owner-state',type=Path);parser.add_argument('--other-state',type=Path)
    parser.add_argument('--source-state',type=Path)
    parser.add_argument('--source-pg-info',type=Path)
    parser.add_argument('--replay-helper',type=Path);parser.add_argument('--replay-helper-sha256')
    args=parser.parse_args()
    run=Run(args)
    try:run.execute()
    except BaseException:
        print(json.dumps({'case':args.case,'passed':False,'failure':run.summary.get('failure') or run.summary.get('cleanup_failure')}),flush=True)
        return 1
    print(json.dumps({'case':args.case,'passed':run.summary['passed'],'summary':str(run.root/'summary.json')}),flush=True)
    return 0


if __name__=='__main__':
    raise SystemExit(main())
