# 用户门户技术实现

<!-- generated:module-identity:start -->
> 状态：当前实现；对应 `0.1.0-r3` / `anas.module/v1`.
<!-- generated:module-identity:end -->

每用户实例应用的主卡片可包含 `instance_console_url`。Core 根据应用的 HTTPS 地址生成同源的 `/_anas/instance` 链接。门户仅在已获授权的应用详情中显示“我的实例”，点击应用图标仍打开应用本身。

## 依赖的 Module、Capability 与 Contract

原生 OIDC binding 负责发行者，Provider 的本人账户 API 用于当前 IAM 事实读取，Samba AD 用于当前状态、组和密码。支持 LLNG 账户格式；门户不使用 SAML 或数据库。

Issuer 保留 Provider binding 的精确值，包括可选的根路径尾斜杠；只有构造端点 URL 时
去掉重复分隔符，discovery 和 token 校验仍使用原值。其他 issuer 路径仍不支持。
LLNG 的实现和实机验收进度见 LLNG 上线计划。

## Compose 拓扑

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_user_portal` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-user-portal:0.1.0-r3` | `` | 6 |
<!-- generated:compose-topology:end -->

单个 Go 进程交付嵌入页面和 API，只有 Traefik 路由，无宿主发布端口。不挂 Docker socket。root 启动仅通过固定审计挂载的目录描述符初始化权限，再不可逆切换至 UID/GID 65532。应用 rootfs 只读。

## 配置契约

| 路径 | 类型 | 约束 | 默认值 | 默认来源 | 环境变量 | 输入必填 | 必须解析 | 敏感 | 可编辑性 | 影响 | 作用 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `user_portal.administration_enabled` | bool | — | `true` | `static` | `USER_PORTAL_ADMINISTRATION_ENABLED` | 否 | 否 | 否 | 是 | `container_recreate` | 启用受管 ANAS 管理员角色；实际写入仍要求专属 ACL 和绑定 |
| `user_portal.audit_capacity_mb` | int | `1..1024` | `64` | `static` | `USER_PORTAL_AUDIT_CAPACITY_MB` | 否 | 否 | 否 | 是 | `container_recreate` | 私有审计容量；满额关闭写入 |
| `user_portal.create_bind_dn` | string | — | `""` | `static` | `USER_PORTAL_CREATE_BIND_DN` | 否 | 否 | 否 | 是 | `container_recreate` | 在 Provider 用户 OU 创建普通人员的指定授权绑定 DN |
| `user_portal.create_bind_password` | string | — | `""` | `static` | `USER_PORTAL_CREATE_BIND_PASSWORD` | 否 | 否 | 是 | 是 | `container_recreate` | 创建绑定密码；不交付浏览器 |
| `user_portal.delegation_rules` | string | — | `[]` | `static` | `USER_PORTAL_DELEGATION_RULES` | 否 | 否 | 否 | 是 | `container_recreate` | 完整委派规则 JSON 数组；默认关闭 |
| `user_portal.domain_administration_enabled` | bool | — | `false` | `static` | `USER_PORTAL_DOMAIN_ADMINISTRATION_ENABLED` | 否 | 否 | 否 | 是 | `container_recreate` | 显式启用本人域权限和逐次凭据验证；默认关闭 |
| `user_portal.domain_prefix` | string | — | `portal` | `static` | `USER_PORTAL_DOMAIN_PREFIX` | 否 | 否 | 否 | 是 | `container_recreate` | 门户域名前缀 |
| `user_portal.group_bind_dn` | string | — | `""` | `static` | `USER_PORTAL_GROUP_BIND_DN` | 否 | 否 | 否 | 是 | `container_recreate` | 门户专属单成员写绑定 DN |
| `user_portal.group_bind_password` | string | — | `""` | `static` | `USER_PORTAL_GROUP_BIND_PASSWORD` | 否 | 否 | 是 | 是 | `container_recreate` | 专属成员写绑定凭据，不交付浏览器 |
| `user_portal.iam_protocol` | enum (`oidc`) | — | `oidc` | `static` | `USER_PORTAL_IAM_PROTOCOL` | 否 | 否 | 否 | 是 | `container_recreate` | 固定 OIDC 接入 |
| `user_portal.language` | string | — | — | `inherited` | `USER_PORTAL_LANGUAGE` | 否 | 是 | 否 | 是 | `container_recreate` | 默认中英文选择，不支持时英文回退 |
| `user_portal.password_bind_dn` | string | — | `""` | `static` | `USER_PORTAL_PASSWORD_BIND_DN` | 否 | 否 | 否 | 是 | `container_recreate` | 门户专属密码/解锁写绑定 DN |
| `user_portal.password_bind_password` | string | — | `""` | `static` | `USER_PORTAL_PASSWORD_BIND_PASSWORD` | 否 | 否 | 是 | 是 | `container_recreate` | 专属密码写绑定凭据，不交付浏览器 |
| `user_portal.profile_bind_dn` | string | — | `""` | `static` | `USER_PORTAL_PROFILE_BIND_DN` | 否 | 否 | 否 | 是 | `container_recreate` | 仅具 givenName、sn、displayName 写权的专属绑定 DN |
| `user_portal.profile_bind_password` | string | — | `""` | `static` | `USER_PORTAL_PROFILE_BIND_PASSWORD` | 否 | 否 | 是 | 是 | `container_recreate` | 资料专属写绑定密码；不交付浏览器 |
| `user_portal.protected_groups` | string | — | `[]` | `static` | `USER_PORTAL_PROTECTED_GROUPS` | 否 | 否 | 否 | 是 | `container_recreate` | 额外保护分组的 anchor JSON 数组 |
| `user_portal.protected_users` | string | — | `[]` | `static` | `USER_PORTAL_PROTECTED_USERS` | 否 | 否 | 否 | 是 | `container_recreate` | 额外保护人员的 anchor JSON 数组 |
| `user_portal.recent_window_seconds` | int | `5..300` | `300` | `static` | `USER_PORTAL_RECENT_WINDOW_SECONDS` | 否 | 否 | 否 | 是 | `container_recreate` | 近期认证窗口；默认 300 秒 |
| `user_portal.service_api_credentials_dir` | string | — | `""` | `static` | `USER_PORTAL_SERVICE_API_CREDENTIALS_DIR` | 否 | 否 | 否 | 是 | `container_recreate` | anasd 为此门户客户端准备的宿主专用令牌目录；只读挂载，与服务地址和工作区一起配置 |
| `user_portal.service_api_url` | string | — | `""` | `static` | `USER_PORTAL_SERVICE_API_URL` | 否 | 否 | 否 | 是 | `container_recreate` | 门户服务端调用 anasd 的 HTTPS origin；与工作区和令牌目录一起配置，默认关闭凭据获取 |
| `user_portal.service_api_workspace` | string | — | `""` | `static` | `USER_PORTAL_SERVICE_API_WORKSPACE` | 否 | 否 | 否 | 是 | `container_recreate` | 服务令牌已获授权的 anasd 工作区 ID；与服务地址和令牌目录一起配置 |

