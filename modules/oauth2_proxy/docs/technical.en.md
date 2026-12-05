# OAuth2 Proxy technical implementation

This page records the current implementation, security boundaries, and verification entry points for `oauth2_proxy`. User instructions are in the [English README](../README.en.md).

<!-- generated:module-identity:start -->
> Status: current implementation; based on `7.15.3-r6` / `anas.module/v1`.
<!-- generated:module-identity:end -->

## Required modules, capabilities, and contracts

| Dependency | Type | Interface/version |
| --- | --- | --- |
| `traefik` | Module | — |
| `iam` | Capability | `oidc` |
| `forward_auth` | Provides capability | `http` |

## Compose topology

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_oauth2-proxy` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-oauth2-proxy:7.15.3-r6` | `` | 2 |
<!-- generated:compose-topology:end -->

## Configuration contract

| Path | Type | Constraints | Default | Default source | Environment | Input required | Must resolve | Sensitive | Editability | Effect | Purpose |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `oauth2_proxy.console_proxy_enabled` | bool | — | `false` | `static` | `OAUTH2_PROXY_CONSOLE_PROXY_ENABLED` | no | no | no | yes | `container_recreate` | Publish the OIDC- and mTLS-protected ANAS console route. |
| `oauth2_proxy.console_proxy_port` | int | `1..65535` | `8443` | `static` | `OAUTH2_PROXY_CONSOLE_PROXY_PORT` | no | no | no | yes | `container_recreate` | Trusted-proxy listener port exposed by anasd. |
| `oauth2_proxy.domain_prefix` | string | — | `auth-gate` | `static` | `OAUTH2_PROXY_DOMAIN_PREFIX` | no | no | no | yes | `container_recreate` | No specialized reconciler is declared; recreate the affected container to apply rendered configuration. |
| `oauth2_proxy.iam_protocol` | enum (`auto`, `oidc`) | — | `auto` | `static` | `OAUTH2_PROXY_IAM_PROTOCOL` | no | no | no | yes | `container_recreate` | No specialized reconciler is declared; recreate the affected container to apply rendered configuration. |

`module.yml` is authoritative for the parameter inventory. The CLI combines defaults, types, required flags, environment mapping, sensitivity, and change executors. Technical docs must not invent additional settable parameters.

## Identity and authorization data flow

It stores no human users. It is an OIDC consumer of the selected IAM and admits only members of the
administrator group.
Registration explicitly requests `email`, `preferred_username` and `groups`: the upstream consumes the first two
to create a login session, while the bridge verifies the resolved administrator group.
Providers must derive these claims from their native user and group facts.
All three managed IAM adapters release the required claims in the signed ID token, which is
the gateway's fixed source; optional userinfo fallback is disabled. The upstream still requires
a nonempty email and rejects an explicitly unverified email in the token. Signature, issuer,
nonce and the bridge's group/authentication-time checks remain enabled; missing required claims fail closed.

**Which groups pass is not a parameter.** Everything behind this gate is an administrative interface,
so the answer is fixed to the `platform_admin` role, which the hook resolves to the directory's real
administrator group name (`SAMBA_DC_ADMIN_GROUP_NAME`, falling back to the contract name `Admins`
when no directory module is deployed). Making it configurable would let one edit widen every service
behind the gate at once -- Adminer included -- with nothing to announce it. User-facing entries can
use their own catalogue visibility rules; this administrative gate still accepts only `platform_admin`.

The login return allowlist binds subdomains of `BASE_DOMAIN` to `TRAEFIK_BASE_PORT`, preserving the application's actual HTTPS port. Upstream `7.15.3` rejects explicit ports when its allowlist omits the port, causing callbacks to land on the gateway home page. The deployment port must not be replaced with a wildcard allowing every port.

### Logout boundary

The candidate keeps the existing bootstrap process. `/oauth2/sign_out` first durably revokes its cookie and known sid, lets the native upstream clear cookies, then redirects to IAM with a one-time browser state. The callback verifies both the host cookie and persistent state; a late callback never ends a new login. `backend-logout-url` remains disabled. Local revocation precedes IAM contact; central completion requires its callback.

`/oauth2/backchannel-logout` uses the repository's existing `go-oidc v3.21.0` dependency for signatures and issuer/audience/expiry checks, then validates events, nonce, sid, jti and issuance time. Ordinary notifications target one sid. Negotiated CAEP notifications require a bound subject and retain the original event cutoff across retries. ForwardAuth checks revocations after native authentication and before granting access. Backend application sessions retain their separate acceptance boundary.

