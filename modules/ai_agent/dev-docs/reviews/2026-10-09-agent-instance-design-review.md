# AI Agent 实例模型与编排设计复核

> 状态：**2026-10-09 工作树评审快照**。这是设计与当前调用路径审查，不是功能验收报告。

本次用户明确要求：一种 Agent CLI 加一个模型账号组成一个可控制 Agent，如 `codex(xx@gmail.com)`、
`pi(test.api)`，且允许配置多个同 CLI 实例。该定义已整理进[设计 §4、§5.5](../../docs/architecture/orchestration-design.md)、
[需求 R-079—R-086](../requirements/ai-agent.md)与[计划 M10](../plans/ai-agent.md)。当前实现不满足此模型，
也未具备自动讨论到执行的服务闭环，**不能直接按旧文档进入完整验收**。

基线为 HEAD `aa1944a035c7f96f3afda4cfd1b904852e191b6f` 加当前未提交工作树；其他任务已有大量改动，
本轮只改文档。测试命令、源文件摘要、结果按需求 ID 的归属、阻塞和下一动作统一记在[计划 §13](../plans/ai-agent.md)，
不在此复制验收台账。没有访问真实 Forgejo/Incus 或用户的模型账号。

## 1. 已确认的模型与复杂度

| 对象 | 例子 | 负责什么 |
| --- | --- | --- |
| CLI 类型 | `codex` | 协议、版本、镜像与运行能力，允许复用 |
| 模型账号配置 | `openai-personal`，显示 `xx@gmail.com` | 服务商、组织/项目与凭据归属 |
| Agent 实例 | `codex-personal` | 指派、启停、授权、会话、任务和用量的稳定身份 |
| Forgejo 机器人账号 | `agent-codex-personal` | issue、PR、commit 和工时的操作归属 |

模型、思考强度和密钥轮换不改变 Agent 身份；显示名不作路由键。显式选择某实例后，认证失败不能自动
切换另一个账号。仅靠把显示名改为 `codex(email)`，无法满足账号隔离和独立控制。

这部分调整复杂度**中等**：拆开现有注册表的两类记录，仍复用一个控制面、数据库与 Secret Store。
整个系统复杂度**高**：外部协作、目录投影、模型认证、隔离执行、异步恢复和预算需共同成立。新增服务
或完整凭据同步框架不是本次必需。建议先完成实例身份和单 Agent 串行闭环，再扩展执行与圆桌；不删减
已确认需求。下列未决取舍在实现前需确认，本次未将建议写成已确认的产品行为。

## 2. 主要发现

### F1 · P1：当前注册表以 CLI 类型作唯一身份，无法配置同 CLI 多账号

**已观察到的实现差距。** [`registry.go`](../../orchestrator/registry.go) 的 `Runtime` 同时保存 `ID`、
`Account`、`CredentialID` 与 CLI 能力；`NewRegistry` 按内置 `runtime.ID` 索引，重复 ID 直接报错。
`bootstrap.go` 的 `scopes` 又把 `Runtime.ID` 写入身份；模板、标签、权限和答案解析都沿用这个 ID。
因此两次配置 `codex` 会被拒，改成 `codex-work` 又会因不在内置目录被拒。

修正方向：CLI 目录只描述能力；实例引用 CLI 与模型账号。`agent_id` 贯穿控制面和持久记录，Forgejo
账号单独命名。旧标签/能力组只能显式映射到指定实例，不能随新增账号自动放大授权。验收归 M10，
并联动原 R-005/R-015/R-018/R-032/R-052/R-054/R-059/R-070。

### F2 · P1：组件已存在不等于运行服务已接通，旧文档夸大可用状态

**已观察到的接线缺口。** [`main.go`](../../orchestrator/main.go) 的 `run` 只实例化 bootstrap、ingress、
reconciler；`sweepLoop` 只做身份/webhook 对账和事件扫描，没有读取 `PendingEvents` 的业务循环，
也没有构造 `Interaction`、`PolicyEngine`、`TurnQueue` 或模型 adapter。
`Bootstrapper.TokenSink` 未赋值，生成 token 的可用值也没有进入后续协作客户端。

