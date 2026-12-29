# Forgejo technical implementation

The Debian guest release builder requires the distribution-provided Debian archive keyring. An actual
Ubuntu build showed debootstrap warning and continuing without Release signature verification when it
was absent; HTTPS and same-source package hashes do not replace authentication. Before reserving a
revision, the artifact CLI checks the fixed root-owned keyring and rejects disabled or ambiguous
verification. A remaining unverified-source warning also prevents recording an image even after exit 0.
This neither installs host software nor accepts a caller-selected keyring path; diagnostics retain only
a fixed reason, not raw builder output.

## Runner user-namespace policy

Ubuntu's unprivileged-userns mediation also applies inside an Incus AppArmor namespace. The outer
nesting policy's permission does not guarantee that an unprofiled Debian guest program can create one.
The fixed image now includes a public policy attaching only to `/usr/bin/podman` and permitting `userns`.
Its `flags=(unconfined)` preserves the guest's previous inner baseline; it does not remove the enforced
outer policy, alter a global sysctl, or enable privileged/raw configuration.

An official parser package and a fixed conditional oneshot load the policy where that kernel mechanism
exists. The engine user manager explicitly depends on successful completion. The policy is outside the
generic autoload directory and ordinary guest programs do not acquire this permission. A changed recipe
requires a new immutable revision and native checks of automatic loading, generic-userns denial and real
OCI execution. Root-cause observations, the separate candidate-policy control and actual new-image results
are tracked in [`2026-09-24-forgejo-runner-userns-policy.md`](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-24-forgejo-runner-userns-policy.md).

The first new policy image built, exported and reused successfully, but failed generic-userns refusal
and is not admitted as runtime-ready. The official parser package also enabled a distribution-wide
autoloader containing a permissive fallback. A fixed drop-in now constrains both boot and reload of
guest `apparmor.service` to the same Podman policy. The service stays enabled and runs the parser; its
existing no-unload stop semantics remain. Package profile files are retained without implicitly loading
them as additional permission sources. No AppArmor kernel mechanism, outer Incus policy or old image
is disabled or rewritten. Diagnostic controls and a new immutable image require separate native evidence.

On 2026-09-25, a fresh Ubuntu 26.04 amd64 VM built, exported and reused immutable `policy-loader-r1`.
All ten image/policy/rootless-OCI gates and all five real workflow scenarios passed. Original events
were independently checked for unique run/pass pairs and package completion. Ordinary userns creation
remained denied, the host restriction stayed enabled, and no guest policy or CA was installed manually.
Normal shutdown and unchanged physical-host Docker/network baselines were verified. This is not signed
publication, a complete business-stack deployment or acceptance on other platforms. See the
[fixed-loader evidence](../../../dev-docs/reviews/2026-09-25-forgejo-fixed-policy-loader.md).

## Cleanup before stopping

The fixed OIDC container helper runs the upstream CLI to read, add/update, and verify the source.
Its total execution budget is 180 seconds; ordinary container commands retain 45 seconds. A shorter
caller deadline takes precedence, and failed subprocess output remains private. This allowance does
not change readiness, OIDC validation, or failure compensation. Only exact, fixed helper reasons identify
a failed read, reconciliation, or verification; arbitrary CLI, Docker, or discovery output stays private.

The explicitly declared `before_stop` phase runs the old deployment's frozen Hook and private environment
after Core verifies Compose project ownership. Its secrets map is empty: newer credentials from the current
Secret Store are not appended to the old Hook's frozen projection. The Hook sends a bounded graceful stop only to the exact
observed controller container ID, keeping its API and compute network available until cleanup completes.
If a disabled controller remains Created after application startup failed, the Hook starts that exact
process to perform cleanup, then verifies the same ID and successful exit. Created controllers in enabled
mode and previously failed exits retain the existing refusal behavior.
Two terminal reads must confirm the fixed entrypoint, mode and successful exit. Unknown/replaced containers,
failed exits or unfinished cleanup block removal; this phase never changes an account. The next disabled
deployment's `local_account_apply` invalidates the managed password under its existing ownership rules.
Combined native lifecycle acceptance and full business-stack acceptance are recorded separately.

On 2026-09-25, an explicitly routable Ubuntu 26.04 amd64 fixture passed all ten stages and five Core
stop cases: an executing workload, instance/root-disk/active-registration cleanup, password rejection
after disabling, the same account running a new workflow after reenabling, and retention of containers,
state and credentials when cleanup is uncertain. Soft-deleted Forgejo registration rows are not counted
as active; read-only database facts and the live scoped API are checked separately without deleting
history. Normal shutdown and unchanged physical-host Docker/network baselines were verified. This is
not default-DROP Docker compatibility or a complete IAM/PostgreSQL business-stack acceptance. See the
[combined-stop evidence](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-25-forgejo-stop-forwarding-continuation.md).

## Internal CA projection to the Runner

On 2026-09-24, a fresh Debian 13 amd64 VM built/exported immutable `trust-r2` and verified that a second
build reused its original digest. All nine image/engine pass events and the normal, failure, cancellation,
retained-state crash recovery and unapproved-repository scenarios passed. The production stdin CA path had
no manual guest-trust adapter. An independent live observation also matched the system roots to the baked
image and the temporary bundle to those roots plus the public fixture CA. Resource cleanup, normal VM exit
and the physical host Docker/network comparison passed. See the
[acceptance record](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-24-forgejo-runner-trust-projection.md).

The Actions controller and preflight mount only the fixed public `anas-internal-ca.crt` read-only, not
its private key or the containing certificate directory. When Actions is enabled, the opened single-link
root-owned, non-writable file is read with a size limit and identity readback. Its contents must be current
CA certificates permitted to sign certificates; leaves, private keys, duplicates and malformed PEM are
rejected. A standalone controller without this Module mount may retain the guest's public system roots;
an existing invalid input cannot silently fall back. Changes take effect when the controller is recreated,
not through workload-selected trust or live unverified replacement.

