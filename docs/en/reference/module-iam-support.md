# Module IAM and OIDC support

2026-11-03 release scope: all existing OIDC consumers are included. MeshCentral, Forgejo, NetBird and oauth2_proxy require session/revocation adapters; their historical “no receiver” rows are not acceptance exemptions. Only Vikunja retains the explicitly accepted application backchannel limitation. Gateway and MeshCentral fixes are candidates awaiting the full native matrix; table entries for older application versions do not establish acceptance of the current source. Application-side SAML/SLO is deferred; IAM SAML provider capability must still be verified.

Authentik was removed on 2026-10-10 at the user's request. On 2026-12-06 the user decided to delete the Casdoor and Authelia modules; LLNG is the only IAM provider. Authentik and Casdoor results below are historical evidence for deleted providers only; removed scripts cannot be run and their passes do not apply to LLNG.


OIDC is the current ANAS default IAM integration protocol, but it applies only to modules that consume the `iam` capability and declare OIDC support. Modules without OIDC are never forced outside their manifests; they fall back to a supported protocol or retain their own authentication mechanism.

## Samba directory event subscription

Every IAM provider, and every module that reads Samba users, groups, account state, or directory
attributes directly over LDAP/LDAPS, must subscribe to the persistent directory event journal Samba
publishes; waiting for a periodic sync or for the next login is not sufficient. Each consumer filters
`Add`, `Modify`, and `Delete` for the attributes it actually uses and converges within its declared
maximum propagation time through incremental refresh, cache invalidation, or a controlled source
sync. Consumers that keep a directory copy must also retain a periodic full LDAP sync as the
consistency fallback. The full reliability, security, and E2E requirements live in
[Samba directory event subscription and real-time synchronization requirements](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/directory-event-subscription.md).

Convergence does not stop at "the next login will use the new state". When an event changes user
admission — account disable or deletion, rename, identity-anchor change, or a direct or nested group
change that drops the user out of `ALLOW_GROUPS` or an equivalent login condition — the consumer
must also invalidate that user's **already established application session** within the same maximum
propagation time, rather than waiting for the session TTL or for the next login to fail. IAM providers
translate such events into the standard logout notification for the affected consumers; LDAP modules
that own their session terminate it locally. Revocation is scoped to the affected user only.

An application whose upstream supports both LDAP user synchronization and OIDC/SAML login must be
attached through **both**: LDAP/LDAPS for directory provisioning and attributes, OIDC/SAML for login
and session. Both sets of obligations apply at once — "already on OIDC" does not waive event
subscription, and "already on LDAP" does not waive session revocation. In the table below `nextcloud`
and `meshcentral` are already dual-attached; `forgejo` uses OIDC only: the pinned `15.0.7` does
synchronize LDAP users but exposes no interface that binds an OIDC identity to an LDAP account by an
immutable id, so dual attachment cannot be made safe. The missing side and its fallback are in the
[Forgejo Module design](/architecture/forgejo-module-design) §2.2, and the upgrade re-check trigger in
§2.3 of the same document. `vikunja` uses OIDC only; the M1 inventory confirmed that the pinned `2.4.0`
has no LDAP user synchronization and no configurable identity claim. Historically, Casdoor r10 (now deleted) integrated
directory-driven OIDC revocation and durable retry. Source/helper tests, two-client isolation and real
Nextcloud rename/group-revocation cookie acceptance pass. The final fault matrix is recorded in the
[2026-10-04 acceptance review](https://github.com/anas-project/ANAS/blob/master/dev-docs/reviews/2026-10-04-casdoor-directory-identity-acceptance.md).
Nextcloud r11 uses anchor internal UIDs, OIDC `sub` and unmodified official `user_oidc 8.11.0`.
Other-provider, client-experience and full image-lifecycle acceptance remain pending before release.
Historical Authentik/LLNG matrices below describe earlier baselines. Separate LLNG r12 acceptance
on 2026-10-05 verifies anchor `sub`, official 8.11.0 rename/account/file ownership and isolated
Portal logout. Other-provider, client and full release matrices remain pending.

**The “Matching key” column** records the key each Module **actually uses** when it persists a directory
user, as required by `DIRKEY-R-011` of the
[directory identity key requirement](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/directory-identity-key.md).
It is a summary, not the source of the conclusion: the per-row evidence level (`verified` / `inferred`),
the consequences of a rename or a recycled identifier, and the fallback action for every gap are all in
each Module README's *Directory attribute changes*. IAM Providers carry two entries — “consuming” (how it
identifies people in the directory) and “issuing” (what subject identifier it hands Consumers) — because
the deleted Casdoor r10 used the anchor on both sides; LLNG issues the anchor as OIDC `sub` and remains subject to
verification. Acceptance belongs to M2 of the
[directory identity key plan](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/directory-identity-key.md).

