#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-118
"""One exact owned verified-TLS relay with per-RCPT declared outcomes.

It changes no native queue/configuration and never submits SMTP. Full received
DATA is retained privately before 250. Postfix alone chooses later attempts.
"""
import base64
import ctypes
import datetime as dt
import email
import email.policy
import hashlib
import ipaddress
import json
import os
from pathlib import Path
import re
import signal
import socket
import ssl
import sys
import tempfile
import threading
import time


def publish_ready(root, value):
    """Publish one complete private identity without replacing any ready path."""
    if sys.platform != 'linux':
        raise RuntimeError('ready-publish-platform-unavailable')
    libc = ctypes.CDLL(None, use_errno=True)
    rename = getattr(libc, 'renameat2', None)
    if rename is None:
        raise RuntimeError('ready-publish-noreplace-unavailable')
    rename.argtypes = [ctypes.c_int, ctypes.c_char_p, ctypes.c_int, ctypes.c_char_p, ctypes.c_uint]
    rename.restype = ctypes.c_int
    fd, temporary = tempfile.mkstemp(prefix='.ready-', suffix='.tmp', dir=root)
    try:
        with os.fdopen(fd, 'w') as out:
            os.fchmod(out.fileno(), 0o600)
            json.dump(value, out);out.flush();os.fsync(out.fileno())
        if rename(-100, os.fsencode(temporary), -100, os.fsencode(root/'ready.json'), 1) != 0:
            raise OSError(ctypes.get_errno(), 'ready-publish-noreplace-failed')
        directory = os.open(root, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW | os.O_CLOEXEC)
        try:
            os.fsync(directory)
        finally:
            os.close(directory)
    finally:
        try:
            os.unlink(temporary)
        except FileNotFoundError:
            pass


