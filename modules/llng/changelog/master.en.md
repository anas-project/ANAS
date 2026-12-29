# Unreleased

## Added

- The console now links to the sign-in portal and to the LLNG Manager. The links appear after the next deployment.

## Changed

- The sign-in page uses the application catalogue palette. Authentication options wrap on small screens and LLNG handles verification and redirects.
- **Breaking (upgrading from 2.23.2-r9):** the OIDC `sub` changed from the username to the directory anchor `anasIdentityAnchor` (set through `oidcRPMetaDataOptionsUserIDAttr` since r12, mandatory since r15). After the upgrade, applications see a new subject; those that match accounts by `sub` (such as Vikunja) create a new account instead of reusing the old one. An administrator must re-link or merge the old accounts in each application. LLNG configuration, database, central sessions and signing keys are preserved. (User decision 2026-12-07)

## Fixed

- LLNG r21: opening the LLNG Manager or test site while signed out no longer sends you to an unreachable `https://…:80` address after sign-in. The return address now uses the published HTTPS port and omits it when the port is 443. Existing configurations are corrected when the container starts.

- LLNG r17: signing in directly at LLNG returns to the bound portal home; the password login page links to the portal password-change page; the login page follows OIDC `ui_locales`, falling back to English for unsupported languages. Fixed: a later login did not raise the policy-recipient flags, so a user who signed in before dirwatch saw an admin regrant got no revocation sent to CAEP applications such as Immich when demoted again. dirwatch now records a SAML SP (no background logout channel) or a pre-anchor session as a logged limitation after revoking the central session, instead of leaving a pending item that never completes and keeps the health check failing. LLNG now publishes `OIDC_END_SESSION_URL` (the discovery `end_session_endpoint`) for every OIDC consumer, so Immich renders under LLNG with `browser_logout_return_url` set.

- LLNG r19: a must-change or expired user whose account is locked (AD bind 775) no longer sees the LLNG password-change form after entering a valid temporary password; new upstream patch `0002-ad-change-form-bind-codes.patch` opens the form only for bind errors 532/773 and refuses every other failure.

- LLNG r18: after the IAM cookie is lost and the user signs in again, signing out from an application such as Nextcloud no longer stops at the LLNG logout confirmation page: the `id_token_hint` bypass requires only the same user, not that its `sid` belong to the current session (patch `0001-oidc-authorization-sid.patch` changed, so the released r17 is not reused).

- Contract alignment for LLNG (r16): a new upstream patch `0001-oidc-authorization-sid.patch` (+43/−7 lines) gives every authorization its own `sid`, kept on refresh, and refuses new code exchanges for a session once its logout starts; IAM logout and directory revocation notify each authorization separately, so revoking one application leaves other applications in the same browser session alone and an old retry never ends a later authorization of the same application. Failed ordinary logouts join dirwatch's existing durable queue and are retried with backoff, re-signed each time.A user who authorizes any application through LLNG is registered as a policy recipient of every negotiated CAEP application, so policy revocation also reaches those the user never signed in to through LLNG.

- Align LLNG (r15) with the [IAM logout and revocation contract](../../../docs/en/architecture/iam-logout-revocation.md): render rejects registrations mapping `sub` to anything but the directory anchor, and CAEP registrations lacking `sub:anasIdentityAnchor:1` or with `OIDC_LOGOUT_SESSION_REQUIRED` other than `false`; ordinary logout to every back-channel receiver carries `sid`; code exchange and refresh re-check directory status and application admission; policy `event_timestamp` is integer seconds (rounded up); the directory cursor advances once the plan is durable, a failing receiver is retried with backoff from 5 s up to 5 min, and the health file adds the oldest pending time and last error class.

- Fix generic SAML attribute mapping: read the directory session field and emit the client-declared attribute name. Compute roles in native per-SP macros from current directory groups and clear obsolete SP macros when rebuilding registrations.

- Add negotiated CAEP policy notifications and durable recipients for credentials that outlive central sessions; preserve ordinary sid isolation and the original cutoff during delivery retries. Full LLNG-to-Immich acceptance remains pending.

- Build LLNG on amd64 and arm64 using checksum-pinned official 2.23.4 packages and a fixed Debian multi-architecture base, preserving the upstream entrypoint, defaults and existing authentication extensions.
- Fix portal HTTP 500 caused by unprivileged workers reading root-private sealed account policies; project policies through native LLNG configuration and install the readable palette inside the container.
- Pass configuration mutations through stdin to the pinned native CLI in-process, keeping signing keys and OIDC client secrets out of OS arguments and native error output.

Defer full Portal loading until the directory worker runs, keeping periodic health probes lightweight without changing readiness conditions.
