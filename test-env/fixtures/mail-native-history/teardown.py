#!/usr/bin/env python3
"""Read-only writer fence, then exact normal fixture teardown; no remote dispatcher."""
# CASE_DRAFT: MAILMOD-T-080 historical-source compatibility subset only
import sys
sys.dont_write_bytecode = True
from pathlib import Path
import argparse, datetime, json, os, re, stat, time
from fixture_contract import (Plan, Phase, Refused, Incomplete, KnownFailure, Unknown, PURPOSE,
    require, exact_keys, canonical, directory, file_bytes, read, decode, put, ref, read_ref,
    digest, ticks, now, GO_PHASES, go_argv, FENCE_READ_SCRIPT, PG_FENCE_SQL, FENCE_INVENTORY_ARGS)

FINAL_INPUTS_FROZEN = False
FOUNDATION_PHASES = ['dms', 'postgres-roundcube', 'historical-certificates', 'native-window']
RESOURCE_ROLES = ['dms', 'postgres', 'roundcube', 'network']
PHASE_NAMES = [x[0] for x in GO_PHASES]
RESULT_FIELDS = {'schema', 'purpose', 'run_id', 'phase', 'input_sha256', 'elf_sha256', 'pid',
                 'start_ticks', 'started_at', 'finished_at', 'status', 'operations', 'source_stops',
                 'database_closed', 'evidence'}
EXEC_FIELDS = {'schema', 'purpose', 'run_id', 'plan_sha256', 'phase', 'input_sha256', 'argv',
               'original_timeout_seconds', 'pid', 'start_ticks', 'started_at', 'finished_at',
               'rc', 'runtime_unknown', 'stdout_stderr', 'intent'}
EXEC_INTENT_FIELDS = {'schema', 'purpose', 'run_id', 'plan_sha256', 'phase', 'input_sha256',
                      'argv', 'original_timeout_seconds', 'started_at'}
EXPECTED_STOPS = {'old37': ['vps', 'prefix'], 'migrate39': [], 'pre-native39': [],
                  'native39': ['prefix-http', 'consumer', 'vps']}


def stamp(value):
    require(type(value) is str and value.endswith('Z'), 'actual UTC timestamp required')
    result = datetime.datetime.fromisoformat(value[:-1] + '+00:00').timestamp()
    require(result > 0, 'invalid timestamp')
    return result


def host_reference(plan, value, expected=None, mode=0o600, limit=256 << 20):
    exact_keys(value, {'path', 'sha256', 'bytes'})
    actual = plan.host_path(value['path']) if value['path'].startswith(('/native-history/', '/input/')) else canonical(value['path'])
    require(actual.is_relative_to(plan.case), 'evidence outside exact case')
    if expected is not None: require(actual == expected, 'fixed evidence path mismatch')
    return read_ref({**value, 'path': str(actual)}, mode, limit)


def command_terminal(plan, path):
    value = read(path)
    require(value['schema'] == 'anas.mail-native-history-command-terminal/v1'
            and value['run_id'] == plan.run_id and value['plan_sha256'] == plan.sha256
            and value['runtime_unknown'] is False and type(value['rc']) is int
            and type(value['pid']) is int and value['pid'] > 0
            and type(value['start_ticks']) is int and value['start_ticks'] >= 0, 'unconfirmed fixture command')
    require(ticks(value['pid']) != value['start_ticks'] or value['start_ticks'] == 0, 'fixture CLI still alive')
    raw = host_reference(plan, value['stdout_stderr'], path.parent / 'stdout-stderr.bin')
    intent = read(path.parent / 'intent.json')
    for k in ['run_id', 'plan_sha256', 'phase', 'sequence', 'argv', 'kind', 'original_timeout_seconds']:
        require(intent[k] == value[k], 'fixture command intent/terminal differs')
    require(stamp(intent['started_at']) <= stamp(value['finished_at']), 'fixture command clock reversed')
    require(not (path.parent / 'unknown.json').exists(), 'historical unknown requires explicit owner recovery')
    return value, raw


