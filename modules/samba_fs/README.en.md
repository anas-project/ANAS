# Samba file server

> Current image evidence: native AMD64 KVM builds the complete current r8 Dockerfile and passes original-entrypoint AD/DNS, Winbind, native Home and ordinary/special-name SMB/Consumer checks, without user emulation or replacement product binaries. Wire DNS and pinned-descriptor execution pass; the VM shuts down normally and all ten physical-host baseline categories match. Earlier ARM64 evidence is retained separately; the user-emulation fd failure is not relabeled as supported. Complete Core/hostd, UI/OIDC, shared purposes and revocation/recovery remain outstanding. Nothing is published or deployed; shared plan section 16 records scope.

> File-access candidate: source wiring is not a deployment or full acceptance. Old Home directories without trusted ownership records fail closed; no automatic import or transparent upgrade is claimed.

SMB file server joined to Samba AD.

## Quick facts

<!-- generated:module-facts:start -->
| Item | Value |
| --- | --- |
| Module | `samba_fs` |
| Version / revision | `4.23.6-r8` |
| Status | `release` |
| Category | `storage` |
| Runtime | `compose` |
<!-- generated:module-facts:end -->

## Required modules, capabilities, and contracts

| Dependency | Type | Interface/version |
| --- | --- | --- |
| `samba_dc` | Module | — |

## Minimal configuration

```yaml
modules:
  samba_fs: {}
```

## Identity, users, and groups

SMB clients authenticate with directory identities. Groups such as `FS Share RW` and `FS Admins` control access; users and groups are managed in Samba AD/LAM rather than copied into this module.

| Capability | Current declaration |
| --- | --- |
| Directory / LDAPS | AD domain / SMB authentication (`users, groups`) |
| IAM | unsupported/not applicable |
| Group | `FS Share RW`, `FS Admins` |
| Directory password writeback | unsupported/not applicable |

There is currently no generic `anas user/group/password` command. Directory-backed modules synchronize through their own mechanisms. Manage users, groups, and directory passwords in Samba AD/LAM or an application with restricted LDAPS password writeback; neither `anas config set` nor `env.<KEY>` is a directory operation.

### Directory attribute changes

SMB identities continue to use AD object SIDs and the existing Winbind idmap. The filesystem records UID/GID, while `acl_xattr` stores NT ACLs containing SIDs. A username is a mutable path label; neither a matching name nor a coincidentally equal UID proves ownership of old data. The shared file-access candidate additionally verifies `anasIdentityAnchor` and domain/account SIDs and keeps Home ownership records that ordinary users cannot write. Consumers do not calculate their own UIDs.

The table distinguishes the current SMB source from the personal-directory candidate being connected. Source review is not acceptance of real SMB sessions, rename handling or revocation.

| Directory change | samba_fs behavior | Evidence |
| --- | --- | --- |
| `sAMAccountName` changes | The native Home session extension uses the original account name and shared preparation and blocks a name that differs from the recorded Home, retains the old directory and neither adopts another location nor migrates data | Inferred (Current template/helper: source review; real behavior after an SMB rename: inferred, no rename e2e; candidate tests and scope are recorded in the shared plan; not complete runtime acceptance) |
| `mail` changes | Not used for SMB or Home ownership binding | Inferred (Source review; no email-change e2e; not complete runtime acceptance) |
| `displayName` and other profile attributes | Not used for Home paths or file identity; no people replica is stored | Inferred (Source review; not complete runtime acceptance) |
| Direct or nested group membership changes | Current SMB uses Winbind and share/ACL rules; existing sessions and caches affect convergence. New preparation requests re-query authoritative groups; event revocation of running Consumers is not implemented | Inferred (Current configuration and resolver: source review; real session convergence: inferred; not complete runtime acceptance) |
| Account disabled | New identity resolution rejects disabled accounts. The DC decides new SMB authentication; this does not prove existing sessions have been revoked | Inferred (Resolver: source review; SMB session invalidation: unverified; not complete runtime acceptance) |
| Account deleted | New resolution rejects the missing subject and retains user files; old Home data is not transferred or removed automatically | Inferred (Resolver: source review; existing SMB session handling: inferred; not complete runtime acceptance) |
| Identifier recycled | Current shared preparation requires matching anchor, domain/account SIDs, numeric identity and directory evidence; the same name, UID or an existing directory is insufficient | Inferred (Old helper and HomeClaim: source review; real domain rebuild/restore: unverified; not complete runtime acceptance) |

