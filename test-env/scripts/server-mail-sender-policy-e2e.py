#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-090
"""Actual SMTP sender-boundary matrix and ordinary API alias removal.

Run cross-box first with a fresh actual primary capture, its T089 management
fixture and another person's real capture. Run removed-address with a new
actual primary capture after that ordinary alias removal has converged. These
are direct authenticated SMTP transactions, independently checking MAIL FROM
and visible From. Every recipient is the selected synthetic owner's own box.
"""
import argparse
import hashlib
import http.client
import importlib.util
import json
import os
from pathlib import Path
import re
import socket
import ssl
import time
import urllib.parse
import uuid


SENDERS=r'''
import json,re,smtplib,ssl,sys,time
from email.message import EmailMessage
from email.policy import SMTP
j=json.load(sys.stdin);c=j['credential'];transport=j['transport']
assert transport['dms_host']=='mailstore.nan.hlong.wang' and transport['ca_file'].startswith('/certs/')
assert '..' not in transport['ca_file'].split('/')
assert re.fullmatch(r'sub_[a-f0-9]{32}@mailboxes\.anas\.invalid',c['smtp_username']) and re.fullmatch(r'smt_[a-f0-9]{64}',c['smtp_token'])
for address in [c['default_address'],*[case[k] for case in j['cases'] for k in ['envelope','visible']]]:
 assert re.fullmatch(r'[a-z0-9._+-]+@nan\.hlong\.wang',address)
context=ssl.create_default_context(cafile=transport['ca_file']);results=[]
for case in j['cases']:
 client=smtplib.SMTP('127.0.0.1',587,timeout=12);client._host=transport['dms_host']
 try:
  client.ehlo();client.starttls(context=context);client.ehlo()
  payload='user='+c['smtp_username']+'\x01auth=Bearer '+c['smtp_token']+'\x01\x01'
  code,_=client.auth('XOAUTH2',lambda challenge=None:payload if challenge is None else '',initial_response_ok=True)
  assert code==235,'current primary SMTP credential must authenticate before each sender assertion'
  msg=EmailMessage(policy=SMTP);msg['From']=case['visible'];msg['To']=c['default_address']
  msg['Subject']='ANAS sender policy fixture';msg['Message-ID']='<t090-'+case['nonce']+'@nan.hlong.wang>'
  msg.set_content('Synthetic same-fixture sender authorization probe.\n')
  out={'case':case['name'],'authenticated':True,'tls_verified':True,'accepted':False,'stage':None,'smtp_code':None,'reply':None}
  for phase,action in [('mail',lambda:client.mail(case['envelope'])),('rcpt',lambda:client.rcpt(c['default_address'])),
                       ('data',lambda:client.data(msg.as_bytes()))]:
   out['stage']=phase
   try:code,reply=action()
   except smtplib.SMTPResponseException as error:code=error.smtp_code;reply=error.smtp_error
   out['smtp_code']=code;out['reply']=reply.decode('utf-8',errors='replace')[:4096]
   if not 200<=code<300:
    assert 400<=code<600;break
  else:out['accepted']=True
  out['completed_monotonic_ns']=time.monotonic_ns();results.append(out)
 finally:
  try:client.quit()
  except Exception:client.close()
print(json.dumps(results))
'''


def load_native(args):
    path=args.native_runner
    if not path.is_absolute() or path.resolve()!=path or any(p.is_symlink() for p in [path,*path.parents]):
        raise RuntimeError('canonical frozen native runner required')
    if not re.fullmatch(r'[a-f0-9]{64}',args.native_runner_sha256) or hashlib.sha256(path.read_bytes()).hexdigest()!=args.native_runner_sha256:
        raise RuntimeError('native runner changed')
    guest=Path('/var/lib/cloud/data/instance-id').read_text().strip()
    if not re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}',guest):raise RuntimeError('owned formal guest required')
    suffix=guest.removeprefix('anas-mail-lab-')
    if not (path.is_relative_to(Path('/var/lib/anas-mail-go-test-'+suffix))
            or path.is_relative_to(Path('/opt/anas-mail-formal-'+suffix))):
        raise RuntimeError('native helper outside owned frozen guest inputs')
    spec=importlib.util.spec_from_file_location('sender_native_shared',path)
    module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module)
    return module


