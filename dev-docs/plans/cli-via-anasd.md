---
doc_type: plan
status: implementing
created: 2026-11-28
updated: 2026-12-30
---

# 命令行经 anasd 执行实施计划

验收依据是[命令行经 anasd 执行要求](../requirements/cli-via-anasd.md)的需求矩阵。设计见
[架构文档](../../docs/architecture/cli-via-anasd.md)。

**当前状态：实施中（M1—M3 已实现，待补 `full` 状态与确认提示的 e2e）。** 2026-11-28 用户确认设计四个待定问题（按推荐答案），并选择“转发同一程序”的做法
（否决逐命令接现有 API：输出与 `--json` 契约要逐个重写，偏差风险大）。

## 1. 里程碑

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M1：socket、授权与 `anas` 组 | R-001—R-005、R-019、R-022 | 实施中；已实现，单元测试通过；nans 隔离 VM（`.14`）验证 socket 权限、组创建与向导修复、组外拒绝；`full` 状态 Owner 路由与审计来源未做 e2e |
| M2：命令转发 | R-006—R-015、R-020 | 实施中；已实现，单元测试与 Linux 单元测试（pty、中断、断开）通过；r4 VM 验证转发、参数拒绝、排队提示、未登记工作区直接执行、任务与审计；确认提示（R-009）待在有部署的环境补做 |
| M3：直接模式与拒绝非 root 直接执行 | R-016—R-018 | 实施中；已实现并有单元测试；r4 VM：停掉 anasd 后普通用户被拒绝（退出码 4），`sudo anas status` 提示后直接执行 |
| M4：真实主机验收 | R-021 | 未开始；同时补做 M1—M3 中的 e2e 项 |

覆盖统计：22 项需求全部有且只有一个里程碑归属（M4 只做验收，不另占需求）。

## 2. 执行环境

e2e 在 nans 上的一次性 QEMU VM 中执行（`~/anas-lab/nans-lab.py`），不使用 nans 9000 上用户手工测试的实例。
隔离 VM 拿不到 lego 证书，无法进入 `full` 状态；终端转发按 R-020 不依赖控制台状态，可在 `bootstrap`
状态验证。`full` 状态下的 R-003、R-004 只能在有正式证书的测试主机上补做。

## 3. e2e 执行记录

| 需求 ID | 脚本 | 环境 | 日期 | 结果 |
| --- | --- | --- | --- | --- |
| R-001 | `r3-check.sh`、`setup-drive2.py`（实验机临时脚本） | nans VM r3，`0.0.0-native.20261128.14` | 2026-11-28 | 通过：目录 `750 root:anas`、socket `660 root:anas`，anasd 重启后重建 |
| R-002 | `r3-check.sh`、`setup-drive2.py`（实验机临时脚本） | nans VM r3，`0.0.0-native.20261128.14` | 2026-11-28 | 通过：组外账号 `outsider` 被拒绝（`local_peer_forbidden`）；属主加组并重新登录后可连接 |
| R-022 | 待新增 | nans 9000（用户手工验证） | — | 未运行：doctor 提示已在 nans 上确认（`nan is not in the anas group …`）；控制台横幅待用户在 `.16` 上验证 |
| R-004 | `r4-check.sh`、`jobs-check.py`（实验机临时脚本） | nans VM r4，`0.0.0-native.20261128.15`，`bootstrap` 状态 | 2026-11-28 | 通过：`jobs.jsonl` 中 16 条 `terminal.command` 任务的 `created_by` 均为 `local:1000/anas-test`；审计事件带 `identity_source: local_socket`、`action: terminal.command` |
| R-005 | `r3-check.sh`、`setup-drive2.py`（实验机临时脚本） | nans VM r3，`0.0.0-native.20261128.14` | 2026-11-28 | 通过：`anas` 组创建；向导检查 `anas_access`，计划含 `usermod -aG anas anas-test` 并执行 |
| R-006 | `r4-check.sh`、`jobs-check.py`（实验机临时脚本） | nans VM r4，`0.0.0-native.20261128.15`，`bootstrap` 状态 | 2026-11-28 | 通过：`status`、`plan`、`lock`、`module update`、`snapshot` 等均生成任务并在 anasd 中执行 |
| R-008 | `r4-check.sh`、`jobs-check.py`（实验机临时脚本） | nans VM r4，`0.0.0-native.20261128.15`，`bootstrap` 状态 | 2026-11-28 | 通过：`anas status` 与 `--json` 的标准输出、标准错误和退出码与 `sudo` 直接执行逐字节一致 |
| R-009 | `r4-check.sh`、`jobs-check.py`（实验机临时脚本） | nans VM r4，`0.0.0-native.20261128.15`，`bootstrap` 状态 | 2026-11-28 | 部分：经 `script` 提供终端时命令输出彩色错误（判定为终端）；确认提示未走到（`apply` 先因 lego 配置失败），需在有部署的环境补做 |
| R-010 | `r4-check.sh`、`jobs-check.py`（实验机临时脚本） | nans VM r4，`0.0.0-native.20261128.15`，`bootstrap` 状态 | 2026-11-28 | 通过：对运行中的 `anas module update` 发 SIGINT，退出码 130；断开与 SIGTERM 另有 Linux 单元测试 |
| R-020 | `r4-check.sh`、`jobs-check.py`（实验机临时脚本） | nans VM r4，`0.0.0-native.20261128.15`，`bootstrap` 状态 | 2026-11-28 | 通过：以上命令均在 `bootstrap` 状态执行；`full` 状态未测 |
| R-021 | `r4-check.sh`、`jobs-check.py`（实验机临时脚本） | nans VM r4，`0.0.0-native.20261128.15`，`bootstrap` 状态 | 2026-11-28 | 通过：删除 `config.lock.yml` 后经终端 `anas lock` 重建，文件为 `root:root 600`；属主随后 `anas plan` 退出码 0、无权限错误 |

2026-12-30 用户确认修订 R-013，并在 R-004 注明例外：`status`、`deployments`、`issues`、`plan` 不再产生任务和
审计记录。上表 R-004、R-006 的记录是修订前的历史结果。修订后的行为已有单元测试，尚未做 e2e；M4 需复验只读命令
不产生任务和审计记录、会修改工作区的命令仍有记录。

## 4. 文档同步

| 文档 | 需要的变更 | 状态 |
| --- | --- | --- |
| [命令行经 anasd 执行](../../docs/architecture/cli-via-anasd.md) | 确认的决定、第 1 期实现、转发做法 | 进行中 |
| [使用指南](../../docs/guide/usage.md)与英文镜像 | `anas` 组、`anas console ping`、转发后的行为与直接模式 | 进行中 |
