# NetBird technical implementation

This page records the current implementation, security boundaries, and verification entry points for `netbird`. User instructions are in the [English README](../README.en.md).

<!-- generated:module-identity:start -->
> Status: current implementation; based on `0.76.1-r7` / `anas.module/v1`.
<!-- generated:module-identity:end -->

## Required modules, capabilities, and contracts

| Dependency | Type | Interface/version |
| --- | --- | --- |
| `traefik` | Module | — |
| `eturnal` | Module | — |
| `iam` | Capability | `oidc` |

## Compose topology

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_dashboard` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-mirror-netbird-dashboard:2.90.9` | `traefik` | 0 |
| `anas_management` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-netbird-management:0.76.1-r7` | `traefik` | 2 |
| `anas_relay` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-mirror-netbird-relay:0.76.1` | `traefik` | 0 |
| `anas_signal` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-mirror-netbird-signal:0.76.1` | `traefik` | 1 |
<!-- generated:compose-topology:end -->

## Configuration contract

| Path | Type | Constraints | Default | Default source | Environment | Input required | Must resolve | Sensitive | Editability | Effect | Purpose |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `netbird.domain_prefix` | string | — | `netbird` | `static` | `NETBIRD_DOMAIN_PREFIX` | no | no | no | yes | `container_recreate` | No specialized reconciler is declared; recreate the affected container to apply rendered configuration. |
| `netbird.iam_protocol` | enum (`auto`, `oidc`) | — | `auto` | `static` | `NETBIRD_IAM_PROTOCOL` | no | no | no | yes | `container_recreate` | The OIDC issuer and client configuration change together. |

`module.yml` is authoritative for the parameter inventory. The CLI combines defaults, types, required flags, environment mapping, sensitivity, and change executors. Technical docs must not invent additional settable parameters.

## Identity and authorization data flow

It declares an OIDC consumer and application group; administrator-role mapping and directory revocation remain release blockers, and LLNG rejects registration.

### Logout boundary

Pinned Dashboard `2.90.9` drives RP logout from the discovery endpoint. The unified browser matrix must verify `state`, Dashboard-local session invalidation first, central IAM-session termination, and failure of silent recovery; until then its status is “upstream support, integration pending.” This version exposes no standard front/back-channel receiver, so IAM-to-NetBird logout is not declared.

| Capability | Current declaration |
| --- | --- |
| Directory / LDAPS | unsupported/not applicable |
| IAM | oidc |
| Group | `APP_netbird` / `APP_all` |
| Directory password writeback | unsupported/not applicable |

There is currently no generic `anas user/group/password` command. Directory-backed modules synchronize through their own mechanisms. Manage users, groups, and directory passwords in Samba AD/LAM or an application with restricted LDAPS password writeback; neither `anas config set` nor `env.<KEY>` is a directory operation.

### Directory attribute changes — implementation

One-to-one with the README's *Directory attribute changes*.

- **Which table and field persist identity**: NetBird management's own data store (`users.id`),
  whose value is the ID Token `sub` = `anasIdentityAnchor`. The Module keeps no directory replica and
  no mapping table.
- **How the matching key is configured**: `hook/main.go` publishes the mandatory attribute
  `sub:anasIdentityAnchor:1` and renders `NETBIRD_AUTH_USER_ID_CLAIM=sub`, which
  `management.json.envsubst` substitutes into `AuthUserIDClaim`.
- **Token source**: pinned `0.76.1` HTTP API and gRPC login accept only JWTs with
  `aud=AUTH_AUDIENCE`. LLNG issues opaque access tokens by default, so the Hook renders
  `NETBIRD_TOKEN_SOURCE=idToken` (Dashboard) and `NETBIRD_AUTH_PKCE_USE_ID_TOKEN=true` (the
  `netbird up` PKCE flow). The CLI callback `http://localhost:53000` is registered with the IAM and
  rendered as `NETBIRD_AUTH_PKCE_REDIRECT_URL` from one constant. Upstream hands the PKCE configuration,
  including the client secret, to every client, and the Dashboard carries it in its browser
  configuration; the secret cannot be treated as confidential.
