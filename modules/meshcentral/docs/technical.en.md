# MeshCentral technical implementation

Authentik was removed on 2026-10-10. Its runtime results below are historical and the scripts are retired. LLNG checks remain and do not inherit old provider results; the Casdoor and Authelia modules were deleted on 2026-12-06.


This page records the current implementation, security boundaries, and verification entry points for `meshcentral`. User instructions are in the [English README](../README.en.md).

<!-- generated:module-identity:start -->
> Status: current implementation; based on `1.2.4-r10` / `anas.module/v1`.
<!-- generated:module-identity:end -->

## Required modules, capabilities, and contracts

| Dependency | Type | Interface/version |
| --- | --- | --- |
| `traefik` | Module | — |
| `samba_dc` | Module | — |
| `iam` | Capability | `oidc` |
| `relational_database` | Contract | `>=1.0.0 <2.0.0`; `postgres, mariadb` |

## Compose topology

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_meshcentral` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-meshcentral:1.2.4-r10` | `db, traefik` | 5 |
<!-- generated:compose-topology:end -->

### OIDC startup readiness

After generating the runtime configuration and before launching MeshCentral,
the entrypoint requests `MESHCENTRAL_OIDC_DISCOVERY_URL`. Startup continues only
when metadata returns HTTP 200, its issuer matches the binding, and it includes
authorization, token, and JWKS endpoints. The default limit is 300 attempts at
two-second intervals; on timeout, the process fails and the Compose restart
policy retries. This prevents an unavailable IAM Provider from exhausting
MeshCentral's own three discovery attempts and disabling OIDC for the lifetime
of that process.

This wait runs only at container startup. When the server child process exits
at runtime, for example after losing its database connection, MeshCentral's own
parent process relaunches it inside the container without going through the
entrypoint or restarting the container. `patch-native-oidc.js` therefore also
changes upstream's "disable OIDC after three failed discoveries" into an exit
with status 1, and the parent relaunches the process every 5 seconds until the
Provider is ready. The health check fails meanwhile and recovers on its own.
`patch-native-oidc.test.js` covers this branch; a changed upstream anchor fails
the build.

### OIDC-only enforcement

The generated configuration fixes `showPasswordLogin=false` and
`unknownUserRootRedirect=/auth-oidc`. Because upstream only hides the password
form, the image build also uses `enforce-oidc-only.js` to modify the pinned
version's central password authenticator and `handleLoginRequest`: when OIDC
exists and password login is hidden, all local and LDAP password authentication
is rejected, and HTTP password login returns 404. The patch accepts exact
upstream source anchors, so an incompatible version upgrade fails the build
instead of silently losing the server-side guard. LDAPS settings remain for
backend directory provisioning and are not a browser-login or outage fallback.

## Configuration contract

| Path | Type | Constraints | Default | Default source | Environment | Input required | Must resolve | Sensitive | Editability | Effect | Purpose |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `meshcentral.db_name` | string | — | `meshcentral` | `static` | `MESHCENTRAL_DB_NAME` | no | no | no | no: `migrate-meshcentral-database` | `data_migrate` | The database name is materialized when the database is initialized. |
| `meshcentral.db_type` | enum (`auto`, `postgres`, `mariadb`) | — | `auto` | `static` | `MESHCENTRAL_DB_TYPE` | no | no | no | no: `migrate-meshcentral-database` | `data_migrate` | Changing the selected database does not migrate existing MeshCentral data. |
| `meshcentral.domain_prefix` | string | — | `meshcentral` | `static` | `MESHCENTRAL_DOMAIN_PREFIX` | no | no | no | yes | `container_recreate` | No specialized reconciler is declared; recreate the affected container to apply rendered configuration. |
| `meshcentral.iam_protocol` | enum (`auto`, `oidc`) | — | `auto` | `static` | `MESHCENTRAL_IAM_PROTOCOL` | no | no | no | yes | `container_recreate` | The OIDC client registration and generated runtime configuration must be reconciled together. |
| `meshcentral.mps_port` | int | `1..65535` | `4433` | `static` | `MESHCENTRAL_MPS_PORT` | no | no | no | yes | `container_recreate` | No specialized reconciler is declared; recreate the affected container to apply rendered configuration. |

