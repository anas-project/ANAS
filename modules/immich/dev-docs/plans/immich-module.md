---
doc_type: plan
status: implementing
created: 2026-10-03
updated: 2026-12-02
---

# Immich Module 实施计划

> 当前发布范围（2026-11-02 用户确认）：先完成手机以外的全部既定验收，通过即可发布。真实手机上传、后台备份和移动会话退出/撤权后置，不阻塞本轮 release，也不声明已通过；以下旧轮次的手机阻塞记录保留为历史。2026-11-14 nans 已通过当前冻结候选的完整 amd64 组合、双角色网页及 ARM64 配置运行；共享 Casdoor 目录故障投递重试也已补验通过。正式发布制品及共享门禁继续收口，尚未发布。

> 2026-10-10 历史范围：Authentik 已按用户要求从仓库移除；保留历史版本/证据，当前新部署选择 Casdoor。更新后的 PG r5 / Immich r2 / Casdoor r12 harness 只有本机验证，尚未实机重跑，不能继承下文不同制品的通过结论。


当前核查（2026-10-19）：用户的旧 Immich 网页会话在门户退出后刷新仍返回认证 API 200；正常网页、较早授权与新 IAM 会话必须补测。历史有效 Logout Token/接收端检查仍保留，但不代表退出通知覆盖全部既有会话。新增仓库 T-010 及逐来源结果见[门户计划 §20](../../../user_portal/dev-docs/plans/archived/user-portal.md#20-2026-10-19-e2e-覆盖核查分类范围调整与旧会话反例)。本轮 finance 的 admin 已有系统生成邮箱，不能再把该主机缺邮箱当作当前阻塞；新域初始化按目录主邮箱计划验收。真实移动端与跨主题完整矩阵继续待验，M2/M3 不标完成。

验收依据是[需求矩阵](../requirements/immich-module.md)，实现见[技术文档](../../docs/technical.md)。
固定 Immich 3.2.4、PG 18.4/pgvector 0.8.2、Valkey 9.1.1；版本变化须重审补丁锚点和上游行为。
公共扩展三阶段计划中的主机维护/恢复验收与本计划共用证据，不重复定义要求。

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M1：Module、配置与入口保护 | R-006、R-013—R-014 | 已完成 |
| M2：原生 OIDC、唯一绑定与退出 | R-001—R-005、R-008—R-009 | 已完成（当前冻结候选、用户确认的非手机业务范围） |
| M3：媒体、撤权、队列与 ANAS 恢复 | R-007、R-010—R-012 | 已完成（当前冻结候选、非手机范围；共享Provider故障重试已补验） |
| M4：正式制品及共享发布门禁 | 复用通用模块发布清单及根UPGRADE要求，不新增业务标准 | 实施中；保持developing，未推送Registry |

## 检查表

- [x] 共享普通 PG Resource、专属 Valkey、显式 ML/并发、媒体 data 路径、双语文档和生成输入。
- [x] 原生 autoRegister/roleClaim 与 anchor sub；无本地初始管理员。
- [x] 固定版本限制本地建号、密码写入和 link/unlink；唯一 oauthId、软删绑定与 jti 重放保护。
- [x] Authentik 2026.5.6-r15 的 canonical sub 与受信 Admins role；协商 CAEP 能力，缺少能力的 Provider 明确拒绝。
- [x] 本机真实普通 PG、签名 IdP 与 HTTP：首普通拒绝、首管理员/普通、同 sub 改邮箱、冲突与并发建号。
- [x] 本机 Cookie/Bearer、sid-less backchannel、错误 token、并发重放与重启后重放；真实user锁等待后短exp拒绝，jti不消费且旧session保留。
- [x] Authentik 原生 LDAP 同步/删除/准入丧失及 Admins 降权向现有持久 Task 入队；保持原事件时间重试。
- [x] Immich 持久撤权界线、会话/API key/分享撤销、旧回调拒绝、凭据创建并发锁和服务端 WebSocket 断连。
- [x] PNG/H.264 原件 hash、缩略图、相册、重启；真实 Valkey AOF 队列恢复和 4MiB tmpfs ENOSPC 反例。
- [x] ANAS CLI 全 workspace 验收脚本：真实0.8.1→0.8.2、停写事件、维护失败/进程中断与冻结候选重试、匹配snapshot/backup恢复、新装/repeat/restart/目录撤权及邮箱/冲突/并发/软删驱动，严格隔离检查。
- [x] 真实 Samba/Authentik grant、首管理员/普通、冲突/并发/软删、停用/删除/准入和管理员组丧失功能场景（分轮证据）。
- [x] 不手工触发同步的自动 journal/subscriber/native Task 到应用撤权路径及300秒主机验收时限（r18：71.206秒）。
- [x] 真实双角色浏览器照片/视频上传、相册、普通及 IAM 退出；原生真实连接终止单独通过。
- [ ] 真实移动端上传、后台备份和移动会话退出/撤权（用户明确后置，不阻塞本轮发布）。
- [x] Linux/Btrfs 主机重复 apply、重启、扩展维护/失败与SIGKILL冻结重试、匹配全 workspace 恢复；核对其他共享 PG Consumer。

- [x] Casdoor r11 正式固定 Dockerfile 构建及候选二进制一致；真实原生首管理员/普通用户、权限入口与五项自动撤权。
- [x] Casdoor 固定组合完整新装复跑、0.8.1→0.8.2、维护失败/SIGKILL 和全 workspace 恢复（9fc699c 基线 b12 与 aa1944a 基线 b13 均为 17 组通过）。
- [x] Casdoor 原生桌面浏览器管理员和普通用户验收（第五轮通过）；手机条件明确缺失，移动端要求保留。

## 已执行证据

Linux 非 root 隔离复制树中的 Runner、PostgreSQL/Immich/Authentik/LLNG/Casdoor Hook 全相关包
`go test -count=1` 与 `go vet ./...` 通过。固定补丁测试和镜像内原生编译方法验证通过；
这些方法验证包含仓储替身，不能代替真实 IAM。

`modules/immich/tests/container-e2e.sh` 使用新命名网络/卷与真实普通 PG，签名测试 IdP 驱动原生 OAuth callback。
最新已记录完整通过 run `f0961da23d`（镜像 ID 见 JSON）：身份、绑定、媒体、AOF、ENOSPC 和退出均通过。
原生 8 路首次 callback 的重复 oauthId、sid-less logout 重放、新增 asset 回滚顺序、仅通知客户端未断开
WebSocket 均有修复前失败对照，见[实施核对记录](#执行记录归并)。

目录事件本机验证：旧 session/key/share（包含等待事件期间按旧 grant 创建的凭据）失效，旧的首次/已存在用户
callback 被拒绝；新 grant 保持同内部 id。按原事件时间重试不会误撤新凭据，另一用户与媒体保留。
服务端断开旧 session/key 的 WebSocket，无需客户端配合。普通退出保留独立 API key/分享，并使父/子/孙委派会话 HTTP401、对应 WS 全部断开，其他用户保留。
独立普通 PG 子进程争锁测试覆盖 JIT/session/delegated/key/share/rotate 的事务并发窗口，包括旧管理员回调角色保护和同ID轮换认证版本核对。

Valkey 使用真实写入健康检查；满盘退出 1 且 Docker unhealthy。暂停的 metadataExtraction job 在 AOF 重启后
保持原 ID，由原生 bootstrap 恢复处理。满盘上传 500 不留下新 asset，恢复后可重新上传并生成缩略图；
无法入队清理的未引用临时文件可能残留，不宣称已实现垃圾回收。

Authentik 固定源码方法和持久 Task/事务边界已测试，包括 canonical sub、无 AccessToken 的目录撤权、
partial sync、原时间重试、受信 Admins 角色丧失与 HTTP 非成功响应重试；真实管理员/普通用户浏览器链已通过；原生 LDAP 停用、准入丧失、删除和旧事件重试已通过，logout-first和管理员降权仍在接续。

`test-env/scripts/server-immich-workspace-e2e.sh` 调用本次源码构建的真实 ANAS CLI；
要求专用 Linux/Btrfs、新 workspace、指定 network namespace 和空隔离 Docker daemon。
harness 定向测试和实际Hook编译通过；测试副本来自受管SCRAM Provider与审定0.8.1源码，不是历史发行版本，也没有修改SQL extversion模拟升级。实际生成的旧PG镜像构建、ordinary TCP/HNSW/错口令/preload检查通过，固定Immich编译版本范围确实支持0.8.1。主机前置检查按设计退出 2且workspace_mutated:false；不是ANAS主机e2e通过记录。

收尾审计补齐真实 LDAP 邮箱变更/身份冲突、独立授权码并发 callback、原生 HTTP 软删除驱动，
以及维护后真实 SIGKILL/同冻结候选重试。CLI 非零或超时先保留0600阶段输出，失败清理前保留有限生命周期状态。
实际当前源码 `anas init/plan` 本机检查列出两个共享消费者和完整停启范围，config/Secret未改变；
没有执行本机 apply/start，也不把这项计划输出核对算作真实维护验收。对应定向测试进入既有 CI，
不在 CI 连接 Docker daemon、真实 IAM 或远程目标。主机扩展维护、失败恢复、SIGKILL和冻结重试现已通过，见后续主机记录；客户端验收仍待接续，M2/M3状态不变。

## e2e 执行记录

| 需求 ID | 场景/脚本 | 环境 | 日期 | 结果 | 尚待验收 |
| --- | --- | --- | --- | --- | --- |
| IMMI-R-001 | container-e2e.sh；server-immich-workspace-e2e.sh | arm64 本机；finance 专用 Linux/Btrfs/真实 AD+Authentik | 2026-10-03 | 本机及主机对应身份场景通过（c8e14a68） | 完整 workspace suite 仍待通过 |
| IMMI-R-002 | container-e2e.sh；server-immich-workspace-e2e.sh | arm64 本机；finance 专用 Linux/Btrfs/真实 AD+Authentik | 2026-10-03 | 本机及主机对应身份场景通过（c8e14a68） | 完整 workspace suite 仍待通过 |
| IMMI-R-003 | container-e2e.sh；server-immich-workspace-e2e.sh | arm64 本机；finance 专用 Linux/Btrfs/真实 AD+Authentik | 2026-10-03 | 本机及主机对应身份场景通过（c8e14a68） | 完整 workspace suite 仍待通过 |
| IMMI-R-004 | container-e2e.sh；verify_entry_restrictions | arm64本机；finance真实ANAS/普通PG/OIDC角色 | 2026-10-03 | 8个真实HTTP入口拒绝、无未绑定账号/密码写入/身份角色改变通过 | 无；固定补丁锚点反例已通过 |
| IMMI-R-005 | container-e2e.sh；server-immich-workspace-e2e.sh | arm64 本机；finance 专用 Linux/Btrfs/真实 AD+Authentik | 2026-10-03 | 本机及主机对应身份场景通过（c8e14a68） | 完整 workspace suite 仍待通过 |
| IMMI-R-007 | container-e2e.sh；主机workspace照片/视频hash、缩略图、相册 | 本机；finance真实ANAS/AD/Authentik | 2026-10-03 | 本机及主机API/媒体通过 | 真实浏览器已通过；移动端上传/后台备份 |
| IMMI-R-008 | 同上，普通/单次/并发/重放/重启退出；真实浏览器 | 本机；finance原生IAM/浏览器 | 2026-10-03 | 本机及真实浏览器两方向退出通过 | 手机 |
| IMMI-R-009 | 同上，普通/单次/并发/重放/重启退出；真实浏览器 | 本机；finance原生IAM/浏览器 | 2026-10-03 | 本机及真实浏览器两方向退出通过 | 手机 |
| IMMI-R-010 | 同上，目录事件接收、凭据事务竞态与 WS；原生LDAP/Task/签名HTTP | 本机；finance真实IAM | 2026-10-03 | 五种功能场景和恢复准入后旧事件重试通过 |自动事件路径71.206秒通过；容量/故障传播保证不在本次结论 |
| IMMI-R-011 | container-e2e.sh restart/AOF/ENOSPC；主机workspace repeat/restart | 本机；finance真实ANAS | 2026-10-03 | 本机队列/满盘及主机repeat/restart通过 | 完整suite后续场景 |
| IMMI-R-012 | server-immich-workspace-e2e.sh；c8e14a69接续r5 | finance专用 Linux/Btrfs/隔离 daemon | 2026-10-03 | 真实全workspace backup/restore及业务核对通过 | 公共扩展维护失败/中断与匹配旧/新恢复已通过；浏览器/手机另验 |

## 阻塞和未交付

- 真实 Android/iOS 客户端的照片/视频上传、后台备份、退出与目录撤权会话仍缺验收条件。桌面浏览器与服务器 API 的通过结果不替代此项，M2/M3保持实施中、Module保持 developing。
- 内部测试CA的浏览器夹具未通过ServiceWorker/PWA注册；未声明PWA安装/离线可用，也没有整机容量测试或4GB支持结论。
- 新装、重复apply、重启、原生身份、扩展维护/失败/SIGKILL精确重试、匹配旧/新及当前CA组合全workspace恢复、两角色浏览器和五种目录功能均有真实主机分轮通过证据。自动事件不手工同步时71.206秒完成旧四类凭据撤销，满足本次健康固定组合300秒验收上限；不声明故障/容量普遍保证。
- 最新 master aa1944a 的 b13 单轮全新安装完整 suite 已通过，17 组检查及恢复后五种自动撤权均通过。历史失败报告仍保留，不能将历史进行中记录作为当前结论。
- 历史接入阻塞：finance 管理员曾因缺少 mail，原生 OAuth 回调 HTTP400（OAuth profile does not have an email address），当时应用为零用户。2026-10-19 已确认系统生成邮箱和 admin 应用用户存在，此项不再作为当前阻塞；不据此推断当前制品的媒体或移动端验收已完成。
- 最新 Linux/Btrfs 完整 Runner 包通过（120.683秒），相关 Hook/helper、补丁及文档门禁通过。本地 macOS 完整 Runner 仍受 rsync/Linux 文件系统条件限制而失败；未执行最新全仓库 go test ./...，不得声称全仓库 Go 测试通过。
- 本轮按用户授权临时暂停限定的 28 个 finance/旧测试容器，测试后全部按原 ID/镜像恢复健康（restored=true、restore_errors=[]）。随后正式 apply 更新 finance，现有 16 个常驻服务健康，目录初始化任务正常退出 0。隔离工作区、备份、报告和任务代理仍保留；未操作无关部署，未提交或推送。

## 补充证据（按轮次）

主机浏览器补充：c8e14a69 browser-r4两角色passed（管理员111124ms、普通108090ms）。真实OIDC、PNG/H.264上传、原件hash/缩略图、相册创建改名、RP退出和IAM主动退出、旧Bearer/Cookie401及再次IAM认证通过。失败r1/r2/r3均保留；仍缺真实手机/后台备份，不能将R-007/R-009完整放行。原生目录r14停用/准入丧失/删除和旧事件重试通过，r16当前HTTP CA镜像恢复也通过；退出后撤权与管理员降权接续中。


最新r14：原生disable/remove-app-group/delete及重新准入后旧事件重试均通过；logout-first响应解析TypeError导致该轮failed并清理成功。r15先刷新当前受管HTTP CA镜像的全workspace一致备份恢复，再补验logout-first和管理员降权；默认suite五场景不变，分轮证据不作为单轮新装全通过。Linux驱动当前42/42零skip，真实手机和PWA未放行。


r17接续passed：原生空302正确处理且IAM cookie/AccessToken实际失效，logout-first随后撤独立key/share；管理员失去Admins但保留APP准入后，同身份新OIDC普通用户与新凭据有效、旧凭据不复活。五种原生目录功能按分轮证据全部通过，媒体和绑定保持。自动事件触发和传播时限另由r18验证：仅准备阶段手工同步，测试成员移除后禁止手动sync；300秒验收上限不表示4GB或普遍容量SLA。手机/后台备份仍缺，M2/M3继续实施中。


r18自动事件传播passed：不手工sync，匹配新事件seq99与持久cursor99、原生LDAP/签名任务DONE、接收端已验签截止及HTTP旧四类凭据401，71.206秒达到本次300秒主机验收上限；无关用户、媒体/hash/绑定和基础恢复状态保留。健康固定组合的该时限不是4GB、整机容量或故障保证。手机仍未验收、PWA测试CA限制未放行，M2/M3维持实施中；原生Task耗尽后仍经现有任务入口处理。


## 2026-10-07：合入线上 master 与 Casdoor 接续

- 已合入 `origin/master` `9fc699c`（原基线 `fd734b8`，9 个提交），保留原已跟踪/未跟踪工作及 stash 备份；冲突逐项合并，生成文件重新生成。
- 复用 master 的 Casdoor r10 canonical subject、原生 refresh/UserInfo 与持久定向会话撤权；r11 增加可选受信 `anasRole` 映射和协商 CAEP 策略事件，无新服务或调度器。
- Casdoor 的新增真实 OIDC/媒体/目录撤权/恢复验收进行中，尚不算已通过。
- 用户确认目前没有真实手机验收条件。IMMI-R-007、R-008、R-009 的手机要求没有删除或以 API 测试替代；Module 在满足这些强制项前保持 `developing`。
- 本机完整 Runner 测试失败，包括 macOS rsync 不支持 `-A`；最新 Linux 验证与新组合门禁需继续执行，旧基线失败不能替代新检查。

- 最新 Linux Runner 全包通过（10.026 秒）；Hook/helper、固定源码七项补丁测试、文档生成与构建通过。新 Casdoor 主机测试等待三份源码同步授权，不能计为通过。

- 三份新增/修改源码获准并上传；固定镜像成功后自动启动隔离主机验收。共享驱动两处停写断言已本地改为实际 Provider，第四份脚本同步另需明确授权。

- 第四份共享脚本获准并上传，候选镜像 `f606c9081978` 构建成功；补齐公开 pgvector 升级夹具后，在 finance 的新隔离 workspace `c8e14b08` 开始主机新装验收。正式 BuildKit 配方与应用验收尚未计为通过。

- 实机确认 Casdoor dirwatch 403 来自内部服务请求误走构建代理；helper 已改为直接连接，真实 HTTP 回归通过。候选 `00b78c312d45` 在新 workspace `c8e14b09` 开始完整重跑；前一续跑在原生授权码阶段失败，尚未计 OIDC/上传通过。

- 2026-10-07：Casdoor 隔离新装 `c8e14b09` 服务与目录同步健康；首次登录
  因 CAEP 标记误用原生登录 tags 被拒绝。已修正为受管 Application 布尔字段，
  正在重建和复验；OIDC、上传与完整恢复尚不能据此标为通过。

- 2026-10-07：固定源最小补丁的 Go 模块校验与测试镜像编译完成；新的空工作区
  `c8e14b10` 初始化成功，继续验证登录、原生权限入口、上传、升级与一致恢复。
  镜像使用临时同版本缓存层配方，正式构建配方验收仍单列未完成。

- 2026-10-07：实际回调发现 Casdoor 自定义 token 的空 nonce 不符合严格客户端
  检查；最小固定源修复后，普通用户首次建号拒绝、空库保持为空、可信目录
  管理员原生建号均在主机通过。继续完整新工作区验证，不能将诊断计作完整
  release 或手机客户端验收。

- 2026-10-07：`c8e14b11` 全新 apply 和原生管理员/普通用户建号、Casdoor
  普通 profile 权限、Immich 八项入口限制实机通过。完整套件因并发回调
  “全部成功”断言失败，保留原报告；按 IMMI-R-005 记录竞争状态、验证一个
  有效绑定后，在 `continuation-r1` 继续身份、上传、撤权及恢复。
  续测不计新装完整验收；正式 Dockerfile 构建同步执行，仍待结果。

- 2026-10-07：`continuation-r2` 实机照片/H.264 上传、缩略图/相册、应用角色
  扩展与 HNSW、重复 apply、重启通过；五项 Casdoor 自动目录撤权均使旧
  bearer/cookie/API key/share 401，管理员降权后同内部 id 以普通角色重登。
  仍是保留工作区续测，软删除重登上游返回 500；完整新装复跑、扩展升级、
  一致恢复、正式构建与手机验收仍待完成。证据见同日 master 整合评审。

- 2026-10-07：正式 Casdoor Dockerfile 串行构建通过，server/helper 摘要与
  实机候选一致，临时公开 Go 缓存服务已停止。`recovery-continuation-r3`
  继续常规 apply 的扩展升级和完整恢复；历史新装失败报告仍保留。

- 2026-10-07：`recovery-continuation-r8` 在正确隔离网络中完成真实 vector
  0.8.1→0.8.2 协调升级，验证全工作区停写、旧实际镜像恢复点、消费者
  启动前维护、普通角色权限与扩展/preload、HNSW、原件/相册和共享数据。
  直接回退被拒绝。完整备份恢复、维护失败/SIGKILL、修正后完整新装、
  Casdoor 网页及手机客户端验收仍未完成，M2/M3 和 developing 状态不变。
  恢复后目录入口改为 Casdoor 原生五种自动撤权检查；本机运行 43 项
  （41 项通过、2 项 Linux 条件跳过），不替代实机结果。证据见同日整合评审。

- 2026-10-07：r8 一致工作区备份 create/verify 及内容/镜像归档核对通过。
  重启后应用 unhealthy、实际 ping 404；主机 memory/I/O PSI some avg10
  约 95%/97%。为减少共享主机争用，中断本任务 runner 并确认隔离容器
  全部停止，工作区和备份保留。报告仍 failed，完整恢复未执行；已询问
  更空闲 Linux/Btrfs 或更多内存条件，生产部署仍未改变。

## 2026-10-08：暂停负载后的全新 Casdoor 实机验收

- 用户授权临时暂停 finance 任务并测试后恢复。原运行 28 个容器的 ID、镜像、健康状态和 socket 保存在远端私有恢复清单；仅临时停止 ANAS 两套任务，保留网络服务。
- 全新工作区 `c8e14b12` 的服务器完整套件退出 0、status=passed，17 组检查通过；不是 b11 接续结果。新装、原生首管理员/普通用户、角色与入口限制、邮箱/冲突/四独立并发/软删、PNG/H.264、repeat/restart、实际普通角色/扩展/preload/HNSW、五项自动撤权通过。
- 真实 vector 0.8.1→0.8.2 受控维护及旧实际镜像恢复点、当前完整 workspace 备份恢复、维护后失败的四项屏障与旧/新匹配恢复通过。SIGKILL exit=-9，精确冻结候选重试保留原 Hook/manifest/恢复点，屏障清除及正常 start 通过；重试后匹配新备份恢复也通过。
- 恢复后重新跑五项 Casdoor 自动撤权：disable 64.350s、remove-app-group 66.825s、delete 67.395s、logout-first 59.172s、admin-role-loss 69.028s，旧四类凭据 401，绑定/媒体保留及无关用户可用。
- 套件清理确认隔离容器停止、工作区与历史证据保留。维护清单 restored=true、errors=[]，原 28 个容器 ID/镜像不变并恢复健康。Casdoor 浏览器待验，恢复账号原生准入负例已确认现有密码有效、回调拒绝且不新增账号（第二维护窗口）；手机条件仍缺失，M2/M3 与 Module developing 不变。详见[本轮实机记录](#执行记录归并)。

- 浏览器第二维护窗口：修正独立网络命名空间下的测试域名地址（ANAS_TEST_HOST_ADDRESS），管理员流程到达 Casdoor，但原生表单尚未出现，上传未开始。保留失败记录；原 28 个容器按原 ID/镜像恢复健康，无恢复错误。第三轮继续采集原生匿名页面，不能将尚未完成的 Casdoor 浏览器验收计为通过。

- 第五维护窗口 Casdoor 两角色网页 passed：管理员 38.385s、普通 36.804s，原生 OIDC/引导/PNG 与 H.264 上传、hash/缩略图、相册和双向登出/旧凭据 401/重登录均通过。原生恢复管理员准入负例通过；原 28 个容器恢复健康且 ID/镜像不变。固定 v3.2.4 更新提示仅用原生 Acknowledge 关闭，未升级；仍不计手机、PWA 或容量验收，状态保持 developing。生产公开候选保留 Nextcloud r10、Samba r12，生产部署接续中。

## 执行记录归并

依照最新 AGENTS.md，验收结论归入配套计划。以下历史记录保留原测试基线与失败；较晚的代码合并不自动继承实机通过结论。原始日志、截图禁用策略、执行 JSON、备份及重试均保留在 finance 私有测试路径，未放入 Git。

### 2026-10-03 早期实施与验证基线


> 2026-10-03；HEAD `fd734b83` 加初始与本任务未提交工作树。
> 已实施代码；finance专用主机新装/重复apply/重启、真实AD/Authentik身份与扩展升级通过。
> 原生PG、整体backup restore、维护失败两方向恢复与真实SIGKILL/冻结重试通过；原生目录五种功能场景分轮通过。
> 真实管理员/普通用户浏览器验收通过；原生目录五种功能、自动事件传播与当前CA镜像恢复通过，真实移动端尚缺，不能发布放行。
> 无提交或推送，未操作无关部署；初始差异保存在 `/private/tmp/anas-immich-initial.diff`。

## 当前验收状态

以下为当前结论；后面的分轮记录保留当时结果，不能把早期“待验收”当作最新状态。

| 项目 | 当前结果 |
| --- | --- |
| 新装、重复 apply、重启、原生管理员/普通用户、身份冲突与并发 | 主机对应场景通过；失败分轮报告保留，没有单轮完整新装 suite 通过记录 |
| 8条建号、密码及身份绑定入口 | 真实 OIDC 角色请求拒绝，身份与角色不变，无未绑定账号，通过 |
| 管理员和普通用户浏览器 | 原生登录、照片/视频、hash、缩略图、相册、RP/IAM 两方向登出通过 |
| PostgreSQL 扩展生命周期 | 普通角色 SCRAM、实际升级、停写、维护失败、匹配旧/新恢复、SIGKILL和精确冻结重试通过 |
| 原生目录撤权 | 停用、移出应用组、删除和恢复准入后旧事件重试保护通过；r14/r17五种功能场景分轮通过；r18无手工同步自动传播71.206秒，300秒主机验收上限通过 |
| 当前 Authentik CA 修正组合恢复 | r16当前CA组合匹配备份恢复及数据、配置、Secret、精确images核对通过；分轮失败报告保留 |
| 手机、PWA、容量 | 手机上传/后台备份未验；内部测试 CA 的 Service Worker 失败未解决；未声明4GB支持 |
| 最新仓库门禁 | Linux驱动42/42零skip、需求646项覆盖、状态索引、文档构建与diff格式检查通过；全Go测试仍有干净HEAD复现的基线失败 |

## 实施范围

按 AGENTS、需求/计划索引、两份设计、矩阵/计划、Module 规范与
[前次评审修正结论](../../../../dev-docs/reviews/2026-10-02-immich-integration-plan-review.md) §6 实施。
[公共扩展计划](../../../../dev-docs/plans/archived/relational-database-extensions.md) 和
[Immich 私有计划](#执行记录归并)采用同一证据；公共扩展M1/M2/M3完成并归档，Immich M1完成、M2/M3实施中。

| 落点 | 已实现行为 |
| --- | --- |
| relational_database Contract / Runner | 仅增加可选 postgres.extensions 名称列表；严格校验并在生成 Secret 前拒绝非法请求，投影既有 Resource env |
| PostgreSQL Provider | PG18.4/pgvector0.8.2/cube1.5/earthdistance1.2；Provider 管理依赖/版本/preload/初始化升级，应用普通角色 TCP 实测 |
| trust 认证修复 | 新装 SCRAM；旧 trust 在 TCP 关闭和私有 socket 中修复管理员口令/HBA，再开放正式服务；未赋应用超级用户或角色成员 |
| 扩展维护 | 列出并停止全部共享消费者，必需 ANAS Btrfs 恢复点及镜像归档验证通过后授权维护；inspect 只读，未知来源写前拒绝 |
| 失败与恢复 | 既有 deployment/backup 生命周期持久保护，失败拒绝旧镜像打开变化或未知数据；同一冻结候选有条件重试，匹配恢复才解除保护 |
| PG 暂停补偿 / 历史重加 | 补偿启动 PG 后执行 readonly after_start，再启动消费者；历史数据重加普通 Apply 在 up/ensure 前拒绝 |
| Immich Module | 共享 PG、专属 Valkey、OIDC-only、原生首管理员/普通建号、显式 ML/并发、data/immich/media、无应用备份调度器 |
| 固定身份保护 | 最小固定源码入口 guard、oauthId 唯一约束、持久 jti、旧 grant 撤权界线及创建事务锁；内部 user.id/媒体路径不改为 anchor |
| Authentik r15 / 中立 IAM 字段 | canonical sub 与受信 roleClaim；协商 OIDC_CAEP_EVENTS，复用 LDAP 同步和 PostgreSQL Task 发送准入/角色丧失事件 |
| 目录撤权与实时连接 | 旧 grant 的 session/key/share 失效，延迟旧 callback 与并发创建拒绝；服务端断开对应 WS，原时间重试保留新授权 |
| 队列故障 | Valkey 写健康检查；AOF 原任务恢复；满盘上传回滚新 asset，健康后可重试 |

没有旧 Contract/lock 转换、多版本适配、版本求解器、扩展目录协议、新请求 ABI、独立维护状态机、
身份框架、迁移器或调度服务。复用 Resource/Compose/Secret/plan/apply/锁/原生 migration 与 ANAS 备份，
没有新增项目 Go/npm 依赖。LLNG 可映射管理员角色但缺少本版所需策略通知能力，Casdoor 缺少所需角色来源；
当前 Immich 组合只允许具备全部能力的 Authentik r15，不按上游支持推断已验收。

## 固定组合与实测补丁

固定 Immich3.2.4/ML、Valkey9.1.1 和 PG18.4/pgvector0.8.2 的摘要或源码校验；preload 明确为空。
PG 源 revision 遵循发布工具，本机临时 tag `anas-immich-test/anas-postgres:18.4.0-r5` 不作为发布版本。
PG 与 Immich 保持 developing。Authentik 固定2026.5.6 多架构 index，并升到 r15 包含安全补丁。

空库首普通用户拒绝、首管理员使用原生 autoRegister/roleClaim。
`anasIdentityAnchor = OIDC sub = user.oauthId`，保留上游内部 UUID，storageLabel 为空。
固定编译文件精确锚点变化/缺失/重复或重复应用均构建失败。

| 已复现缺陷 | 修复与证据 |
| --- | --- |
| 同 sub 的8路 callback 建立8条 oauthId（run39a8c685a6） | 原生 migration 锁内、监听前唯一约束；并发和软删保护通过 |
| sid-less logout 重放撤掉新 session（runaae1be3c35） | jti 消费与删除同事务；数据库年龄[-5,126)秒及可选exp重检，5分钟保留，8路仅1次成功，跨重启重放拒绝 |
| 500上传仍新增asset（runa04fe5fdb6） | 将既有新增asset回滚提前至清理任务入队；修复后满盘无新asset、健康重试成功 |
| HTTP session401但WS仍连接（run3ba8fd38a2） | 凭据房间加入后再认证，撤销时服务端精确断连；不依赖客户端logout消息 |
| 延迟old admin callback返回403却把fresh普通用户isAdmin设true（run875f2c4d1a） | callback角色写入使用同anchor/user锁与已验签grant截止，真实普通PG编译方法/争锁及整体HTTP通过 |
| 同ID API key轮换后旧认证请求借用新iat | 内部不可枚举Symbol保留认证hash，锁内核对版本；最终镜像真实普通PG12组运行断言与子进程旧来源拒绝、新来源有效 |
| 同ID轮换旧secret HTTP401但WS仍在房间（runeb55aa16e0） | 返回新secret前按canonical UUID断开旧凭据房间，固定原生方法及真实HTTP/WS通过 |
| 短exp退出token等待真实user锁10秒后仍200（run8af18f6c80） | DB接收时复核可选exp与JOSE容差，整个事务拒绝，定向及真实10秒user行锁等待HTTP回归通过，jti未消费且session有效 |
| Authentik IDToken内部uuid与映射sub表示不同 | canonical sub贯穿原生IDToken→AccessToken→session-delete→signed backchannel；实际固定方法验证 |
| 普通Apply历史PG重加启动旧候选 | 五组公开负例修复前均成功，修复后postgres_restore_required；未宣称实际数据损坏 |

策略撤权使用原事件时间及已验证 ID Token iat，而非凭据创建时间；JIT/session/delegated/key/share/rotate
共享 anchor advisory lock→用户行锁，unknown subject 也持久记录，拒绝延迟首次 callback。
原事件重试保留新凭据。同秒 iat 保守拒绝，可下一秒重新 grant。
旧管理员callback的全局角色写入也经过同锁与cutoff；API key认证内部保留认证时hash，不能借同ID新版本来源。成功轮换在返回新secret前断开旧ID房间。普通 logout 仍保留独立 API key/分享，策略事件明确撤它们；不通过删除用户/媒体或改变绑定实现。
无效 Logout Token 使用固定日志，不泄露 JOSE payload/cause。故障期间未引用临时文件可能残留，未实现垃圾回收；
被拒绝的首次 callback 可能已创建原生空 cluster_group，未创建无绑定 user/凭据，不声称无任何写入。

## 维护与灾备边界

PG 维护前全 workspace 停写，Btrfs 覆盖检查拒绝 data 外部挂载、嵌套子卷、失效/逃逸链接。
所有 Compose service 捕获实际不可变 Image ID、归档和校验，经现有 metadata 通道随 snapshot/copy/send/send-file。
恢复只固定恢复制品，不改其他全局 tag。变更数据前设置保护，最后在数据、配置、Secret、状态和 active 提交后清除。
失败/中断普通 start/apply/rollback/备份补偿拒绝；仅同冻结失败候选核对原恢复点及归档并重停后重试。
大版本、降级、未知来源要求匹配 ANAS 恢复，不能用旧镜像打开新数据。

CLI/HTTP snapshot 与 backup 共用 PG 停写规则；实时 PG 备份拒绝 --no-stop。
补偿启动 PG 后 readonly after_start 验证实际 TCP/SCRAM、版本和 preload，失败保留事务、不启动消费者，
检查不会继承维护授权。PG 历史重加检查既有 Resource 与 PreviousDeployments，无法核对也拒绝；首次空库允许。
媒体和 Valkey AOF 在 data/immich；PG data 由 Provider 管理。只读外部图库源文件备份范围单独核对。

## 已执行验证

| 检查 | 结果与限界 |
| --- | --- |
| PG arm64完整隔离脚本 | 新装/repeat/restart、正确/错/空口令、管理员冒用、库隔离、权限/角色成员、扩展/preload漂移、inspect对象hash、retain通过 |
| 真实vector0.8.1→0.8.2与旧trust | 旧HNSW和其他库保留、SCRAM修复、未知来源写前拒绝、部分状态重试通过；不替代ANAS主机恢复 |
| PG amd64模拟构建/基础新装 | 通过；未宣称原生amd64整机验收 |
| Immich普通PG/signed IdP/HTTP/WS | 最新完整runf0961da23d的36项检查通过：身份/绑定/入口/媒体/队列/退出、旧key/share/旧callback撤权、新凭据保护及服务端断连 |
| Valkey AOF/ENOSPC | 原metadataExtraction ID从AOF恢复且原生bootstrap处理；4MiB tmpfs满盘写探针退出1/Docker unhealthy，上传500无新asset，健康重试原件/缩略图通过 |
| 普通PG多进程凭据竞态 | 最终镜像12组运行断言通过：JIT/session/delegated/key/share/rotate实际advisory等待后撤权提交，旧授权创建均拒绝；不是完整app/IAM验收 |
| Authentik固定原生方法 | canonical sub、nativeLDAP更新/组删除/受信Admins丧失、partial-sync、持久事务/Task参数、原时间/HTTP失败重试验证；无真实LDAP主机链 |
| Runner+PG/Immich/Authentik/LLNG/Casdoor Hook | Linux非root隔离复制树Go1.26.6，相关全包-count=1通过 |
| go vet ./... | 同环境通过；日志/private/tmp/anas-immich-final-target-output/ |
| CLI Contract | 当前源码非root Linux隔离复制树通过26断言；初次临时环境noexec/只读缓存失败已修环境并复查 |
| 补丁/驱动及Hook编译 | Immich19项、Authentik35项、workspace33项通过；workspace全family在Linux非root执行、零skip，含实际/proc归属和自有SIGKILL保护。7个选定Hook与3份PG测试副本实际Go编译通过 |
| 实际Docker镜像归档round-trip | 旧tag移动/旧缓存删除后加载归档、恢复制品ImageID固定、原tag不变通过；不是整机数据恢复 |
| PG补偿/历史重加 | 新非rootLinux定向回归+vet通过，各有修复前负例对照 |
| ANAS全workspace脚本 | 定向测试、7个Hook实际编译和隔离前置检查通过；真实0.8.1→0.8.2/失败guard/matching恢复脚本已补齐。本机非Linux/Btrfs退出2、workspace_mutated:false，流程待运行 |
| 文档/生成/索引门禁 | 本轮需求覆盖/状态/索引与对应测试、Module/Contract生成检查、21条升级目录和CNB目录通过；npm run docs:build通过（仅既有大chunk提示） |
| 全仓库go test ./... | 未通过；干净HEAD也复现下列环境/时序/文件系统失败，未跳过失败包 |

runf0961da23d JSON：`anas-immich-it-f0961da23d-4kywv_3y/report.json`（任务临时目录）。
PG ImageID `sha256:ea0c71dffe191396f81a4b1d3504f00244d13ad486b4de1b13a21f72619f27fb`；
Immich ImageID `sha256:68d7b411b339b2b856aa672b38ea42254ce18afd2cce07d71eb195f377e48d08`。
最新run同时通过普通logout父/子/孙会话的HTTP401和服务端WS断连，其他用户连接保持；独立普通PG锁等待/FK冲突验证委派先/退出先两种顺序。Authentik任务镜像ID `sha256:f488ddedffe9ad0d034486f927b968e6f656f370329970e99ba81d0b747ff4c3`。原生默认五次重试耗尽后需经现有任务入口重试，未宣称无限自动投递。

Linux全仓库完整对照使用注册非root tasktest、Go1.26.6、独立Git复制树、私有临时目录和新GOCACHE。
当前与干净HEAD完整执行，日志`/private/tmp/anas-linux-review-output/README.md`：

- computeingress/jobexecutor测试目录umask022下0755，正式API要求0700；HEAD复现。全局umask077会破坏权限负例，未采用。
- consolejobs在tmpfs立即同大小改写后size/mtime/ctime未变，HEAD也漏检journal损坏。
- processgroup/jobexecutor并行套件即时回收时序失败；HEAD独立10次可过，不推断全门禁通过。
- backup PlanID含目标剩余空间；HEAD同文件系统写无关1MiB即可复现确认失效。

未为本任务修改无关失败代码或关闭保护以制造全绿。

## 收尾验收驱动与诊断证据

已补齐真实 workspace 的邮箱变更、同邮箱不同anchor冲突、两个独立PKCE grant并发callback及原生管理员
HTTP软删除后换邮箱仍拒绝重新建号驱动；全部使用独立AD用户，不改主恢复账号和绑定。
固定Immich镜像的实际编译API探针核对soft delete DTO/status/保留行与原生lookup过滤；
此探针不是LDAP或完整应用流程验收。现有用户保持原应用email是v3.2.4原生行为，此处只断言同内部id。

维护中断驱动在测试副本的原生维护成功锚点后暂停。真实Linux PID/start ticks/session/group/父链、
精确冻结 `.hook.bin`/source/cwd/Workdir 核对后仅SIGKILL此次CLI及其独立Hook组；
不能用ready任意pid授权杀进程。普通操作必须仍被持久保护阻断，再以 `apply --deployment` 重试同一
冻结候选并核对原point/hash不变、重停候选、共享数据和当前guard。之后恢复匹配新版backup。
测试副本移除PG prebuilt Hook，生产源码/ABI不变；该完整ANAS流程仍待真实主机。

所有CLI非零/超时先保存0600 stdout/stderr，异常信息不包含argv/凭据。
失败清理前有限保存active/deployment状态和保护记录，不复制Secret/env/media/artifact。
本机实际当前源码 `anas init/plan` 检查通过，列出authentik/immich及
lego/samba_dc/traefik/postgres/authentik/immich完整停启范围，config/Secret未变；
证据 `/private/tmp/anas-immich-plan-proof-317ymszs/report.json`，没有执行apply/start或Docker。
固定补丁、Authentik Python与workspace驱动测试加入现有无daemon CI。
最终workspace family在当前源码只读挂载、无网络、Linux arm64非root/Go1.26.6环境执行33/33通过
（24core+3plan+6crash，零skip），包含真实/proc归属正负例、自有CLI/独立child组SIGKILL且无关进程存活。
三份PG副本实际编译与维护成功锚点后的pause/release/原ready重用通过；维护命令替身只验证驱动，
不代替真实PG/ANAS维护。日志 `/private/tmp/anas-immich-workspace-family-linux-nonroot-20261003.log`。
CI YAML使用仓库已有yaml.v3校验；未增加依赖。文档构建和本轮需求/计划状态门禁通过。

实际远程注册路径为 `test-env/remote/*.local.yml`（默认targets.local.yml），当前目录只有example文件，
不存在已授权配置。当前主机Darwin；未猜测历史SSH部署。此环境阻塞不影响已交付实现，但阻止M2/M3验收完成。

## 主机授权前的未完成与接续条件（历史状态）

以下保留授权前状态；现有授权和实际主机证据见本文顶部与后续接续记录。

1. 需要明确授权的专用Linux/Btrfs远程SSH目标、network namespace/空隔离daemon；不能猜测历史部署。
   `server-immich-workspace-e2e.sh` 已准备真实ANAS CLI的新装/repeat/restart、身份边界、维护失败/中断及backup/copy/verify/restore，尚未执行；测试副本不是历史发行版本，未修改SQL extversion模拟升级。harness定向测试、Hook编译及实际受管0.8.1镜像/SCRAM/普通role/HNSW/preload基线通过。
2. 真实Samba事件→Authentik持久Task→Immich链：停用/删除/准入组/Admins降权、真实grant角色/sub、队列重试及最大传播时间待验收。
   此实现仅覆盖协商能力的Authentik→Immich；LLNG、Casdoor及其他DIRSYNC消费者未被推断完成。
3. 真实浏览器与移动端上传/后台备份/普通及IAM退出未验收；本机signed fixture不替代客户端。
4. 扩展维护失败/中断与全workspace一致恢复需验证DB、媒体、配置、Secret、匹配镜像及其他PG消费者。
5. 全仓库已有失败归独立主题；无整机内存测试，不声明4GB或自动运行档位。

当时下一步：提供上述专用环境并运行已交付主机脚本，依据真实结果完成M2/M3与发布评估。

## 2026-10-03 SSH 主机接续检查

用户已指定 `whl@finance.hlong.wang`，重新连接时严格known-host检查与BatchMode成功。
只读检查确认Linux x86_64、Btrfs、passwordless sudo、Docker Compose5.5.0、Python/PyYAML、
rsync及Btrfs工具；Go不在当前PATH，尚需私有测试工具链。默认Docker有24个运行容器，
约3306MiB RAM/8GiB swap、106GiB可用空间；不复用或清理这些部署，不作4GB支持声明。

已仅创建本次私有空staging目录 `/home/whl/anas-immich-e2e-c8e14a62`。
本机当前工作树2104个文件打包为5813529字节，SHA256
`f20cc9482e35ad662df3fa7ad5f52e7c4f53fc17770eae22a57d028854db2469`，
同源码Linux amd64 ANAS/helper已构建。准备上传时自动审批拒绝：用户授权远程e2e，
但尚未明确授权该私有源码payload上传。未绕过拒绝，未上传源码/二进制，未创建netns/daemon/workspace，
未启动测试或修改现有部署。服务器e2e仍待明确上传授权后接续，不计验收通过。

用户随后明确允许上传：上述源码包与同源码二进制已上传并校验，公开Go1.26.6 Linux amd64工具链
按官方SHA256校验后仅安装到私有stage。已用仓库脚本创建独立
`anas-immich-test-c8e14a62` netns、专用Docker/containerd及私有root，默认daemon的24个容器未改动。
因主机GitHub直连失败，使用任务专用SSH转发及仅允许公开构建域名的TLS出站通道；没有修改原代理或SSH配置。
严格workspace preflight返回 `preflight_passed/workspace_mutated:false`。
完整suite已由专用systemd unit启动，stdout/stderr在私有stage/suite.log，当前仍在冷构建，
尚无业务/升级/恢复通过结论。最终结果以 `/data/anas-immich-workspace-c8e14a62.reports/report.json` 为准。

首轮真实主机运行成功构建PG18.4/pgvector0.8.1与0.8.2镜像，但new-apply因私有模块fixture遗漏
共享contracts/目录而失败（contract_root_invalid），尚未启动业务应用。已修复fixture复制与重复
创建的目录一致性校验，并增加回归测试；当前完整workspace family在Linux非root环境34/34通过、零skip。
修正后的脚本已同步到同一私有stage，在新空workspace `/data/anas-immich-workspace-c8e14a63`
重跑，复用专用daemon的已构建镜像。首轮失败证据保留，第二轮结果以该workspace旁reports/report.json为准。

第二轮Contract校验已通过，new-apply停在Samba镜像APT步骤：临时出站代理仅支持CONNECT，
Ubuntu HTTP软件源GET返回501。已仅补齐临时代理对公开ubuntu.com/debian.org软件源的GET，
上游使用TLS，APT签名验证保持启用；隔离netns实际InRelease下载返回200。第三轮使用新空workspace
`/data/anas-immich-workspace-c8e14a64`，继续同一独立daemon，第二轮证据保留。

第三轮完成固定PG、Samba、Authentik和Immich镜像构建，但new-apply在Samba AD健康检查失败，
业务应用尚未启动。只重启本次诊断容器确认 `/etc/localtime` 已指向Etc/UTC，初始化 `cp` 同文件
在set-e下退出；无OOM。已在现有初始化脚本增加同文件检查，并同步中英文技术文档。
同一实际Samba镜像中修复前UTC命令退出1、修复后的初始化片段退出0且timezone内容正确。
诊断容器已移除；host-network服务没有默认Compose网络，额外网络清理返回not found，无遗留网络。
第四轮新空workspace `/data/anas-immich-workspace-c8e14a65` 继续完整验收，前述失败证据保留。

第四轮确认UTC修复生效：AD完成域、identity schema和DNS初始化、无重启；目录structure脚本
因合法缺省的ANAS_IDENTITY_CAPABILITY_GROUPS在set-u下读取而退出，缺少structure就绪标记。
该列表由声明能力码的Module追加，本组合没有这类Module；现有脚本改为缺省空列表，未引入新配置。
同步中英文技术文档并重新生成，bash语法检查通过。第四轮失败与清理现场保留；
第五轮新空workspace `/data/anas-immich-workspace-c8e14a66` 继续完整验收。

第五轮AD、PG、Authentik均启动；中途client blueprint先error，随后原生重试成功，最终apply首因
为未发布的 `anas-mirror-immich-valkey:9.1.1` registry denied。未将诊断重试视为新装通过。
已在suite首次apply前按现有mirrors.json准备固定Immich upstream摘要，仅在专用daemon标记目标名，
不推送，并记录source/target/ImageID。客户端blueprint另补固定内置flow/scope原生metaapplyblueprint依赖；
实际2026.5.6事务中缺失默认logout stage旧blueprint返回False，带依赖返回True，回滚后原stage保留。
这验证依赖处理，不宣称它就是第五轮最终失败原因。相关Hook测试通过；诊断PG及两张标签归属网络已清理。
另修正文档/注释：生成client blueprint包含客户端凭据及签名材料，属于私有运行文件，不能称为无Secret模板。
第六轮新空workspace `/data/anas-immich-workspace-c8e14a67` 继续完整验收。

第六轮已真实通过new-apply、repeat apply（容器与Secret不变）、原生AD/Authentik OIDC首次
roleClaim管理员与普通锚点账号建号。LDAP blueprint中途error后原生重试成功，完整IAM/Immich/Valkey健康。
目录Hook另补同样的固定原生依赖；实际2026.5.6回滚事务中删除默认密码prompt，旧配置失败，
补依赖配置成功，回滚后原prompt保留。探针最初遗漏捕获原生日志清理阶段EntryInvalidError，已修正，
最终标记均通过。此新增directory依赖尚未同步正在执行的第六轮冻结源码，不能把该轮结果称为新目录依赖的完整新装验证。

第六轮在identity-lifecycle发现驱动直接json.loads原生ak shell输出，固定版本无条件打印两行横幅，
Django另打印自动导入提示，导致解析检查等待循环无法完成；同类整数Provider ID和Task ID也受影响。
已使用原生verbosity 0关闭自动导入提示，再严格验证并仅剥离固定两行横幅，其他stdout逐字节保留。
实际固定Auth镜像JSON探针通过；最新36项Linux非root回归通过、零skip。Darwin临时Go源路径下
fixture编译报标准库缺失，不计为通过；完整Linux验证通过。仅对核实cmdline的本次suite主PID用
pidfd发送SIGINT，交由现有异常保存/清理，计划第七轮新空workspace重跑；不操作无关进程。
目录原生缺失prompt探针最终通过：旧失败、新依赖成功、原prompt回滚保留；初期EntryInvalidError
在capture_logs清理阶段重新解析未捕获，已扩大该探针捕获范围，未修改上游或生产日志处理。

第六轮确认已退出，专用daemon无残留容器，报告保留三个真实通过项和identity-lifecycle中断现场。
最新版目录Hook和shell处理已同步到私有源码，开始第七轮新空workspace
`/data/anas-immich-workspace-c8e14a68`；前六轮未计完整e2e通过。最新docs:build、需求覆盖、状态、
索引、Module生成检查通过；本次仍不提交或推送。

第七轮实际运行的五份行为代码SHA256已逐项核对与本机一致，overlay清单保存在
`/private/tmp/anas-immich-finance-c8e14a62/source-overlay-c8e14a68.json`，与原始源码包SHA组合追溯；
CLI/helper行为代码未改变，继续使用同源码Linux二进制。文档修订在本地仓库完成，不把文档差异当作行为测试。

第七轮空库新装已通过new-apply、重复apply保持容器/Secret、原生AD/Authentik OIDC管理员及普通用户建号。
直接读取本次数据库确认客户端与LDAP blueprint均successful，新增directory依赖已在实际新装生效。
Authentik worker冷启动中曾暂态unhealthy，无重启/OOM，随后healthy；原生LDAP分页任务排队后
完成建号前同步。当前继续identity-lifecycle、媒体、升级与一致恢复，尚未宣称完整suite通过。

第七轮最终8项检查通过，包括真实邮箱变更、不同sub邮箱冲突、独立授权并发回调与原生软删除
锚点占位。照片/视频上传、缩略图、原件哈希及数据库检查已执行，但verify-state最后错误读取
AlbumResponseDto.assets，report为failed/reason assets，不能计该聚合项通过。固定3.2.4源码
确认详情仅有元数据/assetCount；已用原生search/metadata filter.albumIds.any查询精确成员并拒绝
剩余分页，增加错误成员/分页回归检查。本机27项驱动测试通过；第八轮
`/data/anas-immich-workspace-c8e14a69`从新空库开始，七轮证据与正常停止现场保留。

第八轮新增通过实际普通角色TCP/权限、PG扩展/preload、照片/视频hash/缩略图/精确相册成员、
带数据重复apply、真实restart及升级前两消费者/全workspace plan。升级apply在维护前
镜像归档失败(snapshot_failed)，ANAS previous_restore成功，数据升级尚未发生；完整suite仍failed。
专用Docker29真实探针复现：替换唯一标签后，旧容器仍在也无法按旧ID save；预先保留本地引用
后save成功，归档RepoTags为空。已在既有build流程前保留workspace/服务专属固定引用，
补定向测试和中英文文档；尚待新源码完整主机验收。所有镜像探针容器/标签/临时tar已按精确归属清理。

镜像保留修复后，目标主机TestSnapshotImagesDockerRoundTrip最终通过(9.30s)：旧实际ID
归档、最后引用删除后的真实缺失、archive加载和恢复精确ID均验证，移动后的目标标签保持原值。
首轮测试在容器/保留引用删除后额外rm旧ID时因Docker已移除该对象失败，明确接受No such image后
完成往返，其他daemon失败仍拒绝。本地Snapshot/Restore/Postgres/RelationalDatabase定向测试通过。
新CLI SHA256为1f81b70718cfd3bab8bcf1ffa400f78cc6d39c4f8f33276584c7d4c829980c93，
helper未变。按已通过项不重复无关验证，使用临时私有接续驱动从c8e14a69旧0.8.1现场
重新启动、完整verify-state后调用同一仓库verify_recovery_lifecycle；该方法由既有run尾部
抽出，默认完整suite行为保持。原第八轮failed报告不覆盖，接续保存至
`/data/anas-immich-workspace-c8e14a69.reports/recovery-continuation/report.json`，显式记录前报告
摘要和两套binary摘要；不将接续称为新空库单轮完整通过。当前接续仍在执行。

接续首轮完成新CLI verify-state后，旧r3重复apply因失败升级已更新r4 config lock而被
version_conflict降级保护拒绝；不是重复apply此前验收回归。已把run中的重复/重启验证与
升级恢复验证分成同一默认顺序的两方法，接续只调用升级恢复。旧r3只读plan同样不匹配当前
lock；r2在进入该已知错误前对精确所属PID发送SIGINT并正常清理，隔离daemon无遗留容器。
r3接续使用当前r4源码做只读plan，再实际升级；没有修改/降级lock或绕过保护。报告目录
`recovery-continuation-r3`保留前两次接续失败证据；此接续尚未通过。

接续r3已通过真实0.8.1→0.8.2升级：Docker事件核对所有旧写入者先停止，恢复点
20261003T064038Z-a38a2af4固定并verify成功，归档旧实际镜像，维护先于消费者启动。
升级后普通角色权限/密码/preload、真实旧HNSW索引查询、照片/视频hash、相册、锚点
和Auth共享库标记正确；前后plan全消费者/全workspace范围正确，直接旧artifact rollback
被postgres_restore_required拒绝。当前进入ANAS全workspace copy备份/受控损坏/恢复，未计恢复通过。

接续r3进一步完成ANAS全workspace copy备份与verify，包含两共享数据库、媒体、配置、Secret、
实际镜像归档；随后测试驱动config set未指定模块目录，module_root_missing，report仍failed。
损坏只涉及本次workspace的媒体、相册及测试数据库/Valkey标记，备份保留。修正使用既有
config set --root/--defer/--update-lock暂存配置，避免此损坏步骤触发无关apply；添加共享
verify_post_restore_lifecycle方法，默认完整suite仍依次执行原有验证。当前接续r4从已校验
备份继续配置/Secret损坏与ANAS整体restore，r3及更早failed报告不覆盖，不计恢复通过。
最新Linux非root workspace family 37/37通过、零skip；不能替代真实恢复结果。

r4在config-mutation收到lock_stale：此前独立PG验收新增旧trust/MD5初态断言时，
测试文件同步改变了远程Module摘要，已冻结部署和config lock未改变。这是正确的摘要屏障，
不是恢复成功。已把远程workspace suite源目录中的该测试文件恢复为已冻结candidate的字节；
新增更严格断言另存私有独立PG验收脚本。本地源码保留该断言，不修改lock或降低校验。
r5从同一verify过的备份接续，r4失败报告保留。另将大归档digest改为1MiB分块读取，
避免把整份tar装入内存；新增禁止read_bytes的回归，Linux family 38/38通过、零skip。

独立原生amd64 PG验收首次临时脚本路径未保留仓库相对布局，前置检查退出；独立fixture补齐
目录后新装场景通过，旧MD5初态断言发现官方initdb管理员保留SCRAM，未伪称迁移通过。
测试显式以旧MD5服务重设隔离postgres管理员密码，再检查三个旧角色确实MD5。首次上传
root所有者目录失败，误启动旧副本后已停止该精确unit，trap清理所有自有容器；正确副本
经用户私有tools上传再sudo复制到独立fixture，r4重新执行。不修改接入现场Module源或锁。
workspace恢复已完成匹配镜像load，当前在既有pre_restore恢复点保存原实际镜像；仍未计恢复通过。

native-pg-r4最终完整通过两组PASS：真实原生linux/amd64新装/重复/重启、普通角色与权限隔离、
readonly inspect、缺扩展/未知来源/preload漂移拒绝、retain；真实旧trust与三角色MD5初态
均断言成立，再迁移全SCRAM并升级真实0.8.1→0.8.2、查询旧HNSW、部分状态重试和另一消费者数据。
新镜像339c4dd98a38d35ef9ad4c9164231c9905c4cbd046287813fb8170f5f3ddd362，
旧fixture cf0a375028906623b41276dc65ae5b7a190585e197e687c535c0f6da259c1ce8。
r5 backup restore实际返回ok，restored包含config/lock/secrets/local_admins/active_deployment/
data/userdata/state，verify ok/checked7/problems空；恢复后实际服务验证仍在运行。

r5已通过backup restore后的完整verify_state及精确实际镜像核对：普通TCP权限/SCRAM/
扩展/preload/旧HNSW、两用户anchor/internal id、PNG/H.264原件hash、缩略图、精确相册成员、
Auth共享数据库标记与Valkey标记正确，config/Secret字节hash恢复。随后已进入原维护前旧
snapshot restore，说明上述业务断言均成功；维护失败/中断、目录撤权尚未完成。

新增复用现有Playwright/Chrome和脱敏reporter的immich-browser入口，只允许本次隔离
photos.iw<hex>.immich.test；浏览器私有resolver配合同端口SSH转发，不修改host DNS/用户profile。
覆盖原生OIDC/引导、UI PNG/H.264上传、browser fetch原件hash/thumbnail、UI相册创建改名、
原生logout/旧token401/下次IAM重新认证。Chrome resolver不作用于Node request，验证使用
browser fetch；无截图/trace/video或新增依赖。语法检查通过，实际执行在服务器suite结束后，
不冒充移动客户端。旧point snapshot restore和启动已返回ok，旧业务再次核对后继续维护故障。

r5维护完成后Hook故障真实触发start_failed，所有消费者保持停止；恢复点
20261003T082431Z-a177ce29完整并pin/verify通过。下一步start实际被拒绝，但公共lifecycle
把postgres_recovery_required包装为start_failed，因此r5严格断言failed，未放宽测试。
本地四个start/restart×maintenance/restore原生入口负例均复现；修正在既有runtime锁内、
Compose探测与restart stop前检查持久guard并保留前置码。四例和相关定向测试通过，
Snapshot/Restore/Postgres/lifecycle定向26.597s通过、vet通过；Linux harness38/38零skip。
新同源码Linux CLI SHA256 4fb1998227fa27b1c46a1ff296b94414faaecd5a91e66a5f8821b35aeb0702fd，
helper未变；公共行为与双语PG技术文档同步，生成器通过。r6从未修改的故障现场
核对candidate与恢复集合，继续同一verify_failed_maintenance_recovery，未先启动旧artifact。
r5失败报告不覆盖；r6尚未通过。

本地浏览器夹具导出被自动审批拒绝：未明确授权远程私有测试密码/合成媒体跨主机传输，
命令未执行。改在远程专用daemon内执行浏览器，凭据和媒体留在原测试主机；不绕过拒绝的导出。
原生host无Node/Chrome，准备官方mcr Playwright1.62.1-noble（与现有依赖一致）的临时测试镜像。
仅上传已授权测试源码和本机现有三份公开Playwright npm包4.1MB，SHA256
38b7177d940c981ab317d6fa2a948cbabaa6172dff4be0dd5f87411aa4cf67f6；
公网软件代理增加仅mcr.microsoft.com及子域，仍拒绝私有地址。旧proxy未重启首pull403，
正确重启后r2在下载；尚未运行浏览器或宣称通过，无全局工具安装。

r6真实start/restart/different apply均postgres_recovery_required；rollback当前active返回
already_active，是正确的无操作拒绝，却没有覆盖非active旧artifact回退。r6仍failed并保存。
不为测试预期改生产rollback；两处故障/中断驱动改为选择真实18.4/r3、state previous且
非active/nonpending历史制品，缺少合格目标则失败。单测拒绝active/pending/r4/failed候选，
Linux完整39/39零skip通过。r7接续同一未改的维护故障状态，CLI仍4fb199...；尚未通过。
浏览器运行目录已在原主机私有tools准备，只包含公开工具/test源码、精选测试登录字段和
本次合成媒体变体；无fixture导出。本地未使用的29443 SSH forward已按精确PID/cmdline关闭。
实际app origin为photos.iw7e23583e.immich.test:29443，网页测试guard/双语说明已按当前文件
修正photos前缀；新增同主机原生浏览器路径，官方Playwright image仍下载中。

r7真实start/restart/different apply以及非active旧artifact rollback四项全部返回
postgres_recovery_required，随后故障对应旧point restore实际ok、旧start返回ok。
旧业务再次核对与新版备份恢复还在执行，未计失败恢复整段完成。39项Linux回归零skip。
网页改名等待真实PATCH成功后reload，避免刷新中断请求；仅语法检查，不计浏览器验收。

r7已真实PASS维护后故障→四项阻断→matching old snapshot0.8.1恢复：所有旧媒体、
HNSW、anchor/internal id、Auth共享库标记与精确旧实际镜像通过，恢复后正常start成功。
正恢复新版whole-workspace backup0.8.2，随后进入SIGKILL/同冻结candidate retry，未计中断通过。

r7故障恢复两方向均实际PASS：matching old snapshot18.4/0.8.1和upgraded whole-workspace
backup18.4/0.8.2，媒体/hash/album/anchor/internal id/旧HNSW/Auth共享库及精确images通过。
当前进入extension_crash_retry，不计SIGKILL/冻结候选重试或目录/浏览器完成。


r7维护中断驱动在真实post-maintenance暂停点访问冻结hook/main.go失败；冻结制品按既有freezeHookBinary只保存.hook.bin，并非生产维护失败。finally按CLI会话归属终止自有进程，报告failed且容器清理成功。修正为封存二进制与本次编译缓存摘要相等、/proc实际exe/cwd/父子会话验证及重试后相同二进制/manifest，保留私有fixture源码摘要。r8接续因已停止现场runtime()断言“无运行容器”提前failed；仅匹配旧point恢复允许显式空初态，普通业务/启动核对仍严格要求运行容器。新增回归，Linux非root 40/40零skip通过。r9重新执行完整中断场景，旧失败报告保留，尚未计通过。

官方MCR浏览器镜像两大层在公开网络下载很慢，另准备同Playwright1.62.1对应的Chromium headless shell151.0.7922.34/linux64。公开运行时tar SHA256 0cb1bb52c156cc2a40cb5ef0a5852ceb64d0af80f9626545f6e8a5be5deaa6ae，106MiB，仅公开二进制与依赖，无凭据/媒体。上传授权主机后将使用专用容器；不安装宿主全局工具，不替代移动端。


r9匹配old snapshot restore CLI实际ok，但停止事件验证被并行临时browser-dependency-probe的start触发。事件明确name为自有探测容器、working_dir缺失；基础Compose构建镜像携带project标签，不是恢复启动了业务Consumer。探测无挂载/凭据，已自动删除；未为此修改生产恢复或放宽默认事件检查。r10从r9已校验匹配恢复的停止现场继续，复用拆出的verify_extension_crash_retry；默认suite仍先真实restore再调用同方法。临时r10脚本首次缩进错误在解析时退出，无动作，修正并编译检查后启动；日志保留。Linux40/40零skip再次通过。后续主机业务验收期间不并行启动辅助探测容器。


r10已核对真实post-maintenance暂停时vector0.8.2，运行模块仅lego/postgres/samba_dc/traefik，无Immich/Authentik消费者。/proc证明实际封存.hook.bin、父子会话与工作目录，CLI真实退出-9（SIGKILL）。原恢复点20261003T103144Z-1c8d076e已pin/verify，start/restart/different apply/nonactive旧rollback四项均postgres_recovery_required。现在执行原冻结candidate精确retry，未提前计重试成功。公开Chrome运行时hash一致；首解包被单个macOS ._browser-public-linux元数据条目拒绝，校验确切条目并排除后解包通过，未取消路径检查；临时browser依赖镜像已进入导出。


r10完成真实SIGKILL→原冻结candidate retry、原point/镜像/二进制摘要不变与新whole-workspace backup恢复后全业务核对。随后真实LDAP停用已同步is_active=false，但HTTP旧凭据未全失效，Task queued/retries5；该轮因directory-revocation readiness timeout failed，清理成功。按backchannel对应日志分类（非其他公共update后台ProxyError）确认requests SSLError/CERTIFICATE_VERIFY_FAILED、unable to get local issuer certificate，目标本次photos入口。Worker已有受管trust bundle，仅导入LDAPS CertificateKeyPair，HTTP requests未使用。最小修正worker-entrypoint在现有只读/tmp副本后export REQUESTS_CA_BUNDLE，保持TLS peer verification；双语Authentik技术输入/生成文件同步，shell语法通过，无新依赖/协议/状态机。

r11通过现有ANAS apply --build --update-lock构建当前未发布r15组合，未修改运行容器补丁或关闭TLS。native managed/default HTTP positive + public-only CA negative、原生五种目录变化和当前镜像组合全workspace恢复接续中。默认suite的全备份/受控损坏/恢复提取为verify_whole_workspace_restore同一方法，原执行顺序不变；Linux40/40零skip通过，旧报告不覆盖。当前Module仍developing。


r11诊断探测在docker exec中读取entrypoint导出的环境而失败；exec新进程不继承运行worker环境，报告failed保留。r12读取实际worker PID的/proc环境并显式传递同受管CA给原生get_http_session探测，正例200、仅公共CA负例SSLError均通过，未关闭验证。真实目录五场景与当前镜像全workspace恢复仍执行中。公开浏览器运行时依赖镜像已构建为89670d8ba913b114bfdc08df3029ad0209cb358d9b9a7e151aa17454fa0b5e6e；尚未运行浏览器。最新文档构建通过。


r12原生受管CA正反例及LDAP disable的旧Bearer/Cookie/API key/share失效、无关用户保护通过。随后新场景登录因原生OIDC拒绝回调无code触发驱动assert，整体failed/清理成功，未宣称五种撤权均通过。对固定上游authorize的拒绝响应补齐严格access_denied处理：必须本次app /auth/login、同state、单一error且无code/fragment；错state/重复字段/异域/http/其他path/server_error等反例拒绝。Linux非root41/41零skip通过，r13重跑原生五场景及当前镜像整体恢复；未改生产身份或放宽既有凭据失效断言。浏览器源码补齐RP和直接IAM退出两个方向，语法通过但尚未实测。


r13再次通过CA正反例及LDAP disable撤权，但随后相同无code/state断言失败；严格access_denied分支没有覆盖实际返回路径，不能据推测计目录验收完成。增加仅callback固定路径/匹配origin与state布尔值/有无code/有限error类别的诊断，不输出URL或grant。从已清理且当前CA/基础业务验证的停止现场启动独立浏览器验收，保留其自己的前置检查和报告；不依赖目录整轮passed，也不将此条件改动视作目录通过。诊断复用同主机已有业务容器，不创建并行辅助Compose标签容器；合成用户名/密码/媒体仍留服务器。当前镜像组合再次整workspace恢复尚未执行。


原生脱敏诊断确认active=true/admitted=false时返回IAM origin的授权入口、同state、无code/error；固定Authentik PolicyAccessView/AccessDeniedResponse使用HTTP200的policies/denied.html。驱动补齐严格同origin/path/state/client_id、无code/fragment、英文Permission denied标题/Request has been denied/ak-back-home标记；普通HTML/异域/错state或client/带code等反例拒绝，Linux42/42零skip通过，原生小范围复核中。浏览器首轮admin在ANAS按钮locator超时，整体failed；公开页三次探测确认button存在、disabled=false、accessibility name ANAS，另有内部CA ServiceWorker SSL错误（普通页面ignoreHTTPSErrors不能替代系统CA）。尚未定位具体超时步骤，增加安全PHASE标记与90秒初始控件等待；r2用同主机新合成PNG/合法MP4 free box变体执行，旧报告不覆盖，不计浏览器通过。


浏览器r3的安全阶段证明admin已完成OIDC、上传/原件hash/缩略图、UI相册和两个方向HTTP旧session失效，最后等待ANAS按钮与原生SessionDelete后的自动IAM导航竞争而failed。按固定源码支持的autoLaunch=1发起下一次原生OIDC，仍保留旧Bearer/Cookie401和IAM uidField必须可见断言；首登录仍实际点击ANAS。r4两角色全通过：admin111124ms、user108090ms，Playwright1.62.1/Chromium151.0.7922.34/Linuxamd64，依赖镜像89670d8...，合成PNG/H.264原件hash/缩略图、UI创建改名相册、RP logout和直接default-invalidation-flow的IAM logout、重新认证均通过。r1/r2/r3失败报告保留，未覆盖，浏览器不代替手机；内部CA的ServiceWorker注册在ignoreHTTPSErrors环境报SSL错误，不宣称PWA安装/ServiceWorker离线功能。原生r14策略拒绝小范围四项通过（active无准入403、停用401、均无应用token），完整r14五场景及当前镜像一致恢复已从当前健康、仅本任务业务容器现场串行接续，未并行启动浏览器。


独立entry-restrictions-r14实际主机通过：使用本次真实OIDC管理员/普通角色，对admin-sign-up/admin-users/local-password/change-password/link/unlink/admin-global-unlink等8条固定原生HTTP入口请求，返回[400,403,403,403,403,403,403,403]；不是404路由不存在。请求前后主用户id/oauthId/isAdmin不变，sentinel本地账号不存在、全库unbound=0、主用户无非空password。验证方法加入默认workspace suite复用，未新增工具依赖，未输出响应body/凭据。完整r14目录disable、remove-app-group的旧Bearer/Cookie/key/share失效及无关用户保护已通过；后续准入恢复/原事件重试、delete/logout-first/admin-role-loss及整workspace恢复仍运行中。


r14原生目录disable、remove-app-group、delete，以及恢复准入后旧事件重试不撤销新凭据均通过；随后logout-first在解析原生IAM响应时出现TypeError（NoneType），整轮failed，finally清理容器成功。尚未证实为产品缺陷，不计全部目录验收通过。增加有限文件名/函数/行号和HTTP状态/body类型诊断，不记录源码行、局部变量、URL或凭据。r15保留旧报告摘要及已通过三场景证据，先验证当前CA修正镜像的全workspace备份/受控损坏/一致恢复，再补跑logout-first、admin-role-loss；默认仓库suite仍执行全部五场景，接续报告明确标记合并证据，不宣称单轮新装全suite通过。


r15当前CA镜像backup-create/backup-verify通过；post-backup-mutation已修改seed媒体、Authentik标记和Valkey值，随后原生/api/oauth/authorize未返回200/201，整轮failed，cleanup全部停止成功，尚未进入logout-first诊断。有限trace定位verify_whole_workspace_restore→login，不能据此认定IAM登出问题同因。r16直接复用该已验证备份，进一步真实修改config/Secret后通过ANAS restore恢复，核对媒体/hash、两共享数据库、Valkey、配置/Secret原字节和精确image；再补验剩余目录场景。新增授权入口有限HTTP状态/body类型记录，无私有HTTP内容导出。


r16当前匹配ANAS backup restore命令及config/Secret原字节核对已通过，正恢复启动并检查业务。实际Immich进程启动后仍health starting，harness现将备份后的既有verify_state置于任何受控损坏之前，等待实际HTTP/原生登录及业务状态，避免把进程已运行等同于应用就绪；持续失败仍由原900秒等待/原断言报告。最新Linux42/42零skip通过；r15授权非成功响应尚无原HTTP状态，未凭推测宣称生产问题已修复。


r16恢复启动Immich从starting到unhealthy并自动重启一次；有限日志诊断定位postgres客户端connection.js启动连接超时，非已证实认证错误。主机3306MiB物理内存、swap已用3296MiB，memory PSI some/full约60%/34%、IO约86%/35%，记录压力但不据此认定因果。首探测require路径错误（未访问DB），修正固定路径后Immich容器实际应用凭据连接1666ms，matching_role=true、superuser=false、vector0.8.2；随后healthy/restart_count=1。未改上游超时或加入内存档位，最终业务/目录验收仍进行。


r16最终failed于directory-revocation：native authorize201/dict、RP logout200/dict，原生IAM executor302/None且同IAMorigin；TypeError精确指向读取flow[component]。此前当前CA组合完整restore业务/原件/hash/两个消费者/Valkey/config/Secret/精确images均通过，cleanup全停止成功。harness处理固定原生SessionDelete的空302终结响应，仍验证原生IAM cookie在logout前200、之后401/403，AccessToken消失，旧Bearer/Cookie401且独立key/share200；不把302本身作为退出成功。r17复用r16恢复证据，仅补logout-first和管理员降权；默认完整suite五场景不变。


r17整体passed并cleanup全停止：logout-first验证IAM cookie退出前200/后401或403、AccessToken消失、旧应用Bearer/Cookie401且独立key/share200，再移出APP组后旧key/share也失效；admin-role-loss保留APP准入、旧四类凭据失效、新原生OIDC同内部id且isAdmin=false、新普通凭据有效、旧管理员凭据不恢复。合并r14已通过三场景后原生五类功能都通过，所有失败分轮报告保留，不声明单轮全新suite通过。尚需自动journal→subscriber→native sync路径及传播时限实测；r18串行进行，仅准备账号时手工同步，测试成员移除后严禁手工同步，以300秒作为该主机验收上限，核对匹配新事件seq、持久cursor/trigger、原生DONE任务、已验签接收截止和真实HTTP旧凭据失效；无关用户与媒体/绑定保留。该测试尚未计通过。


r18整体passed/cleanup全停止：成员移除后未手工sync，71.206秒内旧Bearer/Cookie/API key/share均401；匹配新Modify/member事件seq99、subscriber持久cursor99、last_trigger_at1791041434，LDAP DONE1、signed delivery DONE8，receiver该anchor已验签截止配对验证，媒体/hash/绑定与无关用户凭据保留。300秒为本次健康固定组合的真实主机验收上限，非4GB或普遍容量/故障时延保证；原生Task重试耗尽仍须现有任务入口处理，不虚构无限自动投递。手机上传/后台备份与移动会话、PWA内部CA夹具限制仍未完成，Module developing、M2/M3实施中。默认完整suite包含事件验收，既有分轮failed报告保留，不宣称一次新装全suitepassed。服务器自有临时Docker/containerd/namespace/proxy已停止、socket及namespace不存在；本地公开代理与SSH转发已关闭，工作区/匹配备份/images/私有报告保留。默认Docker运行容器仍24个，ip_forward=1与初态一致，仅做读取检查。


收尾：最新Linux驱动42/42零skip，Module/Contract生成检查、646项需求覆盖、两索引状态、94份文档状态及文档构建通过。无提交/推送；初始工作区差异保留。此前私有凭据/媒体向本地导出被自动审批拒绝，未执行或重试；全部浏览器与私有fixture在同一远程主机完成，仅上传公开代码/运行时。

### 2026-10-08 Casdoor 服务器与网页执行基线（9fc699c）


基线：2026-10-08，合入 `9fc699c` 后保留的工作树。固定 PostgreSQL
18.4.0-r4 / pgvector 0.8.2、Immich 3.2.4-r1、Casdoor 3.143.0-r11。
vector 0.8.1 旧夹具只用于真实维护验收，不是发布组合。

## 授权、隔离与原服务恢复

用户明确授权：“finance 可以暂时暂停任务，测试完恢复，继续测试吧”。
暂停范围是主 Docker daemon 的 `anas_finance_`，以及独立长期测试 daemon
的 `anas_cd261003_` 与 `anas_llng_anchor_llng`。只停止原运行的 28 个
ANAS 容器，保留 SSH、网络代理和其他非 ANAS 服务。未执行生产 apply、
Secret 变更或生产媒体操作；生产仍是 Casdoor r9、Nextcloud r10、Samba r12。

原容器 ID、名称、实际镜像 ID、原健康状态、socket 在远端 root 私有清单
保存。临时脚本 finally 按依赖恢复原容器并检查健康，正常退出、失败与
正常信号中断均进入恢复；`--restore-only` 使用同一清单。ID/镜像改变时
拒绝盲目启动。这是本轮操作脚本，不是新维护服务、状态机或调度器。

服务器窗口已完成：test_exit_code=0，restored=true，restore_errors=[]。
原 28 个容器全部恢复，ID/镜像未变，原健康服务全部健康。Nextcloud 启动
阶段正常执行目录配置并恢复健康；未以 running 代替 healthy。
服务器维护清单：
`/home/whl/anas-immich-e2e-c8e14a62/maintenance-20261008-b12/restore-state.json`。

## 全新服务器套件结果

新工作区 `/data/anas-immich-workspace-c8e14b12`，独立 Docker/netns 与真实
Linux/Btrfs。`server-immich-casdoor-workspace-e2e.sh` 单轮从空工作区运行，
status=passed、退出 0、17 组检查均通过；不是 b11 接续证据。
私有报告：`/data/anas-immich-workspace-c8e14b12.reports/report.json`。
清理确认 containers_stopped=true、工作区保留、未删除历史报告与备份。

- 新装首次 apply 成功，部署 `20261008T050932Z-823d1049`；工作区 CA
  校验的实际 Immich ping 为 200。
- 空库首普通用户拒绝、原生 Casdoor 首管理员与普通 JIT、
  anchor=sub=oauthId 通过。普通用户修改目录组、管理员标记和 anchor
  被原生服务拒绝。Immich 本地建号、密码、link/unlink 等八个入口拒绝
  变更，未产生空绑定或改变既有绑定。
- 邮箱变更保留原 user.id；不同身份不能占用绑定邮箱。四个独立授权
  在回调前同步等待，均 201，只有一个有效账号。软删除后新邮箱回调
  拒绝，tombstone 保留，旧 bearer 失效。
- 实际普通应用角色 TCP、扩展版本/preload、HNSW、PNG/H.264 上传、
  原件 hash、缩略图、相册、共享 Casdoor 数据与 Valkey 状态通过。
  repeat apply 和 restart 保留这些状态。
- 两轮五项自动目录撤权通过，无手工 sync 或构造策略 token。

| 场景 | 恢复前秒数 | 最终恢复后秒数 |
| --- | --- | --- |
| disable | 60.401 | 64.350 |
| remove-app-group | 63.313 | 66.825 |
| delete | 63.822 | 67.395 |
| logout-first | 53.993 | 59.172 |
| admin-role-loss | 67.525 | 69.028 |

每项旧 bearer/cookie/API key/share 均为 401，绑定和媒体保留，无关用户
可用；管理员降权重新登录为原 user.id 的普通用户。登出先只撤会话，
后续目录撤权仍撤 API key/分享。时限只证明本次健康固定组合符合 300 秒
验收窗口，不是容量或故障传播保证。

## 维护、失败、中断与完整恢复

- 实际 vector 0.8.1→0.8.2 受控升级通过。Docker 事件确认全工作区停写；
  特权维护先于应用启动，普通角色、HNSW、媒体和共享数据库保留。
  前后只读 plan 均检查 Casdoor/Immich 两消费者和全工作区范围，且未
  改动受管状态。直接 rollback 被 postgres_restore_required 拒绝。
- 旧实际镜像恢复点 `20261008T054321Z-e1207b69` pin/verify 通过。
  ANAS 一致备份 `20261008T060001Z-04014337` create/verify 通过，
  checked=1、problems=[]，实际镜像归档 SHA 与服务镜像 ID 核对通过。
- 仅在本轮工作区修改媒体、相册、共享数据库、Valkey、配置和 Secret，
  再用 ANAS backup restore/start。两消费者、身份、原件 hash、相册、
  配置/Secret 摘要及全部匹配镜像恢复一致。
- 真实维护成功后测试 Hook 故意失败，start_failed。active 保留原部署，
  维护目标持久化，消费者停止。恢复点 `20261008T062920Z-ccab1966`
  pin/verify 通过；start/restart/different apply/old rollback 四项均被
  postgres_recovery_required 拒绝。匹配旧 snapshot 恢复 18.4/0.8.1，
  较新全工作区备份恢复 18.4/0.8.2，两条业务与镜像恢复路径通过。
- 精确 SIGKILL：CLI exit=-9，暂停时实际 vector=0.8.2，应用消费者
  尚未启动。候选 `20261008T071949Z-b4835d30` 持久化，四项恢复屏障
  有效；显式同候选重试保留原 manifest/Hook/恢复点摘要，active 正确
  切换、屏障清除，业务检查和正常 start 通过。之后匹配新备份恢复、
  全部业务/镜像与恢复后的五项自动撤权再验证通过。

## 门禁与后续边界

预检查首次缺代理环境、第二次完整 GET 首页超时，均保留失败；改为 HEAD
只避免下载首页，固定源码摘要和真实隔离门禁不变。修正后
preflight_passed、workspace_mutated=false。

本机 43 项：41 通过、2 项平台条件跳过（0.917s）。Linux 同步新增回归
后 43 项运行，42 通过，Go 不在 PATH 的一项跳过；用同源工具链单项补跑
通过（6.047s），因此 43 项均有 Linux 通过证据。真实主机验收另见上文。
计划索引重新生成，docs:check-plan-status 和 diff 检查通过。

Casdoor 浏览器登录、上传、双向登出仍待验收；恢复管理员 OIDC
准入负例第二维护窗口已通过，见下文。生产已有精确版本源码已找到并只读核对，生产 Immich
部署仍未执行。真实手机条件缺失，未把服务器/API/桌面浏览器等同于移动
上传和后台备份；Module developing、M2/M3 实施中，不宣称 release 或
4GB 支持。其他仓库基线失败见[master 整合记录](../../../../dev-docs/reviews/2026-10-07-immich-master-integration.md)。

## 浏览器首轮与接续

- 首轮管理员浏览器在登录页未找到 ANAS 按钮，91.137s 失败，尚未进入
  上传。另一个恢复账号准入负例因服务器 Python 没有 crypt 模块，未
  执行到账号认证；不是准入拒绝证据。两个失败分别保留，不标记通过。
- 此窗口自动清理隔离服务并恢复原 28 个容器，restored=true、errors=[]。
- 用仓库已有 bcrypt 依赖与同源 Go 缓存编译只读校验器，替代缺失的
  crypt；没有安装新依赖或修改账号密码。第二轮先采集匿名页面及公开
 配置，在继续浏览器动作前核对实际界面。匿名页面返回代理 404；
  Docker host 网络未进入独立网络命名空间，浏览器回环地址连接了另一入口。
  增加受限 ANAS_TEST_HOST_ADDRESS，指定隔离地址 10.253.17.2 后真实浏览器
  已到达 Casdoor。
- 第二轮恢复账号现有密码只读 bcrypt 验证成功，确实执行原生认证；
  Immich 回调 500，无 token、账号数量不变。该负例通过；未据此新增身份补丁。
- 第二轮管理员浏览器等待 Casdoor #normal_login_username 失败（37.558s），
  尚未开始上传。固定源码确有对应 normal_login 表单，继续采集原生匿名页面
  和前端错误，不以修改选择器掩盖失败。此窗口原 28 个容器均按原 ID/镜像恢复健康，restored=true、errors=[]。
  第三轮采集 Casdoor 原生授权页面继续排查。

- 第三轮匿名诊断在等待 ANAS 按钮时超时，并因脚本未在超时后保存页面而退出；
  不能据此归因 Casdoor 产品行为，也未产生上传验收结果。修正诊断：记录入口
  响应、等待 200、即使按钮缺失也保存匿名 DOM/前端错误/公开登录配置。
  第三轮原 28 个容器按原 ID/镜像恢复健康，restored=true、errors=[]。
  第四轮诊断已启动，结果待补充。

- 第四轮匿名 DOM 证实 Casdoor 表单正常，用户名实际为 `form#normal_login input#input`，
  密码为 `normal_login_password`；先前用户名选择器错误。入口首次 21 次 404，
  随后 200（约 42 秒的路由就绪等待）；修正测试地址、等待及选择器，不改产品认证。
  仍有测试 CA 的 ServiceWorker SSL 错误，不声明 PWA 验收通过。
- 第四轮恢复账号原生负例再次通过；管理员浏览器 OIDC 成功进入 onboarding，
  但原生弹窗遮挡引导按钮，41.468s 失败，未上传媒体。第五轮将诊断实际弹窗，
  用正常界面操作处理，不强制点击。第四轮原 28 个容器按原 ID/镜像恢复健康，restored=true、errors=[]。第五轮已启动。

## 生产部署预检查

公开源码候选 `production-candidate-20261008-source` 已在 finance 准备：
Casdoor r11、PostgreSQL r4、Immich r1，保留生产 Nextcloud r10 和 Samba r12。
生产工作区/配置/Secret/数据均未修改，尚未 apply。

只读 plan 首次 `config_invalid`：旧本地 9fc699c 基线尚未支持 global.temp_path（最新 master aa1944a 已纳入；以下预览删除字段方案取消）。
私有预览副本只移除该字段，继续 plan 得到 `config_not_managed`：外部配置必须
经原生 config import 后才能用于工作区 plan。因此未声称生产计划通过；后续先用
现有 ANAS 机制取得原配置一致备份，再进行原生配置导入及正式 plan。没有增加
旧接口兼容层或绕过配置管理。生产现用二进制已定位，仅核对了 backup 参数。

## 第五轮网页验收通过

实际弹窗为 NEW VERSION AVAILABLE（v3.2.4 / 上游提示 v3.3.0），通过原生
Acknowledge 按钮关闭；没有升级固定镜像。管理员 38.385s、普通用户 36.804s，
两份真实浏览器报告 passed。包含 OIDC、引导、原件 PNG/H.264 上传/摘要、缩略图、
相册创建改名、RP/IAM 双向退出、旧会话 401 和再次原生 IAM 认证。
恢复管理员原生负例再次通过，browser_exit=0、probe_exit=0。窗口清理后原 28 个
容器按原 ID/镜像恢复健康，restored=true、errors=[]。手机/PWA/容量边界不变。

生产配置尚未修改时，利用本轮已停写窗口，用原 ANAS 创建 copy 备份
`20261008T101048Z-d4e50e36`，snapshot `20261008T101047Z-673b5d89`，
1,364,815,875 bytes；verify checked=1、problems=[]。目标根权限 0700。
原 CLI 对 --no-stop 标记 crash_consistent_only（另有明文 Secret 告警）；
本次不是在线复制：命令启动前逐一断言原 28 个容器停止且镜像未变，恢复仅在
套件结束后发生。保留 CLI 告警及维护停写证据，不以完整性 verify 声称恢复通过。
后续生产操作仍需新代码的匹配镜像恢复点和部署后验证。

### 2026-10-08 最新 master 再合并（aa1944a）

- 再 fetch 确认远端新增 8 个提交；从 9fc699c 快进到 aa1944a。两份 stash 均保留，全部既有改动恢复；12 个实际冲突已整合，正在编译及回归验证，无任务提交或推送。
- 早期旧本地 CLI 对 global.temp_path / temporary_directories 报错，是旧基线尚不支持，并非最新 master 已移除。最新 master 已纳入 finance 的临时目录能力；取消删除字段的预览，保留生产原配置及 Collabora r6 挂载功能。失败的 import 没有改动生产配置。
- 9fc699c 基线的 17 组服务器、两角色网页及五轮原 28 容器恢复通过保持历史有效；aa1944a 加工作树的编译、相关回归、重新构建与实机复验尚待完成，不能引用旧 CLI 测试代替。
- 生产尚未 apply。先重建当前 CLI/helper 和正确公开候选（保留 Nextcloud r10、Samba r12、Collabora r6），核对正式 plan、匹配镜像恢复点与部署；手机条件仍缺失，M2/M3 和 developing 不变。

### aa1944a 本轮验证进展

- 本地 Runner 的 PostgreSQL/Resource、备份/恢复/Snapshot 定向回归通过（37.453s）。PG、Immich、Casdoor Hook 分别通过；Casdoor helper 为独立 Go module，须在其目录单独运行，不把错误包路径的失败算作通过。
- gen-module-docs / gen-contract-docs 生成及检查、需求覆盖 718 项、56 个有效测试用例、需求/计划索引与 105 份文档状态检查通过。双语文档站点构建通过；修复架构页指向非站点计划的失效链接。
- Linux amd64 CLI/helper 已交叉构建；SHA256 分别为 b95e290740d4a5a87b2a421ded0336460b73952f3c74c8eff627a8c7708cba2e / 99259321f5e338c7c9f722092f1dc5b60b2d578bbfa599d7419ca916b47659c7。尚未生产部署。
- finance 公开源码包完整 SHA256 b169680229deb110ff6ab633e52cb443831e875912a5446eb43a8eb2bbe76550 已核对；新建目录解包完整。Linux 回归暂受公开依赖网络超时阻碍，正在传输 go.sum 校验的公开离线缓存。原生产服务未暂停或修改。

- Casdoor 独立 helper 回归通过（0.919s）；本机 harness 43 项运行、42 项通过、1 项平台跳过。docs:test-requirements 与 docs:test-status 均通过。Linux 实机与移动端结论不由这些测试替代。

- finance 原生构建 CLI/helper SHA256：ce20fc8a56cce59ca689e0e4d30953dc6804f567aa67e7c07f3e5fba87ece142 / 16ab41fed74de77aada10e3855d587debb1560850d4aceaa4255c93a916611ed（构建路径不同，不能以本机交叉构建哈希要求逐字一致）。
- Linux 首轮完整 Runner 未通过：默认 umask 和非 Btrfs /tmp 导致临时目录安全/拓扑判据失败，受限上传缺少两个公开 fixture；失败日志保留 latest-master-runner-offline-20261008.log。补齐 fixture、使用专属 Btrfs 临时目录和 077 后重新验证，未放宽产品权限检查。
- 最新生产公开候选保留 Nextcloud 34.0.2-r10、Samba 4.23.6-r12、Collabora 26.4.2-r6；仅本次 PG18.4-r4/Casdoor3.143.0-r11/Immich3.2.4-r1 接入。尚未 apply，先核对原配置的只读 plan。

### 最新 CLI 的 b13 实机复验启动

Linux/Btrfs、umask 022 下 PostgreSQL/Resource、Backup/Restore/Snapshot 与 Temporary 相关回归通过（13.803s），证据 latest-master-runner-relevant-20261008.log。完整 Runner 套件仍有受限源码包缺模块运行文件/fixture、Git 元数据及 umask 077 与测试期望冲突等失败，未声明完整门禁通过。

使用 finance 原生构建的新 CLI/helper，启动 maintenance-aa1944a-b13.py；新空 workspace /data/anas-immich-workspace-c8e14b13，恢复清单 maintenance-aa1944a-20261008-b13/restore-state.json、套件日志同目录/server-suite.log。测试前保存限定原容器 ID/镜像/健康状态，再停写；finally 逐组恢复。新套件结果仍待记录。

生产只读 plan 已通过配置/目录加载，当前因 PostgreSQL 新 bundle 与现有锁摘要不同而 lock_stale；尚未更新生产锁或配置、尚未 apply。Lego 候选已校正为线上 5.3.1-r6。

- 固定 Immich Node 补丁测试 19/19 通过，Authentik 固定源码测试 35/35 通过，go vet 相关 Runner/PG/Immich/Casdoor Hook 通过。Casdoor 升级目录校正 current r11，r8→r11/r10→r11 路径门禁通过（全目录 24 条）；这仅证明目录有效，真实旧版升级仍须主机验证。

- b13 暂停前清单 28 个原容器，已全部停止；当前新 init 返回 ok:true，首次 apply 已启动 Samba/PG/Casdoor/目录事件/Valkey 并达到 healthy，Immich 后续阶段待验收。此为进行中进度，不计为套件通过；原容器恢复仍须最终核对。

- 新 CLI b13 公开检查已通过原生首管理员/普通 JIT、普通资料角色/anchor 写保护、本地/密码/link/unlink 入口限制、软删除及邮箱/并发绑定场景，以及真实上传后的重复 apply。重启、撤权、升级与恢复仍在执行。
- 已生成固定公开镜像集合 production-fixed-images-aa1944a-20261008.tar，1,214,940,672 bytes，SHA256 8086eec867d219be21805a3311d4ed67ba3a8a22448e19aec8767d62e8b5c008，root 私有归档；生产 Docker29.7.2 的五个候选标签此前均不存在。只加载镜像以准备部署，不以此宣称已 apply。

- b13 真实重启及五项自动 Samba/Casdoor 撤权通过；升级前只读 plan 正确列出 Casdoor/Immich 与完整停启范围。扩展维护与恢复继续执行。
- 新版生产备份首次 dest_not_exist，补建 root 0700 目的地；第二次拒绝 --no-stop（postgres_backup_quiesce_required），未创建备份。改用原生停写流程重试，未绕过门禁。此前原 CLI 的外部停写 copy 备份保持历史记录，不用它替代新版匹配镜像恢复材料。

- b13 最新 CLI 真实 0.8.1→0.8.2 受控维护通过；升级前后只读 plan 都列全消费者/停启范围并保持状态不变。普通角色 HNSW、媒体与另一共享 Consumer 保留。全 workspace 备份/恢复及故障注入仍在执行。
- 生产新原生停写备份被 image_capture_failed 阻止：冻结制品中未运行的 Nextcloud Talk 与 PG Adminer 镜像缺失（18 个声明服务核对）。Adminer 从已有隔离缓存补齐；Talk 固定镜像待取得，不降低恢复材料检查。备份失败未修改生产配置或业务数据。

- b13 ANAS 一致备份已通过，包含数据库/媒体/配置/Secret/实际镜像归档；全工作区真实恢复继续核对业务。
- 本任务既有公开中继的反向 SSH 已断开（远端回环端口消失、本地代理健康）；恢复相同 21083→21084 转发，未改生产代理。Talk 固定上游 digest 2b9a7d12d3e644b90c1fa6c7e73da0aa083719d64692bf40a62baaad3c2aebd1 已下载并映射到冻结标签；Adminer c1ff0afec425378c4f8df82f816dec683c2fe2cc04284c122a5a892ee589012d 从已有隔离缓存取得，均只加载生产镜像缓存，未启用服务。原生生产备份 r4 重试中。

- 新版生产原生 copy 备份 r4 创建成功：20261008T130652Z-d04a2034，snapshot 20261008T125655Z-83ac843c；报告 transferred_bytes=1,365,031,893，含镜像元数据的目的地实际约 3.4GiB。原容器外部暂停期间执行，未使用 --no-stop；started 12:56:43Z / finished 13:13:00Z，CLI 停写计时 609s。完整性 verify 结果待记录，不以创建成功声称生产恢复通过。
- b13 全 workspace 实际恢复已通过：两消费者、身份、原件媒体、相册、配置/Secret 与镜像一致。旧恢复点/维护失败/SIGKILL 仍待验证完成；原 28 容器尚在测试暂停窗口，finally 恢复尚未执行。

- 生产 20261008T130652Z-d04a2034 原生 backup verify 通过：checked=1，problems=[]（progress 前缀用最终 API 信封解析，原始文件保留）。只证明完整性；尚未对生产数据执行恢复，不宣称生产恢复验收完成。

- b13 维护完成后注入失败，实际 start/restart/不同候选 apply/旧 rollback 均被 postgres_recovery_required 阻止；匹配旧快照恢复 18.4/0.8.1 并核对媒体/HNSW/另一消费者通过。匹配新备份恢复及 SIGKILL 精确重试继续执行，尚未作最终通过结论。
- 服务器磁盘曾仅剩约 7GiB，未开始生产 apply。核对主 Docker、旧 Casdoor 测试 Docker 和本轮 Docker 的全部运行/停止容器挂载，确认无 b12 工作区引用后，整理本任务已完成的运行副本；保留 b12.backups、b12.reports 与私有配置/部署元数据。已清理三个可重建的公开镜像运输 tar，释放 1,337,881,600 bytes；公开镜像仍按精确 ID 缓存，生产备份和恢复点未删除。证据 completed-public-image-transfer-cleanup-20261008.json，运行副本清理仍待完成。
- b12 运行副本清理完成；配置/部署元数据归档 completed-b12-metadata-20261008.tar.gz（root 0600），原 b12.backups 和 b12.reports 均保留。磁盘可用约 21GiB，生产工作区及两个生产备份未删除。
- b13 在旧恢复点成功恢复后，再通过 ANAS 恢复匹配的新版完整备份；18.4/0.8.2、媒体/HNSW/另一共享数据库及精确镜像全部核对通过。现转入真实 SIGKILL 中断与原始恢复点精确重试；原容器最终恢复尚待执行。
- b13 中断证据确认 cli_exit_status=-9；实际维护完成时 vector=0.8.2，运行集合仅 lego/postgres/samba_dc/traefik，Casdoor/Immich 未提前恢复。冻结候选 20261008T142013Z-c2fc558e，冻结 Hook SHA256 12c3e97197d1f6b906ebfebf0289d2b553aaf1c074e88c22ade35452b061cb20；证据 extension-crash-processes.json。中断后守门及精确重试仍在验证。
- b13 真实 SIGKILL 后持久屏障及精确候选重试通过；四类操作仍被禁止，原恢复点 20261008T142143Z-eaaf94a0 保留且再次 pin/verify 成功，重试后业务与普通启动核对通过。最后一次匹配新版全 workspace 备份恢复、恢复后的自动撤权以及原 28 容器最终恢复仍待完成。
- b13 中断重试后的匹配新版完整备份恢复也通过，媒体/HNSW/另一共享数据库与精确镜像核对一致；17 组公开检查已通过。恢复后的五种自动撤权、套件最终 report/退出码和原容器恢复继续执行，尚未宣布整轮套件完成。
- 完整本地 Runner 回归未通过（86.252s）：三个复制备份测试遇到 macOS rsync 不支持 -A；本任务 CLI 维护重试/PG 重新加入测试触发新 master 的本地 Linux 文件系统限制。保留 latest-master-full-runner-local-20261008.log，不以此声明完整 Go 门禁通过，不跳过既有安全检查。finance 的 Linux/Btrfs 定向回归与真实 b13 维护重试结论分别记录，不能相互替代全套回归。
- Linux/Btrfs 完整 Runner 复验通过（120.683s）：umask 022，公开模板/服务 run 脚本/两份身份 fixture/模块技术文档补齐（84 文件，tar SHA256 862348b2834239c073a08b6e42731d9d0428b97109b7eb217fa88354764632c6）；独立公开源码副本建立仅用于模块打包的 Git fixture，未传原仓库 .git、未提交任务代码。证据 latest-master-runner-full-fixtures-20261008.log；保留此前缺文件、权限与平台失败记录。
- b13 最终 report.status=passed、17 checks、cleanup.containers_stopped=true，恢复后的 Casdoor 自动撤权五类 disable/remove-app-group/delete/logout-first/admin-role-loss 全部通过，test_exit_code=0。原 28 容器均按原镜像启动；Nextcloud/Collabora 最终健康检查与 restored=true 尚待确认。报告 /data/anas-immich-workspace-c8e14b13.reports/report.json；原 workspace 及 2GiB 完整备份仍保留。
- b13 维护窗口最终 restored=true、restore_errors=[]；原 28 容器按原 ID/镜像全部恢复健康，套件 test_exit_code=0。生产准备首次 config import 被 config_import_failed 拒绝：PG bundle digest 与旧锁不同；尚未 apply，失败未导入配置。采用显式 native lock 更新当前模块后再 import/lock/plan，未绕过执行代码信任门禁。首次证据 production-prepare-aa1944a-20261008，重试 r2 尚待记录。
- 生产准备 r2 的 pre-import-lock/config-import/lock/plan 全部 ok:true；Secret 文件哈希未变。计划共享 PG 消费者为 casdoor,immich,nextcloud，停启范围为 lego,traefik,samba_dc,postgres,casdoor,eturnal,nextcloud,collabora,immich。固定版本 PG18.4-r4/Casdoor3.143-r11/Immich3.2.4-r1；保持 Nextcloud34.0.2-r10、Samba4.23.6-r12、Collabora26.4.2-r6、Lego5.3.1-r6 和其余线上设置，保留 global.temp_path。机器学习关闭，并发 1；尚未生产 apply，证据 production-prepare-aa1944a-20261008-r2/summary.json。
- 已启动正式 native apply（临时任务 anas-finance-immich-apply-aa1944a）；原生产应用按计划停写，自动匹配镜像恢复点 20261008T152630Z-5f70d61c 完整元数据已写入。生产候选后续启动、特权维护和消费者验证仍在进行；不能据此宣称部署通过。私有证据 production-apply-aa1944a-20261008。
- 正式 native apply 返回 ok:true、原生退出码 0；活动部署 20261008T152341Z-38dd538b，previous 20261007T144823Z-5bceb9fb、runtime_status=running。执行记录脚本 r1 错把 api_version 当作首字段，造成 ok:null；已按完整原生信封修正摘要并保留 summary-parser-r1.json，未重复 apply。现有 Nextcloud/Collabora/Casdoor 等已健康，Immich 首次健康及普通角色/扩展/OIDC/媒体验证继续执行。
- 生产只读 smoke r1 健康等待失败：脚本误把 Compose 明确声明 service_completed_successfully 的 anas_finance_samba_dc_events_init（Exited 0）作为常驻服务；保留 production-smoke-aa1944a-20261008.console。核对实际 Compose 和项目/service 标签后，只接受此精确任务正常退出，其余常驻服务仍须运行健康。全部 16 个常驻服务随后确认健康，Immich 无重启；首次 geodata 导入与 worker 连接波动、约 3.5GiB swap 使用已观察到，不宣称 4GB 支持。复验与原生 OIDC/媒体验收继续执行。

### 2026-10-09：生产数据库验收及首次登录阻塞

生产只读 smoke 复验通过：Casdoor、Immich、Nextcloud 的实际 TCP 应用角色均无超级用户、建库或建角色权限，错口令均拒绝；trust 规则为零。扩展为 vector 0.8.2、cube 1.5、earthdistance 1.2，PG 180004、preload 为空；OIDC 开启且密码登录关闭。证据为 finance 私有 stage 的 production-smoke-aa1944a-20261008.json。

生产原生登录 r2 返回 HTTP400：OAuth profile does not have an email address。目录管理员具备 anas/Admins 与 canonical anchor，但 email 为空；Immich 用户仍为零，没有创建未绑定账号。证据 production-native-oidc-media-20261008-r2/summary.json；等待用户指定该账号邮箱，global.email 的服务联系用途不自动授权修改共享目录身份资料。尚未执行生产媒体上传，不能将部署健康算作生产业务验收通过。

最新 aa1944a/b13 的需求结论：IMMI-R-001—005 身份及入口服务器验收通过；R-006 显式 ML/并发配置通过；R-007 原生 API 照片/视频/缩略图/相册通过，生产邮箱阻塞与手机验收保留；R-008—009 最新服务器退出路径与历史固定镜像两角色桌面退出证据通过，手机待验；R-010 五种自动撤权在首次及最终恢复后通过；R-011 repeat/restart 通过；R-012 匹配全 workspace 升级、失败、SIGKILL 精确重试和恢复通过；R-013—014 文档及公共要求复用保持完成。M2/M3 与 developing 状态保持，不能宣称 release。

- 收尾只读复验再次通过：活动部署 20261008T152341Z-38dd538b、16 个常驻服务运行，所有声明健康检查均 healthy，初始化任务正常完成。中英文文档构建 7.13 秒通过；Module/Contract 生成检查、718 项需求覆盖、56 项用例目录、需求/计划索引与 105 份文档状态检查及 git diff --check 均通过。邮箱问题仍未收到答案，未修改共享目录账号资料。


## 2026-11-02 发布标准复核

评审基线：`master` `6e6a777ed6e9765ad2aca4222851b7a5ed1dd4ac` 加本轮评审工作树，immich `3.2.4-r2`；目标为 manifest 既有范围的 release、linux/amd64 与 linux/arm64。

当前结论：不通过发布评审，M2/M3 保持实施中。IMMI-R-007—R-009 的真实手机上传、后台备份和退出/撤权尚未验收，仍为强制项；不以网页/API 替代。

门户计划 §21.10/21.11 后续已取得 148/148 四方联动及 30/30 原生菜单通过，覆盖旧 IAM 父会话和另一浏览器保留；本计划开头及旧表中的网页退出反例保留为历史，不能作为当前未修复结论。Casdoor 当前失败重试队列反例仍会影响目录撤权可靠性，IMMI-R-010 的历史健康组合通过不等于该故障路径通过。

本轮 Hook、静态 Compose、双架构 hook bundle、固定源码补丁 19/19 通过；workspace harness 36 项执行，35 通过、1 项 macOS 平台跳过。本轮未运行真实 Immich 容器、恢复或手机。下一步修复 Provider 故障路径，以同一正式候选补手机及当前组合发布门禁；不把资源运行方式的后续计划扩张为本版新阻塞。

本轮未发布 bundle 的源码上下文 `sha256:f4ba2cbd8419aac4a2621be56c245c2c7ef3a11d92bc1b253a8f4627cdf31176`，内容 `sha256:521496ef05c58642417353f58dd55d7b24a94b9e7484f99c22fb3ca66c7f905c`，tar SHA-256 `a81d0161b39ced4639fed95fc256bbb10f65240ca76d70e0aece9ff96ec41356`。由 `package-module --platform all` 生成；内容包含双平台 hook，不代表容器构建/运行验收。该输入基线不含随后本轮计划及链接整理。

审查发现与后续顺序见[七模块发布评审](../../../../dev-docs/reviews/2026-11-02-seven-modules-release-readiness.md)。本轮原始日志、反例及包保存在 `/tmp/anas-release-review-20261102/`；它是本地临时证据，不是共享耐久归档。关键撤权及传密代码清单 `reviewed-source-sha256.json` 的 SHA-256 为 `e0dd189514427f3378318ccec68393c8c92a6656668a92203f90358f0955c8c2`。未执行本轮真实服务器 E2E，也未将历史通过自动计给当前候选。
### 2026-11-03 当前验收驱动的传密边界

本轮待执行的完整 Casdoor/Immich 驱动不再通过 Docker `-e PGPASSWORD=...` 参数传入数据库密码，而由容器 shell 从 stdin 读一行后交给原生 psql；SQL 使用其后的同一 stdin。目录测试建号保留原生 `samba-tool` 的认证与审计路径，省略密码位置参数，经 stdin 回答两次原生密码提示。28 项驱动单元检查通过，新增参数不含测试密码与原样 stdin 的反例边界；真实 finance 全矩阵仍未执行，不把驱动单元测试当作应用验收。


### 2026-11-03 本轮传密驱动与夹具回归

继续收紧测试驱动的进程参数边界：HTTP Bearer、Cookie、API key及带凭据URL均经curl配置stdin；请求正文使用0600临时文件，成功和异常均删除；原生multipart上传的token同样移至stdin。新增反例验证这些虚拟Secret不进入argv、正文原样传递与权限、失败清理和上传边界。原生curl解析带引号URL/header并读取精确文件内容的检查通过。

最初的40项测试遇到本机旧GOROOT路径失效；使用实际Go1.26.10后又准确暴露旧测试只编译main.go、遗漏当前credential.go。现将真实Hook非测试伴随源码一起编译，三种故障Hook编译与暂停/释放判据回归通过。最终40项：39通过、1项原有macOS平台跳过；不把跳过当成Linux主机检查通过。测试日志 `/tmp/anas-release-fixes-20261102/immich-harness-current-1103.log`。产品运行代码未因这次驱动修正改变，完整当前Casdoor/Immich组合仍待真实执行。

公开源码增量41为9文件/68019字节，SHA-256 `446e17f621207c91e248e839cae88a4afb53f8fba019688ded5e8b36b34ba535`，已传至既定finance任务目录并校验。双语README/技术源文档的旧“手机是本轮发布阻塞”表述已按用户确认纠正，未改历史测试为通过。


### 2026-11-03 非手机整栈验收的第二隔离环境

IMMI-R-007—R-012 的当前完整非手机 E2E 尚未通过。本轮已在 finance 创建独立空测试
Docker/containerd，与保留原数据的 LLNG/Nextcloud f 工作区分离，避免为满足测试脚本的
空 daemon 前提删除原验收数据。结果 `full-stack-isolation-1103-result.json` 通过（40.42秒）：
netns `anas-release-full-test-1103` 在 mount holder 前创建，实际 inode 4026534277；
Docker socket `/run/anas-release-full-test-1103.sock`，数据根
`/data/anas-release-full-test-1103/docker`，入口10.253.43.2，初始容器0。
仅验证隔离基础设施，不计作 Immich 功能验收；没有修改全局 binfmt 或默认 Docker。
完整套件仍需正式 Casdoor 当前14补丁镜像、当前 f2 PostgreSQL 与修复后的 CLI；
受管 SCRAM/vector0.8.1 镜像是受控迁移测试夹具，不冒充已发布的历史 ANAS 制品。
本轮手机验收继续按用户确认排除，其他既定标准不缩减。


### 2026-11-04 完整非手机套件接续

当前 Casdoor14 正式双架构构建及新 CLI 的 PostgreSQL 三入口/恢复验收均已通过，
具体制品和归档摘要分别归 Casdoor 与凭据轮换计划。Immich 运行构建上下文与原机
`source/modules/immich/immich` 逐文件一致，已缓存的固定镜像为 d72f129694df 前缀。
新的完整套件控制器 `immich-full-controller-e-1104.py` 已在 finance 排队：先要求第二空
namespace 的严格预检通过，受管 SCRAM/vector0.8.1 测试镜像通过，并等门户 ARM
原生测试结束以避免资源叠加；再导入精确候选与固定 mirror，执行原有完整
`immich-casdoor-workspace-e2e.py`。仅对 new-init 后的公开 Go 缓存作 reflink 预热，
不改变验收逻辑。全部新建账号/会话和私有报告留在 finance，不传回 Mac。
结果为任务根目录 `immich-full-controller-e-1104-result.json`，功能报告将位于
`/data/anas-immich-workspace-1104a1b2.reports/report.json`。排队、镜像准备与预检均不计作
IMMI-R-007—R-012 通过；全部适用项通过前不发布。


预检准备失败保留：A轮工作区名不符合原脚本的fresh hex命名守卫，B轮缺少脚本要求的
ANAS_UPGRADE_NETNS_PATH；均在创建工作区/应用前拒绝，不能算功能失败或通过。
C轮使用 `/data/anas-immich-workspace-1104a1b2`，明确选择同一实际 netns，未修改守卫。

C轮严格namespace/daemon守卫通过后，公开ghcr.io/github.com HTTPS预检发生curl35
传输失败，未启动应用。D轮仅对curl35/56/超时作最多三次预检重试，TLS证书校验与
所有功能断言保持不变，结果为 `immich-full-preflight-d-1104-result.json`；不将连接失败
归为功能通过。A/B/C各轮私有预检日志与失败结果均保留在finance任务根目录。

D轮三次预检均因curl35结束（22.23秒），完整控制器随之前置失败退出，
`immich-full-controller-d-1104-result.json` 为失败，尚未创建/执行完整应用栈。
当前阻塞为隔离环境到公开依赖端点的TLS可达性；不得把完整套件描述为已在执行。
门户ARM目标测试和受管旧vector镜像构建仍是独立后台任务。

后续诊断：两个专用namespace对GHCR的HTTP/1.1 HEAD均返回405且curl退出0；默认连接
发生TLS35。E轮仅通过私有PATH wrapper把原脚本两个固定公开HEAD请求切换HTTP/1.1，
其他curl/API调用完全透传，保留TLS证书校验；未修改产品、命名空间守卫或功能断言。
当前预检/控制器分别为 `immich-full-preflight-e-1104-result.json`、
`immich-full-controller-e-1104-result.json`。E轮结果须独立核对，不覆盖D轮失败记录。

E轮公开预检仍curl35，三次/23.07秒，控制器前置失败结束；尚未运行完整应用栈。
当前两个独立后台任务仍为门户ARM目标套件和旧vector测试镜像构建。

最终端点定位：第二namespace内GitHub在HTTP/1.1和限制TLS1.2时仍curl35，
而GHCR的HTTP/1.1可达；因此E轮尚未通过，不能宣称完整套件已启动。
后续先解决GitHub公开输入预检连接问题，再重新执行所有守卫和完整套件。

2026-11-04接续：门户ARM64原生238项与受管SCRAM/vector0.8.1夹具均已通过，
不再是等待项。后者manifest `99339dad11dc2b279282093e5226a4b806ca9bec241cb0b29ca5bc1b6ed10413`，
归档120119808字节、SHA-256
`f13abf7eff1c9f4e92290554ffa3d129a5a3e13e1db95dfefb21344df07014f6`；
实测管理员哈希和全部HBA均SCRAM、扩展版本0.8.1、临时凭据与探测容器清理通过。
结果 `postgres-managed-vector081-b-1103-result.json`（3664.47秒）；仍是测试夹具，
不是历史正式发布制品。

用户指定使用ln的20001代理。只读定位确认该端口为Shadowsocks，HTTP/SOCKS直连
不适用；未修改ln现有容器。读取并向finance传输该端口客户端口令的命令被自动审批
拒绝，理由是端口指定尚未明确授权凭据提取/传输；已向用户请求此项具体授权，
该命令未执行。完整非手机套件仍未启动，既定功能断言与空daemon守卫未改变。

用户随后明确授权本次读取、向finance传输和临时使用20001的接入口令；该项阻塞解除。
仅提取该端口所需字段，经SSH直接写入finance的0600文件，不显示、不落盘到Mac；
复用ln现有公开V2Ray5.41.0程序，在第二namespace回环启动专用客户端，限制公开HTTPS、
拒绝私网/测试域及其他端口。未修改ln现有配置或容器。只为原空测试Docker单元增加
临时回环代理覆盖；旧测试及默认Docker不变。

F轮严格预检一次通过（8.14秒），GitHub HEAD为200、证书校验为0；原空daemon、
真实Btrfs、namespace inode、同源CLI/helper与固定版本守卫全部保留。
结果 `immich-full-preflight-f-1104-result.json`，日志SHA-256
`72f6088c024375541a12aa8f9b5825d51141ca3781ba94ec198ae55b53ec68de`。
SSH连接在命令结束时返回255，但原机结果明确预检退出0且passed/finished均true，
已独立读取核对；未凭连接状态重复操作或假定功能通过。

控制器 `immich-full-controller-f-1104.py` 已启动导入精确镜像，再按既定catalog摘要
准备公开mirror，并等待PG ARM旧迁移B轮结束后运行原完整非手机断言，以免叠加内存
压力。原始应用套件、工作区与报告位置不变；目前镜像准备不计IMMI-R-007—R-012通过。
控制器finally调用 `immich-proxy-cleanup-1104.py`，停止专属客户端、删除0600口令、
移除临时覆盖；只在该空测试daemon无容器时重启以清除代理环境，失败现场容器则保留。
清理结果须独立核对，不提前记为已完成。

PG ARM旧迁移B轮已通过，等待条件解除；当前套件仍在准备固定公开ML镜像，因备份覆盖
声明但未启用的服务，不能用关闭ML跳过该制品。两个已有镜像缓存中未找到同一官方摘要，
继续经获准代理拉取；准备阶段尚未创建新workspace，不计应用验收通过。

当前入口存在测试结果缺陷：基础cleanup在停止失败/仍有容器时记录error后返回，旧main
只处理异常，可能在业务通过后仍退出0。现补齐cleanup.error与containers_stopped判据，
静默失败或缺少停止确认均退出非零、status=failed并标记cleanup阶段；不覆盖先前业务
失败阶段。三分支CLI/真实报告文件回归通过；完整驱动41项为40通过、1项原有macOS跳过。
日志 `immich-harness-cleanup-all-b-1104.log` 留本机任务目录，不冒充服务器功能结果。
四文件公开源码包 `release-source-immich-cleanup-1104.tar.gz` 为29243字节、SHA-256
`ec24de2d672866baec19e3a9eb52703f23026583cd80852258c9a92f02d86d19`，已传finance。
F轮子驱动在启动前安装同一更严格判据，SHA-256
`a6f761255301fd9b04a2e04674c657c625acd7a8f3d2e7beeeea368bc4488c76`；
固定h运行源码与应用断言未改。最新需求/用例检查通过34文档、1082项、23主题259用例，
双索引check通过。

F轮最终失败于 `new-apply/config_invalid`，未激活deployment，不能记任何业务验收通过。
只返回预设类别的诊断和独立公开源码编译探测确认：私有Module夹具仅复制go.mod/go.sum与
contracts，却漏掉Samba Hook所需的仓库internal源码。原F工作区、报告与失败日志保留在finance；
`immich-proxy-cleanup-1104-result.json` 实测客户端停止、0600口令删除、临时覆盖删除和空daemon
代理环境清除全部通过。此前“镜像准备中”为历史快照，最终12个固定镜像已完整缓存。

测试驱动现把同源internal与contracts一起复制，并在重复夹具创建时逐文件比对，拒绝共享源码
漂移。新增真实Go编译回归及漂移拒绝断言；完整驱动42项为41通过、1项原有macOS跳过，日志
`/tmp/anas-release-fixes-20261102/immich-harness-shared-source-b-1104.log`。初轮缺少最小夹具目录
的单元失败保留，不混作功能失败或最终通过。S3-T-001仅因复用同一工具文件而刷新实现摘要，
其协议/恢复断言未改；需求/用例门禁通过34文档1082项、23主题259用例。

G轮公开增量包 `release-source-immich-shared-g-1104.tar.gz` 为56484字节，SHA-256
`a35883c3481022819cd74ee514eecf3a6083d61105a243ea8ffbf3376f5ce3ca`。
finance新副本 `/home/whl/ac1104g` 的3406文件逐一核验，基于h公开源码摘要
`935a7cda36b252db1a1e4defb755acb8ca4cb7b693b7335ffe726b169ba7f5a0`，
只覆盖公开测试/夹具说明，产品源码、候选CLI和镜像未改。公开Samba Hook离线编译在补齐internal
后通过（63.94秒），结果 `immich-public-compile-g-1104-result.json`；不读取私有配置或错误文本。

G控制器 `immich-full-controller-g-1104.py` 已启动，先重跑严格预检、核对12个缓存镜像及mirror
源摘要，再进入全新 `/data/anas-immich-workspace-1104c3d4` 执行原完整非手机断言。
仅复用公开Go依赖下载缓存；独立失败F现场不删除，原业务、安全、迁移及恢复判据不减。
依用户既有授权重新临时使用ln20001客户端，finally负责停止、删除口令和移除覆盖；
最终结果与清理状态须独立读取，不提前计IMMI-R-007—R-012通过。

G轮实际仍在new-apply配置校验时失败，0项业务检查通过；不是产品安装成功。
根因是Core配置校验在新的临时根中源编译，独立于workspace预热缓存，因而仍尝试公开
Go依赖下载。既有共享源码修复已通过公开离线编译，不撤销该修复；G失败现场继续保留。
`immich-proxy-cleanup-g-1104-result.json` 确认专属客户端停止、0600配置删除、覆盖移除、
空daemon代理环境清除全部通过。原始错误/日志留finance，只回传预设类别，不读取或回传
配置明文、SecretStore或测试会话。

H轮使用现有GOPROXY_URL配置指向finance的公开Go文件缓存，不改Core环境隔离或产品依赖，
不新建代理服务。全新HOME/GOMODCACHE的最小校验构建通过37.89秒，结果
`immich-public-fileproxy-h-1104-result.json`；此结果只验证输入可用，不替代应用测试。
`immich-full-controller-h-1104.py` 10.42秒严格预检通过并重新核对12个镜像，已进入
`/data/anas-immich-workspace-1104e5f6` 的完整非手机套件。基于同一ac1104g公开源码和h候选
CLI/helper，原功能断言未改；最后必须独立核对完整结果及临时代理清理。

2026-11-05接续：H轮已实际创建整栈，最新只读状态显示Immich、PostgreSQL、Casdoor、
目录watcher、Samba/anchor、Traefik、Valkey健康；Immich无重启/OOM，服务已监听。
仍等待原生身份、媒体、目录、升级与恢复阶段，不据健康状态计业务验收通过。
网页双角色驱动 `immich-browser-h-1105.py` 已准备但未启动，固定原有公开Playwright入口，
仅给副本添加两个自有HTTPS origin的网络约束；虚拟账号/会话在finance生成和使用，
不新增向Mac导出管理员凭据。将独立验证CA、精确运行镜像及两个角色的原生UI/退出。

另核对实际调用链：完整Casdoor workspace入口覆盖真实身份、目录及恢复，不自动调用
`modules/immich/tests/container-e2e.sh` 的所有签名负例/4MiB AOF满盘或独立compiled repository
竞态入口。它们仍属既定非手机范围，未豁免。已准备串行驱动
`immich-native-fixtures-h-1105.py`，复用同一固定Immich/PG候选及公开测试源码，结束后核对
原有容器/镜像/挂载、volume和network均不变；未执行，不借历史36项计当前通过。
ARM正式Dockerfile及目标aarch64 Node19项补丁回归驱动 `immich-arm-build-1105.py` 亦已准备，
当前只完成本机同源Node19/19回归；不在workspace恢复/停写事件采集期间并发启动辅助容器。

同一ac1104g公开测试驱动在finance原生Linux补验42/42通过、零跳过（26.23秒），
包含真实/proc和独立Hook进程组SIGKILL边界，实证无关测试进程不受影响。
结果 `immich-harness-linux-1105-result.json`，日志 `immich-harness-linux-1105.log` SHA-256
`75af8d68a72b5c0d8a0d10b112e0eeeadbc2d052e4b018d1e1ba51c7b4c2b855` 留finance任务根。
H轮截至最新查询已通过首普通访客拒绝/管理员及普通JIT、Casdoor普通profile不可改目录权限或
锚点、本地建号/改密/link/unlink/global-unlink控制器拒绝；其余业务仍执行，不据此关闭M2/M3。

上述公开源码增量、42项Linux原生回归、发布修订规则原生回归及F/G代理清理回执已原地归档：
finance `/home/whl/anas-release-test-20261102/archives/20261105-immich-harness-revision-rule.tar.gz`，
15文件、241423字节，SHA-256
`8c1d55a896695fb972b7d99fc7f72fa9fe7e26fb28a844f6d449348e9587bbda`。
不含临时代理配置、测试账号、会话、运行配置、SecretStore或私有业务日志。

### 2026-11-05 身份夹具主邮箱冲突及续测

H轮最终未通过（2324.70秒）：已通过的三项初始检查保留，身份阶段等待指定邮箱未收敛。
只读实测确认4个案例用户已导入，Casdoor未见changed邮箱，Samba mail已回到原始用户名
派生地址；是系统主邮箱校正恢复了故意修改的输入，不能据此认定Casdoor同步缺陷或计通过。
尝试中止等待时信号赶上了自然失败后的清理，停止调用被打断，9个服务仍运行；此轮
cleanup失败保留。随后同一固定CLI原生stop重试55.60秒通过，全部容器移除，配置、Secret、
数据及镜像保留。空专用daemon重启清除H遗留进程代理环境，0600代理配置此前已删除；
`immich-native-stop-h-retry-1105-result.json`、`immich-empty-proxy-reset-1105-result.json`
独立确认。手工删除驱动因仍有运行容器在守卫处拒绝，未删除任何容器；后由原生stop完成。
既有容器引用守卫保持原样。

修正仅限测试输入：四个真实假账号锚点全部生成并导入后，在邮箱连续性/冲突/软删除
案例期间暂停本workspace的samba_dc_anchor；Samba审计、Casdoor watcher及原生OIDC不变。
按容器名、固定ID和Compose工作目录限定归属，finally恢复同一sidecar，成功、失败和中断
均记录恢复结果，恢复失败不得计通过且保留先前业务异常。三项新增回归覆盖所有锚点就绪
后才暂停、外部/已暂停容器拒绝、异常恢复及首因保留。最终45项本机44通过、1原macOS跳过，
finance45/45、零跳过；46项临时清理兼容方案未采用，不作为最终源码基线。

公开4文件包 `release-source-immich-mail-i-1105.tar.gz` 为30489字节，SHA-256
`1650480ddb1a509557c995d381039fe9a784052deb6406e5ce92b7c9b1156344`。
新副本 `/home/whl/ac1105i` 逐文件核对3406文件，叠加原h/G公开基线，仅测试代码和说明变化，
产品源码、CLI/helper与12个候选镜像不变；双语夹具说明同时按实际调用链改为当前Casdoor入口。

`immich-resume-identity-i-1105.py` 从保留H工作区的失败身份阶段继续，并执行之后全部媒体、
目录、受控扩展升级、失败/SIGKILL保护及整栈恢复，不重复已通过的三个初始检查。
先核对H三项结果、CLI/helper摘要、所有公开源码、旧/故障Module副本逐文件内容及12镜像，
再原生start；报告明确scope及前置H基线，H失败不改写为通过。
续测报告 `/data/anas-immich-workspace-1104e5f6.reports/resume-i-1105/report.json`，
控制回执 `immich-resume-identity-i-1105-result.json`；该轮仅用已校验本地缓存，不创建代理凭据。
网页、独立签名/满盘/竞态和ARM正式构建仍须在续测完成后串行执行，不据准备计通过。

I续测628.32秒失败，0项后续业务通过：公开源码位置核对为第一次`/api/oauth/authorize`
的状态断言，邮箱尚未改写，不能据此宣称主邮箱输入修正已完成实机验证。
本轮sidecar暂停及finally恢复均真实执行并记录成功；原生清理通过，未创建代理凭据。
实际I执行源码为已通过45项Linux回归的1650480d基线。

J修正续测入口补回默认完整入口已有的HTTP就绪等待，再以原普通账号走真实OIDC并
核对原user.id后进入身份案例；仍待结果，不提前认定上一轮只是就绪问题。
正式驱动只新增授权失败时的HTTP状态/响应类型记录，禁止保存原始错误内容；回归验证
只记录503和JSON布尔值，不记录私有消息、token或URL。最终本机46项45通过、1原macOS
跳过，finance46/46零跳过（12.74秒）；对应`immich-harness-linux-j-1105-result.json`。
2文件公开包`release-source-immich-authorize-j-1105.tar.gz`为17771字节，SHA-256
`0c4dc9e1a763e2b6696ebed7235b3359dfe8b23ac62cabd84497fad3bedfdf65`，
新副本`/home/whl/ac1105j`仍3406文件，产品源码/镜像及CLI不变；容器清理守卫未放宽。
`immich-resume-identity-j-1105.py`已启动；报告为原H reports下`resume-j-1105/report.json`，
控制回执`immich-resume-identity-j-1105-result.json`。首轮H三项通过与I/J结果继续分别保留。

J续测1542.60秒失败，原生普通账号就绪探针、邮箱变更后同一user.id断言已执行通过；
公开源码定位失败在`identity_mail_cases`的不同锚点邮箱冲突断言（原第173行），
并发callback、软删除、媒体和恢复尚未执行。原机只读计数确认Samba故意变更的邮箱
保留并已进入Casdoor，订阅器健康且周期同步有成功计数。暂停sidecar同时暂停了标准化
事件发布，因此邮箱输入检查依靠五分钟周期同步，不能作为实时事件时延证据；
后续自动撤权仍必须在sidecar恢复后单独验收。该轮finally恢复sidecar、原生stop、
未创建代理凭据均通过，H/I/J失败记录全部保留。

复核发现冲突夹具使用变更前邮箱，没有证明原账号仍占用它。K改为先读取Immich
原生账号当前邮箱，并限制为本案例原地址/变更地址之一，再向不同锚点设置该地址；
先后读取绑定数量，要求HTTP400、无accessToken、无新绑定。没有更改产品行为或
放宽拒绝断言。新增回归覆盖原生邮箱保持原值/随登录更新两种情况，并拒绝成功响应、
错误响应夹带令牌或产生绑定。本机47项46通过、1原macOS平台跳过；Linux实测另记。
4文件公开增量`release-source-immich-conflict-k-1105.tar.gz`为31151字节，SHA-256
`b093d866254622a3a95a807ec4fcb43c529172de30187797d564c6842f324365`。
副本`/home/whl/ac1105k`仅叠加测试与说明，产品源码、CLI/helper和12个候选镜像保持。

finance K基线47/47、零跳过，11.25秒；原机单元日志SHA-256
`05ff143ab3169e1c962d3e812d264fdeab1f111bdec74356042cc0065d39fffd`，
回执`immich-harness-linux-k-1105-result.json`。K业务入口启动后复核发现续测包装遗漏了
原H入口的Go PATH/GOROOT/cache和`ANAS_UPGRADE_NETNS_PATH`；系统默认PATH无Go。
在身份阶段开始前核对本任务unit、PID、cgroup及固定脚本后发送一次SIGINT，119.26秒
结束，finally原生stop通过，未进入邮箱修正实机断言，不计业务通过。
`immich-abort-k-env-1105-result.json`与K控制回执保留该环境失败。

L包装补回固定Go1.26.10、既有公开模块缓存、限额、恢复命名空间及内部noProxy，清除
不再需要的进程代理变量；启动前校验K正常清理和Go版本。仍使用同一ac1105k/47项
已测夹具，不改产品源码或原断言。`immich-resume-identity-l-1105.py`已启动，回执
`immich-resume-identity-l-1105-result.json`，报告为原H reports下`resume-l-1105/report.json`。
只有L全阶段及之后网页、独立签名/队列/竞态、ARM实测结果齐全，才可重新判断非手机范围。

I/J/K公开增量、3406文件摘要、原生45/46/47项单元日志及固定字段回执、L公开包装和
发布规则双语文档已在finance原地归档：任务根
`archives/20261105-immich-ijk-revision-docs.tar.gz`，31项、646842字节，SHA-256
`c8b059dd619bf35f2435743737aeff4b3c6fae70abb70d4ac49f1479224ae822`。
归档不含workspace配置、凭据或业务原始报告；后者继续只留各轮私有reports目录。

L轮964.37秒未通过，失败定位包装第52行及公开驱动login第51行：普通账号预探针的
首次`/api/oauth/authorize`返回502，未进入邮箱冲突复验。原生start回执ok=true，
现场10个容器中9个常驻服务均运行，具有健康检查的服务均healthy、无非零退出；受信任TLS features返回200，
oauth=true/passwordLogin=false/configFile=true。这些证据不能证明授权端点就绪，
也未证明502来自代理、进程重启或IAM发现链。L的正常清理和未建代理凭据均通过。

下一步改为窄诊断，不重试整套以掩盖失败。M固定同一CLI、ac1105k源码与镜像，原生
启动后分别请求外部授权端点与容器内原生2283端点，记录状态/耗时、重启/OOM/健康，
并在停止前把限定服务原始日志保存于finance私有目录；只返回预定义错误分类和
Traefik固定请求的状态/耗时字段。四次观察属于诊断，不计账号验收通过，不自动重试
原业务断言。公开脚本`immich-authorize-diagnostic-m-1105.py` SHA-256
`996d353833dbe17451dbd6fd594f1046d6ce2363ce269c226d4a5cd0ea6b5ef9`，
unit `anas-release-immich-authorize-diagnostic-m-1105`已启动；固定字段回执为任务根
`immich-authorize-diagnostic-m-1105-result.json`，私有证据在原H reports的`diagnostic-m-1105`。

L公开包装及固定字段失败回执、M公开诊断源码归档于finance任务根
`archives/20261105-immich-l-failure-m-diagnostic-source.tar.gz`，3项、5668字节，SHA-256
`f4268ead956aaec7390329c384a97420e641eba8b1d3d43c7c2af9ef34ac4eed`；不含私有配置或业务日志，
M尚未结束，归档不包含或预告M诊断结论。

M窄诊断完成，四次外部授权及四次容器内授权均201，外部耗时10.46/10.10/10.26/0.77秒；
未见应用重启或OOM，预定义日志分类均未命中，原生清理通过。不能由未复现反推L的502
已修复。启动阶段Traefik固定ping日志实际有107次404及最终1次200，无5xx；说明容器
健康并不证明外部路由已就绪，但尚无证据将L的502归为相同原因。

N只补续测前置：原生ping之后显式等未认证授权请求就绪，保留每次HTTP状态；成功响应
必须是本IAM HTTPS origin、原state/PKCE、精确redirect_uri及client_id=immich。随后原账号
登录和所有既定业务断言仍严格执行，不自动重试真实登录，不删L失败或降低判据。
原IMMI矩阵没有增加“启动阶段零404/502”的新标准，也未据此豁免任何原身份/媒体/撤权/恢复要求。
`immich-resume-identity-n-1105.py` SHA-256
`92c0563909aa5dc46158111bd525c7e85b546d324bab2d6063465cfb0de56090`，
仍ac1105k、47项已测夹具和相同产品/CLI制品；unit `anas-release-immich-resume-n-1105`
已启动，回执`immich-resume-identity-n-1105-result.json`，报告为原H reports下`resume-n-1105`。

M耗时841.13秒，清理通过；限定原始容器日志、固定字段回执、M/N公开包装已在finance
原地以0600归档：任务根`archives/20261105-immich-m-diagnostic-private-evidence.tar.gz`，
6项、19545字节，SHA-256 `274df08f6afff70b4b2740b688cf1fa821bc7d36288a54ccef5cad910ca6f82d`。
原始日志没有传到Mac；归档不含workspace配置或Secret Store。N的运行结果不包含在该归档中。

### 2026-11-05 N续测与独立邮件域夹具修正

N于1268.58秒失败，原生授权就绪及普通账号探针通过，邮箱变更后同一user.id断言已通过；
失败定位`verify_email_conflict`原第206行：原生账号邮箱不属于夹具按应用域猜测的两个地址。
尚未执行冲突账号登录，不能计作不同sub冲突拒绝失败或通过。正常清理、未建代理凭据均通过。

固定Samba调用链的`mailDefaults`默认取AD域，也允许独立mail_domain；夹具却使用照片应用
域建号和构造原邮箱，系统校正后该地址假设不成立。O改为从deployment manifest指向的
冻结Samba artifact读取`SAMBA_DC_MAIL_DOMAIN`，仅保存该字段，建号/改邮箱/软删除案例
共用此实际域；冲突仍须命中原生账号当前占用的原值或变更值，HTTP400/无token/无新绑定
判据不变。启动后先只读比较上轮实际邮箱与冻结邮件域、应用域，记录布尔值验证上述判断，
不导出邮箱、账号或anchor。产品代码、CLI/helper和候选镜像未变。

新增回归覆盖冻结继承artifact选择、非法域拒绝、应用/AD/独立邮件域分离及原值/变更值
两种原生邮箱。首次本机新增测试依赖了未安装PyYAML，改为JSON测试夹具的解析替身，
没有新增依赖或更改服务器解析；首次错误保留。最终本机48项47通过、1原macOS平台跳过，
finance48/48、零跳过，11.15秒；原机日志SHA-256
`fe2d04df11c8143e377d5cd335f6b449c4bff1bf9bfda7ac89ed12a816ba8813`，
回执`immich-harness-linux-o-1105-result.json`。
公开4文件包`release-source-immich-mail-domain-o-1105.tar.gz`为31921字节，SHA-256
`7f3eba8db8a0fd37db4014ac4f215016485939f91f03b100a4326d0e60404236`；
新副本`/home/whl/ac1105o`仍3406文件，除测试与说明外逐文件摘要不变。

初次O包装启动路径写错，进程未进入脚本，未产生业务回执；校验目标不存在且原unit
不活跃后，更正为实际脚本。记录`immich-resume-o-launch-path-1105-result.json`。
实际unit为`anas-release-immich-resume-o2-1105`，回执仍
`immich-resume-identity-o-1105-result.json`，报告在原H reports下`resume-o-1105`；
启动、身份及全部后续生命周期结果待完成，不据48项夹具回归关闭IMMI业务要求。

O2随后在进入Python之前被nsenter拒绝：旧挂载入口PID已不存在，未创建业务回执或私有日志。
只读核对发现原网络namespace及inode保持，当前专用Docker/containerd仍持有相同的私有
挂载namespace；新holder进程与引擎并非同一挂载namespace，不能只替换为新holder PID。
核验两引擎进程所属unit、共同非宿主挂载边界、原网络inode、原data root及空引擎后，
从当前Docker持有的边界进入，未重启服务或重建数据。回执
`isolated-runtime-entry-o-1105-result.json`；实际运行unit为`anas-release-immich-resume-o3-1105`。
O实机只读诊断已确认：原生邮箱匹配冻结邮件域、不匹配应用域，两域确实不同；随后
真实普通账号登录通过，进入身份与后续生命周期阶段。业务阶段仍未计整体通过。

已将独立验收按资源顺序排队：`anas-release-independent-after-o-1105`先等O结束且
cleanup=true，再重新核验当前Docker42/containerd共同的私有挂载/原网络/data root及无运行
容器，依次执行LLNG同进程配置投影探针B和Immich正式ARM64构建/原生Node补丁回归。
每步单独保存结果；LLNG探针必须清理成功才进入构建。应用业务失败仍保留，不能由构建
成功豁免；独立构建不要求业务先通过，避免一个失败阻止其他已授权子项继续执行。
本安排没有新增产品服务、依赖或验收豁免，原始日志均留finance；ARM结果不代表完整ARM应用验收。
控制回执`release-independent-after-o-1105-result.json`；公开包装SHA-256
`d49fcb58ac68ae1fb73bcf362917b8158ddc67176d8538afa95cd6ace5cd24cb`，
ARM驱动`immich-arm-build-o-1105.py`为
`7d149c93124868677298a7cc063e5ace02e3bb5a4f550a3c8e559208e34686f7`。

O公开源包、3406文件摘要、48项Linux单元日志、N固定字段失败回执、动态隔离入口回执及
后续公开驱动已在finance原地归档：任务根
`archives/20261105-immich-domain-o-source-tests.tar.gz`，14项、203862字节，SHA-256
`c3b6480d983b425562e9dd277fa6c3b2a25ccfdc98b571508f3d47800803769d`；不含workspace配置、
凭据或业务原始报告。O及后续排队任务的最终结果尚未包含在该归档中。

### 2026-11-05 O阶段进展及P测试输入清理

O已记录邮箱连续性/冲突拒绝、并发JIT、软删除绑定拒绝和repeat apply通过；后续重启、
五种目录撤权、升级及恢复仍待最终结果。O使用冻结ac1105o，未在运行中替换测试或产品。
这些阶段结果不能计作完整IMMI-R-007—R-012通过。

进一步核对冻结Samba调用链发现，主邮箱同步在修正前先验证全目录地址冲突；身份测试
故意制造的重复地址若未恢复，可能影响后续正常目录同步。这是测试输入清理缺口，
尚不据此断言O后续实机已经失败。P在暂停主邮箱工作进程的原有边界内，以finally逐一
恢复本轮四个新建测试用户的规范邮箱，再恢复同一容器；全部恢复均尝试，保留最初
业务异常，清理失败仍使测试失败。未改目录anchor、分组、删除状态或业务通过判据。
新增回归覆盖业务失败/成功与恢复失败/成功四种组合、恢复顺序及原异常保留。

本机49项48通过、1项原macOS跳过；finance49/49、零跳过，22.20秒，日志SHA-256
`949cfc080375a640bfce8190e480b6ca6399482c33ce092382bb5a6c124352dc`。
回执`immich-harness-linux-p-1105-result.json`；新副本`/home/whl/ac1105p`仍3406文件，
产品源码逐文件摘要与O相同，未启动P业务续测。公开四文件包32769字节，SHA-256
`b56b6a3b84b97421a178ecefaee3373d169648b6419973bc2a02f6dd99450ebf`。

排队ARM驱动执行前再核验专用BuildKit、Docker、containerd三者所属unit、相同非宿主
挂载namespace、原42网络inode、原data root及无运行容器。实际只读核验BuildKit
MainPID 200981仍持有原挂载4026534331及网络4026534339；不重启引擎。
更新驱动SHA-256 `0722e9095a476ecf578f5b9e4051a622f45d2a8c7c8d425abfd8f9e9a57ff082`，
原驱动摘要及原归档保留。公开P增量、完整摘要、49项Linux日志/回执及更新驱动已在
finance任务根原地归档`archives/20261105-immich-input-cleanup-p-source-tests.tar.gz`，
8项、198024字节，SHA-256
`1da5e59514f357effc54c4d9d759c980c20818015a9f3b602f87269e8766c553`。
归档不含业务原始报告、配置或凭据，不包含仍运行的O及排队任务最终结论。

后续Q已准备为串行队列`anas-release-immich-followup-q-1105`：等待独立LLNG/ARM任务
结束和O原生清理通过，再核验当前43引擎共同的私有挂载/原网络/data root及空容器集，
运行签名测试IdP的原生HTTP/WS/ENOSPC与已编译凭据竞争夹具。仅O真实Provider生命周期
通过时才接续Casdoor两角色Chrome；O失败时单独保留失败，浏览器不执行，独立夹具仍可执行。
浏览器仅在finance运行，凭据不传Mac；限制为两个本轮HTTPS origin，临时0600环境文件
逐次删除，最后通过禁用/启用原测试账号撤销会话并原生stop工作区。
脚本沿用既定业务断言，改用ac1105o、实际Go环境和动态引擎挂载入口，未注入P清理修复。

公开三脚本包`immich-followup-q-public-1105.tar.gz`为6875字节，SHA-256
`14fd173567bfa6a91376e13a68982ebd4f8cf8a34a12517b9b86f8ba1c168d21`；控制脚本
`df7cc9f9cde53e3a8947ade73d542707ee99d76e01cbb65d0df4ba170e3db01f`，浏览器
`df7c3bd88fdb74a3191e521c0808bab55dc1c325f5c42d1b7f13c49d9a7e8736`，原生夹具
`676b9b35997b2986feaaf44f4600bb459735482d957e4ac378a0b9fa82fccda1`。
回执分别为`immich-followup-q-1105-result.json`、`immich-native-fixtures-q-1105-result.json`、
`immich-browser-q-1105-result.json`。当前仅排队，未计任何业务、浏览器或发布要求通过。

O运行约4608秒时，restart核对也已通过；目录功能分项disable、remove-app-group、delete
已记录通过，logout-first/admin-role-loss、升级和恢复仍待执行完毕。对应IMMI-R-002/003/005
的身份子项、R-007的API媒体子项及R-011的repeat/restart子项取得当前冻结组合证据，
不关闭完整要求或把AOF/ENOSPC、桌面退出、恢复计作通过。

只读核验发现同一工作区的samba_dc_anchor仍运行、未暂停但不健康；经冻结公开源码常量
校验，其日志命中主邮箱地址冲突错误。Immich自身健康、无重启/OOM、无固定ERROR标记。
固定字段回执`immich-worker-input-diagnostic-o-1105-result.json`留finance，不含账号、邮箱、
配置或原始日志。它印证P输入清理修复的必要性；部分撤权功能通过不能被扩大为健康的完整
journal/subscriber事件链路验收。O不在运行中修复或替换，结果保持原基线。

Casdoor当前源码另有密码版本会话处理变更，R源码/双架构构建队列已独立准备，详见其配套
计划。下一轮完整组合应使用含P清理修复的冻结源码及对应新候选，重新验证目录工作进程
健康和全部既定非手机案例；不能继承当前O部分通过而跳过新增产品字节的验收。

已实际排队全新S：`anas-release-immich-fresh-s-1105`等待R候选构建完成且通过、Q结束和
O清理完成，再核验原43私有挂载/netns/data root及空容器集。先核对原12个缓存镜像，
仅将已验证R归档导入任务引擎并更新其Casdoor测试tag，保留旧镜像ID和旧工作区；不推Registry。
新路径`/data/anas-immich-workspace-1105a9c7`及reports必须不存在，随后从零执行同一完整
非手机套件，并在身份输入恢复、目录案例前后及最终恢复后检查全部有健康声明的依赖。
使用既有900秒就绪等待，目录撤权的300秒业务上限不变，没有加入新的更短验收时限。
全套通过并正常stop后，接续同工作区的两角色finance Chrome；Mac不接收管理员凭据。
Q的独立HTTP/WS/ENOSPC/竞争结果仅在Immich和PostgreSQL源码与镜像相同且已通过时复用，
该结果未通过则S总体不得通过。

finance对GitHub公开HEAD仍返回curl35、GHCR为405；沿用用户已明确批准的ln:20001授权，
仅该入口method/password经SSH管道直接写finance的任务0700目录/0600临时文件，不显示或
落盘Mac。客户端尚未启动；仅新一轮实际公开预检会启动300秒限时客户端，预检结束即stop、
删除口令并清除代理环境，然后才创建workspace。控制器等待失败或异常也清理该任务临时文件，
归档不含此文件，没有修改Docker daemon代理或生产服务。

公开三驱动S2包8557字节，SHA-256
`bc10d63db28e2883a3485b28c4570d8e6f5e1f377290930da28454a771478406`；全套脚本
`8d4c92a4d9b527058c9133df75f48eb71f34119c96f7def057857d9fac9ecb42`，浏览器
`e136ae2ddcf5c30eab12b472965766623bf75de56ce15ed946b7ad461226a83d`，控制器
`23d1165fc2196b94cd40fc2ddd9dead20f07adea90fa49c8a8a8e8268c9ca830`。
首次公开包仅为准备，尚未执行，随后补充“仅stop自己已启动的代理”保护形成上述S2基线。
finance原地公开归档`archives/20261105-immich-fresh-s2-public-drivers.tar.gz`为5项、18689字节，
SHA-256 `c317e9c4a526820eaebd40182497be15dc5053c65d9564fbcd046ee31896b6c5`。
回执依次为`immich-full-controller-s-1105-result.json`、`immich-full-run-s-1105-result.json`、
`immich-browser-s-1105-result.json`；当前仅排队，原O/Q/R结果仍须各自记录，未宣称S通过。

### 2026-11-05 O最终失败、原生夹具诊断及隔离队列恢复

O最终5447.94秒失败，原生stop清理通过且未创建代理凭据。身份连续性/邮箱碰撞/并发JIT/
软删除绑定、repeat apply/restart子项已通过；目录disable、remove-app-group、delete、
logout-first四项通过，admin-role-loss在等待四类旧凭据均401时超时。公开冻结调用位置为
`immich-casdoor-workspace-e2e.py:277`，不把该失败移除或归为已修复。IMMI-R-010仍未通过；
后续真实升级和整工作区备份恢复未执行，R-011/R-012等完整要求保持未闭合。目录anchor
工作进程的主邮箱冲突/不健康也保留，不能用四项功能通过替代完整事件链路健康验收。

Q独立原生HTTP/WS/ENOSPC夹具268.61秒失败：首次普通用户拒绝及零用户检查通过，首次
管理员OIDC回调500；错误原点为冻结`integration.py:117`调用`authenticated:58`。
该轮未收集应用stderr，不能据此断言nonce、UUID或客户端认证方式有缺陷。第二套凭据
竞争因旧包装提前结束而未执行。原日志SHA-256
`bdadeeaeca47ccfae7e76905cf94a499b714e588b700241aeed80632f2d58b91`，原失败保留。
现仅修正诊断日志收集为每容器末120行stdout+stderr、0600，不改登录断言或增加业务重试。

U为窄范围诊断，不是验收：同一Immich d72f1296/PostgreSQL 5454df53和冻结签名IdP夹具，
首次管理员回调201，117.35秒，清理通过；两次token请求均观察到body client_id/secret，
未用Basic。原500未复现，不宣称已修复。回执`immich-native-bootstrap-u-1105-result.json`，
私有错误和响应留finance原机。Q2使用完整原断言重跑HTTP/WS/上传ENOSPC和凭据竞争两套，
每套后核对容器、卷、网络恢复原集合；单套业务失败在清理正常时不跳过另一独立套件。

旧独立队列及R父队列均在业务前被原42命名netns检查拦截：实际三引擎仍在同一私有挂载
4026534331、原网络4026534339，私有挂载中命名句柄却为普通文件。核验父目录传播为private
后，仅在该私有挂载将原进程网络句柄bind到原命名路径；宿主句柄、引擎PID、26个保留容器
ID及镜像集合不变，无重启/停止其他容器，也未放宽保护检查。回执
`isolated-42-netns-handle-repair-1105-result.json`。旧S父队列随前置R失败而结束，尚未创建
其新workspace或运行子脚本，临时代理文件已自动删除。

恢复后的O2独立队列已结束。Immich ARM64正式镜像368461312字节，归档SHA-256
`5808b817ab507bfc198bd0525ed768e8903918574e5149f32aa9ef09a6553a18`，manifest
`11a41de4f3a28b18776cf1c9e770a0b80d7776b6b871d858be3e2fd4608f1799`，config
`c9dae9ef90981a1e126b51e430d55fbbf548993aafcffa8175bf111052b94e82`。原驱动因仅识别旧TAP
计数失败，原回执保留；独立V核验实际aarch64、Node24.21.0及spec reporter计数：19项通过、
0失败/取消/跳过，并重验源码、recipe和完整镜像摘要。原生日志SHA-256
`6f50e8c5db0723246ac36dcc6e5081f4a433a0adca3403a287cd9be789d5f9b7`；回执
`immich-arm-output-verification-v-1105-result.json`。仅关闭ARM构建/补丁回归子项，不代表
配置后的ARM应用启动、OIDC、媒体或恢复已经实测。

R2现运行当前Casdoor helper/Hook回归及双架构构建，随后Q2原生夹具串行执行。新S2父队列
`anas-release-immich-fresh-s2-1105`等待R2通过和Q2清理正常，再执行尚不存在的新工作区
`/data/anas-immich-workspace-1105a9c7`完整非手机套件及两角色finance Chrome。仍使用ac1105r、
P输入清理和当前密码版本helper；不在运行中改冻结源。Q2未通过则S2总体不得通过。
临时代理沿用用户明确授权，仅直接SSH管道写finance 0600文件；父任务已启动并负责等待失败
或异常清理，公开预检后先stop并删除，再创建workspace。未改Docker daemon代理或生产服务。

新三驱动公开包8598字节，SHA-256
`7b258e84a8b606e17e476b0c1d057f6711c361c503fedc93e9afb0580865ba04`；全套/浏览器/父控制器
SHA-256依次为`9057bcf1db50867ea7ec1529e0faa25cd409a5ad39026b038b35ca501c48361e`、
`471463c4652d2ccd8cf034c9d48f58e34660c310374dd25b79b08cf1269e5745`、
`a3e1272581939e1f59717d91671f2f5f76cfc078666fbd88314ed638bda7f269`。
回执使用`immich-full-{controller,run}-s2-1105-result.json`及`immich-browser-s2-1105-result.json`。
隔离修复、U有限诊断、ARM实际输出核验和上述公开驱动已finance原地归档
`archives/20261105-isolation-arm-native-queue-v.tar.gz`，21项31344字节，SHA-256
`fcf4b43b88c2b157ec1ac5a34b53e22a66ca88e01f8d145fafaf0977c3ee484d`，不含业务原始日志、
账号配置或代理口令；不包含尚在运行的R2/Q2/S2最终结果。全部非手机适用标准仍须通过方可发布。

### 2026-11-05 Q2原生失败定位与SCRAM测试夹具修正

R当前Casdoor正式双架构构建及目标helper通过后，Q2两套原生夹具均实际执行，436.25秒结束，
容器/卷/网络恢复原集合。签名OIDC HTTP套件384.72秒失败：首次普通用户拒绝、管理员/普通
JIT、同sub改邮箱、不同sub邮箱冲突及本地写入口限制七项已通过，随后八路并发首次登录的
`integration.py:130→52→28`在authorize请求60秒超时。不是首次管理员500再次复现，也未取得
后续WebSocket/真实上传ENOSPC等通过结果。原生日志SHA-256
`33d05977b425661f9113b4cfdc6afcbb6b40adcf504830c2703a2b12a9378e97`，私有容器诊断留
`immich-native-fixtures-q2-1105/raw/`；原始日志不纳入公开归档。尚不能将超时归因于产品锁或
主机负载，需要固定条件下的进一步诊断。

独立编译凭据竞争夹具48.12秒、退出码2，尚未进入Node业务测试；日志命中psql连接的FATAL
password authentication failed，SHA-256
`2dbd8197ec10a28de9bc2ab03c7ecc45bc1cf262a1048bd88b5a8cd5feb69016`。公开调用路径确认旧
夹具对SCRAM候选仍使用无口令socket建库，并把pg_isready当作就绪。现仅修正测试准备：使用
同一临时测试口令、TCP127.0.0.1、psql -w的SELECT 1就绪检查与建库，不改变凭据竞争断言、
产品镜像或认证配置。bash语法及定向diff检查通过，实际修复结果尚待执行。

三文件测试/双语说明增量15920字节，SHA-256
`b09285de54c105e61c2a586179f3d21c5f2f28963865dc9e4bdf67686fec67b3`；已获准传finance。
W队列`anas-release-immich-credential-scram-w-1105`等待S2清理及LLNG save2结束，再核验原43
引擎隔离、空容器集、原Immich d72f1296/PG5454df53与冻结产品源码，执行完整编译凭据竞争。
只复制固定产品源码和原断言至独立夹具目录，不修改运行中的S2/ac1105r。驱动SHA-256
`4b73c47514833b241e1d2f4e5b6334d8b407a9717c2376ee15700dcfddfe2a98`，公开传输包18646字节、
SHA-256`839446f4319179d90e6e199575dd6f743160dfc70b92a38b9878f46ab2b170ff`；回执
`immich-credential-scram-w-1105-result.json`。排队不计业务验收通过。

Q2严格有限结果与R公开源码/驱动共同保存在Casdoor配套计划所列finance归档
`20261105-casdoor-r-finite-source.tar.gz`（SHA-256
`98dd49e71517c9c361bee32f0b9a6a7ce0e2c9f54696e2e960932768ce6505e6`）。S2全新工作区完整
套件已开始，公开预检后代理已停且临时文件在创建workspace前删除；其结果仍待结束。
即使S2业务通过，未通过的Q2独立项也阻止Immich整体验收，IMMI-R-010/011/012等仍未闭合。

### 2026-11-05 S2首次就绪失败、夹具准备诊断与ARM子进程探测

S2子套件1761.52秒失败、原生stop清理通过、代理文件未留存；父控制器7991.58秒含等待，
确认工作区已停止。失败发生在`CasdoorSuite.run_after_install:347`的首次应用ping，经
`Suite.wait:844`达到既有900秒就绪上限，尚未进入首次管理员/普通用户登录或其他业务项。
没有删除或跳过该失败，也没有增大产品/业务时限。运行中曾观察到Immich/Samba/Traefik等
不健康而无容器OOM/restart标记，尚不足以归因于产品逻辑或主机负载；现有失败采集没有
保留这些容器的应用stderr，后续诊断需要补足。

W修正SCRAM连接后已实际进入编译补丁测试（2项通过），随后凭据竞争仍失败，清理通过；
日志SHA-256`581b5d738bddc825bd079384b2bbb7ff051ceaf89e2f1121e1c0ae5d742b6361`。
错误与公开原断言`child never reached the real PostgreSQL anchor lock`相等，未到凭据
拒绝/回滚断言。Z维持同一8秒窗口，仅补启动标记/stderr：66.74秒，父进程已启动子进程，
子进程尚未完成原生依赖载入便被原测试清理，原失败再次复现。诊断日志SHA-256
`5b6bf208b32ab2068c8997d498086208fdfe38c8d03aa7a528ac8f6a5c8c12d8`；这不是产品撤权失败证据。

测试准备现改用Node内置IPC：子进程载入原生依赖且实际PG查询成功后通知父进程，才开始
原有8秒真实数据库锁观察；启动本身限60秒，撤权后403、事务回滚等业务断言不变，最多
保留末8KiB子进程stderr于finance私有日志，无新增依赖或服务。Node/bash语法及定向diff
检查通过。四文件测试/双语说明增量21995字节，SHA-256
`5adc26dfc0b737dcf3f12ba774578d43027c87d62e4aa0bfcfeb40ebbb8809eb`，业务断言源码
`fbe05e8c90c0cb7331e0e995e635ae7eceb270647737810c50fb75d3c3a1e5e7`；公开传输包25148字节，
SHA-256`de94d73f03181d2bc523d8967112945c58a67e46d07dd783f932c5b393fc34bd`。
AB已实际结束但仍未通过（含等待7609.93秒、退出码1、清理通过），日志SHA-256
`4532af7ebdd0cb9050065a08edbc1a56cbee39d2c5bef274d56ba956383532ee`，新失败原因待定位。
不将夹具准备修正本身或两项补丁回归算作全部凭据竞争通过。

ARM64独立X探测347.12秒通过，使用既有BuildKit专用QEMU（SHA-256
`239ff153cde81b6a6ab2c48eef9cff234751caa8e9d841363eace8db51e000e8`）只读挂入原42任务
引擎，运行已验证的c9dae9ef ARM镜像。实际shell/Node均为aarch64/arm64，Node调用自身及
shell子进程成功，清理及原amd64 tag不变；没有修改宿主全局binfmt。原生日志SHA-256
`eef8dc785744a5caf2e26fc9069ef38b9389d05eb7a30788d9f43c3759bfa4a9`，回执
`immich-arm-exec-smoke-x-1105-result.json`。仅证明模拟子进程执行可用，配置后的ARM应用、
OIDC、媒体及恢复仍须实测。

Y诊断已在AB清理后启动，仅重启保留的失败S2工作区，原900秒应用ping等待与原生stop不变，
每30秒在finance任务0700目录采集已核验归属的组件健康和末120行日志（0600），不导出原始
日志、运行配置或凭据，不建新用户，也不覆盖S2原回执。公开两驱动包3315字节，SHA-256
`067cefd3bfbf347a4e1da17aca69fc1a55f4c49cd4d3dad6add6d592c310e033`；回执
`immich-startup-y{,-child}-1105-result.json`。这是启动诊断，不是全新工作区/整体验收通过。
当前全部非手机范围继续未完成，未提交、推送或发布。

### 2026-11-05 完整编译凭据竞争通过，HTTP与ARM接续

Y诊断最终1257.14秒、首次应用ping仍未在原900秒内就绪，原生stop清理通过；父任务
1265.15秒结束。原机已保留组件日志，不把“未看到错误”扩大为产品无缺陷。只读资源观测
见finance任务诊断脚本：高内存/磁盘等待与长期装载同时出现，但不足以替代业务验收。

AD仅首个原案例的诊断109.08秒通过、清理通过：父进程原生依赖载入约30.066秒，从父载入
完成到收到子进程就绪约41.365秒，原60秒准备及8秒锁观察窗口均未改。原未知sub撤权在
首次建号前落地、旧回调被拒绝、下一秒准入可建号通过。日志SHA-256
`b4ff9d358531089b918f72a19545e0199901eb63b3dfb1a88cbeea4e9381177b`，不计为完整套件通过。

随后AF以同一d72f1296/5454df53、同一fbe05e8c测试源码和相同窗口运行完整编译凭据竞争，
212.09秒通过，容器/卷/网络原集合恢复。包括原生补丁2项、首次旧回调拒绝、已存在用户的
旧管理员角色回调拒绝、跨进程session/delegate/key/share/rotate锁竞争、分享事务失败回滚、
原授权时间继承、同ID key轮换旧请求拒绝、错误sub/iat/外来或过期来源/删除用户拒绝及精确
撤权秒边界；对应IMMI-R-010接收端派生凭据并发子项。日志SHA-256
`c11b7004f19ebe40da349d0461ac64229f06472692a344fd53f29f69cc417b2f`，回执
`immich-credential-ready-af-1105-result.json`。先前W/Z/AB失败全部保留；AF不是实际Samba
事件、完整HTTP/WebSocket、浏览器或整工作区恢复通过证据。

AH已在清理后启动完整未改变的签名OIDC HTTP/WebSocket/媒体/真实ENOSPC复验，沿用固定
应用/PG/Valkey，60秒HTTP、既有业务断言及签名负例不变，仅保留完整stdout/stderr诊断。
外层异常清理也按新建夹具目录和精确label核验自有容器/卷/网络，不操作其他资源。公开驱动
6306字节，SHA-256`2bd28e3f8280a182e987c70862768bb61234319dcd064730bec160a10816924c`；回执
`immich-native-http-ah-1105-result.json`。193.71秒失败，清理通过，日志SHA-256
`00f5e5349ad711abb5632afe5306d3e67753f9dab8d35500035aad6d3817295d`。首次普通访问拒绝且
数据库仍为空，首个管理员回调成功；第二个普通账号的回调返回500，应用诊断指向OIDC发现
超时。后续HTTP、WebSocket、真实上传与满盘未执行，IMMI-R-008/009/010/011仍未闭合。

本机已启动已有Docker Desktop（Linux ARM64），仅使用公开源码和全新合成账号；没有接收
finance运行配置、管理员口令或会话。产品15文件与冻结Q逐项相同。本机AE在公开GitHub
pgvector下载EOF处失败，AG的回环取包探测失败且临时服务器已关闭，均未进入业务测试。
AI在专用本机测试构建目录用同一已校验0.8.2源码包替换下载步骤为COPY并再次校验，其他
编译/运行源码保持；这是测试专用构建输入处理，原finance正式F2制品证据保持独立。AI构建
了真实Linux ARM64镜像：PG `b739c691f34590aa81c1eed5be4f2aea80dbe7962bfd41a989971ab098d62b83`，
Immich `556013ce76240f7dd96a9b00fd9342519505bc288fadbffc6361dc9459acd6ec`。AJ复用这两个制品，
编译凭据竞争19.77秒通过，运行前后的容器/卷/网络集合一致；日志SHA-256
`38a4ac97de21e0f5650368f267f954c3b03bf6f9aa681cc8af3cbcf5d98b8f74`。同轮HTTP套件因本机磁盘
耗尽中断，未取得通过证据；用户接管本机Docker，后续不在本机运行或清理。该子项不替代
真实IAM、完整应用或Btrfs恢复验收。

AF之前的公开源码/驱动和严格筛选阶段结果已归档finance任务根
`archives/20261105-llng-immich-ac-source-finite.tar.gz`，10项72736字节，SHA-256
`140d34dad118b2945059b7babfa4cb7494cba5c4e39dce077534e49ad01a236f`，无原始日志、回执、
运行配置或凭据；不包含AF/AH/AI最终结果。所有既定非手机要求仍须通过才可发布。

### 2026-11-05 切换到 ln 的隔离验收

按用户指定，完整Linux/Btrfs复验转到 `ln`。在 `/data/anas-release-test-ln-1105` 启用专用存储、
套接字及独立网络和挂载命名空间，隔离引擎初始无容器。原引擎仅用于只读检查，启动前后
均有51个容器、42个运行中；配置指纹有差异，启动窗口事件只有既有容器的exec活动，
未记录容器启停、重启或更新。隔离回执为测试根下的 `private/isolation-result.json`。

经用户确认向该主机传输3407个源码、测试及文档文件，包大小11107553字节，SHA-256
`a40a36d6cfa15ccc657b105fafffe47f2ab64d243c9efbe709f9e0adf2e9a95e`；归档及文件逐项校验通过。
基线为finance已冻结源码及P、R、AB补丁，加AH所用HTTP测试诊断，未传已有环境、凭据、
报告或二进制。仍需在该环境验证原有非手机条件，任何待执行项均不据环境准备放行。

### 2026-11-06 ln 独立原生套件通过，完整工作区继续验收

同源码 Go 1.26.10 构建 `anas` 的 SHA-256 为
`afd6d6c185d5230f43f1fca2a9dac5dcfa8272202617998196dbf85fd87bc42a`，与 finance h 一致；
`anas-helper` 为 `38737df55df4c659cc17a243df8a65e83efefd7d6a004d4158336727672917d3`。
独立 Linux amd64 引擎构建的 Immich image ID 为
`sha256:386994e281c391319372de8810979f77d139e5817f81c8307c763284456be9af`，
PostgreSQL 为 `sha256:c8d691cc36723a64d39daf06696d63547c73e52947b985dad921286fcc9518cb`。
首次构建在旧 Docker 前端拒绝 `ADD --checksum` 时退出，未运行用例；改用 Dockerfile
1.6.0 前端 `sha256:ac85f380a63b13dfcefa89046420e1781752bab202122f8f50032edf31be0021`
后成功，Dockerfile 与 pgvector 校验值均未改。Valkey 仅替换为可达镜像源，索引摘要不变。

原生签名 OIDC / HTTP / WebSocket / 真实 AOF 满盘套件完成，构建及测试共 378.74 秒，
34 个通过标记，日志 SHA-256 `c8f997b3858b6de2fbfc0d4ff1c611ee66ea265fbd58d1cbe37c09e77fd8b450`。
覆盖首次普通访客拒绝、管理员与普通用户登录、改邮箱保留绑定、同邮箱冲突、登录竞态及
软删除保护、照片/视频原件校验、缩略图和相册（IMMI-R-001—R-005、R-007 的对应子项）；
覆盖签名退出、重放/有效期边界及已建立 WebSocket 撤权（IMMI-R-008—R-010 的接收端子项）；
还覆盖 Valkey AOF 重启保留任务、真实满盘拒绝上传、数据库回滚及恢复后成功重试
（IMMI-R-011 的队列子项）。回执 `private/native-retry-result.json`，原始日志留在 ln。
清理后独立引擎零容器、零卷，仅三个默认网络；原引擎排序后的状态指纹与验收前基线一致。

签名夹具不是实际 Casdoor/Samba 或浏览器验收。完整工作区首次准备在公开仓库拉取
`anas-samba-dc:4.23.6-r13` 时收到 `manifest unknown`，尚未创建工作区；原容器状态指纹一致。
回执 `private/full-result.json`，失败日志 SHA-256
`b2ebb8747687ece411999eb9d6df5a60f41798f86d98f6b552fd9984dda48710`。用同一冻结源码和仓库
镜像构建配置接续构建缺失依赖，Samba 4.23.6 已构建，安装包版本为
`4.23.6+dfsg-1ubuntu2.2`，镜像 `sha256:bd722b2492b17bbd13f548b108b4684ae0a1b939250d8d98ca715f2e76604e64`。
完整验收回执为 `private/full-local-deps-result.json`；双角色 Chromium 测试仅在完整验收
通过、测试容器清理、原容器状态核对均通过后启动，回执为 `private/browser-pinned-result.json`。
当前候选真实目录事件、受控升级、故障恢复、全工作区备份和真实浏览器仍未放行；
不使用上述子项推定 IMMI-R-012 或全部非手机范围通过。

### 2026-11-13 在 nans 接续固定候选验收

用户指定 `nan@nans.lan` 并明确允许同一候选源码包及本任务必要源码增量传入该主机。
从 ln 取回原归档，SHA-256 仍为
`a40a36d6cfa15ccc657b105fafffe47f2ab64d243c9efbe709f9e0adf2e9a95e`，11107553 字节；
在 nans 逐项核验 3407 个源码、测试和文档文件。未传 ln 的运行配置、用户数据、凭据、
会话或候选二进制。本轮测试的是该冻结基线，不把其结果扩展为之后工作树变更的验收。

补查 ln 的最终回执：`private/full-local-deps-result.json` 在 preflight 阶段失败，
未进入完整工作区业务流程；`private/browser-pinned-result.json` 因前置未通过而退出，
未执行浏览器用例。上节独立签名 HTTP 的通过基线保留，完整工作区与浏览器继续待验。

nans 为 Linux amd64、16 核、约 14GB 内存，`/srv` 为真实 Btrfs、可用约 4TB。
专用目录 `/srv/anas-release-test-nans-1113`，独立 Docker/socket/containerd/网络与挂载
命名空间；原 Docker 启用前后均零容器，未改原服务配置。隔离回执位于测试目录
`private/isolation-result.json`。同一源码构建 CLI、固定 PG/Immich/Casdoor 及所需依赖后，
执行原有真实 Casdoor/Samba、受控升级、故障与整工作区恢复套件；通过并清理后才接续
管理员/普通用户 Chromium 原入口。应用原900秒就绪、目录传播和浏览器断言未放宽。

主任务 `anas-release-test-nans-1113-full.service`，回执 `private/full-local-deps-result.json`；
浏览器任务 `anas-release-test-nans-1113-browser.service`，回执
`private/browser-pinned-result.json`。日志与合成测试数据仅在 nans 专用目录，未进入 Git。
固定源码主驱动 SHA-256 `03b27b8484380f9c9decf5529d460cb0e4af8afd276644824d7b8225e52282be`，
浏览器驱动 `0c028f2aed37fd16dfa9364dce36224b4005b9b3aa27401e130b039a7db3b278`。
IMMI-R-001—R-005、R-007—R-012 的真实 IAM/网页/恢复待执行项仍阻止发布。

### 2026-11-14 nans 构建插件缺失修复及失败处接续

检查上轮最终回执：主任务 636.74 秒结束于 `build-current-postgres`，未执行工作区业务。
同源 CLI 两个摘要与上节固定基线一致；测试夹具自检 39 项通过。失败原因为 Docker CLI
缺少 buildx，并非 PostgreSQL 构建或业务断言失败；日志 SHA-256
`90bd9f73d5cf9c8b8e23d90cfc91e206f07d802c22f4e74919da012f92931d64`。
浏览器在前置检查退出，未执行。原 Docker 仍零容器、前后状态核对一致。

从 nans 官方 Ubuntu 包索引下载 `docker-buildx 0.30.1-0ubuntu1`，按索引 SHA-256
`96f1bf0fb16cefcd9063c2034b949383e46b1b47c26a376e3a569e42ffdf281e` 验证后仅在本任务目录解包，
以专用 HOME 下的 CLI 插件链接启用，不安装系统包、不修改原 Docker 或其配置。
从已通过的 CLI/夹具检查后接续，保留原失败回执；新回执为 `private/full-buildx-result.json`，
浏览器为 `private/browser-buildx-result.json`。两项任务分别为
`anas-release-test-nans-1114-full.service` 和 `anas-release-test-nans-1114-browser.service`。
驱动还将最终失败映射为非零退出码，避免 systemd 的正常退出被误当作验收通过；结论仍以
阶段回执和适用需求断言为准。产品源码、就绪预算和验收范围未改，剩余业务验收继续未完成。

同日接续中又核实两类测试环境问题：浏览器上一轮失败留下的诊断目录触发全新目录保护，
新一轮在业务前退出；后续改用每轮独立的工具、依赖和证据目录，保留历史记录，不删除或
绕过保护。Ubuntu 索引在原镜像源较慢，实测更换公开镜像源后已完成 Samba 主镜像及
目录事件服务构建，软件源签名校验保留。Traefik 与 Ubuntu 的固定镜像层分别遇到
`unexpected EOF`，仅对镜像传输做最多三次重试，不重放失败的业务断言；之后均已获取成功。
Traefik 原失败日志 SHA-256 `d50a137b4a732affd4c6dfdd3b0c6613e3a9b3c2372d7497c79b88461b7a2497`，
Ubuntu 原失败日志 `66a12349ab4d9a20d6be85e58f8ad6cba33c955405802f375ebd1bfcb7928632`。

全部依赖及旧扩展测试镜像准备完成后，当前主任务到达 Casdoor 构建；Go 依赖改用已实测
可达的官方源，保留校验和全部原生回归。当前回执为 `private/full-transport-result.json`，
浏览器为 `private/browser-transport-result.json`；对应 `anas-release-test-nans-1114-full-transport`
和 `anas-release-test-nans-1114-browser-transport` 两个 service，另有同源 Casdoor 预构建任务。
前几次在工作区创建前停止或失败的回执全部保留，不能计为工作区或浏览器通过。

还核对了 finance 既有正式 Casdoor amd64 制品：95473152 字节，SHA-256
`8b79f9a3f2db7f0aa51460655ed0912e6e6fe6c4aa0ecf99263f8ead1c34551d`，正式构建及 helper/Hook
回归已通过；其47个构建/Hook文件与 nans 冻结候选的按路径/摘要汇总均为
`506c6c1fdf809b90ddafab8b2c403b9c66a5954f4c50e6b0b843d5c183d38569`。用户随后明确允许将该
镜像传入 nans 复用。归档传输及重新校验通过，核对47文件实际内容、镜像架构及内部摘要
后载入独立引擎，image ID 为
`sha256:d55d8a37447151af915d5d995289dc30e7a37895c4b56f62d43ada4731442064`。重复冷构建及其
旧队列在工作区创建前停止；此接续不替代 nans 真实 IAM、目录事件、备份恢复或网页验收。

候选接续回执 `private/candidate-handoff-result.json`。新主任务为
`anas-release-test-nans-1114-full-candidate.service`，回执 `private/full-candidate-result.json`；
双角色浏览器为 `anas-release-test-nans-1114-browser-candidate.service`，回执
`private/browser-candidate-result.json`。工作区预检查已通过并进入真实部署，工作区为
`/srv/anas-immich-workspace-1113a9f2`。仅将本机同源构建产生的公开 Go 模块/编译缓存以 Btrfs
复制到新工作区，未复制应用数据库、用户、Secret 或旧工作区数据；原业务断言和900秒
应用就绪时限不变。完整工作区和浏览器结果尚未取得，仍不放行。

### 2026-11-14 nans 完整 amd64 组合及双角色网页通过

`full-candidate-result.json` 最终 4218.89 秒通过，17 个检查组全部通过，原生 stop 清理通过，
原 Docker 容器状态指纹前后一致。基线仍为上述 a40a36d6 源码、afd6d6c1 CLI、d55d8a37
Casdoor 正式候选；本机构建 Immich image ID 为
`sha256:e539c50d03b15e8e54385f83bb30902277548df46d7e2a2f2feefcb484035cff`，PG 为
`sha256:d2250158612f53e0506591e96afe4aa68ed7aadd75bf11f57a4ec88748880163`。
IMMI-R-001—R-005 的真实 Casdoor 建号/绑定/冲突/写入拒绝/并发/软删除通过；R-007 的照片、
视频、hash/缩略图/相册通过；R-011 的 repeat/restart 数据与队列保留通过。五种真实目录
变更均使旧 Bearer、Cookie、API key 和分享失效，绑定/媒体及另一用户保留（R-010），最终
恢复后重测耗时为：停用61.834秒、移出准入组61.817秒、删除58.780秒、先退出55.613秒、
失去管理员角色62.031秒。此前 O 的角色丢失超时保留为历史失败，不延续为当前未修复结论。

真实 PG 0.8.1→0.8.2 受控扩展升级、两个普通角色 Consumer、原 HNSW/媒体/共享数据、
维护成功后故意失败的启动/回退保护、实际 SIGKILL 后的冻结候选重试、匹配旧/新恢复点，
以及全工作区备份恢复的配置、Secret、身份、媒体、相册和实际镜像核对均通过（R-012 及
配套 RDBEXT/UPGRADE 子项）。这不是已发布旧 Module 的虚构升级证据。
原机报告 `...1113a9f2.reports/report.json` SHA-256
`7189847bd3313502e0fcdc8c66e8d92fde79fc326827f6068ccad7b18bebe060`；工作区日志
`private/full-candidate-workspace.log` 为
`e04bed13f68003cbedddd5ece52ccc28bd21aa22ebfef919d7a2ae1ae5cd0fdc`；主回执为
`b03db34ba9ee91016f6a3df9850de72b6fbed1e2210f61a87ccfcd5658940af9`。

网页首轮在启动后立即断言时遇到暂时404，并非镜像身份不符；有界准备探测观察到10.24秒
时 ping、登录页及 IAM discovery 均200。后续又定位到测试驱动把 node_modules 内容直接
挂到 `/deps`，破坏 Node 依赖查找，Playwright 在生成报告前退出。修复为保留
`/deps/node_modules` 层级并先离线验证三个固定依赖的解析；保留原始失败回执和证据目录。
所有原 UI 操作、300秒用例/90秒页面等待及安全断言不变，每轮目录独立。

`private/browser-layout-result.json` 最终333.10秒通过，管理员和普通用户均通过原生OIDC、
引导、UI照片/视频上传及原件hash/缩略图、相册、RP退出和直接IAM退出，旧Cookie/Bearer
失效及再次OIDC要求IAM登录（R-007—R-009 网页子项）。管理员报告 SHA-256
`3093b2dbecbe3bbc996706d5b8cd2bccb480c903555dfb2464a3c785350c68f8`，普通用户为
`6f31576609b35a2d8c4613031b3948eadeddd7c916a7639f640049267006ca4c`。测试会话注销、账号恢复
启用、临时凭据删除和原生 stop 均通过，独立引擎零残留容器。网页及运行数据未导出。

以上关闭当前 amd64 真实组合/网页的执行缺口；保留已通过独立签名、WS、满盘和编译竞争
证据各自的源码/制品基线。按通用发布清单，当前 ARM64 应用启动及健康检查仍需补齐，
正式发布制品和共享发布门禁仍需收口；不把这些 amd64 结论扩展为两个平台均已发布。

上述冻结源码、三个公开驱动、有限结果及校验清单已在 nans 归档为
`/srv/anas-release-test-nans-1113/archives/20261114-immich-amd64-source-finite.tar.gz`，
6项、11121898字节，SHA-256
`6fc9d0907ff794f2e336adc0c10122248e38cbd2e2d41b073799332fdfa3f382`。
归档不含原始报告、日志、凭据、会话或业务数据；原始证据仍留上述原机专用路径。

ARM64 接续使用官方 BuildKit v0.32.2 公开工具，归档 SHA-256
`2975d0f651ad96ba8b80b9992ae1f9a964f4408569af5b6dc36544165c3926af`；QEMU 摘要
`239ff153cde81b6a6ab2c48eef9cff234751caa8e9d841363eace8db51e000e8`。
工具仅在任务目录及现有专用命名空间运行，不安装系统包、不注册宿主 binfmt。
第一轮正式 ARM64 镜像构建成功，目标 Node 实际19项通过、0失败；驱动因按 TAP 解析
当前 Node 的另一种报告格式而误判。保留 `private/arm-current-result.json` 失败回执，
固定测试报告器为 TAP 后以 `private/arm-tap-result.json` 接续，全部原断言保留。
这项修复不改变产品镜像源码；实际 ARM64 应用启动、声明健康检查和完整原生夹具仍以
接续最终回执为准，不以镜像构建或19项测试替代。

### 2026-11-14 nans ARM64 实际配置与完整运行夹具通过

`private/arm-tap-result.json` 最终362.11秒通过，目标 Node 19项、完整原生运行断言35项
全部通过，含新增的 ARM64 声明健康检查断言。正式镜像由未修改的冻结 Dockerfile 构建，
归档368460800字节，SHA-256
`17f948ee613b266ba8a14b27e05b280b737a5e7a9cf0f7252ac7b31997b39cf2`；config摘要
`a85e8a5be92f8e71d444fc7215749bbdc4355129f6073c9897155cc2da0a48d5`，实际载入image ID
`sha256:933b7c75ec89c39d93f4e746a4f2c1712c6b2332fbcf347fc988385422dc2cf0`。

应用 Node 实际为arm64、uname为aarch64；普通PG角色启动、声明healthy、OIDC/身份冲突及
入口拒绝、照片/视频hash及缩略图/相册、AOF重启队列、签名退出/错误token/重放/并发、
Cookie/Bearer/API key/分享及真实WS断连、密钥旋转竞争和旧截止重试、新会话保留、真实
4MiB AOF ENOSPC与上传事务回滚/健康重试全部通过。对应R-001—R-005及R-007—R-011
的接收端/运行子项；真实Casdoor目录及全恢复仍以同日amd64完整组合为证。

运行使用专用只读QEMU挂载和测试适配镜像，只适配启动/健康检查及node/ffmpeg命令入口，
不修改原功能断言或时间预算。适配镜像明确禁止发布；待发布的是上述正式ARM64镜像。
本次是模拟执行的真实目标架构应用，不声明原生ARM主机硬件验收。最终精确资源清理通过，
临时BuildKit已停止，原引擎和独立引擎均零容器，未注册宿主binfmt。

回执SHA-256 `bfafa7b76a3c855f7fa65aaa22b994c99e2d7efa45702d253836c1fc1b3b280e`，
原生运行日志 `0ae1f656605e9ed7ed86677cbef24c9881aee58177c5884a721dc2e849d0da93`，
Node日志 `e966594a8f49d6da1f1051c6461a5ba640ee0b2b4c660dbe53e669e8ee40d7f5`。
源码/正式镜像/两个公开驱动/白名单有限结果/校验清单已在nans原地归档
`/srv/anas-release-test-nans-1113/archives/20261114-immich-arm64-source-formal-finite.tar.gz`，
6项、377422400字节，SHA-256
`d57a9f747f9de3cbbd01474466896cb474c949005fd06f0de84815efbaf66b3f`；不含运行凭据、
配置、会话或原始业务日志。原始证据保留原机私有目录。

另核对当前工作树27项Immich运行/测试输入与冻结清单：26项一致，唯一变化是
`presentation.yml` 新增八语Module展示名称/摘要，未修改应用、Hook、Compose或测试。
该差异单独记录，不能把冻结源包摘要冒充整个当前工作树摘要。R-006及R-013—R-014的
既有配置/文档边界保持；当前Hook完整包本机复验通过。非手机业务结果不自动关闭共享
Casdoor故障投递、历史版本往返、正式Module包及发布门禁。

同日共享Casdoor目录投递故障路径已在当前R正式镜像完整补测通过，含接收端失败、持久
重试、订阅器重启、重新授权后只撤销旧会话、原生改名/禁用/递归组/删除及同名标签隔离。
精确695.75秒轮次、失败夹具修复、最终摘要和耐久归档归
[Casdoor配套计划](https://github.com/anas-project/ANAS/blob/e9511188/modules/casdoor/dev-docs/plans/casdoor-iam.md#2026-11-14-当前-provider-的真实故障重试补测)。
该共享故障缺口不再保留为当前阻塞；非手机业务M2/M3收口，正式制品与共享门禁M4仍未
完成，计划不归档、不将模块晋级release。

### 2026-11-14 后续IAM密码修复与中断边界

当前R的SAML Provider协议验收已通过，证据归Casdoor配套计划；不声明Immich接入SAML。
同一计划另记录真实AD改密链路的unicodePwd事件过滤及前一密码宽限期修复，原生构建、
受信LDAPS正反例和IAM改密子项通过，但完整故障重试于06:36:41 UTC被同时停止测试单元及
重建隔离mount的外部操作中断。后接原生Immich密码回归尚未开始，不能把排队当作通过。

原a40a36d6冻结候选的完整amd64、两角色实际网页和ARM64协议/运行通过历史保留；新的
共享Samba候选为84ae7d59/016f1d61镜像，不能不注明依赖基线就沿用旧组合的所有证据。
M4保持实施中、生命周期仍developing；恢复隔离环境、核对残留注册/假账号并完成当前组合
后续验证与正式源码/制品及共享门禁前不发布，不放宽原已确认非手机范围。
中断证据与公开最小增量在nans耐久归档
`/srv/anas-release-test-nans-1113/archives/20261114-casdoor-password-interrupted-source-finite.tar.gz`，
SHA-256 `6f6879e4a908846837e750303be0e8e6d97c7b148d74b92b416e991b4a1c2f35`；原始数据仍留
原机私有目录。详细恢复边界、SAML通过和中断阶段见[Casdoor配套计划](https://github.com/anas-project/ANAS/blob/e9511188/modules/casdoor/dev-docs/plans/casdoor-iam.md)。

### 2026-12-02 修复后 Samba、Casdoor 轮换与 Immich 改密组合

在 nans 恢复原工作区，并完成 Casdoor 恢复管理员、签名与受管客户端轮换后，使用新建
的普通目录账号通过原生 Immich OIDC 登录并上传一张合成照片。实际 AD 改密后
61.106 秒，原 Bearer 和 Cookie 访问均返回 401；另一普通用户原有会话仍返回 200。
用新密码重新登录后，应用 userId、目录 anchor 与普通用户角色保持，下载原照片字节相同。
同时核对 Samba 的前一密码宽限期为 0。此轮验证了已修复的 Samba、Casdoor R 与原
Immich amd64 镜像的组合；手机继续按已确认范围延期。

nans 的 `/srv/anas-release-test-nans-1113/private/resume-1202b/immich.json` 记录
270.50 秒，SHA-256 为 `2df32c13f056584dc8167893db19a869e0a59982bea5e5e63604163629d3a6a0`。
假账号已删除、同伴测试会话已注销，两份 Cookie 文件已清理，原生 stop 成功，专属引擎
为 0 个容器。默认引擎全量容器清单有变化，因此原驱动 `cleanup_passed` 及整轮为
false。`immich-scope.json` 单独核实上述业务及清理结果，检查时默认引擎没有任务前缀
容器，可查询事件也没有 11 个任务容器名的事件。M4 的正式制品与共享升级门禁保持开放。

改密回执和本次使用的公开驱动随 Casdoor 轮换证据一并归档在 nans
`/srv/anas-release-test-nans-1113/archives/20261202-casdoor-rotations-immich-password-source-finite.tar.gz`，
SHA-256 为 `331aa86703d336afa1bae7eeaccdbc01d9b03ca52ac1518f08f2e3ea8a554e75`。

### 2026-12-06 nans LLNG r17 候选生命周期复验

环境：nans 隔离 Docker r2 栈（`/srv/llngrel-r2`，已删除），LLNG `2.23.4-r17` 候选，部署 `20261205T220933Z-da598ab1`；
驱动 `test-env/playwright/release-lifecycle.mjs`，真实 OIDC 登录，Immich 两个资产加相册与 API key、Nextcloud 文件、
Immich Valkey 键作为种子数据。证据见 nans `/srv/anas-release-test-nans-1113/archives/20261206-llng-release/evidence-r2.tgz`
（SHA-256 `3f017afe5d5db8fa00fa3a7e7b08aac2af38f19369d069359e0a664449e6f9c3`）。

| 需求 ID | 运行 | 结果 |
| --- | --- | --- |
| IMMI-R-011 | `life2`；2026-12-06 `immi011a`/`immi011c` | 重复 apply 与重启通过：重复 apply 后身份、资产原始字节哈希与缩略图、相册、Valkey 键、配置/Secret 摘要和镜像不变；重启 Immich、其 Valkey、Nextcloud 与 LLNG 后身份与数据不变。队列存储满（ENOSPC）于 2026-12-06 在 nans 隔离 Docker 重跑通过（见本节末段），本行通过 |
| IMMI-R-012 | `life5`（`life2`—`life4` 均停在驱动控制步骤：备份结果解析与恢复后在容器启动前查询 LLNG 容器；`anas` 备份/恢复本身成功，驱动修正后 `life5` 重跑） | 通过：全 workspace 备份（send 模式，`20261205T224142Z-e20d7d59`）后删除相册与 Nextcloud 文件，恢复后资产哈希、缩略图、相册两项资产、同一 SSO 身份、Nextcloud 文件哈希、Valkey 键、配置/Secret 摘要与匹配镜像一致，共享 PostgreSQL 其他 Consumer（forgejo、vikunja、nextcloud）行数不变。报告 SHA-256 `199b8bc8bdf7850806292030f341a6a2be69b555d2151cad3acb1a2d39287d4b` |

IMMI-R-011 队列满重跑（2026-12-06，nans 隔离 Docker，Immich `ghcr.io/anas-project/anas-immich:3.2.4-r2`、PostgreSQL
`anas-postgres:18.4.0-r5`、Valkey `sha256:70739f85…`）：`modules/immich/tests/valkey-e2e.py`（`immi011a`）在 4 MiB tmpfs 上产生真实
AOF ENOSPC，模块写探针退出 1、Docker 判为 unhealthy，旧 `ping` 探针仍为 0；`modules/immich/tests/integration.py`（`immi011c`）36 项
检查通过，其中满队列时照片上传返回 500、数据库无新增资产行，恢复队列后同一照片重传并完成元数据处理。测试容器与卷已删除。
报告 SHA-256：`valkey-e2e` `141d7e29423cca48899931c12ba619e61cbd9aaebee029dbfb6e27b6d80f006c`，`integration`
`91d98f392ec584e3a9a5f1cdf25dee7e51835dcc729f30bfe88866e355f318bb`；归档见 nans
`/srv/anas-release-test-nans-1113/archives/20261206-llng-release/evidence-1206b.tgz`（SHA-256 `7d813eaede2f8ebebf843fdcf0bbe67f8446495342ce32e319794e5bea55661f`）。这是容器级 tmpfs 满，不是主机磁盘耗尽。
