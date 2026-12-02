# ln 断网及容器故障后续排查

状态：2026-10-27 06:56 起的只读诊断。已定位 Mesh 和 Samba 当前不可用的具体阻塞；
后续网页检查确认网关启用了每周六 03:00 的计划重启，与最初掉链高度吻合；
FRP 服务端留存日志进一步支持 ln 长期未恢复控制连接、人工重启后才重新注册；
链路恢复后 `172.16.1.1` 不可达的具体原因仍未闭合。
本轮没有修改网络、容器、域成员关系、账户或看门狗配置，没有重启服务。

目标为 `whl@ln.hlong.wang:2200`，独立旁证来自 `root@ln_printer.frp.hlong.wang:7155`。
以下时间均为 UTC+08:00。此前维护过程见[历史调查](2026-10-26-ln-unresponsive-watchdog.md)，
硬件看门狗验收见[归档计划](../plans/archived/ln-hardware-watchdog.md)。

## 1. 原始断网：新增了独立设备的共同故障证据

| 时间 | ln 日志 | 独立打印机路由器日志 |
| --- | --- | --- |
| 10-24 03:00:15 | Intel I210 / enp1s0 Lost carrier；宿主 anas_bridge 同时 Lost carrier | 未取得对应端口的链路日志 |
| 10-24 03:00:22 | 现有五节点监控开始记录域名解析失败 | — |
| 10-24 03:00:37–38 | igb 报 1000 Mbps Full Duplex，networkd 和 NetworkManager 报 carrier 恢复 | 03:00:37 FRP 解析 frp.hlong.wang 超时 |
| 10-24 03:00:48–03:01:14 | 未见网络配置变更或 resolved 重启记录 | FRP 连续四次报告 DNS i/o timeout |
| 10-26 14:30 | 本机任务与日志仍在运行，随后人工电源键触发关机 | 此前仍有局域网打印活动 |

打印机路由器当前静态配置的 DNS 为 `223.5.5.5`、`119.29.29.29`，并非 ln 的 DNS 地址；
其当前 uptime 约 603077 秒，跨过此次事件。因此，03:00 的外部 DNS 不通不能全部归因于 ln 的
本地解析器，且两台设备都有上游网络依赖。ln 的物理掉链也是真实记录。
这些证据提高了共同网络设备、链路或上游中断的调查优先级，**不能单凭时间吻合确认网关重启**。

用户已补充确认：故障时从同一局域网电脑 ping `172.16.1.1` 不通，FRP 服务端也显示 7111 离线；
现在服务端显示在线，但 SSH 仍不能使用。用户未提供当时这两项观察的精确时间，不能把它们
直接标为 03:00:15 的同步测量，也不能据此断言两天内每个时刻的 LAN 状态。
现有证据仍解释不了故障时的局域网 IP 不可达，以及为何 ln 的解析失败持续到人工重启。
未取得故障期间的 ARP、交换机端口计数、网关路由/防火墙快照或现场抓包，不能在网卡、交换机、
ARP 冲突、防火墙和主机网络恢复之间指定唯一责任方，也不能认定整机硬锁死。

当前核对结果：

- 打印机路由器 ping ln 3 发 3 收，MAC 为 `94:de:80:fb:9b:1c`，与 ln 的 I210 一致。
- enp1s0 为 1 Gbps 全双工；此前读取的 ethtool 硬件 CRC、RX/TX error、missed、drop、
  tx_timeout 计数均为 0。13:00 的 `ip -s link` 另显示 RX dropped 44950；统计口径不同，
  不能写成所有丢包计数均为 0，也不能用本次启动的数值倒推出故障当时状态。
- conntrack 当前 222 / 262144；这只能说明当前未满，不能替代历史计数。
- 当前 IPv4 policy rule 只有 local/main/default；未观察到额外策略路由。
- 宿主直接查询公共 DNS 及系统 getent 解析成功。本机 BIND 的 AD A/SRV 权威查询成功；
  本轮外部递归 example.com 也成功，耗时约 1611 ms，不能沿用早先单次超时断言持续故障。
