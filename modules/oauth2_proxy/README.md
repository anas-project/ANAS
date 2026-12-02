# OAuth2 Proxy

为没有登录能力的服务提供 OIDC ForwardAuth 门禁。

## 快速信息

<!-- generated:module-facts:start -->
| 项目 | 值 |
| --- | --- |
| Module | `oauth2_proxy` |
| 版本 / revision | `7.15.3-r6` |
| 状态 | `release` |
| 类别 | `identity` |
| 运行时 | `compose` |
<!-- generated:module-facts:end -->

## 依赖的 Module、Capability 与 Contract

| 依赖 | 类型 | 接口/版本 |
| --- | --- | --- |
| `traefik` | Module | — |
| `iam` | Capability | `oidc` |
| `forward_auth` | 提供 Capability | `http` |

## 最简配置

```yaml
modules:
  oauth2_proxy: {}
```

本 Module 还要求在部署级选择 IAM Provider，例如：

```yaml
identity:
  iam:
    provider: llng
```

## 身份、用户与 Group

自身不保存人员用户。它作为 OIDC Consumer 登录所选 IAM，只放行管理员组的成员。

**放行哪些 Group 不是参数。** 这道门后面全是管理界面，所以答案固定为 `platform_admin` 角色，
Hook 把它解析成目录里管理员组的真实名称（`SAMBA_DC_ADMIN_GROUP_NAME`，没有目录 Module 时回落到
契约名 `Admins`）。做成可配置意味着一次修改同时放宽所有受这道门保护的服务——包括 Adminer——而且
没有任何提示。要让某个入口对非管理员开放，应扩展应用目录的 `audience` 词汇，而不是改宽这道门。

候选 bootstrap 增加持久撤权、标准后台通知及本地优先的 IAM 退出；使用一次性回跳状态，IAM 故障时不伪报统一退出完成。不增加服务或用户目录副本。正式镜像和真实业务路由验收仍待完成，当前不能据此计为双向登出验收通过。

| 能力 | 当前声明 |
| --- | --- |
| Directory / LDAPS | 不支持/不适用 |
| IAM | oidc |
| Group | `platform_admin` 角色（派生，不可配置） |
| 目录密码回写 | 不支持/不适用 |

当前没有通用的 `anas user/group/password` 子命令。目录型 Module 会按自身机制自动同步；用户、Group 和目录密码应在 Samba AD/LAM 或具备受限 LDAPS password-writeback 的应用中管理，不能用 `anas config set` 或 `env.<KEY>` 冒充目录操作。

### 目录属性变更说明

**匹配键**：不保存人员账户；撤权文件保存身份/会话的摘要引用、到期和截止点，
不建账号，也没有数据库。它把每次请求验证过的 ID Token `sub` 原样放进
`X-Anas-Identity-Subject` 响应头，交给后端；是否、以及如何把这个值持久化，由后端决定。

因此本章的每一行都要分三层回答（`DIRKEY-R-011` 不允许以"由 IAM 负责"打发，也不允许把网关能力
投影为后端能力）：**IAM**（准入与会话）、**网关**（Cookie）、**后端**（应用自己的状态）。
ANAS 控制台是当前唯一的后端，它的匹配键是 `sha256(issuer ‖ sub)`，只用作内部 principal id。

| 目录侧变更 | 网关与后端的行为 | 证据 |
| --- | --- | --- |
| `sAMAccountName` 改变 | 摘要引用不随登录名改变。控制台的 principal id 由 `issuer` 与 `sub` 派生，Provider 的 `sub` 稳定时改名不产生新 principal；当前 LLNG 的 `sub` 为永久 anchor，改名不改变 principal 和作业归属；旧版本登录名 subject 的历史风险仍需单独迁移 | principal id 的构成：`已验证`，入口 `internal/consoleauth/job_owner_test.go` 的 `TestJobOwnerProxyIsLocallyBoundAndNeverRenews`；各 Provider 的 `sub` 形态：`推断` |
| `mail` 改变 | 不参与任何环节。网关设 `--email-domain=*` 不做域限制，控制台不读 email | `已验证`（Compose 参数与 `internal/api/httpapi/proxy_authorizer.go` 均不消费 email） |
| `displayName` 与其他 profile 属性 | 不消费，不保存 | `已验证`（同上） |
| 直接或递归组成员变更 | 每次 ForwardAuth 仍校验签名 ID token 的管理员组。候选接收 IAM 已签撤权通知后，在 token TTL 内也拒绝旧会话；策略通知沿用原截止点，后端自身状态单独验证 | 每请求校验和真实签名/JWKS 单测通过；当前 Provider/真实业务路由矩阵待验收 |
| 账号停用 | 候选在 IAM 通知确认后拒绝旧网关 Cookie，重启保留。后端的自身 session 不由此自动删除 | 单元通过，真实目录→IAM→业务路由待验收 |
| 账号删除 | 同上。网关与控制台都没有应用内资产——控制台的作业归属按 principal id 记录，原 principal 失效后这些作业只能由新的 owner 接管 | `推断` |
| 标识符回收再分配 | 当前 ANAS IAM 的永久 anchor 区分新旧身份；摘要引用不取可回收登录名。旧版本的登录名 subject 须按既有迁移要求处理 | 身份与会话实现/单元；本轮真实 Provider 矩阵待验收 |

**兜底路径**——上表每一行"无自动路径"对应的运维动作：

