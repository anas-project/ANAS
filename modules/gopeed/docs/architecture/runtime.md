---
doc_type: architecture
status: proposed
created: 2026-11-03
updated: 2026-12-21
---

# Gopeed M0 运行时接入设计

文件方向已确认采用[通用 userdata 接入层](https://github.com/anas-project/ANAS/blob/master/docs/architecture/userdata-file-access.md)，Samba FS 是首个 Provider，[本人 Home 与公共 Share 用途](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/docs/architecture/private-files.md)继续遵守 D1/D2/D3。平台协调声明式 `ensure/inspect/revoke`，Provider 验证稳定身份和实际 Winbind UID/GID/组，ANAS runtime 将用途绑定到真实挂载与进程凭据，并在授权变化后停止或重建消费者；`revoke` 不删数据。userdata 文件直接由引擎读写，不经通用全文件代理。`file_access`/`local_posix` 为尚未实现的设计名称，跨 Module 的判据及分工见[需求](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/userdata-file-access.md)和[计划](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/userdata-file-access.md)。

基本目录/ownership/ACL 可由受限 rootful Samba FS 和通用一次性 root 准备任务完成；state/config/IPC 准备复用现有 `compose_run`，固定操作、仅挂窄路径，不让 Samba FS 接管全部 DATA_PATH。引擎仍以本人非 root 身份运行。保留 Unix 后台并精确授权网关和本人 socket；旧单 UID 的 0600/0700 权限、runtimeguard 与真实多 UID 适配尚未实现验证，TCP 不自动回退。hostd 仅是网络、硬配额、guard 等特权能力的可选后端，不是基本文件接入依赖；Gopeed 所配置的正数硬配额和资源保护仍必须可执法。

> 状态：每用户容器、anasd + Compose 与通用 userdata 方向均已确认，不新增常驻宿主助手。下文 private registry、统一工作区 UID 及 Unix socket 补丁属于现有旧候选；配置/控制模型、通用受管实例接口、Gopeed HTTPS 消费者/生命周期、OIDC/撤权和 manifest/Hook 已有内部接线及本机测试，不能作为新跨 UID 实现。真实 Docker、Provider、重建引擎与资源后端仍未正式验收。本文对应 GPD-R-020、GPD-R-029、GPD-R-045，并说明其他阶段的依赖，不改变验收范围。

依据：[需求](../../dev-docs/requirements/gopeed-module.md)、[计划](../../dev-docs/plans/gopeed-module.md)。本文是开发设计；接口与消费者已有源码，示意图不是可安装部署。

## 1. 当前代码约束

2026-11-03 开始实施前核对如下；表中缺口为当时基线，后续新增的通用入口见 §2：

| 能力 | 已有实现 | 对本次的影响 |
| --- | --- | --- |
| 宿主动作 | `internal/hostaction/registry.go` 是编译期动作清单，当前为 Incus；对端仅接收 root/root | 不能由 Web 容器直接发任意动作或注册一个脚本获得 root |
| Module 动作 | `internal/jobexecutor/module_actions.go` 明确仅用于非特权冻结执行器 | 不通过一个 Module command 绕过宿主动作边界 |
| 服务认证 | `internal/serviceauth` 支持精确 workspace/resource grant；`internal/api/httpapi/service_routes.go` 当前没有实例控制服务接口 | 不能假称已有服务 token 可调用 Docker |
| OIDC | 门户和记账服务使用已有 go-oidc 库，认证实现位于各自 `package main` | 不直接导入整个服务，也不增加第三份自制 OIDC 协议实现 |
| 文件区 | `docs/architecture/user-private-files.md` 为提案；未发现已实现的 storage_id 分配/授权入口 | 禁止 Module 自行用用户名创建路径作为正式实现 |

最初先建立独立配置和容量模型；后续按确认设计接入 Core、真实 manifest/Hook 与认证控制服务。当前下载准入仍关闭，模型测试不能代替真实 Docker 验收。

## 2. 推荐复用 anasd 与 Compose

实例控制复用既有常驻 `anasd`、`serviceauth.Manager`、部署读取器、workspace 排他锁和 `runner.runCompose`，不新增常驻宿主助手、systemd unit、另一套服务 token 或容器数据库。原候选增加**通用的已登记 Compose 实例控制入口**及其冻结声明；新的 userdata 层及一次性 `compose_run` 目录准备也由现有生命周期协调，Core 不增加 Gopeed 专有用户或任务语义。

```text
共享入口：OIDC 会话 → anchor → 本人 instance_id
  → 现有 anasd Service API（读取服务 token；Module 自动交付接线仍待实现）
    → 精确 workspace / module 授权与审计
      → 当前冻结 deployment 中的 instance_id → Compose service
        → 现有 Compose endpoint、项目归属和 workspace 锁
          → inspect / start / stop 一个已登记服务
```

### 已实现的通用接口候选

通用入口仅允许 `inspect/start/stop`，请求提供 workspace/module 的公开标识、不透明实例编号、预期 deployment ID、审计关联 request_id 与超时；写操作额外要求 inspect 返回的运行 generation。容器重建或重新启动会改变 generation，迟到的旧 stop 不能中断新一轮执行。request_id 不代表持久幂等。拒绝容器 ID、镜像、宿主路径、argv、shell、exec、create/remove 和任意 Docker URL。服务 token 只授予本 Module 的实例控制权限，不复用管理员 Cookie 或授予全 workspace 管理权。人是谁由 Gopeed 接入服务验证，anasd 单独校验服务身份的对象边界。

Module 在 `runtime.instances_file` 指定受管相对路径，文件采用 `anas.managed-instances/v1`，包含 controller_service 与 `instances: instance_id → service`；Core 冻结映射并校验服务属于本 Module、编号唯一且不包含常驻控制服务。服务/编号集合只能在管理员 apply 时改变，普通 API 不能注册。仅启用此声明时使用 anas.deployment/v2；同时采用私有文件声明时使用 v3；旧执行器明确拒绝，不静默回退全部服务启动。当前候选从 Docker 观察进程/健康、项目/workspace 归属和配置 hash，并核对制品摘要，不能信任浏览器、可变源目录或客户端报告。资源限制、网络规则与硬配额尚未在真实宿主核验，不能以配置 hash 替代 cgroup/文件系统执行证明。

部署激活后失效的旧请求必须拒绝。启动只用既有停止容器的 `start`，不通过 `up` 隐式创建/重建；对象缺失显示需管理员重新 apply，不认领同名外部容器。每次写操作沿用 `ensureComposeProjectOwnerBounded` 一类的 daemon 观察，不只检查字符串前缀。对服务名和实际唯一容器 ID 做精确核对，歧义拒绝。端点、环境、命令取消与日志脱敏复用已有实现。

### 健康检查失败后的再次访问

网关只对已经核验的实例复用运行状态。健康检查超时或中断后，网关保留该实例的运行名额，拒绝转发。下一次获准访问时，网关先向 Core 查询原实例。确认仍在运行时重新检查应用接口和授权，确认已停止时才按准入规则启动。查询失败时继续保留名额。已通过检查的请求不增加逐次宿主查询。

### 与整个 Module 的生命周期协调

现有 `DeploymentLifecycleService` 的输入只有 Module 列表，会展开依赖/被依赖范围；不能直接给入口此权限来启停所有人。新增入口按登记的单服务执行，不触发 Module 级依赖操作。启动前检查维护/备份/部署切换锁，不能越过冻结部署和恢复前置条件。

管理员 apply 预创建用户容器并保持停止，常驻控制服务按既有生命周期启动；普通 Module start/restart 不隐式启动全部用户。当前候选在普通启动时先 create 按需服务，再仅 up 普通服务，备份恢复也不执行无服务选择的 start。冻结声明区分两者；不能仅使用 Compose profiles，Runner 显式列服务时可能仍激活该 profile。Module stop/备份仍覆盖所有正在运行的受管实例。

人数/内存预算由唯一 Gopeed 控制面协调；anasd 提供精确容器动作和可信结果，不保存第二份任务库。动作结果不确定时保留运行名额，重新观察后收敛。后续如要求对失陷控制面也强制全局人数/资源总预算，再将通用预算声明纳入运行时边界，不能把当前进程内准入模型宣传为抵御恶意控制面的宿主硬限。

### 为什么暂不直接改用 compute/Incus

已有 `compute` Contract 与 `internal/computeclient` 确实具有租约、受限证书、每实例 start/stop、资源额度和网络隔离，是另一个可复用方向。但当前接口只接受 Incus container/VM，不是现有 Docker；不接受任意宿主 bind mount，私有用户文件区导入/挂载和全局流量共享池也不是已完成能力。直接切换会增加 Incus 依赖并改变本次 Docker 验收范围，不能未经确认替换。保留 Docker 时，复用 anasd 的增量更直接。

用户已明确选择本复用方案。原先提出的专用常驻宿主助手保留为未采用的历史候选；已确认的新目录准备采用通用一次性 `compose_run` 任务，按冻结授权挂载窄路径，不增加常驻宿主服务。

## 3. 配额、网络与文件授权的前置条件

项目推荐 Btrfs，并保留其他文件系统的基础文件访问能力。旧候选的正数硬配额后端为 Btrfs qgroup，不引入 XFS；通用 userdata 层不因此依赖 Btrfs 或 hostd，具体启用的资源能力分别验证。

- **硬配额**：Gopeed 正数个人额度必须由可靠后端落实，只计本人 Downloads，公共容量单列。原 private/Btrfs 候选使用独立子卷及已启用、一致的 qgroup，按 referenced bytes 约束，临时镜像内核验证不证明 Samba 布局已支持。其他文件系统明确额度为 0 时可继续基础访问，正数额度无后端则拒绝；不自动把 Home/Downloads 转子卷、开启全盘 quota、重挂载或用轮询冒充硬限。详见[资源设计](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/docs/architecture/resources.md)。
- **共享带宽**：代理只能限制浏览器取文件，无法限制引擎 BT。宿主整形只作用于本 Module 新建、受管的接口/队列，维护全局父额度及用户子额度；不得替换宿主物理网卡的现有 root qdisc 或清空防火墙。具体 tc/接口拓扑先做隔离验证，未通过前不发布带宽支持声明。
- **userdata 文件**：平台声明用途并协调 `ensure/inspect/revoke`；Samba FS Provider 核验 anchor、域 SID/用户 objectSid、实际 UID/GID/组及 Home/Share 基础 ACL，runtime 绑定挂载和实际凭据。用途按需准备，不默认预建全 AD Home。state/config/IPC 由窄路径一次性任务独立准备，不放进 userdata；新接口和跨 UID 组合仍待实现，某个路径可写不等于授权。
- **后端**：使用固定 v2.0.0-beta.4 Web 启动入口的小补丁，以 Unix socket 提供 UI/API/文件，省去每人独立 relay。补丁与官方 UI 同基线重建；失败则评估历史私有 loopback relay 的额外成本。两者均不能将 TCP 后端暴露到用户下载网络。

配额、整形或 guard 确需宿主特权时，可复用已有 hostd 编译期动作；不能将 hostd 设为基本文件接入或 ownership/ACL 准备的统一前置条件。无论选择哪个受支持后端，Gopeed 已声明的网络、配额和启动保护必须有真实证明；旧 runtimeguard 的单 UID 授权不能直接复用于新凭据。实例启停接口不接受任意宿主写入参数，单独实现启停或挂载也不代表完整 GPD-R-020/资源验收通过。

## 4. 实施顺序与复杂度

完整正式接入仍为**高复杂度**，原因是 OIDC/撤权、通用 userdata 授权、真实用户凭据、IPC/runtimeguard 与资源后端需要配合。方向已确认；实现分开交付 Provider、通用协调及 runtime/一次性准备，再验证 Gopeed 的网络/配额等具体能力，不把基础文件挂载与全部宿主特权能力绑为一个门槛。仍需维护、备份、失败恢复和越权反例验证。

用户已确认具体复用设计，按该范围推进无需再次征询。独立配置、默认/覆盖、人数/内存准入、空闲判定，以及通用实例声明和服务入口已有内部实现；实际执行结果见配套计划。Gopeed 已有 HTTPS API 消费者和生命周期协调器，处理健康等待、响应计数、撤权取消和不确定结果；现已有 manifest/Hook/登录入口接线，没有真实 Docker 验收。平台文件授权与 OIDC 复用已有内部候选；宿主资源能力继续按原计划落实，不降低要求，不改现有 ln 容器。


## 5. 本轮消费者与上游核查

共享包 `internal/userinstance/instanceclient`（2026-12-06 由 `modules/gopeed/runtime` 移出，Module 名改为参数）固定消费现有 anasd 入口；`control.Lifecycle` 组合容量模型和该 API；容量、唤醒、空闲停止与撤权的实现同日移到共享包 `internal/userinstance/control`，`modules/gopeed/control` 只保留把 Gopeed 配置和引擎工作状态转换成共享输入的适配。OIDC 浏览器会话与持久撤权状态同日移到共享包 `internal/userinstance/auth`，Cookie 名和状态文件 schema 由 Module 名生成（Gopeed 仍是 `__Host-gopeed-*` 与 `anas.gopeed-auth/v1`，已有状态文件不受影响）；`modules/gopeed/auth` 只保留恢复页、状态页、账号菜单脚本和把它们挂到共享服务上的适配。实例绑定来自受管部署，Acquire 取得的响应凭证覆盖整个传输；普通 Close 不停后台任务。生命周期撤权标志由持久认证服务的界线与停止待办补充，控制服务重启后继续尝试停止。固定版原生 API 状态适配器和 5 秒扫描已接线，未完成真实引擎验收；Module 自动服务 grant 登记仍未交付；当前由管理员在既有 serviceauth 配置精确 grant，既有 Manager 交付/轮换服务 token。完整边界见[技术说明](../technical.md)和[实施结果](../../dev-docs/plans/gopeed-module.md)。

2026-11-03 通过官方仓库重新核对固定 v1.9.3：标签指向 commit `a5cd53f94c18ac65add684b1113fa5f0b47cc4da`。[Web main.go](https://github.com/GopeedLab/gopeed/blob/a5cd53f94c18ac65add684b1113fa5f0b47cc4da/cmd/web/main.go) 确实固定 Network=tcp；[StartConfig](https://github.com/GopeedLab/gopeed/blob/a5cd53f94c18ac65add684b1113fa5f0b47cc4da/pkg/rest/model/server.go) 与 [BuildServer](https://github.com/GopeedLab/gopeed/blob/a5cd53f94c18ac65add684b1113fa5f0b47cc4da/pkg/rest/server.go) 支持 unix listener，文件路由和 API 共用它。[官方构建流程](https://github.com/GopeedLab/gopeed/blob/a5cd53f94c18ac65add684b1113fa5f0b47cc4da/.github/workflows/build.yml) 先构建 Flutter 官方 UI，再嵌入 Go Web 二进制；因此不能只重编一个没有官方 UI 的后端，就沿用历史 Web 制品验收。此次核查后已按用户确认添加入口补丁和构建配方，并验证补丁能精确应用；尚未完成重建镜像或真实引擎运行。

### 已确认的入口补丁范围

仅修改固定上游 `cmd/web/main.go`：Web listener 固定使用 Unix socket `/run/gopeed/api.sock`，无用户可修改路径，也不回退 TCP。保留官方 WebFS、下载引擎、任务库和协议实现；非 root 运行，socket 只在本人通信目录可见，设置限制性权限。网关独占各自通信挂载，不将后端 HTTP 暴露给下载网络。官方 UI 与引擎同 commit 构建，产物使用 ANAS 自己的 digest，不能沿用原版 PoC 摘要。

复杂度为中：一个小型上游入口补丁及构建回归，减少每用户 relay 进程。成本是上游升级时重新核对入口、socket 权限、完整 protocolConfig 初始化、任务续传和官方 UI/文件/API 回归。较简单的无补丁候选为每人私有 loopback relay，但增加进程、私有网络 namespace 接线和健康观测成本。按开发规范“上游源码补丁”条款已取得用户明确同意，补丁位于 `engine/patches/0001-unix-web-listener.patch`；构建同 commit 官方 UI。官方 UI/API、任务续传与完整 protocolConfig 回归仍待执行，不能沿用原版制品通过结论。

2026-11-03 初期控制服务尚无这些执行后端，代理在唤醒前返回 503。2026-11-05 已加入原 private 布局的子卷、宿主限制、启动门控和本地空间保护内部接线，并撤回高频续期；最新实现及未验收范围见[资源设计](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/docs/architecture/resources.md)。健康仅代表认证进程可用。动态每用户后端 token 的受管轮换尚未实现，候选不支持通过重生成绑定映射轮换；不得用丢弃 Secret Store 重新认领旧实例。
