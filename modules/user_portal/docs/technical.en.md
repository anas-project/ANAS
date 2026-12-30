# User portal implementation

<!-- generated:module-identity:start -->
> Status: current implementation; based on `0.1.0-r3` / `anas.module/v1`.
<!-- generated:module-identity:end -->

The primary card of a per-user application may include `instance_console_url`. Core derives the same-origin `/_anas/instance` link from the application’s HTTPS URL. **My instance** appears in the details of authorized apps. The original icon still opens the app.

## Dependencies, capabilities and contracts

Native OIDC binding supplies the issuer; provider self-account APIs supply current IAM facts; Samba AD supplies current users, groups and passwords. The LLNG account schema is supported. The portal uses neither SAML nor a database.

The issuer remains byte-for-byte identical to the provider binding, including an optional root slash.
Only endpoint URL construction removes that slash to avoid a doubled path separator; token and discovery
issuer validation use the original value. Other issuer paths remain unsupported. The LLNG readiness plan records implementation and real-host acceptance status.

## Compose topology

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_user_portal` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-user-portal:0.1.0-r3` | `` | 6 |
<!-- generated:compose-topology:end -->

One Go process embeds UI/API. Traefik is the only ingress; no host ports or Docker socket. Root bootstrap initializes only the fixed audit mount through directory descriptors, then irreversibly switches to UID/GID 65532. Application rootfs is read-only.

## Configuration contract

| Path | Type | Constraints | Default | Default source | Environment | Input required | Must resolve | Sensitive | Editability | Effect | Purpose |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `user_portal.administration_enabled` | bool | — | `true` | `static` | `USER_PORTAL_ADMINISTRATION_ENABLED` | no | no | no | yes | `container_recreate` | Enable the registered ANAS administrator role; writes still need scoped bindings and ACLs |
| `user_portal.audit_capacity_mb` | int | `1..1024` | `64` | `static` | `USER_PORTAL_AUDIT_CAPACITY_MB` | no | no | no | yes | `container_recreate` | Private audit capacity; full storage closes writes |
| `user_portal.create_bind_dn` | string | — | `""` | `static` | `USER_PORTAL_CREATE_BIND_DN` | no | no | no | yes | `container_recreate` | Designated authorized bind DN for ordinary user creation in the provider user OU |
| `user_portal.create_bind_password` | string | — | `""` | `static` | `USER_PORTAL_CREATE_BIND_PASSWORD` | no | no | yes | yes | `container_recreate` | Creation bind password; never sent to the browser |
| `user_portal.delegation_rules` | string | — | `[]` | `static` | `USER_PORTAL_DELEGATION_RULES` | no | no | no | yes | `container_recreate` | Complete delegation rules as JSON; disabled by default |
| `user_portal.domain_administration_enabled` | bool | — | `false` | `static` | `USER_PORTAL_DOMAIN_ADMINISTRATION_ENABLED` | no | no | no | yes | `container_recreate` | Opt in to per-operation personal AD credentials and native domain rights; disabled by default |
| `user_portal.domain_prefix` | string | — | `portal` | `static` | `USER_PORTAL_DOMAIN_PREFIX` | no | no | no | yes | `container_recreate` | Portal hostname prefix |
| `user_portal.group_bind_dn` | string | — | `""` | `static` | `USER_PORTAL_GROUP_BIND_DN` | no | no | no | yes | `container_recreate` | Dedicated single-member write bind DN |
| `user_portal.group_bind_password` | string | — | `""` | `static` | `USER_PORTAL_GROUP_BIND_PASSWORD` | no | no | yes | yes | `container_recreate` | Dedicated member bind credential; backend only |
| `user_portal.iam_protocol` | enum (`oidc`) | — | `oidc` | `static` | `USER_PORTAL_IAM_PROTOCOL` | no | no | no | yes | `container_recreate` | Fixed OIDC login |
| `user_portal.language` | string | — | — | `inherited` | `USER_PORTAL_LANGUAGE` | no | yes | no | yes | `container_recreate` | Default language; unsupported selections fall back to English |
| `user_portal.password_bind_dn` | string | — | `""` | `static` | `USER_PORTAL_PASSWORD_BIND_DN` | no | no | no | yes | `container_recreate` | Dedicated password/unlock bind DN |
| `user_portal.password_bind_password` | string | — | `""` | `static` | `USER_PORTAL_PASSWORD_BIND_PASSWORD` | no | no | yes | yes | `container_recreate` | Dedicated password bind credential; backend only |
| `user_portal.profile_bind_dn` | string | — | `""` | `static` | `USER_PORTAL_PROFILE_BIND_DN` | no | no | no | yes | `container_recreate` | Dedicated writer DN restricted to givenName, sn and displayName |
| `user_portal.profile_bind_password` | string | — | `""` | `static` | `USER_PORTAL_PROFILE_BIND_PASSWORD` | no | no | yes | yes | `container_recreate` | Private profile writer credential; never sent to the browser |
| `user_portal.protected_groups` | string | — | `[]` | `static` | `USER_PORTAL_PROTECTED_GROUPS` | no | no | no | yes | `container_recreate` | Additional protected group anchors as JSON |
| `user_portal.protected_users` | string | — | `[]` | `static` | `USER_PORTAL_PROTECTED_USERS` | no | no | no | yes | `container_recreate` | Additional protected user anchors as JSON |
| `user_portal.recent_window_seconds` | int | `5..300` | `300` | `static` | `USER_PORTAL_RECENT_WINDOW_SECONDS` | no | no | no | yes | `container_recreate` | Recent authentication window; default 300 seconds |
| `user_portal.service_api_credentials_dir` | string | — | `""` | `static` | `USER_PORTAL_SERVICE_API_CREDENTIALS_DIR` | no | no | no | yes | `container_recreate` | Dedicated host token directory prepared by anasd for this portal client; mounted read-only and configured together with the service origin and workspace |
| `user_portal.service_api_url` | string | — | `""` | `static` | `USER_PORTAL_SERVICE_API_URL` | no | no | no | yes | `container_recreate` | anasd HTTPS origin called by the portal server; configure together with the workspace and token directory, with credential retrieval disabled by default |
| `user_portal.service_api_workspace` | string | — | `""` | `static` | `USER_PORTAL_SERVICE_API_WORKSPACE` | no | no | no | yes | `container_recreate` | anasd workspace ID authorized for the service token; configure together with the service origin and token directory |