| Module | OIDC login | Current authentication path | Status | Matching key |
| --- | --- | --- | --- | --- |
| `netbird` | Yes | Direct IAM/OIDC consumer (Dashboard and SSO peer login both use the ID Token) | OIDC implemented; the r7 review found no anchor projection into ordinary users' URLs, but the directory administrator-role mapping and revocation of Dashboard tokens/peers/PATs are missing, so LLNG still rejects registration (`LLNG-READY-R-003`) | OIDC `sub` = `anasIdentityAnchor` (mandatory attribute) |
| `oauth2_proxy` | Yes | Direct IAM/OIDC consumer and ForwardAuth provider | Implemented | None; passes `sub` through, and the console takes `sha256(issuer‖sub)` |
| `user_portal` | Yes | Public client with S256 PKCE against LLNG, plus a recent-authentication client; back-channel logout by `sid` | Developing; LLNG r15/r16 nans matrix passed IAM logout, disable and delete (no application group gate, so group removal does not apply); login entry and language (AUTHUX-R-001/002/004/005) now handled by LLNG and pending nans testing | OIDC `sub` (anchor issued by LLNG) |
| `ddns_updater` | Indirect | `oauth2_proxy` through Traefik ForwardAuth | Implemented | None; follows the gateway |
| `nextcloud` | Yes | Official `user_oidc 8.11.0`; LDAPS provisions users/groups; SAML removed | Developing; LLNG r15/r16 fresh-install matrix on nans passed: app-initiated logout, IAM logout by `sid`, directory group removal/disable/delete revocation with another user kept (LOGOUT-R-015/016); this release accepts amd64 only; client and full release-lifecycle acceptance pending | Identity anchor as LDAP UUID and new-account UID; OIDC matches directly through `sub` |
| `meshcentral` | Yes | IAM/OIDC authentication, LDAPS user/group synchronization, and OIDC group-to-access/site-admin mapping | Implemented | Identity anchor, **used directly as the user id** (OIDC `uuid` claim / `ldapUserKey`) |
| `forgejo` | Yes | IAM/OIDC JIT accounts; `APP_forgejo`/`APP_all` gate; administrator-group to site-admin mapping; managed break-glass retained | Developing; in the LLNG r15/r16 nans matrix, IAM logout ends the session by `sid` and directory group removal/disable/delete revoke it; app-initiated IAM logout is not implemented (LOGOUT-R-021); restart persistence and admin-role revocation untested; this release accepts amd64 only | OIDC `sub` (stored in `login_name`); stability follows the Provider |
| `immich` | Yes | OIDC-only JIT with shared PostgreSQL; trusted admin role claim | Developing; LLNG r15/r16 nans matrix passed 18 checks (IAM logout, directory group removal 6.05 s / disable 4.02 s / delete 8.05 s, CAEP policy events and grant-less registration); mobile acceptance pending | Anchor → OIDC `sub` → `user.oauthId`; internal `user.id` remains upstream-generated |
| `vikunja` | Yes | IAM/OIDC JIT account creation; `APP_vikunja`/`APP_all` access gate; local authentication and registration disabled | Developing: manifest, provider registration, secrets, hook, and application configuration are implemented; real browser/database E2E remains pending | OIDC `(issuer, sub)`; not configurable, stability follows the Provider |
| `lam` | No | LDAPS directory-management login | Not an IAM consumer | None; searches by `sAMAccountName` and binds the DN on each login |
| `llng` | N/A | IAM provider | Developing (`2.23.4-r16`); provides OIDC/SAML; per-authorization `sid`, rejecting new grants during logout, ordinary-logout retry and CAEP policy delivery verified on nans; R-010 admin-role revocation and R-001 legacy upgrade pending; this release accepts amd64 only, with Gopeed, NetBird and app-side SAML moved out | Consuming: no user replica, session stores anchor. Issuing: OIDC `sub` = anchor; SAML NameID uses the anchor |
| `ddns_go` | No | ANAS-managed local emergency account | No OIDC | N/A (local account) |
| `traefik` | No | ANAS-managed local BasicAuth emergency account | No OIDC | N/A (local account) |
| `collabora` | Indirect | Integrated through Nextcloud/WOPI without a standalone user login | Follows the Nextcloud session | N/A (no standalone user) |
| `postgres`, `mariadb` | No | Database credentials/Adminer | Not an IAM login | N/A (users do not come from the directory) |
| `samba_dc`, `samba_fs` | No | AD/LDAP/Kerberos/SMB | Not an OIDC web consumer | `samba_dc` is the directory itself; `samba_fs` uses the object SID (`idmap backend = rid`) |
| `eturnal`, `freeradius`, `lego` | No | TURN/RADIUS/no interactive UI | Not applicable | N/A (no directory users) |

