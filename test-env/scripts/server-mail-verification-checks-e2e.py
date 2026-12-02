#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-122
"""One T122 guest flow. Default disabled; no browser, SSH, or builder is spawned.

The sole owner must bind a new normal39 fixture, real Mac capture/observer and
normal close before deriving an executable copy. The reviewed originals remain
immutable. This module has no runtime action on import.
"""
import argparse
import contextlib
import datetime as dt
from fractions import Fraction
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import stat
import sys
import time

FINAL_INPUTS_FROZEN = False
CASE_ID = 'MAILMOD-T-122'
CASE_SECONDS_PROPOSAL = 12590
# Design-r1 12175 remains historical: actual observer1700 + transport30
# + return20 adds50; real origin30 and Start controls45 add75. No original call
# is shortened. The12300 revision is retained; two H120 normal restoration
# csrf/login calls add240 for actual LocalSessionIdleTTL30m. This12540 candidate
# is not formal admission and does not renew the Mail run900 or A receipt.
# The original12540 source remains frozen. This owner-connected revision adds
# only shared tool preparation/gates30 and the original final common-job poll20:
#12590 is still a proposal, not admission. All verification/HTTP/run windows stay.
POST_RELEASE_SECONDS = 450
NORMAL_CLOSE_SECONDS = 1945
PRIVATE_EXPORT_SECONDS = 300
STAGE_SECONDS = 180
# These are allocations from the existing100, not added timeout windows.
BOOKKEEPING_SECONDS = {'stage': 5, 'fixture': 5, 'initial': 5, 'full': 10,
    'baseline': 5, 'attach': 5, 'apply': 10, 'mounts': 5, 'pg-before': 5,
    'browser': 10, 'pg-after': 5, 'restore': 10, 'export': 5, 'completion': 15}
PHASES = (('fixture', 520), ('initial', 565), ('full', 1430), ('baseline', 120),
          ('attach', 360), ('apply', 1645), ('mounts', 40), ('pg-before', 60),
          ('browser', 2235), ('pg-after', 60), ('restore', 3010))
OWNER_FINAL_POLL_SECONDS = 20
TAIL_SECONDS = PRIVATE_EXPORT_SECONDS + NORMAL_CLOSE_SECONDS + 20 + OWNER_FINAL_POLL_SECONDS
SOURCE_NAMES = ('adapter', 'fixture_helper', 'module_helper', 'capture', 'observer',
                'browser_transport', 'browser_owner', 'scope_owner', 'scope_closer')
IMAGE_NAMES = {'postgres', 'mail', 'mail_dms', 'mail_webmail', 'samba_dc',
    'samba_dc_anchor', 'llng', 'user_portal', 'traefik', 'bookkeeping'}
DEPENDENCY_NAMES = IMAGE_NAMES - {'postgres', 'mail'}
CHECK_LAYERS = {'policy': 'configuration', 'source-access': 'authorization',
    'source-status': 'source', 'source-route': 'source', 'provider-route': 'source',
    'native-projection': 'native', 'dns': 'dns', 'dependencies': 'dependencies',
    'authorization': 'authorization', 'notification': 'notification'}
ACTIVE_STEPS = (('start', 'POST', '/api/setup/verification', 40, 55),
    ('checks-one', 'POST', '/api/setup/verification/checks', 145, 220),
    ('import', 'GET', '/api/setup/verification', 30, 75),
    ('confirm-original', None, None, 0, 15),
    ('recheck', 'POST', '/api/setup/verification/recheck', 40, 115),
    ('stale-checks', 'GET', '/api/setup/verification', 30, 60),
    ('checks-two', 'POST', '/api/setup/verification/checks', 145, 220),
    ('cancel', 'POST', '/api/setup/verification/cancel', 30, 105))


def load_module(name, path):
    spec = importlib.util.spec_from_file_location(name, path)
    module = importlib.util.module_from_spec(spec)
    sys.modules[name] = module
    spec.loader.exec_module(module)
    return module


# Import only the adjacent pure adapter; it does not instantiate a fixture.
a = load_module('cui_core_adapter', Path(__file__).with_name('mail-verification-checks-core-adapter.py'))
require = a.require


def exact_keys(value, names, reason):
    require(isinstance(value, dict) and set(value) == set(names), reason)


def integer(value, minimum=0):
    return isinstance(value, int) and not isinstance(value, bool) and value >= minimum


def timestamp(value):
    # API time.Time JSON may retain its explicit offset; browser dates use Z.
    # Keep nanoseconds exact so normalization cannot relax a deadline or equality.
    require(isinstance(value, str) and len(value) <= 40, 'timestamp-shape')
    match = re.fullmatch(
        r'(?P<whole>[0-9]{4}-[0-9]{2}-[0-9]{2}T(?:[01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9])'
        r'(?:\.(?P<fraction>[0-9]{1,9}))?'
        r'(?P<zone>Z|[+-](?:[01][0-9]|2[0-3]):[0-5][0-9])', value)
    require(match is not None, 'timestamp-shape')
    zone = '+00:00' if match['zone'] == 'Z' else match['zone']
    try:
        parsed = dt.datetime.fromisoformat(match['whole'] + zone).astimezone(dt.timezone.utc)
    except (ValueError, OverflowError):
        require(False, 'timestamp-value')
    elapsed = parsed - dt.datetime(1970, 1, 1, tzinfo=dt.timezone.utc)
    fraction = match['fraction'] or ''
    return Fraction(elapsed.days * 86400 + elapsed.seconds) + Fraction(
        int(fraction or '0'), 10 ** len(fraction))


