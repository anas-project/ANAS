# AI Agent 编排设计（Forgejo 17.0.1 基线）

> 状态：**部分实施，目标设计仍有阻塞项**。当前服务只接通账号引导、webhook 入库与周期对账；交互、
> 权限、排程有组件及历史测试，但没有接成自动讨论或执行链路。Agent 实例模型、执行面、统一发布与
> 持久目录均为已确认的目标设计，尚未实现。逐条结果见[实施计划](../../dev-docs/plans/ai-agent.md)；
> 已确认决定与待确认方案集中在 §15，问题清单见
> [2026-10-13 设计审查](../../dev-docs/reviews/2026-10-13-orchestration-design-review.md)。
> 对应需求：`AGENT-R-001`—`R-100`（R-031/R-033 已废弃）。更新：2026-10-23。
> 设计与后续验收基线为 Forgejo **17.0.1**（2026-11-22 由 16.0.5 改为现行部署版本）。
>
> 文中的评论命令、`anas module ai_agent agent …`、`agent-credential …` 和配置示意均为目标接口，
> **当前不可执行**；现有配置只支持 `agent_runtimes` 与 `agent_runtime_images` 的旧运行时注册表。

执行面的 Provider 工作见 [Incus compute Provider 要求](../../../../dev-docs/requirements/incus-module.md)与[实施计划](../../../../dev-docs/plans/incus-module.md)；
Forgejo 侧的既有边界见 [Forgejo Module 设计](../../../../docs/architecture/forgejo-module-design.md)；候选运行时的原始
调研见[看板应用接入 AI Agent](../research/kanban-integration.md)。

## 1. 结论

协作对象（issue）、控制信号（label、指派、评论）、代码、分支、PR 与 CI 均使用 Forgejo。
Agent 使用权统一由 Samba AD 的 `CAP_ai_agent_use` 授予；控制面只需可靠关联 Forgejo 用户与目录身份，
不再维护动作等级、实例权限组、逐人覆盖或独立否决表。仓库访问与分支保护仍由 Forgejo 约束。

**一个可控制的 Agent = 一种 Agent CLI + 一个模型账号配置**。例如 `codex(xx@gmail.com)`、
`codex(work.api)`、`claude_code(team.api)`、`pi(test.api)` 是四个独立 Agent；前两个复用同一个
Codex CLI 实现。模型、思考强度、仓库、issue、进程与容器都不定义 Agent 身份。

形态：`ai_agent` Module 订阅 Forgejo 系统 webhook，每个 Agent 实例通过自己的 Forgejo **专用机器人
账号**参与讨论。模型账号与 Forgejo 账号不是同一个账号。**一期每个 Agent 一个容器，讨论、计划和执行
共用；同一 Agent 支持多个项目并发，一期不做项目安全隔离**（2026-10-15 用户确认）。每个作业仍有独立
工作目录、会话绑定和任务分支；改动先在无凭据的验证实例里复跑测试，再由控制面按用户选择的完成方式
发布：`ai/*` 任务分支 + PR（默认），或在 Forgejo 允许时直接推送目标分支（§5.6—5.6.5）。PR 可请 Agent 审核（§3.10）。不同 Agent 与宿主/控制面
边界保留；同容器里的项目代码可能相互访问，目录分开只防止正常调度串任务，不构成权限隔离。

**编排器的代码归属**：现阶段放在本仓库 `modules/ai_agent/orchestrator/`——它编译依赖仓库内的
`internal/computeclient`，与 `forgejo` 的 actions-controller 处境相同，按同一先例以 named build
context 取共享代码。**后续独立为单独的 git 仓库**，届时 ANAS 只引用它发布的 docker image，Module
侧只保留 manifest、Hook 与文档。因此从现在起就按"可搬走"约束写：编排器不得依赖 ANAS 的内部约定，
只消费环境变量、配置文件与 Secret 文件。

三条能力让这条路可行：

- **无人值守发放 Forgejo 身份与凭据**：17.0.1 用 `POST /admin/users` 建账号、管理员凭据调用
  `POST /admin/users/{u}/tokens` 发仓库受限 token；SSH key 接口仍存在，但统一发布不向作业发 Git 写 key；模型认证另见 §5.5.1；
- **token 可限定到具体仓库**：`scopes` 之外还有 `repositories`，最小权限落得下去；
- **标签是仓库/组织级共享对象**，有写权限的人都能打，且有 `issue_label` 事件，可以作为授权点。

协作面的已知限制：**15.0.7 与本次固定的 16.0.5 的 Projects 看板均未提供 REST API 或 webhook**（§2），因此看板是人类视图，
机器可读的状态必须落在 label、issue 开闭与指派上。

### 1.1 阅读顺序与复杂度

先读 §4 的身份定义，再读 §5.5 的配置与生命周期；§3、§6—§8 统一引用 `agent_id`。既有运行时类型
仍叫 `runtime_id`，避免把“新增一个 Codex 账号”误解为“新增一种 CLI 适配器”。

身份模型（运行时目录与 Agent 实例分开）的复杂度为**中等**：复用一个控制面、数据库、Secret Store
和已有适配器边界，不增加账号服务或跨库同步。整个编排系统的复杂度仍为**高**：包含外部协作应用、
目录授权、隔离宿主、异步事件、持久会话和失败恢复。§15 列出已确认决定、逐项简化方式与待确认取舍；
除明确移到二期的圆桌外，未删除已有验收范围。

## 2. Forgejo 事实核验

2026-10-12 按用户要求将**设计与后续验收基线固定为 16.0.5**；2026-11-22 用户改为与 `forgejo` Module 一致的 **17.0.1**。
下表事实多数按 16.0.5 核对，17.0.1 已复核管理端 token 路由/handler 与单 issue 评论读取（见兼容性研究），其余待随真实验收确认；API/权限组件修复见计划 §32—§34。已重新获取 16.0.5 的固定 OpenAPI、管理员 token 与 hook handler；
15.0.7 仅作为历史比较/已实现客户端依据，不再作为新设计的接口限制。
详细差异、来源与校验摘要见[Forgejo API 兼容性研究](../research/forgejo-api-compatibility.md)；
15.0.7 的历史实测仍见[要求 §15](../../dev-docs/requirements/ai-agent.md)。源码支持不等于部署验收。

| 事实 | 说明 |
| --- | --- |
| Webhook 事件常量 | `create`、`delete`、`fork`、`push`、`issues`、`issue_assign`、`issue_label`、`issue_milestone`、`issue_comment`、`pull_request*`（含 review/sync/assign/label）、`wiki`、`repository`、`release`、`package`、`schedule`、`workflow_dispatch`、`action_run_success/failure/recover` |
| **无 Projects/看板事件与 API** | 事件常量里没有 project/column；REST API 里没有任何 `project`/`board`/`column` 路径。Projects 是纯 UI 功能 |
| Projects API 依据 | 直接检查两个固定 tag 的 OpenAPI 路径和 16.0.5 事件常量，不再用旧 PR 的 open/merged 状态推断可用性 |
| 投递头与签名 | `X-Forgejo-Event`、`X-Forgejo-Delivery`、`X-Forgejo-Signature`（body 的 HMAC-SHA256） |
| Webhook 层级 | 仓库级 `/repos/{o}/{r}/hooks`、组织级 `/orgs/{org}/hooks`、**系统级 `/admin/hooks`**、用户级 `/user/hooks` |
| 无人值守身份 | 使用 `GET/POST /admin/users/{u}/tokens`、`DELETE .../{token}`；站点管理员 token 按方法获得相应 admin scope，无需为此端点使用 basic auth + Sudo。旧客户端迁移及实测未完成 |
| Token 作用域 | `scopes`（`read:issue`、`write:repository`…）**加** `repositories`：只对指定仓库生效 |
| 标签 | 仓库级与组织级标签 CRUD；创建必填 `name`、`color`，更新可改颜色；issue 标签关联独立处理。颜色方案见 §3.9 |
| 评论 | 创建、**编辑（`PATCH .../issues/comments/{id}`）**、附件（`/assets`）、**反应（`/reactions`）**；16.0.5 单 issue 评论接口一次返回全部评论，不支持 `page`/`limit`；仓库评论/timeline 才分页，恢复必须完整读取 |
| Issue 表单模板 | 仓库内 `.forgejo/issue_template/*.yaml` 支持 dropdown / input / textarea / checkboxes 与 front matter 的 `labels`（页面预选；不支持自动指派）；`GET .../issue_templates` 与 `GET .../issue_config` 可读取与校验 |
| Issue 依赖 | `GET/POST/DELETE .../issues/{i}/dependencies` 可建立"阻塞/被阻塞"关系 |
| 文件写入 | 单文件/批量 contents 与开 PR 接口保留；16.0.5 新增 `force_overwrite_new_branch`，本设计不启用，分支冲突不得靠强推覆盖 |
| 指派 | `issue_assign` 事件；issue 可指派给 Agent 账号 |
| Markdown | issue 与评论原生 Markdown，无 HTML 往返转换 |
| Issue 时间字段 | **只有 `due_date`**（截止日，忽略时分）；没有开始时间与预估时长字段；milestone 只有 `due_on` |
| 工时 | 原生 tracked time：`POST .../issues/{i}/times`、`GET .../times`、stopwatch 起停 |
| OIDC 组映射 | `--group-claim-name`（ANAS 已固定为 `groups`）、`--admin-group`、**`--group-team-map`** 与 `--group-team-map-removal`（登录时同步） |
| Actions | 16.0.5 新增 run 取消、jobs、日志及 artifact 读取接口；不改变当前以 compute 为执行面的决定 |
| 权限模型 | 仓库权限 read/write/admin + 组织 team；`GET /repos/{o}/{r}/collaborators/{u}/permission` 可查询 |

## 3. 交互模型

一个 issue 就是一个 topic。以下是目标交互契约，尚未接成自动服务链路；其中 Agent 均指 CLI + 账号实例。
人与 Agent 的全部交互发生在 issue 里：

| 人的动作 | 事件 | Agent 行为 |
| --- | --- | --- |
| 用 Agent 模板新建 issue | `issues` | 解析模板答案 → 同步标签 → 发状态评论 → 按模式开始讨论 |
| 指派某个 Agent 账号 | `issue_assign` | 接单；取消指派 = 撤回并中断作业 |
| 评论 `@agent-codex-personal …` | `issue_comment` | 续接同一会话回复 |
| 打标签 `ai:plan` | `issue_label` | 冻结 issue 快照与 commit SHA，产出文档并提交推送，评论给出 commit 永久链接 |
| 打标签 `ai:approved` | `issue_label` | 通过授权判定后入队执行 |
| 打标签 `ai:cancel` / 关闭 issue | `issue_label` / `issues` | 中断该 issue 的目标任务、确认工具停止、回写终态；保留共享容器 |
| PR 上评论 `@agent-codex-personal 修改…` | `pull_request_comment` | 在同一分支续做修订 |
| PR 上请求 Agent 账号审核，或评论 `/review` | `pull_request_review_request` / `pull_request_comment` | 按当前 head 审核并发表 Forgejo 审核意见（§3.10） |

### 3.1 回复三分法

1. **状态评论**：由**控制面程序**创建、渲染并更新，Agent 模型不负责定时发状态或判断权威终态。
   首次介入 issue 时创建，之后用 `PATCH` 原地更新。它承载：当前阶段、生效配置（讨论/执行 Agent、模型、思考强度、
   分支、预算、截止）、产物链接与用量。它是"这个 issue 现在什么情况"的唯一入口。
2. **对话回复**：修改意见、澄清提问、方案讨论、执行结论——**一律新建评论**，保持时间线可读、
   保留通知、可逐条引用。不塞进状态评论。
3. **轻量确认**：收到指令但暂无内容要说时用 **reaction（👀 收到 / 🚀 已入队 / ✅ 完成）**，不发评论。

**"正在思考"不发占位评论**：生成需要时间，但占位评论要么事后删除、要么被编辑成正文，两种都会
弄脏时间线与通知。做法是收到触发立刻 👀，同时把状态评论的阶段行改成"思考中（自 12:03:11，
codex-personal/high）"，人一眼就知道它在干活。

**同一 issue 的回合严格串行**，避免新评论打乱生成顺序：

| 新评论到达时 | 处理 |
| --- | --- |
| 上一轮尚未开始生成 | 合并进同一轮，一次回复覆盖两条 |
| 正在生成中 | 默认排队，当前轮结束后按顺序处理；状态评论显示"待处理 2 条" |
| 明确的 `/stop` 控制命令 | 程序先授权再立即中断当前生成，保留尚未处理的人类消息；细则见下 |

排队期间新评论照样 👀 确认，人知道没被吞。跨 issue 之间没有顺序约束，各自串行。

```markdown
**Agent 状态** · 当前讨论 codex-personal · 执行 codex-work(high)
阶段：执行中（2/5）· 分支 `ai/142-v2` · 预算 1.3 / 5 百万 token · 38 / 120 分钟 · 截止 09-02
最近：`go test ./internal/...`（12s 前）
方案文档 dev-docs/requirements/foo.md@a1b2c3d · 运行视图 → anas module ai_agent agent job show 318（提案）
```

#### 命令路由与模型调用（2026-10-12 确认）

**先由程序识别评论种类，再决定是否调用模型。** 控制命令不经过模型解释，也不作为聊天历史进入
增量上下文、会话重建、摘要、向其他 Agent 转交的上下文。控制动作只改变运行状态/配置；后续任务
可读取生效配置，但不得把原始命令或被丢弃尾文重新拼回 prompt。

采用简单规则：一条评论只执行一个命令，识别首个非空顶层行（允许先写目标 `@`）。识别成功后，
只读取该命令声明的参数，剩余文本（含后续行）丢弃，不形成待处理指令。需要同时提问或补充任务，
另发一条普通评论。引用、行内代码、缩进代码、反引号/波浪线围栏内的示例不执行；未知命令或非法
参数由程序返回用法，不调用模型“猜意图”。普通自然语言中讨论命令名称仍是正常上下文。

`/stop 改为只分析数据库` 与 `/stop` 完全相同：只停止；“改为只分析数据库”不会被模型读到。
程序可用 reaction 或状态字段提示“已停止，附加文本已忽略”，不让模型生成确认语。原评论保留在
Forgejo，不删除用户内容；后台入站/审计可以记录来源 ID 和处理结果，但模型输入必须过滤整条控制评论。

以下覆盖现有 `commands` 表的全部 13 个命令；中文别名共用规则。表中参数是目标语法，需在实现中
加入结构化校验，不能继续把 `TakesValue` 等同于“整行都是自由文本”。

| 命令 | 程序读取的参数与动作 | 是否需要模型 |
| --- | --- | --- |
| `/stop` | 无参数；中断当前回合/作业。尾文全部丢弃，不自动开新回合 | 否 |
| `/approve` | 无参数；授权、冻结依据核对、批准并入队 | 命令处理否；获批作业随后按需调用模型 |
| `/chat <agent_id>` | 设置一期讨论实例，校验身份/权限；不是向该实例提问 | 否 |
| `/exec <agent_id>` | 设置执行实例；不因选择而开始执行 | 否 |
| `/model <agent_id> <model>` | 更新允许的模型参数 | 否 |
| `/effort <agent_id> <value>` | 更新该模型支持的思考强度 | 否 |
| `/branch <name>` | 校验并设置工作分支，必要时使旧批准失效 | 否 |
| `/budget <tier>` | 校验预算档与调用者上限后更新 | 否 |
| `/due <date>` | 解析明确日期并写 Forgejo deadline | 否 |
| `/execute now / at <time> / on <event> / hold` | 只设置执行时机或暂停；不绕过批准 | 命令处理否；已获批作业到期后按需调用模型 |
| `/plan` | 从已有有效讨论/需求生成方案并入库；无参数，尾文丢弃 | 需要新方案时调用；已有对应版本产物可复用 |
| `/summarize` | 汇总已有有效讨论并入库；无参数，尾文丢弃 | 需要生成摘要时调用；提交已有摘要无需模型 |
| `/split` | 根据已有明确拆分清单建 issue/依赖；无参数，尾文丢弃 | 缺少拆分内容且需要起草时调用；清单已完整则程序执行 |

文档还提出下列未进入注册表的命令/子命令，不能当成现有可用接口。它们同样只消费表列参数、丢弃尾文，
整条命令不进入上下文；处理本身均不调用模型，改变调度后发生的已授权作业另算：

| 设计命令 | 程序动作 |
| --- | --- |
| `/accept <n>`、`/reject <n>` | 校验提议编号和权限，确认/作废已有提议；reaction 确认走相同动作 |
| `/queue serial`、`/queue parallel <n>` | 修改允许范围内的并发配置 |
| `/queue move <位置>` | 校验整数位置，调整同优先级内排队顺序 |
| `/execute after #<issue>` | 记录原生 issue 依赖，不能把取消或未知结果当成依赖成功 |
| `/exec-issue off` | 关闭本 issue 的执行 issue 拆分开关 |
| `/no-pr`（旧设计，不再提供） | 程序返回用法：完成方式用模板字段或 `ai:direct` 标签设置；不调用模型 |
| `/review`（PR 评论） | 校验权限与预算，按当前 head SHA 建审核作业；同一 head 重复请求幂等；尾文丢弃，补充关注点另发普通 `@` 评论 |

管理 CLI 的启停、状态、凭据导入与轮换也由程序处理，不属于 issue 对话；不把终端命令输出作为聊天输入
自动转交模型。新增命令必须显式声明参数语法与调用模型条件，不能以自然语言兜底解析控制指令。

生成类命令也不把原始斜杠文本加入聊天历史：程序转换成固定任务类型，并传入经过过滤的工作上下文。
需要语义推理才进入模型；API 调用、格式校验、权限判定、状态查询/回写与错误提示均直接由程序完成。
重复命令投递按来源与意图去重；编辑已处理评论不重放动作。现有 `ParseCommands` 已丢弃无参数命令
的 value，符合本轮尾文规则的一部分；但没有统一 dispatcher、上下文过滤或完整参数语法，不能算已完成。

`/stop` 停止后，已有未处理的人类普通评论仍保留在持久记录；暂停自动消费，待新的明确人类唤起再处理。
这与丢弃 `/stop` 自己的尾文分开；当前 `TurnQueue.Interrupt` 直接清空内存队列仍需修复。
前一版提出的 `/continue` 不作为本轮新增命令，现有命令表也没有它。

状态评论由程序依据作业状态、运行事件和用量渲染。按 issue 串行保存 comment id；重启时从完整评论中查找
受信机器人的状态标记，创建超时后先查证，不盲目重发。当前状态组件已存在，但首次创建持久幂等与
状态 ID 的持久恢复未闭合，唯一状态评论仍待验收。

### 3.2 Agent 模板与组队

新建 issue 时通过 **Forgejo issue 表单模板**选择 Agent 组合与工作方式。上游的能力与限制先摆清楚：

| 能力 | 结论 |
| --- | --- |
| 多模板 | 支持：`.forgejo/issue_template/` 下任意多个 `.yaml`，用户在"新建 issue"页选择 |
| 字段类型 | `markdown` / `input` / `textarea` / `dropdown`（支持 `multiple: true` 多选）/ `checkboxes`；校验有 `required`、`is_number`、`regex` |
| `visible` | 每个块可声明只在表单里显示、只写进 issue 正文，或两者都要 |
| front matter | `name`、`about`、`title`、`ref`、`labels`；标签是新建页面预选，不能视为服务端保证；没有自动指派字段 |
| 条件字段 | **不支持**：无法做到"选了多个讨论 Agent 才显示主持 Agent" |
| 强制用模板 | `config.yaml` 的 `blank_issues_enabled: false` |

两条限制直接决定设计：**指派由编排器在 issue 创建后用 API 补**（模板只写标签），**"按场景拆成多个
模板"而不是"一个模板靠条件字段自适应"**。

#### 模板集

模板集**可配置**，由部署默认值和仓库 `.anas-agent.yml` 选择、覆盖；Agent 选项来自实例注册表。
生成到 `.forgejo/issue_template/` 后走 PR，合并到默认分支才生效；配置或注册表变化时幂等更新。
当前 `templateSpecs` 是硬编码列表，配置化尚未实现。首期内置五种工作场景，另提供“新增 / 修改 Issue 模板”的配置入口；仓库可禁用、排序、改标题/说明、
设置字段默认值，并从内置场景派生自己的声明式模板；不新增可执行模板语言或独立模板服务。

| 文件 | 场景 | 工作类型 | 特点 |
| --- | --- | --- | --- |
| `discuss.yaml` | 需求讨论 / 方案设计（**默认模板**） | `reply`+`plan` | 单 Agent 讨论；产出需求或设计文档 |
| `execute.yaml` | 按已有需求文档执行 | `reply`+`plan`+`execute` | 必填文档引用；校验并冻结输入后等待有权人员批准 |
| `task.yaml` | 明确的小改动 | `reply`+`plan`+`execute` | 字段最少，直奔执行 |
| `bug.yaml` | 缺陷 | `reply`+`plan`+`execute` | 多复现步骤、期望/实际、日志字段 |
| `research.yaml` | 调研 | `reply`+`plan` | 不改代码，但产出调研文档并入库，遵循仓库研究规范 |
| `template-config.yaml` | 新增 / 修改 Issue 模板 | `reply`+`plan`，发布配置需仓库管理策略允许 | Agent 根据 issue 需求起草配置，程序校验并开配置 PR，合并后生效 |

