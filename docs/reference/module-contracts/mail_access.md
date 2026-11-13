> 本页由 Contract 根目录 README 生成，请勿直接编辑。

# Mail Access Webhook API

`mail_access/webhook` 登记接收模块、交付应用凭据，并提供发现与用户订阅配置。登记不授予邮箱访问：两端的可信身份域与 anchor 相同只说明是同一人，用户在 Mail 保存邮箱和过滤条件才建立订阅；不另弹出授权页面。

当前候选已实现登记、用户订阅、签名投递、完整正文／附件／MIME 取件、分页、遗漏恢复与撤销，正式安装和记账集成已有部分实测。完整需求矩阵仍在验收，不据局部结果视为已发布。IMAP 和通用整箱主动读取独立延后。

<!-- generated:contract-reference:start -->
## 生成的 Contract 参考

> 本节由 `contract.yml`、schemas、Module manifests 与 `documentation.yml` 生成，请勿手工编辑。

- Version / 版本：`1.0.0`
- Status / 状态：`partial`（reviewed 2026-11-03）
- Interfaces / 接口：`webhook`
- Resource identity / 资源标识：`consumer`, `resource_id`
- Resource schema / 资源 Schema：`schemas/resource.yml`

### Operations / 操作

| Operation | Required | Request schema | Result schema |
| --- | --- | --- | --- |
| `ensure` | `true` | `schemas/request.yml` | `schemas/result.yml` |
| `inspect` | `true` | `schemas/request.yml` | `schemas/result.yml` |
| `revoke` | `true` | `schemas/request.yml` | `schemas/result.yml` |

### Schemas / 字段

| Schema | Type | Required fields | All fields |
| --- | --- | --- | --- |
| `schemas/request.yml` | `object` | `consumer`, `resource_id`, `provider`, `interface`, `spec` | `consumer`, `interface`, `provider`, `resource_id`, `spec` |
| `schemas/resource.yml` | `object` | `display_name`, `webhook_path`, `configuration_path`, `event_version`, `delivery_modes`, `interfaces`, `required_interfaces`, `supports_history`, `credential`, `deletion_policy` | `configuration_path`, `credential`, `deletion_policy`, `delivery_modes`, `display_name`, `event_version`, `interfaces`, `required_delivery_mode`, `required_interfaces`, `supports_history`, `webhook_path` |
| `schemas/result.yml` | `object` | `application_id`, `application_credential_secret`, `endpoint`, `identity_domain` | `application_credential_secret`, `application_id`, `endpoint`, `identity_domain` |

### 当前 Provider 与 Consumer

| Role | Module | Version constraint | Interface | Implementation |
| --- | --- | --- | --- | --- |
| provider | `mail` | `1.0.0` | `webhook` | `providers/mail_access/provider.yml` |
| consumer | `bookkeeping` | `>=1.0.0 <2.0.0` | `webhook` | - |
<!-- generated:contract-reference:end -->
见[技术说明](./mail_access-technical.md)和[强制接入规范](https://github.com/anas-project/ANAS/blob/master/docs/architecture/mail-access-webhooks.md)。