参数库存以 module.yml 为准。规则默认关闭，写绑定不自动扩权。Runtime 使用显式 environment，不交付 IAM 注册或通用应用 secret。

源码构建复用仓库的 `DOCKER_HUB_REGISTRY`、`GOPROXY_URL` 与 `CHINESE_BUILD_SPEEDUP`/`APK_MIRROR_URL`。`GO_MODULE_PROXY` 可单独覆盖 Go 代理；默认仍为官方地址。加速参数只影响下载来源，不关闭 TLS 校验。

## Hook 与 IAM

Hook 仅发布自己的 ANAS_IAM_CLIENT__USER_PORTAL__ 注册，PUBLIC_CLIENT 表示不向门户交付应用 API secret 的 PKCE 客户端。REAUTHENTICATION_CLIENT_ID/REAUTHENTICATION_REDIRECT_URI 由 Provider 生成单独原生应用，关闭自动登录与 signin session；近期窗口仍按签名 auth_time 校验，不能只依赖 max_age/prompt。没有新增 IAM 上游补丁。

## 数据流与安全

内存会话和一次性 state/nonce/verifier 有容量及 TTL。Cookie 为 Secure、HttpOnly、SameSite=Lax、host-only。账号 POST 必须匹配 Origin 和 CSRF；只有精确 Traefik peer 可到业务 API。LDAP TLS 校验 CA 和服务器名；失败不降级。

应用 API 复用 internal/appcatalog 的语言和 BuildView，固定策略必须启用、Approved、Allow、匹配 model/resource/Read/组集合，并与当前 AD 组交叉确认。enforce 的默认允许和管理员绕过不用于门户。图标读取使用 no-link reader 及内容摘要，授权先于文件读取。

基础 LDAP 动作限定为三个姓名字段、unicodePwd change/reset、pwdLastSet、lockoutTime 与单个 member add/delete；邮件目录候选的额外动作及权限见下节。以当前 anchor 找到 GUID 后进行稳定寻址；不接受任意属性、DN、完整 member replace 或命令。审计记录稳定引用和结果，没有密码/token 字段；意图先 fsync，普通非幂等操作的网络未知不自动重放，结果存储失败关闭后续写入。


### 资料与 ANAS 管理员管理

个人资料允许修改名、姓、显示名；邮箱、登录名、锚点只读，未接邮件模块不提供别名写入。资料在写入前逐字复核版本及旧值，门户内串行写入；同一 LDAP Modify 检查旧属性值。AD 的姓名匹配忽略大小写，因此不能承诺与外部工具之间的全局事务。分类开关同时控制用户应用和后台管理的小分类，保留两大组并记住当前浏览器偏好；密码/资料结果显示在表单旁，资料保存后立即刷新当前页的姓名摘要。未支持语言仍回退英文。

启用邮件目录管理时，邮箱页不再提示别名功能尚未提供，而说明地址变更仍需邮件服务确认。此文案不改变既有目录授权、写入或下游就绪规则；未启用管理时保留原提示。

`administration_enabled` 使用目录 Provider 注册的管理员组并绑定稳定标识，不以 IAM 原生管理员或名称前缀授权。默认管理列表只展示明确注册的 ANAS 组，按应用、能力、文件资源和角色分类；高级视图说明系统权限风险。不能重置本人密码、移出自身管理员路径或移除最后一个可确认的可用管理员。计算机、服务和信任主体不进入人员管理。

启用写入前，部署者在选定 Samba DC 内运行 `tools/provision-directory.py`，以私有标准输入提供确认串、实际 base_dn 和 profile/reset/group/create 四个随机密码；确认串为 `provision-user-portal-scoped-writers`。脚本创建 `svc_portal_profile`、`svc_portal_reset`、`svc_portal_group`、`svc_portal_create`，只增加特定属性/对象 ACL，不给服务账号域角色、不修改已有服务密码。随后将四个 DN/密码填入对应门户配置并重新部署。输入须保留在 0700 目录/0600 文件，不进入命令行、Git 或日志。该脚本是管理员运行的目录配置工具，不是门户 API。

姓名绑定只写三个姓名属性；密码绑定写普通人员的 reset/pwdLastSet/lockoutTime；成员绑定只写已注册且非域级组的 member。配置工具要求服务账号是普通用户、没有额外组且主组为 Domain Users，同时检查该主组的继承域权限；任一检查失败均不发放 ACL。初始配置显式拒绝密码绑定管理现有域级人员，判断包含直接、嵌套和 AD 主组权限；主组无法解析时停止配置。以后在门户外新增高权限人员或更改权限边界时，部署者须重新核对 ACL；目录 ACL 不能按 member 值限制目标，也不能代替门户每次动态权限检查。服务账号没有全域权限不代表凭据泄露没有风险。

资料写入成功后，即使后续读取失败，也保留已保存结果及请求编号，并提示重新加载；离开表单后迟到的资料响应不会恢复已退出的界面身份。

`domain_administration_enabled` 默认关闭；开启后受保护人员/系统组走独立确认：近期认证、限时一次性参数确认、同一登录人员的本人 LDAPS 绑定、原生 AD ACL。密码只用于一个请求，不跨请求保存；不是 MFA 或进程隔离的保证。推荐的专用受限绑定配置不长期持有全域管理凭据。组关系之外的自定义 ACL 权限仍以 AD 的最终拒绝/允许为准。

## 界面、语言与账号偏好