- BIND 日志仍有来自宿主 ULA IPv6 的查询被拒，以及上游 DNSSEC 证明失败后回退的记录。
  这是额外 DNS 配置问题线索，尚未证明与原始 IP 中断存在因果关系。

用户随后确认网关是路由器且不能 SSH 登录。仅访问其标准网页首页，确认型号为
TP-LINK TL-XDR5480 易展 Turbo 版，HTTP 首页可达，HTTPS 443 拒绝连接。
已通过独立打印机跳板建立仅本机回环监听的临时隧道
`127.0.0.1:18081 → 172.16.0.1:80`，并在 Codex 浏览器打开管理页。
用户随后直接在页面完成登录，未向聊天提供管理员密码；未猜测、读取或保存管理密码。
已通过正常页面导航读取“自动清理”和系统日志。当前自动清理功能为“开”，现有规则明确为
**重启、03:00、重复：星期六**。2026-10-24 是星期六，与 ln 在当日 03:00:15 掉链、
独立打印机路由器在 03:00:37 开始 DNS 超时高度吻合。
这是目前最明确的初始中断触发线索；没有点击任何开关、保存、立即重启或恢复出厂按钮。
已读取系统日志三页全部 49 条记录。日志按启动后的相对天数计时，
可见初始 26–29 秒的 WAN/LAN 接口初始化、46 秒从上游 192.168.1.1 取得 WAN 租约、49 秒云连接成功；
没有取得前次关机原因、精确的当前运行时间或绝对时间戳，不能把相对日志擅自换算成绝对启动时间。
所以可以将计划重启列为初始掉链的高度可信诱因，但尚不能把两天不恢复全部归咎于该重启。
隧道控制套接字为 `/tmp/anas-ln-followup-20261027/router-web-tunnel.sock`，未配置自启，
管理页因后续核对需要保留，定时清理规则保持原值。

## 2. Mesh：启动恢复遗漏与动态地址硬编码是两个独立阻塞

`ln-mesh-v2fly` 当前 Exited(255)，Docker 给出的启动错误为：

```text
cannot join network of a non running container: 7020c96670cad1ae7685b5ebb66ef6b134f8fccc132c7e6f7906efb40df24cbc
```

该 ID 确实对应父容器 `mesh-ss-test-a-mesh-1`。父容器当前已运行，IP 为 `192.168.48.4`，
但恢复脚本 `/usr/local/lib/mesh-ss-v1/namespace-watch.py` 只对以下退出错误执行 start：
`namespace path`、`is restarting`、`network namespace`。
本次 `non running container` 不匹配，因此定时服务正常返回成功，却没有恢复这个子容器。
这与“定时服务没有失败就代表依赖已恢复”的推断相反，是实测可见的遗漏。

即使解决启动顺序，监听地址还有第二个阻塞。只提取配置中的监听字段，未读取或输出代理凭据：

| 入口 | 配置监听 | 当前父容器地址 | 证据 |
| --- | --- | --- | --- |
| g0-in0 / SOCKS | `192.168.48.2:19081` | `192.168.48.4` | 历史日志 bind: cannot assign requested address |
| g2-in0 / Shadowsocks | `192.168.48.2:18395` | `192.168.48.4` | 同类 bind 错误 |
| g1-ss-in | `0.0.0.0:18388` | 同一网络命名空间 | 当前配置原值，本轮未变更 |

配置来源为 `/home/whl/ln-v2fly-groups/mesh.json`，Compose 为同目录 `mesh.compose.yaml`；
父容器 Compose 位于 `/home/whl/mesh-ss-test/compose.yaml`。
只重新启动子容器不能消除地址不匹配，也不能保证下一次 Docker 动态分配后仍可用。