表中的工作类型只是模板提出的工作范围，不授予权限，也不构成批准。`task`、`bug`、`execute` 均经过相同授权判定。
二期才启用 `roundtable.yaml`。模板采用稳定 `template_id` 与版本；程序保留可解析的控制字段与对应版本的
字段名映射（Forgejo 正文只含字段 label，不能假定 YAML `id` 会回传）。自定义说明和附加字段不影响控制解析。
仅更新有本模块归属标记的模板，保留仓库自己的其他模板；配置无效时指出字段，不静默切换工作模式。

配置示意（目标接口）：

```yaml
templates:
  enabled: [discuss, execute, bug, research]
  overrides:
    execute:
      name: 按需求文档执行
      defaults:
        exec_agent: codex-work
        completion: pull_request
```

`execute` 表单最少包含：需求文档路径或 commit 永久链接、执行 Agent、涉及范围、验收条目与目标分支。
程序验证仓库可访问性，将可变分支引用解析为具体 commit，记录文档 blob 摘要与代码基线；缺失文档、
不可读引用或无法确定的验收范围都进入待补充。确认已有文档后可跳过重新讨论，但不能跳过执行批准。
输入修改使批准失效；模板不得借文档链接引入另一个仓库的隐式访问权。该 issue 已是执行 issue，模板使用 R-041 已允许的按 issue 关闭拆分，无需再次拆子执行 issue。

#### 在 issue 中让 Agent 配置模板

可以在现有 issue 中提出“增加一个数据库迁移模板”，也可以在“新建 issue”的模板选择页增加
**新增 / 修改 Issue 模板**入口。它是一个专门的 issue 类型，不在每种任务表单中都放一个修改模板开关。
表单填写动作（新增/修改/停用）、模板 ID/名称、使用场景、字段与必填项、默认 Agent 和说明。
缺失信息由 Agent 澄清；若用户已给出完整合法的结构化配置，程序可直接校验和生成文件，不必调用模型。

复用已有配置 PR 流程，不引入在线模板管理服务：

1. 人类提需求，Agent 起草 `.anas-agent.yml` 的 `templates` 配置；只处理模板子树，不借机改权限、预算上限或执行策略。
2. 控制面根据配置和实例注册表确定性生成 `.forgejo/issue_template/*.yaml`，检查字段/版本、路径、大小和引用。
3. 展示文件 diff，以调用者授权和仓库配置管理策略决定是否可创建配置 PR。普通 issue 发言本身不授予仓库配置写权。
4. 控制面提交到配置工作分支并开 PR；由仓库有权人员审核合并到默认分支后才刷新模板集，Agent 不自己合并。
5. 回写配置 commit/PR 与生效版本。既有 issue 保留原模板版本和生效配置，新 issue 使用新模板；不追溯改变已批准任务。

`.anas-agent.yml` 是受管模板的配置源，生成文件不得成为第二套独立配置。只改本模块拥有的模板；
手工模板保留。初次尚无配置模板时，可在空白 issue 中 @ Agent 走同一流程。配置文件属于特殊允许路径，
不能为实现此功能把讨论阶段的写权限扩大到整个 `.forgejo/` 或工作流目录。这是目标交互，当前代码尚未实现。

`config.yaml` 保留空白 issue（`blank_issues_enabled: true`），空白 issue 默认不触发 Agent，要靠
指派或 `@` 唤起——这样人类之间的普通 issue 不会被 Agent 打扰。

#### 字段清单

跨模板共享的字段（各模板按需裁剪）：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| 目标描述 | textarea, required | 要做什么、为什么 |
| 验收标准 | textarea | 人先写的判据；留空则由 Agent 起草后回填文档 |
| 涉及范围 | input | 模块、子目录或包名；monorepo 里限制 Agent 的读写面 |
| 禁改路径 | input | 覆盖仓库配置的额外禁区 |
| 参考资料 | textarea | 相关 issue / PR / 文档 / 链接 |
| 讨论 Agent | dropdown | 一期选一个默认实例；人可用 `@` 逐次请其他实例参与，各有独立会话；二期圆桌才多选 |
| 主持 Agent | dropdown | 二期 `roundtable` 字段，必须是所选讨论 Agent 之一 |
| 讨论终止条件 | textarea | 二期 `roundtable` 字段，见下 |
| 执行 Agent | dropdown | **只能一个**；留空 = 只讨论不执行 |
| 模型 | dropdown ×N | 每个实例一个字段；选项为 CLI 能力、该账号/provider 可用模型与部署策略的交集；只作初值 |
| 思考强度 | dropdown ×N | 同上，取值用各运行时**自己的原生命名**（§5.5）；只作初值 |
| 目标分支 | input | 留空 = 自动（`ai/<issue>-<version>`） |
| 完成方式 | dropdown | 任务分支 + PR（默认）/ 直接推送目标分支（§5.6.5）；写成 `ai:direct` 标签 |
| 预算档 | dropdown | 选项来自部署与仓库允许的预算档（§3.4.1）；所有使用组成员适用同一档位规则 |
| 执行时机 | dropdown | 讨论后人工批准（默认）/ 批准即执行 / 夜间窗口 / 等待事件（§3.6） |
| 风险声明 | checkboxes | 涉及数据库迁移、密钥、删除、外部系统——勾中则强制人工批准，且只能以 PR 完成 |
| 回复语言 | dropdown | 默认取仓库配置 |

截止时间**不在模板里**：front matter 没有 `due_date`，由用户在 issue 界面设置，或用 `/due` 命令让
Agent 代设（`POST .../issues/{i}/deadline`）。

#### 提交之后

编排器按顺序做四件事，全部可在状态评论里看到：

1. **解析**表单答案（Forgejo 把答案渲染成 `### 字段名` + 值）；
2. **校验身份，再校验参数**：显式选择的 `agent_id` 无效、越权、停用或认证不可用时拒绝启动并说明，
   不自动换账号；未选择时才应用允许的实例默认值。模型、强度、预算档与完成方式按允许集合降级并说明；
3. **同步到标签与指派**：写 `ai:chat/*`、`ai:exec/*`、`ai:branch/*`、`ai:exec-when/*`（`ai:host/*` 二期启用），
   并把讨论 Agent 指派到 issue（模板做不到指派）。**模型与思考强度不进标签**——它们在对话过程中
   会被反复调整（`/model`、`/effort`），每改一次都会产生 `issue_label` 事件和一条时间线记录，把
   issue 的历史刷成参数流水。标签只承载**授权与流程控制**（谁参与、什么阶段、执行时机、分支），
   **运行参数是状态**：存库、在状态评论里实时显示、用命令修改；
4. **发状态评论**并开始工作。

标签此后是人类可见、可直接修改的控制面；标签被改动同样触发重新解析。完整配置以状态评论与库中
记录为准。

#### 一期显式调用与二期自主圆桌

**已确认分期**：一期允许人类 `@agent-codex-personal`、`@agent-pi-test` 调用不同实例，按同一 issue 的
串行队列处理；每次调用独立授权，并带上其他 Agent 已公开的结论。没有主持循环、自动追问或自动交接。
一次明确提及多个 Agent 时按正文首次出现顺序逐个响应、同实例去重；仍受账号与预算限制。
Agent 输出中的 `@` 只是文本，不再次触发；自主主持、互相提问与自动收敛统一放二期。

> 当前只有轮数/预算等组件逻辑。§7 会丢弃机器人 webhook，尚无持久的内部主持委派/回复路径，
> 因而本节不是已能运行的圆桌。账号身份改为 `agent_id` 后也不会自动补齐这条链路（复核 F5）。

- 主持 Agent 拥有**唯一发起权**：按需要 `@` 其他讨论 Agent 提问或要求评审；其他 Agent 只回应被
  `@` 的部分，不主动互相追问，避免自增长的对话；
- 每轮由主持汇总分歧与已达成结论，写进它维护的讨论纪要评论；
- **讨论终止条件只在圆桌模式下存在**，它是给 Agent 自己判断"讨论何时可以结束"的判据，不是给人的
  开关。默认 prompt：需求边界清晰、无未决分歧、验收标准可判真假、风险已列出、没有需要人类决策的
  开放问题。用户可以整段替换或追加（例如"必须给出两套备选方案并说明取舍"）；
- 无论 prompt 怎么写都有**硬上限**：最大轮数、最大预算、最长墙钟、人类无回应超时。触顶即强制收敛，
  并在文档与评论里注明"由上限截断，未自然收敛"；
- 收敛后由主持产出最终文档并提交（§3.3），其他讨论 Agent 的意见以纪要形式保留在文档中。

单 Agent 讨论没有主持角色与终止条件字段，其余流程相同。

### 3.3 产物一律进 Git

Agent 生成的需求文档、方案、代码、脚本**不留在评论里**，而是提交并推送到工作分支：

- 文档落在**该仓库自己的工程化约定**里，不是某个 Agent 专用目录。ANAS 本仓库当前的约定是需求进
  `dev-docs/requirements/`、实施计划进 `dev-docs/plans/`，遵循[文档写作标准](../../../../docs/developer/documentation-standard.md)
  的分类；**这些位置以后可能调整**，届时只改仓库配置，历史产物不迁移——评论里的链接指向 commit，
  永远有效；
- **讨论和计划阶段有 Git 文档写入能力**：Agent 在可写的文档草稿目录生成或修改文件，控制面校验
  路径和最终变更后，用 contents API 提交到工作分支并开/更新 PR。控制面使用该 Agent 的仓库限定
  `write:repository` 凭据，不借管理凭据；CLI 工作区不持有 Git 写凭据。代码、工作流和仓库策略等
  非文档变更仍须具体任务的执行批准。Token scope 不能按目录限制，目录白名单必须由程序校验；
- 代码变更由控制面校验结果后推送任务分支并开/更新 PR（§5.6）；Git 写凭据不进入 CLI 实例；
- 每次产物更新 = 一次 commit（消息含 `issue #<n>` 与阶段）；
- 评论里的**永久链接一律指向具体 commit**：`<forgejo>/{owner}/{repo}/src/commit/<sha>/<path>`
  （原始内容用 `/raw/commit/<sha>/...`），并带上短 SHA；
- 评论正文只放摘要与要点，完整内容看 Git：有版本、可 diff、可 review、可回滚。

**执行的输入是文档，不是聊天记录。** 批准时冻结 `(文档路径, commit SHA)`：执行阶段只读该 commit 上
的文件；讨论记录仅作背景。文档或基线 commit 变化都会使既有 `ai:approved` 失效并要求重新批准。

#### 仓库工程化约定从哪来

四级解析，取第一个命中的：

1. **仓库内的 Agent 配置文件**（`.anas-agent.yml`，随仓库版本化）——权威来源；
2. **引导 issue 的结论**；
3. **从仓库既有约定推断**：`AGENTS.md` / `CLAUDE.md` / `CONTRIBUTING.md`、既有 `docs/` 结构、测试
   命令、提交信息风格、分支命名；
4. **内置预设**：按仓库类型（应用、库、文档站、monorepo、基础设施）给出保守默认。

**引导 issue** 在仓库首次启用 Agent 时自动创建，用带默认值的问卷问清工程化方式：

| 问题 | 默认来源 |
| --- | --- |
| 需求文档目录 / 实施计划目录 / 设计文档目录 | 探测既有 `docs/` 结构 |
| 文档语言，是否需要英文镜像 | 探测既有文档 |
| 提交信息规范、分支命名、是否强制 PR、目标分支 | 探测 git 历史与分支保护 |
| 测试命令、lint 命令、构建命令 | 探测 `Makefile`/`package.json`/`go.mod`/CI 配置 |
| 禁止改动的路径 | 空 |
| 默认讨论/执行 Agent 与预算档 | 部署默认 |
| 是否允许 Agent 自主建 issue、每作业/每日配额（§3.5） | 部署默认（默认只开提议档） |

人在 issue 里逐项确认或修改后，Agent 用 contents API 提交 `.anas-agent.yml` 并开 PR，合并后以文件
为准；改约定就是改这个文件，走正常评审。整个流程只用 REST API，不需要克隆仓库。

### 3.4 时间与排程

| 输入 | 来源 |
| --- | --- |
| 截止时间 | issue 原生 `due_date`（硬约束） |
| 预估时长 | **Agent 在准备执行前自己给出**，不由用户填写 |
| 优先级 | 优先级标签 + 入队时间 |
| 时间窗 | 仓库/部署的夜间或空闲策略 |

**不设"最早开始时间"**：上游没有该字段，需要延后就用"先不批准"表达。

1. 批准后、入队前，Agent 基于冻结的方案文档给出预估（工作量、预计墙钟、预计花费），写进状态评论
   与 `job`；
2. 入队时校验 `预计完成 ≤ due_date`，不满足立即打 `ai:at-risk` 并写明差多少，**不静默跑超时**；
3. 队列按**最早截止优先**（EDF），同截止再看优先级与入队时间；
4. 单作业墙钟上限 `min(预估 × k, job_wallclock_minutes)`，`k` 默认 2；
5. 结束把**实际耗时写回 Forgejo 原生 tracked time**，既让工时报表看得见 AI 的投入，也用 EWMA 校准
   下次预估。

#### 3.4.1 预算单位（2026-10-13 确认）

订阅登录的账号没有按次计价，只用美元无法给它们设上限。预算档因此支持四种限制，由部署配置定义可选档位：

| 单位 | 计量口径 | 适用 |
| --- | --- | --- |
| `usd` | 按部署配置的单价换算的花费 | API key 计费账号；算不出价格的账号不能只靠此项限制 |
| `mtok`（百万 token） | 输入 + 输出 token；缓存命中的输入单独记录、不计入上限 | 所有账号，订阅账号的主要单位 |
| `minutes` | 该范围内 Agent 实际运行的累计墙钟时间 | 所有账号；也用于限制长时间执行 |
| `unlimited` | 不设金额、token 和时间上限，仍完整记录用量 | 个人或可信场景；部署配置定义了该档才可选 |

```yaml
budget_tiers:            # 目标配置示意，当前不可执行
  small:     {mtok: 2, minutes: 30}
  default:   {usd: 2.00, mtok: 5, minutes: 120}
  high:      {mtok: 50, minutes: 480}
  unlimited: {unlimited: true}
```

- 一个档可同时设多项，任一项先到即截断（R-058），截断说明写明是哪一项触顶；
- 预算范围不变：单个 issue/作业、每人每日、每仓库每日，三者都要满足；`repo_settings` 的每日上限同样用这四种单位；
- 所选 Agent 的账号算不出美元价格、且该档只有 `usd` 一项时，拒绝启动并说明，不当作无限制；
- `unlimited` 同时取消 §3.4 第 4 步的单作业墙钟上限；`/stop`、`ai:cancel` 与取消指派仍随时有效；
- 可选档 = 部署配置的档位 ∩ 仓库允许的档位（`repo_settings.allowed_budget_tiers`），所有使用组成员适用同一规则。
  保留按人核算与统一配额，不另设个人高预算组；2026-10-23 决定取代此前的二期高预算组计划；
- token 数取 CLI 或 provider 报告的用量；不同 provider 对缓存与思考 token 的报告口径不同，按适配器归一后记录原始分项。

### 3.5 拆分与总结

两个评论命令，都受 §6 判定约束：

- `/summarize`：把当前讨论压缩成结构化文档并提交（§3.3），常用于讨论过长、上下文将被压缩之前；
- `/split`：把当前上下文中已经收敛的一块**总结成新 issue**——标题和拆分清单取自已有有效讨论，
  不读取命令尾文；新 issue 默认继承父 issue 的 Agent 配置，并用 issue **依赖 API** 建立"父被新 issue 阻塞"关系，双方
  各留一条交叉引用评论。

这个功能是必要的：讨论天然会长出子问题，没有拆分机制就只有两条坏路——要么在一个 issue 里堆到
上下文爆掉，要么人肉复制粘贴、丢掉与文档和分支的关联。拆分后每个 issue 有独立会话、独立分支、
独立预算，父 issue 的状态评论列出子 issue 与其状态。

#### Agent 自主建 issue：三类来源

> 状态：**提案**。需求条目 `AGENT-R-072`—`R-078`，里程碑 M9。

`/split` 是**人触发**的：命令带 sender，§6 拿它去判定。Agent 在讨论里自己发现一个子问题时没有
sender，因此必须记录其人类归属。按动作来源分三类，默认采用提议类；这不构成三个权限等级：

| 档 | 谁在建 | 授权来源 | 例子 |
| --- | --- | --- | --- |
| **派生** | 控制面状态机 | 不需要额外授权——它是既有动作的产物，不是 Agent 的主张 | 执行 issue（§3.7）、队列 issue（§3.6）、引导 issue（§3.3） |
| **提议**（默认） | Agent 提议，人确认后由控制面建 | 归属**点确认的那个人**，受使用组、仓库访问与任务范围约束 | 讨论中发现的 bug、应当拆出去的子任务 |
| **自主** | Agent 直接建，控制面校验后落地 | 归属**发起本轮的那个人**，且仓库须显式开启 | "扫一遍 TODO 建 issue"这类人已明确下单的批量任务 |

**提议档的形态**：Agent 不调用任何写接口，而是在本轮输出里给出结构化提议（与它产出文档同构，
§3.3）。控制面把提议渲染成一条评论——标题、正文摘要、拟打标签、与父 issue 的依赖关系——人用
👍 或 `/accept <n>` 确认即建，👎 或 `/reject <n>` 即作废，超时未处理自动过期。确认动作本身走 §6.3
判定，因此"谁批准了这个 issue"在 `decision` 里有据可查。

**自主档的护栏**（缺一不可，任一超限即降级回提议档并在状态评论说明）：

| 护栏 | 规则 |
| --- | --- |
| 配额 | 每作业与每仓库每日两级上限，`repo_settings` 配置，默认作业 5 条、每日 20 条 |
| 去重 | 建之前用规范化标题指纹比对该仓库**未关闭**的 issue，命中则改为在既有 issue 上追加一条评论 |
| 溯源 | 必带 `ai:proposed` 标签、父 issue 交叉引用与创建它的 `job_id`；溯源块由控制面追加到正文尾部 |
| 不自触发 | Agent 建的 issue **不带** `ai:auto`，要人指派或打标签才进入讨论 |
| 跨仓库 | 一律不允许（见下） |

「不自触发」这一条是**防自喂**。§7 已经过滤 `sender` 为 Agent 账号的事件，因此自触发目前天然不成立；这里把它
写成显式约束，是为了避免以后放宽那条过滤时悄悄丢掉这个保证。一旦 Agent 建的 issue 能自动触发下
一轮，就形成"自己写输入、自己读输入"的闭环，既烧预算，也会让模型把自己的猜测当成事实。同理，
Agent 创建的 issue 正文在组装上下文时按 §8.1.0 的来源规则处理，不当作人类输入。

**跨仓库建 issue 不在本节范围内**：§5.6 已经确定仓库就是信任边界，Agent 的 token 也按 §4 限定到
已启用仓库。跨仓库写需要按"仓库对"显式授权，登记在 §14，首期不做。

### 3.6 执行时机：立即、定时与事件

批准与"什么时候跑"是两件事。默认是"批准后按调度策略跑"，另外提供三种显式时机，命令与模板字段
等价，命令执行后写回 `ai:exec-when/*` 标签保持可见：

| 时机 | 命令 | 含义 |
| --- | --- | --- |
| 立即 | `/execute now`（别名 `/立即执行`） | 跳过夜间窗口，入队即优先租约；仍需使用组成员资格、仓库访问权与已批准的方案 |
| 定时 | `/execute at 2026-09-01T02:00` | 到点入队；仍受夜间窗口与资源门槛约束 |
| 事件 | `/execute on <事件>` | 事件到达才入队 |
| 暂停 | `/execute hold` | 取消已设置的时机，回到人工批准 |

目标事件如下。当前有解析与匹配函数，但未接作业分发；实际 webhook 清单没有 `push`。
`on:push` 与批准冻结基线的关系尚待明确（复核 F7），不能把事件到达解释为自动批准新基线：

| 事件 | 触发源 | 典型用途 |
| --- | --- | --- |
| `on:merge #<pr>` | `pull_request` merged | 依赖的 PR 合并后再动手 |
| `on:closed #<issue>` | `issues` closed | 仅触发依赖完成条件的复核；关闭本身不放行下游 |
| `on:ci-green <branch>` | `action_run_success` | CI 绿了再改，避免在坏基线上工作 |
| `on:ci-red <branch>` | `action_run_failure` | 构建失败时自动开始排查 |
| `on:push <branch>` | `push` | 基线更新后重新执行 |

命令解析支持别名表（含中文别名），别名由配置提供，不写死在代码里。事件等待有超时上限，超时后
回到人工批准并在状态评论说明。

#### 并行还是顺行

| 命令 | 作用域 | 含义 |
| --- | --- | --- |
| `/queue serial` | 仓库 | 同一仓库同一时刻只跑一个执行作业（默认） |
| `/queue parallel <n>` | 仓库 | 允许 `n` 个作业并行，上限受部署与主机资源门槛约束 |
| `/execute after #<issue>` | 单个执行 issue | 显式排在某个 issue 之后——写成 Forgejo 原生 **issue 依赖**，Forgejo 自己就会显示"被 #12 阻塞" |
| `/queue move <位置>` | 单个执行 issue | 调整队列位置（仅影响同优先级内的顺序） |

顺序的**语义来源**是三样东西的组合：issue 依赖（硬顺序）→ 截止时间 EDF（§3.4）→ 优先级与入队时间。
调度器不发明顺序，只按这三样解释。

#### 顺序展示在哪

Forgejo 没有可写的看板 API（§3.8），但有**可排序的置顶 issue**：`POST .../issues/{i}/pin`、
`PATCH .../issues/{i}/pin/{position}`、`GET .../issues/pinned`，另有 `GET .../new_pin_allowed` 说明
是否还能再置顶。因此：

