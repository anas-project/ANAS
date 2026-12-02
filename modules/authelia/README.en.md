# Authelia

Select `identity.iam.oidc_provider: authelia` for OIDC applications using Samba AD. Select a separate `identity.iam.saml_provider` for SAML applications. This module is developing.

<!-- generated:module-facts:start -->
| Item | Value |
| --- | --- |
| Module | `authelia` |
| Version / revision | `4.39.28-r1` |
| Status | `developing` |
| Category | `identity` |
| Runtime | `compose` |
<!-- generated:module-facts:end -->

## All configuration parameters

This inventory comes from the current `module.yml` and `anas config list`. The environment key is the rendered module-private key, not the preferred configuration interface.

| Path | Type | Constraints | Default | Default source | Environment | Input required | Must resolve | Sensitive | Editability | Effect | Purpose |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `authelia.domain_prefix` | string | — | `authelia` | `static` | `AUTHELIA_DOMAIN_PREFIX` | no | no | no | yes | `container_recreate` | Subdomain for the OIDC issuer. |