After disabling or deleting an account, established SMB sessions still require the existing operator procedure, such as `smbcontrol smbd close-share <share>` on the explicitly authorized service. This is not an implemented event-revocation path in the shared file layer. Before handling historical directories, preserve their files and Samba state, stop the affected access and verify ownership through a separate migration/recovery procedure. The candidate has no automatic adoption, rename migration or recursive permission repair; copying ownership records or running bulk `chown` cannot replace trusted evidence.

## Administrator login and IAM-outage recovery

There is no Web administrator or local recovery account. Restore Samba AD/domain-join connectivity after an outage.

This module declares no account managed by `anas admin local`; `credential` and `rotate` are unavailable for it.

## Database support

This module neither consumes nor provides a relational-database contract.

## All configuration parameters

This inventory comes from the current `module.yml` and `anas config list`. The environment key is the rendered module-private key, not the preferred configuration interface.

| Path | Type | Constraints | Default | Default source | Environment | Input required | Must resolve | Sensitive | Editability | Effect | Purpose |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `env.SHARE_ACCESS_MODE` | enum (`all_rw`, `all_read_group_write`) | — | `all_read_group_write` | `static` | `SHARE_ACCESS_MODE` | no | no | no | yes | `reconcile` | Samba configuration and root/default ACLs must be reconciled. |
| `env.SHARE_DIR_NAME` | string | — | `Share` | `static` | `SHARE_DIR_NAME` | no | no | no | no: `migrate-share-directory` | `data_migrate` | The share directory holds the files; a new name is a new empty directory unless the contents are moved with it. |
| `env.SHARE_GUEST_READ_ONLY` | enum (`Yes`, `No`) | — | `No` | `static` | `SHARE_GUEST_READ_ONLY` | no | no | no | yes | `reconcile` | A state marker prevents recursive ACL work when the value is unchanged. |
| `env.USE_DEFAULT_DOMAIN` | enum (`yes`, `no`, `true`, `false`) | — | `yes` | `static` | `USE_DEFAULT_DOMAIN` | no | no | no | yes | `container_recreate` | No specialized reconciler is declared; recreate the affected container to apply rendered configuration. |
| `samba_fs.hostname` | string | — | `SambaFS` | `static` | `SAMBA_FS_HOSTNAME` | no | no | no | no: `rejoin-samba-member` | `data_migrate` | The AD machine account and member join must be changed together. |
| `samba_fs.log_level` | int | — | `1` | `static` | `SAMBA_FS_LOG_LEVEL` | no | no | no | yes | `container_recreate` | The generated smb.conf is installed during container initialization. |
| `samba_fs.wsdd_log_level` | int | — | `0` | `static` | `SAMBA_FS_WSDD_LOG_LEVEL` | no | no | no | yes | `container_recreate` | No specialized reconciler is declared; recreate the affected container to apply rendered configuration. |

### Query and modify

```bash
anas config list samba_fs -w /srv/anas
anas config explain samba_fs.share_access_mode
anas config set samba_fs.share_access_mode all_rw -w /srv/anas
anas config plan -w /srv/anas
```

Parameters with `editable=false` cannot be completed by ordinary `config set`. A named workflow is a lifecycle declaration, not a guarantee that a generic command of that name exists. Raw `env.<KEY>` is only a compatibility escape hatch and cannot rotate an application-internal password.

## Timezone and language

- Timezone status: `container`
- Timezone mechanism: The file server receives TZ and includes tzdata; client-visible timestamps are also affected by SMB client behavior.
- Language status: `not_applicable`
- Fallback: File-manager language belongs to each SMB client, not the server Module.

## Storage, backup, and verification

Protect persistent state with the workspace snapshot/backup. Database consumers must also back up their bound database resource; generated secrets and local-administrator state must share the same recovery point.

```bash
anas plan -c /srv/anas/config.yml
anas config list samba_fs -w /srv/anas
anas status -w /srv/anas
```

## Current limitations

Changing the hostname requires a domain rejoin; changing the share directory requires file migration and ordinary apply does not move data.

The personal file_access/local_posix Provider is now registered. SMB and Consumers call the same stable-ownership, actual-path and basic-ACL preparation core. The SMB template supplies path label, authenticated Unix user and domain and closes failed connections; there is no separate mkdir/chown implementation. Unclaimed old Homes still fail without automatic adoption. Shared scope, real AD/SMB/Compose, complete event revocation and recovery remain unaccepted. Core runtime identity/mount and narrow application preparation have candidate wiring; prepared alone grants no application access. See the [shared plan](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/userdata-file-access.md).

## Technical documentation

See [technical documentation](docs/technical.en.md) for password storage, environment scope, hooks, networks, resources, and tests.
