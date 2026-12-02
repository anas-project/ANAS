---
doc_type: research
status: proposed
created: 2026-11-02
updated: 2026-11-03
evidence_as_of: 2026-11-02
---

# Jellyfin 接入 ANAS 可行性

> 状态：2026-11-02 用户确认仅接入 OIDC；2026-11-03 选择独立的用户私有文件区，供不能使用 Samba FS 个人目录的 Module 使用。具体插件、私人库自动配置和补丁方案尚未确定。未创建 Module、部署服务或进行实机验收。上游版本和维护状态核查于 2026-11-02。

## 1. 结论

**值得接入，但“能播放”和“满足 ANAS 身份与生命周期要求”是两个完成条件。** 服务层可以保持简单：单个 Jellyfin 容器、内置 SQLite、只读媒体目录，复用 Traefik、证书、应用目录和 ANAS 备份；无需新增 PostgreSQL、Redis 或独立媒体管理服务。

2026-11-02 用户确认 **仅接入 OIDC**，Jellyfin 不接 LDAP 登录或目录预配；LDAP 比较保留为研究背景。原生客户端建议验证 Quick Connect：在已认证设备上输入配对码、授权电视或手机登录，不是让电视直接执行 OIDC。当前值得验证的候选是 `aussierk/jellyfin-plugin-oidc v2.1.0.1`：已有主体绑定和后台登出代码，但仍有会话粒度与恢复边界，不能直接认定满足 ANAS 验收。插件补丁和私人库自动配置仍是待定提案。

