---
doc_type: research
status: proposed
created: 2026-11-21
updated: 2026-11-21
evidence_as_of: 2026-11-21
---

# 下载后端替代方案与 aria2 适配评估

## 1. 结论

**没有找到比 Gopeed 更符合 ANAS 下载需求的开源项目，建议继续使用 Gopeed。** 可以用 aria2 做后端：它能像 Gopeed 一样每人一个实例、以本人 UID 运行。但换过去后，有五处不能直接满足需求，要由 ANAS 补代码，或者接受能力下降：

1. **上游基本停止维护**：最后一个正式版是 1.37.0（2023-11-15）。2024 年以来的 40 个提交几乎都是 CI 依赖升级，只有一个 GnuTLS 证书用途校验修复；未关闭 issue 有 1121 个。固定版本和安全修复只能靠自己构建，或改用 Motrix 维护的分支。
2. **浏览器取回文件没有现成能力**：aria2 和 AriaNg 都不提供文件下载。GPD-R-036 要求的认证后 Range 下载和独立限速，要由 ANAS 自己写一套文件浏览和下载服务。Gopeed 原生有 `/fs/tasks/...`。
3. **接口过滤更难**：aria2 只有一个 JSON-RPC 入口，网关要解析每个调用，包括 `system.multicall` 批量调用和 WebSocket 消息，再按白名单放行。`changeGlobalOption` 能改并发数、全局限速、`log` 和 `save-session` 文件路径；`addUri` 能带 `dir`、`out`、代理和请求头。Gopeed 的 REST 接口按路径过滤即可。
4. **RPC 密钥会进浏览器**：AriaNg 把 RPC secret 存在浏览器里，每次请求都带上。要满足 GPD-R-011，网关得在服务端替每个调用注入 token，并拒绝浏览器自带的 token。
5. **协议能力有得有失**：
   - 失去 Gopeed 的 ED2K。
   - 没有 uTP（BT 的 UDP 传输方式，相关 issue #263、#1386 仍未关闭），也不支持 BitTorrent v2（#1685 仍未关闭），BT 能连上的 peer 会少一些。
   - 能增加 FTP、SFTP 和 Metalink。

aria2 的优点：HTTP 下载很成熟，C++ 实现的内存占用应该更小（本轮没有实测）；下载完成后执行命令的钩子只能在启动参数里设置，不能经 RPC 修改。但换后端要重做现有网关过滤、引擎补丁、做种管理页和全部实机证据，这些收益抵不上成本。

## 2. 范围与方法

