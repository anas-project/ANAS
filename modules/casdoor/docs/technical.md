# Casdoor 技术实现

本文面向 Module 维护者，记录 `casdoor` 的协议契约、安全边界和验证入口。

Consumer 可用通用 `CLAIM_GROUPS` JSON 数组请求目录组成员资格 claim。Provider 将其纳入现有
目录组/role 投射与 watcher 名单，应用准入权限仍仅从 `ALLOW_GROUPS` 生成。目录组须预先存在，
不接受用户自报成员关系；逗号、斜线和控制字符等当前对象 ID/watcher 不能表示的组名在 render 前拒绝。

<!-- generated:module-identity:start -->
> 状态：当前实现；对应 `3.143.0-r13` / `anas.module/v1`.
<!-- generated:module-identity:end -->

## Compose 拓扑

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_casdoor` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-casdoor:3.143.0-r13` | `traefik, db, casdoor` | 7 |
| `anas_casdoor_dirwatch` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-casdoor:3.143.0-r13` | `casdoor` | 3 |
<!-- generated:compose-topology:end -->

## 配置契约

| 路径 | 类型 | 约束 | 默认值 | 默认来源 | 环境变量 | 输入必填 | 必须解析 | 敏感 | 可编辑性 | 影响 | 作用 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `casdoor.db_name` | string | — | `casdoor` | `static` | `CASDOOR_DB_NAME` | 否 | 否 | 否 | 是 | `container_recreate` | 应用数据库名 |
| `casdoor.db_type` | enum (`auto`, `postgres`) | — | `auto` | `static` | `CASDOOR_DB_TYPE` | 否 | 否 | 否 | 否：`migrate-casdoor-database` | `data_migrate` | 关系数据库类型或自动选择 |
| `casdoor.domain_prefix` | string | — | `auth` | `static` | `CASDOOR_DOMAIN_PREFIX` | 否 | 否 | 否 | 是 | `reconcile` | 服务域名前缀及所有 IAM 端点 |
| `casdoor.ldap_auto_sync_minutes` | int | `>= 1` | `5` | `static` | `CASDOOR_LDAP_AUTO_SYNC_MINUTES` | 否 | 否 | 否 | 是 | `container_recreate` | LDAP 自动同步周期（分钟） |

## 数据与启动流程

两个 Go 构建阶段默认使用 `GOMAXPROCS=2`、`GOFLAGS=-p=1` 和
`GOMEMLIMIT=768MiB`，限制包构建并发和 Go 内存软预算，适用于共享构建主机；
可通过同名 Docker build argument 调整。
固定补丁的原生回归测试集中在独立构建层，之后才引入目标架构参数和交叉编译；
amd64 与 arm64 共用原生测试层，分别生成目标二进制，不重复执行同一组原生测试。
这些步骤使用 BuildKit 持久 Go 编译缓存；缓存命中不跳过 `-count=1` 回归执行。

r9 将 `0400`、root 所有的冻结 `app.conf` 只读挂载到 `/opt/anas/conf/app.conf`。root 启动入口以 `umask 077` 复制到容器可写层的 `/conf/app.conf`，设置所有者 `1000:1000` 和权限 `0600`，之后才运行 bootstrap 和正式进程。复制或权限设置失败即退出；源制品与历史 deployment 的内容和权限保持不变。配置不是业务持久数据，每次容器启动均重新生成。

Hook 生成 Casdoor `app.conf` 和初始化数据模板。PostgreSQL DSN 显式包含 `dbname`。容器启动时 Helper 从 `0600` 临时投影读取恢复密码，生成 bcrypt 后的 `/tmp/init_data.json`，再以 UID/GID `1000` 启动上游进程。由于上游先初始化 LDAP 自动同步器、后导入 init data，entrypoint 会短暂启动一次以提交表结构与托管对象，再启动正式进程；entrypoint 删除容器内无意义的 `lsof` old-instance 探测和上次启动遗留的 init 文件，避免 bootstrap 子进程把自己杀死或因 UID 1000 文件权限失败。正式进程 HTTP 可用后再次投影并回读恢复管理员密码，只有成功后才创建 readiness marker；普通健康检查同时要求 marker，直接 Docker 重启因此也是自包含的。初始化数据为 built-in 恢复管理员显式开启特权确认，并给 `anas` 组织创建不可注册的内部目录 Application；PostgreSQL 是唯一受支持的数据接口。

r10 以 Casdoor `3.143.0` 对应提交 `1ee6deb8d8f1c64ffb54847fc0e4780b91c34c6e` 为源码输入，构建前校验归档 SHA-256 `365d61c7e8cae30a6b1a135204c74145c9ce6c692068d3fc044404703c0f9460`，再顺序应用仓库内六个受控补丁：SAML 模板读取 `displayName/externalId`；OIDC 授权签发独立 `sid` 并记录父 Beego session，用户退出和管理员删 session 发出两分钟 Logout Token；delivery 失败记录不含凭据的原因；token 查询使用 XORM 字段条件，避免 PostgreSQL 把未引用的 `user` 解析为当前数据库用户。镜像仍以固定官方 `3.143.0` 运行时为基础；构建代理不改变提交与校验和。Go 构建 stage 固定在 `BUILDPLATFORM` 并用 BuildKit 的 `TARGETOS/TARGETARCH` 交叉编译，最终目标 stage 不执行 `RUN`；历史 r8 的 amd64 部署和 arm64 固定源码构建/非特权探针通过；r10 实机与完整双架构构建分别验收。

## 受管凭据生命周期

`CASDOOR_SIGNING_MATERIAL` 是含当前 RSA 私钥、证书和限时旧证书的 Secret JSON bundle。部署清单只冻结
Secret 投影位置和公开证书投影位置，不记录值；候选部署同步更新 `CASDOOR_SIGNING_CERT`。Helper 以证书
SHA-256 指纹命名当前 Casdoor Cert，并把 Application 引用原子切换到新名称。轮换后一小时内保留旧
JWKS key；从 r7 升级时还保留旧 `anas-signing` alias，直到其证书退出信任窗口。

`CASDOOR_PORTAL_CLIENT_SECRET` 通过同一 credential transaction 更新 built-in Portal Application。
probe/reconcile/verify 都从 stdin 读取候选，错误不包含值；候选启动、应用回读和健康验证全部通过后才
提交 Secret Store。失败时恢复上一 deployment、数据库值和 Store generation。

## LDAP、目录事件与权威边界

LDAP 连接固定使用受信任 LDAPS，过滤禁用账号并要求 Samba 永久锚点属性已存在。`anas_casdoor_dirwatch` 以只读方式跟随 `ANAS_DIRECTORY_EVENTS_DIR`，按独立游标恢复、过滤并防抖事件，然后使用 Module 自己的受管 Application 凭据调用本地 Casdoor API。每批同步先读取目录和 Casdoor 影子用户，以永久锚点关联改名用户；随后执行上游 LDAP 导入，并收敛 `externalId/name/ldap/properties/groups/isForbidden/isDeleted`。`externalId` 保存 Samba 永久锚点，Casdoor 的不可变 `id` 不被修改；目录属性只合并到 `properties`，不删除人工属性；`displayName/email` 仍只为同步用户刷新，密码和人工权限不被覆盖。

由于上游会保留既有 Group，订阅器使用同一受限 Bind 经受信任 LDAPS 查询 `ALLOW_GROUPS`，以 AD matching rule `1.2.840.113556.1.4.1941` 计算直接和递归成员，再权威覆盖受管用户 Group。缺失组、重复/缺失锚点或任何 Casdoor 补丁失败都会使整批失败并保留游标重试。默认 5 分钟的上游自动同步不关闭，因此订阅器仍是低延迟加速器。上游导入先按 LDAP UUID 查已有用户、再插入缺失用户；自动同步与订阅器触发的 `sync-ldap-users` 在同一进程内并发时，两边都会判定新用户缺失，后插入者因重名得到 `<uid>_` 且锚点相同，订阅器随后因锚点冲突拒绝同步。`0009-ldap-user-sync-serialization.patch` 用进程内互斥锁串行化每次 LDAP 用户导入（自动同步、API 和管理界面共用该入口），后一次导入会看到已创建的用户。

当前仅导入和远程认证，不启用密码写回。删除事件把影子记录标为禁止和删除，停用事件标为禁止，两者都清空 Group；重新启用或同锚点改名会复用并恢复原记录。r10 正式双架构构建、OIDC 主体与撤权、真实 Nextcloud、备份恢复、密钥轮换及生命周期通过，见 [2026-10-06 发布验收](../dev-docs/plans/casdoor-iam.md)。ARM64 验证为 QEMU 下的目标 helper 执行；SAML 应用会话与 SLO 仍待实现。

## IAM 契约

- OIDC：固定 `3.143.0` 发布部署级 issuer/discovery，按 Consumer 注册 client、redirect URI 与显式 back-channel URI；access token 有效期为 1 小时，refresh token 为 30 天；ID Token 与 Logout Token 使用同一 `sid`，Logout Token 为 RS256 且带 `iss/aud/sub/iat/exp/jti/events`。声明消失或切换 SAML 时用空值清理旧 URI。
- SAML：发布 metadata、SSO 和签名证书；不发布未经证实的 SLO。
- 授权：把每个 `ALLOW_GROUPS` 建成 `anas` 组织的同名 Group/Role，并为 Consumer 建立 Approved Application Permission；Casdoor 在登录签发前检查这些组。
- 属性：OIDC 使用 `JWT-Custom`/RS256，注册的永久锚点 claim 取自 `ExternalId`，Group 由 Role 名称发出；OIDC sub、UserInfo 和 Logout Token 同取 ExternalId。SAML 的注册锚点映射到 `$user.externalId`、Group 映射到 `$user.roles`。未知 SAML 来源被省略；SAML NameID 同取 ExternalId，显式锚点属性继续提供。

### 目录属性变更的实现侧

与 README 的《目录属性变更说明》一一对应。本 Module 既是 Consumer（对 Samba AD）也是 Provider
（对各应用）。

**Consumer 侧（Casdoor ← Samba AD）**

- **身份存在哪张表/哪个字段**：Casdoor `user` 表。`externalId` 列保存 Samba 永久锚点（匹配键），
  Casdoor 自己不可变的 `id` 列不被 dirwatch 修改；`name` 列是用户名，`displayName`/`email` 是标签，
  其余目录属性合并进 `properties`。
- **匹配键怎么配出来的**：`hook/main.go` 把 `CASDOOR_LDAP_FILTER` 构造成
  `(&<user class><enabled>(anasIdentityAnchor=*))`，并渲染
  `CASDOOR_DIRWATCH_IDENTITY_ANCHOR_ATTRIBUTE`；`hook/iam.go` 的 `ldapCustomAttributes` 把锚点属性
  登记为 LDAP 自定义属性。`anas_casdoor_dirwatch` 每批先读目录与 Casdoor 影子用户、**以永久锚点
  关联改名用户**，再执行上游 LDAP 导入，最后收敛
  `externalId/name/ldap/properties/groups/isForbidden/isDeleted`。
- **每批同步刷新什么**：为每个当前同步用户刷新 `displayName` 与 `email`；`properties` 只合并
  不删除人工属性；密码与人工权限不被覆盖。`id` 保持不变，`externalId` 按永久锚点收敛。
- **撤权经哪个接口**：dirwatch 使用 Module 自己的受管 Application 凭据调用**本地 Casdoor API**，
  置 `isForbidden`/`isDeleted` 并清空 Group。它以只读方式跟随 `ANAS_DIRECTORY_EVENTS_DIR`，
  按独立游标恢复、过滤并防抖；默认每 5 分钟的周期 LDAP 全量同步是兜底。
- **技术阻碍**：无。Consumer 侧满足 `DIRKEY-R-002` 与 `DIRKEY-R-007`。本实现不启用 Casdoor 的
  LDAP/AD 密码写回，也不把 Casdoor 本地用户记录当作目录权威。

**Provider 侧（Casdoor → 各应用）**

- **OIDC**：四种 JWT 格式、UserInfo 和 Logout Token 的 `sub` 都取 `ExternalId`，与目录 anchor
  逐字节一致；自定义 `sub` 配置不能覆盖该校验。恢复管理员 OIDC 保留内部 ID。
- **SAML**：1.1/2.0 NameID 同取 `ExternalId`，2.0 使用 persistent 格式；显式锚点属性继续提供。
- **构建**：Dockerfile 应用十一个固定源码补丁。`test-casdoor-identity-source.sh` 先复现 r8/r9
  配置边界，再应用生产主体与撤权补丁验证签名、缺锚点拒绝和重放范围。实机证据单独记录。

**目录事件撤权（r10）**：沿用现有 helper，没有新增服务、数据库或消息总线。
Hook 从 `ALLOW_GROUPS` 生成 `CASDOOR_DIRWATCH_APPLICATIONS`；事件同步先按旧内部用户 ID 通过
`/api/anas-directory-revocation` 的 `prepare` 保存目标，再更新影子状态、再次捕获并落盘更新期间签发的授权，最后以 `revoke` 删除已捕获
token/会话记录。该接口只接受 `admin/app-built-in` 的 Basic Auth 服务凭据，限定 `anas` 组织，
不接受调用者提供的接收 URL 或签名密钥。OIDC sid 每次授权独立生成，`Token.SessionId` 仅记录
父 Beego 会话，`Token.UserId` 关联不可变内部用户 ID，改名和同名新对象不会改变授权归属。
单个 Casdoor 进程内，目录用户更新、授权码签发与兑换、刷新和撤权用同一互斥锁串行；当前 Module
只运行一个 Casdoor 实例，此同步不提供多实例一致性。普通/管理员中央登出使对应父会话的刷新授权失效。
未兑换的授权码和已由中央登出作废的授权仍删除，但不生成不存在的应用会话通知；两次捕获的相同应用/sid/主体只保留一份通知。
刷新保留原 sid；按应用撤权不销毁共享父会话，重放不会删除新的独立授权。

`pending-logouts.json` 保存在现有 `/data/anas-dirwatch`，权限 `0600`，原子替换并 fsync 文件与
父目录；仅记录身份和会话标识符，不存 bearer token/Secret。`deliver` 使用已登记接收端、
新签名两分钟 Logout Token，5 秒 HTTP 超时并拒绝重定向；只有 2xx 才确认，2/5/10/30/60 秒
退避持续重试。通知失败不阻塞目录游标。健康文件提供 pending 数量、最早时间与诊断，超过 60 秒
或缺能力时不就绪；没有静默丢弃。SAML SLO 尚未实现，受影响的 SAML 会话保留显式未完成诊断。
启动与每 300 秒全量 reconcile 修复日志缺口；身份标签冲突隔离、准入禁止，不按标签恢复权限。

2026-10-04 隔离实机已通过 r10 的标准 Consumer OIDC 完整矩阵：保存 Cookie 与真实 refresh、
直接/递归组撤权、停用、删除、改名、同名新 anchor 隔离，以及接收端 503、持久待办、watcher
重启和重新授权后的旧通知重试。两 client 单独验收确认同用户另一 client 与其他用户会话不受影响。
真实 Nextcloud r11 另行验证原 uid、LDAP anchor 映射、原 DAV 文件及改名/直接组撤权的旧 Cookie。
签名 SAML 2.0 SP 协议通过，不包含 Nextcloud SAML 会话或 SLO。完整候选摘要、测试入口与
发布缺口见[实机记录](https://github.com/anas-project/ANAS/blob/master/dev-docs/reviews/2026-10-04-casdoor-directory-identity-acceptance.md)。
默认事件防抖 5 秒、最小同步间隔 60 秒；本轮脚本的影子状态等待上限 420 秒、其后会话撤销等待
上限 120 秒，是测试超时边界，不是故障情况下的服务保证。


**`DIRKEY-R-013` 投影结论：不适用（Provider 不是 Consumer）。** 本 Module 不消费别人的主体标识符。
它在 `R-013` 里的角色是被验证的那一侧。需要注意的是，把 SAML NameID 切成 anchor 会让 anchor 进入
断言的 NameID 字段，按 NameID 建号的 SAML Consumer 会因此在应用内产生 UUID 形态的用户 id——当前
唯一的 SAML Consumer 是 `nextcloud`，它的 `uid_mapping` 显式取锚点属性并经
`user_id_ldap_mapping` 解析回 LDAP 账号，不读 NameID，因此不受影响（见该 Module 技术文档的
同名小节）。

## 管理面与 Secret 生命周期

`admin_casdoor` 由本地账号 inventory 按默认 `admin_{module}` 模板管理；Casdoor 不需要 `fixed_username`。Apply/rotate Handler 通过 stdin 把候选密码送入容器 Helper，直接更新 bcrypt 值并回读验证；密码不进入 argv。轮换失败时恢复旧密码。

## 空工作区恢复

恢复到空工作区后，先核验备份中的数据库、Secret Store、管理员库存、目录游标和 deployment metadata。
导入的 deployment 仍绑定原工作区，不能直接 `start`；停止原栈后，在恢复工作区执行
`anas apply -w <恢复工作区> --module-root <模块目录> --no-snapshot -y`，生成本地绑定的部署，
再验证原用户登录、永久锚点和签名。保留原备份 metadata 作为恢复证据。

## 环境变量所有权

导出 `ANAS_IAM_BINDING_*` 和 `ANAS_IAM_PORTAL_URL`；显式消费 TLS、Samba LDAPS、`ANAS_DIRECTORY_EVENTS_*`、IAM Consumer 注册和应用清单。镜像构建把全局 `GOPROXY_URL` 传给目录事件 Helper 的 Go builder，不能固定依赖 `proxy.golang.org`。敏感 Bind 密码和订阅器使用的 Casdoor Application Secret 只进入本 Module，Samba 生产者不持有 Casdoor 凭据。

## 测试与实现位置

`test-env/upgrades/configs/modules-casdoor.yml` 声明 r8→r9 的升级套件。复用隔离升级 Runner、数据库与目录持久标记，并核验 Casdoor readiness、UID 1000、配置 `0600` 和真实 OIDC issuer。套件登记不表示新 revision 的升级验收已通过；finance 的保留部署切换和 Workspace 临时存储验收分别记录。

- [`iam_test.go`](../hook/iam_test.go)
- [`main_test.go`](../hook/main_test.go)
- [`local_admin_test.go`](../hook/local_admin_test.go)
- [`helper/main_test.go`](../casdoor/helper/main_test.go)
- [`helper/directory_watch_test.go`](../casdoor/helper/directory_watch_test.go)
- [`server-casdoor-directory-events-e2e.sh`](../../../test-env/scripts/server-casdoor-directory-events-e2e.sh)（2026-08-26 在显式指定服务器的隔离 Docker daemon 通过）
- [`server-casdoor-directory-authority-e2e.sh`](../../../test-env/scripts/server-casdoor-directory-authority-e2e.sh)（2026-08-26 在同一隔离环境通过）
- [`server-casdoor-oidc-e2e.sh`](../../../test-env/scripts/server-casdoor-oidc-e2e.sh)（2026-08-27 在同一隔离环境通过）
- [`server-casdoor-saml-e2e.sh`](../../../test-env/scripts/server-casdoor-saml-e2e.sh)（2026-08-27 在同一隔离环境通过）
- [`server-casdoor-oidc-logout-e2e.sh`](../../../test-env/scripts/server-casdoor-oidc-logout-e2e.sh)（2026-08-27 在同一隔离环境通过真实 Consumer、多 session、管理员 API、签名、重放与配置恢复矩阵）
- [`server-casdoor-local-admin-e2e.sh`](../../../test-env/scripts/server-casdoor-local-admin-e2e.sh)（2026-08-27 在最新 r8 通过恢复登录、成功轮换和失败回滚）
- [`server-casdoor-restore-e2e.sh`](../../../test-env/scripts/server-casdoor-restore-e2e.sh)（2026-08-27 通过 Btrfs snapshot 到空 workspace 恢复与原身份登录）
- [`server-casdoor-lifecycle-e2e.sh`](../../../test-env/scripts/server-casdoor-lifecycle-e2e.sh)（2026-08-27 通过 amd64 冷启动/重启/升级/回滚及 arm64 构建/运行）
- [`server-casdoor-key-rotation-e2e.sh`](../../../test-env/scripts/server-casdoor-key-rotation-e2e.sh)（2026-08-27 通过签名与 Portal Secret 轮换、重叠信任和失败恢复）
- [`module.yml`](../module.yml)

## 当前限制

**待实现：SAML SLO 与目录事件驱动的 SAML 应用会话终止。** OIDC 为当前主要支持协议；此项
不作为当前 OIDC 发布阻塞项。SAML 保留可选 SSO 和已验证的签名协议能力，退出暂由应用本地执行。
未来实现仍需签名、NameID/SessionIndex、原 Cookie 失效和会话隔离验收；不提前发布 SLO 声明。

状态为 `developing`，r10 发布验收尚未完成。固定版本没有 SAML LogoutRequest/LogoutResponse 消费路径，因此 SLO endpoint/binding 保持不发布；不启用目录密码写回，不支持静默切换数据库，也不把 Casdoor 本地 User ID 当作 Samba 永久锚点。其余声明能力和发布验收范围见需求矩阵与实施计划。

规范性要求、稳定需求 ID、里程碑归属和逐项执行记录见
[Casdoor IAM Provider 集成要求](../dev-docs/requirements/casdoor-iam.md)与
[Casdoor IAM Provider 实施计划](../dev-docs/plans/casdoor-iam.md)。本节只保留面向 Module 维护者的
限制摘要，不作为完成状态的来源。

## 受信 OIDC 应用角色来源

`ATTRIBUTES=<claim>:anasRole:1` 映射到固定源码的 `ANASRole.<管理员组>` 计算字段。
只读取受管 `anas/<group>` 成员资格，返回 `admin`/`user`；不从可编辑 Properties 或 LDAP 自定义属性读取。
可选 `OIDC_CAEP_EVENTS=session-revoked` 必须配合 anchor sub 和 subject-wide backchannel 声明。
Hook 把协商结果写入受管 Application 的 `anasPolicyRevocation` 布尔字段（不改变登录标签限制） 和既有目录策略投影；仅已协商应用收到策略事件。
目录订阅器沿用 r10 持久 pending logouts、原生特权 API 与重试机制，增加准入和管理员角色丧失通知；
即使已退出 IAM 或没有活跃 token，也按固定 anchor 投递。策略事件保存原截止时间，重试只刷新
签名 token 的投递时效，不能将恢复准入后的新凭据划入旧事件。普通退出仍按原 sid 撤销，不能撤独立 key/share。
r11 新组合的真实 Immich 验收在进行中，不能将 r10 的正式验收等同于新组合通过。

目录订阅器的受管服务 API 位于私有 Compose 网络；helper 的该 HTTP 客户端直接连接，不使用构建或出站 HTTP 代理，避免 Basic 凭据被发送到无关代理。外部应用的签名退出通知仍由 Casdoor 原生服务交付。

可信角色来自受管目录组。固定版本补丁在普通用户更新 `anas` 账号时禁止修改
`groups`、`isAdmin` 和 `externalId`，即使组织未配置 `accountItems` 也不能绕过；恢复管理员及目录服务
仍通过既有特权入口管理组。

固定上游 `JWT-Custom` 会在授权请求未携带 `nonce` 时仍发送空 `nonce`，
Immich 的严格 OIDC 校验会拒绝该 ID token。补丁与原生标准 token 的
`omitempty` 行为保持一致：未请求时省略，已请求时保留原值。不关闭客户端
校验，不新增 IAM 参数。

## 应用目录

r12 补齐 OIDC `auth_time`：仅在密码/LDAP 验证成功或 MFA 完成后，将认证时间与
Casdoor 不可变用户 ID 绑定到服务端会话。已有会话授权和 refresh 保留原认证时间；
旧会话缺少该记录时需重新登录，不用签发时间代替。自定义 JWT 属性不能覆盖此值。
ForwardAuth 继续严格校验稳定身份、认证时间和组声明；实机结果见下方应用目录计划。

人员入口在 module.yml 的 applications 声明，包含中英文文案、稳定 URL 来源、分类与权限事实。
Runner 生成七档 PNG 和 deployment 目录制品，只有显式消费目录的 IAM Module 获得共享文件。
纯目录 Application 不启用密码登录，disableSignin 为 true，授权类型与回调地址为空。
Casdoor 初始化仍会补齐客户端字段；列表 API 返回密钥掩码，不能用“客户端字段为空”判断是否可登录。
实际协议拒绝签发的测试基线与结果记录在[应用目录计划](../../../dev-docs/plans/app-catalog.md)。
本地认证入口的目录可见规则不保护目标 URL。原生显示限制与真实会话验收见
[目录设计](/architecture/app-catalog-design)。

公开 PKCE 消费方的注册使用 `PUBLIC_CLIENT=true`，不向其交付应用 API secret。原生导入可能生成 Provider 自有 secret；门户不消费它。原生 `tokenFields` 包含 `Groups`，以便 UserInfo 返回当前组。`REAUTHENTICATION_CLIENT_ID`/`REAUTHENTICATION_REDIRECT_URI` 创建关闭自动登录与 signin session 的独立客户端，近期认证仍由消费方检查签名 auth_time 和身份一致。

普通 OIDC Application 均启用原生 `enableAutoSignin` 和 `enableSigninSession`，已有 IAM 会话可直接进入新应用，无需再次选择账号；此行为不以声明近期认证客户端为前提。没有有效 IAM 会话时仍走正常认证，应用准入和消费方的实时目录检查保持生效。近期认证客户端明确关闭这两个选项。

`0010-oidc-silent-authorization.patch` 为授权码请求补齐 `prompt=none`：仅接受已登记的精确回调和 S256 PKCE，拒绝重复参数；无会话返回绑定 state 的 `login_required`，需要交互返回 `interaction_required`，不显示登录表单。已有会话仍经原生准入、同意和授权码签发；保留原始 `auth_time`。普通登录和独立重新认证客户端沿用各自流程，不从 Provider 自动生成的应用 secret 推断消费者是否能省略 PKCE。

账户 API 格式由 `ANAS_IAM_BINDING__USER_PORTAL__OIDC_SELF_ACCOUNT_API_SCHEMA=casdoor-account/v1` 声明；门户按绑定契约检查，不按 IAM Module 名分支。它仍依赖现有原生本人 API，不扩展 API 权限。门户以 `no_prior_release` 登记首次发布基线，不宣称存在旧版本升级通过结果。


OIDC Binding 可选发布 `OIDC_END_SESSION_URL`，值为当前原生 discovery 对应的 `/api/logout`，供需要配置原生退出返回的 Consumer 使用；SAML Binding 清除此字段。只调整 Module 元数据，不新增 Casdoor 上游补丁。

### 应用图标来源

应用入口的512px PNG由 `applications.icons.source` 声明。`assets/icon-source.json` 保存官方出处、原件摘要、是否重绘及生成输入；官方原件一同保留。`node scripts/application-themes.mjs --check` 校验来源与原始/简约两套包；修改矢量后用 `--render` 重新生成，不在运行时加载SVG或下载外部图片。全站主题沿用共享应用目录，个人主题只影响门户。

### 应用 logo、明暗参数和改密入口

原生 Application.logo 统一使用冻结目录的512px圆角PNG。平方logo在登录页显示80px；所有Module原生应用、隐藏门户、再次验证及Provider目录/恢复应用都有本地logo，不使用运行时外链。门户隐藏品牌条目只补齐已有IAM对象，不生成自链卡片或改变准入权限。
Casdoor v3.143.0原生支持 `theme=dark/default`；门户在登录导航时传当前模式。ANAS组织的登录应用通过原生 `forgetUrl` 和 signinItems 配置按当前语言显示的首次／到期改密入口到门户 `/#/recover`；本地恢复管理员仍使用原生找回。Samba强制改密无法先通过LDAP登录，因此不启用仅登录后可用的needUpdatePassword流程，不授予IAM服务绑定重置密码权限，r13 仅在登录失败阶段增加 AD 状态识别与受限引导补丁。