The registration token remains exclusively in the first 40 stdin bytes. Optional public CA bytes follow,
with only their bounded length (at most 32 KiB) and SHA-256 commitment in argv. Rootless-engine admission
happens first. The fixed `anas-forgejo-runner-input` then runs as runner-agent, not root, and exclusively
creates non-symlink 0600 files, rejecting truncation, trailing bytes and digest mismatches. It combines the
public system roots and deployment CA in `/run` for this one-job's fixed `SSL_CERT_FILE`. Neither the guest
system CA database, Podman trust, workflow OCI images nor Incus management trust is changed. Exit, signals
and failed launch clean up both the token and temporary trust file.

This supplies the controller-to-Runner service connection, not CA installation for arbitrary workflow
images, git checkout or private registries inside them. Old images reject the new flags before reading a
token, so this requires a new immutable recipe/revision, never mutation of an old artifact or implicit
rebaking during apply. The native one-job entry no longer uses a file-push/update-ca-certificates adapter;
actual results must be recorded against the new artifacts separately.

## Shared build inputs for the compute controller image

The Go build stages for the Forgejo entrypoint, controller and bundled Incus CLI are pinned to
`1.26.12-alpine` to avoid reusing a floating older layer without standard-library security fixes.
The repository minimum is Go 1.26.12; HTTP/SSH dependencies use `x/net v0.64.0` and its required
`x/crypto v0.60.0`.


The Actions controller and one-shot compute initialization service use the same Dockerfile. A source
checkout resolves the named `shared` context from `../..`; a copied staging module must explicitly set
`ANAS_SHARED_BUILD_CONTEXT` to its matching absolute ANAS source root, not a runtime data directory.

Both Go and Alpine runtime bases honor `DOCKER_HUB_REGISTRY`; an explicit `GO_BUILDER_REGISTRY`
overrides only the Go stage. `GO_MODULE_PROXY` first downloads the external `golang.org/x/sys`
dependency pinned by go.mod/go.sum. Compilation then uses `GOPROXY=off` and repository code from
`shared`, preventing fallback to a published repository copy. The separately pinned upstream Incus
CLI module `v7.3.0` is built in a separate module with the HTTP/SSH security versions above;
these tool dependencies do not enter the ANAS module. It also uses `GO_MODULE_PROXY`, falling back to
`GOPROXY_URL` and the official source. That CLI reports `7.3`; its display version must not be
confused with the Go module tag's trailing `.0`. Transport settings do not enter the runtime
environment, disable Go checksum verification or carry proxy credentials.
The build stage uses `go build -o /out/incus` for the target platform. Go rejects
cross-compilation with `go install` when `GOBIN` is set.

`check-shared-build --json` validates and describes inputs only: it neither executes Docker nor reads
runtime `.env`. The isolated VM gate in `test-env/fixtures/incus-shared-build/README.md` runs six
source/staging builds and checks controller/CLI binaries, non-root identity and input digests. This
does not replace actual Forgejo one-job, guest lifecycle, signed publication or complete Core deployment.

## Consistent cgroup ownership for OCI create and exec

`anas-podman.service` and its socket belong to the engine's systemd **user manager**; the socket is
enabled only for that account. A system service with the same UID is not the same cgroup authority.
Podman uses `--cgroup-manager=systemd` so create, exec and resource limits share one owning manager.
A fixed `user@1002.service` drop-in establishes PrivateTmp/ProtectSystem=strict in the system manager,
allowing writes only to the engine home, shared socket parent and private runtime, then passes that
mount isolation to the user units. Delegation, CPU/memory/PID limits, no-new-privileges, separate UIDs
and socket mode 0660 remain. Neither the engine nor its private bus is enabled for the agent.

The complete `.config/systemd/user/sockets.target.wants` directory chain is explicitly engine-owned,
group actions-engine, mode 0700. Assigning only the deepest directory can leave root-owned parents
that prevent first-time engine configuration. A previously initialized guest can hide this defect;
immutable admission therefore also checks private configuration ownership on cold boot.

The retained cgroupfs candidate `lab-r9` demonstrated why successful exec is insufficient: inspect
declared 128 MiB/32 PID, but actual tasks remained in the service cgroup with memory.max=max. That
candidate is rejected. Configuration values are not enforcement evidence, and cgroups are not disabled.

Immutable-image admission now requires `rootless-oci-exec-limits`: the actual agent drives create and
exec through the fixed socket using a digest-pinned OCI input, then computes effective cpu.max,
memory.max and pids.max across the task's visible cgroup ancestry and checks NoNewPrivs. It requires
0.5 CPU, 128 MiB, 32 PID and NNP=1, below the outer lease so the outer limits alone cannot pass.
A working info API or a disposable guest with a manually patched service cannot satisfy this gate.
The separate workflow matrix covers normal and
deliberate failure, controller SIGTERM cleanup and SIGKILL recovery with retained state, not Forgejo
web cancellation, state-volume loss, VM/ARM64 or production release acceptance.

## Runner startup permission corrections (2026-09-22)

Actual image testing found that the private build umask had left guest `/` at 0700, causing non-root
systemd services to fail at CHDIR. The recipe explicitly sets the guest root to 0755 while retaining
private archive and user-home modes. The engine account's passwd primary group must match the
service's actions-engine group; otherwise newuidmap rejects the process identity. The two UIDs,
private homes and token ownership remain separate.

`anas-podman.socket` creates the fixed API path with mode 0660, owned by runner-engine and the
actions-engine group. Podman inherits the systemd listening descriptor instead of creating a 0600
socket itself. Tmpfiles creates only the fixed shared 0770 parent and private 0700 engine runtime
directory. The service requests cgroup delegation; this does not enable privileged jobs, arbitrary
volumes. The later Provider namespace-policy adjustment needed for actual OCI execution is described below.

