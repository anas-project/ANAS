---
doc_type: plan
status: implementing
created: 2026-12-06
updated: 2026-12-06
---

# 每用户实例框架实施计划

验收依据是[每用户实例框架要求](../requirements/user-instances.md)的需求矩阵，设计见
[每用户实例框架设计](../../docs/architecture/user-instances.md)。本文只回答先做什么、还剩什么。

**当前状态：实施中（M1，四个包已抽两个）。** 2026-12-06 用户确认方向（框架化、按应用组授权、首次访问自动开通、每 Module
默认运行策略、两个控制台、门户不单独放控制台图标）并要求落成文档。同日开始 M1：anasd 实例客户端和
生命周期控制已移到共享包，登录会话与转发两部分未动。没有远端操作。

## 1. 现有基础

| 已有 | 位置 | 与本计划的关系 |
| --- | --- | --- |
| 已登记实例的 `inspect/start/stop` | `internal/deployment/managed_instances.go`、anasd 服务 API | 保留；新增开通动作，登记从“apply 冻结名单”改为“冻结模板 + 运行时登记表” |
| OIDC 登录与会话 | `modules/gopeed/auth` | 抽为共享代码 |
| 唤醒、空闲停止、撤权、容量 | 原 `modules/gopeed/control` | 已移到 `internal/userinstance/control`（2026-12-06）；Gopeed 包只剩配置与引擎工作状态的适配 |
| anasd 客户端 | 原 `modules/gopeed/runtime` | 已移到 `internal/userinstance/instanceclient`（2026-12-06） |
| 反向代理 | `modules/gopeed/gateway/http.go` | 通用部分抽出；做种页、限速、文件绑定留在 Gopeed |
| 应用组 | manifest `identity.application_group` | 直接作为使用权来源 |

## 2. 开工前要先解决的事

- **Gopeed 需求修订：已完成（2026-12-06）。** 用户确认后，Gopeed 需求新增 §0 说明并修改 `GPD-R-012`
  的措辞；`GPD-R-013`、`GPD-R-026` 的原文在新方式下仍然成立，未改，对应测试用例的摘要不受影响。
- **与 Gopeed 在途工作的交叉。** Gopeed 正式验收尚未完成，M1 抽取会改动它正在使用的代码。M1 只搬
  代码、不改行为，以 Gopeed 现有测试全过为准。
- **Hermes 小验证。** M3 之前在隔离环境确认固定版本的 Hermes：自带 OIDC 在网关之后的登录回调、
  WebSocket 是否正常、退出时应用会话能否清除。结果决定它用“应用自带 OIDC”还是退回“网关登录 +
  可信头”。研究基线见[个人 AI Agent 研究](../../docs/research/personal-ai-agent-anas-integration.md) §5.2。

## 3. 里程碑

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M1：抽取共享网关，Gopeed 行为不变 | R-003、R-004、R-008、R-021、R-022、R-025—R-027、R-031、R-041、R-042 | 实施中；anasd 实例客户端与生命周期控制已抽出，Gopeed 全部单元测试通过；`auth`、`gateway` 待抽，见 §3.1 |
| M2：声明、模板冻结、开通动作与登记表 | R-001、R-002、R-005、R-009—R-015、R-017—R-019 | 未开始 |
| M3：隔离网络与应用自带 OIDC | R-006、R-007、R-016、R-032 | 未开始 |
| M4：运行策略与撤权 | R-020、R-023、R-024、R-028—R-030 | 未开始 |
| M5：用户控制台、管理员页面与门户入口 | R-033—R-040 | 未开始 |
| M6：Hermes 接入与框架验收 | R-043、R-044 | 未开始 |

覆盖统计：44 项需求全部有且只有一个里程碑归属。

### 3.1 M1 进度与剩余

