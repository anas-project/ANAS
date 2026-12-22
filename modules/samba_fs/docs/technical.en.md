# Samba file server technical implementation

For per-user instances, Samba can return `home_label` in an `inspect_identity` result. If the verified personal mount uses the previous login name, Core checks the permanent identity, domain and account SIDs, UID/GID, container origin and configuration. It stops the engine and rechecks access. Only `reconcile_home` moves the Home. The directory service supplies the destination. Under its lock, Samba verifies the directory object, permissions and ownership record, persists the intended name, performs a no-replace rename, syncs the parent and verifies the original object again. Interrupted moves resume only against that record. SMB login, ordinary preparation, inspection and restore cannot adopt a pending Home. An existing instance also checks for a rename after a failed mount check on visit or activity. Reading policy cannot move a directory. Core retains the instance ID and token, refreshes the mounts and verifies the replacement container.

The `anas.platform-administrator/v1` variant of `inspect_application` requires the platform administrator security group in the current domain’s Role OU. Application groups and APP_all cannot authorize it. The reply must echo the exact query and type, preventing reuse of an application access response. No file grants are issued.

The optional `inspect_application` operation resolves only the permanent account ID and checks the application group. It returns the exact query and a positive decision only after successful verification. It never prepares a directory or returns a mount. Registered restore verifies the two staging trees before publishing them. Home ownership and directory identity must match the recorded account. The catalog update preserves domain IDs and replaces device and inode numbers.

The optional `inspect_identity` operation checks identity and application access before a directory exists. A v7 per-user file template requires this operation, `ensure` and `inspect` via `compose_exec`. Only an identity result is accepted during preflight. Core checks identity again during preparation and verifies the live directory before container creation.

For per-user templates Core sets `context.require_application_group`. Samba FS verifies the account’s current `tokenGroups` against the managed application group (including nested `APP_all`) or the platform administrator group in the domain’s Role OU. File access remains bound to the same person. Failed lookups deny access. Revocation remains possible after account deletion.

This page records the current implementation, security boundaries, and verification entry points for `samba_fs`. User instructions are in the [English README](../README.en.md).

<!-- generated:module-identity:start -->
> Status: current implementation; based on `4.23.6-r8` / `anas.module/v1`.
<!-- generated:module-identity:end -->

## Required modules, capabilities, and contracts

| Dependency | Type | Interface/version |
| --- | --- | --- |
| `samba_dc` | Module | — |

## Compose topology

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_samba_fs` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-samba-fs:4.23.6-r8` | `default` | 3 |
<!-- generated:compose-topology:end -->

## Configuration contract

| Path | Type | Constraints | Default | Default source | Environment | Input required | Must resolve | Sensitive | Editability | Effect | Purpose |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `env.SHARE_ACCESS_MODE` | enum (`all_rw`, `all_read_group_write`) | — | `all_read_group_write` | `static` | `SHARE_ACCESS_MODE` | no | no | no | yes | `reconcile` | Samba configuration and root/default ACLs must be reconciled. |
| `env.SHARE_DIR_NAME` | string | — | `Share` | `static` | `SHARE_DIR_NAME` | no | no | no | no: `migrate-share-directory` | `data_migrate` | The share directory holds the files; a new name is a new empty directory unless the contents are moved with it. |
| `env.SHARE_GUEST_READ_ONLY` | enum (`Yes`, `No`) | — | `No` | `static` | `SHARE_GUEST_READ_ONLY` | no | no | no | yes | `reconcile` | A state marker prevents recursive ACL work when the value is unchanged. |
| `env.USE_DEFAULT_DOMAIN` | enum (`yes`, `no`, `true`, `false`) | — | `yes` | `static` | `USE_DEFAULT_DOMAIN` | no | no | no | yes | `container_recreate` | No specialized reconciler is declared; recreate the affected container to apply rendered configuration. |
| `samba_fs.hostname` | string | — | `SambaFS` | `static` | `SAMBA_FS_HOSTNAME` | no | no | no | no: `rejoin-samba-member` | `data_migrate` | The AD machine account and member join must be changed together. |
| `samba_fs.log_level` | int | — | `1` | `static` | `SAMBA_FS_LOG_LEVEL` | no | no | no | yes | `container_recreate` | The generated smb.conf is installed during container initialization. |
| `samba_fs.wsdd_log_level` | int | — | `0` | `static` | `SAMBA_FS_WSDD_LOG_LEVEL` | no | no | no | yes | `container_recreate` | No specialized reconciler is declared; recreate the affected container to apply rendered configuration. |