def reference(value, *, parent=None, private=False, maximum=128 * 1024 * 1024):
    exact_keys(value, ('path', 'sha256', 'bytes'), 'file-reference-keys')
    require(re.fullmatch(r'[a-f0-9]{64}', value['sha256'] or '')
            and integer(value['bytes']) and value['bytes'] <= maximum, 'file-reference-shape')
    path = a.canonical(value['path'])
    if parent is not None:
        require(path.is_relative_to(a.canonical(parent)), 'reference-outside-fixed-parent')
    info = path.lstat()
    require(stat.S_ISREG(info.st_mode) and info.st_nlink == 1 and info.st_uid == os.geteuid()
            and info.st_size == value['bytes'], 'reference-file-identity')
    if private:
        require(stat.S_IMODE(info.st_mode) == 0o600, 'reference-not-private')
    require(a.sha(path) == value['sha256'], 'reference-byte-mismatch')
    return path


def file_reference(path):
    path = a.canonical(path)
    return {'path': str(path), 'sha256': a.sha(path), 'bytes': path.stat().st_size}


def read_reference(value, **kwargs):
    return a.unique_json(reference(value, **kwargs).read_bytes())


def gate_final_input(path):
    """Before any fixture constructor, process, socket or output-directory write."""
    require(FINAL_INPUTS_FROZEN is True, 'T122-candidate-UNFROZEN-not-executable')
    require(sys.platform == 'linux' and os.geteuid() == 0, 'owned-Linux-root-required')
    value = a.read_private(path)
    exact_keys(value, ('schema', 'case_id', 'vm_id', 'scope', 'inputs', 'workspace',
        'hard_deadline_unix', 'stage_started_unix', 'fixture', 'products',
        'normal_build_review', 'prelease_review', 'actual_binding_review',
        'guest_binaries', 'sources', 'migration_checksums', 'roles'), 'T122-input-keys')
    require(value['schema'] == 'anas.mail-T122-private-input/v1' and value['case_id'] == CASE_ID,
            'T122-input-purpose')
    vm = value['vm_id']
    require(isinstance(vm, str) and re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}', vm), 'vm-identity')
    suffix = vm[-12:]
    scope = a.canonical(value['scope'])
    inputs = a.canonical(value['inputs'])
    require(scope == Path('/var/lib/anas-mail-go-test-' + suffix)
            and inputs == Path('/opt/anas-mail-formal-' + suffix)
            and a.canonical(value['workspace']).is_relative_to(scope), 'exact-guest-scope')
    require(Path('/var/lib/cloud/data/instance-id').read_text().strip() == vm
            and Path('/sys/firmware/qemu_fw_cfg').exists(), 'actual-guest-identity')
    require(isinstance(value['hard_deadline_unix'], (int, float))
            and isinstance(value['stage_started_unix'], (int, float))
            and value['hard_deadline_unix'] > time.time(), 'hard-deadline')
    require(value['hard_deadline_unix'] - value['stage_started_unix'] > CASE_SECONDS_PROPOSAL,
            'original-whole-case-gate-not-admitted')
    require(0 <= time.time() - value['stage_started_unix'] <= STAGE_SECONDS + BOOKKEEPING_SECONDS['stage'],
            'original-stage-window-elapsed')
    exact_keys(value['sources'], SOURCE_NAMES, 'exact-source-inputs')
    for source in value['sources'].values():
        reference(source, parent=inputs)
    require(reference(value['sources']['adapter'], parent=inputs)
            == Path(__file__).with_name('mail-verification-checks-core-adapter.py'), 'adjacent-adapter-identity')
    products = read_reference(value['products'], parent=inputs, private=True)
    require(products.get('schema') == 'anas.mail-fresh-runtime-products/v1'
            and products.get('schema_version') == 39
            and products.get('all_five_ELFs_normally_rebuilt') is True
            and products.get('runtime_images_must_be_rebuilt') is True
            and products.get('fresh_fixture_required') is True, 'final-normal39-product-required')
    exact_keys(value['guest_binaries'], ('anas', 'anasd'), 'guest-binaries')
    for name, item in value['guest_binaries'].items():
        binary = reference(item, parent=inputs)
        require(binary.read_bytes()[:4] == b'\x7fELF'
                and item['sha256'] == products['binaries'][name]['sha256'], 'normal-ELF-mismatch')
    # A new root/sole-owner actual binding is indispensable. Existing T099/T118
    # reviews and their success words do not stand in for this exact schema.
    binding = read_reference(value['actual_binding_review'], parent=inputs, private=True)
    exact_keys(binding, ('schema', 'case_id', 'vm_id', 'scope', 'hard_deadline_unix',
        'products_sha256', 'normal_build_review_sha256', 'prelease_review_sha256',
        'main_sha256', 'source_sha256', 'fixture_sha256', 'role_sha256',
        'migration_checksums', 'guest_binary_sha256', 'stage_started_unix',
        'inputs', 'workspace', 'runtime_admitted'), 'actual-binding-keys')
    require(binding['schema'] == 'anas.mail-T122-actual-input-approval/v1'
            and binding['case_id'] == CASE_ID and binding['vm_id'] == vm
            and binding['scope'] == str(scope)
            and binding['hard_deadline_unix'] == value['hard_deadline_unix']
            and binding['runtime_admitted'] is True and binding['main_sha256'] == a.sha(__file__)
            and binding['products_sha256'] == value['products']['sha256']
            and binding['source_sha256'] == {k: v['sha256'] for k, v in value['sources'].items()}
            and binding['fixture_sha256'] == value['fixture']['sha256']
            and binding['role_sha256'] == {k: v['sha256'] for k, v in value['roles'].items()}
            and binding['migration_checksums'] == value['migration_checksums']
            and binding['guest_binary_sha256'] == {k: v['sha256'] for k, v in value['guest_binaries'].items()}
            and binding['stage_started_unix'] == value['stage_started_unix']
            and binding['inputs'] == str(inputs) and binding['workspace'] == value['workspace'],
            'actual-binding-mismatch')
    for name in ('normal_build_review', 'prelease_review'):
        reference(value[name], parent=inputs, private=True)
        require(binding[name + '_sha256'] == value[name]['sha256'], 'actual-review-not-bound')
    checksums = value['migration_checksums']
    require(isinstance(checksums, list) and len(checksums) == 39
            and all(isinstance(x, str) and re.fullmatch(r'[a-f0-9]{64}', x) for x in checksums),
            'complete39-migration-inputs')
    exact_keys(value['roles'], ('administrator', 'ordinary'), 'two-normal-human-roles')
    for item in value['roles'].values():
        reference(item, parent=inputs, private=True)
    fixture = read_reference(value['fixture'], parent=inputs, private=True)
    require(fixture['vm_id'] == vm and fixture['scope'] == str(scope)
            and fixture['workspace'] == value['workspace'] and fixture['provider'] == 'llng'
            and fixture['core'] == value['guest_binaries']['anas']['path']
            and fixture['core_sha256'] == products['binaries']['anas']['sha256']
            and fixture['mail_sha256'] == products['binaries']['anas-mail']['sha256']
            and set(fixture['images']) == IMAGE_NAMES
            and set(fixture['dependency_suffixes']) == DEPENDENCY_NAMES
            and len(fixture['dependency_suffixes']) == 8, 'normal-fixture-mismatch')
    require(time.time() - value['stage_started_unix'] <= STAGE_SECONDS + BOOKKEEPING_SECONDS['stage'],
            'input-validation-exceeded-original-stage')
    return value, fixture


