# Module development

Use the [Module design and release checklist](/en/developer/module-design-checklist) when creating,
upgrading, or reviewing a Module so automated gates, manual review, and real-environment evidence are
recorded consistently.

A module is an independent release and deployment unit. It owns its manifest identity, version, ABI, dependencies, capabilities, configuration declarations, Compose definition, optional hook, templates, and assets.

The frozen deployment must carry everything needed to start. It must not depend on relative paths into a source checkout.

`module.yml` declares a Module's identity. Development directories without it do not enter the runtime or documentation inventory.
Validation still fails if a listed Module loses its manifest, a present manifest is invalid, or a valid Module is absent from the publication catalog.

Module parameter semantics belong to the Module, not Core. Put cross-parameter
checks in the `validate` Hook, derived values in `calculate`, and persistent
state coordination in lifecycle operations or reconcilers. Never request a
Core branch for a Module name or direct mutation of its private parameters. See
the [Core implementation standard](/en/architecture/core-implementation-standard).

Use a [Module-specific command](/en/reference/module-commands) only for an explicit administrator operation that
does not belong to generic lifecycle or Contract semantics. Commands must use typed parameters and a fixed executor;
they must not expose shell, argv, Docker, systemd, or SSH pass-through behavior.

## Upstream source patches

Before adding or modifying a patch to a Module's upstream source code, ask the user and obtain explicit confirmation. Explain why the patch is needed, its scope, and its impact on future upstream upgrades and maintenance.

## Persistent data placement

Classify storage by **recovery semantics**, not by whether a user uploaded a file:

- When a Module needs both database state and files for complete recovery, both belong in managed
  `data/` (`${DATA_PATH}`), never `userdata/`. A shared database remains owned by its Provider; it need
  not share the files' subdirectory, but must have a matching recovery point.
- Use `userdata/` (`${USER_DATA_PATH}`) only for independently usable content with no database, or with
  a database that is merely an auxiliary index/cache rebuildable from that content. Being able to open
  an image does not recover database-dependent ownership, albums, permissions, or path relationships.
- A Module may have both categories. Document each directory's source of truth, database dependency,
  backup coverage, and restore order. Ordinary Samba shares are independent content; Immich-managed
  media and its database belong in `data/`. Read-only external libraries retain source ownership,
  with separate recovery boundaries for source files and Immich metadata.

A path beneath `data/` does not prove coverage: verify external mounts, symlinks, nested subvolumes,
and external databases. Use ANAS backup coordination for quiescing, capture, and recovery. Deployment
rollback rewinds the database and files in `data/`; disclose possible loss of content created after
the snapshot. Moving coupled files to `userdata/` must not be used to evade that consequence.

Apply this rule to new Modules and storage changes. Review existing exceptions for a separate migration
with quiescing, backup, path/data validation, and failure recovery. Never silently move existing data
during ordinary apply or treat a mount-path edit as a complete migration.

### Persistent-directory declaration draft (2026-10-13, not implemented)

Modules would declare retained directories by stable name, service or compute Resource, target, UID/GID, permissions
and sensitivity. The follow-up review recommends only a frozen inventory: reuse DATA_PATH Compose mounts and managed
compute volumes, without new mount variables, account templates or backup-policy fields. Guest UID is not host UID;
sensitive is not a backup/encryption switch. Removed declarations retain data/bindings for backup. Existing directories
are never silently migrated, and database/Secret Store state is not duplicated.

See the [AI Agent persistence design](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/docs/architecture/persistence-and-recovery.md) for the proposed `persistent_directories` fields and authentication/disposable-code example.
The current manifest does not support these fields. Existing `temporary_directories` apply only to Compose and cannot
be reused across Incus. This is a future contract, not usable module.yml configuration or implemented pool backup.

## Version and revision ownership

`version` follows the normalized upstream application version. `revision`
identifies a released ANAS image revision for that same upstream version.
Routine feature, fix, and documentation changes must not increment `revision`
merely because files changed. After changes merge into `image-release`, the
release workflow calculates the authoritative value and writes it back to
`module.yml`, `localization.yml`, the Compose image tag, and generated
documentation before the release result returns to Git.

The sole reason to change `revision` temporarily in a local branch is an E2E
run that must build an image distinct from the published image. Keep every
revision projection consistent during that test; ordinary feature branches
restore the published revision before commit and let `image-release` choose the
next formal number. Hook, configuration-rendering, and other tests that need no
new image do not change the revision.

