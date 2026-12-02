# Unreleased

## Fixed

- Fix generic SAML attribute mapping: read the directory session field and emit the client-declared attribute name. Compute roles in native per-SP macros from current directory groups and clear obsolete SP macros when rebuilding registrations.

- Add negotiated CAEP policy notifications and durable recipients for credentials that outlive central sessions; preserve ordinary sid isolation and the original cutoff during delivery retries. Full LLNG-to-Immich acceptance remains pending.

- Build LLNG on amd64 and arm64 using checksum-pinned official 2.23.4 packages and a fixed Debian multi-architecture base, preserving the upstream entrypoint, defaults and existing authentication extensions.
- Fix portal HTTP 500 caused by unprivileged workers reading root-private sealed account policies; project policies through native LLNG configuration and install the readable palette inside the container.
- Pass configuration mutations through stdin to the pinned native CLI in-process, keeping signing keys and OIDC client secrets out of OS arguments and native error output.

Defer full Portal loading until the directory worker runs, keeping periodic health probes lightweight without changing readiness conditions.