`module.yml` is authoritative for the parameter inventory. The CLI combines defaults, types, required flags, environment mapping, sensitivity, and change executors. Technical docs must not invent additional settable parameters.

## Identity and authorization data flow

Browser authentication is OIDC-only; LDAPS separately provisions users and groups, and local or LDAP password login is rejected. With application filtering, `APP_meshcentral`, `APP_all`, or the administrator group grants access, and the administrator group maps to site-admin.

### Logout boundary

Pinned `1.2.4` uses the upstream RP-logout implementation and the registered post-logout URI. `server-iam-logout-matrix-e2e.sh` must capture provider logout navigation and verify non-empty `state`, local-session invalidation first, and failure of silent central-session recovery; until that passes the status remains “upstream support, integration pending.” This version has no standard front/back-channel receiver, so IAM-to-MeshCentral or browserless bidirectional logout is not declared.

| Capability | Current declaration |
| --- | --- |
| Directory / LDAPS | ldaps (`users, groups`) |
| IAM | oidc |
| Group | `APP_meshcentral` / `APP_all`; provisions groups |
| Directory password writeback | unsupported/not applicable |

There is currently no generic `anas user/group/password` command. Directory-backed modules synchronize through their own mechanisms. Manage users, groups, and directory passwords in Samba AD/LAM or an application with restricted LDAPS password writeback; neither `anas config set` nor `env.<KEY>` is a directory operation.

### Directory attribute changes — implementation

One-to-one with the README's *Directory attribute changes*.

- **Which table and field persist identity**: documents with `type = "user"` in the MeshCentral
  database's `main` table, whose primary key `id` has the form `user//~oidc:<anchor>`. There is no
  second mapping table — **the id is the matching key**.
- **How the matching key is configured**: `meshcentral/configure.js` sets
  `oidc.custom.claims.uuid = SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE`, making upstream build the user id
  from the anchor claim rather than from `sub`; the same file sets `domain.ldapUserKey` to the anchor
  as well, and `config.base.json` carries the same default. The Module therefore requests the anchor
  claim explicitly in `ANAS_IAM_CLIENT__MESHCENTRAL__ATTRIBUTES`, and a Provider that cannot supply it
  must fail closed per `DIRKEY-R-009`.
- **Refreshed at each login**: `name` (display name), `email`, and the site-administrator and access
  authorizations driven by the `groups` claim (`oidc.groups.sync = true`, `revokeAdmin = true`). The
  id is **not** refreshed — by definition it does not change.
- **Which interface performs revocation**: only the Provider's admission decision
  (`oidc.groups.required`). The pinned `1.2.4` has no front-/back-channel logout receiver, so no
  interface acts on **existing sessions** at all.
- **Reconciliation or event-subscription path**: the LDAPS configuration is still present
  (`domain.auth = "ldap"`, `ldapSyncWithUserGroups`), but the OIDC-only patch closes the password login
  form, so the LDAP login path is unreachable; what remains of it is directory users/groups
  provisioning. **The id form of an account created through the LDAP side (presumably
  `user//~ldap:<anchor>`) has not been re-checked**, and therefore neither has whether the two paths
  land on the same id — the current E2E covers the OIDC side only.
- **Where there is no automatic path, the technical obstacle**: a missing receiver. Upstream exposes
  neither an OIDC back-channel logout endpoint nor an externally callable "end sessions by id" API, so
  after disabling a person an administrator must delete or disable the account in the web management
  interface. This is not a missing immutable id — there is one here — it is a missing revocation
  interface.

