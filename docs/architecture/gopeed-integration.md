---
doc_type: architecture
status: proposed
created: 2026-11-03
updated: 2026-12-06
---

# Gopeed 用户独立实例接入方案

> 2026-12-06：用户确认把本文的通用机制抽成[每用户实例框架](user-instances.md)，Gopeed 是第一个消费者。开通方式随之改变：使用权看应用组，首次访问自动开通，不再由管理员逐人预配。下文关于“管理员预配停止状态的实例”的描述是迁移前的设计，以框架设计和 [Gopeed 需求 §0](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/dev-docs/requirements/gopeed-module.md) 为准；其余内容不变。

> 状态：用户已选择“官方 Web UI + ANAS 登录 + 每用户独立容器，按需启动、真正空闲后停止”，并确认失去准入时停止本人实例、保留文件与进度。正式目标见 [Gopeed Module 需求](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/dev-docs/requirements/gopeed-module.md)，阶段、阻塞和验收记录见[实施计划](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/dev-docs/plans/gopeed-module.md)。本文为实现设计提案，当前没有可安装 Module，正式验收 0/54；既有 PoC 不扩展为本方案通过。本文不是当前操作指南。

用户已授权开始实施并要求优先复用现有机制；内部候选已有 OIDC/Hook/私有文件接线、原生空闲观测与文件正文限速。Btrfs qgroup 已通过临时镜像内核测试，生产宿主执行链与备份恢复尚未接齐，下载入口保持 503。存储沿用项目推荐 Btrfs、兼容其他文件系统的方向，硬配额后端范围见[资源设计](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/docs/architecture/resources.md)。运行时提案改为复用现有 anasd、服务身份与受管 Compose，不新增宿主助手；新增通用实例接口及未满足依赖见 [M0 设计](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/docs/architecture/runtime.md)。模型测试不表示已部署。

需求溯源：本文对应 `GPD-R-001—GPD-R-054`，配置与行为判据以正式矩阵为准。

2026-11-07 正式文件目标已按 [Samba FS 文件访问规范](/developer/samba-fs-file-access) 的 D1/D2/D3 更新，同日用户确认建设[统一 userdata 文件接入层](/architecture/userdata-file-access)。Gopeed 作为首个 Consumer，复用 Samba FS 身份/目录 Provider、平台运行投影和窄范围一次性权限准备；基础文件接入不强制 hostd。当前 Hook 已声明 file_access，Core 生成实际身份/挂载并准备窄范围 state/config/IPC；共享用途与完整宿主启动接线仍待验收，确认记录见[计划 §22](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/dev-docs/plans/gopeed-module.md)。不增加旧 private 迁移或回退，不移动数据，不自动改 owner/ACL 或转换子卷；既有运行/配额实验不构成 Samba 接入验收。

## 1. 推荐范围与复杂度

首版建议面向单宿主、少量用户，采用 **1 个 Gopeed Module、1 个共享登录与反向代理入口、N 个独立 Gopeed 容器**。一个人一个实例，不把每个人做成单独的 ANAS Module；同一人的多个浏览器会话共用该实例。复用官方 Flutter Web UI 和 Gopeed 本地任务存储，不增加 PostgreSQL、Redis、消息队列或全局任务副本。

完整正式接入复杂度为**高**：OIDC 与撤权、稳定身份/私有文件绑定、按需启停竞态、受限宿主动作、共享带宽和硬配额需要配合，并覆盖恢复与备份。Gopeed 下载核心仍不需要多租户改造。首版采用管理员预配**停止状态**的实例，用户请求经授权后只唤醒本人固定实例；不在登录请求中创建任意容器，不做持久容量排队或全局任务副本。

路线已经确认，受限动作、配额和限速的具体接口在实施计划 M0 评审后再实现；接入服务与引擎不持有 Docker socket。预配常驻是较简单的备选，但不能满足已选的空闲停止目标。单容器多进程为未采用的替代方案，下文保留其边界比较；当前候选还不能运行引擎，没有新的远端操作。

## 2. 登录和请求路径

```text
浏览器 → Traefik HTTPS → Gopeed 接入服务（单个共享 Go 服务，提案）
                           ├─ OIDC 登录/退出、会话与授权检查 → 现有 IAM
                           ├─ 验证后的 sub = anchor → 本人实例绑定
                           └─ 本人 Unix socket → Gopeed 官方 Web/API/文件接口
                                                  ├─ 本人任务库和配置
                                                  └─ 本人 downloads 挂载

管理员 → ANAS plan/apply → Module Hook 预配停止实例/绑定/受限挂载
授权请求 → 接入服务 → 受限生命周期动作 → 唤醒固定实例并检查健康
普通用户请求链路不持有 Docker socket，不执行容器创建命令
```

建议所有用户使用同一应用域名，例如 `https://downloads.nas.example.com/`，由服务端会话决定实例；不要求用户填写后端地址或 API token，也不在 URL 放 anchor。每次请求先授权，再从固定映射选择后端；用户提供的实例 ID、`X-User`、`Authorization` 或代理头不能覆盖映射。不同用户即使请求同一任务 ID，也只会到达本人实例。

