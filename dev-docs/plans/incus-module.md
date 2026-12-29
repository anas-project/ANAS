---
doc_type: plan
status: implementing
created: 2026-08-23
updated: 2026-12-17
---

# Incus compute Provider 实施计划

验收依据是[Incus compute Provider Module 集成要求](../requirements/incus-module.md)的需求矩阵；
设计依据是 [Forgejo Module 设计](../../docs/architecture/forgejo-module-design.md) §4 与
[AI Agent 编排设计](../../modules/ai_agent/docs/architecture/orchestration-design.md) §5.2。

本计划把原属 [Forgejo Module 实施计划](../../modules/forgejo/dev-docs/plans/archived/forgejo-module.md) M2 的“Incus compute contract 与
Provider”拆出来独立跟踪。Forgejo 计划 M2 只保留“作为消费者接入”的部分。

**已落地和剩余范围以 §1 里程碑表为准。真实宿主验收、共享构建校验以及宿主供给、动作通道、入站和镜像烘焙分别跟踪，不以单元层完成代替端到端验收。**

2026-09-18 本轮从干净 `master`（`49bbf45`）直接接续修改。此前多段“未编译/测试”属于当时
快照；本轮实际验证与修复统一见 §1.1 和[核对记录](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-18-incus-implementation-verification.md)。
没有将只通过本机回归或交叉编译的项目改为实机验收完成。

## 1. 需求归属与状态

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M0：Contract 改形为租约语义 | R-010 | 已完成 |
| M1：Provider Module 骨架、凭据与部署边界 | R-001—R-005 | 已完成 |
| M2：Provider operation、隔离与可观测性 | R-006、R-009、R-012—R-016 | 已完成 |
| M2a：围栏真实验收 | R-011、R-106 | 已完成；租约归属标记与受限证书独占在 6.0.5/7.0.1/7.5.1 实机拒绝他人 project；Incus 7.0.1 两档真实实例的设备/低层配置/超配矩阵全部被 daemon 拒绝（2026-09-26，[两档生命周期](../reviews/2026-09-26-incus-vm-tier-lifecycle.md)）；7.0 LTS 无法从项目层阻止 VM 嵌套虚拟化是版本限制；真实 Core 多工作区部署未单独执行 |
| M2b：租约结束路径 | R-111 | 已完成；移除/关闭时经上一部署 Provider 撤销、失败中止或显式风险确认记未确认、`deletion_policy` 只收 `retain`；真实 Core 移除消费者后证书 404、project 保留且记 `revocation: confirmed`（2026-09-26，[验收记录](../reviews/2026-09-26-incus-lease-revocation-core.md)） |
| M3：Core 的 compute Resource 凭据与投影 | R-017、R-018、R-020 | 已完成 |
| M4：共享 Incus 客户端库 | R-021—R-024、R-037 | 已完成 |
| M4a：取消后清理验收 | R-025 | 已完成；超时/取消补偿回归和真实运行中容器 SIGTERM 回收通过；独立 VM 运行矩阵仍归 M6 |
| M5：Forgejo 迁移为 Contract 消费者 | R-026、R-028 | 已完成 |
| M5a：one-job 行为等价验收 | R-027 | 已完成；默认系统容器档真实正常/失败/SIGTERM/SIGKILL 保留状态恢复及注册/根盘回收通过；VM/ARM64 和正式镜像发布仍归 M6/M12 |
| M6：真实 Incus 宿主验收 | R-007、R-008、R-029—R-034 | 已完成；2026-12-06 曾因 Zabbly Incus 7.0.2 把项目镜像计入 `limits.disk` 重新打开，按用户决定给配额加白名单镜像余量后，当前源码在 7.0.2 构建 202611302340 上 container/volumes/vm/network 四阶段复验通过（§18.3）；历史基线：Debian 13 / Incus 7.0.1 同一环境两档实例全流程、同名双租约隔离、daemon 配额、管理证书重叠/撤销、exec 取消回收与两档时延基线通过（2026-09-26，嵌套 KVM，[两档生命周期](../reviews/2026-09-26-incus-vm-tier-lifecycle.md)）；容器档 controller crash 回收见 M5a；ARM64、ZFS 与目标 NAS 裸机时延未覆盖 |
| M7：非特权系统容器 interface | R-035—R-036 | 已完成；单元层，e2e 归 M6 |
| M8a：共享构建校验 | R-038 | 已完成；校验与 CI 已接入 |
| M8b：staging 共享构建路径 | R-084 | 已完成；三个镜像的源码/staging 六次无缓存实际构建、缺少覆盖路径反例、输入/业务二进制及固定 CLI 摘要比对通过；不代表完整 Core 部署验收 |
| M8：长驻实例档预留（后续计划，非本版发布范围） | R-039—R-042、R-046 | 未开始；2026-12-06 用户确认拆到后续计划，不阻塞 incus 本版晋升 release；2026-09-28 起也覆盖用户手动创建、当主机使用的虚拟机（需求 §2 预留），实施前另定需求 |
| M9：网络 IPv6 姿态与 image_policy 预留 | R-043、R-045、R-052 | 已完成 |
| M9a：双栈出网验收 | R-044 | 已完成；IPv6 启用/关闭两种租约的真实出网均经各自网桥 masquerade（2026-09-26，[两档生命周期](../reviews/2026-09-26-incus-vm-tier-lifecycle.md)）；伪造子网外源地址由 Provider 自有网桥 ACL 丢弃，实机上游计数为 0 且漂移可检出、可修复（2026-09-27，[来源围栏](../reviews/2026-09-27-incus-source-fence-acl.md)）；同租约 guest 间 IPv6 冒用不在该围栏范围内；2026-10-11 按 M10a 租约网络模型（`lease` 前缀网桥、出站档位写入租约 ACL）更新测试脚本后实机复验通过（§8.4） |
| M10：宿主 Incus 供给（安装、发行版矩阵、控制台边界） | R-047、R-048、R-050、R-051、R-057、R-094、R-107、R-108、R-109 | 已完成；三个一级发行版以 Zabbly 7.0.1 各通过 23 项审批/卸载（2026-09-26），未适配的 Debian 14 在同一审批链路保持关闭且不改宿主（2026-09-27），真实 Core 自动投影、撤销后拒绝与移除消费者撤销（2026-09-26）通过；ARM64、真实 Forgejo/AI Agent 业务部署与失败 intent 的运维恢复未作验收 |
| M10a：租约出站分级与入站默认拒绝 | R-105、R-112—R-127、R-130 | 已完成；2026-10-03 实现完成并有单元测试：出站四档与两个开关写进租约 ACL，`anas-leases` 与 `anas-traefik` 两份 address set，窄静态 FORWARD 规则与开机恢复单元，专用网桥前缀 `lease` 与旧网桥迁移，撤销关闭 ACL 并停止实例，默认拒绝入站（[实施记录](../reviews/2026-10-03-incus-lease-network-implementation.md)）。2026-10-08 实机 r16 通过 R-113—R-118、R-120、R-122—R-124、R-130 与 R-126 的规则排序（§14.1）；同日按实测把其他租约的网段改为 `ensure` 时直接写进各租约 ACL，删除 `anas-leases` 地址集。2026-10-10 同一工件 native.54 在 Debian 13（docker.io 26.1.5）r26 与 Ubuntu 26.04（docker.io 29.1.3）r27 全部通过，补齐 R-105 管理员规则先后、R-115/R-126 的 docker.io 26 与 R-126 卸载删除（§14.2）。2026-09-30 的实机验证见[租约网络探测](../reviews/2026-09-30-incus-lease-network-probe.md)，原 R-101—R-104 废弃、旧实现已删除；只覆盖 amd64 与容器档 |
| M10b：租约网络视图 | R-128—R-129、R-159 | 已完成；2026-10-03 API `GET /api/v1/workspaces/{ws}/compute/leases` 与只读图形页面已实现，`ensure` 结果交回网桥网段与网关并记入 resource state（[实施记录](../reviews/2026-10-03-incus-lease-network-implementation.md)）；2026-10-08 r16 经控制台 API 核对撤销前后的租约视图（R-128、R-159，§14.1）；2026-10-10 r26 在 Debian 13 用无头 Chromium 打开租约网络页，各租约各方向的放行/拒绝与 API 一致、页面只读且只发 GET（R-129，§14.2） |
| M11：HTTP 发布与中介 | R-053、R-054、R-062、R-064、R-065、R-070、R-071、R-086—R-088、R-095、R-096、R-137、R-139—R-149 | 已完成；2026-10-03 实现完成并有单元测试：anasd 内的中介每 3 秒全量重算、写 Traefik 动态目录的 `compute-http/` 子目录，请求改为 `{instance, address, port, label?}`，激活时按授权摘要清理路由，去掉启动拦截，共享客户端带实例地址、停止/删除时撤销、janitor 清理（[实施记录](../reviews/2026-10-03-incus-lease-network-implementation.md)）；2026-10-08 r16 用实验 Module 经真实 Traefik 发布 guest HTTP，R-137、R-145 与 R-147 的 CLI 路径通过（§14.1）；2026-10-10 native.54 在 r26、r27 通过 R-053 双栈公网 HTTPS 入口、R-087/R-088 绕过客户端的请求文件与动态目录写入、R-095 `forward_auth` 随部署冻结、R-147 控制台路径（§14.2）；R-054 按操作者选择改写为「写入 Traefik 已监视的文件 provider 目录、路由与 `ANAS_TRAEFIK_ROUTE__*` 同形、Traefik 侧不新增能力」，契约测试对照两边路由形状，删除闲置的 `ANAS_TRAEFIK_RENDER_ONLY`；审阅项 R-062、R-070、R-096、R-142、R-143、R-148 对照当前代码与文档核对通过（§14.2）；只覆盖 amd64 与容器档；尚无内置消费者声明 HTTP 发布；R-063 废弃，见 §15 |
| M11b：入站档位与租约间隔离 | R-131—R-136 | 已完成；2026-10-03 `network.ingress` 与 `publish.http` 随部署冻结、`none` 拒绝发布声明，Provider 按档位写入站规则（[实施记录](../reviews/2026-10-03-incus-lease-network-implementation.md)）；2026-10-08 改为在 ACL 里直接列出其他租约网段；实机 r16 通过 R-133、R-135、R-136（§14.1），R-131、R-132、R-134 为契约与单元验收 |
| M11c：端口绑定 | R-138、R-150—R-158、R-160—R-164 | 已完成；2026-10-03 实现完成并有单元测试：`network.slots`/`publish.ports`、槽位固定地址、`auto` 分配与冲突检查、hostd 同步动作 `incus.ports.sync`（nft 端口表与 systemd 端口占位）、开机先占位后恢复、anasd 触发与定期检查、运行问题记录、共享客户端写槽位地址（[实施记录](../reviews/2026-10-03-incus-lease-network-implementation.md)）；2026-10-08 实机 r16 用实验 Module 通过 R-138、R-150—R-152、R-157、R-160—R-162 与 R-154 的显式端口部分（§14.1），途中修复开机同步误删绑定的缺陷；2026-10-10 r26、r27 通过 R-154 的 `auto` 跳过被占端口（§14.2）；R-158 由单元测试的篡改与冲突条目（范围外、宿主进程/Docker/其他工作区占用、网关或其他网段、非租约网桥、占位失败）与实机冲突、抢占条目不生效覆盖；只覆盖 amd64 与容器档；尚无内置 Module 声明端口绑定 |
| M11a：独立租约命名密钥 | R-092 | 已完成；生成/复用、敏感投影、冻结引用与文件备份恢复回归通过 |
| M12：`guest_image` 契约与 distrobuilder 烘焙 | R-019、R-055、R-066、R-067、R-072、R-085、R-110 | 已完成；默认配方、冻结归档、历史 bundle、发布脚本与逐摘要供给已接通，容器档真实烘焙/启动/one-job 通过；Core 链路上重复 apply 不重建、显式 prune 只删失败部署的新 revision、回滚从冻结产物恢复丢失镜像、产物丢失时失败且不重建，租约证书可自行导入白名单外镜像（摘要约束只在共享客户端）均有实机证据（2026-09-27，[prune 与镜像验收](../reviews/2026-09-27-incus-image-prune.md)）；amd64 VM烘焙/实机与两档固定字节待发布包签收见Forgejo§17.13—17.15；ARM64延期，未公开分发，现有工具未实现独立catalog加密签名 |
| M13：批量数据路径边界（只保留「动作自己打开目的地」） | R-083 | 已完成；整体审阅未发现制品下载端点或控制流内联，新增 OpenAPI 媒体类型门禁，见[审阅记录](../reviews/2026-09-26-incus-bulk-data-path-review.md)与[统一动作 ABI](../../docs/architecture/action-abi.md) §13 |
| M15：租约持久卷 | R-165—R-172 | 已完成；2026-10-11 从 M8 拆出，供 AI Agent `job` 档保存会话与运行数据，数据留在执行宿主，备份按操作者决定交给执行宿主运维；同日代码与单元测试完成，ln 一次性实验 VM（Debian 13 / Incus 7.0.1）实机通过 R-166、R-169—R-171（§8.10）；只覆盖 amd64 与容器档，VM 档未跑；尚无内置消费者声明卷 |
| M14：其余发行版适配 | — | 未开始；待适配清单见[宿主供给设计](../../docs/architecture/incus-host-provisioning.md) §2 |

覆盖统计：141 项需求全部有且只有一个里程碑归属（另有 31 项已废弃）。

### 当前接续状态（2026-09-27）

2026-09-27：IPv6 伪造源缺口按操作者定案由 Provider 自有网桥 network ACL 关闭（只放行网桥自身子网、默认
egress drop；`inspect` 核验、`ensure` 修复；宿主卸载盘点把任何 ACL 视为在用），实机 r10 两档生命周期与
伪造源/漂移反例通过，M9a 关闭（[来源围栏](../reviews/2026-09-27-incus-source-fence-acl.md)）。R-072 显式 prune
在真实 Core 链路上通过（host-v43：失败部署的 `lab-r2` 被计划并删除，当前/上一部署的 `lab-r1` 保留），同轮
复验 R-111 与带 ACL 的卸载盘点（[prune 验收](../reviews/2026-09-27-incus-image-prune.md)）；途中三次失败均为
实验前置条件问题（登记工作区预建 `.anas`、新鲜性检查不认 init 骨架、失败激活后未重新加锁），已在测试侧
修正。M12 仍缺 VM/ARM64 镜像、正式签名分发与回滚；M10a、M11 本轮未开始，M8 属第三阶段预留。

同日接续：host-v44 在 Core 链路上补齐回滚与产物丢失（回滚从上一部署冻结产物恢复被删的镜像；产物也丢失时
apply 以 `start_failed` 失败且不重建），生命周期 r11 测得租约证书可自行导入并创建白名单外镜像（摘要约束只在
共享客户端，R-085）。M12 按其退出条件关闭；VM 档产品镜像烘焙、ARM64 与正式签名分发作为发布准入后续项。
M11 的 Core 侧 ingress 冻结补齐单元回归（`compute_ingress_test.go`），派生与冲突检查确认已有回归。

M10a/M11 暂停（2026-09-27 操作者决定）：两者都依赖一个尚未定案的长驻受信“运行 owner”。
2026-09-28 更新：出站改为租约级静态分级，不再需要续期或运行 owner，M10a 按新需求 R-112—R-127 重排并解除暂停；
同日新增 M10b 租约网络视图。入站同日定案、2026-09-29 定稿（§15）：`none`、`published` 两档，经 Traefik 的 HTTP 发布与 Docker 式端口绑定
分开；HTTP 发布由 anasd 内的无特权中介生效，端口绑定由 hostd 在 apply 时同步；新增 R-130—R-164、废弃 R-063。
M11b 随 M10a 实施，M11 等第一个声明 HTTP 发布的消费者，M11c 等第一个声明端口绑定的 Module 或用户主机实例。见
[设计简化评审](../reviews/2026-09-28-incus-design-simplification-review.md)。

租约结束路径（[审查](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-25-compute-contract-incus-review.md) §1.4，新增 R-111）：目标部署不再声明某份
compute 租约时，Core 在新部署启动后经上一部署冻结的 Provider 执行 `revoke`，撤销证书、保留 project；
失败默认中止激活并恢复上一个部署，只有 `--allow-risky` 才把撤销记为 `unconfirmed`。resource state 仍为
`retained` 并新增 `revocation` 字段；compute 的 `deletion_policy` 只收 `retain`。同轮以文档与回归处理审查
§2.1（`result_schema` 描述 Core 记录的租约，新增必需字段投影测试）和 §3.3（`Create` 与发布请求共用
`computeingress.ValidWorkloadID`）。单元层与全仓 `go vet`/`go test` 通过；真实 Core 移除消费者的原生
用例已加入 `server-incus-core-projection-e2e.py`，执行结果见 §10。

回归缺陷（2026-09-26 原生生命周期发现）：上一轮合入的 lease profile 要求 `security.ipv6_filtering`，
而 Incus 只在宿主加载 `br_netfilter` 且 `bridge-nf-call-ip6tables=1` 时才启动带该项的实例；Docker 28 起
默认不加载该模块。Debian 13 / Incus 7.0.1 的真实租约容器因此全部启动失败（守护进程报错
`security.ipv6_filtering requires bridge netfilter`）。已从 profile 与 HTTP 观察器要求中移除该项，保留 MAC
与 IPv4 过滤；IPv6 启用租约中伪造子网外源地址的报文不会被 masquerade。2026-09-27 按操作者定案改由
Provider 自有的网桥 network ACL 关闭（只放行网桥自身子网、默认 egress drop，`inspect` 核验、`ensure`
修复），不启用宿主 `br_netfilter`，见[来源围栏](../reviews/2026-09-27-incus-source-fence-acl.md)。

回归缺陷二（同一原生生命周期发现）：共享客户端 `Inspect` 以 `incus list <remote>:<name>` 读取单个实例，
而 Incus 7.x CLI（7.0.1 实测，7.3.0 源码相同）把它解析为只有 remote、过滤条件落空，返回空列表。结果在任何
7.x 客户端上 `Inspect` 恒为 missing，`Delete` 先读后删因此直接返回、从不删除，删除确认也会误判成功；
Forgejo controller 镜像内置的正是 7.3.0 CLI。此前的 one-job 通过应使用了宿主 6.0.5 CLI，不能证明镜像
路径。现改为列出整个租约 project 后客户端精确匹配名称，并补单元回归；6.0 与 7.x 的 CLI 语义都成立。

缺陷三（VM 档首次真实创建）：Incus 统计 project `limits.disk` 时给 VM 根盘加上状态卷 `size.state`
（默认 500 MiB，6.0.5 与 7.0.1 源码一致），Provider 只按 `max_instances × disk_gib` 预算，用满单实例
磁盘配额的 VM 因此总被拒（`Reached maximum aggregate value "4GiB"`）。VM 档改为每实例预算
`disk_gib GiB + 500 MiB`，并在 profile 根设备显式写 `size.state=500MiB`；此前 VM 档从未在真实
daemon 上创建过实例。

已知限制（同一实机）：Incus 7.0 LTS 没有 `restricted.virtual-machines.nesting`，`security.nesting` 在该版本
是容器专用键、VM 接受但不生效；嵌套 KVM 宿主上 VM 租约 guest 实测可见 `vmx`，即 7.0 LTS 无法从项目层
阻止 VM 档嵌套虚拟化。7.x 后续版本由 Provider 写 `restricted.virtual-machines.nesting=block`（7.5.1 已实测
拒绝）。原生生命周期把它记为版本相关的显式检查与指标，不再当作 daemon 拒绝计入设备矩阵。

安装国内源（R-109/R-110）：宿主 `install.plan` 从受管工作区读取 `CHINESE_SPEEDUP`，
冻结后贯穿队列、确认、浏览器与 APT 执行；编译配置支持国内源与 upstream 切换，Incus 的 Zabbly
钉包及签名保持。已完成安装后的重复 `install` 不再执行 APT 或换源。guest recipe CLI、发布脚本与手工 provision 接入 `CHINESE_BUILD_SPEEDUP`，
bootstrap 与包安装前的换源进入配方摘要。相关九个 Go 包完整测试与 `go vet`、Web 类型/API 校验与审批流程 10 项测试、Module 文档生成检查、
需求/计划/状态门禁通过。首次受沙箱 Unix socket 监听限制的测试已解除限制重跑通过；发布脚本
空数组的 Bash 兼容问题由回归发现并修复。Linux/amd64 原生测试文件首次交叉编译通过；
双语文档构建修复两处既有 dev-docs 站内死链后通过，保留非阻断 chunk 大小警告。
2026-09-26—28 在独立 QEMU 中补验：三个一级发行版 amd64 各通过国内源后端生命周期 10 项，
并完成 guest 真实烘焙、重复复用与变更配方拒绝。逐轮终态、guest 验收脚本的源范围假设错误及复验见
[国内源实机核验](../reviews/2026-09-27-incus-chinese-speedup-native.md)。物理宿主 Docker 仅做只读基线核对；
本轮不替代工作区配置经审批链路的完整验证，也不扩大 ARM64、guest VM 或正式签名发布的验收范围。

默认 Incus 7.0 LTS（`INCUS-R-049` 废弃，由 `INCUS-R-107`、`INCUS-R-108` 取代）：三份一级发行版配方
改为从 Zabbly `lts-7.0` 安装 `incus`/`incus-base`/`incus-client`，其余依赖取发行版官方仓库（启用国内加速时使用保留发行版签名的固定镜像）。密钥编译进二进制、
内嵌于 deb822 `Signed-By`（`_apt` 读不到 root 私有配置目录），指纹由测试钉住；Incus 包钉到 Zabbly、
禁止回落发行版 6.0。编译配置、夹具与单元回归通过；宿主供给已以 7.0.1 在三个发行版上重跑通过
（见下段），旧 6.0 配方宿主无迁移动作，Zabbly 源不进入宿主日常 `apt upgrade`，见宿主供给设计 §2.2。

卸载总是删除受管包（2026-09-26）：去掉 `remove_packages` 请求字段和控制台勾选框，卸载精确删除
ANAS 记录为自己安装的包，原有包、未托管依赖和外部 daemon 包不动。hostd 以 `-/opt` 写入 Zabbly
`/opt/incus`；删除最后一个包时 `dpkg` 要 `rmdir /opt`，在 `ProtectSystem=strict` 下是 EROFS，
Ubuntu 26.04/24.04 的 7.0.1 审批验收因此只在删包门禁失败。固定 `dpkg --remove` 改经 `systemd-run`
临时单元执行，执行器只接受该编译 argv。审批门禁由 25 项合并为 23 项（`confirmed_uninstall` 校验
精确删包，过期后新计划即重复卸载），原生后端门禁由 11 项合并为 10 项。Debian 13、Ubuntu 26.04、
24.04 amd64 以同一快照工件各通过 23/23 项、14 个作业/退出，安装 Incus 7.0.1，分别删除 6/4/4 个受管包；
见[验收记录](../reviews/2026-09-26-incus-host-action-7.0.1-acceptance.md)。原生后端 10 项入口未在本轮重跑。

围栏完整性修复（[审查](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-25-compute-contract-incus-review.md) §1.1、§1.2）：Provider
现在拥有 Incus 6.0.0—6.0.5 全部 `restricted.*` 键，要么显式写入严格值、要么要求不存在；VM 档也写
`restricted.containers.privilege=unprivileged`；隔离档由 `limits.containers` / `limits.virtual-machines`
写在 project 上；既有 project 带未受管的 `restricted.*` 键时写入前拒绝。新回归先在旧实现上失败再通过，
仅为单元层（fake daemon）；daemon 对跨档创建和已有实例冲突的实际拒绝、旧 `anas-forgejo-runners`
的升级收敛仍须在 M6/M2a 实机验收，不据此关闭 M2a。

租约归属（审查 §1.3，新增 R-106）：project 与 bridge 写入 `user.anas.consumer`、`user.anas.sandbox`
与 `user.anas.lease_credential`（租约证书指纹）；属于其他租约或被其他受限证书共享的 project 在写入前
拒绝，未标记 project 仅在无其他受限证书时采纳，`inspect` 同条件判定；Core 与 Provider 拒绝
`default` sandbox。宿主侧 image prune 与转发退役原已要求 project 带 consumer/sandbox 标记，而 Provider
此前从未写入，真实 project 上两者都会被阻止，本次一并补齐（仍待实机验证）。旧 controller 遗留的受限
证书若仍信任该 project，升级需运维先移除。仅单元层，多工作区同 daemon 的实机验收见 §10。

按 daemon 能力处理 7.x 限制键：`ensure`/`inspect` 读 `GET /1.0` 的 `api_extensions`，daemon 支持时写
`restricted.storage-pools.access=<storage_pool>`（7.0+）与 `restricted.virtual-machines.nesting=block`
（7.x，默认 `allow`）；`restricted.images.servers` 按 7.0.1/7.5.1 源码会连本地镜像的实例创建一起拒绝，
不能作镜像约束下沉，改为必须不存在（R-085 证据见宿主供给设计 §7.2；2026-09-26/27 已实机复现并测得强制范围）。一级发行版官方仓库
当前仍是 6.0.x，7.x 路径只有 fake daemon 单元证据；需在 7.0.1 LTS（Debian trixie-backports）与 7.5 daemon
上实机验证写入、默认值与存储池改配置时的拒绝。

2026-09-26 实机核验（接上段）：源码阅读先发现 7.5 默认给 VM 开嵌套虚拟化、限制为 `block` 时拒绝未显式
关闭的 VM，已改为在支持该限制的 daemon 上给 VM 档 profile 写 `security.nesting=false`。随后三台一次性 VM
分别跑 Ubuntu 26.04 官方 6.0.5、Debian 13 trixie-backports 7.0.1（经阿里云镜像）与 Ubuntu 26.04 Zabbly
7.5.1，`server-incus-fence-e2e.py` 的 16/18/19 项必需检查全部通过，覆盖第 1–3 条修复与 7.x 键；7.5.1 上
租约 VM 请求实际创建成功，显式开启 nesting 的请求被拒。第一轮宿主基线因物理网卡 03:00 定时断链 22 秒而
判定失败，已单独核实与 VM 无关。存储池改配置时的拒绝、VM 启动、ZFS、ARM64 与真实 Core 多工作区部署仍
未验收，M2a/M6 不据此关闭。详见[实机核验](../reviews/2026-09-26-incus-fence-native-validation.md)。

最新原生退役第三轮已完整通过：独立默认 Docker DROP 环境中，真实内核事务与实际
installed 退役后端分别验收。第一/二轮失败保留，第二轮诊断确认 Incus 暂留已完成操作
阻止退役，现由夹具等待自然消失并建立正例，不放宽产品清单判据。许可刷新后的读回、
最终保存或会话关闭失败已先以红灯复现，再统一接入一次有界撤回；失败与依赖阻止仍
保留。253个新工件源码输入、原始事件、退出及正常关机/宿主十项对照均独立核验，详见
[失败撤回与退役终态](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-26-incus-forwarding-failure-withdrawal.md)。
Core stopped 元数据/历史 grant 是显式夹具，额外故障注入仍是单元测试，真实
guest/Forgejo、自动运行 owner 和跨重启闭环没有因此完成。

重新核对保留目录后确认第六轮已通过，78 个当轮输入与本次开工前源码相同，17 项
唯一 run/pass 与 package 终态、正常关机及宿主十项对照均重新验证。随后新增显式
`retire`，复用现有确认动作和状态事务，在已停止/撤权/完全空闲后退役原内核对象，
保留墓碑与失败历史；同时修复 released 状态掩盖残留及最终会话失败丢失阻止状态。
本次新代码必须用新冻结工件验收，不把第六轮结果归因于这些后续修复。详见
[转发退役接续](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-26-incus-forwarding-retirement.md)。M10a/M10/M11/M12
保持未完成，真实 guest/Forgejo 的默认 Docker 路径没有因此被验收。

租约转发已从孤立执行器接入编译动作清单、共享确认与宿主状态事务。实际启用仍被
`forwarding_lifecycle_integration_unavailable` 阻止；确认不能绕过该门禁，也没有自动
续期。停用使用原回执，不要求已撤销的租约再次授权，保留拒绝规则和失败历史；残留
对象阻止宿主依赖拆除。新的内核轮次与真实 guest/Forgejo 验收严格区分，最新实际终态见
[转发许可接续](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-25-incus-forwarding-permission-continuation.md)。

默认Docker转发兼容性接续：增加宿主只读路由/filter policy诊断和固定warning，不把
早期nft ACCEPT视为最终放行，计数器不污染确认摘要。新受控报文入口使用真实Docker/
Incus bridge和本地namespace端点，区分原始DROP、精确临时许可、其他流拒绝及撤回。
产品尚未新增自动转发授权写入，M10/M11不由诊断关闭。实际终态见
[转发观察与受控实验](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-25-incus-forwarding-observation.md)。

该受控实验第四轮已在全新Ubuntu26.04 amd64通过9项：真实Incus bridge上的报文先
命中早期nft ACCEPT，仍被后续Docker默认DROP拒绝；精确临时许可后成功，其他源/端口
及更早显式拒绝仍受限，撤回后再次拒绝。生产观察器实际读回3条相关base chain并保留
未验证警告；归档、源码身份、正常关机与宿主原Docker/网络对照均独立通过。它关闭
因果定位与只读诊断，不代表自动租约转发授权、源防伪或默认完整产品部署已完成。