def foundation_states(plan):
    result = []; seen_missing = False
    root = plan.private / 'foundation'
    for phase in FOUNDATION_PHASES:
        folder = root / phase
        if not folder.exists():
            seen_missing = True; continue
        require(not seen_missing, 'foundation phase skipped')
        directory(folder)
        value = read(folder / 'result.json')
        require(value['schema'] == 'anas.mail-native-history-foundation-phase-result/v1'
                and value['purpose'] == PURPOSE and value['run_id'] == plan.run_id
                and value['plan_sha256'] == plan.sha256 and value['phase'] == phase
                and value['status'] in {'HELD', 'FAIL', 'INCOMPLETE'}
                and value['runtime_unknown'] is False and value['case_passed'] is False, 'foundation not known terminal')
        if result: require(result[-1]['status'] == 'HELD', 'foundation continued after non-held phase')
        folders = sorted(x for x in folder.iterdir() if x.name.startswith('command-'))
        require([x.name for x in folders] == ['command-%03d' % (i + 1) for i in range(len(folders))],
                'foundation command sequence gap')
        refs = value['commands']; require(type(refs) is list and len(refs) == len(folders), 'omitted fixture command')
        for i, (entry, r) in enumerate(zip(folders, refs), 1):
            require(canonical(r['path']) == entry / 'terminal.json', 'command reference path mismatch')
            host_reference(plan, r, entry / 'terminal.json')
            terminal, raw = command_terminal(plan, entry / 'terminal.json')
            require(terminal['phase'] == phase and terminal['sequence'] == i, 'command phase mismatch')
        result.append(value)
    return result


def resources(plan, states):
    root = plan.private / 'resources'; found = {}
    expected_refs = []
    for state in states: expected_refs.extend(state['resources'])
    actual = sorted(root.glob('*.json')) if root.exists() else []
    require({str(x) for x in actual} == {x['path'] for x in expected_refs}, 'resource index incomplete')
    for row in expected_refs:
        raw = host_reference(plan, row)
        value = decode(raw)
        exact_keys(value, {'schema', 'run_id', 'plan_sha256', 'role', 'id', 'name', 'expected', 'create_terminal'})
        role = value['role']
        require(value['schema'] == 'anas.mail-native-history-created-resource/v1'
                and value['run_id'] == plan.run_id and value['plan_sha256'] == plan.sha256
                and role in RESOURCE_ROLES and role not in found and value['name'] == plan.names[role]
                and re.fullmatch(r'[a-f0-9]{64}', value['id']), 'resource binding mismatch')
        create_path = canonical(value['create_terminal']['path'])
        require(create_path.is_relative_to(plan.private / 'foundation'), 'resource creation outside foundation')
        host_reference(plan, value['create_terminal'], create_path)
        terminal, output = command_terminal(plan, create_path)
        require(terminal['kind'] == 'create' and terminal['rc'] == 0
                and re.findall(rb'(?m)^[a-f0-9]{64}$', output) == [value['id'].encode()], 'creation ID not exact')
        argv = terminal['argv']
        if role == 'network':
            require(argv[:3] == [str(plan.docker), 'network', 'create'] and argv[-1] == plan.names[role], 'network creator mismatch')
        else:
            require(argv[:3] == [str(plan.docker), 'run', '-d']
                    and '--name' in argv and argv[argv.index('--name') + 1] == plan.names[role], 'container creator mismatch')
        found[role] = value
    # Every successful persistent create must have its original ID receipt; do not adopt by name.
    for state in states:
        for r in state['commands']:
            terminal, _ = command_terminal(plan, canonical(r['path']))
            argv = terminal['argv']
            persistent = argv[:3] in ([str(plan.docker), 'run', '-d'], [str(plan.docker), 'network', 'create'])
            if persistent:
                if terminal['rc'] != 0 or not any(x['create_terminal']['path'] == r['path'] for x in found.values()):
                    raise Unknown('persistent create lacks an original confirmed ID; fence and TERM refused')
    return found


