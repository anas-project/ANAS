# Forgejo

Self-hosted Git collaboration with HTTP/SSH Git, code review, issues, wiki, Git LFS, packages, and ANAS OIDC authentication.

## Quick facts

<!-- generated:module-facts:start -->
| Item | Value |
| --- | --- |
| Module | `forgejo` |
| Version / revision | `17.0.1-r3` |
| Status | `release` |
| Category | `app` |
| Runtime | `compose` |
<!-- generated:module-facts:end -->

## Dependencies and minimal configuration

Forgejo requires Traefik, the OIDC IAM capability, and relational database Contract `>=1.0.0 <2.0.0`.
Only PostgreSQL is supported; `auto` resolves to PostgreSQL. Legacy MySQL/MariaDB configurations are rejected
without rebinding, migrating or deleting their data.

```yaml
modules:
  forgejo: {}

identity:
  iam:
    provider: llng
```

The default Web URL is `https://git.<BASE_DOMAIN>:<TRAEFIK_BASE_PORT>`. SSH is published on host port 2222;
set `forgejo.ssh_port` before deployment when that port is unavailable and update the firewall accordingly.

## Identity, groups, and recovery

The Module registers confidential OIDC client `forgejo` with callback
`<FORGEJO_DOMAIN_FULL>/user/oauth2/anas/callback` and scopes `openid profile email groups`. Forgejo creates users
just in time. With Samba application filtering enabled, IAM admits `APP_forgejo`, `APP_all`, and administrators;
the administrator group claim grants Forgejo site administration. Organizations, teams, repository permissions,
and deploy keys remain application-owned. The Module never configures a SAML source or writes passwords back to
the directory.

**OIDC is the only login path.** The Module configures no LDAP source, synchronizes neither users nor groups,
and neither publishes nor consumes `anasIdentityAnchor`: the pinned version has no interface that binds an OIDC
identity to a pre-provisioned LDAP account by an immutable id, and falling back to username or email lets a
recycled identifier reach somebody else's old account. The cost is that **revocation never reaches Forgejo on
its own**: once a person is disabled in the directory, their Forgejo account, established session, access tokens,
and SSH keys all keep working, and the last two never pass through a login at all, so nothing "converges at the
next sign-in". An administrator has to disable the account in Forgejo; that step cannot be skipped.

**A rename does not produce a second account.** Forgejo identifies people by the OIDC `sub`, which it keeps in
the internal `login_name` field; the username comes from `preferred_username` and is written only when the
account is created. After a directory rename it is still the same account, with the Forgejo username frozen at
the old value and repository paths still under `/old/...`; the email is not refreshed either. Mail aliases and
usernames must still never be recycled: Forgejo's emails are globally unique, so while the old address still
belongs to the old account a newcomer's first login fails to create one. (A 17.0.1 protocol probe verified identity, repository path and old email retention with a stable `sub`.
Identifier recycling remains inferred; real LLNG directory renames require separate acceptance.)

**IAM-initiated logout (OIDC Back-Channel Logout).** Upstream Forgejo 17.0.1 has no back-channel receiver, so
the ANAS image rebuilds Forgejo from the checksum-pinned official source release with
`POST /user/oauth2/anas/backchannel-logout` added, and registers `OIDC_LOGOUT_METHODS=backchannel` and
`OIDC_LOGOUT_SESSION_REQUIRED=true` with the IAM. Sign-in stores the ID Token's `sid`/`sub` in that Forgejo
session; a notification's Logout Token is verified against the IAM's published signing keys (signature, `iss`,
`aud`, `events`, age, `jti` replay, and `nonce` rejected), then only the Forgejo Web sessions recorded with that
`sid` are deleted and their open pages' event streams are closed. The same user's sessions in other browsers and
other users are unaffected. A `sub`-only notification ends every Web session of that account and its OIDC
"remember me" token.

Logout does **not** revoke independent long-lived credentials: access tokens, SSH/GPG/deploy keys, grants
Forgejo issued as an OAuth provider, and Actions-related credentials stay valid. They are not sign-in sessions
and the requirements forbid ordinary logout from deleting them; leavers and disabled accounts still follow the
fallback below. After a `sid` logout that browser's OIDC "remember me" token remains, but it only bounces to the
IAM with `prompt=none`, so it cannot sign in silently once the central session has ended. Sessions created before
upgrading to this image carry no `sid` and end only through a `sub`-only notification or expiry.

