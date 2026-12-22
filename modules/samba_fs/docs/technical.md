# Samba file server 技术实现

每用户实例改名时，Samba 的 `inspect_identity` 可在身份解析结果中返回 `home_label`。Core 从已核验的个人挂载发现登录名变化，核对永久身份、域和账号 SID、UID/GID、容器来源与配置，停机后再核验授权。只有独立操作 `reconcile_home` 能移动原 Home。目标来自目录服务，调用方不能指定路径。Samba 在锁内核对目录对象、权限与归属登记，先持久登记目标，再以禁止覆盖的方式改名，同步父目录并复核原对象。中断后只按原记录重试。普通 SMB 登录、目录准备、查询和恢复均不能接管待处理的 Home。已有实例在 visit 或 activity 核验发现挂载失效时也会检查改名，普通策略读取不移动目录。Core 复用原编号和令牌，重新准备挂载并核验新容器。

`inspect_application` 的查询类型 `anas.platform-administrator/v1` 只接受当前域 Role 组织单元下的平台管理员安全组。应用组和 APP_all 均不能通过。结果必须回显原始查询和类型，不能复用普通应用授权结果。该查询不发放文件权限。

可选操作 `inspect_application` 仅按永久身份编号核验账号和应用组。核验通过才原样返回查询及允许标记，不准备目录，也不返回挂载。登记式恢复在发布前验证两棵暂存目录树，要求 Home 的 UID 和 GID 与登记一致，保留域身份并更新设备号和 inode。

可选操作 `inspect_identity` 在目录尚不存在时只读核验人员身份和应用准入。v7 每用户文件模板要求提供方通过 `compose_exec` 提供此操作、`ensure` 和 `inspect`。预检只接受身份解析阶段的结果。Core 在准备目录时复核身份，创建容器前重新核对实际目录。

对每用户模板，Core 设置 `context.require_application_group`。Samba FS 比对账号当前 `tokenGroups` 与本域应用组（含嵌套的 `APP_all`）或 Role 组织单元下的平台管理员组 SID。文件仍按本人身份授权。查询失败时拒绝访问。账号删除后仍可撤权。

本文面向 Module 维护者，记录 `samba_fs` 当前实现、安全边界和验证入口。用户操作见[中文 README](../README.md)。

<!-- generated:module-identity:start -->
> 状态：当前实现；对应 `4.23.6-r8` / `anas.module/v1`.
<!-- generated:module-identity:end -->

## 依赖的 Module、Capability 与 Contract

| 依赖 | 类型 | 接口/版本 |
| --- | --- | --- |
| `samba_dc` | Module | — |

## Compose 拓扑

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_samba_fs` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-samba-fs:4.23.6-r8` | `default` | 3 |
<!-- generated:compose-topology:end -->

## 配置契约

| 路径 | 类型 | 约束 | 默认值 | 默认来源 | 环境变量 | 输入必填 | 必须解析 | 敏感 | 可编辑性 | 影响 | 作用 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `env.SHARE_ACCESS_MODE` | enum (`all_rw`, `all_read_group_write`) | — | `all_read_group_write` | `static` | `SHARE_ACCESS_MODE` | 否 | 否 | 否 | 是 | `reconcile` | 共享访问模式 |
| `env.SHARE_DIR_NAME` | string | — | `Share` | `static` | `SHARE_DIR_NAME` | 否 | 否 | 否 | 否：`migrate-share-directory` | `data_migrate` | 共享目录名 |
| `env.SHARE_GUEST_READ_ONLY` | enum (`Yes`, `No`) | — | `No` | `static` | `SHARE_GUEST_READ_ONLY` | 否 | 否 | 否 | 是 | `reconcile` | Guest 是否只读 |
| `env.USE_DEFAULT_DOMAIN` | enum (`yes`, `no`, `true`, `false`) | — | `yes` | `static` | `USE_DEFAULT_DOMAIN` | 否 | 否 | 否 | 是 | `container_recreate` | 是否使用默认域 |
| `samba_fs.hostname` | string | — | `SambaFS` | `static` | `SAMBA_FS_HOSTNAME` | 否 | 否 | 否 | 否：`rejoin-samba-member` | `data_migrate` | 主机名 |
| `samba_fs.log_level` | int | — | `1` | `static` | `SAMBA_FS_LOG_LEVEL` | 否 | 否 | 否 | 是 | `container_recreate` | 日志级别 |
| `samba_fs.wsdd_log_level` | int | — | `0` | `static` | `SAMBA_FS_WSDD_LOG_LEVEL` | 否 | 否 | 否 | 是 | `container_recreate` | WSDD 日志级别 |

