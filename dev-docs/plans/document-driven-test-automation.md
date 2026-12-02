---
doc_type: plan
status: implementing
created: 2026-08-25
updated: 2026-11-03
---

# 文档驱动测试自动化实施计划

验收依据是[文档驱动测试生成与远程执行要求](../requirements/document-driven-test-automation.md)的需求矩阵。
本主题没有独立架构文档；生成链、SSH 信任边界、隔离生命周期和报告契约已经由要求文档规定。
M0、M1 已完成，M2 的本地契约和只读预检已实现，正在等待明确授权的真实目标验收。

## 1. 需求归属与状态

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M0：用例模型、生成文档与双向溯源门禁 | R-001—R-008 | 已完成 |
| M1：Agent 完整测试生成与独立有效性门禁 | R-009—R-014 | 已完成 |
| M2：SSH 目标、源包和服务器隔离预检 | R-015—R-022 | 实施中；本地契约与只读预检已完成，真实目标安装和验收待执行 |
| M3：一键远程运行、恢复、清理与报告 | R-023—R-031 | 未开始 |
| M4：CI 手动触发与受控证据保留 | R-032 | 未开始 |

## 2. M0 检查表

- [x] 定义 `test-env/cases/` 下的严格机器可读用例 schema、稳定用例 ID 和废弃/替代规则。
- [x] 从用例清单生成可阅读的 Markdown catalog，生成文件标明来源且 `--check` 拒绝手改漂移。
- [x] 扩展需求门禁，校验 scope、需求、用例、实现文件、`TEST_CASES` 反向标记和可发现执行命令。
- [x] 为每个用例记录其引用需求的内容摘要；需求变化时门禁要求 Agent 显式复核并更新摘要。
- [x] 迁移自动化工具自身的纯单元用例组和 Vikunja 的静态/单元及服务器 e2e 发布用例组。
- [x] 将生成器单元测试、catalog `--check` 和覆盖门禁接入 `docs:test-requirements` 与
      `docs:check-requirements`，因而复用现有文档 CI。

## 3. M1 检查表

- [x] 把“需求差异 -> 用例差异 -> 完整测试代码差异”定义为 Agent 默认工作流，并提供基于 Git 基线的三段式 review diff。
- [x] Agent 允许生成完整 Go、Shell、Python 和 Playwright 测试，不设置只生成脚手架的限制；生成代码进入普通补丁并经过与人工代码相同的门禁。
- [x] 使用 `implementation_digest` 跟踪实现文件与执行命令；生成或更新已有测试时必须先展示补丁，再显式复核摘要。
- [x] 对拒绝、安全、回滚、故障降级和恢复需求强制至少一个带 `negative_cases` 的反例或故障注入用例。
- [x] 使用 `validity` 记录变异、反例、故障注入的可发现命令与证据；不可行时要求 `manual_review_reason`。
- [x] 使用结构化 `oracle.sources` 拒绝仅退出码、仅日志或仅生成完成的弱 oracle；三段式 diff 固定提示审阅 mock/fixture 是否复制实现逻辑。

## 4. M2 检查表

- [x] 定义 Git 忽略的本地 target profile 和可提交的无 Secret 示例文件。
- [x] profile 只引用 SSH config alias；验证 known-host 绑定，不在参数中拼接密码、私钥路径或关闭校验。
- [x] 实现“已登记目标”和“已授权用户为本次运行明确指定准确目标”两种授权来源；提供只有固定
      `preflight` 动词的 root-owned helper 与安装脚本，并审计测试账号的 sudo/组权限。
- [ ] 在用户明确授权的真实服务器安装 helper，验证已登记目标、单次明确指定目标和无授权拒绝三种路径。
- [x] 支持 committed source 与“基准 commit + worktree patch”两种源包，并以本地发送端/接收端
      round-trip 验证相同内容摘要；真实 SSH 传输纳入 M3。
- [x] 为每个 `run-id` 规划独立 workspace、端口、网络、containerd、Docker 和报告目录，并验证双运行不重叠。
- [x] 复用 `server-require-isolated-docker.sh` 与 Compose workspace owner guard，不另造较弱检查。
- [x] 合并架构、容量、端口、路由/DNS、目标能力与并发配额 preflight；任何失败都停在源包生成和部署前。
- [ ] 在明确授权目标执行真实 SSH preflight，确认服务器能力、helper 权限和隔离 Docker 事实。

## 5. M3 检查表

