# NetBird 技术实现

本文面向 Module 维护者，记录 `netbird` 当前实现、安全边界和验证入口。用户操作见[中文 README](../README.md)。

<!-- generated:module-identity:start -->
> 状态：当前实现；对应 `0.76.1-r7` / `anas.module/v1`.
<!-- generated:module-identity:end -->

## 依赖的 Module、Capability 与 Contract

| 依赖 | 类型 | 接口/版本 |
| --- | --- | --- |
| `traefik` | Module | — |
| `eturnal` | Module | — |
| `iam` | Capability | `oidc` |

## Compose 拓扑

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_dashboard` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-mirror-netbird-dashboard:2.90.9` | `traefik` | 0 |
| `anas_management` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-netbird-management:0.76.1-r7` | `traefik` | 2 |
| `anas_relay` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-mirror-netbird-relay:0.76.1` | `traefik` | 0 |
| `anas_signal` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-mirror-netbird-signal:0.76.1` | `traefik` | 1 |
<!-- generated:compose-topology:end -->

## 配置契约

| 路径 | 类型 | 约束 | 默认值 | 默认来源 | 环境变量 | 输入必填 | 必须解析 | 敏感 | 可编辑性 | 影响 | 作用 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `netbird.domain_prefix` | string | — | `netbird` | `static` | `NETBIRD_DOMAIN_PREFIX` | 否 | 否 | 否 | 是 | `container_recreate` | 服务域名前缀 |
| `netbird.iam_protocol` | enum (`auto`, `oidc`) | — | `auto` | `static` | `NETBIRD_IAM_PROTOCOL` | 否 | 否 | 否 | 是 | `container_recreate` | IAM 登录协议 |

参数库存的权威来源是 `module.yml`；CLI 负责合并默认值、类型、required、环境变量映射、敏感性和变更执行器。技术文档不得另造可设置参数。

## 身份与授权数据流

声明为 OIDC Consumer，并需要应用 Group；管理员角色映射与目录撤权仍是发布阻塞项，LLNG 拒绝注册。

### 登出边界

固定 Dashboard `2.90.9` 的 RP logout 由 discovery endpoint 驱动。统一浏览器矩阵必须验证 `state`、Dashboard 本地 session 先失效、IAM 中央 session 结束且不能静默恢复；通过前只记录“上游支持、待接入”。该版本没有标准 front/back-channel receiver，故不声明 IAM→NetBird。

| 能力 | 当前声明 |
| --- | --- |
| Directory / LDAPS | 不支持/不适用 |
| IAM | oidc |
| Group | `APP_netbird` / `APP_all` |
| 目录密码回写 | 不支持/不适用 |

当前没有通用的 `anas user/group/password` 子命令。目录型 Module 会按自身机制自动同步；用户、Group 和目录密码应在 Samba AD/LAM 或具备受限 LDAPS password-writeback 的应用中管理，不能用 `anas config set` 或 `env.<KEY>` 冒充目录操作。

### 目录属性变更的实现侧

与 README 的《目录属性变更说明》一一对应。

- **身份存在哪张表/哪个字段**：NetBird management 自己的数据存储（`users.id`），值即 ID Token 的
  `sub` = `anasIdentityAnchor`。Module 不持有目录副本，也没有映射表。
- **匹配键怎么配出来的**：`hook/main.go` 发布必需属性 `sub:anasIdentityAnchor:1`，渲染
  `NETBIRD_AUTH_USER_ID_CLAIM=sub`，`management.json.envsubst` 填进 `AuthUserIDClaim`。
- **令牌来源**：固定 `0.76.1` 的 HTTP API 与 gRPC 登录只接受 `aud=AUTH_AUDIENCE` 的 JWT。LLNG 默认签发
  不透明 access token，故 Hook 渲染 `NETBIRD_TOKEN_SOURCE=idToken`（Dashboard）与
  `NETBIRD_AUTH_PKCE_USE_ID_TOKEN=true`（`netbird up` 的 PKCE 流程）。CLI 回调
  `http://localhost:53000` 由同一常量登记到 IAM 并渲染为 `NETBIRD_AUTH_PKCE_REDIRECT_URL`。上游会把
  PKCE 配置（含 client secret）下发给客户端，Dashboard 也在浏览器配置中携带它；该 secret 不能视为保密。
