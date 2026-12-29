# 评审与历史快照

本目录保存针对明确日期、版本或提交基线的审查、库存和实施评估。文件名前缀日期表示评审基线，不是文档最后修改时间；后续只能补充解决状态或勘误，新的独立评审应创建新文件。

只保留仍有用的记录：所述实现已删除、发现已全部处理，或已被后续验收、需求矩阵、架构文档取代的评审直接删除，不另设归档目录。已提交的删除记录可在 git 历史中查阅；2026-10-04 清理前的全部记录见提交 `9a6921a1`，其他文档对它们的引用已改为指向该提交的固定链接。

| 文档 | 基线 | 类型 |
| --- | --- | --- |
| [非 Mail 模块发布复核](2026-12-18-non-mail-module-release-readiness.md) | 2026-12-18，`844f4dd1` 加工作树 | 26 个模块的发布筛选、实机证据、升级组阻塞与 ARM64 范围 |
| [邮件验收流程简化方案](2026-12-02-mail-acceptance-simplification.md) | 2026-12-02，`b3f4a806` 加当前工作树，邮件计划至 R192 | R192 停滞源于验收控制框架而非产品缺陷；提出 Git 跟踪运行器、VM 快照分组和可重试的验收方案，需求判据不变；待用户确认，未实施 |
| [nans 上 sy.hlong.wang 干净部署记录](2026-11-23-nans-sy-hlong-wang-deployment.md) | 2026-11-23，`b3f4a806` 加当前工作树，nans 真实安装 | 控制台已装到 9000 并停在首次配置前；记录明文引导暴露、工作区写权限等 6 个部署问题；2026-11-26 新增引导式 init、doctor、console register 处理其中两项 |
| [AI Agent Module 发布标准审计](../../modules/ai_agent/dev-docs/reviews/2026-11-22-ai-agent-release-readiness.md) | 2026-11-22，`79ec664f` 加当前工作树，本机单元与文档门禁 | 不达发布标准：执行面与模型调用未实现，预算/出网仅解析未生效，manifest 拓扑与 Forgejo 基线漂移；仅审计，未改实现 |
| [邮件、下载器、AI Agent、Forgejo、门户通知与记账的现状复核](2026-11-11-six-topics-status-review.md) | 2026-11-11，`ca2abd0a` 加当前工作树，本机构建/单元与文档门禁 | 六主题的设计、实现、界面、未完成项与文档同步；旧邮件发现四项仍在，Forgejo 两项已修复；仅审查，未改实现 |
| [Gopeed 运行期开销与设计简化审查](2026-11-05-gopeed-runtime-overhead.md) | 2026-11-05，`feb3934a65ec` 加 M10 候选工作树，定向计数 overlay | 七项运行期开销审查；同日后续候选精简六项，100ms 空间采样仍待论证；实现结果见 Gopeed 计划 §19 |
| [finance 认证慢与回调拒绝诊断](2026-11-03-finance-auth-latency.md) | 2026-11-03，finance 现行门户/Casdoor 镜像、主机与代理样本 | 宿主换页和 I/O 阻塞、登录及回调延迟、一次性状态与重复鉴权；只读诊断，全部 401 的逐项原因待闭合 |
| [七个 Module 发布标准复核](2026-11-02-seven-modules-release-readiness.md) | 2026-11-02，`6e6a777e` 加评审工作树 | Casdoor 撤权反例、PG/S3 argv 传密与轮换缺口；七模块均不批准完整发布，验证结果归各配套计划 |
| [Mail Access 职责边界与 Webhook 授权设计评审](2026-11-02-mail-access-design-review.md) | 2026-11-02，`311362ee` 加当前工作树 | 能力拆分、登记授权、用户归属与恢复；建议随后已纳入需求／设计，运行期验证待完成 |
| [邮件过滤与完成回执边界补充审查](2026-10-30-mail-filter-boundary-review.md) | 2026-10-30，DMS 16.0.1 与独立冻结 ELF、隔离协议观察原型 | 过滤器故障放行风险及 Milter 不覆盖完整最终头部的边界；执行结果见邮件计划 §4.218，未接入产品 |
| [Forgejo 与 Incus 代码及发布状态复核](2026-10-30-forgejo-incus-release-readiness.md) | 2026-10-30，`a9242c2a` 加当前工作树 | 复现 Actions 状态丢失回收缺口，核对 team 映射、镜像校验与实机证据边界；本机结果见两份配套计划，均不批准发布 |
| [邮件模块代码与 finance 测试复核](2026-10-30-mail-finance-code-review.md) | 2026-10-30，`a9242c2a` 加当前工作树，独立冻结测试制品 | 复核六项功能缺口，确认 PostgreSQL 测试数据污染及测试目录登记遗漏；本轮实机结果见邮件计划 §4.217 |
| [邮件一期代码审查](2026-10-30-mail-phase-one-code-review.md) | 2026-10-30，`a9242c2a` 加邮件与共享核心工作树 | 已复现原生追踪头回执完整性问题；Sieve、地址移交、逐封状态、引导与来源切换缺口；实际测试记录见配套计划 §4.216 |
| [ln 断网及容器故障后续排查](2026-10-27-ln-network-containers.md) | 2026-10-27，ln、打印机跳板及 finance FRP 服务端，只读实机诊断 | 原故障含局域网 ping 失败及 FRP 离线；服务端确认人工重启后才重新注册，其他代理已有恢复记录；计划重启保留；当前转发端口错误另计；持续故障具体环节仍待闭合 |
| [ln 无响应调查与看门狗评估](2026-10-26-ln-unresponsive-watchdog.md) | 2026-10-27，ln 现行主机与 BIOS 维护实测 | 原 IP 中断根因未确认；BIOS 计时器已回退 Disabled，ASF 保持关闭；后续 Intel OC 回移植、300 秒实机复位及开机自动喂狗验收见配套归档计划；仍有既有测试网络容器与 Samba 健康问题 |
| [AI Agent 方案复核与实施前问题](../../modules/ai_agent/dev-docs/reviews/2026-10-23-ai-agent-design-review.md) | 2026-10-23，`058d5c2ce872` 加工作树 | 停止/发布、基线批准、审核执行权限与验证入口冲突；复现 outbox 重试与依赖放行，未改实现；检查记录见配套计划 §30 |
| [门户后台账号复制与 anasd 服务授权方案](2026-10-23-portal-backend-credentials.md) | 2026-10-23，`058d5c2ce872` 加工作树 | 调查方案已采纳；5 分钟本人认证、宿主服务授权与自动令牌交付，当前实现和验收结果转入 service-api 配套计划 |
| [邮箱 Module 研究复核与实施建议](2026-10-22-mail-module-implementation-review.md) | 2026-10-22，`403c538d` 加工作树；DMS v16.0.1、Stalwart v0.16.26 | 稳定身份、别名撤销、地址占用与恢复边界；建议先验证 DMS，未实现或部署 |
| [Immich 初始接入评审与修正](2026-10-02-immich-integration-plan-review.md) | 固定 v3.2.4 与用户确认边界 | 设计评审；末尾修正早期方案，执行结果见私有计划 |
| [Immich master 整合评估](2026-10-07-immich-master-integration.md) | 9fc699c 与未提交工作树 | 基线差异与验证限制；最新 aa1944a 回归见私有计划 |
| [Casdoor 可信角色与撤权声明核对](2026-10-04-casdoor-claims-verification.md) | 2026-10-04，`7d612be5` 加当前未提交工作树 | 目录身份、准入和 back-channel 已实现；目录撤权已由另一任务接入；未找到 `anasRole` / CAEP 声明，本地测试通过，声明来源待确认 |
| [Incus 租约网络、HTTP 发布与端口绑定实施记录](2026-10-03-incus-lease-network-implementation.md) | 2026-10-03，`c7891162` 加当前未提交工作树 | M10a/M10b/M11/M11b/M11c、HOSTACT M5 与运行问题记录 CLI 的实现与本机门禁；撤销停止实例等五项自行决定；实机 e2e 全部未运行 |
| [finance 保留工作区部署](2026-10-02-finance-workspace-deployment.md) | 2026-10-02，审核Source25与CLI2c；finance新工作区 | 10000入口、Casdoor八Module、真实SSO编辑及验收后恢复；10月3日使用ln DNS key签发公网证书，主机TLS通过，当前外网TLS提前关闭 |
| [入站旧实现删除与宿主通道身份链简化](2026-09-30-incus-old-code-removal-and-hostd-simplification.md) | 2026-09-30，`7ad1876a` 加累积工作树 | 删除逐实例转发许可与逐发布 HTTP 入站运行时（225 个文件）；hostd 对端只认 root，调用记录取代回连 broker 与 systemd 退出观察（`HOSTACT-R-016`）；删除控制转发服务；服务安装必须带 `anas-helper`；宿主审批门禁实机结果见 §5 |
| [租约网络实机探测](2026-09-30-incus-lease-network-probe.md) | 2026-09-30，`7ad1876a` 加累积工作树；一次性 Debian 13 VM、Incus 7.0.1、docker.io 26 与 Docker CE 29 | M10a/M11b/M11c 待验证项与控制连接启动顺序：ACL 与 address set、默认拒绝入站、端口隔离、槽位固定地址、Docker 式端口表与占位；静态规则改窄规则、UDP 占位改常驻持有；据此 Incus 改为直接监听控制网关 |
| [Collabora 文档编辑失败诊断](2026-09-30-collabora-disk-pressure.md) | 2026-09-30 19:38–19:43，ln 主机现行部署 | 根分区低空间导致会话失败，健康探针及 discovery 仍成功；只读诊断，未重启或清理，提出临时存储与真实编辑验收要求 |
| [Incus proxy NAT 通配监听实机探测](2026-09-29-incus-proxy-nat-wildcard-probe.md) | 2026-09-29，`7ad1876a` 加累积工作树；一次性 Debian 13 VM、Incus 7.0.1 | 通配监听的 DNAT 不匹配目的地址，宿主外连与转发流量同端口被劫持；具体地址与 Docker 式 `fib daddr type local` 对照；诊断轮，未改实现 |
| [Incus 设计简化评审](2026-09-28-incus-design-simplification-review.md) | 2026-09-28，`dddae0c2` 加累积工作树 | 出站逐实例许可、无消费者的入站、部署热路径协调、hostd 身份链与控制转发的简化路径；未改实现 |
| [compute 租约入站简化草案](2026-09-28-compute-ingress-simplification-draft.md) | 2026-09-28，`7ad1876a` 加累积工作树 | 30 秒逐发布许可的由来、租约 ACL 入站规则与默认拒绝、无特权中介、删除范围；已采纳，2026-09-29 定稿：`none`/`published` 两档、HTTP 发布与 Docker 式端口绑定分开、多租约规则，写入 `INCUS-R-130`—`R-164`、`HOSTACT-R-014`/`R-015` 与运行问题记录要求 |
| [compute 租约出站分级草案](2026-09-28-compute-egress-tiers-draft.md) | 2026-09-28，`dddae0c2` 加累积工作树 | 四档出站与 Module 访问开关、Forgejo 官方建议映射、Incus ACL 执行与撤销；已采纳，写入 `INCUS-R-112`—`R-129` |
| [未适配发行版上的宿主供给审批链路](2026-09-27-incus-unadapted-distribution.md) | 2026-09-27，快照 `c0119e85`（`0.0.0-native.15`） | `INCUS-R-094`、`R-057`、`R-048` 实机验收 |
| [Incus 租约来源围栏 network ACL](2026-09-27-incus-source-fence-acl.md) | 2026-09-27，`fe85e510` 加累积工作树 | `INCUS-R-044`（M9a）实现与实机验收：伪造源由 Provider 网桥 ACL 丢弃、漂移可检出可修复；影响卸载盘点 |
| [Incus 镜像 prune 与 Core 租约全链路实机验收](2026-09-27-incus-image-prune.md) | 2026-09-27，快照 `c0119e85`（`0.0.0-native.15`） | `INCUS-R-072` 显式 prune、`R-055` 回滚与产物丢失、`R-111`、Core 路径来源围栏与卸载盘点 |
| [Incus 国内软件源实机核验](2026-09-27-incus-chinese-speedup-native.md) | 2026-09-26—28，逐轮冻结工作树与二进制摘要 | 三档宿主国内源后端、guest 烘焙与不可变配方检查、脚本断言修正及物理 Docker 基线；逐轮终态与边界见正文 |
| [Incus 7.0.1 两档生命周期、双栈出网与三处回归缺陷](2026-09-26-incus-vm-tier-lifecycle.md) | 2026-09-26，`fe85e510` 加累积工作树；嵌套 KVM | 两档实例全流程、同名双租约隔离、daemon 配额、双栈出网与时延基线（M2a/M6/M9a 证据） |
| [租约结束路径的真实 Core 验收](2026-09-26-incus-lease-revocation-core.md) | 2026-09-26，快照 `c0119e85`（`0.0.0-native.15`） | `INCUS-R-111`：移除消费者后证书撤销、project 保留并记 `revocation: confirmed` |
| [Incus 7.0.1 宿主供给审批实机验收](2026-09-26-incus-host-action-7.0.1-acceptance.md) | 2026-09-26，默认源改为 Zabbly `lts-7.0`（`7f0e8620`） | 三个一级发行版上的实际审批链路；`INCUS-R-047`/`R-048`/`R-057`/`R-107`/`R-108` |
| [Incus 租约围栏、归属与 7.x 限制键实机核验](2026-09-26-incus-fence-native-validation.md) | 2026-09-26，`0b61448` 加累积工作树 | 6.0.5 / 7.0.1 / 7.5.1 三档一次性 VM 16/18/19 项全部通过；物理网卡定时断链与 Debian IPv4 下载慢的处理；VM 启动、ZFS 与多工作区部署未覆盖 |
| [批量数据路径安全审阅](2026-09-26-incus-bulk-data-path-review.md) | 2026-09-26，`fe85e510` 加累积工作树 | `INCUS-R-083`（M13）：无制品下载端点与控制流内联，新增 OpenAPI 媒体类型门禁 |
| [Forgejo Runner 固定 AppArmor 加载范围与联合验收](2026-09-25-forgejo-fixed-policy-loader.md) | 2026-09-25，累积工作树；ln 实验环境 | 新不可变 Runner 镜像与真实工作流完整验收；联合停止链路另记 |
| [系统容器 Runner cgroup 与作业闭环](2026-09-22-incus-onejob-closeout.md) | 2026-09-22，`3f5242e` 加累积工作树 | 不可变镜像 OCI exec/资源限制、真实作业中断矩阵与物理 Docker 后置基线；终态见正文 |
| [Incus 网络与 proxy 权限核验](2026-09-10-incus-network-proxy-validation.md) | 2026-09-10，ANAS `f7642c5` / Incus `v7.3.0` | 固定版本源码调用链、兼容性缺陷与实机验证边界 |
| [凭据轮换机制审查：全面轮换与单独轮换](2026-09-04-credential-rotation-review.md) | 2026-09-04 工作树，HEAD `5306b63` | 轮换覆盖面、作用域语义与 resource 凭据空白 |
| [ln 根盘评估与清理](2026-10-14-ln-root-disk.md) | 2026-10-14—15，ln 评估及授权执行 | 旧 Incus 完整迁到 /data、日志归档后缩减；根盘约 48 GiB 可用，容器并发清理差异与证据见正文 |
| [用户门户设计问题、控制台联动与视觉重设计](2026-10-18-user-portal-ux-and-console-linkage.md) | 2026-10-18，`0889af2e` 加工作树 | 一次点击授予 Admins（宿主级）缺陷、入口割裂与无路由；联动方案与重设计要点；未改实现 |
| [用户门户提交前审查](2026-10-14-user-portal-review.md) | 2026-10-14，`ad1e0b98` 加本任务工作树 | 公开改密限流隐私、无效成员请求审计身份和文档状态修正；实机新制品复验见配套计划 |
| [持久目录、Provider 卷归档与原地恢复评审](2026-10-13-persistent-storage-contract-review.md) | 2026-10-13，`ad1e0b98` 加工作树 | 8 项设计问题、现有机制复用、保池恢复候选；未实现，检查结果见 AI Agent 计划 |
| [AI Agent 需求复评（2026-10-16）](../../modules/ai_agent/dev-docs/reviews/2026-10-16-requirements-review.md) | 2026-10-16 工作树 | 10 项矛盾修正、7 项一期范围简化、5 项补充；均未应用 |
| [AI Agent 编排设计审查（2026-10-13）](../../modules/ai_agent/dev-docs/reviews/2026-10-13-orchestration-design-review.md) | 2026-10-13，`ad1e0b98` 加工作树 | G1—G8 与文档矛盾；用户决定已同步设计与需求，代理/验证实例待确认 |
| [AI Agent 实例模型与编排复核](../../modules/ai_agent/dev-docs/reviews/2026-10-09-agent-instance-design-review.md) | 2026-10-09 工作树，HEAD `aa1944a0` | CLI + 模型账号实例、服务接线、凭据与失败恢复；逐项复核旧评审 |
| [AI Agent 编排设计审查](../../modules/ai_agent/dev-docs/reviews/2026-09-05-orchestration-design-review.md) | 2026-09-05 工作树，HEAD `455770b` | 编排设计、凭据边界与事件状态审查（随组件迁至 `modules/ai_agent/`） |


本轮临时存储、目录身份键及 Casdoor 的测试验收结论已统一维护在[临时存储计划](../plans/archived/workspace-temp-storage.md)、[目录身份键计划](../plans/directory-identity-key.md)及[Casdoor 计划](https://github.com/anas-project/ANAS/blob/e9511188/modules/casdoor/dev-docs/plans/casdoor-iam.md)，不再另存重复验收报告。原始证据在 Git 忽略的 `test-env/reports/2026-10-07-review-consolidation/` 保留本机副本；未建立共享归档。
