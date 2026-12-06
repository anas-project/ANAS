# Unreleased

### Removed

- Remove SAML sign-in; only OIDC is supported. Change a former `iam_protocol: saml` setting to `oidc` or `auto`; after upgrade the startup task disables a leftover `user_saml`.

### Fixed

- Nextcloud r13: returning from Nextcloud after a portal or IAM sign-out no longer fails with 403 when requests still in flight from the old page overwrite the server session. The one-time state now lives only in a five-minute signed cookie; within that time the same browser can replay the callback, which only repeats the local redirect (accepted residual risk).

- Preserve chunks committed by a successful retry when an older upload request fails later, preventing missing chunks and a final assembly 400.

- Use the pinned OIDC app's environment input for its client secret, and pass the LDAP password through stdin to the native console command instead of OS arguments.

- Clear the Nextcloud session before unified logout, validate one-time callbacks, and retain local sign-out with a bounded retry when the identity service is unavailable.

- On a fresh install, wait for upstream setup to finish before applying system settings. Verify the SHA-256 of pinned app packages and fail readiness if the logout extension cannot be copied or enabled.

- Disable PHP tracing JIT on ARM64 to avoid stalled web requests while retaining OPcache bytecode caching.
