> This page is generated from the Contract technical documentation. Do not edit it directly.

# file_access technical guide

Core sends each `compose_exec` file access request through `ANAS_FILE_ACCESS_REQUEST` alone. It passes `--no-TTY --interactive=false` so the Provider can check for a second input without waiting for an open pipe to close. The Provider still rejects duplicate input sources, and a verification timeout still blocks startup.

For per-user instances, Samba can return `home_label` in an `inspect_identity` result. If the verified personal mount uses the previous login name, Core checks the permanent identity, domain and account SIDs, UID/GID, container origin and configuration. It stops the engine and rechecks access. Only `reconcile_home` moves the Home. The directory service supplies the destination. Under its lock, Samba verifies the directory object, permissions and ownership record, persists the intended name, performs a no-replace rename, syncs the parent and verifies the original object again. Interrupted moves resume only against that record. SMB login, ordinary preparation, inspection and restore cannot adopt a pending Home. An existing instance also checks for a rename after a failed mount check on visit or activity. Reading policy cannot move a directory. Core retains the instance ID and token, refreshes the mounts and verifies the replacement container.

The `anas.platform-administrator/v1` variant of `inspect_application` requires the platform administrator security group in the current domain’s Role OU. Application groups and APP_all cannot authorize it. The reply must echo the exact query and type, preventing reuse of an application access response. No file grants are issued.

The optional `inspect_identity` operation checks identity and application access before a directory exists. A v7 per-user file template requires this operation, `ensure` and `inspect` via `compose_exec`. Only an identity result is accepted during preflight. Core checks identity again during preparation and verifies the live directory before container creation.

For per-user templates Core sets `context.require_application_group`. Samba FS verifies the account’s current `tokenGroups` against the managed application group (including nested `APP_all`) or the platform administrator group in the domain’s Role OU. File access remains bound to the same person. Failed lookups deny access. Revocation remains possible after account deletion.

> Status: `partial`. Personal preparation, SMB adaptation, Core projection and the Gopeed Hook have candidate implementations and isolated Linux subset evidence. Complete installation, shared directories, event revocation, recovery and Gopeed host admission remain unaccepted. See the [Contract overview](./file_access.md).

## 1. Authoritative identity and preparation

Spec/Request/Result retain `anas.file-access/v1`, closed fields, 64 KiB bounds and strict duplicate/unknown/null/numeric handling. Context binds deployment, Consumer, Resource, Provider and binding_version; the digest binds the actual intent. Samba resolves a unique managed anchor and domain/account SIDs, checks account state, and verifies actual Winbind IDs/groups before and after preparation.

Samba uses the critical domain-scope control for domain-local uniqueness without mistaking ordinary naming-context referrals for missing people; unsupported controls and unexpected referrals still fail. A Winbind GID mapping for the person's own SID is round-trip checked but omitted from supplementary group grants. Other groups require both AD tokenGroups/primary-group evidence and actual Winbind mapping; unknown groups are not allowed and no identity replica is added.

DirectoryPreparer uses opened directory descriptors to check device/inode, owner, mode, POSIX ACLs and known Samba/Windows metadata. HomeClaim lives separately in `/var/lib/samba/anas-file-access`. Creation persists pending evidence before permission transfer and publishes purpose directories without overwriting a destination. During normal preparation, unknown old Homes, renames, recycled names and incomplete restores cannot be adopted automatically.

Home uses the native anas_home VFS connect extension, not %U/%u/%D, a substituted valid-users list, or a root-preexec shell. The template has only the root-controlled /userdata/Home entry. The extension takes the original account/domain/SID and Unix UID/GID directly from the authenticated session and sends a bounded binary frame to the fixed root-owned CLI operation ensure-smb-session. SID/UID/GID must match current AD/Winbind observations before and after common Home preparation. Only then is the exact personal connection path installed. Failure does not fall back to the parent, an old shell adapter or a similarly named directory.

The adapter executes only the verified fixed executable through its file descriptor, never a shell command. Requests are bounded to 2048 bytes, replies to 1024 bytes, and the exchange has a 35-second deadline with owned-child cleanup. The helper returns the verified local Home path and object; the native side reopens with openat2, rejects links/nested mounts and checks UID/GID, 0700, device/inode. Guest, forced-user and administrative identity elevation are not permitted. Unclaimed old Homes still fail without import, recursive permission repair or migration.

The extension is compiled from digest-pinned official Samba 4.23.6 source against the fixed Ubuntu package 2:4.23.6+dfsg-1ubuntu2.8 using real headers, not copied private-structure offsets. Loading also checks the full runtime version string and VFS interface version; Samba upgrades require rebuilding and validating the extension. Compilers/development packages exist only in the Docker build stage. The final image adds a shared object, not a daemon, identity database or permission-polling service. Module revision is now 4.23.6-r8; an old image lacking the extension is not a substitute.