Gopeed v1.9.3 的 Go REST API 支持 `StartConfig.Network="unix"` 并通过 `net.Listen` 建立 Unix socket，即只能在本机通过文件路径访问的通信端点。**但资源测试准备时进一步核查发现，已发布 Web 制品的 `cmd/web/main.go` 将 Network 硬编码为 tcp**，不能直接在 JSON 加一个 network 就得到原生 socket。若要直接以 socket 承载整个官方 Web/API，需要对固定版本启动入口做小补丁并重建；未经验证不能省略每实例转发成本。[启动配置](https://github.com/GopeedLab/gopeed/blob/v1.9.3/pkg/rest/model/server.go)、[监听实现](https://github.com/GopeedLab/gopeed/blob/v1.9.3/pkg/rest/server.go)、[Web 启动入口](https://github.com/GopeedLab/gopeed/blob/v1.9.3/cmd/web/main.go)。

目标边界仍是入口挂载所有实例的通信目录，各实例只挂自己的通信目录，后端 Web 不经下载网络对外开放。直接 socket 若验证通过可省去独立转发进程；保留原版二进制的简单备选是 PoC 已验证的私有 loopback 加 socket relay。两者都需验证 socket 权限、旧 socket 清理和重启。当前资源实验保留原版二进制和独立计量的测试源/relay，不能用其结果宣称已经测过重编译的原生 socket Web 制品。

入口代理全部路径，包括 `/api`、`/fs`、静态文件和可能增加的流式接口。每实例一个独立后端 token，由入口注入，浏览器只持有应用会话。v1.9.3 已实测存在非 `/api/` 文件路径绕过原生 WebAuth 的行为，因此 token 只是附加保护，不能替代 socket 隔离和全路径授权。对 HTML 导航可跳转登录；API/文件请求失效时返回 401/403，不把登录 HTML 混进文件响应。

官方 UI 保持同源请求，按固定版本做少量登录适配：隐藏原生账号密码登录，401 转到 ANAS 登录入口，退出触发接入服务的 OIDC 退出。后端原生登录/token 获取端点不对外提供第二条登录方式。普通任务、设置、扩展页面继续复用；应用设置页不能修改平台管理的下载根目录、资源限制或后端端点。不能只在页面隐藏这些选项，入口也要校验对应配置写操作。不同会话换号、退出时清除用户相关页面缓存，私有 API/文件响应使用 `Cache-Control: private, no-store`，核查 Flutter/浏览器缓存不会重放上一个人的结果。状态修改请求校验 CSRF 和 Origin，不把浏览器自动携带的 Cookie 当成防 CSRF 措施。

### 身份和撤权

接入服务作为一个 provider-neutral OIDC Consumer 注册，不为每个人单独注册 IAM client；校验 issuer、audience、签名、state、nonce 和 PKCE。持久绑定使用验证后的 `sub=anasIdentityAnchor`，改名只更新显示信息；同名新账号分配全新实例。既有门户的 `portal/oidc.go`、`server.go` 和 `store.go` 提供同仓库实现参考，但它们目前在 `package main` 内，不是可直接导入的通用认证服务。复用前需核对可提取边界，不把门户 Cookie 当作跨应用身份凭据。

用户从下载器退出时先删除下载入口会话，再发起 IAM 退出；IAM back-channel logout 撤销匹配 sid/sub 的会话，普通退出保留后台下载与做种。目录停用、删除或移出使用组时，撤销该用户全部应用会话并拒绝新请求，通过受管动作停止本人实例，保留文件与任务进度。撤权通知与核对复用通用 IAM/目录事件机制；纯 OIDC Consumer 不为此另接 LDAPS。目录或授权状态失去可靠性时拒绝访问，不用过期名单持续授权。应用保存与会话绑定的在途请求取消句柄，撤权时关闭文件流/长连接；仅在建连时做一次 ForwardAuth 无法撤销已经建立的文件响应。已发送到用户设备的字节不能收回。

上游没有 OIDC，协议端点由接入服务实现；后续必须验证三个独立方向：应用退出、IAM 退出、管理员无浏览器撤销。不同 IAM Provider 的支持程度分别记录，不能把单方测试推广到全部 Provider。规范来源：[Module IAM 与登出规范](/developer/module-development#使用-oidc-saml-的-module-双向登出设计规范)及[目录身份键要求](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/directory-identity-key.md)。

## 3. 用户实例管理

### 绑定与配置的单一来源

Module 保存最小的受管实例记录：`anchor → 不透明 instance_id`，附带经核验的文件资源引用、准入开关、资源预算及所需 P2P 端口。统一接入层的 Samba FS Provider 负责连接 anchor、域 SID/账号 SID、实际 UID/GID/附加组及当前 Home；通过已声明的只读 LDAPS 边界唯一解析账号与组，再通过实际 Winbind 映射取得数字身份。Gopeed 不维护另一份用户名目录表，也不按 RID 推算 UID；Home 的当前账号目录名不能作为认领凭据，同名新账号不能继承旧资产。个人 Provider、schema 和运行投影已有候选及隔离内核子集证据；完整发布不以这些子集替代。

管理员在 Module 的预配名单中指定目录用户，由受信入口解析为 anchor；普通用户不能提交宿主路径、任意镜像、Compose、UID 或网络选项。持久绑定记录随应用状态备份，入口读取冻结后的运行配置，容器实际状态由运行时观察；不再维护一套与 Gopeed 任务库同步的任务数据库。前述名单和记录格式是设计语义，尚不是可执行配置键或新 manifest 字段。

不透明实例编号由管理员受管开通一次分配并保存，plan/render 不修改持久文件归属。实际用途准备与核验在受管生命周期边界完成，不能递归修复已有 Home/Share owner、mode 或 ACL。新增用户失败保留可诊断状态，不把已有实例绑定到新目录继续运行；现有创建 Home 脚本也不能替代已有目录属主验证。

现有 Runner 在 `renderAll` 中复制 Module、执行 `render_env` 并应用 Hook `files`，随后使用 Module 的 Compose 文件；Module 可研究在此生成有限用户清单对应的完整服务集合。源码依据是 `internal/runner/runner.go`、`hook.go` 和 `manifest.go`，不是已有的动态实例 API。源 Module 仍须含可校验的基础 Compose；生成清单需继续满足服务命名、挂载、临时目录声明、镜像锁定和冻结 deployment 的现有校验。若校验不支持，不绕过门禁或在 Web 服务里另起 Docker 调用。

### 已选生命周期

| 事件 | 目标行为 | 数据处理 |
| --- | --- | --- |
| 管理员授权使用并预配 | 分配绑定与目录，生成独立状态、secret、通信目录与停止容器；未就绪不发布路由 | 不复用未知目录或旧账号实例 |
| 首次登录/本人后续请求 | 核对准入、人数与内存预算，唤醒本人预配实例，健康后转发；未开通或容量不足明确返回 | 请求不触发任意容器创建 |
| 同人多设备/重新登录 | 路由到相同实例与任务库 | 不因会话增加实例 |
| 关闭网页或普通退出 | 撤销相关 Web 会话；后台下载/做种继续 | 保留任务和文件 |
| 目录停用、删除或失去准入 | 拒绝访问并撤销全部流，在声明传播时限内停止本人实例；失败记录并重试，不能仅撤销网页访问 | 保留任务、文件与绑定，旧授权不得再次唤醒 |
| 重新获准 | 重新核验同一 anchor，重新授权 | 后台执行须显式恢复，旧撤权事件不影响新授权 |
| 进程退出/OOM | 有限重试并记录原因；重复失败停止自动重试，入口显示故障 | 不创建替代身份或空任务库掩盖故障 |
| Module 停止/卸载 | 停止入口与所有受管实例；卸载默认保留持久数据 | 永久删除另走显式操作 |

有后台工作或保留做种要求的实例继续运行；真正空闲后停止，保留容器对象和持久目录。人数分别限制已开通与同时运行实例，不能只按在线网页计数。停止后重新访问通过受限动作唤醒；维护和账号禁用优先阻止自动启动。

撤权停机需覆盖控制面/宿主重启，避免已禁用用户自动续传；传播时限在具体 Provider/运行时组合实测。入口不能因停机失败获得 Docker 或宿主防火墙的广泛权限；失败应拒绝访问、记录并有限重试，不谎报全部后台活动已结束。

预配发布采用“先准备，验证成功再开放入口”，未完成准备的实例拒绝路由；对同一 anchor 的重复配置不能重复建实例。单个用户新增/改限额应只影响该实例，不能重建其他人的任务容器；这需要真实 Compose 增量更新验证，尚未证明。整模块升级仍可能有短暂维护窗口，首版不承诺滚动无感升级。健康检查不能自动重置损坏状态。

### 按需启停与未采用的多进程替代

两种方式都可以按需运行，解决的问题不同：**停止空闲 Gopeed 减少运行引擎数；把多份 Gopeed 放进一个容器只减少外围运行对象，不合并这些 Go 运行时、BT 会话和任务存储。** 前面的 ABBA 实验测的是四份引擎与一份引擎，不是四容器与单容器中四进程的对照，不能拿它证明后一种的额外收益。

| 候选 | 谁按需启停 | 主要收益 | 保持既有隔离的工作与代价 |
| --- | --- | --- | --- |
| 每用户独立容器，管理员预配、请求时唤醒 | 已有的本人容器 | 空闲时不运行 Gopeed，继续使用容器挂载/网络/cgroup 边界 | 需要受限启停入口、健康检查、启动等待与空闲停止；复杂度中偏高 |
| 首次访问自动创建本人容器，再按需启停 | 本人容器及其存储/配置/端口 | 无需管理员逐人预配 | 还要处理权限分配、并发创建、容量准入、失败清理与恢复；复杂度高，简单替代是先预配再只做 start/stop |
| 一个常驻容器，内部每用户一个 Gopeed 进程 | 本人子进程 | 不需要每次操作宿主容器；也可让空闲引擎退出 | 需自管进程监督、用户文件/API/网络边界及每用户限制；要达到同等隔离，复杂度高，不能只 fork 不同配置的进程 |

**已选方案是预配容器按需 start/stop，保留容器对象与持久目录。** 创建和文件授权仍在管理员受管生命周期内做；请求只唤醒固定映射的已有实例，不接受浏览器传入任意容器 ID、镜像、宿主路径或命令。Docker 支持重新启动已停止的容器，因此不用每次使用都创建、结束后再删除。停止后 Gopeed 进程退出，任务库、已下载内容和断点文件继续保存在原来的持久目录；镜像/数据的磁盘占用与部分内核缓存不会因停止而全部消失。[Docker start](https://docs.docker.com/reference/cli/docker/container/start/)、[Docker stop](https://docs.docker.com/reference/cli/docker/container/stop/)。

#### 如何判断“使用完”

停止条件为：**成功认证的用户请求静默达到配置时长，并且没有任何需要保持实例运行的工作或在途响应。** 需求给出可调整的 600 秒建议初值，容量数值仍由管理员显式选择。不依赖浏览器一定发送关页通知，也不新增在线用户心跳系统；只要官方 UI 还在轮询，成功认证请求会延长保留时间，后台开着页面可能继续占用实例。

| 场景 | 建议运行行为 |
| --- | --- |
| 用户打开下载页或访问本人文件 | 检查准入，必要时启动实例；健康检查通过后再代理，启动期间显示等待 |
| 关闭网页、普通退出，但仍有下载/队列/校验/解析/解压等后台工作 | 继续运行，不能因网页关闭中断 NAS 离线下载 |
| 下载完成，但用户仍要求做种 | 继续运行；当前上传速度为零或暂时没有 peer 都不等于结束做种 |
| 做种结束或用户明确停止做种，其他后台工作也结束 | 没有在途文件/流式响应，且用户请求空闲超时后停止 |
| 全部任务由用户暂停，没有其他工作 | 可以保留暂停状态后停止，下次访问再启动；不能未经确认自动恢复已暂停任务 |
| 账号失去准入 | 撤销访问并停止本人实例，保留文件与进度；区别于普通退出/关页 |

“做种结束”由用户选择的持续做种或比例/时长条件决定，不擅自替用户修改。不能仅看任务 `status=done` 或 `uploadSpeed=0` 作为关机依据；已有实验已看到 done 的 BT 仍有真实上传。若启用无法可靠观测的扩展后台工作，默认保留运行并说明原因，不猜测已空闲。定时任务的自动唤醒需单独设计；无此能力时保持所需实例运行。

#### 唤醒、停止与恢复的最小边界

- 同一实例的启动与停止互斥；多个页面同时访问只合并为一次启动。未就绪请求有等待上限，失败显示暂不可用，不为同一用户再建一套空实例。
- 停止前先阻止停止动作与新请求并发穿越，排空在途响应并重新检查后台工作。停止过程中又有请求时，串行完成停止后再唤醒，不能一边停止一边让请求落入旧端点。
- 只允许受管入口启停本 Module 预配的实例。浏览器与下载子进程不接触 Docker socket；入口如何调用最小权限的受管生命周期动作尚未实现，不能把它假装成现有通用 API。
- 优先正常停止并等待退出。Docker stop 发送停止信号并在超时后强杀；Gopeed v1.9.3 收到 SIGTERM/SIGINT 后调用 `Downloader.Close()`。这只是源码依据，不是已经验证“任意时刻停止都能正确续传”；启动耗时、HTTP/BT 中途重启、任务/文件一致性与已暂停状态还需实测。[Docker 停止语义](https://docs.docker.com/reference/cli/docker/container/stop/)、[固定版退出入口](https://github.com/GopeedLab/gopeed/blob/v1.9.3/cmd/server.go)。
- 接入服务重启后先核对固定实例与真实运行状态，再发布路由；身份和目录绑定不变。容器停止期间的 UI/API/文件请求统一经入口唤醒，不另外维护一份同步任务库来假装引擎仍在线。

这样运行引擎数主要随“正在访问的人”和“仍需后台工作的用户”的并集变化，并受同时运行人数和内存预算限制。持续做种会占用名额；不能向管理员暗示离线任务都能随关页释放资源。具体实现与验收仍未执行。

#### 单容器多进程为什么不能只分目录

Docker 允许一个容器运行多个进程，但主进程需要负责子进程退出、信号转发和回收。每用户仍应有独立 Gopeed、状态、下载目录和认证端点；相同 UID 下仅换保存路径不构成文件隔离。[Docker 多进程说明](https://docs.docker.com/engine/containers/multi-service_container/)。

共享容器中还要分别解决宿主/容器内不同 UID 与权限、其他用户目录和进程信息的暴露、后端端点的互访、每用户 CPU/内存限制，以及父进程退出或整容器升级对全部用户的影响。特别是固定 v1.9.3 已复现的 `/fs` 认证边界：不同文件 UID 也不能阻止 A 通过共用 loopback 访问 B 的 Gopeed 文件接口。需要私有网络边界，或经过验证的原生 Unix socket/权限方案；已发布 Web CLI 的 TCP 硬编码问题也仍存在。

Docker 的资源限制首先作用于容器整体；一个容器里的每用户硬限制需要额外的 cgroup 分组与委托验证。若还要在容器内建立 mount/network namespace，需核查 capabilities/seccomp 和宿主策略，不默认提升为 privileged 来让隔离工具运行。[Docker 资源约束](https://docs.docker.com/engine/containers/resource_constraints/)、[默认 seccomp 边界](https://docs.docker.com/engine/security/seccomp/)。

因此单容器多进程技术上可行，也能按需启动/结束本人进程，但不采用为本轮路线。它需要重新实现一部分已经由独立容器提供的隔离与生命周期，资源收益尚未实测；既有 ABBA 也不回答这个对照。每用户独立容器的具体受限动作与资源后端进入实施计划 M0。

## 4. 文件与运行边界

### 统一文件能力的消费者

Gopeed 声明稳定主体、个人/公共 Downloads 用途和读写需要，通过统一资源生命周期使用 `ensure`、`inspect`、`revoke`；这些是接口目标，不是已通过运行验收的接线。SMB 需要本人 Home 与 Gopeed 申请 Downloads 均调用 Samba FS Provider 的同一 `ensure` 准备逻辑，在 AD、唯一 anchor 和实际 Winbind 映射就绪后核验创建；Gopeed 不另写创建 Home 的脚本，也不要求用户先经 SMB 登录。ANAS 冻结并核验实际引擎身份和准确挂载，通用一次性 root 任务只准备受管实例的 state/config/IPC。任务复用 `compose_run` 并只挂所需窄路径，Samba FS 不接管整个 DATA_PATH。文件字节由引擎直接读写，Web 文件响应继续走现有本人实例代理。

普通目录创建与 ACL 准备不要求 hostd；Gopeed 的宿主网络整形、正数硬配额和 guard 仍按其产品要求独立实现验证。跨模块契约及边界的验收见[统一文件需求](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/userdata-file-access.md)，不能用统一层文档通过替代 GPD 的端到端验证。初始化默认只准备 Home/Share 根，个人 Home 和用途按需；全员 Home 预建是可选策略，不成为 Gopeed 的前置条件。Home 存在不授予应用访问、公共写权限或自动开通实例。

### 挂载布局

```text
${SAMBA_FS_USERDATA_PATH}/Home/<当前账号目录>/Downloads/ → 本人容器 /downloads（读写）
${SAMBA_FS_USERDATA_PATH}/${SHARE_DIR_NAME}/Downloads/  → 单独授权的公共用途挂载
${DATA_PATH}/gopeed/instances/<instance_id>/state/ → 本人容器 /state（读写）
受管的运行通信目录/<instance_id>/                  → 本人容器 /run/gopeed
                                                  → 入口中的固定 socket 路径
本人有限大小的临时区                              → 本人容器 /tmp
```

这是已确认的新文件目标；`${SHARE_DIR_NAME}` 读取 Samba FS 当前分享名，不能硬编码。本人和公共用途只挂 Downloads 子目录，source/target/access/subject/service 的准确冻结与真实运行核验交给统一接入层，尚待实现，不能把目录存在当作归属。任务库、断点元数据、扩展及站点凭据仍放 DATA_PATH；socket/PID 留在瞬时目录，恢复后重建。个人未完成内容保留续传，直接写入公共 Downloads 的未完成文件按公共权限可见，不承诺完成后自动发布或复制。

每实例仅挂本人 Downloads、已授权公共 Downloads、本人状态和必要通信目录；不挂整个 Home、Samba FS 根、他人 Home、Docker socket 或宿主根。入口不挂全部下载文件，内容仍经选定实例的 `/fs` 代理。实例使用本人真实非 root Samba UID/GID/附加组，核验容器到宿主的身份映射，去除多余 capabilities，使用 `no-new-privileges` 和显式可写目录。个人默认目录 0700、文件 0600；公共权限按分享配置及默认 ACL 验证。当前单 UID state/config/socket 和 0077 umask 不证明跨 UID IPC 或公共协作写已可用，须单独设计精确权限，不放宽所有用户的通信访问。Gopeed guard 的 root 放行/撤销授权独立保留，不能为修 IPC 把普通引擎提成 root、加入文件管理员组或开放 world 权限。[Docker 挂载行为](https://docs.docker.com/engine/storage/bind-mounts/)、[容器权限边界](https://docs.docker.com/engine/security/)。

Gopeed 的 `whiteDownloadDirs` 及服务端写入校验只允许本人 `/downloads` 和经授权且实际可写的公共 target；只读公共挂载不能成为下载目标。公共 target 的具体名称与声明在统一接口接线时落实，不作为当前可用配置字段发布。真实路径、符号链接、torrent、编码、解压和插件写入必须落在用途授权、分享级上限、POSIX/default ACL 和只读挂载的交集内，不从浏览器输入拼接宿主路径。

四种分享组合遵循 Samba FS：`all_rw` 允许普通已认证域用户获准读写；`all_read_group_write` 下普通域用户最多只读，`FS Share RW`/`FS Admins` 保留获准读写；两种模式各与 `SHARE_GUEST_READ_ONLY=No/Yes` 组合，前者拒绝 guest，后者只开放 SMB guest 只读。Gopeed Web 始终要求登录。获准公共写入者可编辑、覆盖和删除彼此的公共文件，不设仅创建者可写规则。首阶段只接已验证基本 POSIX/default ACL，任意 Windows 细粒度 ACL 无法证明等价时拒绝本地挂载，SMB 路径须另行支持和验证，本候选尚未支持且不自动回退；不关闭 ACL 检查。

首版建议只开放经审核扩展；用户自装脚本/扩展的策略需明确。它们与本人引擎共享实例权限，不能对本人的 cookies 和文件形成内部隔离。允许下载并不应隐含授予任意内网扫描或宿主管理访问权。

### 网络和 P2P

> 2026-11-22 更新：宿主限速已删除。宿主 veth 上只保留地址隔离规则，不再使用 IFB 和 HTB；个人限速改由引擎执行，全局限速由控制服务在超额后收紧。下文的 `tc`/IFB 整形描述保留为当时的设计记录。

本节落实 [Gopeed 需求](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/dev-docs/requirements/gopeed-module.md)的 `GPD-R-020`、`GPD-R-024`、`GPD-R-033—GPD-R-037`。宿主 veth、`tc` 和 IFB 属于 Gopeed 引擎网络限速与隔离的实现范围，不是通用文件共享能力或其他文件 Consumer 的基础依赖。

| 名称 | 作用 | 当前 Gopeed 候选用法 |
| --- | --- | --- |
| 宿主 veth | 容器 `eth0` 的宿主侧虚拟接口 | 找到对应用户引擎的流量边界，不接管整机物理网卡 |
| `tc` | 配置 Linux 网络分类、队列、整形和过滤的工具 | 标记用户流量、限速、执行地址隔离与重定向 |
| IFB | 接收重定向流量、可配置出口整形队列的虚拟接口 | 同一工作区/Module 共用上传和下载两个池，各用户对应池内的独立 class |

从引擎看，上传对应宿主 veth 的 **ingress**，下载对应其 **egress**；两者分别重定向到上传/下载 IFB 的出口队列。共享父额度约束所有用户总量，个人 class 再约束本人上限；不是每人一份相同的总额度，也不承诺固定均分或最低带宽。

引擎直接连接 HTTP 服务器和 BT peers，下载/做种数据不经过网页登录入口，所以只限制 Web 代理不能兑现引擎限速。浏览器取回已有文件的响应正文是另一条路径，由 Gopeed gateway 的带宽控制负责。

当前内部候选通过 Docker 实际 PID、cgroup 和 network namespace 核验 veth，不接受用户自报接口名。操作宿主 veth/IFB 需要单独的宿主网络授权；Samba FS 容器的 root 或它自身 namespace 内的 `NET_ADMIN` 不会自动赋予该权限。若更换网络执行后端，仍须验证准确的宿主 namespace、能力与对象边界，不扩大文件 Provider 权限。网络设施和完整 Gopeed 的运行验收保持独立，不能因文件层 M0/M1 开始实施而记为通过。

源码依据：[Gopeed 渲染](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/hook/render.go)、[网络整形](https://github.com/anas-project/ANAS/blob/master/internal/runtimelimits/network.go)、[veth 查找](https://github.com/anas-project/ANAS/blob/master/internal/runtimelimits/peer_linux.go)、[网络隔离](https://github.com/anas-project/ANAS/blob/master/internal/runtimelimits/isolation.go)、[Gopeed 宿主 guard](https://github.com/anas-project/ANAS/blob/master/internal/hostaction/runtime_guard_linux.go)。宿主执行的历史候选与实测边界见[资源设计](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/docs/architecture/resources.md)。

Web/API 只用 socket；各下载实例使用隔离的出网边界，阻断其他用户网络、宿主管理端口和容器控制服务。允许公网 HTTP(S)、BT 所需连接及必要 DNS；内网下载源按管理员明确允许的范围开放。仅使用默认共享 Docker bridge、仅不发布端口或仅设置 API token，都不能证明隔离。Docker 网络 namespace 不自动阻断所有容器互访，需验证实际转发和防火墙规则。[Docker 网络与安全](https://docs.docker.com/engine/security/)。

需要 P2P 主动入站时，为每实例分配唯一宿主 TCP/UDP 端口，映射到实例 BT 监听端口，并单独处理宿主防火墙、路由器/NAT 与外网可达性。Gopeed 的 `listenPort`、`seedKeep`、`seedRatio`、`seedTime` 是实例级配置；Web HTTPS 的 443 入口不会自动转发 BT UDP。首版可以先验证主动出站下载，再对明确需要的用户启用入站；其公网速度/连通性不能由受控 seed PoC 推导。[固定 BT 配置](https://github.com/GopeedLab/gopeed/blob/v1.9.3/internal/protocol/bt/config.go)。

### 空间配额与其他应用

个人硬配额仅覆盖已登记的本人 Downloads；公共 Downloads 容量单列，不能套用某个个人 qgroup。bind mount 不等于目录配额，实际 Samba UID 也不自动证明正确计费边界。不会自动将 Home/Downloads 转为 Btrfs 子卷、启用全盘 quota 或迁移旧 private。缺少可靠硬限则拒绝正数配额，管理员明确选择 0 才表示不单独设限；低水位不是物理空间预留。未知大小 HTTP、BT 预分配、稀疏文件和并发写入须以实际后端验证。

默认不做跨用户硬链接、下载去重或共享做种。同一内容分别下载时独立计费，文件系统去重/reflink 的潜在节省不作为容量保证。跨 Module 访问继续授予具体用途权限，不自动复制；公共目录的未完成文件可见性按上文明确的公共写入选择处理。取消开通和卸载保留个人及公共文件。

## 5. 资源开销与容量方法

### 已知与未知

最初两用户隔离 PoC 已验证 HTTP(S)、torrent/magnet、任务/文件隔离及真实 UI，当时没有采集资源成本。2026-11-03 已补做 ln 两实例六阶段资源实验，结果见 [研究第 12 节](/research/web-downloader-anas-integration#_12-ln-两实例资源实测-2026-11-03)：128 MiB 文件、每协议源端 2 MiB/s 下，进程 RSS 每实例峰值约 166 MiB，含文件缓存的两组内存同时峰值约 825 MiB；混合阶段平均 CPU 每实例约单核 4.77%。首次空闲约 26 MiB，留有 BT 会话后的空闲约 165 MiB，不能把所有常驻实例都按首次空闲估算。

该实验使用 768 MiB/实例保护上限、私有进程 namespace 和分组计量的源/relay，不是 Docker 正式部署、512 MiB 限额或正式 OIDC 入口验收。下述数字仍仅用于制定后续压测起点，不是测量值、最低配置或容量承诺。

随后补做相同四个 BT 的“四实例各一任务 / 单实例四任务”ABBA 对照：统一总内存 1.5 GiB、相同两 CPU affinity、总源速率上限 8 MiB/s，两个布局各两轮。整组下载 PSS 峰值分别约 536—570 / 534—549 MiB，完成相同 512 MiB 的 CPU 总时间约 6.86—7.32 / 7.27—7.50 秒；BT 后空闲 PSS 四实例约 63 MiB、单实例约 40 MiB。本限定负载下固定增量较小，支持继续独立实例路线，不意味着单引擎具备用户授权。实际速率波动、进度对齐和 namespace/容器边界见 [研究第 13 节](/research/web-downloader-anas-integration#_13-四实例各一-bt-与单实例四-bt-的等预算对照)。

| 开销 | 随实例数变化 | 主要影响因素 |
| --- | --- | --- |
| 官方 UI | Flutter 在浏览器运行，服务端不为每人运行浏览器 | 同版本镜像层可共享；浏览器内存另计，Web 静态文件不应按 N 份镜像磁盘简单累加 |
| Gopeed 常驻 | 每个运行实例都有 Go runtime、任务状态与网络会话，基本随 N 增加 | 历史任务数、启用协议、连接数、扩展、日志与各实例自己的缓存 |
| HTTP(S) 活跃 | 活跃用户、任务并发与每任务连接数共同影响 | TLS、缓冲区、吞吐、远端限速 |
| BT 解析/下载/做种 | 每实例独立 BT/DHT/peer 会话，存在额外连接和缓存开销 | 文件数、peer 数、hash 校验、重校验、上传比例及长期做种 |
| 共享入口 | 一份固定开销，另随并发请求和文件转发增加 | TLS、OIDC、活动流、socket 数；大文件流式转发，禁止全量载入内存或无界代理落盘 |
| 主机与存储 | 各实例一起竞争 | 页缓存、网络 conntrack、文件句柄、磁盘随机读写、备份和快照空间 |

Linux 容器共享宿主内核，不等于每用户一台 VM；但独立实例也不会共享 Go 堆、任务缓存和 BT 状态。只加进程 RSS 容易遗漏页缓存、socket/内核计费，也可能重复计算共享页；优先采集实例 cgroup 与整机指标，PSS/RSS 作为辅助。tmpfs 使用同样占用内存，不能把 `/tmp` 设为无限大。容器默认没有资源上限，应显式限制并核对实际生效。[Docker 资源限制](https://docs.docker.com/engine/containers/resource_constraints/)、[cgroup v2 计费与限制](https://docs.kernel.org/admin-guide/cgroup-v2.html)。

### 测试起点与预算示例

可先试验每实例内存硬限 **512 MiB**、CPU 上限 **1 核等效**、同时运行 **2 个任务**、HTTP 每任务 **4 连接**，共享入口单列 **256 MiB** 试验预算；再根据 BT 重校验、实际文件数和长时间峰值调整。这是可被压测推翻的起点，不建议未经实测直接作为发布默认值。HTTP/任务并发应同时在入口校验与引擎配置中约束，不能依赖用户不修改设置；连接、PID、打开文件数和日志上限同样按实测设定。

| 同时保留的运行实例 | 以上试验上限之和（含入口） | 不包括 |
| --- | --- | --- |
| 2 | 1.25 GiB | 宿主、IAM、Traefik、其他 Module、额外系统开销与安全余量 |
| 5 | 2.75 GiB | 同上 |
| 10 | 5.25 GiB | 同上 |

上表是容器预算之和，不是预计日常使用量，也不是“有这些 RAM 就一定够用”。按需运行时 N 为**正在启动、运行及停止中的实例数**，持续下载/做种也计入，不能只数当前在线网页；已停止的开通用户仍占 `max_users`，不占运行名额。CPU 的 1 核限制是最大使用速率，不是给每人预留物理核心；10 实例同时校验仍会竞争 CPU。物理容量不足时减少同时运行人数或降低经验证的并发，不能承诺通过限额凭空增加吞吐。

规划时采用 `宿主需求 = 现有服务峰值预算 + 共享入口预算 + N × 空闲基线 + 活跃实例增量 + 系统余量`；拿到负载数据前可先用实例硬限之和做保守预算，但总限制也需留宿主余量。轻量 HTTP 的结果不可用于 BT/扩展负载。网络吞吐还受下载与做种上传总和制约，CPU/内存限额不会自动限公网带宽；若固定版本没有可执行的限速能力，需要明确的网络整形或降低并发，不能编造配置项。

### 后续容量验证建议

固定 Gopeed/UI 制品、架构、内核、容器运行时、限制与网络模式，分别测 1/2/5 个实例，再按目标人数扩展。负载包括：空闲、带真实历史任务的空闲、HTTP(S) 并发、magnet 元数据、BT 下载/校验/持续做种、本人文件转发以及备份窗口叠加。至少覆盖一次大于内存的数据集与较多小文件种子，不能只复用 512 KiB 合成源。

记录稳态与峰值内存、OOM/重启、CPU、磁盘吞吐/延迟、网络上下行、打开文件数、peer 数与宿主余量；单用户达到限额时观察他人任务和 IAM/入口。强杀/OOM 后验证断点与任务库可恢复，磁盘满与配额耗尽时验证文件和其他用户不被破坏。真实限制通过 runtime inspect 和 cgroup 核对，不能只看 Compose 文本；cgroup 版本或控制器不支持时标记阻塞。新原始日志留在 Git 外，结论进入后续配套计划，不在本文写虚构结果。

## 6. 升级、备份与未决点

Gopeed/UI 固定同一源码和制品基线；v1.9.3 的文件认证风险由全路径入口与不可直连后端控制，新版必须复测。首次配置保留完整协议默认值，避免 PoC 已复现的部分 `protocolConfig` 整体覆盖问题。按实例停止并等待正常退出后备份任务/session 与相关文件；恢复下载结果、应用状态、身份绑定及 secret，通信端点重新生成。映射缺失时拒绝授权，不从用户名或目录名自动认领。整模块停机备份是最简单的初版一致性方案，在线无损备份另行论证。

当前 Hook 已换成 file_access 声明，Samba 个人准备、Core 真实身份/挂载、窄范围应用准备和启动前内核验证已进入候选；宿主 runtime-limits/guard 直接核验当前受保护文件绑定及实际进程，不再读取 private-grant 或使用工作区引擎身份。共享用途、完整撤权恢复和真实安装未通过。正式需求保持 54 条矩阵及配套计划，正式通过数仍为 0/54；旧隔离与资源 PoC 保持原范围。

正式配置只有一个规范来源：[需求 §5](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/dev-docs/requirements/gopeed-module.md#5-配置归属字段与计量)。已有 manifest/Hook 定义人数、内存、速率及个人配额参数；统一文件资源、Samba 绑定和跨 UID 接线方向已确认，正式 schema 与执行仍待实现，不以文档语义虚构可用配置键。

M0 还需冻结受限动作/文件区接口、目标宿主硬配额与共享限速后端、具体测量判据和 Provider 组合；人数/预算由管理员明确选择。首发只声明固定版本实测通过的协议、扩展及 P2P 入站能力，不把未验证扩展默认开放。路线与撤权停机策略已确认，不再作为未决点。

证据来源与限定实测见 [Web 下载器研究](/research/web-downloader-anas-integration)；当前文件规范为 [Samba FS 文件访问](/developer/samba-fs-file-access)，详细接线边界见 [Module 文件设计](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/docs/architecture/private-files.md)。恢复需覆盖用户内容、owner/ACL、域身份映射及 DATA_PATH 状态，不能仅凭 userdata 标记证明完整。接入方案未部署。
