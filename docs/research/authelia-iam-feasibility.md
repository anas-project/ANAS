---
created: 2026-11-28
updated: 2026-12-02
evidence_as_of: 2026-12-02
---

# Authelia 作为 ANAS IAM Module 的可行性

Authelia 可以承担 OIDC。现有 Runner 已支持按协议选 IAM，也允许同一个双协议 IAM 承担两者。Authelia 缺少 SAML IdP，不能承担 SAML 绑定。固定版可以通过官方 CLI 预设已知用户的 OIDC 主体标识符；自动为新目录用户按永久锚点签发主体需要额外处理。当前开发版采用版本固定的补丁。验证基线与发布缺项见[实施计划](../../modules/authelia/dev-docs/plans/authelia-oidc.md)。

## 当前内置 Module

本次核对 29 份 `module.yml` 的 capability、配置枚举和生效协议。下表中的间接登录项依赖其上游服务完成认证。

| 用途 | Module | 协议 |
| --- | --- | --- |
| 直接消费 IAM 的应用 | bookkeeping、forgejo、gopeed、immich、mail、meshcentral、netbird、nextcloud、oauth2_proxy、user_portal、vikunja | 11 项均只声明 OIDC；保留 `auto` 的应用也只会绑定 OIDC |
| IAM Provider | casdoor、llng | 声明 OIDC 和 SAML |
| IAM Provider 候选 | authelia | 只声明 OIDC |
| 无直接 IAM 绑定 | ai_agent、collabora、ddns_go、ddns_updater、eturnal、freeradius、incus、lam、lego、mariadb、postgres、samba_dc、samba_fs、traefik、versitygw | 无直接协议选择 |

仅有 OIDC 消费方时可指定 `identity.iam.oidc_provider: authelia`。含必需 SAML 的扩展 Module 时，配置 `identity.iam.saml_provider` 指向提供 SAML 的 IAM；缺少该配置或将其指向 Authelia 都会报错。两个槽位也可共用 Casdoor 或 LLNG。SAML 与 OIDC 分开指定时各有自己的客户端注册、会话和端点。现有全局和应用配置规则见[IAM capability 设计](../architecture/iam-capability-design.md)。

## 为什么研究主体补丁

OIDC 的 `sub` 标识用户，应用通常连同签发者 `iss` 保存它来关联已有账号。ANAS 的 DIRKEY-R-008 要求 `sub` 等于 Samba 永久锚点的 UUID 文本 `anasIdentityAnchor`。普通 OIDC 登录、发一个额外的同值 claim 都不足以证明此项。更换 issuer 后的账号迁移另行验证。[目录身份键要求](../../dev-docs/requirements/directory-identity-key.md)

| 上游讨论 | 官方答复及与 ANAS 的关系 |
| --- | --- |
| [#2313，Nextcloud 既有 LDAP 用户](https://github.com/authelia/authelia/issues/2313) | 已有用户以 LDAP 的 entryUUID 关联，切换登录方式会影响原账号。维护者当时建议处理应用侧用户映射或迁移。该讨论早于 Authelia 现行的 opaque UUID 行为。 |
| [#2798，默认主体格式](https://github.com/authelia/authelia/issues/2798) | 维护者确认 `sub` 是不透明的 UUID v4。人类可读登录名另由 `preferred_username` 表达。 |
| [#11091，声明式设置用户标识](https://github.com/authelia/authelia/issues/11091) | 已以 **not planned** 关闭。成员说明用户映射是数据库状态，建议多数据中心复制数据库。维护者指出可用官方 CLI 导入、导出和管理标识，并应保留不同客户端之间的主体隔离。议题针对将映射写入用户配置，并提及 LDAP。上游尚未对本次较窄的 LDAP 使用场景作出决定。 |

固定版 `v4.39.28` 可以使用 `authelia storage user identifiers add <规范用户名> --identifier <UUID>` 提前为某个用户写入 UUID v4 映射，也支持导入。CLI 校验 UUID 版本。固定版候选同样只接受规范的 UUID v4，既有目录若含其他版本的锚点，应保留原值并先核对兼容性。目录用户名可配置为永久锚点，同时 `users_filter` 允许用户输入普通 AD 登录名。这避免改名引起存储键变化。配置参考和固定版实现中未发现把新用户的公共 `sub` 自动设成某个 LDAP 属性的选项。仅用官方 CLI 自动化需要在首次登录前为每个新用户建映射，并处理导入时序和历史冲突。[官方 CLI](https://www.authelia.com/reference/cli/authelia/authelia_storage_user_identifiers_add/)、[固定版 OIDC 存储](https://github.com/authelia/authelia/blob/v4.39.28/internal/oidc/store.go)、[OIDC 配置参考](https://www.authelia.com/configuration/identity-providers/openid-connect/provider/)

## 维护与兼容边界

上游候选仅增加显式选择的公共主体生成方式：当 LDAP 的规范用户名本身就是不可变、不可回收的 UUID v4 时，用它写入现有数据库映射。默认行为及按客户端分区生成的 pairwise 主体保持各自语义。已有公共映射与目录锚点冲突时阻止签发，须先核对原用户归属。ANAS 对用户名与分组 claim 的按应用投影保存在另一份本地补丁中。

Authelia 的 SAML IdP 还在路线图中。OIDC 能力表也列出登出协议缺口。新用户登录、老用户改名、应用旧会话撤销以及跨 issuer 迁移分别验收。开发版的成功登录不能覆盖应用的双向登出、目录事件撤权和备份恢复门禁。[OIDC 支持表](https://www.authelia.com/integration/openid-connect/introduction/)、[SAML 路线图](https://www.authelia.com/roadmap/planning/security-assertion-markup-language-saml-2.0-identity-provider/)、[双向登出要求](../../dev-docs/requirements/module-iam-bidirectional-logout.md)