def snapshot_query(operation):
    require(operation is None or isinstance(operation, str)
            and re.fullmatch(r'verify-[a-f0-9]{32}', operation), 'SQL-operation-not-fixed')
    predicate = 'false' if operation is None else "operation_id='" + operation + "'"
    # No caller-provided SQL or mutable table/column identifiers. Everything is
    # read in one RR transaction; the original psql process timeout remains8.
    return """BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL statement_timeout='8s';
WITH own AS (SELECT * FROM mail.setup_verification_run WHERE %s),
r AS (SELECT id,operation_id,owner_anchor,administrator_anchor,session_id,draft_revision,
 request,target,postgres_started_at,version,state,reason,binding,binding_checked_at,
 binding_receipt IS NOT NULL AS receipt_present,lease_token IS NOT NULL AS lease_present,
 created_at,updated_at,expires_at FROM own),
c AS (SELECT attempt,version,state,reason,started_at,lease_until,host_before_at,host_after_at,
 finished_at,results FROM mail.setup_verification_checks WHERE run_id IN(SELECT id FROM own)),
s AS (SELECT version,name,layer,state,reason,checked_at FROM mail.setup_verification_step
 WHERE run_id IN(SELECT id FROM own)),
e AS (SELECT id,kind,state,reason,planned_at,started_at,finished_at
 FROM mail.setup_verification_effect WHERE run_id IN(SELECT id FROM own)),
t AS (SELECT o.id AS run_id,m.id AS mailbox_id,m.owner_anchor,m.authorization_epoch,
 p.authorization_epoch AS projection_epoch,p.revision AS projection_revision,
 w.owner_anchor AS session_owner,w.revoked_at AS session_revoked,w.expires_at AS session_expires
 FROM own o JOIN mail.mailbox m ON m.id=(o.target->>'mailbox_id')::uuid
 JOIN mail.mailbox_projection p ON p.mailbox_id=m.id
 JOIN mail.web_session w ON w.id=o.session_id)
SELECT jsonb_build_object('database',current_database(),'pg_started',pg_postmaster_start_time(),
 'epoch',(SELECT postgres_started_at FROM mail.runtime_start WHERE singleton),
 'migrations',(SELECT jsonb_agg(jsonb_build_object('version',version,'checksum',checksum) ORDER BY version)
 FROM mail.schema_migration),
 'operations',(SELECT coalesce(jsonb_agg(operation_id ORDER BY operation_id),'[]'::jsonb)
 FROM mail.setup_verification_run),
 'run',coalesce((SELECT jsonb_agg(to_jsonb(r)) FROM r),'[]'::jsonb),
 'checks',coalesce((SELECT jsonb_agg(to_jsonb(c) ORDER BY attempt) FROM c),'[]'::jsonb),
 'steps',coalesce((SELECT jsonb_agg(to_jsonb(s) ORDER BY version,name) FROM s),'[]'::jsonb),
 'effects',coalesce((SELECT jsonb_agg(to_jsonb(e) ORDER BY kind,id) FROM e),'[]'::jsonb),
 'target',coalesce((SELECT jsonb_agg(to_jsonb(t)) FROM t),'[]'::jsonb));
COMMIT;
""" % predicate


def check_snapshot_base(value, fixture, checksums):
    exact_keys(value, ('database', 'pg_started', 'epoch', 'migrations', 'operations',
                       'run', 'checks', 'steps', 'effects', 'target'), 'PG-snapshot-keys')
    require(value['database'] == fixture.config['mail_db'] and value['pg_started'] == value['epoch'],
            'actual-PG-start-epoch')
    require(value['migrations'] == [{'version': i + 1, 'checksum': v} for i, v in enumerate(checksums)],
            'actual39-schema-checksum-mismatch')
    require(isinstance(value['operations'], list) and len(value['operations']) <= 4096
            and value['operations'] == sorted(set(value['operations'])), 'bounded-operation-inventory')
    for key in ('run', 'checks', 'steps', 'effects', 'target'):
        require(isinstance(value[key], list), 'PG-array-not-array')