def validate_go_records(plan, bound):
    ledger_path = plan.private / 'go-executions.json'
    ledger = read(ledger_path)
    exact_keys(ledger, {'schema', 'purpose', 'run_id', 'plan_sha256', 'executions'})
    require(ledger['schema'] == 'anas.mail-native-history-go-executions/v1' and ledger['purpose'] == PURPOSE
            and ledger['run_id'] == plan.run_id and ledger['plan_sha256'] == plan.sha256
            and type(ledger['executions']) is list, 'Go execution ledger identity')
    records = {}; root = plan.private / 'go-commands'
    folders = sorted(x.name for x in root.iterdir()) if root.exists() else []
    actual_phases = []
    for phase in PHASE_NAMES:
        flags = [(plan.private / (phase + suffix)).exists() for suffix in ['-intent.json', '-result.json']]
        require(flags[0] == flags[1], 'unpaired Go intent/result')
        if flags[0]: actual_phases.append(phase)
    require(actual_phases == PHASE_NAMES[:len(actual_phases)], 'Go phase sequence gap')
    require(set(folders) == set(actual_phases) and len(ledger['executions']) == len(actual_phases), 'unsealed/omitted Go command')
    if actual_phases: require('dms' in bound and 'postgres' in bound and 'roundcube' in bound, 'Go lacks native foundation')
    input_path = plan.private / 'input.json'
    input_sha = digest(file_bytes(input_path)) if actual_phases else None
    for index, (phase, r) in enumerate(zip(actual_phases, ledger['executions'])):
        path = root / phase / 'execution.json'
        e = decode(host_reference(plan, r, path))
        exact_keys(e, EXEC_FIELDS)
        require(e['schema'] == 'anas.mail-native-history-go-execution/v1' and e['purpose'] == PURPOSE
                and e['run_id'] == plan.run_id and e['plan_sha256'] == plan.sha256 and e['phase'] == phase
                and e['input_sha256'] == input_sha and e['runtime_unknown'] is False
                and type(e['rc']) is int and e['rc'] in (0, 1)
                and type(e['pid']) is int and e['pid'] > 0
                and type(e['start_ticks']) is str and re.fullmatch(r'[1-9][0-9]*', e['start_ticks']),
                'Go command is not a known terminal')
        argv, timeout = go_argv(plan, phase, bound['dms']['id'])
        require(e['argv'] == argv and e['original_timeout_seconds'] == timeout, 'original Go command/timeout changed')
        require(ticks(e['pid']) != int(e['start_ticks']), 'Go Docker CLI birth remains alive')
        intent_path = root / phase / 'intent.json'
        intent = decode(host_reference(plan, e['intent'], intent_path))
        exact_keys(intent, EXEC_INTENT_FIELDS)
        require(intent['schema'] == 'anas.mail-native-history-go-command-intent/v1', 'Go intent schema')
        for k in EXEC_INTENT_FIELDS - {'schema'}: require(intent[k] == e[k], 'Go intent execution mismatch')
        require(stamp(e['started_at']) <= stamp(e['finished_at']), 'Go execution time reversed')
        raw = host_reference(plan, e['stdout_stderr'], root / phase / 'stdout-stderr.bin')
        result_path = plan.private / (phase + '-result.json')
        v = read(result_path); exact_keys(v, RESULT_FIELDS)
        go_intent = read(plan.private / (phase + '-intent.json'))
        exact_keys(go_intent, {'schema', 'purpose', 'run_id', 'phase', 'input_sha256', 'elf_sha256', 'pid', 'start_ticks', 'started_at'})
        require(go_intent['schema'] == 'anas.mail-native-history-phase-intent/v1', 'Go original intent schema')
        for k in set(go_intent) - {'schema'}: require(go_intent[k] == v[k], 'Go original intent/result identity changed')
        selected = next(x for x in GO_PHASES if x[0] == phase)
        require(v['schema'] == 'anas.mail-native-history-phase-result/v1' and v['purpose'] == PURPOSE
                and v['run_id'] == plan.run_id and v['phase'] == phase and v['input_sha256'] == input_sha
                and v['elf_sha256'] == plan.artifacts[selected[1]]['sha256']
                and v['status'] in {'PASS', 'FAIL'} and v['database_closed'] is True
                and type(v['pid']) is int and v['pid'] > 1 and type(v['start_ticks']) is str
                and re.fullmatch(r'[1-9][0-9]*', v['start_ticks'])
                and type(v['operations']) is list and type(v['evidence']) is dict, 'Go phase not clean terminal')
        require(stamp(e['started_at']) <= stamp(v['started_at']) <= stamp(v['finished_at']) <= stamp(e['finished_at']),
                'Go result outside actual command')
        expected_status = 'PASS' if e['rc'] == 0 else 'FAIL'
        require(v['status'] == expected_status, 'Go rc/result differs')
        name = selected[2][1:-1]
        top = re.findall(rb'(?m)^--- (PASS|FAIL|SKIP): ' + re.escape(name.encode()) + rb' \([0-9.]+s\)$', raw)
        require(top == [expected_status.encode()], 'selected actual top-level result missing/duplicated/skipped')
        if index + 1 < len(actual_phases): require(v['status'] == 'PASS', 'continued after failing Go phase')
        require(type(v['source_stops']) is list, 'source stops must be array')
        names = []
        for stop in v['source_stops']:
            exact_keys(stop, {'name', 'cancel_requested', 'join_observed', 'returned_error', 'finished_at'})
            require(stop['name'] in EXPECTED_STOPS[phase] and stop['name'] not in names
                    and stop['cancel_requested'] is True and stop['join_observed'] is True
                    and type(stop['returned_error']) is bool, 'source/consumer stop not confirmed')
            require(stamp(v['started_at']) <= stamp(stop['finished_at']) <= stamp(v['finished_at']), 'source stop time')
            names.append(stop['name'])
        require(names == [x for x in EXPECTED_STOPS[phase] if x in names], 'source stop order differs')
        if v['status'] == 'PASS':
            require(names == EXPECTED_STOPS[phase], 'successful phase missing source stop')
            require(all(not x['returned_error'] for x in v['source_stops'] if x['name'] != 'consumer'), 'normal source join error')
        records[phase] = {'result': v, 'result_ref': ref(result_path), 'execution_ref': ref(path)}
    return records, ref(ledger_path)


