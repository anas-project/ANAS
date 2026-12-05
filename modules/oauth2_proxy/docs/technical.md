# OAuth2 Proxy 技术实现

本文面向 Module 维护者，记录 `oauth2_proxy` 当前实现、安全边界和验证入口。用户操作见[中文 README](../README.md)。

<!-- generated:module-identity:start -->
> 状态：当前实现；对应 `7.15.3-r6` / `anas.module/v1`.
<!-- generated:module-identity:end -->

## 依赖的 Module、Capability 与 Contract

| 依赖 | 类型 | 接口/版本 |
| --- | --- | --- |
| `traefik` | Module | — |
| `iam` | Capability | `oidc` |
| `forward_auth` | 提供 Capability | `http` |

## Compose 拓扑

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_oauth2-proxy` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-oauth2-proxy:7.15.3-r6` | `` | 2 |
<!-- generated:compose-topology:end -->

## 配置契约

| 路径 | 类型 | 约束 | 默认值 | 默认来源 | 环境变量 | 输入必填 | 必须解析 | 敏感 | 可编辑性 | 影响 | 作用 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `oauth2_proxy.console_proxy_enabled` | bool | — | `false` | `static` | `OAUTH2_PROXY_CONSOLE_PROXY_ENABLED` | 否 | 否 | 否 | 是 | `container_recreate` | 是否发布受 OIDC 与 mTLS 保护的 ANAS 控制台路由 |
| `oauth2_proxy.console_proxy_port` | int | `1..65535` | `8443` | `static` | `OAUTH2_PROXY_CONSOLE_PROXY_PORT` | 否 | 否 | 否 | 是 | `container_recreate` | anasd 受信代理监听端口 |
| `oauth2_proxy.domain_prefix` | string | — | `auth-gate` | `static` | `OAUTH2_PROXY_DOMAIN_PREFIX` | 否 | 否 | 否 | 是 | `container_recreate` | 服务域名前缀 |
| `oauth2_proxy.iam_protocol` | enum (`auto`, `oidc`) | — | `auto` | `static` | `OAUTH2_PROXY_IAM_PROTOCOL` | 否 | 否 | 否 | 是 | `container_recreate` | IAM 登录协议 |

参数库存的权威来源是 `module.yml`；CLI 负责合并默认值、类型、required、环境变量映射、敏感性和变更执行器。技术文档不得另造可设置参数。

## 身份与授权数据流

自身不保存人员用户。它作为 OIDC Consumer 登录所选 IAM，只放行管理员组的成员。
注册请求显式要求 `email`、`preferred_username` 和 `groups` 声明；前两者供上游创建登录 session，后者供 bridge
校验解析后的管理员组。Provider 必须从其原生用户/组事实生成这些声明。
三个受管 IAM Adapter 均在签名 ID token 中发布所需声明，网关固定使用这些声明，
关闭可选 userinfo 补查。上游仍要求非空邮箱并拒绝 token 中明确未验证的邮箱；签名、
issuer、nonce 及 bridge 的组和认证时间校验保持启用，缺少必要声明仍拒绝。

**放行哪些 Group 不是参数。** 这道门后面全是管理界面，所以答案固定为 `platform_admin` 角色，
Hook 把它解析成目录里管理员组的真实名称（`SAMBA_DC_ADMIN_GROUP_NAME`，没有目录 Module 时回落到
契约名 `Admins`）。做成可配置意味着一次修改同时放宽所有受这道门保护的服务——包括 Adminer——而且
没有任何提示。用户入口可以使用自身的目录可见规则；这道管理网关仍只接受 platform_admin。

登录回跳白名单绑定 `BASE_DOMAIN` 的子域和 `TRAEFIK_BASE_PORT`，保留原应用的实际 HTTPS 端口。上游 `7.15.3` 的无端口白名单会拒绝显式端口，导致回调落到网关首页；不能用任意端口通配符替代部署端口。

### 登出边界

候选扩展复用同一 bootstrap 进程：先持久撤销当前 Cookie 及已知 sid，再由原生上游清 Cookie，然后携带一次性 state 导航到 IAM 的标准 end-session endpoint。回跳同时核对仅本机 Cookie 和持久的一次性 state；迟到回跳不修改新的登录会话。仍不配置 `backend-logout-url`。IAM 故障时本地撤销先完成，中央退出未收到回跳便不计完成。

`/oauth2/backchannel-logout` 使用仓库已有的 `go-oidc v3.21.0` 验签、issuer/audience/有效期校验，并限制事件、nonce、sid、jti 和签发时间。正常通知仅撤销指定 sid；Provider 协商 CAEP 后，策略通知还要求绑定的 subject 与原事件截止时间，不因重试推进截止点。每次 ForwardAuth 在原生验证之后、交给受保护服务之前检查这些撤权。后端自身 session 仍按其独立契约验收。