module.yml is authoritative. Additional delegation rules default to empty. ANAS administration is a separate registered role; dedicated directory ACLs are an explicit operator step. Explicit runtime environment excludes application API secrets and IAM registration variables.

Source builds reuse the repository's `DOCKER_HUB_REGISTRY`, `GOPROXY_URL` and `CHINESE_BUILD_SPEEDUP`/`APK_MIRROR_URL`. `GO_MODULE_PROXY` can override the Go proxy separately; official endpoints remain the defaults. Download acceleration does not disable TLS verification.

## Hook and IAM

The hook publishes only its own USER_PORTAL client registration. PUBLIC_CLIENT registers PKCE without delivering an application API secret to the portal. Native import may generate a provider-side secret that the portal does not consume. REAUTHENTICATION_CLIENT_ID/REAUTHENTICATION_REDIRECT_URI request a separate native application with automatic/session sign-in disabled. Signed auth_time is still checked; max_age/prompt alone are insufficient. No new IAM upstream patch is added.

## Data flow and security

Memory sessions and one-use state/nonce/verifier have capacity limits and TTL. Cookies are Secure, HttpOnly, SameSite=Lax and host-only. Writes validate Origin/CSRF; only the exact Traefik peer reaches business APIs. LDAP verifies CA/server name and never falls back.

The directory reuses appcatalog language/BuildView. Policies must be enabled, Approved, Allow and match model/resource/Read/group sets, intersected with current AD groups. Native default allow/admin bypass is not used. Icon authorization precedes the no-link reader and digest check.

Base LDAP actions are limited to the three name fields, password change/reset, pwdLastSet, lockoutTime and one member add/delete; candidate mail-directory actions and permissions are described below. Anchor resolution yields a current GUID; no arbitrary attribute/DN, full-member replacement or command endpoint exists. Audit has no password/token field; intent fsync precedes LDAP, unknown non-idempotent operations do not automatically replay, and result-storage failure closes writes.


### Profiles and ANAS administration

Users may edit given name, surname and display name. Email, login name and anchors remain read-only; no alias writes exist before mail integration. Profiles recheck exact field values immediately before writing and serialize portal profile writes, followed by one old-value LDAP Modify. AD name matching is case-insensitive; external directory tools do not share a global transaction. The category switch controls both user and administration subcategories, preserves the two main groups, and persists per browser, while form outcomes are visible next to the operation and saved names immediately refresh the visible account summary. Unsupported languages select English.

`administration_enabled` binds the directory provider's registered ANAS administrator role to its stable identity, not an IAM native administrator flag or a name prefix. Registered groups are categorized by purpose; system groups require the advanced risk view. Self password reset, self removal from administrator paths and removal of the last confirmed available administrator are rejected. Computers, service and trust accounts are excluded.

Before enabling writes, an operator runs `tools/provision-directory.py` inside the selected Samba DC, supplying private JSON on stdin with confirmation `provision-user-portal-scoped-writers`, the actual base_dn and separate random profile/reset/group/create passwords. It creates `svc_portal_profile`, `svc_portal_reset`, `svc_portal_group` and `svc_portal_create` and adds attribute/object ACLs, without domain roles or resetting existing service passwords. Configure the resulting DNs/passwords in the portal and redeploy. Keep input under a 0700 directory in a 0600 file, never in argv, Git or logs. This is an operator tool, not a portal endpoint.

The profile writer only writes the three name fields. Reset covers ordinary personnel's reset/pwdLastSet/lockoutTime; member writes cover registered, non-domain groups. Provisioning requires ordinary user service accounts with no extra groups and Domain Users as their primary group, and checks that primary group's effective domain privileges before granting ACLs. Existing domain-level personnel receive explicit reset denials, including direct, nested and primary-group privileges; an unresolved primary group stops provisioning. Privilege changes or new privileged users made outside the portal require the operator to recheck ACLs. Object ACLs do not constrain member values and cannot replace current portal authorization. A non-domain service account credential still has sensitive delegated rights.

If a profile write succeeds but the following read fails, the form retains the saved result and request ID and asks for a reload. A late profile response after leaving the form cannot restore a signed-out browser identity.

`domain_administration_enabled` defaults to false. Protected personnel/system groups require recent authentication, an expiring one-use parameter confirmation and the signed-in person's own per-request LDAPS bind and native AD rights. That password is not stored across requests. This is not an MFA or process isolation claim, and the recommended dedicated-bind configuration holds no permanent domain-wide writer credential. AD remains authoritative for custom ACL permissions.

## Interface, languages and account preferences

The front end is plain JavaScript without a build step. `theme.js` runs synchronously before the stylesheet and applies the theme last used in this browser; `i18n.js` holds the interface text in zh-CN, zh-TW, en, ja, ko, fr, de and es; `app.js` renders `#/apps`, `#/account/<profile|security|groups|mail|log>`, `#/admin/users[/<anchor>|/new]` and `#/admin/audit`, and unknown addresses return to `#/apps`. All text is assigned with textContent; the CSP still allows only same-origin scripts and styles. Language matching and catalog text fallback live in internal/appcatalog: Traditional Chinese regions map to zh-TW and fall back to Simplified Chinese first, other added languages fall back to English; built-in entries carry their name and summary in all eight languages, while other catalog text still needs only Chinese and English. Launch links of Module-provided applications (cards, the details Open button, pinned entries, quick search and the Mail address button) append the current portal language as `lang=<one of the eight codes>`, keeping existing query parameters and the `#` fragment and replacing an existing `lang`; `GET /api/apps` lists these authorized Module entries by name in `language_links` without exposing provenance paths. External entries are third-party addresses and keep their configured link. A Module treats the value as the portal language; a language chosen inside the Module still wins.

