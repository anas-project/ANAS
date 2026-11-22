---
doc_type: plan
status: implementing
created: 2026-08-27
updated: 2026-11-22
---

# AI Agent 编排实施计划

验收依据是[AI Agent 编排集成要求](../requirements/ai-agent.md)的需求矩阵，设计依据是
[AI Agent 编排设计](../../docs/architecture/orchestration-design.md)。协作面是已集成的
`forgejo` Module，执行面依赖[Incus compute Provider 实施计划](../../../../dev-docs/plans/incus-module.md)的真实宿主验收。

**当前状态（2026-11-11 更新）：部分实施，不能验收完成。** 服务入口接通身份引导、webhook 入库、
周期对账，以及最小 inbox 消费：issue 评论显式 `@` Agent → 策略判定 → 在该 issue 回复一条评论（§35，候选实现，未验收）。
模型执行与部署身份核验仍未接通，故当前回复只能是拒绝原因或“未生成回答”；交互模板、排程、队列与执行仍未被调用。
同 CLI 多账号尚未实现；当前 `NewRegistry` 拒绝重复 runtime id。原“已完成”条目中存在未执行或失败
判据，本轮重新打开 M1/M2/M3/M5，保留以下历史测试日期与结果，不将组件测试等同于真实部署。

2026-10-23 已修复 outbox 明确失败重试、队列依赖与 issue 分页，并同步已确认的设计规则；
本地检查见 §32，隔离实测及评论接口假设的纠正见 §33；单组权限组件迁移及 PostgreSQL 18.4 补验见 §34。未部署业务服务或接通完整执行链路。此前设计整理记录继续保留。模型方向为 CLI + 一个模型账号组成 Agent；
实例模型调整复杂度中等，不增加独立服务。整体编排复杂度高；2026-10-15 已确认每 Agent 一个容器、一期不做项目隔离但支持多项目并发，
替代此前的每仓库讨论/每作业执行实例。控制面任务分支 + PR 发布和
“能继续正确工作”的恢复标准已确认；2026-10-13 同宿主 DATA_PATH 池已选，持久目录/备份契约仍待实施。本轮明确暂不实现。自主圆桌已明确移到二期 M11，一期人类显式 @；模板配置、执行模板、
程序控制命令/状态、宿主持久化、恢复与标签配色新增到 M12。不能用文档更新代替实现验收。

编排器**当前放在本仓库** `modules/ai_agent/orchestrator/`：它编译依赖仓库内的 `internal/computeclient`，
和 `forgejo` 的 actions-controller 处境相同，因此按同一个先例以 named build context 取共享代码。
**已决定后续独立为单独的 git 仓库**，届时 ANAS 只引用它发布的 docker image，本 Module 只留 manifest、
Hook 与文档。拆分时机未定（不阻塞任何里程碑），但从现在起按“可搬走”约束写：编排器不依赖 ANAS 内部
约定，只消费环境变量、配置文件与 Secret 文件；`internal/computeclient` 这类共享代码在拆分时要么随之
独立，要么改为按 Contract 调用。

**历史记录：2026-09-06 在 `finance.hlong.wang` 上对固定 `forgejo 15.0.7` 的 API probe**（24 项通过、0 项失败、3 项跳过），
结论回写在[要求文档 §15](../requirements/ai-agent.md)。复核推翻了实现里的五处假设，全部已修正并加了
回归测试：发 token 的端点、认证方式、`repositories` 的形态、可与仓库限定并存的 scope 集合、
token/SSH key 名称的唯一性，以及 webhook 存在性不能用列表判断。`AGENT-R-006` **走原设计，不启用
退化**；退化实现保留。

历史测试曾直接调用组件，对**真实 Forgejo 15.0.7 与真实 PostgreSQL 17** 验证：身份引导、轮换、webhook 登记、
入站去重、自触发过滤、重连后状态续接、对账不重复。

## 1. 里程碑

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M1：Module 骨架、身份凭据与事件入站 | AGENT-R-001—R-014 | 重新打开；历史组件验证保留，R-003 重启闭环未验收，R-006 文档凭据未接、R-008 新读取路径待真实验收；§33 的 PostgreSQL 16.13 迁移及 Forgejo 16.0.5 组件实测通过，§34 已补验 PostgreSQL 18.4 组件迁移，完整恢复仍待验 |
| M2：交互契约与产物入库 | AGENT-R-015—R-021、R-023—R-029 | 重新打开；组件测试保留，自动分发未接；圆桌 R-022 已移到二期 M11，R-017/R-024 待重新验收 |
| M3：单组使用权、仓库边界与审计 | AGENT-R-030、R-032、R-034—R-036、R-098—R-099 | 重新打开；单组声明、固定身份核对、LDAPS 读取和审计组件已替换（§34）；真实身份对应、部署接线、目录事件、批准失效与任务撤权仍未完成 |
| M4：执行面、分支策略与执行 issue | AGENT-R-037—R-044、R-065、R-071、R-100 | 未开始；**阻塞于** [Incus compute Provider](../../../../dev-docs/plans/incus-module.md) 的适用宿主验收与 Module 接入；M15 已交付容器档卷，本 Module 未接；统一发布已确认；同宿主 DATA_PATH 池及持久目录/备份流程尚未接通。每 Agent 一个容器、多项目并发（2026-10-15）；原生 RPC、任务级取消与结果移交待补；验证实例与直接推送（2026-10-16）未实现 |
| M5：排程、执行时机与队列 | AGENT-R-045—R-051 | 重新打开；R-047 取消/未知依赖组件已修复；交付核验及 R-048 真实事件到入队链路未接 |
| M6：记录、会话视图与可扩展性 | AGENT-R-052—R-061、R-070 | 未开始 |
| M7：真实部署验收 | AGENT-R-062、R-064 | 未开始；自主圆桌 R-063 移到二期 M11 |
| M8：补充的交互与安全约束 | AGENT-R-066—R-069 | 已完成；四条均已实现并有单元用例 |
| M9：Agent 发起的写操作与三类来源 | AGENT-R-072—R-078 | 未开始；提议档（`R-072`—`R-074`、`R-076`、`R-078`）不依赖执行面，可与 M6 并行；自主档与 MCP 写路径（`R-075`、`R-077`）排在 M6 之后 |
| M10：CLI + 模型账号实例模型 | AGENT-R-079—R-086 | 未开始；用户于 2026-10-09 明确要求，本轮仅完成设计整理；相关既有 ID 仍归原里程碑 |
| M11：二期自主圆桌 | AGENT-R-022、R-063 | 未开始；按用户本轮要求后移，不计一期验收；原有组件历史结果保留，不等于二期通过 |
| M12：交互、模板、恢复与持久数据补充 | AGENT-R-087—R-096 | 未开始；已整理设计；2026-10-12 明确控制命令丢尾文/不进上下文、DATA_PATH 保存；恢复标准已确认、不恢复 CLI 内部状态；同宿主 DATA_PATH 池已选，Module 目录声明与备份扩展未实现 |
| M13：Agent 审核 PR | AGENT-R-097 | 未开始；2026-10-16 用户要求增加并确认按设计 §3.10 实现：复用入站、授权、Agent 容器与原生审核接口 |

覆盖统计：100 个需求 ID，其中 R-031/R-033 已废弃；98 项有效需求全部有且只有一个里程碑归属。
2026-10-23 补入 R-098/R-099（M3）及验证规则变更人工审核 R-100（M4），R-097 Agent 审核 PR 仍归 M13。2026-08-30 补入 `R-065`—`R-071`：它们在设计文档中
一直存在，但此前没有进入矩阵，因此不会被任何阶段验收。2026-09-08 补入 `R-072`—`R-078`，对应设计
文档新增的 §3.5「Agent 自主建 issue：三档授权」、§5.8「Agent 侧的写路径」与 §6.5「Agent 发起的
写操作」。

## 2. M1 检查表

- [ ] 将引导路径迁移到 Forgejo 17.0.1 管理端 token API（2026-11-22 基线由 16.0.5 改为 17.0.1）；真实验证仓库限定、轮换和身份边界。
      2026-11-22：客户端已改用 `/admin/users/{u}/tokens`、去掉 `Sudo`（§37）；隔离 17.0.1 组件实测通过（§37.1），完整部署与轮换故障未验。历史 15.0.7/16.0.5 测试不作为 17.0.1 验收通过。


- [x] 用 `test-env/scripts/forgejo-agent-api-probe.sh` 对固定 `forgejo 15.0.7` 复核设计文档 §11 的
      上游事实，结论回写在[要求文档 §15](../requirements/ai-agent.md)。脚本本身也修了两处错误
      （token 端点、依赖 payload 形态）。投递语义与表单渲染仍需接收端与 Web 表单，留待 M2。
- [x] ~~建立 `anas-agent` 上游项目骨架~~：改为仓库内 `modules/ai_agent/orchestrator/`，理由见上。
- [x] 新增 `modules/ai_agent`：manifest、Hook、Compose、`relational_database` 消费、双语文档。
- [x] 实现 Agent 账号、token 与 SSH key 的无人值守引导与轮换，含按仓库限定不可用时的退化路径
      （`ScopingPerRepoAccount`）。
- [x] 注册系统 webhook 并实现 ingress 验签、inbox、202 快返、周期对账与自触发过滤。
- [x] 修复 outbox 预约状态：明确未写入可重试，完成重复跳过，在途/未知显式报错；MemoryStore 并发与故障测试通过。
- [x] issue 列表读取全部分页，失败不返回部分结果；对账完整入库后推进游标并回读同秒边界。
- [x] 按真实接口纠正评论读取：16.0.5 单 issue 评论一次完整返回，忽略 page/limit；撤回错误翻页循环，截断响应拒绝（§33）。
- [x] 在隔离 PostgreSQL 16.13 验证旧表迁移、重复迁移、并发认领及连接池重开；Forgejo 16.0.5 验证真实写入丢响应后不重发（§33）。
- [x] 当前 PostgreSQL 18.4（18.4.0-r5）补验存储、旧表/审计迁移、重复迁移、并发认领与连接池重开（§34）。
- [ ] 容器/daemon 重启与未知结果查证仍待验证；正常输入保存与持久消费未接通，不能据组件修复宣称副作用恢复完成。
- [x] 对真实 Forgejo 与 PostgreSQL 的 e2e：实现为 opt-in 的 Go 测试而不是 shell 脚本
      （`TestM1AgainstLiveDependencies`、`TestForgejoAdminAgainstLiveInstance`、`TestPostgresStore`）。
      它们驱动的是控制面自己的代码路径，shell 只能从外部戳 API，戳不到 outbox 幂等与重连续接。
      同一轮真实依赖运行还顺带覆盖了矩阵只要求「单元」的 R-009、R-011—R-014（webhook 登记与密钥轮换、
      10 次重复投递只落一行、对账重复扫描不增长、Agent 自身事件被丢弃）。这些不进 §10 的 e2e 记录表，
      因为那张表只登记矩阵要求 e2e 的条目。
- [ ] 容器级重启 e2e（`server-ai-agent-restart-e2e.sh`）：需要整套 ANAS 部署起来，等 M4 有执行面后
      和隔离、取消等一起做。

## 3. M2 检查表

- [x] 由 Agent 注册表生成 issue 表单模板与 `config.yaml`，注册表变化触发重新生成并走 PR。
      五个模板在真实 `forgejo 15.0.7` 上被识别为 issue form（字段类型、id 与 front matter 标签均正确）。
- [x] 实现表单答案解析与容错、越权选项降级说明、创建后指派。
- [ ] 状态评论、reaction、串行回合已有组件；补齐持久事件消费与回复分发后复验 R-019/R-021；主持委派和 R-022 已移至二期 M11。
      2026-11-11：持久 inbox 消费与 `@` 单条回复已接入（§35，单元测试）；单消费者顺序处理，尚未使用 `TurnQueue`/中断与状态评论，R-019/R-021 未复验。
- [x] 实现标签与命令的等价映射，运行参数不进标签。
- [x] 实现文档由控制面经 contents API 提交、路径白名单、commit 永久链接与执行依据冻结。
- [x] 实现引导 issue：探测既有约定、问卷、提交 `.anas-agent.yml` 并开 PR。
- [x] **表单答案的渲染格式已实测**：渲染在服务端（`issue_template.RenderToMarkdown`），因此
      `TestFormRenderingAgainstLiveForgejo` 用脚本化的表单提交跑通了真函数，无需人工。结论见
      [要求文档 §15](../requirements/ai-agent.md)；顺带发现 front matter 的标签只是页面预勾选，
      Agent issue 的识别因此改为读正文而不是读标签。R-015/R-016 的矩阵验证方式是「单元」，
      因此这轮真实环境验证不进 §10 的 e2e 记录表。

## 4. M3 检查表

2026-10-23 按用户确认的单组方案重排。旧组件曾在 Forgejo 15.0.7 验证角色推导、覆盖、team 快照、
`Veto`/`LiftVeto`、审计与 `Recheck`；历史测试记录保留，旧授权代码和测试已在 §34 替换，不能作为下列新判据的通过证据。
`--group-team-map` 和 `agent-grant` 命令外壳不再是本 Module 的实施任务；Forgejo 自身如何配 team 与本方案无关。

- [x] Hook/分组声明收敛为 `CAP_ai_agent_use`；旧组成员不自动迁移，成员管理仍由管理员处理（R-032 组件，§34）。
- [x] 只读 LDAPS 查询组件：稳定标识、有效账号、直接/递归/主组，查询失败拒绝，不保留权限缓存（R-032 组件，§34）。
- [ ] 接入 Module LDAPS 配置及只读凭据，真实验证查询语义并订阅目录事件处理撤权（R-032/R-099）。
      2026-11-12：LDAPS 配置与共享只读 bind 已接入服务（§35.3，单元测试）；真实查询、目录事件未做。
- [ ] 可靠关联 Forgejo 固定用户 ID、外部认证源（§35.4 信任 `source_id > 0`）与目录身份锚点，验证改名、同名重建不误继承（R-032）。
      2026-11-22：隔离 Forgejo 17.0.1 + Samba 4.23.6 组件实测通过，同名重建旧 ID 被拒；并修复权限响应缺身份字段的缺陷（§38）。真实 IAM OIDC `sub` 未验。
- [x] 策略组件取消按仓库角色推导动作集、个人覆盖和独立否决逻辑；组成员可请求全部启用 Agent，管理员无例外（R-032 组件，§34）。
- [ ] 验证人的仓库可见性与机器人的仓库限定凭据；组内 read 用户可请求写入，私有不可见仓库必须拒绝（R-030/R-098）。
- [ ] 开始、恢复及外部发布前复核资格/访问，检测撤权后停止相关任务、失效提议/批准并阻止迟到发布（R-035/R-099）。
- [ ] 接入含拒绝的审计，记录人/目录锚点/Agent/仓库/动作/依据；任务配置只能收窄（R-034/R-036）。
      2026-11-11：`@` 回复路径已调用 `Decide` 并落审计（§35）；部署未注入 `PermissionReader`/`MembershipReader`，判定一律拒绝。
- [ ] 在真实 Samba DC + Forgejo 16.0.5 验证成员/非成员、管理员未入组、移组/停用、目录故障与在途发布竞态（R-032/R-098/R-099）。

新使用组声明及权限读取组件已有实现；上述部署和执行路径尚未接通。已勾选的是组件步骤，不代表相关需求整体或本里程碑通过。

## 5. M4 检查表

> **当前不开工**：本里程碑整体等 [Incus compute Provider](../../../../dev-docs/plans/incus-module.md)
> 完成真实宿主验收。在那之前不提前实现控制面侧的半截执行逻辑，避免对着未验证的 Provider 行为写
> 适配代码。

- [ ] 实现每 Agent 一个容器的归属/空闲停止/重建，讨论与执行共用；同 Agent 至少两个项目并发，不做项目安全隔离；迁移旧 `repo|job` 配置（R-037/R-049）。
- [ ] 实现每 job 独立 clone、每 issue 明确 thread/session 绑定与工作分支；恢复不使用最近会话（R-038）。
- [ ] 实现 CLI 不持有 Git 写凭据、作业所需只读仓库能力、Agent 原生共享认证与出网 allowlist；秘密不进入部署环境/日志（R-039）。
- [ ] 实现控制面统一发布：任务分支/PR 与满足条件时的直接推送（验证通过、验证规则确认未变、无风险声明、`user_can_push`，且发布资格有效）；结果移交/重试、预期 SHA 校验；目标前进先失效批准并暂停，重新批准后才整合验证（`R-040`）。
- [ ] 实现执行 issue 的创建、依赖与交叉引用、结束回写与关闭拆分开关。
- [ ] 实现任务级取消：原生中断、工具退出确认、停止后发布拒绝、普通消息暂停且保留；共享容器/app-server 不作为兜底终止目标；重复取消/退出超时验收（R-043/R-087）。
      覆盖停止与启动/自然完成/在途发布竞态、任务 context 已取消但清理仍可执行；退出未知不启动替代运行。
      固定版证据与验证场景见 §28；Codex 优先验证最后订阅者卸载/closed，Pi 清队列后 abort/settled，Claude 原始控制协议及后台清理仍待固定 Linux 二进制验证。
- [ ] 实现发布范围检查：按批准时冻结范围，检查新增/修改/删除/重命名两端，越界拒绝整份成果并回写原因；不先筛除越界文件，也不宣称共享容器内写入隔离（R-065）。
- [ ] 实现验证实例：应用结果核对树摘要、按冻结基线命令复跑测试/lint、失败报告交回同一会话；轮数/预算用尽仅在发布资格仍有效时发 WIP PR，主动停止/撤权/批准失效只保存不发布，环境故障分开处理、未声明如实记录（R-071）。
- [ ] 对验证配置/入口/脚本和测试删除、跳过、断言削弱强制人工 PR；按冻结基线判定，无法确认也禁止直推（R-100）。

## 6. M5 检查表

- [x] 实现执行前预估、`due_date` 校验与风险标记。预估由 Agent 给出（`Estimate.Valid` 要求有产出者
      和时长），没有预估即视为有风险而不是默认能赶上；墙钟上限取 `min(预估×2, 部署上限)`，预估抬不高
      部署上限。
- [x] 修复取消/未知依赖放行：只有 `JobDone` 满足依赖；缺失、失败、取消、等待/运行与环均不放行（组件测试）。
- [ ] 真实交付核验后才能设置 `JobDone`：代码需合并/直推成功，文档需约定固定产物可读；关闭事件只触发核查。
      接通后复验排序（依赖 → 截止 → 优先级/入队时间）、环提示及串行/并行配置；并发上限受主机门槛压制。
- [ ] `now`/`at`/`on`/`hold` 解析、匹配和超时已有单元验证；真实事件触发到入队尚未接通。可等待的事件集合是封闭的——
      只包含控制面已订阅的 webhook，否则那是一个永远等不到的等待；每个等待都有超时。
- [x] 实现实际耗时写回 Forgejo 原生工时记录，归属到执行的 Agent 账号。
- [x] 实现置顶队列 issue 的维护与置顶不可用时的降级：置顶失败不是错误，队列照常维护，正文如实说明
      没有置顶。

## 7. M6 检查表

- [ ] 实现事件、轮次、作业、判定、产物与每日汇总记录，含 token 与花费。
- [ ] 实现上下文组装的 provenance 过滤与会话重建降级。
- [ ] 实现登录认证卷和持久工作记录；正常停止再启动、异常退出、重建/丢失 session 后均可继续正确工作；完整代码目录可重建，必要未发布变更不得丢失（R-054/R-092）。
- [ ] 停容器前暂停该 Agent 派发，逐任务确认工具退出、保存检查点；保存失败阻止正常停止/重建，空闲清理也检查待保存成果（R-054/R-092）。
      文件校验落盘与数据库引用分别确认；覆盖空间不足、文件已存但数据库失败、提交回执丢失、同键内容不符和结果文件损坏；仅保存成功后复用现有强制 Stop，并用 Inspect 确认。
- [ ] 启动按原暂停原因逐任务核对账号、授权/批准/预算和提交/PR；主动 `/stop` 不自动续跑，异常仅恢复最近确认检查点并说明未保存部分（R-043/R-054）。
      控制面单独重启时先查仍在 guest 的旧运行，不用 WaitForGuest 代替运行时/登录/任务就绪，不重复启动。
- [ ] 实现进度节流、脱敏、分层保留与导出。
- [ ] 实现终端附着的统一使用组/仓库检查（管理员无例外）、只读默认、显式输入归属与撤权断开（R-057）。
- [ ] 实现预算与墙钟硬上限截断。
- [ ] 验证注册表驱动：新增一个运行时不改控制面分支逻辑，思考强度使用原生取值。
- [ ] 实现模型凭据的三形态、不回显导入、有效期查询与轮换、临近过期告警、认证失败熔断与席位调度
      （`R-070`）。

## 8. M7 检查表

- [ ] 在固定 `forgejo 16.0.5` 与真实 Incus 宿主完成端到端链路并记录证据；旧版记录不转记为新版通过。
- [ ] 记录控制面常驻资源、单作业资源、典型作业墙钟与花费。
- [ ] 同步 Module 双语文档、配置参考与 `dev-docs` 状态。

## 8.1 M8 检查表

这四条来自设计文档但此前漏进矩阵。2026-09-10 对着 M2/M3 的实现逐条核对，结果如下：

- [x] **`R-066` 风险声明**：`resolveCompletion` 早已把声明了风险的 issue 从"直接提交"降级为 PR 并
      写明理由；核对时发现缺的是另一半——"强制人工批准"没有守卫，因为现在还没有自动批准通道，
      所以是"碰巧成立"。已补 `AutoApprovalAllowed`：声明风险即禁止任何策略性自动批准，
      并带上原因。趁着没有自动批准路径先立闸，比等引入时再想起来便宜。
