#!/usr/bin/env python3
# TEST_CASES: MAILACCESS-T-014
"""New, label-scoped Mail content fixture; never touches an existing container.

Run on the explicitly authorized host. ROOT must be a newly prepared mail-access
acceptance directory outside every existing container mount. The source DMS
runtime fixture still requires a separate daemon; this fixture instead checks
ownership, creates its own project and exposes no host ports. Logs and secrets
remain separate. No global prune, shared volume, host network or privilege.
"""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import time

root = Path(os.environ['MAIL_ACCESS_TEST_ROOT']).resolve()
label = 'anas.mail-delivery-test='
project = os.environ['MAIL_ACCESS_TEST_PROJECT']
assert root.name.startswith('anas-mail-delivery-test-') and root.owner() == os.environ['USER']
assert root.is_dir() and not root.is_symlink() and not root.stat().st_mode & 0o077
assert project.startswith('ma') and project.replace('-', '').isalnum()
docker = ['docker', '--host', 'unix:///var/run/docker.sock', '--config', str(root/'docker-client')]

def d(*args, check=True, timeout=180):
    p = subprocess.run(docker+list(args), stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=timeout)
    if check and p.returncode:
        raise RuntimeError('own fixture Docker command failed: '+p.stdout.decode(errors='replace')[-2000:])
    return p

# Read-only inventory before creating mounts. No existing private data is read.
for cid in d('ps', '-aq').stdout.decode().split():
    info = json.loads(d('inspect', cid).stdout)[0]
    if info.get('Config',{}).get('Labels',{}).get(label[:-1]) == project:
        continue
    for mount in info.get('Mounts',[]):
        src = mount.get('Source')
        if src:
            source = Path(src).resolve()
            assert root != source and root not in source.parents and source not in root.parents, 'test root overlaps existing mount'

attempt = os.environ.get('MAIL_ACCESS_TEST_ATTEMPT', 'first')
assert attempt.isalnum() and len(attempt) <= 24
fixture = root/('dms-access-'+attempt)
fixture.mkdir(mode=0o700)
for name in ['build','input','mail','state','logs','config','results']:
    (fixture/name).mkdir(mode=0o700)
base = 'ghcr.io/docker-mailserver/docker-mailserver@sha256:d0fe7668defe157aad57ea31b1707ad1e2fb57d7a91bdf17cbdf876549946c86'
name = project+'-dms-access'
image = 'anas-mail-access-test:'+project

def write(path, content, mode=0o600):
    path.write_bytes(content.encode() if isinstance(content,str) else content)
    path.chmod(mode)

for filename in ['anas-mail-dms','supervisor.conf','entrypoint.sh']:
    write(fixture/'build'/filename,(root/'bin'/filename).read_bytes(),0o755 if filename!='supervisor.conf' else 0o644)
write(fixture/'input/dms.test',(root/'bin/mail-dms.test').read_bytes(),0o700)
write(fixture/'build/Dockerfile','''FROM %s
COPY --chmod=0755 anas-mail-dms /usr/local/bin/anas-mail-dms
COPY supervisor.conf /etc/supervisor/conf.d/anas-mail.conf
COPY --chmod=0755 entrypoint.sh /usr/local/bin/anas-mail-dms-entrypoint
ENTRYPOINT ["/usr/bin/dumb-init", "--", "/usr/local/bin/anas-mail-dms-entrypoint"]
CMD ["supervisord", "-c", "/etc/supervisor/supervisord.conf"]
''' % base)
built = d('build','--network','none','--label',label+project,'-t',image,str(fixture/'build'),check=False)
write(fixture/'results/build.log',built.stdout)
assert built.returncode==0, 'candidate runtime image assembly failed'
import secrets
token,dovecot,sender = [secrets.token_hex(32) for _ in range(3)]
write(fixture/'input/dms.json',json.dumps({'Host':'mail.mailtest.invalid:9443','Token':token,'CertFile':'/input/cert.pem','KeyFile':'/input/key.pem','CapacityBytes':2<<30,'Runtime':{'GoURL':'https://manage.mailtest.invalid:8443','DovecotToken':dovecot,'SenderToken':sender,'CAFile':'/input/cert.pem'}}))
write(fixture/'input/native.json',json.dumps({'Token':token,'CAFile':'/input/cert.pem'}))
subprocess.run(['openssl','req','-x509','-newkey','rsa:2048','-nodes','-days','2','-subj','/CN=mail.mailtest.invalid','-addext','subjectAltName=DNS:mail.mailtest.invalid,DNS:manage.mailtest.invalid,DNS:webmail.mailtest.invalid','-keyout',str(fixture/'input/key.pem'),'-out',str(fixture/'input/cert.pem')],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL,check=True)
(fixture/'input/key.pem').chmod(0o600)
settings={'MAIL_DMS_CONFIG':'/input/dms.json','ENABLE_CLAMAV':'0','ENABLE_AMAVIS':'0','ENABLE_SPAMASSASSIN':'0','ENABLE_FAIL2BAN':'0','ENABLE_RSPAMD':'1','ENABLE_RSPAMD_REDIS':'0','ENABLE_OPENDKIM':'0','ENABLE_OPENDMARC':'0','ENABLE_POLICYD_SPF':'0','ENABLE_QUOTAS':'1','ENABLE_UPDATE_CHECK':'0','PERMIT_DOCKER':'none','SPOOF_PROTECTION':'0','SSL_TYPE':'manual','SSL_CERT_PATH':'/input/cert.pem','SSL_KEY_PATH':'/input/key.pem','ENABLE_OAUTH2':'1','OAUTH2_INTROSPECTION_URL':'https://manage.mailtest.invalid:8443/internal/protocol/introspect','POSTMASTER_ADDRESS':'bootstrap@mailboxes.anas.invalid','LOG_LEVEL':'warn'}
write(fixture/'input/dms.env','\n'.join(k+'='+v for k,v in settings.items())+'\n')