Themes are follow system, light and dark. Colors are CSS variables; in follow-system mode `prefers-color-scheme` switches them live. Workspace and Manage are separate modes; only users with the personnel query action see Manage, whose sidebar has only people and security records and lists no applications (administration applications are on the workspace). The whole application card opens the entry; the star toggles a pin and the Details button in the footer opens in-page details (description, categories, documentation, pin). ⌘K / Ctrl+K opens quick search: applications come from the current authorized catalog, pages follow permissions, and people results only call the existing `/api/users`. Write results show only confirmed outcomes. Password changes prompt sign-in with the new password; untracked IAM and application-session states are omitted. Internal API/audit states remain, including explicit failures and partial ownership-transfer outcomes. Password reset and unlock sit in a danger zone with unchanged confirmation and personal verification.

Pinned shortcuts place the icon above the name. At a viewport width of 1440px, the workbench shows six shortcuts and four application cards per row. Phones show three shortcuts per row, with extra room for move and remove buttons during editing. Application cards use two columns from 360px through 720px and one below 360px. Names and summaries wrap in full. The card link and its buttons are separate targets. Details dialogs scroll within the viewport. Focus scrolling reserves space for the header and mobile navigation.

The workbench uses CSS `light-dark()` to switch between warm gray and dark navy. Icon-only themes keep these colors. When an imported palette supplies colors for the current mode, missing values inherit the portal defaults used by `internal/apptheme.Defaults` during contrast validation.

Recent authentication has two sources: a verified OIDC `auth_time` from signing in again, and the in-page password check `POST /api/reauth/password`. The latter accepts only `{"password"}`, requires the current session and CSRF, and is rate limited by account, IP and identity. The portal rereads the person's directory object, binds over LDAPS as that person and checks GUID, SID and identity anchor; success sets the session's `VerifiedAt` to now, valid for `recent_window_seconds`. Wrong passwords and disabled, locked or must-change accounts all return the same `authentication_rejected`. The password is never logged or cached, and both success and failure are written to the security audit as `session.reauth`. When an operation returns `recent_authentication_required`, the page opens a password dialog and retries the operation once after success; cancelling runs nothing. This path bypasses IAM, so if IAM later enables multi-factor authentication it will not ask for a second factor and must be reviewed again.

Account preferences (language, theme, category display and up to 24 pinned applications) are saved with `POST /api/me/preferences` and returned in the `preferences` field of `GET /api/me`. Writes require the current session and CSRF and accept only whitelisted fields and values; they need no recent authentication and are not security-audited. Pinned applications are filtered by current authorization on read, and unauthorized names are rejected on save. Anonymous pages use this browser's cache only; after sign-in the account preference wins and updates the cache.

## Storage, backup and upgrades

The private audit.jsonl and `preferences/preferences.json` belong to workspace data and require data backup. Startup creates the preferences directory as 0700 owned by uid 65532; the file is written through a temporary file and an atomic rename, and an unreadable or corrupt file yields default preferences, rejects writes and is never overwritten. Sessions are memory-only. Pending intents appear as unknown; corruption closes writes and preserves the original file. A single process holds the file lock, without database/cache/sync services.

## Verification

`go test ./modules/user_portal/portal ./modules/user_portal/hook` covers OIDC identity/time binding, policy/AD denial, CSRF, audit failures and no replay. appcatalog is checked together. The UI suites `node test-env/playwright/user-portal-ui.test.mjs` and `node test-env/playwright/user-portal-experience.test.mjs` use the production static assets with mocked APIs. Server/browser entrypoints, fixed artifacts and per-ID outcomes belong in the paired plan. Unexecuted criteria remain unaccepted.

## Current limits

The formal Dockerfile build passed 95 runtime checks and all 41 first-version criteria on finance (Linux/amd64). Multi-object transactions are outside the supported capabilities; broader restore, multi-architecture publishing and other logout directions remain in their respective plans. Temporary reset passwords are returned only in the successful response. External application session status is not guessed.

Locked accounts or unconfirmed password state cannot use ordinary portal access. Missing current IAM state fields also close access. Audit scope is filtered from one current directory snapshot.

Pre-commit review fixed recovery identity-limit disclosure and missing actor attribution for invalid member requests. Local regressions pass; the historical 95/95 and 41/41 results apply to the earlier image. Rebuild and revalidate the current release image on finance before closing acceptance.

The binding declares `ANAS_IAM_BINDING__USER_PORTAL__OIDC_SELF_ACCOUNT_API_SCHEMA`, supporting
only `llng-account/v1`; other schemas are refused at render (on 2026-12-06 the user decided to delete the
Casdoor and Authelia Modules, removing the former `casdoor-account/v1` path). LLNG uses native UserInfo and the restricted `/anas-account` plugin endpoint to
check the token subject, current AD state and actual admission rules, then intersects these facts with
the portal's directory and catalog. Missing fields, directory failures, inconsistent rules and duplicate
application policies deny access. No IAM administrator credential is added to the portal. Real LLNG
portal acceptance is still in progress in the readiness plan. The portal retains a `no_prior_release`
inventory baseline, with no earlier-version upgrade result claimed.

LLNG Passkey evidence comes from the verified ID token AMR: `webauthn` must be present and `pwd` absent, after signature, issuer, audience, nonce and time checks. Only these sessions can continue during AD mandatory password change or password expiry. Missing or malformed method evidence cannot grant this exception. Current directory disablement, lockout, account expiry, unknown state and stable identity checks still apply, including before writes. Self password changes still require the old password. Stale Passkey authentication uses a fresh native OIDC interaction; users resubmit the operation after returning. Password sessions retain the in-page password check. Domain-level operations continue to require the person’s AD password.

