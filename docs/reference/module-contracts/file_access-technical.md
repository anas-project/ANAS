> 本页由 Contract 技术文档生成，请勿直接编辑。

# file_access 技术说明

Core 调用文件授权提供方的 `compose_exec` 操作时，仅通过环境变量 `ANAS_FILE_ACCESS_REQUEST` 传递请求。使用 `--no-TTY --interactive=false` 关闭终端和标准输入转发，避免提供方检查第二份输入时等待管道关闭。提供方仍拒绝同时收到两份请求，复核超时仍拒绝启动。

每用户实例改名时，Samba 的 `inspect_identity` 可在身份解析结果中返回 `home_label`。Core 从已核验的个人挂载发现登录名变化，核对永久身份、域和账号 SID、UID/GID、容器来源与配置，停机后再核验授权。只有独立操作 `reconcile_home` 能移动原 Home。目标来自目录服务，调用方不能指定路径。Samba 在锁内核对目录对象、权限与归属登记，先持久登记目标，再以禁止覆盖的方式改名，同步父目录并复核原对象。中断后只按原记录重试。普通 SMB 登录、目录准备、查询和恢复均不能接管待处理的 Home。已有实例在 visit 或 activity 核验发现挂载失效时也会检查改名，普通策略读取不移动目录。Core 复用原编号和令牌，重新准备挂载并核验新容器。

`inspect_application` 的查询类型 `anas.platform-administrator/v1` 只接受当前域 Role 组织单元下的平台管理员安全组。应用组和 APP_all 均不能通过。结果必须回显原始查询和类型，不能复用普通应用授权结果。该查询不发放文件权限。

可选操作 `inspect_identity` 在目录尚不存在时只读核验人员身份和应用准入。v7 每用户文件模板要求提供方通过 `compose_exec` 提供此操作、`ensure` 和 `inspect`。预检只接受身份解析阶段的结果。Core 在准备目录时复核身份，创建容器前重新核对实际目录。

对每用户模板，Core 设置 `context.require_application_group`。Samba FS 比对账号当前 `tokenGroups` 与本域应用组（含嵌套的 `APP_all`）或 Role 组织单元下的平台管理员组 SID。文件仍按本人身份授权。查询失败时拒绝访问。账号删除后仍可撤权。

> 状态：`partial`。个人目录准备、SMB 适配、Core 运行投影和 Gopeed Hook 已有候选实现与隔离 Linux 子集验证；完整安装、共享目录、事件撤权、恢复和 Gopeed 宿主门禁仍未整体验收。返回[Contract 概览](./file_access.md)。

## 1. 权威身份与准备

公共 `Spec/Request/Result` 继续使用 `anas.file-access/v1`，封闭字段、64 KiB 上限、严格数字/未知/重复/null 校验均保留。Context 绑定 deployment、Consumer、Resource、Provider 与 binding_version，规范摘要绑定实际用途。Samba 通过唯一 anchor 查询受管理人员、域/账号 SID 和账号状态，再核对 Winbind 实际 UID/GID/组，准备前后重新核验，不由 Consumer 分配身份。

Samba 查询使用 critical domain-scope control 保持域内唯一性，避免正常命名上下文转介被误判；未支持控制或异常转介仍拒绝。Winbind 本人 SID 的 GID 自映射经往返核验后不列为附加组，其余组必须由 AD tokenGroups/主组和 Winbind 共同确认，不放宽未知组或复制人员数据库。

`DirectoryPreparer` 对打开的目录 fd 检查真实设备/inode、owner、mode、POSIX ACL 和已知 Samba/Windows 元数据。HomeClaim 保存在 `/var/lib/samba/anas-file-access`，与 userdata 分离。按需创建先写 pending 记录、再交付权限；用途目录从受保护暂存区无覆盖发布。普通准备时，未知旧 Home、换名、同名新账号和不完整恢复不能自动认领。