建议定向修复恢复脚本对父容器启动竞态的判断，并使监听地址与预期的稳定网络地址保持一致。
地址选择须结合现有调用方和监听范围核对；本轮不把改成全部接口监听当作默认修复。

## 3. Samba：macvlan 到宿主的通信路径缺失，启动卡在入域前

`anas_samba_dc` 使用宿主网络，当前 healthy。宿主访问 `172.16.1.1` 的
53、88、389、445 TCP 端口均成功，AD 的 canonical DC A 记录为 `172.16.1.1`。

`anas_samba_fs` 使用 `anas_macvlan`，父接口 enp1s0，容器地址 `172.16.255.242/16`。
网络的 IPAM 中预留了宿主桥地址 `172.16.255.241`，但当前宿主没有 `anas_bridge` 或其他
macvlan 接口，也没有该地址或通向 FS 的专用宿主路由。

在 FS 的真实网络命名空间中使用宿主现有工具进行对照探测：

| 探测 | 结果 |
| --- | --- |
| ping 网关 `172.16.0.1` | 2/2 成功 |
| ping 宿主域控 `172.16.1.1` | 0/2；容器邻居表 INCOMPLETE |
| ping 预期宿主桥 `172.16.255.241` | 0/2 |
| 域控 TCP 53/88/389 | 超时或 No route to host |
| 容器解析 canonical DC | 有界 getent 超时 |
| 宿主访问同一域控端口 | 成功 |