def export_paths(plan):
    # Keep original credentials and actual command bytes in the sealed private export.
    # Live PG data is not a coherent backup and is deliberately not represented here.
    paths = []
    excluded = [plan.private / 'foundation/writer-fence', plan.private / 'foundation/teardown']
    for root in [plan.private, plan.dms / 'evidence', plan.rc / 'evidence', plan.dms / 'input',
                 plan.rc / 'input', plan.rc / 'rc-input', plan.case / 'sources']:
        if not root.exists(): continue
        for p in root.rglob('*'):
            require(not p.is_symlink(), 'raw export symlink')
            if any(p.is_relative_to(x) for x in excluded) or p == plan.private / 'pre-teardown-export.json': continue
            if p.is_file(): paths.append(p)
            else: require(p.is_dir(), 'raw export special node')
    dovecot = plan.dms / 'config/dovecot.cf'
    if dovecot.exists(): paths.append(dovecot)
    return sorted(set(paths))


def validate_export(plan):
    p = plan.private / 'pre-teardown-export.json'; v = read(p, 32 << 20)
    exact_keys(v, {'schema', 'purpose', 'run_id', 'plan_sha256', 'archive_sha256', 'archive_bytes',
                   'sealed_at', 'owner_export_receipt_sha256', 'files'})
    require(v['schema'] == 'anas.mail-native-history-pre-teardown-export/v1' and v['purpose'] == PURPOSE
            and v['run_id'] == plan.run_id and v['plan_sha256'] == plan.sha256
            and type(v['archive_bytes']) is int and v['archive_bytes'] > 0
            and re.fullmatch(r'[a-f0-9]{64}', v['archive_sha256'])
            and re.fullmatch(r'[a-f0-9]{64}', v['owner_export_receipt_sha256'])
            and type(v['files']) is list, 'actual owner export descriptor required')
    stamp(v['sealed_at'])
    seen = set()
    for x in v['files']:
        exact_keys(x, {'path', 'sha256', 'bytes', 'mode'})
        path = canonical(x['path'])
        require(path not in seen and type(x['mode']) is int and x['mode'] in (0o600, 0o644, 0o700), 'export file mode/duplicate')
        host_reference(plan, {k: x[k] for k in ['path', 'sha256', 'bytes']}, path, x['mode'])
        seen.add(path)
    require(seen == set(export_paths(plan)), 'raw export omitted or changed private evidence')
    return ref(p)
    # This guest comparison does not prove the Mac archive transport. The sole owner
    # must first hash/extract/read every archive member and pin its actual receipt.