Private JSON under the workspace's `data/oauth2_proxy/logout/` directory stores only hashed references, expirations and policy cutoffs, with atomic replacement and fsync before acknowledgement. Compose requires the Runner's `DATA_PATH` to bind this directory. Corruption and persistence failures fail closed. The entrypoint prepares that directory and permanently drops to upstream UID 65532 before discovery, listeners or the child process. No service is added.
| Capability | Current declaration |
| --- | --- |
| Directory / LDAPS | unsupported/not applicable |
| IAM | oidc |
| Group | `platform_admin` role (derived, not configurable) |
| Directory password writeback | unsupported/not applicable |

There is currently no generic `anas user/group/password` command. Directory-backed modules synchronize through their own mechanisms. Manage users, groups, and directory passwords in Samba AD/LAM or an application with restricted LDAPS password writeback; neither `anas config set` nor `env.<KEY>` is a directory operation.

### Directory attribute changes — implementation

One-to-one with the README's *Directory attribute changes*.

- **Which table and field persist identity**: none on the gateway side. The bootstrap
  (`oauth2_proxy/main.go`) decodes `iss`, `sub`, `auth_time`, `exp`, and `groups`/`roles` from the ID
  Token oauth2-proxy returns, verifies them, and writes the fixed `X-Anas-Identity-*` response
  headers — no personnel profile is stored; the revocation file contains only hashed references and cutoffs. Persistence on the backend side lives
  in `internal/consoleauth`: the proxy session record stores `Issuer` and `Subject`
  (`internal/consoleauth/state.go`) and audit events store `IdentityIssuer`/`IdentitySubject`.
- **Matching key**: `sha256(issuer ‖ "\0" ‖ subject)` prefixed with `oidc:`, in `proxyPrincipal`
  (`internal/api/httpapi/proxy_authorizer.go`) and `internal/consoleauth/job_owner.go`. Taking a
  digest rather than the raw value keeps the principal id and the job-ownership key free of any
  recognizable directory label.
- **Re-decided on every request**: `iss` must equal the expected issuer; `sub` must be non-empty and
  free of separator characters; the semantic role must be `platform_admin`; the directory group must
  equal the expected group; and `exp` must be later than both `now` and `auth_time`. Any failure
  yields `ErrUnauthenticated`. This is not a decision taken once at login — every ForwardAuth request
  is judged.