- 每个启用仓库有一个由 Agent 维护的 **「Agent 队列」issue 并置顶**，正文是一张有序表（位置、执行
  issue、状态、依赖、预计开始、预算、负责 Agent），随队列变化原地 `PATCH` 更新；
- 置顶数量有限，队列 issue 只占一个，且 `new_pin_allowed` 为假时降级为不置顶并在状态评论说明；
- 硬顺序同时写成 issue 依赖，这样即使不看队列 issue，在每个执行 issue 上也能看到"被谁阻塞"；
- 命令行入口 `anas module ai_agent agent queue list`，管理前端可用后再做页面；
- 里程碑（milestone）可选作为"批次"表达，不参与调度判定。

### 3.7 执行拆成独立 issue

> 2026-10-23 修正：只在约定交付成功后解除依赖。当前队列组件仅接受 `JobDone`，
> 失败/取消/未知保持阻塞；PR 合并或文档交付的真实事件对账尚未接通，不能把组件修复视为完整调度已完成。

讨论与计划结束后**默认另开一个执行 issue**，父 issue 保持人类可读的需求历史：

| | 讨论 issue（topic） | 执行 issue（job） |
| --- | --- | --- |
| 承载 | 需求、方案分歧、决策、最终文档链接 | 一次作业：配置、进度、日志、失败重试、PR 链接 |
| 生命 | 需求线的全程 | 一个作业；失败/取消/待审保持明确状态，约定交付成功后关闭 |
| 数量 | 1 | 一个方案可派生多个（分阶段、分模块、可并行） |
| 关系 | 被执行 issue **阻塞**（`POST .../issues/{i}/dependencies`），双向交叉引用 | 标题 `[exec] <原标题> · plan v<n>`，正文含冻结文档链接、commit SHA、生效配置、验收标准 |

理由：作业会产生大量过程信息（进度、日志、重试、中断），塞进讨论 issue 会把需求讨论淹没；拆开后
父 issue 的时间线只剩"需求怎么定下来的"，执行 issue 的时间线只剩"这次作业发生了什么"，两条线各自
可读、可搜索、可关闭。执行 issue 也天然可指派、可加依赖、可进看板列。

**默认全部拆**，包括 `task` 与 `bug`：规则一致比省一个 issue 更重要，否则"这次为什么没拆"会变成
需要解释的例外。确实嫌重的仓库可以用 `repo_settings.exec_issue = false` 整仓关闭，或对单个 issue 用
`/exec-issue off`；关闭时三档回写落在原 issue，节流阈值更保守。

执行 issue 内的回写遵循 §8.2：一条**作业状态评论**（定时原地更新）、里程碑另发评论、结束时一条含
日志附件的总结评论；结束后在父 issue 回写摘要，按以下条件解除阻塞。

- 代码集成依赖：目标 PR 已合并或批准的直推已成功，并可核验对应 commit；创建 PR、CI 绿或 issue 关闭都不够。
- 文档交付依赖：约定文档已发布到固定 commit、链接可读且交付范围符合约定；若要求并入目标分支，仍须等待合并。
- 失败、取消、未知或缺交付证据：继续阻塞，关闭事件只触发复核；外部依赖须先对账，不因不在内存队列中而默认满足。
- 人可以明确修改依赖或重新批准任务；状态重建不得擅自删除依赖。

人在执行 issue 里可以 `/stop`、追加
指示或 `@` 其他 Agent 参与排查——所有打断与讨论都走评论，不需要另一套界面。

### 3.8 Projects 看板的处置

当前没有 API 也没有事件，Agent 无法读或移动卡片。因此：

- 机器可读状态一律落在 **label + issue 开闭 + 指派**；
- Projects 看板作为人类视图，由人拖动，或用 Forgejo 自身"关闭即入 Done 列"的行为；
- 不设计任何依赖看板列的自动化。

上游正在补这块能力（PR 13700 是重构基础，真正的 Project API 在后续 PR）。跟踪方式：列入 §11 复核项，
`board` 适配器预留 `sync_board()`（首期空实现）。API 可用后接入的效果是"Agent 把卡片移到对应列"，
属于展示增强，**不改状态机**。

### 3.9 标签词表

标签由 ANAS 在启用的仓库/组织中创建（组织级标签可一次覆盖全部仓库），Agent 显示名来自实例注册表；
标签后缀使用稳定 `agent_id`，不使用邮箱或 CLI 类型：

| 标签 | 含义 | Agent 受理条件 |
| --- | --- | --- |
| `ai:auto` / `ai:manual` | 本 issue 的参与模式覆盖 | 组内成员且可访问仓库 |
| `ai:silent` | 让 Agent 退出本 issue | 组内成员且可访问仓库 |
| `ai:plan` | 冻结快照并产出方案文档 | 组内成员且可访问仓库 |
| `ai:approved` | 批准执行（授权点） | 组内成员且可访问仓库 |
| `ai:cancel` | 中断当前作业 | 组内成员且可访问仓库 |
| `ai:chat/<agent_id>`、`ai:host/<agent_id>`、`ai:exec/<agent_id>` | 讨论 / 主持 / 执行实例，例如 `ai:exec/codex-work` | 组内成员且可访问仓库 |
| `ai:branch/<name>`、`ai:target/<branch>` | 工作分支 / 目标分支 | 组内成员且可访问仓库 |
| `ai:direct` | 完成方式为直接推送目标分支（§5.6.5）；无此标签即任务分支 + PR | 组内成员且可访问仓库 |
| `ai:exec-when/now`、`ai:exec-when/at=<时间>`、`ai:exec-when/on=<事件>` | 执行时机（§3.6） | 组内成员且可访问仓库 |
| `ai:at-risk` | 预估无法在截止前完成 | 仅 Agent |
| `ai:running`、`ai:needs-review`、`ai:failed` | Agent 维护的状态标签 | 仅 Agent |
| `ai:proposed` | 标记这是 Agent 提议或自主创建的 issue（§3.5） | 仅 Agent |
| `ai:job` | 标记这是执行 issue（§3.7） | 仅 Agent |
| `ai:queue` | 标记置顶的队列总览 issue（§3.6） | 仅 Agent |

这里列的是 Agent 受理条件；Forgejo 自身的标签/指派编辑权限不变。只有 read 权限的组成员可通过
已有评论命令（如 `/plan`、`/approve`）或模板字段发起请求，由控制面校验后同步标签；不要求给人额外 write/admin 权限。

颜色按功能配置，标签名称与描述仍保留完整含义，颜色不参与权限或状态判定。API 的创建/更新 `color`
示例为 `#00aabb`，读取示例为 `00aabb`；比较时统一去掉 `#` 并转小写，避免每轮误判漂移。
仅更新模块管理的标签，可由仓库覆盖颜色；不改变人工标签。当前代码只有“控制紫色、状态绿色”两类，
下列语义配色尚未实现：

| 功能 | 标签示例 | 默认颜色 |
| --- | --- | --- |
| 讨论 / 参与者 | `ai:chat/*`、`ai:auto` | 蓝 `#1D76DB` |
| 计划 / 二期主持 | `ai:plan`、`ai:host/*` | 紫 `#7057FF` |
| 已批准 | `ai:approved` | 绿 `#0E8A16` |
| 正在执行 | `ai:running`、`ai:exec/*`、`ai:job` | 青蓝 `#0075CA` |
| 等待审核 / 提议 | `ai:needs-review`、`ai:proposed` | 黄 `#FBCA04` |
| 风险 | `ai:at-risk` | 橙 `#D93F0B` |
| 失败 / 取消 | `ai:failed`、`ai:cancel` | 红 `#D73A4A` |
| 手动 / 静默 / 队列 / 分支和时机参数 | 其余流程标签 | 灰 `#6E7781` |

`ai:pr` 不再生成：没有 `ai:direct` 即走任务分支 + PR。遇到已有 `ai:pr` 由程序报告不支持，不扩大权限或删除人工内容。

批准之后改动 `ai:exec/*`（换执行实例，即换费用与账号归属）、`ai:branch/*`、`ai:target/*` 或 `ai:direct`（换发布位置或方式），
都使既有批准失效，需符合单组与仓库访问检查的人重新批准；这与文档或基线变化的处理相同（§3.3）。

流程控制命令（如 `/plan`、`/approve`、`/chat`、`/exec`）与其对应标签经过同一授权判定，执行后同步
标签。运行参数命令（`/model <agent_id> <model>`、`/effort <agent_id> <value>`、`/budget`）只更新
数据库与状态评论，不产生模型或强度标签。所有实例选择都按 `agent_id` 解析；显示名称更改不改变选择结果。

### 3.10 让 Agent 审核 PR（2026-10-16 用户确认按本节实现，未实现）

Forgejo **没有服务端插件接口**，第三方能力只能经 webhook + REST API 接入。因此不做插件，直接复用
`ai_agent` 已有的入站、授权、Agent 容器和回写：Agent 的机器人账号在 Forgejo 里就是一个普通审核人，
用原生的“请求审核 / 提交审核”完成。不新增服务，不使用 Actions。16.0.5 固定定义已有
`pull_request_review_request` 事件、`POST /repos/{owner}/{repo}/pulls/{index}/reviews`（含 `commit_id`、
`event`、行级 `comments`）与 `requested_reviewers` 接口；真实行为见 §11 待验证项。

| 触发方式 | 事件 | 说明 |
| --- | --- | --- |
| PR 侧栏把 Agent 账号加为审核人 | `pull_request_review_request` | 最自然的入口；机器人须是该仓库协作者 |
| PR 评论 `/review`（可带 `@agent-…` 指定 Agent） | `pull_request_comment` | 程序命令，尾文丢弃（§3.1） |
| 仓库配置自动审核 | `pull_request` 的 opened / synchronized | `.anas-agent.yml` 中 `review.auto: [<agent_id>]`，默认关闭 |

- **授权与预算**：请求人须属于使用组并可访问该仓库，预算按 §3.4.1 计入请求人与仓库。自动审核也必须
  确定归属人：人发起的 PR 取触发者，Agent PR 取已记录的上游人；无法归属或该人不满足检查时不触发。Agent
  发起的 PR 可请另一个 Agent 交叉审核；同一 Agent 审核自己的 PR 允许，但在审核正文注明。
- **执行**：在所选 Agent 的容器内为 `(PR, head SHA)` 准备独立只读工作目录，CLI 阅读 diff 和相关代码，
  不运行仓库代码；需要测试结果时，必须先取得使用组成员针对固定 head 和测试范围的明确批准，
  再用 §5.6.4 的验证实例复跑声明的测试，结果附在审核里。组成员资格或自动审核配置不等于测试批准；head 改变后重新批准。
  一期只审核 head 分支在同一仓库的 PR；fork PR 需要读取另一个仓库，超出 Agent token 的仓库范围，二期再定。
- **输出**：Agent 只产出结构化结果（总结 + 若干 `{path, line, side, severity, body}`）；控制面校验行号落在
  本次 diff 内，落不进的并入总结，再以 Agent 账号提交一次审核，`commit_id` 固定为被审核的 head SHA。
  `event` 一期固定为 `COMMENT`：不发 `APPROVED`，避免机器人批准被计入分支保护的“所需批准数”；不发
  `REQUEST_CHANGES`，避免在“被拒绝即阻止合并”的仓库里由机器人卡住合并。合并决定始终由人做出。
- **幂等与重审**：幂等键 `(repo, PR, head SHA, agent_id)`；head 有新提交后不自动重审（开启自动审核除外），
  再次请求时只审核新的 head，并在总结里写明对比的上次 SHA。过程不发评论（§8.2）。
- **跟进修改**：Agent 发起的 PR，人回复 `@agent-… 修改…` 走既有“同一分支续做”。人写的 PR，Agent 不向人的
  分支推送，只给审核意见；需要 Agent 动手时另开 issue 走正常流程。

| 备选 | 不采用的原因 |
| --- | --- |
| Forgejo 插件 | 上游没有服务端插件机制 |
| Actions 工作流里调用 AI CLI 审核 | 模型凭据要放进 Actions secret，workflow 在仓库内可被写权限者修改，fork PR 的 secret 处理复杂，授权与预算不经 §6；与 §5.4 不用 Actions 的理由相同 |
| 独立部署的第三方审核机器人 | 需要另一套模型凭据、Forgejo token、权限和预算记录，重复 `ai_agent` 已有能力 |

## 4. 身份与凭据

### 4.1 身份与标识的分工

| 对象 | 标识与示例 | 边界 |
| --- | --- | --- |
| Agent CLI 类型 | `runtime_id: codex / claude_code / pi` | 适配器、固定 CLI 版本和镜像、协议与可用能力；不保存某个账号的登录态 |
| 模型账号配置 | `account_ref: openai-personal`，显示 `xx@gmail.com`；或 `test-api`，显示 `test.api` | 一个明确的模型服务商、账号/组织/项目与凭据归属；邮箱或 API 别名是显示标签，不是认证材料 |
| 可控制 Agent 实例 | `agent_id: codex-personal` → `(codex, openai-personal)` | 选择、启停、授权、排队、会话与审计的基本单位；同一部署内该组合唯一 |
| Forgejo 机器人账号 | `forgejo_account: agent-codex-personal` | 评论、指派、commit 与工时归属；由该 Agent 实例拥有，不等同于模型账号 |

`agent_id` 是稳定的不透明标识，只允许适合目录、标签和账号派生的短名称，显示为
`<CLI>(<account_label>)`。显示名可改，邮箱不可当主键；密钥轮换不改身份。更换 CLI 或实际账号要创建
新实例，不能把旧会话与旧审计悄悄记到另一个账号名下。模型和思考强度是实例内的运行参数。

同一真实账号若供不同 CLI 使用，`account_ref` 应指向同一额度归属，不能通过别名拆分绕过限额；不自动
识别邮箱、不自动合并账号、不复制其他实例的凭据。首期无需独立账号管理服务。

### 4.2 Forgejo 17.0.1 身份引导与凭据边界

目标每个实例一个机器人账号 `agent-<agent_id>`。17.0.1 的管理端点接受站点管理员的口令或带 admin scope 的 API token；
当前实现沿用 Hook 发放的管理员口令调用管理端点、不再用 `Sudo`；改用独立管理员 API token 仍是可选改进，需另定其发放与轮换。

1. `POST /admin/users` 建机器人账号（不授管理员角色），用部署管理身份准备仓库权限。
2. 为目标仓库授最小 collaborator 权限；讨论读取与评论、文档/代码发布分别匹配需要的仓库权限。
3. `POST /admin/users/{u}/tokens` 发 token，传 `name`、`scopes` 与 `repositories: [{owner, name}]`。
4. 轮换用新代次名字；持久保存成功后吊销旧 token，使用 `DELETE /admin/users/{u}/tokens/{token}`。

| 用途 | 17.0.1 目标边界 | 当前缺口 |
| --- | --- | --- |
| 身份/token、系统 webhook | 管理员凭据只在控制面，单独审计 | `forgejo.go` 已改用管理端 token 路径（口令认证、无 Sudo），未对真实 17.0.1 实测 |
| 授权读取 | 仓库权限经 Forgejo API 查询；Agent 单一使用组直接以只读 LDAPS 绑定读 Samba DC（§6.2），不再借 Sudo 读用户 team | `permissions.go` 已改为同时核对仓库访问和固定身份；`directory.go` 查使用组。部署配置、可信认证源与实际链路仍未接；R-008 允许用途只含仓库权限查询 |
| issue 回写 | 每 Agent 的仓库限定 issue token | TokenSink 与交互分发未接 |
| 文档/模板配置发布 | 控制面持有仓库限定 write:repository 凭据，按授权校验允许路径 | 参数 scope 不能限制目录，必须由程序检查；配置 PR 尚未接通 |
| 执行代码发布 | §5.6.1 已确认由控制面统一发布任务分支/PR；CLI 仅改本地文件 | R-039 已改写为 CLI 不持有 Git 写凭据，与 R-077 一致；代码尚未接通 |
| 模型认证 | 每实例引用 credential_id，按 §5.5.1 注入/刷新 | 不使用 Forgejo token，不由 Forgejo 管理员创建模型账号 |

SSH key 是账号级身份，不受某个 HTTP token 的 repositories 限制；没有明确需要就不为统一发布方案
新增执行写 key。17.0.1 的 scope/最小角色、轮换故障与禁交互登录兼容性仍待真实镜像验证。
15.0.7 的旧探针结论保留在要求 §15；不能复制成 17.0.1 的通过记录。

## 5. 架构

### 5.1 组件

```text
┌──────────────────────────── ANAS deployment ─────────────────────────────┐
│ traefik ──▶ anas_forgejo   issue / label / comment / PR / Projects        │
│               │      ▲                                                    │
│    系统 webhook│      │ REST（各 Agent 的受限 token）                      │
│               ▼      │                                                    │
│ traefik ──▶ anas_ai_agent                                                 │
│      ├── ingress   验签 → inbox → 202                                     │
│      ├── policy    §6 授权判定（deny by default）                          │
│      ├── orchestr. 状态机 / 组队 / 计划 / 预算 / 租约 / 记录                │
│      ├── runtime catalogue + agents（CLI 能力 / CLI+账号实例）             │
│      └── outbox    评论 / 状态评论 / 标签 / 反应 / 附件                    │
│      ├── PostgreSQL（inbox/policy/plan/job/run_event/usage）               │
│      ├── DATA_PATH/ai_agent（必要产物、结果包）                            │
│      └── compute 租约（apply 时由 incus Provider 交付）──直连──▶ Incus 宿主  │
└───────────────────────────────┬──────────────────────────────────────────┘
                                ▼
   每个 Agent 一个受管 LXC 容器：一次原生登录 + 多项目并发
   Codex：一个 app-server、多 thread；Claude / Pi：各作业独立 CLI 进程
   每作业独立 clone / 会话绑定 / 任务分支；认证卷仅挂这个 Agent 容器
   容器不持有 Git 写凭据；/stop 只取消指定作业，不停止共享容器
```

图示是目标组件关系。已确定的边界：Forgejo 管理与写凭据只在控制面，发布由控制面完成（§5.6.1）；
模型登录材料由对应 Agent 容器内的原生运行时使用和刷新（§5.5）；不承诺对同容器项目代码保密。

### 5.2 执行面 Provider

`compute` Contract **交付的是围栏，不是实例**：`anas apply` 时由 `incus` Provider 执行 `ensure`，交出
一个受限 project、Provider 侧强制的配额、固定镜像 allowlist 与一张只绑定该 project 的受限客户端证书；
Contract 只有 `ensure`、`inspect`、`revoke` 三个操作。实例的 `create`/`start`/`exec`/`delete` **不是**
Contract operation，而是消费者在租约边界内经 `internal/computeclient` **直连** Incus daemon 驱动的
运行时行为——Contract operation 只能在 apply 时以 `docker compose run --rm` 冷启动执行，既承载不了
per-job 的热路径，也没有可用于注入 Secret 的 stdin 流。

因此本方案的执行面分两层：apply 时由 Runner 为 `ai_agent` 供给一份 compute 租约（与 Forgejo Actions
各自独立的 project 与证书）；编排器用租约维护 Agent 容器，作业在该容器内并发运行，结束后清理作业目录。
现有 `ExecStdin` 不是双向流协议，也没有作业级 guest 终止确认；接入原生 RPC 与取消仍有缺口（§5.6.2）。范围与验收见[要求](../../../../dev-docs/requirements/incus-module.md)与[计划](../../../../dev-docs/plans/incus-module.md)。

### 5.3 容器边界

一期固定每 Agent 一个受管系统容器，复用 `incus_container`、镜像 fingerprint、租约、配额和网络策略。
同容器内不同项目共享 OS 用户、进程和账号配置，允许并发；没有项目间保密或防篡改保证。不同 Agent
不得共用可写 HOME、认证卷或工作目录。Incus project 仍按 Resource/租约划分，不为每个 Git 仓库再建一个。

容器与宿主共享内核；不得挂管理 socket、宿主 HOME 或任意宿主路径。compute 已有 VM 能力保留，但不增加
一期“按项目自动切换 VM/容器”的策略或第二套工作实例生命周期；唯一例外是无凭据、无会话的一次性验证实例
（§5.6.4）。需要项目安全隔离时另行评审边界。

### 5.4 执行后端：自建实例 vs Forgejo Actions

| 后端 | 做法 | 取舍 |
| --- | --- | --- |
| `compute`（默认） | 控制面维护每 Agent 一个容器，在其中调度独立作业 | 队列、预算、租约、取消、夜间窗口由控制面掌控；日志进 ANAS 记录体系 |
| `actions`（可选） | `workflow_dispatch` 派发仓库内固定 workflow，复用既有 Runner | 复用已有隔离与日志 UI；但 workflow 文件在仓库里，有写权限者可改它运行什么，Actions secrets 暴露面大，调度与取消语义弱 |

首期只做 `compute`。要开 `actions` 必须同时满足：只派发默认分支上的 workflow、默认分支受保护、
模型凭据不以 Actions secret 形式存在。

### 5.5 CLI 目录与 Agent 实例注册表（目标模型）

复用现有控制面配置加载，分成两种记录，避免为每个账号复制一份 CLI 实现：

| 记录 | 主要字段 | 谁消费 |
| --- | --- | --- |
| `runtimes` | `runtime_id`、`adapter`、`runtime_image`、`cli_version`、协议/认证/会话/模型能力 | 适配器选择与 preflight；同一 CLI 可被多个实例复用 |
| `agents` | `agent_id`、`runtime_id`、`account_ref`、`account_label`、`provider`、`credential_id`、`auth_mode`、`forgejo_account`、模型策略、并发/预算、状态 | 模板、指派、授权、调度、会话与审计 |

