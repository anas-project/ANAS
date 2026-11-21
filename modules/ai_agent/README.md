# AI Agent 编排

让团队在 Forgejo 的 issue 里和 AI Agent 讨论需求、把结论写进仓库，并在获得显式批准后，由 Agent
在隔离实例中改代码、跑测试、开 PR。全过程可授权、可审计、可中断、可核算。

## 快速信息

<!-- generated:module-facts:start -->
| 项目 | 值 |
| --- | --- |
| Module | `ai_agent` |
| 版本 / revision | `0.1.0-r4` |
| 状态 | `developing` |
| 类别 | `app` |
| 运行时 | `compose` |
<!-- generated:module-facts:end -->

## 组件文档

这个组件将来要拆成独立项目 `anas-agent`，因此它的全部文档都放在本目录下，拆分时整体带走：

| 文档 | 内容 |
| --- | --- |
| [编排设计](docs/architecture/orchestration-design.md) | 交互模型、身份与凭据、架构、权限、安全边界、演进路线 |
| [技术实现](docs/technical.md) | 控制面结构与安全边界 |
| [与 Forgejo 互操作的规则](docs/forgejo-interop.md) | 改 `orchestrator` 代码前要遵守的边界与约定 |
| [要求](dev-docs/requirements/ai-agent.md) | 需求矩阵、17.0.1 目标基线与旧版历史实测 |
| [实施计划](dev-docs/plans/ai-agent.md) | 里程碑、检查表与 e2e 记录 |
| [2026-10-13 持久存储评审](https://github.com/anas-project/ANAS/blob/master/dev-docs/reviews/2026-10-13-persistent-storage-contract-review.md) | 目录字段、卷归档和原地恢复的 8 项问题及简化建议 |
| [持久目录与备份恢复](docs/architecture/persistence-and-recovery.md) | 已选同宿主池、Module 目录声明、登录卷与临时代码、契约调整和恢复顺序 |
| [DATA_PATH 存储方案](docs/research/data-path-storage-options.md) | 同宿主受管池的选择依据；跨机方式留作历史比较 |
| [集中账号与 CLIProxyAPI](docs/research/central-accounts-and-cliproxyapi.md) | 管理员配置、多项目并发、原生登录/取消与代理比较；未选定代理 |
| [看板应用接入 AI Agent](docs/research/kanban-integration.md) | 候选运行时与看板集成的原始调研 |
| [2026-10-16 需求复评](dev-docs/reviews/2026-10-16-requirements-review.md) | 需求与当前设计的矛盾、一期范围简化与补充建议 |
| [2026-10-13 编排设计审查](dev-docs/reviews/2026-10-13-orchestration-design-review.md) | 讨论实例、并行凭据、预算单位、结果移交与目录授权 |
| [2026-10-09 实例模型复核](dev-docs/reviews/2026-10-09-agent-instance-design-review.md) | 同 CLI 多账号、当前调用路径与未解决问题 |
| [设计评审](dev-docs/reviews/2026-09-05-orchestration-design-review.md) | 2026-09-05 基线的评审快照 |

## 当前实现状态

Module 保持 `developing`。运行服务接通身份引导、webhook 入库、周期对账，以及 2026-11-11 加入的
最小 inbox 消费：issue 评论中显式 `@` Agent 账号时，经单组策略判定后由该 Agent 在 issue 回复一条评论。
模型执行尚未接通（compute 缺双向持久 CLI 通道和作业退出确认），回复只如实说明“未生成回答”；
Forgejo 身份读取（信任任一外部认证源，拒绝本地账号）与只读 LDAPS 目录读取均已接入，真实 IAM、Samba 链路未验证。
目前**不能自动讨论、生成文档或执行代码**。历史组件和真实依赖测试结果保留在[计划](dev-docs/plans/ai-agent.md)。

目标模型为 **一种 CLI + 一个模型账号 = 一个可控制 Agent**，例如 `codex(xx@gmail.com)`、
`codex(work.api)`、`pi(test.api)`。每个实例有稳定 `agent_id`、独立认证与工作上下文及 Forgejo 机器人
身份。当前 `agent_runtimes` 注册表仍限制每种 CLI 一条，设计中的多账号示例**还不能用于配置部署**。

执行面、凭据恢复、目录投影和完整服务链路仍有阻塞或缺口，见
[2026-10-09 复核](dev-docs/reviews/2026-10-09-agent-instance-design-review.md)。

当前设计已确认（2026-10-15）：**每 Agent 一个容器，同一 Agent 支持多个项目并发，一期不做项目安全隔离**。
讨论、计划与执行共用容器，但每个作业保留独立工作目录、明确会话和任务分支。不同 Agent、宿主与控制面边界
保留；同容器项目代码可能互相访问。控制面统一发布任务分支 + PR，CLI 不持有 Git 写凭据。

模式 1 优先原生登录与刷新：固定设计版本 Codex `0.162.1` 使用一个 app-server、多 thread；Claude Code
官方 stable `2.1.287` 使用原生缓存、多作业进程，并发刷新仍需真实验证；Pi
`@earendil-works/pi-coding-agent@1.2.0` 复用原生文件锁。管理员每个 Agent 登录一次，项目无需重复登录；
正常刷新由 CLI 处理，失效后管理员重登。模式 2（CLIProxyAPI）仍是提案，不新增 token 分发或同步服务。
详见[编排设计 §5.5—5.6](docs/architecture/orchestration-design.md)及[固定版本研究 §9](docs/research/central-accounts-and-cliproxyapi.md)。

`/stop` 丢弃全部尾文、整条评论不进模型上下文、不调用模型，只取消指定任务；需要确认该任务的工具退出，
不能靠停共享容器完成。其他控制命令同样仅消费声明参数。状态评论由程序维护；当前取消、RPC 与上下文排除
尚未接通，不能据设计声称已可用。

DATA_PATH 与 Incus 同宿主，受管池位于 DATA_PATH 下；Module 声明持久目录，每 Agent 容器仅挂对应认证卷，
不备份整个 HOME、完整 clone 或 CLI session 缓存；必要未发布变更另存结果包。数据库、必要产物和登录卷纳入一致恢复点；备份须停止该 Agent
全部任务与刷新。恢复以能继续正确工作为准，不要求 CLI 内部状态。模板可通过 issue 请求修改，经 PR 合并生效。
目前只有 webhook 原文入库，没有完整 issue/评论同步。

容器停止后的进度恢复属于一期要求：正常停机前须保存所有任务的未发布改动、Git 基线和进度，保存失败阻止
正常停止/重建；启动后先对账提交/PR、授权与预算，再续接或重建上下文。异常退出只保证最近已确认检查点，
未保存增量可能丢失。用户 `/stop` 的任务不会因重启自动继续。详见[进度恢复设计](docs/architecture/persistence-and-recovery.md)，尚未实现。

设计基线为 Forgejo 17.0.1（与 `forgejo` Module 一致）与上述固定 CLI 版本，运行时注册表/镜像未升级。持久目录、Provider
备份恢复、登录并发和任务级取消均未完成验收；这些执行面部分仍未实现。单组权限组件进度见下文。

## 边界

它**不**做这些事：

- 不获得宿主 Docker socket、任意宿主目录或特权；仅挂载声明的本模块受管数据与配置；
- 模型生成代码只在经 `compute` Contract 管理的 Agent 容器内执行，不能在控制面进程或宿主 shell 执行；
- 不把管理凭据、Agent token 或 SSH 私钥写进 issue、评论、日志、镜像或 deployment manifest；
- 不自动合并 PR，也不自动批准高风险变更。

## 依赖的 Module、Capability 与 Contract

| 依赖 | 类型 | 接口/版本 |
| --- | --- | --- |
| `forgejo` | Module | 协作面：issue、标签、评论、仓库与身份 |
| `traefik` | Module | 发布 webhook 入站地址 |
| `relational_database` | 消费的 Contract | `>=1.0.0 <2.0.0` / `postgres` |
| `compute` | 消费的 Contract（仅在 `enabled` 时） | `>=1.0.0 <2.0.0` / `incus_container`、`incus_vm` |

只消费 PostgreSQL：编排状态用到数组列、JSONB 与作业租约，为一个没有 MariaDB 部署要服务的控制面
维护第二套方言不划算。

## 开启前要准备什么

`enabled` 是唯一的功能开关，但把它打开需要四样东西同时就位，缺一 Hook 就拒绝 apply：

1. **Forgejo 管理凭据**——由 ANAS 生成并托管，Hook 在 `after_start` 通过 Forgejo 自己的托管账号入口
   创建 `anas_ai_agent` 管理员，无需人工；
2. **仓库白名单**（`repository_allowlist`）——没在名单上的仓库，事件在入站处直接丢弃；
3. **每个启用运行时的固定镜像指纹**（`agent_runtime_images`）——每个值必须是 fingerprint 对象或 catalog/name/revision 对象，不接受旧字符串或 tag；
4. **`compute` 绑定**——批准后的作业得有地方跑。

```yaml
modules:
  incus:
    config:
      image_architecture: amd64
  ai_agent:
    config:
      enabled: true
      repository_allowlist: "anas-project/ANAS,anas-project/anas-agent"
      agent_runtimes: "codex,claude_code"
      agent_runtime_images:
        codex: {fingerprint: "<64hex>"}
        claude_code: {fingerprint: "<64hex>"}
      execution_isolation: incus_container
```

## 身份与凭据

每个 Agent 一个独立 Forgejo 账号（`agent-<id>`），由管理端 API 无人值守创建，不用于交互登录。
目标按 Forgejo **17.0.1**：控制面以专用管理员账号调用 `/admin/users/{u}/tokens` 发放每个 Agent 的
仓库限定 token，不再用 `Sudo` 代发。协作 token 使用 issue/repository 允许的 scope；文档发布
由控制面持有仓库写权限并检查目录，非文档变更仍需执行批准。Token scope 不提供目录级隔离。

`forgejo.go` 已改用管理端路径（管理员口令认证），TokenSink/模型调用未接通；
17.0.1 的 scope/仓库隔离与轮换未实测。15.0.7、16.0.5 历史结果见要求 §15 与计划，不能当成 17.0.1 通过证据。
轮换保持代次名称及“发新、保存、吊销旧”的顺序；失败补偿与重启恢复仍须按对应基线验收。

### 单一使用组（组件已实现，运行接入待验收）

仅使用 Samba AD 的 `CAP_ai_agent_use`：有效成员可操作全部启用 Agent，管理员也须入组。
Hook 已只声明 `ai_agent_use`；不再生成动作、运行时或终端组，不自动迁移旧组成员。
`PolicyEngine` 已取消角色分层、个人覆盖和独立否决，仓库角色只用于判断可访问性；组内 read 用户
可请求执行和终端操作。机器人仓库限定凭据、任务批准、预算与分支保护仍须保留。

每次判定都重新读取 Forgejo 仓库访问与目录成员资格；身份、目录、仓库或审计不可用时拒绝。
`Recheck` 要求传入批准时冻结的身份，再重新检查。服务入口只在 `@` 回复路径调用 `Decide`；两个身份读取器均已接入；目录事件订阅、
批准持久化、撤权停止任务及发布前复核尚未接通；重新入组不得恢复旧批准的完整行为尚未实现。
详见[设计 §6](docs/architecture/orchestration-design.md#6-权限模型)及[计划 §34](dev-docs/plans/ai-agent.md#34-单组权限组件迁移2026-10-23)。

### 目录属性变更说明

Agent 机器人是 Forgejo 本地机器账号；以下规则适用于人类操作者。

**身份键为 Forgejo 固定用户 ID、外部认证源与目录稳定标识的组合，用户名仅用于 API 定位。**
`RequestForEvent` 从已验签、落库的原始 webhook 读取 `sender.id`，不把 issue 作者或对账事件当作批准人。
管理员读取 `/users/{login}` 必须返回匹配的固定 ID、外部认证源（`source_id > 0`）、有效账号状态和 `login_name`，仓库权限响应也须是同一固定 ID
（17.0.1 的权限响应不含认证源与状态字段）；
本地账号一律拒绝。ANAS 自动配置的 Forgejo 只有 IAM OIDC 一个外部认证源，因此不核对具体源 ID；手动添加第二个外部源
会使该前提失效。只在 IAM 以目录稳定标识作为 OIDC `sub` 的前提下，`login_name` 才可用作目录查询键（未实测）。

`DIRKEY-R-004` 的剩余缺口是**真实 IAM → Forgejo 的对应关系和部署接线尚未验证**；不能只凭字段存在
就认定身份可靠，也没有按用户名、邮箱或人工成员表回退授权。组件通过不代表这条链路已可用。

| 目录侧变更 | 当前组件行为 | 验证范围 |
| --- | --- | --- |
| 登录名、邮箱、显示名改变 | 不作为授权键；API 定位找不到人或固定 ID 不匹配则拒绝 | 本地组件测试；真实改名/OIDC 绑定待验 |
| 直接、递归或主组成员变化 | 每次通过只读 LDAPS 查询 `CAP_ai_agent_use`，不依赖下次 OIDC 登录或 team 快照 | 查询与失败分支单测；真实 Samba 递归/主组语义待验 |
| 停用、到期、删除 | 拒绝停用/到期账号；找不到唯一稳定标识就拒绝 | 组件已测；运行任务取消和目录事件未接 |
| 用户名或目录路径被他人占用 | 固定 ID、稳定标识不匹配即拒绝；组查询重新按稳定标识定位 | 身份替换、查询期间变化反向测试通过 |
| 移组后重新加入 | 新请求重新查询；旧批准不得自动恢复 | 批准失效持久化尚未实现，不能验收通过 |

新代码不再读写 `agent_grant`、`agent_grant_deny`、`policy_override`；已有表保留历史数据，既不自动迁移授权，
也不删除数据。新审计记录固定用户 ID、认证源、目录标识、Agent 和来源事件；旧审计的新增身份字段保留未知值，
不根据旧用户名补造身份。原 `DIRKEY-R-006` 用户名撤权例外已不再使用。

## 事件入站

Forgejo 的系统 webhook 一次注册覆盖全实例。入站按这个顺序处理，任何一步不过都不进业务逻辑：

1. 校验 `X-Forgejo-Signature`（body 的 HMAC-SHA256，常数时间比较；secret 为空一律拒绝）；
2. 仓库不在白名单 → 丢弃；
3. sender 是本部署的 Agent 账号 → 丢弃；
4. payload 里带着本编排器自己写下的 run 标记 → 丢弃（第二重自触发防护）；
5. 落 `inbox_event`，主键就是投递 ID，重复投递写不进第二行；
6. 返回 `202`。

业务处理不在请求路径内。**重复投递只产生一次外部副作用**有两道保证：投递 ID 的主键管"同一条投递
送了多次"，outbox 的幂等键管"同一件事经 webhook 和对账两条路各来一次"。

对账按仓库游标周期扫描 `updated_at`，读取全部分页后入库，成功后推进游标；下次回读前一秒，
按投递 ID 去重。固定 Forgejo 17.0.1 的单 issue 评论接口一次返回全部评论，忽略 `page/limit`（16.0.5 实测，17.0.1 源码一致）；
客户端按此读取，响应不完整或超过既有 4 MiB 限额时报错，不把部分评论交给上下文。

2026-10-23 已修复组件的失败重试与依赖判断：明确未写入的 outbox 操作可再次认领，结果未知必须先查证，
不会被静默当成成功或自动重发；依赖只接受已确认成功的 `JobDone`，未知/取消/失败保持阻塞。
这些本地组件修复不代表自动消费、真实交付核验或完整运行恢复已经接通，详见[技术实现](docs/technical.md)。

## 配置

见[配置参考](../../docs/reference/configuration.md)中 `ai_agent.*` 一节，以及
[技术实现](docs/technical.md)。

## 所有可用配置参数

以下清单来自当前 `module.yml` 和 `anas config list`。`环境变量` 是渲染后的 Module 私有键；
不要把它当成首选配置接口。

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

### 查询和修改

```bash
anas config list ai_agent -w /srv/anas
```

```bash
anas config set ai_agent.repository_allowlist "anas-project/ANAS" -w /srv/anas
```

## 语言与时区

<!-- generated:localization:start -->
## 时区与语言 / Timezone and language

> 本节由 `localization.yml` 生成；请勿手工编辑。 / Generated from `localization.yml`; do not edit manually.

- Module version / 版本：`0.1.0-r4`（reviewed 2026-09-05）
- Timezone / 时区：`configured` — The orchestrator inherits ANAS TZ and renders every timestamp it writes into a status comment, a schedule or an audit record in that zone; the database stores UTC.
- Language scope / 语言范围：the orchestrator's own writing -- status comments, refusal and downgrade explanations, and generated issue form templates
- Selection / 选择方式：`deployment_default`
- ANAS global defaults / 全局默认：`default_language=applied`; `default_locale=not_consumed`
- Upstream format / 上游格式：ANAS canonical language tag
- Fallback / 回退：An unsupported value warns and falls back to English. This setting does not constrain the language a model replies in; that follows the issue's own conversation.
- Supported languages / 支持语言（2）：`en`, `zh-CN`
- Notes / 说明：The two values are the languages the orchestrator's own strings exist in. Agent replies are model output and are not translated by this module.

Evidence / 证据：

- [0.1.0 — agentLanguages](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/hook/main.go)
<!-- generated:localization:end -->