随后补齐元信息别名/重复和未知地址族的诊断拒绝边界，并重新编译执行第五轮；相同9项
在最终代码上再次全部通过。最终归档、220个输入、实际读取结果、正常关机与原宿主
完整对照已独立核验；第四轮记录保持原样，不把旧工件结果归因于新增代码。

联合停止链路继续分层核验：第八轮实际日志经有界Zstandard解压后，确认Runner已领取
任务，但固定工作流镜像拉取超时。第九轮使用明确可路由的全新隔离环境，已实际进入
payload并完成Core停止子测试；完整父入口仍因软删除registration计数检查而失败。
新增严格Core事件判定与只读软删除计数、在线scope API复核后，第十轮完整十阶段、
五个Core用例及六个宿主job记录通过，包括运行作业清理、口令停用、同账号重启执行
与失败清理保留证据。独立归档、正常关机和物理宿主对照相同；完整终态见
[停止与出站前置条件接续](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-25-forgejo-stop-forwarding-continuation.md)。
显式可路由夹具不能替代默认Docker DROP共存、完整业务部署或生产入站验收，不据此
提前关闭M10/M11，也不重写旧失败结果。

新的 `policy-loader-r1` 已在 Ubuntu 26.04 amd64 完成真实 build/export/repeat、十项
镜像门禁及五种Forgejo工作流。固定guest AppArmor加载器不再带入发行版通用userns
许可；普通程序仍拒绝、rootless OCI限额通过。原始事件、工件与导出摘要、正常关机和
物理宿主基线均独立复核。记录见[固定策略加载器](../reviews/2026-09-25-forgejo-fixed-policy-loader.md)。
随后以新工件和该已验收镜像接续 `forgejo-stop-r8` 的联合停止/停用/重新启用，结果单独
记录；M10/M12仍保留完整业务、VM/ARM64、正式发布及回滚等未完成范围。

2026-09-25 已定位后续镜像失败：不是guest策略拒绝或post-files失败，而是AppArmor包
维护脚本继承宿主TMPDIR，在chroot内调用mktemp时目录不存在。构建环境已固定为
chroot也可用的HOME/TMPDIR，私有cache/sources/output仍走原显式参数；先复现再修复，
不修改包脚本、额外挂载宿主目录或关闭安全策略。新镜像与真实停止链路另验，记录见
[构建chroot环境](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-25-incus-build-chroot-environment.md)。

2026-09-25 工具恢复后的构建接续：实际诊断确认Ubuntu构建Debian guest时缺少官方
keyring会让debootstrap警告后继续，现补齐构建前置验签条件及零退出不得掩盖警告的
拒绝路径。Ubuntu官方包的固定 `.gpg -> .pgp` 相对别名已由实机核实并增加精确兼容，
任意链接仍拒绝。缺keyring的真实CLI拒绝、未占用revision和进程回归已取得证据；新
镜像、自动guest策略及停止链路结果单独记录，M12不据此提前关闭。详见
[引导验签接续](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-25-incus-bootstrap-signature-validation.md)。

消费者侧继续补齐 Forgejo 管理账号生命周期：真实 Forgejo 15.0.7 与产品 helper/controller
在独立 Debian 13 amd64 VM 通过17项口令停用、同账号重新启用、重启、未知/替换账号拒绝
及不确定 controller 状态反例。Hook 的同一容器清理等待、期限下传和状态证明也已补回归。
这是 Forgejo M3 的账号子链路，不代表整个 Core/Compose 开关、真实在运行 guest 排空或
全部业务栈已完成，不改变 Incus M10/M11/M12 的整体状态。证据见
[账号生命周期接续](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-24-forgejo-actions-account-lifecycle.md)。

真实 Forgejo 接续另外发现并修复 Runner 的内部 CA 交付缺口：旧 one-job 夹具的手工
信任安装不在生产路径中。现通过同一 stdin token 通道追加校验过的有界公开 CA，仅供
单次 Runner 的 SSL_CERT_FILE 使用，不更改 guest 系统根或任意工作流镜像。默认配方
冻结新增 helper，须新不可变 revision 的独立 bake/boot/one-job 证据；详细状态见
[Runner 信任投影](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-24-forgejo-runner-trust-projection.md)，不自动关闭 M12。

该接续的实际终态已取得：新 `trust-r2` 完成真实烘焙与重复复用、9 项镜像/引擎门禁及
真实 Forgejo 五场景。没有手工 guest CA 安装，TLS 校验、隔离、资源回收和宿主最终对照
均通过。它关闭 Runner 进程的部署 CA 交付缺口，仍不是完整业务 Compose、工作流 OCI
checkout trust、正式签名发布或其他平台矩阵的替代。

第三十七轮全新 Ubuntu 26.04 amd64 已通过完整 Core 自动投影入口：五个外层阶段、主
测试与八个子项共九个 pass、撤销后拒绝的一个 pass，以及八个真实宿主作业。实际 CLI
初始化/导入/render/apply 使用生产 Hook/Provider，两个非 root 合成消费者获得独立
受限租约与控制网桥，业务网关保持。两个项目存在后的双向权限、第二份冻结部署激活后
私钥保持、清理和宿主撤销后不回退旧凭据均通过；VM 正常退出及宿主原 Docker 对照一致。
完整证据与失败链见[Core 投影接续核对](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-24-incus-core-projection-continuation.md)。
这不替代真实 Forgejo/AI Agent 部署、可启动或签名 guest 镜像、全部降级/故障恢复与
ARM64/VM 矩阵。下方按日期保留较早阶段，不把它们当作当前尚未接线的结论。

最新同工件矩阵已完成：第三十轮 Debian 13、第二十九轮 Ubuntu 26.04、第三十一轮
Ubuntu 24.04 的 amd64 环境各通过 **25 / 25 门禁、18 个作业及退出观察**。使用同一
`.8` 实验版本和经核对的源/工件摘要，三轮分别删除 6/4/3 个受管包，327/682/667 个
原有包及未托管依赖保留；26.04 对照特别预装 nftables/conntrack，实际未被移除。
三份归档、正常关机、物理宿主对照和无遗留进程/监听均已复核；这不是全部 75 项需求完成。
详细结果见[空池盘点与显式卸载接续](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-23-incus-storage-inventory-compatibility.md)。

第三十轮全新 Debian 13 amd64 的实际 CLI/HTTPS→共享 job→systemd 审批闭环已通过完整
**25 项门禁、18 个作业及退出证据**，包括真实控制桥认证/拒绝、五分钟自然过期、精确
删除六个受管包和重复卸载；327 个原有包及其他未托管依赖保留。修复了 Debian 空池清单
null 编码的只读兼容性，以及其维护脚本不停止 systemd daemon 导致删除后读回失败的问题。
没有清除失败 intent 或放宽外部服务归属；归档、正常关机与物理宿主对照均通过。
详见[空池盘点与显式卸载接续](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-23-incus-storage-inventory-compatibility.md)。
下文较早的 Debian 准备失败与第二十六轮状态是历史记录，不替代本轮真实终态。

后续已独立复核 Ubuntu 24.04 第十五轮的完整 23 项通过、14 个成功作业、公开归档摘要和
正常关机/宿主对照，证书 POST 的 base64 DER 修复有该发行版真实证明。Debian 第十六、
十七轮停在实验 Docker 环境的官方索引下载阶段，尚未运行产品审批，不冒充产品通过或
Incus 登记失败。当前证据见
[一级发行版核对](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-23-incus-distribution-matrix.md)。

浏览器第十九轮已核对真实证书，但发现维护页深链接在首次恢复 owner 会话前被临时匿名
能力列表重置。本轮补齐 Vue 响应式回归并修复实际 App 接线，前端构建与 96 项测试通过；
重新构建嵌入资源后，真实浏览器 8 项通过；旧外层收尾脚本的端口检查中断问题也已修复。
第二十二轮再次完整通过浏览器门禁、正常关机、实际 QEMU 退出 0 和物理宿主对照，终态见
[浏览器会话恢复接续](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-23-incus-browser-session-recovery.md)。

同日更早的完整结果：已安装审批入口 **23 项全部通过**，14 个共享 job 与 14 个真实 hostd 激活
相互对应。除安装/配置/登记/卸载、跨工作区和重放拒绝外，新增非 root Docker 容器的
控制桥 mTLS、错误 pin、无证书以及其他 bridge 拒绝；真实五分钟过期后的执行和旧计划
续签拒绝、新计划确认后可执行也已通过。本轮自动归档并正常关机，物理宿主全部对照相同。
源码/工件、失败与终态见
[消费者控制桥与确认过期记录](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-23-incus-consumer-control-bridge.md)。
该结果不替代受限消费者 project/配额测试、完整自动投影、浏览器重新确认交互、其余
发行版或正式签名发布；Module 仍保持 developing，M10 不整体提前关闭。

本轮继续修复原生测试实际暴露的服务期限、非 root relay 配置可读性、Ubuntu 26.04 daemon
拆包归属和网络枚举顺序误报计划漂移；对应回归先复现再修复，未清除旧 failed intent 或放宽
审批、归属、mTLS 和真实拓扑漂移校验。第五轮全新 Ubuntu 26.04 amd64 VM 的完整 **11 项**
原生后端门禁通过，实验 Docker 恢复其基线；该 VM 正常退出后，物理宿主 24 个已有容器、
17 个网络、卷、服务身份、配置、nft 和双栈路由均与本轮开始相同。
详细失败链、源码/工件摘要及终态见
[服务期限与原生供给接续](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-23-incus-service-execution-budgets.md)。

以下是主要发行版直接后端先前阶段的记录，不是完整 M10：另增
[`server-incus-host-action-e2e.py`](../../test-env/scripts/server-incus-host-action-e2e.py)
验证实际安装的 CLI/HTTPS owner、共享 job、一次性确认及 socket 激活的 systemd hostd。
独立入口使用明确的 native 实验版本与源码摘要，不冒充正式签名发行版；其审批和消费者
控制桥结果见上方最新记录，其他发行版、ARM64 和完整失败恢复仍须分别有真实证据。

本次沿用已有未提交改动，补齐宿主卸载的提前只读盘点：停止/冻结实例、池引用/卷、控制
网络端点和删除包时的共享 daemon 外部对象都须先排空。不完整清单不能当作空清单，
拒绝与取消不先撤销管理连接，也不留下不确定的变更 intent；删除阶段仍再次读回。
同时修复空网桥字段误匹配无关实例，并把 root Docker 客户端收紧到固定网络生命周期，
排除 connect/disconnect/prune 和容器操作。原生宿主门禁现有 11 项必需事件，新增保留卷
反例；不得用旧的 10 项结果替代新增验收。当前验证见
[宿主卸载接续核对](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-23-incus-host-uninstall-preflight.md)。

以下为本轮早期故障记录。真实宿主夹具首轮已通过确认拒绝与显式跳过，但安装因监督器继承的 32 MiB 文件大小限制
截断 APT 索引而失败。现已改为只限制日志管道，macOS/Linux 监督器回归通过，失败状态
与原 VM 磁盘保留，全新 VM 的完整 11 项重跑单独记录。不以删掉 failed intent 或降低
日志完整性门禁制造成功。非 root broker 的 16 项必需原生用例在内核 7.0 的隔离 VM
通过；物理宿主内核 5.15 缺少所需 `SO_PEERPIDFD`，该侧失败保留，不冒充 root/systemd
安装审批链路验收。

以下记录同日更早的原生与构建接续，不能当作本次新增用例的执行记录。

从干净 `master` / `0b6144887d6c1ecc89847be6d2773f139e8b7f23` 继续核对。新增回归先复现
Provider 合并旧 project 时保留 `restricted.devices.proxy=allow`，且 inspect 误报 ready。
实现改为两档都显式写入 `block`，ensure 收紧并读回，inspect 对缺失/漂移只读拒绝。
本机和指定 ln Linux 主机的完整 Provider 回归通过；Linux 首次执行还发现测试供给父目录
权限依赖 umask，现将夹具显式设为 0700，不放宽生产文件检查，保留原失败日志。

原可销毁 VM 生命周期入口扩展为 15 项必需通过事件，增加直接 proxy 反例和管理证书
重叠/撤销后的运行实例身份检查。本次在已有未提交改动上接续，已用指定 SSH 服务器中的
全新 Ubuntu 26.04 amd64 / Incus 6.0.5 VM 执行完整入口，15 项全部通过。旧管理证书撤销后
inspect 失败，新证书仍可 ensure/inspect，原消费者与运行实例身份不变；直接 proxy 设备
请求被 daemon 拒绝。清理回读、报告归档与 VM 正常退出已确认，不以该结果关闭整个 M6
或开放生产 ingress。详见[本轮验收记录](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-23-incus-native-and-shared-build.md)。

共享构建新发现并修复运行层绕过仓库镜像源策略的问题。三份 Dockerfile 的构建/运行基础
镜像均接入 `DOCKER_HUB_REGISTRY`，既有 builder 覆盖值优先，外部模块代理回退到
`GOPROXY_URL`；仓库共享代码离线和 Go checksum 边界不变。新增只读 `--json` 构建输入报告
及独立 VM 六次源码/staging 构建门禁，明确区分 build-only staging 与完整 Core 部署。

### 默认容器已验收范围（2026-09-22）

默认系统容器 Runner 的当前运行闭环已完成。`lab-r9` 的 cgroupfs 方案被实际限额门禁
拒绝；最终改为 engine 用户管理器内运行 Podman，保留系统侧只读文件系统与私有临时目录
限制，并修复冷启动的私有配置父目录所有权。真实 distrobuilder 的不可变 `lab-r11`
通过八个必需子项，包括 OCI create/exec 实际 0.5 CPU、128 MiB、32 PID 与 NNP=1。
真实 Forgejo 15.0.7 的正常、显式失败、controller SIGTERM 取消和 SIGKILL 后保留 state
恢复均通过；四场景结束均确认工作状态、实例、根盘和 registration 清空，未授权仓库
始终 waiting、无计算资源。详细证据和宿主收尾见
[闭环记录](../reviews/2026-09-22-incus-onejob-closeout.md)。

M4a/M5a 的验收范围是上述默认容器链路。独立 VM/ARM64、Ubuntu AppArmor 兼容性、
state volume 丢失、Forgejo 网页取消、正式签名分发、容器镜像构建工作流及生产 ingress
仍分别留在原里程碑，不能由本次 shell 作业矩阵替代；Module 继续 developing。

以下是前轮阶段记录，不表示这些故障仍是当前阻塞。

本轮完整 lab-r5 在 Ubuntu/Debian 独立 VM 中复测，已确认 image 根目录 0700 导致非 root
服务 CHDIR 失败，以及 runner-engine passwd 主组与 service GID 不同导致 newuidmap 拒绝。
配方已修复 guest 根目录与主组，保留私有归档/home 和全部 Incus 围栏。原生组合对照与真实
one-job 接续以[本轮记录](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-22-incus-onejob-runtime-completion.md)的实际终态为准。

以下为前轮引擎复测与 scope 容量修复记录。

MCP/SSH 已恢复，在 ln 新独立 QEMU VM 中原样恢复 `lab-r4` 复测。Provider 与 Runner CLI
仍通过，但 35 秒 19 次 engine 探测失败，服务保持 inactive/dead；根因尚未证明。新增
staging 空间准入和固定 boot-jobs 诊断，避免将 tmpfs 耗尽误归因给 guest。另先复现再修复
controller 在失败补偿后漏计本轮 scope 名额的问题；回归同时覆盖占位和确认清理后的释放。
详见[本轮核对](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-22-incus-engine-recheck-scope-capacity.md)。不修改旧镜像、
Podman/Incus 隔离策略或生产 gate，M5a/M12 与 30/75 不据局部结果提升。

以下为前轮 SSH 不可用时的准入切片。

本轮指定 ln 的 SSH 在握手阶段关闭，未运行新 VM 或修改已有 Docker。已补齐 guest starter
在 token 目录创建/读取前的有界 rootless engine 准入，八项 shell 行为测试和 controller
补偿场景通过，并接入 CI。原生镜像测试新增有界等待及仅固定类别的服务诊断，仍须真实
API 成功，不能用诊断放行。没有重新烘焙或改变 `lab-r4`，也没有把 exit 125 标为修复。
实际代码、门禁与远端边界见[引擎准入核对](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-22-incus-runner-engine-admission.md)；
真实 one-job、更新镜像与故障根因仍待指定通道恢复后验证，M5a/M12、30/75 和生产 gate 不变。

以下为前轮完整构建恢复切片。

恢复 `anas-runner-bake-bzsj8q` 实验机后确认 `lab-r2` 失败，补充只保留固定阶段的发布侧诊断。
`lab-r3` 指向 hooks，实际控制复现 post-files 改写 resolver 失败；配方改为 guest tmpfiles
规则并显式声明 init 包，原生打包/链接测试通过。另新增真实 Forgejo 15.0.7 repo/org API
门禁，修复客户端重定向、响应有界完整性与错误净化，并按实际 nullable queue 语义兼容。
`lab-r4` 已完成真实全量烘焙、不可变归档/复用、Provider 导入和受限 guest 启动；实际 Runner
及 one-job CLI 通过，但 rootless engine API 退出 125，整体镜像 gate 仍失败。最终真实
Forgejo repo/org API 通过；VM 已正常退出，物理 Docker 前后基线一致。完整构建、测试和收尾以
[恢复核对](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-22-incus-runner-build-recovery.md)为准；
one-job、正式发布及其他架构/隔离档仍未整体验收，M12/M5a 与 30/75 不据局部结果提升。

以下为前轮 copy 路径和构建取消切片。

在 ln 的另一新建独立 QEMU VM 中启动默认 Runner 的真实 distrobuilder 构建。发现
冻结输入位于 `sources/forgejo-runner`，而 copy generator 使用裸文件名；先复现 Go 与
原生工具反例，再修正共用配方，两档结构检查及真实打包字节正对照通过。原构建仍在基础包
下载阶段时取消，原 revision 的实际重试被拒绝，attempt 身份/内容保持不变。完整镜像尚未
产出，不将小型 pack 夹具或 Runner CLI help 算作 one-job。新增完整镜像导入/启动/engine
测试入口，完整运行待真实产物；见[构建核对](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-22-incus-runner-bake-validation.md)。
M12、M5a、30/75 与 production gate 不变。

以下为前轮 btrfs 容器生命周期切片。

继续使用 ln 的新建独立 QEMU VM，未使用业务 Docker。新增可复现的
`server-incus-lifecycle-e2e.py` 与共享客户端原生测试；实际 btrfs 池、两份 Provider 租约、
同名容器、stdin、磁盘写满、取消后的独立删除及直接超配/host disk/跨租约接网反例通过。
真实缺陷是最小安装遗漏 `dnsmasq-base`：推荐依赖被 `--no-install-recommends` 排除，网桥
创建失败；三份声明式配方已补齐，并验证预装 helper 不被卸载。完整经过、平台范围和清理
见[容器生命周期核对](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-22-incus-container-lifecycle.md)。镜像是测试夹具，
不是正式 distrobuilder/Runner，M6/M10/M11 与 30/75 统计不据此整体提升。

以下为前轮 CLI/KVM 验证切片。

操作者改为指定 `whl@ln.hlong.wang:2200`，并明确不得修改既有 Docker 服务。本轮在新私有
目录及隔离 namespace 执行 Linux 回归；宿主 Ubuntu 22.04 的 13 包中 11 包成功，宿主动作
和执行器各有失败，原始结果保留。八项强制原生网络用例通过。实际探测确认 KVM ioctl 和
独立 QEMU 启动可用；没有将 Ubuntu 22.04 纳入默认安装范围，也没有升级物理宿主内核/软件包。

独立 KVM 实验机使用 Ubuntu 26.04、1 vCPU/1 GiB 和用户态网络，不接入现有 Docker。相同
宿主动作/任务执行器二进制在干净实验机全部通过；真实 Incus CLI 首次暴露 `protocol: lxd`
配置错误，修正为 `incus` 后重复/并发初始化、错误 pin、跨 project 和撤证拒绝均通过。
未用旧配置自动覆盖来“迁移”；旧实验需新私有配置目录。另修复本机并发锁创建 ENOENT，
独占创建与已存在打开分离后连续 40 轮通过。最终本机全仓/竞态及实机证据分别记录，不互相替代。

前轮 Forgejo 取消清理、未确认创建、持久退役和三份共享构建缺依赖的修改现已验证，并补齐
双语技术说明。全量测试、清理、Docker 基线及未完成范围见
[ln Linux 验证](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-22-incus-ln-linux-validation.md)。M6/M11、30/75 和生产 gate
保持不变；QEMU 操作系统成功启动不是 ANAS `incus_vm` 产品 guest 生命周期通过。

以下为前轮 finance 受阻后共享客户端边界的历史切片。

本轮远端只读预检被工具安全检查拦截，未执行；没有绕过拦截或处理上轮四个诊断目录。转而
修复进入真实消费者验收前发现的共享客户端问题：旧实现可跟随链接覆盖外部文件、替换另一
租约凭据，并把整个消费者环境传入 CLI。先用七个顶层回归实际复现，再实现受上下文约束的
凭据锁、完整 TLS 校验、私有目录/文件身份、不覆盖读回以及最小子进程环境与输出上限；另补
四个锁/特殊文件/输出/初始化回归。Provider 和 Forgejo controller 的本机相关包回归通过。
凭据准备幂等不等于 `remote add` 或重复 `New` 已实机验证。btrfs、guest、配额、one-job 与
旧诊断状态清理仍待授权通道可执行后继续，M6/M11、30/75 和生产 gate 保持不变。核对见
[共享客户端边界](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-22-incus-client-credential-boundary.md)。

以下为前轮独立 daemon 存储验证记录。

独立 daemon 的存储 API 已在同机完成创建、读回、删除与消失确认。实机发现同步 POST 返回
HTTP 201 / envelope status_code 200，宿主客户端原来误报未确认；先在旧二进制复现，再以
限定 POST 的响应处理修复。GET/其他方法的 201、异步接受、冲突错误及任意其他 2xx 不放行。
真实 Provider 的 dir/缺失池拒绝、重复操作、缺失 project inspect 和错误 pin 通过，完整
project/network/profile/trust 库存未改变。新增固定独立 socket、私有 PID/net/mount namespace
与 tmpfs 状态的可重复原生入口；不安装系统软件包，不启用生产 ingress，不执行 guest/VM。
本轮范围和旧 CLI 超时的诊断边界见
[daemon 存储验证](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-21-incus-daemon-storage-validation.md)。

以下为前轮原生网络读回修复记录。

同机接续已修复 nft 原生读回、地址/前缀长度分列格式及 namespace 夹具污染。nft 使用符号
协议输出，拒绝歧义数字 EtherType；回包 ifindex 由只读内核 GETRULE 取证并用 GETGEN 绑定
完整 JSON，不从设备名学习替代身份。跨 netns veth 夹具保留生产数值索引检查。八项强制原生
门禁、三轮乱序批量及宿主网络包 Linux 回归已通过；包含真实错误 EtherType 和读回期间规则
generation 变化反例。完整证据、最终清理及本地门禁见
[原生读回修复](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-21-incus-native-readback-fixes.md)。生产 gate、30/75 与
M6/M11 退出条件不变；本轮未重跑 daemon 建池或实际 guest/VM 矩阵。

以下为首次指定主机执行的历史记录。

操作者指定 `whl@finance.hlong.wang` 后已实际运行 Linux 测试，不再只有 macOS 回归与交叉编译。
修正远端测试目录权限与源码映射后，12 个选定包中 11 个完整包退出成功，Runner 的 Incus 定向
和原生 broker 所需用例通过。独立 HTTP 原型 20 项行为检查通过；强制内核用例仍有 4/7 失败，
涉及 nft 读回、veth 对端和 namespace 批量干扰；未解除生产 gate。独立官方 Incus 6.0.5 仅验证
到 daemon 响应，后续建池超时；无 `/dev/kvm`，不能勾选 M6。宿主规则/容器集合/namespace 与
前置基线一致，路由仅 RA 到期时间变化。完整结果与保留证据见
[指定 Linux 主机验证](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-21-incus-finance-linux-validation.md)。

以下为前轮内部启动装配切片。

本轮补 `ControllerCoordinator.StartHostWorkspace` 与 `HostActionService.StartIngressWorkspace`。
后者使用实际服务 owner context、同一协调器和内部构造的 HostObservationInvoker，不接受外部
观察 invoker。私有文件的 scope 必须匹配启动工作区；准入成功不是首次对账或生产可用证明。

工作区读取器在认领前核验真实路径：请求、私有凭据、HTTP 日志和 Traefik 输出不可相互包含，
不能暴露整棵 Core 状态。捕获目录身份、原始注册文件与 renderer 的文件身份/内容，进入原围栏
前再复核；替换目录、同内容换 inode、脚本变更与硬链接拒绝。启动前失败只关闭本次新开读取器，
不释放其他 owner；请求目录丢失拒绝发布，但不作为旧 Traefik 清理凭据的失效条件。
这仍是受信同 owner 的内部启动装配，不是非特权进程或挂载安装器；实机开关保持关闭。见
[启动边界核对](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-21-incus-workspace-launch-boundary.md)。

以下为前轮跨进程围栏切片。

本轮恢复连接并补齐上轮文档复验。`WorkspaceReaders.NewControllerService` 将文件日志装配为
`WorkspaceStateStore`：复用现有 `.anas/state/lock`，先持久化绑定原日志目录路径摘要与设备/inode
的未清理标记，再持共享锁运行；完整排空与原读取器关闭后才清除。进程死亡释放 flock 不会清除
标记，恢复不能用缺失、损坏或另建的日志目录替代原记录。

Runner 的工作区独占写锁在等待时和成功获取后检查同一描述符，所以独立 `credential rotate`、
本地管理员轮换、直接应用写调用及锁内恢复不能绕过正在运行/待恢复的中介。它们明确拒绝，不
新增无认证的自动排空 RPC；纯共享读仍可用于诊断。该机制已接入工作区读取器装配，不是已安装
生产服务，低层裸 FileStateStore 仍仅为显式实验入口。测试和兼容边界见
[跨进程工作区围栏记录](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-21-incus-workspace-process-fence.md)。

以下为上一轮普通队列接线切片。

本轮补普通 `jobexecutor.Executor` 的领取前屏障，`anasd` 显式向普通部署/维护队列和宿主队列
注入同一个协调器。apply/start/stop/restart/rollback、本地管理员轮换及其他由该 worker 领取的
写任务都先排空目标工作区；等待不占 running 位置或工作区写锁。失败以未执行的 failed 终态
记录，取消等待不能让下一任务接管未完成清理。终态写入丢失或补偿待确认时保留原屏障。
排空前及实际执行前重查持久 actor；bootstrap/enrollment 仍只限原事务的 apply。
该路径不包含独立本地 `anas credential rotate`，也不是生产中介启动器。实现与验证见
[工作区任务排空核对](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-21-incus-workspace-mutation-gates.md)。

以下是前轮宿主配置任务切片。

配置变更不再只依赖调用方手工停止中介。共享 `HostActionService` 在确认配置任务真正开始前，
通过同一个 `ControllerCoordinator` 阻止替代实例启动并排空受影响中介；等待期间任务保持 queued，
队列仍可执行旧清理需要的只读调用。scope 配置只影响目标工作区，宿主供给/卸载/prune 排空全部
登记工作区。排空失败拒绝未开始任务，保留原中介；成功屏障绑定完整 job/调用/参数直到确认终态。

共享宿主服务的正常取消路径先关闭新配置准入，保留 broker/执行租约至中介排空；失败不自动
重试，可信所有者可显式继续清理。已加入真实 Controller/文件锁/共享队列/确认账本的联合回归，
但宿主/Traefik/探测和 root 执行仍是明确夹具。生产 launcher、跨进程恢复及实际网络验收未完成。
具体边界见[配置与排空协调核对](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-21-incus-ingress-coordination.md)。

以下为前轮中介所有者切片，其中配置协调待办由上述实现推进。

本轮将无凭据宿主观察接入现有私有配置交付、WorkspaceSource 和 Traefik 读取器；Host/direct
两种配置严格互斥，Host 模式不交付 Incus 证书，也不回退直连。增加 `ControllerService` 复用
原 Controller/journal：首次完整对账后才报告启动，停止清理失败保留同一 flock 和旧读取器，
显式重试只排空、不发布，完整清理后才关闭资源。没有启动或安装生产中介，observer 配置变更
仍须由未来安装协调器与此排空屏障连接。实际验证见
[中介所有者与配置装配核对](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-21-incus-controller-owner.md)。

以下是前轮观察配置交付切片。

本轮补 `incus.ingress.observer.plan` / `incus.ingress.observer` 配置动作。scope 由宿主根据活动
部署和已验证本机连接自动生成，不再要求运维手写授权 JSON；交付/refresh/disable 都走现有
计划确认机制。既有宿主状态记录 pending/enabled/disabled 和摘要，写入中断阻断观察，已撤销
文件回放不能复活。CLI/HTTP observer 分支、OpenAPI 与生成类型同步，卸载要求先撤销 scope。
这不是默认启动生产中介，也不将自动生成配置称为原生验收完成。详见
[配置交付与撤销核对](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-21-incus-observer-configuration.md)。

以下为前轮观察处理器切片；其中 scope 自动交付待办由上述实现推进。