| 包 | 状态 | 抽取时要处理的耦合 |
| --- | --- | --- |
| anasd 实例客户端 | 已完成（2026-12-06）；`go test ./internal/userinstance/... ./modules/gopeed/...` 通过，`GOOS=linux go vet ./internal/runner/` 通过；Linux 专属的 runner 测试只做了编译检查，未运行 | — |
| `control` | 已完成（2026-12-06）。共享包的输入是中性的 `Settings`（运行名额、内存预算、三个超时、每人内存上限和一个“变了就要先停机”的不透明策略值）与 `Work`（观测是否可信、需要保持运行的原因）。Gopeed 把完整生效策略作为该策略值，把队列、下载、后处理归为 `background_work`，做种归为 `seeding_required`，停机判断与迁移前一致。原测试随包迁移并改用中性输入，Gopeed 侧新增适配测试；`go test -race` 两个 control 包通过，Linux 专属 runner 测试仍只做编译检查 | — |
| `auth` | 待办 | Cookie 名、状态文件 schema 名和错误文案写死 Gopeed；只依赖 `config.ValidAnchor`。恢复页、状态页留在 Gopeed |
| `gateway` 的转发部分 | 待办 | 与引擎客户端、限速、文件绑定、做种页混在一起；先分出通用转发，再补 WebSocket 与 SSE |

各里程碑要点：

- **M1**：把四个包移到共享位置，Gopeed 改为引用；网关补上 WebSocket 与 SSE 转发。不新增配置键。
- **M2**：manifest 增加每用户实例声明；Core 冻结实例模板并校验（拒绝 Docker socket、privileged、
  未声明的可写挂载）；anasd 增加开通动作和登记表，登记表进工作区备份；网关改为按应用组授权并在
  首次访问时调用开通。Gopeed 的 Hook 不再手写实例清单。
- **M3**：只能 TCP 监听的后端使用每实例内部网络，只有网关加入；实现“应用自带 OIDC”认证类型和
  两层会话的退出。
- **M4**：三种运行策略、管理员收紧范围、用户选择、手动停止与常驻的关系；撤权路径复用目录事件。
- **M5**：网关内的用户控制台；管理控制台的“用户实例”页；应用目录增加控制台入口字段，门户在应用
  信息或按钮中显示，不出独立图标。
- **M6**：新增 Hermes Module（默认常驻），与 Gopeed 一起在 `nans.lan` 跑固定验收项。

## 4. 执行环境

真实主机验收在测试服务器 `nans.lan` 进行，不在 `ln` 上做任何改动。原始日志、截图和执行 JSON 留在
Git 之外，本文只记录证据位置和摘要。

## 5. e2e 执行记录

| 需求 ID | 脚本 | 环境 | 日期 | 结果 |
| --- | --- | --- | --- | --- |
| R-007 | 待新增 | 非所有者持有效会话访问他人实例及回调 | — | 未运行 |
| R-011 | 待新增 | 新入组用户首次直达应用 | — | 未运行 |
| R-015 | 待新增 | 备份、清空、恢复后登记与数据对应 | — | 未运行 |
| R-016 | 待新增 | 从其他实例和其他 Module 容器连接后端 | — | 未运行 |
| R-023 | 待新增 | Module 重启与宿主重启后常驻实例 | — | 未运行 |
| R-028 | 待新增 | 移出应用组、停用、删除三种撤权 | — | 未运行 |
| R-032 | 待新增 | 应用退出与 IAM 退出 | — | 未运行 |
| R-043 | 待新增 | Gopeed 与 Hermes 各跑固定验收项 | — | 未运行 |
| R-044 | 待新增 | 两个认证类型不同的 Module 均通过 | — | 未运行 |

## 6. 文档同步

| 文档 | 需要的变更 | 状态 |
| --- | --- | --- |
| [每用户实例框架设计](../../docs/architecture/user-instances.md) | 随实现把提案改为当前模型 | 提案已写（2026-12-06） |
| [Module 开发规范](../../docs/developer/module-development.md) | 实现后把接入规则从设计文档移入，成为正式规范 | 待办 |
| [Gopeed 接入方案](../../docs/architecture/gopeed-integration.md)与 Gopeed 需求、计划 | 预配名单改为应用组与自动开通；通用机制改为引用本框架 | 需求与设计说明已改（2026-12-06）；计划和技术文档随 M2 更新 |
| Module manifest 与应用目录的参考文档及英文镜像 | 新声明字段和控制台入口字段 | 待办 |
| 管理控制台用户指南及英文镜像 | “用户实例”页 | 待办 |