- [x] **`R-067` `/split` 与 `/summarize`**：核对时只有命令壳——命令表、授权动作与
      `ForgejoIssues.AddDependency` 都在，但非测试代码从未调用。已补 `split.go`：`Split` 建子 issue
      （正文用 `RenderIssueForm` 写回表单形状，因此继承是字面的，由同一个解析器读，不产生第二份
      配置表示）、把父 issue 标成被它阻塞、两侧各留一条交叉引用；`Summarize` 把讨论提交为文档并回
      一条指向 commit 的评论。两者都走 outbox，重复命令不会开第二个 issue。依赖被实例拒绝时不吞掉
      整次拆分——子 issue 与交叉引用仍然成立，只把失败写进结果。
- [x] **`R-068` 非模板 issue 不触发**：`LooksLikeAgentIssue` 此前只被测试调用，没有接线。已补
      `ShouldEngage`（`engagement.go`）：模板 issue 直接参与，普通 issue 只有指派 Agent 账号或
      `@` 到账号才唤起，其余一律不介入且给出原因。识别读正文不读标签——front matter 的标签只是
      新建页预勾选，取消勾选或走 API 提交都不会带上。近似匹配（prose 里提到运行时名、
      `@account-staging`、邮箱里的 `@`）都不算召唤，有对应用例。
- [x] **`R-069` 四级解析**：已实现。`ParseConventions` / `InferConventions` / `BuiltinConventions`
      三个产出者由 `onboarding.go` 按 `.anas-agent.yml` → 引导 issue → 既有约定推断 → 内置预设的
      顺序短路返回，`RepoConventions.Source` 记录命中层级；内置预设保守（仅文档目录、强制 PR、
      禁止直接提交）。本轮只做核对，未改代码。

## 8.2 M9 检查表

提议档先做，它不需要往工作实例开任何入口；自主档与 MCP 写路径等执行面就位后再开工。

- [ ] 建 issue 的三档模型与 `repo_settings.agent_issue_tier`、`agent_write_ops`、两级配额字段（`R-072`）。
- [ ] 提议评论的渲染、`/accept` 与 `/reject`、reaction 确认、过期作废（`R-073`）。
- [ ] `issue_proposal` 与 `issue_provenance` 两张表，以及归属人失效即作废在途提议（`R-074`）。
- [ ] 自主档的每作业/每日配额与标题指纹去重，超限降级回提议档（`R-075`）。
- [ ] `ai:proposed` 标签、交叉引用、`job_id` 溯源块，且不打 `ai:auto`（`R-076`）。
- [ ] `anas-agent-mcp` 白名单写路径：幂等键、`decision` 记录、预算计入、拒绝未列出的操作（`R-077`）。
- [ ] 上下文组装按 `issue_provenance` 过滤 Agent 自建 issue 的正文（`R-078`）。

## 8.3 M10 检查表

只实现本次明确要求的 Agent 实例模型，不把旧设计的高复杂度部分一起启动。

- [ ] 分离 CLI 能力目录和实例配置，校验同 CLI 多账号与实例唯一性（R-079、R-080）。
- [ ] 采用稳定 `agent_id`；显示名与凭据轮换不改身份（R-081）。
- [ ] 将身份表/注册表、模板、标签、指派、授权审计、命令、会话、job、用量和 provenance 的引用改为实例
      （R-082）；旧 `codex` 等引用必须由管理员显式映射到某个实例，禁止猜账号；不再生成实例权限组，新使用组成员必须显式确认。
- [ ] 验证实例认证目录与会话隔离（R-083、R-084），同时核对 CLI 的全局环境、凭据库与 provider 选择。
- [ ] 验证实例启停、状态、任务控制与独立认证故障（R-085）；按 M4 的 job 隔离要求实现取消不影响其他作业。
- [ ] 显式实例不可用时拒绝并说明（R-086），同步原 R-017 的降级解析测试。
- [ ] 用两个 Codex 账号加一个 Pi API 账号完成真实隔离、续接和控制验证；无可用凭据时记录阻塞，不用
      fake 账号或目录存在性替代真实账号验证。模型凭据刷新与共享额度仍按 M6 的 R-070 验收。

迁移顺序：先做配置和稳定 ID，再改交互/授权引用，最后接认证、会话与任务控制。迁移前暂停派发并保存
数据库/会话备份；发现旧引用歧义则停止迁移，不为正在运行的作业换账号。当前无独立发布的多账号 schema，
不新增永久兼容层；具体 schema 与恢复方案随实施评审，不能直接使用设计中的 YAML 示例部署。

## 8.4 M11 二期检查表

- [ ] 持久主持委派与内部回复路径，保持机器人 webhook 自触发过滤。
- [ ] 主持唯一性、轮数/预算/墙钟/无回应上限与截断说明（R-022）。
- [ ] 在真实部署完成自主圆桌收敛并产出文档（R-063）。

一期的人类显式 @ 由 M12 的 R-091 验收，不用二期未实现作为一期阻塞，也不把普通 @ 测试算成圆桌通过。

## 8.5 M12 检查表

- [ ] 逐一实现设计 §3.1 的 13 个注册命令分类，并核对设计中的确认/队列等未注册命令；控制命令声明参数外尾文丢弃，不进模型/摘要/重建上下文，无需生成内容不调用模型（R-087）。
- [ ] 另行保留已排队的普通人类任务消息；不能因丢弃 stop 尾文就清空所有历史待处理消息。
- [ ] 程序独占权威状态，首次评论创建、重启接管及超时查证满足唯一性（R-088；复用 R-019）。
- [ ] 配置模板集，支持 issue 中新增/修改模板请求并经配置 PR 生效；保护控制字段与版本，只更新受管文件；按文档执行模板冻结输入（R-089、R-090）。
- [ ] 人类 @ 不同实例逐次处理；机器人 @ 不启动自主讨论（R-091）。
- [ ] 持久材料保存到 DATA_PATH；采用同宿主 DATA_PATH 受管池，完成必要产物保存确认，验证取消/重建后数据保留（R-092；复用 R-054）。
- [ ] 在 issue 全分页和评论完整读取的基础上，接通正常消息快照、来源、恢复摘要和固定引用；快照成功后推进持久消费游标（R-013/R-093）。
- [ ] 丢弃 CLI session、重建实例后从最近已确认检查点继续，核对副作用与授权，恢复已保存变更，不要求原生 resume（R-054/R-093）。
- [ ] 按功能创建/更新标签颜色，规范化 #/大小写，保留人工标签（R-094）。
- [ ] 冻结 Module 持久目录声明，认证卷按 credential 隔离、只挂对应 Agent 容器，原生机制协调刷新，代码目录临时；保持 managed-only（R-070/R-095）。
- [ ] 同宿主 DATA_PATH 池与统一恢复点：Provider 卷捕获/导入、Incus 停写、失败恢复、认证失效与发布对账（R-096）。

2026-10-12：控制命令尾文丢弃、不进上下文已确认；持久位置更新为 DATA_PATH。统一发布任务分支 + PR 和工作恢复标准随后已确认，
2026-10-13 已选择同宿主池，目录声明及备份接口草案待评审。本轮只整理设计，不能开始实现。

## 9. CI 门禁

| 门禁 | 最近全绿提交 |
| --- | --- |
| `go test ./...` | M1 落地时全绿（未提交） |
| `go run ./cmd/gen-module-docs --check` | M1 落地时全绿（未提交） |
| `npm run docs:check-requirements` | M1 落地时全绿（未提交） |
| `npm run docs:check-requirement-status` | M1 落地时全绿（未提交） |
| 渲染产物 `docker compose config --quiet` | M1 落地时全绿（未提交） |

真实依赖测试的跑法（默认 skip，不进 CI）：

```sh
AI_AGENT_TEST_DSN='postgres://user:pass@host:5432/db?sslmode=disable' \
AI_AGENT_TEST_FORGEJO_URL=http://127.0.0.1:13000 \
AI_AGENT_TEST_FORGEJO_USER=<管理员> AI_AGENT_TEST_FORGEJO_PASSWORD=<口令> \
AI_AGENT_TEST_FORGEJO_ORG=<组织> AI_AGENT_TEST_FORGEJO_REPO_IN=<仓库A> AI_AGENT_TEST_FORGEJO_REPO_OUT=<仓库B> \
  go test ./modules/ai_agent/orchestrator -run 'Live|TestPostgresStore'
```

## 10. e2e 执行记录

| 需求 ID | 脚本 | 环境 | 执行日期 | 结果 |
| --- | --- | --- | --- | --- |
| R-003 | `TestM1AgainstLiveDependencies` | PostgreSQL 17 + 重连续接 | 2026-09-06 | 通过（容器级重启待 M4） |
| R-005 | `TestM1AgainstLiveDependencies` | Forgejo 15.0.7 管理端引导 | 2026-09-06 | 通过 |
| R-006 | `TestForgejoAdminAgainstLiveInstance` | token scope 与仓库限定（含越界读写） | 2026-09-06 | 通过 |
| R-007 | `TestM1AgainstLiveDependencies` | token/SSH key 轮换，轮换后仅一份存活 | 2026-09-06 | 通过 |
| R-027 | `TestM2AgainstLiveForgejo` | 空仓库首次启用：探测约定、开问卷、提交 `.anas-agent.yml` 并开 PR | 2026-09-06 | 通过 |
| R-032 | `TestPolicyAgainstLiveForgejo`（历史）；待新增单组直读用例 | 历史 team 投影；新目标为 LDAPS 读 `CAP_ai_agent_use`、稳定身份、全部启用 Agent、管理员无例外 | 2026-09-06 | 旧判据部分通过；2026-10-23 新判据未执行 |
| R-037 | 待新增 `test-env/scripts/server-ai-agent-isolation-e2e.sh` | 每 Agent 一个容器，同 Agent 两项目真实并发、原生刷新、取消 A 不停 B、独立上下文与结果；容器重建后正确恢复，不宣称项目安全隔离 | — | 待实现 |
| R-039 | `server-ai-agent-isolation-e2e.sh credentials` | CLI 无 Git 写凭据，必要只读/模型凭据按作业隔离与清理 | — | 待实现 |
| R-040 | 待新增 `test-env/scripts/server-ai-agent-branch-pr-e2e.sh` | 任务分支/PR 发布、直接推送条件；资格有效时保护分支/风险降级 PR；目标前进暂停并重新批准，结果重试与冲突重新验证 | — | 待实现 |
| R-041 | `server-ai-agent-branch-pr-e2e.sh exec-issue` | 代码合并/直推成功、文档固定产物可读后解除依赖；仅关闭或创建 PR 不放行 | — | 待实现 |
| R-042 | `server-ai-agent-isolation-e2e.sh egress` | 出网 allowlist | — | 待实现 |
| R-043 | 待新增 `test-env/scripts/server-ai-agent-cancel-e2e.sh` | 取消 A 不停同 Agent 的项目 B；主动停止状态跨容器重启保留，不自动续跑 | — | 待实现 |
| R-044 | `server-ai-agent-cancel-e2e.sh idempotency` | 明确失败重试、成功重复跳过、远端成功/本地回执丢失先查证；重启不盲目重发 | — | 待实现 |
| R-048 | `TestTimingsParseAndWriteBackTheirLabel` 等单元用例 | 立即/定时/事件触发与等待超时 | 2026-09-06 | 通过（事件到达的真实投递待 M6 接收端） |
| R-050 | `TestSchedulingAgainstLiveForgejo` | 真实 Forgejo 的工时回写 | 2026-09-06 | 通过 |
| R-054 | 待新增 `test-env/scripts/server-ai-agent-session-e2e.sh` | 正常停止后启动、丢 session/重建、异常退出后按最近检查点继续；恢复未发布变更、对账且不重复副作用 | — | 待实现 |
| R-057 | 待新增 `test-env/scripts/server-ai-agent-terminal-e2e.sh` | 成员/非成员/未入组管理员，默认只读、显式输入与撤权断开 | — | 待实现 |
| R-058 | `server-ai-agent-schedule-e2e.sh budget` | 预算与墙钟截断 | — | 待实现 |
| R-065 | `server-ai-agent-branch-pr-e2e.sh scope` | 新增/修改/删除/重命名两端越界或命中禁改路径时拒绝整次发布；不以结果过滤当执行隔离 | — | 待实现 |
| R-071 | `server-ai-agent-branch-pr-e2e.sh tests` | 验证树一致、失败反馈后修复；轮数用尽且资格有效才发 WIP PR；停止/撤权/批准失效保存不发布；环境故障单列 | — | 待实现 |
| R-062 | 待新增 `test-env/scripts/server-ai-agent-full-e2e.sh` | 讨论 → 文档 → 批准 → 执行 issue → PR | — | 待实现 |
| R-063 | `server-ai-agent-full-e2e.sh roundtable` | 多 Agent 自主圆桌收敛 | — | 二期 M11；未实现/未执行 |
| R-064 | `server-ai-agent-full-e2e.sh baseline` | 资源与成本基线 | — | 待实现 |
| R-073 | 待新增 `test-env/scripts/server-ai-agent-proposal-e2e.sh` | 提议渲染 → 人确认 → 建 issue；未确认不创建 | — | 待实现 |
| R-075 | `server-ai-agent-proposal-e2e.sh quota` | 配额超限与标题指纹去重后降级回提议档 | — | 待实现 |
| R-083 | 待新增 `server-ai-agent-accounts-e2e.sh auth` | 同 CLI 两个真实账号，分别认证并验证不可借用对方或全局凭据 | — | 未执行；M10 未实现 |
| R-084 | 待新增 `server-ai-agent-accounts-e2e.sh sessions` | 同 repo/issue 两个实例，容器重建后分别恢复各自工作主题 | — | 未执行；M10 未实现 |
| R-085 | 待新增 `server-ai-agent-accounts-e2e.sh control` | 独立启停与任务控制，一个账号认证失败时其他实例继续 | — | 未执行；M10 未实现 |
| R-090 | 待新增 `server-ai-agent-document-execution-e2e.sh` | 需求文档冻结 → 批准 → 执行，修改依据使批准失效 | — | 未实现/未执行 |
| R-091 | 待新增 `server-ai-agent-mentions-e2e.sh` | 人类 @ 两个独立实例；机器人 @ 不自触发 | — | 未实现/未执行 |
| R-092 | 待新增 `server-ai-agent-session-e2e.sh host-data` | 真实宿主重建/取消后保留工作记录、必要日志和未提交产物 | — | 同宿主 DATA_PATH 池已选；结果保存与 Module 卷/备份接入未完成，未执行 |
| R-093 | 待新增 `server-ai-agent-session-e2e.sh reconstruct` | 跨分页 issue 丢失 CLI session 后恢复，重复投递不重复写入 | — | 恢复标准已确认，未实现/未执行 |
| R-096 | 待新增受管卷备份/恢复与 AI Agent 联合用例（接口评审后命名） | 同宿主池、snapshot/copy 一致覆盖、空 daemon 导入、认证失效和外部发布对账 | — | 设计草案；未实现/未执行 |
| R-097 | 待新增 `server-ai-agent-pr-review-e2e.sh` | 单组成员请求审核与 `/review`；自动审核操作人归属；固定 head 评论幂等，`COMMENT` 不计入批准，复跑测试需明确任务批准 | — | 未实现/未执行 |
| R-098 | 待新增 `server-ai-agent-access-e2e.sh repository` | 组内 read 用户可驱动机器人写入；本人不可见仓库拒绝，机器人仓库范围/分支保护不绕过 | — | 未实现/未执行 |
| R-099 | 待新增 `server-ai-agent-access-e2e.sh revoke` | 移组/停用/仓库撤权、目录故障、排队与运行中撤权、发布竞态，重新入组不恢复旧批准 | — | 未实现/未执行 |
| R-100 | 待新增 `server-ai-agent-branch-pr-e2e.sh verification-rules` | 修改 npm/make 入口、调用脚本、CI、删/跳测试或减弱断言，以及无法判断的动态调用，均禁止直推并要求人工 PR；不能通过结果树放宽规则 | — | 未实现/未执行 |

## 11. 当前阻塞

- M12 尚未实现完整链路；`ParseCommands` 已丢弃无参数命令 value，但缺统一参数语法、上下文排除和按需模型调用；分页已修复，正常输入保存/消费与状态首次创建仍缺持久幂等闭环。
- 容器进度恢复尚未接通：正常停机前跨全部任务的保存确认、失败阻止停机/重建、启动副作用对账与主动停止保留未实现；不能把认证卷存在或原生 resume 当 R-054/R-092 通过。
- 退出/保存接口缺口：当前 Stop 实为 `--force` 且无停止后查证；ExecStdin 丢弃输出，Artifact 只处理文档/Forgejo；Store 无持久作业/检查点接口。流式导出建议、文件与数据库确认和停止前保护均未实现，详见 §27。
- 同宿主 DATA_PATH 受管池方向已选；当前 Compose 仅有 sessions 挂载，Module 未声明持久目录，池位置/备份覆盖/Incus 停写未接通，不能满足 R-092/R-095/R-096。
- 历史[复核 F1—F8](../reviews/2026-10-09-agent-instance-design-review.md)的缺口不能整体视为关闭；outbox/依赖/分页组件已在 §32 修复，发布凭据设计冲突已随 R-039 改写解除；
  文档已校正身份与支持状态，不能把“文档已改”当作实现通过。
- CLI + 账号实例未实现；实际账号认证、刷新、会话与跨账号隔离均未实测（M10 / M6）。
- 2026-10-15：单 Agent 容器拓扑已确认，但 compute 没有双向持久 CLI 通道/guest 作业退出确认；
  Codex 后台工具/子代理清理、Claude 固定二进制并发刷新与停止、Pi 脱离跟踪进程、认证白名单挂载均未验收。
  `TurnQueue.Interrupt` 的 context 取消不能当 R-043 通过，取消不得杀共享容器；R-065 已经用户明确改为发布边界，完整结果的路径检查仍未实现。
- 2026-11-11：`main.go` 已接 inbox consumer（仅 `@` 回复）、`PolicyEngine` 与 `TokenSink`（内存 token，重启时轮换一次补发）。
  仍阻塞：(1) 模型回答——`UnavailableResponder` 返回 `ErrModelUnavailable`，等 compute 双向持久 CLI 通道与 guest 作业退出确认；
  (2) 身份核验——LDAPS 与 Forgejo 读取器均已接入（§35.3、§35.4）；2026-11-13 用户确认改为信任任一外部认证源，
      不再需要交付源 ID。剩余是真实环境验证：IAM `sub` 即目录稳定标识、Samba 查询语义、Forgejo 只有一个外部源；
  (3) 交互模板/排程/队列/串行回合仍未调用。完整链路需覆盖重启恢复（R-003）。
- 发布凭据 R-039/R-077 已按控制面统一发布对齐，尚未实现；R-008 管理凭据读取用途仍待确认。
  R-041/R-047 依赖成功条件已明确，真实交付状态读取未接；R-028/R-035 的批准人来源不能由对账 issue 作者代替。
- R-040/R-043/R-065/R-071/R-100：停止后发布拒绝、目标前进重新批准、完整路径检查与验证规则变更人工审核均只完成规则修订，运行门禁待实现。

- `AGENT-R-048` 的事件触发只验证了解析、匹配与超时三段；**"真实投递到达后作业入队"**这一段要等
  接收端把 `pull_request` / `action_run_*` 分发到等待中的作业，属于 M6 的记录与分发面。
- webhook 的**投递语义**（超时、重试、可否手动重投）仍未复核：需要一个真实的接收端，属于 M2。
  当前实现按“至多一次”设计，对账是补偿手段，这条不阻塞 M1。
- Incus M15 已完成容器档受管卷及相应历史实机检查；AI Agent 接入未完成，不继承其端到端通过结论。
  执行面仍需适用宿主与容器/VM 镜像验收、命令执行能力、同宿主产物移交与受管卷备份；以 Provider 当前计划为准。
- R-032/R-098/R-099：Hook 已只声明 `ai_agent_use`、`permissions.go` 已不借 Sudo 读 team（§34，2026-11-11 复核工作树一致；
  HEAD 中旧 Hook 仍生成分层组，该改动尚未提交）。LDAPS 配置交付、稳定身份对应、撤权与开始/发布前检查均未接；
  历史 team 投影测试不计入新判据，不宣称单组方案已可用。
- `modules/ai_agent` 的镜像尚未推到 registry；`.github/images.json` 已登记构建条目。

## 12. 文档同步

2026-10-09：已同步设计、需求 R-079—R-086、M10 与重开的里程碑、双语 README/技术文档、架构入口及
中英文索引；新增当日复核并登记评审索引。旧评审与原始研究保持历史状态，运行代码未改。

| 文档 | 需要的变更 | 状态 |
| --- | --- | --- |
| [编排设计](../../docs/architecture/orchestration-design.md) | 从 `docs/architecture/` 迁入组件目录，站内留一页指针；§14 删除“评审后才产出需求与计划”的过期表述 | 已完成 |
| [与 Forgejo 互操作的规则](../../docs/forgejo-interop.md) | 编排器侧规则迁入组件目录；上游固定版本事实留在 [`docs/developer/forgejo-interop.md`](../../../../docs/developer/forgejo-interop.md) 基线，两份不重复 | 已完成 |
| [看板接入调研](../../docs/research/kanban-integration.md) | 调研正文迁入组件目录，站内研究索引留指针 | 已完成 |
| [设计评审](../reviews/2026-09-05-orchestration-design-review.md) | 随组件迁入，`dev-docs/reviews/index.md` 改指向新位置 | 已完成 |
| `modules/ai_agent/README.md`、`README.en.md` | 增加“组件文档一览”，指向本目录下全部文档 | 已完成 |
| [Forgejo Module 设计](../../../../docs/architecture/forgejo-module-design.md) §2.2 | 2026-09-13 曾改写为双源形态；2026-09-20 撤回并收敛为 OIDC-only（`FORGEJO-R-063`—`R-065` 废弃）。§6.2 的秒级撤权改由本 Module 自订阅目录事件承担 | 已完成 |
| [IAM Provider 要求](../../../../dev-docs/requirements/iam-provider.md) §1.6 | 登记“禁止自助修改 `mail`/`sAMAccountName`”。原动机是 `ACCOUNT_LINKING=auto`，该形态已撤回；该条独立成立并保留——两家 Provider 都保存目录影子记录，自助改邮箱会直接进入 OIDC 的 email claim | 已完成 |
| `test-env/scripts/forgejo-agent-api-probe.sh` | 注释与报告中的设计文档路径改为组件目录 | 已完成 |