参数库存的权威来源是 `module.yml`；CLI 负责合并默认值、类型、required、环境变量映射、敏感性和变更执行器。技术文档不得另造可设置参数。

## AD 域边界与成员机信任

Samba FS 的成员机身份只消费 Samba DC 导出的目录值：`SAMBA_DC_DOMAIN`、
`SAMBA_DC_REALM`、`SAMBA_DC_DNS_SEARCH`、`SAMBA_DC_DC_DOMAIN`、workgroup 和 DNS server。
它不会用 `BASE_DOMAIN` 计算 join 参数。`global.base_domain` 只控制应用/Web 命名空间；
`modules.samba_dc.config.domain` 才控制 AD DNS 域、Kerberos Realm 和机器信任。旧配置省略
`samba_dc.config.domain` 时，Samba DC 会为兼容把它回退到 `BASE_DOMAIN`。

Samba DC 的 `application_dns_mode` 只决定应用完整 FQDN 放进 AD zone（`ad_zone`）还是独立
应用 zone（`separate_zone`）；它不改变 FS 使用的 AD 域或 canonical DC FQDN。ANAS LDAP
消费者使用的 `SAMBA_DC_HOST=BASE_DOMAIN` 是指向 `SAMBA_DC_HOST_IP` 的 TLS 服务别名，
Samba FS 不把该别名当作 Kerberos/成员机 canonical name。

因此只改变应用域不得触发 Samba FS leave/join，也不得改写已有机器账号。当前已有
workspace 的服务域和应用 DNS zone 迁移器尚未交付；不要绕过门禁测试这一场景。已
provision 的 `SAMBA_DC_DOMAIN` 不支持原地换域：新 AD 域要求新建目录并重新加入 Samba FS。

运行时接线保持同一身份边界，但把身份与传输分开。Samba FS 位于 macvlan 子接口，不能
直接访问父接口上的宿主地址；Hook 因此从宿主侧 macvlan bridge 的 `VLAN_BRIDGE_IP` 派生
私有的 `SAMBA_FS_DC_TRANSPORT_IP`（没有 bridge 值时兼容回退到
`SAMBA_DC_DNS_SERVER`）。Compose 的初始 resolver 与容器内 `/etc/resolv.conf` 仍使用
DC 原始监听地址 `SAMBA_DC_DNS_SERVER` 和 `SAMBA_DC_DNS_SEARCH`；初始化脚本为该 DNS
地址安装一条以 transport IP 为下一跳的 `/32` 路由。同时，`/etc/hosts` 将 canonical
`SAMBA_DC_DC_DOMAIN` 映射到 transport IP。Kerberos 和 AD 仍只以 canonical FQDN 标识 DC：
`krb5.conf` 的 Realm、KDC FQDN 与 domain mapping 分别来自 `SAMBA_DC_REALM`、
`SAMBA_DC_DC_DOMAIN` 和 `SAMBA_DC_DOMAIN`，不会把 bridge IP 当成 Kerberos 身份；
`smb.conf` 的 workgroup/realm 来自 `SAMBA_DC_WORKGROUP` 与 `SAMBA_DC_REALM`。