## 2. Consumer declarations and frozen v5 deployments

`runtime.file_access_file` names `anas.file-access-declaration/v1`, with instance id/service/ipc_targets/resources and resource id/spec. Actor is stable; instances use opaque labels. Core cross-checks ManagedInstances, Provider selection and the exact Resource set, then freezes `anas.deployment/v5`. An old v4 envelope or another service's resources cannot carry this authority.

The declaration excludes legacy private_files_file. Base application Compose cannot add capabilities, remapping, inherited mounts or external includes. Its root is read-only, cap_drop is ALL, no-new-privileges is set, and image healthchecks are disabled to avoid pre-verification IO. `/file-access-guard` precedes the payload; the rendered placeholder UID is not an authorization.

## 3. Platform runtime projection

After Provider readiness, Core confirms registered instances are stopped, invokes ensure and obtains prepared observations. Only Core creates `anas.file-access-runtime/v1` RuntimeSets; all bindings for one service must have the same identity and nonoverlapping targets. User mounts cannot shadow `/proc`, `/sys`, `/dev` or application-private mounts.

Core writes owner-private runtime.json and a Compose override under deployment-scoped runtime-state. The override contains actual user, required group_add and exact source/target/RO with create_host_path disabled. Loading recomputes the override from verified results rather than trusting arbitrary YAML. Failed preparation publishes no usable projection; create/start/up/restart fail without it, while stop/down remain possible.

Each wakeup re-inspects authoritative identity/groups and directories. This prevents stale re-entry but is not event-driven revocation of an already-running process; that independent boundary remains unfinished.

## 4. Narrow application preparation

`anas-file-access-prepare` is a one-shot image entrypoint, not a host daemon. Its fixed ApplicationPlan accepts no shell or caller-selected path. The only writable binds are platform-derived `/state`, `/config` and `/ipc`: no userdata, whole DATA_PATH, host namespaces or Docker socket. The intended rootful/no-remap image drops all capabilities except CHOWN, DAC_OVERRIDE and FOWNER; the three-capability isolated Docker subset has been exercised; complete release-image and installed-service acceptance remain outstanding.

| Object | Ownership and access |
| --- | --- |
| state | Actual engine UID/GID, 0700; no recursive task-file rewriting |
| config root | root:root with exact engine/controller named-user RX, no owning-group/world grant |
| configuration files | root:root with exact engine/controller read ACLs and a read-only application mount |
| ownership record | root:root 0600, binding stable identity and three directory objects |
| IPC root | Engine-owned, exact controller rwx/default ACL; recreated sockets are checked separately |

First use accepts only empty platform-owned 0700 directories. Pending evidence precedes permission transfer; retries verify the same objects and never adopt unknown retained state. A missing transient IPC root may be replaced with a fresh empty platform directory without replacing state/config or identity. Configuration updates use descriptor-relative temporary files, fsync and atomic rename.

## 5. Kernel admission and IPC

`/file-access-guard` reads a protected, single-link, root-owned runtime receipt with exact ACLs. VerifySelf inspects real/effective/saved/filesystem IDs, exact supplementary groups, full identity namespace mappings, no-new-privileges and empty effective/permitted/inheritable/ambient capabilities; the root mount must be read-only.

Each exact mountpoint is opened using openat2 without symlinks. Actual device/inode, RO state and permission digest must match; nested/overlaid mounts fail. This occurs after bind mounting and before payload exec, closing the pathname preflight/use gap. Failure never execs the payload. Runtime profiles accept private 0700 and trusted-Provider-verified root-owned 2770 shared basic directories with exact access/default ACLs. Actual permission digests and RO mounts remain mandatory; a shared directory owner never determines the application identity.

A real Docker counterexample showed that root ownership/read ACLs do not prove a read-only configuration bind. LaunchVerified now requires /run/anas/file-access to be an exact RO mountpoint before executing any payload. RW configuration, a broader parent bind or a nested overlay fails before writes. Tests assert that rejected payloads leave no downloaded file, while the exact three-capability preparation and valid write control continue to pass.

The protected receipt supplies the guard observer UID. Only that controller can read status; release/revoke still require a root peer. Before payload start, an exact inotify watch handles API socket creation/recreation/chmod, applying the named-controller ACL through a pinned inode. Invalid objects or lost events cancel the payload; group/world access and user polling are not added. Two listener generations pass actual distinct-UID tests, but the fixed Gopeed full image remains unaccepted.

