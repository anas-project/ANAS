---
doc_type: plan
status: implementing
created: 2026-11-07
updated: 2026-12-22
---

# userdata 统一文件接入实施计划

验收依据是[统一文件接入要求](../requirements/userdata-file-access.md)的 30 条稳定需求，设计见[统一文件接入层](../../docs/architecture/userdata-file-access.md)。方向已经用户确认，不重复请求统一中间层、Samba FS Provider 或受限 root 准备任务的许可。

当前状态：个人Home、真实身份/目录对象、Core投影和Gopeed Hook已有候选实现；Samba原生模块与双架构镜像子集、Core/systemd hostd、双用户HTTP及官方UI子集已验证。最新§23及Gopeed计划§40将真实AD/Winbind、LLNG与官方UI放在同一新VM，核验移组/停用事件的实际消费及准确实例退出，保留本人文件和旁观实例。最终宿主十项基线通过，历史失败和nft差异未掩盖。完整发布/安装器、公共用途、目录恢复/重放和备份仍待验收，**正式矩阵仍0/30、Gopeed0/54**。未操作既有业务容器或业务文件，未发布、提交或推送。

## 1. 确认范围与基线

2026-11-07 用户同意上一轮建议：统一声明式文件授权层、Samba FS 首个 Provider、ANAS 负责真实 UID/挂载/撤权，基本目录操作可在受限 rootful 容器执行；应用自有 state/config/IPC 使用通用窄范围一次性任务，hostd 仅是宿主特权能力的可选后端。复用现有资源与 Compose 生命周期；准备任务使用 `compose_run`，对已运行身份服务的只读查询可声明固定 `compose_exec`，避免重跑其初始化入口。不增加常驻文件服务、用户数据库或按秒权限扫描。

本次需求来自已确认职责与 Samba D1—D3、稳定身份/目录事件/Module 数据归属标准。全员 Home 预建仍是可行性讨论，不擅自改变按需默认或预建全部用途目录；不会因此阻塞已确认的基础接入实现。

核对基线是 HEAD `feb3934a65ecfb66c6832bd8de9af2125412568e` 加现有工作树，已有大量其他主题修改，必须保留。以下是实施前的缺口；各轮候选与剩余限制见 §6—§8：

| 位置 | 当前事实 | 本计划动作 |
| --- | --- | --- |
| `internal/runner/resources.go` | 已有 Provider 操作和资源状态，运行配置投影只支持已接入 Contract | 增加中立文件结果校验、冻结和投影，不只添加 YAML |
| `modules/samba_fs` | 有 Winbind/共享政策；个人 Home 由 SMB root preexec 按需创建，已有目录直接跳过 | 补可信 anchor/SID/宿主身份与已有目录核验，复用统一准备入口 |
| `11-samba_fs.sh`、`services.d/winbind/run` | cont-init 先于 Winbind 服务 | 在 AD/anchor/Winbind 就绪后执行身份相关准备，不在早期脚本里按名字循环 |
| `modules/samba_dc/anchor_worker/event_journal.py` | normalizer 当前覆盖 Add/Modify/Delete，没有对象 Rename/Move | 补齐必要事件覆盖与可靠消费，验证移出人员范围/改名失效 |
| `modules/gopeed/hook/render.go` | 仍为 private registry、工作区 UID，state/config/IPC 同 UID | 接统一文件资源，改为本人引擎身份，控制面身份保持独立 |
| `internal/hostaction`、`internal/runtimeguard` | 现有配额/guard 假设部分来自 private 绑定与工作区 UID | 仅在消费者阶段适配已批准用户绑定；基本文件层不强制这些能力 |

## 2. 里程碑与需求归属

每条需求只归属一个里程碑；检查表按同一 ID 验收，不把下游依赖算成重复归属。

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M0：统一 Contract 与资源语义 | FILEACCESS-R-001—R-004 | 实施中；schema、严格解析与观察状态候选已落地，完整生命周期未验收 |
| M1：可信文件身份与路径归属 | FILEACCESS-R-005—R-009 | 实施中；持久归属和真实目录对象内核子集通过，实际 AD/Winbind 与恢复组合待验收 |
| M2：Samba 目录与基础权限 | FILEACCESS-R-010—R-014、FILEACCESS-R-024 | 实施中；个人 Home/用途内核子集通过，SMB 共用入口已接源码；真实协议与共享目录未完成 |
| M3：通用准备任务与运行投影 | FILEACCESS-R-015—R-020 | 实施中；v5 冻结/投影、三目录准备和实际 UID/mount/IPC 内核子集通过；真实 Compose 组合待验收 |
| M4：事件撤权与备份恢复 | FILEACCESS-R-021—R-023、FILEACCESS-R-025、FILEACCESS-R-027—R-028 | 未开始 |
| M5：能力边界与 Gopeed 消费 | FILEACCESS-R-026、FILEACCESS-R-029—R-030 | 实施中；Gopeed Hook 已改文件声明，正数不支持明确拒绝；宿主准入、公共用途和完整 Consumer 未通过 |
| M6：Home 与公共目录用量上限 | FILEACCESS-R-031—R-038 | 实施中；R-031—R-033、R-035—R-037 通过（§39.8、§39.9）；R-034、R-038 在 Btrfs 上的门户部分通过，非 Btrfs 宿主的门户显示未验收 |

### M0：统一 Contract 与资源语义

- [ ] `FILEACCESS-R-001`：定义 `file_access/local_posix` schema、ensure/inspect/revoke 结果，接入既有 Provider 与资源状态；撤销成功包含运行访问撤除。
- [ ] `FILEACCESS-R-002`：校验 Consumer、Resource、服务、主体、用途及访问申请；构造伪造 UID/路径/命令等反例。
- [ ] `FILEACCESS-R-003`：按用途和数据类型区分独立文件、应用状态与 IPC，拒绝把凭据或数据库声明成共享用户文件。
- [ ] `FILEACCESS-R-004`：用隔离挂载证明数据 IO 无新服务/逐次目录查询依赖；准备与授权只走生命周期。

先复用现有资源模型，必要扩展留在中立接口；不先建设可编程文件服务、任意后端插件框架或通用 root 命令执行器。

### M1：可信文件身份与路径归属

- [ ] `FILEACCESS-R-005`：Samba FS Provider 声明只读目录查询并调用实际 Winbind；不让每个消费者各接一套身份查询。
- [ ] `FILEACCESS-R-006`：唯一 anchor → 域/账号 SID → UID/GID/必要组；验证禁用、账号到期（`accountExpires`）、缺失、冲突和目录不可用。
- [ ] `FILEACCESS-R-007`：验证普通 rootful 无 remap 的支持基线；对未支持命名空间明确拒绝；不能只看容器内数值。
- [ ] `FILEACCESS-R-008`：核验已有 Home 归属，覆盖改名、同名新账号、重建域和缺少恢复绑定。
- [ ] `FILEACCESS-R-009`：在实际准备/挂载调用边界验证路径对象，覆盖符号链接、父路径替换及越界目标。

只保存资源/资产归属与必要校验依据，不保存可独立授权的全量人员副本。保持用户名作为当前路径标签与 anchor 作为稳定身份的区别。

### M2：Samba 目录与基础权限

- [ ] `FILEACCESS-R-010`：实现幂等 Home/用途准备，仅创建实际需要的对象；未知旧权限报错，不递归修复。
- [ ] `FILEACCESS-R-011`：在实际写入路径验证私人 owner、0700/0600 和其他用户拒绝。
- [ ] `FILEACCESS-R-012`：覆盖共享模式 × 访客选项四组合，以及共享上限/真实 ACL/RO 挂载的交集。
- [ ] `FILEACCESS-R-013`：通过两名公共写入者测试创建、编辑、覆盖、改名/删除与 mode/chmod/rename 导入。
- [ ] `FILEACCESS-R-014`：实现基础 ACL 准入判定与真实元数据读取；不支持/不可读/未知 Windows ACL 拒绝。
- [ ] `FILEACCESS-R-024`：让 SMB 按需入口和 Contract 使用同一身份/归属逻辑；在 AD、anchor、Winbind 就绪后执行，Home 存在不改变应用准入。

**全员预建 Home 的可选后续策略**：若选择启用，在 Samba FS 就绪后分页枚举 People 中合格普通人员，排除 computer、Service Accounts 和关键系统对象；每人调用同一 `ensure_home`，单人失败保留状态。仍需新增事件与按需兜底，且只准备 Home，不创建未使用用途、Module state/secret/socket 或应用实例。本轮没有把该策略注册成默认配置或新增验收硬条件。

### M3：通用准备任务与运行投影

- [ ] `FILEACCESS-R-015`：接入受信 Provider 结果校验与冻结投影，结果关联当前资源/服务/主体/规范摘要，拒绝自写或过期绑定。
- [ ] `FILEACCESS-R-016`：设置并检查实际服务 UID、主组、必要附加组及准确 source/target/RO；用户引擎不得以 root 运行。
- [ ] `FILEACCESS-R-017`：在无 hostd 的隔离基线中用受限 rootful 容器完成普通目录权限准备，记录实际所需 capabilities；不能借用 privileged 或宿主 namespace 冒充通过。
- [ ] `FILEACCESS-R-018`：实现复用 `compose_run` 的通用一次性准备任务，仅挂平台推导的应用路径，不挂整个 DATA_PATH 给 Samba FS。
- [ ] `FILEACCESS-R-019`：验证两个实际 UID 间 state、只读配置、API socket 的准确权限；覆盖重建 socket 与错误 peer，不复用无关特权授权。
- [ ] `FILEACCESS-R-020`：覆盖准备中断、重试、身份失效和运行配置不符；相关授权校验失败时，不放行依赖该授权的只读或读写入口。

普通目录操作按固定对象和权限规则执行；root/helper 只在准备阶段使用。不得让浏览器或 Consumer 自报任意路径给 root 执行。应用 IPC 和特权动作通道按各自授权核验，不能以一个 world 可访问 socket 统一解决。

### M4：事件撤权与备份恢复

- [ ] `FILEACCESS-R-021`：复用已有配置/目录事件失效入口，准确定位受影响资源，并阻止旧绑定再次启动。
- [ ] `FILEACCESS-R-022`：观察真实运行进程/挂载，证明组撤销与 RO 收紧后旧访问停止，完全撤权后原 RO 消费者也无法继续读取；失败记录与重试不冒充成功。
- [ ] `FILEACCESS-R-023`：验证停用、撤权、取消开通和卸载保留私人/公共成果。
- [ ] `FILEACCESS-R-025`：补齐 Rename/Move 等必要语义，处理事件轮转/缺口/重启/未完成尾行，成功后提交游标；启动/恢复重新查询权威身份，不新增按秒人员扫描。
- [ ] `FILEACCESS-R-027`：验证真实数据覆盖及 owner/ACL/身份映射/绑定/应用状态一并备份，覆盖子卷和外部挂载的明确支持边界。
- [ ] `FILEACCESS-R-028`：在隔离目标恢复，权限和绑定缺失时保持关闭；核验完成后才允许消费者启动。

事件只负责提示变化，不能把外部 payload 中的身份数值直接升级为可信结果。无法确定缺口影响对象时，重验全部可能受影响的已登记绑定。Rename/Move 或等效失效信号要能关联旧绑定、覆盖移出 People 的情形，并兼容现有只接受 Add/Modify/Delete 的订阅者；不得直接增加操作类型后破坏其他消费者。当前 normalizer 的缺口是实施任务，不是已满足的实时撤权保证。

### M5：能力边界与 Gopeed 消费

- [ ] `FILEACCESS-R-026`：明确可选配额能力，实际验证正数需求不支持时拒绝；不自动转换旧目录、启用全局 quota 或把公共写入算成个人受控容量。
- [ ] `FILEACCESS-R-029`：Gopeed Hook、配额目标、受管实例和恢复使用统一绑定；淘汰该未发布消费者对 private grant 的依赖，保持 GPD 54 条原判据，不另加旧布局迁移。
- [ ] `FILEACCESS-R-030`：小型隔离 Consumer 夹具验证同一资源申请、读写和 revoke，不包含 Gopeed 特判或新增常驻产品。
- [ ] `FILEACCESS-R-031`—`R-037`：Home/公共目录子卷、Core 保存上限并经宿主动作写入、门户修改与显示、`vfs_btrfs`、非 btrfs 安装提示、子卷备份恢复。

Gopeed 自身的资源与运行能力按[Gopeed 计划](../../modules/gopeed/dev-docs/plans/gopeed-module.md)实施，不作为通用文件层所有 Consumer 的接入条件。文件层必须准确报告配额能力，不能让有正数硬上限要求的 Consumer 以无限容量通过。

## 3. 测试与执行原则

先完成 schema/可信结果/路径反例等有意义的单元与契约测试，再在新隔离 Linux/Docker/Samba 目录中做运行测试。涉及内核 group、bind、ACL、userns、socket、quota 和 restore 的判据不能由纯文本渲染或 macOS 单元结果替代。

新增测试用例按仓库文档驱动测试流程登记实际存在的代码与 case ID。`FILEACCESS-T-001—T-014` 登记公共 Contract、Core 调用、身份解析和个人目录候选的单元/契约子集；其中 Linux 文件系统测试需在专用环境执行，交叉编译不记为执行通过。伪造子进程或 LDAP 响应不标作 e2e。执行记录必须包含代码/镜像基线、准确环境、日期、退出结果和证据位置。生产业务目录和既有 Docker 服务不作为试验对象。

## 4. 按需求 ID 的验收记录

全部适用 ID 均列在以下记录；“未执行”不是豁免。契约验证与 e2e 分表，以遵守仓库覆盖检查规则。每项通过时补实际脚本/命令和基线；本机单元/契约子集不会自动将整项改为通过。

### 4.1 契约验证

| 需求 ID | 执行入口 | 验证方式 | 环境 | 日期 | 结果 |
| --- | --- | --- | --- | --- | --- |
| FILEACCESS-R-001 | FILEACCESS-T-005；命令见用例目录 | 契约 | macOS/隔离测试二进制 | 2026-11-07 | 子集已执行；ensure/revoke 未完成，整项未验收 |
| FILEACCESS-R-002 | FILEACCESS-T-001、T-002、T-004、T-005 | 契约 | macOS/内存与临时目录 | 2026-11-07 | 子集已执行；完整受信声明接线未验收 |
| FILEACCESS-R-003 | FILEACCESS-T-001、T-005 | 契约 | macOS/严格 spec 与资源夹具 | 2026-11-07 | 子集已执行；应用路径接线未验收 |
| FILEACCESS-R-005 | FILEACCESS-T-007、T-008、T-009、T-012 | 契约 | macOS/LDAP fixture/假 wbinfo 子进程 | 2026-11-07 | 身份子集已执行；生产 Provider 未开放，整项未验收 |
| FILEACCESS-R-015 | FILEACCESS-T-002、T-003、T-004、T-006、T-009—T-014 | 契约 | macOS/严格结果与执行夹具；Linux 目录测试另列 | 2026-11-07 | 分项证据见 §7；实际运行投影未验收 |

### 4.2 e2e 执行记录

| 需求 ID | 脚本/执行入口 | 验证方式 | 环境 | 日期 | 结果 |
| --- | --- | --- | --- | --- | --- |
| FILEACCESS-R-004 | 未实现 | e2e | 隔离 Linux/Docker/Samba | — | 未执行 |
| FILEACCESS-R-006 | 未实现 | e2e | 隔离 AD/Winbind | — | 未执行 |
| FILEACCESS-R-007 | 未实现 | e2e | 隔离 Docker/宿主 ID 映射 | — | 未执行 |
| FILEACCESS-R-008 | 未实现 | e2e | 隔离 AD/用户目录 | — | 未执行 |
| FILEACCESS-R-009 | 未实现 | e2e | 隔离 Linux/路径替换 | — | 未执行 |
| FILEACCESS-R-010 | 未实现 | e2e | 隔离 Samba/用途目录 | — | 未执行 |
| FILEACCESS-R-011 | 未实现 | e2e | 隔离双用户/实际文件 | — | 未执行 |
| FILEACCESS-R-012 | 未实现 | e2e | 隔离四种共享配置 | — | 未执行 |
| FILEACCESS-R-013 | 未实现 | e2e | 隔离公共写入者/ACL | — | 未执行 |
| FILEACCESS-R-014 | 未实现 | e2e | 隔离 POSIX/Windows ACL 反例 | — | 未执行 |
| FILEACCESS-R-016 | 未实现 | e2e | 隔离实际容器/挂载 | — | 未执行 |
| FILEACCESS-R-017 | 未实现 | e2e | 隔离 rootful/no-hostd | — | 未执行 |
| FILEACCESS-R-018 | 未实现 | e2e | 隔离准备任务/窄 bind | — | 未执行 |
| FILEACCESS-R-019 | 未实现 | e2e | 隔离跨 UID/socket 重建 | — | 未执行 |
| FILEACCESS-R-020 | 未实现 | e2e | 隔离故障注入 | — | 未执行 |
| FILEACCESS-R-021 | 未实现 | e2e | 隔离配置/AD 变化 | — | 未执行 |
| FILEACCESS-R-022 | 未实现 | e2e | 隔离运行进程/真实 mount | — | 未执行 |
| FILEACCESS-R-023 | 未实现 | e2e | 隔离撤权/卸载/数据保留 | — | 未执行 |
| FILEACCESS-R-024 | 未实现 | e2e | 隔离 Samba 就绪/SMB/Consumer | — | 未执行 |
| FILEACCESS-R-025 | 未实现 | e2e | 隔离事件轮转/缺口/Rename/Move | — | 未执行 |
| FILEACCESS-R-026 | 未实现 | e2e | 隔离 quota 支持/拒绝 | — | 未执行 |
| FILEACCESS-R-027 | 未实现 | e2e | 隔离备份覆盖 | — | 未执行 |
| FILEACCESS-R-028 | 未实现 | e2e | 隔离恢复/失败关闭 | — | 未执行 |
| FILEACCESS-R-029 | 未实现 | e2e | 隔离实际 Gopeed/Samba | — | 未执行 |
| FILEACCESS-R-030 | 未实现 | e2e | 隔离通用 Consumer 夹具 | — | 未执行 |
| FILEACCESS-R-031 | 已实现 | e2e | Home/公共目录建成子卷：隔离 btrfs 宿主 | nans 一次性 VM（FILEACCESS-T-035，§39.7–§39.8） 2026-11-22 | 通过：Btrfs 上 Home 与公共目录为子卷；ext4 上真实成员建成普通目录 |
| FILEACCESS-R-032 | 已实现 | e2e | 门户修改上限与拒绝反例：隔离 btrfs 宿主 | nans 一次性 VM（FILEACCESS-T-035 §39.7–§39.8；FILEACCESS-T-036 §39.9） 2026-11-23 | 通过：管理员在门户设 Home 与公共目录上限即内核上限；配额关闭与低于用量时页面明确拒绝且上限不变；普通用户无表单，调用管理接口 403 且无变化；非 Btrfs 拒绝由 T-035 覆盖 |
| FILEACCESS-R-033 | 已实现 | e2e | SMB 与 Module 写满：隔离 btrfs 宿主 | nans 一次性 VM（FILEACCESS-T-035，§39.7–§39.8） 2026-11-22 | 通过：SMB 写入与按本人 UID 运行的 Module 式容器写入均返回空间不足，已有文件不变；未逐个运行实际 Module |
| FILEACCESS-R-034 | 已实现 | e2e | 门户用量显示：隔离 btrfs 宿主 | nans 一次性 VM（FILEACCESS-T-036，§39.9） 2026-11-23 | 部分通过：Btrfs 上本人（账户页）与管理员（用户详情页）看到的用量等于内核统计、上限正确；配额关闭时显示“不可用”不显示“不限”。非 Btrfs 宿主的门户显示未执行（Core 报告不支持已在 T-035 通过） |
| FILEACCESS-R-035 | 已实现 | e2e | 非 btrfs 安装提示：隔离非 btrfs 宿主 | nans 一次性 VM（FILEACCESS-T-035，§39.7–§39.8；§39.9） 2026-11-23 | 通过：`anas init` 的工作区创建流程在 Btrfs 与 ext4 上输出对应提示；§39.9 的真实安装中 CLI 二进制在 Btrfs 上输出了同一提示（ext4 上的 CLI 输出未单独运行） |
| FILEACCESS-R-036 | 已实现 | e2e | 跨子卷服务器端复制：隔离 btrfs 宿主 | nans 一次性 VM（FILEACCESS-T-035，§39.7–§39.8） 2026-11-22 | 通过：经内核 SMB 客户端从 Home 复制到公共目录，数据块全部共享（exclusive=0），公共目录用量增加 |
| FILEACCESS-R-037 | 已实现 | e2e | 子卷备份恢复与上限：隔离 btrfs 宿主 | nans 一次性 VM（FILEACCESS-T-035，§39.7–§39.8） 2026-11-22 | 通过：恢复后 Home 经 SMB 读回、Home 与公共目录上限均生效、公共目录内容恢复 |
| FILEACCESS-R-038 | 已实现 | e2e | 用量限制开关：隔离 btrfs 宿主 | nans 一次性 VM（FILEACCESS-T-035 §39.7–§39.8；FILEACCESS-T-036 §39.9） 2026-11-23 | 部分通过：门户“用户”页开启即宿主配额开启；关闭需确认，取消不变，确认后即 `btrfs quota disable`、上限不再执行；再次开启后 Home 与公共目录上限在页面和内核恢复并执行；开关有审计。非 Btrfs 宿主“不显示开关”的门户界面未执行（Core 拒绝开关已在 T-035 通过） |