`module.yml` is authoritative for the parameter inventory. The CLI combines defaults, types, required flags, environment mapping, sensitivity, and change executors. Technical docs must not invent additional settable parameters.

## AD-domain boundary and member trust

The Samba FS member identity consumes only directory values exported by Samba
DC: `SAMBA_DC_DOMAIN`, `SAMBA_DC_REALM`, `SAMBA_DC_DNS_SEARCH`,
`SAMBA_DC_DC_DOMAIN`, the workgroup, and the DNS server. It never derives join
settings from `BASE_DOMAIN`. `global.base_domain` controls only the
application/Web namespace; `modules.samba_dc.config.domain` controls the AD
DNS domain, Kerberos realm, and machine trusts. When old configuration omits
`samba_dc.config.domain`, Samba DC falls back to `BASE_DOMAIN` for
compatibility.

Samba DC's `application_dns_mode` determines only whether complete application
FQDNs live in the AD zone (`ad_zone`) or a separate application zone
(`separate_zone`). It does not change the AD domain or canonical DC FQDN used
by Samba FS. `SAMBA_DC_HOST=BASE_DOMAIN`, used by ANAS LDAP consumers, is a
TLS service alias that points to `SAMBA_DC_HOST_IP`; Samba FS does not treat it
as the Kerberos/member canonical name.

Changing only the application domain must therefore never trigger Samba FS
leave/join or rewrite an existing machine account. The service-domain and
application-DNS-zone migrators for existing workspaces have not been
delivered; do not bypass their guards to test this path. A provisioned
`SAMBA_DC_DOMAIN` cannot be renamed in place. A new AD domain requires a new
directory and a fresh Samba FS join.

The runtime wiring preserves the same identity boundary while separating
identity from transport. A Samba FS macvlan child cannot directly reach the
host address on its parent interface, so the hook derives the private
`SAMBA_FS_DC_TRANSPORT_IP` from the host-side macvlan bridge's
`VLAN_BRIDGE_IP` (falling back to `SAMBA_DC_DNS_SERVER` when no bridge value is
available). Compose's initial resolver and the container's `/etc/resolv.conf`
continue to use the DC's original listener address, `SAMBA_DC_DNS_SERVER`,
with `SAMBA_DC_DNS_SEARCH`. Initialization installs a `/32` route to that DNS
address through the transport IP. Independently, `/etc/hosts` maps the
canonical `SAMBA_DC_DC_DOMAIN` to the transport IP. Kerberos and AD still identify the DC
only by its canonical FQDN: `krb5.conf` gets its realm, KDC FQDN, and domain
mapping from `SAMBA_DC_REALM`, `SAMBA_DC_DC_DOMAIN`, and `SAMBA_DC_DOMAIN`,
never treating the bridge IP as a Kerberos identity. `smb.conf` gets its
workgroup and realm from `SAMBA_DC_WORKGROUP` and `SAMBA_DC_REALM`.

Every start runs `net ads testjoin` first. A valid existing trust is reused
without a join, and there is no automatic leave path. Only an invalid trust
causes `net ads join` retries with Samba DC administrator credentials. A
successful join must still pass a subsequent `net ads testjoin`; otherwise the
helper retries instead of declaring an unverified machine account ready. It
then acquires a DC-administrator ticket in a short-lived Kerberos cache, uses
`samba-tool dns` to remove stale A records and install the current member
address idempotently, and verifies the result by querying
`SAMBA_DC_DNS_SERVER`; that packet crosses the macvlan boundary through the
explicit `/32` route.
The password enters `kinit` only on standard input and never appears in process
arguments or logs. Registration or verification failure blocks startup. The
`wbinfo -t` health check verifies the same generated `smb.conf` and member
trust without reading the application domain or TLS service alias. Even if an
application-domain change recreates the container, the existing AD trust is
therefore only checked and reused.

Both the DNS server and transport next hop are numeric, so Docker does not need
to resolve the DC name before installing the resolver and route. Samba DC is a one-way dependency and
does not depend on Samba FS, so there is no DNS startup cycle. If the DC is not
ready yet, the join helper waits and runs `testjoin` again. It returns as soon
as the existing trust becomes reachable and joins only when the reachable
trust is still invalid.