def validate_transport(root, item, seconds, *, success):
    exact_keys(item, ('label', 'source_sha256', 'process_result', 'owned_initial',
        'owned_final', 'stdout', 'stderr'), 'transport-bundle-keys')
    require(re.fullmatch(r'[a-z0-9-]{1,64}', item['label']), 'transport-label')
    result = read_reference(item['process_result'], parent=root, private=True)
    initial = read_reference(item['owned_initial'], parent=root, private=True)
    final = read_reference(item['owned_final'], parent=root, private=True)
    for key in ('stdout', 'stderr'):
        reference(item[key], parent=root, private=True)
    required = ('exit_code', 'timed_out', 'owned_descendants_stopped', 'identity_kind',
        'argument_transition_processes', 'reused_or_changed_birth_pids_ignored',
        'observation_error', 'cleanup_error', 'elapsed_seconds')
    exact_keys(result, required, 'original-transport-result-keys')
    require(result['identity_kind'] == initial.get('identity_kind') == final.get('identity_kind')
            == 'Darwin kernel PID/UID/microsecond birth', 'actual-process-identity-kind')
    require(integer(initial.get('root_pid'), 1) and isinstance(initial.get('identities'), list)
            and isinstance(final.get('identities'), list) and final['identities']
            and any(x.get('pid') == initial['root_pid'] for x in final['identities']),
            'actual-started-process-ledger-missing')
    require(result['timed_out'] is False and result['owned_descendants_stopped'] is True
            and result['observation_error'] is None and result['cleanup_error'] is None
            and initial.get('initial_observation_error') is None
            and final.get('unresolved_user_changes') == []
            and isinstance(result['elapsed_seconds'], (int, float))
            and 0 <= result['elapsed_seconds'] <= seconds + 30,
            'actual-browser-terminal-or-cleanup-unknown')
    require(integer(result['exit_code']), 'actual-browser-no-terminal')
    if success:
        require(result['exit_code'] == 0, 'actual-browser-failed')
    return result


def view_from_response(record, operation):
    exact_keys(record, ('step', 'method', 'path', 'status', 'request', 'response',
        'started_at', 'finished_at', 'budget_seconds'), 'active-response-record-keys')
    require(record['method'] in ('GET', 'POST') and record['path'].startswith('/api/setup/verification')
            and record['status'] == 200, 'actual-active-response-not-success')
    raw = record['response']
    require(isinstance(raw, dict), 'actual-view-not-object')
    require(raw.get('schema') == ('anas.mail-verification-checks/v1' if record['path'].endswith('/checks')
                                 else 'anas.mail-verification-run/v1'), 'actual-response-schema')
    view = raw.get('verification')
    require(isinstance(view, dict) and view.get('operation_id') == operation
            and view.get('enabled') is False and view.get('can_enable') is False
            and integer(view.get('version'), 1), 'actual-view-identity-or-enable')
    require(timestamp(record['finished_at']) >= timestamp(record['started_at'])
            and timestamp(record['finished_at']) - timestamp(record['started_at']) <= record['budget_seconds'],
            'actual-request-completed-outside-original-window')
    return view


