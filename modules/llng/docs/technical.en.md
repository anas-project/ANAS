# LemonLDAP::NG technical implementation

When an application restricts admission by group, LLNG also allows the platform administrator group and deduplicates group names.

This page records the current implementation, security boundaries, and verification entry points for `llng`. User instructions are in the [English README](../README.en.md).

<!-- generated:module-identity:start -->
> Status: current implementation; based on `2.23.4-r21` / `anas.module/v1`.
<!-- generated:module-identity:end -->

The upstream version was updated to 2.23.4 on 2026-10-23. Host testing exposed a startup race:
closing the `ping` pipe after its first line could abort client registration under `pipefail`.
The Module now consumes the complete output and still fails when address lookup fails; no LLNG
upstream source is patched. New-version results and the historical baseline are recorded separately
in the [password-change plan](../dev-docs/plans/llng-password-change.md).

## Required modules, capabilities, and contracts

The directory subscriber reuses native Perl session and OIDC signing APIs in the LLNG image;
it adds no runtime dependency. `anas_llng_dirwatch` runs as UID 33 with read-only Samba events
and LLNG configuration, and separate durable cursor, pending notifications and health files.
It debounces for two seconds, calls at most once every five seconds and reconciles every
300 seconds. The healthy-dependency target is revocation within 60 seconds; host acceptance
is still pending. Notifications are durably saved before native grants are removed. Only
HTTP 200/204 acknowledges a native back-channel logout. The cursor advances once the plan is
durable; a failing receiver stays in `pending.json` and retries with backoff from 5 s doubling to
5 min, without blocking other accounts or later directory events. A corrupt cursor triggers full
reconciliation; corrupt pending notifications require recovery, not silent deletion.
Consumers without background logout remain visibly pending by default.
`llng.background_logout_exceptions` explicitly lists accepted OIDC client IDs, comma-separated
and empty by default (for example `vikunja`). Only clients without a background receiver may
record a durable limitation in `pending.json.limitations` and health `limited_clients` after
native grants are revoked, allowing the event cursor to advance. Their application sessions
can remain valid. Errors from a configured receiver always remain pending and retry. This
setting does not provide logout support or exempt other OIDC clients; an upgraded client
with a receiver automatically receives real notifications. A SAML SP (browser-only SLO) and a
session from before identity anchors have no background channel either: after the central
session and grants are revoked, such items are recorded in `limitations` as `saml` or
`legacy-identity` and logged, instead of staying pending forever and failing the health check.
The SP's own session can remain valid. See the
[implementation plan](../dev-docs/plans/llng-production-readiness.md) for actual results.

Public Nginx access logs include only address, time, method, path, status and byte count,
omitting query strings and Referer headers. Built-in Nginx request error logging embeds
unredacted URLs, so public virtual hosts disable it; safe access statuses and native LLNG
service errors remain available. Use the default `warn` level in production: upstream debug
logging can print protocol tokens.

The main container returns 503 during configuration; a shared read-only readiness marker
prevents the subscriber from using an incomplete client registry. Both containers verify
LDAPS certificates against the configured CA file mounted under `/certs/`.

Branding uses native `portalCustomCss`, `portalCustomJs`, `portalMainLogo` and `portalFavicon`
without copying authentication or password forms. The hook projects the catalog palette and
prefers its frozen hidden user_portal icon, then the LLNG administration icon, with the existing
ANAS portal mark as fallback. Palette values use the shared theme validator.
The portal's `theme=dark/default` navigation updates the authentication origin's local preference;
direct visits default to system appearance, with light, dark and system controls. Storage remains
origin-specific, so portal navigation carries the current appearance. LLNG continues to own form
tokens, password policy and protocol redirects. Browser language and narrow-screen results belong
to the readiness plan.

| Dependency | Type | Interface/version |
| --- | --- | --- |
| `traefik` | Module | — |
| `samba_dc` | Module | — |
| `relational_database` | Contract | `>=1.0.0 <2.0.0`; `postgres, mariadb` |
| `iam` | Provides capability | `oidc, saml` |

## Compose topology