私有 JSON 位于工作区的 `data/oauth2_proxy/logout/`，只保存摘要引用、到期时间和策略截止点，不保存用户档案、Cookie 明文或 token。Compose 使用 Runner 提供的 `DATA_PATH` 绑定该目录，缺少路径时拒绝启动。写入以 fsync/原子替换完成后才确认；损坏或持久化失败拒绝请求。入口只为目录设置权限，随即永久降为上游 UID 65532，再进行发现、监听或启动子进程；不增加服务。
| 能力 | 当前声明 |
| --- | --- |
| Directory / LDAPS | 不支持/不适用 |
| IAM | oidc |
| Group | `platform_admin` 角色（派生，不可配置） |
| 目录密码回写 | 不支持/不适用 |

当前没有通用的 `anas user/group/password` 子命令。目录型 Module 会按自身机制自动同步；用户、Group 和目录密码应在 Samba AD/LAM 或具备受限 LDAPS password-writeback 的应用中管理，不能用 `anas config set` 或 `env.<KEY>` 冒充目录操作。

### 目录属性变更的实现侧

与 README 的《目录属性变更说明》一一对应。

- **身份存在哪张表/哪个字段**：网关侧没有。bootstrap（`oauth2_proxy/main.go`）从 oauth2-proxy 返回
  的 ID Token 解出 `iss`、`sub`、`auth_time`、`exp` 与 `groups`/`roles`，校验后写成固定的
  `X-Anas-Identity-*` 响应头，不保存人员档案；新增撤权文件只存摘要引用与截止点。后端侧的持久化在
  `internal/consoleauth`：proxy session 记录保存 `Issuer` 与 `Subject` 两列
  （`internal/consoleauth/state.go`），审计事件保存 `IdentityIssuer`/`IdentitySubject`。
- **匹配键**：`sha256(issuer ‖ "\0" ‖ subject)`，前缀 `oidc:`，见
  `internal/api/httpapi/proxy_authorizer.go` 的 `proxyPrincipal` 与
  `internal/consoleauth/job_owner.go`。取摘要而不是原值，是为了让 principal id 与作业归属键不
  携带任何可识别的目录标签。
- **每次请求重新判定什么**：`iss` 必须等于期望 issuer、`sub` 非空且不含分隔字符、语义角色必须是
  `platform_admin`、目录组必须等于期望组、`exp` 必须晚于 `now` 与 `auth_time`。任一不满足即
  `ErrUnauthenticated`。这不是"登录时判定一次"，而是每个 ForwardAuth 请求都判。
