# 实施计划

本目录记录已明确目标的落地顺序、里程碑、迁移和剩余工作。计划不是当前操作指南；完成后应把稳定结论沉淀到需求、架构、开发或运维文档，并移入 `archived/`。

> [!IMPORTANT]
> 「状态」列由 `npm run docs:plan-status` 从每份计划 frontmatter 的 `status` 字段生成，
> 取值为 `proposed` / `implementing` / `partial` / `done`。文档 CI 跑 `--check`，手改会被拦下。
> 「文档」和「范围」两列仍然人写——新增计划时要手工补一行，生成器只填状态，
> 但它会在缺行或条目指向不存在的文件时报错。

| 文档 | 范围 | 状态 |
| --- | --- | --- |
| [ANAS Web 前端改版](web-ui-redesign.md) | Stitch 画板交接、四入口试点、门户与邮件、控制台、配套应用、移动端和深色模式 | 实施中 |
| [userdata 统一文件接入](userdata-file-access.md) | 原生Samba/Provider、真实AD/Winbind与LLNG/官方UI移组停用子集通过；完整发布、公共用途及目录恢复待完成 | 实施中 |
| [应用图标与可导入主题](application-themes.md) | [主题指南](../../docs/guide/application-themes.md)、[机制](../../docs/architecture/application-themes.md)、finance主题29项及IAM外观41项验收 | 实施中 |
| [发布状态与依赖验证](release-validation.md) | 既有发布分支的状态筛选、依赖审查门禁及本轮线上验证 | 实施中 |
| [邮件 Module 与目录集成](mail-integration.md) | 六阶段正式实现、地址占用、统一认证、目录撤权、云端持久收件、配置 Tutorial 与恢复；原型子集已验证，M1/M2 内部基础及 M3 AD 资源/占用、主址、门户建号检测及邮件附加箱/别名候选实施中；正式引导、投影与建号冲突移交待完成 | 实施中 |
| [应用目录](app-catalog.md) | 无旧协议兼容的新目录、用户与管理两级分组、中英文、共享资产、LLNG 原生适配、Authentik 移除、第二阶段独立门户，账号首版另按门户计划、全 Module 覆盖与外部条目 | 实施中 |
| [应用域与 Samba AD 域分离](domain-separation.md) | 参数契约、DNS 模式、迁移与验收 | 实施中 |
| [Samba 目录事件订阅与实时同步](directory-event-subscription.md) | IAM Provider 与所有 LDAP/LDAPS Module 的订阅接入、可靠消费、全量兜底、准入丧失会话撤销、双接入和 E2E | 实施中 |
| [目录身份键](directory-identity-key.md) | anchor 作为唯一持久身份键、主体标识符切换为 anchor、逐 Module 盘点匹配键与改名复用身份 E2E；验收依据见[要求](../requirements/directory-identity-key.md) | 实施中 |
| [Changelog](changelog.md) | 变更记录文件布局、合并时写入、发布改名与 master 回推；验收依据见[要求](../requirements/changelog.md) | 提案 |
| [Compose 执行边界](compose-execution-boundary.md) | Docker endpoint 绑定、Compose 首因错误保留与补偿结果分层 | 部分实施 |
| [条件 Capability 依赖](conditional-capability-dependency.md) | Manifest 条件字段、解析器、锁与输出，Adminer 作为第一个消费者；验收依据见[要求](../requirements/conditional-capability-dependency.md) | 实施中 |
| [无序 Capability 依赖](weak-capability-dependency.md) | `ordering` 字段、calculate 环境隔离、解除 Adminer 成环阻塞；验收依据见[要求](../requirements/weak-capability-dependency.md) | 实施中 |
| [Module 专属命令能力](module-command-capability.md) | manifest/deployment 冻结、共享执行服务、CLI/anasd 与 Forgejo/Incus 验收 | 实施中 |
| [VersityGW S3 兼容 Module](versitygw-module.md) | S3 Module、Capability/Resource、独立 bucket/凭据、客户端与恢复验收 | 实施中 |
| [凭据轮换覆盖面](credential-rotation.md) | 表述修正、资源凭据声明位与两侧契约、跨类清单、PostgreSQL 认证基线；验收依据见[要求](../requirements/credential-rotation.md) | 实施中 |
| [统一动作 ABI](action-abi.md) | job、事件重放、取消与大块数据边界；取代 Module Command 的 executor 协议 | 实施中 |
| [控制台首次初始化](console-initial-setup.md) | hostd 初始化动作、Owner 接口、Web 向导、安装策略与干净虚拟机验收；验收依据见[要求](../requirements/console-initial-setup.md) | 实施中 |
| [命令行经 anasd 执行](cli-via-anasd.md) | 终端 socket、`anas` 组、命令转发、直接模式与隔离 VM 验收；验收依据见[要求](../requirements/cli-via-anasd.md) | 实施中 |
| [宿主特权动作通道](host-action-channel.md) | 具名特权动作通道、授权审计与二段确认；依赖统一动作 ABI | 实施中 |
| [Incus compute Provider](incus-module.md) | Contract 改形、`incus` Provider Module、Core 支持、共享客户端与 Forgejo 迁移；验收依据见[要求](../requirements/incus-module.md) | 实施中 |
| [Module IAM 双向登出](module-iam-bidirectional-logout.md) | 全部内置 IAM Consumer 的 Provider × 协议 × 登出方向能力与真实会话 E2E | 实施中 |
| [需求 ID 矩阵采用](requirement-id-adoption.md) | 门禁豁免清单、双向登出矩阵与迁移后扫描边界；验收依据见[要求](../requirements/requirement-id-adoption.md) | 实施中 |
| [文档驱动测试自动化](document-driven-test-automation.md) | Agent 生成完整测试、需求/用例/代码溯源、SSH 一键服务器执行与报告 | 实施中 |
| [版本升级 E2E 测试](upgrade-testing.md) | Core、Web 与全部内置 Module 的真实旧版升级、数据往返和发布门禁；验收依据见[要求](../requirements/upgrade-testing.md) | 实施中 |
| [备份与恢复统一执行](backup-execution.md) | 目的地并发安全、统一目的地登记、job 记录与合流、CLI 在线/离线执行、hostd 执行与恢复确认、宿主串行；验收依据见[要求](../requirements/backup-execution.md) | 实施中 |
| [共享应用层迁移](application-layer-migration.md) | 依赖测绘、子进程边界注入化、三个服务实现迁移与断开 `anasd` 对 runner 的链接；验收依据见[要求](../requirements/application-layer-migration.md) | 提案 |
| [运行问题记录](runtime-issues.md) | 记录格式与去重、写入方、CLI 与控制台查看；验收依据见[要求](../requirements/runtime-issues.md) | 实施中 |
| [每用户实例框架](user-instances.md) | 抽取 Gopeed 共享网关、模板冻结与 anasd 开通、运行策略与撤权、控制台、Hermes Agent 接入；验收依据见[要求](../requirements/user-instances.md) | 实施中 |
| [管理控制台界面改版](console-redesign.md) | 外壳与主题、参数展示元数据、设置页、页面重做与八语言验收；验收依据见[要求](../requirements/console-redesign.md) | 实施中 |
| [Module 资源运行方式](module-resource-profiles.md) | 下一版本：复用配置/依赖/plan/apply，分批覆盖全部 Module；本版 Immich 无需等待 | 提案 |
| [workspace 与备份体系](workspace-backup.md) | [备份与恢复指南](../../docs/guide/backup-and-restore.md)、[backup 契约](../../docs/reference/contracts/backup.md) | 实施中 |

