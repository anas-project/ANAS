#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-108
"""Isolated T108 normal Core cold controller. Original Core/compare timeouts remain unchanged; history is additionally checked after normal startup and before any administrator source-status page. Not an execution approval or a T100 result."""
import argparse
import copy
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import stat
import time

SOURCE_RUNNER = '7039d832c8a45d66cefc01ec9f324f483f64e57bbc81278f1020118ab9901757'  # Set only at final reviewed T108 source freeze.


def require(value, message):
    if not value:
        raise RuntimeError(message)


def digest(path):
    value = hashlib.sha256()
    with Path(path).open('rb') as stream:
        for chunk in iter(lambda: stream.read(1024*1024), b''):
            value.update(chunk)
    return value.hexdigest()


def nested(value, key):
    if isinstance(value, dict):
        if key in value:
            return value[key]
        for child in value.values():
            found = nested(child, key)
            if found is not None:
                return found
    elif isinstance(value, list):
        for child in value:
            found = nested(child, key)
            if found is not None:
                return found
    return None


def same_file(a, b):
    require(a.is_file() and b.is_file() and not a.is_symlink() and not b.is_symlink(),
            'saved metadata file missing or indirect')
    require(digest(a) == digest(b), 'saved metadata bytes differ')
    x, y = a.stat(), b.stat()
    require((stat.S_IMODE(x.st_mode), x.st_uid, x.st_gid) ==
            (stat.S_IMODE(y.st_mode), y.st_uid, y.st_gid), 'saved metadata mode or owner differs')