## 5. 首轮文档交付与门禁（历史记录）

本轮新增架构、要求、计划，更新 Samba 接入规范和 Gopeed 相关设计/双语说明，补充索引与导航。既有 Gopeed 历史方案保留，最新方向以本计划及 Gopeed 计划新增确认记录为准，不再把 hostd 目录准备作为唯一方案或重复等待同一设计确认。

本轮共更新 23 份文档与导航源文件，其中新增本主题架构、要求、计划三份；Gopeed 保留历史记录并在 §22 写入最新确认。未修改运行源码、manifest 或测试目录，未提交/推送。运行验收保持 0/30，Gopeed 保持 0/54；文档通过不代表本主题已实现或完成运行验收。

| 检查 | 结果与边界 |
| --- | --- |
| `docs:requirement-status`、`docs:plan-status` | 通过；新增主题已被索引识别，最终生成没有修改其他主题状态 |
| `docs:check-requirements` | 通过；35 份在检需求文档、1112 项要求；新主题 30 项全部唯一归属，5 项契约记录与 25 项 e2e 记录分表；测试目录仍为 23 个主题、259 个 active 用例 |
| `docs:check-requirement-status`、`docs:check-plan-status` | 通过；分别核对 43 份需求与 43 份计划状态 |
| `docs:check-status` | 通过；168 份文档（inline 31、frontmatter 137） |
| `go run ./cmd/gen-module-docs --check` | 通过；只编辑 Module 源文档，未手改生成镜像 |
| `npm run docs:build` | 通过；全命令 21.35 秒，VitePress 构建 17.76 秒；仅有既有大于 500 kB 的分块提示 |
| `git diff --check`、源文件 UTF-8/空白核对 | 通过；23 份源文件无替换字符、尾随空白或缺失末尾换行 |
| Linux/Docker/Samba/跨 UID/ACL/配额/恢复运行验收 | 未执行；本轮未改实现，不用文档结果增加正式通过数 |

首轮索引生成发现新计划的状态词、编号区间格式不符合仓库解析约定，已改用标准状态词与短尾编号；覆盖检查随后发现契约项不能放入 e2e 表，已按原验证方式分表。没有修改校验器、降低验收要求或补造测试结果。

原始输出位于本机临时目录 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-userdata-access-docs-20261107-gg3tcb0q/`，含早期失败、修正后结果、最终文档构建与源文件摘要；该临时目录不是共享耐久验收档案。静态来源仍是 §1 的 HEAD 加现有工作树，未触及已有业务容器或文件。

## 6. M0/M1 基础候选实施（2026-11-07）

用户要求按下一步计划执行，并明确网络能力归 Gopeed 需求。本轮开始代码实施；§5 保留前一轮仅文档的历史事实，不再代表最新源码状态。

### 6.1 已实施的范围

| 层次 | 本轮候选 | 尚未完成的边界 |
| --- | --- | --- |
| 公共 Contract | `contracts/file_access` 的版本、schema 和双语文档；`internal/fileaccess` 严格解析 spec/request/result，绑定 deployment、Consumer、Resource、Provider、actor、service 与规范摘要 | 生命周期目标已有定义，真实 ensure/revoke 与 runtime-ready 仍未实现 |
| Core 资源入口 | 不生成无关密码；拒绝 UID/source/命令等越权输入；固定 Provider 操作、冻结部署上下文、项目 owner 检查、有界输出和受限观察状态保存 | 仅保存 `identity_resolved` / `prepared` 观察；不发布 UID/挂载，不把观察写成 `ready` |
| Samba 身份解析 | Go CLI `anas-samba-file-access inspect-identity`；显式只读 LDAPS 账号、域内唯一 anchor 与二进制值、People/账号状态/到期、域与账号 SID，实际 Winbind UID/GID/组的往返及前后复核 | CLI 不创建目录，不核验旧 Home/ACL，不返回 Binding；未在真实 AD/Winbind 或用户命名空间运行验收 |
| 镜像输入 | Samba FS 显式声明只读目录变量；Go 多阶段构建与 shared context/镜像输入清单加入公共包及 resolver | 不新增生产 Provider 声明，不构建/启动 Docker 镜像，不改变已有容器权限或挂载 |
| 测试登记 | 本主题 9 个有实际实现的单元/契约用例；反例覆盖输入歧义、上下文伪造、跨工作区执行、错误身份、输出泄露与超限 | 真实 UID/ACL/路径替换/挂载/撤权/恢复的 25 项 e2e 仍未执行 |

`compose_exec` 只开放给本 Contract 的固定 Provider 操作；它复用现有 endpoint 与 owner 边界，主服务不会被当成一次性操作服务从正常启动列表移除。请求仅经 `ANAS_FILE_ACCESS_REQUEST` 环境值传入，不拼进 shell 或 argv；每次调用复制模块环境，避免把请求写回全局环境。调用整体限制 30 秒且只收集最多 64 KiB stdout，失败不回显 Provider stdout/stderr；resolver 另有 30 秒整体与每次外部查询超时。

进程超时不等同 Docker daemon 内程序已退出；正式启用 Provider 前还需核验目标服务唯一、运行中且属于准确受管对象。当前操作只有只读观察，后续任何写入生命周期必须补齐取消后的实际状态核验。`prepared.source` 的规范路径/根范围检查仅是词法边界，不能代替 M1/M2 在实际文件对象上的防链接及检查后使用验证。Provider 自己的 `/proc/self/{uid,gid}_map` 也只证明该观察进程，不能替代 M3 对宿主、准备任务和 Consumer 的实际映射核验。

默认 Home 策略已经收敛为 **统一按需准备**：SMB 和获准 Consumer 调用 Provider 同一身份/归属/幂等逻辑，Consumer 不依赖首次 SMB 登录。启动只建根，全部 AD 用户预创建不是默认或前置条件；当前旧 SMB helper 尚未替换，统一 ensure 属于接下来 M2 的任务。

### 6.2 验证记录

执行环境为 macOS arm64，使用已缓存 Go 1.26.10，子进程设置准确 `GOROOT`、`GOTOOLCHAIN=local`、`GOPROXY=off`、`GOSUMDB=off`；不修改机器全局 Go 配置，不访问网络。工具链根为 `/Users/whl/.asdf/installs/golang/1.24.2/packages/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.10.darwin-arm64`，`PATH` 优先使用其 `bin`。新增子进程夹具使用当前测试二进制/临时可执行文件，不连接 Docker daemon 或现有 Samba 服务。

| 检查 | 实际结果与范围 |
| --- | --- |
| `go test -count=1 ./internal/fileaccess ./modules/samba_fs/fileaccess/... ./modules/samba_fs/hook` | 通过；公共包 0.508s、Samba 解析 3.847s、CLI 0.484s、Hook 7.866s；命令总计 8.56s |
| `go test -count=1 ./internal/runner -run '^TestFileAccess'` | 通过；包测试 1.627s，命令总计 2.75s；额外阻断 Docker/Incus/SSH 命令，使用不存在的 Docker endpoint |
| `go vet ./internal/fileaccess ./internal/runner ./modules/samba_fs/fileaccess/... ./modules/samba_fs/hook` | 通过；1.17s，静态分析不执行运行服务 |
| Samba resolver 的 Linux `amd64` / `arm64`、`CGO_ENABLED=0` 构建 | 两种目标均通过；只交叉编译到仓库外临时目录，未构建或部署 Docker 镜像 |
| 全量 `go test -count=1 ./internal/fileaccess ./internal/runner ./modules/samba_fs/fileaccess/... ./modules/samba_fs/hook` 初轮 | 失败；223.39s。runner 的三个现有生命周期测试在 macOS 命中 `managed temporary storage requires a local Linux filesystem`；本轮 Winbind 输出限额回归也暴露问题，修复后以上相关包已重测通过。全量 runner 不记为通过 |

全量 runner 失败项为 `TestCLIApplyRetriesFailedFrozenMaintenanceCandidateAfterHookFailure`、`TestCLIApplyCannotReaddHistoricalPostgresOverRetainedData`、`TestCLIApplyAllowsFirstPostgresWithNoPriorPostgresRecords`。没有修改这些测试或临时存储实现，也没有隐藏首次失败。初始工具链尝试另因 asdf 的 Go 1.24 环境/下载校验失败；改用已缓存 1.26.10 并明确 `GOROOT` 后离线运行，不把环境失败当源码编译失败。

本轮真实反例找到并修复两处问题：模块环境 fallback 返回原 map 时，写请求会污染全局环境，已改为复制；Winbind 输出 writer 匿名嵌入 `bytes.Buffer` 会通过提升的 `ReaderFrom` 绕过 `Write` 限额，已改为具名 buffer。对应的环境隔离与 70 KiB 子进程反例均已通过。

定向复测曾被自动审批拒绝，原因是全量测试输出中的备份恢复/端口告警可能意味着触及既有服务。只读核查确认文件接入测试的 Compose 程序是当前测试二进制、owner probe 为注入函数、文件只在 `t.TempDir`；端口测试使用 `stubHostPorts`。随后限定 `^TestFileAccess` 并增加命令/endpoint 阻断，获准后测试通过；没有重跑受影响的全量生命周期路径，也没有要求放宽用户对既有 Docker 的限制。

用例与可运行命令见[本主题目录](../../test-env/cases/userdata-file-access/README.md)。原始统一检查日志位于本机临时目录 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-fileaccess-m0m1-20261107-7lluzv3z/`；Samba 最初失败、最终通过与交叉编译的工具输出转存于 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-samba-fileaccess-evidence-77p84ccb/`；catalog 评审与生成日志在 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-fileaccess-catalog-rara6_s4/`。这些都不是共享耐久 e2e 档案；正式通过维持 0/30，Gopeed 维持 0/54。

### 6.3 文档与构建输入门禁

| 检查 | 结果与边界 |
| --- | --- |
| `go run ./cmd/check-shared-build` | 修正后通过；Samba FS 的共享源码登记于镜像输入及 Module 修订上下文，Compose 使用准确 `./samba_fs` 构建目录。未手工增加 revision，未执行 Docker build |
| `go run ./cmd/gen-contract-docs` 及 `--check` | 通过；仅本 Contract 的双语 README 生成块和四个站点镜像变化，未手改生成页 |
| `go run ./cmd/gen-module-docs --check` | 通过；模块技术说明保持源文件与生成规则一致 |
| `docs:requirement-status`、`docs:plan-status` 及各自 `--check` | 通过；43 份需求与 43 份计划状态一致，本主题仍为 0/30、实施中 |
| `docs:check-status` | 通过；168 份文档（inline 31、frontmatter 137） |
| `docs:check-requirements` 的需求覆盖阶段 | 通过；35 份文档、1112 项要求，所有需求归属及 e2e 记录一致 |
| 本主题测试目录生成/校验 | 通过；9 个 active 契约用例，覆盖采用范围仅 5 条契约需求；来源、摘要和生成 README 已逐字节核对 |
| 全仓测试目录 `--check` | 阻塞；只报告既有 `TEMP-T-021` 摘要失效，归因于并行的 Nextcloud `task.sh` 新增 upload-fix PHP 调用；不替无关改动更新摘要。因此整个 `docs:check-requirements` 命令不能记通过 |
| `npm run docs:build` | 通过；全命令 27.11s、VitePress 18.25s，仅既有大于 500 kB 分块提示 |
| `gofmt -l`、`git diff --check` 与本主题源文件 UTF-8/空白核对 | 通过；20 个相关 Go 文件格式一致，65 个审阅范围内文本无替换字符、尾随空白或缺失末尾换行 |

首轮共享构建检查先后指出缺少 Module 修订输入与变量 build context 无法匹配，已补输入清单并把当前 Module 的等价构建路径显式化；没有修改检查器或放宽校验。基线比对覆盖的 372 个既有实现文件中，仅本轮预期的 11 个文件变化，无文件丢失；其余新增公共包、resolver、Contract 和用例另记于检查目录的源码摘要清单。未提交或推送。

全仓 catalog 阻塞已单独只读复核：`TEMP-T-021` 的 18 个实现输入不含 `compose_scope.go`；在内存中仅移除 Nextcloud 新 PHP 调用后，其摘要精确恢复原值。该修改晚于本主题 catalog 初次摘要记录，属于并行工作树变化，保留未动。归因证据在 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-temp021-review-cspl1vgn/`；应由该改动的工作流完成相应测试与摘要审阅。本轮没有用其他测试为它签收。

## 7. M1/M2 个人目录准备候选（2026-11-07）

用户要求继续上一轮计划。本轮以相同 HEAD 加当前工作树为基线，保留先前已有的 `HomeClaim`、Home 标签检查及其他并行改动，在这些代码上补持久证据和真实对象操作。§5、§6 是此前各轮历史记录，不因本轮扩展而重写其测试结论。

### 7.1 候选实现与边界

| 位置 | 本轮实现 | 当前边界 |
| --- | --- | --- |
| Samba 身份解析 | 内部 `ResolveAccount` 以严格当前 `sAMAccountName` 找唯一 anchor，再复用相同 AD/Winbind 解析与前后核验 | 只接受受信适配器传入的当前账户名；不认证 SMB 会话，不证明 shell 插值安全 |
| Home 归属 | 在受保护的 Samba 状态目录保存带版本的稳定 anchor、域/账号 SID、UID/GID、Home 标签与 device/inode 证据 | 未知旧 Home、改名后的标签变化、同名新账号、重建域、对象或映射变化均拒绝；不自动认领、迁移或重新登记 |
| 个人目录 | Linux fd 相对操作、禁止链接/跨 mount、检查路径仍指向已打开对象；只准备本人 Home 和实际申请的 Downloads/Documents/Media | 最小 owner/0700 与可核验的 POSIX ACL；未知 Windows ACL、不支持或读不到元数据时拒绝；不递归修复 |
| 中断与重试 | 新对象在受保护位置创建，先持久记录对象依据，再交付属主；只对可证明属于同次准备的 pending 对象续作 | 无法证明的残留保留并报错；没有无限重试、按名字认领或清理业务文件 |
| Provider 服务 | `ensure/inspect` 在准备前后解析身份，再只读核对目录；校验用途、source、inode 和 ACL 摘要后仅输出 `prepared` | shared scope 明确拒绝；无 `ready`，未实现 revoke/事件失效或 Core 运行投影 |
| 内部 Home 适配 | `ensure-home <account>` 调用同一 Home 核心，创建 Home 不代表应用开通 | 不接收 Consumer request，不创建用途目录，不发布公共 Result；生产 SMB helper/模板保持原状 |
| CLI 与构建 | 固定容器根 `/userdata`、状态根 `/var/lib/samba/anas-file-access`，宿主根仅取 Module 环境；限制输入/输出并中断取消时阻塞的真实标准流；显式登记 `internal/securefs` 构建输入 | 无请求可选根路径/UID；不注册生产 Provider，不构建或启动 Docker，不手动增加 revision |

归属记录是文件资产证据，不是第二份可独立授权的人员库；每次仍查询当前权威身份。`inspect` 不创建状态、lock 或数据目录。记录不完整、保存中断或实际目录变化时只拒绝，不通过更新记录来掩盖变化。device/inode 也不是跨重启、文件系统恢复或 Btrfs 变换的永久证明；恢复必须经过独立验证，不能自动接受新值。

用途目录的父目录 Home 由用户可写，因此不能在其中按名字执行 `mkdir` 后无条件 `chown`。候选采用受保护父根内的临时对象、对象凭据及不覆盖发布，后续权限交付作用于已打开且匹配记录的对象；发布前后均校验路径。已存在用途只在已证明 Home 内核验，不新增独立用途人员数据库。

实际权限支持范围是私有目录 `0700` 和最小三基础项 POSIX ACL。由于扩展属性名称列表可能隐藏部分元数据，候选另直接读取当前 Samba 固定配置的 `security.NTACL`、`user.NTACL` 与 `user.SAMBA_PAI`；仅 `ENODATA` 可作为缺失，空值、存在、权限不足和不支持均拒绝。自定义 ACL 名称或隐藏 namespace、整棵文件树的 Windows ACL、新文件 `0600` 与实际 SMB/Consumer 写入行为仍须单独验收，不能由一次目录检查推导成立。

SMB 正式接线的具体未决项：固定 Samba 版本如何无损且安全地把已认证主体传给本地适配器，不能仅凭 `%U` 加引号或 CLI 后置名称校验认定安全。完成该证据及恶意名称测试后，切换 helper 时须同时启用 `root preexec close = yes` 并验证失败确实拒绝连接。本轮不把内部 CLI 完成记成 `FILEACCESS-R-024` 通过。

### 7.2 验证记录

当前验证环境沿用 §6.2 的 macOS arm64 与缓存 Go 1.26.10，强制离线，原始输出集中在本机临时目录 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-fileaccess-home-20261107-a16w005s/`。该目录保存本轮前的 Git 状态、343 个相关既有文件的摘要、命令与结果，不是耐久 e2e 档案。最终执行结果在本节逐项记录；未执行的 Linux/SMB/容器测试不计通过。

| 检查 | 实际结果与范围 |
| --- | --- |
| `go test -count=1 ./internal/fileaccess ./modules/samba_fs/fileaccess/... ./modules/samba_fs/hook` | 通过，命令 7.235s；公共包 1.238s、Samba 2.741s、CLI 0.939s、Hook 6.620s。macOS 未构建或执行 Linux 专用目录测试 |
| `go vet ./internal/fileaccess ./modules/samba_fs/fileaccess/... ./modules/samba_fs/hook` | 通过，0.227s；本轮未改 Core runner，不重复运行其全量生命周期测试 |
| Linux `amd64` / `arm64` 的 `go test -c ./modules/samba_fs/fileaccess` | 冻结源码后两架构均通过，分别 1.068s / 0.935s；只是测试二进制编译，没有执行 Linux 测试 |
| Linux `amd64` / `arm64` 的 CLI `go build` | 冻结源码后两架构均通过，分别 0.498s / 0.471s；`CGO_ENABLED=0`，产物只在仓库外临时目录 |
| `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go vet ./modules/samba_fs/fileaccess/...` | 通过，1.268s，覆盖 Linux 专用实现的静态分析 |
| 源码独立审阅 | 复核身份边界、pending 持久化、目录替换、固定 fd 权限交付、锁与 canonical store、只读无创建、取消和 ACL 可见性；无未处理的新阻塞，不替代内核运行测试 |

本轮审阅找到并修复两个具体边界：只限制输入字节数不能中断没有 EOF 的 stdin，输出无人读取也可能卡住；CLI 现在让上下文取消关闭实际可关闭标准流，并用进入阻塞后的 `io.Pipe` 取消用例验证。另补固定 Samba ACL 属性直接读取，避免把列表中不可见当作不存在；此最后修改仅在 Linux 构建范围，已重新交叉编译及静态检查。

本轮尝试创建新的隔离 Linux user/mount/net namespace 时，内核拒绝写入 `uid_map`；未绕过限制或转到业务环境。Mac Multipass 只读盘点仅有已停止的旧 `primary`，未启动或复制；当前权限下无法确认干净的缓存基础镜像，也未创建 VM。因此不在已有实例或 Docker 服务上补跑真实权限测试。

正式通过维持 **0/30**，Gopeed 维持 **0/54**。测试夹具只证明其明确覆盖的子集；生产文件接入保持未注册状态，Core 启动门禁未放开。

### 7.3 文档、用例与构建门禁

