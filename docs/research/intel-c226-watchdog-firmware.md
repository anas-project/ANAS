---
doc_type: research
status: current
created: 2026-10-27
updated: 2026-10-27
evidence_as_of: 2026-10-27
---

# Intel C226 硬件看门狗与固件升级核实

本文供维护 Acer Altos C100 F3 / Intel C226 平台的人员判断固件升级和 Linux 硬件看门狗路径。
结论是：**原厂当前公开固件仍为 P09 / ME 9.1.10.1005；IT8732 没有核实到可直接采用的看门狗驱动；
本次发现的 Intel OC 看门狗具有上游驱动依据，已采用现有内核上的小范围回移植方案。**
本报告记录固件与驱动来源核实；实施状态、启停、持续喂狗及实机复位结果见[配套计划](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/archived/ln-hardware-watchdog.md)。
具体主机的操作时间、回退、业务状态和证据位置见[维护评估](https://github.com/anas-project/ANAS/blob/master/dev-docs/reviews/2026-10-26-ln-unresponsive-watchdog.md)。

## 1. 原厂固件可以升级到什么版本

2026-10-27 在 [Acer 官方型号下载页](https://www.acer.com/us-en/support/product-support/Altos%20C100%20F3/downloads)
选择 Release Date = All，BIOS/Firmware 列表仍只有 1 项：

| 项目 | 官方页面或固件包给出的值 | 判断 |
| --- | --- | --- |
| 型号 | Altos C100 F3 | 与目标 DMI 一致 |
| BIOS | P09，页面发布日期 2018-04-20 | 目标已运行 P09，未发现更高公开版本 |
| 镜像 | `P09_16M.bin`，16 MiB | 仅下载并离线解析，未执行刷写 |
| 包中指定的 ME | `9.1.10.1005` | Linux64 和 EFI64 刷写脚本均要求核对该版本，与目标相同 |
| 官方更新流程 | 原厂 Readme 要求特定旧版本先升 P04；P04 及以后版本需按说明开启 ME FW Image Re-Flash | 说明 BIOS/ME 可通过原厂流程更新，不说明存在更高兼容版本 |

核验使用的[原厂 P09 包](https://global-download.acer.com/GDFiles/BIOS/BIOS/BIOS_Acer_P09_A_A.zip?acerid=636598141973775534&Step1=&Step2=&Step3=ALTOS%20C100%20F3&OS=ALL&LC=en&BC=ACER&SC=PA_6)
SHA-256 为 `83bf7d9fc594ed78b8e403e04f6446d55e226c208e1e674c4c4d13e39e239094`；
镜像 SHA-256 为 `9a35f5f470d81f6fa09c2ad4be01e0a139fa654aff86bac5056a97146fd682c7`。
官方网页发布日期与内部 BIOS 编译日期不同，不应把网页日期较新误判成另一版固件。

Intel 对 [AMT 9 平台](https://www.intel.com/content/www/us/en/docs/active-management-technology/developer-guide/2021/intel-active-management-technology-9.html)
明确要求 9.x 固件与相应驱动。其[平台安全更新表](https://www.intel.com/content/www/us/en/support/articles/000029388/software/chipset-software.html)
也按处理器代际列出不同固件系列；这不是可任意跨主版本升级的软件包。
因此当前没有将此 C226 平台刷为 ME/AMT 11 的原厂依据，不能为获得新功能刷入其他平台镜像。
较新 9.x 安全修复是否存在适配此具体主板的厂商包，仍需原厂提供；公开 P09 包本身没有带来这种更新。

[AMT 超时重启动作的官方配置流程](https://software.intel.com/sites/manageability/AMT_Implementation_and_Reference_Guide/WordDocuments/settheagentwatchdogexpirationaction.htm)
使用 `IPS_WatchDogAction`，示例要求固件不低于 11.0。
当前不能通过重复刷写相同 P09 包取得这项能力，也不能把开启 ASF Timer 当成已配置自动重启。

## 2. IT8732 的可靠驱动支持边界

目标芯片由现有内核 `it87_wdt` 的标准识别流程报告为 IT8732 revision 2；驱动拒绝该型号，未提供看门狗设备。
本轮核实的来源如下：

| 来源 | 核实结果 | 可以据此做什么 |
| --- | --- | --- |
| [Linux 上游 `it87_wdt.c`](https://github.com/torvalds/linux/blob/b152ca999c5f11fefdd156a1182e022fa22ebed3/drivers/watchdog/it87_wdt.c) | 没有 IT8732 型号分支 | 不能直接采用该驱动或保证升级内核可解决 |
| [Moxa 官方 ITE 看门狗驱动](https://gitlab.com/moxa/open-source/linux/packages/moxa-it87-wdt-driver/-/tree/5.2/master)，提交 `88a3e3ca0c3b464be52cba31da68f33c0a3bc240` | 同样没有 IT8732；官方文档还区分各主板的 KRST 复位接线 | 不能把支持其他 ITE 型号等同于支持本机 |
| [Linux `it87` 硬件监测文档](https://cdn.kernel.org/doc/html/latest/hwmon/it87.html) | 包含 IT8732F，但其数据手册标记为不公开 | 可以识别硬件监测支持；不能据此推出看门狗寄存器兼容性 |

上游 ITE 看门狗实现会按型号设置计数宽度、时间单位及复位输出位。
简单加入芯片 ID 会越过这些未核实的区别，编译成功也不能补足硬件依据。
本轮未制作或加载这种 ID 补丁，未使用 force_id 或写入猜测的 Super I/O 寄存器。

## 3. 新发现：Intel OC 硬件看门狗

Linux 上游另有 [Intel OC Watchdog 驱动](https://github.com/torvalds/linux/blob/b152ca999c5f11fefdd156a1182e022fa22ebed3/drivers/watchdog/intel_oc_wdt.c)，
它控制 Intel PCH 的硬件计时器，和 `iTCO_wdt`、`mei_wdt`、IT8732 是不同接口。
驱动匹配 `INT3F0D` / `INTC1099`，支持 1–1024 秒超时，具备启动、停止、喂狗及设置超时操作。
Linux 5.15 中没有此驱动，但不能据此认为这块硬件不存在。

本次只读证据与上游实现相符：

| 核对项 | 观察 | 限制 |
| --- | --- | --- |
| ACPI | `INT3F0D`，路径 `\_SB_.PCI0.LPCB.CWDT` | 设备存在不等于运行中复位已验证 |
| 固件资源 | 专用 I/O `0x1854–0x1857`，当前由 PnP system 保留 | 当前枚举在 PnP 总线上，原上游驱动是 platform 驱动，需核实兼容枚举 |
| 控制寄存器 | 仅读取一次得到 `0x2000`；上游定义的锁定位 12、使能位 14 均为 0 | 说明当前未锁定且未运行，没有尝试改值或启动 |
| 原厂镜像 | 离线 `WdtDxe` 中可见 PMBASE + `0x54`、10 位 `timeout-1`、使能及重装载位操作 | 这是静态交叉依据，不证明 Boot Options 的计时器与此接口必然相同 |
| 编译 | 未改动的上游驱动在 `5.15.0-198-generic` 头文件下编译成功，vermagic 一致 | 仅验证内核 API 与构建，不代表可绑定、运行或复位 |
| 模块保护 | 目标内核 lockdown 为 none | 未更改 Secure Boot、签名策略或其他安全设置 |

原厂镜像的 `WdtDxe` 为文件 GUID `5aab83e5-f027-4ca7-bfd0-16358cc9e453`。
静态分析用 `uefi_firmware` 1.16 解压 UEFI 模块，并使用本机 `objdump` 读取指令；
该开源解析工具从官方 PyPI 下载，仅安装在本机私有临时目录，用于读取压缩固件，未成为 ANAS 或服务器依赖。
没有运行厂商刷写工具，也没有向主机烧写固件。

## 4. 已确认的适配范围与复杂度

已确认方案是保留现有内核，回移植上游 Intel OC 驱动的硬件操作，处理目标旧固件的 PnP 资源枚举，
由已有 systemd PID 1 喂狗，采用 300 秒超时。无需新增常驻喂狗守护程序，不使用 softdog。
PnP 资源仍须由正常内核资源管理获取，不绕过已有占用或强制使用端口。

复杂度为**中等**：增加一个非发行版内核模块和必要的启动配置，内核升级后需重编译、重新验证绑定与喂狗；
失败时要能撤回新增模块与配置。直接使用发行版驱动的简单方案目前不能满足现有 5.15 内核与固件枚举组合。
整体升级内核或操作系统是另一条候选，但会扩大本轮变更范围，且尚未验证其在此旧固件上的枚举行为。

用户已确认中等复杂度候选、维护中断及停止喂狗复位实测；实施已开始。
实施状态与逐项实机结果统一记录在[配套计划](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/archived/ln-hardware-watchdog.md)。
后续绑定、喂狗持续性、重启持久性与停止喂狗复位均需真实主机证据；本报告不将编译通过当成验收完成。

## 5. 证据保存与下一步

原厂包、原始静态分析、上游源码和编译结果位于本机私有临时目录
`/tmp/anas-ln-watchdog-20261027/`，摘要为 `research-evidence-summary.json`，构建结果为 `upstream-driver-build.json`。
它们不是共享持久归档；Git 只保留结论、来源、准确提交与校验和。

ln 的最小枚举适配、启停、持续喂狗、实际复位及开机接管均已按配套计划完成；逐项证据与限制以计划为准。
