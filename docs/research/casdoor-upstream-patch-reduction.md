---
doc_type: research
created: 2026-12-05
updated: 2026-12-05
evidence_as_of: 2026-12-05
---

# Casdoor 上游升级与补丁缩减

结论：升级 Casdoor 能删掉或缩小约一到三成的补丁行数，但撤权相关的核心补丁（0005、0006、0007、0012）
在任何上游版本都没有对应实现，必须保留。只用标准协议无法满足 ANAS 的目录撤权需求。
可选的升级目标是 **v4.29.0**（2026-11-15）：它是最后一个全部 Apache 2.0 许可的版本，已包含本文用到的
全部上游新能力。v4.30.0 起（含最新 v4.34.0）所有构建都含企业许可代码，ANAS 分发打过补丁的镜像存在许可证
冲突，不建议采用。

本文只做源码比对，没有构建镜像，也没有实机验证。

## 1. 比对对象与方法

- 当前固定：上游 commit `1ee6deb8`（2026-08-06，镜像标为 `3.143.0`），叠加
  `modules/casdoor/casdoor/patches/` 下 14 个补丁，共约 1720 行新增。
- 候选：v4.34.0（2026-12-04，最新）与 v4.29.0（2026-11-15）。
- 方法：逐个补丁在 v4.34.0 源码副本上 `patch --dry-run -p1`，再按文件和行号核对上游是否已有同等行为；
  随后核对 v4.29.0 是否同样具备这些上游能力。补丁未在 v4.29.0 上试打。

## 2. 许可证边界

2026-11-18 上游提交 “move the commercial and enterprise edition code into ee/ under the Casdoor Enterprise
License”，把企业功能移入 `ee/` 与 `web/src/ee/`，改用 Casdoor Enterprise License。

- v4.34.0 的核心代码直接 import `ee`（`main.go`、`controllers/auth.go` 的登录路径、`object/token_jwt.go` 等），
  没有构建标签可以排除，**去掉 `ee/` 无法编译**。
- 该许可证允许不带 License Key 在生产运行官方构建（§2(b)），但只允许原样再分发整个 Casdoor（§3(b)），
  并禁止把企业代码“作为另一产品的一部分”提供（§4(b)）。ANAS 构建并发布打过补丁的 Casdoor 镜像，
  与这些条款存在冲突。这是技术层面的判断，不是法律意见。
- v4.29.0 没有 `ee/` 目录，根 `LICENSE` 为 Apache 2.0；付费功能只以 `edition.Require` 拒绝保存，
  与 ANAS 使用的功能无关。

## 3. 逐补丁结论

“上游覆盖”指 v4.34.0；v4.29.0 已核对具备同样的上游能力（`quoteColumn`、`Token.SessionId`、`auth_time`、
网页端 `prompt=none`、带 `sid` 的后台退出、`TerminateUserAccess`、`claimSyncCycle`、`Setting.HeadHtml`）。

| 补丁 | 作用 | 上游覆盖 | 升级后处理 | v4.34.0 试打 |
|---|---|---|---|---|
| 0001 saml-directory-attributes（3 行） | SAML 属性占位符 `$user.displayName`、`$user.externalId` | 部分：已有 displayName | 缩为 1 行 | 无上下文行，会打错位置，需重写 |
| 0002 oidc-session-logout（113 行） | 会话 `sid`、按 `sid` 发后台退出、Logout Token `exp` | 基本完整（`object/token_logout.go`、`object/token.go:54`） | 删除；可选补“整行删除会话时通知” | 失败 |
| 0003 logout-delivery-logging（24 行） | 投递各环节日志 | 部分：POST 失败和非 2xx 已记录 | 缩为约 4 行 | 部分失败 |
| 0004 postgres-token-user-filter（5 行） | PostgreSQL 下给 `user` 列加引号 | 完整（`quoteColumn`） | 删除 | 失败（已修） |
| 0005 directory-subject（75 行） | `sub`、UserInfo、Logout Token、SAML NameID 统一取目录 anchor | 无：上游 `sub` 固定为 Casdoor `user.Id`，LDAP 同步不设置 `user.Id` | 基本全部保留 | 部分失败 |
| 0006 directory-revocation（467 行） | 每次授权独立 `sid`、换码与刷新时复查权限、目录撤权准备/撤销/投递三段式及 API | 部分：只在用户被禁用或删除时一次性通知全部应用，无重试、无持久化、不按应用组撤权 | 保留主体，改写到上游 `Token.SessionId` 与通知函数上 | 失败（hunk 错序） |
| 0007 trusted-role-policy-revocation（78 行） | 目录组到角色 claim、按应用开启的 CAEP `session-revoked` 事件与原事件时间 | 无 | 全部保留 | 失败 |
| 0008 oidc-authentication-time（109 行） | `auth_time` 签发、刷新保留、防自定义属性覆盖 | 大部分；刷新会丢 `auth_time`，自定义属性可覆盖 | 缩为刷新保留与防覆盖两处 | 失败 |
| 0009 ldap-user-sync-serialization（93 行） | LDAP 同步加进程锁，防重复建号 | 部分：只防多节点同时自动同步，API 与自动同步仍可并发 | 保留，适配新签名 | 失败（签名变了） |
| 0010 oidc-silent-authorization（226 行） | 服务端 `prompt=none` 严格处理 | 部分：上游在网页端处理，依赖浏览器执行 JS | 可删（需重新验收静默登录），或保留服务端守卫 | 能打上但编译失败 |
| 0011 ldap-password-state（158 行） | 识别 AD 密码过期/必须改密并回传门户 | 无（上游新的 `SigninError` 可承载，但不解析 AD 诊断码） | 保留；控制器部分可缩小，但门户读取方式要跟着改 | 部分失败 |
| 0012 directory-revocation-retries（57 行） | 用户删除后仍可重试撤销与投递 | 无 | 保留（依赖 0006/0007） | 失败（依赖文件缺失） |
| 0013 portal-entry（164 行） | 根路径与登录入口跳转用户门户 | 无 | 保留 | 可干净打上 |
| 0014 portal-navigation-and-cards（150 行） | 导航守卫脚本、隐藏再认证应用卡片 | 部分：脚本可改存 `Setting.HeadHtml` | 卡片过滤保留；脚本可改为配置 | 部分失败 |

