# TEST_CASES: MAILMOD-T-105

import base64,email,email.policy,hashlib,json,os,re,signal,socket,ssl,sys,threading,time
from pathlib import Path
j=json.load(sys.stdin);root=Path(j['root'])
assert re.fullmatch(r'/run/anas-t098-[a-f0-9]{24}',str(root)) and not root.exists()
assert j['host']=='mailstore.nan.hlong.wang' and j['ip'].startswith(('172.','10.','192.168.'))
assert re.fullmatch(r'[a-z0-9._+-]+@nan\.hlong\.wang',j['sender'])
assert re.fullmatch(r't098-[a-f0-9]{24}@controlled\.invalid',j['recipient'])
assert j['cert'].startswith('/') and j['key'].startswith('/')
assert j['temporary_once'] is False
root.mkdir(mode=0o700);os.umask(0o077)
ctx=ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER);ctx.minimum_version=ssl.TLSVersion.TLSv1_2
ctx.load_cert_chain(j['cert'],j['key'])
done=threading.Event();lock=threading.Lock();events=[];temporary_used=False
def identity():
 p=Path('/proc')/str(os.getpid())
 return {'pid':os.getpid(),'starttime':p.joinpath('stat').read_text().rsplit(')',1)[1].split()[19],
         'exe':os.readlink(p/'exe'),'cmdline_sha256':hashlib.sha256((p/'cmdline').read_bytes()).hexdigest()}
def record(row):
 with lock:
  events.append(row)
  with (root/'events.jsonl').open('a') as out:out.write(json.dumps(row)+'\n');out.flush();os.fsync(out.fileno())
def session(raw,mode):
 global temporary_used
 secure=mode=='tls';conn=raw
 try:
  conn.settimeout(20)
  if secure:conn=ctx.wrap_socket(conn,server_side=True)
  stream=conn.makefile('rb')
  def send(value):conn.sendall(value.encode()+b'\r\n')
  def line():
   value=stream.readline(65537)
   assert value and len(value)<=65536
   return value.rstrip(b'\r\n').decode('ascii')
  authenticated=False;sender=None;recipient=None
  send('220 controlled owned relay')
  while not done.is_set():
   value=line()
   if value.startswith('EHLO ') or value.startswith('HELO '):
    send('250-controlled\r\n250 AUTH PLAIN' if secure else '250-controlled\r\n250 STARTTLS')
   elif value=='STARTTLS' and not secure:
    send('220 Begin TLS');stream.close();conn=ctx.wrap_socket(conn,server_side=True);stream=conn.makefile('rb');secure=True
   elif (value=='AUTH PLAIN' or value.startswith('AUTH PLAIN ')) and secure:
    encoded=value[11:] if value.startswith('AUTH PLAIN ') else ''
    if not encoded:send('334 ');encoded=line()
    parts=base64.b64decode(encoded,validate=True).decode().split('\x00')
    expected=j['credentials'][mode]
    authenticated=len(parts)==3 and parts[1:]==[expected['username'],expected['password']]
    send('235 2.7.0 authenticated' if authenticated else '535 5.7.8 rejected')
    if not authenticated:record({'event':'authentication-rejected','mode':mode});return
   elif value.startswith('MAIL FROM:') and authenticated:
    sender=value.removeprefix('MAIL FROM:').split(' ',1)[0]
    assert sender=='<'+j['sender']+'>'
    send('250 2.1.0 sender')
   elif value.startswith('RCPT TO:') and authenticated:
    recipient=value.removeprefix('RCPT TO:').split(' ',1)[0]
    if recipient!='<'+j['recipient']+'>':send('550 5.1.1 outside exact owned recipient');continue
    send('250 2.1.5 recipient')
   elif value=='DATA' and authenticated and sender and recipient=='<'+j['recipient']+'>':
    send('354 send message');body=bytearray()
    while True:
     chunk=stream.readline(65537);assert chunk and len(chunk)<=65536
     if chunk==b'.\r\n':break
     if chunk.startswith(b'..'):chunk=chunk[1:]
     body.extend(chunk);assert len(body)<131072
    msg=email.message_from_bytes(body,policy=email.policy.default)
    assert msg['Subject']=='ANAS T098 '+j['marker'] and msg['From']==j['sender'] and msg['To']==j['recipient']
    assert msg.get_body(preferencelist=('plain',)).get_content().strip()=='Controlled outbound '+j['marker']
    assert msg['Message-ID']=='<t098-'+j['marker']+'@nan.hlong.wang>'
    with lock:
     temporary=j['temporary_once'] and mode=='starttls' and not temporary_used
     if temporary:temporary_used=True
    if temporary:
     record({'event':'temporary-rejected','mode':mode,'tls':conn.version(),'authenticated':True,
             'sender':sender,'recipient':recipient,'body_exact':True,'smtp_code':451,
             'raw_sha256':hashlib.sha256(body).hexdigest()})
     send('451 4.3.0 ANAS owned temporary rejection');sender=None;recipient=None;continue
    with (root/'accepted-1.eml').open('xb') as saved:
     os.fchmod(saved.fileno(),0o600);saved.write(body);saved.flush();os.fsync(saved.fileno())
    record({'event':'accepted','mode':mode,'tls':conn.version(),'authenticated':True,
            'sender':sender,'recipient':recipient,'subject':msg['Subject'],'body_exact':True,
            'raw_file':'accepted-1.eml','raw_bytes':len(body),
            'raw_sha256':hashlib.sha256(body).hexdigest()})
    send('250 2.0.0 controlled peer persisted')
    sender=None;recipient=None
   elif value=='RSET':sender=None;recipient=None;send('250 reset')
   elif value=='NOOP':send('250 ok')
   elif value=='QUIT':send('221 bye');return
   else:send('530 authentication required')
 except Exception as error:
  record({'event':'session-error','mode':mode,'error_type':type(error).__name__})
 finally:
  try:conn.close()
  except Exception:pass
sockets=[];threads=[]
def accept(listener,mode):
 while not done.is_set():
  try:conn,_=listener.accept()
  except socket.timeout:continue
  except OSError:return
  thread=threading.Thread(target=session,args=(conn,mode),daemon=True);thread.start();threads.append(thread)
for mode,port in [('starttls',2587)]:
 listener=socket.socket();listener.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1)
 listener.bind((j['ip'],port));listener.listen(4);listener.settimeout(.5);sockets.append(listener)
 thread=threading.Thread(target=accept,args=(listener,mode),daemon=True);thread.start()
with (root/'ready.json').open('x') as out:json.dump(identity(),out)
signal.signal(signal.SIGTERM,lambda *_:done.set());signal.signal(signal.SIGINT,lambda *_:done.set())
while not done.wait(.2):pass
for listener in sockets:listener.close()
for thread in threads:thread.join(timeout=2)
print(json.dumps({'stopped':True,'accepted':sum(x['event']=='accepted' for x in events)}))
