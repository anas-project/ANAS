# MeshCentral 技术实现

2026-10-10 Authentik 已移除；下文相关运行记录是旧基线，原脚本已退役。当前保留 LLNG 用例，不继承旧 Provider 结论；Casdoor 与 Authelia Module 已于 2026-12-06 删除。


本文面向 Module 维护者，记录 `meshcentral` 当前实现、安全边界和验证入口。用户操作见[中文 README](../README.md)。

<!-- generated:module-identity:start -->
> 状态：当前实现；对应 `1.2.4-r10` / `anas.module/v1`.
<!-- generated:module-identity:end -->

## 依赖的 Module、Capability 与 Contract

| 依赖 | 类型 | 接口/版本 |
| --- | --- | --- |
| `traefik` | Module | — |
| `samba_dc` | Module | — |
| `iam` | Capability | `oidc` |
| `relational_database` | Contract | `>=1.0.0 <2.0.0`; `postgres, mariadb` |

## Compose 拓扑

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_meshcentral` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-meshcentral:1.2.4-r10` | `db, traefik` | 5 |
<!-- generated:compose-topology:end -->

### OIDC 启动就绪

Entrypoint 在生成运行配置后、启动 MeshCentral 前请求
`MESHCENTRAL_OIDC_DISCOVERY_URL`。只有 metadata 返回 200、issuer 与绑定一致，并包含
authorization、token 和 JWKS 端点时才继续启动。默认最多等待 300 次、每次间隔 2 秒；
超时后进程失败，由 Compose restart policy 重试。这避免 IAM Provider 尚未就绪时触发
MeshCentral 自身的三次 discovery 失败保护，并在该进程生命周期内永久禁用 OIDC。

该等待只在容器启动时执行。运行中服务子进程因数据库断开等原因退出时，MeshCentral 自带的
父进程在容器内直接重新拉起它，不经过 entrypoint，容器也不会重启。因此 `patch-native-oidc.js`
还把上游“三次 discovery 失败后禁用 OIDC”改为以状态 1 退出，由父进程每 5 秒重新拉起，
直到 Provider 就绪。期间健康检查返回失败，恢复后自动转为健康。
`patch-native-oidc.test.js` 覆盖该分支；上游锚点变化时构建失败。

### OIDC-only 强制策略

生成配置固定 `showPasswordLogin=false` 和
`unknownUserRootRedirect=/auth-oidc`。由于上游仅隐藏密码表单，镜像构建还通过
`enforce-oidc-only.js` 修改固定版本的中心密码认证器和 `handleLoginRequest`：当 OIDC
策略存在且密码入口关闭时，所有本地和 LDAP 密码认证均被拒绝，HTTP 密码登录返回
404。补丁只接受精确的上游代码锚点；版本升级导致锚点变化时构建失败，不能静默失去服务端保护。LDAPS 参数仍供后端目录
provisioning 使用，不构成浏览器登录或故障回退入口。

## 配置契约

| 路径 | 类型 | 约束 | 默认值 | 默认来源 | 环境变量 | 输入必填 | 必须解析 | 敏感 | 可编辑性 | 影响 | 作用 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `meshcentral.db_name` | string | — | `meshcentral` | `static` | `MESHCENTRAL_DB_NAME` | 否 | 否 | 否 | 否：`migrate-meshcentral-database` | `data_migrate` | 应用数据库名 |
| `meshcentral.db_type` | enum (`auto`, `postgres`, `mariadb`) | — | `auto` | `static` | `MESHCENTRAL_DB_TYPE` | 否 | 否 | 否 | 否：`migrate-meshcentral-database` | `data_migrate` | 关系数据库类型或自动选择 |
| `meshcentral.domain_prefix` | string | — | `meshcentral` | `static` | `MESHCENTRAL_DOMAIN_PREFIX` | 否 | 否 | 否 | 是 | `container_recreate` | 服务域名前缀 |
| `meshcentral.iam_protocol` | enum (`auto`, `oidc`) | — | `auto` | `static` | `MESHCENTRAL_IAM_PROTOCOL` | 否 | 否 | 否 | 是 | `container_recreate` | IAM 登录协议 |
| `meshcentral.mps_port` | int | `1..65535` | `4433` | `static` | `MESHCENTRAL_MPS_PORT` | 否 | 否 | 否 | 是 | `container_recreate` | MPS 端口 |

