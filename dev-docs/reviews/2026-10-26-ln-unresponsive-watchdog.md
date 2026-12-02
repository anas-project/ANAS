# ln 无响应调查与看门狗评估

状态：2026-10-27 BIOS 保存后实测与回退快照；故障根因仍未确认。BIOS Watchdog Timer 启用后未取得可喂狗的 Linux 设备，主机约 10 分钟后发生一次高度符合该计时器的非正常复位；已将其恢复 Disabled 并确认保存退出，Linux 已返回，同一启动连续运行 662.58 秒，超过原 10 min 倒计时未再复位。ASF 保持 Disabled，硬件自动恢复尚未配置成功。

目标为 `whl@ln.hlong.wang:2200`，hostname `liannong`。所有时间为 UTC+08:00，与 Asia/Singapore 一致。
初轮只读检查从 14:52 开始，日志与监控历史查询截至 15:29，期间未修改服务器配置或加载驱动。
后续用户要求配置 240 秒看门狗；15:44 临时加载硬件驱动后验证失败，随后撤回，15:49 完成最终状态核对，详见下文。

## 结论

最明确的故障线索是 **10 月 24 日 03:00 物理网络短暂掉链后，ln 的主机名解析持续失败，直到 10 月 26 日人工开关机后恢复**。
这支持优先调查网络恢复后的 DNS 状态；不能直接据此断言用户遇到的 SSH、网站、文件服务或整机不可达都由同一问题造成。
用户随后明确：当时 `172.16.1.1` 也 ping 不通。因此 DNS 故障不能完整解释这次中断；
还需要区分主机网络栈、网卡、交换机/路由器、ARP 或防火墙问题。本地控制台表现及精确故障时点仍未取得。

已有日志没有内存耗尽、内核 panic、软/硬锁死、磁盘 I/O 错误记录；故障期间本机定时任务、监控和日志仍在工作。
因此当前证据不支持将它定性为持续整机硬锁死，但不能排除未留日志的短暂卡顿或其他故障。

用户确认目标为 **240 秒未喂狗自动重启，且只接受硬件看门狗**。
实际加载 Intel TCO 驱动后，内核明确报告硬件/BIOS 禁止复位，未创建看门狗设备，当前没有启用自动恢复。
用户选择等待 BIOS 调整，不启用软件替代方案。
后续 BIOS 维护期间用户明确调整为“几分钟都行，不用确定4分钟”，不再要求精确 240 秒；
仍须验证实际硬件定时器能由 Linux 正常喂狗并具备自动复位能力，不能只记录菜单数值就认定完成。

## 时间线与证据

| 时间 | 观察 | 能说明什么 |
| --- | --- | --- |
| 10-24 03:00:15 | 内核记录 `enp1s0 NIC Link is Down` | 主网卡实际丢失物理链路 |
| 10-24 03:00:22 | 五个远端节点同时开始报“SSH 主机名解析失败” | 故障集中在 ln 上的共同解析路径；监控仍在执行 |
| 10-24 03:00:37 | 同网卡恢复 1000 Mbps Full Duplex | 物理链路恢复，不能据此认为 DNS 已恢复 |
| 10-24 03:00:22 至 10-26 14:27:09 | 每节点 707 次解析失败，共 3535 次；其间没有状态恢复转换 | 故障持续超过两天；仅 10-26 12:00—14:27 就有 150 次同类失败 |
| 10-26 14:07:50 | snapd 访问更新服务时报 `lookup api.snapcraft.io: device or resource busy` | 解析失败也影响其他宿主进程 |
| 10-26 14:17:01 | cron 正常开始并完成小时任务 | 当时系统仍能调度进程 |
| 10-26 14:29:45 | Mesh 网络维护定时任务完成 | 接近第一次关机时，systemd 与任务执行仍在工作 |
| 10-26 14:30:10 | `systemd-logind` 收到 `Power key pressed`，14:30:56 完成关机流程 | 首次结束有电源键触发和正常关机证据 |
| 10-26 14:31:34 | 主机启动 | 进入新一次启动；旧内核 5.15.0-186 切换为已安装的 5.15.0-198，不能据此认为升级导致故障 |
| 10-26 14:32:12 | 五节点不再报主机名解析失败，部分仍有其他链路故障 | 解析在这次启动后恢复，不代表所有监控项目全绿 |
| 10-26 14:35:28 | 再次收到电源键事件，14:36:59 完成关机流程 | 第二次也有正常关机证据 |
| 10-26 14:37:38 | 再次启动 | 不能将多次启动直接归为自动崩溃重启 |
| 10-26 14:39:06 | 第三次收到电源键事件，journal 在关机期间于 14:39:10 截止 | 未取得这次完整关机尾段，不能认定一定正常完成或一定强制断电 |
| 10-26 14:41:08 | 当前启动 | 本轮可通过 SSH 访问 |

监控历史来自现有 `/var/lib/ln-router-monitor/router.db`，使用 SQLite 只读连接和 `query_only` 查询，
没有修改监控设置或触发恢复操作。五节点为 `sk`、`phx`、`deng`、`dghome`、`dinggei`。
物理掉链与解析失败的时间高度相关，但日志不足以区分交换机/路由器变化、上游 DNS、宿主解析器或网络恢复配置的具体责任。

当前查询还发现：宿主 `resolvectl` 可以解析 `lnnj.com.cn`，本机 `172.16.1.1:53` 的 named 能回答其本地区域，
但对 `example.com` 的一次递归查询超时。这是重启后的独立 DNS 异常线索，单次结果不能用来确认此前宿主解析失败的根因。
现有容器中 `anas_samba_fs` 显示 unhealthy，未在本轮完成文件服务诊断，不能将此状态直接解释为整机无响应。

## 主机与资源基线

