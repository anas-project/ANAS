# NetBird

尚未完成的 WireGuard overlay 网络 Module。

> [!WARNING]
> 当前生命周期为 `developing`，仅用于开发和验证，不属于推荐生产部署。

LLNG、Casdoor 与 Authelia 当前都拒绝注册 NetBird。r7 复核后，固定 0.76.1 不会把 anchor 投影到普通用户 URL（`DIRKEY-R-010`）；LLNG 的拒绝理由改为目录管理员角色映射与撤权边界缺失（`LLNG-READY-R-003`），详见下文《撤权边界》。

## 快速信息

<!-- generated:module-facts:start -->
| 项目 | 值 |
| --- | --- |
| Module | `netbird` |
| 版本 / revision | `0.76.1-r7` |
| 状态 | `developing` |
| 类别 | `network` |
| 运行时 | `compose` |
<!-- generated:module-facts:end -->

## 依赖的 Module、Capability 与 Contract

| 依赖 | 类型 | 接口/版本 |
| --- | --- | --- |
| `traefik` | Module | — |
| `eturnal` | Module | — |
| `iam` | Capability | `oidc` |

## 最简配置

```yaml
modules:
  netbird: {}
```

本 Module 还要求在部署级选择 IAM Provider，例如：

```yaml
identity:
  iam:
    provider: llng
```

## 身份、用户与 Group

声明为 OIDC Consumer，并需要应用 Group，但管理员角色映射仍是发布阻塞项：固定 0.76.1
没有按 claim 授予角色的能力，**首个登录 NetBird 的已准入用户成为 owner**，之后的用户是普通
`user` 且默认需 NetBird 管理员审批（新账户的 `UserApprovalRequired` 默认开启）。目录 `Admins`
组不会成为 NetBird 管理员。部署后应由预定管理员第一个登录。

固定 Dashboard `2.90.9` 从 discovery 读取 logout endpoint 并发起 RP logout，但没有标准 IAM→Dashboard 通知 endpoint。ANAS 只在浏览器矩阵验证 `state`、本地 session 先失效和中央 session 结束后升级为“应用发起登出”；当前为“上游支持、待接入”，不声明后台双向登出。

| 能力 | 当前声明 |
| --- | --- |
| Directory / LDAPS | 不支持/不适用 |
| IAM | oidc |
| Group | `APP_netbird` / `APP_all` |
| 目录密码回写 | 不支持/不适用 |

当前没有通用的 `anas user/group/password` 子命令。目录型 Module 会按自身机制自动同步；用户、Group 和目录密码应在 Samba AD/LAM 或具备受限 LDAPS password-writeback 的应用中管理，不能用 `anas config set` 或 `env.<KEY>` 冒充目录操作。

### 目录属性变更说明

**匹配键：OIDC `sub` = `anasIdentityAnchor`。** Hook 以必需属性 `sub:anasIdentityAnchor:1` 显式请求
anchor（Provider 无法提供时登录失败，不回退到用户名），management 的 `AuthUserIDClaim` 设为
`sub`，NetBird 用它作为自己的用户 id。Dashboard 与 `netbird up` 的 SSO 登录都把 ID Token 交给
management（`NETBIRD_TOKEN_SOURCE=idToken`、PKCE `UseIDToken=true`）：LLNG 的 access token 不是
JWT，而 ID Token 的 `aud` 就是 client id，且带 anchor `sub` 与 `name`/`email`。

**anchor 投影（`DIRKEY-R-010`）**：普通 `user` 角色在固定版本没有个人访问令牌权限，Dashboard 的
「普通用户受限视图」（新账户默认开启）也隐藏带用户 id 的个人设置页，因此 anchor 只出现在管理员视图
的 URL 与 API 路径（`/team/user?id=…`、`/api/users/{id}/…`）和 API 响应体中。**管理员不得在
Settings 关闭“Restrict dashboard for regular users”**，关闭后普通用户的个人设置页 URL 会带上 anchor。

| 目录侧变更 | NetBird 的行为 | 证据 |
| --- | --- | --- |
| `sAMAccountName` 改变 | `sub` 是 anchor，不变；仍是同一 NetBird 用户及其 peer 与组 | 源码调用路径 `已验证`；实机 `待验收` |
| `mail` 改变 | `email` 只在 NetBird 首次建用户时写入，之后登录不刷新；不参与账号绑定 | 源码 `已验证`（只在建用户时读取 JWT 的 `email`/`name`） |
| `displayName` 与其他 profile 属性 | 同上，显示名停留在首次登录时的值 | 源码 `已验证` |
| 直接或递归组成员变更 | 只影响 IAM 准入（`APP_netbird`/`APP_all`/管理员组）。NetBird 的 group、访问策略与角色由 NetBird 自己的数据库拥有，目录组不投影进去 | 不投影：`已验证`；准入：`推断` |
| 账号停用、删除或撤出应用组 | 见下方《撤权边界》：新登录被拒；已有 Dashboard 令牌、SSO peer 在各自有效期内继续可用；setup-key peer 与个人访问令牌不受影响 | 源码 `已验证`；实机 `待验收` |
| 标识符回收再分配 | 新目录对象得到新的 anchor，新人得到新的 NetBird 用户，不会接上旧用户（fail-closed） | `推断` |

#### 撤权边界