参数库存的权威来源是 `module.yml`；CLI 负责合并默认值、类型、required、环境变量映射、敏感性和变更执行器。技术文档不得另造可设置参数。

## 身份与授权数据流

浏览器认证强制使用 OIDC-only；LDAPS 单独负责 users/groups provisioning，不接受本地或 LDAP 密码登录。启用应用过滤时，`APP_meshcentral`、`APP_all` 或管理员组可访问，管理员组同时映射 site-admin。

### 登出边界

固定 `1.2.4` 使用上游 RP logout 与已注册 post-logout URI。`server-iam-logout-matrix-e2e.sh` 必须捕获 Provider logout 导航并验证非空 `state`、本地 session 先失效、中央 session 不可静默恢复；通过前只记录“上游支持、待接入”。该版本没有标准 front/back-channel receiver，故不声明 IAM→MeshCentral 或后台双向登出。

| 能力 | 当前声明 |
| --- | --- |
| Directory / LDAPS | ldaps (`users, groups`) |
| IAM | oidc |
| Group | `APP_meshcentral` / `APP_all`；同步 groups |
| 目录密码回写 | 不支持/不适用 |

当前没有通用的 `anas user/group/password` 子命令。目录型 Module 会按自身机制自动同步；用户、Group 和目录密码应在 Samba AD/LAM 或具备受限 LDAPS password-writeback 的应用中管理，不能用 `anas config set` 或 `env.<KEY>` 冒充目录操作。

### 目录属性变更的实现侧

与 README 的《目录属性变更说明》一一对应。

- **身份存在哪张表/哪个字段**：MeshCentral 数据库 `main` 表中 `type = "user"` 的文档，主键 `id` 形如
  `user//~oidc:<anchor>`。没有第二张映射表——**id 本身就是匹配键**。
- **匹配键怎么配出来的**：`meshcentral/configure.js` 把
  `oidc.custom.claims.uuid = SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE`，即让上游用 anchor claim 而不是
  `sub` 构造用户 id；同一文件把 `domain.ldapUserKey` 也设成 anchor，`config.base.json` 里是同一个
  默认值。Module 因此在 `ANAS_IAM_CLIENT__MESHCENTRAL__ATTRIBUTES` 里显式请求 anchor claim，Provider
  无法提供时按 `DIRKEY-R-009` 应 fail closed。
- **每次登录刷新什么**：`name`（显示名）、`email`，以及 `groups` claim 驱动的站点管理员与访问授权
  （`oidc.groups.sync = true`、`revokeAdmin = true`）。**不刷新** id——它按定义不变。
- **撤权经哪个接口**：只有 Provider 侧的准入判定（`oidc.groups.required`）。固定 `1.2.4` 没有
  front-/back-channel logout receiver，因此没有任何能作用于**已有会话**的接口。
- **对账或事件订阅路径**：LDAPS 配置仍在（`domain.auth = "ldap"`、`ldapSyncWithUserGroups`），但
  OIDC-only 补丁关闭了密码登录表单，LDAP 登录路径不可达；它的剩余作用是目录 users/groups
  provisioning。**LDAP 侧建出的账号 id 形式（推测为 `user//~ldap:<anchor>`）未经复核**，两条链路是否
  会落在同一个 id 上因此也未经复核——当前 E2E 只覆盖 OIDC 侧。
- **没有自动路径的地方，技术阻碍是什么**：缺 receiver。上游没有 OIDC back-channel logout endpoint，
  也没有可供外部调用的"按 id 结束会话"API，因此停用一个人之后只能由管理员在 Web 管理界面删除或
  禁用账号。这不是缺不可变 ID（这里恰恰有），是缺撤权接口。

**`DIRKEY-R-013` 投影结论：不受影响，且已经是 M2 的目标形态（`已验证`）。** MeshCentral 读的是
显式的 anchor claim，**根本不读 `sub`**，所以 M2 把主体标识符切成 anchor 对它是无操作。更重要的是，
它已经在运行"anchor 直接作为应用内用户 id"这一形态，是 `DIRKEY-R-010` 的现成实证：anchor 出现在
账号 id 与管理员视图里，不出现在登录名、显示名或普通用户可见的 URL 路径里。入口：
`test-env/scripts/server-authentik-oidc-login-e2e.sh` 与 `server-llng-oidc-login-e2e.sh` 都直接断言
`mesh_user_id == "user//~oidc:$anchor"`，且同一断言在两个不同 Provider 下都成立——这同时证明该 id
不随 Provider 的 `sub` 形态变化。

