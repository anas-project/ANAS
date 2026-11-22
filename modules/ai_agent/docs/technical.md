# AI Agent 编排技术实现

## 共享源码与构建传输设置

orchestrator 通过命名 `shared` 上下文编译当前仓库的 compute 类型与校验，不能静默从网络
取另一份 ANAS 共享实现。staging 必须用 `ANAS_SHARED_BUILD_CONTEXT` 指向匹配版本的绝对
源码根；`check-shared-build --json` 只核对输入字节/权限与声明，不读运行凭据、不执行 Docker。

Go 与 Alpine 运行层均接入既有 `DOCKER_HUB_REGISTRY`，显式 `GO_BUILDER_REGISTRY` 只覆盖
Go 层。pgx 等已声明第三方模块通过 `GO_MODULE_PROXY` 获取，缺省回退到 `GOPROXY_URL` 与
官方源，保留 `go.sum` 和 checksum database。代理与镜像源都是构建设置，不进入服务的
runtime environment，不携带代理凭据，也不改变租约和 guest 的权限。

独立 VM 构建门禁的范围见仓库 `test-env/fixtures/incus-shared-build/README.md`：源码和
build-only staging 分别实构并比较最终二进制。镜像可编译不代表 agent runtime、外部模型
调用、compute 作业或完整 Core `build/apply` 已验收，不据此开放尚未完成的运行路径。

本文记录 `ai_agent` Module 的控制面结构与安全边界。配置与操作见[中文 README](../README.md)，
验收依据见[需求矩阵](../dev-docs/requirements/ai-agent.md)。

<!-- generated:module-identity:start -->
> 状态：当前实现；对应 `0.1.0-r4` / `anas.module/v1`.
<!-- generated:module-identity:end -->

## Compose 拓扑

编排服务经 `work_instances` Resource 的控制网络投影连接宿主供给的 external bridge，不获取
Docker socket 或宿主服务权限。数据库连接仍独立，`traefik` 网络以 `gw_priority: 1` 保持默认
业务出口；要求 Compose 2.33.1+。控制桥连通、证书隔离与真实作业生命周期仍需实机验收。

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_ai_agent` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-ai-agent:0.1.0-r4` | `db, traefik, compute-control` | 2 |
<!-- generated:compose-topology:end -->

只有一个常驻服务。它 `read_only`、`cap_drop: ALL`、`no-new-privileges`、以 `65532` 运行，
没有宿主 Docker socket、没有 ANAS 数据树以外的挂载。持久可写路径是会话卷，保留控制面数据；另有短期 tmpfs。远端 CLI 会话的持久卷接入尚未实现，
不能据此推断 CLI 已可续接。Forgejo 走它发布的 HTTPS 地址，用内部 CA 校验。

## 服务接线与目标实例模型

2026-11-11：`main.go` 在引导、webhook 入库和对账之外接入 `consumer.go` 的 inbox 消费（每 2 秒一批），
只实现最小回复路径：已验签 webhook 的 `issue_comment`（`created`、非 PR）中显式 `@` Agent 账号 →
`RequestForEvent` + `PolicyEngine.Decide`（含拒绝审计）→ 以该 Agent 的 token 经 `Conversation.Say`
在同一 issue 新建一条评论，outbox 键为投递 ID，重投或重启不重复。拒绝时评论说明原因，不调用模型。
模型回答由 `Responder` 接口提供；部署实现 `UnavailableResponder` 返回 `ErrModelUnavailable`
（compute 尚无双向持久 CLI 通道和 guest 作业退出确认），评论如实说明“未生成回答”，不伪造结果。
2026-11-12：`IdentityReaders` 按交付的配置构建两个读取器。Compose 把 samba_dc 的共享只读 bind、
用户/组 DN、`OU=Cap` DN 和锚点属性传为 `AI_AGENT_LDAP_*`，使用组 DN 固定为 `CN=CAP_ai_agent_use,<Cap DN>`，
证书用已挂载的内部 CA（`AI_AGENT_LDAP_CA_FILE` 可改）校验；配置存在但无效时启动失败。
2026-11-13 经用户确认，Forgejo 读取器不再要求交付具体认证源 ID，而是信任任一外部认证源（`source_id > 0`）：
ANAS 自动配置的 Forgejo 只有 IAM OIDC 一个外部认证源；本地账号（Forgejo 管理员、Agent 账号，`source_id = 0`）
一律拒绝。前提是没有人手动添加第二个外部认证源，否则该前提会无声失效。未交付 LDAPS 绑定时目录读取器为 nil，
每次 `@` 都被拒绝并审计，回复“identity checks are unavailable”，启动日志列出缺失项。
token 只在内存：`TokenHolder` 接收 `TokenSink`，启动时对没有内存 token 的已登记身份执行一次 `Rotate`。
交互模板、排程、队列、串行回合与中断仍未接入；组件测试不代表自动讨论、文档生成或作业执行已可用。

