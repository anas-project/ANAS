---
doc_type: plan
status: implementing
created: 2026-10-23
updated: 2026-12-18
---

# LLNG 上线实施计划

> **2026-12-05 用户决定重新启用 LLNG**（撤销 2026-12-04 的弃用），Module 状态恢复为 `developing`，本计划继续推进。依据是同日开源 IAM 调研：没有候选能零补丁满足要求，按源码补丁数 LLNG 最少。应用侧须遵守统一的 [IAM 退出与撤权契约](../../../../docs/architecture/iam-logout-revocation.md)。弃用期间的结论与证据仍有效。

> 本轮范围（2026-11-02 用户确认）：应用侧 OIDC；IAM 保留并验证 SAML 提供能力，不新增应用侧 SAML 适配。应用/SP 的 SAML 接入及 SLO 后置，旧轮次的未执行记录仍保留。用户另已确认增加 Nextcloud 小型退出扩展，补齐一次性 state 与 IAM 故障时本地优先退出。当前各里程碑仍等待本轮实际验收收口。

依据：[需求矩阵](../requirements/llng-production-readiness.md)。用户已确认完整方案。
复杂度高：跨 AD、LLNG、门户、应用会话和持久凭据；复用现有事件生产者、数据库及原生认证
扩展点，不另建业务用户目录或消息服务。独立恢复管理员明确排除；密码到期不阻断 Passkey。

## 需求归属

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M1a：版本与启动基线 | LLNG-READY-R-001 | 已完成；2026-12-06 nans r17 候选全新安装与 2.23.2→2.23.4 旧版升级通过；本版只验收 amd64 |
| M1b：LLNG 资源测量 | LLNG-READY-R-009 | 已完成；2026-12-06 nans 对 r17 候选只测 LLNG 自身（含必需目录消费者），2026-10-23 finance 比较保留为历史基线 |
| M2：目录事件与会话撤权 | LLNG-READY-R-002、LLNG-READY-R-003 | 已完成（本版范围）；2026-12-06 nans r17 g1 矩阵 73 项、T-001 17/17 与原生 Perl 190 项通过，Vikunja 按限制记录（见“2026-12-06 M2 收口与 r17 镜像基线”） |
| M3：Passkey | LLNG-READY-R-004 | 已完成 |
| M4：门户与主题 | LLNG-READY-R-005、LLNG-READY-R-007 | 已完成 |
| M5：全部适用 Consumer，OIDC 优先、SAML 后置 | LLNG-READY-R-006、LLNG-READY-R-010 | 已完成（本版范围）；2026-12-06 nans SAML 8/8 与 Forgejo/Immich 管理员角色撤销通过；不含 Gopeed、NetBird、应用侧 SAML 与 ARM64（见“2026-12-06 发布范围”） |
| M6：恢复与轮换 | LLNG-READY-R-008 | 已完成；2026-12-06 nans r17 候选空库恢复、损坏归档拒绝及签名键/客户端/服务凭据轮换全部通过 |

## 检查表

- [x] 完整高复杂度方案获用户确认，明确两项策略。
- [x] 上游版本改为 2.23.4，实际包版本 2.23.4-1；未发布正式 revision。
- [x] 修复启动 ping 管道提前退出导致的 SIGPIPE；新增延迟回复正例与解析失败反例。
- [x] 完成版本回归、旧版本升级与资源比较，记录最终镜像。
- [x] 修复邮件接入复测发现的 PostgreSQL 驱动首次加载超时及常驻工作进程重载失败；固定入口预加载，实际冷启动与持久配置重启后门户/Go/Roundcube OIDC 均通过，见邮件计划 §4.26。
- [x] 实现并验收事件消费与真实会话撤权（本版范围，2026-12-06 nans r17）。
- [x] 实现并验收 Passkey 与目录状态边界。
- [x] 实现并验收现有门户、近期认证与主题。
- [x] 完成 SAML 与全部适用应用矩阵（本版范围，2026-12-06 nans）。
- [ ] 完成空环境恢复、凭据轮换和发布门禁；全部通过后才能标记 release。

## e2e 执行记录

| 需求 ID | 脚本 | 环境 | 执行日期 | 结果 |
| --- | --- | --- | --- | --- |
| LLNG-READY-R-001 | 历史升级/改密；正式邮件接入的实际 OIDC 冷启动 | finance 独立 Docker | 2026-10-26 | 2026-10-23 的 2.23.2→2.23.4/五项改密通过基线保留；2026-10-26 重开后以入口预加载修复 Pg 首次 TIMEOUT，固定运行镜像的冷启动及持久配置重启后实际门户/邮件 OIDC 通过；完整发布和其他消费者范围仍未完成 |
| LLNG-READY-R-001 | T-008 `llng-upgrade.spec.mjs` 与全新部署 | nans 隔离 Docker（r17 候选） | 2026-12-06 | 全新安装与 2.23.2→2.23.4 升级通过，见“2026-12-06 nans 发布验收” |
| LLNG-READY-R-002 | `journal.t`、`watch.t`、`llng-portal.spec.mjs` | finance 独立域 | 2026-10-23 | 真实 LDAPS→审计→事件→后台登出、回调失败/重启、日志半行/重复轮转/缺口/损坏游标恢复通过 |
| LLNG-READY-R-003 | `DirectoryRevoke.pm`、`llng-portal.spec.mjs` | finance 独立域/实际 user_portal | 2026-10-23 | 禁用、直接/嵌套组撤权、另一用户及无关客户端保持通过；Vikunja 例外真实差异通过，删除（中央会话）、锁定及管理员角色撤权通过；其他消费者仍待验 |
| LLNG-READY-R-002 | T-001 `llng-portal.spec.mjs`、原生 `journal.t`/`watch.t` | nans 隔离 Docker（r17） | 2026-12-06 | 通过：游标、接收端故障、重启与不完整尾记录；Perl 190 项两次通过 |
| LLNG-READY-R-003 | g1 矩阵 `xrun.py`（g1-r17c）、T-001 `llng-portal.spec.mjs` | nans 隔离 Docker（r17） | 2026-12-06 | 通过：4 应用 73 项与 T-001 17/17，见“2026-12-06 M2 收口与 r17 镜像基线” |
| LLNG-READY-R-004 | `llng-passkey.spec.mjs` | Chromium 虚拟认证器/独立域 | 2026-10-23 | 原生及门户矩阵、重启/空库恢复、真实删除与同名重建拒绝旧凭据、重新登记全部通过 |
| LLNG-READY-R-005 | `llng-public-oidc.spec.mjs`、`llng-portal.spec.mjs` | finance 独立域 | 2026-10-23 | 公共协议、真实门户登录/应用交集/密码与 Passkey 近期认证/普通用户边界通过；本人资料/密码写入与委派管理通过；门户双向退出、IAM 故障时本地退出及一次性 state 边界通过 |
| LLNG-READY-R-006 | T-010、固定 crewjam SP 与原生 LLNG | finance 隔离假域/正式 df3c2e5d 镜像 | 2026-11-03 | df3c2e5d 协议10项/浏览器8项通过；95e820b0 新注册别名协议10项及清理通过；双架构与整体矩阵仍未完成。应用侧 SAML/SLO 仍后置 |
| LLNG-READY-R-006 | T-010 `llng-saml-native.mjs`、`llng-saml-fixture.py` | nans 隔离 Docker（r17 候选） | 2026-12-06 | 8/8 通过（含篡改断言拒绝），见同节 |
| LLNG-READY-R-007 | `llng-theme.spec.mjs`，原生 CSS/JS 与应用目录配色 | 中英文桌面与窄屏浏览器 | 2026-10-23 | 最终候选四组浏览器检查与窄屏中文截图复查通过 |
| LLNG-READY-R-008 | `llng-recovery-fixture.py`、`llng-recovery.spec.mjs` | finance 新建空数据库/配置目录 | 2026-10-23 | 空库恢复、既有 Passkey/身份、损坏归档/既有目标拒绝、OIDC 签名与客户端秘密、LDAP/SCRAM 凭据轮换和回滚通过；SAML 签名过渡随 SP 后续验收 |
| LLNG-READY-R-008 | T-005 恢复/损坏归档/三类轮换 | nans 隔离 Docker（r17 候选） | 2026-12-06 | 全部通过，见同节 |
| LLNG-READY-R-009 | `llng-resource-comparison.py`、`llng-resource-benchmark.py` | finance 同主机/目录/PG | 2026-10-23 | 双方各 60/60，已计必需消费者；共享主机压力与 swap 限制已记录 |
| LLNG-READY-R-009 | T-007 `llng-resource-benchmark.py`（只测 LLNG） | nans 隔离 Docker（r17 候选） | 2026-12-06 | 60/60，llng 负载约 190 MiB、59% 单核，耗时中位 476 ms，见同节 |
| LLNG-READY-R-010 | 实际门户、Nextcloud、Vikunja 浏览器与目录事件套件 | finance 隔离环境 | 2026-10-23 | 三个 OIDC 应用部分矩阵通过，Vikunja 后台退出例外已确认；本轮全部10个现有 OIDC Consumer 已确认；Nextcloud 原生 HTTP 退出/state补验通过，目录/浏览器和其余消费者未完成；IAM SAML 协议/浏览器及新注册别名协议补验通过 |
| LLNG-READY-R-010 | LOGOUT-R-022、IMMI-R-010 管理员角色撤销 | nans 隔离 Docker（r17 修复后） | 2026-12-06 | Forgejo 10 秒、Immich 11 秒撤销管理员会话与凭据，见同节 |

## 基线与当前结果

初始源码 HEAD `058d5c2ce87253897e1619b762f42cef9c3e71ee`；最终工作区 HEAD
`a9242c2acef71e14a1a3097c3fb59bf5fc1a9d59` 加本任务变更。历史升级仍固定前者原始源码。
测试仅使用 `whl@finance.hlong.wang` 的独立 Docker socket
`/run/anas-llng-test-1023.sock`，data-root
`/home/whl/anas-llng-ready-test-20261023/docker`，独立域 `LLNGTEST.INVALID`。
生产 Docker 仅只读导出缓存镜像。其他任务的隔离 Docker 不参与本测试。

原始脚本、日志和后续证据位于远端测试目录及 Git 忽略的
`test-env/reports/llng-ready-20261023/`；最终摘要、校验和及清理结果待补。
历史 2.23.2 五项改密通过基线保留在[改密计划](./llng-password-change.md)，
本轮 2.23.4 结果单列。该计划因重启回归失败已重开，必须在最终镜像回归后关闭。

初步代码核查：原生 Manager `userLogout` 可向 Portal `/admintokenrevoke` 发起 SSO/OIDC
撤销。后续验证应走这一原生流程，不能把直接删除数据库会话视为下游退出成功。


Passkey 已接入原生 Choice 和设备注册配置，增加 WebAuthn 校验依赖及持久查询索引；
不可变 anchor 查询与目录状态规则已落地，尚待实际浏览器/目录状态矩阵验收。
密码是备用首因素；登记 Passkey 不自动开启强制双因素。

2026-10-23 Passkey 实测发现第一版目录状态规则使用 `time()`，被 LLNG Safe 表达式沙箱拒绝；
上游 GrantSession 跳过无法编译的规则，导致锁定用户仍被授予会话。该候选失败，不能发布。
已改用原生 `_lastAuthnUTime`，并处理实际 LDAP 返回的重复 computed 属性值；单元测试改为
在 Safe 中编译和执行表达式，实际锁定/到期矩阵待修复后重跑。此前登记、首因素、强制改密、
改名保留实际 Vikunja 用户 ID 和禁用拒绝已分别观察通过，尚不构成整项验收。

后续候选已通过锁定及账户到期拒绝。设备管理发现原生激活值 `0` 会隐藏删除入口，改用
假表达式 `0 == 1`，维持两种独立首因素。双 worker 连续登记又观察到旧 SSO 缓存覆盖
前一台新设备；关闭进程内及本地会话缓存后，本轮 2.0 分钟完整浏览器用例通过：双设备登记、
首因素与真实 Vikunja 回跳、强制改密/自然到期允许、改名不换号、禁用/锁定/账户到期拒绝、
删除主设备后主设备拒绝且备用设备与密码有效。证据 `passkey-browser.json`；两个失败候选
分别保存为 `passkey-browser-remove-selector.json` 和 `passkey-browser-stale-registration.json`。
此结果尚未覆盖目录删除、重启、恢复与全部 Consumer，M3 保持实施中。

目录订阅第一版复用 LLNG 原生 Perl 会话与 OIDC 签名 API；同镜像独立非 root 进程，
只读配置/日志，私有持久游标及待通知文件。74 项原生运行时单元测试通过（包括日志完整尾行、
轮转、重复/冲突、保留缺口、游标损坏、突发防抖、周期核对、回调失败重试和重启）。
Samba 补充锁定/账户到期属性名，成功发布事件后立即刷新健康文件序号，36 项生产者测试通过。
当前 Vikunja 2.4.0 没有标准后台登出接收接口，SAML 浏览器单点登出也不能冒充后台撤权；
对应通知将保留为失败，不允许据此关闭 R-003/R-010。后续须在完整消费者矩阵中记录具体限制。

门户源码适配正在进行：`llng-account/v1` 本人 API、S256/近期认证、原生规则与目录现值的
交集；新增 OIDC/SAML 请求时目录复查。完整门户验收及事件消费者矩阵仍未完成。

真实门户已通过登录、本人资料、原生准入与应用目录交集、再次输入密码的近期认证以及普通
用户不可枚举其他账户。隔离夹具最初将近期认证窗口设为 5 秒，在共享主机慢响应时曾出现
认证完成后已过期的测试失败，改为 30 秒并仍等待其真正过期；最终候选须重新跑完整矩阵。

`portal-events.json`：真实 LDAPS 修改临时账户，Samba 原生审计生成持久事件，LLNG 消费者
完成原生后台登出，传播用时 16849 ms。禁用期间浏览器停在空白页，未请求受影响用户 API；
待回调确认后重新启用 AD，受影响旧 Cookie 仍为 401，另一用户旧 Cookie 为 200。
本次候选镜像 config digest `sha256:db6bd8f89313a44294e051a62b51d9e3d6aa7b59b7f6ef0c9f91dcb8320c479b`。
初期失败分别来自夹具直写 sam.ldb 绕过审计、交互模式将审计写向 stdout，以及生产者健康序号
到全量扫描时才刷新；实际审计发布改用 LDAPS、文件日志，健康序号已修复。失败证据保留在
`portal-browser-local-db-write.json`、`portal-browser-audit-not-initialized.json` 和
`portal-browser-first-live-events.json`。这些失败记录不能视作撤权通过证据。

`portal-event-retry.json`（2.4 分钟通过）：测试代理仅将门户后台登出指向不可达端口；禁用后
出现持久待通知且游标不推进。在回调仍失败时重新启用账号并重启消费者，通知及旧游标保持；
恢复原回调后重试成功，旧受影响 Cookie 为 401，另一用户为 200。测试期间未重启实际门户，
避免内存会话清空造成假通过。最初代理重启瞬间连接重置的夹具失败保存为
`portal-event-retry-proxy-start.json`。组声明带 `;string;always` 时的管理员角色撤销也已补回归。

公共 OIDC 浏览器协议测试 37.0 秒通过：S256、签名/issuer/aud/nonce/auth_time、真实再次
输入密码、本人 API、缺少令牌拒绝、PKCE 降级/错误 verifier 拒绝，以及禁用账户后旧令牌
访问本人 API 和旧 SSO 新授权拒绝。回调为协议夹具，不能代替完整 user_portal 验收。
实测修复了原生 renewsession 重定向丢失近期认证状态的问题：使用 LLNG 一次性令牌，绑定
原请求、目录 anchor 和新会话，并通过 keepPdata 保留到重定向后消费；重放与跨请求拒绝。
该轮运行插件通过容器内更新加载，最终镜像仍须重建并回归；证据 `public-oidc-browser.json`。

资源初测：Casdoor 3.143.0-r12 + 目录消费者空闲工作集约 33.94 MiB，60/60 登录成功，
中位耗时 579.29 ms；LLNG 7 worker 初测使用 swap，待两 worker 最终功能候选复测后比较。
脚本与汇总在 `test-env/reports/llng-ready-20261023/`，不外推为容量保证。

两 worker LLNG 中间候选：空闲工作集中位 184.62 MiB；60/60 登录通过，中位 1616.39 ms。
负载期发生约 61.78 MiB 中位 swap，目录与数据库的 swap 状态也与 Casdoor 测试不同。
此结果说明需要重新统一内存/预热基线，不能据此断言两者性能差距；必需事件消费者也尚未
计入 LLNG。证据 `resources-llng-2workers.json`，最终比较保持待办。

2026-10-23 门户完整回跳审查发现：原门户 `canLogin()` 会在 AD 强制改密/到期时拒绝
已经成功使用 Passkey 的会话。已使用原生 AMR 规则按首因素发布 `webauthn`/`pwd`，门户仅从
已验证 ID Token 接受 Passkey 证据；当前目录状态与写操作复查保持。密码会话及域级密码操作
维持原有边界。Passkey 的近期认证改走原生 OIDC，返回后重新提交操作。Go 门户/LLNG hook
回归和 21 项门户 UI 回归通过，实际 Passkey→门户强制改密/到期/近期认证用例待执行。

主题浏览器四组（en-US/zh-CN × 1280/390）检查通过，证据 `theme-browser-final.json`。
截图审查随后补正选中认证方式在深色模式下的对比度，最后候选仍需复验。截图仅包含未登录页面，
保存在本地私有测试目录。启动探测此前未看到 503，保留为失败；移除公开 vhost 的 loopback
例外，配置初始化改用已有独立 reload 端点，最终候选正在重测。

`portal-passkey-browser.json`（3.3 分钟通过）：真实门户识别签名 AMR，强制改密/自然到期
均继续允许 Passkey；本人资料写入、同主体的真实 Passkey 近期认证通过。初次再认证按钮
在原生异步 `portalLoaded` 绑定处理器前被测试点击，未发起认证请求；夹具等待原生处理器
后重测通过，保留失败 `portal-passkey-button-readiness.json`。本轮 LLNG config digest
`sha256:a47d8e42927f50053c715f42cb4ca63e050481cf451ba84c39fc18764a198a79`，
Portal 为当前 Go 源码交叉编译二进制。

启动保护已确认被上游 http 层 `error_page 503` 改为 302。加入 vhost 内独立 503 响应
后，实际移除就绪标记得到 Portal 503、内部 reload 200，标记随后恢复。该修复目前在
运行容器中加载，最终候选镜像须包含该文件并重跑完整启动探测。

完整门户七项首轮保留为 `portal-full-browser.json`：登录/近期认证、失败回调重启重试、
真实停用撤权三项通过，本轮传播 14073 ms。另四项尚未通过：两个浏览器 Fetch Response
误用 Playwright 的 `status()` 方法，委派夹具漏配 `audit.read`，均已定位并修正夹具，等待
重跑；不把已执行的写操作等同于完整用例通过。新增四种真实事件日志故障用例正在执行准备。
Samba 审计读取器补正未写完尾行处理，等待完整换行后再解析，38 项 Python 单元测试通过；
实际部署与故障链路仍需复验。

最终候选镜像 config digest `sha256:d2ba3b42cd56af8e3e0c132daa84713029ee6eafdea79949cd22fe5f155ff0c6`，
manifest `sha256:4b99c5e58cf59c9c5fbf63cc517386bd48330674ae67291e7d6dd1d50c8fa4bc`。
启动探测实际观察到连接未监听时 000、初始化时 503，配置完成后恢复；消费者正常启动。
`theme-candidate-browser.json` 四项通过（34.6 秒），深色选中标签已修复，窄屏中文截图复查通过。

门户最终候选首轮因隔离夹具遗漏模块已有 restart 策略，discovery 暂不可用时退出。
保留 `portal-candidate-startup.json`；夹具补齐 `unless-stopped`，服务健康恢复后重跑。
重跑发现两个历史 Vikunja 会话的通知无法完成：固定版本无原生后台接收端，失败队列保留且
游标不提交，后续要求全队列清空的事件用例受阻。未删除队列或把这些会话记作已撤销。
已请用户明确无后台协议应用的上线验收边界；支持后台通知的独立功能继续执行。

空库恢复夹具及既有认证器复验用例已实现，尚未执行；Nextcloud 34.0.2-r12 镜像已只读导入
独立 Docker。认证插件从官方商店取得：user_saml 8.2.0 SHA-256
`1ec7978f781a55ad6b8c9fc2d4deb1db6df2534bacc89eebb7c46a85530a8836`，user_oidc 8.11.0
`887920504c2f0e0d055abd66225ee7b66d756f50fe5a3739779d6b2ce108633f`；真实 Nextcloud 验收仍待执行。

用户随后明确“目前 OIDC 优先，LLNG 优先接入 OIDC”。执行顺序调整为先完成 OIDC
登录/退出/后台通知，再处理 SAML；这不等于已同意豁免没有后台接口的应用，也没有把未执行
SAML 项标为通过。已说明应用→LLNG 与 LLNG→应用两种退出方向及 Consumer 接口前提。

候选完整门户重跑保留 `portal-candidate-browser.json`：本人资料/密码写入、CSRF、冲突拒绝
和重新登录通过；通知失败、停用撤权因既有 Vikunja 无接收端待通知项阻塞，未获通过。
委派复验在重置时得到 403；待核对近期认证窗口边界并重跑，不能仅以前一轮写入成功放行。
`recovery-baseline-browser.json` 在 20.5 秒通过，记录两名用户既有 Passkey、真实应用内部
ID/目录 anchor 及公开签名密钥摘要；一致备份和空库恢复正在执行。
测试目录生成暂被并行工作新增 MAILPOC-T-001/002/003 引用、但尚无对应用例定义阻塞；
这些非本任务文件保持不变，后续待其完成后再运行仓库级门禁。

`portal-delegation-fresh-browser.json` 最终委派用例通过（2.9 分钟）：重置后新密码实际登录、
解锁、范围内改组、旧成员状态冲突、越权拒绝及审计均通过。前次 403 发生在 30 秒近期认证
窗口下；测试在最终重置前执行真实再次认证后未复现，没有放宽产品校验。

空库恢复已执行至新数据库 `llng_restore_20261023`，原库与原配置目录保留；所有表的行数
与内容摘要一致，两个未完成 Vikunja 通知及游标原样恢复。`recovery-restored-final-browser.json`
在 31.8 秒通过：原门户 Passkey、备用 Passkey、门户 anchor 和真实 Vikunja 用户 ID 均不变。
首次公钥摘要比较受 JSON 字段顺序影响而失败，修正为固定 `kty/kid/n/e` 顺序，并从恢复前
备份的公钥 PEM 独立导出预期 JWK；与恢复后的公钥材料一致，SHA-256
`1e9bd14fb64303708da7c7dab43c60d594348454bb5f5dfb87b24d40f4a6a93d`。
原失败证据和原始基线保留；该结果尚不覆盖凭据轮换及故障恢复矩阵。

OIDC 优先复核发现门户前端退出仍调用 Casdoor 私有 API，LLNG 登录适配未覆盖此路径。
已接入标准浏览器 RP 退出和一次性 state/Cookie 校验，保留 Casdoor 既有路径；门户、Hook
和 LLNG Hook 的 Go 回归通过，前端和真实会话验证正在执行。Nextcloud 严格 LDAPS、
anchor 身份和原生 user_oidc 配置完成，待重载注册后执行三项真实退出/事件用例。

门户标准退出候选二进制 SHA-256：
`58929449b993bd31d5aea5c3ba868cc9689d6fa5461af7c1e72d1b33083f0a21`。
Go 门户/门户 Hook/LLNG Hook 回归通过；原有 50 项门户 UI 回归通过，新增三个标准退出
前端用例（确认、回调失败、IAM 不可达）通过。前次两个新用例失败属于 Playwright 模拟
302 回跳绕过路由拦截，真实服务用例仍单独执行，不以模拟 UI 结果代替实际退出。


2026-10-23 用户明确接受 Vikunja 接入但无法后台强制退出。R-003/R-010 的范围仅增加该
应用的明确例外，其他应用、中央授权和新准入撤销要求不变。实现显式 client ID 列表，
把限制与失败通知分开持久保存；既有历史失败基线保留，不能改写成实际退出成功。
当前代码和真实迁移/重启验收进行中。

Nextcloud OIDC 实际浏览器测试已分别观察应用发起退出、目录禁用后台撤权通过；
Provider 发起退出曾出现旧 Cookie 有效，加入只输出已登记 client ID 的诊断后复测通过
（44.9 秒，`nextcloud-provider-registration-browser.json`），尚不能把重试通过当作根因修复。
代码审查确认目录更新可能使用计划阶段的旧 RP 列表覆盖随后登记的客户端，正在改为
原生事务内只删除被撤销的客户端，并补并发登记回归。Nextcloud 原生 SLS 未携带 state，
且 discovery 请求早于本地退出，仍不满足全部 LOGOUT-R-015 安全/故障判据。

门户 OIDC 最终二进制 SHA256 `3505234df1f5b4fe72901ab6d85143ca04bb9f76c2bb00c4c2c7dee84ae1a7e4`
已部署隔离环境，Go 门户与 hook 回归以及 53 项 UI 测试通过；三个真实退出方向用例待执行。
本轮测试目录生成已通过（13 主题、96 用例），此前并行 MAILPOC 引用缺失不再阻塞。


### 待确认：Nextcloud 原生 OIDC 退出缺口

官方 user_oidc 8.11.0 的 `LoginController::singleLogoutService` 在本地退出前读取 discovery，
且请求及回调均无 state。实际应用→LLNG 退出成功仅证明健康路径，不足以满足根双向登出
§3/§4.1 和 LOGOUT-R-015 的完整判据。Vikunja 例外不适用于这里。