These are source corrections; actual candidate-image and one-job acceptance is recorded in
[the runtime review](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-22-incus-onejob-runtime-completion.md).

This document records the `forgejo` container adapter, hook, security boundaries, and validation entry points.

The default Runner recipe explicitly sets `/etc/forgejo-runner` and `/usr/local/libexec` to root:root,
mode 0755. These directories contain only public configuration and executables. The private builder
umask must not make their parent traversal root-only and prevent `runner-agent` from reading a 0644
configuration file. Home, token and archive permissions are not changed recursively. Recipe changes
require a new immutable revision. Native image admission now checks configuration readability as the
actual Runner account; a root-owned `--version` probe or working engine API is not sufficient.

The rootless engine also needs a real guest systemd user session for UID 1002. The recipe explicitly
installs `dbus-user-session`, enables engine-only lingering offline, and makes the engine service depend
on `user@1002.service`, using its private `/run/user/1002` runtime and bus. The shared API remains an
independent 0660 actions-engine group socket; the agent does not gain access to the private runtime.
An actual container start failed when aardvark-dns could not reach the user scope bus, which `podman
info` alone did not detect. No persistent Runner is enabled; user-session setup itself does not change
Incus policy or business-host systemd settings.

The Provider now fixes inner OCI namespace permission for the container tier; the client neither overrides
it nor accepts a caller nesting option. This is not nested virtualization, but it does expand the permitted
guest kernel-operation set. Project-level host-device/raw/privileged restrictions remain. Cross-trust
workloads still use VMs. See the [Chinese design](/architecture/forgejo-module-design), section 4.3.

<!-- generated:module-identity:start -->
> Status: current implementation; based on `17.0.1-r3` / `anas.module/v1`.
<!-- generated:module-identity:end -->

## Compose topology

The Actions preflight and controller join `compute-control` through their compute Resource projection.
For local host provisioning it references the pre-created external control bridge; Compose does not
own its creation or removal. The Forgejo Web service does not gain this host-network attachment.
`actions-control` keeps the default business gateway with `gw_priority: 1` (Compose 2.33.1+).
This topology declaration is not native mTLS, isolation or one-job acceptance evidence.

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_forgejo` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-forgejo:17.0.1-r3` | `actions-control, db, traefik` | 2 |
| `anas_forgejo_actions_controller` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-forgejo-actions-controller:17.0.1-r3` | `actions-control, compute-control` | 2 |
| `anas_forgejo_actions_preflight` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-forgejo-actions-controller:17.0.1-r3` | `actions-control, compute-control` | 1 |
<!-- generated:compose-topology:end -->

Web/API port 3000 is reachable only through Traefik. Built-in SSH container port 2222 is published directly as
`FORGEJO_SSH_PORT`. The root filesystem is read-only; `/tmp` is tmpfs and `/var/lib/gitea` is the application data
mount. The image extends `codeberg.org/forgejo/forgejo:17.0.1-rootless`. Its static wrapper fixes an initially
root-owned mount without following symlinks, drops permanently to `1000:1000`, and executes the upstream entrypoint.
The unprivileged readiness probe requests `/api/healthz` and requires HTTP 200
with JSON `status=pass`, including Forgejo's database/cache checks. The old
`/-/healthcheck` path returns 404.

## Configuration contract

| Path | Type | Constraints | Default | Default source | Environment | Input required | Must resolve | Sensitive | Editability | Effect | Purpose |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `forgejo.actions_allowed_scopes` | string | — | `""` | `static` | `FORGEJO_ACTIONS_ALLOWED_SCOPES` | no | no | no | yes | `container_recreate` | Comma-separated organizations or repositories authorized to consume ANAS Runner compute |
| `forgejo.actions_enabled` | bool | — | `false` | `static` | `FORGEJO_ACTIONS_ENABLED` | no | no | no | yes | `container_recreate` | The only shared switch for the Actions server and one-job Runner controller |
| `forgejo.actions_isolation` | enum (`auto`, `incus_vm`, `incus_container`) | — | `auto` | `static` | `FORGEJO_ACTIONS_ISOLATION` | no | no | no | yes | `container_recreate` | Isolation tier requested from the compute provider |
| `forgejo.actions_runner_image` | string | `format: json_object` | `""` | `static` | `FORGEJO_ACTIONS_RUNNER_IMAGE` | no | no | no | yes | `container_recreate` | Structured image reference; Core freezes the fingerprint before rendering |
| `forgejo.custom_git_hooks_enabled` | bool | — | `false` | `static` | `FORGEJO_CUSTOM_GIT_HOOKS_ENABLED` | no | no | no | yes | `container_recreate` | Allow repository custom Git hooks to execute server-side code as the Forgejo user |
| `forgejo.db_name` | string | — | `forgejo` | `static` | `FORGEJO_DB_NAME` | no | no | no | no: `migrate-forgejo-database` | `data_migrate` | Application database name |
| `forgejo.db_type` | enum (`auto`, `postgres`) | — | `auto` | `static` | `FORGEJO_DB_TYPE` | no | no | no | no: `migrate-forgejo-database` | `data_migrate` | Relational database type or automatic selection |
| `forgejo.domain_prefix` | string | `length: 1..63`; `pattern: ^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$` | `git` | `static` | `FORGEJO_DOMAIN_PREFIX` | no | no | no | yes | `container_recreate` | Service domain prefix |
| `forgejo.iam_protocol` | enum (`auto`, `oidc`) | — | `auto` | `static` | `FORGEJO_IAM_PROTOCOL` | no | no | no | yes | `container_recreate` | IAM login protocol; OIDC only |
| `forgejo.language` | string | — | — | `inherited` | `FORGEJO_LANGUAGE` | no | yes | no | yes | `reconcile` | Default UI language; browser and saved preferences take precedence |
| `forgejo.local_path_import_enabled` | bool | — | `false` | `static` | `FORGEJO_LOCAL_PATH_IMPORT_ENABLED` | no | no | no | yes | `container_recreate` | Allow imports from paths already visible inside the Forgejo container without adding a host mount |
| `forgejo.oidc_group_team_map` | string | `max length: 65536`; `format: json_object` | `{}` | `static` | `FORGEJO_OIDC_GROUP_TEAM_MAP` | no | no | no | yes | `reconcile` | JSON mapping of IAM groups to existing Forgejo organizations and teams; additions and removals apply at login |
| `forgejo.ssh_port` | int | `1..65535` | `2222` | `static` | `FORGEJO_SSH_PORT` | no | no | no | yes | `container_recreate` | Public SSH Git port |