当前 `Runtime` 混合 CLI 能力、Forgejo 账号和凭据引用，`NewRegistry` 拒绝重复 CLI id。目标模型
是每个 CLI + 模型账号对应一个稳定 `agent_id`，认证与工作上下文独立；见[设计](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/docs/architecture/orchestration-design.md)，
该配置尚未实现。

2026-10-12：`RenderStatus` / `UpdateStatus` 是程序逻辑；`ParseCommands` 清空无参数命令的 value，
但 `Invocation.Line` 保留原文，尚无统一的参数语法、按需模型调用和上下文排除流程。模板尚未支持 issue 配置请求。控制命令尾文丢弃符合新目标的一部分，不能继续将它单独列为缺陷。

目标基线已改为 Forgejo 17.0.1；客户端已改用管理端 token API（管理员口令认证，无 Sudo），未对真实实例验收。
目标要求业务文件与受管池在 DATA_PATH；现有 sessions 挂载与 Incus 卷不等于已实现该布局和备份。
已确认的统一任务分支/PR 发布及冲突处理见[设计](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/docs/architecture/orchestration-design.md) §5.6.1，
上游接口证据见[兼容性研究](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/docs/research/forgejo-api-compatibility.md)。

2026-10-12 后续核对：`inbox_event.payload` 保存已接受 webhook 的原始内容，不是完整 issue 镜像；
`reconcilePayload` 仅合成编号、状态与更新时间。2026-10-23 为 `IssuesUpdatedSince` 补齐分页：
逐页读到空页，按编号去重；请求失败或重复页没有进展时返回错误，不返回部分上下文。
同日实测纠正了 `Comments` 的接口假设：固定 16.0.5 单 issue 评论接口一次返回全部评论，不使用 `page/limit`；
已撤回错误的翻页循环。响应不完整或超过既有 4 MiB 限额时拒绝，正常消息持久保存仍未接。
对账完整入库后才推进游标，下次回读游标前一秒，避免漏掉同秒更新；多页读取仍不是原子快照。
没有 issue/评论快照消费闭环。目标复用现有数据库保存每轮实际正常输入与恢复摘要。
恢复标准已改为能继续正确工作，不强制保存/恢复 CLI 私有 session。2026-10-13 已选择同宿主受管池
落在 DATA_PATH 下，Module 显式声明持久目录：登录认证卷保留，代码和 CLI 缓存临时保存；API key
沿用 Secret Store，数据库和必要成果仍保留。卷导出须进入一致恢复点并停止 Incus 写入者，不能只备份
父目录或停止 Compose。详见[持久化设计](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/docs/architecture/persistence-and-recovery.md)，这部分仍为设计，schema/备份接口未实施。