Host VerifyProcess pins the actual Docker-selected PID with pidfd and repeatedly checks target proc/root observations: IDs/groups, maps, capabilities/nnp, read-only root and mounted objects. Changes invalidate the observation. OpenPreparedSource uses fd/openat2 below the approved root to check the actual object and permissions, without creating, adopting or changing ownership.

## 6. Revocation, quota, recovery and evidence

Provider revoke has no independent per-Consumer credential to delete. It avoids AD queries and retains files; provider_revoked acknowledges only its side. Core must stop actual processes and remove invalid mounts before full completion. Directory events, event-gap recovery and complete runtime withdrawal remain unfinished, not replaced by JSON updates.

Positive hard quotas fail explicitly without a proven Provider capability; no global quota enablement or Home/Downloads conversion occurs. Host runtime-limits/guard now directly consume current frozen Resources and root-owned receipts, without private grants or substituting the controller UID for engine identity. Explicit zero still requires actual directory, space and independent network/guard proofs; file-layer tests do not establish complete Gopeed admission.

A fresh Linux VM now runs actual Docker 28.5.1 and Compose v2.40.3: the three-capability preparation container, non-root Core Provider/prepare/create/start calls, actual file ownership/modes, idempotent state retention and rejection of start without a protected runtime projection all pass. Stop remains available. Identity values are explicitly synthetic; directory preparation uses the real Samba DirectoryPreparer.

A separately built pinned Gopeed engine with the repository Unix-listener patch also completes loopback HTTP download and same-instance stop/restart tests for task/file persistence and socket recreation. It has no production Flutter UI, and a fixture-only root client releases the guard. This does not establish AD/Winbind/SMB, OIDC, hostd network/quota admission, HTTPS/BT, shared purposes or backup/recovery acceptance. Exact evidence and remaining criteria are in the [shared plan](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/userdata-file-access.md). Generate mirrors with go run ./cmd/gen-contract-docs; do not edit generated pages.

An independent offline VM compiles and loads the native extension and exercises real AD/LDAPS, Winbind, SMB and Consumer access for ordinary, space-containing, apostrophe, underscore and literal %U names. Concurrent o'brien and o_brien accounts keep distinct directories/content. Actual Provider bindings for ordinary and apostrophe users run fixed Gopeed API download/restart tests, and SMB reads the same downloaded files. Bad certificates, cross-user reads, disablement and same-name object replacement still fail. This is not acceptance of the complete FS release image, official UI/OIDC, hostd network/positive quotas or complete revocation/recovery; shared plan section 13 records scope and final checks.

The same live disposable AD/member's actual Provider observations now drive the fixed Gopeed runtime subset: identity/groups/source/inode/ACL are not replaced with synthetic values. Two real subjects complete HTTP download and restart, and the ordinary subject reads the same file through SMB. Handoff and guard release remain explicit fixtures, not complete Core/hostd, OIDC or release-image acceptance. The separate special-name SMB failure remains; see the shared plan section 12.

Application preparation failures expose only fixed classifications: deadline, cancellation, execution failure or invalid acknowledgement. Local context causes may select a category; Provider stdout/stderr, arbitrary error causes and preparation plans are never included. Success still requires the exact agreed prepared:true response. Deadlines and fail-closed behavior are unchanged.

### Retained managed instances and current-deployment verification

Changing another user's policy must not re-prepare an unchanged person's root-protected receipt, private configuration or directory objects. The generic managed lifecycle can freeze exact instance origins in a Core-produced v6 deployment manifest; the file Contract remains v1 and Consumers still declare only purpose and stable actor. The current manifest must correlate any retained receipt with its original deployment, Provider, resource, Spec and controller UID. An old receipt's existence alone is not authorization.

The retention branch performs a current read-only Provider inspection and compares identity, groups and directory evidence without rewriting lifecycle-owned resource records. An instance requiring change must still be explicitly stopped before narrow preparation and kernel mount verification. Post-preparation failures use fixed diagnostic categories rather than relaying raw Provider causes, credentials or identity values. The common file plan and Gopeed plan section 56 distinguish application testing from the independent four-mode sharing results; neither establishes hard quotas, complete backup or all event-revocation combinations.

### Restoring instance directories

A copy can change device and inode numbers for private state and configuration directories. Restore reads the registry through an open data directory and rejects symbolic links and nested mounts. It updates only those two object references atomically after checking the root-owned preparation record, account in the previous receipt, actual ownership, modes and ACLs. Ordinary startup still rejects replaced directories. The previous receipt only identifies the owner. Provisioning requires authorization for the new deployment.
