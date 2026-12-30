# 命令行经 anasd 执行

> 状态：**实施中**。第 1 期（socket、授权、`anas` 组）与第 2 期（命令转发）已实现；验收依据见
> [需求矩阵](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/cli-via-anasd.md)，
> 进度见[实施计划](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/cli-via-anasd.md)。
> 创建：2026-11-28。

## 1. 为什么

以 root 运行的 anasd 在工作区里新建的文件归 root（`.anas/state/lock`、`.anas/module-view.json`、
`config.lock.yml` 等），属主随后在终端直接运行 `anas plan` 会报 `permission denied`；反过来属主创建的
文件 root 照样能写，于是一个工作区里出现两种属主。2026-11-28 用户在“anasd 以安装用户运行”“属主子进程
执行”“所有命令经 anasd”中选择了最后一个：装有 root anasd 的主机上，终端命令也由 anasd 执行，工作区只有
一个写入者，终端与控制台共用任务记录、排队和审计。

不做：不把 anasd 改为非 root 运行；不改宿主特权动作通道（hostd）；不提供跨主机的远程终端。

## 2. 结构

```text
终端 anas ──unix socket /run/anas/cli/anasd.sock──▶ anasd（root）
   │   POST /terminal/v1/commands → 101，之后双向帧            │ 任务记录、排队、审计
   │                                                          ▼
   │                                    以 root 在 anasd 沙箱中运行同一个 anas 程序
   └─ anasd 不应答时：§6
浏览器 ──HTTPS──▶ anasd（/api/v1，同一个 socket 上也提供）
```

- socket 目录由 systemd 作为 anasd 的 `RuntimeDirectory=anas/cli` 创建，anasd 启动时改为
  `0750 root:anas`，socket 为 `0660 root:anas`；主机没有 `anas` 组时目录 `0700`、socket `0600`，只有
  root 能连。非 root 运行的 anasd 没有这个目录，也就没有 socket（它创建的文件本来就归安装用户）。
- 终端把命令行参数、当前目录、是否连着终端和少量环境变量发给 anasd。anasd 检查后切换协议，以 root 运行
  安装在 anasd 旁边的同一个 `anas` 程序，把输入输出原样转发。

**为什么转发同一程序，而不是逐个命令接 `/api/v1`**（2026-11-28 用户确认）：现有接口的返回格式与终端的
文本输出、`--json` 契约不一致，逐命令改写输出要动约 20 个命令，偏差风险大；转发同一程序时输出天然一致，
确认提示和交互式 Module 命令也直接可用。代价是 anasd 要自己检查参数（§4）。

## 3. 谁可以连接

anasd 用 `SO_PEERCRED` 取得连接方的 UID，不使用 token 或会话 cookie：

| 连接方 | 权限 |
| --- | --- |
| root | 全部 |
| `anas` 组成员（主组或附加组，按 `/etc/passwd`、`/etc/group` 判断） | 运行白名单命令；`/api/v1` 上等同控制台 Owner（`full` 状态） |
| 其他用户 | `403 local_peer_forbidden`，提示加入 `anas` 组或使用 sudo |

- socket 文件权限是第一道限制，进程内判断是第二道。
- `/api/v1` 路由只在 `full` 状态下以连接方代替 Owner 会话；引导、登记阶段的令牌不被代替。终端命令转发
  不依赖控制台状态，三种状态下都可用。
- `anas` 组仿照 docker 组：成员可以让 root 执行 anas 操作，等同部署管理员，但只能运行白名单命令和
  §4 允许的参数。`install.sh` 安装 root anasd 时创建 `anas` 系统组；初始化向导与 `anas doctor --install`
  检查属主是否在组内（检查项 `anas_access`），修复步骤 `usermod -aG anas <用户>` 列在计划里、确认后执行。
- 终端里的高危操作沿用命令自己的确认（输入 `y` 或目标名），不要求控制台密码。
- 任务与审计记录身份 `local:<uid>/<用户名>`、来源 `local_socket`；只读命令不产生这两种记录（见 §5）；`/api/v1/system` 的 `listener` 字段
  为 `local`。

## 4. 转发哪些命令、允许哪些参数

| 类别 | 命令 |
| --- | --- |
| 经 anasd | `plan`、`lock`、`render`、`build`、`apply`、`start`、`restart`、`stop`、`rollback`、`status`、`temp`、`deployments`、`issues`、`snapshot`、`backup`、`config`、`admin`、`credential`、`module` |
| 留在本地 | `init`（登记之前还没有执行者）、`console`、`host`、`doctor`、`version`、`help` |

anasd 运行前检查（`internal/terminalrelay/policy.go`）：