- **每次登录刷新什么**：不刷新。`management/server/account.go` 只在 `NewRegularUser`/`newAccount`
  建用户时读取 JWT 的 `email` 与 `name`；之后的登录只更新最近登录时间。
- **角色**：`newAccount` 让首个用户成为 owner，后续用户为 `user`，新账户默认
  `UserApprovalRequired=true`。上游没有按 claim 授予角色的配置；目录管理员组不投影为 NetBird 角色。
- **撤权经哪个接口**：只有 Provider 侧准入。固定版本没有 IAM→Module 通知 endpoint，management 也不做
  令牌内省。唯一的全面撤权原语是管理员把用户设为 blocked（`PUT /api/users/{id}`）：`user.go` 的
  `SaveOrAddUsers` 会让该用户全部 peer 登录过期，`permissions.ValidateUserPermissions` 拒绝其 JWT 与
  PAT 请求。Module 没有可以调用它的管理员凭据，也没有目录事件来源。
- **peer 与长期凭据**：SSO 加入的 peer 带 `UserID`，受账户 `PeerLoginExpiration`（新账户默认开启、
  24 小时）约束；setup-key peer 的 `UserID` 为空，不过期。PAT 只有 owner/admin/network_admin 角色有
  `modules.Pats` 权限，最长 365 天。
- **对账或事件订阅路径**：没有。

**`DIRKEY-R-010`/`DIRKEY-R-013` 投影结论（2026-12-03 复核固定 `0.76.1` 与 Dashboard `2.90.9` 源码）：
普通用户 URL 无 anchor 投影。** 2026-10-03 的结论认为 `GetAllPATs` 允许普通用户读取自己的令牌，
但它先调用 `ValidateUserPermissions(…, modules.Pats, …)`，而 `permissions/roles/user.go` 的普通
`user` 角色对所有模块都是拒绝；上游集成测试 `Test_PATs_GetAll` 也期望普通用户失败。Dashboard 只在
非受限视图显示个人设置入口 `/team/user?id=<id>`（`UserDropdown.tsx`），新账户默认
`RegularUsersViewBlocked=true`。因此 anchor 只出现在管理员视图的 URL、API 路径和 API 响应体中，
属于 `DIRKEY-R-010` 允许的管理视图。此结论依赖管理员保持该设置开启；关闭后即形成投影。Module 没有
自动强制该设置（需要直接改 management 数据库或补丁版镜像）。本结论是源码调用路径验证，尚无实机 E2E。

**Casdoor 与 LLNG 组合均被拒绝**：缺少目录管理员角色映射，以及 Dashboard 令牌、SSO peer、PAT 的
目录撤权。2026-12-04 在 nans 用 Casdoor 实测（测试副本临时放行，LLNG 下结果相同）：首个应用组用户
以 anchor 成为 owner；目录管理员登录后仍是待审批 `user`，访问被 403；目录撤权后约 9 秒新登录被拒，
但已有 Dashboard ID Token 与 PAT 调用管理 API 仍返回 200，到 ID Token 过期前一直有效；在 NetBird
内手动封禁后两者立即 403。缺口在 NetBird 一侧，与 IAM 提供者无关。补齐需要二选一：

1. 补丁版 management（从固定源码构建）：增加后台退出/CAEP 接收端，在目录撤权事件上以系统身份封禁
   用户、在重新准入登录时解封，并按 claim 同步管理员角色。复杂度高：要维护 Go 源码补丁与构建链，
   并区分普通退出和目录撤权，处理封禁/解封的失败恢复。
2. Module 内新增同步服务：持有 NetBird 服务账号 PAT，订阅目录事件后调用 management API 封禁/解封与
   设置角色。复杂度中到高：新增独立服务、长期管理员凭据与引导流程，且数据分处两地需要对账。

两者都需用户确认后再实施。Casdoor Hook 已改为上述实测理由；Authelia Hook 仍以旧的投影理由拒绝。

## 管理面与 Secret 生命周期

没有受支持的私有恢复管理员。IAM 故障时没有文档化的绕过入口。

