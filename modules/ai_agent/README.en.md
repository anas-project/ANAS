# AI Agent orchestration

Lets a team discuss requirements with AI agents inside Forgejo issues, land the conclusions in the
repository, and -- only after an explicit approval -- have an agent change code, run tests and open a
pull request from an isolated instance. Every step is authorized, audited, interruptible and costed.

## Quick facts

<!-- generated:module-facts:start -->
| Item | Value |
| --- | --- |
| Module | `ai_agent` |
| Version / revision | `0.1.0-r4` |
| Status | `developing` |
| Category | `app` |
| Runtime | `compose` |
<!-- generated:module-facts:end -->

## Component documentation

This component is on its way to becoming a project of its own, `anas-agent`, so all of its
documentation lives in this directory and moves with it when it is split out:

| Document | Contents |
| --- | --- |
| [Orchestration design](docs/architecture/orchestration-design.md) | Interaction model, identity and credentials, architecture, permissions, security boundaries, roadmap |
| [Technical implementation](docs/technical.md) | Control-plane structure and security boundaries |
| [Forgejo interoperation rules](docs/forgejo-interop.md) | Boundaries and conventions to follow before changing `orchestrator` code |
| [Requirements](dev-docs/requirements/ai-agent.md) | Requirement matrix, the 17.0.1 target, and historical tests of older versions |
| [Implementation plan](dev-docs/plans/ai-agent.md) | Milestones, checklists and e2e records |
| [2026-10-13 persistence review](https://github.com/anas-project/ANAS/blob/master/dev-docs/reviews/2026-10-13-persistent-storage-contract-review.md) | Chinese review: eight findings on directory fields, volume archives and in-place recovery |
| [Persistence and recovery](docs/architecture/persistence-and-recovery.md) | Chinese design: selected same-host pool, Module directory declarations, authentication volumes, contract changes and recovery |
| [DATA_PATH storage options](docs/research/data-path-storage-options.md) | Selection rationale; remote transfer remains historical comparison |
| [Central accounts and CLIProxyAPI](docs/research/central-accounts-and-cliproxyapi.md) | Chinese research: admin-managed accounts, concurrent projects, native login/cancellation and proxy comparison; proxy not selected |
| [Kanban integration research](docs/research/kanban-integration.md) | Original research on candidate runtimes and kanban integration |
| [2026-10-16 requirements review](dev-docs/reviews/2026-10-16-requirements-review.md) | Chinese review: conflicts with the current design, phase-one scope cuts and additions |
| [2026-10-13 orchestration review](dev-docs/reviews/2026-10-13-orchestration-design-review.md) | Chinese review: discussion containers, parallel credentials, budget units, result handoff and directory authorization |
| [2026-10-09 instance review](dev-docs/reviews/2026-10-09-agent-instance-design-review.md) | Multi-account instances, current call paths and unresolved design findings |
| [Design review](dev-docs/reviews/2026-09-05-orchestration-design-review.md) | Review snapshot of the 2026-09-05 baseline |

## How far the implementation has got

The module remains `developing`. The running service wires identity bootstrap, webhook persistence,
periodic reconciliation and, since 2026-11-11, a minimal inbox consumer: when an issue comment explicitly
`@`-mentions an agent account, the single-group policy decides and that agent posts one reply in the issue.
Model execution is not connected (compute lacks a bidirectional persistent CLI channel and job exit
confirmation), so the reply only states that no answer was generated; the Forgejo identity reader (any external
authentication source, local accounts refused) and the read-only LDAPS directory reader are wired; the live IAM
and Samba path is unverified. It does not yet provide automatic discussion, document generation or code execution. Historical component
and live-dependency results remain in the [plan](dev-docs/plans/ai-agent.md).

The target model is **one CLI + one model account per controllable Agent**, for example
`codex(xx@gmail.com)`, `codex(work.api)` and `pi(test.api)`. These instances have stable `agent_id`
values, separate authentication and work context and their own Forgejo bot identities. The current
`agent_runtimes` registry still permits only one entry per CLI; the multi-account configuration in
the [design](docs/architecture/orchestration-design.md) is a proposal, not a usable config.

Execution, credential recovery, directory projection and the complete service loop remain blocked
or incomplete. See the [2026-10-09 review](dev-docs/reviews/2026-10-09-agent-instance-design-review.md).

The confirmed phase-one design (2026-10-15) uses **one container per Agent, with concurrent projects and no project
security isolation**. Discussion, planning and execution share that container. Each job still has its own working directory,
explicit session binding and task branch. Different Agents and the host/control plane retain their boundaries; projects
inside one Agent container can access each other. The control plane publishes task branches and PRs without giving Git write
credentials to the CLI.

Mode 1 prioritizes native login and refresh. The design pins Codex `0.162.1` to one app-server with multiple threads,
Claude Code stable `2.1.287` to native credentials and separate job processes (concurrent refresh still needs live validation),
and `@earendil-works/pi-coding-agent@1.2.0` to its native file lock. The administrator signs in each Agent once; projects need
no separate login. Native refresh handles normal expiry; invalid credentials require administrator reauthentication.
Mode 2 (CLIProxyAPI) remains a proposal. No token distribution or synchronization service is added. See
[design §5.5–5.6](docs/architecture/orchestration-design.md) and [fixed-version research §9](docs/research/central-accounts-and-cliproxyapi.md).

`/stop` discards all trailing text, excludes the entire command comment from model context, and makes no model call.
It cancels only the selected task and must confirm its tools have stopped; stopping the shared container is not a task-level
fallback. Other controls consume only declared arguments. Status comments are program-owned. Cancellation, RPC transport
and context exclusion are not yet wired, so this describes the target rather than available behavior.

Incus and DATA_PATH share a host, with the managed pool below DATA_PATH. Modules declare persistence; each Agent container
mounts only its authentication volume. Whole homes, full clones and CLI session caches are not backed up; necessary
unpublished changes are saved separately as result artifacts.
Database records, required unpublished artifacts and auth volumes form one recovery point. Backup must stop every task and
refresh writer in that Agent. Recovery must continue correct work without restoring CLI internals. Template changes can be
requested through issues and take effect after a PR merges. The database currently retains webhook payloads, not a complete
issue/comment mirror.

Recovering progress after a container stops is required in phase one. Before a normal stop, every task must save its necessary
unpublished changes, Git baseline and progress; failure blocks normal shutdown or rebuild. On startup, reconcile commits/PRs,
authorization and budgets before resuming a session or rebuilding context. Abnormal termination only guarantees recovery from
the last confirmed checkpoint; later unsaved progress may be lost. Tasks stopped by a user with `/stop` do not restart
automatically. See the [progress recovery design](docs/architecture/persistence-and-recovery.md).
This functionality is not implemented.

Forgejo 17.0.1 (matching the `forgejo` Module) and the CLI versions above are design baselines. Runtime registrations and images have
not been upgraded. Persistence, Provider backup/restore, login concurrency and task-level cancellation remain unaccepted.
Those execution paths remain unimplemented. Single-group policy component progress is described below.

## Boundaries

It does **not**:

- take the host Docker socket, arbitrary host directories, or privileges; only declared module data/config mounts are allowed;
- run model-generated code in the control-plane process or host shell; code runs only inside Agent containers
  managed through the `compute` contract;
- write the administrative credential, an agent token or an SSH private key into an issue, a comment,
  a log, an image or a deployment manifest;
- merge pull requests or approve high-risk changes on its own.

## Modules, capabilities and contracts it depends on

| Dependency | Kind | Interface / version |
| --- | --- | --- |
| `forgejo` | Module | The collaboration surface: issues, labels, comments, repositories, identities |
| `traefik` | Module | Publishes the webhook ingress address |
| `relational_database` | Consumed contract | `>=1.0.0 <2.0.0` / `postgres` |
| `compute` | Consumed contract (only while `enabled`) | `>=1.0.0 <2.0.0` / `incus_container`, `incus_vm` |

PostgreSQL only: the orchestration state uses array and JSONB columns and job leases, and carrying a
second dialect for a control plane with no MariaDB deployment to serve would not pay for itself.

## What has to be in place before it can be turned on

`enabled` is the single feature switch, but turning it on needs four things at once. The hook refuses
to apply if any of them is missing:

1. **a Forgejo administrative credential** -- generated and held by ANAS; the hook creates the
   `anas_ai_agent` administrator through Forgejo's own managed-account entrypoint at `after_start`,
   with no operator step;
2. **a repository allowlist** (`repository_allowlist`) -- a repository that is not listed has its
   deliveries dropped at ingress;
3. **a pinned image fingerprint per enabled runtime** (`agent_runtime_images`) -- SHA-256 only, never
   a tag;
4. **a `compute` binding** -- an approved job needs somewhere to run.

```yaml
modules:
  incus:
    config:
      image_architecture: amd64
  ai_agent:
    config:
      enabled: true
      repository_allowlist: "anas-project/ANAS,anas-project/anas-agent"
      agent_runtimes: "codex,claude_code"
      agent_runtime_images:
        codex: {fingerprint: "<64hex>"}
        claude_code: {fingerprint: "<64hex>"}
      execution_isolation: incus_container
```

## Identity and credentials

Every agent gets its own Forgejo account (`agent-<id>`), created unattended through the admin API and
never used for interactive sign-in. Tokens are limited to the repositories and operations they need;
discussion can also publish allowed documents and therefore needs a controlled repository write path.

The target is **Forgejo 17.0.1**: the control plane uses its dedicated administrator account with
`/admin/users/{u}/tokens`, without `Sudo` impersonation. Each agent receives repository-limited credentials;
document publishing uses repository write access in the control plane plus explicit path checks. Non-document changes
still require execution approval. Token scopes do not enforce directory restrictions.

The client now uses the administrator endpoint with password authentication. TokenSink and model execution are
not fully wired. New-version scopes, repository isolation and rotation have not been tested against a live deployment.
Historical 15.0.7 results remain in requirement section 15 and do not count as 17.0.1 acceptance. Rotation retains
generation names and the issue-new, persist, revoke-old sequence; compensation and restart recovery need verification.

### Single usage group (components implemented; runtime integration pending)

Only Samba AD group `CAP_ai_agent_use` grants usage. Active members may operate every enabled Agent;
administrators must join too. The Hook declares only `ai_agent_use` and does not migrate legacy members.
`PolicyEngine` no longer derives action tiers from repository roles or reads personal overrides/vetoes.
Repository roles establish visibility; members with read access may request execution and terminal operations.
Repository-scoped bot credentials, task approvals, budgets and branch protection remain required.

Every decision reads current Forgejo access and directory membership; identity, query or audit failures deny access.
`Recheck` requires the identity frozen at approval. The entrypoint calls `Decide` only on the `@` reply path; both identity readers are wired;
directory events, durable approvals, task cancellation and publication checks remain unwired.
Revocation followed by rejoining must not revive old approvals, but that complete behavior is not implemented.
See [design section 6](docs/architecture/orchestration-design.md#6-权限模型) and the implementation plan.

### Directory attribute changes

Agent bots are local Forgejo machine accounts. The following applies to human operators.

**The identity is the combination of fixed Forgejo user ID, an external authentication source and stable directory
anchor.** A username only locates the API resource. `RequestForEvent` takes `sender.id` from the original verified,
stored webhook; issue authors and reconciliation hints cannot supply approval identity. An administrator read of
`/users/{login}` must return the matching user ID, an external source (`source_id > 0`), active account and `login_name`,
and the repository-permission response must carry the same user ID (17.0.1 omits the binding fields there);
local accounts are refused. The Forgejo that ANAS configures has only the IAM OIDC source, so the exact source ID is
not checked; adding a second external source by hand breaks that premise. `login_name` identifies the directory
account only if IAM uses the directory anchor as its OIDC `sub` (not yet verified live).

The remaining `DIRKEY-R-004` gap is **verification and deployment wiring of the real IAM → Forgejo binding**.
Field presence alone does not prove this binding. There is no fallback through usernames, email or a manual member map.

| Directory change | Current component behavior | Evidence boundary |
| --- | --- | --- |
| Login, email or display-name change | None is an authorization key; missing API lookup or changed fixed ID denies | Component tests; real rename/OIDC binding pending |
| Direct, nested or primary-group membership change | Fresh read-only LDAPS lookup; no next-login or team snapshot dependency | Query/failure unit tests; real Samba semantics pending |
| Disabled, expired or deleted account | Deny inactive accounts or missing/ambiguous anchors | Components tested; directory events and running-task cancellation pending |
| Reused username or directory path | Verify fixed identity and resolve the anchor again during membership lookup | Identity replacement and in-flight account changes tested |
| Rejoin after removal | New requests reread membership; old approvals must stay invalid | Durable approval invalidation is not implemented |

The code no longer reads or writes `agent_grant`, `agent_grant_deny` or `policy_override`. Existing tables retain
history without importing authorization or deleting data. New audits include fixed user ID, source, anchor,
Agent and event ID; legacy audit identities remain unknown rather than being inferred from old usernames.
The former `DIRKEY-R-006` username-based revocation exception is no longer used.

## Event ingress

One Forgejo system webhook covers the whole instance. Ingress applies these in order, and no step
past a failure runs any business logic:

1. verify `X-Forgejo-Signature` (HMAC-SHA256 over the body, compared in constant time; an empty
   secret is refused outright);
2. repository not on the allowlist -> drop;
3. sender is one of this deployment's agent accounts -> drop;
4. payload carries a run marker this orchestrator wrote -> drop (the second self-trigger guard);
5. insert into `inbox_event`, keyed by the delivery id, so a repeat cannot write a second row;
6. answer `202`.

No business logic runs on the request path. **A repeated delivery producing one external side effect**
rests on two things: the delivery-id primary key covers "the same delivery arrived twice", and the
outbox idempotency key covers "the same change arrived once by webhook and once by reconciliation".

Reconciliation reads all issue pages and persists the scan before advancing its per-repository `updated_at` cursor.
The next scan overlaps by one second and deduplicates by delivery ID. Forgejo 17.0.1 returns all comments on one
issue in a single response and ignores `page/limit` (measured on 16.0.5, same in 17.0.1 source). The client follows that contract and rejects incomplete
responses or those beyond the existing 4 MiB response limit instead of using partial context.

The 2026-10-23 component fixes allow outbox retry only when no external write occurred; unknown outcomes require
reconciliation instead of silent success or blind replay. Only confirmed-success `JobDone` dependencies release
downstream jobs; missing/canceled/failed predecessors remain blocking. These local fixes do not establish a wired
event consumer, real delivery verification or complete runtime recovery. See the [technical notes](docs/technical.en.md).

## Configuration

See the `ai_agent.*` section of the [configuration reference](../../docs/en/reference/configuration.md)
and the [technical notes](docs/technical.en.md).

## All configuration parameters

The list below comes from the current `module.yml` and `anas config list`. `Environment` is the
rendered module-private key; it is not the preferred configuration interface.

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

### Inspecting and changing

```bash
anas config list ai_agent -w /srv/anas
```

```bash
anas config set ai_agent.repository_allowlist "anas-project/ANAS" -w /srv/anas
```

## Language and timezone

<!-- generated:localization:start -->
<!-- generated:localization:end -->
