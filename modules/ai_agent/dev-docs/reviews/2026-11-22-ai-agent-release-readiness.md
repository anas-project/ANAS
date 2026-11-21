# AI Agent Module 发布标准审计

状态：2026-11-22 的时点审计，结论为**不达发布标准**，Module 应继续保持 `developing`。本文只做审计，没有修改产品代码；
执行结果仍以[实施计划](../plans/ai-agent.md)为准。

> 后续：同日 F-4、F-6 已修复，F-3 的出网部分改为默认只访问 ANAS Module，allowlist 与预算/墙钟仍未生效，见计划 §36。F-5：基线已改为 17.0.1，客户端改用管理端 token 路径，真实实例未验，见计划 §37。

基线：`master` 的 `79ec664f` 加当前未提交工作树（`modules/ai_agent` 下 29 个已修改文件、15 个未跟踪文件）。

## 1. 发布判据

[要求文档](../requirements/ai-agent.md) §13 规定：完成 §13.1 只代表进入 `developing`；只有 §13.2 的真实部署验收全部有可复现证据，
才可提升为 `release`。§13.2 要求在固定 Forgejo 与真实 Incus 宿主上完成“讨论 → 文档入库 → 批准 → 执行 issue → 分支 → PR”
完整链路（`AGENT-R-062`），并验证凭据轮换、单组授权与撤权、并发、出网 allowlist、取消、预算、恢复等。

## 2. 结论

| 判据 | 当前事实 | 判断 |
| --- | --- | --- |
| §13.2 真实部署验收 | 计划 M7（R-062/R-064）未开始，没有任何真实部署 e2e 记录 | 不满足 |
| 里程碑 | 13 个里程碑中 M8 完成；M1/M2/M3/M5 重新打开；M4/M6/M7/M9/M10/M12/M13 未开始（M11 为二期） | 不满足 |
| 核心功能 | 服务只接通身份引导、webhook 入库、对账和最小 `@` 回复；回复端为 `UnavailableResponder`，不会调用模型 | 不可用 |
| 授权 | 部署未注入身份读取器时一律拒绝；LDAPS 已接线但未连真实 Samba DC 验证 | 不可用 |
| §13.1 静态与单元 | 单元测试与文档门禁通过；Module 修订号未更新（见 F-6） | 部分满足 |

即使只按 §13.1 看也有遗留项；按发布判据，本 Module 离 `release` 还差执行面整条链路，不是收尾问题。

## 3. 发现

分类：**缺陷**指已观察到与要求不符；**未实现**指计划中明确尚未完成；**待验证**指有实现但缺真实证据。

| ID | 分类 | 发现 | 证据 | 相关需求 |
| --- | --- | --- | --- | --- |
| F-1 | 未实现 | 执行面整体缺失：编排器只在 `config.go` 引用 compute 配置，没有创建容器、clone、运行 CLI、验证实例或发布 PR 的代码路径 | `orchestrator/*.go` 中 `computeclient` 仅出现在 `config.go`；计划 M4“未开始” | R-037—R-044、R-062、R-065、R-071、R-100 |
| F-2 | 未实现 | 模型调用未实现：部署固定使用 `UnavailableResponder`，授权通过也只回复“未生成回答” | `orchestrator/main.go:123` | R-062、R-091 |
| F-3 | 缺陷 | 预算、墙钟、出网 allowlist 只被解析，没有任何使用点；compute 资源声明为 `egress: internet`，与“默认拒绝，仅放行 allowlist”相反 | `config.go:57-150` 外无引用；`module.yml` `work_instances.spec.network.egress: internet` | R-042、R-058 |
| F-4 | 缺陷 | manifest 仍暴露 `workspace_scope: repo/job`（每仓库/每作业实例），与 2026-10-15 确认的“每 Agent 一个容器”冲突；变更说明仍描述旧拓扑 | `module.yml` `config.defaults.workspace_scope`、`changes.workspace_scope` | R-037 |
| F-5 | 缺陷 | Forgejo 基线漂移：要求与设计以 16.0.5 为验收基线，计划 M1 首项“迁移到 16.0.5 管理端 token API”未勾选；客户端仍用管理员口令 basic auth + `Sudo`；而当前 `forgejo` Module 已是 17.0.1。基线本身需重新确认 | `orchestrator/forgejo.go:164-165,365`；`modules/forgejo/module.yml` `version: 17.0.1`；要求 §15 | R-006、R-008 |
| F-6 | 缺陷 | Module 修订号未随改动更新：`module-revisions.sh --base HEAD` 报告 `ai_agent 0.1.0-r4 context-changed`，Compose 镜像仍为 `0.1.0-r3` | 本轮运行结果；`docker-compose.yml` `image:` | R-001 |
| F-7 | 待验证 | 身份映射信任任一外部认证源（`source_id > 0`），已由用户接受风险；但 Forgejo sender → 目录锚点 → LDAPS 成员资格的真实链路未验证，目录事件撤权未接 | 计划 §35.3、§35.4；M3 未勾选项 | R-032、R-098、R-099 |
| F-8 | 未实现 | 同 CLI 多账号实例未实现，`NewRegistry` 拒绝重复 runtime id | 计划当前状态段、M10 | R-079—R-086 |
| F-9 | 未实现 | 持久目录声明、检查点保存与停机前保存流程未实现；Compose 只挂 `sessions` 目录 | 计划 M12；`docker-compose.yml` volumes | R-054、R-092、R-095、R-096 |
| F-10 | 待验证 | 消费者为单消费者顺序处理，未使用 `TurnQueue`、中断与状态评论 | 计划 §35.2 | R-019、R-021 |
| F-11 | 待验证 | 每次重启对无内存 token 的身份执行一次轮换；容器级重启 e2e 未做 | 计划 §35.1、M1 未勾选项 | R-003、R-007 |
| F-12 | 风险 | 编排器源码、设计评审与研究文档大量未提交（15 个未跟踪文件含 `consumer.go`、`directory.go`），当前可运行状态无法由任何提交复现 | `git status` | — |

## 4. 已验证项

- `go vet ./...`、`go test -count=1 ./...`（`orchestrator`、`hook`）本机通过。
- `npm run docs:check-requirements`、`docs:check-requirement-status`、`docs:check-plan-status` 通过。
- Compose 安全边界符合 R-002：非 root、`read_only`、`cap_drop: ALL`、`no-new-privileges`，无 Docker socket，仅挂内部 CA 与 `DATA_PATH/ai_agent/sessions`。
- 镜像 tag 固定、无 `latest`；`status: developing` 与判据一致。

## 5. 未执行

- 未运行 opt-in 的真实依赖测试（`*_live_test.go`），未连接 Forgejo、PostgreSQL、Samba DC 或 Incus。
- 未运行 `go test -race`、Module manifest 全仓门禁与镜像构建。
- 未在 Linux 复跑；未做任何远程主机操作。

## 6. 建议顺序

1. 先提交现有工作树并更新修订号（F-6、F-12），让后续验证有可复现基线。
2. 与用户确认 Forgejo 验收基线（16.0.5 还是现行 17.0.1），再完成管理端 token 迁移（F-5）。
3. 清理与已确认设计冲突的 manifest 配置：删除 `workspace_scope`，出网改为默认拒绝（F-3、F-4）。
4. 在真实 Samba DC + Forgejo 上打通 `@` 回复的授权链路（F-7），作为第一个真实部署检查点。
5. 待 Incus Provider 宿主验收后实施 M4 执行面与真实 `Responder`（F-1、F-2），再做 M7 完整链路验收。
