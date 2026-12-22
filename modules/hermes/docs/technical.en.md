# Hermes gateway and dashboards

The shared gateway pins TCP connections to the instance endpoint returned by Core and ignores client routing headers. The Hermes adapter accepts only local absolute paths or HTTPS redirects to the public application and configured IAM hosts. It keeps allowed cookies within the current session.

Dashboards need only a private state directory. Core creates no file access configuration directory for them and requires no file access receipt for dashboard recovery.

Core verifies the bound Samba Provider and calls `inspect_application` with `anas.application-access/v1` before provisioning and startup. The reply must match the requested deployment, application, Provider and permanent owner. No file request is created. The gateway recovers ready instances from the read-only registration snapshot and asks Core to verify preferences before unattended startup. The private dashboard and gateway share one internal network per owner. Only the dashboard joins its outbound network.

Core configures each dashboard with the deployment DNS server and mounts the gateway CA bundle read-only at `/run/anas/ca.pem`. The dashboard uses `SSL_CERT_FILE` to verify the IAM service. Other HTTPS clients that honor this variable also need their trust roots in the bundle.

When a deployment retains a gateway, Core runs `runtime_restore` under the workspace lock and atomically writes the active deployment ID to `data/hermes/configs/controller/deployment-id`. The gateway mounts its parent directory read-only and rereads the ID for each preference or control request. A missing or invalid ID blocks the operation.

<!-- generated:module-identity:start -->
> Status: current implementation; based on `0.1.0-r1` / `anas.module/v1`.
<!-- generated:module-identity:end -->

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `gateway` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-hermes:0.1.0-r1` | `proxy` | 6 |
<!-- generated:compose-topology:end -->

## Configuration contract

| Path | Type | Constraints | Default | Default source | Environment | Input required | Must resolve | Sensitive | Editability | Effect | Purpose |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `hermes.budget_mib` | int | `>= 1` | — | — | `HERMES_BUDGET_MIB` | yes | yes | no | yes | `container_recreate` | Total memory budget for gateway and running dashboards in MiB. |
| `hermes.controller_mib` | int | `>= 1` | — | — | `HERMES_CONTROLLER_MIB` | yes | yes | no | yes | `container_recreate` | Gateway memory limit in MiB. |
| `hermes.cpu_millis` | int | `>= 1` | — | — | `HERMES_CPU_MILLIS` | yes | yes | no | yes | `container_recreate` | CPU limit per dashboard in thousandths of a core. |
| `hermes.domain_prefix` | string | `length: 1..63`; `pattern: ^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$` | `hermes` | `static` | `HERMES_DOMAIN_PREFIX` | no | no | no | yes | `container_recreate` | Dashboard subdomain. |
| `hermes.file_access_interface` | enum (`local_posix`) | — | `local_posix` | `static` | `HERMES_FILE_ACCESS_INTERFACE` | no | no | no | no: `` | `immutable` | Verify application groups through Samba without requesting a mount. |
| `hermes.iam_protocol` | enum (`oidc`) | — | `oidc` | `static` | `HERMES_IAM_PROTOCOL` | no | no | no | yes | `container_recreate` | Login protocol shared by the gateway and dashboard. |
| `hermes.idle_seconds` | int | `>= 1` | `600` | `static` | `HERMES_IDLE_SECONDS` | no | no | no | yes | `container_recreate` | Idle timeout in seconds for users selecting idle shutdown. |
| `hermes.max_running` | int | `>= 1` | — | — | `HERMES_MAX_RUNNING` | yes | yes | no | yes | `container_recreate` | Maximum number of running dashboards. |
| `hermes.max_users` | int | `>= 1` | — | — | `HERMES_MAX_USERS` | yes | yes | no | yes | `container_recreate` | Maximum registered owners. |
| `hermes.memory_mib` | int | `>= 1` | — | — | `HERMES_MEMORY_MIB` | yes | yes | no | yes | `container_recreate` | Memory limit per dashboard in MiB. |
| `hermes.revoke_seconds` | int | `>= 1` | — | — | `HERMES_REVOKE_SECONDS` | yes | yes | no | yes | `container_recreate` | Revocation stop timeout in seconds. |
| `hermes.service_api_credentials_dir` | string | `max length: 4096`; `pattern: ^/[^\r\n]*$` | — | — | `HERMES_SERVICE_API_CREDENTIALS_DIR` | yes | yes | no | yes | `container_recreate` | Directory of service credentials mounted read-only in the gateway. |
| `hermes.service_api_url` | string | `max length: 2048`; `pattern: ^https://[^/?#]+/?$` | — | — | `HERMES_SERVICE_API_URL` | yes | yes | no | yes | `container_recreate` | HTTPS origin of anasd. |
| `hermes.service_api_workspace` | string | `pattern: ^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$` | — | — | `HERMES_SERVICE_API_WORKSPACE` | yes | yes | no | yes | `container_recreate` | Workspace ID granted to this service. |