本 Module 没有声明由 `anas admin local` 管理的账号；`credential` 和 `rotate` 对它不可用。

### Secret 边界

- `ANAS_IAM_CLIENT__NETBIRD__CLIENT_SECRET`
- `NETBIRD_DATASTORE_ENC_KEY`
- `NETBIRD_RELAY_AUTH_SECRET`
- `TURN_SECRET`

`credentials.consumes` 将 `TURN_SECRET` 显式绑定到 `eturnal.secret`。该声明冻结到 deployment，
并产生 Eturnal→NetBird 激活 edge；NetBird 只消费 candidate/previous 各自的投影，不拥有该凭据，
也不实现它的 reconcile handler。

生成值和 lifecycle-managed 凭据以稳定逻辑键保存在 workspace 的 `.anas/secrets.yml`（`0600`）；它是受权限保护的明文，不是加密保险库。明文不得写入 README、lock、日志或普通 `config list`。本地管理员名称和 Secret 引用保存在不含密码的 `.anas/local-admins.yml`；Hook 只在所需生命周期阶段取得明文。`bcrypt` 类型只向运行配置持久化 hash，`plaintext_on_bootstrap` 类型通过 `.anas/runtime-secrets/local-admins/<module>/<id>.password` 的 `0600` 临时投影交给应用。snapshot/backup 必须把 Secret Store、账号库存和应用数据保持在同一恢复点。

## 数据库支持

本 Module 不消费或提供关系数据库 Contract。

## 环境变量所有权

### 导出

- `ANAS_IAM_CLIENT__NETBIRD__*`

### 显式消费

- `ANAS_TLS_CERTS_DIR`
- `ANAS_TLS_INTERNAL_CA_NAME`
- `NETBIRD_SIGNAL_PORT`
- `SAMBA_DC_ADMIN_GROUP_NAME`
- `SAMBA_DC_APP_FILTER`
- `TRAEFIK_BASE_PORT`
- `TRAEFIK_HOSTNAME`
- `TURN_DOMAIN_PORT`
- `ANAS_IAM_BINDING__NETBIRD__*`
- `TURN_SECRET`

依赖闭包不会自动授予全部环境变量。敏感值只有在所有权或 `config.consumes` 明确允许时才进入该 Module 的 Hook/容器作用域。

## Hook、变更与回滚

- Hook command: `go run ./hook`
- Eturnal 的 credential ready barrier 在本 Module 启动前完成；owner verify 失败时不会启动 NetBird。
- `credential_rotate`、`data_migrate` 和 `immutable` 禁止普通编辑；声明的生命周期操作必须更新应用持久状态。
- 本地管理员轮换只在 Module handler 成功后提交生成 Secret；失败会保留或恢复旧应用凭据。

## 测试与实现位置

- [`main_test.go`](../hook/main_test.go)
- [`module.yml`](../module.yml)
- [`docker-compose.yml`](../docker-compose.yml)

## 真实客户端 IP

Management 容器启动时解析 Traefik 地址，把精确 `/32` 与显式上游代理列表写入 `ReverseProxy.TrustedHTTPProxies`。解析失败会阻止启动，不使用 `TrustedHTTPProxiesCount` 的位置推断，也不信任整个 Docker 私网。Dashboard、Signal 和 Relay 不消费访问 IP，以 Traefik JSON 访问日志为边界记录。

## 当前限制

状态为 `developing`，不属于推荐部署。

## 应用目录

人员入口在 module.yml 的 applications 声明，包含中英文文案、稳定 URL 来源、分类与权限事实。
Runner 生成七档 PNG 和 deployment 目录制品，只有显式消费目录的 IAM Module 获得共享文件。
本地认证入口的目录可见规则不保护目标 URL。原生显示限制与真实会话验收见
[目录设计](/architecture/app-catalog-design)。

### 应用图标来源

应用入口的512px PNG由 `applications.icons.source` 声明。`assets/icon-source.json` 保存官方出处、原件摘要、是否重绘及生成输入；官方原件一同保留。`node scripts/application-themes.mjs --check` 校验来源与原始/简约两套包；修改矢量后用 `--render` 重新生成，不在运行时加载SVG或下载外部图片。全站主题沿用共享应用目录，个人主题只影响门户。
