# Unreleased

## Fixed

- Contract alignment for LLNG (r16): a new upstream patch `0001-oidc-authorization-sid.patch` (+43/−7 lines) gives every authorization its own `sid`, kept on refresh, and refuses new code exchanges for a session once its logout starts; IAM logout and directory revocation notify each authorization separately, so revoking one application leaves other applications in the same browser session alone and an old retry never ends a later authorization of the same application. Failed ordinary logouts join dirwatch's existing durable queue and are retried with backoff, re-signed each time.A user who authorizes any application through LLNG is registered as a policy recipient of every negotiated CAEP application, so policy revocation also reaches those the user never signed in to through LLNG.

- Align LLNG (r15) with the [IAM logout and revocation contract](../../../docs/en/architecture/iam-logout-revocation.md): render rejects registrations mapping `sub` to anything but the directory anchor, and CAEP registrations lacking `sub:anasIdentityAnchor:1` or with `OIDC_LOGOUT_SESSION_REQUIRED` other than `false`; ordinary logout to every back-channel receiver carries `sid`; code exchange and refresh re-check directory status and application admission; policy `event_timestamp` is integer seconds (rounded up); the directory cursor advances once the plan is durable, a failing receiver is retried with backoff from 5 s up to 5 min, and the health file adds the oldest pending time and last error class.

- Fix generic SAML attribute mapping: read the directory session field and emit the client-declared attribute name. Compute roles in native per-SP macros from current directory groups and clear obsolete SP macros when rebuilding registrations.

- Add negotiated CAEP policy notifications and durable recipients for credentials that outlive central sessions; preserve ordinary sid isolation and the original cutoff during delivery retries. Full LLNG-to-Immich acceptance remains pending.

- Build LLNG on amd64 and arm64 using checksum-pinned official 2.23.4 packages and a fixed Debian multi-architecture base, preserving the upstream entrypoint, defaults and existing authentication extensions.
- Fix portal HTTP 500 caused by unprivileged workers reading root-private sealed account policies; project policies through native LLNG configuration and install the readable palette inside the container.
- Pass configuration mutations through stdin to the pinned native CLI in-process, keeping signing keys and OIDC client secrets out of OS arguments and native error output.

Defer full Portal loading until the directory worker runs, keeping periodic health probes lightweight without changing readiness conditions.