每次启动先执行 `net ads testjoin`。已有 trust 有效时立即复用，不执行 join，更不存在
自动 leave 路径；只有 trust 无效时才用 Samba DC 管理员凭据重试 `net ads join`。join 返回
成功后仍必须再次通过 `net ads testjoin`，否则继续重试，不能把未验证的机器账号当成 ready。
随后用短生命周期 Kerberos cache 取得 DC 管理员票据，以 `samba-tool dns` 幂等删除旧 A
记录、写入当前成员地址，并直接查询 `SAMBA_DC_DNS_SERVER` 验证结果；该查询的数据包通过
前述 `/32` 路由跨过 macvlan 隔离。密码只从标准输入进入
`kinit`，不出现在进程参数或日志中。注册或验证失败会阻断启动，避免 FS FQDN 指向旧地址。
健康检查使用 `wbinfo -t` 验证同一份 `smb.conf` 与成员机 trust，不读取应用域或 TLS 服务别名。
因此即使应用域变化导致容器重建，已有 AD trust 仍只会被检查和复用。

DNS server 与传输下一跳都是数值地址，Docker 安装 resolver 和路由时无需先解析 DC 名称，
不形成 DNS 启动环。
Samba DC 是本 Module 的单向依赖且不依赖 Samba FS；若 DC 尚未 ready，join helper 会
等待并再次执行 `testjoin`。DC 恢复后已有 trust 有效就直接返回，只有可达后 trust 仍无效
才进入 join。

并发创建 Home 或锁文件可能改变父目录的状态变更时间。仅 root 拥有的目录在对象、属主、组和模式一致时可完整复核一次 ACL。第二次仍发生变化时拒绝开通。

## Btrfs Home 中的私人用途目录

Home 是独立子卷，从上级目录向内重命名会跨越子卷边界。Provider 确认 Home 登记和真实 UID、GID 后，在已有 Samba 容器内以该用户身份运行一次系统自带的 `/bin/mkdir`，清空附加组，通过继承的 Home 描述符创建获准的私人目录，权限为 `0700`。随后复核目录对象、权限、ACL 和 Home 归属。失败不返回绑定。中断后只接受检查合格的已有目录，绝不对用户可替换的路径执行 root 改属主。

## Btrfs 上的服务器端复制

容器启动时检查 `/userdata` 的文件系统。是 Btrfs 时，全局和 Home 共享的 `vfs objects` 加入 `btrfs`（镜像固定安装同版本的 `samba-vfs-modules`）：客户端请求服务器端复制（例如把 Home 里的文件移到公共目录，跨子卷时只能复制再删除）时改用快速复制，只共享数据块、不重写数据。不是 Btrfs 时不加载该模块，复制会完整读写一遍数据，日志里说明 Home 用量上限不可用。

## 身份与授权数据流

SMB 客户端直接使用目录身份。`FS Share RW`/`FS Admins` 等 Group 控制读写权限；用户和 Group 在 Samba AD/LAM 中管理，不在本 Module 内同步副本。

| 能力 | 当前声明 |
| --- | --- |
| Directory / LDAPS | AD domain / SMB authentication (`users, groups`) |
| IAM | 不支持/不适用 |
| Group | `FS Share RW`, `FS Admins` |
| 目录密码回写 | 不支持/不适用 |

当前没有通用的 `anas user/group/password` 子命令。目录型 Module 会按自身机制自动同步；用户、Group 和目录密码应在 Samba AD/LAM 或具备受限 LDAPS password-writeback 的应用中管理，不能用 `anas config set` 或 `env.<KEY>` 冒充目录操作。

### 目录属性变更的实现侧

README 的目录变更表区分既有 SMB 行为与统一文件准备候选：

