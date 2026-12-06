# Nextcloud 技术实现

启动任务通过 `occ config:system:set` 写入两项 Nextcloud 官方系统配置：`files_trash_delete` 映射为 `files.trash.delete`，以 `--type=boolean` 写入，默认 `false`；`trashbin_retention_obligation` 以 `--type=string` 写入，默认 `60,365`，可设为 `disabled`。Hook 校验布尔值及保留期取值；任一 occ 写入失败即退出启动任务，不标记就绪。手动删除开关不影响自动清理。

本文面向 Module 维护者，记录 `nextcloud` 当前实现、安全边界和验证入口。用户操作见[中文 README](../README.md)。

<!-- generated:module-identity:start -->
> 状态：当前实现；对应 `34.0.2-r13` / `anas.module/v1`.
<!-- generated:module-identity:end -->

## 依赖的 Module、Capability 与 Contract

| 依赖 | 类型 | 接口/版本 |
| --- | --- | --- |
| `traefik` | Module | — |
| `eturnal` | Module | — |
| `samba_dc` | Module | — |
| `iam` | Capability | `oidc` |
| `relational_database` | Contract | `>=1.0.0 <2.0.0`; `postgres, mariadb` |

## Compose 拓扑

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_imaginary` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-mirror-nextcloud-imaginary:2026.07.30-d5e7ffac6e1a` | `nextcloud` | 0 |
| `anas_nextcloud` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-nextcloud:34.0.2-r13` | `nextcloud, db, traefik` | 3 |
| `anas_nextcloud-cron` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-nextcloud:34.0.2-r13` | `nextcloud, db` | 2 |
| `anas_nextcloud-push` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-mirror-nextcloud-notify-push:2026.07.30-7c156254927e` | `nextcloud, db, traefik` | 1 |
| `anas_nextcloud-redis` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-mirror-redis:8.10.0-alpine` | `nextcloud` | 1 |
| `anas_talk` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-mirror-nextcloud-talk:2026.07.30-2b9a7d12d3e6` | `nextcloud, traefik` | 1 |
<!-- generated:compose-topology:end -->

## 配置契约

| 路径 | 类型 | 约束 | 默认值 | 默认来源 | 环境变量 | 输入必填 | 必须解析 | 敏感 | 可编辑性 | 影响 | 作用 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `nextcloud.browser_logout_return_url` | string | — | `""` | `static` | `NEXTCLOUD_BROWSER_LOGOUT_RETURN_URL` | 否 | 否 | 否 | 是 | `container_recreate` | 可选的同站点门户退出回调；为空保留原生返回行为 |
| `nextcloud.db_name` | string | — | `nextcloud` | `static` | `NEXTCLOUD_DB_NAME` | 否 | 否 | 否 | 否：`migrate-nextcloud-database` | `data_migrate` | 应用数据库名 |
| `nextcloud.db_type` | enum (`auto`, `postgres`, `mariadb`) | — | `auto` | `static` | `NEXTCLOUD_DB_TYPE` | 否 | 否 | 否 | 否：`migrate-nextcloud-database` | `data_migrate` | 关系数据库类型或自动选择 |
| `nextcloud.domain_prefix` | string | — | `nc` | `static` | `NEXTCLOUD_DOMAIN_PREFIX` | 否 | 否 | 否 | 是 | `reconcile` | 服务域名前缀 |
| `nextcloud.files_trash_delete` | bool | — | `false` | `static` | `NEXTCLOUD_FILES_TRASH_DELETE` | 否 | 否 | 否 | 是 | `container_recreate` | 是否允许手动永久删除和清空回收站，对应官方 files.trash.delete |
| `nextcloud.iam_protocol` | enum (`auto`, `oidc`) | — | `auto` | `static` | `NEXTCLOUD_IAM_PROTOCOL` | 否 | 否 | 否 | 是 | `container_recreate` | IAM 登录协议 |
| `nextcloud.language` | string | — | — | `inherited` | `NEXTCLOUD_LANGUAGE` | 否 | 是 | 否 | 是 | `reconcile` | 界面回退语言 |
| `nextcloud.locale` | string | — | — | `inherited` | `NEXTCLOUD_LOCALE` | 否 | 是 | 否 | 是 | `reconcile` | 区域格式回退值 |
| `nextcloud.log_level` | string | — | `2` | `static` | `NEXTCLOUD_LOG_LEVEL` | 否 | 否 | 否 | 是 | `container_recreate` | 日志级别 |
| `nextcloud.memories_enabled` | bool | — | `true` | `static` | `NEXTCLOUD_MEMORIES_ENABLED` | 否 | 否 | 否 | 是 | `reconcile` | 是否启用 Memories |
| `nextcloud.memory_limit` | string | — | `1G` | `static` | `NEXTCLOUD_MEMORY_LIMIT` | 否 | 否 | 否 | 是 | `container_recreate` | 内存限制 |
| `nextcloud.phone_region` | string | — | — | — | `NEXTCLOUD_PHONE_REGION` | 否 | 否 | 否 | 是 | `container_recreate` | 默认电话区域 |
| `nextcloud.rm_skeleton_files` | bool | — | `false` | `static` | `NEXTCLOUD_RM_SKELETON_FILES` | 否 | 否 | 否 | 是 | `container_recreate` | 是否删除默认骨架文件 |
| `nextcloud.talk_enabled` | bool | — | `true` | `static` | `NEXTCLOUD_TALK_ENABLED` | 否 | 否 | 否 | 是 | `container_recreate` | 是否启用 Talk |
| `nextcloud.trashbin_retention_obligation` | string | — | `60,365` | `static` | `NEXTCLOUD_TRASHBIN_RETENTION_OBLIGATION` | 否 | 否 | 否 | 是 | `container_recreate` | 自动清理至少保留 60 天、365 天到期；`disabled` 关闭自动清理 |
| `nextcloud.upload_max_size` | string | — | `16G` | `static` | `NEXTCLOUD_UPLOAD_MAX_SIZE` | 否 | 否 | 否 | 是 | `container_recreate` | 上传大小上限 |

参数库存的权威来源是 `module.yml`；CLI 负责合并默认值、类型、required、环境变量映射、敏感性和变更执行器。技术文档不得另造可设置参数。

启用 Collabora 时，`task.sh` 将 `wopi_url` 和 `public_wopi_url` 指向 Collabora，并把 Nextcloud 的 `wopi_allowlist` 限制为共享 Traefik 网络的 CIDR。使用网络范围是为了同时覆盖 Collabora 容器地址和 Docker hairpin 路由呈现的 bridge gateway 地址；若无法确定该网络，初始化会失败而不会退化为不受限的 WOPI 访问。

从 r10 起，Office 配置由容器内的 `anas-office-activate.sh` 在后台初始化。Nextcloud 先完成自己的任务并发布健康状态，使依赖它的 Collabora 可以启动；后台任务最多等待900秒，使用现有 CA 信任检查 `/hosting/discovery`，只在返回 discovery 后执行官方 `richdocuments:activate-config`。命令失败会在截止时间内重试，超时明确记录失败。每次容器启动清除旧 `/run/nextcloud-office.ready`，只有官方激活成功才重新建立标记。编辑验收在真实 discovery、受管挂载与该标记全部就绪后开始，不能以单独的 Nextcloud 健康探针代替 Office 就绪。该修复的真实主机完整验收仍待本轮验证。

## 分块上传失败清理

镜像构建和启动任务执行 `anas-nextcloud-upload-fix.php`，修正固定 Nextcloud 34.0.2 的
`UploadFolder::createFile` 异常清理。`File::put` 已负责删除本次请求的临时文件，外层再次按分块名删除
会误删另一请求已经成功提交的分块，最终 `MOVE` 因总大小不符返回 400。修复移除外层删除，保留原异常和
原生大小校验。安装器只接受已知源代码片段，支持重复执行，未知上游实现会阻断初始化。

回归入口为 `php modules/nextcloud/tests/upload-retry-test.php <UploadFolder.php>`，需要 PHP 8.3+。
测试覆盖成功写入及旧请求失败晚于重试成功的顺序。2026-11-07 LN `34.0.2-r7` 加本补丁已验证真实 WebDAV 截断请求与重试，修复前合并 400、修复后合并 201；通过 `:9000` HTTPS 入口下载的 2 MiB 合成内容逐字节一致。浏览器原大文件复测仍待执行。证据和原始文件备份保存在 LN `/data/anas-ops/nextcloud-upload-fix-20261107/`，普通临时账号探针在初始化请求超时，成功验证使用已有恢复管理员。DAV 官方完整性检查会报告该定制文件的 `INVALID_HASH`，保留原校验逻辑和签名。

当前网页上传器默认最多重试分块请求 5 次，使用指数退避，锁冲突和可重试网络/服务端错误可以触发重试，
507 空间不足不重试。同一页面里的上传状态保存在内存中，重试会修正进度统计。
刷新或关闭页面后的上传会话与本地文件恢复未实现，服务端保留分块本身不能保证网页断点续传。

## 身份与授权数据流

LDAPS provisioning 管理用户和 Group；OIDC 是唯一登录协议，通过 `anasIdentityAnchor` 关联既有 LDAP 账号。Samba `Admins` 动态映射 Nextcloud 管理员权限。普通目录密码修改通过受限 password bind 服务账号回写，而不是数据库管理员账号。

### IAM 发起登出

固定 `user_oidc 8.11.0` 注册 `/index.php/apps/user_oidc/backchannel-logout/anas`、`backchannel` 与 session-required，并保存 ID Token/`sid` 以进行会话粒度撤销；Module 登出同时使用已注册 post-logout URI。管理员删除 IAM session/停用账号只有在 Provider 固定版本真实发送通知的 E2E 通过后才计为后台双向登出。SAML 已移除；每次 apply 重建 OIDC 声明，清掉旧域名字段和原 SAML 部署遗留的 SAML 字段，启动任务停用遗留的 `user_saml`。

Web 与 cron 容器都会在 ANAS 内部 CA 存在时安装它。`user_ldap` 会在 cron 后台任务中周期更新目录属性，因此 cron 不仅共享 Nextcloud 数据，也必须共享 `/certs` 信任材料；CA 安装或 trust store 更新失败会阻断 cron 启动，公有 CA 则直接使用系统 trust store。

| 能力 | 当前声明 |
| --- | --- |
| Directory / LDAPS | ldaps (`users, groups`) |
| IAM | oidc |
| Group | `APP_nextcloud` / `APP_all`；同步 groups |
| 目录密码回写 | restricted password-bind identity |

当前没有通用的 `anas user/group/password` 子命令。目录型 Module 会按自身机制自动同步；用户、Group 和目录密码应在 Samba AD/LAM 或具备受限 LDAPS password-writeback 的应用中管理，不能用 `anas config set` 或 `env.<KEY>` 冒充目录操作。

`task.sh` 会把 Nextcloud 账号上下文的 `minLength` 同步为 `SAMBA_DC_USER_MIN_PASS_LENGTH`，并将 Nextcloud 独有的常见密码、HIBP、字符类别、历史、过期和登录失败锁定校验关闭。AD 的复杂度是“字符类别满足其一组组合”的目录规则，不能由 Nextcloud 的“逐项强制”开关等价表达，因此复杂度、历史、有效期和锁定始终只由 Samba 执行。首次迁移前会把原账号策略复制到 Nextcloud 34 的 `sharing` 上下文，使共享链接密码策略与目录账号策略解耦。

### 目录属性变更的实现侧

与 README 的《目录属性变更说明》一一对应。

- **身份存在哪张表/哪个字段**：`oc_ldap_user_mapping.directory_uuid` 与 `owncloud_name`
  对全新部署均为 anchor；后者是内部 UID，文件存储和 WebDAV/API 路径使用该值。
  `task.sh` 将 `ldapExpertUUIDUserAttr`、`ldapExpertUUIDGroupAttr`、`ldapExpertUsernameAttr`
  配置为 `SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE`。修改配置不重写既有映射，不能直接用于旧 UID 迁移。
- **匹配键**：OIDC 使用 `--unique-uid=0 --mapping-uid=sub` 直接查找 LDAP anchor UID；
  Provider 的 `sub` 必须等于目录 anchor。LDAP 搜索属性与默认登录过滤器均加入 anchor，
  供首次登录同步使用；自定义登录过滤器也必须包含 `(anasIdentityAnchor=%uid)` 或配置的实际属性。
  登录名与显示名仍使用人类可读的目录属性。
- **每次登录刷新什么**：`ldapUserDisplayName`（显示名）、`ldapEmailAttribute`（邮箱）与
  `ldapNestedGroups` 展开后的组成员。**不刷新** `owncloud_name`——上游映射表建立后不重写这一列，
  改名后 anchor UID 保持不变。
- **撤权经哪个接口**：登录方向经 `ldapLoginFilter`（`NEXTCLOUD_USER_LOGIN_FILTER` 含
  `(!(userAccountControl:1.2.840.113556.1.4.803:=2))`，停用账号无法登录）。**已有会话方向经
  `user_oidc` 的 back-channel logout receiver**
  `/index.php/apps/user_oidc/backchannel-logout/anas`，按 `sid` 撤销，只覆盖 OIDC 会话。
- **对账或事件订阅路径**：Module 保有目录副本，落在目录事件订阅要求范围内；LDAP 周期同步是兜底。
- **没有自动路径的地方，技术阻碍是什么**：App 密码与 WebDAV/CalDAV 设备 token 由 Nextcloud 自己
  签发，**不经过 `ldapLoginFilter`，也不是 OIDC 会话，因此 back-channel logout 撤不到它们**。上游
  没有"按 LDAP 状态批量吊销设备 token"的接口，只能经 `occ user:disable` 加逐个删除 App 密码。
  用户过滤器 `NEXTCLOUD_USER_FILTER` 刻意不含停用条件——含了会让停用账号从 Nextcloud 消失，
  文件归属随之丢失——代价就是停用不会自动传播到设备凭据。

**`DIRKEY-R-013` 投影结论：Nextcloud 全新部署采用已确认的例外。** 内部 UID、
WebDAV/API 技术路径和内部数据目录使用 anchor；它不替代登录名和显示名称。
历史 Casdoor 隔离验收曾证明 UID 与 anchor 相同，改名后同账号、原文件保留（Casdoor 已于 2026-12-06 删除）；LLNG 和
客户端界面体验仍需回归，不能沿用旧用户名 UID 的历史结果。

### r11 的 user_oidc 制品

统一 anchor UID 配置不需要额外的 LDAP 身份查询代码。官方 8.11.0 已包含 issuer 校验和
重复 back-channel logout 的上游修复；制品升级与原样插件实机验收的结果见本轮验收记录。
历史上新用户登录、改名与目录撤权由已删除的 `server-casdoor-nextcloud-identity-e2e.py` 检查真实会话和文件。
LLNG、设备 token 撤销和完整发布生命周期仍是独立验收项。

## 管理面与 Secret 生命周期

日常管理员通过 IAM 登录。`break_glass` 本地恢复账号默认用户名为 `admin_nextcloud`，直接入口为 `/login?direct=1`，可由 ANAS 查询和事务轮换。

| 入口 ID | 地址来源 | 主要认证 |
| --- | --- | --- |
| `web` | `NEXTCLOUD_DOMAIN_FULL` | `iam` |
| `local_recovery` | `NEXTCLOUD_BREAK_GLASS_URL` | `local` |

| ID | 用途 | 用户名 | 容器格式 | 可轮换 |
| --- | --- | --- | --- | --- |
| `break_glass` | `break_glass` | `admin_nextcloud` | `plaintext_on_bootstrap` | 是 |

```bash
anas admin local list -w /srv/anas
anas admin local credential nextcloud break_glass -w /srv/anas
anas admin local rotate nextcloud break_glass -w /srv/anas
anas admin local rotate nextcloud break_glass --prompt -w /srv/anas
```

`credential` 会输出明文密码，应避免进入日志；`rotate` 默认生成随机密码，`--prompt` 从终端安全读取，不接受 argv 或普通环境变量传入密码。

### Secret 边界

- `ANAS_LOCAL_ADMIN__NEXTCLOUD__BREAK_GLASS__PASSWORD`
- `NEXTCLOUD_IMAGINARY_SECRET`
- `NEXTCLOUD_OIDC_CLIENT_SECRET`
- `NEXTCLOUD_TALK_INTERNAL_SECRET`
- `SAMBA_DC_PASSWORD_BIND_DN`
- `SAMBA_DC_PASSWORD_BIND_PASSWORD`
- `TALK_SIGNALING_SECRET`
- `TURN_SECRET`

`credentials.consumes` 将 `TURN_SECRET` 显式绑定到 `eturnal.secret`。该声明冻结到 deployment，
并产生 Eturnal→Nextcloud 激活 edge；Nextcloud 只消费 candidate/previous 各自的投影，不拥有该
凭据，也不实现它的 reconcile handler。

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

- `ANAS_IAM_CLIENT__NEXTCLOUD__*`
- `TALK_*`

### 显式消费

- `ANAS_TLS_CERTS_DIR`
- `ANAS_TLS_INTERNAL_CA_NAME`
- `SAMBA_DC_ADMIN_GROUP_DN`
- `SAMBA_DC_ADMIN_GROUP_NAME`
- `SAMBA_DC_ADMIN_NAME`
- `SAMBA_DC_APP_ALL_DN`
- `SAMBA_DC_APP_FILTER`
- `SAMBA_DC_BASE_APP_DN`
- `SAMBA_DC_BASE_DN`
- `SAMBA_DC_BASE_GROUPS_ROLE_DN`
- `SAMBA_DC_BASE_USERS_DN`
- `SAMBA_DC_GROUP_CLASS_FILTER`
- `SAMBA_DC_GROUP_CLASS_NAME`
- `SAMBA_DC_GROUP_DISPLAY_NAME`
- `SAMBA_DC_GROUP_MEMBER_ATTR`
- `SAMBA_DC_HOST`
- `SAMBA_DC_HOST_IP`
- `SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE`
- `SAMBA_DC_LDAPS_PORT`
- `SAMBA_DC_LDAPS_SERVER_URL`
- `SAMBA_DC_PASSWORD_BIND_DN`
- `SAMBA_DC_USER_CLASS_FILTER`
- `SAMBA_DC_USER_CLASS_NAME`
- `SAMBA_DC_USER_COMPLEX_PASS`
- `SAMBA_DC_USER_DISPLAY_NAME`
- `SAMBA_DC_USER_EMAIL`
- `SAMBA_DC_USER_ENABLED_FILTER`
- `SAMBA_DC_USER_LOGIN_ATTRS`
- `SAMBA_DC_USER_NAME`
- `TRAEFIK_BASE_PORT`
- `TRAEFIK_HOSTNAME`
- `TURN_DOMAIN`
- `TURN_DOMAIN_PORT`
- `TURN_PORT`
- `ANAS_IAM_BINDING__NEXTCLOUD__*`
- `ANAS_IAM_PORTAL_URL`
- `COLLABORA_DOMAIN_FULL`
- `COLLABORA_HOSTNAME`
- `TURN_SECRET`
- `SAMBA_DC_PASSWORD_BIND_PASSWORD`

依赖闭包不会自动授予全部环境变量。敏感值只有在所有权或 `config.consumes` 明确允许时才进入该 Module 的 Hook/容器作用域。

## Hook、变更与回滚

- Hook command: `go run ./hook`
- Eturnal 的 credential ready barrier 在本 Module 启动前完成；Nextcloud 的 `after_start` 随后用
  当前 deployment 投影配置 Talk TURN。Owner verify 失败时不会启动 Nextcloud。
- `credential_rotate`、`data_migrate` 和 `immutable` 禁止普通编辑；声明的生命周期操作必须更新应用持久状态。
- 本地管理员轮换只在 Module handler 成功后提交生成 Secret；失败会保留或恢复旧应用凭据。

## 测试与实现位置

- [`iam_test.go`](../hook/iam_test.go)
- [`local_admin_test.go`](../hook/local_admin_test.go)
- [`main_test.go`](../hook/main_test.go)
- [`module.yml`](../module.yml)
- [`docker-compose.yml`](../docker-compose.yml)

## 真实客户端 IP

初始化会清理旧 `trusted_proxies`，解析并写入精确的 Traefik 地址、显式上游代理、notify_push 和 loopback，同时将 `forwarded_for_headers` 固定为 `HTTP_X_FORWARDED_FOR`。Traefik 无法解析时初始化失败，避免活动日志、登录安全控制和审计记录 Docker bridge 地址。

## 当前限制

只支持 OIDC；原 `iam_protocol: saml` 配置需改为 `oidc` 或 `auto`。切换数据库不会迁移现有数据。

## 回收站测试覆盖

Hook 测试覆盖默认值、显式覆盖、occ 参数类型和写入失败。真实 E2E 入口为 `test-env/scripts/server-nextcloud-trashbin-e2e.sh`，已加入 domain-separation 的 `full` 测试级别。脚本先核对真实生效配置，再用唯一临时本地用户验证 WebDAV 单项删除、清空与还原，随后验证启用手动删除及关闭自动清理。结束或断言失败时恢复两项原配置、删除用户，报告权限为 0600。

保留期边界由容器中的 Expiration 服务计算，输入为合成的文件年龄。执行时必须显式指定测试专用的 Docker socket、工作区、容器前缀和入口 IP。两种架构分别记录镜像摘要、WebDAV 状态码、还原内容及清理结果。见[测试计划](../dev-docs/plans/archived/nextcloud-trashbin.md)及[验收要求](../dev-docs/requirements/nextcloud-trashbin.md)。

## 应用目录

人员入口在 module.yml 的 applications 声明，包含中英文文案、稳定 URL 来源、分类与权限事实。
Runner 生成七档 PNG 和 deployment 目录制品，只有显式消费目录的 IAM Module 获得共享文件。
本地认证入口的目录可见规则不保护目标 URL。原生显示限制与真实会话验收见
[目录设计](/architecture/app-catalog-design)。


### 门户退出回调

可选 `browser_logout_return_url` 设置为同站点 HTTPS 门户的 `/signed-out?native=1`。Hook 同时将地址加入 OIDC 注册并派生 `NEXTCLOUD_OIDC_POST_LOGOUT_URI`；原生 user_oidc SLS 返回该页，继续清理当前浏览器的旧应用会话。为空时保持原生返回 Nextcloud 首页。固定回调仅公开最小退出协议地址，不开放业务目录；跨站点导航需要点击继续。

### 应用图标来源

应用入口的512px PNG由 `applications.icons.source` 声明。`assets/icon-source.json` 保存官方出处、原件摘要、是否重绘及生成输入；官方原件一同保留。`node scripts/application-themes.mjs --check` 校验来源与原始/简约两套包；修改矢量后用 `--render` 重新生成，不在运行时加载SVG或下载外部图片。全站主题沿用共享应用目录，个人主题只影响门户。


### ANAS OIDC logout

ANAS 配置任务等 Apache 开始监听本地 80 端口、且 `occ status` 确认安装完成后再写配置，避免与官方安装器同时写入 `config.php`。固定版本的应用先校验发布包 SHA-256，再解包启用。显式应用商店镜像仍提供下载地址，校验使用同一摘要。

镜像构建会设置扩展的读取和目录遍历权限，确保 `www-data` 可安装全部文件。复制或启用扩展失败时，启动任务退出，健康检查保持未就绪。

ARM64 镜像通过 PHP 配置禁用跟踪 JIT，保留 OPcache 的字节码缓存。这样可以避开上游 ARM64 跟踪 JIT 可能导致的 Web 进程卡顿。Web 和 cron 使用同一镜像配置。[上游问题](https://github.com/nextcloud/docker/issues/2576)

启动配置使用 user_oidc 8.11.0 的 `--clientsecret-env`，命令行只包含变量名。LDAP 绑定密码经 stdin 交给小型 PHP 入口，再使用原生 `ldap:set-config` 的内存输入，保留上游的加密存储与缓存清理；失败只输出固定错误，不回显原生参数。

OIDC 安装任务启用随镜像交付的 `anas_oidc_logout` 小扩展，不改写签名的 user_oidc 文件。它仅接管 ANAS Provider 的原生 SLS：捕获退出参数、先撤销本地 token/session，再读取 discovery；一次性 state、client 与 Provider 配置只保存在 5 分钟有效、HttpOnly、Secure 的 HMAC 签名 `__Host-` Cookie 中，不依赖 Nextcloud 服务端会话（旧页面仍在飞行的请求会覆盖 Redis 中的会话，曾导致正确回调 403）。固定回调验证后清除该 Cookie，再返回受管门户/原首页；IAM 故障显示本地已退出并提供限时重试，重试不保存 ID Token。回调错误、过期、跨浏览器（无 Cookie）、篡改或已有新登录均拒绝，不清理其他会话。接受的剩余风险：有效期内仍持有该 Cookie 的同一浏览器可重放回调，效果只是重复一次本地跳转（用户 2026-12-06 决定，不为此增加共享缓存）。恢复管理员及其他 Provider 保持原生流程。
