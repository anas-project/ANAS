# LDAP Account Manager technical implementation

This page records the current implementation, security boundaries, and verification entry points for `lam`. User instructions are in the [English README](../README.en.md).

<!-- generated:module-identity:start -->
> Status: current implementation; based on `9.6.0-r10` / `anas.module/v1`.
<!-- generated:module-identity:end -->

## Required modules, capabilities, and contracts

| Dependency | Type | Interface/version |
| --- | --- | --- |
| `traefik` | Module | — |
| `samba_dc` | Module | — |

## Compose topology

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_lam` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-lam:9.6.0-r10` | `traefik` | 1 |
<!-- generated:compose-topology:end -->

## Configuration contract

| Path | Type | Constraints | Default | Default source | Environment | Input required | Must resolve | Sensitive | Editability | Effect | Purpose |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `lam.admin_password` | string | — | — | `generated` | `LAM_ADMIN_PASSWORD` | no | yes | yes | yes | `container_recreate` | LAM configuration is generated when the container starts. |
| `lam.domain_prefix` | string | — | `lam` | `static` | `LAM_DOMAIN_PREFIX` | no | no | no | yes | `container_recreate` | The proxy route is generated from the domain. |
| `lam.language` | string | — | — | `inherited` | `LAM_LANGUAGE` | no | yes | no | yes | `container_recreate` | The BCP 47 language is matched to a LAM-supported POSIX locale when the container starts. |

`module.yml` is authoritative for the parameter inventory. The CLI combines defaults, types, required flags, environment mapping, sensitivity, and change executors. Technical docs must not invent additional settable parameters.

## Identity and authorization data flow

LAM works directly over LDAPS. Operators sign in with their own directory username and password. `Admins` admits the full management UI, while AD ACLs remain authoritative for actual writes. LAM can create, disable, and manage users and groups, and can reset ordinary directory passwords when the operator's ACLs allow it.

| Capability | Current declaration |
| --- | --- |
| Directory / LDAPS | ldaps |
| IAM | unsupported/not applicable |
| Group | `APP_lam` / `APP_all` |
| Directory password writeback | uses the signed-in operator's LDAPS identity, limited by AD ACLs |

There is currently no generic `anas user/group/password` command. Directory-backed modules synchronize through their own mechanisms. Manage users, groups, and directory passwords in Samba AD/LAM or an application with restricted LDAPS password writeback; neither `anas config set` nor `env.<KEY>` is a directory operation.

### Directory attribute changes — implementation

One-to-one with the README's *Directory attribute changes*.

- **Which table and field persist identity**: none. LAM has no database and writes no user records;
  the logged-in state keeps only the bound DN in PHP session storage, and a container restart voids
  all of it.
- **Matching key**: there is no persistent matching key. Every login is driven by the
  `loginMethod = 'search'` that `lam/configure.php` writes out: search with
  `loginSearchDN`/`loginSearchPassword` (a restricted service account) using `loginSearchFilter`,
  which is
  `(&(objectCategory=person)(objectClass=user)(!(userAccountControl:1.2.840.113556.1.4.803:=2))(sAMAccountName=%USER%)(memberOf:1.2.840.113556.1.4.1941:=<SAMBA_DC_ADMIN_GROUP_DN>))`,
  then re-bind as the DN found, with the operator's own password.
- **Refreshed at each login**: everything — there is no cache to refresh. Managed objects' attributes
  are read from LDAPS on every page request.
- **Which interface performs revocation**: the login filter itself, whose three conditions must all
  hold (account enabled, `sAMAccountName` matches, recursive `Admins` member). Directory write
  permissions are separately adjudicated server-side by the operator's own AD ACLs; LAM does not
  decide them on their behalf.
- **Reconciliation or event-subscription path**: not needed. LAM keeps no directory replica and falls
  outside the
  [directory event subscription requirement](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/directory-event-subscription.md).
- **Technical obstacle**: none. This Module needs no immutable identity key because it has no
  persistent state to bind one to.

**`DIRKEY-R-002` compliance**: compliant, by way of having no persistent identity key. The test
"does this key change when the directory renames someone" degenerates here to "there is no such key",
so no label can be mistaken for an identity. The `sAMAccountName` appears only in the login search,
which is the "login and search" use `DIRKEY-R-001` explicitly permits.

