# Gopeed Module

Status, access recovery and seeding management follow the system theme. Opening the seeding page does not start the engine. Load the service explicitly.

> Latest tests: explicit per-user shared Downloads authorization now reaches the formal Hook, frozen personal/shared mounts and server-side target checks. Actual HTTP/ordinary single-file BT pass all four Samba sharing combinations, private-permission regression and a separate shared-volume low-water case. A real Core two-generation publication additionally passes official-page shared selection, read-only task refusal, ownership retention and bidirectional logout (plan section 62). The browser combination uses an explicit current-runtime test derivative with the original UI, not a complete release-image rebuild; the original-Dockerfile rebuild of the current source is not finished (section 64). Shared multi-file torrent/magnet pause, restart and resume passed functionally in an isolated VM, but that round failed its strict host-baseline gate and does not count as passed (section 65). Share-policy transitions/revocation, positive hard quotas and full recovery remain separate acceptance work.

Status: internal integration candidate (developing). Current code implements `file_access/local_posix` directly, with no compatibility branch for the former private layout, shared engine UID or host private grants. Actual identity, file and managed-application subsets have passed; complete release installation and all Provider/resource/recovery combinations remain unaccepted. Bounded installed tests are not production acceptance.

The Hook declares each stable actor, personal Downloads purpose, service and target. Samba FS resolves actual Winbind identity and prepares Home/Downloads; Core prepares narrow state/config/IPC objects before projecting exact UID/GID/groups and binds. The pre-exec verifier checks kernel credentials and mounted objects. Host release independently matches the current deployment, protected receipt, runtime container observations and actual PID. There is no old private-grant fallback or substitution of the controller UID for the engine UID.

Controller and engine identities are distinct. Configuration is root-owned with exact read ACLs; state belongs only to the engine and sockets remain transient. An inotify watcher restores the named-controller ACL on API socket creation, recreation and chmod. Invalid replacement cancels the existing payload guard, without a new file daemon or periodic per-user permission scans.

