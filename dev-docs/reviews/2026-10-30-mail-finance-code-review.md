# 邮件模块代码与 finance 测试复核（2026-10-30）

状态：当前工作树的审查快照；完整一期未通过验收。

## 范围与结论

按用户要求检查邮件模块设计、功能和测试，并在 `whl@finance.hlong.wang` 运行隔离测试。基线为 `a9242c2acef71e14a1a3097c3fb59bf5fc1a9d59` 加当前未提交工作树，包含未跟踪的邮件代码；重点检查 Go/DMS/Roundcube 接口、目录地址管理、云端交付回执、来源切换和配置向导。源码及制品摘要、测试命令、各项结果与清理记录统一保存在[配套计划 §4.217](../plans/mail-integration.md#4217-finance-代码复核与隔离测试2026-10-30)，本报告不替代验收记录。

**尚不能视为完整可用的邮件服务。** 以下沿用[前次审查](2026-10-30-mail-phase-one-code-review.md)的发现编号，但已重新核对当前调用路径；新增测试问题另列。此次是审查及验证，没有修改产品功能、部署业务服务或发送公网邮件。

## 功能与正确性发现

### MREV-001 / P1：追踪头不足以证明原始邮件已持久交付

[`observeNativeIntake`](../../modules/mail/dms/intake_native.go#L219) 只要在目标箱搜索到一条符合格式的 `X-ANAS-Ingress-Key` 结果，就返回 `stored`；没有核对找到邮件的内容或可信逐目标投递结果。[Adapter](../../modules/mail/dms/intake.go#L463) 将该结果保存，[Consumer](../../modules/mail/ingress/consumer.go#L342) 据此进入最终确认及冗余原文释放。回执的 SHA-256 来自提交元数据，并非重新核验箱内邮件。

此前 finance 同 Postfix 身份的受控伪造反例仍适用，但它使用临时测试监听，不能外推成公网发送者可绕过保留头清理；本轮复核代码，没有重复宣称完成完整攻击/云端删除链试验。关联 R-041/R-052/R-057/R-058。应完成已确认的可信原生投递结果，把不可变目标、完整消息及单次提交意图与最终回执绑定，追踪头只用于定位。

### MREV-002 / P1：合法 Sieve 丢弃没有完成路径

[`observeIntake`](../../modules/mail/dms/intake.go#L442) 把旧 `processed` 回执和新观察器返回的 `processed` 都降为 `unknown`；原生观察器又只能通过箱内副本确认成功。用户规则正常丢弃且没有箱内副本时，任务无法进入最终确认，保留的原文和来源额度会持续占用。关联 R-052/R-057/R-058。

本轮 finance 实际 DMS 复现：正常入箱、附件、并发去重、控制进程重启及最终原文释放通过，Sieve 分文件夹通过，但丢弃子项等待约 46.52 秒仍为 `unknown`，导致原生 intake 测试失败。前次 `supervisorctl pid` 获取失败本轮未复现，不能继续将它描述为当前确定缺陷。

保留未知原文是必要保护，不能直接恢复相信日志或队列的旧行为；应与 MREV-001 一起实现可信、持久的逐目标最终处理结果。

### MREV-003 / P1：管理员地址移交和附加箱默认地址替换尚无操作入口

[`ManagementRequest.Valid`](../../internal/directorymail/management.go#L63) 只允许 `additional.create`、`alias.add` 和 `alias.remove`；[门户邮件接口](../../modules/user_portal/portal/mail.go#L106) 沿用这些动作。默认地址受保护，尚无“先把同箱有效别名设为默认，再经管理员确认移交旧址”的可调用流程。因此附加箱默认地址与新用户主址冲突时，已确认的 R-068 无法完成；现有占用/历史结构不等于移交实现。

建议沿用既有目录操作和恢复记录实现，绑定旧/新人员、邮箱、地址与版本，并在撤销旧许可及下游确认后开放新归属，保留原箱历史。

### MREV-004 / P1：发送状态停留在配置级，缺少逐封逐收件人结果

[Roundcube 状态接口](../../modules/mail/service/protocol.go#L164) 返回粗粒度 `outbound_status` 和固定的 `public_delivery_status=unverified`；[DMS 状态](../../modules/mail/dms/outbound_status.go#L19) 读取 Postfix 配置，[队列接口](../../modules/mail/service/setup_outbound_queue.go#L10) 只报告是否观察到排队。没有完整关联授权提交、队列实例及各收件人的接受/失败/退信记录，并按本人邮箱查询的路径。

这避免了误报投递成功，但不满足 R-045/R-071/R-074。应先处理队列 ID 复用、结果未知和伪造退信的关联，再公开逐目标状态；对方接受和进入收件箱仍须区分。

### MREV-005 / P1：配置向导没有核验完成后的启用闭环

[`setup`](../../modules/mail/service/setup.go#L192) 固定返回 `enabled=false`，检查列表主要从草稿生成，实际交付等检查保持未知；[启用按钮](../../modules/mail/service/ui/setup.html#L66) 固定禁用。独立安装、DNS 和 SMTP 探测接口没有组成绑定当前部署版本、可恢复的核验完成状态。管理员不能从现有向导完成“配置 → 真实验证 → 启用 → 重进页面确认”。关联 R-063/R-065/R-070/R-076。

建议完善现有状态与版本绑定后开放启用，不能仅放开按钮。当前浏览器用例大量断言禁用状态，接口又为受控替身；它们不能发现完整成功路径缺失。

### MREV-006 / P2：直收 VPS 切换只能准备，不能确认完成

[`directPreparation`](../../modules/mail/service/ingress.go#L291) 总是返回 `direct-vps-mx-cutover-unconfirmed` 对应的待确认状态，没有管理员确认 MX 切换并经独立回读后提交完成的入口。保留旧源是合理保护，但即使 MX 已正确变更，用户也不能完成该切换。关联 R-062/R-075。应补当前配置版本、独立核验及旧源积压处理的恢复流程，不能以输入检查代替切换事实。

### MREV-007 / P2：真实 PostgreSQL 测试相互污染，原始串行入口不能通过

[`TestPostgreSQLActualProcessRestart`](../../modules/mail/store/runtime_start_test.go#L119) 的第二阶段创建新会话后保留测试人员及邮箱；[宿主测试脚本](../../test-env/scripts/server-mail-store-runtime-e2e.py#L166) 随即复用同一数据库运行 HTTP 测试，而[直收 VPS 用例](../../modules/mail/service/ingress_direct_postgres_test.go#L142) 和[切换用例](../../modules/mail/service/ingress_cutover_postgres_test.go#L323) 假设 `example.test` 只有本用例的两个地址。

finance 当前制品的原始入口稳定复现这两项数量断言失败，后续 ingress 用例因此不执行。使用同一批 ELF、同一固定 PG 镜像，仅在各阶段间重置本轮临时数据库的 `mail` schema 后，存储、重启、全部 HTTP 和 ingress 测试通过。这支持测试数据污染的判断，不能将原始失败报告为产品路由缺陷，也不能把诊断入口通过写成仓库入口已经修好。

建议让重启用例在最后阶段清理自身记录，或为测试阶段使用符合各包保护规则的独立数据库；不能放宽“必须为测试库”的保护。此前使用另一个数据库名的私有诊断失败，是 ingress 只接受 `anas_mail_model_1025` 的保护所致。

后续解决状态：第二进程现已注册按自身 owner 清理的测试回调，原始串行入口在冻结制品范围通过；证据和后续并行源码的覆盖限制见[计划 §4.218](../plans/mail-integration.md#4218-测试清理修复及过滤协议原型2026-10-30)。保留本节原始失败基线。

### MREV-008 / P2：新增反例未登记，需求测试门禁失败

[`intake_trace_counterexample_live_test.go`](../../modules/mail/dms/intake_trace_counterexample_live_test.go#L1) 声明 `MAILMOD-T-007`，但[用例目录](../../test-env/cases/mail-integration/cases.yml#L532) 未列出该文件。`npm run docs:check-requirements` 的需求覆盖检查通过，后续测试目录校验因此退出 1。

应登记到既有用例并更新生成文档，无需新增需求；仍须标明这是“复现缺陷”的反例，不能把反例成功记为安全验收通过。

后续解决状态：该文件已补入 `MAILMOD-T-007`，生成器登记检查已恢复；后续门禁及并行修改的状态见[计划 §4.218](../plans/mail-integration.md#4218-测试清理修复及过滤协议原型2026-10-30)。

## 设计评估与修复顺序

复杂度为**高**：AD、PostgreSQL、DMS、Roundcube 和云来源分别保存不同的持久事实，地址变更、撤权及恢复必须跨组件协调。主要风险是把一个组件的局部观察当作全链路完成。稳定邮箱标识、目录只读消费、分箱凭据、未知结果保留及显式切换均应保留。

优先补可信交付完成证明及 Sieve 最终处理，再完善地址移交、发送状态、配置向导和切换完成流程。沿用已有组件及操作记录即可，当前没有理由再增加独立服务或第二份人员目录。直接使用 Roundcube/DMS/AD 虽更简单，却无法满足已经确认的多箱、权限隔离和云端恢复范围，不能静默替代现有要求。

本轮未覆盖完整真实 AD/IAM 各 Provider、真实云来源离线恢复、管理员浏览器至宿主安装全链及一致备份恢复；未执行项和已知失败仍阻止一期完成。后续应先修复上述缺陷和测试阻塞，再按原需求矩阵验收。