The hook matches `DEFAULT_LANGUAGE` against the pinned 31-locale inventory and moves the selected locale to the
front of the complete `[i18n] LANGS/NAMES` list. Unsupported values warn and fall back to `en-US`.
Every upstream `FORGEJO__[SECTION]__[KEY]` setting is emitted in the uppercase form accepted by the ANAS Hook ABI;
the double-underscore section/key mapping is unchanged, so no lowercase section key is rejected by the Runner.

## Database and persistent state

Forgejo consumes a retained `primary_database` Resource. Only PostgreSQL (`postgres`) is accepted; legacy MySQL/MariaDB configurations fail without migration or deletion.
The database owns users, organizations, metadata, issues, permissions, and sessions. `/var/lib/gitea` owns Git
repositories, LFS, packages, attachments, SSH state, indexes, and application configuration. Database name/type
changes are explicit data-migration boundaries.

## OIDC and session flow

`calculate` publishes client `forgejo`, callback `<domain>/user/oauth2/anas/callback`, scopes
`openid,profile,email,groups`, and claim mappings. With application filtering enabled, IAM admits
`APP_forgejo`, `APP_all`, and administrators.

`after_start` sends the desired auth-source document through container stdin. The helper idempotently executes the
pinned `forgejo admin auth add-oauth/update-oauth` command for source `anas` and maps the administrator group to
site administrators. Upstream offers no secret-stdin option, so the secret is briefly present in a helper child
process argv inside the container, but never in host `docker exec` argv, hook output, or error text. The OIDC secret
therefore uses manual `migrate` rotation rather than the unified transaction.

External JIT registration is enabled, open registration and automatic account linking are disabled, and sessions
use the database provider. `/user/logout` clears the application session first, then starts RP-Initiated Logout
as described below; the hook registers `POST_LOGOUT_REDIRECT_URIS=<FORGEJO_DOMAIN_FULL>/user/oauth2/anas/logout-callback`.
On port 443 `FORGEJO_DOMAIN_FULL` omits `:443`: Forgejo drops the default port from `ROOT_URL` and builds its
callback URIs from it, and LLNG matches registered URIs as exact strings, so both sides must agree.

### OIDC logout in both directions (back-channel receiver and RP-Initiated Logout)