- **Refreshed at each login**: nothing. `management/server/account.go` reads the JWT `email` and
  `name` only when `NewRegularUser`/`newAccount` creates the user; later logins update only the last
  login time.
- **Roles**: `newAccount` makes the first user the owner; later users get `user`, and new accounts
  default to `UserApprovalRequired=true`. Upstream has no claim-to-role configuration; the directory
  administrator group is not projected into a NetBird role.
- **Which interface performs revocation**: only the Provider's admission. The pinned version has no
  IAM→Module notification endpoint and management does no token introspection. The only complete
  revocation primitive is an administrator blocking the user (`PUT /api/users/{id}`): `SaveOrAddUsers`
  in `user.go` expires all of the user's peers, and `permissions.ValidateUserPermissions` refuses their
  JWT and PAT requests. The Module holds no administrator credential to call it and has no directory
  event source.
- **Peers and long-lived credentials**: SSO-enrolled peers carry a `UserID` and follow the account's
  `PeerLoginExpiration` (on by default for new accounts, 24 hours); setup-key peers have an empty
  `UserID` and never expire. Only owner/admin/network_admin roles hold `modules.Pats` permissions;
  PATs last up to 365 days.
- **Reconciliation or event-subscription path**: none.

**`DIRKEY-R-010`/`DIRKEY-R-013` projection verdict (pinned `0.76.1` and Dashboard `2.90.9` source
re-reviewed 2026-12-03): no anchor projection into ordinary users' URLs.** The 2026-10-03 verdict
assumed `GetAllPATs` lets an ordinary user read their own tokens, but it first calls
`ValidateUserPermissions(…, modules.Pats, …)`, and the ordinary `user` role in
`permissions/roles/user.go` is denied for every module; upstream's `Test_PATs_GetAll` integration test
also expects ordinary users to fail. The Dashboard shows the profile entry `/team/user?id=<id>`
(`UserDropdown.tsx`) only in the unrestricted view, and new accounts default to
`RegularUsersViewBlocked=true`. The anchor therefore appears only in administrator-view URLs, API
paths, and API response bodies, which `DIRKEY-R-010` allows as management views. The verdict depends
on administrators keeping that setting on; turning it off creates the projection. The Module does not
enforce the setting automatically (that would need a direct management-database write or a patched
image). This is source call-path evidence without host E2E yet.

**Both the Casdoor and LLNG combinations are rejected**: the directory administrator-role mapping
and the directory revocation of Dashboard tokens, SSO peers, and PATs are missing. Measured on nans on
2026-12-04 with Casdoor (the guard was lifted in the test copy only; LLNG gave the same result): the
first application-group user became owner under the anchor; a directory administrator stayed a
pending `user` and got 403; about 9 seconds after directory revocation new logins were refused, but
the existing Dashboard ID token and PAT still returned 200 on management APIs until the ID token
expires; blocking the user inside NetBird made both return 403 at once. The gap is on the NetBird
side, independent of the IAM provider. Closing the gap needs one of:

1. A patched management build (from the pinned source): add a back-channel/CAEP receiver that blocks
   the user as the system initiator on directory revocation, unblocks on re-admitted login, and syncs
   the administrator role from a claim. High complexity: a maintained Go source patch and build chain,
   plus telling ordinary logout apart from directory revocation and recovering from failed
   block/unblock.
2. A new synchronisation service in the Module: hold a NetBird service-user PAT, subscribe to
   directory events, and call the management API to block/unblock and set roles. Medium-to-high
   complexity: a new standalone service, a long-lived administrator credential and its bootstrap, and
   state in two places that needs reconciliation.

Both need user confirmation before implementation. The Casdoor hook now states the measured reason
above; the Authelia hook still rejects NetBird with the old projection reason.

## Management surfaces and secret lifecycle

There is no supported private recovery administrator or documented IAM-bypass entry.