1. 需要立即切断某位管理员时，**在 IAM 侧撤销其会话并把人移出管理员组**，随后确认通知已确认、旧 Cookie 在实际业务入口被拒绝；未验收组合不能仅凭新接收端代码宣称撤权完成；
2. 撤权后检查 ANAS 控制台是否有归属于该 principal 的未完成作业，必要时改派；
3. 本 Module 没有本地恢复账号，也不应为撤权而暴露受保护服务——故障时恢复 IAM。

## 管理员登录与 IAM 故障恢复

没有本地管理员或 IAM 故障绕过账号。故障时应恢复 IAM，而不是暴露受保护服务。

本 Module 没有声明由 `anas admin local` 管理的账号；`credential` 和 `rotate` 对它不可用。

## 数据库支持

本 Module 不消费或提供关系数据库 Contract。

## 所有可用配置参数

以下清单来自当前 `module.yml` 和 `anas config list`。`环境变量` 是渲染后的 Module 私有键；不要把它当成首选配置接口。

| 路径 | 类型 | 约束 | 默认值 | 默认来源 | 环境变量 | 输入必填 | 必须解析 | 敏感 | 可编辑性 | 影响 | 作用 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `oauth2_proxy.console_proxy_enabled` | bool | — | `false` | `static` | `OAUTH2_PROXY_CONSOLE_PROXY_ENABLED` | 否 | 否 | 否 | 是 | `container_recreate` | 是否发布受 OIDC 与 mTLS 保护的 ANAS 控制台路由 |
| `oauth2_proxy.console_proxy_port` | int | `1..65535` | `8443` | `static` | `OAUTH2_PROXY_CONSOLE_PROXY_PORT` | 否 | 否 | 否 | 是 | `container_recreate` | anasd 受信代理监听端口 |
| `oauth2_proxy.domain_prefix` | string | — | `auth-gate` | `static` | `OAUTH2_PROXY_DOMAIN_PREFIX` | 否 | 否 | 否 | 是 | `container_recreate` | 服务域名前缀 |
| `oauth2_proxy.iam_protocol` | enum (`auto`, `oidc`) | — | `auto` | `static` | `OAUTH2_PROXY_IAM_PROTOCOL` | 否 | 否 | 否 | 是 | `container_recreate` | IAM 登录协议 |

### 查询和修改

```bash
anas config list oauth2_proxy -w /srv/anas
anas config explain oauth2_proxy.domain_prefix
anas config plan -w /srv/anas
```

`editable=false` 的参数不能用普通 `config set` 完成；表中的专用流程名称是生命周期声明，不保证存在同名通用子命令。原始 `env.<KEY>` 仅是兼容逃生口，不能用来轮换应用内部密码。

## ANAS 控制台受信代理

设置 `oauth2_proxy.console_proxy_enabled: true` 后，Hook 发布 `https://anas.<base_domain>:<TRAEFIK_BASE_PORT>`、现有 `ANAS_FORWARD_AUTH_*` 中间件和 `ANAS_CONSOLE_MTLS` transport，后端指向宿主的 `console_proxy_port`。默认关闭，避免在 `anasd` 的 mTLS client CA、SPKI allowlist 与精确 Traefik 源 IP 尚未配置时提前发布入口。

oauth2-proxy 本体只监听容器 loopback `4181`；包装进程分别暴露浏览器/callback bridge `4180` 和仅供 Traefik ForwardAuth 的 identity bridge `4182`。两条 bridge 都删除请求携带的 ANAS 身份头。只有 identity bridge 会从 oauth2-proxy 已验证响应中的 bearer ID token 读取固定 issuer、subject、`auth_time`、`exp` 和管理员组，再覆盖输出七个 `X-Anas-Identity-*` Header；原 assertion 不写日志或 Secret Store。`anasd` 不是 OIDC 客户端，也不接收 IdP 密码。

## 存储、备份与验证

持久数据应随 workspace 的 snapshot/backup 一起保护。数据库 Consumer 还必须备份所绑定的数据库 Resource；生成 Secret 和本地管理员状态也必须与数据保持同一恢复点。

```bash
anas plan -c /srv/anas/config.yml
anas config list oauth2_proxy -w /srv/anas
anas status -w /srv/anas
```

## 当前限制

它只负责入口门禁，不负责被保护应用内部的角色授权。

## 技术文档

密码存储、环境作用域、Hook、网络、Resource 和测试细节见[技术文档](docs/technical.md)。

<!-- generated:localization:start -->
## 时区与语言 / Timezone and language

> 本节由 `localization.yml` 生成；请勿手工编辑。 / Generated from `localization.yml`; do not edit manually.

- Module version / 版本：`7.15.3-r6`（reviewed 2026-08-13）
- Timezone / 时区：`container` — oauth2-proxy receives TZ for process and log timestamps.
- Language scope / 语言范围：oauth2-proxy built-in error and sign-in pages
- Selection / 选择方式：`fixed`
- ANAS global defaults / 全局默认：`default_language=not_consumed`; `default_locale=not_consumed`
- Upstream format / 上游格式：none
- Fallback / 回退：Built-in pages are English; protected applications manage their own language.
- Supported languages / 支持语言（1）：`en`

Evidence / 证据：

- [v7.15.3 — built-in page templates without locale resources](https://github.com/oauth2-proxy/oauth2-proxy/tree/v7.15.3)
<!-- generated:localization:end -->
