# Unreleased

## Added

- `identity.iam.oidc_provider` and `identity.iam.saml_provider` select the IAM per protocol, while `identity.iam.provider` still selects one for both; an IAM may now offer only OIDC or only SAML. The lock and plan output record the IAM per protocol, and the console selection page understands the split.

## Fixed

- Give unavailable credential authorities a timed startup window instead of exhausting fast probes too early; preserve short retries for missing credentials and cancellation handling.

- Recognize Perl `.t` traceability markers and implementation digests for native LLNG policy-revocation tests.

- Include inherited Module artifacts in backups without PostgreSQL so an empty-workspace restore can start after repeated deployments.