`[Home]` 使用原生 `anas_home` VFS 连接扩展，不再使用 `%U/%u/%D`、`valid users = %U` 或 root-preexec shell。模板只有 root 控制的 `/userdata/Home` 入口；扩展直接读取已认证会话的原始账号、域、SID、Unix UID/GID，以有长度边界的二进制请求调用固定 root-owned CLI 的 `ensure-smb-session`。SID/UID/GID 必须与当前 AD/Winbind 解析一致，准备前后都复核；然后才把连接路径设为准确本人 Home。未通过时不回退到父目录、旧 shell 或同名替代目录。

适配器通过固定可执行文件的已核验 fd 调用，不构造 shell 命令；请求上限2048字节、响应上限1024字节，整体35秒截止，取消或异常退出时回收该子进程。helper只返回已核验的本地Home路径及目录对象；原生侧再次以openat2拒绝链接/跨挂载并核对UID/GID、0700、device/inode。连接禁止guest、force-user和管理身份提权。旧Home没有可信记录仍失败，不自动导入、递归改权限或搬迁。

原生扩展针对固定 Ubuntu Samba `2:4.23.6+dfsg-1ubuntu2.2` 和 SHA-256 固定的官方4.23.6源码编译，使用真实头文件，不复制私有结构体偏移。模块加载还检查完整运行版本字符串及 VFS 接口版本；升级 Samba 时必须同时重建与验证该扩展。编译器/开发包只存在于 Docker build stage，最终镜像只增加 `.so`，不增加常驻服务、用户数据库或后台权限扫描。Module revision 已升至 `4.23.6-r8`，不能使用缺少扩展的旧镜像代替。

## 2. Consumer 声明与 v5 冻结

`runtime.file_access_file` 指向 `anas.file-access-declaration/v1`。每个实例声明 `id/service/ipc_targets/resources`；每个资源仅含 `id/spec`。稳定主体属于 Spec，服务和实例使用不透明 ID。Core 将其与 `ManagedInstances`、Provider 绑定及准确 Resource 集合交叉验证，冻结至 `anas.deployment/v5`，不接受旧 v4 或另一实例/Provider 的资源。

声明不得同时使用 `private_files_file`。Base Compose 的应用无额外 capabilities、userns、继承挂载或未核验的外部 include，根只读、no-new-privileges、cap_drop ALL，镜像健康检查禁用以免在入口核验前触发 IO。应用入口必须先运行 `/file-access-guard`，UID 的渲染占位值不是可用权限。

## 3. 平台运行投影

Provider 就绪后，Core 确认已登记实例停止，调用 ensure 并取得 prepared。仅 Core 生成 `anas.file-access-runtime/v1` 的 RuntimeSet，约束同服务所有绑定的身份一致及 targets 不重叠。伪文件系统 `/proc`、`/sys`、`/dev` 和应用私有挂载不能被用户文件覆盖。

Core 为该 deployment 的 runtime-state 写 owner-private `runtime.json` 与 Compose override，投影真实 `user`、必要 `group_add`、准确 source/target/RO；bind 禁止自动创建宿主路径。加载时从受保护结果重新计算 override，不能仅相信任意 YAML。任何中间步骤失败不发布可启动投影；缺少有效 receipt 的 create/start/up/restart 拒绝，stop/down 等撤除操作仍可执行。

每次唤醒前再次 inspect 当前身份、组和目录，变化时不沿用旧绑定。这个边界不替代已运行进程的事件撤权；后者仍须补齐并验证实际停止/重建。

## 4. 窄范围应用准备

`anas-file-access-prepare` 是一次性镜像入口，不是新宿主服务。调用只传固定 ApplicationPlan，不接受路径或 shell；可写 bind 只有平台推导的 `/state`、`/config`、`/ipc`，无 userdata、DATA_PATH 全树、宿主 namespace 或 Docker socket。镜像使用 rootful/no-remap、cap_drop ALL，只配置 CHOWN、DAC_OVERRIDE、FOWNER；三能力的独立 Docker 子集已验证；完整发布镜像和真实业务安装仍须验收。