官方 LDAP 插件可用目录密码登录，客户端路径更直接，但其 `v24` 源码存在身份键未命中时按同名账号重新绑定的分支；还缺少 ANAS 目录事件消费。仅填写 LDAP 地址和用户过滤器不足以完成正式接入。常见教程采用的 `9p4/jellyfin-plugin-sso` 已归档，不建议作为新集成的默认依赖。[LDAP 固定源码](https://github.com/jellyfin/jellyfin-plugin-ldapauth/blob/v24/LDAP-Auth/LDAPAuthenticationProviderPlugin.cs)、[OIDC 固定版本](https://github.com/aussierk/jellyfin-plugin-oidc/releases/tag/v2.1.0.1)、[原 SSO 仓库](https://github.com/9p4/jellyfin-plugin-sso)。

| 范围 | 复杂度判断 | 主要成本 | 本次建议 |
| --- | --- | --- | --- |
| 本地账号、只读媒体、手动添加服务器地址 | 低 | 一个应用服务，挂载、代理、初始化与恢复 | 可作为播放和存储的隔离验证基线；不代替统一身份接入 |
| OIDC、Web 与支持 Quick Connect 的客户端 | 中 | 固定认证插件，IAM 绑定、角色、Secret 和真实客户端验证 | 优先做可行性验证 |
| 完整账号生命周期、精确会话撤销、重启恢复 | 高 | IAM 与应用分别持有会话；插件映射文件、设备令牌和重试必须一致 | 先验证缺口；需要补丁或新增状态协调时再确认设计 |
| LDAP 与 OIDC 双入口、额外目录同步、所有客户端 | 高 | 双认证链路、目录事件游标、账号绑定及撤权范围叠加 | 用户已明确排除，本次不实施 |

完整接入评为 **B：有明确适配成本，适合先验证身份链路**。主要风险在认证插件和会话语义，不在容器数量。

## 2. 范围、基线与证据等级

本研究针对已指定的 Jellyfin，不做 Plex、Emby 等媒体产品的全市场排名。目标是 Linux + Docker Engine/Compose v2 的 ANAS 部署，面向家庭或小团队的电影、剧集、音乐浏览和播放。验证架构目标为 `amd64` / `arm64`，但本次未检查具体镜像的多架构 manifest 或运行结果，不能据官网“多架构”表述承诺每种平台的 GPU 功能。

初始建议范围是现有文件库、Web 与原生客户端、单节点服务。下载器、索引器、自动追剧、直播录制、DLNA、跨机转码和高可用不纳入默认拓扑。Jellyfin 与现有 Immich 的定位互补：前者读取整理好的媒体库，后者承担照片上传、移动备份和相册等任务，不建议为了接入 Jellyfin 迁移 Immich 媒体。

初始研究的本地读取基线为 HEAD `6e6a777ed6e9765ad2aca4222851b7a5ed1dd4ac`，工作区含大量未提交修改。文中本地事实来自当时实际文件，不表示该提交单独包含所有观察结果。2026-11-03 补充独立私有文件区方向并复核本地存储和身份规则；本次只维护研究、候选架构及文档入口，不改变现有需求、计划或运行配置。

证据分为“官方文档说明”“固定版本源码观察”“接入推断”“待实测”。源码能证明分支存在，不能替代真实登录、令牌撤销、GPU 和恢复验收。

| 对象 | 本次核验基线 | 结论与限制 |
| --- | --- | --- |
| Jellyfin Server | `v12.4`；API 返回的最新稳定发行发布于 2026-10-26 UTC，源码树 `83d0d0e7f76e23e2e085c8ff67d28b772d35967d` | 作为研究源码基线；不是已接受的 ANAS 镜像版本 |
| 官方 LDAP Authentication | `v24`，2026-09-08 UTC；`targetAbi: 12.0.0.0`，`.NET 10` | 可作为 12.x 候选组合；ABI 声明不代替 12.4 装载与登录测试 |
| aussierk OIDC | `v2.1.0.1`，2026-09-18 UTC；`targetAbi: 12.0.0.0` | 本次深入读取身份与登出实现；未编译、未部署 |
| K0lin SSO | 最新稳定发行 `v5.1.1`，2026-09-09 UTC；主分支仍维护 | 当前 README 仍标 alpha，说明 5.1+ 面向 Jellyfin 12；未逐文件审核该发行 |
| 9p4 SSO | API `archived: true`；README 明确停止维护 | 不作为新接入默认依赖 |

版本来源：[Server 12.4](https://github.com/jellyfin/jellyfin/releases/tag/v12.4)、[LDAP v24](https://github.com/jellyfin/jellyfin-plugin-ldapauth/releases/tag/v24)、[LDAP 构建声明](https://github.com/jellyfin/jellyfin-plugin-ldapauth/blob/v24/build.yaml)、[OIDC 元数据](https://github.com/aussierk/jellyfin-plugin-oidc/blob/v2.1.0.1/Jellyfin.Plugin.OIDC/meta.json)、[K0lin 发行](https://github.com/K0lin/jellyfin-plugin-sso/releases/tag/v5.1.1)。动态维护状态来自各仓库 API；最近 push 只是维护信号，未据此评定测试质量或维护团队规模。

Jellyfin 的官方定位是自由软件媒体系统，没有高级功能许可证分层。Server 的固定版本根许可证为 GPL v2 文本，LDAP 插件为 MIT，所比较的第三方 SSO/OIDC 插件声明 GPL v3；打包发布时仍须按实际分发的各组件保留许可证和源码来源，不把根仓库许可证当成全部依赖的许可证。[产品说明](https://jellyfin.org/docs/general/about/)、[Server LICENSE](https://github.com/jellyfin/jellyfin/blob/v12.4/LICENSE)、[LDAP LICENSE](https://github.com/jellyfin/jellyfin-plugin-ldapauth/blob/v24/LICENSE)、[OIDC LICENSE](https://github.com/aussierk/jellyfin-plugin-oidc/blob/v2.1.0.1/LICENSE)。

## 3. 服务、网络与文件库

### 最小运行组合

官方提供 `jellyfin/jellyfin` 和 `ghcr.io/jellyfin/jellyfin`，常用容器目录为 `/config`、`/cache` 和媒体挂载。服务采用本地 SQLite；本次没有发现可直接替代为 ANAS PostgreSQL 的受支持标准部署路径。数据库 Provider 扩展结构的存在不等于已有可用 PostgreSQL 适配。[容器说明](https://jellyfin.org/docs/general/installation/container/)、[数据库配置](https://jellyfin.org/docs/general/administration/configuration/#database)。

建议候选数据流：

```text
Web / 手机 / 电视 ──HTTPS──> 现有 Traefik ──> Jellyfin:8096
                                              ├── /config：状态与 SQLite
                                              ├── /media：只读媒体文件
                                              └── /cache：可丢弃缓存与转码工作文件
浏览器登录 ──> 现有 IAM ──OIDC 回调──> Jellyfin 认证插件
```

这些是接入建议，不是当前可执行配置。实现时固定服务、Web、FFmpeg 与插件的已验证组合，记录镜像 digest，不使用浮动 `latest` 或开机自动安装最新版插件。沿用 ANAS 发布镜像与冻结 deployment 模型；需要附加插件或 CA 时优先薄封装上游镜像，不新增运行时构建步骤。

### Traefik 与客户端

建议使用独立子域名，复用当前 Traefik HTTPS 入口和专用 Docker 网络，内部转发到 8096。验证 WebSocket、Range 请求、拖动进度、长时间播放及代理超时；不在整个 Jellyfin API 前附加浏览器跳转式 ForwardAuth，否则原生客户端还需要额外支持该认证流程。

Jellyfin 要配置准确的 `Known Proxies` 才会接受代理转发的来源信息。应按 ANAS 实际代理地址与信任边界生成，不能信任所有来源。官方还提示请求 URL 可能含 `api_key`，因此接入时应检查现有 Traefik 访问日志是否记录查询串，避免令牌进入普通日志。[反向代理说明](https://jellyfin.org/docs/general/post-install/networking/reverse-proxy/)。

普通原生客户端可以手动填写 HTTPS 地址。UDP 7359 自动发现与 Web 入口是不同路径；DLNA 又需要额外插件、同子网发现和 UDP 1900，官方 Docker 指南要求 host 网络。不能因为需要电视播放就默认开启 DLNA、host 网络或路由器端口自动映射。[容器网络说明](https://jellyfin.org/docs/general/installation/container/)、[DLNA 说明](https://jellyfin.org/docs/general/post-install/networking/dlna/)。

### 媒体挂载和权限

建议首选同宿主已有媒体目录的只读 bind mount，只暴露明确选择的子目录。这样无需把普通媒体复制到另一份库，也不应为本机文件绕行 SMB。远端 SMB/NFS 需要先由宿主挂载；Jellyfin 按文件系统读取，不把对象存储当原生媒体接口。数据库应保留在本地存储。[存储说明](https://jellyfin.org/docs/general/administration/storage/)。

只读挂载只防止写入，**不会让 Jellyfin 自动继承每个人的 Samba 文件 ACL**。容器以服务 UID/GID 读取文件，用户能看哪些库仍由 Jellyfin 权限决定。不能挂载整个私人共享根目录再假设登录身份会自动限制文件访问。初次建库应显式限定目录和默认访问组，检查新用户默认可见库、下载和删除权限。

运行用户需要目录遍历和文件读取权限，不应为了扫描媒体递归修改共享目录所有者。外部盘缺失时还要防止被当成空库继续维护：官方提示部分维护任务会清除不可用存储中的库条目。建议验证挂载失败、重新挂载及禁用误清理的处理方式，而不是在缺盘时自动创建同名空目录。

## 4. 认证路线比较

| 路线 | 用户体验 | 已有证据 | 对 ANAS 的主要缺口 |
| --- | --- | --- | --- |
| Jellyfin 本地账号 | Web、原生客户端直接登录 | 原生能力 | 与目录账号独立，仅适合基础验证或明确接受独立账号的部署 |
| 官方 LDAP 插件 | 各客户端输入目录用户名和密码 | `v24` 可配置 UID 属性、自动建号、库权限与管理过滤器 | 同名回退重绑定；不继承 IAM MFA/Passkey；目录事件与既有会话撤销需适配 |
| 9p4 SSO | Web SSO，其他设备依赖 Quick Connect 等路径 | 原仓库 README | 已归档，并明确缺少 logout callback |
| K0lin SSO | OIDC/SAML + Web/Quick Connect | 主分支 README、5.1.1 发行 | 仍标 alpha、无 logout callback、同名账号行为需审核；不作为优先项 |
| aussierk OIDC | Web SSO，配对码授权原生客户端 | `v2.1.0.1` 有主体映射、角色映射、后台登出 | 重启和 Quick Connect 的会话范围、旧映射恢复、应用发起退出待验证 |
| 入口 ForwardAuth | 可保护兼容浏览器的入口 | 代理认证与应用会话是两套机制 | 不自动绑定 Jellyfin 用户、媒体权限和客户端令牌，不作为完整身份方案 |

插件能力来源：[官方 LDAP](https://github.com/jellyfin/jellyfin-plugin-ldapauth/blob/v24/LDAP-Auth/Config/PluginConfiguration.cs)、[K0lin 当前说明](https://github.com/K0lin/jellyfin-plugin-sso)、[原 SSO 限制](https://github.com/9p4/jellyfin-plugin-sso#limitations)、[OIDC 配对流程](https://github.com/aussierk/jellyfin-plugin-oidc/blob/v2.1.0.1/QUICK-CONNECT.md)。

### 4.1 LDAP：有稳定 UID 配置，但同名回退仍是阻碍

`v24` 的 `Authenticate` 先按 `LdapUidAttribute` 查询插件的 `LdapUsers` 映射，再取得 Jellyfin 用户 ID；未找到时，会按 `LdapUsernameAttribute` 查找同名 LDAP 管理账号并写入新的 UID 关联。因此可以候选配置 `LdapUidAttribute=anasIdentityAnchor`、用户名使用 `sAMAccountName`，但**配置 anchor 不能关闭同名回退**。旧目录账号被删除、同名新人获得新 anchor 时，该分支可能继承旧应用身份。这是固定源码观察，尚未做攻击或登录复现实验。

同一源码还会在已有用户登录时刷新用户名和管理员标志，故不能仅根据 README 的“创建用户时设置”断言角色永不更新；但登录时更新仍不等于目录事件到来后立即撤权。[认证实现](https://github.com/jellyfin/jellyfin-plugin-ldapauth/blob/v24/LDAP-Auth/LDAPAuthenticationProviderPlugin.cs)。

如选择 LDAP，至少需验证 LDAPS CA、APP 组与嵌套组过滤、anchor 缺失拒绝、旧用户名回收、目录停用和旧设备令牌。建议保持 `SkipSslVerify=false`，关闭插件改密路径，沿用 ANAS 的目录改密入口，不给媒体应用额外目录写权限。插件持久配置含账号映射，不能每次启动用静态 XML 覆盖；Secret 与映射必须分别按其实际职责处理。[配置字段](https://github.com/jellyfin/jellyfin-plugin-ldapauth/blob/v24/LDAP-Auth/Config/PluginConfiguration.cs)。

此路线适用既有 `DIRKEY-R-001/002/003/010` 及 `DIRSYNC-R-002/007/013`。正式方案不能用“下次登录失败”替代事件订阅和现有会话撤销。若需修改上游插件，必须先按仓库[上游补丁规则](/developer/module-development#上游源码补丁)取得确认；本研究未创建补丁。

### 4.2 OIDC：优先验证 aussierk 固定版本，不能只看功能列表

`v2.1.0.1` 的 `UserSyncService` 优先按 Provider 与 `sub` 查找映射，`UserProviderMapStore.BindOidcLogin` 对已有映射检查 Provider/主体冲突。配置默认关闭 `MigrateLocalUsers` 和 `LinkExistingUsersByEmail`。这比仅靠用户名建立关系更接近 ANAS 要求，但仍有旧映射、同名查找及丢失映射后补建的兼容路径，需要验证恢复与账号回收；不能承诺所有状态都严格只认 anchor。[用户同步](https://github.com/aussierk/jellyfin-plugin-oidc/blob/v2.1.0.1/Jellyfin.Plugin.OIDC/Services/UserSyncService.cs)、[映射存储](https://github.com/aussierk/jellyfin-plugin-oidc/blob/v2.1.0.1/Jellyfin.Plugin.OIDC/Services/UserProviderMapStore.cs)。

建议验证配置：沿用 ANAS IAM binding，要求 `sub=anasIdentityAnchor`；用户名和显示信息仍用人类可读属性；关闭自动本地账号迁移、邮箱关联；明确 APP 访问组和媒体库角色，不给默认角色管理员权限。插件有单独的 `AllowedGroups`，空列表允许所有已认证主体，不能把“用户通过 IAM 认证”误当“有该应用访问权”。Secret 可通过挂载文件间接读取，候选复用 ANAS Secret 管理。[固定配置](https://github.com/aussierk/jellyfin-plugin-oidc/blob/v2.1.0.1/Jellyfin.Plugin.OIDC/Configuration/PluginConfiguration.cs)、[凭据说明](https://github.com/aussierk/jellyfin-plugin-oidc/blob/v2.1.0.1/CONFIGURATION.md)。

后台登出已有真实实现，但有三项明确边界：

1. Web 登录建立的设备会话关联主要存在内存；重启后退回持久用户映射，可能撤销该用户全部令牌，超出单个 `sid`（IAM 会话标识）的范围。
2. 持久映射只保留最近登录的 `sid`；仅含旧 `sid` 的通知可能匹配不到，而返回 HTTP 200。Quick Connect 设备也走用户级回退，不能从 Web 会话测试推导其精确撤销成立。
3. 已读 `OidcSessionEndedConsumer` 只删除本地关联记录，没有调用 IAM 结束会话；本次未确认应用发起的标准 RP-Initiated Logout。后台通知能力不能表述成双向登出已完成。

这些是文档明确限制和固定源码观察，不是已完成的 ANAS 故障复现。[安全边界](https://github.com/aussierk/jellyfin-plugin-oidc/blob/v2.1.0.1/SECURITY.md)、[登出控制器](https://github.com/aussierk/jellyfin-plugin-oidc/blob/v2.1.0.1/Jellyfin.Plugin.OIDC/Api/OidcController.cs)、[会话结束处理](https://github.com/aussierk/jellyfin-plugin-oidc/blob/v2.1.0.1/Jellyfin.Plugin.OIDC/Services/OidcSessionEndedConsumer.cs)。

源码与部分迁移文档还有差异：迁移文档称关闭 `MigrateLocalUsers` 时既有本地用户仍可 SSO；固定 `UserSyncService` 实际会拒绝这种账号。接入应以固定代码和测试为准，不照搬迁移教程。[迁移文档](https://github.com/aussierk/jellyfin-plugin-oidc/blob/v2.1.0.1/MIGRATION.md)。

### 4.3 客户端与双接入边界

官方 Quick Connect 当前列表包括 Android、Android TV、iOS、Swiftfin、Roku、WebOS 等，但并非每个客户端支持，且“登录”和“授权其他设备”是不同能力。候选测试应列出实际客户端版本；不把 Android TV 的结果推广到 Kodi、所有电视系统或所有第三方客户端。[官方客户端矩阵](https://jellyfin.org/docs/general/server/quick-connect/)。

OIDC 插件可使用现有 Casdoor/LLNG 的通用协议，但上游示例未证明 ANAS 这两个固定 Provider 的兼容性；应逐一验证发现地址、CA、组 claim、回调和登出通知。不能按 Provider 名称在 Jellyfin Module 中新增私有配置分支。

2026-11-02 用户明确选择仅 OIDC，解决了本主题此前的双接入范围待定项：Jellyfin 不直接连接 LDAP，不承担 LDAP 目录预配，也不安装 LDAP 认证插件。此决定仅适用于本次 Jellyfin 接入，不修改其他 Module 的 `DIRSYNC-R-014` 要求。目录状态继续由现有 IAM 处理；Jellyfin 仍需满足主体绑定、应用授权和既有会话撤销要求，不能因省略 LDAP 就省略账号停用后的撤权验证。

## 5. GPU、转码与资源

Direct Play 是原样发送文件；Remux 只更换封装；Direct Stream 转换音频、保留视频；Transcode 会重新编码视频。能否直播放取决于容器格式、视频/音频编码、字幕、客户端和带宽，不能只看文件后缀。GPU 主要缓解视频转码，不代表字幕烧录、音频处理和扫描都不耗 CPU。[转码说明](https://jellyfin.org/docs/general/post-install/transcoding/)、[硬件加速](https://jellyfin.org/docs/general/post-install/transcoding/hardware-acceleration/)。

建议先以直播放验证功能，再单独验证目标 Linux 主机的 GPU。Intel QSV/VA-API 是优先调查路径：官方镜像提供相关用户态驱动，但还需要宿主驱动、实际 render 设备、对应数字 GID 和 Jellyfin 编码配置。只传递必要设备，不以 `privileged` 作为常规方案；不能硬编码所有宿主都使用 `/dev/dri/renderD128` 或 GID 122。[Intel 容器指南](https://jellyfin.org/docs/general/post-install/transcoding/hardware-acceleration/intel/#official-docker)。

NVIDIA 路线还涉及宿主驱动和容器运行时配置，ARM 的转码能力则取决于具体 SoC、内核与驱动；二者需独立确认，不能从镜像可运行推断转码可用。暂不引入跨机转码服务或通用 GPU 调度层。

本次未采集目标主机 CPU/GPU、可用内存、媒体编码和并发量，因此不承诺转码路数或最低资源。测量应同时记录起播时间、转码速度、CPU/GPU、峰值内存、临时盘占用和出口带宽，并覆盖字幕烧录与 HDR 转 SDR。转码临时文件可能很大，不应默认使用占满内存的 tmpfs；应复用 ANAS 临时目录容量预检。[硬件选择](https://jellyfin.org/docs/general/administration/hardware-selection/)。

## 6. 数据、备份和升级

| 数据 | 候选位置 | 恢复语义 |
| --- | --- | --- |
| Jellyfin `/config`：SQLite、库配置、权限、观看进度、插件配置与身份映射 | `${DATA_PATH}/jellyfin/config` | 必须共同备份与恢复；不能只保存扫描索引 |
| 独立、可脱离应用使用的原始媒体文件 | 原有受管 `userdata/` 媒体目录，只读挂载 | 媒体与应用配置分别说明备份边界；应用回滚不删除新增原件 |
| 其他 Module 管理的媒体或远端盘 | 保留原有数据所有权 | 不能因被 Jellyfin 读取就重分类或宣称 ANAS 已覆盖备份 |
| 可重建缓存、转码工作文件 | `temporary_directories` 挂到独立工作路径 | 不进入备份；需验证空目录启动、重建和停止后的清理 |
| 后续可能启用的录制、字幕写回、NFO 等 | 本次未选定 | 引入写入后重新评估所有权、一致恢复和权限 |

这遵循仓库按恢复语义区分 `data/` 与 `userdata/` 的规则。媒体能从文件重建索引，不意味着用户观看进度、共享权限和插件映射也能从媒体重建。尤其 OIDC 映射文件应与 Jellyfin 用户数据库保持匹配恢复点。缓存范围要依据固定配置确认，不能把 `/config` 中的所有生成文件都视为可丢弃内容。[ANAS 持久数据规则](/developer/module-development#持久数据归属)。

Jellyfin 官方明确不支持直接降级数据库；新版启动迁移之后，回旧版本需要恢复备份。ANAS 候选路径应复用停写、捕获和恢复顺序，绑定旧镜像与旧数据恢复点。官方内置备份可作为辅助，但不能据其存在省略外部媒体、插件配置和 ANAS Secret 的覆盖检查。[上游备份说明](https://jellyfin.org/docs/general/administration/backup-and-restore/)、[ANAS 备份说明](/guide/backup-and-restore)。

数据库建议置于本地 SSD。外部挂载、符号链接或嵌套子卷是否进入实际备份必须另行核对。恢复测试要验证可登录、用户 ID 与库权限不变、播放进度和插件映射完整，以及媒体路径仍有效；不能只检查容器健康。

### 私人目录由谁配置

Jellyfin 的原生模型是管理员添加服务器目录为媒体库，再给账号分配库访问权限；OIDC 登录本身不会为每个人自动创建磁盘目录或私人媒体库。前述 `userdata/media/` 以及会话中的 `media/alice/`、`media/bob/` 都是布局示例，不是 Jellyfin 默认路径或 ANAS 已实现的配置。[媒体库管理](https://jellyfin.org/docs/general/server/libraries/)、[用户库权限](https://jellyfin.org/docs/general/server/users/adding-managing-users/#library-access)。

沿用原生功能时，由管理员一次性指定私人目录、创建库并只授权对应普通用户；普通用户不需要自己填写服务器路径。配置后向指定目录放入媒体，完成扫描即可在有权限的账号中显示。仅按目录名称或 Samba 文件所有者，不能自动推导 Jellyfin 授权；“私人”指其他普通用户无访问权，不表示服务管理员无法管理这些数据。

2026-11-03 用户选择在 Samba FS 个人目录之外划分统一的用户私有文件区，供不适合使用 Home 的 Module 访问。建议默认根目录为 `${USER_DATA_PATH}/private/`，每人分配稳定的独立子目录，再按授权向 Jellyfin 只读开放媒体子目录。目录布局、身份绑定、Module 权限及恢复边界集中记录在[用户私有文件区提案](/architecture/user-private-files)；这不是 Jellyfin 原生默认值或当前已生效配置。

独立文件区的方向已确认，自动创建 Jellyfin 私人库仍需新增接入逻辑，处理建库、账号绑定、授权及恢复一致性。选定新区域不意味着已有自动分配、文件上传入口或媒体库预配；这些实现尚未确定。文件直接由 Jellyfin 扫描读取，无需复制一份到所谓的“Jellyfin 账户存储”。

## 7. 与当前 ANAS 的衔接

| 已读本地事实来源 | 可以复用的基础 | 不能据此宣称的能力 |
| --- | --- | --- |
| `modules/immich/module.yml`、`docker-compose.yml` | `media` 应用分类、域名、IAM capability、Traefik 标签与网络惯例 | Immich 的认证、数据库或 GPU 行为自动适用于 Jellyfin |
| `modules/nextcloud/module.yml` | directory/iam 声明分离，`identity_key: anasIdentityAnchor` | Jellyfin 已有 LDAP 预配或双接入实现 |
| `contracts/identity/README.md` | 现行 IAM 使用 capability、binding 和 Hook | 该文档仍标 pending 的 identity Contract 已可调度 |
| `internal/runner/backup_txn.go`、备份指南 | 现有备份停启事务和恢复机制 | 新媒体目录及插件映射已经进入覆盖范围 |
| Module 开发标准、`temporary_directories` | 工作目录生命周期、权限和容量预检 | 尚未实施的 `persistent_directories` 草案可以直接用于 manifest |
| 目录身份键、目录事件和双向登出要求 | 已有跨 Module 约束 | 新插件已通过这些约束，或可自行缩小验收范围 |

实现候选是普通 Compose Module。保留现有能力解析、Secret、应用目录与备份入口，不增加独立数据库、网关或控制平面；Jellyfin 参数留在 Module 内。若确实需要目录事件消费者或持久会话协调，应先说明为什么插件配置不足、增加哪些状态和故障处理，再确认高复杂度部分。

初始化不能只靠人工访问向导后宣称“零配置”。`v12.4 StartupController` 提供初始用户和完成向导接口，但部分旧配置接口已标弃用，且已有初始密码时拒绝再次设置。后续需验证受限初始化、生成恢复管理员凭据、向导关闭、断点重试及重复 apply 不覆盖用户数据；不能直接修改 SQLite 绕过应用接口。[初始化源码](https://github.com/jellyfin/jellyfin/blob/v12.4/Jellyfin.Api/Controllers/StartupController.cs)。

应用目录可登记用户入口和独立管理入口，但门户可见性不代替 Jellyfin 侧授权。恢复管理员应由 ANAS 管理凭据路径保存和轮换，不能让认证插件按同名用户接管。

现有跨 Module 要求：[目录身份键](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/directory-identity-key.md)、[目录事件](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/directory-event-subscription.md)、[OIDC/SAML 双向登出](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/module-iam-bidirectional-logout.md)。这些链接用于仓库导航；本次判断使用前述工作区文件。

## 8. 后续验证问题与决策边界

下表是研究建议，不是已经确认的新增需求矩阵，也不是实施进度。确定范围后，将验收标准写入配对需求，执行证据留在计划。

| 需要回答的问题 | 建议实验 | 影响的决定 |
| --- | --- | --- |
| 固定服务与插件组合能否运行 | Linux 固定镜像装载；记录 digest、插件校验和和实际 ABI | 发布组合，不以官网版本号代替制品证据 |
| 账号是否始终属于同一个 anchor | 改名、改邮箱、同名重建、缺失 anchor、映射丢失/恢复；保留原观看记录对比 | 是否可配置解决，还是需要上游修复 |
| Web 与原生客户端能否统一登录 | Casdoor/LLNG 分别测；Web、Android TV、iOS/Swiftfin 的实际版本与 Quick Connect | 首版支持的客户端范围 |
| 撤权是否作用于旧令牌 | 停用、删号、移出组后重放旧 token、继续取媒体和分片；同时检查其他用户 | 是否满足既有撤权要求 |
| 会话粒度和重启后撤销是否正确 | 同用户多设备、多 `sid`、重启后旧 `sid`、Quick Connect；查最终访问结果 | 可否承诺后台登出；是否需要额外持久状态 |
| 应用退出是否联动 IAM | 应用本地退出、IAM 发起退出、Provider 不可用分别测 | 按实际能力登记，不能伪造标准 logout endpoint |
| 本地文件和权限是否合适 | 只读库、个人库隔离、中文路径、缺盘及重新挂载 | 挂载范围和库授权策略 |
| 目标硬件够不够 | 直播放、降码率、字幕烧录、HDR、并发、临时盘不足 | GPU 和资源范围；不提前承诺转码路数 |
| 能否可靠维护 | 中断初始化、重复 apply、升级失败、旧数据恢复、插件映射恢复 | Module 生命周期及备份策略 |

在已确认的 OIDC-only 范围内，建议首先用隔离实例验证 OIDC 候选的身份、重启和 Quick Connect 撤权，再决定是否进入正式 Module 实现；基础播放与文件挂载可独立验证。LDAP 插件的同名回退与直接目录事件消费不再是本次实施项。如果要求全客户端免密码和精确双向会话退出，则当前证据不足以承诺直接靠配置完成。独立用户私有文件区的方向已确认；私人媒体库由管理员配置还是由 ANAS 自动创建，仍是独立待定项。

本次没有实际拉取镜像、安装插件、连接生产 IAM/LDAP、创建用户、播放媒体、运行 GPU 或执行备份恢复。未核验的候选分叉不作为成熟依赖推荐；未访问成功的补充分叉仓库不影响以上固定源码结论。