**`DIRKEY-R-013` projection verdict: not applicable.** This Module is not an OIDC/SAML Consumer
(`module.yml` declares no `iam`), consumes no subject identifier, and is entirely unaffected by the M2
switch.

## Management surfaces and secret lifecycle

`admin_password` protects LAM configuration/profile editing; it is not a normal directory administrator password and is not yet modeled as `management.local_accounts`.

This module declares no account managed by `anas admin local`; `credential` and `rotate` are unavailable for it.

### Secret boundaries

- `LAM_ADMIN_PASSWORD`
- `SAMBA_DC_LDAP_BIND_PASSWORD`

Generated values and lifecycle-managed credentials use stable logical keys in workspace `.anas/secrets.yml` (`0600`). It is permission-protected plaintext, not an encrypted vault. Plaintext must not enter README files, locks, logs, or ordinary `config list`. Local-administrator names and secret references live in password-free `.anas/local-admins.yml`; hooks receive plaintext only for the required lifecycle phase. `bcrypt` accounts persist only a hash in runtime configuration, while `plaintext_on_bootstrap` accounts use a `0600` projection at `.anas/runtime-secrets/local-admins/<module>/<id>.password`. Snapshots/backups must keep the secret store, account inventory, and application data at one recovery point.

## Database support

This module neither consumes nor provides a relational-database contract.

## Environment ownership

### Exports

—

### Explicit consumes

- `ANAS_TLS_CERTS_DIR`
- `ANAS_TLS_INTERNAL_CA_NAME`
- `SAMBA_DC_ADMIN_GROUP_DN`
- `SAMBA_DC_BASE_COMPUTERS_DN`
- `SAMBA_DC_BASE_DN`
- `SAMBA_DC_BASE_GROUPS_DN`
- `SAMBA_DC_BASE_USERS_DN`
- `SAMBA_DC_DOMAIN`
- `SAMBA_DC_LDAP_BIND_DN`
- `SAMBA_DC_LDAP_BIND_PASSWORD`
- `SAMBA_DC_LDAPS_SERVER_URL`

The dependency closure does not grant every environment value. Sensitive values enter this module's hook/container scope only through ownership or an explicit `config.consumes` claim.

## Hooks, changes, and rollback

- Hook command: `go run ./hook`
- `credential_rotate`, `data_migrate`, and `immutable` are blocked from ordinary edits; the declared lifecycle operation must update persistent application state.
- A local-administrator rotation commits the generated secret only after the module handler succeeds; failure keeps or restores the old application credential.

## Tests and implementation locations

- [`main_test.go`](../hook/main_test.go)
- [`module.yml`](../module.yml)
- [`docker-compose.yml`](../docker-compose.yml)

## Real client IP

The custom image enables Apache `mod_remoteip`. Startup configuration maps `X-Forwarded-For` to Apache's client address while trusting only the Traefik host and explicit upstream proxies, so LAM web logs and behavior based on `REMOTE_ADDR` do not record a Docker bridge address.

## Current limitations

The main login is unavailable when the directory is down; there is currently no recovery entry managed by `anas admin local`.

## Application catalog

Personnel entry metadata is declared in module.yml applications, including zh-CN/en text, a stable URL
source, categories and permission facts. Runner generates seven PNG sizes and an immutable deployment
catalog; only explicitly declared IAM consumers receive it. Local-auth entry visibility does not protect
the target URL. Native IAM display limitations and end-to-end acceptance are tracked in the
[catalog design](/architecture/app-catalog-design).

### System-managed primary mail

Native windowsUser settings hide `mail`, otherMailbox and proxyAddresses inputs; the user list still displays mail. LAM-created personnel receive the primary address through the Samba directory worker after the Add event (with periodic reconciliation as a fallback). Unlike portal creation, this is not part of LAM’s Add transaction. Mail values and the suffix are system-managed; an address does not prove that a mailbox or mail service is active. Direct LDAP tools and LAM configuration administrators remain privileged and must respect this directory policy.

### Application icon provenance

`applications.icons.source` declares the 512px PNG. `assets/icon-source.json` records the official URL, original digest, redraw status and generation inputs; original artwork is retained alongside it. `node scripts/application-themes.mjs --check` verifies provenance and the original/minimal packages. Use `--render` after changing vector artwork; runtime code never loads SVG or downloads remote images. The global theme uses the shared catalog; personal themes affect the portal only.
