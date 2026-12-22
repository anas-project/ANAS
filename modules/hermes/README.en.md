# Hermes dashboard integration

Linux amd64 development module. Two users completed gateway and dashboard login in an isolated guest. Restore into an empty workspace, guest reboot and directory revocation have also passed. Full installation checks are still in progress.

- Apply `patches/0001-bind-dashboard-owner.patch` followed by `patches/0002-single-dashboard-provider.patch`, `patches/0003-dashboard-startup.patch` and `patches/0004-dashboard-secure-cookies.patch` with `patch -p1` at the root of Hermes v0.22.6, commit `f0d94882e89ab8d4098b5bb2f166adfb9ee0a0ab`. Core must supply the verified permanent owner ID as `ANAS_INSTANCE_OWNER`. Missing ownership denies login. After the upstream signature, issuer, audience and time checks, the patch compares the signed subject with the owner on login, refresh and session validation.
- `config.Registration` generates one public OIDC client for both callbacks. The gateway uses `/oidc/callback` and the dashboard uses `/auth/callback`. Enable only the self-hosted dashboard provider.
- `gateway.New` takes a fixed instance endpoint. Its caller must hold the owner's lease through the response or upgraded connection. The private HTTP hop preserves Secure cookies for the HTTPS origin. Dashboard cookies are private to one gateway session and expire on logout, cancellation or expiry.

Run `go test -race ./modules/hermes/... ./internal/userinstance/auth` from the repository root. With the upstream dashboard test dependencies installed, set `HERMES_SRC` to the patched checkout and run the following command.

```sh
PYTHONPATH="$HERMES_SRC:$HERMES_SRC/tests/plugins/dashboard_auth" python -m pytest -q modules/hermes/patches/test_owner.py modules/hermes/patches/test_dashboard.py
```

See the [per-user instance plan](../../dev-docs/plans/user-instances.md) for acceptance coverage and results.

The gateway handler obtains an instance lease and discards the dashboard session on owner, endpoint or generation changes. Core can render separate private and egress networks and check their membership. The dashboard launcher in `patches/dashboard.py` requires a unique private address and the fixed public client. The frozen template from `config.InstanceTemplate` requires the IAM issuer and revocation events. Run `dashboard.py --health` inside the container to check the private listener. It requires both `ok` and `auth_required` from `/api/health`. State and HOME use `/opt/data`. Two dashboard containers passed the network isolation and test gateway reconnection checks. Startup explicitly registers the OIDC provider from the template. The full Hermes login path remains unverified.

Run `docker build -f modules/hermes/Dockerfile.dashboard modules/hermes` from the repository root to build the Linux amd64 candidate. The build pins the v0.22.6 image digest and checks all four source files before applying patches. Tag the local image as `ghcr.io/anas-project/anas-hermes-dashboard:0.1.0-r1` using the configured registry prefix. Compose builds the gateway separately.

<!-- generated:module-facts:start -->
| Item | Value |
| --- | --- |
| Module | `hermes` |
| Version / revision | `0.1.0-r1` |
| Status | `developing` |
| Category | `app` |
| Runtime | `compose` |
<!-- generated:module-facts:end -->

## All configuration parameters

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
