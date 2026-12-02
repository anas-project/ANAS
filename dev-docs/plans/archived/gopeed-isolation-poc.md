---
doc_type: plan
status: done
created: 2026-11-03
updated: 2026-11-03
---

# Gopeed 两用户隔离验证计划

依据：[需求矩阵](../../requirements/gopeed-isolation-poc.md)、[研究建议](../../../docs/research/web-downloader-anas-integration.md)。没有单独生产架构文档。本轮为两个独立实例的选型实验，不交付 Module 或正式 IAM 接入。

复杂度为中：两个 Gopeed 无特权进程沙箱、一套标准认证入口及受控下载/BT 夹具；每沙箱通过 Unix socket 接入入口，不使用 ln 的 Docker 部署测试。凭据仅在私有配置中，实例各挂自己的目录。共享多用户改造、跨库同步和正式身份生命周期不在本轮实现。

## 里程碑与需求归属

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M1：隔离、制品与清理 | GPPOC-R-001、GPPOC-R-006 | 已完成；ln 仅使用临时用户进程，清理后 Docker 前后基线相同 |
| M2：受控下载 | GPPOC-R-002、GPPOC-R-003 | 已完成；两用户 HTTP/HTTPS/torrent/magnet 共 8 个文件字节核验通过 |
| M3：任务和文件边界 | GPPOC-R-004、GPPOC-R-005 | 已完成；跨入口/任务/文件与保存路径反例、namespace 探针和真实 Web 通过 |

## 已知环境与实施边界

用户先指定 finance；早期只读预检及 Docker PoC 的环境保留如下。随后用户明确改为 `whl@ln.hlong.wang:2200`，不得修改其 Docker 容器；当前结果以 ln 重跑为准，不沿用 finance 通过项。ln 为 x86_64、Linux 5.15、约 6 GiB 磁盘与 3.8 GiB 可用内存，无特权 user/network namespace 可用。Bubblewrap 0.6.1 与 Nginx 1.18.0 仅下载并解包至测试目录，不修改系统包或服务。

finance 历史环境为 Docker 29.7.2、Compose v5.5.0、约 35 GiB 磁盘与 1.5 GiB 可用内存，独立 daemon/containerd/namespace。本次专属容器与网络、daemon/containerd 已停止并清理，原始证据保留；没有操作已有业务容器。历史根目录、socket 见下段。

本次 run-id：`gopeed-isolation-20261103-c5c778`；远端 `/home/whl/anas-gopeed-test-20261103-c5c778`，socket `/run/anas-gopeed-test-c5c778.sock`，namespace `anas-gpd-test-c5c778`，containerd 与数据根均独立。本地原始证据位于 Git 忽略的 `test-env/reports/gopeed-isolation-20261103-c5c778/`；该本地副本不是共享耐久档案。

ln 当前目录为 `/home/whl/anas-gopeed-process-test-20261103-c5c778`；每用户独立 mount/PID/network/user namespace，只在各自 loopback 运行 Gopeed 与受控源，私有 Unix socket 连接本次临时 Nginx。入口仅监听宿主回环 28481/28482；不改宿主路由/iptables，也不访问 Docker socket。独立测试驱动只执行 `docker ps` 与 `docker inspect`，记录既有容器 ID、镜像、StartedAt 和 RestartCount 前后基线。

## 实施检查表

- [x] 用户本轮明确指定目标，SSH 复用已登记 host key。
- [x] 官方制品、测试源摘要、namespace、挂载、临时端口与进程身份已记录；当前 ln 夹具不创建镜像。
- [x] HTTP/HTTPS 与受控 BT 字节核验；错误证书反例拒绝。
- [x] 匿名、跨入口、跨任务 ID 和路径越界反例。
- [x] 本次进程组与入口已停止，既有 Docker 容器 ID/镜像/StartedAt/RestartCount 与测试前一致。
- [x] 最终文档与全仓门禁均已执行并记录；不把其他主题的门禁失败改写为通过。

## e2e 执行记录