def run():
    os.umask(0o077)
    j = json.load(sys.stdin)
    assert set(j) == {'root','host','ip','cert','key','sender','messages','policies','credentials','phase'}
    root = Path(j['root'])
    assert re.fullmatch(r'/run/anas-t118-[a-f0-9]{24}', str(root)) and not root.exists()
    assert j['host'] == 'mailstore.nan.hlong.wang' and ipaddress.ip_address(j['ip']).is_private
    assert j['phase'] in ['facts','before-restart','after-restart']
    assert re.fullmatch(r'[a-z0-9._+-]+@nan\.hlong\.wang', j['sender'])
    assert 1 <= len(j['messages']) <= 4 and len(j['policies']) <= 8
    for key, value in j['messages'].items():
        assert re.fullmatch(r'[a-z-]+', key)
        assert set(value) == {'message_id','subject','body','recipients','marker'}
        assert re.fullmatch(r'[a-f0-9]{24}', value['marker'])
        assert value['message_id'] == '<t118-'+key+'-'+value['marker']+'@nan.hlong.wang>'
        assert value['subject'] == 'ANAS T118 '+key+' '+value['marker']
        assert value['body'] == 'Owned native recipient observation '+key+' '+value['marker']+'\n'
        assert 1 <= len(value['recipients']) <= 3 and len(set(value['recipients'])) == len(value['recipients'])
        for address in value['recipients']:
            assert re.fullmatch(r't118-[a-z-]+-[a-f0-9]{24}@controlled\.invalid', address)
            assert address in j['policies']
    assert set(j['policies']) == {a for x in j['messages'].values() for a in x['recipients']}
    assert all(x in ['accept','temporary-once','temporary-until-restart','permanent'] for x in j['policies'].values())
    assert j['credentials']['username'] == 't098-relay_a'
    assert isinstance(j['credentials']['password'], str) and len(j['credentials']['password']) >= 32
    for name in ['cert','key']:
        p = Path(j[name]); assert p.is_absolute() and '..' not in p.parts
    root.mkdir(mode=0o700)
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    ctx.minimum_version = ssl.TLSVersion.TLSv1_2
    ctx.load_cert_chain(j['cert'], j['key'])
    done = threading.Event(); lock = threading.RLock()
    threads = []; connections = set(); events = []
    attempts = {x:0 for x in j['policies']}; accepted = {x:0 for x in j['policies']}
    data_number = 0

    def record(row):
        with lock:
            value = dict(row, sequence=len(events)+1, observed_at=dt.datetime.now(dt.timezone.utc).isoformat(), phase=j['phase'])
            with (root/'events.jsonl').open('a') as f:
                os.fchmod(f.fileno(),0o600); f.write(json.dumps(value,separators=(',',':'))+'\n'); f.flush();os.fsync(f.fileno())
            events.append(value)

    def save_data(blob):
        nonlocal data_number
        with lock:
            data_number += 1; name = 'data-'+str(data_number)+'.eml'
            with (root/name).open('xb') as f:
                os.fchmod(f.fileno(),0o600);f.write(blob);f.flush();os.fsync(f.fileno())
            return {'raw_file':name,'raw_bytes':len(blob),'raw_sha256':hashlib.sha256(blob).hexdigest()}

    def session(raw):
        connection = raw; stream = None; secure = False; authenticated = False
        sender = None; recipients = []; receiving = False
        try:
            connection.settimeout(20); stream = connection.makefile('rb')
            def send(value): connection.sendall(value.encode('ascii')+b'\r\n')
            def line():
                value=stream.readline(65537)
                if not value:return None
                assert len(value)<=65536 and value.endswith(b'\r\n')
                return value[:-2].decode('ascii')
            send('220 exact owned T118 relay')
            while not done.is_set():
                value = line()
                if value is None:return
                if value.startswith('EHLO ') or value.startswith('HELO '):
                    send('250-controlled\r\n250 AUTH PLAIN' if secure else '250-controlled\r\n250 STARTTLS')
                elif value == 'STARTTLS' and not secure:
                    send('220 Begin TLS');stream.close();old=connection
                    connection=ctx.wrap_socket(connection,server_side=True);stream=connection.makefile('rb');secure=True
                    with lock:connections.discard(old);connections.add(connection)
                elif (value == 'AUTH PLAIN' or value.startswith('AUTH PLAIN ')) and secure:
                    encoded=value[11:] if value.startswith('AUTH PLAIN ') else ''
                    if not encoded:send('334 ');encoded=line()
                    parts=base64.b64decode(encoded,validate=True).decode().split('\0');wanted=j['credentials']
                    authenticated=len(parts)==3 and parts[0] in ['',wanted['username']] and parts[1:]==[wanted['username'],wanted['password']]
                    send('235 2.7.0 authenticated' if authenticated else '535 5.7.8 rejected')
                    if not authenticated:record({'event':'authentication-rejected'});return
                elif value.startswith('MAIL FROM:') and authenticated:
                    sender=value.removeprefix('MAIL FROM:').split(' ',1)[0]
                    assert sender=='<'+j['sender']+'>';recipients=[];send('250 2.1.0 sender')
                elif value.startswith('RCPT TO:') and authenticated and sender:
                    address=value.removeprefix('RCPT TO:').split(' ',1)[0]
                    assert address.startswith('<') and address.endswith('>') and address[1:-1] in j['policies']
                    address=address[1:-1];policy=j['policies'][address]
                    with lock:attempts[address]+=1;attempt=attempts[address]
                    code=550 if policy=='permanent' else 451 if policy=='temporary-until-restart' or policy=='temporary-once' and attempt==1 else 250
                    reply={550:'550 5.1.1 owned recipient rejected',451:'451 4.7.0 owned native retry observation',250:'250 2.1.5 recipient'}[code]
                    record({'event':'recipient-response','recipient':address,'attempt':attempt,'smtp_code':code,'enhanced_status':{550:'5.1.1',451:'4.7.0',250:'2.1.5'}[code],
                            'reply':reply,'sender':sender,'authenticated':True,'tls':connection.version(),'mode':'starttls','DATA_received':False})
                    if code==250:
                        assert address not in recipients;recipients.append(address)
                    send(reply)
                elif value=='DATA' and authenticated and sender and recipients:
                    receiving=True;send('354 send message');body=bytearray()
                    while True:
                        chunk=stream.readline(65537);assert chunk and len(chunk)<=65536 and chunk.endswith(b'\r\n')
                        if chunk==b'.\r\n':break
                        if chunk.startswith(b'..'):chunk=chunk[1:]
                        body.extend(chunk);assert len(body)<131072
                    blob=bytes(body);message=email.message_from_bytes(blob,policy=email.policy.default)
                    matches=[(k,m) for k,m in j['messages'].items() if message.get_all('Message-ID')==[m['message_id']]]
                    assert len(matches)==1;kind,item=matches[0]
                    assert message.get_all('From')==[j['sender']] and message.get_all('To')==[', '.join(item['recipients'])]
                    assert message.get_all('Subject')==[item['subject']] and set(recipients).issubset(item['recipients'])
                    plain=message.get_body(preferencelist=('plain',));assert plain is not None and plain.get_content().replace('\r\n','\n')==item['body']
                    binding=save_data(blob)
                    with lock:
                        for address in recipients:
                            accepted[address]+=1;assert accepted[address]==1,'a controlled recipient accepted more than once'
                    record(dict(binding,event='data-accepted',kind=kind,recipients=list(recipients),sender=sender,authenticated=True,tls=connection.version(),mode='starttls',
                                smtp_code=250,enhanced_status='2.0.0',reply='250 2.0.0 controlled peer persisted',saved_before_reply=True,body_exact=True))
                    send('250 2.0.0 controlled peer persisted');receiving=False;sender=None;recipients=[]
                elif value=='RSET':sender=None;recipients=[];send('250 reset')
                elif value=='NOOP':send('250 ok')
                elif value=='QUIT':send('221 bye');return
                else:record({'event':'unexpected-protocol-command'});send('530 authentication required')
        except (TimeoutError,socket.timeout) as error:
            if receiving or sender or recipients:record({'event':'session-error','error_type':type(error).__name__})
        except Exception as error:
            if not done.is_set():record({'event':'session-error','error_type':type(error).__name__})
        finally:
            with lock:connections.discard(connection);connections.discard(raw)
            try:
                if stream is not None:stream.close()
            except Exception:pass
            try:connection.close()
            except Exception:pass

    listener=socket.socket();listener.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1)
    listener.bind((j['ip'],2587));listener.listen(8);listener.settimeout(.5)
    def accept_loop():
        while not done.is_set():
            try:connection,_=listener.accept()
            except socket.timeout:continue
            except OSError:return
            with lock:
                if len(connections)>=16:record({'event':'connection-bound-exceeded'});connection.close();continue
                connections.add(connection)
            thread=threading.Thread(target=session,args=(connection,),daemon=True);threads.append(thread);thread.start()
    signal.signal(signal.SIGTERM,lambda *_:done.set());signal.signal(signal.SIGINT,lambda *_:done.set())
    thread=threading.Thread(target=accept_loop,daemon=True);thread.start()
    proc=Path('/proc')/str(os.getpid())
    identity={'pid':os.getpid(),'starttime':(proc/'stat').read_text().rsplit(')',1)[1].split()[19],
              'exe':os.readlink(proc/'exe'),'cmdline_sha256':hashlib.sha256((proc/'cmdline').read_bytes()).hexdigest()}
    publish_ready(root, identity)
    while not done.wait(.2):pass
    listener.close();thread.join(timeout=2)
    with lock:remaining=list(connections)
    for connection in remaining:
        try:connection.shutdown(socket.SHUT_RDWR)
        except OSError:pass
        connection.close()
    for thread in threads:thread.join(timeout=2)
    assert not any(thread.is_alive() for thread in threads)
    print(json.dumps({'stopped':True,'accepted_recipient_deliveries':sum(accepted.values()),'native_retry_scheduling_changed':False}))


if __name__ == '__main__':
    run()