本轮将 `incus.ingress.observe_http` 注册到既有编译宿主动作清单，复用共享 job、对端/执行绑定、
审计与终态监督，没有增加监听器或通用命令入口。Linux 后端读取固定 observer scope、受管宿主
连接 bundle 和已登记工作区，持有现有共享锁，核对活动 Core 快照后，通过固定回环 mTLS 与本机
只读 veth 查询取得新事实。管理凭据不交给中介；这不是签发了一张 daemon 只读证书。

投影升级为 v3，补 workload 和隔离档绑定；共享 job 在入队、恢复与执行绑定处拒绝跨工作区 scope。
`HostProjectionReader` / `HostObservationInvoker` 已连接无凭据中介和共享服务的调用路径。
scope 仍需受保护的显式安装输入，尚无自动交付/轮换或生产中介启动，生产发布开关不变。具体边界与
验证见[受限宿主观察接线](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-21-incus-host-observation-wiring.md)。

以下观测与生命周期段落为上一轮切片，root 处理器未接线的历史表述由本段更新。

观测与生命周期续作保留前轮镜像供给的已暂存/未暂存修改，未切换分支、提交或推送。
先实际复现未托管/错误 workload 被接受、安装授权可被调用方扩大、JSON 大小写字段混淆、旧
宿主观测响应重放、取消后仍接受结果，以及路由消费期间身份改变后仍报成功，再修复相应调用路径。
读取器接入执行器独立 Observer；暂停/停止/恢复与失败清理使用真实 mTLS 和文件 journal 联合回归。
这不是服务端只读证书供给、root 观测处理器或生产服务装配；这些缺口继续保留，生产 ingress 不启用。
本轮细节与实际检查见[观测与生命周期核对](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-21-incus-observation-lifecycle.md)。

以下是前轮镜像供给切片，验证结果不能自动沿用为上述代码的结果。

从干净 `claude/forgejo-docs-audit-20260920` / `3f5242e` 直接继续实现，未切换分支、提交或推送。
实际先复现重复镜像 staging 冲突、unified 片段越界、取消被忽略、供给元数据漂移和导出缺少二次
哈希的问题，再补实现与回归。发布侧新增完整历史 bundle，原发布脚本使用同一入口，避免目录引用
历史镜像但只导出本轮两份工件。合成字节集成覆盖归档、打包、冻结选择和 Core 供给，没有伪造真实镜像。

Provider 同时修复就绪误报：登记证书前精确读回全部受管 project 围栏与四项配额；profile 配置和
设备属性严格匹配。完整只读 inspect 核对网络、profile、受限证书和冻结镜像，撤销证书后保留 project
但不再 ready。Incus 包修订号提升为 `7.3.0-r2`，不改变上游版本、持久格式或 `developing` 状态。
详细反例、变更与实际验证见[镜像供给与就绪性核对](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-21-incus-image-supply-readiness.md)。

生产 ingress 的完整生命周期、独立身份、VM/TAP、health 与服务装配仍有实现缺口；正式镜像信任链、
真实 Linux/Incus/KVM/双栈/one-job/回滚/prune 验收也未完成。不得仅因本轮本机回归而标记文档全部完成。

### 历史接续状态（2026-09-20）

本次接续在 bridge prerouting 增加原始 ifindex/MAC/获批端口绑定的回复入口，和 inet 许可同事务
创建/续租/撤销；两侧均须读回。conntrack 改为完整双向元组与默认 zone 的精确清理，许可未撤销
不得删连接。新增真实包与 conntrack 原生测试源，但本轮只编译，没有 native 通过证据。
完整生命周期、独立 Incus 身份供给、VM/TAP、health 与生产装配仍待完成；见
[回复来源接续核对](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-20-incus-reply-origin.md)。以下地址段落保留前一切片的范围。

本次继续补 `.address-routing.json`、宿主独立 policy/table、设备绑定 `/32` 与永久邻居，接入
hold/route/permit/inventory/release。通过终止 unreachable 防止旧设备路由消失后沿普通 bridge 路由
跟随地址复用，不是 DHCP reservation。故障测试复现并修复地址创建失败缺少 publication 回执导致的
普通撤销阻塞；新增原生 FIB 反例加入必跑清单，尚未原生执行。
当前仅为 container veth 前向候选，不覆盖反向旧连接或 VM/TAP；真实身份、health 与服务装配仍未完成。
精确变更与本轮验证见[地址路由接续核对](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-20-incus-address-routing.md)。

前轮 MCP 中断后的文档已在本轮补写并读回；当前核对与本轮结果见
[实现恢复记录](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-20-incus-ingress-recovery.md)。以下日期小节保留历史，不代表当前代码均未测试。

当前 `anasd` 保留需求规定的 root/root 身份，通过固定安装策略和独立 systemd 进程身份准入，
不再要求非 root TLS/状态迁移。历史切片中的该前置判断已撤回。安装器、CLI/Web 计划/确认/
执行、共享 Store 与五分钟确认 ledger 已连接；参数从结构体进入 job map 后的规范化往返已补回归。

宿主供给代码生成并验证专用官方 APT 配置，按实际资源读回后记录归属；控制防火墙只作用于受管
bridge/endpoint，不影响无关宿主 IPv6 转发。私有 bundle 携带宿主观察架构和存储池，Incus Hook
自动导入既有 Secret Store。完整显式远端配置仍独立处理；自动来源在恢复 Env 后也必须重新检查
原 bundle，不能用旧凭据掩盖撤销或漂移。

Provider 及 Forgejo/AI Agent 的 compute 服务现在经受管资源投影连接相同控制网桥，业务网络
仍是默认出口；Compose 静态解析和真实网络可达性分别记录。镜像供给使用冻结 catalog 和原字节，
没有生成虚假 fingerprint，也没有把镜像工件完整性当成 guest 启动成功。

显式镜像 prune 的 plan/apply、一次性确认、锁定工作区视图、引用保护和删除读回已有代码，真实删除未验收。
入站已编码完整身份回执、可取消锁、真实 Docker/procfs/nsfs 核验及 opened-netns 执行器。
本轮补受管 nft 基线、先许可后拒绝、有界原生 JSON、精确 AST 与独立 installing/installed/removing/removed
归属记录；专项及竞态回归通过，namespace/nft 原生门禁仍待执行。
尚未完成的实现包含生产 ingress 的真实地址分配生命周期、health 身份与入口装配、正式签名镜像发布、
部分失败 intent 的受限恢复及非 systemd 启动；另有真实 Linux/Incus/KVM/双栈/one-job 验收。状态保持
`developing`，不得将这些代码接线作为整项需求完成。实际检查见
[中断恢复与集成回归](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-19-incus-integration-recovery.md)。

废弃分三批，都是**归属地修正**而非取消：R-056 因镜像改为命名引用而不再需要结果通道；
R-097/R-098 迁往[凭据轮换](credential-rotation.md)；R-058 等 22 项迁往
[宿主特权动作通道](host-action-channel.md)与[统一动作 ABI](action-abi.md)——它们都是被 Incus 撞
出来的 Core 要求，没有一条是 Incus 自身的。

M10—M12 来自「默认可用，高级可替换」这条产品原则（[Core 实现标准](../../docs/architecture/core-implementation-standard.md) §4）：
现状要求运维先手工装好 Incus 并烘焙镜像，按该原则的判据这等于服务在默认情况下装不上。设计见
[Incus 宿主供给与镜像烘焙](../../docs/architecture/incus-host-provisioning.md)。

M8a 的共享构建门禁已由 `go run ./cmd/check-shared-build` 落地：校验路径存在、Dockerfile
共享 COPY、Compose 命名上下文和 Module revision 触发路径。现有实现已配置 Incus 的 Compose
`additional_contexts.shared`，以及共享库消费者的 `internal/computeclient` revision 触发路径。
M8 的长驻实例档仍未开始，与这条 CI 校验分别验收。

### 1.1 2026-09-18：直接工作树修复与实际验证

- 已修复动作 ABI 两份测试的同名 helper 编译冲突，以及 dispatcher 测试目录未显式满足 0700
  导致的失败；没有降低正式 Secret/Store 权限检查。Linux Module 执行改用 daemon-owned
  `CommandContext` 守卫启动，保留现有 pidfd/进程组监督，未给子进程清单门禁加例外。
- 已修复真实配置到 Hook 的证书变量断层：规范 `*_CERTIFICATE_B64` 校验后派生运行时
  `*_CERT_B64`，不以原始环境别名替代缺失的规范输入。endpoint 与消费者连接/证书投影纳入
  敏感配置；Provider 拒绝重定向、异步确认、超限响应和不安全 endpoint，错误不回显服务端原文。
- 已增加 `ArtifactArchive.BuildOnce` 及显式 `incus-image-artifacts build`；原生 Linux root
  发布构建机预检、sealed ELF、冻结配方、持久尝试、同 revision 复用与失败保留均已编码。
  本机回归通过，但真实 distrobuilder 未执行，也未将构建入口加入 apply 或宿主动作。
- 已补 HTTP 策略/Planner 与 executor 事务测试：固定认证、命名冲突、绕过客户端的恶意字段、
  旧 reservation、每步发布/撤销故障、无回执副作用、未知外部工件及地址保留等本机回归通过。
  这些测试使用内存适配器，不证明真实 nft/conntrack/Traefik 状态。

实测环境为 macOS arm64、Go 1.26.6；Docker CLI 存在但 daemon 不可用，没有本机 Incus/KVM。
相关 Linux 测试源码已对 amd64/arm64 交叉编译，但不能据此登记原生执行通过。
`check-shared-build` 静态校验通过；全仓门禁中的 `check-upgrade-tests` 另发现已有 `ai_agent`
缺少升级测试登记，该项不属于 Incus 实机证据，未通过删除 Module 或放宽门禁规避。
全仓测试、竞态、文档与最后工作树核验结果统一记录于本轮 review。

剩余实施顺序不变：统一动作 ABI 的产品入口迁移与宿主通道 → 安装/盘点/卸载及控制网络发布 →
生产入站的受信观察、地址保留、防火墙和路由适配 → 默认 guest 配方、签名分发/导入/回滚恢复 →
发行版及双 interface 实机矩阵。保留范围的长驻实例、TCP/UDP 和其他发行版不得借本轮提前启用。

## 2. M0：Contract 改形（已完成）

七个运行时操作换成 `ensure` / `inspect` / `revoke`。理由记录在
[compute Contract 技术文档](../../contracts/compute/docs/technical.md)：Provider operation 的唯一
runtime 是 `compose_run`，只在 apply 时跑一次，且 ABI 只传 `ANAS_RESOURCE_*` 环境变量，没有 stdin
流——`exec_stdin` 承诺的 Secret 通道在这条 ABI 上无法实现。

- [x] `contract.yml`：interfaces 改为 `incus_vm` + `incus_container`，identity 改为
      `consumer` + `resource_id`；
- [x] schema 重写为租约：`resource.yml`、`ensure-request.yml`、`sandbox-result.yml`、
      `inspect-request.yml`、`inspect-result.yml`、`revoke-request.yml`、`revoke-result.yml`；
- [x] 删除 `create`/`exec`/`instance`/`list`/`delete` 七组实例 schema；
- [x] 中英 README 与技术文档改写，去掉固定 `anas-forgejo-runners` 的单消费者假设。

## 3. M1：Provider Module 骨架（已完成）

- [x] `modules/incus`：manifest（`category: compute`、两个 interface 的
      `contracts.provides`）、`providers/compute/incus_vm.yml` 与 `incus_container.yml`、Hook 与
      双语文档；
- [x] 敏感配置 `endpoint`、`server_certificate_b64`、`admin_certificate_b64`、`admin_key_b64`，
      Hook 在任一项缺失或不是对应类型的 PEM 时于 apply 早期拒绝；
- [x] 部署边界：只有一个 run-only Compose 服务，无端口、无 Traefik label、无卷、无宿主 socket；
- [x] 在 `.github/images.json` 与 `.github/modules.json` 登记 `anas-incus-provisioner`。

## 4. M2/M2a：Provider operation 与隔离（实现已落地，围栏真实验收待办）

- [x] `ensure` 幂等：project 存在则合并配置后 `PUT`，不存在则 `POST`；不覆盖无关的 `user.*` 键；
- [x] 写入后读回全部受管 project 围栏与四项 limits 的精确总量，不满足即 fail closed 且不登记证书；
- [x] 证书登记拒绝两类越权：已被无限制信任的证书、已绑定其他 project 的证书；
- [x] 配额映射：Contract 的每实例上限乘以 `max_instances` 写成 project 总量；
- [x] project 封禁 device/raw config/挂载/低层配置；`incus_container` 额外写入
      `restricted.containers.privilege=unprivileged`；
- [x] 显式收紧并读回 `restricted.devices.proxy=block`，避免合并时保留历史 `allow`；两档回归及默认容器直接 daemon 反例通过，完整 VM 设备矩阵仍待验收；
- [x] 证书固定用精确 DER 比对，失配无继续分支；
- [x] `inspect` 只读且分开报告四个标志；`revoke` 撤销证书、保留 project、幂等；
- [x] 错误可归因到具体参数且不回显凭据，配套回显测试。

## 5. M3：Core 的 compute Resource 支持（已完成）

- [x] `internal/runner/compute.go`：租约校验、客户端证书生成与拆分、server fingerprint 计算；
- [x] `materializeResourceSecrets` 为 compute 生成稳定 keypair（重复 apply 不重签），并拒绝两个
      消费者共用同一 sandbox；
- [x] `ensureResourcesFor` 只把证书半边交给 Provider，私钥不经过 Provider；
- [x] `publishModuleResources` 投影 `ANAS_COMPUTE_RESOURCE__*`，私钥标为敏感并按消费者作用域隔离；
- [x] `saveResourceReady` 记录租约事实，只存 Secret 引用；
- [x] `internal/runner/compute_test.go` 覆盖凭据稳定性、消费者隔离、sandbox 冲突与租约校验。

## 6. M4/M4a：共享 Incus 客户端库（默认容器验收已完成）

- [x] 共享包位于 `internal/computeclient`，消费者 Dockerfile 从命名 `shared` context 复制源码，
      用 Go module 模式与 `GOPROXY=off` 编译，不从网络拉取共享包；
- [x] create/start/exec/stop/delete/list/janitor 由共享库实现；Forgejo 保留业务适配层；
- [x] 读取消费者租约，校验镜像摘要、实例前缀、配额和 guest 入口 allowlist；
- [x] 实例请求不开放 device、raw config、挂载或 profile 覆盖；Secret 经 stdin；
- [x] 默认容器档真实 exec 取消和运行中 controller SIGTERM 的独立清理已验收，证据登记到 §10；超时/失败补偿已有回归。
- [x] 独立 VM 档的 exec 取消与独立回收于 2026-09-26 在 Incus 7.0.1 嵌套 KVM 上通过（M6）；ARM64 仍未覆盖。

验收：要求文档 §7 第 1—5 条。取消的原生证据与补偿单测分别登记，不混为同一矩阵。

## 7. M5/M5a：Forgejo 迁移（默认容器 one-job 已验收）

- [x] controller 使用 `internal/computeclient` 并读取消费者私有租约环境变量；
- [x] manifest 通过 `dependencies.contracts` 与 `resources.requires` 接入 compute，默认
      `incus_container`，VM 由消费者显式选择；
- [x] 保留既有 sandbox 名 `anas-forgejo-runners`，不要求迁移数据或重建 project；
- [x] 默认容器真实 one-job 验证 ephemeral 注册、stdin token、正常/失败后的销毁、SIGTERM 取消及 SIGKILL 后保留 state 的恢复回收。
- [ ] VM/ARM64、state volume 丢失、网页取消和容器镜像构建工作流仍须分别验收。

验收：要求文档 §7 第 6—7 条。Forgejo 自身的应用与身份验收仍归其私有计划。

## 8. M6：真实宿主验收（默认容器部分完成，完整矩阵待验收）

需要独立 Incus 宿主；容器档可先在无 KVM 的 Linux 宿主验证，VM 档另需 KVM。没有 KVM 不应
阻止容器档用例编写与执行，但不能以容器结果替代 VM 结果。

- [x] 固定 daemon 版本、架构、镜像 fingerprint 与 project/profile/network 配置（Incus 7.0.1 / amd64 / btrfs，夹具摘要记录在轮次 manifest）；
- [x] 生命周期脚本支持两档，并新增宿主所有者脚本与双栈出网脚本，记录前置条件、反例、退出码和失败清理；
- [x] managed bridge/project 兼容性后跑单租约生命周期、同前缀双租约隔离、配额、证书轮换、取消回收（两档，2026-09-26）；容器档 crash 回收见 M5a；
- [x] 记录两档启动与典型作业耗时，证据关联输入摘要、环境与日期，见 [两档生命周期](../reviews/2026-09-26-incus-vm-tier-lifecycle.md)。

2026-09-26 的真实两档运行同时暴露并修复了三处回归（IPv6 过滤要求 `br_netfilter`、`Inspect` 在 7.x CLI
上恒为 missing、VM 磁盘预算漏算 `size.state`），详见上方当前接续状态与审阅记录。ARM64 与 ZFS 仍未验收。

退出条件：§10 对应真实宿主用例全部有可复现证据，再评估 Module 的 release 准入。

### 8.1 M7：系统容器档

实现已落地；保持非特权 project 约束和默认容器档。真实隔离、配额与网络行为与 VM 分档记录，
共享 M6 的测试设施，不额外宣称已完成宿主验收。

### 8.2 M8a/M8b：共享构建与 staging 路径

- [x] `cmd/check-shared-build` 校验共享源码、Dockerfile COPY 与 revision 触发路径；
- [x] Compose 提供 `ANAS_SHARED_BUILD_CONTEXT` 覆盖入口；
- [x] 从源码 checkout 和 staging 布局分别验证实际 Compose 解析及构建（2026-09-23，三镜像六次无缓存构建）；保留真实 build 输入，不冒充完整 Core 渲染部署；
- [x] 在 Module 双语技术文档中给出覆盖值应指向匹配版本的完整仓库源码根的绝对路径示例，注明源码不存在时不能本地构建（2026-09-18）；命令模板未作为实构验收运行。

R-084 从 M8 移到此处；退出条件是覆盖路径可用且文档同步，不能只凭变量存在判定完成。

2026-09-18 增加 `check-shared-build --source-root /... --staging-root /...` 静态预检与
`staging_test.go`：强制显式绝对 shared context，对实际存在的共享构建 Module 核对 Compose、
Dockerfile、构建目录及 shared_paths 的文件集合、字节和执行位；没有匹配模块、源码漂移、特殊文件
和被枚举到的符号链接都拒绝。它不验证完整 deployment manifest、不加载部署环境，也不调用 Docker。
当日测试源码已编写但未运行，静态预检没有代替两条路径的实际构建。

2026-09-23 在独立 Ubuntu 26.04 / Docker 29.1.3 / Compose 2.40.3 VM 中完成三镜像的
source/staging 六次 `--no-cache` 构建。实际 Compose 解析、缺少 shared override 的静态与
真实构建反例、非 root 镜像探针、输入复核、业务二进制及固定 Incus CLI 摘要一致性均通过。
测试镜像与容器清理、测试 daemon 停止和报告归档已确认，M8b/R-084 可关闭。
该门禁使用 build-only staging，不覆盖完整 `anas build/apply`、Hook、Provider/guest 或
正式镜像发布，详见[验收记录](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-23-incus-native-and-shared-build.md)。

### 8.3 M8：长驻实例与 image_policy 扩展预留

本轮不实现长驻实例、任意命令、持久卷或 `image_policy: any`。保持当前拒绝边界；进入该阶段前，
先补生命周期、持久卷归属、删除/恢复和独立命令开关设计，再安排 R-041/R-042 的真实验收。
R-046 只在未来启用 `any` 时验收，不把它作为本轮阻塞。

2026-10-11：持久卷从本阶段拆出为 M15 先行交付（§8.10）；R-041 中持久卷的部分届时直接复用 M15，本阶段剩余的是
长驻 interface/lifecycle、任意命令开关、稳定入站的长驻用法与 `image_policy: any`。

2026-12-06：用户确认 M8 拆到后续计划，不属于本版发布范围。启动时另建需求与计划，把这五个 ID 连同上述剩余范围
迁过去；迁移前它们仍在本计划登记，只为满足需求覆盖门禁，不表示本版要完成。本版 incus 发布仍只验收 amd64
（2026-10-30 决定不变），`.github/modules.json` 中 incus 的 arm64 条目本次未改。

### 8.4 M9：IPv6 与默认隔离档

现有实现已提供 IPv6 姿态、bridge NAT、默认容器档及拒绝 `any` 的行为。
2026-09-26 在真实 daemon 上验证了 IPv6 启用与关闭两种租约的出网（`server-incus-network-e2e.py`）：两族合法流量
都经各自网桥 masquerade，关闭时网桥 `ipv6.address=none`。“无全局地址”由 Hook 的 `HOST_HAS_IPV6` 判定，
归单元层（R-043）。IPv6 来源过滤要求宿主 `br_netfilter`，已从 profile 移除；2026-09-27 改由 Provider 自有的
网桥 network ACL 只放行网桥自身子网（默认 egress drop），`inspect` 核验、`ensure` 修复，宿主卸载盘点把任何
ACL 视为在用。实机 r10 中两种租约伪造两族源地址到达上游均为 0，IPv6 租约的伪造报文确实到达实验 VM 路由层，
故意加 allow-all 规则后泄漏可见、`inspect` 未就绪、`ensure` 修复（[来源围栏](../reviews/2026-09-27-incus-source-fence-acl.md)）。
M9a 关闭。

2026-10-11：`server-incus-network-e2e.py`（生命周期实验的 `network` 阶段）落后于 Provider 三处——`ensure` 自
2026-10-03 起多返回 `network` 报告（R-159）、网桥改名为 `lease`+摘要（R-127，清理也用旧名，失败轮会留下网桥挡住
下一次 `ensure`）、仍按 2026-09-27 的来源围栏（默认 ingress allow）核验，而 M10a（§14）已把出站档位写入租约 ACL、
默认两向 drop。脚本改为：`ensure` 须报告本租约网桥及与 IPv6 姿态一致的子网；网桥挂本租约 ACL、默认两向 drop，
每条启用的 egress allow 规则来源都恰为网桥子网（伪造源因此不匹配）；清理同时删 `lease` 与旧 `anas` 名。租约取默认
`internet` 档，上游文档地址段属公网范围。R-044 的实机判据不变（两族 masquerade、伪造源上游计数 0、漂移可检出可修复）。

实机：ln 一次性 QEMU VM（Debian 13 / Incus 7.0.1，`anas-incus-lifecycle-56cab6`），实验根
`ln:/data/anas-incus-lifecycle-20261011.h4KJvx`，轮次 `r1-net-m10a`（hold 诊断轮，只跑 `network` 阶段，
供给器无总判定）；Provider 由 `1d7e72a9` 构建（`cdfe6b6c…3eb1`），其余输入复用 `…9IGgs9/inputs`，脚本差异
摘要见 `inputs/source.json`。结果 7/7 检查通过：IPv6 租约两族都 masquerade 为 `198.51.100.1`/`2001:db8:99::1`，
IPv4 租约无全局 IPv6、IPv4 masquerade；两租约伪造两族源上游计数 0，IPv6 租约伪造 IPv6 到达实验 VM 4 个报文；
allow-all 漂移泄漏 4 个、`inspect` 未就绪、`ensure` 修复后 ready 且增量 0；清理后 daemon 无网桥、ACL、额外
project 与 netns；宿主 Docker/nft/路由基线前后一致。证据 `r1-net-m10a/reports/manual-network-232440.log`、
`network-evidence.tgz`（`942277ea…111d`）。离线单元 `test_incus_network_e2e.py` 14 项（含 lifecycle-lab）通过。

### 8.5 M10：宿主供给

同日接续补 `OpenSystemdActivation` 的固定安装策略/已接受 fd 校验、拒绝审计，及唯一 job
store 的 `HostJobBinding`。CLI `anas host actions` 只显示本机编译清单，不开放宿主写动作。
发现现有 `anasd.service` root 身份与非 root peer 准入冲突，保持显式阻塞，不放宽验证；跨进程
broker、实际进程监督与服务账号迁移仍待交付。详见
[本次接续记录](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-19-host-action-activation-job-binding.md)，不据此完成安装或实机验收。

2026-09-19 新增 `internal/incushost`、`cmd/incus-host-preflight` 和宿主通道内部边界。
一级三发行版按官方包目录核对并进入编译期 JSON 表；精确 ID/版本/架构匹配，不 source shell，
不凭 ID_LIKE 接纳衍生发行版。默认容器、显式 VM、跳过和未适配关闭分开表达；包版本观察不代表
daemon 运行兼容或安全准入，所有预检结果仍不启用 compute。

新代码单元及 race 已通过；Linux 文件读取和 SO_PEERCRED 用例单独跟踪，不以 macOS 结果替代。
`hostaction` 仅有只读预检处理器，复用 action ABI 和既有审计，不启动 root 服务、不登记写动作。
细节及验证记录见[本轮核对](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-19-incus-host-preflight-implementation.md)；
安装/配置/卸载、服务单元、包签名/来源、job 接线和实机验收仍未交付，M10 不标完成。

前置设计见宿主供给架构 §3.5—§3.8、§7。安装与配置依赖宿主特权动作通道；其未落地前不自动
安装或启动宿主服务，不增设收集 sudo 密码的入口。

同日接续已将只读激活处理器与跨进程 job 绑定传输连接，加入双向内核身份检查、固定私有端点、
执行后权限复核及进程尚未退出时的执行租约保留。尚无生产 listener、非 root 所有者迁移、
实际退出码/完整进程树证据或写动作；本机协议测试不能替代这些实现及实机验收。新增原生
socket/子进程门禁要求关键用例实际执行，记录见
[跨进程 broker 核对](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-19-host-job-broker-implementation.md)。M10 与 30/75 统计不变。

后续已补固定私有 listener、32 绑定/8 连接上限和共享 Store 分派；socket 不创建或重建任务。
退休需终态与远端清理，授权后失败保持执行租约并停止准入；相关 native 脚本已接入 Go CI。
见[监听与分派核对](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-19-host-job-broker-listener.md)。服务迁移/生产装配、
真实退出状态监督、root 程序及宿主写动作仍未交付，不计作 M10 完成或真实宿主验收。

同日最新接续已新增 systemd 独立退出观察和 `ExecutePreflight` 的共享 recorder 终态接线，
`anas-hostd` 与候选 socket/service 单元进入同版本打包；缺证据时沿用持久 containment barrier。
上一段的退出适配器和 root 程序缺口已编码，但非 root 服务迁移、安装器、公共入队入口、二段
确认及 Incus 写动作仍未交付。实际验证见
[退出与终态核对](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-19-host-action-exit-completion.md)，不据此改变 M10 或 30/75。

后续已将只读 `incus.status` 接入可选 HTTP 入队及 anasd 同进程共享队列，复用原 Store/lease/
授权/审计；配置默认关闭。root-owned 0640 的非 root 配置读取不改变 TLS 私钥的 root-only 政策。
生产仍缺 TLS/状态/权限迁移、安装器、CLI invoke 和 Incus 写动作；详见
[队列与 HTTP 接续核对](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-19-host-action-queue-http.md)。不把预检 job 成功解释为 compute ready。

（2026-09-30：下述转发组件已删除，由 Incus 直接监听控制网桥网关取代，见 §14。）2026-09-18 已新增 `modules/incus/control-relay` 非 root 传输组件：固定连接 `127.0.0.1:8443`，
只绑定安装配置指定的控制接口 IPv4/高位端口，不加载 TLS 私钥或任意 upstream。代码包含 root 所有的
配置逐级无符号链接读取、专用 UID/GID/capabilities 检查、源网段过滤、连接容量/空闲期限、双向半关闭、
停止清理及运行中接口漂移检查；配置与传输测试源码已补，均未运行。它不是第三个特权入口，也未接入
`configure/uninstall`、官方发布产物、服务单元、INPUT/FORWARD、endpoint 投影或生产启动。重启后
接口 index 变化须由宿主协调重新验证网络归属并生成配置，不允许静默接管同名新接口。

- [x] ~~运行固定控制转发的配置/传输/身份测试，以及独立 Linux 宿主的验收~~：转发组件 2026-09-30 删除；控制网关监听的 mTLS/pin、匿名与其他网络由宿主审批门禁的 `consumer_*` 四项核验；

- [x] 核验首批三个发行版的包来源、服务单元、版本与架构，形成声明式安装表（`internal/incushost/recipes.json`，Zabbly `lts-7.0`）；
- [x] ~~按架构 §3.7 细化的独立控制 bridge、固定目的地非 root 转发和双栈防火墙实现原型~~：由 §3.9 的网关直接监听取代（2026-09-30）；
- [x] 实现探测、安装、配置、登记、读回验证和状态记录，区分已存在的外部 daemon 与 ANAS 所有资源；主要发行版直接后端与已安装审批闭环均通过，其他发行版单独验收；
- [x] 跳过、部分失败、重试和卸载的状态迁移：持久 intent/receipt，未恢复的 intent 阻止后续变更并要求运维恢复（宿主供给设计 §3—§4）；可选消费者关闭而主部署继续由撤销后拒绝与未适配轮实测；
- [x] 卸载先清点受管资源与运行实例，不删除非 ANAS 资源；真实保留卷拒绝、原包保留/逐包归属、确认后卸载与重复卸载通过，不代表完整故障恢复矩阵；
- [x] 三个一级发行版 amd64 使用同批产品工件，分别完成新版 25 项实际审批、控制桥、精确包删除/原包保留与重复卸载；各 18 个共享 job 和独立退出、正常 VM 收尾及宿主对照通过；
- [x] 三个干净发行版的安装、重复执行与卸载（2026-09-26），以及未适配发行版保持关闭（2026-09-27）已验收；失败 intent 的运维恢复路径未单独实测。