def start(volume_root):
    args=['run','-d','--name',name,'--hostname','mail.mailtest.invalid','--label',label+project,'--label','traefik.enable=false','--network',project,'--memory','768m','--cpus','2','--security-opt','no-new-privileges','--cap-drop','ALL','--env-file',str(fixture/'input/dms.env')]
    for host in ['mail','manage','webmail']:
        args+=['--add-host',host+'.mailtest.invalid:127.0.0.1']
    for cap in ['CHOWN','DAC_OVERRIDE','FOWNER','SETUID','SETGID','NET_BIND_SERVICE','KILL','SYS_CHROOT','AUDIT_WRITE']:
        args+=['--cap-add',cap]
    for child,target in [('mail','/var/mail'),('state','/var/mail-state'),('logs','/var/log/mail'),('config','/tmp/docker-mailserver')]:
        args+=['-v',str(volume_root/child)+':'+target]
    args+=['-v',str(fixture/'input')+':/input',image]
    d(*args)
    # Probe only this new container, without logging credentials.
    probe="import http.client,json,ssl;c=json.load(open('/input/native.json'));h=http.client.HTTPSConnection('mail.mailtest.invalid',9443,timeout=2,context=ssl.create_default_context(cafile=c['CAFile']));h.request('GET','/v1/startup-probe',headers={'Authorization':'Bearer '+c['Token']});assert h.getresponse().status==404"
    for _ in range(90):
        if d('exec',name,'python3','-c',probe,check=False,timeout=10).returncode==0:return
        time.sleep(1)
    raise RuntimeError('own adapter startup timeout')

def test(stage,pattern,reopen=False):
    args=['exec','-e','MAIL_DMS_NATIVE_CONFIG=/input/native.json']
    if reopen:args+=['-e','MAIL_ACCESS_REOPEN=1']
    p=d(*args,name,'/input/dms.test','-test.v','-test.run',pattern,'-test.timeout','300s',check=False,timeout=330)
    write(fixture/'results'/stage,p.stdout)
    assert p.returncode==0 and b'--- PASS:' in p.stdout, stage+' failed (private fixture log retained)'

try:
    start(fixture)
    test('cold-start.log','^TestDMSNativeReadback$')
    test('content.log','^TestDMSNativeMailAccess$')
    d('stop','-t','20',name)
    # Back up only stopped own volumes, restore into entirely fresh directories.
    backup=fixture/'native-backup.tar'
    d('run','--rm','--label',label+project,'--network','none','--entrypoint','tar','-v',str(fixture)+':/own',base,'-C','/own','-cpf','/own/native-backup.tar','mail','state','config','logs')
    restored=fixture/'restored';restored.mkdir(mode=0o700)
    d('run','--rm','--label',label+project,'--network','none','--entrypoint','tar','-v',str(restored)+':/restore','-v',str(backup)+':/backup.tar:ro',base,'-C','/restore','-xpf','/backup.tar')
    d('rm',name)
    start(restored)
    test('restore.log','^TestDMSNativeMailAccess$',True)
    write(fixture/'results/baseline.json',json.dumps({'runtime_image':json.loads(d('image','inspect',image).stdout)[0]['Id'],'base_digest':base,'backup_sha256':hashlib.sha256(backup.read_bytes()).hexdigest(),'result':'passed'},indent=2))
finally:
    # No removal on failure: preserve our own fixture for diagnosis and exact cleanup.
    p=d('logs',name,check=False,timeout=20)
    write(fixture/'results/container.log',p.stdout)