def validate_browser_case(evidence):
    """Validate actual response/DOM evidence, never a caller supplied pass flag."""
    exact_keys(evidence, ('schema', 'operation_id', 'outcome', 'unknown_write', 'active',
        'active_admissions', 'dom', 'draft', 'denials', 'mailboxes', 'ingress',
        'terminal_history', 'back_navigation', 'failure_stage'), 'browser-evidence-keys')
    operation = evidence['operation_id']
    require(operation is None or isinstance(operation, str)
            and re.fullmatch(r'verify-[a-f0-9]{32}', operation), 'actual-page-operation-shape')
    require(evidence['schema'] == 'anas.mail-T122-actual-browser-evidence/v1'
            and evidence['unknown_write'] is False,
            'browser-original-write-outcome-unknown')
    draft = evidence['draft']
    exact_keys(draft, ('state', 'writes_dispatched', 'original', 'saved', 'save_request', 'save_reply',
        'restore_request', 'restore_reply', 'final'), 'draft-restoration-proof-keys')
    require(draft['state'] in ('unchanged', 'restored'), 'draft-outcome-unknown')
    if draft['state'] == 'unchanged':
        require(draft['writes_dispatched'] == 0 and all(draft[k] is None
                for k in ('saved', 'save_request', 'save_reply', 'restore_request', 'restore_reply')),
                'unconfirmed-draft-write-is-not-unchanged')
    else:
        require(draft['writes_dispatched'] == 2 and all(isinstance(draft[k], dict)
                for k in ('original', 'saved', 'save_request', 'save_reply', 'restore_request',
                          'restore_reply', 'final')), 'draft-proof-not-objects')
        require(draft['saved'] == draft['save_reply']
                and draft['saved']['draft'] == draft['save_request']['draft']
                and draft['saved']['revision'] == draft['save_request']['revision'] + 1
                and draft['original']['revision'] == draft['save_request']['revision'], 'draft-save-not-confirmed')
        require(draft['restore_request']['revision'] == draft['saved']['revision']
                and draft['restore_request']['draft'] == draft['original']['draft']
                and draft['restore_reply'] == draft['final']
                and draft['final']['revision'] == draft['saved']['revision'] + 1
                and draft['final']['draft'] == draft['original']['draft'], 'draft-restore-not-confirmed')
    require(evidence['outcome'] in ('PASS', 'FAIL'), 'browser-unknown-is-not-clean-failure')
    if evidence['outcome'] == 'FAIL':
        require(evidence['failure_stage'] in ('role-denial', 'draft', 'start', 'checks-one',
            'import', 'confirm-original', 'recheck', 'stale-checks', 'checks-two', 'cancel',
            'history', 'back-navigation', 'input', 'pages', 'browser-cleanup'), 'browser-known-failure-stage')
        # Known assertion failure remains FAIL. This branch gives no success,
        # only permits restoration after confirmed draft CAS and clean jobs.
        return {'passed': False, 'last_view': None, 'operation_id': operation}
    require(evidence['failure_stage'] is None and operation is not None
            and draft['state'] == 'restored', 'successful-browser-has-failure')
    require(evidence['ingress'].get('sources') == [], 'minimal-case-has-cloud-source')
    boxes = evidence['mailboxes']
    require(boxes['administrator']['can_configure'] is True
            and boxes['ordinary']['can_configure'] is False
            and boxes['administrator']['username'] != boxes['ordinary']['username'], 'actual-role-separation')
    denials = evidence['denials']
    require(isinstance(denials, list) and len(denials) == 4
            and {(x['role'], x['surface']) for x in denials}
                == {('ordinary', 'page'), ('ordinary', 'history'), ('anonymous', 'page'), ('anonymous', 'history')}
            and all(x['status'] == (403 if x['role'] == 'ordinary' else 401) for x in denials), 'actual-role-denial-missing')
    rows = evidence['active']
    require(isinstance(rows, list) and len(rows) == 11, 'five-POST-six-GET-count')
    expected = [('start', 'POST', '/api/setup/verification', 40),
        ('checks-one-pre', 'GET', '/api/setup/verification', 30),
        ('checks-one', 'POST', '/api/setup/verification/checks', 145),
        ('import', 'GET', '/api/setup/verification', 30),
        ('recheck-pre', 'GET', '/api/setup/verification', 30),
        ('recheck', 'POST', '/api/setup/verification/recheck', 40),
        ('stale-checks', 'GET', '/api/setup/verification', 30),
        ('checks-two-pre', 'GET', '/api/setup/verification', 30),
        ('checks-two', 'POST', '/api/setup/verification/checks', 145),
        ('cancel-pre', 'GET', '/api/setup/verification', 30),
        ('cancel', 'POST', '/api/setup/verification/cancel', 30)]
    views = {}
    for row, wanted in zip(rows, expected):
        require((row['step'], row['method'], row['path'], row['budget_seconds']) == wanted,
                'active-exact-action-order')
        views[row['step']] = view_from_response(row, operation)
    start = views['start']
    require(start['state'] == start['persisted_state'] == 'waiting-producers'
            and isinstance(start.get('observed_binding'), dict)
            and start.get('binding_observed_at') is not None, 'actual-A-binding-not-recorded')
    created, expires = timestamp(start['created_at']), timestamp(start['expires_at'])
    require(0 < expires - created <= 900, 'original-run-not900')
    request = rows[0]['request']
    exact_keys(request, ('operation_id', 'revision', 'source_id', 'mailbox_id', 'address'), 'exact-Start-body')
    require(request['operation_id'] == operation and request['source_id'] == ''
            and request['revision'] == draft['saved']['revision']
            and start['revision'] == request['revision'] and request['mailbox_id'] and request['address'],
            'actual-Start-target-changed')
    for row in rows:
        view = views[row['step']]
        require(view['created_at'] == start['created_at'] and view['expires_at'] == start['expires_at']
                and view['revision'] == start['revision'], 'original-run-time-or-target-revision-changed')
        if row['method'] == 'GET':
            require(row['request'] is None, 'history-GET-has-body')
    for label in ('checks-one', 'recheck', 'checks-two', 'cancel'):
        row = next(x for x in rows if x['step'] == label)
        before, after = views[label + '-pre'], views[label]
        require(row['request'] == {'operation_id': operation, 'version': before['version']},
                'POST-not-the-confirmed-latest-version')
        require(after['version'] == before['version'] + (1 if label == 'cancel' else 2),
                'actual-POST-version-transition')
    first, second = views['checks-one']['observed_checks'], views['checks-two']['observed_checks']
    for index, label, observed in ((1, 'checks-one', first), (2, 'checks-two', second)):
        row = next(x for x in rows if x['step'] == label)
        require(observed['attempt'] == index and observed['version'] + 1 == views[label]['version']
                and observed['state'] == 'recorded' and observed['historical'] is True
                and observed['checks'] == row['response']['checks'], 'actual-C-committed-attempt')
        require(len(observed['checks']) == 10 and {x['name']: x['layer'] for x in observed['checks']} == CHECK_LAYERS,
                'complete-ten-C-layers')
    require(views['import']['observed_checks'] == first
            and views['recheck']['observed_checks'] == first
            and views['stale-checks']['version'] == views['recheck']['version'], 'history-or-stale-response-changed')
    final = views['cancel']
    require(final['state'] == final['persisted_state'] == 'cancelled'
            and final['requires_revalidation'] is False and final['observed_checks'] == second,
            'actual-cancel-did-not-preserve-latest-history')
    require(evidence['terminal_history'].get('schema') == 'anas.mail-verification-run/v1',
            'terminal-history-schema')
    history = evidence['terminal_history']['verification']
    require(history['operation_id'] == operation and history['version'] == final['version']
            and history['state'] == history['persisted_state'] == 'cancelled'
            and history['observed_checks'] == second and history['enabled'] is False
            and history['can_enable'] is False and history['requires_revalidation'] is False,
            'actual-reload-history-mismatch')
    admissions = evidence['active_admissions']
    require(isinstance(admissions, list) and len(admissions) == 8, 'complete-active-admission-ledger')
    for index, (record, step) in enumerate(zip(admissions, ACTIVE_STEPS)):
        exact_keys(record, ('step', 'checked_at', 'original_expires_at', 'full_suffix_seconds',
            'unused_bookkeeping_seconds', 'case_window_remaining_seconds',
            'known_before_dispatch'), 'active-admission-keys')
        suffix = sum(x[4] for x in ACTIVE_STEPS[index:])
        require(record['step'] == step[0] and record['full_suffix_seconds'] == suffix
                and 0 <= record['unused_bookkeeping_seconds'] <= 35
                and record['known_before_dispatch'] is True, 'active-suffix-record-shape')
        if index == 0:
            # The page alone generates the operation. Before the first POST only
            # the complete case window is known, never the future DB expiry.
            require(record['original_expires_at'] is None
                    and record['case_window_remaining_seconds'] >= 900
                    and record['unused_bookkeeping_seconds'] == 35
                    and timestamp(record['checked_at']) <= timestamp(rows[0]['started_at']),
                    'Start-preflight-must-not-invent-server-expiry')
        else:
            require(record['original_expires_at'] == start['expires_at']
                    and expires - timestamp(record['checked_at']) >= suffix + record['unused_bookkeeping_seconds'],
                    'active-suffix-not-admitted')
    require(timestamp(rows[-1]['finished_at']) <= expires, 'Cancel-completed-after-original-expiry')
    dom = evidence['dom']
    require(isinstance(dom, dict) and set(dom) == {'checks-one', 'import', 'recheck', 'stale-checks', 'checks-two', 'cancel', 'reload'},
            'actual-DOM-surfaces-missing')
    for name, item in dom.items():
        view = history if name == 'reload' else views[name]
        require(item['operation_id'] == operation and item['version'] == view['version']
                and item['observed_checks'] == view['observed_checks']
                and item['row_count'] == 10 and item['enabled'] is False, 'DOM-API-history-diverged')
    require(dom['import']['confirmation_checked'] is False
            and dom['stale-checks']['confirmation_checked'] is False
            and dom['reload']['confirmation_checked'] is False
            and dom['reload']['enabled_actions'] == [], 'old-confirmation-restored')
    require(evidence['back_navigation'] == {'path': '/setup', 'language': 'en',
            'fragment': '#step-verify', 'visible_step': 'verify'}, 'actual-Back-did-not-select-verify')
    return {'passed': True, 'last_view': final, 'request': request, 'operation_id': operation,
            'attempts': [first, second]}