## Changing Module parameters

The machine contract for a Module parameter is declared only under `config` in
`modules/<name>/module.yml`. The parameter set is the union of keys in `types`,
`defaults`, `input_required`, the compatibility field `required`, `must_resolve`,
and `changes`; every built-in parameter must have an explicit
`types.<parameter>` declaration. Make a change in this order:

1. Declare `string`, `bool`, `int`, or `enum` under `config.types`, adding
   `constraints` and a non-literal `default_source` where needed. Put literal
   defaults only in `config.defaults`.
2. Add a parameter to `input_required` only when the caller must supply it, and
   to `must_resolve` when the final resolved value must be non-empty. Do not add
   the legacy `required` form in new code.
3. Record the real runtime impact with `effect`, `apply`, and a description in
   `config.changes`; add `sensitive: true` for a secret. A sensitive
   `container_recreate` parameter can explicitly declare `store_input: true`
   to keep user input in Secret Store and update or remove it through the
   configuration transaction. This differs from application credential
   rotation (`credential_rotate`); old plaintext requires migration and
   conflicts are not overwritten. `anas config set` rejects these values; use
   the protected configuration transaction or configuration import. Enforce cross-field
   rules in the `validate` Hook or shared application layer, and derive values
   in the `calculate` Hook.
4. Update the actual consumer in Compose, hooks, templates, tests, and any
   migration or compatibility logic. A rename needs an explicit migration or
   rejection path; it is not merely a delete plus an add.
5. Add, remove, or rename the same path in the parameter tables in `README.md`,
   `README.en.md`, `docs/technical.md`, and `docs/technical.en.md`. For an
   addition, copy an existing row and set the first path cell and the final
   reviewed Purpose cell; the generator rewrites the intermediate type,
   default, constraint, environment, and effect columns. When removing the last
   parameter from a Module, remove the parameter table from all four documents.
   An explicit no-parameters section may remain, but an empty table or stale row
   may not.

Run from the repository root:

```bash
go run ./cmd/gen-module-docs
go run ./cmd/gen-module-docs --check
go test ./internal/runner ./cmd/gen-module-docs
```

Normal generation preserves the four reviewed Purpose cells while refreshing
machine columns, global Module catalogs, configuration statistics,
architecture tables, and the inventory golden; `--check` is strictly read-only.
Do not edit those global generated blocks, the golden, or a formal `revision`
by hand. A feature branch must still commit complete semantics and documentation
that pass `--check`. The `image-release` workflow regenerates every persistent
output after calculating the final revision, commits it to the release branch,
and safely fast-forwards it back to `master` only after all artifacts succeed.

Declare hard dependencies explicitly. Use capability providers for alternatives, ordering edges only for ordering, and resource/provider operations for persistent resources. Scope generated environments to the module, its dependency closure, and explicitly consumed keys. Never log secrets or inject unrelated credentials.

## Module temporary directories

Declare disposable container working directories explicitly at the top level of `module.yml`:

```yaml
temporary_directories:
  - name: runtime
    service: anas_example
    target: /var/lib/example/runtime
    lifecycle: container
    uid: 1001
    gid: 1001
    mode: "0750"
    min_free_bytes: 1073741824
    min_free_inodes: 1000
    required_features: [hardlink, exec]
```

`name` starts with a lowercase letter and contains lowercase letters, digits, and underscores.
`service` accepts the Compose name or its existing short name without `anas_`; the runner freezes
its actual service name. `target` must be a clean absolute container path and must not overlap
another volume, tmpfs, or temporary target in that service. The service supports one replica only.
Owner, mode, and both positive capacity floors are mandatory. Mode must allow owner read, write,
and execute access and must not be writable by the group or others (`0700`, `0750`, and `0755`
are allowed; `0770`, `0775`, and `0777` are rejected). Declaration validation and startup preflight
use the same rule, including historical frozen declarations. Optional `filesystem: [ext4, btrfs]` limits filesystem types.
`required_features` currently supports `hardlink` and `exec`; request only features the application
needs. Btrfs has dynamic inode capacity, so its status does not report zero remaining inodes.