前端是无构建步骤的原生 JavaScript：`theme.js` 在样式之前同步执行，先套用本浏览器上次的主题；`i18n.js` 保存 zh-CN、zh-TW、en、ja、ko、fr、de、es 八种界面文字；`app.js` 按 `#/apps`、`#/account/<profile|security|groups|mail|log>`、`#/admin/users[/<anchor>|/new]`、`#/admin/audit` 渲染页面，未知地址回到 `#/apps`。全部文本以 textContent 写入，CSP 仍只允许同源脚本和样式。语言匹配与目录文本回退由 internal/appcatalog 统一完成：繁体地区归 zh-TW 并先回退简体中文，其他新增语言回退英文；内置条目的名称与简介八种语言齐全，其余目录文本仍只要求中英文完整。打开 Module 提供的应用入口（应用卡片、详情“打开”、常用入口、快速搜索、Mail 地址维护按钮）时，链接追加门户当前语言 `lang=<八种语言代码之一>`，已有查询参数与 `#` 片段原样保留，已有 `lang` 则替换；`GET /api/apps` 以 `language_links` 列出这些当前已授权 Module 条目的名称，不暴露来源路径。外部条目是第三方地址，链接保持配置原样。Module 收到后作为“门户语言”，在 Module 内另选的语言仍优先。

主题有跟随系统、浅色、深色三种，颜色全部是 CSS 变量，跟随系统时由 `prefers-color-scheme` 实时切换。工作台与管理模式分开；只有拥有人员查询动作的用户看到“管理”，管理侧栏只有人员与安全记录，不列应用（后台应用在工作台中）。应用卡片整块打开入口，右上角星标切换常用，底部「详情」打开页内详情（描述、分类、文档、加入常用）。⌘K / Ctrl+K 打开快速搜索：应用来自当前授权目录，页面按权限列出，人员结果只调用现有 `/api/users`。写操作只显示可确认的结果；改密成功提示使用新密码登录，不显示未跟踪的 IAM 同步和应用会话状态。内部 API/审计仍保留状态，失败和所有者移交的部分结果仍明确展示。重置密码与解锁位于危险操作区，确认与本人验证不变。

工作台的常用入口将图标置于名称上方。1440px 视口下常用六列、应用四列。手机常用三列，编辑时为前移、后移和移除按钮留出空间。360–720px 下应用双列，更窄时单列。名称与简介完整换行，操作按钮独立于整卡链接。详情弹窗按视口限高并可滚动。键盘聚焦时为顶栏和手机底栏预留空间。

默认工作台采用暖灰和深墨蓝两套配色，使用 CSS `light-dark()` 跟随当前明暗模式。仅图标的主题继续使用工作台配色。当前模式有导入配色时，未指定的颜色沿用 `internal/apptheme.Defaults` 校验时的门户基色，防止将部分覆盖与另一套底色混合。

近期认证有两种来源：OIDC 重新登录得到的已验证 `auth_time`，以及门户页内密码核验 `POST /api/reauth/password`。后者只接收 `{"password"}`，要求当前会话与 CSRF，按账号/IP/身份限流；门户重新读取本人目录对象，以本人身份做 LDAPS 绑定并核对 GUID、SID 与身份锚点，成功后把会话的 `VerifiedAt` 设为当前时间，在 `recent_window_seconds` 内有效。错误密码、停用、锁定、需改密一律返回同一 `authentication_rejected`；密码不记录、不缓存，成功与失败都写安全审计 `session.reauth`。界面在操作返回 `recent_authentication_required` 时弹出密码对话框，核验成功后自动重试该操作一次，取消则不执行。这条路径不经过 IAM，因此 IAM 将来启用多因素认证时不会要求第二因素，需要重新评审。

账号偏好（语言、主题、分类显示、最多 24 个常用应用）通过 `POST /api/me/preferences` 保存，`GET /api/me` 的 `preferences` 返回。写入要求当前会话与 CSRF，字段和取值使用白名单，不要求近期认证、不写安全审计。常用列表在返回时按当前授权过滤，保存时拒绝未授权名称。未登录页面只用本浏览器缓存；登录后账号偏好覆盖并更新缓存。

## 存储、备份与升级

私有 audit.jsonl 和 `preferences/preferences.json` 属于 workspace data，必须随 data 备份。偏好目录由启动阶段以 0700、uid 65532 创建；文件以临时文件加原子改名写入，读不出或内容损坏时使用默认偏好并拒绝写入，不覆盖原文件。会话只在内存，恢复不保留会话。未完成意图读取为 unknown；损坏日志关闭写入而不删除原文件。单实例持有文件锁，不新增数据库、缓存或同步守护进程。

## 验证

`go test ./modules/user_portal/portal ./modules/user_portal/hook` 覆盖 OIDC 时间/身份绑定、策略/AD 拒绝、CSRF、审计失败及不重放。关联 appcatalog 一同验证。界面用例 `node test-env/playwright/user-portal-ui.test.mjs` 与 `node test-env/playwright/user-portal-experience.test.mjs` 使用生产静态资源和模拟 API。服务器与浏览器入口、固定制品和逐 ID 验收结论维护在配套门户计划，未执行不算通过。

## 当前限制

历史首版基线的真实浏览器主要流程、LDAP TLS/ACL、写入未知与审计故障已通过；本轮扩展的验证状态以配套计划为准。逐 ID 结论及剩余项见 Module 私有计划。跨对象事务不在能力范围；其他应用退出不由本门户推断。正式 Dockerfile 已构建，Linux/amd64 制品在 finance 完成 95 项运行检查及 41 项首版判据。下载加速保持 TLS 校验。临时 reset 密码只在成功响应返回一次。外部应用会话状态不由门户猜测。英语技术文档与中文说明等价。

账号锁定或密码状态无法确认时关闭普通访问；只读状态不得把未知显示为正常。UserInfo 或 `/anas-account` 的当前状态字段缺失亦拒绝。审计查询按一次当前人员范围快照过滤。

提交前审查修复了公开改密的身份限流响应差异和无效成员请求的审计身份遗漏。本地回归通过；历史 95/95 与 41/41 属于修复前制品，当前正式制品需重新构建并在 finance 复验。

账户 API 格式由 `ANAS_IAM_BINDING__USER_PORTAL__OIDC_SELF_ACCOUNT_API_SCHEMA` 声明，只支持
`llng-account/v1`，其他格式拒绝渲染（2026-12-06 用户决定删除 Casdoor 与 Authelia Module，
原 `casdoor-account/v1` 路径随之删除）。LLNG 使用原生 UserInfo 及受限 `/anas-account` 插件接口，核对 token 主体、当前 AD
状态和实际准入规则，再与门户目录及应用配置取交集。缺字段、目录故障、规则不一致或重复
应用策略均拒绝。不增加门户持有的 IAM 管理员凭据。LLNG 实际门户验收仍在上线计划中进行。
LLNG 通过已验证签名、issuer、audience、nonce 和时间的 ID Token `amr` 声明识别 Passkey：必须包含 `webauthn` 且不含 `pwd`。只有这类会话允许 AD 强制改密或密码到期；缺失或格式错误的登录方式不得获得豁免。当前目录禁用、锁定、账号到期、未知状态和稳定身份检查保持生效，写入前同样复核。本人改密仍要求旧密码。近期认证过期时，Passkey 会话通过原生 OIDC 重新验证，返回后重新提交操作；密码会话保留页内密码核验。域级操作继续要求本人 AD 密码，不由 Passkey 代替。