README 原来称“会讨论、出文档、判权限、排队”，不能从当前服务调用路径推出。历史 live 测试直接调用
组件，不能替代 daemon 启动后的全链路。已修正文档并重开 M1/M2/M3/M5；M3 的 R-032 全链路不能因
Forgejo 投影属于另一个 Module 就从验收范围排除。运行代码本轮未修。

### F3 · P1：模型账号拆分后，Forgejo 凭据用途冲突仍未解决

**设计冲突与部分实现偏差。**

- [`bootstrap.go`](../../orchestrator/bootstrap.go) 的 `discussionScopes` 没有 `write:repository`，
  [`artifacts.go`](../../orchestrator/artifacts.go) 的文档发布却调用 contents 写接口；R-006 将仓库写
  限于执行阶段，与 R-024 的讨论/计划文档发布矛盾。
- [`permissions.go`](../../orchestrator/permissions.go) 的 `NewPermissionReader` 以管理员口令查询
  权限及 `Sudo` 读取他人的 team；R-008 的管理凭据允许用途未包含此项。
- R-039 允许执行实例持有作业凭据，R-077 却禁止写凭据进实例；必须明确后者指协作 API token 还是
  包括 git 推送。旧设计 §5.8 的“所有 Forgejo token 都不进实例”不能与 §5.6 同时成立。
- 用户级 SSH key 的范围来自 Forgejo 账号本身，不受 token 的 `repositories` 限制；同账号加入 A/B
  仓库后，不能将该 key 发给 A 实例并宣称只可访问 A。当前未接执行面，未观察到实际跨仓库泄漏。

推荐先列清协作回写、文档发布、授权查询、账号引导、作业推送五种用途。执行推送优先考虑限定单仓库的
HTTPS token；若要求所有写凭据留控制面，就需增加代码产物传输与发布路径。后者复杂度更高，不能
在文档整理中默认为已批准。已有需求保留，冲突作为阻塞列入计划。

### F4 · P1：共享实例的取消与多账号隔离边界未闭合

**设计债，执行代码尚不存在。** `workspace_scope=repo` 同仓库复用实例，允许多个 issue 并行；
R-043 却要求取消时销毁实例，会连带其他任务。旧图“每 Agent 一个常驻容器”又与按仓库切分不一致，
本轮已去掉这个互斥图示，没有暗中选定新的实例策略。

同目录树下不同子目录不足以防止同 UID 进程读取别的账号认证；讨论只读和执行凭据也要有实际权限
边界。另一个缺口是自定义工作分支：两 issue 可选同一分支，不能只锁直接提交的目标分支。

候选取舍：每作业独立实例（隔离与取消简单，启动与资源成本高），或共享实例配套独立进程/凭据权限、
按使用者计数回收（资源复用较好，失败清理复杂）。这项需先确认再实施，关联 R-037—R-039/R-043/R-049/R-083。

### F5 · P1：自身事件过滤仍会切断设计中的圆桌消息路径

**已观察到入口行为，完整圆桌未实现。** [`ingress.go`](../../orchestrator/ingress.go) 按注册表机器人
账号丢弃事件；设计却让主持通过 `@` 其他机器人发起下一轮。`RoundTable` 当前只管理上限，未找到
持久化的内部委派和回复分发调用链。同 CLI 两账号还必须按 `agent_id` 判断“自己”，不能按 runtime
过滤上下文。

需保留回写回声去重，同时定义主持委派的独立持久消息流，继承人类发起人的权限、预算和轮数。其恢复与
防重复行为属于高复杂度的未决部分，不在本轮新增框架。关联 R-014/R-022/R-053/R-063/R-082。

### F6 · P1：取消或未入队的前置任务会被现有队列当作满足依赖

**已复现的组件缺陷。** [`queue.go`](../../orchestrator/queue.go) 的 `blockedBy` 遇到不在队列里的
依赖直接继续；已知依赖处于 `JobCanceled` 时也不阻塞。临时 Go overlay 分别构造这两种情形，
`Runnable` 都放行了下游。仅有“前置在队列中的位置靠前”不能证明依赖完成。

旧设计还把执行失败关闭、PR 待审、合并和解除父 issue 阻塞混在一起。需定义依赖是等成功产物还是目标
分支合并；失败/取消和未知状态不能凭空证明已满足。这是现有 R-041/R-047/R-048 的歧义与失败路径，
本轮不静默改成新验收范围。探针证明的是当前组件行为，不是已发生的真实执行事故。

