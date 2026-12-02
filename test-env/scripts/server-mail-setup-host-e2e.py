#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-099
"""Actual full anasd enrollment and Mail UI managed-secret acceptance.

Run only through the sole runtime owner in an explicitly pinned disposable VM.
This reuses a separately frozen T098 guard/ConfigService driver. A ready marker
lets the owner run the real T097 matrix, then the T099 browser submitter. No
capability-state, Secret Store, directory, database, or mail queue is fabricated.
"""
import argparse
import copy
import hashlib
import http.client
import http.cookiejar
import importlib.util
import json
import os
from pathlib import Path
import re
import signal
import socket
import ssl
import subprocess
import sys
import time
import urllib.error
import urllib.parse
import urllib.request


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ['fixture', 'state', 'output', 'helper', 'anasd', 'driver']:
        parser.add_argument('--'+name, required=True, type=Path)
    for name in ['fixture-sha256', 'driver-sha256', 'expected-vm-id', 'hard-deadline-utc']:
        parser.add_argument('--'+name, required=True)
    args = parser.parse_args()
    if not re.fullmatch(r'[a-f0-9]{64}', args.driver_sha256):
        raise RuntimeError('frozen parent driver hash required')
    if not args.driver.is_absolute() or args.driver.resolve() != args.driver or args.driver.is_symlink():
        raise RuntimeError('canonical frozen driver required')
    if hashlib.sha256(args.driver.read_bytes()).hexdigest() != args.driver_sha256:
        raise RuntimeError('frozen parent driver differs')
    spec = importlib.util.spec_from_file_location('t099_frozen_core_config', args.driver)
    base = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(base)
    require, put = base.require, base.put

    class HostRun(base.Run):
        def __init__(self):
            super().__init__(args)
            require(args.driver.is_relative_to(self.scope) or args.driver.is_relative_to(Path(self.f.config['core']).parent.parent),
                    'parent driver outside owned scope')
            self.summary.update(schema='anas.mail-setup-host/v1', test_case='MAILMOD-T-099',
                                requirements=['MAILMOD-R-046', 'MAILMOD-R-064'], checks={},
                                boundary='Actual full anasd enrollment, restricted service grant, normal Mail browser Secret submission and official ConfigService persistence; no external provider call or public mail readiness inferred.')
            self.origin = 'https://anas.nan.hlong.wang:19699'
            self.owner_password = 'T099owner!'+os.urandom(24).hex()
            self.smtp_password = 'T099-'+os.urandom(24).hex()
            self.passwords = {'smtp': self.smtp_password}
            self.operation = 'cfg-'+os.urandom(16).hex()
            self.profile = {'provider': 'smtp', 'host': 'mailstore.nan.hlong.wang', 'port': 2587,
                            'tls': 'starttls', 'username': 't099-synthetic'}
            self.hostroot = self.scope/('s99-'+os.urandom(4).hex())
            self.hostroot.mkdir(mode=0o700)
            self.socket_dir = self.hostroot/'socket'
            self.credentials_root = self.hostroot/'credentials'
            self.client_dir = self.credentials_root/'mail-test'
            self.awaiting_ui_commit = False
            self.http_pending_put = False

        def http(self, method, pathname, value=None, etag=None, expected=200, form=False):
            allowed = ['/api/v1/system', '/api/v1/auth/csrf', '/api/v1/auth/bootstrap/exchange',
                       '/api/v1/auth/enrollment/handoffs', '/api/v1/auth/enrollment/exchange',
                       '/api/v1/auth/enrollment/owner', '/api/v1/auth/login',
                       '/api/v1/workspaces/main/config']
            require(pathname in allowed, 'unsupported management path')
            headers = {'Accept': 'application/json', 'Cache-Control': 'no-store'}
            if method != 'GET':
                self.verify_modules()
                headers.update(Origin=self.origin, **{'X-CSRF-Token': self.csrf or ''})
            body = None
            if value is not None:
                headers['Content-Type'] = 'application/x-www-form-urlencoded' if form else 'application/json'
                body = (urllib.parse.urlencode(value) if form else json.dumps(value, separators=(',', ':'))).encode()
            if etag:
                headers['If-Match'] = etag
            request = urllib.request.Request(self.origin+pathname, data=body, headers=headers, method=method)
            self.last_http_status = None
            if method == 'PUT':
                self.http_pending_put = True
            try:
                try:
                    response = self.http_client.open(request, timeout=20)
                except urllib.error.HTTPError as error:
                    response = error
                with response:
                    raw = response.read(4*1024*1024+1)
                    status = response.status
                    self.last_http_status = status
                    validator = response.headers.get('ETag')
                    location = response.headers.get('Location')
                require(len(raw) <= 4*1024*1024, 'management response too large')
                self.counter += 1
                put(self.secret/(f'host-http-{self.counter:03d}.json'),
                    {'method': method, 'path': pathname, 'status': status, 'etag': validator,
                     'location': location, 'body': raw.decode()})
                require(status == expected, 'actual management request rejected')
                if status == 303:
                    require(location == self.origin+'/' and not raw.strip(), 'enrollment handoff did not return its fixed empty origin')
                for value in [self.smtp_password, self.owner_password]:
                    require(value.encode() not in raw, 'submitted synthetic secret exposed in management response')
                self.http_pending_put = False
                return json.loads(raw) if raw.strip() else {}, validator
            except BaseException:
                if method == 'PUT':
                    self.indeterminate = True
                    self.summary['indeterminate'] = True
                    self.summary['owner_inspection_required'] = True
                raise

        def start_daemon(self):
            for family, address in [(socket.AF_INET, ('127.0.0.1',19699)), (socket.AF_INET6, ('::1',19699))]:
                probe = socket.socket(family)
                try:
                    probe.bind(address)
                finally:
                    probe.close()
            row = self.dms()
            mounts = [m for m in row['Mounts'] if m['Destination'] == '/certs']
            require(len(mounts) == 1 and mounts[0]['Type'] == 'bind' and not mounts[0]['RW'],
                    'exact native certificate bind unavailable')
            certs = Path(mounts[0]['Source'])
            require(certs.is_relative_to(self.f.workspace/'data') and certs.resolve() == certs,
                    'certificate root outside saved owned workspace')
            names = {'certificate': 'nan.hlong.wang.crt', 'private_key': 'nan.hlong.wang.key',
                     'issuer': 'nan.hlong.wang.issuer.crt', 'trust_bundle': 'anas-trust-bundle.crt',
                     'internal_ca': 'anas-internal-ca.crt', 'issuer_marker': '.issuer'}
            paths = {key: certs/name for key, name in names.items()}
            for path in paths.values():
                base.canonical(path)
                require(path.is_file() and not path.is_symlink(), 'exact normal lego TLS file missing')
            require(paths['issuer_marker'].read_text().strip() == 'internal', 'test requires this owned Core internal issuer')
            env = dict(value.split('=',1) for value in row['Config']['Env'] if '=' in value)
            require(env['SSL_CERT_PATH'] == '/certs/'+names['certificate'] and env['SSL_KEY_PATH'] == '/certs/'+names['private_key'],
                    'DMS uses a different normal serving pair')
            self.command('normal-lego-verified-enrollment-certificate', ['openssl', 'verify', '-CAfile', paths['trust_bundle'],
                         '-verify_hostname', 'anas.nan.hlong.wang', paths['certificate']])
            require(len(str(self.socket_dir/'install.sock')) < 100, 'owned service socket path too long')
            # The real daemon requires a separately provisioned directory for
            # its restricted client group; it creates the TLS socket itself.
            self.socket_dir.mkdir(mode=0o750)
            os.chown(self.socket_dir, 0, 65532)
            os.chmod(self.socket_dir, 0o750)
            socket_info = self.socket_dir.stat()
            require(self.socket_dir.is_dir() and not self.socket_dir.is_symlink()
                    and socket_info.st_uid == 0 and socket_info.st_gid == 65532
                    and socket_info.st_mode & 0o777 == 0o750,
                    'dedicated Mail socket directory was not provisioned correctly')
            config = {'api_version': 'anas.console-config/v1', 'mode': 'loopback', 'port': 19699,
                      'allowed_dns_hosts': ['anas.nan.hlong.wang'], 'console_store': str(self.hostroot/'console-store'),
                      'workspaces': [{'id': 'main', 'path': str(self.f.workspace)}],
                      'tls': {'lego': {'base_domain': 'nan.hlong.wang', **{k:str(v) for k,v in paths.items()}}},
                      'service_api': {'credentials_dir': str(self.credentials_root), 'clients': [
                          {'id':'mail-test','enabled':True,'uid':65532,'gid':65532,'grants':[
                              {'permission':'mail.ingress.install','workspace':'main','resources':['mail']},
                              {'permission':'mail.outbound.configure','workspace':'main','resources':['mail']}]}]},
                      'mail_install_socket': {'directory': str(self.socket_dir), 'group_id':65532}}
            config_path = self.hostroot/'anasd.json'
            put(config_path, config)
            self.daemon_out = (self.secret/'host-anasd.stdout').open('xb')
            self.daemon_err = (self.secret/'host-anasd.stderr').open('xb')
            for stream in [self.daemon_out, self.daemon_err]:
                os.fchmod(stream.fileno(),0o600)
            self.daemon = subprocess.Popen([str(args.anasd),'--config',str(config_path)], env=self.env,
                                          stdout=self.daemon_out, stderr=self.daemon_err, start_new_session=True)
            self.daemon_identity = self.process_identity(self.daemon.pid)
            put(self.secret/'owned-host-daemon-process.json',self.daemon_identity)
            context = ssl.create_default_context(cafile=str(paths['trust_bundle']))
            leaf_pem = re.search(r'-----BEGIN CERTIFICATE-----.*?-----END CERTIFICATE-----',
                                 paths['certificate'].read_text(), re.S)
            require(leaf_pem is not None, 'normal serving certificate has no leaf')
            expected_leaf = ssl.PEM_cert_to_DER_cert(leaf_pem.group(0))

            class Connection(http.client.HTTPSConnection):
                def connect(connection):
                    require(connection.host == 'anas.nan.hlong.wang' and connection.port == 19699, 'unexpected host management destination')
                    raw = socket.create_connection(('127.0.0.1',19699), timeout=20)
                    connection.sock = context.wrap_socket(raw, server_hostname='anas.nan.hlong.wang')
                    require(connection.sock.getpeercert(binary_form=True) == expected_leaf, 'actual host TLS leaf changed')

            class Handler(urllib.request.HTTPSHandler):
                def https_open(handler, request):
                    return handler.do_open(Connection, request, context=context)

            class NoRedirect(urllib.request.HTTPRedirectHandler):
                def redirect_request(handler, request, *args, **kwargs):
                    return None

            self.http_client = urllib.request.build_opener(urllib.request.ProxyHandler({}), Handler(),
                                 urllib.request.HTTPCookieProcessor(self.jar), NoRedirect())
            end = time.monotonic()+35
            while True:
                require(self.daemon.poll() is None, 'official full host daemon exited')
                try:
                    system, _ = self.http('GET','/api/v1/system')
                    if system.get('console_state') == 'enrollment':
                        break
                except (OSError, urllib.error.URLError):
                    pass
                require(time.monotonic()<end, 'active deployment and normal lego certificate did not reach enrollment')
                time.sleep(.3)
            token = self.core('official-enrollment-token','console','token','--config',config_path,'--ttl','30m','--json')
            require(token.get('state') == 'enrollment', 'official enrollment-scoped token unavailable')
            csrf, _ = self.http('GET','/api/v1/auth/csrf'); self.csrf=csrf['csrf_token']
            session, _ = self.http('POST','/api/v1/auth/bootstrap/exchange', {'token':token['token']})
            require(session.get('state') == 'enrollment', 'normal enrollment bootstrap exchange failed')
            self.csrf=session['csrf_token']
            handoff, _ = self.http('POST','/api/v1/auth/enrollment/handoffs', expected=201)
            require(handoff.get('target_origin') == self.origin and handoff.get('form_action') == self.origin+'/api/v1/auth/enrollment/exchange',
                    'enrollment handoff changed the verified target')
            self.http('POST','/api/v1/auth/enrollment/exchange', {'handoff':handoff['handoff']}, expected=303, form=True)
            cookies=[c.value for c in self.jar if c.name=='__Host-anas_enrollment_csrf']
            require(len(cookies)==1, 'actual enrollment double-submit Cookie unavailable');self.csrf=cookies[0]
            owner, _ = self.http('POST','/api/v1/auth/enrollment/owner', {'password':self.owner_password}, expected=201)
            require(owner.get('state')=='full', 'normal initial-owner enrollment failed')
            csrf, _ = self.http('GET','/api/v1/auth/csrf');self.csrf=csrf['csrf_token']
            session, _ = self.http('POST','/api/v1/auth/login', {'password':self.owner_password})
            require(session.get('state')=='full', 'real local owner login failed');self.csrf=session['csrf_token']
            system, _ = self.http('GET','/api/v1/system');require(system.get('console_state')=='full','host not in actual full state')
            token_path=self.client_dir/'token';base.canonical(token_path)
            st=token_path.stat();require(st.st_uid==65532 and st.st_gid==65532 and st.st_mode&0o777==0o400 and st.st_nlink==1,
                                        'official restricted service credential delivery differs')
            require((self.socket_dir/'install.sock').is_socket(), 'official restricted TLS service socket missing')
            self.summary['checks']['normal_lego_enrollment_owner_and_full_state']=True
            self.summary['checks']['official_restricted_service_token_and_socket']=True

        def native_baseline(self):
            row=self.dms()
            file=self.f.workspace/'data/mail/mailstate/anas-outbound/public.json'
            base.canonical(file)
            return {'container_id':row['Id'],'image':row['Image'],'started_at':row['State']['StartedAt'],
                    'native_public_bytes':file.read_bytes().hex()}

        def observe_ui_commit(self):
            current, etag=self.read_config()
            document=copy.deepcopy(current['config']);previous=copy.deepcopy(self.last_owned_config)
            routing=document['modules']['mail']['config'].pop('outbound_routing')
            previous['modules']['mail']['config'].pop('outbound_routing',None)
            require(document==previous,'UI submission changed unrelated official configuration')
            public=json.loads(routing)
            require(public.get('default')=='primary' and public.get('profiles')==[dict(self.profile,id='primary')]
                    and public.get('domains') in [{},None], 'actual UI submission saved a different default profile')
            field=next(x for x in current['fields'] if x['path']=='mail.outbound_passwords')
            require(field['sensitive_state']=='set','actual UI Secret not stored')
            actual=self.core('actual-ui-managed-input','config','secret','get','MAIL_OUTBOUND_PASSWORDS','-w',self.f.workspace,'--json')
            require(json.loads(actual['value'])=={'primary':self.smtp_password},'actual UI Secret bytes differ')
            require(etag!=self.last_owned_etag,'actual UI commit did not advance official validator')
            require(self.native_baseline()==self.native_before,'configuration-only UI unexpectedly changed native runtime')
            self.queue_empty()
            self.last_owned_config=copy.deepcopy(current['config']);self.last_owned_etag=etag
            self.last_owned_secret_state='set';self.last_owned_secret_value=actual['value']
            self.awaiting_ui_commit=False
            self.summary['checks']['actual_UI_service_grant_to_managed_Secret']=True
            self.summary['checks']['saved_configuration_not_applied_or_enabled']=True

        def execute(self):
            failure=None;began=time.monotonic()
            try:
                self.admit(2700)
                self.healthy();self.queue_empty();self.start_daemon()
                self.original,etag=self.read_config()
                field=next(x for x in self.original['fields'] if x['path']=='mail.outbound_passwords')
                self.original_secret_state=field['sensitive_state'];require(self.original_secret_state=='unset','fresh owned baseline must have no upstream Secret')
                self.original_secret=None
                original_route=self.original['config'].get('modules',{}).get('mail',{}).get('config',{}).get('outbound_routing','')
                empty_route = json.loads(original_route) if original_route else {}
                require(isinstance(empty_route,dict) and set(empty_route)<= {'default','profiles','domains'}
                        and not any(empty_route.values()),'fresh owned outbound baseline must be empty')
                self.last_owned_config=copy.deepcopy(self.original['config']);self.last_owned_etag=etag
                self.last_owned_secret_state='unset';self.last_owned_secret_value=None
                put(self.secret/'host-original-config.json',self.original)
                configured=copy.deepcopy(self.original['config'])
                values=configured.setdefault('modules',{}).setdefault('mail',{}).setdefault('config',{})
                for key in ['service_api_url','service_api_workspace','service_api_credentials_dir','service_api_socket_dir']:
                    require(not values.get(key),'fresh baseline already has host integration')
                values.update(service_api_url=self.origin,service_api_workspace='main',
                              service_api_credentials_dir=str(self.client_dir),service_api_socket_dir=str(self.socket_dir))
                self.save_config(configured,{'operation':'unset'});self.apply('official-Mail-host-service-config')
                mail=self.f.inspect('mail')
                for destination,source in [('/run/anas/service-client',self.client_dir),
                                           ('/run/anas/mail-install',self.socket_dir)]:
                    actual=[m for m in mail['Mounts'] if m['Destination']==destination]
                    require(len(actual)==1 and actual[0]['Type']=='bind' and not actual[0]['RW']
                            and Path(actual[0]['Source'])==source,
                            'actual Mail service authority mount is not the exact read-only directory')
                process_status=(Path('/proc')/str(mail['State']['Pid'])/'status').read_text()
                for field in ['Uid','Gid']:
                    values=re.search(r'^'+field+r':\s+([0-9\t ]+)$',process_status,re.M)
                    require(values is not None and values.group(1).split()==['65532']*4,
                            'actual Mail process did not drop to its restricted service identity')
                self.summary['checks']['actual_readonly_client_socket_mounts_and_restricted_process']=True
                self.native_before=self.native_baseline();put(self.secret/'native-before-UI.json',self.native_before)
                request={'schema':'anas.mail-setup-secret-request/v1','request_id':self.operation,
                         'password':self.smtp_password,'profile':self.profile}
                put(self.secret/'browser-request.json',request)
                self.verify_modules()
                self.awaiting_ui_commit=True
                put(args.output/'browser-ready.json',{'schema':'anas.mail-setup-host-ready/v1','test_case':'MAILMOD-T-099',
                    'ready':True,'provider':self.f.config['provider'],'full_console':True,
                    'normal_host_integration_deployed':True,'request_file':str(self.secret/'browser-request.json'),
                    'finish_file':str(self.secret/'browser-finished.json')})
                end=time.monotonic()+1200
                while not (self.secret/'browser-finished.json').exists():
                    self.admit(120)
                    require(time.monotonic()<end,'owner browser phase did not finish within its admitted window')
                    require(self.daemon.poll() is None,'actual service daemon exited during browser phase')
                    time.sleep(.5)
                result=base.private(self.secret/'browser-finished.json')
                expected_fields={'worker-deploy-token','worker-routing-token','relay-reader','relay-control',
                                 'relay-notification','vps-sshkey','vps-tlskey','vps-routing','vps-destination',
                                 'outbound-password'}
                require(result.get('matrix_success') is True and result.get('visible_secret_count',0)>0
                        and set(result.get('visible_secret_fields',[]))==expected_fields
                        and result.get('submit_success') is True and result.get('request_id')==self.operation
                        and re.fullmatch(r'cfg-[a-f0-9]{32}',result.get('operation_id','')),
                        'actual browser matrix/submission did not pass')
                self.observe_ui_commit()
                for name in ['host-anasd.stdout','host-anasd.stderr']:
                    require(self.smtp_password.encode() not in (self.secret/name).read_bytes(),
                            'synthetic submitted Secret appeared in real host log')
                self.docker('actual-Mail-log-secret-boundary','logs',self.f.inspect('mail')['Id'],timeout=45)
                for extension in ['stdout','stderr']:
                    log=self.secret/(f'{self.counter:03d}-actual-Mail-log-secret-boundary.'+extension)
                    require(self.smtp_password.encode() not in log.read_bytes(),
                            'synthetic submitted Secret appeared in actual Mail log')
                self.summary['checks']['real_all_visible_Secret_fields_browser_matrix']=True
                self.summary['checks']['actual_host_and_Mail_logs_do_not_expose_submitted_Secret']=True
                self.summary['passed']=True
            except BaseException as error:
                failure=error
                self.summary['failure']=str(error) if isinstance(error,(base.GateError,self.h.GateError)) else type(error).__name__
            finally:
                self.cleaning=True
                try:
                    require(not self.indeterminate and not self.summary.get('indeterminate') and not self.http_pending_put,
                            'indeterminate Core/config operation requires owner inspection before writes')
                    if self.changed and self.original:
                        # If the UI failed after possibly committing, save_config's exact
                        # last-owned comparison rejects unknown state; no blind adoption.
                        self.queue_empty()
                        self.save_config(self.original['config'],{'operation':'unset'})
                        self.apply('restore-original-Mail-host-config')
                        current,_=self.read_config()
                        require(current['config']==self.original['config'],'original official config not restored')
                        require(next(x for x in current['fields'] if x['path']=='mail.outbound_passwords')['sensitive_state']=='unset',
                                'original unset Secret not restored')
                        self.summary['checks']['exact_original_config_and_unset_Secret_restored']=True
                    self.healthy();self.queue_empty();self.summary['checks']['healthy_after']=True
                except BaseException as error:
                    failure=failure or error;self.summary['owner_inspection_required']=True
                    self.summary['cleanup_failure']=str(error) if isinstance(error,(base.GateError,self.h.GateError)) else type(error).__name__
                try:
                    self.stop_daemon()
                except BaseException as error:
                    failure=failure or error;self.summary['owner_inspection_required']=True;self.summary['daemon_cleanup_failure']=type(error).__name__
                self.summary['passed']=self.summary['passed'] and failure is None
                self.summary['elapsed_seconds']=round(time.monotonic()-began,3)
                self.summary['credential_values_or_hashes_emitted']=False
                put(args.output/'summary.json',self.summary)
                print(json.dumps(self.summary),flush=True)
            return 0 if self.summary['passed'] else 1

    return HostRun().execute()


if __name__ == '__main__':
    try:
        sys.exit(main())
    except BaseException as error:
        if isinstance(error,SystemExit):
            raise
        print(json.dumps({'test_case':'MAILMOD-T-099','passed':False,'stage':'admission','failure_type':type(error).__name__}),flush=True)
        sys.exit(1)