The image fixes public Perl modules, configuration templates and SQL templates to 0644, theme
directories to 0755 and assets to 0644. This keeps them readable by `www-data` when built from
a private source bundle. Private runtime configuration retains its existing permissions. The
directory watcher explicitly consumes Lego's `ANAS_TLS_TRUST_BUNDLE_NAME` for its public trust bundle.

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_llng` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-llng:2.23.4-r21` | `traefik, db` | 8 |
| `anas_llng_dirwatch` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-llng:2.23.4-r21` | `traefik, db` | 4 |
<!-- generated:compose-topology:end -->

## Configuration contract

| Path | Type | Constraints | Default | Default source | Environment | Input required | Must resolve | Sensitive | Editability | Effect | Purpose |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `llng.background_logout_exceptions` | string | — | `""` | `static` | `LLNG_BACKGROUND_LOGOUT_EXCEPTIONS` | no | no | no | yes | `container_recreate` | Explicitly accepted OIDC client IDs without background logout, comma-separated; existing application sessions may remain valid. |
| `llng.db_name` | string | — | `lemonldap_ng` | `static` | `LLNG_DB_NAME` | no | no | no | yes | `container_recreate` | No specialized reconciler is declared; recreate the affected container to apply rendered configuration. |
| `llng.db_type` | enum (`auto`, `postgres`, `mariadb`) | — | `auto` | `static` | `LLNG_DB_TYPE` | no | no | no | no: `migrate-llng-database` | `data_migrate` | Existing LLNG data must be migrated explicitly. |
| `llng.domain_prefix` | string | — | `auth` | `static` | `LLNG_DOMAIN_PREFIX` | no | no | no | yes | `reconcile` | SAML/OIDC metadata, clients, and proxy routes must change together. |
| `llng.enable_test` | bool | — | `true` | `static` | `LLNG_ENABLE_TEST` | no | no | no | yes | `container_recreate` | No specialized reconciler is declared; recreate the affected container to apply rendered configuration. |
| `llng.log_level` | string | — | `warn` | `static` | `LLNG_LOG_LEVEL` | no | no | no | yes | `container_recreate` | No specialized reconciler is declared; recreate the affected container to apply rendered configuration. |
| `llng.manager_domain_prefix` | string | — | `auth-manager` | `static` | `LLNG_MANAGER_DOMAIN_PREFIX` | no | no | no | yes | `container_recreate` | No specialized reconciler is declared; recreate the affected container to apply rendered configuration. |
| `llng.test_domain_prefix` | string | — | `auth-test` | `static` | `LLNG_TEST_DOMAIN_PREFIX` | no | no | no | yes | `container_recreate` | No specialized reconciler is declared; recreate the affected container to apply rendered configuration. |
| `llng.workers` | int | — | `2` | `static` | `LLNG_WORKERS` | no | no | no | yes | `container_recreate` | No specialized reconciler is declared; recreate the affected container to apply rendered configuration. |

`module.yml` is authoritative for the parameter inventory. The CLI combines defaults, types, required flags, environment mapping, sensitivity, and change executors. Technical docs must not invent additional settable parameters.

## Identity and authorization data flow

Samba AD supplies users and groups. The Portal authenticates against the directory, and IAM publishes OIDC/SAML endpoints and group attributes to consumers. `Admins` may enter the Manager.
The OIDC issuer preserves the trailing slash returned by pinned `2.23.4` discovery, which consumers must compare exactly; the discovery URL remains `/.well-known/openid-configuration` below the Portal root. Every OIDC consumer also receives `OIDC_END_SESSION_URL`, the discovery `end_session_endpoint` (`<portal>/oauth2/logout`), for logout-return settings such as Immich that need an explicit endpoint.

### Application-session logout

For pinned `2.23.4`, `render_env` maps the generic OIDC logout contract to `oidcRPMetaDataOptionsLogoutUrl`, `LogoutType=back`, and `LogoutSessionRequired=1`. `PostLogoutRedirectUris` and bypass-confirm serve only RP-initiated logout and do not replace back-channel notification. SAML imports the SLS and keeps `SignSLOMessage=1`; Redirect and POST guarantee only browser-mediated SLO. The startup script deletes the complete OIDC RP/exported-variable and SAML SP registries before rebuilding the current client contract, so old endpoints and opposite-protocol configuration cannot survive.

| Capability | Current declaration |
| --- | --- |
| Directory / LDAPS | ldaps authentication/search (`users, groups`) |
| IAM | provider: oidc, saml |
| Group | `Admins` + Consumer `APP_*` |
| Directory password writeback | restricted password-bind identity |

There is currently no generic `anas user/group/password` command. Directory-backed modules synchronize through their own mechanisms. Manage users, groups, and directory passwords in Samba AD/LAM or an application with restricted LDAPS password writeback; neither `anas config set` nor `env.<KEY>` is a directory operation.

### Native Passkeys

Native OIDC `oidcServiceMetaDataAmrRules` publishes signed `amr` from the actual first factor: `pwd` for AD and `webauthn` for WebAuthn. Authentication level alone no longer implies a password login. The user portal trusts this evidence only in a verified ID token.

`authentication.jq` enables native Choice on fresh and persisted configurations: AD passwords and
WebAuthn first factors. Debian's `libauthen-webauthn-perl` supplies the upstream verifier; no upstream
authentication code is patched. Credentials require discoverable keys and user verification (device
PIN or biometrics). Native device management supports multiple authenticators and revocation.

Persistent credentials use `anasIdentityAnchor` as `whatToTrace`. The Passkey branch looks up this
immutable AD identity, while password login uses the login name and pages display `displayName`.
The persistent table indexes WebAuthn user handles. Historical preferences keyed by usernames before
this feature are not migrated automatically; preserve the database and configuration in upgrade backups.

GrantSession rejects missing anchors, disabled/locked accounts and account expiry. Password expiry
and `pwdLastSet=0` do not block an existing Passkey. Registration does not require a second factor after
password login. If every authenticator is lost, a valid AD password can revoke old devices and enroll
replacements. Otherwise use existing AD password recovery; no independent recovery administrator is added.
See the [readiness plan](../dev-docs/plans/llng-production-readiness.md) for actual acceptance status.

Native device removal requires a nonempty activation rule; `0 == 1` keeps its controls available
without imposing a second factor. Per-process and local session caches are disabled so consecutive
registrations across workers cannot overwrite a new device using an old list, and deleted sessions
take effect immediately. Resource measurements include the additional database reads. The default
is two workers, adjustable with `workers`.

### Return address of protected sites

The LLNG handler protects the Manager and the test site and builds the address to return to after
sign-in. Nginx listens only on port 80 inside the container and `HTTP_HOST` carries no port, so on
every start `authentication.jq` takes the public HTTPS port from `LLNG_DOMAIN_FULL` and writes it to
the native `port` option, or 443 when the address has none. Port 443 is omitted from the return address.

### Configuration-cache reload

After restoring Nginx runtime files, the entrypoint creates a `/reload` virtual host listening
only on `127.0.0.1:8089`, using the existing FastCGI server's `LLTYPE=reload`. No port is
published or externally routed. Both the fresh template and every persisted-config rebuild
point reload URLs there. Startup writes `/run/llng-configured` only after the final CLI cache
update and HTTP reload succeed, avoiding a healthy marker while workers serve an old RP registry.
Initialization also waits for workers through the separate loopback reload endpoint. Every public
Portal/Manager request returns 503 until ready, including requests through a loopback reverse proxy.
This follows the [upstream reload mechanism](https://www.lemonldap-ng.org/documentation/latest/configlocation.html)
and limits access with a loopback listener rather than exposing the Manager API.

### Directory attribute changes — implementation

LLNG authenticates Samba AD directly without a user replica. `sessions`, `psessions`,
`samlsessions`, `oidcsessions` and `cassessions` use session IDs as primary keys;
`_whatToTrace` and related fields are indexed search fields. `authentication.jq` sets the final
`whatToTrace=anasIdentityAnchor` for persistent credentials and Manager searches. Human labels still
use the directory display name. `ldapExportedVars` loads directory attributes on fresh authentication;
existing sessions may retain old values.

r12's `llng-config.sh` explicitly sets
`oidcRPMetaDataOptionsUserIDAttr=anasIdentityAnchor` while rebuilding every RP. In pinned
`2.23.4-1`, `Lib/OpenIDConnect.pm::getUserIDForRP` falls back to `whatToTrace` only if the
configuration option is empty. With the anchor option set it directly reads that session
variable. Authorization-code issuance, `_generateIDToken` and logout in
`Issuer/OpenIDConnect.pm`, plus `Lib/OpenIDConnect.pm::buildUserInfoResponse`, use this
method. Online refresh sessions save `_oidc_logout_sub` for subsequent logout notifications.
Refresh and access tokens may be opaque session IDs; they need not be JWTs containing `sub`.

**Upgrade breaking change (user decision 2026-12-07):** r9 and earlier issued the username as the OIDC
`sub`; r12 switched it to `anasIdentityAnchor`, and from r15 the Hook rejects mapping `sub` to any other
attribute. After upgrading from the released 2.23.2-r9, applications that match accounts by `sub` (such as
Vikunja) see a new subject and create a new account instead of reusing the old one. The upgrade does not
migrate application accounts; an administrator must re-link or merge the old accounts in each application.
LLNG's own configuration, database, central sessions and signing keys are preserved as usual.

Each RP Rule requires `defined($anasIdentityAnchor) and $anasIdentityAnchor ne ""` together
with its original application-group rule. An SSO session missing the anchor cannot obtain
an authorization code. `ldapExportedVars` always loads the anchor regardless of whether the
consumer requests an explicit anchor claim. Generic attributes still provide human login
names, display names, email and array-valued groups. The adapter maps the generic `email`
source to Samba AD's `mail` session variable, preserving the consumer's OIDC/SAML output
claim name. Reading an AD attribute named `email` loses the actual address and prevents
OIDC consumers that require an email from completing login. Other explicit sources remain unchanged.
`hook/iam.go` rejects NetBird at calculate and render_env boundaries
because it lacks a directory admin-role mapping and revocation boundary (`LLNG-READY-R-003`); Nextcloud's anchor UID follows the
approved `DIRKEY-R-010` exception.

`test-env/scripts/server-llng-nextcloud-identity-e2e.py` uses the test host's existing
`cryptography` package to verify RS256 signatures, without a product runtime dependency.
It checks real authorization codes, UserInfo, refresh and signed Logout Tokens, plus original
Nextcloud cookies, LDAP mappings, rename/file ownership and recycled-label isolation.
Enabling refresh on the protocol fixture's RP does not imply that every production RP enables it.

SAML SP mappings now explicitly use the immutable anchor; real SAML application
acceptance remains pending in the readiness plan. This module still
has no directory-event watcher: disabling/removing groups does not delete established
sessions automatically. Manager removal and consumer revocation remain necessary. Ordinary
Portal logout is not evidence of live directory-event revocation.

### Public OIDC clients and SAML identity

Public OIDC clients explicitly declare `PUBLIC_CLIENT=true` without a secret, mapping to native
Public and RequirePKCE options. Reauthentication uses a separate public RP with the same claims and
admission groups. Both preserve RS256, exact redirect URIs and immutable subjects. The `AnasOIDC`
plugin uses upstream hooks to require S256 for public clients and a fresh password or Passkey interaction
for the reauthentication RP. Version 2.23.4 ignores `max_age=0` and normally tolerates a recent cookie
for `prompt=login`; those parameters alone do not prove a new authentication. Native browser validation
and the complete user_portal integration remain tracked in the readiness plan.

After PKCE validation, anonymous authorization requests return to native authentication instead of
refreshing a missing directory identity. The native issuer can return `login_required` for `prompt=none`;
requests with an existing session still require a fresh directory check.

`AnasDirectory` rereads AD account state and nested groups for OIDC authorization and SAML
AuthnRequest; directory errors deny new admission even with an existing SSO cookie. The
`llng-account/v1` self-account endpoint only accepts tokens issued to the bound portal RPs.
Native token/session validation precedes current identity, groups and admission-rule evaluation.
The read-only `account-policies.json` links catalog entries to native RP/menu rules. The root configurator projects it into the native `anasAccountPolicies` parameter, so both the portal and unprivileged directory consumer read native configuration instead of root-private sealed files. The palette is installed as a container-local 0644 static file without changing sealed artifact permissions. Changed rules
omit the corresponding permission. No administrative token, other-user lookup, private device data
or directory write capability is exposed to the portal.

Configuration mutations use NUL-delimited stdin and invoke the pinned native CLI in the same Perl process, preserving UID/GID changes, saving and reloads. Signing keys and client secrets never enter OS arguments. Mutation failures report fixed errors instead of potentially sensitive native output. The pinned CLI can report a storage failure and still return normally; the wrapper checks the native `saveConf` result and rejects undefined, zero or negative results. `tests/configure-stdin-e2e.sh` checks newlines, empty values, OS arguments/output, persistence failures and the old transport counterexample. Its explicit `--source-wrapper` option tests mounted candidate source, without claiming that the image already contains the updated wrapper.

Each SAML SP explicitly sets its requested NameID format, ForceNameIDFormat and
`NameIDSessionKey=anasIdentityAnchor`, defaulting to persistent. Transient/entity formats are rejected
because they cannot maintain a stable user identity. GrantSession rejects new SSO sessions with missing
anchors. The real SP matrix remains pending.

### Native mandatory and expired-password changes

The initial `lmConf.json` enables `ldapChangePasswordAsUser` and
`ldapAllowResetExpiredPassword`. The startup CLI also writes both as `1` so persisted
configurations converge. This adds no Module parameter or service.
Native `Auth/AD.pm` maps `pwdLastSet=0` to PE25 and genuine expiry to PE22, rejecting an
incorrect current password as PE5. Upstream opens the change form for any failed bind when
`pwdLastSet=0` or the password expired, so a locked (775) account with a valid temporary
password saw the form. Since r19, patch `0002-ad-change-form-bind-codes.patch` opens it only for
bind errors 532 (expired) and 773 (must change); locked, disabled and other failures are refused
without the form (AUTHUX-R-005). `Password/AD.pm` uses `Lib/Net/LDAP.pm` to submit a
single `unicodePwd` delete-old/add-new modification; Samba validates the old password.
The search account needs no administrative password-reset privilege and the expired
user need not first complete an ordinary LDAP bind.

`Auth/LDAP.pm` returns PE35 and a login form after success, deliberately creating no
session. Users authenticate again with the new password. The [acceptance plan](../dev-docs/plans/llng-password-change.md)
records actual browser/OIDC results and artifact limits. See the [native-flow research](../../../docs/research/llng-samba-password-change.md)
and [Casdoor/UI/passwordless comparison](../../../docs/research/llng-casdoor-integration-comparison.md)
for the broader capability comparison.

## Management surfaces and secret lifecycle

There is no independent local `break_glass` account. Manager and Portal share directory authentication; recover IAM or the directory from the host instead of relying on a nonexistent local password.

This module declares no account managed by `anas admin local`; `credential` and `rotate` are unavailable for it.

### Portal Documentation menu

`lmConf.json` assigns `inGroup("{{SAMBA_DC_ADMIN_GROUP_NAME}}")` to both
Documentation applications for new installations. On every startup,
`llng-config.sh` reapplies the same rule to the current persistent configuration,
replacing an older revision's `display=on`. When neither child application is
visible, ordinary users do not receive an empty Documentation category, while
administrators retain both the local-documentation and official-site entries.

### Secret boundaries

- `LLNG_OIDC_SERVICE_KEY_ID`
- `LLNG_SERVICE_PRIVATE_KEY`
- `LLNG_SERVICE_PUBLIC_KEY`
- `SAMBA_DC_PASSWORD_BIND_DN`
- `SAMBA_DC_PASSWORD_BIND_PASSWORD`

Generated values and lifecycle-managed credentials use stable logical keys in workspace `.anas/secrets.yml` (`0600`). It is permission-protected plaintext, not an encrypted vault. Plaintext must not enter README files, locks, logs, or ordinary `config list`. Local-administrator names and secret references live in password-free `.anas/local-admins.yml`; hooks receive plaintext only for the required lifecycle phase. `bcrypt` accounts persist only a hash in runtime configuration, while `plaintext_on_bootstrap` accounts use a `0600` projection at `.anas/runtime-secrets/local-admins/<module>/<id>.password`. Snapshots/backups must keep the secret store, account inventory, and application data at one recovery point.

### Signing-key exposure and rotation

Treat an OIDC/SAML signing private key as potentially exposed whenever it enters
terminal output, logs, test reports, task transcripts, or any other non-secret
boundary, even without evidence of external transmission. Diagnostics must read
an exact allowlist of configuration keys rather than recursively dumping LLNG
configuration. Reports may contain a key ID, fingerprint, and public key, never
the private-key body.

ANAS does not automatically rotate a running LLNG key. Rotation is a separately
approved operation: inventory whether every RP/SP consumes dynamic JWKS/metadata
or pins a certificate, back up workspace secrets and LLNG configuration, create
the replacement and publish its public material, refresh pinned trust, verify
OIDC/SAML login and logout, and retire the old key only after token/assertion
lifetime and rollback windows close. A deployment without overlapping-key
support needs a maintenance window. Until rotation is approved, record the
incident, restrict access to the affected transcript/log, and retain an explicit
rotation action; never silently overwrite the secret.

Native 2.23.4 supports multiple entries in `keys`. The first entry in the comma-separated
`oidcServiceSignatureKey` list signs tokens; all valid entries are published in JWKS.
Publish the new public key while the old key still signs, refresh consumer caches, promote
the new signer while retaining the old public key, and retire the old key after its lifetime
and rollback window. Fixture changes to native configuration do not update workspace secrets;
both must agree before recreation in an actual deployment.

Nextcloud `user_oidc 8.11.0` caches JWKS for 3600 seconds and throws for an unknown `kid`
before reaching its refresh retry. Do not promote immediately after publication. Wait for
and verify a cache refresh, or use native `occ config:app:delete user_oidc
provider-<actual numeric provider ID>-jwksCacheTimestamp`, then complete a real OIDC login
to fetch both public keys before promotion. Delete only that provider's timestamp, leaving
credentials, mappings, and other providers unchanged. Early retirement breaks validation of
unexpired old tokens against the current JWKS; the fixture tests this failure boundary,
not a recommended production sequence. Actual acceptance results belong to the paired plan.

For Nextcloud 8.11.0, pass client credentials using `occ user_oidc:provider --clientsecret-file`
with an application-readable temporary 0600 file and remove it afterward. Include the existing
`--clientid` in the same command: this version omits secret-file from update-option detection,
so that option alone merely queries the provider and returns zero. Verify a real login after
both endpoints change and confirm the old secret fails client authentication; a successful
command exit code does not establish successful rotation.

LDAP bind and database rotation must update both the service and LLNG credential projection,
with a usable rollback configuration retained. Changing a database password does not close
existing connections: verify retired and replacement passwords using fresh connections, then
check real application login and new session writes. PostgreSQL probes must match a password
authentication rule such as SCRAM; success under `trust` proves nothing about the password.
Isolated acceptance uses a dedicated bind account, cloned database, and dedicated role to
avoid changing shared accounts. This does not provide an ANAS unified service-credential
rotation command. Actual operations must also synchronize workspace secrets and runtime
configuration and verify that recreation continues to use the replacement credentials.

Samba AD defaults `old password allowed period` to 60 minutes, so a successful password
change does not imply immediate retirement. The isolated 4.23.6 fixture also accepted the
previous password through LDAPS simple bind during that window. Acceptance shortens only
the disposable domain's window to observe actual expiry. Reloading configuration did not
apply the shorter window on this baseline; restarting the test DC did. Production rotation must wait for
and verify expiry, or separately approve a directory-policy change; LLNG must not silently
change the domain policy. See the [Samba parameter documentation](https://www.samba.org/samba/docs/current/man-html/smb.conf.5.html#OLDPASSWORDALLOWEDPERIOD).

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

- `ANAS_IAM_BINDING_*`
- `ANAS_IAM_PORTAL_URL`

### Explicit consumes

- `ANAS_TLS_CERTS_DIR`
- `ANAS_TLS_INTERNAL_CA_NAME`
- `SAMBA_DC_ADMIN_GROUP_NAME`
- `SAMBA_DC_BASE_GROUPS_DN`
- `SAMBA_DC_BASE_GROUPS_ROLE_DN`
- `SAMBA_DC_BASE_USERS_DN`
- `SAMBA_DC_LDAPS_PORT`
- `SAMBA_DC_LDAPS_SERVER_URL`
- `SAMBA_DC_PASSWORD_BIND_DN`
- `SAMBA_DC_USER_CLASS_FILTER`
- `SAMBA_DC_USER_EMAIL`
- `SAMBA_DC_USER_ENABLED_FILTER`
- `SAMBA_DC_USER_NAME`
- `TRAEFIK_DOMAIN_FULL`
- `TRAEFIK_HOSTNAME`
- `ANAS_IDENTITY_OIDC_CLIENTS`
- `ANAS_IDENTITY_SAML_CLIENTS`
- `ANAS_IAM_CLIENT_*`
- `SAMBA_DC_PASSWORD_BIND_PASSWORD`

The dependency closure does not grant every environment value. Sensitive values enter this module's hook/container scope only through ownership or an explicit `config.consumes` claim.

## Hooks, changes, and rollback

- Hook command: `go run ./hook`
- `credential_rotate`, `data_migrate`, and `immutable` are blocked from ordinary edits; the declared lifecycle operation must update persistent application state.
- A local-administrator rotation commits the generated secret only after the module handler succeeds; failure keeps or restores the old application credential.

## Tests and implementation locations

- [`iam_test.go`](../hook/iam_test.go)
- [`lmConf.json`](../llng/root/root/lmConf.json)
- [`llng-config.sh`](../llng/root/root/llng-config.sh)
- [`module.yml`](../module.yml)
- [`docker-compose.yml`](../docker-compose.yml)

## Real client IP

Container startup enables `real_ip_header X-Forwarded-For` and recursive parsing in LLNG's Nginx. It trusts only `TRAEFIK_HOSTNAME` plus explicit upstream proxy IPs or CIDRs already validated by Traefik. Login history, session auditing, and IP-based rules therefore receive the leftmost untrusted client address instead of a Docker bridge address; an invalid proxy value fails startup.

## Current limitations

Do not configure the removed `LLNG_PASSWORD`; it does not create an upstream administrator.

## Trusted OIDC application role source

The reserved generic OIDC ATTRIBUTES source `anasRole` is registered as a per-RP macro,
`oidcRPMetaDataMacros/<client>/anasRole`, which derives admin/user with `inGroup` from the trusted
administrator group when the claim is issued, matching SAML's `samlSPMetaDataMacros`. A global `macros`
entry cannot work: LLNG runs setMacros before setGroups by default, so the session has no groups when a
global macro is evaluated and everyone receives `user` (an actual defect in r13 and earlier; Immich
therefore refused a directory administrator as its first administrator). Rebuilding registrations removes
the old global `macros.anasRole` and all RP macros, and removes the same-named LDAP exported variable so
user attributes cannot impersonate roles. Other ordinary directory claims retain their existing mapping.

## Application catalog

Personnel entry metadata is declared in module.yml applications, including zh-CN/en text, a stable URL
source, categories and permission facts. Runner generates seven PNG sizes and an immutable deployment
catalog; only explicitly declared IAM consumers receive it. Startup removes the upstream sample application,
administration and documentation groups so undeployed examples and old URLs do not appear in the menu.
ANAS management and documentation entries retain their administrator group rules. The default portal template renders one category
level, so native category labels combine “User applications / primary category” or “Administration / primary
category”, with applications directly beneath them. The full two-level layout belongs to the second-stage
portal. Local-auth entry visibility does not protect
the target URL. Native IAM display limitations and end-to-end acceptance are tracked in the
[catalog design](/architecture/app-catalog-design).

### PostgreSQL session driver

The PostgreSQL session backend explicitly depends on `libdbd-pg-perl`. Before FastCGI starts, the entrypoint preloads the driver through the standard `PERL5OPT=-MDBD::Pg`, preserving existing Perl startup options. The MariaDB branch does not add it. Driver loading therefore runs outside authentication request timeouts, avoiding a failed lazy require poisoning persistent workers. Missing drivers fail startup; there is no file-session fallback, relaxed authentication or longer request timeout. This change follows an observed cold-start failure during mail integration; the root mail plan records cold-start and browser verification.

### Application icon provenance

`applications.icons.source` declares the 512px PNG. `assets/icon-source.json` records the official URL, original digest, redraw status and generation inputs; original artwork is retained alongside it. `node scripts/application-themes.mjs --check` verifies provenance and the original/minimal packages. Use `--render` after changing vector artwork; runtime code never loads SVG or downloads remote images. The global theme uses the shared catalog; personal themes affect the portal only.

### Official packages on both architectures

The official `lemonldapng/lemonldap-ng:2.23.4` image only publishes amd64. On 2026-11-02 the user confirmed keeping amd64 and arm64. This Module uses a fixed multi-architecture Debian manifest and eight official `2.23.4-1` packages marked `Architecture: all`; Debian supplies native Perl/C libraries for each target. This adds no service or authentication protocol implementation. `llng/upstream/packages.json` records repository metadata digests, the verified signing fingerprint and every package SHA-256. Each Dockerfile ADD checks a fixed digest; `LLNG_PACKAGE_BASE_URL` only changes where the same package is downloaded.

The upstream entrypoint and default directory layout come from commit `1732d930fc15dbda2401c57d05c00b5d02c3e246`. `llng/upstream/source.json` records provenance and file digests, with the original GPL license retained. Nginx, native FastCGI and the existing directory watcher keep their persistence and tmpfs boundaries. Version updates must update the package list, hashes and both architecture build/start evidence; cross-compiling hooks does not certify container images.

Ordinary portal logout uses `LogoutSessionRequired=1` and revokes only its current session. `DirectoryRevoke` explicitly records `subject_scoped` when forwarding directory security revocation from a reauthentication client to its parent. Only that native callback omits sid; Perl local settings restore the normal scope on success and failure, and retries preserve the recorded scope. Disabled-account revocation remains enforced.

Debian slim bootstraps its initial CA package from a signed Debian HTTP repository, then restores a configured HTTPS build mirror immediately. APT signatures and subsequent TLS verification remain enabled.

### CAEP policy revocation

OIDC consumers requesting `session-revoked` receive a separate policy notification. Ordinary browser logout retains the native sid. Directory policy events reuse native JWT signing, registered receiver URLs and the HTTP client, adding the original cutoff and `iss_sub` without a sid. Retries may refresh JWT expiry and jti, but retain the cutoff so later grants survive. Only HTTP 200/204 acknowledges delivery.

The existing private dirwatch directory stores `policy-recipients.json`: anchor/client references, the previous admission/admin flags and a monotonic version, with no passwords, tokens or profile. This retains delivery recipients after central sessions end; all authorization decisions still read Samba. First authorization persists the recipient before proceeding and fails closed on storage errors. Later logins only raise, never lower, a pending state (r17). The worker persists notifications and state advances before applying them, preserves cutoffs across restart, and uses a new generation for a subsequent withdrawal after regrant. Workspace backup includes this state; corruption fails explicitly rather than discarding recipients. On 2026-12-06 nans passed the real LLNG-to-Immich admin-demotion revocation (IMMI-R-010: the old session, API key and share failed within 11 seconds).

The build explicitly sets both new Perl namespace directories to `0755` and public code files to `0644`. COPY file permissions alone can leave new parent directories without traversal permission. Native tests first load the actual plugin and recipient module as UID33, then run synthetic state tests, so root-only tests cannot hide a runtime permissions failure.

The directory health probe reads only committed status without loading the portal. Pending revocations and the existing 360-second freshness bound still fail readiness.
`health.json` also records `oldest_pending` (when the oldest item was queued) and `last_error` (time and a fixed error class, never tokens or directory values).

### Contract alignment (r15–r16)

Per the [IAM logout and revocation contract](../../../docs/en/architecture/iam-logout-revocation.md):

- **Registration**: the Hook rejects OIDC registrations that map `sub` to anything other than
  `anasIdentityAnchor`. A `session-revoked` registration must declare `sub:anasIdentityAnchor:1` and
  set `OIDC_LOGOUT_SESSION_REQUIRED=false`. Render fails when `SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE` is
  not `anasIdentityAnchor`, because `UserIDAttr`, directory lookups and the watcher use that name.
- **Ordinary logout**: every client with a back-channel URL gets `LogoutSessionRequired=1`, so
  ordinary logout always carries `sid`, also for receivers that accept `sub` only (e.g. Bookkeeping).
- **Admission re-check**: `AnasOIDC` hooks native `oidcGotTokenRequest`. Code exchange and refresh
  (online and offline) read Samba live; a disabled or deleted account, or one no longer matching the
  RP rule, gets `invalid_grant` and the code or refresh token is deleted. A directory outage returns
  503 `temporarily_unavailable` without deleting the grant.
- **Event time**: `event_timestamp` is when the worker first planned the revocation, rounded up to
  integer seconds when sent and unchanged across retries.
- **Per-authorization `sid` (r16)**: the upstream patch `llng/patches/0001-oidc-authorization-sid.patch`
  (Issuer `OpenIDConnect.pm`, +47/−12 lines, applied with `patch -p1` at build time) gives every
  authorization code exchange a random `sid`, carried in the ID Token and the refresh token; ID Tokens
  issued on refresh keep it. The SSO session records each authorization in its own field
  `_anasOidcSid_<sid>` (value: the client ID), so concurrent exchanges never overwrite each other. IAM
  logout first sets `_anasLogoutStarted` on the session, after which every code exchange for it
  returns `invalid_grant`; then it sends one Logout Token per recorded authorization. An application
  page that silently signs in again during logout (such as Immich's auto-launch) therefore cannot
  create an authorization that the loop would miss. The `id_token_hint` confirmation bypass
  requires only that `sub` match the current user, not that its `sid` belong to the current session:
  after the IAM cookie is lost and the user signs in again, the application's hint comes from the
  replaced parent session, and logout ends only this browser's session. A directory revocation notifies every `sid` of the affected client and
  removes only the notified `sid` records, so other applications in the same browser session keep their
  authorizations, and a retry for an old authorization never hits a later one of the same
  application. SSO sessions created before the patch have no record and are notified once with the
  native derived `sid`. The `sid` in JWT access tokens and UserInfo stays the native derived value;
  the contract does not use either.
- **Ordinary logout retry (r16)**: when a native delivery fails, the patch fires the
  `anasBackChannelLogoutFailed` hook. `AnasOIDC` writes the client, anchor and that `sid` (no token)
  with fsync to the shared private directory `/var/lib/anas-dirwatch/logout-outbox/`. Each dirwatch
  round moves these files into its existing durable `pending.json` and deletes them; they are retried
  with the same backoff, a freshly signed Logout Token each time, and counted in the same health
  fields. No extra queue or service. The portal's back-channel request timeout drops from LWP's
  default 180 s to 10 s, so one unreachable application does not delay native sequential logout of
  the others.
- **Policy revocation scope (r16)**: when a user authorizes any application through LLNG, `AnasOIDC`
  registers the user as a policy recipient of every negotiated CAEP application (`policy-recipients.json`,
  with the admission state at that time), even one the user never signed in to through LLNG. Later policy
  revocations are delivered by anchor to those applications, whether or not an LLNG session or token
  remains. LLNG keeps no directory copy, so under the contract's section 5.5 exception, users who never
  authorized any application through LLNG and hold only credentials from an earlier IAM are not covered.


### Entry, portal password change and language (r17)

- **Portal home**: when user_portal is bound, the hook takes the origin of its first redirect URI
  (`scheme://host/`) as `LLNG_PORTAL_HOME_URL`, stored in `customPluginsParams.anasPortalHome`. When a user
  opens the LLNG root directly (no `url`/`logout` parameter, not a JSON request) and signs in, the
  `forAuthUser` hook of `AnasOIDC` sets the portal home as the return target instead of leaving the user on
  the LLNG application menu. Application logins that carry a return URL are unchanged. Without a bound
  portal the native behaviour is kept.