以下 §13—30 保留各日期的历史基线与决定；涉及容器/认证的旧推荐由 §25（2026-10-15）及当前检查表取代，
涉及权限分层、终端组和高预算组的旧安排由 §31（2026-10-23）单组决定取代。
不删除历史结果，也不将旧拓扑测试计入新判据。

## 13. 2026-10-09 复核与验证记录

本轮只改文档。源代码基线为 HEAD `aa1944a035c7f96f3afda4cfd1b904852e191b6f` 加当前未提交工作树，
不能用 HEAD 单独复现。核对的所有 `modules/ai_agent/**/*.go` 文件摘要清单 SHA-256：
`0e11a327334ca3e8877bf5bf9d47475e0bf94e4dc6850fd24c0aa4a51c96c313`。
原始日志、临时 Go overlay 探针、文档修改前副本与摘要清单在
`/tmp/anas-ai-agent-review-20261009/`；这是本机临时证据，**不是共享持久归档**，本轮没有删除旧评审。

| 需求 ID / 范围 | 本轮结论 | 依据 / 下一动作 |
| --- | --- | --- |
| R-079—R-082、R-086 | 设计已明确，实现未执行 | 已将实例定义、稳定 ID、选择与配置映射入正文；M10 待实现 |
| R-083—R-085、R-070 | 未执行，阻塞 | 缺少模型认证/执行 adapter 与真实多账号环境；CLI 官方资料不能替代验收 |
| R-003、R-015—R-029、R-048 | 服务闭环未验收 | main.go 无业务事件消费；历史直接调用组件的测试结果保留 |
| R-006/R-008/R-024/R-039/R-077 | 设计冲突未决 | 先明确控制面发布、权限查询和作业推送各自凭据边界 |
| R-032 | 部分验证，不能完成 | 目录投影全链路待 forgejo M6，不缩小原验收范围 |
| R-012/R-013/R-044 | 恢复缺口已证实 | 临时探针证实 outbox 失败重试被跳过；需恢复状态设计及故障测试 |
| R-047 | 现行队列行为有缺陷 | 临时探针证实取消/未知依赖允许下游启动；需明确依赖满足语义并修复 |
| R-020/R-023 | 文档冲突已消除 | 流程命令回写标签，模型/思考强度只存状态；原 ID 保留 |
| Module 现有测试 | 通过 | `go test ./modules/ai_agent/...`；未设置真实依赖，live 测试默认跳过 |
| 临时缺陷探针 | 通过复现缺陷，非验收通过 | `go test -overlay /tmp/anas-ai-agent-review-20261009/overlay.json ./modules/ai_agent/orchestrator -run '^TestReview' -v` |
| 文档索引生成 | 通过 | `npm run docs:requirement-status`、`npm run docs:plan-status`；根索引生成后没有额外内容差异 |
| 需求覆盖与索引/文档状态 | 通过 | `docs:check-requirements`、`docs:check-requirement-status`、`docs:check-plan-status`、`docs:check-status` |
| Module 文档与站点构建 | 通过 | `go run ./cmd/gen-module-docs --check`、`npm run docs:build`；构建只报告 bundle 体积警告 |
| 变更边界 | 通过 | `git diff --check`；源文件摘要复核不变，没有改运行代码或覆盖既有未提交改动 |

文档校验首次发现 M10 的三条 e2e 缺占位记录，站点构建首次发现技术文档的两个相对链接无法镜像；
均已修复并重跑通过。此修复只涉及记录和链接，没有把未执行 e2e 标为通过。

当时的下一动作：确认旧设计的凭据和实例生命周期取舍后，先推进 M10 稳定身份与引用，再接认证/会话和服务
闭环；不把复杂执行面或完整验收标记为完成。真实 Forgejo、PostgreSQL、Incus 和模型账号本轮均未访问。


## 14. 2026-10-09 补充设计复核与验证记录

本轮按用户的 13 项问题整理文档，未更改运行代码或 Forgejo 固定镜像。基线为
`c397e92e0d17af294877a766770df68198e7b2cb` 加本轮开始时的未提交工作树；不能用 HEAD 单独代表被检查源码。
`orchestrator/*.go` 的 SHA-256 清单摘要为
`0b8d5c30b26bb9a5f81ba8bbdddf3804ab63de4d5348cae7765c1c5793efbe04`，原始清单、开始前文档快照、
上游定义与检查日志在 `/tmp/anas-ai-agent-refinement-20261009/`。这不是共享耐久归档；上游输入的固定链接
与摘要保存在[兼容性研究](../../docs/research/forgejo-api-compatibility.md)，本地实现结论未标成真实验收通过。

| 需求 | 本轮结论 | 依据与限制 |
| --- | --- | --- |
| R-002/R-006/R-024 | 文档范围澄清，待实施验收 | 明确受管数据卷和讨论/计划 Git 文档写入；未给 CLI 新发写凭据 |
| R-022/R-063 | 已调整分期，未实现 | 用户要求自主圆桌二期，保留 ID 并移入 M11 |
| R-087 | 未实现 | 现有命令解析清空无参数命令尾文，Interrupt 清队列；命令与附文持久流程待补 |
| R-088/R-019 | 部分组件存在，未通过闭环 | RenderStatus/UpdateStatus 为程序逻辑；首次并发创建、分页查找和未知结果重试未闭合 |
| R-089/R-090 | 未实现 | templateSpecs 固定五种，无配置模板集和 execute 模板 |
| R-091 | 未实现完整服务链路 | 现有 bot 事件过滤可复用，不代表人类 @ 到模型的完整链路已经接通 |
| R-092/R-054 | 未实现，宿主位置待确认 | Compose 只挂控制面 session root，未接远端 CLI 持久目录；未执行真实重建演练 |
| R-093/R-044 | 未通过 / 未执行 | Comments 只取一页，先前复核已发现 outbox 失败预约吞重试；没有丢 session 恢复验收 |
| R-094 | 未实现语义配色 | Label 已有 color 字段，当前仅控制紫/状态绿 |
| R-032 | 仍阻塞 | 当前 OIDC 配置只有 groups/admin-group，缺静态 group-team-map；没有实际 IAM 组映射新增/删除验收 |

上游静态比较完成：15.0.7 → 16.0.5 新增 12 个 API 路径、无删除；管理员 token API 是实质变化，
Projects 仍无 REST 路径/事件。本轮未运行新版 Forgejo、CLI 账号或真实 compute 验收，也未重复不相关的单元测试。

文档门禁通过：`docs:check-requirements`（本主题 94 项归属与 e2e 占位一致）、`docs:check-status`、
`docs:check-requirement-status`、`docs:check-plan-status`、`go run ./cmd/gen-module-docs --check`、
`docs:build` 与本轮路径的 `git diff --check`。构建仅有既有 bundle 体积提示；这些检查不代表运行时验收。
已重新生成需求/计划索引；没有修改部署版本或运行代码。

2026-10-11 用户确认执行只用 `job` 档、数据放执行宿主，共享实例取消的歧义随 R-037 改写关闭；“控制面统一发布”
仍保留为提案，R-039/R-077 冲突不变。

当时的下一动作（已被 §15 本轮记录更新）：确认命令附文/恢复边界并等待当时尚未接入的卷能力；随后实施 M10/M12 与
服务接线，修复既有幂等/批准/依赖问题。未经确认不启动高复杂度执行方案，也不把文档核验算作功能完成。


## 15. 2026-10-12 命令、DATA_PATH 与 16.0.5 文档基线复核

本轮只整理文档并解释统一发布提案，未修改运行代码、升级 Forgejo 或推送 Git。源码基线为
`bc06e8f2d283e272a94e955f5b085f4de3602d74` 加开始时工作树；orchestrator Go 文件摘要清单 SHA-256 为
`0b8d5c30b26bb9a5f81ba8bbdddf3804ab63de4d5348cae7765c1c5793efbe04`。快照、固定上游输入和校验日志
位于 `/tmp/anas-ai-agent-design-20261012/`，不是共享耐久存档。历史 10-09/10-11 的结果不覆盖本轮新边界。

| 需求 | 当前结果 | 依据与后续 |
| --- | --- | --- |
| R-087 | 语义已确认，实施未完成 | 清点全部 13 个命令、中文别名及设计中未注册命令；消除 split 尾文矛盾。现有 TakesValue 仅部分丢弃 value，Invocation.Line 仍保留原文，缺调用与上下文策略 |
| R-089/R-015 | 配置流程已整理，未实现 | 新建 issue 提供模板配置入口；Agent 起草、程序生成和校验、PR 合并生效，不能直接改全局策略 |
| R-092/R-054 | DATA_PATH 目标已明确，未验收 | 取代仅执行宿主存储的选择；M15 已交付，但没有 AI Agent 数据回传与保存确认闭环 |
| R-093 | 现有恢复缺口保留 | 分页、正常消息历史、原始工具输出与 session 材料需保存；控制命令不进入重建上下文；精确重放范围未定 |
| R-037/R-040/R-039/R-077 | job 隔离已确认；统一发布仍为提案 | 补齐 worktree → 结果校验 → 任务分支/PR 的流程；不改成默认直推 master，不宣称凭据冲突已经定案 |
| R-005/R-006/R-007/R-027/R-062 | 16.0.5 新基线未执行真实验收 | 固定 API 重新读取，管理员 token 端点不需要 basic auth；现有 manifest/客户端仍为旧路径，历史通过保留但不可代替新版验收 |

Forgejo 16.0.5 OpenAPI 重新下载后的 SHA-256 与 10-09 输入相同（5047480080ab408814b3a1b13db5fb17aac084831556be17b6e28321afb2c332）。
新增复核 admin/hooks handler：它提供分页列表，不能把旧版“恒空”观察作为新版事实；已有 hook id 优先查证的策略可保留。
详细来源与版本差异见兼容性研究。未跑 Forgejo 16.0.5 实机、真实 CLI 或远端作业验收。

文档门禁通过：`docs:check-requirements`（含生成测试目录校验）、`docs:check-status`、
`docs:check-requirement-status`、`docs:check-plan-status`、`go run ./cmd/gen-module-docs --check`、
`docs:build` 与本轮文档路径的 `git diff --check`；两个状态索引已重新生成。日志位于上述临时证据目录的
`check-*.log`。这些检查只证明文档结构、生成内容与构建一致；本轮未改运行源码，未重跑组件单元测试，
也未执行 16.0.5、真实 CLI 或远端回传验收，表中实施/验收阻塞仍保留。

下一动作：按已确认命令和数据目标推进文档对应实现评审；恢复精度、远端回传机制与统一代码发布仍待决定。
用户本轮询问发布流程不等于授权实施整个高复杂度方案。


## 16. 2026-10-12 后续确认：统一发布、工作恢复与存储比较

用户确认控制面统一发布任务分支 + PR、恢复以能继续正确工作为准，不要求还原 CLI 内部状态；明确
“先继续整理设计文档，暂不实现”。§15 及更早记录保留为当时状态，当前决定以本节为准。

| 需求 | 本轮结论 | 实施 / 验收状态 |
| --- | --- | --- |
| R-039/R-040/R-077 | Git 写凭据只在控制面，统一任务分支/PR；退出 direct 发布选项，旧凭据冲突解除 | 设计已确认，未实现；不把历史 direct 测试作为新标准通过 |
| R-054/R-084/R-093 | 丢弃 CLI session 后能重建任务事实、定位已保存产物、对账副作用并继续 | 恢复精度已确认；分页、工作快照和消费仍未实现/验收 |
| R-013/R-052/R-093 | 当前只有接受的 webhook 原文入库，对账 payload 不含正文/评论；issue 列表与评论均缺分页 | 代码事实已核对；建议复用现有数据库记录每轮实际输入，不新建完整镜像同步服务 |
| R-092 | 数据仍须到 DATA_PATH；同宿主受管池位置与跨机最小检查点移交按拓扑比较 | 存储方式未定；未迁移池、挂目录、放宽 compute 或增加服务 |

代码核验覆盖 `main.go`、`ingress.go`、`postgres.go`、`reconcile.go`、`forgejo.go`、`forgejo_issues.go`，
以及 `internal/computeclient` 的卷/执行边界。源码基线为开始时 HEAD 加工作树，证据目录
`/tmp/anas-ai-agent-design-followup-20261012/` 保存 HEAD、源码摘要与检查日志；源码清单 SHA-256 为
`b1bc0e42cddde44b71c6ee7fd35654dc398595f8ed40cbe24f3294bef3ea4c05`。它是本地临时证据，不是共享耐久归档。
存储上游来源与条件见[方案研究](../../docs/research/data-path-storage-options.md)，没有真实宿主测试结论。

文档门禁通过：`docs:check-requirements`（含生成测试目录）、`docs:check-status`、
`docs:check-requirement-status`、`docs:check-plan-status`、`go run ./cmd/gen-module-docs --check`、
`docs:build` 与本轮文档路径的 `git diff --check`；状态索引已重新生成。第一次构建发现双语技术页新增研究
链接未适配生成页面路径，已改源文件并重跑构建通过（`check-build-retry.log`）。源码摘要核对一致。
未运行功能测试或实机验收，未修改运行代码；受管池 DATA_PATH 布局与远端结果移交均未验收。

下一动作：核实 DATA_PATH 与 Incus 的宿主/文件系统关系，再选择一种最小存储/结果移交方式；继续设计，暂不实现。


## 17. 2026-10-13 同宿主池、持久目录与备份恢复设计

用户确认 DATA_PATH 与 Incus 同宿主、受管池落在 DATA_PATH 下，要求 Module 定义持久目录，代码目录
可以临时保存；明确暂不实现。新增[持久化设计](../../docs/architecture/persistence-and-recovery.md)。
本节更新 §16 的“存储方式待选”，不覆盖旧版实测结论，也不把文档通过计为功能交付。

| 需求 | 设计结果 | 验收状态 |
| --- | --- | --- |
| R-002 | 同宿主允许 compute 隔离实例；禁止控制面进程/宿主 shell 执行模型代码，消除旧“核心宿主”措辞歧义 | 隔离保证仍须按实际容器/VM 验收 |
| R-070/R-095 | 执行实例默认只挂文件型登录认证卷；API key 沿用 Secret Store，CLI 对话缓存/代码不持久化；Module 声明目录 | schema/适配器草案未实施；实际 CLI 文件布局、刷新单写者未验收 |
| R-092/R-093 | 数据库、Git 与必要结果保留；不把“只保留登录信息”推广为丢弃幂等记录和已确认产物 | 当前实现缺口保留 |
| R-096 | 同宿主池 source 由 Provider 管理；受管卷显式导出/导入纳入同一恢复点；停写涵盖 Incus | 高复杂度生命周期扩展草案；未改 compute/manifest schema 或备份实现 |

已核对 Module 仅有 `temporary_directories`，compute M15 的 managed-only/配额/单挂载和备份不覆盖事实；
当前 PG 快照拒绝 data 内嵌套子卷/挂载，Compose 停机不等于所有 Incus writer 停机。受管池不能靠目录位置
自动获得备份支持。保留 M15 的旧通过基线，后续变更另按新范围验收。

源码、可执行 schema 和 manifest 均未修改。起始 HEAD 与工作树源码清单保存在
`/tmp/anas-ai-agent-persistence-20261013/`，清单 SHA-256 为
`5b6c083af33f7b0a57e96b725037a93f1dc5c1f51dc85b76dfefdd910c128f12`。
该目录仅是本地临时证据，不是共享归档。固定镜像、实际文件系统、容量、容器/VM 和新备份流程没有实机结果。

文档门禁通过：`docs:check-requirements`（96 项需求的里程碑归属与 e2e 占位）、`docs:check-status`、
`docs:check-requirement-status`、`docs:check-plan-status`、`go run ./cmd/gen-module-docs --check`、
`docs:build`；两个状态索引已重新生成。构建只有既有 bundle 体积提示。源码/可执行 schema/manifest
摘要核对一致；日志保存在上述目录的 `check-*.log`。本轮仅文档检查，没有运行功能测试或宿主恢复演练。

本轮文档增量另检查相对链接、空白和当前/历史边界；同步修改 R-002 的同宿主措辞，修正旧段落遗留的
CLI Git 写凭据注入与会话持久卷要求。没有修改现有 M15 验收范围或宣称 R-095/R-096 已通过。
下一动作是持久目录 schema、Provider 捕获/恢复接口及原地池绑定切换评审；本轮不进入实现或存储迁移。


## 18. 2026-10-13 后续评审：目录字段、卷归档与原地恢复

本轮按用户要求只评审和更新文档，未实现；未增加/删除需求 ID，R-095/R-096 及既有恢复要求仍未通过。
问题与简化建议见[评审](../../../../dev-docs/reviews/2026-10-13-persistent-storage-contract-review.md)，机制更新见
[持久化设计](../../docs/architecture/persistence-and-recovery.md)。§17 的检查只覆盖当时文档；其三层锁和池切换
建议被本轮复核细化，不覆盖历史 M15 验收。

| 需求 | 本轮评审结果 | 剩余工作 |
| --- | --- | --- |
| R-095 | 目录字段收敛为静态清单，复用既有挂载/权限与 deployment；不向 compute 消费结果重复投射备份能力 | 实际旧目录映射、guest 身份和声明保留绑定未实施 |
| R-096 | 复用 meta 归档、版本门禁、before_stop/停机事务与恢复 guard；纠正宿主锁/固定池的当前事实 | Provider 操作、宿主互斥、兼容格式及原地恢复均未实现/验收 |
| R-054/R-070/R-092 | 恢复保持停止，启动后再核验认证/外部状态；单份认证和临时代码清理边界保持 | 实际 CLI 路径、刷新、保存失败后的清理及多账号未验收 |

- [ ] 先评审保留池名/source 的原地恢复：普通数据边界、旧卷/临时卷容量、同名导入、过程失败撤回。高复杂度候选未定稿。
- [ ] 再评审恢复点格式版本与 Provider 固定捕获/导入操作；所有读取入口须拒绝无法恢复受管卷的新格式。
- [ ] 核验 before_stop 与 Provider 盘点覆盖控制面停止但 guest 仍活跃的情形，复用现有宿主串行计划，不新建锁服务。

基线 HEAD `ad1e0b982b9eb8bedf369740558f7e2c77c45799` 加开始时工作树，194 个相关源码/schema/manifest
文件摘要清单的 SHA-256：`4cfaf6e34408331736f131a39f83ea245da4f7f55217f9a846d88222862df1a1`。
本地证据 `/tmp/anas-ai-agent-persistence-review-20261013/`，不是共享耐久归档；未访问真实宿主或登录账号。
上游 main 文档核对了卷导出、同名导入与改名机制，不代替固定版本实测。

文档门禁通过：`docs:check-requirements`（含 AI Agent 96 项）、`docs:check-status`、
`docs:check-requirement-status`、`docs:check-plan-status`、`go run ./cmd/gen-module-docs --check`、
`docs:build`；状态索引已重新生成，构建只有既有 bundle 体积提示。本轮增量的相对链接、空白及
`git diff --check` 通过；194 个源码/schema/manifest 文件摘要与开始时一致。日志位于上述目录的
`check-*.log`，文档增量位于 `diffs/`。未运行功能测试、固定 Incus 版本验证或原地恢复演练，不能据此
宣布 R-095/R-096 通过；新增恢复操作 ID/逐卷进度和部分切换后的撤回仍是设计工作。

下一动作：评审保池恢复候选及固定接口；遵守本轮暂不实现要求，不创建卷、不恢复/迁移数据。


## 19. 2026-10-13 编排设计审查与用户决定

[审查记录](../reviews/2026-10-13-orchestration-design-review.md)列出 G1—G8 与文档矛盾；用户当日决定如下，
设计、需求已同步修改。只改文档，未改代码、schema 或 manifest。

| 需求 | 决定与设计结果 | 验收状态 |
| --- | --- | --- |
| R-037 | 讨论/计划用每仓库常驻讨论容器，每 `(issue, agent_id)` 独立进程与会话；执行仍每作业一次性实例 | 改写；未实现，原 e2e 占位需增加常驻容器用例 |
| R-058 | 预算支持 `usd` / `mtok` / `minutes` / `unlimited`，可组合，任一先到即截断 | 改写；未实现 |
| R-032 | 直接读 Samba DC 组授权，不依赖 Forgejo team 投影 | 改写；未实现，M3 阻塞原因更新 |
| R-066 | 删去已不存在的“禁止直接提交”，保留强制人工批准 | 改写；M8 既有实现（`AutoApprovalAllowed`）仍满足 |
| — | 不做仓库 × 账号允许名单；订阅条款由部署者负责 | 记入设计 §10，无需求变化 |

- [ ] **待用户确认**：模型调用代理（控制面进程内反向代理，实例只持作业期令牌，代理单写刷新）。确认后改写
      R-070/R-083/R-095/R-096 与持久化设计；复杂度中，不新增服务。
- [ ] **待用户确认**：验证实例（无凭据新实例按清单复跑声明测试，结果写入 PR，对应 R-071）。
- [ ] 结果移交：compute 消费者文件读取能力与 patch + 清单格式的接口评审（设计 §5.6.1）。
- [ ] 代码缺口：`CommitDirectly`/`ai:direct` 旧完成方式、Sudo 读 team，均待实现阶段处理。

下一动作：等待上述两项方案确认；用户仍要求暂不实现。


## 20. 2026-10-13—14 恢复切换细化与同账号多项目登录

用户要求继续细化切换、失败撤回、空间及 Provider 接口，并解释 ChatGPT/Claude 登录账号的多项目 CLI
隔离；明确暂不实现。§19 的常驻讨论/一次性执行形态保留，代理推荐经本轮原生能力复核细化为候选比较，
未新增或缩小需求、未确认高复杂度恢复算法。正文见[持久化设计 §5.1、§7](../../docs/architecture/persistence-and-recovery.md)
与[编排设计 §5.5.3](../../docs/architecture/orchestration-design.md)。