## 管理面与 Secret 生命周期

没有单独的原生恢复管理员，也没有 `management.local_accounts`。IAM 故障时需要恢复 IAM/目录链路。

| 入口 ID | 地址来源 | 主要认证 |
| --- | --- | --- |
| `web` | `MESHCENTRAL_DOMAIN_FULL` | `iam` |

本 Module 没有声明由 `anas admin local` 管理的账号；`credential` 和 `rotate` 对它不可用。

### Secret 边界

- `MESHCENTRAL_OIDC_CLIENT_SECRET`
- `SAMBA_DC_LDAP_BIND_PASSWORD`

生成值和 lifecycle-managed 凭据以稳定逻辑键保存在 workspace 的 `.anas/secrets.yml`（`0600`）；它是受权限保护的明文，不是加密保险库。明文不得写入 README、lock、日志或普通 `config list`。本地管理员名称和 Secret 引用保存在不含密码的 `.anas/local-admins.yml`；Hook 只在所需生命周期阶段取得明文。`bcrypt` 类型只向运行配置持久化 hash，`plaintext_on_bootstrap` 类型通过 `.anas/runtime-secrets/local-admins/<module>/<id>.password` 的 `0600` 临时投影交给应用。snapshot/backup 必须把 Secret Store、账号库存和应用数据保持在同一恢复点。

## 数据库支持

| 项目 | 值 |
| --- | --- |
| 角色 | Consumer |
| 支持接口 | `postgres`, `mariadb` |
| 默认接口 | `postgres` |
| Resource | `primary_database` |
| 凭据策略 | `generated` |
| 删除策略 | `retain` |

Runner 为本 Module 创建专属数据库、用户和稳定生成凭据。修改 `db_type`/`db_name` 不会迁移现有数据。

## 环境变量所有权

### 导出

- `ANAS_IAM_CLIENT__MESHCENTRAL__*`

### 显式消费

- `ANAS_IAM_BINDING__MESHCENTRAL__*`
- `ANAS_IAM_PORTAL_URL`
- `ANAS_TLS_CERTS_DIR`
- `ANAS_TLS_INTERNAL_CA_NAME`
- `SAMBA_DC_ADMIN_GROUP_DN`
- `SAMBA_DC_ADMIN_GROUP_NAME`
- `SAMBA_DC_ADMIN_NAME`
- `SAMBA_DC_APP_ALL_DN`
- `SAMBA_DC_APP_FILTER`
- `SAMBA_DC_BASE_APP_DN`
- `SAMBA_DC_BASE_GROUPS_ROLE_DN`
- `SAMBA_DC_BASE_USERS_DN`
- `SAMBA_DC_GROUP_CLASS_FILTER`
- `SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE`
- `SAMBA_DC_LDAPS_SERVER_URL_PORT`
- `SAMBA_DC_LDAP_BIND_DN`
- `SAMBA_DC_USER_CLASS_FILTER`
- `SAMBA_DC_USER_DISPLAY_NAME`
- `SAMBA_DC_USER_EMAIL`
- `SAMBA_DC_USER_ENABLED_FILTER`
- `SAMBA_DC_USER_LOGIN_ATTRS`
- `TRAEFIK_BASE_PORT`
- `TRAEFIK_DOMAIN`
- `TRAEFIK_DOMAIN_FULL`
- `TRAEFIK_HOSTNAME`
- `SAMBA_DC_LDAP_BIND_PASSWORD`

依赖闭包不会自动授予全部环境变量。敏感值只有在所有权或 `config.consumes` 明确允许时才进入该 Module 的 Hook/容器作用域。

## Hook、变更与回滚

- Hook command: `go run ./hook`
- `credential_rotate`、`data_migrate` 和 `immutable` 禁止普通编辑；声明的生命周期操作必须更新应用持久状态。
- 本地管理员轮换只在 Module handler 成功后提交生成 Secret；失败会保留或恢复旧应用凭据。

## 测试与实现位置