def validate_inventory(plan, bound, raw):
    rows = [decode(x) for x in raw.splitlines() if x.strip()]
    selected = []
    for row in rows:
        require(type(row) is dict and all(k in row for k in ['ID', 'Names', 'Labels']), 'Docker inventory shape')
        name = row['Names']; labels = row['Labels']
        require(type(name) is str and type(labels) is str, 'Docker inventory fields')
        own = name.startswith('anas_mail_history_') and name.endswith('_' + plan.sid)
        probe = name.startswith('anas_mail_history_probe_' + plan.sid + '_')
        label = ('anas.mail-runtime-test=' + str(plan.dms)) in labels or ('anas.mail-runtime-test=' + str(plan.rc)) in labels
        if own or probe or label:
            require(not probe, 'original ephemeral PHP probe still exists')
            selected.append((name, row['ID']))
    expected = sorted((x['name'], x['id']) for k, x in bound.items() if k != 'network')
    require(sorted(selected) == expected, 'unbound/missing native fixture container')
    return {'owned_containers': [{'name': n, 'id': i} for n, i in expected], 'ephemeral_probe_count': 0}


def validate_container_fence(plan, records, raw):
    v = decode(raw)
    exact_keys(v, {'schema', 'run_id', 'plan_sha256', 'queried_elf_paths', 'active', 'births', 'go_results'})
    require(v['schema'] == 'anas.mail-native-history-container-writer-fence/v1' and v['run_id'] == plan.run_id
            and v['plan_sha256'] == plan.sha256 and v['active'] == []
            and v['queried_elf_paths'] == ['/input/dms.test', '/input/service.test',
                '/native-history/private/bin/old37-service.test', '/native-history/private/bin/current39-service.test'],
            'actual container writer fence missing')
    require(type(v['births']) is list and type(v['go_results']) is list
            and len(v['births']) == len(records) == len(v['go_results']), 'writer fence result set')
    for phase, b, r in zip(records, v['births'], v['go_results']):
        exact_keys(b, {'phase', 'pid', 'expected_start_ticks', 'current_start_ticks'})
        exact_keys(r, {'phase', 'sha256'})
        result = records[phase]['result']
        require(b['phase'] == r['phase'] == phase and b['pid'] == result['pid']
                and b['expected_start_ticks'] == result['start_ticks']
                and type(b['current_start_ticks']) is str and re.fullmatch(r'[0-9]+', b['current_start_ticks'])
                and b['current_start_ticks'] != b['expected_start_ticks']
                and r['sha256'] == records[phase]['result_ref']['sha256'], 'exact Go birth/result changed')
    return v


def writer_fence(plan, job):
    states = foundation_states(plan); bound = resources(plan, states)
    records, ledger = validate_go_records(plan, bound); exported = validate_export(plan)
    container = {'state': 'not-created', 'actual': None, 'terminal': None}
    pg = {'state': 'not-created', 'actual': None, 'terminal': None}
    if 'dms' in bound:
        result = job.docker('exec', '-i', bound['dms']['id'], 'python3', '-',
                            data=FENCE_READ_SCRIPT.encode(), timeout=30)
        container = {'state': 'observed', 'actual': validate_container_fence(plan, records, result.stdout),
                     'terminal': result.evidence}
    else: require(not records, 'Go cannot precede DMS')
    if 'postgres' in bound:
        result = job.docker('exec', '-i', bound['postgres']['id'], 'sh', '-c',
            'export PGPASSWORD="$POSTGRES_PASSWORD"; exec psql -X -h 127.0.0.1 -U fixture_bootstrap -d postgres -v ON_ERROR_STOP=1 -qAt',
            data=PG_FENCE_SQL.encode(), timeout=10)
        value = decode(result.stdout)
        exact_keys(value, {'database', 'role', 'active_clients', 'postmaster_started_at'})
        require(value['database'] == 'anas_mail_cold_1025' and value['role'] == 'anas_mail_model'
                and type(value['active_clients']) is int and value['active_clients'] == 0, 'actual model PG clients remain')
        proof_path = plan.private / 'foundation-proof.json'
        if proof_path.exists():
            require(value['postmaster_started_at'] == read(proof_path)['database']['postmaster_started_at'], 'PG birth drift')
        pg = {'state': 'observed', 'actual': value, 'terminal': result.evidence}
    else: require(not records, 'Go cannot precede PG')
    listing = job.docker(*FENCE_INVENTORY_ARGS, timeout=5)
    inventory = validate_inventory(plan, bound, listing.stdout)
    return {'executed_go_phases': list(records), 'phase_statuses': {k: x['result']['status'] for k, x in records.items()},
            'resources': {k: ref(plan.private / 'resources' / (k + '.json')) for k in bound},
            'go_execution_ledger': ledger, 'sealed_raw_export': exported, 'container_fence': container,
            'pg_fence': pg, 'inventory': inventory, 'inventory_terminal': listing.evidence,
            'case_passed': False, 'not_a_cold_backup': True}