**`DIRKEY-R-013` projection verdict: unaffected, and already in M2's target shape (`verified`).**
MeshCentral reads the explicit anchor claim and **never reads `sub`**, so switching the subject
identifier to the anchor in M2 is a no-op for it. More usefully, it already runs the "anchor directly
as the in-application user id" shape and is thus a working demonstration of `DIRKEY-R-010`: the anchor
appears in the account id and in administrator views, and never in a login name, a display name, or a
URL path an ordinary user sees. Entry point: both
`test-env/scripts/server-authentik-oidc-login-e2e.sh` and `server-llng-oidc-login-e2e.sh` assert
`mesh_user_id == "user//~oidc:$anchor"` directly, and the same assertion holds under two different
Providers — which also proves the id does not vary with the Provider's `sub` format.

## Management surfaces and secret lifecycle

There is no separate native recovery administrator or `management.local_accounts`; restore IAM and the directory path after an outage.

| Surface ID | URL source | Primary authentication |
| --- | --- | --- |
| `web` | `MESHCENTRAL_DOMAIN_FULL` | `iam` |

This module declares no account managed by `anas admin local`; `credential` and `rotate` are unavailable for it.

### Secret boundaries

- `MESHCENTRAL_OIDC_CLIENT_SECRET`
- `SAMBA_DC_LDAP_BIND_PASSWORD`

Generated values and lifecycle-managed credentials use stable logical keys in workspace `.anas/secrets.yml` (`0600`). It is permission-protected plaintext, not an encrypted vault. Plaintext must not enter README files, locks, logs, or ordinary `config list`. Local-administrator names and secret references live in password-free `.anas/local-admins.yml`; hooks receive plaintext only for the required lifecycle phase. `bcrypt` accounts persist only a hash in runtime configuration, while `plaintext_on_bootstrap` accounts use a `0600` projection at `.anas/runtime-secrets/local-admins/<module>/<id>.password`. Snapshots/backups must keep the secret store, account inventory, and application data at one recovery point.

## Database support

| Item | Value |
| --- | --- |
| Role | Consumer |
| Interfaces | `postgres`, `mariadb` |
| Default | `postgres` |
| Resource | `primary_database` |
| Credential policy | `generated` |
| Deletion policy | `retain` |

The runner creates a dedicated database, principal, and stable generated credential. Changing `db_type` or `db_name` never migrates existing data.

## Environment ownership

### Exports

- `ANAS_IAM_CLIENT__MESHCENTRAL__*`

### Explicit consumes

- `ANAS_IAM_BINDING__MESHCENTRAL__*`
- `ANAS_IAM_PORTAL_URL`
- `ANAS_TLS_CERTS_DIR`
- `ANAS_TLS_INTERNAL_CA_NAME`
- `SAMBA_DC_ADMIN_GROUP_DN`
- `SAMBA_DC_ADMIN_GROUP_NAME`
- `SAMBA_DC_ADMIN_NAME`
- `SAMBA_DC_APP_ALL_DN`
- `SAMBA_DC_APP_FILTER`
- `SAMBA_DC_BASE_APP_DN`
- `SAMBA_DC_BASE_GROUPS_ROLE_DN`
- `SAMBA_DC_BASE_USERS_DN`
- `SAMBA_DC_GROUP_CLASS_FILTER`
- `SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE`
- `SAMBA_DC_LDAPS_SERVER_URL_PORT`
- `SAMBA_DC_LDAP_BIND_DN`
- `SAMBA_DC_USER_CLASS_FILTER`
- `SAMBA_DC_USER_DISPLAY_NAME`
- `SAMBA_DC_USER_EMAIL`
- `SAMBA_DC_USER_ENABLED_FILTER`
- `SAMBA_DC_USER_LOGIN_ATTRS`
- `TRAEFIK_BASE_PORT`
- `TRAEFIK_DOMAIN`
- `TRAEFIK_DOMAIN_FULL`
- `TRAEFIK_HOSTNAME`
- `SAMBA_DC_LDAP_BIND_PASSWORD`

The dependency closure does not grant every environment value. Sensitive values enter this module's hook/container scope only through ownership or an explicit `config.consumes` claim.

## Hooks, changes, and rollback

- Hook command: `go run ./hook`
- `credential_rotate`, `data_migrate`, and `immutable` are blocked from ordinary edits; the declared lifecycle operation must update persistent application state.
- A local-administrator rotation commits the generated secret only after the module handler succeeds; failure keeps or restores the old application credential.

