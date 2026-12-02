---
doc_type: research
status: proposed
created: 2026-11-03
updated: 2026-11-03
evidence_as_of: 2026-11-03
---

# Web 下载器与 ANAS 用户隔离可行性

> 状态：选型研究与改造建议。2026-11-03 已完成两用户、独立进程沙箱与标准认证入口的真实下载/隔离 PoC，见第 10 节；未创建正式 Module、修改上游下载器或实现 ANAS IAM 接入。源码结论、限定范围实测与生产验收分别记录。

## 1. 结论

**Gopeed 的每用户独立实例已通过基础隔离 PoC，建议优先作为正式接入候选，保留 aria2 + AriaNg 作为传统协议覆盖更广的备选。** 当前没有核实到一个成熟、可以原样接入 ANAS，同时完整满足 HTTP(S)、BT、广泛扩展协议、稳定身份、多用户任务及文件隔离的现成组合。

这不代表没有多用户项目：aMuTorrent 已有任务归属与代理登录；MLDonkey 早已有文件所有者、组及每用户完成目录；Flood 支持每个账号配置不同下载后端。但它们分别存在 HTTP 普通文件下载缺口、维护与旧协议栈成本，或依赖多个后端且文件访问边界不完整的问题。不能把“能建多个账号”直接当成满足本次隔离目标。

| 场景 | 建议 | 关键取舍 |
| --- | --- | --- |
| 首个 ANAS Web 下载模块：HTTP(S)、BT、磁力，兼顾电驴 | **A：每用户 Gopeed** | HTTP(S)/BT 与两用户隔离 PoC 已通过；ED2K 尚未实测；正式接入仍需身份路由、实例生命周期与受限挂载 |
| FTP、SFTP、Metalink 比 ED2K 更重要 | **A：每用户 aria2 + AriaNg** | 传统协议面广，RPC 成熟；Web UI 与引擎分开；没有原生租户模型 |
| 尽可能覆盖网盘站点、视频、流媒体、Usenet | **B：关注 KnightLoader，按需补专项引擎** | 已整合多种能力，但项目很新、仍为单实例密码锁；部分功能依赖 yt-dlp、JDownloader 或付费服务，不等于一个自足的引擎 |
| BT 管理功能、RSS、分类和长期做种优先 | **B：每用户 qBittorrent；Flood 可选** | 适合专项 BT；下载 `.torrent` 的 HTTP 地址不等于下载任意 HTTP 文件 |
| 想在一个 Web UI 内管理 BT 与 ED2K 多用户任务 | **B：aMuTorrent** | 已有用户归属基础，但还需用户目录约束、稳定身份适配及 HTTP 下载后端，不能直接交付本次完整范围 |

