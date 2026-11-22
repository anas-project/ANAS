# AI Agent orchestration technical notes

## Shared source and build transport settings

The orchestrator compiles the current repository's compute types and validation through the named
`shared` context; it must not silently fetch another ANAS implementation. A staging build requires
`ANAS_SHARED_BUILD_CONTEXT` to identify matching absolute source. `check-shared-build --json`
verifies input bytes/modes and declarations only, without runtime credentials or Docker execution.

Both Go and Alpine runtime bases honor `DOCKER_HUB_REGISTRY`; an explicit `GO_BUILDER_REGISTRY`
overrides only Go. Declared third-party modules such as pgx use `GO_MODULE_PROXY`, falling back to
`GOPROXY_URL` and the official source while retaining `go.sum` and checksum-database verification.
These are build-only selectors, not runtime environment, proxy-credential or lease/guest permissions.

The isolated VM gate in `test-env/fixtures/incus-shared-build/README.md` builds source and build-only
staging layouts separately and compares final binaries. Compiling an image does not establish agent
runtime, external model calls, compute jobs or complete Core `build/apply` acceptance, and does not
enable unfinished runtime paths.

How the `ai_agent` control plane is put together and where its boundaries are. Configuration and
operation are in the [English README](../README.en.md); the acceptance criteria are the
[requirement matrix](../dev-docs/requirements/ai-agent.md).

<!-- generated:module-identity:start -->
> Status: current implementation; based on `0.1.0-r4` / `anas.module/v1`.
<!-- generated:module-identity:end -->

## Compose topology

The orchestrator joins the provisioned external control bridge through its `work_instances` Resource
projection without gaining a Docker socket or host service authority. Database connectivity remains
separate, and `traefik` keeps the business default gateway with `gw_priority: 1` (Compose 2.33.1+).
Native control-bridge connectivity, certificate isolation and job lifecycle acceptance remain separate.

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_ai_agent` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-ai-agent:0.1.0-r4` | `db, traefik, compute-control` | 2 |
<!-- generated:compose-topology:end -->

One long-lived service. It is `read_only`, `cap_drop: ALL`, `no-new-privileges`, runs as `65532`, and
has no host Docker socket and no mount outside the ANAS data tree. Its persistent writable path is the
session volume, alongside temporary tmpfs mounts. It retains control-plane files; remote CLI persistence and resume are not yet wired. Forgejo is
reached over its own published HTTPS URL, verified against the mounted internal CA -- there is no
private side channel between the two containers.

## Runtime wiring and the target instance model

As of 2026-11-11, `main.go` also runs the inbox consumer in `consumer.go` (one batch every 2 seconds).
Only the minimal reply path exists: a signed `issue_comment` webhook (`created`, not a pull request) that
explicitly `@`-mentions an agent account → `RequestForEvent` + `PolicyEngine.Decide` (refusals audited) →
one new comment in the same issue through `Conversation.Say` with that agent's token; the outbox key is the
delivery id, so redelivery or restart does not duplicate it. A refusal is answered with its reason and never
calls a model. Answers come from the `Responder` interface; the deployment uses `UnavailableResponder`, which
returns `ErrModelUnavailable` (compute has no bidirectional persistent CLI channel or guest job exit
confirmation), and the comment states that no answer was generated instead of inventing one.
Since 2026-11-12, `IdentityReaders` builds both readers from delivered configuration. Compose passes samba_dc's
shared read-only bind, user/group DNs, the `OU=Cap` DN and the anchor attribute as `AI_AGENT_LDAP_*`; the usage
group DN is fixed to `CN=CAP_ai_agent_use,<Cap DN>` and the server is verified against the mounted internal CA
(`AI_AGENT_LDAP_CA_FILE` overrides it). A binding that is present but invalid stops start-up.
Since 2026-11-13, as confirmed by the user, the Forgejo reader no longer needs a delivered source ID and trusts any
external authentication source (`source_id > 0`): the Forgejo that ANAS configures has exactly one external source,
the IAM OIDC login, and local accounts (the Forgejo administrator and agent accounts, `source_id = 0`) are always
refused. The premise silently breaks if someone adds a second external source by hand. Without a delivered LDAPS
binding the directory reader stays nil, so every mention is refused, audited and answered with "identity checks are
unavailable", and start-up logs what is missing. Tokens stay in memory: `TokenHolder` receives `TokenSink`
and, at start-up, rotates each recorded identity that has no in-memory token once.
Interaction templates, scheduling, queues, serial turns and interruption remain unwired; component tests do
not establish automatic discussion, document generation or job execution.

