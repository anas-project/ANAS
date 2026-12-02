# TEST_CASES: LLNG-READY-T-016
"""Real OIDC Cookie, native control/relay and logout acceptance in finance.

Requires the marked disposable f directory fixture and a normally applied
candidate; private credentials and evidence never leave that namespace.
"""
import argparse,subprocess,time,select,hashlib,os,pathlib,json,urllib.request,urllib.parse,urllib.error,http.client,http.cookiejar,ssl,socket,html.parser,re,traceback
os.umask(0o077)
r=pathlib.Path('/home/whl/anas-release-test-20261102');prefix='anas_release_llng_1102f_';auth='https://auth.llngtest.invalid:18443';cloud='https://mesh.llngtest.invalid:18443'
assert os.environ['DOCKER_HOST']=='unix:///run/anas-release-test-1102.sock'
assert os.path.samefile('/proc/self/ns/net','/var/run/netns/anas-release-test-1102')
assert subprocess.check_output(['docker','info','--format','{{.DockerRootDir}}']).strip()==b'/data/anas-release-test-1102/docker'
fixture=json.loads((r/'llng-browser-fixture-f.json').read_text())
report={'passed':False,'checks':[],'statuses':[]}
class Connection(http.client.HTTPSConnection):
 def connect(self):
  assert self.host in {'auth.llngtest.invalid','mesh.llngtest.invalid'} and self.port==18443
  sock=socket.create_connection(('10.253.42.2',self.port),timeout=self.timeout)
  self.sock=self._context.wrap_socket(sock,server_hostname=self.host)
class Handler(urllib.request.HTTPSHandler):
 def https_open(self,req):return self.do_open(Connection,req,context=ssl.create_default_context(cafile=str(cafile)))
class Redirect(urllib.request.HTTPRedirectHandler):
 def __init__(self,owner):self.owner=owner
 def redirect_request(self,req,fp,code,msg,headers,newurl):
  parsed=urllib.parse.urlsplit(newurl)
  assert parsed.scheme=='https' and parsed.hostname in {'auth.llngtest.invalid','mesh.llngtest.invalid'} and parsed.port==18443
  self.owner.routes.append(newurl)
  return super().redirect_request(req,fp,code,msg,headers,newurl)
class Form(html.parser.HTMLParser):
 def __init__(self):super().__init__();self.forms=[];self.current=None;self.refresh=[]
 def handle_starttag(self,tag,attrs):
  a=dict(attrs)
  if tag=='meta' and a.get('http-equiv','').lower()=='refresh':self.refresh.append(a.get('content',''))
  if tag=='form':self.current={'action':a.get('action',''),'fields':{}};self.forms.append(self.current)
  elif tag=='input' and self.current is not None and a.get('name'):
   if a.get('type') not in {'checkbox','radio','submit'} or 'checked' in a:self.current['fields'][a['name']]=a.get('value','')
 def handle_endtag(self,tag):
  if tag=='form':self.current=None
class Client:
 def __init__(self):
  self.jar=http.cookiejar.CookieJar();self.routes=[]
  self.opener=urllib.request.build_opener(urllib.request.ProxyHandler({}),Handler(),urllib.request.HTTPCookieProcessor(self.jar),Redirect(self))
 def request(self,url,data=None,headers=None,label='http'):
  u=urllib.parse.urlsplit(url);assert u.scheme=='https' and u.hostname in {'auth.llngtest.invalid','mesh.llngtest.invalid'} and u.port==18443
  headers=dict(headers or {},**{'User-Agent':'ANAS isolated native protocol acceptance'})
  if data is not None:headers['Content-Type']='application/x-www-form-urlencoded';data=urllib.parse.urlencode(data).encode()
  req=urllib.request.Request(url,data=data,headers=headers)
  try:response=self.opener.open(req,timeout=180)
  except urllib.error.HTTPError as error:response=error
  body=response.read(8*1024*1024)
  report['statuses'].append({'phase':label,'status':response.code})
  return response,body
 def cookies(self,url):
  req=urllib.request.Request(url);self.jar.add_cookie_header(req);return req.get_header('Cookie','')

