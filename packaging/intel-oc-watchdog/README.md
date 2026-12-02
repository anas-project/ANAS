# ln Intel OC 硬件看门狗

这是 Acer Altos C100 F3 / P09 / Linux 5.15 的宿主维护模块，不属于 ANAS 业务程序。
基于 Linux `b152ca999c5f11fefdd156a1182e022fa22ebed3` 的
[`intel_oc_wdt.c`](https://github.com/torvalds/linux/blob/b152ca999c5f11fefdd156a1182e022fa22ebed3/drivers/watchdog/intel_oc_wdt.c)。
保留上游寄存器操作；回移植仅修正参数描述、记录 probe 成功结果，并为旧固件新增枚举入口。

旧固件将 `INT3F0D` 同时声明为 `PNP0C02`，Linux 5.15 因而把它放在 PnP 总线上。
适配只接受 DMI 产品名 `Altos C100 F3`、ACPI `INT3F0D`、活动 PnP 节点及一个有效的 4 字节 I/O 资源。
资源地址来自固件，不使用固定端口、不解绑 PnP system，也不绕过正常资源申请。
驱动初始化成功不启动原先停止的计时器；打开 `/dev/watchdog0` 才启动。

## 安装和维护

依赖目标内核头文件、make、GCC 和发行版 DKMS。DKMS 在新内核安装时尝试重编译，
仍须在重启前检查构建成功，重启后核对绑定及喂狗。不要仅凭 DKMS 构建结果确认硬件验收。
这个机型限制的模块不能与新内核原生 `intel_oc_wdt` 同时注册同名 platform 驱动；
采用新内核原生驱动之前先移除回移植，并重新验证其旧固件枚举。

在目标主机将本目录的 C 源码、Makefile 和 dkms.conf 放入
`/usr/src/intel-oc-wdt-ln-0.1.0/` 后，以 root 执行：

```sh
dkms add -m intel-oc-wdt-ln -v 0.1.0
dkms build -m intel-oc-wdt-ln -v 0.1.0 -k "$(uname -r)"
dkms install -m intel-oc-wdt-ln -v 0.1.0 -k "$(uname -r)"
```

安装配置：

| 文件 | 内容 |
| --- | --- |
| `/etc/modprobe.d/intel-oc-wdt-ln.conf` | `options intel_oc_wdt_ln heartbeat=300 nowayout=0` |
| `/etc/modules-load.d/intel-oc-wdt-ln.conf` | `intel_oc_wdt_ln` |
| `/etc/systemd/system.conf.d/60-ln-hardware-watchdog.conf` | `[Manager]`、`WatchdogDevice=/dev/watchdog0`、`RuntimeWatchdogSec=300s`，分别一行 |

执行 `modprobe intel_oc_wdt_ln` 和 `systemctl daemon-reexec` 使现有 PID 1 接管。
BIOS Boot Options 的 BIOS Watchdog Timer 保持 Disabled，ASF Timer 保持 Disabled；
本模块可直接控制 OS 运行期的 Intel OC 硬件计时器，不依赖另一个未被 OS 喂养的固件启动计时器。
`nowayout=0` 允许受控维护停止；未使用 softdog。

正常检查不打开设备，避免与 PID 1 抢占：

```sh
dkms status
modinfo -n intel_oc_wdt_ln
cat /sys/class/watchdog/watchdog0/{identity,state,timeout,nowayout,bootstatus}
systemctl show -p RuntimeWatchdogUSec
ls -l /proc/1/fd | grep watchdog
journalctl -b -k | grep -E 'intel_oc_wdt|watchdog'
```

应看到 `intel_oc_wdt`、`active`、`300`、PID 1 持有 `/dev/watchdog0`；
同一启动 ID 下持续运行超过 300 秒才构成基本的持续喂狗证据。
仅网络断开、应用挂起而 PID 1 仍正常时，这个看门狗会继续被喂养。
驱动没有剩余时间读取接口；不能把缺少 `timeleft` 读数判成计时器故障。

## 真实主机验证

测试程序 `watchdog-check.c` 使用标准 watchdog ioctl。先在未被 PID 1 持有设备时执行：

```sh
gcc -Wall -Wextra -Werror -O2 watchdog-check.c -o /tmp/watchdog-check
/tmp/watchdog-check --check
```

`--check` 设置 300 秒、喂狗并受控停止。`--expire` **会导致真实硬件复位和业务中断**；
只在明确维护授权和独立 AMT/KVM 可用时运行。它持有文件但不再喂狗；SIGTERM/SIGINT 可受控取消。

复位测试前，将 `[Manager]`、`RuntimeWatchdogSec=0`、`RebootWatchdogSec=0` 分行写入
`/run/systemd/system.conf.d/zz-ln-watchdog-fault-test.conf`，执行 `systemctl daemon-reexec`。
确认设备 inactive、PID 1 已释放它，再用临时 systemd 单元运行 `/tmp/watchdog-check --expire`。
先 `sync`，记录最后一次喂狗的时间、启动 ID、独立跳板的网络观察及 KVM 画面。
不要使用停止整个 PID 1、内核崩溃或强制重启命令代替停止喂狗验证。
`/run` 的测试覆盖会在重启时消失，持久配置应自动恢复 PID 1 喂狗。

若超时后没有复位，停止测试单元，确认设备已停止，删除该临时覆盖并 daemon-reexec 恢复喂狗。
复位成功仍须核对新启动 ID、自动加载、PID 1 设备持有及超过一个超时周期的稳定运行。
硬件复位原因位可能被固件提前清除；记录原始值，不虚构 `CARDRESET` 证据。

## 回退

先移走 `/etc/systemd/system.conf.d/60-ln-hardware-watchdog.conf`，清除本次 `/run` 测试覆盖，
daemon-reexec，确认设备 inactive 且 PID 1 不再持有。再移走本模块的 modules-load 和 modprobe 配置，
执行 `modprobe -r intel_oc_wdt_ln`、`dkms remove -m intel-oc-wdt-ln -v 0.1.0 --all`。
保留源码和证据，复核业务与主机稳定性。不要在看门狗仍活动时强制卸载模块。

需求和逐项验收结果见 [计划](../../dev-docs/plans/archived/ln-hardware-watchdog.md)。