- 需求基准：[Gopeed Module 需求矩阵](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/dev-docs/requirements/gopeed-module.md) GPD-R-001—054。重点是每人一个实例、以本人 Samba UID 运行、OIDC 登录、HTTP(S)/BT/magnet、浏览器取回文件、可靠判断空闲、管理员受控限速。
- 资料来源：GitHub API 当日返回的仓库、发布和提交信息，各项目官方 README，以及 [aria2 官方手册](https://aria2.github.io/manual/en/html/aria2c.html)。网页搜索工具本轮不可用，因此候选来自[上一轮研究](web-downloader-anas-integration.md)的发现结果，另补了近期活跃的 Motrix v2、Cloudreve、OpenList 和 rqbit。可能有遗漏，尤其是没发 GitHub 发布的小项目。
- 没有部署或实测任何新候选。下文的“能力”指官方文档声明的能力。

## 3. 候选快照（2026-11-21）

| 项目 | 最新版本 | 最近推送 | 许可证（GitHub 识别） | 形态 | 与 ANAS 的主要差距 |
| --- | --- | --- | --- | --- | --- |
| [Gopeed](https://github.com/GopeedLab/gopeed) | v1.9.3（2026-03-18）；v2.0.0-beta.4 预发布（2026-11-03） | 2026-11-21；10 月以来 49 个提交 | GPL-3.0 | Go 引擎 + Flutter UI，REST 接口 | 当前选型。原生认证和文件权限缺口已用补丁和网关处理 |
| [aria2](https://github.com/aria2/aria2) | 1.37.0（2023-11-15） | 2026-06-25 | GPL-2.0 | C++ 引擎，JSON-RPC/WebSocket | 见第 4 节 |
| [AriaNg](https://github.com/mayswind/AriaNg) | 1.3.15（2026-10-05） | 2026-10-05 | MIT | aria2 的静态 Web 前端 | 没有登录和文件下载；设置页暴露全部 aria2 参数 |
| [Motrix v2](https://github.com/agalwood/Motrix) | v2.4.5（2026-11-20） | 2026-11-21 | MIT（README） | 重写的 Electron/Node，带 NAS 无界面服务和 Web UI；引擎是 [Motrix 维护的 aria2 分支](https://github.com/motrixapp/aria2)（v1.37.0-motrix.25） | 单用户，远程客户端靠设备配对码；2.4.0 到 2.4.5 只隔两周，还不稳定 |
| [Cloudreve](https://github.com/cloudreve/cloudreve) | 4.19.1（2026-09-18） | 2026-10-20 | GPL-3.0 | 多用户网盘，离线下载由 aria2/qBittorrent 节点执行 | 用自己的账号和存储，下载引擎以单一 UID 运行；不能按本人 Samba UID 写 Home |
| [OpenList](https://github.com/OpenListTeam/OpenList) | v4.2.10（2026-11-19） | 2026-11-21 | AGPL-3.0 | 多存储网盘，带离线下载 | 同上，而且是整套网盘产品 |
| [Flood](https://github.com/jesec/flood) | v4.16.4（2026-11-01） | 2026-11-20 | GPL-3.0 | 多用户 Web UI，每个账号连自己的 BT 客户端 | 只支持 BT；账号体系是自己的，没核实能否接 OIDC |
| [qBittorrent](https://github.com/qbittorrent/qBittorrent) / [Transmission](https://github.com/transmission/transmission) | 5.3.0 / 4.1.4 | 2026-11 | 未识别 | BT 客户端，Web UI 单用户 | 只支持 BT |
| [rqbit](https://github.com/ikatson/rqbit) | v9.1.0（2026-10-29） | 2026-11-03 | 未识别 | Rust BT 客户端：HTTP API、Web UI、支持 uTP、文件流支持 Range、Basic 认证 | 只支持 BT；没有 HTTP 下载 |
| [MeTube](https://github.com/alexta69/metube) | 2026.11.14 | 2026-11-14 | AGPL-3.0 | yt-dlp 的 Web 前端 | 只下视频站点内容，单用户 |

“未识别”表示 GitHub 没识别出 SPDX 许可证，不代表没有许可证；正式采用前要逐个核对 LICENSE 原文。

## 4. aria2 对照 ANAS 需求

前提是沿用现有架构：每人一个 aria2 容器，以本人 UID 运行，只挂本人目录，前面是 ANAS 认证和网关。这样 aria2 本身不需要多租户能力。

| 需求 | aria2 情况 | 结论 |
| --- | --- | --- |
| GPD-R-001 固定版本、补丁最小 | 上游正式版停在 2023 年。[Motrix 分支](https://github.com/motrixapp/aria2) 近期修过 RPC 嵌套输出路径（#32）、畸形 torrent 拒绝（#28）、重定向限制（#26），说明上游有安全相关缺口；但这个分支只有 13 个 star，主要为 Motrix 兼容维护 | **风险**：要自己固定构建和跟踪安全修复 |
| GPD-R-002 HTTP/HTTPS/torrent/magnet | 都支持，HTTPS 默认校验证书 | 符合 |
| GPD-R-003 扩展协议 | 有 FTP、SFTP、Metalink；没有 ED2K、uTP、BT v2 | 有得有失 |
| GPD-R-010、028、030 用户不能改平台限制 | `changeGlobalOption` 可改 `max-concurrent-downloads`、`max-overall-download-limit`/`upload-limit`、`log`、`save-session`、`dir` 和代理；`addUri` 等可带 `dir`、`out`、`all-proxy`、`header` | **要补**：网关解析 JSON-RPC（含 multicall、WebSocket）并按白名单放行；`log`、`save-session` 必须拒绝，否则能以本人 UID 往任意可写路径写文件 |
| GPD-R-011 后端凭据不进浏览器 | AriaNg 在浏览器保存 RPC secret，每次调用都携带 | **要补**：网关服务端注入 token，并剥离浏览器传来的 token |
| GPD-R-015、016 可靠判断空闲 | `getGlobalStat`、`tellActive`、`tellWaiting` 能拿到活动、等待和做种状态；完成后钩子不能经 RPC 设置 | 符合，要改写现有观察器 |
| GPD-R-017 停止后恢复、原暂停任务不自动开始 | 任务状态靠 `--save-session` 和 `save-session-interval` 定时写入；两次写入之间崩溃会丢最近新增的任务记录（文件还在）；完成任务默认不保存 | **要补**：每次修改后显式调用 `saveSession`，并实测暂停状态能否恢复 |
| GPD-R-022 非 root、本人 UID | 可以以任意 UID 运行 | 符合 |
| GPD-R-023 保存路径不越权 | 原生没有目录白名单 | 和 Gopeed 一样靠网关校验加只读挂载，过滤点更多 |
| GPD-R-033—035 全局和个人限速 | 引擎内只能限单实例，跨实例的共享上限仍要宿主 HTB | 和现状相同，没有简化 |
| GPD-R-036 浏览器取回文件 | aria2 和 AriaNg 都没有 | **最大缺口**：要新写文件浏览和下载服务（认证、Range、限速、权限） |
| 本人做种管理 | 每个任务有 `seed-ratio`、`seed-time` | 要改写 ANAS 的做种页 |
| GPD-R-052 多语言 | AriaNg 有多语言，含中文 | 基本符合 |
| 内存与名额 | C++ 引擎，常见反馈占用较小 | 可能有利，本轮未测 |

## 5. 换成 aria2 的工作量

复杂度评为**高**。原因：

- 网关从“按 REST 路径过滤”改成解析 JSON-RPC 和 WebSocket 消息，并维护参数白名单。
- 新增一个文件浏览和下载服务。
- 重写引擎观察器、做种管理、恢复和停止逻辑。
- 废弃 Gopeed 的 6 个补丁，aria2 自身的安全修复另找来源。
- nans 和 ln 上已有的实机证据（HTTP/BT、公共目录、限速、Core 发布）全部要重新执行。

正式验收虽然仍是 0/54，但这些实机证据代表已经排除过的大量真实问题。换后端会把它们清零。

## 6. 建议

1. **继续使用 Gopeed**，按现有计划推进实机验收。
2. **跟踪两个变化**：
   - Gopeed v2 正式版：已有 beta.4 预发布，要评估升级对现有补丁和官方 UI 的影响。
   - Motrix v2 无界面服务：它是“维护中的 aria2 分支 + NAS Web UI”，稳定后可以再评估。目前它单用户、发布还很频繁。
3. **只有确认需要 FTP、SFTP 或 Metalink 时**，再考虑把 aria2 加为第二个下载引擎，并单独评审第 4 节的“要补”项；不要整体替换 Gopeed。

## 7. 未核实项

- 各候选在 ANAS 容器中的实际内存和 CPU、aria2 暂停状态的恢复行为，本轮都没有实测。
- Flood 能否接 OIDC、rqbit 的许可证原文，没有核对。
- 网页搜索不可用，没覆盖不发 GitHub 发布的项目。