门户以 `no_prior_release` 登记首次发布基线，不宣称存在旧版本升级通过结果。

Go 依赖采用 coreos/go-oidc 验证 OIDC 与签名登出，go-ldap 提交受限目录请求；x/net/publicsuffix 校验门户与 IAM 的同站关系。共享目录的 x/image 用于生成七档 PNG。这些库复用协议实现，不增加运行服务。

### 系统主邮箱与建号

`samba_dc.mail_domain` 缺省继承 AD DNS 域。例如 finance.hlong.wang 的 admin 获得 `admin@finance.hlong.wang`；设置为 hlong.wang 后，指定人员 OU 的主地址按 `用户名@hlong.wang` 维护。它不改变 AD 域、UPN、登录名或锚点。`mail` 完全由系统管理，页面不接受手工主地址；地址存在不代表邮件服务已经开通。

人员枚举、详情、姓名、密码、分组及域级操作均以 Provider 的用户 OU 及子 OU 为边界。ANAS 管理员可用“新建用户”创建普通人员；后端使用 `create_bind_dn/password` 指定的授权绑定，而不是使用前台操作者的域权限。推荐独立 `svc_portal_create`，授予用户 OU 的 user 创建权限，以及固定 Mail OU 内两类邮件资源的创建、读取和指定状态属性写权；不给已有人员的额外写权或资源 ACL 修改权。门户角色和后端目录授权分别检查。若指定域管理员作为创建绑定，门户进程会长期持有该账号既有权限，逐次域级验证并不能隔离这份凭据；默认专用受限绑定可避免这一点。

`POST /api/users` 只接收 `username`、三项 `profile`、`force_change`。登录名限 20 位 ASCII 字母、数字、下划线、点、连字符，并须能组成系统邮箱。邮箱、UPN 后缀、目标 DN、初始随机密码和锚点由服务器决定。候选源码先保存待执行主箱意图及唯一地址占用，再比较更新配置版本选出创建者，以一次原生 LDAP Add 写入人员，不授予管理组。回读核对人员 DN、二进制/文本锚点、objectGUID、姓名/地址及普通用户类型后，绑定 objectGUID 并分步提交地址和主箱。AD 提交不代表 DMS、云路由或 Webmail 已就绪。域级冲突预查询使用 critical 当前域搜索控制，并拒绝意外目录引用；不把部分读取当成无冲突。未启用邮件目录（`samba_dc.mail_directory_enabled=false`，门户没有邮件管理配置）时不预留地址：同一域级预查询覆盖登录名、UPN、`mail` 与 SMTP `proxyAddresses`，通过后直接以一次 Add 创建带系统主地址的人员，回读核对后返回；Add 响应丢失或回读不一致记为未知，不返回密码。之后首次启用邮件目录时，`bootstrap-mail-directory` 调用的主箱导入会为这些人员补建主箱与地址占用。

该动作需要近期认证、CSRF、当前管理员权限和持久审计；冲突或结果未知不得自动重试。密码不进入邮件操作记录，只有本次人员 Add 已确认且完整目录提交成功才在响应显示一次；对同一操作的内部核对不会重置密码或把另一份随机密码当成原密码。创建已开始但找不到匹配人员时保留 `creating`/未知，不自动重建人员或释放地址。内部恢复尚无管理员页面/API，HTTP 再次建号也不会复用旧人员标识。

这条候选路径要求 `anas.mail-directory/v1` schema、固定 OU 和受限 ACL 已就绪，缺失时关闭建号，不退回仅预查询。Samba 开发工具 `install-mail-directory.py` 已提供显式 OU/ACL 准备，并分离 reader、creator、address_writer、primary_writer；候选建号只使用 creator。现有 `tools/provision-directory.py` 尚未自动调用该工具或创建地址维护账号，正式初始化、所有主地址写入口及既有地址协调仍在邮件集成计划中；不能仅更新门户镜像就视为升级完成，业务域尚未应用该变更。

建号授权边界：finance Samba 4.23.6 的专用创建者同时成为新用户对象所有者，能修改该对象的 DACL（访问控制表）；临时原生 Owner Rights 规则未移除该能力。因此仅配置子对象创建 ACL 不能证明与后续高权限账号严格隔离。门户在加入域风险组前执行下一节的所有者移交并核对结果；默认创建绑定不应授予额外域权限。没有向正式 OU 添加全局 Owner Rights 规则，也没有新增 IAM 补丁。


### 邮箱与个人别名管理候选

开发候选增加 `GET/POST /api/mail` 及管理员 `GET/POST /api/users/{anchor}/mail`。仅当私有固定文件 `/run/anas/mail-management/config.json` 存在并通过校验时启用。文件 schema 为 `anas.portal-mail/v1`，含独立 `bind_dn`/`bind_password` 和 `policy`；writer 必须是 Service Accounts 的直接子项，并与只读、建号、密码绑定不同。文件必须由当前进程所有、0600、单硬链接且无符号链接。未知字段、尾随 JSON、缺省或 null 配额均拒绝。没有新增 manifest 参数或通用环境变量；正式 Hook、Secret 交付及挂载尚未接入，当前默认关闭。

邮件地址写入请求只接受一个 JSON Content-Type 和精确字段名，拒绝重复键（包括转义后相同的键）、大小写变体、null、非字符串及额外 JSON。操作 ID、版本、动作和地址必须存在，邮箱 ID 按动作规则校验；歧义请求在调用目录写入前拒绝。

`policy` 显式包含 `domains`、`protected_addresses`、`max_additional`、`max_aliases`、`capacity_bytes`、`send_per_minute`。计数上限为 0—1000（0 表示不允许新增），单箱容量为 1 MiB—1 TiB，发送速率为每分钟 1—1000000。后两项写入独立箱的目录配额，不代表 DMS 已执行；正式 Tutorial 和下游配额仍待接线。受管域及地址须规范化；没有无限默认值，普通用户的读取结果不返回保护地址清单。