- SMB 继续通过 `security = ADS`、Winbind 和现有 idmap 使用域 SID，文件系统保存 UID/GID 与 `security.NTACL`。Provider 必须读取实际映射并做 SID 往返核对，不能把当前 `rid` 配置转换成 Consumer 的 UID 推算接口。
- Provider 显式消费稳定 anchor 属性和只读 LDAPS 凭据，核验域 SID、账号 SID、账号状态、普通人员范围及组；它不建立人员副本。HomeClaim 是特定资产的归属证据，不是脱离 AD 的第二授权来源。
- 当前 `[Home]` 由原生认证会话适配器设置准确的 `/userdata/Home/<账号原名>`，不进行名称变量展开。新准备候选把用户名保留为可读标签，拒绝无可信记录的旧 Home、改名后的路径错配、身份映射或目录对象变化，不自动搬迁或修复。稳定 anchor/SID 不成为公开目录名。
- Winbind 缓存和已建立 SMB 会话不会被一次准备请求替换。统一文件绑定仍需按[目录事件要求](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/directory-event-subscription.md)及[文件接入计划](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/userdata-file-access.md)完成实际撤权；当前没有已验收的事件撤权链，不能因没有人员副本而宣称不适用。

SMB 本身不是 OIDC/SAML Consumer；这不免除新增文件 Provider 对稳定主体、资产归属及授权失效的核验义务。源码或单元测试不能单独证明目录改名、域重建、已有会话和恢复的完整运行判据。

## 管理面与 Secret 生命周期

没有 Web 管理员或本地恢复账号。目录或域加入故障时需恢复 Samba AD 链路。

本 Module 没有声明由 `anas admin local` 管理的账号；`credential` 和 `rotate` 对它不可用。

### Secret 边界

- `SAMBA_DC_ADMIN_PASSWORD`
- `SAMBA_DC_LDAP_BIND_PASSWORD`：文件身份查询使用的只读绑定凭据，不用管理员密码兜底。

生成值和 lifecycle-managed 凭据以稳定逻辑键保存在 workspace 的 `.anas/secrets.yml`（`0600`）；它是受权限保护的明文，不是加密保险库。明文不得写入 README、lock、日志或普通 `config list`。本地管理员名称和 Secret 引用保存在不含密码的 `.anas/local-admins.yml`；Hook 只在所需生命周期阶段取得明文。`bcrypt` 类型只向运行配置持久化 hash，`plaintext_on_bootstrap` 类型通过 `.anas/runtime-secrets/local-admins/<module>/<id>.password` 的 `0600` 临时投影交给应用。snapshot/backup 必须把 Secret Store、账号库存和应用数据保持在同一恢复点。

## 数据库支持

本 Module 不消费或提供关系数据库 Contract。

## 环境变量所有权

### 统一文件身份、SMB 与 Consumer 准备候选

Samba FS 现已登记 `file_access/local_posix` Provider。固定 ensure/inspect/revoke 在已有 `anas_samba_fs` 中执行，使用本成员实际 Winbind，不重跑入域脚本。Hook 导出中立 `ANAS_FILE_ACCESS_LOCAL_POSIX_ROOT`，与实际 `SAMBA_FS_USERDATA_PATH` 一致；消费者不推导 Samba 目录或数字身份。

身份解析经唯一 `anasIdentityAnchor`、二进制 anchor、域/账号 SID、People 范围、禁用/到期状态与实际 Winbind UID/GID/组往返复核。Home 与个人 Downloads/Documents/Media 使用同一 DirectoryPreparer：固定 fd 检查路径对象，受保护 HomeClaim/pending 记录保存稳定归属，不按同名、相同 UID 或已有目录自动认领。

域根唯一性搜索使用 critical 的 LDAP domain-scope control，限定当前域命名上下文。普通 AD 查询可能同时返回匹配人员及其他命名上下文的 referral；这里不跟随转介、不将查询缩窄至 People 来掩盖重名，也不忽略异常结果。控制不受支持、仍返回 referral、重复主体或目录查询失败都拒绝。

实际 Winbind `--user-groups` 可能带有本人 SID 对应的 GID 自映射。解析器仍核对该数字的 SID/GID 往返，但不把本人 SID 作为组授予 Consumer；其余组必须存在于 AD 确认的 tokenGroups/主组，并通过实际映射。未确认的内置组、过期域组、root/重复 GID 或错误反向映射继续拒绝，返回必要组不等于照搬全部 NSS token。