- **Subject identifier**: the Hook requests `sub:<SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE>`, so the ID token `sub` is the directory anchor and matches the subject in revocation notices. Casdoor always issues the anchor as `sub`, but it refuses to render a CAEP consumer that does not declare this claim explicitly (found on nans on 2026-12-04).
- **Revocation interface**: the candidate `/oauth2/backchannel-logout` handles sid notifications and negotiated CAEP policy events separately. IAM remains authoritative for passwords and group admission.
- **Event path**: no direct directory subscriber; signed IAM notifications persist across restart. Cookie normalization follows the pinned upstream [loading implementation](https://github.com/oauth2-proxy/oauth2-proxy/blob/v7.15.3/pkg/sessions/cookie/session_store.go), preventing chunk repacking or ignored duplicate parts from bypassing revocation.
- **Acceptance boundary**: unit tests pass for local-first logout, one-time state, RSA/JWKS verification, denial of old credentials, and persistent state. A Linux amd64 deployment with the current LLNG and Adminer passed admission, logout in both directions, administrator group removal, gateway restart, and IAM outage checks. Track other providers and target architectures separately. [LLNG acceptance record](../../llng/dev-docs/plans/llng-production-readiness.md#2026-12-03-oauth2-proxy-与-vikunja-接续验收)

**`DIRKEY-R-013` projection verdict: unaffected (`verified`).** The subject identifier appears in
exactly two places along this path: the `X-Anas-Identity-Subject` HTTP response header (passed between
processes, not a user-visible URL), and the console's proxy session record and audit events (an
internal binding field and a management view, which `DIRKEY-R-010` explicitly permits). **The
principal id and the job-ownership key take a digest rather than the raw value**, so even once the
subject identifier becomes the anchor, no UUID appears in any id, username, or URL path. Entry points:
`TestJobOwnerProxyIsLocallyBoundAndNeverRenews` in `internal/consoleauth/job_owner_test.go` builds the
expected actor as `"oidc:" + hex(sha256(issuer ‖ subject))` and asserts the match;
`modules/oauth2_proxy/oauth2_proxy/main_test.go` asserts that a forged `X-Anas-Identity-Subject`
request header is stripped and cannot be spoofed.

This Module is therefore **not a blocker for M2**: the projection `DIRKEY-R-013` asks each Consumer to
verify is already excluded here by the digest design.

## Management surfaces and secret lifecycle

There is no local administrator or IAM-outage bypass account. Restore IAM rather than exposing protected services.

This module declares no account managed by `anas admin local`; `credential` and `rotate` are unavailable for it.

### Secret boundaries

- `OAUTH2_PROXY_CLIENT_SECRET`
- `OAUTH2_PROXY_COOKIE_SECRET`

Generated values and lifecycle-managed credentials use stable logical keys in workspace `.anas/secrets.yml` (`0600`). It is permission-protected plaintext, not an encrypted vault. Plaintext must not enter README files, locks, logs, or ordinary `config list`. Local-administrator names and secret references live in password-free `.anas/local-admins.yml`; hooks receive plaintext only for the required lifecycle phase. `bcrypt` accounts persist only a hash in runtime configuration, while `plaintext_on_bootstrap` accounts use a `0600` projection at `.anas/runtime-secrets/local-admins/<module>/<id>.password`. Snapshots/backups must keep the secret store, account inventory, and application data at one recovery point.

## Database support

This module neither consumes nor provides a relational-database contract.

## Environment ownership

### Exports

- `ANAS_FORWARD_AUTH_*`
- `ANAS_PROXY_PLATFORM_ADMIN_GROUP`
- `ANAS_TRAEFIK_ROUTE__ANAS_CONSOLE__*`
- `ANAS_TRAEFIK_SERVERS_TRANSPORT__ANAS_CONSOLE_MTLS__*`
- `ANAS_CONSOLE_PROXY_PUBLIC_URL`
- `ANAS_IAM_CLIENT__OAUTH2_PROXY__*`

### Explicit consumes

- `ANAS_TLS_TRUST_BUNDLE_NAME`
- `TRAEFIK_BASE_PORT`
- `ANAS_IAM_BINDING_*`
- `SAMBA_DC_ADMIN_GROUP_NAME`
- `ANAS_TLS_CERTS_DIR`
- `ANAS_TLS_INTERNAL_CA_NAME`
- `TRAEFIK_FORWARDED_HEADERS_TRUSTED_IPS`

The dependency closure does not grant every environment value. Sensitive values enter this module's hook/container scope only through ownership or an explicit `config.consumes` claim.

## Hooks, changes, and rollback

- Hook command: `go run ./hook`
- `credential_rotate`, `data_migrate`, and `immutable` are blocked from ordinary edits; the declared lifecycle operation must update persistent application state.
- A local-administrator rotation commits the generated secret only after the module handler succeeds; failure keeps or restores the old application credential.

## Tests and implementation locations

- [`main_test.go`](../hook/main_test.go)
- [`main_test.go`](../oauth2_proxy/main_test.go)
- [`module.yml`](../module.yml)
- [`docker-compose.yml`](../docker-compose.yml)

## Console identity bridge and real client IP

oauth2-proxy binds loopback port `4181`; the wrapper uses `4180` for ordinary browser/callback traffic and `4182` for Traefik ForwardAuth. Both bridges first delete caller-supplied fixed identity headers and response Authorization. Only `4182`, after a 2xx upstream result, parses oauth2-proxy's verified ID token and requires the issuer, stable subject, numeric `auth_time`/`exp`, and resolved `platform_admin` directory group before overwriting seven fixed headers. The raw bearer assertion exists only in the request chain to bind sessions and step-up; it is neither persisted nor logged.

The ANAS wrapper resolves Traefik at startup, trusts its exact address and the internal `127.0.0.1/32` bridge, and validates optional upstream proxy IPs or CIDRs. In r7, both outer bridges accept only the resolved Traefik TCP caller; the public bridge also permits local `GET /ping` readiness checks. Trusting the internal loopback lets the pinned upstream read the original forwarded URL and return to the application after login. Direct requests from other containers receive 403. Resolution or validation failure keeps the gate closed; entire RFC1918 ranges are not trusted.

## Current limitations

It controls the entry gate, not authorization inside the protected application.

## Application catalog

No personnel card is published: ForwardAuth gateway has no independent application UI.

Local logout validates the pinned native cookie envelope and lifetime without decrypting credentials. Unsigned cookies create no state, and each signed cookie has one pending callback slot. If a cookie is logged out before its first protected visit, a later replay durably revokes its revealed native sid before denial, preventing refreshed aliases from reviving that session.