| 检查 | 结果与边界 |
| --- | --- |
| `go run ./cmd/check-shared-build` | 通过，0.193s；新增 `internal/securefs` 已同时登记镜像与 Module 构建输入，没有执行 Docker build |
| Contract 文档生成及最终 `--check` | 通过；生成器仅更新本 Contract 的四个中英文站点镜像，不手改生成页 |
| `go run ./cmd/gen-module-docs --check` | 通过，0.326s；Samba 双语源文档与生成事实一致 |
| 需求／计划状态 `--check` 与 `docs:check-status` | 通过；43 份需求、43 份计划状态一致，168 份文档状态有效 |
| 本主题 catalog 的 diff 审阅、摘要与生成检查 | 通过；14 个 active 契约用例。新增 T010—T014；旧用例仅更新审阅过的 T007/T009 实现摘要，既有需求摘要不变。scope 仍仅 5 条契约需求，不把 Linux 文件系统测试充作 e2e |
| `npm run docs:check-requirements` | 需求覆盖部分通过，35 份文档、1112 项需求；整条命令退出 1，仍仅因既有 `TEMP-T-021` implementation digest 失效。实际旧值/新值与 §6.3 相同，未代替并行 Nextcloud 修改重新签收 |
| `npm run docs:build` | 修正后通过，全命令 19.505s、VitePress 16.65s；仅既有大于 500 kB 的分块提示 |
| `gofmt -l`、`git diff --check`、UTF-8/空白及基线比对 | 通过；40 个审阅文件无编码/空白问题。343 个既有基线文件仅预期的 19 个变化，无丢失；新增 11 个源码/测试文件，编译后 Go 源码摘要未变化 |

首次文档构建发现两处本轮新增的跨目录相对链接，在 Contract 站点镜像中成为死链；已修正双语 README 源链接并重新运行生成器和构建，没有关闭死链检查。初轮失败与修正后日志均保留在 §7.2 的临时目录。

本主题 catalog 的三层 diff、摘要审阅、隔离 topic-root 生成及逐字节比较另存于 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-fileaccess-home-catalog-uqobklly/`。本轮没有修改需求 ID 或验收判据，也没有提交、推送或改动既有 Docker 服务及业务目录。

## 8. SMB 共用准备与运行投影候选（2026-11-08）

用户明确要求继续完成 Home 归属/路径、SMB 与 Consumer 统一 ensure、真实 UID/组/挂载与窄范围应用准备，然后修改 Gopeed Hook。本节落实该顺序；§6—§7 保留此前代码与未执行 Linux 测试的历史状态，不再代表最新实现。

### 8.1 代码交付与边界

| 层次 | 当前候选 | 不能据此宣称的能力 |
| --- | --- | --- |
| Samba Provider/SMB | 正式声明 `file_access/local_posix`，固定 compose_exec ensure/inspect/revoke；模板 helper 传递 `%U/%u/%D` 并启用 `root preexec close`，与 Consumer 共用 PreparedProvider/DirectoryPreparer | 真实认证 SMB 连接、固定镜像特殊名称转义和失败拒绝连接尚未验收；旧 Home 无可信记录不会自动导入 |
| Home/用途目录 | 沿用持久 HomeClaim、pending、fd-bound 路径/权限、无覆盖用途发布，现已在真实隔离 Linux 执行 | 不代表已有业务目录、Windows 精细 ACL 或跨域恢复可自动兼容 |
| 公共声明/冻结 | 新增严格 `runtime.file_access_file`、`anas.file-access-declaration/v1`，与 managed instances/Provider/准确 Resource 对齐，冻结 `anas.deployment/v5`；拒绝旧版本、重复/缺少/越界资源与不适用凭据 | 声明只含用途，不能自行指定 UID/source；旧观察 JSON 不是已可运行的 grant |
| Core 激活 | Provider 就绪且实例停止后 ensure，平台推导应用三目录及对象身份，准备后再次 inspect，写受保护 receipt 和 user/group_add/bind override；加载时重算 override，唤醒前再次 inspect | 尚未执行真实 Docker/Compose 安装；已运行实例的事件撤权、完整恢复仍未完成 |
| 应用准备 | 新增一次性 `/file-access-prepare`，只挂 `/state`、`/config`、`/ipc`；state 归引擎，root-owned config/receipt 精确 named-user RO，IPC 精确 ACL，允许独立重建瞬时 IPC | VM root 测试不代替 Docker 中恰好三 capability 的镜像组合；没有任意 root 命令/路径接口 |
| 运行验证 | `/file-access-guard` 核验实际四类 UID/GID、附加组、identity mapping、能力/nnp、只读根和已挂载对象/RO/ACL 后才 exec；禁止覆盖 proc/sys/dev 与私有挂载，禁用镜像健康检查 | 不只是 Compose 文本校验；但不是实际 Docker/整个应用已通过证明 |
| Gopeed | Hook 不再读写 private registry 或分配 storage_id；生成文件用途和私有 RuntimeFiles，gateway/guard 从受保护 receipt 取得实际 engine/controller UID | 独立宿主 runtime-limits/guard 仍要求旧 private grant/工作区 UID，完整 Gopeed 启动仍阻塞；未伪造记录或取消门禁 |
| Provider revoke | 返回绑定上下文的 `provider_revoked`，不查已删除账号、不删文件 | 仅 Provider 侧确认；完整撤权必须另证明实际进程/挂载已撤除 |

共享 scope 当前明确拒绝，公共 Downloads 与四种共享配置未交付。正数个人硬配额没有真实受控后端时拒绝，示例额度未改为 0，未转换 Downloads 子卷或启用全局 quota。即使额度为 0，Gopeed 也仍需独立宿主准入适配才能完成启动。

源码主要在 `internal/fileaccess/{declaration,runtime,application,launch,revoke}*`、`internal/deployment/file_access.go`、`internal/runner/file_access*.go`、两个新的 `cmd/anas-file-access-*`、Samba Provider/helper/CLI 与 Gopeed Hook/engine guard/gateway。没有新增常驻服务或人员数据库。SMB 使用同一核心，并未把 Consumer 的开通/资源授权套到普通 SMB 登录；Home 存在不代表已开通 Gopeed。

### 8.2 全新隔离 Linux 原生执行

本机 Multipass 1.8.1 仅有已停止的旧 primary；没有启动或修改它。尝试以唯一新名字启动镜像失败，镜像列表为空且该驱动不接受自定义镜像。随后使用下载到仓库外临时目录的 vfkit 0.6.4，官方完整资产 SHA-256 为 `0ed83fc8ca7aa708598835480dba1362406aa7cd1dab3b27464eb76327d9652d`，大小 66431936 bytes。初次 HTTP 响应截断导致 hash 不符时没有执行；按精确 Content-Range 补齐并核对官方摘要后才运行。

Linux 来自 Alpine v3.22 官方 ARM64 netboot kernel/initramfs，实际内核 `6.12.115-0-virt`。每次启动新建纯内存 VM，2 vCPU、768 MiB，无磁盘、NIC、virtiofs/宿主目录或控制 API；只通过 serial log 输出。测试 fixture 位于 RAM `/tmp`、`/fixture`，退出清理命名空间后 `poweroff -f`，vfkit 正常退出。没有向既有 Docker/SSH/Incus 发命令。

最终驱动入口在本机临时证据目录的 `kernel-vm/run-native.py native-final`。它先以 `GOOS=linux GOARCH=arm64 CGO_ENABLED=0` 交叉编译真实测试二进制，再将其加入测试 initramfs。最终 `native-final-console.log` 中三条退出标记全部为 0：

| 执行子集 | 实际证明 |
| --- | --- |
| `TestDirectoryPreparation*`、`TestHomeClaim*`、`TestSMBAdapter*` | 真实 owner/mode/ACL、旧 Home 缺少记录拒绝、改名/身份重用/对象替换拒绝、nofollow、pending 发布/中断重试/取消、无外部数据副作用 |
| `TestApplicationLinux*` | 引擎 20001:20000 可读写自己的 state；controller 1000:1000 只能读 config、不能读 state/改 config；第三身份 30001:30000 被拒；保留任务内容、瞬时 IPC-only 重建、未知目录/链接/取消拒绝 |
| `TestRuntimeNativeMountedObjectAndKernelCredentials` | 真实 mount namespace/chroot/drop IDs 后 RW 可写，正确 RO 验证通过而实际写入为 EROFS；错 inode、额外组、错误 UID、RO 不符、可写根、ACL 改变全部阻止应用 |
| `TestGuardNativeDistinctObserverCannotReleaseOrRevoke` | 实际非 root PID1 engine 与不同 UID controller；controller 可查等待状态但不能 release/revoke，错 peer UID 与第三用户均被拒 |

Linux 执行中发现的是两处夹具问题而非放宽生产规则：guest root 的非递归 bind 遮蔽 proc 挂载，改为递归 bind；Alpine initrd 根默认 0700 导致降权子进程不能执行 `/tests`，仅将该可销毁夹具的根/测试程序设为0755。另将依赖仓库源文件的模板静态测试留在本机执行，不在没有源码的 VM 假装通过。最初失败、修正后和最终完整输出均保留。原生测试没有缩短真实验收矩阵，也不等于实际 AD/Winbind/SMB/Compose、网络限速、配额或备份恢复通过。

### 8.3 本机回归、构建及文档

执行使用已缓存 Go 1.26.10，显式 GOROOT、GOTOOLCHAIN=local、GOPROXY=off、GOSUMDB=off；不改全局 toolchain。Runner 限定 `^Test(FileAccess|RuntimeLimits)`，测试使用临时工作区/假 Compose，并额外将 Docker/Incus/SSH 命令替换为拒绝脚本、endpoint 指向不存在的 socket，不重跑既有全量生命周期场景。

本轮新增 `FILEACCESS-T-015—T-019`，保留既有 T001—T014 和 5 条契约 scope；真实内核用例只作为明确子集，不把剩余 25 条端到端要求视为已完成。新写 CLI revoke 回归曾误用不存在的 fixture helper 导致编译失败，已改为现有 requestFixture 并重新运行；失败日志不删除。最终命令、结果、摘要及门禁状态补记在本节后续表格。

所有原始日志、原生驱动与资产 SHA 位于本机临时目录 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-fileaccess-runtime-20261108-fviwjep3/`；`kernel-vm/native-final-artifacts.json` 保存实际 kernel/runner/test binaries/initramfs 摘要；`samba-pinned-source/manifest.json` 保存 Samba 4.23.6 源码核查 URL/摘要。临时本机日志不是共享耐久档案。前轮 TEMP-T-021 的无关 Nextcloud catalog 阻塞应由该工作流核对，不在本主题强行更新摘要。

## 9. 当前文件绑定的宿主执行与 API socket（2026-11-08）

用户明确要求不考虑以前实现或旧版兼容，直接按需求编写代码。本轮移除这条执行路径对旧 private grant、工作区引擎 UID 和 v4 授权的依赖，不增加双轨适配、旧配置别名或迁移。§8 的宿主旧授权阻塞是此前时间点，本节取代其当前状态；其他主题的独立私有区能力不在本轮删除范围。

### 9.1 实现

- `internal/hostaction/runtime_limits_linux.go`、`runtime_file_access_linux.go` 和 `runtime_guard_linux.go` 直接校验当前 v5 冻结 Resource、Provider/actor/service、root-owned runtime receipt、实际源目录、Docker 用户/组/入口/只读配置及准确挂载。controller UID 与 engine UID 分离，guard peer 验证使用实际 engine UID。
- `internal/fileaccess.OpenPreparedSource` 从准确批准根以 fd/openat2 检查个人目录对象及权限；`VerifyProcess` 用 pidfd 固定 Docker 返回的真实 PID，经目标 proc/root 复核真实身份、附加组、userns、能力/nnp、根与挂载。它与启动前 `VerifySelf` 共享事实核验，不依据 Compose 文本放行。
- 资源限制只接受当前 file_access 声明，无旧 private grant 分支。root 配置字段改为 `runtime_file_access_root`，只允许本 workspace 的 userdata；旧字段拒绝。当前 profile 只读绑定 workspace/userdata，没有用户数据写权限。准备应用元数据仍由既有窄范围一次性 root 容器负责。
- API socket 的创建、重建和 chmod 使用精确 inotify 事件处理。O_PATH 固定 socket inode 后才更新命名控制面 ACL，并复核名称；正确 ACL 不重复写入。错误对象、丢失 watch 或溢出取消现有 guard/负载。没有轮询全用户、额外 daemon、group/world 放宽或新的依赖。
- 当前个人 Provider 没有硬配额能力，正数请求明确返回不支持。显式零核验实际目录与后端，不改额度、owner 或子卷，也不写旧 registry；该额度动作报告 Changed=false。共享池、veth/过滤规则及空间/guard 的独立证明要求没有删除。

### 9.2 实际执行证据

使用缓存 Go 1.26.10，GOTOOLCHAIN=local、GOPROXY=off、GOSUMDB=off。本机受影响包与定向 Runner 测试通过；Linux ARM64 vet 通过。独立原生驱动只复用前轮已校验的 kernel/vfkit 资产，重新编译本轮测试，运行新建 2 vCPU/768 MiB 纯内存 VM，无磁盘、网卡或宿主共享。

`kernel-vm/current-r2-console.log` 的 FILEACCESS、SAMBA、GUARD、HOSTACTION 四项退出值均为 0，vfkit 正常退出。真实内核验证包含：

| 子集 | 可观察结果与范围 |
| --- | --- |
| 应用和宿主 PID 观察 | 同一实际 chroot/mount/降权进程在 VerifySelf 与 VerifyProcess 两侧接受正确 RW/RO；额外组、错 UID/inode、ACL 或 RO/根变化均拒绝，正确 RO 实际写入返回 EROFS |
| 当前宿主授权 | controller 1000、engine 20001 分离；root receipt、实际源对象和额度/空间回读通过。错主体/Provider/部署、缺少 root 注册、receipt 链接、目录替换和宽权限拒绝 |
| 容器对象反例 | 独立固定 Docker 元数据的额外/缺少组、旧入口、额外/缺少/错误 bind、config 可写、缺少 nnp、启用 healthcheck 或错误 generation 均拒绝；这里未连接真实 Docker |
| API socket 两次重建 | 真实 engine/controller/第三 UID 子进程；每次 listener 显式 chmod 0600 后控制面可连接并读取本代文本，第三用户拒绝；socket 替换为 symlink 后观察器失败，链接目标保持原权限与内容 |
| 已有个人准备和 guard 子集 | HomeClaim、目录准备/中断/ACL、实际三 UID state/config、guard controller 只查状态且不可 release/revoke 继续通过 |

原始证据、基线源码摘要和独立 VM 驱动在本机临时目录 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-fileaccess-current-20261108-_j2lx4wl/`。该临时路径不是耐久共享存储。新增 T020—T021，T016 增加父进程实际核验；catalog 仍仅采用明确契约子集，不标作完整端到端通过。最终复核/文档门禁结果另记于本节后续记录。

本轮未执行真实 Gopeed 完整镜像、AD/Winbind/SMB 登录或新宿主 tc/IFB 网络验收；这些不能从上述内核和 Docker 元数据夹具推导。共享目录、事件撤权、备份恢复与正数硬配额仍有独立未完成项，正式验收保持 0/30，Gopeed 0/54。没有部署、修改既有 Docker/业务目录或提交推送。

### 9.3 最终回归与生成门禁

完整真实 manifest 检查发现前轮 Gopeed Contract 声明缺少 selected_by/default，导致 Module 不能加载。本轮新增固定 local_posix 的 file_access_interface 参数、八语言展示及 immutable 变更语义，并补真实 Gopeed/Samba manifest 解析、Provider 选择和非法接口拒绝回归；不是只测试手写声明夹具。该平台接口选择不改变下载策略 JSON 的业务字段。Module/配置参考和 builtin inventory golden 经正式生成器同步。

| 检查 | 最终结果 |
| --- | --- |
| 受影响包、全部 Gopeed 包、Samba Provider/Hook、窄准备命令 | go test -count=1 通过 |
| 当前文件/宿主/配置与 Gopeed 竞态回归 | go test -race -count=1 通过；macOS 跳过的 Linux-only 测试由下一项单独执行 |
| 定向 Runner、真实 manifest/Provider 与 inventory | 通过 |
| 最终独立 Linux VM current-final | FILEACCESS、SAMBA、GUARD、HOSTACTION 四项退出均为 0；vfkit 正常关机，无现存 VM/宿主磁盘或网络变更 |
| 静态检查 | macOS 与 Linux ARM64 go vet 通过；共享镜像源码依赖门禁通过，不等于 Docker 镜像已构建 |
| Linux ARM64 与 AMD64 | anasd、anas-hostd、Gopeed controller、engine guard 共八个二进制交叉构建通过 |
| 本主题用例 | 三层 diff 与本轮测试补丁审阅后更新摘要；隔离 topic-root 生成/check 通过，21 个 active 用例；源码/测试没有再改变 |
| Module 与 Contract 生成/check | 通过 |
| 文档状态、需求归属、计划状态 | 全部通过 |
| 站点实际构建 | npm run docs:build 通过，保留标准 chunk-size 提示；修正英文源文档未转义路径占位符后重跑，没有关闭编译或死链检查 |
| 空白检查 | git diff --check 通过 |
| 全仓用例门禁 | 未通过：MAILMOD-T-083 与 TEMP-T-021 的既有实现摘要不一致。本轮未修改这些用例或其实现；涉及本轮基线可比的 Runner 文件逐一确认未变，不擅自更新无关摘要 |

结果日志为 final-current-tests、final-race、final-inventory、final-current-vet、final-linux-vet、cross-builds.json、native-final、module-last-check、contract-last-check、docs-build-complete 和 all-catalog-check。最初 manifest/文档构建失败与修正后证据均保留。本轮新增代码和声明不再因旧 private 兼容而阻塞；不能据此抹去 §9.2 列明的真实组合验收缺口。

## 10. 真实 Docker/Core 与固定 Gopeed API 子集（2026-11-08）

用户要求继续新链路的实际运行验证。本轮建立新建无网卡/宿主共享的 Linux VM，独占临时 5 GiB ext4 磁盘、独立 Docker 28.5.1/Compose v2.40.3；不连接宿主 Docker、生产域或业务目录。可重复入口为 `test-env/fixtures/file-access-install/run_vm.py`，输入资产按同目录 assets.json 校验，输出目录必须独占新建。驱动只接受本机已准备资产和 Go 缓存，不自动下载软件或新建远程连接。

### 10.1 实际发现与代码修复

`internal/fileaccess/launch_linux.go` 原先验证用户文件挂载、进程身份及 root-owned 配置 ACL，但没有检查 `/run/anas/file-access` 的实际挂载是否只读。真实 Docker 的 config-rw 反例表明：配置仍因 ACL 不可写，但 payload 已启动并在 Downloads 写出了文件，违反“未满足运行约束不得执行”的要求。

现已在 `LaunchVerified` 读取配置/执行应用前核验准确配置 RO mountpoint，拒绝 RW、只挂更大父目录及配置下面的嵌套覆盖；并补 nil/canceled context 检查。没有给应用额外权限或取消既有目录/身份门禁。相同反例复测后，任何负载文件都不产生，正确 RO 对照仍可运行。

### 10.2 执行范围与结果

| 用例/层次 | 实际运行结果 | 不包含的结论 |
| --- | --- | --- |
| FILEACCESS-T-022：三能力准备与真实容器 | Docker 实际 permitted/effective 仅 CHOWN/DAC_OVERRIDE/FOWNER、nnp=true；准备和幂等重试成功；本人 UID/GID/0600 写入成功；错 UID/额外组/inode 和配置 RW/非准确/嵌套挂载均在负载写入前拒绝 | 不是完整 Samba Provider 镜像或真实 AD 身份验收 |
| FILEACCESS-T-023：非 root Core/Compose | controller=1000 走生产 prepareFileAccessModule、固定 Provider exec、三能力 compose run、实际 create/start；Samba DirectoryPreparer 真正创建本人用途；engine=20001 写入；重复准备保留目录绑定及 progress；缺失 runtime projection 后 start 拒绝而 stop/down 可执行 | 人员 identity 明确合成，未执行 LDAPS/Winbind 查询；不含全事件撤权 |
| FILEACCESS-T-024：真实固定 Gopeed | 当前 file/engine guard + 固定 upstream 引擎完成 loopback HTTP；初始/重启后 downloadDir=/downloads、maxRunning=2；同任务 ID/文件保留；新 API socket 可由 UID1000 控制面连接；UID30001 得到 EACCES，错误 token 得到401 | 使用明确 fixture-only root release，不是 hostd 网络/配额准入；不含 OIDC/正式 UI、HTTPS/BT/magnet 或备份恢复 |

最终 VM 的三个安装用例均通过，`ANAS_INSTALL_BOOTSTRAP_EXIT=0`，vfkit 正常退出。Gopeed 两代实际下载文件均为 167936 bytes，uid=20001/gid=20000、mode=0600，SHA-256 `798dbf816ab2cd7526a36dbc67b58274ffff73ec42b2315a65f285cfdf0c23f9`。测试固定前代 socket fd 避免 inode 复用造成含混，再确认第二代 socket 重新创建。下载来源仅是同一引擎容器的 loopback 测试 HTTP server，无外网数据或匿名真实用户。

### 10.3 源码与制品基线

仓库基线为 HEAD `feb3934a65ecfb66c6832bd8de9af2125412568e` 加保留的工作树；本轮开工复制相关源码与摘要，未恢复或覆盖其他主题修改。固定 Gopeed commit 为 `a5cd53f94c18ac65add684b1113fa5f0b47cc4da`，只应用仓库 `0001-unix-web-listener.patch`；以 `nosqlite,web` 和版本1.9.3构建 ARM64引擎，binary SHA-256 `be4e4dde4eb2c0e311ae60b2a5aeb2994a5f8c80d7750b77950a595d36fdce6a`。dist/index.html 是明确测试占位页，**没有构建或验收正式 Flutter UI**。

首次 Go module 下载因 roaring@v1.9.4 的大体积 zip 截断而失败，重试超时；随后按精确 Range 补齐同版本 zip，经 Go 模块校验成功后构建。没有替换依赖版本或跳过校验；最终原生构建使用原固定源码及仓库补丁。

Samba DC 的 `4.23.6-r7` ARM64 镜像层成功取得并核对 registry digest，提供 VM 的 Linux 用户空间，真实容器版本探测为 4.23.6；对应 Samba FS 标签请求返回404。完整测试域部署工具调用被拦截，未执行域/用户准备，因此没有真实 AD/Winbind/SMB 会话通过结论。本轮临时添加的域部署草稿已删除，没有留作绕过入口。后续验证仅做上述已界定的 Docker/Core/API 子集。

初次 VM 的 initramfs handoff、virtio_blk 模块和 guest 关机工具问题只影响可销毁夹具，分别修正后正常运行；所有初次失败和后续结果保留。最终驱动要求 PID1、专用内核标记和固定新磁盘范围；guest 不接收任意宿主路径。初版手工探针的自建 VM 均结束，最终驱动自行删除本次磁盘/initramfs。没有启动或修改已有 Multipass/Docker/远程服务。

证据目录为 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-fileaccess-install-20261108-wkonbke7/`。最终 `gopeed-installed-final/evidence.json` 保存 kernel/资产、prepare/file guard/engine guard/测试二进制及完整 console 摘要；最终 console SHA-256 `ecbace44d81801f05b050f60ef0b3665e7e510bd243c5808ceff871d9fb0cfde`。该本机临时目录不是共享耐久档案。