## 普通登录与恢复入口

默认 Application 保留 `app-anas-directory`；补丁 `0013-portal-entry.patch` 在普通 `/`、`/login`、`/login/anas` 的 HTML 输出前跳到门户 `/login`，ANAS 已登录 `/apps` 也走同一路径。目标只来自 `admin/app-anas-user-portal` 的 HTTPS homepageUrl，并核对同源已登记 callback；不使用请求 Host、Referer 或 returnUrl。仅接受 GET/HEAD，no-store，语言/主题白名单传递。门户已有有效会话直接回首页，否则先发起标准 OIDC 并在回调建立门户会话，避免 Casdoor 管理首页绘制及第二轮静默检查。

恢复入口 `/login/built-in`、恢复管理员的根/管理页、明确管理路径、`/account` 和 OAuth/SAML/CAS/改密路径保留原生行为；未登记门户时保持原生入口。pageHtml 不再轮询 get-account 或承担登录后的跳转，只保留八语改密提示和 AD 532/773 失败引导。实现及本轮验收见[专项计划](../../../dev-docs/plans/auth-entry-and-signout.md)。


### 与门户传递语言

门户登录、静默检查与重新认证传递当前语言；Casdoor 原生 `language` 使用 en/zh/ja/fr/de/es，zh-TW 回退 zh、ko 回退 en，未支持语言回退英文，不新增上游翻译资源。标准 `ui_locales` 保留门户原选项，让改密提示仍覆盖 zh-CN、zh-TW、en、ja、ko、fr、de、es 八语。pageHtml 仅更新指向冻结门户 `/#/recover` 的链接文字与 lang，Casdoor 切换原生语言后随之更新。恢复管理员的原生找回、OAuth/SAML 目标与原固定门户跳转保护保持原规则；固定门户跳转附带 lang。门户匿名页面采用传入语言，登录后仍由既有账号偏好决定。

