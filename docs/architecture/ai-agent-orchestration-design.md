# AI Agent 编排设计

> 状态：**已迁移**。正文不再维护在本页。`anas-agent` 将来要拆成独立项目，因此它的设计、调研、
> 需求、计划与评审全部随组件放在 `modules/ai_agent/` 下，拆分时整体带走。更新：2026-10-23。

设计正文见
[AI Agent 编排设计（Forgejo 17.0.1 基线）](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/docs/architecture/orchestration-design.md)。

目标模型：**一种 Agent CLI + 一个模型账号 = 一个可控制实例**，支持同 CLI 多账号；当前尚未实现。
本次复核明确控制命令丢弃尾文、不进入模型上下文，支持通过 issue 请求新增/修改模板，必须保留的数据
保存到 DATA_PATH。设计与后续验收固定 Forgejo 17.0.1，与当前 `forgejo` Module 一致。一期每 Agent 一个容器，同 Agent 支持多项目并发、不做项目安全隔离；
控制面统一发布：默认任务分支/PR，可选直接推送（由 Forgejo 分支保护决定能否推送）；发布前用无凭据验证实例复跑测试，失败报告交回 Agent 继续修改；可请 Agent 审核 PR。容器停止后恢复进度是一期要求：正常停机前保存所有任务进度，启动后
对账再继续；异常退出从最近确认检查点恢复，主动 `/stop` 的任务不自动续跑，不要求还原 CLI 内部状态。
当前只有 webhook 入库，没有全文同步。已选择同宿主受管池落在 DATA_PATH 下，Module 声明持久目录：
登录卷保留、代码临时；数据库及必要成果仍须保存，卷备份/恢复契约尚待实施。后续[评审](https://github.com/anas-project/ANAS/blob/master/dev-docs/reviews/2026-10-13-persistent-storage-contract-review.md)
优先复用卷 API、meta 归档和停止/恢复记录，保池原地恢复仍是未定稿候选。自主圆桌二期。
2026-10-15 的容器决定替代旧每仓库讨论/每作业执行拓扑；优先复用原生登录和刷新，`/stop` 只取消目标任务，
不停止共享容器。固定 CLI 为 Codex 0.162.1、Claude Code stable 2.1.287、Pi 1.2.0，未升级部署。
预算支持百万 token、时间与无限制，统一由部署/仓库限制。2026-10-23 确认单一 Samba AD 组 `CAP_ai_agent_use`：
成员可操作全部启用 Agent，取消动作/实例/终端/高预算权限组与独立否决表，管理员也须入组。保留人的仓库访问、
任务批准、机器人仓库范围和分支保护；组内 read 用户可驱动机器人写入可访问仓库，不能访问本人不可见的私有仓库。
单组模型尚未实施。模式 1 已选，CLIProxyAPI 保留提案。

组件文档一览：

| 文档 | 内容 |
| --- | --- |
| [编排设计](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/docs/architecture/orchestration-design.md) | 交互模型、身份与凭据、架构、权限、安全边界、演进路线 |
| [编排器与 Forgejo 互操作的规则](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/docs/forgejo-interop.md) | 改 orchestrator 代码前要遵守的边界与约定 |
| [Forgejo API 兼容性研究](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/docs/research/forgejo-api-compatibility.md) | 固定版本差异、管理员 token API、标签颜色、单 issue 评论完整读取与 OIDC 组映射 |
| [持久目录与备份恢复](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/docs/architecture/persistence-and-recovery.md) | 同宿主受管池、持久数据清单、Module/compute/备份契约调整 |
| [DATA_PATH 存储方案](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/docs/research/data-path-storage-options.md) | 同宿主选择依据、挂目录限制与历史跨机比较 |
| [看板应用接入 AI Agent](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/docs/research/kanban-integration.md) | 候选运行时与看板集成的原始调研 |
| [要求](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/dev-docs/requirements/ai-agent.md) | 需求矩阵、17.0.1 验收目标与旧版历史事实 |
| [实施计划](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/dev-docs/plans/ai-agent.md) | 里程碑、检查表与 e2e 记录 |
| [2026-10-13 编排设计审查](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/dev-docs/reviews/2026-10-13-orchestration-design-review.md) | 讨论实例、并行凭据、预算单位、结果移交与目录授权 |
| [2026-10-09 实例模型复核](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/dev-docs/reviews/2026-10-09-agent-instance-design-review.md) | 同 CLI 多账号、当前调用路径与旧问题复核 |
| [设计评审](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/dev-docs/reviews/2026-09-05-orchestration-design-review.md) | 2026-09-05 基线的评审快照 |

站内相关页面：[Forgejo Module 设计](forgejo-module-design.md)、
[与 Forgejo 互操作基线](/developer/forgejo-interop)、
[Module 用户与技术文档](/reference/modules/ai_agent/)。