**App-initiated logout (OIDC RP-Initiated Logout).** Clicking "Sign out" in Forgejo (`POST /user/logout`)
first deletes the local Forgejo session, then sends the browser to the IAM's discovery `end_session_endpoint`
with the ID Token saved at sign-in (`id_token_hint`), `client_id`, the `post_logout_redirect_uri` registered
with the IAM (`https://<Forgejo domain>/user/oauth2/anas/logout-callback`) and a random one-time `state`. The
IAM ends its central session and notifies the other apps in that SSO session through back-channel logout. On
return, Forgejo continues to its home page only when `state` matches this browser's 5-minute cookie; otherwise
it answers 400. The same user's Forgejo sessions in other browsers are unaffected.

Limits: when the IAM is unavailable (discovery cannot be loaded) or publishes no `end_session_endpoint`, logout
stays local, with no redirect and no claim of a single logout; sessions of local accounts such as break-glass
also end locally only. An IAM page failure after the browser has left Forgejo does not restore the local
session. Sessions signed in before revision 3 have no saved ID Token: logout still goes to the IAM but without
`id_token_hint` (whether LLNG accepts that depends on its configuration); signing in again restores the full flow.

### Directory attribute changes

**Matching key**: OIDC `sub`, stored in Forgejo's `login_name`; the username is set at creation and is not the
matching key. The Provider must keep `sub` stable across directory renames. Current ANAS LLNG configuration
uses `anasIdentityAnchor` as the OIDC subject, so describing it as the login name is obsolete. Verify other
Providers and historical deployments against their actual configuration. An unstable or recycled `sub` can
cause incorrect association; the Module does not repair this through username or email matching.

| Directory change | What Forgejo does | Evidence |
| --- | --- | --- |
| `sAMAccountName` changes | Same account, nothing created; the Forgejo username stays frozen at the old value, repository paths remain `/old/...`, and the identifier in URLs does not follow. This does not hold when the historical Provider's `sub` is the login name, where a second account appears | `17.0.1 protocol probe`; real directory rename not accepted |
| `mail` changes | Not refreshed; the account keeps the address captured at creation. Email takes no part in account binding, but Forgejo emails are globally unique, so while the old address still belongs to the old account a new account using it fails to be created | Email retention verified by `17.0.1 protocol probe`; recycling conflicts remain inferred |
| `displayName` and other profile attributes | Written once at account creation and never refreshed afterwards | `inferred` |
| Direct or recursive group membership changes | Reach teams and the site-administrator mapping through the groups claim at the user's **next OIDC login**; without a login nothing converges, and there is no sync or real-time path | `17.0.1 protocol probe`; real directory/recursive groups require separate acceptance |
| Account disabled | **No automatic path.** Existing Forgejo sessions, access tokens, and SSH/deploy keys all keep working; the last two never pass through a login, so "it converges at the next sign-in" does not apply to them | `inferred` |
| Account deleted | As above, and the Forgejo account keeps its repositories, issues, and packages untouched; ownership of assets is never transferred automatically | `inferred` |
| Identifier recycled and reassigned | Recycled username: the newcomer's first login collides with the old account's `preferred_username` and account creation fails (fail-closed). A recycled email collides the same way. But if the Provider's `sub` is itself the recycled label, the newcomer lands directly on the old account (**fail-open**) | `inferred` |

**Fallback path** — what operations must do for every "no automatic path" row above:

1. When a person is disabled or deleted in the directory, a Forgejo site administrator must **disable
   that account and explicitly revoke every access token and SSH/deploy key it owns**. The
   17.0.1 probe confirms that disabling blocks existing Web sessions, API tokens and Git HTTP/SSH.
   Web returns an HTTP 200 suspension page, so the status alone does not prove access. Suspension does not
   delete sessions or credentials; permanent revocation still requires explicit credential deletion;
2. Before deleting a directory account, transfer the repositories it owns to a successor or an
   organization in Forgejo, then delete the Forgejo account;
3. For immediate group revocation, perform step 1; waiting for another login is insufficient. No separate
   admin session-revocation API was found, and this does not claim session or client-cookie deletion;