[Docker 官方文档](https://docs.docker.com/engine/network/drivers/macvlan/)
明确说明 macvlan 容器默认不能直接与宿主通信，并列出添加宿主侧 macvlan 接口等处理方式。
本机的观测与该隔离机制相符，能解释当前 FS 到宿主域控的阻断。

FS 启动日志持续为 `kinit: Cannot contact any KDC`；进程只有 tini、初始化 bash 和入域重试，
没有 smbd/winbind。健康检查的 `WBC_ERR_WINBIND_NOT_AVAILABLE` 是初始化未完成的结果，
不是健康检查本身误报，也没有证据证明管理员密码错误或机器信任已失效。
本轮只运行了只读 testjoin，没有执行 join、leave、密码重置或删除 Samba 数据。

当前运行镜像为 `anas-samba-fs:4.23.6-r5`。工作树中的 Compose 已指向 r7，源码已有
`SAMBA_FS_DC_TRANSPORT_IP`、canonical name 到宿主桥映射及 DNS `/32` 路由逻辑；
当前 r5 容器没有这些接线，也没有宿主桥可用。因此不能只恢复桥、只重启容器或只更新镜像
就宣称完整修复；需要同时核对宿主桥开机恢复与已确认版本的容器接线。

## 4. 看门狗与本轮边界

06:56 的 boot ID 仍为 `99385e13-ee8c-40ed-a6b1-66da9b96ed7d`，uptime 为 19071.61 秒，
已跨过五小时。Intel OC identity、active、300 秒及 systemd RuntimeWatchdogUSec=5min 均正常。
本轮未更改喂狗策略，也没有再次复位主机。

此次“排查”仅提供定位、证据与修复建议，未改宿主/路由器/容器配置，未重建网络或部署当前工作树。
容器内缺少 ping 的首次探测返回 127，不能算网络失败；随后改用 nsenter 到同一网络空间进行
有界探测。只读 net ads testjoin 未在采集超时内完成，不能算信任检查通过；未把它当作密码错误。

用户明确要求先不停用每周六 03:00 的计划重启；保持原规则，继续核对 ln 断链后的恢复路径；
现有证据不足以证明停止计划重启就能修复长期不可达。容器修复可按已定位的两条路径单独实施，
然后分别验证监听/依赖恢复和 Samba DNS、Kerberos、成员信任及共享访问。

## 5. 证据位置

原始采集脚本、日志和 JSON 在本机 `/tmp/anas-ln-followup-20261027/`，目录权限 0700；
摘要为 `evidence-summary.json`。该临时目录不是共享持久档案，Git 保留关键结论、路径和校验和。
没有把容器环境变量、代理凭据或系统密码写入本报告。

| 文件 | SHA-256 |
| --- | --- |
| `path-confirmation.json` | `d0a9f1a4de655d899cff7824b4f04154ad50481cc85fb3b313a2b669946878ea` |
| `targeted-evidence.json` | `5339da310377beb61d1e3038b7c6c45983f62f0ffd7a6d0419924fff39d06d9f` |
| `jump-network.log` | `b3728f082d606e7de02bb35d80da71007de28a5779468d9b6e701c5276e3e302` |

后续网页入口证据：`router-web-probe.json` SHA-256 `4072207c0b6d236e01e2d4c5ae0e421377fc327c16d157c1c454a86f2fd4ca6d`。

## 6. 路由器网页核对补充

实际页面路径为“应用管理 → 自动清理”。现有规则截图 `router-auto-clean.jpg`，
可见状态 `router-auto-clean-state.txt`，均位于上述私有证据目录。截图未放入 Git。

- `router-auto-clean.jpg` SHA-256：`f08ec4b9ab92190c390980a9d421e408620e0b2224f31527eb8c988bbd2c08a0`。

- `router-auto-clean-state.txt` SHA-256：`369cbbf1e3e67e0b5354e02cdbe9b492d5c19656b727caaa3b925a832f396857`。

- `router-log-page1.txt` SHA-256：`b91acae221eb37ce5a3f9772f1dc0aec5ba9336db3795d2aa5ed4e26ca1df9f2`。

- `router-log-page3.txt` SHA-256：`8e5c43996cba6d20475f6fa0e111e77211d5bc241a1710f7cd12b203ea2dbdcd`。

三页日志合并为 `router-system-logs.txt`；没有找到明确的上次重启原因字段。

- `router-log-page2.txt` SHA-256：`0078fda85993d816d94bb054dc69f0fa7e5b175d6b92e93d65ad6ed0d5c38668`。

- `router-system-logs.txt` SHA-256：`821ab9aed627d89d69864f21c9627b22bb2831351f485c5056955fc0917b82bc`。


## 7. FRP 入口与故障期证据缺口（12:19–12:29 只读核对）

用户补充当时 FRP 也连不上，并明确先保留路由器计划重启。此次未改路由器、FRP、SSH 或日志配置。

### 当前 FRP 连接正常，但 SSH 转发目标端口不匹配

宿主 `frpc.service` 为 v0.62.1，配置来源 `/etc/frp/frpc.toml`。只读取了网络、日志和目标端口字段，
没有读取或输出认证令牌。当前唯一 SSH 转发为 `liannong.ssh`：

| 段 | 观察 |
| --- | --- |
| 控制连接 | 到 frp.hlong.wang:7000 的 TCP 为 ESTAB；本次启动日志显示 login / start proxy success |
| 公开转发 | remotePort = 7111 |
| 本机目标 | localIP = 127.0.0.1，localPort = 22 |
| 实际 SSH | sshd 仅监听 IPv4/IPv6 2200；本机 22 无监听 |
| 错误日志 | 08:01:06、08:48:05 均报连接 127.0.0.1:22 被拒绝 |

12:28:55 作一次无认证 TCP 对照探测：本机 2200 返回 OpenSSH banner，22 立即 ECONNREFUSED；
FRP 7111 可建立 TCP 后立即关闭，同时 frpc 新增一条指向 127.0.0.1:22 的拒绝日志。
这条 12:28:55 日志由本轮探测产生，不作为用户故障时的历史证据。
因此当前这条 FRP 的失效位置已确定在本机目标端口，不能把服务 active 或远端接收 TCP 当成 SSH 转发成功。

`/var/log/auth.log*` 的 10 月 16 日记录已显示 sshd 监听 2200；当前 FRP 配置文件 mtime 为
2025-07-20，SSH 配置 mtime 为 2026-07-30。它们支持长期配置不一致的可能，但文件时间不能
替代故障当时配置快照，也不能排除当时有其他端口重定向。
用户随后明确确认入口就是 `frp.hlong.wang:7111`，故障时服务端显示离线，而现在显示在线；
同时确认 ping 来源是同一局域网的电脑。因此当前 SSH 目标端口错误只能解释现在的转发不可用，
不能解释原故障中的 FRP 控制连接下线或局域网 IP 不可达。这两种状态必须分别记录。

### 故障期 FRP 业务日志已未保留

FRP 的 log.to 为 `/tmp/frpc/frpc.log`，log.maxDays 为 3；journal 仅有服务启停记录。
当前该日志只剩本次 01:38:53 启动后的内容，目录和文件 birth time 均为本次启动。
本机 tmpfiles 规则为 `D /tmp 1777 root root -`，开机服务实际执行
`systemd-tmpfiles --create --remove --boot --exclude-prefix=/dev`。
[systemd 249 的规则说明](https://www.freedesktop.org/software/systemd/man/249/tmpfiles.d.html)
明确 D 类型会在 --remove 时清除目录内容；该布局不能保存跨重启 FRP 故障证据。
因此不能从当前日志判断 10 月 24 日 FRP 是 DNS 失败、连接超时，还是存活进程未恢复控制连接。
用户提供的服务端离线状态已使“当时仅 SSH 目标端口失败”不足以解释完整故障。
没有把“未保留日志”写成“当时 FRP 没有错误”。

旧启动 journal 的限定查询没有找到解析器事务耗尽/故障记录；现有监控和 snapd 仍证明当时解析失败，
但不足以锁定 resolved、上游或网络栈。原故障期间本地任务持续运行，也不支持直接定性为持续整机硬锁死。
对原启动周期的 frpc unit journal 补查，只取得 10 月 26 日 14:30 人工关机时的正常服务停止记录，
没有取得故障时的进程崩溃或自动重启记录。该日志仍不包含应用层控制连接的重连过程。

随后用户提供 `ssh whl@finance.hlong.wang` 及 frps 容器位置，已完成服务端只读核对，见第 9 节；
未索取密码。将 FRP 日志改到持久目录是建议，尚未实施。
若服务端历史证据仍不足，可在独立 AMT 和可靠自动恢复准备好后安排受控断链重连，
同步记录地址、路由、ARP、DNS、FRP 各层变化。该测试会中断业务，尚未获得或使用本轮维护授权。
没有通过重启或断开主网卡来替代只读调查。

- `frp-evidence.json` SHA-256：`b0885dc8cf199a1116a9056d1482ad0d5ec44362c0d395a3904c13683c0e73eb`。

- `frp-file-log-evidence.json` SHA-256：`dbd2c418995f2aeee93b140475e8a1eee41631c132e1b787663b608690fd6ccd`。

- `frp-ssh-target-evidence.json` SHA-256：`3ac9f203ae40b5de51382404a7577696df71fa9770b460e38c5a41f6e06b56da`。

- `frp-history-gaps.json` SHA-256：`029f11d247734d51499548d03fda7bc2ac0d70cb7f504f072d958e26bb8b9c99`。

- `frp-dns-history-context.log` SHA-256：`bb9f42ca551dc4c8b2e80b51591fc1120f4d4d18ea51b613f6c9a1c25ac60c05`。

- `frp-endpoint-probe.log` SHA-256：`ce57728cda89215cf3394e7395c6b1de5b8f3beeebdcc3490fe84bf2770aa4be`。
- `frp-original-unit-history.log` SHA-256：`044ef51da9705b29c7536333e8cab451a38211d0c381683ef6e84e9b52c04712`。

## 8. 局域网来源确认后的只读复核（13:00 起）

当前 enp1s0 的 NetworkManager 状态明确为 `10 (unmanaged)`；networkd 使用
`/run/systemd/network/10-netplan-enp1s0.network`，接口为 `routable (configured)`，
静态地址和默认路由均在。因此两个管理服务同时 active 不能作为本接口被抢管的证据。
这是当前状态，不替代 10 月 24 日现场配置快照。

旧启动 10 月 24 日 02:55–03:15 的 networkd、resolved、NetworkManager、networkd-dispatcher
日志只有前述 carrier down/up，没有地址、默认路由或解析器故障的进一步细节。
当前 `arp_ignore=0`、`arp_filter=0`、`rp_filter=2`、`icmp_echo_ignore_all=0`；
没有从这些当前值发现直接拒绝本机 ICMP 的开关。
当前仍有 DHCPv6 错误，但 IPv4 是静态配置，不能把该错误直接定为原 IPv4 中断的原因。

路由器“应用管理 → IP与MAC绑定”页面中，当前映射表及静态绑定都显示：
`nas-ubuntu / 94-DE-80-FB-9B-1C / 172.16.1.1`，与 ln 物理网卡一致。
没有发现当前错误绑定；这不能排除历史 ARP 异常、交换转发异常或主机链路恢复故障。
本轮仅查看，没有添加、删除或保存绑定，也未改计划重启。

13:00 boot ID 仍为 `99385e13-ee8c-40ed-a6b1-66da9b96ed7d`，uptime 40923.65 秒，
硬件看门狗 active / 300 秒。硬件看门狗由 PID 1 喂养，网络单独失效而 PID 1 正常运行时
不会因 ping 或 FRP 不通而自动超时；本轮没有新增网络探测触发重启的策略。

- `lan-confirmation-current.log` SHA-256：`1a57d10d6c835dc399ea57b6117a3d364eb4ca1c20a04b4e72f83a3d9ffd8b31`。
- `carrier-recovery-context.log` SHA-256：`f4c52eac377a62d8b687eb0cc410c7aaa39d72c934e77181d9e788ffc5512992`。
- `router-ln-binding.json` SHA-256：`6a59af1eb720a551378a859a623825306646e5321df779e094a2d7deef906768`。
- `user-incident-confirmation.json` SHA-256：`1ad4b954596f7103957188f721813f695b51c0280d85a248057a0750204a0fb0`。

## 9. FRP 服务端核对与两地网络边界（13:09 起）

用户提供入口 `whl@finance.hlong.wang`，宿主名为 fengoffice，frps 位于同名 Docker 容器内。
容器启动于 2026-09-28 09:36:48 UTC，RestartCount=0；本轮未停止、重启或修改该容器。
宿主当前为 `192.168.0.222/24`、网关 `192.168.0.1`。
用户明确确认 **finance 与 ln 在不同地点，各自使用路由器**，不能把两边网络事件归为同一台设备故障。

### 服务端保留范围与时区

业务日志实际在容器内 `/var/etc/frp/frps.log`，`log.maxDays=3`，不是 Docker stdout。
容器 date 与日志均为 UTC；本节表格统一换算为 UTC+08:00。
当前四个日志文件覆盖 UTC 2026-10-24 00:00:00.263 起，即北京时间 10 月 24 日 08:00 起。
原始北京时间 03:00 的断开过程不在留存范围内，因此仍不能取得最初断开的应用层原因。
不能把初次 `docker logs` 的故障窗口无记录当成没有发生断连。

### 留存记录支持 ln 未随其他设备恢复

| 北京时间 | 服务端记录 | 解释与限制 |
| --- | --- | --- |
| 10-24 08:25:52.578 | liannong_server.ssh / 7161 成功注册，公网来源与 ln 后续恢复时相同 | 是另一条代理，不是目标 liannong.ssh / 7111；说明该出口的其他设备已有连接成功记录 |
| 10-24 18:59:39.417、10-25 20:52:03.458 | ln_printer.ssh 接收用户连接，会话 ID 均为 a3337d339df54db1 | 至少这两个时刻该代理监听仍存在；不把接收 TCP 等同于 SSH 认证成功 |
| 10-24 08:00 至 10-26 14:31 前 | 未找到 liannong.ssh 重新注册的记录 | 配合用户确认的服务端离线，支持 ln 长期未恢复；不把未记录时间补成精确下线时刻 |
| 10-26 14:31:41.990 / 14:31:42.006 | ln 登录成功，随后 7111 开始监听、代理注册成功 | 与原故障后首次人工重启的 Linux 启动相符 |
| 10-27 01:38:54.115 | 当前启动的 liannong.ssh 注册成功 | 与硬件看门狗复位验收后的当前启动相符，属于维护记录 |

此后 ln 多次 closing / registration 与已记录的 BIOS、重启和看门狗维护时段相符，
不作为新的自发原始故障。本轮 12:28:55 的探测也能在服务端对应到同一次 7111 用户连接。
服务端连续运行和其他代理活动，不支持把 ln 两天未恢复简单归为 frps 整体持续停服。
当前的 22/2200 端口不匹配仍是独立的业务转发错误，未在本轮修改。

### finance 自身的初始掉链是另一个地点的事件

finance 宿主 networkd 日志保留了：10 月 24 日 03:00:11.699725 Lost carrier、DHCP lease lost；
03:00:30.989021 Gained carrier；03:01:05.213177 重新取得 IPv4 租约和网关。
同时 Docker 出现本机 DNS 查询超时。因此服务端所在地点也有真实网络中断，
初始 FRP 不通可能同时受到两端网络影响；这不能解释 ln 所在局域网的 IP 不可达。
两地同一时段掉链的共同上游或协调机制未确定；没有检查 finance 路由器的计划重启，
不能把它也直接写成已确认的路由器自动重启。

### 剩余定位边界与建议

目前更符合证据的调查方向是 ln 在真实 carrier 恢复后未恢复正常网络通信；
尚无故障时的地址、路由、ARP 或包级证据，可以在网卡收发、邻居解析、路由恢复等环节之间定责。
当前网卡正常、当前绑定正确、当前 DNS 成功均不能填补这一缺口。

建议后续在维护窗口同步采集 ln 的 link/address/route/neighbour 变化、ARP/ICMP、DNS 和 FRP 控制连接，
并由独立打印机跳板作对照，再复现一次路由器正常重启后的恢复过程。
执行前须确认独立 AMT 可用并明确恢复步骤；这会中断局域网业务，本轮未执行该测试。
宿主 anas_bridge 在原故障启动中存在、当前启动后缺失，复现时还需记录这个拓扑差异，
不能用当前拓扑测试通过直接宣告原故障根因已排除。
另建议延长客户端与服务端的日志保留，客户端改用跨重启持久目录；本轮没有实施日志变更。

关键原始证据及校验：

- `frps-log-location.log` SHA-256：`11886f832962b3e1a6f91476ceeb39db18335070bf520ebb724e542f32e57edd`。
- `frps-ln-retained-history.log` SHA-256：`72c49dff114047799ace193b98a44be576a5b9d27fda8b475b1b08c6b88ae57c`。
- `frps-other-clients-context.log` SHA-256：`6042b7372441d79f5f5414510eb1dc8eebc083a799299ef3120c6134016756d7`。
- `frps-recovery-comparison.log` SHA-256：`c8b61a843dd40f63c048d7398b1289f4c287c7e4824ea1324b45df8a9a6ae34f`。
- `frps-summary.json` SHA-256：`0c00ad408391e4337643266f045faf9cd61f3c4e3657d70dc6fa027e63e91ef8`。
