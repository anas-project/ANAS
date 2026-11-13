> This page is generated from the Contract root README. Do not edit it directly.

# Mail Access Webhook API

`mail_access/webhook` registers consumers, delivers application credentials, and exposes discovery and user subscription configuration. Matching trusted identity domains and anchors identifies a person. Saving a mailbox and filters in Mail grants the subscription, without an additional consent popup.

The current candidate implements registration, user subscriptions, signed delivery, complete body/attachment/MIME retrieval, pagination, missing-event recovery and revocation. Formal installation and bookkeeping integration have partial live evidence. The full requirement matrix remains under acceptance; partial results do not establish a release. IMAP and general whole-mailbox reads are separate, deferred interfaces.

<!-- generated:contract-reference:start -->
## Generated contract reference

> Generated from `contract.yml`, schemas, Module manifests, and `documentation.yml`; do not edit this block manually.

- Version / 版本：`1.0.0`
- Status / 状态：`partial`（reviewed 2026-11-03）
- Interfaces / 接口：`webhook`
- Resource identity / 资源标识：`consumer`, `resource_id`
- Resource schema / 资源 Schema：`schemas/resource.yml`

### Operations

| Operation | Required | Request schema | Result schema |
| --- | --- | --- | --- |
| `ensure` | `true` | `schemas/request.yml` | `schemas/result.yml` |
| `inspect` | `true` | `schemas/request.yml` | `schemas/result.yml` |
| `revoke` | `true` | `schemas/request.yml` | `schemas/result.yml` |

### Schemas

| Schema | Type | Required fields | All fields |
| --- | --- | --- | --- |
| `schemas/request.yml` | `object` | `consumer`, `resource_id`, `provider`, `interface`, `spec` | `consumer`, `interface`, `provider`, `resource_id`, `spec` |
| `schemas/resource.yml` | `object` | `display_name`, `webhook_path`, `configuration_path`, `event_version`, `delivery_modes`, `interfaces`, `required_interfaces`, `supports_history`, `credential`, `deletion_policy` | `configuration_path`, `credential`, `deletion_policy`, `delivery_modes`, `display_name`, `event_version`, `interfaces`, `required_delivery_mode`, `required_interfaces`, `supports_history`, `webhook_path` |
| `schemas/result.yml` | `object` | `application_id`, `application_credential_secret`, `endpoint`, `identity_domain` | `application_credential_secret`, `application_id`, `endpoint`, `identity_domain` |

### Current providers and consumers

| Role | Module | Version constraint | Interface | Implementation |
| --- | --- | --- | --- | --- |
| provider | `mail` | `1.0.0` | `webhook` | `providers/mail_access/provider.yml` |
| consumer | `bookkeeping` | `>=1.0.0 <2.0.0` | `webhook` | - |
<!-- generated:contract-reference:end -->
See the [technical guide](./mail_access-technical.md) and [mandatory consumer rules](https://github.com/anas-project/ANAS/blob/master/docs/architecture/mail-access-webhooks.md).