POST 只接受 `operation_id`、`version`、`action`、`mailbox_id`（别名动作必填）及 `address`。动作限 `additional.create`、`alias.add`、`alias.remove`；人员归属来自当前会话或已授权管理员路径，拒绝浏览器提交 owner/DN/属性。当前 IAM、人员 objectGUID、近期认证、CSRF、受管范围与保护人员在准入及逐次写入前重新核验；管理员权限撤销或人员替换后停止后续写入。审计先保存意图，记录稳定人员/箱/操作 ID，不存地址正文或绑定秘密。

共享 Go `directorymail.ManagementDirectory` 复用两类 AD 对象及严格原子 Modify。主箱 `anasMailQuotaState` 只保存一项 pending 意图和最后回执，以主箱配置版本在各请求间串行计算配额；不增加数据库或常驻服务。独立箱先占址再建随机 ID 的箱，增删别名只 Add/Delete 对应 SMTP proxy，保留全部其他值。中断或响应丢失可用同一原请求恢复；重新提交不同操作/版本/操作者/策略不会接管待执行项。附加箱的别名变更在写入前后更新该箱版本，配合邮件只读端的末次版本复核；主箱使用自身操作两端的版本更新。移除后占用改为 retained，不删除箱、地址历史或旧邮件；主地址、旧主地址、保护地址和未明确纳管的历史别名拒绝移除。系统后缀变更与个人操作共用主箱版本，pending 个人操作期间不改默认地址。

本人“邮箱”页和管理员详情页显示箱、地址、配额及待恢复原操作，移除用页内确认；支持八语言、当前页响应隔离、原请求重试和手机宽度的长地址换行。AD 提交响应固定 `mail_ready:false`，页面明确目录保存与邮件可用分别确认。本人管理页可从已授权应用目录取得正式 mail Module 的 Go 入口，并在新窗口打开邮件服务；管理员查看他人时不附指向本人的入口。入口使用当前 IAM/AD 应用准入，不签发邮箱凭据、不将目录保存改为已就绪，后续状态和 Webmail 交接由 Go 核验。停用/地址移交 API、跨操作者恢复及完整上线仍待完成。实机及故障结果统一记录在根邮件集成计划 §4.21。

### 域风险组的对象所有权

向域风险组加人时，本人域绑定先将用户对象 owner 移交到同域 Domain Admins，以原生 critical SD Flags control 仅写 owner 并回读，再添加 member。所有权不确定时不加组；成员操作失败保留新 owner。API 和审计分别提供 ownership、membership，页面确认说明两步及部分成功。没有跨对象事务，外部工具并发修改仍须核实。指定创建绑定若本身已有广泛域权限，移交 owner 不会撤销它的其他 ACL/组授权。


## 分组共享清单与页内确认

分组信息由各 Module 的 `identity.groups` 声明。Core 在全部 calculate 完成后生成本部署唯一的 `shared/identity-groups/catalog.json`，Samba 与门户通过 `identity.group_catalog: true` 只读挂载到 `/run/anas/identity-groups`。应用入口组沿用既有 `identity.application_group` 和应用元数据；能力组从声明模块发布的列表按所属前缀选取。Samba 的通用组和 AD 内置组介绍在其 manifest 维护。旧 CSV 为清单投影，门户不再猜测 APP_/CAP_ 前缀类别。

默认只列出绑定到实际目录对象的受管组，按应用、能力、文件资源和角色展示名称及介绍。系统和其他分组置于页面底部的“高级”区域，默认折叠；未知组使用 AD 的现有介绍，没有则明确标注。中文/英文随页面语言，未支持语言回退英文。介绍是展示信息，域风险仍根据当前 SID、嵌套关系和 AD 权限计算。

页面宽度不超过 600 像素时，每组名称和介绍在上方，成员状态与操作在下一行；状态和按钮文字保持单行，较长组名在可用宽度内换行。

普通受管组（不含 ANAS 管理员角色组）添加直接执行；移除成员及建号、管理员资料修改、重置/解锁在页内对话框核对动作、目标和参数。系统组添加必须页内确认；受管域风险组同样保留本人域凭据及一次性确认。页面及写请求不提供操作理由或备注；写API拒绝已移除的 `reason` 字段。审计仍记录动作、对象、授权和结果，历史记录保留。取消/关闭不执行写入，不使用原生浏览器 alert/confirm/prompt。

ANAS 管理员角色组（含嵌套继承该角色的组）的加入和移出需要 5 分钟内真实认证、页内确认和限时单次参数确认，无需重复输入密码；该角色可管理全部人员和应用，在 anasd 启用 `trusted_proxy` 时还映射为控制台 owner。确认后仍由门户受限分组绑定写成员，不要求开启域级管理，审计规则为 `platform_admin_confirmed`。

域确认仅准备一次，绑定当前身份、完整参数和目录GUID的一次性 `proof`；目录对象被替换、改参、过期或重放均由服务端拒绝。

语言和分类下拉框使用原生select，统一文本内边距和箭头位置，支持键盘与窄屏；不增加自定义弹出菜单。

普通用户操作和 ANAS 管理员角色变更可复用 5 分钟内真实认证；角色变更仍须页内一次性确认，无需重复密码。系统/操作系统权限组及受保护账号操作保留每次本人域密码和原生 AD 权限验证。本人改密仍需原密码。退出回匿名首页，IAM 未确认时保留临时卡片重试且不报告完整成功。跨应用退出的实测范围及限制见配套计划 §19。


### 当前浏览器的退出清理

门户退出在删除本地会话后，先调用原生 IAM 退出，再通过已部署应用域名的固定 `/.well-known/anas/browser-logout` 路径清理 Nextcloud、Immich 的旧浏览器会话。该路径由同一个门户进程服务，限定原生模块来源、HTTPS 同站点及端口，使用短期签名请求和严格的 origin/窗口/nonce 消息校验；不接受外部条目提供任意退出脚本。

应用目录仍严格按权限过滤。用户确认的独立协议例外仅含域名、固定路径和仅可退出的随机凭证，覆盖已隐藏或不再授权应用的旧会话。Iframe 在应用 origin 内使用原生 Cookie 和退出 API，只返回退出状态；5xx、超时和仍有效身份都为未确认。部分失败可在刷新匿名 CSRF 会话后重试，始终提供返回主页；其他设备不按用户名撤销。实机覆盖范围和原生应用发起来源接线进度以配套计划为准。