## Pinned-version logout matrix

“Passed” applies only to the pinned provider/consumer and scenario shown; a restricted result is never rolled up into bidirectional logout. The unified browser entry point is `test-env/scripts/server-iam-logout-matrix-e2e.sh`, with sanitized JSON in `test-env/reports/iam-logout-*.json`.

| Pinned consumer | Endpoint / binding | Module→IAM | IAM→Module | Session granularity | Browser | Failure/degradation result | Acceptance |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Nextcloud `user_oidc 8.11.0` | RP logout + `/index.php/apps/user_oidc/backchannel-logout/anas` | RP-Initiated Logout | `sid` back-channel | One OIDC session; multiple sessions/clients are mandatory security-matrix cases | RP logout yes; back-channel no | Local session must fail first while IAM is unavailable; missing provider notification is restricted | LLNG r16 (2026-12-05, nans) passed: app-initiated logout, IAM logout by `sid`, directory revocation with another user kept (LOGOUT-R-015/016); Authentik and Casdoor results are history of deleted providers |
| MeshCentral `1.2.4` | discovery/provider RP logout + post-logout URI | Upstream support | No standard receiver | Application cookie/session | Required | Local session first; IAM outage must not block local logout | Unified Playwright case implemented; `state` and central-session outcome are unaccepted on the current host, so status is “upstream support, integration pending” |
| Forgejo `17.0.1` (ANAS source patch) | `/user/logout`; `/user/oauth2/anas/backchannel-logout` | Application session only (no RP-Initiated Logout; LOGOUT-R-021 not implemented) | `sid` back-channel (no upstream receiver; provided by the image's pinned-source patch; `OIDC_LOGOUT_SESSION_REQUIRED=true`) | The single Forgejo database session bound to the `sid` at sign-in; `sub`-only ends all Web sessions of that account; PATs, SSH/GPG/deploy keys and OAuth grants are not revoked | Application logout yes; back-channel no | Clears the local session; unavailable IAM keys return 503 without deleting sessions; invalid/replayed tokens get 400 | LLNG r16 (2026-12-05, nans): IAM logout by `sid`, old-session rejection, independent session kept and directory revocation passed; restart persistence and admin-role revocation untested, so LOGOUT-R-022 is not counted as passed |
| Immich `3.2.4` | discovery RP logout + `/api/oauth/backchannel-logout` | Native flow and server disconnect | Standard logout + negotiated CAEP policy session-revoked | Ordinary logout targets sessions; policy events revoke old-grant sessions/keys/shares/WS | RP logout uses browser | Original-time retries preserve fresh credentials; old callbacks and creation races fail closed | LLNG r16 (2026-12-05, nans): 18-check matrix and 5 contract checks passed; mobile acceptance pending |
| Vikunja `2.8.0` | discovery `end_session_endpoint` + `id_token_hint` + post-logout URI | Upstream support | No standard receiver | Vikunja server-side session | Required | Upstream deletes the local session first; failure to build the provider logout URL does not block local logout | Hook/container-entrypoint unit tests and pinned upstream-source review complete; real browser E2E remains pending |
| NetBird Dashboard `2.90.9` | discovery `end_session_endpoint` + post-logout URI | Upstream support | No standard receiver; management only checks ID Token expiry, so after directory revocation the Dashboard ends no later than ID Token expiry and SSO peers no later than the peer login expiration (24 hours by default), while setup-key peers and PATs stay valid | Dashboard local authentication state | Required | Local state first; no IAM→Module claim without notification | Unified Playwright case implemented; `state` and central-session outcome are unaccepted on the current host, so status is “upstream support, integration pending” |
| oauth2-proxy `7.15.3` | `/oauth2/sign_out` | Gateway cookie only | None | oauth2-proxy cookie, excluding IAM/backend sessions | No | IAM-down sign-out still clears the cookie and the protected service reauthenticates | Publishes no `OIDC_LOGOUT_*` and configures no `backend-logout-url`; IAM-down Playwright case implemented pending isolated fixture |

The current provider is pinned to LLNG `2.23.4` (current candidate `2.23.4-r16`; 2026-12-05 nans matrix in the [bidirectional logout plan](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/module-iam-bidirectional-logout.md) §11); Authentik `2026.5.6` and Casdoor `3.143.0` results in the table are history for deleted providers. Both SAML HTTP-POST and Redirect are browser bindings; the word `post` never implies browserless revocation.

The new Authentik r15 canonical-sub/policy-event patch has not revalidated other historical Consumer combinations in this table; those earlier records do not constitute r15 acceptance.

## Default resolution

The precedence is explicit module `iam_protocol`, then `identity.iam.default_protocol` when supported by the module, then the manifest preference. Nextcloud, MeshCentral, Forgejo, Vikunja, NetBird, and OAuth2 Proxy now choose OIDC by default. Every consumer declares OIDC only (Nextcloud SAML was removed on 2026-11-29). The IAM is selected with `identity.iam.provider`, or per protocol with `identity.iam.oidc_provider` and `identity.iam.saml_provider`; see [IAM implementations and protocol capabilities](/en/architecture/iam-capability-design).

## Samba directory password integration

When an IAM provider writes user password changes back to Samba AD, the Samba
domain policy is authoritative. Provider-side validation and guidance are early
feedback, not a second, stricter password policy. Every provider integration must
document these capabilities separately instead of claiming only “password change
support”:

1. **Policy-value synchronization:** consume the expressible minimum length, complexity flag, history count, and minimum password age from `samba_dc`. Values the provider cannot enforce must be marked as guidance-only or unsupported.
2. **Pre-submit validation:** minimum length can be checked exactly. Complexity must use the AD three-of-five algorithm plus username and display-name checks; independent character-category counters are not an equivalent substitute. LDAP does not expose password history, so history and minimum age normally cannot be validated before submission.
3. **LDAP writeback:** a business user's new password must be written to Samba, not only to the provider's local credential. Distinguish a user change authenticated with the old password from a delegated service-account reset: the latter can bypass Samba history and minimum-age enforcement, so the provider must document that boundary and any compensating control instead of claiming that Samba decided every rule.
4. **Error mapping:** show safe, actionable user guidance. LDAP `constraintViolation` (19) and `unwillingToPerform` (53) can only be classified reliably as a domain-policy rejection; they do not identify history, complexity, or name rules individually. Insufficient access and a missing user can be mapped separately. Raw LDAP diagnostics belong only in administrator logs or events.
5. **First-login password change:** state separately whether Samba's forced-change state is recognized and routed through the same writeback path. Ordinary password-change support does not imply this capability.

After changing the Samba password policy, run ANAS apply/reconcile so provider
guidance and locally checkable values are refreshed. When delegated LDAP reset
semantics prevent Samba from enforcing history, a provider history synchronized
to the same depth may be used as a compensating control, but documentation and
tests must make clear that the two stores have different state and scope.

## Implementation gate

Local logout, Module-initiated logout, browser-mediated bidirectional logout,
and browserless bidirectional logout are evaluated separately under the
[OIDC/SAML Module bidirectional logout requirements](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/module-iam-bidirectional-logout.md).
“OIDC implemented” in this table does not automatically mean that
bidirectional logout or administrative revocation is implemented.

Marking a module as OIDC-implemented requires a manifest interface, provider client registration, redirect URI/scope/claim/group mapping, Secret delivery, application-state verification, and a real browser or HTTP login E2E. `server-authentik-oidc-login-e2e.sh` covers the complete authorization-code login, application sessions, directory identity, and administrator-group mapping for Nextcloud and MeshCentral. `server-authentik-password-policy-e2e.sh` and `server-llng-password-policy-e2e.sh` separately cover provider preflight, Samba's final decision, writeback, safe error mapping, and credential transition. Upstream OIDC or password-change support alone is not implementation evidence for ANAS.

The two OIDC matrices retain the original Nextcloud cookie, verify IAM-initiated logout, and reject silent recovery: Authentik covers browser logout and administrative session deletion, while LLNG covers browser logout. The historical Authentik SAML fallback E2E covered Redirect SLO (SAML has since been removed). The deleted Casdoor standards-consumer fixture separately covered user logout, administrative session deletion, two sessions for one user, another-user isolation, and Logout Token replay. Real Nextcloud r11 HTTP acceptance on 2026-10-04 adds saved-cookie revocation after rename and direct-group removal, another-user isolation and original-file ownership. The complete unified browser matrix still requires a separate rerun. SAML POST is also browser-mediated, so headless SAML revocation remains outside the support contract.
