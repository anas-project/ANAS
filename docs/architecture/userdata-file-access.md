---
doc_type: architecture
status: proposed
created: 2026-11-07
updated: 2026-11-08
---

# userdata 统一文件接入层

> 方向已于 2026-11-07 确认，本文描述接口目标与职责。接入层复用现有 Contract / Provider / Resource 和 ANAS 生命周期，Samba FS 是首个 Provider。基本目录权限准备可由受限 root 容器完成，不以 hostd 为必需依赖；应用以实际用户身份直接读写获准目录。身份观察和个人目录准备按计划推进，本文不表示 `file_access/local_posix` 已交付或通过运行验收，具体结果以配套计划为准。

验收依据是[统一文件接入要求](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/userdata-file-access.md)，落地顺序和结果见[实施计划](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/userdata-file-access.md)。文件归属、共享权限及适用软件遵守 [Samba FS 文件接入规范](/developer/samba-fs-file-access) 的 D1—D3；本设计将这些规则落实到可复用的平台边界，不重新分配用户身份。

## 1. 接入层负责什么

Module 声明“哪个已认证主体、需要哪个用途目录、只读还是读写”，平台负责取得可信身份、准备和校验目录、冻结授权，再把准确的身份与挂载交给应用。读写文件字节仍由应用通过本地文件系统完成。

| 层次 | 职责 | 对外结果 |
| --- | --- | --- |
| Consumer Module | 声明独立用户文件用途、访问方式和受管服务；适配应用保存路径、创建权限与外部改动 | 受约束的文件资源申请 |
| ANAS 统一接入层 | 解析 Provider、调用生命周期操作、校验结果、持久化最小绑定、投影运行配置并撤销实际访问 | 与 deployment、Module、Resource 和服务绑定的权限结果 |
| Samba FS Provider | 从 AD/Winbind 解析可信文件身份，确认 Home/Share、共享上限和基础 ACL，按需准备用途目录 | 数字身份、准确源目录、权限上限及可核验依据 |
| 通用目录准备任务 | 在平台推导的窄范围内准备应用自有 state、只读配置和 IPC 权限 | 可供对应引擎和控制面使用的固定对象 |
| ANAS 运行时与应用 | 应用已核验的 UID/GID/附加组和最小挂载，按事件停止或重建实例；执行实际文件 IO | 内核可执行的访问边界 |

```mermaid
flowchart TD
  C["Module：主体、用途、访问方式"] --> R["ANAS：资源生命周期"]
  R --> P["Samba FS：身份与目录核验"]
  P --> A["AD 与 Winbind"]
  P --> U["Home / Share"]
  P --> B["受信文件绑定"]
  B --> V["ANAS：运行身份与挂载"]
  R --> H["一次性任务：state 与 IPC"]
  H --> V
  V --> E["非 root 应用实例"]
  E -->|直接读写| U
```

首期不增加常驻文件服务、逐文件 HTTP 代理、FUSE、文件副本或另一套人员数据库。Consumer 不各自安装 Winbind、分配 UID 或修复整棵目录。它仍须证明应用本身能保持创建权限、路径范围和多人边界；把单一服务 UID 的多用户软件接到这个接口，不会自动获得逐用户内核隔离。

## 2. 最小接口与现有机制复用

