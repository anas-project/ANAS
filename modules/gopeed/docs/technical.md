# Gopeed 技术说明

Gopeed 的 Hook 把 `max_running_users` 写入每用户实例模板。Core 在发布锁内核对 Docker 实际运行的实例数。新上限低于当前运行数时，发布返回 `managed_running_limit`，保留原部署和在途下载。管理员可先停止部分实例再发布。满足上限时，仅修改运行人数不会改变个人引擎配置。

每用户实例改名时，Samba 的 `inspect_identity` 可在身份解析结果中返回 `home_label`。Core 从已核验的个人挂载发现登录名变化，核对永久身份、域和账号 SID、UID/GID、容器来源与配置，停机后再核验授权。只有独立操作 `reconcile_home` 能移动原 Home。目标来自目录服务，调用方不能指定路径。Samba 在锁内核对目录对象、权限与归属登记，先持久登记目标，再以禁止覆盖的方式改名，同步父目录并复核原对象。中断后只按原记录重试。普通 SMB 登录、目录准备、查询和恢复均不能接管待处理的 Home。已有实例在 visit 或 activity 核验发现挂载失效时也会检查改名，普通策略读取不移动目录。Core 复用原编号和令牌，重新准备挂载并核验新容器。

共享网关将每个反向代理固定到本人的 Unix 套接字。转发前去掉客户端提交的身份、代理、后端选择和认证头，再注入该实例的令牌。返回浏览器前去掉后端 Cookie 和凭据头。

管理页位于 `/_anas/admin`。每次读取页面、脚本、状态或提交限速和暂停时，网关从当前会话取得永久身份，调用 Core 的 `instances/administrator`。Core 在工作区锁内核对部署、服务授权和 Samba 平台管理员组。没有新增后台轮询。目录不可用或身份不符时拒绝。写入还要求同源及会话 CSRF 令牌。管理请求不触发实例开通或唤醒，只显示网关已登记的所有者、就绪状态、速率和限额，不返回任务内容。个人页读取本人 Home 用量，管理员可按登记账号点选查询。网关从会话读取当前身份，向 Core 的 `instances/usage` 提交当前部署和目标实例编号。Core 依据登记表、当前目录权限和文件授权核验归属，跨账号访问需要当前平台管理员身份。hostd 只读核对 Samba 的 Home 记录和内核配额。页面显示整个 Home 的已用字节及实际限制。非 Btrfs、未启用统计、重新扫描或无法核实时显示不可用。个人速率原子写入 `/state/engine-rates.json`，已有调速循环应用；暂停仅对已就绪的实例调用引擎批量暂停。

个人下载设置位于 `/_anas/account`，可从实例控制台的应用设置或 Gopeed 账户菜单进入。读取和修改设置不会开通或唤醒引擎。账号取自当前会话，写入需要同源和防跨站请求令牌。个人可在管理员上限内设置下载速度、上传速度和并发数，速度填 0 跟随管理员上限。偏好和管理员速率保存在同一份策略文件中。就绪时页面显示活动下载数和实际速度，已保存的偏好与引擎读回值分开显示。只有打开任务页才会进入官方界面。

首次开通使用的目录准备服务必须声明 `pull_policy: never`。Core 在启动前核对这项设置及镜像名称。部署时应准备好本地镜像，首次访问不会拉取镜像。

当前网关从自身私有数据目录的 `engine-rates.json` 读取每秒字节数。字段 `global`、`default` 和 `users` 分别对应总速、默认个人上限和按永久身份指定的个人上限。每对上限都必须给出 `download` 和 `upload`，0 表示对应方向不限速。首次未配置时采用不限速。配置损坏时拒绝放行。引擎准备阶段串行写入并读回两个方向的上限，保留其他协议设置。控制服务每两秒按任务汇总实际下载与上传速度，超额时优先限制速度较高的实例，负载回落后恢复个人上限。浏览器文件取回仍独立限速。下文涉及共享带宽池的验证记录仅适用于历史版本。当前 hostd 负责隔离检查，不要求管理员准备带宽池。

首次访问使用部署清单中的冻结模板。Hook 固定下载目录白名单、任务上限和资源限制。Core 按永久身份选取覆盖设置，生成独立的 256 位随机令牌，填入引擎私有的 `config.json`。网关以只读方式挂载凭据、授权记录和启动时的登记文件，核对身份、编号与授权后才允许唤醒引擎。失败时保留登记，下次访问重试。旧版非空绑定和旧实例目录会阻止直接覆盖。

Gopeed 默认在后台任务结束且空闲后停止，也可选择常驻。Core 在工作区登记表保存运行策略、手动停止和管理员禁用状态。网关只允许当前用户修改本人策略。手动停止后，常驻策略也要等本人再次访问或启动。网关启动时先向 Core 查询策略并核验授权。管理控制台的 Module 页面可展开“每用户实例”，查看永久身份、权限、运行状态、运行策略、最近活动和内存。最近活动按唤醒请求及运行中每分钟至多一次的认证请求记录。无法核验时显示未知。管理员可停止、禁用或重新启用已就绪的实例，操作都保留数据。尚未开通完成的记录也可禁用或重新启用，禁用期间不重试。实例停止后，管理员可限定该实例只使用应用默认策略，原有自选策略随之清除。解除限制后用户可重新选择。

`APP_gopeed`、`APP_all` 或平台管理员组（默认 `Admins`）均可准入本人实例。关闭全局过滤本身不授予使用权。成员可直接访问本人实例，`users` 中未配置的成员使用默认限制和个人下载目录。明确禁用的记录拒绝访问。

服务镜像从共享构建上下文引入 internal/userinstance。

本版使用 LLNG、Samba FS 和受管 Docker。部署版本、协议范围和验收记录见[计划 §72.37](../dev-docs/plans/gopeed-module.md)。

通过门户应用详情或 `/_anas/instance` 查看本人实例。查看状态不会开通或唤醒引擎。启动、停止和重启需要同源表单及会话防伪令牌，操作对象取自当前会话。应用设置链接打开个人下载设置。恢复备份或快照时保留编号、凭据和进度，下次访问重新检查授权并准备引擎。尚未验证整机恢复。

## 配置解析

`config.Decode` 接受规范化后的 Module 配置 JSON，最大 1 MiB。所有容量与时间字段均须显式提供，启动/停止超时匹配通用运行时的 1—300 秒边界，低水位必须为正数；建议初值在安装引导中使用，读取器不自行填默认。顶层、默认策略、用户条目和覆盖均检查精确字段名、重复字段、null、类型及整数范围，错误不包含原始值。目录 anchor 校验为非零、小写规范 UUID，仅验证语法，不证明目录存在或当前准入。

`Policy` 使用整数 bytes/second、bytes、millicores 和 seconds。`Overrides` 通过可选整数区分省略与显式 0；仅带宽和下载目录额度允许 0 表示该层不限，全局池仍独立存在。默认和每用户内存额度必须可单独放入扣除控制面后的运行预算。配置记录名只用于管理，查询和合并按 anchor；禁用条目仍占开通人数。

`cmd/gopeed-config` 与 Hook 复用这一包。当前 CLI 从 stdin 读取 JSON，成功输出 `valid/configured_users/enabled_users/max_running_users`，非法输入退出 2 且 stdout 为空。其中受管凭据目录由管理员配置；它不接受任何运行时命令。

## 发布后端前的授权重检

原生引擎初始化可能包含耗时的 API 调用。`control.Lifecycle` 在初始化成功后、把实例标为可用并交付响应 lease 之前，重新核验当前登录会话和准入；成功的健康或设置回包不延长原来的授权。重检失败不交付后端，也不提前释放仍可能运行的名额；普通会话结束不等于停止后台工作，策略撤权仍由已有的持久停止待办处理并确认退出。

联动契约测试使用真实 TLS OIDC 签名、PKCE、nonce 验证、持久认证状态、真实 Unix HTTP 后端和当前生命周期。它验证人数与内存限制、普通退出保留任务、签名策略撤权取消实际长响应、准确主体停机确认后释放名额，以及伪造身份头不能选择其他后端。运行时动作在该测试中是明确替身，不能将其写成 Casdoor/LLNG、实际 Docker、正式 UI 或完整服务安装验收。

## 容量与空闲模型

`control.Capacity` 在互斥锁中按 anchor 合并预约，starting/running/stopping/unknown 都占运行名额，并按控制面加实例内存额度之和检查预算。失败或不确定的停止不释放名额；只有受信运行时确认进程退出后调用 `ConfirmStopped`。预约带控制面对象和递增版本号，旧停止回包不能释放后来的新预约。重启观察允许保留已超预算的旧实例，同时拒绝新增准入；不会启动或新建实例。

当准入明确返回 `control.ErrCapacity` 时，网关返回 HTTP 503、`X-ANAS-Download-State: capacity_full` 和“待活跃实例停止后重试”的提示。该提示不暴露其他账号、实例、任务或占用数字，不把运行时不可观察等其他失败伪装成容量不足；没有新增持久排队、抢占或自动提高额度。

名额或内存预算已满时，网关直接返回 `capacity_full`，不排队，也不会为新请求停止其他用户的实例。空闲检查仍按原定时间独立执行。

配置更新先验证总预算和活跃数量。运行中的用户策略变更要求先停止并协调实际限制，模型不把未应用配置假报生效；禁用立即禁止新的唤醒，但保留现有名额以便执行撤权停机。模型拷贝有效策略，不持有调用方可变配置映射。它只是可信控制面的本地协调，不是宿主强制资源限制，也不代替真实目录撤权或维护锁。

`control.EvaluateIdle` 要求请求静默超时、无在途响应、无排队/下载/解析/校验/后处理及保留做种。未知观测保留运行。UI 轮询延长请求时间，done 或零上传不能覆盖 SeedingRequired。原生观测按空闲候选时间触发，没有五秒全用户扫描；真实引擎与 Docker 停启仍待验收。

## 运行时接入

用户要求优先复用现有机制。具体提案见[运行时设计](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/docs/architecture/runtime.md)：由现有 anasd 校验服务身份和当前冻结部署，再走已有 Compose endpoint、项目归属和 workspace 锁。通用已登记实例接口已由 Gopeed Hook/manifest 与 HTTPS 消费者接线，已有实际 Docker/Core/hostd、原生 LLNG 与官方 UI 的有限组合验证；完整发布验收仍未完成。`runtime.instances_file` 在 apply 冻结服务映射，服务 token 按 workspace/Module 授权，写操作校验 inspect 返回的运行版本标识，防止旧 stop 影响新一次启动；检查真实观察的项目归属和配置 hash，失败不假报停止。现有 Module start/stop 会展开范围，不能直接授权下载入口调用。独立宿主助手提案已撤回，复用既有 hostd，不新增产品守护进程。

Core 通过通用实例、文件授权和宿主动作接口执行冻结模板。应用保存限速和任务并发偏好。


## 宿主网络：只保留隔离（2026-11-22）

宿主不再给 Gopeed 限速。`internal/runtimelimits` 只在每个已启动引擎的宿主 veth 上安装 `clsact` 和按前缀丢弃的 `flower` 规则，阻止访问内网地址和本机地址；不再创建 IFB、HTB 分类或 `matchall` 重定向。