- **Portal password-change entry**: the entrypoint writes the portal home to `static/anas/portal.json`; the
  theme adds a link under the password login form to the portal's `#/recover` page, carrying the current
  language. The expired-password page (which already has a new-password field) does not show it.
- **Language fallback**: LLNG's portal script picks the language only from its cookie and Accept-Language and
  ignores OIDC `ui_locales`. The theme reads `ui_locales` from the query, the base64 `url` parameter or the
  return URL in the form, and applies it after load with native `translatePage`: zh-CN→zh, zh-TW→zh_TW,
  otherwise an exact match among LLNG's languages, else English — the same fallback as the portal (for
  example ja, ko and de show English).
- **Policy recipients only rise on login (r17)**: a later login raises an admission or admin flag that is 0
  in the recipient record to 1 and bumps the version, but never lowers one. Previously, a user who signed in
  and became an application admin before dirwatch had observed the regrant left the record unchanged, so the
  later demotion looked like "no change" and sent no revocation; the login now records the rise and the
  demotion is delivered. Lowering is still done only by the worker when it plans a revocation, so a new
  login still cannot hide a pending withdrawal.

## SAML attribute mapping and roles

Generic `ATTRIBUTES=name:source:required` reads the LLNG session field `source` and emits the SP attribute `name`. For example, `anas_role:anasRole:1` emits a directory-group-derived `anas_role`, without reading a role attribute from LDAP. SAML computes the role at issuance through native `samlSPMetaDataMacros/<client>/anasRole`. Rebuilding registrations also clears obsolete SP macros. Current image and native alias regression results belong to the readiness plan.