- 工作区按 CLI 的规则选出（`-w`、`ANAS_WORKSPACE`、当前目录），必须是 anasd 登记过的工作区。不是时
  anasd 不执行，终端改为以调用者身份在本进程执行：anasd 从不写那里，不会混写。
- `-c`/`--config` 与以 `/`、`./`、`../`、`~` 开头的位置参数必须在工作区内（位置参数也可以在登记的备份
  目的地内）；备份的 `--to`/`--from` 必须在登记的备份目的地内；`--root`、`--module-root`、`--cache-dir`
  这类开发者选项一律拒绝，需要时用 `sudo anas`。`--` 之后的参数原样交给 Module 命令，不做检查。
- 命令进程使用 anasd 自己的环境（包括 `ANAS_MODULE_CACHE`）和 systemd 沙箱，调用者只能传入 `LANG`、
  `LC_*`、`TERM`、`NO_COLOR`；`ANAS_WORKSPACE` 由 anasd 设为检查过的路径，`ANAS_TERMINAL_RELAY=1`
  防止它再转发回 anasd。

## 5. 运行、交互与任务

- **输出**：调用者的标准输入和标准输出都连着终端时，anasd 分配伪终端，命令看到的是终端，确认提示可用；
  终端被设为原始模式，Ctrl-C 作为按键送达，由伪终端变成 SIGINT。否则用管道，标准输出与标准错误分开转发，
  与直接执行一致；调用者收到 SIGINT 时发送中断帧，anasd 向命令的进程组发 SIGINT。
- **断开**：调用者断开时，anasd 向进程组发 SIGTERM，5 秒后 SIGKILL。退出状态原样返回；被信号结束时为
  128 加信号编号。
- **只读命令**：`status`、`deployments`、`issues`、`plan` 通过同样的身份与参数检查后立即执行，不产生任务和
  审计记录，响应中也没有 `X-Anas-Job` 头。命令无法运行时，终端直接显示原因，anasd 日志也会记录。
- **任务**：其余命令都按会修改工作区处理，包括 `config`、`module`、`backup`、`snapshot` 等命令组中的只读子
  命令。每条记为 `terminal.command` 任务并写入审计，只记录命令名与工作区，不记录参数值（可能含密码）；响应头
  `X-Anas-Job` 给出任务 ID。任务进入工作区的修改队列，由任务执行器在前面的
  修改完成后运行，等待超过 1 秒时终端会显示正在等待哪个工作区。还在排队时断开，任务被取消；控制台取消
  正在运行的任务时，命令进程被中止。
- **协议**（`internal/terminalrelay/protocol.go`）：帧由类型字节、4 字节长度和内容组成。终端发出输入、
  输入结束、窗口大小、中断；anasd 发出标准输出、标准错误和最后的退出状态。

## 6. anasd 不应答时

- 终端 socket 不存在或 anasd 不应答：root（`sudo anas`）在本进程直接执行，先在标准错误提示正在直接执行；
  用于恢复（anasd 坏了、升级中、配置错误）。
- 主机装有 anasd 但它不应答时，非 root 调用者执行白名单命令被拒绝，提示启动 anasd 或使用 sudo，避免再次
  混写文件。
- 没有安装 anasd 的主机：保持原样，以当前用户直接执行。

## 7. 文件归属

- 登记后经终端执行的命令在工作区里新建的文件归 root，权限沿用现有代码。属主在 shell 里直接读这些文件
  需要 sudo，配置与状态应通过 `anas config`、`anas status` 等命令查看。`userdata/` 由容器写入，与现在相同。
- 升级迁移：已有工作区不需要改动；之前属主创建的文件 root 照样能写。

- 例外：选择 Gopeed 时，`config set`、`apply`、`start`、`restart`、`rollback` 由 root 命令持锁，再以工作区目录
  所有者启动同一程序执行部署，与控制台一致，因为 Gopeed 拒绝以 root 部署。

## 8. 分期

1. socket 监听、UID 授权、`anas` 组、审计来源；`anas console ping` 检查终端到 anasd 的整条路径。已实现。
2. 命令转发：白名单、参数检查、伪终端与管道、中断与断开、任务与排队。已实现。
3. anasd 不应答时的直接模式与对非 root 的拒绝（§6）。已随第 2 期实现。
4. nans 隔离 VM 验收与文件归属验证；`full` 状态下的 Owner 路由需要有正式证书的测试主机。

## 9. 已确认的决定（2026-11-28）

1. 授权方式：`anas` 组，与 docker 组一致。
2. 保留只装命令行、没有 anasd 的安装方式。
3. 已登记的工作区禁止非 root 直接执行。
4. 终端里的高危操作只需命令自己的确认，不要求控制台密码。
5. 转发同一程序，不逐命令接 `/api/v1`。
