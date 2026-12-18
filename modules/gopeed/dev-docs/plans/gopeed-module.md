---
doc_type: plan
status: implementing
created: 2026-11-03
updated: 2026-12-19
---

# Gopeed Module 实施计划

依据：[正式需求矩阵](../requirements/gopeed-module.md)、[接入设计](../../../../docs/architecture/gopeed-integration.md)。用户已选择官方 UI、ANAS 登录、每用户独立容器、按需启动与真正空闲后停止，并确认失去准入时停止本人实例、保留文件与进度。普通退出继续后台任务。

**当前为内部接线候选，正式验收仍为0/54，未达到发布标准（复核见§66，UI 流程修正见§67—§68，满额回收空闲实例见§69）。** §62公共授权/双用途Hook、HTTP/普通单文件BT四模式及真实Core/官方浏览器批次已完成；§64开始原Dockerfile完整发行重建，Traefik/LLNG已构建，Gopeed首轮因GHCR匿名token EOF失败，第二轮因nans并行邮件VM未启动。新增原镜像只读核验与无程序覆盖的HTTP/BT模式已编译回归，实机仍待新镜像；不将旧测试派生镜像提升为发行通过。§63 finance仅候选暂存未激活。其他完整产品验收范围保持。

**历史接入目标（2026-11-07）**：当时旧候选仍使用private布局和工作区UID；用户确认以统一userdata能力替代。该段只保留决策来源，不描述当前源码。当前文件声明、真实UID/组/挂载和跨UID状态/IPC接线见§25—§30，Provider镜像及原生AMD64结果见§31—§33；没有为未发布旧布局新增兼容或迁移。

## 2026-12-19 Web 改版隔离验收

本轮对应 [Web 改版 M6](../../../../dev-docs/plans/web-ui-redesign.md)，不改变全模块发布结论。使用 `2421c8a4` 加本次验收改动，业务二进制为 `a368583f`。nans.lan 记录保存在 `~/ui-m6-a368583f-1218`，各轮输入包及清理检查见 M6。历史记录中等待回调成功再推进游标的判据已由用户确认更新。按 IAM 撤权规则 §5.4，先持久保存通知，再推进目录游标。回调失败须继续重试，原撤权时间不能改变。

- GPD-T-012、015 对应的 GPD-R-009、010、013、017、021、022、025 恢复分支在 `recovery6` 通过。故障注入时目录已处理再次准入，旧通知仍在。投递恢复后旧会话被拒，较新的授权和另一用户的实例保持可用。GPD-T-013 的延迟通知对照也已在本地通过。
- GPD-T-003、004 共用的 GPD-R-020 检查按现行机制核对清单只读、实例代次、网络隔离和写入保护。宿主共享限速池已移除。原生 x86 systemd 路径 `low3` 通过，未运行独立 ARM64 入口。GPD-R-044 另在 `guard2` 核对运行中暂停、恢复和页面提示，未据此签署整套 GPD-T-034。
- GPD-T-016 对应的 GPD-R-002、017、023、025 恢复分支在 `bt-recovery1` 通过。两份 2 MiB 任务保留原文件和两个已验证分片。暂停的磁力链接任务仅在本人显式继续后完成，延迟通知未误停新会话。
- GPD-R-054 本轮只运行受内存限制的独立客户机。以往宿主内存耗尽记录保留。未重跑与本轮无关的完整发布和公网场景。

## 1. 实施边界与设计评审

完整生产接入复杂度为**高**：一个共享 OIDC/代理/实例控制服务，多个隔离引擎，Samba 文件身份与 Home/Share 授权，以及受限容器动作、共享带宽、文件系统硬配额需要配合；还要处理撤权、启停竞态、中断恢复与备份。简单的预配常驻实例可以减少生命周期控制，但不能满足已经选择的空闲停止目标；单容器多进程则需要重新实现每用户的文件、网络与资源边界。2026-11-06 确认的 Home/Share 规则取代 Gopeed 原 private 文件区目标；历史源码及实验记录保留原基线含义，跨 UID 文件能力按已确认的统一层实施，见 §22 及[跨模块计划](../../../../dev-docs/plans/userdata-file-access.md)。

因此保留已确认路线，收窄为**管理员预配停止容器，请求只启停固定实例**。不做首次访问自动创建、持久启动排队、公平带宽调度或任务数据库副本；文件归属复用统一资源绑定。共享入口尽量一个进程；仅复用或补齐必要的通用受限动作，不先建一套通用容器调度平台。基础目录准备复用受限 root 容器与现有执行生命周期，独立宿主能力保留自己的权限边界，不能凭本计划授予 Docker socket 或 privileged。

按仓库 `AGENTS.md`，已明确确认且未扩大范围的设计不重复征询。用户已确认 `anasd + serviceauth + Compose`、保留 Docker，以及 §22 的通用文件接入职责与受限 root 准备；不新增专用宿主常驻助手。每用户容器、按需启停和撤权策略保持；比较及接口边界见[运行时设计](../../docs/architecture/runtime.md)。实现中若实际需要新的独立服务或扩大宿主权限，再按规则评审；文档与模型测试不代替运行验收。

## 2. 里程碑与依赖顺序

每条需求恰好归属一阶段；判据以需求矩阵为准，此处只记录实施顺序和交付状态。M0 的文档草案不等于其契约、单元和实机判据已通过。

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M0：配置与受限动作契约 | GPD-R-020、GPD-R-029、GPD-R-045 | 实施中；独立配置/CLI 与通用 anasd/Compose 实例入口已有本机候选；真实 Docker、文件区和资源后端仍待验 |
| M1：Module 基础与管理配置 | GPD-R-001、GPD-R-030、GPD-R-031、GPD-R-032、GPD-R-052 | 实施中；manifest/Hook、19 参数、八语言展示与镜像配方已有候选；目录选择/存在性、选择性更新和实际制品待验 |
| M2：ANAS 登录、会话与撤权 | GPD-R-004—R-011 | 实施中；复用共享 OIDC、PKCE、持久撤权/停止待办及退出语义；真实 Casdoor/LLNG、流终止时限和官方 UI 待验 |
| M3：按需实例与人数准入 | GPD-R-012—R-019、GPD-R-026—R-028 | 实施中；已连接受限 API 消费者与生命周期协调，含健康等待、响应活动和不确定结果恢复；已接认证入口，未接真实容器未验，原生 Work 观测和定时扫描已接线，见 §10 |
| M4：Samba 文件接入、硬配额与空间保护 | GPD-R-021—R-025、GPD-R-044 | 实施中；旧 private/v3、Btrfs 与 hostd 子集保留历史证据；目标为统一文件层下的 Home/Share、真实用户 UID、共享级 RO/RW 上限。Provider、跨 UID 状态/IPC、公共 ACL 与新路径配额/恢复尚未实现，见 §22；不得把旧基线计作新接法通过 |
| M5：共享带宽和运行资源预算 | GPD-R-033—R-037、GPD-R-042—R-043 | 实施中；2026-11-22 改为引擎个人限速加控制服务全局检查，宿主 HTB/IFB 限速删除（§70），既有宿主限速证据失效 |
| M6：真实协议、恢复与发布验收 | GPD-R-002—R-003、GPD-R-046—R-051、GPD-R-053—R-054 | 实施中；固定HTTP/BT、真实IAM/UI及恢复子集见§38—§45；公共安装器、全量故障/备份和所有适用组合未完成 |
| M7：管理员页面、用户页面与 v2 引擎 | GPD-R-055—R-059 | 未开始；2026-11-22 用户确认（§70） |

### M0：先证明必要能力可落地

验收依据：[正式需求 §5 配置](../requirements/gopeed-module.md#5-配置归属字段与计量)及 §7 中本阶段归属项。

1. 核对当前通用 OIDC Consumer/登出/目录撤权能力，明确复用入口；已有门户实现不是可直接导入的公共服务，不再复制一套身份协议。消费 IAM 的准入结果，不无故增加 LDAPS 连接；若确需目录缓存，遵守事件游标、重试与全量核对规则。
2. 依赖[统一文件计划](../../../../dev-docs/plans/userdata-file-access.md)的 Contract、Samba Provider 与运行投影，解析 `anchor → 域/账号 SID/实际 UID/组/用途目录`，验证归属、共享级上限与基础 ACL；不为 Gopeed 另建文件授权或人员数据库。跨 UID state/config/IPC 由平台窄范围准备任务处理，宿主网络/guard/硬配额按独立能力适配，见 §22。
3. 选择最小受限生命周期动作路径，明确登记清单、身份校验、允许动作、并发、审计和失败返回。核对现有 Compose 默认启动全部服务与“用户容器预配后保持停止”的差异，证明重复 apply、Module start/restart 和宿主重启不会无条件启动全部用户。
4. 核查目标宿主文件系统硬配额、网络隔离/共享整形、CPU/内存/PID 控制器及权限。选择一个当前可维护的受支持组合，不并行支持多套未经验证的配额后端；不能要求用户临时关闭现有业务服务或静默改全局挂载/防火墙。
5. 比较固定 Web 启动入口最小 Unix socket 补丁与私有 loopback relay，记录镜像、权限、额外进程成本和更新维护；仅选择并验证一种作为首发。固定 v1.9.3 Web CLI 的 TCP 硬编码、`/fs` 原生认证缺口及完整 `protocolConfig` 初始化均列为回归点。
6. 冻结配置 schema、全局/默认/个人覆盖、计量口径和变更影响。以正式需求 §5 为准，不把示例数值设为生产容量默认；明确带宽稳态窗口、允许突发与误差、撤权时限、空闲观测与停止超时，再进行可判定的实机验证。

交付正式 schema、依赖缺口和受限权限清单；按已确认方向进入实现，不再等待同一文件层设计确认。缺少任何强制能力时记录阻塞，不降低硬配额/带宽/隔离验收标准。

### M1：Module 与唯一配置入口

验收依据：[正式需求 §1 发布范围](../requirements/gopeed-module.md#1-发布范围与边界)、§5 配置及 §7 中本阶段归属项。

固定上游和官方 UI 制品，建立真实 manifest、基础 Compose、Hook、镜像构建及发布元数据；复用已有参数规范化/展示机制。将 `max_users`、`max_running_users`、预算和限额纳入管理员配置引导，结构化默认/个人覆盖使用既有 JSON object 机制；用户选择器保存 anchor，配置记录名不成为资产身份。

实现 schema 校验、未知字段/重复 anchor 拒绝、配置变更预览与只影响相关实例的更新；双语技术文档和参数八语言展示随实际接口同步生成。此阶段才创建对应的真实测试目录和用例，不添加空壳 manifest 把文档目录伪装成可安装 Module。

### M2：全路径接入与账号生命周期

验收依据：[正式需求 §2 ANAS 登录](../requirements/gopeed-module.md#2-anas-登录与授权)及 §7 中本阶段归属项。

共享接入服务承担 OIDC 登录、会话、退出、请求授权和固定后端选择。官方 UI 仅做必要的登录/退出和受管设置适配；原生账号密码、后端 token 和后端选择头不形成第二条入口。先验证匿名、跨用户、API、`/fs`、实时连接与缓存边界，再验证真实 Provider。

普通退出撤销会话且后台任务继续；停用、删除、失去准入撤销所有旧访问、关闭在途流并发起本人受管停机。持久保存必要撤权界线，恢复准入后旧事件不能误停新授权；重新工作须重新授权并显式恢复。Casdoor 与 LLNG 各自执行真实浏览器、两普通用户及管理员场景。

### M3：生命周期与人数控制

验收依据：[正式需求 §3 用户实例](../requirements/gopeed-module.md#3-每用户实例与空闲停止)、§5 人数与准入及 §7 中本阶段归属项。

管理员开通生成稳定绑定、目录授权、secret 和停止容器。控制面用少量持久生命周期记录协调“未开通、已停止、启动中、运行中、停止中、故障/禁用”，真实容器状态由运行时核对，不保存第二份任务库。

授权请求合并唤醒；原子占用 `max_running_users` 名额并检查内存预算，健康后发布路由。容量不足返回可重试状态；启动失败释放已确认不再占用的名额，不抢占他人实例。空闲检测读取真实引擎后台状态和在途请求；done/零速、退出或关页不能单独触发停止。UI 轮询与持续做种会保留实例，界面显示原因。

验证停止竞态、HTTP/BT 中途停启、人工暂停状态、OOM、控制面/宿主重启和重复 apply。维护/备份/停用优先阻止唤醒。停止只结束运行进程，保留容器对象和持久目录；取消开通/升级移除或重建容器对象也保留文件与进度。

### M4：Samba 文件接入与硬配额

验收依据：[正式需求 §4 文件与配额](../requirements/gopeed-module.md)、§5 配额及 §7 中本阶段归属项，以及 [Samba FS 接入规范](../../../../docs/developer/samba-fs-file-access.md)。

通过统一文件资源对接 Samba 可信身份和个人/公共用途目录，只挂本人 Downloads、获准的公共 Downloads、独立状态、通信和有限临时目录。引擎使用本人实际 UID/GID/必要组，控制面保持独立服务身份；state/config/IPC 复用平台一次性准备任务，不要求 Samba FS 挂整个 DATA_PATH。验证四种共享配置下 RO/RW、公共共同编辑/覆盖/删除、默认 ACL 与实际文件创建方式；同时验证保存目录/API、符号链接、恶意 torrent 和已启用扩展/后处理不能越界，网络上也不能直连其他实例或宿主管理端点。

核验所选个人 Downloads 的真实目录硬配额能力，定义块计费、稀疏/预分配和状态目录计量；公共文件按共享容量单列，不冒用个人额度。旧 private 子卷开通不得套用于既有 Samba 目录，不自动转换子卷、启用文件系统配额或重挂载。测试无能力拒绝、并发写入触限、续传、降低额度拒绝和空间释放后恢复；低水位仅作共享空间保护，不宣称对其他应用硬预留。

### M5：带宽与运行预算

验收依据：[正式需求 §5 配置与计量](../requirements/gopeed-module.md#5-配置归属字段与计量)及 §7 中本阶段归属项。

引擎流量必须在 HTTP/BT/做种实际网络路径执行**共享全局池 + 用户上限**；单独的入口反向代理限速不覆盖 BT。浏览器文件取回另做共享与用户响应正文限速，覆盖 Range 和并发请求，避免把同一引擎下载的内部代理流量重复算成公网带宽。

核查真实运行时内存/CPU/PID 限制，使用已配置内存上限之和做启动准入；控制面额度单列。带宽以过量供给的受控源/peer 测试，采集源和接收端实际字节、网络计数与稳态窗口，覆盖重启、策略更新和执行后端失效。不能把历史源端限速实验当成 Module 的限速实现。

### M6：正式环境整体验收

验收依据：[正式需求 §6 验证与恢复](../requirements/gopeed-module.md#6-验证与恢复边界)及 §7 中本阶段归属项；发布复核覆盖完整矩阵，不重复改变里程碑归属。

使用正式 Hook/CLI 和固定镜像在明确授权的新隔离作用域安装；执行协议文件摘要、两人完整任务/文件隔离、真实 OIDC/撤权、生命周期、限速配额、升级中断及完整备份恢复。恢复先保持停止和入口关闭，核对绑定、准入与限制；旧会话不得复活。

记录源码提交加本轮脏树输入摘要、镜像 digest、架构/内核/运行时/文件系统、Provider、人数/任务并发、有效额度、全部需求逐项结果、外部证据位置和 SHA-256。分别采集空闲/下载/校验/做种/文件取回的 CPU、内存、缓存、磁盘、网络和冷启动时延，容量声明限于实测组合。

不得修改 ln 上既有 Docker 容器，也不借本计划授权改宿主全局网络、挂载或运行时。优先使用专用测试宿主或独立测试运行时；若 ln 无法提供所需隔离、特权或资源，则报告阻塞，取得相应明确授权后再安排，不能退回进程 PoC 冒充正式 Docker 验收。

## 3. 检查表与当前阻塞

- [x] 确定每用户独立预配容器、授权访问唤醒、真正空闲停止的路线。
- [x] 确定账号停用/删除/失去准入停本人实例，保留文件/进度；普通退出继续后台任务。
- [x] 建立 54 条稳定需求、配置语义、阶段归属与未执行记录；吸收历史限定实验结论。
- [x] 独立配置解码/开发 CLI、默认与覆盖、原子容量准入、保守空闲模型及本机竞态测试。
- [x] 核查宿主动作、Module 动作、服务身份、Compose 与 compute；用户确认复用 anasd/Compose，不新增助手。
- [x] 通用冻结实例清单、服务 grant/API/审计、单服务启停与旧运行代数拒绝的内部候选及本机测试。
- [x] 用户确认通用 userdata 接入层、Samba FS Provider 与受限 root 准备方向；基础文件层不强依赖 hostd，跨模块架构/要求/计划已建立。
- [ ] M0/M4 消费统一文件 Contract，完成 Samba 可信身份、用途挂载、跨 UID state/IPC 的实际实现与验证；不以方向确认代替运行通过。
- [ ] M1—M5 实现、对应真实用例和必要测试。
- [ ] M6 固定正式制品、两种 Provider 与全部适用条件实机验收。
- [x] 历史候选：用户确认通用私有文件冻结声明和固定 v1.9.3 最小 Unix socket 补丁；不代表最新 Samba 跨 UID 接线已实现或完成验收。
- [x] 历史候选：完成 OIDC 复用、持久撤权、平台私有文件登记及 Module/Hook 的内部接线和本机回归。
- [x] 按用户已确认的 D1—D3，将当前需求、架构与里程碑目标同步为 Samba Home/Share；保留 54 条稳定 ID 与正式验收 0/54。
- [ ] 完成目录存在性/选择器、选择性更新、后端 token 轮换及真实引擎 Work 观测。
- [ ] 将稳定操作步骤沉淀双语文档；全部判据通过后才标完成和归档。

| 阻塞/待定项 | 当前事实 | 下一动作 |
| --- | --- | --- |
| Samba 文件身份与挂载 | 现有 `runtime.private_files_file` 只支持 private registry 和工作区 UID；统一 `file_access/local_posix` 仍是设计名 | 先落实跨模块 Contract/Provider/真实投影，再由 Gopeed 消费；不伪装成 private grant |
| 跨 UID 状态与 IPC | 现有 Hook 的 0600/0700、guard peer 与宿主配额代码均假定引擎和控制面同 UID | 按 §22 复用窄范围准备任务；跨 UID socket 和独立 guard/配额证明分别验证，不开放任意路径或递归改权限 |
| 受限启停与预配停止 | Hook/认证/生命周期已接通；服务 grant 仍由管理员精确配置，既有 Manager 交付 token | 自动登记、真实 Docker 和恢复验证；不能授予整个 Module 启停权限 |
| OIDC/撤权复用 | 提取 `internal/iamoidc`，Mail 兼容层与 Gopeed 均复用；本地策略界线和停止待办已持久化 | 两种真实 Provider、字节流终止/时限与完整浏览器矩阵 |
| 网络与共享限速 | 进程 PoC 仅在受控源限速；尚无正式共享池执行 | 选定受支持宿主组合和最小动作，冻结实测速率判据 |
| 硬配额与低水位 | 未核实正式宿主按下载目录配额能力；bind mount 不等于 quota | 核对文件系统和计费/授权边界；不支持正数配额时拒绝 |
| Web 后端与配置 | 固定 socket 补丁已确认并精确应用；网关覆盖 UI/API/文件鉴权，保留官方 UI 构建配方 | 完整镜像、protocolConfig、UI/文件/任务续传实测；原版摘要不可复用 |
| 产品数值 | 人数、预算、流量、额度和正式传播时限未指定 | 管理配置显式选择；示例不是生产默认或性能保证 |
| 实机执行环境 | 已授权开始实施；禁止修改现有 ln 容器的边界持续有效 | 接线后安排明确作用域的独立正式测试环境与证据保存位置 |

## 4. 已有实验基线与证据范围

以下计划保持原范围、通过数和历史证据，不替代本计划的 GPD 验收：

| 既有记录 | 已验证范围 | 对本次的限制 |
| --- | --- | --- |
| [两用户隔离 PoC](../../../../dev-docs/plans/archived/gopeed-isolation-poc.md) | 6/6；ln 私有进程 namespace、Nginx BasicAuth、HTTP(S)/torrent/magnet、官方 UI、任务/文件隔离 | 非正式 Docker、OIDC、按需停止、硬配额或受管恢复验收 |
| [两实例资源实验](../../../../dev-docs/plans/archived/gopeed-resource-poc.md) | 5/5；六阶段、每协议源端 2 MiB/s、真实做种接收与分组计量；47 个既有容器基线不变 | 768 MiB/实例实验保护；512 MiB 只是后续试验起点，不是发布默认 |
| [四任务布局 ABBA](../../../../dev-docs/plans/archived/gopeed-layout-comparison.md) | 5/5；4×1 与 1×4 BT、四份 128 MiB、总 1.5 GiB 内存及 8 MiB/s 源上限；48 个原有容器基线不变 | CPU affinity 不等于 CPUQuota；没有正式容器/共享限速/生产容量结论 |

历史共同制品为官方 Web v1.9.3，ELF SHA-256 `8a581d66d1420f9cd188a0cfe1324e26bbaf3270aa251e08158deb685066f208`。其入口若补丁重建，须生成新的源码/镜像基线并重验，不能沿用原版摘要。详细原始位置、归档摘要与清理结论在上述计划；私有远端和 Git-ignored 本地副本尚不是共享耐久证据库。正式验收前明确共享保存位置与访问权限。

## 5. 按需求 ID 的验收记录

当前没有正式运行制品，54 条正式判据均未整体通过。下表覆盖所有要求 e2e 的条目；配置相关本机单元结果另见 §7，不提升 e2e 状态。场景名称是待实现测试意图，不是已存在脚本。`test-env/cases/gopeed-module/` 首先采用配置相关 GPD-R-029/GPD-R-045，登记实际执行的 GPD-T-001；其他需求随真实实现接线再纳入目录，不预填空壳 e2e 用例。

| 需求 ID | 场景/脚本 | 环境 | 日期 | 结果 |
| --- | --- | --- | --- | --- |
| GPD-R-002 | 真实 HTTP/HTTPS/torrent/magnet 文件摘要（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-004 | 真实 OIDC 登录与非法 subject 反例（待实现） | 真实 Docker/受支持宿主 + Casdoor/LLNG | — | 未执行 |
| GPD-R-005 | 改名、重名新账号与资产归属（待实现） | 真实 Docker/受支持宿主 + Casdoor/LLNG | — | 未执行 |
| GPD-R-006 | 匿名、交叉任务/文件/流与旁路（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-007 | 应用退出后旧会话和后台任务（待实现） | 真实 Docker/受支持宿主 + Casdoor/LLNG | — | 未执行 |
| GPD-R-008 | IAM 登出、错误范围/签名与重放（待实现） | 真实 Docker/受支持宿主 + Casdoor/LLNG | — | 未执行 |
| GPD-R-009 | 目录三类撤权/Module 禁用、流终止与旧授权唤醒（待实现） | 真实 Docker/受支持宿主 + Casdoor/LLNG | — | 未执行 |
| GPD-R-010 | CSRF、伪造代理头和管理写入（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-011 | 浏览器/镜像/日志凭据泄漏检查（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-012 | 重复开通与中断的唯一绑定（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-013 | 未开通/未获准/健康前拒绝与唤醒（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-014 | 并发唤醒、启动/停止竞态（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-015 | 空闲组合与 done/零速做种反例（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-016 | 关页/退出与队列、解析等后台任务（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-017 | HTTP/BT 中途停启与人工暂停（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-018 | 启动失败、控制面重启与有限重试（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-019 | 维护/备份/停止/卸载时的唤醒及留存（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-020 | 越权运行时/配额/限流动作拒绝（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-021 | Samba anchor/SID/实际 UID/组/Home 绑定与缺失/冲突、改名/同名重建（待实现） | 真实 Docker/受支持宿主 + Samba FS | — | 未执行 |
| GPD-R-022 | 两个实际用户 UID 的用途挂载、状态/配置/IPC 与越权反例（待实现） | 真实 Docker/受支持宿主 + Samba FS | — | 未执行 |
| GPD-R-023 | 路径/链接/种子/后处理越界；共享四组合、协作写/删、默认 ACL/mask、组撤销及未验证 Windows ACL 拒绝（待实现） | 真实 Docker/受支持宿主 + Samba FS | — | 未执行 |
| GPD-R-024 | 跨实例及宿主端点连通性反例（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-025 | 取消开通/撤权/卸载后的个人与公共文件留存、不扩大授权（待实现） | 真实 Docker/受支持宿主 + Samba FS | — | 未执行 |
| GPD-R-026 | 开通人数触限及停止/故障计数（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-027 | 并发启动达到运行人数上限（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-028 | 直接 API/设置绕过任务并发反例（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-030 | 管理员与普通用户策略权限（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-031 | 未知字段、重复 anchor 与记录改名（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-032 | 降低人数限制及单实例配置变更（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-033 | 多实例 HTTP/BT 总上下行饱和限速（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-034 | 默认/覆盖/全局带宽组合（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-035 | 持续做种、重启及限流后端失效（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-036 | 浏览器 Range/并发文件取回限速（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-037 | 超额供给源/peer 的实际字节计量（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-038 | 已废弃：改由 Core 统一限制 Home 用量（§70） | — | — | 已废弃 |
| GPD-R-039 | 已废弃：改由 Core 统一限制 Home 用量（§70） | — | — | 已废弃 |
| GPD-R-040 | 已废弃：改由 Core 统一限制 Home 用量（§70） | — | — | 已废弃 |
| GPD-R-041 | 已废弃：改由 Core 统一限制 Home 用量（§70） | — | — | 已废弃 |
| GPD-R-042 | 真实 CPU/内存/PID 触限及他人任务（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-043 | 名额未满但总内存预算不足反例（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-044 | 共享文件系统低水位与写入保护（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-046 | 个人/公共内容、owner/ACL/域映射与跨 UID 状态的完整恢复，停止/准入和旧会话（待实现） | 真实 Docker/受支持宿主 + Samba FS | — | 未执行 |
| GPD-R-047 | 恢复缺少绑定/配置/secret 反例（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-048 | 首装/重复 apply/升级/中断与他人基线（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-049 | Casdoor、LLNG 两用户/管理员浏览器矩阵（待实现） | 真实 Docker/受支持宿主 + Casdoor/LLNG | — | 未执行 |
| GPD-R-050 | 固定负载/并发与容量、冷启动计量（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-051 | 本人/管理员状态与敏感诊断权限（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-053 | 正式制品全矩阵复核与发布检查（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-054 | 测试作用域、原有资源基线和定向清理（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-055 | 管理员页面用量/速度/限额与内容不可见（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-056 | 管理员暂停与用户继续（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-057 | 用户页面在上限内调整（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |
| GPD-R-058 | 官方界面与直接 API 写受管设置被拒（待实现） | 真实 Docker/受支持宿主 | — | 未执行 |

本轮文档检查结果见下节；文档门禁通过只说明文档自洽，不提高运行验收通过数。失败、阻塞和未执行条件都阻止正式接入完成和归档。

## 6. 前轮文档验证（开始实施前）

2026-11-03 文档基线：本主题需求/计划与同步后的中英文架构入口；工作树另有大量独立改动，未提交或覆盖。此处只记录文档检查，不作为 GPD 运行验收。

| 检查 | 实际结果 |
| --- | --- |
| 本主题矩阵、阶段归属与 e2e 记录 | 通过；54 条恰好各属一阶段，49 条 e2e 均有明确未执行记录 |
| `npm run docs:requirement-status`、`npm run docs:plan-status` | 通过，已重生成根索引 |
| `npm run docs:check-requirement-status`、`npm run docs:check-plan-status` | 通过 |
| `npm run docs:check-status` | 通过 |
| `npm run docs:build` | 最终重跑通过，22.51 秒；仅已有的大 chunk 提示 |
| `npm run docs:check-requirements` | 需求归属部分通过（34 份、1135 条）；随后测试目录校验失败，见下文，不能声明完整门禁通过 |

完整门禁失败涉及其他工作中的邮件主题：`MAILACCESS-T-010/T-017` 与 `MAILMOD-T-006/T-007/T-015/T-016/T-017/T-019/T-021/T-080/T-082` 的 implementation digest 已过期；`modules/mail/dms/proof_message_test.go`、`proof_store_test.go` 和 `test-env/fixtures/mail-filter-probe/native_copy_matrix.py` 声明 `MAILMOD-T-007`，但尚未登记到邮件用例清单。未修改或重签这些独立主题。检查原始输出临时保存在本机 `/tmp/gopeed-module-check-requirements.log` 等同前缀日志，不是共享耐久验收证据。

未执行 Gopeed 实现测试、SSH 测试或生产部署；正式功能仍为 0/54。下一动作是 M0 依赖核查及具体接口设计，不能据文档构建通过进入“已完成”。

## 7. 开始实施：复用运行时的内部候选

2026-11-03 用户授权开始实施，否决重复建设宿主助手，明确选择 **复用 anasd + Compose、保留 Docker**。该具体设计已经确认，不再重复询问；没有增加常驻组件、Incus 依赖或新的 Docker socket 挂载。本轮未执行 SSH、部署或真实 Docker 操作，也未修改 ln 上的现有容器。

### 实际落地范围

- Module 自有 `config` 包及 `cmd/gopeed-config`：严格 JSON、完整显式容量、默认/覆盖、anchor 语法和隐私诊断。启动/停止超时与通用接口冻结为 1—300 秒；低水位正数，没有隐式无限容量。
- `control.Capacity` 与 `EvaluateIdle`：同人并发请求合并名额、运行人数及额度之和准入、停止/不确定状态保留名额、旧预约拒绝、保留做种与未知状态拒绝空闲停止。它们尚未连接实际 Gopeed 状态观测。
- 通用 `runtime.instances_file` 渲染清单与 deployment 冻结：管理员 create 停止对象，普通启动/备份恢复只启动控制服务。拒绝实例自动 restart、多副本、继承及普通服务对实例的隐式依赖。
- 现有 anasd Service API 增加单实例 inspect/start/stop，使用现有服务 grant、workspace 排他锁、Compose endpoint/项目归属与持久审计。请求不能注册对象或提供 Docker ID/路径/命令；执行前核对冻结制品、唯一容器和配置 hash，写前后复核 grant。
- 写操作要求 inspect 的运行版本标识；新启动或重建会改变它，迟到旧 stop 拒绝。request_id 仅用于审计关联，不宣称持久幂等。使用该声明的部署升级为 `anas.deployment/v2`，旧执行器拒绝加载；普通部署保留 v1。读取、恢复镜像元数据与计算镜像清理读取器同步兼容两版本。
- OpenAPI、生成的前端类型、错误码八语言提示和双语开发规范同步；私有实例清单不会进入公开部署 DTO。

没有创建 Gopeed manifest、Hook、镜像或登录入口。正式安装、OIDC、平台私有文件分配/授权、真实下载续传、硬配额、共享整形及资源硬限均未完成，不能安装本 Module 或宣称任一 GPD e2e 已通过。

### 基线与结果

源码基线为 `feb3934a65ecfb66c6832bd8de9af2125412568e` 加本轮工作树，Go `1.26.10 darwin/arm64`。38 个本主题实现/测试/接口输入文件的清单按“相对路径 + NUL + 文件 SHA-256 + LF”排序合并，SHA-256 为 `0f6418196bdd6f8efef878acb9a2def41dd9b71500786b3830b23c9a7c4e5f50`。明细及原始输出位于本机 `/tmp/gopeed-module-source-manifest.json`、`/tmp/gopeed-module-*.log`；这些是临时本机证据，不是共享耐久实机档案。工作树还有独立主题改动，未提交、合并或重签其验收摘要。

| 需求 ID | 本轮观察 | 正式验收剩余 |
| --- | --- | --- |
| GPD-R-029、GPD-R-045 | GPD-T-001 严格配置/CLI 的真实单元反例通过，Module 包拥有参数规则，无 Core 产品特判 | manifest/Hook/Web 接线与正式审阅待验 |
| GPD-R-020 | 通用清单冻结、权限与作用域、审计失败、归属/配置不符等本机契约和模拟 Docker CLI 反例通过 | 真实受管 Docker、配额/整形动作边界未验 |
| GPD-R-014、GPD-R-027、GPD-R-043 | 原子名额/内存与旧停止响应测试通过；运行版本标识阻止迟到旧 stop 的模拟运行时反例通过 | 真实并发唤醒、进程退出、容器限制和持续后台任务未验 |
| GPD-R-015、GPD-R-016 | 空闲组合、在途流、队列/解析/校验/后处理、无 peer 仍做种及未知观测的纯模型测试通过 | 固定 Gopeed 状态适配器和真实下载/做种未验 |
| GPD-R-048 | opt-in v2 选择、当前读取器兼容 v1/v2、未知版本拒绝及单服务动作单元通过；旧执行器按历史严格 v1 检查应拒绝，尚未运行旧二进制 | 真实新装、重复 apply、旧版升级/中断/恢复与保护其他业务未验 |
| 其他 GPD 条目 | 未执行正式验证 | 按原 M1—M6 继续，不以本轮模型测试补记通过 |

| 检查 | 结果与限制 |
| --- | --- |
| `go test -race -count=1 ./modules/gopeed/...` | 三个包通过 |
| `go test -race -count=1 ./internal/deployment ./internal/application ./internal/api/httpapi ./modules/gopeed/...` | 通过；API 全包包括安全元数据、OpenAPI 与八语言错误码检查 |
| Runner 定向回归（Managed/Compose/WorkspaceLifecycle/Manifest/Backup/Snapshot Image） | 通过，带竞态检测；模拟 CLI，不是 Docker 实机 |
| `go test -race -count=1 ./cmd/anasd` | 允许本机临时 Unix/回环 socket 后全包通过；首次沙箱拒绝绑定，不算功能缺陷或远端测试 |
| Incus 镜像 prune 读取器定向回归 | 通过；只验证与 v2 部署的读取兼容，不安装或操作 Incus |
| 受影响包 `go vet` | 通过 |
| 前端错误提示测试、typecheck、OpenAPI 类型生成/一致性 | 通过；没有发布 UI 或构建 Gopeed 镜像 |
| Gopeed 用例目录生成/校验 | 本主题独立快照通过；仅采用 GPD-R-029/GPD-R-045 的实际 GPD-T-001，不伪造未实现 e2e |
| 需求/计划索引重生成及状态、文档状态与构建 | 通过 |
| 完整 `go test -count=1 ./internal/runner` | **未通过**：维护重试、PostgreSQL 重加/首次安装三组及子项均报 `managed temporary storage requires a local Linux filesystem`；本机不是 Linux，尚未在 Linux 重跑，不能声称完整 Runner 通过 |
| 完整 `docs:check-requirements` | 需求归属部分通过；全局目录被 AUTHUX/MAILACCESS/MAILMOD 实现摘要过期和 MAILMOD-T-007 文件登记缺失阻塞，没有给其他主题批量刷新摘要 |

当前仍为 **0/54 正式验收**，M0/M3/M5 保持实施中。后续先完成 Gopeed manifest/Hook 和接入服务的真实消费者，同时落实通用 OIDC 与平台私有区依赖；运行时、配额/限流和恢复须在明确授权的独立 Linux/Docker 环境按原矩阵验收。共享服务的资源硬限、运行控制面的故障恢复、普通备份后的后台任务恢复均不能从本机模型推导为已交付。


## 8. 继续实施：Gopeed 运行时消费者与生命周期协调

2026-11-03 按已确认的 anasd + Compose 路线继续，未增加组件或部署依赖。**正式验收仍为 0/54**。本轮没有执行 SSH、下载官方二进制、操作 Docker、修改 ln 现有容器、提交或合并工作树。

### 实际变更

- 新增 `modules/gopeed/runtime.Client`，使用现有服务 API 的真实 HTTPS 路径与严格请求/响应，固定 Module=gopeed，凭据按操作读取、不传 Cookie、不跟随重定向、不自动重试写入。验证部署、实例、运行 generation、状态和 4 KiB 上限，私有错误不回显。
- 新增 `control.Lifecycle`，消费上述 API：恢复逐实例查询，存活/未知状态计入预算；同人并发合并、不同人共享原子准入；启动前和健康发布前重新检查准入，running/healthy 后才取得响应凭证。意外外部启动的登记实例也补计，不隐藏超额状态。
- 响应凭证的登记与空闲停机使用同一用户锁，覆盖整个文件/实时传输；关闭凭证不停止后台任务。撤权先拒绝后续申请、取消本人传输和待完成启动，再停止当前 generation 的本人实例。失败/丢失回包保留名额，后续 inspect 确认退出才释放。
- `StopIfIdle` 从受信调用方获取引擎 Work，请求时间和在途数由协调器所有；未知观测和保留做种仍不停止。真实引擎工作适配器尚未实现。
- README、双语技术说明与运行时设计同步；复核固定 v1.9.3 上游源码 commit `a5cd53f94c18ac65add684b1113fa5f0b47cc4da`，确认原 Web CLI 固定 TCP、底层支持 Unix listener、官方 UI 需先由 Flutter 构建并嵌入；未制作补丁或宣称重建制品已通过。

当前协调器仍是内部调用包，不是已安装服务。Admission 回调、持久 OIDC/session 撤权、动态恢复准入、后台停止重试、官方 UI 网关、引擎观测、manifest/Hook、服务身份自动交付均待真实接线。进程内撤权标志不能代替持久撤权界线，也不能据取消请求的单元结果宣称满足正式传播时限。私有文件、硬配额、共享整形和完整恢复没有因本轮而成为已实现能力。

### 基线、用例与检查

源码基线仍为 `feb3934a65ecfb66c6832bd8de9af2125412568e` 加工作树，Go `1.26.10 darwin/arm64`。本轮 18 个 Module 源码/测试/配置与受限 API 契约输入的排序合并 SHA-256 为 `02eec8642eb7e0144063af0c6feb2e78ca510a1c4760e9c68dd3527a6a4675dc`（算法同 §7）。明细 `/tmp/gopeed-module-continue-source-manifest.json`，测试日志 `/tmp/gopeed-module-continue-tests.log` 和 `-vet.log`；均为临时本机证据，不是共享耐久实机档案。

| 需求 ID | 本轮已观察结果 | 正式验收限制 |
| --- | --- | --- |
| GPD-R-014、GPD-R-027、GPD-R-043 | 32 个同人请求只 start 一次；跨人名额/内存限额、未知/超额恢复、外部存活补计等本机测试通过 | 内存运行时并非真实 Docker 或宿主硬限 |
| GPD-R-018 | 已生效却丢失启停回包时不重放写入；确认退出才释放，查询失败保留名额 | 未验证真实进程崩溃、OOM、重启恢复或后台重试 |
| GPD-R-009 | 撤权取消本人响应和待完成启动、拒绝再次申请且不影响另一用户通过 | 没有真实 IAM/session 持久撤权、目录事件或传播时限结论 |
| GPD-R-015、GPD-R-016 | 在途凭证、队列/解析/校验/后处理/做种/未知状态阻止停机，真正静默后停止和再唤醒通过 | Work 仍由测试输入提供，未观测真实引擎任务 |
| GPD-R-020 | 客户端固定作用域、generation、无写入重放；真实本机 TLS、凭据原子轮换、Cookie 剥离、拒绝重定向/不受信证书及严格响应反例通过 | 临时 TLS handler 不是完整 anasd/Docker 联调，尚无宿主配额/整形动作验证 |
| 其余条目 | 仍按原矩阵未执行 | 不增加正式通过数 |

`go test -race -count=1 ./modules/gopeed/... ./internal/api/httpapi` 全部通过；TLS 用例获准绑定本机临时回环端口。`go vet ./modules/gopeed/...` 通过。既有 GPD-T-001 输入与摘要未变。生命周期测试直接保留在源码和本节，不将其伪装成 e2e 用例：当前目录门禁要求采用的 e2e 需求同时具有真实 e2e 用例，因此本轮不扩大目录采用范围、不添加空壳 e2e 或改低需求验证级别。

本轮检查结论：

| 检查 | 结果 |
| --- | --- |
| 需求/计划索引重生成与两项状态一致性检查 | 通过 |
| 文档状态检查 | 通过，162 份文档 |
| `npm run docs:build` | 通过，22.89 秒；仅已有 chunk 大小提示 |
| Gopeed 独立目录快照 `gen-test-case-docs --check` | 通过，1 主题 / 1 active 配置用例；没有伪造生命周期 e2e |
| `docs:check-requirements` | 需求归属通过（34 份 / 1135 条），随后全局目录失败：MAILACCESS/MAILMOD 摘要过期，以及邮件相关新增文件未登记；未修改或重签其他主题 |
| 源码格式、定向 diff 与输入摘要复核 | 通过；无提交或合并 |

此前完整 Runner 的本机 Linux 文件系统限制仍未解决，不能声明完整 Runner 通过。本轮仅更新上述实际执行结果；全局目录的具体失败输出见 `/tmp/gopeed-module-continue-check-requirements.log`。下一步继续最小 OIDC 协议复用、平台私有文件授权契约和实际 Module/Hook 接线，然后才安排独立 Linux/Docker 实机验收。

## 9. OIDC、私有文件与 Module/Hook 接线候选

2026-11-03 用户要求继续实施，并明确选择“采用通用冻结声明”和“同意最小 Unix socket 补丁”。复用 anasd + Compose 的高复杂度路线与这两项具体设计均已确认；未新增独立助手或特权服务，未连接 ln、执行 SSH 或改变任何现有 Docker 容器。以下均为内部候选，真实验收仍为 **0/54**。

### 实际实现与判据关系

| 需求 ID | 已实现、已检查的候选范围 | 仍阻止验收的部分 |
| --- | --- | --- |
| GPD-R-001、R-029、R-030、R-045、R-052 | manifest/Compose、19 个管理员参数、八语言展示、统一严格配置解码、Hook validate/calculate/render/runtime_restore；完整显式人数/预算/单位 | 实际安装、管理员配置体验和全部展示/官方 UI 未验；不能将参数值视作宿主已执行限制 |
| GPD-R-004—R-011 | 抽取 `internal/iamoidc`，Mail 用兼容 facade；Gopeed 复用 HTTPS/PKCE/state/nonce/RS256/anchor 验证。一次性浏览器流程、Secure Cookie、CSRF、固定后端。正常退出仅撤销会话，策略撤权持久 cutoff/停止待办；登录时间必须晚于界线，重新工作要求显式恢复 | 合成 TLS Provider 测试不替代 Casdoor/LLNG。请求 Context 取消已测，真实流终止、WebSocket、缓存、传播时限和 UI 入口仍未验 |
| GPD-R-009、R-012—R-014、R-018—R-020 | 本地禁用/取消开通持久界线；停止待办重启后继续。稳定随机实例/后端 token 在既有 Secret Store；绑定丢失拒绝。认证请求与实例协调接线、重新准入检查，运行态由 anasd 观察 | 真实 Docker、故障停机、服务 grant 自动登记、token 受管轮换、维护/恢复整体验证未完成；当前下载入口不唤醒实例 |
| GPD-R-021、R-022、R-025、R-046—R-048 | 通用 `runtime.private_files_file`，Core 冻结 v3；平台持久归属/Module 授权，render 只读、apply 登记后幂等建目录，普通 start 只核验。仅本人精确 bind、缺失/冲突/符号链接拒绝；撤销授权保留归属/文件；恢复不能重分配旧资产 | 完整用户数据备份、真实非 root Docker/挂载越权、恶意 torrent/扩展、容器旧新切换未验；初始候选拒绝 root 执行器 |
| GPD-R-024、R-033—R-044 | Compose 声明逐人 CPU/内存/PID、隔离网络，无引擎 TCP 入口。强制执行后端缺失时代理先拒绝且不唤醒，未暴露无限下载兜底 | 真实网络/宿主端点隔离、共享流量池、硬配额、低水位和实际 cgroup 触限未实现/验收 |
| GPD-R-002、R-003、R-017、R-049、R-053 | 固定 Gopeed v1.9.3 commit，最小 socket 补丁和同 commit 官方 Flutter UI 构建配方；共享镜像分别运行控制服务或本人引擎，无每人 relay | 完整镜像/SDK digest、真实协议、官方 UI、完整 protocolConfig 初始化、任务续传与许可证发布审阅均未验 |

持久授权文件使用 0600/0700、锁和原子替换；不保存第二份任务库。临时通信目录使用 Core 的 `ANAS_MODULE_SHARED_RUNTIME_STATE_PATH`，位于 workspace `.anas/runtime-state/shared/gopeed`，不把 Unix socket 写入用户数据备份。runtime_restore 和保留消费者的部署投影读取当前 deployment ID，避免其他 Module 更新后沿用旧 ID。

平台准备先增加候选授权，成功激活后才收敛旧授权，保留失败补偿所需的旧访问；中断可遗留未被活动部署使用的候选授权，后续成功 apply 收敛。普通 API 仍以当前冻结部署、精确服务及实际挂载为边界，不以注册表本身允许运行。没有新增第三份恢复 journal。

### 源码与编译基线

本次基线为 HEAD `feb3934a65ecfb66c6832bd8de9af2125412568e` 加本轮工作树，`go1.26.10 darwin/arm64`。71 个选定 Gopeed/共享/Core/接口/构建输入及测试文件按“相对路径 + NUL + 文件 SHA-256 + LF”排序合并，摘要 `b836cb54ca0ba8d2e1efc9191e1f9ed46df3a860437d821132ac3301660b27d8`。这份选择清单不是完整仓库或发布镜像的 digest，工作树保留其他主题的改动，未提交。明细 `/tmp/gopeed-m1-source-final.json`。

| 编译产物（本机 /tmp） | SHA-256 |
| --- | --- |
| `anas-gopeed-service-linux-amd64` | `be4eebb7a447318ec1f8cf9247a0749584af0a7735b930d94af1b70df21731a4` |
| `anas-gopeed-service-linux-arm64` | `8f34d471c0b2fc28a41f87930b81d63561e043b65d06b7c16aa5b4c33af77581` |
| `anas-gopeed-hook-linux-amd64` | `a11fa59a0c8a70872760b105f33b9c8bcc8f2cc1c7addf964797459d69587d54` |
| `anas-gopeed-hook-linux-arm64` | `fc2fc227e4cc8b6b4fd464e9a6f690c2d0d044f077336c11cb4ecc6cd684f578` |

固定上游 commit `a5cd53f94c18ac65add684b1113fa5f0b47cc4da`，原版 `cmd/web/main.go` 摘要 `84ea73b9dddbbd276ba9d233ac30de7482f573e26adc3f3301be9b9d5d678d2a`；补丁摘要 `635757790b5ba04d7199a2c2c353a67d7e3cd41cbe00ec4aadb78c41bf26f9f3`，应用后源码摘要 `ede38f2791832bcbb0ee92811462e961777ba4e859f1b8eefc9da9b50da957c4`。`git apply --check` 和实际临时应用均通过，只固定 `/run/gopeed/api.sock` 与 0077 umask；没有 TCP fallback。精确过程见 `/tmp/gopeed-m1-patch-check.json`。这不是已编译/运行的官方引擎证明。

### 本次验证结果

| 检查 | 结果与限制 |
| --- | --- |
| `go test -race -count=1 ./modules/gopeed/... ./internal/privatefiles ./internal/securefs ./internal/iamoidc ./modules/mail/identity ./internal/deployment ./internal/api/httpapi` | 全通过，含真实本地 TLS/Unix socket、Mail 兼容回归和 auth→gateway 拒绝唤醒反例；无远端/真实 Docker |
| Runner 定向 race 回归 | `TestBundledParameterSchemaEvidenceInventory\|TestBuiltinInventory\|TestPrivateFiles\|TestManaged\|TestRuntimeRestore` 通过；冻结、准备失败、恢复与保留消费者部署投影均已检查 |
| `go vet` | Gopeed、私有文件、安全文件、共享 OIDC 和 Mail identity 通过 |
| Linux amd64/arm64 控制服务及 Hook | `CGO_ENABLED=0` 交叉编译均通过，仅编译证明 |
| Mail 其他消费者编译 | service/dms/store/ingress `go test -run '^$'` 通过，不冒充完整邮件验收 |
| `check-shared-build` | 全库静态共享 COPY/context 检查通过；不是镜像构建 |
| Gopeed 用例目录 | 独立快照生成/校验通过；仅复核并更新 GPD-T-001 的实现摘要，没有给缺失 e2e 的需求假填通过 |
| 完整 Runner/实际镜像 | 未重跑已知受 Linux 文件系统限制的完整 Runner；本机 Docker daemon 不可用，完整镜像未构建，未执行真实引擎、浏览器或 Provider 验收 |

Gopeed 新增官方原图、512px PNG、简约主题和来源记录；原件 Git blob 与固定上游逐字节一致。`internal/apptheme`/`appcatalog` race 回归及最终内置主题导出重入复核通过；Gopeed 隔离来源快照的 render/check 通过。全库来源检查在 Bookkeeping 缺少 icon-source.json 处失败，故按规则重开[图标计划](../../../../dev-docs/plans/application-themes.md)，保留历史通过基线；未越过失败门禁。

本轮原始测试输出为本机 `/tmp/gopeed-m1-regression-final.log`、`gopeed-m1-runner-final.log`、`gopeed-m1-vet-final.log`、`gopeed-m1-shared-build-final.log` 和 `gopeed-m1-catalog-*-final.log`。均为临时开发证据，不是共享耐久验收档案。文档门禁：Module 生成/校验、需求/计划索引重生成及各自 --check、163 份文档状态校验、空白检查通过。文档构建首轮发现两处 Gopeed 技术页相对链接失效，已修正源文档并重生成，最终构建通过（26.14 秒，仅既有大 chunk 提示）。全库 `docs:check-requirements` 的需求归属部分通过（35 份、1151 项）；测试目录部分在本次实际输出中仍因 `S3-T-001` implementation digest 过期失败，未重签该主题。更早输出还曾包含邮件/LLNG 摘要，工作树有并行改动，只以保留日志所记录的各次基线作结论。Gopeed GPD-T-001 的配置实现摘要已单独复核、生成并校验。

### §9 时点待办（后续变更见 §10）

1. 补齐强制执行后端：一个受支持 Linux/文件系统/网络组合的配额、共享带宽、网络和空间核验；不得绕过当前 503 门禁。Gopeed Work 可信适配和真正空闲扫描仍缺失。
2. M1 尚欠目录 anchor 选择器/存在性与准入验证、配置变更影响预览，以及仅重建受影响用户。当前 Core 对 Gopeed Module 更新仍会停止整个 Module，**不满足 GPD-R-032**，没有默默缩小范围。
3. 管理员目前须配置既有 anasd 的精确服务 grant 与专用凭据目录；自动登记仍待完成。每用户引擎 API token 暂无受管轮换流程，不能重生成绑定映射认领旧状态；发布前补齐凭据清单/轮换语义。root 执行器支持未交付。
4. 在明确授权的独立 Linux/Docker 测试作用域构建完整官方 UI/引擎镜像，记录 digest，执行 Casdoor/LLNG、两用户、HTTP/BT/做种及完整恢复矩阵。保留 ln 既有容器不变的约束，未取得测试环境不冒充实机通过。

## 10. 管理员限额、原生观测与 Btrfs 方向修正

2026-11-03 用户明确限速/配额为管理员能力，授权继续实施，并确认复用现有 hostd 的登记对象限制动作及冻结声明。随后明确项目推荐 Btrfs、兼容其他文件系统，XFS 不在规划中；本轮撤回 XFS 候选及环境前提，源码不保留 XFS 后端。没有要求改用 XFS，也没有开启 ln 既有 /data 的 quota、加载 IFB 或修改现有 Docker 容器。正式验收仍为 **0/54**。

### 实现范围与保护

- `gateway.FileBandwidth` 在所有本人文件响应/Range/设备间共享用户桶和全局桶，按实际发送前的读取字节扣减；单桶突发上限为 min(32 KiB,一秒额度)，取消会中断等待。`GET /_anas/policy` 经既有认证只返回本人 configured_policy；它是配置上限，不是已执行证明或预留份额，写入拒绝。
- 固定 1.9.3 的 Unix socket API 观测器读取版本、配置、扩展和任务；每次总超时 5 秒、JSON 64 KiB、响应头 16 KiB，严格校验已知结构。ready/wait、解析/运行、提取及 BT uploading 保留运行。脚本/webhook、已安装扩展、自动后处理或未知结构不能完整证明空闲时保持未知。后台每 5 秒扫描占用名额的实例，探针不计用户活动；重启恢复等待完整新静默窗口，撤权取消在途观测。
- 通用 `runtime.limits_file` 关联受管实例/私有授权 target 并冻结 deployment v4，不允许传入设备、接口、qgroup 或任意宿主命令。生产 hostd 执行链未完成，常规启动和单实例 start 明确拒绝采用此声明的部署，inspect/stop 保留；Gopeed 仍为 v3，入口强制执行检查未满足前继续 503。
- `internal/runtimelimits` 提供 scope 自有双 IFB、共享 HTB 父额度及用户子额度候选，核对实际 rtnetlink rate/ceil 与重定向动作。IFB 必须已由管理员准备；不自动加载、不碰物理接口 root qdisc，不注册尚未验证的生产 hostd dispatcher。只读 rtnetlink Linux 测试通过不表示流量整形通过。
- `internal/runtimequota` 改为 Btrfs qgroup：仅授权私有子卷描述符，内核取得当前 subvolume ID，以 referenced bytes 计费，拒绝记账不一致/重算/未知模式；降低额度前 sync 并读取新鲜用量，设置后 sync/回读。0 清除 max_rfer；其他文件系统或普通目录明确配置 0 时保留基础兼容，正数不支持时拒绝。库没有 enable/rescan/mkfs/mount 操作。当前没有平台子卷开通/迁移，不把普通目录的父子卷当个人配额。

### 实测基线与结果

源码 HEAD `feb3934a65ecfb66c6832bd8de9af2125412568e` 加工作树；Go `1.26.10 darwin/arm64`。91 个选择的实现/测试/接口输入文件按 §7 算法汇总 SHA-256 为 `fcf8a62a670c9ee200d4f1077e989c465adc19f0208e29806ab75ceff3d1b587`；明细 `/tmp/gopeed-m5-source-final.json`。这是选择范围的开发基线，并非整个脏工作树的发布摘要。

ln 固定 Linux 5.15.0-198-generic 的只读核查显示根 ext4、/data Btrfs，既有 /data qgroup 未启用、IFB 未加载。本轮仅在新建 root 私有 512 MiB 稀疏常规文件中格式化 Btrfs，在独立 mount namespace 内挂载并启用这个新文件系统的 quota；从未选择既有块设备。测试结束退出命名空间、卸载并删除临时目录，事后只读复核原 /data 仍为 quotas not enabled，测试目录 `/tmp/anas-gopeed-btrfs-UNunCY` 已消失、宿主无该测试挂载。

真实内核测试在 8 MiB 硬限下写入 `8257536` 字节后得到 EDQUOT，提交后 referenced 为 `8273920`；降低至 1 字节拒绝且原限额不变。只读快照后 exclusive 降至 `16384`，源 referenced 仍计费。提高至 32 MiB 后追加 2 MiB 成功，设置 0 后回读确认 max_rfer 已清除。测试二进制与最终交叉编译二进制逐字节一致，SHA-256 `7a8df699e6f3970fb2a59d563ee22043d86423a8e7c96eac39a479cc557e84ca`；原始日志 SHA-256 `451940b6874f4632333bfa4f98fd6cff3831fdfb940c49cb0b9cfb8b74249cc9`。

| 需求 ID | 本轮观察 | 正式验收限制 |
| --- | --- | --- |
| GPD-R-015/R-016 | 源码形状的私有 API fixture、后台扫描、恢复静默窗口和撤权取消测试通过；做种/未知保留运行 | 尚未运行重建的真实 Gopeed 引擎或浏览器/扩展矩阵 |
| GPD-R-020/R-029/R-048 | 通用 v4 冻结、实例/target 关联与不执行未验证限制的反例通过；资源库没有任意 HTTP/命令入口 | hostd 登记动作、真实 Docker/故障补偿未接线验收 |
| GPD-R-030 | 认证 A/B 分别只读本人配置、不泄露人员清单、匿名/写入拒绝通过 | 未返回已验证的完整有效执行状态或用量，不能算整条通过 |
| GPD-R-033—R-037 | 文件双层共享桶并发/取消/0 语义测试通过，内核整形声明/解析测试通过 | 无超额供给的引擎 HTTP/BT/做种和真实 Range 吞吐矩阵；代理限速不能替代 BT 限速 |
| GPD-R-038—R-041 | Btrfs 临时镜像真实 EDQUOT、共享引用计费、拒绝降低/扩容续写/取消限额通过；不支持后端正数拒绝 | 尚未接平台私有子卷、容器任务/后处理与跨用户隔离；不是下载任务续传验收 |
| GPD-R-044 | 可用空间读取原语已有候选 | 阻止新建/扩展写入的执行保护未实现，不宣称空间预留 |
| GPD-R-046/R-047 | 复核实际 snapshot/backup 路径发现父快照不递归包含嵌套子卷 | 新用户子卷的备份捕获、恢复重建及限制核验未完成，阻塞生产开通 |
| 其他 GPD 条目 | 没有新正式验证 | 保留原范围和未验状态 |

| 检查 | 结果与限制 |
| --- | --- |
| 最终 `go test -race -count=1 ./modules/gopeed/... ./internal/runtimequota ./internal/runtimelimits ./internal/deployment ./internal/api/httpapi` | 全部通过；本机临时 socket 获准，不是远端 Docker 验收 |
| Runner `TestRuntimeLimits/PrivateFiles/Managed/BundledParameterSchemaEvidenceInventory/BuiltinInventory/RuntimeRestore` 定向回归 | 带竞态通过；完整 Runner 的既有 Linux 文件系统限制未在本机重跑 |
| `go vet`（Module、quota、limits、deployment） | 通过 |
| Linux amd64/arm64 quota 测试二进制、控制服务与 Hook 交叉编译 | 通过；构建缓存写入出现沙箱提示但编译退出 0、制品存在，不表示镜像构建 |
| ln 私有 Btrfs 内核测试与事后清理检查 | 通过；仅新临时镜像，不包含生产布局/容器验收 |
| 共享构建上下文静态检查、前端 typecheck/OpenAPI 一致性 | 通过；没有执行 Docker build |
| Module 文档生成及 --check、索引重生成与两项状态检查、文档状态、空白检查 | 通过；状态检查覆盖 164 份文档 |
| 完整 `docs:check-requirements` | 本次最终基线通过：35 份 / 1151 项需求，23 主题 / 245 active 用例；未改签独立主题摘要，历史失败保留 |
| `npm run docs:build` | 通过，最终构建 17.38 秒，仅既有 chunk 大小提示 |

控制服务 amd64/arm64 SHA-256 分别为 `43ad6ab956922ef47a3ddd7e968af7e5c052a5519fc36e48bea06e9baa0eebf7` / `e598a03d39b66fdbd217fa40b57a020340e4aed0e1f248dd9caa2991ca8190eb`；Hook 分别为 `2de422ad65ca81c2e3b74dc16dcf865ba71ad0a53241a6a3e9db8fde1cfbe74e` / `34a7ac4d917e59b008d6bc7c8236ac9d3d2c0573932027f5eccf67a5ee2bc0a3`。原始日志与 fixture 脚本位于本机 `/tmp/gopeed-m5-*`，均非共享耐久验收档案；关键结果与摘要保留本计划，不提交原始日志。

### 当前阻塞与下一动作

1. Btrfs 私有子卷不能直接上线：`createSnapshot` 当前只快照父 userdata；copy 模式在 snapshotCapable 时也可能从该父快照传输，并非天然覆盖子卷。需先确定并实现与既有备份执行链一致的完整捕获/恢复方法，再启用新布局；非空目录转换不在本轮偷偷执行。
2. IFB 双向 HTTP/UDP/BT 共享吞吐、网络隔离、低水位保护仍缺实机验证与接线；在此之前不注册生产限制动作或打开下载门禁。ln 既有文件系统/容器继续不动，不要求改成 XFS。
3. M1 的目录选择/存在性、仅影响本人更新、服务身份自动登记和引擎 token 受管轮换等 §9 待办继续有效。构建完整固定 UI/引擎镜像与 Casdoor/LLNG、两用户、下载/做种、备份恢复矩阵仍未执行。

## 11. 继续：备份覆盖与复制停写保护

2026-11-03 用户要求继续，保持 Btrfs 推荐、其他文件系统兼容和 ln 现有 Docker 容器不变。先完成不改变备份格式的正确性修复；逐子卷捕获/恢复是新增的高复杂度流程，具体[备份设计](../../docs/architecture/backup.md)已提供推荐方案与停机全量 copy 的简单替代，并依 AGENTS.md 单独请求确认。未实施新的生产子卷布局、格式或宿主动作，正式验收仍为 **0/54**。

### 实际修复

1. 原 `prepareBackupSource` 在无快照路径返回时执行 deferred restart，实际先启动服务再由 `createBackup` 复制活文件，与原停写契约不符。现在将既有持久停止事务的恢复回调交给传输调用方：文件读完才恢复；目标登记/传输失败也恢复，准备失败在本层恢复，快照路径仍在捕获后立即恢复。回调幂等，没有新状态库；停机计时从开始停止至恢复完成，覆盖复制时间。
2. 包含 Btrfs userdata 的新快照在捕获前检查真实挂载与目录；嵌套子卷、后代挂载、逃逸/失效链接、不可核实目录拒绝，以 `userdata_snapshot_coverage_incomplete` 返回，取消仍传播 context cancellation。利用现有 Btrfs inode 256 检查和 `/proc/self/mountinfo`，不要求特权子卷列表、不自动启用 quota。部署专用快照仍可排除 userdata。历史快照无法追认，受管子卷仍未获备份支持。
3. 中英文 snapshot/backup 契约同步，资源设计链接具体备份提案。没有收窄 GPD-R-046/R-047；当前明确失败的保护不算完整备份恢复通过。

### 基线与检查

源码 HEAD `feb3934a65ecfb66c6832bd8de9af2125412568e` 加当前工作树。7 个本轮实现/测试文件按 §7 算法的合并 SHA-256 为 `c711f919cbf4d73d543e2397914473edc6cf9cc5dc772aa9b61add02584fa259`，明细在本机 `/tmp/gopeed-m6-source-manifest.json`。Linux amd64 原生测试制品 SHA-256 为 `afba51502dba7835d702f1b68a86d1e60b0223524b73cb492b43d7b6c83bf00c`。这不是发布镜像或整个并行工作树摘要。

| 需求 ID | 本轮观察 | 正式验收限制 |
| --- | --- | --- |
| GPD-R-046 | 真实 copy 子进程观察到服务停止；成功、传输失败、目标登记失败、准备失败均恢复；幂等恢复/持久事务及复制停机计时测试通过 | Docker 与完整文件/绑定/限制恢复未验 |
| GPD-R-046/R-047 | 快照在覆盖失败时尚未捕获/发布；挂载表缺失、挂载越界、失效/外部链接与取消反例通过；排除 userdata 路径保留 | 不实现逐子卷覆盖或恢复后的身份重建；正数配额子卷仍不可上线 |
| 其他 GPD 条目 | 无新正式通过 | 保留原需求和阻塞 |

相关 Runner 竞态回归通过（81.842 秒，Snapshot/Backup、手工及应用 PG 恢复点、运行限制/私有文件/受管实例）；随后停机计时和取消传播小修的定向回归通过（7.982 秒）。`go vet ./internal/runner` 通过。没有重跑整个 Runner 的已知非 Linux 首装分支，也没有据模拟 Docker CLI 宣称实机容器验收。第一次新增测试发现 macOS /var 路径别名和错误码断言问题，修正后复跑通过；原始失败及修复后日志一并保留在 `/tmp/gopeed-m6-*`。

完整 `docs:check-requirements` 的需求归属通过（35 份 / 1151 项），用例目录在 MAILACCESS-T-010/T-017/T-024/T-026/T-027/T-030 的实现摘要过期处失败；这些输入在独立邮件主题，未修改/重签。该门禁本轮不能报告通过。

### 未完成与下一动作

等待具体备份扩展选择后，再实现受管子卷的捕获/传输/恢复及对应新格式；没有把“继续”当作对尚未给出的高复杂度设计的确认。期间完成当前独立修复的真实 Btrfs 验证与文档门禁。hostd 限制调度、共享引擎吞吐、低水位保护和正式 UI/Provider/Docker 验收仍按 §10 阻塞；入口不提前放行。

本轮文档门禁：Module 生成一致性、需求/计划状态生成及 --check、165 份文档状态、空白检查均通过；文档构建通过（17.80 秒，仅既有 chunk 大小提示）。Gopeed 既有独立配置用例目录快照校验通过，未增加空壳 e2e。Linux arm64 测试制品交叉编译通过，SHA-256 `d9c08fb9476dbc3579022400051558c8865b98e4f275119b5eb2503cc70ae334`。原始制品首次未压缩上传过慢，主动停止并确认旧临时上传目录已清理；改传压缩的最终制品，未把中止的上传记录为内核测试通过。


ln 最终原生验证通过：固定 amd64 制品在新 512 MiB Btrfs 私有镜像中执行 `TestUserDataSnapshotCoverageNativeBtrfs`，0.12 秒，证实普通文件快照内容保持、嵌套下载子卷在捕获前拒绝，以及排除 userdata 仍可快照。原始日志 `/tmp/gopeed-m6-btrfs-native-compressed.log` SHA-256 `d18f7f5a639fc26ee1e0c9db94523bca636ac79638a055fbd5b2554f55f67974`。本次镜像无需启用 quota。事后只读检查确认新上传目录与临时镜像目录均不存在、无遗留挂载、原 /data 仍 quotas not enabled（检查命令最后的 qgroup show 因该预期状态退出 1）。未操作现有 Docker 容器。此结果只证明覆盖保护，不是逐子卷恢复或正式 Gopeed 验收。

## 12. 已确认的受管子卷覆盖实施

2026-11-03 用户明确选择“采用受管子卷覆盖方案”，保留四种备份模式，复用现有 snapshot/backup 与恢复事务，不新增服务。§11 中备份选择等待已解除；新格式、逐卷捕获/传输/恢复的高复杂度具体范围已确认，不再重复询问。下一步按已确认设计先建立冻结归属对应的覆盖清单、逐卷只读快照及完整性校验，再接传输/恢复/清理。尚未完成的入口不得接受新格式后忽略附加内容，也不得放行生产配额子卷。

## 13. 受管用途卷备份恢复候选与 Linux 四模式实测

2026-11-03 继续落实用户在 §12 确认的受管子卷覆盖方案。本轮增加的是既有平台与 snapshot/backup 的接线，无新服务、无第二份所有者数据库；没有接通生产 hostd 开通，也没有打开 Gopeed 下载门禁。正式验收保持 **0/54**。

### 已实现的候选

- 同一私有文件 registry 在登记用途卷恢复策略时升级 v2，保存来源 Module 和最后接受的额度；撤销 grant 保留策略与文件。登记方法只供已停写、核实实际子卷/额度的受信生命周期调用，目前没有普通请求/生产开通入口。平台元数据缺失仍拒绝认领；没有平台元数据的普通 private 目录按普通文件处理，不自动认领。
- snapshot/backup 只有携带受管卷才写 v2，普通目录保留 v1。覆盖清单绑定原 owner_anchor/storage_id/用途/额度，固定编号不使用物理 subvolume ID。userdata 父捕获保存同一归属记录，子卷在独立 user-volumes/<id>；未知卷、重复/越界/遗漏、归属或内容不符均拒绝。
- 所有父/子树冻结后可释放既有停写事务，再计算只读内容摘要；32 KiB 缓冲复用。摘要保留文件名和链接目标的原始字节，避免非法 UTF-8 在 JSON 编码时被替换而发生名称混淆。捕获取消不发布快照，并保留 context cancellation 分类。
- snapshot、send、send-file、copy 接上附加卷全量通道；send-file 另存流摘要/大小，接收后再核对原内容。活 copy 仍全程停写，父树只写空占位、内容独立传输，避免复制两份大文件；rsync 可用时保留其原 ACL/xattr/属主能力，无 rsync 的既有内置复制限制仍在。排除 userdata 同时排除附加卷，并投影元数据，不改原快照。
- 恢复先验证内容/归属，在相邻暂存区重建；Btrfs send 不传空占位，因此已核实归属的登记叶目录允许缺失或为空，现有非空内容拒绝覆盖。根据新目录的当前内核 ID 应用原配额后才替换 userdata；不启用全盘 quota、不恢复已撤销的 grant。非 Btrfs 正数额度拒绝，明确 0 可用目录恢复；中断保留原 restore guard。回收先处理本私有容器中的固定卷/流对象，未知对象不自动清理。
- 修复 securefs 的只读需求：归属查询使用与原来相同 owner/0600/单硬链接/路径核验的只读 FD，能够读取真正只读的快照；原有写入方法保留读写模式。备份校验拒绝覆盖记录后立即返回，不再从无效 ID 构造后续流路径。

摘要在捕获、传输核验、恢复核验各阶段读取内容，增加顺序磁盘 I/O；这里没有测大文件/多用户的 CPU 与耗时。捕获侧提供释放停写事务的时点，不表示真实 Gopeed 任务已经完成普通备份后的自动恢复：受管实例恢复、IAM/旧会话、实际下载进度、hostd 执行及低水位仍按原计划未验，不能把文件内核夹具扩成完整 Module 结论。

### 源码、制品与夹具

HEAD `feb3934a65ecfb66c6832bd8de9af2125412568e` 加工作树，Go `1.26.10 darwin/arm64`；Linux 执行为 amd64、内核 `5.15.0-198-generic`。23 个选择的实现/测试/构建输入按 §7 算法合并 SHA-256 为 `ee552963560525ca3c1417967a9f5f3c38faee36dc13d6b70584cf44057f8045`；明细 `/tmp/gopeed-m7-source-final-closed.json`。该清单不是整个并行脏树或所有传递构建输入的发布摘要。

最终执行的原生测试制品 SHA-256 为 `09886d01443f712a7aa57bca07e8ae411153a6b0f94aa9d5c2df47a119c8c90b`；arm64 交叉编译制品 `872c4eef8e1490dc54bd943451db923099ad328353f25236bb715de25253f4fa` 仅编译、未实机执行。为了减少上传，Go overlay 只排除无关测试文件，保留原生测试文件，并从原测试源机械提取 workspace seed 与字节名反例；不替换生产源码。overlay 和提取文件摘要均在清单内。完整构建也可按[夹具说明](../../../../test-env/fixtures/gopeed-btrfs/README.md)复现，不依赖这个构建优化。

Linux 执行基线之后仅给 backup_dest.go 的校验失败分支补了提前返回，避免无效记录参与后续路径构造；这部分经最终单元回归验证，未重传内核制品。其余选择的生产输入执行摘要为 `0da6b38b9bb958f4b7ff736f0abe10dc4045ebd83037fd3b78755b60da2faab9`，明细显式区分执行基线与最终源码，不把二者说成完全同一制品。

真实测试仅在新 root 私有 512 MiB 稀疏常规文件中格式化 Btrfs，独立挂载命名空间内开启这个新文件系统的 qgroup，使用 builtin 测试 deployment，不创建 Docker 容器或调用实际 Docker runtime。最终日志 `/tmp/gopeed-m7-btrfs-native-byte-final.log` SHA-256 `787b4b02ea77fefe4ae3913586cff3a225309f47c85d75bb1205fc8498b40c30`。事后只读确认 `/tmp/anas-gopeed-btrfs-nXJJE0` 与本轮上传目录均已清理、无遗留挂载，原 /data 仍 quotas not enabled；qgroup show 因该预期状态退出 1。没有操作现有 Docker 容器、网卡或防火墙，也没有加载 IFB。

[prepare-image.sh](../../../../test-env/fixtures/gopeed-btrfs/prepare-image.sh) 保存同一夹具操作与更严格的上传路径/参数校验，bash -n 通过；实际 SSH 执行的脚本和原始日志保留本机 /tmp/gopeed-m7-*，均非共享耐久验收档案。正式验收前仍需把完整实机证据放入约定的共享档案，不能据临时副本归档此计划。

### 按需求 ID 的结果与限制

| 需求 ID | 已观察 | 尚未覆盖的正式范围 |
| --- | --- | --- |
| GPD-R-025/R-046/R-047 | 用途卷取消授权后仍被捕获；四种真实模式恢复冻结时文件，后续源写入不影响结果；恢复不复活取消的 grant；缺失/额外/降级/篡改清单与内容、字节路径、取消反例通过 | 真实 Gopeed 用户任务库/凭据、IAM/旧会话、升级/中断、跨执行器 UID 与完整安装矩阵未验 |
| GPD-R-038/R-039/R-046 | 四模式恢复后按当前目录内核对象重建并读取 8 MiB 的实际 qgroup 上限；显式 0 的普通目录恢复有单元回归 | 生产 hostd 自动开通、下载/续传/后处理写入与大数据量未验；既有 M5 降低/写满内核基线不扩成 Module 通过 |
| GPD-R-020/R-048 | 只使用新私有镜像/受管清单路径；无效记录拒绝、旧读取器版本边界及回收候选有回归，原 /data 状态未变 | 正式宿主动作权限、真实 Docker/不同用户操作与其他业务保护矩阵未验 |
| 其他 GPD 条目 | 无新增正式结论 | 保持全部原要求，不缩小范围或重记通过 |

最终原生实验三项全部通过：异常字节名/链接摘要反例；未知子卷覆盖保护（0.08 秒）；已取消消费者用途卷四模式往返（合计 1.43 秒：snapshot 0.23、send 0.43、send-file 0.18、copy 0.50）。每种均核对原始文件（包括非 UTF-8 字节名）、实际 8 MiB 上限和撤销授权。数据很小且只有一个合成人员，不能推导容量、吞吐或多用户表现。

本轮失败已修复并保留历史：初次 SSH 上传超时，未开始该次内核测试；第一次实际捕获暴露归属读取错误请求写 FD，已改只读；第二次暴露 send 不携带空占位，已在验证归属后重建登记叶；开发机拒绝创建非法 UTF-8 名称，相关单元限定 Linux，最终在新 Btrfs 镜像执行原反例及实际往返通过。未将失败或跳过补记成通过。

| 检查 | 结果 |
| --- | --- |
| Runner 定向竞态回归（快照/备份/PG 恢复点/私有文件/受管实例/限制） | 修复过程中 95.104 秒通过；最终公共路径基线 80.522 秒通过。随后字节摘要/取消及拒绝记录后的返回补丁分别通过定向回归（6.429 / 5.520 秒），没有重跑已知非 Linux 完整首装分支 |
| Gopeed 全包、privatefiles、securefs、deployment 最终竞态回归 | 通过；全部本机临时 socket 和文件，没有据此宣称真实引擎验收 |
| securefs 全包、只读 FD 拒绝写/软硬链接与 privatefiles | 通过；真实只读快照读取也经 Linux 往返验证 |
| go vet 与共享构建上下文静态检查 | 通过；未构建或发布 Docker 镜像 |
| amd64/arm64 原生测试制品 | 交叉编译通过，只有 amd64 在 ln 执行 |
| 文档与仓库门禁 | Module 文档生成检查、需求覆盖及测试目录校验、需求/计划状态检查、文档状态检查、文档构建与 git diff --check 均通过；文档构建仅有既有大分块提示，不据此增加正式验收通过数 |

当前后续：连接已确认的 hostd 登记实例限制与平台开通，在开启入口前核验共享引擎带宽、网络和低水位。ln 的只读核查显示 IFB 未加载，但对应当前内核的 ifb.ko 存在；本轮不为此改全局模块状态。真实网络测试需要先准备该能力与专用隔离网络；M1 的选择器/存在性、仅影响本人更新、服务身份交付/轮换、原引擎制品和完整 Provider/Docker 验收等旧待办继续保留。


## 14. 首发升级目录登记（2026-11-04）

为解除Mail Access M5的全仓主升级目录阻塞，核对当前Gopeed为未发布`0.1.0-r1`、developing，最新`image-release/46-2`（commit `6171f59dce6c20516eef04b8ecbe1e4243f564c0`）不含该Module；按既有规则登记`gopeed-first-release-r1`、`reason: no_prior_release`。`go run ./cmd/check-upgrade-tests`通过（2产品、28模块、6套件、22条transition）。这是首发目录覆盖，不是安装／升级运行证据，不增加GPD任何需求通过数；正式验收仍0/54，M0—M6状态保持。

没有新增假旧版本、空执行脚本或通用升级框架，也未调用Docker／改动其他容器。额外全模块旧发布基线对照因Casdoor历史目录缺口失败，准确边界及耐久日志统一见[Mail Access收尾记录](../../../../dev-docs/plans/archived/mail-access.md#16-m5最后门禁解除与归档2026-11-04)；Gopeed首发缺旧版的事实由Git树和manifest独立核对。

本次M5站点门禁另修正两处Gopeed相关站内死链：technical资源接线及根私有文件页引用的计划均指向未发布源文档，改为现有GitHub源地址后重新生成Module文档；不改变资源行为或增加正式验收通过数。失败及重验日志保留在同一Mail Access收尾档案。


## 14. 2026-11-04：hostd 限额执行、启动核验与共享 BT 子集

### 已授权范围和当前阻塞

沿用既有 hostd、Compose、私有文件 registry、Btrfs 与受管子卷覆盖方案。本轮用户明确
同意加载 IFB 并作隔离测试，同时要求 ANAS 在管理员启用功能时检测宿主并提供准备入口。
没有安装/升级 ln 的 hostd，没有对现有 Docker 容器执行变更或改 /data 的挂载/配额。
IFB 已按授权加载且保留；仅新临时网络中创建了 IFB/HTB/veth，不配置宿主物理接口、
路由、防火墙或 NAT。常规检查/用户唤醒不加载模块，管理员准备不安装包或改启动加载配置。

新增的非 root peer 权限边界尚未确认，未实施。调用链已核实：hostd 的 0600 socket、
PeerPolicy 与客户端限制 root/root；Gopeed Hook、控制服务和当前私有文件实现要求非 root
workspace 属主。不能把 root 夹具的通过推导成非 root 安装可用。具体有限服务账号方案、
高复杂度评估、成本与暂缓自动唤醒的替代见[资源设计末节](../../docs/architecture/resources.md)。
已向用户提出这一新增特权范围的确认，不重复询问已确认的 hostd/Compose 路线。

### 已实现候选

- `runtime.limits.prepare`、`runtime.quota.apply`、`runtime.limits.check` 接入编译注册、
  原任务队列/release/审计/调用记录。管理员 API 只接收登记对象标识及预期 generation/
  限制摘要；owner/TLS、CSRF 与工作区校验复用原机制。没有路径、额度、接口、UID 或命令输入。
- hostd 读取活动 v4 冻结声明、服务映射、平台归属和 daemon 观察；写动作持原生命周期锁，
  核实全部登记写入者停止、当前实例及实际挂载。锁/活动记录/清单/env 改变拒绝。
- prepare 检查受管 ip/tc，必要时固定加载 IFB；仅准备自有共享上下行池和冻结个人类，
  停止实例没有 veth 时不编造接口。实机发现 IFB create 时 alias 被忽略，已改为新建后
  单独设置并回读。外部 ingress/clsact 过滤规则在替换任何规则前拒绝，不覆盖外部对象。
- quota.apply 通过授权 FD 修改/回读 qgroup，再原子更新原 registry 的恢复额度，保留
  非 root 属主/属组、0600、grant 与文件。正数仍需已准备/登记的独立子卷；不迁移内容、
  开启全盘 quota 或 rescan。0 的普通授权目录不需子卷策略，继续兼容其他文件系统。
- anasd start 已通过原队列的内部只读任务核验，并绑定冻结部署、本人实例 generation 和
  限制摘要；系统身份不能使用准备或配额写动作。结果不完整、旧 generation 或错摘要拒绝，
  不发 Compose start。现有 inspect/stop 保留。
- 目前只证明共享池、实际额度及瞬时剩余空间，尚无引擎 veth 附着、可信启动等待/放行、
  网络隔离和连续低水位证明。因此 `network_verified/ready` 仍 false，普通启动/代理继续
  关闭；Gopeed manifest 未提前切换到可上线 v4 布局。首开子卷、hostd systemd 的数据写权限
  与完整 Docker 安装 profile 也未验收。

### 真实 Linux 结果

1. 新 root 私有 512 MiB Btrfs 常规文件镜像，私有挂载/网络命名空间；真实 hostd 后端函数
   修改 4→8 MiB qgroup 并更新同一恢复记录，准备/回读共享池，验证旧 generation/旧限制
   摘要/运行写入者拒绝。核对普通目录明确 0，以及非 root UID 12345 文件归属的读取和
   原子策略更新。最终 `TestHostRuntimeLimitsNativePrivateBtrfs` 0.11 秒通过。
   service config 和 Docker 观察用固定私有 seam；这不是已安装 socket/systemd/Docker 验收。
2. 两个固定官方 Gopeed v1.9.3 进程，各有独立网络命名空间、任务库和下载副本；每人
   下载同一 32 MiB torrent，之后各一个真实 BT peer 取回完整文件，双方 SHA-256 一致。
   源端无节流 loopback 供给测得 **201.29 MiB/s**，明显高于测试共享池。

| 测量 | 共享上限 | 两人个人上限 | 应用 payload 窗口合计 | 结果 |
| --- | --- | --- | --- | --- |
| BT 下载 | 2 MiB/s | 1.5 / 0.75 MiB/s | 2.062 MiB/s，12.012 秒 | 通过夹具 8% 窗口阈值；源端发送计数含 TCP 缓冲/突发，不能当成瞬时线速 |
| 做种上传 | 1 MiB/s | 0.75 / 0.5 MiB/s | 0.953 MiB/s，15.015 秒 | 真实接收 peer payload；两份完整文件摘要通过 |

测量跳过初始 2 秒，同时从 rtnetlink 回读实际 HTB rate/ceil，并核对双向重定向。
额外放入外部过滤规则，确认 ApplyNetwork 拒绝且原共享池不变。不是仅看配置或 Gopeed
自报速度，也不是把每人各套一个“全局”上限。没有测 UDP/uTP、公网 swarm、多用户规模、
IFB/hostd 的资源开销、限制失效后的持续运行保护或补丁版 UI；这些不记为通过。

### 源码、制品和证据

HEAD `feb3934a65ecfb66c6832bd8de9af2125412568e` 加并行脏树，Go `1.26.10 darwin/arm64`；ln Linux amd64 内核
`5.15.0-198-generic`。按“排序路径 + NUL + 单文件 SHA-256 + LF”合并的 38 个选择输入
摘要为 `b6c3fbdb540e9ba89f4b0fff0860ae89fdc2b18cb0807f72c88eee95568cdd99`，明细 `/tmp/gopeed-m8-source-baseline.json`；不是整个工作树或所有传递构建
输入的发布摘要。

- Linux amd64 hostd 后端测试制品 `0b4496e99823fed0194bc6b47cbea8ef4201b0c1cb8e0b2672b11909eed2e8e8`；最终原生日志 `6e9d056505b0ba9c8b2afa136eb76c937b73411ddf07cf2de377cd220431ed1a`。
- arm64 同一后端交叉编译 `0229ed71dff646de9aa60438f6947c5850400f6756da440e83cd43feeac93ce8`，未在 arm64 实机执行。
- 共享网络测试制品 `0738c21dbd9bc639e9e2f507a613164f8e3fc60e99242ff18135fe4e24211c4c`；归档 `bd75e3364b5cc633ffc8e8f19288549eab1c8df0d72e3bbd30a2139222bd79cb`。
  网络制品在追加只读 `CheckNetworkTools` 探测之前构建，规则/包转发路径未再修改；宿主
  原生制品包含该探测，分开记录，不把两个制品说成完全相同的源码快照。
- 最终 BT 原始日志 `1aff41c722d5c24ac77b578f6c7c658822910f8da379d7d0710723f65bf89a81`，结果 JSON `5375ac5720b9643bc94dabe2ce032b1fca768f371790d24041ddfcf695620f30`，清理收据 `105587230f0553b3dd6b4c480463db49e8ca85155335af987021000edef51ffc`。
- 本机证据 `/tmp/gopeed-m8-*`；远端 root 私有
  `/tmp/anas-gpd-bandwidth-evidence-s0qtb5ol/{run.log,result.json,receipt.json}`。
  已按源端 SHA 核对取回副本。原始文件都在 Git 外，/tmp 也不是共享耐久发布档案，正式
  归档前仍须移入约定档案。

最终 BT 执行目录 `/tmp/anas-gpd-bandwidth-7p9b8v_4`、Btrfs 镜像目录
`/tmp/anas-gopeed-btrfs-5enKzT` 已移除，无遗留挂载；宿主接口前后完全一致。事后只读
`btrfs qgroup show --raw /data` 仍报 quotas not enabled（预期 exit 1），没有改变原状态。
IFB 是唯一已授权保留的宿主模块状态改变；没有安装服务、修改现有 Docker 对象或操作
物理接口。原制品目录未改。

开发过程保留失败：macOS tar 附加条目被夹具拒绝；IFB alias 未保留导致首次内核拒绝；
源供给探针因小窗口/Nagle 不足而拒绝，后改显式 TCP_NODELAY 和流水线并实测超额供给；
SSH 中断一度丢失最终 stdout，已以 root 私有日志/结果/清理收据独立保存后重跑成功。
早期 bind 被本机执行限制拒绝的回归已在允许临时端口的环境重跑。新备份复制函数的
子进程目录门禁遗漏已核对真实调用仅在 backup CLI/interactive，补入同一既有终端路径
清单；没有放宽 daemon 请求路径。

### 按需求 ID 的结论

| 需求 ID | 本轮已观察的子集 | 仍阻止正式完成的部分 |
| --- | --- | --- |
| GPD-R-020/R-039/R-048 | 固定 hostd 动作、选择器/摘要/代际、owner/API 与外部规则拒绝；原内核对象未误改 | 非 root 服务账号权限待确认，实际安装/激活、旧版升级和其他业务保护矩阵未验 |
| GPD-R-033/R-034/R-037 | 双人真实 TCP BT 共享池下载、做种上传、个人类、超额源供给、完整文件摘要 | Docker veth 和启动放行、UDP/uTP、其他组合及正式误差/计量矩阵未验 |
| GPD-R-035 | 未就绪/旧证明拒绝启动，系统身份不能执行写动作 | 运行中后端失效、持久恢复与实际后台任务保护未验 |
| GPD-R-038/R-040/R-041 | 新镜像额度修改/回读与原策略原子更新、运行中写入者拒绝；M5 既有写满基线保留 | 首开子卷、真正 Gopeed 写满/扩容续传、其他文件系统矩阵未验 |
| GPD-R-044 | FD 瞬时可用空间观察 | 连续写入保护未实施，不能靠该观察声称通过 |
| 其余条目 | 不增加结论 | 保持全部原判据和待办 |

正式通过数保持 **0/54**，全部里程碑仍未完成。下一步需先确认有限非 root peer 方案，
再完成该安装权限边界与数据写权限；随后接上新引擎 veth 的启动等待/受限放行、网络隔离
与连续空间保护，才能开始真正 Module/Provider/Docker 的完整验收。

### 本轮检查汇总

- hostaction、jobexecutor、privatefiles、runtimequota、runtimelimits、anasd 与 HTTP API
  的相关全包竞态回归通过；HTTP API 的新路由、owner/选择器边界、OpenAPI 和安全清单
  已同步。anas-hostd 可执行程序回归通过。
- Runner 定向竞态回归通过（17.864 秒），包括真实工作区冻结制品路径下不完整/旧代际
  宿主证明拒绝 start。未运行已知依赖 Linux 环境的完整 Runner 安装矩阵。
- go vet、模块文档生成检查、需求覆盖/测试目录、需求/计划状态、文档状态检查及
  文档构建通过（17.54 秒；仅既有大分块提示）。git diff --check、Python 编译及
  Btrfs 夹具 bash -n 通过。没有构建/发布 Gopeed Docker 镜像，也没有把这些检查
  计为正式 Module/Provider 验收。

本轮上传归档与 `/tmp/anas-gopeed-btrfs-upload-M8h4Q2` 已清理；远端证据目录按上文保留。

## 15. 固定非 root 服务账号接线与内核身份验证

2026-11-04 用户明确选择“采用固定服务账号的有限权限扩展”。§14 的新增权限等待已解除，
高复杂度范围沿用确认：复用 hostd、固定 socket、原任务队列与调用记录，不增加助手、服务、
Docker socket 挂载、任意身份参数或文件归属数据库。本轮没有安装或重启 ln 服务，没有修改
现有 Docker 容器、账号、宿主网卡、防火墙、原挂载或配额；也没有重新加载/卸载 IFB。

### 已接线候选

- 安装策略 v3 保留 root-only；显式 v4 绑定一个非 root 服务 UID/主 GID，策略 root:主组
  0640、socket root:主组 0660。激活与客户端核验 root 所有的可信祖先、单链接、内容和
  元数据，执行中复核固定策略。客户端仍要求固定 PID 1 socket，不接受自选地址。
- 内核 peer 同时匹配 UID/主 GID；同组其他 UID 和附加组不能授予权限。非 root 只允许
  三个 runtime 动作及受限 invocation 查询，既有 Incus 计划/确认/安装/同步均继续 root-only。
  权限属于固定服务账号，其同 UID 进程共享权限；不声称按进程名鉴别 anasd。
- runtime 工作区绑定 root 配置登记和实际目录属主；写检查点复核登记、目录 inode/属主、
  安装策略和冻结制品。查询沿用原 root 私有 ledger 的 peer/action/workspace，拒绝其他
  身份、root 动作、不带范围的旧记录及撤销登记后的结果查询；不暴露终态正文。
- 非 root anasd 使用 runtime-only 队列和管理路由，不消费旧 root 作业，不打开 root
  confirmation store，不启动 Incus 同步触发器。普通服务 token 不获得管理员 API 或 socket。
- 安装器新增 `ANAS_RUNTIME_SERVICE_USER`，只选择已存在的专用账号；默认仍 root。
  升级省略变量会保留登记，账号消失/主组改变/更换身份/未知策略/非空状态归属冲突在
  覆盖程序前拒绝。仅调整控制状态目录自身，不递归 chown，不添加 Docker 组。现有
  console_store 路径须匹配检查参数。root hostd 可读取同一 root-owned 0640 服务配置。

### 本轮测试基线与证据

基线为 `feb3934a65ecfb66c6832bd8de9af2125412568e` 加现有脏工作树；与本轮相关的
52 个源码/测试/夹具文件逐项摘要保存于 `/tmp/gopeed-m9-source-baseline.json`，排序后
`<sha256>  <path>\n` 汇总 SHA-256 为
`9f0fd7d646d6325f7aa9c49d419cd012a19914254d1be0d74385fa77c3dfcdbb`。
这是选定文件基线，不是整个脏树或正式发布包摘要。

Linux amd64 hostaction 测试制品 SHA-256：
`cd4dbf6e787a8f506bb53cb04d4f9e300c3ad7549c7254cd1f0fd28469a58b06`；
arm64 仅交叉编译，SHA-256：
`bf1166666e0716d3920ca08055461d1b1e2f2466fa9ecc51b4d2b7cec8b47d03`。
anasd/hostd 的 Linux amd64 开发制品编译通过；它们不是可启用边界的正式 version/commit
发行包。编译有受限 Go 缓存元数据写入提示，但退出成功，未安装这些程序。

ln 最终原生回归 **16 个顶层测试通过**，含真实 UID 12345/主 GID 12346 子进程的
SO_PEERCRED、root 所有策略/0660 socket、已登记本人 runtime 调用及本人结果查询。
实际拒绝同组其他 UID、主组不符、Incus 动作、root 记录查询、外工作区属主、撤销登记、
非法记录选择器、策略可写及 socket 放宽。专属测试耗时 0.08 秒；旧 v3/激活/ledger 回归
同时通过。可复用测试在 `internal/hostaction/runtime_peer_native_linux_test.go`。

**实测限制**：使用私有根目录的 activation 测试接法，未安装真正 PID 1/systemd socket。
工作区登记读取与 runtime 执行使用测试替身；实际 workspace 属主检查函数也执行了拒绝
验证，但本轮不证明非 root 服务已能端到端设置内核配额/流量规则。内核后端与共享 TCP BT
仍引用 §14 的独立真实证据。未新测 UDP/uTP，也未把这些子集累计成正式需求通过。

原始最终日志为本机 `/tmp/gopeed-m9-native-final.log`，远端 root 私有
`/tmp/anas-gopeed-peer-evidence-kG1HXn/result.log`，远端日志 SHA-256：
`37837c26808ec88f230508909a9fb00236622b3a83dabcc0da15f4a2d902023f`。
原执行目录 `/tmp/anas-gopeed-peer-daKogM` 与上传目录
`/tmp/anas-gopeed-peer-upload-zNuAp0` 均已清理并复查；证据目录保留。/tmp 不是共享耐久
归档，正式验收前仍需按项目证据保留策略归档。

本机相关包竞态回归、go vet、安装器脚本测试通过。安装器测试模拟 systemctl、id、chown
与元数据，不算实装；验证 root 默认、非空状态拒绝、有限账号渲染、身份保留与未知策略
拒绝。日志 `/tmp/gopeed-m9-{race-final,vet-final,install}.log`。初次普通本机测试因禁止
监听 socket 失败，授予测试所需权限后重跑通过；原生夹具两次断言分别调整为保留拒绝
分类、识别执行失败终态后，最终完整重跑通过。原始日志和重试未进入 Git。

文档生成检查、需求覆盖/测试目录、需求与计划状态、文档状态检查均通过；索引已重新
生成。文档构建通过（19.35 秒，仅既有大分块提示），git diff --check、sh/bash 语法检查
通过。没有运行完整 Runner/Provider/Docker 安装矩阵、没有构建或发布 Gopeed 镜像，
也没有重复修改前轮已实测的 BT 整形路径。

### 需求结论与后续

| 需求 | 本轮证据 | 尚未满足 |
| --- | --- | --- |
| GPD-R-020 / HOSTACT-R-002 | 固定内核身份、动作限制、本人工作区及结果范围；旧 root 子集保持 | 实际安装的非 root anasd→PID 1→hostd→Docker/内核执行未验 |
| GPD-R-039 | 身份/属主/登记不符拒绝；无静默降级 | 正式非 root 开通子卷及宿主写权限未验 |
| GPD-R-048 | 安装器拒绝隐式身份迁移并保留登记；不触碰 ln 既有业务 | 旧正式版本升级、恢复与完整 Docker profile 未验 |
| GPD-R-035 / R-038 / R-041 | §14 的内核配额与共享 TCP BT 子集继续有效，本轮未改整形算法 | UDP/uTP、启动 veth 绑定、网络隔离和连续空间保护未验 |

正式通过数继续 **0/54**，没有完成或归档任何尚有失败/未执行条件的里程碑。下一步继续
已确认方案：完成 hostd 的精确工作区写路径、首开子卷与启动等待/受限放行，再接网络
隔离和连续低水位保护；完整 systemd/Module/Provider/Docker 验收仍需独立隔离环境。

## 16. 写路径、子卷开通与启动/连续空间保护候选

2026-11-05 沿用已确认的 hostd、固定服务账号、Compose 与 Btrfs 路线实施；没有安装或重启 ln 的 hostd/anasd，没有调用 Docker 修改既有容器。测试仅使用新建镜像、私有网络/挂载/PID 命名空间，以及一个测试后自动回收的临时 systemd unit。IFB 沿用前轮已获准加载的状态，未卸载。

### 设计收敛与本轮实现

- root 配置新增 `workspaces[].runtime_private_files` 精确登记私有根；`anas-hostd --runtime-write-profile` 只渲染配置，不安装、不重载。工作区只读绑定保留真实 inode/属主，私有根可写，其他 Home 仍隐藏，不开放整个工作区写权限。
- 管理员正数配额准备可将已登记的空用途目录转换为 Btrfs 子卷。不迁移非空目录、不认领未知子卷、不启用宿主全局配额。原 registry v2 内先写 `preparing` 恢复意图，完成创建、内核限额回读与属主权限恢复后再就绪；准备中的普通访问与备份枚举均拒绝。继续使用原锁与原子替换，没有第二套人员/目录记录。
- Gopeed Hook 输出 v4 限制声明，新增同镜像 PID 1 门控。引擎启动前等待 root 对真实 PID/UID、generation、限制摘要、配额、共享池与实际 veth 的核验和放行；失败停止本人实例。服务账号只能读状态，不能放行；普通请求读取本次启动证明，不新建宿主任务。门控与引擎共用个人容器资源额度。
- 本地每 100 毫秒通过已打开目录读取真实可用空间；低于阈值或不可读取时暂停本 PID 命名空间的负载，包含另建进程组的后代。空间恢复且本次启动仍获准时继续；明确撤销则保持暂停。正常停止给引擎有限退出时间，文件不删除。这是有采样间隔的空间保护，不能宣称物理空间硬预留。
- **撤回原先两秒续期、十秒到期的门控设计。** 用户询问记录来源和两秒原因后，核实该频率只是实现自行选择，内核 tc/qgroup 和本地空间检查不需要续期。当前改为启动时核验、后台每分钟巡检；ANAS 重启/短暂 RPC 不可用不单独撤销已安装的内核限制和本地保护。确认实际限制异常可撤销本人启动证明，异常任务不触发他人重建。
- 用户已明确同意“采用有界保留，仅清理过期守护任务”。只删除 `system:anasd` 的 `runtime.instance.guard` 已确认终态记录，完成后至少保留一小时；普通任务、排队/执行中、未知结果、失去容纳边界和待补偿记录均保留。删除前写安全审计，原 journal/原子压缩负责一致性，重开与时钟回退有保护。安全审计本身不在本次删除范围；旧程序不能混写新增 journal 格式。名义巡检量由每用户每天约 43,200 降为约 1,440 条，不是 ln 已产生的记录统计。

### 源码和隔离测试基线

HEAD 为 `feb3934a65ecfb66c6832bd8de9af2125412568e` 加现有脏工作树。选定 138 个源码/测试/构建输入的逐项摘要保存于 `/tmp/gopeed-m10-source-baseline.json`，排序后 `<sha256>  <path>\n` 汇总 SHA-256：`114b9083161725321dbc26a0bfedc6d5e1a1335438a9d1f83f2d949214870d2d`。这是选定输入，不是整棵脏树或正式镜像摘要。原生宿主为 ln Linux `5.15.0-198-generic`、x86_64；没有运行 arm64 原生测试。

| Linux amd64 测试制品 | SHA-256 | 最终结果/日志 |
| --- | --- | --- |
| privatefiles | `ef42e752216822f1ecbc723bd304c09edf65f5615764353031d0ff00da179c74` | 全部 10 个开通中断点恢复、非空拒绝、准备中访问/备份拒绝、真实 8 MiB 限额与非 root 属主回读；0.44 秒，`/tmp/gopeed-m10-volume-native.log` |
| runtimeguard | `5221a1e9240228e819b4dbc747d4d36a6422b10430b192d42120143490f2a685` | 三个顶层测试通过，私有 PID 1/16 MiB tmpfs、放行前无写入、同 UID 只读拒绝放行、无续期仍工作、真实低水位暂停/恢复、显式撤销及后代进程暂停；2.63 秒，`/tmp/gopeed-m10-guard-native-final.log` |
| runtimelimits | `bc8a2a272f32b3bd2d22801c3b68cc7c1a1d8174562c8c7e331f9665993f665e` | 私有网络真实 peer 索引、公共 TCP/UDP 可达、私网/宿主目标拒绝、外来过滤器拒绝且共享池保留；2.42 秒，`/tmp/gopeed-m10-network-native-final.log` |
| hostaction | `1abadb0a02b90c7410a1e6352f9b463d56a352d49d888379b75a1d9489ad4680` | 独立 Btrfs 镜像内真实门控 socket + IFB/隔离回读与绑定代际放行；0.58 秒，`/tmp/gopeed-m10-host-guard-native-final.log` |

临时 systemd 测试实际验证隐藏 Home 下工作区元数据仍可读且属主 UID 12345 不变、只有登记私有根可写、兄弟 Home 隐藏。日志 `/tmp/gopeed-m10-systemd-profile.log`；临时目录 `/home/anas-gopeed-profile-TCq1NB` 和对应 unit 已清理。最终网络、门控、后端、首开夹具目录均复查不存在；未触碰既有挂载。实际 systemd 测试不是安装 hostd socket/服务的端到端验证。

**证据边界**：组合 hostaction 测试的 Docker 元数据、cgroup→veth 查找为测试替身，负载不是完整 Gopeed。另一个网络夹具验证了真实 peer 索引，但不能把两者拼成真实 Docker 通过。目前候选过滤规则阻断私有地址与宿主地址，LAN 下载可达性和最终网络策略尚未定案，不能将该行为视作已确认的产品限制或完整隔离验收。共享真实 TCP BT 沿用 §14 的独立证据，本轮不宣称新测真实 BT/uTP。

### 本机验证与未完成项

相关 consolejobs、hostaction、jobexecutor、consoleconfig、privatefiles、runtimequota、runtimelimits、Gopeed、anasd、hostd、HTTP API 全包竞态回归通过；consolejobs 耗时 73.483 秒。新增记录保留测试验证一小时窗口、审计失败不删、未知/补偿/普通任务保留、压缩/重开与时钟回退。Runner 定向回归通过（11.844 秒），包含新代际放行失败只停本人、运行中 inspect 不创建宿主任务；未运行完整 Linux 安装矩阵。`go vet` 与 Linux arm64 的 anasd/hostd/Gopeed service/guard 编译通过；arm64 没有实机运行。Gopeed 缩减共享构建上下文的双架构离线检查通过（5.047 秒），不等于完整镜像构建。

初次子集回归曾因测试结果缺少合法正文、编译接线与本机 socket 权限失败；已修复并重跑。原生网络测试暴露内核 matchall 重复替换失败，已改为精确回读后复用已有归属规则；长工作区 Unix socket 曾超长，已改用 FD 路径并核验真实 peer，最终重跑通过。原始失败与最终日志留在 Git 外，不以最终通过覆盖测试边界。

| 需求 | 本轮观察到的证据 | 正式验收剩余 |
| --- | --- | --- |
| GPD-R-020 / R-022 | 精确写路径、真实 UID/内核 peer、root-only 放行、旧代际拒绝与本人停止 | 已安装非 root anasd→hostd→真实 Docker 全链路；最终网络可达/隔离策略 |
| GPD-R-038 / R-039 | 已授权空目录开通、真实硬限额回读、各中断点恢复、不支持/非空拒绝 | 真正 Gopeed 并发、续传、后处理与完整备份恢复组合 |
| GPD-R-035 / R-044 | 等待放行、实际规则回读，本地真实空间不足暂停和恢复，无心跳依赖 | 真实 Gopeed/Docker 启动与重启、uTP/IPv6、空间故障用户展示及资源开销 |
| GPD-R-048 | 中断恢复与定向实例停止测试、既有容器未修改 | 正式新装、重复 apply、旧版升级、恢复与完整镜像 digest |

正式通过数仍为 **0/54**，没有完成任何仍含未执行判据的里程碑。后续先完成新隔离运行时的真实 Gopeed 镜像/容器验证与最终网络策略，再按需求矩阵执行 Provider、协议、恢复及容量验收；禁止用现有 ln 业务容器补验。

需求覆盖/测试目录、需求状态、计划状态、文档状态和 Module 文档生成检查均通过；相关索引已重新生成。版本化文档构建通过（最后一版 17.22 秒，仅既有大分块提示），`git diff --check` 通过。没有构建、发布或部署完整 Gopeed Docker 镜像。

本轮最终日志、失败重试与选定源码摘要共 45 个文件保存在本机 `/tmp/gopeed-m10-evidence.tar.gz`，并复制到 ln root 私有 `/tmp/anas-gopeed-runtime-evidence-KQw8xl/result.tar.gz`；两处包 SHA-256 为 `7207a9efb25e8122bb10282d73e2c2d0f198c45559e59ff292c7d726b2f408b4`。远端目录 0700、证据包 0600；本轮上传目录 `/tmp/anas-gopeed-m10-upload-4FE85o` 已清理。该 `/tmp` 副本不是共享耐久归档，正式验收前仍须按证据保留策略转存；原始日志没有写入 Git。


## 17. 运行期开销复审：尚需精简，未实施整改

2026-11-05 用户明确不能接受两秒核验，要求检查其他不必要开销。对 §16 撤回两秒续期后的 138 项选定输入逐项复核，摘要未变。独立[设计开销审查](../../../../dev-docs/reviews/2026-11-05-gopeed-runtime-overhead.md)发现 7 项：禁用用户每秒重复检查且 check 作业不在守护清理范围；网页请求重复两次实例检查；一分钟巡检仍走完整放行动作并保留另一套较长期 ledger/审计；五秒空闲观察、五秒进程探针和 PID 1 内 100ms/250ms/1s 周期缺少合适的成本/时限依据。单纯降低原两秒频率不足以解决问题。

更正 §16 的过宽表述：门控证明本身在内存，但普通请求实际还会走 anasd、制品校验、Docker/Compose 与同步审计，不能称请求只查内存。定向 overlay 复核每次 inspect 有 5 次命令调用和 2 次审计回调；已就绪 Acquire 20 次仍 inspect 20 次；已停止用户 Revoke 20 次仍 inspect 20 次；有在途响应的空闲判断 20 次仍观测引擎 20 次。计数通过，**这些结果证实了待修问题，并非整改或容量验收通过**。原始日志和摘要、具体定位与建议在上述审查中维护，不重复创建验收报告。

本轮只写审查、索引与此计划说明，未改产品源码，也未连接 ln 或修改任何容器。正式进度继续 0/54。下一步先整改每秒禁用循环和请求双重宿主检查，再处理无意义周期作业与重复探针；空间保护频率需按明确余量/检测时限及实测成本决定，不可随意放宽既有 GPD-R-044。安全边界、撤权、内核限额及真实空闲语义保持；不以新增服务或框架解决过度轮询。

## 18. 少主动检查与原生能力复用复核（设计讨论，未改实现）

2026-11-05 用户提出“尽量不做主动检查”，并询问中间层 UI、Gopeed 原生限额及私有/公共目录。后续精简遵循该约束：优先按真实请求/状态变更处理，成功停止不再重复处理；启动/配置变更/恢复保留必要核验，不把固定高频巡检当作默认实现。本节未修改需求矩阵，尤其不将 GPD-R-044 的提前低水位保护偷换为磁盘写满才报错，也未确认新的事件协调组件。

本轮重新读取固定上游 `a5cd53f94c18ac65add684b1113fa5f0b47cc4da` 源码。`pkg/base/model.go` 提供 `maxRunning`；HTTP config 提供 connections；BT config 提供 seedKeep/seedRatio/seedTime。固定版 HTTP/BT 配置及 fetcher 未提供可直接复用的统一上下行速率配置，没有下载目录硬配额或多个进程共用总带宽池。任务并发应优先复用原生执行，但当前 Hook 只生成 storageDir/whiteDownloadDirs/apiToken，尚未把 max_running_tasks 写入真正引擎配置/API；这是 GPD-R-028 的已有接线缺口，不能把策略字段存在当成已执行。核对来源：[通用配置](https://github.com/GopeedLab/gopeed/blob/a5cd53f94c18ac65add684b1113fa5f0b47cc4da/pkg/base/model.go)、[HTTP 配置](https://github.com/GopeedLab/gopeed/blob/a5cd53f94c18ac65add684b1113fa5f0b47cc4da/internal/protocol/http/config.go)、[BT 配置](https://github.com/GopeedLab/gopeed/blob/a5cd53f94c18ac65add684b1113fa5f0b47cc4da/internal/protocol/bt/config.go)。本轮是源码核对，没有新跑原生功能验收。

原生 Webhook 只发送 DOWNLOAD_DONE/DOWNLOAD_ERROR，并不完整覆盖开始、暂停、BT 做种结束和后处理生命周期；未验证可靠传递。不能直接据此承诺无轮询的真实空闲判断。[固定版 Webhook](https://github.com/GopeedLab/gopeed/blob/a5cd53f94c18ac65add684b1113fa5f0b47cc4da/pkg/download/webhook.go)。需要在精简方案中明确缺失事件怎样处理，不能假报空闲或增加全量高频进度上报。

当前中间层没有独立下载 Web UI，只有 OIDC/会话、代理、实例控制及少量 JSON 接口；形态是用户登录后代理官方 UI。ANAS 已有通用 Module 配置页，不等于 Gopeed 专属用户/空间管理页面已经完成。完整官方 UI 镜像与登录组合仍待验收。

当前仅授权并挂载本人私有 downloads 和独立 state，私有归属使用 anchor→storage_id；各引擎实际沿用工作区服务 UID/GID，不是每用户一个宿主 Linux UID。0700 保护其他宿主身份，跨用户隔离依赖独立容器挂载和入口按登录主体选择后端。Gopeed 没有接公共目录；Samba 既有 Home/Share 是另一套访问路径，不自动与 Gopeed 私有文件区互通。公共目录若后续接入，建议复用既有共享授权，默认不挂载、明确授权后按需只读；向公共区下载、覆盖/删除和配额归属是尚未确认的新产品范围，不直接将全体实例挂同一可写目录。

本轮仅补本节讨论记录，未实施功能或改变权限，未操作 ln。下一步将现有已确认范围精简为可审阅方案，优先补原生并发接线并删除无意义重复观测；共享限速/文件系统硬配额仍由已有内核后端执行，不需要为维持限制周期续期。


## 19. 按需核验与精简实现（内部候选）

2026-11-05 用户明确要求“精简实现”，继续以不修改 ln 既有容器为边界。沿用现有服务、队列、hostd 和身份/私有目录方案，没有新增服务、数据库、持久调度表或上游源码补丁。本轮没有启用公共挂载；公共目录可以挂，当前首版私有范围不等于技术禁止。共享只读/共同读写和分人覆盖删除权限需要不同授权语义，现有同 UID Gopeed 不会自动继承浏览器的 AD/Samba 权限，未替用户选择共同可写。

### 实现与剩余主动观测

- 撤权提交到原状态后通知现有 worker；停止确认后等待新事件，不再每秒遍历禁用人员。只有尚未确认的失败退避重试，旧确认不能覆盖新 cutoff；重启读取原 pending。
- 生命周期复用本次已核验的 generation；稳定请求仍验证会话/准入、登记在途响应，但不调用 anasd/Docker。实际代理连接失败或未知启停才失效并核对，不盲目重放旧变更。启动、策略变更与恢复仍核验内核限额、归属、制品与代际。
- 保留按用户请求触发的本人门控诊断以报告低水位；`ReadStatus` 仅核验固定服务 UID，不授予启动权限。只有 hostd 的 root `Exchange` 继续核验实际 PID/UID 并放行。诊断与可信启动证明分开，未知状态仍拒绝转发，低水位不反复触发整套宿主检查。
- 删除逐用户分钟 inventory/完整放行任务及其 Runner 入口。anasd 仅每小时清理原存储中已完成至少一小时的内部 guard 历史，无实例查询、核验或修复。普通 inspect 不再创建停止实例的配额检查作业，也不写 admitted/observed 动作审计；变更继续审计，旧安全审计不删除。
- 空闲使用候选截止时间定时器。活跃响应等待 Close 通知，静默未到期不读引擎；到期才读真实 Work，忙/未知再等一个配置空闲窗口。无可判断的扩展/做种仍保留，未假报闲置。
- 删除逐用户 Docker 五秒健康进程、镜像内 engine-health 二进制及未使用源码；共享入口原有存活探针仍在。唤醒有界退避等待原生 API，受管应用并回读 maxRunning、/downloads 默认目录，保留 protocolConfig 等完整配置。浏览器写配置继续拒绝，原任务暂停语义没有改成自动继续。
- PID 1 取消通过关闭 socket 唤醒，孤儿回收由 SIGCHLD 触发；去掉 250ms Accept 超时和每秒 /proc 扫描。**100ms fstatfs 空间采样保留**：GPD-R-044 仍要求运行中提前低水位保护，尚无依据直接删除或任意放宽频率。该项成本/时限论证仍待完成，不能声称零轮询或七项审查全部完成。

### 本轮验证与结论

新增回归验证 32 次稳定请求不增加 inspect/prepare/start、实际失败仅核对原 generation、20 次已停止重复撤权不增加运行时动作；认证持久 pending 唤醒、成功后超过原一秒周期不再读取待办、新事件及时唤醒；空闲请求和在途响应零引擎读取、忙工作等待完整窗口；原生配置保存其他设置、只改管理员字段、拒绝未生效回读。旧撤权、容量、未知结果、健康等待与失败重试回归保持。只读 inspect 审计断言同步为零，写操作仍有前后审计。

本机 Gopeed 全包及 anasd/hostd/hostaction/jobexecutor/HTTP API 相关竞态回归通过；Runner 受管实例/限制/私有文件定向回归通过（11.667 秒）。最终控制条件调整后的 control/client 定向竞态回归通过；共享缩减上下文双架构离线检查通过（5.409 秒），go vet 通过，Linux arm64 仅编译、没有原生运行。

ln Linux 5.15 的新 16MiB tmpfs/私有 PID 命名空间原生测试通过（2.62 秒）：放行前无写入、真实 PID peer、固定 UID 只读诊断/错误 UID 拒绝、非 root 不能放行、无续期依赖、明确撤销、空间不足暂停及恢复、进度保留。原生制品 SHA-256 `c6d9b83f231a9bdea5d21a8de33e6418b2f3f0dc8b9ea6ecfa55f2edb21af33a`；日志 `/tmp/gopeed-simplify-native.log`。负载为夹具，不是真实 Gopeed/Docker，不证明新 UI/镜像/网络策略与容量验收完成。

最初回归曾因测试监听权限、改动编译接线、旧测试固定等待“立即做 idle 观察”的条件失败/等待；已补齐符合新活动窗口的场景并重跑。两个旧测试等待进程已定向停止，没有留下常驻测试进程；最终测试使用显式超时。原始日志留在 Git 外。

| 需求 | 本轮结果 | 仍需正式验证 |
| --- | --- | --- |
| GPD-R-009 / R-014 / R-018 | 事件通知/停止确认、代际失效及未知结果回归通过 | 真实 Provider、Docker 中断及撤权时限 |
| GPD-R-015 / R-016 | 静默与在途活动先判定、真实忙/未知工作保留 | 真实 BT 做种/后处理结束与完整空闲过程 |
| GPD-R-028 / R-030 | 原生 maxRunning 配置应用、回读与浏览器写拒绝候选 | 固定 Gopeed 真正任务并发与旁路负向验证 |
| GPD-R-035 / R-044 | 启动授权不降级、诊断非授权及空间保护原生子集通过 | 完整 HTTP/BT 限额、空间 UI、100ms 采样成本/时限 |

正式通过数仍 **0/54**；未完成或归档含未执行条件的里程碑。下一步完成真实 Gopeed/镜像组合、最终网络策略与空间采样论证；公共目录实际接入另按清晰授权范围处理，不为精简改现有 Share 权限。

本轮补充核对上游 cmd/web/flags.go 与 cmd/server.go：原生 downloadConfig 仅在 FirstLoad 时合并。因此 Hook 同时生成首次并发/目录初始化，API 用于唤醒检查/回读；**已有 Bolt 状态恢复后降低并发的严格上限尚未证明**，不能用 API 回读替代启动恢复时序验收。该问题继续阻止 GPD-R-028 正式通过，未扩大上游补丁或静默降低标准。

最终选定源码基线为原 HEAD 加脏树的 139 个输入，逐项摘要在 `/tmp/gopeed-simplify-source-baseline.json`，排序后 `<sha256>  <path>\n` 汇总 SHA-256 为 `99ec29f75fc745e0626ccf66a833b6eddedfe5b4f9c405fedc82e58fa23d09f0`；相对 M10 删除 `internal/runner/runtime_guard.go` 与未使用的 `modules/gopeed/engine/health/main.go`。这是选定输入摘要，不是完整脏树、发布包或镜像 digest。最终控制/原生就绪/Hook 的定向竞态回归通过；Linux arm64 控制服务、hostd/anasd、guard 与 Hook 编译通过，但没有 arm64 原生运行。

需求覆盖、需求/计划状态、文档状态及 Module 文档生成检查通过，索引已重新生成；版本化文档构建通过（最后一版 17.24 秒，仅既有大分块提示），`git diff --check` 通过。原始日志 `/tmp/gopeed-simplify-{race,runner,readiness-final,hook-final,native,doc-build}.log`。未构建、发布或部署完整 Gopeed 镜像，也未修改 ln 既有 Docker 容器。

最终 29 个日志/源码摘要文件打包为本机 `/tmp/gopeed-simplify-evidence.tar.gz` 与 ln root 私有 `/tmp/anas-gopeed-simplify-evidence-TMTEoK/result.tar.gz`，SHA-256 均为 `1692868f6c62728ba56c445a8511db5b7f190518b4c31962b38e90c2c6038595`。证据目录 0700、包 0600；临时 `/tmp/anas-gopeed-guard-LXoO4p` 与上传目录 `/tmp/anas-gopeed-simplify-upload-pPLK0E` 已复查清理。证据仍是 /tmp 副本，不是共享耐久归档；正式验收前需转存。没有原始日志进入 Git。


## 20. Samba FS 文件接入规范确认（未改实现）

2026-11-05 用户要求形成跨 Module 的目录/权限/适用性规范，并讨论当前公共目录模式。已整理[中文规范](../../../../docs/developer/samba-fs-file-access.md)与[英文镜像](../../../../docs/en/developer/samba-fs-file-access.md)，核对现有 Hook、共享配置与权限脚本；Home/Share 优先及 Gopeed 未发布不考虑旧候选布局迁移已确认；2026-11-06 其余两项权限决定也已确认，具体规则在规范 §10 维护，不在本计划复制。规范特别区分共享级写入上限、底层 ACL 与挂载 RO/RW，不凭旧目录宽 ACL 绕过只读模式。

本轮仅改文档、链接与侧边栏，没有改变 Gopeed 运行身份、Samba 配置、公共挂载、文件归属或现有 private 区，也未连接 ln。没有把规范确认计为正式验收通过，Gopeed 仍为 0/54；下一步按已确认规则单独设计必要接线。

用户确认后的范围：Gopeed 后续直接适配 Samba Home/Share，不维护从未发布 private 候选布局迁出的兼容/迁移链；本轮仍只写规范，不操作文件。现有源码与已记录夹具基线保留为历史实现事实，不宣称已完成新布局接线。未来产品的备份恢复和升级要求不由这项未发布布局决定自动取消。

本轮文档检查：Samba FS Hook 的 TestCalcSambaFS 定向回归通过（1.564 秒），验证两种模式计算/组和默认路径；四组合访客与 ACL 赋权来自配置/脚本核对，未执行真实 chmod/setfacl。中英文规范均为 11 节且四组合行一致；需求覆盖/测试目录、需求/计划状态、文档状态与 diff 检查通过。版本化文档构建通过（最后一版 20.19 秒，仅既有大分块提示）。日志位于 `/tmp/samba-fs-file-standard-{hook,requirements-check,status,doc-build-final}.log`；只在本机临时保存，不是共享耐久归档。与上一轮 139 项实现输入对比无变化，没有将文档或配置分支测试计作新目录接线/实机验收。

2026-11-06 文档收敛：D1—D3 均已确认，中英文规范、开发规范入口及架构摘要同步移除待答复标记。仅更新文档；需求验收数与里程碑状态不变，未运行部署或文件权限试验。文档状态、需求/计划状态及 diff 检查通过；最终文档构建记录在 `/tmp/samba-fs-standard-confirmed-build.log`（本机临时日志，不是耐久证据）。

## 21. Samba Home/Share 接入改造：已确认目标与具体权限方案

> 历史评审记录：本节保留本日较早提出的具体方案与当时的待确认状态。用户随后同意抽成跨 Module 文件接入层，并将基础目录准备改为受限 root 容器/一次性任务，不强制由 hostd 执行。最新确认及实施入口以 §22 和跨模块计划为准；本节不能继续作为重复请求确认的理由。

2026-11-07 用户要求根据 `samba-fs-file-access.md` 修改 Gopeed 接入。D1—D3 已确认，本轮直接同步需求和设计目标，不再询问是否采用 Home/Share、是否允许公共写入者共同操作或是否首期支持基础权限。原有 54 条稳定需求编号、每用户容器、OIDC、按需启停、限速及硬配额目标保留；历史实验不计作新接法通过。

### 21.1 当前源码的实际差异

| 位置 | 核对到的当前行为 | 新接法需要处理的差异 |
| --- | --- | --- |
| `modules/gopeed/hook/render.go` | private registry 分配 storage_id；引擎使用工作区 UID/GID；state/config/IPC 以当前执行器 0700/0600 创建 | 下载来源替换为 Samba 用途目录，引擎换为本人文件身份，状态与通信必须同时可用 |
| `modules/samba_fs/samba_fs/root/usr/local/bin/samba_create_user_dir.sh` | 按用户名创建 Home，已有目录直接保留 | 不能单靠名字或已有目录证明 anchor/SID/UID 归属；不能原样当成消费者授权接口 |
| `internal/runner/runtime_limits.go`、`internal/hostaction/runtime_limits_linux.go` | 配额目标要求 private grant；宿主动作分离工作区登记和动作权限，但文件属主/guard peer 仍使用工作区 UID | 冻结并验证实际引擎身份和外部文件授权，工作区控制身份不能全局替换成用户身份 |
| `internal/runtimeguard/guard_linux.go`、`internal/runner/managed_instance_service.go` | guard 使用 Unix socket 及内核 peer 身份；诊断消费者假定同 UID | 保留只有 root 可以放行/撤销的边界，为控制面只读观察设置准确权限 |
| `internal/privatefiles/*`、`internal/runner/snapshot_user_volumes.go` | registry、子卷准备与恢复范围以 private/storage_id 为基础 | 不能把 Samba 目录套成 private 记录或自动转子卷，需重验新路径覆盖与跨 UID 状态备份 |

Samba FS 已有实际 Winbind 映射，主域采用 `idmap_rid`，但没有可直接供 Gopeed 调用的完整 anchor→文件身份→已核验用途目录接口；也未找到可直接复用的基础 ACL/Windows ACL 准入验证器。配置中的 UID、OIDC 登录名、`stat` 属主和“目录存在”均不能填补这个缺口。

### 21.2 推荐方案：复用现有服务，补充受限文件绑定

**复杂度：高。** 增量不增加常驻服务或数据库，但同时涉及 Provider 身份解析、冻结声明、跨 UID 文件与 IPC、运行时动作、事件撤权以及配额/备份六个相互约束的边界。以下是可审阅设计，不是已经存在的 ABI 或可执行配置；在完成具体权限评审前不新增 manifest 字段，不把旧私有授权记录伪装成 Samba 证明。

1. **由 Samba FS 负责可信解析。** 在现有 Samba FS Module 内提供固定操作，输入限稳定 anchor、获准用途和管理员选择的已有等价用途目录标识。通过显式声明的只读 LDAPS 绑定唯一查找账号 SID/域 SID、主组和递归组，再由本服务 Winbind 取得实际数字 UID/GID/附加组。沿用 `SAMBA_FS_USERDATA_PATH`、`SHARE_DIR_NAME` 和当前共享模式。Gopeed 不取得域管理员凭据，不按 RID 自行计算 UID，不接受浏览器传入数值身份或宿主路径。
2. **复用部署冻结，不另建用户数据库。** 将 anchor、SID/域 SID、宿主有效 UID/GID/必要组，以及准确 source/target/service/RO-RW 关系冻结为文件绑定。Samba 解释身份与共享政策；Core 只校验中立声明及真实对象，不加入 Samba/Gopeed 产品特判。冻结声明本身不授予宿主权限：Provider 结果须经已认证内部调用取得并绑定 deployment、Module、实例和声明摘要；hostd 的 state/config/IPC 路径由受管对象推导，不能接受任意路径或 UID 执行 chown/setfacl。核对的是 Samba 容器及引擎实际宿主 UID 映射，未验证的 userns/rootless 组合拒绝。开通、启动、恢复和实际变更时向 Provider 重新核验；文件操作依赖内核，普通网页请求不重复调用 LDAP/Docker。
3. **只准备所需的新对象。** Samba FS 负责按需创建已授权 Home 下的个人 Downloads 和共享用途目录，拒绝链接、未知旧归属、未核验的 Windows 精细 ACL；不修改共享根或递归修复已有目录。准入须实际读取目录 ACL/xattr 并与已验证基础模式比对，读取失败、未知格式或精细 ACL 都拒绝，不能以管理员勾选或未经实查的布尔值代替。控制面保持独立服务 UID，引擎以本人非 root UID 运行。现有受限执行器只为本 Module 固定实例的应用自有 state、只读配置和瞬时通信对象准备权限；遇到未知旧状态归属关闭入口，不自动改属主或迁移。
4. **保留现有 Unix 后台，权限精确到两个身份。** state 仅对应引擎可写；配置由控制面维护、仅对应引擎可读，并只读挂载。通信目录/API socket 只让对应引擎和控制面访问，使用精确 POSIX ACL，并在 socket 重建后核验实际 mask。guard 仅允许控制面观察本人实例，放行/撤销仍只接受 hostd 的 root peer；每次宿主动作核验冻结引擎 UID/PID/代际。不得为连通而加入 FS Admins/Domain Admins、开放 world 权限或把 token/socket 放入 Downloads。
5. **公共用途同时受共享政策与真实 ACL 限制。** 个人下载始终默认；获准用户可选择公共下载。`all_read_group_write` 的普通用户公共挂载必须 RO；公共写入者可共同覆盖、改名和删除。公共未完成文件直接保存在公共目标并可被获准阅读者看见，不引入完成后复制/发布第二份。实际创建 mode、chmod、rename 与默认 ACL 必须验证；不能通过全局 umask 或“有默认 ACL”推断满足 D2。
6. **复用变更、撤权和恢复入口。** 共享模式/AD 组/账号或目录身份变化使受影响文件绑定失效，经现有受管入口停止并重建对应进程/挂载；不只更新 JSON，不加高频权限轮询。失败保留文件和状态，入口保持关闭。备份同时覆盖 Samba 文件/属主/ACL/域映射、实例绑定和 Gopeed 状态，必须证明跨 UID 可读和恢复后有效身份一致。

配额继续遵守原判据：正数个人额度必须在准确个人用途目录上有可靠硬后端，否则拒绝启用；本方案不自动把既有 Downloads 转成子卷、不启用全局 quota。公共结果属于共享文件系统容量，不计作个人目录额度，受对应文件系统的低水位保护；不新增“每人公共硬配额”承诺。子卷/外部挂载与不同文件系统需分别验证覆盖，未验证不宣称支持。此处没有取消 GPD-R-038—R-041 或将 0 自动填作降级值。

### 21.3 为什么不只换路径，以及更简单的备选

只改 Compose source 不能访问当前 0700 Home，沿用服务 UID 也不能代表登录用户；把 Home 放宽或让引擎用 root 都违反已确认规范。直接挂 SMB 的方案需要新的每用户凭据与网络挂载生命周期，OIDC 登录本身不提供 SMB 凭据，因此并不能以更小改造满足当前目标。

另核对了“改回原生 TCP 后台、gateway 加入各用户私网”的备选。它可以减少 API socket 的跨 UID ACL，但现有 `enable_icc=false` 和 `internal/runtimelimits/isolation.go` 的私网/宿主双向封锁会阻断该路径；还需新的精确网络例外、地址变化绑定和带宽计量边界。guard 的 root/UID/PID 通道仍需保留。因此推荐沿用已确认 Unix 后台，只补精确通信权限，不为这次文件接入重做网络。

### 21.4 权限评审与后续实施边界

当时根据仓库 `AGENTS.md` 和 Samba 接入规范 §5.8，将 §21.2 的跨 UID 权限方案留作具体确认，尤其是 Samba FS 身份/用途操作及 hostd 准备 state/config/IPC 的提议。此后用户已同意 §22 的统一中间层修订：复用受限 root 容器与平台一次性准备任务，hostd 不再是基础目录准备的必需后端。原待确认事项已由该决定收敛，D1—D3 不重开；任意 chown、用户模拟或新宿主常驻服务仍不在范围内。

确认后按依赖顺序实现 Provider 查询/反例 → 冻结绑定与 Gopeed Hook → 受限权限准备和启动核验 → 事件停止/重建 → 配额/备份覆盖。验证使用新隔离目录与运行时，覆盖两普通用户、公共写入组/文件管理员、四种共享配置、同名新账号/域重建、旧 ACL、实际附加组撤销、跨 UID IPC、正数 quota 不支持拒绝和恢复缺失绑定。现有 ln 业务目录及 Docker 容器不用于权限试验。

### 21.5 本轮交付与验证记录

本轮交付为 Gopeed 需求/架构/实施计划及双语说明的目标同步和上述具体接线评审方案，共修改 16 份 Markdown 源文件；未修改运行源码、manifest、现有权限、部署或容器，也未提交/推送。基线为 HEAD `feb3934a65ecfb66c6832bd8de9af2125412568e` 加已有工作树与本次文档改动，保留其他主题的未提交内容。源码核查是静态证据，不提高 GPD 正式通过数，仍为 0/54。

| 检查 | 结果与范围 |
| --- | --- |
| 需求/计划索引重生成 | 通过；生成器没有改动其他主题状态行 |
| `docs:check-requirements` | 通过；34 份需求文档、1082 条要求，23 个用例主题、259 个 active 用例；Gopeed 保留 54 个唯一 ID |
| `docs:check-requirement-status`、`docs:check-plan-status` | 通过；分别核对 42 份需求状态和 42 份计划状态 |
| `docs:check-status` | 通过；165 份文档 |
| `go run ./cmd/gen-module-docs --check` | 通过；修改源文档，未手改生成镜像 |
| `npm run docs:build` | 最终通过，17.99 秒；首次发现 Module 技术说明的相对架构链接在生成站点后失效，已在源文件改为正确仓库链接并重建；只余既有大分块提示 |
| `git diff --check` 与新增文档空白/UTF-8 核对 | 通过；16 份本次 Markdown，无错误变量名或替换字符 |
| Samba/跨 UID/ACL/配额/恢复运行验收 | 未执行；本轮未改实现，不能以文档检查替代 GPD 运行验收 |

原始检查输出在本机临时目录 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-samba-docs-20261107-ybvnt5sq/`，含首次失败及最终构建日志；不是共享耐久验收档案。当时的下一动作是确认具体方案；现已由下节用户确认完成，后续按统一层计划继续，不再次询问已确认的 D1—D3 或中间层职责。

## 22. 统一 userdata 接入层确认与 Gopeed 消费

2026-11-07 用户明确同意上一轮中间层建议，要求完善文档并建立需求和 plan，同时询问 veth/tc/IFB 与 Samba FS 全员初始化的作用。已建立[跨模块架构](../../../../docs/architecture/userdata-file-access.md)、[30 条要求](../../../../dev-docs/requirements/userdata-file-access.md)和[六阶段计划](../../../../dev-docs/plans/userdata-file-access.md)。本节落实文档与依赖方向，未改变 Gopeed 54 条验收的责任归属或通过数。

### 22.1 已确认职责

1. **统一声明与生命周期**：复用 Contract/Provider/Resource 的 ensure/inspect/revoke，后者撤访问而不删文件。`file_access/local_posix` 是待实现设计名，不是已可用配置；资源调用结果必须经 Core 验证并冻结到实际服务。
2. **Samba FS 是首个 Provider**：负责可信 anchor、域/账号 SID、Winbind 数字身份、Home/Share 与基础 ACL，不另分配 UID、不复制人员数据库。用途目录继续按需准备。
3. **基础权限可由 root 容器完成**：Samba FS 处理用户文件；平台通过 `compose_run` 复用一次性任务，仅挂所需 state/config/IPC 窄路径。Samba FS 不挂整个 DATA_PATH，应用以本人非 root UID 读写；基本文件能力不强制 hostd 或 privileged。
4. **ANAS 负责真实运行边界**：核验 UID/GID/附加组和准确挂载，身份失效后停止或重建实际实例，不只改记录；跨 UID API socket 与 guard 分别验证。
5. **Gopeed 独立资源能力保留**：现有宿主 veth/tc/IFB 用于共享上传/下载限速与隔离，正数个人硬配额必须可执行，guard 必须验证实际启动证明。它们可使用现有 hostd 执行边界，但不成为通用文件层所有 Consumer 的门槛。

### 22.2 实施依赖与初始化边界

| Gopeed 阶段 | 跨模块前置成果 | Gopeed 自身验收 |
| --- | --- | --- |
| M0、M4 | 统一 Contract、Samba 身份与基础 ACL、可信冻结结果、通用准备任务及真实运行投影 | 两用户引擎、个人/公共 Downloads、跨 UID state/config/socket、实际创建权限与保存目标 |
| M2、M3、M4 | 配置/目录事件失效及真实访问撤除 | 应用会话/在途流撤销、停止本人实例、禁止旧授权唤醒 |
| M4、M6 | 可选配额能力说明、备份覆盖与恢复前校验 | 正数配额真实执行、公共容量单列、完整任务与用户文件恢复 |

Samba FS 启动时只创建根目录，个人 Home 当前由 SMB 按需触发；可在 AD、anchor、Winbind 就绪后支持批量准备合格 People 人员的 Home。用户此次询问可行性，没有把该策略确认为默认，也没有授权预建全部用途或自动开通 Gopeed。SMB/Consumer 入口应复用统一核验逻辑；事件只提示重新查询。现有目录 normalizer 缺 Rename/Move，需要在统一层事件阶段补齐，不能声称改名/移出人员范围已自动可靠撤权。

### 22.3 本轮记录

本轮更新统一与 Samba 文件文档、Gopeed 架构/要求/计划和双语说明；未修改运行代码、manifest、权限或容器，未提交/推送。源码基线仍为本计划 §21.5 所记 HEAD 加已有工作树。跨模块正式验收 0/30，Gopeed 0/54；文档门禁的本轮结果统一记录在[跨模块计划 §5](../../../../dev-docs/plans/userdata-file-access.md)，不重复维护第二份检查结果。

下一动作是先实现统一文件 Contract/可信投影与 Samba 身份解析，再接 Gopeed Hook、窄范围状态/IPC 和独立资源证明，按各自矩阵完成隔离验收。已确认架构无需再次询问。

## 23. 网络能力归属与统一层基础实施

2026-11-07 用户进一步明确：veth、`tc`、IFB 是 Gopeed Module 的需求，不归通用文件共享要求；并要求按 §22 的下一动作执行。本节是该轮最新状态，§21—§22 的“本轮仅文档”保留为历史记录。

### 23.1 Gopeed 自有网络要求

已将具体网络功能、流量方向、共享限速池与执行权限说明收敛至[Gopeed 要求 §5.4](../requirements/gopeed-module.md)和[Gopeed 架构](../../../../docs/architecture/gopeed-integration.md)。继续由 GPD-R-020、R-024、R-033—R-037 等原条目负责，不新增重复的文件共享要求，也不取消既有隔离、正数速率或共享预算判据。文件层只处理文件身份、路径、权限、挂载与真实撤权；其他 Module 复用它时无需接受 Gopeed 的网络执行依赖。

### 23.2 Home 的默认策略

采用统一按需准备：初始化只建 Home/Share 根，SMB 需要 Home 或获准 Consumer 申请用途时，由 Samba FS Provider 的同一个 `ensure` 实现身份、旧目录归属核验与幂等创建。开通 Gopeed 不要求先登录 SMB，各 Module 不另写建 Home 脚本。全部 AD 人员预建仅作为未来可选预热；Home 存在不代表用户已开通 Gopeed，也不准备未使用用途和应用 state/socket。

### 23.3 本轮实施结果与边界

公共层已开始 M0/M1：新增 `file_access/local_posix` Contract/schema、严格公共模型、Core 受信观察入口以及 Samba FS 只读 LDAPS/Winbind resolver，并登记 9 个单元/契约用例。Samba 解析结果只有 `identity_resolved`，不返回目录 Binding；Core 保持实际 UID/挂载发布关闭，生产 Samba FS 尚未声明可用 Provider。Samba FS 镜像输入已纳入该 CLI 的构建规则，本轮没有构建/运行镜像或改动既有服务。

Gopeed 本轮只改需求、架构与计划归属；Hook、state/config/IPC、配额目标、实际运行验证仍待统一层后续阶段。原 private registry/工作区 UID 源码尚未切换，正式验收仍为 0/54。公共层准确测试命令、结果、源码基线和已知限制统一记录于[跨模块计划 §6](../../../../dev-docs/plans/userdata-file-access.md)，不以单元测试替代真实 Samba/Gopeed 运行验收。

下一步继续统一层的 Home 归属、路径和基础 ACL/ensure，再完成实际身份/挂载及窄范围应用准备，随后接 Gopeed；不再请求已确认中间层方向的许可。

## 24. 统一层个人目录候选的后续进展

2026-11-07 用户要求继续。统一层已补 Samba 的稳定 Home 归属记录、Linux 目录对象检查、个人 Home/Downloads/Documents/Media 按需准备，以及准备前后身份复核的内部 Provider/CLI。Consumer 的 `ensure/inspect` 候选只产生 `prepared`；Home 内部适配器不发布 Resource 结果。旧 Home 无可信归属、改名或身份/路径变化时拒绝，不自动迁移或认领。实现、测试基线与限制集中记录于[统一层计划 §7](../../../../dev-docs/plans/userdata-file-access.md)，本节不复制原始日志。

这尚未满足 Gopeed 的正式接入条件：生产 Samba Provider 未注册，SMB 旧入口未切换，共享 Downloads 与实际 UID/组/挂载、state/config/IPC、撤权和恢复仍待接通。Gopeed Hook 和旧 private registry 源码在本轮保持现状，不能将 `prepared` 观察直接当成可启动的引擎绑定。veth/`tc`/IFB 与共享带宽预算继续按本 Module 要求实施，不进入通用文件层。

下一步先完成统一层的隔离 Linux/Samba 验证、SMB 安全身份传递及共享目录，再接运行投影和 Gopeed。正式通过维持 **0/54**；没有启动、重建或更改既有 Gopeed/Docker 服务，也没有提交或推送。

## 25. 文件声明、真实身份与跨 UID 准备接线（2026-11-08）

本轮按用户指定顺序继续统一层并修改 Gopeed Hook。Hook 已从 `private-files.json` / private registry 改为 `runtime.file_access_file: file-access.json`，显式依赖 `file_access/local_posix`。本人 Downloads 仅声明 actor、service、scope/purpose/target/access；稳定实例 ID/API token 仍由现有 Secret Store 管理，没有未发布布局迁移或假造旧 grant。

平台读取 Hook 的私有 RuntimeFiles，使用一次性 `file_prepare` 为准确 state/config/IPC 对象交付权限，再生成实际用户 UID/GID/组与 bind override。引擎入口为 `/file-access-guard /engine-guard`；先核验内核进程和 mounted object，后进入原资源 fence。配置位置改为 `/run/anas/file-access/config.json`。gateway 只读每实例受保护 runtime receipt，核对 deployment/service/actor，并使用实际 engine UID 校验 socket peer。guard socket 的 controller 命名 ACL 只允许状态查询，release/revoke 仍只接受 root peer。

原生隔离 Linux 子集已证明 Home/路径/ACL、实际三 UID 状态/配置权限、正确 RO mount 拒写、错误身份/对象拒绝，以及 controller 不能升级为 root guard 调用。Hook、定向 Core 和源码构建门禁的准确结果集中记录在[统一层计划 §8](../../../../dev-docs/plans/userdata-file-access.md)，不复制原始日志或把这些结果记成 GPD 全部通过。

**完整启动仍有独立阻塞**：`internal/hostaction/runtime_limits_linux.go` 与 runtime_guard 仍从旧 private grant/工作区 UID 获取权限，未适配新受信文件绑定。新 Hook 不通过伪造 private grant、继续共用 UID 或关闭限速/guard 来绕过。正数 Samba 个人额度未有已证明后端时明确拒绝，示例值不变；即使设为 0，宿主身份门禁仍须完成。共享 Downloads、实际上游 API socket 重建、事件撤权及恢复仍未整体验收。

本轮没有启动、重建或改动现有 Gopeed/Docker 服务，也没有修改业务目录、提交或推送。正式通过维持 **0/54**。下一动作按统一层 §9，先验证实际 Samba/Compose 组合并适配宿主文件授权，再收拢共享、撤权、配额和恢复；不是再次请求已确认设计的许可。

## 26. 直接按当前需求替换宿主链路（2026-11-08）

用户明确不要求以前实现或旧版本兼容。本轮不再适配旧 private grant，而是将宿主资源/guard 直接改为当前 file_access 冻结资源、受保护 receipt 和实际文件对象。资源声明只接受该新链，controller/engine 身份严格分开；旧配置字段及旧授权拒绝，不增加迁移、回退或同 UID 特例。

启动前文件 guard 与宿主 pidfd/proc/root 观察分别核对真实用户/组及已挂载对象；宿主精确检查当前容器入口、配置只读、附加组和 bind。API socket 重建使用 inotify 精确事件与 O_PATH 固定对象授权，实际两代 listener 已验证不同 UID 控制面可连接、第三用户拒绝、异常替换关闭观察器且不修改链接目标。该代码已接入 Gopeed engine guard，不依赖后台权限轮询。

宿主 root 登记改为 runtime_file_access_root，精确本工作区 userdata；profile 只读绑定用户文件。当前 Provider 未交付正数目录硬配额时明确不支持，显式零也仍检查实际后端及网络/空间/guard，不转换目录或伪造旧 registry。额度核验不再报告文件变更。

准确源码、命令、四项纯内存 Linux 原生结果及最终门禁记录统一见[文件层计划 §9](../../../../dev-docs/plans/userdata-file-access.md)。§25 的旧宿主授权阻塞已由当前实现移除，不再作为兼容任务保留；实际 Gopeed/AD/SMB/Compose 和新网络组合、共享/撤权恢复、硬配额仍待各自验收，正式 0/54 不变。既有服务/文件没有被操作，未提交推送。

## 27. 实际 Docker/Core 和 Gopeed HTTP 重启验证（2026-11-08）

本轮建立可销毁无网卡/共享 Linux VM 和独立 Docker/Compose，运行当前三能力应用准备与通用 Core/Provider/create/start 链。发现并修复 file-access-guard 没有在 exec 前核对准确配置 RO 挂载的问题；错误 RW 配置原先能执行负载，修复后同一真实反例及路径/身份反例均在写入前拒绝。

固定 Gopeed commit 加现有 Unix listener 补丁的 API 构建已完成实际 HTTP 下载：167936 bytes、真实个人 UID/GID/0600、内容逐字节一致。停止并启动同一容器后任务与文件仍在，配置保持 /downloads/maxRunning=2；重建后的 API socket 可由不同 UID 控制面访问，第三 UID 和错误 API token 被拒绝。准确源码、二进制/内容摘要、初次失败、实际命令与最终证据集中记录在[统一文件计划 §10](../../../../dev-docs/plans/userdata-file-access.md)。

这是 API/file/IPC 组合子集：UI 为明确测试占位页，人员身份合成，guard 使用 fixture-only root release。没有真实 AD/Winbind/SMB 会话、OIDC/正式 Flutter UI、hostd 网络/配额准入、HTTPS/BT/magnet 或备份恢复通过结论；不能据此发布完整服务。Samba FS 固定镜像标签缺失与未执行的域部署另列阻塞，不以已有 Docker 成功替代。没有操作生产 Docker、改业务目录权限或提交推送。

## 28. 实际 Samba 身份链与共享 Home 核心（2026-11-08）

本轮沿 §27 的隔离 Docker 夹具增加新建离线 Samba 域/成员，以当前 Provider CLI、真实 LDAPS 与 Winbind、生产 SMB Home helper/template 验证。修复域根查询的正常 naming-context referrals 被整体拒绝，以及 Winbind 本人 SID 的 GID 自映射被误当成未授权组导致拒绝；不改变未知/过期组、TLS、唯一身份或目录归属检查。

两个普通账号分别经过 Consumer-first 与 SMB-first 路径，真实数字属主、同一 Home inode、本地文件/SMB 内容一致及跨用户拒绝已观察；错误证书、停用、新目录冒用原 Home 均拒绝且保留文件。空格账号连接通过，但单引号账号仍被 Samba 展开为下划线名称后拒绝，最终 T025 仍失败，没有将此项改成通过或从测试删除。

代码、真实日志、保留失败项与回归结果集中记录在[文件层计划 §11](../../../../dev-docs/plans/userdata-file-access.md)。本轮没有把此前合成身份的 Gopeed HTTP/API 子集与本轮真实域子集拼接成完整 Gopeed 登录/下载结论；正式 UI/OIDC/hostd 网络及正数配额仍需实装组合验证，54项正式状态不变。未部署现有服务或改动业务文件，未提交推送。

## 29. 真实 Provider 结果用于 Gopeed（2026-11-08）

本轮新增 T026，在同一离线新域/成员仍运行时，以 gopeed Consumer 上下文调用正式 ensure，原样使用身份、必要组、source/inode/ACL，不人工分配 UID 或修改用户文件源属主。普通 Alice 与单引号账号分别以实际 Winbind UID11103、11106（本次域的观察值）完成167936字节 HTTP 下载，文件0600；各自 stop/start 后任务与内容保留、socket重建，控制面跨UID访问正常，第三UID及错误token拒绝。普通账号经SMB读回同一Gopeed文件。

运行夹具使用明确root-only测试交接和fixture guard release，不能据此声明正式 Core/hostd、OIDC/UI 或完整配额/恢复通过。SMB单引号入口继续失败，尝试的 `%u` 模板不能保留名称且破坏普通访问，已恢复未采纳；未放宽授权或认领替代目录。最终 evidence 将五个通过子集与失败的Samba安装用例分别记录，总体passed=false。源码、摘要及门禁见[统一文件计划 §12](../../../../dev-docs/plans/userdata-file-access.md)。

## 30. 原生Home会话与Gopeed联合验证（2026-11-08）

当前Samba FS改用原生anas_home连接扩展，直接核对原始认证账号/域/SID/UID/GID与共同ensure结果，不再使用%U/%u或shell，删除旧名称适配入口。精确Ubuntu Samba包、校验源码和模块加载版本检查保证原生ABI边界；revision升为4.23.6-r8，新增构建工具仅在build stage，最终无新daemon。

同一新建离线域中普通、空格、单引号、下划线和字面%U人员均通过SMB/Consumer；相似名字同时存在不串目录。普通及单引号人员原样使用真实Provider绑定完成Gopeed HTTP下载、两代socket/任务恢复，SMB均读回同一文件。目录替换、错误TLS/停用/跨用户/第三UID及错误token仍拒绝。最终驱动checks全部true，证据、输入与二进制摘要及最终门禁见[统一计划§13](../../../../dev-docs/plans/userdata-file-access.md)。

仍采用固定API测试构建与fixture-only root guard release，不代表完整Core/hostd/OIDC/UI或正式镜像/AMD64 native运行已验收；共享、事件撤权、正数硬限和完整备份恢复未完成。此前§28—§29的特殊名称失败保留为历史，本轮已用同一失败账号真正复测解决，无兼容或改名规避。未部署既有服务、未改业务文件、未提交推送。

## 31. Provider完整镜像构建与入口边界（2026-11-08）

本轮聚焦已确认的r8发布构建。两个架构均通过完整Dockerfile，修复Samba初始化在无需额外路由时仍依赖default route的问题；ARM64新镜像用默认入口自动入域/DNS登记后，通过原生身份及SMB/Consumer用例。AMD64在用户态模拟环境中构建成功并入域，但DNS登记失败，尚未执行到原生扩展加载/文件访问，不能记为完整运行成功。

没有替换镜像内的CLI、Native、配置或入口来掩盖问题，也没有绕过DNS登记失败关闭。精确镜像ID、来源、首次失败与修复后证据及门禁见[统一计划§14](../../../../dev-docs/plans/userdata-file-access.md)。本轮没有重跑正式Gopeed UI/OIDC或完整Core/hostd准入；§30的下载子集保持原始范围，不与本轮镜像构建拼成整体已通过。未推送镜像、提交代码或修改已有服务/业务文件。

## 32. Provider DNS读回诊断与复测（2026-11-08）

§31的AMD64入口阻塞已定位到host工具的DNS读回进程退出139，而不是AD入域或DNS RPC写入。独立无凭据的host -V亦在同一用户态模拟组合崩溃，不能据此断言物理AMD64或某个上游的根因。生产改为固定的Samba既有DNS库查询，保留明确DC、真实应答和严格地址/超时校验，无hosts回退、无新包或服务。登记各阶段只输出固定状态，不泄露工具原始错误与凭据；未知查询错误不再引发盲目更新。

AMD64 runtime诊断已通过真实默认入口、DNS与机器信任，真实协议反例和独立Go DNS查询也通过。完整双架构结果与当前最终门禁集中记录在[统一计划§15](../../../../dev-docs/plans/userdata-file-access.md)。本轮不重复或扩大§30的Gopeed下载子集结论，未运行正式UI/OIDC或完整hostd准入；文件与Gopeed正式矩阵保持原状态。无旧private兼容、镜像发布或现有服务改动。

## 33. 原生AMD64与当前文件Provider镜像边界（2026-11-09）

继续§32后续验证：DNS安全读回已解决，用户态模拟另在固定fd执行处失败；不通过改成路径exec绕过。原生KVM使用新建隔离客户机、精确输入校验和宿主前后只读基线；本轮补齐离线Go依赖，新增输入预检与明确架构范围/超时非零判定。镜像完整构建、原始入口和个人文件用例的最终结果统一记录在[文件层计划§16](../../../../dev-docs/plans/userdata-file-access.md)，不重复原始日志。

本轮不把已有Gopeed API下载测试拼接成完整UI/OIDC或Core/hostd准入。正式GPD矩阵、共享/事件撤权/硬限与恢复的待验收范围保持不变；不新增旧private或旧SMB兼容。

§33最终结果：原生x86 KVM中当前完整镜像构建与原始入口、DNS实际读回、原生Home、普通/特殊名称及个人文件反例全部通过；精确镜像/输入/日志摘要和10项物理宿主基线一致证明见统一计划§16.4。用户态QEMU的描述符执行失败不作为原生产品结论，也未以不安全fallback处理。临时VM正常关机并回收密钥/端口/磁盘；下一步转入完整Gopeed启动准入，不再把原生AMD64 Home作为阻塞。

## 34. 实际 Core／任务队列／hostd 启动准入与失败停机（2026-11-09）

继续当前文件接入，不引入旧版兼容。网络限流与资源准入归Gopeed要求，不添加到通用文件共享要求。沿用已校验的固定Gopeed API、Docker/Compose、Linux kernel与VM工具，在新建无网卡/宿主共享的ARM64客户机执行；未调用宿主Docker或修改业务服务。

### 34.1 已复现问题和代码修改

| 问题 | 修改与保留的边界 |
| --- | --- |
| 5个旧受管实例单测使用v4/旧guard，未执行到当前文件检查 | 改用v5 file_access冻结Resource、Provider观察和当前运行投影；不增加旧入口兼容 |
| Docker无healthcheck时Health键缺失，旧模板直接取字段报错，实际新容器被拒绝 | 使用安全index；缺失仅表示none，ID/标签/workspace/config hash/generation继续检查 |
| start之后命令/观测不明、grant撤销或最终审计失败可能留下进程 | 预先保存daemon确认的原始容器ID。后续错误在生命周期锁内，用独立有界context停止该ID并读回同ID的PID0和exited/created；不能确认仍返回outcome_unknown，不发布ready。不会通过变化后的Compose名字重选目标，不删除文件 |
| 共享HTB子类1字节每秒rate配16KiB burst，tc实际报burst out of range | burst/cburst分别限定对应rate/ceil的一秒信用且最多16KiB。全局/个人上限、父子关系与借用rate均不变，不承诺公平份额 |
| hostd公共错误不能区分拒绝阶段 | stderr只记录固定内部stage，不输出请求、路径、主体、凭据或原始工具错误；public job错误保持受控类别 |

生产改动位于 `internal/runner/managed_instance_service.go`、`internal/runtimelimits/network.go`、`internal/hostaction/runtime_limits_linux.go`，无新产品依赖或daemon。新增测试PID1 `admission-init` 只提供真实Accept=yes连接fd和内核凭据，不是产品服务管理器，也不代表正式systemd unit/sandbox验收。

### 34.2 实际执行结果

非root UID1000执行生产Core准备、v5冻结和受管Compose start/stop；生产DirectoryPreparer使用合成人员UID20001/GID20000及必要组，三能力任务准备state/config/IPC。现有HostActionService真实使用journal/lease，实际hostd根据root登记和当前receipt核验进程、目录、共享池、veth/过滤及空间后才放行。新增用例不直接发送root guard release，不替换hostd返回值。

合成测试策略为全局download4MiB/s、upload2MiB/s及个人download2MiB/s、upload1MiB/s，quota显式0；不是用户默认值或已测吞吐。HTTP源位于无外网的内部桥。

| 场景 | 真实结果 |
| --- | --- |
| 共享池未准备时start | 拒绝，仍created，generation不变 |
| 管理员受限任务准备共享池 | 成功，实际IFB/HTB/veth与过滤回读后放行 |
| 两轮start→HTTP任务→stop | 同任务/文件保留，151552 bytes，UID/GID20001/20000，0600；内容SHA-256为`4e12360e247fb2a5e2c58ff99b68ef93d5dc8e30db38ebf0fb0de659f95f8c56` |
| 已运行时管理员prepare | 失败，原实际ready仍有效，不重建池 |
| 超出实际容量的空间低水位 | 启动前拒绝，generation不变 |
| 无Provider硬限能力的正数quota | 启动前拒绝，不转为0、不改目录 |
| 真实ready之后最终审计失败 | 返回失败并确认原ID实际退出；不能用更早失败替代此反例 |
| 真实ready之后grant撤销 | 同样拒绝且确认停止，文件保留 |
| 旁观服务 | Provider、controller夹具、HTTP源保持原ID/StartedAt且运行；补偿只作用原登记引擎 |
| 清理 | VM退出0，准确项目容器/网络、任务owner和激活进程回收，无本次磁盘/initramfs/vfkit残留 |

最终驱动中既有文件准备、通用Core/Compose、旧固定身份API三个子集也独立通过；旧API子集自身仍有fixture release，不能将它当作新增hostd用例的授权证据。

### 34.3 验证范围和证据

本轮覆盖既有GPD-R-020的准确受限动作调用链子集，不是完整应用上线e2e。人员合成，controller是作用域夹具，未运行正式Gopeed Web/HTTP服务token入口或OIDC/Flutter UI；测试PID1具备真实内核凭据，但没有正式systemd capability/mount sandbox。多用户人数/内存预算、持续目录事件撤权、下载期间低水位暂停、BT/做种、饱和稳态吞吐、正数硬配额、共享和完整恢复均未验证。此前真实AD/Winbind/SMB测试保持独立范围，不据此拼装上线结论。正式矩阵仍0/54。

隔离kernel提示swap-limit缺失和IPv4 forwarding关闭，HTTP维持同桥无外网；veth附加队列有tx_queue_len自动纠正提示，实际过滤/HTB读回及HTTP通过。原日志保留，不据此宣称完整资源或吞吐支持。

基线HEAD `feb3934a65ecfb66c6832bd8de9af2125412568e` 加本轮相关工作树快照，其他主题保留。证据根 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-admission-20261109-5ypifefc/` 为本机临时档案，不是共享耐久存储。保留baseline-managed失败、admission-r1—r6实际拒绝、r7通过和增强反例后的admission-final；未改写任何失败结果。r6的失败后同命令诊断只触及本次已失败VM池，已从最终测试删除，最终仅有只读失败观测。

`admission-final/evidence.json` 的preparation/core_compose/gopeed_fixed_identity/gopeed_core_hostd_admission全部true，passed=true，VM及bootstrap均0。console SHA-256为 `a7d31739d75d464227e32b45fbb4661e34344734decd86709b787e9d89a78b92`，固定Gopeed引擎SHA-256为 `be4e4dde4eb2c0e311ae60b2a5aeb2994a5f8c80d7750b77950a595d36fdce6a`。PID1/hostd/guard/preparer/测试从当前代码重编译，统一fixture版本只用于测试安装身份。执行后仅增加catalog标记、Linux构建约束和文档，不改变Linux运行逻辑。

新增GPD-T-002/003归Gopeed catalog：T002为契约，T003按真实Docker/进程/内核调用链登记为e2e级子集，不代表完整应用或GPD-R-020全部场景已验收；正式矩阵仍未完成。FILEACCESS catalog仅更新共享驱动的已审阅实现摘要，不增加网络要求；正式文件矩阵0/30不变。回归/生成门禁结果在本节收尾补齐。

### 34.4 最终回归和生成门禁

| 检查 | 结果和证据边界 |
| --- | --- |
| hostaction/jobexecutor/runtimelimits/fileaccess及全部Gopeed包 | go test -count=1通过；普通平台跳过的Linux实际运行由最终VM单独证明 |
| 当前Runner Managed/FileAccess/RuntimeLimits | 定向回归通过；初始5个旧夹具失败记录保留 |
| Runner受管启动及hostaction/jobexecutor/runtimelimits竞态 | go test -race通过 |
| Linux ARM64静态检查、hostd AMD64构建 | 通过；AMD64仅编译，不能替代本轮ARM64运行证据 |
| 共享源码构建输入 | 静态门禁通过，不解释为完整产品镜像构建 |
| 实装最终用例 | admission-final全部请求checks为true，真实新准入用例PASS，产品三个修改文件摘要与执行基线一致 |
| Python镜像/证据解析 | 6项通过 |
| Module生成/check、Contract check | 通过；面向开发者与Module双语源文档同步 |
| 本轮catalog | T002契约、T003真实调用链e2e子集；两个topic共32个active目录检查通过，非32项正式需求完成。通用FILEACCESS只更新共享驱动摘要，无网络要求扩张 |
| 需求覆盖/状态、计划状态、文档状态 | 通过；矩阵保持原未完成状态，未修改验收标准 |
| 站点与空白 | npm run docs:build及git diff --check通过，站点仅原有大分块提示 |
| 全仓catalog | 仍被既有MAILMOD-T-083、TEMP-T-021实现摘要差异阻塞，未改无关主题或代签摘要 |

回归日志在本节证据目录的regression-results.json/final-gates.json及各检查log；reviewed-current-diff.patch、catalog-review-final.log和reviewed-digest-changes.json保留修改审阅与摘要更新依据。初次catalog将真实Docker/内核链误标contract，按实际执行性质登记为e2e级子集后检查通过；仍明确排除未执行的完整GPD-R-020场景，需求没有降低。

本轮无基线文件删除，新增文件是测试及测试PID1。最终新VM已正常退出，无独占disposable.raw/initramfs或vfkit残留；现有Docker/业务文件、宿主路由/网络未操作。未发布镜像、提交或推送。

### 34.5 下一动作

验证正式systemd服务安装及Gopeed控制面的登录、预算准入、撤权联动，再推进共享/硬配额/恢复与全部协议计量。未经请求不提交推送、发布镜像或部署现有业务。

## 35. 原生systemd隔离与控制面发布前授权重检（2026-11-09）

本轮沿§34继续，没有恢复旧private或添加新产品服务。原生systemd用例与认证代理契约测试分别记录，不把独立成功子集拼接成完整Gopeed上线结论。正式矩阵保持0/54。

### 35.1 产品修复：原生初始化成功不延长授权

新增确定性反例：准入最初允许，在native preparation调用结束前变为拒绝；旧 `control.Lifecycle.wake` 仍返回有效lease。`admission-after-prepare-before.log`保存修改前失败，之后在标记实例可用前再次调用当前准入校验；失败不交付后端，也不释放尚未确认退出的名额。普通会话结束不触发背景任务删除或自动停机；策略撤权仍由持久停止待办和实际退出确认负责。

新组合契约测试经过实际TLS OIDC签名、nonce/PKCE与认证状态文件，连接真实Unix HTTP后端，并使用当前代理、容量和生命周期。验证：伪造主体/后端token头不能切换用户，人数与内存预算分别阻止第二用户启动，普通退出保留任务及占用，签名CAEP撤权取消正在传输的实际响应并保存准确主体停止待办，确认该主体退出之后才释放名额。原生准备中失去准入返回503且实际后端命中为零。这里的运行时API是明确替身，停止worker调用组合由测试驱动，未运行完整服务进程、真实Docker或真实IAM提供方；不计为GPD-R-004/009/013/027/043的完整e2e通过。

### 35.2 仓库systemd模板的真实运行

在新建x86 KVM客户机中使用真实systemd PID1、仓库未修改的 `anas-hostd@.service`、仅按安装器规则登记UID/GID的socket，以及生产 `RuntimeWriteProfile` 生成的精确只读目录配置。额外测试探针只作为ExecStartPre观察相同隔离环境，不增加capability或写路径；实际写入工作区必须返回EROFS、未登记Home不可见、NoNewPrivileges已生效，否则激活立即失败。hostd主程序、客户端内核凭据校验、任务journal/lease、Core/Docker操作和内核限制均为真实实现。

本轮没有运行公共install.sh下载和完整安装流程，也未启动真实anasd HTTP服务或生产Gopeed网关。准确边界是已打包服务模板、文件profile、socket激活及既有Core/任务后端。没有以测试PID1替代systemd，没有放宽模板、跳过配置摘要或禁用安全检查。

| 场景 | r5实际结果 |
| --- | --- |
| 环境 | 原生x86 KVM、Debian13客户机，systemd257.13、Docker28.5.1、现有缓存Compose2.21.0；非ARM用户态模拟 |
| 实际服务隔离 | 每次激活前探针确认只读工作区、隐藏未登记Home及NoNewPrivileges；真实hostd在此配置中完成动作 |
| 缺少共享池 | 拒绝启动，容器保持停止，generation未变 |
| 准备后放行/重启 | 两次通过实际hostd核验后运行，同任务及151552字节文件保留，UID/GID20001/20000，0600 |
| 已运行时重建共享池 | 拒绝且原限制仍有效，不修改其他服务 |
| 空间低水位/正数配额无能力 | 启动前拒绝，不静默降级为不限额 |
| 实际放行后审计或grant失败 | 确认原始实例退出，未返回ready，原文件保留 |
| 用例/客户机 | TestGopeedInstalledSystemdHostdAdmission通过；systemd服务结果success，guest退出0 |
| 物理宿主与清理 | 10项只读基线全部相同；正常关机，qemu退出0，无强制quit，cleanup_errors为空，磁盘/密钥/转发端口回收 |

前四次失败保留：r1引用不存在的sch_clsact模块，夹具改用Debian提供的sch_ingress；r2仅版本诊断用了不在PATH内的systemd命令，改用systemctl；r3/r4在配置摘要检查阶段拒绝，进一步实际诊断发现Compose无法在root所有的/fixture下创建其HOME缓存。夹具改为非root工作区所有者自己的HOME后通过，不修改生产Compose校验，不把失败归咎于摘要格式或版本兼容。每轮均新建VM并正常清理。

### 35.3 制品与证据范围

基线HEAD `feb3934a65ecfb66c6832bd8de9af2125412568e` 加开工相关工作树快照。原生基础qcow2沿用已验证摘要 `5754395abffb1d384d50f6d0945d46d1beb7be42a7e786e4fc4a6f27270ab16f`；离线复用工具和模块缓存。为新VM预置一次性SSH主机密钥并从首次连接起严格校验，未采用accept-new。外层hypervisor仍为UID1000、kvm组、空capability集合，2vCPU/2048MiB、受限用户网络和准确loopback SSH端口，无宿主共享/业务Docker socket。

本机临时证据根 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-systemd-20261109-q24oafq8/`，最终结果为 `r5/reports/result.json`、`systemd-checks.json` 和 `native-systemd.log`。这不是共享耐久档案。r5远端实验目录 `/data/anas-fa-native-20261109.lGMfEUwG` 只保留输入和报告，独占VM资源已清理。

| 产物 | SHA-256 |
| --- | --- |
| 最终输入归档 | `bd9fd88f25ff092d3c1dffd329b787248fed4dc5afbfe5e24f1b14393f84d50c` |
| 实装日志 | `787267f0d2fe61cfc1dc0eafd077cfa037e657afc2d485e8606139a089a0909e` |
| hostd | `69bfdf4e6d24e3ee21a515ba6b3d04a20c17650a735533caa726062b6cc2c788` |
| 安装测试二进制 | `56bd2b610a28620f6bc789f3046e34bd771dda1a52a8d178860308cb04f04c33` |
| 固定Gopeed API引擎 | `7c67e713e6ed145eed62c1d7d2190efc2faf335eca7e4fc54b61a5c848068bd6` |
| 原始hostd服务模板 | `bd4ded201b67f21036c5cb8e3afa42733e5d49fb8ec3ecdd7f2386d3c32e6ca2` |

Gopeed从已缓存固定commit的原始源码重新离线构建AMD64，应用仓库既有listener补丁；UI仍为明确测试占位页，不能宣称官方Flutter UI已交付。完整真实域身份、正式IAM/HTTP服务授权、Gateway进程与本轮systemd链尚未组合；多用户容器预算、持续目录撤权、共享、BT/做种/稳态计量、正数硬限和完整恢复仍待实装验收。执行后安装用例仅增加TEST_CASES追踪标记，不改变执行逻辑或断言。

### 35.4 回归和下一动作

全部Gopeed包、认证/控制/代理/worker竞态、定向Runner回归和Linux AMD64静态检查已经通过。新增GPD-T-004是原生systemd真实调用链e2e子集，GPD-T-005是OIDC/代理/生命周期契约；只关联既有准确受限动作要求，不把模拟运行时提升为真实容器验收。最终生成与门禁结果如下。

| 检查 | 最终结果 |
| --- | --- |
| 全部Gopeed包、认证/控制/代理/worker竞态 | 通过；修改前授权反例失败与修改后通过日志均保留 |
| 当前Runner受管实例/文件/限制回归 | 通过，原有用例未因新systemd入口跳过 |
| Linux AMD64 vet、shell语法、共享构建输入 | 通过；共享输入检查是静态门禁，不等于完整UI镜像构建 |
| 原生systemd实际用例 | r5六项checks全部true，test/guest/QEMU均正常退出，10项物理宿主基线一致 |
| 本主题catalog | 已审阅源/测试差异后，仅更新GPD-T-003及新增T004/005摘要；两主题34个active目录检查通过，非34项正式需求完成 |
| Module生成/check、Contract check | 通过；双语源文档已同步，未手改生成镜像页 |
| 需求覆盖/需求状态/计划状态/文档状态 | 全部通过，正式矩阵保持原状态 |
| 文档站点和空白 | npm run docs:build及git diff --check通过，站点仅既有大分块提示 |
| 全仓catalog | 仍有既有MAILMOD-T-083、TEMP-T-021的实现摘要差异，未代改无关主题 |

执行和审阅记录为本节证据目录内的final-gates.json、reviewed-current-source-tests.patch、reviewed-digest-changes.json、final-source-review.json及各检查日志。开工基线文件未删除；原始install.sh、hostd服务/socket模板和RuntimeWriteProfile与开工摘要一致，未借测试扩大生产安装权限。

下一步接入真实anasd服务HTTP授权和运行中的Gopeed网关进程，组合正式IAM登录、预算、撤权及失败恢复；公共下载与完整共享/恢复继续按原矩阵执行。没有修改现有Docker、业务域或用户文件，未发布镜像、提交或推送。

## 36. ln隔离VM中的真实anasd与网关HTTP组合（2026-11-09）

用户明确要求在ln测试且不修改其现有容器。本轮仅在已授权的原生x86 KVM owner流程中创建新客户机，物理宿主只做资源预检和10项只读基线。每轮都是新VM/独占覆盖盘、cloud种子、SSH密钥及准确loopback端口，QEMU为UID1000/空能力集合；未挂宿主目录、业务Docker socket或物理网络桥。客户机内部独立Docker data-root、systemd hostd和全部合成测试对象随本轮销毁。5轮宿主基线均一致，没有重启、重建或编辑既有ln容器。

### 36.1 实际发现与生产修改

| 发现 | 已实施修改及不放宽的边界 |
| --- | --- |
| 实例HTTP route早已支持runtime.instances.control，配置验证却拒绝该权限 | 只加入这一个既有权限；workspace/Module仍精确匹配，未知动词、wildcard、外部workspace及交付目录重叠拒绝。没有任意Docker/root命令入口 |
| 受管文件元数据将当前执行者UID与应用ControllerUID混为一体，不能由默认root anasd管理非root工作区 | root受管读取只固定已登记工作区内现有私有文件，核对workspace属主、0700父目录、0600单链接文件与实际inode；ControllerUID匹配该属主，而不是root。使用同一已有生命周期锁，并在授权重查时复核对象；不创建另一套state、不改属主，不放宽通用securefs |
| 实际网关以O_RDWR打开只读配置挂载而退出 | 改用既有OpenExistingNamedFileReadOnly，保留全部私有文件检查；挂载继续只读。固定stage诊断不输出路径、参数、凭据或原始错误 |
| 初期探索尝试专用组读TLS私钥 | 发现与root-only规范不符后完全撤回，该失败输入只留证据。最终root anasd读取root:root0600私钥，consoletls生产源码未改变；非root网关只挂公开证书 |
| 测试误以为启用服务会立即恢复旧token | 保持既有安全语义：停用立即使旧token无效；新token由实际30秒维护周期生成并原子交付。测试保留旧token独立拒绝断言，等新文件后才验证恢复，不私调Reconcile、不让旧凭据复活 |

生产改动在 `internal/consoleconfig/service_api.go`、`internal/runner/managed_workspace_linux.go`及非Linux分支、受管服务/文件运行状态读取、`modules/gopeed/service/main.go`。root工作区中不使用该非root文件控制面的普通受管对象保持原有路径；没有新增服务、身份数据库、进程降权代理或旧private版本兼容。开通/准备仍由已有非root工作区控制面负责，本轮root HTTP只控制已冻结实例，不能据此宣称root apply完整开通已完成。

### 36.2 最终真实HTTP结果

本轮不是直接调用假Control返回值，也不以测试root手动发送guard release。实际root anasd提供TLS HTTP、真实serviceauth令牌交付/重读与任务后端；网关是实际`anas-gopeed`二进制、UID1000、只读根/配置与精确receipt/IPC挂载。引擎由实际Core/系统hostd校验当前文件和内核限制后运行，UID/GID20001/20000。初始root console状态离线建立，OIDC签名提供方与TLS前端是明确夹具，使用nonce/PKCE/JWT及真实HTTPS交换，没有宣称正式IAM或浏览器UI。

| 场景 | 最终观察 |
| --- | --- |
| 实际OIDC wire登录 | 返回并使用Secure/HttpOnly会话cookie，服务端按验证sub选择本人后端 |
| 匿名、受管设置写入、缺少Origin | 分别401/403；伪造选择头不改变本人路由 |
| 禁用平台服务grant | 下一请求拒绝；网关503，原引擎保持created且generation不变 |
| 重新启用 | 旧token仍拒绝；实际维护周期交付不同token，目录挂载可见新凭据，不重启网关 |
| 网关HTTP下载 | 完成151552字节，SHA-256=`4e12360e247fb2a5e2c58ff99b68ef93d5dc8e30db38ebf0fb0de659f95f8c56`；实际UID/GID20001/20000、mode0600 |
| 普通退出 | 旧cookie401，但实例仍实际ready，后台任务不被退出动作停掉 |
| 签名策略撤权 | 实际后台worker通过anasd停止本人实例；旧访问失效，原任务/文件保留 |
| 新认证与显式恢复 | 新会话仍被resume_required阻止；CSRF恢复只清锁、不启动，后续任务读取才重新唤醒并读回done任务 |
| root读取/锁定反例 | 错owner、共享文件权限、硬链接、符号链接、共享父目录、同owner新inode均拒绝；原生命周期锁互斥且owner/mode未变 |
| systemd宿主执行保护 | 当前hostd模板和精确只读profile运行，实际sandbox探针及内部任务链通过 |

最终 `TestGopeedInstalledHTTPGateway` 121.92秒PASS，原生测试unit退出0。`http-checks.json` 的systemd_activation/http_test/http_revocation/root_owner_negatives/real_download/guest_exit全部true；owner的probe_passed和cleanup_passed均true。正常关机，无强制quit；QEMU退出0，cleanup_errors为空。物理ln的容器ID/状态/PID/启动时间/重启次数、Docker服务/配置/unit、网络/volume、nft、双栈路由和named netns共10项与本轮前置基线一致。

### 36.3 制品、失败记录和范围

基线HEAD `feb3934a65ecfb66c6832bd8de9af2125412568e` 加开工工作树逐文件副本，保留所有其他主题修改。环境为ln新原生x86客户机，2vCPU/2048MiB、无swap，Docker28.5.1/Compose2.21.0/systemd257。只使用已校验的缓存云镜像、工具和固定Gopeed源码API构建；当前CLI/daemon/gateway/测试重新离线编译。

证据根 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-http-20261109-3wcveghz` 保存baseline、失败前反例、r1—r5原始owner/客户机日志、输入和当前源码摘要；它是受控本机临时目录，不是共享耐久档案。ln最终新目录为 `/data/anas-fa-native-20261109.TLACtSPu`，仅保留该轮输入/证据，VM磁盘/种子/密钥/端口已回收。

输入tar SHA-256=`0b8578b4f89ff390725dbfadf7bd13afaea49168612ce1eee50c8207f80e7193`，最终日志SHA-256=`f72ea40a9a82ccf5010bbca60fa129c928a40b0dc6804adebb6a4cffc1dce80b`；anasd=`aedda2c2c1a48f94ea24e095aac2bb8f36399fb176e66911916b2ca7d2865ba3`，实际网关=`fdb80ecb0fc15eca7a2eec3fd535127e9fa144509741a23e61303f3c5466d7c2`，固定Gopeed API引擎=`7c67e713e6ed145eed62c1d7d2190efc2faf335eca7e4fc54b61a5c848068bd6`。产品执行源码的当前摘要仍与冻结构建一致，没有在最终测试后更改行为。

失败不抹去：服务配置反例在修复前真实失败；r1含已撤回的TLS权限探索及错误CA叶证书，不能作支持结论；r2保留网关退出，r3固定stage定位到只读配置，r4错误地等待旧token复活。最终r5保留原拒绝条件、改用正确配置读取和实际新token维护后通过；不是关闭私钥/授权或降低断言来通过。

本次只覆盖单人HTTP协议、已准备部署和签名合成OIDC。未运行公共安装器/root完整apply、正式anasd systemd unit的全部安装流程、正式Casdoor/LLNG/Flutter UI、真实AD与本轮HTTP链同场组合、两用户预算/额度争用、BT/HTTPS下载、稳态吞吐、目录事件持续会话撤权、公共共享、正数硬配额及备份恢复。先前独立AD/SMB和原生镜像结论保持其原始范围，正式54项仍未归档完成。

### 36.4 最终回归与目录收尾

| 检查 | 最终结果与边界 |
| --- | --- |
| 配置权限反例 | 修复前拒绝正确runtime.instances.control，修复后精确授权和未知/跨域范围反例均通过，前后日志保留 |
| 相关配置/TLS与全部Gopeed包 | go test -count=1通过；TLS源码保持原root-only规则 |
| anasd服务API和runtime接线 | 定向回归通过，非正式安装器/UI验收 |
| 配置/网关服务、Runner受管实例/文件/限制竞态 | go test -race通过；普通平台跳过的root内核测试由新ln VM单独执行 |
| Linux AMD64 vet、脚本语法、共享build输入 | 通过；共享build是静态门禁，不等于正式UI镜像已构建 |
| ln最终原生HTTP组合 | r5六项checks全true，实际下载/撤权恢复PASS，guest/QEMU退出0、cleanup通过；5轮物理宿主10项基线均一致 |
| 本主题catalog | 源/测试差异审阅后新增GPD-T-006/007并更新共享用例摘要；Gopeed+Fileaccess两主题36个active目录检查通过，不计为36项完整需求完成 |
| Module生成/check、Contract check | 通过，双语源文档同步后经生成器更新镜像页 |
| 需求覆盖/状态、计划状态和文档状态 | 通过，正式矩阵和验收标准未修改 |
| 站点与空白 | npm run docs:build与git diff --check通过；仅既有大分块提示 |
| 全仓catalog | 仍被既有MAILMOD-T-083、TEMP-T-021的实现摘要差异阻塞，未修改或代签无关主题 |

`final-gates.json`、各回归log、`host-baseline-comparison.json`、`reviewed-current-source-tests.patch`、`reviewed-digest-changes.json`和`final-source-review.json`保存门禁、物理宿主保护及审阅记录。仅计划/文档与目录摘要在最终实际运行后收尾，冻结产品源码摘要与最终执行输入一致。TLS组读取探索新增文件已撤回且未删除任何开工基线文件；没有改变原安装器、systemd模板或既有业务资源。

下一步以真实IAM/正式UI和两用户预算继续组合验证；完整开通、共享、硬配额、目录事件撤权和恢复按原矩阵执行。没有发布镜像、提交或推送，也没有修改ln现有容器。

## 37. ln隔离双用户预算、文件隔离及选择性撤权（2026-11-09）

沿用户已经确认的实现继续，并继承“在ln测试，不修改现有容器”的明确边界。本轮复用§36的原生KVM owner流程；每轮新建客户机、独占覆盖盘/种子/密钥和准确loopback转发，客户机内独立Docker/systemd，不挂物理宿主目录、业务Docker socket或网桥。ln只读预检不把swap算作可用RAM，VM仍2vCPU/2048MiB。两轮均正常关机并定向回收，宿主十项基线全部一致。无既有容器启动/停止/重建、业务文件权限修改、镜像发布、提交或推送。

### 37.1 实现与测试修正

生产修改只有 `modules/gopeed/gateway/http.go` 的已知容量失败分支：当 `control.ErrCapacity` 已明确证明人数或内存预约不足时，返回503、`X-ANAS-Download-State: capacity_full` 和等待活跃实例停止后重试的提示。没有返回其他人员、实例、任务、文件路径或占用数值，也不把未知运行时错误标为容量不足。不增加新服务/依赖、持久排队、抢占或容量自动扩大；现有身份、文件和hostd授权不变。

确定性 `TestGatewayCapacityFailureIsSpecificWithoutLeakingOtherUsers` 在修改前因人数/内存提示笼统失败，修改后相同断言通过；运行时失败对照继续只给通用错误。前后日志分别为 `capacity-message-before.log`、`capacity-message-after.log`。

新实装测试为两个不同anchor分别准备实际UID20001与20003、各自Home/Downloads、state、配置和IPC、独立后端token和停止状态容器。身份观察是明确合成数据，但生产DirectoryPreparer、Core冻结/投影、root anasd HTTPS服务与令牌、非root网关、systemd hostd及内核限制、两真实Gopeed API引擎均实际执行。没有用运行时替身、root直接release或同一引擎代理成双用户。

首轮r1在跨用户DELETE断言处失败：固定Gopeed源码的 `Downloader.Delete` 对过滤器未匹配到任务时返回nil，接口因此返回200/code0。状态码本身不能证明越权，亦不能证明安全。r2改为从真实原属主接口独立读取目标任务仍done、检查原文件内容不变，并新增“本人额外任务必须能实际删除”的正向对照；未修改生产删除逻辑或取消隔离要求。原r1失败日志保留。最终r2同时包含新容量提示并检查实际HTTP标识。

### 37.2 原生实装结果

| 场景 | r2实际观察 |
| --- | --- |
| 同一人四请求并发唤醒 | 四请求均200，准确容器的Docker start事件只有一次；未创建其他实例 |
| 人数上限1、预算640MiB | Alice运行，Bob连续请求均503/capacity_full；Bob保持created及原generation，Alice原generation不变 |
| Alice普通退出 | 任务和运行名额仍保留，Bob仍不能抢占 |
| 网关重启后人数上限2、预算384MiB | 实查已有Alice仍占256MiB，加128MiB控制面额度已满；虽有第二人数名额，Bob仍被拒绝。没有以瞬时free/swap推翻管理员预算 |
| 仅网关更新预算640MiB | 两人可以同时运行；网关重启使旧cookie失效但不重启Alice，引擎原generation保持 |
| 任务和文件隔离 | 两独立任务库；本人API和文件读取成功，跨用户GET/文件读取拒绝，选择头/token不能切换主体；跨用户DELETE不改变原任务及文件，本人删除正向对照实际生效 |
| 实际文件 | Alice/admission.bin、Bob/bob.bin各151552字节，内容SHA-256均为`4e12360e247fb2a5e2c58ff99b68ef93d5dc8e30db38ebf0fb0de659f95f8c56`；分别UID20001/20003、GID20000、mode0600 |
| 正在传输的Alice文件撤权 | 已收到正文后发送签名策略事件，实际响应仅20292/151552字节便终止；不是请求开始前拒绝，不把缓冲中已发送字节解释为可收回 |
| 选择性停机 | 真实worker经anasd/hostd确认Alice退出，Bob仍ready、generation不变且原任务可读；没有误停旁观用户 |
| 恢复 | Alice旧cookie401，新认证未恢复时403；准确CSRF恢复204且本身不启动，后续本人请求才唤醒并读取原任务。Bob和两人文件保持 |
| 权限与作用域 | 独立UID/凭据，精确本人用途和应用挂载，没有Docker/hostd socket及Home根挂载；root元数据对象反例仍通过 |
| 运行与清理 | TestGopeedInstalledMultiUserHTTP在151.87秒PASS；12项checks全true，guest/QEMU退出0、正常关机、无强制quit、cleanup_errors为空；两轮物理宿主10项基线均相同 |

预算调整通过测试管理员修改既有网关运行配置、停止/重启准确网关实现，验证的是启动恢复和实际准入，不冒称正式plan/apply配置变更流程。测试文件响应16KiB/s/全局32KiB/s是用于稳定观察截断的夹具值，不是吞吐性能结论。网关发生stream撤权时上层测试TLS代理记录unexpected EOF，与实际截断相符，不忽略或改为全部成功内容。

### 37.3 制品基线与未覆盖范围

开工HEAD `feb3934a65ecfb66c6832bd8de9af2125412568e` 加当前工作树逐文件快照，保留其他主题修改。复用此前已核验的Debian13基础镜像和固定工具，客户机Docker28.5.1/Compose2.21.0/systemd257；当前产品/测试离线编译。Gopeed为固定commit加原listener补丁的API测试构建，正式Flutter UI仍不在本轮制品内。

本机临时证据根 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-multi-20261109-e1sb865u`，最终ln独立证据目录 `/data/anas-fa-native-20261109.H3OBVIRB`。后者仅保留该轮输入与报告，VM磁盘/种子/密钥/端口已经回收；本机临时副本不是共享耐久档案。`r2/reports/multi-checks.json`列出每项结果，`result.json`区分测试、退出及清理；`host-baseline-comparison.json`保存两轮宿主前后对比。

| 产物 | SHA-256 |
| --- | --- |
| 最终输入归档 | `1ffe370355fb177e8ba11aade7b6c2ac8ed3db2c713663a20c3716b80bc8cc0a` |
| 实装日志 | `1a62d0d1bc4ae294a918fb6a9e73daec85f1dfd264d090750b12fa3896ed0411` |
| 实际网关 | `ca7b2b783b95b33a8770d97cb757ebdc00945a3f03eb7b365a466ab526501a21` |
| 安装测试二进制 | `97c66c48c045f7f5496e78d841675dd8167399c1082114f7d89d866d583ba503` |
| anasd | `aedda2c2c1a48f94ea24e095aac2bb8f36399fb176e66911916b2ca7d2865ba3` |
| hostd | `81614468feb85f8663498a261913eb01356491e38ee96d313e78b96d658fd763` |
| 固定API引擎 | `7c67e713e6ed145eed62c1d7d2190efc2faf335eca7e4fc54b61a5c848068bd6` |

实际产品源码与最终执行摘要相同；最终运行后共享测试和guest脚本只增加/纠正TEST_CASES追踪注释，未改变Linux逻辑或断言。r1的错误状态码判据在r2前修正并重新实际运行，不将单测或编辑代替复测。

本轮仍为两个合成人员和合成签名OIDC；未验证Casdoor/LLNG/正式UI、真实AD与此多用户HTTP链同场、正式开通/plan/apply、多用户持续BT/做种、饱和稳态带宽、OOM/CPU/PID触限反应、正数硬配额、公共分享或完整备份恢复。两人不同UID共享GID20000是夹具的AD主组模拟，不代表真实Winbind映射验收；原真实AD/SMB实验保持原范围。GPD-R-006/009/014/020/027/043/051/054新增准确的e2e级子集追踪，不把这些完整要求或正式0/54矩阵自动标为完成。

### 37.4 回归与下一动作

新增GPD-T-008为真实两用户安装子集，GPD-T-009为容量诊断契约；共享FILEACCESS用例仅更新被复用测试源码的审阅摘要，不加入人数/网络需求。最终结果如下。

| 检查 | 结果与范围 |
| --- | --- |
| 全部Gopeed包回归 | go test -count=1通过；容量提示修改前失败和修改后通过证据保留 |
| auth/control/gateway/service竞态 | go test -race -count=1通过 |
| Runner受管实例/文件/限制 | 定向go test通过；Linux安装用例的普通平台skip不当作实装通过 |
| Linux AMD64静态与客户机shell | go vet和bash -n通过；当前二进制均实际离线构建 |
| 原生双用户实装 | r2十二项checks全部true，测试/guest/QEMU成功；r1失败和删除语义修正依据保留 |
| ln保护与回收 | 两轮各十项基线均相同；复核最终无本次qemu进程、覆盖盘、种子、密钥或转发文件残留 |
| 用例目录 | review-diff及逐文件基线审阅后，只更新受影响的GPD-T-003/004/005/007、FILEACCESS-T-023和新增T008/009摘要；两主题38个active目录检查通过，非38项正式需求完成 |
| Module/Contract、共享构建输入 | 生成/check通过；共享构建是静态门禁，不声称本轮重建了完整产品UI镜像 |
| 需求覆盖/状态、计划状态、文档状态 | 均通过，正式矩阵不变 |
| 站点和差异 | npm run docs:build通过，仅既有大分块提示；git diff --check通过 |
| 全仓catalog | 仍有既有MAILMOD-T-083、TEMP-T-021实现摘要差异；未修改无关主题或代签摘要 |

审阅与门禁证据为本节目录内的reviewed-current-source-tests.patch、reviewed-digest-changes.json、final-regression.json、final-gates.json、final-executed-match.json及各检查log。final-source-review.json记录本轮前后SHA；开工基线文件没有删除。新增源文件仅为两用户测试和独立客户机脚本，产品行为变化仍只有已知容量失败提示。


下一步接入正式IAM及一致版本的官方UI，并继续真实目录事件、共享和恢复；现有两用户测试保持为可重复回归。仍仅使用独立测试作用域，不操作ln现有容器。

## 38. 中断恢复、原生 LLNG 与官方 UI 联调（2026-11-09）

继承用户“在ln测试、不修改当前容器”的授权范围。本轮先恢复 `ANAS@whl-mbp` 并读取此前 `/data/anas-fa-native-20261109.SF3SOMHO` 的最终报告：前轮在固定LLNG镜像加载时超时失败，而非测试仍在进行；VM正常关机、清理通过、十项宿主基线全部一致，已无该轮进程/磁盘/密钥。没有把先前断线时的未知结果补写为通过。

本轮仍使用每次新建的原生x86 KVM客户机，2vCPU/2048MiB，无swap；物理宿主只读预检/基线，不连接宿主Docker socket做写操作。原镜像/源码/工具均使用已有固定摘要资产，无生产凭据或外部用户。每轮客户机独立导入Docker镜像、安装既有systemd hostd和当前anasd/网关，退出后定向回收覆盖盘、密钥与转发。

### 38.1 联调内容与修正

- 实际 LLNG 2.23.4 原生软件处理 Demo 用户表单、授权码、S256、nonce、签名与退出。没有测试token endpoint/JWKS替身；但人员及文件映射仍为合成数据，不是正式Samba AD或完整ANAS LLNG Module镜像。
- Gopeed UI 来自固定1.9.3官方发布包，核验发布包/二进制摘要、嵌入文件hash及提交 `a5cd53f94c18ac65add684b1113fa5f0b47cc4da` 后，将771个UI文件原样嵌入同提交源码加原Unix socket补丁的引擎。浏览器还逐项核对收到的关键资源，不使用API占位页、伪造表单或直接POST创建任务冒充UI。此方法不是重新构建Dockerfile中Flutter阶段，完整构建流水线仍须单独验收。
- 浏览器用例只接受本次owner发布的准确origin/issuer、临时证书SPKI和loopback转发，阻止其他资源来源。两个独立context实际填写原生登录页面，再操作官方Flutter的链接输入、解析确认和下载按钮。后端凭据不得进入浏览器请求或API正文。
- 原40秒普通Docker操作预算不适合导入九层镜像。只为固定、已校验镜像导入提供180秒有限设置预算，不改变产品启动/停止期限或普通容器操作超时。r1导入通过后仍失败于discovery，未跳过就绪检查。
- 上游入口的PORT参数只改sites-enabled-orig，未将已有sites-enabled端口改掉；当前固定镜像没有自动恢复这些已存在文件。本轮仅修正隔离夹具的生效nginx配置，并要求discovery精确issuer相符；不以进程存活冒充协议就绪。
- r2真实两人登录、UI提交下载和任务/文件隔离通过，退出断言失败。固定Issuer源码证明：没有id_token_hint时必须确认，即使RP配置LogoutBypassConfirm。修正浏览器用例为完成真实原生确认，仍要求一次性state/浏览器绑定回调及再次授权需IAM交互；不向URL披露ID/access token、不关闭提供方确认。LLNG后台TLS沿正式Module的PERL_LWP_SSL_CA_FILE机制只读信任本轮证书。
- 常规输出不再打印原生访问日志中的授权查询参数；失败日志仅存客户机root-private证据，摘要进入普通输出。浏览器失败报告限定阶段、去查询URL、控件元数据及执行脚本摘要；不存在生产Cookie/JWT导出。

以上修正发生在测试接线和诊断，不改变产品身份、文件授权、后端token、系统权限或配置容量。需求文档开头原“仍是旧private”的过期实施描述改为引用当前计划，正式54项矩阵逐字保持，不新增或缩减验收要求。

### 38.2 原生轮次与证据

前轮输入和结果已恢复到本轮证据的 `recovered-previous/reports`。本轮r1保留加载已过、错误端口未就绪的失败；r2保留两用户成功子项和错误的无确认退出预期。两轮均正常关机、cleanup通过，物理宿主十项基线相同。r3使用修正后的原生确认和只读CA交付，最终 TestGopeedInstalledLLNGOfficialUI 在363.19秒通过：浏览器八项检查、客户机七项检查、实际磁盘/身份、guest/QEMU退出、清理和宿主十项基线均通过。本轮三次VM均正常关机且定向清理，前轮恢复报告也确认无残留；没有删除失败轮次。

本机受控临时证据根为 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-iam-ui-recovery-20261109-06gm7kxk`，包括开工逐文件基线、源码审阅、每轮输入与原始结果。它不是共享耐久档案。前轮UI提取脚本和原发布资产证据仍在 `anas-gopeed-iam-ui-20261109-jy3q8on4`，其失败报告不覆盖。

正式发布包zip SHA-256=`52444c86ffb5152c89d1c3a3b074285c4ef6dd3dabc9d4ae097cc703e0fa3e15`；其中原始二进制=`8a581d66d1420f9cd188a0cfe1324e26bbaf3270aa251e08158deb685066f208`；本轮含相同UI的补丁引擎=`400c5d8846d93f0f8aeaccb8aae71da59cb0241a6cfce874eabd0d9498548863`。LLNG image/config digest=`sha256:4b23395bdbb0d3075d51792e6737bff5a83dcf8a43daf9d25435ac0a08a14ffd`，本轮压缩归档SHA=`593d40050d431ce012eff3d10b2d88c1235bedb834a48a7920cd2fcc6c44c379`；归档压缩不同不以此替代内层config/layer摘要核验。

当前新增GPD-T-010覆盖上述有边界的浏览器/原生协议安装子集，并非Casdoor/真实AD、完整Provider镜像、官方UI所有设置/协议、真实目录事件、共享、硬配额或恢复完成。最终实测及回归门禁见下节，正式矩阵不因单个子集通过而自动完成。

### 38.3 最终原生观察与制品

| 场景 | r3实际结果 |
| --- | --- |
| 原生协议 | LLNG原生表单/授权码/token/JWKS运行，无合成token endpoint；discovery issuer精确匹配，应用检查签名、S256、nonce与目录形状anchor |
| 官方UI | 两个独立浏览器context加载固定官方Flutter视图，关键JS/HTML按实际响应SHA比对，通过官方输入/解析/下载控件提交任务 |
| 本人文件 | Alice与Bob各完成151552字节，内容SHA均为`4e12360e247fb2a5e2c58ff99b68ef93d5dc8e30db38ebf0fb0de659f95f8c56`；UID分别20001、20003，GID20000，mode0600，实际磁盘独立核验 |
| 隔离与凭据 | 交叉任务/文件读取和受管配置写入拒绝；原后端token未进入浏览器请求或API正文，Session Cookie为Secure/HttpOnly |
| 退出 | 浏览器完成LLNG原生确认，应用state/浏览器绑定回调显示Signed out；旧访问401，再次授权出现IAM登录表单，另一人原任务保持 |
| 后台生命周期 | 普通退出后，两个人真实引擎仍Ready，任务/文件保留；控制链为实际anasd/Core/任务/systemd hostd，没有root测试直接release |
| 测试/回收 | 浏览器passed=true，native检查7/7，guest/QEMU退出0，cleanup通过、无强制quit；本轮三轮宿主各十项对比全true |

最终ln独立目录为 `/data/anas-fa-native-20261109.lSQuSrwY`，只保留该轮输入/报告；覆盖盘、种子、密钥与端口已回收。脚本和当前执行源码摘要一致，未在最终测试后改行为或断言。浏览器脚本SHA=`e72ae652df03b28c07eaffe2a4bec74f427dd4f0bfde144937fbfdf60ad38b40`。

| 产物 | SHA-256 |
| --- | --- |
| 最终输入归档 | `9db8b8d7bb5b4903807fe2f387e6aabfcc25b1623ecf3e25ee7ccbdf65586b23` |
| 原生执行日志 | `d58f9707ae185eb9d937384ae2642b71a53c570ad29f17e61d0e5147f8531d8e` |
| 测试二进制 | `4767c95869eca0d89bc7ebabb5f15dfdde4310cac4a551243229b14632a17d76` |
| 实际网关 | `d249f8baa296eee74fb208597de8deb7574be74259ef14c356012695b73fcb7b` |
| 官方UI补丁引擎 | `400c5d8846d93f0f8aeaccb8aae71da59cb0241a6cfce874eabd0d9498548863` |

### 38.4 回归与下一动作

本轮没有修改产品认证/文件授权代码以迁就测试。正式54项需求矩阵与开工基线逐字相同；只纠正过期状态说明。新增T010及共享测试摘要已经三层diff与开工副本审阅后生成，不把普通平台跳过安装测试算作通过。

| 检查 | 最终结果与边界 |
| --- | --- |
| 全部Gopeed包回归 | go test -count=1通过 |
| auth/gateway/service竞态 | go test -race通过；iamoidc包本身无独立测试文件，其真实验证由auth和本次原生组合调用 |
| Runner受管实例/文件/限制与inventory | 定向go test通过 |
| Linux AMD64静态检查与构建 | go vet通过，当前runner、anasd、hostd和网关离线构建通过；实际UI补丁引擎沿固定摘要资产，未冒称完整Flutter重建 |
| 原生LLNG/官方UI联合 | r3浏览器8项与客户机7项全true，实际文件及退出复核通过，native测试363.19秒PASS |
| ln保护与回收 | 补核前轮和本轮三轮均正常关机/cleanup通过，十项基线一致；最终独立复核无本次QEMU进程或VM文件残留 |
| 本主题用例目录 | GPD-T-010新增，GPD-T-003/004/007/008共享实现摘要经审阅更新；Gopeed和Fileaccess两主题39个active目录生成/check通过，不等于39项正式需求完成 |
| Module/Contract生成检查 | 通过；修改双语源页面后使用正式生成器，未手改镜像页 |
| 共享构建源门禁 | 静态check通过，不等同完整产品镜像已构建 |
| 需求归属/状态、计划状态与文档状态 | 通过，35份文档1112项归属、43份状态和168份文档状态一致 |
| 站点构建与差异 | npm run docs:build通过，VitePress16.66秒；仅既有大分块提示。git diff --check通过 |
| 全仓catalog | 仍因既有MAILMOD-T-083、TEMP-T-021实现摘要差异未通过，不修改或代签其他主题 |

证据目录保存 `preflight-regression.json`、`final-regression.json`、`final-gates.json`、`reviewed-current-source-tests.patch`、`reviewed-digest-changes.json`、`acceptance-hashes.json`、`final-executed-match.json` 和 `cleanup-recheck.log`。最终执行源码与浏览器脚本SHA逐一匹配，没有在通过之后修改行为或断言；失败轮次和旧中断证据均保留。

下一步将真实Samba AD身份和目录事件接到该原生IAM/UI链，验证人员停用、移组、持续会话撤销与恢复；Casdoor、完整ANAS LLNG镜像/部署、完整Flutter构建、共享/硬配额/BT及恢复仍按原矩阵推进。现有子集不与其他独立AD实验拼成完整组合结论。继续只操作ln新建隔离作用域，不发布镜像、提交或推送。

## 39. 真实 AD／Winbind 接入原生 IAM/UI 与目录撤权（2026-11-09）

继续用户已确认路线，新增明确授权的 `ssh whl@finance.hlong.wang` 只读预检。finance 当时可用内存约1345MiB、未发现QEMU工具；ln约3219MiB，具备既有离线KVM流程。本轮选择ln的新2vCPU/2048MiB客户机，swap不计预算，不在finance安装工具或操作服务；两个物理宿主都不允许写操作既有Docker/业务文件。

### 39.1 当前实现与范围

新增GPD-T-011：在一次新客户机内创建真正Samba测试域/成员，以实际LDAPS账号绑定和当前Samba CLI解析anchor、SID、Winbind UID/组，由当前Core冻结投影并运行原生LLNG及其当前AnasOIDC/目录撤权插件、官方Gopeed UI与真实anasd/systemd hostd。Provider不再输出合成身份，LLNG不再用Demo用户或anchor宏；现有T010的Demo子集保留自己的原始结论。

新目录变更只能从客户机内以固定操作选择器执行，没有新HTTP管理接口，不生成测试logout token、不直接调用Gopeed撤权入口。真实DC的DSDB审计通过现有AuditFollower/normalize_change/EventJournal生成事件，LLNG原生DirectoryWatch/DirectoryRevoke执行签名策略通知。这个审计读取程序是测试专用运行入口，复用当前生产跟随/规范化/序号逻辑，但不宣称已经运行完整anchor维护daemon或正式Provider发布镜像。

验证目标：两人实际AD登录和官方UI下载；普通退出后仍运行的Alice失去Gopeed Users组时被停止，Bob保持原运行代次；再停用Bob并确认退出、保留两人的文件。完整AD重新启用/恢复、实际在途流、删除/迁移、正式apply/镜像、其他IAM、共享/硬配额/BT及完整备份恢复仍是独立未完成项，不从该子集推导。

### 39.2 有限测试与失败记录

本轮证据根 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-ad-20261109-gdv3zvyc` 保存开工工作树副本、固定资产、输入摘要和每轮结果；本机临时副本不是共享耐久归档。HEAD仍为`feb3934a65ecfb66c6832bd8de9af2125412568e`，其他主题工作树修改保留。固定Samba镜像来自已有公开源码构建缓存，archive SHA-256=`51393c76cf681870e9ab11cc14c83f126797f68ea2663858145346d5df0d53f2`、config=`sha256:1f1a83c4a00b2bb44115827a576c8de2b1e1a8502067962a4d3a458401c5557a`，检查没有旧域数据库/机器密钥。实际新域账号均为合成测试人员，但身份服务、认证协议和文件映射是真实实现，不使用生产账号凭据。

r1、r2未通过新域就绪：80秒窗口结束时域数据库/schema/人员仍在初始化，不是已证实的LDAP协议错误。r1私有日志收集将不存在文件与存在文件一起cat，错误退出导致后者未保存；r2按文件独立保留，证实上述时序。两轮均正常关机、cleanup通过，宿主十项基线一致。没有修改用户容器、绕过LDAPS检查或把测试正常退出算成功。

r3只将新域一次性设置等待扩为240秒，普通Docker操作及产品启动限制不变；该时点尚未取得最终结果。后续r3/r4的真实失败、宿主核查及继续修复见§40，旧未确认状态不再代表当前有测试运行。相关Gopeed/Samba回归、auth/gateway/Samba竞态、Linux vet及脚本语法已通过；这些不能代替本次真实组合验收。

## 40. 目录撤权客户端与真实事件链续测（2026-11-09）

继续同一已确认范围，用户允许条件不足时使用 `ssh whl@finance.hlong.wang`。本轮只读预检：ln可用内存3671112KiB、已有QEMU/KVM；finance可用1305128KiB，未找到QEMU，根盘约92%使用。继续选择ln的新2vCPU/2048MiB隔离客户机，swap不计预算，不在finance安装工具或修改服务。所有域、目录变更、Docker、网络整形均在新客户机内；不挂物理宿主业务目录或Docker socket。

### 40.1 先前结果恢复与保护边界

§39证据根 `anas-gopeed-ad-20261109-gdv3zvyc` 实际已有r1—r4结果。r4真实AD口令登录、当前Samba CLI/Winbind身份、两用户官方UI下载均成功，但随后固定目录修改客户端的exec退出1，未取得撤权成功。该轮正常关机、cleanup通过，十项宿主基线相同。不能把浏览器passed=true当作整体目录撤权通过。

r3测试失败且宿主nft摘要发生变化：before=`d7dbb2a735270b81475b163bd443fe3c204686a4d5c5d071c0f47fc2bbac7c07`，after=`774cd8ad9b70a7b64044d7c62ce118d465158dfa0f26fbce74b5424d519fae75`。其他九项（含既有容器ID/PID/generation/重启次数）一致，VM已正常退出且临时资源回收，但当轮cleanup_passed=false。旧记录缺少完整before规则内容，不能归因、补写为一致或通过；没有恢复/改写宿主规则来掩盖差异。r4保留完整前后nft文本且相同，本轮继续逐字快照，不规范化删除规则变化。

### 40.2 当前诊断与执行状态

固定目录操作脚本增加连接、查人、修改阶段及错误类型/数字LDAP结果的有限诊断，不输出密码、令牌或原始目录异常。新增只读verify选择器在新域LDAPS启动后验证同一修改客户端的绑定与两个准确anchor，提前发现测试准备失败；真实改组/停用仍走网络LDAPS和DC审计，没有改为本地数据库写入或直接发送应用logout token。

本轮基线和证据在 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-ad-followup-20261109-fdht1zw4`，复制开工工作树相关文件并保存SHA，保留所有其他主题变更。本轮r1/r2先确认固定目录管理客户端在connect阶段返回 `LdbError/NT_STATUS_INVALID_PARAMETER_MIX`。r2已使用明确DN仍失败，保留反例，没有据此关闭证书校验。固定Samba 4.23.6源码 `source4/lib/tls/tls_tstream.c` 明确要求严格TLS模式有CRL；临时CA原来只有CA/服务器证书。本轮在新测试DC内生成并校验签名CRL，设置准确cafile/crlfile并保留as_strict_as_possible；同时增加证书未包含IP主机名的失败对照。r3同一客户端连接与实际LDAP修改通过，证明没有以本地数据库修改绕开DC审计。

r3真实AD/UI两用户下载仍通过，但目录监听器未停止目标。只读原生诊断定位 `DirectoryRevoke.pm` 枚举时缺少oidcStorageOptions：固定官方LLNG配置省略oidc存储，原生Issuer的_storeOpts会复用globalStorage；ANAS插件消费显式存储配置。r4仅将相同有效后端显式声明给插件，没有配置空token库或改写生产会话逻辑；浏览器前要求监听器先提交一次成功协调。诊断未调用apply、回调或强制reconcile，没有影响当前失败断言。

r4验收增加同一事件的准确DN/属性/seq、真实cursor已提交、health.pending=0、重读状态时间以及准确实例已退出的联合证明，旁观用户generation和文件仍检查。该更强源码已重新编译，r3运行结果不能替代r4当前源码验收。r4浏览器仍通过，但联合证明超时：event_seq=2、解码后的cursor=0，整体失败并安全回收。只读原生状态显示cursor实际以十进制JSON字符串编码，Go测试原来按uint64直接反序列化会拒绝；r5改用json.Number后做严格ParseUint，不接受负数/小数/指数/null/缺项，并在原生VM先执行编码反例。

同时复核正式 `modules/llng/llng/root/root/lmConf.json`，SSO的sessions与OIDC的oidcsessions本来是分离的SQL表。r4沿官方默认设置复用了同一File目录，不是正式Module边界。r5在全新LLNG启动和首次授权前配置两套独立原生File目录，当前Issuer与Watcher共同使用准确OIDC目录；不在已登录后切到空库，不取消grant枚举或修改生产插件适配其他布局。本轮仍不冒称已测试正式PostgreSQL/完整Provider镜像。最终结果、失败依据和清理报告见本节后续收尾记录。

### 40.3 r5控制交付故障与安全基线差异

r5已通过原生cursor编码反例、严格LDAPS、真实AD两用户原生IAM/官方UI下载等浏览器检查；外层owner在SCP接收 `browser-result.json` 时，文件已创建但内容未写完，JSON解析失败并按finally正常关闭VM，因此未取得目录停机最终结论，整轮不通过。没有以浏览器passed=true补作目录通过，也没有对格式不完整的报告进行成功重试。

本轮r5的完整nft快照只相差 `f2b-sshd` 删除一条封禁IP规则；只读Fail2Ban日志有对应Ban/Unban记录，主机时区HKT/+0800，配置bantime=3600，两条日志相距约3599秒。Unban20:47:34在该轮UTC12:44:06—12:53:59窗口内；与既有安全服务封禁到期一致。其余九项（含全部现有容器状态）相同，独占VM正常退出、文件/转发/进程已定向回收，但原 `cleanup_passed=false` 和nft比较false保留。未修改/停止Fail2Ban、恢复旧规则或过滤该链以强行通过。§40.1先前r3缺失before规则原文的问题仍不能从本轮差异反推归因，继续保留未解释状态。

r6将结果交付改为完整写入/SCP临时文件后原子rename：客户机ready复用已有writeFileAtomic，owner的browser-stage原子发布，Mac到ln结果和ln到客户机结果均在完整传输后更名。它们只作用于本次独占实验路径。编译并保存当前源码、driver和输入摘要后再用新VM重跑，所有测试、数据不变断言和严格宿主基线门禁保持。r6最终实际结果如下，未将r5改记为通过。

对应证据为 `r5-nft-readonly-difference.patch`、`r5-firewall-readonly-attribution.log`、`r5-fail2ban-clock-policy.log`、`historical-firewall-hash-crosscheck.json` 以及r5原结果；后续通过不得抹去这些失败事实。

### 40.4 最终真实AD／IAM／UI／目录撤权结果

r6在新建ln原生KVM中使用当前Samba文件CLI、真实Winbind UID/组、LLNG2.23.4及当前Anas插件、核验过的Gopeed1.9.3官方UI和当前网关/anasd/Core/systemd hostd。两个账号是本次新建真实AD测试人员，不是Demo口令、静态数字身份或合成OIDC签名；此前单独子集不代替本轮联合证据。控制面收到的目录通知由实际LLNG签名并发送，没有测试root直接release、手写logout token或直接调用应用撤权接口。

| 观察 | r6实际结果 |
| --- | --- |
| 严格目录修改客户端 | 准确CA/CRL/主机名验证通过，错误IP主机名拒绝；实际变更走网络LDAPS并由DC生成DSDB审计 |
| 两用户原生登录与官方UI | 浏览器八项checks全true，实际输入AD口令、PKCE/nonce验证、界面解析/创建任务及跨用户隔离；普通退出完成原生确认和回调，不停后台 |
| 当前文件身份与内容 | Alice UID11103/GID10513/3组，Bob UID11104/GID10513/2组，取自真实Provider；两文件各151552字节，0600，SHA-256均为4e12360e247fb2a5e2c58ff99b68ef93d5dc8e30db38ebf0fb0de659f95f8c56 |
| 已普通退出的Alice移出Gopeed Users | 从真实LDAP操作开始11880ms内确认准确实例退出；对应member事件seq=2、原生committed_cursor=2、pending=0。Bob保持Ready和原generation，没有误停 |
| Bob账号停用 | 从真实LDAP操作开始12159ms内确认准确实例退出；对应userAccountControl事件seq=3、committed_cursor=3、pending=0；两人原下载文件保持内容一致 |
| 内核/服务与元数据 | 当前真实systemd hostd/Core任务链执行，root只读登记状态的错误owner/链接/替换反例及cursor编码反例通过 |
| 整轮结果 | TestGopeedInstalledADLLNGUI在569.06秒PASS；九项联合checks全true，guest与QEMU退出0、正常关机、未请求强制quit、cleanup_errors为空 |
| ln保护 | 最终十项物理宿主基线均相同；独立再检查确认没有本次VM文件、qemu/SSH owner进程残留。六轮现有容器及其他八个非nft类别均一致；r5的Fail2Ban差异按§40.3保留失败 |

上述延迟是本次两次操作的实测值，不是一般吞吐或所有目录故障的SLA保证。此次验证移组、停用导致准确实例停机和文件保留；没有验证账号重新启用/重新入组后的真实浏览器显式恢复、事件进程中断/重放、共享目录、正数硬配额或完整备份恢复。

### 40.5 基线、制品及回归收尾

本轮证据根为 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-ad-followup-20261109-fdht1zw4`，最终远端独立目录 `/data/anas-fa-native-20261109.Zf1jzCNN` 仅保留本次输入及报告；虚拟机覆盖盘、种子、SSH密钥与转发已回收。本机临时副本不是共享耐久存档。失败r1—r5、r6成功、历史未解释nft差异与已解释Fail2Ban解禁均保留。finance仅进行了只读条件检查，没有在其安装软件或启动测试服务。

| 产物 | SHA-256 |
| --- | --- |
| r6输入归档 | `2ce71a69706983c5ed7460f03644b187077f85ef4fdd041d8136e60b777353b1` |
| r6实装日志 | `ca469c24d81ccead0a968b66062f603b87ef1eaea962728524560ba21cf736bd` |
| r6安装测试二进制 | `a8e54acb41b1fc8fd1461b223ccc3edd2770fa6a59605152b31bd0e7a07d36ce` |
| 当前Gopeed网关 | `ca7b2b783b95b33a8770d97cb757ebdc00945a3f03eb7b365a466ab526501a21` |
| 当前Samba文件CLI | `48961345f59915ba31afb26fa823a5a1e1ea78dc38725d9d6f05325479da79ae` |
| 固定官方UI引擎 | `400c5d8846d93f0f8aeaccb8aae71da59cb0241a6cfce874eabd0d9498548863` |
| 浏览器结果 | `41a44096e92c97f20facb6e38983ba0627a5b4894cf585b2beb9781fc8682e25` |

`final-executed-source-match.json`逐项核对当前执行源码与r6编译输入一致；后续仅更新计划、文档和已审阅的测试摘要。`all-rounds-results.json`保留每轮测试与宿主基线，`final-independent-cleanup-check.log`记录独立回收检查；driver的原子交付版本SHA保存在`final-artifact-sha256.json`，未把格式不完整结果或正常关机当成测试成功。

相关Gopeed/Samba回归、auth/control/gateway/Samba竞态、Runner文件/实例/限制回归、当前Linux AMD64 vet与测试/产品二进制构建均通过。GPD-T-011新增当前真实组合证据，GPD-T-010及共享安装用例只更新已审阅实现摘要；两主题40个active目录校验通过，不等于40个完整要求完成。Module生成/check、Contract check、需求覆盖/状态、计划/文档状态、最终站点构建和git diff --check全部通过（final-gates.json）；站点仅保留既有大分块提示。全仓catalog仍只失败于既有MAILMOD-T-083和TEMP-T-021摘要差异，不代改其他主题。两主题40项目录校验只说明追踪有效，运行/正式需求完成结论仍以本节准确范围为限。

正式Fileaccess与GPD矩阵仍为0/30、0/54：本轮没有执行完整Provider发布镜像/正式PostgreSQL会话后端、公共安装器与完整apply，也不覆盖全部IAM提供方、BT/稳态限速、共享、硬配额和恢复。不修改已确认要求，不发布镜像、不提交或推送，不操作ln既有容器/业务目录。

下一步补齐重新入组/启用后的显式恢复、目录事件失败重试和重放，再按原矩阵推进公共用途与恢复。当前真实AD文件/登录/事件停机链作为固定回归保留。

## 41. 真实重新准入、显式恢复与延迟通知重试（2026-11-09）

沿用户“继续、ln现有容器不改、条件不足可用finance”范围，先核实§40最终r6结果：真实移组/停用、准确事件cursor/零pending、实际停机及宿主十项基线均通过，临时VM已回收。本轮不重做此前失败诊断，补真实重新准入和失败投递重试的下一段链路；历史nft差异不抹去。

只读条件检查时ln可用内存3225228KiB且具备QEMU/KVM，finance可用1238040KiB、根盘约92%使用且无QEMU，故仍选ln新2vCPU/2048MiB客户机，512MiB额外宿主余量、swap不计预算；不在finance安装工具或动其业务服务。新证据根为 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-ad-recovery-20261109-64tyhaf1`，开工HEAD仍为feb3934a65ecfb66c6832bd8de9af2125412568e加工作树相关文件快照；保留所有无关修改，不提交推送。

### 41.1 本轮代码和测试范围

新增GPD-T-012及固定 `--recovery` 客户机选项，先复用已有真实AD/LLNG/官方UI下载和策略停机，再通过真实LDAPS给原Alice重新入组、原Bob重新启用。记录同一目录事件及原生政策接收者状态，先独立确认原容器不自动启动，再由新浏览器填写AD口令、核对resume_required及CSRF，通过现有同源 `/_anas/resume` 显式恢复。该POST本身不能启动；仅后续本人任务查询才触发当前Core/hostd唤醒并核对原task ID和文件。恢复调用是浏览器对现有受管API的显式动作，不冒称官方Flutter已新增恢复按钮。

随后仅在既有测试TLS代理的准确POST backchannel路径返回503，其他登录/API不受影响。实际AD再次移组后，原生LLNG的pending必须保留原cutoff且不提交事件；精确核对UID/argv后只重启本次非root监听器，不能重启整个IAM或删状态。再次真实入组期间，旧pending/cutoff仍保留；新浏览器context真实认证晚于该cutoff后恢复投递，由原生worker重签和发送，不伪造通知或调用应用撤权接口。最终要求旧cookie失效，新授权和旁观者保持运行代次、task ID与文件，原生cursor提交、pending归零。

会话范围按SID区分普通通知；subject-wide策略仍使用真实捕获的CAEP cutoff。阶段交换沿此前原子文件交付，只允许固定文件名/schema/阶段，不新增网络测试控制API，不导出cookie或JWT。运行检查、浏览器结果、guest/QEMU退出、清理和宿主基线仍分别判定；测试尚在执行，当前不记为通过。

### 41.2 只读控制通道超时记录

r1在新客户机解包/设置期间，外层owner的一次8秒SSH只读ready探测超时并按finally结束测试；未进入恢复场景，不能算通过。客户机正常关机、无强制quit、cleanup_errors为空，十项物理宿主基线相同。r2仅为明确的只读就绪/原子结果探测捕获短暂超时，仍受原有全局阶段deadline限制；写操作、产品启动/停止限制和真实断言不重试、不放宽。每次读超时独立计数记录，失败r1和它的原始输入保留。

### 41.3 准备失败的诊断与有限环境修正

r2真实AD与LLNG就绪，但在Core一次性应用权限准备阶段失败，尚未进入浏览器恢复。原错误将执行失败、期限和非法ack合并为同一句话，没有足够证据确定是否由vfs复制完整大镜像耗时导致；不把该假设写成已证实原因。该轮正常关机清理，宿主十项基线相同。

Core现仅保留安全的本地context错误因果，并将应用准备诊断分为期限、取消、执行失败或非法ack；不传播原始输出/cause或修改权限、期限、重试行为。新增FILEACCESS-T-030用私密哨兵和false/额外/重复JSON反例证明分类不会泄露内容，单元及现有FileAccess测试通过。r3因本机编译缺少errors导入而停止于输入归档阶段，未创建远端作用域；修正导入并通过预检后用r4执行，不使用旧二进制复测新源码。

r4在新原生ext4客户机的Docker明确采用overlay2并检查实际driver，不再为每个一次性准备容器通过vfs复制含官方UI的大镜像。原有非recovery夹具默认vfs保持，宿主Docker及业务容器不动，产品30秒准备预算不变；overlay2不可用时仍失败，无静默回退。此为隔离实验存储后端选择，不宣称修复了尚未确认根因的r2故障。

### 41.4 重新准入状态读取反例

r4已在overlay2客户机中完成两人实际AD登录/官方UI下载、移组和停用停机；恢复阶段的“actual directory readmission not reconciled”断言失败，整体未通过，尚未进入显式resume或投递故障。VM正常关机清理，十项宿主基线一致。

本地使用原生Perl JSON模块复现：对数值flag执行现有正则校验后，JSON可以输出字符串"1"/"0"；旧测试读取器只接受int，会把有效政策记录当作不可读。修正仅属于测试观察器：用json.Number接受准确的0/1两种表示，不接受布尔、空值、yes、2、负数、小数、指数或前导零字符串；匹配重复/其他人员也拒绝。新增纯Go反例通过。r4未保留该政策原文件，故不将本地复现写成唯一已证实根因；本轮补齐失败时原生policy/health/cursor/pending的私有快照，以免再次丢失判断依据。r5保持产品代码、准入规则、期限和事件断言不变，重编译测试后再运行。

### 41.5 最终真实恢复与重试结果

r5最终 `TestGopeedInstalledADRecovery` 在603.03秒通过；官方UI首阶段浏览器8/8、恢复阶段浏览器8/8、客户机12/12检查均通过。输入及编译源码SHA与最终工作树匹配。恢复阶段使用原实例/原task ID和原内容，不新建替代下载；只读管理观测与浏览器结果各自独立。

| 场景 | r5实际观察 |
| --- | --- |
| 原生身份与原文件 | Alice UID11103/GID10513，Bob UID11104/GID10513；官方UI各完成151552字节，内容SHA均为`4e12360e247fb2a5e2c58ff99b68ef93d5dc8e30db38ebf0fb0de659f95f8c56`，初始实际文件0600；恢复结束内容仍逐字相同 |
| 初始真实撤权 | Alice移组15957ms、事件2/已提交2/pending0；Bob停用14260ms、事件3/已提交3/pending0；另一实例运行代次和原文件保持 |
| 目录恢复 | 真实LDAPS重新入组/启用，原生状态及事件收敛后两个原容器仍停止；新登录也不自动启动 |
| 用户显式恢复 | 新真实AD认证后任务访问仍403；错误CSRF403且要求保留，正确同源resume204。管理API独立确认两个容器代次仍是原停止代次，然后才发布wake阶段 |
| 后续本人请求 | 两个原实例进入新的运行代次，浏览器读回原来的done任务ID；不是重新创建任务或重新下载替代内容 |
| 通知投递失败与重启 | 只对真实backchannel POST返回503，事件6对应通知失败4次；监听器按准确UID/argv/PID停止重启后pending及原cutoff保持，事件未提前提交 |
| 再次准入与新认证 | 在旧通知仍未交付时重新入组，新浏览器context执行真正重新认证；Gopeed持久授权时间被独立核对为晚于被保留的旧cutoff |
| 延迟补发 | 取消503后，由原生监听器重签并交付2条原通知，事件位置提交到重新入组的7且pending归零；旧cookie访问401，新Alice及Bob仍能访问原任务，两个运行代次未改变 |
| 数据与安全边界 | 两份原内容保留；未将回调、CSRF、签名、主体或文件权限检查关闭；没有生成测试logout token、直接调用应用撤权或导出cookie/JWT |
| 实际Linux辅助反例 | 本轮客户机独立执行准备错误分类、回调故障路径和Perl数字flag观察器三个纯测试，全部通过；与主安装结果分开记录 |

真实独立VM为r1/r2/r4/r5：四轮均正常关机、QEMU退出0、cleanup_errors为空，十项宿主前后基线全部一致。r3仅本地归档前的预检失误，未创建远端目录或VM。最终额外只读复核无本次VM文件、进程或三个loopback转发监听器残留。保留所有失败记录，未用后续通过覆盖r1探测超时、r2准备失败或r4状态观察器失败；也未把历史§40的nft差异改写成通过。

最终ln证据目录 `/data/anas-fa-native-20261109.wi7bj4jb` 仅保留输入和报告，不含运行中的客户机或其密钥/覆盖盘。本机临时证据根见§41开头，不是共享耐久档案。`final-independent-cleanup.log`保存最终独立核查；`r5/reports/recovery-pure-tests.log`保存客户机辅助反例。

| 最终制品 | SHA-256 |
| --- | --- |
| 输入归档 | `759f0e00bc3c902f9618781647bab0709524a7101aa91de253f3d6a849f3f0b7` |
| 原生安装日志 | `431d0a9fd4dc4421bc50ce44446872859d3c0b4568880c81005193ad23824e72` |
| 实际测试二进制 | `cc2b6d128a999a0578c37d3d5e874db2d43e11a93d0e66eee003adb066fd17d3` |
| 实际anasd | `260459f1fff5396e66457744ab3529e443bf8743a42c23c850a5297c767914b8` |
| 恢复浏览器最终结果 | `1e6a663c18a483fe74f786defafb4cb8d51c7877635413ce0be473d34e2ca746` |

### 41.6 回归、生成检查与准确剩余项

Gopeed/Samba相关包、Runner文件/受管实例/limits/inventory回归通过；认证/生命周期和准备分类/原生flag观察器的竞态测试通过；Linux AMD64 vet、实际AMD64 runner/anasd以及ARM64 anasd构建通过。当前产品变更仅为两处Core准备诊断，不改变既有安全决策或延长期限。原生状态解码、只读探测重试、overlay2选择和失败快照均为测试环境/观察器改进。

新增GPD-T-012真实恢复与投递失败重试、GPD-T-013晚到首次策略和真正新策略的契约对照、FILEACCESS-T-030私密准备错误分类。与原有主题共43个active用例的目录生成/check通过；这不是43项正式需求已完成。共享用例摘要经当前差异审阅后更新，其他主题摘要不代签。Module/Contract生成检查、共享构建输入静态检查、需求覆盖/状态、计划/文档状态、站点构建及git diff --check通过；全仓catalog仍失败于既有MAILMOD-T-083、TEMP-T-021的实现摘要差异。最终文档收尾后的复核日志同目录保留。

本轮恢复动作通过真实浏览器对已有受管API作显式POST，不代表官方Flutter已有恢复按钮。原任务为已完成HTTP任务，未覆盖未完成任务续传、持续BT/做种、强制OOM、全量故障/事件保留期溢出、数据库会话库重建、完整Provider镜像/安装器、公共共享、正数硬配额或完整备份恢复。正式矩阵仍0/54（文件层0/30），不根据该限定子集自动完成。finance仅只读预检，没有安装工具或改变服务；未修改ln现有容器/业务文件，未发布镜像、提交或推送。

下一步将显式恢复操作接入面向用户的页面，并继续验证未完成任务的受控恢复；公共共享和硬配额等仍按原矩阵推进。

## 42. 可见恢复入口与未完成HTTP任务续传（2026-11-10）

继续§41已经确认的下一步，不兼容旧private，不新增守护进程/任务副本或Flutter依赖。先核对§41最终原生恢复与清理报告及当前源码，再实现普通用户可操作的授权恢复页面，保持官方Flutter资源原样。

### 42.1 实现和既有判定依据

`modules/gopeed/auth/recovery.*`由原登录边界提供。新的有效登录在resume_required/stop_pending时访问根页面，显示确认页而不获取引擎后端；固定 `/_anas/recovery` 可复查当前状态，JS/CSS仍要求有效认证。页面只调用现有session/resume接口，恢复前仍验证停止确认、Origin、CSRF和当前撤权版本。确认成功后只显示“打开Gopeed”链接，不自动跳转或启动；用户另行点击才进入既有引擎入口。错误或新的撤权保持阻断，状态可手动重查，无轮询用户、Cookie/token导出、可选后端或外部return URL。

页面与静态资产均no-store，HTML用安全模板并限制CSP、frame、base及form；不包含用户名、anchor或后端凭据。恢复页提供en/zh-CN/zh-TW，复用现有语言选择函数，未声称完整UI或全局语言支持。当前上游引擎在重新加载时将未完成任务保持暂停；说明文字不承诺自动继续，也不改写上游状态恢复规则。

测试沿真实AD/LLNG/官方UI、anasd/Core/systemd hostd链，新增可见确认按钮实点与无启动独立观察。两条2MiB范围请求源只属于新客户机的已声明测试容器，以本次独占文件marker控制是否能完成，没有新的HTTP管理API：一条运行中撤权，另一条先经认证API明确暂停；使用相同task ID/目录inode/文件内容及HTTP Range日志核对真正续传，不用完成任务或新任务代替。未完成任务的精确创建/暂停/继续通过同源API，已完成下载仍由官方Flutter控件创建；二者不混称所有控件都已验收。

对应GPD-R-009/010/013/017/021/022/025/054等已有标准，正式矩阵保持0/54、文件0/30；不增加或豁免需求。新增GPD-T-014认证页面与安全反例、GPD-T-015源范围/取消及真实未完成恢复跟踪。

### 42.2 原生测试作用域和结果位置

本轮只读预检ln可用3824340KiB，具备QEMU/KVM；finance约1338084KiB、根盘92%且未找到QEMU，不在finance安装工具。继续ln全新2vCPU/2048MiB客户机，外层512MiB保留、swap不计预算，既有容器/服务/网络和用户目录不作修改。试验仍有准确marker、预置SSH主机键、独占磁盘/loopback端口和十项宿主前后基线，错误不能因正常关机算通过。

证据根 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-recovery-ui-20261110-3xtcsuxr` 保存开工相关文件字节基线、git状态、源码/资产摘要和每轮报告。开工HEAD为feb3934a65ecfb66c6832bd8de9af2125412568e加既有工作树，其他主题改动保留。恢复页单元和竞态、当前Linux静态检查及当前runner/Gopeed网关AMD64构建已通过；本轮r1当前制品的原生结果及独立清理复核已通过，详见下节；没有引用前轮通过替代当前制品。

### 42.3 最终可见页面与原断点的实测结果

r1 `TestGopeedInstalledADRecovery` 在624.60秒通过；初始真实AD/官方UI浏览器9/9、恢复浏览器11/11、客户机12/12检查通过。使用本轮新编译的Gopeed网关和当前runner，真实文件Provider、AD/Winbind、原生LLNG/目录插件、anasd/Core/systemd hostd均在同一新客户机运行。固定官方UI及引擎制品未修改，没有以另一份界面或下载任务代替。

| 观察 | 本轮结果 |
| --- | --- |
| 普通用户可见操作 | 两人重新使用AD口令登录后直接看到产品恢复页，实际点击“重新检查”和“确认恢复”，成功204后页面显示“打开Gopeed”；不是测试直接POST成功恢复 |
| 无隐式唤醒 | 页面及恢复POST之后，管理API独立确认两人的原容器仍为同一停止代次；用户点击“打开Gopeed”之后才实际唤醒 |
| 原完成下载 | 两份原task ID/151552字节内容仍在；Alice实际UID11103/GID10513，Bob UID11104/GID10513，初始文件0600 |
| 原未完成任务 | Alice两条2MiB任务分别在running/65536字节、人工pause/65537字节时记录，后续真实目录撤权停机；不是只创建元数据或等待完成 |
| 未完成内容与对象 | 重新准入前读取真实目录内容，确认至少64KiB正确且不是完整目标；保存原文件inode和字节。恢复后两个文件仍为原inode、权限0600 |
| 实际断点续传 | 固定上游重新加载为pause，浏览器仅对原active task ID明确continue；源端独立日志记录恢复后 `Range: bytes=65565-2097151`，最终完整2097152字节与固定模式逐字一致，SHA-256=`83efe4eb69121da5c96c9fbc860412e5e04a30ef49afedf05c0a3beb1cf52b98` |
| 人工暂停 | 原paused task ID在打开实例后仍pause、已下载进度相同，实际文件内容与停机时逐字相同；没有自动继续 |
| 原撤权与重试回归 | Alice移组25386ms，Bob停用13797ms，真实事件2/3及已提交cursor、pending0；后续回调失败5次和准确watcher重启保持旧cutoff，最终原生2条补发确认、cursor提交7、pending0 |
| 旧新授权隔离 | 旧cookie401，新Alice与Bob可读原任务且运行代次不变；页面改动没有削弱晚到通知保护、同源/CSRF或真实策略撤权 |
| 源单独反例 | 同一原生客户机运行Range准确字节与取消测试通过；独立于完整安装PASS，不以源码声明替代 |

补充截图为 `r1/recovery/alice-recovery-confirmed.png`、`bob-recovery-confirmed.png`，无凭据字段；只保留实验根内，不作为新的发布UI制品。三种语言的内容/回退和安全边界另由当前认证测试验证，真实浏览器使用英文；没有声称三语言逐页视觉或所有Flutter功能验收。未完成任务的创建/暂停/continue使用同源公共API，页面确认及打开按钮才是本轮新增的真实控件测试。

### 42.4 作用域清理、源码与门禁

本轮只有r1一个原生VM，最终 `probe_passed=true`、`cleanup_passed=true`、guest/QEMU均退出0，正常关机、无强制quit、cleanup_errors为空。ln原有容器、Docker配置/服务/unit、网络、卷、命名netns、防火墙及IPv4/IPv6路由十项前后基线相同。随后独立只读复核没有本次覆盖盘/种子/密钥等VM文件、owner/qemu进程或三个转发监听器残留，见 `final-independent-cleanup.log`。finance仅只读预检；未安装工具或变更服务。历史§40失败/nft差异仍原样保留，不用本轮一致覆盖。

最终远端 `/data/anas-fa-native-20261110.qN2iqF8K` 仅保留该轮输入和证据。证据根见§42.2，本机临时副本不是共享耐久档案。测试条件和原始范围没有缩减，不发布镜像、不提交或推送，不操作ln现有容器或业务目录。

| 关键制品/结果 | SHA-256 |
| --- | --- |
| 输入归档 | `8eed299fceb826f9dd1f0cdf80e1ce1e13960e8b46c488c276c421bf808def63` |
| 新Gopeed网关 | `e8ebbf1093399807cef715fd98d13f9c43a8a843331b8a49cad5d637261cabfe` |
| 实际runner测试 | `f353dae3e17a5c9ce5d1649fa84d5365c4a1b797d135d56fa4a7456a5dd41c4d` |
| 固定官方UI引擎 | `400c5d8846d93f0f8aeaccb8aae71da59cb0241a6cfce874eabd0d9498548863` |
| 实装日志 | `9df4b8daa09928e04a7e4d46c9a75516953f1e24f1b49ee90966d0a9c31ecb3b` |
| 恢复浏览器结果 | `d9c2f20852ce6a9ab2b5c92e4373405a89a5b6066b371b63f4e6851936003e27` |
| 独立源端Range记录 | `2ff88de4660c8c1b992e5609d45d6fab4a0389f2cd924197322b0bf5bd4cdfa4` |

`final-compiled-source-match.json`核对产品源码逐字相同；几个共享Go测试仅在编译后追加TEST_CASES注释，去除该准确注释后摘要匹配，没有行为变化。两份实际执行浏览器脚本的完整SHA与当前文件相同。输入、日志、浏览器及源记录分别保留摘要；没有声称所有源码字节与首次编译前完全相同。

当前认证页单元/竞态、全部Gopeed相关包、Runner文件/实例/limits回归、Linux AMD64 vet、共享构建输入静态检查通过；AMD64实际控制器/runner及ARM64控制器构建通过。原生ARM64运行和完整产品镜像未在本轮执行。需求矩阵原文未变；新增追踪后两主题45个active用例目录生成/check通过，不等于45项正式要求完成。Module/Contract检查、需求覆盖/状态、计划/文档状态、站点构建及git diff --check通过；全仓目录仍只失败于已有MAILMOD-T-083、TEMP-T-021的摘要差异，不代改其他主题。收尾日志集中于同一证据根。

尚未覆盖BT中途恢复/做种、多文件或磁盘耗尽恢复、完整发布安装/所有IAM、公共分享、正数硬配额及完整备份恢复。正式GPD0/54和FILEACCESS0/30保持，仅将本节限定结果作为新的固定回归。下一步按原矩阵继续BT中途停止/续传与人工暂停保持，仍在新隔离环境中执行。

## 43. BT分片、magnet与中途停止后的恢复（2026-11-10）

沿§42已确认下一步，复用真实AD/Winbind、原生LLNG/官方UI、恢复确认页和当前anasd/Core/systemd hostd的同一新客户机链路。当前轮只扩展受限BT测试源与联合验证，不兼容旧private、不新增产品依赖/daemon/任务库，不根据静态审阅修改生产恢复行为。

### 43.1 固定场景与独立观察

新增显式 `--bt-recovery` 场景，保留既有HTTP恢复模式。原有测试source容器同时提供准确两份2MiB私有torrent的tracker、BT握手/分片和BEP9磁力元数据；不使用公网tracker/peer、webseed或HTTP下载正文替代BT。测试代码仅用Go标准库，参考仓库既有GPRES受控peer及固定上游源码，未向产品go.mod增加依赖。

一份由torrent元数据创建、另一份由magnet创建。源端只公布前两个256KiB分片，独立记录真实handshake/metadata/request/have/bitfield；实际收到512KiB后分别保持运行和用户手动暂停，再复用真实目录移组/停用停机。恢复时要求原task ID、原目录inode、完整分片内容与暂停文件字节保持；确认恢复不自动唤醒。重新打开后只显式继续原active任务，核对源端收到已持有原分片的声明及后续分片请求、最终逐字内容。原暂停magnet在独立磁盘检查前不得继续；之后另一阶段显式继续并要求同样完成实际文件及peer元数据证明。

这是一份固定受控peer，不代表公网群集互通、所有torrent格式、BT稳态吞吐或做种验收。torrent/magnet探针经真实本人认证后的公共API创建/暂停/继续；既有已完成HTTP仍由原官方Flutter控件创建，恢复确认与打开仍点真实页面按钮，不混称全部Flutter BT控件已验收。判定依据为原GPD-R-002/009/010/013/017/021/022/025/054，不新增或豁免正式要求。

### 43.2 执行范围与当前状态

只读预检ln可用3771712KiB且有QEMU/KVM，finance约1332536KiB、根盘92%且无QEMU。继续ln新2vCPU/2048MiB客户机，512MiB宿主保留、swap不计预算；finance不安装软件。客户机Docker/网络/AD操作不能接触ln现有Docker socket、业务目录、现有容器和防火墙。沿用十项严格前后快照与准确进程/磁盘/端口定向回收，失败和清理分别记录。

开工HEAD为feb3934a65ecfb66c6832bd8de9af2125412568e加现有工作树。当前证据根 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bt-recovery-20261110-yz7s0eve` 保存基线相关文件字节、git状态、构建/脚本摘要与各轮日志。BT协议/非法请求/元数据/分片单元和竞态、Linux静态检查、脚本语法已通过；中断前r3已经完成当前权限补丁的真实联合验证，本次续接先恢复报告并独立核验源码/二进制与回收，再补时序观察反例及收尾。最终结果见§43.5—§43.7，不从辅助测试推导全场景通过。正式GPD0/54、文件0/30不变，不发布/提交/推送。

### 43.3 首轮失败与原生part文件观察修正

r1真实两用户AD/LLNG/官方UI通过；torrent与magnet各收到524288字节，peer独立记录32个16KiB分块和两个have，magnet另有真实metadata交换。Alice移组14403ms和Bob停用13151ms均确认准确事件/已提交cursor/零pending与实例退出，但随后按最终文件名读取未完成BT失败，尚未进入恢复；r1整体不通过。VM正常关机回收、QEMU退出0、十项宿主基线一致。

固定Gopeed依赖的anacrolix版本在storage/file-client.go默认启用part文件，file-misc.go使用准确的 `.part` 后缀，所有分片验证后才将同一文件对象改名。原测试沿用HTTP目标名，不符合该固定存储行为。r2仅修正独立观察器：未完成时要求最终名不存在并读.part，记录真实uid/gid/inode/mode及两个完整分片；完成时要求原inode出现在最终名、part名消失；人工暂停仍从原part读取且字节不变。补充私有JSON事实以区分路径缺失/内容错误，不能从r1缺失的磁盘快照反推唯一根因。产品没有关闭part文件、手工改名或新增兼容回退。

r2重编译当前测试后使用另一全新客户机复测；旧失败与制品保留，不能用源协议单测或正常关机替代当前组合通过。

### 43.4 完成文件权限缺陷及固定依赖补丁

r2按原生.part读取后，两个原文件确有两个完整分片，真实恢复页/唤醒及active torrent完成已执行；随后“partial recovery changed the original file object”失败，整轮未通过，尚未继续暂停magnet或后续通知回归。该轮正常关机清理，十项ln宿主基线均一致。失败观察未完整记录最终mode，不把静态推断伪称当轮全部磁盘证据。

进一步核对文件规范§3.1/FILEACCESS-R-011，普通私人文件默认0600，不能用父目录0700作为任意放宽文件默认权限的豁免。固定依赖的file-piece.go在完成提升后明确chmod到0444；file-io-common.go在PermissionDenied时也会chmod到0644重试。使用同一真实storage公开API、非root临时目录的对照已直接复现：原版完成后同一inode为0444，原本0400文件写入22528字节成功；补丁版完成后原inode/0600保持，0400写入被拒绝且对象/内容不变。先尝试上游包单测因离线缺少仅测试依赖而无法编译，原失败保留，后改用实际生产API的专门探针，不声称整个上游单测通过。

新增0002权限补丁仅删除两处主动chmod，不改变BT分片验证、part提升、任务格式或原停止/恢复行为。不自动扫描修权限，不给root或新接口，也不新增运行服务。构建时校验准确模块版本及三份原始源码SHA，复制到独立构建树再零fuzz应用；共享GOMODCACHE和此前构建制品未修改。Docker引擎构建阶段增加patch工具，运行镜像没有新依赖；r3固定引擎已由同一Gopeed提交/官方UI重新编译，不能用旧二进制代表该补丁。

私人文件验收继续要求part和完成文件均0600，没有采纳曾考虑的0444放宽。新增真实UID读取反例从实际Downloads目录描述符检查，绕过无关workspace祖先的拒绝：本人应读取完整内容，另一真实AD UID必须由Downloads/文件权限拒绝。对公共分享、外部编辑与持续做种的完整语义仍不作本轮通过声明。

### 43.5 中断报告恢复与最终真实BT结果

本次续接发现r3已经正常结束，但最终结果尚未写入计划或交付。没有重复启动此前的VM或触碰现有容器；先读取原始测试/浏览器/peer/文件对象证据，逐项核对当前产品源码、r3输入和实际运行二进制，再通过ln精确实验目录独立只读确认回收。原r1/r2失败和对应制品不修改。

r3的 `TestGopeedInstalledBTRecovery` 在559.96秒PASS，客户机14/14、初始真实AD/官方UI浏览器9/9、恢复浏览器13/13检查为true。使用真实AD/Winbind身份、LLNG原生签名及目录事件、当前Gopeed网关/可见恢复页、anasd/Core/systemd hostd和修正后的固定Gopeed1.9.3引擎；不是仅元数据、合成OIDC或测试root放行。

| 验证 | r3原始观察与本次独立复核 |
| --- | --- |
| 元数据与真实分片 | 原torrent任务与原magnet任务各收到524288字节，实际两个256KiB分片0/1；magnet有两次原生peer metadata交换。没有公网tracker/webseed或HTTP正文传BT内容 |
| 中途停止 | 一条running、一条经本人明确pause；Alice真实移组12928ms、Bob停用13868ms确认准确实例退出、事件2/3已提交且pending0。两份原part真实mode0600、UID11103/GID10513，预分配长度不当作已下载量 |
| 显式恢复 | 两人重新认证后点击产品恢复确认；页面与确认POST不启动。另行打开才唤醒原实例，原task ID保留，不新建替代下载 |
| torrent续传 | 新peer连接3先声明0xc0（已有0/1）再请求缺失块；恢复阶段只传分片2—7共1572864字节，原inode825041最终含8个正确分片、2097152字节，part名消失，mode仍0600 |
| 人工暂停 | 在torrent完成时，原magnet任务仍pause、已下载计数保持，原inode825042仍为part且与停机时逐字相同；没有隐式继续 |
| magnet另行继续 | 独立验证暂停保持后，浏览器显式continue原task。连接6先发送原分片HAVE再请求剩余块，只传2—7共1572864字节；原inode825042提升最终名、part消失，2097152字节与预期逐字一致、0600 |
| 真实文件身份 | 从实际Downloads的打开目录描述符启动两个非root子进程；本人能读完整结果，另一真实AD UID在目录/文件权限上被EACCES拒绝，不靠工作区其他祖先目录的0700掩盖问题 |
| 权限补丁正反例 | 原依赖完成把mode改为0444、0400写入22528字节成功；补丁版保留同inode/0600，0400写入拒绝且对象/内容不改。当前Linux非root公开storage API探针两项通过 |
| 撤权重试回归 | 原生回调503拒绝4次，精确watcher重启保留旧cutoff；2条原生通知被确认、cursor提交7、pending0；旧cookie拒绝，新认证与Bob运行代次、原文件保持 |

两份固定期望内容SHA-256分别为active `aaa9ce561abf37e0879de1a07436d1750f534984698c5b932391b5b4a7aed932`、paused `3248ba6a4dbf93731368c290d68c0eb0cc8bb22b28111c1bfbd9f5177081e866`。实际完整字节比对发生在原客户机，期望摘要在收尾时根据同一固定模式独立重算，不将后算摘要伪称原日志字段。原实际文件JSON及333条peer记录单独保存。

### 43.6 续传观察器的时序反例

收尾复核时，原外部摘要脚本错误地要求两条任务都用0xc0 bitfield；实际magnet在元数据阶段使用两个HAVE消息表达相同原分片。错误断言保留为收尾观察脚本失败，不据此改写原生测试。按实际两种协议消息复核后，两条新连接都在请求缺失分片前声明持有0/1，且恢复之后没有再次请求0/1。没有删减数据保留判据。

同时强化 `btFixtureResumeProofBody` 的时间与连接关联：必须有同一新连接的handshake，在首次相关缺失片请求之前已有两个原片声明；重新下载所谓已保留片、跨连接拼接、仅事后HAVE、畸形/截断记录等不能成为恢复证据。新增13组纯观察反例、另一文件不串证据检查及可选只读历史日志重放；不改变产品引擎或文件访问决策。

当前helper及反例/竞态已运行，显式指定r3原始peer日志的 `TestBTRecordedRecoveryWitness` 也通过。这个重放不是新实装轮次：r3实际运行原观察器，本次更强观察器用于重新判读同一原始日志，没有重新执行目录变更或另开VM。本次初始原r3源码摘要与全部当前文件逐字相同；之后只修改观察器和文档/catalog，产品源码/固定补丁和原生二进制未变，精确差异保存在当前证据根。

### 43.7 宿主保护、证据与门禁

r1/r2/r3三个实际VM均正常关机，QEMU退出0、未请求强制quit、cleanup_errors为空，全部十项物理宿主前后基线一致，包括现有容器ID/PID/状态/重启次数、Docker配置/服务/unit、网络/卷、命名netns、nft和IPv4/IPv6路由。r1/r2是产品/观察测试失败而不是通过；回收通过不覆盖其失败。当前额外独立只读复核确认最终准确作用域没有VM文件、测试owner/qemu进程或三条loopback监听残留。没有重置规则、重启现有Docker或修改业务目录。

原生证据根为§43.2所列目录；最终ln路径 `/data/anas-fa-native-20261110.iNeO1sXP` 仅保留输入与报告。当前续接/审阅证据根为 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bt-close-20261110-c7kmb8tk`，保存初始源码匹配、原二进制构建信息、三份原始Go缓存SHA未改证明、独立peer字节/时序复核和远端回收日志；本机临时路径不是耐久共享存档。第一版远端只读复核因系统Python没有hashlib.file_digest在计算报告SHA时失败，未执行任何修复动作；改用分块SHA256后复核退出0，本地与远端原始日志/报告摘要一致。

| 原生制品/证据 | SHA-256 |
| --- | --- |
| r3输入归档 | `69d04eb5c6b4e66ac3f69031e4cd1a06ada8dfd461148cf4878d9a97bb77079e` |
| 实际runner | `500a0b1b2028bc9297b42a5f91f4a3e0f0c50b55e3f12326e199c312779d3bd7` |
| 实际固定Gopeed引擎（含权限补丁） | `1e22ea9105e073cd03b1803307db7889a4449052342e032259f71e2c0c148619` |
| 实际Gopeed网关 | `e8ebbf1093399807cef715fd98d13f9c43a8a843331b8a49cad5d637261cabfe` |
| 原生联合日志 | `371ab80ecaf5a3a01be5ccd895337ffb1c1c65b536a7484681e002206db71022` |
| 文件对象观察 | `c1079dbc2db0e212758a338ccd9f1f0b851fd1af48b86ffff0152d104b20aa67` |
| 独立peer记录 | `de6a8cda09560701c996a5a034e7af2d09a64b227091eaedc3804602c4f9ed6c` |
| 恢复浏览器结果 | `7d77e227f252cf8685b9120ac5ad646962ecbc0aad8a83c3edf7116d0a579568` |

r3引擎的Go构建信息确认linux/amd64及固定anacrolix版本替换到独立 `.anas-deps/torrent`；原共享缓存的go.mod/file-piece.go/file-io-common.go仍符合未补丁SHA。没有原地修缓存或将旧引擎当成新补丁产物。完整Flutter/Dockerfile流水线和ARM64实际运行仍未在本子集执行，独立公开storage API验证不能冒充整个上游测试套件通过；原上游包测试因离线缺测试依赖的失败继续保留。

当前收尾已完成：13组时序/连接反例及显式r3日志重放通过（含race），全部Gopeed包、Runner文件/身份/limits定向回归、Linux AMD64 vet和共享构建输入静态检查通过。准备脚本语法通过；该脚本及补丁与r3原生引擎使用的字节一致，没有在原生通过后再改变产品行为。Module生成/check、Contract check、需求覆盖/状态、计划/文档状态、站点构建及git diff --check通过，站点仅保留既有大分块提示。

本主题已审阅源码/测试/要求差异并刷新受影响摘要，两个主题46个active用例的生成/check通过；这只证明目录追踪有效，不代表46项完整运行判据通过。GPD-T-016保留原生恢复与权限反例，新增只读观察器反例/记录重放命令；GPD-T-012/015只更新被共同BT准备代码影响的实现摘要。全仓catalog依然仅失败于已有MAILMOD-T-083、TEMP-T-021摘要差异，未替其他主题签署或修改测试。当前本次新增变更是测试观察器、有限历史日志重放及文档/生成目录，没有再次修改已经通过的生产权限补丁。

当前原生结果及收尾门禁分别存于旧根r3和新根 `current-regressions.json`、`current-witness-regressions.json`、`final-gates.json`、`executed-source-match.json`、`reviewed-bt-implementation.patch`、`reviewed-ordered-witness.patch`、`reviewed-digest-updates.json`。原样保留独立远端摘要工具不兼容及最初只认bitfield的观察错误，不把这些收尾脚本失败改写成原native产品测试失败或成功。下次不再把本BT中途恢复列为未执行。正式GPD0/54及FILEACCESS0/30仍保持，缺少公共用途、正数硬配额、所有Provider组合、完整安装/备份恢复、持续做种/稳态限速等适用判据，不能按限定子集归档。无镜像发布、git提交或推送；finance仅前轮只读预检，本次未使用。

下一步按原矩阵验证持续做种期间的空闲判定、普通退出保留上传与手动停止，再继续公共用途和硬配额；仍只用新隔离环境，不触碰ln现有容器。

## 44. 持续做种、普通退出与显式停止（2026-11-10）

沿§43已确认下一步，继续同一真实AD/Winbind、LLNG、官方UI和当前anasd/Core/systemd hostd隔离链。正式准入、网络额度、文件0600和原实例归属不放宽；不引入新产品daemon、BT代理或任务副本。新场景只验证持续做种与空闲/显式停止，不声称公网群集、吞吐或完整发布完成。

### 44.1 固定版本缺口及最小修改

先从已缓存、摘要为 `04e02cd244cfd37dfdb570b46ec2cea7ad84fdf3a0f355ea26c9abdec56bb4c8` 的同一固定Gopeed源归档核对：原 `Pause(filter)` 排除done，无法停止已完成任务的上传；BT自身Pause只限制下载，不能把它当成停止做种。当前网关仍拒绝任意config写入，本轮不以放开该接口来让浏览器调额度或运行地址。

新增 `0003-explicit-completed-seed-stop.patch`：只扩展显式带filter的Pause，对准确done/BT/uploading任务关闭其原fetcher并保存Uploading=false；原Done状态/任务记录/文件不改变，不删除任务。关闭失败或保存失败不报告成功，普通进程关闭的pauseAll路径保持原种子意图，HTTP完成任务及其他ID不受影响。现有upload结束回调与显式更新采用同一任务状态锁。不新增API或数据格式，不把UI隐藏选项当作安全边界。

固定源码的独立测试先原版失败“task not found”，再补丁版通过；覆盖既有Done/进度保留、重复已停止、错误ID/HTTP任务/缺少worker/关闭失败和普通process stop。测试只编译该固定包的生产文件及专门反例，不冒称完整上游测试。最初未关CGO导致离线缺go-libutp，随后夹具缺少名称导致nil调用；两次设置失败均保留，修正后才取得实际缺陷对照。

### 44.2 原生场景与验收边界

新增固定 `--bt-seeding`，source仍是原准确客户机服务：先通过BT向Gopeed提供完整2MiB文件，待用户真正退出且无浏览器请求超过两次30秒空闲窗口后，源端由本次独占文件marker转为leecher。它实际请求16KiB块并逐字核验Gopeed上传；错误块会失败，不能只看API uploading状态。没有公网peer、HTTP正文代替BT或用户可访问的控制端点。

新原生观察同时要求：本人done/上传意图仍有效、无上传时不误停；旁观仅完成HTTP的实例已实际空闲停止，证明worker不是一直保守不停止。随后普通退出后的原实例必须向leecher上传正确内容且generation不变。用户再次真实AD登录并以本人认证的公共Pause API停止原done任务；没有直接宿主停机或删除任务代替。确认不再上传后，原worker才应在空闲窗口内停止，原完成文件inode/属主/0600及内容保持。

持续做种配置在本次新引擎初始配置中明确选择seedKeep=true（并保留正数时间/比例作为对照），不是由测试绕过产品网关修改运行配置。原观察器读取真实工作但不续用户活动时间。该实验不证明官方Flutter已经支持选择个人做种策略或对done任务提供停止按钮；这些界面与受限配置能力仍需后续补齐。

### 44.3 执行作用域与证据

只读预检ln可用2805512KiB、具备QEMU/KVM；finance可用1216056KiB、根盘92%且未找到QEMU。继续ln新2vCPU/2048MiB客户机、保留512MiB物理余量，外层owner再次实时核验；不靠swap补预算，不在finance安装工具。客户机Docker独立data-root/overlay2，不连接宿主Docker或业务挂载。宿主十项严格前后快照和准确磁盘/密钥/端口回收保持。

证据根 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-seeding-20261110-cj4p1r6j` 保存开工工作树字节基线、固定源/界面及二进制摘要、原版/补丁反例和每轮报告。当前官方771份UI文件逐项摘要一致，新引擎及runner均重新编译；当前产品源码补丁只改显式已完成BT停止。协议源/race和Linux静态检查通过，实机正在执行，未将编译成功或源码对照当作整体通过。无发布、提交、推送。

### 44.4 首轮观察器与第二轮输入失败

r1在客户机设置时确认新测试的完整宿主IPC路径超过Unix socket限制，未将路径错误归咎产品。只停止准确标记的新客户机内测试unit，由原owner正常关机回收；修正为打开已知私有IPC目录并通过保持打开的proc-fd路径连接同一socket，不改产品路径、挂载或权限。该轮不通过，且宿主routes6严格摘要变化，cleanup_passed=false：新增两条anas_bridge本地/内核路由，其余九项及既有容器一致，nft原文/摘要相同。随后只读ip地址显示新增项均为temporary/dynamic，use_tempaddr=2；这是明确关联事实，不通过删路由、规范化忽略或更改历史报告把该轮改为通过。独立复核VM文件、进程均已回收。

r2使用当前观察器，但旧测试资产复制目录中的anchor-worker为空：DC原生日志明确ModuleNotFoundError，尚未进入身份/UI或做种验收。该轮实际测试失败，正常关机回收，宿主十项前后基线全部相同。未用正常关机冒充测试通过。

r3从当前仓库重新复制生产anchor_worker/event_journal/mail_policy及其同目录依赖和LLNG插件，记录确切SHA，先验证真实Python模块可导入。外层归档前和客户机校验后均要求固定身份输入存在且非空；单有checksums文件不能证明未列出的必需输入完整。未修改产品目录行为、TLS、时限或工作区权限，也不在finance或物理宿主安装任何软件。该时点新一轮结果待回读；续接已恢复r3/r4结果，详见§44.5。r1/r2输入和原始失败仍保留。

### 44.5 中断轮次恢复及当前复测（2026-11-10）

本次继续先恢复旧证据而不是重复启动旧VM。r3已进入真实AD/LLNG及浏览器，但任务控件阶段超时，原截图/有限控件报告保留。r4网络连接中断，客户机最终因未取得浏览器结果而失败；不是做种通过。r4正常关机、QEMU退出0且准确作用域VM文件/进程已不存在，但cleanup_passed=false：routes6从2408:8239:5601:493a前缀变为1696，其他九项包括现有容器及nft均相同。该事实不能由后续成功掩盖，不推断唯一变化原因，也没有删改宿主地址/路由来取得一致。

本轮只读预检ln可用2942896KiB，有KVM/QEMU；finance可用1341088KiB、根盘92%且未找到QEMU。仍选择ln新2vCPU/2048MiB客户机并由owner再次核对512MiB保留，不以swap代替物理预算；finance未安装软件或改动服务。当前工作树基线、r4报告副本和新测试证据位于 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-seed-followup-20261110-uq7aw8p2`。

新实验根 `anas-gopeed-seeding-native` 复用严格固定输入及owner；所有当前ANAS二进制重新离线编译，固定Gopeed引擎与0001/0002/0003补丁逐项核对，与原r4制品相同，不复制不存在或空的anchor-worker输入。保留当前浏览器的精确输入值/Tab失焦和有限API诊断；真实Flutter控件仍必需，不用直接POST完成任务代替UI。

另补固定包的独立回归：任务记录写入失败或fetcher状态删除失败均返回错误，保留原done/进度与持久做种意图，不发停止成功事件；精确停止一个已完成BT不会关闭另一种子的worker或改其持久记录。随后再加真实Bolt任务库关闭/重新打开的反例，七个顶层测试（含失败子例和八并发）及race均通过；重开后原done/任务ID/进度及Uploading=false保留，数据库0600。测试在独立复制的生产源码包中运行，仅添加专门反例，不改共享Go缓存、不改变当前原生实验的产品二进制；不称为全部上游测试已通过。

本轮原生结果、权限/空闲判定及宿主最终回收仍以新一轮独立日志收尾，测试执行前不声明通过。

### 44.6 当前新轮次的失败定位与协议配置修正

本轮r1已运行真实AD/LLNG并完成Alice登录，但官方Flutter创建下载时 `/api/v1/resolve` 返回HTTP200/code1000，没有进入实际做种断言。用户端错误被UI保留而“Download”按钮未出现，测试据此超时失败；普通受限proxy端点403没有被放开。该轮正常关机、QEMU0、cleanup无错误，十项ln基线均相同，不能把这一清理成功计为功能通过。

随后在准确固定生产源码中独立复现：测试传入只有bt键的非空protocolConfig，经原生Merge后替换整个映射，http配置不再存在；调用实际Downloader.Resolve触发HTTP fetcher空指针。用原生默认配置的正向对照则实际接收57344字节。旧VM没有记录该原始异常，故不把本地堆栈伪称该轮日志；这是已证实需要修正的夹具输入错误。

修正只在seeding夹具给同一映射补上固定版本http默认的16连接、原User-Agent和useServerCtime=false。独立生产API核对这个字面配置与原FetcherManager默认值完全一致，修正后Resolve正常读取同样内容。BT仍显式seedKeep=true，产品执行、白名单/身份、UI字节、资源限制和超时均不改，没有用直接POST任务或绕过官方按钮取得成功。

r2重编译当前runner后用另一个新VM执行，当前二进制和源码摘要另存于本证据根。旧失败和严格保护条件保持，最终结果在后续小节记录。

### 44.7 上传结束回调的持久化失败竞态

继续审阅0003时新增了实际watch路径的反例：人工Pause关闭worker后，WaitUpload回调也会写Uploading；若任务保存持续失败，旧回调不检查Put结果，能在Pause返回失败后把内存置false。固定源反例实际失败于“async upload waiter published idle despite failed persistence”，不是仅静态推测。

0003现在在原statusLock内保存之前的Uploading，只有回调写入成功才保留新值；写入失败恢复先前值并只记固定警告。显式Pause失败和异步完成写入不能相互绕过持久状态边界。没有新任务格式、持久副本、定时重试器或API；正常进程退出、任务完成状态和文件仍不变。

同一固定生产包的八个顶层测试（含真实waiter并发、七类失败/选择对照、原生Bolt关闭重开及八并发Pause）和race通过。补丁对缓存的准确上游提交文件git apply --check通过，完整带原官方UI的Linux AMD64引擎重新离线构建；源码/补丁/二进制摘要在 `async-fixed-engine-source.json`。先前r2已启动且使用旧0003，不把它的结果作为该竞态修复后的制品通过；新的产品必须以新独立客户机复测再形成最终结论。

注：原生BT驱动底层发生所有磁盘/关闭故障的完整组合本轮仍未建立；上述注入回归是生产Downloader与真实watch/存储调用边界，worker关闭异常使用明确替身。不得将其替代磁盘耗尽/OOM/断电或完整备份恢复验收。

## 45. 中断结果复核与当前做种持久化（2026-11-11）

继续既有需求，不增加兼容旧private、运行服务或共享数据库。先恢复实际工作树和中断证据，再决定能安全运行的试验。本次基线为HEAD feb3934a65ecfb66c6832bd8de9af2125412568e加既有工作树，未清除其他主题改动。

### 45.1 已取回事实与不能合并的结论

§44.6的旧完整r2已通过官方UI/真实目录、无peer空闲、退出后上传和显式停止的实际断言，TestGopeedInstalledBTSeeding运行659.66秒，peer验证上传1409024字节；但其引擎早于§44.7异步持久失败修复，且宿主containers/routes6前后不同，cleanup_passed=false，不能标为整体验收通过。已保存快照显示两个comment-atlas容器ID/启动代次改变、相关IPv6路由变化；没有足够证据归因，本任务未对这些容器下发操作，也未回滚/忽略变化。九项或八项一致不能改写成十项一致。

此前独立 `anas-gopeed-seed-resume-20261110-3euant1r/native-r2` 已使用当前修复引擎运行真实上传与原生Bolt重开，64.21秒通过、十项基线一致、正常回收。它只有合成UID和引擎/peer，不运行真实目录/IAM/Core/hostd，不能代替新补丁完整链路。初始aborted-owner因缺失必需cleanup回调在产品测试前中止，之后独立关机回收；该失败继续保留。

### 45.2 本轮安全范围

只读预检ln MemAvailable=2477432KiB，低于完整2048MiB客户机加512MiB宿主保留所需2621440KiB；finance约1297428KiB且未发现QEMU，根盘92%。不降低完整场景的预算、不清缓存、不停止现有业务或在finance安装工具。本轮选择既有独立1024MiB客户机持久化场景，owner另行实时核对512MiB保留，不计swap。

准确新证据根 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-seeding-final-20261111-3sjbb45o`。当前runner重新离线编译，固定官方UI引擎与0001/0002/0003补丁及实际源文件SHA核对；新域不存在于这个小场景，采用明确的合成身份。只运行原生Linux与独立Docker内的引擎、受控BT peer，保留只读根、cap-drop=ALL、非root身份、内存/PID限制和准确个人挂载。新作用域结果必须以实际日志及十项宿主前后基线独立收尾，不能用旧通过替代。

新增追踪GPD-T-018，代码来自此前尚未登记的真实引擎持久化测试：实际BT完成后先普通重启，必须继续上传；错误ID暂停无效；正确显式停止后再次重启，不得重新上传。原task ID/done/已下载进度、同一文件inode/内容/0600、原源容器保持。GPD-T-017仍负责完整身份/空闲/普通退出组合，两者不互相代替。正式要求矩阵保持不变。

### 45.3 本轮原生结果与独立回收

本轮native-r1使用当前runner与包含异步持久失败修复的固定引擎，`TestGopeedInstalledSeedPersistence`在73.17秒通过。不是继续旧虚拟机或重放旧上传记录；完整AD/IAM/UI场景因预检内存不足没有启动。

| 当前观察 | 结果 |
| --- | --- |
| 实际完成文件 | 本人UID20001/GID20000，原2MiB私有torrent正确完成，真实inode/内容与0600独立核验 |
| 无peer与上传 | 原生Work保留SeedingRequired；固定peer真正收到至少262144字节并逐块校验，不以API上传数或done状态代替 |
| 普通停止重启 | 原容器正常停止、PID为0且exit0后重新启动；重新打开原Bolt库仍为相同task ID/done/进度，上传意图和实际新增上传保持 |
| 错误与准确手动操作 | 错误ID暂停失败且原种子仍上传；准确原任务Pause成功后Uploading=false，对端不再收到新增块 |
| 手动停止后再重启 | 第二次正常停止/重开原任务库后仍为Uploading=false，观察窗口内无新增上传；原生Work可以判为空闲，未创建任务或替换容器掩盖行为 |
| 实际数据与旁观服务 | 总计37个已验证16KiB块、606208字节，零错误块；原任务、完成文件inode/UID/GID/0600/内容保持，source准确容器继续运行 |
| 原生与保护结果 | probe_passed=true、cleanup_passed=true、QEMU/guest退出0，正常关机、无强制quit、无cleanup_errors；十项宿主前后基线全部一致 |
| 独立收尾 | 额外只读复核没有本次VM文件/覆盖盘/密钥、owner/qemu进程或loopback监听残留；远端报告/日志摘要与本地副本相同 |

准确远端 `/data/anas-fa-native-20261111.5yPXDMY9` 只留下输入和报告，不含运行中VM或其私钥/盘。原生证据目录为§45.2所列本机临时根的native-r1；这是临时证据位置而非共享耐久档案。`independent-cleanup.log`、`final-artifact-sha256.json`及`final-executed-source-check.json`保留独立观察。当前生产补丁/引擎与执行时字节相同；实机后仅在两个共用测试文件补TEST_CASES注释，去除该注释后与基线相同，没有再次变更产品或安装断言。

| 本轮制品 | SHA-256 |
| --- | --- |
| 输入归档 | `9db1d5cb0cf11dd07bde5aa355c6ed48e2db36ba985d3ba41c6aac6167b33bd8` |
| 当前固定引擎 | `be8b2544a7d2d5a6500ed544ec9fb1a52e221efa2247abedac10850c3eefc003` |
| 当前runner | `84fa1525d39b4f26acd03fd7c03fbb914f3edf6843bfc044ce6b928c7d45e501` |
| 原生测试日志 | `b43da5d3f7cdda414627e3984155845f71315e91508c73695bc1742c8b8435bf` |
| 独立peer记录 | `536160e2dd1cd3d08f450849e1f4d57ddd4abcea545ff276f4d61d8d33b2c70d` |
| 结果 | `07472fc2405373debb427b029a872e31e68a4e932daf88aac7f81b6affff4fb3` |

### 45.4 本轮回归与仍须完成的组合

固定生产Downloader源码的8个顶层TestANAS反例/race通过，覆盖实际异步waiter写入失败、显式失败、八并发选择、另一任务不受影响及原Bolt重开；这不是全部上游测试。当前全部Gopeed包race、受控BT协议/错误payload与恢复观察器race、Linux AMD64 vet、共享镜像源码门禁通过。新增GPD-T-018目录最初因两个共用源文件缺少追踪注释拒绝生成，已补注释后重新校验，不改变测试行为或删掉实现文件以绕过门禁。

完整的新补丁AD/IAM/UI做种链路未在本轮执行；旧完整r2功能通过但宿主基线失败，且产品制品早于异步修复，不与本轮小场景拼接为整体验收。官方Flutter的个人做种策略及已完成任务停止按钮仍未交付，当前显式停止使用本人公共Pause API；公网群集、稳态限速/做种预算、磁盘耗尽/OOM/断电、公共分享、正数硬配额及完整备份仍未验收。正式GPD0/54和FILEACCESS0/30保持，原需求矩阵字节不变。

最终收尾：两个主题48个active用例的生成/check通过，新增018并保留017的完整组合范围；相关共享安装用例摘要包含此前HTTP协议默认映射补全，已对照原快照审阅，测试配置改动不影响产品容量或准入。两个共用源文件仅补追踪注释，产品代码未在原生通过后改变。Module/Contract生成检查、需求覆盖/状态、计划/文档状态和git diff --check通过；站点实际构建通过，仅保留原有大分块提示。全仓catalog仍仅失败于既有MAILMOD-T-083、TEMP-T-021的实现摘要差异，不代改无关测试。最初缺追踪注释的生成失败日志和修正后结果均保留。

`regression-results.json`、`final-gates.json`、`reviewed-inherited-shared-tests.patch`、`reviewed-current-traceability.patch`及`reviewed-digest-changes.json`分别记录运行、门禁及源码/目录审阅。要求矩阵未改；48项只是追踪目录有效，不是48项正式验收全部通过。本轮仅执行小内存原生场景，完整2048MiB联合环境没有启动；finance只读检查，无安装或服务操作。

后续先在满足原完整预算的新隔离环境复测修复后完整链路，再补齐用户可见做种策略与停止入口。不得降低预算挤占ln现有服务，也不通过安装工具或修改finance服务掩盖预检不足。本轮没有发布镜像、git提交或推送；历史基线差异和原生失败均保留。

## 46. 清理后ln的当前补丁完整做种链路复测（2026-11-11）

用户说明ln已清理并要求继续下一步。本轮只读预检MemAvailable=3072732KiB，已满足原2048MiB客户机加512MiB宿主保留的2621440KiB门槛；已有QEMU/KVM，无其他测试VM。仅在新建独立客户机运行，owner还会在实际启动前复核，不计swap、不清宿主缓存、不停止现有业务。没有因“已清理”推断可以修改当前容器、网络或业务目录。

### 46.1 当前制品与执行范围

开工HEAD为feb3934a65ecfb66c6832bd8de9af2125412568e加已有工作树；证据根 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-seeding-complete-20261111-d2anfx7f` 复制相关基线文件、git状态和SHA，保留其他主题变更。当前runner、anasd、hostd、Gopeed网关、Samba CLI和文件准备/guard等8个AMD64二进制全部离线重编译。固定Gopeed引擎SHA `be8b2544a7d2d5a6500ed544ec9fb1a52e221efa2247abedac10850c3eefc003` 与§45小场景完全相同，当前0003补丁SHA `71e122fa7a81eea02ab7eaac6e69fab003783f832eed4bb65a7422f43614fe95` 与实际构建源匹配，包含异步持久失败修复，不使用旧完整r2制品。

复用GPD-T-017和原有 `--bt-seeding` 完整场景，不新增需求、接口或产品策略。新临时AD/Winbind身份、原生LLNG及官方UI、当前网关/anasd/Core/systemd hostd同场运行。两人先由官方UI完成HTTP；Alice实际BT完成后普通退出，无浏览器请求65秒期间要求仍保留做种，而仅完成HTTP的Bob被实际空闲回收。受控peer随后验证真实上传；Alice重新认证，通过本人公共Pause停止原完成种子，只有实际无上传后才由空闲worker回收。文件内容/inode/实际UID/GID/0600及任务保留需独立核对。

原实验明确固定seedKeep及HTTP默认映射，管理员只重启准确客户机网关将观察idle窗口由3600秒设为30秒，两个引擎代次不得变化；这不是产品plan/apply或用户可见设置页验收。停止操作仍是认证浏览器调用公共API，不宣称Flutter已具备完成种子的停止按钮。完整运行、失败及宿主十项严格前后基线和定向清理必须分别收尾，本轮最终完整场景与独立回收已通过，结果见以下小节；此处保留执行前范围。未发布、提交、推送。

### 46.2 当前补丁完整链路的真实结果

r1 `TestGopeedInstalledBTSeeding` 在588.19秒通过，当前客户机11/11、初始官方UI浏览器9/9和重新登录停止浏览器3/3检查均成功。不是§45小客户机结论拼接、旧日志重放或使用旧0003引擎；本轮采用当前新编译的管理/控制代码及经过固定源码核验的修复后引擎，当前489份可执行源摘要逐项相同。

| 场景 | 当前观察 |
| --- | --- |
| 真实身份与正式入口 | 新测试域LDAPS、成员Winbind、当前Samba CLI身份准备、原生LLNG 2.23.4、官方Gopeed 1.9.3 UI及实际anasd/Core/systemd hostd在同一原生x86客户机运行；Alice UID11103/GID10513及Bob UID11104/GID10513来自实际Provider |
| 初始本人文件 | 两人经官方Flutter表单各完成151552字节HTTP文件，内容SHA `4e12360e247fb2a5e2c58ff99b68ef93d5dc8e30db38ebf0fb0de659f95f8c56`，本人任务/文件隔离和凭据不进浏览器检查通过 |
| 真实BT完成 | Alice准确原task经受控BT peer下载完整2097152字节，done且保留做种意图；实际内容、属主和0600核对，不使用HTTP正文代替BT |
| 控制面重启 | 只重启准确测试网关并设置30秒观察窗口，两个已有用户引擎generation保持；它不是正式配置plan/apply验收 |
| 无peer空闲对照 | 普通退出后无浏览器请求65秒，没有实际上传；Alice仍Ready且generation不变，Bob仅完成HTTP、确实被idle worker停止，避免用全都不停止掩盖错误 |
| 普通退出后上传 | 准确source通过测试专用marker成为leecher，实际请求并逐块校验Gopeed上传，Alice仍为原运行代次；79个16KiB块合计1294336字节、无错误块 |
| 重新登录和手动停止 | Alice经真实AD/IAM重新认证，以本人公共Pause API停止准确done任务；Uploading=false而done/task ID保留，浏览器3项断言通过，不直接停容器或删除任务冒充 |
| 真实停止与空闲退出 | 对端停止收到新增块，随后原idle worker使原实例退出；确认原container generation、文件inode/UID/GID/0600及完整内容保持 |
| 当前systemd/受限启动 | 测试包含实际Core队列、systemd socket/服务隔离、hostd网络及目录证明；原有身份/owner反例和准入限制没有关闭 |

独立peer摘要保存在 `independent-peer-summary.json`，原始记录共260行（announce/握手/下载piece/HAVE/bitfield/上传块），不是API速度推断；其中上传79块逐字校验，128块BT下载对应原2MiB内容。不用小流量或固定peer对外声称稳态带宽已验收。

### 46.3 ln保护、完整性与制品

本轮仅新建一个2vCPU/2048MiB原生KVM客户机。owner实际准入时MemAvailable=3086704KiB，保留512MiB预算；没有创建较小客户机来冒充完整场景、借swap超卖或在finance安装工具。外部网络仅本轮loopback SSH/浏览器转发，客户机不共享宿主业务目录或Docker socket。用户清理前的历史结果不作为当前宿主基线，本轮重新取得before/after。

结果 `probe_passed=true`、`cleanup_passed=true`、正常关机、QEMU/guest退出0、无forced_quit和cleanup_errors。现有容器ID/PID/状态/重启次数、Docker配置/服务/unit、网络、卷、named netns、防火墙及IPv4/IPv6路由十项严格前后相同。额外独立只读复核准确作用域下VM文件、owner/qemu进程和三条监听均不存在；远端报告、原生日志及peer记录SHA与本地副本一致。没有改写宿主规则或忽略差异；§40/§44/§45历史失败和基线变化原样保留。

准确远端作用域 `/data/anas-fa-native-20261111.nC0iMrUo` 仅保留输入和证据，没有运行VM或其密钥/盘。当前本机临时证据根见§46.1，不是共享耐久档案。`executed-source-sha256.json`、`final-source-match.json`、`native-input-binaries.json`、`final-artifact-sha256.json`、`independent-cleanup.log`记录源码、执行输入及收尾；全部生产代码和当前测试逻辑未在此通过后改变。

| 制品或证据 | SHA-256 |
| --- | --- |
| 输入归档 | `a348616fff240bf26644d811ae5f033b27de19e1f9c11cfb012ceb2de72bd2ac` |
| 当前固定引擎 | `be8b2544a7d2d5a6500ed544ec9fb1a52e221efa2247abedac10850c3eefc003` |
| 当前Gopeed网关 | `64d1172f73dcc2372a81633b5e124cea5b84aaea1c5bfb4cdc4ad149ff64d5c5` |
| 当前runner | `04ff860c558774a7a5a9dacf37927cf04a2f9f247f0a6f222465ec4e89ffeb3d` |
| 原生完整测试日志 | `e2afc574bcc2b4863262ee87421553539cf2b2e23d68310630805b11918fc557` |
| 独立peer记录 | `4f274e798a10d96041b202a6becf2e9e832fe4a79e33ce2332306fea83d64d2d` |
| 初始官方UI浏览器 | `ab05d97ae0ae699dbe26bbc60175793024b9abc2e3d27adc95153e75e7dbb0a8` |
| 重新登录后停止浏览器 | `7da394d7309a309e947de62551498f01f723c5ab017dc76d4f94fa3a2719dcd3` |

### 46.4 回归与剩余边界

当前全部Gopeed包race、BT源协议/错误数据/续传观察器race、Linux AMD64 vet及共享构建输入门禁通过。固定生产Downloader的8个TestANAS顶层回归/race再次执行，包含关闭/保存失败、异步waiter写失败、八并发、准确任务选择和原生Bolt重开；不是全部上游测试。完整场景运行前重新编译八个当前AMD64工具，固定引擎复用已核验并与本轮实际输入相同的最新产物，不声称本轮重建完整Flutter/Docker发布流水线。

本轮没有增加产品代码、接口、依赖或新的验收用例，不改变正式需求字节。48项目录追踪和原两项全仓摘要阻塞由最终门禁分别记录；不能把限定场景通过改成正式GPD54项/FILEACCESS30项全部完成。

这个新结果消除了“最新异步持久失败修复尚未通过完整身份做种链”的缺口。范围仍是新测试域/固定基础镜像及当前组件、受控私有torrent、真实UI普通下载与本人API停止。用户可见的个人做种策略、已完成种子停止按钮、所有Provider/正式安装器、稳态限速、公网互通、公共共享、正数硬限和完整备份恢复尚未完成；不把API操作表述为Flutter按钮验收。下一步在既有本人认证与受限设置边界内补齐做种策略/停止入口，不放开任意config写入。未发布、提交、推送。

### 46.5 收尾门禁

本轮既有48个active用例的两主题catalog check通过，没有更新用例摘要或新增判据；要求矩阵字节保持。Module生成/check、Contract check、需求覆盖/状态、计划/文档状态、站点实际构建和git diff --check均通过，站点只保留既有大分块提示。全仓catalog仍仅失败于原有MAILMOD-T-083、TEMP-T-021实现摘要，不代改或签署其他主题。初始与最终全仓失败日志均保留。

`regressions.json`、`pinned-stop-race.json`和`final-gates.json`分别保存当前包回归、固定生产源码回归及文档/目录门禁；`independent-peer-summary.json`核对79块/1294336字节和零错误块。完成生成后再次逐文件比对，当前全部489份执行相关源码仍与实测时SHA相同。本轮变化仅为这次结果、剩余边界和双语说明及其生成镜像，不是新的产品补丁。此前完整链路受内存和旧制品限制的缺口由本次独立当前轮次解决，其他未完成要求仍保留。

## 47. 本人做种控制页与受限配置（2026-11-11）

继续§46已确认下一步，复用现有共享网关、OIDC会话与实例生命周期，不新增daemon、任务库或个人配置副本。官方Flutter资产不修改，ANAS新增同域 `/_anas/seeding` 页面，通过现有应用目录的同IAM客户端入口及恢复页链接发现。匿名跳转只支持固定view=seeding，回调不能选择任意外部URL；页面/静态资产不Acquire引擎，用户明确点击加载后才经过原准入/资源校验。

### 47.1 已实施边界

页面有持续做种开关、上传/下载比率和秒数两种停止条件；非持续模式至少一个正数条件，零仅禁用该单项，达到任一启用条件停止。设置影响下一次初始化的BT worker，当前上传不被隐式重配、暂停任务不自动继续；页面显式说明仍需保持实例运行的原因。已完成本人BT任务可经可见按钮与确认框停止，保留原done/task/file，不通过删除任务或直接停止容器替代。

新接口只接收keep/ratio/seconds三字段，严格拒绝未知/重复/大小写/null/类型/范围错误、跨源或错误CSRF；请求带来的anchor、backend、路径、并发或资源额度不能进入原生配置。拒绝发生在Acquire前。服务端共享原Prepare使用的同一native Client，配置读改写序列互斥，只替换准确BT三字段并回读全部配置核对，其他协议、路径、脚本、并发与管理员配置保持；原 `/api/v1/config` 任意写禁令不变。原生task列表只向页面投影id/name/uploading，不返回代理秘密或socket/token。

页面不轮询、不使用localStorage保存配置或凭据；名称经textContent显示，模板仅固定多语言文本，CSP/同源/无缓存约束保留。页面自身支持英语/简体/繁体，应用目录入口按现有八语言声明；这不声称改造官方Flutter所有语言控件。目录事件/退出导致lease或会话取消时，不向旧授权返回成功。

### 47.2 原生保存失败修复与验证路径

固定生产源的真实反例先复现PutConfig在storage.Put失败后已把新值发布到内存（日志native-config-before-fix）。新增小补丁0004：配置成功持久写入后才发布新指针，原生运行读取共用独立读写锁；没有新增存储、副本或迁移。与既有0001/0002/0003依次应用，当前固定官方UI字节不变。反例修复后通过，包括实际内存/任务库旧值保持、并发读写及原生Bolt关闭重开；同时回归原8组完成种子停止测试，不能只验证新三字段而破坏已有停止语义。

当前证据根 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-seeding-ui-20261111-ggyo0iso` 保存开工工作树字节及工具输出。首轮Go模块/客户端/认证/race通过；Linux专用新断言出现重复变量声明，修正后重编译，不把macOS跳过的Linux用例记为通过。新原生场景将先在页面选择5秒停止条件，观察真实magnet由上传变为停止；再由本人页面选择持续做种，而不是由夹具预先设keep=true；完整退出/无peer/上传验证后再通过页面按钮停止。安装及宿主保护以独立结果收尾，执行前不声明通过。

### 47.3 首轮可见控件判据修正

r1真实AD/LLNG登录和两用户官方UI下载通过，但新页面初始禁用断言失败，未执行保存/做种操作。原测试把fieldset容器本身交给Playwright的toBeDisabled；独立空白文档的真实Chrome探针证实该容器isDisabled=false，而其实际checkbox/button均为true。HTML原生disabled语义与页面代码没有失效；不能通过移除禁用检查绕过此问题。

修正只把断言定位到真实checkbox和保存按钮，补有限的页面状态/阶段诊断，不改变页面、API、身份、权限、超时或引擎二进制。首轮failure.png和结果保留；未作OCR或读取凭据，截图读取辅助步骤缺Pillow和两份sips缩略图不计产品测试。r1功能probe=false，正常关机/cleanup=true，十项宿主基线全相同，独立读回确认准确VM目录与owner进程无残留。

r2以新客户机复测，生产与Go测试二进制原样复用，只有两份本机浏览器脚本的测试控件选择和有限失败诊断变化；`r2-executed-source-sha256.json`逐项核对，不把r1初始化成功当成控件通过。

### 47.4 中断结果回收与当前续测（2026-11-11）

继续先读回§47.3的r2：两个真实AD用户和官方UI下载成功，页面已保存并读回5秒做种条件，但后续`personal-seeding-negative-authority`阶段失败；原日志没有分离权限状态码与另一人默认值断言，不能据此宣称权限绕过或通过。r2的probe=false，正常关机/QEMU0/cleanup=true，十项宿主基线一致；本次独立只读复核准确作用域无VM文件、owner/QEMU进程或端口残留。历史失败不被改写。

本轮开工保留此前已实施的页面/API/0004等全部工作树。新证据根 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-seeding-ui-finish-20261111-g0ja1geq` 复制相关文件字节基线与git状态，不回滚其他主题。本次仅先调整观察：分别记录三个权限反例状态码；另一用户在任何修改前取得原生完整配置，再比较操作后完整配置，而不是另外手写一份默认三字段。该比较不减少隔离要求，状态码仍必须403/400/403，并保留其他所有原生/浏览器断言。

ln只读预检MemAvailable=2835228KiB，有KVM/QEMU，无已运行实验；满足原2048MiB客户机+512MiB宿主保留，owner启动前再验。不停止现有服务或修改宿主网络，finance本轮未使用。当前8个管理/控制二进制重新离线构建，固定含0001—0004引擎与原生源/官方UI摘要核对；全部523份当前执行源单独记录，真实运行和宿主收尾以新轮次结果为准。

### 47.5 已定位的浏览器作用域错误

本轮r1在取另一用户修改前基线时提前失败。进一步逐行核对确认，脚本此前只声明alice，却在后续使用bob.page；该变量在本模块作用域未声明。因此§47.3的r2在权限检查后的另一用户读取阶段也会ReferenceError，原统一错误阶段把它和权限状态码混在一起。用两份实际脚本的声明在独立JS对照中复现旧ReferenceError，改为从users同时绑定alice和bob后准确选择第二人的page。该小对照只证明绑定缺陷，不冒充真实浏览器通过。

修复不修改产品页面/API/原生配置补丁、不删权限反例或放宽时限；另一用户仍采用前后完整配置比较。首轮功能probe=false，正常关机/cleanup=true，十项宿主基线相同。新r2只更改这份本机浏览器脚本，当前产品和Go测试二进制完全不变；已记录523份当前执行源SHA，最终安装仍必须重新运行并独立回收。

### 47.6 当前可见控件的真实联合结果

新r2 `TestGopeedInstalledBTSeeding`在512.01秒通过，客户机12项、初始浏览器12项、重新认证后的停止浏览器6项检查均成功。当前引擎包含0004，管理/控制工具为本轮从现有工作树重新离线编译；不是用§46无页面的旧结果替代，也未使用直接写原生config来代替真实保存按钮。

| 观察 | 本轮事实 |
| --- | --- |
| 真实身份与UI基线 | 新域LDAPS/Winbind、原生LLNG2.23.4、未改Gopeed1.9.3官方Flutter、实际anasd/Core/systemd hostd同场运行；两个用户各由官方下载表单得到151552字节HTTP文件并核验隔离 |
| 真实做种页 | 通过本人会话进入ANAS页面，实际checkbox/save初始禁用；明确加载后可用。页面/静态资产不Acquire的单独认证契约反例仍通过，不把本次已运行实例页面观察宣称为全套冷启动验收 |
| 保存及管理员边界 | 本人控件保存keep=false/ratio=0/seconds=5，原生读回三字段一致，其余完整配置语义不变；另一用户的完整配置前后相同。错误CSRF、额外maxRunning及原config写分别为403/400/403 |
| 实际时间停止条件 | 新2MiB磁力任务经真实元数据及BT块完成，先观察done/uploading=true，再由其原生5秒条件自然变为false；没有调用Pause或宿主stop伪造计时结束 |
| 本人选择持续做种 | 用户在页面勾选并保存keep=true后才创建第二个2MiB torrent任务，不由夹具预设true。页面显示暂无peer或上传时仍保持服务运行的原因 |
| 普通退出和真实上传 | 原生退出后静默65秒，做种实例generation不变、普通HTTP对照实际idle退出；受控peer随后接收99个已逐字核验16KiB块，共1622016字节，零错误块 |
| 再登录修改默认值 | 新真实AD认证直接回到固定做种页；页面可读回本人持续设置。以控件改未来默认值为keep=false/ratio=2.5/seconds=120，准确当前种子仍uploading，不隐式重新配置已有worker |
| 可见停止按钮 | 准确原task卡片上的Stop seeding按钮及原生确认框确实点击；原任务保持done/原ID，上传停止，随后原idle worker回收原实例，不用测试直接停机或删除任务替代 |
| 原生数据保留 | 两个2MiB文件保持原inode、本人真实UID/GID及0600，内容逐字核验；停止持续种子不破坏先前已按时长结束的任务/文件 |

初始BT任务的精确创建仍使用本人认证后的公共API，HTTP创建仍由官方Flutter真实控件完成；个人设置和停止由ANAS可见页面完成。该区分明确保留，不声称Flutter已有BT做种控件。上传比率字段已验证严格输入/保存/映射，但本轮没有实际达到比率阈值的独立上传实验；不能从5秒条件或JSON回显推出所有停止条件都完成运行验收。

### 47.7 源码、制品与ln保护

本轮两次实际VM分别r1失败、r2通过，均正常关机、QEMU退出0、未强制quit、cleanup_errors为空且十项宿主前后基线全部相同。现有容器ID/PID/generation/重启次数、Docker配置/服务/unit、网络/卷、named netns、nft及IPv4/IPv6路由没有变化。r1是未声明bob的测试作用域失败，清理成功不计功能通过；旧证据根r1/r2也保持原失败与结果，不覆盖历史记录。

最终准确作用域 `/data/anas-fa-native-20261111.viBvxU4o` 只保留输入和报告。独立只读复核确认其VM盘/密钥/文件、owner/QEMU进程、三条loopback监听均不存在，远端原生日志/peer/result/baseline摘要与本地相同。没有停止、重建或改写ln现有容器/网络/业务目录，也未在finance安装工具。本轮没有发布镜像、git提交或推送。

本机当前证据根见§47.4。`r2-executed-source-sha256.json`和`final-source-match.json`确认当前523份执行相关源码与实测一致，只有后续文档/目录追踪收尾；`independent-cleanup.log`、`independent-peer-summary.json`及`final-artifact-sha256.json`保留独立核查。源码补丁、官方771份UI资产和当前完整引擎与§47.2编译制品相同；本次8个ANAS工具全部重新离线编译，不把之前的旧网关当作新接口制品。

| 当前制品/证据 | SHA-256 |
| --- | --- |
| 输入归档 | `245ef07f972508117e36072921af891f14ed4c9cbe394919c5a066a47ce20f0f` |
| 含0001—0004固定引擎 | `e74c1132c4ab225b878c590e44ec51933ac183d1a88419f3c55c73d0fbbad6ed` |
| 当前Gopeed网关 | `1f30fbb63e62f0fa13a4259a2f016b4fc00746c543c39978ea27c226e33c2c01` |
| 当前安装runner | `22226ef1219618aabfe8e5c170924d0a2f39c693c66424aa1e723bce877ebaf8` |
| 原生联合测试日志 | `2e33d283480202c02250567ca09bf012c1dec73c026b5c7673b7f2882406c992` |
| 独立BT记录 | `52c627f0df7e306830b81799c967cc3a70e8254f54e7fff8ab07745cc636bafa` |
| 设置浏览器结果 | `f0740c1b876bdf05f9a387e126766d67cde80e2ff88e2141d9ecc5358a650192` |
| 停止浏览器结果 | `493af32cd97461c3feb9e19d75267208870e7d99d1acf6579ff3e61544fc65ae` |

### 47.8 回归与未完成范围

当前所有Gopeed包race、相关Runner回归、LinuxAMD64 vet、共享构建输入、真实Module/Hook入口及浏览器语法检查通过。固定生产包的11个TestANAS顶层测试/race包含原8组显式停止及3组配置发布失败/并发/Bolt重开。原生保存失败不发布新值由独立真实失败存储注入建立，不将这些专门探针称为整个上游测试套件。

本轮修正测试变量绑定并加强另一人的完整配置对照，没有放宽Origin/CSRF、任意config禁令、文件权限、资源上限或产品启动期限。GPD-T-019的实现和真实结果已交付；正式GPD0/54及FILEACCESS0/30仍保留，因为所有Provider/发布安装、实际比率阈值、稳态网络预算、公共共享、正数硬配额和完整备份恢复尚有适用判据未执行。下一步验证实际达到上传比率后停止，以及本人设置随引擎重启保持，不再把已验证的可见设置/停止入口列为未交付。

### 47.9 收尾门禁与审阅记录

两个主题49个active用例的生成/check通过；本轮审阅后仅刷新被共用浏览器脚本修正影响的GPD-T-010/011/012/015/016/017/019实现摘要，要求摘要和正式矩阵字节未改。Module生成/check、Contract check、需求覆盖/状态、计划/文档状态、站点实际构建和git diff --check通过。站点仅保留既有大分块提示。全仓catalog仍只失败于原有MAILMOD-T-083和TEMP-T-021实现摘要差异，没有代改无关用例。

证据根保存`current-native-source-race.json`、各相关Go包/race/Linux-vet日志、`catalog-final-digests.log`、`reviewed-browser-scope-fix.patch`、`reviewed-digest-updates.json`和`final-gates.json`。最终523份执行相关源仍与r2实际执行SHA匹配；原生通过后只收尾文档和用例目录，没有再改变页面、API、引擎补丁或测试行为。原变量作用域错误、首轮失败和旧控件判据失败均原样保留。49项是可追踪目录有效，不是所有正式需求已验收。

## 48. 真实上传比率与个人设置重启保留（2026-11-11）

继续§47的已确认下一步，不改变需求或新增产品服务。本轮ln只读预检MemAvailable=3212108KiB，有KVM/QEMU且无其他测试VM，满足2048MiB客户机加512MiB宿主保留；owner实际启动前再次复核。只使用新客户机，所有Docker/限流/目录操作发生在客户机内部，不挂宿主业务目录或Docker socket；不停止现有容器、不在finance安装软件。

### 48.1 测试接线与证据边界

延续原 `--bt-seeding` 真实AD/Winbind、LLNG/官方UI、本人ANAS设置页与实际anasd/Core/systemd hostd场景。第二浏览器通过真实控件将后续默认值选为keep=false、ratio=0.25、seconds=0，当前连续种子仍继续，需单独按钮确认停止；旧空闲与文件保留检查完整执行。

之后由本次隔离管理API启动同一已空闲退出的原容器，核对原Gopeed数据库重开后个人三字段仍准确、旧完成任务不恢复上传。第三个固定2MiB torrent是测试专用原生Unix API探针，任务数据仍由真实BT传输；不将该精确探针冒称Flutter创建控件。没有写原生配置或任务库来建立条件，也不能通过Pause/DELETE或关闭进程模拟比率结束。

受控接收方跨所有连接仅准许256KiB，独立核验实际字节和原生0.125比率且继续上传；随后仅释放本次source目录内的固定marker。要求实际收到至少512KiB、原生比率达到0.25、时长仍禁用、原任务自然停止上传且引擎代次未变。关闭并重开相同原生库后，配置语义、原任务和全部原文件inode/真实UID/GID/0600/内容保持，旧任务不重新上传，另一用户和source代次不变。

GPD-T-020追踪这个场景及独立证据反例：必须有同一连接先握手、准确请求、后收到验证数据，不能只计请求/API速度、跨连接拼接、重复回执或坏数据；接收门槛在source全局共享而非每个连接独立倍增。只修改测试和文档，不改产品补丁或降低任何资源/权限/超时要求。测试owner为新增正常重启/观察阶段分配有限的收尾等待，产品执行期限不变。

开工相关工作树基线与证据根 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-seeding-ratio-20261111-p1lansz8`；保留所有无关改动及原失败。纯证据/接收方反例及race、Linux静态检查、浏览器语法已通过；完整新客户机结果需独立收尾，未提前判定通过。没有发布镜像、提交或推送。

### 48.2 首轮真实比率成功与正常退出判据失败

r1已执行真实AD/IAM/页面及原持续做种回归。页面保存ratio=0.25/seconds=0；第一次受管重开后原个人设置及旧停止任务保持。真实新torrent完成2MiB，在接收方256KiB全局门槛保持上传，原生比率0.125；释放后独立peer与原生均观察573440字节、比率0.2734375，自然停止且同一引擎仍运行，没有Pause/DELETE或进程退出冒充。该轻微超额符合原生按秒检查而非硬字节限额的边界。

后续第二次受管停止返回成功，但新增“PID=0且exit=0”检查失败，故整个r1仍失败，未验证第二次重开。首轮只保留通用错误，没有记录准确PID/exit数值，因此不能把推测的具体exit值写成观察事实。原生612.89秒失败、guest1；VM正常关机/QEMU0/cleanup=true且十项物理宿主基线相同，独立回收另存r1-independent-cleanup.log，不能用安全回收改写功能失败。

### 48.3 已复现的门控退出分类问题

源码核对发现runtimeguard取消路径即使已经等待到子进程成功退出，仍丢弃Wait结果并返回context canceled，外层engine-guard因此返回失败。先把该分支原行为等价提取并运行正向反例，实际失败为“confirmed clean payload stop reported as failure context canceled”；它证明生产控制流缺陷，不冒称首轮未保存的准确退出码。

现在仅由PID1可信SIGTERM/SIGINT处理器设置独立的进程内正常停止原因，socket监控异常仍设置guard故障。正常停止仍须给原子进程发TERM，并在原5秒期限内取得真实Wait成功才返回成功；超时、非零退出、signal错误、空/关闭结果通道、已观察到的权限或取消故障仍失败，不延长期限或恢复已暂停的危险写入。没有新增IPC命令、用户参数、宿主权限或关闭检查；原namespace剩余进程的定向STOP/KILL兜底保持。

新增3组guard停止测试及10种子反例/race通过，整个guard和Gopeed包race及Linux静态检查通过。首轮原制品/日志保留，新一轮将重新编译当前engine-guard及相关管理/测试二进制，在全新客户机复测；不能沿用旧比率通过结果代表新退出行为已验收。

### 48.4 中断续接与停止原因反例补齐

本次继续先恢复已运行的r2，不重复启动新VM或修改ln现有容器。当前工作树HEAD为 `ca2abd0a81bb2a5a69426d361ac887465ec1c3d4`，不是前轮的旧HEAD；不回退或处理其他主题提交。当前相关字节基线与证据在 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-ratio-finish-20261111-ikzrp7le`。已运行r2的525份源码在开始复核时全部相符；完整安装输入与§48.3修复一致，不能用r1的比率成功替代新修复的完整通过。

审阅生产run的派生context后，新增两组仅本机反例：父进程正常终止原因通过普通WithCancel及listener清理保留；先发生的父/本地监听故障不得被晚到正常停止信号覆盖。缺少context、已取消状态、信号操作、结果通道或合法等待时长时，在向负载发信号前拒绝。未改变产品代码、5秒期限、命名空间清理或已暂停负载的安全边界。这两组测试并非已在r2客户机执行；其单独race结果与安装结果分开记录。

开始复核时r2 owner实际记录MemAvailable=3037408KiB、客户机2048MiB与宿主保留512MiB。续接时进程仍由既有owner管理；现已取得r2最终结果及独立回收证据，见下节，没有以运行中状态预先判定通过。没有在finance安装或修改服务，没有提交或推送。

复核还发现原r2源码清单包含engine-guard/main.go但未枚举internal/runtimeguard的依赖源。为避免凭不完整清单认定修复已运行，使用相同离线编译参数从当前生产源码重新构建engine-guard；产物与r2输入逐字节SHA一致（`20c34ed19ca84741c1cf9989902bc397201d79d7523c9e4fdb418c539dfca0f3`）。新增的生产依赖源SHA及二进制一致性写入`guard-current-binary-proof.json`；未替换正在运行的客户机输入。新增本机测试不进入已经编译的runner，两类结果不混称。

### 48.5 修复后比率停止与真实重启的联合结果

续接r2的 `TestGopeedInstalledBTSeeding` 在657.38秒通过，客户机16项、初始官方UI/本人设置浏览器12项、重新认证后停止浏览器6项检查全部成功。它使用§48.3修复后的engine-guard；不是把r1的比率成功与另一轮重启结果拼接。本轮只新增两组本机停止原因反例和文档/目录追踪收尾，没有改变已经执行的生产组件或原生断言。

| 检查 | 当前r2观察 |
| --- | --- |
| 本人页面选择 | 真实AD/LLNG登录后由可见页面保存keep=false、ratio=0.25、seconds=0；当前连续种子须另行按钮确认停止，保存不隐式重配正在运行的worker |
| 第一次原引擎重开 | 原实例经实际anasd/Core/systemd hostd启动同一容器，原生数据库读回三字段一致；原已完成任务保持停止，没有直接编辑配置库或复制状态来伪造持久化 |
| 独立真实新任务 | 第三份固定2MiB torrent通过测试专用Unix API精确创建，真实BT完成，原文件归当前实际目录UID/GID、0600；不是Flutter BT任务控件声明 |
| 低于阈值 | 所有peer连接共享256KiB接收门槛；真实验证262144字节，原生比率0.125，关闭时间条件后保持上传。请求次数、速度或API标记不能替代实际接收数据 |
| 达到阈值 | 解除固定接收门槛后，独立peer收到573440字节，原生同为573440字节、比率0.2734375；原任务自然停止上传，原引擎仍Ready且generation不变，没有Pause/DELETE、进程退出或source重启代替 |
| 正常停止与第二次重开 | 两次显式受管停止均核验原容器PID=0、exit=0；重新打开原配置/任务库后设置与完整配置语义不变，原比率task ID/done/进度保持，旧任务不恢复上传，对端无新增块 |
| 文件与旁观用户 | 五份原观察文件的inode、真实UID/GID、0600及字节保持；另一用户仍为原停止代次，原source容器ID/PID/启动时间不变 |
| 既有组合回归 | 两人官方UI下载、5秒时长条件、本人设置/可见停止按钮、普通退出、65秒无peer空闲对照均通过；持续种子独立核验1720320字节上传，与比率任务分开计数 |

目标0.25对应524288字节，本轮实际停止略高49152字节（3个16KiB块）。固定实现周期检查及在途块允许这种超额；这里验证的是做种停止条件，不是精确字节硬配额、带宽上限或公网稳态计量。仅单文件2MiB场景，不据此宣称多文件选择下载的分母口径或公网群集全部通过。

当前比率任务ID、实际字节、原生统计、两次重开结论及最后正常停止的`pid_exit=0 0`记录于原根r2的`reports/bt-ratio-observations.json`。当前续接证据根的独立验证器重新按同一连接握手→请求→已校验块的时序判读原始peer记录，拒绝无请求、重复、错位或跨连接拼接；不是只求和API计数。独立摘要区分bt-active.bin=1720320与bt-ratio.bin=573440，零错误块。

### 48.6 宿主保护、制品和完成范围

本阶段r1功能失败、r2功能通过，两轮均正常关机、QEMU退出0、无强制quit且cleanup_errors为空，十项物理宿主前后基线全部相同。r1的原退出失败和未保存准确退出码的事实继续保留，不用r2覆盖。当前续接没有新建重复VM、修改既有Docker或宿主路由/防火墙，finance未使用。

r2准确远端 `/data/anas-fa-native-20261111.KlAN51jH` 已独立只读确认无VM盘/密钥/文件、owner/QEMU进程或三条本轮loopback监听。远端结果、原生日志、比率观察和peer日志摘要均与本地副本一致；该目录只留下输入和报告。原r2证据仍在§48.1的根，续接审阅、额外测试、二进制重编译一致性与独立验证在§48.4所列根，均是本机临时证据而非耐久共享存档。

| 当前执行制品/证据 | SHA-256 |
| --- | --- |
| r2输入归档 | `a045b9fbe14067d9839ce18497fe62273b5d0122b62955bf3fb944e40f12890a` |
| 固定0001—0004引擎 | `e74c1132c4ab225b878c590e44ec51933ac183d1a88419f3c55c73d0fbbad6ed` |
| 当前engine-guard | `20c34ed19ca84741c1cf9989902bc397201d79d7523c9e4fdb418c539dfca0f3` |
| 当前安装runner | `b8fdda23dc365b555eb444cdd7404994d291635ab08a97b1569cd156b724773b` |
| 原生联合日志 | `a7856b7122e521ba1998df3a5ed75ed9b60932fd1ab30153e4f9acd1649103de` |
| 独立peer记录 | `f8b41efb50bd3061b924ded6ea5afb6b9beb4621bdcf5b1bc6301f820eb55089` |
| 比率及重启观察 | `f77db2d0796e998950c716d985e2a8b3fb87fa56615a90a9952fe938d288f064` |

`guard-current-binary-proof.json`补齐原清单未枚举的runtimeguard生产依赖，当前离线重编译的二进制与r2输入完全相同。原525份记录源仍匹配；当前新增shutdown_test两组额外反例独立运行race，不冒称加入已编译runner或在客户机中运行。当前生产与原生测试源码未在取得通过后改变，无镜像发布、git提交或推送。

此结果完成了已确认的真实上传比率停止及个人设置重启保留子集。正式GPD0/54、FILEACCESS0/30和需求正文保持；公共Downloads四种分享组合、正数硬配额、稳态带宽、多文件/公网场景、全部Provider发布安装与完整备份恢复仍待完成。下一步转回统一文件层的公共Downloads，核对SMB与Consumer本地挂载的分享级权限、POSIX/default ACL和只读挂载交集，不把本轮BT条件扩成通用文件依赖。

### 48.7 收尾门禁与结果归并

本阶段中断后的owner续行和当前独立核查产生了两份同任务结果摘要，已保留归并前原文于当前证据根，并将计划/双语技术说明/通用计划中的重复标题合并；没有删除r1失败、原生证据或未完成要求。旧verify-current.py固定读取r1，其失败及SOURCE_MATCH差异不能当作r2结论；当前验证器固定准确r2路径、核对原525份源码清单及追加guard二进制证据，并重新按消息顺序核对上传记录，独立回收退出0。

当前新增停止原因与缺少确认反例，使停止辅助层共5个顶层测试及19个显式子例通过race；guard、全部Gopeed包race、BT比率/协议/接收方反例、Linux静态检查和共享构建门禁均通过。两主题50个active用例的生成/check通过，本轮只审阅更新GPD-T-020的实现摘要，正式要求及其摘要未改变。50项是目录可追踪性，不代表完整50项运行判据全部验收。

Module生成/check、Contract check、需求覆盖/状态、计划/文档状态、站点构建和git diff --check通过；全仓catalog仍仅被已有MAILMOD-T-083、TEMP-T-021两项实现摘要阻塞，未代改。合并重复说明后再次生成并构建文档，原先构建与最终构建日志分别保留。当前生产代码、已执行安装断言及固定Gopeed引擎均未改动；本轮额外单位反例不与原生运行混称。

当前证据根的current-regressions.json、shutdown-additional-race.json、guard-current-binary-proof.json、reviewed-extra-shutdown-tests.patch、reviewed-digest-updates.json、final-gates.json及最终归并校验日志记录各类结果。无镜像发布、现有服务部署或git提交/推送。

## 49. 真实多用户稳态带宽与文件取回（2026-11-11）

继续对话中已确认的限速验证下一步，覆盖既有GPD-R-033—R-037，不新增通用文件依赖或服务。保留§48所有历史及并行改动；本轮只对测试必要部分和实测证实的缺陷修改。ln只读预检MemAvailable=3456100KiB、KVM/QEMU可用且无其他QEMU，继续新2048MiB原生客户机加512MiB宿主保留，启动前再次核验，不计swap、不修改既有容器。

### 49.1 执行前冻结的测量边界

使用当前真实AD/Winbind、LLNG/官方UI、anasd/Core/systemd hostd链，为新的固定`--bandwidth`场景登记测试策略：引擎全局下行256KiB/s、上行128KiB/s；Alice下行192/上行96KiB/s、Bob下行128/上行64KiB/s。文件响应另计全局192KiB/s、Alice128/Bob96KiB/s。这些是明确测试参数，不变成产品默认或用户限额。

引擎计量为两个IFB的实际HTB parent/child字节差，包含协议流量，不能把BT载荷与内核计数混成同一口径；HTTP/BT完整内容与受控peer逐块校验另作协议证据。测试源取消此前行为用例的100ms/块停顿，独立固定源必须实测至少达到配置全局上限的4倍供给，不能把源瓶颈误判为限速。

每个引擎窗口先预热3秒，再观察20秒；原始快照带单调时钟区间。全局和个人上界均为`配置bytes/s × 实际秒数 × 1.08 + 32768 bytes`（8%时间/内核计数容差及有限突发），饱和全局下界为70%；每位活跃用户必须有实际流量，但不承诺公平份额。若进程失败、供给不足、任务已提前结束、统计缺失/回退/重复类、真实generation变化或窗口不足，拒绝形成通过结论，不事后放宽阈值。

文件取回由本人认证浏览器并发读取正常与Range响应，按已收到并校验的正文计数；同一人的多个流共享本人限额，两人共同受全局限额。它与引擎上传在重叠阶段独立测量，不算作物理网卡总上限。所有原文件仍核验UID/GID/0600和内容；按既有受管动作重启后再次观察整形，不能直接给运行容器套临时tc规则代替产品执行。

证据根 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bandwidth-20261111-rfryrebh` 保存开工字节基线、SHA和宿主前后原始快照。未执行项不预先声明通过；UDP/uTP、公网群集、大规模公平性、完整发布/全部Provider、公共共享及正数硬配额不由本子集推出通过。finance本轮未操作，无发布/提交/推送。

### 49.2 首轮实际tc输出与读取器修正

r1真实AD/Winbind、原生LLNG、两用户官方UI下载及身份/文件隔离通过，同一测试源的8MiB未整形HTTP供给为690182625 bytes/s、TCP BT为322833674 bytes/s，远高于冻结全局256KiB/s的四倍门槛。这些短程私有源读数只用来排除源端瓶颈，不是ln公网或持续吞吐性能承诺。

第一个内核快照后失败，原生412.81秒/guest1，未形成任何完整20秒窗口。准确原因是固定工具实际JSON以`class=htb`及嵌套`stats.bytes`输出，而新测试读取器错误假设`kind`及顶层`bytes`。原始`bandwidth-tc-01-d.json`同时表明真实父类rate/ceil为262144，两个个人ceil为196608/131072；不能凭配置读回把本轮标为限速通过。

修正只针对测试：按已观察的准确schema读取，不用缺省零、放宽容差或跳过统计；增加每次快照对真实root/parent、rate与ceil的独立核对。纯反例/race继续拒绝嵌套统计缺失、空值、非整数、重复/歧义类、短窗口、计数回退及欠饱和源。源侧新增的三个坏块/重复/无请求回执测试独立执行，通过才允许把真实收到的数据计为上传。

r1正常关机、QEMU0、cleanup_errors为空，十项宿主严格基线全部相同，功能失败与安全回收分开记录。r2仅重编译当前Runner；现有生产组件、Gopeed固定引擎、hostd整形、身份/权限、产品时限和全部测量阈值不变。`r1-source-sha256.json`到r2只有测试读取/核对两文件变化及新增本机peer反例，未将r1的初始认证成功当作完整带宽通过。r2在新客户机执行，最终结果和回收以独立报告为准。

### 49.3 连接恢复、旧r2结果与上传诊断续接

本轮恢复ANAS连接后首先读取旧r2，保留功能失败：真实HTTP稳态20.051秒父类262138 bytes/s、Alice171180/Bob90959；BT下载20.058秒父类261200、Alice146475/Bob114726。以上是准确parent/child内核字节差且两类完整文件/实际UID/0600核验通过，但其后“两名BT上传者均实际提供64KiB”前置条件超时，因此上传、重启后限流及并发文件响应仍未通过。

只读复核旧准确scope `/data/anas-fa-native-20261111.nGoPS8hF` 确认无VM文件、owner/QEMU进程或本次监听残留，远端报告/内核窗口SHA与本地一致。旧r2原十项宿主基线相同、正常关机/QEMU0/cleanup=true；验证器整体exit1来自未通过功能判据，并不是清理失败。旧记录不修改为成功。

新续接证据根 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bandwidth-followup-20261111-54biktb3` 复制相关工作树字节基线及git状态，保留其他主题变化。先增加有界的测试诊断：每个固定torrent仅统计握手、接收方角色握手、unchoke、已发请求与已验证字节；测试失败时记录原任务状态及三字段做种设置，不记录全配置、socket/token、Cookie或任意peer内容。它区分引擎已停止做种、无重连和有握手无请求，不能把不明确的失败直接归咎于产品限速。没有更改产品规则、上传预算、测量误差或阶段期限。

当前固定Gopeed引擎保持§47的0001—0004制品。八个ANAS管理/测试组件重新离线编译，测试沿用原新2048MiB客户机/512MiB宿主余量与严格清理。已有停止/权限/网络边界不放宽；新轮次最终结果需独立读取，不提前计为通过。未在finance安装或修改服务，未发布/提交/推送。

### 49.4 新r1上传已观察、Range测试路由缺陷与修正

本次续接证据根r1在新客户机重新运行，HTTP稳态父类262125、BT下载262374 bytes/s，随后首次取得两个真实BT上传者的数据：上传窗口父类130415、Alice64826/Bob65589 bytes/s；只受管重启Alice后再次父类128607、Alice63621/Bob64986。四个20秒内核窗口均满足§49.1冻结条件，源端对两人的请求与内容验证有实际增量。旧r2上传准入40秒超时本次未复现，没有修改等待期限或据此断言它已被某个产品补丁修复。

纯本机回环的独立诊断还使用已缓存的固定anacrolix生产库与当前接收方源，验证直接上传、下载后切换接收角色，以及128KiB/s慢下载后再上传（65.19秒）均有已验证数据。DHT/PEX/UPnP/uTP/IPv6和webseed关闭，唯一tracker及peer在127.0.0.1；它只证明该协议组合，不能代替完整Gopeed/内核测试。复制固定依赖路径及去除未使用import之前的两个探针编译错误与运行结论分开，不作为产品失败或通过。

新r1后续浏览器在parallel-file-bodies阶段失败，整体`TestGopeedInstalledBandwidth`781.42秒FAIL。检查固定原生接口与既有成功文件用例确认脚本错误请求`/fs/<name>`；真实文件路由是`/fs/tasks/<task_id>/<name>`。该错误同样使旧跨用户文件名探针只访问不存在的路由，不能作为新Range权限证明。当前测试改为从准确创建的两条HTTP任务传递固定person/name及受校验task ID，浏览器先验证本人原任务确为done，再对真正存在的另一人任务发Range并要求403/404；正常及Range读取均使用准确原路径并逐字校验正文。固定上限、8%与突发额度、响应长度/Content-Range校验没有放宽。

诊断亦从测试退出清理阶段移到两个真实BT任务仍运行时：确认done/uploading/keep条件后才触发接收方。旧清理期的socket不可用只是测试有序拆除，不得拿它推断传输时的任务状态。每个fixture源的握手/unchoke/已发请求计数为有界原子计数，不写入凭据或任意数据。

与旧轮相比选定生产源码没有变化；八个ANAS制品重新编译使用旧fixture release标签而非修改产品策略。以相同当前源和旧轮HEAD标签重建engine-guard后SHA与旧制品一致，记录`guard-prior-metadata-proof.json`，避免把仅构建标签导致的二进制差异当作行为修复。新r2继续复用本次r1全部产品二进制，只重编译测试Runner、修正浏览器路由和活态诊断。r1正常关机、QEMU0、十项宿主基线一致且独立清理通过；功能失败仍保留。r2以新VM重新执行，尚未提前宣布组合通过。

### 49.5 再次续接、完成竞态和有限只读恢复（2026-11-11）

本次先恢复上一证据根r2/r3：r2在两个下行窗口之后原文件观察失败；r3通过HTTP下行、BT下行、双用户做种和仅Alice重启后的四窗口，但文件浏览器在native-logins统一阶段失败，没有发布任何正文窗口。原失败仍保留；准确scope `/data/anas-fa-native-20261111.en86K2Wj`、`/data/anas-fa-native-20261111.67JRSCPU` 均已独立确认无VM文件、owner/QEMU进程或本次监听，远端SHA匹配，十项宿主基线相同。没有用某一轮的部分通过拼成完整通过。

继承的0005固定引擎补丁尚未进入旧r3制品。现补齐可复现的原生反例：在真实固定torrent库和原生file storage中仅阻止最后分片的MarkComplete，所有payload已收到但.part尚未提升；原生产Fetcher.isDone返回true。补丁同时要求每个选中文件覆盖的分片Complete/Ok且没有Hashing、QueuedForHash、Marking或缺失hash，提交完成后再返回true。不以sleep或轮询文件是否出现替代产品完成语义，不修改权限/内容或重新下载。固定原码反例明确失败，补丁后相同反例及10次race通过；真实读取最终文件内容作独立正对照。自包含探针的单次accept、提前关闭storage与共享err变量所致准备/清理/race失败已分别保留并修正，不能把那些失败当作产品判据通过。

新增 `verify-gopeed-completion.py` 仅接受显式给出的隔离固定源树，拒绝GOMODCACHE、非固定包源与未知参数，禁止网络取依赖，只创建/删除自己的临时测试文件。`--original-counterexample`要求观察准确原失败，常规模式要求修复源通过；实际生产isDone和固定存储运行，不是重写一份逻辑。测试模板与探针用于GPD-T-022，原正式需求未改。

文件浏览器把原统一阶段拆成登录/本人原任务/跨用户Range，并仅输出状态/布尔诊断。源码核实受管外部重启后网关会先以旧generation拒绝请求、Invalidate后下一请求重新核对；因此仅允许这个确定GET在明确503后额外读取一次，401/403/错误任务/内容不重试，任何写操作不重放。此为原受管恢复设计的观察，不取消generation或授权检查。新轮次是否实际出现503及随后成功以浏览器结果为准，当前不预先归因旧r3的统一错误。

本次证据根 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bandwidth-finish-20261111-v39yys26` 保存开工相关字节及git状态；八个ANAS组件重新离线编译，当前Gopeed包含0001—0005，771份官方UI资源与旧制品逐字相同。新2048MiB客户机沿用512MiB宿主余量、既有owner定向回收和十项基线，不操作ln现有Docker或finance服务。r1当前输入在启动前记录538份执行源、全部二进制与新引擎摘要；最终运行与回收需要独立读回，无发布/提交/推送。


当前r1外部第二浏览器尚未启动、bandwidth-files尚未发布时，另增强其观测：每人普通和Range两条流都必须先收到并校验正数字节，不能仅凭206响应头宣称Range正文通过；保留每流前后字节，但不新增每流公平份额。没有修改客户机二进制、内核规则、时间窗口或阈值。原r1-source清单不覆盖重写，外部脚本变更前后SHA及未执行检查另存`r1-external-browser-source.json`；最终必须与实际浏览器结果自报SHA相符，不能用原清单的单个已知脚本差异忽略其他变化。

### 49.6 当前新引擎r1的上传前置失败与接收方队列反例

当前证据根r1已真实使用含0005的完整引擎，初始官方浏览器及四份8MiB文件校验/属主/0600均通过，下行两窗口也通过。但进入上传采样前40秒条件未成立：Alice已接收3293184字节，Bob仅32768字节（两个16KiB块），不是完全未握手。两边都有准确leech handshake/unchoke和有效请求，invalid=0；两个原生任务仍done/uploading且keep=true。该轮仍为功能失败，没有执行第二浏览器，不能从它推出503恢复或并发Range通过。正常关机/QEMU0/cleanup=true，十项宿主前后相同；独立核查准确scope无VM文件、进程或监听，原始证据保留。

进一步核对固定torrent源码，非fast协议choke会丢弃排队请求；测试接收方此前仅首次unchoke发送流水线，对后续choke/unchoke无恢复处理。新增回环反例先实际失败于“discarded requests were not reissued after unchoke”，修正测试接收方后恢复准确在途请求，重发请求不计为接收字节，只有实际匹配的数据才增加计量。重复/损坏/无请求块仍拒绝，原窗口、上限、容差与上传前置时限不变。该确定性缺陷不等同于已经证实r1停顿就是choke：r1未保存choke计数，当前不作该归因。

新r2增加choke有限计数及超时前的准确原生活动/上传统计、只读kernel上传snapshot和私有引擎日志。诊断在原进程仍活跃时保存，普通输出不带原始配置或凭据。只有测试peer、诊断及外部浏览器观测改动，产品引擎与ANAS控制组件不变，当前runner重编译；新客户机单独执行并定向回收。旧源/回归失败不覆盖，当前结果需实际取得后收尾。

### 49.7 当前r2的五窗口与并发正文完整结果

新r2 `TestGopeedInstalledBandwidth` **711.30秒通过**；客户机15/15、初始官方UI浏览器8/8、并发正文浏览器7/7检查均成功。新测试域Samba AD/Winbind、原生LLNG 2.23.4、固定官方Gopeed 1.9.3 UI、当前anasd/Core/systemd hostd及两个本人引擎同场运行。当前完整引擎包含0001—0005，771份UI与原制品相同，没有把旧引擎的部分窗口当作修复后结果。

源供给为同一HTTP及TCP BT实际8MiB完整接收/内容验证：本轮分别592207167和575530936 bytes/s，超过固定共享下行的四倍，测量时源端不做节流。不是公网速度或容量结论。以下数值由原始tc父/子类统计逐条重算，含协议流量；固定预热3秒、约20秒窗口、上界108%额度加32768字节信用和共享饱和下界70%不变，不能改称瞬时零突发硬限或公平份额。

| 内核窗口 | 秒 | 共享KiB/s | Alice KiB/s | Bob KiB/s | 额度：共享/个人 |
| --- | ---: | ---: | ---: | ---: | --- |
| http-download | 20.063 | 255.752 | 156.147 | 99.605 | 256 / 192 / 128 KiB/s |
| bt-download | 20.006 | 257.103 | 144.729 | 112.374 | 256 / 192 / 128 KiB/s |
| bt-upload | 20.024 | 130.110 | 66.720 | 63.389 | 128 / 96 / 64 KiB/s |
| bt-upload-after-restart | 20.006 | 125.568 | 62.117 | 63.452 | 128 / 96 / 64 KiB/s |
| bt-upload-with-browser-files | 20.003 | 130.611 | 63.794 | 66.817 | 128 / 96 / 64 KiB/s |

三个上传窗口均要求两个独立peer在同一窗口中收到并校验正数payload，invalid为零；只发请求、损坏/重复/无请求块不能计量。Alice的受管重启复用原容器/任务，Bob及source代次保持，重启后的限流由原启动链建立，没有测试直接修tc。

文件服务是另一预算：共享192KiB/s、Alice128KiB/s、Bob96KiB/s。两人各同时读普通200响应和从偏移13开始的206 Range，四条流在采样前均已有实际正确正文；同时原生BT上传执行第五个20.003秒窗口。浏览器时钟采样实际35.509秒，传回的5996544正文bytes对应164.915KiB/s，Alice82.908、Bob82.010KiB/s，各人多个连接共享本人桶，两人共享全局文件桶；没有把浏览器周期夸称为恰好20秒。两人普通/Range各自前后字节独立保留，收到的所有正文逐字校验；未宣称浏览器在此窗口下载完全部8MiB文件。

两份确实存在的他人任务Range均返回404。Alice首次本人GET实际503（网关保留旧generation），只读重试一次后200且原task/done一致；Bob首次200。没有重放写请求、重试401/403或取消身份/资源检查。该结果证明这次有限恢复路径，不凭它反推此前r3无详细诊断的统一错误必然同因。

四份8MiB文件真实属主分别UID11103/11104、GID10513，0600；HTTP/BT完成后逐字核验，受管重启和最后停机后原inode/字节仍在。native done不能先于BT末片存储提交：本轮部署的0005与GPD-T-022原失败/修复后相同探针形成独立证明，没有靠文件出现等待替代生产完成状态。

本轮上传前置时两侧choke计数均为0。因此虽已用独立反例修正测试接收方choke后的队列恢复，**不能把它断言为上轮r1实机停顿的唯一原因**；上轮未记录choke，精确实机原因仍未确定。保留所有失败，本轮成功是当前固定TCP子集的完整样本，不等于任意网络/调度条件下的稳定性保证。

### 49.8 独立复算、宿主保护与当前制品

r2新客户机2048MiB，实际启动前MemAvailable=3990148KiB，另保留512MiB宿主预算。准确远端`/data/anas-fa-native-20261111.h6DEIgZa`正常关机、QEMU0、无forced quit或cleanup errors，`probe_passed=true`与`cleanup_passed=true`。十项宿主前后基线严格一致；独立只读检查VM文件/盘/密钥、owner/QEMU进程与本次端口均无残留。r1功能失败但正常回收、旧followup r2/r3功能失败且已独立复核，全部旧证据保持原结论。没有改动ln现有容器、网络/业务目录，finance本轮未使用。

`r2-independent-verification.log`核对原始before/after与摘要、远端/本地SHA、准确测试资源回收以及538份当前执行源一致。`verify-current-measurements.py r2`重新读取10份原始HTB JSON、父子关系/rate/ceil/bytes，按原窗口独立计算全部上下界，再核对peer内容计数和四条浏览器流。结果在`r2-measurement-review.json`，不是只相信测试的passed字段。r2浏览器结果SHA与原r2输入清单相同；r1记录的外部脚本预执行修订从未被该失败轮次执行，不能算作它通过正文测试。

新引擎在独立构建树复用固定依赖复制与0002权限补丁。`current-build-boundary.json`核对固定torrent版本及原模块缓存三份源摘要原样未变，不修改共享GOMODCACHE。原本机反例的准备失败、清理错误、err变量race与最终修正分别保留；只有准确旧误报及修复后同一探针10次race算入结论。`verify-gopeed-completion.py`常规/原反例入口实际执行，缺失/相对源路径与未知参数拒绝。

| 当前执行制品/证据 | SHA-256 |
| --- | --- |
| r2输入归档 | `063cc7ee7fc21090f44ffa850b8a47eace2d71a3dd221d76a62f3e070129a5c2` |
| 当前0001—0005引擎 | `c1818c145eb7d28bec256b86e981e52a04e699d9e6f7c24e3cb70f884d36dff5` |
| 当前runner | `bb16092618983f67d5cbf21219d701809b533a7c7fea54771d2eb9afb8aa9ade` |
| 当前hostd | `5226accbceba70b81c2c874b9cd327dac3d3c5a6ff348d07069d80abc7a07788` |
| 原生联合日志 | `32212069e2ab57f44b55219822cd459721af3e574d685b035d43e051592c0db8` |
| 原始窗口观察 | `0219787cc2bbf941cd8eecbb1a333539722cdce8498552ffaf6e792fcf11024b` |
| 初始UI浏览器 | `c7b48de4f19f3dd091da0e8193ebac576d586cf87c4dd030b733d746109f8c50` |
| 并发正文浏览器 | `c88d1e9c5f89ab8088d017920d6b79c1973ff1d3bf16ebaf5373d96a14335020` |

本机证据根见§49.5，原始日志和归档仍属本机临时证据，不称作耐久共享档案。完整发布镜像/Flutter重建、HTTPS/uTP/IPv6、公网/多文件、多组额度和显式0、运行中限流后端失效、完整plan/apply更新、公共Downloads、正数硬配额及备份恢复仍待完成。GPD-R-033—R-037增加本次有限组合证据，不将正式0/54或FILEACCESS0/30改为全项通过。下一步验证限流后端失效拒绝及管理员额度变更后的受管重新准入，再继续公共Downloads权限组合；无发布、部署到现有业务、提交或推送。

## 50. 限流后端故障拒绝与受管恢复（2026-11-11）

继续GPD-R-020/025/030/033—035/054的已确认范围，不新增服务或放行策略。本轮恢复后已读回§49.7—49.8的完整新引擎r2结果：五个HTTP/BT/做种内核窗口及四条认证普通/Range正文流均已通过，并有原始统计复算与准确资源回收证据。该既有通过不重复宣称为本轮重新执行；此前上传停顿的实机原因仍未完全确定，不用一次通过擦掉失败。

### 50.1 当前测试范围

新增独立GPD-T-023，沿用新原生x86客户机、真实AD/Winbind、LLNG/官方UI、实际anasd/Core/任务队列/systemd hostd。先让两人完成本人HTTP任务并停止原实例，只在两个写入者都已停止后注入固定共享IFB故障：上传root缺失、下载个人类缺失、个人ceil被改大、有限共享池启用direct queue、IFB归属alias不符。两人的start都必须被拒绝，原容器ID/PID/启动代次/重启计数保持；不是拒绝后再由测试停掉无上限实例。

修复只能通过测试安装中原已运行的UID1000管理员队列提交生产`runtime.limits.prepare`。客户机测试检查点只携带顺序号及三个固定模式，不是产品API、任意命令桥或浏览器宿主授权。外来alias下管理员prepare也必须拒绝，不重标或覆盖外来对象；只撤销本轮注入的alias后才允许原准备任务恢复。旧generation和旧limits digest的准备请求拒绝且不改变完整池。原Alice恢复Ready后再次prepare应拒绝，保留运行代次；本人原task ID和两人原文件inode/真实UID/GID/0600/字节不变，旁观gateway/source保持。

该用例用于验证启动/重启时后端失效的拒绝与管理员准备恢复，不声称运行中规则被外部移除后即时自动停机，也不是正式CLI/Web plan/apply策略变更验收。既有不新增心跳/轮询daemon的设计不变；管理员额度变更、连续失效处理、公开分享、正数硬配额及完整恢复仍按原矩阵保留。

### 50.2 本轮执行基线

开工HEAD为ca2abd0a81bb2a5a69426d361ac887465ec1c3d4加现有工作树，其他主题改动全部保留。证据根 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bandwidth-recovery-20261111-llyev0yu` 保存开工字节、源/产物摘要、回归和每轮原始报告。ln只读MemAvailable=3580296KiB，原2048MiB客户机加512MiB保留门槛满足，owner实际启动前再核对；不计swap、不停既有服务，finance不安装或修改。

当前固定Gopeed含0001—0005，SHA c1818c145eb7d28bec256b86e981e52a04e699d9e6f7c24e3cb70f884d36dff5；当前补丁源与该已验证构建相符。八个ANAS管理/测试组件重新离线编译。新分支只新增测试与文档，不改产品限流规则、权限、限额、期限或正式要求。运行和十项宿主基线/定向回收需要以本轮实际报告收尾，不能提前标为通过；无镜像发布、提交或推送。

### 50.3 首轮初始化失败及未执行判据

本轮r1 `TestGopeedInstalledLimitsRecovery` 在309.73秒失败。新域LDAPS和原生LLNG discovery已就绪，但既有25秒目录监听器就绪检查未通过；它要求健康记录可读/可解码、pending=0且checked在10秒内。尚未启动浏览器、未进入故障注入，五种网络破坏、两个过期请求、管理员恢复及原任务恢复均**未执行**，不能用编译通过或§49带宽通过替代GPD-T-023实机验收。

原私有watcher日志仅有`directory reconcile committed`，没有保存当时health记录；这不能证明就绪，也不能证明没有提交。旧失败信息对原因的表述过强，现改为“就绪未确认”。新增有限诊断只保存health_read/health_decoded/checked/pending/observed_at，拒绝记录可能携带通知凭据的cursor或完整状态；保持25秒期限、10秒新鲜度和pending=0原条件，不通过延长超时或跳过检查制造成功。新诊断在r1结束后加入，已执行r1的输入和日志不改写，也不声称它解决了根因。

### 50.4 宿主基线变化、准确资源回收与暂停实机

r1准确scope为`/data/anas-fa-native-20261111.ItBpPJJf`。虚拟机正常关机、QEMU exit=0、未forced quit；独立只读复核确认本次VM文件/盘/密钥、owner/QEMU进程与转发监听均无残留，远端/本地报告SHA一致。但最终十项宿主基线有六项变化：containers、docker_unit_digest、nft_sha256、routes4、routes6、volumes；docker_config、docker_services、named_netns、networks四项相同。因此`cleanup_passed=false`，错误阶段host_baseline，不能因为临时资源已经移除而写成宿主保护通过。

保存的逐对象差异包含11个容器条目改变，例如WARP相关容器被替换、`buildx_buildkit_data0`出现，以及`buildx_buildkit_data0_state`卷新增。`r1-host-difference-review.json`保留准确前后对象，原完整before/after与nft文本不变。它们不是本轮fixture容器，且本轮根本未进入故障注入；没有向现有宿主Docker/路由/防火墙下发修改或恢复命令。变化的操作者及完整原因没有证实，不能归因其他人，也不能回滚、过滤或删除差异来得到一致结论。

暂停启动后续ln客户机。备用finance仅作只读条件检查：MemAvailable=1391860KiB，未找到qemu-system-x86_64，根盘使用92%，不满足2048MiB客户机加512MiB宿主保留。没有清缓存、停业务、计入swap或安装软件来挤出条件。ln再次读取有5099192KiB可用不等于宿主状态已稳定，不据此忽略刚发生的六项变化重跑。

### 50.5 当前代码、证据和交付边界

新增GPD-T-023及固定`--limits-recovery`、客户机测试/原队列协调接线已编译；hostd/网络/guard/Gopeed相关race、Core实例准入回归与Linux静态检查通过，产品代码未改变。实际执行r1的538项源清单与其输入保持原样，构建后只有三处同行TEST_CASES追踪注释的差异被准确记录；失败后新增的AD健康诊断另存`post-failure-readiness-diagnostic.patch/json`，不计为已在r1执行。后续编译检查与部署结论分开。

历史完整带宽r2的原始10份HTB JSON及普通/Range正文结果已复制到本轮`prior-bandwidth-readonly-review/`，以原独立复算脚本核对全部五窗口及5996544正文bytes通过。它是只读重算，不是新一轮部署；当前新增故障场景的失败不改写历史通过。此前上传停顿的唯一实机原因仍未确证。

当前首轮的结果、基线比较、原生日志SHA分别为`6783ea578a85acf6ad2ce9c7b70f02aa18b3dc44b855a197a04cf7e1e82367b4`、`75ab6dc2e6e3df7427b504559b238671f5393d210ab8767bf737c4d65cd8b731`、`ab42a8b489bfce99090f47e32b534092de3f218c22b1affbc6c71c87821b627a`。`r1-independent-verification.log`明确资源复核为零残留而整体exit1，`post-failure-host-conditions.json`记录备用条件。临时本机证据不称为耐久归档。

GPD-T-023仍阻塞，正式GPD0/54、FILEACCESS0/30与全部要求正文不变。待宿主容器/网络变更结束后重新取基线，再用新客户机及健康字段诊断重跑；保留本轮宿主失败，不通过放宽目录就绪/权限/计量或减少判据解阻。未执行管理员额度plan/apply、运行中规则失效监测、公共Downloads、正数硬配额或完整恢复；无镜像发布、现有业务部署、提交或推送。

### 50.6 收尾门禁

当前代码的Linux vet、AMD64 Runner编译、guest脚本语法通过；失败后健康诊断只编译验证，未上传重跑或伪装为已执行。已有runtimeguard、runtimelimits、hostaction及全部Gopeed包race，Core实例准入相关race回归通过。两主题53个active用例生成/check通过，只审阅更新本主题共用测试变化的实现摘要及新GPD-T-023摘要；既有要求摘要与两份正式需求正文未改。

Module生成/check、Contract check、需求覆盖/状态、计划/文档状态、文档站点实际构建及git diff --check通过。全仓catalog当前失败是bookkeeping、mail-access、mail-integration、workspace-temp-storage四份生成README过期，不再沿用早期两项实现摘要的描述；未替其他主题生成或提交。站点只保留既有大分块提示。日志为`final-gates.json`及对应final-*.log。

最终本轮生产文件无改动，变化仅是测试、故障诊断、文档/用例追踪及生成镜像；无相关本机owner或远端临时VM残留。GPD-T-023功能与本轮宿主保护仍不通过，不因源码/目录门禁成功而改变结论。未发布、提交或推送。

### 50.7 用户要求下重新预检并继续（2026-11-11）

用户明确要求“现在ln符合测试要求吗？如果符合就继续测试”。本次先只读采集两次既有十项宿主基线，间隔约61.07秒：容器、Docker配置/服务/unit、网络、卷、netns、nft和IPv4/IPv6路由全部相同，boot_id相同且无其他QEMU。两次MemAvailable分别4912968/4855520KiB，均高于2048MiB客户机加512MiB保留所需2621440KiB；/data可用2936870375424字节，4个CPU。这个稳定观察只说明启动前条件具备，不能保证随后不会有并行变更，也不改写§50.4历史失败。

交互账号直接打开/dev/kvm返回EACCES，因此第一份原始预检eligible=false原样保留；既有owner并不是用交互GID启动QEMU。再按原既定sudo setpriv路径，以UID1000/GID108(kvm)、空附加组、清空capabilities和no-new-privileges实际打开KVM，GET_API_VERSION返回12。没有修改用户组、设备权限或放宽隔离。原始工具检查、两次完整基线及准确启动身份检查合并为`eligibility-decision.json`，结论可运行；QEMU/qemu-img/xorriso及缓存基础镜像均存在，owner仍在实际启动前重验内存、基础镜像SHA和独占VM条件。

本轮独立证据根 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-ln-recheck-20261111-7z_gdmgc` 保留工作树相关字节、HEAD/git状态、预检完整nft/基线及运行记录；先前所有实验根不写入。当前八个ANAS工具重新离线编译，固定0001—0005引擎仍为c1818c145eb7d28bec256b86e981e52a04e699d9e6f7c24e3cb70f884d36dff5，测试包含上轮新增的目录健康有限诊断，原25秒/10秒条件不改。第一次本机输入拷贝因混合AD文件名映射失败，尚未新建VM；明确各源映射后完成，不当作产品失败或验收通过。

当前r1已准备549份执行输入源摘要，新建客户机按原GPD-T-023执行，未在当前段提前宣布通过。仅使用准确新VM，不挂宿主Docker socket/业务目录，不在finance安装软件，不提交、推送或发布。最终原生功能、宿主前后比较和独立回收须分别收尾。

### 50.8 本次首轮目录命名失败及独立第二轮

本次新r1已通过上次阻塞的目录监听器健康检查并发布浏览器就绪信息；外部浏览器在启动前拒绝证据路径`anas-gopeed-ln-recheck-*`，因为它不在既有测试作用域名称白名单中。具体错误为`explicit new evidence scope required`，不是身份、限流产品或宿主资源故障。故障注入仍未执行，291.55秒整体FAIL原样保留，不能把“目录健康已通过”写成完整用例通过。

该r1正常关机/QEMU0/cleanup=true且十项宿主基线全部相同。独立核对无VM文件/盘/密钥、owner/QEMU进程及本次监听残留，原日志与远端SHA匹配，549份执行源完全一致。它与预检至VM启动的十项基线也一致，未重现历史六项宿主变化。

修正仅发生在Git外的证据目录：在同一证据根下新建`anas-gopeed-bandwidth-recheck`，符合原已允许的`anas-gopeed-bandwidth-`前缀。浏览器作用域、固定localhost/SPKI/账号限制以及所有产品和测试代码均未改变，未扩展白名单。新的r2复用逐字相同的九份产品/测试二进制（含固定Gopeed），以另一台全新客户机执行；不重复使用失败VM、跳过浏览器或覆盖首轮日志。结果仍须读回并独立核查；无提交推送或宿主业务操作。

### 50.9 当前r2的首个拒绝通过、管理员恢复失败及Fail2ban变化

本次r2以相同产品/测试输入在新2048MiB客户机执行，实际启动前MemAvailable=5031564KiB；前一轮after与本轮before十项宿主基线仍全部相同。目录健康就绪、真实AD/LLNG和两用户官方UI浏览器8/8通过，两份151552字节原HTTP文件来自实际UID11103/11104、GID10513、0600，未复现上次目录就绪阻塞。

两个原引擎受管停止后，准确移除客户机内本Module上传IFB的root qdisc；两人的服务start均被拒绝，原容器ID/PID/启动代次/重启计数保持。`limits-recovery.json`仅记录`missing-upload-root`这一个故障成功拒绝，不能推导其余四类已执行。随后原UID1000管理员队列真实提交`runtime.limits.prepare`，结果failed，hostd原生日志定位到`Runtime admission failed: stage=network-pool`，测试在`administrator prepare unexpected result: mode=prepare succeeded=false expected=true`处退出。整体419.46秒FAIL；没有用直接tc重建、跳过恢复或回放旧通过结果解阻。

目前证据仅能定位到生产共享池准备阶段，尚不能确定具体内核命令或哪次核验失败；没有按猜测修改生产限流代码。其余缺失个人类/放大ceil/直通队列/外来alias、过期请求、有人运行时拒绝prepare、恢复后原任务保留均未在本轮完成。原来§49的五窗口成功仍是其历史范围，不与本次首个拒绝拼成完整故障恢复通过。

准确远端 `/data/anas-fa-native-20261111.JDrTZeSG` 正常关机、QEMU0、未forced quit，独立只读检查VM文件/覆盖盘/密钥、owner/QEMU进程与本次监听均为零残留。原始报告、日志、故障JSON的远端/本地SHA一致，549份执行源完全一致。资源回收已经完成，但严格十项宿主门禁只有9项相同，`nft_sha256=false`，故`cleanup_passed=false`、错误阶段host_baseline；现有容器、Docker配置/服务/unit、netns、网络、IPv4/IPv6路由、卷这九项均未变。

完整nft文本差异只有`f2b-sshd`链新增`ip saddr 5.231.242.245 counter reject`。只读查询`/var/log/fail2ban.log`得到同一地址的Found与`2026-11-11 21:30:15,301 ... [sshd] Ban 5.231.242.245`记录（按服务器日志时间原样保存）；journal查询无记录，与文件日志证据分开记录。已确认这是Fail2ban自动封禁事件，不再笼统归因为未知容器/网络重建。没有清除该规则、停用Fail2ban、改动既有容器或修改比较口径。保持本轮严格基线失败，不静默豁免自动安全规则。

原始证据位于本节父根的`anas-gopeed-bandwidth-recheck/r2`。`r2-host-nft-diff.txt`、`r2-firewall-readonly-attribution.log`、`r2-independent-verification.log`和`r2-verification.json`分别保存准确规则差异、封禁来源、独立零残留/摘要核对与整体失败。该本机临时目录不是耐久共享归档。

| 本次r2证据 | SHA-256 |
| --- | --- |
| 输入归档 | `33ab0f2f8d167c609e2d759e45daaa0d390f0cd4ad7131168123fa671089bea1` |
| 当前安装runner | `cf8e25793e1198f1d60c11daaec4ca330635667d0ef8590511d96b37432cb470` |
| 当前hostd | `c7cbe21fb30df7a1e0095a2c606d4fd7b3f1a5d694987a7bdaff4b686a504bd7` |
| 完整原生测试日志 | `f4663f6ff83971c1dc04826b5cd04136d283503cac72bfa94e9103db16779ef0` |
| 限流恢复观察 | `9222a5cd0f9ffd857e55da65bdc054720d4caeb4ba837b8e392f5e0f05c2568e` |
| 真实浏览器结果 | `78d8e984ecbae803480b4f5875be8ce4fb4088847ed085fe4903fb72ac5c9861` |

本轮说明：ln在预检时资源和观察期稳定性符合既定启动条件，因此按用户授权继续。功能验证发现的是管理员共享池恢复未通过，不是内存不足；期间正常Fail2ban事件另使严格零变化门禁失败。后续应定位`ApplyNetwork`内具体失败步骤，再重跑全部GPD-T-023；不把“正常自动封禁已解释”改写为本轮十项一致，不停安全服务来制造通过。没有修改任何产品或测试源码、正式需求、发布镜像、提交或推送。

### 50.10 本次收尾门禁与剩余项

当前runtimelimits/hostaction/runtimeguard/Gopeed runtime竞态回归、Linux vet和guest脚本语法通过；两主题53项catalog check、Module/Contract check、需求覆盖/状态、计划/文档状态、站点实际构建及git diff --check通过。全仓catalog仍因bookkeeping、mail-access、mail-integration、workspace-temp-storage四份生成README过期而失败，未代改其他主题。正式要求正文未改，549份本次执行源仍完全相符。

当前本轮Git变化仅为Gopeed计划与两份中英文README说明；产品及测试逻辑没有修改。所有原生轮次与预检/封禁来源证据保留，相关本机owner进程为零，两个准确远端作用域均已独立确认无临时资源。§50新故障恢复仍未通过，不将回归和文档检查替代实机判据。后续先定位管理员`runtime.limits.prepare`的network-pool失败，再在符合原保护条件的独立环境重跑；不关闭Fail2ban或豁免nft变化来取得表面通过，无镜像发布、git提交或推送。

### 50.11 共享池恢复的生产内核最小复现

继续定位§50.9实际`runtime.limits.prepare`在network-pool阶段失败，保留§51独立公共文件工作，不改写历史失败。当前证据根 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bandwidth-poolfix-20261111-xuopx5hr` 已冻结开工相关文件及HEAD/工作树，ln重新只读预检约61秒十项宿主基线相同，MemAvailable=4753704KiB，既定UID1000/GID108无capabilities的KVM路径返回API12，满足原完整预算。Fail2ban保持开启。

先使用独立1024MiB新客户机和其中新netns直接调用生产ApplyNetwork：检查重复准备、上传root缺失、下载个人类缺失、个人ceil扩大与direct queue故障。这个小探针只隔离内核重建，不冒充AD/HTTP/hostd授权链。只有两个准确测试IFB，没有任何用户引擎；测试失效后的固定命令诊断只为定位，不能替代原调用或算作修复通过。原代码/二进制摘要先行保留，生产未修改时先执行反例。随后修复及完整GPD-T-023需各自实际取得结果和独立宿主/回收证据，不延长权限/就绪/产品超时，不停用安全规则。

### 50.12 已复现的HTB重建缺陷与最小修正

小客户机diagnostic/r1使用未改生产代码，原生重复ApplyNetwork及root缺失/个人类缺失/ceil扩大后重建均失败。固定命令诊断实际返回`Error: Change operation not supported by specified qdisc.`：已有相同HTB根的`qdisc replace`进入内核不支持的change路径。原故障注入中的direct queue同样使用`qdisc change`，在进入断言前就失败；这项测试准备失败单独保留，不记成产品拒绝成功。原报告0.47秒FAIL，正常关机/QEMU0，十项宿主基线一致，未使用Docker/AD，也不冒充完整链路。

当前修正仅在生产ApplyNetwork：既有归属/生命周期锁/全体停止检查之后，先读回并核验两个IFB现有root；只允许无显式队列、默认noqueue，或本产品`htb/1:`。任一foreign/歧义root拒绝且不先破坏另一池。每条命令仍重验授权和接口归属，先移除已确认的自有HTB root，再按原冻结Program重建并最终独立回读。AttachNetwork没有新增共享池重置，仍只附着本人接口；不在其他用户运行时删队列，不修改限额、identity或guard放行条件。

故障测试的direct queue改为在准确停止测试IFB中删除旧root并按原Program完整重建，仅把direct_qlen设为1000；原个人类全部保留，之后仍必须通过真实管理员任务修复，不能由测试回填正常配置。新增纯解析反例拒绝外来kind/handle、歧义root及缺失/损坏信息，原生探针另核对foreign下行root使Apply拒绝且健康上传池原类保持。

当前新完整r1使用重编译的九个ANAS工具（额外包括同包内核探针），先在客户机独立netns通过原生探针才能启动AD/UI的GPD-T-023。已冻结559份当前选择源及二进制摘要；Gopeed固定引擎保持0001—0005旧已验证制品。该阶段的包race、Linux vet与guest语法通过，完整运行结果未提前计入。原失败输入和原始日志保持，不通过升级内核/改工具/放宽权限/关闭Fail2ban处理。

### 50.13 用户指定nans.lan的隔离完整续测（2026-11-12）

用户明确指定`nan@nans.lan`继续。SSH默认22已验证；新主机可用内存13909096KiB、根盘空间充足，sudo非交互可用，原Docker服务存在且不得修改。KVM仍按既定setpriv方式使用UID1000/主GID992、空附加组、清空capabilities/no-new-privileges，实际GET_API_VERSION=12，不改系统账号组或设备权限。

宿主原来没有QEMU/qemu-img/xorriso。只把本机已配置APT源的28个准确依赖包下载并dpkg-deb解包到独占`/var/tmp/anas-gopeed-tools-20261112-djhqrkjt`，未运行包安装/维护脚本或修改系统软件包数据库；三工具实际版本检查通过。用私有wrapper指定动态库和固定SeaBIOS目录，不安装libvirt、不重启Docker/安全服务、不使用现有业务容器。依赖仿真、包摘要和前后dpkg状态在本轮证据中保留。

沿用原已校验Debian13基础镜像SHA `5754395abffb1d384d50f6d0945d46d1beb7be42a7e786e4fc4a6f27270ab16f`，从既有ln缓存只读取回并复制至nans后再次核验；没有改镜像版本或guest预算。完整fixture仍为2vCPU/2048MiB，加512MiB宿主保留，独立磁盘、restricted user network及回环SSH，不挂宿主目录/Docker socket。只有Git外owner的准确主机/端口/路径和工具位置改变，所有产品/guest判据保持。

本轮证据根`/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bandwidth-nans-20261112-h8d6ctmt`记录开工基线、559份当前执行源和9个重新离线编译的ANAS管理/测试程序；固定0001—0005 Gopeed引擎仍为`c1818c145eb7d28bec256b86e981e52a04e699d9e6f7c24e3cb70f884d36dff5`。旧ln poolfix/r3只发生scp连接中断，原本机transfer.log明确失败；准确远端目录为空，没有reports/VM/进程，未启动第三台VM，不能把其记为containerd失败后又执行了一轮。此前已执行各轮的失败及原生5子场景通过分别保留，不拼接为完整通过。

nans新轮次先执行当前生产ApplyNetwork原生五子场景，再执行真实AD/LLNG/官方UI、原管理员队列/hostd的GPD-T-023。启动前另取两次十项宿主基线和资源检查，实际启动再核验；功能与收尾仍以新轮次报告和独立复核为准，不提前宣布通过。正式需求不改、公共Downloads独立工作保留，无镜像发布、业务部署、提交或推送。

### 50.14 nans实机五故障与管理员恢复通过

nans预检60.10秒内十项宿主基线一致，MemAvailable由13884468至13913892KiB，无其他QEMU且boot_id相同。实际成功轮次开始时13797156KiB，满足原2048MiB客户机加512MiB宿主保留，未计swap或停止其他服务。

新r1在启动客户机前因私有QEMU找不到`vgabios-stdvga.bin`退出，未执行产品测试。原因是解包工具的SeaBIOS位于私有目录而不是系统默认位置；只在该工具树中为已有固件建立相对链接，没有安装系统软件或修改guest/product。该失败保留qemu_exit=1/cleanup_passed=false，十项基线相同，独立确认准确scope `/home/nan/anas-fa-native-20261112.FrnKzXd4`无VM文件、进程或监听残留。不能把“零残留”改写为启动通过。

r2以完全相同的9份ANAS二进制及固定Gopeed、未改的guest测试，在新scope `/home/nan/anas-fa-native-20261112.UpXuZEtu`执行。当前ApplyNetwork的五项原生重建测试全部通过（0.64秒）；完整`TestGopeedInstalledLimitsRecovery` **92.48秒PASS**，客户机11/11、原生AD/LLNG与官方UI浏览器8/8通过。不是用内核小探针替代管理链路，也没有在测试中直接修好生产规则冒充管理员准备。

| 判据 | 本轮原生结果 |
| --- | --- |
| 上传root缺失、下载个人类缺失、个人ceil放大、有限池开启直通、外来IFB alias | 五种真实故障下，两名用户的服务start均拒绝，原容器ID/PID/启动代次/重启次数不变 |
| 生产管理员恢复 | 四类规则故障由原UID1000管理员任务队列提交runtime.limits.prepare，经实际systemd hostd重建并回读准确共享池；不增加用户级tc权限 |
| 外来归属 | prepare拒绝且外来alias未被覆盖；只撤销本次注入alias后原准备动作恢复 |
| 过期generation及过期limits digest | 两类真实准备请求拒绝，正常池保持 |
| 活跃写入者存在时prepare | 原Alice受管恢复Ready后拒绝重建共享池，保持运行代次和限制 |
| 原任务与文件 | 原Alice任务ID/done及进度可读；两份151552字节文件inode、实际UID11103/11104、GID10513、0600和内容保持，gateway/source不变 |

该结果关闭§50.9管理员network-pool重建失败的当前完整用例缺口。实际验证的生产network.go、network_linux.go和原生测试源码与上轮修复后r2完全相同。本轮没有新增生产补丁；QEMU固件工具路径适配不改变引擎、授权、限额、目录就绪条件、计量误差或产品期限。旧内核缺陷反例及各失败轮次不被覆盖。

### 50.15 独立证据、宿主保护及仍未覆盖范围

成功r2正常关机、qemu_exit=0、无forced quit和cleanup_errors，probe_passed/cleanup_passed均为true。十项nans宿主前后基线严格相同，包括原容器ID/PID/状态/重启次数、Docker服务/配置/unit、网络、卷、netns、防火墙与IPv4/IPv6路由。`r2-independent-verification.log`另核对远端/本地SHA、完整原始before/after与比较摘要，确认VM盘/密钥/进程/本次端口零残留，559份执行源全匹配，浏览器结果脚本SHA正确。

两轮只读宿主观察及故障注入分属物理nans与新客户机；内核修改未作用于物理宿主或现有容器。系统软件包状态在私有解包前后相同，没有安装libvirt、变更账号组或停用安全服务。原始报告/输入与私有工具缓存保留供复核及后续独立测试，它们不是运行中VM或系统安装，不声称整个临时证据目录已经删除。ln仅核查旧传输中断/读取固定公共基础镜像，未启动新测试；finance未使用。

| 本次r2执行制品/证据 | SHA-256 |
| --- | --- |
| 输入归档 | `6d7b59d94048611a235ef6a85d0623049337cbccb3fde486bb7186cb6113a092` |
| 当前runner | `90e3b69e1be9ef9ee0bb9fa30a25f4da9b61a6dc0576c720b719acdb58264e3c` |
| 当前hostd | `e8760893823e3c3b281881ccabd2b1c570c4d3fd26902dcdb9c0ec1ef35710e9` |
| 固定Gopeed | `c1818c145eb7d28bec256b86e981e52a04e699d9e6f7c24e3cb70f884d36dff5` |
| 原生完整日志 | `98d104a445b2c01b42418e85c056a1037a4545784d81aa72e463a1c39252ff8c` |
| 五故障/过期请求/恢复观察 | `88789dbe5e4d12afba209107bbdfaad015687459cf023edad2637e982f4c8f09` |
| 原生登录官方UI结果 | `1b3ab776551330ff24b70640d9181c4f8d04f4487159ff7eadc7fea29ad504a9` |

证据根见§50.13，指针`/tmp/anas-gopeed-nans-evidence`；远端准确scope见上文。原始日志仍是本机/实验机证据，不视为已上传耐久共享归档。GPD-T-023当前固定组合通过不等于全部正式要求通过：运行中被外部删除规则后的即时监测、管理员额度plan/apply变更、公共Downloads四组合、正数硬配额、所有Provider/发布镜像与完整备份恢复仍保留。GPD0/54与FILEACCESS0/30不据此批量改完成。下一步验证管理员额度变更后的受管重新准入，并保留§51独立共享文件工作；未发布镜像、部署到现有业务、提交或推送。

### 50.16 nans续测收尾门禁

本轮runtimelimits/hostaction/runtimeguard/Gopeed runtime的race、Linux vet与guest脚本语法通过；Module生成/check、需求覆盖/状态、计划/文档状态、文档站点实际构建及git diff --check通过。Gopeed23条用例的当前要求/实现摘要逐条一致，`gopeed-digest-review.json`记录零差异；这不是23条e2e全部运行，也不冒称全仓catalog通过。

尝试单独生成Gopeed作用域catalog因共用测试文件声明FILEACCESS ID而拒绝，该Git外验证树不是合法跨主题目录，不以删除追踪注释或复制旧实现绕过。全仓catalog仍被FILEACCESS-T-031/T-032的实现摘要过期阻塞，另有file_access中英文参考/技术生成文档过期，Contract check失败。它们属于§51独立共享文件工作，未代改签署或生成。最终门禁逐项保留在`final-gates.json`，文档站点构建通过不取消这些失败。

成功r2结束及文档生成后再次核对559份执行源全部一致，正式Gopeed/统一文件需求正文未改；本轮生产及测试逻辑没有改变，Git变更仅本Module计划/双语说明与相应生成镜像。准确两轮临时VM已回收；私有工具/输入和报告按§50.15保留。GPD-T-023当前限定实机组合通过，整个Module正式验收仍未完成。无系统工具包安装、ln/nans既有业务容器修改、镜像发布、提交或推送。

## 51. 公共Downloads接入的共享层前置（2026-11-11）

用户继续公共Downloads四组合。先在统一文件层落地受信共享策略、准确目的ACL及实际RO挂载校验，执行记录统一见[文件接入计划§32](../../../../dev-docs/plans/userdata-file-access.md)。本阶段不把公共路径直接追加到Gopeed白名单、不将用户请求变成共享写授权。现有个人目标、状态/IPC、限流和做种语义保持；Gopeed公共目标及真实HTTP/BT文件创建仍须在共享层通过后接入。§50管理员限流池故障恢复的失败与宿主安全规则变化原样保留，不把独立文件矩阵成功当成该问题已解决。

## 52. 额度变更后的受管重新准入与真实下载（2026-11-12）

用户恢复Mac工作区访问后继续，沿用指定`nan@nans.lan`的新独立客户机。先确认AGENTS、Git及当前源码可读，不拿旧已通过二进制代替新的测试；开工HEAD为ca2abd0a81bb2a5a69426d361ac887465ec1c3d4加原工作树。证据根`/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bandwidth-policy-20261112-no6axcri`保存相关文件原字节、Git状态、当前输入/构建日志及各轮原始证据，不提交或发布。

### 52.1 范围与尚未完成的发布路径

按GPD-R-025/029/030/033—035/037继续分阶段实现。当前通用deployment activation按Module选择stop/start，尚未在Gopeed完成逐实例影响计划、真实配置提交及完整plan/apply联合验收。本轮**不把测试写入冻结limits清单称为真实配置发布通过**：新GPD-T-024把“管理员已发布的候选策略”作为固定测试输入，在原UID1000客户机协调器和原生命周期锁下、确认两个引擎都已停止后替换该输入；随后旧摘要拒绝、管理员任务队列runtime.limits.prepare、systemd hostd内核重建、服务start/guard重新准入均走生产实现。

候选为三个明确组合：共享下/上行128/64KiB/s且个人96/48、64/32；共享384/192KiB/s且个人288/144、192/96；共享192/96KiB/s且两个个人均显式0。普通用户没有获得准备/策略修改接口，测试检查点仅固定mode和顺序号，不接收路径/命令/身份/数值。最后同样在所有写入者停止后恢复最初测试策略。全局变更本就涉及两个写入者，本轮不宣称实现个人变更无需重启旁观者。

### 52.2 新判据与观察边界

每个候选发布前显式停止两个原实例。准备请求携带真实前一策略digest必须拒绝；新策略已发布而旧内核池尚未更新时两人的start必须拒绝且原ID/PID/StartedAt/RestartCount不变。只有原管理员队列准备当前digest且内核父子rate/ceil回读匹配后，实际原容器才可启动；原浏览器创建的task ID/done/进度每次读回，两个原文件及新增文件的inode、真实AD UID/GID、0600与内容保留。活跃池prepare拒绝由真实生产动作验证，测试发布输入自身的全停限制不冒称产品plan/apply已实现。

每轮用同一无节流HTTP源创建两个8MiB实际下载，先证明源供给超过最高共享上限四倍，再3秒预热、20秒HTB父/子字节差。沿用§49的108%上界加32768字节、70%共享饱和下界；两任务窗口前后仍在运行且代次不变，全部正文完成后逐字核对。个人显式0仍受共享上限，不能转成无限直通。上传额度只独立内核回读，**本轮新额度的饱和BT/上传窗口未测**；历史§49不拼成它已通过。

新增Hook纯测试把rate-only修改/个人显式0送入真实calculate/render及共用配置校验，要求稳定绑定、file_access意图和Compose字节保持，只有limits摘要和对应额度改变，不扩展目录/身份权限。该测试证明渲染语义，不代替Web/CLI配置交易或正式部署流程。

相关源码已通过Hook race、Linux vet和guest语法；完整nans测试须等本轮真实结果及十项宿主基线/独立回收后收尾，不提前标为通过。使用既有私有QEMU工具和原SHA基础镜像，不安装系统包、不挂宿主业务目录/Docker socket、不修改ln/nans既有容器。生产接口/超时/权限与正式需求不变。

### 52.3 nans首轮功能通过与宿主差异（2026-11-12）

新r1 scope `/home/nan/anas-fa-native-20261112.5b0ODiNL` 的`TestGopeedInstalledLimitsPolicy` **378.03秒PASS**，客户机10/10、真实AD/LLNG/官方UI浏览器8/8均成功。三种候选先拒绝真实前一digest，旧池下两人start拒绝且原容器状态/代次不变，经原管理员队列prepare及实际内核回读后，同一两个容器重新准入。活跃池prepare拒绝，原task在每轮新准入后可读，旁观gateway/source运行代次不变。最后恢复原冻结策略与内核池，保持全部写入者已停止。

原始HTTP供给超过最高额度四倍；每组2份8MiB下载完整逐字核对，两份原151552字节文件及六份新增文件共8个原对象的inode/UID/GID/0600/内容保留。个人显式0并未绕过共享池。下表从6份原始tc统计独立重算，不只相信passed字段；BPS在内核实例边界计量含协议流量，保持原108%上界加32768字节信用及70%共享饱和下界，不主张瞬时精确硬上限或用户公平性。

| 候选 | 观察秒 | 共享KiB/s | Alice KiB/s | Bob KiB/s | 共享/个人配置KiB/s |
| --- | ---: | ---: | ---: | ---: | --- |
| 降低额度 | 20.016 | 127.911 | 63.643 | 64.268 | 128 / 96 / 64 |
| 提高额度 | 20.011 | 383.146 | 226.251 | 156.895 | 384 / 288 / 192 |
| 个人显式0 | 20.011 | 192.032 | 96.385 | 95.646 | 192 / 0 / 0；有效个人上限仍不超192 |

功能报告`probe_passed=true`，正常关机、QEMU0、无forced quit；独立检查准确VM文件/盘/密钥、owner/QEMU进程及本轮监听均为零残留，远端报告与本机SHA一致，561份执行源码逐项匹配。**整体门禁仍失败**：十项宿主基线只有docker_unit_digest改变，故cleanup_passed=false/host_baseline；其余容器、Docker配置及服务进程、网络/卷/netns/nft/IPv4/IPv6路由九项相同。不能把资源已经回收改成宿主完全未变。

只读追查发现Docker当前加载`/etc/systemd/system/docker.service.d/anas-macvlan.conf`，其mtime/ctime为2026-11-12T03:43:28.408042Z，位于本轮before(03:36:47Z)和after(03:43:42Z)之间；原docker.service/docker.socket文件mtime未变，Docker主进程仍是11月11日启动。本任务没有创建/更改该drop-in或reload/restart宿主Docker，准确操作者未证实。当前unit正文单独存于远端私有诊断，普通日志只保留路径/摘要/时间。没有删除该文件、回滚服务、过滤比较项或重写原失败报告。 另将当前systemctl cat文本中的这一准确新增片段仅在内存中移除，得到的SHA与原before摘要逐字一致，确认这一个片段足以解释全部unit摘要变化；这是归因计算，不修改原始快照或豁免宿主门禁。

证据：`r1-independent-verification.log`、`r1-policy-verification.json`保存功能/原始窗口独立核验与严格整体false；`r1-host-unit-attribution.json`和`r1-unit-section-comparison.json`保留只读归因。候选发布依旧是明确的测试输入替换，不能把本次功能通过称为真实CLI/Web plan/apply完成，也不借历史BT窗口宣称新额度的BT/上传实测通过。后续正式配置提交、变更影响与选择性应用继续保留为未完成；不增加轮询服务或放宽权限。

### 52.4 当前执行制品与未覆盖项

本轮工作树改动仅新增GPD-T-024及测试协调/入口、Hook纯测试、用例追踪和中英文文档，没有新增生产接口或修改生产权限/限流逻辑。功能证据与宿主保护结果分别记录：r1实际功能通过而整体校验false；不改写§50在另一新客户机中的独立通过，也不把两个轮次拼接成新的整体通过。

| 当前r1制品或证据 | SHA-256 |
| --- | --- |
| 输入归档 | `ca690cdfc0c10c666f02c9f171a24177445f35309d110435c452e16120ba5156` |
| 当前runner | `4d2396acc7fa1f8a25aae936cd6e87ed662b3788b348672d4ec006f8bce0fd9d` |
| 当前hostd | `e8760893823e3c3b281881ccabd2b1c570c4d3fd26902dcdb9c0ec1ef35710e9` |
| 固定Gopeed引擎 | `c1818c145eb7d28bec256b86e981e52a04e699d9e6f7c24e3cb70f884d36dff5` |
| 原生日志 | `07a45a93957105060e17f31004e2b3a03a323da338faff449fc58036ff5e17c1` |
| 额度/窗口/任务保留观察 | `78a40af1350f91e186a65f4fa46b2dfeef4339405fff47711a68b4294b514c4b` |
| 官方UI浏览器结果 | `ba49a48e98eef7311d58c7676788f288b2e8116264a524288ba817b809e606a7` |

证据指针`/tmp/anas-gopeed-policy-evidence`指向§52本机临时根，原始输入、报告及私有工具仍保留，并非已上传的共享耐久档案。新策略下的实测仅HTTP下行，上传父/子类由内核回读验证；BT/饱和上传、正式配置提交/plan/apply和选择性实例更新、运行中外部破坏监测、公共Downloads、正数硬配额及完整备份仍未完成。GPD0/54和FILEACCESS0/30不因子集功能通过而更改。未发布、提交或推送。

### 52.5 收尾检查与后续发布工作

本轮Hook rate-only/显式0测试、全部Gopeed及runtimelimits/hostaction/runtimeguard的race、Core Managed与计量反例race、Linux vet及guest语法均通过。重新离线编译8个当前ANAS程序，固定Gopeed制品摘要不变；完整上游Flutter/所有Provider镜像构建不在本轮。原生执行后再核对561份源码无差异，正式两份需求正文与开工字节一致。

只审阅更新本Module受共用测试变更影响的实现摘要和新GPD-T-024摘要，既有要求摘要未改。使用Git外逐字相同的生产catalog生成器及临时调用器，校验全树结构/TEST_CASES引用和Gopeed严格摘要，只生成本Module README；另外主题的摘要检查明确未签署。`owned-catalog-render.log`和生成器SHA保存这一范围，不把它当成全仓门禁通过。

Module生成/check、需求覆盖/状态、计划/文档状态、站点实际构建及git diff --check通过。全仓仍有三个明确阻塞：Samba FS Dockerfile构建输入缺少传递依赖internal/actionabi；file_access中英文参考/技术生成文档过期；FILEACCESS-T-031/T-032实现摘要过期。它们未由本轮测试改动产生，亦未代改/代签署。准确返回码与诊断见`final-gates.json`及对应日志；站点构建成功不抵消这些失败。

r1功能与独立计量成功、宿主严格门禁失败的结论保持。未再启动未知状态客户机，独立零残留核验已完成；输入/日志和既有私有工具缓存保留。后续工作仍需把正式配置提交、变更影响计划、共享池全停准备及对应实例受管更新接入真实CLI/Web plan/apply，并在稳定宿主窗口重新验收，不能直接把本次测试协调器变成产品接口。公共Downloads、正数硬限与完整恢复继续按各自需求推进。本轮无镜像发布、既有业务部署、git提交或推送。

## 53. 真实配置计划与apply的活跃实例保护（2026-11-12）

按用户继续授权推进§52尚缺的正式配置路径，仍仅在指定nans.lan的新隔离客户机验证。开工基线和当前记录位于 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bandwidth-apply-20261112-3j56fs0r`。发现通用activation按Module执行down/up，直接用于个人额度更新会中断同Module其他用户；本步先落实必要安全边界，不将这种粗粒度重启包装成选择性应用。

当前CLI与Web已有同一配置交易、部署计划及apply服务，继续复用，不增加配置接口、存储副本或后台服务。计划通过既有module_plans字段显示“若当前受管Module实际变更，需先显式停止登记实例”、稳定ID列表与当前部署范围摘要；它是条件性影响提示，计划阶段不轮询Docker或假称已停机。当前不可变前驱范围进入原计划digest，前驱变化必须重新计划。

正式apply在自动快照、before_stop或Compose down之前，从准确当前部署核验旧实例实际Docker身份、配置hash、状态和显式PID0。任一实例仍运行、暂停、重启中或观察不确定，拒绝更新且不作停止/重建补偿；allow-risky和snapshot不绕过。完全未变的Module不检查/停止其用户，整个部署确需快照时所有受管写入者也须先显式停止。原运行锁保持，计划许可不替代执行时的状态复核。

本步不宣称解决所有个人配置的细粒度更新；安全退路是拒绝隐式全量中断，不自动把个人操作扩成停掉全体用户。已停实例的完整候选发布、逐实例执行与共享池自动准备仍须后续接完。测试将分别验证真实CLI config set/Web应用层PutConfig交易→计划确认失效、公共Apply入口的活跃用户拒绝，以及新客户机中的真实两用户状态/文件不变；成功的单元或停止前置检查不记为完整发布通过。正式需求不改，现有宿主Docker/配置/网络保持不动，不提交或推送。

### 53.1 当前代码与真实配置/计划检查

新增通用`internal/runner/managed_apply.go`，不在Core解析Gopeed策略。计划复用已有module_plans、原CLI/HTTP DTO和Web计划表，不新增endpoint或持久化副本。摘要绑定当前部署/登记/资源元数据，原工作目录和私有配置不输出。apply早期以及实际拆除前均复核；整个部署需要快照时另核验全体受管写入者，持有原生命周期锁，不调用用户级网络修复。

GPD-T-025的本机合同/单元用真实共享ConfigService.PutConfig交易（含审计观察者和validator）、真实CLI `config set --defer`及真实Plan服务，核对旧确认失效和活动部署不变。该段使用通用demo注册，不冒称已经用Gopeed管理浏览器完成参数发布。HTTP测试通过原HTTP路由核对计划元数据与确认绑定，规划器为明确替身；其限制与真实配置服务测试分别记录。

13种实际观测反例/正控覆盖退出与确认无对象、运行、只有另一人运行、暂停、重启中、已退出但PID非0、缺失/null PID、双对象、外来工作区、损坏JSON、查询失败。只有显式PID0且准确created/exited或成功查询确认不存在才通过。公共Apply即使snapshot=true、allow-risky=true也不得绕过，拒绝后active/state保持、候选仍ready。未变Module不发Docker查询，整个部署静默检查则仍拒绝活跃写入者。

首轮测试准备曾误写类型约束`min`，真实schema拒绝；修正测试为既有`constraints.minimum`后重新运行通过，没有放宽生产验证。固定源码编译与Linux vet通过；这些检查不替代下面的实机结果。

### 53.2 nans真实公共Apply拒绝与任务保持通过

新scope `/home/nan/anas-fa-native-20261112.xejfc8bY`，预检60.22秒十项宿主基线相同，MemAvailable=13411444KiB，按原2048MiB客户机加512MiB保留，不停宿主服务。当前8个ANAS管理/测试工具重新编译，固定0001—0005 Gopeed引擎不变。`TestGopeedInstalledApplyPreflight` **63.31秒PASS**，客户机13/13与真实AD/LLNG/官方UI浏览器8/8通过。

两名用户先经真实官方UI建立本人151552字节任务/文件；原UID1000客户机协调器调用真实公共Apply服务，对一个明确预备的固定候选请求snapshot/allow-risky。两人运行时被拒绝；管理员通过原服务API显式停Alice后，Bob仍运行时再次拒绝。每次都独立核对该项目四个原容器ID/状态/PID/StartedAt/RestartCount保持，原任务ID/done及进度读回，原活动部署与候选ready状态不变。

最后显式停Bob，只执行真实停止前置检查正控并通过，**没有执行完整成功候选激活**。两份文件inode、真实AD UID11103/11104、GID10513、0600和全部内容保持。固定候选文件是测试输入，不能用这段结果宣称正式Gopeed物化、自动共享池准备或个人选择性应用已完成。与§52的已发布策略输入测试保持不同边界，不拼接为完整发布。

### 53.3 宿主与证据独立复核

功能及owner清理报告均true，正常关机、QEMU0、无强制退出/cleanup_errors。nans十项原宿主基线严格一致，另外保存Docker完整unit前后文本并核对摘要，不删减既有macvlan配置片段。原容器、Docker服务/配置、网络/卷/netns、nft及IPv4/IPv6路由保持；物理宿主没有执行任何Compose变更。

独立核对准确scope下VM文件/覆盖盘/密钥、owner/QEMU进程及所有本次回环转发均为零残留，报告/原生日志/故障证明与远端SHA相同。651份本轮执行源在实测和复核时相符；日志位置为§53开头证据根，指针`/tmp/anas-gopeed-apply-evidence`。私有QEMU缓存、输入与原始证据保留，不称为已删除全部临时目录，也不称为耐久共享归档。

| 本轮制品/证据 | SHA-256 |
| --- | --- |
| 输入归档 | `e2d2f08af50373cc3debeef7fe46b6655d392deea8cc5dfe160466f867ceaf72` |
| 实际安装runner | `723e052c0451353bca99eebcec012c63329d642d50b501f6b8b349100ccad4e7` |
| 当前anasd | `f66804d00538f1380d3e7685b9ac0abf1daf6fde7427dfb16f0f8d1680ee334c` |
| 当前hostd | `e8760893823e3c3b281881ccabd2b1c570c4d3fd26902dcdb9c0ec1ef35710e9` |
| 原生完整日志 | `a820d6cf6e51bf23dca4fe3da7935e07603d7d375b341fb0e9ca961395d9cffd` |
| 拒绝/原对象/文件观察 | `7667315dc56a3e392d86f2f4ec32ffd40113cb73b8ed97d6158bbcacdeecb7a9` |
| 实际登录官方UI结果 | `c284b948dbbd51715527dc8c8acd1c07191ca3845b9ed3c1b45bfff7aaaf36dc` |

### 53.4 验证限制与下一步

新managed apply/config合同、HTTP计划投影及相关Gopeed/限流/guard/hostaction race通过，Linux vet通过。扩大Mac Runner回归包含三组PostgreSQL/临时目录测试，因`managed temporary storage requires a local Linux filesystem`失败；将本次两个生产调用点用开工原字节overlay对照执行，同样失败，日志分别保留。没有删除测试、跳过断言或把扩大回归写成全绿；该平台阻塞不作为Gopeed新实机成功的替代依据。

本步真正落地的是原CLI/Web配置服务→绑定计划→执行前拒绝隐式中断的生产边界。一个人的策略更新仍不能借此自动重启所有用户；完整成功发布、逐实例影响计算、个人级执行以及新部署共享池准备/恢复仍待接入。§52的历史宿主基线失败不被当前一致覆盖；公共Downloads、正数硬配额等独立需求仍未完成。正式要求正文不改，未发布、部署到既有业务、提交或推送。

### 53.5 收尾门禁与改动审阅

Gopeed当前25个用例的要求/实现摘要已按本次实际测试差异审阅：仅新GPD-T-025建立要求摘要，其他已有要求摘要保持。复用原生产catalog生成器源码在Git外辅助目录生成本Module的README；严格核对本Module摘要和全树结构/追踪，不修改其他主题摘要，也不把局部生成称为全仓通过。

Module生成/check、需求覆盖/状态、计划/文档状态、实际文档站点构建和git diff --check通过；生成前后核对未产生其他Module的输出变化。全仓仍因Samba FS构建上下文缺少internal/actionabi、四份file_access生成文档过期、FILEACCESS-T-031/032实现摘要过期而阻塞，逐项日志保留在final-gates.json及对应文件，不代改签署。

本轮生产变化仅新增通用managed apply计划/停止前置检查与三处生命周期调用；新合同/实机测试及当前guest场景接线、双语生命周期指南/Module说明与生成镜像同步更新。正式Gopeed要求正文保持开工字节不变。独立复核通过，651份执行源仍与native输入相同，当前工作树所有无关改动保持。没有创建新的常驻服务、配置副本或用户网络权限，无镜像发布、现有业务部署、git提交或推送。

## 54. 封存制品的真实候选发布与限流准备（2026-11-12）

用户继续§53。当前代码审查发现真实materializeDeployment调用sealDeployment，将manifest/.env由0600封存为0400；hostd的runtimeScope.read却一律要求0600，因此原手工0600测试制品通过不能证明正式封存输入可用。本轮明确区分可变active状态0600与不可写私有artifact0400，继续核验实际owner、单硬链接、准确命名文件、尺寸、根目录约束和特殊mode位；不chmod部署回可写，也不宽泛允许所有只读模式。

开工HEAD与原工作树保持，证据根`/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bandwidth-publish-20261112-0kvqlxad`，指针`/tmp/anas-gopeed-publish-evidence`。更新现有原生fixture实际封存初始部署，测试专用策略替换仍用准确0400新inode而非原地改封存文件。新增权限正反例及GPD-T-026：原生两用户先完成真实AD/LLNG/官方Gopeed UI下载，显式停止后从固定fixture Module bundle通过真实config import/lock/Plan/materialize/seal/Apply发布，独立管理员队列准备新active策略，再通过原服务API按需唤醒；随后真实CLI config set --defer降低全局带宽再发布第二个新deployment。候选必须由生产materializer生成，不允许覆写旧manifest或手工生成成功状态。

固定bundle只适配原实验的私有网络、现有服务凭据和测试源，并使用明确的fixture renderer，不是正式Gopeed Module Hook/完整发布镜像包的替代。两代都核验sealed mode、旧部署拒绝、应用后引擎仍created、准备前旧池拒绝新额度、原task和文件对象保持及新增真实HTTP下载。第二代额度变化须保持文件Provider原运行代次；初次从原手工fixture迁入真实物化bundle的Provider变更单列，不能伪称初次转换也不重建。仍未接通个人级选择性更新和管理员Web全流程，不将这部分子集上升为所有发布验收。

prepare动作自取原生命周期锁且只能读取active部署，故不会作为已持锁apply的嵌套调用，也不让系统/普通用户身份获得管理员准备权限。当前采用已有显式apply返回后再独立原管理员prepare；中间payload不自动运行。正式自动编排或失败恢复的其他要求仍保留，不增加常驻服务/配置副本或放宽权限。

nans预检60.23秒十项宿主基线相同，无其他QEMU，可用内存13425176KiB；仅新2048MiB VM和512MiB宿主保留。原QEMU私有工具、基础镜像SHA、现有业务容器与服务不动。当前9个ANAS程序和测试二进制离线重编译，固定Gopeed引擎不变，739份执行源已记录。以下结果尚待当前真实运行与独立回收核验，未提前标为通过。

### 54.1 首轮实测及夹具源文件修正

r1在新scope `/home/nan/anas-fa-native-20261112.r1SPaSxn`执行。封存/可变模式22组正反例和6组对象/owner反例通过，真实AD/LLNG/官方UI两人下载通过；候选准备在loadRegistryDir拒绝缺失的源compose.json，尚未进入正式物化，完整用例失败190.22秒。根因是新fixture bundle仅把Compose保存进seed而未放在manifest声明的源文件位置；补齐源文件，不改变产品验证或时限。更新仅fixture后重新编译runner，新r2另建虚拟机。

r1正常关机、QEMU0，cleanup_passed=true，十项宿主基线全部一致；独立只读复核确认准确VM文件、进程、监听均无残留。功能失败与收尾成功分别保留，不以局部权限测试或UI通过抵消发布失败。Mac相关Gopeed/hostaction/runtimelimits/runtimeguard race及Managed合同回归通过；Linux实际新权限测试在客户机运行，不把Mac未编译的_linux用例称为已执行。

### 54.2 真实部署ID的独立反例与修复

继续审查发现Core的newDeploymentID生成`YYYYMMDDTHHMMSSZ-xxxxxxxx`，而hostd的RuntimeLimits参数、结果及artifact引用错误地复用仅小写的managed-instance规则。此前手工dep-admission掩盖了这个不匹配。新增`TestRuntimeLimitsAcceptsGeneratedDeploymentIdentity`在原逻辑准确失败，日志`generated-id-original-counterexample.log`保留；修复使用与file_access部署上下文一致的有界单路径片段规则，允许时间戳T/Z，不接受路径分隔、点目录、空白、控制字符、Unicode或超128字符。Module/实例仍按原小写身份规则，不能把部署格式扩散到其他selector。修复后的参数/wire/结果正控和恶意ID反例通过race。

r2已通过原真实身份/封存输入链路并进入materializer，但fixture Hook未在config.consumes显式声明ANAS_DEPLOYMENT_ID，render_env按作用域丢弃该值并拒绝。只补fixture的明确consumes声明，不放宽Core作用域。r2完整用例失败192.75秒，正常关机/QEMU0、十项宿主基线全部一致，独立VM/进程/监听零残留。r3使用重新编译的runner/hostaction.test/anasd/hostd，snapshot加入新ID测试；失败检查点只报告固定false以便立即终止观察，不增加产品时间预算或容错成功路径。

### 54.3 第三轮发布准备失败与第四轮浏览器前置失败

r3使用新ID修复后，22组mode及6组文件对象反例、生成时间戳ID与非法ID反例都通过，官方UI两人下载通过。真实candidate已完成物化和封存，激活时新文件Provider刚启动便被调用，file_access操作失败；其候选停止补偿成功，旧fixture恢复失败，整体77.77秒失败。日志保留完整容器启停顺序，未将补偿尝试标为恢复成功。为测试bundle补充显式Provider after_start实际Winbind就绪检查，沿用原65秒期限；这不是改变生产文件层权限或重试策略。另静态核对新观察器的Unix socket全路径129字节，改用已打开准确IPC目录的/proc/self/fd路径，与既有探针一致，不改变实际挂载对象。

r4只重编译fixture runner，hostd生产制品与r3相同。该轮在官方UI标题/载入前置阶段失败，浏览器返回`official-ui: assertion failed`、尚无任务或API失败记录；新候选发布代码尚未执行。日志含anasd一次context deadline exceeded，但不能据此确定全部UI失败根因。未延长浏览器/生产期限或删除断言，r5以完全相同源码、二进制和输入在新客户机重试；保留r4失败，不以重试覆盖。

r3和r4均正常关机/QEMU0、cleanup_passed=true，十项宿主基线严格一致，逐轮另作准确scope的文件/进程/监听独立核查均无残留。所有业务容器、Docker服务/配置和物理宿主网络不变；不把局部权限/身份检查成功称为候选发布已通过。

### 54.4 Provider重建时缺失归属登记的夹具问题

相同制品r5的官方UI前置成功，未复现r4页面失败；但实际发布仍在Provider文件操作失败，说明r3只补Winbind就绪不足以解决问题。进一步比对发现原IAM fixture的member只绑定userdata，未持久化`/var/lib/samba/anas-file-access`；容器重建会丢失homes.json，旧Home仍在而Provider按原有安全规则拒绝重新认领。真实Samba FS Module已持久化整个`/var/lib/samba`，本问题是新增发布夹具此前不曾重建Provider暴露的缺口，不修改生产adoption/权限规则。

仅对--apply-publish新场景，在最初创建Provider前将本次root-owned provider-state设为0700并绑定为私有归属登记目录；新候选及旧部署恢复都沿用准确同一目录。新增观察核对homes.json在发布前已存在且root-owned/0600，并在末尾核验记录及原用户文件保持，不能在失败后从用户名补造claim来取得通过。r5失败70.89秒，正常关机/QEMU0和十项宿主基线一致，独立文件/进程/监听零残留；r6使用重新编译的fixture runner，生产hostd与r3—r5保持相同。

### 54.5 运行时只读检查改写资源属主的实际缺陷

r6保留Provider私有Home目录登记后，真实文件Provider调用已成功；发布进一步失败于读取原`.anas/state/resources/gopeed.downloads.yml`的permission denied，68.25秒完整失败，候选停止成功而原fixture恢复失败。原记录由UID1000部署生命周期建立，但root anasd在每次verifyFileAccessInstance中调用会持久写入的inspectFileAccessResource，原子替换产生root-owned0600新inode，使随后UID1000真实apply无法读取。该生产问题与Home claim不同，不能通过chown测试文件或放宽0600来解决。

新增`TestFileRuntimeVerificationDoesNotRewriteLifecycleRecord`在原生产代码准确复现“只读核验替换原记录inode”，日志`readonly-verification-original-counterexample.log`。修复区分管理准备的持久观察和运行时只读观察：原ensure/inspect准备仍保存metadata；服务verify使用只读Provider查询，仍严格核对Spec/Context、批准root下的source和当前身份/组/目录对象，失败不持久任何新观察。新测试覆盖重复正常核验原inode/字节/mode保持，以及越界source、变更UID/组/inode/部署等拒绝时同样不改旧记录。

新原生r7从第一轮UI登录下载之后核验两份资源记录仍由UID1000持有0600；每次真正发布后、管理员prepare和root服务start/inspect/stop前后比较原inode/内容/owner。管理员发布可以记录新代观察，但服务读取不得抢占其文件。只改真实读写职责，不增加新服务、授权、ACL或用户可写接口。r6十项宿主基线一致、正常关机/QEMU0且独立文件/进程/监听零残留；r7另建VM并重编译runner和anasd。

### 54.6 首次真实激活后的封存断言修正

只读核验修复的原版反例已准确失败，修复后相关文件观察/越界/身份/元数据保持race通过。r7使用新runner/anasd，真实Config/Plan/materialize/seal/Apply已经成功返回新部署并创建停止引擎，不再出现资源记录permission denied；后置测试错误地要求公开runtime-limits.json也必须0400，完整用例因此71.98秒失败。生产sealDeployment明确保留原读权限，仅清除写位：私有manifest/.env为0400，普通渲染策略通常0644→0444。修正夹具以严格0400核验私有输入，对公开策略要求regular、owner-readable且无任何write/execute位，未改产品mode或放宽hostd私有文件检查。

r7正常关机/QEMU0、十项宿主前后相同、独立VM文件/进程/监听零残留；原失败保留，首次apply已返回不是两代发布/重新准入整体通过。r8只重编译上述夹具断言，以相同生产代码在新VM继续。

### 54.7 两代真实发布与重新准入最终通过

r8在全新nans scope `/home/nan/anas-fa-native-20261112.ggglIurK`成功完成`TestGopeedInstalledApplyPublish`，**97.30秒PASS**。原生客户机11/11、初始真实AD/LLNG/官方Gopeed UI浏览器8/8通过；同次执行还有22组私有/可变mode正反例、6组对象/owner反例，以及准确Core生成ID/非法ID/wire和结果检查。当前741份执行源码与实测输入逐项一致。

| 阶段 | 实际结果 |
| --- | --- |
| 初次真实发布 | 原实例显式停止，真实config import/lock/Plan/Apply物化、封存并激活`20261112T052238Z-8ced9e50`，不是手工改旧manifest或active标志 |
| 限流准备与唤醒 | Apply返回后释放原生命周期锁，原UID1000管理员队列执行准确当前prepare；两引擎先保持created/PID0，准备完成后才经原服务API按需启动 |
| 额度变更第二次发布 | 实际CLI config set --defer将共享下/上行改为1048576/524288 B/s，再真实Plan/Apply激活`20261112T052255Z-f181a5e8`；旧部署API拒绝，旧内核池下新引擎start拒绝且代次保持，prepare后才能Ready |
| 原任务与新下载 | 两代都读回原官方UI任务ID/done及151552字节进度；每代每人另做一份真实HTTP下载，共四份新正文与预期逐字相同 |
| 用户与Provider状态 | 两份原文件及四份新增文件共6份对象的inode、实际UID/GID、0600及内容保持；root-owned0600原Home登记文件的inode/内容保持；第二代rate-only发布Provider运行代次不变 |
| 只读核验 | 原UI之后资源记录仍UID1000/0600，两次发布后root服务inspect/start/stop不改该代记录的inode、内容或属主；行政发布的记录更新与服务只读职责分别核验 |

首次从手工fixture迁入真实bundle时Provider发生明确计划中的重建，第二代才验证Provider保持；全局额度涉及两引擎且事先都由用户明确停止，不宣称本轮完成个人策略选择性无扰更新。真实发布使用固定测试renderer及当前实际管理代码，不等于正式Gopeed发行Module、Web管理员配置提交或完整发布镜像构建验收。新额度的实际测试为功能性HTTP正文，不冒充§49那样的稳态BT/上传饱和窗口。

### 54.8 独立核验、宿主保护与证据

成功r8准入MemAvailable=13319200KiB，2048MiB客户机加512MiB宿主保留；正常关机、QEMU0、无forced quit或cleanup_errors，probe_passed/cleanup_passed均为true。十项nans宿主前后基线严格相同。`verify-publication.py r8`独立核对原始before/after、浏览器脚本SHA、两代部署/六文件/两个归属记录见证及远端报告SHA，功能和整体均为true，准确VM盘/密钥、owner/QEMU进程和三条监听全部为零残留。

本轮r1—r8每次均是新客户机，8轮宿主十项基线全相同、正常关机且逐轮独立零残留核验完成；前7轮功能失败原样保留，不把其中局部成功拼接成r8结论。私有QEMU/基础镜像、输入和原始报告保留供复核，不称整个实验目录已删除。无物理宿主既有Docker业务、服务/配置、安全规则或路径改动；ln/finance本轮未做新测试，未发布镜像、提交或推送。

| r8制品/证据 | SHA-256 |
| --- | --- |
| 输入归档 | `093dd7ff78ba355b75beb2fb38dba2d92f3aa8903fbfc6a09cf03218a6affbe3` |
| 当前runner | `14a5345986361778b253805f2a17bec59c8d3b839c121fb0eb2803fc6888414b` |
| 当前anasd | `c30bf66be7001d491681adf20efafa19291220f9e0cb3b296246995ecada0e4c` |
| 当前hostd | `59e2e5ba399e7b5aa1d255faf68b89c00406338656c56a08f270553cba6c2fee` |
| 固定Gopeed | `c1818c145eb7d28bec256b86e981e52a04e699d9e6f7c24e3cb70f884d36dff5` |
| 原生完整日志 | `9389558cdd861516f0b0ea4d32b04dc5076600f4d07db2e7422ccf326e42c7f3` |
| 两代发布与保留观察 | `1f95cbb3d4823dba41ff9b692a670048496de3d53db7c1fe9159471830832066` |
| 初始官方UI浏览器 | `f62217d5177aae0cbdaee8fe8b383123f742256116b91975905f6d0b0e159466` |

本机证据根/指针见§54，原始证据未上传共享耐久档案。当前修复仅三项生产缺陷：hostd区分封存/可变mode、部署ID不复用实例语法、root运行核验不改写部署者资源记录。Provider持久Home登记、after_start就绪及公开策略封存模式修正均是测试bundle接线，不改变生产目录认领、ACL或限流额度/期限。后续仍须正式Gopeed Hook/Module包的成功发布、逐实例影响/选择性应用、管理员Web整条链路、硬配额、共享Downloads及完整备份恢复；正式GPD0/54和FILEACCESS0/30保持。

### 54.9 收尾门禁与准确变更范围

本轮生产改动限定为四个文件：hostaction/runtime_limits.go、runtime_limits_linux.go，以及runner/file_access.go、file_access_runtime.go，分别修复三项已确认发布阻塞。没有新守护进程、Root写入接口或兼容旧布局分支。当前Gopeed/hostaction/runtimelimits/runtimeguard相关race、增加部署ID修复后的hostaction/jobexecutor/runtime包race，以及最后FileAccess/只读核验/Managed系列race和Linux vet通过。原ID和原核验inode替换的准确失败日志保存；native封存/身份反例在最终同一VM再次执行，不能用Mac不运行_linux代码冒充。

只审阅更新受影响的Gopeed实现摘要、新GPD-T-026及因原生sealed fixture修正受影响的FILEACCESS-T-020摘要，正式需求矩阵字节不变。Git外复制的生产catalog生成器逐字SHA相同，Gopeed严格摘要及全树引用结构通过后生成本Module目录；共享用例020严格摘要复核后，仅复制该生成器输出的准确020段落，其他031/032及原032索引过期内容不代改签署。初次预览器未初始化要求矩阵的错误记录保留，修正预览后输出与020唯一hash差异逐字核对；它不是产品测试或全仓catalog通过。

Module生成/check、需求覆盖/状态、计划/文档状态、站点构建和git diff --check通过。全仓仍有既有Samba FS Dockerfile缺internal/actionabi传递构建输入、file_access四份生成参考/技术文档过期，以及FILEACCESS-T-031/032实现摘要过期三类阻塞，未在本轮代改；准确退出码见final-gates.json。测试与源码阶段结果不能取消全仓失败，整个Module仍未发布验收。

最终独立复核741份执行源码与r8一致，无源码在通过后变化；仅结果/边界说明及其生成镜像继续收尾。8轮VM及准确测试资源均已回收，私有工具/输入/报告保留，既有业务无部署或重启。后续将固定测试renderer替换为正式Gopeed Module输入、补齐个人级影响计划与选择性应用及管理员Web链路；不把当前全局额度的显式全停流程宣传成个人无扰更新。无git提交/推送、镜像发布或现有服务升级。

## 55. 正式Gopeed Module与Hook的实际发布接入（2026-11-12）

用户继续§54。新增GPD-T-027替换Gopeed测试renderer：从当前正式modules/gopeed原样复制Module、源码/资源及当前编译的Hook，真实Config/Plan/materialize/seal/Apply不改Hook输出。仍以真实测试域Samba Provider和现有Core/hostd准备目录/执行准入；外部IAM/代理的Module声明是明确的builtin测试依赖，正式入口的OIDC发现仅提供启动期元数据、不签发token。初始AD/LLNG/官方UI登录独立保留，不将启动期依赖替身称为正式新域名登录/完整IAM安装验收。运行镜像使用当前静态程序离线组装并匹配scratch执行元数据，不宣称重跑上游Flutter/Dockerfile镜像构建。

开工证据根/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bandwidth-formal-20261112-jsho3ln2，HEAD与原工作树全部保持；nans只读连接/内存/磁盘检查正常，另取60秒十项宿主基线。仅使用新2048MiB客户机及512MiB宿主保留，guest内新建独立proxy网络和受控下载源，不修改物理宿主Docker、账号/网络或已有业务。独立准备动作仍在Apply释放原生命周期锁后由管理员队列执行，不新增用户特权或守护服务。

正式manifest漏声明ANAS_DEPLOYMENT_ID，Core正常收窄参数会丢失Hook必需值。新增读取真实module.yml并运行Core.scopedEnv的反例，在原版准确失败，日志formal-consumes-original.log；生产修改仅补充该准确consumes项，不开放runner参数通配。修复后同一反例通过。该问题此前因手写Hook request直接带入ID未被发现。

本轮目标为两代正式Gopeed Hook生成的容器/用途/策略及控制面实际启动、新旧部署/内核池拒绝、原任务/文件和凭据保留。初始fixture拥有的身份Secret Store作为明确固定测试输入，不为已丢失生产绑定创建兼容/认领路径。个人级选择性apply和正式管理员Web仍独立待完成，不提前报告整个Module验收成功。

### 55.1 首轮配置输入格式失败

r1在新nans scope `/home/nan/anas-fa-native-20261112.Dr1j7fAV` 的初始真实AD/LLNG/官方UI8项通过，但新配置导入拒绝内存字段科学计数法，完整68.08秒失败。原因是测试将有类型的int64策略先解码成map[string]any的float64，再由YAML写成指数，违反原whole-number schema。修正测试按RawMessage保持准确int64/字符串/结构化JSON，没有修改生产schema、扩大数字类型或期限。

r1正常关机/QEMU0、十项宿主基线一致、cleanup=true，独立文件/进程/端口零残留已确认，功能失败保留。r2重新编译当前制品在新客户机执行；正式manifest补consumes以外无其他生产修改。准入和每个阶段结果必须独立收尾，不把初始UI成功代替正式Hook发布。

### 55.2 配置层级、真实发布进展和受控源修正

r2初始UI通过，正式配置导入因fixture误用已不接受的顶层iam而拒绝（62.85秒）；按当前config.File改为identity.iam，仅修正测试输入。r2正常关机、十项宿主基线一致、独立零残留。正式schema不增加旧别名。

r3已经实际完成第一代正式Module/Hook的物化、封存、激活，二进制及module.yml原字节比对、真实gateway健康、管理员准备、原任务读取通过；在新任务完成的原25秒期限失败，完整98.36秒未通过。查看生产IsolationPrefixes/runningNetwork后确认fixture选用了宿主私网172.30.250.1下载源，该地址既属于明确阻断的私网又是宿主地址，不能为测试删除隔离规则。新测试改为同一隔离客户机内独立source容器11.254.92.2及自己的bridge，不把其地址加到物理宿主；仅客户机中启用并在收尾恢复必要的IPv4转发，完整产品隔离规则保持。控制面TLS/发现仍留在内部管理网络，下载正文不走管理relay。

r3正常关机、十项物理宿主基线一致、独立无VM文件/进程/端口。r4为新的受控公网形状源复验。审阅发现新--formal-hook分支未执行旧汇总要求的两个sealed reader子测试；已补齐新分支的同一原生执行入口，保留汇总判据，不将未执行记为通过。该入口修正不属于r4已冻结输入，最终必须由另一个匹配当前输入的新轮次验证。

### 55.3 正式Hook两代发布与独立检查通过

r4已完成两代正式发布功能（92.99秒），但原汇总中的sealed_reader_positive/negative未被新fixture分支调度，总体probe=false；保留该失败而不删除检查。r5补齐该入口后，在新scope `/home/nan/anas-fa-native-20261112.Prr8Ip7W` 以当前输入重新完整执行，`TestGopeedInstalledFormalHookPublish` **95.72秒PASS**。客户机13/13、初始真实AD/LLNG/官方UI浏览器8/8和独立核验均通过，不拼接各轮局部成功。

| 范围 | 当前原生证明 |
| --- | --- |
| 实际Module/Hook | 两个封存目录中的module.yml与当前真实声明逐字一致，.hook.bin与当前编译Hook逐字一致，SHA `d33cb8e05079d3160ff5902d0e9071c6f7cf0c95f060f926f2b283951067c65a`；未替换Gopeed Hook响应或最终Compose |
| 第一代发布 | 真实Config import/lock/Plan/materialize/seal/Apply产生`20261112T080050Z-958c675a`，正式控制面启动且健康，payload仍待独立管理员准入 |
| 第二代发布 | 真实CLI config set --defer修改全局额度，再产生`20261112T080107Z-e258dddd`；旧部署请求和新策略下的旧内核池拒绝启动 |
| 管理员准备 | Apply结束释放生命周期锁后，由原队列/hostd准备共享池，准确原user状态重新启动并Ready，不给应用Docker或hostd socket |
| 数据与身份 | 两代均读取原UI任务，随后各用户新建实际HTTP下载；六份原/新文件inode、真实UID/GID、0600及完整内容保持 |
| Provider/资源记录 | 第二代共享额度更新不重启独立文件Provider；root私有Home归属记录不重建，运行核验不改写非root部署者资源记录 |

运行前MemAvailable=13310960KiB，仍用2048MiB guest/512MiB宿主保留。r5正常关机、QEMU0、无forced quit/cleanup_errors，probe与cleanup均true；十项nans物理宿主基线全部一致。五轮每轮严格基线均一致，并各自独立确认无VM文件/覆盖盘/密钥、owner/QEMU进程或转发端口残留。测试网络和IPv4转发只存在于新客户机，未写物理宿主；旧失败、报告、原始输入和私有工具缓存保留，不称为已清空证据目录。

`r5-independent-verification.json`逐项核对原始before/after、客户机/浏览器判据、两代不同ID与正式Hook证明；远端报告和本机SHA一致，744份执行源摘要无差异。当前生产修改仅module.yml增加准确ANAS_DEPLOYMENT_ID消费声明，无Core/hostd或权限代码变化。试验中的整数、identity.iam与下载源是明确的fixture修正，没有扩大schema、期限或引擎网络许可。

| r5执行制品/证据 | SHA-256 |
| --- | --- |
| 输入归档 | `341ceca2763038ee05212db7098f4f43aa7724e520c89bbcd2b5355c42f1788c` |
| Runner | `256c0deb8ddd1faa71becf0845095b5b2e7b585be910f85e11cbc8dda60510b5` |
| Gopeed Hook | `d33cb8e05079d3160ff5902d0e9071c6f7cf0c95f060f926f2b283951067c65a` |
| 实际Module声明 | `471bd60155260a2315bb04dadd3ec4dc7640a6cbcfced3f767f04250e54fc321` |
| 当前anasd | `c30bf66be7001d491681adf20efafa19291220f9e0cb3b296246995ecada0e4c` |
| hostd | `59e2e5ba399e7b5aa1d255faf68b89c00406338656c56a08f270553cba6c2fee` |
| 原生完整日志 | `133dfe7e2a93bf54e85ec2c60c1aa525cdc9a5404ca55d8c387d86bdad8217df` |
| 两代发布与文件证明 | `fb530c305cda8f4eabbcc7a09ba1a3eb1f56533bcefecf02455a28f1ec4ac642` |
| 初始真实UI浏览器结果 | `33ab0c9b5bf685413be3a9c730eb7ec539f5a20dd40b15ebb7dc407d547613b6` |

### 55.4 当前验收边界

GPD-T-027关闭的是§54尚未使用真实Gopeed声明/Hook的物化与发布缺口。真实Module注册、渲染、runtime_restore、最终控制面和引擎已使用当前代码；但IAM/edge的Module依赖元数据及新管理网的OIDC发现是明确测试替身，不签发token。初始UI的AD/LLNG登录发生在原fixture入口，不视为新正式域名的登录、CAEP/登出组合通过。scratch运行镜像由固定官方UI引擎和当前程序离线组装并匹配入口元数据，没有重建完整Dockerfile/上游Flutter流水线。新下载为实际HTTP正文，不额外主张本轮完成新正式组合的BT或饱和稳态限速。

该轮修改的是共享额度，两名受影响用户均明确先停止；个人策略只更新对应实例的生产影响计算/执行仍须下一步实现，不把全体停止包装为个人选择性更新。公共Downloads、正数硬配额及完整备份恢复继续保留，正式GPD0/54与FILEACCESS0/30不批量改完成。证据指针`/tmp/anas-gopeed-formal-evidence`，仅本机/实验机临时原始档案，不称为共享耐久归档。没有发布镜像、部署到既有业务、提交或推送。

### 55.5 收尾门禁与改动审阅

全部Gopeed包race、正式Module作用域反例及managed apply/只读文件核验的定向race、当前Linux vet、guest脚本语法通过。实际重新编译10个ANAS/Hook程序，固定Gopeed引擎和上游UI没有变更。执行后及文档生成后逐一核对744份执行源，均与r5输入摘要相同，正式Gopeed/统一文件需求正文保持开工字节。

GPD-T-027新增测试追踪，已有需求摘要未改；受共享fixture变化影响的Gopeed实现摘要逐项审阅，只使用逐字相同的生产catalog生成器在Git外调用器中校验Gopeed严格摘要/全树结构并生成本Module README。当前27条追踪通过不代表27项e2e全跑或全部产品要求完成。

Module生成/check、需求覆盖/状态、计划/文档状态、文档站点实际构建及git diff --check通过。全仓仍保留原Samba FS Dockerfile缺internal/actionabi构建输入、四份file_access生成文档过期、FILEACCESS-T-031/T-032实现摘要过期三个阻塞，没有代改或签署。逐项返回码见final-gates.json，相关回归见regressions.json和formal-final日志，不能把局部通过称为全仓全绿。

生产变化仅正式Module的config.consumes增加ANAS_DEPLOYMENT_ID；新增两个测试文件和已有publication/admission/guest入口的受限分支、测试目录以及中英文Module说明同步。所有历史失败/外部依赖替身与完整发行边界保持。nans物理既有容器/网络/服务不变，ln/finance未执行新测试；无镜像发布、既有业务部署、git提交或推送。下一步为已确认GPD-R-032逐实例影响范围及受管更新，不以本轮全局策略下显式全停替代个人选择性应用。

## 56. 逐实例更新续测与失败闭环（2026-11-12）

用户要求继续测试直至完成，不以新增测试文件、局部单元通过或此前全局额度发布通过代替逐实例真实验收。本轮接续工作树中已经存在但尚未记录验收的选择性更新候选（GPD-R-025/029/030/032/035/048/054），先保存全部相关开工字节并核对既有失败，不覆盖其他主题的工作树变化，也不自动提交/发布。正式需求不变，所有未执行或失败仍保留。

开工证据`/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bandwidth-selective-20261112-bw2_lyfv`，指针`/tmp/anas-gopeed-selective-completion-evidence`。既有选择性实现及失败分别在`/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bandwidth-selective-20261112-s7o9o3iz`及`/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bandwidth-selective-finish-20261112-qav1vtx9`，原始记录不更改。后一r1在初次正式发布的文件授权复核处失败，尚未到选择性变更，宿主十项一致/正常回收；本轮先独立复核准确scope的VM/进程/监听零残留。开工时没有运行测试。

### 56.1 已有候选的受限设计与当前测试目标

当前候选沿用原配置服务、封存manifest、受管容器/文件准备及hostd，不新增服务或用户数据库。Hook对每个实例的有效策略/绑定生成摘要；Core独立比较实际服务定义、引用env、网络/静态资产、文件意图、共享上限和Provider版本，仅对相同实例集合且确实未变化的实例保留原对象。Core写入的新封存v6记录准确原artifact/receipt来源，不能由Module输入伪造；共享额度/Provider/身份/镜像等变化不自动当成一人变更。

改变的实例仍须明确停止后才能apply；未改变的实例保持原运行、挂载、凭据、配置和root receipt。普通服务只请求准确新active代次；hostd用本人及共享约束的摘要核对原运行围栏，管理员只更新已停止者的HTB子类，不删除根队列或改写旁观者的类/过滤器。共享变化仍要求全停并按原共享池准备。无变化apply必须保留两个引擎及其控制依据，不把当前active代次变化当成自动重启理由。

当前实测在前置的正式Hook两代发布后，保持Bob下载128MiB受控HTTP文件，仅修改Alice内存和上传/下载额度。Alice尚运行时apply必须拒绝；显式停Alice后成功发布，旧个人内核规则仍阻止她启动，准确管理员子类更新后才重新放行。整个过程从Bob原Unix API持续观察同一task和单调增加的实际进度，核对原ID/PID/启动时间/重启次数及receipt的inode/owner/0600/字节；再执行no-op apply与完整正文校验。测试仍使用明确IAM/edge依赖元数据和启动发现替身，不把它改称正式新域名登录/全发行镜像验收。

### 56.2 首批复核与修正

旧回归`TestManagedAdministrativeStartupCreatesStoppedInstancesAndStartsOnlyController`失败，原因是候选把普通无保留实例的创建也改成逐服务命令。恢复无origin/无保留时原有的一次批量create，随后只up控制面；选择性路径继续排除旁观者且不使用remove-orphans。新增单保留/全部保留反例检查命令范围，不删除旧断言。

旧完整失败把Provider查询错误和成功查询后的身份差异合并成同一诊断。现在只输出固定的observation/request/identity/mapping/directory/metadata类别，绝不打印原始错误cause、身份值或Provider私密输出；新增各类别和敏感值不泄漏反例。该诊断不重试、不放宽比较、不修正属主或ACL，真实根因须由当前轮次观察确认。

nans预检60.10秒十项物理宿主基线全部一致，无其他QEMU，MemAvailable 13757176→13781604KiB；继续使用新2048MiB客户机加512MiB宿主保留。初步Module/模型、hostaction/runtimelimits/runtimeguard/jobexecutor及新增启动/诊断race通过，完整runner回归和当前客户机结果在后续小节收尾。所有tc、Docker、AD/文件写入只在该新VM，现有物理宿主容器/网络/服务不动。

### 56.3 当前两轮失败的独立观察与根因

本轮r1 scope `/home/nan/anas-fa-native-20261112.FI2xzodJ`没有复现此前初次文件授权复核失败；两次正式发布及Alice个人策略第6检查点均成功，但第7检查点真实管理员准备在`network-selective-classes`拒绝，109.43秒完整失败。当前新增诊断未放宽文件授权，不能把未复现问题说成已定位修好。r1正常关机、QEMU0、十项宿主一致并独立零残留。

只增加准确保留者的只读网络证据后，r2 `/home/nan/anas-fa-native-20261112.BiOvb0lv`再次在相同阶段失败109.12秒。`selective-network.json`及独立`r2-network-comparison.log`确认：原Bob严格网络核验为true；Alice/控制面重建后，用原额度核验却为false。Bob的ingress/egress过滤器完全未改，唯一期望变化为删除两个、加入一个`fe80::/128`宿主接口地址，而原规则已包含整个`fe80::/10`的drop。不是Bob隔离被破坏，也不是带宽额度不足；是对已覆盖地址重复生成规则导致保留实例的严格规则序号漂移。前一候选中的class-only内核测试没有真实活跃veth，未覆盖此原因。

### 56.4 等价隔离规则修正与首个完整通过轮次

新增`TestIsolationPrefixesIgnoreOnlyAlreadyDeniedHostAddresses`在原生产实现准确失败，`isolation-original-counterexample.log`保留。修复IsolationPrefixes只省略已被固定拒绝前缀完整覆盖的单地址规则，允许已有私网/链路本地接口替换而不重排保留者规则；所有原拒绝前缀原样保留。未覆盖的公网宿主地址仍必须产生准确规则，变化仍拒绝旧观察；畸形地址/zone/路径和现有输出边界仍拒绝。未加入例外允许或删除真实安全规则。

扩展原生子类测试：先在新netns创建实际veth并安装Bob双向过滤器，再模拟私网地址替换，只更新Alice的子类，核对Bob过滤器与未选类原样保持。共享上限改变、另一子类偏离、新公网宿主地址及直通队列四个反例均须在写入前拒绝。单元修复/race及真实Linux该测试通过。

r3 scope `/home/nan/anas-fa-native-20261112.XuUgzSWv`完整功能**230.85秒PASS**：正式Module/Hook两代发布后，Alice未显式停机时拒绝更新；仅停Alice后选择性发布，旧子类拒绝启动，原管理员队列只更新她的类并重新放行，无变化apply保留两人。Bob原128MiB任务在76个检查样本中无失败/暂停/进度回退，更新前1139728字节、更新后24139396字节且仍未完成，最终134217728字节逐字验证；原容器、root receipt/config保持。两代原6份小文件、Home登记及Provider保留断言也再次通过。

r3功能与十项宿主/独立零残留均通过，但宽范围源码一致性指出本轮并行补齐的`modules/samba_fs/fileaccess/release_build_test.go`与其开工快照不同。该文件不在其runner测试包中，仍保留该验证器`passed=false`，不删掉差异或改旧快照。最终r4用收尾后的最新完整源码重新编译，并增加已有真实TCP/UDP隔离实验到同一新客户机，最终整体以新结果为准。

### 56.5 统一共享权限的当前实机回归

找回公共共享原r4成功记录，确认其相关来源中原Go/脚本除本轮构建来源测试外未变化；历史r1—r3失败保留。随后重新编译当前Samba Provider及测试，在新的nans客户机 `/home/nan/anas-fa-native-20261112.96mLS2kr`复验，而不是拿ln历史记录代表当前主机。

共享内核四组合、权限变更拒绝反例、真实Samba四组合和5名测试人员的实际UID/组与通用挂载Consumer全部通过，真实SMB父测试97.40秒PASS。`shared-current/independent-verification.json`核对6/6检查、10/10原始宿主基线、101项执行源、远端/本地报告SHA，以及VM盘/密钥/进程/监听零残留。该结果涵盖all_rw/all_read_group_write与guest Yes/No；No不是允许访客写，应用RO挂载不能提升到RW，已有权限异常拒绝而不递归修复。

这是公共用途Provider、SMB与通用Consumer的实测，不启用尚未验证创建mode和下载流程的Gopeed公共目标，不宣称完整FS发行镜像或撤权/备份完成。证据在本轮根的`shared-current`，其输入与原始日志保留；现有nans业务未修改。

### 56.6 构建输入与后续门禁

本轮不再把与统一文件接入直接相关的构建缺口重复留在“无关阻塞”：原check-shared-build准确失败于Samba FS缺少internal/actionabi传递依赖。补齐Dockerfile的准确COPY以及.github/images.json共享输入和.github/modules.json修订依赖声明，源测试固定三项共享包，当前静态构建上下文门禁通过。没有新增依赖库、浮动版本、系统包安装或实际发行镜像发布；静态门禁不等于完整Dockerfile已执行。

最终将对已核对的用例实现摘要和源文档生成镜像统一收尾，仍保持正式需求矩阵字节不变。失败/成功、当前源码与历史源码、当前共享测试与Gopeed应用公共目标分别记录，不做整体验收合并推断。

### 56.7 最新完整选择性测试与保护最终通过

r4在全新scope `/home/nan/anas-fa-native-20261112.aWIdrKfP`用收尾后的当前11份ANAS/测试/Hook程序及固定Gopeed执行，**TestGopeedInstalledSelectiveApply 230.19秒PASS**。独立核验`r4-independent-verification.json`明确functional/passed均true，客户机16/16、初始真实AD/LLNG/官方Gopeed浏览器8/8通过，753份执行源码无差异。同一客户机还实际执行TCP/UDP私网与宿主端点隔离（2.40秒PASS），以及已增加真实veth的选择性子类正反例，不用纯命令字符串测试代替内核证明。

| 当前完整步骤 | 独立观察 |
| --- | --- |
| 原正式发布回归 | 当前真实Gopeed Module/Hook从Config/Plan/materialize/seal/Apply完成两代发布，独立管理员准备后按需启动，原任务及6份原/新小文件保持 |
| 修改本人仍运行 | Alice的memory/download/upload策略改为192MiB/128KiB每秒/64KiB每秒，未明确停止本人时真实apply拒绝，Bob原运行对象不被停止 |
| 选择性成功发布 | 只停止Alice后发布，Bob原container ID/PID/StartedAt/RestartCount及原Unix API task不变；Alice新的受管容器依旧先created/PID0 |
| 限流重新准入 | 旧子类规则下Alice启动拒绝；原管理员队列/hostd只更新停止者的HTB子类，未重建共享根或更改Bob过滤器，之后Alice可启动并完成新下载 |
| 正在传输的旁观者 | Bob原128MiB任务共75个采样均无暂停/失败/进度回退；更新前1455328字节，更新后23932148字节仍未完成，最终134217728字节全部逐字校验 |
| 无变化apply | 再次实际Plan/Apply没有重启两引擎，原控制依据和Bob对象保持；不是通过新task或重新下载冒充连续任务 |
| 文件与身份 | Bob原root receipt/config的inode、owner、0600和字节不变；当前Samba身份/组/目录仍核验，Home归属记录及原文件不重建 |

这些事实只覆盖同一登记集合内的个人策略与no-op更新；共享策略、Provider/身份、镜像/Hook、网络或文件意图变化仍受原保守停机/拒绝边界。新个人规则有实际内核回读、准入及正文下载证明；本次不是另一次稳态BT上传饱和测试。外部IAM/edge依赖元数据和新origin发现仍为明确替身，初始真实浏览器登录不能当作新正式域名完整身份链路验收；离线组装镜像不等于完整发行Dockerfile已构建。

### 56.8 最新全停池故障恢复回归

选择性修正后，使用r4完全相同的执行程序/源码另建新客户机`/home/nan/anas-fa-native-20261112.ePZynHEd`，重跑原GPD-T-023。**TestGopeedInstalledLimitsRecovery 82.89秒PASS**，客户机11/11、浏览器8/8，753份来源匹配。五类规则/归属故障全部拒绝两名用户启动，准确原管理员恢复成功；过期generation与limits摘要拒绝，有活动写入者时整池重建仍拒绝，原task及文件保持。选择性子类路径没有取消旧全停池的故障保护。

证据根`/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bandwidth-recovery-current-20261112-4_ip7n6w`，由本轮`recovery-root.txt`引用；`independent-verification.json`单独核对7个故障/过期请求记录、live_prepare_refused、原数据、真实before/after与remote/local SHA，整体true。该回归不是运行中外部删除规则的连续监控、配额更新或完整备份测试。

### 56.9 宿主、制品与执行记录收尾

本轮四台逐实例/发布测试VM、一个当前共享矩阵VM及一个当前故障恢复VM，共六个新客户机，逐轮均正常关机/QEMU0，十项nans物理宿主基线严格一致，且分别独立确认准确VM磁盘、密钥、进程和监听零残留。r1/r2失败、r3功能通过但宽范围来源检查失败保留；r4及共享/故障回归的独立整体结果均为true，不覆盖失败轮次、不拼接成功条件。旧未完成轮次的遗留资源也在开工时独立确认已回收。

本轮证据仍是Git外本机/实验机文件，输入/原始报告/私有QEMU缓存保留，不声称删除全部证据目录或已上传耐久共享归档。没有操作nans/ln/finance既有业务Docker对象或宿主网络服务；ln/finance未启动新试验。没有镜像发布、既有业务部署、提交或推送。

| 最终r4制品/证据 | SHA-256 |
| --- | --- |
| 输入归档 | `551522760aeef2e7278f4e3cda9ffb2a7fb11d6fdae3f8191ca99df7b2ef1600` |
| 当前Runner | `cfe1c82225d07ce34ae13bb726d1916167c5dd586988d9869771528ae39291e2` |
| 当前anasd | `3769005f450cb001585c7c33cf025f09e43ce9f8fd53ddabba25087dab9cae95` |
| 当前hostd | `4f7c7d3b6b371aaeafdc0387de9685f8f6413da67951e3cd9f3278b3b38c2844` |
| 正式Gopeed Hook | `6eee57b84182a51521b9591876c6fd1240f031f6c8fea47402be0b7c0e3bc616` |
| 固定Gopeed引擎 | `c1818c145eb7d28bec256b86e981e52a04e699d9e6f7c24e3cb70f884d36dff5` |
| 完整原生日志 | `ea55ec41e7e45645f6f8971b89c5ae59caeaaab8cab1372cb97cd127164dad5f` |
| 逐实例连续任务观察 | `acc0917f8e532244e7d459d138159aa1ed3602e6edd2cbb86cf706ba9e6e147a` |

### 56.10 追踪、共享回归与生成文档

新增GPD-T-028记录当前选择性路径、既有要求和真实反例。Gopeed和统一文件需求矩阵没有更改；共享FILEACCESS-T-031/032在当前nans四组合实际复验后才复核实现摘要，不以改hash代替测试。原构建依赖和file_access生成文档缺口已按实际源文件补齐，不继续列为本主题阻塞。

全仓目录另暴露MAILMOD-T-083摘要：它直接覆盖同一generic runner.go，选择性激活候选改变了该共享文件而非邮件逻辑。对照选择性开工前字节审阅实际diff，确认普通备份没有activation-only保留映射，并重新执行BackupStop/SnapshotImage定向race（37.681秒PASS），只更新该实现摘要；没有修改邮件要求/步骤，也没有宣称本轮重新运行其finance原生备份。审阅文件`shared-runner-backup-impact-review.patch`及`shared-runner-mail-case-review.json`保留。

正常生产生成器在严格源摘要验证后生成目录，24主题/318 active用例的目录check通过；该数量是追踪完整性，不是318条实机测试都执行。除本主题README外，生产生成器同步了原本已验证source-cases中的bookkeeping、mail-access、mail-integration、user-portal及workspace-temp-storage README摘要行。逐份保存生成前字节和diff，均只是从已有正确来源生成的实施SHA行，没有手改criteria、source-case或其他主题生产代码来绕过门禁。

当前Contract、Module正常生成/check通过；最终文档站点构建、需求/计划/文档状态、共享构建、目录check和diff检查逐项记录`final-gates.json`。Gopeed/部署模型、受管Runner、hostaction/runtimelimits/runtimeguard/jobexecutor、Samba Provider/文件/securefs相关race、Linux vet及原版失败/修复反例记录分别保存，不由生成检查推导运行验收。

本轮的逐实例更新与相关故障/共享测试已完成；整个产品仍为内部候选。正式新域名完整IAM/edge登录、全发行镜像构建、Gopeed公共文件创建/共享目标、正数硬配额及完整备份恢复等既有未完成范围保留，GPD0/54与FILEACCESS0/30不自动改成全部通过。

### 56.11 最终关闭当前测试批次

最终11项门禁全部退出0：共享构建输入、Module生成/check、Contract check、全仓用例目录check、需求覆盖、需求状态、计划状态、文档状态、文档站点实际构建和git diff --check。全仓目录为24主题/318 active案例，明确仅指追踪验证；本轮实际运行的单元/race、原生隔离与三个实机套件以各自原始日志为准。此前构建输入、文件文档和相关目录摘要阻塞本轮已闭环，不把旧失败从历史记录删除。

文档及生成结束后，主测试和故障回归对应753份执行源码仍全部匹配，正式Gopeed/统一文件需求矩阵与开工字节相同；共享矩阵独立101份匹配。最终只读宿主检查没有QEMU，Mac没有本次owner进程，六台新VM均已有逐轮独立零残留报告。`final-gates.json`、`final-source-match.json`及`final-change-review.json`保存收尾结果，`generated-diffs`保存正常生成器带来的派生文档变化。

当前“同登记集合内的逐实例策略更新＋无变化应用＋关联故障恢复/隔离/共享矩阵”测试批次完成。完整产品未验收范围仍见§56.7—56.10，不能将本批次完成改写为所有54项Gopeed要求和30项文件要求全部完成。未进行git提交/推送、镜像发布或既有业务升级。

## 57. 发布后真实入口的LLNG登录与退出续测（2026-11-13）

用户继续完整发行组合的未验收工作。本轮先补§55/56明确未覆盖的“实际发布后的控制面是否能够完成真实认证”，沿用原正式Gopeed声明/Hook和真实Core两代发布，不复用初始手工入口的浏览器通过结论。新浏览器访问准确测试域`https://gopeed.fixture.test:18447`，原生LLNG2.23.4在同一新客户机内另建独立实例，通过真实测试AD/LDAPS认证并签发/验证OIDC令牌；发现、token、JWKS和注销响应不由测试代码模拟。

外部传输仍是明确的测试TLS反向代理和到新客户机的SSH SOCKS，而非正式Traefik Module部署；发行镜像仍为固定已核验制品离线组装，不提前声称完整镜像/IAM安装完成。TLS由准确fixture证书和SPKI限定，服务端不关闭证书验证；原本机/物理nans域名与系统信任均不修改。真实浏览器需通过官方UI创建两用户下载、取回完整正文、跨用户及匿名边界，并区分应用发起退出与直接IAM退出后的真实backchannel撤会话；普通退出不得停止后台引擎。

本轮证据/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bandwidth-origin-20261113-q4zov4sm，指针`/tmp/anas-gopeed-origin-evidence`。当前HEAD及已有938项dirty记录保留，不重置其他工作。nans预检60.10秒十项基线全部一致、无其他QEMU，MemAvailable13765088→13770836KiB，继续仅新建2048MiB客户机加512MiB宿主保留。上一轮已清理的大输入从SHA `551522760aeef2e7278f4e3cda9ffb2a7fb11d6fdae3f8191ca99df7b2ef1600`原输入归档只恢复缺失固定文件，不下载更新版本或用旧ANAS二进制替代当前编译。

新增固定--formal-origin测试分支与独立浏览器第二阶段；现阶段仅接线及Linux编译/脚本语法通过，真实功能与资源收尾必须以本轮原始报告及独立复核为准，不提前判通过。原需求不改，无镜像发布、既有业务部署、git提交或推送。

### 57.1 首轮固定输入缺失

r1在`/home/nan/anas-fa-native-20261113.HnfOjY7f`完成新AD和初始LLNG发现，但Samba成员信任在原65秒期限失败，完整92.97秒未通过，尚未进入新入口浏览器。核对已证明的r4输入归档后发现只恢复顶层缓存文件遗漏了`ad/with-contenv`及LLNG运行种子ini；成员启动脚本会在cp缺失wrapper时直接退出。按原输入SHA恢复准确两个静态文件，并将wrapper加入启动前必需清单，不改产品代码、目录身份规则或期限。

该轮正常关机/QEMU0、十项宿主基线一致，独立VM文件/进程/监听零残留。原失败保留；r2使用完整当前输入在另一新客户机复测，不用初始发现成功代替新入口认证。

### 57.2 原生IAM虚拟主机探针修正

r2初始真实浏览器8项通过，新独立LLNG发现探针在原45秒等待失败，完整110.42秒未通过。私有原生日志明确显示`Host:127.0.0.1:18089`落入`manager-api.172.30.250.1`虚拟主机并被现有规则拒绝。修正仅为客户机内的直接健康探针带上实际portal的准确Host，真实浏览器/控制面经TLS代理本就使用该Host；不删除管理端口访问规则、不返回模拟发现或延长期限。

r2正常关机、严格十项宿主基线相同，独立回收及远端/本机报告SHA核对完成；功能失败保留。后续r3使用修正后的完整当前测试重新运行。

### 57.3 发布后的服务API转发核验

r3已完成新原生LLNG发现及两代正式发布；新域名匿名边界通过，实际token/JWKS均200，但认证回到应用后根页返回“unavailable”，完整109.73秒失败。r4只补充阶段/布尔诊断和私有正式gateway日志，复现到published-ui-title，106.79秒失败，不改产品准入逻辑。

在r4准确新客户机内，使用相同服务凭据、部署和inspect请求，经严格TLS分别带代理Host和实际Core Host，独立得到400和200；证据`r4-host-routing-diagnostic.log`仅记录状态。原测试relay保留172.30.250.1:18446，却转发到127.0.0.1:18443，违反Core已有直接监听Host/端口约束。修复固定测试relay将请求Host设为准确Core目标；没有向Core增加外部别名、绕过Host规则或关闭TLS。初始旧浏览器绕过这条relay，健康检查亦不走runtime API，所以此前不能发现此问题。

r3/r4功能失败和新浏览器原结果保留；均正常关机/QEMU0、十项宿主一致，逐轮独立零残留与报告SHA核对完成。r5须以修正后当前源码完整复验，不拼接登录和下载各自成功。

### 57.4 中断后续测与冷启动代次反例（2026-11-13）

本轮用户继续，先核对旧origin r5/r6均在published-ui-title-alice失败、原生token/JWKS成功且后台start返回412；旧记录保持，已存在的独立报告确认正常关机、十项宿主一致及零残留。r6的限流字段是停止状态的默认诊断，不能仅凭limits_unavailable认定内核限流损坏。补充读取Core实际problem响应的顶层code，只记录固定字符串、不输出身份/路径/凭据，原断言和期限不改。

新证据`/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bandwidth-origin-followup-20261113-e7ogzy3n`，指针`/tmp/anas-gopeed-origin-followup-evidence`，保留开工源码及git状态。nans预检60.10秒十项基线一致、无QEMU，MemAvailable13606936→13632932KiB；仍仅新建2048MiB客户机加512MiB宿主保留，复用固定工具/镜像，不安装宿主软件或操作既有业务。

新增冷启动确定性反例：控制面记录created后，管理员实际启停过同一个引擎，首次访问仍用旧generation；原实现的exited/running/inspect不可用三分支全部失败。当前修正只在未核验的停止→唤醒边界重新观察一次，随后按真实状态保留原容量、授权和generation核验；外部已运行不再start，未知状态拒绝且占名额。稳态请求仍复用已核验代次，原生健康等待不轮询宿主，不增加守护线程、定时扫描或失联变更重放。

原生健康等待测试改为明确“一次冷启动观察，后续三次原生准备不增加宿主观察”，稳定32次请求和丢失变更响应不重放的原断言原样保留。原版失败日志original-external-generation-counterexample.log，当前control及全部Gopeed包race通过。尚须新客户机的完整发布后浏览器验证，不以单元结果或旧入口登录推导通过。

### 57.5 准确拒绝码与修复后真实新入口通过

本轮r1准确scope `/home/nan/anas-fa-native-20261113.OOfhJQfn`使用修复前生命周期代码，只增加固定problem.code诊断，完整110.61秒失败。`origin-runtime-failure.json`独立确认后台start为412/managed_instance_generation_changed；不是限流后端损坏，之前只有停止态limits_unavailable字段不能确定原因。原故障为控制面在初始化缓存created代次，管理测试随后实际启停引擎，首次真实用户访问仍拿原代次请求start。原Host/端口转发已正确，不再沿用上一个relay问题的解释。

r1正常关机、严格十项宿主基线一致、独立零残留；其失败和修复前源码清单保持。本轮r2重新编译当前11份ANAS/Hook/测试程序，在新scope `/home/nan/anas-fa-native-20261113.iKKAB6uq`完整执行，**TestGopeedInstalledFormalOrigin 118.27秒PASS**。客户机15/15、初始真实UI8/8、发布后新origin浏览器9/9和独立核验均通过，758份执行源码与当前一致；不是浏览器重新刷新绕过第一次错误或仅取得令牌。

| 发布后真实入口判据 | 本轮观察 |
| --- | --- |
| 新正式Gopeed入口 | 两代Config/Plan/materialize/seal/Apply后，准确正式Module/Hook控制面在gopeed.fixture.test:18447接受请求；不把初始手工gateway的通过结果作为发布后登录 |
| 实际认证 | 独立原生LLNG2.23.4通过真实测试AD/LDAPS验证两人，见证2次成功token交换和1次JWKS读取；发现/令牌/签名/注销未由测试代码伪造 |
| 首次唤醒 | 两引擎先由管理API明确停止，用户各自首次登录即可按真实新代次唤醒本人，不返回旧代次412；原hostd文件、限制及generation校验未关闭 |
| 实际下载/取回 | 两人经原官方Flutter界面创建origin-alice.bin/origin-bob.bin，分别151552字节；认证文件响应与磁盘正文逐字一致，真实UID/GID和0600复核 |
| 匿名与跨用户 | 匿名资产/API/文件401；另一用户task/文件不能读取，原生管理员配置PUT403；浏览器不包含实例token，官方核心静态资源SHA与固定上游一致 |
| 直接IAM退出 | Bob在真实IAM退出，原应用页和Cookie不改；已验证签名backchannel后原应用请求401，Alice同时仍可读本人任务 |
| 应用发起退出 | Alice从应用使用CSRF令牌发起标准退出，经原生确认回到Signed out；旧访问401，重新登录进入真实IAM表单 |
| 普通退出不停止实例 | 见证2次实际接受的backchannel通知，两实例在退出后均由真实Core核验Ready，两个新文件保持；不是根据浏览器页面推测后台状态 |

### 57.6 独立收尾、来源与保留边界

r2准入MemAvailable13536856KiB，保持原2048MiB客户机/512MiB宿主余量；正常关机、QEMU0、无forced quit/cleanup_errors，probe与cleanup均true。两轮十项物理宿主基线全部一致；各自独立确认VM磁盘/密钥/owner进程及转发监听零残留。Mac本轮18444/18445/18449端口均已关闭，无本轮owner进程。nans物理既有容器、Docker配置/服务、网络/卷和安全规则不变，未对ln或finance开展新试验。

独立`r2-independent-verification.json`核对完整客户机/两阶段浏览器、真实原生协议计数、文件/引擎见证、原始before/after及远端本机报告SHA；所有758份执行源与实测一致。私有工具/缓存/输入及失败报告继续保留供复核，不声称已删除整个证据根，也没有上传到共享耐久档案。结果指针见§57.4。

| r2当前制品/证据 | SHA-256 |
| --- | --- |
| 输入归档 | `56ce13bc173825bf94ce9523cb3f960e8bd438bfdc02faa26bbaa6db1f1aba03` |
| 当前Runner | `f3b66954913c8114e88f384bb2e0dfab88d2d7d7569f0ec386f4f0f9c853d946` |
| 当前Gopeed控制面 | `55dbfff8d04d246ad19c65af84a7858b64c96ec2c984615d50f6e19c331874a6` |
| 当前hostd | `7a783f8474bcc1171666c135a7c824f264765ebeaa43df1bc0102989e907625b` |
| 固定引擎 | `c1818c145eb7d28bec256b86e981e52a04e699d9e6f7c24e3cb70f884d36dff5` |
| 正式Gopeed Hook | `46eff9b09412f65b51fe9e4c3fed232103ad2c47161ca8d322808efa1fb09e85` |
| 完整原生日志 | `56cbca8fa2aa5e1e702cd18c9b1fae6a4c25b853116c7dc8ec6013f487085ff0` |
| 真实协议与文件观察 | `4a9b91a0366c5500161703fb0302f5d371bb9fed697364327bb6f587d481d96f` |
| 发布后真实浏览器 | `1b39ae1b1c97363b34bba44cfa3c1a11516fd3f7bb314e0cf0a02c1aee2fd519` |

当前关闭的是§55/56的新正式入口没有真实登录验证的缺口。TLS终止与反向代理仍为准确fixture，外部依赖Module元数据仍为测试声明；真实LLNG程序不等于已经使用正式LLNG/Traefik发行Module安装。运行镜像仍按固定程序离线组装，未重跑完整上游Flutter及发行Dockerfile。此轮不代替Casdoor组合、目录停用/移组传播、Gopeed公共Downloads、正数硬配额或完整备份恢复验收。原54/30项正式矩阵保持未批量完成，无发布镜像、既有业务升级、提交或推送。

### 57.7 本轮门禁与测试批次关闭

当前新入口测试已完成，不是整个产品发行验收完成。全部Gopeed包race、独立冷启动三分支反例、正式Module作用域/ManagedApply/Selective/文件只读核验的定向Runner race、Linux vet和浏览器/guest语法检查通过。原版三分支准确失败和修复后实机拒绝码对应证据均保存；未删除失联变更不重放、稳定32次请求不增加宿主查询等原断言。

已审阅§57引入的124行共享fixture接线差异及本轮冷启动修正，只更新受影响Gopeed实现摘要和新GPD-T-029；已有正式需求语义/正文不变。补齐029引用的既有008/049到catalog requirement_scope，修正catalog中不支持的node --check写法为实际固定脚本入口，实际语法检查仍单独执行。原始目录结构失败保存，不通过放宽生成器取消检查。

最终12项收尾门禁均退出0：共享构建输入、用例目录生成/check、Module生成/check、Contract check、需求覆盖/状态、计划/文档状态、文档站点构建及git diff --check。全仓24主题/319 active用例为追踪校验，不代表本轮重跑319项实机用例。生成变更只有本Module目录及Module说明的正常镜像；没有修改其他主题source-cases来清除失败。final-gates.json、reviewed-case-digests.json、origin-shared-fixture-review.patch及final-change-review.json保存准确范围。

文档生成后再核对758份执行源全部一致，Gopeed及统一文件正式需求正文保持。最后两轮均已有独立零残留，原生新入口15项/两阶段浏览器8项与9项通过，成功r2保持原失败历史。程序变化仅control/lifecycle.go在实际冷唤醒前读取一次当前状态；不存在新增常驻组件、宿主定时扫描、权限放宽、旧版本兼容分支或自动重放start。无git提交/推送、镜像发布或既有业务部署。

## 58. 原始发行Dockerfile与正式组合续测（2026-11-13）

用户继续§57保留的完整发行镜像/正式Traefik与LLNG组合工作。本轮先执行三份当前原始Dockerfile，不把scratch rootfs导入、复制旧程序或上游镜像当作当前发行构建。新证据`/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-release-20261113-_taqi89i`，指针`/tmp/anas-gopeed-release-evidence`；开工源码、git状态/HEAD和完整源码输入摘要已保存。正式需求不改，旧通过/失败保留，无自动提交或镜像发布。

### 58.1 独立构建作用域

nans只读预检60.10秒十项宿主基线一致，无其他QEMU，MemAvailable13747512→13750320KiB。Flutter及三个完整镜像构建使用单独新4vCPU/8192MiB客户机、80GiB稀疏覆盖盘，启动前复核原512MiB宿主保留，不计swap；与前序2GiB运行时客户机区分。宿主不安装BuildKit、不操作现有Docker、目录/网络/服务。固定Debian13基础镜像和私有QEMU工具沿用已核验输入。

构建VM使用QEMU用户态NAT，仅127.0.0.1 SSH入站，无桥接、宿主目录或Docker socket挂载。它需要获取Dockerfile中真实公共依赖，因此不同于运行时restricted网络：客户机在启动构建前设置独立nft出站白名单，仅公网TCP80/443、准确QEMU DNS及既有SSH会话，阻断私网/宿主/链路本地目标。规则仅存在于该临时客户机，既有宿主规则不动；不向外传输用户业务文件或凭据，只匿名下载公共构建输入。此为一次性测试工具，不新增产品服务。

固定BuildKit v0.25.1 linux-amd64从官方发布下载，SHA `85aa27c480fc9159705d21a3e66abe305f8dc708b8aeecd1e87bbc5c3de98642`与官方Release元数据和本机/实验机文件一致；解压仅在客户机。Builder/Docker均使用/fixture下独立根，最多2个并行构建步骤，逐个执行Traefik、LLNG、Gopeed的原Dockerfile，保留build metadata、完整日志、镜像归档和实际镜像ID。源码上下文无.git、凭据、userdata或业务状态。

Gopeed必须真实拉取固定源码、应用现有补丁、运行固定Flutter构建和当前Go程序编译，不绕过任何stage。LLNG必须执行当前固定Debian基底、校验八个2.23.4包、当前ANAS入口及插件；Traefik执行当前3.7.10基底和证书检查入口。仅选择linux/amd64，不推导arm64或完整发行组合已通过。静态源guard/race、shell/Python语法已通过；构建、启动和资源收尾须由本轮原始结果分别判定，尚未完成的正式Module安装不提前计成功。

### 58.2 基础客户机缺少nft的首轮失败

r1新scope `/home/nan/anas-fa-native-20261113.o4wqmpzJ`在完整输入验证后、任何镜像build前发现nft未安装，以127退出。三镜像均未执行，不把下载BuildKit成功当作发行验收。正常关机/QEMU0、严格十项宿主基线一致，独立复核VM盘密钥进程端口零残留。

修正仅为新客户机在构建前从其既有Debian签名仓库安装nftables，并保存准确工具包版本；安装发生在一次性guest，不访问或修改nans的软件包/daemon。基础工具的APT引导发生于guest出站规则建立前，随后才建立公网HTTP(S)/准确DNS的固定规则并运行第三方build步骤。原生成镜像Dockerfile、下载校验、内核隔离和资源预算不变，r2须在另一新客户机重跑。

### 58.3 fake-IP与构建专用DNS

r2客户机补齐nft后真正进入原Traefik Dockerfile，但Docker Hub经实验网默认DNS解析到198.18.3.233，命中既定私网阻断；原生registry HEAD超时，三镜像未完成。此结果为环境下载路径失败，不修改Dockerfile或放开198.18/15范围。该轮构建脚本已退出，已有SSH连接在conntrack加载后未被识别为established；只在准确客户机补充10.0.2.2目的/源22的owner回复规则，使外层原收尾取回失败证据并正常关机。独立十项宿主一致、VM/进程/端口零残留。

实际客户机HTTPS证书验证访问固定1.1.1.1 DNS-over-HTTPS，得到Docker Hub公网A记录。r3仅在客户机运行固定127.0.0.1:53的DNS传输，查询固定公共HTTPS端点、标准CA核验，不回退fake-IP；包签名/源码SHA/registry digest继续各自验证。当前nft完整私网拒绝不变，显式保留owner SSH回复，缺失DNS即构建拒绝。解析器仅为一次性构建fixture，结束随guest回收，不更改nans/本机DNS或新增产品组件。

### 58.4 DNS查询入口前置拒绝

r3仍在公网解析前置检查发现非公网结果，因此未运行任何build。原构建镜像和私网禁止规则均未更改。仅替换resolv.conf不足以确保libc不优先调用nss-resolve的缓存路径；r4在新客户机将hosts查找明确限定为files/dns，并保存原nsswitch和实际注册表解析结果，使健康检查与BuildKit使用同一个固定loopback解析器。失败仍保留，r3十项宿主一致、正常关机和独立零残留通过。

### 58.5 原始代理与IAM镜像完成，代理入口实测

r4已通过构建专用真实公网DNS检查。当前原Traefik与LLNG Dockerfile均执行完整build、导出并在本次独占Docker载入，架构amd64和原入口核验成功。Traefik实际image ID `sha256:5b5d4a7f1bb92bacbe6f74ee74781850e30cecf552e553ec6ecb95bcdf37240d`，LLNG为`sha256:4cc2baa0e4d037c25b7f064253d2a2c8899fa2a0c730bfcd3bb27535802c1c3e`；真实base/package来源及所有步骤留在native-build.log和各镜像metadata。此时Gopeed仍在完整Flutter工具链阶段，不提前把三镜像用例判通过。

在同一新客户机中对已经构建的准确Traefik image ID额外执行原入口测试：network=none、只读根、清空capabilities、no-new-privileges、128MiB/64PID限制，只有本次合成证书和动态配置目录挂载。原证书watcher生成准确cert.yml，原Traefik进程健康；容器内openssl使用准确CA和域名、verify_return_error完成TLS握手并收到未注册路由的404。显式停止后PID0/exit143，符合原入口TERM处理；随后定向移除容器与合成密钥目录。

这是发行镜像原入口/TLS实测，不是正式Traefik Module、用户应用路由或IAM数据库安装。脚本来源与传入SHA记录r4-proxy-entrypoint-source.json，独立结果proxy-entrypoint-result.json由外层一并取回。没有替换进行中的原Dockerfile输入，追加检查只操作该准确新guest已有本次镜像和临时对象。DNS传输的三组无网络单元反例同时通过，含非本地/坏query、超时/坏response拒绝和无lab-DNS回退。

### 58.6 中断后取回完整构建结果与宿主差异

本轮用户继续，先只读核对旧r4准确scope `/home/nan/anas-fa-native-20261113.WsZSGv1F`。三份原Dockerfile均已完整执行：包括Gopeed固定源码/补丁、真实Flutter UI及本地字体阶段、当前Go程序编译，最终native-build.log明确三个RELEASE_BUILD_PASSED和ANAS_GOPEED_RELEASE_EXIT=0，构建观察4/4通过。Gopeed实际镜像ID为`sha256:7b964befedfd21f04e0a2bc7c0612bda55c5c8646e9a0db509d2065affe4bec1`，不是前序scratch测试镜像；LLNG/Traefik ID见§58.5。

旧r4整体仍未通过：原结果probe_passed=true但cleanup_passed=false，唯一差异为routes6中enp2s0的一个本地地址2408:8360:e601:eb61::368消失，没有新增路由，其余九项基线完全一致。变化来源尚未证实，不把它忽略为噪声、不修改宿主地址/路由来消除差异，也不以本轮新运行测试覆盖旧失败。独立只读复核确认旧VM文件、owner/QEMU进程和SSH监听零残留；资源清理与严格宿主保护结论分别记录。

新证据`/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-release-followup-20261113-coh7lo7p`，指针`/tmp/anas-gopeed-release-followup-evidence`。将旧准确scope的完整reports/logs/artifacts取回，分别对三份公共镜像归档重算SHA；145份构建来源与当前文件逐一一致，包含cold-wake修复后的control/lifecycle.go。没有用当前源码摘要替代旧构建记录或声称未知版本。原日志保留，未重新下载或重建已经完成的制品。

| 镜像 | 归档字节 | SHA-256 |
| --- | ---: | --- |
| gopeed | 49196032 | `0c6032afb36476b0f56c7cbf60613a321df5be4b194aba6fb4ba5a5382bb1e0b` |
| llng | 206413312 | `4ec79b19f0bd7632c7d0e25bc1881c1ba6c2a1a0ce9a9b91792545643ed691cb` |
| traefik | 57755648 | `6d3ee79c7bb8392ae9d993fd25ca3fd08c443f31de8358f6a35d06a8f19a330d` |

### 58.7 精确制品的独立断网运行验证

本轮重新只读预检60.10秒，十项宿主基线一致、无QEMU，MemAvailable13736876→13759988KiB。使用另一新2048MiB客户机加512MiB宿主保留，仅restricted用户网络和loopback SSH，不连接公网、不安装宿主依赖。载入的是§58.6确切归档，加载后核对原image ID，不使用可漂移标签替代制品。

验证固定原Gopeed/LLNG/Traefik版本和入口、许可证/补丁来源，运行Traefik原入口的证书发布、严格CA/域名TLS和正常停机，再验证新构建Gopeed私有Unix API、错误token拒绝、编译后官方UI及原容器两次启动/正常退出。只读根、非root引擎、cap-drop和network=none保留；这一步不是Core/hostd/Samba准入或正式LLNG数据库安装，不能从它推导完整组合通过。结果必须按新轮次真实报告和独立清理核对收尾。

### 58.8 精确发行制品运行复验完成

新断网客户机`/home/nan/anas-fa-native-20261113.TSeIJuy6`成功载入三份原构建归档，原image ID、架构、入口和完整release-result与取回制品一致，不能漂移到同名标签。原Traefik入口完成证书动态发布、健康检查和严格CA/域名TLS校验，再确认PID0/正常退出143；新构建Gopeed在非root65532、只读根、network=none和私有Unix socket下返回1.9.3，错误token拒绝，实际新Flutter资源有效，原容器两次启动ID保持、StartedAt变化并正常退出0。

该轮5/5运行检查通过，正常关机/QEMU0、probe/cleanup均true、十项物理宿主基线完全相同，独立VM盘/密钥/进程/端口零残留。r1-independent-summary.json与原报告/制品SHA保存，未把旧构建轮次IPv6路由差异改判通过。新运行复验只证明准确制品可运行，不证明原LLNG数据库初始化或Module组合；当时只有LLNG版本/来源核验。

## 59. 原发行代理、数据库和IAM的Hook/Compose安装接线（2026-11-13）

继续替换§57的测试IAM配置和TLS代理。本轮在相同隔离原则下，按仓库原PostgreSQL Dockerfile构建LLNG必需依赖：18.4.0-r5原入口及固定pgvector0.8.2均真实编译，image `sha256:c935c0da8b99541f34defdd81f49d4be63bfadbd5527fef685e29f413fc5f81c`，归档SHA `ee16b9de01919a05359ca14732fbe190c1547025dd329a9983585797d84a144e`。独立4GiB构建客户机`/home/nan/anas-fa-native-20261113.pkyzwXrT`通过、十项宿主一致并独立零残留；不读写已有业务数据库或安装宿主builder。

新GPD-T-031只执行明确的安装接线子集：直接调用当前正式Traefik/PostgreSQL/Gopeed/LLNG Hook生成私有环境和注册，以未改写Compose启动新构建原镜像/入口，PostgreSQL原relational_database Provider创建普通应用角色/数据库，LLNG原配置器建立会话表、原生PKCE RP和AD认证规则。测试使用新Samba测试域及严格CA，真实Traefik Docker provider接入LLNG，不再由Go HTTP代理返回TLS或手写LLNG RP配置。准备验证两人真实AD密码/PKCE及RSA签名，重启LLNG后原数据库会话保持且代理/数据库不重启。

接线输入与外层生命周期仍由固定实验协调器提供，没有执行Core完整Config/Plan/Apply，也还没有用本组合的最终Gopeed应用会话/下载验收；两者必须与此前不同组合的通过结果分开，不能拼接成全发行安装。目录事件监听、CAEP撤权和完整备份仍另验。guest仅restricted网络，4GiB加512MiB宿主保留，不改物理宿主容器/网络。

### 59.1 首轮命令方言修正

r1新scope `/home/nan/anas-fa-native-20261113.h8bYCaXB`已经用原入口启动Traefik和PostgreSQL，但原固定Compose的run子命令不支持测试命令中的--pull参数，在数据库资源步骤立即拒绝；不是数据库或Provider权限错误。去掉该子命令不支持的选项，仍先核对所有镜像id/归档且客户机完全断公网，不允许临时拉取替代镜像。原compose/up仍明确不build/pull，所有原生产文件字节保持。原失败保留，十项宿主一致且独立零残留；r2使用相同镜像及Hook在另一新客户机复验。

新实验脚本、无root拒绝与原生表单挑战保留反例只用于验证fixture边界，不能代替真实运行通过；结果必须在后续原始报告中收尾。未修改产品代码、正式要求、提交或推送。

### 59.2 中断后恢复与准确环境观察（2026-11-13）

用户继续后，先取回§59旧r2完整日志并独立复核：其失败发生在正式LLNG启动前的Compose config环境比较。Compose可复用配置输出会转义literal dollar；旧fixture将输出形式当作最终容器值，因此报fixture environment encoding changed a private value。此前已存在但尚未实测的修正把核对移到原Compose启动后的Docker实际Config.Env，LDAP filter、私有OIDC key、DB password仍须逐字相同，不删除该断言或改写生产Compose。旧r2功能失败保留，独立确认十项宿主基线相同、VM盘/密钥/进程/端口零残留。

本轮证据`/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-identity-finish-20261113-rciz7uas`，指针`/tmp/anas-gopeed-identity-finish-evidence`，保存开工HEAD、960项既有dirty记录和相关完整源码，不重置其他主题。nans重新60秒只读观察严格十项基线一致，无QEMU；使用原4096MiB新客户机加512MiB宿主保留、restricted网络、原工具/基础镜像及四份准确发行归档，不在物理宿主安装软件或改Docker/网络服务。

Traefik、PostgreSQL、LLNG、Gopeed四个当前Hook重新离线编译，其全部包race通过；fixture三组输入/拒绝测试及guest语法通过。实际构建镜像未因测试修正重新构建或漂移版本，固定image ID/归档校验继续执行。当前完整组合结果必须由新轮次报告和独立复核判定，不把这些先行测试计作真实AD/OIDC或正式安装成功。

### 59.3 首次真实登录失败与传输诊断边界

本轮新r1 `/home/nan/anas-fa-native-20261113.KJnRc5Sm`已通过实际Config.Env逐字核对、原Traefik Docker-provider路由/严格TLS、PostgreSQL Provider及原LLNG会话表/PKCE注册。匿名原生发现与公钥返回200，真实登录GET表单返回200，POST密码请求在原10秒读取期限超时；完整用例失败，不能把已有10项局部观察拼成登录通过。原日志与两端代理状态显示499，但尚不能仅凭超时判定生产IAM缺陷。

只增加精确客户机内的DNS/TCP/系统CA与显式bundle LDAP绑定观察，r2 `/home/nan/anas-fa-native-20261113.LOxPjq3A`的聚合Perl探针本身超过22秒外部期限，未产生完整探针JSON；它仍是失败，不解释为LDAP已通过。改为每个探针独立timeout进程并保留目录服务容器实际路由；没有扩大登录时限、关闭TLS、增加容器权限或改变生产Hook/Compose。旧探针即使内部alarm无法打断解析也会受外层期限终止，新探针在每个子进程层面界定完成/失败。

两轮均正常关机、QEMU0、十项宿主基线一致，独立VM/进程/端口零残留；r2还逐份核对运行镜像/原入口和四归档SHA一致。后续必须在准确新轮次完成实际密码/令牌验证和会话重启，前述局部结果不替代完整通过。

### 59.4 客户机目录返回路由的准确根因

r3 `/home/nan/anas-fa-native-20261113.wM8jvSzV`的独立限时探针完整产出identity-transport.json：实际IAM容器dns_exact=false、direct_tcp=false，guest_forwarding=true；目录容器只有172.28.201.0/24连接路由，没有返回LLNG所在代理/数据库网段的路由。TLS探针因此未执行，不把false记为证书校验失败。初始fixture为仅DC的bridge设置--internal，使其缺少返回路径；不是LLNG配置未加载、数据库失败或应用身份错误。

修正只将本次客户机内的DC测试bridge改为普通bridge，原LLNG仍处于其正式Compose指定网络，不额外连接、重写Compose或开放新的物理宿主端口。外层restricted用户网络保持，因此不会借此允许客户机出公网。原登录10秒期限、LDAP verify=require和运行用户/权限不改；新轮次继续独立验证DNS、TCP、系统信任与显式bundle两条严格TLS及绑定。

同时纠正fixture信任文件用途：ANAS_TLS_INTERNAL_CA_NAME只放一张目录CA，trust.pem才存组合信任链；原日志已报告多证书.crt无法建立散列链接。生产原入口与证书验证不改，不使用verify=none或修改宿主信任库。新增fixture源保护测试只检查输入约束，不能代替新轮次真实TLS/登录证明。r3完整失败与十项宿主一致/独立零残留保留，r4以新输入新客户机复验。

### 59.5 原镜像/Hook/Compose联装与真实身份通过

修正fixture网络和单CA输入后，r4在全新scope `/home/nan/anas-fa-native-20261113.gmkAyxz6`完成原发行组合。`identity-runtime-result.json`、外层build-checks及独立`r4-independent-summary.json`全部通过：15个功能判据、guest_exit与总结果均true。DNS准确解析到本次测试DC，实际TCP通达，系统CA与显式信任链两条严格TLS均成功、绑定返回0；实际DC路由包含客户机内172.28.201.1默认返回路径。

| 完整限定组合 | 当前实测事实 |
| --- | --- |
| 原发行制品 | 三份既有发行镜像及原PostgreSQL依赖归档SHA准确，加载原image ID；独立读取实际运行Traefik/LLNG/PostgreSQL的Docker inspect，image和入口与原构建记录一致 |
| 原Hook和Compose | 重新编译当前四个Hook，实际生成私有环境和OIDC注册；Traefik/PostgreSQL/LLNG的原Module和Compose字节未改写，不替换原入口 |
| 真代理与数据库 | 原Traefik Docker provider路由严格CA/SNI TLS到LLNG；原PostgreSQL relational_database Provider创建普通应用角色和库，原LLNG入口建立实际会话/配置表 |
| 实际目录认证 | Alice、Bob各以原生表单及真实AD密码认证，PKCE授权码兑换，独立用实际JWKS验证RS256签名及issuer/audience/nonce/subject/expiry；测试不签发替代ID token |
| 持久会话重启 | 明确停止LLNG且确认PID0后启动同一容器，沿用原Cookie以prompt=none得到有效新令牌，不重新提交密码；原数据库和代理ID/PID/StartedAt保持 |
| 严格失败边界 | 原LDAP verify=require、客户端CA和主机名检查、PKCE、签名与身份字段均未取消；命令/请求期限未扩大，无生产代码或权限改动 |

本轮修复的是安装测试接线，未发现需要改变原生产认证/数据库/代理实现的证据。上一轮§57的新应用入口认证与本轮原发行代理/DB/IAM组合各自通过，**不能合并宣称同一个Core完整安装环境下的Gopeed应用会话、下载、退出已验收**。当前调用原Hook/Compose的生命周期输入仍由固定实验协调器提供，Gopeed仅贡献真实客户端声明；主应用仍需在完整Core Config/Plan/Apply中联装验证。此轮不是浏览器自动化、目录事件/CAEP传播、公共下载、硬配额或备份恢复验收。

### 59.6 独立保护、当前来源及证据

本轮四个新客户机全部正常关机/QEMU0，十项nans物理宿主基线逐轮完全一致，且分别独立确认准确VM盘/密钥/owner进程/SSH监听零残留；r1—r3功能失败原样保留，r4为单轮完整成功。此前§59旧r2也在开工时重新独立确认零残留。测试网络和证书写入仅在新guest，未安装宿主工具或修改既有Docker/网络/DNS/信任配置；ln/finance没有执行新试验。

独立核验290份运行/Hook/测试源码当前摘要一致，四个发行归档SHA一致，真实运行的三个服务image/原入口匹配。原三镜像构建r4的145项来源和PostgreSQL原构建4项来源与当前均无差异，原镜像不因fixture修正需要重建。完整原始before/after、报告、传输观察和远端本机SHA交叉核对，不仅根据进程退出码判断。目录/工具/镜像归档和原始失败日志继续保留，非运行残留，也不声称已经上传到共享耐久档案。

§58原构建r4仍保留物理宿主IPv6地址消失造成的严格基线失败，本轮不能把它回写为通过。当前新的运行和联装轮次保护独立通过，只证明这些准确制品可运行及本次限定组合，不替代原构建阶段的宿主保护结论或ARM64验收。

| r4证据 | SHA-256 |
| --- | --- |
| 完整输入 | `106f46613c47fbbc88a0ad38cf90cd29fe449f6db936be3010269f15b8f3ac9e` |
| 完整原生日志 | `4734dee6c3907cd1baac29857fe46d9064145489a580fcf2db9582cfe6a90b8c` |
| 联装功能观察 | `8b34497ee19474410595b32587d421230bb7172c70fda3c2fffd1ceaf1c55dd6` |
| DNS/TCP/严格TLS/返回路由 | `ec1a7bb09e76686d92af5c41e77156a5d2933f26dfe50e94f71f69ecce466390` |
| 外层功能检查 | `3111b1d3d94b4e415e0fd8f00e0142bdf47ffbb797022d4efc9c1949344f7566` |

证据指针`/tmp/anas-gopeed-identity-finish-evidence`。当前GPD-T-031限定组合已完成，原完整发行安装、应用联装与其他正式要求仍未批量签署，Gopeed0/54与FILEACCESS0/30保持；无镜像发布、既有业务部署或git提交/推送。

### 59.7 当前批次门禁及范围收尾

四个当前Hook包race、原发行fixture源guard/race、四组identity输入/保护测试和guest语法检查通过。正式Gopeed/统一文件需求正文与开工字节相同，未新增或缩小产品验收标准。GPD-T-031的零占位摘要在真实组合通过后填写；GPD-T-030的8份实现文件与release-followup开工来源逐字相同，补记此前未收尾的实现摘要，不以当前运行通过覆盖§58旧构建宿主差异。

12项全仓收尾检查中10项退出0：共享构建、Module生成/check、Contract check、需求覆盖/状态、计划/文档状态、文档站点构建、git diff --check。全仓catalog生成与check两项仍被Nextcloud主题NCT-T-001实现摘要过期拒绝，原source-case未被本轮修改，不代改或宣称全仓全绿。准确错误及全部返回码见final-gates.json。

为完成本主题README，只在Git外调用当前testcasecatalog原实现：源文件仅变更包名以供临时入口调用，校验Gopeed31条要求/实现摘要、全树标记和结构，再生成/检查本主题README；不认证其他主题摘要，不改仓库生成器或全仓失败结果。原源码SHA、调用器和作用域输出保存在scoped-catalog-invocation及scoped-catalog-*.log，所有其他source-cases保持。此31条是追踪一致性，不是本轮重跑31个端到端场景。

最终290份运行来源仍与成功r4一致，原构建145+4份来源检查无差异，四份准确镜像归档与实际入口核对完成。本轮只修正fixture目录网络/单CA输入/分项诊断及源保护测试，未修改生产认证、数据库、代理或Gopeed实现。两轮旧失败和本轮前三失败保留，本轮四台新VM的原始严格宿主基线及独立零残留已逐一收尾。

当前“原发行代理/数据库/IAM Hook与Compose联装＋真实AD/PKCE/RSA＋数据库会话重启保留”批次完成。下一项仍是同一完整Core Config/Plan/Apply下串联最终Gopeed应用登录、下载及退出，不能把此前分别完成的子集拼成该整体验收。无镜像发布、现有业务升级、git提交或推送。

## 60. 原发行组合的真实Core发布与应用入口（2026-11-13）

用户继续§59保留的整合验证，本轮把已实际构建的Gopeed/Traefik/LLNG/PostgreSQL准确image ID与原Module/Hook/Compose纳入同一真实Config import/lock/Plan/materialize/seal/Apply流程。继续使用新测试AD、实际Winbind和统一文件Provider；证书签发及既有目录的元数据是明确bootstrap fixture，不把它们称为正式lego/Samba安装。Core服务API仍通过固定目的、严格TLS的客户机内loopback适配；应用/IAM流量必须直接经过本次真实Traefik，不能使用旧Go反向代理或手工RP配置。

证据根`/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bandwidth-core-release-20261113-gn80muke`、指针`/tmp/anas-gopeed-core-release-evidence`保存开工HEAD、工作树及相关源码。nans重新60.10秒严格十项基线一致、无QEMU，MemAvailable13748268→13752692KiB；新4096MiB客户机加512MiB保留，restricted网络及loopback SSH，无物理宿主Docker/网络/软件包写入。上一批所有成功/失败与原镜像构建IPv6基线差异保留，不拼接成新组合通过。

新增GPD-T-032固定--release-stack分支：先保留旧入口原任务，再由Core把四个真实Module及数据库资源统一发布两代，原准确发行Gopeed镜像不能被fixture scratch标签覆盖。候选发布后预备共享限流，再由用户经实际Traefik/LLNG首次登录唤醒本人，引擎通过原hostd/文件身份检查。浏览器检查官方重建Flutter资源、两用户真实下载/认证取回、匿名与跨用户拒绝、IAM直接退出与应用退出，磁盘内容/UID/GID/0600和原任务另行核对。所有结果待新客户机实际报告；不因代码已接线或编译通过先签署验收。

四份镜像沿用§58—59归档SHA和实际image ID，源一致性另核对；本轮不会隐式pull新版或重建已证明制品。实际Gopeed UI使用该真实构建镜像的已验证核心资源摘要，与初始旧入口的固定上游UI摘要明确区分。保留目录及证书bootstrap、Core服务地址适配等剩余边界，不宣称无替身的完整发行安装、ARM64、公共下载、配额或备份完成。无提交、推送、镜像发布或现有业务升级。

### 60.1 第一次Core配置导入拒绝

r1新scope `/home/nan/anas-fa-native-20261113.jlacbb01`初始真实AD/LLNG双用户浏览器8项通过，但首个新配置导入被Core明确拒绝：env.LOCAL_DNS_SERVER为runner-owned，不能由配置输入覆盖。该轮未进入新的四Module发布；70.55秒完整失败，正常关机/QEMU0、十项宿主基线一致，独立VM盘/密钥/进程/端口零残留。原报告/输入保留，不因旧入口通过而签署新组合。

修正仅为测试bootstrap使用准确客户机host_ip=172.17.0.1，由原Core计算LOCAL_DNS_SERVER；本次新DC通过Docker在该客户机桥地址绑定TCP/UDP53，运行真实Samba DNS。未添加自制DNS服务，不更改生产Core字段归属或正式Module，物理nans的DNS、端口与网络不变。客户机仍restricted离线，现有目录/证书bootstrap边界明确保留。r2须在另一新客户机用当前源码完整复验。

### 60.2 预校验阶段的目录默认值

r2 `/home/nan/anas-fa-native-20261113.AOEDwtNB`配置导入成功，真实lock在Gopeed validate阶段拒绝，尚未执行calculate。核对Core先applyModuleDefaults再validateModules的原调用顺序，与正式samba_dc的app_filter=true声明；本次bootstrap只通过calculate导出该值，没有同样的desired-state默认，故预校验看不到合法布尔值。修正只在bootstrap目录声明中补齐原app_filter默认和bool类型，未修改正式Gopeed Hook、Core阶段顺序或IAM绑定。

该轮64.98秒失败、初始浏览器8项通过，正常关机/QEMU0、十项宿主基线一致且独立零残留。r3使用新客户机复验，不将初始UI或前两轮局部结果当作Core发布通过。

### 60.3 目录角色元数据前置

r3 `/home/nan/anas-fa-native-20261113.8UaG5Rg1`通过配置导入/lock，但候选物化的应用目录编译拒绝traefik-admin：bootstrap缺少platform_admin角色定义。参照正式samba_dc的identity.roles和groups_from，把已存在的Domain Admins及本轮创建的APP_all/APP_gopeed作为准确测试域元数据导出；没有给普通用户管理员身份、禁用目录过滤或改动正式Traefik/LLNG应用声明。

该轮68.37秒失败，未成功激活四Module；初始浏览器通过不代替新组合。正常关机/QEMU0、十项宿主一致，独立零残留。当前修改仅测试bootstrap声明，r4继续全新客户机复验。

### 60.4 真实Provider契约缺陷与独立Hook修复

r4在`/home/nan/anas-fa-native-20261113.9VB1fRNt`已进入真实render_env，但Gopeed Hook拒绝实际LLNG绑定，71.79秒失败。核对Core及LLNG生产源码：Provider输出INTERFACE/issuer/discovery/CAEP；客户端ID和退出方式由Gopeed的ANAS_IAM_CLIENT声明流向Provider，而不是反向绑定字段。旧Gopeed render却要求ANAS_IAM_BINDING中的CLIENT_ID及OIDC_LOGOUT_METHODS；之前fake IAM额外输出两字段，掩盖了这个实际契约错误。

新增TestHookConsumesActualProviderContract移除并不存在的字段，原代码准确失败；修复render使用同一settings输出的consumer CLIENT_ID，并继续严格要求OIDC、合法HTTPS issuer、Provider session-revoked能力。backchannel注册仍由原settings固定输出、Core验证、LLNG翻译，没有取消真实退出或策略撤权能力。三项缺真实Provider字段的负例仍拒绝。旧fake依赖也移除两项虚构输出，防止后续重新掩盖问题；当前全部Hook race通过。

这是本轮首项生产修改，仅独立分发的Gopeed Hook。原发行镜像归档/ID未换：原构建145项来源中只hook/render.go变化，go list对四个实际镜像Go可执行程序的247包依赖确认均不链接Hook包，最终镜像也不包含该源码。该记录保留为“构建上下文不同、镜像实际执行来源未改”，不伪称145项仍全匹配。每轮重新编译并封存当前Hook，后续实际容器仍须匹配准确原镜像。运行时程序、引擎、UI、许可证/补丁和基础镜像未变，不重建无关阶段或用旧Hook冒充新代码。

r4正常关机/QEMU0、十项宿主一致并独立零残留；r5须使用新Hook在新客户机完成实际组合，不把本机反例修复视为整体验收。正式要求不变，无发布或提交。

### 60.5 两代真实发布已执行，代理路由就绪尚未核验

r5 `/home/nan/anas-fa-native-20261113.13vm70Uc`通过两代真实Core配置/物化/封存/激活与管理员限流准备，两个回合均核对四个原Module/Hook/Compose及准确运行image ID，原任务和新增下载检查已执行。新入口浏览器在匿名边界失败，整体153.53秒未通过；实际Traefik日志明确gopeed资源/API均404且RouterName为空，不能把404算作认证拒绝。相同日志中的原生LLNG发现200，说明不能笼统判为整个代理不可用。

先不修改生产代理或应用，补齐实际路由就绪观察：原35秒检查窗口内同时要求Docker gateway healthy、准确应用保护资源401以及原生LLNG issuer正确200，记录每次三项观察。此前只直接探测容器内部health，未证明Docker health/Traefik provider异步状态已收敛；新检查不降低匿名/跨用户断言，不把TLS握手或404视为可用，不改登录/用户启动期限。新原始观察须用于确认原因，而非凭推测认定已修好。

r5正常关机/QEMU0、十项宿主一致、独立零残留；失败和已取得的两代发布局部证据分别保留。r6在新客户机完整复验，所有原镜像与生产Hook修复保持。

### 60.6 新入口数据链路通过、严格证书核验阻止注销

r6 `/home/nan/anas-fa-native-20261113.biyh7EpS`两代真实Core发布完成，新入口浏览器通过匿名401、两人真实OIDC登录、官方UI下载、认证文件正文及跨用户拒绝。路由75次实际观察从Docker starting/应用404收敛到healthy/401，issuer始终正确；因此§60.5是Docker健康与provider异步就绪，非放开认证或修改实际路由。

剩余失败在直接IAM退出：LLNG原日志明确backchannel连接gopeed.fixture.test时certificate verify failed。测试bootstrap给应用生成独立自签证书，而原入口只把目录CA安装为内部信任，标准HTTP客户端正确拒绝该通知。整体211.67秒失败，不把前五项浏览器通过拼接为退出成功。正常关机/QEMU0、十项宿主一致，独立零残留。

修正仅为证书bootstrap：在同一新DC内部用原测试CA为带准确应用DNS及Core桥IP的CSR签发serverAuth证书，私有CA key不导出；Go端独立核对签名及应用/IAM域名。LLNG仍按原入口安装单张内部CA，代理和应用仍严格验证，浏览器继续限定准确SPKI；未设置InsecureSkipVerify、PERL SSL禁验或更短cookie时限。运行镜像、正式Module/Hook、原数据库Provider及退出实现不改变。r7须完整复验。

### 60.7 中断结果取回与原始协议证据补齐（2026-11-14）

用户继续后，先取回r7 `/home/nan/anas-fa-native-20261113.v1yCWF1w`原始成功结果：189.03秒完整PASS，15项客户机、初始浏览器8项与新入口9项均通过，原生代理观察为2次token/1次JWKS/2次backchannel。2026-11-14重新只读核对远端报告、本机副本及812份当前执行源均一致，四份准确发行归档SHA通过；前六轮失败不覆盖，全部七轮准确VM盘/密钥/进程/转发端口独立零残留且原十项宿主基线一致。该阶段是已执行轮次的独立复核，不称为当天重新运行的原生测试。

收尾证据`/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-core-release-finish-20261114-kc9cs3w6`，指针`/tmp/anas-gopeed-core-release-finish-evidence`保存当前开工字节、HEAD、工作树和新独立报告，不覆盖旧验证器输出。当前全部Gopeed和三个发行Hook包race、受管发布/选择性/只读文件边界Runner定向race、Linux vet及脚本语法重新执行通过；真实Provider契约修复仍有原版准确失败与当前拒绝反例。

额外从回收的Traefik原日志重算协议计数时发现：旧owner只保存`--tail 100`，高频UI请求已将token/JWKS和第一次注销挤出尾部，故该尾部不能独立复算原运行时计数。该观察是原始证据留存不足，不是把r7浏览器成功改称登录失败；但不能用摘要JSON冒充仍保有完整原日志。新增7行仅在当前测试读取完整实际代理日志时，写入Git外0600的release-proxy-protocol-private.log，并在外层取回；不修改产品认证/退出实现、检查标准、期限或镜像。

为使最终当前来源和完整原始证据在同一轮成立，使用新2026-11-14独立客户机重跑整条GPD-T-032，不拼接旧成功和新局部观察。源码、归档、四个正式Module及普通退出不停止引擎等原断言全部保留，仍为4096MiB新guest/512MiB宿主余量、restricted网络，无物理宿主服务或已有容器写入。最终结果与独立复算待以下小节收尾。

### 60.8 r7同场功能结果与新轮次资源准入

r7的两代真实Core发布为`20261113T160948Z-688865ee`和`20261113T161052Z-e9f94b36`。原Config/Plan/materialize/seal/Apply统一运行四个真实Module及Hook，数据库资源走原Provider；原镜像实际ID逐项核对，两代均重新检查原task和HTTP下载。用户重新进入应用时，TLS和OIDC流量实际经过原Traefik与原LLNG，而不是§57的Go代理或§59的直接Hook协调器。

| r7已实际执行的同场验证 | 观察 |
| --- | --- |
| 两代发布与管理员准备 | 原任务/六份原及发布阶段文件保持，旧部署/旧限流池不能准入，原管理员准备后才按需启动 |
| 新应用入口 | 两人通过真实AD与LLNG登录，官方新构建Flutter资源摘要与同一发行镜像匹配，匿名资源/API/文件401、跨用户拒绝、管理员配置PUT403 |
| 文件与身份 | origin-alice.bin与origin-bob.bin各151552字节，认证正文与磁盘完整内容相同，实际Samba UID/GID与0600保持 |
| 双向退出 | IAM直接退出Bob撤销其原应用会话而Alice仍可访问；Alice应用退出完成原生确认并要求重新交互登录；两引擎仍由Core观测Ready |
| 实际协议 | 原运行时读取完整Traefik日志，计数2次token、1次JWKS和2次backchannel成功；旧回收tail不足以独立复算的限制见§60.7，当前不伪称该完整原日志已找回 |
| 独立外层核对 | 客户机15项、初始浏览器8项、发布后9项均成功；原始宿主before/after十项一致，报告远端/本机SHA、四镜像归档及当时812份执行来源一致 |

补证据的新轮次准入检查发现另一台用户邮件测试VM（6144MiB）已经运行。当前Gopeed owner仍保留“发现任何其他QEMU就拒绝启动”及原内存保留，未降低保护条件、停止邮件VM或进入其目录/容器。此时Gopeed尚未创建新远端scope，当前只是Git外输入准备与本地编译；为避免误报，阻塞前检查与后续实际启动检查分别保存。预检输入另核对为真实4096MiB客户机预算，不以复制脚本中的旧2048MiB值代表实际owner准入。

新增日志留存测试的Linux编译/vet通过，全部Gopeed及Traefik/PostgreSQL/LLNG Hook race、受管发布定向race通过。运行逻辑、权限、数据目录、期限、发行镜像和真实Provider契约修复均未再改变；与r7对比当前唯一执行源码差异是测试文件内的原日志保存。新原生轮次尚未启动时不把编译通过称为复测完成。旧r7功能成功、补证据等待资源和后续结果将分别记录。

### 60.9 当前收尾状态与并行实验保护（2026-11-14）

补完整代理日志的原生重跑在资源准入阶段被阻止：nans已有用户邮件测试VM，名称anas-mail-lab-b7ea1071f2f0、6144MiB；本轮只读取QEMU存在与资源状态，未进入该实验、停止其进程或变更其目录。有限观察窗口结束后仍未空闲，启动器明确退出2并写admission-blocked.json，started=false。没有新Gopeed远端scope、磁盘、密钥、端口或待后台启动的任务；新的本机输入/编译制品为缓存，不是运行残留。

须分别表述：**原r7同一Core发行组合的功能链路已通过并经当前独立复核；本轮新增完整协议原日志留存的原生复验尚未执行。** 当前与r7源码的唯一执行差异是测试文件内7行日志保存，生产程序/Hook/镜像均未再改变。本机Linux编译/vet与已有实际功能通过不被写成这7行已经实机执行；旧tail不含全部协议事件的限制仍明确保留。

原镜像来源再次检查145项构建输入仅有独立分发的Gopeed hook/render.go变化。以当前Linux/AMD64目标重新go list检查249个依赖包，四个镜像Go可执行程序均不链接Hook；镜像实际程序/引擎/UI/补丁来源保持，当前Hook已在r7单独重编译和封存。当前源码与历史原构建上下文分别记录，不伪称所有原构建输入完全相同。

本轮完成全部Gopeed和三个发行Hook包race、真实Provider字段/撤权负例、受管发布/选择性/文件只读边界定向Runner race、Linux vet以及浏览器/guest语法。12项收尾门禁中10项通过；catalog生成/check两项被MAILMOD-T-052/061/062/085与NCT-T-001实现摘要过期阻止，未修改这些其他主题source-cases。GPD-T-032只按已审阅的7行测试证据保存更新实现摘要，要求摘要与正式需求正文保持。该摘要表示实现追踪，不表示尚未运行的新VM通过。

原生功能记录、当前只读核验、所有旧轮次回收、本轮准入阻塞及源码审阅分别保存在收尾证据根/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-core-release-finish-20261114-kc9cs3w6和新原生输入根/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bandwidth-core-release-20261114-kw9kd6t6。所有等待/启动观察均已退出，不承诺离开当前请求后自动执行。下一步是nans没有其他VM时重新执行完整GPD-T-032并从新保存的原始代理日志独立复算，再处理其他已约定验收范围。无git提交/推送、镜像发布、既有业务升级或其他实验资源修改。

### 60.10 当前请求结束时的准确状态

2026-11-14最后只读检查，nans仍有同一6144MiB邮件测试VM运行；本轮没有启动新的Gopeed VM，也没有继续等待或后台待启动的Gopeed进程。r7功能结论和原七轮零残留已独立复核，本轮新增日志留存分支仍未取得原生执行结果，不能将这项待复验写成完成。新原生输入指针`/tmp/anas-gopeed-core-release-current-evidence`可定位固定run-current和加强后的Git外验证器；真实复跑前仍需重新通过4GiB预算、十项基线和无其他QEMU检查。

本主题严格32条用例要求/实现摘要及全树结构/标记校验通过，并仅生成本主题README；调用当前testcasecatalog源码的临时入口保存在Git外scoped-catalog-invocation，仅替换package名称，不修改仓库生成器，也不认证其他主题摘要。全仓catalog的五项其他主题摘要失败仍保留，已完成的10项收尾门禁以及最终文档相关9项复核各自返回0，不能写成全仓全部通过。全部Gopeed/发行Hook race、Runner定向race、Linux编译/vet和语法检查原日志保留。

正式Gopeed与统一文件需求正文仍与本次开工字节一致。本任务的代码变更仅测试文件中7行私有原日志保存，其余为用例实现摘要、计划、双语说明及正常生成镜像；没有改生产程序、现有资源、测试阈值或应用权限。工作树同期观察到四份邮件浏览器脚本变化，它们不属于本任务写入范围，未重置、代改或签署其验收结果。`final-change-review.json`分别列出本任务变更与其他观察到的变化，当前HEAD为开工时同一提交；无自动提交、推送或发布。

### 60.11 无并行实验后的完整协议证据复验（2026-11-14）

用户继续后，nans已无QEMU。重新执行60.11秒只读稳定性检查，十项宿主基线严格一致、boot_id不变，MemAvailable13012200→13513060KiB；明确使用4096MiB新客户机加512MiB宿主保留，旧邮件实验没有被本任务停止或修改。沿用此前未启动的准确新输入根/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bandwidth-core-release-20261114-kw9kd6t6，创建新的r1，不覆盖旧2026-11-13成功/失败或上一请求的准入阻塞。

本轮收尾证据/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-protocol-completion-20261114-28z11bit，指针`/tmp/anas-gopeed-protocol-completion-evidence`。开工HEAD与工作树、相关文件完整基线均保存。与旧r7相比，除已审阅的7行测试日志留存外，目录事件组件event_journal.py/test_event_journal.py有其他任务更新；将当前完整anchor-worker刷新到本次未启动输入树，并通过其19项单元测试，不把当前源码清单配上旧复制文件。未改该组件代码或其需求。

当前14份ANAS管理/测试/Hook程序离线重编译，源清单812项；全部Gopeed包race、当前Linux vet通过。四份发行镜像仍用原准确归档：145项构建上下文只差独立分发的Gopeed Hook修复，Linux目标249个运行依赖不链接Hook，原镜像执行源保持。全仓目录开工检查已通过24主题/324项有效用例，未代改此前邮件/Nextcloud摘要；这一结果只是追踪一致性，不是执行324个用例。

新原生轮次复验同一真实Core两代发布、四Module原镜像、真实浏览器登录/下载/退出及文件身份；完整实际Traefik日志在拆除前保存0600并取回，最终由独立脚本重算token/JWKS/backchannel计数、核对实际host/router和同一发行UI摘要。源码、原始计数、宿主基线和回收须同轮通过后才关闭待复验项；当前不预报通过，不关闭证书核验或放宽超时/权限。

### 60.12 当前新轮次与完整原协议日志复算通过（2026-11-14）

新r1准确scope `/home/nan/anas-fa-native-20261114.vL1jSgXj`，实际准入MemAvailable13264204KiB，原4096MiB客户机加512MiB宿主保留。当前重编译程序/四个Hook与原准确发行镜像在同一新客户机完整执行，**TestGopeedInstalledReleaseStack 200.16秒PASS**；客户机15/15、初始浏览器8/8、正式发布后浏览器9/9通过。不是重读旧r7成功、分别组合子集或仅补一条模拟日志。

两代真实Core部署为`20261114T060845Z-b0bea3c0`和`20261114T060951Z-833d9373`，均执行原配置/Plan/物化/封存/Apply与独立管理员限流准备。四个正式Module/Hook及实际运行镜像ID相同轮核对，第二次额度变化没有重启文件Provider；原task、六份原/发布阶段文件、Home归属登记及部署者资源记录保持。旧部署和旧限流池启动仍被拒绝，root运行核验未改写资源属主。

新发布入口经过真实Traefik与LLNG/测试AD，两人使用实际发行镜像中重建的官方Flutter UI创建origin-alice.bin/origin-bob.bin。认证文件取回与实际磁盘逐字一致，各151552字节、真实Samba UID/GID及0600核验；匿名UI/API/文件、跨用户任务/文件、管理员配置直接PUT仍拒绝，浏览器不接触实例凭据。Bob直接IAM退出撤销原应用会话而Alice继续访问；Alice应用发起退出完成IAM确认，旧访问401；两个引擎在普通退出后由真实Core观测Ready。

拆除前留存的原始Traefik协议日志为**496行/419672字节**，Git外0600，远端与本机SHA一致。独立验证器不采用计数摘要作为来源，而逐行读取原日志，核对成功HTTP200、准确RequestHost及RouterName，再重算：

| 原协议路径 | 独立实际计数 | 实际目标及路由 |
| --- | ---: | --- |
| /oauth2/token | 2 | auth.fixture.test / llng@docker |
| /oauth2/jwks | 1 | auth.fixture.test / llng@docker |
| /oidc/backchannel-logout | 2 | gopeed.fixture.test / gopeed@docker |

上述计数与运行期proof逐项相同。新浏览器使用的UI摘要清单与同一原发行镜像的ui-manifest逐字相同，不能拿最初旧测试界面的摘要冒充。完整日志私密字段不写入计划或终端，仅保留受限协议行摘要、文件SHA和验证结果。至此§60.7—60.10新增的7行日志保存分支已经真实执行，旧tail不足独立复算的当前待复验缺口关闭；旧r7记录仍保持其历史留存边界。

### 60.13 同轮宿主保护、源码与制品

本次正常关机、QEMU退出0、无强制quit及cleanup_errors，probe_passed/cleanup_passed均true。十项nans物理宿主基线全部一致，独立确认准确scope内VM磁盘/密钥/owner/QEMU进程及所有转发监听零残留；Mac本次18444/18445/18449监听亦全部关闭。不修改任何现有业务容器、宿主Docker/网络/DNS/信任或其他实验，ln/finance未开展新测试。私有工具缓存、输入和原日志继续保留，不把它们称为运行残留，也不声称已上传共享耐久归档。

最终独立核验812份执行源与当前源码一致、四份发行归档SHA正确，原始before/after与比较摘要相符，完整代理日志远端/本机相同。另核对当前anchor-worker的10份复制文件与其实际运行输入逐一匹配，当前目录事件19项测试通过；该组件更新来自其他任务，本轮只刷新测试输入，未修改其实现。当前所有Gopeed包race、Linux vet及共享构建/Contract/脚本语法检查通过。

| 当前r1制品/证据 | SHA-256 |
| --- | --- |
| 完整输入 | `a5472acd5200df67aa29fb4473ecaca378c78434db6dd458579a6975264a5813` |
| 当前Runner | `4c1fd76abcff01f86d4bc96c403dba0286f2fbd3036c64151550742b935ea199` |
| 当前独立Gopeed Hook | `d0f1c5f6784bbdb89d3e9f22214b7c04750fe2e3bd33d5c8a1332d583442c4a2` |
| 完整原生日志 | `ddd74f008877407ed570facb40dd1867a1835b5c95ed5fb5fb5d9072d1d3e794` |
| 同场发布与应用结果 | `3f68f427ebc49b1a2b5f75d0e2d47cd323a6944f20511f617e60e3d0a04965ec` |
| 独立复算的原代理日志（私密） | `1b2687a74724a099eb6ff2ba7c5ca0f484b21daf4a570e9bea345c6fab574b1c` |
| 正式入口浏览器结果 | `920b738b5f20c1e1a55868d33d7a8adf6cea8fe5b91272c776bfe13d44b0cbcb` |

准确运行输入及报告位于/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bandwidth-core-release-20261114-kw9kd6t6，当前收尾/独立复制/回归报告位于/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-protocol-completion-20261114-28z11bit，指针`/tmp/anas-gopeed-protocol-completion-evidence`。`r1-independent-verification.json`、`r1-independent-protocol.json`、`r1-independent-cleanup.log`、`executed-input-crosscheck.json`及`private-evidence-and-local-cleanup.json`分别保存完整功能、原协议复算、回收、源码输入和私密权限证据。

本次关闭的是同一Core原发行四Module发布后登录/下载/取回/双向退出及原始证据留存场景。目录/证书bootstrap和Core loopback服务地址适配仍明确保留；完整新平台安装、ARM64、Casdoor、目录事件撤权传播、Gopeed公共Downloads、正数硬配额和完整备份恢复不得由本轮推导完成。原§58构建时IPv6宿主变化失败也不回写。正式需求0/54与文件0/30未批量签署，不新增旧版本兼容、常驻服务或宽权限。无镜像发布、既有业务部署、提交或推送。

### 60.14 当前完整协议留存复验收尾

本轮12项最终门禁全部退出0：共享构建输入、全仓用例目录生成/check、Module生成/check、Contract check、需求覆盖/状态、计划/文档状态、文档站点构建及git diff --check。全仓24主题/324 active用例是追踪一致性检查，不能表述为本轮运行324项原生用例；此前邮件/Nextcloud摘要阻塞已由其他工作消除，本任务未修改其他主题用例记录。原生、单元/race、静态及文档结果分别保存在当前证据根，失败历史不回写。

文档生成后再次核对812份执行相关文件全部匹配成功r1。Gopeed及统一文件正式要求正文与本次开工字节一致，本次仓库变更仅计划/双语说明和正常生成镜像；7行完整代理日志留存代码已在上轮写好，本轮实际执行验证，没有新增生产修补。目录事件组件的其他任务更新只刷新到隔离输入并通过19项测试，未改其实现。

最后只读检查nans无QEMU，本次本机owner/转发进程均退出；准确新VM盘/密钥/监听已经独立核验零残留，无待运行任务。当前“同一真实Core两代原发行组合＋浏览器数据/退出链路＋完整协议原日志独立复算”场景闭环。下一项推进Gopeed公共Downloads目标本身的授权写入与跨用户协作流程，保留已完成Provider/SMB四组合证据但不把它当作Gopeed实际写入通过。正数硬配额、目录撤权传播和完整恢复等原待验要求仍保留，无自动提交/推送、镜像发布或既有业务部署。

## 61. 原Gopeed引擎对公共Downloads的创建与协作实测（2026-11-14）

用户继续§60下一步。先核对正式samba-fs-file-access D1/D2/D3与当前代码：Provider/SMB/通用Consumer四组合已通过，但Gopeed正式Hook仍只声明personal /downloads，不能从该历史结果推导公共任务可用。本批优先验证实际发行引擎的共享文件创建/未完成可见性/完成ACL/跨写入者协作/只读拒绝，再据结果推进Module目标选择；不提前新增未验证的Hook字段或把个人硬配额套给共享目录。

新GPD-T-033复用原真实Samba矩阵，在每个独立分享根完成原Provider、SMB、通用Consumer全部原断言后，追加实际原Gopeed发行镜像的HTTP写入。真实binding仍由LDAPS/Winbind及生产ensure返回，消费者只挂准确/shared用途，生产file-access-prepare准备私有state/config/IPC，生产file-access-guard核对UID/组/对象/RO后执行真实Gopeed。引擎network=none，唯一源是同容器内固定loopback测试进程；原Unix API由隔离fixture控制，不等同正式Hook双目标选择、Web登录或hostd网络准入。

四种配置为all_rw/all_read_group_write与Guest No/Yes。Alice实际写入一个受控分段HTTP响应，未完成阶段由SMB读取前缀；完整内容、真实UID、setgid继承组及ACL保留独立核对，获准写入者对实际引擎文件覆盖/改名/删除。Bob的真实引擎在all_rw应可写，在受限模式只能使用Provider批准的只读挂载并明确失败；状态/配置不进入公共目录。SMB访客仅依原No/Yes读规则且始终不可写；此处不把SMB guest变成Web匿名。

证据根/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-public-downloads-20261114-u_u8w2ap，指针`/tmp/anas-gopeed-public-downloads-evidence`，保存开工HEAD/工作树/源码，不改既有业务或旧失败记录。沿用§56最终shared owner的原2GiB新guest和512MiB宿主保留、十项基线、无其他QEMU准入及独立回收，当前测试和Provider重新离线编译。Gopeed使用§58原Dockerfile已构建的准确镜像7b964bef...及其归档SHA核对，不下载或漂移版本、不复制测试假引擎。当前阶段尚未实机通过；若创建mode或完成行为收窄继承权限，必须保留失败而非测试后chmod修补。

范围不包含BT多文件/断点恢复、public任务UI选择、正式Core双用途发布、共享模式迁移/组撤销或全套备份。已有要求不缩小；这些剩余项保持待执行，而不是以新增测试存在宣布完整公共接入完成。无生产代码修改、依赖新增、镜像发布、提交或推送。

### 61.1 原发行引擎四组合HTTP与协作实际通过

nans预检60.11秒严格十项基线一致，无其他QEMU，原2048MiB客户机加512MiB宿主保留；实际启动MemAvailable13265500KiB。新scope `/home/nan/anas-fa-native-20261114.1acMwc2o`，完整`TestGopeedInstalledSharedDownloads` **106.93秒PASS**，不是单元测试跳过或复制先前通用Consumer结果。本轮8项外层检查、当前88份执行源、原发行归档以及独立宿主/回收核验全部通过。

每个组合先运行未删除判据的原Provider/SMB/通用Consumer矩阵，再创建两个非root真实Gopeed实例。绑定由本次真实AD/Winbind/Provider返回，原file-access-prepare管理窄范围私有状态与配置，原file-access-guard实际验证身份及/shared只读标志后才exec原引擎。只测试该明确公共用途，未挂整个userdata/Home/共享根；固定loopback源与native Unix API是显式测试接线，不等于正式Gopeed控制面的公共选择或hostd资源准入。

| 模式 | 实际引擎与共享观察 |
| --- | --- |
| all_rw / Guest No | Alice与Bob均完成真实HTTP下载；Bob及授权写入者可协作；SMB访客不可读也不可写 |
| all_rw / Guest Yes | 两引擎均可写；SMB访客可读取真实引擎文件但覆盖被拒绝 |
| all_read_group_write / Guest No | Alice经真实写入组授权完成下载，普通Bob可读，原Gopeed在RO绑定写入报error且无文件；访客不准入 |
| all_read_group_write / Guest Yes | 写入组/文件管理员可写，Bob只读且原引擎不能写；访客仅能读取实际公共文件 |

四次Alice下载在收到65536字节后，固定源保持响应未完成；原task未done，Bob通过真实SMB读取同一实际文件，前缀逐字一致。源释放后每份完整753664字节，SHA `953acf81d3342984dd9a31e2f124a8144b61cd2ec1a3977c47ae2c34310e571b`，真实属主为Alice UID，组继承实际共享父目录setgid组，访问ACL存在且无执行/others位。两种all_rw中Bob另有同内容完整任务；受限两种中其同源任务报error且目标不存在。

对每份实际Gopeed输出，普通Bob按模式尝试覆盖，jane doe（写入组）覆盖成功，o_brien（文件管理员）改名成功，Alice删除改名后对象成功；No/Yes访客读取按原策略且两种均不能写。没有在下载后chown/chmod或setfacl补救，也没有替换为os.WriteFile模拟下载。两引擎各自state仍0700、任务库与配置不放共享目录，正常停止后PID0；原共享目录名由Provider实际配置得到，不硬编码Share。

结果表明当前原引擎的本次HTTP创建/完成路径能保留基础协作ACL，无需新增引擎补丁或递归权限修复。不能从它推导BT、恶意torrent、公共任务UI、正式Hook双目标声明、共享模式/组迁移或完整恢复全部满足；本批的下一步仍须正式接线并分别测试这些行为。

### 61.2 来源、宿主与测试范围

准确镜像为原发行`sha256:7b964befedfd21f04e0a2bc7c0612bda55c5c8646e9a0db509d2065affe4bec1`，归档SHA `0c6032afb36476b0f56c7cbf60613a321df5be4b194aba6fb4ba5a5382bb1e0b`；guest加载前后校验，未改标签指向或导入假引擎。重新离线编译当前Samba Provider和测试程序，现有四模式内核准入与拒绝矩阵同轮通过。独立脚本核对四条准确mode/guest原生PASS内容、对应正文长度/SHA、完整原始宿主before/after与所有报告远端/本机摘要；文件内容和SMB操作由guest实测断言，未伪称VM已回收后还能重新读其磁盘文件。

正常关机、QEMU0、无forced quit和cleanup_errors，probe_passed/cleanup_passed均true。十项nans物理宿主基线完全一致；独立确认准确scope内VM盘/密钥、owner/QEMU进程和SSH端口零残留。既有容器、网络/卷、Docker服务/配置、安全规则及IPv4/IPv6路由未改变。缓存、输入与原始日志保留在本机及准确scope，不是运行残留，不声称共享耐久归档；ln/finance未试验。

| 当前r1制品/证据 | SHA-256 |
| --- | --- |
| 完整输入 | `fa3772ee5b8b678e9abe8a38830ec7b9a46f4ba9d71a653bb32990c4b843ce6d` |
| 实际Samba/Gopeed矩阵日志 | `d1ced825cf5608f1d0e77a8a404031997ced818b9714f4a80c6f596074897919` |
| 当前共享测试二进制 | `1ecad71ab108d361b92add5dfa1880bd3f34c29493d9b0d401c6b1d2ac1c5b7a` |
| 当前Samba Provider CLI | `98c75be1b7da609973c944d97976d022830112019eefa1609283369093509a4b` |
| 功能结果 | `1ec53df8d554f4e1bba0830f75b99bfae55c92b3bf99ae2283f7b715e4997bb0` |

当前新增是GPD-T-033真实引擎文件行为测试及复用原矩阵的回调，不修改生产Hook、Gopeed、Provider或统一文件接口，不新建权限同步层或默认公开私人文件。正式需求正文不变；功能范围和当前源码与证据记录，不把该有限通过批量签为0/54和0/30矩阵完成。无镜像发布、现有业务升级、git提交或推送。

### 61.3 本批回归与收尾

本轮Provider/统一file_access全包race、Gopeed Hook race、Linux vet、guest脚本语法通过。12项最终门禁全部退出0：共享构建、用例目录生成/check、Module生成/check、Contract check、需求覆盖/状态、计划/文档状态、文档站点构建和git diff --check。全仓24主题/325 active用例是目录追踪检查，不是重跑325项实机用例。

新GPD-T-033要求摘要据既有021/022/023/054生成，正式需求正文不变；原FILEACCESS-T-032仅在完整审阅新增测试回调后更新实现摘要，原SMB/内核/通用Consumer的权限与拒绝断言未删除。回调只在新Gopeed专门父用例调用，原TestSambaInstalledSharedMatrix继续传nil；其余历史行为不变。所有执行源88项在文档生成后与r1一致，原发行镜像归档/ID和当前Provider程序摘要保持。

最后只读检查nans无QEMU、本机无本次owner进程；新scope独立回收结果已经验证，未留下未来待运行任务。目录与工具缓存/证据保留，当前测试不接触宿主用户文件或业务容器。源码/基线、独立证据、回归及12项门禁分别保存于r1-source-sha256.json、r1-independent-summary.json、r1-independent-cleanup.log、regressions.json、final-gates.json、final-change-review.json。

当前“原Gopeed引擎＋真实Provider/SMB四组合的HTTP公共文件行为”测试闭环，不等于公共Downloads正式接入已交付。下一步把明确的公共用途授权纳入正式Hook/冻结投影及目标选择，保留本批ACL与只读基线，随后验证BT公共创建/完成。不得为了易接入默认扩大所有人的共享权限、取消readonly或将个人quota当公共限额。没有修改生产程序、提交/推送、镜像发布或既有业务部署。

## 62. 正式公共目标接线与HTTP/BT验收（2026-11-14）

用户要求继续并完成公共接入测试，沿用已确认D1/D2/D3，不另建共享服务或权限同步数据库。本轮在users记录中增加可选shared_downloads授权，省略/none不挂公共目录，read_only/read_write分别请求Provider相同上限；仍只接受原稳定anchor。Hook按固定个人/downloads与公共/shared-downloads用途生成独立资源，真实Provider拒绝超权而非悄悄降级。共享名称和宿主路径仍完全由Provider解析，不接收浏览器/管理员自填宿主路径，不自动开启全员共享。

个人Downloads始终是默认目标和唯一个人quota目标。公共目录进入同一只读冻结配置的native whiteDownloadDirs；原官方UI可以选择固定容器目录。控制面启动严格核对完整的个人/公共receipt集合、准确actor/目标/模式/部署/控制面UID，不能以“有两条有效receipt”代替准确声明。本人GET /_anas/targets只返回容器侧用途/访问模式，不唤醒实例或透露真实宿主路径。单任务/批量创建的保存目录经当前授权预校验，未知/只读目标和非规范路径在唤醒前拒绝；内核RO及原引擎白名单继续是实际IO边界。

公共目录可能在另一文件系统，不能只检查个人空闲空间。本轮扩展原guard（不新增循环/服务）在原有周期核对所有已冻结的可写用途，空间不足或观察失败暂停整个实例；hostd准备/启动空间读回同样包含所有RW绑定，个人quota仍只绑定/downloads。独立16MiB tmpfs反例将填充公共卷而保持个人卷空闲，实际PID1 guard必须停止原写入并在释放空间后恢复。

新增GPD-T-034覆盖显式授权、准确Hook/Provider双用途、冻结配置/声明、只读拒绝、个人身份及quota不混用；GPD-T-035使用真实BT握手/请求/分块传输而非HTTP webseed，冻结第一块观察part文件，完成后核对同inode/ACL/正文及真实SMB跨写入者协作。四种分享组合均使用新初始化根，不把ACL模式迁移当ensure。HTTP仍由原引擎实际下载，默认/显式个人与公共目标分别核对。

本机当前全Gopeed、runtimeguard、hostaction、Provider及fileaccess包race通过，Linux测试编译/脚本语法通过。实机阶段使用nans新2GiB客户机+512MiB宿主保留、十项基线和无其他QEMU准入；准确原发行引擎/文件准备与当前独立Hook/guard执行程序分开记录。该矩阵的固定native API/根启动证明不是完整Core/Web联装，不把尚未执行的后续组合预报通过。证据根/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-public-integration-20261114-r99c8tqk，指针/tmp/anas-gopeed-public-integration-evidence，所有源码基线/输入/日志保存在Git外。无既有宿主Docker/网络/目录改动，未提交或推送。

### 62.1 初轮共享测试身份前置错误

新r1 `/home/nan/anas-fa-native-20261114.ghciw0f9`先通过两独立tmpfs的共享低水位实测：个人卷仍足够，公共卷低水位触发原guard停止写入，释放空间后恢复。随后原通用共享内核矩阵失败，分别观察到附加组不匹配和实际删除权限错误，尚未进入Hook/BT父用例。完整轮次失败保留，正常关机/QEMU0、十项宿主一致并独立零残留。

根因在旧测试身份模拟：多线程Go测试进程进入namespace/chroot后调用unix.Setgroups/Setgid/Setuid，不能代表容器在exec前给全部线程设置同一真实身份。修正仅在该隔离测试根绑定当前静态probe，以syscall.Credential在exec前设置准确UID/GID/附加组；新进程先通过原VerifySelf再进行原文件读写。保留只读、ACL和拒绝判据，不修改生产身份检查或额外授予组。r2重新编译当前测试和Hook，在全新客户机完整执行。

### 62.2 中断结果恢复与BT创建权限的准确缺陷

继续执行时，先核对此前r2/r3完整报告，保留所有失败。原r2通用Consumer子进程在exec路径仍遇到permission denied；后续修正只在当前单次测试根内绑定静态probe并采用exec前统一身份，未修改VerifySelf或ACL拒绝条件。r3在新scope `/home/nan/anas-fa-native-20261114.qRG8kbA3`已通过四种正式Hook/双目标HTTP及共享低水位，但BT的all_rw/No和all_rw/Yes在普通Bob覆盖实际完成文件时返回NT_STATUS_ACCESS_DENIED，受限模式因本就不允许Bob写入而未暴露该缺陷。完整r3仍失败，不把其HTTP通过改写为整个公共接入完成。

准确根因是固定torrent依赖storage/perms.go使用filePerm0644/dirPerm0755，创建mode收窄父目录default ACL的有效写权限；此前0002补丁只保留“完成后不chmod”，不能弥补创建时已经收窄的mask。新增0006-inherit-public-creation-acl.patch只把新对象创建请求改为0666/0777，让原Provider核验的父目录ACL决定共享权限；原Gopeed进程固定0077 umask继续使无default ACL的私人对象为0600/0700。没有对既有文件chmod/chown，不为只读数据自动补权。prepare-bt-storage校验原依赖版本及perms.go等原始SHA，复制到隔离构建树后零fuzz应用0002/0006，不改共享Go缓存。

此前中断前虽已写好该补丁，尚未构建并完整实测当前引擎。此次从固定commit a5cd53f94c18ac65add684b1113fa5f0b47cc4da的干净git archive重新应用0001/0003/0004/0005和准确torrent依赖补丁，使用固定Go1.26.10离线构建。先前原镜像的官方UI导出r1/r2失败、r3成功分别保留；本次核对成功归档SHA和770份完整UI文件逐字一致，不用空白页或重新生成不同UI冒充。其旧三台VM与主测试旧三台VM均重新独立核对零残留和十项基线一致。

新证据根/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-public-completion-20261114-h_dzi9nm，指针`/tmp/anas-gopeed-public-completion-evidence`。当前引擎binary SHA `df4db8e67495aa6b2b25569357cbc5257185b6155c0b7ef221ee3b3ded3e4323`，保留上游归档、应用补丁的完整输出、官方UI来源与二进制/输入摘要。本轮使用原release镜像外壳中的文件准备/guard，加只读挂载当前独立Hook/engine-guard/Gopeed程序；这不是新完整发行镜像已经重新打包，不能再称所有执行程序都是旧release字节。

### 62.3 当前正式Hook与HTTP/BT公共四组合实机通过

nans重新60.11秒只读观察十项宿主一致、无其他QEMU，原2048MiB客户机加512MiB宿主保留。全新scope `/home/nan/anas-fa-native-20261114.mkSCKkc8`的当前r1完整通过：TestGopeedInstalledHookSharedDownloads为127.85秒，TestGopeedInstalledSharedBTDownloads为106.16秒，原独立低水位、内核矩阵和权限拒绝矩阵均同轮执行。外层12项检查和独立复核全部true；不是把旧r3部分结果与新单一模式拼接。

| 当前同轮判据 | 实际结果 |
| --- | --- |
| 正式显式授权 | 当前非root Hook calculate/render_env/runtime_restore生成个人/downloads及明确授权的/shared-downloads；scope/actor/目标/读写/部署准确冻结，原Provider逐份ensure并返回实际AD/Winbind身份 |
| 四组合HTTP | all_rw与all_read_group_write分别×Guest No/Yes，两个普通用户分别写个人和公共目标；获准者完成753664字节，普通只读公共目标原引擎报error且无文件；私人文件0600 |
| 个人BT回归 | 四组合两名用户均在本人Downloads完成524288字节BT，实际UID与0600保持；Linux普通用户另调用真实存储库新建私人目录/文件验证0700/0600 |
| 公共BT传输 | 四种模式均完成真实infohash握手/请求/piece传输，先保持第一块时观察原part实际数据和未完成状态，放行后完整524288字节且SHA c4b04998b4094a59af5508ae93231984788059b9077a668ec823c7bfa552d063 |
| BT完成权限 | part与成品为同inode、同mode与ACL，实际Samba UID保持；all_rw普通Bob可覆盖，受限模式Bob覆盖拒绝；写入组可覆盖、文件管理员可改名、授权人员可删除；访客读由No/Yes决定且始终不可写 |
| 双用途低水位 | 独立两个16MiB tmpfs，仅公共卷不足而个人卷足够，原PID1 guard仍停止全部负载写入；释放公共空间后恢复，原撤销与错误证明反例继续执行 |
| 配额与边界 | 个人配额FileTarget仍只有/downloads，不把公共容量计入本人qgroup；两份真实receipt逐项校验，未知路径/越界/native白名单拒绝，私有state/config/IPC不混入userdata |

当前完整四组合BT实际证明0006修复了旧all_rw协作失败；不以测试后chmod、临时给Bob加写入组、放宽mask/只读或改用HTTP webseed实现。原share名字由Provider配置取回，固定/shared-downloads只是消费者容器侧目标，不是宿主路径或硬编码Share。

### 62.4 已认证请求的目标边界及原创建规则回归

新增TestGatewaySharedTargetsRejectBeforeWake把已有签名会话中间件、目标授权、生命周期和真实Unix HTTP代理连起来，runtime和OIDC签发仍明确为测试替身。none/RO/RW三种授权均实际核对：匿名不能枚举；本人/_anas/targets返回准确容器目标和no-store，不读取宿主路径/凭据；伪造anchor参数或头不能切换他人；查询/修改目标和被拒绝的resolve、单任务、批量、PATCH请求均没有调用start或Unix后端；获准任务只唤醒本人并转发至本人socket。该race测试通过，不称为完整浏览器或真实hostd网络验收。

新创建私有权限测试同时在Mac race和Linux普通UID1000执行真实patched torrent storage API；已有0600对象完成升格保持同inode和mode，已有0400对象写入仍明确拒绝且原内容/权限不变。所有Gopeed、runtimeguard、fileaccess、Samba Provider及hostaction包race、Linux vet、共享构建与脚本语法均通过。测试源码/命令和结果分别保存在current-regressions.json、engine-checks.json、signed-gateway-targets-race.log，不能用其中单元结果替代§62.3实机。

### 62.5 独立证据、回收和当前范围

当前r1正常关机、QEMU0、无forced quit/cleanup_errors，probe与cleanup均通过。原始before/after十项物理宿主基线严格一致，独立核对报告和完整日志远端/本机SHA、准确scope的VM盘/密钥/owner进程/SSH监听零残留；既有nans容器、网络、卷、Docker服务/配置、安全规则不变，未操作ln/finance。缓存/原始失败/构建输入保留，不当作运行残留或已上传耐久归档。

287份当前本仓执行源、当前引擎二进制和六份补丁均匹配；上游原commit、准确torrent依赖校验、原官方UI770份文件另有独立构建来源。current-engine-proof.json明确原镜像与当前程序的区别，verify-public.py独立核对四条Hook及四条BT准确模式/字节/SHA和父用例成功，不从子用例数量猜测整轮成功。VM回收后文件正文/ACL事实依据完整原实测断言，不伪称还能重新读取已销毁客户机磁盘。

| 当前r1证据 | SHA-256 |
| --- | --- |
| 完整输入 | `fdc41fc6e11a29f3a6c4853df49e82ec77e0a3cb54087210c86c59f2af9cf911` |
| 当前补丁引擎 | `df4db8e67495aa6b2b25569357cbc5257185b6155c0b7ef221ee3b3ded3e4323` |
| 当前正式Hook | `717b47038dd0f22b86449407dbf9f47c3b99fac97a671aa39555d887d0747045` |
| 当前engine guard | `efc98152c9a3e60122ca76900312e7210133914de5d19023980127d9f324d635` |
| 完整原生矩阵日志 | `5b167619b7f30ad8aaa032b23f98af76d37210279688f438c3a2f427879f94ac` |
| 功能与退出观察 | `e0821235e67fb1ca8ca49e0e9d6b4ebdfd6543b95b1c93124965874e4ed8ba4c` |

本批“显式公共授权/冻结双用途Hook、认证目标边界、HTTP/普通单文件BT四组合及独立低水位”已完成。范围仍不包含把更新后的controller/guard/engine打入完整发行镜像后的Core/浏览器联装，也未运行公共magnet/多文件/断点、共享模式迁移/组撤销、正数硬配额和完整恢复；原正式要求不删减或批量签署。当前单任务保存根只接受准确/downloads或已授权/shared-downloads，不把任意子目录/宿主路径作为另一个可选根。无自动提交/推送、镜像发布或既有业务部署。

### 62.6 当前请求恢复与正式浏览器接线（2026-11-14）

用户要求继续并完成测试。先在不修改历史证据的前提下重新核对§62.3当前r1：四种正式Hook/HTTP和四种真实BT结果、两卷低水位、287份执行源、当前引擎/补丁摘要、旧scope宿主保护与零残留全部通过。该结论仍是原native API矩阵，不当作浏览器/Core组合。当前Gopeed/guard/hostaction/fileaccess/Provider race、Linux编译/vet和脚本语法重新通过。

本次开工证据/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-public-final-20261114-vwo2kzus，指针/tmp/anas-gopeed-public-final-evidence。已有未执行的GPD-T-036接线继续完成：真实Core发布两代，Alice明确公共RW、Bob公共RO，官方创建页选择/shared-downloads，同时验证readonly请求拒绝、任务隔离和双向退出。原目录/证书bootstrap与Core服务地址适配保留，不另建权限服务。

为不把旧controller/guard/engine字节算作新功能，客户机内在未启动、无挂载的原镜像容器对象中放入当前五个程序及同一已核验官方UI构建的修补引擎，保留准确基础image ID与派生ID、逐程序SHA和完整补丁许可证记录；然后通过正式Hook声明启动。此为明确的测试派生镜像，不冒称原Dockerfile/Flutter全流程已重建，不发布镜像。全部派生及Docker操作只在新客户机，物理nans不改容器或网络。

当前新输入根/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bandwidth-core-release-public-20261114-e5angmwr，指针/tmp/anas-gopeed-public-browser-evidence，4GiB新客户机加512MiB保留、无其他QEMU、十项宿主基线及独立回收维持。完整正负判据待同轮实际通过后收尾；不因代码可编译或已有native矩阵成功提前判GPD-T-036通过。

### 62.7 首次完整浏览器组合失败与准确诊断

新浏览器r1在/home/nan/anas-fa-native-20261114.fMAvg2Hl完成当前运行镜像派生、真实AD/LLNG及原Core准备，但初始官方页面尚未显示，父用例55.19秒失败；未进入最终公共任务选择。原浏览器记录official-ui断言失败，无API失败条目；当前不能据此判为公共写入错误或擅改权限。旧HTTP/BT四组合通过仍独立保留，不拼接为本轮通过。

只补充固定布尔页面状态，以及失败前经原服务API读取两实例state/prepared/ready/problem和准确引擎私有日志；不重试start、不放宽超时或修改认证。原r1正常关机、QEMU0，十项宿主一致，独立VM盘/密钥/进程/监听零残留。r2在新客户机复验并保留准确失败原因。

目录追踪发现0006为生产补丁，不是独立可执行测试；将其从GPD-T-035 implementation.files移出，保留原生BT测试和private-creation_test.go.in及全部原ACL断言，补丁摘要仍在独立engine-proof强制核对。为真实共用的发布测试补齐GPD-T-036标记，不改生成器或降低追踪验证。

### 62.8 初始个人绑定准入失败定位

r2 /home/nan/anas-fa-native-20261114.KoMV0SF4再次在初始页面失败，52.20秒；两引擎仍created、无引擎日志，故不是公共任务写后ACL错误。r3 /home/nan/anas-fa-native-20261114.zU7cB5s1通过只转发固定Core服务路径且严格核验同一证书的loopback观察器取得原响应：inspect成功，start准确412/managed_instance_file_access_invalid，53.38秒父测试失败。没有改写Core响应、放行权限或自动重放start。

两轮正常关机/QEMU0、十项宿主一致并独立零残留。继续在失败路径只读核对原冻结runtime projection与当前Provider返回，原始身份/路径诊断只写Git外0600，终端仅报告固定分类。该初始阶段尚未正式双用途发布，不将native矩阵成功合并为当前浏览器通过。四个生产文件系统/身份检查不放宽。

另修正Git外owner的lab.json内旧2048MiB展示值为4096MiB；实际QEMU参数一直为-m 4096且准入也一直按4096+512，不属于扩大测试资源或追改旧报告。新轮次保留准确参数/前后基线，旧三个轮次按原记录保留。

### 62.9 原生文件身份保护正确拒绝了过早的fixture快照

r4的只读核对显示两个Provider inspect均成功，冻结值与当前值只有identity.groups变化：Alice从[10513,11110,11111]变为[3001,10513,11110,11111]，Bob从[10513,11111]变为[3001,10513,11111]，目录对象/ACL/UID/GID和其他返回字段均相同。这是测试等待仅检查wbinfo --check-secret，公共分支中的fix_perm初始化及smbd启动仍在其后；Core正确拒绝实际身份组不一致，不能从比较中忽略该附加组。

本轮只修改waitGopeedADMember的公共fixture分支：仍在原65秒上限内，除域信任外等待原ready标志、真实smbd ping以及两人的BUILTIN Users组映射往返和实际成员组包含关系，再冻结原Provider观察；使用真实SID到GID解析，不硬编码3001，不把用户加入新组、不回写receipt、不改生产身份/权限检查。仓库已有Winbind反例同样覆盖S-1-5-32-545映射3001的情形。此等待只在新客户机的测试初始化执行，不新增生产权限轮询。

前四轮功能失败原样保留，均正常关机、原十项宿主基线相同且独立零残留；r5用当前源码新客户机完整复验，不能以根因推导通过。

### 62.10 完整浏览器通过后的归属记录断言修正

r5 /home/nan/anas-fa-native-20261114.rQjN4Vh7修正初始化就绪后，初始浏览器8项、正式两代发布及新入口13项全部实际通过，包括官方UI明确选择公共目录、Alice真实文件、Bob只读resolve/create403且任务集合不变、跨用户私有任务拒绝和两类真实退出。但是最终归属记录检查失败，父测试224.53秒整体仍不通过，禁止用13项局部成功代替最终结果。

准确原因来自原Provider现有设计：个人Home与公共用途记录共存在root0600的homes.json。首代正式授权公共Downloads，原EnsureShared合法追加一个shares.CollectiveDownloads记录并原子更换这个文件；旧个人专用测试把整个文件跨首个公共开通必须逐字/inode不变作为断言，因此拒绝了合法授权变更。没有发现生产代码篡改旧Home记录的证据，不修改Provider存储或去掉归属保护。

新检查只允许首个公共prepare按批准意图追加准确共享根与Downloads对象：所有原version/homes字段逐字相同、唯一共享名、当前真实域/写入组、实际根和用途device/inode、无pending，任何其他变化均失败。首个合法追加后重新固定完整journal的inode/字节，后续运行、第二次额度更新和浏览器操作仍执行原来的完整不变断言。新增8类负例明确拒绝Home改写、额外字段/共享、域/组错误、根/用途替换和未完成pending，不把“允许授权追加”变成忽略归属变化。

r5原失败保持，正常关机、十项宿主基线一致且独立零残留。r6用当前检查在新客户机从头完整执行；原镜像/身份/ACL/下载/权限/退出检查与期限不变。

### 62.11 正式公共目标Core/浏览器全链路当前通过

r6新scope /home/nan/anas-fa-native-20261114.V9NT0iGV完成当前源码的完整GPD-T-036，**TestGopeedInstalledPublicTargets 221.33秒PASS**，客户机16/16、初始浏览器8/8、新入口13/13及独立验证全部通过。前五轮原失败保留：前四轮定位fixture在smbd完整身份就绪前冻结组集合，第五轮浏览器成功但发现首个共享授权追加journal的测试断言不适用；没有把局部结果拼成r6成功，r6从新AD/成员机到两代发布、浏览器和完整收尾同轮执行。

两代真实部署`20261114T100422Z-e5d4edac`、`20261114T100536Z-f0b6ed99`，经原Config/Plan/物化/封存/Apply与原管理员限流prepare。正式Hook生成同一用户的个人与明确授权公共file_access意图，所有receipt/组/挂载按原Provider和hostd验证；四个实际Module/Hook及运行image ID在每代核对。第二次额度变化不重启文件Provider，旧部署和旧池拒绝，原task及6份原/发布阶段个人文件保持。

| 当前正式入口检查 | 实测结果 |
| --- | --- |
| 本人目标及授权 | 已认证/_anas/targets准确返回本人personal RW和shared Alice RW/Bob RO；原默认downloadDir仍/downloads，普通用户PUT授权拒绝 |
| 官方页面公共选择 | Alice在未修改的官方Flutter创建页面填/shared-downloads，真实HTTP完成browser-public-alice.bin，共151552字节；认证取回与磁盘正文逐字相同，属主为实际Samba本人，组继承公共父目录，无其他人或执行权限 |
| 公共只读 | Bob直接resolve及create公共任务均403，前后原任务集合一致；不能依靠UI隐藏或挂载RW来代替服务端和内核边界 |
| 任务隔离 | 公共文件可按共享策略协作，不开放Alice的私有task和后端API给Bob；匿名资源/API/文件401、原生管理员配置PUT403、浏览器无实例凭据 |
| 原任务与私人文件 | 初始及两代个人下载继续可读，原对象/UID/GID/0600及状态保留；个人配额目标仍/downloads，不套用给公共目录 |
| 归属记录 | 首个共享prepare仅追加准确CollectiveDownloads/Downloads对象，旧version/homes逐字不变；随后两代运行及rate-only更新中完整journal inode/字节和root0600保持，8类篡改负例通过 |
| 实际退出 | 真实Traefik/LLNG/测试AD，直接IAM退出Bob撤销旧应用访问而Alice正常；应用退出后重新要求原生IAM登录，两引擎在普通退出后实际Ready |

完整原始Traefik日志Git外0600保存并取回；独立逐行核对HTTP200、准确Host与Router，重算token=2、JWKS=1、backchannel=2，和运行proof一致。原浏览器UI清单与同一固定原发行UI逐项一致，不以预签token、手工创建任务或不同轮次文件替代实际浏览器输入和原生签名通知。

### 62.12 执行来源、镜像边界与独立回收

本轮运行组合为当前5个ANAS/引擎程序、当前正式Gopeed Hook和原UI的**明确测试派生镜像**，image sha256:d9fccb4cc0b20e8a673f125465308bcfaaf8d4d635e6654dc78dbdf9efcb0c71；基础原Gopeed image sha256:7b964befedfd21f04e0a2bc7c0612bda55c5c8646e9a0db509d2065affe4bec1。独立核对5个运行程序SHA，其中固定0001—0006修补引擎为df4db8e67495aa6b2b25569357cbc5257185b6155c0b7ef221ee3b3ded3e4323，补丁许可证记录同步放入image，原UI不改；原Traefik/LLNG/PostgreSQL归档和运行制品分别核验。派生构造只对新guest中未启动、无挂载容器作文件复制和commit，不发布或覆盖物理宿主镜像；本记录不是原Dockerfile/Flutter完整发行重建证明。

826份当前Core/浏览器执行来源与实际输入一致，独立协议复算、完整日志远端本机SHA、Home追加边界及后续完整不变、原始before/after十项宿主基线全部通过。r1—r6各自正常关机/QEMU0，六个准确scope的VM盘/密钥/owner进程/转发端口逐一独立零残留；Mac18444/18445/18449无遗留。本任务没有修改既有容器/网络/DNS/账号或其他实验，也没有在ln/finance新增测试。私有输入、镜像缓存和原失败日志保留供复核，非运行残留。

§62.3原生Hook/HTTP/普通单文件BT四组合与公共低水位在本次首尾均独立重新核对：287份原执行源仍与当前一致、6补丁及真实engine SHA不变，12个外层检查、四个HTTP/四个BT、原SMB/通用Consumer和私有0600/0700反例仍保持成功。它是独立native矩阵，r6浏览器是all_read_group_write/No下Alice RW/Bob RO的正式入口场景，不写成同一个浏览器运行遍历四模式或通过浏览器完成BT。

| r6证据 | SHA-256 |
| --- | --- |
| 完整输入 | `9afa1bb08ea9d54d92fe97a74fa30b51d6181c0fe32f2ee71916111663b2a4ee` |
| 当前Runner | `3ce79f5fc63863c930b9370594a426dc831ec2fcd612501d4339eb3dffb4060f` |
| 完整原生日志 | `0688ac74fcd7c4be86f1ca16ca7920eff7bfc2e4cd552525818f4d8251f5acc8` |
| 正式两代发布 | `06ea2926b45dcdd7cc12f37ea21e36ef2fce28e749409c8ad07fdc691a58965a` |
| 公共浏览器链路 | `0fccd43439c6dc59437a9a2908de90eed2d8308453f2028a715d9c535ee3d8ee` |
| 实际代理原日志（私密） | `860b5003ae01982f19933cd78502905817ad22f1cbc55d52a4bbbaefe9437bac` |
| 官方公共目标浏览器 | `b59833e0aec98a6f18dcb5ce78b88a9f537d9f536ed938e09079a2f90d427aef` |

当前证据总入口`/tmp/anas-gopeed-public-final-evidence`：/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-public-final-20261114-vwo2kzus；完整新浏览器输入与r1—r6报告`/tmp/anas-gopeed-public-browser-evidence`：/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-bandwidth-core-release-public-20261114-e5angmwr。`r6-independent-verification.json`、`r6-independent-protocol.json`、逐轮`*-independent-resource-review.log`及当前native矩阵复核分别保留；源码摘要/目录校验不代替真实测试执行。

### 62.13 公共Downloads本批验收收尾（2026-11-14）

用户再次要求继续并完成测试。当前源码已包含§62.3原生矩阵及§62.11浏览器成功轮次的全部实现，本次首先复核而非重启不变的实验：native r1的287份执行来源、browser r6的826份来源与当前逐项相同；当前修补引擎、六补丁、实际派生镜像中五程序、原UI及依赖镜像归档均匹配。两套独立验证器改为只写本次Git外收尾目录，不覆盖旧报告或失败历史；远端仅只读复核。

| 当前测试场景 | 实际执行结果与本次独立复核 |
| --- | --- |
| GPD-T-034 正式双用途及空间边界 | 四模式当前Hook/HTTP、准确Provider双receipt、默认个人目标、RO/非法路径拒绝、个人配额独立及两卷低水位通过 |
| GPD-T-035 公共普通单文件BT | 四模式512KiB真实块传输、part到成品同inode/ACL、原SMB协作与访客边界及私人0600/0700通过 |
| GPD-T-036 正式Core与官方浏览器 | 同一r6两代Core发布、Alice官方页选择/shared-downloads并实际下载、Bob RO请求403、私有任务隔离、归属保留与双向退出通过；客户机16/16、初始8/8及新入口13/13 |
| 原始协议证据 | 从完整私密Traefik原日志重新解析准确Host/Router的成功请求，token=2、JWKS=1、backchannel=2，逐项匹配运行结果 |
| 原始环境与回收 | native r1及browser r1—r6的准确scope均重新确认无VM文件/密钥、owner进程和监听；原始before/after十项基线与比较摘要一致 |

本次重新执行全部Gopeed、runtimeguard、fileaccess、hostaction和Samba Provider包race，Runner的Home登记追加反例、受管Apply/选择性更新及只读文件核验定向race，以及当前Linux vet、两份guest脚本和浏览器脚本语法，全部通过。没有把Mac上的Linux-only跳过项当新实机通过；实机依据始终是上表已经执行且当前来源匹配的准确轮次。本次没有启动新VM或修改生产代码，也未进入其他实验/既有业务容器。

修正文档中两处过时的“当前Hook仅个人”及“Core/浏览器仍待执行”语句，明确§61是旧HTTP-only结果，§62已分别完成native矩阵与正式浏览器，保留两种执行范围，不将单模式浏览器描述成四模式浏览器或浏览器BT。正式需求标准不新增、不缩小，也不批量签署整个Module矩阵完成。

当前收尾证据根/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-public-acceptance-20261114-2i_qpgd3，指针`/tmp/anas-gopeed-public-acceptance-evidence`。其中native/与browser/分别保留新独立复核结果及远端/本机SHA，fresh-independent-verifiers.json记录原/新验证器摘要与只写新目录的范围，current-regressions.json保存当前回归。至此本批“显式公共授权、双用途Hook、真实HTTP/普通单文件BT权限、低水位和Core/官方浏览器目标选择”无待执行/失败场景；最终仓库门禁另按本轮实际返回码记录，不以功能通过替代文档追踪检查。

完整发行镜像重建、公共magnet/多文件/续传、分享模式迁移/目录事件撤权、正数硬配额及完整备份恢复仍是既有其他验收范围，未从本批结果推导通过。浏览器当前明确使用测试派生镜像、目录/证书bootstrap及Core适配，未部署到现有业务、发布镜像、提交或推送。

### 62.14 本批最终门禁与结束状态

本次12项最终门禁全部退出0：共享构建、全仓catalog生成/check、Module生成/check、Contract check、需求覆盖/状态、计划/文档状态、文档站点构建和git diff --check。全仓24主题/328 active用例是追踪一致性，不表示此次执行328个实机测试。只重新生成已审阅的Gopeed/统一文件用例README及正常Module说明镜像，没有修改其他主题source-cases；原失败和旧阶段结果保留。

文档生成后287份native来源与826份Core/浏览器来源仍全部匹配，六份引擎补丁、当前运行制品和官方UI均未改变。全部相关包race、Runner定向反例与当前Linux静态检查通过；正式Gopeed及统一文件需求正文保持开工字节。本次仓库改动为技术说明历史状态纠正、两份计划收尾和生成文件，无生产代码修改，无新VM或新增权限。

最后只读检查nans无QEMU，本次涉及的native成功scope及六个浏览器成功/失败scope均已独立确认无运行残留；Mac三个本轮浏览器转发端口关闭、原owner进程均不存在。私密完整协议日志保持0600，当前重新计算摘要与原成功轮一致。缓存/输入/历史日志保留供复核，不声称已清空整个证据目录或上传共享存储。没有提交、推送、镜像发布、现有业务部署或未来待运行任务。

当前公共Downloads约定批次已完成：正式显式授权与目标选择、HTTP/普通单文件BT四模式文件权限、独立公共卷低水位和真实Core/官方浏览器组合均有当前来源匹配的通过结果，回归、原始证据独立复核和清理已收尾。下一阶段的完整发行镜像重建及其他既有产品验收项仍按原范围单独记录，不将本批限定组合提升为整个Module正式发行通过。当前证据入口`/tmp/anas-gopeed-public-acceptance-evidence`。

### 62.15 本次恢复后的最终确认（2026-11-14）

用户再次要求继续并完成测试。恢复代码与证据时，§62.13—62.14所列公共接入实现和准确成功轮次已经完成；本次没有将其冒称为新启动的实机测试，也没有重复启动来源未变的客户机。重新运行两套独立验证器，只将输出写入新的Git外目录，确认native r1的287份与browser r6的826份执行来源仍全部匹配，当前引擎/六补丁/五个实际程序/原UI和依赖镜像摘要一致。HTTP与普通单文件BT四组合、公共卷独立低水位、正式Core两代发布及官方浏览器公共RW/RO流程保持完整通过。

重新逐行核对完整Traefik原始日志，成功token=2、JWKS=1、backchannel=2，与运行时观察一致；原始before/after十项宿主基线与比较摘要相符。native成功scope及六个浏览器成功/失败scope均再次只读确认无VM文件/密钥、owner进程或监听残留，历史失败不覆盖。相关包race、Runner归属/发布反例和Linux检查沿用当前来源完全匹配的已执行结果，准确来源写入verified-regression-provenance.json，不把复查或平台跳过项当新实机运行。

当前九项检查（共享构建、全仓catalog/Module/Contract、需求覆盖/状态、计划/文档状态和diff）全部通过，全仓24主题/328条有效用例仅表示追踪一致性。正式要求及产品范围不变；此公共Downloads批次已完成，不再把Hook、HTTP/普通单文件BT或Core/官方浏览器列为待执行。完整原Dockerfile发行重建、公共magnet/多文件/续传、模式迁移/事件撤权、正数硬配额和完整恢复仍是原计划的其他验收范围，不从本批结果推导完成。

本次最终独立确认目录：/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-public-confirmed-20261114-oofnrb8e，指针`/tmp/anas-gopeed-public-confirmed-evidence`；native/和browser/保存新核验、远端报告摘要及回收复查，current-independent-results.json/current-gates.json记录本次逐项结果。此轮未修改生产源码、测试判据或实际权限，不启动新VM、不操作现有业务，不提交、推送或发布镜像；当前工作只完成结果与收尾确认。

## 63. 发布标准核对与finance:10000部署预检（2026-11-14）

用户询问是否达到发布标准并要求部署到“fianace”10000端口。按已知主机`ssh whl@finance.hlong.wang`执行实时核对，实际hostname=fengoffice；不擅自停止现有业务容器/服务，不自动提交或推送。当前仍为developing/内部候选，正式0/54不是“功能测试都没通过”，而是整个矩阵尚未签署；§62公共用途批次通过不能替代完整发行重建、公共magnet/多文件/续传、模式迁移/目录撤权、正数硬配额、完整恢复以及各IAM组合验收。本次没有改验收标准或把它改成正式版。

### 63.1 真实目标环境

| 项目 | 只读核对事实 | 部署含义 |
| --- | --- | --- |
| 10000端口 | 由现有anas_finance_traefik绑定IPv4/IPv6，运行中，不是空闲端口 | 复用现有反代新增专用Host路由，不停止Traefik或抢占端口 |
| 预定应用入口 | downloads.finance.hlong.wang解析到当前主机公网地址；严格TLS/主机名核验成功，HTTP404 | DNS/证书可用，但没有Gopeed路由；不能把404或上传包称作应用可用 |
| 当前身份 | config.yml选择casdoor，实际现网Casdoor/dirwatch均存在；原auth入口严格TLS303 | 已完成的LLNG组合不能当作现网Casdoor的Gopeed验收，需真实注册和登录/退出/撤权验证 |
| 文件Provider | desired/lock无samba_fs，现网无该容器或镜像，userdata当前为空 | 必须先部署真实Samba FS及用途/UID/组授权，不用共享UID或直接挂整个userdata绕过 |
| 生命周期所有者 | /home/whl/anas-finance的配置和.anas为root，anasd-finance亦root运行；当前Gopeed render明确拒绝root | 需要审阅非root受管工作区方案；不递归chown或迁移既有root业务工作区 |
| 运行授权 | finance的anasd配置只登记user-portal服务身份，无Gopeed grant、runtime_file_access_root，未启用host_actions；另一控制台只登记coalesce测试工作区 | 需准确工作区文件根及最小运行授权，不能借用portal token或未登记目录 |
| 当前程序 | 系统CLI为0.0.0-native.20261111.1/feb3934a65ecfb66c6832bd8de9af2125412568e；host action安装记录同版本 | 客户端inventory列出runtime动作不等于已安装/已登记finance就绪，需与当前候选组合验证，未覆盖系统二进制 |
| 资源 | 总RAM3386268KiB，初检可用1546948KiB；根盘93%使用、可用17860044KiB | 有现有负载，不能直接套用4GiB隔离全栈实验；首批人数/内存/带宽/存储选择必须明确，不自动填入无限额度 |

当前部署阻塞不是10000端口不能共享，而是所需Provider、工作区执行身份和管理授权未具备，且现网IAM组合不同。当前请求未授权迁移旧工作区或替换既有管理服务；已完成独立安全准备，未强行执行会涉及现有业务配置的apply，也未部署一个未接入ANAS/Samba的裸Gopeed来冒充。

### 63.2 候选包已上传，服务未激活

对比当前native287份和browser826份执行相关文件均与§62成功轮次一致。将已核验的五个Linux/AMD64运行程序、当前独立Hook、模块源码/声明/补丁及readiness说明整理为候选暂存包，不携带现网凭据、测试账户配置或私密协议日志。它不是完整OCI发行镜像，不加入系统安装路径或Docker镜像库。

finance准确新目录：`/home/whl/anas-gopeed-staging-20261114.6L488p5e`。归档`candidate.tar.gz`为63186021字节、SHA256 `6ce31ed740938e306ad1a029a0a8a8e1d2a97f7a1b6f8c6e7b67476cd958fa9f`，远端核对归档和61项内容全部一致。目录0700、文件0600，程序未置可执行位；`STAGING-RESULT.json`和`candidate/readiness.json`明确staged_not_activated，新增容器/服务均为0。只创建此独占目录，没有新建ANAS工作区、写入现网desired state、注册用户、修改IAM、绑定端口或建立路由。

最终严格TLS请求`https://downloads.finance.hlong.wang:10000/`仍404。**本次完成的是候选上传与部署前置核验，Gopeed服务没有上线，不能向用户报告部署完成或给出可登录入口。** 激活前须明确允许补装Samba FS、采用非root生命周期方案、登记当前运行授权及Casdoor客户端，并选择首批anchor和资源策略；不使用实验值替管理员做无限配额或全员开通决定。

### 63.3 现有业务保护与保留记录

前后41个既有容器ID、PID、启动时间、重启计数、镜像、状态/健康均保持。系统服务主进程/代次和unit摘要、现网desired/lock/active配置、相关11个配置/二进制路径的SHA/owner/mode/inode、Docker网络/卷、防火墙摘要及10000监听均相同。

原始容器总配置hash有10项差异，未直接忽略或改写原比较结果。独立取当前Config/HostConfig与全部Mounts，仅枚举Mounts返回顺序，就分别逐项精确重现这10个对象的before和after SHA，证明差异来自Docker无序挂载列表，而非配置或挂载内容变更。原strict containers=false保留，forensic补充完整相等证据；不把错误原始hash判定回写为true。没有重启、重建或更新任何既有容器。

本次证据根`/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-finance-deploy-20261114-5l3kr0n2`，指针`/tmp/anas-gopeed-finance-deploy-evidence`。finance-topology/config/readiness经过筛选后保存，含敏感结构的原配置仅在目标端解析，私有检查文件0600；完整原生日志/秘密不进入暂存包。finance-baseline-before/after、finance-mount-order-forensic、finance-final-protection-assessment、候选摘要和远端STAGING-RESULT分别保存。当前全套产品及finance实例均没有被宣布正式验收完成；无git提交/推送、镜像发布或后台待激活任务。

## 64. 公共目标当前实现的原发行镜像重建（2026-11-15）

用户继续§62公共功能批次后的发行重建。本次只操作nans隔离实验，§63其他请求的finance候选暂存及现网配置保持不动；不把本次继续解释为授权变更finance工作区/IAM或开通业务用户。测试协调器实际UTC时钟仍记录2026-11-14，文件目录使用本次任务日期2026-11-15，原日志保留实际时间，不据此重写旧轮次。

新证据/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-public-release-rebuild-20261115-1jlemt_j，指针`/tmp/anas-gopeed-public-release-rebuild-evidence`保存开工源码/HEAD/既有dirty状态。首次只读检查存在其他邮件VM，未启动或干扰它；准备期间该VM由其原流程退出，随后重新60.11秒观察十项宿主基线一致、无QEMU、MemAvailable13643984→13641728KiB。使用新8192MiB构建VM另保留512MiB，实际准入13596608KiB；原工具/基础镜像固定，物理宿主Docker不被使用。

当前1280份源文件冻结进入构建输入，使用原Gopeed、Traefik、LLNG多阶段Dockerfile逐字运行全部阶段，包含官方Flutter UI、固定上游/0001—0006补丁、控制面及guard。构建guest只允许公共HTTP(S)依赖及原SSH/DNS边界，8GiB与4核预算沿用原完整镜像实验；不导入旧运行程序代替构建，不push。原PostgreSQL制品单独保留既有准确原构建及当前来源核对。

新增GPD-T-037明确区别§62的测试派生镜像：新的--public-release分支只从原构建image中向外提取并核对五个程序和补丁记录，没有复制回写、start或commit。Core正式发布仍复用完整公共目标测试，Alice RW/Bob RO、真实UI/文件、两代归属和退出判据不变；镜像必须为本次构建原image ID。构建与运行分别使用新客户机并各自保留基线/回收证据，尚未取得结果时不预报通过。

本次修改仅测试分支/原镜像验证、用例追踪与计划，不修改生产公共授权、权限、配额或生命周期实现。构建输入在测试代码改动前冻结，因此源码归属另区分实际镜像编译来源和后续测试接线，不把未参与构建的测试文件变化称为程序变化。完整新平台安装、Casdoor、公共多文件/magnet/续传、事件撤权、硬配额及恢复仍是原其他验收项；无自动提交/推送、既有业务部署或镜像发布。

### 64.1 原Dockerfile首轮网络失败与限定重试

r1准确scope `/home/nan/anas-fa-native-20261115.mXxmajkZ`按原Dockerfile完成Traefik和LLNG，但Gopeed在拉取ghcr.io/cirruslabs/flutter:3.41.2基础镜像时，原BuildKit返回匿名token请求unexpected EOF，COPY源层无法继续；没有完整gopeed.tar或成功release-result，整轮功能失败。已编译的控制面/guard局部stage不算Gopeed发行成功，更不启动旧镜像冒充后续验收。

该轮正常关机/QEMU0、十项物理宿主基线一致，独立VM盘/密钥/进程/监听零残留；两份已经构建的归档和全部失败日志保留，零字节Gopeed归档不作为制品。后续浏览器和native阶段都明确未启动。

仅为此已观察到的registry传输错误，在隔离构建fixture中增加最多3次相同命令尝试，只有原BuildKit最终错误行准确匹配ghcr匿名token的unexpected EOF才允许；编译错误、TLS证书错误、认证拒绝和其他EOF不重试。每次日志单独保存，仍受原3300秒guest总期限，不改Dockerfile、基础镜像tag/digest、TLS验证、主机网络或产品代码。同一新guest复用BuildKit已校验的内容而不重新拉取已完成层；纯判定七个正负测试及shell语法通过。

r2必须另建新VM、重新通过8GiB加512MiB与无其他QEMU/十项稳定检查；任何构建或保护失败仍阻止后续发布。原生矩阵另新增原镜像模式，检查实际运行的5个程序均没有覆盖挂载，避免把提取后替换运行字节与完整打包混称。结果待准确新轮次记录，不提前签通过。

### 64.2 第二轮准入阻塞与当前未完成项

加入限定传输重试后，第二轮新60.11秒预检期间出现另一台用户邮件VM（anas-mail-lab-940d687f23e9，6144MiB）。十项宿主基线相同，但qemu_absent=false，因此r2没有创建本次远端目录或启动构建VM。随后本请求内有限只读观察25次、约370.74秒仍有该VM，观察进程退出2，started=false；未进入邮件guest、停止其进程或更改其文件。r2-owner-exit.json是准入拒绝记录，不是已经运行第二次构建失败；自动串联脚本见非零即退出，未启动浏览器/native阶段。

必须区分本批事实：r1确实执行原Dockerfile，Traefik/LLNG两个镜像构建成功，Gopeed因GHCR匿名token请求unexpected EOF中断；r2尚未执行。新增最多3次相同命令重试仅通过当前七项纯判定反例与原fixture guard测试，尚未实测命中网络错误后的恢复。没有用旧公共派生镜像通过结果代替新发行测试，也没有放宽无并行VM保护、TLS验证或原3300秒构建总期限。

| r1保留的部分制品 | 准确来源；不代表完整发行组合通过 |
| --- | --- |
| Traefik | image sha256:7a6486983a9019d409d6b45e0a079819a63a0995dec819982c2f74dad87a804c；归档57755648字节，SHA cf994349e3a8d9c94828253b9d4447288eb64790fc87ecd3c5b5a6de091f1599 |
| LLNG | image sha256:ca463d373b77780c92d21370f4090a377e1bee24e80900e2e0bec9b53ab7d453；归档206415872字节，SHA d729d06883af4bbc4330cb8d4be0f646ffd8ba991fae624a7df43345faf7ef2b |
| Gopeed | gopeed.tar为0字节，没有release-result.json，禁止作为镜像或成功制品使用 |

### 64.3 已完成的测试接线与源码核验

新增--public-release及TestGopeedInstalledPublicRelease复用既有完整Core/官方UI公共目标场景，但要求原构建image ID等于提取证明中的base/image ID。只读提取5程序及全部补丁，另执行原镜像原生API/错误token/官方UI/同容器正常重启；生成的新UI摘要供同一浏览器校验，不保留旧UI清单作为回退。旧--public-targets派生分支及历史成功记录保持，不混称新发行通过。

原生四模式HTTP/BT矩阵增加--original-release。此模式禁止引擎补丁覆盖标志，guard与引擎从镜像本身执行，实际Docker Mounts不能覆盖5个程序或其祖先目录，实际image必须精确相同；其他文件、身份、只读、协作、低水位与完成inode/ACL断言保留。该模式Linux编译/vet和脚本语法通过；本轮没有可用的新Gopeed镜像，尚未在新guest执行，不将编译等同原生验收。

173份实际镜像运行/编译来源与首轮冻结输入逐字一致，涉及249个Linux依赖包。构建输入共有1280份文件，其中后来修改的测试文件/追踪文档不链接到运行程序；二者清单分别保存，不能把整个冻结输入清单冒称当前全部文件。新增仓库代码仅测试分支、镜像读取验证和构建fixture有限重试；生产公共授权、Hook、controller、guard、Provider及原Dockerfile均未修改。

当前用例目录GPD-T-037按原需求ID登记，零占位摘要经审阅替换；共用测试文件影响的既有Gopeed用例只更新实现摘要，要求摘要保持。实现摘要记录源码对应关系，不表示未执行的GPD-T-037通过。此前并行邮件工作暂缺MAILMOD-T-100/101登记导致全树结构扫描失败，原失败日志保留；后续当前结构扫描恢复，不由本任务修改邮件记录消除。

本批确实执行的r1已经独立确认磁盘/密钥/owner进程/监听零残留，QEMU正常退出0、无强制退出、前后十项物理宿主基线一致。尚未启动的r2及两个运行阶段没有远端资源，有限等待和串联进程已退出，不存在离开本请求后自动启动的任务。原始失败、部分镜像、源码输入和待运行脚本保存在本次证据根，不算运行残留；§63 finance候选及现网配置未触碰。当前仍不能宣布正式镜像重建或发行验收完成，后续须在独占测试窗口用新scope重新执行。

### 64.4 本次请求收尾与准确检查结果

最终重新执行全部Gopeed、Samba Provider、runtimeguard、fileaccess及hostaction包race通过；受管发布/选择性/归属journal定向Runner race通过。当前新增原发行分支的Linux runner和native测试二进制编译及vet再次退出0，构建fixture七个限定重试判定/原权限guard和脚本语法通过。完整新镜像和GPD-T-037实机仍未执行完成，这些本机结果不改变§64.1—64.2失败/阻塞状态。

12项最终收尾门禁10项通过：共享构建输入、Module生成/check、Contract check、需求覆盖/状态、计划/文档状态、文档站点构建及git diff --check。全仓catalog生成/check两项仍因并行邮件主题多条实现/需求摘要未填写或过期失败，原返回码及具体ID保存在final-gates.json和external-gate-blockers.json，未修改邮件source-cases以取得全绿。Gopeed37条自身要求/实现摘要及全树标记结构校验通过，并仅生成本主题README；Git外scoped-catalog使用当前原实现，仅替换包名供临时入口调用，不修改仓库生成器、不宣称其他主题摘要已认证。

GPD-T-037及受共用测试文件改动影响的23条既有Gopeed用例已逐份审阅实现差异后更新追踪；已有要求摘要和两份正式需求正文保持。新增用例有完整测试代码并通过编译，不代表实际执行验收通过。源码审阅、旧基线回收及镜像实际173项来源分别保存，构建与测试程序边界明确，旧公共功能验收仍按其准确已测试基线保留。

最后只读观察nans仍为另一台6144MiB邮件VM，不是本次Gopeed残留。本次r1原生资源已经独立确认零残留，r2没有远端scope，Core/浏览器与HTTP/BT运行目录只有本机待测输入；所有有限等待及串联进程已退出，没有后台延后启动任务。镜像、源码和日志仅保留Git外本机/测试主机证据，不视为共享耐久归档。没有修改finance候选、原宿主业务容器/网络/服务，没有提交、推送或发布镜像。

下一步仍是独占nans测试窗口重新执行原Dockerfile完整构建，取得有效Gopeed归档后才进入本次已备好的原镜像Core/浏览器与HTTP/BT矩阵；不能用上一轮测试派生镜像代替。完整产品的其他未验收要求保持原范围。

## 65. ln隔离公共多文件BT与magnet续传（2026-11-15）

继续请求允许条件不足时使用finance。恢复后的仓库已包含§64的原发行重建尝试，因此不重做已通过的AD/IAM/UI批次。只读资源检查：ln约3.15GiB可用、finance约1.49GiB且根盘93%，均不满足既定8GiB构建预算；nans仍有另一台6144MiB邮件VM。未降低发行构建预算、停止其他VM或修改finance现网/暂存。该发行阻塞保留，先实施原要求中可独立验证的公共多文件torrent/magnet及同容器续传。

ln经过61.20秒稳定性观察，十项物理宿主基线相同、无其他QEMU，KVM API12可用，2GiB客户机加512MiB保留量满足。初次预检错误地在no-new-privileges身份中尝试sudo读宿主Docker，返回失败；修正为原用户只读基线与单独KVM能力读取后重跑，没有放宽客户机权限或把失败日志覆盖成通过。

新增GPD-T-038为三文件、跨piece边界的真实私有BT源，四种分享模式分别运行torrent与magnet。来源固定在engine的network=none内loopback，不使用外部peer或HTTP正文替代；先只给两个片，手动暂停、停止并启动同一实例后检查暂停和已写内容保持，再明确继续、逐片完成并验证嵌套ACL及SMB协作。纯证据判定拒绝旧epoch、不同连接拼接、后置HAVE和旧片重下载。不新增生产依赖、授权、文件代理或权限修复。

测试沿用§62准确已核验原image外壳及六补丁的当前引擎覆盖，明确不是§64待完成的发行重建。实际测试源码/Provider/CLI重新离线编译并冻结289份来源；本批最终是否通过须按真实客户机、协议证据、文件内容、宿主基线和回收全部结果记录，不能由构建或目录校验推断。

本次证据根 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-gopeed-public-bt-20261115-d250ycfq`，指针`/tmp/anas-gopeed-public-bt-evidence`。r1独占scope `/data/anas-fa-native-20261115.CcM5XKRI`，仅输入和证据写入该目录；客户机内才允许Docker操作，不挂ln宿主业务目录。最终功能、宿主差异和回收结果见本节下文；严格整轮仍为false。不改变正式矩阵、旧失败或其他主题的工作树改动，不提交、推送或发布。

### 65.1 两轮实际运行与有限修正

r1的Linux纯元数据/续传证明正反例通过，固定镜像加载成功；随后新测试域在原100秒ready窗口仍正常推进首次schema/DNS初始化，尚未进入SMB或BT即失败。未发现崩溃证据，没有把超时改成通过。r1正常关机、资源回收及十项物理宿主基线全通过，独立复核无残留端口/进程/VM文件。初始未使用fmt导入和两个测试追踪marker缺项也已修正，原失败日志仍保留。

r2只给显式GPD-T-038、准确新DC首次启动设置240秒上限，其他用例仍100秒，产品启动时限不变。另完善纯证据反例：任何新epoch连接重下原片都拒绝，不能用另一条成功连接掩盖；嵌套default ACL与GID独立比较实际父目录，失败时也保存peer原日志。当前source冻结后未修改Linux行为。没有增加生产权限、修改已有数据ACL、导入旧private或新增后台服务。

### 65.2 功能结果与独立重算

r2 `TestGopeedInstalledPublicBTResume`在689.67秒通过；四种共享组合各运行普通torrent与magnet，共八组，每组三文件524288字节，总计24份文件观察。测试使用真实LDAPS/Winbind映射的UID11103、共享GID11110；代码从Provider和实际父目录读取这些身份，不固定分配此数字。

| 实际场景 | 观察 |
| --- | --- |
| 四模式与协议 | all_rw/all_read_group_write × guest No/Yes，分别执行torrent和magnet，八组全部完成；原五人员SMB与Consumer角色矩阵四组继续通过 |
| 跨片多文件 | alpha.bin=196627、nested/beta.bin=131109、nested/deeper/gamma.bin=196552字节，文件边界跨64KiB片，全部逐字节及SHA-256核对 |
| 明确暂停与正常重启 | 只提供并核验前两个实际片，执行原生pause，同一container ID stop/start后原task仍pause、原part inode与已写内容保持；只有明确continue才完成剩余片 |
| 真正续传 | 八份peer原日志分别含两个source epoch；新epoch同一连接先声明已有两片，再请求缺片。独立Python重算均为24个16KiB piece响应，即只取剩余384KiB，原两片未重下载 |
| magnet元数据 | 四组均观察到真实BEP9元数据交换，实际BT正文与torrent路径独立生成，不用webseed或只有metadata状态替代 |
| 成品与目录权限 | 每文件内容/owner/GID/access ACL一致，已保存alpha.part升格后保持原inode；三个目录层级default ACL逐字等于父目录，setgid与实际共享组保持 |
| SMB协作 | Bob通过SMB读回全部三文件，与原目录内容一致；不同获准写入者对嵌套成品实际覆盖、改名、删除，不添加创建者独占限制 |
| 源与原始证据 | 289份当前执行源全部与冻结编译匹配；六补丁及当前引擎摘要匹配。独立验证器从原wire tar和完整日志复算八协议、24文件、连接顺序与新旧片，不只读取PASS标记 |

### 65.3 宿主变化：不得把整轮判成通过

r2远端`probe_passed=true`、guest/QEMU退出0、normal_shutdown=true，VM磁盘/seed/密钥及本轮进程/端口都已独立确认清理；但原`cleanup_passed=false`保留，失败阶段准确为host_baseline。十项原始比较中九项一致，包括现有容器ID/运行状态/PID/启动时间/重启次数、Docker服务/配置、网络、卷和路由；唯一不同的是nft_sha256。

原nft前后逐行差异仅为f2b-sshd链移除一条SSH来源封禁。只读查询确认ln时区Asia/Hong_Kong(+0800)、sshd bantime=3600；日志记录该地址02:21:19被Ban、03:21:19被Unban，后者位于本轮03:12:31—03:26:20基线窗口，符合配置的一小时到期行为。准确地址/原规则/日志保存在受控证据目录，不向普通结果输出扩散。没有修改Fail2ban、防火墙或其日志，也没有重加封禁以恢复旧摘要。

因此必须分开记录：**八组功能通过，资源回收通过，现有容器一致；严格宿主全量不变门禁未通过，整轮独立passed=false。** 不从比较中排除该规则、不重写前后基线、不据此完成GPD矩阵或归档计划。r1失败与r2部分结论均保留。

### 65.4 精确来源和范围

基线HEAD `79ec664f6cddb8062181877c2da14967fc637f0e` 加本轮工作树相关逐文件副本，未删除开工基线文件或代改并行邮件工作。r2独占远端目录 `/data/anas-fa-native-20261115.dOSQqE5L` 仅保留该轮输入及报告；VM和转发已回收。当前Gopeed程序为已校验原commit、六补丁的缓存构建，加原镜像外壳中的明确只读覆盖；不是原Dockerfile/Flutter发行重建，不能冒充§64已完成。

本轮没有实际Core/浏览器路径、平台级备份恢复、长期BT做种或饱和速率测量。它补齐已约定公共文件下载的多文件/magnet/人工暂停重启子集，不拼接独立历史结果成为全部发布验收。finance只读检查未满足构建条件，未在其上写入测试作用域、安装服务或部署10000端口；nans的其他邮件VM也未操作。

| 证据 | SHA-256 |
| --- | --- |
| r2输入归档 | `d36f887f71b55eb7868270c27b98e0b34ef1c11089af6f6bb5f19125ce40b555` |
| 完整安装日志 | `33263617c2c03f1882c98d776fe0ed7010793b57ab7eb686f3598fa49df0e184` |
| 原始BT事件归档 | `1835e99e20b06f51de8512df1737132279217e6acc7b43c8d5ab077da5682bcd` |
| 实际安装测试二进制 | `108a0b492c22b61ae0390318a32a092c9507c091e59881eef4b4f268dbe4d123` |
| 当前Samba Provider CLI | `98c75be1b7da609973c944d97976d022830112019eefa1609283369093509a4b` |
| 当前六补丁引擎 | `df4db8e67495aa6b2b25569357cbc5257185b6155c0b7ef221ee3b3ded3e4323` |

`r2-independent-result.json`保存独立重算结果（整轮false），`r2-independent-cleanup.log`验证远端对应报告摘要和零残留，`r2-nft-change.patch`、`r2-host-firewall-diagnostic.log`、`r2-fail2ban-timezone-policy.log`保留准确宿主差异及归因依据。证据是本机/实验目录副本，不是共享耐久档案。只有文档和目录摘要在最终运行后收尾，执行源码不变。

### 65.5 回归与下一动作

相关Samba/CLI与公共fileaccess竞态、Linux静态检查、shell语法和本次真实Linux纯证据反例通过；Module/Contract生成检查、需求/计划/文档状态与站点构建通过。对三份复用测试和新增文件的差异审阅后，仅更新GPD-T-033/035/037、FILEACCESS-T-032及新增T038摘要，两主题70个active目录检查通过，不等于70项运行验收。全仓目录当前只剩并行MAILMOD-T-099实现摘要差异，未代签邮件用例。最终收尾门禁及逐文件摘要记录在本节证据目录。

下一步继续原发行镜像重建及同镜像公共功能组合；资源不足时保持阻塞，不抢占现有VM、不降低既定预算。需要全轮宿主门禁通过时另选新隔离轮次，原Fail2ban差异继续保留且不得通过修改现网规则消除。本轮无生产程序行为变更、现有容器操作、镜像发布、提交或推送。

## 66. 发布标准复核与文档纠正（2026-11-15）

用户要求检查实现是否完整、功能是否正常、是否达到发布标准，并纠正代码与文档错误。本次只在本机审阅和运行检查，没有新实机轮次，不改变正式验收 0/54。

### 66.1 结论

**未达到发布标准。** 正式矩阵 54 条均未签署；§5 中 e2e 判据仍为未执行。主要缺口：当前源码的原 Dockerfile 发行重建未完成（§64，Gopeed 首轮 GHCR 匿名 token EOF，第二轮因并行 VM 未准入）；Casdoor 组合从未验证（GPD-R-049，finance 现网即为 Casdoor）；Samba Home 下的正数硬配额后端未证明（GPD-R-038—R-041，目前按设计拒绝正数配额）；平台级备份恢复（GPD-R-046/047）、共享模式迁移与目录事件撤权、完整升级/重复 apply（GPD-R-048）、容量结论（GPD-R-050）未完成；§65 公共多文件 BT 功能通过但整轮因严格宿主基线门禁为 false；finance 部署仍为未激活暂存（§63）。

功能实现方面，M0—M5 的生产代码均已接线：严格配置解码、Hook 渲染/冻结声明、OIDC/会话/撤权持久状态、按需唤醒与空闲停止、容量/内存准入、文件正文限速、目标目录预检、做种与恢复页、hostd 启动证明消费。逐文件审阅 config、hook、auth、control/lifecycle、gateway 与 service 主流程，未发现可复现的代码缺陷，因此本次没有修改 Go 代码。

### 66.2 本机检查

| 检查 | 结果 |
| --- | --- |
| `go vet ./modules/gopeed/...`（darwin）与 `GOOS=linux go vet ./modules/gopeed/... ./internal/runner/` | 通过 |
| `go test -count=1 ./modules/gopeed/...` 与 README 所列 `go test -race -count=1 ./modules/gopeed/...` | 9 个有测试的包全部通过；`engine/guard` 无测试文件 |
| `go run ./modules/gopeed/cmd/gopeed-config < modules/gopeed/testdata/config.json` | `valid=true`，2 名开通用户 |
| 生成文档与状态门禁 | 见 66.4 |

单元与静态检查不提升任何 e2e 判据，也不代替真实 Docker、IAM、配额或限速后端验收。

### 66.3 已纠正的文档错误

| 位置 | 错误 | 纠正 |
| --- | --- | --- |
| `module.yml` description 及应用 description | 仍写“Download admission remains closed pending host enforcement”“下载就绪条件仍待落实”，与已接通的 hostd 启动证明准入（§34 起）不符 | 改为引擎仅在宿主核验限额、网络与空间后启动，正式发布验收未完成；同步重新生成模块目录与资源设计表 |
| `localization.yml` | 语言范围只写恢复页，遗漏同样支持 en/zh-CN/zh-TW 的做种管理页（`gateway/seeding.go`） | 范围、回退、证据和说明同时覆盖恢复页与做种页；重新生成 README 与本地化参考页 |
| `docs/technical.md` “安装与构建边界” | 仍称“完整镜像尚未构建，本机没有可用 Docker daemon”，与 §58 原 Dockerfile 完整构建不符；补丁只列 0001/0002；称跨 UID IPC 待实现、空闲后台检查未实测 | 写明 §58 完整构建与复验、§64 当前源码重建未完成；列出 0001—0006 补丁；更新跨 UID 与空闲链路的实测位置 |
| `docs/technical.en.md` | 缺少整个 “Installation and build boundaries” 小节，中英标题结构不一致 | 补齐对应英文小节，中英标题层级恢复一致 |
| README 中英首段 | 最新测试摘要未反映 §64 重建失败与 §65 宿主门禁结论 | 补充两项准确状态及 Casdoor 未验 |
| 需求 §5.1 `users` 行 | 未记录已实现、已在展示元数据中说明的可选 `shared_downloads` 字段 | 在解释表补充该字段语义；需求矩阵 ID 与判据不变 |

### 66.4 收尾门禁

`go run ./cmd/gen-module-docs --check`、`npm run docs:check-requirements`、`npm run docs:check-requirement-status`、`npm run docs:check-plan-status`、`npm run docs:check-status` 与 `git diff --check` 的结果如下；全仓目录因并行主题失败的部分按原样记录，不代改其他主题。

| 门禁 | 结果 |
| --- | --- |
| `gen-module-docs`（重新生成后 `--check`） | 通过；生成差异仅为本节的 Gopeed 描述与本地化条目 |
| 需求覆盖 `requirement-coverage.mjs` | 通过：34 份文档、1081 项需求 |
| `gen-test-case-docs --check`（`docs:check-requirements` 后半） | 失败：仅 8 条并行邮件主题 MAILMOD 实现摘要过期，无 GPD 条目；未代改 |
| `docs:check-requirement-status`、`docs:check-plan-status`、`docs:check-status` | 通过 |
| `git diff --check` | 通过 |

### 66.5 下一动作

在独占测试窗口重跑当前源码的原 Dockerfile 发行构建，取得有效 Gopeed 镜像后执行已备好的 GPD-T-037 与 `--original-release` HTTP/BT 矩阵；随后按需求矩阵安排 Casdoor、正数硬配额后端选型、平台备份恢复和升级验收。finance 激活仍需用户明确授权补装 Samba FS、非 root 生命周期方案、运行授权与首批 anchor/资源策略。

## 67. UI 流程 P1 修正：退出入口、会话失效跳转与保存子目录（2026-11-21）

用户审阅 UI 流程后要求先修三项 P1。本次只改本机源码和文档，没有新实机轮次，不改变正式验收 0/54。

### 67.1 已确认的缺陷

| 缺陷 | 依据 |
| --- | --- |
| 官方 UI、恢复页、做种页都没有退出入口，GPD-R-007 只能由测试直接调 `POST /oidc/logout` | Dockerfile 原样构建 Flutter UI；`internal/runner/gopeed_http_linux_test.go` 用 API 退出 |
| 会话失效后官方 UI 的 API 收到 401，上游前端会跳到自己的用户名密码页，而网关禁用了 `/api/web/login` | 固定上游 `ui/flutter/lib/api/api.dart` 的 401 拦截器；`auth/server.go` 只对少数路径重定向登录 |
| 保存目录只能精确等于目标根，`/downloads/movies` 被网关 403，引擎白名单也只登记根 | `gateway/targets.go` 精确比较；上游 `pkg/download/downloader.go` 用 `filepath.Match`，`*` 不跨 `/` |

### 67.2 修改

- 网关只对本人已授权的 `GET /` 首页，以 identity 编码、去掉条件/Range 头读取完整首页，并在 `</head>` 前插入 `/_anas/shell.js`；无法插入时返回 503，不按引擎故障处理。其他资产/API/文件不改写，官方 Flutter 源码与构建不变。
- 认证层对任何有效会话（含待恢复）提供 `shell.js`；恢复页和做种页也加载它。脚本显示“账户”菜单（打开 Gopeed、做种管理、退出登录），退出复用既有 CSRF 与 `POST /oidc/logout`。
- 官方 UI 中脚本观察同源 XHR/fetch：401 整页转 `/oidc/login`；带 `X-ANAS-Download-State: resume_required` 的 403 转 `/_anas/recovery`。认证层只在本人会话有效但待显式恢复时设置该头。未登录的顶层页面加载（`Sec-Fetch-Mode: navigate`）一律跳转登录。
- 可写目标允许最多 8 层规范子目录；`config.EngineWhitelist` 为每层生成 `filepath.Match` 模式，网关 `Contains` 使用同一上限，只读目标仍只登记根。新增单元用例逐路径比对网关与原生匹配结果一致。上游 HTTP 建目录用 0777 请求模式，公共目标仍由父目录 default ACL 决定有效权限；此点只做了源码核对。

复杂度为低：没有新服务、依赖或配置项，只增加一个同源脚本和首页响应改写。

### 67.3 本机检查

| 检查 | 结果 |
| --- | --- |
| `go vet ./modules/gopeed/...`（darwin 与 `GOOS=linux`，含 `./internal/runner/`）、`go test -count=1 ./modules/gopeed/...` 与 `-race` | 通过 |
| `node --check auth/shell.js` | 通过 |
| 内置浏览器固定桩页（本机 Node 服务，不含 Flutter/引擎） | 菜单渲染；退出先取 CSRF 再带 Origin 调 `/oidc/logout` 并导航到返回的 https URL；XHR 401 跳 `/oidc/login`；fetch 403+resume_required 跳 `/_anas/recovery`；正常加载不跳转 |

未验证：真实官方 Flutter UI 中菜单位置是否遮挡控件、官方 UI 401 时与其内部路由切换的先后、LLNG/Casdoor 实际退出、子目录在 Samba 公共目标中的实际 ACL 继承。这些属于 GPD-R-007、GPD-R-049 及目标选择的实机验收，不能由本节单元与桩页结果代替。

### 67.4 收尾门禁

| 门禁 | 结果 |
| --- | --- |
| `go run ./cmd/gen-module-docs --check` | Gopeed 无差异；整体因并行邮件 README 缺 `mail.native_inbound` 参数行失败，未代改 |
| 测试用例目录 | GPD-T-010 增加账户菜单与会话失效步骤/实现文件，GPD-T-034 增加子目录断言；GPD-T-010/013/014/019/034 实现摘要在审阅本节差异后更新。`gen-test-case-docs` 因并行 MAILMOD-T-015/116 摘要过期中止，Gopeed 用例页在临时副本中生成后只取回该页；`docs:check-requirements` 剩余失败仅为这两条邮件用例 |
| `docs:check-requirement-status`、`docs:check-plan-status`、`git diff --check` | 通过 |

下一步：在实机官方 Flutter UI 中确认菜单位置与 401 跳转顺序，并纳入 GPD-T-010 的 LLNG/Casdoor 实测；子目录在公共目标中的 ACL 继承纳入 GPD-T-034 下一轮。

## 68. UI 流程 P2 修正：状态页、冷启动、拒绝提示与页面状态（2026-11-21）

继续 §67 审阅中的 P2 项。只改本机源码、测试和文档，没有新实机轮次，正式验收仍为 0/54。

### 68.1 修改

| 原问题 | 修改 |
| --- | --- |
| 容量满、空间不足、服务不可用、未开通账号、登录失败、IAM 退出回调都只返回一行英文文本 | 顶层页面加载改为本地化状态页（`auth/status.go`、`status.html`，英/简/繁）；API/资产/文件保持纯文本并统一带 `X-ANAS-Download-State`。未开通账号提供“换一个账号”；退出页说明后台任务继续。`/_anas/status.css` 公开，无会话页面也有样式 |
| 冷启动时首页同步等待启动，最长到 `startup_timeout_seconds`，浏览器空白 | `GET /` 页面加载且本人引擎未核验（`Lifecycle.Ready`，只读内存标记）时立即返回 202 “正在启动”页；页面脚本发一次同源 `POST /_anas/wake`（正常 `Acquire` 与宿主核验后 204）再整页回到 `/`。无轮询或自动重试 |
| 官方设置页改主题、语言等被 403 后没有说明 | 网关为受管设置拒绝加 `managed_setting`、保存目录拒绝加 `target_denied`；账户脚本对这些及容量/空间/不可用状态显示可关闭提示，同一提示 30 秒内不重复。上游确认主题/语言随整个配置 `PUT /api/v1/config` 保存（`app_controller.dart` `saveConfig`），本次不放开写入 |
| 做种页把所有 403 都当成会话失效 | 待恢复（`resume_required` 或 stop pending）单独提示，401 才是会话失效，其他 403 显示操作失败 |
| 恢复页的“做种管理”链接在待恢复时会回到恢复页 | 链接在访问恢复前隐藏 |

复杂度为低：没有新服务、依赖或配置项。冷启动只是把原本同步等待的唤醒拆成一次显式请求，唤醒、准入和宿主核验路径不变。只放开主题/语言写入需要读取并比对引擎当前配置，复杂度更高，本次未做；如需要再单独评审。

### 68.2 测试与检查

新增 `auth/status_test.go`（导航判定、未开通/登录失败页、公开样式与需会话脚本、各状态页本地化、冷启动页不启动引擎、wake 只接受同源 POST 且只启动本人实例、受管设置/目标拒绝带状态头）及 `gateway` 的 `fail` 用例；`server_test.go` 把登录回调拆成可复用的 `callback`。两份 Playwright 脚本（`gopeed-llng-official-ui.mjs`、`gopeed-published-origin.mjs`）改为：首页须恰好含一个账户脚本标签，去掉后再比对官方摘要；冷启动标题等待放宽到 90 秒；退出页按 `h1` 核对。脚本只做了语法检查，未实机运行。

| 检查 | 结果 |
| --- | --- |
| `go vet`（darwin、`GOOS=linux` 含 `./internal/runner/`）、`go test -count=1` 与 `-race ./modules/gopeed/...` | 通过 |
| `node --check`（shell/status/recovery/seeding 脚本及两份 Playwright 脚本） | 通过 |
| 内置浏览器桩页 | 受管设置与保存目录提示显示正确，重复提示被抑制 |
| 测试用例目录 | GPD-T-010 增加状态页/冷启动步骤与实现文件；共享测试文件变化导致 13 条 GPD 实现摘要在审阅后更新；Gopeed 用例页经临时副本生成取回。`docs:check-requirements` 剩余失败仍只有并行 MAILMOD-T-015/116 |
| `gen-module-docs --check` | Gopeed 无差异；整体仍因并行邮件 README 失败 |
| `docs:check-requirement-status`、`docs:check-plan-status`、`git diff --check` | 通过 |

未验证：状态页和冷启动在真实 Core/hostd 与官方 Flutter UI 中的表现、提示框是否遮挡官方控件、Playwright 脚本实机运行。下一步与 §67 一并纳入 GPD-T-010 实机轮次。

## 69. 满额时回收空闲实例（2026-11-21）

用户在限速与容量方案评审后选择先做两项：满额回收空闲实例（本节）和个人限速运行中修改（见 69.3，尚未实施）。只改本机源码、测试和文档，没有新实机轮次，正式验收仍为 0/54。

### 69.1 修改

原行为：同时运行人数或内存预算满时，`wake` 直接返回 `ErrCapacity`（503 `capacity_full`），哪怕已运行的实例早已无人使用、只是还没到 `idle_timeout_seconds`。

现在 `Reserve` 返回 `ErrCapacity` 时先调用 `Lifecycle.reclaimIdle`，成功后再准入一次：

- 候选：其他人、已核验运行、无在途响应、至少 60 秒（不超过空闲超时）没有请求，按最久未使用排序。官方页面打开时会持续请求，所以正在看页面的人不会被选中。
- 停止前经 `SetWorkObserver` 接入的本人引擎客户端完整观察，复用 `EvaluateIdle`：排队、下载、解析、校验、后处理、必须做种、未知或观察失败都保留。
- 对方正持有自己的启停锁时直接跳过，不等待，避免两个人互相等待。
- 最多停止一个实例；停止走原 `stopUser`，名额在确认退出后才释放。

满足 GPD-R-027“不抢占其他用户任务”：被停的实例没有任务，也没有做种。没有新增服务、依赖、配置项、排队或预算变化。复杂度为低。

### 69.2 测试与检查

`control/lifecycle_test.go` 新增 `TestFullAdmissionReclaimsOnlyQuietIdlePeer`：在途响应、30 秒内请求、下载、排队、后处理、做种、未知工作、观察失败、对方被锁定九种情况都返回容量不足且不停止；完全空闲且安静时恰好停止一次，新用户启动。`TestFullAdmissionWithoutObserverRefuses` 确认未接观察器时不回收。GPD-T-005 增加对应步骤、命令和断言，实现摘要已更新，Gopeed 用例页重新生成。

| 检查 | 结果 |
| --- | --- |
| `go test -count=1 ./modules/gopeed/...`、`go test -race ./modules/gopeed/control`、`GOOS=linux go vet ./modules/gopeed/...` | 通过 |
| `gen-test-case-docs --check`、`docs:check-requirements` | 通过 |

未验证：真实 Core/hostd 下回收后的停止与新实例启动、官方 UI 实际轮询间隔是否始终短于 60 秒。

### 69.3 个人限速运行中修改：待确认

评审时估为低复杂度，核对代码后更正为中高。原因：运行中引擎的宿主门控绑定启动时冻结的本人限额摘要（`RuntimeLimits.InstanceDigest`，含个人速率）。只改内核子类速率，下一次核验会因摘要不符而拒绝该实例。完整实现需要同时改：

1. Core 选择性更新（`managedRetainCandidates`）：仅个人速率变化时也允许保留实例。
2. hostd：新增管理员动作，校验旧门控后修改运行中子类速率并回读。
3. 运行时门控协议：允许 root 把运行中实例的限额摘要更新为新值。
4. 失败处理：激活新部署后若改速率或换摘要失败，实例必须按现有规则失效并停止，不能继续按旧限额运行。

这是跨 Core、hostd、门控三层的多阶段执行加失败恢复，按仓库规则须用户确认后再实施。较简单的替代：保持现状（改个人限速需停本人实例），只在管理界面提示受影响的人。

## 70. 限速、配额与页面方案确认（2026-11-22）

用户确认以下方案，替代 §69.3 的“运行中修改宿主个人限速”（不再实施）：

| 决定 | 内容 |
| --- | --- |
| 引擎版本 | 改用 Gopeed v2 预发布 tag；项目未发布，不兼容 v1.9.3 状态 |
| 补丁 | 能提交上游的先提 issue 再提 PR；合并前保留补丁并记录上游链接 |
| 个人限速 | 引擎实现（上游 #331），修改即时生效 |
| 全局限速 | 控制服务定期汇总实际速度，超额后为下载多的用户设临时上限 |
| 宿主限速 | 删除 HTB/IFB 限速代码；容器网络隔离保留 |
| 配置归属 | 运行策略由模块保存；部署参数和跨模块配置由 Core 保存；内存/CPU/进程数走通用资源限额（MODRES-R-029—R-034） |
| 页面 | 管理员页面（查看用量/速度、改限额、一键暂停，不看内容）；用户页面（上限内调整、看本人用量） |
| 磁盘用量 | 不单独限 Downloads；Home 与公共目录各建 btrfs 子卷，由 Core 设上限；Samba 在 btrfs 上启用 `vfs_btrfs`；非 btrfs 不提供用量限制，安装时提示 |

### 70.1 上游提交

| 补丁 | v2 现状 | 上游 |
| --- | --- | --- |
| 0001 本机套接字与默认权限 | v2 配置原生支持套接字；默认权限改由启动脚本设置 | 不提交；迁移时验证后删除 |
| 0002、0006 文件权限 | anacrolix/torrent v1.62 仍会改权限 | [anacrolix/torrent#1254](https://github.com/anacrolix/torrent/issues/1254) → [PR #1255](https://github.com/anacrolix/torrent/pull/1255)；合并后再给 Gopeed 提 PR 打开该选项 |
| 0003 暂停时停止做种 | v2 仍缺 | [GopeedLab/gopeed#1682](https://github.com/GopeedLab/gopeed/issues/1682) → [PR #1683](https://github.com/GopeedLab/gopeed/pull/1683) |
| 0004 配置先写盘 | v2 已修 | 不需要 |
| 0005 校验后才完成 | v2 已修 | 不需要 |
| 限速 | v2 没有 | [GopeedLab/gopeed#331](https://github.com/GopeedLab/gopeed/issues/331#issuecomment-7060194140) 已提方案 → [PR #1684](https://github.com/GopeedLab/gopeed/pull/1684) |

### 70.2 需求变更

GPD-R-001、R-029、R-030、R-032—R-035、R-037 按新方案改写；R-038—R-041 废弃，改由统一文件接入要求覆盖 Home 用量；新增 R-055—R-059。宿主限速的既有实机证据（§14 等）只作历史记录，不再计入验收。

### 70.3 删除宿主限速（2026-11-22，GPD-R-059）

| 改动 | 内容 |
| --- | --- |
| `internal/runtimelimits` | 只生成并核验 veth 上的 `clsact` + `flower` 丢弃规则；删除 IFB、HTB、`matchall` 重定向、停止者子类更新和内核类读取 |
| hostd 动作 | `runtime.limits.prepare` 只检查 `ip`/`tc`；删除 `ifb` 模块加载、共享池重建和选择性子类准备；结果去掉 `ifb_available`、`pool_verified` |
| 部署冻结 | `RuntimeLimits` 去掉全局与个人速率；单实例摘要（v2）不再包含其他用户和类序号 |
| Gopeed 配置 | 删除 `global_download_bps`、`global_upload_bps` 及用户策略的 `download_bps`、`upload_bps`；`file_serve_bps` 保留 |
| 测试目录 | GPD-T-002 改为验证仅隔离的网络程序并覆盖 R-059；GPD-T-021/023/024 退役；GPD-R-036 暂移出采用范围（只剩已退役用例覆盖） |

| 检查 | 结果 |
| --- | --- |
| `GOOS=linux go vet ./...` | 通过（仅既有的 `modules/mail/ingress` 锁拷贝提示） |
| `go test` runtimelimits、deployment、hostaction、jobexecutor、`modules/gopeed/...`、runner 相关子集 | 通过 |
| runner 全量 | 只有与本改动无关的失败：Postgres 临时存储需要 Linux 文件系统（本机 macOS）、`mail.native_inbound` 缺展示元数据 |
| 文档：需求/计划索引、需求覆盖、用例目录、模块文档、站点构建 | 通过 |

未验证：Linux 原生测试（`isolation_native_linux_test`、`native_linux_test`、hostd 原生测试、Gopeed 安装场景）需在 ln 隔离 VM 中重跑；旧的宿主限速实机证据作废。删除前的原文件保存在会话临时副本中，未进入 Git。