接口为 `file_access/local_posix`。它表示“本地文件授权与准备”，不表示新网络文件协议。当前已有[Contract schema 与双语源文档](https://github.com/anas-project/ANAS/tree/master/contracts/file_access)、严格请求/结果解析和身份观察候选；个人目录、SMB 共用准备、Core v5 冻结与受管运行投影已有候选；共享、完整事件撤权/恢复和组合安装尚未验收。下表是生命周期目标，不是当前可直接启用的生产 manifest 配置。

| 操作 | 语义 | 成功条件 |
| --- | --- | --- |
| `ensure` | 为已批准的主体和用途建立或复核绑定，幂等准备缺失目录 | 身份、路径、权限和所需能力均可证明；只完成目录创建不能算资源就绪 |
| `inspect` | 重新观察身份、目录、ACL 与绑定有效性 | 返回实际状态；未知、失效和不可验证不能伪装为有效授权 |
| `revoke` | 撤销对应 Consumer 的文件访问，协调停止或重建受影响运行对象 | 旧进程/挂载不能继续使用失效授权；保留用户文件 |

沿用资源的 `consumer + resource_id` 标识，附加稳定主体与用途作为受校验的资源规范。输入来自受信 Module 声明和管理员开通，不能把浏览器传来的 UID、GID、宿主路径、容器名或 shell 命令直接交给执行器。管理员选择已有等价用途目录时，也只能选择 Provider 已验证的范围内标识。

Provider 结果至少表达：稳定 anchor、域 SID、账号 SID、宿主有效 UID/GID/必要附加组、Provider/资源身份、真实源目录、容器目标与读写上限、基础 ACL 支持结论及复核依据。Core 再把结果绑定到准确的 deployment、Consumer、受管服务和规范摘要，不能仅因 Module 写了一个 JSON 就授予任意改属主能力。

既有 `contracts/object_storage`、`contracts/compute` 和 VersityGW 的 `compose_run` 操作提供可复用的生命周期结构；当前 `internal/runner/resources.go` 的运行配置投影仍按既有 Contract 显式分支。**增加 YAML 声明不会自动完成接线**：必须实现 schema、可信结果校验、冻结状态、运行时投影和失败处理，不绕过原有资源与部署门禁。

## 3. 身份和目录归属

Samba FS Provider 通过显式声明的只读目录权限，以唯一 `anasIdentityAnchor` 查找受管理人员，核验账号状态、域 SID/objectSid、主组及必要的组关系，再用实际 Winbind 映射取得数字身份。沿用现有 idmap 配置，不从 RID 加常数推算 UID，不因用户名相同就认定资产相同。

文件接入需要保存“这个资源属于谁、已授予什么”的最小绑定；这不等于复制一份人员名录。绑定与事件游标不能成为脱离 AD 的第二授权来源。账号改名只改变标签，已有 Home 的位置须由原绑定及真实身份验证；同名新账号、域重建后碰巧相同的 UID、恢复时缺少归属依据，都不得认领旧文件。

个人准备候选把 `HomeClaim` 保存在 Samba FS 的受管私有状态中，普通用户不能写入或替换。记录关联稳定 anchor、域/账号 SID、UID/GID、Home 相对位置与目录 device/inode；实际目录的 owner、类型和权限仍须独立复核。当前候选遇到旧 Home 没有可信记录、账号改名、身份映射或目录对象变化时保持阻塞，不按当前名字认领、不迁移、不递归修复。记录缺失的恢复也不能通过重新写一份声明绕过检查；改名后继续使用原位置的自动流程尚未实现。

需要比较宿主内核实际看到的身份。首期优先验证普通 rootful、没有 UID 重映射的 Docker 配置。对 rootless、`userns-remap` 或其他身份映射，必须证明 Samba FS、准备任务和 Consumer 对同一宿主文件使用的映射一致；未实现该验证的组合明确拒绝，不能仅比较容器内 `id` 输出。

路径只允许本人获准用途目录和获准的公共用途目录。Provider 与运行时在各自操作时验证路径对象，处理符号链接、替换和检查后使用之间的变化；不能只做字符串前缀匹配，再以 root 跟随可被替换的路径。现有目录须先核验身份与权限；未知属主、异常链接或不支持的 ACL 返回明确阻塞，不能递归 chown/chmod 作为修复。

Linux `DirectoryPreparer` 候选从受信根目录的文件描述符出发，对准确目录对象执行检查与准备。生产入口固定容器内 `DataRoot=/userdata`、`StateRoot=/var/lib/samba/anas-file-access`，宿主 `HostRoot` 来自受管 Module 的 `SAMBA_FS_USERDATA_PATH`；请求不能指定这些根。根范围、无链接路径遍历、实际 owner/mode/ACL 与最终对象复核属于同一次准备边界，词法校验只作前置检查。私有记录留在 Samba 状态中，不放进用户 Home 或给 Consumer 的挂载。

当前权限实现仅支持准确 UID/GID 的 `0700` 个人目录，以及无扩展项或仅含 owner/group/other 三个基础项的最小 POSIX ACL；带 named user/group、mask 或非 POSIX/Samba ACL 元数据的目录拒绝接入，不能把 `posix_basic` 结果理解为已支持任意 POSIX 或 Windows ACL。对仓库固定 Samba `acl_xattr` 配置的元数据名还须直接读取，不能用名称列表中缺失证明不存在；只有 `ENODATA` 表示缺失，不可读或不支持均拒绝。自定义名称、隐藏 namespace 及目录树内 Windows 精细 ACL 的兼容尚未验证，不属于当前支持范围；相关目录对象的检查不证明整棵文件树的 ACL。新对象先保留受保护的准备记录，完成后再复核；中断可能留下待核验对象，重试只按原记录核对，不根据名字修复或认领。

## 4. 目录与权限

个人 Home 及用途目录由 Provider 的同一按需准备入口管理：初始化只准备 Home/Share 根，SMB 需要本人 Home 或 Consumer 申请用途时，均在权威身份和 Winbind 映射就绪后调用统一 `ensure`。`Downloads`、`Documents`、`Media` 只按获准用途创建，没有 Consumer 使用的用途目录不预建。私人新目录默认 `0700`，普通私人文件默认 `0600`，归实际用户所有。Module 只挂必要子目录，不挂全部 Home 或 Samba 根。

以下公共权限是完整接入目标；当前个人目录准备候选对 `shared` 明确返回不支持，不以私人目录规则代替公共授权。既有 SMB Share 的配置与这一候选接口分别说明。公共目录沿用 `SHARE_DIR_NAME` 和已配置的共享规则。实际授权始终是：

`用途授权 ∩ 共享级上限 ∩ 实际 UID/组/ACL ∩ 挂载只读限制`

`all_read_group_write` 下普通域用户的公共挂载必须只读；`all_rw` 也不会把只读用途自动升级为可写。四种共享/访客组合、共同覆盖与删除、默认 ACL 继承及既有更严格权限，直接遵守文件规范，不另建第二份策略。SMB 访客开关不开放应用匿名登录。

共享新文件须通过应用真实创建流程检验：创建 mode、后续 chmod、ACL mask，以及从私人或临时目录 rename 移入都会影响结果，不能只检查目录存在默认 ACL。Gopeed 公共未完成文件沿用已确认的直接可见行为，不引入下载完成后复制发布另一份文件。

首期只准入已经验证的基础 POSIX/default ACL 模式。Provider 必须读取实际权限及必要的 Samba ACL 元数据；无法证明支持的目录拒绝本地接入。任意 Windows 精细 ACL 不属于本地访问的兼容承诺，不能用一个未经检查的“ACL 已兼容”配置值放行，也不自动改走 SMB。

## 5. 目录准备与运行权限

创建目录、设置准确 owner/mode/ACL，在匹配宿主身份映射、准确 RW bind 和所需能力可用的情况下，可以由 rootful 容器执行。**基础 userdata 接入不要求 hostd、`privileged`、宿主 PID/network 或 Docker socket。** root 身份只用于受限准备；应用进程仍以本人非 root 文件身份运行。

| 操作 | 首期责任边界 | 权限范围 |
| --- | --- | --- |
| Home/Share 身份查询及用途目录准备 | Samba FS Provider | 既有 userdata 根内的已核验对象、只读 AD 和真实 Winbind 映射 |
| Module state/config/IPC 准备 | 复用 `compose_run` 的通用一次性任务 | 平台从受管实例推导的少量 bind；固定权限操作 |
| 应用 UID、附加组、挂载和重建 | ANAS 现有部署/受管实例生命周期 | 受登记的服务与当前 deployment |
| Consumer 明确要求的文件硬配额 | 已声明支持该能力的文件系统执行后端 | 准确文件目标上的独立能力核验与授权 |

Samba FS 不为准备 Gopeed 状态而挂整个 `DATA_PATH`，也不接管其他 Module 的数据库、token 或 socket。准备任务不提供任意命令/路径接口；创建后核验实际 owner、mode、ACL 与对象类型，幂等重试不扩大旧权限。最小 capabilities 按实现与验证结果确定，不能预先用整容器特权替代设计。

采用独立控制面的 Consumer 须分别授权应用 state、只读配置和 IPC：state 仅对应用户实例可写，配置由控制面维护、对应实例只读，通信目录/API socket 只允许该实例和控制面访问。socket 重建后的权限也要验证，不能为修 IPC 把普通应用提成 root、加入文件管理员组或开放 world 权限。

## 6. Home 的统一按需准备

**推荐保留现有按需触发，并让 SMB 与 Consumer 复用 Provider 的同一个 `ensure` 入口。** 初始化阶段只准备 Home/Share 根；只有已认证 SMB 访问需要本人 Home，或获准 Consumer 申请用途时，才核验并准备个人目录。无需启动时遍历全部 AD 人员，也不能由每个 Module 另写一套创建 Home 的脚本。该统一入口现已在源码中由 SMB helper 与 Consumer 复用，实际固定 Samba 镜像的认证与参数传输仍须验收。

当前 `11-samba_fs.sh` 只创建Home/Share根；个人Home由 `[Home]` 的原生 `anas_home` 连接扩展获取原始认证会话后调用共享准备。未知旧Home不自动认领。Winbind在cont-init后启动，身份操作必须等服务就绪，不能在初始化尾部枚举名称推算UID。

Home 的身份/归属核验和幂等创建逻辑由 Samba FS Provider 统一拥有；SMB 适配入口和 Consumer 通过同一 `ensure` 准备逻辑调用，不能只复制一份相似检查。个人准备入口以稳定主体申请服务；内部 `ensure-home` 适配器先用 `ResolveAccount` 将账号标签重新核验为唯一稳定身份，再进入同一准备逻辑，不输出 Consumer 结果或授权用途。这个 root 本地入口本身不认证 SMB 会话，不能把浏览器或普通调用者提供的名字当成已认证主体。

`[Home]` 使用原生 `anas_home` VFS 连接扩展，不再使用 `%U/%u/%D`、`valid users = %U` 或 root-preexec shell。模板只有 root 控制的 `/userdata/Home` 入口；扩展直接读取已认证会话的原始账号、域、SID、Unix UID/GID，以有长度边界的二进制请求调用固定 root-owned CLI 的 `ensure-smb-session`。SID/UID/GID 必须与当前 AD/Winbind 解析一致，准备前后都复核；然后才把连接路径设为准确本人 Home。未通过时不回退到父目录、旧 shell 或同名替代目录。 触发与范围如下：

| 触发 | 范围与前置条件 |
| --- | --- |
| SMB 需要本人 Home | 调用 Provider 统一 `ensure`，只准备本人 Home；AD、唯一 anchor 和实际 Winbind 身份均已可核验 |
| Consumer 申请用途 | 调用同一 `ensure` 核验或准备本人 Home，再准备明确获准的用途目录；不能要求先经 SMB 登录 |
| 人员新增或相关目录事件 | 重新查询权威身份并处理已登记授权；事件载荷不是 UID/权限证明 |
| 启动、事件缺口或恢复后的核对 | 重验已有绑定，不默认预建全部人员目录 |

如管理员以后明确选择全量预建，可在 AD/Winbind 就绪后分页准备合格人员 Home，并复用同一 `ensure`；这是可选预热策略，不是默认行为或本期完成条件，也不能批量预建未使用的 Downloads/Media。合格人员来自受管理的 People OU，复用普通人员筛选和唯一 anchor 校验，排除 computer、Service Accounts、内置/关键系统账号；日常管理员若属于 People，则按普通人员规则处理。实际访问仍检查禁用、删除、账号到期及对应准入，不能把已有 anchor 当作访问权。AD 所有 `objectClass=user` 并不等于应创建 Home 的人员集合。

全量预建也不能单靠一次启动覆盖后续新用户，仍需事件与按需入口。当前目录事件 normalizer 只处理 Add/Modify/Delete，尚未覆盖对象 Rename/Move；实现必须补齐事件语义或等效可靠失效信号，才能验收改名和移出 People OU 的运行撤权，不能宣称已有通知完整，也不能用新增按秒全量巡检补洞。扩展必须兼容现有订阅者；若事件缺口导致无法确定受影响主体，应重新核验全部可能受影响的已登记绑定，而不是把缺少事件视为无人受影响。

按需准备失败时保留该主体的可诊断状态；身份不确定就拒绝本次访问，不认领已有文件，也不阻塞其他已就绪用户。Home 存在只说明目录对象存在，不授予任何 Consumer 访问，不创建 Gopeed 实例或应用 state/socket，也不增加公共写权限。应用仍须取得独立用途授权；账号取消使用后保留文件。

## 7. 撤权、配额与恢复

绑定在开通、启动、恢复、配置变化和实际目录事件时复核；正常文件读写走内核权限，不逐 IO 查 LDAP/Docker。账号/组/共享模式或路径身份变化后先阻止旧绑定再次启动，并停止或重建受影响实际实例；AD 改组不会刷新已运行进程的附加组，改路径也不会更新旧 bind mount。完全撤权包含原本只读的访问；RW 收紧为 RO 时，只有重新核验仍获只读授权的消费者才能重建为 RO。撤销操作直到旧访问已撤除才成功，失败状态不能被记录更新掩盖。

硬配额是可选的后端能力，不是所有普通文件读取都必须支持的前置条件。Consumer 明确要求正数硬上限时必须有真实可执行、可核验的后端；Gopeed 正数个人 Downloads 配额不支持就拒绝开放对应写入，不能暗改为 `0`。公共目录容量与个人额度分开，现有 Downloads 不自动转子卷，也不夹带启用文件系统配额或修改挂载。

备份须识别真实个人/公共文件与必要应用状态，保存 owner、ACL、域/身份映射及绑定，不能仅凭 userdata 标签证明已覆盖。恢复时保持入口和后台实例关闭，先核实身份、挂载、权限与所需能力再放行。撤权、取消开通、卸载均保留用户文件，不自动删除公共成果。

## 8. 实现顺序与证据边界

按 Contract/可信投影 → Samba 身份 → 用途目录与 ACL → 通用准备任务及实际运行身份 → 事件撤权与恢复 → Gopeed 消费者推进。先用小型隔离 Consumer 验证可复用语义，再完成 Gopeed 的跨 UID state/socket、正数配额和备份接线；不通过生产用户目录做权限试验。

Samba FS 已登记个人 Provider，SMB 与 Consumer 共用稳定 Home 归属与目录准备。Core 增加 runtime.file_access_file 与 v5 冻结，受信 ensure 后准备精确 state/config/IPC，生成真实身份和挂载 override；应用先验证内核进程和已挂载对象，再执行负载。Gopeed Hook 不再依赖 private registry。prepared 单独仍不是运行授权。独立纯内存 Linux ARM64 证据覆盖真实目录/ACL、跨 UID、mount/RO 和 guard 观察者；实际 AD/SMB/Compose、公共目录、完整事件撤权/恢复仍未验收，Gopeed 宿主检查已直接接当前文件绑定，实际安装/网络/恢复仍待验收。准确接线与结果见配套计划。

## 9. 当前运行实现的边界

Module 声明只包含用途意图，Core 将其与受管实例及 Provider 绑定冻结到 `anas.deployment/v5`；旧版本或冲突资源拒绝。待 Provider 就绪且实例停止后执行 ensure，准备任务仅挂平台推导的三个应用目录。应用 config 为 root 所有，只给实际引擎和控制面命名 ACL；一次性任务没有网络、宿主 namespace、Docker socket 或整个 DATA_PATH。

Core 投影真实 `user/group_add` 和准确 bind，并在唤醒前重新 inspect。容器内 file-access-guard 再读取 root-owned receipt、检查实际四类 UID/GID、附加组、userns、能力与只读根，并核对已挂载目录的 device/inode/RO/权限摘要；不以 Compose 文本代替内核事实。只读 mount 的实际拒写、错误组/对象拒绝和跨 UID state/config 权限已在隔离 Linux 中执行。此处没有实现全量已运行进程的事件撤权或完整恢复，也不把 Provider 的 provider_revoked 确认当成实际访问已撤除。

## 事实来源

- [Samba FS 初始化](https://github.com/anas-project/ANAS/blob/master/modules/samba_fs/samba_fs/root/etc/cont-init.d/11-samba_fs.sh)、[SMB Home 触发](https://github.com/anas-project/ANAS/blob/master/modules/samba_fs/samba_fs/root/etc/samba/smb.conf.envsubst)、[原生会话适配器](https://github.com/anas-project/ANAS/blob/master/modules/samba_fs/samba_fs/native/vfs_anas_home.c)、[Winbind 服务](https://github.com/anas-project/ANAS/blob/master/modules/samba_fs/samba_fs/root/etc/services.d/winbind/run)。
- [DC 人员范围](https://github.com/anas-project/ANAS/blob/master/modules/samba_dc/hook/main.go)、[anchor worker](https://github.com/anas-project/ANAS/blob/master/modules/samba_dc/anchor_worker/anchor_worker.py)、[目录事件](https://github.com/anas-project/ANAS/blob/master/modules/samba_dc/anchor_worker/event_journal.py)。
- [现有资源执行与投影](https://github.com/anas-project/ANAS/blob/master/internal/runner/resources.go)、[VersityGW Provider](https://github.com/anas-project/ANAS/blob/master/modules/versitygw/providers/object_storage/provider.yml)。
- [公共模型](https://github.com/anas-project/ANAS/tree/master/internal/fileaccess)、[受信观察入口](https://github.com/anas-project/ANAS/blob/master/internal/runner/file_access.go)、[Samba 身份解析候选](https://github.com/anas-project/ANAS/tree/master/modules/samba_fs/fileaccess)。

以上是工作树源码依据，不是已部署状态；待实现部分的验证状态见计划。