| 需求 | 本轮文档结果 | 验收结论与阻塞 |
| --- | --- | --- |
| R-095/R-096 | Provider TLS/流式接口复用；保池有限单元、准备后统一切换、同记录继续/撤回、峰值空间与清理边界 | 仍未实现/未验收；文件系统、同名导入、设备引用、操作超时和断电落盘待实测 |
| R-037/R-049/R-070/R-083 | 区分账号、认证材料、进程；按用户倾向优先评估一次授权、官方 token/单写刷新，保留代理比较；常驻讨论占卷与执行交接写明 | 支持并发的目标保留；文件认证路径、授权间刷新独立性、token 范围/有效期与固定 CLI 版本未验收 |
| R-054/R-092/R-093 | 讨论 session 保留于容器根盘但不备份；恢复仍靠工作记录，恢复前材料与进度不随旧数据回退 | 未运行恢复演练，不将文档通过计为可正确继续工作的验收 |

- [ ] 评审固定边界的准备/切换/撤回与容量公式；核验旧卷、旧目录及恢复记录在每次中断后仍能识别。
- [ ] 核验 Provider 卷流式 API 与受限 staging；仅 API 不能满足的动作才另走宿主动作评审。
- [ ] 用户倾向一次授权、多项目并发；在固定 CLI 版本验证官方授权/token 接入、并发刷新/退出/失效和仅认证持久化。个人各自绑定、共享账号显式授权仍为建议。
- [ ] 原 R-049 的并发要求不因兼容路径并发 1 而完成；代理和验证实例仍待取舍，不进入实现。

基线 HEAD `ad1e0b982b9eb8bedf369740558f7e2c77c45799` 加本轮开始时工作树；194 个相关源码/schema/manifest
清单 SHA-256 为 `4cfaf6e34408331736f131a39f83ea245da4f7f55217f9a846d88222862df1a1`。证据位于
`/tmp/anas-ai-agent-restore-detail-20261013/`，属于本地临时材料，不是共享耐久归档。官方资料按 2026-10-13—14
读取，链接在设计正文；Incus main / CLI 在线文档不等于已锁定镜像的测试结果，未登录任何真实账号。

文档门禁通过：`docs:check-requirements`（含 AI Agent 96 项）、`docs:check-status`、
`docs:check-requirement-status`、`docs:check-plan-status`、`go run ./cmd/gen-module-docs --check` 与
`docs:build`；两个状态索引重新生成，构建仅有既有 bundle 体积提示。本轮 5 份文档的新增相对链接、空白和
`git diff --check` 通过；194 个源码/schema/manifest 文件摘要与开始时一致，日志与增量分别在证据目录的
`check-*.log`、`diffs/`。未运行功能测试、真实账号授权/并发刷新或宿主恢复演练；全部新增机制仍未验收。

下一动作：继续一次授权的适配/权限取舍与恢复故障边界评审；本轮不创建实例/卷、不登录、不恢复数据。

## 21. 2026-10-14 管理员集中账号与 CLIProxyAPI 比较

用户明确模式 1 为管理员登录/配置不同账号，各项目可调用且相互隔离；模式 2 为通过 CLIProxyAPI 提供
模型 API，再由 Codex / Claude Code / Pi 使用，并要求评估风险。继续仅整理设计，模式 2 未选定。
§20 的“个人各自绑定为默认”建议由本轮管理员集中配置目标替代；既有目录组/仓库授权和操作归属保留。

成果：[编排设计 §5.5.3—4](../../docs/architecture/orchestration-design.md)、
[集中账号与 CLIProxyAPI 研究](../../docs/research/central-accounts-and-cliproxyapi.md)、
[持久化设计 §2](../../docs/architecture/persistence-and-recovery.md)。

| 需求 | 本轮结果 | 验收与阻塞 |
| --- | --- | --- |
| R-037/R-049/R-070/R-083 | 集中账号与项目运行隔离分开；账号固定、并发配额共享；原生/代理路径分别比较 | 未实现/未验收；订阅使用范围、固定版本并发与凭据范围待核验，不用代理轮换改变显式 Agent 身份 |
| R-052/R-056/R-058/R-074 | 核对基础 key 认证、错误日志、路由与流式故障风险；预算/操作归属继续复用控制面 | 未进行真实用量、取消、正文落盘或跨项目测试；不是新增验收标准或通过结论 |
| R-095/R-096 | 若选代理，由代理独占认证持久目录；纳入既有停写/恢复，旧 token 可能已失效 | 代理未选定，目录字段/Provider 接口未改；保池原地恢复仍待定稿和真实宿主演练 |

- 调用方向已在同日后续确定为模式 1（见 §22）；具体账号类型、上游允许范围和适配能力仍待核验。
- [ ] 若选代理，先核验现有固定账号/受限端点能力，再决定是否需要控制面转发；不预建另一套 IAM、预算库或 token 同步服务。
- [ ] 若继续凭据不进执行实例的目标，明确基础代理 key 与作业令牌的差别，并核验入口/管理端/网络旁路、失效及恢复边界。

基线 HEAD `ad1e0b982b9eb8bedf369740558f7e2c77c45799` 加本轮开始时工作树；194 个相关源码/schema/manifest
清单 SHA-256 为 `4cfaf6e34408331736f131a39f83ea245da4f7f55217f9a846d88222862df1a1`。上游 CLIProxyAPI
固定提交 `bf9341629ef2300ac9d846a2e80fe2756f63a671`，官方动态说明按 2026-10-14 读取，来源见研究正文。
本地证据目录 `/tmp/anas-ai-agent-proxy-review-20261014/` 保存开始快照、源码摘取、摘要与文档检查日志；
它是临时材料，不是共享耐久归档。未部署代理、登录真实账号或执行恢复；本轮不新增源码/依赖/验收 ID。

文档门禁通过：`docs:check-requirements`、`docs:check-status`、`docs:check-requirement-status`、
`docs:check-plan-status`、`go run ./cmd/gen-module-docs --check`、`docs:build`；索引与 Module 文档生成器已运行，
构建仅有既有 bundle 体积提示。8 份文档的新增链接、空白与 `git diff --check` 通过，194 个源码文件摘要
与开始时一致。初次辅助链接扫描误识别 README 既有代码中的正则，限定新增 Markdown 链接后通过；原始
结果与复查均保留在证据目录。未运行功能/隔离/账号/恢复测试，不以文档门禁代替验收。

下一动作：根据实际账号用法和凭据暴露要求收敛调用方案；现阶段继续设计，不新增代理服务或修改可执行契约。

## 22. 2026-10-14 模式 1 的刷新、隔离与登录失效

用户明确先按模式 1 继续设计：管理员集中登录多个账号，模式 2 保留提案；细化多项目并发的凭据刷新、
项目隔离与登录失效，优先复用现有机制，暂不实现。同步解释 Mac Terminal 可以多开 Codex，为何此前文件
认证方案却要求串行。这里的选定是调用方向，不表示固定版本适配、接口字段或高复杂度执行面已验收。

设计集中在[编排设计 §5.5.5](../../docs/architecture/orchestration-design.md)，
[持久化设计 §2](../../docs/architecture/persistence-and-recovery.md)补所有者与停写边界，
[模式比较研究](../../docs/research/central-accounts-and-cliproxyapi.md)及中英文 README 同步选择状态。
移除前稿重复的简版登录步骤，避免同一刷新规则维护两份。

| 需求 | 本轮设计结果 | 验收结论 / 阻塞 |
| --- | --- | --- |
| R-037/R-049/R-070/R-083 | 容器可并发；区别模型请求与可变认证文件。按 credential 合并刷新、先落盘再注入；各项目 HOME/会话/工作实例独立 | 未实现/未验收；Codex SIWC 优先验证，原生文件兼容仍单写者；不把串行兼容路径当作并发验收 |
| R-054/R-092/R-093 | token 更新按 CLI 能力处理，安全边界停止/保存/重启/续接；暂时故障与确认失效分开，重登不重放工具副作用 | 未验证在途工具停止、断流、checkpoint 和幂等续接；重新授权后校验再入队为设计建议，不自动重新批准 |
| R-052/R-055/R-056/R-058/R-074 | 登录错误由程序更新已有状态评论，去重/节流；取消 job 不退出共享账号，额度/预算按既有归属 | 未运行真实失效、预算或取消测试；直连 token 可被同实例代码读取的限制保留，不声称已阻止所有调用旁路 |
| R-095/R-096 | 控制面 OAuth 服务目录与 CLI 原生认证卷分开归属，同 credential 只选一个所有者；备份阻止登录/退出/刷新写入 | 字段/schema/Provider 未改；旧 token 恢复后可能必须重登，不能把磁盘切换成功当成登录有效；真实恢复演练未执行 |

已核实的复用边界：`docker-compose.yml` 定义单控制面，`registry.go` 仅有旧 runtime 凭据引用，
`main.go` 尚无模型 consumer/刷新循环，`postgres.go` 尚无所提认证记录。Core `secretStore.Save` 使用
原子 YAML 写入，`credential_transaction.go` 是 deployment 级轮换事务；不能把它们表述为已可调用的
ai_agent OAuth 热刷新服务。设计仅复用目录、静态秘密、原子写入规则、作业和状态机制，不新增服务/数据库，
不为一次 token 续期执行全局 apply。用户未要求或授权实施，本轮没有实现这些能力。

- [ ] 固定 CLI 镜像后核验官方 token 接入和必要的双向进程协议；当前硬编码版本并非该能力的证据。
- [ ] 评审凭据唯一所有者、原子保存与管理员退出/重登的互斥，明确响应丢失/写盘失败后允许需重登的边界。
- [ ] 核验仅认证材料持久化、备份停写与旧进程退出；不要以共享宿主目录代替项目隔离。
- [ ] 后续授权实测时，覆盖同 token 多项目请求、同时到期、401/403/429、取消期间刷新、误登账号、重登续接和旧备份失效。

以上是既有需求的验证方向，不新增验收 ID，不缩小 R-049 或 R-070/R-095/R-096。模式 1 局部复杂度为中等：
刷新所有权、进程 token 更新及故障衔接仍需适配；整体编排仍高。模式 2 不作为本轮的依赖或前置决定。

基线 HEAD `ad1e0b982b9eb8bedf369740558f7e2c77c45799` 加本轮开始时工作树；197 个相关源码/schema/manifest
清单 SHA-256 为 `54cb959460d684a9cd26b78bc1371d0dfc11bacb0893106ded81f551f34ab98f`。官方在线文档按
2026-10-14 读取，来源在设计正文；未查看用户真实登录缓存。证据目录 `/tmp/anas-ai-agent-mode1-20261014/`
保存开始快照、源码/文档摘要和检查日志，是本地临时材料，不是共享耐久归档。

本轮已重新生成需求/计划索引；`docs:check-requirements`（26 份、776 项需求及 5 组测试目录）、
`docs:check-status`、`docs:check-requirement-status`、`docs:check-plan-status` 均通过。本轮增量的相对链接、
空白检查通过，197 个相关源码/schema/manifest 与开始快照一致。
`go run ./cmd/gen-module-docs`、其 `--check` 与 `docs:build` 均因当前工作区缺少
`modules/user_portal/module.yml` 而失败；未改动这个无关模块，生成镜像与完整构建尚未验证，不能算全门禁通过。
原始结果保存在证据目录的 `check-*.log`；源文档已更新，待该工作区阻塞解除后补生成与检查。
未运行真实账号、多容器、登录失效或宿主恢复测试，以上结果不能替代功能验收。

下一动作：继续核验模式 1 的固定适配器与认证持久目录，之后才进入获准的实现/真实并发验证；目前只整理设计。

## 23. 2026-10-14 固定 CLI 与多容器共享目录核验

本轮按用户要求核验 Codex、Claude Code、Pi 固定版本的 token 接入、刷新和重启续接，并解释共挂目录。
模式 1 不变，模式 2 保留提案；仅修改设计/研究/计划及中英文 README，没有实现、升级版本或修改契约。
外部事实集中在[账号研究 §7](../../docs/research/central-accounts-and-cliproxyapi.md)，
设计取舍在[编排设计 §5.5.6](../../docs/architecture/orchestration-design.md)，持久化文档同步了目录白名单边界。

| 需求 | 已核验结果 | 验收结论 / 后续阻塞 |
| --- | --- | --- |
| R-001/R-037/R-059/R-070 | 注册表为 Codex 0.48.0、Claude 2.4.0、Pi 0.9.0；Codex/Pi 取得固定源码/发布包；Claude 指定版 npm 和 tag 查询 404，完整 npm 元数据无该版本 | 未验收；需要真实固定镜像及依赖锁。Claude 2.1.287 仅是本次可获取的 stable 候选，没有修改版本；包装包不等于原生二进制 |
| R-049/R-083 | Codex 文件缓存不会自动观察外部更新；Pi 无刷新合并，离线探针观察到同时到期发出 2 次刷新，临时异常删除凭据；当前 compute 拒绝一卷多挂 | 不采用共享可写/完整只读认证目录；未运行真实多容器/账号并发，不能标 R-049 通过 |
| R-054/R-092/R-093 | Codex 0.48.0 有 exec resume 和旧 resumeConversation，没有当前 thread/resume；Pi 自动加载旧消息需 continue/resume，单给 session 路径不够 | 逐回合 JSONL 启动/显式续接为简化候选；Claude 指定版无法核验，均未做实际中断/重启/工具副作用恢复 |
| R-055/R-056/R-058/R-074 | Pi 刷新失败可回退其他环境凭据，恢复也可能回退模型；不得同时注入备用计费来源或静默改变批准绑定 | 静态观察，未运行计费/预算测试；不放宽已有账号、预算与模型绑定要求 |
| R-095/R-096 | Pi 0.9.0 OAuth 位于 HOME/.pi/agent/oauth.json，PI_CODING_AGENT_DIR 不改这个路径；独立 HOME、临时 session、唯一持久认证归属仍适用 | 认证文件白名单需实际镜像确认；无新增 shared/readonly 卷字段，无新的备份分支，真实恢复仍未执行 |

本轮开始基线 HEAD `ad1e0b982b9eb8bedf369740558f7e2c77c45799` 加工作树，沿用 197 个相关源码/schema/
manifest 清单，SHA-256 为 `54cb959460d684a9cd26b78bc1371d0dfc11bacb0893106ded81f551f34ab98f`。
关键外部制品：

| 基线 | 核对摘要 |
| --- | --- |
| Codex 官方 tag `rust-v0.48.0` 源码归档 | SHA-256 `e17ab324bad47327db9ad066fe4857dbce568aa65605d6c64fad41df4c6b6882`；检查 core/auth、model_provider_info、client，exec/cli 与 app-server-protocol/protocol |
| Pi coding-agent `0.9.0` 发布包 | SHA-256 `11bbb5e5ba1e5ab73d8170dc6161ed3a3418582cc51271e7f2e3cbb265881761`，通过 npm SHA-512 integrity；gitHead `73f91c720eb1185447a8571059bd3bccd8f1688e` |
| 参考依赖 pi-ai `0.9.0` | SHA-256 `0d2c746f61d9ea524908ea4057df1371cd65a48a1150057e2d92f497dea5e82e`，通过 integrity；并非已证明实际镜像使用它 |
| Claude 候选包装包 `2.1.287` | SHA-256 `b829179017c73acbc4084b764ca3a8cd9d0f3554ec2107519a272c8ded975efb`，通过 integrity；仅核对清单，未执行 installer 或下载原生二进制 |

证据目录 `/tmp/anas-ai-agent-fixed-cli-20261014/` 保存开始快照、下载元数据/归档、合成材料离线探针和日志，
属于本地临时证据，不是共享耐久归档。探针仅导入 Pi 的认证模块，网络请求完全替换，未读取真实 HOME/登录
缓存、未登录、未调用模型，不能冒充真实服务商或 Linux 多容器验收。

本轮已重新生成需求/计划索引。`docs:check-requirements`（26 份、776 项及 5 组测试目录）、
`docs:check-status`（109 份）、`docs:check-requirement-status` 与 `docs:check-plan-status` 通过；
增量相对链接、空白检查通过，197 个相关源码/schema/manifest 与开始快照一致。
`gen-module-docs`、其 `--check` 和 `docs:build` 失败：无关工作区清单 `user_portal` 的状态为
`development`，生成器要求 `release/developing/deprecated`。这与 §22 的当时缺文件不同；未修改该模块，
待其清单有效后补生成与构建，当前不能宣称完整文档门禁通过。原始日志见证据目录 `check-*.log`。
固定版本复核没有新增需求 ID、完成里程碑或缩小既有验收范围，也没有真实账号/多容器验收结论。

- [ ] 选定能取得的 Claude 固定制品并核验官方 token、配置目录、显式 resume；现有 2.4.0 阻塞保留。
- [ ] 在已固定的完整镜像上验证 Codex SIWC token 与逐回合 exec 兼容性；如需升级只选一种协议，不维护新旧两套。
- [ ] Pi 优先 API key，确认依赖锁和显式会话参数，防止账号/模型回退；订阅入口不据第三方代码视为官方许可。
- [ ] 获准实现/实测后验证多个项目同时到期、凭据失效、回合内中断及成果恢复；本轮未获得该阶段授权。

局部复杂度仍为中等：官方静态 token 可省掉刷新适配，逐回合进程可减少热更新；完整编排仍高。
下一动作是先修正并确认可验证的版本/制品基线及唯一适配路径，继续设计；共享挂载不是解锁并发的替代条件。

## 24. 2026-10-14 最新稳定版与认证所有者复核

用户进一步要求全部按当前最新稳定版核验并固定设计版本；本轮选择 Codex `0.162.1`、Claude Code 官方
stable `2.1.287`、Pi `@earendil-works/pi-coding-agent@1.2.0`。§23 的旧注册表结果仍作为历史保留，
其“Claude 尚未选定版本 / Pi 只核验 API key / 旧续接参数”后续动作由本节取代。源码注册表、部署镜像、
Module/Provider 契约和需求矩阵均未修改；所有以下结论是设计核验，不是功能验收。

| 需求 | 本轮结果 | 验收状态 / 剩余工作 |
| --- | --- | --- |
| R-001/R-037/R-059/R-070 | 已固定三个可取得的稳定设计版本；Claude stable 与 latest 区分，Pi 新 scope 有官方来源；Codex/Pi 固定源码可读 | 未验收；旧 runtime 注册表仍待未来实施升级，须完整平台制品、依赖锁及镜像指纹。Claude 未运行闭源二进制 |
| R-049/R-083 | 推荐唯一认证所有者交付 token，独立任务并发；Pi 1.2.0 原生文件锁和导出命令修正旧版结论；只读共挂完整目录仍不采纳 | 未验收；同账号多容器、同时刷新/撤销、客户端缓存和跨项目越权未实测；认证容器形态只是提案 |
| R-054/R-092/R-093 | Codex 新版有 thread/resume，采用公开 SIWC 单一路径；Claude 显式 resume；Pi 直接 session 路径可打开旧会话 | 未验收；停止在途工具、更新 token、会话续接及副作用对账尚未实现/实测，CLI 会话丢失仍按工作记录恢复 |
| R-055/R-056/R-058/R-074 | 分清 API key 与订阅 token；仅注入选中来源，不隐式回退计费。Pi access-only 环境入口需固定 Responses 文本模型 | 未验收；Pi 完整 CLI 组合、账号/模型绑定、额度与计费归属仍需真实验证；本轮没有模型请求 |
| R-095/R-096 | 原生材料只有一个服务目录或认证卷，任务不共挂；DATA_PATH、Provider 归档、保池恢复复用，恢复先排除旧刷新者 | 未验收；目录白名单/挂载写入、停写、原生文件崩溃损坏、空间不足及真实恢复未执行；没有增加共享卷字段或同步机制 |

主要设计调整见[编排设计 §5.5.6](../../docs/architecture/orchestration-design.md)，事实与固定源码入口见
[账号研究 §8](../../docs/research/central-accounts-and-cliproxyapi.md)，备份归属见
[持久化设计](../../docs/architecture/persistence-and-recovery.md)。Codex `chatgptAuthTokens` 固定协议明确
仅供内部使用，已从推荐路径移除；本轮不因发现它而增加第二套协议。Pi 优先原生 credential helper，
不手写刷新、不双写 token；接受原生非原子写入在故障时可能要求重登。全局生命周期未因此承诺无损恢复。

“每 Agent 常驻登录容器”属于用户询问的提案，尚未确认为必选实现。更简单的路径是静态秘密直接交付、
可刷新材料按需处理；若以后用认证实例，应每 credential 独占、可闲置停止，复用已有 compute/认证卷。
认证交付局部复杂度中等，整体编排仍高；新增实例的秘密输出、生命周期及恢复接管需评审后才能实施。
本轮没有新增依赖或服务，也未修改既有 R-049 并发或恢复验收范围。

基线 HEAD `ad1e0b982b9eb8bedf369740558f7e2c77c45799` 加本轮开始工作树；197 个相关源码/schema/manifest
清单 SHA-256 为 `54cb959460d684a9cd26b78bc1371d0dfc11bacb0893106ded81f551f34ab98f`。官方发布查询于
2026-10-13 UTC（本地 2026-10-14），排除 prerelease/draft；精确制品摘要：

| 制品 | SHA-256 / 核验范围 |
| --- | --- |
| Codex `rust-v0.162.1` 源码归档 | `e709bda93494c000a69d4c07a85a1975ce433f5541e737d1a5feddd399c97c60`；login/auth、provider、app-server 外部认证及协议、exec 接口 |
| Codex `0.162.1` npm 包 | `0b4b2e33a65883e4f69c903484d8dd7770b3cb8b324f520068b6fd85d42b65ea`，npm integrity 通过；顶层包不是完整平台二进制 |
| Claude `2.1.287` 包及固定 tag | 顶层包沿用 §23 的 `b829179017c73acbc4084b764ca3a8cd9d0f3554ec2107519a272c8ded975efb`；重新核对 stable、release 和 Linux x64 平台包元数据；读取固定 tag CHANGELOG，未执行原生制品 |
| Pi `v1.2.0` 源码归档 | `0970214a880fb780f65ce109f3d8c6082278a975995caef21d4735b36d6966aa`；原生 auth storage/resolve、SIWC、credential print、session 与入口 |
| Pi `1.2.0` npm 包 | `1dfed308f46a69aec06bf9dc20700ddc6fe2370b1898f01334b7898397541e66`，npm integrity 通过；Node >=22.19.0，核心依赖 ^1.2.0 尚须实际构建锁 |

