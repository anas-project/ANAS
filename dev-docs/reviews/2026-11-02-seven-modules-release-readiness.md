# 七个 Module 发布标准复核

结论：**当前七个 Module 均不通过完整发布评审，继续保持 `developing`。**
user_portal 的已确认功能验收最完整，但仍不能把历史定向部署等同于当前候选的正式发布验收。

评审日期：2026-11-02。评审者：Codex。源码基线：`master` 的
`6e6a777ed6e9765ad2aca4222851b7a5ed1dd4ac` 加评审时工作树；不是纯 HEAD。
目标：各自 manifest 当前范围的 `release`，平台均为 `linux/amd64`、`linux/arm64`。
依据：[Module 设计与发布检查表](../../docs/developer/module-design-checklist.md)、
[Module 开发规范](../../docs/developer/module-development.md)、
[发布流程](../../docs/developer/release.md)及各配套需求/计划。
本轮修改审查记录、计划状态及其链接，没有修改产品实现、部署、Git 提交或推送。

## 分组件判断

| Module / 当前版本 | 结论 | 主要阻断项与执行记录 |
| --- | --- | --- |
| Casdoor `3.143.0-r13` | 不通过：有确认缺陷 | 撤权任务重复增长及已删除用户阻塞后续撤权；r10 历史发布通过不能覆盖新增补丁后的 r13。见[重开的计划](https://github.com/anas-project/ANAS/blob/e9511188/modules/casdoor/dev-docs/plans/casdoor-iam.md) |
| LLNG `2.23.4-r13` | 不通过：矩阵未闭合 | M2/M5/M6 仍含未覆盖 Consumer 和 SAML；首批范围尚未确认；Nextcloud 原生退出的 state/IAM 故障边界未收口。见[上线计划](../../modules/llng/dev-docs/plans/llng-production-readiness.md) |
| Nextcloud `34.0.2-r12` | 不通过：强制验收未执行 | 回收站 NCT-R-001、R-003—R-009 的真实配置、WebDAV 删除/恢复与清理验收未执行；完整 Provider/协议登出及实际旧版升级仍缺收口。见[回收站计划](../../modules/nextcloud/dev-docs/plans/archived/nextcloud-trashbin.md)、[登出计划](../plans/module-iam-bidirectional-logout.md) |
| Immich `3.2.4-r2` | 不通过：真实客户端缺证据 | IMMI-R-007—R-009 的真实手机上传、后台备份、退出/撤权未验收；当前固定组合还受 Casdoor 撤权缺陷影响。见[私有计划](../../modules/immich/dev-docs/plans/immich-module.md) |
| PostgreSQL `18.4.0-r5` | 不通过：安全与既定功能缺口 | 管理员/Resource 密码进入 psql argv；CRED-R-012 要求的单独及 `--all` 轮换没有接入；真实版本往返升级证据未闭合。认证和扩展恢复的历史通过保留。见[凭据计划](../plans/credential-rotation.md) |
| user_portal `0.1.0-r1` | 不通过正式发布；功能验收已通过 | 账号、界面、隐藏 IAM 检查及四方退出均有后续通过记录；当前工作树尚无正式 Dockerfile 双平台构建/启动及相同候选的发布生命周期证据。见[门户计划](../../modules/user_portal/dev-docs/plans/archived/user-portal.md)及其后续私有计划 |
| VersityGW `1.7.0-r4` | 不通过：安全与真实验收缺口 | Resource SK 进入 CLI argv；S3-R-014/015/029 的真实 S3 操作、双 Consumer 权限隔离和空 workspace 恢复未执行。见[S3 计划](../plans/versitygw-module.md) |

## 确认的代码问题

### REL7-001 / P1：Casdoor 同一次失败同步会不断产生新的策略撤权任务

`planDirectoryRevocations` 每次调用都用 `time.Now()` 生成 `EventTimestamp`，不是复用待处理事件的
稳定时间。`sync` 在真正 LDAP 同步前先调用 `prepareLogouts`；后续同步失败时影子组仍保留旧状态。
下一次重试又生成不同时间，`prepareLogouts` 的去重条件明确要求策略时间相等，因此再次追加任务。

临时 Go overlay 调用当前真实 `sync`，仅替换 HTTP 对端并让 LDAP 同步持续失败；同一用户/同一撤权
连续重试三次，得到 **3 条 pending，期望 1 条**。与 2026-10-20 的 6547 条积压属于同一路径。
现有单元测试通过并未覆盖这条重试组合。影响 DIRSYNC-R-009/013 及当前发布的故障收敛要求。

代码：[时间生成](https://github.com/anas-project/ANAS/blob/e9511188/modules/casdoor/casdoor/helper/directory_revocation.go#L119)、
[去重](https://github.com/anas-project/ANAS/blob/e9511188/modules/casdoor/casdoor/helper/directory_revocation.go#L197)、
[同步顺序](https://github.com/anas-project/ANAS/blob/e9511188/modules/casdoor/casdoor/helper/directory_watch.go#L415)。
修复应保留同一次目录变化的撤权时间，同时允许重新准入后的下一次撤权产生独立任务。

### REL7-002 / P1：已删除用户的任务能阻塞其他用户的撤权

固定 `0006` 补丁的 `checkAnasRevocation` 在用户不存在时返回错误；`RevokeAnasSessions` 和
`DeliverAnasLogout` 均经过它。helper 的 `revokePreparedLogouts` 遇到第一条错误直接返回，后续独立
用户不再处理。空 subject 的投递记录也没有可完成的处理路径，会持续保留并导致健康失败。

临时 overlay 放入“已删除用户、另一活跃用户”两个持久任务，并使用补丁定义的缺失用户错误；
当前真实处理函数对第二个任务的调用数为 **0，期望 1**。这复核了历史问题仍存在于当前调用路径，
没有重新制造真实服务器故障。修复需保证已捕获的撤权意图安全处理及独立任务继续推进，不能简单丢弃全部失败任务。

代码：[提前返回](https://github.com/anas-project/ANAS/blob/e9511188/modules/casdoor/casdoor/helper/directory_revocation.go#L237)、
[缺失用户检查](https://github.com/anas-project/ANAS/blob/e9511188/modules/casdoor/casdoor/patches/0006-directory-revocation.patch#L248)。
既有 DIRSYNC-R-013 的有界会话撤销不满足；Casdoor 计划已重开，保留 r10 历史通过基线。

### REL7-003 / P2：PostgreSQL 和 VersityGW 将明文凭据传入进程参数

PostgreSQL 启动时使用 `psql --set=admin_password="$POSTGRES_PASSWORD"`，Resource ensure 使用
`--set=resource_password="$ANAS_RESOURCE_PASSWORD"`。`admin_sql` 直接把参数转交 psql。
关闭 SQL 日志不能移除操作系统进程参数中的明文。

VersityGW ensure 和 rotate 使用 `versitygw admin ... --secret "$ANAS_RESOURCE_SECRET_ACCESS_KEY"`。
本轮用只记录 argv 的假 CLI 执行原始 provision 脚本，确认固定虚拟标记进入 create-user 参数；
没有使用真实凭据。该做法违反发布检查表 §6 的 Secret 不进入 argv 要求；这是传递路径缺陷，
不声称已观察到真实密码被第三方读取。应改用固定版本支持的受保护输入方式；若须适配上游，先核实接口。

代码：[PG 管理员](../../modules/postgres/postgres/entrypoint.sh#L37)、
[PG Resource](../../modules/postgres/providers/relational_database/provision.sh#L48)、
[VersityGW](../../modules/versitygw/providers/object_storage/provision.sh#L85)。

### REL7-004 / P2：PostgreSQL 既定密码轮换要求仍未实现

`module.yml` 只有配置变更说明 `apply: rotate-postgres-password`，没有 `credentials.provides`；
Provider operations 只有 ensure/inspect，Hook 也没有对应轮换处理。这个 apply 文本不是可执行入口。
CRED-R-012 明确要求 `postgres.password` 能单独及随 `--all` 轮换，不能用 SCRAM 已生效代替此项。
这是已知设计欠账，不是新发现的认证绕过；本轮不新增或缩小验收要求。

## 证据与文档应如何解释

- 门户计划 §21.10/21.11 后续 **148/148 联动、107/107 账号、30/30 原生菜单** 已通过，覆盖旧 IAM
  父会话及另一浏览器保留。不能继续把 §20 的旧 Immich 网页会话失败写成当前未修复问题。
- Casdoor r13 的入口/语言/AD 强制改密有独立实测记录，但该轮明确只替换二进制，没有完整执行正式
  Dockerfile；0009 已进入后续补丁链，不能照抄 10 月 20 日“尚未部署 0009”的当前判断。
- Casdoor README 手写 `release` 与 manifest `developing` 冲突，需求 R-001 仍写固定 r10，与当前
  r13 不一致；本轮只登记为文档漂移，不自动降版或擅改需求。VersityGW R-029 含真实 E2E，已将其
  从完成的 M1.2 移到待执行 M2，避免统计把“单元通过”误作完整验收。
- PostgreSQL 认证、扩展升级、失败/SIGKILL 后匹配恢复有真实历史证据，不能笼统说“PG 没有实机验收”。
  新资源运行方式明确不阻塞本版 Immich；LLNG 的 Vikunja 后台退出例外和 Casdoor SAML SLO 后置决策继续有效。

## 本轮验证边界与后续顺序

本轮本机验证及源码/制品摘要记录在各配套计划末尾，不另建完整验收矩阵。原始输出、overlay、虚拟
CLI 及七个未发布 bundle 位于 `/tmp/anas-release-review-20261102/`；这是本地临时证据，未建立共享耐久归档。
包中的 source.commit 仍是 HEAD，必须结合 context/content digest 识别未提交的评审输入。

七个 Module 的 Go 包、门户 race、Casdoor 独立 helper/vet、127 项模拟 UI、19 项 Immich 补丁、Nextcloud
9 项驱动反例、双架构 hook bundle、静态 Compose、共享构建、升级目录和文档门禁通过。Immich harness
36 项中 1 项平台跳过。全仓 `go test ./...` 因三组 Runner 测试要求 Linux 文件系统而未通过；不能归为
目标模块生产缺陷，也不能宣布全仓全绿。原生 Linux host-action 门禁、当前正式镜像多平台构建/运行、
真实服务器 E2E、手机和 Registry 双端发布未在本轮执行。

下一步先修复两个 Casdoor 撤权缺陷和两类 argv 传密，再补既定 PG 轮换及各模块待验收项；固定同一
候选，在隔离 Linux 环境完成门禁与真实安装/升级/恢复。全部适用条件通过后才能提升 `release`。