- [`main_test.go`](../hook/main_test.go)
- `enforce-oidc-only.test.js` 校验固定版本源码补丁失败关闭。
- Authentik 与 LLNG OIDC E2E 共用 `server-meshcentral-oidc-only-e2e-lib.sh`，验证匿名跳转、密码 UI 关闭、密码 POST 返回 404，并继续完成真实 OIDC 登录。
- [`module.yml`](../module.yml)
- [`docker-compose.yml`](../docker-compose.yml)

## 真实客户端 IP

启动脚本解析 Traefik 当前地址并写入 MeshCentral `settings.tlsOffload`。MeshCentral 只接受来自该精确代理邻居的卸载与转发信息，因此 Web 审计使用真实访问地址；MPS 是独立直连 TCP 入口，不经过 HTTP 转发 Header。

## 当前限制

不要把 LDAPS provisioning 误写成浏览器 LDAPS 登录。

## 应用目录

人员入口在 module.yml 的 applications 声明，包含中英文文案、稳定 URL 来源、分类与权限事实。
Runner 生成七档 PNG 和 deployment 目录制品，只有显式消费目录的 IAM Module 获得共享文件。
本地认证入口的目录可见规则不保护目标 URL。原生显示限制与真实会话验收见
[目录设计](/architecture/app-catalog-design)。

### 应用图标来源

应用入口的512px PNG由 `applications.icons.source` 声明。`assets/icon-source.json` 保存官方出处、原件摘要、是否重绘及生成输入；官方原件一同保留。`node scripts/application-themes.mjs --check` 校验来源与原始/简约两套包；修改矢量后用 `--render` 重新生成，不在运行时加载SVG或下载外部图片。全站主题沿用共享应用目录，个人主题只影响门户。


## 当前 OIDC 退出修复候选

固定上游 1.2.4 在每次登录时将 TokenSet 放入共享的退出地址，并记录地址和完整配置，可能造成跨会话退出提示混用及令牌/客户端秘密入日志。`protect-oidc-logout.js` 保留 discovery 的退出端点，移除这些敏感日志；精确源码锚点漂移或重复应用时构建失败。已对 npm 完整性校验后的 1.2.4 源码应用并通过语法与失败关闭检查。

候选通过固定源码补丁接入原生 OIDC 登录、Cookie 解密后的检查、控制和中继 WebSocket。`oidc-session.js` 保留原生 `user/<domain>/~oidc:<anchor>` 和会话随机值 `x`，不以名称或邮箱补建身份；普通后台通知只撤销对应 sid，目录策略事件采用原始截止时间，关闭相应已建立连接后才确认。`oidc-state.js` 原子持久保存引用摘要，损坏、替换和写失败均拒绝继续；旧原生 Cookie 没有对应会话记录时要求重新登录。目录策略还按原生创建时间撤销旧分享能力。

`/anas-oidc/backchannel-logout` 使用固定新增依赖 `jose 6.2.4` 验证 RS256/ES256、精确 issuer/client、有效期、jti、事件和协商的 CAEP subject，复用 discovery 的 HTTPS JWKS，不增加服务。应用 `/logout` 先持久撤销本地会话，再用缓存的 IAM 退出端点发送 state；`/anas-oidc/logout-callback` 同时绑定签名原生匿名 Cookie 与 Secure/HttpOnly/Lax 浏览器 Cookie，期限300秒，仅消费一次，已有新登录时返回409并保留它。

公开会话 Cookie 强制 Secure；精确 Traefik 地址同时进入原生 TLS offload 与 trustedProxy，原生会话期限两小时。健康检查改用仅回环可访问的 `/anas-oidc/health`，验证初始化和私有状态，不通过匿名登录重定向创建 Cookie。内部 CA 通过 `NODE_EXTRA_CA_CERTS` 加入 Node 信任链，保留系统信任。

候选函数级测试含真实 RSA/EC 签名、私有文件与重启、旧 Cookie/中继、连接关闭、浏览器状态和损坏存储反例；对完整固定 npm 源码应用补丁及五个 JS 文件语法检查通过。尚未完成正式镜像构建、双 Provider 原生 Cookie/设备中继及双架构验收，不能据此声明双向退出已验收。入口 `bash test-env/scripts/meshcentral-oidc-revocation-unit.sh` 会在临时目录安装固定 JOSE 依赖并运行相关 Node/Hook 测试。
