---
doc_type: research
created: 2026-11-13
updated: 2026-11-13
evidence_as_of: 2026-11-13
---

# agentes.chat 功能、模型接入与 ANAS 适配研究

本文供 ANAS 维护者判断是否引入 agentes.chat，并解释它如何使用 Claude、ChatGPT 和 Gemini。结论属于研究建议；未安装服务、登录模型账号或修改现有 Module。

## 结论

**建议作为独立团队 AI 工作空间做有限 PoC，适配等级 B；暂不替代现有 `ai_agent`。** 产品将多人聊天、Agent、工具、知识和执行环境放到同一工作空间。基础部署较简单，但当前源码未接通通用 OIDC/LDAP，ANAS IAM 需要适配，执行器和模型登录的生命周期也不能靠增加一个 Compose 服务解决。

最关键的区别是两个方向：

1. **agentes.chat 调用模型**：API Key 直接调用厂商接口；订阅则由连接电脑上的 Claude Code、Codex 或 Antigravity CLI 执行。没有证据表明主路径是抓取三家聊天网页或统一逆向转成 OpenAI API。
2. **AI 客户端调用 agentes.chat**：agentes.chat 自身提供 `/mcp`，Claude、ChatGPT 等客户端通过授权向其中的 Agent 派任务。这不是把这些客户端的订阅额度直接变成模型 API。