- [ ] 提供统一运行器的 `plan`、`run`、`status`、`collect` 和 `cleanup` 生命周期。
- [ ] `run` 用一个非交互命令完成传输、部署、suite 执行、报告回收和按 `run-id` 清理。
- [ ] 支持按 suite/case 选择以及无副作用 dry-run，先覆盖现有 Vikunja 发布门禁。
- [ ] 服务器端保存阶段状态；本地 SSH 中断后能重新查询、收集或清理。
- [ ] 失败保留必须显式设置期限，并实现只按 `run-id` 的到期清理。
- [ ] 统一 Shell、Go、Python 和 Playwright 结果为 JSON/JUnit/Markdown，区分产品失败与基础设施失败。
- [ ] 复用现有脱敏 reporter，并增加源身份、需求/用例覆盖、环境指纹、部署摘要和清理状态。
- [ ] 提供从成功报告生成 e2e 执行记录候选项的命令，不把脚本登记自动视为已经执行。

目标用户入口暂定为下列形状，具体命令名在 M3 实现时以仓库 CLI 复用情况为准：

```bash
./test-env/bin/remote-test run \
  --target dedicated-test \
  --suite vikunja-release \
  --source worktree
```

该示例当前尚未实现，不能作为现有操作命令使用。

## 6. M4 检查表

- [ ] 增加手动触发的 CI workflow，复用 M3 运行器而不是在 YAML 复制远程流程。
- [ ] 对目标、suite、审批人、并发、超时和 artifact 保留设置显式白名单。
- [ ] CI 只从受控 Secret/SSH agent 获取认证，日志和 artifact 继续执行同一脱敏策略。
- [ ] PR 默认不自动占用稀缺远程服务器；发布门禁和人工 dispatch 按风险选择 suite。

## 7. CI 门禁

| 门禁 | 最近全绿提交 |
| --- | --- |
| `go test ./...`（`internal/testcasecatalog`、`internal/remotetest`） | `25433bd`（GitHub CI，2026-08-29），即 M2 本地契约的提交。`5306b63` 上两个包通过，整体因 `internal/runner` 的无关用例 `TestMaintenanceBackupCreateDescriptorIsBoundToPublicPlan` 失败，2026-09-13 基于 `5306b63` 的 dependabot PR 复现了同一失败；其后的 master 提交均未经 CI |
| `go vet ./...` | `5306b63`（GitHub CI，2026-09-05） |
| `npm run docs:check-requirements`（含 catalog `--check`，即 `test-cases:check`） | `5306b63`（GitHub CI）；最近本地记录 `6823232` |
| `npm run docs:test-requirements`（含 `internal/testcasecatalog`、`cmd/gen-test-case-docs` 的测试） | `5306b63`（GitHub CI）；`d216d21`（2026-09-06）让 catalog 支持 Module 私有作用域后未经 CI，其提交说明记载本地通过 |
| `npm run docs:build` | 不在 `ci.yml` 中，`docs.yml` 只在 PR 与发布时运行。包含 M1、M2 的唯一一次 CI 构建是 2026-09-13 基于 `5306b63` 的 dependabot PR，因 `docs/research/ai-agent-orchestration-design-review.md` 的两个死链失败（该页已由 `156048d` 移出 `docs/`，与本计划无关）；本地记录见 §10 与 `6823232` 的提交说明 |
| `test-server-docker-isolation.sh`、`test-compose-project-isolation.sh` | 不在 CI 中；本地记录见 §10（M2，2026-08-29） |
| M4 的手动触发 workflow | 尚不存在 |

## 8. e2e 执行记录

| 需求 ID | 脚本 | 环境 | 执行日期 | 结果 |
| --- | --- | --- | --- | --- |
| R-017 | 待新增远程运行器目标授权测试 | 已登记目标、单次明确指定目标，以及两者均无；显式生产目标还须验证隔离门禁 | — | 待执行 |
| R-019 | 待新增源包传输 E2E | commit 与 worktree patch 两种来源 | — | 待执行 |
| R-020 | 待新增并发隔离 E2E | 同一专用服务器两个 `run-id` | — | 待执行 |
| R-021 | 复用并扩展 `test-server-docker-isolation.sh` | 错误 socket/data-root/workspace owner | — | 待执行 |
| R-023 | 待新增 `remote-test` 全流程 E2E | 已授权服务器 + Vikunja suite | — | 待执行 |
| R-025 | 待新增 SSH 中断恢复 E2E | 传输、部署、测试、收集各阶段断连 | — | 待执行 |
| R-026 | 待新增清理范围 E2E | 成功、失败保留、到期清理与相邻运行 | — | 待执行 |
| R-029 | 待新增远程 Secret 泄漏 E2E | Shell、Playwright、报告与源包扫描 | — | 待执行 |
| R-030 | 待新增总状态 E2E | 用例失败、跳过、报告损坏、远端未知 | — | 待执行 |

## 9. 文档同步