退出条件：默认路径无需用户手工准备 daemon/证书，回环限制与失败降级均有真实证据。

### 8.6 M11：入站与 Traefik 发布

> 2026-09-28 起，本节记录的逐发布许可方案已被 §15 取代，保留为历史，未勾选项不再执行。

不依赖长驻实例落地；依赖已定案的网络连接路径与消费者之外的受信执行方。

已新增独立 `cmd/incus-network-prototype` 与脱敏观测夹具：提供只读实验观测采集与 HTTP 产物生成，包含限时 nft tuple、
来源 veth 过滤、发布/替换/撤销计划及 Traefik 字段；不执行网络变更，不开放生产 ingress。
静态产物测试不能代替 Docker/Incus 的规则顺序、IP 复用与长连接撤销实测。

- [x] 先交付独立 `lease_secret`：生成/复用、敏感投影、引用持久化、旧部署升级与备份恢复测试；
- [x] 补 ingress schema 与 Core 校验，冻结 allowed_ports、auth 和 domain 配置（2026-09-27 `internal/runner/compute_ingress_test.go`：冻结字段与租约绑定、漂移拒绝、无效声明、forward_auth 只取已绑定 provider 自有的 middleware、与部署服务域名及不透明路由规则冲突、激活拦截；三处变异均被发现）；
- [x] 实现 fixed/named/random 派生与跨租约命名空间冲突检查（`internal/computeingress/policy_planner_test.go` 固定 128 位 HMAC 名称、标签边界、命名空间重叠与预占序列化回归）；
- [ ] 按架构 §5.1.7 实现 Traefik 到受管 guest 的精确路由与默认拒绝规则，验证两档流量、IP 复用和已建立连接撤销；保持 proxy 禁令，不引入 network forward；
- [ ] 受信中介验证租约、实例、端口与目标，复用既有 Traefik 路由渲染，消费者仅写请求目录；
- [ ] 实现发布、撤销、暂停/停止清理和中介重启后的对账；先建可用后端再发布路由，撤销先移除路由；
- [ ] 验证绕过客户端直接写请求、跨租约冒用、auth 覆盖、域名碰撞及两档 IPv4/IPv6 入站。

2026-09-12 授权续作：新增 `internal/computeingress`，Core 在 calculate 后冻结 `compute_ingress`，
启动/激活仍明确拦截 ingress。新增请求 schema、Linux `openat` 限制、fixed/named/random 域名
和跨租约/已知服务冲突检查；内存预占带会话序号，重复请求幂等，旧回收回调不能清除新预占。
实验命令 `--mediation` 将管理员给定授权、活动部署断言与单租约请求目录连接到现有生成器，
支持冻结 ForwardAuth 字段及身份绑定的撤销计划。该入口仅生成 `.example.test` 单路由计划。

续作已补 `deployment.Reader.HTTPAuthorizations`、独立请求目录登记、Core 单条命名密钥读取
及 workspace 中介输入，按实际 workspace/激活/清单摘要核对代次。实验命令只支持 example.test；
登记正例留给独立元数据夹具，不能修改实际 active 状态绕过入口拦截。上述分支仍未执行。

续作新增可持久化执行顺序内核：当前 epoch 与新鲜 observer 交集之外的旧记录先撤销；发布按地址
保留、`/32`、窄 HTTP 许可、探测、独占 Traefik 文件的顺序，撤销按路由、许可、存量连接、`/32`、
地址释放的顺序。每一步完成后持久化回执，清理失败不释放地址；文件 renderer 不覆盖或删除不同
内容的文件。接口不接受 argv、规则文本、消费者 URL 或 entrypoint，生产启动拦截仍保留。

仍待：目录挂载/自动登记接入、生产窄范围密钥交付、只读受限 Incus 观测身份、宿主动作实际实现、
真实 IP 保留与探测、路由实际消费/撤销确认、孤立外部工件盘点、事件来源和消费者 API/挂载；没有把实验管理
socket 或离线授权文件作为生产信任源。新代码按要求不跑测试或服务器操作，相关用例已追加到
`test-env/fixtures/incus-network-prototype/e2e-plan.md`；本地编译/验证门禁一并留待测试阶段。
双语文档与索引仅执行生成。上述复选项在相关验证完成前保留未完成，M11/30-of-75 不变。

2026-09-13 继续提供 `IncusFactReader`：固定 HTTPS/mTLS 连接、安装期租约映射、版本/身份核对、
受管 bridge/NIC/唯一地址分配双采样，可注入工作区请求源；每个 GET 有大小和超时上限，禁止重定向、
代理与响应回显。执行目标新增 UUID/generation/最后启动时间派生的 incarnation，快速重启不复用旧
reservation。API 字段对照 Incus v7.3.0 源码；代码未实例化或测试，其他版本没有兼容性验收。
客户端 GET 限制不代表证书只读；专用服务端授权供给及宿主适配器仍未完成，Traefik 读取代码见下文。
新增传输、权限、双采样、重启代次用例已登记 E2E 清单，继续保持未完成状态。

退出条件：§10 对应 HTTP 入站验收通过；LAN 和 TCP/UDP 端口发布仍不实施。TCP/UDP 按架构 §5.1.8 另立需求与计划，不隐式扩展当前 HTTP 授权。

2026-09-13：执行内核补持久化 `retiring` 意图，撤销中断后的重试先完成退役，不能因请求恢复有效
重新放行；宿主步骤失败及探测前观测失效统一清理。状态 schema/epoch 校验收紧。仅编码与文档
更新，测试继续暂缓，M11 状态不变。

持续执行续作：`FileStateStore.WithExclusive` 为完整会话持有同一状态根的非阻塞 flock，检查目录和
锁文件 inode/owner/权限，不删除锁文件；执行器每个外部步骤前核对会话。新增 `Controller.Run`
串行周期循环与事件唤醒，启动先退役持久化目标，完整授权读取失败后全量清理，取消时用独立的有界
上下文清理并保持锁。退役 tombstone 阻止同一 reservation 下轮复活，无 TTL 删除；4 MiB 上限拒绝
继续膨胀，历史维护仍须单独实现。该锁仅覆盖使用同一状态目录的进程，不代表跨宿主选主或全局隔离。

`WorkspaceSource` 已连接 Core、登记目录、严格请求读取、Planner 与独立 FactReader。每租约最多
256 个目录项、每轮最多 1024 个 JSON 请求；重复实例端口拒绝。每个发布步骤重读请求、冻结授权和
路由库存，独立核对 UUID/IP/MAC；同一内容和目标保留原 token。全部清理确认后才清空 token 缓存，
再通过完整授权与观测恢复有效请求的新 token，支持停止后启动和暂时故障恢复。Incus/Traefik 查询代码
已提供；服务端受限身份、可信读取配置、生产命名密钥交付、HostActions/Probe 仍须供给，不能用空库存
或管理 socket 伪装完成。

文件 renderer 已去除独立 YAML 模板，改为构造 `ANAS_TRAEFIK_ROUTE__*` 并调用既有 entrypoint 的
`ANAS_TRAEFIK_RENDER_ONLY=true` 分支，在私有临时目录渲染。正常启动路径仍生成证书并启动
Traefik。当前新代码均未编译/测试，也未调用 Controller、渲染器或实际宿主动作；详细待测项见 E2E 清单。

同日继续加入 `TraefikReader`，实现 `RouteInventory` 与 `RouteConfirmation`。只读既有受保护 API，
固定证书与 3.7.10 版本，完整 rawdata 双快照确认且限制大小/期限。HTTPS Host 库存支持仓库当前的
Host/Path/PathPrefix 与布尔组合，未知 matcher、无界规则、多层路由或 HTTPS TCP 抢占均拒绝。
Controller 把当前持锁 Journal 传给请求源；库存候选来自回执，只有完整文件和实际 router/service/auth
匹配才排除自有路由，孤立/仿冒名称不能排除。发布前和加载后都核对可信 ForwardAuth 配置摘要；
撤销要求文件、router、service 及直接路由引用消失。API UP 只是构建状态，不是后端 HTTP 探测。
凭据与认证摘要供给、服务装配、孤立工件恢复和真实验收仍待实现；未新增 API 或自动打开 ingress。
已同步双语文档及待测清单，继续只编码/格式化/文档生成，不执行测试、门禁、服务器操作或提交。

2026-09-15 继续补私有读取配置交付与 fixture 探测。`runner.DeliverComputeHTTPReaders` 从当前活动
授权导出 random 租约需要的命名密钥，合并受信安装方提供的 Incus 观测身份、Traefik API 凭据与
精确 ForwardAuth 摘要。交付为私有目录中的新 0400 文件，限 1 MiB，不覆盖旧文件；前后重查 Core
与命名密钥来源。`OpenWorkspaceReaders` 连接事实读取、库存、加载确认及命名密钥；按完整活动快照
检查配置作用域，fixed/named 也受约束，每个 API GET 前后复核配置文件身份/内容。不挂载完整 Store，
也不把 GET-only 代码当成服务端只读授权。安装供给、UID/挂载与轮换清理接线仍待实现。

`FixtureHTTPProbe` 提供仅限 `.example.test` 的 BackendProbe 实现，绑定完整目标及预登记的独有响应
长度/SHA-256。Linux 中检查 Traefik PID、启动 tick、boot ID、netns inode 和实际 socket 的
SO_NETNS_COOKIE，绑定指定入站 IPv4；进程必须由受信启动方预先放在同一网络命名空间。只做
有界 HTTP GET，前后核对授权与独立实例事实，不执行 setns/宿主命令。复用已锁定的 x/sys v0.47.0，
仅将其改为直接依赖。真实启动身份/cookie 供给、fixture 登记、HostActions/IP 保留、生产应用探测、
孤立工件恢复及完整服务安装仍待办。新增代码未运行；待测表已同步，M6/M11 和 30/75 不变。

同日续作接入实验准备入口。`--capture-probe` 从选定实验 Docker 容器和 bridge 的一致快照取得
PID/源 IPv4；调用 `CaptureTraefikProbeIdentity` 在已位于目标 netns 的进程内锁定 OS 线程，读取
启动身份、procfs/nsfs 及新建未绑定 socket 的 cookie，再重查 Docker/内核身份。只输出观测文件，
不执行 setns，不创建新的特权入口，也不把实验管理 socket 挂给中介。

`--prepare-fixtures` 在无未撤销 publication 的持锁会话中，从实际 WorkspaceReaders 读取当前
example.test 请求与实例事实，预生成每目标独有响应，并经 `RegisterHTTPFixtures` 发布新私有登记。
文件不包含 reservation；它绑定完整 epoch/请求/实例身份，`NewRegisteredFixtureHTTPProbe` 只在
新鲜授权及独立观测通过后绑定当前 token，支持中介重启而不重放旧 token。guest 重启、IP/MAC、
域名、认证或请求变化均不能借旧登记恢复。登记失效/换文件在探测前后检查；响应尚需装入对应 guest，
准备成功不代表已启动 HTTP 服务。原有静态完整目标构造器仍可用于单会话。

该续作仅代码与双语文档生成，未运行新命令、编译、测试、门禁或服务器操作。真实宿主动作与生产
启动安装仍依赖尚未实现的统一动作 ABI/宿主通道，不另造 root RPC；孤立工件恢复和实机退出条件
继续待办，M6/M11、30/75 与 developing 状态保持不变。

同日恢复续作：新增必需 `HTTPArtifactInventory` 边界及 `Executor.Recover`。Controller 启动/失败/
退出清理只有在撤销全部已登记目标并确认外部作用域清空后才完成；对账开通/续租前后都检查盘点。
每次地址释放前也检查完整作用域，孤立工件出现时可继续关闭已知路由、许可和连接，但保留地址与
retiring 回执。缺失状态不能代替外部清空证明，损坏状态不覆盖，已退役 token 不作为清理候选。

已实现 Traefik 专属目录及 API 盘点：目录最多 4096 项、一次盘点 30 秒，目录身份、项集与完整文件
内容在 API 读取前后核对；已加载 HTTP router/service 必须匹配现存回执和完整文件。其他 provider、
协议、动态 section 或服务引用使用 `anas-compute-` 保留命名空间时不能自动获信任；仅排除已核验的
ForwardAuth `usedBy` 边。撤销确认补服务间引用检查。崩溃留下的规范临时文件只有在匹配现存回执的
完整渲染内容时才清理；部分写入、未知文件和模板变化仍拒绝自动删除。

2026-09-16 前置续作：核对确认宿主通道没有实现，现有 `consolejobs`/`jobexecutor` 可作为共用
job 的复用基础。先补 `internal/actionabi` 的有界 JSONL、job/invocation 绑定、受信序号/截断校验
和真实进程终态判定；执行器不能自报 seq/truncated，强杀或不完整结果只能 unknown。该包只用
标准库，没有调用入口或 root RPC，尚未接入持久化 job、Module Command 或宿主动作。详情和剩余
迁移归 [统一动作 ABI 计划](action-abi.md)，不能据此把 HTTP 宿主适配器标为完成。

2026-09-17 前置续作：在既有 console job journal 补动作 binding/独立 seq、公有事件投影、原子
截断/终态、重放与重启 unknown 恢复，并补 `jobexecutor.ActionRecorder`，等待真实 EOF/进程退出
证据后再提交终态。没有第二份 job store；普通 worker 暂不领取动作 job，现有 Module Command
与 CLI/HTTP 未切换。注册表/权限、受监督进程、合流/幂等保留/协作取消和宿主通道仍待接线。
这些改动均未编译/测试，待测场景已登记，不能替代 HTTP 宿主盘点适配器或实际 guest 验收。

2026-09-18 审查续作：补写中断后缺失的 Linux Module 动作执行入口；同一工作树还观察到注册表与
进程组盘点的并发改动，继续保留，不把其他未提交改动覆盖或计为本轮独立验证结果。现有执行代码
仍没有接入生产 dispatcher、CLI/HTTP 或宿主通道。

另补 `consolejobs.actionExecutionBarrier`，在普通及动作任务的统一启动检查中拒绝清理失联、
守护进程重启留下的 unknown 动作；涵盖同一 store 的跨 workspace 和只读任务。普通补偿确认不解除
进程清理阻断。新增 `action_admission_test.go` 覆盖 journal 压缩/重开、补偿确认、旧领取入口、
动作入口、只读与跨 workspace，以及阻断期间仍可读取/重放/取消排队任务；测试未运行。真实残留
进程与 writer 的核验和受限解除动作仍待交付，不能依赖 registry 的内存标记替代重启后的阻断。

同时补齐 M8b 的双语路径示例，并将宿主供给 §3.3 的目标安装步骤改为遵守现有 btrfs/zfs 配额准入，
不再写默认 dir。没有增加安装器或执行宿主变更；这两项文档修正不等于 M8b/M10 验收完成。

同日队列接线：新增显式装配的 `ModuleActionWorker`，从共用 journal 消费登记 workspace 的动作，
使用 daemon 生命周期；运行取消在再授权/审计和意图持久化之后通知，排队取消与 Start 原子竞争。
补队列、取消、权限撤销和 EOF/终态/强杀回归源，并同步统一 ABI 架构及英文摘要。该 worker 尚未
接入主 daemon 或现有 Module Command/CLI/HTTP，不能视为生产 dispatcher 或宿主通道已经完成。
新增用例仍未编译/执行；保留既有暂停测试、门禁和服务器操作的限制。

同日补充执行器侧 `actionabi.ReadModuleCancellation` 与协议、recorder、Linux 原生 ELF 回归源，
明确专用取消管道与 stdin/订阅断连的区别；原生夹具覆盖确认/忽略取消、成功后挂起、缺终态、
尾随坏数据与 stderr 超限。断言和待执行命令已加入 E2E 清单；源码未编译、测试未运行，平台
或权限导致的 skip 不等于通过，也不替代 Incus/KVM、Traefik 或宿主网络验收。

同日继续补动作前置的预检与取消控制：排队预检失败以固定 `action_not_started` 事件和 failed
job 原子收尾，不伪造 StartedAt，也不要求未发生执行的业务补偿；运行中失败不得冒用此通道。
当前 Module worker 所用取消接口先持久化首次操作者/时间，再通知执行器，重复请求不改写；
记录不随事件尾部截断丢失。预检与取消的压缩/重开、审计失败、身份不符和竞争回归源码已补，
详见 `internal/consolejobs/action_preflight_recovery_test.go` 与 `action_cancellation_journal_test.go`。
它们均未编译或执行，不能据此通过 Incus 宿主盘点、真实进程清理或生产入口验收；ABI 细节归配套计划。

同日消费者请求文件续作：新增 `computeingress.RequestWriter`，与中介共用有界严格读取器，
支持私有目录中的原子提交、同请求重试、跨进程协作锁和基于保留 inode 的撤回。`Resume` 只接管
与消费者持久化预期完全匹配的已有文件，不创建缺失请求；关闭本地句柄不自动撤回。目录/句柄均
有容量限制，链接、FIFO、目录替换和提交结果不确定不按成功处理。文件回执不证明路由、认证、
网络许可或地址释放完成，未知工件仍走原有独立恢复边界。

共享 `computeclient` 已有显式 `OpenHTTPPublisher`、`PublishPort`、`UnpublishPort` 请求接线，
对照当前运行实例的 workload 与冻结策略，返回请求回执及预测 URL，不宣告网络 ready；不增加自动
挂载、Secret Store 整体读取或生产启用。三处消费者/Provider Dockerfile 和两份 CI 目录已纳入
`internal/computeingress` 共享依赖。新增文件完整性回归源覆盖幂等、恢复、旧回执、原位篡改、
链接/FIFO、目录置换、256 项上限、取消及并发；尚未编译/执行，也未执行镜像构建或宿主验证。

共用 ABI 另已加入 `ModuleActionDispatcher` 的调用、查询和订阅服务，执行与持久取消直接复用
ModuleActionWorker。入口权限在创建/启动提交及排队预检时复核；历史任务可见性不依赖动作仍在
注册表中，订阅断连不取消任务，Module worker 不领取宿主动作。相关回归源未运行，实际
CLI/HTTP、主 daemon 与宿主适配器仍未接线；本变化不完成 M10/M11 或放开 ingress。

同日消费者 API 边界补充：`HTTPPublicationConfig` 改为租约范围、公开策略、基础域名和私有目录
的最小投影，random 命名密钥独立传入且不进入默认 JSON/格式化输出；不向消费者交付完整冻结
授权、middleware、entrypoint 或全局 Store 引用。共享 `Policy.Host` 只负责名称预测，中介继续
经 `Authorization.Host` 校验完整授权。`Inspect` 改为精确匹配实例名并拒绝重复身份；发布读取
受管 Running 实例的 workload，撤销绑定原 `HTTPPublication` 回执而非可复用的实例名/端口。
新增 `http_publication_contract_test.go`、`http_publication_projection_test.go` 与
`request_writer_receipt_regression_linux_test.go`，覆盖投影/授权边界、精确身份、名称冲突、旧回执、
取消、提交不确定和跨 writer 文件替换。仅写入源码及双语文档，测试、构建和实机验收仍未执行；
最小投影的自动交付、应用侧恢复与真实发布状态确认仍未接线。

同日统一动作前置续作：注册表、dispatcher 与单一 job store 已接入动作级可选 key、终态后
1 小时保留及 `coalesce/reject/queue`。相同 key 改变冻结参数或 workspace 时冲突，合流新键
原子持久化并以实际加入者审计；读取权限不能由 key 绕过。压缩恢复核对键归属链，无键合流不
制造别名，64 键上限显式拒绝。相关回归源已补，尚未编译/执行；细节与剩余迁移由
[统一动作 ABI 计划](action-abi.md) 维护，不据此完成宿主盘点、二段确认或 Incus 验收。

以下为截至 2026-09-18 的当前剩余工作；上文按日期记录实现过程，不表示各阶段已验收。

| 工作 | 当前代码与剩余边界 | 后续依赖 |
| --- | --- | --- |
| HTTP 宿主动作与孤立网络工件 | 接口强制盘点地址保留、`/32`、HTTP 许可、存量连接及默认拒绝基线；ABI 协议、共用 journal/recorder、内部 Module worker/dispatcher 及动作级幂等/合流已编码，仍无真实宿主适配器 | 生产执行所有者和客户端接线、宿主通道、独立分配与回执来源；保留 IP 复用/已有连接验收 |
| 缺失/损坏回执恢复 | 已登记目标有持锁撤销，文件/API 孤立工件会拦截开通与地址释放；未知归属不自动导入/删除，不复活 tombstone | 独立备份/宿主证据、版本化 renderer 证据及受限管理员恢复动作；不得先删状态再重跑 |
| 服务与消费者装配 | Source、Controller、凭据交付、fixture 登记、Probe 与消费者请求文件 API 已编码；生产入口仍拒绝 ingress | 服务端只读身份、UID/挂载、可信启动/netns、guest HTTP 服务、事件来源、应用生命周期及请求恢复接线、凭据轮换清理；文件回执不代表发布完成 |
| 回归与实机验收 | 所有续作代码未编译/测试，新场景已记入 E2E 待测表；仅允许格式化和文档/索引生成 | 用户恢复测试后运行相关门禁，再在已指定独立宿主执行真实 Docker/Incus/Traefik E2E；无 KVM 时 VM 仍待验收 |

没有新增生产服务、特权 RPC 或 TCP/UDP 发布实现；M6/M11、30/75 和 developing 保持不变。

### 8.7 M12：guest_image 与镜像烘焙

2026-09-10：`internal/computeimage` 已实现严格对象数组解析、互斥字段验证、按架构/interface
精确解析受信目录、稳定目录摘要、目录历史不可变校验和可序列化解析结果。单元测试覆盖字符串旧格式
拒绝、未知/混用字段、缺失目标、重复目录键、历史变更和冻结值不受调用方修改影响。
Core 已接入 deployment 准备与重放；Forgejo 使用单镜像对象，AI Agent 使用 runtime→对象映射。
Provider 核验租约 project 镜像 metadata；受信 bundle 目录为空，尚无可分发的命名镜像产物。

- [x] 实现独立结构化解析与目录解析包，不读取网络、不以 alias 解析，也不引入依赖；
- [x] 接入 Core 前统一 `spec_from` 的结构化值传递：Forgejo 单镜像与 AI Agent runtime→image 映射均需显式投影为对象数组，不按 Module 名分支；
- [x] 将解析结果、目录摘要和目标冻结到实际 deployment，并补消费者投影/回滚端到端单元测试；

2026-09-18 增加离线核验接线：`release_verify.go` 复用共享 `ArtifactRelease`，将实际工件与
独立冻结的引用/目标/配方摘要及 fingerprint 比较，拒绝同 revision 用不同字节替换已有摘要。
`cmd/compute-image-artifact` 只读本地 split 文件，inspect 输出候选规范描述，verify 必须另给
可信预期 fingerprint；不执行 builder、导入、下载、发布或修改受信目录。新增独立
`release_verify_test.go` 和 CLI 用例，覆盖身份漂移、片段损坏/尾随数据、无进展 Reader、
自证信任拒绝及普通文件边界。测试均未运行，不能把字节完整性当成镜像可启动或 M12/M13 验收。
同一工作树有并行写入，已将命令和用例适配到当前共用格式，不保留第二套 split 描述协议。

同日本地归档续作：`ArtifactArchive` 和 `cmd/incus-image-artifacts` 增加显式 init/record/inspect/
catalog，复用 `DescribeArtifactRelease` 和规范描述。私有本地归档持排他锁；内容寻址对象先
同步、无覆盖发布，再提交 revision 元数据。相同版本内容可幂等重录，缺失对象只从相同原始
字节恢复；冲突、损坏对象、符号链接和未知元数据保留并失败。生成候选目录需显式上一份可信
目录或首次发布，旧版本键不能丢失/改变，不自动修改 bundle 的空目录。

已新增 `artifact_test.go`、`artifact_archive_test.go` 和 `cmd/incus-image-artifacts/main_test.go`，
覆盖摘要顺序、规范记录、原字节恢复、冲突不覆盖、坏对象、锁/路径替换、取消、目录历史与 CLI
元数据输出边界，均未编译或执行。仅有归档代码不能证明真实 distrobuilder provenance、镜像
可启动、Provider 导入/回滚恢复或 prune 保留策略；下列端到端目标仍保持未完成。相关用法和
待测场景已同步双语技术文档、架构 §6.2.3 及 E2E 清单。

- [x] 定义 guest_image 契约与配方/revision 的所有权，采用 distrobuilder（`incus-image-artifacts recipe/build`，Incus Module 拥有目录；容器档真实烘焙见 §10 R-055）；
- [x] 评估架构 §6.2.1 的发布时烘焙、apply 前冻结目录候选，明确首次烘焙阶段与产物分发；不新增 Provider 结果通道（2026-09-27 定案：发布时烘焙、bundle 随发布输入分发、部署端只导入）；
- [x] 声明只接受互斥的 catalog/name/revision 或 fingerprint 对象，拒绝字段混用、未知字段及所有字符串旧格式；同步消费者声明、配置示例和测试，运行时仍只传解析后的摘要；
- [x] 已记录摘要但本地镜像缺失时先尝试恢复相同产物；无法恢复即失败，不以同名重新烘焙的新字节替代（host-v44：回滚从冻结产物恢复、产物丢失以 `start_failed` 失败）；
- [x] 首次构建记录摘要，再次 apply 不重建；同 revision 对应不同摘要时失败（真实重复构建 `existing=true`，Core 重复 apply 只导入；冲突由归档/`BuildOnce` 单元回归覆盖）；
- [x] 对照目标 daemon 版本验证镜像服务器限制、镜像隔离与导入权限，明确逐摘要约束的强制范围（`restricted.images.servers` 7.0.1/7.5.1 实机拒绝本地镜像创建；r11 实测租约证书可自行导入并创建白名单外镜像，约束只在共享客户端）；
- [x] 实现显式 prune 的 dry-run 与确认，保留当前、上一个 deployment 及运行实例所需镜像（host-v43/44）。

退出条件：首次构建、重复 apply、缺失恢复、revision 冲突与回滚/prune 均有证据。2026-09-27 满足，M12 关闭；
VM 档产品镜像的真实烘焙、ARM64 与正式签名分发不在退出条件内，作为发布准入的后续项跟踪。

### 8.8 M13：批量数据路径（已完成）

依赖统一动作 ABI 的控制流边界。镜像导入导出由动作打开受支持目的地；审查不得增加浏览器制品
下载端点或内联 base64 数据。

2026-09-26 整体审阅 HTTP 路由与 OpenAPI 响应类型、动作帧与载荷上限、镜像 export/bundle、Provider
导入与宿主 prune：唯一附件是公开内部 CA 证书，没有制品下载或内联路径。新增
`TestNoArtifactDownloadResponseMediaTypes` 把响应媒体类型钉住，新增下载端点前须先按 ABI §13 一并定案。
记录见[审阅](../reviews/2026-09-26-incus-bulk-data-path-review.md)；它不代表统一动作 ABI 其余部分已验收。

### 8.9 M14：后续发行版

仅在首批发行版通过后排期。逐个核验上游来源、架构与服务差异，补声明表和真实安装测试；涉及
第三方源按既有要求取得同意。未适配时继续保持自动安装关闭，不把候选清单当作已支持列表。

### 8.10 M15：租约持久卷

> **2026-10-13 后续设计**：AI Agent 已选择同宿主 DATA_PATH 池及 Module 持久目录声明，拟将 Provider 卷导出/导入
> 纳入 ANAS 一致恢复点，见[设计](../../modules/ai_agent/docs/architecture/persistence-and-recovery.md)与
> [AI Agent 计划 §17](../../modules/ai_agent/dev-docs/plans/ai-agent.md)。
> 这是 AGENT-R-095/R-096 的新范围，未修改当前 schema/操作或 M15 的历史验收结论。M15 下述“运维负责备份”
> 仍是当前实现边界；后续实施需另行定义 Incus/快照契约验收，不能沿用本次容器 Btrfs 结果宣称新备份已完成。
> 同日[后续评审](../reviews/2026-10-13-persistent-storage-contract-review.md)收敛为现有卷 API、meta 归档和停止事务，
> 确认固定池 source/归属、宿主互斥及原地恢复仍有缺口；保池恢复候选未定稿，结果见 AI Agent 计划 §18。

依据需求 §7octies（R-165—R-172）。复杂度评估为**中**：Contract resource schema 加一个可选字段，Provider 多写一个
restricted 键并调整 `limits.disk`，共享客户端加卷的增删挂卸与前缀校验，宿主卸载盘点已有卷检查（R-048 的保留卷
拒绝）需要核对覆盖租约卷；不新增服务、不跨主机同步、不新增 Contract operation。

- [x] `contracts/compute/schemas/resource.yml` 增加可选的 `volumes: {max_count 1—64, total_gib 1—8192}`；Runner 校验、
  resource state 记录、Provider 与消费者投影（`VOLUME_COUNT`/`VOLUME_GIB`，未声明时消费者不收到）及双语 Contract 文档（R-165）；
