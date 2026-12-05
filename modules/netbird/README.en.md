# NetBird

Incomplete WireGuard overlay network module.

> [!WARNING]
> Lifecycle is `developing`; use it for development and validation only, not recommended production deployments.

LLNG, Casdoor, and Authelia currently all reject NetBird registration. The r7 review found that pinned 0.76.1 does not project the anchor into ordinary users' URLs (`DIRKEY-R-010`); LLNG now rejects it because the directory administrator-role mapping and revocation boundary are missing (`LLNG-READY-R-003`). See *Revocation boundary* below.

## Quick facts

<!-- generated:module-facts:start -->
| Item | Value |
| --- | --- |
| Module | `netbird` |
| Version / revision | `0.76.1-r7` |
| Status | `developing` |
| Category | `network` |
| Runtime | `compose` |
<!-- generated:module-facts:end -->

## Required modules, capabilities, and contracts

| Dependency | Type | Interface/version |
| --- | --- | --- |
| `traefik` | Module | — |
| `eturnal` | Module | — |
| `iam` | Capability | `oidc` |

## Minimal configuration

```yaml
modules:
  netbird: {}
```

This module also requires a deployment-level IAM provider, for example:

```yaml
identity:
  iam:
    provider: llng
```

## Identity, users, and groups

It declares an OIDC consumer and application group, but administrator-role mapping remains a release
blocker: pinned 0.76.1 cannot grant roles from a claim, so **the first admitted user to sign in to
NetBird becomes the owner**; later users are ordinary `user`s and, by default, wait for NetBird
administrator approval (`UserApprovalRequired` is on for new accounts). The directory `Admins` group
does not become a NetBird administrator. The intended administrator should sign in first after
deployment.

Pinned Dashboard `2.90.9` discovers the provider logout endpoint and initiates RP logout, but exposes no standard IAM-to-Dashboard notification endpoint. ANAS upgrades it to “Module-initiated logout” only after the browser matrix verifies `state`, local-session invalidation first, and termination of the central session. The current status is “upstream support, integration pending”; browserless bidirectional logout is not declared.

| Capability | Current declaration |
| --- | --- |
| Directory / LDAPS | unsupported/not applicable |
| IAM | oidc |
| Group | `APP_netbird` / `APP_all` |
| Directory password writeback | unsupported/not applicable |

There is currently no generic `anas user/group/password` command. Directory-backed modules synchronize through their own mechanisms. Manage users, groups, and directory passwords in Samba AD/LAM or an application with restricted LDAPS password writeback; neither `anas config set` nor `env.<KEY>` is a directory operation.

### Directory attribute changes

**Matching key: OIDC `sub` = `anasIdentityAnchor`.** The Hook requests the anchor explicitly as the
mandatory attribute `sub:anasIdentityAnchor:1` (login fails when the Provider cannot supply it; there
is no fallback to the username). Management sets `AuthUserIDClaim` to `sub`, and NetBird uses it as
its own user id. Both the Dashboard and `netbird up` SSO login present the ID Token to management
(`NETBIRD_TOKEN_SOURCE=idToken`, PKCE `UseIDToken=true`): LLNG access tokens are not JWTs, while the
ID Token's `aud` is the client id and it carries the anchor `sub` plus `name`/`email`.

**Anchor projection (`DIRKEY-R-010`)**: in the pinned version the ordinary `user` role has no
personal-access-token permission, and the Dashboard's restricted view for regular users (on by
default for new accounts) hides the profile page whose URL carries the user id. The anchor therefore
appears only in administrator-view URLs and API paths (`/team/user?id=…`, `/api/users/{id}/…`) and in
API response bodies. **Administrators must not turn off "Restrict dashboard for regular users" in
Settings**; with it off, an ordinary user's profile URL carries the anchor.

| Directory change | What NetBird does | Evidence |
| --- | --- | --- |
| `sAMAccountName` changes | `sub` is the anchor and does not change; the same NetBird user keeps its peers and groups | source call path `verified`; host acceptance `pending` |
| `mail` changes | `email` is written only when NetBird first creates the user and is not refreshed at later logins; it takes no part in binding | source `verified` (the JWT `email`/`name` are read only at user creation) |
| `displayName` and other profile attributes | As above; the display name stays at the first-login value | source `verified` |
| Direct or recursive group membership changes | Affect only IAM admission (`APP_netbird`/`APP_all`/administrator group). NetBird's groups, access policies, and roles are owned by NetBird's database; directory groups are not projected into them | not projected: `verified`; admission: `inferred` |
| Account disabled, deleted, or removed from the application group | See *Revocation boundary* below: new logins are refused; existing Dashboard tokens and SSO peers keep working within their lifetimes; setup-key peers and personal access tokens are unaffected | source `verified`; host acceptance `pending` |
| Identifier recycled and reassigned | The new directory object gets a new anchor, so the newcomer gets a new NetBird user and never lands on the old one (fail-closed) | `inferred` |