可删或明显缩小：0002、0004、0003、0001、0008，以及可选的 0010 与 0014 脚本部分，确定可减约 210 行（约 12%），
连同可选项约 500 行（约 30%）。其余补丁需要在新版本上重写或改基线，工作量不比现在小。

## 4. 只用标准协议能否撤权

上游新版本身使用标准 OIDC 后台退出（Logout Token 不带 `sid` 即结束该用户全部会话）。它仍不满足 ANAS：

- **触发源不对**：ANAS 用 Casdoor 的 LDAP 提供者自动同步。该同步对已存在用户只更新组和 uid，
  从不设置“禁用”（v4.34.0 `object/ldap_conn.go` `SyncLdapUsers`），所以目录里停用用户不会触发上游的
  `TerminateUserAccess`。
- **AD Syncer 不可用**：上游另有 Active Directory 同步器，会把 AD 停用位映射为禁用并下线用户，
  但它把 `objectGUID` 作为 Casdoor 用户 ID，与 ANAS 规定的永久锚点 `anasIdentityAnchor` 冲突
  （见[自托管开源 IAM 调研](./self-hosted-open-source-iam-research.md)）。
- **无按应用撤权**：移出 `APP_x` 组只应撤销该应用，上游只有“禁用或删除用户”一种触发。
- **不能区分原因**：用户自己“全部退出”与被目录撤权发出的令牌相同，应用无法据此同时撤销 API Key、
  分享链接等非会话凭据。这正是 0007 加 CAEP 事件字段的原因。
- **只投递一次**：上游失败即丢弃，无重试和持久状态。

完整 SSF（OpenID 安全事件共享框架）需要 IdP 实现事件流管理与签名事件投递，每个应用实现接收端。
Casdoor 两个版本都没有 SSF 代码；开源 IdP 中只有 Keycloak 在 2026 年 7 月加入实验性发送端，
标注不得用于生产。ANAS 接入的应用也都没有 SSF 接收端。改走完整 SSF 只会增加补丁。

## 5. 升级的额外风险

- 从 `3.143.0` 到 v4.x 是大版本跨越，前端已从 JS 改为 TSX，需要完整重跑 Casdoor 与全部 Consumer 验收。
- `sid` 含义变化：上游用浏览器会话 ID 的哈希，一个浏览器会话内所有应用共享；0006 是每次授权独立随机值。
  若改用上游语义，按 `sid` 退出的应用需重新验收。
- v4.34.0 对非 `built-in` 组织的后台退出地址禁止回环地址（`util/network.go`），v4.29.0 未核对。
  ANAS 的应用地址需确认不落在回环地址上。
- 补丁仅在 v4.34.0 上试打，v4.29.0 上的实际冲突情况未验证。

## 6. 建议

1. 不升级到 v4.30.0 及以后版本，除非先解决企业许可证与镜像分发的冲突。
2. 若要减少补丁，以 v4.29.0 为目标单独立项：删除 0002、0004，缩小 0001、0003、0008，评估 0010 与 0014
   的配置替代；撤权补丁改基线但不删除。预计复杂度中到高，需要完整重新验收。
3. 若不升级，现状保持不变；当前补丁集合已是满足目录撤权需求的最小改动面。

## 证据

- 上游源码：[casdoor/casdoor](https://github.com/casdoor/casdoor) tag `v4.34.0`、`v4.29.0`，
  commit `1ee6deb8d8f1c64ffb54847fc0e4780b91c34c6e`；企业许可证 `ee/LICENSE`（v4.34.0）。
- 关键文件：`object/token_logout.go`、`object/user.go`（`TerminateUserAccess`、`isUserAccessRevoked`）、
  `object/ldap_conn.go`（`SyncLdapUsers`）、`object/syncer_activedirectory.go`、`object/syncer_sync.go`、
  `routers/static_filter.go`、`object/token_jwt.go`、`object/setting.go`。
- [Keycloak SSF 支持](https://www.keycloak.org/26.7/securing-apps/ssf-support)；
  [OpenID Shared Signals Framework 1.0](https://openid.net/specs/openid-sharedsignals-framework-1_0-final.html)。
- 试打副本与下载的源码只在本机临时目录，未入库。