| 需求 ID | 脚本/用例 | 环境 | 日期 | 结果 |
| --- | --- | --- | --- | --- |
| GPPOC-R-001 | `server-gopeed-process-poc.py prepare/run/cleanup`；GPPOC-T-004 | ln 最终 r2 空目录夹具 | 2026-11-03 | 通过；固定制品与源码 SHA-256、进程 PID/启动时间核对、临时进程/端口清理完成 |
| GPPOC-R-002 | 同上 `run`；GPPOC-T-001 | 同上 | 2026-11-03 | 通过；两人各 HTTP/HTTPS 文件 524288 字节，SHA-256 一致；localhost 错误证书主机名被拒绝 |
| GPPOC-R-003 | 同上 `run`；GPPOC-T-002 | 同上 | 2026-11-03 | 通过；每人 torrent/magnet 各一文件，协议为 bt；每个 seed 分别发送 32 块，magnet 元数据请求各 1 次；4 份落盘 SHA-256 一致 |
| GPPOC-R-004 | 同上 `run` 与 `gopeed-isolation-poc.js`；GPPOC-T-003 | 同上；本机独立 Chrome context，经回环 SSH 隧道 | 2026-11-03 | 通过；列表/ID 不交叉，他人 ID 查询失败且暂停/删除不影响对方；跨账号入口 401；实际 Web 渲染通过 |
| GPPOC-R-005 | 同上 `run` 与 Web；GPPOC-T-004 | 同上 | 2026-11-03 | 通过；最终入口匿名/跨用户文件请求拒绝，越界保存路径拒绝；沙箱 UID 1000，看不到宿主 Home、他人目录或 Docker socket；两人 mount/net/PID/user namespace 均不同 |
| GPPOC-R-006 | `docker ps` / `docker inspect` 前后基线；GPPOC-T-004 | ln，仅只读 Docker | 2026-11-03 | 通过；容器 ID、镜像、StartedAt 与 RestartCount 前后完全一致，测试驱动没有 Docker 写调用 |

## 剩余工作

本次确认范围内 6/6 条件通过，PoC 完成。正式 Module、目录 anchor 绑定、OIDC/撤权、实例动态分配、ED2K、公网 DHT/NAT、插件/解压、容量及备份恢复均未验证，不由本结论推导通过。

## 最终基线与关键结论

最终工作区 `/home/whl/anas-gopeed-process-test-20261103-c5c778-r2`，工具/只读输入复用前一工作区，应用状态与下载目录从空目录开始。Bubblewrap 仅以普通用户运行，每用户独立私有文件系统、网络与 PID；Gopeed 和受控 HTTP/HTTPS/BT 源只在各自 loopback 通信，Unix socket 由本次用户态 Nginx 映射至 127.0.0.1:28481/28482。没有安装系统包、修改宿主路由或操作系统服务，也没有修改 ln Docker 容器。

源码为 `90750a9bd73fec03031a2181a13ba9a706b31e33` 加本主题工作区文件，精确摘要存于 `source-manifest.json`。主要基线：

| 制品/源码 | SHA-256 |
| --- | --- |
| 官方 `gopeed-web-v1.9.3-linux-amd64.zip` | `52444c86ffb5152c89d1c3a3b074285c4ef6dd3dabc9d4ae097cc703e0fa3e15` |
| 官方 Gopeed Web ELF | `8a581d66d1420f9cd188a0cfe1324e26bbaf3270aa251e08158deb685066f208` |
| ln 受控源/Unix socket 桥接 ELF | `6f1739dcdea15e3dce0aba0b05be950aa3602288f637d0f16e8cda6944d05247` |
| ln 进程测试驱动 | `a9eaaa055e443ce18c1b8b48736802d73841fb2578f8c0a673dbf53508f12668` |
| Go 受控源源码 | `be0cf936a055985522962ff09ce2a7e2835ed1f844952462d0849124c8584155` |
| Web 测试源码 | `dae112bdfc3077b295bd1500c0dfa69c42d02215847f1104b43a2736719eab9e` |

**原生 v1.9.3 不等于完整访问边界。** 在沙箱内不带任何凭据请求已知 `/fs/tasks/<id>/same-http.bin` 可以取得文件，原文 SHA-256 与对应用户的 HTTP 下载一致；最终 Nginx 入口对同一请求拒绝匿名和跨用户凭据。Gopeed 后端没有暴露在宿主网络，两个私有网络也彼此独立。这证明“每用户独立实例 + 文件系统/网络隔离 + 全路径认证入口”的组合可行，不证明上游原生支持多租户。