### F7 · P1：基线更新、事件订阅与恢复授权仍有缺口

**设计冲突和接线缺口。** 设计 `on:push` 表示基线变化后执行，R-028 又要求文档/commit 变化撤销批准；
实际 [`bootstrap.go`](../../orchestrator/bootstrap.go) 的 webhook 列表没有 `push`，`main.go` 也没有
把 `pull_request`/`action_run_*` 派发给等待作业。

[`reconcile.go`](../../orchestrator/reconcile.go) 的 `reconcilePayload` 用 issue 作者作 sender，只带
编号、状态和更新时间，不能恢复“谁在何时批准了哪个冻结版本”。不能把当前 `ai:approved` 标签或 issue
作者当作有效批准证据。需区分文档 SHA、代码基线和批准快照，并确定事件只唤醒还是进入重新规划；
关联 R-013/R-028/R-035/R-048，真实事件投递仍待验收。

### F8 · P1：outbox 失败后的再次调用会被当作已处理，缺少恢复路径

**已复现的组件缺陷。** [`reconcile.go`](../../orchestrator/reconcile.go) 的 `Outbox.Do` 先
`ReserveWrite` 再执行写入；失败时不完成记录，下次预留同一 key 返回 false，于是直接返回 `(false,nil)`。
[`postgres.go`](../../orchestrator/postgres.go) 使用 `ON CONFLICT DO NOTHING`，不区分 pending 与
completed；接口也没有 pending outbox 的恢复流程。

临时探针验证“第一次明确失败，第二次提供可成功回调”：回调总共只运行一次，记录保持未完成，重试无
错误地被跳过。旧测试 `TestOutboxDoesNotCompleteAFailedWrite` 只检查占位保留，没有测试下一次调用。
所以旧评审 F8 的风险在当前代码中的直接表现首先是**写入永久丢失/卡住**，不能照抄成“已经观察到重复写”。
远端成功但响应丢失仍需按业务标识查回；盲目释放 key 重试又会引入重复。这部分恢复设计需单独评审，
关联 R-003/R-012/R-013/R-044。

## 3. 官方 CLI 资料校核

本轮阅读 OpenAI Docs 的[认证文档](https://learn.chatgpt.com/docs/auth)、Claude Code 的
[认证文档](https://code.claude.com/docs/en/authentication)及 Pi 的
[上游 README](https://github.com/earendil-works/pi/tree/main/packages/coding-agent)。要点和接入边界
集中写在设计 §5.5.1，此处不重复。`registry.go` 当前的 Pi `http_sdk`、`pi-1`、无思考强度、不续接，
以及旧文档“三家均原生支持 MCP”不能作为实现依据。固定版本、认证模式、目录/系统凭据库隔离、
模型权限和续接能力都未在真实 CLI 镜像上验证；官方当前文档不能代替已固定版本的验收。

## 4. 对 2026-09-05 旧发现的逐项回看

| 旧项 | 当前结论 |
| --- | --- |
| F1 SSH 仓库范围 | 未解决；本次 F3，尚无真实执行泄漏证据 |
| F2 凭据矩阵缺项 | 未解决；权限读取已实现但与允许用途不一致，文档发布凭据仍缺 |
| F3 旧 compute ABI | 已修正文档：apply 交付租约，运行时消费者直连；真实执行仍未验收 |
| F4 共享实例取消 | 未解决；本次 F4 |
| F5 失败/关闭与依赖 | 未解决；本次 F6 进一步复现取消/未知依赖放行 |
| F6 圆桌事件 | 未解决；本次 F5 |
| F7 push 与批准基线 | 未解决；本次 F7 |
| F8 外部副作用与恢复 | 未解决；已具体定位为失败占位无恢复，而非假定存在自动重放 |
| F9 自定义分支重名 | 未解决；并入本次 F4，尚无执行面验证 |
| F10 思考强度标签矛盾 | 本轮已修正文档及 R-023；参数命令不回写标签 |

表单 `assignees`、发 token 端点/顺序、权限 `maintain`、目录事件订阅者归属及“只剩两项待验证”等
过期文字已按当前代码和既有实测记录纠正。历史研究及旧评审保留原日期，没有伪装成已更新实测。
