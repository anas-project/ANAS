# Samba FS 用户文件目录与 Module 接入规范

> 状态：接入规则已确认（2026-11-06），统一 userdata 接入层方向于 2026-11-07 确认，统一 Module 接线与运行验收待完成。§2—§4 记录核对的当前仓库目录和权限事实，其余章节规定消费者接入要求。合适的 Module 优先复用 Home/Share；公共写入者共同编辑、覆盖和删除；首期支持基础权限模式。Samba FS 是统一层的首个 Provider，基本权限准备不强依赖 hostd。本页不表示通用挂载接口已交付，也不授权迁移文件、修改既有 ACL 或容器。

适用对象是在同一 ANAS 宿主上读取或写入 Samba FS **底层用户文件目录**的 Module。经 SMB 协议访问可以作为权限语义不满足时的另一条路径，但凭据管理及网络挂载不在本规范中定义。数据分类沿用[Module 开发规范](/developer/module-development#持久数据归属)。

## 1. 原则与适用范围

- 个人文件归本人，公共文件依共享策略访问；目录名、Module 登录身份和 Linux 文件身份必须建立受信对应关系，不能凭同名目录认领资产。
- 只把不依赖应用数据库也能独立使用的用户文件放入本结构。应用状态、数据库、索引、凭据和临时文件使用各自受管目录。
- 挂载本人所需的用途子目录和获准的公共子目录，不向普通用户实例挂载整个 `Home`、Samba FS 根或其他用户目录。
- 目录权限由既有 Samba FS 管理；消费者不能为接入递归 chown/chmod、清除 ACL，或把共享根变为自己的独占目录。
- 权限在文件操作时由内核执行。身份解析、开通、配置变更、恢复和实际事件触发必要核验，不新增按秒权限巡检或第二套用户/组数据库。
- **已确认 D1**：启用 Samba FS 后，符合条件的 Module 优先复用 Home/Share，不再为同类普通文件另建一套个人文件区。Gopeed 尚未发布，直接按此目标布局开发，不设计从其未发布 private 候选布局迁移或兼容的流程，也不自动搬文件。已发布 Module 的现有存储不由本规范直接修改；不适合者遵守原受管数据规则。[原私有文件区设计](/architecture/user-private-files)保留历史候选记录。

## 2. 现有路径与用途约定

`SAMBA_FS_USERDATA_PATH` 当前由 Hook 派生，缺省为 `${USER_DATA_PATH}/samba_fs`；Samba 容器将其挂到 `/userdata`。`SHARE_DIR_NAME` 缺省为 `Share`，下表使用缺省名字，不能在消费者里硬编码它。

| 路径 | 内容 | 接入范围 |
| --- | --- | --- |
| `${SAMBA_FS_USERDATA_PATH}/Home` | 个人目录的父目录 | 不挂给普通用户实例 |
| `Home/<当前账号目录>/` | 该用户已有个人文件 | 属主按真实 AD 身份核实；默认只选用途子目录 |
| `Home/<当前账号目录>/Downloads/` | 本人的下载结果、未完成文件 | 适合下载器；子目录按本规范约定按需开通 |
| `Home/<当前账号目录>/Documents/` | 本人的普通文档 | 适合有对应文件授权的编辑/文件工具 |
| `Home/<当前账号目录>/Media/` | 本人的独立媒体文件 | 可按需细分 Music/Pictures/Videos；播放器默认只读 |
| `${SHARE_DIR_NAME}/Downloads/` | 公共下载与共同使用的结果 | 只对公共写入者提供可写目标 |
| `${SHARE_DIR_NAME}/Documents/` | 协作文档 | 只读/可写取决于共享模式、用户组和更细目录 ACL |
| `${SHARE_DIR_NAME}/Media/` | 公共媒体 | 媒体服务通常只读 |
| `${DATA_PATH}/<module>/…` | 数据库、任务进度、绑定、索引、配置、凭据、私有日志 | 继续由应用管理；不移入 Home/Share |
| Core 提供的瞬时目录 | Unix socket、锁等可重建运行对象 | 不作为用户文件或持久身份来源 |
| Module 的受限临时目录 | 可丢弃缓存、解包临时文件 | 按已有临时目录规范管理，不默认占用公共目录 |

Downloads/Documents/Media 是用途目录建议，不代表当前初始化脚本已经创建；未使用的目录不预建。允许管理员选择已有等价用途目录，不能未经迁移改名。个人的未完成文件可以留在本人 Downloads 内；公共未完成文件是否直接可见必须明确，不能默认“完成即发布”或后台复制两份。

Home 当前使用用户名作为路径标签，但持久身份仍须核实到稳定账号及 Samba 映射出的 UID。账号改名、同名新账号、域重建或目录已存在时，不能仅凭名字把旧文件授予新主体。已有 Home 改名并非当前自动功能。

## 3. 当前文件系统权限

### 3.1 个人目录

当前脚本创建 `Home` 父目录为 `root:Domain Users`、`0711`，本人 Home 为对应 AD 用户所有、组 `Domain Users`、`0700`。父目录允许已知路径的穿越，不允许普通用户列出全部姓名；本人 Home 的组名相同不意味着其他域用户能读取它。

初始化仍只准备Home/Share根。`[Home]` 使用原生 `anas_home` VFS 连接扩展，不再使用 `%U/%u/%D`、`valid users = %U` 或 root-preexec shell。模板只有 root 控制的 `/userdata/Home` 入口；扩展直接读取已认证会话的原始账号、域、SID、Unix UID/GID，以有长度边界的二进制请求调用固定 root-owned CLI 的 `ensure-smb-session`。SID/UID/GID 必须与当前 AD/Winbind 解析一致，准备前后都复核；然后才把连接路径设为准确本人 Home。未通过时不回退到父目录、旧 shell 或同名替代目录。 Winbind就绪后才执行身份准备；SMB与Consumer使用相同的HomeClaim和fd检查。

私人用途目录按本规范默认 `0700`，普通私人文件默认 `0600`，真实文件属主为本人映射的 UID。已有文件若显式另行共享，不由 Module 初始化强制重置。这里的私有约束面向普通用户与应用授权，应用管理员身份也不自动获得他人个人文件；宿主 root 的管理能力属于另一个信任边界。Gopeed 等消费者仍只挂 `Downloads`，拥有本人 UID 不是挂载整个 Home 的理由。

### 3.2 公共目录

当前 `fix_perm.sh` 设置共享根为 `root:FS Share RW`、`2770`，并配置访问 ACL 和默认 ACL。这里 ACL 是“按用户/组补充的文件权限”，默认 ACL 用于新建对象继承；`2` 表示新目录/文件通常继承父目录的组。

| 身份 | `all_rw` 根/目录 ACL | `all_read_group_write` 根/目录 ACL |
| --- | --- | --- |
| 所有者 root | `rwx` | `rwx` |
| `Domain Users` | `rwx` | `r-x` |
| `FS Share RW` | `rwx` | `rwx` |
| `FS Admins` | `rwx` | `rwx` |
| ACL mask | `rwx` | `rwx` |
| others | `---` | `---` |
| nobody（仅启用访客时） | `r-x` | `r-x` |

默认组名来自 Samba DC 的既有 Group 声明；实际使用解析后的数字 GID，不在每个 Module 再创建同名组并任意编号。

新建公共普通文件应继承允许的读写 ACL：创建者可读写，写入组/管理员组按授权读写，普通域用户按模式读或读写；文件默认不增加执行位，others 不开放。不能只用一个 `0660`/`0644` 描述所有身份的实际权限，需看 ACL mask 与命名组条目。应用的创建 mode 或事后 chmod 可能收窄继承权限；从私人/临时目录直接 rename 移入的文件也不会重新走新建对象的默认 ACL 继承。必须验证，不能认为存在默认 ACL 就一定有效。[Linux ACL 规则](https://man7.org/linux/man-pages/man5/acl.5.html)。

### 3.3 文件修改与删除

当前基础策略是共享协作：写入者在可写父目录内通常可以创建、覆盖、改名和删除他人的文件。修改文件内容取决于文件权限，删除/改名主要取决于父目录权限；“文件属主是本人”不等于公共区只能本人删除。

**已确认 D2**：沿用共同编辑、覆盖和删除。获准写入公共用途目录的所有用户都可以操作该目录内其他用户的公共文件，不增加“仅创建者可编辑/删除”或“管理员发布”限制。这里的“所有人”指该目录的公共写入者，不改变 §4 的只读用户和访客权限，也不自动切换全站共享模式。新建公共文件应按 §3.2 保留共同写入权限；已有更严格 ACL 不自动放宽，接入前须识别其不符合基础协作模式的情况。

## 4. 四种公共共享配置如何映射到 Module

`SHARE_ACCESS_MODE` 有两种值，`SHARE_GUEST_READ_ONLY` 有 Yes/No，形成四种组合。默认是 `all_read_group_write + No`。后一个参数虽然名字带“只读”，**No 实际表示禁止 SMB 访客访问，不表示允许访客写入**。

| 共享模式 | 访客选项 | 已认证普通域用户 | 写入组/文件管理员组 | SMB 访客 |
| --- | --- | --- | --- | --- |
| `all_rw` | `No` | 读写 | 读写 | 不准入 |
| `all_rw` | `Yes` | 读写 | 读写 | 只读 |
| `all_read_group_write` | `No` | 只读 | 读写 | 不准入 |
| `all_read_group_write` | `Yes` | 只读 | 读写 | 只读 |

这是共享级上限，具体子目录/文件仍可能有更严格 ACL；不是对每个旧文件访问的保证。管理员组在 SMB 上还配置为 `admin users`，其管理能力不得直接转成普通 Module 的 root 权限。

直接挂载消费者的有效权限按以下交集确定：

`Module 获准用途 ∩ 共享级读写上限 ∩ 底层真实 UID/组/ACL ∩ 挂载只读限制`

| 消费场景 | 身份/挂载要求 |
| --- | --- |
| 本人私人文件 | 本人的宿主侧 UID/GID 与必要附加组；只挂本人用途目录；写工具 RW、阅读工具 RO |
| 普通域用户，公共模式为 `all_read_group_write` | 公共用途目录必须 RO，即使某些旧文件或所有者权限允许本地写入 |
| 普通域用户，公共模式为 `all_rw` | Module 确需写且获授权时可 RW；否则 RO |
| 写入组或文件管理员组成员 | 确需写且获授权时 RW；底层更严格 ACL 仍生效；不因此扩大挂载到其他个人目录 |
| 多用户共享阅读服务 | 默认只读指定公共用途目录；私人目录须单独声明授权和应用内用户边界 |
| SMB 访客 | Yes 只定义 SMB 入口；不得自动给 Web UI 开匿名访问，也不得把 nobody 当作所有登录用户的身份 |

必须区分“容器按 RW 挂载”与“进程有权限写”：RW 不授予底层文件权限；RO 则会进一步拒绝通过该挂载写入。只读阅读者不能因加入公共写入组而变成写入者。

**现有实现边界**：共享模式调整主要更新根访问 ACL 和默认 ACL，没有普遍递归重写存量子目录/文件；访客状态变化另有一次性递归处理。因此直接挂载不能只看 `group_add` 或根 ACL 就声称与 Samba 等价，必须同时应用上面的共享级挂载上限。不能为维持一致性增加周期全盘扫描；确需处理旧 ACL 时应是管理员可审阅的一次性范围变更。

## 5. 身份、路径和生命周期要求

1. 先由 ANAS 认证取得稳定主体，再从可信 Samba/AD 映射确认 UID、主 GID、附加组及本人目录。OIDC 登录名、浏览器传入 UID 和相同目录名均不是文件授权证明。域 SID 是 AD 的固定安全标识，Samba 的 RID 映射须沿用既有配置，不能另分配一套 UID。[Samba idmap_rid](https://www.samba.org/samba/docs/current/man-html/idmap_rid.8.html)。
2. 比较的是**宿主内核实际看到的身份**。存在容器用户命名空间映射时，不能仅比较容器内数字。容器不必安装整套 Samba/Winbind 来解析名字，但平台必须提供可信且一致的数字身份及组。
3. 冻结准确的源子目录、容器 target、读写范围、主体和实际服务；普通用户仅选“个人下载/公共下载”等获准目标，不能输入任意宿主路径。统一层复用 Contract / Provider / Resource；`file_access/local_posix` 和 ensure/inspect/revoke 是待实现的设计语义，不是当前可直接填写的 manifest 字段。
4. 应用只能操作其用途目录；创建、解包、后处理、符号链接与路径编码都不得突破授权。Module 不修改共享根 ACL，不自动取得 FS Admins、Domain Admins 或 root 以解决访问失败。
5. 启动/恢复时核实身份与挂载；普通文件访问依赖内核权限，不逐请求调用 Docker/目录服务。账号/组或共享模式变化通过现有配置/事件入口更新受影响实例，必要时停止并重建本人对象，保留文件；不新增长期轮询。
6. Linux 进程已装载的附加组不会因 AD 改组自动刷新，bind mount 也不会因原路径改名自动换目标。撤权和迁移必须处理实际进程/挂载，不能只修改平台记录。当前通用事件接线不在本页冒充已完成。
7. 改为每用户 UID 时，应用 `/state`、只读配置、后台入口与 Unix socket 的读写权限必须一起设计。不得为了让控制面连通而把密码/token/socket 放进公共目录，或放宽本人 Home 权限。
8. 不使用新数据库同步用户、复制文件到第二文件区、定时递归“修权限”或以 root 共用所有私人目录作为默认方案。已确认由 Samba FS Provider 管理可信身份与用户目录，ANAS 核验实际运行身份/挂载，复用窄范围一次性 root 任务准备应用 state/config/IPC。基本目录操作可在受限 rootful 容器执行，hostd 只服务另行声明的宿主特权能力；本规范不授予任意身份模拟、路径改属主或整树修复权限。具体实现与跨 UID IPC 仍须验证。

Home 推荐并默认按需准备：初始化只准备 Home/Share 根，SMB 需要本人 Home 或 Consumer 申请用途时，都调用 Provider 的同一 `ensure` 准备入口，在 AD、唯一 anchor 与实际 Winbind 身份就绪后核验并创建。各 Module 不另写创建 Home 的脚本，Consumer 不依赖用户先登录 SMB。Home 存在不授予应用文件访问、Module 准入或公共写权限；用途授权仍单独校验。全员预建 Home 只在管理员明确选择后作为可选策略，并复用同一入口，不预建未使用的用途目录。

统一接口、按需触发与基本准备权限见[统一文件接入层](/architecture/userdata-file-access)，验收与执行分别见[统一需求](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/userdata-file-access.md)和[实施计划](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/userdata-file-access.md)。以上规定实现目标，不表示 SMB 与 Consumer 的统一接线已经完成。

## 6. 什么样的 Module 适合

只有同时满足这些条件，才适合直接使用：文件可以独立使用；应用允许指定本地目标目录；只获得必要目录；能以正确文件身份运行或通过已经验证的受信服务实施权限；能保留目录权限/继承；外部修改与备份恢复语义清楚。软件支持多用户或 OIDC 本身不足以满足文件权限条件。

| 类别/例子 | 适用性与范围 |
| --- | --- |
| 下载器，如 Gopeed/aria2 | 适合普通结果文件；每用户执行身份与固定保存目标要落实；任务库/断点/secret 留在 DATA_PATH |
| 媒体播放器，如 Jellyfin 的外部文件库 | 适合只读公共 Media；个人库另需真实文件授权与应用内库隔离；数据库、观看记录、缓存留在 DATA_PATH |
| 普通文件编辑、解包、转换工具 | 在本人用途目录内适合；工作进程必须遵守该用户权限，不能由共享 root 代写 |
| Web 文件管理器、多人 Web IDE | 有条件适合；需证明按人目录根和执行身份/授权。一个服务 UID 读所有人目录、只在前端隐藏不合格 |
| 索引/扫描等共享后台服务 | 仅对明确授权目录最小化只读；普通用户授权不等于允许全 Home 扫描 |
| Immich 受管照片库 | 不适合作为任意可写共享目录；资产/相册等依赖数据库，受管文件与数据库保持同一恢复边界。只读外部库单独评估 |
| Nextcloud 内部数据区 | 不直接作为本规范的普通文件目录；如用外部存储，走其原生集成并验证锁、索引和外部改动 |
| 数据库、Maildir、Git 服务受管仓库、S3 受管后端 | 不因内容表现为文件就移入 Home/Share；遵守各自存储格式、权限、Contract 和恢复要求 |
| Collabora 等通过 WOPI 取文件的编辑服务 | 优先原有逐文件授权协议，不为方便挂整个 Home/Share |

例子是适用性判断，不表示仓库已经实现或验收这些接法。不能使用 Samba 文件身份的 Module 可保留原受管存储；该事实不构成为合适消费者继续另建一套普通用户文件区的理由。

## 7. 文件归属、配额、备份与卸载

- 用户结果文件在 Home/Share，应用状态与 secret 在 DATA_PATH；两者可以同时存在，不能为了“统一目录”混放。外部索引可以重建不等于全部应用权限/资产关系可以重建。
- 个人下载额度只覆盖明确登记的个人目录；公共写入另说明计费对象与共享容量。不能用个人目录配额声称限制公共路径，也不能仅按任务声明大小估算硬配额。
- 子卷、外部挂载、符号链接和共享路径必须纳入真实备份覆盖，文件属主、ACL、域身份映射和必要应用状态一起恢复；不能只备份文件字节。文件在 userdata 下也不自动证明已被备份。
- 停用账号/Module 或取消开通停止访问、保留用户文件；不自动删除公共结果，不递归修改历史属主。重新开通不得按回收用户名认领旧资产。
- 此规范不自动把既有 Home/Downloads 转为子卷、不启用文件系统配额、不修改磁盘挂载；这些变化有明确设计、授权和独立验收。

## 8. Windows ACL 与兼容性边界

当前 Samba FS 加载 `acl_xattr`，且模板没有启用 `ignore system acls = yes`；Samba 默认同时维护 POSIX 与 Windows ACL。两者不是完全等价的权限语言。直接本地访问不会执行 Samba 的共享级规则，也不会自动实现所有 Windows 拒绝、继承和管理员语义。[Samba acl_xattr](https://www.samba.org/samba/docs/current/man-html/vfs_acl_xattr.8.html)。

**已确认 D3**：首期支持 §3—§4 的基础权限模式，只准入经过验证的目录。任意自定义 Windows 精细 ACL 不属于首期本地挂载支持范围；有此需求的目录经 SMB 访问，具体消费者须另行支持和验证凭据、连接与权限，不自动回退或承诺 Gopeed 已支持 SMB。不得把任意经过 Windows 自定义权限的目录作为“保证等价”的本地挂载，不得降低已有 ACL，也不得把 `ignore system acls=yes` 用作解决容器写权限的快捷方式。

## 9. 接入说明与验证清单

每个消费者的技术说明至少给出：用途目录表、是否独立用户文件、属主/用户组来源、只读/读写范围、共享模式四组合、旧文件/默认 ACL 行为、状态和 socket 权限、外部修改支持、配额口径、恢复/卸载及尚未支持的场景。

准入验证应覆盖两普通用户、公共写入组、文件管理员和访客状态：本人可读写、不能读别人；公共四组合与实际创建/覆盖/改名/删除；文件默认 ACL 和收窄 mask；模式切换下旧 ACL、组撤销后的实际进程/挂载、重命名/同名新账号、恢复和后台任务。验证只在新隔离目录进行，不能用当前 ln 业务目录做 chmod/chown 或破坏性试验。

## 10. 已确认的决定

| 决定 | 确认规则 | 当前状态 |
| --- | --- | --- |
| D1：文件区优先级 | 合适的 Module 优先 Home/Share；Gopeed 未发布，不设计旧候选布局迁移 | 用户已确认；本轮不移动文件，不改变已发布 Module |
| D2：公共写入者权限 | 所有获准写入者共同编辑、覆盖和删除；只读用户/访客不变 | 用户于 2026-11-06 确认；不修改现有共享配置 |
| D3：精细权限范围 | 首期支持基础模式；复杂 Windows ACL 不进入本地挂载范围 | 用户于 2026-11-06 确认；不降低既有 ACL 要求 |
| D4：统一接入层 | 复用 Contract/Provider/Resource，Samba FS 首个 Provider；基本权限可由受限 root 容器准备，hostd 非基础依赖 | 用户已确认；个人 ensure、SMB 适配、平台投影与跨 UID IPC 有候选及隔离 Linux 子集证据；共享、实际组合与完整撤权/恢复未通过 |

## 事实来源

- [Samba FS 参数与默认值](https://github.com/anas-project/ANAS/blob/master/modules/samba_fs/module.yml)、[Hook 共享模式计算](https://github.com/anas-project/ANAS/blob/master/modules/samba_fs/hook/main.go)。
- [SMB 共享配置](https://github.com/anas-project/ANAS/blob/master/modules/samba_fs/samba_fs/root/etc/samba/smb.conf.envsubst)、[公共目录权限脚本](https://github.com/anas-project/ANAS/blob/master/modules/samba_fs/samba_fs/root/usr/local/bin/fix_perm.sh)、[个人目录创建](https://github.com/anas-project/ANAS/blob/master/modules/samba_fs/samba_fs/native/vfs_anas_home.c)。

核对的是当前工作树源码与基础权限语义，不是 ln 部署状态或新 Module 的实机通过结论。