`[Home]` 使用原生 `anas_home` VFS 连接扩展，不再使用 `%U/%u/%D`、`valid users = %U` 或 root-preexec shell。模板只有 root 控制的 `/userdata/Home` 入口；扩展直接读取已认证会话的原始账号、域、SID、Unix UID/GID，以有长度边界的二进制请求调用固定 root-owned CLI 的 `ensure-smb-session`。SID/UID/GID 必须与当前 AD/Winbind 解析一致，准备前后都复核；然后才把连接路径设为准确本人 Home。未通过时不回退到父目录、旧 shell 或同名替代目录。

适配器通过固定可执行文件的已核验 fd 调用，不构造 shell 命令；请求上限2048字节、响应上限1024字节，整体35秒截止，取消或异常退出时回收该子进程。helper只返回已核验的本地Home路径及目录对象；原生侧再次以openat2拒绝链接/跨挂载并核对UID/GID、0700、device/inode。连接禁止guest、force-user和管理身份提权。旧Home没有可信记录仍失败，不自动导入、递归改权限或搬迁。

原生扩展针对固定 Ubuntu Samba `2:4.23.6+dfsg-1ubuntu2.8` 和 SHA-256 固定的官方4.23.6源码编译，使用真实头文件，不复制私有结构体偏移。模块加载还检查完整运行版本字符串及 VFS 接口版本；升级 Samba 时必须同时重建与验证该扩展。编译器/开发包只存在于 Docker build stage，最终镜像只增加 `.so`，不增加常驻服务、用户数据库或后台权限扫描。Module revision 已升至 `4.23.6-r8`，不能使用缺少扩展的旧镜像代替。

独立离线VM已编译并加载原生扩展，真实AD/LDAPS、Winbind、SMB与Consumer验证覆盖普通、空格、单引号、下划线及字面`%U`用户名；`o'brien`与`o_brien`同时存在时目录和内容独立。普通及单引号人员的真实Provider绑定可运行固定Gopeed API下载/重启，并通过SMB读回同一下载文件。错误证书、跨用户、停用和同名目录对象替换继续拒绝。此结果不等于完整FS发布镜像、正式UI/OIDC、hostd网络/正数配额或完整撤权恢复通过；详细基线和最终回归见统一计划§13。

ensure/inspect 的 `prepared` 仅是目录观察，Core 须继续完成应用准备与真实运行核验。revoke 输出 `provider_revoked`，保留数据；它不宣称已停止其他进程。该历史个人子集不包括共享scope；当前共享基础接入见下文。任意Windows ACL、userns/remap、完整事件撤权与恢复仍须独立验证。

Go会话/准备源码在 `modules/samba_fs/fileaccess`，原生VFS与构建脚本在 `samba_fs/native`，Provider清单在 `providers/file_access/provider.yml`。SMB与Consumer仍复用同一个Home核心，初始化只建根、用途按需申请。结果与剩余限制见[统一计划](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/userdata-file-access.md)。

编译阶段使用 Ubuntu 基础镜像的名称解析配置来获取构建依赖和固定源码。最终阶段才安装包含 Winbind 名称解析配置的运行文件。

### 导出

- `SHARE_DIR_NAME`
- `SHARE_ACCESS_MODE`
- `SHARE_GUEST_READ_ONLY`
- `USE_DEFAULT_DOMAIN`

### 显式消费

- `ANAS_TLS_INTERNAL_CA_NAME`
- `SAMBA_DC_ADMIN_NAME`
- `SAMBA_DC_DC_DOMAIN`
- `SAMBA_DC_DNS_SEARCH`
- `SAMBA_DC_DNS_SERVER`
- `SAMBA_DC_DOMAIN`
- `SAMBA_DC_FS_ADMIN_GROUP_NAME`
- `SAMBA_DC_FS_SHARE_RW_GROUP_NAME`
- `SAMBA_DC_REALM`
- `SAMBA_DC_WORKGROUP`
- `SAMBA_DC_LDAPS_SERVER_URL_PORT`
- `SAMBA_DC_LDAP_BIND_DN`
- `SAMBA_DC_LDAP_BIND_PASSWORD`
- `SAMBA_DC_BASE_DN`
- `SAMBA_DC_BASE_USERS_DN`
- `SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE`
- `SAMBA_DC_IDENTITY_ANCHOR_BINARY_ATTRIBUTE`
- `SAMBA_DC_ADMIN_PASSWORD`