| 凭据 | 目录停用或撤组后 | 依据 |
| --- | --- | --- |
| 新登录 | IAM 拒绝签发 ID Token，Dashboard 与 SSO peer 登录都失败 | IAM 准入规则 |
| Dashboard 已有会话 | 无后台通知接收端；management 只校验 ID Token 签名与有效期。IAM 中央会话被撤销后，静默续期失败，会话最迟在 ID Token 过期时结束 | 无 receiver：`已验证` |
| SSO 登录的 peer | 在账户的 peer 登录有效期（新账户默认开启、24 小时）到期后须重新 SSO，届时被 IAM 拒绝 | 源码 `已验证` |
| setup key 加入的 peer | 不归属个人用户，不会过期，隧道持续可用 | 源码 `已验证` |
| 个人访问令牌（PAT） | 仅 owner/admin/network_admin 可创建，有效期最长 365 天，目录撤权不影响 | 源码 `已验证` |
| 服务账号令牌 | 与目录用户无关，由 NetBird 管理员管理 | 设计如此 |

NetBird 固定版本没有 OIDC back-channel/front-channel 接收端，也没有按目录状态封禁用户的接口，
故不登记 `OIDC_LOGOUT_URI`。自动撤权需要补丁版 management 或新增同步服务，尚未实施。

**兜底路径**——目录停用、删除或撤组后的运维动作：

1. 在 NetBird Dashboard 的 Users 页**封禁（Block）该用户**：上游会同时拒绝其 Dashboard 与 PAT 请求，
   并使其全部 SSO peer 登录过期、断开隧道。被撤权的若是管理员，还要删除其个人访问令牌；
2. 撤销该用户创建或使用的 setup key，删除不再需要的 setup-key peer；
3. 需要保留的 peer 先转移给接手人或服务账号；组撤权要立即生效时，另行修改 NetBird 访问策略。

## 管理员登录与 IAM 故障恢复

没有受支持的私有恢复管理员。IAM 故障时没有文档化的绕过入口。

本 Module 没有声明由 `anas admin local` 管理的账号；`credential` 和 `rotate` 对它不可用。

## 数据库支持

本 Module 不消费或提供关系数据库 Contract。

## 所有可用配置参数

以下清单来自当前 `module.yml` 和 `anas config list`。`环境变量` 是渲染后的 Module 私有键；不要把它当成首选配置接口。

| 路径 | 类型 | 约束 | 默认值 | 默认来源 | 环境变量 | 输入必填 | 必须解析 | 敏感 | 可编辑性 | 影响 | 作用 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `netbird.domain_prefix` | string | — | `netbird` | `static` | `NETBIRD_DOMAIN_PREFIX` | 否 | 否 | 否 | 是 | `container_recreate` | 服务域名前缀 |
| `netbird.iam_protocol` | enum (`auto`, `oidc`) | — | `auto` | `static` | `NETBIRD_IAM_PROTOCOL` | 否 | 否 | 否 | 是 | `container_recreate` | IAM 登录协议 |

### 查询和修改

```bash
anas config list netbird -w /srv/anas
anas config explain netbird.iam_protocol
anas config set netbird.iam_protocol oidc -w /srv/anas
anas config plan -w /srv/anas
```

`editable=false` 的参数不能用普通 `config set` 完成；表中的专用流程名称是生命周期声明，不保证存在同名通用子命令。原始 `env.<KEY>` 仅是兼容逃生口，不能用来轮换应用内部密码。

## 存储、备份与验证

持久数据应随 workspace 的 snapshot/backup 一起保护。数据库 Consumer 还必须备份所绑定的数据库 Resource；生成 Secret 和本地管理员状态也必须与数据保持同一恢复点。

`TURN_SECRET` 通过 `credentials.consumes` 显式绑定到 `eturnal.secret`。Runner 只有在 Eturnal 的
credential ready barrier 验证成功后才启动 NetBird；本 Module 不拥有或自行轮换该值。

```bash
anas plan -c /srv/anas/config.yml
anas config list netbird -w /srv/anas
anas status -w /srv/anas
```

## 当前限制

状态为 `developing`，不属于推荐部署。

## 技术文档

密码存储、环境作用域、Hook、网络、Resource 和测试细节见[技术文档](docs/technical.md)。

<!-- generated:localization:start -->
## 时区与语言 / Timezone and language

> 本节由 `localization.yml` 生成；请勿手工编辑。 / Generated from `localization.yml`; do not edit manually.

- Module version / 版本：`0.76.1-r7`（reviewed 2026-08-13）
- Timezone / 时区：`partial` — Dashboard, signal, and management receive the module environment; the relay service does not currently receive TZ.
- Language scope / 语言范围：NetBird Dashboard v2.90.9
- Selection / 选择方式：`fixed`
- ANAS global defaults / 全局默认：`default_language=not_consumed`; `default_locale=not_consumed`
- Upstream format / 上游格式：none
- Fallback / 回退：English is the only Dashboard language in the fixed source version.
- Supported languages / 支持语言（1）：`en`
- Notes / 说明：NetBird desktop client's i18n package is a different component and must not be used to claim Dashboard languages.

Evidence / 证据：

- [v2.90.9 — source tree contains no locale, i18n, or translation resources](https://github.com/netbirdio/dashboard/tree/v2.90.9)
<!-- generated:localization:end -->