**配置示意，当前不可执行**，不是 `module.yml` 已支持的参数，也不新增一个配置服务：

```yaml
agents:
  - agent_id: codex-personal
    runtime_id: codex
    account_ref: openai-personal
    account_label: xx@gmail.com
    provider: openai
    auth_mode: session_file
    credential_id: ai_agent.codex_personal_auth
    forgejo_account: agent-codex-personal
  - agent_id: codex-work
    runtime_id: codex
    account_ref: openai-work-project
    account_label: work.api
    provider: openai
    auth_mode: api_key
    credential_id: ai_agent.codex_work_key
    forgejo_account: agent-codex-work
  - agent_id: pi-test
    runtime_id: pi
    account_ref: test-api-project
    account_label: test.api
    provider: openai
    auth_mode: api_key
    credential_id: ai_agent.pi_test_key
    forgejo_account: agent-pi-test
```

`pi(test.api)` 中 `test.api` 是管理员给账号配置起的别名；`provider` 单独确定请求发送到哪个服务商，
不能把 Pi 当成模型服务商，也不能推导出一个名叫 `pi-1` 的模型。API 配置如包含代理地址，地址与目标
provider 一起由部署配置固定，不接受 issue 指定任意凭据发送地址。

新增同 CLI 的账号只新增 `agents` 记录和凭据引用；新增 CLI 类型才需要 adapter、CLI 目录条目与固定
镜像。Agent 是逻辑身份，一期映射到一个可闲置停止的常驻容器；同一容器可服务多个项目/issue，
会话各自独立，活跃作业数量受 Agent、账号和宿主限额约束。容器在运行不等于模型一直调用或 token 永不过期。

有效模型集合 = CLI/版本支持 ∩ 当前 provider/账号可用 ∩ 部署与仓库允许。
思考强度按实际 CLI + 模型的原生取值验证；无此能力才省略字段。状态评论与审计记录生效值，不写标签。
不能把注册表硬编码的版本、模型名或“Pi 无思考强度”当成实测事实。

### 5.5.1 模型认证与运行目录

模型账号认证和 Forgejo 身份引导分开。沿用 `R-070` 的三种凭据形态，但每种 CLI 只启用已验证的组合：

| 形态 | 管理边界 |
| --- | --- |
| `api_key` | `credential_id` 引用 Secret Store；不回显导入，不写入 Git、issue 或部署 manifest |
| `session_file` | 只将所选账号的认证文件写入受限认证卷，Secret Store 保留引用；不照搬整个 HOME 或 CLI 对话缓存 |
| `oauth` | 通过上游支持的渠道授权；文件认证持久卷保存刷新后的材料，同 credential 通过原生互斥协调刷新，失效重新登录；不托管账号口令 |

`agent-credential set/import/status/rotate --agent <agent_id>`、`agent-preflight --agent <agent_id>`
均是**当前不可执行**的目标接口。状态只显示凭据存在性、版本、已知有效期与错误；上游未提供有效期时
显示“未知”，不虚构倒计时。确认认证失效时阻止引用该凭据的实例继续派发并说明，不切换到同 CLI 的另一个账号。

同一 Agent 的进程使用该 Agent 的原生认证来源；不同项目使用独立工作目录和明确的会话 ID/路径。
共享账号配置/HOME 是一期已接受的边界，不再要求每个项目单独登录、复制凭据或独立 HOME。适配器仍清除
会覆盖所选账号的其他 provider key；项目不能通过 ANAS 接口改派账号。参数只传路径/非敏感配置，不传秘密值。

API key 沿用 Secret Store；文件认证仅有一份权威可变材料，保存在只挂该 Agent 容器的认证卷，不与 Secret Store
双向同步。Codex 共享一个进程内认证管理器，Pi 使用原生跨进程文件锁；Claude 原生并发缓存需实测（§5.5.5）。
一卷一实例限制无需放宽，卷内有多个受协调进程不等于允许多个容器同时挂卷。认证文件与 CLI 缓存分离仍待验证，
详见[持久化设计](persistence-and-recovery.md)。模式 2 保留提案；不新增认证容器、token 分发器或刷新服务。

2026-10-09 官方资料复核（只证明上游机制存在，**不代表本仓库固定 CLI 镜像已验收**）：

