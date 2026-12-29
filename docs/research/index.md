# 研究与选型资料

本目录只存放外部事实调研、候选比较和技术选型。需求、架构设计、实施计划、时间点评审、操作手册和开发规范分别进入各自目录。

研究文档使用稳定的主题文件名，不把创建时间或更新时间写入文件名。每篇文档在 frontmatter 中声明 `created`、`updated`，依赖动态上游事实时再声明 `evidence_as_of`；后续更新原文件并同步这些字段。

## 应用与产品选型

比较候选应用、基础设施产品或服务实现，回答“采用什么”。

| 文档 | 范围 | 创建 | 证据截至 |
| --- | --- | --- | --- |
| [ANAS 邮件 Module 的免费和低成本托管](./mail-low-cost-hosting.md) | 比较 Cloudflare、Resend、Oracle Cloud、AWS SES/Lambda、Google Cloud 和托管邮箱，涵盖整套迁移、收件暂存及发件出口 | 2026-12-13 | 2026-12-13 |
| [agentes.chat 功能与 ANAS 接入](./agentes-chat-integration.md) | Claude Code、Codex、Antigravity 与 API/MCP；完整源码确认未接通 OIDC/LDAP，评估 OIDC 改造与 IAM 转接 LDAP；未部署 | 2026-11-13 | 2026-11-13 |
| [个人 AI Agent 与 ANAS 接入](./personal-ai-agent-anas-integration.md) | OpenClaw、Hermes、nanobot 等七项比较；单人实例、多用户隔离、OIDC/MCP、持久化及与现有编程编排的边界；未实施 | 2026-11-03 | 2026-11-03 |
| [Web 下载器与 ANAS 用户隔离](./web-downloader-anas-integration.md) | Gopeed 等选型、UI 复用与两用户隔离；六阶段资源/做种及四实例对单实例四 BT 的等预算 ABBA 实测；正式 IAM/Module 未实施 | 2026-11-03 | 2026-11-03 |
| [下载后端替代方案与 aria2 适配](./downloader-backend-alternatives.md) | 2026-11 开源下载项目快照；没有比 Gopeed 更合适的；aria2 做后端缺浏览器取回文件，需过滤 JSON-RPC、服务端注入 token，上游正式版停在 2023 年 | 2026-11-21 | 2026-11-21 |
| [Webmail 界面与 DMS、ANAS 适配](./self-hosted-webmail-ui-research.md) | Roundcube、SOGo、Nextcloud Mail、MailFlow、SnappyMail 等的 UI、活跃度、别名、统一登录、技术栈与恢复边界 | 2026-10-23 | 2026-10-23 |
| [LLNG 上线差距与方案评估](./llng-production-readiness.md) | Samba 事件复用、已确认策略、待确认完整上线范围与资源比较方法 | 2026-10-23 | 2026-10-23 |
| [LLNG 与现有 Casdoor 集成、界面及免密码能力](./llng-casdoor-integration-comparison.md) | 当前 Module 差距、门户兼容、撤权、UI 定制及 Passkey/其他免密码边界 | 2026-10-23 | 2026-10-23 |
| [Cloudflare Email Routing 与同类托管服务](./hosted-email-forwarding-services-research.md) | 云端持久暂存与独立 SMTP；补充 Reddit/Plunk 免费额度、公开注册条件、短信门槛与 +86 核验边界 | 2026-10-22 | 2026-10-26 |
| [邮件服务器与 ANAS 适配](./mail-server-anas-integration-research.md) | 单主邮箱、多个人别名共箱、自助别名、AD/OIDC、管理接口及部署/恢复契合度；仅文档与源码研究 | 2026-10-16 | 2026-10-16 |
| [Incus 网络可视化开源项目](./incus-network-visualization-research.md) | 类 AWS VPC 控制台的 Incus 网络可视化候选、概念对应与控制台视图建议 | 2026-09-28 | 2026-09-28 |
| [Mastodon 相关开源自部署服务](./mastodon-related-self-hosted-services-research.md) | Mastodon、兼容联邦微博与相邻 ActivityPub 服务选型 | 2026-08-21 | 2026-08-21 |
| [开源自部署 IAM 与 ANAS 适配](./self-hosted-open-source-iam-research.md) | 第三方身份、Passkey、密码写回、应用门户和 Provider 选型 | 2026-08-20 | 2026-08-20 |
| [Authelia 作为 IAM Module](./authelia-iam-feasibility.md) | 按准入要求逐项核对；仅 OIDC，登录与锚点主体可满足，上游 4.40 PR 补用户登出通知，目录撤权仍缺，未达发布 | 2026-12-04 | 2026-12-04 |
| [BIND 9 开源 Web 管理工具](./bind9-open-source-web-management-research.md) | 标准 BIND、BIND9-DLZ 与管理/监控选型 | 2026-08-19 | 2026-08-19 |
| [开源自部署邮件服务](./self-hosted-open-source-mail-services-research.md) | 完整邮件服务与外部转发能力 | 2026-08-19 | 2026-08-19 |
| [开源自部署邮件转发服务](./self-hosted-open-source-email-forwarding-research.md) | 透明转发与隐私别名服务 | 2026-08-19 | 2026-08-19 |
| [开源自部署 S3 兼容存储](./self-hosted-open-source-s3-compatible-storage-research.md) | 对象存储和文件网关选型 | 2026-08-15 | 2026-08-15 |
| [开源自部署 Git 服务](./self-hosted-open-source-git-services-research.md) | Git 协作平台与 Module 选型 | 2026-08-15 | 2026-08-15 |
| [Super Productivity 与同类项目](./super-productivity-alternatives-research.md) | 个人任务、时间规划和工时工具 | 2026-08-15 | 2026-08-15 |
| [开源自部署笔记应用](./self-hosted-open-source-notes-research.md) | 笔记和个人知识管理选型 | 2026-08-13 | 2026-08-13 |
| [开源自部署 Kanban 应用](./self-hosted-open-source-kanban-research.md) | Kanban 与相邻项目选型 | 2026-08-10 | 2026-08-13 |

