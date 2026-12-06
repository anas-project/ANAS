# TEST_CASES: LLNG-READY-T-007
"""LLNG-only resource and latency measurement on a disposable stack (LLNG-READY-R-009).

Measures the LLNG container and its required directory-event consumer (llng_dirwatch):
idle CPU/memory, then 60 fresh same-user OIDC logins (authorize + password form, code
exchange, UserInfo) at concurrency 2, sent as plain HTTP straight to the LLNG container
so browser, TLS and proxy latency are excluded. Records container limits, LLNG_WORKERS,
image and the shared host's load. Writes aggregates only, never credentials or tokens.

Usage (on the stack's host, inside its network namespace):
  ANAS_LLNG_FIXTURE_HOST=<host.json> python3 llng-resource-benchmark.py <report.json> < '{"username":..,"password":..}'
The host JSON names prefix, docker_host and optionally client (default vikunja).
"""
import concurrent.futures, http.client, http.cookies, json, math, os, pathlib, statistics, subprocess, sys, threading, time, urllib.parse
from html.parser import HTMLParser

host = json.loads(pathlib.Path(os.environ['ANAS_LLNG_FIXTURE_HOST']).read_text())
D = ['docker', '-H', host['docker_host']]
prefix = host['prefix']
client = host.get('client', 'vikunja').upper()
report_path = pathlib.Path(sys.argv[1])
login = json.load(sys.stdin)
os.umask(0o077)


def inspect(name):
    return json.loads(subprocess.check_output(D + ['inspect', prefix + name]))[0]


llng = inspect('llng')
env = dict(e.split('=', 1) for e in llng['Config']['Env'])
rp = {k: env['OIDC_RP__%s__%s' % (client, k)] for k in ('CLIENT_ID', 'CLIENT_SECRET', 'REDIRECT_URI')}
port = int(llng['Config']['Labels'].get('traefik.http.services.llng.loadbalancer.server.port', '80'))
address = next(n['IPAddress'] for n in llng['NetworkSettings']['Networks'].values() if n['IPAddress'])
auth_host = env['LLNG_DOMAIN']
callback_host = urllib.parse.urlsplit(rp['REDIRECT_URI']).hostname


class Forms(HTMLParser):
    def __init__(self):
        super().__init__(); self.fields = {}

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        if tag == 'input' and a.get('type') == 'hidden' and a.get('name'):
            self.fields[a['name']] = a.get('value', '')


class Client:
    def __init__(self):
        self.cookies = {}

    def request(self, path, body=None, kind='application/x-www-form-urlencoded', headers=None):
        c = http.client.HTTPConnection(address, port, timeout=30)
        h = {'Host': auth_host, 'Accept': 'text/html', 'X-Forwarded-Proto': 'https',
             'Cookie': '; '.join(k + '=' + v for k, v in self.cookies.items()), **(headers or {})}
        if body is not None:
            h['Content-Type'] = kind
        c.request('POST' if body is not None else 'GET', path, body, h)
        r = c.getresponse(); b = r.read()
        for k, v in r.getheaders():
            if k.lower() == 'set-cookie':
                for n, m in http.cookies.SimpleCookie(v).items():
                    self.cookies[n] = m.value
        c.close()
        return r.status, {k.lower(): v for k, v in r.getheaders()}, b

    def follow(self, path, body=None):
        for _ in range(12):
            u = urllib.parse.urlsplit(path)
            if u.hostname == callback_host:
                return urllib.parse.parse_qs(u.query).get('code', [''])[0]
            status, h, b = self.request(u.path + ('?' + u.query if u.query else ''), body)
            body = None
            if 300 <= status < 400:
                path = h['location']; continue
            if status != 200:
                raise RuntimeError('LLNG authorization HTTP %d' % status)
            f = Forms(); f.feed(b.decode())
            f.fields.update(user=login['username'], password=login['password'], lmAuth='1_Password')
            body = urllib.parse.urlencode(f.fields)
        raise RuntimeError('LLNG authorization did not return a code')


def authenticate(n):
    started = time.monotonic(); c = Client()
    nonce = 'bench-%d-%d' % (n, time.monotonic_ns())
    code = c.follow('/oauth2/authorize?' + urllib.parse.urlencode({'client_id': rp['CLIENT_ID'], 'redirect_uri': rp['REDIRECT_URI'],
        'response_type': 'code', 'scope': 'openid email profile', 'state': nonce, 'nonce': nonce}))
    if not code:
        raise RuntimeError('empty authorization code')
    status, _, b = c.request('/oauth2/token', urllib.parse.urlencode({'grant_type': 'authorization_code', 'client_id': rp['CLIENT_ID'],
        'client_secret': rp['CLIENT_SECRET'], 'redirect_uri': rp['REDIRECT_URI'], 'code': code}))
    data = json.loads(b)
    if status != 200 or not data.get('id_token') or not data.get('access_token'):
        raise RuntimeError('LLNG token exchange failed')
    status, _, b = Client().request('/oauth2/userinfo', headers={'Authorization': 'Bearer ' + data['access_token'], 'Accept': 'application/json'})
    info = json.loads(b)
    if status != 200 or not info.get('sub'):
        raise RuntimeError('LLNG UserInfo failed')
    return (time.monotonic() - started) * 1000, info['sub']