The runner generates a long bind with `create_host_path: false` and a
`${ANAS_TEMP_<UPPERCASE_NAME>}` source. Do not mount the target again or write `ANAS_TEMP_*` in
configuration, secrets, Hook output, or `config.exports`. Instance paths are injected only when
that module executes Compose, never into a frozen `.env` or deployment. Container recreation
allocates a new directory; an automatic restart retains the instance directory.
Contents are excluded from backups, snapshots, and rollback. The Module must start from an empty
directory. Initialize templates through its own frozen Hook/start entry point; Core does not
recognize application directories or manage editing sessions.

## Rotation scopes for ANAS-managed credentials

Every password, shared secret, client secret, or signing/encryption key that ANAS generates, stores,
or has authority to write into application state must record its owner, consumers, authority, and rotation
status. A rotatable declaration requires release evidence for three scopes:

1. **single target:** one logical credential or one Module local account;
2. **all credentials owned by a Module:** an ordered, atomic transaction across that Module's ANAS-managed credentials;
3. **all credentials in a deployment:** one planner/ready barrier across every credential enrolled in the unified lifecycle.

Each scope must define candidate generation, application-state mutation, probe/verify, Secret Store commit,
downtime, and rollback. Repeated manual single-target commands are not an atomic Module/deployment rotation.

Current CLI coverage is partial. `anas credential rotate <id>`,
`anas credential rotate --module MODULE`, and `anas credential rotate --all` cover single-target,
Module-owner, and deployment batches in the unified `credentials.provides` lifecycle, while
`anas admin local rotate MODULE [ACCOUNT]` covers one local account. There is no cross-credential-class
transaction, and `credential rotate --module/--all` excludes Resource credentials, local administrators,
and external API tokens. Until those scopes are implemented,
Module documentation and release reviews must mark them manual/unsupported and must not claim that all ANAS
secrets are rotatable.

## IAM protocol selection for new Modules

When the pinned upstream version of a newly integrated application Module supports OIDC, ANAS
integrates only OIDC. Even if upstream also supports SAML, do not add a SAML implementation,
configuration option, or fallback. Declare only `oidc` in the manifest's consumed IAM interfaces,
and implement Hook registration, application configuration, and login/logout acceptance around
OIDC. Consider SAML only when upstream does not support OIDC.

This rule governs IAM login integration for new applications. It does not require removing SAML
from existing Modules or restrict the protocols IAM providers expose. LDAP/LDAPS directory
synchronization and managed emergency accounts continue to follow their respective standards.

## Bidirectional logout for OIDC/SAML Modules

Every Module that consumes the `iam` capability and establishes an application
session through OIDC or SAML must design and verify three distinct cases:

1. logging out from the application invalidates both the application session
   and the central IAM session;
2. logging out from IAM notifies the application and invalidates its session;
3. when claimed as supported, administrative IAM-session revocation invalidates
   the application session without the user's browser.

Before a Module reaches `release` it must, in order:

1. Inventory every standard logout mechanism the pinned upstream version offers and declare the
   real capability. Unsupported directions are left explicitly empty; a mechanism upstream supports
   but ANAS has not wired up records the reason, the risk, and the conditions for adding it —
   "empty" and "upstream does not have it" are different statements.
2. Prove through Hook/Runner tests that field publication, protocol switching, missing fields, and
   invalid values are handled correctly.
3. Complete a real-session E2E for every direction it claims. A Module claiming OIDC administrative
   revocation must cover "administrator deletes the session with no browser involved"; a SAML
   Redirect binding must state in writing that it does not cover that case.
4. Record the logout entry point, both directions, method/binding, administrative revocation, and
   the limits in the Chinese and English README.
5. Record session identifiers, data flow, signature validation, replay protection, failure
   degradation, implementation files, and test entry points in both technical documents.
6. Update the [Module IAM and OIDC support matrix](/en/reference/module-iam-support).

Evidence is recorded per `Provider × protocol × Module` combination in six columns: versions
(Provider, application, plugin, Module revision), environment, automation entry point, session
assertion, limitations, and result. "Configuration succeeded" never substitutes for a session result.

The normative source is the Chinese
[bidirectional logout requirements for OIDC/SAML Modules](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/module-iam-bidirectional-logout.md)
in the repository under `dev-docs/`; this section summarises the Module-author side of it.

### Provider-neutral registration