- [x] Provider：声明时写 `restricted.devices.disk=managed` 与 `features.storage.volumes=true`，`limits.disk` 加上卷总容量，
  未声明时保持 `block`；daemon 不支持 `restricted.storage-pools.access`（Incus 6.0）时 `ensure` 写入前失败、`inspect`
  不报告就绪；就绪核验沿用 `projectFenceEnforced` 逐键比对（R-165、R-166）；
- [x] 共享客户端 `CreateVolume`/`ListVolumes`/`DeleteVolume` 与 `InstanceSpec.Volumes`：前缀、数量与容量校验，挂载只收卷名与
  guest 绝对路径（拒绝系统目录与选项注入），挂载前检查、挂载后复核单写者，并发抢挂双方撤回；实例删除不删卷，删除已挂载卷被拒（R-167—R-169）；
- [x] 宿主卸载的卷盘点改为 `all-projects=true`，租约 project 的卷阻止删池；镜像 prune 只删镜像，经核对不触及卷（R-171）；
- [x] Incus 与 compute Contract 技术文档写明数据位置、备份由执行宿主运维负责、不能自行快照或备份（R-172）；
- [x] 实机（容器档）：受限证书直接请求的围栏反例、实例删除后新实例续读、撤销后重新加入沿用原卷、带卷宿主拒绝卸载（R-166、R-169—R-171）；VM 档可用同一 `volumes` 阶段补跑，本轮未跑。

卷的备份：2026-10-11 操作者确认交给执行宿主的运维，ANAS 不提供卷导出或备份动作。

2026-10-11 本机结果（macOS，工作树未提交）：`go test ./modules/incus/provisioner ./internal/computeclient ./internal/incusprovision`
通过；`internal/runner` 新增卷用例通过，该包另有 3 个既有用例因需要 Linux 文件系统在 macOS 失败，与本改动无关。
新增用例：`TestProjectConfigOpensManagedDisksOnlyForDeclaredVolumes`、`TestVolumesNeedStoragePoolRestriction`、
`TestEnsureAppliesVolumeFence`、`TestLeaseFromEnvReadsOptionalVolumes`（Provider）；`TestCreateVolumeStaysInsideTheLeaseQuota`、
`TestLeaseWithoutVolumesRefusesEveryVolumeOperation`、`TestVolumeMountsAreClosed`、`TestVolumeHasOneWriter`、
`TestInstanceDeleteLeavesVolumes`、`TestLeaseFromEnvReadsOptionalVolumeQuota`（共享客户端）；
`TestValidateComputeSpecReadsOptionalVolumes`、`TestComputeVolumeQuotaReachesProviderAndConsumer`（Runner）；
卸载协议用例新增「lease persistent volume」。

2026-10-11 实机验收（ln，一次性 QEMU 实验 VM `anas-incus-lifecycle-*`，Debian 13 genericcloud / Zabbly Incus 7.0.1 / btrfs，
不涉及 finance 与 ln 的业务 Docker）：

- **环境与工件**：实验根 `ln:/data/anas-incus-lifecycle-20261011.9IGgs9`；源码基线 `1d7e72a9` 加未提交工作树（相关路径 diff
  摘要 `018276de…77ec`，见 `inputs/source.json`）；`provider` `4f32162f…129f`、`incusprovision.test` `dab41b07…7247`、最终
  `computeclient.test` `209a48c0…aa7e`。生命周期实验脚本新增 `volumes` 阶段（`TestNativeIncusLeaseVolumes`，租约 a 声明 2 个卷 /
  2 GiB，租约 b 不声明）。
- **轮次**：r1（完整轮）在 container 阶段失败——实验脚本仍按 2026-09 的形状要求 `ensure` 只回 4 个键，而 10-03 起 `ensure`
  还交回租约网络（R-159）；已改实验脚本与轮换子测试的判据，没有改产品。r2 为保留 VM 的诊断轮，逐阶段手动执行：container
  23/23、`volumes` 12/12（第一次因测试把 project 的镜像卷算进自定义卷而失败，只改测试筛选）、vm 21/21 均通过；network 阶段
  失败，原因是该脚本仍检查 2026-09-27 的来源围栏 ACL 设计，已被 M10a 取代，与本里程碑无关，未计入、已另行登记。证据包
  `r2-m15-hold/reports/manual-evidence.tgz`（`f7966fe8…4951`）与 `reports/manual-*.log`；保留诊断轮按设计不出总判定，
  结论以各阶段日志为准。前后宿主基线（Docker 容器/网络/卷、nft、路由、netns）一致，结束时无 QEMU 残留。
- **结果（按需求 ID）**：
  - `INCUS-R-166` 通过：租约证书直接请求时，超容量卷、其他存储池的卷、卷快照、卷导出、宿主路径 disk、未声明卷的租约挂载
    受管卷，全部被 daemon 拒绝，且未留下卷或导出文件。
  - `INCUS-R-169` 通过：写入卷后删除实例，卷仍在且未挂载；已挂载时 `DeleteVolume` 被拒；新实例挂同一卷读回相同数据；
    最后显式删除卷成功。
  - `INCUS-R-170` 通过：真实 Provider `revoke` 后租约证书读不到卷，管理员视图里卷仍在租约 project；用另一租约证书对同一
    sandbox `ensure` 被拒；原租约 `ensure` 重新加入后，新客户端挂原卷读回相同数据。
  - `INCUS-R-171` 通过：`all-projects` 卷清单能看到租约 project 的卷、默认 project 清单看不到；产品卸载的存储池检查
    `checkStoragePoolUnused` 对真实 daemon（`TestNativeUninstallKeepsPoolWithLeaseVolume`，在诊断轮内单独执行）在租约
    project 有卷时返回阻止，删卷后放行。完整的 `incus.uninstall` 宿主动作没有带卷执行；镜像 prune 只删镜像，经代码核对不触及卷。
  - `INCUS-R-165`、`R-167`、`R-168`、`R-172` 为契约、单元与文档验收，见上。
- **完整轮（2026-10-12）**：实验根 `ln:/data/anas-incus-lifecycle-20261012.k8bxAB`，轮次 `r1-m15-full`（非诊断轮
  `full-1`，VM `anas-incus-lifecycle-d4db7a`）。全部 Go 输入由已提交的 `bc06e8f2` 构建，无工作树差异（`provider`
  `fb3d014b…6d8d`；`computeclient.test` `209a48c0…aa7e`，与 r2 最终版逐字节相同），镜像沿用 `…9IGgs9/inputs`。四个阶段在同一
  daemon 上连续执行，全部退出 0：container 23/23（创建到就绪 5.4/4.1 s，典型作业墙钟 7.1 s）、`volumes` 12/12、vm 21/21
  （82.6/67.4 s，墙钟 50.0 s）、network 7/7（同 §8.4 判据：伪造源上游 0，IPv6 租约伪造 IPv6 到达实验 VM 4 个，漂移泄漏 4 个后
  修复）。证据包 `r1-m15-full/reports/lifecycle-evidence.tgz`（`46ee56da…b8ec`）。供给器清理判为失败，唯一原因是宿主基线
  `routes6` 差一条：`anas_bridge` 的 IPv6 临时地址在本轮内轮换（旧 `…fd64:fb35:f07d:6d64` 过期、新 `…cf35:c21e:b31d:4162`
  出现，`ip -6 addr` 标为 `temporary`），是宿主自身变化；其余 9 项基线一致，VM 用 user-mode NAT，无 QEMU 残留。按设计
  清理未通过时保留 VM 磁盘文件；核对原因后于 2026-10-13 手动删除，`reports/` 保留。
- **未覆盖**：VM 档卷、ARM64、ZFS；R-171 的产品卸载检查（`TestNativeUninstallKeepsPoolWithLeaseVolume`）不在实验脚本的
  阶段内，仍只有 2026-10-11 诊断轮里的单独执行。

## 9. CI 门禁

以下记录于 2026-09-10，基线为 `f7642c5` 加本轮未提交工作树；逐项结果见表，不代表已提交版本的 CI 结果。

下表通过记录对应 2026-09-11 的代码；2026-09-12 新增 HTTP 采集/生命周期、授权冻结与实验中介路径尚未运行编译门禁或测试；文档生成不计作验收。

| 门禁 | 最近验证结果 |
| --- | --- |
| `go vet ./...` / `go test ./...` | 本地通过；覆盖结构化投影、冻结重放、ensure ABI、镜像 metadata 和网络原型 |
| `go run ./cmd/check-shared-build` | 本地通过；不代表实际镜像构建通过 |
| `go run ./cmd/gen-module-docs --check` | 本地通过 |
| `go run ./cmd/gen-contract-docs --check` | 本地通过 |
| `npm run docs:check-requirements` | 本地通过 |
| `npm run docs:check-requirement-status` / `docs:check-plan-status` / `docs:check-status` | 本地通过 |
| `npm run docs:build` | 本地通过；存在非阻断的 chunk 大小警告 |
| `npm --prefix web run check:api` | 本地通过 |
| `go run ./cmd/check-upgrade-tests` | 失败：已登记的 `ai_agent` 缺少升级目录条目；目录、登记文件与校验代码均与 HEAD 相同，是基线缺口，未以跳过项掩盖 |
| 渲染产物 `docker compose config --quiet` | 未执行；缺少真实 apply 渲染产物 |
| Linux `nft --check` 与隔离 namespace 实际 HTTP 流量 | 2026-09-11 通过；20 项 namespace 检查、宿主规则不变，见实验记录 |
| Docker/Incus 规则共存与两档真实生命周期 | 未执行；指定宿主未发现 Incus 与 `/dev/kvm`，namespace 模拟后端不替代该验收 |

## 10. e2e 执行记录

| 需求 ID | 脚本 | 环境 | 日期 | 结果 |
| --- | --- | --- | --- | --- |
| R-007 | `test-env/scripts/server-incus-lifecycle-e2e.py` | Ubuntu 26.04 / Incus 6.0.5 / amd64 / btrfs 容器夹具 | 2026-09-22 | 同名双租约实际并行运行及独立清理通过；产品/VM 矩阵待验收 |
| R-007、R-031 | `test-env/scripts/server-incus-lifecycle-e2e.py`（`--interface container`/`vm`） | Debian 13 / Incus 7.0.1 / amd64 / btrfs，嵌套 KVM | 2026-09-26 | 两档同名双租约各自只见自己的实例（[两档生命周期](../reviews/2026-09-26-incus-vm-tier-lifecycle.md)） |
| R-008、R-011 | 同上，受限证书绕过共享库直接请求 | 同上 | 2026-09-26 | 两档 CPU/内存/磁盘超配与 host disk、跨租约网络、proxy、gpu、usb 被拒；容器档 unix-char/unix-block/privileged/`raw.lxc`、VM 档 pci/`raw.qemu` 被拒且声明配置不变；7.0 LTS VM 嵌套虚拟化可见为版本限制 |
| R-025、R-033 | 同上，`exec-cancel-and-independent-reclaim` | 同上，两档 | 2026-09-26 | 取消保持取消身份、独立回收，另一租约仍运行 |
| R-029、R-030、R-032 | 同上 | 同上，两档 | 2026-09-26 | ensure→create→start→exec→stop→delete 两档通过；管理证书重叠/撤销后 guest 身份不变；实例数与根盘实写上限（容器 4.29 GB、VM 3.21 GB，均 ≤4 GiB）；归档 `9b99c5c9…79ae` |
| R-011 | `test-env/scripts/server-incus-lifecycle-e2e.py` | 同上，受限证书直接变更请求 | 2026-09-22 | host disk 与其他租约网络拒绝、原配置不变；完整设备/VM 矩阵待验收 |
| R-011 | `test-env/scripts/server-incus-fence-e2e.py` | 6.0.5 / 7.0.1 / 7.5.1 一次性 VM，放宽的旧 project | 2026-09-26 | 完整 restricted 键收紧、清除键删除、inspect 只读拒绝；daemon 以实例冲突拒绝收紧（特权容器、换档）；7.x 存储池越界与 7.5 VM nesting 被拒，见[实机核验](../reviews/2026-09-26-incus-fence-native-validation.md) |
| R-025 | `test-env/scripts/server-incus-lifecycle-e2e.py` | 同上，真实运行 exec 取消 | 2026-09-22 | 取消错误、独立删除及另一租约保持运行通过；controller 迟到创建/crash 待验收 |
| R-031 | `test-env/scripts/server-incus-lifecycle-e2e.py` | 同上，两份独立证书与相同实例名 | 2026-09-22 | 各自只读回自己的 workload；全平台/产品镜像矩阵待验收 |
| R-008 | `test-env/scripts/server-incus-lifecycle-e2e.py` | 同上，绕过共享库参数校验 | 2026-09-22 | 直接 CPU/内存/磁盘超配及跨租约 NIC 请求被拒绝；完整围栏矩阵待验收 |
| R-008 | `test-env/scripts/server-incus-fence-e2e.py` | 同上三档，受限证书直接请求 | 2026-09-26 | 容器档拒绝 VM、VM 档拒绝容器（`Reached maximum number of instances of type`），同档请求通过项目准入；VM 实际启动未验收，见[实机核验](../reviews/2026-09-26-incus-fence-native-validation.md) |
| R-029 | `test-env/scripts/server-incus-lifecycle-e2e.py` 的 `management-certificate-rotation` 子项 | 独立 Ubuntu 26.04 amd64 / Incus 6.0.5 / 运行中双租约 | 2026-09-23 | 前轮 15 项原生门禁通过，旧证书拒绝、新证书可管理且 guest 身份不变；不代表 Core 自动轮换事务或 VM/ARM64 |
| R-030 | `test-env/scripts/server-incus-lifecycle-e2e.py` | 同上，实际 Provider 与共享客户端 | 2026-09-22 | ensure/重复/inspect → 容器 create/start/exec/stop/delete 通过；正式镜像与 VM 档待验收 |
| R-032 | `test-env/scripts/server-incus-lifecycle-e2e.py` | 同上，实例数限制及 btrfs 4 GiB 根盘 | 2026-09-22 | 实例数与直接超配拒绝、实际写满通过；ZFS/VM/正式镜像待验收 |
| R-033 | `test-env/scripts/server-forgejo-onejob-e2e.py` | 默认容器档真实 Forgejo 15.0.7 + 生产 controller，SIGTERM 取消与 SIGKILL 后保留 state 重启 | 2026-09-22 | 两场景均回收实例、根盘与 registration，见[闭环记录](../reviews/2026-09-22-incus-onejob-closeout.md)；state volume 丢失与 VM 档的 controller crash 未覆盖 |
| R-034 | `test-env/scripts/server-incus-lifecycle-e2e.py`（`typical-job-wall-time`）与 `server-incus-lifecycle-lab.py` | Debian 13 / Incus 7.0.1 / amd64 / btrfs，嵌套 KVM，同一实验 VM 内两档 | 2026-09-26 | 创建到就绪：容器 5.0/4.4 s，VM 57.0/56.4 s；典型作业墙钟：容器 8.0 s，VM 47.2 s（[两档生命周期](../reviews/2026-09-26-incus-vm-tier-lifecycle.md)）；嵌套虚拟化与 HDD 宿主下的相对基线，非目标 NAS 裸机值 |
| R-027 | `test-env/scripts/server-forgejo-onejob-e2e.py` | 默认容器档真实 Forgejo 15.0.7 + `lab-r11` 不可变镜像 | 2026-09-22 | 正常、显式失败、SIGTERM、SIGKILL 恢复与未授权仓库五场景通过（M5a），见[闭环记录](../reviews/2026-09-22-incus-onejob-closeout.md)；VM/ARM64 未覆盖 |
| R-041 | 待新增 `test-env/scripts/server-incus-longlived-e2e.sh` | 长驻档持久卷与入站（第三阶段） | — | 待执行 |
| R-042 | 待新增 `test-env/scripts/server-incus-longlived-e2e.sh` | 长驻档下既有边界不被削弱 | — | 待执行 |
| R-166 | `test-env/scripts/server-incus-lifecycle-e2e.py --interface volumes` | ln 一次性 VM，Debian 13 / Incus 7.0.1 / btrfs，容器档 | 2026-10-11 | 通过：超容量、其他池、快照、导出、宿主路径、未声明租约挂卷均被 daemon 拒绝（§8.10） |
| R-169 | 同上 | 同上 | 2026-10-11 | 通过：删实例后卷保留，新实例读回原数据，已挂载卷拒删 |
| R-170 | 同上 | 同上 | 2026-10-11 | 通过：撤销后证书失效、卷保留，他人证书接管被拒，原租约重新加入读回原数据 |
| R-171 | 同上，另 `TestNativeUninstallKeepsPoolWithLeaseVolume` | 同上 | 2026-10-11 | 通过：全 project 清单可见租约卷；卸载池检查有卷时阻止、删卷后放行；完整卸载动作未带卷执行 |
| R-044 | `test-env/scripts/server-incus-network-e2e.py` | 同一 Debian 13 / Incus 7.0.1 实验 VM，上游为独立 netns 与文档地址段 | 2026-09-26 | IPv6 启用租约两族流量都 masquerade 为实验 VM 上游地址，IPv6 关闭租约无全局 IPv6 且 IPv4 masquerade |
| R-044 | 同上，伪造源与故意漂移反例 | 同上，Provider 自有网桥 ACL（r10） | 2026-09-27 | 两租约伪造两族源地址上游计数 0，IPv6 租约伪造 IPv6 到达实验 VM 4 个报文；allow-all 漂移泄漏 4 个、`inspect` 未就绪、`ensure` 修复后增量 0；归档 `c45232f8…f305`（[来源围栏](../reviews/2026-09-27-incus-source-fence-acl.md)） |
| R-044 | 同上，按 M10a 租约网络模型更新的脚本 | Debian 13 / Incus 7.0.1 一次性 VM，`r1-net-m10a`，Provider 来自 `1d7e72a9` | 2026-10-11 | 两族 masquerade、两租约伪造源上游计数 0（IPv6 租约到达实验 VM 4 个）、漂移泄漏 4 个后 `inspect` 未就绪、`ensure` 修复；归档 `942277ea…111d`（§8.4） |
| R-047 | `test-env/scripts/server-incus-host-provision-e2e.py`、`server-incus-host-action-e2e.py`、`server-incus-core-projection-e2e.py` | 三个一级发行版 amd64 宿主审批；26.04 真实 Core CLI/Hook/Provider/Compose 双合成消费者 | 2026-09-24 | 三档宿主以 Incus 7.0.1 各 23 项通过（2026-09-26），加入 ACL 盘点后 Ubuntu 26.04 复验 23/23（2026-09-27）；Core 七阶段（含 prune、清理与撤销）于 host-v43 通过，无需手填连接/架构；正式安装器及实际业务部署另验 |
| R-048 | `test-env/scripts/server-incus-host-provision-e2e.py`、`server-incus-host-action-e2e.py`、`server-incus-core-projection-e2e.py` | 跳过、重复执行、保留卷拒绝、两种卸载及 Core 新冻结部署/撤销 | 2026-09-24 | 三档精确删包/保留原包/重复卸载通过；Core 新版本实际激活保持凭据、撤销后拒绝旧凭据且私有 Store 不变；2026-09-27 删包前盘点加入 `network-acls`，Core 清理 ACL 后审批卸载通过；完整降级/失败恢复仍未完成 |
| R-050 | `test-env/scripts/server-incus-host-action-e2e.py` 与 `server-incus-core-projection-e2e.py` | 回环 daemon、实际控制桥及 Core 自动投影的两个非 root 消费者 | 2026-09-24 | 宿主传输正反例与 Core 自身租约/既存项目隔离通过，业务网关优先级不变；完整 LAN/双栈及实际 Forgejo/AI Agent 部署另验 |
| R-053 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`reachability_matrix`） | r26 Debian 13、r27 Ubuntu 26.04（§14.2） | 2026-10-10 | 公网命名空间经宿主 IPv4 与 IPv6 地址以 HTTPS 访问 lnlan 的发布，经 Traefik 与租约 ACL 到达只有 IPv4 后端的 guest（每轮 2 项） |
| R-054 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`http_publication_through_traefik` 等） | r16、r26、r27；契约测试 `internal/computeingress/route_template_test.go` | 2026-10-10 | 需求按操作者选择改写后通过：中介把路由写进 Traefik 已监视的动态目录 `compute-http/`，实机经真实 Traefik 到达 guest；Traefik 侧无相关配置；契约测试用 Traefik entrypoint 渲染同一路由（含与不含 middleware）并比对结构一致，删掉 TLS 的变异被测出 |
| R-055 | `test-env/scripts/server-incus-runner-image-e2e.py`、`incus-image-artifacts build`；`server-incus-core-projection-e2e.py` | 独立构建 VM 上真实 distrobuilder 烘焙 `policy-loader-r1`（Ubuntu 26.04）与 `trust-r2`（Debian 13）；Core apply 从冻结目录导入 | 2026-09-25 | build/export/重复构建返回 `existing=true` 且 release 不变（[固定策略加载器](../reviews/2026-09-25-forgejo-fixed-policy-loader.md)）；apply 只导入冻结摘要、从不烘焙（2026-09-26 Core 轮）；VM 档产品镜像未烘焙 |
| R-055 | `test-env/scripts/server-incus-core-projection-e2e.py`（`rollback_restores_lost_image_from_frozen_artifact`、`lost_frozen_artifact_fails_without_rebuild`） | 全新 Ubuntu 26.04 amd64、审批安装的 Incus 7.0.1、真实 Core CLI（host-v44） | 2026-09-27 | 删掉回滚目标的镜像后 `anas rollback` 从上一部署冻结产物导入同一 fingerprint；删掉 daemon 镜像与部署冻结产物后 apply 以 `start_failed` 失败、历史不变、未重建；归档 `0767df9a…94a9`（[prune 与镜像验收](../reviews/2026-09-27-incus-image-prune.md)） |
| R-057 | `test-env/scripts/server-incus-host-action-e2e.py` | Debian 13 / Ubuntu 24.04 / 26.04 三档 amd64 | 2026-09-26 | 三档同工件以 Incus 7.0.1 各 23 项审批/正常供给卸载通过；其他架构、故障恢复与正式默认部署不由此推导 |
| R-094 | `test-env/scripts/server-incus-unadapted-e2e.py` | Debian 14 testing（forky）amd64，已安装审批链路 | 2026-09-27 | 预检与安装计划 `disabled`/`distribution_not_adapted`，确认执行只记禁用回执，dpkg/APT/Incus 均未改变（[验收记录](../reviews/2026-09-27-incus-unadapted-distribution.md)） |
| R-063 | 待新增 `test-env/scripts/server-incus-ingress-e2e.sh` | 实例启停与 Traefik 路由增删同步 | — | 待执行 |
| R-087 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`request_files_cannot_widen_publication`、`forward_auth_frozen_at_apply`） | r26、r27（§14.2） | 2026-10-10 | 越权端口、其他租约地址、网关、前缀外实例、非法标签与多余字段的请求文件，以及手写路由、符号链接与第二个硬链接均不生效；路由只带渲染方决定的 `https` 入口与冻结的 middleware；uid 65532 不能写 Traefik 动态目录（夹具的 `http_request_owner` 为 `0:0`，非特权身份单独核验） |
| R-088 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`request_files_cannot_widen_publication`） | r26、r27（§14.2） | 2026-10-10 | 绕过共享客户端直接写入请求目录的越权请求由 anasd 内的中介拒绝并记录原因，已发布路由不变 |
| R-095 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`forward_auth_frozen_at_apply`、`request_files_cannot_widen_publication`） | r26、r27，合成 `forward_auth` 提供方 `lnauth`（§14.2） | 2026-10-10 | 部署声明 `forward_auth` 后两条路由都带 `lnet-auth@docker`，未带凭据得 401、带凭据到达 guest；要求 `auth: none` 或自带 `middlewares` 的请求不被读取，新请求同样被拦；部署回 `none` 后恢复 |
| R-072 | `test-env/scripts/server-incus-core-projection-e2e.py`（`image_prune_confirmed_delete`） | 全新 Ubuntu 26.04 amd64、审批安装的 Incus 7.0.1、真实 Core CLI；`lab-r2` 部署激活失败后 stop | 2026-09-27 | 计划只删 `anas-core-one` 的 `lab-r2`，`lab-r1` 以 current/previous 部署保留；确认后删除并逐项核验、读回两 project 只剩 `lab-r1`；归档 `1af11534…b56b`（[prune 验收](../reviews/2026-09-27-incus-image-prune.md)）；多工作区与 VM 档镜像仅单元覆盖 |
| R-101 | 待接续 `test-env/scripts/server-forgejo-stop-e2e.py` | 真实宿主审批、Core 租约与默认 Docker 下的 guest/Forgejo | — | 待执行；确认事务单元通过不替代产品联合验收 |
| R-102 | `internal/incusingresshost/forwarding_native_linux_test.go`；真实 guest 场景待接续 | 全新 Ubuntu 26.04 amd64 / 默认 Docker DROP | 2026-09-26 | 内核精确许可、物理 veth 源冒用拒绝再次通过；端点是 namespace，真实租约/跨租约替换待验收 |
| R-103 | `internal/incusingresshost/forwarding_native_linux_test.go`、失败撤回回归；真实 stop/revoke 待接续 | 新连接拒绝、原已建立 socket 及精确 conntrack 分开核验 | 2026-09-26 | 内核新连接/原连接撤销通过，启用后失败统一补偿回归通过；完整业务停止与租约撤销未关闭 |
| R-104 | `internal/incusprovision/forwarding_retirement_native_linux_test.go`；业务入口待接续 | 实际安装后端、Incus trust/空实例/网桥，Core stopped 和旧 grant 为夹具 | 2026-09-26 | 原始拒绝、自然空清单、显式/重复退役及墓碑/依赖解除通过；地址/接口变化、崩溃/重启和完整宿主卸载仍待验收 |
| R-105 | `test-env/scripts/server-incus-forwarding-e2e.py` 与 `internal/incusingresshost/forwarding_native_linux_test.go` | 独立默认 Docker、既有管理员拒绝和原始策略保留 | 2026-09-25 | 原9项临时许可因果实验通过；候选生产执行器完整正反向验收仍待完成 |
| R-105 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`admin_forward_rules_keep_precedence`、`host_network_rules_removed`） | r26、r27，现行静态规则（§14.2） | 2026-10-10 | 管理员在 FORWARD 首位的拒绝规则先生效，重启恢复单元后仍在首位、Docker 的 FORWARD 策略不变；删除后放行；卸载只删 ANAS 自己的规则（每轮 9 项） |
| R-106 | `test-env/scripts/server-incus-fence-e2e.py` | 一次性 VM：Ubuntu 26.04 官方 6.0.5、Debian 13 trixie-backports 7.0.1、Ubuntu 26.04 Zabbly 7.5.1 | 2026-09-26 | 三档 16/18/19 项必需检查全部通过：第二工作区与所有者撤销后均拒绝、未标记共享 project 拒绝、额外受限证书使 inspect 未就绪、`default` 拒绝；真实 Core 多工作区部署未验收，见[实机核验](../reviews/2026-09-26-incus-fence-native-validation.md) |
| R-111 | `test-env/scripts/server-incus-core-projection-e2e.py`（`removed_consumer_lease_is_revoked`） | 全新 Ubuntu 26.04 amd64、审批安装的 Incus 7.0.1、真实 Core CLI apply 移除一个合成消费者 | 2026-09-26 | 证书从信任库消失、project 保留、state 记 confirmed、另一消费者不受影响；归档 `def8edce…e19e`；撤销失败路径为单元层；2026-09-27 host-v43 带来源围栏 ACL 的 Provider 复验通过 |
| R-113 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`reachability_matrix` 与各存活检查） | r16（§14.1） | 2026-10-08 | `internet` 档（lninet.workers、lnside）公网可达；局域网、宿主地址与 Docker 发布端口、其他租约、Docker 网络与链路本地地址均拒绝（26 项） |
| R-114 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（同上，`cli_activation_prunes_changed_routes`） | r16（§14.1） | 2026-10-08 | `internet_lan` 档（lnlan 与改档后的 lnside）另可达局域网与附加网段，其余拒绝项不变（22 项） |
| R-115 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`reachability_matrix`、`late_docker_network_is_not_lan`） | r16（§14.1）；r26 Debian 13 docker.io 26.1.5、r27（§14.2） | 2026-10-10 | `internet_lan_host` 档（lnhost）宿主端口与 Docker 发布端口可达，未发布容器端口与其他租约拒绝；docker.io 26 不自己拦截未发布端口，由静态规则挡住（每轮 12 项） |
| R-116 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`reachability_matrix` 与各存活检查） | r16（§14.1） | 2026-10-08 | `modules_only` 档（lnmods）只经 Traefik 入口到达 Module，公网、局域网与宿主均拒绝（12 项） |
| R-117 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`reachability_matrix`） | r16（§14.1） | 2026-10-08 | `module_access` 打开（lnlan）经 Traefik 到达 Module、关闭（lninet）拒绝（6 项） |
| R-118 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`traefik_address_change_and_anasd_start`、`policy_and_traefik_after_restart`） | r16（§14.1） | 2026-10-08 | Traefik 停止后被另一容器占走原地址再启动、anasd 重启与宿主重启后，`anas-traefik` 都跟随当前地址，经 Traefik 的访问恢复；apply 重建 Traefik 未单独测 |
| R-120 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`late_docker_network_is_not_lan`） | r16（§14.1） | 2026-10-08 | 实例运行后新建的 Docker 网络与容器，`internet_lan` 与 `internet_lan_host` 实例都不能访问（6 项） |
| R-122 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`reachability_matrix`） | r16（§14.1） | 2026-10-08 | 四档实例都能用本租约网关的 DNS，非槽位实例经 DHCP 取得地址（6 项） |
| R-123 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`reachability_matrix`） | r16（§14.1） | 2026-10-08 | `intra_lease` 打开（lnlan）两实例互访可达、关闭（lninet）拒绝（5 项）；打开时同租约经宿主端口访问自己的槽位可达（r16 只记录，此后改为断言） |
| R-124 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`cli_revocation_ends_connections`、`console_revocation_ends_connections`） | r16（§14.1） | 2026-10-08 | CLI 移除 lninet.side、控制台计划并应用移除 lninet：已建立的连接停止应答，证书 404、ACL 清空、实例停止，管理员重新启动的实例新连接仍被拒 |
| R-126 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`static_forwarding_rules_after_docker`、`admin_forward_rules_keep_precedence`、`policy_and_traefik_after_restart`、`host_network_rules_removed`） | r16（§14.1）；r26、r27（§14.2） | 2026-10-10 | 部署后与重启后六条 `anas-lease-forward-*` 依次排在 Docker 规则之后（docker.io 26 不写 IPv6 规则时 ip6tables 只核对顺序）；管理员首位规则先生效；审批卸载后规则、端口表、占位与开机恢复单元全部删除 |
| R-129 | `server-incus-lease-network-e2e.py`（`console_lease_page`）与 `test-env/helpers/console-page-probe` | r26 Debian 13，无头 Chromium 154（§14.2） | 2026-10-10 | 四个租约各方向的放行/拒绝与 API 一致，放行与拒绝的线型、颜色、箭头不同；页面只有刷新按钮、无表单、只发 GET；截图 `99442813…dffdf6` 人工查看无误 |
| R-130 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`reachability_matrix` 与重启后策略） | r16（§14.1） | 2026-10-08 | 局域网、宿主与其他容器主动连入各档实例被拒，出站回包、DHCP 与 DNS 正常（18 项） |
| R-133 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`reachability_matrix`） | r16（§14.1） | 2026-10-08 | lnlan（HTTP 发布与槽位绑定）、lnhost（槽位绑定）：Traefik 到发布端口、外部来源到绑定端口可达，未声明端口与其他来源拒绝（10 项） |
| R-135 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`http_publication_through_traefik`、两次撤销与授权变更） | r16（§14.1） | 2026-10-08 | HTTP 发布、授权与档位变化、CLI 与控制台撤销前后，宿主 nft 规则集、路由与永久邻居项不变；比较时排除 Incus 自己的表、端口绑定表、Docker 为 Module 网络写的规则与路由及网桥 linkdown 标志 |
| R-136 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`reachability_matrix`） | r16（§14.1） | 2026-10-08 | 不同租约（含 lninet 的两个租约）两族直连全被拒，含先建的 lnhost 到后建的 lnmods（此时只由 lnmods 自己的 ACL 拦截）；另一租约经宿主地址访问本租约的端口绑定被拒（20 项） |
| R-137 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`reachability_matrix`） | r16（§14.1） | 2026-10-08 | 经 Traefik 访问另一租约的 HTTP 发布受访问方档位与 `module_access` 约束（4 项） |
| R-138 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`reachability_matrix`、`explicit_port_conflicts_fail_apply`） | r16（§14.1） | 2026-10-08 | 两个租约在宿主各地址上的不同端口都生效；与另一租约端口、宿主进程、Docker 发布冲突的三次 apply 都被拒且活动部署不变 |
| R-140 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（各存活检查与 `lnetSameACLs`） | r16（§14.1） | 2026-10-08 | 改 lnlan 授权与 lnside 档位、撤销 lnside、撤销 lninet 与重启后，其他租约的档位、HTTP 发布与端口绑定照常（39 项）；其他租约 ACL 去掉“其他租约网段”与宿主地址列表后不变 |
| R-145 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`mediator_down_routes_stay_then_reconcile`） | r16（§14.1） | 2026-10-08 | anasd 停机时已发布路由可用、新发布不生效；停机期间删一个路由文件、加一个孤立路由，启动后孤立路由删除、缺失路由补齐 |
| R-147 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`cli_activation_prunes_changed_routes`、`held_connection_and_removed_module_config`、`console_revocation_ends_connections`） | r16（§14.1）；r26、r27（§14.2） | 2026-10-10 | CLI 部署：中介停机时激活即删除授权改变的路由，启动后按新授权重新发布；控制台部署：同一计划把 lnlan 的 HTTP 授权改回 8080，激活后旧路由删除、以新文件名重新发布 |
| R-150 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`reachability_matrix`） | r16（§14.1） | 2026-10-08 | TCP 与 UDP 原样到达 guest，guest 看到真实客户端地址（3 项） |
| R-151 | `test-env/fixtures/incus-lifecycle-lab/proxy-nat-probe.py`（规则原型） | 一次性 Debian 13 VM / Incus 7.0.1，`r12-proxy-nat-probe` 诊断轮 | 2026-09-29 | 手写 `fib daddr type local` 规则：宿主各地址上的端口转到实例，宿主外连与转发流量不受影响；产品实现待验收（[探测记录](../reviews/2026-09-29-incus-proxy-nat-wildcard-probe.md)） |
| R-151 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`reachability_matrix`、`port_binding_holds_and_host_addresses`） | r16（§14.1） | 2026-10-08 | 产品实现：宿主各地址（含绑定后新增的地址）上的端口都转到槽位，回环地址不接管，宿主外连与转发不受影响（8 项） |
| R-152 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`port_bindings_applied_by_hostd`） | r16（§14.1） | 2026-10-08 | 绑定随 apply 由 hostd 的 `incus.ports.sync` 写入端口表，冲突变体被拒时端口表不变 |
| R-154 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`explicit_port_conflicts_fail_apply`、`auto_port_skips_taken_ports`） | r16（§14.1）；r26、r27（§14.2） | 2026-10-10 | 显式端口被宿主进程占用时 apply 失败并记入运行问题，之后成功的 apply 关闭该问题；宿主进程占住批准范围内 6/7 的端口时 `auto` 落在空闲端口、可从局域网到达，已有 `auto` 端口不变 |
| R-157 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`reachability_matrix`、`squatted_binding_left_out_and_recorded`） | r16（§14.1） | 2026-10-08 | 经宿主 IPv6 地址访问绑定到达槽位固定 IPv6，重启后同样（4 项） |
| R-160 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`port_binding_holds_and_host_addresses`） | r16（§14.1） | 2026-10-08 | 绑定生效后宿主进程与 Docker 发布同端口都失败，TCP 连接与 UDP 报文之后占位仍在 |
| R-161 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`early_port_squatter_installed`、`squatted_binding_left_out_and_recorded`） | r16（§14.1） | 2026-10-08 | 开机先于占位抢占一个 UDP 绑定端口：该绑定不生效并记运行问题，抢占进程照常应答，其余 TCP/UDP 与 IPv6 绑定恢复；r15 发现开机同步误删绑定，修复后通过 |
| R-162 | `server-incus-lease-network-e2e.py` 与 `compute_lease_network_native_linux_test.go`（`binding_drift_recorded_by_anasd`） | r16（§14.1） | 2026-10-08 | 人为停掉占位、改动端口表后，anasd 在 Docker 事件触发的检查中记录运行问题；anasd 重启触发同步修复后问题关闭 |
| R-108 | `test-env/scripts/server-incus-host-action-e2e.py` | 三个一级发行版 amd64，Zabbly `lts-7.0` 固定来源与钉包 | 2026-09-26 | Debian 13、Ubuntu 26.04、24.04 各 23 项审批/供给/卸载通过，实际安装 Incus 7.0.1 且精确删除受管包，见[验收记录](../reviews/2026-09-26-incus-host-action-7.0.1-acceptance.md)；来源不可用时的失败指引与 ARM64 未实测 |