| CLI | 官方机制与限制 | 接入含义 |
| --- | --- | --- |
| Codex | 认证缓存可用文件或系统凭据库；文件模式在 `CODEX_HOME` 下，支持 ChatGPT 登录或 API key。[认证文档](https://learn.chatgpt.com/docs/auth) | 明确认证存储方式与实例目录；不能假定隔离目录自动隔离系统凭据库 |
| Claude Code | `CLAUDE_CONFIG_DIR` 支持分别保存多账号配置；某些无 API key 的 Console 登录保存在目录外。[认证文档](https://code.claude.com/docs/en/authentication) | 按认证方式验证隔离，不能只改一个目录变量就宣布多账号安全 |
| Pi coding agent | 有 CLI/RPC、会话和思考强度；可覆盖配置目录。核心不内置 MCP，需要扩展。[上游 README](https://github.com/earendil-works/pi/tree/main/packages/coding-agent) | 使用 coding agent 适配器；模型与认证来自所选 provider，不沿用 `http_sdk`/`pi-1` 的未经验证描述 |

### 5.5.2 控制、调度与历史记录

- **启停和故障按实例处理**：`enabled` 允许派发；`disabled` 不接新任务；认证失败为 `circuit_open`。
  停用后在途任务必须可显式取消，按 §5.6.2 只中断指定作业；一个 Agent 容器故障会影响其全部项目，
  但不让同 CLI
  的其他独立账号停用。CLI 镜像/协议损坏才影响引用该版本的实例。
- **容量按实例与账号一起核算**：先遵守仓库/主机上限，再检查 Agent 并发、账号共享额度和预算。
  同账号跨 CLI 共享上限时按 `account_ref` 合计，不自动“借用”别的账号；这是现有 `R-070` 席位调度
  在多实例模型下的归属，不增加独立调度服务。
- **选择与审计按实例，使用权统一**：使用组成员可以选择全部启用的 Agent；不生成 `agent_id` 或 runtime 专用权限组。
  旧动作/实例组不自动折算成新组成员，由管理员显式确认可信操作员名单；入组意味着可使用以后新增且启用的 Agent。
  具体组名需在落地时验证目录/Forgejo 长度和字符限制；邮箱不进入组名。
- **会话和历史不换身份**：会话、评论来源、作业、用量保存 `agent_id`，运行时、账号引用、凭据版本和
  模型保存本次运行快照。凭据明文不进快照。停用不删除历史；显示名修改不重建会话；换账号创建新实例。
- **默认与显式选择分开**：未选择可用部署默认；显式指定的账号不可用则等待或拒绝，不能按同 CLI
  或相近显示名改派。空白 issue 的普通讨论仍遵守 `R-068`，不会因有默认 Agent 就自动介入。

### 5.5.3 同账号多项目与登录范围

**2026-10-15 已确认：每 Agent 一个容器，一期不做项目隔离，同一 Agent 必须支持多项目并发；未实现。**
这替代此前每仓库讨论容器、每作业执行实例与跨项目 HOME 隔离的方案。这里“项目”指 Git/Forgejo 仓库，
不等同于 ChatGPT 网页 Project 或 Incus project。浏览器已登录不等于服务器 CLI 已授权，仍走 CLI 的官方登录入口。

管理员为每个 `CLI + account_ref` Agent 完成一次登录，获准项目/用户通过 ANAS 调用，不要求逐项目或逐用户
重复登录模型账号。ANAS 用户仍经 OIDC 登录；目录组、仓库权限、人工批准和费用归属保持原有判定。
账号、凭据和作业分别计数：多个项目不产生额外额度；同一真实账号跨 CLI 使用时按 `account_ref` 合计上限，
不伪造账号别名绕过配额。一次登录允许正常刷新，撤销或刷新材料失效仍需管理员重新授权。

```text
Agent codex-personal / 一个模型账号 / 一个认证卷 / 一个容器
  └─ 一个 Codex app-server，共享原生 AuthManager
       ├─ 仓库 A / issue 12 / thread A / job A1 的工作目录
       └─ 仓库 B / issue 34 / thread B / job B1 的工作目录（与 A 并发）
Agent pi-test / 另一个模型账号 / 另一个认证卷 / 另一个容器
  ├─ 仓库 A / 独立 Pi RPC 进程与 session
  └─ 仓库 B / 独立 Pi RPC 进程与 session（原生文件锁协调刷新）
```

工作目录、thread/session、任务分支和事件归属分开，防止程序误接上下文；**不是项目权限边界**。
任一项目代码可能读取同容器账号材料、访问其他项目文件/进程，因此只接纳能够共享这一信任范围的项目。
不持久化整个 HOME，不向容器发 Git 写凭据；发布仍校验仓库、授权、批准版本与文件范围。

管理员配置权与模型服务商允许的使用范围分别判断。单人跨项目并发的技术能力不能推导为任意多人共享个人
订阅的许可；已有使用范围研究见 §5.5.4。当前不建设条款判定器，也不新增仓库 × 账号授权矩阵。

### 5.5.4 原生调用与 CLIProxyAPI（2026-10-14 评审）

模式 1 是管理员管理账号，实例通过已支持的官方认证入口调用；模式 2 在相同管理方式下增加
CLIProxyAPI，由它保存上游认证并向 Codex / Claude Code / Pi 提供兼容模型 API。代理只处理模型流量，
本地读写代码、执行工具、上下文选择与 Git 发布仍属于 CLI 和 ANAS，不能靠换 base URL 完成项目隔离。
`runtime_id` 与实际模型/provider 分开记录，例如 Pi 调用 ChatGPT 账号仍是 `pi + 该账号`；代理路由不能
把显式选定的 `account_ref` 偷换为账号池中的任意账号。

**同日后续决定：用户选择模式 1 继续设计；CLIProxyAPI 保留提案，不进入当前实现范围。**
官方 API 凭据的直接接入优先复用现有 Secret Store、compute 与授权机制；如果必须让长期凭据完全离开
执行实例，再比较现成代理，避免自己实现多家协议转换。具体风险和简化路径见
[集中账号与 CLIProxyAPI 研究](../research/central-accounts-and-cliproxyapi.md)。

本轮关键发现：Claude 官方对第三方托管订阅凭据/转供有明确限制；ChatGPT 的官方授权流程不能视作
通用多人订阅网关许可。CLIProxyAPI 基础入口 key 认证不是 ANAS 项目授权，轮换/故障改派与固定账号身份
冲突，关闭普通请求日志也不能直接保证正文不落盘。上述是来源核对与设计缺口，未进行部署安全验收。

项目权限、预算和取消继续只有 ANAS 一个判定来源；代理若被采用，只执行受信调用绑定并负责上游协议与
刷新。是否复用单账号代理进程，或经控制面为请求固定账号，留待能力核验；不先建多租户网关、账号池、
另一套预算数据库或代理与 Secret Store 的双向凭据同步。代理不可用时等待/失败，不静默切回共享订阅文件。

引入共享代理的复杂度为**高**：新增常驻依赖、流式协议、固定账号路由、调用范围、取消与备份恢复问题。
较简单的直接注入仍有凭据暴露给仓库代码的代价。当前只记录比较；模式 2 未选定，也未获实施授权。

### 5.5.5 模式 1：原生登录、并发刷新与失效恢复

**容器可以像 Mac 的多个终端一样运行多个 CLI。** 现在采用同一 Agent 容器共享原生账号状态，取消了跨容器
分发/同步登录文件的问题。仍要处理同一凭据的刷新竞争、共享进程故障，以及只取消某个任务；这些不由容器
自动解决。下表是固定版源码/官方记录支持的接入方向，真实 Linux 容器并发和恢复尚未验收。

| CLI | 一次登录与并发方式 | 刷新协调与限制 |
| --- | --- | --- |
| Codex `0.162.1` | 每 Agent 只启动一个原生 `codex app-server`；通过公开 `account/login/start` 的 `chatgpt` / `chatgptDeviceCode` 登录；每项目/issue 独立 thread 与 cwd，多 thread 并发 | 固定源码把同一个 `Arc<AuthManager>` 传给各 thread；认证管理器持有刷新信号量，重读/刷新/写回走原生实现。不要再开第二个共享文件的 Codex 进程刷新；进程崩溃影响该 Agent 全部 thread |
| Claude Code `2.1.287` | 管理员在该 Agent 容器原生登录；各作业独立 CLI 进程与显式 session，使用同一 Agent 的 Linux 认证缓存 | 固定 tag 的 changelog 已包含并发会话刷新与凭据覆盖修复，因此不再把“文件路径必串行”作为结论；闭源原生二进制的实际锁、过期竞争和信号清理尚未验收 |
| Pi `1.2.0` | 原生登录所选 provider；同一 Agent 的 `PI_CODING_AGENT_DIR` 对进程可写，各作业独立 RPC 进程、cwd 和 `--session <绝对路径>` | `FileAuthStorageBackend` 用 `proper-lockfile`；刷新在锁内重读并检查有效期后执行并保存。仅刷新事务串行，模型请求并发；锁目录也必须可写 |

Codex 公共托管登录与 `chatgptAuthTokens` 不同：后者在固定源码中标为内部使用、不得使用，本设计排除。
共享一个 app-server 的源码依据与取消缺口见[研究 §9](../research/central-accounts-and-cliproxyapi.md)；
[官方 app-server 文档](https://learn.chatgpt.com/docs/app-server)提供托管登录、thread 与 turn 接口。
Codex 的多独立 runner 共用可刷新文件仍不作为方案，不能把同进程互斥扩张成跨进程锁。

#### 最小生命周期

1. **登录**：控制面暂停该 Agent 派发；首次由管理员完成官方授权，认证材料只写对应受管卷。Codex 通过
   现有 app-server 的账户接口登录；Claude/Pi 的管理登录须先排空该 Agent 的工作进程，避免登录/退出与刷新竞争。
   核对账号绑定后开放派发，不能沿用容器里偶然发现的其他账号。
2. **并发**：按 `(agent_id, repo_id, issue, job_id)` 固定工作目录与运行句柄。Codex 分 thread；Claude/Pi 分进程。
   同一 issue 回合串行，不提前把后续评论送入 CLI 内部队列；其他项目可同时运行。原生认证负责正常续期，
   ANAS 不解析复制 token 或模拟 OAuth 请求，不按每个作业再创建认证所有者。
3. **刷新**：允许原生路径写回唯一认证文件；不用只读挂载或给每进程复制一份种子文件。Pi 刷新开始后会使用
   独立的 15 秒时限完成保存，取消作业时给原生刷新收尾机会；不能为停模型先强杀刷新者再宣称材料已保存。
   CLI 文件写入不都具备原子替换，崩溃后可能损坏；不承诺旧备份 token 仍有效。
4. **停止一个任务**：走 §5.6.2；不执行 logout、不删认证文件、不重启 app-server/容器，也不撤销共用上游 token。
   只停止该任务的新调用/工具并撤销它在 ANAS 的发布资格。服务商已接受的请求可能仍计费，不能倒回用量。
5. **账号维护**：更换登录、退出、镜像升级、容器重建和备份停写是 Agent 级操作；停止新派发并排空所有项目，
   确认原生进程与刷新退出，再停容器/处理卷。不能把它们作为单作业 `/stop` 的兜底。

“只有一个容器”不能自动保证只有一个刷新者：Codex 必须避免另开 `codex exec`/交互 CLI 共用该 auth；
Pi 可有多个遵守同一原生锁的进程；Claude 按固定版本完成并发测试后启用。管理员直接终端维护也须受同一个
Agent 维护状态约束。不同逻辑 Agent 不同时使用同一份可刷新的登录材料，避免跨容器竞争。

#### 登录失效与重启续接

- 429/限流、网络超时和服务端暂时故障按原有有界重试与账号限额处理，不直接判“登录失效”。
- 认证错误先让原生机制完成它支持的刷新/重读；明确撤销、刷新失败或凭据损坏后，对引用该 credential 的
  Agent 阻止新派发并标记需要重登，其他独立账号继续。不要反复重启撞登录，也不切换账号或静默改用付费 API。
- 记录受影响 job 的状态和已确认检查点；一个请求出错不代表其他任务已经停止，状态须逐个对账。重新登录
  后核对实际账号；账号变更不能沿用旧 Agent 身份、批准与上下文。
- 进程/容器重启后，优先按明确 thread/session ID 续接；不使用“最近一次会话”自动选择，不重放原始 `/stop`
  评论。缓存丢失时按完整 issue/评论输入、数据库正常消息、Git 和产物引用重建，符合 R-054；无需备份整个 CLI HOME。
- 恢复前核对 PR/提交等外部副作用、授权、预算和最新批准。因 `/stop` 暂停的任务不能因重新登录或容器重启自动恢复。
  原生 turn 中断记录是运行事实，可以保留；原控制评论及尾文始终不进入模型上下文。

只要某个 CLI 的原生并发刷新仍未验证，该组合就保持未就绪；**不能把全部作业串行化当成 R-049 已完成**。
API key、Claude `setup-token` 等官方 token 入口仍可由管理员显式选择，但不是用户未确认的计费/认证降级。
本节局部复杂度为**中等**：复用原生运行时、现有队列/状态与受管卷；删除自建 token 分发、双份登录材料和专用刷新服务。

### 5.5.6 固定版本、认证来源与验证边界

沿用 2026-10-14 最新稳定版核验选定的**具体设计版本**；2026-10-15 复核这些固定版本的原生登录与取消，
不把“最新”当成自动升级策略，也不把上游主分支能力倒推到已安装版本。

| 包 / 固定版本 | 版本依据 | 当前接法 |
| --- | --- | --- |
| `@openai/codex@0.162.1` | 官方 `rust-v0.162.1` release 与源码 | 单 app-server 托管登录、多 thread，共享进程内刷新锁 |
| `@anthropic-ai/claude-code@2.1.287` | 官方 `stable` 通道；核验时 latest 为 `2.1.296` | 原生登录缓存、多进程；并发修复有发布记录，Linux 实测待做 |
| `@earendil-works/pi-coding-agent@1.2.0` | 官方迁移后的包与 `v1.2.0` 源码 | 原生登录、多 RPC 进程，原生文件锁；不沿用旧 `@mariozechner` 包结论 |

实际 `registry.go` 仍为 Codex `0.48.0`、Claude Code `2.4.0`、Pi `0.9.0`，只声明 `api_key`；镜像没有升级，
执行 consumer 未接。本轮不登录账号、不请求模型、不用文档通过冒充真实并发验收。固定制品摘要见研究 §8/配套计划 §24。

“静态 API key”来自服务商开发者平台/组织项目，例如 OpenAI API 项目或 Anthropic Console，采用对应的 API
计费；不是从 ChatGPT/Claude 浏览器登录自动生成，也不是 ANAS 自造。Pi 使用所选 provider 的凭据。
Claude 官方 `setup-token` 得到的是长期 OAuth token，通过 `CLAUDE_CODE_OAUTH_TOKEN` 使用，需过期后重新生成；
它不同于原生登录的自动刷新缓存，也不同于 API key。既有 Secret Store 可以保存这些显式选择的静态秘密。

一期不再需要“常驻登录容器 + 多个任务容器只读挂目录”：工作直接在该 Agent 容器内运行，只有它挂认证卷。
原生认证按上述规则可写；只读完整 OAuth 文件既暴露 refresh token，也可能让刷新成功后保存失败。
不扩展 `readonly/shared` 卷字段，不为此新增登录 sidecar、热更新 token 文件或跨容器同步。

认证白名单仍须按固定版本验证：Codex `CODEX_HOME/auth.json`、Claude Linux 认证缓存、Pi
`PI_CODING_AGENT_DIR/auth.json` 均与其他 CLI 状态共处配置目录。目录变量不等于只移动认证文件；不得直接
持久化整个 HOME 来绕过 R-095。单文件 bind/symlink 对首次创建、写回、rename、logout、重启的兼容性仍是
持久化验证项；没有验证的映射不得标为已支持，也不先建文件同步器。

### 5.6 每 Agent 一个容器与作业生命周期

**一期已确认（2026-10-15），未实现。** 每个 `agent_id` 维护一个受管容器和该 Agent 的认证卷，讨论、计划、
执行都在其中；有活跃作业时保持运行，正常维护停止须先保存所有任务进度；全空闲也要检查待保存成果，
确认后才可停止，升级/重建按 Agent 维护处理（§5.6.3）。容器身份与账号身份分开，
重建不产生新 Agent。每个 Agent 内至少能让两个不同项目同时工作，限额可配置；同一 issue 仍串行。

| 对象 | 最小归属与清理 |
| --- | --- |
| 容器/认证配置 | 每 Agent 一份；认证卷唯一挂载者，不按项目复制；账号维护影响该 Agent 全部项目 |
| 工作区 | 每 job 独立 fresh clone，例如 `/work/<job_id>/repo`；不共享可写 `.git`，不另建裸仓库缓存框架 |
| 会话 | 显式绑定 `(agent_id, repo_id, issue)` 与 CLI thread/session；每次 job 记录实际句柄、cwd、基线和运行代次 |
| 运行进程 | Codex 共享 app-server 按 thread 调度；Claude/Pi 独立作业进程；不能依赖进程名猜目标 |
| 清理 | 任务确认停止且必要成果保存后，只删除该 job 的临时目录；不注销账号、不删除卷、不停止其他项目 |

讨论/计划回合读取代码并修改允许的文档，控制面提交文档分支/PR；构建、测试和非文档修改仍需要具体任务的执行批准。
使用组成员资格或容器共享均不替代具体任务批准。旧 `workspace_scope: repo|job` 不表达新目标，已于 2026-11-22 删除；
Agent 归属实现前不另设替代配置项，避免使人误以为可用。

自定义分支重名时拒绝第二个活跃所有者；结果移交时固定 job 与树摘要。共享容器内其他项目可能修改工作文件，
发布仍检查授权与结果树，不能宣称这些检查提供项目安全隔离。2026-10-23 用户明确选择 R-065 的发布边界：
控制面按批准时冻结范围核对整份 diff，覆盖新增/修改/删除及重命名两端；规范化路径并拒绝路径逃逸或无法安全解析的结果。
发现越界即拒绝整份发布并报告路径，不静默删文件后发布；R-071 仍要求验证与发布的树完全相同。
不承诺在共享容器内阻止任意 shell 越界写入，项目互相读取/修改的风险仍属于已确认的共享信任范围。

同一 Agent 容器或 Codex app-server 崩溃会影响多个项目，这是共享形态的代价；进程退出、正常取消、账号失效
分别记录，不把所有受影响作业都标成功或取消。接管沿用既有 PostgreSQL 和队列边界，补持久作业归属，先核对
旧运行者与外部副作用；当前 `Store` 尚无作业租约/检查点接口，不能当成已有接管能力。不另建调度服务。
所有恢复均以继续正确工作为准。

### 5.6.1 控制面统一发布（2026-10-12 确认；2026-10-16 增加验证实例与直接推送，未实施）

本节回答“Agent 写 worktree 后如何发布”。**统一发布指统一持有写凭据并执行受控的 Git/API 写操作，
不等于所有作业共用一个 worktree。** 默认走任务分支 + PR；2026-10-16 用户恢复“直接推送目标分支”作为
可选完成方式，条件与回退见 §5.6.5。两种方式都先经无凭据的验证实例复跑测试（§5.6.4），写凭据都只在控制面。

```mermaid
flowchart TD
  A[批准固定文档与代码基线 B] --> B[在 Agent 容器内准备独立作业目录]
  B --> C[Agent 在自己的工作目录修改并测试]
  C --> D[停止写入并导出结果及清单]
  D --> E[保存到 DATA_PATH 并核对摘要]
  E --> V[验证实例应用改动并复跑声明的测试]
  V -->|失败且未超轮数| R[验证报告作为新一轮输入交回同一作业]
  R --> C
  V -->|失败且轮数或预算用尽| W[发布任务分支 + WIP PR 附失败报告 等人处理]
  V -->|通过| F[控制面校验路径 授权 基线与树摘要]
  F -->|PR 方式| G[推送 ai 任务分支 创建或更新 PR]
  G --> H[人审核 可请 Agent 审核 后合并]
  F -->|直接推送且条件满足| P[按预期 SHA 快进推送目标分支]
  F -->|直接推送条件不满足| G
  F --> J[冲突或基线改变]
  J --> K[该任务工作目录处理冲突 重新验证与批准]
  K --> D
```

1. **准备**：控制面固定需求文档 commit、代码基线 `B`、Agent、范围、分支和完成方式，确认权限/预算；准备
   作业目录并检出 `B`。私有仓库如需读取凭据，只给作业期的仓库只读凭据；模型认证单独处理，不给 Git 写凭据。
2. **工作**：Agent 在自己的 worktree 写文件、运行项目测试并给出摘要。源码、`.git` 配置与测试输出均视为
   作业产物，不能让它们改变控制面行为。控制面不在有高权限凭据的进程里执行仓库测试或 hook。
3. **移交**：停止写入，导出从 `B` 到最终结果的文件变更（含删除、模式与二进制）及 manifest，记录 job、
   基线、路径、内容摘要、测试对应的树版本。持久保存到 DATA_PATH 后校验；未确认保存不得删除唯一副本。
   传输形式见下文“结果移交”；不把可能夹带 hooks/config 的整个工作目录当作可信仓库。
4. **验证**：在新建的验证实例里把保存的改动应用到 `B`，核对树摘要后运行仓库声明的测试与 lint（§5.6.4）。
   失败时报告交回同一作业继续修改，回到第 2 步；轮数或预算用尽则只能以 WIP PR 发布并等人处理。
5. **校验与提交**：控制面重新检查授权、审批版本、完成方式条件、禁改路径、大小和摘要。在独立、禁用 hooks
   与仓库自定义过滤器的发布环境，从可信基线构造提交；只允许改变获准路径，不运行产物中的程序。
   发布的树必须是验证通过的那棵树，不能拿旧基线或修改前的验证结果给新树背书。
6. **发布**：PR 方式检查远端分支预期 SHA，按已记录的 job/提交/PR 对账后推送 `ai/<issue>-<version>` 并
   创建/更新 PR；直接推送方式见 §5.6.5。响应丢失先查远端，不重做 commit 或另开 PR。
7. **合并与回收**：PR 合并由人按仓库审核规则完成，可先请 Agent 审核（§3.10）；创建 PR 不等于已合并。
   验证结束（通过或用尽）、运行数据已保留且任务进程停止后可回收作业目录，无需等 PR 合并；后续修改分配新的
   作业目录并读取已有任务分支和持久上下文，复用该 Agent 容器。

这个方案复杂度仍为**高**：需处理可信结果移交、发布校验、重试和冲突重跑。复用现有控制面、数据库与
Forgejo，不增加独立发布服务；同宿主的持久目录见 §5.7，不能因共用宿主就让控制面任意读取池内部目录。

#### 结果移交：把实例里的改动安全地交给控制面

实例没有 Git 写凭据，Agent 改完的文件此刻**只存在于实例根盘**。第 3—4 步要解决的是：控制面怎样把这份
改动取出来、确认它就是被测试过的那份、并且不被其中夹带的内容影响，再由自己提交。这是 P2 的前置项。

| 问题 | 风险 | 要求 |
| --- | --- | --- |
| 取不出来 | 现有 `ExecStdin` 只送入数据、丢弃输出，普通 exec 输出上限 4 MiB，没有结果读取接口 | 优先复用原生 RPC 已需要的受租约约束的流式 exec，经固定导出入口读取冻结结果；单独文件 API 留作流式方案不适用时的候选，不同时建设两条通道 |
| 内容不可信 | `.git/hooks`、`.git/config`、`.gitattributes` 过滤器、指向实例外的符号链接、`../` 路径、超大文件 | 只接收“改动”而不接收仓库目录；控制面在禁用 hooks/过滤器的环境处理，不执行其中任何程序 |
| 对不上号 | 测试跑的是一个树，发布的是另一个树；冲突修复后沿用旧测试结论 | 清单记录基线 `B`、结果树哈希与测试对应的树哈希，控制面重算后一致才提交 |
| 唯一副本 | 先删实例再发现保存失败，改动丢失 | 结果包先写入 `DATA_PATH/ai_agent/artifacts/<job_id>/` 并校验摘要，之后才可回收该作业目录 |

**推荐格式：二进制 patch + 清单**。导出必须包含本次成果中的未跟踪新文件，不得先按允许目录过滤以隐藏越界改动；仅执行
`git diff --binary --full-index B` 会漏掉它们，需先将这些文件纳入结果树，再生成相对 `B` 的完整 patch。另附清单：基线
`B`、每个文件的操作/路径/模式/大小/sha256、结果树哈希、测试命令与结果。控制面校验清单与 patch 头一致、
路径都在允许范围内后，在无凭据、`core.hooksPath` 指向空目录的临时仓库中，从 `B` 读入索引，用 `git apply --cached`
应用改动（不检出工作目录，因此不触发过滤器）并 `commit-tree`，重算树哈希与
清单比对，再推送任务分支。不选 `git bundle`：它会把实例生成的任意 Git 对象和提交元数据带进控制面；
不选只传文件包：会丢失删除、可执行位与符号链接等语义，需另造一套规则。

**接口收敛建议（2026-10-15，未实现）**：compute 只负责受控的字节流与 exec 状态，运行时 adapter 负责
原生回合/工具停止确认，控制面负责结果校验、落盘和数据库确认。结果导出可用镜像内固定的短命入口，复用
同一流式 exec 能力，**分别建立原生 CLI 控制会话和短命导出会话**，不将二进制产物混入 CLI 的 JSONL，
也不让导出阻塞中断消息或关闭共享 app-server 的 stdin。不能调用仓库提供的脚本；导出不调用模型、不持有
Git 写凭据、不新增常驻服务。命令入口
白名单、实例前缀、租约身份和秘密不进参数/日志的约束继续有效；stdout 为产物流，stderr 单独限额/脱敏，
不通过增大现有 4 MiB 缓冲或 base64 塞进 RPC 响应解决大文件。流式扩展及导出入口当前均不存在，须验证
背压、长度限制、断流重读同一冻结结果；一期不设计分块上传/续传协议，也不向消费者交付 Provider 管理身份。

固定版核验表明，**三家 CLI 的事件输出不能当作共同的文件导出协议**：

| 固定版本 | 原生能力及限制 | 本期接法 |
| --- | --- | --- |
| Codex 0.162.1 | `command/exec` 可不启动 turn 地执行程序，按 `processId` 发送 base64 字节增量；需核对 `capReached` 和最终退出响应，断开原连接会终止该命令。`fs/readFile` 是整文件 base64 响应，不是流式读取 | 原生流可作为比对/备选；不为 Codex 单独增加一条默认导出实现。该 `processId` 不能用来取消模型工具，也不是重连后可续传的句柄 |
| Claude Code 2.1.287 | `--output-format stream-json` 输出模型/工具消息；当前官方资料没有建立该固定 CLI 的通用、完整二进制文件导出契约。云端/Remote Control 文件上传属于其他工作流 | 从工作目录走固定导出入口，不要求模型输出 patch，不把会话 transcript 当结果包 |
| Pi 1.2.0 | RPC `bash` 的输出合并 stdout/stderr、文本解码和清洗，最终结果可截断；`fullOutputPath` 仍是清洗后的日志。`export_html` 导出会话 HTML，只返回路径 | 不用 bash 事件/HTML 保存文件字节；`excludeFromContext` 也不会把文本流变成字节流 |

Incus 的非交互 exec 使用分离的 stdin/stdout/stderr 管道，可复用为共同传输候选；显式禁用 PTY，固定入口、
cwd 与执行身份，调用不经过仓库 shell。导出命令退出成功、字节流读完、清单摘要吻合三者缺一不可。
流断开后的任务退出确认和文件重读仍分别处理，不推定杀宿主客户端就杀了 guest。证据与限制见
[固定版退出/导出核验 §10](../research/central-accounts-and-cliproxyapi.md)。

保存请求与回执、文件成功但数据库失败等边界统一见[持久化设计：结果保存接口](persistence-and-recovery.md#结果保存接口与失败重试)。
`orchestrator/artifacts.go` 当前是文档路径校验、Forgejo 文件提交和批准基线，不是这里的持久结果仓库；
复用的是既有发布设计和校验边界，不能把已有 `Artifact` 类型或 outbox 预留记录当作“已保存”。

#### 冲突由谁处理

| 情形 | 处理 |
| --- | --- |
| Agent 修改期间目标分支前进，任务分支仍基于 B | 旧批准失效，保存结果和新 head，暂停发布；重新冻结并批准后才整合、验证和发布，不自动用旧批准改发 PR |
| 任务分支被别人修改，或文件 API 的 SHA 不匹配 | 停止该次写入，返回差异和最新 SHA；不强推、不覆盖；在新的作业目录中整合后重新校验 |
| PR 与目标分支冲突 | 先冻结新基线并重新批准，再在该任务目录整合；出现语义/内容冲突则交 Agent 修复，不确定就请人决定。控制面不猜代码意图 |
| 已批准文档、代码基线或允许范围改变 | 按 R-028 重新冻结并批准；修复后重新运行测试，保存新的提交/树摘要 |
| 两个作业分别改同一文件 | 分别发各自任务分支；先合并的 PR 改变目标基线，另一个先重新批准再整合测试，不把两个结果直接覆盖到目标分支 |

PR 修复默认把目标分支 merge 到任务分支并追加修复提交，保留已发布历史，避免依赖强推。
`master` 是目标分支名的一种，不是统一发布的固定目的地；模板配置同样在合并到默认分支后才生效。

### 5.6.2 `/stop`：只取消指定任务

`/stop 后面的全部文本` 只触发程序动作，整条控制评论不进入增量/重建/摘要上下文，不调用模型确认（§3.1）。
按当前 issue 和已绑定 Agent/job 解析目标；可用明确 `@agent` 选择该 issue 的对应运行者，不从尾文猜目标。
目标不明确时由程序拒绝并给用法，不扩大到该 Agent 的其他项目。无活跃任务仍记录该 issue 的暂停意图，保留
普通待处理消息；有退出未确认/待保存记录时返回实际状态，不能仅凭内存队列为空回答已停止。重复投递幂等。

1. 原子记录停止意图、暂停该 issue 的后续消费、禁止该运行代次继续发布；已有普通评论保留为待处理，不清空
   持久记录。停止状态先持久化，再发运行时取消；迟到输出只能补审计/必要检查点，不能重新排队或发 PR。
2. 使用已绑定的 thread/turn 或进程句柄发送原生中断，不把 `/stop` 文字发送给模型，不以 Esc 键模拟通用协议。
3. 等待目标回合结束，并检查该任务启动的工具、后台命令和子代理。中断回执只表示一部分完成，不能直接把
   状态改为已停止。已在执行中的外部写操作先对账，停之前已发布的内容不自动撤回。
4. 仅在确认目标工作停止、必要结果保存/保存失败状态明确后，由程序更新状态评论。超时标记仍在停止/清理失败，
   阻止该任务续跑与发布并提示人工处理；不能自动杀共享容器或共享 app-server。紧急停整个 Agent 属独立维护动作。

| 固定版运行时 | 可复用机制 | 不能省略的检查 |
| --- | --- | --- |
| Codex | `turn/interrupt` 指定 thread/turn，观察该 turn 的终态；可评估“中断 → 最后订阅者退订 → 空闲卸载的 `thread/closed`”确认该运行时退出 | 启动期空 `turnId` 回执仅代表提交；重复中断已结束 turn 可报错，应查终态。退订回执不足，`thread/closed` 也须结合清理错误/工具证据；archive 超时仍可继续。后台终端接口仍为实验能力，不能用 `command/exec/terminate` 代替模型工具清理 |
| Claude Code | 每 job 独立 CLI；已证实 `stream-json` 事件模式，官方 SDK 可 interrupt 后排空旧回合结果；原生 `claude stop <id>` 面向后台会话 | 固定 CLI 的原始控制协议与工具退出尚未运行验证，不直接照抄 SDK 内部消息。后台会话管理不能当作任意 `-p` 进程取消接口，不为一个 stop 命令引入 daemon/自动唤醒；Esc、result 或父进程退出都不足以证明后台工具已停 |
| Pi | 默认后续输入留在 ANAS；原生队列非空时先 `clear_queue` 并保留消息，再 `abort`；活动 agent 等待 `agent_settled`/idle。手工 bash 另发 `abort_bash` 并等待原 bash 请求结束 | `agent_end` 不是最终稳定状态；`abort` 本身不清队列，`abort_bash` 只触发取消。原生 bash 用 SIGKILL 清理被跟踪的 POSIX 组，不能依赖 shell trap 保存成果；重建 session 的清理、脱离跟踪进程及扩展仍需验证 |

进程组是可复用的 OS 工具，不是绝对的子进程约束：工具可重新建 session；Codex 又在同进程里承载多个 thread。
先验证原生清理，不能用一个笼统的 `pkill`/容器 stop 满足 R-043。只有固定版原生能力不够时，再评审最小作业级
进程约束；例如 cgroup（内核记录一组进程）需要 guest 权限及启动归属配合，当前 ANAS 没有这项作业能力，
不把它包装为已有机制，也不先新增监督服务。

Codex 的最后订阅者卸载可作为**优先验证的原生路径**：不预送后续 turn，确认该任务空闲且没有其他订阅者，
退订后保留 app-server 连接观察 `thread/closed`。固定源码在卸载等待超过 10 秒后仅警告并继续等待，
不会因这个超时立即发送 closed；其 session shutdown 清理 exec manager/MCP/hooks。ANAS 仍执行自己的
有限等待，清理失败或状态未知时保持阻塞，不能调用 archive/revert 来伪造成功或回滚上下文。closed 只证明
相应运行循环已结束，不携带所有子代理/脱离跟踪进程的退出清单；正常与异常结束还需分别记录。
多订阅者、启动期中断、确认丢失及后台工具等具体场景见[计划 §28](../../dev-docs/plans/ai-agent.md)。

**当前缺口**：`TurnQueue.Interrupt` 仅取消 Go context 并清空内存队列；compute 的 `execRunner` 取消的是宿主
`incus exec` 客户端，不能证明 guest 工具已退出。`ExecStdin` 丢弃输出且不是双向长连接，尚不能承载原生 RPC
和退出确认。优先复用 Incus 原生 exec 流与既有 adapter 边界补齐；协议/超时验证前，R-043 不通过。

#### 退出确认与竞态（2026-10-15 评审，未实现）

复用作业记录保存停止意图、运行代次、原生句柄、退出观察和检查点引用；这些字段尚未接入持久 `Store`。
不另建通用流程引擎，也不把以下三个独立事实合并成一个“完成”状态：

| 事实 | 可以确认的证据 | 不能替代它的信号 |
| --- | --- | --- |
| 目标工作已停止 | 对应运行代次的回合及所启动工具/子代理均已停止；独立 CLI 的退出码另记，取消与正常完成分开 | 中断 ACK、宿主 `incus exec` 退出、连接断开、队列为空、线程退订、主进程退出但后台任务不明 |
| 必要进度已保存 | 冻结结果校验落盘且数据库检查点引用提交成功；原子确认规则见持久化设计 | 导出命令返回 0、文件只到临时目录、已创建 PR、outbox 已预留 |
| Agent 容器已停止 | 对该受管实例执行 `Inspect`，确认实际停止；实例丢失单列异常 | `Stop` 已发出/超时、入口文件存在、控制面进程退出 |

`/stop` 的确认由程序分步展示，例如“停止中”“工作已停止，进度待保存”“工作已停止，检查点已保存”。
保存失败不重新启动模型；退出未知不释放该运行的执行占用，也不启动同任务的新一代。保留待保存材料的
任务在确认退出后可释放执行并发位，但仍阻止它的目录回收和 Agent 正常停机；不因此暂停其他项目。

| 交错或故障 | 最小处理 |
| --- | --- |
| `/stop` 与入队/启动同时发生 | 持久暂停与派发认领串行校验；启动前再次核对运行代次和暂停标记。已开始的原生启动继续受该代停止意图约束，必须取消并确认，不能在启动窗口漏掉 |
| 停止与自然完成同时发生 | 已确认的工作/发布事实保留；停止意图暂停后续回合，不把成功副作用改写为未发生。旧代迟到输出只作观察/必要保存，不能覆盖新代状态 |
| 停止与 push/PR 同时发生 | 意图落库后拒绝新发布；已发出的请求可能完成，先按既有提交/分支/PR 标识查证，不承诺撤销在途网络操作。停止后的保存回执不授予发布权 |
| 模型调用 context 已取消 | 原生停止、退出观察和结果保存使用控制器持有的、有期限的清理 context，不复用已取消的任务 context；控制器关闭仍可中断它。超时留待对账，不启无期限后台 goroutine |
| 数据库故障，停止意图尚未落库 | 暂停本地新派发，尽力中断已知目标并明确“停止记录未确认”；数据库恢复前不宣称持久暂停成功、不清理唯一副本。重启后无法判定原运行/暂停原因时保持阻塞，先对账；不新建离线日志库 |
| 控制面重启，但 guest 可能还在执行 | 按容器/运行时启动代次和原生句柄查询旧工作，不能只查 PID 或直接再启动一份；原生状态无法确认则阻塞接管。仅可确认仍受控的同代运行可重新附着，恢复新执行前须确认旧运行退出 |

控制面生命周期结束、exec 流断开均不等于 guest 退出。`WaitForGuest` 目前只检查入口文件可执行，后续还要
经过运行时握手、账号与持久任务对账才允许派发。容器/CLI 自启动只能恢复服务，不能自行继续待办任务。
Codex 共享 app-server 的 exec 连接归 Agent 生命周期管理；取消一个 job 只发送目标 thread 控制，不能取消
整条连接的 context。导出会话另用有限清理 context，避免任务取消顺带关闭控制/结果读取通道。

### 5.6.3 容器停止后的进度恢复（一期必需，未实现）

容器停止再启动必须能继续正确工作，**只保留认证卷不够**。每个任务的必要未发布改动、Git 基线、阶段、
完成/待办记录、暂停原因与外部写操作记录必须保留。结构化记录进入既有数据库，文件变更/必要证据复用
DATA_PATH 中的结果包；完整 clone 和 CLI session 仍可重建，不保存进程内存或复制整个 HOME。

正常停止、重启、升级、根盘回收统一走“暂停该 Agent 派发 → 确认所有任务/刷新停止写入 → 保存各任务
检查点并确认 → 停容器”。保存或退出确认失败时阻止正常停机/重建，保留待保存工作目录；不能将“停止接单”
视为“进度已保存”。单任务 `/stop` 仍只影响目标任务，主动停止状态必须跨容器重启保留。

启动后逐任务先对账提交/PR 等副作用，核对账号、授权、批准、预算和排程，再使用明确的原生会话或从工作
记录重建。原先主动停止/暂停的任务不自动继续；维护/异常中断只在原授权及调度仍有效时再入队。缓存丢失不能
导致已确认保存的变更丢失，也不能把整个任务盲目从头重跑。

异常退出或强制停机只能从最近已确认的检查点恢复，未保存增量可能丢失，状态必须说明检查点和未确认部分。
这不削弱正常停止前保存的要求。完整字段、失败处理与场景表见[持久化设计：容器停止与工作进度恢复](persistence-and-recovery.md)。
R-054/R-092 负责恢复和保存，R-043/R-087 保留主动停止语义；本轮只补设计，不把恢复能力标为已实现。

### 5.6.4 验证实例与失败反馈（2026-10-16 确认，未实现）

Agent 在自己容器里跑的测试只是开发过程；**发布依据是验证实例的结果**。验证实例是一次性的受管容器：
与该作业 Agent 容器用同一镜像 fingerprint（工具链一致），但不挂认证卷、不启动 CLI、没有模型出网，只有
作业期的仓库只读凭据和依赖源 allowlist。它让“测试结果”对应要发布的那棵树，且测试中的不受信代码接触
不到模型账号。复用现有 compute 租约、配额和镜像 allowlist，不新增 Contract 或服务；生命周期只有
创建 → 运行 → 收集 → 删除，没有会话和凭据刷新。

**一次验证**

1. 用作业期只读凭据 clone `B`，经流式 exec 送入已保存的结果包（§5.6.1“结果移交”），应用后重算树摘要，
   与清单不一致即判为移交错误，不运行任何命令。
2. 运行命令取自**冻结基线 `B` 上的** `.anas-agent.yml`（`setup`、`test`、`lint`），但命令会执行待发布树里的
   文件；仅冻结 `npm test` 等字符串不能证明验证逻辑没有改变。控制面另检查验证规则变更（下述 R-100），
   结果和 PR 明确列出受影响的验证配置、入口/脚本与测试；退出码为 0 不代表原验收逻辑未被削弱。
3. 每条命令记录退出码、耗时和有界输出；仓库声明了 JUnit 等报告路径时解析出失败用例。完整日志存入
   `DATA_PATH/ai_agent/artifacts/<job_id>/verify/<轮次>/`，数据库记树摘要、结果与日志摘要。
4. 收集后删除验证实例。实例创建失败、超时、网络/镜像故障记为“验证环境故障”，有限重试后交人处理，
   **不当作代码失败反馈给 Agent**。

**失败后如何反馈给 Agent 继续修改**

| 步骤 | 做法 |
| --- | --- |
| 生成报告 | 程序生成固定格式的验证报告：轮次 `n/N`、树摘要、失败命令与退出码、失败用例名（可解析时）、每条失败命令输出的最后 200 行（不超过 16 KiB）、验证环境与 Agent 容器的已知差异（如出网限制） |
| 放入工作目录 | 完整日志写到该作业目录的 `/work/<job_id>/.anas/verify/<n>/`（仓库目录之外，不进入导出结果），Agent 可用自己的工具读全文 |
| 交回同一会话 | 作业目录和 thread/session 在验证结束前保留；控制面向**同一作业的会话**发起一个程序生成的回合（Codex 同一 thread 新 turn、Claude 按 session ID 续接、Pi 同一 RPC session），内容是报告与“修复后结束本轮”的固定说明 |
| 来源标注 | 报告进入模型上下文并写入工作记录，来源标为“验证报告”；其中的日志来自仓库代码，按不受信的工具输出处理，不是人的指令，也不改变授权 |
| 下一轮 | Agent 修改后结束回合 → 重新冻结、导出、保存（序号 +1）→ 新验证实例。Agent 认为是偶发失败时可不改代码直接结束回合，树不变则只复跑一次验证，同样计一轮 |
| 状态展示 | 状态评论显示“验证 2/3 未通过：`go test ./...`”；每轮不发新评论，失败用尽时发一条里程碑评论 |

**上限与收尾**：轮数上限 `verify_max_rounds`（默认 3，仓库可配），同时受预算（§3.4.1）和作业墙钟约束。
- 轮数/预算/墙钟用尽：停止循环且禁止直推；仅在成员资格、任务批准和发布条件仍有效、且没有停止意图时，
  可以发布 `WIP:` 草稿 PR，附最后一次报告并记验证失败；否则只保存结果和暂停原因。
- 主动 `/stop`、撤权或批准失效：只确认目标工具退出、保存必要结果与暂停原因，不创建/更新分支或 PR，
  不因停止而打“验证失败”标签。已在停止前发出的外部写请求先查证，不能假称已撤销。
- 人明确继续修复时才开启新一轮，重新核验授权、批准、基线与预算；重启不抹掉停止状态。
Agent 容器在循环中重启时，按 §5.6.3 从最近保存的结果包和工作记录恢复，验证报告一并重建进上下文。

**验证规则变更必须人工审核（R-100）**：冻结命令仍在待发布树中执行，不能把冻结字符串当成独立可信测试。
控制面按基线配置与仓库已知验证入口检查 `.anas-agent.yml`、CI 配置、构建/测试入口及其调用脚本，
以及测试删除、跳过、断言削弱；不能仅检查配置文件名或依靠 Agent 自报。重命名两端也检查。
命中这些变更，或无法确认动态调用/间接配置是否改变验证规则时，禁止直接推送，转 PR 并明确要求人工审核。
结果树不能放宽本轮判定；下一轮只有新的基线获批准后才采用新规则。仍运行可用测试并报告结果，但不称原验收逻辑已受保护。
这采用已有 PR 流程，不新增独立验证服务；控制面的判定和实际发布门禁尚未实现。

仓库没有声明任何测试或 lint 命令时，验证记为“未声明”并照实写入 PR（R-071），不伪造通过；这种情况
**不能直接推送**，只能走 PR。

复杂度**中等**：新增一种无状态的一次性实例和一个有界循环，复用作业会话、结果包、预算与状态评论；
每个作业多占一台实例与一次测试时间。不把 Agent 的每条 shell 命令转发到验证实例（各 CLI 都在本机执行命令，
转发要改造每种 CLI）。

### 5.6.5 完成方式：任务分支 + PR，或直接推送（2026-10-16 确认，未实现）

| 方式 | 条件 | 控制面动作 |
| --- | --- | --- |
| 任务分支 + PR（默认） | 成员资格、任务批准、冻结基线和发布范围均有效，且无停止意图 | 推送 `ai/<issue>-<version>`，创建/更新 PR；人审核后合并，可先请 Agent 审核（§3.10） |
| 直接推送目标分支 | 有 `ai:direct`（组内成员在可访问仓库中设置，批准后改动使批准失效）；未勾风险声明；验证通过且至少运行了一条声明的测试，验证规则未改变且可确认（R-100）；`GET /repos/{o}/{r}/branches/{target}` 对 Agent 账号返回 `user_can_push=true` | 在发布环境从 `B` 构造提交，以预期目标 SHA 快进推送；commit trailer 记录 issue、批准人和验证记录；状态评论给出 commit 永久链接 |

- 是否允许推送由 **Forgejo 的分支保护决定**：未受保护的分支对有写权限的 Agent 账号可推；受保护分支只有
  仓库管理员把 Agent 账号加入推送白名单才可推。ANAS 不修改分支保护，也不为直推另建权限开关。
- 发布资格仍有效但直推条件不满足时**退回 PR**，并说明原因（如分支保护、风险声明、验证失败或 R-100）。
  停止、撤权、批准失效属于禁止发布，不能靠退回草稿 PR 绕过。
- 目标分支在 `B` 之后有新提交，或推送时预期 SHA 不符：旧批准失效，保存结果与新 head，暂停发布并请求重新批准。
  不自动换基线重试，不以“能干净应用/测试通过”代替批准。重新批准后才能在新基线整合、重新验证并发布。
  切换成 PR 也需按完成方式变更重新批准；不能通过自动退回 PR 绕过批准失效。
- 计划阶段的文档提交同样遵守完成方式：有 `ai:direct` 且条件满足时由控制面经 contents API 直接提交到目标
  分支，否则走文档分支 + PR。
- 直接推送是用户为该 issue 显式选择的完成方式，不属于“自动合并”；风险声明强制 PR（R-066）。

### 5.7 同宿主 DATA_PATH 受管池与持久目录（2026-10-13 已选方向）

用户选择 DATA_PATH 与 Incus 同宿主、受管存储池后端落在 DATA_PATH 下；Module 显式声明需要持久化
的目录。**本轮仍只整理设计，未实现或迁移存储。** 完整的目录清单、契约调整、备份恢复顺序见
[持久目录与备份恢复设计](persistence-and-recovery.md)，此前跨机方案比较保留在[研究](../research/data-path-storage-options.md)。

| 类别 | 存放与生命周期 |
| --- | --- |
| 文件型登录信息 / OAuth 刷新材料 | 每 credential 一个受限认证卷；位于 Provider 管理的 DATA_PATH 池；同 credential 的写入串行 |
| API key、Forgejo/compute 凭据 | 既有 Secret Store / Resource 状态；不另复制到认证卷 |
| 正常消息、幂等/授权/作业记录、恢复摘要、用量 | 既有数据库 Resource，必须持久化并参与同一恢复点 |
| 已发布代码/文档/模板 | Forgejo Git；代码 clone/worktree 可重建 |
| 必要未发布结果、测试证据、已确认检查点 | 控制面 DATA_PATH/ai_agent/artifacts，按保留策略清理；先保存再销毁唯一副本 |
| 作业代码目录、依赖缓存、构建中间文件、CLI 对话缓存 | Agent 容器内临时 /work、/tmp 和 CLI 缓存；不备份，任务完成且成果保存后按 job 清理 |
| Agent 容器根盘和会话缓存 | 可跨空闲停止保留但不作为恢复依据；重建后按 §8.1.0 恢复工作，未保存成果不能先删 |

因此 Agent 容器默认只挂认证持久卷，不为每个 job 建长期代码卷；但系统不能只备份登录信息，数据库和必要
产物也要保留。认证文件不是 CLI 对话 session，不把整个 CLI HOME 一起持久化。

Provider 派生并冻结 `${DATA_PATH}/incus/pools/<pool_id>/`；Module 只声明用途/guest 目录，不接收或传入
宿主 source。`restricted.devices.disk=managed`、配额、project/账号隔离与一卷单写者维持。旧池不能通过
修改路径自动迁移；文件系统、容量和实际池 source 要验证。模型代码只在受管隔离实例执行，不在控制面或宿主 shell 执行。

同宿主不需要跨机同步，但控制面仍须受控取得并校验发布结果。备份也必须扩展：父 Btrfs 快照不包含嵌套卷，
当前 PG 预检会拒绝该布局；需由 Provider 导出声明持久卷并纳入同一恢复点，原始池不被普通 copy 遍历。
停写复用 before_stop/事务并由 Provider 独立复核 Incus writer，归档复用备份 meta 通道。恢复默认保持停止，
操作者启动后再核验认证和外部副作用。保留池名/source 的原地恢复是推荐验证候选，尚未定稿；当前整体替换
data 的代码不能直接使用。目录/接口简化与问题见[后续评审](../../../../dev-docs/reviews/2026-10-13-persistent-storage-contract-review.md)。
旧 M15 的卷保留通过不等于新备份流程通过。

### 5.8 Agent 侧的写路径：控制面自有工具

> 状态：**提案**。需求条目 `AGENT-R-077`，里程碑 M9。

§3.5 说的是"能不能建"，这一节说"怎么建"。Agent 要发起任何 Forgejo 写操作，路径只有一条：
**控制面拥有的工具面**——与 outbox 是同一套判定、幂等与记账，只是换了一张脸。两种形态按阶段推进：

| 形态 | 做法 | 何时用 |
| --- | --- | --- |
| **结构化提议**（P1） | Agent 在本轮输出里给出提议，控制面在回合结束时统一裁决 | 提议档；实现最省，不必往工作实例开任何入口 |
| **控制面 MCP**（P3） | `anas-agent-mcp` 跑在控制面，工作实例经作业期凭据走 loopback/unix socket 访问，只暴露白名单操作 | 自主档；工具在 Agent 循环内，建完能拿到 issue 号继续引用 |

MCP server 暴露的操作就是白名单本身：`create_issue`、`comment`、`set_labels`、`link_issue`、
`open_pr`。每个调用进 outbox，带 idempotency key，写 `decision` 与 `comment_provenance`，计入预算。
它跑在控制面而不是沙箱里，因此 **Forgejo token 始终不进执行实例**（§5.1 的凭据边界不变）；工作
实例拿到的只是一个作业期、限定到本 issue 的短时凭据，作业结束即吊销。MCP 只是候选传输协议；Pi 核心不内置 MCP，需要扩展或适配（§5.5.1）。跨实例网络也不能直接用
控制面的 loopback/unix socket，通信桥接与鉴权尚待设计，不能把三家“均原生支持”作为前提。
2026-10-12 已确认统一发布，R-039 已改为只向工作实例提供必要的只读仓库/模型凭据，Git 写凭据只在
控制面。R-039/R-077 的设计冲突已解除；代码发布复用 §5.6.1，无需为此提前建设通用 MCP 服务。

**为什么不是"往每个仓库装一个控制 Forgejo 的 skill"**：

| 反对 | 依据 |
| --- | --- |
| 仓库内文件谁有写权限谁就能改"Agent 能做什么" | §5.4 已用同一理由限制 `actions` 后端 |
| skill 要能干活就得在沙箱里放可写 Forgejo 的凭据 | 破 §5.1 凭据边界与 §3.3"文档由控制面提交" |
| 绕过判定：无 sender、无 `decision`、无幂等、无 provenance、不计预算 | §6.3、§6.5、§10 |
| issue 与评论是不可信输入，直接写工具等于注入即可建 issue、改标签 | §10 |
| skill 是某一家 CLI 的机制，其余运行时各有各的 | §5.5 |

仓库内确实需要一份"这个仓库怎么干活"的说明，但那是 `.anas-agent.yml`（§3.3）已经承担的职责：
它描述**约定**（文档目录、测试命令、禁改路径）与**开关**，不描述**权限**。两者不合并——一个走
PR 评审即可改，另一个必须走 §6。运行时若支持 skill 或规则文件，由控制面在准备工作区时**从
`.anas-agent.yml` 渲染生成**，不接受仓库里手写的同名文件覆盖工具面。

## 6. 权限模型

### 6.1 单一使用组（2026-10-23 用户确认）

唯一使用授权组为 Samba AD 的 **`CAP_ai_agent_use`**。有效目录账号属于该组，就能操作全部启用的 Agent，
包括讨论、计划、批准执行、审核、停止和终端附着。管理员也须入组；不再设置 `reply/plan/execute` 等级、
实例组、终端组、高预算组、逐人覆盖或独立否决表。`reply/plan/execute` 可继续作为作业类型，不能再当权限等级。

| 检查 | 目的 |
| --- | --- |
| 有效账号 + 使用组成员 | 判断能否使用 Agent |
| 请求人当前能访问目标仓库，仓库已启用 Agent | 防止借机器人访问本人无权访问的私有仓库 |
| 机器人可访问该仓库，凭据限定仓库，分支保护允许 | 限定机器人能作用的对象与发布方式 |
| 任务批准、固定依据、预算、停止状态、工具白名单 | 约束本次工作；不再建立个人动作等级 |

**授权含义**：组内成员即使只有仓库 read 权限，也可让有写权限的机器人修改该仓库；这是授予可信操作员的能力。
人原有的 Forgejo 标签编辑、仓库管理权限不因此改变。组成员不能借 issue 修改使用组、控制面配置、机器人凭据范围
或部署白名单。组成员属于同一信任范围；每 Agent 一个容器不提供同 Agent 项目间的安全隔离（§5.6）。

### 6.2 目录读取、身份与撤权

```text
Samba AD：CAP_ai_agent_use
  → ai_agent 只读 LDAPS 查有效账号与成员资格
  → 目录事件使缓存失效；过期回源，失败拒绝
  → Forgejo sender 的稳定目录身份 + 当前仓库访问检查
```

- 复用既有 `OU=Cap,OU=Groups` 和 Module 分组声明机制，只声明 `ai_agent_use`；不新增身份服务或另一份成员名单。
  Hook/manifest 已只声明新使用组；权限和 LDAPS 读取组件已替换，部署配置/目录事件/任务撤权未接。旧组成员不得自动并入新组。
- Forgejo 的固定用户 ID、认证源与目录身份锚点必须可靠关联；不得只凭可变、可回收的登录名授权。
  具体映射来源须在实际 IAM/Forgejo 基线上核验，无法确认对应关系就拒绝，不另做一套人工授权映射。
  批准记录必须保留真实批准人的固定 ID/目录锚点、来源事件及冻结依据；恢复只采用这份记录并重新校验。
  对账合成事件的 issue 作者仅用于来源过滤，不是批准人；缺批准证据时暂停，不能凭标签或 issue 关闭补造批准。
- 订阅[目录事件日志](../../../../docs/architecture/directory-event-journal.md)，成员移除、账号停用等事件使相关缓存失效并处理撤权。
  缓存设有效期，不使用过期缓存放行；事件中断时回源 LDAPS。开始、恢复、发布前主动查询资格与仓库访问，查证失败阻止动作。
  事件传递与目录读取存在延迟，不能承诺“修改 AD 的同一瞬间所有在途操作消失”；验收须测量撤权延迟与失败行为。
- 检测到撤权后：拒绝新操作、阻止排队任务启动、使相关提议/批准失效，停止相关运行任务并断开终端附着，
  阻止迟到发布；已在途外部写操作先对账。重新入组或恢复访问不自动恢复旧批准/任务。
- 删除独立 `agent_grant_deny` / `agent-grant deny` 目标接口；撤权统一从目录移组或停用账号处理。
  Agent 撤权不等于撤销 Forgejo 本人的既有 session/token/SSH key，后者仍属 Forgejo 账号管理。

### 6.3 判定顺序

```text
事件 / 评论命令 / 控制面请求
  → 解析真实操作人、repo、issue、agent_id、动作
  → 仓库已启用 Agent？（否 → 丢弃）
  → sender 对应有效目录身份且属于 CAP_ai_agent_use？（否/未知 → 拒绝）
  → 人可访问目标仓库且机器人访问/凭据在该仓库范围内？（否/未知 → 拒绝）
  → 目标 Agent 已启用且认证可用？（否 → 拒绝，不换账号）
  → 检查本任务批准、冻结依据、预算、停止状态和仓库/部署规则
  → 记录 decision；开始、恢复及发布前重新检查，不能复用过期判定
```

Agent 发起的写操作走同一条链，操作人取上游发起人或确认人，不取机器人账号。拒绝也记录审计；
不可见仓库不得通过拒绝评论泄漏内容。命令参数与模板字段不能放宽部署配置。撤权后的停止回执与副作用对账
是控制面的收尾工作，不构成继续执行或发布成果的许可。

### 6.4 任务批准与发布细则

| 项 | 默认 | 可选 |
| --- | --- | --- |
| 工作分支 | 新建 `ai/<issue>-<plan-version>` | 模板字段或 `ai:branch/<name>` 指定 |
| 目标分支 | 仓库默认分支 | `ai:target/<branch>` |
| 完成方式 | 任务分支 + PR，issue 打 `ai:needs-review` | `ai:direct`：满足 §5.6.5 条件时直接推送目标分支，否则退回 PR |
| 发布前验证 | 验证实例复跑声明的测试与 lint，失败反馈给 Agent（§5.6.4） | 轮数上限 `verify_max_rounds` 可配 |
| 合并 | 按仓库审核规则由人合并 | 可请 Agent 审核（§3.10，只发 `COMMENT`）；本 Module 不自动合并 |
| commit 身份 | Agent 账号（author/committer），trailer 记录发起人与 issue | 可配置展示名 |
| 执行依据 | 批准时冻结的 `(文档路径, commit SHA)` | —— |

**不使用发起人的凭据代跑**：Forgejo 按凭据所有者归属推送与活动流，冒用会污染审计，且该凭据携带
此人全部仓库权限；改 commit 身份只是展示层。控制面一律用该 Agent 账号受限到本仓库的 HTTP token 发布，
不为发布新增 SSH key（§4.2）。

### 6.5 Agent 发起的写操作

> 状态：**提案**。需求条目 `AGENT-R-072`—`R-075`、`R-077`，里程碑 M9。

每个写操作都必须能归属到一个人，使用同一组成员检查；以下是动作来源分类，不是三个权限等级。

| 来源（§3.5） | 归属的人 | 判定与范围 |
| --- | --- | --- |
| 派生 | 触发上游动作的人 | 只能完成已批准任务的派生工作，落地前复核资格 |
| 提议 | 点 👍 / `/accept` 的人 | 确认时及落地前复核资格和提议范围 |
| 自主 | 发起本轮的人 | 仓库须显式开启，入队及落地前复核，受 `agent_write_ops` 限制 |

白名单操作仍为 `create_issue`、`comment`、`set_labels`、`link_issue`、`open_pr`，新增操作默认关闭。
仓库只能收窄任务范围。操作人在途中失去资格时，按 §6.2 使提议与批准失效，不按提出时的资格继续。
每个落地操作在 `decision` 记录来源分类、操作人、目录锚点、Agent、仓库、操作与配额余量；拒绝同样记录。

### 6.6 数据形态（目标示意，不是当前数据库 schema）

下列字段中的 `agent` 统一指 `agent_id`，不再存 CLI 类型。实现迁移时须连同现有
`AgentIdentity.Runtime`、身份表主键、模板解析、权限缓存与来源过滤一起处理；不得只改展示名称。
配置是 CLI 目录与实例定义的来源，数据库保存运行快照与状态，不另建双向同步的账号注册服务。

```sql
agent_membership(forgejo_user_id, auth_source_id, directory_anchor, is_member, checked_at, valid_until)
                 -- 只缓存目录查询结果；不是可编辑授权表，不按 agent 或动作分组

repo_settings(repo_id PRIMARY KEY, enabled, trigger_mode,
              chat_agents TEXT[], host_agent, exec_agent, models JSONB, efforts JSONB,
              branch_pattern, daily_budget JSONB, max_concurrent,   -- {usd, mtok, minutes} 或 unlimited，§3.4.1
              allowed_budget_tiers TEXT[], verify_max_rounds, review_auto_agents TEXT[],
              agent_write_ops TEXT[], agent_issue_tier,
              issue_quota_per_job, issue_quota_per_day,
              updated_by, updated_at)

discussion(id, repo_id, issue_number, agent, session_id, runtime_id, runtime_version, account_ref,
           host_agent BOOL, state, last_event_id, updated_at)

comment_provenance(comment_id PRIMARY KEY, repo_id, issue_number, agent,
                   session_id, turn_id, kind, created_at)   -- kind: reply|status|minutes|milestone

issue_provenance(repo_id, issue_number, agent, job_id, turn_id, tier,
                 created_by_user_id, created_at, PRIMARY KEY (repo_id, issue_number))
                 -- tier: derived|proposed|autonomous

issue_proposal(id, repo_id, parent_issue_number, agent, job_id, turn_id,
               title, body, labels TEXT[], dedup_fingerprint, tier,
               state, decided_by, decided_at, created_issue_number, created_at)
               -- state: pending|accepted|rejected|expired|deduped

job(id, repo_id, issue_number, agent, runtime_id, account_ref, credential_version, model, action, plan_path, plan_commit_sha,
    branch, due_at, estimate_seconds, priority,
    lease_owner, lease_until, attempts, state, created_at)
```

## 7. 事件入站

- **一次系统 webhook 覆盖全实例**（`POST /admin/hooks`），订阅 `issues`、`issue_assign`、
  `issue_label`、`issue_comment`、`pull_request`、`pull_request_comment`、`pull_request_review_request`、
  `action_run_*`；也可退化
  为按组织或按仓库注册，由 `ai_agent` 的 reconcile 维护。
- ingress 校验 `X-Forgejo-Signature`（HMAC-SHA256）与仓库白名单，落 `inbox` 后立即 `202`。
- **投递语义待核实**（超时、重试、可否手动重投）；结论出来前按"至多一次"设计，保留按 `updated_at`
  游标的周期对账。
- 过滤自身回写：忽略 `sender` 为 Agent 账号的事件，并用 outbox 的 `run_id` 二次去重。

## 8. 记录、审计与用量

`run_event`（append-only 事件）、`turn`（每轮模型交互与 token/花费）、`job`、`decision`（每次授权
判定含拒绝）、`artifact`、`usage_rollup`（每日 × 用户 × Agent × 仓库）。必须保留的大产物写 §5.7 的
DATA_PATH 数据树，库里只存 URI 与 sha256；写入前脱敏；分层保留（事件/轮次 90 天，job/decision/rollup
长期，产物 30 天）；`usage-export` 导出对账。

issue 评论、PR 与 Actions run 本身就是**人类可读的记录面**，因此库里的记录只服务审计、成本与恢复，
不需要把过程复述到 issue 上。

### 8.1 会话视图：不内嵌厂商界面，自己渲染

各家 Agent 的 Web 界面属于其云端产品、绑定各自账号，自托管部署既嵌不进来也无法共享登录态。改为
自己渲染，数据来自本来就要记录的 `turn`/`run_event`：

| 层级 | 对应关系 | 呈现 |
| --- | --- | --- |
| issue × Agent 实例 | 一个长期会话（`discussion`） | 会话视图：按轮次展开的完整问答、每轮模型、思考强度与用量 |
| 执行作业 | 一个独立运行（`job` + `run_event`） | 运行视图：工具调用、文件变更、测试输出、diff、耗时与花费，可实时跟随 |

首期入口是 Module 命令（`agent job show --follow`、`agent session show`），
[管理前端](../../../../dev-docs/plans/archived/web-api-admin-console.md)已可用；状态评论里给出这两个视图的链接。

#### 8.1.0 issue 上下文重建与写操作幂等

这两个要求分别验收：**幂等**保证同一意图重复投递/重试不会重复建评论、commit、PR；**上下文重建**
保证丢失 CLI session 后仍知道目标、已确定结论、待办和产物。当前 outbox 把失败后已预约的 key 当成
已完成而跳过，不能满足前者；`ForgejoIssues.Comments` 只读取一页，也不能保证后者。

建议把 issue 作为工作上下文的入口，冻结文档作为执行依据，数据库作为运行/授权状态来源，CLI session
作为可替换的缓存。不建设第二套全量事件重放系统。**2026-10-12 已确认恢复精度为“能继续正确工作”，不要求 CLI 内部状态还原**：

| 必须能从 issue 或其固定引用取得 | 记录方式 |
| --- | --- |
| 原始目标、后续修订、待处理消息 | issue 正文与全部评论，按稳定 ID 去重排序；先按 §3.1 排除控制评论及被丢弃尾文，再取正常任务消息与处理游标 |
| 人与每个 Agent 已公开的问答和决定 | 发言者、`agent_id`、turn id、来源评论 ID；机器人内容是已发生发言，不是新的控制授权 |
| 生效非敏感配置与工作位置 | 模板版本、Agent/CLI 版本、模型/强度、阶段、待办、最后处理游标和 job 引用 |
| 需求、计划、测试结论、代码与 PR | 文档/代码的固定 commit、文件路径与摘要；测试结论附基线，不能只链接可移动分支 |
| 中断点与下一步 | 每个完成/中断回合的持久摘要或回执；状态评论展示最新指针，不能成为唯一可覆盖的历史记录 |

恢复摘要同样不包含控制命令、其尾文或程序确认文本；过滤在生成摘要之前执行，避免经摘要间接进入上下文。
恢复摘要并入已有回合结论/里程碑评论，不另发每条工具调用。状态评论本身是可重建的视图；其非敏感
配置快照可帮助定位，执行批准必须重新核对数据库审计与当前权限，不能因正文写着“已批准”就执行。
数据库或审批记录丢失时可恢复讨论，但运行中的副作用先对账，执行重新批准；控制命令不会从全量历史再执行一遍。
重复写入用稳定意图键，超时结果未知时先按 marker/分支/PR 查证，失败预约可重试，不能先占 key 再永久跳过。

**为什么不能只凭 issue 恢复所有 CLI 状态**：issue 保存的是外部对话，不会自动保存每次工具读取结果、
工作区未提交文件、CLI 压缩后的会话格式、临时进程或凭据。分页是可修复的读取缺陷；未保存的数据则没有
可供重建的输入。即使重新执行相同工具，代码、依赖和外部服务也可能已变，不能假装得到原来的观察结果。

| 缺失内容 | 解决方式与恢复界限 |
| --- | --- |
| 长 issue 的后续评论 | 客户端按单 issue 接口一次读取全部评论，尚需接通正常输入保存和恢复消费 |
| 已编辑/删除的历史消息 | 提前保存被接收的正常任务快照/回执；未保存且上游已删除的内容无法凭空找回 |
| 工具输出与未提交变更 | 及时保存到 DATA_PATH，issue 引用 job/artifact 和摘要；只存摘要不能宣称恢复全部细节 |
| CLI 私有 session | 可作为可丢弃缓存；缺失、不兼容或损坏时直接重建，不要求保存/恢复原文件 |
| 进程、网络连接、未写出的中间状态 | 重建作业并对账副作用，不能把新的进程称为原进程精确续跑 |
| 模型内部未公开状态 | 不作为恢复对象；相同公开输入也不保证模型再次逐字生成相同结果 |

验收按“从 issue 定位工作事实，再从 Git/DATA_PATH 取得继续工作所需材料”：删除 CLI session、重建实例后，
能识别已完成/待办、核对外部操作并接着工作，已确认保存的变更不丢失，不重复副作用、不继承失效授权。
不要求重放全部工具输出、复刻厂商压缩状态或生成相同字句。允许从最近已确认检查点重做未完成步骤。

2026-10-23 已修复 issue 分页和对账游标重叠；实测确认评论接口不分页，已撤回错误循环；摘要保存、正常消息消费游标和丢会话演练仍未实现/未验收，
不能用分页或 inbox 去重组件测试替代恢复验收。

**当前是否同步 issue 到数据库（2026-10-23 更新）**：有事件入库，没有完整内容同步。

| 路径 | 实际保存/读取 | 尚缺什么 |
| --- | --- | --- |
| `Ingress.Accept` → `PostgresStore.RecordDelivery` | 将通过仓库/自身回写过滤的 webhook 原始 payload 存入 `inbox_event.payload`（BYTEA），按 delivery ID 去重 | 只覆盖收到且接受的事件；不包含未收到的旧评论或所有机器人发言，也不是可直接重建的 issue 快照 |
| `Reconciler.Sweep` → `reconcilePayload` | 按更新时间拉 issue，合成编号、状态、更新时间的事件后入库 | 已逐页读取并保留一秒重叠；合成事件仍没有标题/正文/评论，不包含可靠批准人来源 |
| `ForgejoIssues.Comments` | 单 issue 接口一次完整读取并返回内存；失败不返回部分结果 | 尚无评论快照入库或持久消费游标 |
| 服务入口 `main.go` / 数据库 schema | 已接入站、引导和周期对账 | 未接 inbox consumer/模型；没有已接通的完整 issue/comment 缓存及每轮上下文持久化 |

**建议的最小补齐方式**：复用现有控制面和数据库，在首次唤起/恢复时读取 issue 正文与全部评论，按稳定
ID 去重排序；每轮取新版本并保存实际使用的正常消息、来源 ID/更新时间、摘要、产物引用和处理游标。
这是已有 R-052/R-054/R-093 的工作记录，不建设全 Forgejo 镜像、双向内容同步或独立同步服务。
只处理白名单中被唤起的 issue，Forgejo 仍是协作内容的来源；本地快照用于记录“当时依据了什么”。

分页由程序完成，不消耗模型调用。完整读取并持久保存成功后才推进游标；某页失败不标记完整，不把不全
内容交给执行作业。列表扫描保留时间重叠并按 ID/更新时间去重，避免同秒更新、分页期间变更和中断丢消息。
读取过程中有新的事件则再次对账，不假设一次多页请求是原子快照；漏收删除只能发现当前缺失，不能重造
从未见过的旧文本。已用于决策的正常输入保留脱敏快照；当前状态的更正优先于历史文本。

控制评论可因原始 webhook 已在入站审计中存在，但进入上下文快照前必须过滤；机器人自身事件的“不触发”
也不能被解释为“不记录其产出”：控制面自己的回写回执/公开结果须归入工作记录。上述存储和消费仍未实现。


每条 Agent 评论都记录来源 `(agent, session_id, turn_id)`（`comment_provenance` 表）。给某个 Agent
组装增量上下文时按来源过滤：

| 评论来源 | 会话仍在 | 会话丢失需重建 |
| --- | --- | --- |
| 人类正常任务消息 | **带上**（增量部分） | 带上（全量） |
| 人类控制命令及其尾文、程序确认 | 排除 | 排除；不得经摘要或其他 Agent 转述带回 |
| **该 Agent 自己** | **剔除**——它的会话里已经有了，重复喂等于花钱强化自己的观点，还会让模型误以为被追问 | 带上（全量），并标注是它此前的发言 |
| 其他 Agent | **带上**，并标注发言身份（如 `[codex-work]:`） | 带上，同样标注身份 |
| **Agent 建的 issue 正文与提议块**（§3.5） | 按 `issue_provenance` 判断；会话中已有的自己内容剔除，别的 Agent 内容带上并标注 | 全量带上并标注，不能把自己的历史目标丢掉 |
| 状态评论、进度更新 | 剔除渲染文本，提供结构化配置与任务状态 | 使用经核对的非敏感快照与恢复摘要，不将可编辑状态文本视为授权事实 |

这条规则在圆桌讨论里尤其重要：主持 Agent 需要看到别人的发言，但不需要回放自己的；反过来，重建
上下文时必须把它自己的历史发言补回去，否则它会与自己此前的结论矛盾。判断依据是 provenance 记录，
不是"评论作者是不是 bot"这种粗粒度判断。

#### 8.1.1 issue 就是 Agent 里的一个主题

`discussion(repo, issue, agent_id)` 是稳定的工作主题，其消息来源、摘要与处理游标持久保存。CLI 的
`session_id` 是可选缓存引用：可用时 resume；缺失或不兼容时新建 CLI 会话并从工作记录重建，不改变
主题或 Agent 身份。执行使用独立上下文；原生 fork 只是可选优化，不是正确恢复的前提。

#### 8.1.2 终端附着（可选）

支持 PTY 的适配器在 Agent 容器里附着指定作业的 CLI 进程，经 WebSocket 接到管理前端终端组件。
Codex 共享 app-server 的 thread 没有独立交互终端；R-057 的接法仍需评审，不能额外开一个共享认证的 CLI
并称为原任务。此缺口不删除终端验收要求。
定位是**调试与旁观**：

- 使用组成员且可访问目标作业仓库才能附着；管理员也须入组，不单设终端组；
- 默认**只读附着**；输入须显式开启并受已批准任务范围约束，每次输入记为归属到该人的 `turn`，
  与评论触发的交互同等审计；不能通过终端替代批准或绕过控制面发布检查；撤权后断开附着；
- 附着会话有 TTL 与并发上限，断开即结束，不改变作业状态机；
- 不作为主入口：终端里的自由输入绕过 §6 判定与 outbox 幂等。

### 8.2 中间步骤不进评论

Agent 的工具调用、文件读写、命令执行是高频事件，**不发评论**：每条评论都会触发订阅者通知，几十条
过程记录会淹没 issue 的对话价值，也让编辑历史失去意义。回写分三档：

| 粒度 | 去向 | 频率 |
| --- | --- | --- |
| 每个工具调用、每次文件变更、每行输出 | `run_event` + 运行视图（实时流） | 全量 |
| 当前进度（"最近步骤"一行、百分比、预算消耗） | **状态评论**，`PATCH` 原地更新 | 节流：阶段变化或 ≥30 秒一次 |
| 里程碑（进入执行、方案已提交、PR 已开、失败需人介入、被上限截断） | **新评论**（或 reaction） | 事件驱动，通常一个作业 2–4 条 |

拆出执行 issue 后（§3.7），上面三档全部落在**执行 issue** 里：作业状态评论定时原地更新、里程碑另发
评论、结束一条含日志附件的总结评论；父 issue 在作业结束时收到摘要，只有 §3.7 的交付条件满足才解除阻塞。轻量模式不拆
issue 时，三档落在原 issue，节流阈值更保守（阶段变化才更新，不做秒级刷新）。

完整日志作为附件挂在结束评论上，链接指向运行视图与 commit。

## 9. 与既有 ANAS 资产的关系

| 资产 | 关系 |
| --- | --- |
| `forgejo` Module | 协作面与代码面；需要新增：Agent 账号与 token 的管理端调用、系统 webhook 注册。Agent 授权直接读 Samba DC（§6.2），不再需要 `--group-team-map` |
| Forgejo Actions + Runner | 可选执行后端（§5.4）；默认不使用，但与 `ai_agent` 共用 `incus` Provider |
| `incus` Provider | 两个消费者（Actions Runner、`ai_agent`），各自独立 project 与证书 |
| [目录事件日志](../../../../docs/architecture/directory-event-journal.md) | 由 `ai_agent` 自己订阅以消除组变更的登录延迟（§6.2） |
| 控制台 | [Web API 与管理前端](../../../../dev-docs/plans/archived/web-api-admin-console.md) 已实现；Agent 状态与配置仍可首期走 Module 命令 |
| `llm_gateway`（提案） | 统一模型 key、预算与审计；需要独立选型文档后再立项 |

## 10. 安全边界

下表记录设计目标；统一发布与恢复精度已确认，持久目录契约与备份扩展尚未实施/验收，不代表这些控制已落地。

| 风险 | 控制 |
| --- | --- |
| issue/评论提示注入 | issue 正文、模板答案与评论都是不可信输入，只能收窄；授权只看判定结果；禁止从评论拼接 shell |
| 管理凭据滥用 | 只用于建账号/发 token/加 key/注册 webhook，单独审计与轮换，不进执行实例 |
| token 过宽 | 每个 Agent 的 token 按 scope + `repositories` 双重限定；讨论文档发布只由控制面持有写权限，非文档写入需任务批准 |
| 生成代码破坏宿主 | 同宿主仅允许受管隔离实例运行，控制面/宿主 shell 不执行模型代码；无管理 socket/任意宿主目录，资源上限与 TTL；需要独立内核时选 `vm` |
| 同 Agent 跨项目访问 | 一期不做项目安全隔离；目录/session 分开是正确性措施。同容器代码可能互读写，已接受共享信任边界；不同 Agent 及宿主边界保留（§5.6） |
| 模型凭据被实例内代码读取 | 执行实例会运行仓库测试与依赖安装；模型调用代理是减少上游凭据下发的候选（§5.5.4），基础代理 key 不等于作业范围令牌，未验证前不宣称凭据与不受信代码已隔离 |
| 跨 issue 串味 | 每 issue 独立 worktree、会话与分支；预算分别计账 |
| 直接推送绕过评审 | 默认 PR；`ai:direct` 由符合单组与仓库访问检查的成员设置、验证通过、无风险声明，且由 Forgejo 分支保护判定 Agent 能否推送（§5.6.5）；条件不满足退回 PR |
| 未经验证的代码被发布 | 发布树必须等于受测树；验证失败只在发布资格仍有效且未停止时允许 WIP PR；验证规则变更或无法确认时必须人工审核，禁止直推（§5.6.4） |
| 机器人审核被当作批准 | Agent 审核一期只发 `COMMENT`，不计入分支保护的批准数，也不阻止合并（§3.10） |
| 终端附着被滥用 | 使用组 + 目标仓库访问检查；默认只读，显式开启输入并记录归属，撤权断开 |
| 多 Agent 讨论失控 | 主持 Agent 唯一发起权 + 轮数/预算/时长硬上限，截断时明示 |
| `actions` 后端 workflow 篡改 | 只派发默认分支上的 workflow，要求分支保护，凭据不做 Actions secret |
| 重复执行 | inbox 去重 + job 租约 + outbox idempotency key + 计划绑定 commit SHA |
| 事件丢失 | 快速落库 + 周期对账 |
| 记录泄密 | 写入前脱敏、分层保留、导出需权限 |
| Agent 刷 issue / 自喂闭环 | 三类来源（§3.5）默认需人确认；自主档有每作业与每日配额、标题指纹去重、`ai:proposed` 溯源；建出来的 issue 不带 `ai:auto`，不触发下一轮 |
| 仓库内文件篡改 Agent 工具面 | 写路径只在控制面（§5.8）；`.anas-agent.yml` 只描述约定与开关，不描述权限；运行时规则文件由控制面渲染，不接受仓库内同名文件覆盖 |
| Agent 跨仓库写 | token 按 scope + `repositories` 双重限定（§4）；跨仓库写需按"仓库对"显式授权，首期不开（§14） |
| 任意出网 | 默认 deny + allowlist（模型 API 或控制面代理、Forgejo 只读、DNS/NTP、批准的依赖镜像源）；模型 API 与依赖源本身仍可被用作外泄通道，属已接受风险 |

信任模型：面向小型企业与个人用户，单租户、成员可信，安全结构完整实现但 P1 不以对抗内部恶意用户为门槛；
宿主/控制面边界不放宽；同 Agent 的项目安全隔离已于 2026-10-15 明确移出一期。首期不做仓库 × 模型账号的允许名单（哪个账号
可以看哪个仓库的代码由管理员配置实例时自行把握）；使用个人订阅账号是否符合服务商条款由部署者自行负责。

## 11. 在 Forgejo 17.0.1 上的验收清单

> **历史基线（15.0.7，2026-09-06）**：24 项曾在旧镜像实测完成、0 项失败，记录在
> [要求文档 §15](../../dev-docs/requirements/ai-agent.md)。
> Forgejo 原始 probe 仍缺 webhook 投递语义与 `issue_label` / `issue_assign` payload。
> 该历史结果不覆盖各 CLI 认证/会话、Incus 作业、M9 写路径及多账号组合；这些仍须独立验收。
> 16.0.5 与 17.0.1 均只核验了固定定义/源码（17.0.1 限管理端 token 与评论读取）；下列真实接口与链路测试未在 17.0.1 执行，旧结果不转记为新版通过。

| 待验证 | 影响 |
| --- | --- |
| token 的 `repositories` 限定是否存在（17.0.1 源码保留，需真实隔离测试） | 最小权限模型；不具备则退化为每 Agent 每仓库一个账号 |
| 系统 webhook（`/admin/hooks`）的事件集合与 payload | 一次注册覆盖全实例是否可行 |
| webhook 投递语义：超时、重试、可否手动重投 | 对账策略强度 |
| issue 表单模板的字段类型、答案在 body 中的渲染格式、front matter 自动打标签 | §3.2 的模板方案能否成立 |
| `GET .../issue_templates` 与 `issue_config` 的返回 | 模板生成后的校验方式 |
| contents API 单文件提交与 `POST /pulls` 的组合 | 引导 issue 无需克隆即可落配置 |
| issue dependencies 的语义与事件 | `/split` 的父子关系表达 |
| `issue_label` / `issue_assign` payload 的字段与差异表达 | 授权判定与状态机 |
| 评论 `PATCH`、reaction、附件 API 行为 | 状态评论、轻量确认与日志附件 |
| 管理端建用户/发 token/加 SSH key 的字段与限制 | 无人值守引导 |
| Forgejo OIDC 用户名与 Samba DC 账号的对应字段 | §6.2 sender → 目录账号的对应 |
| tracked time 能否以 Agent 账号身份记账、`due_date` 时区语义 | 排程与耗时回写 |
| 各 Agent CLI 多项目并发刷新、目标任务取消，以及 Agent 容器停止/重建、CLI 升级后的续接行为 | §5.6 会话续接与 §8.1.0 重建 |
| 各 CLI 独立登录/官方 token/外部刷新及代理的可行性；并发刷新、退出影响和认证文件独立持久化 | §5.5.3 多项目并行与凭据方案 |
| Incus 系统容器的 `exec`+stdin、非特权配置与配额 | `lxc` 默认档 |
| Projects API 后续 PR 的合并进度与端点形态 | `sync_board()` 何时可实现 |
| 置顶 issue 的数量上限、排序语义与 `new_pin_allowed` 行为 | §3.6 队列展示是否可行 |
| 建 issue API 能否在创建时一并打标签与建依赖，创建者归属与速率限制 | §3.5 提议档与自主档的落地形态 |
| 依赖 API 在 issue 关闭/重开时的行为与事件 | `/execute after` 与执行 issue 解除阻塞 |
| contents API 提交文档时的作者归属、并发冲突（SHA 不匹配）处理 | §3.3 文档由控制面提交的可靠性 |
| 机器人账号能否被请求为审核人，`pull_request_review_request` payload 中的审核人字段 | §3.10 触发方式 |
| 审核接口的行级评论（`new_position`/`old_position`）语义、行号不在 diff 内的行为，`COMMENT` 不计入所需批准 | §3.10 输出 |
| `GET .../branches/{b}` 的 `user_can_push` 对 Agent token 的含义（含分支保护白名单） | §5.6.5 直接推送条件 |
| 标题 `WIP:` 前缀是否使 PR 成为草稿（`draft`） | §5.6.4 失败收尾 |

## 12. 演进路线

| 阶段 | 交付 | 退出判据 |
| --- | --- | --- |
| P0 事实验证 | §11 的验证脚本与结论 | 全部有结论，降级路径确定 |
| P1 讨论闭环 | Module 与账号自动引导、系统 webhook + inbox + 对账、issue 模板生成与解析、单 Agent 讨论、状态评论与反应、产物进 Git、引导 issue、Agent 提议建 issue（提议档）、记录与用量 | 指派/@/标签/模板能触发；重复投递 10 次只产生一次评论；未授权 sender 被拒；重启后可恢复；每轮交互有用量记录；未经人确认的提议不会创建 issue |
| P2 执行面 | `incus` Provider 落地后接入每 Agent 容器和作业级生命周期、验证实例与失败反馈、PR/直接推送两种完成方式、预估与截止校验、预算与取消；Agent 审核 PR | 一个真实 issue 从讨论到 PR 全链路可复现；取消只终止目标任务且不误停其他项目；保护分支不可直推 |
| P3 治理完善 | `/split` 与 `/summarize`、执行 issue 与队列总览、并行/顺行、夜间与空闲调度、目录事件订阅、终端附着、控制台视图、`anas-agent-mcp` 写路径与自主档配额 | 队列顺序在置顶 issue 与依赖上一致可见；组变更秒级生效；自主档超配额或命中去重时自动降级回提议档 |
| 二期：自主圆桌（M11） | 主持委派、内部消息、自动追问与收敛；一期仅人类显式 `@` | R-022 / R-063 的限制与真实闭环均通过 |
| P4 扩展 | 更多运行时接入、`llm_gateway` 与虚拟 key、`actions` 后端、外部仓库 | 新增运行时只改注册表与 adapter，不改状态机与表结构 |

P0—P4 是原有施工分段，不是产品“一期/二期”的编号。一期范围以需求 §2 与计划为准；除用户明确后移
的自主圆桌外，其他推迟建议仍待确认，不据此跳过未验收项目。

## 13. 备选与否决

- **每种 CLI 只能有一个 Agent**：不能表达同 CLI 多账号；改为 CLI 目录复用 + 多个实例配置。
- **邮箱或 API key 作为 Agent 主键**：显示名会变、密钥会轮换且不能公开；使用稳定 `agent_id`。
- **账号不可用时自动换另一个同 CLI 账号**：会改变费用和权限归属；显式选择只操作该实例。

- **依赖 Projects 看板做状态机**：当前无 API 无事件，做不到；看板只作人类视图。
- **把文档、方案与代码留在评论里**：无版本、无 diff、不能 review、编辑即丢历史。
- **用聊天记录作为执行依据**：执行只认批准时冻结的文档与 commit SHA。
- **中间执行步骤逐条发评论**：通知噪音淹没对话价值；改为状态评论节流 + 运行视图实时流（§8.2）。
- **用 `ROLE_*` 表达 Agent 使用权**：那是管理员按组织结构维护的职责组；应用能力组改用
  `CAP_<module-id>_<capability>` 并放进独立 `OU=Cap`。
- **给 issue 增加"最早开始时间"字段**：上游没有该字段；延后用"暂不批准"表达。
- **让用户填写预估时长**：预估由 Agent 读过冻结方案后给出，并用历史实际耗时校准。
- **每 Agent 一个容器**：此前因项目隔离要求否决；2026-10-15 用户明确一期不做项目隔离后改为选定形态
  （§5.6）。共享信任范围与任务级取消的代价保留，不能继续引用旧否决作为当前约束。
- **把模型与思考强度写进标签**：它们在对话中反复调整，每次都会产生 `issue_label` 事件，把 issue
  时间线刷成参数流水；标签只承载授权与流程控制。
- **用"思考中"占位评论**：占位评论事后要删或要改，弄脏时间线与通知；改用 reaction + 状态评论阶段行。
- **给每个分支加锁**：默认不同 issue 使用不同分支，自定义分支须校验归属；用租约/幂等防重复触发，
  发布前核对预期 SHA 防并发覆盖，不引入通用分布式分支锁；直接推送也只做快进并核对预期 SHA。
- **用插件、Actions 或独立机器人做 PR 审核**：Forgejo 没有服务端插件；Actions 需要把模型凭据放进 secret；
  独立机器人重复凭据、权限与预算。改为复用 `ai_agent` 与原生审核接口（§3.10）。
- **把终端附着作为主入口**：自由输入绕过判定与幂等；只作组内操作员的只读旁观与明确批准后的临时介入。
- **内嵌各家 Agent 的 Web 界面**：绑定其云端账号，自托管无法嵌入或共享登录态。
- **借发起人凭据代跑、只改 commit 身份**：污染审计、泄露面过大。
- **在 `forgejo` Module 内实现编排**：编排器要消费模型 API、compute 与预算治理，塞进应用 Module 会
  越权且与上游版本节奏绑死。
- **在仓库里放一个"控制 Forgejo"的 skill 或工具定义，并把可写 token 发进沙箱**：仓库内文件谁有
  写权限谁就能改，与 §5.4 限制 `actions` 后端是同一个敞口；这条路径还绕过 §6.3 判定、outbox 幂等
  与预算记账，并把 issue 正文这类不可信输入直接接到写接口上。写路径留在控制面（§5.8）。
- **给每个仓库统一"安装"一份 Agent 能力文件**：能力是部署级的，随注册表与 §6 变化；往每个仓库
  复制一份只会漂移，且改它不需要经过 §6。仓库层只保留 `.anas-agent.yml` 里的约定与开关，且只能
  收窄（§6.3）。
- **让 Agent 自主建的 issue 自动触发下一轮 Agent**：自己写输入、自己读输入的闭环，烧预算且会把
  模型的猜测固化成"事实"；建出来的 issue 不带 `ai:auto`，要人接手才进入讨论。
- **让 Agent 成为独立的权限主体**：无法审计、无法撤销。每个写操作都归属到一个人（§6.5）。
- **在 ANAS 核心宿主跑特权容器执行生成代码**：与 Forgejo 既有结论一致，否决。

## 14. 后续文档

配套的[要求](../../dev-docs/requirements/ai-agent.md)（需求矩阵）与[实施计划](../../dev-docs/plans/ai-agent.md)
（里程碑、需求归属与 e2e 记录）已经存在，逐条状态以计划为准，本节不复述。

需要同步决策或修改的既有文档：

| 文档 | 变更 | 状态 |
| --- | --- | --- |
| [Samba AD 用户与权限规划](../../../../docs/architecture/samba-ad-user-planning.md) | 登记 `CAP_<module-id>_<capability>` 类别与 `OU=Cap,OU=Groups`；这是所有 Module 的通用规则，不只服务 AI | 已采纳并实现（§5.4.1）：`samba_dc` 按 `create_structure` 创建 `OU=Cap`，Module 经 `ANAS_IDENTITY_CAPABILITY_GROUPS` 声明能力码；ai_agent 新使用组的 Hook/清单已迁移，目录成员和业务接入未自动迁移 |
| [Forgejo Module 要求](../../../../modules/forgejo/dev-docs/requirements/forgejo-module.md) | Agent 账号与 token 的管理端引导、系统 webhook 归属 | 已登记为 `FORGEJO-R-060`—`R-062`（M6，未开始）。2026-10-13 起 Agent 授权直接读 Samba DC，本 Module 不再依赖 `R-060` 的 `--group-team-map`；剩余风险是 `R-061`（Forgejo reconcile 不得删改管理端 API 建的账号/token/SSH key）的守护测试还没写，而本 Module 已经在创建这些对象 |
| [目录事件日志](../../../../docs/architecture/directory-event-journal.md) | `ai_agent` 自己成为订阅者，消除组变更的登录延迟（§6.2） | **改由本 Module 承担**（2026-09-20）：Forgejo 的双源形态已撤回（`FORGEJO-R-063`—`R-065` 废弃），固定版本的 LDAP CLI 无组选项，组撤权无论如何到不了 Forgejo；控制面订阅事件刷新单组成员缓存并撤销相关任务授权（2026-10-23 更新），不保留独立否决表。实现未开始 |
| [LLM Gateway 要求（待讨论）](../../../../dev-docs/requirements/llm-gateway.md) | 统一模型 key、虚拟 key、预算执行点、用量归因与审计 | 问题域已锁定，选型调研与需求矩阵待做 |
| `anas-agent-mcp` 工具面契约 | §5.8 白名单操作的入参出参、幂等键、错误语义与版本策略，需独立一份接口文档 | 未开始 |
| 跨仓库写授权（"仓库对"模型） | Agent 在 A 仓库的讨论里给 B 仓库建 issue 的授权形态；§5.6 的信任边界要求显式配对，不能靠放宽 token 顺手实现 | 未开始 |

## 15. 复杂度、简化方案与待确认决策

整体仍为**高复杂度**：一个控制面同时协调 Forgejo、数据库、IAM/目录、compute 与模型账号；需要处理
异步重投、批准失效、跨进程取消、凭据刷新和持久数据。即使不新增服务，实现成本也不能按普通 CLI 包装估算。
下表区分已经明确的要求与尚未确认的简化建议；按仓库 AGENTS.md，后者不能直接进入高复杂度实现。

| 复杂部分 | 更简单的做法 | 收益 / 代价 | 决策状态 |
| --- | --- | --- | --- |
| 自主圆桌的主持、委派、自动收敛 | 一期人类显式 `@` 各 Agent，issue 内串行 | 去掉机器人互相触发及循环预算控制；暂不自主讨论 | **用户已确认二期**；R-022/R-063 保留并移到 M11 |
| 每仓库讨论容器 + 每作业执行实例 + 独立认证所有者/跨容器 token 交付 | 每 Agent 一个容器，讨论与执行共用；项目并发，原生认证协调（§5.5—5.6） | 删除两种实例生命周期和登录分发；接受同 Agent 项目互访、共享故障范围；取消必须任务级 | **用户已确认（2026-10-15）**；替代 10-11/10-13 的实例拓扑，不把并发 1 当 R-049 完成 |
| 共享凭据却另建刷新服务 | Codex 单 app-server 共享 AuthManager；Pi 原生文件锁；Claude 固定版原生并发验证 | 不建 sidecar、多挂卷或同步服务；Claude 与完整取消仍有验证缺口 | 原生接入为本轮建议；只改设计，认证未验收；模式 2 保留提案 |
| `/stop` 直接停容器会误伤同 Agent 的其他项目 | 原生 thread/RPC 中断 + 目标工具退出确认；失败阻止该任务发布 | 复用 CLI/OS 机制；共享 Codex 的后台清理与 guest 退出确认仍需验证 | 取消范围随本次已确认拓扑改写 R-043，不能把连接关闭当作完成 |
| 停止、结果回传和备份各建一套服务/状态机 | adapter 确认工作退出，流式 exec 兼用固定结果导出，文件落盘后事务提交检查点；正式备份仍走 Provider 卷归档 | 一份结果用于保存/恢复/发布；分开记录退出、保存、容器状态，复用 Stop + Inspect，不引入两阶段提交/断点续传 | **2026-10-15 简化建议，未实现**；接口与失败路径见 §5.6.2 及持久化设计；流式导出先验证，不同时建通用文件 API |
| Agent 容器内自报测试结果 | **验证实例**：无模型凭据的一次性容器按清单应用改动，复跑冻结基线声明的测试与 lint；失败报告交回同一会话继续修改，有轮数上限（§5.6.4） | 测试结论与发布树一一对应，不依赖 Agent 自述；每作业多一台实例和一次测试时间 | **用户已确认（2026-10-16）**；R-071 改写；不把 Agent 的 shell 命令逐条转发到另一台机器 |
| 只允许任务分支 + PR | 增加直接推送：`ai:direct` + 验证通过 + 无风险声明 + Forgejo 允许 Agent 推送，否则退回 PR（§5.6.5） | 小团队/个人少一步合并；是否可推交给 Forgejo 分支保护，ANAS 不另建开关 | **用户已确认（2026-10-16）**，替代 10-12 的“只走 PR”；R-040/R-066 改写 |
| PR 审核用插件或 Actions | Agent 账号作为普通审核人：请求审核/`/review` 触发，Agent 容器只读审核，原生审核接口发 `COMMENT`（§3.10） | 复用入站、授权、预算与容器，不新增服务；一期不审 fork PR、不发批准 | **用户已确认（2026-10-16）**，新增 R-097，按 §3.10 实现 |
| 预算只有美元，订阅账号无法设限 | 预算档支持 `usd` / `mtok` / `minutes` / `unlimited`（§3.4.1）；一期档位只由部署与仓库配置限制 | 订阅账号可按 token 或时间限制；`unlimited` 交给可信场景 | **用户已确认（2026-10-13，2026-10-23 简化）**；所有组成员适用统一档位配置，取消二期个人高预算组 |
| 执行 token 进实例，同时又要求所有 Forgejo 写凭据不进实例 | 控制面统一发布任务分支 + PR，CLI 只改本地工作树 | 单一发布/授权路径；需受控结果移交，CLI 不自行 git push | **2026-10-12 已确认**；R-039/R-040 改写，与 R-077 对齐；暂不实现 |
| CLI 原始状态跨主机同步、每回合打包、issue 又保留全量执行历史 | 不保留 CLI 内部状态；数据库存工作记录，Git 存已发布内容，DATA_PATH 只保留必要产物/检查点 | 代码临时、只保留登录卷及控制面工作记录/必要产物；需扩展备份覆盖 | **2026-10-13 选同宿主 DATA_PATH 池**；持久目录/备份草案见 §5.7 |
| 自定义模板演变成脚本和动态表单框架 | 内置场景 + YAML 选择/覆盖/派生，稳定控制字段 | 可配置且不用新增服务；不支持任意执行脚本或条件表单 | 本轮推荐的低复杂度方案；功能要求已明确 |
| 四层动态推断仓库约定 | 推断只用于首次引导，确认后写 `.anas-agent.yml`，运行时只读文件 + 部署默认 | 来源清晰，可复现；缺配置时需先完成引导 | **建议待确认**，涉及 R-069 的既有回退范围 |
| 每次执行都拆父/子 issue 并同步依赖、状态与摘要 | 已有执行模板只用当前 issue；讨论转执行可选择不拆 | 避免递归拆执行 issue；减少跨 issue 同步 | 执行模板直接承载作业；改变讨论转执行的默认拆分仍需确认 R-041 |
| 目录组 → IAM claim → Forgejo team → ai_agent 读 team | ai_agent 直接以只读 LDAPS 读 Samba DC 的 `CAP_ai_agent_use` 组，目录事件刷新（§6.2） | 单一授权来源、撤权不等用户重新登录；需实现 Forgejo 用户到目录账号的对应 | **用户已确认（2026-10-13，2026-10-23 收敛单组）**；R-032 改写，R-031/R-033 废弃，R-098/R-099 补充仓库边界与撤权 |
| 仓库 × 模型账号允许名单、服务商条款校验 | 不做；面向小型企业与个人用户，由管理员配置实例时把握 | 少一层策略；个人账号可被选去处理任意已启用仓库 | **用户已确认（2026-10-13）**，记为已接受风险（§10） |
| 自主建 issue、通用 MCP 写工具、终端输入、多种排程一次交付 | 先完成显式触发、文档 PR、按文档执行；其余独立里程碑逐步交付 | 缩短首个闭环；若移出一期须调整相关验收范围 | **实施顺序建议**，未擅自后移 M9/终端/排程需求 |

2026-10-23 已修复组件问题：issue 分页、明确失败的 outbox 重试与未知结果错误、取消/未知依赖阻塞。
评论接口实测为单次完整返回，原“单页遗漏”的判断错误，曾添加的翻页循环已撤回；详见计划 §33。
仍需修正或接通：状态评论首次创建并发/超时可能重复；push 基线变化的批准失效；对账不能用 issue 作者冒充批准人；
现有 `CommitDirectly` / `ai:direct` 只按风险声明降级，尚未接验证通过与 `user_can_push` 条件；权限组件已改为单组和稳定身份检查，可信认证源交付及业务调用仍未接通。
这些属于现有判据的缺陷，不需要重新要求用户“增加需求”；组件与闭环进度见计划 §32—§34。

已确认的决定（按日期）：

1. 2026-10-11：执行每作业独立实例。
2. 2026-10-12：控制命令只消费声明参数、丢弃尾文，不进入模型上下文；无需生成内容的动作不调用模型。
   控制面统一发布任务分支 + PR（直推选项于 10-16 恢复）；恢复以能继续正确工作为准，不还原 CLI 内部状态。
   设计与验收基线为 Forgejo 16.0.5（2026-11-22 改为 17.0.1）。
3. 2026-10-13：同宿主 DATA_PATH 受管池、Module 声明持久目录、代码工作区临时；讨论用每仓库常驻容器；
   预算支持 `usd`/`mtok`/`minutes`/`unlimited`；Agent 授权直接以 Samba DC 组为准；不做仓库 × 账号允许名单。
4. 2026-10-14：账号管理目标按管理员集中配置多个账号、不同项目复用并隔离整理；CLIProxyAPI 仅做方案与
   风险比较。同日随后用户选择模式 1 继续细化登录后并发、刷新/隔离/失效，模式 2 保留提案，暂不实现。
   上游允许的使用范围与本地项目隔离分别核验，不把配置权等同于订阅转供权。同日按用户要求更新设计
   固定版本为 Codex 0.162.1、Claude Code stable 2.1.287、Pi 1.2.0；实际注册表/镜像保持未升级。

5. 2026-10-15：一期每 Agent 一个容器，不做项目安全隔离，但同一 Agent 仍支持多个项目并发。替代上述
   10-11/10-13 容器拓扑与 10-14 的跨项目 HOME 隔离方案；统一发布、不同 Agent 边界、DATA_PATH 与正确恢复不变。
   优先原生登录与刷新，`/stop` 只停指定任务；本轮继续设计，不实施。
6. 2026-10-16：增加验证实例，失败报告交回同一作业继续修改（有轮数上限）；恢复直接推送作为可选完成方式，
   是否可推由 Forgejo 分支保护决定，风险声明与验证失败强制 PR；增加 Agent 审核 PR；`CAP_ai_agent_budget_high`
   移到二期。同日确认 Agent 审核 PR 按 §3.10 实现（只发 `COMMENT`，一期不审 fork PR）。

待确认：R-069 约定解析简化；R-041 讨论转执行的默认拆分；持久目录 schema、Provider
捕获接口与备份流程的接口评审。模式 1 的固定 CLI 认证接法、失效后重新入队与进程切换仍是待验证细节；
模式 2 留作后续提案，不阻塞沿模式 1 继续设计。用户已明确暂不实现，不据此升级部署或修改可执行契约。

2026-10-23 补充决定：使用权收敛为单一 `CAP_ai_agent_use`，组内成员可操作全部启用 Agent，
取消动作/实例/终端/个人预算分权与独立否决表，保留仓库访问、任务批准和分支保护。此决定取代上文历史分层授权与二期高预算组计划。
权限规则复杂度由高降为低；接入实现仍为中等（目录身份对应、事件失效与发布前复核）。整体编排仍为高复杂度，
原因是多项目并发、凭据刷新、任务取消、验证发布与恢复，不因单组改动而视为这些部分已实现或已验收。

2026-10-23 高优先级修正：主动停止/撤权/批准失效只保存不发布；目标前进须重新批准；验证规则变更或无法确认时走人工 PR；
用户明确将 R-065 改为发布边界，依赖只由已核验交付满足。组件修复与未完成的运行门禁分别记录在计划 §32。