def verified_fence(plan):
    path = plan.private / 'foundation/writer-fence/result.json'; v = read(path)
    require(v['schema'] == 'anas.mail-native-history-foundation-phase-result/v1'
            and v['phase'] == 'writer-fence' and v['status'] == 'FENCED' and v['run_id'] == plan.run_id
            and v['plan_sha256'] == plan.sha256 and v['runtime_unknown'] is False and v['case_passed'] is False,
            'complete original writer fence required')
    require(0 <= time.time() - stamp(v['finished_at']) <= 60, 'writer fence is stale; do not stop or refresh silently')
    states = foundation_states(plan); bound = resources(plan, states)
    records, ledger = validate_go_records(plan, bound)
    require(v['data']['executed_go_phases'] == list(records) and v['data']['go_execution_ledger'] == ledger,
            'execution set changed after writer fence')
    require(v['data']['resources'] == {k: ref(plan.private / 'resources' / (k + '.json')) for k in bound}, 'resource set changed')
    require(v['data']['sealed_raw_export'] == validate_export(plan), 'private export changed')
    all_terminals = {}
    for r in v['commands']:
        host_reference(plan, r)
        t, raw = command_terminal(plan, canonical(r['path']))
        require(t['rc'] == 0 and t['kind'] == 'read' and t['phase'] == 'writer-fence', 'writer fence command is not read-only success')
        all_terminals[r['path']] = (t, raw)
    cf = v['data']['container_fence']
    if 'dms' in bound:
        t, raw = all_terminals[cf['terminal']['path']]
        require(t['argv'] == [str(plan.docker), 'exec', '-i', bound['dms']['id'], 'python3', '-']
                and t['original_timeout_seconds'] == 30
                and file_bytes(Path(cf['terminal']['path']).parent / 'stdin.bin') == FENCE_READ_SCRIPT.encode(),
                'writer fence producer changed')
        require(cf['state'] == 'observed' and cf['actual'] == validate_container_fence(plan, records, raw), 'writer fence raw mismatch')
    else: require(cf == {'state': 'not-created', 'actual': None, 'terminal': None}, 'uncreated DMS falsely observed')
    pg = v['data']['pg_fence']
    if 'postgres' in bound:
        t, raw = all_terminals[pg['terminal']['path']]
        require(t['argv'] == [str(plan.docker), 'exec', '-i', bound['postgres']['id'], 'sh', '-c',
            'export PGPASSWORD="$POSTGRES_PASSWORD"; exec psql -X -h 127.0.0.1 -U fixture_bootstrap -d postgres -v ON_ERROR_STOP=1 -qAt']
            and t['original_timeout_seconds'] == 10
            and file_bytes(Path(pg['terminal']['path']).parent / 'stdin.bin') == PG_FENCE_SQL.encode(),
            'PG fence producer changed')
        require(pg['state'] == 'observed' and decode(raw) == pg['actual'] and pg['actual']['active_clients'] == 0, 'PG fence raw mismatch')
    else: require(pg == {'state': 'not-created', 'actual': None, 'terminal': None}, 'uncreated PG falsely observed')
    t, raw = all_terminals[v['data']['inventory_terminal']['path']]
    require(t['argv'] == [str(plan.docker), *FENCE_INVENTORY_ARGS] and t['original_timeout_seconds'] == 5
            and validate_inventory(plan, bound, raw) == v['data']['inventory'], 'inventory producer changed')
    require(len(all_terminals) == 1 + ('dms' in bound) + ('postgres' in bound), 'unexpected writer fence command')
    return states, bound, ref(path)