Go dependencies use coreos/go-oidc for OIDC and signed logout verification, go-ldap for bounded directory requests, and x/net/publicsuffix for same-site origin checks. The shared catalog uses x/image to generate seven PNG sizes. These libraries add no runtime service.

### System primary addresses and user creation

`samba_dc.mail_domain` inherits the AD DNS domain when unset. The finance.hlong.wang admin receives `admin@finance.hlong.wang`; configuring hlong.wang reconciles personnel addresses to `username@hlong.wang`. AD domain, UPN, login names and identity anchors remain unchanged. The system owns `mail`; the UI accepts no manual primary address. An assigned address does not mean mail service is active.

Enumeration, details, profile, password, group and domain operations are restricted to the provider user OU and its descendants. ANAS administrators can create ordinary people with “New user”. The backend uses the designated `create_bind_dn/password`, independently of the frontend operator's domain credentials. Prefer `svc_portal_create` with user-object creation in that OU and creation/read/specific state-attribute writes for the two mail resource classes in the fixed Mail OU. It receives no extra writes to existing people or permission to change resource ACLs. Portal roles and directory permissions are separate checks. Configuring a domain administrator as the creation bind would store that account’s existing privileges in the portal process. Per-request domain verification does not isolate that credential; the dedicated scoped bind avoids it.

`POST /api/users` accepts only `username`, the three `profile` fields and `force_change`. Login names allow up to 20 ASCII letters, digits, underscores, dots and hyphens and must form a valid system address. The server determines mail, UPN suffix, DN, random initial password and anchors. Candidate source first persists pending primary-mailbox intent and the unique address claim, then elects a creator with an atomic configuration-version update. One native LDAP Add creates the person without administrator membership. Readback verifies DN, binary/text anchors, objectGUID, profile/address and normal-user class before binding objectGUID and committing the claim and mailbox in separate steps. Directory commit does not establish DMS, cloud-route or Webmail readiness. Domain-wide collision preflight uses a critical current-domain search control and rejects unexpected referrals; partial results never establish a clear namespace. Without the mail directory (`samba_dc.mail_directory_enabled=false`, so the portal has no mail-management configuration) creation reserves no address: the same domain-wide preflight covers login name, UPN, `mail` and SMTP `proxyAddresses`, then one Add creates the person with the system primary address and readback confirms it; a lost Add response or mismatching readback is reported as unknown and returns no password. When the mail directory is enabled for the first time, the primary-mailbox import run by `bootstrap-mail-directory` creates the mailbox and address claim for these people.

Recent authentication, CSRF, current administrator authority and durable audit are required. Conflicts and unknown results must not be retried automatically. Passwords never enter mail operation records. The response reveals a password only when this call's person Add was acknowledged and the full directory commit succeeded. Internal reconciliation neither resets it nor presents a newly generated password as the original. A started creation without a matching person remains `creating`/unknown; it neither recreates the person nor releases the address. Internal recovery has no administrator UI/API yet, and another HTTP creation does not reuse the old person identity.

This candidate path requires the `anas.mail-directory/v1` schema, fixed OUs and scoped ACLs. Missing prerequisites close creation rather than falling back to preflight alone. The Samba development `install-mail-directory.py` explicitly prepares OUs/ACLs with separate reader, creator, address_writer and primary_writer roles; candidate creation uses only creator. Existing `tools/provision-directory.py` does not automatically invoke it or create the address-writer account. Automatic initialization, all primary-address writers and existing-address reconciliation remain in the mail integration plan; updating only the portal image is not a completed upgrade. The business domain has not received this change.

Creation authorization limit: on finance Samba 4.23.6 the dedicated creator also owns its new user object and can edit that object’s DACL (access-control list). A temporary native Owner Rights rule did not remove this ability. Child-creation ACLs alone therefore do not prove strict isolation from later privileged accounts. The portal performs and verifies the ownership transfer below before domain-risk membership. Do not grant additional domain privileges to the default creation bind. No global Owner Rights policy or IAM patch has been applied.


### Mailbox and personal-alias management candidate

The development candidate adds `GET/POST /api/mail` and administrator `GET/POST /api/users/{anchor}/mail`. It is enabled only when the fixed private `/run/anas/mail-management/config.json` passes validation. The `anas.portal-mail/v1` document contains distinct `bind_dn`/`bind_password` and `policy`. The writer must be a direct Service Accounts child and differ from the reader, creator and password binds. The file must be owned by the process user, mode 0600, single-linked and not a symlink. Unknown fields, trailing JSON and missing/null limits are rejected. No manifest parameter or general environment variable was added. Formal Hook/Secret delivery and mounts remain unconnected; the default is disabled.

Mail-address writes accept one JSON Content-Type and exact field names. Duplicate keys, including escaped duplicates, case variants, nulls, non-strings and trailing JSON are rejected. Operation ID, version, action and address are required; mailbox ID is checked against the action. Ambiguous requests are rejected before a directory write.

Policy explicitly supplies `domains`, `protected_addresses`, `max_additional`, `max_aliases`, `capacity_bytes` and `send_per_minute`. Count limits are 0–1000, with zero disallowing additions; capacity is 1 MiB–1 TiB and sending is 1–1000000 per minute. Capacity/rate are stored on the additional mailbox; DMS enforcement and the formal Tutorial remain unconnected. Domains and addresses must be canonical. There are no unlimited defaults. Ordinary-user reads omit the protected-address list.

POST accepts only `operation_id`, `version`, `action`, `mailbox_id` (required for alias actions) and `address`. Actions are `additional.create`, `alias.add` and `alias.remove`. Ownership comes from the current session or authorized administrator path, never browser-supplied owner/DN/attributes. Current IAM, personnel objectGUID, recent authentication, CSRF, managed scope and protected personnel are checked at admission and before every mutation. Role revocation or personnel replacement stops subsequent writes. Durable audit intent precedes execution and records stable personnel/mailbox/operation IDs without address payloads or bind secrets.