建议使用 Nextcloud 原生 AppFramework 中间件和路由扩展，限定接管 ANAS 已登记 OIDC 的
退出入口：先读取必要退出参数并销毁本地 session/token，再使用已验证 discovery 跳转；
随机一次性 state 通过短期 HttpOnly Cookie 绑定浏览器，在同源专用回调验证后显示结果；
IAM 不可达时仍保留本地退出成功并允许重试。原 user_oidc 登录及后台接收端不改。

复杂度中：增加一个随 Module 交付的 Nextcloud 小扩展，不增加服务、数据库或用户副本；
依赖 Nextcloud 和 user_oidc 的服务接口，每次两者升级须复验中间件、会话撤销和回调。
相比直接改签名发布包，避免破坏上游文件完整性校验；相比保留原生行为，增加了插件维护。
更简单方案是明确接受 Nextcloud 原生退出的这两项限制并收窄相关判据，不能默认为已获授权。
此部分仅为设计建议，尚未实现；其他已批准工作继续。


2026-10-23 Vikunja 例外候选镜像 manifest
`ba40c3dadf0df099495c9e22404d23991dc354cb1cffab031364bc8019ad6834`，config
`0fc4dd6e16c9d30502aee90f88ef01ae45ab25473fafaff326677f7edc935e9c`；两 worker，
恢复后的独立数据库。启用 `LLNG_BACKGROUND_LOGOUT_EXCEPTIONS=vikunja-test` 前将历史队列
保存在远端私有 `exception-before/`。部署后积压三项转为明确限制，pending=0，
游标从 47 推进至 79，健康摘要显示 `limited_clients=[vikunja-test]`。原生 Perl 84 项通过，
Go LLNG hook 通过；实际旧会话差异和事件故障矩阵继续执行。

门户三个真实 OIDC 退出用例全部通过（35.3 秒，`portal-oidc-logout-browser.json`）：
应用发起、Provider 发起、Provider 不可用时本地先退出，原 Cookie 401、其他用户 200。
新镜像的 Nginx 合成查询/Referer 标记未进入日志，正常及 404 路径/状态仍保留。
需求覆盖、用例目录及需求/计划状态三项门禁通过。随后 inventory 测试被并行工作中的
`module ai_agent capability family must select its own names` 阻塞；不修改该模块来掩盖失败。


`exception-directory-matrix-browser.json`：9 项全部通过，8.4 分钟。覆盖通知失败重启重试、
实际 LDAPS 禁用（11.873 秒完成该次传播）、Vikunja 明确例外、直接和嵌套组撤权、未完成
尾行、重复轮转、保留缺口、损坏游标。每项都使用事件到达后重新启用 AD 的旧 Cookie
断言，防止请求时目录检查替代后台通知。Vikunja 例外测试确认其旧 API token 仍为 200，
而门户旧 Cookie 为 401、LLNG 旧 Cookie 回到登录，消费者重启后限制记录存在。