| 对象 | owner 与访问 |
| --- | --- |
| state | 引擎真实 UID/GID，0700；不递归重写任务内容 |
| config 根 | root:root，精确 named-user RX 给引擎与控制面；无 owning-group/world 授权 |
| 配置文件 | root:root，精确 named-user read；应用只读挂载 |
| 归属记录 | root:root 0600，绑定稳定主体与三目录对象 |
| IPC 根 | 引擎 UID/GID，精确 controller rwx 与 default ACL；socket 重建另行核验 |

初次只认领空的、平台 UID/GID 所有的0700目录。pending 记录在权限交付前落盘，重试核验原对象；已有未知状态不自动接管。IPC 丢失可单独准备新的空平台目录并更新受保护记录，不能借此更换 state/config 或身份。新增配置通过 fd-relative 临时文件、fsync、rename 原子替换。

## 5. 内核启动核验与 IPC

`/file-access-guard` 读取 root-owned、单链接、命名 ACL 正确且只读交付的 runtime receipt。`VerifySelf` 从 procfs 检查四种 UID/GID、精确附加组、identity mapping、no-new-privileges 和空有效/允许/继承/ambient capability；要求容器根只读。

对每个准确 mountpoint，以 `openat2` 拒绝链接并核验实际挂载目录 device/inode、RO 和权限摘要，拒绝重叠/嵌套 mount。验证发生在 Docker 已建立 bind 之后、执行应用之前，补上只在宿主路径检查的检查后使用间隙。验证失败不 exec。当前运行profile接受个人0700，以及受信Provider已验证准确访问/default ACL的root拥有2770公共基础目录；仍比较真实权限摘要与RO挂载，不从共享目录owner推断应用身份。

实际 Docker 反例发现仅检查 root owner/ACL 不足以证明配置是只读挂载。`LaunchVerified` 现在先核对 `/run/anas/file-access` 是准确的 RO mountpoint，拒绝 RW、仅挂更大父目录或子挂载覆盖，再执行应用。测试不仅检查失败退出，还确认被拒绝的负载没有写出任何下载文件；正确三能力准备和正常读写对照继续通过。

Gopeed guard 的 controller UID 来自受保护 receipt。guard socket 仅给该控制面状态读取，release/revoke 仍仅 root peer 可调用。API socket 在负载前安装精确 inotify 观察，创建/重建/chmod 后按固定 inode 更新准确控制面 ACL；错误对象或丢失事件关闭负载，不扩大 group/world 权限、不轮询所有用户。两代测试 listener 已通过真实不同 UID 连接测试，固定 Gopeed 完整镜像仍需验证。

宿主 `VerifyProcess` 以 pidfd 固定 Docker 返回的实际 PID，经目标 proc/root 重复核验 UID/GID/附加组、映射、能力/nnp、只读根和已挂载对象；身份或挂载在观察间变化则拒绝。`OpenPreparedSource` 从批准根以 fd/openat2 核对 source 的实际对象及权限，不新建、认领或改属主。

## 6. 撤权、配额、恢复与验收

Provider 的 revoke 无独立凭据可吊销，不查已删除账号、不删文件；`provider_revoked` 只确认 Provider 侧语义。Core 停止实际进程并撤除失效挂载后才可报告完整撤权。当前目录事件/缺口恢复与运行撤除尚未完成，不能用更新 JSON 冒充通过。

正数硬配额无 Provider 已证明能力时明确拒绝；不启用全局 quota 或转换 Home/Downloads。宿主 runtime-limits/guard 已直接消费当前冻结 Resource 和 root-owned receipt，不读取旧 private grant、不使用控制面 UID 替代引擎 UID。显式零也要核验实际源目录、空间与独立网络/guard 证明；不把文件层测试当成完整 Gopeed 放行。

