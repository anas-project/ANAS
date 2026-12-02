# Traefik reverse proxy technical implementation

This page records the current implementation, security boundaries, and verification entry points for `traefik`. User instructions are in the [English README](../README.en.md).

<!-- generated:module-identity:start -->
> Status: current implementation; based on `3.7.10-r8` / `anas.module/v1`.
<!-- generated:module-identity:end -->

## Required modules, capabilities, and contracts

| Dependency | Type | Interface/version |
| --- | --- | --- |
| `lego` | Module | — |

## Compose topology

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_traefik` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-traefik:3.7.10-r8` | `` | 3 |
<!-- generated:compose-topology:end -->

## Configuration contract

| Path | Type | Constraints | Default | Default source | Environment | Input required | Must resolve | Sensitive | Editability | Effect | Purpose |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `traefik.base_port` | int | `1..65535` | `9000` | `static` | `TRAEFIK_BASE_PORT` | no | no | no | yes | `container_recreate` | Published ports and derived application URLs change. |
| `traefik.domain_prefix` | string | — | `traefik` | `static` | `TRAEFIK_DOMAIN_PREFIX` | no | no | no | yes | `container_recreate` | The router rule is a Compose label. |
| `traefik.forwarded_headers_trusted_ips` | string | — | `""` | `static` | `TRAEFIK_FORWARDED_HEADERS_TRUSTED_IPS` | no | no | no | yes | `container_recreate` | Comma-separated upstream proxy IPs or CIDRs allowed to supply forwarded client headers. |

`module.yml` is authoritative for the parameter inventory. The CLI combines defaults, types, required flags, environment mapping, sensitivity, and change executors. Technical docs must not invent additional settable parameters.

## Identity and authorization data flow

The dashboard does not use directory or IAM; downstream IAM/ForwardAuth belongs to each application route.

| Capability | Current declaration |
| --- | --- |
| Directory / LDAPS | unsupported/not applicable |
| IAM | unsupported/not applicable |
| Group | not declared |
| Directory password writeback | unsupported/not applicable |

There is currently no generic `anas user/group/password` command. Directory-backed modules synchronize through their own mechanisms. Manage users, groups, and directory passwords in Samba AD/LAM or an application with restricted LDAPS password writeback; neither `anas config set` nor `env.<KEY>` is a directory operation.

## Management surfaces and secret lifecycle

The dashboard uses the `primary` local administrator, `admin_traefik` by default. Its password is projected as bcrypt and ANAS can retrieve and transactionally rotate it.

| Surface ID | URL source | Primary authentication |
| --- | --- | --- |
| `dashboard` | `TRAEFIK_DASHBOARD_URL` | `local` |

| ID | Purpose | Username | Container format | Rotatable |
| --- | --- | --- | --- | --- |
| `primary` | `primary` | `admin_traefik` | `bcrypt` | yes |

```bash
anas admin local list -w /srv/anas
anas admin local credential traefik primary -w /srv/anas
anas admin local rotate traefik primary -w /srv/anas
anas admin local rotate traefik primary --prompt -w /srv/anas
```

`credential` reveals plaintext and must stay out of logs. `rotate` generates a random password by default; `--prompt` reads securely from a terminal and never accepts the password through argv or an ordinary environment variable.

### Secret boundaries

- `ANAS_LOCAL_ADMIN__TRAEFIK__PRIMARY__PASSWORD`

Generated values and lifecycle-managed credentials use stable logical keys in workspace `.anas/secrets.yml` (`0600`). It is permission-protected plaintext, not an encrypted vault. Plaintext must not enter README files, locks, logs, or ordinary `config list`. Local-administrator names and secret references live in password-free `.anas/local-admins.yml`; hooks receive plaintext only for the required lifecycle phase. `bcrypt` accounts persist only a hash in runtime configuration, while `plaintext_on_bootstrap` accounts use a `0600` projection at `.anas/runtime-secrets/local-admins/<module>/<id>.password`. Snapshots/backups must keep the secret store, account inventory, and application data at one recovery point.

## Database support

This module neither consumes nor provides a relational-database contract.

## Environment ownership

### Exports

—

### Explicit consumes

- `LEGO_CERTS_PATH`
- `LEGO_CERT_NAME`
- `LEGO_DNS_PROVIDER`
- `LEGO_EMAIL`
- `LEGO_KEY_NAME`
- `ANAS_TRAEFIK_ROUTE__*`
- `ANAS_TRAEFIK_SERVERS_TRANSPORT__*`

The dependency closure does not grant every environment value. Sensitive values enter this module's hook/container scope only through ownership or an explicit `config.consumes` claim.

## Hooks, changes, and rollback

The entrypoint checks the shared Lego certificate/key pair at startup and every 5 seconds. `anas-cert-watch.sh` reads a candidate into a private temporary directory and uses the newly installed OpenSSL package to check certificate expiry, key parsing, and matching public keys. It embeds the full PEM chain and private key in owner-only (`0600`) `dynamic/cert.yml`, replacing that file with a same-directory atomic rename. The file provider explicitly enables watch, so changed certificate contents trigger a Traefik reload after delayed issuance, internal-to-ACME adoption, or renewal. Unchanged pairs do not rewrite the configuration. Missing, invalid, expired, or mismatched candidates retain the last usable configuration and are retried on the next poll.