## 11. 文档同步

| 文档 | 需要的变更 | 状态 |
| --- | --- | --- |
| `contracts/compute` README 与技术文档（中英文） | 改为租约语义，去掉单消费者假设 | 已完成 |
| `modules/incus` README 与技术文档（中英文） | 新建 | 已完成 |
| [Forgejo Module 设计](../../docs/architecture/forgejo-module-design.md) §4 | Incus 控制面归属改为 `incus` Module + 共享客户端 | 已完成（2026-09-26，§4.2 分 daemon/围栏/实例生命周期三处归属） |
| [Forgejo Module 实施计划](../../modules/forgejo/dev-docs/plans/archived/forgejo-module.md) M2 | 只保留“作为消费者接入”，Provider 工作引用本计划 | 已完成（2026-09-26） |
| [Module 专属命令能力](module-command-capability.md) M4 | `incus-doctor` / `incus-runner-reconcile` 的归属确认 | 已完成（2026-09-26）：二者为 Forgejo 消费者命令、只用租约；daemon 启停归宿主特权动作通道 |
| compute Contract 与 `incus` Module 技术文档（中英文）、使用指南 | 租约结束路径（`INCUS-R-111`）、`deletion_policy` 只收 `retain`、结果 schema 描述 Core 记录的租约 | 已完成（2026-09-26） |
| [宿主供给设计](../../docs/architecture/incus-host-provisioning.md) §5、§7 | 入站改为 `none`、`published` 两档，经 Traefik 的 HTTP 发布（anasd 内的中介）与 Docker 式端口绑定（hostd 同步端口表）分开；§7.5—§7.14 标为已取代；中英文架构索引同步 | 已完成（2026-09-29，设计）；compute Contract、`incus` 与 Traefik Module 文档待实现时同步 |
| compute Contract 与 `incus`、`ai_agent`、`forgejo`、`traefik` 技术文档（中英文）；宿主供给设计 §5.1.8、§5.6、§7.5 | 删除旧转发许可与逐发布入站实现的描述，改为删除清单；端口范围默认值、无 hostd 时拒绝与可配置项一览 | 已完成（2026-09-30） |
| compute Contract 与 `incus` 技术文档、README（中英文）；使用指南；Forgejo 设计 §4.3；宿主供给设计 §1、§5；宿主通道设计 §15；命令 JSON 契约 `issues` | 租约网络、HTTP 发布、端口绑定的实现说明；撤销停止实例；两种发布的差异（`INCUS-R-163`）；同步动作 | 已完成（2026-10-03） |

## 12. 当前阻塞与执行顺序

1. M10a、M10b、M11、M11b、M11c 的代码与单元测试于 2026-10-03 完成（[实施记录](../reviews/2026-10-03-incus-lease-network-implementation.md)）；2026-10-08 实机 r16 与 2026-10-10 同一工件在 Debian 13（r26）、Ubuntu 26.04（r27）的两轮通过，R-054 按操作者选择改写并有契约测试，五个里程碑均已关闭（§14.1、§14.2）。仍未覆盖 ARM64 与 VM 档；尚无内置消费者声明 HTTP 发布或端口绑定。命名镜像解析已定案并随 M12 关闭。
2. M8b staging 构建验证已完成；M10/M11/M6 已有 §1 所述范围的实机通过基线，剩余平台/隔离档及当前候选制品仍需核验，不得泛化为完整发布范围通过。
3. 宿主动作通道与统一动作 ABI 的实现仍分别归各自计划，Incus 只接入，不在本计划重复分配其需求。
4. v7.3.0 bridge/project 兼容性缺陷已修复为 default project 独立 bridge 与精确网络授权，历史证据与反例见[核验记录](../reviews/2026-09-10-incus-network-proxy-validation.md)。早期“独立宿主尚无证据”已被后续两档生命周期及网络实测取代；当前有效边界见 §1、§10、§14。
5. M8 长驻档和 M14 后续发行版保持预留。完成文档整理不表示这些阶段已实施。
6. M15 租约持久卷的容器档实现与指定实机验收已完成（§8.10）；VM/ARM64 和内置消费者业务接入不由该结果覆盖。
7. 2026-10-30 本机回归与发布复核见 §16：源码可交叉编译，不代表当前完整发布矩阵通过；同步合并竞争仍需反例，当前共享 Core/Linux 回归和全仓门禁尚未全绿。
8. 2026-12-06 发布复验曾被阻塞（§18.3）：Incus 7.0 LTS 自 7.0.2 起把项目内存储的镜像计入 project `limits.disk`。已按用户当天决定在 `projectDiskLimit` 加白名单镜像余量，nans 四阶段复验通过，阻塞解除。

2026-09-10 文档整理仅核对代码与契约、修正进度表达；本轮没有执行真实 Incus、Docker 镜像构建或
one-job 验收。旧清单中的共享构建决策和客户端提取阻塞已经移除。

## 13. 2026-09-10 bridge 修复记录

- [x] 网络 API 显式指向 default project；租约关闭 network feature 并精确授权单个 bridge。
- [x] 网络归属/type/外部接口守卫；保留已分配子网，IPv6 关闭时移除旧 NAT；写后读回。
- [x] 既有 network-isolated project 拒绝隐式迁移；`inspect.ready` 包含精确网络作用域。
- [x] TLS fake 拒绝非 default bridge 请求，profile 按 project 分区；回归覆盖双租约、冲突拒绝、
      子网稳定性及 project/network 写入未生效时不登记证书。
- [ ] 实机接网与网络写权限、跨租约流量隔离、两档生命周期仍待 M6 验收。

验证结果见 §9。最初沙箱测试因禁止本地监听失败；获准放开测试进程的沙箱限制后，
Incus/共享客户端专项测试和全仓 Go 测试均通过。TLS fake 测试不能替代真实宿主验收。

### 本轮接续边界（2026-09-10）

结构化镜像声明不兼容旧字符串。没有镜像冻结信息的历史 deployment 不再可由新 Core 重放，
需新 apply；旧元数据仍可加载用于停止与替换，执行前拒绝旧镜像声明；已有 Secret 不重铸。镜像目录历史独立存于 Core state，不随 deployment 留存清理。
宿主供给、独立 lease_secret、生产中介、运行时生命周期对账、自动导入与 distrobuilder 尚未完成。
本轮不提交、不合并；真实宿主验收继续阻塞，不以单元测试改变 Module developing 状态。
文档和 Web API 检查最初因工作树缺少 node_modules 失败，按已有锁文件离线安装后重跑通过，锁文件未改变。

### 接续记录（2026-09-11）

M11 的独立 `lease_secret` 已落地：32 字节随机、每资源单独 Secret Store 条目、跨 apply 稳定，
不与客户端证书同存或派生。Forgejo 两个 compute 服务与 AI Agent orchestrator 接收敏感投影；
Provider ensure 与 guest 不接收。Deployment/resource state 只存引用。旧冻结部署读取/重放不
生成密钥；新 apply 补齐时保留客户端证书。已损坏/空值、错误归属、跨租约引用和已记录引用对应
的 Store 条目丢失均失败，不静默换 URL。禁止凭据声明冒用命名密钥，排除通用轮换与 `--all`。

新增回归覆盖持久化重载、证书独立性、作用域、config list 与验证 Hook 脱敏、旧部署补齐、
冻结重放，以及实际文件 copy backup/restore 后密钥和 HMAC 派生结果一致。仅测试命名结果稳定性，
未交付域名派生 API 或运行时发布；专属密钥轮换命令仍待凭据计划 CRED-R-015 对接。

全仓 `go vet ./...` / `go test ./...`、共享构建、Module/Contract 文档生成检查、需求/计划/状态门禁、
API 一致性与双语文档构建通过。升级门禁仍因基线缺少 `ai_agent` 目录条目失败。
操作者指定的 Ubuntu 26.04 宿主已完成只读检查与隔离 namespace 数据面实验：实际加载生成 nft
规则，20 项 HTTP/来源隔离/冒用/反向/IPv6/已有流撤销/超时检查及宿主规则不变检查通过。
已补可复现入口 `test-env/scripts/server-incus-http-netns.py`；记录见
[2026-09-11 实验报告](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-11-incus-http-netns-validation.md)。首轮夹具来源恢复失败，
修正接口恢复步骤后完整复测通过。未修改现有 Docker、宿主防火墙或其他测试实例。
该宿主缺少 Incus CLI、`/dev/kvm` 与 conntrack CLI；没有运行真实受管 guest、Traefik、规则共存、
IP 复用或 conntrack 删除验收。M6 与 M11 的实机退出条件保持未完成。未提交、未合并。


### 编码优先与后续 E2E（2026-09-11）

按操作者最新要求，先完成代码、文档与本地门禁，之后执行服务器 E2E。待测场景已提前写入
[服务器 E2E 清单](../../test-env/fixtures/incus-network-prototype/e2e-plan.md)：结构化 apply/冻结回滚、
消费者配置、存储池准入、真实写满、双消费者围栏、两档生命周期与 HTTP 规则共存/撤销/IP 复用。
已有原型和密钥实现不重做；上述待测项不因本地测试通过而标记完成。

本轮发行版 Incus 6.0.5 探查已观察到 dir 池跳过磁盘配额而旧 Provider 返回 quota_enforced=true。
修复增加存储池只读准入和写后复核，仅接受 Created 的 btrfs/zfs；缺失、未就绪、dir 与未准入驱动
在 ensure 租约副作用前失败，inspect 保留项目存在/限制信息但不再报告配额就绪。该准入并非实际
磁盘写满证据，M6/R-032 保持待验收。未开放生产 ingress、TCP/UDP 或自动宿主安装。

本轮新代码的全仓 `go vet ./...` / `go test ./...`、共享构建、Module/Contract 生成检查、需求/计划/
状态检查与双语文档构建均通过。已有 `ai_agent` 升级目录缺口未改变。远程测试 guest 最后确认仍未成功启动；已停止并清理
本轮独立 daemon、临时目录与残留测试 AppArmor profile，确认无测试进程/挂载/loop，
停止后的宿主 nft 摘要与基线一致。后续按上述清单统一执行，不继续即兴扩大远程实验。


### HTTP 原型编码接续（2026-09-12；本轮不测试）

按操作者要求只继续代码、文档与格式化，暂不运行编译、测试、验证门禁或服务器操作。新增
`cmd/incus-network-prototype/capture.go`：显式实验 Unix sockets 的 GET 采集，交叉核对 Incus
project/bridge/NIC/地址分配、Docker endpoint 和宿主 veth，并以两轮观测拒绝漂移；复用已有
`computeclient.NetworkName`，未加 Go 依赖。此特权实验入口不是生产只读中介，不改变 Module 挂载。

`--previous`/`--withdraw` 生成有顺序的生命周期计划。旧身份撤销后保留拒绝表，同拓扑替换使用
单次 nft 事务；拓扑改变要求结束旧实验，不能沿用旧路由。采集失败或当前观测不可发布时只输出
有效旧记录的撤销计划。输入增加 64 KiB、重复/未知字段、符号链接及嵌套深度拒绝，输出独占创建。
计划是待执行工件，publication.json 不是应用回执；没有宿主动作执行器、IP 预留或运行时 watcher。

用法与边界已同步原型 README、Module 双语技术文档和架构；具体待测项补入
[服务器 E2E 清单](../../test-env/fixtures/incus-network-prototype/e2e-plan.md)。2026-09-11 的通过结果
不覆盖本轮代码。M6/M11、30/75 状态与 developing 保持不变，未提交、未合并。

## 14. M10a/M10b：租约出站分级与租约网络视图（2026-09-28 重排）

需求见[Incus 要求](../requirements/incus-module.md) §7sexies 与 `INCUS-R-105`、`INCUS-R-112`—`R-129`；设计过程见
[出站分级草案](../reviews/2026-09-28-compute-egress-tiers-draft.md)。原逐实例转发许可（`INCUS-R-101`—`R-104`）废弃，
e2e 记录中的相应行保留为历史。

先做实机验证，再写实现。2026-09-30 在一次性 VM 上用探测脚本（`test-env/fixtures/incus-lifecycle-lab/lease-network-probe.py`）
核验了本节与 §15 的待验证项，记录见[租约网络探测](../reviews/2026-09-30-incus-lease-network-probe.md)：

- [x] Docker 对「从其他接口直连未发布的容器端口」的处理：docker.io 26 不拦截，Docker CE 29 自己丢弃；静态规则改用窄规则，从租约网桥到 Docker 网桥只放行 Docker 已 DNAT 的连接（`INCUS-R-126`）
- [x] Incus 7.0.1 在 nftables 网桥上支持 address set，能被 ACL 引用：作出站目的匹配 DNAT 之后的容器端口，作入站来源匹配 masquerade 之前的地址；drop 先于 allow
- [x] lease profile 中网卡的 `security.port_isolation` 即时隔离同一租约内的实例（IPv4、IPv6），出站与 DNS 不受影响
- [x] 开机时 Incus 与 Docker 网桥的启动顺序：Incus 只在 30 秒后重试一次；加 `After=docker.service` 后顺序启动与模拟开机都能监听。据此实施简化评审第 5 项，见下

实现：

- [x] compute Contract 新增 `network.egress`、`network.module_access`、`network.intra_lease`，并随部署冻结（2026-10-03）
- [x] Provider 把档位、开关与局域网清单写进租约网桥的 ACL 和 address set，Traefik 地址清单只按名字引用；`inspect`、`ensure` 覆盖漂移（2026-10-03）。2026-10-08 实测 Incus 网桥 ACL 也过滤同一网桥内的流量，全局 `anas-leases` 含本租约网段，使 `intra_lease` 与经本网关访问宿主失效；按操作者选择改为 `ensure` 时把其他租约的网段直接写进本租约 ACL，`intra_lease` 放行本租约实例地址（不含网关），删除 `anas-leases`
- [x] Core 在 apply 时计算局域网清单（默认路由所在网卡的直连网段加配置的附加网段）（2026-10-03）
- [x] Traefik 地址清单由 hostd 的边界内同步动作写入（2026-10-03，`incus.traefik.sync`）（`INCUS-R-118`、`HOSTACT-R-014`/`R-015`）：`incus.configure` 批准一次；apply 启动 Traefik 后、Traefik 容器重启后与 anasd 启动时由 anasd 触发，hostd 自己从 Docker 读取地址
- [x] `incus.configure` 安装、`incus.uninstall` 删除宿主侧那组固定静态转发规则（窄规则，`INCUS-R-126`；2026-10-03，含开机恢复单元）
- [x] 控制连接简化（简化评审第 5 项）：Incus 直接监听控制网桥网关的 `8443`，`incus.service` 排在 `docker.service` 之后；删除 `modules/incus/control-relay`、它的单元、账号与配置；连接包升为 v2（2026-09-30，[租约网络探测](../reviews/2026-09-30-incus-lease-network-probe.md) §4）
- [x] 租约网桥改用专用前缀（2026-10-03，`ensure` 迁移并删除未使用的旧网桥）；实机上现有测试租约的重建随 e2e
- [x] 租约撤销路径关闭出站并结束已建立的连接（2026-10-03：清空 ACL 并停止运行中的实例）
- [x] 删除逐实例许可实现：`internal/incusingresshost/forwarding_*`、`internal/incusprovision/forwarding_*`、转发宿主动作、部署前的转发撤回（2026-09-30，[删除记录](../reviews/2026-09-30-incus-old-code-removal-and-hostd-simplification.md)）
- [x] 租约网桥默认入站改为拒绝（`INCUS-R-130`，2026-10-03）；产品实现上与 `INCUS-R-122` 一起核验 DHCP、DNS 与出站回包随 e2e
- [x] Provider 的 `ensure` 结果交回租约网桥的网段与网关，Core 记入 resource state（`INCUS-R-159`，2026-10-03）
- [x] 控制台租约网络视图：API（`INCUS-R-128`，含入站档位与发布）与只读图形页面（`INCUS-R-129`）（2026-10-03；页面 e2e 2026-10-10 r26 通过，§14.2）
- [x] 同步 compute Contract、`incus` Module 技术文档（中英文）与 Forgejo 设计 §4.3 的出站描述（2026-10-03）

### 14.1 2026-10-08 实机验收（r16）

- **基线**：工作树快照提交 `df502f5c`（tree `f95bfc0a`，父提交 `aa1944a0`，含当时全部未提交改动，不在任何分支），
  `0.0.0-native.47`，`CGO_ENABLED=0 GOOS=linux GOARCH=amd64 -trimpath`；`anas` `44123d81…`、`anasd` `ff3c3358…`、
  `anas-hostd` `633411d2…`。
- **环境**：ln.hlong.wang 上的一次性 QEMU VM（Ubuntu 26.04 cloud image，2 vCPU/3 GiB，用户态 NAT，无共享卷与网桥），
  审批安装的 Zabbly Incus 7.0.1，VM 自己的发行版 docker.io 29.1.3（数据目录在专用测试路径）；真实 Core CLI 与控制台
  apply、生产 Hook/Provider/anasd/hostd，真实 Traefik 3.7.10 与 lego 镜像构建，Debian trixie 容器档 guest 经共享客户端
  创建；netns 模拟局域网（198.51.100.0/24、2001:db8:51::/64）与公网（203.0.113.0/24），一个 Docker 容器替代 Module。
  五个实验租约：lninet.workers/side（`internet`）、lnlan（`internet_lan`、`module_access`、`intra_lease`、HTTP 发布、
  固定端口绑定）、lnhost（`internet_lan_host`、`auto` TCP/UDP 绑定）、lnmods（`modules_only`）。只覆盖 amd64 与容器档。
- **结果**：重启前后两阶段 14 个阶段全部通过：审批安装/配置/登记 3 个作业，deploy 10、matrix 4、runtime 8 项 Go 子测试，
  控制台租约视图两次（R-128 的 API 数据撤销前 4 份、撤销后 3 份，与冻结声明一致）、控制台撤销计划与应用、after_console 2、before_reboot 2、重启后 4 项；连通检查 209 项中 207 项
  断言全部符合、2 项只记录（R-115 直连容器地址超时；R-123 同租约经宿主端口可达）。QEMU 正常关机、清理通过；ln 宿主
  10 项基线（容器 24、网络 17、nft、两族路由、卷、命名 netns、Docker 配置与单元）前后一致。全程只在一次性 VM 自己的
  Docker 里建停容器，未改动 ln 上的 Docker 容器。证据归档 `ce5fe2bf…42a4`，原始日志与 JSON 在 ln
  `/data/anas-incus-leasenet-20261008.6xdJih/r16-n47-ubuntu2604/reports/`（不入 Git）；逐项结果见 §10。
- **过程**：2026-10-07—08 共 16 轮（r1—r16）。实机发现并修复的产品缺陷，均有修复前失败的回归测试：
  1. hostd 计划投影用未规范化的请求，所有 Incus 审批计划被判为执行无法确认（`internal/hostaction/execute.go`）；
  2. Docker 29 的 `docker events --format {{.ID}}` 以 64 退出，容器启动不再触发同步，改用 `{{.Actor.ID}}`；
  3. Incus 创建对象返回 201，hostd 同步调用按读请求判失败，`incus.configure` 建 `anas-traefik` 失败；
  4. 冻结部署丢失 `http_request_owner`，声明 HTTP 发布的消费者 apply 必败；
  5. `incus.traefik.sync`、`incus.ports.sync` 没有阶段名与结果投影，从未真正执行，失败还会永久卡住宿主动作队列；
  6. 全局 `anas-leases` 含本租约网段（设计问题，按操作者选择改为 ACL 内直接列出其他租约，见 §14）；
  7. 上项新代码在 `modules_only` 租约上回读校验必败（该档不写出站 drop 规则）；
  8. 重启后 anasd 触发的端口同步早于 Incus 拉起租约网桥，把已生效的绑定判为 `lease_bridge_missing` 并移除；现在已生效且
     槽位地址不变的绑定在网桥暂缺时保留（R-161）。
  其余失败属于测试夹具：后续变体导入前未重新加锁、写死的 Module 镜像标签、控制台需要工作区 Module 视图、宿主快照把
  Docker 为 Module 网络写的规则与 Incus 按实例的网卡过滤也算进去、ACL 比较把重新 `ensure` 时更新的其他租约与宿主地址
  列表当作策略变化。
- **未覆盖**：R-129 图形页面；R-126 卸载删除与管理员规则先后；R-115/R-126 的 Debian docker.io 26；R-147 控制台路径；
  R-154 `auto` 跳过被占端口；R-105 在新静态规则上的 e2e；M11 的 R-053（双栈公网 HTTPS 入口）、R-054、R-087、R-088、
  R-095 e2e；ARM64、VM 档与其他发行版。2026-10-10 除 R-054 待确认外均已补齐，见 §14.2。

### 14.2 2026-10-10 实机验收补全（r26 Debian 13、r27 Ubuntu 26.04）

- **基线**：工作树快照提交 `7081dc1f`（tree `851238a3`，父提交 `c397e92e`，含当时全部未提交改动，不在任何分支），
  `0.0.0-native.54`，`CGO_ENABLED=0 GOOS=linux GOARCH=amd64 -trimpath`；`anas` `7edf306d…`、`anasd` `6965d15d…`、
  `anas-hostd` `ae342228…`。两轮用同一工件。
- **环境**：同 §14.1 的一次性 QEMU VM 与拓扑。r26 用 Debian 13 genericcloud，发行版 `docker.io`/`docker-cli`
  26.1.5+dfsg1-9+deb13u1（不自己拦截未发布端口、默认不写 IPv6 规则）、`docker-compose` 2.26.1、`chromium`
  154.0.8037.92；r27 用 Ubuntu 26.04，发行版 `docker.io` 29.1.3-0ubuntu4.1、`docker-compose-v2` 2.40.3；Ubuntu 只以 snap 提供 Chromium，页面用例只在 Debian 上运行。