证据目录 `/tmp/anas-ai-agent-stable-cli-20261014/` 保存开始快照、发布元数据、固定归档、下载摘要与检查
日志；是本地临时材料，不是共享耐久证据。本轮没有新版运行探针，不复用 §23 的旧 Pi 测试作为新版本
测试结果。网络受限时改用可用的官方网页读取，未读取用户真实凭据或创建账号。

- [x] 选定并固定当前稳定版的设计基线，区分官方发布/源码依据与动态验收。
- [x] 复核 token 入口、原生刷新与 session 参数；纠正旧 Pi 能力和 Codex 内部接口建议。
- [x] 评估只读共挂、常驻认证实例及更简单的唯一所有者方案，同步持久化/恢复边界。
- [ ] 在获准实施后冻结完整 CLI 镜像/依赖，并接通受控秘密交付与明确会话适配。
- [ ] 在获准真实测试后验证同 token 多项目、到期/撤销、回合内中断、工作恢复和备份回退；不能据文档检查关闭相关判据。

本轮重新生成需求/计划索引，`gen-module-docs` 及其 `--check` 成功；此前 §23 的无效 Module 状态
阻塞在当前工作树已不再出现。`docs:check-requirements`（26 份、776 项，5 组/54 项测试目录）、
`docs:check-status`（109 份）、`docs:check-requirement-status` 与 `docs:check-plan-status`（各 30 份）
通过。本轮增量相对链接、空白检查通过；197 个相关源码/schema/manifest 与开始快照一致。
`docs:build` 失败：生成站点的 `reference/modules/user_portal/index.md` 与对应英文页，各有一处指向
`dev-docs/plans/user-portal` 的死链。未修改这个无关模块或放宽 dead-link 检查；完整构建未通过，待该
工作区问题修复后补验。原始日志见证据目录 `check-*.log`，没有真实账号或多容器验收结果。

下一动作：继续评审受控 token 交付和原生认证目录白名单；认证容器形态保留提案，获准实施前保持纯设计。

## 25. 2026-10-15：单 Agent 容器、原生认证与任务级取消

用户已确认一期每个 Agent 一个容器，不做项目安全隔离，但同 Agent 必须支持多个项目并发；继续只整理设计。
本节取代 §19—24 中每仓库讨论/每作业执行、项目独立 HOME 和默认跨容器 token 交付建议，保留历史证据。
没有新增需求 ID；按明确改变的边界改写 R-037/R-038/R-039/R-043/R-049/R-070，其他判据继续有效。

| 需求 | 本轮设计/核验结果 | 验收状态及剩余工作 |
| --- | --- | --- |
| R-037/R-038/R-049/R-083 | 每 Agent 一个容器；同 Agent 两项目并发，独立工作区、会话绑定和任务分支；不同 Agent 边界保留 | 未实现/未验收；旧 `workspace_scope: repo或job` 不能表达新归属；不以串行或目录名证明并发/安全隔离 |
| R-070/R-079—R-086 | Codex 单 app-server 的 threads 共享 AuthManager/刷新锁；Pi 有原生文件锁；Claude 固定 tag 包含并发刷新修复依据 | 源码/官方记录核验完成，运行验收未执行；Claude Linux 二进制、同到期并发、失效/重登/账号归属仍待验证 |
| R-043/R-087/R-088 | `/stop` 不进模型、丢尾文；原生取消目标任务，确认工具退出，迟到结果不得发布；状态由程序维护 | 未实现/未验收；Codex 后台终端/子代理、Claude 后台 agents、Pi detached 子进程不能仅凭主回合退出判停止；现有 context/exec 客户端取消不足 |
| R-039/R-040/R-044/R-065/R-071 | 控制面继续任务分支 + PR；取消与发布对账，独立作业目录内修冲突；共享容器不改变发布授权 | 未验收；R-065 的 shell 路径强制约束与测试证据未解决，不能只凭输出过滤通过；结果读取接口仍缺失 |
| R-054/R-092/R-093 | 显式 thread/session 续接或从 issue 全分页、数据库/Git/已确认产物重建；重登不自动续跑已停止任务 | 未实现/未验收；进程内状态和 CLI 缓存不是持久恢复依据，不重放控制评论/外部副作用 |
| R-057 | 保留终端附着要求；Codex 单 app-server 多 thread 没有逐任务交互 PTY | 未验收；不能另开一个共享 auth 的交互 Codex 冒充原 thread，后续评审原生工具终端/会话视图接法 |
| R-095/R-096 | 只挂一个 Agent 容器的认证卷；不新增多挂字段、认证 sidecar/同步器；备份停止该 Agent 全部工作与刷新 | 未实现/未验收；认证白名单映射的首次创建/rename/logout/重启、Provider 导入导出/保池恢复仍需验证；磁盘撤回不能撤回上游 token 轮换 |

设计局部复杂度**中等**：删除两类工作容器生命周期和跨容器凭据分发，复用原生认证、队列与受管卷。
整体编排仍**高**，主要剩余成本是持久任务状态、原生双向通道、工具退出确认、结果发布和备份恢复。
本轮不新增服务或依赖；强制进程约束仅在原生清理不足时再评审，不先设计通用监督器。
容器拓扑已有明确授权，不再请求重复确认；高复杂度实现仍未获本轮授权。

固定上游基线沿 §24：Codex `rust-v0.162.1`、Claude Code stable `v2.1.287`、Pi `v1.2.0`；未升级镜像。
重新只读核验 Codex app-server 初始化/thread/session/auth/cancel/shutdown，Pi auth/RPC/bash/process cleanup，
以及 Claude 官方固定 tag 的并发刷新与后台 agent 记录。源码入口集中在[研究 §9](../../docs/research/central-accounts-and-cliproxyapi.md)。
没有执行原生登录、真实模型调用、账号撤销或容器运行测试，不复用旧单元测试作为新拓扑验收。

ANAS 基线 HEAD `f8056361ed4bf571e119d2dcf48bee7e66afd8c2` 加本轮开始工作树；快照覆盖 ai_agent 与 computeclient
的 85 个源码/配置文件，清单 SHA-256：`7fb7d41d41f9d91fb414204e3e3baf4b0a81e9e7255ad8c17912923cb4d00b48`。
证据目录 `/tmp/anas-ai-agent-shared-container-20261015/` 保存本轮开始文档快照、源码清单、增量审查与门禁日志；
固定源码沿用 `/tmp/anas-ai-agent-stable-cli-20261014/`。这些是本地临时证据，不作为共享耐久归档。

- [x] 同步主设计、持久化、研究、双语入口及既有需求 ID，移除当前规范中的旧实例销毁/跨项目隔离要求。
- [x] 核对原生登录、刷新、显式会话和取消的固定版证据，区分上游能力、推导和未验收部分。
- [ ] 获准实施后接通固定镜像/原生流，验证两项目并发刷新与停止 A 不影响 B；认证白名单与正确恢复一并验收。

验证结果：已重新生成需求/计划索引；`docs:check-requirements` 通过（25 份当前需求文档、735 项；
其中 ai_agent 96 项归属一致，测试目录 6 组/59 项），`docs:check-requirement-status` 与
`docs:check-plan-status` 通过（各 29 份），`docs:check-status` 通过（109 份）。
`gen-module-docs --check` 首次因沙箱不能写系统 Go 缓存失败，改用 `/tmp/anas-go-cache` 后通过，
未申请额外权限；`docs:build` 完整通过，仅有打包体积提示。§24 的 user_portal 死链在当前工作树已不再出现，
本轮未修该无关模块。相对开始快照的新增链接/空白检查通过，85 个源码/配置字节一致；未跑真实账号/容器测试。
日志为证据目录中的 `check-*.log`，增量见 `incremental.diff`。里程碑保持未完成，不把文档通过计作运行验收。

下一动作：继续收敛原生任务停止确认和认证白名单映射的验证方案；用户要求暂不实现，保持设计阶段。

## 26. 2026-10-15：容器停止后的工作进度恢复补充

用户确认将前述恢复要求补入文档，本轮只改文档，不实现、不停止容器、不登录账号。容器停止后恢复进度
明确属于一期；沿用 R-054/R-092 细化场景，R-043 明确主动停止状态跨重启保留，R-095 区分完整临时代码与
必须保存的未发布变更；没有新增需求 ID、替换既有恢复标准或要求保存 CLI 内部状态。

| 需求 | 本轮文档结果 | 验收状态 / 后续验证 |
| --- | --- | --- |
| R-054/R-092 | 正常停止前保存该 Agent 所有任务的基线、未发布变更、进度与暂停原因；保存失败阻止正常停止/重建 | 未实现/未验收；验证双项目停止再启动、未跟踪新文件/删除/二进制恢复，磁盘满/数据库失败时保留唯一副本 |
| R-054/R-044/R-093 | 启动先核对外部副作用/授权/批准/预算，再续接或重建；异常从最近确认检查点继续并报告未确认增量 | 未实现/未验收；删除 session 和根盘、保存中途异常、远端 PR 成功但本地回执缺失，不重复发布或盲目重做 |
| R-043/R-087/R-088 | 保留主动停止/原暂停原因，容器启动/重登不自动续跑；状态评论由程序展示检查点和阻塞 | 未实现/未验收；A 主动停止、B 维护暂停后同容器重启，A 不续跑，B 只有原授权/调度有效时再入队；原始命令/尾文不进入上下文 |
| R-095/R-096 | 代码/CLI 缓存可重建，必要结果包复用 DATA_PATH，结构化进度复用数据库；日常停机不增加 Provider 全量导出步骤 | 未实现/未验收；备份仍覆盖已有一致恢复点并保持恢复后的停止保护，不新建同步服务或第二套进度库 |

实现检查表与 e2e 场景已更新，结果均保持待实现。恢复设计复用已有任务状态、结果移交和启动对账；本轮细化
局部复杂度中等，整体编排仍高，没有增加独立服务/新契约/依赖。正常停止保存失败必须阻止继续，强制停机
则明确进入异常恢复范围，不能假称零丢失或缩减正常停机保证。

基线为 HEAD `f8056361ed4bf571e119d2dcf48bee7e66afd8c2` 加本轮开始工作树。证据目录
`/tmp/anas-ai-agent-progress-recovery-20261015/` 保存开始快照、增量和检查日志；85 个 ai_agent/computeclient
源码与配置文件清单 SHA-256 为 `7fb7d41d41f9d91fb414204e3e3baf4b0a81e9e7255ad8c17912923cb4d00b48`。
本地临时材料不是共享耐久归档；本轮不重跑 CLI 版本研究，也未执行真实停机/故障恢复测试。

已重新生成需求/计划索引，`docs:check-requirements` 通过（25 份、735 项，ai_agent 96 项；测试目录 6 组/59 项），
`docs:check-requirement-status` 与 `docs:check-plan-status` 各 29 份一致，`docs:check-status` 通过（109 份），
`gen-module-docs --check` 与 `docs:build` 通过（仅有打包体积提示）。新增相对链接与空白检查通过，85 个
相关源码/配置与开始快照一致；日志见上述目录的 `check-*.log`，增量见 `incremental.diff`。
未执行真实停机/恢复验收，不以文档通过替代功能验收，M4/M6/M12 保持未完成。

下一动作：继续评审原生任务退出确认、结果移交与认证白名单的最小接法，后续获准实施时按上述场景验收；当前暂不实现。

## 27. 2026-10-15：任务退出确认与结果保存接口评审

本轮按用户要求仅评审并更新设计；不实现接口、不改 schema/镜像、不调用模型或操作真实容器。沿用
R-043/R-044/R-054/R-087/R-088/R-092/R-093，未新增需求 ID 或缩减既有验收范围。

| 代码观察 / 设计遗漏 | 文档中的修正与最小复用方式 | 需求与验收状态 |
| --- | --- | --- |
| `TurnQueue.Interrupt` 清内存队列并取消 context；没有持久暂停/运行归属或 guest 退出确认 | 暂停意图与派发认领核对；原生 adapter 确认回合及工具退出，清理使用有期限且独立于任务取消的 context；停止与启动/完成/发布交错均对账 | R-043/R-044/R-087；未实现/未验收，不能据 Go context 取消判通过 |
| compute `Stop` 执行 `--force`，无停止后 Inspect；WaitForGuest 仅检查入口文件 | 全 Agent 退出/保存/认证停写检查后才调用 Stop，再 Inspect；失败保留维护暂停，不自动 Start 撤回；各正常清理入口共用检查 | R-054/R-092；未实现/未验收，不宣称已具备优雅保存停机 |
| ExecStdin 丢弃输出；Artifact 是文档提交模型，Store 没有持久作业/检查点接口 | 优先扩展受租约约束的流式 exec，固定短命入口导出冻结结果；文件校验落盘后事务提交数据库引用，保存回执与发布授权分开 | R-054/R-092/R-093；接口草案，断流/大产物/冻结稳定性尚未验证 |
| 文件成功、数据库失败或成功回执丢失的处理此前不够明确 | 按 job/运行代次/检查点序号查询，同键同内容复用；旧检查点和唯一副本保留，重试不调用模型；空改动仍保存结构化进度 | R-044/R-054/R-092；未执行故障注入，不能把文件存在/outbox 预留当确认 |
| 控制面单独重启时 guest 可能仍执行；已保存结果也可能缺失/损坏 | 先核对旧运行归属及原生状态，未知不重复启动；结果缺失阻塞并显式处理，不能静默回退或凭入口存在放行 | R-043/R-054/R-093；未验收，继续保留主动停止与副作用对账要求 |

代码依据：`orchestrator/turns.go`、`store.go`/`postgres.go`、`artifacts.go` 与
`internal/computeclient/client.go`/`exec.go`。这是已观察到的组件边界和执行链路设计缺口，不把尚未接通的
调用路径描述成真实部署已发生的数据丢失。Codex/Claude/Pi 原生后台工具的退出能力仍沿 §25 固定版证据，
本轮没有重新查询最新版本或把源码推导当作运行证明。

局部复杂度**中等**，整体编排仍**高**：必要成本是任务归属、工具停止查证、文件与数据库的两步确认及重启
对账。简化为同一数据库、同一份结果包、原生 exec/adapter 和现有 Stop/Inspect；不增加同步服务、上传
服务、独立监督器、第二数据库、分布式事务或分块续传。流式 exec 兼用导出是本轮优先验证的建议，不能
证明适用时再评审独立文件读取接口，不同时建设两种机制。高复杂度的实施仍不在本轮授权范围。

- [x] 在主设计细化三类确认、停止/派发/发布竞态和控制面重启；持久化设计列出保存输入/回执、顺序及失败表。
- [x] 将确认语义写入既有需求正文，并更新 M4/M6 检查表和阻塞项；M4/M6/M12 继续未完成。
- [ ] 获准实施后验证停止 A 不影响 B、取消 context 后的有限清理、退出未知、磁盘满、数据库失败/回执丢失、停止超时、旧 guest 仍运行及结果损坏；均未执行。

基线为 HEAD `f8056361ed4bf571e119d2dcf48bee7e66afd8c2` 加本轮开始工作树。证据目录
`/tmp/anas-ai-agent-exit-save-review-20261015/` 保存开始快照、源码清单、增量与检查日志；85 个相关源码/配置
清单 SHA-256 为 `296b23e62e5b129091a49fdd0cedf35a0a227a2cf3329c7e28e79db6fac95dd4`。
本地临时材料不作为共享耐久证据归档；其他任务的工作树变化不计入本轮修改。

已重新生成需求/计划索引；`docs:check-requirements` 通过（25 份、735 项，ai_agent 96 项；测试目录 6 组/59 项），
需求/计划状态检查各 29 份一致，文档状态检查通过（109 份），`gen-module-docs --check` 与 `docs:build`
通过（构建只有打包体积提示）。新增相对链接与空白检查通过，85 个相关源码/配置与开始快照一致；日志为
上述目录的 `check-*.log`，增量见 `incremental.diff`。本轮只修改 4 份设计/需求/计划文档；未执行真实容器、
账号或故障恢复验收，未以文档通过代替功能验收。

下一动作：先验证流式 exec 是否足以同时承载原生控制与固定结果导出，再收敛三家 CLI 的工具退出证据；
当前继续设计阶段，暂不实现，不把接口草案当作可用功能。

## 28. 2026-10-15：固定 CLI 退出与导出核验、验证用例补齐

本轮仅只读核验固定源码/包及官方资料，更新设计和验证用例，不实现 adapter、compute 流式接口、导出器或
测试脚本。不修改版本选择：Codex `0.162.1`、Claude Code `2.1.287`、Pi `1.2.0`。证据与推导集中在
[研究 §10](../../docs/research/central-accounts-and-cliproxyapi.md)，当前行为与建议接法已同步主设计/持久化设计。

### 28.1 核验结果与阻塞

| 范围 | 本轮确认 | 尚未通过 / 适用需求 |
| --- | --- | --- |
| Codex 原生退出 | 固定源码可区分 startup interrupt、turn 中断及空闲卸载；最后订阅者卸载超过 10 秒仍等待，运行循环结束后发 closed；archive 则可超时继续 | 实际固定二进制/镜像、后台命令/子代理与慢清理仍未运行；closed 不等于无清理错误。R-043/R-049/R-054 未验收 |
| Codex 命令字节流 | 固定 command/exec schema/实现/上游测试有分流、base64 增量、capReached、连接归属和断线终止；没有把上游测试当成本轮运行结果 | 需验证字节完整性与 ANAS 背压/保存；不是模型工具取消入口，不增加默认专属导出路径。R-092 未验收 |
| Pi 原生退出与输出 | 固定文档/源码要求清原生队列后 abort；活动工作等待 settled；abort_bash 响应不等待原请求结束；bash 输出清洗/截断、HTML 导出仅会话 | 后台脱离跟踪、自定义工具、两项目并发尚未运行。包要求 Node ≥22.19.0，本机 Node 22.14.0 低于要求，本轮未运行该包，未安装依赖。R-043/R-054/R-092 未验收 |
| Claude 原生控制 | 固定更新记录证实 stream-json 和后台会话 stop；当前官方 SDK 说明 interrupt 后排空旧结果；CLI stop 明确面向后台会话 | 固定 2.1.287 Linux 二进制未运行；SDK 文档不能证明裸 CLI 的控制帧/终态字段，父 PID/result 不证明工具退出。R-043/R-054 未验收 |
| 共同导出 | Incus 官方非交互 exec 使用独立 stdin/stdout/stderr；推荐同一 compute 能力、不同控制/导出会话 | 现有 ExecStdin 丢弃输出、execRunner 缓冲限额仍在，流式扩展未实现；未跑真实 Incus 传输。R-092/R-093 未验收 |

本轮新增证据不是完整运行验收。尤其不能以 Codex closed、Pi settled、Claude result 中任意一个信号
独立判定所有进程均退出。无法确认目标工具已停止时保留阻塞，不因原生协议存在就将 M4/M6/M12 标完成。

### 28.2 验证用例设计（未执行）

以下 V01—V18 是本节稳定场景编号，细化既有需求，不新增需求 ID。ai_agent 尚未采用机器可读用例目录；
这些是设计用例，不是假称已存在的脚本或可发现测试命令，实施时再按仓库用例标准登记正式入口。

统一前提：在受管 Linux 测试环境锁定三家实际制品版本/摘要及 Incus 版本；一个 Agent 两个项目 A/B，
同 issue 不并发，两者独立 cwd/会话/任务分支。普通前台命令、原生后台工具、子代理、脱离进程组的诊断
进程分别做子场景，记录适用配置，不能只测最简单的前台命令就宣称 R-043 完成。运行账号/模型用例属于
后续真实验收，本轮不执行；可无模型完成的传输/协议探针单列，不能代替模型工具退出验证。

退出判定同时保留原生事件、预置进程的 PID/PGID/起始时间、运行归属和测试心跳/文件写入记录。心跳停止
只是辅助证据，不能用短时间没输出代替进程退出；观察不到进程状态也不能默认成功。期限来自既有任务/
清理限额，超时应产生可重试阻塞，不能无限等或终止共享 Agent。任何步骤都不把密钥或原始模型正文放入日志。