def check_container(plan, role, record, raw):
    rows = decode(raw); require(type(rows) is list and len(rows) == 1, 'one exact container required')
    c = rows[0]; expected = record['expected']
    require(c['Id'] == record['id'] and c['Name'] == '/' + record['name']
            and c['Config']['Labels'].get('anas.mail-runtime-test') == expected['label']
            and c['Config']['Image'] == expected['image']
            and c['HostConfig']['NetworkMode'] == expected['network']
            and c['HostConfig']['Privileged'] is False and c['HostConfig']['RestartPolicy']['Name'] in ('', 'no')
            and c['State']['Status'] in {'created', 'running', 'exited'}
            and type(c['State']['Running']) is bool and not c['State'].get('Restarting'),
            'exact fixture container identity/state refused')
    actual_mounts = {x['Destination']: (x['Source'], x['RW']) for x in c['Mounts'] if x['Type'] == 'bind'}
    require(actual_mounts == {x[0]: (x[1], x[2]) for x in expected['mounts']}, 'fixture mounts drift')
    require(not c['HostConfig'].get('PortBindings') and all(not x for x in c['NetworkSettings'].get('Ports', {}).values()),
            'fixture unexpectedly published')
    if expected.get('caps') is not None:
        normalize = lambda xs: sorted(x.removeprefix('CAP_') for x in (xs or []))
        require(normalize(c['HostConfig']['CapDrop']) == ['ALL']
                and normalize(c['HostConfig']['CapAdd']) == sorted(expected['caps']), 'fixture capabilities drift')
    proof = plan.private / 'foundation-proof.json'
    if proof.exists() and role in read(proof)['containers']:
        actual = {'id': c['Id'], 'image': c['Image'], 'created': c['Created'], 'started_at': c['State']['StartedAt']}
        require(actual == read(proof)['containers'][role], 'fixture original container birth changed')
    return c


def remove_container(plan, job, role, record):
    timeout = 120 if role == 'dms' else 90
    observed = job.docker('inspect', record['id'], timeout=timeout)
    c = check_container(plan, role, record, observed.stdout)
    logs = job.docker('logs', record['id'], timeout=timeout, check=False)
    require(logs.returncode == 0, 'fixture log export failed')
    extra = []
    if role == 'dms':
        state = job.docker('inspect', '--format', '{{json .State}}', record['id'], timeout=120)
        latest = decode(state.stdout)
        require(latest['StartedAt'] == c['State']['StartedAt'] and latest['Status'] in {'running', 'exited'}
                and type(latest['Running']) is bool and not latest.get('Restarting'), 'DMS birth/state changed before normal stop')
        c['State'] = latest
        extra.append(state.evidence)
        if c['State']['Running']:
            supervisor = job.docker('exec', record['id'], 'supervisorctl', 'status', timeout=120, check=False)
            extra.append(supervisor.evidence)  # Original check=False, result remains factual.
    stop = []
    if c['State']['Running']:
        # SIGTERM only. A timeout leaves the exact child/container for owner inspection.
        signal = job.docker('kill', '--signal', 'TERM', record['id'], timeout=20, kind='normal-stop')
        require(signal.stdout.decode().strip() == record['id'], 'normal TERM reply identity differs')
        waited = job.docker('wait', record['id'], timeout=45, kind='normal-stop')
        require(re.fullmatch(rb'[0-9]+\n?', waited.stdout) is not None, 'container terminal exit code missing')
        stop = [signal.evidence, waited.evidence]
    removed = job.docker('rm', '-v', record['id'], timeout=timeout, kind='remove')
    require(removed.stdout.decode().strip() == record['id'], 'normal non-force remove reply differs')
    return {'role': role, 'id': record['id'], 'inspect': observed.evidence, 'logs': logs.evidence,
            'original_extra_reads': extra, 'normal_stop': stop, 'remove': removed.evidence}