def compare_sql(before, after, browser, operation):
    require(before['run'] == before['checks'] == before['steps'] == before['effects'] == before['target'] == [],
            'operation-preexisted')
    require(after['pg_started'] == before['pg_started'] and after['epoch'] == before['epoch']
            and after['migrations'] == before['migrations'], 'PG-or-schema-changed')
    require(after['operations'] == sorted(before['operations'] + [operation]), 'unexpected-run-created')
    require(len(after['run']) == len(after['target']) == 1 and len(after['checks']) == 2
            and after['effects'] == [], 'PG-run-attempt-or-effect-count')
    run, target, view = after['run'][0], after['target'][0], browser['last_view']
    request = browser['request']
    require(run['operation_id'] == operation and run['version'] == view['version']
            and run['state'] == view['persisted_state'] == 'cancelled'
            and run['reason'] == view['reason'] and run['draft_revision'] == request['revision']
            and run['receipt_present'] is False and run['lease_present'] is False,
            'PG-run-not-the-confirmed-terminal')
    require({k: run['request'][k] for k in request} == request
            and run['request'].get('effects') in (None, [])
            and run['target']['source_id'] == ''
            and run['target']['mailbox_id'] == request['mailbox_id']
            and run['target']['address'] == request['address'], 'PG-original-target-mismatch')
    require(target['run_id'] == run['id'] and target['mailbox_id'] == request['mailbox_id']
            and target['owner_anchor'] == target['session_owner'] == run['owner_anchor']
            and target['authorization_epoch'] == target['projection_epoch'] == run['target']['authorization_epoch']
            and target['projection_revision'] == run['target']['projection_revision']
            and target['session_revoked'] is None, 'PG-live-target-session-binding')
    for recorded, observed in zip(after['checks'], browser['attempts']):
        require(recorded['attempt'] == observed['attempt'] and recorded['version'] == observed['version']
                and recorded['state'] == observed['state'] == 'recorded'
                and recorded['reason'] == observed['reason'] and recorded['results'] == observed['checks']
                and timestamp(recorded['started_at'].replace('+00:00', 'Z')) == timestamp(observed['started_at'])
                and timestamp(recorded['finished_at'].replace('+00:00', 'Z')) == timestamp(observed['finished_at']),
                'PG-C-attempt-API-content-mismatch')
        require(recorded['host_before_at'] is not None and recorded['host_after_at'] is not None,
                'PG-C-host-observations-missing')
    latest = {}
    for step in after['steps']:
        if step['name'] not in latest or step['version'] > latest[step['name']]['version']:
            latest[step['name']] = step
    require(len(latest) == len(view['steps']), 'PG-B-step-count')
    for item in view['steps']:
        actual = latest[item['name']]
        require(all(item[k] == actual[k] for k in ('name', 'layer', 'state', 'reason', 'version'))
                and timestamp(actual['checked_at'].replace('+00:00', 'Z')) == timestamp(item['checked_at']),
                'PG-B-step-API-content-mismatch')