新建独立 Linux VM 中已运行真实 Docker 28.5.1/Compose v2.40.3：三项 capability 的准备容器、非 root Core 调用 Provider/prepare/create/start、实际下载文件 owner/mode、重复准备保留状态，以及丢失运行投影后拒绝 start/允许 stop 均通过。人员身份仍为明确的合成值，目录准备使用实际 Samba DirectoryPreparer。

独立离线VM已编译并加载原生扩展，真实AD/LDAPS、Winbind、SMB与Consumer验证覆盖普通、空格、单引号、下划线及字面`%U`用户名；`o'brien`与`o_brien`同时存在时目录和内容独立。普通及单引号人员的真实Provider绑定可运行固定Gopeed API下载/重启，并通过SMB读回同一下载文件。错误证书、跨用户、停用和同名目录对象替换继续拒绝。此结果不等于完整FS发布镜像、正式UI/OIDC、hostd网络/正数配额或完整撤权恢复通过；详细基线和最终回归见统一计划§13。

另以固定 Gopeed 源码加仓库补丁的 API 测试构建，完成 loopback HTTP 下载及同实例停止重启后的任务/文件与 socket 验证。该构建不含正式 Flutter UI，guard 由测试 root 客户端明确放行；不能推导真实 AD/Winbind/SMB、OIDC、hostd 网络/配额准入、HTTPS/BT、共享或备份恢复已通过。运行证据按范围列入计划，完整验收矩阵保持不变。

源码与执行记录分别在 `internal/fileaccess`、`modules/samba_fs/fileaccess`、`internal/runner/file_access*.go`、Gopeed Hook 及[配套计划](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/userdata-file-access.md)。生成站点镜像只能通过 `go run ./cmd/gen-contract-docs`。

同一真实 AD/成员中的 Provider 观察现已用于固定 Gopeed 实际运行子集：身份/组/source/inode/ACL 不经合成替换，两个真实人员完成 HTTP 下载及重启，普通账号能经 SMB 读回同一文件。交接和 guard 放行仍是明确测试方式，不代表完整 Core/hostd、OIDC 或发布镜像通过；特殊名称 SMB 失败独立保留，见配套计划 §12。

应用准备失败只显示固定分类：期限耗尽、取消、执行失败或ack格式不符。本地context原因可以用于分类，Provider的stdout/stderr、任意错误cause及准备计划不得进入诊断。成功仍只接受约定的准确prepared:true响应；期限和失败拒绝规则没有放宽。

### 受管实例保留与当前部署核验

只改变另一名用户的策略，不应重新准备未变化人员的root receipt、私有配置或目录对象。通用受管生命周期的v6 manifest可以由Core冻结准确实例来源；文件Contract本身仍为v1，Consumer仍只声明用途与稳定主体。加载保留receipt时必须由当前manifest关联原deployment、Provider、资源、Spec及控制面UID，不能仅凭旧receipt存在就授予权限。

保留分支只执行当前Provider的只读inspect并比较身份、组和目录，不改写部署者资源记录。需要更新的实例仍须明确停止、执行窄范围准备与内核挂载核验。准备后的失败诊断仅使用固定类别，不转发Provider原始错误、凭据或身份值。当前应用验证和共享四组合的独立结果见统一文件计划及Gopeed计划§56；不把它们解释为硬配额、完整备份或所有事件撤权均完成。

### 从备份恢复实例目录

复制会改变私有状态和配置目录的设备号、inode（文件系统对象编号）。恢复时从已打开的数据目录逐级读取登记表，禁止符号链接和跨挂载。仅当 root 保存的准备记录、旧文件授权中的账号和目录实际属主、权限及 ACL 全部相符时，才原子更新这两个目录编号。普通启动仍拒绝被替换的目录。旧授权只用于核对归属，首次开通请求还须取得新部署的授权。