def remove_network(plan, job, record):
    result = job.docker('network', 'inspect', record['id'], timeout=120)
    rows = decode(result.stdout)
    require(type(rows) is list and len(rows) == 1, 'one exact owned network required')
    value = rows[0]
    require(value['Id'] == record['id'] and value['Name'] == record['name'] and value['Internal'] is True
            and value['Labels'].get('anas.mail-runtime-test') == str(plan.dms)
            and not value['Containers'], 'owned network identity/membership mismatch')
    removed = job.docker('network', 'rm', record['id'], timeout=120, kind='remove')
    require(removed.stdout.decode().strip() == record['id'], 'normal network remove reply differs')
    return {'id': record['id'], 'inspect': result.evidence, 'remove': removed.evidence}


def remove_runtime_copies(plan, job):
    job.admit(30)  # Original private removal and final JSON allocation, after all terminal resources.
    original_dms = ['input/dms.json', 'input/native.json', 'input/dms.env', 'input/key.pem',
                    'input/worker-native.json', 'input/vps-crosshost.json', 'input/vps-public.json', 'config/dovecot.cf']
    original_rc = ['input/pg.env', 'rc-input/config.json']
    original_shared = ['input/roundcube-store.json', 'input/roundcube-native.json', 'input/worker-native.json', 'input/vps-crosshost.json']
    additions = ['prefix-runtime.json', 'vps-runtime.json', 'source-tls/key.pem', 'notify-tls/key.pem']
    paths = [plan.dms / x for x in original_dms + original_shared] + [plan.rc / x for x in original_rc] + [plan.private / x for x in additions]
    rows = []
    for path in sorted(set(paths)):
        canonical(path)
        try: st = path.lstat()
        except FileNotFoundError:
            rows.append({'path': str(path), 'state': 'absent'}); continue
        require(stat.S_ISREG(st.st_mode) and st.st_nlink == 1 and st.st_uid == os.geteuid()
                and stat.S_IMODE(st.st_mode) == 0o600, 'runtime credential copy ownership/mode changed')
        path.unlink()
        fd = os.open(path.parent, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
        try: os.fsync(fd)
        finally: os.close(fd)
        require(not path.exists(), 'credential copy removal not observed')
        rows.append({'path': str(path), 'state': 'removed'})
    require(all(not p.exists() for p in paths), 'original credential removal predicate false')
    return rows


def teardown(plan, job):
    states, bound, fence = verified_fence(plan)
    removed = []
    for role in ['roundcube', 'postgres', 'dms']:
        if role in bound: removed.append(remove_container(plan, job, role, bound[role]))
    network = remove_network(plan, job, bound['network']) if 'network' in bound else None
    credentials = remove_runtime_copies(plan, job)
    return {'writer_fence': fence, 'fixture_container_removals': removed, 'network_removal': network,
            'runtime_credentials': credentials, 'original_runtime_credentials_removed': True,
            'foundation_statuses': {x['phase']: x['status'] for x in states},
            'core_stop_executed_here': False, 'case_passed': False,
            'remaining_complete_scope_close_seconds': 1945, 'post_release_seconds': 450}


def main():
    entry = time.monotonic(); os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--plan', type=Path, required=True)
    parser.add_argument('--phase', choices=['writer-fence', 'teardown'], required=True)
    args = parser.parse_args()
    require(FINAL_INPUTS_FROZEN is True and sys.platform == 'linux', 'unfrozen or non-Linux teardown refused')
    plan = Plan(args.plan); job = Phase(plan, args.phase, entry)
    try:
        data = writer_fence(plan, job) if args.phase == 'writer-fence' else teardown(plan, job)
        job.finish('FENCED' if args.phase == 'writer-fence' else 'STOPPED', data)
    except BaseException as exc:
        status = 'UNKNOWN' if isinstance(exc, Unknown) or (job.started_child is not None and job.started_child.poll() is None) else 'INCOMPLETE' if isinstance(exc, Incomplete) else 'FAIL'
        job.finish(status, error_type=type(exc).__name__)
        raise SystemExit(2 if status == 'UNKNOWN' else 1)


if __name__ == '__main__': main()