Shared Go `directorymail.ManagementDirectory` reuses the two AD resource classes and strict atomic Modify. The primary mailbox's `anasMailQuotaState` holds one pending intent and the last receipt; its configuration version serializes quota decisions across requests. No database or resident service is added. An additional mailbox reserves its address before creating a random mailbox ID. Alias changes Add/Delete only the matching SMTP proxy, preserving all other values. The exact original request resumes interrupted or unacknowledged writes. A different operation/version/actor/policy cannot adopt a pending intent. Additional-box alias changes update that box version before and after writes, allowing the mail reader to detect a change crossing its lookup; the primary uses its existing operation-boundary version updates. Removal retains the claim and never deletes the mailbox, history or old messages. Primary/former-primary, protected and unmanaged historical aliases cannot be removed. System suffix changes share the primary version and wait while a personal operation is pending.

The personal Mail page and administrator detail page show mailboxes, addresses, limits and pending recovery, with in-page removal confirmation, eight languages, stale-response isolation, immutable-request retry and long-address wrapping on phones. Successful AD commits return `mail_ready:false`; directory persistence and mail readiness are displayed separately. The personal page may open the authorized Go mail entry from the application catalog; Go determines mailbox readiness and Webmail handoff. Disable/address-transfer APIs, recovery by another actor and full production acceptance remain pending. Native tests and failure results belong in root mail integration plan §4.21.

### Ownership before domain-risk membership

Before adding a person to a domain-risk group, the personal domain bind transfers the user object owner to Domain Admins in the same domain, using a critical native SD Flags control that writes only the owner. Membership is added only after readback. Uncertain ownership stops the request; membership failure retains the new owner. API and audit expose ownership and membership separately, and the confirmation explains partial results. There is no cross-object transaction; external concurrent changes require verification. Ownership transfer cannot revoke other ACLs or group privileges held by a custom broadly privileged creation bind.


## Shared group catalog and in-page confirmation

Each Module declares group information in `identity.groups`. After all calculate hooks finish, Core generates one deployment-scoped `shared/identity-groups/catalog.json`. Samba and the portal declare `identity.group_catalog: true` and mount it read-only at `/run/anas/identity-groups`. Application access groups reuse `identity.application_group` and existing application metadata. Capability families select the owning module's prefix from its published list. Samba owns common ANAS groups and descriptions of known AD built-ins. Legacy CSV outputs are catalog projections; the portal does not infer categories from APP_/CAP_ prefixes.

The default view shows registered groups bound to actual directory objects, with names and descriptions grouped by application, capability, file resource and role. System and other groups are inside a collapsed Advanced section at the bottom. External groups use their AD description or an explicit missing-description message. English and Simplified Chinese follow the page language; unsupported languages use English. Metadata does not replace native SID, nesting or AD permission checks.

At widths up to 600 pixels, each group shows its name and description above a row containing the membership status and actions. Status and button labels stay on one line; long group names wrap within the available width.

Adding an ordinary managed group (other than the ANAS administrator role group) executes directly. Removals, account creation, administrator profile changes, reset and unlock use an in-page operation summary. System-group additions require confirmation; managed groups with domain risk retain personal domain credentials and one-use confirmation. Pages and write requests provide no operation reason or note. Write APIs reject the removed `reason` field. Audit still records the action, target, authority and result; historical records are retained. Cancel and close perform no write; native browser alert/confirm/prompt calls are not used.

Adding a person to, or removing one from, the ANAS administrator role group (including groups that inherit the role through nesting) requires real authentication within five minutes, an in-page confirmation and a time-limited one-use parameter confirmation, without another password prompt. The role manages every person and application and, when anasd enables `trusted_proxy`, maps to the console owner. After confirmation the portal's scoped group writer still performs the membership change; domain administration need not be enabled. The audit rule is `platform_admin_confirmed`.

Domain confirmation prepares once and requires a one-use `proof` bound to the session, complete parameters and directory GUIDs. The server rejects replaced objects, changed parameters, expiry and replay.

Language and category controls retain native select semantics with consistent text padding and arrow placement, including keyboard and narrow-screen use.

Ordinary user operations and ANAS administrator role changes reuse real authentication within five minutes. Role changes retain an in-page, one-use confirmation without another password prompt. System/OS privilege groups and protected-account operations still require the operator’s own domain password and native AD rights for each request. Personal password changes still need the old password. Sign-out offers a homepage link, retaining retries and an unconfirmed status if IAM logout fails. Cross-application observations and limits are recorded in plan §19.


### Current-browser logout cleanup

After removing its local session, the portal signs out of native IAM and cleans up older Nextcloud and Immich browser sessions through the fixed `/.well-known/anas/browser-logout` path at each app origin. The existing portal process serves this path. Targets are trusted native modules on the same HTTPS site and port; short-lived signed requests and exact origin/window/nonce message checks protect the bridge. External catalog entries cannot supply arbitrary executable logout requests.

Business catalog filtering remains strict. The approved independent protocol exception contains only origins, fixed paths, and logout-only random capabilities, including hidden or no-longer-authorized applications. Native cookies and API responses stay in the app frame; only completion status is messaged to the portal. Unavailable APIs, timeouts, or valid identities remain unconfirmed. Partial results offer a CSRF-protected retry and a homepage link. There is no username-wide device revocation. See the paired plan for native-host acceptance and app-initiated integration progress.


The fixed native return `/signed-out?native=1` may anonymously read the same minimal logout protocol metadata, as explicitly approved. Business catalog and asset authorization are unchanged. Ordinary anonymous home responses do not publish app origins; a home with the explicit-logout marker and the native return page allow fixed bridge origins for CSRF-protected retries after reload. Cross-site navigations and clients without Fetch Metadata require an in-page continue action; same-site native returns continue automatically using anonymous CSRF sessions.

Reloading the exit page discards cached results and returns to applications when bootstrap confirms a new portal login. Anonymous sessions retain partial results and retry controls. Cached results cannot override current authentication.