## Tests and implementation locations

- [`main_test.go`](../hook/main_test.go)
- `enforce-oidc-only.test.js` verifies that the pinned-source patch fails closed.
- The Authentik and LLNG OIDC E2Es share `server-meshcentral-oidc-only-e2e-lib.sh`; they verify the anonymous redirect, hidden password mode, a 404 password POST, and then complete a real OIDC login.
- [`module.yml`](../module.yml)
- [`docker-compose.yml`](../docker-compose.yml)

## Real client IP

The startup script resolves Traefik's current address and writes it to MeshCentral `settings.tlsOffload`. MeshCentral accepts offload and forwarded information only from that exact proxy peer, so web auditing uses the real access address. MPS is a separate direct TCP entrypoint and does not use HTTP forwarded headers.

## Current limitations

Do not describe LDAPS provisioning as browser LDAPS login.

## Application catalog

Personnel entry metadata is declared in module.yml applications, including zh-CN/en text, a stable URL
source, categories and permission facts. Runner generates seven PNG sizes and an immutable deployment
catalog; only explicitly declared IAM consumers receive it. Local-auth entry visibility does not protect
the target URL. Native IAM display limitations and end-to-end acceptance are tracked in the
[catalog design](/architecture/app-catalog-design).

### Application icon provenance

`applications.icons.source` declares the 512px PNG. `assets/icon-source.json` records the official URL, original digest, redraw status and generation inputs; original artwork is retained alongside it. `node scripts/application-themes.mjs --check` verifies provenance and the original/minimal packages. Use `--render` after changing vector artwork; runtime code never loads SVG or downloads remote images. The global theme uses the shared catalog; personal themes affect the portal only.


## Current OIDC logout fix candidate

Upstream 1.2.4 changes the shared logout endpoint with each login's TokenSet and logs that URL and the complete configuration. This can mix session hints and expose tokens or client secrets in logs. `protect-oidc-logout.js` retains the discovered endpoint and removes these sensitive log paths. Source drift or repeated patching fails the build. The patch, syntax and fail-closed checks passed against the npm integrity-verified 1.2.4 source.

The candidate patches native OIDC login, decrypted-cookie checks, control and relay WebSockets. `oidc-session.js` retains native `user/<domain>/~oidc:<anchor>` identities and session random value `x`, without name/email fallback. Ordinary notifications revoke the exact sid; policy events retain the original cutoff and acknowledge only after affected connections close. `oidc-state.js` atomically stores hashed references and fails closed on corruption, replacement or write failure. Unknown legacy cookies require fresh login. Policy cutoffs also invalidate older native sharing capabilities.

`/anas-oidc/backchannel-logout` uses the new pinned dependency `jose 6.2.4` for RS256/ES256 signatures, exact issuer/client, token lifetime, jti, events and negotiated CAEP subject binding. It reuses discovery's HTTPS JWKS in the existing process. `/logout` durably revokes the local session before using the cached IAM endpoint; `/anas-oidc/logout-callback` binds single-use state to both the signed anonymous native cookie and a Secure/HttpOnly/Lax browser cookie for 300 seconds. A newer authenticated session is preserved with a 409 response.

Public native cookies require Secure, the exact Traefik address configures both TLS offload and trustedProxy, and native sessions last two hours. The loopback-only `/anas-oidc/health` checks initialization and private state without creating a login cookie. `NODE_EXTRA_CA_CERTS` adds the internal CA while retaining system trust.

Function-level tests cover real RSA/EC signatures, private state and restart, old cookies/relays, connection termination, browser-bound state and storage failures. Patching the complete pinned npm source and syntax-checking all five modified JS files passed. Formal image builds, native cookies/device relays with both providers and architecture acceptance remain pending. Run `bash test-env/scripts/meshcentral-oidc-revocation-unit.sh`; it installs the pinned JOSE dependency in a temporary directory and runs the relevant Node/Hook tests.
