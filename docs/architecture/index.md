# ANAS 功能设计

本目录包含当前架构说明、设计决策和明确标注的演进方案。实现状态以代码、Module manifest
和 `docs/reference/contracts/` 为准；外部调研放在 `docs/research/`，需求、实施计划和时间点评审
是开发过程工件，放在仓库根的 `dev-docs/`，不在本站发布。

| 文档 | 类型 | 范围 |
| --- | --- | --- |
| [userdata 统一文件接入层](userdata-file-access.md) | 个人准备/SMB/运行投影候选，隔离内核子集通过 | 公共 Contract、Samba 个人目录、真实身份/mount/跨 UID 应用准备；完整组合、共享与撤权恢复待验收，基本文件接入不强依赖 hostd |
| [Gopeed 用户独立实例接入](gopeed-integration.md) | Hook 已消费统一文件声明，完整宿主门禁适配待完成 | 复用 anasd/Compose 与统一文件层；真实 Samba UID、个人/公共 Downloads、跨 UID 状态/IPC 和独立资源能力，旧候选不计新接法验收 |
| [每用户实例框架](user-instances.md) | 提案，未实现 | 无多用户隔离的应用每人一个容器：共享网关、应用组授权、首次访问开通、运行策略、控制台与接入规则；从 Gopeed 抽取，Hermes Agent 为第二个消费者 |
| [用户私有文件区](user-private-files.md) | 独立区域方向已确认，内部候选 | 保留原独立区候选；合适 Module 已确认优先 Samba Home/Share，Gopeed 未发布不做旧候选迁移 |
| [Samba FS 用户文件接入规范](/developer/samba-fs-file-access) | 规则已确认，接线待实施 | 个人/公共用途目录、四种共享配置、UID/用户组和 ACL、适用 Module；Home/Share 优先、公共写入者共同编辑/覆盖/删除、首期基础权限已确认，个人运行候选不代表整体发布 |
| [门户会话与临时操作反馈](portal-session-feedback.md) | 已确认，实施与隔离验收中 | 登录入口衔接、退出回匿名首页、按应用名称显示本次操作状态；不依赖用户通知系统 |
| [用户通知与门户公告](portal-notifications.md) | 重新设计的提案；首版复用门户后端方向已确认 | 个人/群组收件、门户用户及公开公告、Module 适配器、渠道选型和目的地绑定；退出反馈已移出 |
| [Core 实现标准](core-implementation-standard.md) | 强制架构标准 | Core/Module 参数所有权、禁止特判和通用扩展路径 |
| [记账工具基础设计](https://github.com/anas-project/ANAS/blob/master/modules/bookkeeping/docs/architecture/bookkeeping.md) | M1 已确认，内部候选；独立 PG／Dex HTTP 已验证，ANAS 待接线 | Go 单应用、PostgreSQL、个人账本与证据模型、OIDC 和邮件接入缺口；后续阶段仍待细化 |
| [记账原件保存与上传](https://github.com/anas-project/ANAS/blob/master/modules/bookkeeping/docs/architecture/material-ingestion.md) | M2 原件上传子集已验证 | PostgreSQL 原件、XLSX／PDF／JPEG／PNG、可配置限额与引用删除保护；邮件接入依赖仍保留 |
| [固定 DMS 的应用只读与撤销验证](mail-access-dms-readonly.md) | M0历史原型，正式Webhook接口已另行交付 | 真实 TLS／IMAP 拒写、逐委托断开连接及正常读写对照 |
| [Mail Access 登记与订阅授权](mail-access-delegation.md) | 2026-11-04已实现并验收 | Module 配置跳转、同一人员绑定、用户在 mail 确认范围及长期订阅撤销 |
| [Mail Webhook 与 Module 接入规范](mail-access-webhooks.md) | 2026-11-04已实现并验收的接入规范 | 正式字段、通知／正文、稳定ID、持久幂等、订阅分页、历史交接与受控取件 |
| [Module、Contract 与 Resource](module-contract-resource-design.md) | 当前模型 | 独立发布单元、跨模块协议、持久资源及 Provider operation |
| [Mail Access Webhook API](mail-access-contract.md) | 用户已确认职责拆分，实施未完成 | 现有 mail 内的登记／订阅／交付／恢复；应用 IMAP 与通用整箱读取独立延后 |
| [relational_database 扩展生命周期](relational-database-extension-lifecycle.md) | 当前代码模型；最新 master 主机扩展、失败/中断与全工作区恢复复验通过 | 最小扩展名称声明、PG 固定版本管理、共享实例升级与 ANAS 恢复 |
| [Immich Module](immich-module-design.md) | developing；服务器与网页基线通过，移动端待验收 | 空库纯 OIDC 与 anchor 绑定、共享 PG、专属队列、媒体与 ANAS 备份 |
| [Module 专属命令能力设计](module-command-capability-design.md) | 当前模型与明确标注的演进方案 | 命令发现、类型化参数、CLI/anasd 共享调用与执行边界 |
| [管理员账号系统](admin-account-system.md) | 当前模型与路线图 | 目录管理员、应用角色、本地账号、Secret 与 CLI 生命周期 |
| [anasd 服务 API](service-api.md) | 当前实现；自动测试与实机部署边界分别记录 | 服务令牌、宿主授权、自动交付与门户后台凭据复制 |
| [Samba AD 用户、组命名与权限规划](samba-ad-user-planning.md) | 当前目录与权限规范 | 目录结构、部门/角色/应用/资源组命名、账号分类与权限矩阵 |
| [Samba AD identity anchor](samba-identity-anchor.md) | 当前实现与迁移规范 | 永久身份锚点、PEN OID、schema/ACL 契约与 legacy 单 DC 迁移 |
| [IAM 能力](iam-capability-design.md) | 当前模型 | IAM provider、OIDC/SAML 协议选择、绑定与双向登出注册 |
| [IAM 退出与撤权契约](iam-logout-revocation.md) | 规范已确认 | 普通退出与目录策略撤权的 Logout Token 格式、协商字段及 Provider/Consumer 义务；所有 IAM 与应用必须遵守 |
| [应用目录协议](app-catalog-design.md) | 部分实施；第二阶段提案 | LLNG 为唯一 IAM（已移除 Authentik、Casdoor 与 Authelia）；多语言元数据（内置中英文必备、名称与简介八种语言齐全，八种语言键）与两级分组，第二阶段独立网站，账号首版已确认，另见用户门户设计 |
| [独立用户门户](user-portal-design.md) | 已实现；审查修复待 finance 复验 | 单服务门户、原生 OIDC/API、LDAPS 受限写入和持久审计；固定制品与本轮审查结果见配套计划 |
| [门户用户管理、邮箱归属与域级管理](portal-account-mail-administration.md) | 门户管理已实施；邮件 PoC 已验证，M1 数据基础实施中 | 邮箱字段权威、多地址共箱、用户/管理员资料与分组、自身保护、逐次域操作验证和界面修复 |
| [动态 DNS 能力](dynamic-dns-capability-design.md) | 当前模型 | DDNS 实现选择、凭据和 Web 认证 |
| [Object Storage 能力](object-storage-capability-design.md) | 已实施设计 | `object_storage/s3` 自动绑定、统一配置投影与 Secret 边界 |
| [Forgejo Module](forgejo-module-design.md) | 当前设计决策与 Runner 提案 | OIDC-only 身份边界、Actions 授权、Incus 单作业 VM Runner 与安全开关 |
| [Module 资源运行方式](module-resource-profiles.md) | 下一版本提案，尚未实施 | 全 Module 资源声明、内存预算、只读推荐与显式 plan/apply；不作为本版 Immich 接入依赖 |
| [Incus 宿主供给与镜像烘焙](incus-host-provisioning.md) | 提案，基础与发布编排本机回归通过，宿主待验收 | 宿主供给、入站与镜像烘焙；专用控制 bridge、租约 ACL 入站两档、Traefik HTTP 发布与 Docker 式端口绑定、结构化镜像声明与显式 build-once；生产接线和真实烘焙待完成 |
| [远端备份、异地容灾与分布式部署](remote-backup-and-dr.md) | 研讨中 | 备份目的地远端化、拉模型与勒索抵抗、secrets 边界、容灾接管与分布式的范围划分 |
| [日志与可观测性](observability-and-logs.md) | 研讨中 | 事件日志、审计日志、容器日志与 CLI 输出的关系、保留期、脱敏与关联标识 |
| [统一动作 ABI](action-abi.md) | 内部实现中，未验收、未接入生产入口 | job 模型、事件重放、断连不中止、取消语义与大块数据的处置；Module Command 与宿主特权动作共用 |
| [宿主特权动作通道](host-action-channel.md) | 2026-09-30 身份链简化：对端只认 root，调用记录取代 broker 与 systemd 退出观察；共享队列及计划/确认/执行已编码，新实现实机待验收 | 同版本安装器、CLI/Web、调用记录与共享终态；保留 root-only TLS，原生与实机验收待完成 |
| [AI Agent 编排](ai-agent-orchestration-design.md) | 已迁移至 `modules/ai_agent/`；目标 Forgejo 17.0.1 | CLI + 账号实例，每 Agent 一个容器、同 Agent 多项目并发；单一 Samba AD 使用组，保留仓库访问与任务批准；控制面发布 PR/条件直推、验证与 DATA_PATH 恢复待实施，自主圆桌二期 |
| [凭据轮换](credential-rotation.md) | 目标方案与实施基线 | deployment 驱动的凭据协调、轮换和回滚 |
| [运行时与发布状态](runtime-release-state-design.md) | 已实施设计记录 | deployment 制品、锁和持久状态 |
| [配置状态生命周期](config-state-lifecycle.md) | 审计与路线图 | desired、applied、observed state 的边界 |
| [管理控制台界面改版](console-redesign.md) | 部分实施：外壳、主题与八种语言已实现，设置页与页面重做待做 | 分组导航、三档主题、八种语言、任务抽屉与危险操作分级；Module 设置页按参数形态、来源、影响与重要程度设计 |
| [CLI 配置生命周期](config-cli-lifecycle.md) | 当前模型与提案 | 当前变更门禁和未来专用执行器 |
| [AI Design Guide](ai-design.md) | 当前开发入口 | 仓库结构与 Module 开发规则 |

设计文档出现“建议”“未来”或“提案”时，不应当成可执行命令。用户操作以使用指南和参考契约为准。

跨分类入口：[研究与选型](/research/) · [开发过程工件](https://github.com/anas-project/ANAS/tree/master/dev-docs)

[应用图标与可导入主题](application-themes.md)记录原始/简约素材、数据主题包、账号选择与全站默认边界；当前实现及主机验收进度见配套计划。