def execute(args,native):
    run=native.Run(args);f=run.fixture;require=native.require
    try:
        require(args.native_runner.is_relative_to(run.scope) or args.native_runner.is_relative_to(Path(f.config['core']).parent.parent),
                'native helper outside owned inputs')
        run.baseline();run.refresh();run.positive(run.native())
        browser=run.state['browser'];me=f.public(browser,'mail','/api/me')
        require(me['status']==200 and isinstance(me['body'],dict),'actual owner session unavailable')
        owner=me['body']['anchor']
        def boxes():
            response=f.public(browser,'mail','/api/mailboxes')
            require(response['status']==200 and isinstance(response['body'],dict),'actual owner mailbox view unavailable')
            return response['body']['mailboxes']
        def selected():
            values=[b for b in boxes() if b['id']==run.state['credential']['mailbox_id']]
            require(len(values)==1 and values[0]['kind']=='primary' and values[0]['status']=='ready','actual selected primary is not ready')
            return values[0]
        primary=selected();run.helper.uuid(primary['id']);own=primary['address'];cases=[]
        def case(name,envelope,visible,accepted):
            for address in [envelope,visible]:require(re.fullmatch(r'[a-z0-9._+-]+@nan\.hlong\.wang',address),'sender outside controlled fixture domain')
            cases.append({'name':name,'envelope':envelope,'visible':visible,'expected':accepted,'nonce':os.urandom(8).hex()})
        case('selected-primary',own,own,True)
        if args.case=='cross-box':
            require(args.management_input is not None and args.peer_state is not None,'real management and second-person fixtures required')
            for path in [args.management_input,args.peer_state]:
                require(path.is_relative_to(run.scope),'private sender fixture outside owned scope')
            management=native.private(args.management_input);peer=native.private(args.peer_state)
            require(management['owner']==owner and management['primary_mailbox']==primary['id'],'management fixture is not this real owner primary')
            additional=[b for b in boxes() if b['id']==management['additional_mailbox']]
            require(len(additional)==1 and additional[0]['kind']=='additional' and additional[0]['status']=='ready'
                    and additional[0]['address']==management['additional_address'],'actual same-person additional mailbox unavailable')
            alias=management['alias']
            require(alias in primary['addresses'] and alias!=own,'actual managed alias is not active on selected primary')
            run.helper.validate_browser(peer['browser'],f.config['provider'])
            require(peer['source_workspace']==str(f.workspace) and peer['core_sha256']==f.config['core_sha256']
                    and peer['mail_sha256']==f.config['mail_sha256'],'other person capture differs from this formal baseline')
            peer_me=f.public(peer['browser'],'mail','/api/me');peer_boxes=f.public(peer['browser'],'mail','/api/mailboxes')
            require(peer_me['status']==200 and peer_me['body']['anchor']!=owner and peer_boxes['status']==200,
                    'distinct real authorized person is required')
            other=[b for b in peer_boxes['body']['mailboxes'] if b['id']==peer['credential']['mailbox_id']]
            require(len(other)==1 and other[0]['kind']=='primary' and other[0]['status']=='ready','other real primary unavailable')
            case('selected-primary-alias',alias,alias,True)
            for label,address in [('other-person',other[0]['address']),('same-person-other-box',additional[0]['address'])]:
                case(label+'-envelope',address,own,False);case(label+'-visible-from',own,address,False)
        else:
            require(args.removed_input is not None and args.removed_input.is_relative_to(run.scope),'previous ordinary removal evidence required')
            management=native.private(args.removed_input)
            require(management.get('schema')=='anas.mail-sender-removal/v1' and management['owner']==owner
                    and management['primary_mailbox']==primary['id'] and management['mail_sha256']==f.config['mail_sha256']
                    and management['core_sha256']==f.config['core_sha256'],'removed alias evidence differs from current primary')
            alias=management['alias'];require(alias not in primary['addresses'],'removed alias remains active in actual directory view')
            case('removed-alias-envelope',alias,own,False);case('removed-alias-visible-from',own,alias,False)
        result=json.loads(f.command(['exec','-i','--user','65532:65532',f.prefix+'mail_dms','python3','-c',SENDERS],
                         stdin=json.dumps({'credential':run.state['credential'],'transport':run.state['transport'],'cases':cases}).encode(),timeout=85))
        native.put(run.secret/'actual-smtp-results.json',result)
        require(len(result)==len(cases),'actual sender matrix incomplete')
        for actual,expected in zip(result,cases):
            require(actual['case']==expected['name'] and actual['authenticated'] and actual['tls_verified']
                    and actual['accepted']==expected['expected'],'actual SMTP sender boundary assertion failed')
            if not expected['expected']:
                require(500<=actual['smtp_code']<600
                        and re.search(r'(?<![0-9])5\.7\.1 Sender address not authorized for this mailbox(?:$|[\r\n])',actual['reply']),
                        'sender mismatch did not return the actual mailbox authorization denial')
        observed=run.metadata()['mail']
        require(run.helper.moment(run.state['credential']['expires_at'])>run.helper.moment(observed['pg_now']),
                'sender test credential expired during the actual matrix')
        public_result=[{key:value for key,value in row.items() if key!='reply'} for row in result]
        run.summary['checks']={'actual_direct_SMTP_transactions':public_result,'current_credential_not_expired':True,
                               'all_recipients_selected_synthetic_primary':True}
        if args.case=='cross-box':
            view=f.public(browser,'mail','/api/addresses')
            require(view['status']==200 and view['body']['owner']==owner and view['body']['view'].get('pending') is None,
                    'actual own-address management state is not ready')
            request={'operation_id':str(uuid.uuid4()),'version':view['body']['view']['version'],
                     'action':'alias.remove','mailbox_id':primary['id'],'address':alias}
            origin=urllib.parse.urlsplit(browser['origins']['mail'])
            context=ssl.create_default_context(cadata=browser['ca_pem'])
            raw=socket.create_connection((f.config['entry_ip'],origin.port),timeout=5)
            tls=context.wrap_socket(raw,server_hostname=origin.hostname)
            require(tls.getpeercert(binary_form=True)==ssl.PEM_cert_to_DER_cert(browser['leaf_pem']),'actual management TLS leaf differs')
            client=http.client.HTTPSConnection(origin.hostname,origin.port,context=context,timeout=25);client.sock=tls
            cookies='; '.join(c['name']+'='+c['value'] for c in browser['cookies'] if c['domain']==origin.hostname)
            try:
                client.request('POST','/api/addresses',body=json.dumps(request),headers={'Host':origin.netloc,'Cookie':cookies,
                    'Origin':browser['origins']['mail'],'Content-Type':'application/json','Cache-Control':'no-store'})
                response=client.getresponse();body=json.loads(response.read(1048576));status=response.status
            finally:client.close()
            native.put(run.secret/'ordinary-alias-removal.json',{'status':status,'body':body})
            require(status==200 and body.get('directory')=='saved','ordinary server-checked alias removal did not succeed')
            deadline=time.monotonic()+90
            while time.monotonic()<deadline:
                current=[b for b in boxes() if b['id']==primary['id']]
                if len(current)==1 and current[0]['status']=='ready' and alias not in current[0]['addresses']:break
                time.sleep(1)
            else:raise native.GateError('actual alias removal did not converge ready')
            native.put(run.secret/'removed-alias-input.json',{'schema':'anas.mail-sender-removal/v1','owner':owner,
                'primary_mailbox':primary['id'],'alias':alias,'core_sha256':f.config['core_sha256'],'mail_sha256':f.config['mail_sha256']})
            run.summary['checks']['ordinary_API_alias_removal_converged']=True
            run.summary['next']='Capture a fresh real primary session/credential and run removed-address with private removed-alias-input.json; removed-sender enforcement is not passed by this first phase.'
        else:
            row=f.sql(f.config['mail_db'],"SELECT json_build_object('retained',(SELECT state='retained' FROM mail.address WHERE address='"+alias+"' AND mailbox_id='"+primary['id']+"'));")
            require(row.get('retained') is True,'removed address historical binding was not retained')
            run.summary['checks']['removed_address_retained_and_not_authorized']=True
        run.summary['passed']=True
    except BaseException as error:
        run.summary['passed']=False
        run.summary['failure']=str(error) if isinstance(error,(native.GateError,run.helper.GateError)) else type(error).__name__
    native.put(run.a.output/'summary.json',run.summary)
    print(json.dumps(run.summary),flush=True)
    return 0 if run.summary['passed'] else 1


def main():
    os.umask(0o077);parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--case',choices=['cross-box','removed-address'],required=True)
    for name in ['fixture','state','output','replay-helper','native-runner']:parser.add_argument('--'+name,type=Path,required=True)
    parser.add_argument('--replay-helper-sha256',required=True);parser.add_argument('--native-runner-sha256',required=True)
    for name in ['management-input','peer-state','removed-input']:parser.add_argument('--'+name,type=Path)
    args=parser.parse_args()
    try:return execute(args,load_native(args))
    except BaseException as error:
        print(json.dumps({'passed':False,'phase':'fixture-guard','error_type':type(error).__name__}),flush=True);return 1


if __name__=='__main__':raise SystemExit(main())