Casdoor 原生默认应用会把改密链接指向 `/forget`，忽略该应用的 forgetUrl；适配器只在普通目录登录入口将这条链接改为固定门户改密页，并处理 React Router 仍持有旧目标的点击。显式 `/login/built-in`、恢复管理员原生找回及其他协议/密码路径不接管。提示更新保留原 Text 节点，兼容原生切换语言后的 React 渲染。


### AD 强制改密与密码到期（r13）

ANAS AD 用户绑定返回 InvalidCredentials 时，仅将诊断 data 532/773 分类为 expired/change_required。原有 CAPTCHA/错误次数检查仍在绑定前执行；其他 LDAP 源、组织、结果码、账户锁定/禁用及普通密码错误不转换。任一后续 LDAP 绑定成功仍按正常成功处理。控制器在认证失败分支、MFA 与授权签发前返回 error 和 `data2={protocol:"anas.ldap-password/v1",reason:...}`，无会话认证、授权码、JWT 或 SAML 断言；不返回原始 AD 诊断或身份/密码。

现有 pageHtml 扩展仅观察顶层同源 POST /api/login 的响应，不读取或复制请求密码；匹配协议/原因并确认仍在原登录路径后进入冻结门户 `/?lang=...&reason=...#/recover`，忽略请求或响应中任意跳转 URL。旧响应、其他路径或错误状态不导航，手动改密入口仍可用。原因只是展示提示；门户改密 API 重新检查 AD 状态并要求旧/临时密码。Casdoor 不获得目录写权限，也不把 AD 状态复制为原生 needUpdatePassword。既有无需重新绑定的 IAM 会话没有本次新增的即时到期检测。执行及部署状态见根专项计划。