等级表示进入验证的优先级，A 也不是可直接上线。此建议基于用户“协议越多越好、多用户与文件隔离优先”的目标；没有把 FTP、ED2K、Usenet、具体站点或特定 BT 版本静默变成新验收要求。[Gopeed 已发布版](https://github.com/GopeedLab/gopeed/blob/v1.9.3/README.md)、[aria2 协议说明](https://aria2.github.io/manual/en/html/aria2c.html)、[aMuTorrent 用户说明](https://got3nks.github.io/amutorrent/docs/users/)、[KnightLoader 固定版](https://github.com/junkerderprovinz/knightloader/blob/v2.6.1/README.md)。

## 2. 研究范围与 ANAS 约束

### 主题卡

| 项目 | 本轮口径 |
| --- | --- |
| 核心用途 | 浏览器向 NAS 提交下载任务，NAS 保存文件并支持后续管理；不是从 NAS 下载已有文件的文件管理器 |
| 必需能力 | HTTP 与 HTTPS 普通文件、BitTorrent；可以通过明确的组合实现，但必须说明完整拓扑 |
| 优先能力 | 更多协议或站点、多用户、任务隔离、每用户文件隔离、可接 ANAS 身份 |
| 目标部署 | Linux、Docker/Compose、Traefik HTTPS；目标架构 amd64/arm64，未验证所有镜像 manifest |
| 初始规模假设 | 家庭或小团队、单宿主、少量用户；未得到人数、并发数和容量上限，不能据此推算大规模资源成本 |
| 相邻类别 | BT 专项、ED2K 专项、Usenet、视频站点、下载引擎的 Web 前端 |
| 排除范围 | 仅桌面/浏览器插件、纯文件浏览服务、必须使用其他 NAS 系统的闭源套件；商业服务只作为功能参照 |
| 证据日期 | 2026-11-03；API 返回的版本/提交日期保留 UTC 日期，不冒充新加坡本地发布时间 |

“其他格式”分成三个问题：**传输协议**（FTP、SFTP、ED2K、NNTP 等）、**任务描述文件/链接**（`.torrent`、magnet、Metalink、`.nzb`）、**站点解析和媒体处理**（网页提取真实地址、HLS/DASH、音视频合并）。ZIP、RAR、7z 是下载结果或后处理格式，本身不是网络协议。不能通过支持很多压缩包类型或很多网站，推导支持更多传输协议。

本地基线为 `master` 的 `90750a9bd73fec03031a2181a13ba9a706b31e33` 加工作区修改；保留原有无关修改。初始研究仅新增本报告和研究入口，后续 PoC 另有需求、配套计划与测试源。仓库未发现现成的通用 Web 下载器 Module；Nextcloud 安装脚本中的 download 命名不代表已有此类业务模块。

ANAS 适配必须沿用这些已有约束：

- **身份**：目录用户内部绑定使用 `anasIdentityAnchor`，不能按用户名或邮箱长期认领任务和文件；改名不换身份，同名新账号不继承旧账号资产。`DIRKEY-R-010` 还禁止默认把 anchor 暴露为路径或 URL，因而应另分配不透明目录/实例编号。[目录身份键要求](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/directory-identity-key.md)。
- **存储**：复用已确认方向的[用户私有文件区提案](/architecture/user-private-files)，可考虑 `${USER_DATA_PATH}/private/<目录编号>/downloads/`。该区域的分配、绑定和授权接口尚未实施，不能当作现成能力。
- **模块接入**：入口、IAM、状态持久化、备份、版本锁与恢复遵循[Module 开发规范](/developer/module-development)。本报告不新增 manifest 字段或通用调度服务。

### 隔离的判定口径

本轮评价“每用户文件隔离”，至少同时看四层，管理员和宿主本身仍属于信任边界：

1. **任务访问**：A 看不到或操作不了 B 的列表、详情、历史、通知和实时事件；直接提交任务 ID 也必须校验。
2. **文件访问**：A 不能通过文件下载接口、目录选择、改名、移动、解压或恶意路径访问 B 的文件。
3. **运行权限**：用户可控的引擎、脚本、插件只获得本用户所需挂载和权限，不接触其他用户目录或宿主控制接口。
4. **身份生命周期**：改名、撤权、重新登录、同名新账号和恢复后仍保持正确归属。

只分目录、给任务打标签，或只在门户显示不同入口，都不足以证明这些边界。

## 3. 候选发现与覆盖限制

发现使用三类相互独立来源：[awesome-selfhosted 的 P2P 分类](https://awesome-selfhosted.net/tags/file-transfer---peer-to-peer-filesharing.html)、[AlternativeTo 的 aria2 第二跳](https://alternativeto.net/software/aria2/)、[GitHub JDownloader 主题](https://github.com/topics/jdownloader?o=desc&s=updated)，再用项目官方文档与源码核验。GitHub 主题也有不明安装包和重打包项目，它们不作为软件来源。

反向比较的三个商业基准及检索结果：

| 基准 | 用来对照什么 | 检索记录 |
| --- | --- | --- |
| [IDM](https://www.internetdownloadmanager.com/features2.html) | 浏览器接管、多连接、普通文件与媒体捕获 | 已尝试 [Open Source + Self-Hosted alternatives](https://alternativeto.net/software/internet-download-manager/?license=opensource&platform=self-hosted)，本轮工具无法读取 |
| [当前 FDM](https://www.freedownloadmanager.org/features.htm) | 普通下载与 BT 在同一产品中；注意官网把开源列在旧 3.9 功能区，不能沿用旧版本许可判断当前版 | 已尝试 [过滤 alternatives](https://alternativeto.net/software/free-download-manager/?license=opensource&platform=self-hosted)，本轮工具无法读取 |
| [Synology Download Station](https://www.synology.com/en-global/dsm/packages/DownloadStation) | NAS 上通过浏览器管理离线下载的产品形态 | 已尝试 [过滤 alternatives](https://alternativeto.net/software/synology-download-station/?license=opensource&platform=self-hosted)，本轮工具无法读取；官网页面动态内容不完整，未用它证明详细协议/权限矩阵 |

[selfh.st Apps](https://selfh.st/apps/) 可打开页面框架，但正文要求 JavaScript，本轮没有得到可复核候选条目。过滤页和动态目录的覆盖缺口明确保留，因此这里是**已声明来源下的候选比较，不是穷尽名单**。

补漏中发现的 `L-K-M/dl-tool`：搜索缓存称其组合 aria2/yt-dlp，且为单租户；但官方仓库及文件接口均返回 404，本轮不能核实许可证、代码与可部署性，排除出推荐。这个结果不等于断言项目永久删除。[缓存入口](https://pkg.go.dev/github.com/L-K-M/dl-tool)。

## 4. 能力比较

符号：✅ 官方文档或源码确认；◐ 组合、有限支持或尚有缺口；— 未核实或不是该项目用途。表中协议格不代表所有边缘功能均测试通过。

### 协议与产品形态

| 候选 | HTTP(S) 普通文件 | BT / magnet | 额外能力 | Web 与定位 | 分类与结论 |
| --- | --- | --- | --- | --- | --- |
| [Gopeed v1.9.3](https://github.com/GopeedLab/gopeed/blob/v1.9.3/README.md) | ✅ | ✅ | 原生 ED2K；JavaScript 扩展用于站点解析 | 完整 Web UI、HTTP API；Go + Flutter | 核心，A；原生多用户缺失 |
| [aria2 1.37.0](https://aria2.github.io/manual/en/html/aria2c.html) + [AriaNg](https://github.com/mayswind/AriaNg) | ✅ | ✅ | FTP、SFTP、Metalink；SFTP 取决于构建能力 | 引擎 JSON-RPC + 静态 Web UI | 核心，A；需按用户隔离引擎 |
| [KnightLoader v2.6.1](https://github.com/junkerderprovinz/knightloader/blob/v2.6.1/README.md) | ◐ 自身下载/整合引擎 | ✅ 官方声明 | 文件托管站点、debrid、Usenet、yt-dlp 视频与流媒体、JDownloader 兜底 | Web、API、Go 服务；部分能力有额外进程 | 核心但早期，B；广覆盖需逐后端验证 |
| [pyLoad-ng](https://github.com/pyload/pyload/tree/develop) | ✅ 直链与站点插件 | — 未核实通用 BT 引擎 | 文件托管网站、付费站点账号、链接解析与解压 | 原生 Web；Python | 相邻，C；适合站点补充，不作为统一 BT 主引擎 |
| [qBittorrent](https://www.qbittorrent.org/) | — 获取种子 URL ≠ 任意文件 | ✅ | RSS、搜索插件、分类、做种管理 | 原生 WebUI、Web API；C++/Qt/libtorrent | 相邻，B；BT 专项 |
| [Transmission](https://github.com/transmission/transmission) | — 同上 | ✅ | 轻量 BT daemon | 原生 Web、RPC | 相邻，B；不补 HTTP 需求 |
| [Deluge](https://github.com/deluge-torrent/deluge) | — 同上 | ✅ | 插件、daemon RPC 账号与 torrent owner/shared 机制 | 原生 Web + daemon | 相邻，C；Web 身份不等于 daemon 多用户 |
| [Flood](https://github.com/jesec/flood) | — 不新增通用 HTTP 引擎 | ◐ 依赖下载后端 | 每账号可连接不同 BT 后端 | Node Web 服务 + BT 客户端 | 相邻，B；多用户 UI 候选，不是独立引擎 |
| [aMuTorrent v3.9.8](https://github.com/got3nks/amutorrent) | — 未发现通用 HTTP 文件入口 | ◐ 依赖后端 | aMule/ED2K、多个 BT 引擎、任务归属、可信代理 SSO | Node/React Web 服务 + 引擎 | 相邻，B；最值得借鉴多用户权限实现 |
| [MLDonkey](https://github.com/ygrek/mldonkey) | ◐ 历史 HTTP/FTP；当前 HTTPS/TLS 未确认 | ◐ 有 BT 实现，兼容性未测 | ED2K 等多网络；用户、组、完成目录 | 内置 Web，OCaml daemon | 老项目，C；最接近原生所有者模型，但不宜直接选作新默认 |

Gopeed `v1.9.3` 的默认 fetcher 列表只有 HTTP、BT、ED2K。本轮在 `main` 看到 FTP、HLS 等实现/测试，但不把开发分支能力算进已发布版本。aria2 本轮也没有证明纯 BT v2、所有 FTPS 变体等能力；不能把“支持 BT/FTP”扩大成全部扩展版本。[固定版 fetcher 注册](https://github.com/GopeedLab/gopeed/blob/v1.9.3/pkg/download/model.go)、[开发分支](https://github.com/GopeedLab/gopeed/tree/d69874e13eddd0dcaa77f2f5dd307e44346ab9e3/pkg/download)。

### 账号、任务与文件权限

| 候选 | 多账号 | 每用户任务归属/可见性 | 每用户目录和文件隔离 | ANAS IAM |
| --- | --- | --- | --- | --- |
| Gopeed | 固定版为一组 WebAuth 和一个 ApiToken | Task 与 TaskFilter 无用户字段，共享 Downloader | 下载目录白名单是实例级，不是用户级 | 未确认原生 OIDC/LDAP；需入口适配 |
| aria2 / AriaNg | RPC secret 是引擎访问密钥，不是用户账户 | 同一 RPC endpoint 共享任务集合 | `dir` 等设置不能代替租户权限 | 需由 ANAS 认证并绑定独立实例或受控 API |
| Flood | ✅ 本地账号与独立后端配置 | 后端分开可以分开任务；连同一后端不自动分租户 | `allowedPaths` 位于全局配置，不是每用户私有根目录字段 | 固定版 authMethod 仅 default/none，未确认原生通用 OIDC |
| aMuTorrent | ✅ 账号、能力集、可信代理 | ✅ ownership 表、查看/编辑全部下载的能力及实时过滤 | ◐ 所有者不自动约束保存路径；需继续改造 | 可信代理用户名头不等于 anchor 内部绑定 |
| pyLoad-ng | ✅ 用户角色/权限 | 所查 package/file 持久化与查询没有 owner 维度 | 包目录存在，不足以形成个人文件访问边界 | 通用 OIDC/LDAP 未确认 |
| Deluge | daemon 有多账号/归属 | ◐ core 有相关机制 | Web 默认仍为统一密码/管理会话；未证明端到端隔离 | 需适配，不能只在代理前加登录 |
| MLDonkey | ✅ 用户、组 | ✅ 所有者与组参与文件过滤 | ◐ `user_commit_dir`，不等于所有临时/共享/文件接口隔离已证实 | 未确认现代通用 SSO |
| KnightLoader | 实例级密码锁 | 未发现租户维度；multi-instance 是管理多个实例 | 需独立实例，不能把 accounts 页面中的站点账号当成平台用户 | 未确认原生通用 OIDC |

来源与源码观察详见下一节。表中“未确认”不能读成上游明确承诺不支持。

## 5. 重点源码核查

### Gopeed：最适合先验证独立实例

`v1.9.3` 中 `StartConfig.WebAuth` 只有一对用户名/密码；`pkg/rest/server.go` 持有全局 `Downloader`。任务和筛选器不带用户归属，不能只在登录页增加账号就完成隔离。`WhiteDownloadDirs` 能用于收紧实例写入面，但仍需测试真实路径、符号链接和文件接口。[启动模型](https://github.com/GopeedLab/gopeed/blob/v1.9.3/pkg/rest/model/server.go)、[REST 服务](https://github.com/GopeedLab/gopeed/blob/v1.9.3/pkg/rest/server.go)、[任务模型](https://github.com/GopeedLab/gopeed/blob/v1.9.3/pkg/download/model.go)。

还有一个与接入直接相关的固定版观察：WebAuth 中间件会放行非 `/api/` 路径，而文件内容路由注册在 `/fs/tasks` 与 `/fs/extensions`；不能仅凭原生登录就宣称整个服务的文件都受保护。`main` 的认证逻辑已显式覆盖 `/fs`，但本轮未实测开发版 HTTP 行为，也未证明其他路径边界都完善。后续应选已修复并固定的制品，或在 ANAS 入口覆盖全部路径、阻断直连，并做负向验证。固定版已在第 10 节实测复现匿名读取已知任务文件。[固定版路由与认证](https://github.com/GopeedLab/gopeed/blob/a5cd53f94c18ac65add684b1113fa5f0b47cc4da/pkg/rest/server.go)、[开发分支对照](https://github.com/GopeedLab/gopeed/blob/d69874e13eddd0dcaa77f2f5dd307e44346ab9e3/pkg/rest/server.go)。

固定版提供 Web 二进制和 Docker 路径，无需强行增加共享 PostgreSQL。Dockerfile 默认 `PUID=0`、`PGID=0`，入口支持切换 UID/GID；ANAS 候选封装应显式指定最小运行权限，不直接照搬默认值。扩展安装、脚本、代理、配置编辑及其凭据也要放在实例信任边界内。[Dockerfile](https://github.com/GopeedLab/gopeed/blob/v1.9.3/Dockerfile)、[entrypoint](https://github.com/GopeedLab/gopeed/blob/v1.9.3/entrypoint.sh)、[API 文档](https://gopeed.com/docs/dev-api)。

### aria2 + AriaNg：接口成熟，但单引擎不是多租户

aria2 具备创建、查询、暂停、删除、调整配置及事件通知等 RPC 能力。RPC token 授权的是引擎；同一 endpoint 的客户端可以管理其任务集合。AriaNg 是现成 Web 前端，不会替 aria2 建立 owner 模型。多用户共用 endpoint 时，只给每个人设置不同默认下载目录仍不能隔离。[RPC 与选项手册](https://aria2.github.io/manual/en/html/aria2c.html)、[AriaNg 项目说明](https://github.com/mayswind/AriaNg)。

对小团队，独立进程/容器更容易复用上游。每实例独立 RPC secret、session、BT 状态和目录；AriaNg 静态文件可以共用，但访问 RPC 必须按当前身份绑定实例，不能允许浏览器自行选择其他用户的 endpoint。若保留直接 RPC 配置，代理和网络仍须阻止跨用户访问。aria2 源项目与常见第三方打包镜像分开评估，不能把第三方 tag 当成官方制品支持承诺。[aria2 源码与构建](https://github.com/aria2/aria2)。

### aMuTorrent：已有归属，但当前默认权限不适合私人任务

固定 `v3.9.8` 的 `download_ownership` 使用 `instanceId:hash` 记录唯一所有者；账号可以分别拥有查看/编辑所有下载的能力。**SSO 自动建号的默认能力仍包含 `view_all_downloads`**，只排除了四项能力，其中有 `edit_all_downloads`。因此接 ANAS 时必须显式收紧，不能采用默认值并宣传私人队列。[用户与 ownership 实现](https://github.com/got3nks/amutorrent/blob/v3.9.8/server/modules/userManager.js)。

同一后端同一 hash 只有一个所有者记录，重复添加不会自然生成两份私有任务/文件。磁力与 torrent 入口还接受 `savePath`，从请求路径或类别路径选择目的地，未建立 ANAS 每用户固定根目录。目录浏览路由要求管理员，但这一点不能证明所有写入路径已被约束。共享实例改造至少涉及路径策略、重复任务语义、后端绑定及所有文件操作；不能只修改前端可见性。[下载处理入口](https://github.com/got3nks/amutorrent/blob/v3.9.8/server/modules/webSocketHandlers.js)、[目录接口](https://github.com/got3nks/amutorrent/blob/v3.9.8/server/modules/filesystemAPI.js)。

可信代理 SSO 有现实复用价值，但其用户名绑定、自动建号和默认可信网段需要适配 ANAS。应使用稳定内部绑定，收紧至真实代理来源并过滤用户自带认证头；撤权还需要处理会话、WebSocket 与后端访问。现有模块没有解决通用 HTTP 下载任务。[上游用户与代理说明](https://got3nks.github.io/amutorrent/docs/users/)、[固定 REST 入口](https://github.com/got3nks/amutorrent/blob/v3.9.8/server/modules/restAPI.js)。

### Flood、pyLoad 与 Deluge：不要误判多用户语义

Flood 的固定 `v4.16.4` 凭据 schema 把账号和 `client` 配置绑定；允许路径则在全局 `Config`。适合每人独立 BT 后端的 UI，但仅配置不同后端不能自动证明 Flood 自己的文件接口也正确隔离。若共用 Flood 进程并挂多个人文件，仍须逐接口验证或增加用户路径策略。[认证 schema](https://github.com/jesec/flood/blob/v4.16.4/shared/schema/Auth.ts)、[配置 schema](https://github.com/jesec/flood/blob/v4.16.4/shared/schema/Config.ts)。

pyLoad-ng 有用户角色、权限和 API，但所查 `PyPackage`、`add_package`、`get_all_packages` 等仍围绕共享队列/包工作。没有证据证明按账号隔离任务与文件；其多用户应保守理解为多人获得不同管理权限。[用户数据库](https://github.com/pyload/pyload/blob/cb6d8632bc69c6cd848b2ea4e1972a5eae26f97a/src/pyload/core/database/user_database.py)、[文件数据库](https://github.com/pyload/pyload/blob/cb6d8632bc69c6cd848b2ea4e1972a5eae26f97a/src/pyload/core/database/file_database.py)、[包模型](https://github.com/pyload/pyload/blob/cb6d8632bc69c6cd848b2ea4e1972a5eae26f97a/src/pyload/core/datatypes/pypackage.py)。

Deluge daemon 的多账号/owner/shared 不能与 Web 登录混同。所查 Web `login` 只接收密码，创建会话默认 `login='admin'`、权限为 admin，注释也说 login 字段暂留未来使用。因而不能直接以原生 Web UI 承诺 ANAS 的多人隔离。[Web auth 源码](https://github.com/deluge-torrent/deluge/blob/develop/deluge/ui/web/auth.py)、[core owner 相关实现](https://github.com/deluge-torrent/deluge/blob/develop/deluge/core/core.py)。

### MLDonkey：原生模型接近，但运维成本不划算

`commonUserDb.ml` 明确有 `user_commit_dir`，`user2_can_view_file` 按管理员、所有者和文件组判断；`commonFile.ml` 同时有 owner/group 与修改权限。这比单纯“多账号共用队列”更接近目标。不过组共享、完成目录和临时文件边界仍需实测，HTTPS/TLS 也未证实符合当前要求。[用户模型](https://github.com/ygrek/mldonkey/blob/0d4463568fa6374fec964d139a769c5966bb7599/src/daemon/common/commonUserDb.ml)、[文件模型](https://github.com/ygrek/mldonkey/blob/0d4463568fa6374fec964d139a769c5966bb7599/src/daemon/common/commonFile.ml)。

仓库最后 push 为 2025-01-28，最近正式 release 为 2024-08-20；README 说明旧文档站已于 2023 年关闭，构建依赖 OCaml `<5.0`。为现代协议和 ANAS 身份长期维护这套旧系统，预计比复用活跃下载器的独立实例更重，故不推荐作为默认。未将它误标为 archived，API 当前并未归档。[上游 README](https://github.com/ygrek/mldonkey/blob/master/README.md)、[3.2.1 发行](https://github.com/ygrek/mldonkey/releases/tag/release-3-2-1)。

### KnightLoader：覆盖最广的一类整合器，仍不是多用户成品

`v2.6.1` 将下载、Web/API、BT 等整合，媒体路由到 yt-dlp，站点可能经过 debrid 或 JDownloader，Usenet 也有自管服务器路径。它值得专项试用，但不能把上游“downloads everything”当成协议全覆盖证明；ED2K、SFTP 等本轮没有逐项确认。反向检索得到的旧缓存还写“尚无首发”，当前官方已经有正式 tag，本文以官方固定版为准。[固定 README](https://github.com/junkerderprovinz/knightloader/blob/v2.6.1/README.md)、[发行](https://github.com/junkerderprovinz/knightloader/releases/tag/v2.6.1)。

所查 auth 存的是实例密码哈希、会话签名与撤销状态，不是多用户账户库；multi-instance 和站点 accounts 都不能替代租户隔离。若采用仍建议每用户独立实例。核心代码 AGPL-3.0，集成 JDownloader 的分发许可需单独核实。项目仓库创建于 2026-08，规模小、升级和资源表现未实测，作为广协议备选 B，而非比 Gopeed 更成熟的默认。[固定 auth](https://github.com/junkerderprovinz/knightloader/blob/v2.6.1/internal/auth/auth.go)、[Compose](https://github.com/junkerderprovinz/knightloader/blob/v2.6.1/compose.yaml)、[许可](https://github.com/junkerderprovinz/knightloader/blob/v2.6.1/LICENSE)。

## 6. 用户隔离的改造路线

以下是成本评估与候选方向，**不是已确认架构或可直接执行的部署配置**。

| 路线 | 组件与状态 | 复杂度 | 优点 | 代价与建议 |
| --- | --- | --- | --- | --- |
| 每用户独立进程/容器 | 一套 ANAS 入口/身份绑定；每人一个引擎及独立状态/挂载 | **中** | 大幅复用原 UI/API；队列、插件、凭据、BT 会话天然按实例分开；一般不改下载器核心 | 实例数量随用户增加；需要生命周期、端口和容量管理。建议先验证 |
| 给 Gopeed 增加共享多用户 | 用户/任务/设置/扩展归属；身份、路径、文件、事件和全局配置授权 | **高** | 单入口单服务，集中管理与统计更方便 | 涉及跨层修改、全局 singleton 调整、升级补丁和恢复授权，不是加一列 owner 即可。暂不建议首版 |
| 共享 aria2 + 自建受限 API/UI | ANAS 业务队列、owner→GID、RPC 过滤、恢复协调、每用户配置 | **高** | 一个引擎，前端体验可统一 | 引擎仍无租户；必须禁止直连、过滤批量/全局操作并维护两份状态，崩溃与孤儿任务恢复复杂 |
| 基于 aMuTorrent 补协议和目录隔离 | 保留多用户 UI；新增 HTTP 引擎、路径约束、身份与实例绑定 | **高** | 可复用归属/能力系统，统一 BT/ED2K 界面 | 新后端和任务模型、重复 hash 语义、权限与 WebSocket 都要维护；只在统一多协议 UI 成为明确目标时再选 |

中等复杂度的独立实例路线也有真实工作：至少涉及入口授权、稳定身份映射、容器状态、文件挂载和恢复，但无需让业务队列与共享引擎状态互相对账。若用户数很大，实例开销可能改变推荐；本轮没有人数与内存数据，不给虚构容量承诺。

按照仓库设计确认规则，高复杂度路线在后续实施前需单独确认组件、状态协调、收益与维护成本。当前只做研究，不预先实施或把这些路线写成已选定设计。

### 独立实例的最小候选边界

```text
用户浏览器 → Traefik + ANAS 身份/授权 → 本用户下载器实例
                                         ├─ 独立任务库、配置、凭据、会话
                                         └─ 只挂载本用户 downloads 子目录
ANAS 内部绑定：anchor → 不透明实例编号 / 用户存储目录编号
```

入口必须从经过验证的身份得出实例，不能信任用户提交的实例号。即使用户猜到 B 的 URL、RPC endpoint 或 `/fs` 地址，也必须被拒绝。所有 HTTP、WebSocket、静态文件代理和文件内容路径都要覆盖授权；下载器后端只开放在受控网络，不能绕过入口直连。每个实例有独立 secret，不把共享管理员 token 发给浏览器。

实例只挂本人的目录和必要配置，以非 root 运行；不挂整个 `private/`、宿主根目录、Docker socket 或其他用户状态。对 BT/ED2K 还要规划不同实例的监听端口和 UDP/TCP 入站；Traefik 的 Web HTTPS 不会自动解决 P2P 入站。实例能主动发起网络请求，网络边界也需防止它访问宿主管理接口；若用户需要内网下载源，再按实际用途决定允许范围。

原则上不做跨用户重复下载合并。两个用户下载同一种子，各自保存独立任务与可控制的文件；硬链接或共享做种会引入删除、写入和归属问题，属于额外设计。账号撤权时应拒绝新请求并使已有会话/流失效，保留任务与文件；后台下载/做种是暂停还是继续属于待确认产品行为，不能从“退出登录”自行推导为删除或停止任务。

### 数据、临时文件和恢复

- **普通下载结果**：候选保存在用户私有区，文件能脱离下载器使用；可按授权开放给 Jellyfin 等消费者。下载器写权限与媒体服务只读权限分开。
- **应用状态**：任务/session、BT resume、RSS、设置、扩展、站点 cookies 和账号凭据放在下载 Module 的受管状态中，每用户分别保存。不强行迁到共享 PostgreSQL。
- **未完成文件**：`.part`、`.aria2` 与已下载块是断点续传所需状态，不能全部当作可随意清理的临时缓存。纯解压临时目录可考虑 Workspace temp，但必须验证重启、清理与恢复后果。
- **备份恢复**：文件、任务状态与身份/目录绑定应有一致的恢复边界；映射缺失时拒绝访问，不按同名目录自动认领。恢复还需明确是否自动继续下载/做种；不能仅恢复任务库就重跑已完成任务或开放旧授权。

这些建议复用[用户私有文件区](/architecture/user-private-files)及[持久数据归属规范](/developer/module-development#持久数据归属)，没有建立另一个文件服务或同步副本。具体提供目录和分配实例的入口仍待设计。

## 7. 扩展协议、站点与商业边界

如果首个引擎不足，按真实需求逐项补，不在首版预装所有下载后端。

| 相邻项目/能力 | 价值与限制 | 本轮去向 |
| --- | --- | --- |
| [yt-dlp](https://github.com/yt-dlp/yt-dlp) / [MeTube](https://github.com/alexta69/metube) | 视频站点、播放列表、HLS/DASH 等；有些格式需 FFmpeg；MeTube 是现成 Web UI，但不是 BT 主引擎，未证明租户隔离 | 专项补充 C；每用户凭据/输出分开。MeTube 当前许可 AGPL-3.0，yt-dlp 主项目 Unlicense，打包依赖许可另查 |
| [SABnzbd](https://github.com/sabnzbd/sabnzbd) | NZB/Usenet、校验和解压；需要 Usenet 服务来源，不是 HTTP+BT 统一替代 | 专项补充 C；GPL v2 文本；账号/队列隔离需要另评 |
| [JDownloader Docker 封装](https://github.com/jlesage/docker-jdownloader-2) | 网盘/文件托管站点生态；容器内 GUI 可经浏览器访问，MyJDownloader 是另一条依赖官方账号/服务的控制路径 | 相邻 C；Java/GUI 拓扑较重，不视为原生多用户 Web 应用；封装的 MIT 不代表 JDownloader 全部分发物也是 MIT |
| [Motrix](https://github.com/agalwood/Motrix)、普通桌面下载管理器 | 桌面体验可参考，但没有直接得到本次要求的 NAS 多用户 Web 服务 | 排除作为服务端候选；不把 Electron 界面当作可部署服务 |
| [AllTube](https://github.com/Rudloff/alltube) | 视频下载 Web 前端，仓库 API 当前 archived=true | 停止候选，不作为新默认 |
| [slskd](https://github.com/slskd/slskd)、aMule、其他单网络工具 | 可补 Soulseek、ED2K 等特定网络 | 相邻专项；不因发现而纳入首版；本轮未深查身份与恢复 |
| 文件管理器、Prowlarr、索引器、Telegram 下载 Bot | 分别提供文件访问、搜索/索引或不同交互入口 | 不当作满足 HTTP+BT Web 下载器的独立成品；Bot 依赖也不符合默认浏览器入口 |

| 产品组 | 免费自部署与许可 | 付费/外部依赖边界 |
| --- | --- | --- |
| Gopeed | GPL-3.0；Web 与 HTTP API 可自部署，未发现多用户能力需购买的官方层级 | 不因付费就能解决原生租户缺失；第三方扩展和目标站点可能另需账号 |
| aria2 + AriaNg | aria2 GPL v2 文本，AriaNg MIT；两者源码与自部署路径可得 | 未发现用付费授权解锁多租户的社区/企业分层 |
| Flood / aMuTorrent | Flood GPL-3.0；aMuTorrent MIT；账号能力在可获得的源码中 | 所连接的 BT/aMule 后端是实际运行依赖，不是 UI 自带的协议引擎 |
| pyLoad-ng | AGPL-3.0 文本；用户角色与插件来自社区源码 | 站点会员、debrid、验证码服务可能收费，不等于 pyLoad 平台的企业版 |
| MLDonkey | 根 `Copying.txt` 为 MLDONKEY/GNU GPL v2 文本，API 标 NOASSERTION；打包前还需复核附加许可与各组件 | 没有核实到现代商业版可消除维护/SSO缺口 |
| KnightLoader | 核心 AGPL-3.0，无本轮查到的付费功能层；商标另有边界 | debrid、Usenet 服务可付费；yt-dlp/JDownloader/relay 等按实际启用核实。自管直连能力与云端代下不是一回事 |

许可来源：[Gopeed LICENSE](https://github.com/GopeedLab/gopeed/blob/v1.9.3/LICENSE)、[aria2 COPYING](https://github.com/aria2/aria2/blob/release-1.37.0/COPYING)、[AriaNg LICENSE](https://github.com/mayswind/AriaNg/blob/master/LICENSE)、[Flood LICENSE](https://github.com/jesec/flood/blob/v4.16.4/LICENSE)、[aMuTorrent LICENSE](https://github.com/got3nks/amutorrent/blob/v3.9.8/LICENSE)、[pyLoad-ng LICENSE](https://github.com/pyload/pyload/blob/develop/LICENSE.md)、[MLDonkey Copying](https://github.com/ygrek/mldonkey/blob/master/Copying.txt)、[KnightLoader LICENSE](https://github.com/junkerderprovinz/knightloader/blob/v2.6.1/LICENSE)。未逐项审计所有插件、二进制与传递依赖，以上不是完整分发许可结论。未比较官方托管套餐，其容量限制也不适用于本地自部署。

## 8. 同日动态快照与维护判断

数据来自同一调研日的官方 GitHub API：仓库元数据、`releases/latest` 以及重点版本的 commit endpoint。`pushed_at` 是仓库 push 时间，**不等于主分支最后有效功能提交**；Star 只作规模参考。

| 仓库 | Star | 最近 push（UTC） | 最近正式发行（API） | 本轮维护判断 |
| --- | ---: | --- | --- | --- |
| GopeedLab/gopeed | 27,335 | 2026-11-02 | v1.9.3 / 2026-03-18 | 源码有近期变化；稳定版与开发分支有差距 |
| aria2/aria2 | 43,379 | 2026-06-25 | 1.37.0 / 2023-11-15 | 成熟引擎，但正式发布间隔长；升级/修复来源需关注 |
| mayswind/AriaNg | 13,267 | 2026-10-05 | 1.3.15 / 2026-10-05 | 前端仍维护，不替代引擎活跃度 |
| jesec/flood | 2,863 | 2026-11-01 | v4.16.4 / 2026-11-01 | 有近期正式发行，仍依赖客户端版本组合 |
| qbittorrent/qBittorrent | 41,311 | 2026-11-02 | 5.3.0 / 2026-10-20 | 成熟且有近期发行，协议范围仍为 BT 专项 |
| transmission/transmission | 15,371 | 2026-11-02 | 4.1.4 / 2026-10-24 | 有近期正式修复发行 |
| pyload/pyload | 3,905 | 2026-11-01 | latest 返回 v0.4.x 的 EOL 公告 / 2026-01-01 | **不可用 latest release 误选旧 Python 2 分支**；应另固定 pyLoad-ng 构建 |
| got3nks/amutorrent | 300 | 2026-10-31 | v3.9.8 / 2026-10-08 | 2025-11 建仓，成长中；用户权限需独立实测 |
| ygrek/mldonkey | 346 | 2025-01-28 | 3.2.1 / 2024-08-20 | 未归档但维护稀疏，文档和工具链老旧 |
| junkerderprovinz/knightloader | 12 | 2026-11-02 | v2.6.1 / 2026-11-02 | 2026-08 建仓，早期、小规模；新版本号不代表多年成熟度 |

所有主表仓库 API 均未归档；AllTube 则 archived=true。发行入口：[Gopeed](https://github.com/GopeedLab/gopeed/releases)、[aria2](https://github.com/aria2/aria2/releases)、[AriaNg](https://github.com/mayswind/AriaNg/releases)、[Flood](https://github.com/jesec/flood/releases)、[qBittorrent](https://github.com/qbittorrent/qBittorrent/releases)、[Transmission](https://github.com/transmission/transmission/releases)、[pyLoad EOL](https://github.com/pyload/pyload/releases/tag/v0.4.x)、[aMuTorrent](https://github.com/got3nks/amutorrent/releases)、[MLDonkey](https://github.com/ygrek/mldonkey/releases)、[KnightLoader](https://github.com/junkerderprovinz/knightloader/releases)。

重点源码基线：

| 对象 | 固定 commit / ref | 用途 |
| --- | --- | --- |
| Gopeed v1.9.3 | `a5cd53f94c18ac65add684b1113fa5f0b47cc4da` | 协议、WebAuth、任务模型和容器入口 |
| Gopeed main | `d69874e13eddd0dcaa77f2f5dd307e44346ab9e3` | 对照开发分支文件认证与协议变化；不替代发行版 |
| Flood v4.16.4 | `b60fa7f1bc69f63060ec031fda341dcae3ac9859` | 多用户与全局路径配置 |
| aMuTorrent v3.9.8 | `90675c93ebe7da9bbb8580132864d97f821b63ad` | ownership、SSO 默认权限和下载目的地 |
| pyLoad-ng develop | `cb6d8632bc69c6cd848b2ea4e1972a5eae26f97a` | 用户与共享包/队列模型；非选定部署版 |
| MLDonkey master | `0d4463568fa6374fec964d139a769c5966bb7599` | owner、group 与用户完成目录 |
| KnightLoader v2.6.1 | `02c9e5a9c690a3e5cf8121f8264e0d0688f5268f` | 实例级密码锁、部署与整合边界 |

本轮没有穷举 90/365 天提交与发行数量，没有统计维护者人数或 issue/PR 响应分位数，也没有做完整供应链/安全审计。因此不把单次 push 或 Star 写成“高活跃、多维护者、生产安全”的证明。Deluge 的 Web/core 对照来自 `develop`，只作为不能直接推导隔离的源码线索；后续若进入候选必须重新锁版。

## 9. 建议的验证顺序与未决项

最初建议先比较 **两用户 Gopeed 独立实例** 与 **两用户 aria2 + AriaNg**。用户随后选定 Gopeed 两用户 PoC；第 10 节记录已执行的子集。下表仍保留完整候选验证面，未执行的扩展项不能由已通过结果推导通过。

| 验证主题 | 建议覆盖 | 目的 |
| --- | --- | --- |
| 基础下载 | 自管 HTTP/HTTPS 测试源、重定向、Range、断点续传；受控 `.torrent` 与 magnet | 验证必需协议，避免以种子 URL 下载代替普通文件测试 |
| 扩展能力 | 按需求选择 ED2K；aria2 的 FTP/SFTP/Metalink；明确 BT v1/v2、HLS/DASH 是否在确认范围 | 验证实际构建，不把文档大类当全部子协议 |
| 任务与文件隔离 | 双用户列表/详情/批量操作、猜测 ID、直接 `/fs` 与 RPC、WebSocket、同名文件和同种子 | 验证真正访问边界 |
| 路径与权限 | 绝对/相对越界、符号链接、移动/改名/解压、任意保存路径、插件及实例配置 | 验证只挂本人目录确实生效 |
| 身份与撤权 | 改名、停用、同名新账号、登出后已有请求/流、重启后的会话 | 不让用户名变化或旧会话跨越归属 |
| 持久化与恢复 | 重启断点恢复、任务/文件/映射备份恢复、恢复前后的访问、磁盘满和任务取消 | 避免文件丢失、错误认领或重复执行 |
| 运行成本 | 两用户空闲、并发下载与做种的 CPU/RAM、磁盘写入、文件句柄、镜像 digest 与架构 | 判断独立实例在目标硬件上的成本 |

在实施前需明确：目标人数与并发、额外协议的优先次序、是否要求一个统一界面、是否允许个人配置脚本/扩展、停用账号后是否暂停后台任务，以及下载文件如何交给其他应用。这些会影响产品行为和复杂度，本次没有擅自选择。

**研究与 PoC 结果：可以通过独立实例、文件系统/网络隔离与全路径认证入口提供按用户隔离的下载服务。** 正式 Module 或共享多用户改造不属于本次 PoC 交付；上游原样部署仍不能宣称满足全部 ANAS 要求。

## 10. 两用户隔离实测（2026-11-03）

用户指定真实 Linux 主机，并要求不修改其 Docker 容器。最终测试使用普通用户 Bubblewrap 沙箱，每人独立 mount/PID/network/user namespace，Gopeed 只监听私有 loopback；私有 Unix socket 经本次临时 Nginx 提供认证入口。工具仅在用户临时目录解包，未安装系统包、修改宿主路由、配置正式代理或操作 Docker 容器。既有 Docker 仅只读采集前后基线，容器 ID、镜像、StartedAt、RestartCount 完全一致，临时进程和端口已关闭。

| 验证面 | 实测结果 |
| --- | --- |
| HTTP/HTTPS | 两人各下载一份 HTTP 与一份校验证书的 HTTPS 文件；每文件 524288 字节，SHA-256 与合成源相同；错误证书主机名拒绝 |
| BT | 两人各完成一份 torrent 与一份 magnet，协议为 bt；受控 seed 实际传块，magnet 取得元数据，4 份文件 SHA-256 一致；不依赖公网种子 |
| 任务隔离 | 本人列表没有另一实例任务；本人实例查询他人 ID 失败，暂停/删除他人 ID 不改变对方任务；跨账号入口 401 |
| 文件隔离 | 最终入口拒绝匿名/跨用户文件访问；其他用户保存路径拒绝；编码越界路径不能取得他人文件；沙箱中不可见宿主 Home、其他用户目录及 Docker socket |
| 实例边界 | 每人四类 namespace 均不同，应用 UID 为 1000；写目录与状态分别保存 |
| 实际 Web | 独立 Chrome context 加载 Flutter 界面并打开已完成页，每人四个已完成文件；浏览器凭据交叉入口返回 401 |

**两个上游边界得到实测确认。** 第一，固定 `v1.9.3` 原生 WebAuth 仍放行已知任务 `/fs` 文件请求；测试在沙箱内无凭据取得对应文件原文，而标准认证入口拒绝同一匿名请求。因此只给每人设置 Gopeed 密码、仅分下载目录仍不足以交付本目标。第二，启动配置若仅提供包含 bt 的 `protocolConfig`，会整体覆盖默认协议配置并触发 HTTP 空指针崩溃；测试改为保留原生默认值后通过，未修改上游代码。[配置合并入口](https://github.com/GopeedLab/gopeed/blob/v1.9.3/cmd/server.go)、[Merge 实现](https://github.com/GopeedLab/gopeed/blob/v1.9.3/pkg/base/model.go)、[HTTP Resolve](https://github.com/GopeedLab/gopeed/blob/v1.9.3/internal/protocol/http/fetcher.go)。

按本次确认的 6 条 PoC 判据全部通过；制品 SHA-256、逐需求结果、环境与重试、证据归档及验证限制记录在[配套计划](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/archived/gopeed-isolation-poc.md)。未覆盖 ED2K、公网 DHT/NAT、插件/解压、容量、备份恢复或真实目录/IAM 生命周期；不把这次手工预配的两个逻辑用户说成已实现 ANAS 自动分配实例与撤权。

## 11. 可复用的 Gopeed Web UI 与多用户开发基础

2026-11-03 补充核查官方前端、独立控制台及使用 Gopeed 的整合器。检索覆盖 GitHub 仓库名称、说明和 README 中的 `gopeed webui`、`gopeed-web`、`gopeed vue`、`gopeed react`，并补查含 fork 的 `gopeed multiuser`、`gopeed 多用户`；在本轮范围内没有找到可直接交付 ANAS 用户与文件隔离的成熟多用户分支。下表是可复用候选，第三方 UI 尚未本地构建或与 v1.9.3 联调；源码可读不代表兼容性已经通过。

| 项目 | 技术与可复用部分 | 已核实的限制 | 建议 |
| --- | --- | --- | --- |
| [Gopeed 官方 Web UI](https://github.com/GopeedLab/gopeed/tree/v1.9.3/ui/flutter) | Flutter/Dart；创建下载、任务控制、历史、扩展、设置和登录模块；同一 UI 可构建为 Web | GPL-3.0；是单实例 UI，没有平台多用户归属；与 ANAS Vue 页面不是同一组件体系 | **首选现成 UI**。保留完整下载体验，优先在认证入口与实例路由层适配 |
| [borraken/gopeed-web-console](https://github.com/borraken/gopeed-web-console) | Vue 3、Element Plus、Pinia、Vite；任务表格、搜索、批量暂停/继续/删除、连接设置 | 原型较小；没有完整新建任务页面或用户后端；硬编码 HTTP；未发现许可证；默认分支最后提交为 2024-08-04 | 可研究页面与调用方式，**不建议直接作为正式 fork 底座** |
| [KnightLoader v2.6.1](https://github.com/junkerderprovinz/knightloader/tree/v2.6.1/web) | React/TypeScript；下载列表、快速添加、采集器、实例管理与设置；后端包含 Gopeed 并整合其他引擎 | AGPL-3.0；使用自身 Go 服务，前端不能假设直接连原生 Gopeed API；实例密码锁不是多用户模型；整体复杂度高于单 Gopeed 接入 | 可借鉴 Web 交互及多引擎组织；暂不建议为了多用户整体引入 |

### 官方前端的具体改动位置

固定版 `ui/flutter/lib/api/api.dart` 集中定义解析、新建任务、任务批量操作、配置和扩展调用，Web 生产构建使用同源请求，收到 401 后转到原生登录页；页面模块位于 `ui/flutter/lib/app/modules/{create,task,history,extension,setting,login}`。这些是接入统一身份与调整登录行为的明确入口。不要只改菜单、用户下拉框或任务列表筛选：直接调用后端与 `/fs` 文件路由仍必须受服务端身份和实例边界约束。[固定 API 客户端](https://github.com/GopeedLab/gopeed/blob/v1.9.3/ui/flutter/lib/api/api.dart)、[页面模块](https://github.com/GopeedLab/gopeed/tree/v1.9.3/ui/flutter/lib/app/modules)。

官方 `main` 本次固定为 `d69874e13eddd0dcaa77f2f5dd307e44346ab9e3`，README 已进入 2.0 beta，前端目录组织也有调整；`releases/latest` 稳定版仍为 v1.9.3。第 10 节实测只覆盖 v1.9.3，不能用 beta 的新界面或认证改动替代其验收结果。正式选版应固定 UI 与服务端为同一基线，升级时复测 API、任务与文件访问。[main README](https://github.com/GopeedLab/gopeed/blob/d69874e13eddd0dcaa77f2f5dd307e44346ab9e3/README.md)、[稳定版](https://github.com/GopeedLab/gopeed/releases/tag/v1.9.3)。

### 独立 Vue 控制台为什么只适合作为参考

核查提交 `5c06f29da8f9f7f93a8172fad55b47b083fde63b`：`HomeView.vue` 实现列表和既有任务控制，API JSON 虽列出创建/解析接口，但页面并未实现完整创建流程；`http.js` 拼接 `http://`，从 localStorage 读取用户可编辑的 `baseUrl` 与 `apiKey`，发出 `X-Api-Token`。这套连接设置用于控制一个现成实例，没有服务端用户认证、实例归属或文件权限模型。ANAS 使用 HTTPS 时还需处理混合内容、同源代理与会话失效，不能原样部署后增加账号表就算完成。[任务页](https://github.com/borraken/gopeed-web-console/blob/5c06f29da8f9f7f93a8172fad55b47b083fde63b/src/views/HomeView.vue)、[请求封装](https://github.com/borraken/gopeed-web-console/blob/5c06f29da8f9f7f93a8172fad55b47b083fde63b/src/api/http.js)、[连接设置](https://github.com/borraken/gopeed-web-console/blob/5c06f29da8f9f7f93a8172fad55b47b083fde63b/src/components/Setting.vue)。

默认分支递归目录、README 与 package.json 中未发现许可证声明，GitHub 元数据 `license=null`；公开可访问不能直接等同于取得修改和再分发授权。复用代码前需明确授权，参考交互思路不应直接复制其实现。仓库 `pushed_at` 为 2025-01-02，但默认分支最后提交是 2024-08-04，两者不是同一个维护指标。[仓库源码](https://github.com/borraken/gopeed-web-console/tree/5c06f29da8f9f7f93a8172fad55b47b083fde63b)、[GitHub 对无许可证仓库的说明](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/licensing-a-repository)。

### 如果希望使用 ANAS 已有的 Vue 技术

官方还有 [GopeedLab/gopeed-js](https://github.com/GopeedLab/gopeed-js)，它是 SDK 而非现成 UI。本轮固定提交 `b69790b75c0eb18aabca27064d46089319519e9a`；`@gopeed/rest` 与 `@gopeed/types` 的 package.json 声明版本 1.8.0、ISC 许可，客户端提供任务、解析、配置和扩展接口。版本字段不等于已经验证了 npm 发布制品或对 Gopeed 1.9.3/2.0 的兼容性。[REST 包声明](https://github.com/GopeedLab/gopeed-js/blob/b69790b75c0eb18aabca27064d46089319519e9a/packages/gopeed-rest/package.json)、[类型包声明](https://github.com/GopeedLab/gopeed-js/blob/b69790b75c0eb18aabca27064d46089319519e9a/packages/gopeed-types/package.json)、[客户端源码](https://github.com/GopeedLab/gopeed-js/blob/b69790b75c0eb18aabca27064d46089319519e9a/packages/gopeed-rest/src/index.ts)。

ANAS 当前 `web/package.json` 已使用 Vue 3；若明确要求统一 Vue 体验，可参考上述 SDK 的类型和接口，先做新建下载、任务列表、暂停/继续/删除和本人文件访问。SDK 当前传输只配置 host/token，没有 ANAS 登录、撤权或可注入的认证传输，因此也不是直接接上就得到多用户。不应把全局 Gopeed token 下发给浏览器，或者让客户端通过更改 host、实例 ID、用户头来选择别人的后端。

### 推荐边界与复杂度

**优先方案：官方 Web UI + ANAS 身份认证 + 服务端映射到每用户独立 Gopeed。** 浏览器看到统一入口，服务端由稳定用户标识选择实例；下载、状态、扩展及配置按用户分开，所有 API、文件路径与后台事件都通过同一认证边界，禁止绕过入口直连。现有 PoC 只证明预配两个实例的基本隔离，生产实例创建、资源限制、身份撤销与恢复仍未实现。相对多用户共享引擎，这条方案减少上游核心修改；整体集成复杂度为中，主要工作在 IAM、实例生命周期与受限存储，而非 UI 本身。

用户随后选定这条路线，并进一步确定每用户独立容器按需启动、真正空闲后停止，失去准入时停本人实例并保留文件/进度。具体设计见 [Gopeed 接入方案](/architecture/gopeed-integration)，正式目标与执行状态分别进入 [Module 需求](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/dev-docs/requirements/gopeed-module.md)和[实施计划](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/dev-docs/plans/gopeed-module.md)。上段“中”仅指原先预配常驻的有限接入比较；增加按需生命周期、受限宿主动作、共享限速和硬配额后的完整生产接入复杂度为高，具体接口待评审；已有配置/容量/空闲模型的内部候选，运行时接线和正式验收尚未完成。实施优先复用现有 anasd/Compose，不新增宿主助手。容量示例不是本研究的实测结果。

如果选择统一 Vue UI，开发量增加在界面重建和 API 兼容维护；若选择单 Gopeed 引擎承载全部账号，复杂度为高，还需重新设计全局 Downloader、任务归属、路径、配置、扩展、凭据及恢复授权。现成前端不能消除这些改动。当前研究不据此启动新服务或共享引擎改造；后续涉及上述复杂设计时按仓库规则先确认。

另排除一个容易误认的项目：[xiapeize/gopeed-web](https://github.com/xiapeize/gopeed-web) 实际是官方 browser-extension 的 fork，用于从浏览器发送下载；它不是独立服务端控制台，“多个下载器配置”也不代表多用户隔离。

## 12. ln 两实例资源实测（2026-11-03）

**在本次受控低速负载下，两个独立 Gopeed 的进程 RSS 同时峰值为 331.7 MiB，含文件缓存的独立 cgroup 内存同时峰值为 824.7 MiB。** 每实例 HTTP+BT 混合下载阶段平均 CPU 约单核的 4.77%；不是满千兆或大量公网 peer 的成本。首次空闲约 26 MiB RSS，但完成 BT 并保留做种会话后的空闲约 165 MiB，不能用首次空闲值估算所有常驻用户。

### 负载与测量边界

测试时间为新加坡时间 2026-11-03 04:01:49—04:08:59，固定官方 Gopeed Web v1.9.3 ELF，SHA-256 与第 10 节相同。ln 为 Xeon E3-1225 v3（4 核/4 线程）、约 7.6 GiB RAM、Linux 5.15.0-198-generic，下载目录位于 ext4/LVM。每用户独立 mount/PID/network/user namespace，只在私有 loopback 通信；Gopeed、受控源/转发器、BT 接收端分别使用 systemd user scope，**下表不混入源、接收端、浏览器或正式 IAM 入口的开销**。这次没有运行 Docker 下载实例。

每文件 128 MiB；HTTP 每任务 4 连接、源端聚合限速 2 MiB/s；BT 一个受控源，单源聚合限速 2 MiB/s；混合阶段每用户同时有一份 HTTP 和一份 BT。顺序运行阶段，保留前阶段的文件和 BT 会话，不是每阶段重启空实例。两人共完成 8 个文件（1 GiB），SHA-256 均为合成源的 `9b9b57a3158732bac0a5d23798d06326bbe0aabbfbaf778fd2f0981fd59bcd40`。做种阶段每用户连接一个真实接收端，各自上传并校验完整 128 MiB；API 同时记录真实 `seedBytes` 增长。

每秒采样，共 416 条；空闲各约 60 秒，下载/上传阶段约 70—77 秒，包含完成后的约 5 秒尾部，启动预热 10 秒不计为空闲阶段。每个 Gopeed scope 实验保护上限为 768 MiB、swap=0，CPU 不限额；另设宿主内存/磁盘余量终止条件，本次未触发，未出现 OOM。宿主 MemAvailable 采样最小约 3195.6 MiB。本次**没有执行 512 MiB 限额测试**。

### 每实例结果

下表数字按 A / B 排列；内存为 MiB，CPU 以 **100% = 一个核心满载**计，峰值为约 1 秒采样区间峰值。RSS 包含应用映射的常驻文件页，不等于纯 Go 堆。

| 阶段 | 时长（秒） | RSS 均值 A/B | RSS 峰值 A/B | CPU 均值 A/B | CPU 峰值 A/B | cgroup 内存峰值 A/B |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 全新实例空闲 | 60.5 | 26.3 / 25.8 | 26.3 / 25.8 | 0.07% / 0.05% | 2.0% / 2.0% | 14.1 / 14.1 |
| 两人同时 HTTP 下载 | 69.7 | 30.9 / 30.6 | 31.8 / 31.1 | 2.64% / 2.50% | 5.0% / 4.9% | 149.3 / 149.3 |
| 两人同时 BT 下载 | 73.1 | 93.4 / 93.4 | 163.9 / 163.6 | 3.30% / 3.31% | 6.9% / 9.8% | 253.0 / 252.1 |
| 每人 HTTP+BT 混合下载 | 74.4 | 97.1 / 96.1 | 165.6 / 165.1 | 4.77% / 4.77% | 9.9% / 11.9% | 412.7 / 412.1 |
| 两人真实做种上传 | 76.7 | 105.6 / 105.0 | 166.2 / 165.5 | 3.00% / 2.97% | 6.0% / 6.9% | 412.6 / 410.8 |
| 保留 BT 历史/会话的空闲 | 61.0 | 165.0 / 164.7 | 165.6 / 165.5 | 0.31% / 0.36% | 2.0% / 2.0% | 398.9 / 398.5 |

全新实例 PSS 均值为 15.1 / 14.6 MiB；BT 后空闲 PSS 均值为 152.2 / 152.0 MiB。PSS 按比例分摊共享映射，适合辅助判断共用二进制的成本。cgroup 计量按页面归属计费，首次空闲时共享文件页可能早已计入其他祖先/运行组，因此 cgroup.current 小于 RSS 并不表示采样错误，也不能据此认为每个实例实际只需 14 MiB。RSS、PSS、cgroup 是不同口径，不能相加当总内存。

混合阶段每实例 cgroup 文件缓存峰值约 378 MiB，后续空闲仍约 366 MiB。页缓存可受内存压力回收，但不能仅因它可回收就从容量规划中全部忽略；BT 文件映射也影响 RSS。此次没有施加全机内存压力或清除系统缓存，不能证明回收后的吞吐和延迟。[Linux RSS/PSS 说明](https://man7.org/linux/man-pages/man5/proc_pid_smaps.5.html)、[cgroup 计费规则](https://docs.kernel.org/admin-guide/cgroup-v2.html)。

### 磁盘空间与归因 I/O

ln 用户 scope 没有下放 I/O controller，`io.stat` 不存在；首次采样遇到这一能力差异后已定向清理，使用全新目录重跑，改用 `/proc/<pid>/io` 的 `read_bytes` / `write_bytes`。未改宿主控制器。它们是进程归因的存储层 I/O 计数，不是源站/peer 的网络字节数，也不是对整盘额外物理流量或时延的独占测量。[Linux proc I/O 定义](https://man7.org/linux/man-pages/man5/proc_pid_io.5.html)。

| 阶段 | 存储层读取 MiB，A/B | 存储层写入 MiB，A/B | 阶段结束下载目录逻辑占用，每人 |
| --- | ---: | ---: | ---: |
| 全新实例空闲 | 0 / 0 | 0 / 0 | 0 |
| HTTP 下载 | 0 / 0 | 132.03 / 132.03 | 128 MiB |
| BT 下载 | 1.09 / 0.46 | 134.32 / 134.28 | 256 MiB |
| HTTP+BT 混合下载 | 0.93 / 0.91 | 272.68 / 272.68 | 512 MiB |
| 做种上传 | 27.34 / 25.52 | 4.16 / 4.16 | 512 MiB |
| BT 后空闲 | 0 / 0 | 0.004 / 0.004 | 512 MiB |

最终每实例下载文件分配空间约 512.016 MiB，状态目录逻辑 128 KiB、分配 120 KiB。状态文件很小不等于写入很少：下载进度和做种状态会重复写同一数据文件。上传了 128 MiB 而存储层只读约 26—27 MiB，是缓存命中的正常结果，不能推导冷盘做种没有读取成本。源文件另占 128 MiB，已有约 88.3 MiB Web ELF 为只读复用，不为两实例复制两份；这些均不计为每人下载结果。

### 对接入预算的影响与证据

本结果支持“两个独立实例在该宿主上执行少量、低速 HTTP/BT 任务，资源开销可控”的限定结论。继续保留 512 MiB/实例作为**下一轮需实测的预算候选**，不把它宣布为已通过的硬限制，也不改成“只需空闲 26 MiB”。后续应在确定用户规模后测 512 MiB 限额、更多 peer/文件、更高吞吐和长期留种；正式入口、撤权、扩展、恢复、硬配额以及 Docker/不同架构的运行成本另验。

本次任务与资源条件 5/5 已核实；详细逐需求记录、源码摘要、失败重试和检查结果进入[配套计划](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/archived/gopeed-resource-poc.md)。47 个既有 Docker 容器的 ID、镜像、StartedAt、RestartCount 在测试前、清理后和独立复核中一致；测试只调用 `docker ps` 与 `docker inspect`。本次 Gopeed、源、接收端与 namespace holders 已停止，校验哈希后删除两次实验的 10 份合成大文件，释放约 1.25 GiB；未删除前次隔离 PoC 或业务数据。

证据归档为远端 `/home/whl/anas-gopeed-resource-test-20261103-9c82af/evidence.tar.gz`，SHA-256 `d0d2e172aeefb1684a04745fb50b35434ea4cfc865bf1ffb5c4aa22e2193594a`；本地 Git 忽略副本 `test-env/reports/gopeed-resource-20261103-9c82af/` 摘要一致。归档包含时间序列、汇总、任务协议/上传证据、文件摘要、Docker 基线和实际脚本，不含随机 token。该远端与本地私有副本不是已发布的共享耐久档案。

## 13. 四实例各一 BT 与单实例四 BT 的等预算对照

**在本轮相同四任务的受控负载中，两种布局的 CPU 与磁盘开销接近，四实例增加的主要是固定内存成本，不是四倍总资源。** 四实例的 RSS 总和明显更高，但含共享程序页的重复计算；按比例分摊共享页后的 PSS 更适合判断这一部分差额。本结论不把单实例当作已具备用户隔离，也不替代前面的独立实例安全边界。

### 对照条件和实际公平性

最终测试为新加坡时间 2026-11-03 04:54:07—05:02:39，宿主和 Gopeed Web v1.9.3 ELF 同第 12 节。采用 A1/B1/B2/A2 顺序：A 为四个独立 Gopeed 各一任务，B 为一个 Gopeed 四任务，每布局两轮。每轮从空配置/状态/输出开始；源文件提前生成，复用相同四份只读源，不清除全机缓存，前轮输出在停机并校验后删除。

| 条件 | 四实例各一任务 | 单实例四任务 |
| --- | --- | --- |
| 内容与并发 | 相同四个不同 infohash/不同内容的私有种子，各 128 MiB；四任务同时运行 | 相同 |
| 源速率上限 | 每任务 2 MiB/s，整组 8 MiB/s | 相同 |
| Gopeed 总内存/swap | 4 × 384 MiB，swap=0 | 1 × 1536 MiB，swap=0 |
| CPU 执行范围 | 全部实例共享 CPU 0、1；每实例 GOMAXPROCS=2 | 相同 CPU 0、1，GOMAXPROCS=2 |
| 总进程/线程限额 | 4 × 64 | 1 × 256 |
| 引擎并发配置 | 各 maxRunning=1 | maxRunning=4 |
| 受控源 | 四个源进程，各占独立 scope，使用 CPU 2、3 | 同样四个源进程，不混入 Gopeed 统计 |

实际读取 cgroup `memory.max`、`memory.swap.max`、`pids.max` 与 Gopeed affinity 核对限制；用户 cgroup 未下放 CPU controller，因此这里是相同 CPU affinity，**不是 CPUQuota，也没有独占预留宿主核心**。后台服务仍可使用这些核心。I/O 使用进程归因计数，未设置磁盘 I/O 硬限额；两组文件量、文件系统及已知写入任务相同。

四任务先建立源连接，再以屏障放行，四个源放行时差小于 4 ms。每轮在放行后 15—55 秒取稳态窗口；39—40 条样本均确认四任务是 bt、状态 running，且每任务已下载字节介于 0 与总大小之间。共 466 条原始资源样本、16 份下载结果（2 GiB）全部大小/SHA-256 校验通过，源端每轮实际发送四份完整 128 MiB，无重复字节放大。

**统一的是限速上限，实际吞吐不是强制恒定值。** A1/B1/B2/A2 稳态有效总吞吐分别约 7.35 / 7.57 / 7.64 / 7.72 MiB/s；反序第二对的源端完整传输有效总速率为 7.672 / 7.678 MiB/s，差约 0.08%。因此下表使用完成相同 512 MiB 工作量的 CPU 总时间/I/O，以及下载峰值；另按相同下载进度核对内存，避免把跑得稍慢造成的较低平均内存当作节省。首次配对存在速率波动，不能据其墙钟时间宣布哪种布局更快。

### 整组结果（每布局两轮范围）

以下均为**整组总量**，不是每实例；内存为 MiB，CPU 时间为 Gopeed 进程用户态与内核态时间之和。下载阶段含任务初始化和完成后约 5 秒尾部；峰值为约 1 秒采样峰值。

| 指标 | 四实例各一 BT | 单实例四 BT | 判读 |
| --- | ---: | ---: | --- |
| 新实例空闲 RSS 均值 | 102.3—102.4 | 25.0—25.6 | RSS 会重复计共享映射 |
| 新实例空闲 PSS 均值 | 35.5—35.7 | 25.0—25.6 | 四实例额外约 10 MiB |
| 下载 RSS 峰值 | 615.1—650.0 | 534.4—549.1 | 不能把差值全当独占物理内存 |
| 下载 PSS 峰值 | 535.6—570.1 | 534.4—549.1 | 峰值范围接近，无四倍差距 |
| 下载 cgroup 内存峰值 | 574.2—606.7 | 551.7—552.3 | 含文件缓存和各组启动包装进程；不与 RSS/PSS 相加 |
| 完成 512 MiB 的 CPU 总时间 | 6.86—7.32 秒 | 7.27—7.50 秒 | 接近；两轮不足以证明普遍胜负 |
| 下载阶段存储层写入 | 537.13—537.29 | 557.53—562.29 | 本轮单实例略高，不能据此推导一般规律 |
| 下载阶段存储层读取 | 0—2.96 | 0—0.61 | 缓存条件下的归因读取，不是冷盘性能 |
| 下载结果逻辑/分配空间 | 512 / 512.016 | 512 / 512.016 | 相同，没有跨任务去重 |
| 保留 BT 会话后空闲 PSS 均值 | 62.5—63.1 | 40.1—40.3 | 四实例额外约 22—23 MiB |

为排除同一时间窗口进度差异，用相邻资源/任务样本按总下载字节线性插值对齐 50% 进度：四实例整组 PSS 为 308.3 / 309.1 MiB，单实例为 290.5 / 294.1 MiB，额外约 15—18 MiB。整组稳态平均 CPU 分别为四实例 9.24—10.06%、单实例 10.06—11.11%，口径仍是单核满载为 100%；应与 CPU 总时间一起阅读，不能把更长下载时间摊薄的百分比当作效率提升。

状态目录也没有简单变成四倍：四实例状态逻辑共 256 KiB、分配 224 KiB；单实例状态逻辑也是 256 KiB、分配 196—256 KiB。磁盘写入计数包含状态等重复写入，不能仅按最终目录大小推断 I/O。两轮写入差额约 20—25 MiB 未做系统调用/数据库写入归因，不将其解释为某种布局必然更省磁盘。

### 适用范围、外部变化与证据

这支持继续使用每用户独立实例：对于此处四个小型、低速、单源 BT 任务，隔离换来的固定内存增量较小，CPU 与磁盘主体开销由相同任务决定。不能推广为大量公网 peer、高吞吐、插件、长期做种时也没有差别；新实例空闲与工作后空闲也不能互换。本次实际用普通用户 namespace/cgroup 进程沙箱，**没有创建 Docker/OCI 容器，也没有测量 Docker 完整运行时开销**。

首次 5e18b6 已完成 A1/B1 的负载，但复用驱动将外部新增临时容器误判为“全量清单变化”，故该组中断且不合入最终统计。只读核查确认开始时已有的 48 个容器均未改变。最终 91d3f2 逐项保护这 48 个 ID/镜像/StartedAt/RestartCount，并保留任何新增库存差异；不是控制或修改其他作业。最终全部四轮与独立清理复核均通过，48 个原有容器未变，所有本次 scope/Gopeed 已停止；期间其他作业的临时容器事件仍保留为背景证据，不能宣称宿主没有其他活动。

原始归档为 `/home/whl/anas-gopeed-layout-test-20261103-91d3f2/evidence.tar.gz`，607340 字节，SHA-256 `894c85d9b7811e4e6b1fafc78c50b38bb37e6da789e43547f7d7814253fece04`；本地 Git 忽略副本 `test-env/reports/gopeed-layout-20261103-91d3f2/` 摘要一致。包含四轮样本、有效配置、任务/源统计、源码、限制与容器快照，以及首次中断证据。合成输出和源文件在校验后移除，私有证据和状态保留；这些私有副本不是共享耐久证据仓库。

逐要求结果、精确源码摘要和门禁记录见[配套计划](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/archived/gopeed-layout-comparison.md)。本次只对照资源布局，未实现单引擎多用户归属与文件授权，不因单实例资源稍省就绕过隔离要求。