- **新增用例**（`compute_lease_network_native_linux_test.go` 与 `server-incus-lease-network-e2e.py`）：
  - `request_files_cannot_widen_publication`（R-087、R-088、R-095）：绕过共享客户端直接在请求目录写入越权端口、
    其他租约地址、网关、前缀外实例、非法标签、多余字段（`auth`、`middlewares`、`entryPoints`、`domain`、`url`）、
    手写路由文件、符号链接与第二个硬链接，均不生效、路由不变、anasd 记录拒绝原因；路由只带 `https` 入口；
    非 root 身份（uid 65532）不能写 Traefik 动态目录及其 `compute-http/` 子目录。夹具消费者的
    `http_request_owner` 为 `0:0`（测试进程以 root 写请求），因此非特权身份用 uid 65532 单独核验；
  - `forward_auth_frozen_at_apply`（R-095、R-087）：用合成的 `forward_auth` 提供方 `lnauth`（Hook 输出
    `lnet-auth@docker`，Compose 标签定义 forwardAuth，网关是探测程序的 `--auth` 模式）把 lnlan 的 HTTP 发布改为
    `forward_auth` 并部署：两条路由都带该 middleware，未带凭据的请求得到网关的 401、带凭据得到 guest 应答；
    请求文件要求 `auth: none` 或自带 `middlewares` 不被读取，新标签的合法请求同样被网关拦住；部署回 `none` 后恢复；
  - `auto_port_skips_taken_ports`（R-154、R-153）：宿主进程占住批准范围内 7 个端口中的 6 个，新增的 `auto` 绑定
    落在空闲端口并可从局域网到达，已有 `auto` 端口不变；
  - `admin_forward_rules_keep_precedence`（R-105、R-126）：管理员在 iptables/ip6tables FORWARD 首位插入的拒绝规则
    先于 ANAS 规则生效，重启恢复单元后仍在首位、ANAS 规则仍排在 Docker 之后、Docker 的 FORWARD 策略不变；删除后放行；
  - R-053：公网命名空间经宿主 IPv4 与 IPv6 地址访问 lnlan 的 HTTPS 路由，到达只有 IPv4 后端的 guest；
  - R-147 控制台路径：控制台计划并应用的部署同时把 lnlan 的 HTTP 授权从 8080、8081 改回 8080，激活即删除其路由文件，
    中介按新授权以新文件名重新发布；
  - R-129：Debian 上用无头 Chromium（`test-env/helpers/console-page-probe`，DevTools 协议，带驱动持有的会话）打开
    `#/network`：四个租约各方向的放行/拒绝与 API 一致，放行与拒绝用不同的线型、颜色和箭头，页面只有刷新按钮
    （单工作区不显示工作区选择）、没有表单、只发 GET；截图人工查看无误；
  - 第二阶段末尾：CLI 移除全部消费者（撤销 confirmed、路由与端口表清空、端口占位删除），操作者删除撤销保留的项目、
    网桥与 ACL，控制台审批 `incus.uninstall`，之后宿主无 `anas-lease-forward-*`、无端口表与占位单元、无开机恢复单元，
    FORWARD 链中不属于 ANAS 的规则不变（Incus 控制网络 `br-anas-ctrl` 随卸载删除，Docker 为它写的规则一并消失），
    Traefik 仍在运行（R-126、R-105）。
- **结果**：
  - r26（Debian 13）：两阶段 15 个阶段全部通过（审批安装/配置/登记、deploy 10、matrix 4、runtime 12、租约视图、
    租约页面、before_console 2、控制台撤销、after_console 2、撤销后视图、before_reboot 2、after_reboot 4、teardown 3、
    控制台审批卸载、after_uninstall 2）；连通检查 221 项全部断言通过、无只记录项；页面截图 SHA-256 `99442813…dffdf6`；
    证据归档 `d22a4291…7869c`。
  - r27（Ubuntu 26.04）：同样的 14 个阶段（无页面阶段）全部通过；连通检查 221 项全部断言通过、无只记录项；证据归档
    `e1b960f7…41d9a7`。
  - 两轮 QEMU 正常关机、VM 清理通过；r26 的 ln 宿主 10 项基线前后一致。r27 收尾时 ln 物理网卡 `enp1s0` 在
    03:00:14—03:00:36 掉线再恢复（宿主内核与 systemd-networkd 日志），收尾快照恰好缺少 RA 下发的 IPv6 路由，其余 9 项一致；
    链路恢复后 IPv6 路由与 r27 开始前完全相同。全程只在一次性 VM 自己的 Docker 里建停容器，未改动 ln 上的 Docker 容器。
    原始日志与 JSON 在 ln `/data/anas-incus-leasenet-20261008.6xdJih/r26-n54-debian13/reports/`、`r27-n54-ubuntu2604/reports/`
    （不入 Git）；逐项结果见 §10。
- **过程**：2026-10-09—10 共 11 轮（r17—r27），本轮未发现产品缺陷。失败均属测试夹具或实验环境：`auto` 用例在 hostd 同步前
  探测；Debian 的 `docker.io` 不含 CLI（`docker-cli` 只是 Recommends）；漂移用例与上一步激活触发的同步竞争、卸载前检查早于
  激活同步；页面校验误要求工作区选择框；页面加载刷新共享会话会换发 CSRF 令牌，驱动之后需重新取得；卸载后比较把控制网络的
  Docker 规则算作被改动；VM 内 apt 经 deb.debian.org 停滞、经 mirrors.aliyun.com 的 HTTP/1.1 只有约 150 KB/s，实验脚本改用
  TUNA、USTC、Debian 官方的镜像列表并分段重试下载。r19、r25 的 ln 基线只差 `anas_bridge` 一个 IPv6 临时地址的轮换（宿主
  自身行为，非实验泄漏）。
- **观察（未在本轮处理）**：
  1. 待验证的竞争：同步动作采用 coalesce 策略，触发时若同名作业已在运行就并入它；若该作业在新部署激活前已读完冻结部署，这次
     激活的绑定要等下一次触发才生效（R-152；`incus.traefik.sync` 同理，R-118）。仅为代码推断，未实测，已拆为独立任务；
  2. 控制台任一页面加载都会刷新会话并换发 CSRF 令牌，另一标签页之后的写请求在中央鉴权处得到通用的 `forbidden`，看不到
     `csrf_mismatch` 的“刷新页面”提示；
  3. 租约页面的 IPv6 网段在窄列里于 `/64` 中间折行。
- **R-054 处理**（2026-10-10，操作者选择方案 A）：原文要求复用 `ANAS_TRAEFIK_ROUTE__*` 机制，设计 §5.1.7 写作「用该渲染器」；
  实现是 anasd 中介用 Go 的 `computeingress.RenderRoute` 生成文件 provider 路由。该环境变量机制只在 Traefik 容器启动时读取一次，
  无法承载运行时发布；能复用的只有文件 provider 目录与路由形状，安全校验也全在 Go 侧。因此改写需求第 7 条与 R-054（写入 Traefik
  已监视的文件 provider 目录、路由与 `ANAS_TRAEFIK_ROUTE__*` 同形、Traefik 侧不新增能力或配置）和设计 §5.1.7；删除 Traefik
  entrypoint 中无人调用的 `ANAS_TRAEFIK_RENDER_ONLY` 模式（脚本恢复为加入该模式前的内容，仍属工作树中尚未发布的 Traefik
  `3.7.10-r7`，修订号计算器核对一致）；新增 `internal/computeingress/route_template_test.go`，用该 entrypoint 渲染同一路由与
  中介输出比对。R-054 据 r16、r26、r27 的实机发布与该契约测试判定通过。
- **审阅项**（2026-10-10 对照当前代码与文档）：R-142 中介是 `cmd/anasd/compute_http.go` 的 goroutine，没有新增服务单元；
  R-143 中介（`internal/runner/compute_http.go`）不读 Secret、不调用宿主动作，`random` 域名的标签由持有 `lease_secret` 的
  客户端派生、中介只校验形状；R-148 运行时发布只经请求文件与 `compute-http/` 目录，Core 只在激活时清理授权改变的路由；
  R-062、R-070 见设计 §5.1.6 与 LAN 预留节（`network_mode: nat | lan`、两协议族围栏同时消失、发布授权不含网络模式）；
  R-096 见 compute Contract 技术文档 `auth: none` 处的说明。
- **未覆盖**：ARM64、VM 档与其他发行版。

### 14.3 2026-10-10 finance.hlong.wang：省略端口范围的计划被判为执行无法确认

- **现象**：finance.hlong.wang（Ubuntu 26.04）运行 master `c397e92e` 的原生构建。请求不带端口范围的
  `incus.install.plan`（`{"interface":"incus_container","storage_size_gib":16}`，即
  `server-incus-host-action-e2e.py` 发送的形状）在 hostd 成功，anasd 却把作业记为 `interrupted`/
  `execution_containment_lost`；此后 `HostActionService.advance` 遇到这条记录就拒绝执行任何宿主动作，直到显式恢复。
- **根因**：与 §14.1 第 1 项相同。`5c75aa99`（M11c 端口绑定）让 `incusprovision.Request.normalized()` 填入默认范围
  30000–32767，而 `buildProvisionPlanValue` 仍把调用方的原始请求放进待确认参数，`ProjectActionEvent` 要求它与
  `inspect.Plan.Request` 相等，于是拒绝终态事件，执行器结清时再投影一次仍失败，记为 containment 丢失。修复随
  `efb3fa7c` 合入 master，在 `c397e92e` 之后，所以 finance 上的构建没有它；r16、r26、r27 测的是含修复的工作树快照。
  确认绑定没有放宽：参数摘要按写明范围的参数计算，hostd 执行时按同一份参数重算摘要并比对。
- **复核新发现（已修复）**：浏览器控制台的 `readIncusPlan`（`web/src/maintenance/incus-flow.ts`）按已知字段逐个重建
  apply 参数，丢掉 `port_range_first`/`port_range_last`；OpenAPI 的 `IncusHostRequest` 也没有这两个字段（且
  `additionalProperties: false`）。计划写明范围后，控制台页面的确认 apply 会因参数摘要不符被 anasd 拒绝（不产生宿主
  效果）。§14.1、§14.2 记作「控制台审批」的阶段实际是 CLI 经控制台 HTTPS API 原样送回计划参数，没有经过浏览器页面，
  所以没有发现。现在控制台校验并保留服务端返回的范围，OpenAPI 写明两个字段，契约测试比对 OpenAPI 与
  `incusprovision.Request` 的字段集合。
- **结果（按需求 ID，本机）**：
  - `INCUS-R-153`、`HOSTACT-R-014`：`TestProvisionPlanConfirmsTheNormalizedRequest` 对 install/configure/enroll/uninstall
    四个计划动作，从不带范围的请求生成计划值，经 `ProjectActionEvent` 投影，再按 anasd 确认路径
    （`CanonicalParameters` + `FrozenRequest`）重算摘要与 `parameters_digest` 一致，hostd 的 `DecodeApplyParameters`
    解出默认范围，去掉范围的参数摘要不同。通过；回退修复后在投影处失败。
  - `HOSTACT-R-010`（CLI 与 Web 用同一确认机制）：vitest `preserves the server's approved port range through approval`
    通过，旧控制台代码上失败；`TestOpenAPIHostActionRequestsAndResponsesMatchTypedHandlers` 通过，旧 OpenAPI 上失败。
  - `TestConfirmedIncusPlanSurvivesQueuePersistenceAndExecutorHandoff` 的夹具改用写明默认范围的规范化请求，经真实
    Store、确认签发与消费、执行器交接到 hostd 解码，通过。
- **实机结果（2026-10-11）**：master `d0cb28c3`（`0.0.0-native.20261011.1`）在 ln 一次性 VM（Ubuntu 26.04）上的宿主动作
  23 项审批门禁 23/23 通过，计划请求都不带端口范围，`incus.configure` 确认默认范围（`INCUS-R-153`）；同一归档已装到
  finance，详见[宿主通道计划](host-action-channel.md) §15。finance 的作业存储在 2026-10-10 20:13 已由另一会话换新，
  不再有被拦截的作业；2026-10-10 记录时推断那里的宿主队列仍被阻断，核实不成立。
- **finance 重试（2026-10-11）**：重置控制台存储并重新登记 owner 后，新构建上不带端口范围的 `incus.configure.plan`
  成功、确认参数写明默认范围；但宿主状态里旧构建留下 `configure.traefik-address-set` 的 failed intent（Incus 201
  缺陷），计划阻断为 `host_effect_recovery_required`，configure 与 uninstall 都不能继续，见宿主通道计划 §15。
- **finance 重装（2026-10-11）**：操作者选择拆除后重装。手工删除受管产物并移走宿主状态后，新构建经计划、确认与执行
  完成 install → configure → enroll，请求都不带端口范围；configure 9 个回执全部 ok（含此前失败的
  `configure.traefik-address-set`），enroll `connection_ready`，记录的批准范围为 30000–32767（`INCUS-R-153` 实机通过）。
  重装中发现卸载留下的 `incus-base` 配置文件会被 install 当作外部 daemon（推断产品卸载后重装同样受阻），详见宿主通道
  计划 §15。
- **卸载后重装（2026-10-11 修复，`INCUS-R-048`）**：产品的 `incus.uninstall` 同样用 `dpkg --remove` 并清除包归属，
  已用单元测试证实同一宿主「安装 → 卸载 → 安装」第二次安装被判为外部 daemon。现在卸载把删掉的包记入
  `removed_packages`，重装时只剩配置文件、且在记录里的包仍算 ANAS 自己的，安装成功后重新记入归属；不在记录里的
  保留配置仍被拒绝。测试 `TestReinstallAfterUninstallOwnsRetainedPackageConfiguration`（三份配方各两轮，修复前第二轮
  被拒）与 `TestRetainedDaemonConfigurationOfUnknownOriginIsNotAdopted`。2026-10-11 在 finance 实机验证
  （`0.0.0-native.20261011.2`）：产品 `incus.uninstall` 12 个回执全部 ok，`incus-base`、`dnsmasq-base` 留在
  `config-files`，状态记录 `removed_packages` 为四个包；随后 install `installed`、configure `configured`、enroll
  `connection_ready`，四个包重新记为 ANAS 所有，`removed_packages` 清空，没有外部 daemon 标记。
- **未执行**：浏览器页面的 Incus 审批仍未实机操作（宿主通道 M3）。

## 15. M11/M11b/M11c：租约入站（2026-09-28 重排，2026-09-29 定稿）

需求见[Incus 要求](../requirements/incus-module.md) §7septies 与 `INCUS-R-130`—`R-164`（`R-130` 归 M10a、`R-159`
归 M10b）；设计过程见[入站简化草案](../reviews/2026-09-28-compute-ingress-simplification-draft.md)与
[proxy NAT 实机探测](../reviews/2026-09-29-incus-proxy-nat-wildcard-probe.md)。原逐发布许可方案（§8.6、宿主供给设计
§7.5—§7.14）停用，`INCUS-R-063` 废弃，e2e 记录中的相应行保留为历史。端口绑定依赖两项 Core 需求：宿主通道的边界内
同步动作（`HOSTACT-R-014`、`R-015`）与[运行问题记录](../requirements/runtime-issues.md)。

M11b 随 M10a 实施，先做实机验证，再写实现：

- [x] 默认入站改为拒绝后，实例主动出站的回包、DHCP 与 DNS 仍然正常（2026-09-30，[租约网络探测](../reviews/2026-09-30-incus-lease-network-probe.md)）
- [x] Traefik 容器能连到租约实例的 HTTP 发布端口：ACL 按 masquerade 之前的 Traefik 地址匹配；其他容器、其他端口、局域网与其他租约被拒
- [x] 7.0 LTS 的 nftables 网桥上，入站规则的 `source` 能引用 address set
- [x] 静态转发规则对两个方向生效后，默认拒绝仍挡住局域网、Docker 容器与其他租约的主动连入

M11b 实现：

- [x] compute Contract 新增 `network.ingress`（`none`、`published`）与 `publish.http`（原 `ingress` 段），随部署冻结；`none` 档拒绝发布声明（2026-10-03）
- [x] Provider 按档位与发布写 ACL 入站规则；用全部租约网段的地址清单排除其他租约；`inspect`、`ensure` 覆盖漂移（2026-10-03；2026-10-08 改为直接列出其他租约网段，见 §14）
- [x] 删除逐发布许可实现：`internal/computeingressruntime`、`internal/incusingresshost`、`internal/incusprovision` 的 `ingress_observation*` 与 `observer_configuration*`、`internal/computeingress` 的规划器、宿主动作 `incus.ingress.observe_http` 与 `incus.ingress.observer(.plan)`、OpenAPI 与 Web 的 `observer` 阶段、`internal/jobexecutor` 的入站排空与工作区围栏（保留领取前的授权复核）、`cmd/anasd` 的相应装配、`cmd/incus-network-prototype` 及其测试脚本与夹具（2026-09-30，同上记录）

M11 实现（等第一个声明 HTTP 发布的消费者）：

- [x] anasd 内的 HTTP 发布中介：只写 Traefik 动态目录下的专属子目录（2026-10-03）；以每 3 秒一次的全量重算代替文件事件与低频重算，激活后的下一次重算即生效
- [x] 请求改为 `{instance, address, port, label?}`，中介按 §7septies 校验（2026-10-03）
- [x] Core：部署激活时删除受影响租约的路由文件；去掉 `requireComputeIngressDisabled` 激活拦截（2026-10-03）
- [x] 共享客户端：请求带上承接实例的地址；停止、删除实例时撤销发布；janitor 清理孤立请求（2026-10-03）
- [x] 同步 compute Contract 与 `incus` Module 技术文档（中英文）（2026-10-03）

M11c 等第一个声明端口绑定的 Module 或用户主机实例时实施，先做实机验证：

- [x] Docker 式规则的语义：2026-09-29 在一次性 VM（Incus 7.0.1）上用手写的 `fib daddr type local` 规则确认，宿主各地址上的端口都转到实例，宿主外连与经宿主转发的流量不受影响；同轮确认 proxy NAT 通配监听会劫持这两类流量（[探测记录](../reviews/2026-09-29-incus-proxy-nat-wildcard-probe.md)）。这是规则原型，不是产品实现的验收
- [x] 规则链与端口表（手写原型）：从局域网、宿主本机与 Docker 容器访问，TCP 与 UDP 都转到槽位，局域网客户端的真实地址保留；回环地址不接管；同租约经宿主端口访问自己的槽位被挡住（2026-09-30，[租约网络探测](../reviews/2026-09-30-incus-lease-network-probe.md)）。产品实现仍待 M11c
- [x] 端口占位：TCP 的 `Accept=yes` 套接字单元可用；UDP 被报文触发的空服务会失效并释放端口，改为 `Accept=no` 加常驻持有进程，实测 300 个报文与连接后仍占住；占位后宿主进程与 Docker 发布同一端口都失败。开机时先占位、后恢复转发仍待产品实现验证
- [x] 与 Docker 的先后：有占位时，docker.io 26 与 Docker CE 29 无论是否开 userland proxy，发布同一端口都直接失败
- [x] 受限 project 内能为实例网卡写固定地址（每个 `--device` 一个键），MAC、IPv4 防冒用过滤保留；同地址的第二台实例启动被拒；租约证书也能关掉过滤，属于同租约信任范围
- [x] IPv6：有状态 DHCPv6 下 guest 拿到槽位的固定 IPv6，IPv6 的 TCP/UDP 绑定生效（docker.io 那一轮第一次超时，其后均通过；e2e 另行核验）