## 功能与集成可行性

围绕特定能力、协议或系统组合验证实现路径与边界，回答“能否实现以及如何衔接”。

| 文档 | 范围 | 创建 | 证据截至 |
| --- | --- | --- | --- |
| [Jellyfin 接入 ANAS](./jellyfin-integration.md) | 已选仅 OIDC 与独立用户私有文件区；Quick Connect、身份与撤权缺口、私人库自动化待定、GPU 与恢复边界；未实施 | 2026-11-02 | 2026-11-02 |
| [门户接入 Apprise 与每用户 IM 绑定](./portal-apprise-integration.md) | 无状态网关、个人绑定与群机器人区别、Telegram 共用 Bot 验证、凭据与可靠性边界；研究建议，未实施 | 2026-11-02 | 2026-11-02 |
| [邮箱应用 Webhook 与主动读取](./mail-access-webhooks.md) | 长期关联与独立 Webhook；正文直推、附件、地址／别名筛选及恢复成本比较 | 2026-11-01 | 2026-11-01 |
| [通知项目、Casdoor 免密与 Module 接入](./portal-notifications-feasibility.md) | Apprise/Shoutrrr/Novu 等选型、Casdoor 固定版本免密缺口、临时反馈独立、Nextcloud 34 与 Immich 3.2.4 通知接入；研究提案，未实施 | 2026-10-31 | 2026-11-01 |
| [Intel C226 硬件看门狗与固件升级](./intel-c226-watchdog-firmware.md) | Acer P09 / ME 9.1、IT8732 支持边界、Intel OC 上游驱动与现有内核回移植及实机验收入口 | 2026-10-27 | 2026-10-27 |
| [LLNG 与 Samba AD 原生强制改密](./llng-samba-password-change.md) | 2.23.2 原生改密、Module 两开关接入、持久配置收敛及真实 Vikunja OIDC 回跳 | 2026-10-22 | 2026-10-23 |
| [邮件托管接入、个人别名与 Module 读取](./mail-routing-alias-and-module-access.md) | 收敛为 Worker/R2 与自管云持久中转；配置 Tutorial、双确认/去重与 60 秒拉取；已开始隔离验证，正式 Module 未实现 | 2026-10-23 | 2026-10-24 |
| [邮件管理中间层与门户集成](./mail-management-layer-feasibility.md) | Go 统一认证与 Web 管理，主箱别名/独立附加箱并存；Roundcube 登录交接、DMS 单箱凭据及发件授权 | 2026-10-23 | 2026-10-24 |
| [AI Agent 集中账号与 CLIProxyAPI](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/docs/research/central-accounts-and-cliproxyapi.md) | 管理员账号配置、项目隔离、订阅使用范围、原生/代理风险与持久化归属；代理未选定 | 2026-10-14 | 2026-10-14 |
| [Docker 与 Podman 双环境兼容性](./docker-podman-compatibility.md) | Compose/API 复用、rootful 范围、引擎身份与网络阻碍及 PoC 边界 | 2026-10-03 | 2026-10-03 |
| [Casdoor 应用目录与权限过滤](./casdoor-app-catalog.md) | 固定源码 12 场景实验、默认允许/管理员绕过、元数据与页面缺口 | 2026-10-03 | 2026-10-03 |
| [用户门户的身份与目录能力](./user-portal-identity-capabilities.md) | Casdoor 当前本人权限、原生配置再认证与联合登出，Samba 改密/最小 ACL/稳定成员操作；门户未实现 | 2026-10-12 | 2026-10-12 |
| [Casdoor 上游升级与补丁缩减](./casdoor-upstream-patch-reduction.md) | 14 个补丁对 v4.34.0/v4.29.0 的覆盖与试打；v4.30 起企业许可证阻碍分发；撤权补丁无法由标准协议替代；未构建未实测 | 2026-12-05 | 2026-12-05 |
| [Casdoor 目录主体标识符可行性](./casdoor-directory-subject.md) | 固定源码配置边界、统一锚点候选补丁与尚未完成的 Consumer/E2E 条件 | 2026-10-03 | 2026-10-03 |
| [LLNG Passkey/WebAuthn 与 Samba 共享边界](./llng-passkey-webauthn-samba-sharing.md) | LLNG 分阶段启用、凭据存储与多 IAM 共享边界 | 2026-08-21 | 2026-08-21 |
| [Immich 接入可行性](./immich-module-integration.md) | 前稿上游证据、本地复用基础；专属 Redis、OIDC-only 与下一版本通用资源方案的决策边界 | 2026-10-02 | 2026-10-01（沿用前稿；本次仅更新本地设计） |
| [IAM 登出与应用会话同步](./iam-logout-application-session-sync.md) | OIDC/SAML 全局登出与应用会话撤销 | 2026-08-20 | 2026-08-20 |
| [Super Productivity 与 Nextcloud 零配置同步](./super-productivity-nextcloud-sso-sync-research.md) | OIDC/SAML、Login Flow v2 与 BFF 方案 | 2026-08-20 | 2026-08-20 |
| [Nextcloud 搜索方案](./nextcloud-search-solution-research.md) | 全文、SQL、语义搜索和 Elasticsearch 实施门槛 | 2026-08-20 | 2026-08-20 |
| [看板应用接入 AI Agent](./kanban-ai-agent-integration-research.md)（正文已迁至 `modules/ai_agent/`） | 看板事件、编排服务与 Coding Agent 集成 | 2026-08-15 | 2026-09-10 |