### 10.4 本机回归与文档门禁

新增 T022—T024，继续保持原有需求范围，不把运行子集升级为全部 e2e 完成。代码/测试 diff 审阅、摘要生成、普通和 Linux 编译/静态检查、文档生成和站点构建的最终结果补记于本节；全仓其他主题摘要差异保持原责任归属。

## 11. 真实目录身份与 SMB 共用准备验证（2026-11-08）

用户要求继续当前实现，不考虑旧 private 或旧版本兼容。本轮沿 §10 的固定离线 Docker 夹具新增可选 `--samba-identity`，没有更改既有业务域、容器、网络或文件。新 VM 无网卡、无宿主共享；仅在其内部创建独立 Docker internal 网络、全新 FILEACCESS.TEST 域和成员。正式身份 schema 使用仓库脚本，读取身份的是非管理员 svc_reader；临时 CA/证书启用真实 TLS 验证，测试密码仅属于这个可销毁域。

### 11.1 实际发现和代码修复

| 观察 | 修改与保留的拒绝边界 |
| --- | --- |
| 域根查询得到一名正确 anchor 用户，同时带三个命名上下文 referral；原代码将整次查询拒绝 | LDAP 查询加入 critical domain-scope control，只查已配置的域命名上下文。仍不跟随 referral，不将唯一性搜索缩窄到 People；控制不支持、异常 referral、重复主体和错误均拒绝 |
| 实际 Winbind user-groups 除 AD 组外还返回本人 SID 对应的 GID，自映射不在 tokenGroups 中 | 本人精确 SID 自映射仍必须完成数值往返核验，但不作为附加组交给应用；其余组必须由 AD 主组/tokenGroups 与 Winbind 双向映射共同确认。未知内置组、过期成员、root/重复 GID、映射错配仍拒绝 |
| 初始测试夹具将 userdata 根建立为0700，导致 SMB 通过祖先路径访问失败，虽正确 leaf bind 可访问 | 只把本次夹具的 root-owned userdata 祖先设为0711；个人 Home/Downloads 仍0700。没有改生产文件权限或放宽个人目录 |
| 单引号账号 o'brien 的真实认证成功，但 Samba 将有效名称展开为 o_brien，访问列表因此拒绝 Home | 此项仍失败。没有新增名称模糊匹配、复用 o_brien 目录、修改测试为 expected-deny 或放宽权限；保留失败断言与诊断作为后续阻塞 |

生产变更在 `modules/samba_fs/fileaccess/ldap.go`、`winbind.go`；相应单元反例进入既有 T007/T008。集成夹具与 T025 使用真实协议、命令和文件，不替换 LDAP/Winbind/SMB 输出，也没有按 RID 推导期望 UID。

### 11.2 真实安装观察与尚未通过项

- Consumer-first：Alice 先经公共 Request 调用正式 ensure，解析真实 anchor/SID/Winbind 身份，创建个人 Home/Downloads；不要求先登录 SMB。
- SMB-first：Bob 通过真实登录和生产 root-preexec/helper 创建 Home 并写文件，尚未申请的 Downloads 不存在。之后 Consumer ensure 创建用途目录，Home inode 与已核验原目录相同。
- 实际 file UID 由 wbinfo 输出独立比对；两个普通人员不同 UID，私人目录0700、本地写入0600，SMB 读取同一原生内容。第三身份读取 Alice 文件被拒绝。
- LDAPS 改为证书未包含的 IP 目标时拒绝，不发布身份；停用 Bob 后 ensure 与新 SMB 连接拒绝，文件保留。这不等于已运行 SMB 会话的事件撤权已实现。
- 活跃 Alice 的 Home 被同名同 owner 新 inode 替换后，ensure 不发布绑定，SMB 返回 ACCESS_DENIED；原目录和内容留在隔离保留位置。此反例独立于认证失败，证明准备失败阻止共享连接。
- 空格用户名在 Consumer-first 后可以真实 SMB 登录；单引号用户名仍失败。该断言使用 Error 后继续其他独立测试，不删除失败项、不把失败改为预期成功。

`identity-r6` 的两普通人员完整子集通过；增加特殊名称和实际目录替换检查后的最终 `identity-final` 保留一项单引号失败，整个 T025 和驱动结果为失败。其 console 同时包含 `REAL_IDENTITY_SMB_CORE_CHECKS_VERIFIED` 以明确记录其他已执行检查，但此标记不替代最终通过判定。原有真实 Docker 三能力和 Core/Compose 两项仍通过；本轮未重跑可选 Gopeed 引擎测试，既有 §10 的固定 HTTP/API 结果保持原范围。

这里使用固定 Samba 4.23.6 DC 镜像根文件系统和当前 FS template/helper/CLI，不是已构建完整 FS 发布镜像；仅测试成员服务及身份文件链，未包含 LAN、发现/端口和正式发布安装。完整文件/GPD 矩阵仍分别0/30、0/54。

### 11.3 源码、证据与回归

基线为 HEAD `feb3934a65ecfb66c6832bd8de9af2125412568e` 加本轮开始时复制的工作树相关文件；其他主题改动保留。沿用 §10 已校验的 kernel、vfkit、Samba、Docker/Compose 资产，本轮驱动重新编译当前 CLI/测试二进制，并保存源码输入摘要。每次均为新 VM/新磁盘/新域，超时和退出只处理本次 PID；全部失败和修正后日志保留。

原始证据位于本机临时目录 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-fileaccess-samba-20261108-qlvk7ei9/`；`identity-final/evidence.json` 保存实际二进制、输入源码、资产和结果，console SHA-256 为 `6e02225de70323d9b60ad1d6e86e37841b2c57a01884366eecfcab02bfe529e5`。这是本机临时证据，不是共享耐久档案。最终结果如下；本机跳过的安装测试不计为运行通过：

| 检查 | 结果及边界 |
| --- | --- |
| Samba resolver/CLI/Hook 与公共 fileaccess 包 | go test -count=1 通过 |
| Samba resolver/CLI 竞态回归 | go test -race -count=1 通过 |
| 普通平台与 Linux ARM64 静态检查 | go vet 通过 |
| Linux AMD64/ARM64 CLI 构建 | 两种架构均通过，未构建完整发布镜像 |
| 真实 Docker 三能力与非 root Core/Compose | 本轮每次隔离执行继续通过 |
| 最终真实 Samba 安装 T025 | **失败**：单引号账号名称展开；普通/空格账号、实际文件、禁用/TLS/跨用户及 Home 替换拒绝均已执行并成功，未把其组合成全部通过 |
| 本主题 catalog | diff 审阅后重生成/检查通过，25个 active 用例；新增 T025 保留上述失败断言，其余需求摘要不变 |
| 需求覆盖/状态、计划状态、文档状态 | 通过，35份需求文档1112项归属，43份需求/计划状态及168份文档状态一致 |
| Module/Contract 生成与检查 | 通过，修改双语源文档后使用生成器更新 Contract 镜像页 |
| 站点构建 | npm run docs:build 通过，VitePress 16.48秒，仅保留既有大分块提示 |
| git diff --check | 通过 |
| 全仓 catalog | 仍失败于既有 MAILMOD-T-083、TEMP-T-021 的实现摘要差异，未修改或代签其他主题的测试摘要 |

所有检查日志、`regression-results.json`、`final-gates.json`、逐文件基线比对及本主题摘要更新记录均在上述证据目录。基线文件没有删除；最终没有残留本次 vfkit 进程或独占临时磁盘/initramfs。

## 12. 名称展开排查与真实 Provider 驱动 Gopeed（2026-11-08）

用户要求继续。先在新的离线 VM 实测现有 Samba 名称模板能否无损表达身份，没有修改既有服务；随后完成同一真实 AD/成员结果驱动 Gopeed 的运行子集。没有引入旧布局兼容或新常驻服务。

### 12.1 名称实验的结论与未采纳改动

三次独立实验分别为 `identity-unix-substitution`、`identity-unix-path` 和 `identity-raw-name`：

1. `valid users = "%u"` 中 `%u` 在访问列表阶段未展开，连普通 Bob 也被拒绝，不能作为替代。
2. 路径改成 `/userdata/Home/%u` 后，实际得到 `/userdata/Home/FACCESS+bob`；单引号得到 `/userdata/Home/FACCESS+o_brien`，既增加域前缀又仍损失字符。
3. 移除该访问列表不足以解决问题，不能把两个被改写的名称当成唯一身份，也不能把 `o_brien` 目录当成 `o'brien` 的资产。

这些模板和临时探针全部恢复至本轮开工时的准确文件内容。当前生产模板仍保持原准入和失败关闭，没有留下去掉 valid users、错误 `%u` 路径或名称模糊匹配。现有配置变量不能完成无损特殊名称传递，下一实施方向应是使用认证会话的原始身份，而非继续试图把 shell 字符串替换当授权；本轮没有交付或宣称已交付新的 Samba 原生适配器。

仅为评估构建边界，在仓库外临时目录检查了与当前 Samba 精确版本一致的开发包，没有安装或执行、没有新增产品依赖；其公开头文件不包含完整 VFS 内部接口。该检查不是原生适配器已完成的证据。

### 12.2 同一真实身份到实际下载的运行结果

新增 T026，复用 T024 的实际引擎/准备/两代运行流程，但真实身份分支不再创建下载源或手工 chown，也不构造合成 UID、SID、组或 ACL 摘要。新域仍在运行时，以 `gopeed` Consumer 上下文再次调用生产 Provider ensure，将完整 Request/Result 写入准确 root-owned 0600 测试交接文件；严格解析后原样用于 ApplicationPlan 和引擎运行身份。

| 检查 | 实际观察 |
| --- | --- |
| 普通账号 Alice | 实际 Winbind UID11103/GID10513，按 Provider 必要组运行；完成167936字节 HTTP，mode0600 |
| 单引号账号 o'brien | 实际 Winbind UID11106/GID10513，直接使用字面名称的已核验 Home/Downloads；没有改成下划线路径，完成同样的实际 HTTP 下载 |
| 两个账号各两代运行 | 同一任务/内容在 stop/start 后保留，API socket 确实重建；UID1000控制面可连接，UID30001与错误 token 被拒绝 |
| 普通账号 SMB 回读 | 经真实 SMB 读取 Gopeed 下载的 `fixture.bin`，与原生 source 文件逐字节一致，无第二份用户文件区 |
| 私人文件内容 | 两账号两代均为167936字节；SHA-256 `798dbf816ab2cd7526a36dbc67b58274ffff73ec42b2315a65f285cfdf0c23f9` |

这些 UID/GID 是这次新域的观察值，不是产品算法或后续部署固定值。生产 file guard 与窄准备任务检查实际身份、组、目录及配置挂载；但完整运行绑定的交接和 guard release 仍是明确的测试 root 操作，不等同实际 anasd/Core/hostd 全部授权、OIDC、正式 Flutter UI、网络配额准入或完整备份恢复。

### 12.3 结果分类与证据

`run_vm.py` 现在将请求用例结果写入 `evidence.json.checks`，以完整测试名匹配；子测试 PASS 不可被拿来匹配失败父测试。`vm_exit=0` 只表示 VM 正常关闭，不表示运行验收成功。

最终 `real-provider-gopeed-final/evidence.json`：preparation、core_compose、gopeed_fixed_identity、gopeed_real_alice、gopeed_real_apostrophe 均为 true；samba_identity 为 false，整体 passed=false。两项 real-gopeed 子测试通过，T025 的单引号 SMB 失败仍保留；没有把错误改成 expected-deny 或从验收删除。

证据目录为 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-fileaccess-names-20261108-5ze489ax/`。固定 upstream 引擎沿用 §10 的 commit/补丁及二进制 SHA；当前 helper/guard/test 与输入源均由驱动重新编译和记录。最终 console SHA-256 `071338a3d34751c78374c4ba3b4ce7a4c52136b3a09a53a1b10e23c78cc51537`，没有使用正式 Flutter UI。该本机临时目录不是共享耐久档案；完整文件/GPD矩阵仍分别0/30、0/54。

### 12.4 回归与文档

新用例、共享运行夹具和结果分类的源码/测试差异在本轮基线之上审阅，生成摘要仅涉及本主题，其他主题既有失效摘要不改写。最终结果：

| 检查 | 结果 |
| --- | --- |
| 公共 fileaccess、Samba Provider/CLI/Hook、全部 Gopeed 包 | go test -count=1 通过 |
| 公共 fileaccess 与 Samba Provider/CLI 竞态检查 | go test -race -count=1 通过；Linux安装测试另由真实VM执行，不把本机skip计作通过 |
| Linux ARM64 静态检查与实际执行 | vet通过；最终VM分别记录下载子集成功与T025失败 |
| Linux AMD64 测试包编译 | fileaccess和Samba两个测试二进制通过；未在AMD64运行安装测试 |
| 共享构建依赖、Module/Contract文档生成检查 | 通过，未构建正式发布镜像 |
| 本主题catalog | 审阅后更新T022—T025受影响摘要并新增T026，隔离topic-root生成/check通过，26个active用例；不是26项运行验收全通过 |
| 需求覆盖/需求状态/计划状态/文档状态 | 通过；没有修改既有需求ID和验收范围 |
| 站点构建和空白检查 | npm run docs:build与git diff --check通过，仅既有大分块提示 |
| 全仓catalog | 仍因既有MAILMOD-T-083和TEMP-T-021实现摘要失效而失败，未代改无关主题摘要 |

初次catalog检查发现三个共用脚本缺少T026溯源注释，补齐后重新审阅/生成通过。最终VM之后这三个脚本仅补充TEST_CASES注释，未改执行逻辑；执行二进制与核心测试代码保持最终通过子集的版本。日志、审阅差异和结果JSON存于本节证据目录。实验Samba模板与开工基线逐字节一致；没有残留本次VM进程或独占磁盘/initramfs。

## 13. 原生认证会话 Home 接入（2026-11-08）

用户要求继续实现已确认的原始会话身份方向。本轮新增 `anas_home` VFS连接扩展，读取Samba已认证会话的原始账号/域、账号SID与实际Unix UID/GID，不再通过%U/%u/%D传递身份。它固定执行现有Go CLI的ensure-smb-session，复用身份复核、HomeClaim与实际目录准备。没有新增服务、用户数据库、目录副本、权限轮询或旧版本兼容层。

### 13.1 实现边界

- Native：`modules/samba_fs/samba_fs/native/vfs_anas_home.c`。固定Home根、guest/force-user/admin提权禁用；拿到真实认证token后才请求准备。固定root-owned可执行fd、无shell、长度前缀输入≤2048字节/回复≤1024字节、35秒截止和子进程清理。
- Go：`smb_session.go`与CLI。域、准确SID/UID/GID在目录准备前以及身份二次查询后都要匹配；返回内部Home对象，不发布Consumer Resource。原生侧再以openat2核对本人字面路径、owner/mode/device/inode，拒绝链接或跨挂载后设置连接路径。
- 移除`SMBAccount`旧字符串适配、ensure-home/ensure-smb-home CLI、samba_create_user_dir.sh与初始化调用；Home配置不再有名称展开、valid-users名称替换或root-preexec回退。失败不能退到父Home目录或认领相似名字。
- 固定Ubuntu运行包`2:4.23.6+dfsg-1ubuntu2.2`与官方4.23.6源码摘要；构建时生成真实头文件并只编译本扩展对象，没有手写私有结构体偏移。模块加载校验完整运行版本字符串与VFS接口。Samba升级必须重建与验收扩展。
- Docker增加build-only阶段，最终只复制 `.so`，不带编译器或源树。Samba FS revision从7升至8，Compose引用4.23.6-r8。此次实际编译及装载运行在隔离VM，尚未执行完整Dockerfile发布构建/推送，不宣称镜像已上线。

### 13.2 真实结果与反例

| 范围 | 最终观察 |
| --- | --- |
| Native编译/加载 | 真实Linux ARM64、固定Samba头文件编译成功，并由实际成员smbd装载；不以静态C检查替代运行 |
| SMB-first/Consumer-first | 普通人员两种开通顺序复用Home inode，未申请用途不预建，原生Home与Consumer调用同一准备核心 |
| 特殊名称 | jane doe、o'brien、o_brien、sam%U全部通过；两个相似名字账号同时存在，逐字节内容分别匹配本人原名，没有名称替换或模糊归属 |
| Gopeed组合 | 普通和单引号人员的实际AD/Winbind Provider绑定原样驱动Gopeed；各两代HTTP下载均167936字节、本人UID/GID、0600，任务与文件保留、API socket重建，第三UID与错误token拒绝 |
| SMB读回Gopeed | 普通和单引号账号都通过真实SMB读回各自Gopeed下载文件，与本地原文件内容相同，没有复制存储区 |
| 权限失败 | 错TLS主机名、跨用户读取、账号停用、同名同owner新inode替代Home继续拒绝；SMB无法完成tree connect且不产生unauthorized文件，原文件保留 |
| 协议单元反例 | SID/UID/GID/域错配、有损名字、截断/尾数据/超长、路径逃逸、无效UTF8与准备中身份变化均拒绝；错误token在进入目录层前失败 |

百分号初次失败经实际服务日志定位为smbclient认证文件parser把sam%U截断成sam，根本没有认证目标人员。修正的是测试客户端，改用Samba库Credentials.set_username明确传完整原名；没有修改目标账号、删除断言或改成expected-deny。模块侧未使用任何名称替换。

原生VFS连接返回失败由Samba映射为NT_STATUS_UNSUCCESSFUL，旧preexec路径是ACCESS_DENIED。测试现在允许这两种明确tree-connect失败，并新增“替代目录没有写入unauthorized”的事实断言；这不是把失败当成功或减弱拒绝标准。

### 13.3 基线、构建和证据

保留HEAD `feb3934a65ecfb66c6832bd8de9af2125412568e` 加开工工作树及逐文件摘要。源码tar从Ubuntu固定source descriptor取得，SHA-256 `5bdfd84a100c16b28e81afa3226cbc4df6c33687ddbb606999a60b7aa4e0703f`。工具/开发包只解包到一次性离线VM，未安装到Mac或现有服务器；清单、下载地址和包摘要在本轮证据目录。首次构建的xz/Waf环境/DFSG Heimdal依赖/模块入口签名问题均已修复且失败日志保留；最终使用MIT开发头文件生成适配所需Samba头文件。

最终 `native-combined-final/evidence.json` 的所有请求checks为true，passed=true；VM正常关闭，ANAS_INSTALL_BOOTSTRAP_EXIT=0。Native模块SHA-256 `a441188ef2ee380eb040de089963f55215f90d45350f48d18b1caac3b6f8de37`，最终console SHA-256 `4921d8b3c3eb246f5703c84b7ecf6f5049a5c7dfaa79e4b6af218766eb1adbb0`。原生模块的原始编译输入和Go二进制由本轮驱动重新构建并记录，固定Gopeed API二进制沿用§10的已核验commit/补丁，仍不含正式Flutter UI。

证据目录：`/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-fileaccess-native-20261108-ddxo16ks`。这是一份本机临时档案，不是共享耐久存储。此组合通过不覆盖AMD64 native运行、完整发布镜像、完整Core/hostd授权、OIDC/UI、网络/硬配额、全部共享策略、事件撤权和恢复；正式矩阵仍0/30、0/54。

### 13.4 最终回归

新增T027并更新T013—T015、T025—T026的当前入口与事实范围；保留所有原有需求ID，原有名称失败的历史基线留在§11—§12。当前catalog仍是既有R001/R002/R003/R005/R015契约子集；共同Home的真实观察记录在本节，不将R024完整e2e或全部矩阵自动标成完成。生产C源码不作为catalog测试文件扫描，源码/模块摘要由实际构建evidence单独固定。

| 检查 | 最终结果 |
| --- | --- |
| 全部Gopeed包、Samba Provider/CLI/Hook、公共fileaccess | go test -count=1通过 |
| Samba Provider/CLI与公共fileaccess竞态检查 | go test -race通过；普通环境skip的安装用例由最终VM实际执行 |
| Linux ARM64 Go静态检查、共享构建输入 | 通过；共享输入检查不等于完整Dockerfile build |
| Runner文件链/资源限制/真实manifest与inventory回归 | 通过，r8元数据同步 |
| Native编译与真实组合 | 当前C/build.sh/模板与最终运行证据的输入SHA一致，ARM64实际编译加载；所有请求checks=true，passed=true |
| Linux AMD64 CLI | 静态交叉构建通过；没有把Go CLI编译当成AMD64 native模块验证 |
| Module/Contract生成与check | 通过，r8版本与双语源页已通过生成器同步 |
| 本主题catalog | 审阅后更新摘要，隔离topic-root生成/check通过，27个active用例；非27项完整需求通过 |
| 需求覆盖/需求状态/计划状态/文档状态 | 通过，未变更已确认的要求或降低拒绝标准 |
| 站点与空白 | npm run docs:build、git diff --check通过，仅保留既有大分块提示 |
| 全仓catalog | 仍被既有MAILMOD-T-083、TEMP-T-021摘要差异阻塞；未代改无关主题 |

原始失败、编译日志、包清单、`regression-results.json`、`final-gates.json`和审阅后的测试摘要更新均在本节证据目录。初次catalog登记校验发现原生C不在测试标记扫描后缀内，以及超出既有契约scope的e2e标记，随后按真实测试范围登记而没有更改框架或伪报e2e完成；生产C的执行版本仍单独校验。最终VM之后只调整目录记录与文档，实际执行的Native C/build.sh/模板源码保持匹配。

已删除的仅是本轮明确替换的旧SMB字符串适配与shell helper，其他基线文件保留。最终无本轮vfkit进程、独占磁盘/initramfs残留；已有Docker、目录账号、业务文件均未操作，无提交或推送。

## 14. r8完整镜像与双架构入口验证（2026-11-08）

本轮按用户“继续”执行此前下一动作，不引入旧private兼容。使用当前Dockerfile的所有阶段，而非把新CLI/原生扩展挂入旧根文件系统冒充发布镜像。新建无网卡/无宿主共享的Linux ARM64 VM，4GiB内存、12GiB独占稀疏磁盘；BuildKit与只读输入镜像均在VM内，最终镜像只导入其独立Docker，不推送注册表或部署现有服务。

### 14.1 实现与实际修复

- Dockerfile明确安装krb5-user和bind9-host，不把kinit/kdestroy/host作为隐式推荐依赖；ARM64的ports.ubuntu.com源也进入镜像替换。SAMBA_SOURCE_URL可指向离线来源，但固定源码SHA-256检查保留，不允许改URL时跳过校验。
- 初始化原来在DNS与传输地址相同时也要求default route。release-r5的两架构原始入口均复现此错误。现只在确实需要额外/32路由时查询并验证接口；同网段测试不再被无用前提阻塞。独立bash反例验证“不需要路由时不调用ip”和“需要但缺接口时拒绝”，release-r6的ARM64镜像原始入口随后通过。
- 新增release-build-bundle路径：以原始OCI对象、签名APT元数据/包、go.sum和固定Samba源构建两架构；使用镜像内默认tini/entrypoint、初始化、CLI及Native，不覆盖产品二进制。AMD64通过VM内QEMU用户态模拟执行，并非物理AMD64内核验收。
- 新增T028及只读mirror的路径、manifest-digest、HEAD/Range反例。结构化镜像结果缺失、重复或截断不能当通过，也不会让证据解析异常阻断清理。构建和运行分开记录，任一失败保留总体passed=false。

### 14.2 最终实际结果

| 子集 | 结果 |
| --- | --- |
| ARM64完整Dockerfile | 通过，Go CLI与原生扩展实际构建，最终无gcc或构建源树 |
| ARM64镜像默认入口 | 通过，自动CA载入、配置、入域、DNS登记、Winbind和SMB服务实际运行 |
| ARM64个人文件和安全反例 | 普通/空格/单引号/下划线/字面%U账号、SMB-first/Consumer-first、文件往返、错证书/跨用户/停用/Home对象替换均通过 |
| AMD64完整Dockerfile | 通过，AMD64 Go CLI和原生.so实际编译链接，镜像架构检查及版本/工具smoke通过 |
| AMD64镜像默认入口 | **未通过**：成员加入AD并验证machine trust成功；随后的DNS登记返回失败，入口保持关闭 |
| AMD64Native加载/SMB文件 | 未执行到此阶段，不能把成功编译或smbd --version当作扩展加载通过 |
| 本轮完整Core/hostd/Gopeed准入 | 未执行；此前§13下载子集不替代正式资源授权、UI/OIDC或本轮AMD64安装结果 |
| 通用Docker准备与Core/Compose | release-r5继续通过；release-r6改成每个镜像构建后立即实装，因AMD64失败提前结束，本次尾部通用用例未执行、不计通过 |

release-r6的AMD64尾部日志为“Joined AD fileaccess.test and verified the machine trust”，之后“Registering fs in AD DNS”，最后“AD DNS registration failed; refusing to start with an unverified member address”。现有register_ad_dns.sh没有保留足以定位底层失败的查询/更新诊断，不能据此判定为QEMU问题、Samba回归或DNS脚本缺陷；下轮先补受控诊断并复现，不能关闭DNS检查继续启动。

验证镜像ID（本地测试对象，不是已发布标签）：

| 架构 | 镜像ID | 大小 |
| --- | --- | --- |
| ARM64 | `sha256:6b854e91cadf7208117d9a7c0222a60e7667f76216a17b4696aba6fbf69a8277` | 402138117 bytes |
| AMD64 | `sha256:68bb752d443564a4e7e135ce2530225a650efbd4129894898bf2a18a403da3a7` | 358639072 bytes |

### 14.3 输入与失败记录

工作基线为HEAD feb3934a65ecfb66c6832bd8de9af2125412568e加开工工作树快照。原始证据目录为 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-fileaccess-release-20261108-trxkn7op/`，含逐文件baseline、输入包、执行context/shared副本、image/apt资产记录和全部重试日志。本机临时目录不是共享耐久档案。