CG, BASELINE = {}, {}
for name in ('llng', 'llng_dirwatch'):
    info = inspect(name)
    cg = pathlib.Path('/proc/%d/cgroup' % info['State']['Pid']).read_text().strip().split('::', 1)[1]
    CG[name] = pathlib.Path('/sys/fs/cgroup' + cg)
    BASELINE[name] = {'image': info['Config']['Image'], 'image_id': info['Image'], 'memory_limit': info['HostConfig']['Memory'],
                      'nano_cpus': info['HostConfig']['NanoCpus']}
version = subprocess.run(D + ['exec', prefix + 'llng', 'sh', '-c', "dpkg-query -W -f '${Version}' liblemonldap-ng-portal-perl 2>/dev/null || true"],
                         capture_output=True, text=True).stdout.strip()


def host_state():
    return {'loadavg': pathlib.Path('/proc/loadavg').read_text().strip(), 'memory_pressure': pathlib.Path('/proc/pressure/memory').read_text().strip(),
            'cpu_pressure': pathlib.Path('/proc/pressure/cpu').read_text().strip(), 'nproc': os.cpu_count(),
            'mem_total_kib': int(next(l.split()[1] for l in open('/proc/meminfo') if l.startswith('MemTotal:')))}


def sample():
    out = {}
    for name, p in CG.items():
        mem = int((p / 'memory.current').read_text())
        m = dict(line.split() for line in (p / 'memory.stat').read_text().splitlines())
        cpu = dict(line.split() for line in (p / 'cpu.stat').read_text().splitlines())
        swap = p / 'memory.swap.current'
        out[name] = {'working_set_bytes': max(0, mem - int(m['inactive_file'])), 'memory_current_bytes': mem,
                     'swap_bytes': int(swap.read_text()) if swap.exists() else 0, 'memory_limit': (p / 'memory.max').read_text().strip(),
                     'cpu_usec': int(cpu['usage_usec']), 'pids': int((p / 'pids.current').read_text())}
    return {'at': time.monotonic(), 'components': out}


def aggregates(samples):
    out = {}
    for name in CG:
        v = [s['components'][name] for s in samples]
        duration = samples[-1]['at'] - samples[0]['at']
        cpu = (v[-1]['cpu_usec'] - v[0]['cpu_usec']) / 1e6
        out[name] = {'working_set_mib_median': round(statistics.median(x['working_set_bytes'] for x in v) / 2 ** 20, 2),
                     'working_set_mib_max': round(max(x['working_set_bytes'] for x in v) / 2 ** 20, 2),
                     'swap_mib_max': round(max(x['swap_bytes'] for x in v) / 2 ** 20, 2), 'memory_limit': v[-1]['memory_limit'],
                     'cpu_core_percent': round(cpu / duration * 100, 3), 'cpu_seconds': round(cpu, 4), 'pids_max': max(x['pids'] for x in v)}
    return out


host_start = host_state()
for n in range(4):
    authenticate(-n - 1)
idle = []
for _ in range(31):
    idle.append(sample()); time.sleep(1)
load, stop = [], threading.Event()


def sampler():
    while not stop.is_set():
        load.append(sample()); stop.wait(0.25)


t = threading.Thread(target=sampler); t.start(); started = time.monotonic()
try:
    with concurrent.futures.ThreadPoolExecutor(max_workers=2) as pool:
        results = list(pool.map(authenticate, range(60)))
finally:
    stop.set(); t.join(); load.append(sample())
duration = time.monotonic() - started
latencies = sorted(r[0] for r in results)
assert len({r[1] for r in results}) == 1
report = {'components': BASELINE, 'llng_version': version, 'llng_workers': env.get('LLNG_WORKERS'), 'client': rp['CLIENT_ID'],
          'host_start': host_start, 'host_end': host_state(),
          'method': {'users': 1, 'warmups': 4, 'logins': 60, 'concurrency': 2, 'idle_seconds': round(idle[-1]['at'] - idle[0]['at'], 2),
                     'load_seconds': round(duration, 2), 'login_flow': 'fresh authorization with password form, code exchange and UserInfo; plain HTTP to the LLNG container; no browser/TLS/proxy latency',
                     'memory': 'cgroup v2 memory.current minus inactive_file; CPU percent of one core'},
          'idle': aggregates(idle), 'load': aggregates(load),
          'latency_ms': {'median': round(statistics.median(latencies), 2), 'p95': round(latencies[math.ceil(len(latencies) * 0.95) - 1], 2), 'max': round(max(latencies), 2)},
          'throughput_logins_per_second': round(len(results) / duration, 2), 'successes': len(results), 'same_subject': True}
report_path.write_text(json.dumps(report, indent=2))
print(json.dumps({k: report[k] for k in ('llng_version', 'llng_workers', 'idle', 'load', 'latency_ms', 'throughput_logins_per_second', 'successes')}))