Concurrent creation of Home or its lock file may change the parent directory ctime. For root-owned directories with unchanged identity, ownership and mode, the Provider repeats the full ACL check once. A second change blocks provisioning.

## Private directories in Btrfs Homes

Each Home is a subvolume. A rename from the parent directory would cross the subvolume boundary. After validating the Home record, the Provider runs the existing `/bin/mkdir` in the Samba container with the verified UID and GID, no supplementary groups and an inherited Home descriptor. It creates only the approved directory with mode `0700`, then checks the object, permissions, ACL and Home ownership before returning a binding. Retries validate any existing directory. The helper never changes ownership as root through a user-controlled path.

## Server-side copies on Btrfs

At start the container checks the filesystem of `/userdata`. On Btrfs, the global and Home `vfs objects` include `btrfs` (the image pins `samba-vfs-modules` at the same version): a client's server-side copy, such as moving a file from a Home to the shared directory, which across subvolumes is a copy plus delete, then clones the data instead of rewriting it. Elsewhere the module is not loaded, copies rewrite the data, and the log says Home usage limits are unavailable.

## Identity and authorization data flow

SMB clients authenticate with directory identities. Groups such as `FS Share RW` and `FS Admins` control access; users and groups are managed in Samba AD/LAM rather than copied into this module.

| Capability | Current declaration |
| --- | --- |
| Directory / LDAPS | AD domain / SMB authentication (`users, groups`) |
| IAM | unsupported/not applicable |
| Group | `FS Share RW`, `FS Admins` |
| Directory password writeback | unsupported/not applicable |

There is currently no generic `anas user/group/password` command. Directory-backed modules synchronize through their own mechanisms. Manage users, groups, and directory passwords in Samba AD/LAM or an application with restricted LDAPS password writeback; neither `anas config set` nor `env.<KEY>` is a directory operation.

### Directory attribute changes — implementation

The README separates existing SMB behavior from the shared file-preparation candidate:

- SMB continues to use domain SIDs through `security = ADS`, Winbind and the existing idmap; the filesystem stores UID/GID and `security.NTACL`. The Provider reads actual mappings and checks SID round trips. The current `rid` configuration is not a Consumer API for deriving UIDs.
- The Provider explicitly consumes stable-anchor attributes and read-only LDAPS credentials to verify domain/account SIDs, account status, managed-person scope and groups. It does not maintain a people replica. A HomeClaim witnesses ownership of one asset; it is not an independent authority outside AD.
- Native authenticated-session handling selects the exact personal Home path without name-variable expansion. The new candidate keeps the username as a readable label but rejects old Home directories without trusted records, renamed paths, identity-map changes and replaced directory objects. It does not migrate data or repair existing permissions. Stable anchors/SIDs do not become public directory names.
- A preparation request does not refresh Winbind caches or replace established SMB sessions. File bindings still need actual revocation under the [directory-event requirements](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/directory-event-subscription.md) and [shared file-access plan](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/userdata-file-access.md). That path has not been accepted; the absence of a people replica does not make revocation inapplicable.

SMB is not an OIDC/SAML Consumer. The new file Provider still has to verify stable subjects, asset ownership and invalidated authorization. Source review or unit tests alone do not establish the runtime behavior of renames, rebuilt domains, existing sessions or recovery.

## Management surfaces and secret lifecycle

There is no Web administrator or local recovery account. Restore Samba AD/domain-join connectivity after an outage.

This module declares no account managed by `anas admin local`; `credential` and `rotate` are unavailable for it.

### Secret boundaries

- `SAMBA_DC_ADMIN_PASSWORD`
- `SAMBA_DC_LDAP_BIND_PASSWORD`: the read-only bind credential for file-identity queries; the administrator password is not a fallback.

Generated values and lifecycle-managed credentials use stable logical keys in workspace `.anas/secrets.yml` (`0600`). It is permission-protected plaintext, not an encrypted vault. Plaintext must not enter README files, locks, logs, or ordinary `config list`. Local-administrator names and secret references live in password-free `.anas/local-admins.yml`; hooks receive plaintext only for the required lifecycle phase. `bcrypt` accounts persist only a hash in runtime configuration, while `plaintext_on_bootstrap` accounts use a `0600` projection at `.anas/runtime-secrets/local-admins/<module>/<id>.password`. Snapshots/backups must keep the secret store, account inventory, and application data at one recovery point.