#### Revocation boundary

| Credential | After the directory disables the user or removes the group | Basis |
| --- | --- | --- |
| New logins | The IAM refuses to issue an ID Token, so Dashboard and SSO peer logins fail | IAM admission rule |
| Existing Dashboard session | No notification receiver; management only checks the ID Token signature and expiry. Once the central IAM session is revoked, silent renewal fails and the session ends no later than ID Token expiry | no receiver: `verified` |
| SSO-enrolled peers | Must re-authenticate through SSO when the account's peer login expiration (on by default for new accounts, 24 hours) elapses, and the IAM then refuses | source `verified` |
| Setup-key peers | Not owned by a person, never expire; the tunnel keeps working | source `verified` |
| Personal access tokens (PATs) | Only owner/admin/network_admin can create them, valid up to 365 days, unaffected by directory revocation | source `verified` |
| Service-user tokens | Unrelated to directory users; managed by NetBird administrators | by design |

The pinned NetBird has no OIDC back-channel/front-channel receiver and no interface that blocks users
from directory state, so no `OIDC_LOGOUT_URI` is registered. Automatic revocation needs a patched
management build or a new synchronisation service and has not been implemented.

**Fallback path** — operations after a directory disable, delete, or group removal:

1. **Block the user** on the NetBird Dashboard Users page: upstream then refuses their Dashboard and
   PAT requests and expires every SSO peer they own, tearing down the tunnels. If the person was an
   administrator, also delete their personal access tokens;
2. Revoke setup keys the person created or used, and delete setup-key peers that are no longer needed;
3. Transfer peers that must survive to a successor or a service account first; when group revocation
   must take effect immediately, change NetBird's access policies separately.

## Administrator login and IAM-outage recovery

There is no supported private recovery administrator or documented IAM-bypass entry.

This module declares no account managed by `anas admin local`; `credential` and `rotate` are unavailable for it.

## Database support

This module neither consumes nor provides a relational-database contract.

## All configuration parameters

This inventory comes from the current `module.yml` and `anas config list`. The environment key is the rendered module-private key, not the preferred configuration interface.

| Path | Type | Constraints | Default | Default source | Environment | Input required | Must resolve | Sensitive | Editability | Effect | Purpose |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `netbird.domain_prefix` | string | — | `netbird` | `static` | `NETBIRD_DOMAIN_PREFIX` | no | no | no | yes | `container_recreate` | No specialized reconciler is declared; recreate the affected container to apply rendered configuration. |
| `netbird.iam_protocol` | enum (`auto`, `oidc`) | — | `auto` | `static` | `NETBIRD_IAM_PROTOCOL` | no | no | no | yes | `container_recreate` | The OIDC issuer and client configuration change together. |

### Query and modify

```bash
anas config list netbird -w /srv/anas
anas config explain netbird.iam_protocol
anas config set netbird.iam_protocol oidc -w /srv/anas
anas config plan -w /srv/anas
```

Parameters with `editable=false` cannot be completed by ordinary `config set`. A named workflow is a lifecycle declaration, not a guarantee that a generic command of that name exists. Raw `env.<KEY>` is only a compatibility escape hatch and cannot rotate an application-internal password.

## Timezone and language

- Timezone status: `partial`
- Timezone mechanism: Dashboard, signal, and management receive the module environment; the relay service does not currently receive TZ.
- Language status: `fixed`
- Supported languages (1): `en`
- Fallback: English is the only Dashboard language in the fixed source version.

## Storage, backup, and verification

Protect persistent state with the workspace snapshot/backup. Database consumers must also back up their bound database resource; generated secrets and local-administrator state must share the same recovery point.

`TURN_SECRET` is explicitly bound to `eturnal.secret` through
`credentials.consumes`. The Runner starts NetBird only after Eturnal's
credential ready barrier verifies successfully; this Module neither owns nor
rotates that value.

```bash
anas plan -c /srv/anas/config.yml
anas config list netbird -w /srv/anas
anas status -w /srv/anas
```

## Current limitations

Status is `developing` and it is excluded from recommended deployments.

## Technical documentation

See [technical documentation](docs/technical.en.md) for password storage, environment scope, hooks, networks, resources, and tests.