BuildKit工具来自校验过的moby/buildkit:v0.25.1 ARM64 OCI清单 `sha256:8f251fda6057e9dffc54f7874b249920f15f1813e9b1406a0cebeca5e4ab1ad9`，只提取指定工具为测试包；不是最初下载不完整的GitHub tar。准确值以buildkit-image-provenance.json为准。Ubuntu与Go原始OCI清单、APT包的来源/版本/SHA在image-assets.json、apt-assets.json；本地Go代理保留go.sum校验。完整Dockerfile、init、Native源码/build.sh与release-r6执行副本逐字节匹配。

早期测试基础设施失败也保留：不完整下载被SHA拒绝；首次binfmt登记错误仅使新建VM失败，随后采用QEMU包自带转义规则；loopback未启、registry HTTP模式冲突和index按摘要读取缺项分别修正。没有把这些测试夹具失败当产品已通过，也没有操作宿主binfmt或现有Docker。

release-r5先证明两镜像均能构建，但原始入口都因无默认路由失败；release-r6已修正该生产问题，ARM64通过，AMD64继续暴露上述DNS登记失败。release-r6 console SHA-256为`198369acf840fa14ffbf13bcbcce5b4e295d5562d847e94f58a271b53d0997c4`，原始evidence.json的passed=false。后加的纯日志容错校验在同一console重放为release_metadata_valid=true，但整体仍false；原始evidence未改写，补充记录为evidence-metadata-replay.json。该后处理未改变实际构建、安装或失败判据。

### 14.4 回归收尾

最终回归及门禁如下；Linux-only安装在普通本机的skip不计通过，正式矩阵仍0/30、Gopeed0/54。

| 检查 | 最终结果 |
| --- | --- |
| Samba Provider/CLI/Hook与公共fileaccess | go test -count=1通过；包含镜像依赖与同网段/跨网段路由反例 |
| Samba Provider/CLI竞态检查 | go test -race -count=1通过 |
| Linux ARM64 Go静态检查、共享构建输入 | 通过；静态检查结果与真实镜像结果分开记录 |
| 离线镜像服务及证据解析 | 4项本地测试通过，覆盖路径逃逸、原始manifest按摘要读取、HEAD/Range、缺失/重复/截断元数据及错误入口 |
| 完整镜像与实际入口 | 两架构构建成功；ARM64入口和文件链通过，AMD64DNS登记失败、原生加载未执行，整体passed=false |
| Module/Contract生成检查 | 通过，双语源页同步，不改生成镜像页作为输入 |
| 本主题catalog | 审阅本轮基线及新增测试后更新T022—T027受影响摘要、增加T028；隔离topic-root生成/check通过，28个active用例，不等于28项运行通过 |
| 需求覆盖、需求/计划状态、文档状态 | 通过，35份文档1112项归属、43份需求/计划状态与168份文档状态一致；未修改需求矩阵 |
| 文档站点 | npm run docs:build通过，仅保留原有大分块提示 |
| 空白检查 | git diff --check通过 |
| 全仓catalog | 仍失败于既有MAILMOD-T-083与TEMP-T-021的实现摘要差异；未修改无关实现或代签摘要 |

最终日志为final-regression-results.json、final-gates.json、mirror-and-evidence-tests.log、final-reviewed-worktree.patch及final-reviewed-digest-changes.json。测试输入与镜像依赖未因失败降低检查；实际AMD64阻塞原样记录。最后的host端容错元数据解析只对既有serial证据做重放，没有重写raw evidence或把AMD64判为成功。

最终确认无本轮vfkit进程、独占disposable.raw或initramfs遗留；生产Docker、域账号和业务文件没有操作，镜像未发布、代码未提交推送。保留本机临时输入资产和日志供后续复现，不能将其称为共享耐久档案。

## 15. AMD64 DNS读回故障与安全诊断（2026-11-08）

本轮继续§14的准确阻塞，不改变已确认范围或恢复旧private/shell入口。沿用已校验的离线镜像、APT、Go和Samba源码资产，在全新无网卡/宿主共享的VM中复现；未访问现有域、宿主Docker或业务文件。

### 15.1 失败定位与实现

原始登记脚本将任何初次RPC查询失败视为“记录不存在”，丢弃stderr，无法判断是注册失败还是读回失败。本轮将Kerberos取票、初次RPC查询、删除、新增、最终RPC查询和DNS读回分开；只记录固定阶段、数值exit和白名单类别。命令的原始输出和独立票据缓存都位于0700临时目录，退出清理；捕获Bash子进程信号提示并禁用core dump。未知查询失败不再触发盲目DNS修改，只有明确的初次记录不存在允许新增，随后仍检查RPC和DNS。

实际 `dns-r1` 观察到 `stage=dns-readback exit=139 category=process_signal`：取票与RPC登记成功，最后的host工具发生段错误。`dns-r2` 用独立无凭据客户端运行host -V及A查询，也出现QEMU目标SIGSEGV，后续诊断因客户端挂起触发测试超时。该失败原样保留，只能证明此AMD64/QEMU组合中的host工具异常，不能推断物理AMD64有同样问题或认定具体上游根因；探索探针已从最终测试删除。

改用镜像已有Samba DNS编解码库和Python标准库，由固定内部脚本 `/usr/local/libexec/anas-samba-dns-readback.py` 向配置的数字IPv4 DC的UDP53端口发送随机事务号A查询。等待最多5秒，检查事务号、应答标志、错误码/截断、问题与回答的准确名称/类型/类、唯一期望IP及完整报文。连接UDP限制来源；没有hosts/NSS回退，也不拿RPC成功代替实际DNS协议。未新增Python包、长期服务、框架或关闭任何验证。

变更：`register_ad_dns.sh`、新DNS读回脚本；现有DNS接线回归改为调用该固定脚本。测试夹具增加明确的 `--release-dns-probe`，只构建原Dockerfile的AMD64 runtime阶段，使用独立dns镜像标签和诊断scope，不能记为正式镜像/Native验收。完整双架构路径仍构建所有阶段、使用原始入口和镜像内产品文件。

### 15.2 独立反例与真实诊断子集

| 验证 | 观察与范围 |
| --- | --- |
| 分阶段故障与隐私 | 固定假工具注入取票/查询/删除/新增/读回失败、真实SIGSEGV、错误地址与秘密输出；阶段准确、无秘密/原始异常/票据路径、临时目录清空 |
| 失败不发生额外写入 | 认证/未知/信号查询错误直接拒绝；同时含拒绝访问和记录不存在时按拒绝访问处理。明确记录不存在才按query→add→query→readback执行 |
| 真实DNS报文编解码 | 以独立struct构造压缩DNS应答，不用生产序列化生成期望。错误ID/名称/类型/类/IP、无/多答案、RCODE、截断/尾数据/超长等全部拒绝 |
| 实际UDP来源与超时 | 第二源端口发送伪造应答被连接socket拒绝；正确权威端口应答被接受，静默服务超时，localhost也不能读hosts替代 |
| AMD64 runtime DNS探针 | `dns-r3`通过实际默认入口、取票/RPC/DNS、机器信任；独立原生Go resolver直接查DC确认A记录，三个Python报文用例在实际AMD64 Samba运行库中执行并通过 |
| 探针附带公共回归 | dns-r3的真实Docker准备和非root Core/Compose两项通过；该结果仍不是Native或完整发布验收 |

`dns-r3/evidence.json` 的preparation/core_compose/dns_probe_amd64均true且passed=true，scope明确为runtime DNS diagnostic。最终完整镜像结果单独记录于下一节，不用DNS-only通过替代。

### 15.3 完整镜像运行结果

完整 `release-final` 的真实结果已收齐：两架构完整构建成功，ARM64原始入口、DNS协议和已有SMB/Consumer检查通过；AMD64在DNS读回修复后已启动成员服务，但Home tree connect失败，因此该轮passed=false。其后独立诊断显示用户态模拟中的描述符执行失败，见§16；没有将DNS修复误记为完整AMD64安装通过。该轮AMD64仍为ARM64 VM内用户态模拟。

### 15.4 基线与回归证据

基线为HEAD `feb3934a65ecfb66c6832bd8de9af2125412568e` 加本轮开工工作树逐文件副本，其他主题修改保留。证据目录 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-fileaccess-dns-20261108-qw7xalfg/` 包含baseline、独立输入bundle、全部失败及成功serial、执行JSON、源码审阅和回归日志；这是本机临时目录，不是共享耐久档案。本轮没有外部下载，沿用上轮已验证原始公共资产；当前代码/测试重新编译。

诊断console摘要：dns-r1为`f28b1545b10f10c0b02a51d1e8e01d66b2453ab541bbaea22d58aa9efa9d27db`，dns-r2为`0fe80962b66d01c78553c159026a02484bb8cb190c7ee1504a16ec85bee24e34`，dns-r3为`af49cd64c953fddd5caf464467a38759d54fb33d105ef86f9a6b4e5fd393791c`。失败raw evidence不重写；DNS脚本SHA为`d0a4221930383a6c3403b65d8e90b74cc063c9c8e7559a3ec370f4d1ea2ad479`。

新增T029，T028增加真实DNS报文测试，公共脚本变化涉及T022—T028的实现摘要。测试/生产差异逐文件审阅后，仅更新本主题摘要并生成topic README，29项active catalog检查通过；不代表29项完整需求通过。相关Go包、DNS竞态、Linux AMD64 vet、4项mirror/元数据测试、Module生成检查及共享build-input静态检查已通过。最终站点/全仓门禁及完整镜像结果将在收尾时补齐，未执行项不计通过。

## 16. 原生x86验证与离线输入完整性（2026-11-09）

继续既定AMD64安装验证。先核对工作区和原始日志，而非重复实现已有DNS修复：§15的最终镜像记录显示DNS登记、实际报文读回已通过，后续失败在原生Home连接。既有 `release-diagnostic` 通过无凭据的固定ELF描述符执行探针发现模拟环境fexecve返回ENOENT；独立原生x86 KVM微型探针则可按固定fd执行系统ELF与Go helper。此差异不允许产品退回不固定对象的路径exec，也不据此宣称完整原生镜像已通过。

### 16.1 隔离范围与复现输入

复用已授权实验所有者流程，在ln上建立全新受限KVM客户机。宿主只读取可用内存、现存Docker/网络/服务/路由基线；hypervisor以UID1000及kvm组、空能力集合运行，2vCPU/2048MiB，客户机只有独占qcow2覆盖层、cloud-init种子与受限用户网络/准确loopback SSH端口，无宿主共享或既有Docker socket。明确基线校验、正常关机、进程回收、端口和磁盘清理均是通过条件。

基础Debian13 AMD64 qcow2摘要沿用已验证的 `5754395abffb1d384d50f6d0945d46d1beb7be42a7e786e4fc4a6f27270ab16f`，每次运行重查。输入使用已有原始OCI/APT/Samba资产，没有新增下载；Go依赖从现有模块缓存离线取得，使用实际Linux CLI依赖列表及Go自身校验信息，不构造替代模块源码或跳过go.sum。

开工时已有的原生完整镜像尝试在构建期间超时，没有发布镜像成功或运行结果；其 `native-release-owner.log` 和宿主基线/正常清理记录保留。本轮第一次新VM进一步明确发现离线代理中缺少模块文件：Go请求返回404，不是Samba代码编译或身份失败。该次实验结果保持failed，清理全部通过，不以EXIT=0或客户机关机代替构建成功。

### 16.2 本轮实现

- `release-server.py`增加只读输入预检：逐文件摘要、作用域、必需Dockerfile/go.mod/go.sum及非空模块包/配套元数据；空代理或缺失条目在构建前拒绝。完整依赖图与zip内容仍由Go构建和go.sum验证，不以新逻辑代替Go解析。
- 固化 `native-guest.sh`，仅在具有准确内核marker/cloud实例身份的原生x86新客户机中执行，要求没有既有fixture和Docker socket；SHA检查后才安装明确输入工具和启动独立data-root。SIGTERM/INT记录非零，避免超时在EXIT trap中变成0。它不是宿主安装入口。
- 结果解析可明确请求AMD64单架构；默认仍要求两架构全部元数据，禁止从缺失输出推断较小范围。新增实际shell信号退出与缺项/重复/错误架构、空代理/元数据缺失/摘要篡改反例，保持当前矩阵边界。

### 16.3 本轮运行记录

第一次新原生实验 `/data/anas-fa-native-20261109.8olQ6XJ2` 因离线依赖缺失失败；观察到Go ZIP的404后没有改变产品文件，完整日志和正常关机/宿主基线未变证明保留于本轮 `native-full/reports`。补齐输入后第二次实验使用新目录 `/data/anas-fa-native-20261109.76cInptO`、新磁盘和新域。客户机脚本与仓库 `native-guest.sh`、实际编译的安装测试与当前源码逐字节一致；完整构建和运行均通过，准确结果如下。

本轮证据根 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-fileaccess-followup-20261109-u1b4i7j0/` 保存开工baseline、两次精确输入、Go模块信息、原始owner/guest日志与host baseline。该目录是本机临时证据，不是共享耐久档案。既有用户态模拟失败保留，原生通过也不能称其模拟模式已支持。

### 16.4 原生AMD64最终结果