## 已归档

全部里程碑完成的计划移到 `archived/`，保留为交付记录。它们不再参与需求覆盖的一致性校验：归属表
记录的是已交付的事实，不是待排的工作。稳定结论在移动前已沉淀到需求、架构或运维文档，下表的「结论
去向」给出那份文档。

| 文档 | 结论去向 | 状态 |
| --- | --- | --- |
| [IAM 登录入口与后台登出](archived/auth-entry-and-signout.md) | [门户会话反馈](../../docs/architecture/portal-session-feedback.md)、[LLNG 技术说明](../../modules/llng/docs/technical.md)；R-001—R-007 由 LLNG 承接并在 nans r19 实测通过 | 已完成（已归档） |
| [Mail Access Webhook API](archived/mail-access.md) | [正式Contract](../../docs/reference/module-contracts/mail_access.md)、[接入规范](../../docs/architecture/mail-access-webhooks.md)、[Module技术说明](../../modules/mail/docs/technical.md)；69项验收与ln耐久证据 | 已完成（已归档） |
| [Gopeed 两用户隔离验证](archived/gopeed-isolation-poc.md) | [Web 下载器研究](../../docs/research/web-downloader-anas-integration.md)、六项 PoC 与 ln 只读 Docker 边界 | 已完成（已归档） |
| [Gopeed 两实例资源实测](archived/gopeed-resource-poc.md) | [Web 下载器研究 §12](../../docs/research/web-downloader-anas-integration.md)、ln 六阶段资源与真实上传、47 个容器基线不变 | 已完成（已归档） |
| [Gopeed 四任务布局对照](archived/gopeed-layout-comparison.md) | [Web 下载器研究 §13](../../docs/research/web-downloader-anas-integration.md)、四实例对单实例四 BT 的等预算 ABBA，48 个原有容器不变 | 已完成（已归档） |
| [ln 硬件看门狗](archived/ln-hardware-watchdog.md) | Intel OC 回移植、systemd 喂狗与停止喂狗复位实测 | 已完成（已归档） |
| [DMS 与 Roundcube 组合验证](archived/mail-webmail-poc.md) | [Go 邮件管理研究](../../docs/research/mail-management-layer-feasibility.md)、finance 固定制品的 20 项 PoC 验收与停机恢复 | 已完成（已归档） |
| [anasd 服务授权与门户后台凭据](archived/service-api.md) | [服务 API](../../docs/architecture/service-api.md)、[Module 接入规范](../../docs/developer/module-development.md#门户后台凭据)、finance 13 项服务与 28 项浏览器验收 | 已完成（已归档） |
| [分组共享清单](archived/identity-group-catalog.md) | [Module开发规范](../../docs/developer/module-development.md#分组介绍与共享清单)、Samba/门户技术文档及finance验收 | 已完成（已归档） |
| [目录主邮箱与门户建号](archived/directory-primary-email.md) | [门户与邮箱设计](../../docs/architecture/portal-account-mail-administration.md)、[Samba技术文档](../../modules/samba_dc/docs/technical.md)；finance R7验收 | 已完成（已归档） |
| [relational_database 扩展生命周期](archived/relational-database-extensions.md) | [扩展生命周期设计](../../docs/architecture/relational-database-extension-lifecycle.md)、Contract/Provider 文档及主机验收记录 | 已完成（已归档） |
| [项目审查整改](archived/project-quality-hardening.md) | Agent 规则、文档一致性、补偿闭环与验证门禁 | 已完成（已归档） |
| [内置 Module 与配置 Inventory](archived/builtin-inventory.md) | [需求矩阵](../requirements/builtin-inventory.md)、[Module 目录](../../docs/reference/modules.md)、[配置参考](../../docs/reference/configuration.md) | 已完成（已归档） |
| [Workspace 临时存储](archived/workspace-temp-storage.md) | [需求及回归判据](../requirements/workspace-temp-storage.md)、[临时目录契约](../../docs/reference/contracts/commands.md#temp)；Source44 与测试机 B DOCX 通过基线保留在归档计划 | 已完成（已归档） |
| [Web API 与管理前端](archived/web-api-admin-console.md) | 管理面首版里程碑与验证记录；验收依据见[要求](../requirements/web-api-admin-console.md) | 已完成（已归档） |
| [Samba 身份锚点 OID 与既有目录迁移](archived/samba-identity-anchor.md) | [需求矩阵](../requirements/samba-identity-anchor.md)、[OID 注册表](../../docs/governance/oid-registry.md)、[迁移 Runbook](../../docs/guide/migrate-identity-anchor-oid.md) | 已完成（已归档） |

## Module 私有计划

单个 Module 私有的实施计划放在该 Module 目录下（[文档写作标准](../../docs/developer/documentation-standard.md) §1 的归属规则），
不进本索引，但同样受 `npm run docs:check-requirements` 覆盖：

- [Gopeed Module](../../modules/gopeed/dev-docs/plans/gopeed-module.md)（实施中；统一文件契约/UID/挂载与跨UID准备见§22—§30，镜像及Core/systemd见§31—§35，真实HTTP/双用户及官方UI见§36—§38，真实AD/Winbind与目录移组停用链最终结果见§40；完整发布、公共共享、硬配额与恢复待验收）
- [Immich Module](../../modules/immich/dev-docs/plans/immich-module.md)（实施中）
- [AI Agent 编排](../../modules/ai_agent/dev-docs/plans/ai-agent.md)（实施中）
- [Forgejo Module](../../modules/forgejo/dev-docs/plans/archived/forgejo-module.md)（已归档；首发amd64已完成，待发布包在ln）
- [Vikunja Module](../../modules/vikunja/dev-docs/plans/archived/vikunja-module.md)（已归档）
- [MeshCentral OIDC-only](../../modules/meshcentral/dev-docs/plans/archived/meshcentral-oidc-only.md)（已归档）
- [Nextcloud 回收站配置测试](../../modules/nextcloud/dev-docs/plans/archived/nextcloud-trashbin.md)（已归档，行为说明见 Nextcloud 技术文档的回收站测试覆盖）
- [记账工具](../../modules/bookkeeping/dev-docs/plans/bookkeeping.md)（实施中；Module 包装与真实 IAM 配置候选通过，内容／分页及完整安装待验收）

计划使用稳定主题文件名。创建日期、更新时间、状态和目标里程碑写在文档内，不因日常更新重命名。

- [内部证书持久保存](../../modules/lego/dev-docs/plans/archived/internal-certificate.md)

- [LLNG 上线](../../modules/llng/dev-docs/plans/llng-production-readiness.md)（实施中）
- [LLNG Samba 强制改密](../../modules/llng/dev-docs/plans/llng-password-change.md)（已完成，待整体发布归档）