## 维护约定

- 新文档先按研究问题分类：候选比较归入“应用与产品选型”，单项能力、协议或跨系统路径归入“功能与集成可行性”。
- 架构方案进入 `docs/architecture/`，时间点审计进入仓库根的 `dev-docs/reviews/`，不在研究索引重复收录。
- 文件名只表达稳定主题；创建、更新和证据截点只写在文档 frontmatter 中。
- `created` 只在首次创建时写入，后续不得改成最后修改日期。
- `updated` 在结论、比较范围或重要事实发生实质变化时更新；只修正排版或链接时可以不变。
- `evidence_as_of` 表示动态外部事实的最后核验日期，不等于 `updated`。
- Star、最新提交和版本不是质量分数，只作为社区规模和活跃度信号。
- 优先引用项目官网、官方文档、许可证和仓库；聚合站只用于发现候选。
- “开源”默认采用 OSI/FSF 通常语义。Fair-code、Business Source License 等源码可见项目单列，不混入严格开源推荐。
- 新选型文档必须说明与 ANAS 的 Module、IAM、数据库、Traefik、备份和升级契约如何衔接。
- 新主题按[应用研究文档规范](/developer/research-document-standard)定义范围、证据和交付物。

- [Forgejo API 与 AI Agent 编排兼容性](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/docs/research/forgejo-api-compatibility.md)：现为 17.0.1 设计基线，含 16.0.5 与 15.0.7 比较；覆盖管理员 token、hook 分页、标签、模板与 OIDC 组映射，未升级部署或完成新版实机验收。
- [AI Agent 数据保存到 DATA_PATH 的方案比较](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/docs/research/data-path-storage-options.md)：同宿主受管池与直接挂载的区别、历史跨机比较；10-13 已选同宿主池，持久目录及备份流程见[设计](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/docs/architecture/persistence-and-recovery.md)。
