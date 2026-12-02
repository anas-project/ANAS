---
doc_type: requirement
status: current
created: 2026-11-07
updated: 2026-11-22
---

# userdata 统一文件接入要求

用户于 2026-11-07 确认建设可供后续 Module 复用的文件接入层，由平台统一处理可信文件身份、用途目录和权限；Samba FS 是首个 Provider，基础权限准备可由受限 root 容器执行，hostd 不作为基本文件接入的必需依赖。本要求只定义已确认范围，文档不代表实现或验收完成。

架构见[统一文件接入层](../../docs/architecture/userdata-file-access.md)，实施和结果见[配套计划](../plans/userdata-file-access.md)。本矩阵是规范来源，正文是解释；两者冲突以矩阵为准。需求编号永久稳定，不随阶段或实现文件调整。

## 1. 来源与范围

本主题把以下已有决定整理为跨 Module 的可验证要求，不新增一套人员或文件系统：

- 用户同意的职责分工：统一声明与资源生命周期、Samba FS 身份/目录 Provider、ANAS 实际运行身份和挂载、窄范围一次性准备任务。
- [Samba FS 文件接入规范](../../docs/developer/samba-fs-file-access.md) D1—D3：合适 Module 优先 Home/Share、公共写入者共同编辑/覆盖/删除、首期只支持已验证基础权限。
- [目录身份键](directory-identity-key.md)、[目录事件](directory-event-subscription.md)及[Module 开发规范](../../docs/developer/module-development.md)的稳定身份、事件撤权与持久数据归属要求。
- [Gopeed 正式要求](../../modules/gopeed/dev-docs/requirements/gopeed-module.md)中已经确认的每用户实例、文件边界、正数硬配额、保留文件及恢复判据；Gopeed 的网络限速、登录和空闲停止仍由该矩阵负责。

只接入不依赖应用数据库也能独立使用的普通用户文件。数据库、任务状态、索引、token、私有日志和 IPC 沿用各自受管路径。此处不迁移已发布 Module 的应用资产，不把 Maildir、S3 受管后端、Immich 受管图库等当作普通共享文件。

## 2. 接口语义

首期接口为 `file_access/local_posix`，复用 Contract / Provider / Resource，不新增常驻服务。`ensure` 负责建立或复核访问，`inspect` 反映实际有效性，`revoke` 撤销真实访问但不删用户文件。Contract schema 与只读身份观察候选见[Contract 源文档](../../contracts/file_access/README.md)；完整运行接线尚未实现，本页不提供目前无法执行的生产 manifest 配置示例。

Module 提供受信主体引用、用途及访问需求，不提供任意 UID/宿主路径/命令。Samba FS 解析真实身份和目录；Core 校验并冻结到受管服务；应用直接使用准确 bind mount 进行 IO。普通文件 IO 不查询 LDAP/Docker，也不通过统一文件正文代理。

初期验证普通 rootful 且没有 UID 重映射的部署。其他模式只有在证明宿主有效身份一致后才能声明支持；不能通过开放 Home、共享 root 写入或自动回退 SMB 降级通过。

## 3. Home 的统一按需准备

初始化默认只准备 Home/Share 根。SMB 需要本人 Home，或 Consumer 申请获准用途时，都调用 Samba FS Provider 的同一 `ensure` 准备入口；身份核验、Home 归属检查和幂等创建逻辑不得由各 Module 分别实现。前置条件是 AD、唯一 anchor 和实际 Winbind 映射可验证；已有目录仍须核实归属，Consumer 不能要求用户先经 SMB 登录才能开通。

全量预建 Home 只作为管理员明确选择后的可选策略，**默认按需，且不将全员预建作为本期完成条件**。可选预建同样在就绪后复用统一入口，Downloads/Documents/Media 始终只按获准用途创建。受管理人员应在 People 范围内，不能只用 `objectClass=user` 包含计算机、服务或系统账号。Home 存在不授予任何应用文件访问、Module 准入或公共写权限，也不表示已开通应用实例。

事件用于重新查询权威状态，不能直接相信事件中的 UID/权限字段。已有事件的 Rename/Move 覆盖缺口必须在相关运行撤权验收前解决；启动、缺口恢复和按需复核不替代已承诺的事件处理，也不新增长期按秒扫描。

## 3a. Home 与公共目录的用量上限（2026-11-22 确认）

用户确认：不单独限制某个 Module 的目录（如 Downloads），而由 Core 统一限制每个用户 Home 的总用量。

- **btrfs：** 每个用户 Home 和公共目录（Share）各建成一个子卷，用量上限由 Core 保存，管理员在门户里修改，由宿主动作写入 btrfs 配额。用量限制默认关闭，管理员可在门户开启或关闭（关闭即 `btrfs quota disable`，2026-11-22 用户确认）。Samba 启用 `vfs_btrfs`，让跨子卷的服务器端复制使用快速复制。文件从个人目录移到公共目录后，计入公共目录的用量。
- **非 btrfs：** 不提供用量限制，安装时提示管理员；用户和管理员看到的是“不支持”，不是“无限”。
- **不兼容旧布局：** 项目尚未发布，Home 在创建时就建成子卷，不迁移已有的普通目录。

