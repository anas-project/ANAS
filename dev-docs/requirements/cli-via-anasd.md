---
doc_type: requirement
status: current
created: 2026-11-28
updated: 2026-12-30
---

# 命令行经 anasd 执行要求

本文规定装有 root anasd 的主机上，终端 `anas` 命令如何交给 anasd 执行。设计与理由见
[命令行经 anasd 执行](../../docs/architecture/cli-via-anasd.md)，配套计划见
[实施计划](../plans/cli-via-anasd.md)。

关键词“必须”“不得”“应该”具有规范性。ID 一经分配即固定，废弃的需求保留行并标 `已废弃`。

## 1. 为什么需要它

root anasd 在工作区里新建的文件归 root，属主随后在终端直接运行 `anas` 会因权限不足失败；反过来，属主
创建的文件 anasd 照样能写，于是同一个工作区里出现两种属主混写。让终端命令也由 anasd 执行，工作区就只有
一个写入者。终端与控制台还因此共用任务记录、排队和审计。

## 2. 范围

必须包含：本地 socket 与连接方授权、`anas` 组的创建和加入、命令转发（输出、退出码、交互、取消）、
参数边界、任务与审计记录、anasd 不可用时的直接模式。

不要求：远程（跨主机）终端；把 anasd 改为非 root；为每个命令单独设计 HTTP 接口
（2026-11-28 用户选择转发同一程序，否决了逐命令接 API 的做法）。

## 3. 设计要点

- anasd 在 `/run/anas/cli/anasd.sock` 监听，只接受 root 和 `anas` 组成员。
- 终端把命令行参数、当前目录和是否连着终端交给 anasd；anasd 检查参数后，以 root 在 anasd 的沙箱中运行
  同一个 `anas` 程序，把标准输入输出原样转发。连着终端时 anasd 分配伪终端，确认提示和交互命令照常工作；
  否则用管道，标准输出与标准错误分开，与直接执行一致。
- 会修改工作区的命令作为任务排在同一工作区的其他修改任务之后；只读命令（`status`、`deployments`、`issues`、`plan`）立即执行，不产生任务和审计记录
  （2026-12-30 用户确认）。`config`、`module`、`backup`、`snapshot` 等命令组整体按会修改处理，包括其中的只读子命令。
- 只有一张命令白名单里的命令会转发；`init`、`console`、`host`、`doctor`、`version`、`help` 留在本地。

## 4. 需求矩阵

| ID | 要求 | 验证方式 |
| --- | --- | --- |
| `TERMINAL-R-001` | root anasd 必须在 `/run/anas/cli/anasd.sock` 提供终端 socket：目录 `0750 root:anas`、socket `0660 root:anas`；主机没有 `anas` 组时目录 `0700`、socket `0600`；非 root anasd 不得提供该 socket | 单元 + e2e |
| `TERMINAL-R-002` | anasd 必须按内核报告的连接方 UID 授权：只接受 root 与 `anas` 组成员（主组或附加组），其他连接方得到 `403 local_peer_forbidden` | 单元 + e2e |
| `TERMINAL-R-003` | socket 上的 `/api/v1` 路由只能以连接方身份代替控制台 Owner 会话（`full` 状态）；引导与登记阶段的令牌不得被 socket 代替 | 单元 |
| `TERMINAL-R-004` | 经 socket 的请求、转发命令的任务与审计记录必须标明身份 `local:<uid>/<用户名>` 与来源 `local_socket`；`TERMINAL-R-013` 列出的只读命令不产生任务和审计记录，不在此列 | 单元 + e2e |
| `TERMINAL-R-005` | 安装 root anasd 时 `install.sh` 必须创建 `anas` 系统组；doctor 与初始化向导必须检查属主是否在组内，修复步骤 `usermod -aG anas <用户>` 必须列入计划、确认后才执行 | 单元 + CI + e2e |
| `TERMINAL-R-006` | 终端 socket 可用时，白名单内的命令（`plan`、`lock`、`render`、`build`、`apply`、`start`、`restart`、`stop`、`rollback`、`status`、`temp`、`deployments`、`issues`、`snapshot`、`backup`、`config`、`admin`、`credential`、`module`）必须由 anasd 执行，不得在调用者进程中执行 | 单元 + e2e |
| `TERMINAL-R-007` | `init`、`console`、`host`、`doctor`、`version`、`help` 必须在本地执行，不得转发 | 单元 |
| `TERMINAL-R-008` | 不连终端时，转发命令的标准输出、标准错误与退出码必须与以 root 直接执行同一命令一致 | e2e |
| `TERMINAL-R-009` | 连着终端时，转发命令必须在伪终端中运行并转发输入，使确认提示与交互式 Module 命令可用 | e2e |
| `TERMINAL-R-010` | 调用者中断（Ctrl-C）或断开连接时，anasd 必须中止对应的命令进程 | 单元 + e2e |
| `TERMINAL-R-011` | 转发命令解析出的工作区（`-w`、`ANAS_WORKSPACE` 或当前目录）不是已登记的工作区时，anasd 不得执行它；终端随后以调用者身份在本进程执行 | 单元 |
| `TERMINAL-R-012` | anasd 必须拒绝指向工作区外的配置文件（`-c`/`--config`）和位置路径参数；备份的 `--to`/`--from` 必须位于已登记的备份目的地内；`--root`、`--module-root`、`--cache-dir` 必须被拒绝 | 单元 |
| `TERMINAL-R-013` | 会修改工作区的转发命令必须记为任务，在控制台任务列表中可见；`status`、`deployments`、`issues`、`plan` 不产生任务和审计记录；任务只记录命令名与工作区，不得记录参数值 | 单元 |
| `TERMINAL-R-014` | 会修改工作区的转发命令必须排在同一工作区正在运行或排队的修改任务之后；`status`、`deployments`、`issues`、`plan` 不排队 | 单元 |
| `TERMINAL-R-015` | 命令进程必须使用 anasd 提供的固定环境；调用者的环境只能传入 `LANG`、`LC_*`、`TERM`、`NO_COLOR` | 单元 |
| `TERMINAL-R-016` | 终端 socket 不存在或 anasd 不应答时，root 调用者必须在本进程直接执行，并在标准错误提示正在直接执行 | 单元 |
| `TERMINAL-R-017` | 主机装有 anasd 但终端 socket 不可用时，非 root 调用者执行白名单命令必须被拒绝，提示使用 `sudo anas` | 单元 |
| `TERMINAL-R-018` | 没有安装 anasd 的主机上，`anas` 必须以当前用户直接执行，行为不变 | 单元 |
| `TERMINAL-R-019` | 不在 `anas` 组的调用者必须得到说明原因与修复命令的错误，退出码为前置条件失败 | 契约 |
| `TERMINAL-R-020` | 终端转发不得依赖控制台状态：`bootstrap`、`enrollment`、`full` 三种状态下都必须可用 | 单元 + e2e |
| `TERMINAL-R-021` | 属主经终端执行的命令在工作区中新建的文件必须归 root，属主随后再执行命令不得因文件属主出现权限错误 | e2e |
| `TERMINAL-R-022` | 装有终端 socket 时，已登记工作区的属主不在 `anas` 组，控制台必须显示提示并给出加入命令；doctor 与初始化向导必须列出该项并提供修复步骤 | 单元 + e2e |
