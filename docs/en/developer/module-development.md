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

For local reuse of Samba FS personal/public purpose directories, see the [Samba FS file-access standard](/en/developer/samba-fs-file-access). It separates filesystem permissions from SMB share restrictions, covers Module eligibility and all four shared configurations. Home/Share priority, collaborative editing/overwriting/deletion by public writers and initial basic-mode support are confirmed; consumer wiring still requires implementation and validation, and no generic mount API is established.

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
normally restore the published revision before commit and let `image-release` choose the
next formal number. A release candidate already accepted under its declared
revision keeps that number and all projections. The [release rules](release.md)
preserve a higher declared revision, allow gaps, and keep repeated calculation
stable. Hook, configuration-rendering, and other tests that need no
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
not branch on a Provider name or generate LLNG- or other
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
attributes. Forgejo requests its team-mapping and administrator groups this way. LLNG already returns actual directory groups and needs no extra membership copy.

OIDC consumers that distinguish directory admission loss from ordinary logout may request
`ANAS_IAM_CLIENT__<APP>__OIDC_CAEP_EVENTS=session-revoked` in the existing generic registration.
The [IAM logout and revocation contract](../architecture/iam-logout-revocation.md) is normative for the token format and
both sides' obligations.
The Provider publishes its supported set in `ANAS_IAM_BINDING__<APP>__OIDC_CAEP_EVENTS` during
calculate. Runner validates the intersection, backchannel URI, and subject-wide semantics
(`OIDC_LOGOUT_SESSION_REQUIRED=false`); unknown values, wrong protocols, and unsupported Providers fail.
Notifications identify the subject by `sub`, so a Consumer that requests CAEP must declare
`sub:<SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE>:1` in `ATTRIBUTES`; LLNG refuses to render without it. This
is an ANAS registration convention, not a clause of the CAEP specification.
The pinned LLNG/Immich implementation adds the [CAEP session-revoked](https://openid.net/specs/openid-caep-1_0.html)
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

Current status is explicit: Traefik declares an ANAS-default `primary` account
with application apply/rotate handlers. MeshCentral now enforces OIDC-only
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

### How parameters appear in the console

Names, help text and layout of parameters in the console settings page live in
`modules/<name>/presentation.yml`, which ships in the Module package. It only affects display; types,
constraints and validation still come from `module.yml`. One entry per parameter:

```yaml
module:                     # the Module's own console name and one-line summary, eight languages
  title: {zh-CN: …, zh-TW: …, en: …, ja: …, ko: …, fr: …, de: …, es: …}
  summary: {zh-CN: …, zh-TW: …, en: …, ja: …, ko: …, fr: …, de: …, es: …}
parameters:
  memory_limit:
    group: resources        # access identity storage features resources schedule logging localization credentials integration other
    format: size            # optional: list size duration url port pair, or a validation format from module.yml
    units: [M, G]           # only for size (B K M G T) and duration (seconds minutes hours days)
    advanced: true          # optional: folded by default
    label: {zh-CN: …, zh-TW: …, en: …, ja: …, ko: …, fr: …, de: …, es: …}
    help: {zh-CN: …, zh-TW: …, en: …, ja: …, ko: …, fr: …, de: …, es: …}
    values:                 # optional: display names of enum values, e.g. url → "Query an external URL"
      url: {zh-CN: …, en: …}
```

Unknown keys, a group or format outside the vocabulary, undeclared parameters, non-interface languages and
empty text all make the Module fail to load. Every built-in parameter needs a `group` and `label` and `help`
in all eight languages (`TestBuiltinParametersHaveCompletePresentation`); third-party Modules may omit them,
and missing languages fall back as in the application catalog. `help` says what the parameter does;
`config.changes.*.description` keeps describing what a change causes. The deployment's own global
parameters use `internal/runner/globals.presentation.yml`.
The console shows enum choices by their `values` names, or by the stored value when there is none. A
`dns_provider` parameter of a DNS engine Module (lego, ddns_go, ddns_updater) needs no `values`: the console
lists the providers `internal/dns/providers.yml` maps for that engine by name.

Built-in Modules must give a complete `module` title and summary (same test). The selection card's icon is the
portal's site-wide icon theme picture of the Module's application first, matching the portal, then the
package's `assets/icon.svg` (preferred) or `assets/icon.png`, at most 1 MiB, is the Module's icon on the
first-run selection cards; without one the card shows the name's first letter.

Sizes in `units` are binary multiples. For an `int` parameter the first unit is the stored unit, and the
console converts the chosen unit back to it: `max_original_bytes` declares `[B, M, G]`, so "20 MB" is saved
as `20971520`. Built-in `int` size and duration parameters must declare `units`
(`TestBuiltinIntSizesAndDurationsDeclareStoredUnit`). A `string` parameter stores the number followed by the
unit letter, such as `512M`. Use `json_object` only for parameters whose value is a JSON object, which the
console edits as key-value rows; declare no display format for JSON arrays. When a value does not fit its
control, the console falls back to editing the raw value.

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
Declare bilingual text (built-in entries need display_name and summary in all eight languages: zh-CN,
zh-TW, en, ja, ko, fr, de, es), kind: user/admin, primary category first, url or an owned url_from, and an explicit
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

Every module with a human web entry or IAM sign-in application must keep a dedicated PNG of at least 512×512 in `assets/` and declare it through `applications[].icons.source`. Generic placeholders are not acceptable. Prefer official high-resolution PNG/vector artwork; redraw from the original mark only when needed. Keep originals, attribution, checksums and `icon-source.json`, identifying generated artwork. Runner produces rounded PNGs at 16/32/48/64/128/256/512 while retaining original sources. The IAM sign-in portal uses 512px to avoid enlarging low-resolution images.

An IAM client without a catalog card still declares hidden branding (see `user_portal`: `hidden: true`, `access.mode: iam`, `visibility.mode: authenticated`). This enriches its native login logo without a visible self-link. Overrides cannot expose an ungated IAM brand. Gated applications retain access filtering. Only backends without human entry points use `applications_not_published` with a reason.
Update both built-in themes and attribution for a new entry, run `node scripts/application-themes.mjs --render` / `--check`, and verify native IAM application, sign-in and reauthentication logos. See the [theme guide](/en/guide/application-themes).

Modules with multiple public Web names may declare features.domain: true and features.additional_domains containing up to eight of their own non-sensitive *_DOMAIN hostname keys. Other-module references, URLs, ports and secrets are rejected. After calculate, Root validates and appends the names with the same module owner to the existing DOMAINS protocol. Additional names are also reserved against compute-lease ingress overlap. Existing modules retain their single-domain behavior when the feature is absent.

## Registered on-demand Compose instances

Status: internal candidate with local contracts and an isolated actual Docker/Core/hostd startup subset. Formal service installation and full product acceptance remain pending. Modules without this declaration retain their existing behavior.

Set `identity.require_application_group: true` with `identity.application_group: true` to require membership even when global filtering is off. Per-user templates imply this setting. Register `APP_<module>`, `APP_all` and the platform administrator group from `SAMBA_DC_ADMIN_GROUP_NAME` (default `Admins`) in that order in `ALLOW_GROUPS`. Each grants access to the user’s own instance.

Optional `runtime.user_instance.files` entries freeze `scope`, `purpose`, `access` and container `target`. Bind a `file_access.local_posix` provider implementing `inspect_identity`, `ensure` and `inspect` via `compose_exec`. Core supplies the verified actor and generated service name. Targets must be disjoint from one another and from private or system mounts. All files are retained.

For a newly provisioned stopped instance, pass only the Core-issued binding to `Lifecycle.RegisterProvisioned`. Registration never authorizes a request. Use `Acquire` for each request.

Declare either a static `runtime.user_instance` or a Hook-generated JSON file via `runtime.user_instance_file`. A generated template is limited to 64 KiB and supports either a guarded, token-authenticated Unix socket engine or a private dashboard port with application-managed OIDC. Core validates and freezes it in the deployment manifest at apply time. First access reads the active manifest without invoking the Hook. The service API reports a full registration pool with HTTP 409 and `instance_enrollment_limit`. The client returns `userinstance.ErrEnrollmentLimit`. It requires Compose and `identity.application_group: true` and excludes `instances_file`, `private_files_file`, `file_access_file` and `limits_file`. Declare the gateway `controller`, template `service`, `image`, optional `command`, container `state_target`, either `socket` or `port`, `health_path`, `auth`, `default_policy`, `policies`, `memory_bytes`, `cpu_millis`, positive enrollment cap `max_users` and `revoke_seconds`. Policies are `idle`, `background` and `always`. The template rejects host mounts and privileged options. Deployments with this declaration use `anas.deployment/v7`.

Dashboards with application OIDC require a Samba provider that implements `inspect_application`. Register the gateway and application callbacks on one client per module. After signature verification, the application must match `sub` to the instance owner. Keep application cookies within the current gateway session and clear them on logout from either layer. An empty personal policy inherits the deployment default. After access is restored, require a fresh IAM login and explicit owner confirmation before resuming the original instance.

For a Module with per-user instances, the application catalog generates `instance_console_url` for its primary user application. The application name must match the Module name and its URL must use HTTPS. The portal displays a same-origin `/_anas/instance` link in the existing application details. External entries and other applications omit this field.

Core stores the run policy, manual stop and administrative block in the workspace registry. The gateway restricts policy changes to the signed-in owner. A manual stop suppresses automatic startup until the owner visits or starts the application. At startup the gateway reads the policy and checks authorization with Core. Expand Per-user instances on the Modules page to view permanent user IDs, access, state, policy, recent activity and memory. Activity records wake requests and samples authenticated requests at most once per minute while running. Unverified state is shown as unknown. Administrators can stop, disable or re-enable ready instances. Each action retains data. Incomplete registrations can also be disabled or re-enabled. Disabling blocks retries. Once stopped, an instance can be restricted to the application default. This clears the previous choice. Lifting the restriction allows the owner to choose again.

Deletion requires the deployment, record generation and a matching instance ID in `confirm_instance`. Core persists `deleting` before checking the container identity, configuration digest and stopped state again. An interrupted operation requires fresh confirmation. When a token file disappears, the gateway must obtain a new ID and matching authorization receipt from Core before replacing the route.

Core reconstructs the expected file requests from the frozen template, registered subject and instance ID. Service generation checks the provider root and controller UID, then applies the verified UID, GID, supplementary groups and read-only flags. Token authentication stores one random credential per instance under `data/.user-instances/<module>/tokens`. Mount this directory read-only for the gateway. Gopeed also mounts the registration file alone read-only for startup recovery. Only Core replies can add new bindings at runtime. Never expose the entire instance data tree.

A change in supplementary groups invalidates the previous file receipt for startup. During provisioning, Core can prepare fresh grants and a replacement container for a stopped instance when the owner remains authorized and only the supplementary groups changed across all bindings. The ID, token and data stay in place. Changes in ownership, identity mapping, directories or permissions prevent this refresh.

`guard.config_json` holds a token-free JSON object as a string of up to 32 KiB. Core rejects duplicate fields and prefilled `guard.token_field` keys. At enrollment it inserts only that top-level field and sends `config.json` over standard input. Optional per-anchor `overrides` adjust file purposes, configuration, CPU, memory, process limits and quota. They cannot change the image or entrypoint.

For a token-authenticated Unix socket engine, `runtime.user_instance.guard` freezes the preparation service (`preparation_service`), a writable personal file target (`file_target`), minimum free bytes (`min_free_bytes`) and process limit (`pids_limit`). Both limits must be positive. Use `/state`, an IPC directory below `/run` outside `/run/anas`, and no command override. The preparation service must use the engine image and the fixed offline `/file-access-prepare` entrypoint.

Apply initializes the registry, token directory and socket directory. Controller startup excludes the preparation service and preserves engines defined in separate Compose documents. Core sends private files through standard input. It checks the root-owned receipt and the provider again before creating a stopped engine. Repeating creation preserves the container only if its Compose hash and deployment directory match. The controller uses the Unix socket. Only the engine joins its dedicated bridge. For host admission, hostd resolves a ready registration and checks the frozen service, image, mounts, process identity, resource limits and network. An incomplete registration or a change during the check denies admission. Dynamic controls use the observed container ID. Start requires the original token and a live provider check. Stop can resolve a registered engine after token loss. The Gopeed gateway provisions an instance on first access.

For each release, Core compares the effective user profile, dependencies and file grants. Core also compares the running or stopped container’s image ID with the local target image ID. A matching tag alone cannot authorize reuse. The sealed `instance_origins` map identifies the exact earlier receipt each unchanged instance may use. Only the active deployment may issue control requests. Core rechecks provider access and hostd verifies the registered container ID, creation directory and configuration hash. Stop affected instances before applying a profile change. During provisioning, Core removes only a verified, stopped container that needs replacement. Its mounts, registration ID and token survive. The next visit retries an interrupted operation. Restoring a backup clears the container origin and requires fresh verification before startup.

For an authorized `POST /api/v1/service/workspaces/{ws}/applications/{application}/instances/provision`, Core sets a 120-second provisioning deadline and a 130-second response write deadline to allow a final grant check and audit. Earlier cancellation or a shorter context deadline still applies. After a lost response the next visit checks the registered stage and instance ID for the same identity.

When freezing a deployment, Core requires `controller` to exist in the rendered Compose services and excludes the template `service` from normal startup. The provisioning request accepts only a verified `anchor`. The route is absent until a provisioning handler is installed. The registry lives in `data/.user-instances/<module>/registry.json` in the workspace. On Linux, a root anasd retains the workspace lock and passes a verified directory descriptor to a worker running as the workspace owner. The worker inherits neither the service environment nor supplementary groups.

A Compose Module may declare `runtime.instances_file: managed-instances.json`. Source or the existing render_env files output provides a canonical Module-relative file. Symlinks and paths outside the Module are rejected. Administrator apply reads strict JSON up to 64 KiB and freezes the mapping into deployment managed_instances; service requests never register instances or consult mutable Module source. Opt-in deployments use anas.deployment/v2 so older executors reject them instead of starting every user. Private-file declarations raise the version to v3; undeclared Modules retain v1. Current readers support v1/v2/v3/v4/v5.

```json
{"schema":"anas.managed-instances/v1","controller_service":"gateway","instances":{"opaque_a":"worker_a"}}
```

The Module owns permanent user bindings; instance IDs contain neither usernames nor identity anchors. Core knows opaque IDs and exact Compose services only. Controller and instance services must exist and be distinct. Instances reject automatic restart, deploy overrides and scaling. Managed Compose files reject extends, merge and include. Ordinary services cannot implicitly depend on instances through depends_on, links, volumes_from or a service namespace.

Administrator startup creates instance containers without starting them, then starts ordinary services only. Service calls use existing instances' start/stop, never create/up/remove or arbitrary exec, caller-provided Docker IDs, images, host paths or commands. Current file-binding checks may invoke the platform's frozen read-only Provider inspect operation; callers cannot select a command. Changed instance configuration may recreate the affected object during administrator create; the Module still owns persistent-data and upgrade safety. Backup resumption starts the controller only; the consumer must recheck authorization and recover intended background work without waking every stopped user.

The endpoint is POST /api/v1/service/workspaces/{ws}/applications/{application}/instances/{instance}/actions/{action}, available only on full-state direct TLS with a service token. Its exact grant is runtime.instances.control for the workspace and Module resource; existing host-controlled credential delivery remains the only source. Actions are inspect/start/stop. The body contains deployment_id, audit-correlation request_id and timeout_seconds from 1 to 300. Changes also require expected_generation from inspect. Recreation or a new start changes generation, preventing late old stop requests. request_id is not durable idempotency.

Operations check the frozen deployment and artifact digest, Compose endpoint/project/workspace ownership, a unique service container and its configuration hash. Current service grants and durable audit are checked around writes. Unknown outcomes fail; consumers retain capacity and inspect again rather than treating timeout as exit. Maintenance or incomplete transactions block calls without automatically recovering other Modules. Start also requires a running Module controller. Response state and health are separate; running does not mean application readiness.

After a start attempt, uncertain command outcomes, mismatched observations, grant withdrawal or audit failure trigger bounded cleanup before releasing the lifecycle lock. Core stops the original verified container ID and reads back that exact ID's PID and state. It must not reselect a target through changed Compose configuration or treat command success as proof of exit. Unconfirmed cleanup returns outcome_unknown; files and other containers are untouched. Docker's optional Health field is safely indexed, with absence meaning none.

This endpoint does not implement user admission, quotas, shaping, background-task detection or download recovery, and adds no host action authority. See [OpenAPI](https://github.com/anas-project/ANAS/blob/master/api/openapi.yaml), Docker [create](https://docs.docker.com/reference/cli/docker/compose/create/) and [start](https://docs.docker.com/reference/cli/docker/compose/start/).

## Unified userdata file-access declarations

This is an implemented candidate, not complete installation acceptance. A Compose Module may declare runtime.file_access_file: file-access.json, mutually exclusive with private_files_file, using strict anas.file-access-declaration/v1 JSON. Registered instances provide id, service, ipc_targets and resource id/spec. Spec names stable actor, purpose, access and container target, never UID, host source, command or credential. Core cross-checks managed instances, Provider and the exact Resource set and freezes anas.deployment/v5; old readers cannot ignore these fields and start a consumer.

After Provider readiness, Core confirms engines are stopped, invokes trusted ensure, prepares platform-derived state/config/IPC and writes actual UID/GID/groups plus exact bind overrides. The fixed /file-access-prepare one-shot has no network, whole DATA_PATH, user root or Docker socket; it receives only exact /state, /config and /ipc objects. The application first runs /file-access-guard with read-only root, no-new-privileges, cap_drop ALL and disabled image healthchecks. Includes, inherited mounts and other authority shortcuts are rejected.

Runtime restore supplies private RuntimeFiles at `applications/<instance>/<config-file>`; Hooks do not create/chown engine state themselves. Root-owned configuration/receipts grant exact engine/controller read access, state is engine-owned, and IPC uses precise ACLs with transient-only regeneration. The payload runs only after actual credentials and mounted objects are verified. Prepared alone does not release it.

The Samba Provider and Gopeed Hook have candidate wiring and isolated Linux kernel evidence. Shared scope, real AD/SMB/Compose, complete event revocation/recovery and Gopeed's independent host-resource admission remain unfinished. See the [file_access Contract](/en/reference/module-contracts/file_access) and [technical guide](/en/reference/module-contracts/file_access-technical). No automatic old-Home adoption, directory conversion or positive-quota downgrade occurs.

## Frozen private-file declarations

Status: retained independent private-area candidate. Current Gopeed does not consume this interface, and no migration or fallback into file_access is provided.

A Compose Module may declare `runtime.private_files_file: private-files.json`, using the same canonical relative-path and 64 KiB strict JSON bounds. Core freezes `private_files` into `anas.deployment/v3`; older executors must reject it. Example:

```json
{"schema":"anas.private-files/v1","grants":[{"owner_anchor":"11111111-1111-4111-8111-111111111111","storage_id":"0123456789abcdef0123456789abcdef","directory":"downloads","access":"write","service":"worker_a","target":"/downloads"}]}
```

The authoritative ownership and Module/purpose grants live at `${USER_DATA_PATH}/private/.anas/registry.json`, with 0600 files and 0700 directories. Render calls `internal/privatefiles.Propose` without mutating ownership, reusing a registered ID or proposing a random one. Administrator apply validates the actual Compose source/service/target/access, records ownership before preparing directories, and reconciles old grants only after activation succeeds. Interrupted preparation repairs directories under the same record. Compensation retains old grants; ordinary start and service calls only verify existing ownership. Removing enrollment retains owners and files, and must first stop actual consumers: deleting a grant does not unmount a running container.

The initial Compose profile requires explicit bind mounts with `bind.create_host_path: false`, exposing only `private/<storage_id>/<directory>`. Reject private roots, another owner's directories, overlapping targets, named volumes or uninspectable sources, include/extends/merge, volumes_from, devices, privileged and host PID. Reject missing/conflicting ownership, unknown existing directories, symlinks, wrong ownership/modes and multi-link metadata files. Trusted processes using the executor's UID remain inside the trust boundary; declarations do not prove container/network isolation, account admission or hard quotas.

Opt-in Hooks receive the read-only binding `ANAS_MODULE_SHARED_RUNTIME_STATE_PATH`, pointing to workspace `.anas/runtime-state/shared/<module>` for transient shared communication. Hooks cannot overwrite it or treat it as backed-up user data. runtime_restore must project the current deployment ID, including retained consumers, rather than continuing to submit an old ID.

Restore both ownership records and user files; never infer ownership from usernames, anchor paths or matching directory names. Current Gopeed does not consume this separate private-area interface; it uses file_access and actual personal identities instead. See the [private-file design](/architecture/user-private-files).

## Frozen runtime resource limits

Status: confirmed internal candidate with an actual Core/job-queue/hostd/kernel-limits subset. Formal service installation, complete resource measurement and recovery acceptance remain outstanding.

runtime.limits_file selects a Module-relative strict JSON file up to 64 KiB, frozen into the current v5 deployment. Managed instances must match the current file_access personal read-write intent by instance ID, service and file_target. Private-grant alternatives are no longer accepted. Requests cannot select devices, interfaces, paths or commands. A positive quota in the example is an intention and is refused without a Provider hard-limit capability:

```json
{"schema":"anas.runtime-limits/v1","download_bps":8388608,"upload_bps":2097152,"min_free_bytes":1073741824,"instances":{"opaque_a":{"service":"worker_a","file_target":"/downloads","quota_bytes":10737418240,"download_bps":4194304,"upload_bps":1048576}}}
```

Host actions now directly match protected runtime receipts against the deployment, Provider, actor, actual directory, and runtime credentials/mounts. Guard release additionally verifies the real kernel process. Missing preparation or network/space/startup proofs fail, without private-grant fallback. Unsupported positive quotas fail explicitly; zero still verifies the actual backend without directory mutation or subvolume conversion. Real installation and complete network/recovery acceptance remain separate.

## Shared Go image build checks

`go run ./cmd/check-shared-build` verifies dependencies in the sources actually copied by each Dockerfile, across
platforms. Files elsewhere in a shared local build context do not become inputs merely by being in that context.
Compose entries are matched by both context and Dockerfile; a second image built from the same context may have
different shared inputs. This is a static gate and does not substitute for building the image.

## Mail Access Webhook integration

Status: approved target integration rules as of 2026-11-02; the formal Contract and subscription APIs are not fully implemented. Mail consumers must follow the [Chinese Mail Webhook and Module integration specification](/architecture/mail-access-webhooks). Its illustrative fields are not existing manifest capabilities.

Register the consumer endpoint, protocol version, and required/supported notification, full-body, subscription-pagination and attachment/raw MIME retrieval interfaces. Registration grants no user access. The Module's mail settings must link to the Provider's published `configuration_url`; users select the receiving Module, their mailboxes, filters, delivery mode and optional history in mail. Capability declarations cannot automatically authorize history.

Bind configuration and events to the same verified person anchor in a trusted identity domain. Validate signatures, audience bindings and current permissions; do not route by email address, arbitrary ledger IDs or the current browser account. Persist event receipt and process push, history, retries, overlapping subscriptions and pages idempotently using the local user and stable message ID. Acknowledge only after durable receipt; notification acknowledgement does not mean the complete original has been saved. Follow the specification for attachment/raw MIME access, revocation, expired cursors and recovery, and record real consumer acceptance in the Module's paired plan.
