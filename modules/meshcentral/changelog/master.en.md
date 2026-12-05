# master

- Add an in-process signed backchannel receiver, durable SID revocation, native cookie/control/relay checks and connection termination. Policy retries retain the original cutoff.
- Revoke local sessions before IAM logout, bind single-use state to the browser, and reject delayed callbacks without ending a newer login. Require Secure cookies, the exact trusted proxy and a two-hour native session lifetime.
- Pin `jose 6.2.4` for JWS/JWKS verification. No additional service is introduced; native acceptance of this candidate is still pending.

- Preserve the discovered logout endpoint and remove per-user TokenSet mutation and sensitive configuration/logout URL logs; fail the build on source drift.
- Explicitly declare the directory anchor as the OIDC `sub`; fixes Casdoor refusing to render without that claim (reproduced and verified by a real render on nans on 2026-12-05).