| 编号 / 需求 | 前提与操作 | 期望结果及必要证据 |
| --- | --- | --- |
| V01 / R-083、R-043 | 记录实际 `--version`、制品摘要、运行模式、guest OS/Node/Incus；检查功能/实验开关与自动升级设置 | 与固定基线一致才测试；当前官方文档新增字段不得直接当固定版字段。差异记阻塞，不偷偷更新版本 |
| V02 / R-043、R-087 | Codex A 分别在启动、等待工具批准、活动 turn、自然结束时取消；重复发送/使用错误 turnId | 匹配同代终态，启动 ACK 不判退出；已结束/错误 ID 对账处理，不重跑；原始 `/stop` 与尾文不进模型 |
| V03 / R-043、R-054 | Codex A 中断后最后订阅者退订，分别制造慢关闭、仍有第二订阅者、断流；与 archive 超时路径作对照 | 只在对应运行关闭并核验工具/错误后确认；慢卸载不因 10 秒告警假成功；多订阅者/确认丢失保持未知，archive 成功不替代退出 |
| V04 / R-043、R-049 | Codex A 留有后台终端/子代理，B 持续工作；取消 A，观察完整工具范围 | A 工具已停且 B 不中断；不能用独立 command/exec/terminate、杀 app-server 或实验接口未经验证的成功回执通过 |
| V05 / R-092 | 用 Codex 独立 command/exec 运行固定无模型字节探针，跨块二进制输出，触发输出 cap、非零退出及连接断开 | 关联 processId/流，解码并核对摘要/长度和最终退出；capReached、断流不能保存成功；最终 stdout 为空不误判丢包；重连不复用旧句柄 |
| V06 / R-043、R-054 | 固定 Claude `-p` 流式作业运行中取消，分别在权限等待/文本/工具中断；保留迟到结果后再显式恢复 | 先核对实际支持的控制入口/消息，再排空旧代输出，终态不串任务；控制协议未确认则用例阻塞，不猜 SDK 控制帧或调用模型代为停止 |
| V07 / R-043、R-049 | Claude A 启动后台 shell/子代理，B 运行；观察 result、A 主进程退出和工具存活；另核对后台会话 stop 的适用范围 | 没有后台工具退出证据不能确认 A 停止；不假定 `claude stop <id>` 控制任意 `-p`，不自动启 daemon/重启 worker，不误停 B |
| V08 / R-043、R-087 | Pi 活动 run 中有 steering/follow-up；先持久暂停，clear_queue 响应后 abort；另测 retry/压缩、已经 idle、handled prompt | 返回队列与持久输入对账保留；agent_end 后不提前成功，活动 run 等 settled/idle；已空闲不死等新事件；停止后无自动续跑 |
| V09 / R-043、R-054 | Pi 手工 bash 持续输出，同时取消 agent 与 abort_bash；分别测被跟踪组、脱离组、TERM/HUP、硬杀主进程 | abort_bash ACK 与原 bash 结果分别记录；查证预置子进程退出，逃逸未知则失败；不依赖 SIGKILL 下的 trap 保存成果 |
| V10 / R-043、R-044、R-087、R-088 | 三家分别重复 `/stop 尾文`，与新输入、自然完成、push/PR 请求竞态；取消后保存 | 仅目标停止，普通消息保留；无控制文本进入重建上下文；已发副作用先查证，不重复发布；程序更新退出/保存状态，保存不调用模型 |
| V11 / R-092、R-054 | 同一冻结结果含允许的新文件/删除/执行位/符号链接、8 MiB 二进制、CRLF/ANSI/NUL/非 UTF-8 字节；经非 PTY 导出重建 | 逐字节摘要、大小和最终树一致；超过 4 MiB/50 KiB 不静默截断；不混 stderr，不跟随链接，不用 Pi 文本日志/HTML 或 Claude transcript 替代文件 |
| V12 / R-092 | 导出分别出现“完整 stdout 后非零退出”“成功退出但读流失败”“提前 EOF”“长度/摘要不符”；重复读取冻结结果 | 所有不完整组合都拒绝保存；同键同内容可重读，不重跑模型，不覆盖上个有效检查点或删除源 |
| V13 / R-043、R-092 | 暂停结果接收，制造慢盘、大 stderr 和超限，再发送目标停止/状态请求 | 原生控制会话仍可处理，内存与日志有界；超时取消短命导出并查证，不关闭共享 CLI 流；不为背压加入无界队列 |
| V14 / R-092、R-054 | 停止后冻结期间/读取时源树变化，或有被拒必要路径；无文件变更但有进度 | 变化/缺项显式失败，保留源并重新冻结新序号；空 diff 仍记录进度，不能“导出了部分文件”就报完整 |
| V15 / R-044、R-092 | guest/DATA_PATH 空间不足；文件已落盘 DB 失败；DB 提交成功但回执丢失；相同键不同内容 | 同键查询与有限重试，不重跑模型；不同内容拒绝覆盖；唯一副本与旧检查点保留，正常停机/删除/重建被阻止 |
| V16 / R-054、R-092 | 两项目正常维护，包含原本已手工停止的 A；全部退出/保存后 Stop 超时、查询失败或实例消失 | 任务退出/保存/容器停止分开记录；Inspect 查证，未知保持维护暂停，不自动 Start 撤回；A 原暂停原因不丢 |
| V17 / R-043、R-054、R-093 | 只重启控制面且 guest 仍活跃；丢连接/旧句柄；重登后检查主动停止、完成和维护暂停任务 | 不重复启动；核对运行归属、账号/批准/预算及副作用后才恢复；未知阻塞，主动停止不续跑，入口可执行不代替就绪 |
| V18 / R-054、R-092、R-093 | 分别丢 CLI session、重建根盘、破坏保存文件，恢复已确认的新文件/二进制；另测强杀在最后检查点之后 | session 丢失不重置现存改动；根盘重建可还原确认结果；文件损坏阻塞且明确处理；强杀只承诺最后检查点，未保存增量不假称已恢复 |

用例执行时按 V 编号记录请求/事件顺序、进程观察、结果摘要/检查点、A/B 状态、外部提交/PR 对账；原始材料
存 Git 外并记录保全位置。以上全部**未执行**；源码中存在上游测试仅作为编写依据，未计入本项目通过项。

### 28.3 简化结论、基线与文档检查

优先复用原生回合/线程退出路径和 Incus 管道；分别维护各 CLI 的必要语义，不抽象成“任何 ACK 都代表退出”。
共同结果导出独立于 CLI/账号状态，一种受控实现服务三家；不新增 Claude daemon、SDK/sidecar 依赖、三套
文件导出协议或数据流多路复用层。局部复杂度中等，整体仍高；无法满足全部工具退出时保持现有判据阻塞，
不提前引入 cgroup/监督服务，不擅自缩减后台工具范围。本轮没有需要新增确认的实施决定，仍暂不实现。

ANAS 基线 HEAD `f8056361ed4bf571e119d2dcf48bee7e66afd8c2` 加本轮开始工作树；85 个源码/配置清单摘要
`296b23e62e5b129091a49fdd0cedf35a0a227a2cf3329c7e28e79db6fac95dd4`。固定源码/包沿用
`/tmp/anas-ai-agent-stable-cli-20261014/`，本轮 27 份上游源码/制品/元数据清单摘要为
`bbdf478c50e12aec24e0a360c9fc321aed924c1bfe3137997bf0f00f6c93e10d`，位于
`/tmp/anas-ai-agent-runtime-exit-export-20261015/upstream-read-baseline.json`。该目录保留本轮开始快照、增量和
文档检查日志，本地临时证据不是共享耐久归档。没有下载/执行 Claude 二进制，没有运行上游测试、模型调用、
真实 Incus 或故障注入。

本轮核对缓存的 Codex/Pi npm 包，均与各自固定版本元数据的 SHA-512 integrity 一致（见证据目录
`package-integrity.json`）；这不代表执行过其中的 CLI。已再生成需求/计划索引；需求检查通过（25 份、
735 项，ai_agent 96 项；测试目录 6 组/59 项），需求/计划状态检查各 29 份一致，文档状态检查通过
（109 份），`gen-module-docs --check` 和 `docs:build` 通过（只有打包体积提示）。新增相对链接/空白检查
通过，85 个相关源码/配置与开始快照一致；仅修改 4 份设计/研究/计划文档，增量见 `incremental.diff`，
日志为 `check-*.log`。V01—V18 的运行验收仍全部未执行，不以文档门禁替代功能通过。

下一动作：按 V01 取得匹配的 Linux 制品与环境，再优先验证 V02—V09 的原生退出和 V11—V13 的无模型
字节传输；用户当前要求设计阶段，以上仅列后续验证顺序，不在本轮实施。


## 29. 2026-10-16：验证实例、直接推送、Agent 审核 PR 与预算分期

用户确认：发布前加验证实例，测试失败要反馈给 Agent 继续修改；用户可以直接推送到 master，也可以让 AI 审核 PR；
`CAP_ai_agent_budget_high` 放到二期。设计依据 §28 之后的当前文档整理（每 Agent 一个容器、模式 1 原生登录），
只改设计与需求，未改代码、schema 或 manifest。

| 需求 | 决定与设计结果 | 验收状态 |
| --- | --- | --- |
| R-071 | 验证实例：同镜像、无认证卷/模型出网的一次性容器，应用已保存结果并核对树摘要，按冻结基线 `.anas-agent.yml` 复跑测试与 lint；失败报告（失败命令、用例、末 200 行、完整日志路径）作为程序回合交回同一会话；`verify_max_rounds` 默认 3，用尽发 WIP PR；环境故障不反馈给 Agent（设计 §5.6.4） | 改写；未实现，§28 V 用例需补验证循环场景 |
| R-040 | 恢复直接推送：`ai:direct` + 验证通过 + 无风险声明 + Agent 账号 `user_can_push`，快进并核对预期 SHA；否则退回 PR；文档提交同样适用（设计 §5.6.5） | 改写；替代 10-12“只走 PR”；未实现 |
| R-066 | 风险声明强制人工批准且只能以 PR 完成 | 改写；M8 既有 `resolveCompletion` 把风险项降级为 PR，仍满足，M8 保持完成 |
| R-058 | 一期档位由部署与仓库配置限制（`allowed_budget_tiers`），按人限制的 `CAP_ai_agent_budget_high` 移到二期 | 改写；未实现 |
| R-097（新增，M13） | Agent 审核 PR：Forgejo 无服务端插件；Agent 账号作为普通审核人，经 `pull_request_review_request`、`/review` 或仓库自动审核触发，在 Agent 容器只读审核，原生审核接口固定 `COMMENT`；一期不审 fork PR（设计 §3.10） | 新增；接法已由用户确认，未实现 |

已对照 Forgejo `v16.0.5` 固定源码的 swagger 与 `modules/webhook/type.go`：存在 `pull_request_review_request`
事件、`POST /repos/{owner}/{repo}/pulls/{index}/reviews`（`commit_id`、`event`、行级 `comments`）、
`requested_reviewers`，以及分支接口的 `protected` / `user_can_push` 字段；`CreatePullRequestOption` 没有 draft
字段，草稿依赖标题 `WIP:` 前缀。以上只是接口定义核对，未在真实 Forgejo 上调用，真实行为列入设计 §11。
下载副本只放在会话临时目录，不是共享归档。

- [ ] 实现验证实例与失败反馈循环（R-071），并在 §28 用例中补“失败 → 报告 → 修复 → 通过”与“轮数用尽”场景。
- [ ] 实现直接推送条件与退回 PR（R-040）。
- [ ] 实现 Agent 审核 PR（R-097），先在 16.0.5 上验证请求审核事件、行级评论与 `COMMENT` 不计入批准。
历史任务（已被 §31 取代，不再实施）：二期 `CAP_ai_agent_budget_high` 按人限制高预算档。

同日用户确认 Agent 审核 PR 按设计 §3.10 实现。随后的需求复评见
[2026-10-16 需求复评](../reviews/2026-10-16-requirements-review.md)，其中的修改建议尚未应用到需求矩阵。

下一动作：由用户决定需求复评中的修正与范围建议；仍为设计阶段，暂不实现。

## 30. 2026-10-23：方案复核与本地检查（非验收）

> 历史快照：其中“单 issue 评论缺分页”的判断已被 §33 的固定版源码与实测推翻；issue 列表缺分页的缺陷成立。

用户要求检查方案、总结要点并审核问题。本轮只增加[独立评审](../reviews/2026-10-23-ai-agent-design-review.md)、
本节检查记录与评审索引，不修改需求、运行实现或里程碑状态。整体仍未通过验收，旧通过基线不改变。

基线：HEAD `058d5c2ce87253897e1619b762f42cef9c3e71ee` 加本轮开始时的未提交工作树，非该 commit 的纯净制品。
关键输入 SHA-256 前 16 位如下；完整摘要随临时证据保存。计划摘要指追加本节之前的版本。

| 文件（相对本 Module） | SHA-256 前 16 位 |
| --- | --- |
| `dev-docs/requirements/ai-agent.md` | `99cb17832a8f4cdd` |
| `dev-docs/plans/ai-agent.md` | `4fca54355aecd0c2` |
| `docs/architecture/orchestration-design.md` | `832df5aa1426ca372` |
| `docs/architecture/persistence-and-recovery.md` | `73fb77057507ac4fa` |
| `orchestrator/main.go` | `2e580c5ad5af7d21a` |
| `orchestrator/reconcile.go` | `aad830c60f0d776be` |
| `orchestrator/queue.go` | `04cbce6d2746fa2d4` |
| `orchestrator/forgejo.go` | `329722a88b5d179f6` |
| `orchestrator/forgejo_issues.go` | `aa8724b6cb55846da` |

| 检查范围 / 需求 | 本轮结果 | 验收限制 |
| --- | --- | --- |
| `go test ./modules/ai_agent/...` | hook、orchestrator 两包通过 | 常规本地测试，不代表 daemon 业务链路、固定 CLI 或真实宿主验收 |
| R-003/R-012/R-013/R-044：明确失败后的 outbox 重试 | **失败**：首次回调报错，再次同键调用得到 `wrote=false, err=nil`，回调总次数仍为 1 | Go overlay 临时探针，MemoryStore；PostgreSQL 冲突逻辑仅静态复核，未连真实数据库 |
| R-041/R-047：前置未知或已取消时阻塞下游 | **失败**：unknown、cancelled 两个子用例均被 `blockedBy` 当作满足 | 组件复现；尚无已接通执行链路，不声称发生真实下游误执行 |
| R-013/R-054/R-093：完整扫描与上下文读取 | 静态复核仍有单页读取；未执行真实分页验收 | `IssuesUpdatedSince` 固定 50 条，`Comments` 无翻页 |
| R-028/R-040/R-043/R-071/R-097：批准、停止、验证与审核 | **设计阻塞**，见评审 F1—F4 | 尚无实现验证；不把规则互相冲突视为可通过 |
| R-065、R-041/R-047：路径边界与依赖语义 | **待明确**，见评审 F5—F6 | 本轮未增删或收窄需求 |
| `docs:check-requirements`、`docs:check-requirement-status`、`docs:check-plan-status`、`docs:check-status` | 通过 | 证明归属、索引和文档状态格式一致，不证明方案语义一致或功能完成 |
| `npm run docs:build`、本轮文档链接与 whitespace 检查 | 通过；构建 v0.1.1 文档，存在 bundle 大小提示 | 仅为文档校验，不改变功能验收结论 |
| Forgejo 16.0.5 / Incus / CLI 登录、取消、预算、验证、恢复 E2E | **未执行** | 无部署、账号登录、模型调用或外部状态变更 |

原始探针、overlay、失败输出与完整摘要位于本机 `/private/tmp/ai-agent-review-20261023-yglw0wdu/`
（`review_probe_test.go`、`overlay.json`、`probe.log`、`baselines.json`、`docs-build.log`）。它是可清理的临时证据，**不是共享持久归档**；
未向跟踪文件加入日志或测试代码。探针分别断言“已知失败可重试”和“未成功的前置保持阻塞”，退出码 1 为复核到缺陷，
不是常规测试通过。项目连接工具 `open_workspace` 两次返回内部错误，改用本地只读检查和文档编辑完成。

下一动作：修正设计中的停止后发布、自动换基线、审核越过执行授权三处冲突；确认验证入口/路径/依赖与终端边界；
修复已存在的 outbox、队列依赖和分页缺陷后，按既有里程碑验证一个 CLI 的原生生命周期并接通闭环。用户本轮只要求审核，
以上修复未实施；持久目录/保池恢复等高复杂度待确认部分不据此获得实施授权。


## 31. 2026-10-23：单一 Samba AD 使用组（已确认，尚未实现）

用户提出改为“在一个 Samba AD 组中即可使用 ai-agent”，在说明可信操作员范围及仓库/分支边界后，
用户回复“按你的意思继续”。本轮落实到需求、设计和实施清单，不修改运行代码、数据库、分组成员或部署。
本节取代此前章节中的动作分级、实例/终端组、独立否决表以及二期个人高预算组安排；历史验证记录保留。

决定：唯一使用组为 `CAP_ai_agent_use`，成员可操作全部启用 Agent，管理员无例外。只保留成员检查、
稳定目录身份对应、人的仓库访问、机器人仓库范围、任务批准、预算/分支保护与审计。组内 read 用户可驱动
机器人写入其可访问仓库；不扩大人的 Forgejo 原生角色。旧组成员不自动迁入新组，未来部署时须显式确认名单。
撤权统一走移组/账号停用；开始、恢复与发布前复核，检测撤权后使批准/提议失效并停止相关任务。

复杂度：授权规则低，接入实现中等（目录身份对应、事件失效、发布前检查）；整体编排仍高，主要来自
共享容器并发、凭据刷新、可靠取消、验证发布与恢复。本次简化不更改这些已确认设计，也不授权未定稿恢复方案的实施。

| 需求 / 评审项 | 本轮结果 | 运行验收 |
| --- | --- | --- |
| R-031/R-033 | 标为已废弃，永久保留 ID，移出里程碑归属 | 不再作为验收目标 |
| R-032/R-035/R-057/R-058/R-059/R-074/R-082/R-086/R-097 | 按单组模型同步；终端和审核无额外等级，测试复跑仍需具体任务批准 | 均未执行新判据；不能继承旧组件通过结论 |
| R-098/R-099 | 新增仓库访问边界与撤权判据，归 M3；对应 E2E 待实现 | 未实现/未执行 |
| 2026-10-23 评审 F3 | 旧 plan/execute 权限矛盾在设计层解除；补齐固定 head 测试批准和自动审核操作人归属 | 未实现/未验收 |
| 评审 F1/F2/F4/F5/F6 | 停止后发布、换基线批准、验证入口、路径限制和依赖成功语义仍待处理 | 本轮未解决 |

本轮基线：HEAD `058d5c2ce87253897e1619b762f42cef9c3e71ee` 加开始时未提交工作树。原始快照、
增量和检查日志保存在本机 `/private/tmp/ai-agent-single-group-20261023-iurxkfgr/`；它不是共享耐久归档。
检查结果：

- 需求归属检查通过：本 Module 97 项有效需求全部归属且 E2E 记录一致，另 2 项废弃；全仓库覆盖检查 28 份/773 项通过。
  但 `npm run docs:check-requirements` **整体失败**：后续 `gen-test-case-docs --check` 发现当前工作树的
  `test-env/cases/llng-production-readiness/cases.yml` 中 `LLNG-READY-T-001` 实现摘要过期。本轮未修改该主题，未刷新摘要掩盖失败。
- `docs:check-requirement-status`、`docs:check-plan-status`、`docs:check-status` 通过；两个索引已重新生成，无额外内容变化。
- `gen-module-docs --check` 首次因默认 Go 缓存目录权限失败，改用本轮临时 `GOCACHE` 后通过。
- `docs:build` 首次发现新增技术文档相对链接无法在生成站点解析，已按既有写法修复源文档链接；再次构建 v0.1.1 通过，仅有 bundle 大小提示。
- 13 份 Markdown 有本轮增量；58 个 ai_agent 非 Markdown 源码/配置与开始快照一致。新增 9 个相对链接及增量 whitespace 检查通过。
  当前需求 SHA-256 为 `a2c5818dab1cd66b15c84201853782130d0b0daa4db53bf6a8c1acf3797b5910`，
  设计为 `3e2b8355a6fdc7f56b7cdd75cac5d4ee928726b22c8a2e10406c422c9a9a6538`；完整文档摘要与 `incremental.diff` 在上述临时目录。
- 没有运行代码测试或真实 Samba/Forgejo/Incus 验收；文档通过不代表单组权限已经生效。

下一动作：处理剩余设计阻塞；随后按 M3 接通单组模型与真实环境用例。文档变更不代表运行时已切换权限。


## 32. 2026-10-23：高优先级修订与组件修复（部分通过，未完成验收）

> 历史快照：本节误加的单 issue 评论翻页循环在真实 Forgejo 16.0.5 失败，已按 §33 撤回；其余通过基线保留。

用户要求按建议修改，并明确选择 R-065 的“发布边界（复杂度较低）”。本轮完成已确认的设计修订、
outbox/依赖/分页三项组件修复及针对性测试。复用控制面、数据库和 PR 流程，无新增依赖或服务；
局部修改复杂度低至中等。整体编排仍复杂，不在本轮启动共享 CLI 生命周期、执行发布或未定稿的恢复实施。
历史评审与 §30—§31 记录作为变更前基线保留，当前结论以本节及前部清单为准。

| 需求 / 评审项 | 本轮结果 | 验收边界与后续 |
| --- | --- | --- |
| R-003/R-012/R-044：outbox；§30 失败探针 | 明确未写入可原子重试；完成重复跳过；在途/未知返回错误，不重放。MemoryStore 的新 Outbox、并发重试、远端成功但本地失败、无法保存可重试状态均有通过用例；同键不同种类/目标拒绝 | PostgreSQL 已补 `retryable` 迁移与相同转换测试，但本轮无隔离数据库，未运行。既有未完成行默认不重发；未知结果自动查证/持久消费仍未接。R-003/R-044 整体验收未通过 |
| R-041/R-047：依赖；§30 失败探针/F6 | 队列只接受 `JobDone`；缺失、取消、失败、阻塞、等待/运行和依赖环不放行。设计明确代码待合并/直推成功，文档待约定固定产物可读；issue 关闭只触发核查 | 本地队列测试通过；真实交付核验未接，不能只见 PR 创建就写 `JobDone`。里程碑仍打开 |
| R-013/R-054/R-093：分页 | issue 与评论逐页读到空页并去重；包含 50 条/短页、后续页失败/重复页无进展测试。对账完整入库后推进游标，下次回读前一秒，同秒边界测试通过 | 本地 HTTP stub 通过，固定 Forgejo 全分页实测未执行；多页不是原子快照。正常消息快照/消费游标及丢 session 恢复仍未实现，不能记恢复通过 |
| R-040/R-043/R-071；F1/F2 | 主动停止/撤权/批准失效只保存不发布；预算/轮数耗尽只在发布资格有效且未停止时可发草稿 PR。目标前进/预期 SHA 不符先失效批准，重新批准后才整合、验证和发布 | 设计与需求一致性修订；实际运行停止、发布竞态及批准门禁未实现/未验收 |
| R-100；F4 | 新增验证配置/入口/脚本或测试规则改变、或无法确认时必须人工 PR，禁止直推；结果树不得放宽本轮判定，归 M4 | 不以冻结命令字符串或退出码 0 证明规则未变；运行判定和 E2E 未实现/未执行 |
| R-065；F5 | 按用户明确选择改为发布检查，含新增/修改/删除/重命名两端；越界整次拒绝，不静默过滤，也不承诺共享容器内写入隔离 | 范围已确认；完整结果导出和发布检查尚未实现/未验收 |
| R-028/R-032/R-035/R-098/R-099：身份与批准来源 | 设计要求记录固定用户 ID、目录锚点、来源事件和冻结依据；对账 issue 作者不得充当批准人，缺可靠来源则暂停 | 单组授权与稳定身份接线仍未实现，旧 team/用户名逻辑未冒充迁移完成；与原生 CLI 可靠停止/恢复一起保持发布阻塞 |