This module declares no account managed by `anas admin local`; `credential` and `rotate` are unavailable for it.

### Secret boundaries

- `ANAS_IAM_CLIENT__NETBIRD__CLIENT_SECRET`
- `NETBIRD_DATASTORE_ENC_KEY`
- `NETBIRD_RELAY_AUTH_SECRET`
- `TURN_SECRET`

`credentials.consumes` explicitly binds `TURN_SECRET` to `eturnal.secret`.
The declaration is frozen into the deployment and creates an
Eturnal-to-NetBird activation edge. NetBird consumes separate candidate and
previous projections; it neither owns the credential nor implements its
reconcile handler.

Generated values and lifecycle-managed credentials use stable logical keys in workspace `.anas/secrets.yml` (`0600`). It is permission-protected plaintext, not an encrypted vault. Plaintext must not enter README files, locks, logs, or ordinary `config list`. Local-administrator names and secret references live in password-free `.anas/local-admins.yml`; hooks receive plaintext only for the required lifecycle phase. `bcrypt` accounts persist only a hash in runtime configuration, while `plaintext_on_bootstrap` accounts use a `0600` projection at `.anas/runtime-secrets/local-admins/<module>/<id>.password`. Snapshots/backups must keep the secret store, account inventory, and application data at one recovery point.

## Database support

This module neither consumes nor provides a relational-database contract.

## Environment ownership

### Exports

- `ANAS_IAM_CLIENT__NETBIRD__*`

### Explicit consumes

- `ANAS_TLS_CERTS_DIR`
- `ANAS_TLS_INTERNAL_CA_NAME`
- `NETBIRD_SIGNAL_PORT`
- `SAMBA_DC_ADMIN_GROUP_NAME`
- `SAMBA_DC_APP_FILTER`
- `TRAEFIK_BASE_PORT`
- `TRAEFIK_HOSTNAME`
- `TURN_DOMAIN_PORT`
- `ANAS_IAM_BINDING__NETBIRD__*`
- `TURN_SECRET`

The dependency closure does not grant every environment value. Sensitive values enter this module's hook/container scope only through ownership or an explicit `config.consumes` claim.

## Hooks, changes, and rollback

- Hook command: `go run ./hook`
- Eturnal's credential ready barrier completes before this Module starts;
  NetBird is not started when owner verification fails.
- `credential_rotate`, `data_migrate`, and `immutable` are blocked from ordinary edits; the declared lifecycle operation must update persistent application state.
- A local-administrator rotation commits the generated secret only after the module handler succeeds; failure keeps or restores the old application credential.

## Tests and implementation locations

- [`main_test.go`](../hook/main_test.go)
- [`module.yml`](../module.yml)
- [`docker-compose.yml`](../docker-compose.yml)

## Real client IP

Management startup resolves Traefik and writes its exact `/32` plus explicit upstream proxies to `ReverseProxy.TrustedHTTPProxies`. Resolution failure prevents startup; the module neither relies on positional `TrustedHTTPProxiesCount` inference nor trusts the whole Docker private network. Dashboard, Signal, and Relay do not consume access IPs, so Traefik's JSON access log is the boundary record.

## Current limitations

Status is `developing` and it is excluded from recommended deployments.

## Application catalog

Personnel entry metadata is declared in module.yml applications, including zh-CN/en text, a stable URL
source, categories and permission facts. Runner generates seven PNG sizes and an immutable deployment
catalog; only explicitly declared IAM consumers receive it. Local-auth entry visibility does not protect
the target URL. Native IAM display limitations and end-to-end acceptance are tracked in the
[catalog design](/architecture/app-catalog-design).

### Application icon provenance

`applications.icons.source` declares the 512px PNG. `assets/icon-source.json` records the official URL, original digest, redraw status and generation inputs; original artwork is retained alongside it. `node scripts/application-themes.mjs --check` verifies provenance and the original/minimal packages. Use `--render` after changing vector artwork; runtime code never loads SVG or downloads remote images. The global theme uses the shared catalog; personal themes affect the portal only.