parser=argparse.ArgumentParser();parser.add_argument('--run-id',default='catalog-'+str(time.time_ns()));args=parser.parse_args()
assert re.fullmatch('[a-z0-9][a-z0-9-]{1,63}',args.run_id)
evidence=r/'browser-evidence'/('mesh-native-'+args.run_id);evidence.mkdir(mode=0o700)
source_dir=pathlib.Path(__file__).resolve().parent
baseline=json.loads((r/'mesh-f-source-baseline.json').read_text())
meta=json.loads(subprocess.check_output(['docker','inspect',prefix+'meshcentral']))[0];assert meta['Image']==baseline['mesh_image_id'] and meta['State'].get('Health',{}).get('Status')=='healthy'
assert pathlib.Path(meta['Config']['Labels']['com.docker.compose.project.working_dir']).is_relative_to('/data/anas-release-llng-1102f/.anas/deployments')
central=json.loads(subprocess.check_output(['docker','inspect',prefix+'llng']))[0];assert central['Image']==baseline['llng_image_id']
report['baseline']={'mesh_image_id':meta['Image'],'llng_image_id':central['Image'],'test_source_sha256':hashlib.sha256(pathlib.Path(__file__).read_bytes()).hexdigest()}
cafile=pathlib.Path(next(x['Source'] for x in meta['Mounts'] if x['Destination']=='/usr/local/share/ca-certificates/anas-internal-ca.crt'));assert cafile.is_file()
assert subprocess.run(['systemctl','is-active','--quiet','anas-release-mesh-native-h-1103']).returncode!=0
wsdir=r/'mesh-tools';wsdir.mkdir(mode=0o700,exist_ok=True)
if not (wsdir/'ws').exists():
 resolved=subprocess.check_output(['docker','exec',prefix+'meshcentral','node','-e',"process.stdout.write(require('node:path').dirname(require.resolve('/opt/meshcentral/meshcentral/node_modules/ws/package.json')))"],cwd=None).decode();assert resolved.startswith('/opt/meshcentral/')
 subprocess.run(['docker','cp',prefix+'meshcentral:'+resolved,str(wsdir/'ws')],check=True,stdout=subprocess.DEVNULL)
log=(evidence/'ws.private.stderr').open('wb');node=subprocess.Popen([str(r/'node-v22.14.0-linux-x64/bin/node'),str(source_dir/'llng-meshcentral-native-ws.js')],stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=log,text=True,bufsize=1)
def ws(command):
 node.stdin.write(json.dumps(command)+'\n');node.stdin.flush();assert select.select([node.stdout],[],[],120)[0],'native WebSocket helper deadline';answer=json.loads(node.stdout.readline());(evidence/'ws-command-results.private.jsonl').open('a').write(json.dumps({'action':command['action'],'answer':answer})+'\n');assert answer['ok'],'native WebSocket phase failed';return answer['result']
ws({'action':'init','ca':str(cafile)})
def native_login(client,name):
 response,body=client.request(cloud+'/auth-oidc',label='mesh-oidc-start');parser=Form();parser.feed(body.decode(errors='replace'))
 forms=[f for f in parser.forms if 'user' in f['fields'] and 'password' in f['fields']];assert len(forms)==1,'actual LLNG password form missing'
 fields=forms[0]['fields'];fields['user']=fixture['portal'][name]['username'];fields['password']=fixture['portal'][name]['password']
 response,body=client.request(urllib.parse.urljoin(response.geturl(),forms[0]['action']),data=fields,label='directory-oidc-login');(evidence/('login-'+name+'.private.html')).write_bytes(body)
 for _ in range(8):
  parser=Form();parser.feed(body.decode(errors='replace'))
  redirect=re.search(r"""<script\b[^>]*\bid=["']redirect["'][^>]*>(.*?)</script>""",body.decode(errors='replace'),re.S|re.I)
  target=redirect.group(1).strip() if redirect and redirect.group(1).strip()!='form' else None
  if not target and parser.refresh:
   assert len(parser.refresh)==1
   match=re.fullmatch(r"""\s*[0-9]+\s*;\s*url\s*=\s*(.*?)\s*""",parser.refresh[0],re.I);assert match
   target=match.group(1).strip('"'+chr(39));target=urllib.parse.unquote(target) if target.startswith('%') else target
  if not target:break
  response,body=client.request(urllib.parse.urljoin(response.geturl(),target),label='native-html-redirect')
 (evidence/('login-final-'+name+'.private.html')).write_bytes(body)
 cookies=client.cookies(cloud);assert 'xid=' in cookies and 'xid.sig=' in cookies,'native signed application cookie missing'
 checks=[c for c in client.jar if c.domain.lstrip('.')=='mesh.llngtest.invalid' and c.name in {'xid','xid.sig'}];assert len(checks)==2 and all(c.secure and 'httponly' in {k.lower() for k in c._rest} and {k.lower():v for k,v in c._rest.items()}.get('samesite','').lower()=='lax' for c in checks),'native cookie protection missing'
 return cookies