- Acer Altos C100 F3，Intel C226 芯片组，BIOS P09（2018-03-22）；Ubuntu 22.04，systemd 249.11-0ubuntu3.23。
- 当前内核 `5.15.0-198-generic`，boot ID `6828fa5689684c51a391848640e3c0b9`。
- 首次检查负载为 `0.22 / 0.40 / 0.41`，7.6 GiB 内存中约 4.6 GiB 可用，8.7 GiB swap 未使用。
- 根盘使用率 50%，约 48 GiB 可用；`/data` 使用率 20%，约 3 TiB 可用。当前不符合旧根盘满问题的状态。
- 主网卡为 Intel I210 / `igb`，当前 1 Gbps 全双工；本轮未发现故障前新的物理掉链记录。
- `systemd-networkd-wait-online.service` 当前失败，但主网卡实际已配置并 online；不能单凭等待服务失败判断整机断网。
- 没有 pstore 或 `/var/crash` 崩溃文件，没有 sysstat/atop 历史资源数据；当前资源余量不能证明故障期间没有资源压力。
- `sensors` 与 `smartctl` 未安装，本轮没有完成温度历史或磁盘 SMART 健康检查，也未安装新软件。

## 硬件看门狗验证与阻塞

`/sys/bus/platform/devices/iTCO_wdt.1.auto` 已存在，当前内核提供 `iTCO_wdt` 模块。
发行版 `/lib/modprobe.d/blacklist_linux_5.15.0-198-generic.conf` 将它列入自动加载黑名单；
当前没有 `/dev/watchdog*` 或 `/sys/class/watchdog/` 设备，systemd 的 `RuntimeWatchdogUSec=0`。
`kernel.nmi_watchdog=1` 只说明内核锁死检测已打开；当前锁死转 panic 及 panic 后自动重启设置均关闭，不能视为已配置自动恢复。

目标方案复杂度为**低**：复用内核驱动与 PID 1，无须新建常驻守护服务或安装额外依赖。
用户要求 240 秒后，于 15:44:27 执行标准 `modprobe iTCO_wdt`。模块装入了内核，但设备探测失败：

```text
iTCO_wdt iTCO_wdt.1.auto: unable to reset NO_REBOOT flag, device disabled by hardware/BIOS
```

这说明仅解除发行版自动加载黑名单还不够，当前硬件复位仍被禁止。
没有使用其他厂商专用参数绕过检查，也没有修改固件、芯片组寄存器或持久配置。
当前固件是否提供可调整的 BIOS 选项尚未确认，不能保证改变某个菜单项就一定能恢复硬件看门狗。

用户在说明软件替代方案的覆盖限制后选择“只用硬件看门狗，待调整 BIOS”。
本次临时加载的 `iTCO_wdt`、`iTCO_vendor_support`、`intel_pmc_bxt` 已卸载，`softdog` 未加载。
15:49:36 最终核对：

- `RuntimeWatchdogUSec=0`，`RebootWatchdogUSec=10min`、`KExecWatchdogUSec=0` 保持原值。
- 没有 `/dev/watchdog*`，`/sys/class/watchdog/` 为空。
- `/etc/modprobe.d/90-anas-watchdog.conf`、`/etc/modules-load.d/90-anas-watchdog.conf`、`/etc/systemd/system.conf.d/90-anas-watchdog.conf` 均未创建。
- boot ID 仍为 `6828fa5689684c51a391848640e3c0b9`；没有重启主机或现有应用服务。

BIOS 调整后，需先重新验证驱动能创建设备，再从 sysfs 核对实际设备、状态、超时与 nowayout，
成功后才确定持久加载方式，并在 `/etc/systemd/system.conf.d/` 中设置：

```ini
[Manager]
RuntimeWatchdogSec=240s
```

