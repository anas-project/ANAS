# Gopeed technical guide

The Gopeed Hook records `max_running_users` in the per-user instance template. Under the deployment lock, Core counts running instances in Docker. If the proposed limit is lower than the current count, apply returns `managed_running_limit` and preserves the current deployment and downloads. Administrators can stop instances before applying the lower limit. A change to this limit alone leaves each engine profile unchanged.

For per-user instances, Samba can return `home_label` in an `inspect_identity` result. If the verified personal mount uses the previous login name, Core checks the permanent identity, domain and account SIDs, UID/GID, container origin and configuration. It stops the engine and rechecks access. Only `reconcile_home` moves the Home. The directory service supplies the destination. Under its lock, Samba verifies the directory object, permissions and ownership record, persists the intended name, performs a no-replace rename, syncs the parent and verifies the original object again. Interrupted moves resume only against that record. SMB login, ordinary preparation, inspection and restore cannot adopt a pending Home. An existing instance also checks for a rename after a failed mount check on visit or activity. Reading policy cannot move a directory. Core retains the instance ID and token, refreshes the mounts and verifies the replacement container.

The shared gateway pins each reverse proxy to the owner’s Unix socket. It strips client identity, proxy, backend selection and authentication headers before injecting the instance token. It removes backend cookies and credential headers from responses.

Open `/_anas/admin` for download administration. For every page, script, status, rate or pause request the gateway sends the signed-in subject to Core through `instances/administrator`. Under the workspace lock Core verifies the active deployment, service grant and Samba platform administrator group. No background polling is added. Missing directory evidence denies access. Writes also require the same origin and a session CSRF token. Requests never enroll or wake an instance. The page lists gateway registrations, readiness, speeds and limits without task details. The account page reads the signed-in owner’s Home usage. Administrators can check individual registered accounts on demand. The gateway sends the session subject, deployment and instance number to Core’s `instances/usage`. Core checks the registry, live directory access and file receipt. Reading another owner’s usage requires current platform administrator membership. The host service verifies the Samba Home record and reads kernel accounting without applying limits. The page reports bytes used across the entire Home and the enforced limit. Non-Btrfs volumes, disabled accounting, rescans and unverifiable results show as unavailable. Personal rates are saved atomically to `/state/engine-rates.json` for the existing adjustment loop. Bulk pause targets ready engines only.

Open `/_anas/account` from instance settings or the Gopeed account menu. Reading and changing settings never provisions or wakes an engine. The gateway takes the owner from the current session and requires same-origin writes with a CSRF token. Users can lower download speed, upload speed and concurrency within administrator limits. A rate of zero follows the administrator ceiling. Preferences and administrator rates share one policy file. The page shows active download count and speed when ready, separately from the saved preferences and verified engine limits. Open the task link to enter the official UI.

The directory preparation service must declare `pull_policy: never`. Core verifies this setting and the image name before startup. Stage the image locally during deployment. First access never pulls an image.

The gateway reads bytes per second from `engine-rates.json` in its private data directory. The `global`, `default` and `users` fields define aggregate limits, personal defaults and overrides keyed by permanent identity. Each pair requires both `download` and `upload`. Zero means unlimited in that direction. An initially absent policy defaults to unlimited. An invalid policy blocks admission. During preparation the gateway writes and reads back both limits while preserving protocol settings. Every two seconds it sums measured task speeds, temporarily caps faster instances during excess demand and restores personal limits as demand falls. Browser file retrieval has a separate budget. Shared bandwidth pool results below describe historical builds. Current hostd checks network isolation without an administrator pool preparation step.

The Hook freezes download targets, task limits and resources at apply time. On first access Core selects the settings for the permanent identity and inserts a random 256-bit per-instance token into private `config.json`. The gateway reads credentials, file receipts and the startup registration file through read-only mounts. It verifies the owner, instance ID and grants before waking the engine. Failed enrollment retains its registration for retry. Existing legacy bindings or populated legacy instance directories block replacement.

Gopeed defaults to stopping when idle after background work ends. Owners may also select Always on. Core stores the run policy, manual stop and administrative block in the workspace registry. The gateway restricts policy changes to the signed-in owner. A manual stop suppresses automatic startup until the owner visits or starts the application. At startup the gateway reads the policy and checks authorization with Core. Expand Per-user instances on the Modules page to view permanent user IDs, access, state, policy, recent activity and memory. Activity records wake requests and samples authenticated requests at most once per minute while running. Unverified state is shown as unknown. Administrators can stop, disable or re-enable ready instances. Each action retains data. Incomplete registrations can also be disabled or re-enabled. Disabling blocks retries. Once stopped, an instance can be restricted to the application default. This clears the previous choice. Lifting the restriction allows the owner to choose again.

The application group `APP_gopeed`, `APP_all` and the platform administrator group (default `Admins`) each grant access to the user’s own instance. Disabling global filtering alone grants no access. Members absent from `users` receive the default limits and personal downloads. An explicitly disabled entry blocks access.

The service build includes internal/userinstance from the shared context.

This release uses LLNG, Samba FS and managed Docker. See [plan section 72.37](../dev-docs/plans/gopeed-module.md) for the tested builds and protocol coverage.

Open **My instance** in the portal app details or at `/_anas/instance`. Viewing status does not enroll a user or wake the engine. Start, stop and restart require a same-origin form and a session CSRF token. The session identifies the owner. App settings opens personal download settings. Backup and snapshot restoration retain the ID, credentials and progress. The next visit must pass authorization and engine preparation again. Full host recovery remains unverified.

## Configuration parsing

`config.Decode` accepts normalized Module configuration JSON up to 1 MiB. All capacity and timeout choices are explicit. Startup/stop timeouts match the runtime boundary of 1–300 seconds, and the low-water threshold must be positive; suggested initial values belong in installation guidance rather than implicit parser defaults. Every object level checks exact field names, duplicates, null, types and integer ranges. Errors omit input values. Anchors must be nonzero, lowercase canonical UUIDs; syntax does not establish directory existence or admission.

`Policy` uses integer bytes/second, bytes, millicores and seconds. Optional integers in `Overrides` distinguish inheritance from explicit zero. Only rates and download-directory quotas accept zero as unlimited at that layer; global pools remain separate. Each default/user memory limit must fit after subtracting the controller allowance. Record names are administrative labels; policy lookup uses the anchor. Disabled records still count toward provisioned-user capacity.

`cmd/gopeed-config` and the Hook reuse this package. It reads stdin JSON and returns `valid/configured_users/enabled_users/max_running_users`. Invalid input exits 2 with empty stdout. The administrator supplies the managed credential directory; the CLI accepts no runtime commands.

## Rechecking admission before publishing a backend

Native initialization can include time-consuming API calls. After it succeeds and before marking an instance ready or returning a response lease, `control.Lifecycle` rechecks the current session and admission. A successful health or settings response does not extend the preceding authorization. Failure publishes no backend and retains the allocation while runtime exit remains unconfirmed. Ordinary session loss does not stop background work; policy revocation uses the existing durable stop intent and exit confirmation.

The combined contract fixture uses actual TLS OIDC signature, PKCE and nonce verification, persistent authentication state, Unix HTTP backends and the current lifecycle. It checks user and memory limits, normal logout without stopping work, signed policy revocation canceling a live response, release of capacity only after the correct subject's stop is confirmed, and rejection of browser-selected backend identity. Runtime actions are explicit test doubles here, not evidence for Casdoor/LLNG, actual Docker, official UI or complete installed-service acceptance.

## Capacity and idle models

`control.Capacity` coalesces reservations by anchor under a mutex. Starting, running, stopping and unknown instances retain a slot, and admission checks the controller plus instance memory allowances. Failed or uncertain stops retain capacity until a trusted runtime observes exit and calls `ConfirmStopped`. Tickets bind the controller object and generation, preventing a late old stop response from releasing a new reservation. Startup observations can preserve already over-budget instances while refusing new admission; the model never creates or starts containers.

When admission specifically returns `control.ErrCapacity`, the gateway responds with HTTP 503, `X-ANAS-Download-State: capacity_full`, and guidance to retry after an active instance stops. The response exposes no other users, instances, tasks or allocation counts. Unobservable runtimes and unrelated failures retain their generic error; this adds no persistent queue, preemption or automatic budget increase.

When the running limit or memory budget is full, the gateway returns `capacity_full` immediately. It never queues the request or stops another user’s instance to make room. Scheduled idle checks continue independently.

Reconfiguration checks the live count and memory budget. Policy changes for active users require stopping and reconciling actual limits first. Disabling immediately refuses new wakeups while retaining the slot for revocation shutdown. Effective policies are copied rather than retaining caller-owned mutable maps. This is trusted-controller coordination, not host resource enforcement, directory revocation or a maintenance lock.

`control.EvaluateIdle` requires quiet requests, no in-flight responses and no queued/download/resolution/check/postprocessing or intended seeding work. Unknown observations retain the instance. UI polling refreshes activity; done or zero upload does not override SeedingRequired. Native observations run at candidate idle deadlines, not a five-second all-user scan. Real engine/Docker acceptance remains pending.

## Runtime integration

The user requested reuse. The [runtime proposal](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/docs/architecture/runtime.md) routes service-authenticated calls through existing anasd, frozen deployment data, Compose endpoint/ownership checks and workspace locks. The generic registered-instance endpoint is wired into Core/anasd as an internal candidate, with Gopeed Hook/manifest and HTTPS consumers, with bounded real Docker/Core/hostd and native LLNG/official-UI evidence; complete release acceptance remains outstanding. Administrator apply freezes the service mapping from runtime.instances_file. Service grants are scoped to workspace/Module; writes check the runtime generation returned by inspect, preventing stale stops from affecting a new start. Observed ownership and configuration hashes must match; errors never pretend exit was confirmed. Existing Module lifecycle actions expand their scope and must not be granted directly to the download gateway. The separate privileged-helper proposal has been withdrawn. Existing hostd is reused without adding a product daemon.

Core executes the frozen template through its instance, file authorization and host action interfaces. Gopeed stores transfer and concurrency preferences.


## Host network: isolation only (2026-11-22)

The host no longer limits Gopeed's speed. `internal/runtimelimits` installs only `clsact` and per-prefix `flower` drop rules on each started engine's host veth, blocking private and host addresses; it no longer creates IFB devices, HTB classes or `matchall` redirects.