依赖闭包不会自动授予全部环境变量。敏感值只有在所有权或 `config.consumes` 明确允许时才进入该 Module 的 Hook/容器作用域。

## Hook、变更与回滚

- Hook command: `go run ./hook`
- `credential_rotate`、`data_migrate` 和 `immutable` 禁止普通编辑；声明的生命周期操作必须更新应用持久状态。
- 本地管理员轮换只在 Module handler 成功后提交生成 Secret；失败会保留或恢复旧应用凭据。

## 测试与实现位置

- [文件身份与个人准备实现](https://github.com/anas-project/ANAS/tree/master/modules/samba_fs/fileaccess)：`go test ./modules/samba_fs/fileaccess/...`。Linux 目录准备测试需要独立临时目录及其声明的权限条件；非 Linux 的拒绝测试或交叉编译不能代替 Linux 执行。
- [统一文件接入用例](https://github.com/anas-project/ANAS/blob/master/test-env/cases/userdata-file-access/README.md)：固定 fixture、反例、命令与覆盖边界；不把本地契约测试记作 SMB/Docker e2e。
- [`main_test.go`](../hook/main_test.go)
- [`domain_wiring_test.go`](../hook/domain_wiring_test.go)
- [`join_ad.sh`](../samba_fs/root/usr/local/bin/join_ad.sh)
- [`register_ad_dns.sh`](../samba_fs/root/usr/local/bin/register_ad_dns.sh)
- [`module.yml`](../module.yml)
- [`docker-compose.yml`](../docker-compose.yml)

## 当前限制

修改主机名需要重新加入当前 `SAMBA_DC_DOMAIN`；修改共享目录名需要迁移文件，普通 apply
不会搬运数据。已有 AD 不支持原地换域，且已有 workspace 的应用域/内部 DNS zone 迁移器
尚未交付。

## 应用目录

不发布独立人员卡片；原因声明在 module.yml 的 applications_not_published。该 Module 的服务协议或管理入口由现有集成方使用。


## 完整镜像构建验证

`r8`的运行阶段显式安装`krb5-user`、`bind9-host`，避免入域/DNS登记隐式依赖推荐包。构建镜像替换同时处理Ubuntu archive/security与ARM64 ports源；原始签名仍由APT核验。`SAMBA_SOURCE_URL`允许使用离线源码镜像，但Dockerfile内固定SHA-256不随URL改变，不允许跳过源码校验。

`file-access-install --release-build-bundle`用精确Dockerfile的全部阶段分别构建ARM64与AMD64，再用镜像自带的默认入口、配置、CLI及原生扩展运行隔离域成员测试；不挂载替代产品二进制。构建工具只存在于临时VM及build stage。AMD64运行使用ARM64 VM中的QEMU用户态模拟，不能写成物理AMD64宿主验收。镜像仅导入临时Docker，不推送或部署既有服务；本轮准确结果与镜像ID见统一计划§14。

DC DNS地址与传输地址相同时不必建立额外宿主路由，也不要求无用的default route；两者不同时仍检查合法接口并添加准确的/32路由，不能静默忽略需要的网络配置。

ARM64完整镜像和原始入口的AD/SMB检查已通过。后续AMD64诊断确认DNS登记已完成，原host工具在读回时退出139；现在使用已有Samba DNS库进行真实协议读回。该修复后的用户态模拟还暴露文件描述符执行失败，不能改成按路径执行或放宽检查来迁就模拟器。原生x86 KVM的独立结果见统一计划§16，构建、模拟运行与原生运行分别记录。

### DNS 注册的失败诊断

DNS 注册将 Kerberos 取票、首次 RPC 查询、删除旧 A 记录、新增 A 记录、最终 RPC 查询和 DNS 读回分开记录。失败日志只包含固定阶段、数值退出码和白名单错误类别，不输出原始工具消息、密码、命令参数或票据路径。临时输出及独立 Kerberos 缓存放在私有临时目录，退出时清理；只有首次查询明确报告记录不存在才允许创建，认证、连接或程序错误不会触发盲目更新。任何必需步骤失败仍阻止服务启动。

DNS 读回使用镜像已有的 Samba DNS 编解码库，不再依赖 `host` 进程。它只向配置的数字 IPv4 DC 的 UDP 53 端口发送带随机事务号的 A 查询，等待最多5秒；应答事务号、问题和回答的名称/类型/类、唯一目标地址及完整报文必须匹配。错误、截断、多地址、超时或其他来源都拒绝，没有 hosts/NSS 回退，也不以成功的 RPC 查询替代真实 DNS。无需新增 Python 包或常驻组件。

### 原生AMD64验证边界

原生x86 KVM中的当前完整镜像已通过原始入口的机器信任/DNS、LDAP与Winbind、原生Home和个人文件检查，包含空格、单引号、下划线及字面%U人员。安全描述符执行无需改变，模拟器中的ENOENT并非原生结果。临时客户机正常退出、端口/磁盘回收，物理宿主Docker/网络/路由等基线未变。准确构建输入、镜像和二进制摘要见统一计划§16；这不是完整UI/OIDC、公共共享或运行撤权恢复通过，也没有推送发布镜像。

### 公共用途目录的基础权限接入

`ensure/inspect`现可处理`scope=shared`，仍使用原请求/结果及原准备状态。共享目录名、模式、访客选项与角色组名只从Provider受信安装配置读取。两个安全组先由域内唯一sAMAccountName查询确认group类型、security标记及同域SID，再经当前Winbind的SID→GID→SID往返映射；域普通用户使用已验证域SID的Domain Users组。准备前后再次解析，组替换、映射变化或不完整目录事实均拒绝。SMB访客开关不产生Web匿名授权，nobody不能作为已认证Consumer身份。

普通用户在`all_read_group_write`模式只能获得明确的read_only申请；read_write直接拒绝，不暗中降级。写入组和文件管理员可以申请RW，但仍按本人实际UID/组访问，不获得SMB管理员root身份。主动只读的写入者也必须通过内核RO挂载访问，底层ACL不能突破这一限制。

共享根须已由原Samba初始化为root拥有、实际写入组、2770及准确访问/default ACL。普通文件系统在 root 控制的暂存目录内设置权限。Btrfs 共享子卷则在已核验的共享根内以随机名称独占创建目录，继承写入组和访问、默认 ACL，只核验，不修改属主或补写权限。两种路径均登记目录对象，使用不覆盖目标的重命名发布；根、角色归属、用途inode及pending信息放在现有root私有准备journal，不保存第二套成员名单。原用途无归属记录、被替换、默认ACL丢失、mask偏离或有Windows ACL元数据时拒绝，不接管或递归修权限。共享模式变化导致旧用途ACL不符时保持关闭，不以普通ensure自动迁移旧权限；已有正式事件撤权范围仍须独立完成。

Core和运行守护仍核验准确source/target、dev/inode、当前权限摘要、实际UID/组以及RO；共享目录owner允许root与实际共享组的2770基础profile，私人0700规则不变。新普通文件需用不会压缩共享mask的创建方式并继承默认ACL，显式0600是收窄权限的反例，不能把“有默认ACL”当成所有应用都能共同写。真实四组合、通用Consumer和SMB的结果与失败见[文件计划§32](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/userdata-file-access.md)；不代表Gopeed公共下载目标、完整镜像发布或运行中撤权已验收。