测试基线为 HEAD `058d5c2ce87253897e1619b762f42cef9c3e71ee` 加本轮未提交工作树，非纯净提交制品。
未构建或部署运行镜像。以下是本轮受测源码/需求/设计的 SHA-256 前 16 位；完整摘要见临时证据。

| 文件（相对本 Module） | SHA-256 前 16 位 |
| --- | --- |
| `orchestrator/store.go` | `73495ee13ae409db` |
| `orchestrator/postgres.go` | `fb4827afe49cfdd9` |
| `orchestrator/reconcile.go` | `8f5f6d53331f3b97` |
| `orchestrator/forgejo.go` | `f09c637a64966228` |
| `orchestrator/forgejo_issues.go` | `4c0769202d9754c6` |
| `orchestrator/queue.go` | `0e8e74f0308ce247` |
| `orchestrator/reliability_test.go` | `19005c92aec33731` |
| `orchestrator/queue_test.go` | `503d60e772d732d8` |
| `orchestrator/forgejo_test.go` | `05775d9eea107fca` |
| `orchestrator/postgres_test.go` | `ce3e5486d6990a75` |
| `dev-docs/requirements/ai-agent.md` | `a20f2334308eb7bb` |
| `docs/architecture/orchestration-design.md` | `39187484c7c055b3` |

检查结果：

- `go test ./modules/ai_agent/...` 通过，hook/orchestrator 两包；首次在默认沙箱中因本地 HTTP 测试无法监听回环地址失败，允许本地监听后通过。
- 新增 outbox/依赖/分页场景的 `go test -race` 通过，`go vet ./modules/ai_agent/...` 通过。
- 显式清除 `AI_AGENT_TEST_DSN` / `AI_AGENT_TEST_FORGEJO_URL`，真实数据库/Forgejo 用例按既有条件跳过；未执行 Samba、Forgejo 16.0.5、Incus 或真实 CLI 验收。
- 本 Module 98 项有效需求全部有且只有一个里程碑归属，E2E 记录一致，另有 2 项废弃；新增 R-100 归 M4。需求/计划索引已重新生成，`docs:check-requirement-status`、`docs:check-plan-status`、`docs:check-status` 和 `gen-module-docs --check` 通过。
- 全仓库 `docs:check-requirements` **失败**：`mail-webmail-poc` 的 R-003—R-009 缺 E2E 记录，R-010 的审阅判据却出现在 E2E 表。此主题已有并行改动，本轮不改写其需求/计划。
- 上一门禁在覆盖检查失败后未执行生成器，因此单独补跑 `gen-test-case-docs --check`，仍**失败**：`LLNG-READY-T-001` 实现摘要过期，以及 LLNG 恢复和邮件 PoC 脚本引用未登记测试 ID。均不属于 ai_agent，未刷新摘要或删除引用掩盖失败。
- `docs:build` 成功构建 v0.1.1；仅有 bundle 大小提示。9 份改动 Markdown 的 150 个本地相对链接与本轮增量 whitespace 检查通过。
- 本轮增量共 19 个 Module 文件（9 个文档、10 个 Go 源码/测试），范围外工作树改动保留；完整增量见临时目录 `incremental.diff`。

原始快照、测试日志与完整摘要在本机 `/private/tmp/ai-agent-hardening-20261023-rm_mwzaa/`。
该位置是可清理的本地临时证据，**不是共享持久归档**；日志不进入跟踪文件。项目连接工具 `open_workspace`
返回内部错误，本轮使用本地文件与命令完成，没有伪造连接状态。未提交 Git 或改变部署。

下一动作：先在隔离 PostgreSQL/固定 Forgejo 验证组件迁移、认领和分页，再按 M3 接通单组资格及稳定身份/批准来源；
M4 依照既有 Provider 前置条件验证一个 CLI 的任务级停止、结果保存与发布，保留其余里程碑和未定稿部分的原范围。


## 33. 2026-10-23：隔离依赖实测与评论读取纠正（组件通过，整体验收未完成）

用户本轮明确指定 `finance.hlong.wang` 的专用隔离环境。使用独立 workspace
`/home/whl/anas-ai-agent-test-20261023-8cxreowh`、Compose project `agentrel8cx`、
Docker/containerd socket 与数据目录，以及网络命名空间 `anas-ai-test-1023-8cx`；
两个 daemon 均核对属于该命名空间。容器仅绑定测试目录，监听命名空间内回环地址 19180/19181，
未部署 ai_agent 业务服务。复用现有工具与 pgx 依赖，无新增运行服务或依赖。

### 33.1 实测推翻的旧判断

首次真实 Forgejo 调用暴露测试对版本串的比较错误：实际为 `16.0.5+gitea-1.22.0`，已按主版本部分
核对固定 16.0.5。随后评论读取在第二页失败：同一 issue 返回相同评论，触发“无进展”错误。
核对固定 tag 的 `ListIssueComments` 源码和实例 OpenAPI，确认单 issue 评论接口只提供 since/before，
不接受 page/limit；仓库级评论与 timeline 才分页。**此前研究、§30/§32 及评审中的“评论只读一页”判断错误**，
由错误 HTTP stub 支持的翻页循环反而造成真实读取失败，现已撤回。

当前 `Comments` 一次读取完整响应，失败返回 nil，不把已解析的部分评论交给调用方；保留客户端 4 MiB 上限，
超限截断或损坏响应拒绝。新增本地完整响应/截断回归，并用真实 105 条评论验证。
issue 列表的分页缺陷成立，修复继续保留；不能将本次纠正推广为所有 Forgejo 列表都不分页。
README、双语技术文档、互操作规则、设计、研究及需求说明同步纠正，需求矩阵判据与 ID 未删减。

### 33.2 环境、基线与结果

本轮开始 HEAD `a9242c2acef71e14a1a3097c3fb59bf5fc1a9d59` 加未提交工作树，不是纯净 commit 制品。
Linux/amd64 测试二进制从本地工作树交叉编译后运行。Forgejo 使用 SQLite 保存自己的 fixture 数据；
编排器组件使用独立 PostgreSQL，不能由此推断 Forgejo 自身的 PostgreSQL 集成通过。

| 依赖/制品 | 实际基线 |
| --- | --- |
| Forgejo | `16.0.5+gitea-1.22.0`；`codeberg.org/forgejo/forgejo:16.0.5-rootless`；digest `sha256:5effb7305584aca479b29fde6f9631a6dbe86ae798ae02eeea33a3666f0c0bf8` |
| Forgejo 分页条件 | 生效配置 `MAX_RESPONSE_ITEMS=17`；客户端 issue limit=50，仍完整读到 105 项，覆盖服务器返回短页的情况 |
| PostgreSQL | 实际 `16.13`；专用测试缓存的 `postgres:16-alpine` 镜像仅导出镜像字节再载入本轮 daemon；image ID `sha256:93d55776e04376e19adb2733e3ccebb4392ee7dd86d8ff238503b30fe719c84f`，未使用其他部署数据 |
| 当前 PostgreSQL Module | `18.4.0-r5` 未验证：GHCR 镜像及上游 18.4 拉取均遇到 TLS 超时；16.13 只记兼容性结果，不替代当前版本验收 |
| 首轮二进制 | SHA-256 `778afc957d14d7366fe2ae5711e42e41e2067bf02cd46bd26ec96a7a6a63d323`；数据库迁移测试通过，Forgejo 版本断言失败 |
| 修正后二进制 | SHA-256 `6fc0b68c013c9a6aabe8fedf7be0bf157934f64f841625be31923adfbc46a1e8`；真实 Forgejo 综合组件测试通过；迁移测试函数未改变 |

| 需求 / 检查 | 本轮结果 | 验收限制 |
| --- | --- | --- |
| R-003/R-012/R-044：旧表迁移与 outbox | `TestPostgresOutboxMigrationAndRecovery` **通过**：缺 retryable 的旧表迁移两次；历史未完成保持未知、已完成不重放；明确失败可重试；并发只认领一名写者 | PostgreSQL 16.13 真实 SQL；不是当前 Module 18.4 镜像验收 |
| R-003/R-044：重新连接后状态 | **通过**：关闭连接池后重开，明确失败仍可重试，旧未完成/未知仍禁止重放 | 同一测试进程内重开连接；未重启数据库、容器、业务 daemon 或宿主 |
| R-013：issue 扫描 | `TestForgejoReliabilityAgainstLiveDependencies` **通过**：105 个真实 issue 全部读取；PostgreSQL inbox 首次 sweep 新增 105、第二次新增 0 | 对账仍只保存元数据；不是原子多页快照，也未接持久业务消费 |
| R-054/R-093：完整评论输入 | **通过读取组件**：105 条真实评论全部返回且内容/ID 一致；错误翻页假设已纠正 | 正常消息快照、消费游标及丢失 CLI session 后恢复未实现/未执行，需求整体未通过 |
| R-044：远端成功但响应丢失 | **通过组件**：真实 Forgejo 已创建评论后丢弃响应；关闭/重开 PostgreSQL 连接池，同键再次调用返回 ErrWriteUnresolved；最终只有一条对应评论 | 只证明未知状态不盲目重发；未知结果自动查证与业务恢复未接通 |
| R-032/R-035/R-098/R-099：单组授权与身份 | **未执行** | 本轮没有目录组/成员变更、LDAPS 接线或批准来源实现；不能继承旧 team 组件通过结果 |
| R-037/R-040/R-043/R-065/R-071/R-100：CLI、停止与发布 | **未执行** | 不将协作 API/数据库组件结果当作任务执行、发布边界或恢复验收 |

最终受测源码 SHA-256 前 16 位（相对本 Module）：

| 文件 | SHA-256 前 16 位 |
| --- | --- |
| `orchestrator/forgejo_issues.go` | `87815454ad64c05a` |
| `orchestrator/reliability_test.go` | `7528e670eb181dee` |
| `orchestrator/reliability_live_test.go` | `5ff058773e13b6cf` |
| `orchestrator/postgres.go` | `fb4827afe49cfdd9` |
| `orchestrator/reconcile.go` | `8f5f6d53331f3b97` |

### 33.3 门禁、证据与清理

- 修正后的 `go test ./modules/ai_agent/...`、读取相关 `go test -race` 与 `go vet ./modules/ai_agent/...` 通过。
  常规本地测试不加载真实环境凭据；真实依赖结果以上述独立 opt-in 执行日志为准。
- 需求/计划索引已重新生成；`docs:check-requirement-status`、`docs:check-plan-status`、`docs:check-status`
  与 `gen-module-docs --check` 通过。本 Module 98 项有效需求归属及 E2E 记录一致，另有 2 项废弃。
- 全仓库 `docs:check-requirements` **失败**：邮件 PoC 的 R-003—R-009 缺 E2E 记录、R-010 审阅项却列入 E2E。
  单独执行的 `gen-test-case-docs --check` **失败**：LLNG-READY-T-001 的实现文件归属、T-001/T-002/T-005/T-006
  摘要及 PORTAL-T-001 摘要未同步。均为范围外并行改动，未修改其声明来掩盖失败。
- `docs:build` 成功构建 v0.1.1，仅有 bundle 大小提示；相关 Go 文件 gofmt、增量 whitespace 与本地链接检查通过。
  本轮 Module 增量为 11 份文档和 3 份源码/测试，另同步两个站点入口说明，完整增量与摘要保存在临时证据中。
- 测试用例自行删除了随机仓库与独立 schema；结束核对 fixture 用户仓库数和测试 schema 数均为 0。
  按 Compose project/工作目录/label 核对后删除两个测试容器，停止专用 Docker/containerd，删除网络命名空间、
  veth、数据及凭据。停止后遗留的本轮 `netns/default` 挂载已单独卸载，最终无本轮挂载残留；未执行全局 prune。

原始日志、失败迭代、官方固定源码/OpenAPI、镜像摘要、源码摘要与测试二进制保存在本机
`/private/tmp/ai-agent-live-20261023-8cxreowh/`（受限目录）；该位置可清理，**不是共享持久归档**。
关键日志为 `live-tests.log`、`forgejo-live-final.log`（错误翻页失败）、`forgejo-live-corrected.log`（修正后通过）、
`fixture-verification-final.log`、`cleanup-final.log`。服务端只保留不含测试凭据的脚本和摘要；未提交 Git。
项目连接工具 `open_workspace` 仍返回内部错误，本轮使用本地命令与明确授权的 SSH 完成。

下一动作：补跑当前 PostgreSQL 18.4 的迁移与重连检查；按 M3 接通单组资格及可信的稳定身份/批准来源，
再按 M4 既有 Provider 前置条件验证 CLI 停止、保存与发布。全部未执行判据与原范围保留，计划不归档。


## 34. 单组权限组件迁移（2026-10-23）

### 34.1 范围与实现

沿用用户已确认的 `CAP_ai_agent_use`、稳定目录身份与移组撤权设计。本轮规则复杂度低，接入复杂度中等：
复用现有 Forgejo API、只读 LDAP 和数据库审计，没有新增服务、成员同步表或依赖；`go-ldap/v3` 已在根模块中存在。
完整编排仍为高复杂度，范围未扩大，M4 的 Provider 前置条件及未实现判据保持。

- Hook 仅声明 `ai_agent_use`；保留其他 Module 声明。删除运行时组生成接口，不修改 AD 组成员、不自动搬迁旧名单。
- 策略只接受有效目录成员及当前可访问仓库；read 成员可请求执行/终端，管理员不豁免；动作仍是工作类型，不是权限等级。
  每次查询目录与仓库，不使用授权缓存；删除 Grant/Override/Veto 代码及旧测试，新代码不读取旧授权表。
- `RequestForEvent` 使用原始 webhook sender 固定 ID，拒绝对账作者；仓库权限响应同时核对固定 ID、可信认证源、
  账号状态和 `login_name`。`Recheck` 必须带批准时冻结的身份；身份变化、目录/仓库查证失败或审计失败均不放行。
- LDAPS 组件验证 TLS 证书，按目录稳定标识唯一定位，检查停用/到期、直接/递归组和完整 SID 主组。
  复核发现 DN 在两次查询间可能被回收，已改为重新按稳定标识查询；主组检查后也重新核对账号与主组未变。
- 审计补固定用户 ID、认证源、目录标识、Agent、来源事件。旧审计身份保留未知，旧 grant/deny/override 表留存但不参与授权。