用户已确认固定原生返回页 `/signed-out?native=1` 可在匿名状态读取同一份最小退出协议；业务目录与图标 API 不变。普通匿名首页不发布应用域名；带主动退出抑制标记的首页及固定原生退出页允许固定桥域名，重载后可刷新匿名 CSRF 并重试。跨站点导航或没有 Fetch Metadata 时需点击页内继续，同站点原生跳转自动继续并使用匿名 CSRF 会话。

重载退出结果页时，若 bootstrap 已确认新的门户登录，页面清除旧退出结果并返回应用页；匿名会话仍保留部分失败结果和重试入口。缓存不能覆盖当前认证状态。

原生 IAM 后台退出通知若在 bootstrap 与退出请求之间撤销门户会话，前端仅在退出 API 明确返回 403 `csrf_rejected`（尚未执行退出）时，重新获取 CSRF 并重试一次。重复拒绝、5xx 或网络未知不自动重放；该恢复不适用于资料、密码、建号或分组写入。

### 应用图标主题

`theme` 继续表示系统/浅色/深色；账号偏好的 `icon_theme` 独立选择图标主题，空值跟随全站默认。内置 `original` 保留原图，`soft` 是简约几何风格。个人设置不修改 IAM。全站默认从 `application_catalog.icon_theme` 冻结到现有共享目录，供 IAM 与门户共用。

当前 ANAS 管理员可在 `#/admin/themes` 导入和导出数据主题包，导入要求 CSRF 与近期认证；导入后全站可选，不自动改变任何偏好或执行 apply。协议为 `anas.application-theme/v1`，仅接受名称、允许的十六进制配色、PNG 字节及出处；拒绝任意 CSS/脚本/SVG/外链图片和未知字段。每图512–2048px正方形、最多2MiB；每包最多32MiB、128图，私有库最多8个导入主题且总计32MiB。正文与背景等文字配对要求至少4.5:1对比度。

`GET /api/themes` 只返回主题显示信息，不含应用全集。`GET /api/assets/{name}/{size}?theme=ID` 先验证所属应用当前权限再读取主题图；缺图保留原图，失效选择回退全站默认并在设置页提示。`GET /api/themes/{id}/export` 只允许管理员读取完整包；配置冻结而不在可写库中的全站主题不提供下载。`themes/*.json` 与偏好一样保存在私有数据卷，0700目录/0600文件，原子写入，重启读取；同名不同内容拒绝覆盖，损坏文件保留但不列为可用。

图标来源、共享制品及管理员设置方式见[主题指南](/guide/application-themes)。新增验证入口为 `node scripts/application-themes.mjs --check`、`go test ./internal/apptheme ./internal/appcatalog ./modules/user_portal/portal` 和 `node --test test-env/playwright/application-themes.test.mjs`；真实主机结论仍以跨Module配套计划为准。

### 原生 IAM 登录外观与改密入口

从门户点击登录会将当时的明暗模式作为 `theme=dark/default` 参数传给 IAM；系统模式在点击时解析，已打开的 IAM 标签页不会实时跟随。门户以 `hidden: true` 的专属品牌声明给 IAM 登录及再次验证页提供512px圆角logo，不增加可见自链或准入组。
门户固定的 `/#/recover` 页面验证旧/临时密码后写入 AD，不增加 IAM 目录写权限。原 Casdoor 登录页的首次／到期改密入口与 AUTHUX-R-005 失败引导随 Casdoor Module 删除（2026-12-06）；LLNG 是否提供同等入口待用户确认。

### 非 IAM 后台登录信息

明确声明本地凭据来源的 Module 管理入口可以显示“获取登录信息”。门户按当前 IAM 应用策略、目录准入组和 ANAS 管理员角色过滤 `credentials_available`；普通用户、IAM 入口、外部条目、未声明凭据的入口均不显示。`POST /api/apps/{name}/credentials` 再次检查这些条件、同源 CSRF 和当前会话最近 5 分钟真实认证；已有认证可复用，过期时使用现有页内本人密码验证，不额外要求域级操作确认。

该功能默认关闭。同时配置以下三个参数后启用：

| 参数 | 内容 |
| --- | --- |
| `service_api_url` | anasd 的 HTTPS origin，例如 `https://anasd.example.net:8443`；不接受路径、用户信息或查询参数 |
| `service_api_workspace` | anasd 已授权的工作区 ID |
| `service_api_credentials_dir` | 宿主上该门户客户端的专用令牌目录，与 anasd 登记的交付目录一致；只能挂客户端目录，不能挂整个 `/run` |

首次启用前由 anasd 创建客户端专用目录及其权限；Compose 禁止自动创建已配置的目录，避免 Docker 抢先创建后与 anasd 的安全检查冲突。Compose 将专用目录只读挂载到 `/run/anas/service-client`；`token` 是完整服务令牌，服务端每次调用时重新读取。未启用时只读挂载 `${ANAS_MODULE_RUNTIME_STATE_PATH}/disabled-client`，其中仅有空的 disabled 标记文件。渲染和恢复均由运行文件机制生成标记，门户数据目录交给容器初始化。配置的目录及文件必须允许门户 UID/GID 65532 读取，并拒绝其他用户读取；令牌由 anasd 维护，门户不写入。目录已存在但令牌尚未发布时不影响门户启动：获取请求暂时失败，后续请求自动读取新发布文件。服务令牌不进入浏览器、应用目录、偏好、审计或模块环境变量。

门户通过现有 CA 信任包验证 anasd TLS，向 `POST /api/v1/service/workspaces/{workspace}/applications/{application}/credentials` 发送 Bearer 服务令牌、当前操作者 anchor 和随机请求 ID。禁止跟随重定向；仅在 401 后重新读取到不同令牌时重试一次。网络、TLS、服务拒绝或文件不可读均返回不含后台错误正文的不可用提示，不缓存后台账号密码。anasd 决定该服务可用的 API 和资源范围，门户决定具体用户权限。

获取前先持久写审计意图，返回前重新确认会话、目录角色与 IAM 权限并持久写结果；任一步失败不交付密码。审计动作是 `application.credentials.read`，只含操作者、入口、请求 ID 和结果。页面分别提供用户名、密码复制按钮；密码默认遮盖，关闭、页内导航或退出时清空输入，晚到响应不能重建弹框。剪贴板中已复制的内容由用户管理。

