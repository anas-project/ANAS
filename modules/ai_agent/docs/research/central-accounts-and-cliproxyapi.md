---
doc_type: research
created: 2026-10-14
updated: 2026-10-15
evidence_as_of: 2026-10-15
---

# 管理员集中账号与 CLIProxyAPI 接入比较

本文比较两种调用方式的可行性、隔离与风险，不是配置手册或已通过验收的方案。
当前目标是管理员登录多个账号，每 Agent 一个容器，同 Agent 多项目并发，一期不做项目安全隔离；继续仅整理设计。
设计入口：[编排设计 §5.5.3—4](../architecture/orchestration-design.md)；执行记录在
[配套计划 §21](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/dev-docs/plans/ai-agent.md)。

> 同日后续选择：用户已选**模式 1**继续设计，模式 2 保留提案。一次登录后的刷新、项目隔离、失效恢复及
> Mac 多终端与容器的区别，统一见[编排设计 §5.5.5](../architecture/orchestration-design.md)，不在本文复制生命周期。
> 下文保留两种方式的取舍依据，不表示仍需重新选择模式，也不是实施授权。
> **2026-10-15 当前结论见 §9**：每 Agent 一个工作容器，优先原生登录与刷新，无需认证专用容器/跨容器 token 分发。
> §1—8 保留 2026-10-14 的比较/核验历史；其中项目隔离、逐项目 HOME、控制面刷新/导出推荐由 §9 取代。
> 2026-10-14 选定的稳定版设计基线见 §8：Codex 0.162.1、Claude Code stable 2.1.287、Pi 1.2.0。
> §7 保留旧注册表核验历史，其旧版能力和升级建议不再作为当前设计目标。

## 1. 两个模式解决什么

| 项目 | 模式 1：官方认证入口直接调用 | 模式 2：经 CLIProxyAPI 调用 |
| --- | --- | --- |
| 账号管理 | 管理员绑定多个账号/凭据，形成多个 Agent | 同样由管理员配置；上游登录状态交给代理管理 |
| 请求路径 | 项目 CLI → 服务商 | 项目 CLI → 受限调用入口 → CLIProxyAPI → 服务商 |
| 执行实例得到什么 | 所选上游 token/API key；文件模式另受单写者限制 | 目标为仅得到受限代理调用凭据；上游 token 留在代理，尚需验证 |
| CLI 能力 | 按官方支持的认证方式工作 | CLI 仍读写代码和执行工具，代理主要转换模型协议；兼容 API 不等于完整兼容 |
| 项目隔离 | ANAS 的工作区、进程、网络、上下文与权限 | 同样需要 ANAS 隔离，另有代理入口与路由边界 |
| 新增维护 | 授权/刷新适配；无额外模型流量服务 | 常驻依赖、协议转换、路由、刷新、流式取消、日志和恢复 |

两个模式都能表达“管理员统一配置”。模式 2 的优势是集中持有真实凭据、减少各 CLI 的认证适配；
它不会自动把个人订阅变成组织 API，也不会提供额外额度。按现有模型，Agent 仍为 `CLI + 账号`，
例如 `pi + ChatGPT 账号 A`；界面必须区分 CLI、实际模型与账号，不能把“使用 Claude Code”当成模型一定是 Claude。

**模式 1 已选为当前设计方向；团队共享优先使用官方 API 凭据或明确允许的组织用法仍是使用范围建议。**
仅当需要把长期凭据移出执行实例、或存在具体协议转换需求，再选择已验证的现成代理。
模式 2 目前是候选，不将两套调用路径同时建设为必选框架。

## 2. 订阅账号的使用边界

“同一个人的多个项目”与“多人共用管理员的个人订阅”必须分开；两者在技术上都能发起请求，不代表上游
允许相同使用范围。管理员配置 ANAS 的权限不能替代服务商授权，也不能由容器隔离消除账号停用风险。