`Runtime` currently combines CLI capabilities, a Forgejo account and a credential reference;
`NewRegistry` rejects duplicate CLI ids. The target is one controllable instance per CLI + model
account, with a stable `agent_id` and separate authentication and work context. See the
[design](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/docs/architecture/orchestration-design.md); this configuration is not implemented.

As of 2026-10-12, status rendering is program-owned. `ParseCommands` clears values for no-argument commands but keeps
`Invocation.Line`; typed arguments, model-call routing, and exclusion from incremental/rebuilt context are not wired.
Discarding command trailing text now matches the target instead of being a defect on its own.
Issue-driven template configuration is not implemented.

The baseline is Forgejo 17.0.1; the client now uses the administrative token endpoints with password authentication and no Sudo, not yet verified live.
The target places business files and managed pool storage in DATA_PATH. Existing session mounts and Incus volumes
do not establish that layout or backup coverage. See design section 5.6.1 for confirmed task-branch/PR publication and conflict handling,
and the [API research](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/docs/research/forgejo-api-compatibility.md).

The follow-up source review confirms that `inbox_event.payload` stores accepted webhook bodies, not a complete issue mirror.
`reconcilePayload` contains only issue number, state and update time. Since 2026-10-23, `IssuesUpdatedSince`
reads successive pages until an empty page and deduplicates by issue number. Failed or repeating pages return an
error without partial context. Live testing corrected the comment API assumption: Forgejo 16.0.5 returns all
comments on one issue in a single response and ignores `page/limit`. The incorrect loop has been removed; incomplete
responses or responses beyond the existing 4 MiB limit fail instead of supplying partial comments.
Reconciliation advances its cursor only after persisting the full scan
and rereads one second before the cursor on the next scan; multiple pages are still not an atomic snapshot.
No complete issue/comment snapshot consumer is wired. The target records actual normal inputs and recovery summaries in the
existing database. Recovery must continue correct work without restoring private CLI sessions. On 2026-10-13, the user
selected a same-host managed pool beneath DATA_PATH and explicit Module directory declarations. Login files persist in
authentication volumes; code and CLI caches are temporary. API keys stay in the Secret Store; database records and necessary
artifacts remain durable. Volume exports must join a consistent recovery point with Incus writers stopped; parent snapshots
and Compose shutdown alone are insufficient. See the [persistence design](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/docs/architecture/persistence-and-recovery.md).
Only documentation changed; manifest fields and backup interfaces remain unimplemented.