本地验证为 `go test ./modules/user_portal/portal ./modules/user_portal/hook` 和 `node --test test-env/playwright/user-portal-credentials.test.mjs`。后者使用真实门户界面与模拟 API；不代表真实主机、anasd 或目标后台的验收。

LLNG 门户退出使用 discovery 的标准 `end_session_endpoint`。`POST /api/logout` 先删除
本地会话，再返回带 `client_id`、原已验证 `id_token_hint`、精确登记的
`/oidc/logout-callback` 和随机 state 的浏览器跳转。state 保存在既有有界一次性流程存储中，
绑定独立 Secure/HttpOnly Cookie；过期、错浏览器、错误流程及重放不确认中央退出。
回调不创建登录会话，界面仅根据服务端确认展示结果；离开后未收到回调时保留部分完成并允许
重试。IAM 不可达不影响本地失效。
ID Token 只保留在内存会话并用于标准退出提示，不进入持久状态、日志或审计。

退出完成提示仅确认结果列表中的项目，不据此声称未列出的应用或不支持通知的应用也已退出。

邮件受管接线候选：Samba 明确启用目录邮箱并提供完整限额政策及独立 creator 身份后，Hook 固定门户建号身份，不接受与其冲突的自定义建号绑定。门户 runtime 仅保存冲突检查政策，不再交付地址写入 Secret；地址写身份由邮件 Module 的私有 binding 接收；启动时从只读输入复制为当前启动身份所有的 0600 文件，完成配置读取后沿用现有降权过程。禁用时私有空输入清除旧运行副本；runtime_restore 可重建绑定。新增 DAC_OVERRIDE 只用于根身份读取主机 0600 输入，服务请求阶段仍为 UID 65532。门户依赖通用 OIDC 能力，不强制绑定特定 IAM Module。Samba 自动引导、完整双方 Provider、正式容器及业务部署尚待验证。


正式启动先按已打开的固定 DATA 挂载描述符检查根目录：仅接受无其他用户写权限的 root 目录或已有 UID 65532、0700 的目录，将 root 挂载目录连同既有私有子目录交给 UID/GID 65532 后再降权。Core 创建的 root:0700 根目录必须处理，否则即使 audit 子目录归属正确，降权后仍不能访问。拒绝外国所有者、可共同写入或已暴露的既有目录，不递归修改未知文件；原生正式启动和 root 容器权限回归结果见根计划。

### 建号前的邮件地址冲突查询

启用邮件管理后，建号页面通过管理员限定的 `GET /api/users/mail-conflict?username=...` 查询当前完整地址。查询同时覆盖 AD 地址占用对象及尚未迁入资源对象的既有 `mail`/SMTP `proxyAddresses`，读取失败返回不可核验，不能显示可用。接口只读，不预留或释放地址；最终建号仍重新执行目录占用选举。

冲突页显示地址类型及有权查看的归属，允许更换用户名，或在新标签页打开邮件服务的原人员地址管理，再重新读取占用。系统主地址、保留占用和受保护地址不提供维护选择；邮件服务重新核验权限、当前版本及进行中的操作；域外人员不泄露归属。移除别名继续保留占用，不能将此查询或维护链接视为已完成管理员地址移交；显式移交另按 MAILMOD-R-068 实施和验收。


### 登录页主动检查 IAM 会话

匿名用户进入普通登录页，或页内导航遇到会话失效（401）时，先刷新匿名会话绑定，再用隐藏 iframe 请求 `/login?check=1&frame=<随机 nonce>`，通过现有 OIDC 授权码流程发送 `prompt=none`。主文档保留，成功后在原文档恢复原路由，不做整页导航。授权仍验证单次 state、独立浏览器 Cookie、nonce、PKCE、签名及 IAM/目录准入，保留真实 `auth_time`。

iframe 回调只暂存验证结果 30 秒，不直接建立门户登录；结果文档只允许门户同源嵌入，业务页面继续禁止嵌入。结果消息仅包含协议、随机关联 nonce 和状态，不传递身份、认证码或令牌。父页面核对 origin、来源窗口及 nonce，确认仍在等待后，以原匿名会话和 CSRF 调用 `POST /api/login-check/complete`，重新核验当前 IAM/目录准入，原子消费同一个结果并旋转门户会话；后台撤销也会删除暂存结果。退出、会话过期或已被手动登录替换时拒绝确认；没有父页面确认的迟到回调不能登录。

无 IAM 会话或需要交互时原地保留手动登录；失败、浏览器阻止或 20 秒超时显示重试，不自动改为整页跳转。离开页面、进入恢复页或手动登录时移除 iframe、监听器及定时器并取消待处理请求。常规手动登录和重新认证继续使用原生顶层授权流程；旧版顶层静默检查入口保留兼容，新的自动检查不使用它。认证失效或身份切换时清空旧应用目录、偏好和弹窗；旧认证发出的迟到响应不能覆盖当前界面。

检查中、失败和重试提示显示在登录卡片中，排在登录与密码恢复入口之后，不使用页面顶部通知栏，不挤动这两个入口；切换界面语言时保留当前检查提示。

已有门户会话、退出结果页和密码恢复页不自动发起检查。隐藏检查直接保留父页面当前路由；旧式顶层流程沿用当前标签页内已有安全的 hash 恢复规则。2026-10-30 已在 ln 隔离环境通过 Casdoor 固定源及当前 LLNG 2.23.4 的真实浏览器会话验证；[配套验收计划](../dev-docs/plans/archived/iam-session-check.md)记录源码、重试和边界，完整邮件下游及 Core 部署验收仍归邮件计划。

地址管理已迁至邮件服务。门户不再暴露 `GET/POST /api/mail` 与 `GET/POST /api/users/{anchor}/mail`，账号页面不提供邮箱管理页签。保留人员资料中的只读主地址及建号冲突查询；普通创建提交仍由目录原子占用检查决定能否建号；独立移交协调器仅在 Mail 完成旧归属撤销与声明移交后，才分段执行明确授权的建号。升级时应一起重新生成门户和邮件 Module 的 runtime binding，旧版门户地址写凭据配置会被拒绝。


## 后台退出展示

卡片正文与关闭按钮使用独立列，详情和重试占整行；应用名称和结果分列换行，避免长翻译重叠。账号操作确认框的定义列表样式与临时提示隔离。

