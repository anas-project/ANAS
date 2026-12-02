---
doc_type: research
status: proposed
created: 2026-11-03
updated: 2026-11-03
evidence_as_of: 2026-11-03
---

# 个人 AI Agent 与 ANAS 接入研究

> 状态：外部产品、上游源码与 ANAS 工作树研究；接入建议未确认、未实施。没有安装候选、调用付费模型、绑定聊天账号或部署服务，也没有完成运行、隔离、备份恢复或真实 IAM 验收。日期采用 Asia/Singapore。

## 1. 结论

**值得接入，但建议作为个人助手应用独立评估，保留现有 `ai_agent` 的 Forgejo 编程协作定位。** 两类产品都能调用模型和工具，却有不同的账号归属、记忆、入口和任务生命周期。不能仅增加一个 runtime 名称，就认为个人助手已经接入。

建议保留三个优先候选，先用同一组个人场景验证，再选择一个：

- **OpenClaw：完整个人助手的首个验证基准。** 聊天入口、Control UI、自动化和工具生态覆盖面广；但官方明确一个 Gateway 是一个信任边界，不提供相互不信任用户共享 Gateway 的安全隔离。适合先验证一个人、一个独立实例。[官方安全模型](https://github.com/openclaw/openclaw/blob/82ed358b3548df1fdf46ee47453834318a1e6959/docs/gateway/security/index.md)。
- **Hermes Agent：长期记忆与技能积累的重点对照。** 有会话检索、记忆、技能学习、定时任务和 MCP。自托管后台已支持 OIDC，但登录者均按机器所有者对待，且只支持 public client + PKCE；不能把“可以登录”理解成“已有每用户数据隔离”。[官方介绍](https://github.com/NousResearch/hermes-agent/blob/f0d94882e89ab8d4098b5bb2f166adfb9ee0a0ab/README.md)、[后台认证](https://github.com/NousResearch/hermes-agent/blob/v0.22.6/website/docs/user-guide/features/web-dashboard.md#self-hosted-oidc-provider)。
- **nanobot：优先考虑部署精简、WebUI 和实例拆分的备选。** 当前版本已有 WebUI、聊天渠道、MCP、记忆和自动化；官方明确一个实例中的项目共享长期记忆，独立用户应采用独立实例。Docker 路径目前要求从官方源码构建，不能随意拿第三方同名镜像。[部署](https://github.com/HKUDS/nanobot/blob/v0.4.0/docs/deployment.md)、[多实例](https://github.com/HKUDS/nanobot/blob/384b7638307e5c9279286df78ace5759311ea603/docs/multiple-instances.md)。

NanoClaw 和 ZeroClaw 是有明确用途的备选；PicoClaw 上游仍警告 v1.0 前不要用于生产；Khoj 更适合文档问答与知识检索，最近维护信号偏弱，不作为本轮通用执行助手首选。这里的优先级是**进入实验的顺序**，不代表经过实测的能力、性能或安全排名。

## 2. 主题与范围

| 项目 | 本轮口径 |
| --- | --- |
| 核心类别 | 可自部署、长期运行，能通过聊天或 Web 接任务，保留个人上下文并调用工具的个人助手 |
| 相邻类别 | 知识检索助手、多人聊天前端、编程 Agent 控制台、工作流搭建平台 |
| 默认用户与规模 | ANAS 自用和小型家庭／团队；先研究单人实例，再分析约 2–10 人的独立使用；不是已确认的产品需求 |
| 部署目标 | Linux、Docker Engine + Compose v2、Traefik HTTPS；amd64 / arm64 分别核验 |
| 模型前提 | 优先可自选模型；先按远程 API 评估，NAS 本地推理另算内存、模型与 GPU 成本 |
| 主要问题 | 采用哪个项目；IAM 是否真的隔离个人；怎样复用现有能力；需要新增哪些组件 |
| 排除 | 纯模型权重、纯 SDK、SaaS-only 产品、仅本机桌面操作且无已核验 NAS 服务端路径的方案 |
| 证据层级 | 官方许可、固定提交文档／源码、Release/API 快照；目录只用于发现 |
| 局限 | 未做功能对测、镜像 manifest 检查、资源测量或安全渗透；没有宣称覆盖市场全部项目 |

必须分清：**模型**负责生成；**Agent 运行时**负责会话、记忆、工具和任务；**ANAS 接入**负责部署、入口、身份、持久数据与平台授权。支持 OpenAI-compatible API，不等于模型在 NAS 本地运行；具备 MCP 客户端，也不等于 ANAS 已有可调用的 MCP 服务。MCP（Model Context Protocol）是向助手提供工具等能力的协议。

## 3. 发现来源与候选去向

### 3.1 发现方法和未完成的目录检索

使用三类独立来源：GitHub 官方仓库／发行搜索、[awesome-selfhosted 的 AI 条目](https://github.com/awesome-selfhosted/awesome-selfhosted#artificial-intelligence-ai)、AlternativeTo。另检查了 [selfh.st Apps](https://selfh.st/apps/)，但页面依赖 JavaScript，本次文本工具未能列出应用，不能当成已完成目录检索。

反向检索以 **ChatGPT、Claude、Poe** 为商业体验基准，分别关注通用对话与工具、文件工作、模型选择；这里只作为发现方向，不比较它们的现行套餐或可用功能。已尝试其 `license=opensource&platform=self-hosted` alternatives 页面，组合过滤页面均访问失败；[ChatGPT 自托管列表](https://alternativeto.net/software/chatgpt/?platform=self-hosted)和 [Claude 列表](https://alternativeto.net/software/claude/)可读。第二跳打开了 [Hermes alternatives](https://alternativeto.net/software/hermes-agent/)，发现 OpenClaw、NanoClaw 等；OpenClaw 列表和下一页访问失败。

因此，本报告是**有边界的候选比较**，不声称已完成目录全分页或严格穷尽。目录中把模型、桌面客户端和服务端混列的条目，必须回到上游核对。

### 3.2 候选台账

| 项目 | 分类 / 首次来源 | 去向与证据状态 |
| --- | --- | --- |
| OpenClaw | 核心 / 用户点名、官方仓库 | 深查；身份、工具及 Docker 文档已核验 |
| NousResearch/hermes-agent | 核心 / 用户点名、官方仓库 | 深查；不要混同 Hermes 模型或其他同名项目 |
| HKUDS/nanobot | 核心 / GitHub 搜索 | 深查；这里指 HKUDS 项目 |
| NanoClaw | 核心 / GitHub、Hermes alternatives | 深查；现行主仓库为 `nanocoai/nanoclaw`，旧 `qwibitai` 链接不另算候选 |
| ZeroClaw | 核心 / GitHub 搜索 | 深查；采用 `zeroclaw-labs/zeroclaw`，不按同名网站推定官方身份 |
| PicoClaw | 早期核心 / GitHub 搜索 | 核验 README、Compose、许可和发行；生产用途降级 |
| Khoj | 相邻 / awesome-selfhosted、AlternativeTo | 核验 README、Compose、许可和活动；偏知识助手 |
| AnythingLLM | 相邻 / awesome-selfhosted、AlternativeTo | 官方 README 确认多用户、文档问答和 Agent；本轮未深查 IAM 与执行隔离 |
| LibreChat | 相邻 / AlternativeTo | 候选保留；官方仓库 README 读取失败，本轮不作认证、许可或部署结论 |
| Open WebUI | 相邻、附加许可限制 / GitHub | 可作为 AI 入口；当前 LICENSE 有品牌保留条件，不混入严格宽松许可主表 |
| Dify | 相邻、附加许可限制 / GitHub | LLM 应用／工作流平台；LICENSE 对多租户等情形有额外条件 |
| n8n | 相邻、源码可用 / GitHub | 事件与工作流自动化平台；Sustainable Use / Enterprise 许可，不按 MIT 项目处理 |
| OpenHands / Agent Canvas | 相邻 / GitHub | 当前 README 定位开发者 Agent 控制台；与已有 Forgejo 协作问题更接近 |
| Pipali | 相邻、Beta / Khoj README | 桌面 AI coworker；当前 README 要求通过 Pipali Platform 使用模型，不作为独立 NAS 服务首选 |
| Thunderbolt | 相邻待核验 / Hermes alternatives | 目录线索，未核验官方部署与许可；不进入排名 |
| ChatGPT、Claude、Poe | 排除 / 商业基准 | 仅用于反向发现，不当作可打包的 ANAS 开源 Module |
| Apertus、Qwen／Llama 等模型条目 | 排除 / 目录检索 | 模型不是完整个人 Agent 服务，不进入同一排名 |

相邻项目的依据：[AnythingLLM](https://github.com/Mintplex-Labs/anything-llm)、[Open WebUI LICENSE](https://github.com/open-webui/open-webui/blob/main/LICENSE)、[Dify LICENSE](https://github.com/langgenius/dify/blob/main/LICENSE)、[n8n LICENSE](https://github.com/n8n-io/n8n/blob/master/LICENSE.md)、[OpenHands](https://github.com/OpenHands/OpenHands)、[Pipali](https://github.com/khoj-ai/pipali)。这些只支持本表的分类，不代表已完成完整选型。

## 4. 产品与部署比较

### 4.1 产品能力

“原生”指本轮阅读的上游材料描述该能力，不代表 ANAS 已集成；“未确认”不等于不支持。

| 项目 | 入口 | 长期上下文／自动化 | 外接 ANAS 能力 | 多人边界 |
| --- | --- | --- | --- | --- |
| OpenClaw | Control UI、多个聊天平台、配套客户端 | 个人 workspace／记忆、定时任务、多 Agent | 原生 MCP 客户端、插件和工具；可通过 HTTP / stdio 接外部工具 | 支持可信团队共用；Gateway 不是敌对多租户边界 |
| Hermes | CLI/TUI、Web Dashboard、桌面与聊天 Gateway | 记忆、历史检索、技能积累、cron | 原生 MCP，支持本地 stdio 和远程 HTTP、工具过滤 | profile／会话不能代替独立用户权限；后台登录者拥有所有者权限 |
| nanobot | 当前已有 WebUI/TUI、API 和多个聊天平台 | 记忆、skills、cron 等 | 原生 MCP 和工具 | 同一实例项目共享记忆；独立实例拆配置、workspace 和端口 |
| NanoClaw | 渠道由 skills 按需安装；本地 CLI | 每 Agent group 的 workspace、记忆和定时任务 | 基于 Agent SDK 和 MCP，可修改代码／安装 skills | separate agent groups 可分离；同 Agent 的不同 session 仍共享记忆 |
| ZeroClaw | CLI、Gateway 与多渠道；Web 具体用户体验未对测 | Agent 运行时、工具策略、记忆／自动化能力依配置 | 原生支持 MCP、HTTP、shell 等 | 未确认可直接接 ANAS 的独立多用户账号／权限体系 |
| PicoClaw | WebUI Launcher、Gateway、多个聊天渠道 | 记忆和自动化；实际行为未测 | 原生 MCP | 未确认可满足 ANAS 多用户授权；上游仍有生产禁用提示 |
| Khoj | Web、编辑器／桌面／手机及部分消息入口 | 文档语义检索、定制 Agent、研究与通知自动化 | 原生知识入口；本轮未确认通用 MCP 接法 | 应用有用户数据模型，具体 OIDC、组同步与撤权未确认 |

依据为 §9 固定提交下各仓库的 README，辅以 §5 的专项文档。不要继续套用“nanobot 只有 CLI”“OpenClaw 没有 MCP”“Hermes 没有 Web/OIDC”的旧印象。

### 4.2 部署、依赖和持久化

| 项目 | 可用部署路径与架构证据 | 必需／可选依赖 | 主要备份面与 ANAS 适配级别 |
| --- | --- | --- | --- |
| OpenClaw | 官方 Docker / Compose；GHCR 主镜像、Docker Hub 镜像；文档提供 amd64/arm64 构建路径，发行 manifest 未实查 | 必需：Gateway 和持久状态、模型服务；可选：浏览器、工具沙箱和渠道插件 | 状态目录、各 Agent workspace／数据库、认证和渠道状态；**A**，先单人独立实例，代理认证与宿主边界须验证 |
| Hermes | 官方 `nousresearch/hermes-agent` 镜像；文档声明 amd64/arm64 构建测试 | 必需：运行时、SQLite／文件状态、模型；可选：浏览器、MCP、外部终端 backend、Honcho 等 | 官方 Docker 统一 `/opt/data`，含认证、记忆、skills、sessions、profiles；**A**，独立实例可试，OIDC 必须限制为实例所有者 |
| nanobot | 官方 Dockerfile / Compose，当前文档要求源码构建；Linux x64/ARM64 wheel 不等于已验证同架构容器镜像 | 必需：Python 运行时、配置／workspace、模型；WebUI 已随包／构建交付；渠道有额外依赖 | config、sessions、workspace、cron、media；**A**，拓扑直接，但 ANAS 要维护可重复构建和镜像发布 |
| NanoClaw | Node 主控 + 每会话 Agent 容器；当前以 Docker 为主 | 必需：容器引擎、Agent SDK、持久状态；当前 setup 还安装凭据网关；定制常依赖 Claude Code | 主库、group workspace、每 session 的 inbound/outbound SQLite、渠道登录及网关配置；**B**，容器管理与凭据网关增加接入成本 |
| ZeroClaw | 官方 `ghcr.io/zeroclaw-labs/zeroclaw`，文档声明 amd64/arm64，Rust 单二进制 | 必需：运行时、配置／数据、模型；可选：shell/browser、OS 沙箱 | `/zeroclaw-data` 等配置与 workspace；**B**，适合精简运行时，IAM 与具体工具兼容仍需补验 |
| PicoClaw | 官方 Compose 使用 `sipeed/picoclaw`／launcher；README 列多 CPU 平台，镜像 manifest 未验证 | 必需：Go 二进制、配置／workspace、模型；WebUI Launcher 为另一构建目标 | Compose 的 data 及 workspace；**C**，资源实验可用，当前上游警告阻止生产推荐 |
| Khoj | 官方 Compose 有 Khoj、pgvector/PostgreSQL、Terrarium、SearXNG、computer 等服务 | 应用数据依赖 PostgreSQL／向量能力；检索、代码和 computer 服务应按场景裁剪，不能无验证删除依赖 | 数据库、文档原件／索引及配置；**C**，知识检索专项，不为个人助手一期引入整套服务 |

A 表示可优先实验，B 表示有明确成本，C 表示专项用途；均不是上线资格。依据：[OpenClaw Docker](https://github.com/openclaw/openclaw/blob/82ed358b3548df1fdf46ee47453834318a1e6959/docs/install/docker.md)、[Hermes Docker](https://github.com/NousResearch/hermes-agent/blob/f0d94882e89ab8d4098b5bb2f166adfb9ee0a0ab/website/docs/user-guide/docker.md)、[nanobot Dockerfile](https://github.com/HKUDS/nanobot/blob/384b7638307e5c9279286df78ace5759311ea603/Dockerfile)、[NanoClaw 运行器](https://github.com/nanocoai/nanoclaw/blob/acc2b1c8f52a954368cfaf04b61c32f9a1efc280/src/container-runner.ts)、[ZeroClaw 容器](https://github.com/zeroclaw-labs/zeroclaw/blob/9dbb57231f48e26fee56243de4f7845924ce4f04/docs/book/src/setup/container.md)、[PicoClaw Compose](https://github.com/sipeed/picoclaw/blob/bbf6893ca7afad27f1d00a0f5a45982a549c6ed6/docker/docker-compose.yml)、[Khoj Compose](https://github.com/khoj-ai/khoj/blob/ae229ca894c0b80ad84664afcfdde523b5e87057/docker-compose.yml)。

### 4.3 许可、社区自部署与付费边界

| 项目 | 核验的源码许可 | 社区自部署与厂商依赖 | 付费／未确认边界 |
| --- | --- | --- | --- |
| OpenClaw | MIT | 可自部署和自选模型；不必使用厂商托管模型服务 | 模型、搜索、语音、消息平台可能收费；托管套餐／企业差异未逐项核验 |
| Hermes | MIT | 可自选 Provider；Nous Portal 是可选集中服务，不是本地运行或自托管 OIDC 的必需账号 | Portal 的订阅、工具服务与模型费用另算；没有核验官方免费额度或完整企业矩阵 |
| nanobot | MIT | 官方源码可构建，无已发现的核心 license-key 前置 | 第三方 API、Render 等费用独立；未确认厂商企业功能矩阵 |
| NanoClaw | MIT | 默认本地构建；预构建加固镜像和托管 Slack 等可选权益需要账号；模型授权、渠道和凭据网关另行配置 | 不能把 MIT 解释为模型订阅或所有网关功能免费；网关许可／长期运维尚需独立核验 |
| ZeroClaw | MIT OR Apache-2.0 | 许可文件同时存在；GitHub API 只识别 Apache-2.0，不以该单字段覆盖双许可 | 名称／标志有商标边界；云和企业差异未核验 |
| PicoClaw | MIT | 可自构建／下载二进制，不代表上游已认可生产可用 | 硬件和模型费用独立；无完整付费功能矩阵结论 |
| Khoj | AGPL-3.0 | 可自托管、自选模型；官方另有 Cloud / Enterprise 入口 | 社区与企业 SSO／审计等具体差异未确认，不因主仓库开源推定全部企业能力免费 |

许可已读取各固定提交的 `LICENSE`，ZeroClaw 读取 `LICENSE-MIT` 与 `LICENSE-APACHE`；可从 §9 固定提交表定位。这里只说明分发和集成评估依据，不给出商业使用的完整许可审查结论。

## 5. 重点候选的实际接入障碍

### 5.1 OpenClaw

**优点**：产品覆盖面适合作为“NAS 上一个随时可用的助手”的比较基准。当前已有原生 MCP 客户端，可用 stdio、SSE 或 Streamable HTTP 接工具；连接的工具仍受工具策略约束，不必为 ANAS 先造专有插件协议。[MCP 文档](https://github.com/openclaw/openclaw/blob/82ed358b3548df1fdf46ee47453834318a1e6959/docs/tools/mcp.md)。

**入口身份**：官方 trusted-proxy 模式能读取受信代理传来的用户头，提供可信代理地址和用户白名单设置。这给 ANAS 的 IAM／ForwardAuth 提供了候选路径，**不是已验证的原生 OIDC client 接入**。Traefik 本身只做路由不能建立此身份，代理须清除伪造头，实例端口不能允许绕过，WebSocket 同样要验证。[Trusted proxy auth](https://github.com/openclaw/openclaw/blob/82ed358b3548df1fdf46ee47453834318a1e6959/docs/gateway/trusted-proxy-auth.md)。

**个人隔离**：不同 Agent 的 workspace、认证和 session 分开，并不把共享 Gateway 变为强多租户系统。DM 默认还可能归并到主 session，单人多入口和多个人需要不同配置。ANAS 若按“每人独立个人助手”交付，建议先分 Gateway、凭据和卷，不让全部目录用户共享一个控制台。[Multi-agent](https://github.com/openclaw/openclaw/blob/82ed358b3548df1fdf46ee47453834318a1e6959/docs/concepts/multi-agent.md)。

**执行与运维**：工具沙箱不是默认开启；把整个 Gateway 放进非特权容器能限制宿主暴露，但工具仍可能读取该容器中的助手状态与凭据，不能称作工具间隔离。官方内层 Docker 沙箱与 ANAS 不向模型开放宿主 Docker socket 的边界需要单独选择；不能直接照抄挂 socket 方案。当前健康检查还区分 liveness、startup 和 channel readiness，Module 不能把单一渠道掉线一律当进程死亡重启。[Docker](https://github.com/openclaw/openclaw/blob/82ed358b3548df1fdf46ee47453834318a1e6959/docs/install/docker.md)。

### 5.2 Hermes Agent

**优点**：长期记忆、会话检索和把经验保存为 skills 的机制更贴合持续使用的个人助手。实际记忆质量、纠错和敏感信息遗忘仍需对测，不能照抄“唯一具有学习闭环”等营销比较。

**最关键的 OIDC 限制**：`v0.22.6` 后台文档明确：

- 使用 authorization code + PKCE S256 的 **public client**，不支持要求 `client_secret` 的 confidential client；
- 校验 issuer、audience、签名和时间，`sub` 映射为会话 user_id；
- 每一个能登录的账号都按机器所有者运行，须在 IdP 把应用限制给实例所有者；
- token revocation 不等于已经具备 ANAS 要求的双向登出、目录实时撤权和运行任务停止。

因此，后台可接 OIDC 是正面因素，但直接给全体 ANAS 用户开应用权限会暴露配置、凭据管理和会话等所有者能力。多 profile 管理也不是人员租户隔离。[固定 Release 的认证说明](https://github.com/NousResearch/hermes-agent/blob/v0.22.6/website/docs/user-guide/features/web-dashboard.md#self-hosted-oidc-provider)。

**部署与数据**：官方容器使用 `/opt/data` 保存所有可变状态，便于纳入 ANAS 备份；但内含密钥，备份自身也要控制访问。不得让两个 Gateway 容器同时写同一 data 目录。SQLite WAL、容器共享文件系统及并发读写有明确注意事项，不能把 NFS／SMB 上能打开数据库当成安全支持。[Docker 与数据约束](https://github.com/NousResearch/hermes-agent/blob/f0d94882e89ab8d4098b5bb2f166adfb9ee0a0ab/website/docs/user-guide/docker.md)。

**工具边界**：原生终端 backend 有 local、Docker、SSH 等。最小 NAS 实验可以把 local 的执行限制在助手自己的外层容器中；这不要求宿主 socket，但也不保护该助手自身持有的凭据。若进一步要求工具与记忆／凭据互相隔离，再比较独立执行环境；不预先引入 SSH 中转或嵌套容器平台。[安全](https://github.com/NousResearch/hermes-agent/blob/f0d94882e89ab8d4098b5bb2f166adfb9ee0a0ab/website/docs/user-guide/security.md)、[MCP](https://github.com/NousResearch/hermes-agent/blob/f0d94882e89ab8d4098b5bb2f166adfb9ee0a0ab/website/docs/user-guide/features/mcp.md)。

### 5.3 nanobot

当前已经不是只有少量 Python 代码和终端的早期产品：WebUI、TUI、渠道和 API 共用 Python Gateway，项目／话题不会分开长期记忆。官方通过 `--home` 或独立 config/workspace 运行多个实例，明确要求独立端口和路径。[README](https://github.com/HKUDS/nanobot/blob/384b7638307e5c9279286df78ace5759311ea603/README.md)、[实例模型](https://github.com/HKUDS/nanobot/blob/384b7638307e5c9279286df78ace5759311ea603/docs/multiple-instances.md)。

优势是可以先维持一个 Gateway、一套状态目录的直接拓扑；代价是 ANAS 要从官方固定源码构建镜像，维护 WebUI 构建和渠道依赖。配置／Docker 入口支持凭据初始化，但修改环境变量不必然轮换已有持久凭据，Hook 不能只更改 env 就宣称轮换成功。未核验原生 ANAS OIDC，Web bootstrap token 不是目录账号。[部署与轮换注意事项](https://github.com/HKUDS/nanobot/blob/v0.4.0/docs/deployment.md)。

`restrictToWorkspace` 是应用保护，shell sandbox 是另一层；HTTP 的 SSRF 检查也不管 shell 和 stdio MCP 的所有出网，仍须容器／宿主网络约束。[配置和安全](https://github.com/HKUDS/nanobot/blob/384b7638307e5c9279286df78ace5759311ea603/docs/configuration.md#security)。

### 5.4 其他方案为什么不是首选

- **NanoClaw**：每 Agent group 的容器与 workspace 隔离值得借鉴；但主控实际创建 Agent 容器，当前拓扑还含凭据网关，不能把它看作一个普通聊天容器。ANAS 要决定由谁持有容器管理权限、如何接 compute，以及 skills 改写代码后的升级路径；因此接入复杂度高于单实例试用。[README](https://github.com/nanocoai/nanoclaw/blob/acc2b1c8f52a954368cfaf04b61c32f9a1efc280/README.md)、[隔离模型](https://github.com/nanocoai/nanoclaw/blob/acc2b1c8f52a954368cfaf04b61c32f9a1efc280/docs/isolation-model.md)。
- **ZeroClaw**：Rust 单二进制、官方多架构容器和受监督工具策略适合资源受限设备；但“运行时更精简”不证明它在相同模型、浏览器、MCP 和任务下更省总资源，也没有解决 ANAS 人员权限。需要对关键工具逐个兼容验证。[README](https://github.com/zeroclaw-labs/zeroclaw/blob/9dbb57231f48e26fee56243de4f7845924ce4f04/README.md)。
- **PicoClaw**：Go、多 CPU 架构和国内聊天渠道有吸引力；README 中“<10 MB”是上游的核心进程宣传，不含完整模型、浏览器、工具和存储。尤其上游仍明确警告 v1.0 前不要部署生产，本轮不能据轻量宣传推荐上线。[README](https://github.com/sipeed/picoclaw/blob/bbf6893ca7afad27f1d00a0f5a45982a549c6ed6/README.md)。
- **Khoj**：适合“查我的 NAS 文档、生成研究和订阅摘要”。当前 Compose 的多个服务和向量数据库增加运维面，近 90 天默认分支提交查询为 0；README 引导到新桌面项目 Pipali，但不能因此推断 Khoj 已归档或存在官方服务端替代。[README](https://github.com/khoj-ai/khoj/blob/ae229ca894c0b80ad84664afcfdde523b5e87057/README.md)。

**国内入口单独评估**：nanobot 当前 README 提到 Feishu 和 WeChat；PicoClaw 列有钉钉、飞书、企微等官方渠道指南；Hermes README 列的 HermesClaw 是社区微信桥。支持名称不证明是同一种微信账号接入，更不能把群机器人 webhook 当作可验证个人身份的双向助手。ANAS 应先选一种实际入口再测登录、回调／长连接和撤销。[PicoClaw 渠道表](https://github.com/sipeed/picoclaw/blob/bbf6893ca7afad27f1d00a0f5a45982a549c6ed6/README.md)、[Hermes 社区桥](https://github.com/NousResearch/hermes-agent/blob/f0d94882e89ab8d4098b5bb2f166adfb9ee0a0ab/README.md#community)。

## 6. ANAS 当前能复用什么，缺什么

本地判断依据是工作树源码，而非仅依据旧设计。基线 HEAD 为 `90750a9bd73fec03031a2181a13ba9a706b31e33`；有大量既有未提交改动，**该提交号不能完整表示本次读取的工作树**。关键文件指纹见 §9。

| 能力 | 本轮观察到的当前边界 | 对个人 Agent 的意义 |
| --- | --- | --- |
| 现有 `ai_agent` | manifest 为 developing、默认 disabled；`orchestrator/main.go` 接通 bootstrap、webhook 入库和 sweep；未接通 inbox 消费到模型／工具执行 | 不能把它当作已经可用的通用 Agent 平台，也不把个人助手接入状态写成现有模块完成 |
| Compose 与 Traefik | 有现成 Module 声明、Hook、域名和代理机制 | 可复用部署入口；WebSocket、回调 URL、Origin 和代理头仍需按候选验证 |
| IAM / public PKCE | Casdoor、LLNG Hook 均已有 `PUBLIC_CLIENT` 注册分支；OIDC 注册不等于已针对 Hermes 验证 | Hermes 无须先造另一套 IdP，但必须测试两种 Provider 的实际登录、单人 app 限权、稳定身份与撤销 |
| 人员身份 | 既有规范以目录 anchor 作为持久身份依据 | 如自动分配实例，用可信身份域 + anchor 绑定所有者；用户名／邮箱改名不能认领别人状态 |
| 应用目录和门户 | 已有应用登记和访问过滤的实现／规范；整体仍有 developing 与未完成事项 | 可先登记专用入口；目录里隐藏卡片不等于后端鉴权或任务停止 |
| `compute` / Incus | 有受限 project／证书、配额、卷与网络契约；各适用实机验收仍看配套计划 | 后续独立执行实例可评估复用；不是 Docker socket 的即插即用替代，也不是首个只读助手的强制依赖 |
| 数据库 | 有 `relational_database` Contract；候选多数使用自己的 SQLite／文件布局 | 保留候选原生存储，不为“统一”强改 PostgreSQL；Khoj 复用 PostgreSQL 仍需核验 pgvector 扩展版本 |
| 服务 API | `service_routes.go` 使用独立服务身份与权限／对象范围；调用服务负责用户授权 | 不是可把管理员令牌交给模型的通用权限层；现有凭据读取 API 尤其不应作为默认 Agent 工具 |
| MCP | 本次扫描 `internal/api`、`cmd/anasd` 和 `contracts` 未发现通用 MCP endpoint | 初期接候选已有工具或指定应用 API；ANAS MCP 适配是新增工作，不能把研究中的 `/mcp` 写成可执行接口 |
| Mail Access | 当前 Contract 明确：登记、用户订阅配置与撤销已有实现；正文、附件、投递和历史恢复未完成 | “汇总我的邮件／识别账单”目前不能依靠正式 ANAS Mail Access 链路宣称可用 |
| 用户私有文件区 | 方向已确认，分配、授权与恢复仍为提案 | 不能写成已可自动获取的路径／manifest 字段；初试用明确选定的测试文件，不直接挂全体 Home |
| LLM Gateway | 现有要求仍为待讨论，无已完成的统一网关 | 不列为前置依赖；可先用独立、可撤销的模型 API key，不借本轮直接引入集中代理 |

代码与规范入口：[AI Agent 模块](https://github.com/anas-project/ANAS/tree/master/modules/ai_agent)、[服务 API](/architecture/service-api)、[目录身份键要求](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/directory-identity-key.md)、[compute](/reference/module-contracts/compute)、[Mail Access](/reference/module-contracts/mail_access)、[用户私有文件区提案](/architecture/user-private-files)、[LLM Gateway 待讨论范围](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/llm-gateway.md)。在线 master 入口便于导航，本轮实际结论以本地文件及指纹为准。

## 7. 接入方式与复杂度

以下是供选型的方案比较，不是已确认实施设计；不新增 Module、Capability 或配置字段。

| 方案 | 组成和数据流 | 复杂度 | 判断 |
| --- | --- | --- | --- |
| 单人独立实例试用 | 一个候选运行时 + 自有状态卷；Traefik／现有 IAM 保护专用入口，或只选一个已配对 IM；模型 API；先用测试文件与只读工具 | **低**：组件少，无个人数据副本同步；入口和存储是主要验证面 | 推荐作为首个实验；若候选仍需新增认证代理，复杂度升为中 |
| 可安装的独立 Module | 上述实例加 manifest、Hook、Secret、健康检查、升级与备份接入；限定单个所有者 | **中**：复用现有平台，但需维护认证／轮换／恢复生命周期 | 适合在选定运行时后设计；不是把 Compose 文件复制进仓库即可完成 |
| 自动为多个人分配实例 | 每人 Gateway、卷、凭据和入口；可信身份到实例归属；创建、停用、撤权与恢复 | **中到高**：有资源调度、实例路由、身份归属和失败回收；是否需要新控制面须先调查 | 保留为后续选项，不能假定当前 Module manifest 已有 per-user factory |
| 一个共享助手改成强多租户服务 | 单一入口内做每用户记忆、工具凭据、文件、任务、预算与管理员权限隔离，并长期跟上游升级 | **高**：每个读写／执行路径都需要用户边界和恢复处理 | 不推荐先做；独立实例是可行的简单替代 |
| 与现有 Forgejo 编排合为一套 | 桥接个人聊天、Forgejo issue、两类身份／会话、异步结果与审批恢复 | **高**：跨系统状态和故障恢复，且当前编排自身未完成 | 本轮不建议；以后有明确“从聊天发起编程任务”场景再比较单向调用 |

按照仓库的设计确认规则，高复杂度部分需在实施前说明并取得确认。本轮只做研究，未选定或实施这些方案。

### 7.1 初期数据与授权建议

把助手应用状态留在受管 `DATA_PATH` 范围，保留原生目录结构；用户文件读取按实际授权范围开放。长期记忆、历史、技能、渠道凭据、模型凭据和浏览器登录状态都属于恢复与隐私范围，不能只备份聊天文本。

个人数据授权必须在工具端核验，不能相信模型传来的 `user_id`、邮箱或路径。IM 账号需通过已登录用户的一次性验证绑定，之后以平台稳定 sender ID 查归属；不要只用可改的 username／显示名。单人实验可以显式配置所有者白名单，不为此先建设一套门户绑定服务。

普通用户助手默认不接 ANAS 管理 API。未来若需要查 NAS 状态，先提供具体只读操作；升级、删除、备份恢复或拿后台密码等权限须按真实场景单独设计，不把通用 shell、管理员 token 或整个用户目录视作“接入便利”。

### 7.2 组件取舍

- 保留候选自带记忆／SQLite，暂不新增共享向量库、Redis 或消息队列；只有已选择的场景证明需要再评估。
- 先独立模型 API key；平台支持的账单／额度控制在 Provider 侧另核实，运行时统计不等于硬预算。不要复用 ANAS 管理员的交互订阅缓存。
- MCP 优先使用可审查、固定版本的单用途工具；stdio MCP 子进程与 shell 的运行权限也要计入边界。
- Apprise 是通知投递候选，不是收取用户消息并执行工具的 Agent Gateway；不因都连接 IM 就合并进助手运行时。
- 首试不引入宿主 Docker socket。确需内层沙箱或多实例执行时，单独比较候选 backend 与 ANAS compute 的适配成本。

## 8. 建议验证的场景与决策点

以下是**候选实验问题，不是新增的正式需求矩阵或已确认验收范围**；选定产品和范围后再形成配对要求与计划。

| 场景 | 要观察的结果 |
| --- | --- |
| 基础对话与中文使用 | 同一模型、相同提示和工具集下，比较中文指令完成率、澄清和失败反馈，不比较不同模型造成的差异 |
| 跨会话记忆 | 保存偏好后重启／新会话仍能用；纠正与删除后不继续沿用错误记忆；另一个独立实例查不到 |
| 只读 NAS 文档 | 仅查询明确授权的测试目录／应用数据；越界路径、符号链接和文档中的恶意工具指令不能扩大权限 |
| 定时摘要 | Asia/Singapore 时区、重启后调度、断网恢复和停止任务；分别观察是否重复运行与重复投递 |
| IAM 与直接绕过 | Hermes 的 public PKCE／所有者限定，或 OpenClaw 的可信代理路径；直接 HTTP、WebSocket、伪造头、错误 Origin 都需覆盖 |
| 两人独立使用 | A/B 采用真正独立 Gateway／卷／key，验证记忆、文件、凭据、工具和后台均不交叉；不只观察聊天列表 |
| 撤权与停止 | 禁用账号／取消绑定后，既有 Web 会话、IM 消息、正在执行的任务和定时任务分别如何处理 |
| 凭据轮换 | 模型 key、IM token 和工具 token 轮换后，不继续用旧持久配置；日志、模型上下文、普通导出不暴露密钥 |
| 数据备份恢复 | 停止写入／一致快照后恢复认证、记忆、计划和文件归属；不因恢复重发已完成的外部动作 |
| 工具故障 | MCP 不可达、模型超时、浏览器卡住、取消和进程重启时，任务状态与副作用不被误报 |
| 资源和费用 | 固定模型下分别测空闲、并发会话、浏览器、MCP 和索引；记录峰值 RSS、CPU、磁盘与真实 API usage |
| 升级回退 | 固定 release + digest，检查状态迁移及旧镜像能否读；破坏性迁移不以直接回退镜像代替数据恢复 |

不要把“发出测试消息成功”作为全部接入完成。若开始实验，推荐先选 **OpenClaw 的一个独立实例**，以相同模型和任务对照 Hermes；只有资源／定制成本成为实际问题时再展开 nanobot。首个入口可选 Web 或一种 IM，暂不同时引入多渠道、邮件正式链路和管理 API。

## 9. 动态快照与证据基线

### 9.1 仓库与发行

2026-11-03 采集；日期转换为 Asia/Singapore。Star 只表示快照规模，不作为质量分数。全部七个仓库在查询时均未归档。

| 仓库 | Stars | 创建日期 | 最近 push | GitHub latest Release / 发布日 | 本轮源码提交 |
| --- | ---: | --- | --- | --- | --- |
| [openclaw](https://github.com/openclaw/openclaw) | 393,730 | 2025-11-24 | 2026-11-03 | [v2026.10.9](https://github.com/openclaw/openclaw/releases/tag/v2026.10.9) / 2026-10-29 | `82ed358b3548` |
| [hermes-agent](https://github.com/NousResearch/hermes-agent) | 259,739 | 2025-07-23 | 2026-11-03 | [v0.22.6](https://github.com/NousResearch/hermes-agent/releases/tag/v0.22.6) / 2026-11-03 | `f0d94882e89a` |
| [nanobot](https://github.com/HKUDS/nanobot) | 49,765 | 2026-02-01 | 2026-11-02 | [v0.4.0](https://github.com/HKUDS/nanobot/releases/tag/v0.4.0) / 2026-10-28 | `384b7638307e` |
| [nanoclaw](https://github.com/nanocoai/nanoclaw) | 31,073 | 2026-01-31 | 2026-11-02 | [v2026.10.0](https://github.com/nanocoai/nanoclaw/releases/tag/v2026.10.0) / 2026-10-09 | `acc2b1c8f52a` |
| [zeroclaw](https://github.com/zeroclaw-labs/zeroclaw) | 33,098 | 2026-02-13 | 2026-11-02 | [v0.8.7](https://github.com/zeroclaw-labs/zeroclaw/releases/tag/v0.8.7) / 2026-10-28 | `9dbb57231f48` |
| [picoclaw](https://github.com/sipeed/picoclaw) | 30,083 | 2026-02-04 | 2026-10-31 | [v0.3.1](https://github.com/sipeed/picoclaw/releases/tag/v0.3.1) / 2026-07-03 | `bbf6893ca7af` |
| [khoj](https://github.com/khoj-ai/khoj) | 37,946 | 2021-08-16 | 2026-08-02 | [2.0.0-beta.28](https://github.com/khoj-ai/khoj/releases/tag/2.0.0-beta.28) / 2026-03-26 | `ae229ca894c0` |

“GitHub latest”是 API 选择的非 prerelease 发布，**不是语义版本排序或生产成熟度保证**。例如 Khoj 的 tag 含 `beta`，即使 API 的 prerelease 字段为 false 也仍按 Beta 看待；OpenClaw 同时有主发布和 extended-stable 分支，不以 tag 大小推定更新通道。

上游功能分析主要绑定下表源码提交，并不声称这些提交的全部功能都已经包含在 latest 镜像。补读确认：Hermes `v0.22.6` 的后台认证文档、nanobot `v0.4.0` 的部署文档与本轮对应提交文件相同；OpenClaw `v2026.10.9` 也已有 MCP 文档，但与 main 文件不同，实际 Module 仍须锁定所选 release 的配置和镜像。

| 项目 | 完整源码基线 |
| --- | --- |
| openclaw | [`82ed358b3548df1fdf46ee47453834318a1e6959`](https://github.com/openclaw/openclaw/tree/82ed358b3548df1fdf46ee47453834318a1e6959) |
| hermes-agent | [`f0d94882e89ab8d4098b5bb2f166adfb9ee0a0ab`](https://github.com/NousResearch/hermes-agent/tree/f0d94882e89ab8d4098b5bb2f166adfb9ee0a0ab) |
| nanobot | [`384b7638307e5c9279286df78ace5759311ea603`](https://github.com/HKUDS/nanobot/tree/384b7638307e5c9279286df78ace5759311ea603) |
| nanoclaw | [`acc2b1c8f52a954368cfaf04b61c32f9a1efc280`](https://github.com/nanocoai/nanoclaw/tree/acc2b1c8f52a954368cfaf04b61c32f9a1efc280) |
| zeroclaw | [`9dbb57231f48e26fee56243de4f7845924ce4f04`](https://github.com/zeroclaw-labs/zeroclaw/tree/9dbb57231f48e26fee56243de4f7845924ce4f04) |
| picoclaw | [`bbf6893ca7afad27f1d00a0f5a45982a549c6ed6`](https://github.com/sipeed/picoclaw/tree/bbf6893ca7afad27f1d00a0f5a45982a549c6ed6) |
| khoj | [`ae229ca894c0b80ad84664afcfdde523b5e87057`](https://github.com/khoj-ai/khoj/tree/ae229ca894c0b80ad84664afcfdde523b5e87057) |

元数据入口是每仓库的 `https://api.github.com/repos/<owner>/<repo>`，发行入口是同路径的 `/releases/latest`。Star、创建、push、归档和 tag 均来自这些同日 API 查询；许可另读文件核验。

### 9.2 有界的活动抽样

近 90 日窗口从 2026-08-05 00:00 SGT 起；近 365 日从 2025-11-03 00:00 SGT 起。默认分支 commits 查询最多取 100 条，releases 最多取 100 条；达到样本上限只报告下界。发布数含预发布，不是稳定发布数。OpenClaw 大响应读取失败后缩小为 20 条提交、10 条发布。

| 项目 | 近 90 日默认分支提交数 | 近 90 / 365 日发布条目数 |
| --- | ---: | --- |
| OpenClaw | ≥20（缩小样本） | ≥10 / ≥10（最近 10 条发布） |
| hermes-agent | ≥100 | 21 / 45 |
| nanobot | ≥100 | 2 / 21 |
| nanoclaw | ≥100 | 8 / 13 |
| zeroclaw | ≥100 | ≥3 / ≥100 |
| picoclaw | 1 | 0 / 16 |
| khoj | 0 | ≥0 / ≥12 |

push 包括其他分支和 tag 活动，不等于默认分支有效提交；PicoClaw 的近 90 日默认分支只有 1 条提交，不能从最近 push 日期推定持续高速维护。Khoj 的 0 条也不足以宣称停止项目。抽样未逐条排除自动更新，未完整核验 issue/PR 响应时长、实际维护者人数或生产案例，因此不授予“成熟高可靠”的评级。

### 9.3 本地工作树与验证边界

关键文件读取时的 SHA-256：

| 文件 | SHA-256 |
| --- | --- |
| `modules/ai_agent/orchestrator/main.go` | `2e580c5ad5af7d21ad2143f399b9c2ad7e701358540b291bd1b2a1a31bf2757a` |
| `modules/ai_agent/module.yml` | `ee192308d0f6c520a7cca10a2f8621c713d4a1557bb36ded62dd032d7efafded` |
| `modules/casdoor/hook/iam.go` | `2acf1bde83e3ae858d10abd304c166b2f2afa3eda8201bc06a935cf8cb29859c` |
| `modules/llng/hook/iam.go` | `871906c3910c87bb992b73a41771fb889cd6d9fa487f7da9ece71f4dd245a081` |
| `internal/api/httpapi/service_routes.go` | `b6676066ec8daa562eaa531d28d8332a447409d40aa29ac21e3784fbe45999f1` |
| `contracts/mail_access/README.md` | `2800fac90a89f8b503a60205cd2a175aa2a0afedaf5f7717ea033e94ca3a803e` |

原始公开仓库快照暂存于本机 `/tmp/anas-personal-ai-agent-research-2026-11-03-snapshot.json`，临时文件不是共享耐久归档；本文的上游提交永久链接、版本、指标摘要和本地指纹才是可随仓库保留的复核线索。

本轮只增加研究文档及中英文索引／侧边栏，不改业务代码、不调整现有需求或里程碑、不执行部署。文档构建结果随交付说明报告；构建通过也不代表候选已在 ANAS 上验收。

## 10. 后续选择

建议下一轮只确认“先验证哪个候选、单人还是独立多人、Web 还是哪一种 IM”这三个范围。默认建议是 **OpenClaw、单人独立实例、一个入口、只读测试数据**，并把 Hermes 放入同场景对照；若要求一开始就有原生 OIDC，则优先核验 Hermes public PKCE 及所有者准入，不以全目录可登录替代权限设计。

确认后再编写对应要求与计划并实施实验；本轮没有新增实现承诺，也没有把高复杂度的多用户控制面或 Forgejo 桥接定为实施方案。