def tree_signature(root, deadline):
    # Same saved-set comparison used in the real R037 cold restore. Digests stay
    # in memory only; inert Btrfs-preserved sockets/FIFOs are never opened.
    require(root.is_dir() and not root.is_symlink(), 'saved tree absent')
    root_stat = root.lstat()
    records, total = {'': ('dir', stat.S_IMODE(root_stat.st_mode), root_stat.st_uid, root_stat.st_gid)}, 0
    for base, dirs, files in os.walk(root, followlinks=False):
        for name in sorted(dirs+files):
            require(time.monotonic() < deadline, 'saved-set comparison deadline')
            path = Path(base)/name; info = path.lstat()
            mode, rel = stat.S_IMODE(info.st_mode), str(path.relative_to(root))
            if stat.S_ISREG(info.st_mode):
                records[rel] = ('file', mode, info.st_uid, info.st_gid, info.st_size, digest(path))
                total += info.st_size
            elif stat.S_ISDIR(info.st_mode):
                records[rel] = ('dir', mode, info.st_uid, info.st_gid)
            elif stat.S_ISLNK(info.st_mode):
                link = os.readlink(path)
                require(Path(os.path.normpath(path.parent/link)).is_relative_to(root),
                        'saved symlink escapes recovery tree')
                records[rel] = ('symlink', mode, info.st_uid, info.st_gid, link)
            elif stat.S_ISSOCK(info.st_mode) or stat.S_ISFIFO(info.st_mode):
                records[rel] = ('socket' if stat.S_ISSOCK(info.st_mode) else 'fifo', mode, info.st_uid, info.st_gid)
            else:
                raise RuntimeError('unsupported saved special file')
    return records, total


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--phase', required=True, choices=['capture-restore', 'activate'])
    for name in ['fixture', 'state', 'output', 'helper', 'config-helper', 'anasd', 'relay', 'source-runner']:
        parser.add_argument('--'+name, required=True, type=Path)
    parser.add_argument('--fixture-sha256', required=True)
    parser.add_argument('--expected-vm-id', required=True)
    parser.add_argument('--hard-deadline-utc', required=True)
    parser.add_argument('--cold-state', type=Path)
    args = parser.parse_args(); phase = args.phase; began = time.monotonic()
    path = args.source_runner
    require(re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}', args.expected_vm_id), 'explicit isolated guest required')
    inputs = Path('/opt/anas-mail-formal-'+args.expected_vm_id.removeprefix('anas-mail-lab-'))
    require(path.is_absolute() and path.resolve() == path and path.is_relative_to(inputs)
            and not any(p.is_symlink() for p in [path, *path.parents]) and digest(path) == SOURCE_RUNNER,
            'frozen source acceptance primitives differ')
    spec = importlib.util.spec_from_file_location('t108_production_history_primitives', path)
    module = importlib.util.module_from_spec(spec); spec.loader.exec_module(module)
    # Reuse the exact running-source guard for capture and the exact zero-running
    # source guard for activation. Neither invokes the similarly named phase.
    args.phase = 'cold-restore' if phase == 'capture-restore' else 'cold-activate'
    args.admin_browser = args.ui_result = None
    run = None
    try:
        run = module.Run(args)
        run.summary.update(schema='anas.mail-source-history-cold/v1', phase=phase,
                           script_sha256=digest(__file__), source_runner_sha256=SOURCE_RUNNER)
        run.admit(2400 if phase == 'capture-restore' else 900)
        base = run.scope/'formal-r1'
        target = module.canonical(base/'restore-r108'/'workspace')
        backups = module.canonical(base/'r108-cold-backups')
        target_prefix = ('mh8c' if run.cfg['provider'] == 'casdoor' else 'mh8l')+args.expected_vm_id[-12:-6]+'_'
        require(target != run.workspace and not target.is_relative_to(run.workspace)
                and not run.workspace.is_relative_to(target), 'source and target workspaces overlap')

        def core(label, *values, timeout=180):
            if label.startswith('normal-target-'):
                require(run.ch.module_root_binding(run.cfg, run.inputs, target) == run.module_binding,
                        'restored local bundle fixture view changed before Core activation')
            _, raw = run.command(label, [run.cfg['core'], *values, '--json'], timeout=timeout, lifecycle=True)
            document = json.loads(raw)
            require(document.get('ok') is True, 'real Core operation failed: '+label)
            return document

        def stopped():
            run.offline_guard(); run.relay_guard()

        def readback_saved(root):
            for saved, dest in [('config.yml', target/'config.yml'), ('config.lock.yml', target/'config.lock.yml'),
                                ('secrets.yml', target/'.anas/secrets.yml'), ('local-admins.yml', target/'.anas/local-admins.yml')]:
                same_file(root/'meta'/saved, dest)
            trees = {}
            for name in ['data', 'userdata']:
                run.admit(900)
                end = time.monotonic()+900
                original, original_bytes = tree_signature(root/name, end)
                restored, restored_bytes = tree_signature(target/name, end)
                require(original == restored and original_bytes == restored_bytes,
                        'saved '+name+' bytes, owner, mode or exact native node inventory differ')
                trees[name] = {'entries': len(original), 'bytes': original_bytes, 'exact': True}
            return trees

        if phase == 'capture-restore':
            require(run.state['completed_phase'] == 'seal-history', 'actual stable closed/unresolved history must be sealed first')
            run.healthy(); run.relay_guard()
            require(not target.exists() and not backups.exists(), 'empty target and new backup destination required')
            _, raw = run.command('actual-formal-Btrfs-mount', ['findmnt', '-n', '-o', 'FSTYPE,TARGET', '-T', base])
            fields = raw.decode().strip().split()
            require(len(fields) == 2 and fields[0] == 'btrfs' and Path(fields[1]) == base,
                    'actual formal Btrfs mount boundary differs')
            before_history = run.history_snapshot('immediately-before-normal-cold-backup')
            run.assert_restored_history(before_history)
            relay_before = copy.deepcopy(run.state['relay_process'])
            routes_before = run.relay_http('/v1/routes')
            require(routes_before == run.state['cold_routes'], 'source changed before actual cold capture')
            backups.mkdir(mode=0o700)
            plan = core('actual-source-backup-plan', 'backup', 'plan', '-w', run.workspace,
                        '--to', backups, '--mode', 'snapshot')
            require(nested(plan, 'stop_containers') is True and 'userdata' not in (nested(plan, 'excludes') or []),
                    'real cold backup plan did not include all managed data')
            created = core('actual-source-backup-create', 'backup', 'create', '-w', run.workspace,
                           '--to', backups, '--mode', 'snapshot', '-y', timeout=1800)
            require(created.get('mode') == 'snapshot' and created.get('snapshot_id')
                    and re.fullmatch(r'[A-Za-z0-9._:-]{1,128}', created.get('backup_id', '')),
                    'real Core snapshot identity is missing')
            module.put(run.secret/'actual-backup-create.json', created)
            core('actual-source-stop', 'stop', '-w', run.workspace, timeout=300)
            stopped()
            require(run.state['relay_process'] == relay_before and run.relay_http('/v1/routes') == routes_before,
                    'external production relay did not survive the full Core cold lifecycle')
            verified = core('actual-backup-verify', 'backup', 'verify', '--to', backups,
                            '--backup-id', created['backup_id'], timeout=900)
            require(not verified.get('problems'), 'actual backup verify reported a problem')
            root = module.canonical(backups/created['backup_id'])
            require((root/'data').is_dir() and (root/'userdata').is_dir(), 'actual full snapshot data absent')
            initialized = core('actual-empty-target-init', 'init', target, '--module-root', run.modules, '-y')
            require(nested(initialized, 'btrfs') is True and nested(initialized, 'data_is_subvolume') is True,
                    'empty target was not normally initialized on real Btrfs')
            dry = core('actual-restore-dry-run', 'backup', 'restore', '--from', backups,
                       '--backup-id', created['backup_id'], '-w', target, '--dry-run')
            require(dry.get('dry_run') is True and dry.get('would_replace'), 'real restore preflight differs')
            restored = core('actual-empty-target-restore', 'backup', 'restore', '--from', backups,
                            '--backup-id', created['backup_id'], '-w', target, '-y', timeout=1800)
            require(restored.get('verify', {}).get('ok') is True and
                    {'data', 'userdata', 'secrets', 'active_deployment'}.issubset(set(restored.get('restored', []))),
                    'actual Core structural restore was incomplete')
            stopped(); trees = readback_saved(root)
            require(run.relay_http('/v1/routes') == routes_before, 'Core restore changed the independent external source')
            # Local CLI bundle fixtures need this explicit ConfigService view.
            # It is added only after the real saved-set comparison; it is never
            # reported as a file that Core itself restored.
            target_view = run.ch.prepare_local_fixture_view(run.cfg, run.inputs, run.workspace, target)
            cold_state = {'schema': 'anas.mail-source-history-cold-state/v1', 'vm_id': args.expected_vm_id,
                'source_workspace': str(run.workspace), 'target_workspace': str(target),
                'target_prefix': target_prefix, 'backups': str(backups), 'backup_id': created['backup_id'],
                'snapshot_id': created['snapshot_id'], 'source_state_path': str(args.state),
                'actual_backup_result_path': str(run.secret/'actual-backup-create.json'),
                'capture_result_path': str(args.output/'result.json'), 'controller_sha256': digest(__file__),
                'offline_saved_set_exact': True, 'empty_Btrfs_Core_restore': True,
                'source_stopped': True, 'relay_process': relay_before, 'trees': trees,
                'core_sha256': module.CORE, 'mail_sha256': module.MAIL,
                'module_binding': copy.deepcopy(run.module_binding), 'target_fixture_view': target_view,
                'source_runner_sha256': SOURCE_RUNNER, 'activated': False}
            module.put(run.secret/'cold-state.json', cold_state)
            run.summary['checks'].update(actual_Core_cold_snapshot_and_verify=True,
                independent_relay_live_across_Core_stop_and_restore=True,
                real_empty_Btrfs_target_restored=True, all_config_Secret_and_data_bytes_modes_owners_equal=True,
                no_service_started_before_offline_compare=True,
                local_fixture_view_prepared_only_after_full_offline_compare=True)
            run.summary['saved_trees'] = trees
        else:
            require(args.cold_state is not None and module.canonical(args.cold_state).is_relative_to(run.scope/'r108'),
                    'prior real cold comparison evidence required')
            cold_state = module.private(args.cold_state)
            require(cold_state.get('schema') == 'anas.mail-source-history-cold-state/v1'
                    and cold_state['vm_id'] == args.expected_vm_id and cold_state['source_workspace'] == str(run.workspace)
                    and cold_state['target_workspace'] == str(target) and cold_state['target_prefix'] == target_prefix
                    and cold_state['backups'] == str(backups) and cold_state['source_runner_sha256'] == SOURCE_RUNNER
                    and cold_state['controller_sha256'] == digest(__file__)
                    and cold_state['core_sha256'] == module.CORE and cold_state['mail_sha256'] == module.MAIL
                    and cold_state['module_binding'] == run.module_binding
                    and cold_state['target_fixture_view']['after_complete_offline_saved_set_comparison'] is True
                    and cold_state['target_fixture_view']['product_restore_evidence'] is False
                    and cold_state['target_fixture_view']['module_view_sha256'] == run.module_binding['module_view_sha256']
                    and cold_state['offline_saved_set_exact'] and not cold_state['activated'], 'cold restore lineage differs')
            require(run.state['completed_phase'] == 'seal-history'
                    and run.state['credentials'] == run.state['nas_credentials'],
                    'sealed original reader/history lineage differs from this snapshot')
            stopped()
            root = module.canonical(backups/cold_state['backup_id'])
            readback_saved(root)
            require(run.ch.module_root_binding(run.cfg, run.inputs, target) == run.module_binding,
                    'target local bundle view no longer matches its source fixture')
            rows = run.command('no-existing-restored-prefix', [run.cfg['docker'], 'ps', '-a', '--format', '{{.Names}}'])[1]
            require(not any(name.startswith(target_prefix) for name in rows.decode().splitlines()), 'restored prefix already exists')
            for key in ['container_prefix', 'network_prefix']:
                core('normal-target-'+key, 'config', 'set', '-w', target, '--root', run.modules,
                     '--defer', 'global.'+key, target_prefix)
            for step in ['lock', 'plan', 'render']:
                core('normal-target-'+step, step, '-w', target, '--module-root', run.modules)
            core('normal-target-apply', 'apply', '-w', target, '--module-root', run.modules,
                 '--no-snapshot', '--allow-risky', '-y', timeout=600)
            wanted = sorted(set(run.cfg['dependency_suffixes'])|{'mail', 'postgres'})
            end = time.monotonic()+180
            while True:
                healthy = True
                for suffix in wanted:
                    raw = run.command('actual-target-'+suffix, [run.cfg['docker'], 'inspect', target_prefix+suffix], timeout=15)[1]
                    values = json.loads(raw); require(len(values) == 1, 'ambiguous restored service')
                    row = values[0]
                    label = (row['Config'].get('Labels') or {}).get('com.docker.compose.project.working_dir', '')
                    require(row['Name'] == '/'+target_prefix+suffix
                            and module.canonical(label).is_relative_to(target/'.anas/deployments')
                            and (suffix not in run.cfg['images'] or row['Image'] == run.cfg['images'][suffix]),
                            'restored service ownership or immutable image differs')
                    state = row['State']
                    healthy &= state['Running'] and not state.get('Paused') and state.get('Health', {}).get('Status') == 'healthy'
                if healthy:
                    break
                require(time.monotonic() < end, 'actual restored service health did not converge')
                time.sleep(2)
            fixture = copy.deepcopy(run.cfg); fixture.update(workspace=str(target), prefix=target_prefix)
            module.put(run.secret/'target-fixture.json', fixture)
            proof = run.h.Fixture(fixture, run.secret/'actual-restored-fixture')
            proof.healthy_dependencies()
            run.f, run.cfg, run.workspace = proof, fixture, target
            actual_history = run.history_snapshot('actual-target-before-any-admin-page')
            run.assert_restored_history(actual_history)
            run.relay_guard()
            require(run.relay_http('/v1/routes') == run.state['cold_routes'], 'Core activation changed current external routes')
            cold_state.update(activated=True, target_fixture=str(run.secret/'target-fixture.json'),
                              external_state_path=str(args.state), activated_at=time.time(),
                              activation_result_path=str(args.output/'result.json'))
            module.put(run.secret/'cold-state.json', cold_state)
            run.summary['checks'].update(offline_saved_set_rechecked_before_activation=True,
                normal_Core_prefix_binding_lock_plan_render_apply=True,
                exact_restored_Mail_ELF_and_dependencies_healthy=True,
                external_current_state_unchanged_by_activation=True,
                actual_schema31_history_rows_and_sequence_before_page=True,
                real_completed_message_preserved=True)
        run.summary['passed'] = True
    except Exception as error:
        if run is None:
            print(json.dumps({'test_case': 'MAILMOD-T-108', 'phase': phase, 'passed': False,
                              'stage': 'owned fixture guard', 'type': type(error).__name__}))
            return 1
        module.put(run.secret/'cold-failure.json', {'type': type(error).__name__, 'message': str(error)})
        run.summary.update(passed=False, owner_inspection_required=True,
                           failure={'type': type(error).__name__, 'private_evidence': 'private/cold-failure.json'})
    finally:
        if run is not None:
            run.summary['elapsed_seconds'] = round(time.monotonic()-began, 3)
            module.put(args.output/'result.json', run.summary)
            print(json.dumps(run.summary))
    return 0 if run is not None and run.summary['passed'] else 1


if __name__ == '__main__':
    raise SystemExit(main())
