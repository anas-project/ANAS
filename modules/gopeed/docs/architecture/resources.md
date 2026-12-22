---
doc_type: architecture
status: proposed
created: 2026-11-03
updated: 2026-11-07
---

# Gopeed 宿主资源限制接线

状态：原 private 布局下复用 anasd + Compose 与 hostd 的冻结动作、任务队列、管理员 API、写路径授权、子卷开通、启动放行及空间保护已有内部候选；隔离夹具结果见配套计划 §16，完整生产安装仍未验收。新通用 userdata 文件接入方向已确认，基础目录准备不强制依赖 hostd；跨 UID 的资源执行和 runtimeguard 尚待适配验证。2026-11-03 用户明确项目推荐 Btrfs、兼容其他文件系统，XFS 不在规划内，源码不保留 XFS 后端。

## 通用 userdata 与特权资源后端的边界

正式文件目标采用已确认的[通用 userdata 接入层](https://github.com/anas-project/ANAS/blob/master/docs/architecture/userdata-file-access.md)，Gopeed 的 [Home/Share 用途](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/docs/architecture/private-files.md)继续遵守 D1/D2/D3。平台统一协调 `ensure/inspect/revoke`，Samba FS Provider 解析稳定身份、实际 Winbind 凭据并准备授权用途，runtime 核验实际挂载/身份并停止或重建旧消费者。文件字节由引擎在 userdata 原生挂载中直接读写，`revoke` 保留内容；`file_access`/`local_posix` 是尚未实现的设计名。

基本目录、ownership 和基础 POSIX ACL 可由受限 rootful Samba FS 与通用一次性 root 目录任务完成。state/config/IPC 准备复用 `compose_run`，仅挂需要的窄路径；Samba FS 不取得全部 DATA_PATH，准备结果不能代替 runtime 对真实凭据与挂载的核验。用途按需创建，不把全 AD Home 预建作为默认。

hostd 是宿主网络整形/隔离、文件系统硬配额、guard 等能力的可选特权后端，不是基础文件接入的必需依赖。Gopeed 仍须按实际配置验证正数个人硬配额、共享网络限制及启动保护；某项能力没有可执法后端时拒绝对应启用或启动，不能因文件挂载成功而无上限运行。当前 hostd 写路径和 runtimeguard 只验证旧登记对象及统一工作区 UID，不能直接扩权为任意 Samba 用户/目录；新凭据模型与资源证明的结合仍待实现验收。下文全部历史候选与实测保持原范围。

`storage_quota_bytes` 仅约束已登记本人 `Home/<当前账号目录>/Downloads`，公共 `${SHARE_DIR_NAME}/Downloads` 的容量独立核算，不能套某个人的 qgroup。获准窄用途的基础权限准备不包括自动把 Samba Home/Downloads 转为子卷、迁移旧 private、递归修复既有业务 owner/ACL、开启全盘 quota 或修改挂载。现成目录缺少可核验硬限时拒绝正数配额；原 private 空目录开通动作不自动适用于 Samba Home。目录 owner、实际 UID/GID/附加组及分享级只读上限必须先满足，资源限制不能代替文件授权。接口和实施分工见通用[需求](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/userdata-file-access.md)与[计划](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/userdata-file-access.md)。

## 原 private 候选的存储与权限边界

限额、人数、预算由管理员配置，普通用户只读本人配置上限并管理本人任务。入口与引擎都不获得 Docker socket、宿主命令、任意 qgroup ID 或目录选择权限。复用现有服务身份、审计、workspace 锁、受管实例与平台文件归属；不新增常驻服务或用户归属表。

ln 的只读事实：Linux 5.15，根为 ext4、/data 为 Btrfs；`btrfs qgroup show --raw /data` 返回 quotas not enabled。没有启用 /data 的配额、rescan、修改挂载或现有容器。Btrfs 是推荐后端；其他文件系统继续按已有目录/权限/备份能力工作，不能因下载 Module 而强制换文件系统。

## Btrfs 硬配额候选

`internal/runtimequota` 使用授权目录描述符，核对 Btrfs、子卷根 inode、实际 subvolume ID 与非只读状态；不把普通目录的父子卷配额套给某个人。私有文件所有者仍由平台 anchor→storage_id 决定，subvolume ID 只是内核当前对象，恢复后不能把它当成人员身份。

正数限额约束本人下载子卷的 **0/subvolume_id qgroup 的 max_rfer**。用量取内核 referenced bytes，包含该子卷引用的共享 extent；不会用 exclusive bytes 作为额度，避免快照/reflink 后独占量下降而绕过上限。这是文件系统 qgroup 计费，不是任务声明大小或可独占物理空间的保证。预分配、稀疏、压缩、快照及元数据计费以固定内核的实际计数为准，发布前扩大矩阵核验。

- quota 未启用、正在 rescan、记账 inconsistent、未知模式、无权限或非独立私有子卷时拒绝正数配额；库不启用全盘 quota、不自动 rescan。
- 降低额度先在所有写入者停止后提交事务，读取新鲜计费值；低于 referenced usage 拒绝，不删除文件。
- 修改后提交并回读实际 limit；没有回读证明就不报告成功。0 使用内核 CLEAR_VALUE 清除此层上限，不设一个假的“大数无限”。
- 其他文件系统或普通目录在明确配额为 0 时不要求 Btrfs/qgroup；用量不可查询时标记 unknown，不假报为零。限速、人数、CPU/内存和空闲观测不依赖配额文件系统。
- shared min_free_bytes 是共享空间保护；现有 AvailableBytes 读取 unprivileged available blocks，不代表已实现阻止扩展写入，更不预留宿主其他应用的空间。

### 子卷与既有备份恢复

每用户正数配额需要平台受管的下载子卷。平台先准备普通授权目录，管理员 quota.apply 现可将空目录开通为受管子卷；非空目录不自动迁移；不能私自搬迁已有文件。首次开通与恢复必须保持停止，完成平台归属、子卷结构、qgroup 状态与有效限制核验后再放行。

已核对既有 snapshot/backup：父 Btrfs 快照不递归捕获嵌套子卷；当前 userdata 父快照路径不能直接视为已覆盖每用户下载子卷。copy 传输本身遍历子卷，但当前 copy 模式在可快照环境也可能先以父快照为源。因此不能只把模式名改成 copy 就声称完成，也不能只保存数据文件而忽略恢复后的子卷/额度重建。

正式开通前须与现有备份执行链协调：冻结并记录受管子卷覆盖、分别捕获/恢复，或使用明确覆盖原始子卷内容的停写复制路径；恢复重新取得当前 subvolume ID，再按原平台归属核验/应用限制。逐卷覆盖、四种传输、暂存恢复和原配额重建已有内部候选，临时 Linux/Btrfs 全量往返通过；完整 Gopeed 与中断矩阵尚未验收，GPD-R-046/R-047 仍不能记为完成。新增快照已加入明确拒绝不完整 userdata 覆盖的保护，并修复无快照 copy 在传输前提前恢复写入的问题；未启用新的生产布局。逐子卷恢复的历史扩展与新文件边界见[备份设计](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/docs/architecture/backup.md)，已选受管子卷覆盖不会自动转换新的 Samba Home 目录。

## 全局与个人引擎限速候选

`internal/runtimelimits` 的候选为两个 Module 自有 IFB（Linux 流量整形中转接口），host veth 的 ingress/egress 分别汇合上/下行。根 HTB 类限制共享总量，用户子类限制本人；全局 0 时不捏造数字无限值。接口必须由 daemon 观察并属于登记对象，不能由浏览器传入；不替换物理接口的现有 root qdisc。

要求 IFB 已由管理员加载，仅管理核实 alias 的自有 IFB 与已登记 veth。rate/ceil 从 rtnetlink 实际读取，不能用缺少它们的 tc JSON 或命令成功作证明。开始替换时所有受影响引擎必须停止/受门控，不能在无限流量已开始后才补规则；失败保持入口关闭，不能清理其他对象。

初始基线中 ln 未加载 IFB；2026-11-04 已获用户允许加载，并在专用临时网络完成 TCP BT 共享上下行子集验证。当前编译注册和执行范围见末节；启动门控、连续空间保护及 TCP/UDP 隔离规则已有夹具验证，真实 Docker/Gopeed 的 UDP/uTP、最终可达策略与完整隔离仍待验收。

## 冻结声明与已接线部分

`runtime.limits_file` 采用通用 `anas.runtime-limits/v1`，关联受管实例和已有可写私有 target，仅含数量、service 和不透明 instance ID，冻结到 deployment v4。旧执行器拒绝 v4；常规启动和单实例 start 在宿主执行链未可用前明确拒绝，inspect/stop 保留。Gopeed 当前 Hook 同时输出私有文件与限制声明，采用 v4；这不等于已通过生产部署验收。

入口已接入共享/个人文件正文限速及本人只读策略，绑定已验证身份，跨 Range/并发连接共享桶，不为每连接重新发放全局额度。每桶突发最多 min(32 KiB,一秒额度)；0 为显式取消该层。它不能约束引擎 BT 外网流量。

真实 API 观测固定 Gopeed 2.0.0-beta.4，读取版本/配置/扩展/任务并每 5 秒扫描占用名额的实例。未知、缺失或超过边界的响应保留运行；原生脚本/webhook、已安装扩展及不可完整观测的自动后处理保持未知，不按 done 或零速估算。恢复等待完整新空闲窗口，探针不计用户活动，撤权可取消持锁观测。

## 复杂度与当前实测

整体仍为高复杂度，已确认 hostd 复用范围不重复确认。Btrfs 的主要成本是私有子卷、qgroup 一致性及与现有快照/恢复的协调；没有单独文件服务或额外用户归属库。较简单的目录用量轮询无法提供已要求的硬上限，逐人单独套全局速率也不是共享池。

在 ln 一次性 root 私有 512 MiB 稀疏镜像中，通过独立挂载命名空间准备 Btrfs/qgroup，验证真实 EDQUOT、低于已用量拒绝、提高额度后续写、快照共享引用计费及清除额度。fixture 使用新常规文件，未格式化块设备或修改 /data，完成后卸载并清理。此为内核后端验证，不是正式 Gopeed/Docker/备份验收。结果及摘要统一记录在配套计划；正式通过数保持 0/54。

底层依据：[Btrfs ioctl UAPI](https://github.com/torvalds/linux/blob/v6.1/include/uapi/linux/btrfs.h)、[qgroup 计费项](https://github.com/torvalds/linux/blob/v6.1/include/uapi/linux/btrfs_tree.h)、[内核 limit 设置](https://github.com/torvalds/linux/blob/v6.1/fs/btrfs/qgroup.c)、[IFB 转发](https://github.com/torvalds/linux/blob/v6.1/drivers/net/ifb.c)、[既有快照契约](https://github.com/anas-project/ANAS/blob/master/docs/reference/contracts/snapshot.md)。

## 2026-11-04：hostd 动作与启动核验候选

已沿用确认方案，将 `runtime.limits.prepare`、`runtime.quota.apply` 和
`runtime.limits.check` 编译注册到现有 hostd。管理员入口为
`POST /api/v1/workspaces/{ws}/host/actions/runtime/{operation}`，operation 分别为
`limits.prepare`、`quota.apply`、`limits.check`；沿用 owner/TLS、CSRF、已有任务队列、
冻结 release、审计和 hostd invocation ledger。202 仅表示排队。没有新增服务或任务库。

输入只有工作区、部署、Module、实例标识、预期 generation 与限制摘要；hostd 从固定
`/etc/anas/anasd.yml` 的登记工作区、活动 v4 清单、私有文件归属和 Docker daemon 读取
实际对象。不接受路径、额度、接口名、UID、任意 qgroup 或命令。写动作取得既有工作区
生命周期锁，核验全部登记写入者停止，复核绑定与实际挂载；不会创建、重建或停止容器。

管理员 prepare 先检查 root 受管的 ip/tc，再检查 IFB；缺失时只通过固定 modprobe
加载当前内核的 `ifb numifbs=0`，不下载或安装内核包，不改变启动时加载配置，也不自动
卸载其他动作可能使用的模块。随后为停止的冻结实例准备共享上下行 IFB/HTB 类，停止
实例尚无 veth 时只准备其类，不编造接口。只读检查及普通用户唤醒都不加载模块。新对象
先创建再单独写 alias 并回读，避免实测内核/iproute2 忽略 create 时 alias 的情况。
已有非本人 alias 或外部 ingress/clsact 过滤规则在任何替换前拒绝。

quota.apply 只作用于授权目录 FD 的实际 qgroup，回读后以原 registry 的原子替换记录
新额度；保留非 root workspace 属主、0600 模式、授予与文件。已有受管卷的记录和内核
上限任一失败都不能算就绪。正数额度仍要求管理员生命周期已准备并登记的独立子卷，
不迁移已有内容或启用全盘 quota。明确 0 的普通私有目录不必登记子卷策略，继续兼容
其他文件系统；已有受管卷取消额度则保留其备份覆盖记录。

anasd 的单实例 start 已经接入队列所有者的只读检查；等待中不执行特权动作，结果必须
绑定当前部署、实例 generation 与限制摘要。系统身份只能执行这一只读核验，不能借此
prepare/改额度。普通服务 token 不获得管理员入口或 hostd socket。

**2026-11-04 基线，后续接线见 2026-11-05 节；完整生产验收仍未完成。** 当前 hostd 能核验配额、瞬时可用空间、模块和共享池，
但未证明某个引擎的新 veth 已重定向，也未实现启动后的可信等待/放行、网络隔离及连续
低水位保护。因此 `network_verified/ready` 保持 false，普通启动和网关仍拒绝，不把
“池已准备”当成“引擎受限”。Gopeed manifest 仍不提前切换到可上线 v4 布局；宿主
systemd 文件系统写权限、首开子卷和完整 Docker profile 尚待验证。Linux 临时进程的
共享 BT 实验与真正 hostd/systemd/Docker 安装验收分开记录在配套计划。

## 已确认并接线：固定非 root 服务账号

2026-11-04 用户明确选择固定服务账号的有限权限扩展。管理员通过安装器的
`ANAS_RUNTIME_SERVICE_USER` 选择已存在的专用非 root 账号；不创建账号、不增加 Docker
组、不递归迁移状态。旧 v3 默认仍为 root 专用。v4 安装策略绑定同版本 release 和固定
UID/主 GID；root-owned 策略为 0640、socket 为 root:登记组 0660，服务配置同样为
root:登记组 0640。祖先目录、单链接、无符号链接、元数据和策略内容在激活期间固定核验。

连接后用 Linux SO_PEERCRED 的真实 UID **及主 GID** 授权，不信任请求身份或附加组。
登记的非 root 身份只允许三个 runtime 限额动作及受限结果查询；Incus 安装、计划、同步、
确认等仍只允许 root。anasd 的受限队列配置和 HTTP 路由同时收紧，不能消费旧 root 动作，
不打开 root confirmation store，也不启动 Incus 同步触发器。固定账号内的进程共享权限，
这不是按进程名隔离，管理员应使用专用账号。

runtime 每次从 root 受管 anasd.yml 解析工作区，还要求实际目录归该服务 UID 所有；
写入检查点复核登记、目录 inode/属主、安装策略及原冻结内容。结果查询使用原 invocation
记录的 peer、动作及工作区：只能读本人 runtime 记录，登记撤销或目录归属改变后拒绝。
root 记录、其他身份及不带工作区归属的旧记录均不给非 root 查询。不新增任务库或文件
归属库。Gopeed 容器仍不挂载 hostd socket。

升级保留已登记 UID/GID；账号消失、主组改变、未知策略、非空状态属主不匹配或试图
更换身份时，在覆盖程序前拒绝，需管理员离线处理。安装器仅调整状态目录自身，不递归
chown。此为已接线候选：实际 systemd 安装/旧版升级、hostd 的工作区写权限、首开子卷、
veth 启动门控、网络隔离与连续空间保护仍待验收，不能据此开放下载入口。复杂度仍为高，
范围与用户确认一致；不新增服务或第三方依赖。实测基线与限制统一记录在配套计划 §15。

## 2026-11-05：启动、空间保护与低频巡检候选

> 历史设计记录：其中 runtime_private_files/private registry/空目录转子卷不再用于当前执行链。当前实现只消费 file_access 受保护绑定，配置 runtime_file_access_root 精确本 workspace 的 userdata，profile 只读；正数额度无 Provider 硬限能力时拒绝，无旧授权兼容。最新代码与证据见配套计划 §26。

宿主写路径采用 root 配置中的 `workspaces[].runtime_private_files`，只匹配冻结
USER_DATA_PATH/private。`anas-hostd --runtime-write-profile` 只打印受管 systemd 片段，
不自行安装或重载：工作区只读绑定以保留原 inode/属主，私有根单独可写绑定，其他 Home
内容继续隐藏。宿主对工作区锁只读打开后取得排他 flock，不要求放开整个工作区写权限。

管理员 quota.apply 可将本人已授权的空普通目录准备为独立 Btrfs 子卷：检查全体登记
写入者停止、qgroup 可用和无其他 Module 写授权；先在同一 registry 写 preparing 意图，
再原子删除空目录、按固定父 FD 创建子卷、设置并回读限额，保留非 root 属主后完成记录。
不迁移非空目录、不启用整个文件系统的 quota。中断状态拒绝启动及不完整备份，只能按
同一授权恢复。明确零配额继续支持普通目录。UAPI 已按
[Linux 5.15 btrfs.h](https://raw.githubusercontent.com/torvalds/linux/v5.15/include/uapi/linux/btrfs.h)核对。

每用户容器 PID 1 为门控程序。启动前检查配额/共享池/空间；启动后 hostd 核对真实
PID/UID、generation/digest、唯一 veth、共享类和隔离规则，再经现有本人通信目录放行。
只作用于选中 veth，不在其他人运行时重置 IFB 池。规则采用实际内核回读，拒绝外部过滤
规则；Linux 不支持重复替换的已验证 matchall 转向保持原位。较长工作区路径使用父目录
FD 的 Unix socket 地址，避免 sockaddr_un 路径长度限制。

门控在自己的 PID 命名空间中每 100 毫秒检查实际可用空间，低于阈值或读取失败时暂停
所有负载（包括另起进程组的后处理），恢复空间后在原启动证明下继续。正常停止给引擎
有限时间退出，再清理残余负载；不删除文件或任务。本地保护有采样间隔，不是物理空间
硬预留。只有 root 可放行/撤销；服务身份只读状态，普通 HTTP 请求不创建宿主核验任务。

最初加入的“两秒巡检、十秒证明到期”不是需求规定，2026-11-05 用户追问后已核对并
撤回。内核规则不需要续期，本地空间观测独立于 anasd；当前在启动/变更/恢复时核验；后续精简已经撤掉每分钟逐用户放行巡检，不因 anasd 短暂重启让后台任务失去已有保护。稳定请求复用已核验 generation，实际代理失败后才失效并核对未知结果；用户请求按需读取本人的门控诊断，不创建宿主作业。没有新的每用户周期检查记录源头。

用户已确认仅为这类内部巡检复用现有 journal/compaction 保留至少一小时的已确认终态。
普通任务、排队/执行中、未知结果、补偿未完成记录不清理；逐次安全审计保留。删除集合
和单调过期/事件水位写入原 journal，旧查询按过期返回未找到；时间回退不重新创建已
过期的守护历史。没有新增服务、数据库或单独日志清理程序。旧程序不能混用新增过期
记录/压缩字段，完整升级/恢复矩阵仍需验收。

上述为内部候选。最终网络可达策略、独立 Docker/profile、真实 Gopeed/官方 UI、资源
开销和完整安装升级仍待验收；不会把临时夹具通过视为正式部署通过。执行结果见配套计划 §16。

## 2026-11-05 精简接线后的边界

禁止把诊断读取当作启动授权：入口 ReadStatus 只核验固定 UID，root Exchange 仍核验真实 PID/UID；只有已由 hostd 放行的 generation 才能被生命周期发布。普通 inspect 不再排队检查停止实例的配额，完整核验在 start 中完成；inspect 保留身份、归属和制品检查，但不写动作前后审计。

撤权与 idle worker 复用原进程内通知和现有持久状态，没有新增服务或持久调度表。停止确认后不扫描该禁用账号；失败才退避。空闲由一个候选截止时间定时器调度，无在途响应并达到静默窗口才读原生工作，忙/未知则等待下一完整窗口。引擎原生配置在唤醒时受管应用并回读；删除五秒健康探针，实际 API 就绪后才转发。

PID 1 已删除 250ms Accept 超时和每秒 /proc 扫描，改用取消关闭 listener 与 SIGCHLD 回收。100ms fstatfs 采样仍为 GPD-R-044 连续空间保护保留，尚不能声称零主动检查或其频率已经完成成本论证。正式资源开销和完整 Docker 验收仍未执行，见配套计划 §19。