4. **Directory-side process constraints**: usernames and mail aliases must never be recycled, and
   renames must go through the formal process. The Module cannot enforce either.

## PostgreSQL upgrades and group mapping

The first public baseline is Forgejo 17.0.1. Unpublished development versions have no supported compatibility path.

Forgejo is pinned to 17.0.1. Disable and drain Actions before upgrading, then save a consistent backup of the
database, application data, Secret Store and deployment metadata. Schema rollback requires restoring that backup
before starting the old version. Legacy MySQL/MariaDB configurations are rejected without migrating or deleting data.

`forgejo.oidc_group_team_map` defaults to `{}`. For example, `{"Developers":{"engineering":["reviewers"]}}`
maps the IAM group to an existing organization and team. Additions and removals apply at the next OIDC login,
without revoking existing sessions. Removing a mapping does not retroactively remove its old members;
reconcile their group removal first or revoke membership manually. The Module does not create organizations or teams.

## Local recovery administrator

Retrieve the managed local recovery account when IAM is unavailable:

```bash
anas admin local credential forgejo break_glass -w /srv/anas
```

The default username is `admin_forgejo`; use `<FORGEJO_DOMAIN_FULL>/user/login`. This revision provides idempotent
apply only. The Forgejo CLI cannot offer a verified transactional password change with rollback through its CLI, so
`anas admin local rotate forgejo break_glass` is intentionally unavailable.

## All configuration parameters

| Path | Type | Constraints | Default | Default source | Environment | Input required | Must resolve | Sensitive | Editability | Effect | Purpose |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `forgejo.actions_allowed_scopes` | string | — | `""` | `static` | `FORGEJO_ACTIONS_ALLOWED_SCOPES` | no | no | no | yes | `container_recreate` | Comma-separated organizations or repositories authorized to consume ANAS Runner compute |
| `forgejo.actions_enabled` | bool | — | `false` | `static` | `FORGEJO_ACTIONS_ENABLED` | no | no | no | yes | `container_recreate` | The only shared switch for the Actions server and one-job Runner controller |
| `forgejo.actions_isolation` | enum (`auto`, `incus_vm`, `incus_container`) | — | `auto` | `static` | `FORGEJO_ACTIONS_ISOLATION` | no | no | no | yes | `container_recreate` | Isolation tier requested from the compute provider: a VM has its own guest kernel, a system container shares the host's |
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

Database name/type changes do not migrate data. Back up the database and persistent volume before an explicit migration.

## Actions, storage, and limitations

Actions defaults off and exposes exactly one feature switch, `forgejo.actions_enabled`, for both the Forgejo server
and the one-job Runner controller. There is no `runner.enabled`. Repository/organization scopes are authorization
policy, not a second switch, and global Runners are rejected. Enabling also requires an independent Incus host --
the `incus` Module supplies its endpoint, restricted certificate, and profile through the compute contract -- plus a
pinned Runner image fingerprint. Two places check the prerequisites: the hook validates scopes, the control-plane
account password, and the fingerprint at render time; a one-shot preflight connects to Incus and validates the
project, quotas, and profile before Forgejo starts. Either failure stops Forgejo, so a server-only state cannot be
deployed.

### The two isolation tiers

`forgejo.actions_isolation` decides what a job runs inside. It defaults to `auto`:

| Tier | Instance | Kernel | Host requirement |
| --- | --- | --- | --- |
| `incus_container` (what `auto` resolves to) | Unprivileged Incus system container | **Shares the host kernel** | No KVM needed |
| `incus_vm` | QEMU/KVM virtual machine | Own guest kernel | Host must provide KVM |

The container tier is the default because NAS boxes and small hosts do not reliably provide KVM, and a default that
needs it would make Actions uninstallable on that hardware. Quotas, one-shot instances, absent host mounts and
sockets, and the lease network (public internet and Forgejo through Traefik; never the LAN, the host, other leases or other jobs; no incoming connections) are identical in both tiers -- **the only difference is the kernel boundary**. The
container tier's isolation rests on the host kernel, so a kernel privilege-escalation bug reaches the host. Set
`incus_vm` explicitly, on a KVM-capable host, for **scopes whose writers span trust domains or that execute
untrusted input** (typically a public repository taking outside pull requests). Tier selection never happens on its
own: a host without KVM is not silently downgraded, and a host with KVM is not silently upgraded.