| 项目 | 实际结果 |
| --- | --- |
| 执行环境 | x86_64 KVM，客户机内核6.12.107+deb13-cloud-amd64，非用户态模拟；2vCPU/2048MiB、无swap |
| 完整镜像 | Dockerfile所有阶段成功，镜像ID `sha256:486a6771b366c40898d71d1cc6999aa6002d485fa2b81c14451f345a72b6a50b`，实际大小358613728 bytes |
| 原始启动入口 | 保持 `/usr/bin/tini -- /usr/local/bin/anas-entrypoint.sh`；未挂载替代CLI/原生模块，入域、机器信任、DNS注册和真实协议读回均通过 |
| 原生执行机制 | fixed descriptor系统ELF退出0，Go helper按缺少请求的预期退出2；没有ENOENT模拟故障，没有路径exec或关闭权限检查回退 |
| Home与个人文件 | 普通人员的Consumer-first和SMB-first共用Home对象，字面空格、单引号、下划线和%U账号连接与读写一致，相似账号保持不同归属 |
| 失败关闭 | 错误TLS目标、跨用户读取、停用账号、新inode冒用Home继续拒绝，原文件保留；不把认证失败当作目录替换反例 |
| 用例退出 | `TestSambaInstalledReleaseImages/amd64` PASS；`full_image_build`、`original_entrypoint_smb`、`wire_dns`、`guest_exit`、`metadata`全部true；guest退出0 |
| 清理和宿主 | 正常关机，无强制quit，QEMU退出0，cleanup_errors为空，cleanup_passed=true；容器、Docker服务/配置、网络、volume、nft、IPv4/IPv6路由及named netns共10项前后相同 |

本次Native `.so` SHA-256 `636368f2f62ae1231282befb942cedffc7487688d65a49f3a3d723424c3db222`；镜像内CLI SHA-256 `b491a6ea164eb8f2a8e53e75003bad9ee4d19b32af1316dd1d4505114589e369`。安装日志SHA-256 `adc78f7046375bda4d260c265002604042408f5bbaff092f5ee9494958cdfb83`，输入tar SHA-256 `cd630fb155a98f7a65f176d84800dedf4365c56b55182b72328088b6b2eb4138`。逐文件输入及证据均在本节 `native-full-r2/reports`；物理测试机对应目录仅保留证据/输入，客户机磁盘、种子、SSH密钥和转发端口已经回收。

此前ARM64完整镜像通过的历史基线继续保留，不重写其镜像ID。与当前代码相比，较早ARM64构建的Native仅缺少 `child_reaped` 对诊断退出码有效性的显式标记，身份/路径准入和固定fd执行逻辑未变；没有把本轮原生AMD64通过写成该旧ARM64二进制被重新执行。用户态模拟失败仍是失败，本轮仅证明正常x86 KVM路径，不承诺该模拟器支持安全fd执行。

本轮没有运行Gopeed官方UI/OIDC或完整Core/hostd网络与硬限准入；既有Gopeed实际下载子集保持§13范围。新成功的完整Samba镜像/个人用途测试不能替代四种公共共享组合、持续会话撤权、备份恢复或所有GPD要求。镜像未推送或部署既有服务；其测试镜像随独占VM销毁，保留源码/构建/二进制摘要而不是宣称发布制品已可用。

### 16.5 回归与目录收尾

相关Samba Provider/CLI/Hook及公共fileaccess测试、Samba竞态检查、Linux AMD64静态检查和共享构建输入检查通过。新增真实Bash正常/错误/信号退出测试，以及镜像范围、空代理/缺失元数据/摘要篡改反例通过；只读mirror/evidence共6项Python测试通过。已审阅本主题源差异后更新T015、T022—T029受影响摘要，未更改既有需求ID；隔离topic-root生成/check通过，共29个active用例，不将其解释为29项正式需求已完成。

Module生成/check、Contract check、需求覆盖与状态、计划/文档状态、站点构建以及git diff --check通过；站点只有既有大分块提示。全仓catalog仍有既有MAILMOD-T-083、TEMP-T-021摘要差异，未代改其他主题。最终镜像测试之后仅更新文档/证据摘要，没有再改实际执行的产品源码或安装测试。

## 17. 当前文件绑定的受管启动失败补偿（2026-11-09）

通用Core受管实例入口补齐启动尝试后的失败补偿：以写前确认的原始容器ID停止，读回同ID的PID0及停止状态。命令返回不明、观测失败、放行后授权失效或最后审计失败时，不依赖可变Compose名称重选对象。不能确认退出仍返回outcome_unknown，不发布ready路由、不删除文件。Docker无Health键时安全读取none，其余归属校验不变。

