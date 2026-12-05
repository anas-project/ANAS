# Authelia 技术实现

Provider 按 Runner 下发的 OIDC 消费方清单渲染应用准入组和回调。LDAPS 校验证书，使用 Samba 只读 bind 账号。以永久目录 UUID 识别会话，按应用发布通用 issuer 和 discovery。私钥、HMAC、会话和 SQLite 加密密钥保存在 Module secret store，启动配置以 0600 写入私有运行目录。备份需包含密钥与 SQLite 数据库。

## 账号绑定与已知限制

服务基于 Authelia 4.39.28。构建时验证上游源包和 Web 资源的 SHA-256。Hook 将 `authentication_backend.ldap.attributes.username` 设为 `anasIdentityAnchor`，用户仍可用 `sAMAccountName` 登录。`identity_providers.oidc.public_subject_from_uuid_username` 启用后，新用户的公共 `sub` 直接取该属性的标准小写 UUID v4 文本。

补丁的 `identity_providers.oidc.preserve_existing_public_subject` 允许独立部署在切换时继续签发同一规范用户名的旧公共 `sub`。ANAS 使用默认值 `false`，以满足目录锚点要求；旧映射与锚点冲突时拒绝授权并保留记录。若更换 LDAP 属性也改变了规范用户名，必须另行迁移查找键才能关联旧映射。首次切换前应核对应用保存的 issuer、subject 和应用账号 ID，备份原数据库与签名密钥。修改 `domain_prefix` 会改变 issuer。

第二份补丁在每个客户端已获准的 scope 内映射指定属性，让 `preferred_username` 来自 AD 登录名，`groups` 遵守该客户端的投影。新 Forgejo 用户已验证使用人类可读的用户名。既有 Forgejo 账号若在原版下已把锚点用作仓库路径，升级会保留该路径。

上游固定版缺少 OIDC 双向登出。隔离测试中，移出嵌套准入组会阻止新登录，但原 Forgejo Cookie 在两分钟后仍能读取私有仓库。开发版未达到目录事件撤权的发布要求。

<!-- generated:module-identity:start -->
> 状态：当前实现；对应 `4.39.28-r1` / `anas.module/v1`.
<!-- generated:module-identity:end -->

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_authelia` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-authelia:4.39.28-r1` | `traefik` | 3 |
<!-- generated:compose-topology:end -->

## 配置契约

| 路径 | 类型 | 约束 | 默认值 | 默认来源 | 环境变量 | 输入必填 | 必须解析 | 敏感 | 可编辑性 | 影响 | 作用 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `authelia.domain_prefix` | string | — | `authelia` | `static` | `AUTHELIA_DOMAIN_PREFIX` | 否 | 否 | 否 | 是 | `container_recreate` | OIDC 服务子域名。 |
