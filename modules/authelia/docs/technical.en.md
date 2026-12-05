# Authelia implementation

The provider renders allow groups and callbacks from the OIDC client list supplied by the runner. LDAPS uses a read-only Samba bind account with certificate verification. The directory UUID identifies a user session. Issuer and discovery endpoints are published per binding. Signing, HMAC, session and SQLite encryption keys use the module secret store. Runtime configuration is written with mode 0600. Recovery requires the database and the keys.

## Account binding and current limitations

The build verifies SHA-256 digests for the Authelia 4.39.28 source and web assets. The hook sets `authentication_backend.ldap.attributes.username` to `anasIdentityAnchor`. Users can sign in with their `sAMAccountName`. With `identity_providers.oidc.public_subject_from_uuid_username` enabled, a new public `sub` takes the canonical, lowercase UUID v4 text from that attribute.

Standalone deployments can enable `identity_providers.oidc.preserve_existing_public_subject` to continue issuing the stored public subject for the same canonical username after the switch. ANAS uses the default of `false` to meet its directory anchor requirement. A conflicting stored mapping causes authorization to fail and the record is retained. If changing the LDAP attribute also changes the canonical username, migrate the lookup key to retain the account link. Before switching an existing client, verify its issuer, subject and application account ID, and back up the database and signing keys. Changing `domain_prefix` changes the issuer.

The second patch maps attributes within each client's granted scopes. It publishes the AD login as `preferred_username` and projects the groups configured for the client. A fresh Forgejo registration used a human-readable username. An existing account whose repository URL already contained the directory UUID retained that URL after the upgrade.

Authelia 4.39.28 lacks bidirectional OIDC logout. Removing nested group access denied a new login, but the previous Forgejo cookie still opened the private repository two minutes later. Directory-event revocation remains a release blocker.

<!-- generated:module-identity:start -->
> Status: current implementation; based on `4.39.28-r1` / `anas.module/v1`.
<!-- generated:module-identity:end -->

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_authelia` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-authelia:4.39.28-r1` | `traefik` | 3 |
<!-- generated:compose-topology:end -->

## Configuration contract

| Path | Type | Constraints | Default | Default source | Environment | Input required | Must resolve | Sensitive | Editability | Effect | Purpose |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `authelia.domain_prefix` | string | — | `authelia` | `static` | `AUTHELIA_DOMAIN_PREFIX` | no | no | no | yes | `container_recreate` | Subdomain for the OIDC issuer. |