不采用 Incus network forward 的依据已由源码确认：7.0.1 `driver_bridge.go` 的 `getExternalSubnetInUse` 在循环里每次重建
列表，只检查遍历到的最后一个网络，7.5.1 与当前 main（2026-09-29）相同；维护者在论坛说明监听地址按网络占用是有意的
设计（[23426](https://discuss.linuxcontainers.org/t/23426)、[14597](https://discuss.linuxcontainers.org/t/14597)），检查
不完整由 [PR #2085](https://github.com/lxc/incus/pull/2085)（2025-06）引入，尚无 issue。

M11c 实现：

- [x] compute Contract 新增 `network.slots`（槽位 → 实例名）与 `publish.ports`（协议、宿主端口或 `auto`、槽位、guest 端口）（2026-10-03）
- [x] Provider：为槽位预留 DHCP 动态范围外的固定 IPv4，租约启用 IPv6 时另预留固定 IPv6，在 `ensure` 结果交回；ACL 放行到槽位的端口绑定（2026-10-03）
- [x] Core：`auto` 从操作者确认的范围分配并记入部署状态；与 Traefik、Module、其他租约、宿主监听和 Docker 发布端口的冲突检查；显式端口冲突时 apply 失败并记录运行问题（2026-10-03）
- [x] hostd：新增端口表同步动作 `incus.ports.sync`（五问见[宿主通道计划](host-action-channel.md) §13）；`incus.configure` 确认可用端口范围并安装固定规则链；systemd 端口占位（`Accept=no` 加常驻持有服务）；开机先占位、后恢复（2026-10-03）
- [x] anasd：定期与 Docker 事件触发的绑定检查，写入运行问题（2026-10-03）
- [x] 共享客户端：创建槽位对应名称的实例时写入槽位地址，其余网卡设置与 profile 一致（2026-10-03）
- [x] 同步 compute Contract、`incus` Module 技术文档与使用指南（中英文）（2026-10-03）

## 16. 2026-10-30 代码与本机回归复核

基线为 `master a9242c2acef71e14a1a3097c3fb59bf5fc1a9d59` 加当前工作树，Go 1.26.6 / darwin arm64。
审阅见[联合评审](../reviews/2026-10-30-forgejo-incus-release-readiness.md)。本轮没有改产品代码、运行真实宿主验收或发布制品。
§1 的历史通过基线保留；136/141 的文档统计中余下五项为 M8 预留，不作为本轮新增阻塞。

| 需求或范围 | 本轮结果 | 验收边界 |
| --- | --- | --- |
| R-001、§8.1 静态/单元 | 两档声明及 `developing` 状态存在；Provider、Hook、共享客户端、镜像/网络/宿主动作相关包回归通过 | 当前全仓门禁仍有其他模块阻塞，不能整体判为发布通过 |
| R-007/R-008/R-029—R-034、M6 | 核对 2026-09-26 amd64 容器/VM 生命周期等历史记录，本轮没有重跑 | 不以本机 mock 或交叉编译覆盖真实宿主、ARM64/ZFS/NAS 基准 |
| R-118、R-152 | 当前同步仍合并运行中同名作业；§14.2 所记“读取旧状态后新触发被并入”的竞争未见补跑机制 | 尚未实机复现；需要并发反例，不标为已证实产品故障或已通过 |
| M10a/M10b/M11/M11b/M11c | 核对 native.54 的 r26/r27 历史实机结果与当前代码/测试；本机相关回归通过 | 该实机基线覆盖 amd64 容器；VM/ARM64 的新网络发布矩阵未由本轮补齐 |
| R-019/R-055/R-066/R-067/R-072/R-085/R-110、M12 | 镜像校验、供给与配方相关单元通过；源码 `modules/incus/images/catalog.json` 仍为 `[]` | 本轮未烘焙或签收正式四目标 guest 镜像；构建脚本存在不等于交付已完成 |
| R-165—R-172、M15 | Provider/客户端卷相关单元通过；保留 §8.10 的容器实机证据 | 本轮未运行 VM 卷、ARM64、ZFS 或消费者业务接入 |

实际执行结果：

| 命令/范围 | 结果 |
| --- | --- |
| `go test -count=1 -json ./modules/forgejo/... ./modules/incus/... ./internal/computeclient/... ./internal/computeimage/... ./internal/computeingress/... ./internal/computenet/... ./internal/incushost/... ./internal/incusprovision/... ./internal/hostaction/...` | 12 包最终通过。首次默认 Go cache 路径不可写，改用 `/tmp/anas-review-go-cache`；初次命令误写不存在的 `internal/guestimage`，已改正。Provider IPv6 回环监听被沙箱拒绝，在允许本地临时监听后单包重跑通过 |
| `go test -count=1 -json ./modules/incus/provisioner ./internal/runner ./internal/jobexecutor ./internal/api/httpapi ./cmd/anasd` | Provider、jobexecutor、httpapi、anasd 四包通过；Runner 三个顶层测试失败，见下文。两轮去重共 16 包，15 包最终通过 |
| 上述第一组 12 包 `go vet` | 通过 |
| Forgejo Python 测试脚本 | 44 项通过 |
| Incus Python 测试脚本 | 113 项；首次 112 通过、1 项因沙箱禁止回环监听出错；解除该限制后 `test_incus_vm_cleanup.py` 的 8 项全部通过，覆盖唯一失败项 |
| `npm run test:incus-browser-guards` | 4 项通过，仅为浏览器驱动保护逻辑测试 |
| `npm --prefix web test -- src/maintenance/incus-flow.test.ts src/maintenance/incus-prune-flow.test.ts` | 21 项通过，仅为控制台流程单元测试 |
| Linux amd64/arm64，`CGO_ENABLED=0 go build`：Forgejo/Incus 模块、`cmd/anas`、`cmd/anasd`、`cmd/anas-helper` | 两种架构均通过；没有运行目标 ELF、构建镜像或验签 |
| `go run ./cmd/gen-module-docs --check`；文档状态、需求状态和计划状态检查 | 通过 |
| `npm run docs:check-requirements` | 需求归属检查通过；邮件 `intake_trace_counterexample_live_test.go` 声明 `MAILMOD-T-007` 但未在 catalog 登记，后续测试目录检查失败 |
| `go run ./cmd/check-shared-build` | 失败：`modules/mail/service/Dockerfile` 的传递依赖 `internal/application` 缺少构建输入 |
| `go run ./cmd/check-upgrade-tests` | 失败：LLNG catalog 为 `2.23.2-r13`、manifest 为 `2.23.4-r13`；已登记的邮件模块缺少升级条目 |

收尾再次检查：邮件反例漏登记已消失，但 `docs:check-requirements` 仍因 `MAILMOD-T-007` 的
`implementation_digest`、`MAILMOD-T-015` 的 `requirement_digest` 过期失败；需求归属仍通过。
共享构建和升级目录仍为表中错误。末次输出另存 `/tmp/anas-forgejo-incus-review-docs-final.log`、
`/tmp/anas-review-shared-build-final.log`、`/tmp/anas-review-upgrade-final.log`，不覆盖初次检查的证据归档。

Runner 三个顶层失败是 `TestCLIApplyRetriesFailedFrozenMaintenanceCandidateAfterHookFailure`、
`TestCLIApplyCannotReaddHistoricalPostgresOverRetainedData`、`TestCLIApplyAllowsFirstPostgresWithNoPriorPostgresRecords`；
均报 `managed temporary storage requires a local Linux filesystem`。这证明本机共享 Core 回归没有全绿，
尚不能据此判断 Linux 产品路径失败。该组还有 8 个跳过项，涉及真实邮件宿主、Btrfs、Docker 和测试辅助入口；
Linux build-tag 测试在 macOS 不进入执行。必须在 Linux 补验，不能把交叉编译作为替代。

本轮未执行全仓 `go test ./...`、完整 CI、VitePress 构建、Docker 渲染/镜像构建或真实 Incus/浏览器业务。
证据路径与完整摘要统一记在 [Forgejo 计划 §13](../../modules/forgejo/dev-docs/plans/archived/forgejo-module.md#13-2026-10-30-代码与本机回归复核)，
包含相关源码清单和两组 Go JSON 输出；只是本机临时证据，不是共享持久验收库。

结论：保持 `developing`。下一步先处理候选版本门禁与同步竞争验证，再按既有要求补完整发布范围内的宿主、
guest 镜像和消费者业务验收；不因本轮代码复核改动历史实机通过结论，也不静默缩小发布范围。

## 17. 2026-10-30：同步触发丢失修复

状态：局部修复验证，不提升 Module 发布状态，不重置历史已通过基线。

`INCUS-R-118/R-119/R-152/R-158/R-160/R-161`：已复现运行中的 sync 读过旧值之后，新触发被
`ActionCoalesce` 合并而丢失。两类同步改用已有 `ActionQueue`，后续执行重新读取状态；事件入口仍去抖。
`TestSyncTriggeredAfterOldReadRunsAgain` 先在旧实现两种 action 下失败，修复后本地通过。
端口 watcher 只在成功入队后提交已见激活身份；失败保留 pending，后续 poll 重试。
Traefik 入队失败沿用已有 backoff 重试，即使没有新 Docker 事件也不丢弃触发。
`TestSyncAdmissionFailureIsRetriedWithoutAnotherEvent` 与既有 port/Traefik 测试通过。

服务器以普通用户运行 Linux jobexecutor；首次发现回归测试在 job 成功提交与 observed 更新之间存在
测试断言竞态，已把模拟副作用放在成功提交之前，并重新冻结 ELF 复跑。此失败不视为产品修复通过，
最终 Linux jobexecutor 全包通过，两个同步 action 的“旧读之后再触发”均通过；三个此前受 macOS
文件系统限制的 Runner 顶层测试在 Linux 通过，anasd 的同步入口/无新事件重试测试通过。
另外发现 Unix 取消测试在内核回收后代前立即断言进程组消失的竞态：加入 2 秒上限的轮询，仍要求
`ESRCH`；Linux processgroup 连跑 20 次通过，本地 processgroup/jobexecutor 也通过。没有修改生产取消语义。
证据为 `/tmp/anas-finance-linux-regressions-final.log`、`/tmp/anas-finance-linux-regressions.log`、
`/tmp/anas-anasd-finance-sync.log`；其中初始失败保留，不用重跑覆盖。源码/归档摘要见 Forgejo §14。
未操作 finance 现有 Incus daemon、project 或生产 Docker。

完整 VM/ARM64、资源回收与剩余网络/磁盘发布矩阵仍按原计划逐项验收；本轮同步单元不能替代实机矩阵。

### 17.1 2026-10-30：新增 ARM64 原生单元验证

用户提供 `root@dghome.hlong.wang:2200`，实际为 QWRT/OpenWrt 25.12.2、aarch64、
Linux 5.4.213，约 2GB 内存，没有 Docker/Btrfs 工具。只在专用临时目录执行静态测试 ELF，
没有安装服务或修改路由/内核。Incus Provider 328 个 PASS、computeclient 157 个 PASS、
10 个受环境开关约束的 native 场景跳过；这些数字包含子用例，不代表需求通过率。
Hook 首次 5 个自动 bundle 用例失败，原因是 `/tmp` 祖先公开可写，符合安全拒绝；使用
root 私有 TMPDIR 原样重跑全包通过，没有放宽 ownership/ancestor 校验。原始失败与重跑
日志收集在本机 `/tmp/anas-fj-iam-arm-tests/`；ARM 临时目录在持久归档摘要核验后已删除，私有 TMPDIR 已移除。
这不覆盖 ARM64 实际 Docker/Incus/guest、VM 或持久卷/网络矩阵，不改变发布未就绪结论。

ARM64 Hook 可信 TMPDIR 重跑为 45 个 PASS（含子用例），0 FAIL。六包共 690 个 PASS、
13 个 native 场景跳过，边界保持如上。完整证据持久化到 finance 既有私有目录的
`anas-forgejo-incus-arm64-native-20261030.tar.gz`，SHA-256
`3462f68ea72a9488034a5cf0967f58b9072a826589ca114fca35ad89dcd10d20`，本地/远端一致。

## 18. 2026-10-30：amd64 原生初始化补验与修复

状态：执行中，不替代 §8 的 guest/VM、配额、网络和持久卷发布矩阵。

在 finance 的私有 mount/net/PID namespace、独立 Incus 7.0.1 daemon 上重跑
`test-incus-daemon-native.sh`，存储生命周期和 Provider 的 dir 拒绝、错误 pin、缺失池及只读 inspect
均通过，但共享客户端真实重启失败。固定文件元数据证明证书/key/pin 内容均未变化，仅 CLI 配置被改写。
上游固定源码的 [working address 保存路径](https://github.com/lxc/incus/blob/v7.0.1/cmd/incus/usage/utils.go)
会在首次成功连接后写 `last_working_address`。共享客户端预填租约唯一 endpoint（去掉末尾 `/`），
保留严格不可覆盖校验；正常地址/末尾斜杠反例先红后绿。

第一次修复后真实重启/并发通过，下一检查暴露“无权项目列表被过滤为空”不能作为准入证明。
初始化改为先读取 `/1.0/projects/<精确 sandbox>` 并确认名称，再读实例列表。
拒绝请求、空文档和错误名称三种反例先红后绿。此结果不是跨 project 数据泄露证明；
补的是客户端就绪判断（关联 R-006/R-007/R-008），不将空列表成功解读为有权访问。

最终两轮实际运行分别使用系统 CLI 7.0.1、正式 Dockerfile 镜像内 CLI 7.3；
重启、八路并发初始化、错误项目、TLS pin 和撤证均通过，且测试项目/证书盘点恢复原状，
daemon 正常退出。没有运行 guest，也不据此结算 R-030—R-034 的完整生命周期/配额/时延。
原始失败、固定文件权限/匹配布尔值、修复后的原生 JSONL 全部保留；不保存私钥正文到诊断输出。

共享客户端/controller 全包、vet、race 通过。正式 controller 镜像、ELF 与源码摘要及全仓门禁
统一记录在 [Forgejo §17](../../modules/forgejo/dev-docs/plans/archived/forgejo-module.md)，收尾归档前仍以
本机 `/tmp/anas-amd64-*.log` 和 finance `/home/whl/anas-amd64-gates-20261030/` 为工作证据目录。


本轮安全补充：仓库最低 Go 更新为 1.26.10，HTTP/SSH 依赖修复，实际安全重建的
controller/CLI 二进制扫描均无可达漏洞；真实 CLI 7.3 初始化边界再次通过。
Linux 全量 Go 最终 exit 0（198.51 秒）；冷缓存 ARM64 交叉编译原超时及 57.96 秒
原样重跑均保留，未修改 120 秒限制。宿主原生 host-action、共享构建与升级目录均通过。

更完整的 amd64 矩阵已启动独立 Debian 13 QEMU VM，使用官方镜像与逐项校验的输入，
在 VM 内安装官方 Zabbly Incus 7.0.2 LTS（安装 exit 0），随后执行 container/volumes/VM/network。
物理宿主仅使用私有解压的 Ubuntu QEMU 10.2.1、用户态 NAT、回环 SSH 与普通用户/KVM 组；
不替换宿主 QEMU 或挂业务 Docker。前三轮依赖适配失败均未进入验收，保留原 cleanup 失败，
另核对进程与监听不存在后逐项清理旧 socket、磁盘和 SSH 身份并保存补充清理记录。
第四轮 container 23 项、持久卷 12 项检查通过；VM 镜像启动后 agent 在 300 秒内未就绪，network 未执行。正常关机、资源清理及宿主基线比对通过。不能据此将 R-030—R-034、R-044 或完整持久卷矩阵标为完成。


### 18.1 amd64 实机补验结算与 ln 接续

finance 第五轮独立执行 network 通过（7 项检查，含 IPv4/IPv6 NAT、禁用 IPv6、伪造源地址拒绝及正向对照），测试资源盘点为空。随后 container 23 项和 volumes 12 项再次通过。VM 阶段物理宿主严重换页：约 3.3 GiB RAM，swap 使用约 5.3 GiB，PSI full avg10 61.05；已核对 QMP 身份后正常关机。VM 检查中断，不计通过，也未证实为产品缺陷。原始失败保留。

第五轮宿主基线不一致：一个 portal 容器 ID/启动时间、nft 摘要和 IPv6 路由变化；Docker daemon PID/config、网络/卷清单及命名 netns 未变。未确定变更来源，没有回退其他工作或豁免此失败。第四轮基线全项一致的结果独立保留。

原始证据位于 finance `/home/whl/anas-amd64-gates-20261030/vm-lab/`；第四轮 `reports/lifecycle-evidence.tgz` SHA-256 `2a0f474559ff42c103a03f9c70bc52a92db8172a062264ffe1e8388e525d78aa`。第五轮完整 guest 报告仍在私有 qcow2，未生成完整便携归档；外层 network 日志及退出码保留，不将本机忽略目录称为共享归档。

finance 本轮专用 Docker/containerd、netns、veth、兼容 socket、空目录别名及精确测试 CIDR 的 RETURN 规则均已清理，`closing-cleanup-final.json` 为通过；生产 Docker/Incus 仍活动，PID 未变。私有源码、缓存、诊断磁盘仍保留，没有宣称目录全部删除。测试 owner 新增真实可用 RAM 准入，预留 512 MiB，不把 swap 当 RAM；finance 的 3584 MiB 请求已在启动前被拒绝，7 项回归通过。

用户提供 `whl@ln.hlong.wang:2200`，并明确不得修改服务器 Docker 容器。实测为 Ubuntu 22.04 amd64、约 7.8 GiB 总 RAM、约 3 GiB 可用、KVM 可用、ext4 及约 38 GiB 空闲。仅准备私有 QEMU 工作目录；宿主 Docker 仅允许只读盘点。测试包 13 文件、13,993,475 bytes，SHA-256 `38becc0f5db3a84a8ca1f7b5bb793d61021b269af480441290de13786629e3a0`，已完整核验；初次不完整传输未解压执行。外层 VM 拟用 2 CPU/2304 MiB，guest 配额、时限不变。当前下载固定摘要的公开 OS 镜像，尚未结算 ln 验收。

下一步：在 ln 补验 VM 和可承受的 Actions 场景，保存持久证据并逐 ID 结算；完整 Actions、正式签名镜像、VM/网络/存储剩余矩阵和真实 ARM64 Linux 仍未完成，不具备发布条件。


finance 本轮执行证据检查点已持久保存为 `/home/whl/anas-evidence/forgejo-incus-20261030/amd64-finance-gates-checkpoint-20261030.tar.gz`，26,060,552 bytes、188 文件，SHA-256 `f9e221dfdf98a103ccb554fc8093ef5ebaa6c23207f5f98edb980432ace0b245`（0600/父目录0700）。包含冻结源码、修复增量、全仓及原生检查、owner 版本和外层报告；排除 runtime 凭据、私钥、VM 磁盘、缓存与 Git 历史。初次打包因 root-owned receipt 无读权限失败，不完整包独立保留；重打包成功。此为阶段检查点，ln 结果及后续本机收尾证据另行保存。


ln 第一轮安装 Incus 7.0.2 成功，container 日志输出 23 项原生检查通过（典型任务 wall 1902 ms），但随后宿主 memory PSI full avg10 达 67.28；QMP 身份核验后正常关机，阶段 SSH exit255，owner exit1，不能结算整轮通过。宿主 Docker 容器/daemon/unit/config/网络/卷清单全部前后一致，未对其写操作；nft、IPv4/IPv6 路由及 named netns 有差异，来源未定，host baseline 失败保留。关机后 memory full avg10 降至 0.20，可用 RAM 约4 GiB。第二轮使用全新磁盘/SSH身份/端口22141，外层1536 MiB，guest资源和时限不变，继续尝试；不得将外层缩小解释为降低产品验收门槛。


### 18.2 ln 第二轮：amd64 四阶段验收通过

本轮 `r2-ln-current` 使用全新 Debian 13 外层 VM（2 vCPU/1536 MiB）、Zabbly Incus 7.0.2、真实 Btrfs 与嵌套 KVM。Go1.26.10 的 Provider/computeclient ELF 与 §18.1 的固定输入一致。四阶段退出码全部0：container 23 项、volumes 12 项、VM 21 项、network 7 项。正常关机，owner exit0；临时磁盘/seed/SSH身份已删除，所有10项宿主基线一致，包括 Docker containers/services/config/unit/networks/volumes、nft、双栈路由与 named netns。整个 ln 过程无宿主 Docker 写操作。第一轮失败另留，未覆盖或豁免。

| 需求 | 本轮结果及边界 |
| --- | --- |
| R-007/R-008、R-029—R-032 | 双档真实 lease 初始化、同名双项目隔离、daemon 配额/设备围栏、运行中管理证书轮换通过 |
| R-033 | 双档 exec 取消/实例回收检查通过；完整 Actions controller crash/state 丢失矩阵仍不能由此替代 |
| R-034 | 同一环境启动及典型作业基线已记录：container ready 1396ms、exec91ms、reclaim1027ms、wall2514ms；VM ready96090ms、exec523ms、reclaim1482ms、wall98096ms。首次两租约 VM ready128983/92533ms。物理宿主有换页和嵌套虚拟化影响，不代表目标 NAS 裸机性能。R-034 要求记录基线，没有75秒上限；对话中“30/75”曾误读为秒数，已明确纠正，没有改动要求或测试 |
| R-044、R-112相关源地址围栏 | container 双栈 NAT、关闭IPv6、伪造源拒绝和正向对照通过；不声称覆盖所有 VM/网络授权状态矩阵 |
| R-166/R-169—R-171 | container卷12项通过（容量/跨池/宿主路径/快照导出围栏、实例删除后数据、撤销重入、卸载盘点）；完整 controller restart 和宿主卸载的剩余场景仍按原矩阵验收 |
| R-085 | 共享客户端拒绝非白名单镜像；lease证书可直接导入/创建非白名单镜像的已知边界再次实测，不声称daemon逐摘要强制 |

持久证据在 ln `/home/whl/anas-evidence/forgejo-incus-20261030/`：

- `ln-amd64-lifecycle-r2-20261030.tgz`：3,298,085 bytes，SHA-256 `8cd29e384332494b265178f8445bfae519b7fdc7d910dab365657efd517412c8`，四阶段完整原始报告。
- `ln-amd64-owner-rounds-20261030.tar.gz`：108,032 bytes、44文件，SHA-256 `a0c03b278fd55fe8e52eb5b9aea1d70d8d3b24e651c84b4c28d8cd88e22f863d`，两轮外层日志/基线、输入摘要及owner源码版本。排除 runtime凭据、SSH私钥和VM磁盘；第一轮诊断磁盘仍在原私有目录，不宣称全部删除。
- 当前执行owner SHA-256 `8e251ee0b52eafbcfa8df4623ae76913bcb2b6f52fd6d00a0dcd46401712b744`；security源码增量 SHA-256 `4defccf3697eb999c1912e5eab4fd7874a46e9b9ccefe8c6d64322b6eb772eb5`。完整四个ELF摘要、原源码/范围增量基线及宿主全项比对另存同名JSON。

这次补齐当前 amd64 双档核心生命周期、容器持久卷与双栈出网，不等于完整 Incus/Forgejo Actions 发布矩阵通过。正式 runner 镜像、Actions 当前版本夹具/完整作业矩阵、其他未完成网络/存储场景及 ARM64 仍须逐项完成。


2026-10-30 最新范围确认：用户明确“目前没有arm的测试暂缓，如果x86过了，就算过了”。本轮以amd64/x86_64结算，ARM64不再阻止本轮完成；此前ARM64阻塞叙述保留为历史，适用性由此更新。ARM64未实测、后续单独验收，不据此宣称ARM已通过。其他x86门槛没有豁免，当前Actions镜像/工作流/资源等仍按实际结果推进。


2026-10-31 Actions消费侧接续：当前配方新烘焙的Runner实验镜像build/export/reuse通过，fingerprint `f7983f293abd5fe67cc5ca71120a1d0ad397d855d6b5fd24b55e813591419564`，10项原生镜像检查通过（包含真实rootless OCI限额与AppArmor资产）。后续17.0.1/PG工作流仍等待失败，idle未执行，不能据镜像检查替代执行面通过。新隔离轮次 `/data/anas-amd64-gates-20261030-ln/reuse-lab/r1-reuse-current` 正在重跑；修改仅明确合成Forgejo宿主地址访问，并增加真实waiting TTL/idle观察，生产Module默认网络策略不变。源摘要、历史失败、共享证据归档及后续结算集中见Forgejo配对计划§17.2，避免复制原始日志。Incus§18.2四组原生成功基线保持；ARM64按用户确认延期。

2026-10-31 消费侧最新结算：Forgejo§17.3记录当前配方amd64容器Runner的10项镜像门禁、五种真实17.0.1/PG工作流、真实600秒waiting TTL及1800秒idle均通过，外层正常关机、测试身份/磁盘删除与10项宿主基线全部通过。共享证据归档SHA256 `28cec78f3519319580e6c51ded374cab42924b292c566a77ecdfce8184363291`，位置见Forgejo配对计划。该结果不替代完整Core业务开关/生产默认网络、org容器构建或VM Runner，ARM64按用户确认延期。

2026-10-31 Forgejo后续真实构建暴露job侧引擎socket路径错误，配方修复并重新烘焙，当前amd64容器Runner镜像FP `3e03737b6bb78b96b82b7a5036919a23a5ca26620a09b504451144933db6e940`；五场景及repo/org实际无Secret构建/回收功能通过，正确org端点独立复核通过。严格宿主基线因既有ln-mesh-v2fly重启循环仍失败，未修改宿主Docker、不自动豁免。最新共享归档、基线、待确认Core方案和VM硬件限制集中见Forgejo§17.4—§17.6；不据容器档结果提前完成完整Core/VM Runner。

2026-11-01 完整Core消费侧发现并修复Samba BIND的IPv6全接口监听与Incus dnsmasq冲突：完整Samba健康后IPv6桥红测失败，限定到已声明服务地址及回环后绿测通过；IPv4/IPv6/两种回环的真实BIND解析检查通过，r16实际Module租约桥Created。未关闭IPv6、未增加测试网络放行，宿主Docker只读。产品修复及完整Core后续结算、实验镜像与源覆盖摘要集中见Forgejo配对计划§17.9；不能据网络修复提前宣称Core或VM Runner全部通过。

2026-11-01 消费侧完整Core结算：Forgejo配对计划§17.12的R-052通过，实际标准主机install/configure/enroll、默认网络真实workflow及回收、运行中单开关关闭和账号撤销、重新启用、普通CLI停止全部通过。r23业务exit0、QEMU正常退出0、当前测试磁盘/身份回收、10项物理宿主基线全等；宿主Docker无写操作，现有容器未停止。Samba监听修复使用固定实验候选，尚未正式发布；源制品及共享证据集中在Forgejo计划。此结果不替代仍待完成的amd64 VM Runner档，ARM64延期范围不变。


2026-11-01 Forgejo消费侧amd64 VM Runner最终验收通过：配对计划§17.14的r13四阶段image/onejob/repo构建/org构建全部exit0；真实Secure Boot VM固定4096MiB，正常/失败/SIGTERM取消/SIGKILL恢复、未授权waiting无Runner及两种scope无Secret构建均完成实例/磁盘/registration回收。外层QEMU正常关闭、测试盘/身份删除，10项物理宿主基线全部相同；现有宿主容器未停止或修改。修复VM配方包集架构过滤及EFI安装缺陷；制品、源码、失败历史及持久证据集中见Forgejo§17.13—17.14。ARM64延期，不将实验候选混称正式签名发布。


2026-11-01正式Runner字节签收：Forgejo§17.15记录ln持久待发布包，两档原不可变修订及指纹不变，使用正式Record/重复登记/Bundle与真实amd64 Module打包验证。两个包payload、命名Freeze/全字节校验、缺件/篡改/错误架构/历史key替换反例及真实预编译Hook全部通过。源码catalog仍为空；完整images仅在独立打包副本，不向Git加入大镜像文件、不虚构加密签名或公开发布。技术文档中旧“导入/恢复未实现”表述已按当前verifyImages调用链纠正。伴随Samba正式全量构建与Core接续仍执行中，宿主Docker继续只读。

2026-11-02待发布收尾：Forgejo§17.16的全量Samba原Dockerfile构建及实际同image ID健康观察、完整Core r5全部通过；Core0、QEMU正常退出0、当前测试盘/身份回收、10项每轮宿主严格对照全等。两档Runner原字节及Module待发布包均保存在ln持久目录，未执行公开分发。额外跨日对照routes6因既有网桥两条临时动态地址的内核本地路由增加而失败，原比较未过滤，容器/Docker/网络/卷跨日一致；具体分类及每轮证据集中在Forgejo配对计划，未操作宿主Docker。M8五项长驻实例预留不属于本轮Runner范围，保持未开始；ARM64仍延期。

### 18.3 2026-12-06 nans 当前源码发布复验：Incus 7.0.2 镜像计入配额，加镜像余量后通过

目的：在当前源码上重跑核心验收（两档实例、多消费者隔离、Secret 注入、Runner），作为晋升 `release` 的依据。
范围按 2026-12-06 用户确认：只验 amd64，M8（R-039—R-042、R-046）拆到后续计划。

环境：nans.lan 一次性外层 Debian 13 VM（2 vCPU/1536 MiB，嵌套 KVM），Zabbly Incus 7.0.2 构建 202611302340；
外层基础镜像 Debian 13 genericcloud SHA-256 `9f9426098bc304df13ad8e5009529264f99f2ea5a3c9f0fda9759f74d25ee5a0`（SHA512 已核对）；
LXC 镜像 images.linuxcontainers.org debian/trixie/amd64/default 20261205_05:24（`incus.tar.xz` `cf1721c5ca0e5df896773792827b93020a0a85cc214a4373eb46d4b0f7842cb1`）。
源码为基线提交 `732991a6` 加当前工作树，源码包 SHA-256 `e8aac2a018f275d1400adadb31e6262bb8c1449e4825207af688791b4027d8e5`。

owner 脚本 `test-env/scripts/server-incus-lifecycle-lab.py` 为在共享测试机上运行做了两处修改，单元测试通过：
QEMU 进程的组改为读取宿主 `kvm` 组 ID（nans 为 992，不再写死）；“同时只跑一个实验 VM”的检查只匹配本实验的 VM 名，不再把同机其他会话的 QEMU 当成冲突。

| 轮次 | 结果 |
| --- | --- |
| r1 完整四阶段 | container 阶段失败：创建用满根盘配额的实例时 daemon 返回 `Reached maximum aggregate value 4GiB for limits.disk`；后续阶段未执行。外层正常关机，10 项宿主基线全等 |
| r2 保留现场探查 | 手工复现：project `limits.disk=4GiB` 并导入镜像（占用约 93 MB）后，4GiB 根盘被拒、3GiB 根盘可建 |
| r3 network 阶段单跑 | 同一原因失败 |

根因：Incus 7.0 LTS 的安全回补 `ea088a23a9`（“incusd/project: Count stored images against limits.disk”，GHSA-9pvj-5r2h-r873，2026-11-27）
已进入 Zabbly 7.0.2 构建 202611302340。Provider 打开了 `features.images=true`，镜像存在租约 project 内；而
`modules/incus/provisioner/ops.go` 的 `projectDiskLimit` 只算 `max_instances × disk_gib`（VM 另加 500MiB 状态卷）加卷容量，
没有镜像余量。10-30 的 ln 通过基线用的是此回补之前的 7.0.2 构建。

结论（修复前，已由本节后文复验取代）：R-029—R-034、R-044、R-166 在当前 Zabbly LTS 上**未通过**；VM 与 volumes 阶段未执行。§18.2 的历史通过基线保留，
但不能代表当前源码与当前上游版本。修复方式会改变租约配额的含义，需产品决定，例如：

1. 在 `limits.disk` 里给镜像留额度（如白名单 guest 镜像大小之和），消费者可见配额随之变大；
2. 关闭租约 project 的 `features.images`，镜像放在 default project 并只授权使用，需要重新核对证书范围和 R-085 边界；
3. 固定在回补之前的 Incus 版本——安全回补不宜回退，不建议。

决定后修改 Provider 与单元测试，再在 nans 上重跑四阶段与 Runner 消费侧。

证据：nans `/srv/anas-e2e-rel1206-evidence/20261206-incus-pg-s3-rel1206.tar.gz`（909,875 bytes，SHA-256
`cefd849f8a8dc01f5ccaf09817e18de2677724af39aa0945d6d50fc755e0318a`）的 `incus/` 目录：r1/r2/r3 报告与外层日志、所用 owner 脚本、
LXC 校验文件和 `source.json`；不含密钥或 VM 磁盘。实验 VM、磁盘、身份与网络已清理。


2026-12-06 用户决定（看过另一做法的成本后重新选择）：采用方案 1，镜像仍存各租约 project，Provider 在 `projectDiskLimit`
的 `limits.disk` 上加白名单镜像大小之和作为余量。实现：`ensure` 导入前按已存在镜像 `size` 与镜像供给中缺失镜像的制品分片
大小预算，导入、校验后按 daemon 报告的 `size` 收敛；`inspect` 用同一组大小核对 `quotaEnforced`/project 围栏。消费者看到的
`limits.disk` 因而包含镜像余量，单实例上限仍为 `disk_gib`。单元测试见 `modules/incus/provisioner/images_test.go`
（`TestProjectDiskLimitCarriesImageAllowance` 等三项），需求见 incus 需求 §3 第 6 条，技术说明见 `modules/incus/docs/technical.md`。

修复后复验（同一 nans 宿主、同一 Zabbly 7.0.2 构建 202611302340、同一 Debian 13 外层基础镜像与 LXC 20261205_05:24 镜像）：
源码为基线提交 `8874ce70` 加当前工作树（含方案 1）；Provider `d69746592188e50c01e59a0f23925dfcf1e149d43b7378cae25c5c4e05533c2e`，
`computeclient.test` `ad0dd60a…`，输入摘要见证据包 `incus/manifest.json`。外层 VM 3 vCPU/3584 MiB。

| 轮次 | 结果 |
| --- | --- |
| r1 | 测试环境问题：owner 脚本以 root 运行，实验目录归 root，QEMU（uid 1000）无法建 QMP socket，启动即退出；未执行断言 |
| r2 完整四阶段 | **通过**：container 23 项、volumes 12 项、vm 21 项、network 7 项检查全部通过；各阶段退出码 0，外层正常关机，10 项宿主基线全等，实验 VM 文件已删除 |

按需求编号：

| 需求 | 结果 |
| --- | --- |
| R-029—R-032 | 通过：两档 `ensure`/重复 `ensure`/`inspect` 就绪（含镜像余量后的配额核对）、同名双项目隔离、daemon 配额与设备围栏、运行中管理证书轮换。用满 4 GiB 根盘的实例在导入白名单镜像后可建：container 写入 4,291,690,496 字节（上限 4,294,967,296） |
| R-033 | 通过：两档 exec 取消与实例回收 |
| R-034 | 通过，记录基线：container ready 537ms、exec 74ms、reclaim 935ms、wall 1546ms；VM ready 23470ms、exec 154ms、reclaim 764ms、wall 24389ms；首次两租约 VM ready 28345/24594ms（nans 嵌套 KVM，不代表目标 NAS） |
| R-044 | 通过：IPv6 租约双栈 masquerade、关闭 IPv6 租约只走 IPv4、伪造源被丢弃、正向对照 |
| R-166 | 通过：container 档卷 12 项（容量、跨池、宿主路径、快照导出围栏等） |
| VM 档 | 通过：vm 阶段 21 项，含真实 VM 实例生命周期与隔离 |

证据：nans `/srv/anas-e2e-rel1206-evidence/20261206-incus-allowance-pg-sql.tar.gz`（3,369,773 bytes，SHA-256
`def63929799dbfedd85a47dd3f0209cdce4f42ae42e1e1adb79090ccf81c83aa`）的 `incus/`：r2 报告与日志（含 `lifecycle-evidence.tgz`，
外层归档 SHA-256 `5fd88a993742c69693e81b8985b2b14eec22e6ad2255faefd7620e0937d92d55`）、r1 失败报告、`source.json`、LXC 校验文件、
所用 owner 脚本；不含密钥与 VM 磁盘。实验根目录、临时安装的 xorriso 已清理；宿主 Incus 未被使用。

## 2026-12-06 晋升 release

M6 在当前上游（Zabbly Incus 7.0.2）上按用户 2026-12-06 选定的配额方案重验通过（见 §18.3），M8 按用户决定拆到后续计划，ARM64 按决定暂缓（发布清单只保留 amd64）。`modules/incus/module.yml` 改为 `status: release`、revision 5（含 `projectDiskLimit` 镜像余量改动）。实测镜像构建自同一源码但标签仍为 r4；发布批次的制品 ID 在发布记录中登记。

## 2026-12-17 mm2 ARM64 控制程序与 nans KVM 联合复验

`c947780b` 的正式 Dockerfile 在 mm2 构建 ARM64 镜像 `7.3.0-r5`（ID
`sha256:c5e4926959c88512ef4e5f9145e4f720cea52c26594b4b758db888409602c0a4`）。
从该镜像提取的 Provider 在 mm2 原生执行，SHA-256
`14e048775de5f0c8500621c5901aaee40d42984c8bb259163fa7545075c82af6`。
临时测试脚本在虚拟机中通过私有 Unix 套接字和 SSH 转交调用，Provider 通过回环隧道访问测试 Incus。
50 次调用包括预期拒绝。轮换夹具校验的是转发脚本，实际 ARM64 文件启动前和测试后另验摘要。
消费者测试和实例在 nans 的一次性 amd64 QEMU 虚拟机中，Debian 13、Incus 7.0.2、3 vCPU、3584 MiB。
未验证 ARM64 虚拟机宿主、ARM64 客体或完整 ARM64 Runner。

| 需求 | 本轮结果 |
| --- | --- |
| INCUS-R-029—INCUS-R-033 | 容器 23 项、VM 21 项通过，含双项目隔离、限制、证书轮换与取消回收 |
| INCUS-R-034 | 典型容器就绪 532 ms、执行 69 ms、回收 947 ms、总计 1549 ms。VM 分别为 25627、128、776、26532 ms，首次两租约就绪为 34903、24144 ms |
| INCUS-R-044 | 7 项网络检查通过，含双栈、仅 IPv4、伪造源与正向对照 |
| INCUS-R-166 | 12 项持久卷检查通过 |

四阶段退出码均为 0，虚拟机正常关机，临时磁盘与密钥删除，10 项宿主快照比对一致。
nans 证据 `/srv/anas-armtest17/arm17-evidence.tgz`，SHA-256
`f918abc9993dba2fffbbaa42cee2edd9c742ac8182d2104f9125ba78cb195fa3`。
其中 `lifecycle-evidence.tgz` 摘要 `efcf5b046dedb9d135c3e25e34abca688ed6ad7a93ebab9589867304062c513f`。
mm2 目录 `/home/ubuntu/anas-arm-1217.OtnMUxge/` 下的 `relay2.log` 摘要
`6dda0c95794c6108f99dd8b35156bafbb6c3cc9eba27706c85c9649cd2e11935`。
后续仍需对 ARM64 正式包及 Runner 组合补验。保留原 amd64 发布范围。