- 管理员准备动作 `runtime.limits.prepare` 只检查宿主上的 `ip`、`tc` 工具，不再加载 `ifb` 内核模块或重建共享池。
- 部署冻结的 `runtime_limits` 只含剩余空间低水位和个人目录配额；单个实例的证明摘要只绑定本实例，增加或修改其他用户不会让运行中的实例失效。
- Core 配置删除了 `global_download_bps`、`global_upload_bps` 和用户策略里的 `download_bps`、`upload_bps`。浏览器取回文件的 `file_serve_bps` 仍由网关执行。
- 引擎执行个人限速（[GopeedLab/gopeed#1684](https://github.com/GopeedLab/gopeed/pull/1684)）。总速超限时控制服务临时调低个人限额，负载回落后恢复。策略由模块持久保存。

下文标注“历史”的 HTB 章节只记录当时的实现和证据，不再描述当前行为。

## 实例 API 消费者与生命周期协调

`runtime.NewClient` 接收受信部署提供的 HTTPS origin、workspace、deployment ID 和只读凭据目录内的 token 文件。每次操作重新读取凭据，支持 anasd 原子轮换；不要单独 bind token 文件。客户端固定调用本 Module 的登记实例接口，仅支持 inspect/start/stop，不接受 Docker endpoint 或命令。使用既有 CA 校验的 HTTP transport，不携带浏览器 Cookie，不跟随任何重定向；响应限 4 KiB，严格核对字段、部署、实例和运行 generation。原始服务错误、路径与凭据不会进入返回诊断。

写操作只尝试一次，request_id 用于审计关联。超时、权限变化或回包丢失都不能证明进程退出；后续先 inspect，不盲目重放旧 start/stop。客户端本身没有自动创建服务身份、交付 token 或配置监听地址的能力，管理员配置服务身份后由既有 Manager 交付 token，Hook 已挂载专用凭据目录；服务身份自动登记仍待完成。

`control.NewLifecycle` 接收私有的 anchor→instance 绑定和实时 `Admission` 回调；启动时逐一 inspect，未知状态和已禁用但存活的实例仍占用名额，不自动唤醒。恢复后的超额状态如实保留。按用户的锁串行协调申请和停止，全体用户共用原子人数/内存准入。每次申请、启动前及健康发布前重查授权，只有宿主启动证明和引擎 API 就绪后才返回 `Lease`。无 Docker healthcheck 的 running/none 需在唤醒时通过原生配置/API 校验；不能仅凭 none 提前开放。若进程在控制面之外启动，重新查询时会将其补计入预算。

网关应对每个已授权请求调用 `Acquire`，用 `Lease.Context()` 执行上游 I/O，并在整个响应（包括实时流和文件传输）结束后 `Close`。在途登记与空闲停机使用同一用户锁，避免取得健康结果后尚未计入活动就被停止。`Close` 只释放响应，不停止实例。`StopIfIdle` 从可信适配器读取 `Work`，请求时间与在途数由协调器自己统计，不能让引擎或浏览器自行报告。控制面重启后重新等待一个完整空闲窗口，不把探针算作用户请求，也不把恢复实例永久留在“活动未知”。

`Revoke` 先禁止本人后续申请，并取消本人现有响应及正在等待的启动，再按当前运行 generation 停止本人实例；不操作其他用户。上层必须先持久撤销 IAM/本地会话，并对停止失败安排有限重试；普通退出只撤销会话，不能调用这个方法。本地运行时撤权锁在进程内；新的 auth 层持久保存撤权界线。显式恢复经 Readmit 的新认证和已停止核对，普通请求不能清除锁。`Reconcile` 只查询并收敛名额，不重放写动作；只有确认 created/exited 才释放，dead/removing/失败均保守保留。

入口只有在核验授权并确认本人引擎健康后才转发。缺少执行证明时拒绝访问。


## OIDC 与账号状态

协议实现复用从 Mail 提取的 `internal/iamoidc`；Mail 保留原有 facade，Gopeed 直接调用共享客户端。没有新增 LDAP 连接、数据库或 Redis。请求使用公共客户端、S256 PKCE、nonce、单次 state 和独立浏览器 Cookie 绑定；discovery/token/JWKS 校验 HTTPS 与原有 CA，不跟随重定向、不转发 Cookie。用户主体必须为非零的规范 anchor，不按邮箱或用户名认领资产。

`auth.Server` 对 UI/API/文件请求建立同一用户上下文，写请求要求精确 Origin。浏览器会话只在内存，Cookie 为 Secure/HttpOnly/SameSite=Lax、host-only，进程重启后旧 Cookie 无效；会话到期会取消在途请求。持久的 `revocations.json` 保存发行方、client、原始策略 cutoff、普通登出范围、重放界线、停止待办和显式恢复状态，不保存 access/id token 或浏览器 Cookie。0600/0700、单进程锁和原子 fsync 失败会拒绝认证；旧状态缺失或损坏时不重置。

普通应用/IAM 登出只撤销匹配会话并取消响应，不停止后台实例；同时提供 subject+sid 时精确匹配二者。策略撤权仅消费签名、受众和 iss/sub 范围验证后的 CAEP `session-revoked` policy 事件；按原 event_timestamp 判定，不用重试投递时间覆盖。晚于 cutoff 的重新授权不会被迟到旧事件误停。Module `enabled=false` 或取消开通也持久记录本地边界，重启、重新 enabled 都不清除恢复要求。

撤权后的旧认证时间会触发一次 `prompt=login,max_age=0` 重新认证；Provider 仍返回旧时间则拒绝，不循环放宽。新登录后仍需 `POST /_anas/resume`（Origin+CSRF），确认本人实例已经停止后才能清除恢复锁；这个动作本身不启动容器。服务主循环读取持久停止待办并重试受限停机，成功才确认同一 cutoff。真实 Provider 传播时限、字节级流终止、用户恢复界面与完整双向登出仍未正式验收。

## 文件接入与跨 UID 通信

Hook 通过 `runtime.user_instance_file` 声明 `user-instance.json`，使用 `file_access/local_posix`。Core 核验目录身份、组及挂载对象后准备本人的 Home/Downloads 和明确授权的共享 Downloads。共享目录可以只读，网关只接收目标名称和访问方式。

引擎按 Samba UID、GID 和附加组运行。配置以只读方式挂载，状态仅供本人引擎写入。启动时核验进程、挂载和当前授权。套接字建立及替换时只向控制账号授予必要权限。缺少原凭据时拒绝认领已有数据。

## 安装与构建边界

18 个参数中有 15 个由模块提供默认值。Gopeed 未设置时默认允许 8 人、同时运行 2 人，总内存预算 1.25 GiB，每人存储 100 GiB，全局文件取回 8 MiB/s。可在高级设置中调整。在以 root 运行、启用宿主操作的 LAN 控制台初始化时，文件接入固定使用 `local_posix`。选择 Gopeed 并最终确认后，系统自动配置当前工作区的服务授权、HTTPS 地址和凭据目录。需要重启时请保持页面打开，控制台会自动继续。首次部署时由 Lego 签发证书，请确保容器能解析并访问 `anas.<应用基础域名>`。仅授权本工作区 Gopeed 的 `runtime.instances.control`。受管目录只读挂载，令牌由服务管理器轮换。

控制面使用非 root 工作区账号。每个引擎使用 Samba 核验的个人身份。Core 在启动前准备获准的目录、状态和套接字权限。

一个 `anas-gopeed:0.1.0-r2` 镜像包含控制入口、引擎及 PID 1 门控程序，共享只读镜像层。每用户容器先运行 `/file-access-guard /engine-guard`，宿主放行后启动 Gopeed；两者同受该容器的 CPU/内存/PID 预算约束。引擎和 UI 固定 v2.0.0-beta.4（`ebfd113360cc72a0713dc660d26182ba79e0ac3d`，Flutter 3.41.6）。0001 要求 API 令牌，每次启动随机生成不对外提供的 Web 密码，只监听 `/run/gopeed/api.sock`，umask 为 0077。0010 改用 torrent v1.66.2 的权限选项（[上游 #1255](https://github.com/anacrolix/torrent/pull/1255)），移除 0002、0006。创建文件和目录时分别请求 0666、0777，再由个人目录的 umask 或公共目录的默认 ACL 限制。KeepFileModes 保留已有权限。节点状态统计同步采用新版接口要求的 v2 位图类型。0003、0008 显式停止已完成种子，先持久化再报告空闲。0007 加入引擎限速。此标签已包含 0004、0005 所需修复。见[补丁来源](../dev-docs/plans/gopeed-module.md#712-应用组与引擎核验)。下文 v1 构建记录仅为历史证据。整体发布审阅仍未完成。0009 在生产模式创建任务前校验显式目标目录，启动时再次核对最终目录。目录白名单启用时只接受规范绝对路径。Flutter 构建仅浅拉取上游锁定的 flutter_inappwebview 提交 d579215760e1c1e58a4ff7601a6055b5e6adf8e8，核对提交号后供 Pub 在构建阶段读取，保留原锁文件。 0001 的私有通信适配与 0009 的下载目录预检由 ANAS 本地维护。升级 Gopeed 时重新检查这两项，上游提供等效保护后移除。

Flutter 是构建期依赖。原 Dockerfile 已构建包含官方 UI 和公共下载目标的 linux/amd64 镜像。隔离客户机中两名用户经 LLNG 登录并下载文件，正式入口的 HTTPS 任务使用原镜像证书库，取回的文件与独立核验的源文件一致。范围与限制见[验收记录](../dev-docs/plans/gopeed-module.md#7234-可信-https资源触限和模块停止移除2026-12-22)。

`service/main.go` 已接通认证、anasd、实例协调、策略停止待办与实际执行证明。缺少所需配额、空间或本人启动证明时仍返回 503；后台引擎不依赖 ANAS 高频续期。健康探针只表示认证控制进程可用，不表示下载就绪。按空闲候选时间触发的后台检查已接线，并在真实引擎的做种/空闲链路中实测（计划 §46）；没有把配置值冒充实际限额。

## 管理员限额与实际用量

人数、带宽、CPU/内存/PID 和文件配额继续只由管理员配置。已登录用户可 `GET /_anas/policy` 读取本人 `configured_policy`，其中速率合并个人与全局上限；这是配置上限，不是执行证明或保留带宽。写请求拒绝，不能通过 query/header 选择别人，也不返回人员清单、凭据或他人用量。

`gateway.FileBandwidth` 在固定文件代理响应上执行全局共享桶及本人桶，所有设备、Range、并发文件流共用。按响应正文 bytes 计量，每桶突发最多 min(32 KiB, 一秒额度)，0 表示该层明确不限。取消/撤权会中断等待；不会为每个连接重新发放全局额度。它不限制引擎 HTTP/BT 上下行，不能据此开放缺少宿主执行的入口。

`engine/client` 固定读取本人 Unix socket 的 info/config/extensions/tasks，版本必须为 2.0.0-beta.4，响应严格限于 64 KiB，拒绝重复字段、缺失值与重定向。ready/wait、running（含解析/校验）和解压 queued/waitingParts/extracting 均保留实例；BT uploading=true 即使 done/零上传也保留。脚本、webhook、扩展或不可完整观测的自动后处理保持未知，失败不停止。后台扫描只覆盖占用名额的实例；探针不延长用户活动，撤权可以取消正在持锁的观测。恢复实例从观察开始重新等待完整空闲窗口，人工暂停不被继续。

`runtime.limits_file` 与当前 file_access 个人写用途和受管实例一起冻结至 v5，不再接受 private grant 双轨输入。仅核对当前 Provider 授权的实际目录；不使用原 registry、创建子卷或改写现有文件归属。共享池、接口限制及启动证明仍须独立核验。

<!-- generated:module-identity:start -->
> 状态：当前实现；对应 `0.1.0-r3` / `anas.module/v1`.
<!-- generated:module-identity:end -->

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `gateway` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-gopeed:0.1.0-r3` | `` | 0 |
<!-- generated:compose-topology:end -->

## 配置契约

| 路径 | 类型 | 约束 | 默认值 | 默认来源 | 环境变量 | 输入必填 | 必须解析 | 敏感 | 可编辑性 | 影响 | 作用 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `gopeed.controller_memory_limit_bytes` | int | `>= 1` | `268435456` | `static` | `GOPEED_CONTROLLER_MEMORY_LIMIT_BYTES` | 否 | 否 | 否 | 是 | `container_recreate` | 入口内存额度（字节）; 请根据主机容量调整，数值必须大于零。 |
| `gopeed.default_user_policy` | string | `max length: 1048576`; `format: json_object` | `{"cpu_limit_millicores":1000,"file_serve_bps":4194304,"max_running_tasks":2,"memory_limit_bytes":536870912,"pids_limit":128,"storage_quota_bytes":107374182400}` | `static` | `GOPEED_DEFAULT_USER_POLICY` | 否 | 否 | 否 | 是 | `container_recreate` | 默认用户策略（JSON）; 管理员维护的 JSON；按稳定 anchor 绑定用户，省略的覆盖继承默认值，显式零遵守文档单位。 |
| `gopeed.domain_prefix` | string | `length: 1..63`; `pattern: ^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$` | `downloads` | `static` | `GOPEED_DOMAIN_PREFIX` | 否 | 否 | 否 | 是 | `container_recreate` | 子域名前缀; 与应用基础域名组成 HTTPS 访问地址。 |
| `gopeed.file_access_interface` | enum (`local_posix`) | — | `local_posix` | `static` | `GOPEED_FILE_ACCESS_INTERFACE` | 否 | 否 | 否 | 否：`` | `immutable` | 文件接入接口；固定 local_posix，由平台解析 Provider 并核验身份与挂载。 |
| `gopeed.global_file_serve_bps` | int | `>= 0` | `8388608` | `static` | `GOPEED_GLOBAL_FILE_SERVE_BPS` | 否 | 否 | 否 | 是 | `container_recreate` | 共享文件取回速率（字节/秒）; 全体用户合计的字节/秒上限；明确填写零只取消这一层限制。 |
| `gopeed.iam_protocol` | enum (`oidc`) | — | `oidc` | `static` | `GOPEED_IAM_PROTOCOL` | 否 | 否 | 否 | 是 | `container_recreate` | 登录协议; 本候选仅接入 OIDC，使用稳定 anchor 识别人。 |
| `gopeed.idle_timeout_seconds` | int | `>= 1` | `600` | `static` | `GOPEED_IDLE_TIMEOUT_SECONDS` | 否 | 否 | 否 | 是 | `container_recreate` | 空闲等待（秒）; 单位为秒；停止还要求没有在途响应、后台任务或需要保留的做种。 |
| `gopeed.max_running_users` | int | `>= 1` | `2` | `static` | `GOPEED_MAX_RUNNING_USERS` | 否 | 否 | 否 | 是 | `container_recreate` | 同时运行人数; 请根据主机容量调整，数值必须大于零。 |
| `gopeed.max_users` | int | `>= 1` | `8` | `static` | `GOPEED_MAX_USERS` | 否 | 否 | 否 | 是 | `container_recreate` | 开通人数上限; 请根据主机容量调整，数值必须大于零。 |
| `gopeed.min_free_bytes` | int | `>= 1` | `2147483648` | `static` | `GOPEED_MIN_FREE_BYTES` | 否 | 否 | 否 | 是 | `container_recreate` | 剩余空间低水位（字节）; 请根据主机容量调整，数值必须大于零。 |
| `gopeed.revocation_max_seconds` | int | `>= 1` | `300` | `static` | `GOPEED_REVOCATION_MAX_SECONDS` | 否 | 否 | 否 | 是 | `container_recreate` | 撤权时限（秒）; 要求的撤权传播时限（秒）；策略撤权会停止工作并保留文件。Provider 实测仍待执行。 |
| `gopeed.runtime_memory_budget_bytes` | int | `>= 1` | `1342177280` | `static` | `GOPEED_RUNTIME_MEMORY_BUDGET_BYTES` | 否 | 否 | 否 | 是 | `container_recreate` | 总内存预算（字节）; 请根据主机容量调整，数值必须大于零。 |
| `gopeed.service_api_credentials_dir` | string | `max length: 4096`; `pattern: ^/[^\r\n]*$` | — | — | `GOPEED_SERVICE_API_CREDENTIALS_DIR` | 是 | 是 | 否 | 是 | `container_recreate` | 受管凭据目录; 复用现有 anasd 对本工作区和 Gopeed 的服务授权。挂载受管凭据目录，不单独挂载 token 文件；此处不填写 token。 |
| `gopeed.service_api_url` | string | `max length: 2048`; `pattern: ^https://[^/?#]+/?$` | — | — | `GOPEED_SERVICE_API_URL` | 是 | 是 | 否 | 是 | `container_recreate` | anasd HTTPS 地址; 复用现有 anasd 对本工作区和 Gopeed 的服务授权。挂载受管凭据目录，不单独挂载 token 文件；此处不填写 token。 |
| `gopeed.service_api_workspace` | string | `pattern: ^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$` | — | — | `GOPEED_SERVICE_API_WORKSPACE` | 是 | 是 | 否 | 是 | `container_recreate` | anasd 工作区标识; 复用现有 anasd 对本工作区和 Gopeed 的服务授权。挂载受管凭据目录，不单独挂载 token 文件；此处不填写 token。 |
| `gopeed.startup_timeout_seconds` | int | `1..300` | `60` | `static` | `GOPEED_STARTUP_TIMEOUT_SECONDS` | 否 | 否 | 否 | 是 | `container_recreate` | 启动超时（秒）; 等待启动和健康确认的最长秒数；失败不开放后端。 |
| `gopeed.stop_timeout_seconds` | int | `1..300` | `30` | `static` | `GOPEED_STOP_TIMEOUT_SECONDS` | 否 | 否 | 否 | 是 | `container_recreate` | 停止超时（秒）; 运行时停止超时秒数；未确认退出仍占名额。 |
| `gopeed.users` | string | `max length: 1048576`; `format: json_object` | `{}` | `static` | `GOPEED_USERS` | 否 | 否 | 否 | 是 | `container_recreate` | 个人设置（JSON）。未设置覆盖的授权成员使用默认额度和个人下载目录。 |

首次自动开通时，Core 为每个实例生成独立随机 API 令牌并填入冻结模板。网关只读挂载令牌目录。恢复时一并核对实例登记、令牌和持久文件。GOPEED_INSTANCE_BINDINGS 属于旧预配流程，不支持手工删除凭据或原地轮换。

## hostd 资源准备与启动核验

任务队列保留管理员共享池准备、额度核验与只读检查入口，服务启动另有受限 guard 放行。请求仅传 workspace/module/instance/deployment、generation 和 limits digest；目录、身份及限额来自当前冻结部署和 root-owned receipt。正数硬限没有 Provider 能力时返回不支持；显式零仅核验实际后端，不修改 quota 或归属记录，额度动作的 Changed 为 false。

普通用户启动经既有服务授权调用预检查和受限放行任务，绑定冻结限制与实际实例版本，
不加载内核模块。缺少真实 veth/共享池、启动证明或本地空间保护时仍拒绝。此阶段未安装/升级任何宿主 hostd 或修改现有 ln 容器。

非 root 接线采用管理员登记的固定服务 UID/主 GID。安装器可用
`ANAS_RUNTIME_SERVICE_USER` 选择已存在的专用账号；默认 root 安装不变。登记账号只获
已登记且归本人所有工作区的 runtime 动作与本人结果查询，不能调用 Incus/同步/确认。
Gopeed 容器不挂 hostd socket。升级保留身份，拒绝隐式迁移非空控制状态。

## 启动与连续空间保护

root 管理员以 `workspaces[].runtime_file_access_root` 登记准确 `<workspace>/userdata`，旧字段不接受。`anas-hostd --runtime-write-profile` 只输出 systemd drop-in，不安装或重载；当前后端不修改用户文件，因此 workspace 和 userdata 均只读绑定，不添加 ReadWritePaths。网络写操作不意味着需要 user-data 写权限。

启动先检查真实配额、共享池及空间，再启动等待中的 PID 1。hostd 绑定真实内核 PID/UID、
冻结 generation/digest、veth 和过滤规则后放行；失败经现有 anasd 停止本人实例。
门控仅 root 可放行/撤销，服务账号只能读取本人实例状态；FD 路径支持较长工作区路径。

门控每 100 毫秒读取实际剩余空间，低于阈值或无法读取时暂停本 PID 命名空间的负载，
空间恢复后在原启动证明下继续。正常停机给引擎有限退出时间；不删除任务或文件。
这是有检测间隔的低水位保护，不是物理空间硬预留。配额本身仍由内核实施。

已撤回两秒续期、十秒到期门控和每分钟逐用户放行巡检。启动、策略变更与恢复时核验真实限制；稳定请求复用本次已核验 generation，不调用 anasd/Docker。代理连接实际失败才将其失效，下一次请求先解析未知状态，不盲目重放写操作。请求仍检查当前会话/准入并记录在途活动。

每次已授权代理请求在 Acquire 成功后读取本人门控 socket 状态，用于空间不足提示与拒绝转发。该读取只核验固定服务 UID，不作为 root 启动授权证明；跨 PID 命名空间的诊断不能替代 hostd 对实际 PID/UID 的核验。空间低水位不清除已安装限额，也不触发逐请求完整宿主重查。

停止待办持久提交后唤醒原 worker，成功确认后不再处理，只有失败才退避重试。空闲检查只有在无在途响应且静默等待到期时才读取真实 Work；仍忙或未知时，下次候选至少再等一个配置空闲窗口。未完整观测的做种/扩展继续保留实例，不把未知当空闲。没有五秒全用户扫描或五秒引擎进程探针。

唤醒时通过原生 API 应用并回读 maxRunning 和 /downloads 默认目录，保留其他完整配置；浏览器仍不能写受管设置。该配置接线不修改原生API；后续BT文件权限补丁另见下文。PID 1 的 socket 关闭和孤儿回收已改为取消/子进程事件触发，100ms 空间保护采样仍保留。

anasd 每小时仅复用原存储清理完成至少一小时的内部 guard 历史，不观察用户实例，不生成检查作业。普通 inspect 不写动作 admitted/observed 审计；真实变更及异常审计保留。旧安全审计、未知、补偿未完成及普通管理任务不在删除范围。

并发上限由二降为一后，未完成的 HTTP 任务重启时保持暂停。用户点击继续后，最后选中的任务可能优先运行，另一项排队。见[重启与恢复实测](../dev-docs/plans/gopeed-module.md#7238-降低并发后的重启与恢复)。

## 历史验证记录

以下各节保留不同开发阶段的测试范围。预配实例、旧版补丁及旧版运行限制仅适用于对应历史制品。当前部署使用本页开头的首次自动开通规则，验收结论见[实施计划](../dev-docs/plans/gopeed-module.md)。

## 实际 Docker/Compose 与固定引擎子集（2026-11-08）

真实 Docker 验证确认 CHOWN/DAC_OVERRIDE/FOWNER 三项能力足够运行当前应用准备任务。一次实际失败也暴露了配置挂成 RW 时启动入口仍执行应用的问题；现已在 file-access-guard 执行前强制准确配置 RO mountpoint，RW、父目录扩大和子挂载覆盖都拒绝，反例确认负载没有产生文件。

通用 Core 经真实 Compose 的 prepare/create/start 与重复准备已通过，人员仍为合成账号；不能称为真实 AD/SMB 完整安装。固定 commit `a5cd53f94c18ac65add684b1113fa5f0b47cc4da` 加当前 listener 补丁的 Gopeed API 构建已完成 HTTP 下载、实际个人 UID/GID/0600、同任务停止重启、socket 重建、不同 UID 控制面连接及拒绝第三用户/错误 token。此测试版只放置明确的 UI 占位页，不计正式 Flutter UI；测试 root 直接放行 guard，不代替 hostd 网络/配额准入。HTTPS/BT、OIDC、共享与备份恢复仍待验证。

可重复入口为 `test-env/fixtures/file-access-install/run_vm.py`。驱动必须显式给出已校验资产及独占新输出目录，只创建无网卡/共享的 VM；默认测试通用文件/Core，可选 `--gopeed-binary` 加实际引擎。命令、源码/二进制摘要、初次失败与最终结果统一见文件层计划 §10 和本 Module 计划 §27。

### 真实 Provider 身份的下载子集

在同一新建离线 AD/成员仍运行时，真实 Provider ensure 返回的身份、附加组、用途目录对象及 ACL 观察已原样用于 Gopeed。普通与单引号账号分别使用各自实际 Winbind UID；三能力准备、文件 guard、HTTP 下载、重启任务/文件保留及跨 UID socket 均已执行。普通账号通过 SMB 读回同一下载内容。测试没有为实际目录改属主，也没有把单引号路径替换为下划线。

较早的该子集采用 root-only 测试交接与 fixture guard release；§12/§29 当时的单引号 SMB 失败已在后续原生会话实现中解决，原始失败基线保留。当前已验证真实 Provider→Gopeed 与 SMB 同文件访问，但不能把它与另一独立启动测试拼成完整生产登录结论；最新独立 Core/job/hostd 验证见下节和本 Module 计划§34。

## 实际 Core／任务队列／hostd 启动准入（2026-11-09）

隔离安装测试现可增加 `--gopeed-admission`，配合明确的固定 `--gopeed-binary`。该新用例的引擎放行不直接调用 root guard，而是由非root Core读取当前v5文件/限制声明，经已有 `HostActionService`、任务journal/lease和实际 `anas-hostd` 完成。hostd核对root登记、受保护receipt、实际UID/组/挂载/PID、共享池、veth过滤与空间，随后才放行引擎。限流能力仍属于Gopeed，不成为通用文件层依赖。

Core在任何启动尝试之后遇到错误，都以写前核验的原始容器ID停止并读回同一ID的PID=0和exited/created状态；不再依赖可能已改变的Compose名称或配置。启动返回不明、放行失败、放行后的授权失效及最后审计失败都进入该补偿。stop命令成功本身不代表退出；无法确认时返回outcome_unknown，不返回可用路由，也不删除文件或其他服务。Docker缺少Health字段时只将health视为none，其他身份/配置校验不变。

共享HTB子类的1字节每秒借用速率原来搭配固定16KiB burst，会被实际tc以burst out of range拒绝。当前分别按rate和ceil计算burst/cburst，最多一秒的对应速率信用且上限16KiB；不改变全局/个人上限或借用速率，也不作公平带宽保证。hostd异常仅记录固定阶段名称，不回显请求、目录身份、路径、凭据或上游原始错误。

实际子集完成151552字节HTTP下载、原任务停止重启及文件保留，文件属主20001/20000、0600，控制面1000。未准备共享池时不能启动；运行中管理员重建池被拒绝且原ready证明仍有效；低空间或不支持正数硬限在启动前拒绝。真实放行之后模拟grant撤销及最终审计失败，确认引擎停止，而Provider、controller和HTTP源保持原ID/StartedAt并继续运行。

范围必须区分：此用例采用合成人员加生产DirectoryPreparer，测试PID1提供真实Accept=yes文件描述符和内核凭据，但不使用正式systemd unit/sandbox。它不验证正式HTTP服务token授权入口、OIDC/Flutter UI、多用户预算、持续目录事件撤权、BT/做种、饱和稳态限速、正数硬配额或完整恢复。原先真实AD/SMB下载子集是独立证据，不能据此将完整GPD矩阵计为完成。执行输入、失败基线、最终结果见[实施计划§34](../dev-docs/plans/gopeed-module.md)。

### 原生 systemd 模板验证

原生 x86 KVM 中已执行仓库原始 hostd 服务模板和生产生成的只读文件 profile。相同服务隔离环境中的启动前探针实际验证工作区写入返回 EROFS、未登记 Home 不可见、NoNewPrivileges 生效；随后真实 Core、任务队列和 hostd 完成下载/重启及晚期授权/审计失败停机，没有放宽模板或跳过配置摘要。

该验证没有调用公共安装器的下载/安装流程，也没有运行真实 anasd HTTP 服务或完整 Gopeed 网关/IAM/UI；人员为合成身份，固定引擎为 API 测试构建。与上述真实 OIDC/Unix 代理契约测试的运行时替身应分别理解，不能合并为完整生产验收。当前结果、失败轮次和边界见[计划 §35](../dev-docs/plans/gopeed-module.md)。

## root 管理服务与非 root 文件控制面

`anasd` 的 TLS 私钥维持 root-owned 0600。受管实例调用不再要求管理进程 UID 等于应用控制面 UID：root 管理器仅在已登记工作区中读取现有私有 runtime projection，按工作区实际属主核对 ControllerUID，并锁定已有生命周期文件。准确目录对象、属主、0700父目录与0600单链接文件均不符合时拒绝，缺少状态不自动补建。准备流程仍由已授权的非 root 工作区控制面执行，引擎继续使用 Samba 身份；通用 securefs 规则未被放宽。

服务配置允许既有 `runtime.instances.control` 权限，仍只匹配已登记 workspace 和 Module。它不能准备宿主网络池、创建容器或执行命令。HTTP组合的实际测试和未验收边界见配套计划§36；不把本段源码支持说明视为正式IAM/UI及完整产品验收。

运行配置使用既有安全只读接口打开，仍校验私有权限、当前属主和单链接对象；不再请求O_RDWR导致只读配置挂载启动失败。启动诊断只输出固定阶段（配置、信任、文件绑定、认证、生命周期等），不反射参数、路径、token或原始错误。


## 原生 IAM 与官方 UI 联合验证

应用发起退出先撤销自己的会话，再返回标准 OIDC end-session URL；URL 只包含 client_id、已登记回调和一次性 state，不带 ID/access token。固定 LLNG 2.23.4 在没有 id_token_hint 时会显示原生确认页，即使 RP 配置了 LogoutBypassConfirm，也不能据此假定直接跳回。浏览器必须完成提供方确认，应用回调还要验证原浏览器绑定与 state；不通过发送令牌或关闭提供方校验来跳过确认。普通退出不停止后台引擎。

`GPD-T-010` 是原生 LLNG 2.23.4 Demo 认证、Gopeed 1.9.3 官方 UI 与真实 anasd/Core/systemd hostd 的联合子集。UI 从已核验摘要的固定官方发布包读取，逐文件核对后嵌入同一源码提交的 Unix socket 引擎；测试同时比对浏览器实际收到的关键资源，并由真实 Flutter 表单创建任务。它不是 API 占位页，也不表示本轮重跑了 Dockerfile 中完整 Flutter 构建阶段。

测试仅在 ln 新建 KVM 客户机内运行。独立 Docker 导入九层镜像有单独的有限设置时限，普通受管动作超时不变；原生 nginx 生效配置必须监听测试登记的端口，discovery 要精确匹配 issuer，LLNG 后台 TLS 请求通过只读 CA 文件验证。浏览器只走本轮 loopback 转发并固定证书 SPKI，阻止外部资源。失败页面诊断不保存授权码、Cookie 或 JWT，原生访问日志只留在私有证据目录，不打印进常规测试输出。

人员及文件身份仍为明确的测试数据，非真实 AD 与正式 LLNG Module 镜像；也未验证 Casdoor。此子集不替代官方 UI 的全部功能、目录事件、共享、硬配额及恢复验收。中断恢复、失败轮次、最终运行结果和 ln 原资源保护证明以[实施计划 §38](../dev-docs/plans/gopeed-module.md)为准。


### 账户菜单与会话失效

官方 Flutter UI 保持原样构建。网关只在本人已授权的 `GET /` 首页响应里，于 `</head>` 前加入一个同源脚本标签 `/_anas/shell.js`；为此该请求固定以 identity 编码、不带条件/Range 头向引擎读取完整首页。首页无法加入（压缩、非 HTML、超过 1 MiB、无 `</head>`）时返回 503，不提供缺少退出入口的界面，也不把它当成引擎故障。其他 Flutter 资产、API 与文件响应不改写。

`/_anas/shell.js` 由认证层对任何有效会话提供（包括待恢复状态），恢复页和做种页也加载它。它在页面顶部中间显示“账户”菜单：打开 Gopeed、做种管理、退出登录。退出先读取本人 CSRF，再走既有 `POST /oidc/logout` 和 IAM end-session；失败只提示重试。菜单语言跟随页面或浏览器语言（英语、简体/繁体中文）。

在官方 UI 中，该脚本观察同源 XHR/fetch：401 时整页转到 `/oidc/login`，避免官方前端跳到 ANAS 已禁用的用户名密码页；带 `X-ANAS-Download-State: resume_required` 的 403 时转到 `/_anas/recovery`。认证层只在本人会话有效但仍需显式恢复时设置该头。未登录的顶层页面加载（`Sec-Fetch-Mode: navigate` 的 GET）同样跳转登录；其他未登录请求仍为 401。脚本没有轮询，不保存凭据，不选择用户，不接受外部返回地址。浏览器内只做过固定桩页验证，官方 Flutter UI 中的实际布局和 LLNG 退出仍待实机验收。

### 状态页、冷启动与拒绝提示

顶层页面加载（`Sec-Fetch-Mode: navigate`，或无该头时 `Accept` 含 `text/html` 的 GET）遇到已知结果时返回本地化页面（英语、简体/繁体中文），API、资产和文件请求仍保持原纯文本，并统一带 `X-ANAS-Download-State`（`capacity_full`、`space_low`、`unavailable`、`managed_setting`、`target_denied`、`resume_required`）。页面和头只描述本人状态，不含身份、路径、其他用户或后端诊断。

| 场景 | 页面 |
| --- | --- |
| 已通过 IAM 但未开通下载服务（登录回调 403） | 说明未开通并提供“换一个账号”（`/oidc/login?reauth=1`）；不建立会话 |
| 回调参数、绑定 Cookie 或令牌交换失败（401） | 登录未完成，提供重新登录 |
| IAM 退出回调成功 | 已退出，说明后台下载和做种继续，提供重新登录 |
| 容量已满、空间不足、服务不可用（503） | 原因说明和重试链接，文件与任务保留 |

`/_anas/status.css` 是公开静态样式（与恢复页相同），使无会话的状态页也能显示。冷启动时，`GET /` 的页面加载若本人引擎未处于已核验状态（`Lifecycle.Ready`，只读内存标记，不加锁、不唤醒、不探测），立即返回 202 “正在启动”页；页面脚本 `/_anas/status.js`（需会话）发一次同源 `POST /_anas/wake`，网关按正常 `Acquire`、宿主核验后返回 204，再整页回到 `/`。唤醒失败按状态头显示原因；401/待恢复分别转登录和恢复页。没有轮询或自动重试。

官方设置页会把主题、语言等随整个引擎配置一起 `PUT /api/v1/config`，ANAS 继续拒绝写入，但账户脚本会提示“此设置由 ANAS 统一管理，修改未保存”；保存目录被拒绝时提示可用目录及 8 层子目录规则；容量、空间与服务不可用同样提示。同一提示 30 秒内不重复，12 秒后自动隐藏，可手动关闭。做种页把待恢复（`resume_required` 或 stop pending）与会话失效分开提示，其他 403 显示操作失败；恢复页在恢复确认前隐藏“做种管理”链接，避免链接回到恢复页。

### 真实目录与同源文件身份的联合测试

新增可选的新客户机用例把临时Samba AD、成员Winbind、当前Samba文件CLI、原生LLNG及当前目录插件和官方UI接在同一条控制链上。LLNG从LDAP取得真实anchor；Core使用同一域返回的实际UID/GID/附加组和目录对象，不把静态测试身份投影成所谓真实目录。

移组/停用仅由客户机内部的固定测试操作执行，经真实DSDB审计和既有事件规范化交付LLNG watcher；应用接收原生签名通知后沿已有anasd/hostd停止本人实例。测试没有新增远程管理接口、直接生成撤权token或关闭授权检查。此用例使用固定基础镜像加当前组件，不代表完整Provider发布镜像、正式开通或恢复已验收。初始失败见配套计划§39；最终真实运行、修正及边界见§40，不以代码存在或构建通过代替实际结果。

## 真实目录事件的验收边界

AD/IAM/UI安装用例不以普通浏览器退出代替策略撤权。它在已退出者仍有后台实例时通过真实DC的LDAPS修改准入组，并从原始DSDB审计观察生产事件规范化、LLNG的持久事件位置和待重试数，最后经当前anasd读取对应实例是否停止。另一人的运行代次与两人原文件须保持；没有直接调用应用撤权接口或生成测试通知token。

该测试的目录管理客户端只属于新建隔离域；其CA、主机名和CRL严格校验，与用户文件Provider的只读身份绑定分开。成功子集、失败、宿主保护和当前制品范围见[实施计划§40](../dev-docs/plans/gopeed-module.md)。该组合已在新的隔离客户机中通过实际移组/停用检查；不代表所有Provider镜像、目录恢复或公共共享已完成正式验收。

## 重新准入和旧通知重试

目录重新入组/启用不能清除Gopeed已持久化的恢复要求。新认证必须晚于撤权时间，并由用户以同源、正确CSRF的 `/_anas/resume` 请求显式恢复；该操作只清除未变化且已确认停止的闩锁，不启动实例或任务。后续本人有效请求才唤醒原实例。

策略通知重试使用捕获的原cutoff，而不是新签名的iat/jti判断是否需要停止。真实新授权晚于旧cutoff时，晚到事件仍使旧会话失效，但不能重新封锁新会话或停止其已获准工作。普通会话通知按原sid限定；目录的subject-wide策略单独处理。上述显式恢复和原生监听器失败重试已在独立AD/LLNG客户机验证；原任务为已完成HTTP任务，恢复操作通过受管API显式执行。准确结果和边界见[计划§41](../dev-docs/plans/gopeed-module.md)。它不代表全部目录恢复、官方UI恢复控件或发布镜像已验收。

## 撤权后的可见恢复入口

重新获准并完成新的OIDC认证后，如仍需显式恢复，根页面由ANAS认证层返回恢复确认页，不加载引擎或修改官方Flutter资源。`/_anas/recovery`只显示当前本人恢复状态；其JS/CSS也要求有效会话。页面支持英语、简体/繁体中文的明确选择或浏览器语言，其他控制面诊断及上游语言机制不因此改变。

确认按钮调用现有同源CSRF保护的 `/_anas/resume`。停止仍待确认时不允许操作；服务失败或新撤权发生时不显示成功。成功后只提供“打开Gopeed”链接，不自动导航或唤醒。当前固定引擎将未完成任务恢复为暂停，用户可在进入后明确继续；手动暂停不因重新准入而变为运行。原state、任务身份和文件对象继续使用既有绑定。

页面不返回anchor、后端凭据或用户可选路径，不接受外部回跳目标；HTML/JS/CSS均no-store，HTML使用限制脚本来源、防嵌入和禁止form/base变更的策略。状态只在页面打开或手动操作后核对，不增加后台权限扫描。源/浏览器/真实运行和未覆盖范围见[实施计划§42](../dev-docs/plans/gopeed-module.md)。

该页面已在同一新原生客户机中由两名真实AD用户点击确认/打开，独立管理观察确认页面及确认阶段没有启动实例。未完成HTTP恢复用例同时验证同task ID、同inode、非零Range和最终2MiB完整字节，另一手动暂停任务保持原字节。测试范围、单测/实机区别与尚未完成项以§42为准，不推出BT或所有恢复场景通过。

## BT恢复的固定验证边界

新增受控BT恢复场景复用真实目录身份、登录和当前实例授权链，不增加产品BT代理或任务副本。测试source只在新隔离客户机内提供两份固定私有torrent；握手、magnet元数据和实际piece均由标准BT消息传递，不依靠webseed/HTTP正文完成。下载内容由测试生成，不接入公网peer。

固定BT存储在未完成时使用.part文件，完成校验后提升为同一inode的最终名；验证保留这条原生生命周期，不手工重写文件名；权限补丁只移除下节两处主动chmod。恢复判据同时包含原任务ID、原文件对象、实际已完成piece与独立peer记录；预分配长度或任务状态不是完成证据。手动暂停任务必须在独立字节检查前保持不执行，之后才可由本人另行continue。测试入口是 `--bt-recovery`，准确轮次与当前结果见[计划§43](../dev-docs/plans/gopeed-module.md)。它不替代公网互通、持续做种、稳态吞吐、多文件/磁盘耗尽或完整发布验收。

### 固定BT存储的权限补丁

Gopeed 1.9.3 的固定anacrolix存储原本在part提升后将文件chmod为0444，并在写权限错误时尝试改成0644。`0002-preserve-bt-file-permissions.patch`删除这两处主动改权限，保持既有文件mode/ACL掩码；没有修改分片哈希、part生命周期或数据格式。当前个人实例的0077创建策略使part和最终文件均为0600，受限文件写入失败不会触发“修权限”。公共用途仍未交付，本补丁不等于已验证所有公共默认ACL或外部编辑/做种协调。

引擎构建先校验准确依赖版本、go.mod及两份修改源文件SHA，再将依赖复制到隔离构建目录应用零fuzz补丁，不修改共享Go缓存。patch命令只新增于构建阶段，最终scratch运行镜像不携带编译工具。当前公开存储API正反例和原生组合结果见配套计划§43；完整Flutter/Docker发布流水线仍须独立验收。

该限定BT恢复组合已通过真实torrent与magnet数据传输、目录撤权/重新准入、可见恢复确认和原任务恢复。每文件起初完成0/1两个256KiB分片，恢复仅下载余下六片；同一连接在请求缺失片前用bitfield或HAVE表明持有原分片。事后宣布完成、跨连接拼接或重新下载原片不能作为该续传证明。原人工暂停任务独立核验内容未变后才继续，最终两个原文件对象均为本人0600。

结果、固定补丁的未改缓存证明及原失败轮次见§43。原生r3与当前只读证据重放分别记录，不把日志重新判读说成又执行了一轮部署；公网互通、持续做种、公共ACL及完整镜像流水线仍需独立验收。

## 已完成 BT 任务的显式停止

固定引擎的普通暂停接口原本排除done，虽然任务仍可能上传。`0003-explicit-completed-seed-stop.patch`使显式带任务filter的Pause可以关闭准确的已完成BT上传并持久保存标志，同时保留done状态、任务ID及原文件。HTTP完成任务或其他任务不因此被停止，关闭/保存失败不返回成功。普通进程关闭仍保留原做种意图，不能把退出登录或空闲停止当成用户取消做种。

空闲判定读取原生uploading，不依据瞬时上传速度、是否有peer或done字样。显式停止后只有原有全部空闲条件成立才停止实例。受控原生结果、当前限制与制品记录见[计划§44](../dev-docs/plans/gopeed-module.md)；此次不改变任意config写入禁令，也未声明官方Flutter个人做种设置/停止按钮已经验收。

### 已完成种子的显式停止与保存失败

固定补丁把准确已完成BT任务的手动Pause与普通进程退出分开。只有原上传worker确认关闭、原任务停止意图保存成功后，调用才成功；保存失败返回错误并保留保守的做种观察，不把失败当作空闲或删除完成文件。上传结束的异步回调也必须检查持久写入结果，失败保留先前做种状态，不能在显式停止失败后又发布空闲。准确选择一项不应关闭同实例另一项上传，普通进程关闭仍保留原有意图。关闭/保存失败和并发精确选择另有固定源码反例；真实无请求空闲窗口、普通退出后的上传和实际停机结果见[计划§44](../dev-docs/plans/gopeed-module.md)，不能从单元结果推导全部实机通过。

### 原生任务库重开后的做种决定

`GPD-T-018`使用独立小客户机验证两个不可混淆的动作：普通进程停止重开后保留做种意图，并由真实peer确认继续上传；本人明确停止原done任务后，再次重开原Bolt库仍不上传。检查原task ID、进度、同一文件inode/本人0600和内容，不创建新任务或通过删除文件达到停止效果。

该场景使用固定补丁引擎和合成UID，不包含AD/IAM/Core/hostd。它补充GPD-T-017的完整链路而不替代之；原完整轮次的功能通过、宿主差异及修复后制品必须分别记录，见[计划§45](../dev-docs/plans/gopeed-module.md)。公网群集、稳态上传限速、官方Flutter做种策略/停止按钮及完整发布仍按各自要求验收。

### 当前补丁的完整身份与空闲链路

GPD-T-017已在用户清理后的ln新2048MiB客户机中使用当前修复引擎及新编译的管理/控制组件通过。真实AD/Winbind、原生LLNG、官方UI和实际Core/systemd hostd同场运行：普通退出后65秒无浏览器请求/无上传接收方，保留做种实例不误停，而仅完成HTTP的对照实例确实退出。受控peer随后逐字校验实际上传；新认证的本人Pause终止上传后，原idle worker回收实例，原任务和inode/实际属主/0600保持。

该场景明确配置seedKeep，并由测试管理员只重启准确网关设置观察idle窗口，不能代表正式plan/apply或用户策略设置页。停止经本人认证浏览器调用原公共API，不代表官方Flutter已有停止做种控件。当前制品、实测字节、严格宿主基线及独立清理见[计划§46](../dev-docs/plans/gopeed-module.md)。它补齐最新0003完整链路的未验证项，但不替代个人设置、稳态限速、所有Provider/发布镜像或完整恢复验收。

## 本人做种管理边界

当前共享网关在 `/_anas/seeding` 提供 ANAS 页面和固定同源资产，复用同一 Gopeed IAM 客户端；应用目录另一个用户入口及恢复页链接指向该固定路径。新入口不修改官方Flutter脚本、不注入后端凭据。初始页面只解释并显示未加载状态，没有自动请求引擎；明确加载才走当前身份、恢复准入、容量及实际资源检查。没有页面轮询、自动唤醒或新的配置副本。

| 接口 | 方法与边界 |
| --- | --- |
| `/_anas/seeding/state` | GET；读取本人原生设置与已完成BT任务，只投影keep/ratio/seconds及任务id/name/uploading；不返回其他配置秘密 |
| `/_anas/seeding/settings` | PUT；严格JSON三字段，准确Origin和会话CSRF；非持续模式至少一个正数停止条件，不接受路径/并发/额度/主体字段 |
| `/_anas/seeding/stop` | POST；只有准确task_id，先核验本人固定引擎里该任务是已完成BT，再调用原Pause和读回；不删除或调用宿主stop |

未知、重复、null、大小写别名、非有限比率、非法整数、额外主体或query等在Acquire前拒绝。日期或后端信息不由浏览器选择。写入和状态响应受原lease/session取消约束；晚到结果不能在撤权后仍发布为成功。页面名称用textContent，固定模板不嵌入用户内容，CSP、禁止跨帧和no-store保持。

客户端与管理员Prepare共用同一实例配置锁，读当前原生完整配置，只替换protocolConfig.bt下seedKeep/seedRatio/seedTime，保存后核对所有字段语义相同；原config任意写禁令不变。零禁用单个条件，非持续模式至少一个正数，启用条件任一达到即停止；持续模式忽略两条件。当前版本的BT worker在初始化时读取设置，故保存只影响下一次初始化，不直接修改已运行worker，也不继续暂停任务。已有上传由用户单独确认停止，原done/task/file保持。

### 固定原生配置发布补丁

0004-persist-configuration-before-publication.patch修复已复现的失败顺序：原PutConfig先换内存指针再调用Storage.Put，导致持久化失败仍出现新设置。现在成功写入后才发布；运行时配置读写共用读写锁，GetConfig返回已发布的快照，路径/并发/代理等已有读调用同步读取。没有新增数据库、迁移或配置缓存，官方界面字节与原0001—0003边界保持。

独立固定生产包先失败后修复的对照、并发读写与真实Bolt重开验证记录于[计划§47](../dev-docs/plans/gopeed-module.md)。它不等于所有原生插件/磁盘故障验证；原生客户机和浏览器结果必须另行记录。UI展示三种语言，应用目录显示名按八语言元数据提供，不声称重建全部官方Flutter翻译或发布镜像。

### 可见控件的当前真实验收

新ln原生客户机已通过GPD-T-019与既有做种/空闲组合：两个真实目录用户经原生LLNG和未改官方UI完成HTTP下载后，本人ANAS页面以可见控件保存5秒时长，新magnet实际完成并自然停止上传；随后由用户勾选持续做种，而不是初始配置预设true。另一人的完整配置前后相同，错误CSRF/附带管理员字段/原config写分别403/400/403。

新登录后在同页改未来默认值不会中断当前worker；点击准确任务的停止按钮并确认后，实际上传停止且原idle worker退出实例。原task ID、两份文件inode/属主/0600及内容保留。实际peer逐块验证99块上传，不依据速度读数。该轮只验证比率2.5字段的保存/readback，真正比率阈值及重启的后续实测见下节；任务精确创建使用本人公共API，不声称全部Flutter BT控件已验收。固定源持久失败/并发/Bolt回归与本次真实浏览器、宿主保护分别记录于[计划§47](../dev-docs/plans/gopeed-module.md)。

### 上传比率与实际重启验证

比率是原生BT工作器的停止条件，不是精确到字节的硬上传配额。当前单文件测试将分母固定为资源总大小2MiB，关闭时间条件后由独立接收方校验payload；原生周期检查与在途块可能使最终上传略高于阈值，不能把比率和宿主带宽/容量限制混为一谈。多文件选择下载和公网群集仍需单独验证。

新增GPD-T-020在现有本人可见页面场景之后重启原容器，再读取同一原生配置库。第三份固定torrent由测试专用私有API创建，不是Flutter任务控件验收；它先在全连接共享256KiB门槛下保持上传，再开放到至少512KiB以核验0.25自然停止，没有Pause/DELETE或进程停止替代。再次关闭并重开后需保持相同任务、配置语义和原文件对象/实际属主/0600，不允许用任务副本或配置文件回写伪造持久化。执行结果与宿主保护单独记录于[计划§48](../dev-docs/plans/gopeed-module.md)，源码反例本身不算实机通过。

### 正常停止与门控故障退出

engine-guard仅在收到可信PID1终止信号时标记正常停止原因。runtimeguard向原子进程发送TERM并沿用5秒等待；只有取得真实成功Wait才正常退出。持久化/负载异常退出、等待超时、信号失败或socket监控故障不会被正常停止掩盖；已暂停的无授权/空间写入不会为了关闭而重新放行。首个取消原因保留，晚到停止信号不能覆盖之前的安全故障，namespace剩余进程清理保持。

这一分类只修复“已确认子进程成功退出仍被报告context canceled”，不增加任何IPC放行能力。源码失败对照、竞态反例及实际受管重启结果分别记录于计划§48，未得到真实进程结束确认不得报告正常停机。

### 比率与重启的当前实测结果

GPD-T-020已在同一真实目录/IAM/本人控制页与受管启动链中通过。页面选keep=false、ratio=0.25、seconds=0后，原容器实际重开仍读回相同设置。受控单文件2MiB任务先在262144字节（0.125）保持上传，解除接收门槛后自然停止；本轮独立peer与原生均记录573440字节（0.2734375），没有Pause或关闭引擎模拟条件完成。少量超额符合周期检查的边界，不是精确字节硬限。

第二次原生任务库重开后完整配置语义、原比率task ID/完成状态保持，停止任务未恢复上传，原文件inode/实际属主/0600及内容不变。两次受管停止均以真实PID=0和exit=0核对；正常终止原因与先发生的guard故障分别处理，原5秒期限和暂停负载安全规则不变。来源、旧失败、实际输入及宿主保护见[计划§48](../dev-docs/plans/gopeed-module.md)。精确比率任务由测试Unix API创建，个人条件由可见页面选择；不冒称全部Flutter创建控件、多文件、公网、稳态限速或完整恢复通过。

## 多用户稳态带宽的测量边界（历史）

`GPD-T-021`和固定`--bandwidth`安装场景使用独立无节流HTTP/TCP BT源，仍经已有Samba身份、Core/systemd hostd和冻结运行限制启动两个引擎。测试管理员的固定容量并非产品默认：IFB引擎网络计量包含协议流量；浏览器文件服务另按实际收到且内容核验的响应正文计量，二者不等同物理网卡总上限。

下载/做种窗口先预热3秒，再用单调时钟统计20秒内HTB共享父类及两个个人子类的字节差。测试先验证同一源在无整形路径可供给至少全局上限4倍；缺失/重置计数、歧义类、窗口不足、任务完成或进程重启等均不能形成通过。上界冻结为配置速率乘窗口的108%加32768字节有限信用，饱和下界70%；并非新增公平性或最低速率承诺。源不使用此前行为测试中100ms/块的等待。坏块、重复块和无请求块不计入真实上传。

独立浏览器以两个原生登录会话各并行正常和Range读取，验证实际正文、本人共享桶和全局共享桶，并与一段真实BT上传窗口重叠。它不接收原生API凭据。受管重启继续复用同一实例和任务/文件，禁止用临时`tc`修补替代生产启动证明。执行结果、失败及严格ln基线集中在[计划§49](../dev-docs/plans/gopeed-module.md)；TCP子集不代表UDP/uTP、公网群集、所有策略更新或完整发布已经验收。


文件响应测量必须使用真实原任务的 `/fs/tasks/<task_id>/<filename>` 路径：先核验当前会话能读取本人任务，再验证对另一个确实存在任务的Range拒绝。不存在的 `/fs/<filename>` 路由返回错误不构成用户隔离证明，也不能用于测量文件服务。失败诊断仅保留固定阶段、响应状态、字节和协议计数；做种供给条件在实例仍运行时观察，不从测试清理后的socket状态推断。

### BT完成必须等待原生校验与存储提交

固定补丁`0005-verified-bt-completion.patch`收紧原生产`Fetcher.isDone`：收到全部payload不是完成证明，每个选中文件覆盖的原生分片必须已校验、提交且不再处于hash/mark队列。它保留torrent库的正常`.part`提升，不以主动chmod、移动副本或轮询最终文件名替代原生存储机制；目标仍为Provider授予的原用途路径。

同一固定包反例在真实末片`MarkComplete`前阻塞，原版会在`.part`尚未提升时报完成，补丁后拒绝；释放后最终文件内容与完成判定同时正确。`GPD-T-022`的可重复脚本、精确源和失败/竞态结果在[计划§49](../dev-docs/plans/gopeed-module.md)记录。该反例不声称覆盖全部v2/multifile/存储故障，也不能单独代替当前引擎的安装验收。

### 双用户带宽与正文联合结果（历史）

固定新客户机已同时通过HTTP/TCP BT下载、BT上传、仅本人受管重启后的上传，以及四条本人普通/Range正文与BT上传的重叠窗口。内核统计含协议流量，正文按接收后逐字验证的payload计；测试的8%有限窗口容差和32KiB信用不是瞬时硬限或保底公平性。实际父/子类JSON、供给证明及独立计算见[计划§49](../dev-docs/plans/gopeed-module.md)，测试值不是产品容量默认。

管理员重启原引擎后，网关会以旧generation拒绝首次读取并失效旧缓存；下一次明确的读取重新核验。浏览器测试只在503时对该GET额外尝试一次，保持第一次失败记录，401/403及写操作不重放。本轮实际观察503→200；两个确实存在的他人任务Range均拒绝，四条流分别核验200/206、偏移及实际正文，不能仅靠响应头声明Range支持。

测试接收方还补齐了非fast BT choke后请求队列的恢复反例，重发请求不计为上传。早前一轮实机供给停顿未取得确定原因，不能把一次成功或这个独立反例归因为所有停顿已解决。当前通过不替代HTTPS/uTP/IPv6、公网、多文件、所有策略组合、后端故障或完整发布验收。

### 限流失效时的启动与修复边界（历史）

启动检查必须核验实际共享HTB父/子类、有限池不可直通及接口归属，不因内核规则缺失或不同于冻结策略而降级为不限速。管理员的`runtime.limits.prepare`复用原任务队列与hostd，要求共享池内全部登记写入者停止；外来IFB归属、旧generation或旧策略摘要拒绝。正常恢复仍走受管启动，不提供用户级修复或任意tc入口。

GPD-T-023在新客户机中对已停止的准确池作故障注入，独立核对拒绝、队列恢复和原容器/任务/文件保留；实际结果见[计划§50](../dev-docs/plans/gopeed-module.md)。它不等于运行中外部删规则后的即时监测或完整plan/apply策略变更，不新增守护进程或以测试修复动作代替产品恢复。

### 停止状态下重建已登记的HTB共享池（历史）

当前内核的HTB根队列不支持原地change；对相同handle执行replace也可能走该路径。管理员准备现在先核验两个自有IFB及既有root，只有全部登记写入者停止且原生命周期锁有效，才移除准确的`htb/1:`并按冻结策略重新创建。陌生root类型/handle或歧义状态拒绝，不能把IFB归属当作覆盖任意外来队列的授权。每条写命令仍检查作用域，最终回读原限额；失败不会放行无上限引擎。

普通用户启动使用的AttachNetwork不重建共享根。该修正不增加后台巡检，不承诺运行中外部删规则的即时监测；真实内核反例、管理员队列恢复和宿主保护结果分别记录在[计划§50](../dev-docs/plans/gopeed-module.md)。

当前GPD-T-023已在nans.lan新隔离客户机通过真实AD/LLNG/官方UI及原管理员任务队列/systemd hostd的完整限定组合：五故障均拒绝启动，受管准备恢复，过期请求和活跃池重建拒绝，原任务/文件保持；十项宿主基线及独立回收成功。见[计划§50.14—§50.15](../dev-docs/plans/gopeed-module.md)。这不是运行中外部破坏的连续监测或管理员额度plan/apply更新验收；不会因此增加轮询守护进程或放宽身份/归属检查。

### 额度变更后的重新准入测试边界（历史）

GPD-T-024分别验证降低/提高共享和个人额度，以及个人显式0仍受共享池限制。测试把已发布的冻结额度作为固定输入替换，之后的旧摘要拒绝、原管理员队列prepare、内核校验、受管start和真实双用户HTTP下载都使用生产实现；固定输入替换不是正式CLI/Web plan/apply验收。原始任务/文件保持与所有写入者显式停止后才能重建共享池分别验证。Hook另以真实渲染核对rate-only不会改变稳定绑定、文件用途或Compose。

该范围只测新额度下的HTTP稳态下载与上传规则回读，不等于新额度的BT上传饱和测试，也没有实现运行中外部规则破坏的连续监测。实际结果和发布流程剩余项见[计划§52](../dev-docs/plans/gopeed-module.md)。

当前新客户机的三个固定额度组合已完成功能验证和原始内核统计独立复算：共享128、384、192KiB/s对应约127.91、383.15、192.03KiB/s，个人显式0仍受共享池约束。原任务及8份文件保持。该轮宿主Docker新增服务单元片段，故严格整体基线检查失败，尽管功能通过且VM/密钥/进程/端口已回收；不可将它表述为完整环境验收通过。准确差异、未覆盖的正式策略发布流程及证据见[计划§52.3—§52.4](../dev-docs/plans/gopeed-module.md)。

### 正式apply的活跃实例保护

当前CLI和Web仍使用同一配置交易与部署计划服务。计划通过既有`module_plans`字段显示条件性前置要求：若当前受管Module的制品改变，应先显式停止其中登记的实例。当前部署ID、登记范围摘要和实例数进入确认绑定；计划阶段不读取Docker状态，也不假称实例已停止。

实际apply在自动快照、停止Hook和Compose拆除之前，再从冻结旧制品核验实例身份、配置hash、状态及显式PID0。仍运行、暂停、重启中或无法确认的实例会阻止更新，`allow-risky`和请求快照不绕过。完全不变的Module不因别的Module更新被停止；整个部署确需快照时，所有受管写入者同样要先显式停止。

这是防止粗粒度Module重建隐式中断用户任务的保护，不是已经完成的个人策略选择性更新。GPD-T-025分别验证真实配置提交/计划失效、公共Apply拒绝与新隔离客户机中的原任务/文件保持；已停止后的前置检查通过不等于候选完整发布成功。执行范围与剩余工作见[计划§53](../dev-docs/plans/gopeed-module.md)。

### 封存输入与限流准备

实际部署物化会把私有manifest和Module `.env`封存为0400；hostd分别按0400读取这两类制品，按0600读取可变active状态。两者均继续核验准确属主、单链接、命名文件对象、尺寸与安全路径。文件可读并不等于策略已生效，不能将部署改回可写、放宽组/其他人权限或省略限流证明。

现有限流准备动作只接受已登记活动部署，并自行获取生命周期锁。因此它不能作为已持锁apply内部的嵌套调用；当前分阶段验证在apply返回后，由原管理员队列独立准备共享池，再允许普通服务按需唤醒。受管引擎在准备完成前仍不得无上限启动。真实物化/封存/激活的限定验证和仍缺少的正式Module发布、逐实例更新及自动编排范围见[计划§54](../dev-docs/plans/gopeed-module.md)。

限流动作的deployment_id和artifact引用按独立的有界部署标识规则校验，接受Core生成的UTC时间戳大写T/Z；Module与实例仍保持原有小写标识约束。路径分隔、点目录、控制字符、空白或超长部署标识被拒绝。实际旧部署仍须与注册active状态匹配，格式合法本身不授予任何操作权。

运行时唤醒核验只向已选择Provider查询当前身份、组和实际目录，不再持久改写资源观察记录。这样root anasd不会把非root生命周期持有的0600记录替换为root-owned文件并阻断后续apply。准备阶段仍保存其有权管理的观察；source必须位于批准根，返回身份及对象必须与受保护绑定一致，不能用只读改动跳过任何授权检查。

当前限定实机组合已通过两次真实Core候选生成与激活：第二次由CLI保存新全局额度，旧部署和未准备新池下的启动均被拒绝，原管理员prepare后恢复原任务并完成新HTTP正文。六份文件、Home归属登记和生命周期资源记录保持；第二次rate-only发布不重启文件Provider。该组合使用固定测试renderer，不等于正式Gopeed包或逐实例选择性更新，详见[计划§54.7—54.8](../dev-docs/plans/gopeed-module.md)。

### 正式Hook的部署输入

Gopeed在`config.consumes`显式声明`ANAS_DEPLOYMENT_ID`。它由Core绑定当前候选/活动部署，不是管理员自填参数；真实作用域过滤不得丢失该值，也不通过放开所有runner字段解决。新GPD-T-027从正式Module文件读取并经过Core作用域校验，另以正式Hook构建制品验证物化与恢复。实机结果和测试依赖范围见[计划§55](../dev-docs/plans/gopeed-module.md)；完整IAM/代理安装、正式域名登录和个人选择性更新不由启动期元数据替身证明。

## 逐实例策略更新与保留运行对象

管理员仅修改一人的有效策略时，Core比较正式Hook的实例摘要和实际服务、网络、引用配置、文件意图、共享额度及Provider来源。只有实例集合相同且证据确实未变化的人员可以保留原容器；修改者必须先明确停止。镜像/Hook、共享额度、身份或Provider变化不能被包装成个人无扰更新，证据不足仍拒绝或要求完整停止。

Core把保留实例的准确artifact与root文件receipt来源冻结在v6 manifest；Module不能指定任意旧来源。保留者不重新prepare、改写config/receipt或更换挂载。新的控制面继续通过当前active部署请求管理，hostd将该实例的真实PID、身份、原挂载和本人/共享限额摘要一起核验。管理员只更新已停止实例的HTB子类，不重建根队列或修改活动者的过滤器。无变化apply保留所有引擎，而不是用重启模拟成功。

隔离程序保留全部私网和宿主端点拒绝范围，但不再为已经被整段拒绝的接口地址重复生成单地址规则；因此重建其他容器的链路本地地址不会误判原隔离失效。新增未覆盖的公网宿主地址仍需准确重新准备，不能忽略。真实选择性发布、持续下载、无变化应用和独立宿主保护见[计划§56](../dev-docs/plans/gopeed-module.md)。外部IAM/edge依赖元数据、完整发行镜像、公共下载创建权限和完整备份恢复仍分别验收；本节不宣称这些组合完成。

### 冷启动前的真实代次核对

控制面启动时观察到的停止代次可能早于管理员随后进行的启停。未核验的停止实例在用户实际唤醒时重新inspect一次，再按当前代次执行原受管start；已在运行的实例可按原健康和准入条件复核，不重复start。观察失败保留未知容量并拒绝，失联变更不盲目重放。已核验的稳定请求和等待原生API就绪不反复查询宿主。原版反例、回归及发布后实机验收状态见[计划§57](../dev-docs/plans/gopeed-module.md)。

### 发布后真实认证与退出验证

当前GPD-T-029已在同一新客户机内从真实Gopeed Module/Hook两代Core发布，进入独立原生LLNG与测试AD认证，再通过新应用域名完成官方UI下载及认证文件取回。实际见证2次token交换、1次JWKS读取和2次应用接受的backchannel通知；直接IAM退出撤销原应用会话，另一用户不受影响，应用退出后再次登录要求IAM交互。普通退出后两实例实际Ready，原任务及文件保持。客户机15项、初始浏览器8项、新入口浏览器9项和独立宿主/清理核验通过，见[计划§57.5—57.6](../dev-docs/plans/gopeed-module.md)。TLS代理和外部Module声明仍是固定接线；这不是正式Traefik/LLNG安装包、完整镜像构建、目录事件撤权或Casdoor组合的验收。

### 原发行代理、数据库和IAM组合

GPD-T-031已在新隔离客户机执行原Traefik/PostgreSQL/LLNG Hook、未改写Compose及准确发行镜像入口。原数据库Provider建立普通角色和库，LLNG原入口建立会话表及Gopeed实际Hook声明的PKCE注册；通过严格CA/SNI的真实代理路由完成双用户AD认证，独立核验原生RS256令牌签名和身份字段。明确停止并重启同一LLNG容器后，原数据库会话仍可prompt=none授权，数据库与代理不重启。安装测试纠正了仅DC内部网络没有返回路由和单CA文件误放组合证书的问题，未改生产认证、放宽TLS或扩大时限。独立源码/制品、宿主保护及失败历史见[计划§59.5—59.6](../dev-docs/plans/gopeed-module.md)。这一测试使用HTTP协议客户端及固定生命周期协调器，不等于Core完整安装、同组合Gopeed浏览器下载、目录事件撤权或备份恢复通过；原构建阶段IPv6基线差异仍独立保留。

### IAM绑定与客户端声明的方向

Provider绑定提供协议、issuer/discovery和策略撤权能力；客户端ID、回调及backchannel方式由Gopeed声明给IAM。Hook生成运行配置时使用同一consumer声明的ID，不要求Provider返回并不存在的CLIENT_ID/退出方式字段。OIDC、HTTPS issuer、session-revoked能力以及Core的客户端注册验证仍必需。原版反例与真实Core组合结果见[计划§60](../dev-docs/plans/gopeed-module.md)。

### 同一Core发布的原发行组合

GPD-T-032的r7在单一隔离客户机内从真实Config/Plan/物化/封存/Apply发布四个正式Module及原镜像两代。数据库由原资源Provider准备，实际Traefik负责应用和IAM的TLS及路由，LLNG原入口按Gopeed真实声明注册客户端；两人通过官方UI下载和认证取回正文，真实Samba身份/0600、原task与文件保持。直接IAM退出和应用退出撤销旧访问，另一用户及后台引擎按原规则保留。该轮15项客户机、8项初始浏览器及9项发布后浏览器通过，详见[计划§60](../dev-docs/plans/gopeed-module.md)。

2026-11-14新客户机已完整重跑上述场景，并实测拆除前的0600原代理日志保存。496行原日志由独立验证器逐行重算，2次token、1次JWKS、2次backchannel均来自准确auth/gopeed域名及原llng@docker/gopeed@docker路由，与实际运行结果一致；当前812份源码、四归档、真实UI摘要、十项宿主基线及零残留验证通过，见[计划§60.11—60.13](../dev-docs/plans/gopeed-module.md)。旧tail留存不足及并行VM阻塞历史不覆盖，当前待复验已关闭。生产认证/权限与镜像没有随日志留存改变。目录/证书bootstrap及Core loopback服务适配仍是测试边界，不能推导全新平台安装、Casdoor、公共Downloads、硬配额或完整备份恢复通过。

### 原引擎公共Downloads文件行为验证

GPD-T-033使用准确原Gopeed发行镜像、真实AD/Winbind及生产Provider返回的共享binding，由原file-access-prepare准备私有状态、原file-access-guard核对实际身份/挂载后直接执行引擎。在新隔离客户机中，四种all_rw/all_read_group_write × Guest No/Yes均通过HTTP部分文件可见性、753664字节完整正文、setgid组/default ACL继承、共享写入者协作和普通用户RO写入拒绝。访客只影响SMB读边界，不能获得写权限；state保持0700，未用chmod/chown修补创建结果。

该历史测试仅用固定native Unix API和同容器loopback源，公共目标由测试准确binding指定为/shared；单凭它不能证明正式Hook/UI公共下载，也不替代hostd限流准入、BT多文件/断点、组撤销或备份恢复。当时Hook仅声明个人/downloads；当前已按下节的显式授权生成公共用途，并完成独立Core/浏览器验证，不能默认把共享根挂给所有人。原测试范围、宿主基线和独立回收保留在[计划§61](../dev-docs/plans/gopeed-module.md)，当前结果见§62。

### 显式公共下载授权和双用途目录

管理员可在users单人记录设置`shared_downloads: read_only`或`read_write`；省略或`none`不挂公共目录。该字段不属于资源额度overrides，不能由用户或请求头设置。Hook声明固定`/shared-downloads`用途并交由原Samba Provider解析与授权；不接收宿主路径，不改变现有分享模式，不默认把所有人变成公共写入者。`/downloads`保持本人默认，个人配额只计本人目录。

官方界面保存目录可以是可写目标根，或其下最多 8 层的规范子目录（如 `/downloads/movies`）；引擎冻结白名单按同一深度逐层生成 `filepath.Match` 模式，只读目标只登记根。登录后`GET /_anas/targets`可查看本人固定目标与权限。普通用户不能改变授权或系统downloadDir；只读公共目标不可用于创建任务，单个与批量请求均在唤醒前检查，实际挂载仍强制只读。公共未完成文件按现有ACL可见，不提供完成后自动发布或私转公搬运。两份receipt均须与当前正式配置逐项相符，控制面不持有共享数据挂载。

原guard及hostd低水位检查覆盖全部已批准可写用途，即使公共目录位于另一文件系统；任一观察失败或低水位均不允许继续扩展写入。只读挂载不计为可写空间，公共卷不套本人quota。不递归修补已有文件ACL。当前实施、原生矩阵和已通过的Core/浏览器组合分别记录在[计划§62](../dev-docs/plans/gopeed-module.md)；目录撤权和备份仍独立验收，不能由空间保护或目标选择通过推导完成。

### 公共目标授权与创建ACL

每人记录的 `shared_downloads` 接受省略／`none`、`read_only`、`read_write`。未明确授权时Hook不生成公共资源；获准时为同一稳定主体生成独立 `file_access/local_posix` 意图，容器目标为 `/shared-downloads`。个人 `/downloads` 仍是默认目标和唯一个人配额目标。真实分享名称、身份、组、目录对象和ACL由Provider解析；申请超过分享级上限或ACL未核验时拒绝，不回退到宽挂载或自动修权限。

控制面启动须核对准确的个人／公共完整receipt集合，包括主体、部署、服务、读写和目标。已认证 `GET /_anas/targets` 只返回本人固定容器根且不唤醒引擎；解析、单任务、批量和任务修改在获取生命周期准入前校验目标，未知、非规范、只读或超过 8 层子目录的目标拒绝。原生白名单和内核RO挂载仍保护实际IO。公共文件可共享不等于另一人的私有任务API可以访问。

补丁0006将固定torrent依赖的新文件／新目录创建请求从0644/0755改为0666/0777，让已经核验的父目录default ACL决定公共有效权限；固定0077进程umask继续使不继承ACL的个人对象为0600/0700。0002仍禁止遇到权限错误或完成升格时chmod。已有更严格对象不自动放宽，真实普通单文件BT完成保留原part inode和ACL；补丁仅在核对摘要后的隔离源码副本应用，不修改共享依赖缓存。

原guard固定打开全部已声明RW用途，复用已有周期检查空间；任何可写卷不足或观察失败均暂停负载，hostd也读回所有RW绑定。它不是公共硬配额、物理空间预留或新增权限巡检服务。四组合HTTP／BT、个人权限回归与两独立文件系统低水位的实测，以及单独的Core／浏览器状态，见[计划§62](../dev-docs/plans/gopeed-module.md)。

### 公共目标实际验证结果

GPD-T-034/035的当前原生矩阵覆盖四分享组合的真实HTTP、普通单文件BT、未完成可见、完成inode/ACL保持、协作覆盖/改名/删除、RO拒绝，以及个人0600/0700和两文件系统低水位。GPD-T-036另在同一Core两代发布中由真实浏览器从官方创建页选择/shared-downloads，验证Alice RW、Bob RO前置拒绝、本人目标查询、任务隔离和双向退出；16个客户机、8个初始及13个最终浏览器检查通过。完整原代理日志独立复算2次token、1次JWKS、2次注销，与报告相同。

初始测试须等真实SMB服务及其组映射就绪后再冻结身份，不能只等Winbind信任；少一个后来加载的组时，生产Core仍正确拒绝旧绑定。首次批准公共用途会在既有root私有登记中追加准确共享对象；测试逐字保留原Home内容，并验证追加后所有运行及额度变更不再重写登记，不把合法新增登记误报成旧Home被认领。当前真实场景、失败历史、来源和范围见[计划§62.6—62.12](../dev-docs/plans/gopeed-module.md)。

浏览器组合的Gopeed镜像是当前五个程序/0006修补引擎与原UI的明确测试派生，其他发行依赖保持原镜像，目录/证书bootstrap及Core服务适配仍显式存在。这不是完整发行Dockerfile/Flutter重建、公共多文件/magnet/断点、目录事件撤权、硬配额或备份恢复验收。

### 原发行镜像与测试派生镜像的验收区分

GPD-T-037用原Dockerfile重建当前公共接入程序和官方UI，再由独立客户机直接加载同一image ID。验证器只从未启动、无挂载的提取容器读出5个程序与补丁核对，不向内复制或commit；浏览器使用该镜像实际返回的UI摘要。四模式HTTP/BT新增原镜像分支，禁止对引擎/guard作bind覆盖，原权限与低水位检查不变。代码接线和Linux检查不构成实机通过。

本次原构建已完成Traefik和LLNG，Gopeed拉取Flutter基础镜像时出现GHCR匿名token传输EOF而失败；新增构建fixture最多3次重试仅针对该准确错误，TLS/认证/编译失败仍立即退出，原总期限不变。第二轮因nans另一台测试VM运行而未启动。此前公共功能批次成功保持，但当前正式重建和新镜像运行尚未完成，详见[计划§64](../dev-docs/plans/gopeed-module.md)。这不改变现有用户授权或自动部署现网。

### 公共多文件torrent/magnet的重启验证

GPD-T-038扩展隔离文件Consumer矩阵，使用三文件、跨分片边界的torrent和真实magnet元数据交换。源最初只提供两个片；测试手动暂停，再停止并启动同一容器，检查人工暂停与已写内容保持，随后显式继续。任务状态或完成后的HAVE不足以证明续传：原始peer记录须绑定新source epoch，同一连接先声明已有片再请求缺片。成品正文、嵌套default ACL/setgid及不同写入者SMB操作分别核验。

入口仅允许新建且准确标记的客户机，其内部运行Docker和临时目录域；BT源位于引擎network=none命名空间的loopback。它使用明确记录的当前引擎覆盖，不代替仍待完成的原Dockerfile发行重建。实际结果、失败与物理宿主保护写入[实施计划§65](../dev-docs/plans/gopeed-module.md)，不能从测试代码存在推断已通过。

2026-11-15在ln新客户机完成八组实际功能测试：每组三文件512KiB，手动暂停/同容器重启后明确继续，原始peer记录独立确认只取剩余六片；24文件正文/权限及SMB协作均核验。现有容器等九项宿主基线一致、测试资源回收通过；Fail2ban在窗口内按一小时配置解封一条SSH来源，nft摘要不同，严格全轮结论仍为false。差异未被过滤或恢复，原发行重建阻塞未关闭，详见同一计划§65。