自动改密引导仅从本次登录提交取用户名，作为 `username` 查询参数传给固定门户（最多64字符且不含控制字符）；不转发密码。用户名只是可编辑的提示，不构成认证；门户仍要求重新输入旧密码。


### 2026-11-02

目录撤权重试保留首次捕获时间，成功应用目录状态后才允许后续准入变化产生独立时间。单个撤权失败继续处理其他用户；新增 0012 固定源码补丁使删除后的已捕获任务仍可定向清理，并结束不含身份或授权的旧空任务。


原生 Casdoor 页面中的首页链接、应用列表和浏览器历史导航会交回同源服务端入口策略，避免 React 内部路由绕过门户跳转。引导脚本随 HTML 输出，不读取身份、Cookie 或外部跳转地址；HTML 禁用缓存，避免升级后复用未包含引导的旧内容。原生应用卡片接口排除 ANAS 的 `app-anas-*-reauth` 内部再次验证客户端；客户端本身及协议、管理 API 保留。

### 目录改密与已建立的登录会话

目录绑定始终读取并投影非秘密属性`pwdLastSet`，事件筛选默认包含该属性。同步前将当前值与已保存的目录投影比较；值改变或首次建立版本基线时，先持久记录现有会话的登出意图，再更新投影，复用既有撤销与重试队列。已声明密码版本但当前缺失、为0或格式不合法时中断同步，不能当作版本未变。配置收窄事件过滤也不跳过已经投影的密码版本比较；周期性权威扫描继续兜底。

默认筛选及沿用 `pwdLastSet` 的旧配置还会补齐原生重置密码审计使用的 `unicodePwd` 属性名。该事件只触发重新读取
`pwdLastSet`，不包含或读取密码值；不能假定 Samba 会把计算属性变更也列进同一审计记录。

这类事件终止登录会话，不发送应用准入丧失的策略通知，不撤销Mail长期订阅。首次建立密码版本基线会要求已有登录会话重新认证一次。该补丁由Mail Access实际改密验收暴露并修复；执行状态及真实安装结果见根`dev-docs/plans/archived/mail-access.md`，单元回归不等同于主机验收。