## Database support

This module neither consumes nor provides a relational-database contract.

## Environment ownership

### Unified file identity, SMB and Consumer preparation candidate

Samba FS now registers the `file_access/local_posix` Provider. Fixed ensure/inspect/revoke operations execute in the existing anas_samba_fs member and use its actual Winbind rather than rerunning domain initialization. The Hook exports neutral ANAS_FILE_ACCESS_LOCAL_POSIX_ROOT matching effective SAMBA_FS_USERDATA_PATH; Consumers derive neither Samba paths nor numeric IDs.

Resolution verifies unique textual/binary anchors, domain/account SIDs, People scope, disablement/expiry and actual Winbind UID/GID/group round trips. Home and personal Downloads/Documents/Media share DirectoryPreparer: descriptor-bound object checks and protected HomeClaim/pending records preserve stable ownership. A matching name, UID or existing directory cannot establish ownership alone.

Domain-root uniqueness searches use the critical LDAP domain-scope control to stay within the configured naming context. A normal AD search can return a matching person plus subordinate-context referrals. The resolver neither follows them nor narrows uniqueness to People to hide duplicates. Unsupported controls, unexpected referrals, duplicate subjects and query errors remain failures.

Actual Winbind user-groups output may include a GID mapping for the person's own SID. That numeric mapping still requires a SID/GID round trip, but the principal SID is not granted to a Consumer as a group. All other groups must be confirmed by AD tokenGroups/the primary group and actual mappings. Unconfirmed builtin aliases, stale domain groups, root/duplicate GIDs and incorrect reverse mappings still fail; the returned necessary groups are not an unfiltered NSS token.

Home uses the native anas_home VFS connect extension, not %U/%u/%D, a substituted valid-users list, or a root-preexec shell. The template has only the root-controlled /userdata/Home entry. The extension takes the original account/domain/SID and Unix UID/GID directly from the authenticated session and sends a bounded binary frame to the fixed root-owned CLI operation ensure-smb-session. SID/UID/GID must match current AD/Winbind observations before and after common Home preparation. Only then is the exact personal connection path installed. Failure does not fall back to the parent, an old shell adapter or a similarly named directory.

The adapter executes only the verified fixed executable through its file descriptor, never a shell command. Requests are bounded to 2048 bytes, replies to 1024 bytes, and the exchange has a 35-second deadline with owned-child cleanup. The helper returns the verified local Home path and object; the native side reopens with openat2, rejects links/nested mounts and checks UID/GID, 0700, device/inode. Guest, forced-user and administrative identity elevation are not permitted. Unclaimed old Homes still fail without import, recursive permission repair or migration.

The extension is compiled from digest-pinned official Samba 4.23.6 source against the fixed Ubuntu package 2:4.23.6+dfsg-1ubuntu2.2 using real headers, not copied private-structure offsets. Loading also checks the full runtime version string and VFS interface version; Samba upgrades require rebuilding and validating the extension. Compilers/development packages exist only in the Docker build stage. The final image adds a shared object, not a daemon, identity database or permission-polling service. Module revision is now 4.23.6-r8; an old image lacking the extension is not a substitute.

An independent offline VM compiles and loads the native extension and exercises real AD/LDAPS, Winbind, SMB and Consumer access for ordinary, space-containing, apostrophe, underscore and literal %U names. Concurrent o'brien and o_brien accounts keep distinct directories/content. Actual Provider bindings for ordinary and apostrophe users run fixed Gopeed API download/restart tests, and SMB reads the same downloaded files. Bad certificates, cross-user reads, disablement and same-name object replacement still fail. This is not acceptance of the complete FS release image, official UI/OIDC, hostd network/positive quotas or complete revocation/recovery; shared plan section 13 records scope and final checks.

Prepared means a directory observation; Core must still prepare application-private paths and verify actual runtime access. Revoke returns provider_revoked while retaining data; it does not claim to have stopped other processes. That historical personal subset excludes shared scope; current basic shared integration is described below. Arbitrary Windows ACLs, remapped namespaces, complete event revocation and recovery require separate verification.