真实 Web 通过两个独立 Chrome context 加载 Flutter 页面并打开已完成页；每人显示四个已完成文件，当前浏览器凭据查询仅得本人实例任务，交叉入口 401。正向页面固定测试证书 SPKI；额外的 Playwright API 请求仅为测试 CA 忽略系统信任，不影响 Gopeed HTTPS 下载的证书验证与错误证书反例。

## 失败与修正记录

- finance 准备阶段保留 Docker 客户端目录权限、构建等待、internal 网络无法按预期发布端口的失败；后改只读挂载官方静态二进制，并仅为认证代理添加发布网络。用户切换目标后，finance 专属容器/网络与 daemon/containerd 已清理，历史结果不代替 ln。
- finance 原始 `downloadConfig.protocolConfig` 仅含 bt，v1.9.3 `Merge` 整体替换默认 map，HTTP `Fetcher.Resolve` 访问空配置崩溃；Docker 显示 OOMKilled=false、退出码 2。去掉部分 map 覆盖并使用默认协议配置后，HTTP/HTTPS 正常；没有修改上游代码。这是配置触发的固定版本缺口，不能概括为所有 HTTP 下载均崩溃。
- 受控 seed 的初版断言错误地要求 `.torrent` 也交换元数据。修正为每个 torrent 均有实际块传输、magnet 有元数据请求，并仍核对 task.protocol 与文件原文 SHA-256；最终 ln 每用户各 64 块、1 次元数据。
- ln 初版用户态 Nginx 尝试系统默认 fastcgi 临时路径，补全本次用户目录后启动成功；没有创建系统路径。
- ln 首轮协议/任务/Web 通过后，普通 `nsenter --user` 不能进入 Bubblewrap 网络所属的外层 user namespace。探针经 NS_GET_USERNS 先进入所属 namespace，再进入内层应用 user namespace；全新 r2 工作区完整重跑通过。该探针错误没有被当作 Gopeed 缺陷。

## 证据与门禁

原始 JSON、Docker 前后快照、下载文件摘要、源码清单、浏览器 JSON/PNG、测试日志及重试留在远端私有 `evidence/` 与本地 Git 忽略的 `test-env/reports/gopeed-process-isolation-20261103-c5c778/`。凭据和私钥不进入 Git；本地副本不是共享耐久档案。

finance 历史归档 `/home/whl/anas-gopeed-test-20261103-c5c778/evidence.tar.gz`，SHA-256 `1dc5f0bfc5da74880c9c44944fad26475962a46c148e58ff1b9b69bda7ca6e9e`；本地取回副本摘要一致。最终 ln 归档 `/home/whl/anas-gopeed-process-test-20261103-c5c778-r2/evidence.tar.gz`，SHA-256 `b20224d3e7d0b1af2d516468af7273deca14754a1deacaaf0235ccb809bcd5f8`；包含逐需求 JSON、JUnit、摘要、Docker 前后基线、实际文件及摘要、浏览器 PNG/JSON 和测试源码。两处远端与本地副本仍未发布为共享耐久证据仓库。

最终 ln 归档已取回，本地 SHA-256 与远端一致。源码清单内的进程驱动摘要与实际运行报告一致。清理后的独立只读复核确认进程组均已结束、28481/28482 不再监听；本次浏览器 SSH 隧道也已关闭。测试数据和证据仍保留在上述私有目录，不是常驻服务。

| 检查 | 结果 |
| --- | --- |
| Python 语法、Node 语法、Go 受控源交叉编译 | 通过；不将语法检查等同于运行验收 |
| 本主题 catalog 生成与验证 | 通过；独立临时根校验 1 个主题、4 个 active 用例；README 由生成器产生 |
| `docs:check-requirement-status`、`docs:check-plan-status`、`docs:check-status`、本次文件 `git diff --check` | 通过 |
| `docs:build` | 通过；VitePress 18.17 秒，只有既有的大 bundle 提示 |
| `docs:check-requirements` | 需求归属检查通过；全仓 catalog 阶段失败：其他主题 `MAILACCESS-T-009`、`MAILACCESS-T-010` 的 implementation_digest 过期。本次没有改动或代为刷新这些用例 |

本次已确认的 PoC 行为条件 6/6 通过；**仓库全局 CI 仍非全绿**，不能将本主题独立校验替代全仓门禁。原始检查日志在本地证据目录的 `check-*.log` 与 `docs-build.log`。下一步若继续，应单独设计 ANAS 身份与实例生命周期；不把临时 Basic Auth 和手工目录配置直接提升成生产实现。
