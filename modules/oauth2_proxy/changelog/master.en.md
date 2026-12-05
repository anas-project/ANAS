# master

- Add standard OIDC back-channel and local-first logout in the existing bootstrap, with exact sid targeting, one-time callbacks and independent-session isolation.
- Negotiate CAEP policy revocation and persist hashed references with the original event cutoff; synthetic regressions cover retries, restart and new grants.
- Reuse the repository's pinned go-oidc 3.21.0 verifier and drop to UID 65532 after preparing private state. No service is added. Formal-image and real Provider/protected-route acceptance remain pending.
- Explicitly declare the directory anchor as the OIDC `sub` that revocation notices are matched against; fixes Casdoor refusing to render when Adminer is enabled because that claim was missing.