Go session/preparation sources are in modules/samba_fs/fileaccess, the native VFS/build scripts in samba_fs/native, and the Provider declaration in providers/file_access/provider.yml. SMB and Consumers still share one Home core. Initialization creates roots only and purpose directories remain demand-created. See the [shared plan](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/userdata-file-access.md).

The compilation stage uses Ubuntu's base resolver configuration to fetch build dependencies and the pinned source. The final image stage installs the runtime files, including the Winbind name resolution configuration.

### Exports

- `SHARE_DIR_NAME`
- `SHARE_ACCESS_MODE`
- `SHARE_GUEST_READ_ONLY`
- `USE_DEFAULT_DOMAIN`

### Explicit consumes

- `ANAS_TLS_INTERNAL_CA_NAME`
- `SAMBA_DC_ADMIN_NAME`
- `SAMBA_DC_DC_DOMAIN`
- `SAMBA_DC_DNS_SEARCH`
- `SAMBA_DC_DNS_SERVER`
- `SAMBA_DC_DOMAIN`
- `SAMBA_DC_FS_ADMIN_GROUP_NAME`
- `SAMBA_DC_FS_SHARE_RW_GROUP_NAME`
- `SAMBA_DC_REALM`
- `SAMBA_DC_WORKGROUP`
- `SAMBA_DC_LDAPS_SERVER_URL_PORT`
- `SAMBA_DC_LDAP_BIND_DN`
- `SAMBA_DC_LDAP_BIND_PASSWORD`
- `SAMBA_DC_BASE_DN`
- `SAMBA_DC_BASE_USERS_DN`
- `SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE`
- `SAMBA_DC_IDENTITY_ANCHOR_BINARY_ATTRIBUTE`
- `SAMBA_DC_ADMIN_PASSWORD`

The dependency closure does not grant every environment value. Sensitive values enter this module's hook/container scope only through ownership or an explicit `config.consumes` claim.

## Hooks, changes, and rollback

- Hook command: `go run ./hook`
- `credential_rotate`, `data_migrate`, and `immutable` are blocked from ordinary edits; the declared lifecycle operation must update persistent application state.
- A local-administrator rotation commits the generated secret only after the module handler succeeds; failure keeps or restores the old application credential.

## Tests and implementation locations

