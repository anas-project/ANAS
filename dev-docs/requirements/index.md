# 需求与验收标准

本目录记录系统必须满足的目标、范围、约束和验收标准，只回答“必须做到什么”，不混入候选调研、具体实现步骤或阶段进度。

| 文档 | 范围 | 状态 |
| --- | --- | --- |
| [userdata 统一文件接入](userdata-file-access.md) | 通用文件授权、Samba 身份/用途目录、受限 root 准备、实际挂载/撤权、恢复与 Gopeed 首个消费者 | 0/38 已完成 |
| [Gopeed 四任务布局对照](gopeed-layout-comparison.md) | ln 四实例各一 BT 与单实例四 BT 的同速率/并发/预算资源对照 | 5/5 已完成 |
| [Gopeed 两实例资源实测](gopeed-resource-poc.md) | ln 两实例空闲、HTTP/BT 并发与真实做种的资源归因和既有 Docker 保护 | 5/5 已完成 |
| [Gopeed 两用户隔离验证](gopeed-isolation-poc.md) | 独立实例的 HTTP(S)/BT 下载、任务/文件隔离与远程实验边界 | 6/6 已完成 |
| [IAM 登录入口与后台登出体验](auth-entry-and-signout.md) | 普通目录入口、独立恢复入口、门户跳转、静默退出、语言传递与八语改密提示、AD 强制改密/到期引导 | 7/7 已完成 |
| [Mail Access Webhook API](mail-access.md) | 模块登记、用户订阅、配置跳转、身份绑定、稳定邮件 ID、正文／分页及历史与遗漏恢复 | 69/69 已完成 |
| [ln 硬件看门狗](ln-hardware-watchdog.md) | Intel OC 回移植、systemd 喂狗与停止喂狗复位实测 | 6/6 已完成 |
| [邮件 Module 与目录集成](mail-integration.md) | Go 管理、DMS/Roundcube、AD/IAM、云端持久收件与 Resend/兼容 SMTP 代发、配置 Tutorial、撤权及恢复；M1/M2 内部基础及 M3 目录管理候选已开始，含主箱迁移、系统主址与附加箱/别名；完整功能未验收 | 0/73 已完成 |
| [发布状态与依赖验证](release-validation.md) | release Module筛选、开发依赖提醒与实测基线审查、保留既有发现目录 | 0/2 已完成 |
| [DMS 与 Roundcube 组合验证](mail-webmail-poc.md) | 隔离环境的统一登录、别名收发、AD 通讯录与撤权、恢复及方案比较 | 20/20 已完成 |
| [anasd 服务授权与门户后台凭据](service-api.md) | 服务身份、API/对象范围、自动令牌交付和门户 5 分钟认证复制 | 20/20 已完成 |
| [应用图标与可导入主题](application-themes.md) | 全部内置应用图标、两套内置主题、管理员导入、个人选择与Casdoor全站默认 | 13/16 已完成 |
| [分组共享清单](identity-group-catalog.md) | Module 声明、共享只读清单、Samba 同源建组与门户介绍 | 6/6 已完成 |
| [目录主邮箱与门户建号](directory-primary-email.md) | 系统生成主邮箱、独立邮箱后缀、指定人员 OU、原生创建与已有地址迁移 | 7/7 已完成 |
| [relational_database 扩展生命周期要求](relational-database-extensions.md) | 最小 PostgreSQL 扩展声明、固定版本、权限和就绪、受控升级与 ANAS 恢复 | 19/19 已完成 |
| [项目审查整改要求](project-quality-hardening.md) | 共享 Agent 规则、补偿失败、索引语义与前端门禁 | 6/6 已完成 |
| [应用目录要求](app-catalog.md) | 非 IAM/多入口、用户与管理两级分组、中英文展示、七档图标与共享制品、外部配置、权限过滤、Adminer、Casdoor 优先与独立门户交付 | 0/41 已完成 |
| [新 IAM Provider 准入与实施要求](iam-provider.md) | 目录、OIDC/SAML、身份锚点、安全和 E2E 验收 | 无矩阵（未采用 ID） |
| [Changelog 要求](changelog.md) | Core 与 Module 变更记录的位置、写入时机、发布改名与门禁 | 0/33 已完成 |
| [Compose 执行边界要求](compose-execution-boundary.md) | Docker endpoint 绑定、Compose 子进程失败归因与补偿输出边界 | 2/17 已完成 |
| [内置 Module 与配置 Inventory 要求](builtin-inventory.md) | Module 集合、配置参数、派生统计、文档目录与发布门禁的单一逻辑事实边界 | 18/18 已完成 |
| [条件 Capability 依赖要求](conditional-capability-dependency.md) | 可选服务的 Capability 依赖声明、求值时机、锁与 `plan` 输出边界 | 17/19 已完成 |
| [无序 Capability 依赖要求](weak-capability-dependency.md) | 存在性强制但不参与排序的依赖、calculate 与渲染两阶段边界、守门人成环的解法 | 14/15 已完成 |
| [Samba 目录事件订阅与实时同步要求](directory-event-subscription.md) | IAM Provider 与所有 LDAP/LDAPS Module 的事件订阅、可靠消费、全量兜底、准入丧失会话撤销与 LDAP+OIDC 双接入验收 | 0/14 已完成 |
| [目录身份键要求](directory-identity-key.md) | anchor 是唯一持久身份键,标签只用于登录/搜索/显示;主体标识符取 anchor、Module 与 Provider 两侧义务与缺口声明 | 7/13 已完成 |
| [使用 OIDC/SAML 的 Module 双向登出要求](module-iam-bidirectional-logout.md) | RP/SP 发起登出、IAM 发起登出、通用注册、安全和真实会话 E2E | 2/24 已完成 |
| [控制台首次初始化](console-initial-setup.md) | 无工作区时在 Web 完成环境检查、软件安装、建并登记工作区 | 1/20 已完成 |
| [命令行经 anasd 执行](cli-via-anasd.md) | 终端 socket 与 `anas` 组授权、命令转发（输出、交互、取消）、参数边界、任务记录与直接模式 | 0/22 已完成 |
| [Web API 与管理前端要求](web-api-admin-console.md) | 管理控制台的范围、访问与证书、认证与角色、安全和验收 | 155/155 已完成 |
| [共享应用层迁移要求](application-layer-migration.md) | 把三个共享服务实现迁出 CLI 包、按类型而非运行时开关表达子进程边界 | 0/10 已完成 |
| [LLM Gateway 要求（待讨论）](llm-gateway.md) | 模型凭据集中、虚拟 key、预算执行点、用量归因与审计；问题域已锁定，矩阵待讨论后补 | 无矩阵（未采用 ID） |
| [Module 专属命令能力要求](module-command-capability.md) | Module 命令声明、发现、类型化执行、CLI/anasd 共享服务与权限边界 | 23/34 已完成 |
| [凭据轮换覆盖面与语义要求](credential-rotation.md) | 五类凭据的覆盖面、资源凭据两侧契约、跨类清单与 PostgreSQL 认证基线 | 0/18 已完成 |
| [统一动作 ABI 要求](action-abi.md) | job 模型、事件重放、协作式取消、并发合流与大块数据边界 | 0/9 已完成 |
| [宿主特权动作通道要求](host-action-channel.md) | 具名特权动作、socket 激活、二段确认与动作清单治理 | 0/18 已完成 |
| [Incus compute Provider Module 集成要求](incus-module.md) | `compute` Provider（`incus_container`/`incus_vm` 两档）、多消费者隔离、Secret 注入边界与 Forgejo 迁移 | 136/141 已完成 |
| [VersityGW S3 兼容 Module 集成要求](versitygw-module.md) | `object_storage/s3` Capability、per-Resource bucket/凭据、POSIX backend、安全和验收 | 29/32 已完成 |
| [需求 ID 矩阵采用范围与门禁要求](requirement-id-adoption.md) | 门禁可见性、豁免清单、双向登出矩阵范围与迁移后的扫描边界 | 8/14 已完成 |
| [文档驱动测试生成与远程执行要求](document-driven-test-automation.md) | 需求到用例/完整测试代码、SSH 专用服务器执行、隔离与报告证据 | 14/32 已完成 |
| [Samba 身份锚点 OID 与既有目录迁移要求](samba-identity-anchor.md) | IANA PEN、正式 OID、新目录安装、既有目录迁移与回退安全 | 12/12 已完成 |
| [备份与恢复统一执行要求](backup-execution.md) | CLI 与控制台共用的执行入口、job 记录与目的地登记，工作区/目的地/宿主三层排他与离线恢复路径 | 0/16 已完成 |
| [运行问题记录要求](runtime-issues.md) | 运行中出现的错误的记录格式、去重与解决、写入方，以及 CLI 与控制台查看 | 0/9 已完成 |
| [每用户实例框架要求](user-instances.md) | 无多用户隔离的应用每人一个容器：声明与模板、应用组授权、首次访问开通、运行策略、撤权、两个控制台、接入规则；Gopeed 与 Hermes Agent 为消费者 | 0/44 已完成 |
| [版本升级 E2E 测试要求](upgrade-testing.md) | Core、Web 与全部内置 Module 的真实旧版升级、数据往返和发布门禁 | 13/30 已完成 |
| [Workspace 临时存储要求](workspace-temp-storage.md) | Module 临时目录、切换、清理与恢复；各项验收基线见[归档计划](../plans/archived/workspace-temp-storage.md) | 40/40 已完成 |
| [管理控制台界面改版要求](console-redesign.md) | 主题与暗色、分组导航与 workspace 地址、任务与危险操作交互、Module 参数八语言元数据与设置页、内置应用目录名称与简介八语言、八种界面语言与文档 | 0/68 已完成 |
| [Module 资源运行方式要求](module-resource-profiles.md) | 下一版本：全部 Module 的资源声明、内存预算、显式选择、统一生命周期及容量验收；不阻塞本版 Immich 接入 | 0/34 已完成 |