| 文档 | 需要的变更 | 状态 |
| --- | --- | --- |
| [测试](../../docs/developer/testing.md)与英文镜像 | 需求 → 用例 → 测试代码的双向溯源、catalog 生成与检查命令、Agent 生成测试的边界（M0、M1） | 已完成 |
| 英文镜像 [Testing](../../docs/en/developer/testing.md) | 中文页已写 M2 的只读 `remote-test preflight`（授权与隔离校验、源包、不上传不部署），英文页只说 SSH 运行器尚未实现，没有提到已落地的预检 | 未开始 |
| `test-env/cases/README.md` | catalog 格式与命令 | 已完成 |
| `test-env/remote/README.md` | target profile、helper 安装与只读预检（M2） | 已完成（`25433bd`） |
| [文档写作标准](../../docs/developer/documentation-standard.md) §4 | `requirement_scope`、用例 ID 与 `TEST_CASES:` 反向声明 | 已完成 |
| 两份测试文档与 `test-env/remote/README.md` | M3 的 `remote-test run` 生命周期、恢复与报告；M4 的手动触发 workflow | 未开始 |

## 10. 验证命令

文档阶段使用：

```bash
npm run test-cases:digests
npm run test-cases:review
npm run test-cases:generate
npm run test-cases:check
npm run docs:test-requirements
npm run docs:check-requirements
npm run docs:requirement-status
npm run docs:check-requirement-status
npm run docs:plan-status
npm run docs:check-plan-status
npm run docs:build
```

M0 的确定性测试位于 `internal/testcasecatalog`，生成入口是 `cmd/gen-test-case-docs`。M2 的本地契约
测试位于 `internal/remotetest`，入口是 `cmd/remote-test` 与 `cmd/anas-test-helper`；M3 再加入完整服务器
生命周期 E2E 命令。

M0 于 2026-08-26 通过：

- `go test ./internal/testcasecatalog ./cmd/gen-test-case-docs`；
- `npm run test-cases:check`（2 个主题、16 个 active 用例）；
- `npm run docs:test-requirements`、`npm run docs:check-requirements`；
- `npm run docs:check-requirement-status`、`npm run docs:build`。

M1 于 2026-08-29 通过：

- `go test ./internal/testcasecatalog ./cmd/gen-test-case-docs`，覆盖实现摘要漂移、弱 oracle、风险需求负向覆盖、有效性证据和三层 diff；
- `npm run test-cases:review`，从 `HEAD` 输出需求、用例和测试代码差异及固定人工审阅项；
- `npm run test-cases:check`（3 个主题、24 个 active 用例，全部采用 `anas.test-cases/v2`）；
- `npm run docs:test-requirements`、`npm run docs:check-requirements`、`npm run docs:check-requirement-status`、`npm run docs:build`。

M2 本地契约于 2026-08-29 通过：

- `go test ./internal/remotetest ./cmd/remote-test ./cmd/anas-test-helper` 与对应 `go vet`；
- `./test-env/scripts/test-server-docker-isolation.sh`、`./test-env/scripts/test-compose-project-isolation.sh`；
- source bundle 的 committed/worktree 发送端—接收端 round-trip、摘要、防篡改和 mode `0600` 验证；
- 当前调用没有明确授权的 SSH alias，未连接、安装或修改任何真实服务器，因此 M2 仍为实施中。

## 11. 当前阻塞

- 当前调用没有明确授权的 SSH alias；按 R-017，不能从旧记录或环境默认值推断目标，因此尚未安装
  helper 或执行真实 SSH preflight。
- M3 的传输、部署、suite 执行、状态恢复、报告回收与精确清理尚未实现，不能把 M2 只读 preflight
  或已有 SSH 脚本描述成一键远程测试。
- 当前只有自动化工具、MeshCentral 和 Vikunja 采用用例 catalog；其他主题仍需逐步加入明确的
  `requirement_scope`、oracle 和有效性证据。
- 已有服务器脚本的环境变量、部署准备和报告格式不完全一致，尚不能由一个入口可靠编排。
- 私有测试服务器若已有 SSH 和隔离 Docker，仍需按 `test-env/remote/README.md` 创建 mode `0600` 的
  本地 profile、安装受约束 helper 并完成权限审计；现有 root 脚本不能直接暴露给自动运行器。
### 2026-11-03 LLNG 原生 Perl 用例追溯

按既有 M1 文件/反向标记标准补识别 Perl `.t`，与 Shell 入口共同纳入 LLNG-READY-T-009 的实现摘要。新增扩展名沿用已有 `# TEST_CASES:` 解析，不增加文件格式或运行器；模板/输入清单的 marker 和摘要反例测试同时覆盖 `.t`，`go test ./internal/testcasecatalog` 通过。未改变原需求或本主题其他里程碑状态。