The [Samba FS file-access rules](https://github.com/anas-project/ANAS/blob/master/docs/developer/samba-fs-file-access.md) govern the integration. Gopeed consumes personal Downloads and only explicitly granted shared Downloads. Shared Provider/SMB and generic-Consumer four-mode permissions have independent installed evidence; Public HTTP/ordinary single-file BT creation and collaboration have bounded native evidence; complete event revocation and backup recovery remain unfinished. Positive quotas fail explicitly without a Provider hard-limit capability. Explicit zero still verifies the actual directory, space and independent network/startup protections. No Home/Downloads conversion, broad permission repair or policy downgrade occurs.

Strict configuration, capacity admission, OIDC/sessions, registered-instance clients, lifecycle coordination, native idle observations and response-body limiting remain in their respective packages. Host veth/tc/IFB and shared network pools are separate resource capabilities; basic file access does not require hostd, but Gopeed's configured enforcement proofs cannot be omitted. Applications mount neither Docker nor hostd sockets. See the [technical guide](docs/technical.en.md) and [implementation plan](dev-docs/plans/gopeed-module.md).

## Personal and shared download targets

Administrators may set `shared_downloads` on an individual entry in `modules.gopeed.config.users`. Omission or `none` grants no shared mount; `read_only` requests a read-only shared purpose; `read_write` requests a writable one. The Samba Provider must still approve the exact identity, share-level ceiling and ACL. An excessive request is rejected rather than silently downgraded. This is not a resource-limit override, a host path, or anonymous Web access.

`/downloads` remains the default personal root and the sole personal quota target. An explicitly approved shared purpose is mounted at `/shared-downloads`. A signed-in user can query `GET /_anas/targets` for their own container-side roots and access modes; the query does not wake an engine. The official creation page's Download Directory field may name an approved writable root or a folder at most 8 levels below it (for example `/downloads/movies`). Read-only, unknown, noncanonical and deeper paths are rejected before task admission; actual mounts and the native whitelist remain independent enforcement boundaries.

The official download UI shows an ANAS Account menu at the top centre for seeding controls and sign-out. When the session ends the page moves to ANAS sign-in, and when explicit recovery is required it moves to the recovery page. A stopped service first shows a starting page that opens Gopeed when ready; capacity, space or service problems show an explanation page. When the running-user limit is full, one other instance that has been unused for at least a minute and has no task or seeding is stopped first to make room. Theme, language and other official settings are managed by ANAS and are not saved; the UI explains this when you change them.

The shared purpose exposes unfinished files under the same approved sharing policy. Allowed writers can edit, overwrite, rename and delete one another's shared files; no post-download chmod/chown repairs permissions. State, configuration and sockets remain private. HTTP and ordinary single-file BT four-mode results, private 0600/0700 regression, and separate-filesystem low-water checks are recorded in plan section 62. The current Core/browser integration status is tracked separately there; this is not blanket release acceptance.

## Personal seeding settings and stop controls

Open “Gopeed seeding controls” from the ANAS application catalog, or visit `/_anas/seeding` on this application's origin. This separate ANAS page leaves the official download UI assets unchanged apart from the account-menu script added to its index page. Opening it does not wake an engine; selecting Load my service checks and, when needed, starts only your service. The page does not poll on a timer.

Choose continuous seeding, or turn it off and specify an upload/download ratio and/or seeding duration in seconds. Zero disables only that condition. Non-continuous mode requires at least one positive condition; reaching either enabled condition stops the upload. Defaults apply when a BT worker is next initialized, without silently reconfiguring an existing upload or continuing manually paused tasks. A completed task still uploading explains why its service remains active. Stop seeding and its confirmation preserve the task and file; ordinary sign-out is not a seed-stop action.

These controls use the current person's session and fixed backend and accept only three settings fields. Paths, concurrency, bandwidth, resources and hard quotas remain administrator-managed. Arbitrary `/api/v1/config` writes are still denied and failures do not display saved success. Native configuration is persisted before publication; [plan section 47](dev-docs/plans/gopeed-module.md) records scope and current validation. This page supports English and simplified/traditional Chinese; it does not claim that the unchanged Flutter UI has these controls.

## Returning after policy revocation

After access is restored, sign in again and select Confirm recovery. Confirmation does not start the service; select Open Gopeed when ready. The pinned engine restores unfinished tasks as paused, allowing you to continue selected tasks after entry. Manual pauses are not automatically cleared. A pending stop or unavailable state can be checked again manually without an automatic startup retry. English and simplified/traditional Chinese cover this ANAS recovery page only; official UI assets remain unchanged.

Development checks:

```bash
go test -race -count=1 ./modules/gopeed/...
go vet ./modules/gopeed/...
go run ./modules/gopeed/cmd/gopeed-config < modules/gopeed/testdata/config.json
```

The last command validates normalized `modules.gopeed.config` JSON only. The fixture is neither deployment configuration nor a capacity recommendation. Successful output contains counts only; it exposes no identities or policy values. The tool does not call Docker, IAM or host mutations.

Administrators register the exact workspace/Gopeed service grant in existing anasd; the Manager delivers and rotates its dedicated credential. The non-root workspace controller and Provider-verified personal engine identity remain distinct. A narrow root preparation task never gives the engine root. Host checks additionally require root-admin runtime_file_access_root registration, never a browser-selected path.

See the [requirements](dev-docs/requirements/gopeed-module.md), [implementation plan](dev-docs/plans/gopeed-module.md) and [technical guide](docs/technical.en.md). Production acceptance remains incomplete. Model tests do not establish container isolation, quota enforcement, bandwidth enforcement or OIDC acceptance.

<!-- generated:module-facts:start -->
| Item | Value |
| --- | --- |
| Module | `gopeed` |
| Version / revision | `0.1.0-r2` |
| Status | `developing` |
| Category | `app` |
| Runtime | `compose` |
<!-- generated:module-facts:end -->

## All configuration parameters

| Path | Type | Constraints | Default | Default source | Environment | Input required | Must resolve | Sensitive | Editability | Effect | Purpose |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `gopeed.controller_memory_limit_bytes` | int | `>= 1` | — | — | `GOPEED_CONTROLLER_MEMORY_LIMIT_BYTES` | yes | yes | no | yes | `container_recreate` | Gateway memory limit (bytes); Choose explicitly; zero is not an unlimited default. |
| `gopeed.default_user_policy` | string | `max length: 1048576`; `format: json_object` | — | — | `GOPEED_DEFAULT_USER_POLICY` | yes | yes | no | yes | `container_recreate` | Default user policy (JSON); Administrator-owned JSON; stable anchors identify users, omitted overrides inherit and explicit zero follows the documented units. |
| `gopeed.domain_prefix` | string | `length: 1..63`; `pattern: ^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$` | `downloads` | `static` | `GOPEED_DOMAIN_PREFIX` | no | no | no | yes | `container_recreate` | Subdomain prefix; Forms the application HTTPS hostname with the base domain. |
| `gopeed.file_access_interface` | enum (`local_posix`) | — | `local_posix` | `static` | `GOPEED_FILE_ACCESS_INTERFACE` | no | no | no | no: `` | `immutable` | File access interface; Fixed local_posix with verified identities and mounts; the platform resolves the declared Provider. |
| `gopeed.global_file_serve_bps` | int | `>= 0` | — | — | `GOPEED_GLOBAL_FILE_SERVE_BPS` | yes | yes | no | yes | `container_recreate` | Shared file delivery (bytes/s); Bytes per second for all users together; explicit zero disables only this limit. |
| `gopeed.iam_protocol` | enum (`oidc`) | — | `oidc` | `static` | `GOPEED_IAM_PROTOCOL` | no | no | no | yes | `container_recreate` | Sign-in protocol; Only OIDC is supported by this candidate; a stable anchor identifies each person. |
| `gopeed.idle_timeout_seconds` | int | `>= 1` | `600` | `static` | `GOPEED_IDLE_TIMEOUT_SECONDS` | no | no | no | yes | `container_recreate` | Idle timeout (seconds); Seconds; stopping also requires no active responses, background work or intended seeding. |
| `gopeed.max_running_users` | int | `>= 1` | — | — | `GOPEED_MAX_RUNNING_USERS` | yes | yes | no | yes | `container_recreate` | Running users; Choose explicitly; zero is not an unlimited default. |
| `gopeed.max_users` | int | `>= 1` | — | — | `GOPEED_MAX_USERS` | yes | yes | no | yes | `container_recreate` | Provisioned users; Choose explicitly; zero is not an unlimited default. |
| `gopeed.min_free_bytes` | int | `>= 1` | — | — | `GOPEED_MIN_FREE_BYTES` | yes | yes | no | yes | `container_recreate` | Minimum free space (bytes); Choose explicitly; zero is not an unlimited default. |
| `gopeed.revocation_max_seconds` | int | `>= 1` | — | — | `GOPEED_REVOCATION_MAX_SECONDS` | yes | yes | no | yes | `container_recreate` | Revocation deadline (seconds); Required propagation deadline in seconds; policy revocation stops work and retains files. Provider acceptance is still pending. |
| `gopeed.runtime_memory_budget_bytes` | int | `>= 1` | — | — | `GOPEED_RUNTIME_MEMORY_BUDGET_BYTES` | yes | yes | no | yes | `container_recreate` | Total memory budget (bytes); Choose explicitly; zero is not an unlimited default. |
| `gopeed.service_api_credentials_dir` | string | `max length: 4096`; `pattern: ^/[^\r\n]*$` | — | — | `GOPEED_SERVICE_API_CREDENTIALS_DIR` | yes | yes | no | yes | `container_recreate` | Managed credential directory; Use the existing anasd service grant scoped to this workspace and Gopeed. Mount its managed credential directory, not a token file; never paste a bearer token here. |
| `gopeed.service_api_url` | string | `max length: 2048`; `pattern: ^https://[^/?#]+/?$` | — | — | `GOPEED_SERVICE_API_URL` | yes | yes | no | yes | `container_recreate` | anasd HTTPS origin; Use the existing anasd service grant scoped to this workspace and Gopeed. Mount its managed credential directory, not a token file; never paste a bearer token here. |
| `gopeed.service_api_workspace` | string | `pattern: ^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$` | — | — | `GOPEED_SERVICE_API_WORKSPACE` | yes | yes | no | yes | `container_recreate` | anasd workspace; Use the existing anasd service grant scoped to this workspace and Gopeed. Mount its managed credential directory, not a token file; never paste a bearer token here. |
| `gopeed.startup_timeout_seconds` | int | `1..300` | `60` | `static` | `GOPEED_STARTUP_TIMEOUT_SECONDS` | no | no | no | yes | `container_recreate` | Startup timeout (seconds); Maximum health/start wait in seconds; failure never opens the backend. |
| `gopeed.stop_timeout_seconds` | int | `1..300` | `30` | `static` | `GOPEED_STOP_TIMEOUT_SECONDS` | no | no | no | yes | `container_recreate` | Stop timeout (seconds); Runtime stop timeout in seconds; an uncertain exit keeps its capacity reservation. |
| `gopeed.users` | string | `max length: 1048576`; `format: json_object` | — | — | `GOPEED_USERS` | yes | yes | no | yes | `container_recreate` | User provisioning (JSON); Administrator-owned JSON; stable anchors identify users, omitted overrides inherit and explicit zero follows the documented units. |