- The administrator preparation action `runtime.limits.prepare` only checks the host's `ip` and `tc` tools; it no longer loads the `ifb` kernel module or rebuilds shared pools.
- The frozen `runtime_limits` keep only the free-space floor and the personal directory quota. An instance proof binds only that instance, so adding or changing another user never invalidates a running engine.
- Core configuration no longer has `global_download_bps`, `global_upload_bps`, or the user-policy `download_bps` and `upload_bps`. The gateway still enforces `file_serve_bps` for browser file retrieval.
- The engine enforces personal transfer limits ([GopeedLab/gopeed#1684](https://github.com/GopeedLab/gopeed/pull/1684)). The controller lowers temporary limits after an aggregate overshoot and restores the original limits when demand falls. The module persists these policies.

Sections marked "historical" below record the earlier HTB implementation and evidence and no longer describe current behaviour.

## Instance API consumer and lifecycle coordination

`runtime.NewClient` takes a trusted HTTPS origin, workspace, deployment ID and token file inside an administrator-delivered read-only credential directory. Each call rereads the token for atomic anasd rotation; do not bind-mount the token file alone. The client only calls this Module's registered inspect/start/stop endpoint. It accepts no Docker endpoint or command, retains the CA-verifying transport, drops browser cookies and refuses redirects. Responses are bounded to 4 KiB and strictly checked for fields, deployment, instance and runtime generation. Diagnostics omit raw service errors, paths and credentials.

Mutations are attempted once. Request IDs correlate audits; they are not idempotency keys. Timeouts, permission changes and lost replies cannot establish exit: inspect before any subsequent decision, rather than replaying an old mutation. Administrators still register the service identity. The existing Manager delivers its token and the Hook mounts its dedicated credential directory; automatic grant registration remains pending.

`control.NewLifecycle` takes private anchor-to-instance bindings and a live `Admission` callback. It inspects every instance before serving traffic, retaining slots for unknown observations and disabled live instances. Recovery preserves already over-budget state and never wakes users automatically. Per-user gates serialize acquisition and stopping; all users share atomic count/memory admission. Admission is checked per acquisition, before starting and before publishing health. A `Lease` requires the host startup proof and an available native engine API. Without Docker healthchecks, running/none also requires the bounded native configuration/API check during a wake; none alone never publishes a backend. Reconciliation also counts registered instances started outside this controller.

For every authenticated request, the gateway must call `Acquire`, use `Lease.Context()` for upstream I/O and defer `Close` until the full response, including streams and file reads, ends. Activity is registered under the idle-stop gate, closing the gap between health confirmation and response accounting. Closing a lease does not stop its instance. `StopIfIdle` accepts trusted engine `Work`; the coordinator owns request timestamps and in-flight counts. Recovery waits a full new idle window without fabricating user activity.

`Revoke` blocks further acquisitions, cancels this user's streams and pending startup, and stops only the registered instance using its current generation. The session/IAM layer must durably revoke access first and arrange bounded retries for failed stops. Ordinary logout must not call this method. The local revocation flag is process-local; the auth layer now persists policy boundaries, and explicit Readmit requires fresh authorization plus confirmed exit. `Reconcile` only inspects and updates capacity. Only created/exited confirms exit; dead/removing and failed observations retain capacity.

The gateway forwards requests only after checking authorization and engine readiness. Missing enforcement evidence blocks access.


## OIDC, private files and deployment wiring

Mail's protocol implementation is extracted into `internal/iamoidc`; its facade stays compatible and Gopeed uses the shared client directly. Public-client S256 PKCE, nonce, one-use state and a separate browser-binding cookie protect login. HTTPS/CA checks and no-redirect handling apply to discovery, token and JWKS calls. Subjects are nonzero canonical anchors. No new LDAP connection, database, Redis or privileged helper is added.

Browser sessions remain in memory with Secure/HttpOnly/SameSite=Lax host-only cookies and deadline cancellation; restart invalidates old cookies. A private 0600/0700 locked, atomic/fsynced snapshot holds issuer/client-bound revocation cutoffs, logout scopes, replay boundaries, stop work and resume requirements, without browser/access/ID tokens. Missing/corrupt old state refuses startup. Ordinary application/IAM logout cancels matching sessions, including both subject and SID when supplied, without stopping background work. Verified CAEP policy events use the original event_timestamp, preserving newer authorizations against late deliveries. Local Module disable/removal also persists a boundary across restart/re-enablement.

Stale authentication requests one fresh prompt=login/max_age=0 flow; a Provider that still returns stale time is refused. Fresh login does not resume work. A same-origin, CSRF-protected POST to `/_anas/resume` requires confirmed exit and a fresh check. The worker retries durable stop work and confirms only the matching cutoff. Real Provider timing, byte-level stream cutoff and user-facing resume/logout integration remain unaccepted.

## File access across user identities

The Hook declares `user-instance.json` through `runtime.user_instance_file` and uses `file_access/local_posix`. Core checks identity, group membership and mount objects before preparing personal and explicitly granted shared Downloads. Shared mounts may be read-only. The gateway receives the target names and access modes.

Engines run with Samba UID, GID and supplementary groups. Each engine receives read-only configuration and private writable state. Startup checks the process, mounts and active grant. The socket watcher grants the controller access on creation and replacement. Existing data cannot be claimed without the original credentials.

## Installation and build boundaries

The module supplies defaults for 15 of its 18 parameters. Gopeed defaults to 8 users, 2 concurrent users, a 1.25 GiB total memory budget, 100 GiB storage per user and 8 MiB/s aggregate file retrieval. Adjust these limits in advanced settings. During setup on a LAN console running as root with host actions enabled, Gopeed uses `local_posix`. Final confirmation configures the workspace service grant, HTTPS origin and credential directory. Keep the tab open during any restart. Setup resumes automatically. Lego issues the certificate during deployment. Ensure the container can resolve and reach `anas.<application-base-domain>`. The only grant is `runtime.instances.control` for Gopeed in this workspace. The service manager rotates the token in the read-only mount.

The controller runs as the non-root workspace owner. Each engine runs as its verified Samba user. Core prepares the authorized directories, state and socket permissions before startup.

One `anas-gopeed:0.1.0-r2` image contains the controller entry point, the engine and the PID 1 gate programs on shared read-only layers. Each user container first runs `/file-access-guard /engine-guard` and starts Gopeed only after host release; both share that container's CPU, memory and PID budget. Engine and UI use v2.0.0-beta.4 (`ebfd113360cc72a0713dc660d26182ba79e0ac3d`, Flutter 3.41.6). Patch 0001 requires an API token, generates a fresh private Web password at startup and listens only on `/run/gopeed/api.sock` with umask 0077. Patch 0010 uses the file mode options in torrent v1.66.2 ([upstream #1255](https://github.com/anacrolix/torrent/pull/1255)). It replaces 0002 and 0006. Files and directories request 0666 and 0777 before the private umask or approved inherited ACL takes effect. KeepFileModes preserves existing permissions. Gopeed uses the v2 bitmap type required by the new peer API. Patches 0003 and 0008 stop completed seeds and persist the stopped status before reporting idle. Patch 0007 adds speed limits. This tag already includes the fixes for 0004 and 0005. See [patch sources](../dev-docs/plans/gopeed-module.md#712-应用组与引擎核验). Older v1 test records below cover historical builds. Release-wide review remains open. Patch 0009 checks explicit directories before task creation in production mode and rechecks the final directory on startup. With the allowlist enabled, paths must be absolute and normalized. The Flutter build fetches only the locked flutter_inappwebview commit d579215760e1c1e58a4ff7601a6055b5e6adf8e8 and verifies its ID before Pub reads the local mirror. The upstream lockfile is unchanged. ANAS maintains 0001 for private transport and 0009 for early download directory checks locally. Recheck both when upgrading Gopeed and remove them when upstream covers the same controls.

Flutter is a build dependency. The original Dockerfile produced a linux/amd64 image with the official UI and shared download targets. In an isolated guest, two users signed in through LLNG and downloaded files. An authenticated HTTPS task completed using the original CA bundle. The downloaded file matched the independently verified source. See [acceptance evidence and limits](../dev-docs/plans/gopeed-module.md#7234-可信-https资源触限和模块停止移除2026-12-22).

`service/main.go` wires authentication, anasd, instance coordination, durable policy stops and actual enforcement proofs. Missing required quota, space or personal startup proof still returns 503, and background engines do not depend on frequent ANAS renewals. The health probe only reports that the authenticating controller is available, not download readiness. Background checks triggered by the next idle candidate time are wired and were exercised in the real-engine seeding/idle chain (plan section 46). Configured values are never presented as enforced limits.

## Administrator limits and native work observations

Only administrators configure user counts, bandwidth, CPU/memory/PID and download quotas. Authenticated users may GET /_anas/policy for their configured_policy; rates combine personal and global upper bounds. These are configured ceilings, not enforcement attestations or reserved bandwidth. Writes fail, query/headers cannot select another identity, and no credential or user inventory is returned.

The fixed file proxy uses gateway.FileBandwidth: one global bucket and one bucket per identity across devices, Range/multipart and concurrent streams. It counts response-body bytes with at most min(32 KiB, one second of allowance) burst per bucket. Explicit zero removes that layer only. Context cancellation interrupts waits. This does not limit engine HTTP/BT traffic and cannot replace host enforcement.

engine/client observes info/config/extensions/tasks through the mapped Unix socket. During a wake it also applies and reads back the administrator-owned maxRunning and /downloads default through the native configuration API, preserving other settings. Version must be 2.0.0-beta.4; responses are bounded to 64 KiB with duplicate/missing-field and redirect rejection. Ready/wait, running including resolution/checking, extraction queued/waitingParts/extracting, and BT uploading=true retain the instance even when done or zero-speed. Scripts, webhooks, installed extensions or incompletely observable automatic processing stay unknown. Failed observations never justify a stop. Only occupied slots are probed; probes do not extend user activity, and revocation cancels an observation holding the user gate. Recovery waits a full new idle window; manually paused tasks are never continued by the observer.

runtime.limits_file freezes with the current personal read-write file_access intent and managed instances into v5. It no longer accepts private-grant alternatives, uses an old registry or creates subvolumes. The exact Provider-authorized directory is checked without changing file ownership. Shared-pool, actual interface and startup proofs remain independent requirements.

<!-- generated:module-identity:start -->
> Status: current implementation; based on `0.1.0-r2` / `anas.module/v1`.
<!-- generated:module-identity:end -->

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `gateway` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-gopeed:0.1.0-r2` | `` | 0 |
<!-- generated:compose-topology:end -->

## Configuration contract

| Path | Type | Constraints | Default | Default source | Environment | Input required | Must resolve | Sensitive | Editability | Effect | Purpose |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `gopeed.controller_memory_limit_bytes` | int | `>= 1` | `268435456` | `static` | `GOPEED_CONTROLLER_MEMORY_LIMIT_BYTES` | no | no | no | yes | `container_recreate` | Gateway memory limit (bytes); Adjust this positive limit to the host capacity. |
| `gopeed.default_user_policy` | string | `max length: 1048576`; `format: json_object` | `{"cpu_limit_millicores":1000,"file_serve_bps":4194304,"max_running_tasks":2,"memory_limit_bytes":536870912,"pids_limit":128,"storage_quota_bytes":107374182400}` | `static` | `GOPEED_DEFAULT_USER_POLICY` | no | no | no | yes | `container_recreate` | Default user policy (JSON); Administrator-owned JSON; stable anchors identify users, omitted overrides inherit and explicit zero follows the documented units. |
| `gopeed.domain_prefix` | string | `length: 1..63`; `pattern: ^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$` | `downloads` | `static` | `GOPEED_DOMAIN_PREFIX` | no | no | no | yes | `container_recreate` | Subdomain prefix; Forms the application HTTPS hostname with the base domain. |
| `gopeed.file_access_interface` | enum (`local_posix`) | — | `local_posix` | `static` | `GOPEED_FILE_ACCESS_INTERFACE` | no | no | no | no: `` | `immutable` | File access interface; Fixed local_posix with verified identities and mounts; the platform resolves the declared Provider. |
| `gopeed.global_file_serve_bps` | int | `>= 0` | `8388608` | `static` | `GOPEED_GLOBAL_FILE_SERVE_BPS` | no | no | no | yes | `container_recreate` | Shared file delivery (bytes/s); Bytes per second for all users together; explicit zero disables only this limit. |
| `gopeed.iam_protocol` | enum (`oidc`) | — | `oidc` | `static` | `GOPEED_IAM_PROTOCOL` | no | no | no | yes | `container_recreate` | Sign-in protocol; Only OIDC is supported by this candidate; a stable anchor identifies each person. |
| `gopeed.idle_timeout_seconds` | int | `>= 1` | `600` | `static` | `GOPEED_IDLE_TIMEOUT_SECONDS` | no | no | no | yes | `container_recreate` | Idle timeout (seconds); Seconds; stopping also requires no active responses, background work or intended seeding. |
| `gopeed.max_running_users` | int | `>= 1` | `2` | `static` | `GOPEED_MAX_RUNNING_USERS` | no | no | no | yes | `container_recreate` | Running users; Adjust this positive limit to the host capacity. |
| `gopeed.max_users` | int | `>= 1` | `8` | `static` | `GOPEED_MAX_USERS` | no | no | no | yes | `container_recreate` | Provisioned users; Adjust this positive limit to the host capacity. |
| `gopeed.min_free_bytes` | int | `>= 1` | `2147483648` | `static` | `GOPEED_MIN_FREE_BYTES` | no | no | no | yes | `container_recreate` | Minimum free space (bytes); Adjust this positive limit to the host capacity. |
| `gopeed.revocation_max_seconds` | int | `>= 1` | `300` | `static` | `GOPEED_REVOCATION_MAX_SECONDS` | no | no | no | yes | `container_recreate` | Revocation deadline (seconds); Required propagation deadline in seconds; policy revocation stops work and retains files. Provider acceptance is still pending. |
| `gopeed.runtime_memory_budget_bytes` | int | `>= 1` | `1342177280` | `static` | `GOPEED_RUNTIME_MEMORY_BUDGET_BYTES` | no | no | no | yes | `container_recreate` | Total memory budget (bytes); Adjust this positive limit to the host capacity. |
| `gopeed.service_api_credentials_dir` | string | `max length: 4096`; `pattern: ^/[^\r\n]*$` | — | — | `GOPEED_SERVICE_API_CREDENTIALS_DIR` | yes | yes | no | yes | `container_recreate` | Managed credential directory; Use the existing anasd service grant scoped to this workspace and Gopeed. Mount its managed credential directory, not a token file; never paste a bearer token here. |
| `gopeed.service_api_url` | string | `max length: 2048`; `pattern: ^https://[^/?#]+/?$` | — | — | `GOPEED_SERVICE_API_URL` | yes | yes | no | yes | `container_recreate` | anasd HTTPS origin; Use the existing anasd service grant scoped to this workspace and Gopeed. Mount its managed credential directory, not a token file; never paste a bearer token here. |
| `gopeed.service_api_workspace` | string | `pattern: ^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$` | — | — | `GOPEED_SERVICE_API_WORKSPACE` | yes | yes | no | yes | `container_recreate` | anasd workspace; Use the existing anasd service grant scoped to this workspace and Gopeed. Mount its managed credential directory, not a token file; never paste a bearer token here. |
| `gopeed.startup_timeout_seconds` | int | `1..300` | `60` | `static` | `GOPEED_STARTUP_TIMEOUT_SECONDS` | no | no | no | yes | `container_recreate` | Startup timeout (seconds); Maximum health/start wait in seconds; failure never opens the backend. |
| `gopeed.stop_timeout_seconds` | int | `1..300` | `30` | `static` | `GOPEED_STOP_TIMEOUT_SECONDS` | no | no | no | yes | `container_recreate` | Stop timeout (seconds); Runtime stop timeout in seconds; an uncertain exit keeps its capacity reservation. |
| `gopeed.users` | string | `max length: 1048576`; `format: json_object` | `{}` | `static` | `GOPEED_USERS` | no | no | no | yes | `container_recreate` | Individual settings (JSON). Authorized members inherit default limits and personal downloads unless an override is set. |

For automatic provisioning, Core generates an independent random API token per instance and injects it into the frozen template. The gateway mounts the token directory read-only. Restore the binding, token and persistent files together. GOPEED_INSTANCE_BINDINGS belongs to the older pre-provisioning path. Manual secret deletion and in-place token rotation are unsupported.

## Host resource preparation and start checks

The job queue retains administrator pool preparation, quota verification and read-only checks, with a separate bounded startup release action. Requests contain only workspace/module/instance/deployment selectors, generation and limits digest. Paths, identities and limits come from the current frozen deployment and protected root-owned receipt. Positive limits fail without a Provider hard-quota capability. Explicit zero verifies the actual backend without quota or ownership mutation; that quota action reports Changed=false.

Service-authorized starts request prechecks and a bounded release action bound
to frozen limits and the actual instance generation. User wakeups never load
modules. Missing veth/shared-pool verification, startup proof or local space
protection refuses access. Preparing a pool alone is insufficient. No installed
hostd or existing ln Docker container was changed during this stage.

Non-root wiring uses an administrator-enrolled service UID and primary GID.
The installer accepts `ANAS_RUNTIME_SERVICE_USER` for an existing dedicated
account; the default root installation is unchanged. The enrolled identity can
only invoke runtime actions for registered workspaces it owns and query its own
runtime results. Incus, sync and confirmation actions remain root-only. Gopeed
containers never mount the hostd socket. Upgrades preserve enrollment and refuse
implicit migration of nonempty console state.

## Startup and continuous space protection

Root-owned `workspaces[].runtime_file_access_root` registers exactly `<workspace>/userdata`; the removed configuration field is rejected. `anas-hostd --runtime-write-profile` prints a reviewable drop-in without installing or reloading anything. The current backend does not modify user files, so both workspace and userdata are bound read-only, with no ReadWritePaths entry. Host-network writes do not require writable userdata.

Start checks actual quota, shared pools and space before starting a waiting
PID 1. hostd binds the kernel PID/UID, frozen generation/digest, veth and rules
before releasing it. Failed release stops only that instance through anasd.
Only root can release/revoke; the service identity can read status. FD-relative
socket paths support long workspace names.

The fence reads real free space every 100 milliseconds. Low or unknown space
pauses payload processes in its own PID namespace; recovery resumes them under
the same startup proof. Normal shutdown allows a bounded graceful engine exit.
No tasks or files are deleted. This sampled low-water protection is not a hard
physical-space reservation; filesystem quotas remain kernel-enforced.

The two-second renewal, ten-second expiry and per-user minute inspections were removed. Start, policy changes and recovery verify actual limits. Stable requests reuse the verified generation without calling anasd/Docker; a real proxy connection failure invalidates it, so the next request reconciles an uncertain outcome. Current session/admission and response accounting remain mandatory.

After Acquire, each authorized proxy request reads its own fence socket for low-space diagnostics and refusal. This read authenticates the fixed service UID, not a host PID, and cannot establish startup authority. Only hostd's exact PID/UID-bound release grants that authority. Low space does not cause repeated full host checks.

Durably committed stop work wakes the existing worker. Confirmed stops cause no further work; only failures retry with backoff. Idle work is read only after the quiet deadline and with no live response; busy/unknown work waits another configured idle window. Unknown seeding/extension work retains the instance. There is no five-second full scan or per-engine healthcheck process.

The native configuration API applies and reads back maxRunning and /downloads during a wake, preserving all other settings. Browser-managed setting writes remain denied. This configuration wiring does not alter the native API; the later pinned BT permission patch is documented below. PID 1 listener cancellation and orphan reaping are event-triggered; the 100ms space sample remains.

anasd only cleans eligible completed guard history hourly using the existing store, retaining at least one hour. It observes no instances and creates no checks. Ordinary inspect does not write admitted/observed action audits; actual changes and exceptions remain audited. Existing security audit, unknown, compensation-pending and ordinary jobs are not removed.

After reducing concurrency from two to one, unfinished HTTP tasks remain paused on restart. On explicit continuation the last selected task may take priority. The other task waits while one slot is occupied. See [the restore check](../dev-docs/plans/gopeed-module.md#7238-降低并发后的重启与恢复).

## Historical validation notes

The sections below record separate development builds. Pre-provisioning, previous patches and old limitations apply only to those builds. Current deployments use the first-access rules above. See the [implementation plan](../dev-docs/plans/gopeed-module.md) for acceptance results.

## Actual Docker/Compose and pinned-engine subset (2026-11-08)

Real Docker execution confirms that CHOWN/DAC_OVERRIDE/FOWNER suffice for the current application preparation task. It also exposed a startup defect: an RW configuration bind still executed the payload. The file-access guard now requires an exact configuration RO mountpoint before exec; RW, broader-parent and nested-overlay cases fail, and tests verify that no payload file was created.

Actual Core/Compose preparation, create/start and repeated preparation pass with an explicitly synthetic identity, not a real AD/SMB installation. The API test build of fixed commit a5cd53f94c18ac65add684b1113fa5f0b47cc4da plus the current listener patch completes real HTTP download, personal UID/GID/0600 checks, same-task stop/restart and socket recreation. A distinct controller UID can connect; a third UID and an invalid API token are rejected. Its UI is an explicit placeholder, not the production Flutter UI. Fixture root directly releases the guard, so hostd network/quota admission is not established. HTTPS/BT, OIDC, shared purposes and backup recovery remain unaccepted.

The repeatable entry is test-env/fixtures/file-access-install/run_vm.py, using explicit verified assets and an exclusively new output directory. It creates only a no-NIC/no-share VM; optional --gopeed-binary enables actual-engine tests. Commands, source/binary hashes, initial failure and final results are recorded in shared plan section 10 and Module plan section 27.

### Downloads using actual Provider identity

While the same newly created offline AD/member remains active, actual Provider ensure results supply Gopeed's identity, supplementary groups, purpose object and ACL observation unchanged. Ordinary and apostrophe accounts use their respective real Winbind UIDs. Three-capability preparation, file verification, HTTP download, task/file retention across restart and cross-UID sockets have all run. The ordinary account reads the same downloaded bytes through SMB. The fixture neither changes the prepared directory owner nor replaces apostrophes with underscores.

The earlier subset used a root-only test handoff and fixture guard release. The apostrophe SMB failure recorded in shared section 12/Module section 29 was subsequently fixed by the native-session implementation; its original failing baseline remains. Actual Provider-to-Gopeed/SMB same-file access now passes, but cannot be combined with a separate admission test to claim complete production login acceptance. See the following section and Module plan section 34.

## Actual Core/job-queue/hostd startup admission (2026-11-09)

The isolated driver accepts --gopeed-admission with an explicit fixed --gopeed-binary. This new case never directly releases the root guard. Non-root Core loads current v5 file/limit declarations and uses the existing HostActionService, job journal/lease and actual anas-hostd. The backend verifies root enrollment, protected receipts, actual IDs/groups/mounts/PID, shared pools, veth rules and space before releasing the engine. Shaping remains a Gopeed capability, not a prerequisite of generic file access.

Every failed return after a startup attempt now stops the original daemon-observed container ID and reads back the same ID with PID zero and an exited/created state. It does not follow a mutable Compose service name or artifact. Uncertain start, failed release, post-release grant withdrawal and final audit failure all use this compensation. A successful stop command alone is insufficient; unconfirmed exit returns outcome_unknown without publishing a usable route. User files and other services are not deleted. An absent Docker Health field means health=none without dropping identity/configuration checks.

A shared HTB child's one-byte-per-second borrowing rate previously used a fixed 16 KiB burst, which actual tc rejected as burst out of range. Burst/cburst are now independently bounded by one second of their respective rate/ceiling and at most 16 KiB. Neither global/personal ceilings nor borrowing rates change, and no fair-share guarantee is introduced. Hostd failure output contains only fixed stage names, never requests, directory identities, paths, credentials or raw upstream errors.

The actual subset downloads 151552 bytes and preserves the same task/file across stop/start, with file ownership 20001:20000/mode0600 and controller UID1000. Missing pools prevent startup. Administrator pool replacement while running is refused and the original ready proof remains valid. Low space and unsupported positive quotas fail before start. Grant withdrawal and final audit failure are injected after real release, confirming engine exit while Provider/controller/HTTP-source IDs and StartedAt remain unchanged and running.

Scope remains bounded: personnel are synthetic with the production DirectoryPreparer. Test PID1 provides a real Accept=yes fd and kernel credentials, not the formal systemd unit/sandbox. The case does not cover the public service-token API, OIDC/Flutter UI, multiuser budgets, ongoing directory-event revocation, BT/seeding, saturated steady-state throughput, positive hard quotas or full restore. Prior actual AD/SMB download tests remain separate evidence, not complete GPD acceptance. Inputs, failures and final results are in [plan section 34](../dev-docs/plans/gopeed-module.md).

### Native systemd template verification

A native x86 KVM guest has exercised the original packaged hostd service template and the production-generated read-only file profile. A pre-start probe under the same service restrictions verifies EROFS for workspace writes, hidden unregistered Home content and effective NoNewPrivileges. Actual Core, queued jobs and hostd then complete download/restart and late authorization/audit failure shutdown, without relaxing the template or skipping the configuration hash.

This does not exercise the public installer download/install workflow, actual anasd HTTP service, or complete Gopeed gateway/IAM/UI. Personnel are synthetic and the fixed engine is an API test build. Keep this evidence separate from the real OIDC/Unix proxy contract tests, whose runtime is a test double; together they do not establish a complete production deployment. Results, initial failures and limits are in [plan section 35](../dev-docs/plans/gopeed-module.md).

## Root management and the non-root file controller

anasd TLS private keys remain root-owned 0600. Managed-instance calls no longer equate the manager UID with the application controller UID. Root management reads only existing private runtime projections in a registered workspace, matches ControllerUID to the actual workspace owner, and locks the existing lifecycle file. Object identity, owner, private 0700 parents and single-link 0600 files must match; missing state is not recreated. Authorized non-root workspace preparation and actual Samba engine identities remain unchanged. General securefs rules are not relaxed.

Host service configuration permits the existing runtime.instances.control permission with exact registered workspace/Module matching. It does not permit pool preparation, container creation or arbitrary commands. The actual HTTP combination and remaining acceptance boundaries are recorded in plan section 36; source support is not full IAM/UI or product acceptance.

Runtime configuration uses the existing secure read-only opener while retaining private-mode, current-owner and single-link checks. It no longer requests write access to an immutable configuration mount. Startup diagnostics report only fixed stages such as configuration, trust, file bindings, authentication and lifecycle, never arguments, paths, tokens or raw errors.


## Native IAM and official UI joint verification

RP-initiated logout invalidates the local session first, then returns a standard OIDC end-session URL containing only client_id, the registered callback and a one-time state. No ID/access token is exposed in that URL. Pinned LLNG 2.23.4 displays its native confirmation without an id_token_hint; configuring LogoutBypassConfirm does not imply a direct return. The browser completes that form, and the application callback still verifies its original browser binding and state. Tokens are not disclosed and provider checks are not disabled to skip confirmation. Ordinary logout retains background engines.

GPD-T-010 combines actual LLNG 2.23.4 Demo authentication, the official Gopeed 1.9.3 UI, and real anasd/Core/systemd hostd. UI files are recovered from the checksum-verified pinned official release and embedded in the matching source commit's Unix-socket engine. The browser checks delivered asset hashes and submits downloads through the genuine Flutter form. This is not an API placeholder page, nor evidence that the complete Flutter stage in the product Dockerfile was rebuilt in this run.

Execution is restricted to a new KVM guest on ln. Importing the nine-layer image has its own finite setup deadline; normal managed-operation deadlines remain unchanged. The effective native nginx configuration must listen on the fixture's registered port, discovery must exactly match the issuer, and LLNG back-channel TLS uses a read-only CA file. The browser uses only this round's loopback forwards and certificate SPKI and blocks outside resources. Failure diagnostics omit codes, cookies and JWTs; native access logs stay in private evidence rather than normal test output.

People and file identities remain explicit test data, not a real AD or the complete ANAS LLNG Module image; Casdoor is not covered. This subset does not establish every official UI feature, directory events, sharing, hard quotas or recovery. The [implementation plan section 38](../dev-docs/plans/gopeed-module.md) records interruption recovery, failures, final outcomes and protection of ln's existing resources.


### Account menu and session expiry

The official Flutter UI is still built unmodified. For the caller's authorized `GET /` index only, the gateway inserts one same-origin script tag, `/_anas/shell.js`, before `</head>`. That request asks the engine for a complete identity-encoded index without conditional or Range headers. If the tag cannot be inserted (compressed, not HTML, over 1 MiB, or no `</head>`), the gateway returns 503 instead of serving a UI without sign-out, and does not treat this as an engine fault. Other Flutter assets, API and file responses are not rewritten.

The authorization layer serves `/_anas/shell.js` to any live session, including one awaiting recovery; the recovery and seeding pages load it too. It shows an Account menu at the top centre: open Gopeed, seeding controls and sign out. Sign-out reads the caller's CSRF token, then uses the existing `POST /oidc/logout` and IAM end-session flow; a failure only asks the user to retry. Menu language follows the page or browser language (English, simplified/traditional Chinese).

Inside the official UI, the script observes same-origin XHR/fetch. A 401 moves the whole page to `/oidc/login`, so the upstream UI does not switch to the username/password page that ANAS disables. A 403 carrying `X-ANAS-Download-State: resume_required` moves to `/_anas/recovery`; the authorization layer sets that header only when the caller's session is valid but explicit recovery is still required. An unauthenticated top-level page load (GET with `Sec-Fetch-Mode: navigate`) also redirects to sign-in; other unauthenticated requests stay 401. The script does not poll, stores no credential, selects no user and accepts no external return URL. Only a fixed browser stub page has exercised it; layout inside the official Flutter UI and LLNG sign-out still need real-host acceptance.

### Status pages, cold start and refusal notices

A top-level page load (`Sec-Fetch-Mode: navigate`, or without that header a GET whose `Accept` includes `text/html`) receives a localized page (English, simplified/traditional Chinese) for known outcomes. API, asset and file requests keep their plain-text bodies, and all carry `X-ANAS-Download-State` (`capacity_full`, `space_low`, `unavailable`, `managed_setting`, `target_denied`, `resume_required`). Pages and headers describe only the caller's own state, never identities, paths, other users or backend diagnostics.

| Case | Page |
| --- | --- |
| IAM sign-in succeeded but no download service is provisioned (callback 403) | Explains it and offers "Use another account" (`/oidc/login?reauth=1`); no session is created |
| Callback parameters, binding cookie or token exchange fail (401) | Sign-in not completed, with a sign-in link |
| IAM sign-out callback succeeds | Signed out; background downloads and seeding continue; sign-in link |
| Capacity full, low space, service unavailable (503) | Reason and a retry link; files and tasks are kept |

`/_anas/status.css` is public static styling (same as the recovery page) so status pages render without a session. On a cold start, a page load of `GET /` whose engine is not currently verified (`Lifecycle.Ready`, an in-memory flag read without locking, waking or probing) immediately returns a 202 starting page. Its script `/_anas/status.js` (session required) sends one same-origin `POST /_anas/wake`; the gateway runs the normal `Acquire` and host checks, returns 204, and the page reloads `/`. Wake failures show the reason from the state header; 401 and pending recovery go to sign-in and the recovery page. There is no polling or automatic retry.

The official settings page saves theme, language and similar options by sending the whole engine config with `PUT /api/v1/config`. ANAS still refuses that write, but the account script now explains that the setting is managed and was not saved. A refused save directory shows the allowed roots and the 8-level folder rule; capacity, space and unavailable states are explained too. The same notice is not repeated within 30 seconds, hides after 12 seconds and can be closed. The seeding page separates pending recovery (`resume_required` or a pending stop) from an expired session and shows other 403s as failed operations. The recovery page hides its seeding link until access is ready, so the link no longer leads back to recovery.

### Real-directory and same-authority file identity test

An optional fresh-guest fixture combines a disposable Samba AD, member Winbind, the current Samba file CLI, native LLNG with current directory plugins and the official UI. LLNG obtains the actual directory anchor. Core consumes the same authority's real numeric identities, groups and directory objects rather than relabeling a synthetic identity as a directory result.

Group removal and account disablement run only as fixed guest-local test operations. Actual DSDB audit records are normalized by existing event code and consumed by the native LLNG watcher; signed notifications then stop the affected instance through the existing anasd/hostd path. The test adds no remote management endpoint, fabricated logout token or authorization bypass. Fixed base images plus current components do not establish full Provider release-image, formal enrollment or recovery acceptance. Plan section 39 retains the initial failures; section 40 records the final actual run, fixes and boundaries. Code or build success alone is not installed acceptance.

## Acceptance boundary for actual directory events

The AD/IAM/UI installation case does not substitute ordinary browser logout for policy revocation. With the logged-out person's background instance still running, it modifies admission membership through the actual DC's LDAPS endpoint. It observes native DSDB audit normalization, LLNG's durable event cursor and pending retry count, then uses current anasd to verify that the exact instance stopped. The other person's generation and both original files must remain unchanged. The test neither calls the application revocation endpoint directly nor fabricates notification tokens.

The directory management client belongs only to the fresh isolated domain. It strictly checks the CA, peer name and CRL, separately from the file Provider's read-only identity lookup. Successful subsets, failures, host protection and artifact scope are recorded in [plan section 40](../dev-docs/plans/gopeed-module.md). The combination has passed actual group-removal and account-disablement checks in a fresh isolated guest. It does not establish complete Provider-image, directory-recovery or public-share acceptance.

## Readmission and delayed notification retries

Restoring directory membership or enabling an account does not clear Gopeed's durable resume requirement. Authentication must be newer than the revocation boundary, followed by an explicit same-origin, CSRF-validated /_anas/resume request. That operation clears only an unchanged, confirmed-stopped latch and starts neither an instance nor a task. A subsequent authorized request wakes the original instance.

Policy delivery retries retain the captured cutoff rather than using a fresh signature's iat/jti as a new stop boundary. When actual new authorization is later than that cutoff, a delayed notice still invalidates old sessions but must not block the new session or stop its authorized work. Ordinary notices remain scoped to the original sid; subject-wide directory policy is separate. Explicit resume and native watcher retry have been exercised in a disposable AD/LLNG guest. The original tasks were completed HTTP downloads, and resume used an explicit managed API request. Exact results and limits are in [plan section 41](../dev-docs/plans/gopeed-module.md). It does not establish all directory-recovery cases, official-UI recovery controls or release-image acceptance.

## Visible recovery after policy revocation

After readmission and a new OIDC authentication, an outstanding recovery requirement makes the authorization layer serve a confirmation page at the application root. It neither loads the engine nor modifies official Flutter assets. The fixed /_anas/recovery route and its JavaScript/CSS require a valid session. The page supports English and simplified/traditional Chinese by explicit selection or browser language; other controller diagnostics and upstream language behavior remain independent.

The button uses the existing same-origin, CSRF-protected /_anas/resume action. A pending stop cannot be confirmed away; service failures or a new revocation do not show success. After success, only an explicit Open Gopeed link is revealed. No automatic navigation or wake occurs. The pinned engine restores unfinished tasks as paused, allowing deliberate continuation after entry; manual pauses are not changed by readmission. Existing state, task identities and file objects remain authoritative.

The page discloses no anchor, backend credential or selectable path and accepts no external return target. HTML/JavaScript/CSS are no-store; restrictive script, frame, form and base policies protect the page. Status checks happen only on load or explicit interaction, not a background permission scan. Source/browser/native evidence and limits are recorded in [plan section 42](../dev-docs/plans/gopeed-module.md).

Two actual AD users have exercised the page's confirmation/open controls in the same fresh native guest. Independent management observations confirm no startup during page access or confirmation. The unfinished-HTTP test checks the same task ID/inode, a nonzero Range and the final complete 2 MiB content, while another manually paused task retains its bytes. Section 42 records the exact scope and remaining work; this does not establish BT or every recovery case.

## Fixed BT recovery verification boundary

A controlled BT recovery case reuses actual directory identities, login and current instance admission, without adding a product BT proxy or task replica. The source exists only in a fresh isolated guest and offers two fixed private torrents. Handshakes, magnet metadata and actual pieces use BT messages, not webseed/HTTP payload completion. Content is generated for the test and no public peers are contacted.

Recovery requires the original task ID and file object, actual completed pieces and independent peer records. The pinned BT storage uses .part while incomplete, then promotes the same inode after completion; the test retains this native lifecycle rather than rewriting filenames; the permission patch only removes the two active chmod calls below. Preallocated length or a task status is not completion evidence. A manually paused task must remain inactive until its unchanged bytes have been independently checked, then require a separate authenticated continue action. The fixed entry is --bt-recovery; [plan section 43](../dev-docs/plans/gopeed-module.md) records exact executions and outcomes. This does not establish public-swarm interoperability, ongoing seeding, steady-state throughput, multi-file/disk-exhaustion recovery or complete release acceptance.

### Pinned BT storage permission patch

The fixed anacrolix storage used by Gopeed 1.9.3 originally chmods a promoted part file to 0444 and retries permission-denied writes after chmod to 0644. 0002-preserve-bt-file-permissions.patch removes those two active permission changes, preserving existing file mode/ACL mask. Piece hashes, part-file lifecycle and data format are unchanged. The current personal instance's 0077 creation policy keeps both part and final files at 0600; a denied write no longer triggers permission repair. Public purposes are not delivered, and this patch does not establish every public default-ACL or external-edit/seeding interaction.

The engine build verifies the exact dependency version and SHA-256 of go.mod and both edited source files, then copies the dependency into an isolated build tree for zero-fuzz patching. Shared Go caches remain untouched. The patch tool is build-only and is not present in the final scratch runtime image. Plan section 43 records actual storage API counterexamples and native results; the full Flutter/Docker release pipeline requires separate acceptance.

The bounded recovery combination has passed actual torrent and magnet payload transfer, directory revocation/readmission, visible confirmation and original-task recovery. Each file initially has pieces 0/1 (256 KiB each); continuation fetches only the six missing pieces. The same new connection announces retained pieces through bitfield or HAVE before requesting missing data. Late completion announcements, combining different connections or downloading retained pieces again do not establish this witness. The manually paused task retains its bytes until a separate explicit continuation; both original final-file objects remain owner-only 0600.

Section 43 records results, unchanged-cache evidence and earlier failures. The native r3 execution and the later read-only evidence replay remain distinct; reinterpreting a log is not another installed run. Public interoperability, ongoing seeding, public ACLs and the complete release-image pipeline still require separate acceptance.

## Explicit stop for a completed BT task

The fixed engine originally excludes done tasks from its pause API even when they still upload. 0003-explicit-completed-seed-stop.patch allows an explicit filtered Pause to close the exact completed BT upload and persist its flag, retaining done status, task ID and original file. Completed HTTP tasks and other tasks are not stopped; close/save failures do not report success. Ordinary process shutdown still retains the seed intention. Logout and idle stopping are not substitutes for a user's decision to stop seeding.

Idle observations use the native uploading flag, not instantaneous speed, peer presence or the word done. After explicit stop, every existing idle condition must still hold before stopping the instance. [Plan section 44](../dev-docs/plans/gopeed-module.md) records bounded native evidence, limits and artifacts. Arbitrary configuration writes remain denied; official Flutter controls for selecting personal seeding policy or stopping a completed seed are not claimed as accepted.

### Explicit completed-seed stop and persistence failures

The pinned patch separates a selected completed BT task's manual Pause from ordinary process shutdown. Success requires closing its original uploading worker and saving the stopped intention. A persistence failure returns an error and retains conservative seeding state rather than declaring idle or deleting completed data. The asynchronous upload-end callback also checks its durable write and restores the previous seeding state on failure, rather than publishing idle after a failed explicit stop. Selecting one task must not close another uploader in the same instance; process shutdown retains the existing intention. Dedicated fixed-source cases cover close/storage failures and concurrent selection. [Plan section 44](../dev-docs/plans/gopeed-module.md) separately records the actual request-free idle interval, post-logout uploads and real shutdown; unit results do not establish installed acceptance.

### Seeding decisions after reopening the native task store

GPD-T-018 uses a separate small guest to distinguish normal process restart, which retains seed intent and must resume verified peer upload, from an explicit pause of the original completed task, which must remain stopped after reopening the same Bolt store. It checks the original task ID/progress, file inode, owner-only 0600 mode and contents. No replacement task or file deletion substitutes for stopping uploads.

This case runs the fixed patched engine with synthetic UIDs, not AD/IAM/Core/hostd. It supplements rather than replaces the complete GPD-T-017 path. Functional success, host-baseline differences and the corrected artifact are recorded separately in [plan section 45](../dev-docs/plans/gopeed-module.md). Public swarms, sustained upload limits, official Flutter seeding-policy/stop controls and complete release acceptance remain independent requirements.

### Current patch across the identity and idle path

GPD-T-017 now passes in a fresh 2048 MiB ln guest after the user's cleanup, using the corrected engine and newly built management/controller components. Real AD/Winbind, native LLNG, the official UI and actual Core/systemd hostd run together. After ordinary logout, 65 seconds without browser requests or upload recipients must retain the seeding instance while the completed-HTTP control actually exits. The bounded peer then verifies real uploaded bytes. An explicitly authenticated Pause stops the upload, after which the existing idle worker reclaims the instance, preserving the original task, inode, actual owner and 0600 mode.

The fixture explicitly selects seedKeep and its test administrator restarts only the exact gateway to set the observation idle window. This is not production plan/apply or a user-policy page. The browser calls the existing authenticated API to stop the seed; no official Flutter stop control is claimed. [Plan section 46](../dev-docs/plans/gopeed-module.md) records current artifacts, uploaded bytes, strict host baselines and independent cleanup. This closes the current 0003 full-path evidence gap, not personal settings, steady-state limits, all Provider/release images or complete recovery acceptance.

## Personal seeding control boundary

The shared gateway serves an ANAS page and fixed same-origin assets at `/_anas/seeding`, using the existing Gopeed IAM client. A second user application-catalog entry and the recovery page link to that fixed route. It neither changes official Flutter scripts nor injects engine credentials. Initial loading shows explanatory, inactive controls and does not call an engine. Only explicit loading passes through current identity/recovery admission, capacity and actual enforcement. No polling timer, automatic wake or duplicate configuration store is added.

| Endpoint | Method and boundary |
| --- | --- |
| `/_anas/seeding/state` | GET; reads this person's native settings and completed BT tasks; projects only keep/ratio/seconds and task id/name/uploading, not other configuration secrets |
| `/_anas/seeding/settings` | PUT; strict three-field JSON, exact Origin and session CSRF; non-continuous mode requires a positive stop condition and rejects path/concurrency/quota/identity fields |
| `/_anas/seeding/stop` | POST; exact task_id only; verifies a completed BT task in the current person's fixed engine, then calls its existing Pause and reads back; never deletes or invokes a host stop |

Unknown/duplicate/null/case-alias fields, non-finite ratios, invalid integers, extra identities and query selectors are rejected before Acquire. The browser cannot select an authority or backend. Mutations and observations retain the original lease/session cancellation boundary; a late result after revocation cannot publish success. Task names use textContent; fixed templates contain no user content and retain CSP, no-framing and no-store protections.

The client shares a per-instance configuration lock with administrator Prepare. It reads the complete current native configuration, changes only protocolConfig.bt seedKeep/seedRatio/seedTime, writes it and compares every field semantically on readback. Arbitrary config writes remain denied. Zero disables one condition; non-continuous mode requires a positive condition and stops when either enabled condition is reached. Continuous mode ignores both. The pinned BT worker reads settings at initialization, so saving affects its next initialization, not an already-running worker, and never resumes a paused task. Existing uploads require an individual confirmed stop, preserving done/task/file state.

### Pinned native configuration publication patch

0004-persist-configuration-before-publication.patch corrects a reproduced failure order: original PutConfig replaced the in-memory pointer before Storage.Put, so a failed durable write exposed new settings. Publication now follows a successful durable write. A read/write lock coordinates runtime config readers and writers, and GetConfig returns the published snapshot. Existing path/concurrency/proxy readers use that synchronized access. No database, migration or config replica is added; official UI bytes and the existing 0001–0003 boundaries remain unchanged.

[Plan section 47](../dev-docs/plans/gopeed-module.md) records the failing-before/passing-after production-package test, concurrent access and actual Bolt reopen. These are not proof of all plugin or disk-failure combinations; native guest and browser results must be recorded separately. The ANAS page has three languages and the application entry has eight-language display metadata, not a rebuilt complete Flutter translation or release image.

### Current native acceptance of the visible controls

A new ln native guest passes GPD-T-019 together with the existing seeding/idle path. After two real directory users authenticate through native LLNG and complete HTTP tasks through the unchanged official UI, visible controls on the person's ANAS page save a five-second condition. A new magnet task actually completes and ends uploading naturally. The user then selects continuous seeding rather than receiving a pre-enabled fixture setting. The other person's complete configuration is unchanged; bad CSRF, added administrator fields and arbitrary native config writes return 403/400/403.

After a new login, changing future defaults leaves the active worker uploading. Selecting the exact task's stop button and confirming ends actual uploads; the existing idle worker later stops the instance. Original task IDs and both files' inodes, owners, 0600 permissions and contents remain. The independent peer validates 99 uploaded blocks rather than relying on speed counters. That round verifies saving and reading a ratio of 2.5; the later ratio-threshold and restart run is described below. Precisely selected BT tasks use the person's authenticated public API, not all Flutter BT controls. [Plan section 47](../dev-docs/plans/gopeed-module.md) separately records fixed-source persistence/concurrency/Bolt tests, this real browser run and host protection.

### Upload ratio and actual restart verification

The ratio is a native BT worker stop condition, not an exact byte-level upload quota. The single-file probe fixes its denominator at the 2 MiB resource size, disables the time condition and verifies payload bytes at an independent receiver. Periodic native checks and in-flight blocks can overshoot the threshold; this is separate from host bandwidth or storage limits. Selected multi-file downloads and public swarms require separate verification.

GPD-T-020 extends the real personal-controls scenario by restarting the original container and reading the same native configuration store. Its third fixed torrent is created through a test-only private API, not Flutter task controls. A receiver-wide 256 KiB allowance first keeps upload below the threshold, then is released to at least 512 KiB to establish natural ratio-0.25 stopping without Pause, DELETE or process termination. Another close/reopen must retain the same task, complete configuration semantics and original file objects/actual owners/0600 modes. Task replicas or config-file rewrites cannot substitute for persistence. [Plan section 48](../dev-docs/plans/gopeed-module.md) records execution and host protection separately; source counterexamples alone are not installed acceptance.

### Normal shutdown versus guard failure

engine-guard marks a normal stop only on a trusted PID 1 termination signal. runtimeguard sends TERM to its original child and retains the existing five-second grace period; only a confirmed successful Wait establishes normal exit. Payload/persistence failure, deadline expiry, signal failure or socket-monitor failure cannot be hidden as a normal stop. Paused unauthorized or space-blocked writes are not resumed for shutdown. The first cancellation cause remains authoritative, and namespace descendant cleanup is unchanged.

This corrects the classification of an already confirmed successful child exit as context canceled. It adds no IPC release authority. Plan section 48 distinguishes the failing source counterexample, race cases and actual managed restart results; absence of confirmed process exit cannot establish graceful shutdown.

### Current ratio and restart evidence

GPD-T-020 now passes in the same real-directory/IAM/personal-control-page and managed-startup path. After selecting keep=false, ratio=0.25 and seconds=0 in the page, reopening the original container reads the same preferences. A bounded single-file 2 MiB task keeps uploading at 262144 bytes (0.125), then stops naturally after releasing the receiver gate. The peer and native counter both record 573440 bytes (0.2734375), without Pause or engine shutdown imitating the condition. Small overshoot is consistent with periodic checking, not a precise hard byte limit.

After the second reopen of the original task store, the complete configuration, ratio task ID and completed state remain; stopped tasks do not resume uploads. Original file inodes, actual owners, 0600 mode and contents are unchanged. Both managed stops require actual PID=0 and exit=0. Intentional termination remains distinct from an earlier guard failure, without extending the existing five-second grace or releasing a safely paused payload. [Plan section 48](../dev-docs/plans/gopeed-module.md) records earlier failures, actual inputs and host protection. The exact ratio task uses a private test API while preferences use visible page controls; this is not all Flutter task controls, multifile/public swarms, steady-state rate limits or complete recovery acceptance.

## Measurement boundary for multi-user steady-state bandwidth (historical)

GPD-T-021 and the fixed `--bandwidth` installation case use a separate unthrottled HTTP/TCP BT source. Two engines still start through existing Samba identity, Core/systemd hostd and frozen runtime limits. Fixed test capacities are not product defaults. IFB counters include protocol traffic; browser serving is measured separately as actually received, validated response-body bytes. Neither is a physical-interface total-bandwidth claim.

After a three-second warm-up, monotonic twenty-second samples read actual HTB parent and personal-child byte deltas. The same source must first demonstrate at least four times the configured global capacity on the unshaped path. Missing/reset counters, ambiguous classes, short windows, completed tasks or changed process generations cannot pass. The frozen upper bound is 108% of configured rate times actual duration plus 32,768 bytes of finite credit, with a 70% saturation floor for the global window. This is not a new fairness or minimum-bandwidth promise. Unlike behavioral tests, the source does not wait 100 ms per block; corrupt, duplicate and unsolicited blocks do not count as uploads.

An independent browser uses two native login sessions, each with parallel normal and Range reads, to verify payloads and shared personal/global response budgets during an overlapping BT upload window. It receives no native API credentials. Managed restart retains the same instance and data; temporary tc repairs cannot substitute for production startup proofs. [Plan section 49](../dev-docs/plans/gopeed-module.md) records actual results, failures and strict ln host baselines. A TCP subset is not UDP/uTP, public-swarm, all policy-update or release acceptance.


File-serving measurements use the actual original task route `/fs/tasks/<task_id>/<filename>`. The current session must first read its own task; a foreign Range probe must reference the other existing task. Failure on a nonexistent `/fs/<filename>` route establishes neither isolation nor file-serving throughput. Failure diagnostics contain only fixed stages, response statuses, byte and protocol counters. Seed-supply preconditions are observed while the engines are live, not inferred from sockets after test teardown.

### BT completion requires native verification and storage commit

The fixed `0005-verified-bt-completion.patch` tightens production `Fetcher.isDone`: receiving all payload bytes is not completion. Native pieces covering each selected file must be verified, committed and outside hashing/marking queues. Normal torrent-storage `.part` promotion remains intact; chmod, copied files or polling the final filename do not replace that mechanism. The destination remains the original Provider-authorized purpose path.

An identical fixed-package counterexample blocks the last native `MarkComplete`. The original reports completion before part-file promotion; the patched version refuses until release, after which final file contents and completion agree. [Plan section 49](../dev-docs/plans/gopeed-module.md) records GPD-T-022's repeatable runner, exact source, original failure and race checks. This does not establish every v2/multifile/storage-failure case or replace installed-engine acceptance.

### Two-user bandwidth and response-body result (historical)

The fixed fresh guest passes HTTP/TCP BT download, seed upload, upload after only the affected managed engine restarts, and an overlapping window of four authenticated ordinary/Range file responses with BT upload. Kernel counts include protocol traffic; response bodies count received, byte-verified payload. The test's 8% finite-window allowance and 32 KiB credit are not instantaneous hard limits or guaranteed fairness. [Plan section 49](../dev-docs/plans/gopeed-module.md) records original parent/child JSON, oversupply and independent calculations. Test rates are not product capacity defaults.

After an administrator restarts the original engine, the gateway rejects the first read using its stale generation and invalidates that cached state. A subsequent explicit read revalidates. The browser test retries only that GET once on 503, retaining the failure; it never replays writes or retries 401/403. This run observes 503 then 200. Range access to both actual foreign tasks is denied, and every ordinary/Range stream separately verifies 200/206 status, offsets and real payload rather than relying on response headers.

The test peer also gains a counterexample for restoring pending requests after a non-fast BT choke; retransmitted requests do not count as uploaded bytes. An earlier installed supply stall lacks a definite cause, so neither one passing run nor this separate counterexample establishes that every stall is resolved. HTTPS/uTP/IPv6, public swarms, multifile behavior, all policy combinations, backend failures and complete release acceptance remain separate.

### Admission and repair when network limits are unavailable (historical)

Startup must verify the actual shared HTB parent/children, prevent direct unclassified traffic in a bounded pool, and check interface ownership. Missing or changed kernel rules cannot degrade into unlimited admission. Administrator `runtime.limits.prepare` uses the existing job queue and hostd, requires every registered writer in the shared pool to be stopped, and rejects foreign IFB ownership, stale generation or stale policy digests. Recovery still uses managed startup, not a user repair endpoint or arbitrary tc execution.

GPD-T-023 injects exact stopped-pool faults in a fresh guest and independently checks refusal, queued recovery and preservation of the original containers/tasks/files. [Plan section 50](../dev-docs/plans/gopeed-module.md) records results. This is not continuous detection of externally deleted rules or complete plan/apply policy-update acceptance; no new watchdog or test-side rule repair substitutes for the product action.

### Rebuilding registered HTB pools while writers are stopped (historical)

The current kernel's HTB root does not implement in-place change; replacing the same handle may enter that path. Administrator preparation now validates both owned IFBs and their existing roots before removing the exact `htb/1:` and recreating the frozen policy. Every registered writer must be stopped under the existing lifecycle lock. Foreign root types/handles or ambiguous observations are rejected; owning an IFB does not authorize overwriting an arbitrary foreign queue. Each write retains the scope check, followed by exact policy readback. Failure never releases an unlimited engine.

Normal startup's AttachNetwork does not rebuild shared roots. This adds no background polling or immediate detection of externally removed live rules. [Plan section 50](../dev-docs/plans/gopeed-module.md) separates the native counterexample, administrator-queue recovery and host-protection results.

GPD-T-023 now passes its bounded installed combination in a fresh guest on nans.lan: real AD/LLNG/official UI, the original administrator job queue and systemd hostd. All five faults refuse startup; queued preparation restores the pool; stale requests and live-pool rebuilding are rejected while original tasks/files remain. All ten host baselines and independent cleanup pass; see [plan sections 50.14–50.15](../dev-docs/plans/gopeed-module.md). This is not continuous detection of external live-rule damage or administrator plan/apply policy updates. No new polling daemon or weaker identity/ownership check follows from this result.

### Boundary of changed-policy readmission tests (historical)

GPD-T-024 covers reduced/increased shared and personal limits, plus explicit personal zero under a finite shared pool. It substitutes fixed frozen-policy inputs representing an already published policy; subsequent stale-digest refusal, the original administrator prepare queue, kernel verification, managed start and actual two-user HTTP downloads use production paths. Input substitution is not CLI/Web plan/apply acceptance. Original tasks/files and the requirement to stop all shared-pool writers are checked separately. A real Hook-render test also proves that rate-only changes preserve stable bindings, file-purpose intent and Compose definitions.

This scope measures HTTP download under the new limits and reads back upload rules; it does not establish saturated BT upload under those policies or continuous monitoring of externally damaged live rules. [Plan section 52](../dev-docs/plans/gopeed-module.md) records execution and outstanding publication workflow.

The three fixed-policy combinations now functionally pass with independent recalculation of raw kernel snapshots: shared limits of 128, 384 and 192 KiB/s correspond to about 127.91, 383.15 and 192.03 KiB/s. Explicit personal zero remains constrained by the shared pool, and original tasks plus eight files are retained. A new Docker service unit drop-in on the host fails the strict overall baseline gate despite passing functionality and verified reclamation of the VM, keys, processes and ports. This is not complete environment acceptance. [Plan sections 52.3–52.4](../dev-docs/plans/gopeed-module.md) preserve the exact difference, evidence and outstanding real policy-publication workflow.

### Protecting active instances during real apply

CLI and Web continue using the same configuration transaction and deployment plan services. Existing `module_plans` metadata describes a conditional prerequisite: when an active managed Module's artifact changes, explicitly stop its registered instances first. The current deployment identity, registration-scope digest and instance count bind the confirmation. Planning does not inspect Docker or claim that processes have stopped.

Before automatic snapshots, stop Hooks or Compose teardown, apply revalidates each affected instance against its frozen predecessor: identity, configuration hash, actual state and an explicit PID of zero. Running, paused, restarting or unconfirmed instances block the update; `allow-risky` and snapshot requests do not bypass this check. An unchanged Module is not stopped for another Module's update. A whole-deployment snapshot also requires all managed writers to have been explicitly stopped.

This protects user work from implicit whole-Module recreation; it is not completed per-user selective policy activation. GPD-T-025 distinguishes real configuration commits/plan invalidation, public Apply refusal and original task/file preservation in a new guest. Passing the stopped-instance prerequisite does not establish successful candidate publication. [Plan section 53](../dev-docs/plans/gopeed-module.md) records execution scope and remaining work.

### Sealed inputs and limit preparation

Materialization seals private manifests and Module `.env` files as 0400. Hostd reads those artifacts with the exact sealed mode while requiring 0600 for mutable active state. Both paths still verify the exact owner, single link, named file object, size and safe path. Readability does not establish effective limits: do not make artifacts writable, broaden group/other access or omit enforcement evidence.

The existing preparation action accepts only a registered active deployment and obtains the lifecycle lock itself. It must not be nested inside an apply that already owns that lock. The staged verification therefore returns from apply, prepares the pool through the existing administrator queue, and only then permits on-demand service startup. Managed payloads must not start without confirmed limits. [Plan section 54](../dev-docs/plans/gopeed-module.md) separates bounded materialization/sealing/activation evidence from outstanding release-Module packaging, selective instance updates and automatic orchestration.

Limit actions validate deployment IDs and artifact references as bounded deployment selectors, accepting the uppercase T/Z in Core-generated UTC timestamp IDs. Module and instance IDs keep their existing lowercase rules. Separators, dot-directory references, control characters, whitespace and excessive lengths are rejected. The selector must still match registered active state; syntactic validity grants no authority.

Runtime admission queries the selected Provider for current identity, groups and directory evidence without persisting resource observations. Root anasd therefore cannot replace a non-root lifecycle owner’s 0600 record with a root-owned inode and block later apply. Administrative preparation still records its observations. Sources must remain below the approved root and the identity/object must match the protected binding; separating reads from writes does not remove authorization checks.

The bounded installed combination now passes two actual Core candidate generations and activations. The second uses CLI-stored global rates; old-deployment requests and startup against an unprepared pool are rejected, then administrator preparation permits original tasks and new HTTP downloads. Six files, Home ownership evidence and lifecycle resource records remain intact; the rate-only second publication does not restart the file Provider. The fixed test renderer is not release-Gopeed packaging or selective per-instance updates; see [plan sections 54.7–54.8](../dev-docs/plans/gopeed-module.md).

### Deployment input for the actual Hook

Gopeed explicitly consumes `ANAS_DEPLOYMENT_ID` through its manifest. Core binds this value to the candidate/active deployment; it is not an administrator-supplied setting. Real scope filtering must retain this input without exposing unrelated runner-owned fields. GPD-T-027 reads the actual Module declaration through Core scoping and separately uses the compiled production Hook for materialization/restoration. [Plan section 55](../dev-docs/plans/gopeed-module.md) records native outcomes and dependency boundaries. Startup metadata doubles do not establish full IAM/edge installation, formal-origin login or selective personal updates.

## Per-instance policy updates and retained runtimes

For a change to one person's effective policy, Core compares the formal Hook's instance commitments with actual service/network definitions, referenced configuration, file intent, shared limits and Provider provenance. Retention requires the same instance roster and independently unchanged evidence. The changed person must be explicitly stopped. Image/Hook, shared-limit, identity or Provider changes cannot be relabeled as a personal non-disruptive update; uncertain scope still fails or requires a complete stop.

Core freezes the retained instance's exact artifact and root-protected file-receipt origins in the v6 manifest; the Module cannot select an arbitrary older origin. Retained instances are not re-prepared, remounted or given rewritten configuration/receipts. Management requests still name the current active deployment. Hostd correlates the real PID, identity, original mount and instance/shared limit commitment, and an administrator updates only stopped instances' HTB child classes without rebuilding roots or changing live filters. A no-change apply retains all engines rather than restarting them to simulate success.

The isolation program keeps the complete private-network and host-endpoint denial set, but omits individual host-address rules already covered by a denied prefix. Recreating another container's link-local interface no longer invalidates an unchanged peer's rules. A new uncovered public host endpoint still requires exact preparation; it is not ignored. [Plan section 56](../dev-docs/plans/gopeed-module.md) records actual selective publication, continuous downloads, no-change apply and independent host protection. External IAM/edge metadata, complete release images, public-download creation permissions and complete backup/recovery remain separate acceptance work.

### Fresh generation observation before a cold wake

A stopped generation observed at controller startup may predate a later administrator start/stop cycle. A user-triggered cold wake inspects once before the existing managed start, using the current generation. An already-running engine is revalidated under the existing health and admission checks instead of being started again. Failed observations retain unknown capacity and refuse access; lost mutation replies are not blindly replayed. Verified steady requests and native API readiness waits do not repeatedly poll the host. See [plan section 57](../dev-docs/plans/gopeed-module.md) for the original counterexample, regressions and installed post-publication acceptance status.

### Real authentication and logout after publication

GPD-T-029 now exercises two real Gopeed Module/Hook Core publication generations, native LLNG authentication against the disposable AD, and official-UI downloads/authenticated file retrieval on the newly published application origin. It witnesses two token exchanges, one JWKS read and two accepted back-channel logout notifications. Direct IAM logout revokes the original application session without affecting the other user; application logout requires interactive IAM login again. Both engines remain Ready after ordinary logout, with original tasks and files retained. Fifteen guest checks, eight initial-browser checks, nine published-origin browser checks and independent host/cleanup verification pass; see [plan sections 57.5–57.6](../dev-docs/plans/gopeed-module.md). TLS transport and external Module declarations remain fixtures, not acceptance of formal Traefik/LLNG installers, complete image builds, directory-policy revocation or the Casdoor combination.

### Release proxy, database and IAM combination

GPD-T-031 now runs the original Traefik/PostgreSQL/LLNG Hooks, unmodified Compose files and exact release-image entrypoints in a new isolated guest. The original database provider creates an ordinary application role/database, and the LLNG entrypoint creates session tables and the PKCE registration declared by the actual Gopeed Hook. Two users authenticate against AD through the real proxy with strict CA/SNI verification; native RS256 signatures and identity claims are independently checked. After a confirmed stop/restart of the same LLNG container, the original database-backed session still authorizes with prompt=none while the database and proxy generations remain unchanged. Fixture fixes restore the DC return route and separate its single CA certificate from the combined trust bundle; production authentication, TLS checks and deadlines are unchanged. See [plan sections 59.5–59.6](../dev-docs/plans/gopeed-module.md) for independent source/artifact evidence, host protection and failed rounds. This HTTP protocol client and fixed lifecycle coordinator do not establish a complete Core install, Gopeed browser/download flow in the same stack, directory-event revocation or backup recovery. The earlier build round’s IPv6 baseline difference remains separately recorded.

### IAM binding and client-registration direction

The provider binding supplies the protocol, issuer/discovery and policy-revocation support. Gopeed declares its client ID, callbacks and back-channel method to IAM. Runtime configuration uses that same consumer-owned ID rather than requiring nonexistent provider client-ID or logout-method fields. OIDC, an HTTPS issuer, session-revoked support and Core registration validation remain mandatory. See [plan section 60](../dev-docs/plans/gopeed-module.md) for the original counterexample and installed Core-combination results.

### Original release components in one Core publication

GPD-T-032 r7 publishes two generations of four original Modules and release images through real Config/Plan/materialization/sealing/Apply in one isolated guest. The original resource Provider prepares the database; actual Traefik terminates application/IAM TLS and routes requests; the native LLNG entrypoint registers the actual Gopeed declaration. Both users download through the official UI and retrieve authenticated file bodies with actual Samba identity/0600 permissions and original tasks/files retained. Direct IAM logout and application logout revoke old access while preserving the other user and background engines. Fifteen guest, eight initial-browser and nine published-origin checks passed; see [plan section 60](../dev-docs/plans/gopeed-module.md).

A fresh guest on 2026-11-14 reran the whole scenario and exercised mode-0600 full-proxy-log retention before teardown. An independent verifier recomputed two token exchanges, one JWKS read and two back-channel logout requests from 496 original log lines, checking exact auth/gopeed hosts and native llng@docker/gopeed@docker routers. The counts matched runtime proof; 812 current source files, four archives, the actual UI manifest, all ten host baselines and zero-residue checks passed (see [plan sections 60.11–60.13](../dev-docs/plans/gopeed-module.md)). The old truncated tail and concurrent-VM blocker remain historical records; the current evidence rerun is closed. Production authentication, permissions and images did not change. Directory/certificate bootstrap and the Core loopback service adapter still bound the fixture, not acceptance of a clean full-platform installation, Casdoor, public Downloads, hard quotas or complete backup recovery.

### Original-engine shared Downloads file behavior

GPD-T-033 uses the exact original Gopeed release image, real AD/Winbind and shared bindings returned by the production Provider. The original file-access-prepare creates private application state and file-access-guard verifies actual identity/mounts before executing the engine. A new isolated guest passes HTTP partial-file visibility, complete 753,664-byte content, setgid/default-ACL inheritance, cross-writer collaboration and ordinary-user read-only write refusal for all_rw/all_read_group_write × Guest No/Yes. Guest access affects SMB reads only and never grants writes; state remains 0700, with no chmod/chown repair after creation.

That historical fixture uses a fixed native Unix API and same-container loopback source, with its approved shared binding mounted at /shared. By itself it cannot establish formal Hook/UI shared downloads, hostd bandwidth admission, multi-file/resumed BT, group revocation or backup recovery. At that point the Hook declared only personal /downloads. Current wiring now freezes the explicit shared grants described below and has separate Core/browser evidence; it never mounts the share root for everyone by default. [Plan section 61](../dev-docs/plans/gopeed-module.md) retains the original scope, host baselines and cleanup, while section 62 records current results.

### Explicit shared-download grants and two purpose roots

An administrator may set `shared_downloads: read_only` or `read_write` on an individual users record; omission or `none` mounts no shared directory. This field is not a resource override and cannot be supplied by a user or request header. The Hook declares the fixed `/shared-downloads` purpose for the existing Samba Provider to resolve and authorize. It accepts no host path, changes no existing share mode and grants no automatic shared writing to all users. `/downloads` remains the personal default and the only personal-quota target.

A save directory may be a writable target root or a canonical folder at most 8 levels below it (for example `/downloads/movies`); the frozen native whitelist renders one `filepath.Match` pattern per allowed depth, while read-only targets list only their root. Authenticated `GET /_anas/targets` reports only the current user’s fixed targets and access. Users cannot change grants or the managed default directory. Read-only public targets cannot receive new tasks; both single and batch creation are checked before wake, while the kernel mount remains read-only. Incomplete shared files follow existing ACL visibility; no implicit private-to-public move or post-completion publication is added. Both receipts must match the current declared configuration exactly; the controller has no shared-data mount.

The existing guard and hostd free-space checks cover all approved writable purposes, even on separate filesystems. An unknown observation or low-water condition blocks further writes. Read-only mounts are not writable-space targets, and a personal quota is not applied to public files. Existing ACLs are never recursively repaired. [Plan section 62](../dev-docs/plans/gopeed-module.md) separately records the implementation, native matrix and passing Core/browser combination. Directory revocation and backup still require their own acceptance; passing space protection or target selection does not establish them.

### Public target authorization and creation ACLs

The per-user `shared_downloads` field accepts omission/`none`, `read_only` and `read_write`. The Hook emits no shared resource without an explicit grant; otherwise it emits a distinct `file_access/local_posix` intent for the same stable actor at `/shared-downloads`. Personal `/downloads` stays the default and the sole personal quota target. The Provider resolves the actual share name, identity, groups, object and ACL. Excessive share-level access or an unverified ACL is rejected, without a fallback to broader mounts or an automatic permission repair.

Controller startup requires the complete exact personal/shared receipt set, including actor, deployment, service, access and target. Signed `GET /_anas/targets` returns only the caller's fixed container roots without waking an engine. Resolve, task creation, batch and task-edit requests are checked before lifecycle acquisition; unknown, noncanonical, read-only and more than 8-level-deep destinations are rejected. The native whitelist and kernel RO mounts still protect actual IO. Public files do not expose other users' private task APIs.

Patch 0006 changes the pinned torrent dependency's new-file/new-directory requests from 0644/0755 to 0666/0777, so the approved parent's default ACL can determine shared access. The fixed process umask 0077 retains 0600/0700 private creation without inherited ACLs. Patch 0002 continues to prevent permission-repair chmod and completion chmod. Existing narrower objects are not widened; real single-file BT completion retains the part-file inode and ACL. The patch is applied only to an isolated, checksum-verified source copy, never to the shared module cache.

The existing guard pins every declared writable purpose and checks available space using its existing loop; unknown space or any writable volume below the configured threshold pauses the workload. Hostd also reads back every writable binding. This is not shared hard quota, physical space reservation or a new polling service. Actual four-mode HTTP/BT, private-permission and two-filesystem low-water results and the separate Core/browser status are in [plan section 62](../dev-docs/plans/gopeed-module.md).

### Installed public-target verification

The current GPD-T-034/035 native matrix covers real HTTP and ordinary single-file BT in all four sharing combinations, unfinished visibility, retained completion inode/ACL, collaborative overwrite/rename/delete, RO refusal, private 0600/0700 and two-filesystem low-water handling. Separately, GPD-T-036 uses the actual official create page to select /shared-downloads after two real Core publication generations, with Alice RW, Bob RO pre-admission refusal, own-target listing, task isolation and bidirectional logout. Sixteen guest, eight initial-browser and thirteen final-browser checks pass. Independent parsing of the full actual proxy log reproduces two token exchanges, one JWKS read and two logout notifications.

The initial fixture now waits for actual SMB service and group mapping readiness before freezing identity, not just Winbind trust; the production Core still refuses a binding missing a subsequently loaded group. First approval of a shared purpose appends its exact object to the existing root-private journal. Tests retain all previous Home content byte-for-byte and require the combined journal to remain unchanged through runtime and rate updates, rather than confusing an authorized append with Home reassignment. See [plan sections 62.6–62.12](../dev-docs/plans/gopeed-module.md) for failures, sources and exact scope.

The browser Gopeed image is an explicit current-five-binary/0006-engine test derivative retaining the original UI; other release dependencies retain their original images, with explicit directory/certificate bootstrap and Core service adaptation. This is not acceptance of a full release Dockerfile/Flutter rebuild, public multi-file/magnet/resume, directory-event revocation, hard quotas or backup recovery.

### Acceptance boundary between original releases and test derivatives

GPD-T-037 rebuilds the current public-target runtime and official UI through the original Dockerfiles, then loads the same image identity in a separate guest. Verification only reads five programs and patch records out of an unstarted, unmounted extraction container; it neither copies replacements in nor commits a derivative. Browser hashes come from the actual rebuilt image. The four-mode HTTP/BT original-image branch rejects engine/guard bind overlays while retaining permissions and low-water checks. Wiring and Linux compilation are not installed acceptance.

The current original build completed Traefik and LLNG, but Gopeed failed on a GHCR anonymous-token transport EOF while pulling the Flutter base image. The build fixture now permits at most three attempts for that exact error only; certificate, authentication and compilation failures still stop immediately under the same overall deadline. Another active nans test VM prevented the second round from starting. The earlier public-feature results remain valid, but the current full rebuild and new-image runtime acceptance are unfinished; see [plan section 64](../dev-docs/plans/gopeed-module.md). No user grants or existing deployments change as a consequence.

### Shared multi-file torrent/magnet restart checks

GPD-T-038 extends the isolated file-consumer matrix with three-file torrents and real magnet metadata exchange. File boundaries cross piece boundaries. The source initially advertises only two pieces; the test pauses the task, stops and restarts the same container, checks that manual pause and saved bytes remain, then explicitly resumes. A task status or post-completion HAVE is not sufficient evidence: raw peer records must identify a new source epoch and a single connection advertising retained pieces before requesting missing pieces. Completed files, nested default ACL/setgid and cross-writer SMB operations are checked independently.

The fixture runs only in a new marked VM with guest-local Docker and an internal test domain; BT source traffic remains on loopback in the engine's network=none namespace. It uses the explicitly recorded current-engine overlay and does not replace the outstanding original-Dockerfile release rebuild. Actual results, failures and physical-host protection are recorded in the [implementation plan section 65](../dev-docs/plans/gopeed-module.md), not inferred from the presence of this test entry.

On 2026-11-15, eight functional cases ran in a new ln guest: three files totaling 512 KiB each, explicit continuation after manual pause and same-container restart, and independently checked peer records showing only the six missing pieces transferred. All 24 file contents/permissions and SMB collaboration checks passed. Existing containers and eight other host baselines matched, and owned resources were reclaimed. Fail2ban expired one SSH ban at its configured one-hour interval, changing the nft snapshot, so the strict aggregate result remains false. The difference was neither filtered nor restored; the original release rebuild remains blocked. See the same plan section 65.