- **主体标识**：Hook 向 IAM 申请 `sub:<SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE>`，ID Token 的 `sub` 即目录 anchor，与撤权通知中的主体一致。Casdoor 的 `sub` 本就固定为 anchor，但它要求开启 CAEP 的应用显式声明这一点，缺少声明时拒绝渲染（2026-12-04 nans 实测发现）。
- **撤权经哪个接口**：候选接收端为 `/oauth2/backchannel-logout`，正常 sid 通知与协商后的 CAEP 策略通知分别处理；原生密码和组准入继续由 IAM 判定。
- **对账或事件订阅路径**：不直接订阅目录；消费 IAM 的已签通知，重启保留撤权。Cookie 归一化按固定上游的[实际加载规则](https://github.com/oauth2-proxy/oauth2-proxy/blob/v7.15.3/pkg/sessions/cookie/session_store.go)处理，分片重组、无关分片和重复名字不能绕过撤权。
- **验收边界**：本地优先、一次性回跳、真实 RSA/JWKS 验签、旧凭据拒绝和持久化状态单测已通过。已在 Linux amd64 的当前 LLNG 与 Adminer 组合验证准入、双向退出、管理员移组、网关重启和 IAM 故障。其他 Provider 和目标架构按各自范围验收。[LLNG 实机记录](../../llng/dev-docs/plans/llng-production-readiness.md#2026-12-03-oauth2-proxy-与-vikunja-接续验收)

**`DIRKEY-R-013` 投影结论：不受影响（`已验证`）。** 主体标识符在这条链路上只出现在两个地方：
HTTP 响应头 `X-Anas-Identity-Subject`（进程间传递，不是用户可见的 URL），以及控制台的 proxy
session 记录与审计事件（内部绑定字段与管理视图，`DIRKEY-R-010` 明确允许）。**principal id 与作业
归属键取的是摘要，不是原值**，因此即使主体标识符变成 anchor，UUID 也不会出现在任何 id、用户名或
URL 路径里。入口：`internal/consoleauth/job_owner_test.go` 的
`TestJobOwnerProxyIsLocallyBoundAndNeverRenews` 直接按 `"oidc:" + hex(sha256(issuer ‖ subject))`
构造期望 actor 并断言匹配；`modules/oauth2_proxy/oauth2_proxy/main_test.go` 断言伪造的
`X-Anas-Identity-Subject` 请求头会被剥除、不可能冒充。

本 Module 因此**不构成 M2 的阻塞项**：`DIRKEY-R-013` 要求逐个 Consumer 验证的投影，在这里已经由
摘要设计排除。

## 管理面与 Secret 生命周期

没有本地管理员或 IAM 故障绕过账号。故障时应恢复 IAM，而不是暴露受保护服务。

本 Module 没有声明由 `anas admin local` 管理的账号；`credential` 和 `rotate` 对它不可用。

### Secret 边界

- `OAUTH2_PROXY_CLIENT_SECRET`
- `OAUTH2_PROXY_COOKIE_SECRET`

生成值和 lifecycle-managed 凭据以稳定逻辑键保存在 workspace 的 `.anas/secrets.yml`（`0600`）；它是受权限保护的明文，不是加密保险库。明文不得写入 README、lock、日志或普通 `config list`。本地管理员名称和 Secret 引用保存在不含密码的 `.anas/local-admins.yml`；Hook 只在所需生命周期阶段取得明文。`bcrypt` 类型只向运行配置持久化 hash，`plaintext_on_bootstrap` 类型通过 `.anas/runtime-secrets/local-admins/<module>/<id>.password` 的 `0600` 临时投影交给应用。snapshot/backup 必须把 Secret Store、账号库存和应用数据保持在同一恢复点。

## 数据库支持

本 Module 不消费或提供关系数据库 Contract。

## 环境变量所有权

### 导出

- `ANAS_FORWARD_AUTH_*`
- `ANAS_PROXY_PLATFORM_ADMIN_GROUP`
- `ANAS_TRAEFIK_ROUTE__ANAS_CONSOLE__*`
- `ANAS_TRAEFIK_SERVERS_TRANSPORT__ANAS_CONSOLE_MTLS__*`
- `ANAS_CONSOLE_PROXY_PUBLIC_URL`
- `ANAS_IAM_CLIENT__OAUTH2_PROXY__*`

### 显式消费

- `ANAS_TLS_TRUST_BUNDLE_NAME`
- `TRAEFIK_BASE_PORT`
- `ANAS_IAM_BINDING_*`
- `SAMBA_DC_ADMIN_GROUP_NAME`
- `ANAS_TLS_CERTS_DIR`
- `ANAS_TLS_INTERNAL_CA_NAME`
- `TRAEFIK_FORWARDED_HEADERS_TRUSTED_IPS`

依赖闭包不会自动授予全部环境变量。敏感值只有在所有权或 `config.consumes` 明确允许时才进入该 Module 的 Hook/容器作用域。

## Hook、变更与回滚

- Hook command: `go run ./hook`
- `credential_rotate`、`data_migrate` 和 `immutable` 禁止普通编辑；声明的生命周期操作必须更新应用持久状态。
- 本地管理员轮换只在 Module handler 成功后提交生成 Secret；失败会保留或恢复旧应用凭据。

## 测试与实现位置

- [`main_test.go`](../hook/main_test.go)
- [`main_test.go`](../oauth2_proxy/main_test.go)
- [`module.yml`](../module.yml)
- [`docker-compose.yml`](../docker-compose.yml)

## 控制台身份 bridge 与真实客户端 IP

oauth2-proxy 进程绑定 loopback `4181`；包装进程在 `4180` 处理普通浏览器/callback，在 `4182` 处理 Traefik ForwardAuth。两条 bridge 先删除调用方提交的固定身份头和响应 Authorization。只有 `4182` 在上游返回 2xx 后解析 oauth2-proxy 提供的已验证 ID token，要求 issuer、稳定 subject、数值 `auth_time`/`exp` 和解析后的 `platform_admin` 目录组，再覆盖七个固定 Header。原 bearer assertion 只在请求链内用于绑定 session/step-up，不落盘、不写日志。

ANAS 包装镜像在启动时解析 Traefik 地址，为 oauth2-proxy 信任列表加入精确的 Traefik 地址与内部 `127.0.0.1/32` bridge，并校验可选上游代理 IP/CIDR。r7 的两条外部 bridge 只接受解析出的 Traefik TCP 来源，公开 bridge 另允许本地 `GET /ping` 健康检查。内部回环必须受信，才能让固定上游读取原始转发地址并在登录后回到目标应用；其他容器直接提交转发 Header 会收到 403。解析或校验失败时门禁保持关闭，不信任完整 RFC1918 范围。

## 当前限制

它只负责入口门禁，不负责被保护应用内部的角色授权。

## 应用目录

不发布独立人员卡片；原因声明在 module.yml 的 applications_not_published。该 Module 的服务协议或管理入口由现有集成方使用。

本地退出仅验证固定上游的 Cookie 签名外壳与有效期，不解密凭据；未签 Cookie 不写状态，每个合法 Cookie 只保留一个待回跳槽位。首次受保护访问前退出的 Cookie 在之后被重放时，先持久补充其原生 sid 撤权再拒绝，不能通过刷新变体恢复。