> [!IMPORTANT]
> **「状态」列是生成的，不要手改。** 它由需求矩阵与配套计划的里程碑状态算出：
> `npm run docs:requirement-status`。文档 CI 跑 `--check`，手改会被拦下。
> 「文档」和「范围」两列仍然人写——新增需求文档时要手工补一行，生成器只填状态，
> 但它会在缺行时报错，不会让一份文档在索引里消失。

新增或修改需求文档前先读[需求编写规范](../../docs/developer/requirement-authoring.md)：它规定需求矩阵怎么产出、
一条需求的判据、验证方式如何选择，以及需求变化时 ID 怎么处理。

## Module 私有需求

单个 Module 私有的需求放在该 Module 目录下（[文档写作标准](../../docs/developer/documentation-standard.md) §1 的归属规则），
不进本索引，但同样受 `npm run docs:check-requirements` 覆盖：

- [Gopeed Module 正式接入要求](../../modules/gopeed/dev-docs/requirements/gopeed-module.md)
- [Immich Module 集成要求](../../modules/immich/dev-docs/requirements/immich-module.md)
- [AI Agent 编排集成要求](../../modules/ai_agent/dev-docs/requirements/ai-agent.md)
- [Forgejo Module 集成要求](../../modules/forgejo/dev-docs/requirements/forgejo-module.md)
- [Vikunja Module 集成要求](../../modules/vikunja/dev-docs/requirements/vikunja-module.md)
- [Casdoor IAM Provider 集成要求](../../modules/casdoor/dev-docs/requirements/casdoor-iam.md)
- [MeshCentral OIDC-only 验收要求](../../modules/meshcentral/dev-docs/requirements/meshcentral-oidc-only.md)
- [Nextcloud 回收站配置验收要求](../../modules/nextcloud/dev-docs/requirements/nextcloud-trashbin.md)
- [记账工具需求草稿（讨论中）](../../modules/bookkeeping/dev-docs/requirements/bookkeeping.md)

需求发生变化时原地更新稳定文件名，并同步 `updated`；实现方案进入 `docs/architecture/`，落地顺序进入 `dev-docs/plans/`。

- [内部证书持久保存要求](../../modules/lego/dev-docs/requirements/internal-certificate.md)

- [LLNG 上线要求](../../modules/llng/dev-docs/requirements/llng-production-readiness.md)
- [LLNG Samba 强制改密要求](../../modules/llng/dev-docs/requirements/llng-password-change.md)