`cert.yml` now contains a private key; do not print or collect its contents during diagnosis. The watcher removes temporary material on exit. The entrypoint forwards TERM/INT to Traefik and stops the watcher when Traefik exits. The shared certificate mount remains read-only; no host service or writable Docker socket is added. Lego's preservation of valid public certificates remains the first protection against incorrect startup fallback; deploying the fix requires updating both Lego and Traefik images.

- Hook command: `go run ./hook`
- `credential_rotate`, `data_migrate`, and `immutable` are blocked from ordinary edits; the declared lifecycle operation must update persistent application state.
- A local-administrator rotation commits the generated secret only after the module handler succeeds; failure keeps or restores the old application credential.

## Tests and implementation locations

HTTP publication for compute resources (Incus) does not go through this Module. The anasd publication
mediator renders each route itself from the frozen authorization and writes it to the `compute-http/`
subdirectory of the same dynamic directory, in the same shape as a route declared through
`ANAS_TRAEFIK_ROUTE__*`; Traefik has no configuration for it. `internal/computeingress/route_template_test.go`
renders the same route through this entrypoint and compares the two, so a change to either shape must be
made in both.

- [`local_admin_test.go`](../hook/local_admin_test.go)
- [`main_test.go`](../hook/main_test.go)
- [`certificate_script_test.go`](../hook/certificate_script_test.go): real OpenSSL validation, full-chain preservation, split updates, invalid/expired candidate retention, and process shutdown. Set `ANAS_TRAEFIK_TEST_BINARY` to an unpacked Traefik 3.7.10 binary to exercise actual TLS certificate transitions; ordinary offline CI skips that integration case.
- [`module.yml`](../module.yml)
- [`docker-compose.yml`](../docker-compose.yml)

## Real client IP boundary

Named `serversTransport` and forwarded-client-IP trust are separate boundaries. The former creates a dedicated Secret-Store CA/client identity for Traefik-to-backend traffic and projects only the public CA, client cert/key, and SPKI digest as `0600` runtime files; the CA private key is never projected. The entrypoint generates an mTLS transport only when `SERVER_NAME`, `ROOT_CAS`, CA, client cert/key, and digest are complete. A source IP or ordinary HTTPS cannot replace this client identity.

The HTTPS entrypoint does not trust request-supplied `X-Forwarded-*` headers by default. Only upstream proxies validated as IPs or CIDRs in `traefik.forwarded_headers_trusted_ips` may supply a forwarded chain, and `forwardedHeaders.insecure` is never enabled. Traefik writes JSON access logs to standard output, retaining client-address evidence while dropping headers and query parameters to avoid collecting sensitive values.

Every Docker-provider route declares `anas.client-ip.mode`: `application` means the backend restores the address using an exact proxy allowlist, while `edge` means the component does not consume a client IP and Traefik's access log is authoritative. Repository tests reject unlabeled routes, whole-RFC1918 trust ranges, and insecure forwarded headers.

| Handling | Modules / entrypoints |
| --- | --- |
| Edge recording | Traefik Dashboard, Collabora, DDNS Updater, the DDNS Go dynamic route, MariaDB/Postgres Adminer, NetBird Dashboard/Signal/Relay, Nextcloud Push/Talk |
| Non-HTTP / not applicable | Eturnal, FreeRADIUS, Lego, MariaDB/Postgres databases, MeshCentral MPS, Samba DC, Samba FS |

Non-HTTP services do not read `X-Forwarded-For`; they use peer information carried by their protocol or the direct socket address and must not inherit HTTP trusted-proxy settings.

## Current limitations

The Traefik local account protects only the dashboard and grants no downstream application administration.

## Application catalog

Personnel entry metadata is declared in module.yml applications, including zh-CN/en text, a stable URL
source, categories and permission facts. Runner generates seven PNG sizes and an immutable deployment
catalog; only explicitly declared IAM consumers receive it. Local-auth entry visibility does not protect
the target URL. Native IAM display limitations and end-to-end acceptance are tracked in the
[catalog design](/architecture/app-catalog-design).

### Portal administration credentials

`traefik-admin` explicitly declares `credentials.local_account: primary`. With the portal
[service API](/en/architecture/service-api) configured, current administrators can fetch and separately
copy the username and password using the existing five-minute recent authentication. anasd reads the
current Secret Store after rotation; catalog cards contain only an availability flag, and the portal
does not mount the full store.

### Application icon provenance

`applications.icons.source` declares the 512px PNG. `assets/icon-source.json` records the official URL, original digest, redraw status and generation inputs; original artwork is retained alongside it. `node scripts/application-themes.mjs --check` verifies provenance and the original/minimal packages. Use `--render` after changing vector artwork; runtime code never loads SVG or downloads remote images. The global theme uses the shared catalog; personal themes affect the portal only.
