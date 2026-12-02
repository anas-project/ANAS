# Samba FS user-file directories and Module integration standard

> Status: integration rules were confirmed on 2026-11-06, and the reusable userdata access direction was confirmed on 2026-11-07. Unified Module wiring and runtime acceptance remain incomplete. Sections 2–4 describe reviewed repository directories and permissions; other sections specify consumer requirements. Eligible Modules prefer Home/Share, public writers collaborate on editing, overwriting and deletion, and initial support covers verified basic modes. Samba FS is the first Provider; basic permission preparation does not require hostd. This does not establish delivery of a generic mount interface or authorize file migration, existing ACL changes or container changes.

This document covers Modules accessing the **backing user-file directories** of Samba FS on the same ANAS host. SMB access remains an alternative when local access cannot preserve the required permissions; credential handling and network mounts are not specified here. Data classification follows [Module development](/en/developer/module-development#persistent-data-placement).

## 1. Principles and scope

- Personal files belong to their user; public files follow the shared policy. Directory names, application identities and Linux file identities need a trusted binding. Matching names never establish ownership.
- Only independently usable user files belong here. Application state, databases, indexes, credentials and temporary data retain their managed storage.
- Mount only the user's required purpose directory and authorized public subdirectories. Ordinary user instances must not receive the entire Home tree, Samba FS root or another user's directory.
- Samba FS owns directory permissions. A consumer must not recursively chown/chmod a tree, clear ACLs or take exclusive ownership of a shared root to make integration work.
- The kernel checks permissions during file access. Resolve identities and verify access at enrollment, start, configuration changes, recovery and real events; do not add per-second permission polling or another user/group database.
- **Confirmed D1:** eligible Modules prefer Home/Share when Samba FS is enabled, without a second personal area for the same ordinary files. Gopeed is unpublished and should target this layout directly, without migration/compatibility work for its unpublished private-area candidate. No files move automatically. Published Modules retain existing storage until an explicit change; unsuitable Modules follow managed-data rules. The [private-file design](/architecture/user-private-files) retains the historical candidate.

## 2. Existing paths and purpose conventions

The Hook derives `SAMBA_FS_USERDATA_PATH`, defaulting to `${USER_DATA_PATH}/samba_fs`, mounted as `/userdata` in Samba FS. `SHARE_DIR_NAME` defaults to `Share`; consumers must use the effective name rather than hardcode it.

| Path | Contents | Integration scope |
| --- | --- | --- |
| `${SAMBA_FS_USERDATA_PATH}/Home` | Parent of personal directories | Never mount into ordinary user instances |
| `Home/<current-account-directory>/` | Existing personal files | Verify ownership against the actual AD identity; prefer purpose subdirectories |
| `Home/<current-account-directory>/Downloads/` | Personal results and incomplete downloads | Suitable for downloaders; standard convention, created only when needed |
| `Home/<current-account-directory>/Documents/` | Independent personal documents | Authorized editors/file tools |
| `Home/<current-account-directory>/Media/` | Independent personal media | May contain Music/Pictures/Videos; players default to read-only |
| `${SHARE_DIR_NAME}/Downloads/` | Public downloads and shared results | Writable only for authorized public writers |
| `${SHARE_DIR_NAME}/Documents/` | Collaborative documents | Shared mode, group membership and finer ACLs determine access |
| `${SHARE_DIR_NAME}/Media/` | Public media | Media services normally read-only |
| `${DATA_PATH}/<module>/…` | Database, progress, bindings, indexes, configuration, credentials and private logs | Application-managed; do not move into Home/Share |
| Core-provided transient directory | Unix sockets, locks and other recreatable runtime objects | Not user content or durable identity |
| Bounded Module temporary directory | Disposable caches and extraction scratch files | Existing temporary-storage rules apply; not public storage by default |

Downloads/Documents/Media are recommended purpose names, not directories already created by initialization. Do not precreate unused folders or rename an existing equivalent without migration. Incomplete personal files may stay under personal Downloads. Visibility of incomplete public files needs an explicit policy; neither automatic publication nor duplicate background copies is implied.

Home currently uses usernames as path labels. Ownership must still be verified against the stable identity and Samba-mapped UID. Renames, recreated names, domain rebuilds and existing directories must not reassign old files by name. Existing Home renaming is not automatic.

## 3. Current filesystem permissions

### 3.1 Personal directories

The current scripts set the Home parent to `root:Domain Users`, `0711`, and each personal Home to its AD user, group `Domain Users`, `0700`. The parent allows traversal of known paths, not listing every username; a common group does not grant access inside another user's Home.

Initialization still prepares roots only. Home uses the native anas_home VFS connect extension, not %U/%u/%D, a substituted valid-users list, or a root-preexec shell. The template has only the root-controlled /userdata/Home entry. The extension takes the original account/domain/SID and Unix UID/GID directly from the authenticated session and sends a bounded binary frame to the fixed root-owned CLI operation ensure-smb-session. SID/UID/GID must match current AD/Winbind observations before and after common Home preparation. Only then is the exact personal connection path installed. Failure does not fall back to the parent, an old shell adapter or a similarly named directory. Identity preparation waits for Winbind readiness and shares the same HomeClaim/descriptor checks as Consumers.

Under this standard, private purpose directories default to `0700`, ordinary private files to `0600`, owned by the user's mapped UID. Module initialization must not reset explicit existing sharing. Privacy here governs ordinary users and application grants; an application administrator does not automatically gain other users' personal files. Host root remains a separate administrative trust boundary. A downloader still receives only Downloads; running under the user's UID is not permission to mount their entire Home.

### 3.2 Public directories

`fix_perm.sh` sets the shared root to `root:FS Share RW`, `2770`, with access and default ACLs. An ACL adds user/group-specific permissions; default ACLs initialize new objects. The leading `2` enables group inheritance for newly created objects.

| Identity | Root/directory ACL in `all_rw` | Root/directory ACL in `all_read_group_write` |
| --- | --- | --- |
| Owner root | `rwx` | `rwx` |
| `Domain Users` | `rwx` | `r-x` |
| `FS Share RW` | `rwx` | `rwx` |
| `FS Admins` | `rwx` | `rwx` |
| ACL mask | `rwx` | `rwx` |
| others | `---` | `---` |
| nobody, only when guest access is enabled | `r-x` | `r-x` |

The group names come from existing Samba DC declarations. Resolve the real numeric GIDs rather than creating similarly named groups with arbitrary IDs in each Module.

New public files should inherit authorized read/write ACLs: creator read/write, writer/admin groups as granted, ordinary domain users read or read/write according to the mode, no execute bit by default and no access for others. A single `0660` or `0644` value does not describe every identity's rights. Check named entries and the mask. Creation modes or later chmod can restrict inheritance. Renaming a file from private/scratch storage into a public directory does not re-run creation-time default ACL inheritance. Test these paths. [Linux ACL rules](https://man7.org/linux/man-pages/man5/acl.5.html).

### 3.3 Editing and deletion

The current basic policy supports collaboration: writers can generally create, overwrite, rename and delete other users' files in writable directories. Editing depends on file permissions; deletion/rename primarily depends on the parent. Ownership alone does not mean only the creator can delete a public file.

**Confirmed D2:** retain collaborative editing, overwriting and deletion. Every authorized writer may operate on other users' public files within the authorized purpose directory, without creator-only or administrator-publishing restrictions. “Everyone” means authorized public writers; Section 4's read-only and guest permissions remain unchanged, and no global sharing mode is switched automatically. New public files must retain collaborative write permissions as described in Section 3.2. Existing stricter ACLs are not relaxed automatically; identify directories that do not meet the basic collaboration policy before admission.

## 4. Mapping the four public configurations to Modules

Two `SHARE_ACCESS_MODE` values combine with Yes/No `SHARE_GUEST_READ_ONLY`, giving four combinations. The default is `all_read_group_write + No`. Despite the parameter's name, **No disables SMB guest access; it does not allow guest writes**.

| Shared mode | Guest option | Ordinary authenticated domain user | Writer/file-admin group | SMB guest |
| --- | --- | --- | --- | --- |
| `all_rw` | `No` | Read/write | Read/write | Denied |
| `all_rw` | `Yes` | Read/write | Read/write | Read-only |
| `all_read_group_write` | `No` | Read-only | Read/write | Denied |
| `all_read_group_write` | `Yes` | Read-only | Read/write | Read-only |

These are share-level ceilings. Individual subdirectories/files may have tighter ACLs, and old-file access is not guaranteed by this table. The SMB `admin users` setting must not turn ordinary Modules into root processes.

Effective direct-mount access is the intersection of:

`authorized Module purpose ∩ share-level access ceiling ∩ actual UID/groups/ACL ∩ read-only mount restriction`

| Consumer | Identity/mount requirement |
| --- | --- |
| Personal files | User's host-side UID/GID and required supplementary groups; only their purpose directory; RW for authorized writers, RO for readers |
| Ordinary domain user under `all_read_group_write` | Public purpose directory must be RO even if old ACLs or file ownership permit local writes |
| Ordinary domain user under `all_rw` | RW only when needed and authorized; otherwise RO |
| Writer/file-admin group member | RW only when needed and authorized; tighter filesystem ACLs still apply; no extra personal directories |
| Shared multi-user reader | Default to designated public RO directories; personal directories require explicit authorization and application-level user isolation |
| SMB guest | Yes applies only to SMB; it does not enable anonymous Web access or make nobody the identity of authenticated users |

An RW mount does not grant filesystem rights. An RO mount further refuses writes through that mount. A read-only application must not gain write authority merely by receiving a writer group.

**Current boundary:** mode changes mainly update root access/default ACLs, without a general recursive rewrite of existing files and subdirectories. Guest state changes have separate one-time recursive handling. Therefore `group_add` or root ACLs alone do not prove Samba equivalence; enforce the share ceiling through mount scope as above. Do not add periodic whole-tree scans. Any necessary existing-ACL changes need an administrator-reviewable one-time scope.

## 5. Identity, path and lifecycle requirements

1. Start with the authenticated stable ANAS subject. Use trusted Samba/AD mappings for UID, primary GID, supplementary groups and the personal directory. OIDC names, browser-provided IDs and matching paths do not prove file authorization. A domain SID is AD's stable security identifier; reuse the existing RID mapping rather than assign new UIDs. [Samba idmap_rid](https://www.samba.org/samba/docs/current/man-html/idmap_rid.8.html).
2. Match the identities actually seen by the host kernel. User namespace mappings can make equal container-side numbers insufficient. Containers need not install Samba/Winbind merely to resolve names, but the platform must supply consistent trusted numeric identities.
3. Freeze the exact source subdirectory, container target, access ceiling, stable subject and managed service. Users select authorized destinations such as personal/public downloads, never arbitrary host paths. The shared layer reuses Contract/Provider/Resource; `file_access/local_posix` and ensure/inspect/revoke are planned semantics, not manifest fields already accepted by the current runtime.
4. Creation, extraction, post-processing, symlinks and encoded paths must stay within the authorized purposes. Do not change shared-root ACLs or acquire FS Admins, Domain Admins or root to resolve failures.
5. Verify identities/mounts at start and recovery. Ordinary file access uses kernel checks rather than per-request Docker/directory calls. Existing configuration/event entry points update affected instances on account/group or shared-mode changes, stopping/recreating the user's object when needed while preserving files. No new perpetual polling.
6. Existing process supplementary groups do not automatically refresh after an AD membership change. A bind mount does not follow a source-path rename. Revocation/migration must handle actual processes/mounts, not just records. This document does not claim generic event wiring is implemented.
7. Per-user UIDs require coordinated state/configuration, controller and socket access. Never place tokens/passwords/sockets in public storage or loosen Home permissions to make the controller connect.
8. No second synchronized user database, copied file area, periodic recursive permission repair or shared root access to all personal directories by default. The confirmed design gives Samba FS responsibility for trusted file identities and user directories, ANAS responsibility for actual execution identities/mounts, and a narrowly scoped one-shot root task responsibility for state/configuration/IPC preparation. Basic directory operations can run in verified restricted rootful containers; hostd serves separately declared host capabilities. This grants no arbitrary impersonation, arbitrary-path ownership changes or recursive repair. Implementation and cross-UID IPC still require validation.

The recommended default is on-demand Home preparation. Initialization creates only the Home/Share roots. When SMB needs a user's Home or a Consumer requests a purpose, both call the same Provider `ensure` preparation entry point after AD, a unique anchor and actual Winbind identities are verifiable. Individual Modules must not implement separate Home-creation scripts, and Consumers must not require a prior SMB login. An existing Home grants no application file access, Module admission or public write permission; purpose authorization remains separate. Preparing every eligible person's Home is an optional strategy requiring explicit administrator selection and the same entry point, without pre-creating unused purpose directories.

The [shared design](/architecture/userdata-file-access) defines the interface, on-demand triggers and basic preparation permissions. Acceptance and execution are tracked in the [requirements](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/userdata-file-access.md) and [plan](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/userdata-file-access.md). These are implementation targets, not a claim that unified SMB/Consumer wiring is complete.

## 6. Eligible Modules

Direct access is suitable only when files remain independently usable, the application supports explicit local destinations, mount scope is minimal, execution identities or a verified trusted service enforce access, inheritance is preserved, and external edits/backup semantics are understood. Multi-user support or OIDC alone is insufficient.

| Category/example | Suitability and scope |
| --- | --- |
| Downloaders such as Gopeed/aria2 | Suitable for ordinary results with proper per-user identity and fixed destinations; task store/progress/secrets remain in DATA_PATH |
| Media players such as Jellyfin external libraries | Public Media RO is suitable; personal libraries also need filesystem grants and application library isolation; database/history/cache stay in DATA_PATH |
| Ordinary file editors, extraction and conversion tools | Suitable inside the user's purpose directory; no shared root process writing for everyone |
| Web file managers and multi-user Web IDEs | Conditional: prove per-user roots and execution/authorization; one UID reading all personal files with UI-only hiding is insufficient |
| Shared indexers/scanners | Minimal RO access to explicitly authorized directories, never automatic whole-Home scanning |
| Immich managed library | Not arbitrary writable shared storage; assets/albums depend on the database and matching recovery. Evaluate RO external libraries separately |
| Nextcloud internal data | Not ordinary shared files under this standard; external storage must use native integration with validated locking/index/external-change behavior |
| Databases, Maildir, managed Git repositories and S3 backends | Do not move them into Home/Share merely because they are files; their formats, permissions, contracts and recovery apply |
| Editors such as Collabora using WOPI | Prefer existing per-file authorization instead of mounting all Home/Share |

These examples are eligibility assessments, not completed integrations. Modules unable to use Samba identities retain existing managed storage. That is not a reason for eligible consumers to create duplicate ordinary user-file areas.

## 7. Ownership, quotas, backup and removal

- User results go to Home/Share; application state/secrets remain in DATA_PATH. A rebuildable index does not imply all asset and authorization relationships are rebuildable.
- Personal download quotas cover only the registered personal scope. Public writes need their own accounting/capacity definition. Personal quotas do not cap public paths, and declared task size is not a hard quota.
- Verify real backup coverage for subvolumes, external mounts, symlinks and shared paths. Restore ownership, ACLs, domain identity mappings and necessary application state together, not only bytes. Being under userdata is not proof of coverage.
- Disabling/removing an account or Module stops access and retains user files. Do not delete public results or recursively reassign historical ownership. Re-enrollment must not claim assets through a reused username.
- This standard does not automatically convert Home/Downloads to subvolumes, enable quotas or change mounts. Those changes require explicit design, authority and separate acceptance.

## 8. Windows ACL compatibility

Current Samba FS loads `acl_xattr` without enabling `ignore system acls = yes`; Samba defaults to maintaining POSIX and Windows ACLs. Their permission languages are not fully equivalent. Local access does not execute share-level rules or every Windows deny, inheritance and administrator behavior. [Samba acl_xattr](https://www.samba.org/samba/docs/current/man-html/vfs_acl_xattr.8.html).

**Confirmed D3:** initial support covers the basic modes in Sections 3–4, admitting only verified directories. Arbitrary custom Windows ACLs are outside the initial local-mount scope. Such directories require SMB access, with consumer-specific credential, connection and permission support validated separately; there is no automatic fallback or claim that Gopeed already supports SMB. Do not claim local equivalence for arbitrary custom Windows permissions, weaken existing ACLs or enable `ignore system acls=yes` to work around container access failures.

## 9. Integration documentation and validation

Each consumer documents purpose directories, independent-file classification, identity/group sources, RO/RW scope, the four shared modes, old/default ACL behavior, state/socket permissions, external edits, quota accounting, recovery/removal and unsupported cases.

Validate with two ordinary users, a writer, file administrator and guest settings: personal access and cross-user denial; all four public combinations with creation/overwrite/rename/deletion; default ACLs and restricted masks; old ACLs during mode changes, real process/mount behavior after group revocation, rename/recreated accounts, recovery and background work. Use fresh isolated directories, never chmod/chown existing ln business data for destructive tests.

## 10. Confirmed decisions

| Decision | Confirmed rule | Status |
| --- | --- | --- |
| D1: storage priority | Eligible Modules prefer Home/Share; unpublished Gopeed needs no migration from the old candidate | Confirmed; no files moved or published Modules changed |
| D2: public writers | All authorized writers collaborate on editing, overwriting and deletion; readers/guests unchanged | Confirmed on 2026-11-06; existing sharing configuration unchanged |
| D3: fine-grained scope | Basic modes initially; complex Windows ACLs excluded from local-mount scope | Confirmed on 2026-11-06; existing ACL requirements remain |
| D4: reusable file access | Reuse Contract/Provider/Resource with Samba FS as the first Provider; restricted rootful permission preparation does not require hostd for basic access | Confirmed; personal ensure, SMB adaptation, runtime projection and cross-UID IPC have candidates and isolated Linux subset evidence; sharing, the real combination and full revocation/recovery remain unaccepted |

## Sources

- [Samba FS parameters/defaults](https://github.com/anas-project/ANAS/blob/master/modules/samba_fs/module.yml), [shared-mode calculation](https://github.com/anas-project/ANAS/blob/master/modules/samba_fs/hook/main.go).
- [SMB configuration](https://github.com/anas-project/ANAS/blob/master/modules/samba_fs/samba_fs/root/etc/samba/smb.conf.envsubst), [public directory permissions](https://github.com/anas-project/ANAS/blob/master/modules/samba_fs/samba_fs/root/usr/local/bin/fix_perm.sh), [personal directory creation](https://github.com/anas-project/ANAS/blob/master/modules/samba_fs/samba_fs/native/vfs_anas_home.c).

This review covers working-tree code and basic permission semantics, not the deployed ln state or new Module host acceptance.