## 4. 需求矩阵

| ID | 要求 | 验证方式 |
| --- | --- | --- |
| FILEACCESS-R-001 | 统一文件能力必须复用既有 Contract / Provider / Resource 生命周期，提供 `ensure`、`inspect`、`revoke` 的统一语义；Consumer 不依赖 Samba 专属执行命令 | 契约 |
| FILEACCESS-R-002 | 文件申请只接受受信 Consumer/Resource/服务、稳定主体、获准用途和访问方式；拒绝普通调用者自报 UID、任意宿主路径、容器或命令 | 契约 |
| FILEACCESS-R-003 | Home/Share 只承载符合规范的独立用户文件，应用数据库、状态、凭据与 IPC 必须保留在相应受管目录 | 契约 |
| FILEACCESS-R-004 | 获准文件字节由应用直接通过受限本地挂载读写，不以新常驻文件服务、逐 IO 目录查询或正文代理为基础依赖 | e2e |
| FILEACCESS-R-005 | Samba FS 必须作为首个权威文件身份 Provider，沿用 AD/Winbind 及现有 idmap；Consumer 不另分配 UID/GID、同步人员数据库或自行按 RID 推算 | 契约 |
| FILEACCESS-R-006 | Provider 必须唯一核验稳定 anchor、域 SID、账号 SID、账号状态以及实际 UID、主 GID 和必要附加组；缺失、冲突或不可验证时拒绝授权 | e2e |
| FILEACCESS-R-007 | Samba FS、准备任务和 Consumer 必须使用一致的宿主有效文件身份；未验证的 rootless/userns 映射组合拒绝接入，不能仅比较容器内数字 | e2e |
| FILEACCESS-R-008 | 现有 Home 与用途目录必须按稳定身份核验归属；改名、同名重建、域重建和恢复缺少证据时不得按名字或相同 UID 接管旧资产 | e2e |
| FILEACCESS-R-009 | 解析、权限准备和挂载时必须限制到准确授权目录，并拒绝越界符号链接、路径替换及检查后使用的逃逸；不把全 Home/Samba 根挂给普通用户实例 | e2e |
| FILEACCESS-R-010 | 默认初始化只准备 Home/Share 根，个人 Home 和用途目录按获准需要幂等准备；全员 Home 预建须另行明确选择，未使用的用途目录不预建，重复执行不递归改写已有内容的 owner/mode/ACL | e2e |
| FILEACCESS-R-011 | 新建私人用途目录默认 `0700`、普通私人文件默认 `0600`，归真实本人文件身份；Consumer 必须验证实际创建行为，不能放宽 Home 解决访问失败 | e2e |
| FILEACCESS-R-012 | 公共访问必须同时遵守用途授权、共享级上限、真实 UID/组/ACL 和挂载 RO 限制，并满足 Samba FS 规范的四种共享/访客组合 | e2e |
| FILEACCESS-R-013 | 公共新文件必须保持规范的共同写入语义，获准写入者能编辑、覆盖、改名和删除他人公共文件；验证创建 mode、ACL mask、chmod 与跨目录移入的影响 | e2e |
| FILEACCESS-R-014 | 本地接入必须实查并只接受已验证的基础 POSIX/default ACL 模式；不支持或无法核验的 Windows ACL 拒绝，不放宽旧 ACL 或自动降级到 SMB | e2e |
| FILEACCESS-R-015 | Provider 结果必须经受信资源调用核验并绑定 deployment、Consumer、Resource、主体和服务，冻结准确身份、source/target 及访问上限；Module 自写结果不能直接授予权限 | 契约 |
| FILEACCESS-R-016 | 运行时必须在启动/恢复放行前核验实际服务的非 root UID/GID/必要组及准确挂载与冻结绑定一致，不能只生成正确的配置文本 | e2e |
| FILEACCESS-R-017 | 基础目录权限准备必须可在经过验证的最小权限 rootful 容器中完成，应用保持已核验的非 root 文件身份；不以 hostd 或 privileged 作为基础文件接入的必需条件 | e2e |
| FILEACCESS-R-018 | 应用自有 state/config/IPC 权限准备必须复用平台推导窄路径的一次性任务及既有执行生命周期，不向 Samba FS 暴露整个 DATA_PATH 或提供任意路径改属主接口 | e2e |
| FILEACCESS-R-019 | 跨 UID 应用状态、只读配置和 IPC 必须只赋予对应引擎/控制面所需访问，并验证 socket 重建后的权限；不得把 token/socket 放入 userdata 或以全组/world 开放替代准确授权 | e2e |
| FILEACCESS-R-020 | 身份查询、目录准备、权限或实际运行校验失败时，不得发布有效绑定，也不得启动或放行依赖该绑定的消费者，包括只读与读写访问；幂等重试不得复用失效证明或默默降级访问 | e2e |
| FILEACCESS-R-021 | 账号、组、共享模式和路径身份的相关变更必须通过既有配置/目录事件生命周期使受影响绑定失效并阻止旧授权重新启动，不新增长期全量权限轮询 | e2e |
| FILEACCESS-R-022 | `revoke` 和权限收紧必须停止或重建受影响实际进程/挂载，确认失效授权对应的旧访问已撤除才报告完成；完全撤销包含只读访问，RW 收紧为 RO 不得残留旧写权限；只改记录不得算撤权成功 | e2e |
| FILEACCESS-R-023 | 撤权、取消开通、停用或卸载必须保留用户个人及公共文件，不按当前用户名重新认领或清理历史资产 | e2e |
| FILEACCESS-R-024 | SMB 需要本人 Home 与 Consumer 申请用途必须调用 Provider 同一 `ensure` 准备逻辑，在 AD、唯一 anchor 和实际 Winbind 映射就绪后核验创建；不由各 Module 分别创建 Home，Home 存在不授予应用访问或公共写权限 | e2e |
| FILEACCESS-R-025 | 目录事件消费必须在中断、轮转和序列缺口后重新核验受影响授权，覆盖人员改名/移出范围所需的事件语义；未完成处理不得提交成功状态或继续承诺旧授权有效 | e2e |
| FILEACCESS-R-026 | 硬配额作为明确报告的可选能力；Consumer 请求正数硬上限而后端不能对准确目标执行时必须拒绝对应写入，不能改为 0、把个人额度套公共路径或自动转换既有目录 | e2e |
| FILEACCESS-R-027 | 备份必须证明真实个人/公共源路径、owner/ACL、身份映射、资源绑定和必要应用状态的覆盖，不能仅因路径位于 userdata 下就宣称已备份 | e2e |
| FILEACCESS-R-028 | 恢复必须先关闭消费者访问，重新核验身份、路径、权限及所需能力后放行；缺少归属/权限证据时保持关闭 | e2e |
| FILEACCESS-R-029 | Gopeed 必须作为首个实际 Consumer 复用统一绑定和准备流程，直接接入获准 Home/Share Downloads；不再用旧 private registry 代替 Samba 授权或新增未发布布局的迁移链 | e2e |
| FILEACCESS-R-030 | 不含 Gopeed 产品分支的隔离 Consumer 夹具必须能通过同一声明/生命周期完成获准读写及撤权，证明后续 Module 可复用；不为该证明新增常驻产品 Module | e2e |
| FILEACCESS-R-031 | 在 btrfs 上，Samba Provider 创建的每个用户 Home 和公共目录必须是独立子卷；非 btrfs 宿主保持普通目录 | 单元 + e2e |
| FILEACCESS-R-032 | Home 和公共目录的用量上限由 Core 保存，只有管理员能在门户修改；写入失败、降到已用量以下或宿主不支持时明确拒绝，不谎报已生效 | 单元 + e2e |
| FILEACCESS-R-033 | 上限由内核强制：经 SMB 与各 Module 的写入超过上限时都返回空间不足，不破坏已有文件和他人数据 | e2e |
| FILEACCESS-R-034 | 门户向本人和管理员显示 Home 已用量与上限；非 btrfs 宿主显示不支持，不显示成无限 | e2e |
| FILEACCESS-R-035 | 磁盘不是 btrfs 时，安装过程提示管理员“不提供用量限制” | 单元 + e2e |
| FILEACCESS-R-036 | 在 btrfs 上，samba_fs 启用 `vfs_btrfs`；跨子卷的服务器端复制（如 Home 到 Share）使用快速复制，并按目标目录计入用量 | e2e |
| FILEACCESS-R-037 | 备份与恢复按子卷逐个保留 Home 和公共目录的数据与上限，恢复后上限仍生效 | e2e |
| FILEACCESS-R-038 | 管理员可在门户开启或关闭用量限制：开启即开启 Btrfs 配额统计，关闭即 `btrfs quota disable`；关闭时 Core 保留已设定的上限，再次开启后自动重新生效；非 Btrfs 不提供开关 | 单元 + e2e |

## 5. 验收边界

运行验收使用新隔离目录与运行时，至少覆盖两普通人员、公共写入者、四种共享组合、错误身份/路径、实际 group 与挂载撤销、IPC 重建和恢复失败关闭。验证不会在现有业务目录执行 chown/chmod 或破坏性试验。

Gopeed 的登录、按需启停、下载协议、网络共享限速、低水位及硬配额完整判据仍在 GPD 矩阵；统一层通过不代表 Gopeed 全部通过，反之也不能以 Gopeed 私有实现替代本主题的可复用验证。全员 Home 预建、任意 Windows ACL、未验证 userns 后端和新文件协议不作为本期完成条件。结果按 ID 记录在计划，不能用文档门禁代替运行验收。