A Module reads only its own `ANAS_IAM_BINDING__<APP>__*` values and publishes
its own `ANAS_IAM_CLIENT__<APP>__*` request from the `calculate` Hook. It must
not branch on a Provider name or generate LLNG-, Casdoor-, or other
Provider-private settings.

An OIDC Module that accepts IAM-initiated logout publishes:

```dotenv
ANAS_IAM_CLIENT__<APP>__POST_LOGOUT_REDIRECT_URIS=https://app.example/logged-out
ANAS_IAM_CLIENT__<APP>__OIDC_LOGOUT_URI=https://app.example/oidc/backchannel-logout
ANAS_IAM_CLIENT__<APP>__OIDC_LOGOUT_METHODS=backchannel,frontchannel
ANAS_IAM_CLIENT__<APP>__OIDC_LOGOUT_SESSION_REQUIRED=true
```

A SAML Module that supports SLO publishes:

```dotenv
ANAS_IAM_CLIENT__<APP>__SAML_SLS_URL=https://app.example/saml/sls
ANAS_IAM_CLIENT__<APP>__SAML_SLS_BINDINGS=redirect,post
```

URI and method/binding declarations are paired. `POST_LOGOUT_REDIRECT_URIS`
is only a navigation allowlist and never replaces an OIDC notification
endpoint. A normal `/logout` page is not a back-channel endpoint. Protocol
switches, domain changes, and repeated apply must remove stale fields from the
other protocol or former domain.

Consumers that need the two roles `admin` and `user` may request `<claim>:anasRole:1` through the
existing `ATTRIBUTES` registration. `anasRole` is an ANAS logical source, not a directory attribute
or standard OIDC claim. Providers calculate it from trusted membership of
`SAMBA_DC_ADMIN_GROUP_NAME`, never editable profile properties. The Consumer chooses the claim
name and its application's `roleClaim`. Consumers with another role model omit this optional source.
This mapping neither changes `sub` nor replaces revocation of existing sessions and independent
credentials. Each fixed Provider combination requires its own verification.

Consumers needing directory groups for application permissions beyond admission may publish
`ANAS_IAM_CLIENT__<APP>__CLAIM_GROUPS` as a JSON array of group names. Providers project trusted directory
membership without adding those groups to `ALLOW_GROUPS`, creating directory groups, or trusting editable user
attributes. Forgejo requests its team-mapping and administrator groups this way. Casdoor includes them in its
existing group/role projection and change checks; its IDs and watcher list reject comma, slash, and control
characters in names. LLNG already returns actual directory groups and needs no extra membership copy.