When a native IAM backchannel revokes the portal session between bootstrap and completion, the UI refreshes CSRF and retries once only after an explicit 403 `csrf_rejected`, before any logout effect. Repeated rejection, 5xx and network-unknown outcomes are not replayed. This recovery never applies to profile, password, account creation or group writes.

### Application icon themes

`theme` still selects system/light/dark; the independent account preference `icon_theme` selects artwork, with an empty value following the site default. Built-in `original` preserves source icons; `soft` provides minimal geometric artwork. Personal choices never change the IAM. `application_catalog.icon_theme` freezes the global default into the existing shared catalog that the IAM and the portal share.

Current ANAS administrators can import and export data themes at `#/admin/themes`. Import requires CSRF and recent authentication; it makes a theme globally selectable without changing preferences or running apply. `anas.application-theme/v1` accepts names, allowed hexadecimal color tokens, PNG bytes and attribution only. Arbitrary CSS/scripts/SVG/remote images and unknown fields are rejected. Each source is a square 512–2048px PNG of at most 2MiB; a package allows 128 images and 32MiB, while the private library allows eight imported themes and 32MiB in total. Text/background pairs require at least 4.5:1 contrast.

`GET /api/themes` returns presentation information without an application inventory. `GET /api/assets/{name}/{size}?theme=ID` checks current application access before serving themed artwork. Missing images retain originals; unavailable choices fall back to the site default with a settings notice. `GET /api/themes/{id}/export` restricts full packages to administrators; a configured global theme absent from the writable library is not downloadable. Private `themes/*.json` uses 0700 directories, 0600 files, atomic writes and restart loading. Conflicting IDs are never overwritten; corrupt files remain preserved and unselectable.

See the [theme guide](/en/guide/application-themes) for provenance and configuration. Added validation commands are `node scripts/application-themes.mjs --check`, `go test ./internal/apptheme ./internal/appcatalog ./modules/user_portal/portal` and `node --test test-env/playwright/application-themes.test.mjs`. Cross-module plan records remain authoritative for real-host acceptance.

### Native IAM appearance and password entry

Portal sign-in passes the resolved current color mode to the IAM as `theme=dark/default`; system mode is resolved on click, without live synchronization of already-open IAM tabs. A `hidden: true` portal branding entry supplies a 512px rounded logo for sign-in and reauthentication without adding a visible self-link or access groups.
The fixed portal `/#/recover` page verifies the old/temporary password before writing AD, without any additional IAM directory grant. The Casdoor sign-in page's first/expired-password link and the AUTHUX-R-005 failed-bind guidance were removed with the Casdoor Module (2026-12-06); whether LLNG provides an equivalent entry awaits user confirmation.

### Login details for backends without IAM

Module administration entries with an explicit local credential declaration can show “Get login details”. The portal filters `credentials_available` using current IAM application policy, directory admission groups and the ANAS administrator role. Ordinary users, IAM entries, external entries and entries without a credential declaration do not receive the action. `POST /api/apps/{name}/credentials` checks these conditions again, along with same-origin CSRF and real authentication within the existing five-minute window. Expired proof uses the existing in-page own-password verification without an additional domain-operation confirmation.

The feature is disabled by default. Enable it by supplying all three settings:

| Setting | Content |
| --- | --- |
| `service_api_url` | The anasd HTTPS origin, such as `https://anasd.example.net:8443`, without a path, user information or query |
| `service_api_workspace` | The workspace ID authorized by anasd |
| `service_api_credentials_dir` | This portal client's dedicated token directory on the host, matching the delivery directory registered in anasd; never mount the whole `/run` tree |

Before initial enablement, anasd must create the dedicated client directory with its permissions. Compose is forbidden from creating a configured directory, avoiding a Docker-created path that conflicts with anasd security checks. Compose mounts the dedicated directory read-only at `/run/anas/service-client`. The `token` file contains the complete bearer credential and is reread on every service call. When disabled, the read-only mount uses `${ANAS_MODULE_RUNTIME_STATE_PATH}/disabled-client` with only an empty disabled marker. Rendering and restoration generate this runtime file, leaving portal storage initialization to the container. The directory and file must be readable by portal UID/GID 65532 and inaccessible to other users. anasd maintains the token; the portal never writes it. An existing directory with no token does not prevent portal startup: credential requests fail temporarily and automatically recover once the file is published. Service tokens never enter the browser, application catalog, preferences, audit records or module environment values.

The portal verifies anasd TLS with its existing CA bundle and calls `POST /api/v1/service/workspaces/{workspace}/applications/{application}/credentials` with the bearer token, current actor anchor and a random request ID. Redirects are forbidden. A 401 permits exactly one retry only if rereading the file yields a different token. Network, TLS, service rejection and unreadable-file failures return a generic unavailable response without upstream error bodies; backend passwords are not cached. anasd controls the client's API and resource scope, while the portal controls user authorization.

A durable intent precedes retrieval. Before returning credentials, the portal rechecks the session, directory role and IAM permissions and durably records the result. Failure at either step prevents disclosure. The `application.credentials.read` audit action records the actor, application, request ID and outcome only. Separate buttons copy username and password; passwords are masked by default. Close, in-page navigation and logout clear the inputs, and delayed responses cannot recreate the dialog. Copied clipboard values remain under the user's control.

Local validation uses `go test ./modules/user_portal/portal ./modules/user_portal/hook` and `node --test test-env/playwright/user-portal-credentials.test.mjs`. The latter runs the production UI against mock APIs; it does not establish real-host, anasd or backend acceptance.