固定 Forgejo 16.0.5 官方 [用户转换源码](https://code.forgejo.org/forgejo/forgejo/src/tag/v16.0.5/services/convert/user.go)
确认管理员查询可返回 `source_id`/`login_name`；[OIDC 回调源码](https://code.forgejo.org/forgejo/forgejo/src/tag/v16.0.5/routers/web/auth/oauth.go)
确认自动建号保存认证源及 `gothUser.UserID`。这些是源码事实，**不证明当前 IAM 的 `sub` 一定是目录稳定标识**。
可信认证源 ID 的部署交付、OIDC anchor 对应、真实账号改名/重建仍未实测；未提供可信源就拒绝，没有用户名或人工映射回退。

### 34.2 需求结果与基线

开始 HEAD `a9242c2acef71e14a1a3097c3fb59bf5fc1a9d59` 加本轮开始前的大量未提交工作树。受测源文件摘要保存在本轮证据目录；未将并行工作纳入本轮修改。
Linux/amd64 最终测试二进制来自本轮工作树，SHA-256 `d731312c82982b6aaaff85084a4c322f5b6aad53550b1bc52ef7789c5a27bdaa`。

| 需求 / 检查 | 本轮结果 | 验收边界 |
| --- | --- | --- |
| R-030/R-032/R-098 | 单组声明、全角色/全部启用 Agent 的判定组件通过；组外管理员、私有不可见仓库、错误身份和查询失败拒绝 | 未验证真实 IAM + Forgejo + Samba；机器人仓库凭据隔离不是本轮结论，需求整体未通过 |
| R-034 | 成功和拒绝均记录固定主体及事件；审计失败不返回放行结果，单元通过 | 入口尚未调用策略，不是完整业务审计验收 |
| R-035 | `Recheck` 冻结身份及重新读取目录/仓库组件通过；移组、访问丢失、身份变化拒绝 | 开始、恢复、发布路径尚未接入，整体未通过 |
| R-036 | 策略不再接受个人 override 或从任务配置扩大使用权 | 实际业务参数消费未接，不能据此宣称完整判据通过 |
| R-099 | 新判定能够读到移组/停用；无过期授权缓存 | 目录事件、持久批准失效、队列/运行任务/终端停止、迟到发布竞态和重新入组仍未验证，整体未通过 |
| R-003/R-012/R-044、审计迁移 | PostgreSQL **18.4** 的 `TestPostgresStore`、`TestPostgresPolicyAuditMigration`、`TestPostgresOutboxMigrationAndRecovery` 全部通过，无跳过；旧审计保留、新身份字段持久化、重复迁移、并发认领和连接池重开通过 | 只证明组件 SQL 行为；未重启数据库/业务服务，未接未知结果自动查证和业务恢复，不是整个需求通过 |

受测源码摘要（SHA-256 前 16 位）：

| 文件（相对 Module） | 摘要 |
| --- | --- |
| `hook/main.go` | `4583b234f15c91e5` |
| `module.yml` | `ee192308d0f6c520` |
| `orchestrator/policy.go` | `b57cf2ec1731bcdc` |
| `orchestrator/permissions.go` | `6617b0ac58ce3627` |
| `orchestrator/directory.go` | `e00cfcca1d6b178f` |
| `orchestrator/directory_test.go` | `90f5613f65d6da42` |
| `orchestrator/postgres.go` | `e66c2c8bf6a21fdd` |
| `orchestrator/postgres_test.go` | `49ae1a0f03f9c2a2` |

真实测试使用用户明确指定的 `finance.hlong.wang` 专用隔离环境：namespace `anas-ai-test-1023-grg`、
独立 Docker/containerd、Compose project `agentpermgrg`、工作目录与 label 均在创建/清理前核对，
PostgreSQL 只监听命名空间内 `127.0.0.1:19183`，显式数据 bind mount，无匿名数据卷。
采用现有 `ghcr.io/anas-project/anas-postgres:18.4.0-r5` 镜像，image ID
`sha256:339c4dd98a38d35ef9ad4c9164231c9905c4cbd046287813fb8170f5f3ddd362`；仅从主 daemon 导出镜像字节到测试 daemon，
没有复用生产数据库或凭据。真实 `SHOW server_version` 为 `18.4`。

首轮新审计迁移与 outbox 测试通过，但通用存储测试还试图清理已取消的旧授权表而失败。
已改为复用独立临时 schema helper，不再删除数据库公共表；最终三项全部通过，临时 `agent_test_*` schema 数为 0。
首轮二进制 SHA-256 `340f53100af1362bda5830b6cddecb5da5e03ed01e7b6fd727b31916b9be6bf4` 和失败日志保留，未掩盖重试。

### 34.3 检查、证据与剩余工作

本地 `go test -race ./modules/ai_agent/...`、`go vet ./modules/ai_agent/...` 通过；身份分组目录及排序检查通过。
首次 Module YAML 检查发现本轮缩进错误，已修正后重验。普通本地测试未设置真实依赖凭据，不计作真实依赖通过。
全仓库内建 surface 检查发现范围外 `llng.background_logout_exceptions` 未同步，Module 文档检查同样被 LLNG 缺失参数说明阻塞。
需求覆盖、两项状态索引检查和文档状态检查通过，索引已重新生成。`docs:check-requirements` 首次通过；
最终重验时并行 LLNG 改动使 `LLNG-READY-T-005` 的 `implementation_digest` 再次过期，整项门禁失败。
该检查不属于 ai_agent，未更新其摘要来掩盖失败；此前邮件需求覆盖错误未复现。
`docs:build` 通过（仅 bundle 大小提示），双语 README/技术说明和架构当前状态已同步。

证据位于 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/ai-agent-permissions-20261023-grgeu8yu`，包含本轮起始副本、增量差异、测试日志、固定上游源码、源码摘要和隔离环境结果。
主要日志为 `ai-agent-permissions-pg-tests-initial.log`（首轮失败）、`ai-agent-permissions-pg-tests-final.log`（最终通过）、
`ai-agent-permissions-pg-cleanup-verified.log` 及 `ai-agent-permissions-race-final.log`；`verification-summary.json` 记录版本和制品摘要。
这是本机临时目录，**不是共享持久归档**；原始日志和二进制不提交 Git。服务端专用目录为
`/home/whl/anas-ai-agent-test-20261023-grgeu8yu`，仅承载本轮资源。

测试结束后删除本轮容器、专用 Docker/containerd、网络命名空间和 veth、数据及凭据；确认本轮资源无残留。
清理遇到专用 daemon 遗留的 `/run/anas-ai-test-1023-grg-docker/netns/default` 挂载，确认服务停止后单独卸载并复验。
主机 `TP_RULE` 的目标网段 RETURN 排除规则不是本轮脚本创建的规则，原样保留；本轮创建的 NAT/FORWARD 规则均已移除。
服务端仅保留无凭据脚本、制品和结果摘要；不做全局 prune。

剩余步骤按既有 M3 推进：先交付并真实核验可信认证源、OIDC anchor 和只读目录配置，再接持久事件消费及批准失效，
在已验证的执行/发布路径实施撤权处理。`main.go` 未消费业务事件、未调用策略；单组组件不能当作生产可用。
不缩减验收范围，不归档计划。

## 35. 2026-11-11：最小 `@` 回复闭环接线（候选实现，未验收）

依据 [2026-11-11 六主题复核](../../../../dev-docs/reviews/2026-11-11-six-topics-status-review.md) §3：停止扩写设计，先接通最小闭环。
复杂度低：复用 `Ingress`/inbox、`mentionedAccount`、`RequestForEvent`、`PolicyEngine`、`Conversation.Say`/outbox、
`Bootstrapper.Rotate`，新增一个文件 `orchestrator/consumer.go`，没有新服务、表、依赖或配置项。

### 35.1 实现

- `Consumer.Drain` 每 2 秒读取最多 50 条未处理事件，逐条处理后 `MarkProcessed`；失败事件保持未处理，下一轮重试，错误写日志。
- 只处理已验签 webhook 的 `issue_comment` / `created`、非 PR、正文显式 `@` 已启用 Agent 账号；
  `@agent-codex-staging` 不触发 `agent-codex`。其他事件、编辑、对账合成事件直接标记已处理，不判定、不写入。
- `RequestForEvent` + `PolicyEngine.Decide(ActionReply)` 判定并审计（含拒绝）。拒绝时回复原因，不调用模型。
- 允许时调用 `Responder.Reply`。部署使用 `UnavailableResponder`，返回 `ErrModelUnavailable`，回复如实说明“已授权但未生成回答”；
  其他模型失败回复通用失败说明并标记处理，避免无界重复调用。
- 回复经 `Conversation.Say`：outbox 键 `reply:<投递 ID>`，附 run marker；结果未知的写入保持 `ErrWriteUnresolved`，事件不标记处理、不重发。
  Agent 自己的评论由 ingress 按 sender 与 run marker 丢弃。
- `TokenHolder` 接收 `TokenSink` 的 token，仅存内存；启动 `Reconcile` 后对没有内存 token 的启用身份执行一次 `Rotate`，
  保持一个有效凭据（每次重启轮换一次是已知代价）。
- 部署 `PolicyEngine` 不注入 `PermissionReader`/`MembershipReader`：可信认证源 ID 与只读 LDAPS 绑定尚无交付路径，
  因此生产中每次 `@` 都会被拒绝（“identity checks are unavailable”）并审计。这是明确的未实现边界，不是放行。
- Hook 单组 `ai_agent_use` 与测试已在工作树中（§34），本轮复核一致，无需再改代码。

### 35.2 检查与结果

| 需求 / 检查 | 本轮结果 | 验收边界 |
| --- | --- | --- |
| R-011/R-068 | `TestConsumerIgnoresEventsThatDoNotMentionAnAgent`：非 `@`、相似账号、编辑、`issues` 事件、PR 评论、对账事件不回复、不判定 | 假 Forgejo，单元 |
| R-032/R-034 | `TestConsumerRepliesOnceToAuthorizedMention`、`TestConsumerRefusesNonMemberWithoutCallingModel`、`TestConsumerRefusesWhenIdentityChecksAreNotConfigured`：允许/拒绝均审计，拒绝不调用模型 | 读取器为替身；真实 IAM/Samba/Forgejo 未验 |
| R-014/R-044 | 重复 Drain 只一条回复；Agent 自身回复被 ingress 丢弃；`TestConsumerKeepsEventPendingWhenReplyOutcomeIsUnknown` 未知结果不重发 | 单元；未做真实丢响应 |
| R-003/R-007 | `TestTokenHolderRecoversCredentialsAfterRestart`：重启后轮换一次、仅一个有效 token、再次恢复不再轮换 | 假管理端；容器重启未验 |
| 模型边界 | `TestConsumerReportsUnavailableModelInsteadOfAnswering`：回复声明未生成回答 | 真实模型调用未实现 |

本地 `go build`、`go vet`、`go test -race ./modules/ai_agent/...` 通过。未部署服务、未连接真实 Forgejo/PostgreSQL、
未做任何远程主机操作；本节不勾选任何需求整体通过，不改变 M1/M2/M3 的重新打开状态。
剩余：交付可信认证源与 LDAPS 配置并注入读取器；compute 通道就绪后实现真实 `Responder`；接入 `TurnQueue`/状态评论后复验 R-019/R-021。

### 35.3 2026-11-12：只读目录配置接入（候选实现，未验收）

- `module.yml` 增加 `samba_dc` 依赖及其 LDAPS URL、共享只读 bind、用户/组/Cap DN、锚点属性的 consumes；
  Compose 以 `AI_AGENT_LDAP_*` 传入，未复制密码到本 Module 自有变量。使用组 DN 由服务固定拼为 `CN=CAP_ai_agent_use,<Cap DN>`，
  证书用已挂载的内部 CA 校验（假设 Samba LDAPS 证书由内部 CA 签发，未实测）。
- `IdentityReaders`：未配置的读取器保持 nil（判定拒绝，启动日志说明缺项）；配置存在但无效（CA 缺失/无证书、非 ldaps、组名不符、无 bind 凭据）则启动失败。
  bind 密码加入脱敏。
- `AI_AGENT_FORGEJO_AUTH_SOURCE_ID` 只做读取与校验，部署值为空：forgejo 的 OIDC 源 ID 由其容器内 `forgejo admin auth list` 得到，
  ai_agent 无法自行可靠获得。（§35.4 已删除该配置，改为信任外部认证源。）
- 测试：`TestIdentityReadersFollowDeliveredConfiguration`、`TestLoadConfigReadsDirectoryAndTrustedSource`（§35.4 改名为 `TestLoadConfigReadsDirectory`）通过；
  `go build`/`go vet`/`go test -race ./modules/ai_agent/...` 通过。`internal/runner` 在 macOS 上有若干因
  “managed temporary storage requires a local Linux filesystem”失败的用例，与本改动无关，未在 Linux 复跑。
- `scripts/ci/module-revisions.sh --base HEAD` 计算 ai_agent 应为 `0.1.0-r4`（上下文已变，含此前未提交改动），
  未执行 `--write`（会改其他 Module 文件），提交前需处理。
- 未连接真实 Samba DC，R-032 查询语义、递归/主组与证书链仍待真实验证。

### 35.4 2026-11-13：Forgejo 身份读取改为信任外部认证源（候选实现，未验收）

- 背景：可信 OIDC 认证源 ID 由 Forgejo 启动后在 `after_start` 中分配，runner 不把 `after_start` 的输出传给下游 Module，
  也没有跨 Module 读取数据目录的先例，交付该 ID 需要新机制。
- 用户确认：ANAS 全自动配置、管理员通常不改 Forgejo 配置，因此 `forgejoPermissions` 改为接受任一外部认证源
  （`source_id > 0`），删除 `AI_AGENT_FORGEJO_AUTH_SOURCE_ID` 配置及 Compose 变量。本地账号（Forgejo 管理员、
  Agent 账号，`source_id = 0`）仍拒绝；固定 ID、`active`、`prohibit_login`、anchor 格式核对不变。
  审计仍记录实际 `auth_source_id`。
- 承认的风险：手动添加第二个外部认证源后，该源用户的 `login_name` 也会被当作目录标识，系统不会察觉。
  精确源 ID 本身也防不住持有 Forgejo 管理员凭据者（管理 API 可创建任意 `source_id`/`login_name` 的用户）。
- R-032 文本只要求“可靠映射稳定目录身份”，未规定核对具体源 ID，需求不改。
- `IdentityReaders` 现在总是构建 Forgejo 读取器；只在缺 LDAPS 绑定时目录读取器为 nil 并拒绝。
- 测试：`TestForgejoPermissionReaderChecksIdentityInPermissionResponse` 增加“其他外部源接受”“Agent 本地账号拒绝”，
  `TestIdentityReadersFollowDeliveredConfiguration`、`TestLoadConfigReadsDirectory` 更新；
  `go build`/`go vet`/`go test -race ./modules/ai_agent/...` 通过。未连接真实 Forgejo/IAM/Samba。

## 36. 2026-11-22：配置漂移清理（候选实现，未验收）

依据[发布标准审计](../reviews/2026-11-22-ai-agent-release-readiness.md) F-3/F-4/F-6，只改配置与文档，不实现执行面。

- 删除 `workspace_scope`（manifest、Compose、`config.go`、presentation、文档）：`repo|job` 与 R-037 每 Agent 一个容器冲突；
  归属实现前不设替代项。已显式设置该参数的部署配置会在校验时报“无此参数”，需删掉该行；Module 默认关闭且为 `developing`。
- compute 租约出网由 `internet` + `module_access` 改为 `modules_only`：默认只经 Traefik 访问 ANAS Module（R-042 默认拒绝）。
  compute Contract 没有按主机名放行的能力，`egress_allowlist` 仍只被解析、未生效，说明已如实改写；
  模型 API 等外部目的地如何放行（控制面代理或扩展 Contract）待设计确认，执行面实现前不影响现有功能。
- 修订号 `0.1.0-r3` → `0.1.0-r4`（`module.yml`、`localization.yml`、Compose 镜像 tag），与 `module-revisions.sh --base HEAD` 计算一致。
- 未处理：预算/墙钟仍只解析未生效（F-3 其余部分）；Forgejo 验收基线 16.0.5 与现行 `forgejo` 17.0.1 不一致，待用户确认（F-5）。
- 检查：`go vet`、`go test -race`（orchestrator）、hook 测试、`gen-module-docs --check`、`internal/computenet`/`configschema` 测试通过；
  `internal/runner` 中 `TestBuiltinParametersHaveCompletePresentation` 因 `mail.native_inbound` 缺展示失败，属工作树中邮件模块的在途改动，与本节无关。
  重新生成的 `builtin-inventory.golden.json` 同时带入工作树中 gopeed/mail 的在途参数。未部署、未连接真实依赖。

## 37. 2026-11-22：Forgejo 基线改为 17.0.1 与管理端 token 迁移（候选实现，未验收）

用户确认将设计/验收基线由 16.0.5 改为与 `forgejo` Module 一致的 17.0.1（审计 F-5）。

- 源码依据见[兼容性研究](../../docs/research/forgejo-api-compatibility.md)末节：17.0.1 管理端 token 路由只要求已登录站点管理员，
  口令认证可用；发放时仓库可见性按管理员判定。
- `forgejo.go` 的 token 列表/发放/吊销改为 `/api/v1/admin/users/{u}/tokens[/{id}]`，删除 `Sudo` 头；继续使用 Hook 发放的
  管理员口令，不新增管理员 API token 及其轮换。改用独立管理员 token 是可选改进，需另行确认。
- 需求 §4.2/§13.2/§15、设计 §2/§4.2/§11、互操作规则、README 与技术文档的当前基线改为 17.0.1；16.0.5、15.0.7 的实测记录保留为历史。
- 检查：`go vet`、orchestrator `go test -race`、hook 测试通过；`TestCreateTokenSendsScopesAndRepositories`、
  `TestTokenListAndDeleteUseTheAdminPath` 断言新路径且无 `Sudo`。本机 Docker 未运行，未对真实 17.0.1 运行
  `TestForgejoAdminAgainstLiveInstance` 等 opt-in 测试；R-005—R-008 的真实验收仍未完成。

### 37.1 nans 隔离实测（组件通过，整体验收未完成）

用户指定 `nan@nans.lan` 隔离测试。独立目录 `~/aiagent-live-20261122`（0700）、Compose project/网络 `aiagentlive1122`，
端口只绑 127.0.0.1:19280/19281；未触碰该主机的 windy 工作区（测试时无运行容器）。基线：`79ec664f` 加未提交工作树。

| 依赖/制品 | 实际基线 |
| --- | --- |
| Forgejo | `17.0.1+gitea-1.22.0`，`codeberg.org/forgejo/forgejo:17.0.1-rootless@sha256:5ef02fbcf22beef56b8c844952ffad58cfe177b6f98e46e6abb5df90b88dc8d3`，SQLite，`MAX_RESPONSE_ITEMS=17` |
| PostgreSQL | `18.4`，`postgres:18.4-alpine@sha256:9a8afca54e7861fd90fab5fdf4c42477a6b1cb7d293595148e674e0a3181de15`（与当前 Module 18.4 同版本，非 ANAS 镜像） |
| 测试二进制 | 首轮 `601506e6…bdea`；修正后 `840c5115b8308264fec142f8bea2ab2ba38ba641cdb25fb3ce8ec288f7ffb03d`（linux/amd64，本地工作树交叉编译） |

首轮 `TestForgejoAdminAgainstLiveInstance` 失败：仓库限定 token 能在越界仓库开 issue。手工对照管理端发放与旧 `Sudo` 发放，
两者结果相同（公开越界仓库开 issue 201、读内容 200；私有越界仓库 404/403），并读固定 tag
[`specific_repos_reducer.go`](https://code.forgejo.org/forgejo/forgejo/src/tag/v17.0.1/services/authz/specific_repos_reducer.go)
（`e5d8d1d9…dd4c`）：未列出的公开仓库降为只读，私有仓库无访问。只读足以开 issue，故失败来自测试假设，不是迁移回归。
测试改为要求越界夹具为私有仓库并说明原因；夹具把 `repo-out` 改为私有、合并生成的模板 PR 后重跑。

| 需求 / 检查 | 结果 | 验收限制 |
| --- | --- | --- |
| R-005/R-007/R-009/R-011—R-014：`TestM1AgainstLiveDependencies` | 通过：建号、发 token、轮换、webhook 登记、重复投递与对账去重、自身事件过滤 | 组件级；未部署 ai_agent 服务或容器重启 |
| R-006/R-008：`TestForgejoAdminAgainstLiveInstance` | 通过：管理端路径发放/列出/吊销，仓库限定对私有越界仓库生效 | 公开越界仓库保留只读与 issue 写入（上游语义）；最小 admin 权限与禁交互登录未单测 |
| R-015/R-016：`TestFormRenderingAgainstLiveForgejo` | 通过：17.0.1 服务端渲染格式与解析一致 | 需先合并模板 PR |
| M2/M5 组件：`TestM2AgainstLiveForgejo`、`TestSchedulingAgainstLiveForgejo` | 通过 | 未接自动分发与执行链路 |
| R-003/R-044：`TestPostgresStore`、`TestPostgresPolicyAuditMigration`、`TestPostgresOutboxMigrationAndRecovery` | 通过（PostgreSQL 18.4） | 连接池重开，不是数据库/容器重启 |
| R-013/R-044/R-093：`TestForgejoReliabilityAgainstLiveDependencies` | 通过：105 issue/105 评论完整读取、重复扫描去重、丢响应只写一次 | 同 §33 限制 |

清理：`docker compose down -v` 删除两个容器、网络与卷，删除测试目录；核对无残留容器/网络/目录。两个拉取的镜像保留，未 prune。
日志保存在本机临时目录 `…/scratchpad/live1122/`（`live-tests.log` 首轮失败、`live-tests-2.log` 通过），不是共享持久归档；日志无 token 值。

## 38. 2026-11-22：单组授权身份链隔离实测与缺陷修复（组件通过，整体验收未完成）

用户要求提交后继续测试。本轮在 `nan@nans.lan` 搭建只含内部网络（`internal: true`）的 Compose project `aiagentid1122`：
Samba AD DC（ANAS Ubuntu 镜像 `anas-mirror-ubuntu:resolute-678c6550cc43` 加发行版 Samba `4.23.6+dfsg-1ubuntu2.2`，与 samba_dc Module
版本一致，用仓库 `install-identity-schema.sh` 安装 `anasIdentityAnchor`，锚点按 anchor worker 规则写 objectGUID）与 Forgejo
`17.0.1+gitea-1.22.0`（同 §37.1 镜像摘要，SQLite，一个 LDAP 外部认证源，ID 1）。测试二进制在同网络容器内运行，以真实主机名
`dc1.test.lan` 校验 Samba 自动签发证书。目录按 ANAS 布局：`OU=People`、`OU=Groups`、`OU=Cap,OU=Groups`。
不是 ANAS samba_dc 镜像，也未经 IAM OIDC；Forgejo 用户由管理 API 以 `source_id`/`login_name` 建立，模拟 OIDC 绑定形态。

**缺陷（已修复）**：首轮全部拒绝。实测 17.0.1 的 `/repos/{o}/{r}/collaborators/{u}/permission` 内嵌用户不返回 `source_id`、
`login_name`、`active`（为 0/空/false），而管理员读 `/users/{u}` 返回正确值。§35.4 的 `forgejoPermissions.Access` 只读权限响应，
因此真实部署中每个人都会被拒绝；此前只有 stub 测试。修复：先以管理员读 `/users/{login}` 核对固定 ID 与绑定，再读仓库权限并要求
响应内同一固定 ID，登录名在两次读取间被重用即拒绝。单元测试改为真实响应形状，新增“两次读取间改名”用例。

新增 opt-in `TestIdentityChainAgainstLiveDirectory`（`identity_live_test.go`），经 `PolicyEngine.Decide` 走完整判定与审计：

| 需求 / 场景 | 结果 |
| --- | --- |
| R-032：直接成员、嵌套组成员、仅主组成员（无 `member`/`memberOf` 链接） | 允许，principal 为外部认证源与目录锚点 |
| R-032：非成员；Forgejo 本地管理员账号 | 拒绝 |
| R-098：组成员但对私有仓库无访问 | 拒绝（“you cannot access this repository”） |
| R-099：运行中移出组、停用账号 | 下一次判定即拒绝（无缓存）；恢复后不涉及旧批准 |
| R-032：同名删除重建后旧固定 ID | 拒绝 |
| R-032：目录证书不受信、只读绑定口令错误 | 拒绝，不回退旧结果 |
| R-034：审计 | 14 次判定全部写入审计，8 次拒绝 |

首轮二进制 `869e70d0…a2cc9`（全部拒绝，暴露缺陷）；修复后 `79420211…b49b16b`（仅本测试一处断言写错原因文字）；最终
`dd5fa5d55a058f0faca16da2ebcb308f1d109efcc0e822ba719d4a15d72ca37f` 通过。本地 `go vet`、`go test -race` 通过。

未覆盖：ANAS samba_dc 镜像与 anchor worker、IAM OIDC 的 `sub` 映射、目录事件订阅与在途任务撤权、`@` 回复的 webhook 到评论全链路。
清理：`docker compose down -v`，删除测试目录与本地构建的 Samba 镜像，核对无残留容器/网络/目录。日志在本机临时目录
`…/scratchpad/live1122/identity-live*.log`，不含口令，不是共享持久归档。

提交 `5567a46b` 因整理文件末尾空行的脚本先以写模式打开文件，误把本计划清空后提交；随后由 `39bbf76e` 版本恢复并补回 §38、§39。

## 39. 2026-11-22：`@` 回复全链路隔离实测与 webhook 缺陷修复（组件通过，整体验收未完成）

用户要求继续隔离测试。`nan@nans.lan` 内部网络 Compose project `aiagente2e1122`：Forgejo 17.0.1（HTTPS，测试 CA 签发
`forgejo.test.lan` 证书）、Samba AD DC 4.23.6（同 §38 夹具）、PostgreSQL 18.4，以及**真实编排器服务二进制**（容器内以
UID 65532 运行）。二进制分别由 `5567a46b` 与“`5567a46b` 加本节修复”的干净 worktree 交叉编译
（`416587bc…dba55`、`dcb86e4ab992d70d327630e369285e982aaf2efc0755d0ccf17f3832ebff7328`），避开工作树中其他任务的
`internal/computeclient` 改动。compute 租约只填满足启动校验的占位值（本链路不调用 compute），模型回复端仍是 `UnavailableResponder`。
专用 Forgejo 站点管理员 `anas_ai_agent`；人员用户以 LDAP 外部认证源与 objectGUID 锚点建立，token 由管理端接口发放。

**缺陷（已修复）**：首轮服务启动后建号、发 token、登记 webhook 均“成功”，但评论没有任何投递，只有对账（不回复）看到变化。
固定 tag [`utils/hook.go`](https://code.forgejo.org/forgejo/forgejo/src/tag/v17.0.1/routers/api/v1/utils/hook.go) 的 `addHook`
只在 `config.is_system_webhook` 为真时建系统 webhook，否则 `/admin/hooks` 建的是默认 webhook 模板（只复制给之后新建的仓库）；
`ListHooks` 只列系统 webhook。客户端从未传该字段，所以生产部署对已有仓库**永远收不到 webhook**；要求 §15 中 15.0.7 的
“列表恒空”结论是同一误读。修复：创建时带 `is_system_webhook: "true"`；`EnsureWebhook` 以系统 hook 列表判存在，记录的 id
不在列表即删除并重建。假 Forgejo 改为如实只列系统 hook；新增 `TestCreateSystemHookRequestsASystemWebhook`、
`TestRecordedDefaultHookIsReplacedBySystemHook`、`TestWebhookSweepsAreIdempotent`。另把对账日志由“webhook 未投递”改为“记录新的 issue 更新提示”：
它按 `(issue, updated_at)` 记录，与投递无关，原措辞误导。

| 需求 / 检查 | 结果 |
| --- | --- |
| 升级路径 | 修复版在同一数据库启动：删除旧默认 hook（id 1，再查 404），登记系统 hook（id 2） |
| R-011/R-032/R-034：成员 `@agent-codex` | webhook 验签入库 → 判定允许 → `agent-codex` 回复“已授权但模型未接通”，带 run marker |
| R-032：非成员 | 回复“需要 `CAP_ai_agent_use` 有效账号”，未调用模型 |
| R-068：无提及、`@agent-codex-staging` | 不回复 |
| R-014：Agent 自身回复 | ingress 按 sender 丢弃两次投递，无自触发 |
| R-012/R-044：对账一轮、服务重启后 | Agent 回复数保持 2，无重复 |
| R-099：运行中把 alice 移出组后再 `@` | 立即回复拒绝 |
| R-034：审计 | allowed/denied 均记录主体、外部认证源 ID 1 与依据；全部 inbox 事件已处理 |

修复前的两条评论从未投递，保持无回复（对账提示不回复是既定设计）。每次服务重启轮换一次 Agent token（§35 已知代价）。
未覆盖：ANAS 整套部署（Traefik、Hook 生成的配置、samba_dc 镜像与 anchor worker、IAM OIDC）、真实模型、`TurnQueue`/状态评论、
Forgejo 重投语义。清理：`docker compose down -v`、删除目录与本地 Samba 镜像，核对无残留。服务完整日志 `…/scratchpad/live1122/e2e-agent-final.log`
（无口令/token），不是共享持久归档。