资源比较已完成：`resources-casdoor-final.json` / `resources-llng-final.json`，两者各 60/60；
IAM + 必需消费者空闲工作内存分别 92.08 / 269.14 MiB，负载 CPU 10.15 / 21.49 秒，
流程中位数 1098.85 / 1578.12 ms。方法、共享依赖、swap、各组件限额和不能外推的
[解释已沉淀到调研](../../../../docs/research/llng-production-readiness.md#2026-10-23-同主机资源实测)。
Casdoor 镜像 `50456c6d25c7350fc72cbf7de4955ec5ef29acc7381802630b9003f8f1759fc8`，LLNG
继续使用上述 `ba40c3…` 候选；Postgres/Samba/生产者完整镜像 ID 在聚合 JSON 中。
本次补齐消费者后不能继续沿用此前省略 LLNG 消费者的 184.62 MiB 数字比较。


2026-10-23 原生签名密钥轮换：`key-rotation-prepublished-browser.json` 通过（1.0 分钟），
在相同候选镜像上验证旧签名与新公钥预发布、新签名与旧公钥重叠、真实门户及 Nextcloud
登录 anchor 不变、提前撤旧反例及原密钥回滚。新 `kid=llng-test-rotated-20261023`；
私钥只保存在远端私有 `rotation-backup/`，测试结束恢复原签名配置。

失败记录 `key-rotation-isolated-callback-browser.json` 与 `key-rotation-diagnostic-browser.json`
保留。后者定位到 Nextcloud user_oidc 8.11.0 的 3600 秒缓存：`obtainJWK` 在 `JWT::decode`
的重试块之前调用，未知 kid 在 `fixJwksAlg` 抛错，实际 OCS 用户接口为 401；门户为 200。
按照原生缓存时间清除命令，在旧密钥仍签名时执行真实 Nextcloud 登录以获取新旧公钥，
之后切换签名通过。未修改上游源码；缓存预发布步骤已写入中英文技术文档。最初两份
`key-rotation-browser.json` / `key-rotation-state-browser.json` 是协议回调测试页被真实
Vikunja 页面干扰，隔离回调路由和禁用该测试上下文 service worker 后 state 一致；
不记作产品 state 漏洞。

补齐四份人工维护配置表的 `background_logout_exceptions` 用途后，文档生成及
`TestBuiltinInventory` 通过（`inventory-after-purpose.log`）；前述并行模块错误已消失。
R008 仍待其他适用凭据轮换及完整失败矩阵，不能据此标记 M6 完成。


`passkey-lifecycle-scoped-browser.json` 通过（47.2 秒）：在生产者订阅的 `OU=People` 内
登记新测试凭据，通过真实 LDAPS 删除账号，等实际事件确认后验证旧中央 Cookie 不能登录；
删除时及相同用户名重建后旧 Passkey 都被拒绝；新账号以密码登记新 Passkey 后登录成功，
实际 Vikunja 用户 ID 改变。没有新增恢复管理员。结合之前双设备/撤销/改名/禁用/锁定/
到期矩阵及空数据库恢复后的既有 Passkey 登录，R004/M3 完成。

首轮 `passkey-lifecycle-browser.json` 未通过：旧密码测试账号在 `CN=Users`，生产者仅
订阅 `OU=People`，因此未发布删除事件。修正夹具范围后通过，未扩大生产者订阅配置，
不能把首轮失败解释为 LLNG 消费故障。重建后的临时账号具有新的 anchor，历史恢复测试
使用的原 Passkey 文件仍仅代表历史基线，不得拿它对新账号重跑并期待成功。


`portal-directory-boundaries-browser.json` 两项通过（2.0 分钟）：真实 LDAPS 锁定与
Admins 成员撤销发布事件，消费者确认后恢复目录状态，受影响门户旧 Cookie 仍为 401，
另一用户为 200。使用实际事件与旧 Cookie，未以请求时目录拒绝替代后台撤权。
结合删除与既有禁用/直接组/嵌套组结果，门户边界补齐；其他 Consumer 矩阵继续保留未执行。


`client-rotation-native-browser.json` 通过（57.3 秒）：原生 LLNG 配置与 Nextcloud
`user_oidc:provider` 分两端更新临时客户端秘密。旧秘密从 `invalid_grant`（通过客户端认证，
拒绝故意无效的授权码）变为 `invalid_client`，新秘密相反；两端不一致时实际 Nextcloud
回调 403、用户 API 401，更新 Consumer 后恢复并保持 anchor，回滚后新秘密失效、原身份有效。
操作结束恢复原秘密，原始/替换秘密仅留在远端私有 `client-rotation-backup/`。

失败证据 `client-rotation-browser.json`：容器内 OCC 无法通过 `/dev/stdin` 读取秘密；
改为 UID 33 可读的随机 0600 临时文件并在 finally 删除。`client-rotation-file-browser.json`
定位到官方 user_oidc 8.11.0 `UpsertProvider` 的更新选项白名单遗漏 `clientsecret-file`，
单独传此选项只查询却返回 0；同时传不变的 `--clientid=nextcloud` 后进入原生更新分支，
最终真实回跳通过。未修改上游文件。此结果验证原生两端轮换与失败边界，不等于实现 ANAS
统一自动轮换命令，也不覆盖共享 LDAP bind/数据库凭据轮换。


历史升级镜像由固定提交 `058d5c2ce87253897e1619b762f42cef9c3e71ee` 的原始 Module 源码
构建，基础镜像 `lemonldap-ng:2.23.2` manifest
`a43d6110e6754a10d5f19986d8125cbdc4e4247a7cd1da1c62d8bffa4f7997b9`，生成镜像
`a49853b5bfca9150d485a45249225abd07161ba625c9248d68be7056d07e3608`；原生包版本确认 2.23.2。
首轮单独数据库 `llng_upgrade_20261023` 登录未通过应用准入：历史 Module 将夹具组名
`LLNG App A` 拆成 `inGroup('LLNG')|inGroup('App')|inGroup('A')`，而测试用户不属于这些组。
原源码未修改；后续升级夹具使用符合历史 APP 命名的 `APP_llng_upgrade` 和独立新数据库。
带空格组名的当前候选行为已由前述独立矩阵验证，不能据此宣称历史版本也支持。
首轮等待已中止，私有基线配置/数据库/日志保留；升级验收尚未成功，不记为通过。


`upgrade-compatible-group-browser.json` 通过（4.5 分钟）：历史源码镜像原生版本 2.23.2
实际登录 Vikunja 后，使用同一独立配置目录和 `llng_upgrade_v2_20261023` 数据库升级到
`ba40c3…` 候选，原生版本确认为 2.23.4。启动前后四张原生会话表数量/内容摘要一致，
原公钥及旧中央 Cookie 保持有效，重新登录仍是相同 Vikunja 用户 ID。随后恢复原候选
容器及目录消费者，保留旧版配置快照和测试数据库。原始证据在私有 `upgrade-baseline/`。
这仅证明该实际 PostgreSQL/Vikunja 升级基线；不外推 MariaDB、未测试 SP 或生产切换。

更新对比研究使其区分初始缺口与已验收候选能力；完整文档构建通过（14.83 秒，
`docs-build-latest.log`），保留原有 bundle 大小警告。当前仍 developing，M5 和 M6 未完成。


### 首批应用范围决定与既有缺口

按当前调用路径复核，`meshcentral/hook/iam.go` 与 `oauth2_proxy/hook/main.go` 不发布
`OIDC_LOGOUT_URI`，各自测试明确要求不发布；`forgejo/hook/main.go::calculate` 也只登记
登录回调，不登记后台退出。它们不能借用 Vikunja 的已确认例外。Immich 要求
`OIDC_CAEP_EVENTS=session-revoked`，当前 LLNG 不发布该能力，Runner 的协商守卫拒绝绑定；
NetBird 还有已记录的 anchor 投影拒绝，不能计作可用组合。这是现有 Module 契约核查，
不是这些应用所有新版本能力的断言。

建议首批明确为 user_portal、Nextcloud 和已接受限制的 Vikunja。其他缺少后台接收能力的
OIDC 绑定在配置阶段明确拒绝，随后按应用补齐；SAML 保留后续里程碑，不记为已完成。
复杂度中：利用现有注册与例外字段做校验，无新服务，但会收窄首批可接入应用集合。
替代方案是坚持全部现有消费者同时上线，先逐项补齐客户端接收端、真实本地会话终止、
长效 token/SSH key 等相应撤权边界及回归；复杂度高，涉及多个上游应用和长期维护补丁。
2026-11-03 用户已明确选择全部现有 OIDC Consumer 首批覆盖，接受上述高复杂度，继续补齐各应用撤权与会话适配。收窄首批的建议未采用；既有 Vikunja 例外不扩大。M5/R010 保持未完成，逐项记录真实会话结果，不能以 Nextcloud/门户子集替代全矩阵。


最终完整镜像的五项密码回归已通过，详见配套改密计划及 `final-password-config.log`、
`password-reset-fresh-secret-browser.json`（8.9 秒）、`password-expired-confirmed-browser.json`
（8.3 秒）。历史密码复用和过早启动到期测试的失败报告保留，最终使用全新目标密码且先确认
目录过期属性；测试域已恢复 42 天策略。结合真实旧版本升级及同机资源实测，M1 完成。
门户联合退出 `portal-oidc-logout-browser.json` 的三项已通过，结合本人/委派、公开协议、
Passkey 近期认证和主题验收，R005/R007 对应 M4 完成；Nextcloud 的新增退出扩展不计入门户
结果，也尚未获确认实施。


`nextcloud-final-browser.json` 在最终 `ba40c3…` 镜像上三项全部通过（2.2 分钟）：
实际应用发起退出、Provider 发起退出，以及真实 Samba 禁用事件触发后台撤销。旧应用 Cookie
与中央会话失效，同一用户的另一独立 SSO 和其他用户会话保留。原生 RP 退出请求仍未携带
state；该结果不覆盖尚待确认的 state 校验和 IAM 故障时本地退出扩展。


服务凭据轮换过程发现真实目录边界：`service-rotation-resumed-browser.json` 中新建 LDAPS
连接同时接受原/新绑定密码，不能计为旧秘密已退役。Samba AD 默认 `old password allowed
period=60` 分钟，官方说明见 [参数文档](https://www.samba.org/samba/docs/current/man-html/smb.conf.5.html#OLDPASSWORDALLOWEDPERIOD)。
试验拟临时缩短隔离 DC 窗口到 1 分钟并观察真实到期，最后恢复原设置；生产策略未改变。
此前 `service-rotation-browser.json` 在标签守卫前失败（底层 PG/Samba 使用较早的
`llng-oidc-20261023` 标签）；`service-rotation-isolated-browser.json` 已准备专用库/角色后遇到
SSH 连接关闭，尚未切换 LLNG 配置。`service-rotation-grace-browser.json` 的首次重载使用
默认配置路径，未达到预期旧密码拒绝；改为显式传 DC 活动配置 `/var/lib/samba/etc/smb.conf`。
以上失败均保留，测试通过前 M6 不完成。


`recovery-failure-browser.json` 通过（2.5 分钟）：与真实恢复共用的校验和及目标库存在守卫
拒绝损坏或覆盖；另故意绕过校验，在新的 `llng_failed_restore_20261023` 测试库执行截断
归档原生导入并确认失败。原运行库四张会话表数量/内容摘要、配置文件摘要和环境配置不变。
重新启动原 LLNG 后，用同一已登记门户 Passkey 登录，稳定 anchor 和公开签名密钥保持。
部分导入库及私有日志保留在远端 `recovery-failure/`，未污染原库。

`service-rotation-active-config-browser.json` 仍未通过：显式活动配置重载后，1 分钟窗口
超过 90 秒仍接受旧密码。原配置已回滚；下一轮改为重启隔离 DC 后验证，不能将文件中参数
改变当成运行认证已生效。官方 4.23.6 `source4/auth/ntlm/auth_sam.c` 同时将 NTLM 和 LDAP
简单绑定纳入旧密码宽限，并按 `auth_context->lp_ctx` 的参数与 pwdLastSet 计算期限。


最终制品复核：`llng-exception-build.tgz` SHA-256
`a14887f22f3419f65d2430d1a2de72f545a79743aa91c37e11afd9bd0586ef6e`，内含 24 个运行时
源文件逐个与当前 `modules/llng/llng` 比较完全一致。使用当前工作区重新构建 Linux/amd64、
CGO=0 门户，输出 SHA-256 仍为
`3505234df1f5b4fe72901ab6d85143ca04bb9f76c2bb00c4c2c7dee84ae1a7e4`，与实测二进制逐位一致。
本轮没有为了复测部署新的产品源码。


`service-rotation-native-grace-browser.json` 最终通过（3.0 分钟）：专用 LDAP 绑定身份和
克隆数据库/专用角色能登录真实 Vikunja；Samba 测试 DC 重启应用 1 分钟窗口后，先验证新旧
密码均可用，再观察旧密码在期限结束后拒绝，新密码继续有效。PG 仅对专用库/角色的回环连接
强制 SCRAM；新建连接分别验证旧密码拒绝、新密码接受，真实登录在新库产生额外 OIDC 会话。
最终回到原共享服务配置，应用用户 ID 保持。原共享账号密码未改动，测试专用秘密只存放于
远端私有 `service-rotation-backup/`。原 DC 配置及默认 60 分钟宽限期恢复。

`service-rotation-restarted-dc-browser.json` 在开始变更前等待浏览器页面 load 超时；未发生
轮换。最终改用回跳 origin 加真实用户 API 判定，保留该失败，不推断它是服务端认证失败。
本轮没有实施 ANAS 统一凭据轮换命令或生产域策略变更。R008 的 OIDC 范围已验收；SAML
签名/metadata 过渡仍随实际 SP 矩阵后续执行，所以 M6 和整体计划继续保持实施中。


### 当前收口状态与证据

`post-acceptance-health.json` 确认原服务配置和 Samba 配置逐字恢复，旧密码宽限回到 60 分钟；
七个相关容器运行且无 OOM，原生就绪检查通过。目录消费者 pending=0、原生健康检查通过，
持久限制仅 `vikunja-test`。最初额外使用了 30 秒健康更新时间阈值，和消费者空闲时 300 秒
核对/360 秒原生健康边界不符；核对当前调用路径后按既有原生检查验收，未修改产品阈值。

本轮最终门禁通过：需求覆盖 28 文档/764 需求、13 主题/98 用例目录、需求状态、计划状态、
BuiltinInventory、Module 文档生成、Python/JS 语法与 `git diff --check`；完整文档构建 15.10 秒。
未重复全仓库 Go 测试。本轮新增的是验收脚本和运维说明，产品运行源码与已测制品已复核一致。

独立脱敏证据包共 116 文件，包含浏览器成功与失败记录、最终资源比较、恢复后健康摘要、
验收脚本源码、运行时构建输入和门禁日志。SHA-256：
`e3e03fd68ae0286041bc824f61feb59ed3959779acaca2bc7d01a9aa794074cd`。
归档位置：`finance:/home/whl/anas-acceptance-evidence/llng-oidc-20261023/e3e03fd68ae0.tgz`，
独立于测试 Docker/data-root，另有本地私有复核副本。密码、Passkey 私钥、运行配置和数据库
备份未放入该包；其私有原件暂留隔离目录，整体验收完成后再清理。

M1、M3、M4 完成。OIDC 范围的恢复、签名/客户端/LDAP/数据库轮换及失败边界通过；M2/M5/M6
仍保留未覆盖应用及 SAML 判据，整体保持 developing。下一步等待已有两项选择：Nextcloud
退出扩展或接受其原生限制；首批限定门户/Nextcloud/Vikunja或继续补齐所有消费者。未将
Vikunja 例外推广给其他应用，未擅自收窄范围，也未切换生产 IAM。

## 2026-10-26 邮件接入的启动回归

邮件计划第 33 轮的正式 LLNG 部署首次加载 DBD::Pg 时发生 TIMEOUT，之后同工作进程反复报重载失败并拒绝表单 token；root 与 Web UID 的独立驱动加载均通过，不能解释为缺包。重启并等待实际健康后，真实 LLNG→user_portal→Go 邮件→Roundcube 登录通过，但不覆盖冷启动失败，因此重新打开 R-001 的启动验收。R-009 的原资源比较保持历史结论，其余已通过范围没有据此重新定性。

现有入口的 PostgreSQL 分支补标准 PERL5OPT 预加载，并在镜像中明确 libdbd-pg-perl 依赖；不修改上游或请求超时，不回退文件会话。冻结制品、原始私有证据、后续冷启动与重启结果统一记录在[邮件计划 §4.25](../../../../dev-docs/plans/mail-integration.md)，未通过前保持 developing。

2026-10-26 邮件接入回归曾重开 M1a：首次请求加载 DBD::Pg 被 TIMEOUT 中断后，同一工作进程不能重新加载。自有入口的 PostgreSQL 分支通过标准 PERL5OPT 预加载，Dockerfile 显式声明 libdbd-pg-perl，未修改上游。固定源码 `73f4512f672a738026b507721779a36642c79be6`，运行镜像 `8f1b35d5b3bae149b4588191bb8f7ecfeff875526d70962a6fb2bc9be4da84f5`；它使用已固定 2.23.4 基础的自有运行层装配，未声称重跑完整发布构建。第 35 轮冷启动和第 37 轮显式重启后的真实门户 → Go → Roundcube 通过；重启后认证前实际父进程和两个工作进程均映射 Pg.so。原环境变量可见性检查不足及暂时路由 404 的未就绪尝试保留，完整证据/校验和见[邮件计划 §4.26](../../../../dev-docs/plans/mail-integration.md#426-完整退出补正与建号冲突查询2026-10-26实施中)。仅关闭原 R-001 启动回归，不扩大至事件、SAML、恢复或发布验收。


## 2026-11-02 发布标准复核

评审基线：`master` `6e6a777ed6e9765ad2aca4222851b7a5ed1dd4ac` 加本轮评审工作树，llng `2.23.4-r13`；目标为 manifest 既有范围的 release、linux/amd64 与 linux/arm64。

当前结论：不通过完整发布评审，M2/M5/M6 保持实施中。LLNG-READY-R-001/004/005/007/009 的历史通过范围保留；Hook、双架构 hook bundle 和静态 Compose 本轮通过，不替代原生 Perl/真实 IAM 验收。

LLNG-READY-R-002/003/010 的未覆盖 Consumer、R-006 的 SAML、R-008 的 SAML 过渡仍未闭合。门户/Nextcloud/Vikunja 的已通过 OIDC 结果和 Vikunja 的已确认后台退出例外继续有效，不能扩展给其他应用。首批应用范围及 Nextcloud state/IAM 故障退出边界仍按原计划等待范围决定；本轮未擅自缩小。下一步确定既有待决范围、固定正式候选，在隔离 Linux 上补适用矩阵与发布门禁；不重新要求独立恢复管理员。

本轮未发布 bundle 的源码上下文 `sha256:492b374206c5dbb951287f91643f557d306af7a943b183c607e72dc290d26c62`，内容 `sha256:3c9c093511a8b82135244ca274645df5a39d64c9a03ad029cf4da3ed9a7dc80a`，tar SHA-256 `2a7e4cf21552a77cf86b157eea5b36190a0832f5c0a00f039023bcc62e76deb1`。由 `package-module --platform all` 生成；内容包含双平台 hook，不代表容器构建/运行验收。该输入基线不含随后本轮计划及链接整理。

审查发现与后续顺序见[七模块发布评审](../../../../dev-docs/reviews/2026-11-02-seven-modules-release-readiness.md)。本轮原始日志、反例及包保存在 `/tmp/anas-release-review-20261102/`；它是本地临时证据，不是共享耐久归档。关键撤权及传密代码清单 `reviewed-source-sha256.json` 的 SHA-256 为 `e0dd189514427f3378318ccec68393c8c92a6656668a92203f90358f0955c8c2`。未执行本轮真实服务器 E2E，也未将历史通过自动计给当前候选。

## 2026-11-02 双架构构建阻塞与确认

实际官方 `2.23.4` manifest `sha256:f5286ec04f74ab91a17cb1b52ed23dea07a6b964dc027740889b579b0d9711b6` 是单 amd64 镜像，上游 Dockerfile 的 APT source 也固定 `arch=amd64`，无法满足 `.github/images.json` 的双架构目标。用户已确认保持双架构并补齐官方包构建；复杂度中，不新增服务。

实现使用固定多架构 Debian manifest `sha256:f6b08b09a05725f9431502d3b5714f5c4576e82c1a84fa1debe0c24a7e0c3ec4`，八个官方架构无关包均固定 `2.23.4-1` 与独立 SHA-256。已在 finance 任务专属 GPG 目录验证 Release 签名，指纹 `986D22DD43D558F8144B14DA376D233B5AEB361B`；Packages.gz SHA-256 `892461f5ba8396d46e00aa83a1a80205198b971db8965bfca703928ce6cebd75` 与签名 Release 一致。构建及两架构真实启动尚未完成，M1a 因新构建基线待复验重开；历史版本/改密基线保留。


### 2026-11-02 门户退出联调修复

本轮门户 AUTHUX-R-003/007 原生验收重现了普通退出按 subject 连带撤销另一浏览器的门户会话。用户确认先修复 LLNG。门户改为登记会话 sid，重新认证父应用的目录安全撤销显式保持 subject 范围；不新增服务，不改变当前生产 IAM。真实 LLNG/Samba 联调 6/6 与四组 Perl、Hook Go 回归通过，含重新认证和禁用账号后目标会话撤销、另一用户保持有效。实现基线、失败历史和清理记录统一归根 [入口与退出计划](../../../../dev-docs/plans/archived/auth-entry-and-signout.md) 的 2026-11-02 节。此记录只覆盖该缺陷，不替代本计划其余矩阵验收。

构建基础层首轮因 Debian slim 尚无 CA 而无法连接 HTTPS 构建镜像，未放松 TLS/签名校验；已使用 Debian 签名 HTTP 仓库引导 CA 后恢复 HTTPS，第二轮已进入软件包安装。ARM 工具仅从固定官方 BuildKit v0.32.2 镜像提取，QEMU 10.2.3；任务独立 BuildKit socket `/run/anas-release-buildkit-1102.sock`，只连任务 containerd，namespace `anas-release-arm-build-1102`，未注册宿主 binfmt。ARM 冒烟已真实执行 `uname -m` 并导出 OCI，正式 LLNG ARM64 尚待完成，不能据此关闭 R-001。

2026-11-02 amd64 官方包基础镜像及当前目录撤权增量正式构建通过，日志分别为 `/home/whl/anas-release-test-20261102/build-llng-packages-attempt2.log`、`build-llng-current.log`。Hook 当前本地测试通过；ARM 构建继续执行。实际 ANAS apply 的前三次前置失败分别为独立 Hook 环境未使用外部 GOPROXY、受管配置保护、临时 Git 元数据所有权；已通过支持的 config import 配置公开代理/依赖缓存并移出测试专用 Git 元数据，第四次正在运行。不能将这些环境修正记为实际登录已通过。

ARM64 正式 Dockerfile 构建通过，导入测试 Docker 后 ID `sha256:cc3030c6c37b31ef1ddf6c0248e1e8872df0c7a9853eddf35fdd5629657d1ebe`。无网络 QEMU 运行实际输出 aarch64，Portal `2.23.4-1`、ARM64 Lasso `2.8.2-9+deb13u1`、DBD::Pg `3.18.0-1+b3`，原生 Perl runtime 加载成功。amd64 同镜像原生 Perl 五套、98 项通过（`llng-native-perl-amd64.log`）；ARM 同套正在执行。它们不替代实际 OIDC、Passkey、目录撤权和 SAML 提供能力的应用测试。

ARM64 同套原生 Perl 五套、98 项已通过（148 秒，`llng-native-perl-arm64-attempt2.log`）；首次错误地把 shebang 脚本作为 QEMU 初始 ELF 入口，未获得测试结果，第二次显式以 `/usr/bin/perl /usr/bin/prove` 执行。未注册宿主 binfmt。实际 ANAS 第五次 apply 已到达容器启动，但 LLNG 未健康，自动补偿已停止候选，不能关闭 R-001；第六次加入仅本任务容器日志捕获以定位失败。

第六次在激活前被 PostgreSQL 的 retained-data 保护拒绝：首次失败候选已留下 Resource，禁止新 Provider 候选直接接管未验证共享数据，未绕过该保护。对原冻结候选做最小诊断后定位实际 500：`AnasOIDC` 的非 root worker 无法读取 Hook 冻结后 root 0400 的 `account-policies.json`；主配置就绪并不代表门户能初始化。修复将策略通过既有 root 配置入口投影到原生 LLNG 参数，门户与 UID33 目录消费者均从该配置读取；主题 palette 同样在容器内安装为可读静态文件，冻结制品权限保持不变。Hook 回归通过，增加缺失/损坏策略拒绝的原生 Perl 回归；双架构正式修复候选正在重建。原失败工作区保留，后续用全新 workspace 验收，不将手工诊断启动记作 ANAS apply 通过。

### 2026-11-03 当前修复候选与整栈复验

策略修复的双架构正式构建均通过。ARM64 image config `sha256:4ce0208135eb0d7ac2f6ed5cd8af3c7c3a276f22783addf1ac9c2729624be948`，OCI manifest `sha256:cdf5306e924cd9297d5271c444f6788f8ea16bc520abcc36e21c2b9ff2fa6d69`。两架构原生 Perl 五套、105 项均通过，新增原生策略投影及缺失/损坏拒绝；日志 `llng-policy-perl-amd64-attempt2.log`、`llng-policy-perl-arm64.log`。ARM 构建重试使用原有 host network 参数复用已校验基础层；没有重复安装依赖或更改宿主 binfmt。

全新 `/data/anas-release-llng-1102b` 的 LLNG 主服务及 UID33 目录消费者真实健康，已消除策略文件权限导致的 500；其后的 Nextcloud 官方应用元数据在 120 秒内多次未下载完整，原生健康窗口耗尽并进入候选补偿。驱动 2400 秒超时发生在补偿期间，失败数据和冻结候选 `20261102T151833Z-70d2b4a2` 保留，未提升发布状态。新轮 `/data/anas-release-llng-1102c` 预置固定官方公开应用代码到经过核对的 custom_apps 挂载目录，再走正式 apply；未复制旧配置、数据库或秘密。

本机临时测试密码下载被自动审批拒绝后，已改为 finance 内的 Node/Playwright 驱动和仅监听任务网络命名空间回环地址的浏览器服务；密码没有导出。工具只读复用 finance 缓存的 Chromium/Node 镜像并覆盖入口，不启动其中的应用。官方 Node 22.14.0 Linux 归档 SHA-256 `69b09dba5c8dcb05c4e4273a4340db1005abeafe3927efda2bc5b249e80437ec`；回环浏览器冒烟通过，证据 `browser-evidence/smoke.json`。它不代替 OIDC、SAML 提供能力或当前应用会话验收。

当前 stdin 配置入口的 amd64 正式候选 `sha256:6ec30da55a6a2469009a0cadd61197d0bca75ba6bb6dee37df9ea94a9724fc4e`，实际 stdin/OS argv/错误输出边界检查通过，原生五组 105 项回归通过。Nextcloud 修复候选 `sha256:b293fe5eddc06440c3657ad9f4701264d39344565f76f3eee93520a3502a6c63` 与当前门户 `sha256:ac94662ed9b24525b40cb3c4b8438ae805065d5209c4cf4eda378f1fd3f4445b` 一同进入 d 新装。结果 `/home/whl/anas-release-test-20261102/release-input-checks.json`。Perl 首次驱动没有可写临时目录，journal/watch 未执行；补测试容器 tmpfs 后全部通过，不修改产品文件系统权限。

d 候选 `20261102T172151Z-4b30d3a1` 首次启动在前置 Samba 健康检查失败，未到 LLNG/Nextcloud；原始报告 `llng-freshd-apply.json`、`llng-freshd-attempt1-result.json` 保留。该隔离 Samba 的八项真实探针及健康随后重启通过，当前主机负载约 16。直接 `apply --deployment` 因该失败制品不是 ready 而拒绝（`deployment_not_ready`）；没有改状态或绕过保护，改走同一测试 workspace 的正常配置 apply 重试。第一次冷启动失败和后续重试分别记录，不能以诊断重启代替全新安装通过。

### 全部 OIDC Consumer 适配顺序（2026-11-03）

用户已确认全部现有 OIDC Consumer 首批覆盖以及高复杂度。当前集合为 user_portal、Nextcloud、Immich、Vikunja、MeshCentral、Forgejo、NetBird、oauth2_proxy、mail、bookkeeping；不因部分仍 developing 而悄然移出矩阵。逐组合验证稳定 anchor、准入、管理员角色、普通退出的会话隔离、目录撤权和实际旧凭据；Vikunja 只沿用既有的应用旧会话后台退出例外。

- [x] user_portal、Nextcloud：完成当前正式镜像与退出扩展的真实回归，保留首次新装失败；2026-12-05 在 r15 新装复验双向退出与目录撤权通过。
- [ ] Immich：增加协商的 CAEP 策略事件，并验证中央会话结束后旧 key/share 的实际撤权、原截止时间重试及新凭据保留。
- [ ] MeshCentral、Forgejo：补原生会话接收端及目录同步/权限收敛，不用前置登录页替代旧 Cookie 和已建立连接的断言。
- [ ] NetBird：修正 anchor 的公开 API 投影，补真实角色与 Dashboard/peer/长期凭据的撤权边界，再移除拒绝注册守卫。
- [x] oauth2_proxy：当前 Linux amd64 候选已在 LLNG 与实际 Adminer 组合验证旧 Cookie 持久撤销、本地优先退出、双向退出及未受影响会话。
- [x] mail、bookkeeping：2026-12-05 在 LLNG `2.23.4-r15` 上复验双向退出、目录身份与移组/停用/删除撤权，全部通过（见下文 r15 小节）。
- [x] Vikunja：`2.8.0-r1` 已在 nans 复验准入、原生 RP 退出与明确记录的后台限制（见 2026-12-03 升级验收）。

CAEP 候选复用原生签名和既有 dirwatch 私有存储，新增最小接收对象引用及两项历史策略标志；没有新增服务或目录授权来源。需要该引用是因为 API key/分享可在中央会话与 refresh token 全部消失后继续存在。先持久保存通知，再推进版本；原截止时间不得因重试或重启移动。当前 Hook 回归通过，原生 Perl/真实 LLNG→Immich 链路仍在验证；源码单测输入增量18 SHA-256 `41ae468afff03e9847a7a581bdede816e5f18f28da043854b35fc4f39e1aef81` 与随后 Request 替身修正分开保留。它没有替换正在新装的正式候选源码，不据此宣称已交付 CAEP。

CAEP 合成回归最终六组、132 项通过，原始证据 `/home/whl/anas-release-test-20261102/llng-caep-perl-amd64-1793642648075874096.log` 和 `llng-caep-perl-amd64-result.json`。首轮 Request 替身未实现 sessionInfo、后续驱动超时及旧结果未覆盖的状态均保留在私有驱动日志；流式证据保存后捕获到真实失败：JSON 校验改变标量表现，造成不变策略仍推进版本。修正为按两个布尔标志比较后通过。此结果验证公开合成状态、目标/截止时间/响应负例和队列重启，不验证真实签名接收端或应用旧 key/share；旧实现反例和完整真实链仍待收口。新增 `LLNG-READY-T-009` 及原生入口，追溯门禁补识别 Perl `.t`，相关 catalog 单元测试通过。

d 的常规 apply 第二次仍未完成 Samba 健康阶段。最后五次健康探针含四次快速退出 1、一次超过 30 秒，不能仅凭主机负载将全部失败归因于性能。诊断重启补齐三项原生探针后全部 11 项及健康通过，未改产品健康条件。下一轮 e 全新 workspace 先在 finance 从同一源码以固定 Go 1.26.10、CGO=0 构建八个 Hook（并发 2、512MiB Go 内存预算），记录源码和二进制摘要，再通过既有 prebuilt Hook 路径新装；编译阶段先停止 d 自有测试容器，避免该阶段与服务运行叠加。未将此测试编排改成产品新增服务，也未覆盖 HOME、放宽健康条件或清理生产数据。当前 e 尚未验收通过。

e 的八个静态 Hook 构建完成，基线 `/home/whl/anas-release-test-20261102/freshe-prebuilt-hook-baseline.json`，SHA-256 `c2df9ad2a0394a8090f573e7fdd0160c5619c2753c0a6658ba73baeda0e3fd87`。e 再次在 Samba 健康阶段失败，未验收通过。后续冷启动诊断发现夹具新建 var 的 `0700` 与真实 e 的 `0755` 不同，先修正诊断权限；最终确认更直接的网络夹具错误：配置声明的 `10.253.42.240`、`10.253.42.239` 在任务命名空间中不存在，而 Samba 原生 DNS 发布连接该声明 RPC 地址。仅在已验证的 dummy enp3s0 增加这两个地址、使用 noprefixroute 保持主路由表不变后，RPC 可达、原生 DNS 脚本和原健康检查均退出 0。证据 `fixture-network-addresses.json`；没有放宽健康窗口或修改生产网络。f 全新 `/data/anas-release-llng-1102f` 增加“声明地址已存在”的前置检查，复用上述静态 Hook，当前 Samba、anchor worker、PostgreSQL、LLNG 主服务已实际健康，其余新装/浏览器矩阵仍待完成。

旧撤权实现反例已检出无中央 grant 时的投递遗漏，证据 `llng-caep-counterexample-1793643640090073136.log` 与 `llng-caep-counterexample-result.json`，不以测试通过替代应用 E2E。CAEP 独立正式 amd64 镜像首版 `sha256:2437b40a46e7aba849d85817bfe5121a992a96b387dae0fb9f94518bdeb46d9f` 虽通过 132 项 root Perl 测试，UID33 实际加载失败：COPY 将两个新命名空间父目录也设为 0644，缺少遍历权限。显式修正为 0755，并把 UID33 加载加入原生入口后重建 `sha256:409c70047d4ddbdd58b40eceaa836c882847482db69a48b83d1117e3b0d21f04`；修正版正在回归，原负例保留。源码增量19 SHA-256 `505373f045c598fc14dd198f7b42c2b10730996e1c720107e051e452c6bfdbc1`，增量20 `79711a227f6162d029035752cbf9dc667f8f8177cb2b079016de8b0f272c3143`。这些使用独立 caep-test 标签，未替换 f 的原生退出验收镜像；真实 CAEP、ARM64 和全 Consumer 矩阵继续未完成。

修正版 `409c7004…` 已完成 UID33 真实加载及原生六组 132 项回归，`llng-caep-formal-amd64-result.json` 两项均为 true，证据 `llng-caep-formal-perl-1793647222695914532.log`。f 新装的 Nextcloud 主服务、push 和 Redis 随后均实际 healthy，原生 LDAP 测试有效；完整 apply 和浏览器退出/故障矩阵尚未结束，仍不计为整栈验收通过。

新增 `LLNG-READY-T-010`：固定 crewjam SP 协议夹具验证真实 SAML 签名、issuer/受众/请求关联、永久 anchor、改名、直接/嵌套/APP_all/Admins，以及无准入、缺 anchor、断言篡改。仅准备测试源码，实际结果待执行；注册/目录变更只作用于 finance 假域，结束恢复并移除本夹具 SSO，不将应用侧 SAML/SLO 后置误写成已验收。配置字段依据 [LLNG 官方 SAML IdP 文档](https://www.lemonldap-ng.org/documentation/2.0/idpsaml.html) 与当前固定源码。

f 完整 `apply` 已成功（`llng-freshf-result.json` passed=true、returncode=0），Samba/anchor、PG、LLNG/dirwatch、Nextcloud/Redis/push、门户原生健康。第一个浏览器驱动在门户原生健康到达前提前断言失败；第二个已补等待。门户补测最初额外进入 mount namespace，导致其中的 netns 路径仍是创建 bind 前的普通文件，守卫拒绝；改为只进入任务 netns，不放宽守卫。当前应用浏览器首轮遇到入口 TCP/TLS 超时，尚在区分发布端口与应用故障，不能关闭 R-003/010。

探针实现复核发现健康入口在早退出前用编译期 use 加载完整 Portal，周期性健康检查因此也会初始化大型依赖。改为健康分支之后 runtime require，不改变 pending/360 秒判据；新增健康、pending、过期、缺失和损坏五个原生 fork 回归，并用禁止加载 Portal 的反例验证。源码增量24 SHA-256 `cf30c485208937a3e823fe19913195721d5cab57aa76be84d66bec046862c79b`，独立标签 `r13-caep-health-test` 正在构建，未替换 f。这是可观察的多余加载，不能据此把主机全部负载或路由丢失直接归因于它。

浏览器 b 首轮还发现测试写死 cloud，而 f 实际原生登记为 nc，已停止错误域名的测试并保留日志。修正为显式假域 origin 后以 c 回归；公开增量23 SHA-256 `0645a7d8579323e6faf022647303b0d3a52f80fddd4a445e3264645768dc7f28`。匿名 TCP/TLS 探针及边缘固定路径日志表明曾有连接超时和无路由 404，原生 LLNG discovery 与 Nextcloud status 均 200；实际用户矩阵未通过前保持未完成。

网关适配候选已接入现有 bootstrap：标准后台通知验证、sid 隔离、协商 CAEP 的原截止时间、持久摘要撤权、本地优先及一次性回跳；新增依赖仅为仓库已使用的 `go-oidc v3.21.0`，没有新服务。Hook 与 bootstrap（含真实 RSA/JWKS）回归通过；Cookie 归一化参照固定 7.15.3 原生加载器，并覆盖分片/重复/多余分片绕过反例。尚未构建或在 LLNG 中验收，不能勾选该 Consumer。

f 新装成功后持续运行出现 Samba/anchor、LLNG/dirwatch、NC、门户和边缘健康失败，c 浏览器没有建立实际登录，不通过。已停止本任务浏览器验收及排队 SAML，通过正式 CLI 停栈中，保留数据；健康探针反例第一次因 docker run 120 秒超时而未执行，不能把非零码当成有效反例。后续驱动只在正式停栈完成后构建，反例必须同时有 5 项 TAP 及指定旧实现失败。

f 已正式 stop 成功，`llng-f-stop-result.json` passed=true/returncode=0。停栈后健康修正版正式 amd64 构建及 UID33/七组137项回归通过，image `sha256:df3c2e5deff50ea0cb9397026fdbfd0496c0388777f4674fecca0c421da063f9`；旧镜像反例完成5项且指定第一项失败，`llng-health-formal-amd64-result.json` passed=true。使用独立源码副本 `prebuilt-source-fhealth-1103`、仅重建 LLNG Hook，保留 f 的其他七个 Hook 和旧镜像 `anas-local/release-f-before-health-1103:llng`，正常 apply 复验中；后续三套浏览器顺序等待本轮结果。

网关新增 `LLNG-READY-T-011`，统一入口 `oauth2-proxy-revocation-unit.sh` 的 Hook 与 bootstrap 回归通过；同时验证 sid/sub 双条件绑定。公开合成反例均检出：按原 Cookie 列表摘要可被分片变化绕过，以及移除 bridge 撤权检查会返回202而非401。证据在本机 `/tmp/anas-release-fixes-20261102/gateway-counterexamples/result.json`；不是实际 LLNG/浏览器验收。源码增量25（21公开文件）SHA-256 `8c1b64d3986990c04db445c2f5c717086e91c6cd64550651fe5d65dae223c107`，尚未远端构建。模块文档已从仅含本模块输入的暂存树运行原生成器同步，未手改生成区；当前全仓库文档门禁另因并行邮件工作缺 `mail.access_limits` 用途及未登记的 `MAILACCESS-T-011` 暂时失败，未当成已通过。


### 2026-11-03 HTTP 原生会话补验与网关候选

fhealth 的正常 apply 已通过，`llng-fhealth-result.json` passed=true、returncode=0，使用上节 `df3c2e5d…` 镜像和独立 `prebuilt-source-fhealth-1103`；没有沿用失败浏览器驱动的结论。finance 浏览器占用期间曾出现换页和入口超时，停止该任务浏览器后四项匿名 TLS 探针均返回 200；这只能证明当时可达，不能单独证明全部延迟的原因。

以 finance 内标准 HTTP 客户端访问真实 LLNG 密码表单、Samba 账号、OIDC 回调和 Nextcloud 用户 API，`nextcloud-http-native-single-result.json` 两方向的真实登录及旧 Cookie 拒绝通过。随后 `nextcloud-http-native-full3-result.json` 四项通过：每个方向建立三个真实会话（两个同用户、一个其他用户），应用/Provider 退出后目标旧 Cookie 返回 401，两个独立会话仍为 200，应用退出实际发送 state。首两轮超时及单会话诊断单独保留；full3 只提高诊断客户端等待时间，没有改变产品超时或健康条件。此为 LLNG-READY-R-003/010 的协议及原生会话证据，不替代尚未通过的浏览器、故障/state、目录事件、全 Consumer 和 SAML 矩阵。

这些私有结果与脚本位于 `/home/whl/anas-release-test-20261102/`，Cookie、口令与完整重定向只留 finance。故障/state 补验首轮因诊断脚本深复制 CookieJar 内部锁而失败，在暂停 IAM 前即退出；改为 Cookie 列表快照后重跑，尚未据此关闭条目。本机浏览器所需四个假域账号临时凭据出站仍等待用户明确授权，不导出管理凭据或远端浏览器控制端点。

网关公开源码增量27（22文件）SHA-256 `e5d17fc16474520f6093d54489a57996c7efc49fbcf402566696efdca74f5390` 已上传至 finance 的 `gateway-source-1103`。在已有候选上补齐固定上游 7.15.3 的 Cookie HMAC 校验、每 Cookie 单一退出 flow、未知 Cookie 的刷新别名拒绝和 HTTPS JWKS 限制；Hook/bootstrap 测试及 vet 通过，T-011 实现摘要已按已审阅测试更新。构建工具缓存实际为 Go 1.26.10；基础镜像拉取仍未成功，不把合成测试算作网关原生退出或受保护服务验收。


MeshCentral 当前只完成独立的已观察缺陷修复：固定 npm 1.2.4 归档 SHA-256 `a17691328be8312ab8fbe23cd58d741e6a86291de9da88bd27bab8618d5fb3ba`（先核验 npm SHA-512 integrity），其登录回调逐用户改写共享退出端点，并记录 TokenSet、完整配置和退出 URL。新增固定源码保护补丁保留 discovery 端点并移除这些日志；实际完整公开源码的补丁/语法/重复及漂移拒绝检查通过，既有密码保护和新双登录反例合计 6/6 通过，新增 T-012。源码与原反例保存在本机 `/tmp/anas-release-fixes-20261102/meshcentral-upstream-1.2.4/`。尚未构建或实现完整 state/后台通知/连接撤权，MeshCentral 不计为通过。

网关 amd64 正式构建通过，`gateway-formal-amd64-build-result.json`：image `sha256:63bd4577ad7754084461abf2e87c6a730b2d2d3292f68bc5583f60110baa92dc`，bootstrap 工具链 Go 1.26.10，基础层为官方 Quay 7.15.3 `sha256:10a1165743a192e1940b4708fb9647027185ce11a681a1c5519b442ff7f1f561`；其原生上游二进制报告 Go 1.26.4，二者不混写。GHCR 拉取 EOF、公开代理失败后改官方源成功。原生启动诊断前两轮因驱动假定不存在的 NC bundle 变量/后缀而提前失败，第三轮精确 issuer 与 binding 不同而 discovery 拒绝；用实际 binding 后，真实上游 readiness 通过，bootstrap 的四种 UID 均为65532，后续子进程枚举误只读主线程而失败。修正为汇总本进程各线程 children 后继续；这些失败不作为降权或完整网关验收通过。


`gateway-native-bootstrap-e-result.json` 四项通过：正式镜像真实上游 readiness、bootstrap 与原生 oauth2-proxy 两进程 real/effective/saved/fs UID 全为65532、从任务 Traefik 精确受信 peer 发起合成原生格式签名 Cookie 的退出导致持久写入、0700目录/0600文件且属65532。最后一项使用合成 envelope 验证真实容器私有写入，不声称已完成原生 OIDC 用户登录、旧真实 Cookie 或业务保护路由验收；测试容器已按任务标签守卫停止。后续 Nextcloud 重试与构建顺序执行。全仓库需求覆盖校验及两项索引状态检查通过，但 `docs:check-requirements` 中用例目录仍被并行邮件条目阻塞；不能把整个门禁记通过。


Nextcloud 故障/state 真实协议补验 `nextcloud-http-boundaries-f-result.json` 全部13项通过：IAM暂停时先撤本地会话且另一用户保持、flow Cookie 的 Secure/HttpOnly/Lax/路径和300秒期限、错误state/跨浏览器/篡改拒绝、IAM恢复后经原生确认表单返回并消费一次性状态、状态重放拒绝、旧中央 Cookie 不再认证、延迟旧回调不撤销新登录。旧Cookie与state重放分别为401/403，新登录上的旧回调为409，真实新会话仍200。

保留 a—e 失败记录：a为诊断脚本 CookieJar 锁复制，c构建并行期间登录未建立；b/d把旧Cookie探针的 Set-Cookie 写回待完成退出的浏览器，导致其flow会话被测试改换；隔离重放客户端后e已进入IAM原生确认页，尚未自动完成回跳。固定2.23.4公开源码及模板证实：无保留ID Token hint的重试需要真实确认，f提交原生表单后通过。本轮修正同一 Playwright 用例的独立重放请求和确认按钮流程，未放宽产品state、Cookie或超时。它仍是协议/原生会话补充，不将未完成的浏览器整体、目录事件和全应用矩阵记为通过。

SAML协议驱动首轮在错误的 `/opt/anas/configure-stdin.pl` 路径提前失败；b改为镜像实际的 `/usr/local/bin/anas-llng-configure-stdin` 后配置成功，但首次真实登录尚未捕获响应断言，因此失败。两轮目录恢复、两项消费者恢复均核对；首轮残留夹具备份在验证所有组成员/anchor/临时组已恢复并归档至finance私有证据后清理。b的独立清理阶段全部通过（`llng-saml-http-f-b-driver-result.json` cleanup_passed=true）。c继续按原生确认/传输表单验证，不关闭R-006。


Nextcloud 目录补验未通过：`nextcloud-http-directory-b-result.json` 建立三个真实会话成功，随后独立状态探针60秒超时，未取得两个旧应用Cookie及新授权最终断言。另一份只读状态采样当时为producer seq34、consumer cursor33/pending1、目标SSO0、Nextcloud待确认1、另一用户SSO1。只能确认中央目标会话已清除，不能确认应用通知已完成。finally恢复启用无报错；原生投递一次重试诊断继续保持pending/游标，不手工清队列。本轮不会以该结果关闭R-002/003。首个目录脚本因独立诊断未带Docker调用函数而在任何目录修改前NameError，已另记失败。

SAML c/d依次仍未取得首个签名断言，driver均cleanup_passed=true；d页面为无表单HTML且未识别到标准redirect模板，尚不能区分客户端缺少浏览器执行还是原生协议失败。后续需真实浏览器或在不放宽签名/准入判据下识别原生响应，不将这些轮次计为R-006通过。

公开增量28（20源码/测试/文档文件）SHA-256 `71e53a16d9659db75ec760c5501b5f35827898fedaae84d70ea9a2d8e3f4a0a0` 已校验至finance独立 `release-source-increment28`。它不覆盖 fhealth 冻结源码；包含 Immich 28项已通过的harness传密回归和新NC客户端测试修正。LLNG用例文档从只含该主题及55个依赖公开输入的暂存树运行原生成器后复制回，12个active case验证通过；全仓库门禁仍另行检查，当前仅并行邮件 `MAILACCESS-T-016` 摘要未收敛，未改动该测试或摘要。


MeshCentral 新增持久状态候选 `oidc-state.js`，暂未接入或放进镜像：六项合成测试通过（T-013），覆盖原生会话/SID/subject隔离、跨重启、原小数截止时间与新授权、一次性浏览器绑定flow、原子写失败/损坏/替换拒绝，私有文件仅存摘要。主动移除SID检查与截止时间检查的反例均返回非零，原始证据 `/tmp/anas-release-fixes-20261102/mesh-state-counterexamples/result.json`。此结果不替代通知验签、原生Cookie/中继及连接撤销，仍需完成同进程适配及双Provider原生矩阵。

SAML单浏览器e仍在首个case未收到断言，cleanup_passed=true。已安全提取先前HTTP页面的原生数字错误码51（PE_SAML_SSO_ERROR），因此不能继续单纯归为非浏览器传输限制。固定运行库常量确认provider-not-found为-201，signature-not-found为101；公开metadata不要求AuthnRequest签名，未放宽验证或改变签名策略。下一轮在注册期间直接以UID33核对原生SP规则/Lasso注册，再决定修复点。为该Provider-only测试已停止本任务NC/门户共6个容器，保留其数据/镜像；标准协议SP由浏览器拦截ACS提供，不将这次资源编排称作Nextcloud SAML接入验收。


### 2026-11-03 SAML 协议补验与 MeshCentral 会话候选

`llng-saml-http-f-r-driver-result.json` passed=true、returncode=0、cleanup_passed=true；原生正式 LLNG 镜像仍为 `df3c2e5d…`。`browser-evidence/saml-http-f-r/result.json` 10项通过：metadata、实际密码/目录认证、真实签名/issuer/audience/request关联/永久anchor、直接/改名/嵌套/APP_all/Admins角色、断言篡改拒绝；无准入为原生84（PE_UNAUTHORIZEDPARTNER），缺anchor为41（PE_SESSIONNOTGRANTED），均没有成功断言。原始断言、口令、HTML和日志只留finance。该结果先计为R-006协议证据，浏览器仍待跑；应用SAML/SLO没有纳入或宣称通过。

保留g—p失败及o诊断记录。固定crewjam夹具用`encoding/xml`生成空NameID/可选索引，Lasso返回443；改用库原生Redirect序列化和明确persistent格式后原生解析返回0，新增wire回归及旧HEAD实现反例，`saml-wire-counterexample-1103/result.json`准确检出指定测试失败。公开源码增量29（4文件）SHA-256 `aca3a0c155a1397a78ea6a6e134b9b11868a07643e4b3e5117de52ff7e5d174d`、增量30（4文件）`31346690746ae61189758e56c649ffbf58649935dd9b0fa9afba823a3d460f08`分开保存。

后续94错误来自测试所需anasRole，原生独立初始化的宏存在并可正确计算user/admin。测试SP改用原生per-SP角色宏；正确刷新实际UID33的FastCGI子工作者后可签发。早先root执行signal因容器未授CAP_KILL实际没有发出，驱动误只检查目标数量；已改为同UID并核对实际发出数量，不增加容器权限。o的临时同版FastCGI诊断已恢复Nginx，后续按独有PID/进程名/UID33停止成功，`followup-cleanup-owner-uid-result.json`返回0；其原驱动清理失败记录不覆盖。p的负例驱动只认CSS或错误的数字集合，原生94/84/41均未被豁免；r采用固定版本常量后完整通过。

MeshCentral r10候选现已接入原生登录、Cookie解密检查、控制/中继及连接关闭；新增固定`jose 6.2.4`验证签名，没有增加服务。私有摘要保存SID/subject、策略原截止时间和一次性浏览器绑定state；文件原子写失败/损坏拒绝确认。21项Node函数/文件系统/真实RSA与EC测试、Hook测试通过，固定完整npm源码的五文件补丁和语法检查通过。正式镜像、两Provider原生Cookie/设备中继与双架构均未执行，不据此关闭R-003/010或Root LOGOUT-R-019/020/033/034。

本轮需求覆盖和两个索引检查曾全部通过；最新全用例门禁另被并行邮件新`MAILACCESS-T-017`尚未登记阻塞。LLNG独立输入暂存树14个active case已生成验证，未改动邮件用例。

### 2026-11-03 新注册候选、正式镜像与原生会话补验

原 SAML 正式镜像 `df3c2e5d…` 上，`llng-saml-browser-f-s-driver-result.json` passed/cleanup_passed 均 true，原生浏览器8项通过。HTTP原始私有证据归档为 finance `/home/whl/anas-release-test-20261102/archives/20261103-saml-http-r.tar.gz`（62189 bytes，SHA-256 `737630493486421d4099dc0f0b84bf0ad44e9edf7df51324239492b01a6b6684`）；浏览器为同目录 `20261103-saml-browser-s.tar.gz`（29386 bytes，SHA-256 `cf30b060d9517c1f623b214485a339d84dc3ba4b8180e9bf2edb819f435541db`）。两者仅保留于finance，不导出凭据、断言或控制端点。

发现通用SAML注册循环把源会话字段与输出属性名颠倒，并把角色宏只放在全局。候选修正为原生 `source -> required;name;;` 与每SP角色宏；Linux实际Bash循环测试通过，字段颠倒和退回全局宏的两个反例均准确失败。正式amd64候选 `sha256:95e820b07ba573694e63755936f0cdf04281c28146cec8b8bf4f7e8f952ec178` 的七组137项原生Perl测试通过；产品注册脚本SHA-256 `695d081ac5aa91b6f7fd2c3e59b7f486764a7abd52f458ee69f1499a53f0529d`。公开增量33（6文件、38071 bytes）SHA-256 `fce1fb53e71168056c7017e2eee2d8009153b6c1a34b3c63c8378c123ef1138f`。但原生别名复验u首项失败：原生107 / Lasso -201，SP未在实际运行查找中注册；cleanup_passed=true。不能凭单元测试关闭该修复，后续核对注册及缓存生效路径。

MeshCentral正式amd64测试镜像 `sha256:bc87d65f4054f466ee5add3ba89c3d7006b5dcc83fe6903178ae00f80d8fced6` 构建及镜像内21项测试通过，实际Node24.17.0、jose6.2.4、MeshCentral1.2.4。基础镜像 `sha256:cd40bdda9615bc57bddfa8791877608b1b48b5dab3bef85d98a3bf6f162a50c8`；官方GHCR及首个镜像失败记录保留，后用NJU公开GHCR缓存。源码增量31（41文件、84031 bytes）SHA-256 `600e96e3f9a6c3d9f6cb4cdc844294052f3efc6ce9f1a09b0a3450ac7242271e`，增量32（1文件、1536 bytes）SHA-256 `3ec38080abd7168e57773e17dfe1f27c3e5aa8c05ebaeb07299e7197b3439cef` 固定jose解析位置。

f隔离工作区先以已锁定旧源码正常config import，再以新源码 `apply --update-lock` 返回0。初次错误外部配置/锁摘要的失败记录保留。c驱动过早要求MeshCentral从starting变healthy而断言失败；后续d实测LLNG与MeshCentral均healthy且精确镜像匹配，保留c失败不覆写。Nextcloud五个服务当时已停止，仅运行中的Portal另行停止，未声称整个应用栈健康。两份新镜像仍待原生会话/双架构完整矩阵。

MeshCentral源码保留正式revision9；r10只存在于finance隔离测试副本和测试镜像，正式revision由image-release计算。原生测试a在复制公开ws依赖前因固定库路径错误退出，未调整目录；b修正到固定完整上游库路径后重跑。测试建立真实OIDC Cookie、原生控制认证及中继数据传输，再验收旧凭据/连接关闭和独立会话保留；尚无通过结论，不关闭LOGOUT-R-019/020/033/034。LLNG用例目录现含15个active项，T-015是实际Bash别名/角色循环回归；全仓库门禁继续独立执行。


SAML别名v复验已通过：`llng-saml-alias-f-v-driver-result.json` passed=true/returncode=0/cleanup_passed=true，实际新正式镜像95e820b0与镜像内注册脚本695d081a匹配。使用产品的实际Bash属性循环生成 `identity_anchor`、`anas_role`、`account_name`、`group_names`，原生签名断言10项通过，含改名、嵌套、APP_all、管理员、缺准入/anchor和篡改。注册文件4字段/每SP宏与新建UID33原生Portal的SP查找、规则和Lasso加载均为真；v增加原生初始化后通过，u失败仍保留，不将新建进程的结果扩展为所有长期运行进程刷新均已证明。测试运行时CLI force写入同一cfgNum1，正式启动先完成配置再启动Portal；后续动态配置刷新需要独立核实。v私有证据归档 `archives/20261103-saml-alias-v.tar.gz`（43537 bytes，SHA-256 `9f20d21d330d340f333d96551301584e8056592e7250dcd1407ab65f52cc6f42`），仅finance保存。

MeshCentral原生b/c/d/e失败记录继续保留，目录清理通过：b的CookieJar域与属性大小写断言未规范化，c未跟随实际HTML meta跳转，d解析器结束标签误引用未定义变量；e已收到完整MeshCentral主页，但控制连接未建立，尚不能算原生会话通过。f修正Node22 `lookup({all:true})`回调格式并记录原生控制结果（敏感值只留finance），继续双向退出矩阵。上述修正均为测试客户端，不据此宣称产品缺陷已修复或验收完成。

最新文档状态与Module生成检查通过；`docs:check-requirements` 的需求归属通过，用例目录部分被并行邮件T-010/T-017摘要变化及本任务MCO-T-001新增CRLF测试摘要阻塞。已审阅后仅更新本任务MCO摘要并用原生成器重建其独立目录，未改邮件摘要。


### 2026-11-03 MeshCentral 真实控制/中继与目录补验

`mesh-native-f-i-result.json` passed=true、cleanup_passed=true，4项通过，仍为正式测试镜像bc87d65f、LLNG95e820b0：每个退出方向建立三个实际OIDC会话（两个同用户SID、一个其他用户），核对native userid与anchor及普通角色；HTTPS客户端验证内部CA，两个原生签名Cookie具备Secure/HttpOnly/Lax。通过真正控制协议请求原生控制/中继凭据，三个原生中继配对均传输随机负载。应用/Provider退出后，目标控制和中继全部关闭，两个独立会话保持；原浏览器Cookie、控制及中继凭据均收到明确noauth或关闭帧，未把网络错误和超时算作拒绝。退出后重放阶段耗时分别约1.736/1.624秒，不代表目录传播耗时。私有证据 `archives/20261103-mesh-native-i.tar.gz`（561633 bytes，SHA-256 `85c786c8281a26dfa2485c6b62251ad6f04bcdfc8bb75c12fab216369a170a57`）。

保留g/h失败：g的旧中继已进入关闭握手但TCP未完结，驱动误按closed标记认作可用；h等待原生拒绝之后的TCP关闭发生超时。i直接识别原生拒绝消息和实际WebSocket关闭帧，要求每类均有明确拒绝，不仅检查userinfo缺失。这是测试客户端修正，产品候选未在这些重试中改变。Native中继必须一端真实浏览器控制凭据、另一端原生中继凭据；早期两端均rauth的配对不符合上游协议，未记通过。

`mesh-directory-f-b-result.json` passed=true、cleanup_passed=true，7项通过：真实三会话/中继；禁用后10.187秒内两组目标控制及中继关闭且另一用户保持；三类原凭据拒绝；新密码登录明确原生错误5；重新启用只允许新grant，旧凭据不复活；重启后两个被撤权控制凭据仍noauth/关闭帧，未受影响和新授权的两个控制凭据仍实际认证；Admins移除关闭旧管理员控制/中继，新授权不再为siteadmin，其他用户保持（该完整角色步骤23.123秒，含新登录）。原生浏览器签名key会在上游重启时轮换，因此重启持久性使用保存在数据库密钥下的原生控制凭据作正负对照，没有用全体浏览器Cookie一起失效冒充持久撤权。a原生目录前五项通过后重启连接未得到明确拒绝，单独保留且cleanup=true；b补握手/关闭/错误分类后实际取得上述明确noauth/关闭帧，无网络错误豁免。

本轮仍未完成MeshCentral的应用组撤销、锁定/删除、实际设备Agent、退出state/IAM故障边界、Casdoor及ARM64矩阵；不关闭全部Consumer或双向退出里程碑。完整可执行native双向退出客户端正在纳入T-016及公开源码增量，不能把函数单测替代这些原生结果。所有Cookie、令牌、目录快照与原始日志只留finance。


目录b证据归档同一finance目录 `archives/20261103-mesh-directory-b.tar.gz`（837838 bytes，SHA-256 `7343b0539e4d187ed6fea2303140fe227d274eb2542c07120f6039421a1f0ab2`）。新增完整T-016公开Python/Node/LDAPS夹具，不依赖下载私有测试口令到本机；待按该跟踪源码入口再跑一次，避免只留下临时驱动通过结论。

### 2026-11-03 MeshCentral 跟踪入口与退出边界补验

上述 T-016 跟踪源码入口已实际重跑，`mesh-native-tracked-1103-result.json`
为 passed=true、cleanup_passed=true，4 项双向退出检查通过。公开源码增量34为
7 文件/75275 字节，SHA-256
`36e079d246e3f91fd53254c729b871dd8a80c4f8805728f1d7006ee0b0e1e057`。
私有归档 `archives/20261103-mesh-native-tracked.tar.gz`（561705 字节，SHA-256
`71d1403c791d72099cccdba67024e6c0bbefbb40258025ec073d997076152140`），
仍只保存在 finance 本任务目录。

`mesh-boundaries-f-a-result.json` 为 passed=true、cleanup_passed=true，14 项通过，
基线仍为 LLNG `95e820b0…` / MeshCentral `bc87d65f…`。IAM 实际暂停时应用先结束
本地会话并拒绝旧浏览器、控制及中继凭据，独立用户保持；错误 state、跨浏览器和篡改
拒绝；IAM 恢复后经原生确认完成中央退出，一次性回跳被消费且重放拒绝。延迟旧回调
返回409，重新登录的实际控制会话仍有效；等待301秒后强制重放原签名 Cookie，服务端
仍拒绝过期 flow。私有归档 `archives/20261103-mesh-boundaries-a.tar.gz`
（570683 字节，SHA-256
`1e7d30e20e12ec536898359649bdfa6ba8d8ca83f304e60ef4852408b6fe8ea1`）。

这些结果补齐本轮该应用的 LLNG 退出 state/IAM 故障边界，不关闭 R-003/R-010：
应用组撤销、锁定/删除、实际设备 Agent、Casdoor 和当前双架构矩阵仍待执行。

### 2026-11-03 门户与 Nextcloud 顺序复测（进行中）

门户当前正式镜像按 `release-input-checks.json` 核定为 `ac94662e…`，不是早期的
`f9dd163e…`。a 驱动因误用早期摘要在登录前被守卫拒绝；b 又因 Samba 重建后缺少
`/tmp` 夹具在登录前退出；c 补复制既有公开夹具后执行，首个 `/login` 浏览器导航
90秒超时，0项通过，`browser-evidence/portal-current-1103c.json` 及
`portal-current-1103c-driver-result.json` 保留，目录账号已恢复启用。未将这些测试
编排故障或超时记作产品功能通过。

当前80个门户运行源码/资产摘要与 finance 冻结源码比较，仅共享的
`internal/configschema/presentation.go` 有差异；它属于并行控制台展示工作，门户
身份与退出源码相同。此比较不等于全部当前源码已由上述镜像构建验收。

资源诊断显示两条 LLNG 工作进程分别约75/80MiB在 swap；采样的近五分钟内存
等待 some/full 为63.68%/33.14%，I/O等待为80.06%/31.33%。匿名 TLS 曾出现
auth根请求15秒超时；短时暂停本任务 pgvector ARM 编译后，discovery返回200
（1.495秒）、显式密码表单返回200（5.059秒），编译随后恢复。不同路径和缓存
预热尚未排除，不能据此把全部故障归因于编译或宣布性能问题已修复。证据
`arm-build-pause-probe-1103-result.json`。只启停本任务容器，未改生产服务。

后续 Nextcloud 目录 c 与 WebDAV 原生入口按任务单元顺序运行；增量35的浏览器
判据只接受明确200身份或401拒绝，不能用5xx或空响应作为撤权成功。当前尚未取得
其最终结果，R-002/003/010继续未闭合。

后续实际结果：Nextcloud 重启在健康截止时间内未就绪，
`nextcloud-current-start-result.json` passed=false/stage=health/TimeoutError；目录 c
未进入执行，回收站入口也在健康前置被拒绝，不能算 WebDAV 失败或通过。
`nextcloud-trash-current-1103-result.json` 保留为未执行的前置失败。

门户 d 在顺序停止本任务 Nextcloud 后，首次 `enable portalnormal` 的真实 LDAPS
夹具调用60秒超时，未进入浏览器；unit日志记录该异常，未生成应用验收通过报告。
尝试停止轮询时该 unit 已自然失败，PID守卫拒绝操作，没有停止其他任务。现有临时
驱动按次数等待健康且每次命令无统一预算的问题仍须改为总截止时间及每命令上限；
失败应始终落盘，不能因前置异常而缺报告。


2026-11-03 门户 e 的所有前置容器健康，当前正式镜像不变，浏览器仍在 `/oauth2/authorize` 等待 `domcontentloaded` 90 秒超时，0 项业务断言，cleanup 通过。随后无浏览器、无凭据的真实路由检查：`/login` 经一次重定向取得 LLNG 授权页 HTTP200（3.907711秒），包含原生 user/password 字段；15 个 CSS/JS 资源全部同源 HTTP200（约0.03—0.14秒），没有外部资源依赖。这说明该次匿名 HTTP 链可用，不证明登录、撤权或浏览器问题已修复。

用户明确批准把 `portalnormal`/`portalother` 两个专用假域普通账号测试凭据及本轮新建会话用于本机 Chrome，替代 finance 上的浏览器负载。仅从原 fixture 选择这两个账号，经本机回环 SSH 隧道访问；不传管理员凭据或远端浏览器控制端点。准备的本机驱动等 PostgreSQL 当前目标运行结束后才启动，沿用原 AUTHUX-T-003 业务断言、超时和实际目录回调，结束后撤销测试会话、恢复账号启用并删除本机0600凭据文件。此为测试位置调整，不收窄验收范围；结果仍待执行。


本机门户 a 轮取得真实两浏览器登录及各自 `/api/me=200` 正例，随后“全部应用已退出”反馈断言失败，实际为 `logoutPartial`；本轮只通过1项，cleanup通过、两个测试账号的中央会话及门户通知已撤销、账号恢复启用，Mac 0600凭据文件已删除。前置编排仍停止了 Nextcloud，而门户的固定原生桥需要查询其用户 API，因此不能先认定 IAM state 或浏览器已坏，也不能把部分退出反馈当整体通过。下一轮恢复当前 Nextcloud 5 服务并保持门户运行，补采不含票据的应用名/状态列表，以核实具体失败项。

AUTHUX-T-003 新增最多1秒的可选失败诊断，只采 `#logout-feedback` 应用名称/有限状态；所有断言和原有超时不变。当前 implementation_digest `sha256:2918325ee73000eed1be22137c4499b3f1b2745d4c1919c1ea24565665108b46`，6主题40项的配套 catalog 检查和 README 生成通过；本轮明确授权的本机假域测试例外已写入用例前置条件。


本机门户 b 轮（保持当前 Nextcloud 5 服务健康）AUTHUX-T-003 全6项通过：两个真实LLNG会话、应用发起标准退出及一次原生回跳确认、目标旧会话401/独立浏览器200、首页刷新不静默登录、真实重新认证保持父会话及独立浏览器、真实目录禁用撤销两个目标会话并保留另一用户。两轮使用相同LLNG95和门户ac946，未改产品代码或断言；a轮部分退出与停止Nextcloud边界相符，不把恢复依赖说成代码修复。清理通过，两个测试账号会话撤销、账号启用和本机凭据删除均完成。

本机证据 `/tmp/anas-release-fixes-20261102/portal-local-b-1103-report.private.json` SHA-256 `1ddaa36da8c2eded444717a49d5d2915a75d902345e5061b0743c5d4e899361b`，driver result `a7a9f37f9c6fef1b1def11dbc904c63e9f3bcf373ef5a9da4d905a248a39e65f`，实际测试源文件 `9dce2c344b23f01a2a8fef17bd81530a39311f2678c21e23220011da1c67c9e3`。a轮失败报告 `98e3acda24801ddd6ec1fbba6a8e9de6c953462c4bafb38e9e6cd82d65109278` 保留；本机临时证据不是共享耐久归档。当前只关闭这6项门户原生子测试，不关闭全OIDC Consumer、浏览器故障/state与其他未执行组合。

Nextcloud本机浏览器a轮未完成：首次登录等待返回origin超时，随后四项连接拒绝。原独立SSH隧道执行会话记录 `Connection to finance.hlong.wang closed by remote host`，本机端口停止监听；finance的Traefik/Nextcloud仍健康、未OOM、无重启。因此不把此轮计为业务断言通过。已重新建立本任务ControlMaster与回环转发，增加15秒存活探测/4次失败和3600秒保持，并在新b驱动检查本机端口；不在中断的授权流程中隐藏重试。


Nextcloud浏览器b轮：应用发起退出通过（203.985秒），IAM发起退出通过（140.064秒），均验证目标旧Cookie拒绝、同用户另一会话和另一用户保留，并重放旧中央Cookie确认失效。目录事件（187.304秒）未在60秒内确认；IAM故障/state（147.144秒）在SSH诊断操作超时，未完成state断言；迟到回调（112.057秒）在首个登录仍处IAM origin而未建立，未执行到迟到回调断言。整轮不通过；清理通过且IAM未留暂停、两个测试账号启用、中央/应用通知清理与Mac凭据删除完成。

后续只读查询显示producer/consumer均354，pending=0，两个测试账号SSO=0；未手工清理队列，不能把晚到确认计为60秒内通过。旧状态观察器含多次串行Docker metadata调用，根状态查询也曾耗时较长。新私有观察器只合并metadata并设置45秒命令总预算，保留实际DockerRootDir/Compose scope/镜像守卫、生产者、持久pending与原生SQL计数；实测17.911秒，其中Docker info12.463秒、batch metadata1.074秒、producer2.728秒、SQL1.625秒，返回同样354/0/0状态。

c轮只重跑上述三项。原60秒传播判据保持，并增加从目录禁用确认到通知确认的实际墙钟上限断言，避免单次SSH查询越过poll截止后仍误计通过；登录失败最多增加1秒采有限原生PE错误码、host/path，不采票据或口令。更新后的T-006 implementation_digest为 `sha256:75260337fd4b89441046722a02a04245d2096056cde839b46a8ab01073485604`，1主题16项目录与README生成检查通过。没有改产品超时或宣称产品缺陷已修复。


c轮三项仍未通过，且准确失败阶段已缩小：目录项（162.026秒）不是Cookie断言失败，而是只读观察器的Docker info在25秒超时后退出；故障/state项（204.953秒）在IAM恢复后的后台 `waitForResponse` 默认30秒先于原生确认流程结束而超时；迟到回调项（47.212秒）在首个登录未找到目录密码表单，尚未建立会话或执行迟到回调。清理通过，原始结果保留，不把这些结果计作功能通过。

下一观察器不反复调用慢速全局info：测试启动前仍完整验证DockerRootDir；每次观测以新鲜批量inspect的llng/postgres `HostnamePath == /data/anas-release-test-1102/docker/containers/<同一不可变container-id>/hostname` 再验证data-root，同时保留固定镜像、名称与Compose working_dir。实际容器使用local日志驱动，LogPath为空，不能拿空值作守卫。未引入缓存或放松默认Docker拒绝。故障用例从导航前监听精确origin/path/state的响应，在用户原生确认后再等待响应，仍仅接受302/303；未增加产品超时。登录失败诊断覆盖初始密码表单和返回阶段，有限记录HTTP状态、host/path和PE错误码，失败即关闭该上下文。

当前T-006 implementation_digest `sha256:88aafbfbd1d1e278bde37f777175f55945da11400a50af41a6589e872cfc1467`；目录60秒实际墙钟断言不变。配套1主题16项目录与生成README检查通过。下一轮仍只重跑三项失败，产品代码尚无本轮改动。


新观察器实测2.618秒（batch metadata1.577、producer0.609、原生SQL0.400），返回producer/consumer362、pending0及两个测试账号SSO0。源码SHA-256 `d45e247d0e80da957f432dd361815edc645cd7b6baa5eb297c337cf07befec97`。保留c轮原观察器及其失败日志；下一d轮使用该观察器和确认后等待响应的修正用例，仅重跑同三项失败，原传播上限、state校验和会话隔离断言均不变。


d轮三项仍失败：目录测试总预算240秒耗尽（两次真实登录已用约142秒），未完成60秒撤权确认；故障/state退出导航返回null，迟到回调用例未截获IAM退出请求，尚未走到其核心断言。整轮passed=false，清理通过。不能据此认定产品退出已通过，也没有证据确认后两项的根因。e轮在WebDAV未通过的前置处停止，未读取本机测试凭据。

下一轮仅调整测试编排：每项测试及显式enable后等待真实producer/cursor追平且pending=0，避免前项恢复事件与新会话相交；登录后等原生OC应用入口可用，故障与迟到回调前离开应用页，排除应用客户端导航竞争。总测试预算调整为420秒以容纳慢速登录准备，目录禁用确认后的60秒poll及墙钟断言均不变，产品超时未改。新增有限序号/计数/耗时诊断，不记录票据。T-006 implementation_digest `sha256:f9a8961800018bcd0e1a066fbedb4a883929d671906d826c044df1cb1d52551c`，1主题16项catalog和生成README通过，JS语法检查通过。f轮等待WebDAV清理完成后重跑同三项，结果待完成。


f轮三项结果为2通过/1失败：目录禁用到原生Nextcloud通知确认13.634秒，旧Cookie明确401、另一用户200；IAM暂停/清discovery后本地优先退出、恢复重试、签名cookie属性、错误state/跨浏览器/HMAC篡改/一次性重放拒绝全部通过。分别耗时112.617、140.352秒，含真实登录准备；产品未改，原60秒传播要求保持。迟到回调仍在未截获IAM请求处失败（64.755秒），不能把这一项计为通过。清理通过，测试会话撤销、账号恢复和Mac凭据删除完成。

f报告 `/tmp/anas-release-fixes-20261102/nextcloud-local-f-1103-report.private.json`，配套driver result和冻结实际spec保留本机私有目录；尚非共享耐久归档。g轮仅重跑迟到回调，增加SLS前旧会话有效断言及有限HTTP状态、host/path、是否为本地故障页、flow cookie是否存在的诊断，不记录值。当前T-006 implementation_digest `sha256:5ebcfe0bee8f19d8afe7256a7eecb2a47d043507d7df685a2cd1d354a89813a8`，1主题16项catalog/README检查通过。


迟到回调g轮失败诊断：退出导航最终为auth的 `/oauth2/authorize`，HTTP200，未见签名flow cookie，也非本地故障提示页；SLS前保留旧Cookie的用户API仍200。因此未达到截获end-session的前置，不把它记作“迟到回调被错误接受”。h轮把所有API观察置于独立request context，防止探测响应的Set-Cookie进入浏览器；Cookie快照也移到原生应用页就绪后。此为测试观测隔离，尚未证实是g轮唯一根因。T-006当前 implementation_digest `sha256:e4e54284dedb9454cc82562f19dc02309ee84a54388f07c9d103249af2f0f585`，生成目录通过。WebDAV c轮完整5组及清理通过，证据详见Nextcloud计划；h轮仍只重跑迟到回调。


h轮迟到回调仍未完成（105.745秒），故独立API观察不是已证实的根因。i轮改用原生OC生成的SLS路由后，退出实际到达回调403且flow cookie存在，原IAM拦截仍未执行；没有把该轮记作迟到回调安全通过。核对[Playwright官方page.route说明](https://playwright.dev/docs/api/class-page#page-route)，其路由处理只作用重定向链的首个URL，不能靠匹配后续IAM URL暂缓该跳转。下一用例改为对初始SLS执行真实 `route.fetch(maxRedirects:0)`，严格校验实际302/303及IAM origin/state/回调路径，保留全部原生响应cookie，仅暂缓跟随IAM重定向。

j轮在Node HTTP客户端连接阶段失败（71.153秒），Chrome的假域解析参数不作用于该客户端；未执行到迟到回调核心断言。测试会话已撤销且凭据删除。该HTTP异常曾把普通测试会话Cookie带入本机私有日志，已在会话撤销后对该轮报告/日志/error-context做header值脱敏，保留失败类别；后续HTTP异常只报有限传输阶段。k轮显式使用回环entryIP并保留原Host，符合既有隧道授权，重跑同一单项。产品代码和验收要求均未改动。


当前T-006 implementation_digest `sha256:d81342ef74792c0e5a604775b3ab58b478d4b23f27b9453dbe37a04d87172357`；1主题16项生成及check通过。Nextcloud回收站结果已同步双语技术文档源；5模块受控生成环境（Casdoor/Postgres/VersityGW/Nextcloud及其eturnal凭据依赖）生成与check通过，四个目标Module的双语README/技术文档均无额外生成差异，人工内容保持。测试运行阶段的HTTP客户端与原生浏览器域名解析分别处理，所有传输失败只输出有限阶段。


k轮迟到回调通过（96.533秒），真实SLS302/303及IAM origin/state/回调路径均经校验，保留原生响应Cookie；本地退出后用仍有效的中央会话完成新登录，旧回调403/409且新会话有效。清理通过，两个测试账号SSO撤销、账号恢复、本机凭据删除完成。报告 `/tmp/anas-release-fixes-20261102/nextcloud-local-k-1103-report.private.json` SHA-256 `897794186f5050631ded8183c1875795805f671877e7b4a50ad53f5c7a49d2dd`。此时各子项分别通过，尚未宣称同轮全绿。

下一l轮用最终脚本完整重跑5项；应用发起退出另外观测精确state回调并要求302/303，防止仅确认会话失效而漏掉正常回跳失败，属于既定一次性state正例。当前T-006 implementation_digest `sha256:de03583129cdfaa2ae38073c497622d8e6a9d653cd4327810b0f1e0cd07f9beb`，1主题16项catalog/README生成通过。


最终l轮当前正式LLNG95/Nextcloudb293组合的真实Chrome完整5项全部通过，T-006冻结spec SHA-256 `3ccb2504b469ea3571bd96ab00ae888cd2b6c30c0bb773386d7d1af2dfc94092`、implementation_digest `sha256:de03583129cdfaa2ae38073c497622d8e6a9d653cd4327810b0f1e0cd07f9beb`。应用退出228.922秒、IAM退出152.156秒、目录192.566秒、故障/state168.692秒、迟到回调89.778秒（含真实登录准备）；目录禁用确认至原生通知确认33.831秒，符合60秒上限，旧Cookie401/对照200。正常应用退出的精确state回调302/303也通过，未仅凭会话失效判断正常回跳成功。

报告 `/tmp/anas-release-fixes-20261102/nextcloud-local-l-1103-report.private.json` SHA-256 `1072f0d950f535358a8d8e594670d668c1b47c5e77afa8ddeb7e82e46eac4905`，driver result `31606b0ef18597b581ffdbc60a51d9e4312f003183b41e8ce18e538d9b5c1d66`。所有会话/账号清理通过，IAM未留暂停，两个普通测试账号恢复启用，Mac0600凭据文件已删除。原失败轮次、脱敏j传输错误和当前通过均保留本机私有证据，尚非共享耐久归档。这关闭当前amd64的Nextcloud T-006子矩阵，不关闭Casdoor组合、ARM64或全部10 Consumer/发布门禁。随后已按序启动PostgreSQL旧认证/扩展夹具诊断，没有同时开启Casdoor重构建。

### 2026-11-04 当前门户运行镜像补验

LLNG镜像仍为95e820b0，门户换为正式amd64镜像7b3f20dd后，原生具名启动及12项所需
容器健康检查通过。AUTHUX-T-003的六项真实Chrome会话检查同轮通过，含两个独立浏览器、
顶层退出/匿名首页、抑制静默重登、真实新认证和目录禁用撤权/另一用户保留。
本轮镜像、脚本、清理结果及finance共享归档摘要归[门户计划](../../../user_portal/dev-docs/plans/archived/user-portal.md)
“当前候选双架构构建与目标测试进展”。清理后14个运行容器停止、16个容器及全部数据保留。
它补强R-003/R-005及R-010中门户的这一子矩阵，不替代其他Consumer、LLNG常驻worker
同cfgNum重载、空环境恢复或完整发布验收。

### 2026-11-05 同编号重载补验准备

从已固定2.23.4-1官方包读取原生调用链：Manager CLI的force/cfgNumFixed保存可保持
cfgNum=1并更新cfgDate；Handler `checkConf(1)`强制读取配置并调用同一Portal的reloadConf。
这些源码事实不等于长期运行工作进程已实测通过。

独立探针`llng-worker-reload-probe-1105.py`仅在任务Docker42新建network=none、无workspace
挂载的限额容器，以同一95e820b0镜像和PSGI响应头观察工作进程PID及非敏感测试注册项。
首轮Portal未在预算内就绪，失败定位公开驱动第35行，未执行add/remove断言；清理通过，
原有容器ID集合保留。原生启动条件仍待诊断，不将其直接归因为产品缺陷或负载。
脚本SHA-256 `70f0b9ced16c6f5357b64ffc4992bd4f1b3bffd0b5a104c3fd606bb7472f3277`，
finance任务根`llng-worker-reload-probe-1105-result.json`及私有日志保留。
修正版补回本模块实际loopback reload监听器、固定两个worker并保存启动诊断，尚未执行。
此探针即使通过也仅证明同进程配置投影更新，不代替真实OIDC授权、SAML断言或全Consumer矩阵。
当时finance load average为58.36/42.76/25.15、MemAvailable约1.3GiB；后续探针等待
Immich主验收串行完成，不能据资源压力豁免既有时延要求。

公开源码及失败回执归档在finance任务根
`archives/20261105-llng-worker-reload-probe-a.tar.gz`，2项、2697字节，SHA-256
`2250c409b4765cb312db4bc77895e1b49d05cabb8e090e9b22dc78e13a15e277`，无配置、凭据或业务日志。

探针B已排在Immich O正常清理之后执行，之后才进行独立ARM构建，避免同时占用主验收资源。
采用当前专用Docker/containerd共同持有的挂载namespace，重新核验原network inode和data root，
不依赖已失效的holder PID；控制回执`release-independent-after-o-1105-result.json`。
B驱动SHA-256 `efc580fe996037543709f1527a24fce6ebf245f1502111d9187c510dd26d6e56`；
公开源及排队包装归档摘要见Immich配套计划2026-11-05 O记录。仍待实际结果，不记通过。

2026-11-05 B实际25.45秒失败，清理通过，原容器集合保留。已观察两个常驻worker；失败
发生在公开驱动57行经stdin包装调用addKey时，尚未执行add/remove同PID及cfgNum不变的
完整断言，不是PSGI对象定位失败。该测试仅提交ClientID，尚待核对原生Manager对完整RP
配置的校验；不能把待核假设写成产品缺陷，也不能计同编号常驻worker重载通过。
此前O父队列因私有挂载中命名netns为普通文件在执行前失败，恢复句柄后O2才实际执行B；
原隔离检查未放宽。B公开驱动/有限失败回执及隔离修复已归档finance任务根
`archives/20261105-isolation-arm-native-queue-v.tar.gz`（21项31344字节，SHA-256
`fcf4b43b88c2b157ec1ac5a34b53e22a66ca88e01f8d145fafaf0977c3ee484d`）。

### 2026-11-05 常驻配置投影通过及原生保存失败检测修复

C44.20秒失败且清理通过；固定上游`oidcRPNeedRSAKey`的确切错误常量匹配：探针提交
RS256配置却未提供全局RSA签名密钥。D19.93秒在启动阶段缺少Portal响应头失败；E修正
就绪识别后113.68秒失败。F补回产品已有update-cache仍126.82秒失败，G118.68秒失败且
发现后端配置未变：配置号1、原cfgDate1627287638、虚拟RP不存在。C—G均不算产品已通过，
也未把配置探针扩张成真实OIDC/SAML验收。

核对实际产品配置脚本发现，探针遗漏了其已有`chown -R www-data:www-data`步骤。
H补齐后60.47秒，真实保存后的cfgDate改变、RP存在，同两个PID均看到新增；删除时因
探针传错原生delKey根路径而失败。H2改用原生支持的`oidcRPMetaDataOptions/`根路径，
59.68秒完整通过：两个原PID、cfgNum均保持1，完整虚拟RP新增和删除均被观察，清理及
原容器集合恢复通过。H2驱动SHA-256
`07e890d4208474b31b137bafa14032dcca1a1032152da4f8728fcadf967c4a9b`，回执
`llng-worker-reload-probe-h2-1105-result.json`。该结果只关闭原95e820b0镜像的常驻配置
投影子项，不替代授权缓存、真实OIDC/SAML或全Consumer矩阵。

同时确认包装的失败检测缺口：固定Manager CLI在saveConf返回非正数时只输出错误并
正常返回；现有包装只检查异常，会把此类存储失败误报成功。I3用原生镜像内Perl、虚拟
值和同一saveConf入口的可控结果复现：旧源码接受保存返回0，反例27.95秒通过、清理通过，
日志SHA-256 `013adf138ab8a8690e5169e7fce262c2f26dec7c0026d92d6ffa15fcc9925e73`。
此前I/I2因挂载脚本执行失败返回126，未进入反例断言，原回执和空日志摘要保留。

当前修复仅在同一Perl进程局部检查已有saveConf返回值：未定义、0、负数均抛出内部异常，
继续只向调用者输出固定错误；保留原生UID/GID、存储和reload算法，不新增依赖或服务。
五文件公开增量30163字节、SHA-256
`6f1028b127bc01969e508f5ecbb854155a02177c24e220d1e8808bb66734a0e2`，包装源码SHA-256
`d74245f4155df4e31c19d6cda061860be88e4e7a0301f5bc8626c5bfd889927f`。
finance挂载候选源码的完整传输回归128.69秒通过，覆盖正数保存、异常、0/负数/未定义
保存失败、换行/空值、进程参数/输出边界及旧传输反例；回执
`llng-save-failure-after-i-1105-result.json`，日志SHA-256
`33fd8decb1f22a959da3582b0e43ac6a7b1e7125948f385bbc0d544378c95711`。
该测试明确使用`--source-wrapper`，不声称95旧镜像内已包含修复。本机Hook完整包2.539秒、
Perl/bash语法、相关diff与23主题259用例catalog检查通过；Mac结果不代替Linux实机。

新公开冻结源`/home/whl/ac1105llngsave1`从R复制，仅替换上述五文件，3407文件；清单
`llng-source-overlay-save1-1105-manifest.json` SHA-256
`bd06887c76e62a3b62b84cf657950b7dc7ce68df43c354eb14a14396a3a66695`。R仍由Immich验收
使用，没有修改。H3挂载新包装的真实CLI复测187.26秒在启动前置curl的15秒子进程超时处
结束，尚未执行配置修改，清理通过；不据此断言新包装导致启动失败，也不继承H2为新字节通过。

已将新源码的真实CLI成功路径复测H4和正式双架构构建合入串行队列
`anas-release-llng-formal-save2-1105`：等待Immich S2结束并清理，再重新核验两个任务引擎、
私有挂载、原netns/data root和无运行容器，先H4，再Linux Hook、amd64正式构建/镜像内
传输与原生Perl测试，最后ARM64正式构建和实际aarch64/UID33/Perl回归。H4仅在原120秒
启动预算内处理瞬时请求超时，75秒配置传播断言不变。旧save1仅等待的队列已停止，旧回执保留。
新队列回执`llng-formal-save2-1105-result.json`；当前未执行构建，不改变canonical tag或推送。
公开两驱动包6442字节、SHA-256
`f232875667b52204fda61390b140876bfacf0e89ee0cc9ed2e79c033a3256121`；H4驱动
`f601c3e5c45747456fe31feaea7848c73f0a395497eb1158e82c98f5c20a5358`，构建驱动
`1e629f8428a9032084443f260ced0098b5d7fd9baa26455775786627e51b425f`。

C—H3公开驱动及有限回执、保存反例/修复源码与测试汇总、3407文件清单及排队驱动已在
finance任务根原地归档`archives/20261105-llng-save1-source-regressions.tar.gz`，34项218813字节，
SHA-256 `3472b9a0f8800c411c4733d550c6e321d84e3302fb9ee7190c853d5c7b5cb768`。
归档排除原始PSGI/业务日志、配置及凭据，不包含未结束的新正式构建结果。真实Provider/
Consumer、恢复/轮换、资源比较及发布门禁继续阻止整体验收完成。

### 2026-11-05 当前包装实测与正式镜像阶段结果

H4在挂载当前包装、原生CLI和同两个常驻Portal worker下61.49秒通过完整新增/删除投影，
清理通过；Linux Hook完整包随后通过。save2在正式amd64构建时失败，日志SHA-256
`4a36a2e7f79614a1a216e5b46ff439be02b718d02cda2f53eda1b8d4ed844c80`。核对固定Dockerfile
全部COPY输入，发现冻结传输源缺少`upstream/LICENSE`和`upstream/lemonldap.dpkg.cfg`两项，
不是Perl保存修复失败。两文件均与已有`upstream/source.json`固定上游摘要相等。

公开两文件增量7205字节，SHA-256
`9073c022289618309d71388c0c9e3e9de58c40e7738284735a23a4dfe6f4d839`，新副本
`/home/whl/ac1105llngsave2`为3409文件，其余3407文件逐项与save1相同。没有在运行中改写旧
冻结源。公开源码/驱动包12407字节，SHA-256
`5972f4713a4f0aaa5f3d6803f7ae3eb26823da318098ee4f9005f29dd151bb20`；构建驱动
`llng-formal-save3-1105.py` SHA-256
`54a1a21b6a27d93c27cd79d895ab5b4b59dc124a43c3a3665df58d24059860c7`。
仅复用字节未变且已通过的H4/Hook，正式镜像内传输与Perl测试仍实际执行。

save3的amd64正式构建及镜像内传输/七份原生Perl回归通过；制品
`llng-save2-amd64-1105.tar`为206413312字节，SHA-256
`6f40d572eaf4f56684aa70122c3d7c6a727c0b30a9334a288256ec12cff53539`，Docker ID
`216810e6cae7e12c6e7bb8ef140efbbc810dfca8d840cd5dad502bf3ee36e491`。
ARM64正式构建也完成，`llng-save2-arm64-1105.tar`为205989376字节，SHA-256
`30e6317dfa66862caebe0ed7e96d3ff1b7c97cb01f0d2786019a0fb1e5767f00`，config
`2c2a51e6f62d74c1d439c76e8808309f3bac68e8bc2cb3e3706be329cf14c93e`，manifest
`b8e650fc52fe197473668faa9c93421da69ddd03ee6d631b206fb5ac4d155492`。

但ARM64目标回归外层3600秒超时，save3总体7482.40秒失败。实际UID33插件可读检查通过，
日志未见任何测试文件执行结果、汇总或固定失败标记，不能据此计七份Perl回归通过，也不能
断言已有某个业务测试失败。日志SHA-256
`780082704535b568bf74a6e4ee30b5902ea4c1430664348138093d7cd6ebc12b`，原失败回执
`llng-formal-save3-1105-result.json`保留。下一步针对同一ARM制品定位模拟运行阻塞，保留
已生成镜像和已通过amd64证据；真实Provider/Consumer、恢复/轮换及发布门禁仍未完成。

### 2026-11-05 AC同制品ARM64原生回归通过

AC未重建镜像，重新校验同一205989376字节归档及源清单后，将b8e650fc/2c2a51e6目标
制品导入原42任务引擎，使用既有BuildKit专用QEMU显式调用目标Perl/prove，逐文件执行
字节未变的七份原生测试。UID33插件可读通过；directory13、health5、journal14、oidc37、
policy24、revoke25、watch19，合计137项全部通过，703.91秒含等待/导入，容器集合清理和
原canonical tag不变。原BuildKit超时回执保留，不把它改成通过。

回执`llng-arm-native-ac-1105-result.json`；公开驱动7066字节，SHA-256
`62b57d96c7e80d85f463e7425a35a2a0984c48db47569c086a25aad0bc1ea5a6`。本结果补齐
LLNG-READY-R-001当前双架构构建/原生回归子项；完整新安装、持久配置、升级、R-002/003
真实目录、R-006/010完整适用协议/Consumer及R-008恢复/轮换仍未闭合。

上述公开构建输入/驱动与严格类型筛选的有限阶段结果已finance原地归档
`archives/20261105-llng-immich-ac-source-finite.tar.gz`，10项72736字节，SHA-256
`140d34dad118b2945059b7babfa4cb7494cba5c4e39dce077534e49ad01a236f`。不含任何原始日志、
原始回执、运行配置、账号或会话；实际测试逐文件日志摘要保存在原机有限回执中。

### 2026-12-02 nans 当前 LLNG 及门户恢复验收

在任务专属 BuildKit 复建当前 LLNG 2.23.4-r13 的 amd64 安装候选。38 个源码输入经清单
校验，正式 OCI manifest 为 `fa155db36b874141a1b95e8c5533b4f4fd80bec4ca2b14ee63a94c7e9a845b4e`，
镜像 tar SHA-256 为 `11eb44a463d39387a54f1ac9da46a737f5d685c1ac29810c93839e3edc6e510e`，
在 nans 专属引擎载入成功。原机 `private/resume-1202b/llng-build.json` 记录 162.55 秒，
临时构建器已停止。正常 OIDC 工作区完成原生初始化。门户退出用例原有独立退出页和 step
选择器已改为读取匿名首页中的门户、IAM 两行实际退出反馈。

### 2026-12-02 当前 LLNG 与两种真实客户端

在 nans 使用本轮正式 amd64 LLNG 镜像 `sha256:fa155db36b874141a1b95e8c5533b4f4fd80bec4ca2b14ee63a94c7e9a845b4e`。Portal 与两个普通目录账号的 Chromium 验收通过 8 项，覆盖匿名入口、真实登录与 anchor、个人资料、退出后的 401 和另一会话保留。`ll-browser.json` 用时 10.35 秒，SHA-256 为 `ffd5be8c8ade5ccda0d1858e3f12053544b664253b78a45fffa6ae9630424bd3`。

Nextcloud 修复安装时序和固定版本下载后，以两个普通目录账号完成真实 LLNG 登录和应用发起的退出，两次 OIDC state 均经固定回调接受，另一账号的会话保持有效。该结果对应新 Nextcloud amd64 manifest `657ddae8…`，详见[Nextcloud 配套计划](../../../nextcloud/dev-docs/plans/archived/nextcloud-trashbin.md)。LLNG 故障轮已核实 Nextcloud 本地先退出，两份独立会话分别失效和保留，后续正常重试还须经过 LLNG 的确认页面。

R-008 的第一轮冷备份、验证及空工作区恢复均退出 0。源配置、凭据存储与恢复端逐字节一致，结束后专属引擎为零个容器。`ll-backup.json` SHA-256 为 `add2a6df30ce6434b4321436973c561bdbeb25e7db1ecdef5b02db605aabdbb9`。另已在较新的工作区登记本轮合成账号的虚拟 Passkey，用它通过门户正常登录并确认稳定 anchor，公钥摘要留在 nans。恢复端须另以该设备实际登录后才能确认 Passkey 连续性。

在该 LLNG 实例暂停期间，Nextcloud 发起退出的用户旧会话失效，第二名用户继续访问。恢复服务后，首位用户在 LLNG 确认重试，返回固定回调并通过 state 校验。第二名用户随后正常退出。八项断言通过，用时 53.07 秒，两名临时用户均已删除。`ll-stable-outage2.json` SHA-256 为 `c30e93439f6257c00554c2dc927585d433eb2ec413a97443b45490808a383d08`。

R-008 的带 Passkey 备份创建和校验耗时 143.68 秒。备份后先删除源目录中的合成账号，再把备份恢复到空工作区，配置和凭据存储逐字节相等。首次启动在 Samba Hook 编译阶段下载 Go 依赖返回 EOF，退出码为 4，尚未执行恢复端登录。随后通过原生配置导入指定本机已校验的 Go 依赖缓存，仅更改构建镜像源，凭据存储保持一致。对应回执为 `ll-preserve-backup.json`、`ll-preserve-restore.json`、`ll-restored-apply.json` 和 `restore-build-mirror.json`。

同一批 38 个源码输入的 ARM64 正式构建在 nans 用时 506.76 秒。OCI manifest 为 `3e5e235f4a1f4ccd64188ef96747d18c1f9709b33633a4c44693d29bb36438be`，归档 SHA-256 为 `fb7b6f8c442238f7a0ddf30eea2827de55d7bbb3af04788b2bdc0d95253485b5`。从该归档按 manifest 运行目标 Perl，UID 33 加载运行插件成功，目录、健康、事件日志、OIDC、策略、撤销和监听七个文件共 137 项断言通过。首轮额外以 UID 33 打开临时测试文件时权限不足，保留失败回执。按仓库既有运行身份执行全套用例的回执为 `llng-arm-regress2.json`，SHA-256 为 `767980bd5eb9e33170a307adf8707172e680231e5bd65f2e49985465434530b3`。该结果覆盖目标镜像及插件，完整 OIDC 客户端矩阵仍见 M5。

恢复端第二次原生 apply 用时 132.66 秒，核对八个服务来自恢复后的工作区。Chromium 使用备份前登记的虚拟 Passkey 登录门户，`/api/me` 返回 200、原账号和原身份锚点，`passkey_authenticated` 为 true，签名公钥指纹与备份前一致。用户正常退出，删除恢复出来的测试账号和临时设备凭据，实际 stop 后专属引擎为零个容器。登录回执 `ll-passkey-recover.json` SHA-256 为 `8148c0d484ac817289ca47493fb6067cc6f73f37b1d723828d1a9e519f3e813f`。这补齐 R-008 的恢复后登录部分。

### 2026-12-02 最新稳定版全新安装

用户指定本轮先验收最新稳定版的全新安装，旧版数据迁移和启动兼容性暂缓。官方发布页当前列出 LemonLDAP::NG `2.23.4`，仓库的 `2.23.4-r13` 已固定该上游版本及 `2.23.4-1` 软件包。新环境验证从空数据、空配置和新合成账号开始，原生 OIDC、SAML 提供能力、应用准入与当前版本恢复仍按已有判据执行。先前旧版启动失败继续保留在共享升级计划中。[官方发布页](https://lemonldap-ng.org/download.html)

用户确认 nans 上的旧测试数据无需保留。清理前校验工作区配置的实例前缀、专属挂载和网络命名空间、系统服务及路径归属。清理了本发布验收任务的 32 个旧工作区、备份或克隆数据目录及 58 个 Btrfs 子卷。专属引擎启动后核对容器和卷均为零。清理回执 `private/fresh-llng-2206/cleanup-result.json` 的 SHA-256 为 `90d522d8311727e63011e6e8ab0db3dc8f798639e951bc708346b6f8f5cd8ceb`。新工作区 `/srv/anas-llng-fresh-1202-2206` 使用 313 个已逐一校验的候选源码输入，独立初始化通过。

R-001 的新装构建和原生 apply 通过。第一次构建拉取 `golang:1.26-alpine` 遇到 TLS 握手失败，预拉取同一公开镜像后成功。Nextcloud 安装时公开制品下载出现过 HTTP 404，现有重试完成下载和 SHA-256 校验，未导入旧配置、用户或应用数据。部署 `20261202T153629Z-782e4f68` 核对了 19 个专属容器，实际 LLNG Debian 包为 `2.23.4-1`。成功回执 `private/fresh-llng-2206/retry.json` 的 SHA-256 为 `14d7c8b928f89a834209f6131ed453862a0d5371773afe6e5c0e5f31eb82a2e0`。

- R-005、R-010 子项。User Portal 的双用户 Chromium 通过 8 项，覆盖匿名入口、真实 OIDC 登录、两个独立目录锚点、当前会话资料和退出隔离。两名合成账号均已删除。`portal-browser.json` 的 SHA-256 为 `2fa3cfae07dcc191a5c2de822c3ecffea11575606f693596c7c3fbae8e79375c`。
- R-010 的 Nextcloud 子项。双用户 Chromium 通过 8 项，覆盖真实 OIDC 登录、两个独立目录锚点、IAM 故障时本地优先退出、另一用户会话继续、恢复后的固定回调及 state 校验。LLNG 已恢复，两名合成账号已删除。`nextcloud-browser.json` 的 SHA-256 为 `cfe97e1aab557d51df79300361cb775823bd8256954172da3c44abe96f420085`。
- R-006、R-010 的服务探针。通过受信 TLS 核对 LLNG 发现文档与 OAuth2 Proxy 配置的 issuer 逐字一致，匿名 Adminer 跳转到 LLNG，并携带网关的回调地址。LLNG 返回含签名证书的 SAML 元数据，Nextcloud 发起 OIDC 登录，PostgreSQL 的 Memories 表实际有 497,024 行。先前探针把首跳误判为网关自己的域名，另一次探针在故障测试后的健康检查宽限内执行。修正后的成功回执 `runtime-probe3.json` 的 SHA-256 为 `c158c9276920fccb39f31e8ac05000c8752ec2750fcf6aa89cb772e63d64ac02`。

R-006 的签名断言、目录准入与角色保留前次固定制品的独立证据。本轮 SAML 只重新核对实际提供端的元数据和证书。现有 OIDC Consumer 的准入、撤权及会话矩阵仍有未完成条目，发布审查保持开放。

R-001 的持久配置启动通过。原生 `anas stop` 后容器数为零，`anas start` 在 117.94 秒内启动同一活动部署和 19 个容器。工作区配置、凭据存储和 CA 逐字一致，LLNG 持久化的 OIDC 签名公钥保持一致且 JWKS 端点可用，数据库重启后仍有 497,024 行 Memories 数据。首次用 `apply --deployment` 启动活动部署被 CLI 按契约拒绝，随后使用文档指定的 `start` 复验。成功回执 `persistent-start2.json` 的 SHA-256 为 `40be5b90719752b6bb833510f17619ed1f704898611f4a47316a029faaa8aeae`。

验收后原生停止 19 个任务容器，确认专属容器和卷均为零。删除本轮工作区及其中两个 Btrfs 子卷。任务专属 Docker 和 containerd 均已停止，没有剩余的验收单元或 BuildKit 进程。nans 的 `/srv/anas-release-test-nans-1113/archives/20261202-llng-fresh-2206/final.json` 记录 20 项回执和原始日志的路径与校验和，清单的 SHA-256 为 `3838896f2aec75e9f1e6aba13231d18f0abde4ffc56037e01068f8f75d7474cd`。

### 2026-12-03 OAuth2 Proxy 与 Vikunja 接续验收

在 nans 使用 LLNG `2.23.4-r13`、OAuth2 Proxy `7.15.3-r6` 和 PostgreSQL `18.4.0-r5` 验收 R-003、R-010 的实际 Adminer 准入与会话边界。首个网关部署中两个合成管理员均能访问实际 Adminer。检查容器挂载发现 Compose 引用了 Runner 未提供的 `ANAS_MODULE_DATA_PATH`，撤权存储因此落到测试主机的 `/logout`。停止该部署，根据上轮建目录时间、本轮合成 issuer 的文件归属及无进程使用的证据，清理了该测试目录和本轮文件。原始记录在 nans `private/oidc-matrix-1203a/` 的 `mount-defect.json`、`gateway-stop-clean.json` 和 `isolated-stray-removed.json`。

改用 Runner 提供的 `DATA_PATH`，将撤权存储限定在工作区的 `data/oauth2_proxy/logout/`。在 nans 以空 Compose 环境验证缺少 `DATA_PATH` 会拒绝渲染。修复后的 Compose SHA-256 为 `ce39e8e52abd59b127f1f08fd57973c678196709a53af2b95e38aea0ec779250`，负例回执为 `mount-placeholder-rejected.json`。

修复后空工作区的原生构建与 apply 成功，部署 `20261202T161545Z-38104b90` 的 10 个容器均属本任务。容器实际绑定工作区的 `data/oauth2_proxy/logout/`，测试主机的 `/logout` 未被重新创建。`gateway-fixed-deploy.json` 的 SHA-256 为 `436d20266c6e287b61db14ff5403e39a56b34132b6d440fa606961c94d3c9184`。

- 两个管理员可访问实际 Adminer，匿名与已完成 LLNG 登录的普通用户被拒绝。网关发起退出后，LLNG 的原生确认页返回匹配 state，旧会话失效而另一管理员保留访问。移除目标管理员组后，旧会话在 4.634 秒内被拒，重新登录也无法取得访问。网关重启后两份被撤销的旧会话仍失效，另一名管理员仍能访问。9 项通过，`gateway-browser4.json` 的 SHA-256 为 `a6ae66d440c773dfb26492899c9d673b224a40227f194e4285a8259f2e71b3b6`。
- IAM 主动退出结束目标网关会话。暂停本任务 LLNG 时，网关先结束本地会话，另一用户保留访问；恢复 IAM 后，原始退出流程回到正确回调并通过 state 验证。4 项通过，`gateway-outage.json` 的 SHA-256 为 `9bbe974610d1ce7582701c55d1b8e433b309ff00e81cb026a6a23bf38f0dc6bf`。
- 首轮浏览器探针启动时路由未就绪，随后两轮依次修正了普通用户拒绝的判据，以及在真实 LLNG 页面提交原生退出确认。失败回执保留。成功轮均删除了合成账号，原生 stop 将专属容器与卷清为零，修复后工作区和两个 Btrfs 子卷已删除。

网关的 16 项有限回执和原始日志摘要归档到 nans 的 `/srv/anas-release-test-nans-1113/archives/20261203-llng-gateway-1203b/final.json`，清单 SHA-256 为 `8ad3d4e1021d8c11be457c78bfa25f60bfe38ba8c9ba1258cc5d2ad6c59a38bc`。

Vikunja `2.4.0-r5` 的原生 Linux amd64 构建、安装和前端退出补丁的两个 Vitest 用例均通过。复验制品 `sha256:943028745bf8241e3a2b30bdee36398c06f49994883a9999b42ec2cf9f951bdc` 使用部署 `20261202T165437Z-a091d54e`。第一次准入脚本缺少 PostgreSQL SCRAM 认证，后续使用容器内已有凭据进行实际查询。首轮浏览器退出也曾因菜单标签匹配过窄而中断。两轮失败回执保留。

- R-010 准入子项通过。直接 `APP_vikunja`、`APP_all` 和 `Admins` 账号通过真实 OIDC 和 PostgreSQL JIT 建号，无应用组及禁用账号被拒。五个账号均已删除。`vikunja-admission2.json` 的 SHA-256 为 `74fcd5a58e1693dbd514e73eaad7f8c201c5e3c3c25589db59ff61da32a9ea4c`。
- R-010 应用发起退出仍阻塞。正常退出时浏览器清除会话，提交 `id_token_hint` 和登记的回跳地址，LLNG 会话结束。IAM 暂停时浏览器也清除本地会话。两次退出接口均返回 200，退出前签发的应用访问令牌在两种场景下仍取得 HTTP 200。另一名用户始终保持自己的会话。既有例外只涵盖 IAM 后台主动撤销 Vikunja 应用会话。`vikunja-logout2.json` 的 SHA-256 为 `f97348d50335a84a08fc4f507390a199356f413dc765eda35848fbf5a670c0a4`。
- 上游在 2.7.1 的发布说明中确认修复退出后访问令牌继续有效的问题，当前正式版为 2.8.0。升级需要重验前端退出补丁、数据库迁移、准入和两类退出，等待确定升级方案。[2.7.1 发布说明](https://vikunja.io/changelog/vikunja-2.7.1-was-released/) [2.8.0 正式版本](https://github.com/go-vikunja/vikunja/releases/tag/v2.8.0)

两轮 Vikunja 测试工作区均已清理，专属容器、卷和验收单元为零，Docker 和 containerd 已停止。nans 的 `/srv/anas-release-test-nans-1113/archives/20261203-vikunja-oidc-1203c/final.json` 保存 15 项回执及原始日志摘要，清单 SHA-256 为 `df922bb37a0e8c695a6fe7a89e71c14cd192f7a04aacd2c7d3001cc46a7d1ab8`。R-010 整体保持未完成。

### 2026-12-03 Vikunja 2.8.0 升级验收

按用户确认把 Vikunja 从 `2.4.0-r5` 升级为 `2.8.0-r1`（上游 commit `6e788bf`，源码包 SHA-256 `120642eb6355871bedd1fe149af7e747c4686270d1cffb9d9c173c9b07c59217`）。上游 2.7.1 起在 HTTP 路径拒绝 session 已删除的用户 JWT，正是上节阻塞的原因。前端本地优先退出补丁按 2.8 的生成客户端重写，构建阶段运行补丁的三个用例及上游 OIDC 退出用例。2.5—2.8 每个版本都有前向数据库迁移，`data_breaking` 列出这五个版本。

nans 使用同一 LLNG `2.23.4-r13`、PostgreSQL `18.4.0-r5` 与任务专属引擎，按旧版安装 → 写入数据 → 原地升级 → 读回 → 准入 → 两类退出的顺序执行。第三轮全部通过（366.34 秒）：

- 升级：`2.4.0-r5` 新装后由真实目录账号经 OIDC 建立项目和任务；以新源码 `build`/`apply` 原地升级后，同一账号读回原项目与任务，迁移记录由 128 增至 163。
- R-010 准入：直接 `APP_vikunja`、`APP_all`、`Admins` 通过，无应用组与禁用账号被拒。
- R-010 应用发起退出：正常退出与 IAM 暂停两种情况下，浏览器都先清本地会话，`/api/v2/logout` 返回 200，退出前的访问令牌均返回 401；正常退出提交 `id_token_hint` 和登记回跳，LLNG 会话结束；另一用户会话始终保持。

首轮在旧版部署后路由未就绪即打开页面而失败；第二轮通过升级与数据读回，但准入脚本被多套了一层缺少环境变量的隔离包装，未执行任何账号（返回 2）。两轮失败记录保留，均为测试夹具问题，产品未改。三轮都删除了测试账号，原生 stop 后专属容器与卷为零，工作区与 Btrfs 子卷已删除，任务 Docker 和 containerd 已停止。nans 的 `/srv/anas-release-test-nans-1113/archives/20261203-vikunja280-upgrade-1203d/final.json` 记录 52 项回执、驱动和日志的校验和，清单 SHA-256 为 `a13f3b2fc72dd286d12b2b2a2a07f107f5f9da7b1e013d373cfde2e79616b265`。

本轮只覆盖 amd64 与 LLNG；Vikunja 仍无 IAM 后台退出接收端，既有例外不变。R-010 的其他 Consumer 仍未闭合。

### 2026-12-03 Forgejo 原生后台退出验收

Forgejo 升为 `17.0.1-r2`：改由官方源码包（SHA-256 `d6b32ac77e71af0737f30613d985a0dc335b694b8b989d609a0cc88972f2fd4d`）构建，补丁新增 `POST /user/oauth2/{provider}/backchannel-logout`，以标准库校验 Logout Token 并按 sid 结束对应会话；Hook 发布 `OIDC_LOGOUT_URI`、`OIDC_LOGOUT_METHODS=backchannel`、`OIDC_LOGOUT_SESSION_REQUIRED=true`。同时修正既有 Compose 缺陷：`actions_preflight` 与 `actions_controller` 各带一份同标签 build，新标签首次构建时两者并发导出，报 `image already exists`；改为仅 preflight 持有 build，controller 只引用镜像，与 LLNG dirwatch 相同，`check-shared-build` 的期望数相应改为 1。

nans 以 LLNG `2.23.4-r13`、PostgreSQL `18.4.0-r5`、Samba、Traefik 与任务专属引擎新装，第四轮业务断言全部通过（168.02 秒，部署 `20261203T054128Z-83a9208c`，Forgejo 镜像 `sha256:68463c3afc81f495894a59aee2d3a16a54641a48269740cd10582f5d382326e6`）：

- 同一目录账号在两个浏览器各建一个 LLNG 会话，另一账号一个会话，三者均登录 Forgejo。
- 浏览器 A 在 LLNG 退出后，A 的 Forgejo 会话即失效（`/user/settings` 由 200 变为 303，约 0.004 秒），同账号的 B 会话与另一账号均保持 200。
- Forgejo 日志不含 JWT 片段（`eyJ`）。

前三轮未进入部署：第一、二轮 Actions controller 的 incus CLI 构建在构建容器内经 HTTP/2 下载 Go 模块时多次 `unexpected EOF`，而同一网络命名空间以 HTTP/1.1 下载正常；以 HTTP/1.1 预取 incus 依赖、校验记录和签名树头，追加进夹具的本地模块缓存（不覆盖既有文件），宿主断网复现确认保留 Go 默认校验时可离线构建。更正（2026-12-05）：该 `file://` 路径在 Docker 构建容器内不可见，第三、四轮 incus 阶段实际很可能经公网回退重试成功，而非命中本地缓存；后续改在任务网络命名空间内以 127.0.0.1 HTTP 提供缓存。第三轮暴露上述 Compose 竞争。第四轮清理阶段断言“stop 后卷为零”失败，留存的是 `forgejo_actions_state`，按 `technical.md` 该卷须跨重建保留，属驱动断言过严；已手工删除该测试卷与工作区。四轮均删除测试账号，专属容器与卷为零，任务 Docker 与 containerd 已停止。证据在 nans `/srv/anas-release-test-nans-1113/archives/20261203-forgejo-bcl-1203e/evidence.tgz`，SHA-256 `85907cf8c3a70422c5d053b862eb4a474ca2a21ffcb8a3680aa5daf48a1ed34a`。

本轮只覆盖 amd64、LLNG 与后台退出；Forgejo 的目录同步与权限收敛、MeshCentral 仍未验收，上方清单项保持未完成。

### 2026-12-04 NetBird 撤权缺口实测（测试专用放行）

为把 NetBird 的拒绝理由从源码判断变成实测，nans 在隔离副本里仅对测试源码去掉 LLNG Hook 的 NetBird 拒绝（`if false && …`，标注 TEST-ONLY），产品源码未改。以 `0.76.1-r7`、LLNG `2.23.4-r13`、eturnal、PostgreSQL、Samba、Traefik 新装；三个上游镜像按 `.github/mirrors.json` 的 digest 从 Docker Hub 拉取后打本地标签。第三轮通过（370.82 秒，部署 `20261204T144321Z-600bfee3`）：

- 登录：Dashboard 携带 LLNG ID Token（JWT，`aud=netbird`、issuer 一致、`sub` 为目录 anchor），首个 `APP_netbird` 用户成为 owner，用户 ID 即 anchor。无应用组用户停在 LLNG，未获得令牌。
- 角色映射缺口：目录 `Admins` 成员登录后在 NetBird 中为 `user`、待审批、被阻止，API 返回 403；目录管理员不会成为 NetBird 管理员，需 owner 手工批准和提权。
- 撤权缺口：owner 批准并提权一名应用组用户为 admin，其创建 PAT 与 setup key 后，目录停用该账号并移出 `APP_netbird`。之后新登录被 LLNG 拒绝，但已签发的 Dashboard ID Token（剩余约 3598 秒）与 PAT 访问 `/api/users/current`、`/api/users`、`/api/setup-keys` 均仍返回 200。
- 原生封禁有效：owner 以 `PUT /api/users/{id}` 设 `is_blocked=true` 后，同一 ID Token 与 PAT 立即 403。方案 1/2 要自动化的正是这一原语。
- 管理端日志不含 JWT 或 PAT 原文。

前两轮失败于测试就绪判定：management 首次启动需在线下载约 28 MB 的 GeoLite2 库（nans 约 78 秒），期间 API 由 Traefik 返回 502，而驱动只检查了 Dashboard 首页。改为同时等待 `/api/users` 返回 401 后通过。这也说明产品缺少 management 健康检查，`apply` 完成时 API 可能尚不可用，且首启依赖外网下载；记录为观察，尚未修改。四个测试账号均删除，专属容器与卷为零，工作区已删除。证据 nans `/srv/anas-release-test-nans-1113/archives/20261204-netbird-gap-1204a/evidence.tgz`，SHA-256 `1cdeac29a8b17f33ef11bcdeac379eeaaa845a0553ff5f4101b02af89c536aec`。

结论：LLNG-READY-R-003 的拒绝理由实测成立，NetBird 清单项保持未完成，等待用户选择补齐方案。本轮未测 SSO/setup-key peer 的持续连接。

### 2026-12-04 Immich CAEP 目录撤权与 OIDC 角色缺陷修复

首轮在 nans 实测时发现实际缺陷：OIDC 的 `anas_role` 对所有人都是 `user`。原实现用全局 `macros anasRole = inGroup("Admins")`，而 LLNG 默认先 setMacros 再 setGroups（`Portal/Main/Run.pm` 的 `groupsAndMacros`，未设 `groupsBeforeMacros`），全局宏求值时会话尚无组。Immich 因此以“首个注册账号必须是管理员”拒绝目录管理员（回调 400）。改为与 SAML 相同的按 RP 宏 `oidcRPMetaDataMacros/<client>/anasRole`，在签发 claim 时计算；重建注册同时删除旧全局 `macros.anasRole` 和全部 RP 宏。LLNG 镜像内容变化，升为 `2.23.4-r14`；`TestTrustedOIDCRoleAttributeLoop` 在 Linux Bash 5 上实际执行通过（macOS Bash 3 跳过）。

以 r14 与 Immich `3.2.4-r2`（ML 关闭）、PostgreSQL、Samba、Traefik 新装，第六轮通过（288.89 秒，部署 `20261204T151259Z-c63e54e4`）：

- 目录 `Admins` 成员首个登录成为 Immich 管理员。
- 应用组用户登录后建立会话、API key 与相册分享链接，三者均 200；另一用户同样建立。
- 目录把该用户移出 `APP_immich` 后 9.10 秒内，LLNG 发出 CAEP `session-revoked`，旧会话、API key、分享链接均 401；另一用户三项保持 200；该用户新登录停在 LLNG。
- 重新加入应用组后可再登录并新建三项凭据；旧凭据仍 401；90 秒后新凭据仍 200，说明通知重试没有用原截止时间以外的时间撤销新授权。
- Immich 日志不含 JWT。

前五轮均为测试夹具或环境问题，以及上述缺陷：Valkey 镜像未在 nans（按 `.github/mirrors.json` digest 拉取并打标签，ML 镜像的本地副本 digest 一致后打标签）；autoLaunch 跳转中点击按钮超时（改为先等待 LLNG 表单）；邮件 claim 域名来自目录（只比对本地部分）；首个账号须为管理员（夹具增加 `Admins` 用户先登录，从而暴露角色缺陷）。回调响应曾把测试会话 accessToken 写入私有结果，归档前已脱敏并修正探针。三个测试账号已删除，专属容器与卷为零，工作区已删除。证据 nans `/srv/anas-release-test-nans-1113/archives/20261204-immich-caep-1204b/evidence.tgz`，SHA-256 `f07f0c6223b8ebc9bb16645b27d80fbda8b46b51ee536efe734b095a61216f4a`。

本轮只覆盖 amd64 与 LLNG；ARM64、Immich 移动端与 WebSocket 断连未测，Immich 清单项因此暂不勾选。

### 2026-12-04 MeshCentral 原生连接的退出与目录撤权

以 LLNG `2.23.4-r14`、MeshCentral `1.2.4-r9`、PostgreSQL、Samba、Traefik 新装，第三轮通过（305.92 秒，部署 `20261204T153042Z-a94c342b`）。探针在已登录页面内直接建立原生 `control.ashx` 与成对 `meshrelay.ashx` 连接，不用前置登录页代替：

- 同一用户两个 LLNG 会话（a1、a2）与另一用户 b 各自建立控制和中继连接并实际传输数据，账号 ID 为 `user//~oidc:<anchor>`，均非站点管理员。
- 在 a1 的浏览器 LLNG 退出后，a1 原 Cookie 不能再认证控制连接；a2 与 b 的已建立连接保持。
- 目录把该用户移出 `APP_meshcentral` 后 6.02 秒内，a2 的已建立控制与中继连接被服务端关闭；旧 Cookie 和旧控制令牌重放均被拒；b 的连接保持；该用户重新登录无法认证控制连接。
- 重新加入应用组后可登录并建立连接，90 秒后连接仍在，未被通知重试误撤。
- MeshCentral 日志不含 JWT。

前两轮为驱动问题：首页返回 302 跳转登录而就绪判定要求 200；重新准入后页面仍在跳转即执行脚本。另把“撤权后无法登录”从只看浏览器落点改为实际尝试控制连接认证。两个测试账号已删除，专属容器与卷为零，工作区已删除，任务 Docker 与 containerd 已停止。证据 nans `/srv/anas-release-test-nans-1113/archives/20261204-meshcentral-1204c/evidence.tgz`，SHA-256 `5668faccf43cb9f594c72819a2ad2866bd48251d98256baf89a5caf9533cbe72`。

未覆盖：应用内 `/logout` 发起的退出（既有 finance 脚本覆盖过该方向）、真实 Agent 设备中继、ARM64。Forgejo 的目录同步与权限收敛仍未验收，因此 MeshCentral/Forgejo 合并的清单项保持未完成。

### 2026-12-05 r15 契约对齐与 OIDC Consumer 矩阵

按 [IAM 退出与撤权契约](../../../../docs/architecture/iam-logout-revocation.md) 修正 Provider 侧缺口，LLNG 镜像内容变化，升为 `2.23.4-r15`：

- 注册：OIDC Client 的 `sub` 只能映射到 `anasIdentityAnchor`；`SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE` 不是该属性、或 `sub` 指向其他来源时渲染即拒绝。只有显式 `OIDC_LOGOUT_SESSION_REQUIRED=false` 且映射 `sub:anasIdentityAnchor:1` 的 Client 才注册为 CAEP 策略接收端（原为“非 true 即视为 false”）。
- 普通退出：凡发布 `OIDC_LOGOUT_URI` 的 Client 一律 `LogoutSessionRequired=1`，Logout Token 总带 `sid`；bookkeeping 原先因未声明而收不到 `sid`。
- 发码与刷新复核准入：新增 `oidcGotTokenRequest` 钩子，在授权码兑换与 refresh 前按 anchor 重查目录启用状态与 RP 规则；不准入则删除该授权码/刷新令牌并返回 `invalid_grant`，目录不可用返回 503 且保留令牌。
- 策略撤权：`event_timestamp` 改为原截止时间向上取整的整数秒，重试不变；dirwatch 在待办计划持久化后即推进游标，失败条目按 5 秒起翻倍、上限 300 秒退避重试，`health.json` 增加 `oldest_pending` 与 `last_error`。
- 单元：`go test ./...`（hook）与镜像内 `prove`（`oidc.t`、`watch.t`、`policy.t` 等）通过。

未改、记录为偏差：`sid` 按“SSO 会话 × RP”计算（上游 `getSidFromSession`），并非每次授权一个，改为逐次授权需上游补丁；普通退出由上游一次性发送，不进 dirwatch 重试队列；策略事件只发给经 LLNG 实际授权过的应用。（三项均已在 r16 关闭，见下节。）

nans 隔离环境（`/srv/anas-release-test-nans-1113`，任务专属引擎）新装验收，镜像标签 `ghcr.io/anas-project/anas-llng:2.23.4-r15`，各工作区各自构建同一源码：

| 组 / 轮次 | 部署 | LLNG 镜像 ID | 结果 |
| --- | --- | --- | --- |
| base-r1 | `20261204T192346Z-6e0aca8a` | `sha256:691ce4117fda1a4cfdcbb29640a2424d8f7602b86e3cfcb2b3f21560c0945fb8` | 注册断言通过；镜像内 prove 因 macOS 打包带入 `._*.t` 失败，删除后在 g1 通过 |
| g1-r1（user_portal、oauth2_proxy+Adminer、MeshCentral、Immich） | `20261204T192827Z-83f62078` | `sha256:a8baaf6abec9df50a0615be1f92c1e6596e3ee04b39037f79f063255abf22813` | prove 通过；前三者全部通过；Immich 因探针未等待 SPA 跳转失败 |
| immich-r1 | `20261204T194047Z-92bcff6f` | `sha256:225f896b117736be4ff3905a13c49b4e33d2118760485f3e3bee33bb5b7840ec` | 18 项全部通过（315.84 秒） |
| g2-r1（Nextcloud、Forgejo、Vikunja） | `20261204T194613Z-602c5fe5` | `sha256:3318c855634602b4538db4ca74dda2e57d0b7dc98eb72f6deb26d28a7e274648` | 全部通过（781.23 秒），含下列已接受限制 |
| g3-r1 | — | — | 构建前失败：mail 要求 samba_dc 显式开启邮件目录资源，驱动未配置 |
| g3-r2（mail、bookkeeping，附 user_portal） | `20261204T200151Z-de105b91` | `sha256:c405e5956d33d4f22ff4a7e5aac1c6e96bdc1cfd230e029856ce842a7b1ecaaf` | 全部通过（601.35 秒）；新工作区无旧邮件数据，`mail_initial_snapshot_id` 用占位引用，未启用 service API 与原生收信 |

每个应用的断言：同一用户两个 LLNG 会话加另一用户；IAM 退出只结束对应 `sid` 的应用会话；应用发起退出结束应用会话与 IAM 会话；目录移出应用组、停用、删除后旧会话失效且新登录被拒，另一用户保持；重新加入后可登录，60 秒后新会话未被通知重试误撤；最后读取 dirwatch 健康状态。

- 注册：每个后台退出 RP 实测 `LogoutSessionRequired=1`；Immich、MeshCentral、oauth2_proxy 注册为策略接收端；`sub` 映射为空或 anchor。
- 撤权耗时：Immich 移组 6.05 秒、停用 4.02 秒、删除 8.05 秒；Nextcloud 6–8 秒；bookkeeping 2–6 秒；mail 0.1 秒内（自身目录访问检查先于 LLNG 通知生效）；其余均在 150 秒轮询窗口内。dirwatch `pending=0`、`last_error=null`。
- user_portal 无应用组门槛，移组项不适用（会话保持）；停用、删除通过。
- Forgejo 应用内 `/user/logout` 只清本地会话、不发起 IAM 退出（模块文档已写明未接 RP-Initiated Logout，LOGOUT-R-021 仍未关闭），实测 IAM 会话保持；IAM 退出、停用、删除、移组均通过。
- Vikunja 无后台接收端（用户已接受的限制）：IAM 退出、停用、删除、移组后旧会话仍在，新登录被拒；健康状态 `limited_clients=["vikunja"]`。
- Gopeed：阻塞，未执行。其 Hook 要求真实 anasd/hostd service API 与以 anchor 为键的 `gopeed.users`，模块文档规定只在 ln KVM 实验 VM 测试，本任务禁止使用 ln。
- NetBird：LLNG Hook 继续拒绝注册，结论见 2026-12-04 实测，本轮不变。

应用侧观察（本轮未改）：Immich 无条件注册 CAEP，不检查绑定是否支持（对 LLNG/Casdoor 无害）；Nextcloud、Forgejo、mail、user_portal 未协商 CAEP，策略撤权只经受影响 SSO 会话的按 `sid` 退出到达，因此应用密码、PAT 等长期凭据不会被撤销；Forgejo 目录同步与管理员角色撤销、各应用的管理员组移除本轮未测。

结论：LLNG-READY-R-003 在 user_portal、oauth2_proxy、MeshCentral、Immich、Nextcloud、Forgejo、mail、bookkeeping 上通过（Vikunja 按限制记录、Gopeed 阻塞）；LLNG-READY-R-010 仍未完成：Gopeed 阻塞，NetBird 拒绝，管理员角色撤销、ARM64 与应用侧 SAML 未测。按 LLNG 组合：LOGOUT-R-015/016（Nextcloud OIDC）、R-019/020（MeshCentral，本轮未重测中继）、R-022（Forgejo IAM→Module）、R-027/028（oauth2_proxy）本轮通过；R-023 通过、R-024 按不支持记录（Vikunja）；R-021（Forgejo Module→IAM）未实现；R-017/018（SAML）与 R-025/026（NetBird）未执行。所有测试账号已删除，专属容器、卷与工作区为零。g3-r1 遗留的空工作区（两个 btrfs 子卷）已手工删除；任务 Docker、containerd 与两个 Go 模块代理已停止。证据 nans `/srv/anas-release-test-nans-1113/archives/20261205-llng-matrix-1205e/evidence.tgz`（不含私有配置与源码），SHA-256 `c5ae3a012372548be60e05464c8ab026185f34220c4f048a1d8bf5d7bae61572`。

### 2026-12-05 r16 逐次授权 sid 与普通退出重试

关闭 r15 记录的三项偏差（契约 §5.1、§5.4、§5.5），镜像升为 `2.23.4-r16`。第三项按用户 2026-12-05 的决定（只登记登录过的用户，不保存目录副本）实现，契约 §5.5 同步写入不保存用户目录的 Provider 的例外。

补丁与改动（相对 r15 源码，`+新增/−删除` 行）：

| 文件 | 行数 | 内容 |
| --- | --- | --- |
| `llng/patches/0001-oidc-authorization-sid.patch`（新增，上游 Issuer `OpenIDConnect.pm`） | +43/−7 | 授权码兑换生成随机 `sid` 写入 ID Token 与刷新令牌，刷新沿用；会话按授权写 `_anasOidcSid_<sid>`；IAM 退出先写 `_anasLogoutStarted`，此后该会话的授权码兑换返回 `invalid_grant`；退出按记录逐个授权发送，失败触发 `anasBackChannelLogoutFailed`；`id_token_hint` 接受记录中的 `sid` |
| `llng/Dockerfile` | +6/−1 | 构建时 `patch -p1 --forward` 应用补丁，失败即中止，随后卸载 `patch` |
| `llng/AnasOIDC.pm` | +35/−8 | 失败钩子写入退出待办；门户后台退出请求超时 10 秒；用户授权任一应用时登记为所有协商 CAEP 应用的策略接收对象（记录当时准入状态），被请求的 CAEP 应用仍要求准入 |
| `llng/PolicyRecipients.pm` | +29/−0 | `logout-outbox/` 写入（0600、fsync）与读取校验 |
| `llng/DirectoryWatch.pm` | +13/−0 | 每轮把待办并入 `pending.json` 后删除，沿用退避与健康字段 |
| `llng/DirectoryRevoke.pm` | +18/−7 | 目录撤权按记录的每个 `sid` 通知，只删除已通知的记录 |
| `llng/tests/sid.t`（新增）、`revoke.t`、`watch.t`、`oidc.t` | +48、+15、+32、+23/−3 | 补丁后的 Issuer、逐 sid 撤权、待办接收与退避、CAEP 全量登记 |

镜像内 `prove`：8 个文件 177 项通过（r16u）。

nans 隔离环境实测（同一源码，各轮各自构建；契约检查用专用用户，只属于 A、B 两个应用组）：

| 组 / 轮次 | 部署 | LLNG 镜像 ID | 结果 |
| --- | --- | --- | --- |
| g1-r16j（user_portal、oauth2_proxy+Adminer、MeshCentral、Immich） | `20261205T003124Z-90e5102a` | `sha256:7d44cb1bdbd2a24e21657650f6b71f649ed6b1f4a3e38c7bee4b0857b1f74927` | 原有矩阵 68 项全部通过；契约检查 1、2 通过；检查 3 因探针在 dirwatch 首次投递前读取健康状态而失败（探针缺陷，已改为轮询） |
| g1-r16s（Immich 矩阵 + 契约，A=MeshCentral，B=Immich） | `20261205T024230Z-7c5572ec` | `sha256:6b3704a41b872be0c34c631129f949f9528cae2de03523c0d129f815b0e29aaa` | 18 项矩阵与 4 项契约检查全部通过 |
| g1-r16u（最终源码，完整 g1 矩阵） | `20261205T040218Z-dd5d5681` | `sha256:bc78be896855a363c8b261a057cf1078838165dba92c14c042bff9044dd38061` | prove 177 项、原有矩阵 68 项与契约检查 1–4 通过；检查 5 因探针把记录中的字符串 `"1"` 按数字严格比较而失败（登记本身已成功，见下行） |
| g1-r16v（最终源码，Immich 矩阵 + 契约） | `20261205T042242Z-7fad9294` | `sha256:300ecf51cde384f835ee7ae34e35eacc9b9628244ebbde6d617de1e7583d6698` | 18 项矩阵与 5 项契约检查全部通过 |
| g2-r16a（Nextcloud、Forgejo、Vikunja；A=Nextcloud，B=Forgejo） | `20261205T030118Z-1a389de3` | `sha256:cfb1c777126f9d7b2c64aaa265f87545c8b257acb7eefdc681c31491cf36bd32` | 原有矩阵 51 项与 4 项契约检查全部通过（Vikunja 仍按无后台接收端限制记录） |

契约检查（g1-r16s）：

- `contract_login_two_apps_one_iam_session`：同一 IAM 会话登录 A、B，通过。
- `contract_app_revocation_keeps_other_app`：只把用户移出 A 的应用组，A 会话 8.09 秒内结束，B 会话与 IAM 会话保持。
- `contract_old_retry_spares_new_authorization`：A 暂停（`docker pause`）期间移出 A 组产生重试，随即重新加入，保持暂停约 6 分钟让退避达到 300 秒上限；恢复后在同一 IAM 会话内只清 A 的 Cookie 重新授权，0.40 秒登录成功，此时仍有 2 项旧重试待投递；230.33 秒后投递完毕，新授权与 B 均保持。
- `contract_logout_retry_after_receiver_outage`：A 暂停时执行 IAM 退出，B 在 0.02 秒内结束，失败的 A 退出进入待办（pending=1）；A 恢复 24.23 秒后 A 会话结束；另一 IAM 会话中的 A 会话保持；最终 `pending=0`。

- `contract_policy_reaches_caep_app_without_grant`（r16v，§5.5）：另一用户只登录 user_portal，即被登记为 Immich、MeshCentral、oauth2-proxy 的策略接收对象；随后移出 MeshCentral 应用组，该用户从未经 LLNG 登录 MeshCentral，MeshCentral 仍在 8 秒内记录了针对其锚点的策略截止时间，`pending=0`。

g2 三个应用都不是 CAEP 接收端，第三项改动在 g2 不生效，g2-r16a 结果沿用。

g2-r16a（A=Nextcloud，B=Forgejo）：检查 1 中 A 6.26 秒结束、B 与 IAM 会话保持；检查 2 新授权 5.95 秒建立时仍有 1 项旧重试待投递，246.11 秒后投递完毕，新授权与 B 保持；检查 3 中 B 0.06 秒结束、失败退出入待办，Nextcloud 恢复后 0.05 秒自行结束 A 会话（其会话校验依赖已删除的 IAM 会话），探针结束时该重试仍待投递（`pending=1`）。因此重试到达后结束会话由 g1 的 MeshCentral 证明，Nextcloud 未单独证明。

本轮发现并修复：r16 首版中，IAM 退出逐个发送期间 Immich 页面自动重新登录，在已通知 Immich 之后又兑换出新授权，IAM 会话删除后该 Immich 会话残留（r16i，Traefik 记录 00:20:33 Immich 已收到 200，00:20:34 新会话产生）。补丁改为退出开始即拒绝该会话的授权码兑换，r16j 起 LLNG 日志出现 `User session is being logged out`，B 均及时结束。另把 `sid` 记录从单个 JSON 字段改为每次授权一个字段，避免并发兑换互相覆盖。

探针调整（不涉及产品）：接收端停机由断开 Traefik 网络改为 `docker pause`（长时间断网后重连，Traefik 5 分钟内仍无法转发，r16q）；重新授权前关闭旧应用页并断言旧会话不再出示；检查 2 断言新授权建立时旧重试仍待投递，确保检查的是“旧重试晚于新授权到达”。r16b–r16i、r16k–r16r 为排查轮次，结论已并入上文。

观察（本轮未改）：

- 重新加入应用组不触发 dirwatch 的相关事件，存活 SSO 会话的组属性要到下次周期对账（移出后 ≤300 秒）才刷新；MeshCentral 依赖 `groups` 声明，在此之前拒绝该用户重新登录（回调成功后重定向回 `/auth-oidc` 并返回 500）。属于重新准入延迟，不影响撤权。
- MeshCentral 每次登录在 LLNG 留下两次授权码兑换，只持有其中一个 `sid`；多出的授权在退出时同样被通知，无害。
- 访问令牌 JWT 与 UserInfo 中的 `sid` 仍为上游派生值，契约不使用。
- 补丁前已存在的 SSO 会话没有逐次授权记录，仍按派生 `sid` 通知一次。

结论：LLNG-READY-R-003 在 r16 下维持 r15 的通过范围，并新增逐次授权 `sid`、退出期间拒绝新授权、普通退出重试与无授权 CAEP 应用的策略投递实测通过；LLNG-READY-R-010 仍未完成（Gopeed 阻塞、NetBird 拒绝、管理员角色撤销、ARM64 与应用侧 SAML 未测）。按契约 §5.5 例外，从未经 LLNG 授权过任何应用、只持有更早其他 IAM 签发应用凭据的用户不在策略投递范围内。

清理：所有测试账号已删除，每轮专属容器、卷、btrfs 子卷与工作区为零（保留用于排查的 r16i、r16m、r16o–r16r、r16t、r16u 栈已逐一删除）；任务 Docker、containerd 与两个 Go 模块代理已停止；nans `/tmp` 下本任务的检查脚本已删除。证据 nans `/srv/anas-release-test-nans-1113/archives/20261205-llng-r16/evidence.tgz`（驱动、探针、各轮结果、日志与 sid 哈希快照，不含私有配置与源码），SHA-256 `0cc80f52021d5e1d55e8fa15deb6e3e5c8b56a63c9f1799d675465182341dd3f`。

### 2026-12-06 发布范围与 ARM64 后续项

用户确认本版只验收 amd64；Gopeed、NetBird 与应用侧 SAML 移出本版；R-001 旧版升级不豁免；
R-009 只测 LLNG 自身。`.github/modules.json`、`.github/images.json` 已把 llng bundle 与镜像改为只含
`linux/amd64`，避免发布未在本版验收的 arm64 制品。本节不改变已有结果。

本版 R-010 结算范围（以 r16 为当前结果，见上两节）：user_portal、oauth2_proxy+Adminer、MeshCentral、
Immich、Nextcloud、Forgejo、mail、bookkeeping 的撤权与会话矩阵已通过；Vikunja 按已接受限制记录；
管理员角色撤销尚未测，仍阻止 R-010 完成。Forgejo 应用发起退出（LOGOUT-R-021）未实现，归双向登出计划。

移出本版、留作后续的项目（不计为通过，也不阻塞本版）：

| 项目 | 现有证据 | 后续动作 |
| --- | --- | --- |
| ARM64 镜像与运行 | 2026-11-05 AC 与 2026-12-02 nans 的 ARM64 构建及 137 项原生 Perl 回归（QEMU，见上文） | 恢复 ARM64 发布时用当时候选重跑构建、原生回归和 OIDC Consumer 矩阵，再把 arm64 加回发布目录 |
| Gopeed 撤权与会话 | r15 阻塞：需真实 anasd/hostd 与 ln KVM 实验 VM | 随 Gopeed 发布另行验收 |
| NetBird（LOGOUT-R-025/026） | Hook 拒绝注册（2026-12-04） | 补齐 Dashboard/peer/PAT 撤权后再验收 |
| 应用侧 SAML / SLO | IAM SAML 提供能力按 R-006 验证；应用侧未接入 | 有应用接入 SAML 时另立判据 |

### 2026-12-06 nans 发布验收（r17 候选）

结论：本版范围内 LLNG 的 R-001、R-006、R-008、R-009 与 R-010（管理员角色撤销）全部通过。原写“本计划无剩余
阻塞项”有误：M2（R-002、R-003）同属本版范围，结果见下节“2026-12-06 M2 收口与 r17 镜像基线”。

基线：nans 隔离 Docker（socket `/run/anas-release-test-nans-1113.sock`，前缀 `anas_oidcm1203_`，域
`llngtest.invalid:18443`），amd64。工作区源码为当前 master 工作树加本任务变更；r17 修复见下。
r1 栈部署 `20261205T204509Z-777564d0`；该栈数据目录 20:56 被同机另一会话的清理误删，之后新建 r2 栈
（部署 `20261205T210838Z-2e329c5a`，工作区移到 `/srv/llngrel-r2`，避免同类清理匹配）。被测 LLNG 镜像
`sha256:44b538108845a7708d414cf62500273e76074e012799cab9f4294afdef5761de`（2.23.4-1）：代码与 r17 一致，
被测源码快照里只有 `module.yml`、`docker-compose.yml`、`localization.yml` 的 revision 标签仍为 r16。

本轮修复（r17）：

- `PolicyRecipients.pm`：之后的登录只抬高 `allowed`/`admin` 标记、不再降低，抬高时生成新版本让并发撤权计划重试。
  此前同一用户先以普通身份、后以管理员身份登录时，管理员标记丢失，失去管理员组后不发撤权（IMMI-R-010 实测发现）。
  `policy.t` 新增回归，原生 Perl 8 个文件 188 项通过。
- 测试夹具：主机参数改由 `ANAS_LLNG_FIXTURE_HOST` 指定，finance 默认值不变；容器内浏览器经控制目录调用宿主夹具
  （`fixture-control.mjs`）；新增并入库 SAML 夹具 `test-env/scripts/llng-saml-fixture.py`；按“只测 LLNG”重写
  `llng-resource-benchmark.py`（T-007）。
- 测试判定修正（非产品缺陷）：LLNG 每个 worker 按 `checkTime=1` 在各自下一次请求时才重载配置，改密钥后数秒内
  请求可能落到旧配置 worker，轮换用例改为“连续多次结果一致”才算切换完成；恢复夹具的就绪判断改为本次启动后
  写入的就绪标记且容器健康（否则 Traefik 尚未路由，入口 404）；ANAS samba_dc 每次启动重写 smb.conf 并固定
  `old password allowed period = 0`，该栈上服务凭据用例按“旧 LDAP 密码立即失效”断言（finance 的 1 分钟窗口不变）。

| 需求 ID | 用例 / 运行 | 结果 |
| --- | --- | --- |
| LLNG-READY-R-001 | r2 全新部署；T-008 `upgrade5` | 通过：全新安装后入口全部 200；旧版 2.23.2 镜像 `sha256:58f81c29…`（源码 058d5c2c）建立真实身份后升级到 2.23.4，表内容、旧中央会话、签名公钥与 Vikunja 应用身份均保留，候选恢复且旧基线保留 |
| LLNG-READY-R-006 | T-010 `saml3`（固定 crewjam 验证器） | 通过 8/8：直接组、改名、嵌套组、APP_all、管理员角色均得到签名断言且 NameID/属性为锚点；篡改断言被拒；无准入组与缺锚点被拒；目录状态复原 |
| LLNG-READY-R-008 | T-005 `rot-key-4`、`rot-client-3`、`rot-service-3`、`rec-enroll/base/restored-2`、`rec-fail-5` | 通过：签名键发布→提升→提前退役→回滚，真实门户与 Nextcloud 身份不变；客户端密钥轮换拒绝不匹配/退役密钥并可回滚；专用 LDAP/SCRAM 凭据轮换拒绝退役密钥、新会话写库；空库恢复（`sessions` 158、`psessions` 4、`oidcsessions` 59、`samlsessions` 26 行一致，pending 13 条）后门户/备用 Passkey、Vikunja 身份与签名公钥一致，回滚成功；损坏归档被校验和与原生导入双重拒绝，原表与配置保留 |
| LLNG-READY-R-009 | T-007 `bench1` | 实测见下表 |
| LLNG-READY-R-010 | LOGOUT-R-022 `forgejo-logout6/8`、IMMI-R-010 `immich6`（r1，修复后部署） | 通过：Forgejo 重启后会话保持、失去管理员组后 10 秒内会话结束且再次登录不再是站点管理员；Immich 失去管理员组后 11 秒内撤销会话、API key 与分享链接 |

R-009 实测（LLNG 2.23.4-1，`LLNG_WORKERS=2`，容器无内存/CPU 限制；主机 16 核、14 GiB，开始/结束
loadavg 2.05/1.39，内存压力 avg10 0.48/0.00；单用户预热 4 次、空闲 30 秒、并发 2 执行 60 次全新授权+密码表单+换码+UserInfo，
直连 LLNG 容器 HTTP，不含浏览器/TLS/代理耗时）：

| 组件 | 空闲 working set 中位/最大 | 空闲 CPU（单核%） | 负载 working set 中位/最大 | 负载 CPU（单核%） | swap |
| --- | --- | --- | --- | --- | --- |
| llng | 185.6 / 188.1 MiB | 0.18 | 190.3 / 191.4 MiB | 59.1 | 0 |
| llng_dirwatch（必需目录事件消费者） | 76.6 / 77.2 MiB | 0.38 | 76.6 / 76.8 MiB | 0.19 | 0 |

60/60 成功且 subject 一致；耗时中位 475.8 ms、p95 596.9 ms、最大 632.0 ms；吞吐 4.11 次登录/秒。
容量建议（非实测承诺）：两进程合计常驻约 270 MiB，建议为 LLNG 预留至少 384 MiB 内存；登录高峰按两 worker
约 4 次/秒估算，需要更高并发时增加 worker 并重新测量。

证据：nans `/srv/anas-release-test-nans-1113/archives/20261206-llng-release/`：`evidence.tgz`
（r1/r2 各轮控制台、报告与夹具输出及驱动，不含口令、Passkey 私钥、数据库转储与源码）SHA-256
`5f21ac115b79f324d7297a8c239fffe220154dcb1ad549878cdec162f098578a`（2026-12-06 重新打包，把 JSON 中的测试账号口令与 API key 替换为 `[redacted]`；原包 `3b36a8c7…` 已被替换）；`resources-llng.json` SHA-256
`8fad5ba684589b503ada4bc48b198a1e31468de9e9db95512b83cebb1a4c6bec`。测试栈清理结果记录在发布验证计划。

### 2026-12-06 M2 收口与 r17 镜像基线

结论：本版范围内 LLNG-READY-R-002、R-003 通过，M2 完成。Vikunja 按已接受限制记录（IAM 后台退出不撤销其应用会话）。

r17 镜像基线（amd64，标签 `ghcr.io/anas-project/anas-llng:2.23.4-r17`，`module.yml` revision 17）：

| 运行 | 镜像 ID | 说明 |
| --- | --- | --- |
| r2 栈 rb17 重建（部署 `20261205T224943Z-c4e9d19b`） | `sha256:50bcd5b5fc3227221a37ffcee848310c93c7de0a11d3cf3272e73ee8f5aef6a1` | 本节 T-001 与 prove 使用 |
| r2 栈门户/Nextcloud 重建后（部署 `20261206T000202Z-fb9ab72a`） | `sha256:381496525d1a…`、`sha256:9ff00d4a09ad579a51e9a44a973a182d49d77d536211a75fc136871cb91f47d7` | 与上行 config 和 RootFS 各层逐一相同，仅顶层 ID 不同 |
| g1 新装 `g1-r17c`（部署 `20261206T004346Z-79016124`） | `sha256:88f6455ae8b83457809593855d0365c457b7045abd2dbc0fea92872b7fb685fc` | 创建时间 `2026-12-05T22:50:02Z` 与 rb17 构建相同，34 层；发布前以此为最后实测 ID |

同一源码多次构建得到不同顶层 ID，因此发布制品须与上述层内容核对，而不是只比顶层 ID。被测源码为当前工作树的
`modules/llng`（revision 17）；之后对 `modules/llng/hook` 的改动（OIDC Consumer 的 `OIDC_END_SESSION_URL`，以及并行
会话的 `LLNG_PORTAL_HOME_URL`）只改 Hook 渲染，不进入镜像。

本轮相关修复与驱动调整：

- 产品：LLNG Hook 为 OIDC Consumer 发布 `OIDC_END_SESSION_URL`（`<portal>/oauth2/logout`，与 discovery 一致）；此前
  Immich 渲染要求该变量，门户退出无法串联 Immich。`iam_test.go` 增加断言，zh/en 技术文档、IAM 能力设计与变更记录已同步。
- 测试判定（非产品缺陷）：`llng-portal.spec.mjs` 的游标断言改为 r16 起的设计——计划写入 `pending.json` 后即提交游标，
  接收端失败不阻挡游标；`llng-event-status.py` 主机模式跳过事件日志末尾的不完整记录。
- 夹具（只影响 nans）：门户与应用 A 分别用 `APP_nextcloud`、`APP_immich`（门户本身不按组准入，组撤权改用 Nextcloud 会话
  判定；写入账号只对应用目录登记的组有 `member` 写权）；最短密码期限用测试 PSO 置 0；finance 默认值不变。

| 需求 ID | 运行 | 结果 |
| --- | --- | --- |
| LLNG-READY-R-002 | T-001 `t001c`（r2，镜像 `50bcd5b5…`）；g1-r17c 与 rb17 原生 Perl | 通过：真实目录事件→计划持久化→游标提交；接收端故障不阻挡游标、恢复后补发；重启后游标不回退；日志末尾不完整记录被跳过且不阻塞后续事件；原生 `journal.t`、`watch.t` 等 8 个文件 190 项在 rb17 与 g1-r17c 两次通过 |
| LLNG-READY-R-003 | g1-r17c（user_portal、oauth2_proxy+Adminer、MeshCentral、Immich，73 项）；T-001 `t001c` 17/17 | 通过：每个应用两个会话加另一用户；IAM 退出只结束对应 `sid`，应用发起退出结束应用与 IAM 会话；移组、停用、删除结束现有会话（MeshCentral/Immich 约 0.01 秒，Adminer 网关 6 秒），另一用户保持，新登录被拒，重新准入后可登录且旧撤权重试不误伤新会话；契约项（两应用共用一个 IAM 会话、撤销一个应用保留另一个、接收端中断后退出重试、无授权 CAEP 应用收到策略）通过。user_portal 不按组准入，移组项按“不适用、会话保留”记录。T-001 覆盖门户停用/组撤权、委派重置/解锁与 Vikunja 限制。管理员角色撤销见上节 R-010（Forgejo 10 秒、Immich 11 秒）。Nextcloud、Forgejo、mail、bookkeeping 的目录撤权最后一次矩阵为 r16（g2/g3）；r17 只改 `PolicyRecipients.pm` 的标记合并，r17 下 Nextcloud 与 Forgejo 的退出另由 PORTAL-T-010、LOGOUT-R-021/022 实测 |

另记（不属 R-002/R-003 判据）：管理员直接在会话存储删除一个 LLNG 会话不发 back-channel 通知，123 秒后该会话及其
Nextcloud 会话仍有效（LOGOUT-R-016 已按“记录真实结果”写入双向登出计划 §12）；门户在 IAM Cookie 丢失并原生重新
认证后的联合退出未完成（Nextcloud 携带属于已替换中央会话的 `id_token_hint` 时，LLNG 停在自身退出页不回跳），见门户
计划“2026-12-06 nans LLNG 承接验收”，可能影响 R-005“联合退出”结论，待确认。

清理：g1-r17c 删除 7 个测试账号，专属容器、卷与工作区为零；中途因驱动镜像标签检查（r16 写死）与 Docker Hub 拉取
EOF 中断的 g1-r17a/r17b，前者由驱动自身清理，后者只建了工作区两个子卷，已按记录路径逐一删除。r2 栈经驱动 `clean`
删除，备份目录内 4 个子卷按记录路径删除。两个 Go 模块代理已停止；任务 Docker/containerd 保留，供门户建号决定后的复测。
证据：nans `/srv/anas-release-test-nans-1113/archives/20261206-llng-release/`：`evidence-r2.tgz`
SHA-256 `3f017afe5d5db8fa00fa3a7e7b08aac2af38f19369d069359e0a664449e6f9c3`（r2 各轮，JSON 中口令与 API key 已替换），
`evidence-g1-r17.tgz` SHA-256 `27f5b307737e278e33330934fa75f3e0fce005ad29696f909e6edc84d9e4daca`（g1-r17a/b/c 结果、日志与驱动，不含私有配置）。

## 2026-12-06 晋升 release

M1a—M6 在本版范围内全部完成（范围决定见[发布状态与依赖验证计划](../../../../dev-docs/plans/release-validation.md)），`modules/llng/module.yml` 改为 `status: release`（revision 17），与 postgres 同批晋升。发布基线为 g1-r17c 实测镜像 `sha256:88f6455ae8b83457809593855d0365c457b7045abd2dbc0fea92872b7fb685fc` 对应的源码；该源码中 `DirectoryRevoke.pm`、`DirectoryWatch.pm`、`hook/iam.go` 与当前工作树逐字节一致。

## 2026-12-06 r18 退出确认修复与复验

起因：r17 下门户在 IAM Cookie 丢失、原生重新认证后的联合退出未完成（上节“另记”）：Nextcloud 携带属于已被替换的中央
会话的 `id_token_hint` 时，LLNG 停在自身退出确认页，不回跳应用。

修复（r18，`modules/llng` revision 18，镜像标签 `ghcr.io/anas-project/anas-llng:2.23.4-r18`）：
`0001-oidc-authorization-sid.patch` 中的退出确认规则 `_check_bypass_confirm` 改为只要求 `id_token_hint` 的 `sub` 与
当前会话用户一致即免确认，不再要求 hint 属于当前中央会话。同一用户重新认证后的应用退出可直接完成；其他用户的
hint 仍需确认。

基线：nans r2 栈（`/srv/llngrel-r2`，前缀 `anas_oidcm1203_`，域 `llngtest.invalid:18443`，amd64）。LLNG 镜像 ID
`sha256:e675a6f2e26151848aa1257430913c3b4bda1630f29a2ab635ca3be58e5c93fe`（T-010、bench2、prove；g1-r18a 在同一 Docker 上以同一源码重建出
`sha256:78f42c7f…` 并占用同一标签，`upgrade7` 及之后 r2 的 llng 容器使用后者）；部署 `20261206T151024Z-0ceee647`（LLNG r18），
之后 `20261206T160842Z-d824b73b`（门户恢复）、`20261206T161348Z-388f4edb`（Nextcloud r13，门户计划 T-010 根因二修复），
LLNG 镜像不变。

| 需求 ID | 运行（r18） | 结果 |
| --- | --- | --- |
| LLNG-READY-R-001 | r2 全新部署；T-008 `upgrade6`（失败，保留为决定依据）与 `upgrade7`（按 2026-12-07 决定的判据） | **通过（按已记录的不兼容变化）**：全新部署入口全部 200。`upgrade6` 在升级目录边 `llng-r9-r12`（旧镜像 `2.23.2-r9` `sha256:38268362…`）上，启动旧版、提升到 2.23.4、表内容保留、回滚恢复均通过，仅 Vikunja 应用身份断言失败：r9 签发 `sub`=用户名，r12 起为目录锚点（r15 起强制），应用新建第二个账号。2026-12-07 用户决定：r9→当前保留为支持的升级路径，作为不兼容变化记入变更记录，应用账号由管理员手工重新关联或合并（唯一已部署实例将手工处理）；测试身份断言改为“旧账号不被复用、出现新账号”，其他判据不变。`upgrade7`（新数据库与基线目录，Vikunja 先清空测试账号）1 项通过：旧版 2.23.2 建立应用身份（Vikunja 账号 3，subject `reluser`），提升到 2.23.4（`tables_preserved: true`，签名公钥一致，旧中央会话仍有效），升级后应用身份为新账号 4（subject 为锚点 `ecced99a-…`），候选恢复、旧基线保留 |
| LLNG-READY-R-003 | g1-r18a 矩阵（user_portal、oauth2_proxy+Adminer、MeshCentral、Immich，含原生 Perl 与契约项）；门户计划 T-010 `t010n` | 通过：g1-r18a（全新部署 `20261206T162547Z-57e5d7de`，同源码重建镜像 `sha256:78f42c7fb94ea23d7a8ca2c253665198a0aa1a45ec4c6f47a337ae5a7b94393e`）74 项全部通过：每个应用两会话加另一用户，IAM 退出只结束对应 `sid`（0.003—0.006 秒），应用发起退出结束应用与 IAM 会话；移组、停用、删除结束现有会话（MeshCentral/Immich ≤0.011 秒，门户约 0.11 秒，Adminer 网关约 6 秒），另一用户保持、新登录被拒、重新准入后可登录；契约项（两应用共用一个 IAM 会话、撤销一个应用保留另一个、旧撤权重试不误伤新授权、接收端中断后退出重试、无授权 CAEP 应用收到策略）通过；原生 Perl 8 个文件 190 项通过；日志无 JWT；7 个测试账号删除，专属容器、卷与工作区为零。user_portal 移组按“不适用、会话保留”记录（同 r17c）。T-010 `t010n` 10/10 通过（148 项），含 `portal-after-central-cookie-loss`（本修复场景） |
| LLNG-READY-R-009 | T-007 `bench2` | 通过：60/60 成功；中位 424.5 ms、p95 525.3 ms、最大 756.1 ms，4.28 次登录/秒；llng 空闲 181.9/183.8 MiB、负载 186.6/187.3 MiB（CPU 57.2%），dirwatch 约 76.5 MiB，swap 0。与 r17 量级一致，容量建议不变 |
| 原生 Perl | `prove`（r2 r18 镜像内）；g1-r18a | 通过：两次均为 8 个文件 190 项 |

沿用 r17c 结论（r18 只改退出确认规则，未触及相关代码路径）：R-002（目录事件游标与补发，`DirectoryWatch.pm`/`journal`
未改）、R-006（SAML）、R-008（密钥/凭据轮换与恢复）、R-010（管理员角色撤销，`PolicyRecipients.pm` 未改）。

证据：nans `/srv/anas-release-test-nans-1113/archives/20261206-llng-release/`：`evidence-t010n.tgz` SHA-256
`a65b294c7f2addfdfe17a9e7d54daf080296d862359029fb2ce5166f09907197`；`evidence-r18.tgz` SHA-256
`724d92fe31591469f7554a8e842278855556197504ccdee93881d09683dec580`（`upgrade6`/`upgrade7` 控制台、夹具输出与报告，`bench2` 与
`resources-llng-r18.json`，`prove` 输出，g1-r18a 结果 JSON SHA-256 `b8e4efe8…`；已核对不含测试账号口令与 JWT，不含 Playwright 跟踪）。

结论：r18 下 LLNG-READY-R-001（按 2026-12-07 不兼容变化判据）、R-003、R-009 通过，R-002、R-006、R-008、R-010 沿用 r17c；本版范围内无剩余阻塞项。

## 2026-12-07 r19 AD 改密表单修复与复验

来源：AUTHUX-R-005 补测（[登录入口计划](../../../../dev-docs/plans/archived/auth-entry-and-signout.md)）发现锁定（Bind `data 775`）且须改密的用户凭有效临时密码仍看到改密表单。
上游 `Auth/AD.pm` `authenticate` 在 Bind 失败时只显式拒绝 `52e`，其余错误只要 `pwdLastSet=0` 或到期标志即进入改密。
源码变更：新增补丁 `llng/patches/0002-ad-change-form-bind-codes.patch`（+8 行，只在 Bind 错误为 532/773 时进入改密/到期路径，其余失败按原错误拒绝）；
revision 18→19（module.yml、localization、compose、README、技术文档与变更记录）；升级目录边 `llng-r9-r12` 的 `to` 改为 `2.23.4-r19`，不另加 r18→r19 边。

镜像标识说明：r18 的 `e675a6f2…`、`78f42c7f…`、`b1e97315…` 及 r4 重建 `2c2faa0f…` 平台清单同为
`sha256:2d36c26076707238eb177de39cba85fd04285717cabc2038ac3192e2fde7f7c5`（配置与各层字节相同），镜像 ID 不同只因 BuildKit 构建证明清单（provenance）每次不同；r18 内容未变。

基线：nans r4 栈（`/srv/llngrel-r4`，前缀 `anas_oidcm1203_`，域 `llngtest.invalid:18443`，amd64，当前工作树源码），全新部署 `20261206T180335Z-9b4fe762`（r18），
重建 LLNG 部署 `20261206T181513Z-6760bb3a`；LLNG r19 镜像 ID `sha256:c39e01952a3728c12ceabb697946389b930d94049ba169bbc79147ec53f95887`，
平台清单 `sha256:63503c0d1ed7304dea40b5c9fffdfd5ba24edb394357be94e31950ae171ccf24`。

| 需求 ID | 用例 / 运行（r19） | 结果 |
| --- | --- | --- |
| LLNG-READY-R-001 | T-008 `upgrade8`（目录边 r9→r19） | 通过（按 2026-12-07 不兼容变化判据）：旧版 2.23.2-r9（`sha256:38268362…`）建立应用身份，提升到 r19 表内容保留、旧中央会话与签名公钥保留，Vikunja 身份按记录变为新账号（3→4），候选恢复、旧基线保留 |
| LLNG-READY-R-003（缩减复核） | 原生 Perl `prove`；AUTHUX-T-011 `authux-t011j`；LLNG-PWD-T-001 `pwd-t001` | 通过：8 文件 190 项；直接登录、门户回跳、Manager 权限边界、八语言与退出 37 项（报告 SHA-256 `3d6f2bf8…`，与 r18 相同）；改密开关新装与持久化。补丁只改认证失败分支，成功登录、会话、退出与撤权代码未变，故未重跑 g1 多应用矩阵（r18 g1-r18a 74 项沿用） |
| AUTHUX-R-005（跨主题） | AUTHUX-T-012 `authux-t012d`/`t012e` | 通过：锁定、停用、不存在为 PE5，目录不可达为 PE6，均无表单/会话/授权码/令牌；773/532 改密并回原 OIDC 请求 |

观察（非 r19 回归）：r4 上 dirwatch 健康检查失败，2 个撤权待办报 `client has no background logout capability`。起点 18:11 为 r18 上锁定/停用已有
Vikunja 会话的测试用户；Vikunja（developing）无后台退出，测试栈未设 `LLNG_BACKGROUND_LOGOUT_EXCEPTIONS=vikunja`，按设计保留待办并使健康失败。

证据：nans `/srv/anas-release-test-nans-1113/archives/20261206-llng-release/evidence-authux-r19.tgz`，SHA-256
`b86f39b0421db7272d5212cab75a823a5e0ad1dc3a2df2298edcda6653d6c733`（已核对不含测试口令与 JWT）。

结论：r19 下 LLNG-READY-R-001、R-003（缩减复核）通过，其余沿用 r18；无剩余阻塞项。

## 2026-12-17 mm2 ARM64 正式镜像复验

以 `c947780b` 的 LLNG r19 正式 Dockerfile 在 mm2 原生构建，镜像 ID
`sha256:ba123188a717c688de45b65e5af76762ea97e0a7f52624db66a4e05f4c9a7a38`。
LLNG-READY-T-009 原生 Perl 回归通过（UID 33 加载、8 文件共 190 项）。
配置输入脚本验证换行、空值、参数与输出不泄漏、持久化异常与错误帧拒绝，全部通过。
证据位于 mm2 `/home/ubuntu/anas-arm-1217.OtnMUxge/` 的 `llbuild.log`、
`native-perl.arm.log` 和 `configure-stdin.arm.log`。既有镜像的初验单独保留，不计作当前构建。
LLNG-READY-R-010 的完整 ARM64 消费者矩阵仍须单独结算。

mm2 的 LLNG-READY-R-001 新装与持久配置启动子项通过。第一次联合部署中运行
`server-llng-password-config-e2e.sh`，将两个开关设为旧值再同卷重启，两个值均自动恢复。
密码策略试验第一次遇到测试域默认关闭复杂度，第二次启用后旧脚本合并 AD 与 Passkey 表单，
返回 401（错误 9）。将脚本限定到密码表单后，在部署 `20261217T103902Z-6ee536d7`
验证最短长度、两次新密码不一致、Samba 拒绝弱密码、写回与新密码再次登录，全部通过。
证据为 `pwd1.log`、`policy1.exit`、`policy2.log`、`policy3.log`。未据此推断已覆盖
旧版升级、自然到期与 Passkey 全流程。

LLNG-READY-R-010 部分通过。九模块栈 `matrix4` 的原生配置、目录与账号检查通过。
覆盖 Nextcloud 与 MeshCentral 的直接授权、APP_all、嵌套、Admins、无组和禁用账号，
验证 Nextcloud 管理 API、目录标识、MeshCentral 管理权限及拒绝路径。首次脚本严格比对
JSON 数值 1，与 LLNG 实际序列化的字符串 "1" 不同，改为比较同一标志的文本值。
第二次运行中 PostgreSQL 要求显式认证，现从测试容器内部给 psql 传递既有口令。
第三次碰到 LLNG 故障测试后的重启窗口，在 LLNG 健康后完整重跑通过。
Forgejo 的 `forgejo2` 与 `dual1` 通过。其余消费者未在本轮联测，不能按完整矩阵放行。

## 2026-12-18 whlspad ARM64 续验

上轮九模块部署、重启、备份恢复与浏览器退出结果见根发布验证计划和双向登出计划
第 14 节。再次连接 199 时 SSH 超时，网关可达，无法确认设备电源或网络状态。
本轮仅完成本地准备，未新增实机通过项。

- LLNG-READY-R-001（T-008）旧版标签 `module/llng/2.23.2-r9` 指向
  `19f5581161fbb2e22f943330687983d2a778e035`，模块清单含 linux/arm64。
  待用独立数据验证升级后的配置、数据库、中央会话、公钥和已知应用身份变化。
- LLNG-READY-R-003、R-010（T-006）已在工作站进行 Playwright 用例发现，列出 5 项。
  恢复连接后先核对隔离引擎、测试域及数据挂载，再执行真实目录事件与新旧会话检查。
  尚未补测其余消费者、Passkey、门户、轮换、故障恢复与资源测量等 ARM64 范围。

### 2026-12-18 199 重连后的 ARM64 实测

设备 whlspad，隔离引擎 `anas-armtest17`，受限证据目录
`/home/whl/anas-arm199-1217/r18/`。复用上次恢复的九模块部署与 ARM64 Chromium，
LLNG 2.23.4-r19、Nextcloud 34.0.2-r13、PostgreSQL 18.4.0-r5、Samba DC 4.23.6-r13。
测试驱动在受限目录适配当前套接字、网络命名空间、域名、端口与前缀。

- R-001 / T-008 阻塞。r9 Dockerfile 引用的上游 2.23.2 清单为 amd64，原生构建
  报 exec format error。GHCR 正式 2.23.2-r9 镜像摘要
  `38268362a04375241854d47ddd3068b2bcfe18ee1f68f8a5e91d756a21224ba5`，
  配置 ID `55f69d6caade71501c0a55a7cb7f8de6599987aeed94584b40498f7e973e0ac9`。
  Docker 标记 arm64，但实际执行 /bin/sh 退出 255，导出的 shell 与 Perl 都是 x86-64
  ELF（arch.txt）。未用模拟执行代替原生升级。须解决旧基线可执行性再验表、会话、公钥及应用身份变化。
- R-003、010 / T-006 原用例 n1 通过 4/5。目录禁用的通知在 8.52 秒观测到清零，
  游标 23，重新启用后原 Cookie 失效，另一用户不受影响。详见根双向登出计划。
- R-007 / T-004 的 theme1 通过 4/4。en-US、zh-CN 各测 1280×900、390×844，
  核对主题偏好、系统配色切换、表单、Logo、Passkey 入口、无横向溢出与页面异常。
- R-009 / T-007 通过。首次命名空间切换后无法读取 cgroup，改为仅进入网络命名空间。
  bench2.json 记录版本 2.23.4-1、2 workers、8 核、起始负载 1.14/1.28/0.93，
  两容器均无显式 CPU 或内存上限。同机另有构建任务。单用户，预热 4 次，空闲采样 30 秒，
  并发 2，60/60 次授权码登录及 UserInfo 成功，主体一致，3.92 次/秒。
  中位 500.04 ms、P95 579.76 ms、最大 589.02 ms，直连 LLNG HTTP，不含代理/TLS/浏览器。

| 组件 | 空闲工作集中位数 MiB | 负载工作集中位数 MiB | 空闲 CPU（单核） | 负载 CPU（单核） |
| --- | ---: | ---: | ---: | ---: |
| LLNG | 185.14 | 186.49 | 0.196% | 70.355% |
| 目录事件消费者 | 84.34 | 84.09 | 1.001% | 0.251% |

以上为本机实测，不据此推算生产容量。

#### 199 独立工作区续验（2026-12-18）

以下使用同机 /data/anas-nc-upgrade18（at18_），按仓库用例适配测试域、合成账号、
网络和路径。门户、Vikunja、委派策略、MeshCentral 依次通过配置导入和 apply 加入，
最终部署 `20261217T182856Z-d3616d2d`。GHCR 拉取 Vikunja 未成功，按授权从源码
构建 2.8.0-r1，ARM64 镜像 ID `e40bd1f6169c0045d90cc8915f132e4d9ea1b7cfa860226b4aabffaf0d9138f7`。

- R-002、003、005 / T-001 分批通过。events 7/11，真实锁定、管理员撤权、停用、
  门户双向退出和 IAM 不可用时本地退出通过，后台通知 502 后重启消费者再重试成功。
  补齐第三个对照用户，journal 重跑 4/4，通过不完整尾行、轮转重复、留存缺口和损坏游标
  恢复，均验证受影响旧 Cookie 失效及对照会话保留。
  more 5/6，门户应用目录、近期认证、委派重置与解锁、范围及过期成员关系拒绝通过。
  以 Nextcloud 为组准入应用，直接和嵌套撤组均保留同一用户的 Vikunja 会话。
  停用用户后按既定例外记录 Vikunja 旧应用会话仍有效，中央和门户会话失效。
  自助资料首次因缺显示名返回 400，补齐后 profile2 立即改密触发域策略 409。
  仅测试域临时设最短密码期限 0 天，profile3 的 CSRF、旧版本、错误旧密码、改密、
  旧会话失效和新密码登录通过，已核对期限恢复为最短 1 天、最长 42 天。
- R-004、005 / T-002：pk1 使用 Chromium 虚拟认证器和实际 Nextcloud，验证主备登记、
  首因素、改名后身份、停用/锁定/账号到期拒绝、强制改密及密码到期准入、撤销和恢复。
  deletion 以 Vikunja 验证删除再建，pp 验证门户签名认证信息、强制改密、自然到期和近期认证。
  T-003 的 pub1 通过公开客户端 S256 PKCE、签名 auth_time、重新认证、降级和错误校验码拒绝。
- R-008 / T-005：key1、client1 通过签名密钥重叠、提升、提前退役负例、客户端密钥
  不匹配、替换及回滚。svc 通过独立 LDAPS 与 PostgreSQL SCRAM 账户轮换、旧凭据
  拒绝及恢复，未轮换共享账户。enroll、baseline、restored 与三份 receipt 记录摘要错误、
  已有目标及截断备份拒绝，保留原库和失败目标。空库恢复后四类会话表行数及内容摘要、
  签名公钥、原有主备 Passkey、门户身份和实际 Vikunja 账号 ID 一致。
- R-003、010 / T-006：按用户确认与 r13 五分钟签名 Cookie 设计一致，final 5/5。
  复制完整有效 Cookie 可再次获得 303，未恢复登录，未撤销新会话。风险及升级演练见
  [双向退出计划](../../../../dev-docs/plans/module-iam-bidirectional-logout.md)。
- R-001、002、003、010 / T-009：r19 原生 Perl 8 文件 190 项通过。
  R-006 / T-010、015：注册后首次取元数据 404，重试成功。sreport 记录 ARM64 Go
  接收端验签 8 项通过，含改名、直接及嵌套授权、APP_all、管理角色、拒绝、缺锚点与篡改；
  LLNG Hook 含启停 SAML 的角色属性测试通过。
- R-003、010 / T-011 至 014：Go 测试交叉编译后在 199 原生执行。首次工作目录缺相对
  文件，Node 缺 NODE_PATH。按脚本补齐后 oauth2_proxy 两包、MeshCentral Hook、
  退出保护 2 项、持久状态 6 项、验签及会话 8 项均通过。T-016 使用 MeshCentral 1.2.4-r9，
  首次缺对照锚点，从独立域读取后 mesh2 4/4。应用端和提供方退出分别用时 1.612 和
  1.608 秒，真实控制和中继连接断开，旧凭据拒绝，同用户独立连接和另一用户连接保留，
  测试组成员已还原。

T-008 仍阻塞，当前版本和 Vikunja 可运行不能证明历史版本可升级。以上不替代其他架构
及所有应用组合的验收。证据摘要见[发布验证计划](../../../../dev-docs/plans/release-validation.md)。

#### 2026-12-18 199 原生 ARM64 源码重建与升级复验

LLNG-READY-R-001 / T-008 在重建的 2.23.2-r9 → 当前 2.23.4-r19 路径通过。
上节阻塞仍适用于直接运行已发布的 r9 ARM64 镜像。该历史制品内含 x86-64
可执行文件，本次未替换标签、发布镜像或使用模拟器。

- 在 199 的隔离引擎核对标签 `module/llng/2.23.2-r9` 对应提交
  `6171f59dce6c20516eef04b8ecbe1e4243f564c0`。9 个源文件的 SHA-256 清单与
  本地标签一致。仅在临时构建目录改 Dockerfile，沿用 r19 固定的 Debian trixie-slim
  底座和原生依赖安装步骤，使用 LLNG 官方 2.23.2-1 的 8 个 all.deb，未套用 r19 补丁。
  包内文件校验清单逐份与 GHCR r9 的 dpkg 清单相同，上游启动脚本逐字节一致。
  r9 模块启动脚本、配置和 SQL 等 8 个输入未改。未从头编译上游 Perl 包。
- 测试镜像 `anas-armtest17/llng:2.23.2-r9-src`，ID
  `307f43f6e185152c57f5525adf58dab3f437694beb8710494c0c130a342ae311`。
  dpkg 架构 arm64，实际 Perl 为 aarch64-linux-gnu-thread-multi，Portal 为 2.23.2。
  r19 ID `d9e02b63c239988c767bf4c7f7e110797e47dd5a6bdc2acb2f150633e4cc6ebf`。
- 复用 at18_ 的 Vikunja 和 Samba，使用专用合成账号、独立配置目录及新数据库。
  首轮 u1 在旧版配置标记出现后立即登录，JWKS（公开验签密钥列表）为空，
  Vikunja 验签失败返回 500。保留失败证据并恢复候选。第二轮 u2 在另一空库
  先等待 JWKS 非空，10:19:06 响应 11 字节，10:19:08 为 1428 字节。
  仅调整现场测试驱动的就绪检查，未修改产品。旧版启动初期仍可能短暂无法验签。
- u2 实际浏览器用例 1/1，51.9 秒。升级沿用同一配置目录和数据库，启动前后
  sessions、psessions、oidcsessions、samlsessions 行数分别为 1、1、1、0，
  四表内容摘要一致。SAML 表为空，未验证非空 SAML 会话迁移。公开签名密钥一致，
  按用例重放旧中央 Cookie 未出现登录表单。重新登录后从 Vikunja API 和数据库
  交叉核对，旧账号 5 的 subject 为用户名，新账号 6 为目录锚点，符合已确认的
  不兼容变化。旧应用数据仍需管理员手工关联或合并。
- 负例复用 u2 库被拒绝，前后四表清单一致。旧配置已留存，原 LLNG 和目录消费者
  恢复 healthy 后按计划停栈。受限证据在 199 的 `/home/whl/anas-arm199-1217/r19/`，
  其中 u2/result.json 的 SHA-256 为
  `10e30a3d0e4eda0bca4e825b0c68614b6b6e8354ce2490620bbd1edb2c4dcfba`。