class Case:
    def __init__(self, value, fixture_config, input_path):
        self.value, self.fixture_config = value, fixture_config
        self.scope = a.canonical(value['scope'])
        self.output = self.scope / 'cui' / 'r1'
        require(not self.output.exists(), 'one-original-case-output-only')
        self.output.parent.mkdir(mode=0o700, exist_ok=True)
        self.output.mkdir(mode=0o700)
        self.private = self.output / 'private'
        self.private.mkdir(mode=0o700)
        self.journal = a.Journal(self.private / 'journal')
        self.budget = a.Budget(value['hard_deadline_unix'], self.journal)
        self.input_sha = a.sha(input_path)
        self.operation = None  # First fixed only from the real page's Start response.
        self.nonce = os.urandom(32).hex()
        self.f = self.adapter = None
        self.browser_started = self.browser_clean = False
        self.before = self.after = self.browser = None
        self.summary = {'schema': 'anas.mail-T122-case-result/v1', 'case_id': CASE_ID,
            'input_sha256': self.input_sha, 'case_passed': False, 'case_status': 'NOT_STARTED',
            'normal_configuration_restored': False, 'Full_daemon_stopped': False,
            'inspection_required': False, 'browser_known_clean_terminal': False,
            'scope_closed': False, 'failure_type': None}
        a.durable(self.private / 'case-identity.json', {'vm_id': value['vm_id'], 'scope': str(self.scope),
            'input_sha256': self.input_sha, 'operation_id': self.operation, 'nonce': self.nonce})
        require(time.time() - value['stage_started_unix'] <= STAGE_SECONDS + BOOKKEEPING_SECONDS['stage'],
                'private-case-setup-exceeded-original-stage')

    def phase(self, name):
        index = next(i for i, row in enumerate(PHASES) if row[0] == name)
        seconds = PHASES[index][1] + BOOKKEEPING_SECONDS[name]
        following = sum(s + BOOKKEEPING_SECONDS[n] for n, s in PHASES[index + 1:]) + TAIL_SECONDS
        return self.budget.phase(name, seconds, following)

    def pg(self, label):
        self.budget.admit(60)
        row = self.f.inspect('postgres')
        require(row['State']['Running'] and row['Image'] == self.f.config['images']['postgres'],
                'actual-PG-container-changed')
        query = snapshot_query(self.operation)
        a.durable_bytes(self.private / (label + '.sql'), query.encode())
        result = self.f.sql(self.f.config['mail_db'], query)
        check_snapshot_base(result, self.f, self.value['migration_checksums'])
        a.durable(self.private / (label + '.json'), result)
        return result

    def browser_handoff(self):
        self.budget.admit(2235)
        copied = self.private / 'browser-copy'
        copied.mkdir(mode=0o700)
        request = {'schema': 'anas.mail-T122-browser-handoff/v1', 'case_id': CASE_ID,
            'vm_id': self.value['vm_id'], 'input_sha256': self.input_sha, 'nonce': self.nonce,
            'operation_id_source': 'actual-page-Start-response', 'browser_copy': str(copied),
            'capture_source_sha256': self.value['sources']['capture']['sha256'],
            'observer_source_sha256': self.value['sources']['observer']['sha256'],
            'transport_source_sha256': self.value['sources']['browser_transport']['sha256'],
            'owner_source_sha256': self.value['sources']['browser_owner']['sha256'],
            'roles': self.value['roles'], 'fixed_capture_seconds_each': 190,
            'fixed_observer_seconds': 1775, 'observer_transport_cleanup_seconds': 30,
            'observer_handoff_seconds': 20, 'original_run_seconds': 900,
            'active_step_seconds': [x[4] for x in ACTIVE_STEPS],
            'active_bookkeeping_seconds': 35, 'hard_deadline_unix': self.value['hard_deadline_unix']}
        request_path = self.output / 'browser-request.json'
        a.durable(request_path, request)
        request_sha = a.sha(request_path)
        self.browser_started = True
        deadline = time.monotonic() + 2235
        ready = self.output / 'browser-response.json'
        while not ready.exists():
            require(time.monotonic() < deadline, 'fixed-browser-handoff-timeout')
            time.sleep(min(.2, max(0, deadline - time.monotonic())))
        result = a.read_private(ready)
        exact_keys(result, ('schema', 'case_id', 'vm_id', 'input_sha256', 'nonce',
            'request_sha256', 'jobs', 'evidence'), 'browser-handoff-result-keys')
        require(result['schema'] == 'anas.mail-T122-browser-return/v1' and result['case_id'] == CASE_ID
            and result['vm_id'] == self.value['vm_id'] and result['input_sha256'] == self.input_sha
            and result['nonce'] == self.nonce and result['request_sha256'] == request_sha,
            'original-browser-handoff-mismatch')
        require(isinstance(result['jobs'], list) and len(result['jobs']) == 3, 'exact-two-captures-one-observer')
        for index, item in enumerate(result['jobs']):
            name = 'capture' if index < 2 else 'observer'
            require(item['label'] == ('ordinary-capture', 'administrator-capture', 'actual-checks')[index]
                    and item['source_sha256'] == self.value['sources'][name]['sha256'], 'fixed-browser-source-role')
            validate_transport(copied, item, 140 if index < 2 else 1775, success=index < 2)
        raw = read_reference(result['evidence'], parent=copied, private=True)
        validated = validate_browser_case(raw)
        self.operation = validated['operation_id']
        observer_result = read_reference(result['jobs'][2]['process_result'], parent=copied, private=True)
        require((observer_result['exit_code'] == 0) == validated['passed'], 'browser-exit-evidence-disagreement')
        require(time.monotonic() <= deadline, 'browser-handoff-late-after-validation')
        self.browser_clean = True
        self.summary['browser_known_clean_terminal'] = True
        a.durable(self.private / 'browser-comparison.json', {'case_passed': validated['passed'],
            'fixed_original_request': True, 'three_actual_processes_clean': True,
            'evidence': result['evidence'], 'request_sha256': request_sha})
        return validated

    def execute(self):
        try:
            with self.phase('fixture'):
                helper = load_module('t122_actual_restore_fixture',
                    self.value['sources']['fixture_helper']['path'])
                self.f = helper.Fixture(self.fixture_config, self.private / 'fixture')
                self.f.healthy_dependencies()
                for name in ('mail', 'postgres'):
                    row = self.f.inspect(name)
                    require(row['State']['Running'] and row['State'].get('Health', {}).get('Status') == 'healthy',
                            'fixture-actual-health')
                module = load_module('t122_actual_module_primitive', self.value['sources']['module_helper']['path'])
                def module_guard():
                    return module.verified_module_root(self.fixture_config,
                        Path(self.value['inputs']), Path(self.value['workspace']))
                modules = module_guard()
                self.adapter = a.FullAdapter(fixture=self.f,
                    core=self.value['guest_binaries']['anas']['path'],
                    anasd=self.value['guest_binaries']['anasd']['path'], modules=modules,
                    module_guard=module_guard, root=self.private / 'full', journal=self.journal,
                    budget=self.budget, env=self.f.env)
            self.summary['case_status'] = 'RUNNING'
            with self.phase('initial'):
                self.adapter.healthy()
                self.adapter.queue_empty('initial-queue')
            with self.phase('full'):
                self.adapter.start_full()
            with self.phase('baseline'):
                self.adapter.capture_config()
            with self.phase('attach'):
                self.adapter.attach()
            with self.phase('apply'):
                self.adapter.apply('attach-CUI-verification-read')
            with self.phase('mounts'):
                self.adapter.verify_mounts()
            with self.phase('pg-before'):
                self.before = self.pg('before-actual-CUI')
                require(self.operation not in self.before['operations'], 'operation-preexisted')
            with self.phase('browser'):
                self.browser = self.browser_handoff()
            require(self.browser['passed'], 'actual-browser-case-failed')
            with self.phase('pg-after'):
                self.after = self.pg('after-actual-CUI')
                compare_sql(self.before, self.after, self.browser, self.operation)
            self.summary['case_passed'] = True
            self.summary['case_status'] = 'PASS'
        except BaseException as error:
            self.summary['case_passed'] = False
            self.summary['case_status'] = 'FAIL'
            self.summary['failure_type'] = type(error).__name__
            try:
                self.journal.write('case-failure', {'error_type': type(error).__name__,
                    'known_reason': str(error) if isinstance(error, a.GateError) else 'private-original-error',
                    'replay_allowed': False})
            except BaseException:
                if self.adapter is not None:
                    self.adapter.mark_unknown('case-failure-record-unknown')
                raise
            if self.browser_started and not self.browser_clean and self.adapter is not None:
                self.adapter.mark_unknown('original-browser-or-draft-outcome-unknown')
        finally:
            try:
                if self.adapter is not None:
                    if self.adapter.unknown or self.adapter.config_pending:
                        self.summary['inspection_required'] = True
                    elif self.adapter.changed:
                        with self.phase('restore'):
                            self.adapter.restore()
                            self.adapter.stop_full()
                    elif self.adapter.daemon is not None:
                        # No Config write occurred; only the original exact daemon
                        # stop is applicable. Do not manufacture a restore PUT.
                        with self.budget.phase('unused-config-daemon-stop', 15 + 10, TAIL_SECONDS):
                            self.adapter.stop_full()
                    self.summary['normal_configuration_restored'] = self.adapter.config_restored
                    self.summary['Full_daemon_stopped'] = self.adapter.daemon_stopped
                    self.summary['inspection_required'] |= self.adapter.unknown or self.adapter.config_pending
            except BaseException as error:
                self.summary['case_passed'] = False
                self.summary['case_status'] = 'FAIL'
                self.summary['inspection_required'] = True
                self.summary['restoration_failure_type'] = type(error).__name__
            if self.summary['case_passed']:
                require(self.summary['normal_configuration_restored'] and self.summary['Full_daemon_stopped']
                        and self.summary['browser_known_clean_terminal'] and not self.summary['inspection_required'],
                        'case-positive-without-complete-normal-restoration')
            self.summary['normal_export_and_scope_close_pending'] = True
            self.summary['budget_records'] = self.budget.records
            # The real owner must still export all private regular members and
            # execute the original1945 + post450. This guest does not claim close.
            a.durable(self.output / 'summary.json', self.summary)
        return 0 if self.summary['case_passed'] else 1


def main(argv=None):
    # Keep this before argument loading and all constructors. Binding is a new
    # reviewed derived copy, never an edit to this candidate or an old runtime.
    require(FINAL_INPUTS_FROZEN is True, 'T122-candidate-UNFROZEN-not-executable')
    parser = argparse.ArgumentParser()
    parser.add_argument('--input', required=True)
    args = parser.parse_args(argv)
    value, fixture = gate_final_input(args.input)
    return Case(value, fixture, args.input).execute()


if __name__ == '__main__':
    try:
        raise SystemExit(main())
    except a.GateError as error:
        print(json.dumps({'case_id': CASE_ID, 'status': 'REFUSED', 'reason': str(error)}))
        raise SystemExit(1)
    except Exception as error:
        print(json.dumps({'case_id': CASE_ID, 'status': 'UNKNOWN', 'error_type': type(error).__name__}))
        raise SystemExit(1)