源码已公开，仓库为 [agentes-chat/agentes-chat](https://github.com/agentes-chat/agentes-chat)，并非镜像名对应的 `agentes-chat/agentes`。本次源码基线为 `11bd1ae181e331fc9ebf98a29a7a53147e7a3ca3`，下文源码链接均锁定该提交。

## 范围与证据边界

- 主题：单一指定产品的功能、三家模型调用路径及 ANAS 集成可行性，不做同类产品全量排名。
- 用户与规模：维护者和小团队；人数、并发任务及性能目标未由用户指定，不作为已确认需求。
- 部署目标：Linux、Compose v2、Traefik HTTPS；同时检查 amd64/arm64 声明、数据库及执行环境。
- 发现入口：官网、官方文档、GitHub 官方组织及源码。此为定点研究，没有进行目录长名单与商业产品反向发现。
- 核验方法：读取公开页面，以及下载固定提交的关键源码进行静态检查。没有运行上游测试、拉取镜像验证架构、实测账号登录、调用模型或完成主机验收。
- 公开网页存在更新不同步：旧 About、首页预告和简版文档不能覆盖当前源码事实。动态统计也有缓存差异，因此不据此给维护质量打分。

## 功能与边界

| 能力 | 已找到的证据与实际边界 |
| --- | --- |
| 团队协作 | 频道、私聊、线程；人和 Agent 共处同一工作空间 |
| Agent 管理 | 角色、指令、模型、负责人、工具权限；API 预算与订阅限额分别处理 |
| 消息路由 | 显式提及或自动选择 Agent；路由不授予工具权限 |
| Agent 协作 | 可以咨询其他 Agent、交接任务；不能推导为所有执行均并行或可靠完成 |
| 工具 | 作为 MCP 客户端连接工具服务；部分应用通过 Composio，可能增加外部依赖和费用 |
| 自动任务 | 定时或事件触发 routines；跨日 missions 为早期能力 |
| 知识与文件 | Wiki、Drive、任务；Wiki 支持双向链接和 Obsidian 导入，Dataview 仅作为文本导入 |
| 记忆与技能 | 对话纠正进入记忆；支持 Markdown 技能；记忆不增加权限，指令变更需确认 |
| 审批 | 敏感操作有审批卡片；批准绑定具体动作及参数，部分操作可设持续允许，合并/部署等例外 |
| 电脑与浏览器 | 连接 runner 的电脑执行命令、使用浏览器；可观察并接管，并非只有聊天推理 |
| 客户端 | Web、桌面和手机；平台发布与特定设备自动化仍应逐项验收 |

来源：[仓库 README](https://github.com/agentes-chat/agentes-chat/blob/11bd1ae181e331fc9ebf98a29a7a53147e7a3ca3/README.md)、[Wiki](https://agentes.chat/docs/wiki)、[Memory](https://agentes.chat/docs/memory)、[Approvals](https://agentes.chat/docs/approvals)。这些是功能与实现声明，不代表本次已验证其可靠性。

## 三家模型究竟如何接入

### 订阅与 API 是两条执行路径

| 厂商 | 订阅路径 | API Key 路径 | 静态核验结果 |
| --- | --- | --- | --- |
| Claude | runner 启动 Claude Code；支持 CLI 原生登录或特定模式下 `setup-token` | Anthropic SDK Messages 接口 | 已读 runner、认证设计和 Provider |
| ChatGPT | runner 启动 Codex，优先 app-server；条件不符或启动失败时可回退 `codex exec` | OpenAI SDK Responses API | 已读 app-server 和 Provider |
| Gemini | Linux runner 启动 Antigravity CLI `agy`；支持个人与企业登录类型 | Google `v1beta/interactions`，使用 `x-goog-api-key` | 已读 Antigravity runner、设计记录和 Provider |

这张表描述该固定提交，而不是所有历史版本。特别是 Gemini 原生 API 不是依据名称猜测的 `generateContent`；OpenAI 原生 Provider 也不是通用 Chat Completions 转发。

源码：[Anthropic Provider](https://github.com/agentes-chat/agentes-chat/blob/11bd1ae181e331fc9ebf98a29a7a53147e7a3ca3/packages/providers/src/anthropic.ts)、[OpenAI Provider](https://github.com/agentes-chat/agentes-chat/blob/11bd1ae181e331fc9ebf98a29a7a53147e7a3ca3/packages/providers/src/openai.ts)、[Gemini Provider](https://github.com/agentes-chat/agentes-chat/blob/11bd1ae181e331fc9ebf98a29a7a53147e7a3ca3/packages/providers/src/gemini.ts)。

### Claude：包装 Claude Code 的会话和事件

runner 使用 `claude -p --input-format stream-json --output-format stream-json`，从标准输入写入消息，解析流式 JSON 事件并传回引擎；已有会话可用 `--resume`。程序将上下文、工具和权限配置传入 CLI，并处理进度、使用量及取消。

认证不能简化成“网页登录后拿 cookie”。账号目录保存在 runner 电脑；认证设计区分 `cli_login`、`setup_token`、`api_key`。普通同用户运行使用 CLI 原生登录；系统隔离模式中的共享登录默认使用 root 保存的长期 token，原生登录方式由操作策略和 runner 能力决定，不会静默换一种登录方法。

来源：[Claude runner](https://github.com/agentes-chat/agentes-chat/blob/11bd1ae181e331fc9ebf98a29a7a53147e7a3ca3/apps/server/runner/brain.ts)、[认证方式设计](https://github.com/agentes-chat/agentes-chat/blob/11bd1ae181e331fc9ebf98a29a7a53147e7a3ca3/docs/adr/0150-claude-sign-in-method-per-connection.md)。后者含未完成/待验证事项，不把 Accepted 状态等同于全部实机通过。

### ChatGPT：通过 Codex 使用登录身份

`brain-codex-app.ts` 直接启动 `codex app-server`，通过标准输入输出上的 JSON-RPC 建立或恢复 thread、启动 turn，并接受运行中追加指令。实现按 Agent 和 session 管理可复用进程；并非整个工作空间只有一个共享进程。旧版本、不满足条件或 app-server 故障有 exec 回退路径。

因此“支持 ChatGPT”主要指 Codex 使用 ChatGPT 登录身份执行任务，不是远程控制 ChatGPT 网页。共享账号模式涉及 Codex `auth.json` 的受控复制；刷新冲突、并发与移除账号后的进程退出仍需真实测试。

来源：[Codex app-server 实现](https://github.com/agentes-chat/agentes-chat/blob/11bd1ae181e331fc9ebf98a29a7a53147e7a3ca3/apps/server/runner/brain-codex-app.ts)、[Codex exec 实现](https://github.com/agentes-chat/agentes-chat/blob/11bd1ae181e331fc9ebf98a29a7a53147e7a3ca3/apps/server/runner/brain-codex.ts)。

### Gemini：Antigravity CLI，而非仅 API

固定提交中的 `brain-antigravity.ts` 使用 `agy -p --output-format stream-json`，解析逐步回复、工具事件和结果，并保存会话映射。登录用 `agy acp --login`，区分个人与企业认证类型；为避免系统钥匙串导致账号混用，设计限制这条账号执行路径在 Linux 上运行。

共享登录会把认证材料复制到获准 Agent 的独立账号目录，并在最后一轮结束时清理；进程被杀后可能要等下次 worker 启动才清理遗留副本。它不是不接触凭据的纯消息代理。

**证据冲突需保留：**[简版电脑文档](https://agentes.chat/docs/workspace-computer)称个人 AI Pro/Ultra 不能在这里使用；当前源码和 [2026-11-12 更新日志](https://agentes.chat/changelog)却包含 Gemini 登录及共享登录。[Antigravity 设计记录](https://github.com/agentes-chat/agentes-chat/blob/11bd1ae181e331fc9ebf98a29a7a53147e7a3ca3/docs/adr/0143-antigravity-brain.md)解释上游选择保留个人订阅入口并显示账号风险提示。可确认“实现存在”，不能认定个人订阅获 Google 授权，也不能仅据产品声明认定企业许可已满足。本次没有独立审查三家当前合同。ANAS 初期建议采用 Gemini API Key。

源码：[Antigravity runner](https://github.com/agentes-chat/agentes-chat/blob/11bd1ae181e331fc9ebf98a29a7a53147e7a3ca3/apps/server/runner/brain-antigravity.ts)。

### 工具怎样从模型回到工作空间

订阅 CLI 也需要访问 agentes.chat 的工具。runner 配置内部 MCP 桥接，将工具调用关联到具体任务及权限，结果再送回模型会话；外部 MCP 工具由工作空间连接并分配给 Agent。审批在产品控制流程中完成，不能仅依赖提示词中的“请先询问”。但任意 shell、浏览器和原生工具是否均无法绕过审批，仍须专项验证。

## 从 Claude、ChatGPT、Gemini 客户端调用它

这是与上文方向相反的集成：

```text
AI 客户端 → HTTPS /mcp → 用户和工作空间授权 → Agent 任务
                                              ↓
                               模型 API 或 runner 上的订阅 CLI
                                              ↓
                         工具执行／人工审批 → 任务结果 → AI 客户端
```

`/mcp` 采用 HTTP，服务自身提供 OAuth 2.1、PKCE 和客户端注册，也可使用个人 Bearer token。一次授权绑定一个工作空间。公开工具包括 `list_agents`、`list_channels`、`send_to_agent`、`wait_for_reply`、`read_conversation`、`list_recent_tasks`。等待最长 45 秒，可继续等待；外部客户端不能代人批准敏感动作。

Claude 的公开文档给出自定义 Connector 和 Claude Code HTTP MCP 步骤；ChatGPT、Gemini 被列入应用向导，但本次没有登录验证具体套餐、客户端版本及向导可用性，不能推导为所有 Gemini 聊天界面均可添加远程 MCP。claude.ai 和 ChatGPT 的服务器调用需要可从公网访问的 HTTPS；仅在私有网络发布通常不足。

来源：[AI apps](https://agentes.chat/docs/apps-de-ia)。这里 agentes.chat 是 OAuth 授权服务端；这不证明它作为业务应用能接 ANAS 的 OIDC 登录。

## 部署、费用与数据

| 项目 | 核验结果 |
| --- | --- |
| 基础组件 | Bun 应用承载 Web/API/WebSocket/worker；PostgreSQL 18 + pgvector；队列在数据库内，无基础 Redis 依赖 |
| 容器 | Compose 有应用和数据库，并按 profile 增加入口、备份、语音、embedding 等服务；“两个容器”只是基础拓扑 |
| 镜像 | `ghcr.io/agentes-chat/agentes`；官方声明 amd64/arm64，本次未查镜像 manifest；应用默认 latest，ANAS 必须另锁版本/digest |
| 资源 | 官方给小团队起点 2 vCPU/4 GB/20 GB，同时说明未实测；不含任意浏览器与 CLI 并发的容量保证 |
| 入口 | 可用自己的反代；固定 `PUBLIC_URL` 影响登录 origin、cookie 和回调，不能随意换地址 |
| 数据库复用 | 可配置 `DATABASE_URL`，有复用关系数据库资源的可能；必须核查共享 PostgreSQL 版本、pgvector 和迁移权限 |
| 持久化 | 数据库、附件、`AGENTES_SECRET`；另有执行电脑工作文件、CLI 会话和登录材料 |
| 升级 | 启动自动迁移；必须保留迁移前备份，旧镜像不保证读新数据库 |
| 额外联网 | 模型、工具服务；可选 Jev、Composio、邮件等；遥测默认开启，可关闭 |

固定基线：[Compose](https://github.com/agentes-chat/agentes-chat/blob/11bd1ae181e331fc9ebf98a29a7a53147e7a3ca3/docker-compose.yml)、[完整部署文档](https://github.com/agentes-chat/agentes-chat/blob/11bd1ae181e331fc9ebf98a29a7a53147e7a3ca3/SELF_HOSTING.md)。runner 是独立执行面，不能把 app 容器健康视作它已经安全就绪。

| 商业边界 | 结论 |
| --- | --- |
| 自部署 | 官方称完整功能免费，源码 LICENSE 为 AGPL v3，根包声明 `AGPL-3.0-only`；不据营销声明推定所有商标/依赖均无额外约束 |
| 官方托管 | 定价页年付折算 Personal $24/月、Team $40/月、Business $82/月；分别列 50/200/500 GB，人数与扩容条件另计 |
| 模型费用 | 自有 API 或订阅另付；产品托管费不含模型费用 |
| 企业 IAM | 未找到已接通通用 OIDC/SAML/LDAP 的依据；不能用“所有功能免费”替代协议核验 |
| 可选服务 | Jev 是辅助决策模型，Composio 为部分连接器提供服务；不能把所有预设应用都写成无外部依赖 |

价格来源：[官方定价](https://agentes.chat/pricing)，页面仍有过期上线预告，实际购买条件应以结算时为准。源码许可来源：[LICENSE](https://github.com/agentes-chat/agentes-chat/blob/11bd1ae181e331fc9ebf98a29a7a53147e7a3ca3/LICENSE)。

API Key 与订阅认证的恢复面不同：服务端 Key 依赖 `AGENTES_SECRET` 解密；订阅登录在 runner，数据库备份不含这些登录。上游建议不备份登录目录，因此恢复后可能需要重新登录。ANAS 应明确选择凭据恢复策略，而不能承诺只恢复应用数据库即可完整恢复工作。

## ANAS 接入判断

### 可复用与主要缺口

| ANAS 方面 | 判断与建议 |
| --- | --- |
| Traefik | 可作为 HTTPS 入口；验证 WebSocket、上传限制、OAuth 元数据及 `/mcp` 转发 |
| `relational_database` | 先核实 PostgreSQL/pgvector 兼容性；不为复用强行改变上游要求 |
| IAM | 完整固定基线源码检查：Better Auth、邮箱密码、Google/GitHub/Apple 登录；未接通通用 OIDC/LDAP 或可信头登录。可复用认证库改造 OIDC，不直接声明身份 capability |
| 入口保护 | oauth2-proxy 可保护网页入口，但不完成应用账号映射；还可能影响手机与 MCP OAuth，不能视为统一登录完成 |
| `compute` | 优先在独立受管 VM 中跑 runner；需要验证 Debian/systemd、桌面、网络与用户隔离，不能假设任意容器满足其系统模式要求 |
| 数据 | 数据库/附件按 Module 受管数据设计；用户持久文件与工作目录另行明确归属；凭据不进入公共文档/普通日志 |
| 邮件 | 可接 SMTP；仍要核验邀请、重置及发件凭据范围 |
| Forgejo | 官方 GitHub 集成不能直接当作 Forgejo 兼容；仓库任务、PR、Webhook 与身份授权需要单独证据 |

登录配置来源：[auth.ts](https://github.com/agentes-chat/agentes-chat/blob/11bd1ae181e331fc9ebf98a29a7a53147e7a3ca3/apps/server/src/auth.ts)。专项核查已扩大到固定基线完整源码；结论不外推到之后的提交或未合并 PR。

### 与现有 `ai_agent` 的关系

当前仓库 `modules/ai_agent/README.md` 明确 Module 仍在开发，模型执行未接通，不能自动讨论或执行代码；其目标围绕 Forgejo issue/PR、目录权限和隔离执行。agentes.chat 提供更完整的聊天协作产品，但其自身账号、Agent、审批、任务与 ANAS 并不天然一致。

建议先独立试验，不同步两套任务状态和批准，不让 MCP 客户端替代 ANAS 批准者。若以后只需要外部客户端派发工作，可研究窄范围 MCP 入口；若要全面替换，需要另行确认身份、权限、Forgejo 与数据迁移范围。

复杂度评估：只做独立产品试验为**中**，新增应用、数据库及一个受隔离 runner，数据流尚可限定；与现有编排双向同步或替换则为**高**，涉及两套授权、任务状态、取消、审批及恢复。本报告未最终选定或实施高复杂度设计，进入该阶段前应按仓库规则取得设计确认。

## OIDC 与 LDAP 登录专项核查

### 当前版本结论

在固定提交 `11bd1ae181e331fc9ebf98a29a7a53147e7a3ca3` 的完整源码中，**通用 OIDC 和直接 LDAP 登录均未接通，不能通过现有环境变量直接启用**。OIDC 有复用底层认证库的可行路径；LDAP 若作为上游身份目录，建议由现有 ANAS IAM 对接，再通过 OIDC 登录应用。

本次扩大到完整源码静态检索，检查 OIDC、LDAP/LDAPS、SAML、Generic OAuth、认证代理头、配置 schema、认证依赖、服务端回调和 Web/手机登录入口。没有启动服务、安装依赖或运行身份提供方联调。结论针对固定基线，不能外推到后续提交或尚未合并的 PR。

| 方式 | 当前开箱可用性 | 证据与判断 |
| --- | --- | --- |
| 邮箱密码 | 已接通 | `auth.ts` 的 `emailAndPassword.enabled: true` |
| Google/GitHub/Apple | 已接通 | `socialProviders` 仅注册这三家，配置 schema 有对应 client 参数 |
| 通用 OIDC：Casdoor/LLNG/Keycloak 等 | 未接通 | 没有通用 issuer/client 配置，也没有注册 Generic OAuth/SSO 插件；不能把 Google 登录直接改成任意 issuer |
| 直接 LDAP/AD 密码认证 | 未接通 | 未找到目录连接、bind/search、LDAP 客户端依赖或 LDAP 登录入口 |
| 可信反代头自动登录 | 未接通 | 未找到以 `Remote-User`、`X-Forwarded-User` 或 `X-Auth-Request-User` 建立业务会话的处理 |
| MCP OAuth | 已接通，但用途不同 | 应用作为授权服务端授予 MCP 调用权限，不是作为 OIDC 客户端接受企业登录 |

关键证据：

- [认证入口 auth.ts](https://github.com/agentes-chat/agentes-chat/blob/11bd1ae181e331fc9ebf98a29a7a53147e7a3ca3/apps/server/src/auth.ts)：Better Auth 配置、邮箱和社交登录、注册准入、会话创建检查。
- [配置 schema](https://github.com/agentes-chat/agentes-chat/blob/11bd1ae181e331fc9ebf98a29a7a53147e7a3ca3/packages/config/src/schema.ts)：登录提供方参数是指定厂商，不是任意 OIDC issuer；`TRUSTED_PROXIES` 不能解释成受信用户头登录。
- [共享客户端类型](https://github.com/agentes-chat/agentes-chat/blob/11bd1ae181e331fc9ebf98a29a7a53147e7a3ca3/packages/client/src/api/types.ts)：`SignInProvider` 限定 `google | github | apple`。
- [MCP 认证设计](https://github.com/agentes-chat/agentes-chat/blob/11bd1ae181e331fc9ebf98a29a7a53147e7a3ca3/docs/adr/0119-mcp-server.md)：明确该发现元数据没有 OIDC scopes 和 `id_token`。存在 `/.well-known/openid-configuration` 这个路径并不代表应用支持企业 OIDC 登录。

### OIDC 改造是否可行

**可行性较高，最小 Web 登录改造复杂度为中；完整 ANAS 身份生命周期集成复杂度为高。** 前者复用已有认证库和会话表，无需新增认证服务；后者还涉及撤权、旧会话、移动端、权限与正在运行的任务。

服务端依赖声明为 Better Auth `^1.7.7`。其[官方 Generic OAuth 文档](https://better-auth.com/docs/plugins/generic-oauth)提供任意 OAuth2/OIDC Provider 的注册、discovery、PKCE 和资料映射机制。该能力属于库，应用尚未启用；文档是当前版本说明，实施前还需针对实际锁定版本核对 API，不能直接复制最新示例后宣称可用。

预期最小改动范围：

| 位置 | 必要改动 |
| --- | --- |
| `packages/config/src/schema.ts` | 增加固定企业 Provider 的 issuer/discovery、client ID/secret、scope 配置及校验 |
| `apps/server/src/auth.ts` | 注册 OIDC 插件，处理用户资料映射、已验证邮箱、注册准入和账号绑定 |
| `packages/client/src/api/types.ts` | 增加企业 Provider 与公开能力标识，避免现有三家枚举排除它 |
| Web 认证适配和登录按钮 | 增加企业登录入口，使用锁定 Better Auth 版本对应的客户端调用及回调 |
| 手机及桌面登录 | 若纳入范围，增加入口并验证深链/浏览器回跳；手机 `socialAuthorizations` 和 `expoProxyAllowed` 只允许三家配置的端点，需要明确增加企业授权端点 |
| 部署 | 在现有 IAM 注册 client，精确配置 HTTPS 回调、Secret、公开地址和代理路由 |

现有账号表有 `providerId`、`accountId`、`userId`，适合复用外部身份到本地用户的映射，不必先设计一套同步数据库。但必须检查唯一性、绑定策略和库的实际处理，不能只凭列存在认定已经满足身份安全要求。推荐以固定 Provider 对应的 `(issuer, sub)` 识别人；邮箱和显示名是可变资料。未经明确策略不按同邮箱自动合并既有本地账号，防止邮箱复用导致身份错绑。

注册成功也不等于得到工作空间权限。当前 `user.create.before` 检查准入，随后还有邀请、成员及角色；企业登录必须明确“只认证”还是“同时允许建号/加入指定工作空间”，不默认把所有目录用户加入或提升为管理员。

完整 SSO 还需要单独解决：

- **禁用与撤权：**IdP 拒绝下次登录不等于应用现有 session、MCP token 或运行任务立即失效；需要对接应用会话/权限撤销路径，并验证正在执行的任务如何停止。
- **双向登出：**当前 Web 适配只调用应用 `signOut`；不能据底层库文档推定企业单点登出已接通。应验证 RP 发起登出、IdP 通知、移动会话和缓存边界。
- **OIDC-only：**密码登录当前固定开启；若要求仅企业登录，需要调整登录、注册、密码添加/重置及敏感操作再认证。尤其无邮件时 `deletionProof` 使用本地密码确认，纯 OIDC 用户可能没有此密码。
- **客户端边界：**先完成 Web 登录不能称手机、桌面和 MCP 授权链路全部兼容；MCP 授权时的网页登录也要覆盖。

以上是适配风险与研究建议，未添加为新的验收要求，也未实施高复杂度方案。

### LDAP 的两种含义

**方案一：LDAP 用户经现有 IAM 登录，推荐。**

```text
用户 → agentes.chat 的企业登录 → OIDC → ANAS 现有 IAM → Samba AD/LDAP
```

应用只维护 OIDC 集成；目录密码验证、MFA 和统一登录由现有 IAM 处理。无需新增 LDAP 桥接服务，也不把目录密码交给 agentes.chat。对已有 Casdoor/LLNG，应选择当前部署实际使用的 IAM；具体 client 自动注册与 capability 声明要在实施范围确认后再设计。

**方案二：应用直接以 LDAP 用户名密码登录，不推荐作为首选。**

当前源码没有相应扩展。需要开发受 TLS 保护的目录查询和用户 bind、本地用户/会话映射、稳定目录标识、账号状态及组策略，并处理连接失败、密码变更和存量 session。它会让应用接触目录密码，且仅认证成功也不产生跨应用 SSO。这比复用现有 IAM 增加更多定制代码和维护面。

把 oauth2-proxy 或反代放在前面只能增加入口认证：应用没有可信头登录实现，内部仍会要求自己的会话。若再写可信头自动建号与会话桥接，便是另一个需要维护的认证实现，不比接 Better Auth OIDC 更简单。

### 推荐与待验证项

建议优先研究一个固定企业 OIDC Provider，首先限定 Web 登录；LDAP 作为 IAM 背后的身份源。暂不新增 LDAP 客户端、身份同步服务或每工作空间动态 SSO 管理。

实施前应明确是否要求 OIDC-only、首次建号/邀请规则、手机桌面范围和立即撤权。若需要完整接入，先按仓库设计确认规则确认高复杂度部分，再实施。后续 PoC 应覆盖两位用户、邮箱/名称变化、同邮箱账号绑定冲突、禁用用户、退出、已有会话、MCP 授权和敏感操作再认证。当前只有静态证据，无可用性验收结果。

## 建议的 PoC 清单

以下为建议验证项，不自动加入需求矩阵，也不代表已执行：

1. 锁定 release、源码提交及镜像 digest，核验 amd64/arm64；启动应用和数据库，记录实际资源、健康及 WebSocket。
2. 使用独立测试账号和隔离 runner；分别验证 Claude Code、Codex 登录、重启、过期、并发、取消和撤销。Gemini 首先验证 API，订阅只在明确许可后测试。
3. 比较多 Agent 同用户与系统隔离模式，验证目录、进程、认证文件及跨工作空间不可越权；不把每个 Agent 一个系统用户等同于 VM 隔离。
4. 验证审批绑定原始参数、重试不重复执行、拒绝后不执行，以及 shell/浏览器不能绕过约定边界。
5. 通过 `/mcp` 测试两用户可见性、授权撤销、等待超时、任务结果及人工审批；分别检查公网 AI 客户端与本机 CLI 的可达性。
6. 调查原生 OIDC 扩展最小成本，验证账号稳定标识、停用/撤权和登出；SSO 未完成前保持实验属性。
7. 恢复数据库、附件与 Secret，确认 runner 工作目录及登录的恢复/重登策略；测试升级失败后的版本配套恢复。
8. 验证真实 Forgejo 接口；只有需求确实要求它时才设计适配层，不默认增加任务同步服务。

完成前只能称“有源码和适配路径”，不能称“已接入 ANAS”或“订阅账号可稳定供团队使用”。