- [File identity and personal preparation](https://github.com/anas-project/ANAS/tree/master/modules/samba_fs/fileaccess): `go test ./modules/samba_fs/fileaccess/...`. Linux directory tests require isolated temporary directories and their declared privilege conditions. Non-Linux rejection tests or cross-compilation do not replace Linux execution.
- [Shared file-access cases](https://github.com/anas-project/ANAS/blob/master/test-env/cases/userdata-file-access/README.md): fixtures, counterexamples, commands and coverage boundaries; local contract tests are not SMB/Docker e2e.
- [`main_test.go`](../hook/main_test.go)
- [`domain_wiring_test.go`](../hook/domain_wiring_test.go)
- [`join_ad.sh`](../samba_fs/root/usr/local/bin/join_ad.sh)
- [`register_ad_dns.sh`](../samba_fs/root/usr/local/bin/register_ad_dns.sh)
- [`module.yml`](../module.yml)
- [`docker-compose.yml`](../docker-compose.yml)

## Current limitations

Changing the hostname requires rejoining the current `SAMBA_DC_DOMAIN`.
Changing the share directory requires file migration, which ordinary apply
does not perform. An existing AD domain cannot be renamed in place, and the
application-domain/internal-zone migrators for existing workspaces have not
been delivered.

## Application catalog

No personnel card is published: SMB shares have no browser UI; users access files through their file manager.


## Complete image build verification

The r8 runtime explicitly installs krb5-user and bind9-host rather than relying on recommended packages for joining and DNS registration. Build mirrors handle Ubuntu archive/security and ARM64 ports sources; APT still verifies original signatures. SAMBA_SOURCE_URL can select an offline source mirror, but the Dockerfile's fixed SHA-256 is unchanged and cannot be skipped.

The file-access-install --release-build-bundle path runs every stage of the exact Dockerfile for ARM64 and AMD64, then tests the images' own default entrypoint, configuration, CLI and native extension against a disposable domain. Product binaries are not replaced by fixture mounts. Build tools remain in the disposable VM/build stage. AMD64 execution uses QEMU user emulation inside an ARM64 VM, not a physical AMD64 host. Images are loaded only into disposable Docker, never published or deployed to existing services; shared plan section 14 records exact results and image IDs.

When the DC DNS and transport addresses are identical, initialization needs no extra host route or default-route lookup. Different addresses still require a validated interface and the exact /32 route; required networking is not silently ignored.

Complete ARM64-image and original-entrypoint AD/SMB checks pass. Subsequent AMD64 diagnosis found registration completed but the former host readback tool exited 139; real wire readback now uses the existing Samba DNS codec. User emulation then exposed descriptor-execution failure. Pinned-file execution and admission checks are not replaced or relaxed to accommodate an emulator. Shared plan section 16 records the separate native x86 KVM result, distinguishing build, emulated execution and native execution.

### DNS registration failure diagnostics

DNS registration distinguishes ticket acquisition, initial RPC lookup, deletion, addition, final RPC lookup and DNS readback. Failures report only a fixed stage, numeric exit status and allowlisted category, never raw tool messages, passwords, argv or ticket-cache paths. Captured output and the dedicated Kerberos cache live in a private temporary directory removed on exit. Only an explicitly absent record permits creation after a failed initial lookup; authentication, connection and process failures cannot trigger blind updates. Any required-step failure still blocks startup.

DNS readback uses the image’s existing Samba DNS codec instead of the host utility. A random-ID A query goes only to the configured numeric IPv4 DC on UDP port 53, with a five-second timeout. Transaction ID, question/answer names, types/classes, the single expected address and complete framing must match. Errors, truncation, multiple addresses, timeouts and foreign-source packets fail; there is no hosts/NSS fallback or substitution of RPC success for a real DNS query. No additional Python package or resident component is introduced.

### Native AMD64 acceptance boundary

The complete current image on native x86 KVM passes original-entrypoint machine trust/DNS, LDAP/Winbind, native Home and personal-file checks, including spaces, apostrophes, underscores and literal %U account names. Pinned-descriptor execution requires no change; the emulator's ENOENT is not the native result. The guest exits normally with port/disk cleanup and unchanged physical-host Docker/network/route baselines. Shared plan section 16 records exact inputs, image and binary hashes. This does not establish full UI/OIDC, public sharing or live revocation/recovery, and no image is published.

### Basic shared-purpose directory integration

`ensure/inspect` now accepts `scope=shared` through the existing request/result and preparation journal. The configured share directory, mode, guest option and role names come only from trusted Provider installation settings. Each role is a unique domain sAMAccountName confirmed as a security group with a same-domain SID, followed by current Winbind SID→GID→SID round trips. Domain Users belongs to the verified domain SID. Identity and role mappings are re-resolved around preparation; replacement, changed mappings and incomplete directory facts fail. SMB guest settings never grant anonymous Web access, and nobody cannot be an authenticated Consumer identity.

An ordinary user under `all_read_group_write` may request read_only only. A read_write request fails rather than being silently downgraded. Writers and file administrators may request RW but still operate with their own actual UID/groups, not Samba's administrative root identity. Explicitly read-only requests remain kernel-enforced RO even for a writer.

The share root must already have the original Samba initialization's root owner, actual writer GID, 2770 mode and exact access/default ACL. On an ordinary filesystem the Provider sets permissions in a root-controlled staging area. On a Btrfs share it creates a random, exclusive staging directory inside the verified subvolume, then checks the inherited group and both ACLs without changing ownership or permissions. Both paths record the directory identity and publish with a non-replacing rename. Root/role ownership, purpose inode and pending evidence reuse the existing protected preparation journal, not a second membership database. Unrecorded/replaced purposes, missing default ACLs, changed masks and Windows ACL metadata fail without adoption or recursive repair. A policy change that makes an old purpose's ACL incompatible remains closed; ordinary ensure does not migrate old permissions. Live event revocation remains separate work.

Core and the runtime guard continue to check exact source/target, device/inode, permission digest, actual UID/groups and RO mounts. Shared directories use a narrow root-owned 2770 profile; private 0700 rules remain unchanged. File creation must preserve the inherited collaborative ACL mask. Explicit 0600 creation is a narrowing counterexample: a default ACL alone does not prove every application's output remains collaboratively writable. [Shared plan section 32](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/userdata-file-access.md) records the real four-mode SMB/generic-Consumer results and failures, not Gopeed shared-target, full release-image or live-revocation acceptance.