LLNG portal logout uses the discovery `end_session_endpoint`. `POST /api/logout` first destroys
the local session, then returns a browser navigation containing `client_id`, the original verified
`id_token_hint`, the exactly registered `/oidc/logout-callback`, and a random state. The existing
bounded one-time flow store binds state to a separate Secure/HttpOnly cookie. Expired, wrong-browser,
wrong-purpose and replayed callbacks cannot confirm central logout. The callback never creates a
login session. The UI displays the server-confirmed result; returning without a callback leaves a
partial result that can be retried. IAM unavailability cannot prevent local logout. ID tokens remain in memory and are used only as the standard
logout hint; they do not enter persistent state, logs or audit records.

The completion message confirms only the listed results; it does not claim logout for unlisted applications or applications without a notification receiver.

Candidate managed mail wiring: after Samba explicitly enables directory mail with a complete limits policy and a separate creator identity, the Hook fixes portal account creation to the prepared creator and rejects conflicting custom bindings. The portal receives conflict-check policy only; the mail service receives the address writer in its private identity binding. Startup copies read-only host input into a current-owner 0600 file before configuration loading and the existing privilege drop. A private empty input clears the old runtime copy when disabled; runtime_restore reconstructs it. DAC_OVERRIDE permits root bootstrap to read the host 0600 input; requests still run as UID 65532. The portal depends on generic OIDC capability without a mandatory IAM Module. Automatic Samba bootstrap, both actual providers, formal container wiring and business deployment remain unverified.


Formal startup checks the fixed DATA mount through its opened descriptor. It accepts a root-owned directory without group/other write access or an existing UID 65532 directory with mode 0700, hands the root mount and private child stores to UID/GID 65532, then drops privileges. Core creates the mount as root:0700; handing over only the audit child leaves it unreachable after the drop. Foreign owners, shared-writable mounts and exposed existing stores fail closed. Unknown files are not recursively changed. Native startup and root-container permission results belong in the root plan.

### Mail address conflicts during account creation

With mail management enabled, the creation page uses the administrator-only `GET /api/users/mail-conflict?username=...` to inspect the complete derived address. It includes AD address claims and legacy `mail`/SMTP `proxyAddresses`; failed reads report an unknown result, never availability. This read does not reserve or release an address. Final account creation still performs the directory reservation election.



The page shows the address type and permitted ownership details, offers another username or an authorized maintenance link in a new tab, and rereads occupancy on request and each submission. Primary, retained and protected addresses, pending operations and people outside the managed OU cannot obtain a maintenance choice. Removing an alias retains ownership. This lookup and its maintenance link do not implement the explicit administrator transfer required by MAILMOD-R-068.

The personal mail-management view can expose the authorized mail Module's HTTPS Go entry from the existing application catalog. Current IAM/AD application access and module provenance are required; another person's administrative view does not receive the actor's own mail entry. Opening the service neither issues mailbox credentials nor changes directory mail_ready:false. Go remains responsible for current mailbox readiness and Webmail handoff. No new server credential, cross-service readiness cache or CORS surface is introduced.


### Automatic IAM session check and mail ownership

Anonymous entry and an in-page 401 refresh the anonymous binding, then open `/login?check=1&frame=<random nonce>` in a hidden iframe using the existing authorization-code flow with `prompt=none`. The main document stays in place and resumes its target route after success. One-use state, a separate browser-binding Cookie, nonce, PKCE, token verification and IAM/directory admission remain enforced. The original `auth_time` is retained.

The iframe callback stages its verified result for 30 seconds without creating a login session. Only this result document permits same-origin framing; business pages continue to deny framing. Messages carry only a protocol, correlation nonce and status. The waiting parent verifies origin, source window and nonce, then calls `POST /api/login-check/complete` with its original anonymous session and CSRF token. Confirmation rereads IAM/directory admission, atomically consumes the same result and rotates the session. Backchannel revocation also removes staged results. Expired, signed-out or manually replaced sessions cannot confirm it, and a late callback without parent confirmation cannot sign the browser in.

Missing IAM sessions or interaction requirements leave manual sign-in available in the same document. Errors, blocked frames and a 20-second timeout offer retry without an automatic top-level fallback. Leaving, opening recovery or choosing manual sign-in removes the frame, listeners and timer and aborts pending requests. Manual sign-in and reauthentication retain their native top-level authorization flow. The previous top-level silent entry remains compatible but is no longer used for automatic checks. Authentication loss or a changed identity clears the previous application catalog, preferences and dialogs; late responses from the previous authentication cannot overwrite the current view.

Checking, failure and retry messages appear inside the login card, after the sign-in and password-recovery controls. They do not use the page's top notification bar or move those controls. Changing the interface language preserves the current check message.

Existing portal sessions, sign-out results and password recovery do not initiate this check. The hidden check retains the current parent route; legacy top-level flows retain the existing per-tab return validation. Real browser session checks passed on ln with the fixed-source Casdoor runtime and the current LLNG 2.23.4 build on 2026-10-30. The paired [acceptance plan](../dev-docs/plans/archived/iam-session-check.md) records source baselines, retries and scope; complete Mail downstream and Core deployment acceptance remain in the Mail plan.

Address management now belongs to the mail service. The portal no longer exposes `GET/POST /api/mail` or `GET/POST /api/users/{anchor}/mail`, and its account navigation has no mail-management tab. It retains the read-only primary address and administrator-only creation conflict checks. Conflict links open the mail service; ordinary creation still performs atomic directory ownership checks; the separate transfer coordinator performs explicitly authorized account creation only after Mail withdraws the old ownership and transfers the claim. Portal runtime configuration contains policy only and rejects address-writer credentials. Regenerate both module bindings together during upgrade; the mail service receives the restricted address writer in its private identity binding.


## Background sign-out presentation

The summary and dismiss button occupy separate columns; details and retry use the full card width. Application names and statuses wrap in separate columns. Account confirmation definition-list styles are isolated from transient feedback.

Sign-out immediately clears visible personal data and uses history.replaceState to show anonymous `/` in the same document, keeping native cleanup iframes alive. A fixed corner card does not move page controls or take focus. It shows a summary and expandable results using Portal, Single sign-on and fixed product names such as Immich/Nextcloud, without private names or descriptions from hidden catalog entries. Only native identity rechecks confirm completion. Network errors/timeouts are unknown; a verified surviving session is failed. Dismissing the card does not cancel cleanup. Retries skip confirmed IAM/application targets and refresh the local CSRF session for new tickets. LLNG retains its standard top-level logout and restores the receipt on return.