clients=[];setup=False;cleanup=[]
try:
 subprocess.run(['docker','cp',str(source_dir/'llng-meshcentral-native-fixture.py'),prefix+'samba_dc:/tmp/anas-release-mesh.py'],stdout=subprocess.DEVNULL,check=True)
 subprocess.run(['docker','exec',prefix+'samba_dc','python3','/tmp/anas-release-mesh.py','setup'],stdout=subprocess.DEVNULL,check=True);setup=True
 for direction in ['application','provider']:
  old={}
  for key,name in [('target','portalnormal'),('other','portalother'),('same','portalnormal')]:
   client=Client();clients.append(client);cookie=native_login(client,name);id=direction+'-'+key;old[key]=(client,cookie,id)
   result=ws({'action':'connect','id':id,'cookie':cookie});(evidence/(id+'-control.private.json')).write_text(json.dumps(result)+'\n');assert result['authenticated'] and result['credentials'],'actual control authentication failed';assert result['userinfo']['_id']=='user//~oidc:'+fixture['identities'][name]['anchor'],'native account is not anchored';assert result['userinfo'].get('siteadmin',0)!=4294967295,'ordinary directory user received site administrator'
   relay=ws({'action':'relay','id':id});assert relay['paired'] and relay['transferred'],'native relay did not transfer payload'
  report['checks'].append({'name':direction+' three actual anchored control sessions and native relay transfers','passed':True})
  client,cookie,id=old['target'];before=len(client.routes);response,body=client.request(cloud+'/logout' if direction=='application' else auth+'/?logout=1',label=direction+'-logout');(evidence/(direction+'-logout.private.html')).write_bytes(body)
  if direction=='application':
   assert any(urllib.parse.urlsplit(url).hostname=='auth.llngtest.invalid' and urllib.parse.parse_qs(urllib.parse.urlsplit(url).query).get('state') for url in client.routes[before:]),'managed logout state absent'
   parser=Form();parser.feed(body.decode(errors='replace'));forms=[f for f in parser.forms if f['fields'].get('confirm')]
   if len(forms)==1:response,body=client.request(urllib.parse.urljoin(response.geturl(),forms[0]['action']),data=forms[0]['fields'],label='native-logout-confirm')
  started=time.monotonic()
  for _ in range(120):
   states=ws({'action':'status'})
   if not states[id]['control_open'] and not any(states[id]['relay_open']):break
   time.sleep(.5)
  assert not states[id]['control_open'] and not any(states[id]['relay_open']),'target native connections survived logout'
  for key in ['other','same']:
   status=states[old[key][2]];assert status['control_open'] and all(status['relay_open']),'independent native connections revoked'
  replay=ws({'action':'probe','id':id,'cookie':cookie});(evidence/(direction+'-replay-result.json')).write_text(json.dumps(replay)+'\n');(evidence/(direction+'-connection-result.json')).write_text(json.dumps(states)+'\n');assert not any(replay[k] for k in ['cookie_authenticated','token_authenticated','relay_open']) and all(replay[k] for k in ['cookie_rejected','token_rejected','relay_rejected']),'original native browser/control/relay credential survived or explicit denial absent'
  report['checks'].append({'name':direction+' old native browser/control/relay credentials and connections denied, independent peers preserved','passed':True,'elapsed_seconds':round(time.monotonic()-started,3)})
  ws({'action':'close'})
 report['passed']=True
except Exception as error:
 report['error_class']=type(error).__name__; (evidence/'error.private.txt').write_text(traceback.format_exc())
finally:
 try:ws({'action':'close'})
 except Exception as error:cleanup.append({'stage':'transport','error_class':type(error).__name__})
 try:node.stdin.close();node.wait(timeout=20)
 except Exception:node.kill();cleanup.append({'stage':'helper','error_class':'TimeoutError'})
 log.close()
 for client in clients:
  try:client.request(auth+'/?logout=1',label='mesh-probe-central-cleanup')
  except Exception:pass
 if setup:
  try:
   subprocess.run(['docker','cp',prefix+'samba_dc:/var/lib/samba/llng-mesh-fixture-backup.json',str(evidence/'directory-before.private.json')],check=True,stdout=subprocess.DEVNULL)
   subprocess.run(['docker','exec',prefix+'samba_dc','python3','/tmp/anas-release-mesh.py','restore'],check=True,stdout=subprocess.DEVNULL)
  except Exception as error:cleanup.append({'stage':'directory','error_class':type(error).__name__})
 report['cleanup_passed']=not cleanup;report['cleanup_errors']=cleanup;report['passed']=report['passed'] and not cleanup
 (evidence/'result.json').write_text(json.dumps(report,indent=2)+'\n');(r/('mesh-native-'+args.run_id+'-result.json')).write_text(json.dumps({'passed':report['passed'],'checks':len(report['checks']),'cleanup_passed':report['cleanup_passed'],'error_class':report.get('error_class')})+'\n')
raise SystemExit(0 if report['passed'] else 1)