The follow-up review narrows the proposal to directory inventories, existing volume interfaces and meta archives, reusing
stop transactions and restore guards. Keeping the pool in place remains a candidate; restore leaves services stopped.
See the [review](https://github.com/anas-project/ANAS/blob/master/dev-docs/reviews/2026-10-13-persistent-storage-contract-review.md).

The 2026-10-15 target uses one container per Agent for discussion and execution, with concurrent projects and no phase-one
project security isolation. Codex `0.162.1` uses one app-server with multiple threads; Claude `2.1.287` native credential
concurrency needs live validation; Pi `1.2.0` reuses native file locking. `/stop` targets one task and confirms its tools exit,
without stopping the shared container. Cancelling `TurnQueue.Interrupt`'s context or the host `incus exec` client does not
prove guest tools have stopped. `ExecStdin` discards output and cannot carry native duplex RPC. Authentication-only mounts
and backup quiescence across all Agent jobs remain pending. The old `workspace_scope: repo|job` setting was removed on
2026-11-22; container ownership is not implemented yet.

## Configuration contract

| Path | Type | Constraints | Default | Default source | Environment | Input required | Must resolve | Sensitive | Editability | Effect | Purpose |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `ai_agent.agent_runtime_images` | string | `format: json_object` | `""` | `static` | `AI_AGENT_AGENT_RUNTIME_IMAGES` | no | no | no | yes | `container_recreate` | Runtime id → structured image reference; Core freezes the mapping |
| `ai_agent.agent_runtimes` | string | `pattern: ^(?:[a-z][a-z0-9_-]{0,31}(?:,[a-z][a-z0-9_-]{0,31})*)?$` | `""` | `static` | `AI_AGENT_AGENT_RUNTIMES` | no | no | no | yes | `container_recreate` | Which agent runtimes are enabled; labels, issue templates and capability groups are generated from the registry accordingly |
| `ai_agent.daily_budget_usd` | int | `0..100000` | `20` | `static` | `AI_AGENT_DAILY_BUDGET_USD` | no | no | no | yes | `reconcile` | Deployment-wide daily spend ceiling; a job that would exceed it is interrupted and the reason written back |
| `ai_agent.db_name` | string | — | `ai_agent` | `static` | `AI_AGENT_DB_NAME` | no | no | no | no: `migrate-ai-agent-database` | `data_migrate` | Name of the database holding the orchestration state |
| `ai_agent.db_type` | enum (`auto`, `postgres`) | — | `auto` | `static` | `AI_AGENT_DB_TYPE` | no | no | no | no: `migrate-ai-agent-database` | `data_migrate` | Database interface for the orchestration state; postgres only |
| `ai_agent.domain_prefix` | string | `length: 1..63`; `pattern: ^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$` | `agent` | `static` | `AI_AGENT_DOMAIN_PREFIX` | no | no | no | yes | `container_recreate` | Hostname prefix of the webhook ingress; changing it re-registers the webhook |
| `ai_agent.egress_allowlist` | string | `pattern: ^(?:[a-z0-9.*-]{1,253}(?::[0-9]{1,5})?(?:,[a-z0-9.*-]{1,253}(?::[0-9]{1,5})?)*)?$` | `""` | `static` | `AI_AGENT_EGRESS_ALLOWLIST` | no | no | no | yes | `reconcile` | Extra destinations work instances may reach besides ANAS Modules; not enforced yet, so instances currently reach ANAS Modules only |
| `ai_agent.enabled` | bool | — | `false` | `static` | `AI_AGENT_ENABLED` | no | no | no | yes | `container_recreate` | The single feature switch; turning it on requires the administrative credential, the repository allowlist, pinned images and a compute binding together |
| `ai_agent.execution_isolation` | enum (`auto`, `incus_container`, `incus_vm`) | — | `auto` | `static` | `AI_AGENT_EXECUTION_ISOLATION` | no | no | no | yes | `container_recreate` | Isolation tier requested from the compute provider: a system container shares the host kernel, a VM has its own |
| `ai_agent.job_wallclock_minutes` | int | `1..1440` | `60` | `static` | `AI_AGENT_JOB_WALLCLOCK_MINUTES` | no | no | no | yes | `reconcile` | Hard wall-clock ceiling for one job; exceeding it interrupts the job |
| `ai_agent.language` | string | — | — | `inherited` | `AI_AGENT_LANGUAGE` | no | yes | no | yes | `reconcile` | Language of the status comments and explanations the orchestrator writes into issues |
| `ai_agent.reconcile_interval_seconds` | int | `30..86400` | `300` | `static` | `AI_AGENT_RECONCILE_INTERVAL_SECONDS` | no | no | no | yes | `reconcile` | How often the reconciliation sweep runs to recover deliveries the webhook missed |
| `ai_agent.repository_allowlist` | string | `pattern: ^(?:[A-Za-z0-9._-]{1,64}/[A-Za-z0-9._-]{1,100}(?:,[A-Za-z0-9._-]{1,64}/[A-Za-z0-9._-]{1,100})*)?$` | `""` | `static` | `AI_AGENT_REPOSITORY_ALLOWLIST` | no | no | no | yes | `container_recreate` | Repositories that participate; deliveries for anything else are dropped at ingress |

All fourteen reach the control plane container through `.env`. `enabled` is the single feature switch
and the hook decides its four preconditions early in apply; the rest are either ingress and execution
boundaries (allowlists, image fingerprints, isolation tier) or hard ceilings (budget, wall clock).

## How the control plane is split

| File | Responsibility |
| --- | --- |
| `config.go` | Reads the environment, parses repositories and image fingerprints, fails closed; every `enabled` precondition is decided here |
| `registry.go` | The agent runtime registry: models, native effort levels, capabilities, image |
| `forgejo.go` | The admin API: accounts, tokens, SSH keys, system webhook, reconciliation reads |
| `ingress.go` | Signature, allowlist, self-trigger filter, inbox write, `202` |
| `consumer.go` | Inbox consumption: the `@` reply path, policy decision, the `Responder` model boundary, in-memory tokens and restart rotation |
| `reconcile.go` | The periodic sweep and the outbox idempotency key |
| `bootstrap.go` | Identity issue and rotation, webhook registration |
| `postgres.go` / `store.go` | Authoritative state: inbox, outbox, identities, webhook, cursors, audit |
| `redact.go` | Outbound scrubbing |

## Why the control plane does not know any runtime's name

`registry.go` is the only file that contains `codex`, `claude_code` or `pi`; everything else reads
values off a `Runtime`. Adding a runtime takes three things: a registry entry, an adapter, and an
image with a pinned fingerprint. Labels and issue templates come from the registry. Usage is granted only by `CAP_ai_agent_use`;
no runtime or instance permission groups are generated.

Thinking effort deliberately has **no shared vocabulary**. Runtimes differ in both the names and the
number of levels, so a forced mapping invents levels that do not exist on some runtime and implies
that "high" means one thing everywhere. `EffortLevels` therefore holds each runtime's native values,
and a rejected value is reported together with the alternatives. The current Pi entry leaves that field empty, but this is not a verified upstream capability.
Model, effort, authentication and resume support must be checked against the selected CLI version and provider.

`TestControlPlaneDoesNotBranchOnRuntimeName` scans the package's own source: any runtime id appearing
outside `registry.go` fails the test.

## Five things the pinned version taught this code

The following are **historical 15.0.7 client constraints**, not rules for the 17.0.1 baseline. They came from probing `forgejo 15.0.7`
([requirement §15](../dev-docs/requirements/ai-agent.md)). Each one overturned an assumption
that was already written:

| Upstream fact | Where it lands |
| --- | --- |
| There is no `/admin/users/{u}/tokens`; minting happens at `/users/{u}/tokens` and refuses token auth | `tokenPath` plus `sudo()`; the administrative credential must therefore be a password |
| `repositories` is a list of `{owner,name}` objects; a string fails to unmarshal | `ForgejoTarget` |
| A repository-limited token may only carry issue and repository scopes | the consistency test between `discussionScopes` and `repositoryScopedScopes` |
| Token names and key titles are unique per user | `tokenNameFor` / `keyTitleFor` carry the generation |
| `GET /admin/hooks` lists system webhooks only; the old client omitted `is_system_webhook` and so created a default-webhook template that never fires for existing repositories, which was misread as "the listing is always empty" (corrected 2026-11-22); the server expands event families | Create with `is_system_webhook: "true"`, judge existence by the system-hook listing and replace a recorded id missing from it; URL and fingerprint for drift |

`fakeAdmin` reproduces the last three (name uniqueness, empty listing, event expansion), so these are
not "only findable against a real server" any more -- they fail locally now.

## Idempotency: two keys for two different problems

One external side effect happening once rests on two different keys, because there are two different
things to prevent:

| Prevented | Key | Where |
| --- | --- | --- |
| The same delivery arriving more than once | `X-Forgejo-Delivery` -> `inbox_event` primary key | `Ingress.Accept` |
| The same change arriving by webhook and by reconciliation | `<repo>#<issue>:<kind>:<discriminator>` -> `outbox_write` primary key | `Outbox.Do` |

The first alone is not enough: a reconstructed event carries its own deterministic delivery id, which
differs from the webhook's, so it always reaches the inbox. What collapses the external write to one
is the outbox key. The second alone is not enough either -- every repeat delivery would re-run the
whole handler to discover there is nothing to do. Both are needed.

A reconciled delivery id is derived from repository, issue number and `updated_at`, so sweeping an
unchanged issue twice produces the same id and is deduplicated by the inbox; a random id would turn
every sweep into an event storm.

Since 2026-10-23, each `Outbox.Do` protects exactly one external write. A completed duplicate returns `false, nil`.
Only a `WriteNotApplied` error known to have caused no external change marks the record `retryable`; the next call
atomically claims the same key. The client classifies pre-send encoding/request-construction failures and HTTP
401/403/429 refusals as not applied. Timeouts, 5xx responses and response-decoding failures remain
`ErrWriteUnresolved`, as does failure to record completion after remote success; none permits blind replay. Reusing a
key with a different kind/target returns `ErrWriteConflict`. The PostgreSQL migration defaults existing rows to
`retryable=false`, preserving unresolved claims. Unknown outcomes require remote reconciliation and confirmation
that no writer is active. Automatic reconciliation/recovery and routing every write, including status comments,
through this boundary remain unimplemented.

The queue now treats only `JobDone` as satisfying a dependency. Missing, canceled, failed, blocked or running
predecessors keep downstream jobs blocked. The future consumer must verify delivery before setting `JobDone`: code
requires a merge/direct commit, and documents require the agreed immutable, readable artifact. Closing an issue alone is insufficient.

## Isolated PostgreSQL and Forgejo component regression

`reliability_live_test.go` adds two opt-in tests. `TestPostgresOutboxMigrationAndRecovery` migrates the legacy outbox
schema and checks repeated migration, concurrent claims and state after reconnecting.
`TestForgejoReliabilityAgainstLiveDependencies` creates 105 issues and 105 comments on fixed Forgejo 16.0.5,
checks complete issue pagination, complete comment reads and reconciliation deduplication, then drops an actual successful write response and
reconnects to PostgreSQL to confirm no second comment appears. These tests skip by default; HTTP stubs do not
establish their acceptance.

Set `AI_AGENT_TEST_DSN` only for a dedicated test database, and `AI_AGENT_TEST_FORGEJO_URL` /
`AI_AGENT_TEST_FORGEJO_TOKEN` only for a dedicated Forgejo fixture. Load credentials from restricted files rather
than command arguments or reports. Each test owns a separate schema and randomly named repository and removes
only those objects; interrupted runs still require checking their recorded resources. Run with:

```sh
go test ./modules/ai_agent/orchestrator -run '^(TestPostgresOutboxMigrationAndRecovery|TestForgejoReliabilityAgainstLiveDependencies)$' -count=1 -v
```

These verify database and collaboration API components, not complete daemon restart, revocation or CLI job recovery.
The paired plan records actual versions, image/source digests and results. Compatibility with another PostgreSQL
version does not establish acceptance of the current Module image.

## Why rotation issues before it revokes

The order is: issue the replacement, confirm it is stored, revoke the predecessor. A failure at any
step revokes the credential just issued.

What triggers it is the age check inside `Bootstrapper.Reconcile`, not an external schedule:
AGENT-R-007 asks for unattended rotation, and "there is an entry point you could call" is not the
same as "it gets called".

The trade-off is explicit. A failure at the last step leaves the old credential live, which the next
reconciliation can see and converge. Revoking first would mean that any failure in between leaves an
account with **no usable credential at all** and needs a person. One stale credential awaiting
convergence beats one broken identity. What must never happen is two live credentials, which is why
the failure path always reclaims the new one.

## Scrubbing is by value, not by call site

`Redactor` holds the known secret values and every outbound string -- a log line, an error, an audit
reason -- passes through it. This rather than "being careful at each call site", because the latter is
not an enforcement: an HTTP transport error echoes the request URL and a database driver prints the
connection string, and neither is a call site anyone thinks of. Values shorter than 8 bytes are not
registered: a secret that short is guessable anyway, and redacting it would blank out unrelated text.

## Directory attribute changes — implementation

The single-group components were replaced on 2026-10-23; runtime integration remains incomplete.

- The Hook replaces this Module's legacy capability declarations with `ai_agent_use`, preserving other Modules.
  `identity.groups` retains the standard `ai_agent_` selector. Directory membership is not changed or migrated.
- `RequestForEvent` accepts the real sender ID and event from a verified stored webhook, never reconciliation authors.
  An administrator read of `/users/{login}` must match user ID, an external source (`source_id > 0`, local accounts refused),
  active status and `login_name`, and the repository-permission response must carry the same user ID; 17.0.1 omits the
  binding fields from the permission response. There is no `/user/teams` request or Sudo-based usage check. Trusting any external
  source assumes Forgejo has only the IAM OIDC source; treating `login_name` as the anchor assumes the IAM OIDC
  subject is the stable directory identifier. Neither is verified on a real deployment.
- `directory.go` reuses the existing `go-ldap/v3` dependency, verified LDAPS and read-only bind credentials.
  It uniquely resolves the anchor, checks disabled/expired status, and queries AD recursive membership plus
  primary-group membership using the complete SID. Errors or ambiguity deny. Account identity/status is checked
  again during membership lookup to reject recycled DNs or changed primary groups. Real Samba queries remain untested.
- `PolicyEngine` reads the directory and repository afresh with no authorization cache. Roles establish repository
  visibility, not action tiers. `Recheck` requires the approval's frozen `Principal`; identity changes deny.
  Audit failure cannot return an allowed result.
- Audits add `forgejo_user_id`, `auth_source_id`, `directory_anchor`, `agent` and `event_id`. Old rows keep unknown
  zero/empty identities; old grant/override/deny tables are preserved but unused. The opt-in
  `TestPostgresPolicyAuditMigration` checks repeat migration and reconnect when `AI_AGENT_TEST_DSN` is supplied.

Local tests cover read members, nonmember administrators, inactive accounts, identity replacement, directory failure,
untrusted certificates and audit failure. Test doubles do not prove live OIDC or Samba behavior. `DIRKEY-R-004`
remains open for production identity binding; the former `DIRKEY-R-006` username exception is no longer used.

**Pending integration:** directory events, durable approvals/invalidation, task and terminal cancellation, and actual checks at
start/resume/publication. Inbox consumption calls `PolicyEngine.Decide` for `@` replies and the LDAPS reader is
wired, and so is the Forgejo reader; the live IAM and Samba path is unverified. Creating the group
does not make the feature operational, and rejoining must not revive old approvals.

## Where each requirement lands

| Requirement | Implementation |
| --- | --- |
| `AGENT-R-001` | `module.yml` pins the `0.1.0-r1` image tag and keeps `status: developing` |
| `AGENT-R-002` | `docker-compose.yml`: no socket, no host mount, `cap_drop: ALL`, non-root |
| `AGENT-R-003` | The schema in `postgres.go` behind the `Store` interface; no authoritative state in process |
| `AGENT-R-004` | `validateEnabled` in the hook and `requireEnabledPreconditions` in `config.go` |
| `AGENT-R-005` | `bootstrap.go` `EnsureUser` |
| `AGENT-R-006` | `discussionScopes`, `CreateToken(repositories)` and `EnsureCollaborator`; `ScopingPerRepoAccount` kept but unused |
| `AGENT-R-007` | `bootstrap.go` `Rotate` and `abandon` |
| `AGENT-R-008` | The hook's `adminAccount`, used only inside the control plane container |
| `AGENT-R-009` | `EnsureWebhook`: existence by id, drift by URL and key fingerprint |
| `AGENT-R-010` | `redact.go`, plus the hook never echoing `local-admin` output |
| `AGENT-R-011` | `ingress.go` `serveWebhook` |
| `AGENT-R-012` | The `inbox_event` primary key behind `RecordDelivery` |
| `AGENT-R-013` | `reconcile.go` `Sweep` |
| `AGENT-R-014` | The `ByAccount` filter plus `RunIDFromPayload` as the second dedupe |

## Frozen compute image configuration

Image settings now use structured objects (a single object for Forgejo, a runtime-keyed map for AI Agent).
Core projects these through explicit `spec_from` modes and resolves them before Hook calculation. Runtime
containers receive only frozen fingerprints: Forgejo reads the lease allowlist, AI Agent reads JSON image
bindings. The Agent hook reads `AI_AGENT_AGENT_RUNTIMES`, matching the manifest parameter; Compose passes
it to the orchestrator as `AI_AGENT_RUNTIMES`. No new dependency is introduced.

Incus requires explicit `image_architecture` for the daemon target. Its trusted bundle catalog is currently
empty. Ensure checks each existing image's fingerprint, architecture and type in the lease project before
registering trust; missing images fail instead of resolving aliases or rebuilding. Import/baking remains
pending. See the [compute contract](../../../contracts/compute/docs/technical.en.md) for snapshot and rollback semantics.

## Lease naming key lifecycle

Core now generates and reuses an independent 32-byte compute `LEASE_SECRET`, separate from the client
certificate. Deployment/resource state store references; the consumer receives a sensitive base64 projection
and backup restores the same key. It is excluded from credential rotation. See the
[compute lifecycle contract](../../../contracts/compute/docs/technical.en.md#independent-lease-naming-key).
The dedicated rotation command and production HTTP publishing remain pending.

## Application catalog

No personnel card is published: Internal agent coordinator; no independent personnel UI.


AI Agent declares `identity.groups` metadata for its `ai_agent_` capability names from the existing capability list. Core merges bilingual descriptions into the deployment group catalog. The Hook declares only `ai_agent_use` and retains the standard `ai_agent_` selector. Legacy members are not migrated and no additional feature switch is introduced.