新隔离用例以合成人员和生产DirectoryPreparer取得当前绑定，由非root Core、实际任务队列与hostd放行固定Gopeed，HTTP下载、重启与晚期失败退出已观察。网络池/tc属于Gopeed，不添加到文件共享要求；产品差异、初始失败和最终证据集中于[Gopeed计划§34](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。未在本用例运行真实AD、正式Web/IAM或systemd sandbox；不能将独立子集拼成完整e2e，文件正式计数仍0/30。

共享驱动新增显式gopeed-admission模式，默认文件用例范围不变；FILEACCESS catalog仅更新已审阅实现摘要，不新增网络要求。测试PID1只提供准确socket激活的内核凭据，不新增产品daemon。VM已退出并回收独占磁盘，无已有Docker/业务文件操作、提交或推送。

## 18. 正式hostd模板下的文件检查与应用准入（2026-11-09）

Gopeed新增原生x86/systemd实装子集，运行仓库hostd模板与当前文件profile。每次激活实际证明工作区只读、未登记Home隐藏和NoNewPrivileges有效；真实Core/任务后端经hostd核验后下载与重启，并在晚期授权/审计失败时确认停止原实例。没有扩大文件层权限或把hostd变成基础文件接入前提。

另修复Gopeed在原生API初始化期间失去准入仍发布后端的问题；认证/容量/代理联动测试的运行时明确为替身，不与systemd子集拼成正式应用验收。全部细节、失败轮次和制品摘要集中在[Gopeed计划§35](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。文件矩阵0/30不变，网络仍归Gopeed。物理宿主10项前后基线一致，临时VM已正常关机清理；未发布、提交或修改既有服务。

## 19. root管理身份与已准备文件控制面分离（2026-11-09）

默认root anasd的TLS私钥保持root-owned0600。已冻结文件实例可由root管理服务读取非root工作区的既有私有状态：固定已登记workspace、核对ControllerUID为实际owner及目录/文件对象，复用原生命周期锁；不自动补建、修改属主或放宽securefs。非root准备与Samba实际引擎UID保持原模型，没有为了HTTP接入重建身份或增加privileged Consumer。

在用户明确要求保护ln现有容器的前提下，新原生VM运行实际anasd、Gopeed网关、systemd hostd和下载器，服务grant/新token交付、登录、下载、策略停机和显式恢复通过。人员与签名OIDC仍为合成夹具，不将本轮与此前真实AD测试拼为全部验收；文件正式矩阵0/30不变。源码、失败轮次和精确输入/日志摘要集中在[Gopeed计划§36](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。5轮ln宿主10项只读基线均一致，最终VM正常关机并清理独占资源，无当前业务容器操作。

## 20. 双用户文件绑定的真实HTTP隔离（2026-11-09）

Gopeed双用户原生实装子集复用个人Provider准备与Core投影：不同anchor/UID及独立任务库、配置、socket和目录，两个真实引擎的本人文件可用，跨用户查询/文件访问及伪造选择头无效。撤销一人时实际在途文件响应截断、本人退出，另一实例generation与任务保留；恢复后原文件仍在。容量拒绝的产品提示只涉及Gopeed，不改变通用文件权限或增加hostd前置要求。

完整运行、失败记录、制品和ln十项宿主基线集中记录于[Gopeed计划§37](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。身份与签名OIDC仍合成，不能与此前真实AD子集拼装为全部完成；公共分享、目录事件和恢复仍待完成，文件正式0/30保持。两轮均新建独立客户机并已清理，未修改ln现有容器、网络或业务文件。

## 21. 原生IAM与官方UI消费个人文件（2026-11-09）

Gopeed新增真实LLNG协议与官方Flutter浏览器子集，复用已准备个人目录、不同UID、独立配置/state/IPC及当前Core/hostd投影。两名Demo人员实际UI下载的原生文件内容、属主和0600通过独立磁盘检查；跨用户文件拒绝，普通退出保留后台和另一人的任务。这里只新增应用侧组合证据，没有把IAM、UI或网络变为基础文件Provider前置。

中断报告恢复、三轮新VM、所有失败修正、官方UI制品和最终七项native/八项browser结果集中在[Gopeed计划§38](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。本轮及补核前轮的ln十项宿主基线相同、VM正常回收，无既有容器写操作。人员与文件身份仍合成，不与此前真实AD实验拼接为完整验收；文件正式矩阵0/30和共享/目录事件/恢复的未完成状态保持。

## 22. 与真实 AD/IAM 的同场文件身份验证（2026-11-09）

应用侧新组合不再使用静态人员UID：新测试域、真实成员Winbind、Samba CLI和当前Core投影共同形成文件绑定，LLNG使用同一域的anchor进行OIDC认证。目录事件和应用停止仍归既有IAM/Gopeed机制，不成为通用文件读写代理或新增hostd前置要求。用户另授权finance作为条件不足时的测试主机，预检后本轮仍选ln的新独立VM；既有服务和文件不修改。

本轮源码、失败与复测证据统一记[Gopeed计划§39](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。已知前两轮仅完成设置阶段的一部分并安全回收；随后真实AD/UI文件下载成功但目录修改客户端失败，另有历史nft摘要差异未能归因。续测与宿主保护事实见[Gopeed计划§40](../../modules/gopeed/dev-docs/plans/gopeed-module.md)，不作为整体撤权通过。文件矩阵0/30保持，公共用途/持续撤权/恢复按原要求继续。

## 23. 下一动作

继续公共用途、目录事件撤权和恢复，并配合真实AD与完整IAM/UI部署和受管开通；已验证的双用户预算与原生UI子集保持回归。root读取已准备状态不代表root初始化已完成，不引入旧private或TLS组读取兼容，完整文件和GPD矩阵仍按原要求验收。

## 23. 真实目录事件下的个人文件绑定与准确停机（2026-11-09）

Gopeed当前联合子集已在ln新原生VM验证：实际AD账号/Winbind身份经Samba Provider进入Core和引擎，两个账号通过原生LLNG和官方UI完成下载；真实LDAP移组及停用经DC审计、生产事件规范化、LLNG持久游标和签名通知使准确实例停止。验证同时要求正确事件DN/属性/序号、游标已提交、待重试为零和真实进程退出；已普通退出者的后台实例仍受目录撤权约束，旁观用户generation和原文件保持。

详细失败、夹具严格TLS/会话配置、原子结果交付修正与最终证据集中在[Gopeed计划§40](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。最终九项联合检查及十项ln宿主基线通过，独占VM已回收；历史nft差异没有被抹去或忽略，现有业务容器未操作。本轮不改变文件Contract或将Gopeed网络/容量要求并入文件层。重新启用/入组恢复、事件重放、公共用途和完整备份仍待完成，0/30正式矩阵不变。

## 24. 应用准备诊断与真实恢复子集（2026-11-09）

应用准备复用现有Provider调用期限，保留本地context类别而不转发原始输出；失败区分deadline、取消、执行和ack不符，仍拒绝发布绑定。FILEACCESS-T-030验证私密哨兵及模糊ack反例，未增加新的权限、目录行为或超时配置。

Gopeed的真实重新入组/启用、显式resume与延迟通知重试仍属于应用生命周期，不把其故障注入加入通用文件能力。准确源码、原生轮次和宿主保护结果集中于[Gopeed计划§41](../../modules/gopeed/dev-docs/plans/gopeed-module.md)；最终r5限定恢复/通知重试子集通过，原容器和文件保持、监听器重启保留旧cutoff、新授权不被迟到通知停止；不等于完整恢复或共享验收，通用文件正式0/30保持。仅操作ln新建独立客户机，finance只读条件检查没有安装或服务改动。

## 25. 可见恢复入口与未完成文件验证（2026-11-10）

Gopeed在自身认证边界增加面向用户的恢复确认页，复用已有停止确认/恢复接口，不将UI、IAM或网络要求下沉到通用文件Contract。页面及状态读取不调用文件引擎；确认后需另行打开下载器，原准备身份和目录保持。

新增两条未完成HTTP任务的限定验收，以真实原task ID、文件inode/内容与后续非零Range证明续传，独立核验人工暂停不自动执行。实际代码、范围、轮次和宿主保护统一记[Gopeed计划§42](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。本轮r1在新客户机通过可见恢复页/无自动启动、同task和inode的2MiB非零Range续传、人工暂停字节保留及原目录撤权重试回归，十项宿主基线一致且独立回收复核通过。未修改现有容器；该限定子集不等于公共用途或完整恢复，正式文件矩阵0/30不变。

## 26. BT消费者保持原生文件权限与对象（2026-11-10）

Gopeed固定BT依赖原本完成part提升后chmod0444，遇到已有文件写权限拒绝时会chmod0644重试，不符合本文件规范的私人普通文件0600及不得主动改写已有授权。消费者引擎构建增加最小固定补丁，移除这两处chmod，校验依赖版本及原源码摘要后在独立构建树应用；不修共享Go缓存、不扫描业务文件、不改分片验证或part重命名流程。

实际torrent/magnet中途停止与恢复在同一新AD/IAM/受管客户机中通过：两份part各保留两个正确分片，原inode提升最终名且始终本人0600，另一真实AD UID拒绝。原手动暂停文件在单独明确continue之前逐字不变，续传只取缺失片。源端记录、权限反例、前两轮失败与最终三轮ln保护、当前更强只读时序重放的界限集中记[Gopeed计划§43](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。BT协议/资源控制仍归Gopeed，不加入通用文件Contract要求。公开分享、所有ACL、持续做种和完整恢复没有从该子集推出已完成，文件正式0/30保持。

## 27. 做种停止的原文件和持久决定（2026-11-11）

Gopeed的完成种子停止继续由原应用任务库持久化，不新增文件访问授权或通用目录任务。普通进程停止保留做种意图，准确手动Pause成功才保存停止决定；文件仍为原inode/本人0600，异步任务写入失败不得把未知事实发布为空闲。权限/身份仍由原Provider准备，未扩展公共共享支持。

当前补丁真实引擎重启/原文件验证已在新1GiB客户机通过，十项本轮宿主基线一致并独立确认回收；完整身份场景的不同边界和历史宿主保护失败统一记[Gopeed计划§45](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。内存不足时不得通过挤占现有业务取得所谓完整测试；新的小场景不替代AD/IAM/Core或整体恢复验收。文件正式矩阵0/30保持，不把应用做种策略纳入通用file_access Contract。

## 28. 清理后完整身份做种链路的当前证据（2026-11-11）

用户清理ln后重新核验原完整内存预算，在全新2048MiB客户机中用当前Samba身份结果、Core投影及最新Gopeed停止补丁，验证真实AD/LLNG/官方UI/anasd/systemd hostd的做种与空闲子集。原个人文件对象、属主/0600保留，普通退出不清除后台做种意图，明确停止后才由应用空闲机制回收。

本轮没有改变通用file_access契约、目录或权限行为；BT生命周期仍归应用，不成为其他文件Consumer的新依赖。当前制品、588.19秒完整测试、79块真实上传、十项宿主基线和独立回收证明统一记[Gopeed计划§46](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。旧小内存/历史基线失败没有被拼接或覆盖；公共用途、正数硬限、所有恢复场景和完整发布仍待完成，文件正式0/30不变。无既有容器写操作、镜像发布或git提交推送。

## 29. 本人做种页面对原文件的保留（2026-11-11）

Gopeed新增同源本人做种管理页，严格限制三字段配置及准确已完成BT停止，不增加通用文件授权、任务数据库或宿主权限。文件Provider/真实UID/用途挂载保持，应用默认值存于原Gopeed状态；个人设置不改管理员路径、并发或资源额度。界面与BT策略仍属Gopeed，不下沉为其他Consumer的文件接入条件。

真实AD/LLNG/官方UI与受管引擎同场验证可见设置/停止，原两份2MiB文件inode、本人UID/GID/0600及完整内容保持；有限时条件自然结束的另一任务不受手动停止影响。当前制品、前序脚本失败、512.01秒原生通过和两轮十项宿主一致/独立回收集中于[Gopeed计划§47](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。公共分享、硬配额及完整恢复仍未从该应用子集推出完成，文件正式0/30保持；未修改ln现有业务容器或目录。

## 30. 比率停止及原文件随重启保留（2026-11-11）

Gopeed在原个人文件绑定下完成真实比率停止及两次受管重开：页面设置、原比率task及已停止状态来自同一原生库，五份观察文件的inode/实际UID/GID/0600/内容保持，另一人和source未变。运行守护修复仅将“可信正常停止且子进程Wait成功”与故障取消区分，不新增文件权限、IPC授权或延长停止期限；暂停负载不为关闭而重新放行。

具体首轮失败、修复后657.38秒完整测试、比率接收证据、二进制匹配、额外原因反例及两轮ln十项基线一致/独立回收统一记录于[Gopeed计划§48](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。它仍是应用生命周期的限定验证，不下沉为通用文件Contract条件。下一步按既定矩阵推进公共Downloads的四种Samba分享组合与本地Consumer权限交集；硬配额、所有ACL/恢复和完整发布未从该子集推导完成，正式文件0/30不变。

## 31. 消费者BT完成提交与并发文件取回（2026-11-11）

Gopeed固定0005补丁要求选中文件的原生分片校验和MarkComplete提交完成后才发布done，避免只收到payload便误报完成而最终文件尚为.part。保留原库同inode提升与0600，不增加通用文件权限、文件代理服务或主动chown/chmod。实际原版/修复反例及带宽组合使用相同原native storage与真实目的目录，详见[Gopeed计划§49](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。

当前新原生客户机的四份8MiB个人文件实际身份和内容正确，原任务受管重启、两用户各自普通/Range并发取回及最终停止均保留原对象；跨用户Range拒绝。独立文件正文预算与Gopeed网络IFB预算分别核对，不把带宽能力下沉为其他文件Consumer要求。两轮ln十项宿主基线相同、正常清理且最终独立回收通过；本轮不涉及公共分享、硬配额或所有恢复，通用正式0/30保持。无现有容器或业务目录变更。

## 32. 公共用途Provider与真实SMB/Consumer权限矩阵（2026-11-11）

按用户继续公共Downloads四组合的要求，实现FILEACCESS-R-006/009/010/012—017/020/023/030已确认范围。复用现有目录身份解析、准备状态和root窄范围调用，不新增服务、身份库、文件副本或权限巡检。共享组从当前LDAPS安全组唯一查询，再经Winbind SID/GID双向映射，准备前后重验；请求不能携带UID/GID、路径或共享模式。

Provider按配置的Share目录名解析用途，拒绝普通只读人员的RW请求，不暗中降级。新用途目录只在root控制的暂存对象上设置确切POSIX访问/default ACL，再以RENAME_NOREPLACE发布；已有目的目录无记录、替换、权限异常或Windows ACL均拒绝，不递归修复。使用原root私有准备journal记录共享根/用途对象与域/角色归属，不持久复制用户组或策略。Core真实source与启动后的实际挂载核验新增root拥有的2770公共基础目录分支，ACL摘要、精确身份和RO限制仍须一致。私人0700和已有身份流程不改变。

本轮新增FILEACCESS-T-031纯策略/LDAP/重验与实际Linux挂载反例、FILEACCESS-T-032真实新域Winbind/SMB四组合及通用非Gopeed Consumer。五位测试人员覆盖两个普通人、两个写入者、文件管理员和SMB访客开/关；四组合各使用新的自定义目录名，不把旧ACL递归迁移当成ensure。普通RO、写入者主动RO、共同覆盖/改名/删除、0600创建收窄mask、对象替换/Windows ACL等分别核验。默认ACL并不保证任何应用创建mode都满足协作，Gopeed公共target尚不启用；其真实下载创建、恢复撤权与完整安装仍需独立接入验证。

证据根 `/var/folders/1r/bf33kmr97sz5w3mktjxfr22w0000gn/T/anas-fileaccess-shared-20261111-_fy9_7nb` 保存开工字节/HEAD与本机回归。ln只读MemAvailable=4733512KiB、已有QEMU且无测试VM，使用新2048MiB客户机并保留512MiB宿主余量，owner实际启动前再次核验。沿用严格十项宿主前后基线，正常Fail2ban变化也不自动豁免，不关闭安全服务；所有域/Docker/ACL操作只在客户机内部。当前Mac相关race与Linux静态检查、两份AMD64二进制编译通过，真实矩阵及宿主保护须以新运行结果收尾。

### 32.1 首轮内核通过，SMB夹具缺包

r1准确新scope `/data/anas-fa-native-20261111.K1JVvnTP` 已实际通过四组合Linux权限及八类拒绝反例。其后生产fix_perm.sh在新成员内因`setfacl: command not found`退出127，实际SMB矩阵尚未执行；不能把之前内核成功视为真实SMB通过。固定精简Samba测试镜像未含acl，而正式Samba FS Dockerfile已明确安装该包。

只为新测试成员补齐既有离线acl_2.3.2-2_amd64.deb，内容SHA与此前完整镜像构建清单一致；新wrapper验证客户机标记/新成员状态后解包，不访问网络、安装宿主工具或修改正式权限代码。另修正测试子用例的错误归属，保留原失败及所有判据。r1正常关机、QEMU0/cleanup=true，十项宿主前后基线全部一致。r2重新使用新客户机，重新编译当前测试二进制；结果尚需取回。

### 32.2 子进程权限前置与测试摘要修正

r2在纯内核矩阵的一个read_only子进程被实际VerifySelf以unsupported process privilege boundary拒绝。no_new_privs是逐线程标志，原Go测试子进程只在可能迁移的线程设置，不能代表生产容器在exec之前统一继承的限制。现改为新客户机内的setpriv --no-new-privs先exec测试子进程，使所有Go线程继承；不修改产品校验、不跳过capabilities或只读检查。负面文件读取还必须先出现运行验证成功标记，避免把前置失败误当作ACL拒绝。

同轮结果汇总的内核pass查找过宽，可能把子用例成功识别为父用例成功；总体probe仍为false，没有报告通过。汇总改为准确父测试PASS行，保留r2原报告及非零guest结果，不回写历史标志。r2正常关机、cleanup=true、十项宿主基线相同。r3使用新客户机、当前重编译测试；产品准备/运行代码字节不变，四组合/权限反例全部保留。

### 32.3 实际SMB原样凭据与配置上限读回

r3内核全部通过，真实all_read_group_write/Guest Yes组合通过；其余组合在sam%U账号的SMB访问失败。仓库已保留的samba-identity-client.py说明smbclient认证文件把%当成密码分隔符，导致名字被截断，Guest Yes甚至可把错误名字降成访客读取，不能当成真实该人认证。新共享测试同样采用库的literal credential setter，仅固定该合成人员与本次四个共享名；角色权限反例保持，未删除特殊用户名或开放guest写。r3总体仍失败，正常关机/回收及十项宿主基线全相同。

同时补齐已确认的分享上限边界：Provider通过成员已有Samba Python解析器读取固定/etc/samba/smb.conf的路径、RO/guest、valid/write/read/invalid/admin名单、force身份及VFS基本配置。与可信安装模式和当前角色核对，准备两侧都读回；不同配置、未知ACL插件、忽略POSIX或有强制身份时拒绝，不仅相信env字符串。没有新增包/服务或接受调用者代码/文件路径，查询有固定5秒及64KiB限制，原始错误不外泄。当前配置读回不是旧SMB会话撤权证明，完整事件更新仍独立验收。

新增配置偏离纯反例与实际配置文件路径/写名单偏离反例，Core旧prepared摘要亦必须拒绝真实mask/default/Windows元数据及对象替换。r4重新编译Provider和测试二进制，全新客户机复验全部四组合；原r3已通过子集不替代更新后结果。

## 33. 运行时核验不得改写部署者的资源记录（2026-11-12）

Gopeed真实新候选物化/激活测试暴露跨权限写入问题：UID1000生命周期建立的资源观察，被root anasd在运行时verify调用中原子替换为root-owned0600，后续非root apply因此不可读。当前修复将只读Provider核验与持久管理准备分开；运行时仍检查准确冻结请求、批准source、当前身份/组/目录和完整绑定，不保存或重建资源记录。管理prepare仍按原身份保存观察，不chown旧记录、扩大文件权限或新增凭据。

原版准确inode替换反例、修复后的正反核验及真实发布/原用户文件保持证据统一记[Gopeed计划§54.5](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。另两项hostd封存0400/可变0600与Core时间戳ID修复不改变通用文件请求权限。公共共享§32工作保持独立，正式文件0/30不按这些子集自动改完成。

本轮最终r8在nans新独立VM完成两代真实Core发布/封存/激活及限流准备后重开，资源记录保持UID1000/0600且root核验不替换其inode或内容。Provider私有Home claim在容器重建前后保持原对象和内容，两份原用户文件及四份新文件同样保持对象与实际权限。前7轮失败和准确纠正、97.30秒最终通过、8轮十项宿主基线一致与逐轮独立零残留见[Gopeed计划§54.7—54.8](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。使用固定测试Module renderer，不是正式文件/Gopeed发行包或公共用途整体验收，0/30保持。

## 34. 当前共享矩阵与选择性实例接入回归（2026-11-12）

用户要求继续测试至完成。本轮找回§32尚未收尾的r4实际成功报告并保留前三轮失败，随后在nans全新2048MiB隔离客户机用当前重新编译的Samba Provider/测试重新验证四种共享组合。真实SMB与通用Consumer共6项整体检查通过，实际角色/只读/访客边界及拒绝反例保持；严格十项宿主基线、当前101项源码与独立零残留验证均通过。完整证据及scope统一记[Gopeed计划§56.5](../../modules/gopeed/dev-docs/plans/gopeed-module.md)，不是Gopeed公共目标/完整FS发布镜像验收。

选择性应用仍消费原file_access契约，Core冻结的实例origin只用于把当前部署和原root receipt严格关联；未变化的人员不重复准备或更改元数据，当前身份/组/目录仍须inspect。root读路径不能覆盖非root生命周期记录，变更者仍显式停止后准备，文件系统授权没有因网络策略局部更新而扩大。准备后诊断区分固定的观察失败/请求/身份/映射/目录类别，禁止私密原始错误外泄。完整真实应用测试及内核隔离修正见Gopeed计划§56。

补齐Samba FS构建上下文缺少internal/actionabi的COPY、镜像共享路径及Module修订输入声明，当前静态依赖门禁通过，不引入新库/服务或宣称已构建发行镜像。相关用例摘要和双语源文档的生成检查纳入本轮收尾；正数硬配额、Gopeed公共文件创建与完整备份等原未完成要求不因以上子集通过而更改。

### 34.1 当前整轮收尾

最终GPD-T-028的新客户机完成230.19秒选择性更新测试与真实TCP/UDP隔离，Bob原128MiB任务75次观测持续前进并完整验证；更新者仍先明确停止，其他人的root receipt/config/容器身份与原用途对象保持。另以完全相同程序复测五类限流故障和原管理员恢复82.89秒通过，旧全停保护没有退化。主测试及故障回归各753份源、共享矩阵101份源均匹配，六个本轮新VM逐轮严格宿主基线一致且独立零残留；结果、失败历史和精确证据统一见[Gopeed计划§56.7—56.10](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。

当前统一文件相关构建/生成文档/用例摘要阻塞已审阅修复，所有检查仍按各自范围报告，318项目录验证不是318项运行测试。公共Gopeed创建行为、硬配额、完整IAM/发行镜像与备份等未完成项保持，正式0/30不批量变更。没有发布、部署到既有业务或提交推送。

## 35. 同一Core发行组合中的个人文件核验（2026-11-14复核）

Gopeed计划§60的原生r7在同一真实Core两代发布的Gopeed/Traefik/PostgreSQL/LLNG组合中复验个人用途：原task与6份原/发布阶段文件的对象和内容保持，新入口两份各151552字节的认证取回与实际磁盘内容一致，真实Samba UID/GID与0600核对通过。Provider在仅改变额度的第二代发布中未重启，Home归属和部署者资源记录保持，root运行核验未改写属主。当前只读复核确认该单轮功能及原宿主基线通过，七轮原生资源均独立零残留。

本轮未改通用file_access实现或权限契约；新测试仅补完整代理日志留存，其原生复跑因nans其他VM运行未启动。准确功能结果、该证据限制和当前资源阻塞统一记录[Gopeed计划§60.7—60.9](../../modules/gopeed/dev-docs/plans/gopeed-module.md)，不以通过状态掩盖尚未执行的复验。目录/证书仍是bootstrap，不能把该链路当作完整新Samba FS安装、公共Gopeed目标、硬配额或完整恢复验收；正式0/30保持。无现有业务修改、提交或推送。

### 35.1 新完整同场复验与原始协议证据收尾（2026-11-14）

在nans空闲并通过原4GiB预算/512MiB保留及十项稳定性检查后，重新执行同一Core原发行组合。200.16秒完整用例通过，两代发布保留原task、6份原/发布阶段文件及Provider/资源归属记录，新入口两份各151552字节认证响应与磁盘正文、实际UID/GID/0600一致；普通退出后两引擎仍Ready。新增完整代理日志留存已实际执行，496行原始数据可独立复算真实协议计数，关闭§35所记待复验项。

当前812份执行源与实际输入、四发行归档、远端本机完整日志及十项宿主基线/独立零残留均核验通过。准确scope和证据统一记录[Gopeed计划§60.11—60.13](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。本轮没有修改统一文件实现或权限，目录事件组件的外部更新只刷新到测试输入并作19项回归；公共Gopeed目标、硬配额和完整备份恢复仍另验，不批量改变正式0/30。无既有业务修改、发布或提交推送。

## 36. 原Gopeed HTTP引擎作为共享文件Consumer的验证（2026-11-14）

在已有Provider/SMB/通用Consumer四组合基础上，新增GPD-T-033同轮使用真实Samba身份和实际共享用途binding，经生产应用目录准备及文件guard运行原Gopeed发行镜像。四模式均完成HTTP未完成文件读取、完整正文/UID/setgid组/ACL核验、其他授权写入者覆盖/改名/删除，以及RO绑定的真实引擎任务失败。No/Yes访客只按SMB原规则读且均不可写，未修改共享ACL或扩大应用状态权限。

当前是固定native API文件语义测试，正式Gopeed Hook仍无公共目标声明；不以这项通过代替Module双用途/UI选择、BT共享写入、模式迁移/撤权或完整恢复。通用file_access及Samba Provider生产代码不变，原内核/拒绝矩阵在同一新VM保留执行。准确Scope、原镜像、88份执行源、十项宿主基线及独立零残留结果统一记[Gopeed计划§61](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。正式文件0/30未批量签署，无业务部署、提交或推送。

## 37. Gopeed正式双用途、公共BT与浏览器组合（2026-11-14）

§36保留其历史HTTP-only范围；当前Gopeed正式Hook新增每人shared_downloads显式none/RO/RW，复用同一file_access与Samba Provider为本人和公共Downloads生成独立用途，不把共享授权当成个人额度或匿名入口。个人默认和quota仍/downloads，公共映射/shared-downloads，真实共享名、SID/UID/GID/组与ACL仍由Provider核验，过权请求拒绝。未改通用Provider接口或加权限巡检服务。

当前native矩阵已证明四种Samba模式的实际HTTP/普通单文件BT创建、未完成可见、完成inode/ACL保持、协作修改/删除和RO拒绝；固定torrent创建mode改为0666/0777让父default ACL生效，私有无ACL仍由0077 umask保持0600/0700，不事后修权限或扩大已有严格文件。原guard复用既有周期检查所有RW卷空间，两独立tmpfs验证公共满且私人有空间时仍暂停并恢复，非公共硬配额。

另在同一新客户机由真实Core两代发布和官方页面完成公共目标选择、Alice RW/Bob RO拒绝及真实退出。初始身份问题准确定位为fixture在smbd完整组就绪前冻结，仅修就绪顺序，生产比较不忽略附加组；首个公共ensure允许按原Provider设计在homes.json中追加唯一准确共享对象，但原Home内容必须逐字保留，之后完整journal inode/字节保持。新增8类篡改负例，正式用例最终221.33秒通过，客户机16项、初始8项/新入口13项、原始协议复算和六轮宿主保护/零残留独立通过。

完整结果、native287项来源、Core826项来源及测试派生镜像边界统一记[Gopeed计划§62](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。浏览器不是原发行重建或四模式浏览器遍历，普通单文件BT不代替多文件/magnet/续传；共享迁移/事件撤权、正数硬配额和完整恢复仍按原范围另验，不批量变更0/30。无既有业务修改、提交/推送或镜像发布。

### 37.1 本批公共接入最终复核（2026-11-14）

Gopeed公共用途本批native四模式HTTP/普通单文件BT和独立低水位、正式Core两代发布及官方浏览器RW/RO边界均已完成。本次在当前来源完全匹配的前提下，重新核对native287份和browser826份执行来源、原生结果、完整协议日志及派生镜像程序；原生12项、浏览器组合16项客户机/8项初始及13项新入口检查仍通过。既有失败历史保持，七个准确scope重新只读确认十项宿主基线一致与资源零残留。

全部相关包race、Home登记追加8类负例和运行只读核验回归重新执行通过；没有新增Provider协议、放宽ACL或改写既有文件。本次收尾目录及逐项门禁统一记录[Gopeed计划§62.13](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。公共文件功能测试完成不等于完整镜像重建、目录事件撤权、硬配额及备份恢复已经完成，正式0/30保持；无现有业务、提交或发布操作。

本次最终12项门禁全部通过，全仓目录为24主题/328项有效用例（仅追踪校验）。当前287/826份执行来源、要求正文与私密原日志摘要核对无差异；公共批次功能、回归和独立资源回收已收尾。详见[Gopeed计划§62.14](../../modules/gopeed/dev-docs/plans/gopeed-module.md)，原发行/撤权/配额/恢复边界不变。

### 37.2 当前公共Consumer验收结论确认

本次恢复后重新执行独立核验，确认公共native四模式HTTP/普通单文件BT、独立低水位及真实Core/官方浏览器双用途授权均已完成，287/826份执行来源与当前一致，完整协议原日志、制品和七个历史实验scope回收记录复核通过。未再修改通用file_access或Provider，未启动新虚拟机；准确本次证据与仍独立存在的发行/撤权/配额/恢复边界见[Gopeed计划§62.15](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。不新增权限、递归修改文件或批量签署整个正式需求矩阵。

## 38. 公共多文件BT创建ACL与暂停重启子集（2026-11-15）

当前个人/共享Provider与实际Winbind身份被Gopeed新GPD-T-038复用，四种分享模式分别运行torrent/magnet三文件任务。八组功能完成并独立核对24文件正文、原part对象、嵌套default ACL/setgid、SMB跨写入者协作；源记录证明重启继续只获取缺失分片。代码变化仅测试及限定冷启动等待，没有增添文件共享层网络要求或放宽权限。

准确日志、首次冷建域超时、通过的功能子集、来源与回收记录集中于[Gopeed计划§65](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。ln现有容器等九项基线相同，但Fail2ban一小时到期解除一条封禁造成nft差异，严格全轮仍false；测试资源独立确认已回收，不修改安全规则来令门禁转绿。原发行重建仍受资源条件限制，当前覆盖程序测试不替代完整发行镜像和平台恢复。正式需求矩阵不变，未操作现有容器、业务数据或finance候选，未提交、推送或发布。

## 39. Home 与公共目录用量上限：第一步与待确认设计（2026-11-22）

### 39.1 已完成（FILEACCESS-R-035、R-036 的代码部分）

- samba_fs 启动时检测 `/userdata`：是 Btrfs 时在全局和 Home 共享的 `vfs objects` 中加入 `btrfs`，镜像固定安装同版本的 `samba-vfs-modules`；不是 Btrfs 时不加载并在日志中说明用量上限不可用。
- `anas init` 在非 Btrfs 工作区的警告里增加“每个用户 Home 的磁盘用量上限不可用”；中英文使用指南同步。
- `go test ./modules/samba_fs/... ./internal/runner -run Init` 通过。镜像没有重建，`vfs_btrfs` 的实际加载、跨子卷服务器端复制未实测。

### 39.2 发现：现有快照会拒绝嵌套子卷

`internal/runner/snapshot_userdata_coverage.go` 发现 userdata 里有未登记的嵌套子卷时直接拒绝快照，因为父快照不包含子卷内容。所以 Home 建成子卷必须和备份恢复的改动一起交付，不能单独上线。

### 39.3 待用户确认的设计

| 部分 | 方案 |
| --- | --- |
| 建子卷 | samba_fs Provider 新建 Home 时改用 Btrfs 建子卷（容器内无需特权）；公共目录在初始化时同样建成子卷。非 Btrfs 保持普通目录 |
| 上限保存 | Core 在工作区状态目录保存一份上限记录（默认值、每人值、公共目录值），这是唯一的意图来源；内核配额是执行结果，恢复时按记录重新写入 |
| 写入 | 门户管理员 → Core 服务接口（新增读、写两个权限）→ Core 用文件 Provider 的观察结果定位该用户的 Home（路径、设备号、inode）→ 新的 hostd 动作核对它是子卷后写入配额并读回 |
| 读用量 | 同一 hostd 动作的只读形式读取配额统计，门户显示已用量与上限 |
| 配额开关 | ANAS 不自动开启 Btrfs 配额统计；安装时提示管理员执行 `btrfs quota enable`。只支持完整配额模式（快速复制移出后也能正确释放用量） |
| 备份 | Module 在 `module.yml` 声明自己 userdata 下允许的嵌套子卷位置（samba_fs：`Home/*` 和公共目录）；快照逐个捕获这些子卷，恢复时重建子卷并按上限记录写回配额。未声明的嵌套子卷仍然拒绝 |

复杂度：高。新增 Core 服务接口与上限记录、hostd 动作、Module 声明字段，改动 samba_fs Provider、快照/备份/恢复和门户前后端。

### 39.4 实施结果（2026-11-22，用户确认后）

| 部分 | 实现 |
| --- | --- |
| 建子卷 | samba_fs Provider 在 Btrfs 上新建 Home 时建子卷（`createPreparationHome`，容器内无需特权）；初始化脚本改用 `anas-samba-file-access ensure-share-volume` 建公共目录子卷；非 Btrfs 保持普通目录 |
| 备份 | 简化了 §39.3 的方案：不需要 Module 声明，快照、实时备份和恢复统一发现 userdata 里所有嵌套子卷并逐个捕获、恢复（`snapshotVolumes`），父子顺序按路径深度；未登记的嵌套子卷不再导致快照失败 |
| 上限记录 | Core 在 `.anas/userdata-limits.json` 保存每人和公共目录的上限；先经 hostd 写入并读回，再写记录；保存失败时把内核上限改回原值 |
| hostd 动作 | 新增 `userdata.limit.apply`、`userdata.limit.read`：读取 samba_fs 的 Home 归属记录定位本人 Home，核对设备号、inode 和子卷后写入或读取 Btrfs 配额；公共目录按部署里的 `SHARE_DIR_NAME` 定位 |
| 服务接口 | `POST /api/v1/service/workspaces/{ws}/userdata-limits/read`、`/apply`，权限 `userdata.limits.read`/`write`，资源 `userdata`；不支持或低于已用量返回 409 |
| 门户 | 账户页显示本人用量；管理员在用户详情页修改某人上限、在用户列表页修改公共目录上限；八语言文本 |
| 安装提示 | Btrfs 工作区提示执行 `btrfs quota enable`；非 Btrfs 提示用量上限不可用 |

| 检查 | 结果 |
| --- | --- |
| `go test` samba_fs、runtimequota、hostaction、jobexecutor、runner 子集、user_portal、httpapi | 通过；httpapi 仍有本次之前就存在的失败（mail 路由缺 OpenAPI 与控制台文本、路由数 63 的断言） |
| `GOOS=linux go vet` 相关包 | 通过 |

未验证与阻塞：

- 全部在 macOS 上做单元测试，未在真实 Btrfs 宿主上运行：子卷创建、配额写入与读回、`vfs_btrfs` 复制、写满、嵌套子卷快照与恢复都待 ln 隔离 VM 实测（FILEACCESS-R-031—R-036 的 e2e）。
- ~~FILEACCESS-R-037 阻塞~~：已在 §39.6 修复（恢复后由 Provider 重新核定归属记录）。
- 门户需要在 `anasd.yml` 给其服务身份增加两条授权才可用；尚未在安装器中自动添加。

### 39.5 用量限制开关与 nans 实测（2026-11-22）

用户要求：管理员可以开启或关闭用量限制，关闭就是 `btrfs quota disable`。实现：

- `runtimequota` 增加配额状态读取和开关；宿主动作增加 `quota` 类型（开关与状态），读取 Home/公共目录时同时报告是否 Btrfs、配额是否开启、是否正在统计。
- Core `SetQuota` 只切换配额；关闭时保留上限记录。读取用量时若记录的上限没有在内核生效（重新开启后、或恢复出新子卷后）会自动补写，统计进行中不补写。
- 服务接口接受 `kind: quota` 与 `enabled`；门户“用户”页新增“磁盘用量限制”卡片，关闭前二次确认。`anasd.yml` 校验接受 `userdata.limits.read/write`（只能指向资源 `userdata`）——此前遗漏会导致加了授权的配置无法加载。安装器本身不生成服务身份授权，仍按服务接口文档手动添加。
- `anas init` 在 Btrfs 上提示用量限制默认关闭、可在门户开启。

nans 实测（私有 1 GiB loop 镜像 `/tmp/anas-home-quota-*`，不触碰宿主根 btrfs 与 windy 环境，测试后已卸载删除；内核 7.0.0-43、btrfs-progs 6.17.1）：

| 项目 | 结果 |
| --- | --- |
| FILEACCESS-T-033 `TestHomeQuotaToggleLimitAndNestedBackupNative`：建 Home/Share 子卷、开配额并等待统计、8 MiB 上限写满返回 EDQUOT、拒绝低于用量、关闭后不再限制、重新开启后旧上限消失并可重写、嵌套子卷发现与逐个捕获、恢复后均为子卷且内容正确、旧 userdata 被清除 | 通过（第 3 次运行；前两次分别暴露下面两个缺陷） |
| runtimequota、runtimelimits、hostaction、jobexecutor、deployment、samba_fs fileaccess 的 Linux 单元测试 | 通过 |
| runner 相关子集 | 两项因环境失败：nans umask 为 002 使临时目录可被组写；一项测试按构建机源码路径定位仓库。与本改动无关 |

实测发现并修复的缺陷：

1. 新内核的配额状态记录是 40 字节（6.7 起追加 enable_gen），原 `runtimequota` 只接受 32 字节，所有配额读取都会失败；改为接受 32 或 40 字节。
2. 恢复后旧 userdata 因含嵌套子卷无法删除，整份旧数据被留下，且会阻止下一次恢复；清理时改为按深度先删嵌套子卷。
3. 在 Btrfs 上，快照的嵌套子卷发现把取消转成了覆盖失败；改为保持取消。

仍未验证：`vfs_btrfs` 的跨子卷快速复制、门户界面。Core/hostd/SMB 全链路与恢复后 Home 归属已在 §39.7 通过。

### 39.6 恢复后重新核定 Home 归属（2026-11-22）

问题：samba_fs 的归属记录（Home 的 claim、公共目录根与用途目录、准备中的暂存目录）绑定设备号和 inode。恢复会重建这些目录和子卷，设备号随之改变，Provider 会拒绝恢复后的每个 Home。

实现：samba_fs 新增 `RebindRestored`，在 Provider 自己的锁下逐个重新打开记录的路径（不跟随链接、只在 userdata 根之下），Home 必须仍是目录且属主是记录的账号（准备中时允许 root），核对通过才更新设备号和 inode；暂存目录没恢复回来的待办被删除；身份、账号、名称和授权字段一律不改。Core 的快照恢复和备份恢复在数据与 userdata 放回之后调用它（仅当存在 samba_fs 归属记录）；失败时恢复命令报错并说明原因。用量上限在读取时由 Core 自动补写（§39.5），因此 R-037 的“恢复后上限仍生效”由“恢复 → 归属重新核定 → 读取补写”完成。

nans 私有 loop 镜像实测 FILEACCESS-T-034 `TestRebindRestoredHomeOwnershipNative`：模拟恢复（快照、删除、占用旧设备号后再快照回来）使设备号改变；属主被改的 Home 导致整次重新核定失败且记录不变；属主恢复后只更新被恢复的 Home，未变的 Home 不改写；第二次执行没有变化。首轮发现 Btrfs 会把释放的设备号分给下一个子卷，原测试的模拟未改变设备号，已调整。

~~仍未验证：真实 Samba 下恢复后经 SMB 重新登录本人 Home~~：已在 §39.7 全链路通过。

### 39.7 Home 用量全链路（FILEACCESS-T-035，2026-11-22）

环境：nans 上一次性 Debian 13 QEMU VM（内核 `6.12.107+deb13-cloud-amd64`，4 vCPU、6 GiB，新建 qcow2 覆盖层），用户态 NAT 只出站、仅回环 SSH，无共享目录、TAP 或宿主 Docker；VM 联网经用户同意，只用于 apt 与构建依赖。VM 内独立 Docker 运行固定 Samba AD 镜像新建测试域，samba_fs 镜像按当前 Dockerfile 在 VM 内构建，工作区是 VM 内的 loop Btrfs，hostd 由真实 systemd 运行。不触碰 windy 环境与 nans 现有服务。

基线：HEAD `b3f4a806` 加未提交工作树。被测输入（`inputs.tar` SHA-256 `3a389923…286e3b`）：`runner.test` `fccf8ba6…4629`、`anas-hostd` `a38cc5cd…35cb`（含当前 `BindPaths=` 写法）、samba_fs 镜像 tar `932f7a4f…4c2b`、镜像 ID `sha256:940cd8a22e30e5720da81c38438b3137817e65ebd162553a3548a06b696e046d`。二进制与镜像均晚于对应源码的最后修改。

结果：第 5 次运行通过（`TestHomeQuotaInstalledFullChain` 46.14s，`result.json` passed=true）。依次通过的检查点：

| 检查点 | 内容 |
| --- | --- |
| 公共目录子卷与 `vfs_btrfs` | 镜像原始入口初始化时建成公共目录子卷，smb.conf 加载 `btrfs` |
| SMB 首登 Home 子卷 | alice 首次 SMB 登录写入后 Home 是子卷，归属记录完整 |
| hostd 配额开关 | Core 限额服务经真实任务队列与 systemd hostd 先关闭再开启配额并等待统计 |
| SMB 写满 | 16 MiB 上限下经 SMB 写入被拒绝（已用 16662528），低于用量的新上限被拒绝 |
| 公共目录上限 | 设置后经 SMB 写入公共目录成功 |
| 关闭/开启 | 关闭后写入不受限；再开启后读取用量时上限自动写回 |
| 恢复 | 停止成员、逐个捕获嵌套子卷、修改文件后恢复，Provider 重新核定归属，重启成员后 SMB 读回备份时刻内容且上限生效 |

前 4 次运行暴露并已修复的缺陷：

1. samba_fs Dockerfile 未复制共享源码 `internal/runtimequota`，镜像无法构建；已补 `COPY`，并在 `.github/images.json` 的 `shared_paths` 登记。
2. hostd 的 systemd 沙箱把 userdata 根以只读方式绑定，配额 ioctl 返回 EROFS；改为 `BindPaths=`（可写），工作区仍只读。**这放宽了 hostd 对 userdata 的写权限**，见宿主动作通道文档。
3. 测试写出的 hostd v3 策略文件权限不是 0600，hostd 拒绝加载；测试已修正（产品行为正确）。
4. VM 内下载 buildx 多次 TLS 中断；改为宿主下载并按校验和随输入带入。

未覆盖：门户界面（修改上限、显示用量、开关）、Module 写入写满、跨子卷快速复制与计入目标（R-036）、非 Btrfs 宿主（R-031 后半、R-035、R-038 后半）、公共目录恢复后的上限。除门户界面外均已在 §39.8 补测通过。

证据（不入 Git）：nans `~/anas-home-quota-UXCulpfr/reports/`（`guest.log` SHA-256 `5f7a950a…fa8faa`、`result.json`、`lab.json`、serial/qemu/apt/docker 日志）；前 4 次失败运行的日志在同级 `6UmsAVfZ`、`c4KBT92Q`、`QIdV2xnh`；可复用输入在 `~/anas-home-quota-s4RNbgHP/in`（约 774 MiB），驱动为 `test-env/fixtures/home-quota/run.py`，启动脚本 `~/anas-home-quota-start.sh`。VM 磁盘、种子与密钥已删除。

### 39.8 全链路补充：Module 写入、服务器端复制、恢复后公共目录与非 Btrfs（2026-11-22）

用户要求继续测试 §39.7 未覆盖项。FILEACCESS-T-035 增加以下检查，在同一种一次性 VM 中运行（第 6 次，首次即通过，`TestHomeQuotaInstalledFullChain` 65.54s）。环境同 §39.7，另在 VM 内加一个 2 GiB loop ext4 工作区并安装 `cifs-utils`。

基线：HEAD `b3f4a806` 加未提交工作树。`runner.test` `042d7ee1…ebf9`、`anas-hostd` `10dc3e44…3839`（同一 ldflags 本地交叉构建），samba_fs 镜像未变（`sha256:940cd8a2…046d`，其源码自 §39.7 起未改），`inputs.tar` `2870e0dc…5e41`。

| 检查点 | 结果 |
| --- | --- |
| 安装提示（R-035） | 按 `anas init` 的 `createWorkspace` 流程：Btrfs 上提示 `home_limits_need_quota`；ext4 上提示 `workspace_not_btrfs` 并说明不提供 Home 用量限制。测试内调用同一函数，未运行 CLI 二进制 |
| Module 写入（R-033） | 以 alice 的 UID（11103）运行无网络容器，经绑定 Home 写入 32 MiB 返回 `Disk quota exceeded`，已有文件不变 |
| 服务器端复制（R-036） | 内核 SMB 客户端分别挂载 Home 与 Share，`cp` 从 Home 复制 4 MiB 到 Share：数据块全部共享（total=4194304、exclusive=0），内容一致，公共目录用量增加至少 4 MiB；同共享内复制也全部共享 |
| 恢复后公共目录（R-037） | 恢复后公共目录 64 MiB 上限由 Core 读取时写回并生效，文件内容恢复 |
| 非 Btrfs（R-031、R-038，及 R-034 的 Core 部分） | ext4 工作区上第二个真实 samba_fs 成员入域，SMB 首登建 Home；Home 与公共目录是普通目录，Home/Share 均不加载 `vfs_btrfs`；Core 读取用量报告不支持（不是无限），设上限与开启开关均返回不支持 |

仍未验收：门户界面（修改上限、显示用量、开关、非 Btrfs 不显示开关），需要 anasd、门户与登录的完整部署；实际 Module（如 Gopeed）写满未逐个运行。

证据（不入 Git）：nans `~/anas-home-quota-WOE4BSaU/reports/`（`guest.log` SHA-256 `d639d447…52bf`、`result.json` passed=true、serial/qemu/apt/docker 日志）。VM 磁盘、种子与密钥已删除，运行目录中的输入副本已删，可复用输入仍在 `~/anas-home-quota-s4RNbgHP/in`。

### 39.9 门户界面验收（FILEACCESS-T-036，2026-11-23）

用户要求“做门户验收”。在 nans 的一次性 QEMU VM（用户态 NAT 只出站、仅回环 SSH、8 GiB、20 GiB 第二块盘为 Btrfs 工作区）中做真实安装：本地构建发布包 `0.0.0-native.20261122.1`（commit `b3f4a806` 加未提交工作树，归档 `23d87840…7860`）经 `install.sh` 安装 anasd 与 hostd；工作区 `quota.test`（lego 内部 CA），部署 traefik、lego、samba_dc、samba_fs、postgres、Casdoor、门户，全部由当前工作树构建。门户经 Casdoor 真实登录，由 Debian Chromium 加 playwright-core 驱动。

最终运行 40 项检查全部通过（`PORTAL_USAGE_LIMITS_PASSED`）：初始关闭时显示“不可用”与开启说明、无表单、提交被拒绝；开启后设 Home 0.2 GB 即内核上限，写 160 MiB 成功且页面用量等于内核统计；0.1 GB 低于用量被页面拒绝、上限不变；300 MiB 写入返回空间不足；公共目录 0.2 GB 生效；alice 在账户页看到本人上限与用量、无表单，调用 3 个管理写接口和 3 个读接口都是 403 且无变化；关闭取消不变、确认后配额关闭且写入不再受限；再次开启后两个上限在页面和内核恢复并再次执行；本轮门户审计为 4 次上限意图与结果（2 次拒绝）、3 次开关结果。

验收中发现并修复的缺陷：

1. samba_fs 钩子写出 `ANAS_FILE_ACCESS_LOCAL_POSIX_ROOT` 但 `module.yml` 未在 `exports` 声明，Core 拒绝整次部署。已声明并重新生成 Module 文档。
2. 门户镜像代码引用 `internal/serviceauth`，但其 Dockerfile 和 `.github/images.json` 没有放入该目录，门户无法构建。已补上。
3. 新域上 samba_fs 永远无法启动：Samba 4.23.6 的 `samba-tool dns query` 对“记录不存在”返回 255，注册脚本只接受 1，还把 255 归为信号。已同时接受 1 与 255（仍要求错误内容是记录不存在），255 不再算信号；FILEACCESS-T-029 增加 255 用例。
4. samba_fs 的 LDAPS 身份查询要信任内部 CA，但 compose 没挂载证书目录，SMB 打开 Home 时报 `NT_STATUS_UNSUCCESSFUL`（实际错误是 LDAPS 连接失败）。已消费 `ANAS_TLS_CERTS_DIR` 并只读挂到 `/certs`。
5. 安装器把 anasd 的 `ReadWritePaths` 收窄到 console 目录，与打包单元和文档中默认可写 `/var/lib/anas` 不符，开启服务 API 后 anasd 因无法创建 `/var/lib/anas/service-clients` 退出。安装器改为保留 `/var/lib/anas`，console 目录在其外时再追加；`scripts/ci/install-test.sh` 通过。
6. anasd 路由层按路径中的 `{application}` 作为服务授权资源，用量上限路由没有该参数，所有调用 403。改为这两个路由固定使用资源 `userdata`，新增路由测试（去掉修复时失败）。
7. 门户“磁盘用量限制”卡片的状态标签复用了“账号状态”。新增八种语言的 `quotaStatus`。

部署时补的操作员步骤（非缺陷，已写入使用指南“每个用户 Home 的磁盘用量上限”）：hostd 需安装 `anas-hostd --runtime-write-profile` 生成的 drop-in，否则开关报只读文件系统；anasd 与门户的服务 API 配置。测试环境另在 AD DNS 中加了 `anas.quota.test`，真实部署由公共 DNS 提供。

与本功能无关、未处理的现象：postgres 的 adminer 关闭时，Core 构建前保留镜像仍要求 adminer 镜像存在（`capture inactive image`，代码已在 HEAD），本次先拉取镜像绕过；`internal/api/httpapi` 另有 3 项失败属于未提交的邮件路由（OpenAPI、中文错误文案、路由数）。一次早期运行中门户开启请求被拒且 Core 未收到调用，之后未复现，原因未查明。

测试脚本自身的修正：只改 hash 不会重新加载页面，改为显式重载；本人用量在账户页；Btrfs 在事务提交时才更新 qgroup，写入后执行 `btrfs filesystem sync`；上限粒度为 0.1 GB，改为 0.2 GB 后用 0.1 GB 测低于用量。

基线：anasd `6eb150e9…84b5`（同版本号与 ldflags 本地构建，含修复 6），门户与 samba_fs 镜像由当前工作树在 VM 内构建；脚本 `portal-usage-limits.mjs` `130dc94c…df79`、宿主检查 `portal-host.py` `9d9350fc…8237`。

仍未验收：非 Btrfs 宿主上门户显示“不支持”且不显示开关（R-034、R-038 的这一部分），需要在 ext4 工作区上另做一次完整部署。

待办（用户 2026-11-23 决定本轮不做，之后补测）：在一次性 VM 的 ext4 工作区完整部署 Core、anasd、samba_fs、Casdoor 与门户，用浏览器确认本人和管理员看到“不支持”（不是“不限”）、页面没有用量限制开关。补测通过前 M6 不算完成，R-034、R-038 保持部分通过。

证据（不入 Git）：nans `~/anas-portal-quota-gKYlncqM/reports/portal-usage-limits.json`（SHA-256 `0a461aa9…eb76`，passed=true，40/40）。


### 2026-12-20 实例恢复后的目录归属

FILEACCESS-R-003、015 的 FILEACCESS-T-017 分项在 nans.lan 独立临时目录验证。普通准备拒绝旧编号，恢复核验拒绝错误账号和状态目录权限变化，正确归属可重复更新，临时通信目录可单独重建。仅覆盖该项的三个 Linux 测试，未重跑完整矩阵。测试程序摘要与联合验收基线见 [Gopeed 计划 §72.18](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。

### 2026-12-21 实例查询本人 Home 用量

Core 只读查询沿用 Home 登记和 hostd 的实际目录核验。未开启配额、统计缺失或正在重扫时不报告零用量或无限额。目标来自当前实例登记，浏览器不能指定目录。FILEACCESS-R-003、015 相关联合验收基线见 [Gopeed 计划 §72.19](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。

第 104 轮定位到私人目录从受控父目录重命名到 Btrfs 子卷失败。仅在 Btrfs 新建私人用途目录时，以已核验用户身份在 Home 描述符下创建，沿用已有目录验证。第 106 轮 FILEACCESS-R-011、015、031 的 Home 分项在 nans.lan 通过，含实际登录下载和 FILEACCESS-T-011 的 9 项 Linux 目录测试。FILEACCESS-R-037 登记式复制未通过。详见 [Gopeed 计划 §72.19](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。

FILEACCESS-R-037 第 112、113 轮在 nans.lan 通过独立共享子卷的目录准备与授权更新，恢复暂存超出原上限。复制已改为保留文件系统报告的空洞。第 115 轮 FILEACCESS-T-011 并发创建 Home 和个人目录时目录权限核验失败。根目录时间戳变化时只允许在同一对象上完整重查一次。证据和重测见 [Gopeed 计划 §72.20](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。

2026-12-21 nans.lan 第 116 轮 FILEACCESS-R-037 的 Gopeed 登记式复制分项通过。空目标恢复两份 Home 和一个共享子卷后，上限分别保持 256、320 和 192 MiB。两位用户的旧会话均被拒绝，重新准入后 HTTP 续传通过。证据及限制见 [Gopeed 计划 §72.20](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。

2026-12-21 FILEACCESS-R-008 增加独立的 reconcile_home 操作。在已确认的每用户开通路径核对原登记后可改名，普通 ensure、SMB 和未知旧目录继续拒绝。新增 TestReconcileHome 覆盖目标冲突、身份或对象变化以及移动前后中断。待验证 Linux 实机和域账号变化。

第 158 轮 FILEACCESS-R-008 Linux 子项通过。在 nans.lan 隔离客户机执行 TestReconcileHome 的 12 个场景，核对正常改名、移动前后中断、目标占用或链接、原对象替换、域或账号 SID、GID、UID、永久身份变化和无记录移动。程序 SHA-256 f0917c34e9b96fb291b2c92edadfa46042546b5b4f9a69c455f2d062da389618。域改名实际访问 503，详见 Gopeed 计划 §72.24，不能关闭整项。

第 161 轮 CyOWIHB9，FILEACCESS-R-008 真实 AD 改名、复用旧登录名和未知目录冲突分项通过。身份核验期间不手动清理缓存，首次 Winbind 名称与 UID 核对一致等候 273494 毫秒。归属、任务和文件证据见 Gopeed 计划 §72.25。未据此签署重建域等其余场景。

第 162 轮 ABAh3Bre，FILEACCESS-R-008 联合改名复测在名称核验成功后出现 503，未确定目录移动阶段。保留第 161 轮历史通过记录，重新核验，见 Gopeed 计划 §72.26。

第 164 轮 gf6i1OSK 在恢复后续期时失败，未进入改名。第 168 轮 L9pYErzH 的诊断程序通过 FILEACCESS-R-008 两人改名和新账号隔离分项，保留正式程序复测，见 Gopeed 计划 §72.26。

第 170 轮 yN5xUAOS，使用未插桩程序复测。FILEACCESS-R-008 两人改名、同名新账号隔离与目录冲突恢复分项通过。保留早期间歇性 503 待查，证据见 Gopeed 计划 §72.27。

第 174 轮 QfBVjTts 在新制品上复验 FILEACCESS-R-008，改名后原任务和文件保持，同名新账号未继承。第 176、177 轮 mICwejC3、ixpKiZJn 的四种共享组合、HTTP 和 BT 文件及断点续传结果见 Gopeed 计划 §72.28，未覆盖卸载留存。

2026-12-22，FILEACCESS-T-005，第 202 轮复现 Compose 交互输入未关闭导致环境变量请求阻塞。仅对该执行方式增加 --interactive=false，保留助手双输入拒绝、超时和写入失败处理。第 204 轮保持父进程输入管道打开时 72 次调用通过，第 205 轮真实发布与恢复后文件访问通过。第 164、189 轮历史原因无法追溯确认。基线和证据见 Gopeed 计划 §72.33。

FILEACCESS-R-037，第 210 轮 HKVgjuZb 在两个 Btrfs 测试盘之间完成登记式备份恢复，核验两人的 Home 与共享目录上限分别为 256、320、192 MiB，三份下载的访问控制列表均非空，重新准入后原任务继续下载。第 206 轮缺少测试盘、第 208 轮浏览器失败均未进入恢复，详见 Gopeed 计划 §72.33。

2026-12-22，第 216、217 轮使用 torrent v1.66.2 复测四种共享权限与多文件断点续传，通过 24 份文件核验。第 218 轮移除模块保留个人及共享文件和权限。FILEACCESS-R-037 第 219 轮复验两份 Home 和共享目录配额恢复及非零 Range 续传。制品与原始证据位置见 Gopeed 计划 §72.35。