同日后续评审收敛为目录清单、现有卷接口与 meta 归档通道，复用停止事务/恢复保护记录；原地保池恢复
仍待定稿，恢复保持停止。详见[评审](https://github.com/anas-project/ANAS/blob/master/dev-docs/reviews/2026-10-13-persistent-storage-contract-review.md)。

2026-10-15 目标拓扑改为每 Agent 一个容器，讨论/执行共用，同 Agent 多项目并发、一期不做项目安全隔离。
Codex `0.162.1` 建议单 app-server 多 thread，Claude `2.1.287` 原生缓存并发需实测，Pi `1.2.0` 复用文件锁。
`/stop` 只取消目标任务并确认工具退出，不停止共享容器；`TurnQueue.Interrupt` 取消 context、宿主 `incus exec`
客户端退出都不能证明 guest 工具停止。`ExecStdin` 丢弃输出，也不能承载原生双向 RPC。认证白名单挂载与
备份全 Agent 停写仍待接入。旧的 `workspace_scope: repo|job` 配置已于 2026-11-22 删除，容器归属尚未实现。

## 配置契约

| 路径 | 类型 | 约束 | 默认值 | 默认来源 | 环境变量 | 输入必填 | 必须解析 | 敏感 | 可编辑性 | 影响 | 作用 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `ai_agent.agent_runtime_images` | string | `format: json_object` | `""` | `static` | `AI_AGENT_AGENT_RUNTIME_IMAGES` | 否 | 否 | 否 | 是 | `container_recreate` | runtime id → 结构化镜像引用；Core 冻结映射 |
| `ai_agent.agent_runtimes` | string | `pattern: ^(?:[a-z][a-z0-9_-]{0,31}(?:,[a-z][a-z0-9_-]{0,31})*)?$` | `""` | `static` | `AI_AGENT_AGENT_RUNTIMES` | 否 | 否 | 否 | 是 | `container_recreate` | 启用哪些 Agent 运行时；标签、issue 模板与能力组都由注册表据此生成 |
| `ai_agent.daily_budget_usd` | int | `0..100000` | `20` | `static` | `AI_AGENT_DAILY_BUDGET_USD` | 否 | 否 | 否 | 是 | `reconcile` | 部署级每日花费上限；超限中断作业并回写说明 |
| `ai_agent.db_name` | string | — | `ai_agent` | `static` | `AI_AGENT_DB_NAME` | 否 | 否 | 否 | 否：`migrate-ai-agent-database` | `data_migrate` | 编排状态所在的数据库名 |
| `ai_agent.db_type` | enum (`auto`, `postgres`) | — | `auto` | `static` | `AI_AGENT_DB_TYPE` | 否 | 否 | 否 | 否：`migrate-ai-agent-database` | `data_migrate` | 编排状态的数据库接口，只支持 postgres |
| `ai_agent.domain_prefix` | string | `length: 1..63`; `pattern: ^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$` | `agent` | `static` | `AI_AGENT_DOMAIN_PREFIX` | 否 | 否 | 否 | 是 | `container_recreate` | webhook 入站地址的主机名前缀；改它需要重新登记 webhook |
| `ai_agent.egress_allowlist` | string | `pattern: ^(?:[a-z0-9.*-]{1,253}(?::[0-9]{1,5})?(?:,[a-z0-9.*-]{1,253}(?::[0-9]{1,5})?)*)?$` | `""` | `static` | `AI_AGENT_EGRESS_ALLOWLIST` | 否 | 否 | 否 | 是 | `reconcile` | 除 ANAS 模块外工作实例可访问的目的地；尚未生效，目前只能访问 ANAS 模块 |
| `ai_agent.enabled` | bool | — | `false` | `static` | `AI_AGENT_ENABLED` | 否 | 否 | 否 | 是 | `container_recreate` | 唯一功能开关；打开需要管理凭据、仓库白名单、固定镜像与 compute 绑定同时就位 |
| `ai_agent.execution_isolation` | enum (`auto`, `incus_container`, `incus_vm`) | — | `auto` | `static` | `AI_AGENT_EXECUTION_ISOLATION` | 否 | 否 | 否 | 是 | `container_recreate` | 向 compute Provider 申请的隔离档：系统容器共享宿主内核，VM 有独立 guest kernel |
| `ai_agent.job_wallclock_minutes` | int | `1..1440` | `60` | `static` | `AI_AGENT_JOB_WALLCLOCK_MINUTES` | 否 | 否 | 否 | 是 | `reconcile` | 单个作业的墙钟硬上限；超限中断 |
| `ai_agent.language` | string | — | — | `inherited` | `AI_AGENT_LANGUAGE` | 否 | 是 | 否 | 是 | `reconcile` | 编排器写入 issue 的状态评论与说明所用的语言 |
| `ai_agent.reconcile_interval_seconds` | int | `30..86400` | `300` | `static` | `AI_AGENT_RECONCILE_INTERVAL_SECONDS` | 否 | 否 | 否 | 是 | `reconcile` | 对账扫描的间隔，用来补回 webhook 漏掉的事件 |
| `ai_agent.repository_allowlist` | string | `pattern: ^(?:[A-Za-z0-9._-]{1,64}/[A-Za-z0-9._-]{1,100}(?:,[A-Za-z0-9._-]{1,64}/[A-Za-z0-9._-]{1,100})*)?$` | `""` | `static` | `AI_AGENT_REPOSITORY_ALLOWLIST` | 否 | 否 | 否 | 是 | `container_recreate` | 参与编排的仓库；不在名单上的事件在入站处直接丢弃 |

十四项全部经 `.env` 进入控制面容器。`enabled` 是唯一功能开关，Hook 在 apply 早期就把它的四个前置
条件判掉；其余参数要么是入站与执行的边界（白名单、镜像指纹、隔离档），要么是硬上限（预算、墙钟）。

## 控制面分层

| 文件 | 职责 |
| --- | --- |
| `config.go` | 读环境、解析仓库与镜像指纹、失败即拒；`enabled` 的全部前置条件都在这里判 |
| `registry.go` | Agent 运行时注册表：模型、原生思考强度、能力、镜像 |
| `forgejo.go` | 管理端 API：建账号、发 token、加 SSH key、注册系统 webhook、对账读取 |
| `ingress.go` | 验签、白名单、自触发过滤、落 inbox、返回 202 |
| `consumer.go` | inbox 消费：`@` 回复路径、策略判定、模型边界 `Responder`、内存 token 持有与重启轮换 |
| `reconcile.go` | 周期对账与 outbox 幂等键 |
| `bootstrap.go` | 身份发放与轮换、webhook 登记 |
| `postgres.go` / `store.go` | 权威状态：inbox、outbox、身份、webhook、游标、审计 |
| `redact.go` | 出站脱敏 |

## 为什么控制面代码不认识运行时的名字

`registry.go` 是唯一写着 `codex`、`claude_code`、`pi` 的文件，其他文件一律通过 `Runtime` 结构体
取值。新增一个运行时只需要三件事：加一条注册表条目、实现适配器、提供固定 fingerprint 的镜像；
标签与 issue 模板由注册表生成；使用组固定为 `CAP_ai_agent_use`，不按运行时或实例生成权限组。

思考强度**不做统一词表**。各运行时的档位名称与档数不同，强行映射会造出某个运行时上不存在的档位，
也会让人以为跨 Agent 的 "high" 是同一件事。因此 `EffortLevels` 存的是运行时自己的原生取值，非法
取值被拒绝时会把可选项列出来。当前 Pi 条目将此字段留空，但这不是经验证的上游能力；模型、强度、认证与续接须按所选 CLI 版本和
provider 实测，不能据当前内置目录宣称支持范围。

单元测试 `TestControlPlaneDoesNotBranchOnRuntimeName` 直接扫描包内源码，任何在 `registry.go` 之外
出现的运行时 id 都会让测试失败。

## 从固定版本上学到的、写进代码的五条

下表仅解释**旧 15.0.7 客户端**的历史约束，不适用于 17.0.1 基线；它们来自旧版实测（结论见
[要求文档 §15](../dev-docs/requirements/ai-agent.md)）。每一条都推翻了实现里的一个假设：

| 上游事实 | 代码里的落点 |
| --- | --- |
| 没有 `/admin/users/{u}/tokens`，发 token 只在 `/users/{u}/tokens`，且拒绝 token 认证 | `tokenPath` + `sudo()`；管理凭据因此必须是口令 |
| `repositories` 是 `[{owner,name}]` 对象数组，字符串会 unmarshal 失败 | `ForgejoTarget` |
| 带仓库限定的 token 只能配 issue/repository 两族 scope | `discussionScopes` 与 `repositoryScopedScopes` 的一致性测试 |
| token 名与 key 标题按用户唯一 | `tokenNameFor` / `keyTitleFor` 带代次 |
| `GET /admin/hooks` 只列系统 webhook；旧客户端未带 `is_system_webhook` 建成的是默认 webhook 模板（不对已有仓库投递），所以曾被误读为“列表恒空”（2026-11-22 纠正）；服务端还会展开事件族 | 创建时带 `is_system_webhook: "true"`，以系统 hook 列表判存在，记录的 id 不在列表即删除重建；只按 URL 与指纹判漂移 |

单元测试里的 `fakeAdmin` 复现了后三条（名称唯一、空列表、事件展开），所以这些不是"跑真实环境才发现
得了"的问题——现在本地就会红。

## 幂等：两把锁管两件不同的事

一次外部副作用只发生一次，靠的是两个不同的键，因为要防的是两件不同的事：

| 要防的 | 键 | 在哪 |
| --- | --- | --- |
| 同一条投递被送了多次 | `X-Forgejo-Delivery` → `inbox_event` 主键 | `Ingress.Accept` |
| 同一件事经 webhook 与对账各来一次 | `<仓库>#<issue>:<种类>:<判别式>` → `outbox_write` 主键 | `Outbox.Do` |

只有前者会漏掉后者：对账重建出来的事件带的是自己的确定性投递 ID，和 webhook 的投递 ID 不同，
必然写进 inbox；真正把外部写操作收敛成一次的是 outbox 的幂等键。反过来只有后者也不行——那样每次
重复投递都会白跑一遍处理逻辑。两个都要。

对账的投递 ID 由 `仓库 + issue 号 + updated_at` 推出，因此对同一个没变化的 issue 扫两遍产生的是
同一个 ID，会被 inbox 去重；用随机 ID 会让每次扫描都变成一场事件风暴。

2026-10-23：`Outbox.Do` 每次只保护一个外部写操作。已完成的同键调用返回 `false, nil`；
只有明确没有外部改动的 `WriteNotApplied` 错误，才将记录标为 `retryable`，下次同键调用原子认领重试。
客户端将发送前编码/请求构造失败及 HTTP 401/403/429 拒绝标为未写入；超时、5xx、回执解析失败均保留
`ErrWriteUnresolved`，不能盲目重放。成功后本地完成记录失败也保留该错误；相同键但不同种类/目标返回
`ErrWriteConflict`。PostgreSQL 迁移为旧记录补 `retryable=false`，不会自动释放历史未完成预约。
结果未知须先查远端并确认没有活跃写入者；通用自动对账/恢复及状态评论等全部写路径接入仍未实现。

队列现在只把 `JobDone` 当作依赖满足；不存在、取消、失败、阻塞或仍运行的前置均阻塞下游。真实消费者
仍需核验交付后才设置 `JobDone`：代码等待合并/直接提交，文档等待约定的固定产物可读，不能仅凭 issue 关闭放行。

## 隔离数据库与 Forgejo 组件回归

`reliability_live_test.go` 新增两个 opt-in 用例：`TestPostgresOutboxMigrationAndRecovery` 从旧 outbox
表结构迁移，验证重复迁移、并发重试及重新连接后的状态；`TestForgejoReliabilityAgainstLiveDependencies`
在固定 Forgejo 16.0.5 创建 105 个 issue 和 105 条评论，验证 issue 全分页、评论完整读取和对账去重，并在真实写入成功后注入
响应丢失，重新连接数据库后确认没有第二条评论。测试默认跳过，不把 HTTP stub 当成这些检查的通过证据。

仅向专用测试数据库提供 `AI_AGENT_TEST_DSN`，向专用 Forgejo 提供 `AI_AGENT_TEST_FORGEJO_URL` 和
`AI_AGENT_TEST_FORGEJO_TOKEN`；凭据从受限文件加载，不写进命令参数或报告。用例创建独立 schema 和随机命名
仓库，结束时仅清理自己创建的对象；异常退出仍需按测试记录核对残留。可用以下选择器运行：

```sh
go test ./modules/ai_agent/orchestrator -run '^(TestPostgresOutboxMigrationAndRecovery|TestForgejoReliabilityAgainstLiveDependencies)$' -count=1 -v
```

这验证数据库与协作 API 组件，不等于完整 daemon 重启、授权撤销或 CLI 作业恢复通过。受测版本、镜像/源码摘要
及真实结果记录在配套计划；不能把其他 PostgreSQL 版本的兼容结果转记为当前 Module 镜像验收。

## 轮换为什么是"先发后吊销"

顺序是：发新凭据 → 确认落库 → 吊销旧凭据。任何一步失败都会把刚发的那个吊销掉。

触发它的是 `Bootstrapper.Reconcile` 里的年龄判断，不是外部调度：`AGENT-R-007` 要求轮换无人值守，
而"有个入口可以调用"不等于"会被调用"。

这个顺序的取舍是明确的：最后一步（吊销旧的）失败会留下旧凭据仍然可用，下一轮对账能看见并收敛；
而反过来先吊销再发新，中间任何失败都会留下一个**没有任何可用凭据**的账号，需要人工介入。宁可多
一个待收敛的旧凭据，不要一个断掉的身份。要绝对避免的是双活，所以失败路径一定回收新凭据。

## 脱敏是值级的，不是调用点级的

`Redactor` 持有已知的敏感值，任何要出去的字符串——日志、错误、审计 reason——都过一遍替换。这样做
而不是"在每个调用点小心一点"，是因为后者不是一种强制：HTTP 传输错误会回显请求 URL，数据库驱动会
打印连接串，两者都不在人会想到的调用点上。短于 8 字节的值不进脱敏表：那种长度的值本来就猜得出来，
把它加进去只会把无关文本一起抹掉。

## 目录属性变更的实现侧

2026-10-23 已替换单组权限组件，完整业务链路尚未接通：

- `hook/main.go` 清理本 Module 的旧能力声明，仅输出 `ai_agent_use`，保留其他 Module 的声明。
  `identity.groups` 仍按通用规范选择 `ai_agent_` 前缀；不修改目录成员，不导入旧组授权。
- `RequestForEvent` 只接受已验签落库 webhook 的真实 `sender.id` 和来源事件，不接受对账合成作者。
  `NewPermissionReader` 先以管理员读取 `/users/{login}` 核对固定 ID、外部认证源（`source_id > 0`，拒绝本地账号）、
  `active`、`prohibit_login` 和 `login_name`，再读仓库权限并要求同一固定 ID；17.0.1 的权限响应不含这些身份字段。不再请求 `/user/teams` 或使用 Sudo 读取使用权。
  信任任一外部认证源的前提是 Forgejo 只配置了 IAM OIDC 一个外部源；`login_name` 作为 anchor 的前提是
  IAM 的 OIDC `sub` 即目录稳定标识，两者都未在真实环境验证。
- `directory.go` 复用已有 `go-ldap/v3` 依赖，只接受验证证书的 LDAPS 与只读 bind 凭据。按稳定属性唯一查询账号，
  检查停用/到期状态，以 AD 递归匹配及完整 SID 主组查询检查使用组。查询错误或歧义拒绝；查询期间再次核对
  稳定身份/有效状态，避免沿用被回收的 DN 或已改变的主组。真实 Samba 查询仍待验。
- `PolicyEngine` 每次读取目录与仓库，不保存授权缓存；只要求人的仓库可访问性，不由角色派生动作等级。
  `Recheck` 要求批准时的 `Principal` 三元组，身份变化即拒绝；审计失败不会返回放行结果。
- 审计新增 `forgejo_user_id`、`auth_source_id`、`directory_anchor`、`agent`、`event_id`。
  迁移为旧行保留 0/空值，不从用户名补身份；旧 grant/override/deny 表不删除、也不再读写。
  `TestPostgresPolicyAuditMigration` 覆盖旧表重复迁移和重连，需 `AI_AGENT_TEST_DSN` 才实际运行。

本地测试覆盖组内 read 用户、管理员未入组、账号停用/到期、同名身份替换、目录故障、证书拒绝及审计失败；
测试替身不证明真实 OIDC 和 Samba 语义。`DIRKEY-R-004` 的生产身份绑定缺口继续保留；
`DIRKEY-R-006` 的用户名撤权例外不再使用。

**尚未接通**：目录事件订阅、
批准保存及永久失效、运行任务/终端停止、开始/恢复/发布前实际调用。inbox 消费已对 `@` 回复调用
`PolicyEngine.Decide`，Forgejo 与 LDAPS 读取器均已接入，但真实 IAM、Samba 链路未验证；
不能通过创建使用组就宣称可用，更不能将重新入组理解为恢复旧批准。

## 与需求矩阵的对应

| 需求 | 落点 |
| --- | --- |
| `AGENT-R-001` | `module.yml` 固定 `0.1.0-r1` 镜像 tag，`status: developing` |
| `AGENT-R-002` | `docker-compose.yml`：无 socket、仅受管数据/配置挂载、`cap_drop: ALL`、非 root |
| `AGENT-R-003` | `postgres.go` 的 schema 与 `store.go` 的 `Store` 接口；进程内不留权威状态 |
| `AGENT-R-004` | `hook/main.go` 的 `validateEnabled` 与 `config.go` 的 `requireEnabledPreconditions` |
| `AGENT-R-005` | `bootstrap.go` `EnsureUser` |
| `AGENT-R-006` | `discussionScopes` + `CreateToken(repositories)` + `EnsureCollaborator`；退化路径 `ScopingPerRepoAccount` 保留未启用 |
| `AGENT-R-007` | `bootstrap.go` `Rotate` 与 `abandon` |
| `AGENT-R-008` | Hook 的 `adminAccount`，只在控制面容器内使用 |
| `AGENT-R-009` | `EnsureWebhook`：按 id 判存在、按 URL 与密钥指纹判漂移 |
| `AGENT-R-010` | `redact.go`，以及 Hook 不回显 `local-admin` 输出 |
| `AGENT-R-011` | `ingress.go` `serveWebhook` |
| `AGENT-R-012` | `inbox_event` 主键 + `RecordDelivery` |
| `AGENT-R-013` | `reconcile.go` `Sweep` |
| `AGENT-R-014` | `ByAccount` 过滤 + `RunIDFromPayload` 二次去重 |

## compute 镜像配置冻结

镜像配置改为结构化对象：Forgejo 为单对象，AI Agent 为 runtime→对象映射。Core 通过显式
`spec_from` 投影，在 Hook calculate 前解析。运行时容器只接收冻结摘要：Forgejo 读取租约
allowlist，AI Agent 读取 JSON 镜像绑定。Agent Hook 使用与 manifest 参数一致的
`AI_AGENT_AGENT_RUNTIMES`，Compose 向 orchestrator 映射为 `AI_AGENT_RUNTIMES`。本轮未引入新依赖。

Incus 的 `image_architecture` 必须显式描述目标 daemon。受信 bundle 目录当前为空；ensure 在
登记信任前检查租约 project 中现有镜像的 fingerprint、架构与类型，缺失直接失败，不查询 alias
或重建。自动导入/烘焙仍待实现。快照及回滚语义见 [compute 契约](../../../contracts/compute/docs/technical.md)。

## 租约命名密钥生命周期

Core 已接入独立的 32 字节 compute `LEASE_SECRET`，与客户端证书分开生成和复用。Deployment 与
resource state 只保存引用；消费者接收敏感 base64 投影，备份恢复保留同一密钥，不参与凭据轮换。
详见 [compute 生命周期契约](../../../contracts/compute/docs/technical.md#独立租约命名密钥)。
专属轮换命令和生产 HTTP 发布仍待实现。

## 应用目录

不发布独立人员卡片；原因声明在 module.yml 的 applications_not_published。该 Module 的服务协议或管理入口由现有集成方使用。


AI Agent 的 `identity.groups` 声明从现有能力列表选取 `ai_agent_` 前缀名称及中英文介绍，Core 合并到部署共享分组清单。Hook 仅声明 `ai_agent_use`；清单保留通用 `ai_agent_` 前缀规则。不自动迁移旧组成员，也不增加能力开关。