Upstream 17.0.1 has neither an OIDC Back-Channel Logout receiver nor RP-Initiated Logout (the source contains no
`backchannel`, `logout_token`, `end_session` or `post_logout`; `SignOut` only destroys the local session and
returns home), and no setting replaces them. The image build recompiles `/app/gitea/gitea` from Forgejo's official source release
`forgejo-src-17.0.1.tar.gz` (vendored modules, built frontend and bindata included; SHA-256 `d6b32ac7…f2fd4d`, equal
to upstream's published `.sha256`); the runtime image, paths and user remain upstream's rootless image. The change
has two parts:

- `forgejo/oidclogout/`: standard-library-only verification and matching logic, copied unchanged into the Forgejo
  tree as `modules/oidclogout`; its unit tests run during the build. It reads `issuer` and `jwks_uri` (HTTPS only)
  from the `anas` auth source's discovery document, caches keys for 5 minutes and refetches at most every 30
  seconds on an unknown `kid`; accepts only RS256/ES256 (RSA ≥2048, P-256); rejects `crit` and non-logout `typ`;
  checks `iss`, `aud` (with several audiences `azp` must be this client), `iat` no older than 5 minutes and no more
  than 30 seconds ahead, optional `exp`, `jti`, exactly the back-channel event (an empty object), no `nonce`, and
  at least one valid `sid`/`sub`. `jti` replay state lives in process memory and covers the `iat` window; after a
  restart the same token may be processed once more within that window, which can only delete again the Forgejo
  sessions of an IdP session that has already ended.
- `forgejo/patches/0001-oidc-logout.patch` (one patch for both directions): when OIDC sign-in writes `uid`, the
  same session regeneration also writes `anas_oidc_provider/sid/sub` and the raw ID Token `anas_oidc_id_token`
  (from the token endpoint's ID Token; not kept above 8 KiB); it
  registers `POST /user/oauth2/{provider}/backchannel-logout` without session/CSRF middleware; the handler walks the
  `session` table, decodes rows with Forgejo's own gob decoder, deletes matches, and sends the same eventsource
  `logout` event as `/user/logout`, so that session's established event streams close and its pages leave. The
  ANAS OIDC source uses `--skip-local-2fa`, so the local 2FA branch is never taken.

RP-Initiated Logout (app-initiated): in upstream `SignOut` the patch first reads the provider and ID Token from the
session, runs upstream `HandleSignOut` (deletes the database session, clears the remember cookie; the eventsource
`logout` event is unchanged), and only then looks up `end_session_endpoint`, reusing the back-channel discovery
cache (HTTPS only, 5-second timeout). With an endpoint it creates a 32-byte random `state`, stores it in an
HttpOnly, SameSite=Lax, 5-minute `anas_oidc_logout_state` cookie and answers 303 to the endpoint with
`id_token_hint`, `client_id`, `post_logout_redirect_uri` and `state` (the endpoint's own query is kept). Without an
OIDC record in the session (local accounts such as break-glass), an unknown source, unavailable discovery or no
published endpoint, it returns home: local-only logout. The new `GET /user/oauth2/{provider}/logout-callback`
always deletes the state cookie first; only a `state` equal to the cookie (constant-time compare) gets a 303 home,
anything else gets 400 `invalid sign-out response`; both with `Cache-Control: no-store` and
`Referrer-Policy: no-referrer`. After ending its central session the IAM sends back-channel notifications to the
other RPs of that SSO session (Forgejo included, which then has no matching session and answers 200). Sessions
signed in before the upgrade have no saved ID Token, so the redirect carries no `id_token_hint`.

Matching: with a `sid`, only sessions recorded with the same provider and `sid` (and the same `sub` when the token
carries one) end. A `sub`-only token resolves the account through `external_login_user` for that source and ends
all its Web sessions and `long_term_authorization_sso` tokens. Local sessions such as break-glass, other users and
the same user's other IdP sessions are untouched. Responses: 200 on success (including no match), 400 for an
invalid or replayed token, 404 for an unknown provider, 503 when keys are unavailable, 500 on a database failure
with the `jti` released for retry; all with `Cache-Control: no-store`. Logs carry only SHA-256 prefixes of
`jti`/`sid` and counts, never the token.

Long-lived credentials outside logout: access tokens (PATs), SSH/GPG/deploy keys, grants Forgejo issued as an
OAuth provider, Actions/Runner credentials and the non-SSO local "remember me" token. They are independent of
sign-in sessions and ordinary logout must not delete them; directory revocation still follows the next section.

The current Module consumes no directory capability, configures no LDAP source, publishes or consumes no
`anasIdentityAnchor`, and supports no SAML source. The pinned version exposes no interface that joins an OIDC
identity to a pre-provisioned LDAP user by an immutable id -- the OIDC source can only fall back to username or
email -- so LDAP plus OIDC dual provisioning is not implemented: OIDC JIT creates users and Forgejo continues to
own organizations and teams. The decision and the upgrade re-check trigger are in the
[Forgejo Module design](/architecture/forgejo-module-design) §2.2.

## Boundaries of a single identity path

With OIDC as the only path the Module keeps no directory copy, so it falls outside the scope of the
[directory event subscription requirement](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/directory-event-subscription.md)
and runs no watcher. On the OIDC side, `LOGOUT-R-021`/`R-022`: application logout ends the local session
first and then the IAM central session; IAM-initiated logout ends the matching Web sessions through the receiver above, but covers
sessions only, not the account or long-lived credentials after a directory disable/revocation. Directory
revocation has no automatic path, so per `DIRSYNC-R-014` this is the missing side and its fallback:

| Directory change | How Forgejo converges |
| --- | --- |
| Account disabled, deleted, or removed from `APP_forgejo` | **No automatic path**: an administrator must disable or delete the Forgejo account |
| Group membership change | Reaches teams through the groups claim at that person's next OIDC login |
| Rename or mail change | **The same account**: matched by `sub`; username and email are written only at creation, so the username stays frozen at the old value (verified with a test OIDC Provider on 17.0.1; real IAM directory rename acceptance remains separate) |

Access tokens and SSH keys never pass through a login, so "it converges at the next sign-in" does not hold for
them. Revocation has to act on the account itself.

**Verified on 17.0.1**: an admin PATCH containing only `prohibit_login` suspended the test OIDC user.
API tokens returned 403, Git HTTP/SSH pushes failed, and the existing Web session received an HTTP 200
suspension page instead of private file contents. This blocks access during suspension; it does not delete
credentials. Permanent revocation still explicitly deletes tokens and SSH keys. Admin token creation/deletion
was exercised; no separate auth-source or session API was found. See [interoperability baseline](/developer/forgejo-interop) §1.1.


### Directory attribute changes — implementation

One-to-one with the README's *Directory attribute changes*.

- **Where identity is persisted**: Forgejo's `user` table. The OIDC `sub` lands in the `login_name`
  column; `name` holds `preferred_username` and `email` holds `mail`, both written only when the
  account is created just in time. `external_login_user` additionally links the OAuth2 source to the
  same `sub`. The Module keeps no directory replica.
- **Matching key**: the `sub` in `login_name`. The Module does not choose this key — upstream's
  OAuth2 source fixes it, and the pinned version has no setting that binds an existing account by an
  anchor claim. That is exactly why the dual path fails in §2.2.
- **Refreshed at each login**: the groups claim, feeding team membership and the site-administrator
  mapping. Username, email, and display name are **not** refreshed.
- **Which interface performs revocation**: no directory revocation interface. The Module registers no
  directory-event watcher; the OIDC back-channel receiver only ends Web sessions and neither disables the
  account nor revokes tokens/SSH keys. Only an administrator, through Forgejo's admin UI or API, can revoke; the CLI has no `prohibit_login` subcommand.
- **Reconciliation path**: none today. The entry point that would unlock one is below.
- **Technical obstacle**: upstream's OAuth2 source accepts no configurable identity field, and
  `ACCOUNT_LINKING` can only fall back to username or email. This is a gap in the sense of
  `DIRKEY-R-004`; per `DIRKEY-R-005` it is re-checked whenever the pinned version changes (the
  re-check trigger is `FORGEJO-R-066`).

**`DIRKEY-R-013` projection verdict: the Forgejo side was verified by the 17.0.1 protocol probe; real IAM migration remains separate.** The admin user list returned the exact OIDC `sub` in `login_name`, while the visible username and repository path remained distinct and stable. This proves the Forgejo-side premise, not the M2 Provider cutover.

After the switch this gains a capability it does not have today: the value in `login_name` will be
the anchor itself, so listing Forgejo's external accounts, diffing them against the directory's
admitted set, and revoking the difference reconciles exactly, without catching renamed employees. That
path needs no LDAP source and does not change how accounts come into being.

## Recovery and security boundaries

The `break_glass` account is generated per Module. On first apply, the helper asks the CLI for a random bootstrap
password, changes it through the loopback admin API, and verifies the managed password. The desired secret enters
neither CLI nor Docker argv. Forgejo stores local-account hashes with bcrypt, matching the manifest projection
format. Existing-account drift fails closed. Rotation is not declared because Forgejo's CLI cannot satisfy verified
rotate/rollback without placing the password in argv.

Actions defaults off and `forgejo.actions_enabled` is the sole switch for the server and controller. When it is on,
`validateActionsConfig` checks the three inputs Forgejo itself owns -- the shape of `FORGEJO_ACTIONS_ALLOWED_SCOPES`
(`{owner}` or `{owner}/{repo}` only), `FORGEJO_ACTIONS_CONTROLLER_PASSWORD`, and the 64-hex image fingerprint. The
Incus endpoint and client certificate are **no longer Forgejo settings**: the compute contract supplies them and
projects them into the controller, so the hook cannot validate them; the preflight below validates
project/quota/profile at run time. The controller polls approved scopes and creates one ephemeral registration and
one Incus instance per waiting handle. The token travels only through Incus exec stdin to guest tmpfs, and cleanup
covers completion, timeout, cancellation, shutdown, and persisted crash state. The provider-neutral compute boundary
fixes the restricted Incus project/profile and rejects raw configuration, host disks, physical NICs, cloud-init
secrets, and arbitrary devices. The guest uses separate Runner/engine users, rootless Podman, capacity one, no
privileged mode, no valid volumes, and no `host` label.

The Runner process uses `container.docker_host` and its startup environment to connect to
`unix:///run/anas-podman/podman.sock` inside the guest. Runner maps this socket into job containers
at `/var/run/docker.sock`, so `runner.envs.DOCKER_HOST` uses `unix:///var/run/docker.sock`. Only
the disposable guest rootless engine is exposed; the ANAS host Docker socket is unavailable.
Recipe changes require a new bake and a real secret-free container-build acceptance run.

### Isolation tiers

`forgejo.actions_isolation` picks the compute contract interface, and the contract default in `module.yml` resolves
`auto` to `incus_container`: an unprivileged Incus system container that **shares the host kernel**. `incus_vm` is a
QEMU/KVM machine with its own guest kernel but requires a KVM-capable host. The container tier is the default
because the target hardware does not reliably provide KVM (`INCUS-R-052`, `FORGEJO-R-024`); neither tier is selected
automatically from host capability.

Both tiers carry the same provider-side constraints -- restricted project, the four quotas, constrained egress, a
single managed NIC, no host disk, physical NIC, or arbitrary device -- and the container tier additionally has
`restricted.containers.privilege=unprivileged` enforced on the project. The only difference is the kernel boundary,
so scopes that span trust domains or execute untrusted input should set `incus_vm` explicitly (`FORGEJO-R-025`).

`TestModuleIsolationTierDefaultsToTheContainerTier` pins the two-tier set and the container default (`R-024`).
Core freezes the structured image reference; the Incus provider verifies its fingerprint, tier and target
architecture before issuing lease credentials (`R-026`). This does not mean all four architecture/tier guest
images have passed native acceptance.

### The control-plane account

`local_account_apply` verifies the separate `break_glass` recovery administrator through the existing helper
before calling `reconcileActionsAccount`. The fixed `actions-account` subcommand reads typed input from stdin;
neither the controller password nor recovery-owner password enters host argv, container environment or public
output. The fixed `anas_actions_controller` account remains a **site administrator**. Disabling its managed
password does not conceal or resolve that existing privilege deviation.

The controller's call set has four endpoints, all confined to approved scopes: `GET .../actions/runners`, `GET
.../actions/runners/jobs`, `POST .../actions/runners`, and `DELETE .../actions/runners/{id}` (under `orgs/{owner}`
or `repos/{owner}/{repo}`), using basic auth. Those endpoints need organization-owner or repository-admin rights,
not site-wide ones; site administrator is the consequence of having no per-scope granting path, and is a recorded
deviation (`FORGEJO-R-069`). The call set itself is pinned by
`TestForgejoClientNeverLeavesTheApprovedScopeRunnerAPI`: four requests per scope, for both org and repo scopes,
all inside that scope's `actions/runners` subtree and none touching `/admin/` (`FORGEJO-R-068`).

With Actions disabled, reconciliation waits within a fixed deadline for the same immutable Docker container ID
to exit. Two observations must show the expected UID/GID, fixed entrypoint, no arguments, exit 0 and no restart.
The deadline reaches the actual inspect process. Missing/duplicate/aliased fields, replacement, cancellation
or failed exit never authorize password mutation. A controller lacking its lease but retaining unfinished work
fails without erasing state. State reads require a private parent and a current-user-owned, single-link 0600
regular file, bounded to 4 MiB with stable before/after identity. Links, missing workload inventory, duplicate
JSON fields and unsupported state fail closed. A genuinely absent fresh state is read without creating files;
orphan cleanup while enabled is handled by the periodic reconciliation described below.

The account helper uses only the fixed loopback API and verifies both the recovery administrator and the target's
numeric ID. A private HMAC receipt binds that ID, fixed name/email and pending/final state to the managed password.
First adoption of a legacy account additionally requires that its existing managed password authenticates that
exact account. Disabling persists intent, changes the password to a discarded random value and checks that the
old password gets 401/403; repeated disable does not rotate it again. Re-enabling restores only the same recorded
account. It does not delete users, reduce the site-admin role or revoke separately created tokens/SSH keys.
`test-env/scripts/server-forgejo-account-e2e.py` independently tests the actual account API. Full Core/Compose
feature-switch and running-job draining remain separate acceptance gates (`FORGEJO-R-070`).

Before Forgejo starts with Actions enabled, a one-shot process using the same controller image uses the shared
client to validate lease inputs, the pinned connection and read access to the restricted project's instance list.
Complete project, quota and profile readiness belongs to Provider ensure/inspect and cannot be inferred from
this read-only connection. Forgejo and the long-running controller depend on this
preflight completing successfully. With Actions disabled the preflight performs no Incus access and exits; it has no
separate feature state and is not a second Runner switch.

Empty queues create no Runner or instance, and no ANAS host Docker socket is shared. Controller state lives in the
named volume `forgejo_actions_state`, outside the `R-003` backup consistency point -- but **it is not freely
discardable**. Periodic `Reconcile` and `CleanupAll` check actual instances and paginated Runner lists. New
registrations carry scope/lease ownership signatures and can be reclaimed after state loss; objects without
provable ownership are retained. Preserve the volume and drain before changing the version,
scope, lease or password. See the orphan-recovery section below and `FORGEJO-R-046`.
A real independent Incus host, egress firewall, image build, and one-job E2E per tier
remain release gates. Git hooks and local-path import are independently
configurable and disabled by default. Hooks execute server-side code as the Forgejo user; local
imports can read only paths already visible inside the container, and Compose adds no host mount for the feature.
LFS and built-in SSH are enabled. The Web port is Compose-private and the v15 image wildcard
`REVERSE_PROXY_TRUSTED_PROXIES` default is replaced with loopback and RFC 1918 container sources. SMTP, object
storage, and external search remain out of scope.

Design decisions are recorded in the [Forgejo Module design](/architecture/forgejo-module-design). Remaining work
and explicit exclusions are tracked in the [Forgejo Module implementation plan](../dev-docs/plans/archived/forgejo-module.md).

Unit tests cover database mapping, locale fallback, OIDC metadata, secret stability, stdin boundaries, symlink-safe
ownership, local-admin bootstrap, and auth-source reconciliation. This round covers PostgreSQL/amd64, browser OIDC,
HTTP/SSH Git, LFS/package and restore remain release gates. The first public baseline is 17.0.1; compatibility
with unpublished development versions is not required. Upgrade/rollback E2E applies once an older public version exists.
ARM64 acceptance is explicitly deferred and does not block this amd64 conclusion; it is not reported as tested.
Pure hosting and Actions are assessed separately under R-054; current execution evidence is in the paired plan.

## Actions cancellation, uncertain creation and durable retirement

The controller installs its shutdown signal context before initializing compute. It persists the instance
name, workload and `create_pending` before Create; CLI timeout or cancellation does not establish absence
of daemon side effects. Temporary absence retains the pending record until the matching late instance can
be observed and deleted, preventing immediate reuse of the workload identity.

Provisioning compensation uses an independent context capped at two minutes while preserving the original
error identity. Retirement is persisted before cleanup; periodic reconciliation processes interrupted and
expired work before queue requests can exhaust the budget. Instance/workload mismatches also protect that
instance from the later orphan sweep. Failed terminal persistence restores the in-memory retirement record
so another successful save cannot forget it. A registration receipt still permits compensation after the
first state save fails, without requiring another successful write before deregistration.

State uses unique temporary files and file/directory synchronization rather than reusing an old `.tmp`.
Tokens remain absent from state. The optional new field does not establish safe downgrade to old binaries.
Lost-state orphan registrations, real daemon cancellation/late creation and one-job execution still require
separate acceptance; local adapter regressions do not establish those results.

## Frozen compute image configuration

Image settings now use structured objects (a single object for Forgejo, a runtime-keyed map for AI Agent).
Core projects these through explicit `spec_from` modes and resolves them before Hook calculation. Runtime
containers receive only frozen fingerprints: Forgejo reads the lease allowlist, AI Agent reads JSON image
bindings. The Agent hook reads `AI_AGENT_AGENT_RUNTIMES`, matching the manifest parameter; Compose passes
it to the orchestrator as `AI_AGENT_RUNTIMES`. No new dependency is introduced.

Incus requires explicit `image_architecture` for the daemon target. Ensure checks the fingerprint,
architecture and type in the lease project before registering trust. Missing images are imported only
from local supply matching the frozen reference, then read back; unavailable identical bytes fail instead
of resolving aliases or rebuilding during apply. Release-side baking and import have experimental
candidate evidence, but signed distribution and complete Runner engine/one-job acceptance remain pending.
See the [compute contract](../../../contracts/compute/docs/technical.en.md) for snapshot and rollback semantics.

## Lease naming key lifecycle

Core now generates and reuses an independent 32-byte compute `LEASE_SECRET`, separate from the client
certificate. Deployment/resource state store references; the consumer receives a sensitive base64 projection
and backup restores the same key. It is excluded from credential rotation. See the
[compute lifecycle contract](../../../contracts/compute/docs/technical.en.md#independent-lease-naming-key).
The dedicated rotation command and production HTTP publishing remain pending.

## Failed compensation still consumes scope capacity (2026-09-22)

Within a reconcile pass, the controller counts the actual workload record retained after provisioning,
not just successful returns. Rejected engine admission, uncertain creation and incomplete retirement retain
their scope slot until compensation is confirmed and the record is removed. This matches the next pass's
state-based accounting and prevents two retained instances when the per-scope limit is one. Global limits,
ownership checks and retry backoff are unchanged. Regressions cover retained failure, later release and
successful compensation without a phantom slot; interface fixtures are not real one-job acceptance.

## Runner API transport and native compatibility gate (2026-09-22)

The controller rejects every HTTP redirect so Basic auth and registration/deletion requests cannot
leave the approved scope's `actions/runners` call set. Successful queue reads require exactly one nullable
JSON array within 4 MiB. An empty-queue `null` (observed on Forgejo 15.0.7 on 2026-09-22) and `[]` are both
normalized to an empty array, but truncated, trailing and oversized responses cannot trigger empty-queue
cleanup. Whether the pinned 17.0.1 returns `null` or `[]` for an empty queue was not recorded separately; both
are accepted, and the 30-minute idle gate on 17.0.1 made 120 real queue requests without reconcile errors
(implementation plan §17.3). Transport/decoding
errors use fixed messages, preserve caller cancellation, and do
not echo endpoints or private diagnostics. Unknown JSON fields remain allowed for API compatibility.

`test-env/scripts/server-forgejo-runner-api-e2e.py` runs an independent, loopback-only Forgejo / SQLite of the
version given by `--forgejo-version` (the fixture's reported version must match) as an ordinary user inside an
explicitly identified disposable QEMU VM; the guest needs `git` for Forgejo's migration. The actual production
client exercises jobs/create/delete for repository and organization scopes, followed by independent
registration-empty readback. Random account passwords stay out of argv and test inputs are private.
This does not establish account-privilege convergence, the database matrix or real one-job execution.
It passed on 15.0.7 (2026-09-22) and again on the pinned 17.0.1 (2026-12-06, the official rootless image's
static binary, in a disposable QEMU VM on the test server): both scopes passed and registrations were confirmed
absent afterwards. The empty-queue body shape on 17.0.1 is still not recorded separately.

## Engine admission before Runner token input (2026-09-22)

`WaitForGuest` proves only that the guest entrypoint is executable. The new starter checks the actual
fixed guest Podman API as `runner-agent`, with a clean environment, before creating the token directory
or reading stdin. The command must succeed and explicitly report rootless=true. A service active state,
rootful result, malformed output, timeout or error cannot substitute for that check. Each probe has a
two-second deadline and one-second termination grace, with at most eight probes and seven one-second
pauses: a nominal 31-second wait, excluding scheduling overhead. Failure exits 69 with a fixed message,
without consuming the token, starting one-job, restarting the engine or relaxing its restrictions.
An already-active one-job retains the existing no-second-token behavior.

Behavior tests execute the unchanged shell with test-only PATH commands that stop before the first file
effect. Real coreutils timeout rejects a hung probe even after it prints true. Separate controller tests
cover instance/registration compensation and durable retirement retry ahead of an unavailable queue.
These are not real Podman or Forgejo workflow tests. The native image gate now allows a bounded
35-second readiness observation and emits only enumerated/numeric service diagnostics, never raw
journal text. Observations cannot turn a failed gate into a pass.

New recipe bytes require a new revision; archived `lab-r4` is unchanged. SSH to the selected host did
not complete its handshake in this continuation. The enhanced native gate has not run, and the original
engine exit 125 remains unresolved rather than being declared fixed by these local tests.

## Application catalog

Personnel entry metadata is declared in module.yml applications, including zh-CN/en text, a stable URL
source, categories and permission facts. Runner generates seven PNG sizes and an immutable deployment
catalog; only explicitly declared IAM consumers receive it. Local-auth entry visibility does not protect
the target URL. Native IAM display limitations and end-to-end acceptance are tracked in the
[catalog design](/architecture/app-catalog-design).

### Application icon provenance

`applications.icons.source` declares the 512px PNG. `assets/icon-source.json` records the official URL, original digest, redraw status and generation inputs; original artwork is retained alongside it. `node scripts/application-themes.mjs --check` verifies provenance and the original/minimal packages. Use `--render` after changing vector artwork; runtime code never loads SVG or downloads remote images. The global theme uses the shared catalog; personal themes affect the portal only.

## 2026-10-30: PostgreSQL, group mapping and lost-state recovery

The Hook requests team-mapping and administrator groups through the generic `CLAIM_GROUPS` JSON array.
The provider projects trusted membership separately from `ALLOW_GROUPS`; this neither grants application
admission nor creates directory groups. LLNG already returns actual directory groups.

The current candidate is `17.0.1-r1` and accepts PostgreSQL only. Legacy MySQL/MariaDB settings fail without
altering data. Existing `auto` settings bound to MariaDB are also rejected using Resource state or the active
deployment record, preventing a silent switch to an empty PostgreSQL database.
`oidc_group_team_map` has shape `{"IAM group":{"organization":["team"]}}`; the Hook sends it
through stdin and the helper explicitly sets `--group-team-map` and `--group-team-map-removal=true`.
An empty object clears configuration; memberships in teams removed from the map are not retroactively revoked.
Organizations and teams must already exist. Changes take effect at login, without directory sync or immediate revocation.

Both periodic `Reconcile` and `CleanupAll` enumerate lease-scoped managed instances and paginated registrations
in approved scopes. Instance names must match their workload IDs. Runner names carry an HMAC made with the
existing managed credential, bound to scope and lease sandbox. Tracked workloads remain protected, so orphan
scanning cannot bypass a failed ownership check. Listing failures prevent new provisioning but do not prevent
expired-workload retirement. Pagination continues to an empty page and rejects duplicate identities or overflow.

Recovery applies to registrations created by the first public baseline; unpublished experiments are outside the compatibility scope.
Registrations without a valid ownership signature are retained. Preserve state and disable/drain Actions before upgrading,
migrating the controller credential, changing its sandbox or removing authorized scopes. Do not routinely delete state.

The Forgejo Module reconciles only its OIDC source, recovery account and controller account. It does not register
business webhooks or clean up external consumers' accounts, tokens, SSH keys or hooks. Consumers own the storage,
audit and revocation of their management credentials.

## EFI boot for VM Runners

The generator selects VM packages directly for the target architecture, avoiding builder architecture filters that could silently omit the kernel and bootloader. VM recipes explicitly install Debian-signed GRUB and shim. A post-files action installs the EFI/BOOT fallback and EFI/debian entries and binds GRUB to distrobuilder's root filesystem UUID. Installing EFI packages alone does not populate the image's EFI partition; actual boot and read-only partition inspection reproduced the empty partition. These additional boot dependencies apply only to VMs and retain the compute client's Secure Boot=true policy. Generate a new recipe and immutable artifact revision after the fix; the container recipe remains unchanged.