OIDC consumers that distinguish directory admission loss from ordinary logout may request
`ANAS_IAM_CLIENT__<APP>__OIDC_CAEP_EVENTS=session-revoked` in the existing generic registration.
The Provider publishes its supported set in `ANAS_IAM_BINDING__<APP>__OIDC_CAEP_EVENTS` during
calculate. Runner validates the intersection, backchannel URI, and subject-wide semantics
(`OIDC_LOGOUT_SESSION_REQUIRED=false`); unknown values, wrong protocols, and unsupported Providers fail.
The pinned Casdoor/Immich implementation adds the [CAEP session-revoked](https://openid.net/specs/openid-caep-1_0.html)
event member to existing signed backchannel delivery; ordinary logout omits it. This does not declare
a complete SSF/CAEP deployment. Applications use the original event time and verified identity to
target old credentials; durable retries must preserve credentials issued after admission is restored.

### OIDC boundary

- Module-initiated logout uses the discovery `end_session_endpoint`, standard
  `id_token_hint`/`client_id`, a registered `post_logout_redirect_uri`, and a
  random verified `state`. The local application session is invalid before
  leaving the application.
- IAM-initiated logout prefers back-channel. The endpoint verifies Logout Token
  signature and algorithm, `iss`, `aud`, `events`, time, replay-safe `jti`, and
  `sid`/`sub`, then revokes only the target application session.
- A front-channel-only implementation documents browser, iframe,
  SameSite/CSP limitations and does not claim browserless administrative
  revocation.
- If the pinned upstream version has no standard notification endpoint, omit
  `OIDC_LOGOUT_*` and explicitly state “local logout only” or
  “Module-initiated logout only”. Never invent a guessed endpoint.

### SAML boundary

- SP-initiated logout uses the SLO URL from its binding/metadata, retains the
  login `NameID`, format, and `SessionIndex`, and verifies signature,
  Destination, Issuer, `InResponseTo`, status, and time.
- IdP-initiated logout is declared only when the pinned application version
  exposes a real SLS. Redirect SLS guarantees browser-mediated bidirectional
  logout only. Browserless administration requires real POST/back-channel
  support and a separate real E2E.
- When the Provider omits optional `SAML_SLO_URL`, clear stale configuration
  and perform local logout instead of calling a historical endpoint.

### Release gate

Bidirectional logout is a `Provider × protocol × Module` capability. Unit tests
cover field publication, protocol switching, missing pairs, and invalid values.
Real-container E2E retains the pre-logout application Cookie and verifies
Module-initiated logout, IAM-initiated logout, and—when claimed—browserless
administrative revocation. A 302, logout page, or token TTL is not evidence of
session invalidation.

A Module behind `oauth2-proxy` or ForwardAuth documents IAM-session, gateway
Cookie, and backend-application-session invalidation separately. Gateway
logout alone does not prove backend bidirectional logout.

## Management surfaces and local administrators

Every module with a management surface must classify the application's real
login topology before declaring `management.local_accounts`:

| Application capability | Module requirement |
| --- | --- |
| IAM-integrated; a local administrator can be configured; a real entry point can bypass IAM and accept that account | Implement a managed local administrator, normally `break_glass` |
| IAM-integrated; no configurable local administrator, or no entry point can bypass IAM | Do not declare a local account. State the missing capability and the real IAM-outage recovery procedure—or the absence of one—in the module README |
| Not IAM-integrated; the management UI uses native username/password login | Implement a managed local administrator, normally `primary` |
| Not IAM-integrated; no user database or human management login | Do not declare a local account. Document how the surface is protected or that no management login exists |

An `admin`-named setting alone is not sufficient. Database root users, LDAP
binds, API tokens, `svc_*` principals, and internal service credentials are
service identities or resource secrets, not local administrators. Never claim
`break_glass`, `apply`, or `rotate` without a real direct-login route, an
application password update API/CLI, and a verification path.

```yaml
management:
  surfaces:
    - id: web
      uri_from: EXAMPLE_DOMAIN_FULL
      authentication: {primary: iam}
    - id: local_recovery
      uri_from: EXAMPLE_BREAK_GLASS_URL
      authentication: {primary: local}
  local_accounts:
    - id: break_glass
      purpose: break_glass
      credential:
        policy: generated_per_module
        container_format: plaintext_on_bootstrap
      lifecycle:
        apply: apply-example-break-glass
        rotate: rotate-example-break-glass
```

The account `id` is the CLI `ACCOUNT`: a stable logical ID, never a username.
Purposes are `primary`, `break_glass`, and `embedded_guard`. Omission resolves
`primary`, then a sole account, otherwise ambiguity. Use the global username
Users cannot configure the username. A module declares `fixed_username` only
when upstream fixes the physical name; otherwise the Runner uses the immutable
ANAS default template `admin_{module}`. Once materialized, the username is
locked, and no rename command is provided.

Passwords persist only in the versioned `.anas/secrets.yml` store (0600), using
stable keys and owner/kind/provenance metadata. External import YAML may supply
a one-time bootstrap value, which is removed from the normalized workspace
config after a successful import. A module must not accept managed clear text
through argv, workspace YAML, `.env`, or a long-lived container environment.
Bootstrap-only applications use a mode-0600 runtime Secret file; hash-capable
applications publish only the hash. Ordinary deployment secrets such as DNS API
tokens are not lifecycle-managed and remain in managed configuration.

`apply` must write or reconcile the current Secret into application state and
verify the account. Setting an environment variable alone is insufficient.
`rotate` receives a candidate Secret, updates and verifies the application, and
only then permits the Runner to commit it. Failure must restore the previous
application credential; do not declare rotation when rollback is unreliable.
An IAM break-glass account must expose a genuine non-IAM entry point.

Every module README needs an “Administrator access” section covering IAM
status, local-account support, account ID and purpose, physical username and
its source, direct or recovery entry point, apply/rotate implementation, and
limitations. Whenever an emergency account exists, document an actionable
login address (a full URL, or an explicit `<DOMAIN_FULL>` plus fixed path), the
actual username, and the exact
`anas admin local credential <module> <account-id> -w <workspace>` command used
to retrieve its password; never publish the password value. Modules without a
local account must explicitly explain why and give the real IAM-outage recovery
path. Tests must cover invalid
manifests, clear text exclusion from deployment env/lock/manifest, explicit
sensitive reads, real apply, successful rotation, verification rollback, and
the direct entry point. Stable support requires a real-container test proving
the old password fails and the new password succeeds.

Current status is explicit: Casdoor declares the fixed `admin_casdoor`
`break_glass` account, and Traefik declares an ANAS-default `primary` account;
both have application apply/rotate handlers. MeshCentral now enforces OIDC-only
and rejects local and LDAP passwords in its central authenticator, so it has no
same-domain `break_glass` bypass. LAM's main login accepts enabled Samba `Admins`
group members using their own directory credentials; its module password only
protects the username-less configuration/profile editor. Group membership grants
LAM entry, while Samba AD ACLs and privileged groups still control directory writes.
Collabora owns independent module parameters and a generated Secret but still
lacks a verified transactional rotation handler.
LLNG uses AD and the directory administrator group; its unused password variable
was removed rather than mislabeled as `break_glass`. The CLI reports these as
unsupported instead of inventing handlers.

The shared `global.default_service_root_password` has been removed. Every human
account and service identity must use its owning module's parameter or an
independently generated Secret. A future bulk operation must invoke each
account handler independently and report per-account results; it must not
reintroduce a shared password.

## Relational database selection and integration

PostgreSQL is the primary database for modules. When the pinned upstream version supports PostgreSQL, use `postgres`; support for MySQL, image defaults, or deployment convenience does not justify adding a MariaDB branch. Use MySQL/MariaDB only when upstream explicitly does not support PostgreSQL, and document the pinned official support statement and exception. The ANAS interface is `mariadb`; an upstream `mysql` name is translated inside the module.

Consumers use the `relational_database` contract, without hard-coded provider-module dependencies or provider administrator credentials. A PostgreSQL consumer declares:

```yaml
dependencies:
  contracts:
    - name: relational_database
      version: ">=1.0.0 <2.0.0"
      selected_by: db_type
      interfaces: [postgres]
      default: postgres
resources:
  requires:
    - id: primary_database
      contract: relational_database
      binding: db_type
      spec_from: {name: db_name}
      spec:
        principal: example_app
        credential: {policy: generated}
        deletion_policy: retain
config:
  defaults:
    db_type: auto
    db_name: example_app
  types:
    db_type:
      enum: [auto, postgres]
  changes:
    db_type:
      effect: data_migrate
      apply: migrate-example-app-database
```

`auto` resolves only among declared interfaces and must not fall back from PostgreSQL to MariaDB. An exception module declares only its verified `mariadb` interface, without claiming unverified PostgreSQL support.

Consume only the runner-owned `<PREFIX>_DB_TYPE`, `_DB_HOST`, `_DB_PORT`, `_DB_NAME`, `_DB_USERNAME`, `_DB_PASSWORD`, and `_NETWORK_DB` values. Join only the selected provider's external network; do not use cross-project `depends_on` or provider root credentials.

Include only clients and application drivers required by supported engines. Translate upstream `POSTGRES_*` or `MYSQL_*` settings inside the module. Provider `ensure` owns the database and dedicated user; application startup owns only idempotent schema initialization and must not grant administrative privileges.

Hook, render/Compose, and real-container tests cover each declared engine, dedicated credentials, network mapping, empty installation, restart, and repeated apply. A PostgreSQL-only module does not require a MariaDB matrix.

When narrowing an existing dual-engine module, record compatibility, explicit migration or rejection of old configuration, and data retention separately. A default change must not automatically migrate, rebind, or delete an existing database. Retained compatibility branches still require testing; this guide alone does not amend existing requirements.

## Upgrades and compatibility

Design a new Module's initialization, migration, and reconciliation to be idempotent: fresh installation, repeated `apply`, restart, and interruption retry must converge on the same state. Do not add a custom upgrade script when the upstream entrypoint or declarative configuration can perform the adaptation. A necessary script must inspect actual state, be safe to repeat, and declare its applicable versions and removal condition.

A later release may stop accepting sources from before the adaptation and remove the old script, preferably with an upstream major-version upgrade. Raise the `upgrade.from` lower bound in the same release. If the new release also writes disk data that older releases cannot read, list the breaking version in `upgrade.data_breaking`. Follow the [Module upstream upgrade SOP](/en/developer/module-upgrade-sop) for the decision and tests.

## Documentation, timezone, and language

Every module must maintain `README.md` and `localization.yml` matching the current `module.yml` version. Derive supported languages from pinned source, official documentation, or the exact image, record canonical BCP 47 values, and distinguish browser negotiation, deployment defaults, fixed language, and services without a UI.

Follow the [module documentation standard](/en/developer/module-documentation) for fields, fallback policy, and generation, and run the [module upstream upgrade SOP](/en/developer/module-upgrade-sop) for every upstream version change.

## Structured resource parameters

`spec_from` scalar shorthand still projects a parameter as text. Use
`{parameter: image, projection: singleton}` to turn a JSON object into a one-element array,
`projection: values` for sorted map values (compute also preserves the key→fingerprint association),
or `projection: value` to pass decoded JSON through. Structured settings declare a string with
`constraints: {format: json_object}`. YAML objects under `modules.<module>.config.<parameter>` and
JSON object strings normalize to the same environment value and remain one setting for change effects.
Unknown projection names, malformed JSON and empty source values fail before resource provisioning.

## Application entries and catalog consumers

A Module publishes personnel URLs through applications in module.yml, separate from IAM client registrations.
Declare bilingual text, kind: user/admin, primary category first, url or an owned url_from, and an explicit
access/visibility rule. UI-less Modules declare applications_not_published with a reason.
An existing execution point uses visibility.mode: access; local URLs use subjects and administrative
entries must resolve solely to platform_admin. A conditional UI uses enabled_by referencing a declared bool.
Native authorization references groups_from through declared environment access. Source PNGs stay inside the
Module; Runner scales missing sizes and never exports source filesystem paths or credentials.

An IAM consumer declares application_catalog.consumes: true, limitations, the fixed private read-only
/run/anas/application-catalog mount and an assets-only public mount. Its render Hook reads the transient
ANAS_APP_CATALOG_FILE and projects existing native IAM objects. The source catalog remains authoritative;
the separate user_portal protects APIs and icons using current IAM/AD state from this private bundle. See the [catalog design](/architecture/app-catalog-design).

### Portal backend credentials

New Modules, new administration entries and changes to local administration authentication **must
support portal credential retrieval and separate username/password copying** whenever the backend
does not use IAM and ANAS manages its username and password. Publishing a login link alone is not
sufficient. Eligible built-in `kind: admin`, `access.mode: local` entries must explicitly declare `credentials`.
Use `local_account: primary` for a declared local account with the same management entry,
or `username_from` / `password_from` for two distinct variables under the publishing module's
environment prefix. These alternatives are exclusive; IAM, external and user entries cannot declare
credentials. Runner freezes references in the deployment manifest and publishes only the
`credentials_available` flag in the catalog and cards, never source keys, passwords or service tokens.
anasd reads current local-account values from the existing Secret Store, or applied environment values
from the active running deployment. The host must separately grant the entry to the calling service.
The portal checks current administrator access and reuses its five-minute recent authentication.
See [service APIs](/en/architecture/service-api) for configuration and deployment.

Modules declare their own credential source and reuse the shared portal/anasd implementation; they
must not add a separate token mechanism or password API. The source must belong to the Module and
match the actual administration login. Prefer a managed local account; an existing configuration-based
administrator may reference the active deployment's username/password environment variables. Never
mount the full Secret Store, persist another backend-password copy, or put secrets in catalogs, URLs,
logs, preferences or documentation.

IAM/ForwardAuth backends without separate credentials are not applicable. Directory user logins,
configuration-only passphrases, database root credentials and IAM break-glass accounts must not be
misrepresented as ordinary backend credentials. An inapplicable Module must explain its actual
authentication and reason in both README languages and technical pages. `access.mode: local` alone
does not establish eligibility. This rule governs future integrations; it does not claim that existing
undeclared entries already support credential retrieval.

Acceptance must cover administrator retrieval and separate copying, rejection of ordinary/revoked
users and invisible/disabled entries, reuse and expiry of the existing five-minute authentication,
current values after rotation/deployment, safe failure and automatic recovery when the service token
becomes available, secret-free auditing and dialog cleanup. A real deployment must also verify login
to the matching backend with the returned credentials. The operator explicitly grants each application
ID on the host; Module declarations and workspace restores cannot grant themselves access. Record
evidence and outstanding work in the Module's paired implementation plan.

### Group descriptions and the shared catalog

Declare group metadata in the owning Module's `identity.groups`: `id`, `name` (or `name_from` / `names_from`), `parent_dn_from`, `managed`, `category`, `order`, `risk`, `display_name` and `description`. English is required; Simplified Chinese is optional. `risk` is normal/resource/domain and never grants directory permissions. Dynamic capability families declare `select_prefix: <module>_` and `name_prefix: CAP_`; text may include `{name}`. `when` references a resolved boolean. Only the selected directory Provider declares system descriptions by `sid` or `domain_rid`; these groups are not created from metadata. Do not duplicate APP_ names already defined by `identity.application_group`.

Compose consumers declare `identity.group_catalog: true` and mount `${ANAS_IDENTITY_GROUPS_DIR}:/run/anas/identity-groups:ro`. Writable and publicly served mounts are rejected. Core supplies the path and digest. The immutable artifact lives at `.anas/deployments/<id>/shared/identity-groups/catalog.json` and is shared by consumers without synchronized copies. Membership and actual rights always come from AD.

### Required icons for new modules

Every module with a human web entry or IAM sign-in application must keep a dedicated PNG of at least 512×512 in `assets/` and declare it through `applications[].icons.source`. Generic placeholders are not acceptable. Prefer official high-resolution PNG/vector artwork; redraw from the original mark only when needed. Keep originals, attribution, checksums and `icon-source.json`, identifying generated artwork. Runner produces rounded PNGs at 16/32/48/64/128/256/512 while retaining original sources. Casdoor uses 512px to avoid enlarging low-resolution images.

An IAM client without a catalog card still declares hidden branding (see `user_portal`: `hidden: true`, `access.mode: iam`, `visibility.mode: authenticated`). This enriches its native login logo without a visible self-link. Overrides cannot expose an ungated IAM brand. Gated applications retain access filtering. Only backends without human entry points use `applications_not_published` with a reason.
Update both built-in themes and attribution for a new entry, run `node scripts/application-themes.mjs --render` / `--check`, and verify native IAM application, sign-in and reauthentication logos. See the [theme guide](/en/guide/application-themes).

Modules with multiple public Web names may declare features.domain: true and features.additional_domains containing up to eight of their own non-sensitive *_DOMAIN hostname keys. Other-module references, URLs, ports and secrets are rejected. After calculate, Root validates and appends the names with the same module owner to the existing DOMAINS protocol. Additional names are also reserved against compute-lease ingress overlap. Existing modules retain their single-domain behavior when the feature is absent.

## Shared Go image build checks

`go run ./cmd/check-shared-build` verifies dependencies in the sources actually copied by each Dockerfile, across
platforms. Files elsewhere in a shared local build context do not become inputs merely by being in that context.
Compose entries are matched by both context and Dockerfile; a second image built from the same context may have
different shared inputs. This is a static gate and does not substitute for building the image.

## Mail Access Webhook integration

Status: approved target integration rules as of 2026-11-02; the formal Contract and subscription APIs are not fully implemented. Mail consumers must follow the [Chinese Mail Webhook and Module integration specification](/architecture/mail-access-webhooks). Its illustrative fields are not existing manifest capabilities.

Register the consumer endpoint, protocol version, and required/supported notification, full-body, subscription-pagination and attachment/raw MIME retrieval interfaces. Registration grants no user access. The Module's mail settings must link to the Provider's published `configuration_url`; users select the receiving Module, their mailboxes, filters, delivery mode and optional history in mail. Capability declarations cannot automatically authorize history.

Bind configuration and events to the same verified person anchor in a trusted identity domain. Validate signatures, audience bindings and current permissions; do not route by email address, arbitrary ledger IDs or the current browser account. Persist event receipt and process push, history, retries, overlapping subscriptions and pages idempotently using the local user and stable message ID. Acknowledge only after durable receipt; notification acknowledgement does not mean the complete original has been saved. Follow the specification for attachment/raw MIME access, revocation, expired cursors and recovery, and record real consumer acceptance in the Module's paired plan.