退出立即清除可见个人信息，以同文档 history.replaceState 回 `/` 匿名首页；跨应用 iframe 仍在当前文档中清理。右下角一张临时卡片不占页面布局、不抢焦点，默认汇总、展开后显示门户、统一登录和 Immich/Nextcloud 等固定产品名称，不暴露隐藏目录的私有名称或说明。仅原生复查确认后记为完成；网络异常/超时记未知，明确仍有效记失败。关闭卡片不取消清理，重试只重新执行未确认的 IAM/应用；本地 CSRF 会话可刷新以领取新退出票据。LLNG 仍执行标准原生顶层往返，回调恢复同一短期结果。

后端主动退出设置 HttpOnly/Secure/SameSite 的同源抑制标记（30 天或显式登录清除），bootstrap 返回 silent_login_allowed。登录流程绑定原会话，回调原子旋转；被替换的会话不能访问 API，只在原到期时间内允许其 CSRF 撤销同浏览器后继会话，覆盖回调与退出并发。浏览器同步退出意图、拒绝迟到响应，恢复 BFcache 时先清除个人 DOM 再检查当前状态。

sessionStorage 回执最多保留 10 分钟，仅操作 ID、到期、应用名称和状态，不含账号、URL、票据或 token；进行中断恢复为未知。成功卡片 8 秒后消退，失败/未知可关闭或重试。无需用户通知数据库或推送服务。本轮是否已部署及逐项验收见[专项计划](../../../dev-docs/plans/archived/auth-entry-and-signout.md)。


登录、隐藏检查和重新认证以标准 `ui_locales` 把当前语言传给 IAM；匿名页面接受 `lang` 参数，账号已登录后的偏好优先级不变。


门户改密页接受 expired/change_required 的 reason 参数并以八语显示原因。reason 查询参数不构成认证或权限凭据；原 /api/password/recover 的 CSRF、限流、目录状态重读、旧密码核验及审计规则不变，完成后重新正常登录。

受限改密页可从 `username` 查询参数预填用户名（最多64字符且不含控制字符），保持可编辑；所有密码字段保持空白，忽略 URL 中的密码参数，仍由用户重新填写旧密码并经目录验证。

收藏仅通过现有偏好接口保存，成功后更新星标和常用区域，不重新构建工作台或请求应用目录；搜索文字、分类选择、现有卡片、焦点与滚动位置保留。保存失败恢复星标状态并显示错误。

LLNG 普通门户退出登记按会话 `sid` 通知，保留其他独立浏览器。目录安全事件经重新认证客户端转交父应用时仍按用户撤销；不把重新认证客户端的 sid 当作父应用会话。

## 专用地址移交建号协调

独立 `/mail-transfer` 页面与 `POST /api/mail-transfers`、`POST /api/mail-transfers/{id}/authorize`、`GET /api/mail-transfers/{id}` 只管理本端持久准备和明确确认；普通 `/api/users` 不新增释放地址或越过冲突的选项。PrepareAccount 只准备精确新 owner 的待建 mailbox/creation operation，不能占用原地址。固定机器入口 `/internal/mail-address-transfer/{action}` 仅接受 Core 目的专属一次票据和规范请求体，不接受浏览器 cookie、Origin 或被转发的 Authorization。

用户名或 UPN 已被占用时，准备在任何目录写入之前被拒绝，`POST /api/mail-transfers` 返回 `409 username_unavailable`，日志记为 `unknown`/`prepare`/`conflict` 且不做恢复读回；同一操作重放仍返回 409，机器入口 `inspect` 对它返回 `409 preparation_refused`。页面提示换用户名并清除该准备编号。其他准备失败仍可能已有部分写入，按结果未知处理，读回失败返回 `503 observation_unavailable`。

浏览器 `authorize` 接口的 `confirmed:false` 仅在审阅为空时更新最长 90 秒的会话授权，用于授权过期、门户重启或准备结果未知后的恢复，不算确认。`confirmed:true` 必须已有审阅，并绑定其完整摘要；审阅绑定后不能再用 `confirmed:false` 替换授权。两种请求都检查当前会话、CSRF、人员权限、配置和操作版本。页面在绑定前显示“继续授权”，绑定后显示完整内容和确认按钮；旧页面版本冲突时，须重新读取并勾选确认。服务间 `review` 负责绑定，`authorize` 只核对。

Portal 使用自身当前服务 grant 通过正常 HTTPS Core 消费 Mail 的前向票据；每个实际 LDAP 写入前，另用自身反向 grant 领取精确 `authority` 票据并回调固定受信 Mail origin。票据绑定双方服务、workspace、action、body digest 和原有效期，不能提供人员权限。Portal 自己重新检查真实 session/family/generation、IAM 身份、目录稳定 GUID、当前管理/创建权限与近期认证；Mail 回调只按原 operation/effect 的服务器保存会话重读当前权限、配置、epoch 和明确确认。两边证明最多 5 秒、原确认最多 90 秒，慢请求不能延长它们。

`CreateBind` 只存在 Portal 私有配置。新 journal 使用已有 securefs 私有目录/文件、排他锁及 fsync 的规范 append 记录，最多 1024 个操作、每操作 64 个 revision、32 MiB 文件；外部 I/O 不持 journal 锁。记录保存非密码 intent、完整 review、目录对象和阶段，不记录随机初始密码或服务 token。开始阶段先持久化；只有原子 `StartCreation` 的唯一赢家可执行一次 User Add。丢失 Add 回复或进程重启进入未知，仅精确读取 intent、owner、binary anchor、GUID、mailbox、creation operation 和原 transfer history 才能继续确认；不会再次 Add。

真实 LDAP 使用原十秒 dial/bind/每操作 timeout，并由请求/原授权截止关闭连接。Prepare 的专属请求/写截止为 260/265 秒；browser read/authorize 为 65/70；peer inspect/recover 为 180/185，authorize 为 85/90，commit 为 540/545。实际效果还受原 90 秒确认截止约束。OIDC 每次十秒、当前权限复核最多 60 秒，反向 Core issue 十秒、Mail callback 45 秒；每个写操作独立复核，外层长窗口不是权限续期。其他原 60 秒端点不变。

公开页面八语言展示精确服务器 tuple 和各步结果，不提供 proof/pass 字段。无效或不明确的写回应禁用继续写，先读取保存状态。目录完成不代表 Mail readiness、首次启用或公网验证。新 T116 的组件、受控 UI 与真实 PG/跨服务/AD 验收分别记录，不能将候选实现或旧创建成功当作 R068 已验收。