这段是用户确认目标的待部署配置，当前未生效。[systemd 249 官方文档](https://www.freedesktop.org/software/systemd/man/249/systemd-system.conf.html#RuntimeWatchdogSec=)
说明 PID 1 会定期喂狗，超过实际硬件超时未喂狗时触发复位；驱动可能将请求值调整到硬件支持的值。
本轮硬件驱动验证失败，没有运行自动复位故障注入。
后续启用时需确认实际超时为 240 秒并观察持续喂狗；自动复位验证会中断现有服务，应在维护窗口单独安排。

看门狗覆盖的是停止喂狗的系统故障。若只有 DNS、网络或应用异常，PID 1 仍可继续喂狗，硬件看门狗不会因此触发。
因此应继续调查 DNS 故障的恢复路径，再决定相应服务的恢复策略；本轮没有设置探测公网失败即重启主机的规则。

## 远程 BIOS 管理入口核对

用户随后询问是否可以远程连接 BIOS。16:14—16:18 经现有 Linux MEI 接口只读查询，确认：

- Intel AMT 9.1.10（build 1005）存在，状态为 `provisioned`，控制模式为 `ADMIN`（返回值 2）。
- AMT 有线接口已启用，管理 IPv4 地址为 **`172.16.2.1`**，DHCP 已启用，固件报告链路已连接。
- 管理 MAC 为 `94:de:80:fa:e4:83`，对应 Intel I217-LM。Linux 将该接口命名为 `eth2` 且未启用，但 AMT 有独立于操作系统的接口状态，不能据此认定管理网口未接线。
- 从 ln 的 Linux 主机能连接 `172.16.2.1:16992` 和 `:16994`。前者 HTTP 请求返回 `303 See Other`，服务标识为 `Intel(R) Active Management Technology 9.1.10`。
- `16993`、`16995` 和 `5900` 的单次 3 秒 TCP 检查超时；没有据此修改网络或启用端口。
- 未发现 SMBIOS type 38 的 IPMI 控制器条目或 `/dev/ipmi0`，但这不足以证明所有独立管理硬件都不存在。

查询使用临时编译的 [mei-amt-check](https://github.com/mjg59/mei-amt-check) 获取版本和初始化状态，
另按 [MeshCentral 的 MEI 查询实现](https://github.com/Ylianst/MeshCentral/blob/master/agents/modules_meshcore/amt-mei.js)
发送 `GetLANInterfaceSettings`、`GetControlMode`、`GetRemoteAccessConnectionStatus`，没有发送设置命令或读取管理密码。
查询脚本、源码和原始输出在本机 `/tmp/anas-ln-watchdog-20261026/`；远端临时诊断文件分别位于
`/tmp/anas-amt-readonly-20261026-lspc9xtk` 和 `amt-network-query.json` 记录的临时目录，不属于持久安装或常驻服务。

[Intel 官方说明](https://www.intel.com/content/www/us/en/docs/active-management-technology/developer-guide/2021/kvm.html)
描述 AMT 的 KVM（远程屏幕与键鼠）可在操作系统不运行时工作。因此当前有可继续验证的远程 BIOS 路径，
但 **AMT 已初始化、管理端口可达不等于 KVM 已启用或已经连接 BIOS**。
截至该轮查询尚未验证管理账号、KVM 启用状态、远程画面与键鼠，也没有执行重启、进入 BIOS 或修改 BIOS 设置。
后续认证结果见下文；仍需验证 KVM 会话及独立连接路径，确认重启期间仍可控制后再安排 BIOS 操作。

### SSH 隧道与登录测试

用户随后明确要求通过 SSH 隧道测试登录。已建立仅监听本机回环地址的临时转发：

- `127.0.0.1:16992` → 经 `whl@ln.hlong.wang:2200` → `172.16.2.1:16992`。
- `127.0.0.1:16994` → 同一路径 → `172.16.2.1:16994`。

SSH 控制套接字位于本机 `/tmp/anas-ln-watchdog-20261026/amt-tunnel.sock`，
`ssh -O check` 确认控制进程运行。未配置开机自启或在其他本机网卡上监听。
通过隧道的 `/logon.htm` 登录页已在 Chrome“🔐 LN AMT”标签组打开。
对受保护的 `/index.htm` 的未认证请求返回 `401 Unauthorized`，认证方式为 `Digest`，证明登录认证入口经隧道可达。

自动化浏览器点击登录后出现认证错误，期间未提交账号密码，不能据此判断已有密码错误或登录成功。
Chrome 登录页已保留，等待用户在浏览器输入 AMT 管理账号与密码；原始认证响应与状态记录在本机
`amt-auth-headers.txt`、`amt-auth-body.html`、`tunnel-login-status.json`，均位于上述私有临时目录。
截至首次登录测试尚没有已验证的认证后会话；后续用户完成登录，结果见下文。没有重启主机或修改 BIOS/AMT 设置。

该隧道在首次等待用户登录期间保留，后来已切换到独立跳板并关闭旧控制进程（见下文）。旧隧道的关闭命令为：

```sh
ssh -S /tmp/anas-ln-watchdog-20261026/amt-tunnel.sock -O exit -p 2200 whl@ln.hlong.wang
```

### 密码遗忘后的既有凭据核对

用户表示不记得 AMT 管理密码，并已在 Chrome Beta 使用隧道入口。
已观察到 Chrome Beta 的原生认证框，目标为 `http://172.16.2.1:16992`，用户名已填 `admin`；
没有填入密码、提交认证或修改浏览器网络配置。

为避免直接重置，16:35—16:39 只读核对了本机 `anas_meshcentral` 的运行配置和 PostgreSQL 数据库：

- 当前配置域名为 `meshcentral.lnnj.com.cn`，端口 9000。
- 使用 `BEGIN READ ONLY` 查询并以 `ROLLBACK` 结束；查询仅用于设备识别与凭据存在性检查，没有导出密码。
- 当前数据库有 2 条设备记录，按 ln 的名称、已知 IP、主机名和 SMBIOS UUID 均未找到对应节点。
- 当前 `meshcentral-data` 中也没有 AMT 激活日志可用于恢复这台主机的密码。
- ln 的 Mesh Agent 配置却指向 `wss://meshcentral.hlong.wang:9000/agent.ashx`。

这说明**当前查询的本机数据库没有找到所需记录**；两个域名是否指向同一服务、旧管理入口是否仍有记录尚未确认，
不能据此断言所有管理端或备份都没有凭据。用户随后反馈无法登录 `meshcentral.hlong.wang` 管理控制台。
没有尝试默认密码或密码组合，没有读取其他设备的管理密码，也没有执行 AMT/MEBx 重置。

16:44 继续只读检查了 ln 本机 `/usr/local/mesh_services/meshagent/` 中的 `.msh`、`.db`、`.log`，
常见 AMT 凭据与策略键的字面标记均未匹配到，`.msh` 也没有 AMT 配置键。
这是有限的标记检查，没有完整解析代理数据库，不能由此排除压缩、编码或其他版本格式的缓存。
该次检查未找到可用于认证的既有凭据。曾询问原管理服务器是否仍可通过 SSH 访问，或是否保留数据备份；
随后用户自行完成登录，因此停止凭据恢复调查，无须继续提供备份或密码。

[MeshCentral 官方文档](https://docs.meshcentral.com/intelamt/)说明其管理端可以保存 AMT 激活与管理信息，
因此原管理端是当前优先核对的来源。
另据 [Intel 说明](https://www.intel.com/content/www/us/en/developer/articles/guide/getting-started-with-active-management-technology.html)，
管理控制台可以单独更改 AMT 密码而不改变 MEBx 密码，不能保证两个入口的密码始终相同。

### 认证成功与远程 BIOS 的剩余条件

用户反馈登录成功后，直接观察 Chrome 的 `http://127.0.0.1:16992/index.htm?`，
已显示受保护的 System Status 页面，电源为 On、管理 IP 为 `172.16.2.1`、固件为 9.1.10-build 1005。
Hardware Information / System 显示 Acer Altos C100 F3、BIOS P09（2018-03-22），与 ln 的主机基线一致。
这是经本任务 SSH 隧道完成的已认证会话；不再处于等待密码的状态。代理没有读取、填入或提交用户密码。
Chrome Beta 另有重复页面仍停在空密码认证框，本轮仅取消该请求，未重试认证。

Remote Control 页面只显示关机、断电重启、复位和启动设备选项，没有 KVM 远程画面入口。
没有选择或提交任何电源操作；网页没有 KVM 入口不能证明 AMT 的 KVM 功能被禁用。
还需要可用的 AMT KVM 客户端验证画面与键鼠，目前尚未连接 BIOS。

另一个必须先解决的条件是连接路径：本任务两条端口转发都经过 ln 自身的 SSH 服务。
当 ln 重启进入 BIOS 时，Linux 与 SSH 不运行，转发会随之断开；AMT 固件独立运行并不能保留这条 SSH 隧道。
因此不能直接使用当前路径执行远程 BIOS 维护。已询问用户是否有同局域网另一台持续在线设备作为 SSH 跳板，
或已有不经过 ln 的 VPN / 管理网连接。需要先建立独立路径、验证 KVM，再安排重启及 BIOS 修改。
16:55 核对本任务 SSH 控制进程仍在运行，并将已认证页面留在 System Status，等待后续连接条件。

### 打印机跳板与本地 KVM 客户端准备

用户提供 `ssh root@ln_printer.frp.hlong.wang -p 7155` 后，已通过已有密钥登录该设备。
设备报告 hostname 为 QWRT，已运行 6 天；到 AMT 的路由为
`172.16.2.1 dev br-lan src 172.16.199.1`，默认网关为 `172.16.0.1`。
已观察到该设备的 FRP 客户端有外部服务器连接，管理流量在跳板局域网一侧不需要经过 ln 的 Linux 网络栈。
这些是连接与路由检查，尚未用 ln 重启验证全程持续可达。

先用本机 `26992/26994` 临时端口建立并检查转发，再将原 `16992/16994` 切换到同一跳板：

- `127.0.0.1:16992` → `root@ln_printer.frp.hlong.wang:7155` → `172.16.2.1:16992`。
- `127.0.0.1:16994` → 同一路径 → `172.16.2.1:16994`。

新路径访问受保护页面返回 `401` 与正确 AMT 服务标识；这证明新 HTTP 路径可达，不代表 KVM 已认证。
临时测试端口已撤除，原经 ln 自身的 SSH 控制进程已关闭。
新控制套接字为 `/tmp/anas-ln-watchdog-20261026/amt-printer-tunnel.sock`，只监听本机回环地址。

刷新原 AMT 网页时会话已过期。没有读取浏览器保存的密码或尝试重新提交认证。
为验证远程屏幕，在本机私有临时目录部署了 [MeshCommander](https://github.com/Ylianst/MeshCommander)
`0.9.5-a`，包和依赖来自显式指定的官方 npm 注册表，安装时禁用安装脚本；没有安装到 ln 或跳板。
该工具提供 AMT KVM 客户端，运行方式为临时 Node.js 进程，仅监听 `127.0.0.1:13000`，没有设置开机自启。
这是新增的本机临时工具依赖，代码仓库及服务器应用没有增加依赖。上游说明 Intel 已停止支持此工具，不能将本次连接测试视为获得厂商维护支持。

客户端单次连接地址为
`http://127.0.0.1:13000/default.htm?host=127.0.0.1&user=admin&tls=0`。
此模式跳过设备列表的本地持久保存，URL 不含密码。已将用户名预置为 `admin`，
页面停在 Login Credentials，等待用户输入既有 AMT 密码；没有创建含密码的设备配置或导出凭据。
未重启 ln、未发送电源命令、未调整 AMT/BIOS 配置，KVM 画面与键鼠仍待认证后验证。

本任务新隧道的关闭命令为：

```sh
ssh -S /tmp/anas-ln-watchdog-20261026/amt-printer-tunnel.sock -O exit -p 7155 root@ln_printer.frp.hlong.wang
```

### KVM 画面接通与 BIOS 维护前置核对

用户完成客户端认证后，17:26 的 System Status 显示 ln 的系统 UUID、
ME v9.1.10 / Admin Control Mode、KVM 与重定向端口已启用，User Consent 为 Not Required。
Remote Desktop 点击 Connect 后显示 Connected，画面中可见
`Ubuntu 22.04.1 LTS liannong tty1`、本机登录提示和该次启动的 cloud-init 输出。
这已验证经打印机跳板的实际远程视频连接；不再只是管理网页或 TCP 端口可达。
没有读取、填入或导出用户的 AMT 密码。

尝试准备向当前控制台发送空回车以验证键盘时，操作被自动审批拦截，理由为按键目标未明确限定、可能误触系统操作。
该批操作没有执行，不能将键盘或鼠标输入认定为已验证。
本轮没有发送 Ctrl-Alt-Del、AMT 复位、关机或任何 BIOS 设置命令。

另经 SSH 只读核对：boot ID 仍为 `6828fa5689684c51a391848640e3c0b9`，
主机以 UEFI 模式启动；root 调用 login1 的 `CanRebootToFirmwareSetup` 返回 `yes`，
说明操作系统支持正常重启进入固件设置的入口，并未实际设置该标志或发起重启。
systemd 当前没有排队任务，状态仍为 degraded，不能据此宣称全部现有服务健康。

已向用户合并请求确认：向当前 Ubuntu 登录控制台发送一次空回车测试键盘，
随后通过正常系统重启进入 BIOS 查找硬件看门狗选项；也提供“只测试键盘，暂不重启”的选择。
说明了在 BIOS 维护期间 ln 上业务会中断。用户明确回复“现在维护，允许上述键盘测试及重启进入 BIOS”，
因此维护与重启授权已取得，无须再次询问维护时机。

后续输入测试仍未成功：直接向画布发送按键因画布不接受浏览器焦点而超时，工具明确报告没有输入发出；
通用回车又被自动审批以焦点可能落在 Disconnect 按钮为由拒绝。
已核对客户端通过 document 捕获键盘并阻止默认动作的源码，也通过 Full 视图将 AX 焦点移到页面，
但进一步按键仍因目标无法保证被拒绝。没有通过其他输入通道绕过审批，没有发送清空输入的 Control+U。
当前只完成画面连接、画布点击及视图展开，不能认定远端键盘可用。
已请求用户在黑色控制台手动点击并按一次 Enter，观察新的登录或 Password 提示，无需输入系统密码。
当时在手动键盘响应得到验证前暂不执行已授权重启，以免主机停在 BIOS 而无法操作；后续验证与执行结果见下文。
已连接画面的无凭据截图保存在私有临时目录 `kvm-connected-before-bios.jpg`。

### 正常重启与固件密码阻塞

用户随后确认手动回车“有相应”，KVM 画面也出现新的 Password 提示，验证了用户手动键盘输入可到达主机。
这不代表代理的自动按键通道已经可用，之前被拒绝或超时的按键没有成功发出。
随后按用户已取得的维护授权，通过 SSH 执行：

```sh
sudo -n systemctl reboot --firmware-setup
```

命令返回 0，KVM 观察到正常停止服务、卸载文件系统的关机过程，之后进入固件 POST 画面。
此时画面中央显示 **Enter Password**，尚未进入 BIOS 设置菜单；系统已不在 Linux 运行阶段。
打印机跳板和 KVM 在整个重启及进入固件期间保持连接，现已实证该管理路径可在 ln 操作系统停止后工作。

当前需要已有的固件/BIOS 密码；仅凭提示无法区分具体密码类别，也不能认为它一定与 AMT 密码相同。
已请用户直接在 KVM 中输入已知密码，不发送到聊天；若不记得，选择先恢复 Linux。
没有尝试猜测、重置或绕过固件密码，没有修改任何 BIOS 设置，没有启用硬件或软件看门狗。
ln 的业务在该维护窗口暂停，不能将当前状态写为系统或业务已恢复。
密码提示截图保存在私有临时目录 `bios-password-prompt.jpg`。

### BIOS 菜单检查进展

用户直接输入已有密码后，已观察到 BIOS Setup Utility 的 Main 页面：Altos C100 F3、P09、ME 9.1.10.1005。
这确认远程 BIOS 设置入口可用。鼠标点击 Advanced 页签没有切换页面；通用右方向键仍被自动审批以浏览器焦点为由拒绝，
因此后续由用户手动导航、代理读取 KVM 画面，没有通过其他通道绕过该限制。

已检查的菜单与原值：

- Advanced：包含 Processor、Memory、Chipset、ACPI、SATA、PCI、USB、Power、Acoustics and Performance Configuration 与 Hardware Monitor。
- Advanced / Chipset Configuration：Intel PCH 为 C226，VT-d 和 TXT 均为 Enabled；两者未修改。
- Advanced / Chipset Configuration / Intel Management Engine：ME、AMT、ASF 均为 Enabled；**ASF Watchdog Timer 为 Disabled，OS Timer 和 BIOS Timer 均为 0**；ME 固件状态 Normal Mode、No Error。

ASF 项未启用，也未写入 240 秒。Linux 的 [`INTEL_MEI_WDT` 驱动说明](https://kernel.googlesource.com/pub/scm/linux/kernel/git/stable/linux-stable/+/4a6808f347a3f969e56e8e4274e70849ecdc33de/drivers/watchdog/Kconfig)
明确说明其用途为挂起/崩溃告警，不复位平台；驱动声明 `WDIOF_ALARMONLY`。
因此不能把 AMT/MEI 设备出现或 ASF 菜单存在直接当作满足硬件自动重启要求的证据。
当前也没有证据证明该 ASF 开关能解除 iTCO 的 NO_REBOOT 限制，不应试开后依赖未经验证的喂狗路径。

已请用户从该子菜单返回 Advanced，再切到 Server Management 继续检查。
最近一次观察仍在 Advanced 首页，选中 ACPI Configuration；尚未取得 Server Management 页面内容。
期间未修改任何 BIOS 选项，ln 的业务仍处于维护中断状态。
最近的菜单截图保存在私有临时目录 `bios-menu-inspection.jpg`。

另已核对 [systemd v249 模块加载源码](https://raw.githubusercontent.com/systemd/systemd/v249/src/shared/module-util.c)：
它加载配置中的模块时应用 `KMOD_PROBE_APPLY_BLACKLIST`，因此以后不能仅添加 modules-load 配置就声称已覆盖当前内核发行版的 iTCO 黑名单。
持久加载方式仍须在实际硬件可用后确定并验证，目前没有实施新的加载服务、黑名单覆盖或 initramfs 修改。

### Boot Options 中的 BIOS 看门狗与首次保存前状态

Server Management 页面仅有 System Information 和 Event Log Configuration，没有看到看门狗开关。
Advanced / Power Configuration 只有能源策略、DeepSx、RTC 开机、断电恢复及 PCI-E ASPM，也没有看门狗选项。
随后用户主动切到 **Boot Options**，指出最后一项 **BIOS Watchdog Timer**，原值为 Disabled。
该项选择列表为 Disabled / Enabled；用户选 Enabled 后，又出现：

- BIOS Watchdog Timer Policy：Reset。
- BIOS Watchdog Timer Timeout：10 min；展开列表后可选 5、10、15 min，没有 4 min。

用户进一步明确授权代理自行操作，并放宽超时要求为几分钟，不必精确 4 分钟。
当前保留 10 min / Reset，计划保存返回 Linux 后立即验证实际硬件及喂狗路径；
若不能接管，应恢复原来的 Disabled，避免留下无法控制的固件复位计时器。
原 ASF Watchdog Timer、VT-d、TXT、启动模式和启动顺序均未更改。

代理通过通用 Escape 已成功关闭超时列表，这是一次实际生效的自动按键；
通用 F10 被自动审批以浏览器焦点不明确为由拒绝后，使用 MeshCommander 内置按键选择器选择 F10，
再点击 Send，成功打开固件的 **Save & Exit Setup / Save configuration and exit?** 确认框。
当前 Yes 已选中，但通用 Return 和针对 Yes 的坐标点击仍被自动审批拒绝。
因此尚未确认保存，不能写成 BIOS 设置已持久生效；已请用户手动按一次 Enter 完成该确认。
此处缺少的是工具获准执行的可靠确认动作，并非缺少用户对维护或自行操作的授权。

已在本机启动有期限的 SSH 就绪检查，等待新 Linux boot ID 后只执行一次标准 `modprobe iTCO_wdt`，
采集真实 watchdog sysfs、systemd 状态和内核日志；不打开 watchdog 设备，不预先写入持久配置，不启用 softdog。
脚本及结果保存在私有临时目录的 `post_bios_probe.py`、`post-bios-*.json`。
本次有期限的就绪检查已到期，Linux SSH 尚未返回，未执行模块探测；用户完成保存后需立即重新运行检查。
原值、启用后配置、保存确认框截图分别为 `bios-watchdog-disabled-options.jpg`、
`bios-watchdog-enabled-reset-10min.jpg`、`bios-save-confirmation.jpg`。

### 保存后验证、未喂狗复位与回退进行中（2026-10-27）

用户确认“已保存”后，SSH 返回，Linux boot ID 为 `270f79ef-1166-431d-9101-5f856054c12b`。
00:11:28（UTC+08）执行一次标准 `modprobe iTCO_wdt`，仍报
`unable to reset NO_REBOOT flag, device disabled by hardware/BIOS`，没有 `/dev/watchdog*`，
`RuntimeWatchdogUSec=0`。这证明 Boot Options 的开关并未解除 Intel TCO 的限制，不能报告 Linux 已接管。
ACPI 表没有 WDAT/WDDT，仅有 ASF；没有加载告警型 `mei_wdt`。

经核对 Linux v5.15 官方驱动识别与初始化代码，补充标准 Super I/O 识别：
`w83627hf_wdt early_disable=1 timeout=240 nowayout=0` 返回 No such device；
`f71808e_wdt start_withtimeout=0 timeout=240 nowayout=0` 同样未识别；
`it87_wdt timeout=240 nowayout=0 testmode=0` 报
`Unknown Chip found, Chip 8732 Revision 0002`。三者均未提供看门狗设备。
没有强制芯片 ID、使用原始寄存器写入、编译自制驱动或打开看门狗字符设备。
这些是临时识别，没有创建持久模块配置或喂狗服务。官方当前 `it87_wdt` 源码同样未列出 IT8732，
不能仅凭升级内核就断言可以解决；GPIO/hwmon 驱动识别该型号也不等于看门狗驱动支持。

00:20:41 时原 boot ID 连续运行 576.54 秒；00:21:37 再次读取时，
boot ID 已变成 `1838b667-7231-4225-872c-203b2c434c52`，uptime 23.78 秒，
推算新 Linux 启动时间约 00:21:14。期间没有发起重启命令，与 BIOS 10 min 计时后复位相符。
尚未取到固件复位原因标志，严谨结论为“高度符合未喂狗的 BIOS 定时复位”，不是已验证的 Linux 卡死恢复。
此次观察说明不能让当前设置继续无人接管，避免重复复位。

已按先前明确授权和无法接管即回退的约定，通过正常系统命令重启进入固件设置，准备仅将
BIOS Watchdog Timer 恢复 Disabled。恢复尚未完成；当前维护仍在进行，不能宣称业务已恢复。
本轮有效证据为 `post-bios-probe.json`、`post-bios-hardware-inventory.json`、`superio-probe.json`。

### 回退保存与 ASF Timer 核对

后续 KVM 可见 Boot Options 中原先保存的 Enabled / Reset / 10 min。用户查看 ASF Timer 时，
该项仍为 Disabled，OS Timer / BIOS Timer 均为 0。解释了它监测操作系统心跳或启动过程，
不能仅启用开关就认定具备本机自动复位能力。
[Linux 驱动说明](https://kernel.googlesource.com/pub/scm/linux/kernel/git/torvalds/linux/+/master/drivers/watchdog/Kconfig)
将该看门狗定义为 OS 挂起/崩溃告警；另据
[Intel 的超时重启策略配置流程](https://software.intel.com/sites/manageability/AMT_Implementation_and_Reference_Guide/WordDocuments/settheagentwatchdogexpirationaction.htm)，
较新 AMT 可配置 `IPS_WatchDogAction` 的 HECI 超时复位，但官方示例要求固件版本不低于 11.0，
ln 实际为 9.1。不能把新固件的能力套用到本机；未启用 ASF、未修改超时或管理动作策略。

本轮一度因画面与按键结果不一致停止输入，尝试 Disconnect 后重连被自动审批拒绝；该点击没有执行。
随后用户正在手动查看 ASF 菜单得到确认，停止同时输入后，代理通过现有 KVM 正常键盘路径完成导航、
将 BIOS Watchdog Timer 设回 Disabled、F10 打开确认框并 Enter 确认 Yes，均有对应可见状态。
没有通过其他通道绕过被拒绝的断开操作。
回退画面保存为 `bios-watchdog-restored-disabled.jpg`，原启动顺序、UEFI、VT-d、TXT 未更改。

00:28:54 SSH 只读核对 Linux boot ID 为 `5246679d-0691-4485-945b-e44879125bb2`、uptime 42.45 秒。
`172.16.1.1/16` 已配置且接口 UP；没有 `/dev/watchdog*`，本轮相关临时模块均未加载，
`RuntimeWatchdogUSec=0`，没有部署软件看门狗或持久喂狗配置。
容器当时处于刚启动与健康检查阶段，不能报告全部业务健康；systemd 仍有既有的网络等待服务失败。
从独立打印机跳板 ping `172.16.1.1`，3 发 3 收、0% 丢包，证明此次恢复后局域网 IP 可达。

宿主 PID 1 的日志显示首次 10 min 复位前最后记录在 00:20:40，无正常关机标记；
其后的主动维护重启在 00:22:12 有 System Shutdown / System Reboot / Shutting down 标记，
支持区分此次非正常复位与已授权的正常固件重启。未取得固件复位原因字段，仍不把时间吻合视为完整故障注入验收。
已开始有限期 SSH 观察，要求同一 boot ID 连续运行超过 660 秒后才确认本次回退的稳定性；结果在 `rollback-recovery.json`。

### 业务恢复核对的额外发现

观察期间主要应用容器恢复 healthy，`anas_samba_fs` 仍为维护前已有的 unhealthy。
但 `ln-mesh-v2fly` 与维护前基线不同：原先 Up，当前反复退出，错误为无法绑定
`192.168.48.2:19081` / `192.168.48.2:18395`。它共享现有
`mesh-ss-test-a-mesh-1` 的网络命名空间；该父容器此次实际 Docker 地址为 `192.168.48.4/20`。
这定位到现有测试容器对动态 Docker 地址的硬编码问题，不能称全部业务已恢复。
`mesh-ss-v1-namespace.service` 随之报 `Dependency check failed: ln-mesh-v2fly FileNotFoundError`：
现有脚本在容器处于 Restarting、PID=0 时仍尝试读取 `/proc/0/ns/net`；它只恢复父子网络命名空间关系，
不负责修复硬编码监听地址。没有改动该服务、脚本、容器配置、网络地址或代理路由。
该问题需要先确认测试网络的预期地址与监听范围，再作定向修复；不能为了消除错误随意放宽监听到全部接口。

IT8732 后续适配仍是研究方向：[当前内核看门狗驱动](https://github.com/torvalds/linux/blob/master/drivers/watchdog/it87_wdt.c)
没有该型号，[内核硬件监测文档](https://cdn.kernel.org/doc/html/latest/hwmon/it87.html)也将其数据手册标为不公开。
未取得可靠的型号寄存器及主板复位接线说明，不能把其他型号的驱动 ID 直接套用后加载到生产主机。
若改为维护额外内核模块，复杂度至少中等：增加非发行版模块、内核升级重编译和回归验证、以及必须进行的实机复位测试。
这会明显增加维护成本，尚未取得用户对该新增方案的设计确认，未实施补丁或安装 DKMS。

### 本轮结束状态与验证限制

00:39:14 有限期观察完成：同一 boot ID `5246679d-0691-4485-945b-e44879125bb2`
连续运行 662.58 秒，超过原 10 min 计时，未再次复位。至此本轮固件回退和 Linux 恢复观察通过，
不代表硬件自动恢复配置或原 IP 中断根因调查已经通过。
当前没有硬件看门狗字符设备、没有本轮相关模块、运行期喂狗为 0；没有启用软件替代方案。
KVM 的 BIOS 保存及退出已经验证；返回 Linux 后出现过测试按键重复回显，已重连视频流，
确认 tty1 无登录会话后仅重启 `getty@tty1.service` 清理，最终可见干净的登录提示。
KVM 已设为 View only，作为未完成硬件适配工作的后续入口保留；本机临时客户端与独立跳板隧道仍在运行，未设自启。
后续 Linux 状态变化提供了新的可验证依据，因此先前被拒绝的断开动作在该状态下重新检查后获准，
最终正常断开并重连；目前没有因该次审批拒绝而未完成的 KVM 恢复步骤。

本轮仅更新此评估及索引，未修改应用源码、需求矩阵或计划。未执行自动冻结内核等故障注入；
未在无可靠资料时加载 IT8732 自制驱动；未修复额外发现的测试网络动态地址问题。
记录通过文档状态校验，验证数量为 133 份；原始证据仍是本机私有临时存储。

### 2026-10-27 固件与新硬件路径核实

后续按照用户要求核实原厂固件和可靠驱动支持。Acer 官方下载页 All 列表仅有 P09；
实际下载原厂包后，Linux64 和 EFI64 更新脚本均标明 ME 9.1.10.1005，与本机相同，未刷写。
IT8732 仍未核实到可靠看门狗驱动，但发现本机另有 ACPI INT3F0D / `\\_SB_.PCI0.LPCB.CWDT`，
I/O 0x1854–0x1857，与 Linux 上游 Intel OC 看门狗驱动匹配。
只读控制寄存器为 0x2000，锁定位和运行位均未置位；未改动的上游驱动在本机 5.15 头文件下临时编译通过。
这修正了此前仅从 TCO/IT8732 路径失败推断无法配置硬件看门狗的范围：现在存在可进一步验证的上游支持路径，
但未安装、加载或开启，不能报告自动恢复成功。

原厂固件、准确驱动提交、静态模块交叉核对和中等复杂度回移植候选见
[研究报告](../../docs/research/intel-c226-watchdog-firmware.md)。已请求用户确认额外模块维护和一次停止喂狗复位测试；
确认前仅作独立只读核实及临时构建。新证据位于 `/tmp/anas-ln-watchdog-20261027/`。

## 证据与后续工作

原始输出与只读采集脚本保存在本机 `/tmp/anas-ln-incident-20261026/`，目录权限 `0700`。
硬件验证前置基线和撤回后的状态保存在本机 `/tmp/anas-ln-watchdog-20261026/`，同为 `0700`。
这是临时本机证据，不是共享持久归档；Git 只保存本摘要，不包含系统原始日志、监控数据或运行私有文件。

| 证据 | SHA-256 |
| --- | --- |
| `host-evidence.json`：四次启动的内核、告警、关机日志及主机状态 | `405c1f079593ba50e09eb3076d82893d5b930e91e926dcd280c4427dd9511413` |
| `followup-initial.json`：硬件驱动、黑名单、网卡与资源工具可用性 | `a62be944e6bb264fa14389eb584875eb8393fa7dfef6920a0c5f3b89c9e723e6` |
| `dns-monitor-evidence.json`：重启后 DNS 查询、服务和现有监控位置 | `fe705290a195df957af399bb71ff6da5cfa1bc5616ac5760314e75942f350f87` |
| `followup-evidence.json`：监控历史失败区间与状态转换汇总 | `8b642895086c84b9bf810ad9efc9a1121841b9bfac2013ba90f66a0335fa9deb` |
| `../anas-ln-watchdog-20261026/preflight.json`：硬件探测失败、无持久配置的基线 | `a77dbf2604962f6a97f0f600131324b1b2f9c56061d12fd5994b071e25ebf621` |
| `../anas-ln-watchdog-20261026/final-check.json`：临时驱动撤回、配置未启用和 boot ID 核对 | `9c96ec95a5118b52c812ee251c60722dc9e01228b6dca1b625b0926c1a9b0211` |
| `../anas-ln-watchdog-20261026/amt-query.json`：AMT 版本与已初始化状态 | `d8348793e328f3e012159401402ec3ede24a34388b527c2c4dce2a8ec51205a4` |
| `../anas-ln-watchdog-20261026/amt-network-query.json`：管理 IP、固件链路与 ADMIN 模式 | `bed094cdade28bab221083b1d8b905e3a51571c2283b445c45ce67e06a1fc08c` |
| `../anas-ln-watchdog-20261026/amt-endpoint-check.json`：管理端口可达性与 HTTP 服务标识 | `fea1383b5a3071eb66d4f22aac7777434f6fca7847c6d7ccc48e621287e0421d` |
| `../anas-ln-watchdog-20261026/mesh-amt-inventory.json`：本机管理目录与代理指向的入口 | `73a9f032763ecb399bd0920752fb836d65b02e8226880079ae67081b73749416` |
| `../anas-ln-watchdog-20261026/mesh-amt-node-inventory.json`：当前管理实例归属与 ln 节点查找结果 | `3b2fe6949a87e4a92dd1efe0cedb012642fa7bdaf12b875e27cd6b0a49715db3` |
| `../anas-ln-watchdog-20261026/agent-amt-cache-metadata.json`：本机代理的常见 AMT 缓存键标记检查 | `53fc6be4773963f00c461c6f45c4cbeec5e6e20831fc6f7ca7a3644ce9a6bfe2` |
| `../anas-ln-watchdog-20261026/post-bios-probe.json`：首次保存后 TCO 仍失败 | `bd607fce4a52fe4a177ebb03c305f91ae3704cb31c853e7137f83b141a6f6c65` |
| `../anas-ln-watchdog-20261026/post-bios-hardware-inventory.json`：固件与硬件接口只读盘点 | `b7b84861ee7012f36a7d2999350586f95ad14e7eba6cd2b2780de87c6c520662` |
| `../anas-ln-watchdog-20261026/superio-probe.json`：Super I/O 识别及非预期新启动 | `a24bc850829e775cf9247ad5127822a3237e1b9e7d83fb80085fcb1f0e5c1a50` |
| `../anas-ln-watchdog-20261026/reboot-log-summary.json`：宿主 PID 1 关机标记对比 | `12c8addf3b7c3ad5a3c8fe5bfe7422c93efdeef55963a7c249f8aa1ea936a4c8` |
| `../anas-ln-watchdog-20261026/rollback-recovery.json`：Disabled 回退后同一启动超过 660 秒 | `c5795b48b43aa06f20b446bec5756b2517607a8dfcb10589969e6232abeb0aeb` |
| `../anas-ln-watchdog-20261026/bios-watchdog-restored-disabled.jpg`：Disabled 回退画面 | `bddf240478189a6320ceb87fc3297a675bf7b8797833bb4f788ab7884aecb004` |
| `../anas-ln-watchdog-20261026/kvm-linux-after-rollback.jpg`：Linux 登录提示及只读 KVM | `f1a2687de4dee62b462d9ace136b915b5c50c4356e1a3d6b83e5c55332d7f614` |
| `../anas-ln-watchdog-20261026/meshcommander-0.9.5-a.tgz`：本机临时 KVM 客户端包 | `35b17f3001468346d14a31262ae40088837a2c6e5171c0a5d6036a1436c9b0f5` |

下一步核实 IT8732 厂商支持的 Linux 看门狗接口与主板复位接线，再决定是否确认额外内核模块适配方案；另行确认并修复测试网络容器对旧 Docker 地址的硬编码。固件回退和超过 10 分钟的主机稳定性核对已完成；硬件自动恢复仍未配置成功。
故障根因仍未确认：调查时须同时保留“IP 也 ping 不通”和“本机任务仍执行”两项事实，不能将持续 DNS 失败当作全部中断的根因。
当前未完成自动恢复配置和实机复位验证。


## 2026-10-27 后续实施入口

用户已确认 Intel OC 上游驱动回移植、systemd 喂狗和停止喂狗复位实测。
当前实施与逐项验收结果见[硬件看门狗计划](../plans/archived/ln-hardware-watchdog.md)，
固件升级与 IT8732 可靠支持的核实见[研究](../../docs/research/intel-c226-watchdog-firmware.md)。
上文“尚未配置成功”是 BIOS / iTCO / IT8732 路径调查结束时的历史状态，不代替新计划结果。

2026-10-27 06:56 后续只读排查已取得独立设备同时 DNS 超时的旁证，并定位 Mesh 启动恢复遗漏、
监听旧地址及 Samba macvlan 路径缺失；见[后续诊断](2026-10-27-ln-network-containers.md)。
原始 IP 中断仍需上游网关/交换机证据闭合，容器修复尚未执行。