Explicit logout sets a same-origin HttpOnly/Secure/SameSite suppression marker, lasting 30 days or until explicit login; bootstrap exposes silent_login_allowed. Login flows bind to their prior session and rotate it atomically. Replaced sessions cannot access APIs; until their original expiry their CSRF binding may only revoke successors in the same browser family, covering callback/logout races. Tabs share logout intent and reject stale responses. BFcache restoration clears personal DOM before checking current state.

The sessionStorage receipt expires within 10 minutes and contains only an operation ID, expiry, product names and statuses, with no account, URL, ticket or token. Interrupted work becomes unknown. Success fades after 8 seconds; incomplete results can be dismissed or retried. No notification database or push service is required. Deployment and per-requirement acceptance belong in the [topic plan](../../../dev-docs/plans/archived/auth-entry-and-signout.md).


Sign-in, hidden checks and reauthentication pass the current language to IAM as standard `ui_locales`. Anonymous pages accept a `lang` parameter; authenticated account preferences retain priority.


The portal recovery form accepts an expired/change_required reason and shows it in eight languages. The reason query is not authentication or permission evidence. Existing /api/password/recover CSRF, rate limits, directory-state rereads, old-password verification and auditing stay unchanged. Users sign in normally after changing the password.

The restricted recovery page can prefill an editable username from the `username` query parameter (up to 64 characters, without control characters). All password fields remain empty, password parameters in the URL are ignored, and the user must re-enter the old password for directory verification.

Pinning uses the existing preferences endpoint and updates only star states and the pinned section after saving. It does not rebuild the workspace or fetch the application catalog; search text, category selection, existing cards, focus and scroll position are preserved. A failed save restores the star state and shows the error.

Ordinary portal logout with LLNG requests session-scoped `sid` notifications, preserving independent browsers. Directory security revocation forwarded from a reauthentication client remains subject-scoped for its parent application; a child sid never identifies a parent session.

## Dedicated account creation for address transfer

The separate `/mail-transfer` page and `POST /api/mail-transfers`, `POST /api/mail-transfers/{id}/authorize`, and `GET /api/mail-transfers/{id}` manage this controller's persisted preparation and explicit consent. Ordinary `/api/users` gains no release-address or conflict-bypass option. PrepareAccount only prepares the exact new owner's pending mailbox and creation operation; it cannot take the old address. The fixed `/internal/mail-address-transfer/{action}` machine entry accepts a purpose-specific one-use Core ticket and canonical body, with no browser cookie, Origin or forwarded Authorization.

If the username or UPN is taken, preparation is refused before any directory write: `POST /api/mail-transfers` returns `409 username_unavailable`, and the journal records `unknown`/`prepare`/`conflict` without recovery readback. Replaying the same operation returns 409 again, and the machine `inspect` entry answers `409 preparation_refused`. The page asks for another username and clears that preparation ID. Other preparation failures may have partially written and remain outcome-unknown; failed readback returns `503 observation_unavailable`.

On the browser `authorize` endpoint, `confirmed:false` renews the session authority for at most 90 seconds, only while no review exists. This supports recovery after expiry, a Portal restart or an unknown preparation result, and is not confirmation. `confirmed:true` requires an existing review and binds its full digest. Once a review is bound, `confirmed:false` cannot replace the authority. Both requests check the current session, CSRF, person permissions, configuration and operation version. Before binding, the page shows **Continue authorization**; afterward it shows the full tuple and confirmation button. After a stale-version conflict, the operator must read the current state and select confirmation again. The service-to-service `review` action binds the tuple; `authorize` only verifies it.

Portal consumes Mail's forward ticket through normal HTTPS Core using its own current service grant. Before every actual LDAP write, its separate reverse grant obtains an exact `authority` ticket and calls the fixed trusted Mail origin. Tickets bind both services, workspace, action, body digest and original expiry; they establish no person permission. Portal independently rechecks the actual session/family/generation, IAM identity, stable directory GUID, current administration/creation permission and recent authentication. Mail's callback uses the server-held original operation/effect session to reread current authority, configuration, epoch and explicit consent. Proofs last at most five seconds and original consent at most ninety; slow requests cannot extend them.

Only Portal's private configuration contains CreateBind. The journal uses existing securefs private directories/files, exclusive locks and canonical fsynced append records, bounded to 1024 operations, 64 revisions each and 32 MiB. External I/O holds no journal lock. It stores non-password intent, the complete review, directory identities and stages, never the random initial password or service token. A started stage is durable before effects. Only the atomic `StartCreation` winner may perform the single User Add. Lost Add responses or process restart become unknown; exact reads of intent, owner, binary anchor, GUID, mailbox, creation operation and original transfer history are required before further confirmation. Add is never retried.

Real LDAP retains ten-second dial, bind and per-operation timeouts; request/original-authority expiry closes the connection. Dedicated request/write limits are prepare 260/265 seconds, browser read/authorize 65/70, peer inspect/recover 180/185, authorize 85/90 and commit 540/545. Actual effects are additionally clamped to the original ninety-second consent. OIDC calls retain ten seconds each; current-authority verification is bounded to sixty seconds, reverse Core issue to ten and the Mail callback to forty-five. Every write is checked separately. A long outer limit is not renewed permission. Other existing sixty-second endpoints remain unchanged.

The page displays the exact server tuple and step outcomes in eight languages, accepts no proof/pass fields, and disables further writes after an invalid or uncertain response until saved state is read. Directory completion does not establish Mail readiness, first activation or public verification. New T116 components, controlled UI and actual PostgreSQL/cross-service/AD acceptance are recorded separately; candidate implementation or older account-creation success does not close R068.