**Claude**：官方目前将订阅 OAuth 定位为原生应用使用，禁止第三方收集/托管订阅会话及代用户转供
Free/Pro/Max 凭据；允许用户本人登录未修改的 Claude Code，并区分客户为自己的授权用户配置 API key。
因此 `setup-token` 是认证入口，不能当成订阅转通用 API 的许可。多人共享订阅与 CLIProxyAPI 转供均有
明确限制风险，不能保证不会被停用；团队 API 与个人订阅不应混用结论。
[官方认证与凭据使用说明](https://code.claude.com/docs/en/legal-and-compliance#authentication-and-credential-use)。

**ChatGPT / Codex**：官方 Sign in with ChatGPT 支持用户授权开源/本地应用使用其计划额度，并给出同一
用户、同一工作区迁往自托管 VM 的流程；收费或远程托管应用另有接入说明。它不是管理员把个人订阅提供给
任意其他用户的通用许可。自托管多人 ANAS 的适用范围未由这些资料证明，不作“所有代理违规”或“肯定安全”
的断言。[官方范围](https://developers.openai.com/siwc/token-sharing-open-source)、
[自托管 VM](https://developers.openai.com/siwc/token-sharing-open-source/self-hosted-vms)。

CLIProxyAPI 的 MIT 开源许可仅涉及其代码；README 声明支持某种登录，不代表模型服务商认可该部署方式。
不按社区传言估算封号概率。这里是技术选型风险记录；沿用既有决定，不实现条款自动判定器。

## 3. CLIProxyAPI 实际核对结果

2026-10-14 读取上游 `router-for-me/CLIProxyAPI`，固定源码基线
[`bf9341629ef2300ac9d846a2e80fe2756f63a671`](https://github.com/router-for-me/CLIProxyAPI/commit/bf9341629ef2300ac9d846a2e80fe2756f63a671)。
它是本次研究基线，**不是 ANAS 已选版本**。没有运行代理、登录账号或证明具体 CLI 组合可用。

| 核对点 | 已观察到的机制 | 对 ANAS 的含义 |
| --- | --- | --- |
| 入口 key | 基础 `config_access` 仅检查 key 是否在集合，返回调用身份；没有仓库或账号授权判定 | 为每个项目发不同 key 不足以限制它能调用的上游账号；不能把基础认证当多租户隔离 |
| 账号选择 | 支持轮换与会话绑定；已绑定认证不可用时有重新选择逻辑 | 会话绑定不是账号身份保证，可能破坏 `agent_id/account_ref`、批准与费用归属 |
| 日志 | 关闭完整请求日志后，仍有错误日志及请求正文临时落盘路径 | 不能承诺 `request-log: false` 等于不保存代码/提示词；需核验错误、临时文件和清理路径 |
| Codex 路径 | 代码分别处理原生 Codex 后端和 SIWC；SIWC 有单独认证材料与官方 API 地址 | 不能笼统认定其所有 Codex 登录都是 SIWC；实际路由与授权流程必须一起验证 |
| 协议适配 | Codex 执行器会转换请求并处理/移除部分字段 | 能聊天不证明工具调用、推理续接、上下文压缩或流式结束完全兼容 |

逐项源码依据：

- [基础入口认证](https://github.com/router-for-me/CLIProxyAPI/blob/bf9341629ef2300ac9d846a2e80fe2756f63a671/internal/access/config_access/provider.go)，
  [认证管理器](https://github.com/router-for-me/CLIProxyAPI/blob/bf9341629ef2300ac9d846a2e80fe2756f63a671/sdk/access/manager.go)。
- [账号选择器](https://github.com/router-for-me/CLIProxyAPI/blob/bf9341629ef2300ac9d846a2e80fe2756f63a671/sdk/cliproxy/auth/selector.go)。
- [请求记录中间件](https://github.com/router-for-me/CLIProxyAPI/blob/bf9341629ef2300ac9d846a2e80fe2756f63a671/internal/api/middleware/request_logging.go)，
  [错误日志写入](https://github.com/router-for-me/CLIProxyAPI/blob/bf9341629ef2300ac9d846a2e80fe2756f63a671/internal/logging/request_logger_writer.go)。
- [Codex 凭据分流](https://github.com/router-for-me/CLIProxyAPI/blob/bf9341629ef2300ac9d846a2e80fe2756f63a671/internal/runtime/executor/codex_executor_auth.go)，
  [请求转换与执行](https://github.com/router-for-me/CLIProxyAPI/blob/bf9341629ef2300ac9d846a2e80fe2756f63a671/internal/runtime/executor/codex_executor_execute.go)。

当前示例使用 v8 字段，客户端 key 为 `access.api-keys`、认证目录为 `oauth.auth-dir`，不要照搬旧教程。
示例监听所有接口、TLS 关闭；管理端默认不开放远程且空密钥禁用管理 API。这些默认值不适合不加边界地
暴露给项目容器。基础认证在没有认证 provider 时放行，因此 ANAS 若接入须显式拒绝空客户端 key 配置，
并检查模型入口、管理入口与升级后实际行为。
[版本配置示例](https://github.com/router-for-me/CLIProxyAPI/blob/bf9341629ef2300ac9d846a2e80fe2756f63a671/config.example.yaml)、
[入口路由](https://github.com/router-for-me/CLIProxyAPI/blob/bf9341629ef2300ac9d846a2e80fe2756f63a671/internal/api/server_routes.go)、
[认证结果处理](https://github.com/router-for-me/CLIProxyAPI/blob/bf9341629ef2300ac9d846a2e80fe2756f63a671/internal/api/server_middleware.go)。

## 4. 项目隔离需要守住哪些边界

这些是把既有隔离、账号归属、预算和幂等要求应用到代理候选的评审点，不新增验收 ID，不声称当前已满足。

1. **代码与上下文**：每仓库讨论实例、每执行 job 独立实例；HOME/session 与输入仅属于当前项目。
   使用同一个账号不会必然混入另一项目的对话，但应用必须禁止复用另一项目 session/response ID、缓存
   标识或云端连接器授权。模型请求本身需要携带当前项目内容，代理也会看到这些内容。
2. **调用权限**：沿用 ANAS 用户的仓库权限与 Agent 使用权组。若发作业令牌，其服务端绑定需固定到
   当前 job、仓库、Agent、有效期与允许模型/操作；客户端自填账号 header 或 model 前缀不能作为授权依据。
   撤销应阻止新请求并取消在途请求，但不能撤回已经发给上游的数据或已经消耗的额度。
3. **固定身份**：账号 A 不可用则等待/报错，不自动落到账号 B；客户端也不能绕过绑定改选其他账号。
   保留实际 provider、model、account_ref 和请求归属，不能只记模型别名。ANAS 作业权不能直接替代上游认证。
4. **网络与凭据**：实例只允许访问获准的调用入口；无代理管理端、认证目录、宿主 socket 或其他项目网络。
   基础代理 key 和管理 key 均不发给作业。只改 base URL、只关闭管理网页都不等于已禁止旁路。
5. **配额与重试**：ANAS 保留单一预算/调度判定，账号总额度跨项目合计。代理内部重试也会消耗额度；
   上游用量缺失应标记未知，不能填 0。故障恢复不重放已执行的 CLI 工具/Git 操作，流中断也不能盲目重发
   已输出内容或已发生上游副作用的请求；取消、超时与重试需固定版本验证。
6. **代理故障范围**：集中代理可能同时影响所有项目与账号；自身被攻破也会扩大凭据暴露范围。
   自托管 CLIProxyAPI 不等于必经第三方托管中转；它仍新增一个能读真实凭据和请求内容的受信进程。

原生直连也有代价：模型进程与仓库测试/依赖处于同一信任边界时，注入的 token 可能被读取；即使是短期
access token，也不等于只限当前作业。不能一边直接注入长期订阅 token，一边声称不受信代码拿不到它。

## 5. 持久化与恢复的变化

继续采用 DATA_PATH 与 Incus 同宿主、由 Module 声明持久目录的既有设计；不新增远端同步服务。

| 数据 | 模式 1 | 若选模式 2 |
| --- | --- | --- |
| API key / 固定 token | 既有 Secret Store，按已验证入口注入 | 上游静态密钥仍用 Secret Store 提供；作业只持代理调用凭据 |
| 可刷新登录材料 | 唯一可变认证存储，文件模式按 credential 单写者 | 由代理独占认证目录并声明为敏感持久目录，底层保存在 DATA_PATH 受管存储；ANAS 只留引用 |
| 非敏感账号映射/路由配置 | ANAS 配置及现有数据库 | 同样以 ANAS 为配置来源，代理配置是派生物，不允许两个管理界面双向维护同一映射 |
| 会话、代码、缓存、流连接 | 临时；靠工作记录和已保存结果续接 | 同样临时；代理缓存不成为恢复批准、账号归属或作业进度的依据 |
| 日志与必要审计 | 脱敏审计入既有数据库，必要产物留存 | 代理错误日志/临时正文单独核验和限期处理；不默认加入长期备份，不能丢掉必要失败审计 |

代理持久目录属于**代理服务**，不按项目复制 token，也不与原生 CLI 同时刷新一份凭据。
如果代理是 Compose 服务，复用 service 目录声明与现有备份；若部署为 compute 实例，复用受管卷路径。
两者择一，不为了代理再增加同步器或强制再包一层 Incus。

备份/保池原地恢复复用已有停写边界：停止派发和模型请求，停止认证刷新者，捕获一致的配置、映射与认证
目录，再按既有计划切换/撤回。恢复验证期间保持停写；旧恢复点中的 refresh token 可能已被上游轮换，
**磁盘恢复成功不能恢复上游登录有效性**。失效就停用该 Agent 并重新授权，不循环重试或尝试回退更多旧 token。
作业级短期令牌在恢复后失效，任务仍从 issue/数据库/Git/已确认产物继续，不能复用旧代理连接重播任务。

这里仅补充持久数据的所有者和停写参与者；Provider 卷导入/导出、保池切换与失败撤回仍以
[持久化设计](../architecture/persistence-and-recovery.md)为准，模式 2 不豁免通用受管卷恢复要求。

## 6. 简化选择与未定部分

| 选项 | 复杂度 | 收益与代价 |
| --- | --- | --- |
| 官方 API/允许的官方认证直连 | 中 | 不加流量服务；依然需要安全注入/刷新，仓库代码可能读取 token |
| 复用 CLIProxyAPI，每个账号一个受限进程/端点 | 中至高 | 单账号路由较容易验证；账号多时进程多，同一登录状态仍只能由一个刷新者持有 |
| 共享 CLIProxyAPI，由既有控制面固定调用身份 | 高 | 代理进程少、集中保存凭据；需验证入口绑定、账号选择、流式转发、取消和恢复，不能直接靠全局 API key 完成 |
| 自研多家协议/刷新代理、账号池、独立预算服务 | 高且当前无必要 | 重复上游和现有控制面的职责，不建议 |

若选择代理，先证明现有单账号端点/固定路由能满足目标，再判断是否需要控制面转发；ANAS 保留授权和预算
权威，代理仅负责模型调用。当前不确定的项目级 key/固定账号支持，不能通过新增复杂网关来预先“补齐”。
即使选单账号进程，调用撤销、项目审计和不能访问管理端的要求仍在，不能把它写成免费获得的功能。

当前继续核验模式 1 的具体账号类型/官方接法、执行实例可接触的 token 和进程更新能力；不再把“是否选代理”
作为这一轮设计的阻塞。模式 2 留作后续提案，管理员集中配置、项目隔离、任务分支 + PR、DATA_PATH 目标不变。
保持设计状态，未添加依赖、修改接口或进行真实账号实验。

## 7. 旧注册表核验历史与共享认证目录

> 历史范围：本节只描述当时仓库声明的旧版本。后续用户已要求改用最新稳定版设计，当前结论以 §8 为准；
> 旧 Pi 无 ChatGPT OAuth、无刷新锁及旧 session 参数，不能套用于 Pi 1.2.0。

2026-10-14 按仓库 `orchestrator/registry.go` 核验，不能用最新版文档替代旧版能力证据。
这些版本是注册表声明，`Image` 由部署配置提供；本轮没有可核验的实际 CLI 镜像/依赖锁，不能视作部署验收。
来源包括官方版本发布元数据、固定源码/发布包、当前官方文档。具体检查结果与制品摘要在
[配套计划 §23](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/dev-docs/plans/ai-agent.md)。

| 仓库版本 | 已查到的 token 接入 | 刷新与重启续接 | 一次授权、多项目并发判断 |
| --- | --- | --- | --- |
| Codex `0.48.0` | 自定义 provider 有 `env_key`、`wire_api=responses`、`requires_openai_auth=false`，以 Bearer 发送；原生 ChatGPT 用 `auth.json` | 原生认证会刷新；`exec resume <id>` 与旧 app-server `resumeConversation` 存在；没有当前文档的 `thread/resume` / `chatgptAuthTokens` | 静态 API 接入有源码依据；外部 access token 的传输具备基础，但 SIWC 端到端未验证；共享可写登录文件不成立 |
| Claude Code `2.4.0` | 官方 npm 该版本返回 404；完整元数据无该版本，上游 `v2.4.0` tag 查询亦 404 | 无法取得对应发布制品，因此不能证明该版本的刷新、配置隔离或 resume | 固定版本阻塞，不能标支持；当前官方 token 文档只作候选接法依据 |
| Pi `0.9.0` | provider API key 环境变量；Anthropic 有 `ANTHROPIC_OAUTH_TOKEN` 和自带 OAuth；没有 ChatGPT/Codex OAuth provider | 旧 `oauth.json` 自动刷新；续接有 `--continue`、交互式 `--resume` 和 `--session <path>` | API key 并发是最小候选；ChatGPT 订阅不能凭新版 Pi 文档承诺；共享 OAuth 文件有已复现的竞态/失败删除风险 |

### Codex：共享文件不是认证缓存的实时总线

读取官方 `rust-v0.48.0` 源码：`core/src/auth.rs` 的 `AuthManager` 缓存认证，外部文件修改需显式
`reload()` 才可见。`refresh_token()` 从缓存取 refresh token，再调用上游和写盘；其中 `Mutex/RwLock`
是进程内锁，没有覆盖多个进程的“重新读取 → 刷新 → 保存”。`write_auth_json()` 是截断写入，
不是临时文件替换。挂同一目录没有补上这些协调，短时间并发成功不能证明同时到期/失败时可靠。

`core/src/model_provider_info.rs` 证明该版可把自定义环境变量值当 Bearer token 发到配置的 Responses
端点；这只能证明传输入口，不证明旧客户端请求参数与今天的 SIWC 服务、授权范围和模型全部兼容。
普通 `codex login` token 和 SIWC token 也不能任意互换。当前官方 SIWC 指导宿主取得/刷新 token、
启动子进程并在更换 token 后重启；其 `thread/resume` 是当前协议，不能直接发给 `0.48.0`。
[官方 SIWC 接法](https://developers.openai.com/siwc/token-sharing-open-source/codex-app-server)。

该版实际接口在 `exec/src/cli.rs` 与 `app-server-protocol/src/protocol.rs`：前者有 `exec --json` 与
`exec resume <session_id>`，后者使用 `resumeConversation`，参数是本项目 rollout 文件绝对路径，
不是新版 `threadId`。优先评估已有 JSONL 命令模式的逐回合启动/续接，避免为了 token 更新先建设新旧
两套双向协议；如必须使用当前官方 app-server 指引，再选一个实际可获取的固定版本统一适配。
两者是候选取舍，不同时实现，不在本轮升级注册表。

官方 CI 指南同样不建议多个并发作业共用可刷新 `auth.json`；这是文件维护限制，不能解释成容器或
账号不允许并发模型请求。[官方文件维护约束](https://learn.chatgpt.com/docs/auth/ci-cd-auth)。

版本来源：[发布元数据](https://registry.npmjs.org/@openai/codex/0.48.0)，官方仓库 tag `rust-v0.48.0`；
源码归档 SHA-256 与关键调用路径记录在计划中。本轮仅静态读取，没有真实刷新或重启续接测试。

### Claude Code：先修正版本基线，再核验原生 token

上述三项查询共同表明目前无法核验 `2.4.0`，不据此断言所有渠道永远没有此版本。
查询时官方 npm 的 `stable` 是 `2.1.287`；已核对其包装包与精确版本的平台依赖清单，
它仅是可获取的候选，未选作 ANAS 新版本，也未下载/运行平台二进制。顶层 npm 包不是可验收的完整 CLI。
[官方发布元数据](https://registry.npmjs.org/@anthropic-ai/claude-code)、
[候选版本元数据](https://registry.npmjs.org/@anthropic-ai/claude-code/2.1.287)。

当前官方文档明确支持 `setup-token` → `CLAUDE_CODE_OAUTH_TOKEN`；token 不由这个命令自动保存，
由管理员导入已有 Secret Store 即可，无需 ANAS 实现 Claude 的 refresh 协议。到期/撤销后替换并重启。
这种方式减少共享登录缓存问题，但不自动获得团队转供许可，适用范围沿用 §2。
[官方认证](https://code.claude.com/docs/en/authentication)、
[环境变量](https://code.claude.com/docs/en/env-vars)。

官方当前 `--resume <session_id>` 支持续接，且 ID 搜索可能跨项目；必须隔离 HOME/`CLAUDE_CONFIG_DIR`
和会话映射，不能把官方搜索行为当作 ANAS 的授权检查。共享 `.claude` 会把配置、插件、历史一起共享。
固定版复核前，目录、命令与行为均为候选；不宣称 `2.4.0` 已支持，也不共享 macOS Keychain。
[官方续接说明](https://code.claude.com/docs/en/cli-reference)。

### Pi：旧路径、刷新错误和恢复参数不能照搬新版

核对 `@mariozechner/pi-coding-agent@0.9.0` 发布包及元数据 `gitHead`
`73f91c720eb1185447a8571059bd3bccd8f1688e`；相关文件为 `dist/oauth/{storage,index,anthropic}.js`、
`dist/model-config.js`、`dist/main.js` 与 `dist/session-manager.js`。

- OAuth 存在 `HOME/.pi/agent/oauth.json`，不是新版 `auth.json`。该路径不读取 `PI_CODING_AGENT_DIR`；
  后者能调整会话等目录，但不能单独完成该版认证隔离。应使用独立 HOME。
- `getOAuthToken()` 到期后刷新；读取、网络请求、保存之间没有并发合并或跨进程锁。刷新捕获任意异常后
  删除 provider 凭据，包括临时网络错误；`model-config` 随后还可能回退到环境 token/API key。
  ANAS 不能同时注入其他计费来源，让显式选中的账号被静默替换。
- 发布包的隔离离线探针使用合成材料并替换全部网络请求，观察到两个同时到期调用发起 **2 次刷新**，
  网络异常后凭据被删除，且 `PI_CODING_AGENT_DIR` 不移动 OAuth 文件。这只验证本地逻辑，未验证上游行为。
- `--session <path>` 单独指定的是存储文件；该版 `main.js` 仅在 `--continue` / `--resume` 时加载旧消息。
  自动续接候选应是 `--continue --session <本项目路径>`，避免交互选择和共享目录中的“最新会话”。
  这来自源码，尚未运行完整 CLI；恢复还可能回退模型，派发前必须核对绑定，不能静默改变已批准模型。
- API key 可按 provider 环境变量注入；不把秘密放进 `--api-key` 参数。虽然有 Anthropic token 字符串
  入口，它不证明第三方 Pi 获准使用订阅，也不代表与 Claude Code 的 token 协议可无条件互换。
  此版无 ChatGPT OAuth；模式 1 的 Pi 先收敛到官方 API 接入候选，不新增 Pi 订阅刷新适配器。

依赖 `pi-ai/pi-agent/pi-tui` 使用 `^0.9.0`，仅固定顶层包名不等于冻结全部行为。
本轮另读 `pi-ai@0.9.0` 作为明确的参考依赖，其 Anthropic 实现区分 OAuth Bearer 与 API key；
未证明 ANAS 实际镜像解析成该依赖版本。后续复用既有镜像指纹及构建锁记录，不新增运行时下载器。
[Pi 发布元数据](https://registry.npmjs.org/@mariozechner/pi-coding-agent/0.9.0)、
[固定源码](https://github.com/badlogic/pi-mono/tree/73f91c720eb1185447a8571059bd3bccd8f1688e/packages/coding-agent)、
[参考依赖](https://registry.npmjs.org/@mariozechner/pi-ai/0.9.0)。

### 多个容器挂载同一目录：底层能力与设计选择分开

Docker bind mount 能映射相同宿主目录，Incus 的可共享文件系统卷也存在；受存储驱动、卷类型与 UID
映射约束。ANAS `computeclient.attachVolume()` 主动拒绝已经挂载的卷，`VolumeMount` 只有卷名和目标
路径，没有只读/多挂字段。这是当前契约约束，不是 Incus 普遍不支持；不为登录复用绕过 compute 挂宿主路径。
[Docker 挂载](https://docs.docker.com/engine/storage/bind-mounts/)、
[Incus 目录驱动](https://linuxcontainers.org/incus/docs/main/reference/storage_dir/)。

只读共挂完整认证文件仍会暴露 refresh token，也不会禁止 CLI 发出刷新请求；请求成功后还可能因只读
无法保存，留下失效副本。只读挂载仅有 access token 的文件可以作为某些客户端的传递方法，但需明确支持
读取/重新读取；目前无必要为此扩展共享卷契约。给文件加旁路锁也无效，除非每个 CLI 的整段刷新都参与。
若把锁包在整个 CLI 外面，又会把作业串行化；本轮不修改上游 CLI 来维护一套共享认证文件协议。

因此简化方向仍是：一份敏感持久登录材料由唯一所有者维护，项目分别取得必要 token、保持独立 HOME
和会话；固定 token/API key 直接复用 Secret Store。临时注入副本无需与权威文件双向同步，也不进入备份。

## 8. 最新稳定版复核与单一认证所有者

2026-10-14（Asia/Singapore）按用户要求重新选定设计版本。本节取代 §7 的旧版本建议，不代表注册表、
容器镜像或服务已升级。查询时刻为 2026-10-13 UTC；版本以当时官方发布渠道为准，不承诺以后仍是最新。
本轮取得 Codex/Pi 固定源码和 npm 包，核对 release 非 prerelease/draft；Claude 核对正式 release、平台
包元数据与固定 tag 更新记录。没有安装运行 CLI、访问真实凭据、登录或发起模型请求。

### 8.1 版本与证据边界

| CLI | 当前设计精确版本 | 选择依据与交付限制 |
| --- | --- | --- |
| Codex | `@openai/codex@0.162.1`，tag `rust-v0.162.1` | npm `latest` 与正式 release 一致，排除 `0.163.0-alpha.9`；平台二进制还需固定对应架构制品与镜像 digest |
| Claude Code | `@anthropic-ai/claude-code@2.1.287`，tag `v2.1.287` | 官方 `stable` 为此版，`latest/next=2.1.296`。stable 是官方延后验证的发布通道，故不取数值最大的 latest；Linux x64 精确平台包存在，但未下载/执行二进制 |
| Pi | `@earendil-works/pi-coding-agent@1.2.0`，tag `v1.2.0` | 当前官网指向新包及 `earendil-works/pi`；旧 `@mariozechner/pi-coding-agent` latest 0.73.1 已标 deprecated。Node 要求 `>=22.19.0`；同版核心依赖与构建锁一并冻结 |

来源：[Codex 元数据](https://registry.npmjs.org/@openai/codex/0.162.1)、
[正式发布](https://github.com/openai/codex/releases/tag/rust-v0.162.1)；
[Claude 渠道元数据](https://registry.npmjs.org/@anthropic-ai/claude-code)、
[官方通道说明](https://code.claude.com/docs/en/setup)、
[固定发布](https://github.com/anthropics/claude-code/releases/tag/v2.1.287)；
[Pi 官网](https://pi.dev/)、[精确包](https://registry.npmjs.org/@earendil-works/pi-coding-agent/1.2.0)、
[固定发布](https://github.com/earendil-works/pi/releases/tag/v1.2.0)。制品摘要在配套计划 §24。

冻结到以上版本，不在运行时使用浮动 `latest/stable` 或自动更新；Pi 的 `^1.2.0` 依赖不能冒充构建锁。
这只涉及设计：实际 `registry.go` 仍是 §7 所列版本，缺失的运行 consumer/认证交付不会因改文档而补齐。

### 8.2 Codex：公开 SIWC 可复用，内部回调不选用

固定源码的 `codex-rs/login/src/auth/manager.rs` 已有进程内 `Semaphore`，刷新前按账号重读认证源，
发现已改变时跳过重复刷新。应纠正“始终只用旧缓存”的笼统说法。但这不等于跨进程锁：两个进程仍可能
在对方保存前读取同一旧 refresh token；`storage.rs` 仍是 truncate/write/flush，不是原子替换事务。
因此原生可刷新文件仍不向不同项目共挂，不能只看首次请求成功。
[固定认证实现](https://github.com/openai/codex/tree/rust-v0.162.1/codex-rs/login/src/auth)。

推荐公开 SIWC 的宿主授权、串行刷新及 provider 环境注入，统一使用 app-server。固定协议已有
`thread/start`、`thread/resume`，token 更新后按官方要求重启并续接同项目；模型列表不证明 entitlement。
旧版 `exec resume` 仍可用于理解现有能力，不同时开发两套订阅执行路径。原生 `codex login` 材料不直接
等同 SIWC；`login --with-access-token` 对应 Enterprise 自动化 PAT，也不是任意 OAuth token 导入入口。
[公开 SIWC 指引](https://developers.openai.com/siwc/token-sharing-open-source/codex-app-server)、
[认证方式](https://learn.chatgpt.com/docs/auth)。

固定 `app-server-protocol/src/protocol/v2/account.rs` 的 `ChatgptAuthTokens` 声明明确标注内部专用、
不要使用；虽然 `app-server/src/external_auth.rs` 有 10 秒等待刷新回调和进程内更新，也不作为 ANAS 推荐
接口。`login/src/auth/external_bearer.rs` 另有 provider auth command 的执行/缓存实现，但不为此再加一条
helper 通道；采用公开 SIWC 路径足够时保持单一适配。普通 CLI 空闲驻留不保证后台续期，`login status`
不是已验证的刷新/导出服务。[固定协议](https://github.com/openai/codex/blob/rust-v0.162.1/codex-rs/app-server-protocol/src/protocol/v2/account.rs)。

### 8.3 Claude Code：长期自动化 token 最简单，不共享原生 HOME

固定 tag 更新记录已包含 `setup-token`、`CLAUDE_CODE_OAUTH_TOKEN`、`CLAUDE_CONFIG_DIR` 和显式 resume
相关行为，以及修正 401 导致长期 env token 被短期登录凭据替换的记录；因此这些不是仅在 latest 新增的猜测。
官方文档的自动化 token 由浏览器授权生成，当前说明有效期一年，只支持相应模型请求；到期/撤销后重新生成
并重启。ANAS 复用 Secret Store，不写 Claude 的 refresh 协议，不需要每个项目登录或单设常驻刷新容器。
[固定 tag 更新记录](https://github.com/anthropics/claude-code/blob/v2.1.287/CHANGELOG.md)、
[自动化认证](https://code.claude.com/docs/en/authentication)、
[token 环境变量](https://code.claude.com/docs/en/env-vars)。

执行进程隔离 HOME/`CLAUDE_CONFIG_DIR`，只注入选中来源，不混入另一 API key、profile 或共享系统凭据库；
这也避免更高优先级的 API 凭据静默改变计费。使用 `--resume <本项目记录的完整 ID>`，由控制面校验归属，
不能让 CLI 搜索跨项目缓存代替授权。该自动化 token 不承担 Remote Control/云连接器授权；项目如需 MCP
应独立配置。原生 `/login` 的缓存刷新与 `setup-token` 是不同路径，不从闭源包推测只读挂载支持。
[CLI 参数](https://code.claude.com/docs/en/cli-reference)。本轮没有运行固定原生二进制，以上为发布/文档证据，
同 token 并发、真实撤销和恢复仍待实测；上游使用范围保持 §2，不把技术入口当作转供许可。

### 8.4 Pi：原生 OAuth、导出与锁已改变旧结论

固定 `packages/ai/src/providers/openai.ts` 与 `auth/oauth/openai-chatgpt.ts` 已内置官方 SIWC 流程，
使用直接 token scope、PKCE、动态 client、refresh token 与 Responses。`openai-codex` 是另一条旧式
provider，当前设计不以它代替新的 `openai`；不再将 Pi 限定为“只有 API key、没有 ChatGPT OAuth”。
[固定 OpenAI provider](https://github.com/earendil-works/pi/blob/v1.2.0/packages/ai/src/providers/openai.ts)、
[固定 OAuth 实现](https://github.com/earendil-works/pi/blob/v1.2.0/packages/ai/src/auth/oauth/openai-chatgpt.ts)。

- `FileAuthStorageBackend` 使用 `proper-lockfile`：重新读取、网络刷新、保存处于同一锁范围。
  `refreshStoredOAuthCredential` 在锁内再次判断期限；已开始的刷新不因单个任务取消而半途丢弃，采用有界
  网络超时。临时刷新错误抛出而不删除凭据，旧版的无锁和失败即删除结论不适用。
- 锁只协调遵守同一规则的进程，要求目录可写及文件系统语义可靠，不形成项目权限边界。底层依旧直接写
  `auth.json`，不能保证断电/崩溃时完整保存。复用原生逻辑并接受损坏时重登，不维护另一套刷新实现或双写副本。
- `pi auth check --provider openai --json` 可检查状态；`--no-refresh` 只用于此检查命令。
  `pi auth print-bearer-token --provider openai --min-expiry 30m` 可刷新并导出当前 access token；默认
  最小剩余时间也是 30 分钟，不能满足时返回失败，不靠假造更晚到期时间放行。helper 禁止模型网络调用，
  仍可能发起必要认证网络请求，不需要提示词保活。stdout 含秘密，只能由受限通道接收。
- `PI_CODING_AGENT_DIR` 在此版控制 `auth.json` 位置；认证所有者使用专用目录，普通项目使用不同的临时
  agent 目录和 HOME。`ReadOnlyAuthStorage` 是检查命令的专用路径，不是让所有普通模型调用永不刷新的选项。
- `openai` 的 OAuth `toAuth` 返回 `apiKey: credential.access`，环境 `OPENAI_API_KEY` 可传同样 bearer
  字符串。但环境接入没有 OAuth 类型过滤信息，ANAS 必须把模型/端点限制到 Responses；不允许因此调用
  API-key-only 的 Decisions。还需固定 CLI 实测，不能认为有字符串入口即所有订阅功能都成立。
- `main.ts` 直接给 `--session <path>` 会打开已有会话，不再需要旧版 `--continue` 组合。优先本项目绝对
  路径；找不到就返回控制面重建，不使用交互式跨项目查找。`!command` 配置值在进程内缓存，不据此承诺热更新。

固定证据：[认证存储](https://github.com/earendil-works/pi/blob/v1.2.0/packages/coding-agent/src/core/auth-storage.ts)、
[刷新调用链](https://github.com/earendil-works/pi/blob/v1.2.0/packages/ai/src/auth/resolve.ts)、
[凭据导出](https://github.com/earendil-works/pi/blob/v1.2.0/packages/coding-agent/src/cli/credential-print.ts)、
[CLI 文档](https://github.com/earendil-works/pi/blob/v1.2.0/packages/coding-agent/docs/cli.md)、
[入口与恢复](https://github.com/earendil-works/pi/blob/v1.2.0/packages/coding-agent/src/main.ts)。本轮只读源码/包，
没有把 §7 的旧版离线探针当作新版结果，也没有跑真实上游并发。

### 8.5 容器提案与更简单的推荐

管理员初次授权一次、项目独立执行的方向保留。强制每个 Agent 常驻登录容器没有必要：静态 key/官方长期
token 无需后台刷新；可刷新材料持久化后可按需唤起认证操作。归属应是每份 credential 一个所有者，而非
每个 Agent 重建同一账号刷新者。推荐按已存在的官方能力交付 token；Pi 优先复用原生命令，Codex 使用公开
SIWC，Claude 使用官方自动化 token，均不让任务挂完整登录材料。

只读共挂完整认证目录不能禁止 CLI 向上游刷新，仍暴露 refresh token；Pi 正常锁操作还会写旁边目录。
只读共挂 access-only 文件也需新增当前 compute 没有的多挂能力及客户端重读支持，比受控注入多一套机制。
若后续确认用固定 CLI 镜像承载认证，独占认证实例可闲置停止，DATA_PATH 卷只给该实例；已有 Provider
归档及停写/恢复流程覆盖它，无需文件同步器。该实例形态仍是提案，未新增契约/服务；备份不能撤回远端
refresh token 的轮换，失败窗口可要求重登。

静态 API key 来自服务商开发者控制台及 API 计费账户，不由 ChatGPT/Claude 订阅登录生成；“静态”仅表示
不走 OAuth refresh，不表示无限有效。Pi 的 API key 属于它选用的 provider。替换为 API key 必须是管理员
明确配置，不能成为订阅失效后的隐式回退。具体接入、续接及隔离规则集中在编排设计 §5.5.5—§5.5.6，
本研究不另建第二套生命周期。真实账号能力、服务条款范围、固定镜像和受控秘密交付仍是验收边界。

## 9. 2026-10-15：每 Agent 一个容器，原生登录与任务级取消

用户已确认一期每个 Agent 一个容器、不做项目隔离，但同 Agent 要支持多个项目同时工作。此边界允许复用
原生共享账号状态，删除前一版默认的跨容器 token 交付。没有授权实施或真实登录测试；固定版本保持 §8，
不升级工作树。生命周期只维护在[编排设计 §5.5—5.6](../architecture/orchestration-design.md)，本节列证据和限制。

### 9.1 Codex：一个 app-server，共享认证而分 thread

固定源码 `app-server/src/lib.rs` 创建共享 `AuthManager`，`core/src/thread_manager.rs` 保留同一个
`Arc<AuthManager>`，启动各 thread 时传其引用；`core/src/session/session.rs` 的 SessionServices 也用同一
认证引用，但各 session 分别创建 UnifiedExecProcessManager。认证管理器的 `refresh_lock` 是同进程信号量，
刷新路径持锁并重读/使用当前材料。**据此推导：一个 app-server 承载多个项目 thread，可复用同一个原生刷新
所有者；不需要控制面再保存/分发 token。** 这是源码可行性，不是到期并发和故障注入已通过。

公开 `account/login/start` 的 ChatGPT/设备码分支由 Codex 托管登录、持久化与续期；管理员使用该入口，
不另开会竞争同文件的 Codex CLI。多 thread 可分别指定 cwd、绑定独立上下文，同一 thread 回合串行。
`chatgptAuthTokens` 仍是固定协议明确排除的内部入口，与本次托管登录不是同一个接法。

固定证据：[服务器初始化](https://github.com/openai/codex/blob/rust-v0.162.1/codex-rs/app-server/src/lib.rs)、
[thread 管理](https://github.com/openai/codex/blob/rust-v0.162.1/codex-rs/core/src/thread_manager.rs)、
[session 服务](https://github.com/openai/codex/blob/rust-v0.162.1/codex-rs/core/src/session/session.rs)、
[认证管理器](https://github.com/openai/codex/blob/rust-v0.162.1/codex-rs/login/src/auth/manager.rs)、
[账户协议](https://github.com/openai/codex/blob/rust-v0.162.1/codex-rs/app-server-protocol/src/protocol/v2/account.rs)。
公开接口说明：[官方 app-server 文档](https://learn.chatgpt.com/docs/app-server)。

取消还有缺口：`turn/interrupt` 校验 thread/turn，向目标提交 `Op::Interrupt`，通常等待 TurnAborted 后回执；
`abort_all_tasks` 清理活跃 turn，同时存在续跑 pending work 的分支，所以 ANAS 必须将后续输入留在自己的队列。
该路径没有等同于 session 关闭所有后台终端。`thread/unsubscribe` 的返回只证明退订；无订阅且 thread 空闲后
才会延时卸载，完整 shutdown 会终止该 session 的 exec manager。多订阅者、超时、子代理与脱离追踪进程需要
验证，不能拿退订或 `notLoaded` 代替全部工具退出证明。§10 进一步确认空闲卸载的 `thread/closed` 可作为
运行循环退出证据，不能与 archive 的有界等待混淆。固定协议的 backgroundTerminals clean/list/terminate
标注 experimental，不宣称其已稳定，也不为单任务取消杀掉共享 app-server。

固定证据：[turn 中断](https://github.com/openai/codex/blob/rust-v0.162.1/codex-rs/app-server/src/request_processors/turn_processor.rs)、
[任务取消](https://github.com/openai/codex/blob/rust-v0.162.1/codex-rs/core/src/tasks/mod.rs)、
[退订处理](https://github.com/openai/codex/blob/rust-v0.162.1/codex-rs/app-server/src/request_processors/thread_processor.rs)、
[延时卸载](https://github.com/openai/codex/blob/rust-v0.162.1/codex-rs/app-server/src/request_processors/thread_lifecycle.rs)、
[session 关闭](https://github.com/openai/codex/blob/rust-v0.162.1/codex-rs/core/src/session/handlers.rs)、
[协议稳定性标注](https://github.com/openai/codex/blob/rust-v0.162.1/codex-rs/app-server-protocol/src/protocol/common.rs)。

### 9.2 Claude Code：原生并发有发布依据，不能只推荐固定 token

`v2.1.287` 的累计 CHANGELOG 包含多会话刷新导致重复登录、并发凭据写入覆盖新 token 的修复，也记有后台
agents 可在 Esc 取消主回合后继续。因此调整推荐为**同 Agent 共享原生登录、各任务独立进程/session**，不再
认定必须串行或只能 `setup-token`。闭源原生二进制的锁实现、Linux 实际存储和取消清理仍需实测；发布记录
只能支持验证方向，不能当作全场景保证。[固定更新记录](https://github.com/anthropics/claude-code/blob/v2.1.287/CHANGELOG.md)。

`setup-token` 仍是官方可选长期 token，和可刷新的原生登录缓存分开；没有授权时不切换认证/计费。官方 SDK
流式输入提供 interrupt 能力，但不由此推断固定 CLI headless 的原始控制消息格式，也不只为取消引入一个未选定
SDK 依赖。先复用独立 CLI 作业进程与可验证退出方式；仅发 Esc 或杀父 PID 都不足以证明后台工具已停。
[认证](https://code.claude.com/docs/en/authentication)、
[流式输入与中断](https://code.claude.com/docs/en/agent-sdk/streaming-vs-single-mode)。

### 9.3 Pi：同容器原生文件锁可以直接复用

`FileAuthStorageBackend` 在认证文件旁创建锁，读取、刷新、写回由同一原生锁协调。不同任务可启动独立 Pi
RPC 进程并共享该 Agent 的可写认证目录；模型请求并行，只有刷新事务串行。不再需要默认启动 credential
helper 导出 token，仍不支持只读完整认证目录。固定 `resolve.ts` 在刷新开始后忽略调用者取消，使用 15 秒
有界请求完成保存；模型取消与认证保存要分开看，强杀可能留下已失效的旧凭据。

RPC `abort` 等待 session idle，但不清空后续队列；固定版需按 §10 先 `clear_queue`，并区分 `agent_end` 与
`agent_settled`。`AgentSession.abort()` 不等于 `abortBash()`；若使用手工 bash RPC，还应调用 `abort_bash`
并等待原 bash 请求结束。bash 工具 POSIX 子进程是 detached 进程组，原生 abort
调用 killProcessTree；RPC 的 TERM/HUP handler 清理已追踪子进程。直接 KILL Pi 主进程会跳过 handler，
杀主进程所在组也不必然覆盖这些 detached 组。任意 daemon、子代理或外部副作用仍需独立确认。

固定证据：[认证文件锁](https://github.com/earendil-works/pi/blob/v1.2.0/packages/coding-agent/src/core/auth-storage.ts)、
[刷新及超时](https://github.com/earendil-works/pi/blob/v1.2.0/packages/ai/src/auth/resolve.ts)、
[RPC](https://github.com/earendil-works/pi/blob/v1.2.0/packages/coding-agent/src/modes/rpc/rpc-mode.ts)、
[session abort](https://github.com/earendil-works/pi/blob/v1.2.0/packages/coding-agent/src/core/agent-session.ts)、
[bash 工具](https://github.com/earendil-works/pi/blob/v1.2.0/packages/coding-agent/src/core/tools/bash.ts)、
[进程组清理](https://github.com/earendil-works/pi/blob/v1.2.0/packages/coding-agent/src/utils/shell.ts)。

### 9.4 ANAS 复用范围与尚未通过的部分

复用现有 Agent/账号配置设计、数据库队列、受管卷和原生 CLI 协议；一个认证卷只挂一个 Agent 容器，不增加
多挂字段、登录专用容器、通用刷新服务、模型代理或 token 文件同步。不同 Agent 保持目录/凭据分离；同 Agent
项目目录和会话分开只是正确性措施，不是安全隔离。备份和恢复仍复用 Provider 卷机制与维护状态，停写必须
覆盖该 Agent 的所有项目及刷新者；仅取消一个任务不够。

当前 `internal/computeclient/exec.go` 用 CommandContext 启动宿主 `incus exec`，取消这个客户端不能证明
容器内工具退出；`ExecStdin` 丢弃 stdout，既不能承载长连接 RPC，也没有完整退出确认。`TurnQueue.Interrupt`
只有 context 取消和内存队列清空。新增适配优先接通 Incus 原生流、CLI 中断与停止确认，不先增加监督服务。
如果原生停止无法覆盖该任务的工具，再评审最小 OS 进程约束；不能预先宣称进程组/cgroup 已有 ANAS 接口。

需要后续验证的是：固定镜像内两项目同时工作/到期刷新；停止 A 时 B 继续且 A 的后台工具不残留；登录失效和
重登不串账号；只持久认证白名单的路径映射；重建丢掉 session 后按工作记录继续；发布与停止竞争先对账。
结果归入既有 R-037/R-038/R-043/R-049/R-054/R-070/R-083/R-087/R-095/R-096，不增建一套验收报告。

## 10. 2026-10-15：固定版退出确认与流式结果导出核验

基线不变：Codex `rust-v0.162.1`、Claude Code `2.1.287`、Pi `@earendil-works/pi-coding-agent@1.2.0`。
本轮核对固定 tag 源码/包和官方文档，不将当前文档中的较新字段自动归入固定版。实际 Linux 镜像、账号、
模型请求和 Incus 流未运行；源码核验不是退出/恢复验收。场景、证据清单和结果集中在[计划 §28](../../dev-docs/plans/ai-agent.md)。

### 10.1 Codex：区分回合取消、线程卸载与独立命令

`turn_processor.rs::turn_interrupt_inner` 对非空 `turnId` 校验当前运行，通常等待 TurnAborted 回执；
启动期空 ID 则在提交后回执。已结束 turn 再 interrupt 会返回无活跃 turn，不能将这个错误当取消失败后重跑，
应对账原 turn 的终态。`abort_all_tasks` 仍可能启动 pending work，后续人类输入应留在 ANAS。

**可复用的新证据**：`thread_lifecycle.rs::unload_thread_without_subscribers` 在没有订阅者且空闲后调用
`shutdown_and_wait`。10 秒后只是告警，继续等待同一个关闭过程；只有运行时仍匹配且等待结束才广播
`thread/closed`。因此优先验证“中断目标 → 最后订阅者退订 → 等待 closed”，不用停止共享 app-server。
`session/handlers.rs` 的关闭路径覆盖 exec manager、MCP、hooks 等，但可能记录清理错误；底层等待也容纳
已死亡的运行循环，所以 closed 不代表每个清理步骤成功，更不是任意脱离跟踪进程的退出清单。

反例是 `thread_processor.rs::prepare_thread_for_removal`：archive 的关闭等待提交失败/超时后仍可继续归档。
因此归档成功不能充当停止成功；revert 会改变会话历史，也不应为了停止而使用。后台终端 list/clean/terminate
仍标为 experimental；不先依赖它们建设一套进程管理服务。

`command/exec` 是**独立于模型 turn 的命令**。固定协议已有 `streamStdoutStderr`、连接内 `processId`、
`deltaBase64`、`capReached`、最终 `exitCode`；流出的字节不再放入最终 stdout/stderr。源码有背压等待和
连接断开后 terminate 路径，固定上游测试覆盖流式输入输出、限额和连接归属。`command/exec/terminate`
只控制这些命令，不能凭模型工具的 PID/名称代替 thread 工具取消。`fs/readFile` 则一次返回整文件 base64。
由此可见 Codex 有字节流能力，但它不是三家共同接口，也不是断线可重放的文件协议；不直接替代结果冻结、
长度/摘要校验与保存确认。

固定证据：[turn 中断](https://github.com/openai/codex/blob/rust-v0.162.1/codex-rs/app-server/src/request_processors/turn_processor.rs)、
[卸载等待与 closed](https://github.com/openai/codex/blob/rust-v0.162.1/codex-rs/app-server/src/request_processors/thread_lifecycle.rs)、
[archive/revert](https://github.com/openai/codex/blob/rust-v0.162.1/codex-rs/app-server/src/request_processors/thread_processor.rs)、
[session 关闭](https://github.com/openai/codex/blob/rust-v0.162.1/codex-rs/core/src/session/handlers.rs)、
[命令协议](https://github.com/openai/codex/blob/rust-v0.162.1/codex-rs/app-server-protocol/src/protocol/v2/command_exec.rs)、
[命令实现](https://github.com/openai/codex/blob/rust-v0.162.1/codex-rs/app-server/src/command_exec.rs)、
[上游命令用例](https://github.com/openai/codex/blob/rust-v0.162.1/codex-rs/app-server/tests/suite/v2/command_exec.rs)。
当前公开说明：[OpenAI app-server](https://learn.chatgpt.com/docs/app-server)，与固定源码交叉使用，不据新文档升级版本。

### 10.2 Pi：先清原生队列，等待 settled，bash 单独确认

固定 `rpc-commands.md` 明确 `abort` 不清队列，排队消息仍会继续执行；`rpc.md` 明确 `agent_end` 只是一轮
底层 agent 结束，重试/压缩/后续输入可能继续，`agent_settled` 才表明本次自动后续工作已稳定。ANAS 默认不
预送后续输入；确有原生排队时先核对持久输入，再发 `clear_queue` 并等待响应、保留返回消息，随后 `abort`。
不能把清队列返回的文本当新的人类消息再次入库，也不将 ANAS `/stop` 文本发进 RPC prompt。

`abort` 响应会等待 session idle；已经空闲或 prompt 被扩展 handled 时不能死等一个不会出现的新 settled。
事件监听应在请求前建立，关联请求 ID 与 job/运行代次，不能靠响应先后顺序匹配异步命令。手工 `bash` 独立：
`abort_bash` 只是同步触发 AbortController，必须继续等待原 bash 请求的结果/工具观察；它不证明所有后代退出。

POSIX bash 使用 detached 进程组，原生取消用 SIGKILL，TERM/HUP handler 也清理被跟踪子进程；这意味着
不能要求 shell 的 TERM/EXIT trap 负责保存工作。控制面应在停止后收集已经落盘的变更。bash 父进程结束后
会解除跟踪，另建 session、后台化且脱离该组的进程不能靠 `agent_settled` 排除；自定义工具/扩展同样需验证。

RPC `bash_execution_update` 和 `BashResult` 是文本输出：stdout/stderr 合并，解码后清除 ANSI/二进制噪声和
回车；最终输出按默认 2000 行/50 KiB 截断，`fullOutputPath` 也是清洗后的日志。即使设 `excludeFromContext`
也不保持原始字节，不能承载结果包；`export_html` 只是会话 HTML 的 guest 路径，不是文件变更导出。

固定证据：[RPC 完成语义](https://github.com/earendil-works/pi/blob/v1.2.0/packages/coding-agent/docs/rpc.md)、
[clear_queue/abort/bash](https://github.com/earendil-works/pi/blob/v1.2.0/packages/coding-agent/docs/rpc-commands.md)、
[RPC 分发](https://github.com/earendil-works/pi/blob/v1.2.0/packages/coding-agent/src/modes/rpc/rpc-mode.ts)、
[文本清洗](https://github.com/earendil-works/pi/blob/v1.2.0/packages/coding-agent/src/core/bash-executor.ts)、
[bash 跟踪与退出](https://github.com/earendil-works/pi/blob/v1.2.0/packages/coding-agent/src/core/tools/bash.ts)、
[进程组信号](https://github.com/earendil-works/pi/blob/v1.2.0/packages/coding-agent/src/utils/shell.ts)。

### 10.3 Claude Code：已知原生能力与仍缺的固定版证明

`2.1.287` 的更新记录确认 `stream-json` 模式，并修复中断后的 `message_stop` 迟到/缺失；这仍是消息事件，
不是所有工具退出证据。累计记录还包含后台会话的原生 `claude stop`、shell 先 TERM 后 KILL，以及后台命令
可跨会话进程重启存活的行为，不能仅观察父 PID 或 Completed 状态。见[固定更新记录](https://raw.githubusercontent.com/anthropics/claude-code/v2.1.287/CHANGELOG.md)。

当前官方 CLI 将 `claude stop <id>` 定义为停止**后台会话**；不能将它套到任意 `-p` 作业。现选独立 CLI
作业不为此改用后台 daemon，否则多出自动唤醒/重启与第二套排程，并需重新处理 ANAS 暂停语义。
`stream-json` 是模型/工具事件输出，未建立完整文件导出契约。见[CLI 参考](https://code.claude.com/docs/en/cli-reference)。

官方 SDK 的 `interrupt()` 后还须排空旧回合结果，不能立即把下一条 result 归给新任务；这是适配验证的依据，
不是固定 CLI 原始控制消息格式的保证。当前资料里的终态字段也须用 `2.1.287` 实际输出核对后采用。
暂不新增 SDK 依赖、不复制未公开控制协议、不让模型调用 TaskStop 代替程序取消。见[官方 Python SDK 中断说明](https://code.claude.com/docs/en/agent-sdk/python#example-using-interrupts)。

### 10.4 共同导出路径：复用一种传输能力，分开两个会话

推荐保持 §5.6.1 的固定导出入口，经受租约约束的 **Incus 非交互 exec** 输出原始字节。它与 CLI 控制用同一
compute 流式能力，但另开短命 exec 会话；不在模型 JSONL 里混入 patch，不复用 Pi 的 bash 文本事件，也不
因为 Codex 有命令协议就单独维护第三种导出器。导出在 CLI 停止后仍可运行，不依赖登录/模型可用。

Incus 官方说明非交互模式是三路独立管道、交互模式是 PTY；因此显式非交互、分别读取 stderr、固定执行身份
和 cwd，不依赖终端自动探测或默认 root/cwd。其字节传输能力可复用，ANAS 的 4 MiB 缓冲/丢弃输出包装仍需
后续扩展；本轮没有实现。正常 EOF 只证明流结束，必须合并导出退出状态、长度/摘要和数据库保存回执。
参考：[Incus exec 模式](https://linuxcontainers.org/incus/docs/main/instance-exec/)、[exec 参数](https://linuxcontainers.org/incus/docs/main/reference/manpages/incus/exec/)。

这仍是待验证的最小接法。两会话共享的是租约与受控实现，不新增网络服务、多路复用协议、跨 CLI 通用终端
管理器或断点续传。若原生退出无法满足 R-043，保持阻塞并另评审必要的作业约束，不能以“简化”为由把判据
改成只停主进程。三类 CLI 的完整后台清理均未获得真实 Linux 运行证据。