### The Forgejo account the controller uses

Enabling Actions reconciles a fixed account, `anas_actions_controller`, whose password is held in the ANAS Secret
Store and which the controller uses to call the Actions Runner API. It is not a human sign-in path; the human
recovery path is the `break_glass` account below.

**That account is currently created as a site administrator, and this is a recorded privilege deviation.** The
controller only calls three `actions/runners` endpoints inside approved scopes; site administrator is merely the
consequence of there being no reconciliation path that grants organization-owner or repository-admin rights per
scope. Compromising the controller is still equivalent to compromising a Forgejo site administrator;
per-scope privilege convergence remains outstanding. Disabling `actions_enabled` now waits for the same disabled
controller to finish cleanup and exit successfully before the separate `break_glass` administrator invalidates
the **ANAS-managed controller password**. Failed cleanup, changed identity or mismatched credentials block this
transition rather than claim success. Re-enabling restores only the same account with verified ownership;
unknown same-name accounts are not reset. The user, its site-administrator role, and separately created tokens
or SSH keys are not deleted. After compromise or failed reconciliation, an administrator must still disable
the account and revoke its other credentials in Forgejo. Account-API acceptance and the complete Core/Compose
feature-switch path are tracked separately in M3.

The controller creates no registration or instance for an empty queue. Each approved waiting job gets one ephemeral
registration and one instance, with `forgejo-runner one-job` selected by job handle. The token travels through Incus
exec stdin to guest tmpfs. Separate `runner-agent` and `runner-engine` users use rootless Podman inside the
disposable instance. Neither Forgejo nor the instance receives an ANAS host Docker socket or ANAS/Forgejo data
mount.

Custom Git hooks and local-path imports are independently configurable and disabled by default. Hooks execute
server-side code as the Forgejo user. Local imports are limited to paths already visible inside the container;
enabling the setting does not add an arbitrary host mount. Changing either setting recreates the container.

`${DATA_PATH}/forgejo` contains the complete `/var/lib/gitea` tree, including repositories, LFS, packages,
attachments, SSH state, and application configuration. Consistent backup/restore must include this tree, the
database Resource, `.anas/secrets.yml`, and deployment metadata.

Actions controller state lives in the Docker named volume `forgejo_actions_state`. It is outside that consistency
point and must still be preserved when rebuilding. Periodic reconciliation checks orphaned instances and signed
registrations. Objects whose ownership cannot be established are retained rather than deleted as owned orphans.
Drain Actions before changing the scope, lease or controller password.

The Module is `developing` and supports PostgreSQL only. Formal amd64 deployment, both IAM browser matrices and
ordinary backup/restore passed. The confirmed first-release acceptance scope is amd64; ARM64 acceptance
is deferred, and the other agreed gates remain tracked. See the [implementation plan](dev-docs/plans/archived/forgejo-module.md). SMTP, object storage, and
external search are not automatically configured. The Actions controller
and Runner-image assets are wired. The amd64 core Incus lifecycle on both tiers and dual-stack egress passed;
five container workflow cases, real 10-minute waiting cleanup and the 30-minute idle gate have passing baselines.
A real build exposed an incorrect job-side engine path; the fixed recipe passed a fresh bake and real
repository/organization builds with reclamation. Full Core switching and the VM Runner remain under acceptance. This round signs off
amd64 container/VM image fingerprints; ARM64 acceptance is deferred. The Provider verifies the
target architecture, image type and fingerprint before registering trust or creating an instance.
`forgejo.oidc_client_secret` uses manual `migrate` rotation because Forgejo cannot participate in the unified
transactional rotation contract.

See the [technical documentation](docs/technical.en.md) for current implementation details. Design decisions and
remaining work are tracked in the [Forgejo Module design](../../docs/architecture/forgejo-module-design.md) and
[implementation plan](dev-docs/plans/archived/forgejo-module.md).

## Structured compute images

```yaml
modules:
  incus:
    config:
      image_architecture: amd64
  forgejo:
    config:
      actions_runner_image: {fingerprint: "<64hex>"}
```

Use the fingerprint of an existing image in the lease project. Old bare strings are refused.
Named references need a trusted release catalog; the shipped catalog is currently empty.
