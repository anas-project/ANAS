---
doc_type: plan
status: implementing
created: 2026-10-24
updated: 2026-12-24
---

# 邮件 Module 与目录集成计划

> 2026-12-17 Mail 0.1.0-r1 已冻结，nans 已验证双架构包并完成 AMD64 新装和地址移交。发布进度见文末 MAIL-RELEASE-20261217。

> 2026-12-06 用户决定删除 Casdoor 与 Authelia Module，LLNG 是唯一 IAM Provider。下文 Casdoor 相关待办不再执行，其历史证据保留但不计入 LLNG 验收；Casdoor 专属判据的处理以配对需求为准，未标记为通过。
> 仍以 Casdoor 夹具建模的历史邮件脚本（`mail-access-install-prepare.py`、`server-mail-recycled-identity-e2e.py`、`server-mail-journal-recovery-e2e.py`、`server-mail-native-authorization-e2e.py`、`server-mail-outbound-*-e2e.py`、`server-mail-restore-faults-e2e.py`、`server-mail-directory-evolution-e2e.py`、`server-mail-access-*.py` 及对应 Playwright 驱动）引用已删除的 Casdoor 镜像，不能直接重跑；回归需要这些场景时先改为 LLNG 夹具（`test-env/scripts/mail-acceptance` 已只支持 LLNG）。

本计划承接[正式要求](../requirements/mail-integration.md)，安排 Go + PostgreSQL + DMS + Roundcube 的 Module 实现。本主题覆盖邮件 Module 与 Samba/IAM/门户的协作，继续归根 dev-docs。当前保持 developing / implementing。2026-11-14 在 nan 的隔离环境中，以 `nan.hlong.wang` 完成了 Casdoor 和 LLNG 的真实 Core 安装、基本浏览器链路、应用读信授权、原生故障矩阵，以及正式停机备份到空工作区的恢复；R-029/R-030/R-031 的恢复和 R-034 的 AD 故障撤权取得完整判据证据。§4.228 对 72 项有效要求的冻结结论为 9 项完整通过、39 项尚未闭合、23 项受阻、R-072 实际 systemd 启动失败；这是上轮历史证据，不是实现完成百分比。续轮 §4.229 已关闭该启动缺陷并通过实际启动/收件/重启，增加绑定已保存修订的只读配置核验，并以四项正式 Core 停机故障补齐 R-035 整条验收。逐封逐收件人发送状态现已按原 R-074 单元与 e2e 判据完成验收；完整跨人员地址移交、最终正向启用/readiness 闭环及公网实测仍未完成，M1—M6 均保持实施中；续轮未把全部 72 项重新执行一遍。

> 2026-12-18 0.1.0-r2 在 nans.lan 隔离虚拟机完成新装和地址移交，不改变 r1 冻结或发布状态。范围与证据见 [Web 改版计划 M6](web-ui-redesign.md)。既有验收结论保持原范围。

## 2026-12-24 首次部署计划回归

MAILMOD-R-065 相关的部署前置配置已在 nans.lan:18080 通过。用户确认首次独立新域允许空目录基线和示例配额。Chrome 确认页展示四项配额，未手填 Samba 邮件参数，计划包含 Mail、Samba DC 和用户门户。测试包、失败重试及清理记录见[控制台计划](console-redesign.md)。本次未执行 apply，目录实际写入、Tutorial 与邮件收发仍按原验收范围核验。

## 1. 已确认方向与证据基线

用户已选定 Go 作为邮件统一认证入口、复用 PostgreSQL、个人别名落 AD、主箱别名与独立箱并存；一期同步 AD 公司目录并实现撤权，共享联系人留二期。2026-10-30 用户确认最新职责：Samba 保存邮箱及地址数据，邮件 Module 管理并以受限身份写入，门户仅在建号时检查冲突；取代 2026-10-25 的门户维护方案。用户已确认 D4 的两类非登录 AD 对象及共享地址占用方案，现有内部模型不能冒充该目录结构和跨入口协调已实施。主地址自动改名当前不实现，只保留稳定身份及将来旧址转同箱别名的设计位置。

2026-10-24 用户继续要求加入 Cloudflare Email Routing、SMTP2GO Free、Resend 等外部服务，并追加公网入站 TCP 25 检测及不通时每分钟轮询收信服务器。供应商配置、云端路由、模式选择和拉取任务都由 Go 管理，DMS 执行 SMTP 收发和队列；复用现有操作状态、PostgreSQL 与 Postfix。官方接口核查见[研究 §11—12](../../docs/research/mail-routing-alias-and-module-access.md)，当时未配置真实云账号或执行公网测试。随后用户授权从 Chrome 取得测试凭据并开通 R2，完成 §4.2 云协议验证；2026-10-25 又指定 `mail-poc.bengbu.cc.cd`，批准本机 Token 增加该 zone 的 DNS/邮件路由/区域设置权限，以及将本轮受限取信凭据交给 finance 隔离工作区，过程见 §4.3。

用户进一步要求整理可一键部署的云中转与其他接入选项。已在[研究 §13](../../docs/research/mail-routing-alias-and-module-access.md)比较直投、自管云中转、托管 API、外部 IMAP、Worker/R2 和其他端口/Webhook，并在[架构 §11](../../docs/architecture/portal-account-mail-administration.md)记录选择页面及部署提案；这次请求是方案整理，未创建云主机或追加实施范围。

后续用户确认两种云来源都采用通知后立即取信加每 60 秒补取；2026-10-24 曾取消 NAS 直投并转为云端持久中转。2026-10-27 又确认增加管理员显式选择的 NAS 直接 SMTP 收件；Gmail、其他端口及正文 Webhook 直投和自动降级仍取消。R-051/R-053/R-055 保持废弃，新路径与状态提示按 R-073/R-074 验收；既有原型不当作正式 Module。

完整方案复杂度仍为**高**：Go/DMS/Roundcube 与共享 PostgreSQL、AD、IAM 存在地址同步、统一撤权和跨组件恢复；云接入增加持久源、受管目标、通知/交付回执、去重和保管策略。NAS 直收由管理员显式选择，不恢复端口故障自动切换。用户已确认直接收件、逐封状态与两种云安装自动化，不再重复请求同一设计批准；实际资源与参数仍须按已授权范围落地，不默认新增队列或第二套人员认证。

简单的“Roundcube 直连 DMS + AD”省掉管理状态，但不能满足已确认的单人多箱、邮箱范围凭据、可追踪地址变更和统一撤权。它不作为无声缩减范围的替代方案。第一阶段继续保留薄 Roundcube 插件和 DMS 固定接口适配；此前未安排公共邮件 Contract。2026-10-30 用户新增的受限应用读取契约作为下述专项推进，不扩展为通用邮件框架或独立服务。

### 1.1 可复用的实验结果

[原型计划](archived/mail-webmail-poc.md)记录早期登录、分箱、目录撤权及恢复的 20 项实验。正式结果只采用第 4 节逐项判定。

## 2. 实施前决策与阻塞

新增专项：[邮箱访问契约计划](archived/mail-access.md)基于当前邮件 Module，规范来源为[独立需求](../requirements/mail-access.md)，设计见[契约草案](../../docs/architecture/mail-access-contract.md)。应用登记与委托接入本主计划 M1/M2 的 Go/数据库和协议边界；只读与选择性撤销接入 M2/M4；正式配置、恢复与发布回归接入 M6。具体新增工作、阻塞和 `MAILACCESS-R-*` 结果只在专项计划维护，不重复加入本主计划的里程碑归属表。

2026-11-02 专项按用户确认调整为 Webhook API：登记、配置跳转、用户订阅与身份绑定、稳定 ID、正文／分页及恢复；应用 IMAP／通用整箱主动读取延后。当前主计划的旧验收基线不因此变更，新版运行期条件只在专项计划登记。

下表区分已确认和仍待决事项。D1 已写入需求矩阵 R-033—037，D9 的用户确认行为写入 R-056—059；其余事项继续按各自行的状态处理，不因记录在计划中自动成为新增验收条件。

| 编号 | 问题与建议 | 状态 / 影响 |
| --- | --- | --- |
| D1 | 三类故障纳入一期：地址操作恢复、目录故障与撤权隔离、停机/恢复安全及旧会话失效 | 2026-10-24 用户已确认；归属 R-033—037，配置生效沿用 R-017；R-033 有目录故障子集，R-034 第 43 轮实机子集通过，R-037 第 45 轮实现候选；正式完整恢复和全部故障仍待验收，不新增服务 |
| D2 | 独立箱开通权限、每人箱数、别名数、容量与限速、允许域及保留地址 | 2026-10-25 已确认本人自助、管理员可代办；箱数、别名数、每箱容量和发送限速由管理员在 Tutorial 初始化时显式设置，不默认无限额。2026-10-26 finance 初始化已确认：mail-poc.bengbu.cc.cd，每人 2 个附加箱、10 个别名、每箱 2 GiB、每分钟 30 封；主箱系统生成及本人别名自助方向保持 |
| D3 | 账号禁用或单箱停用后是否继续收件，地址保留和人工释放规则 | 2026-10-25 已确认继续收件，停止对应登录和发送，保留地址及数据，不自动转让；不实现未经确认的地址释放；R-068 为用户已确认的建号冲突显式移交例外 |
| D4 | Samba 保存邮箱和地址，邮件服务管理并排重，门户仅建号检测；外部 AD 写入冲突如何隔离与提示 | 2026-10-25 用户明确“同意这个草案”：采用邮箱资源及地址占用两个非登录对象；邮箱以独立 mailbox_id 标识，owner 字段引用人员现有 anasIdentityAnchor，别名记录指向具体箱，proxyAddresses 保存有效别名，三个受控目录入口共用占用规则。人员共用登录及 R-068 管理员明确移交也已确认，不再询问。2026-10-30 用户再次确认同步需求并开始迁移管理职责；复用既有目录模型，不新增存储或服务。高复杂设计确认门槛已解除；OID/schema、ACL、并发及中断恢复先在隔离域实施验证，finance 目录已按确认策略初始化 3 个主箱和 6 个地址占用，见 §4.43；历史进度见 §4.15 |
| D5 | IAM 与目录协调 | 2026-12-06 确认仅保留 LLNG，Mail 使用通用 OIDC。目录全量核对 15 秒，事件检查 1 秒，单次上限 5,000 个对象和 50,000 条成员边。 |
| D6 | 真实外发 | Resend 与兼容 SMTP（eusend）按受控域和收件人逐次授权。早期转发退信与后续成功证据分开保存，见 MAIL-OUTBOUND、MAIL-ROUNDTRIP、MAIL-EUSEND。 |
| D7 | 收件模式 | Worker/R2 与自管云采用持久暂存，NAS 每分钟拉取，可选通知加速。另支持显式选择 NAS 直接 SMTP 收件。无自动降级、Gmail 或正文 Webhook。 |
| D8 | 云中转一键部署先建议已有专用 VPS；自动购机需另选云商/预算；最长离线期、暂存容量、备份与到期策略 | 已有 osa 验证主机，隔离实验见 §4.6；用户选择已交付副本按恢复窗口自动清理，并要求容量上限及超出后清理最老邮件。2026-10-26 用户已确认已交付副本保留 7 天、云暂存总容量 2 GiB：满时清理最老已交付副本，仍不足拒收并告警，未交付不自动删除。D8 清理歧义已解除，部署包待落实；不自动购买或覆盖既有服务 |
| D9 | Webhook 仅通知，NAS 立即取信，保留 60 秒轮询；分别记录通知与交付成功并统一去重 | 已确认 R-056—059；本地原型采用 5 秒超时、起点后 1 分钟/5 分钟最多各一次重试。独立原型的真实 NAS 与实际 60 秒调度见 §4.5；正式调度和两种来源通知验收见 MAIL-NOTIFY-20261216，公网入口需单独提供 |

D1 已退出待确认清单，无需再次确认相同范围。现有 `MAIL-R-*` 后缀变更不在本轮删除，M3 必须呈现与邮箱稳定归属的兼容方案。若需要修改跨 Module 契约或现有范围，再说明影响后确认。

## 3. 里程碑与需求归属

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M1：Module 骨架与稳定数据模型 | R-001—R-003、R-018、R-032 | 实施中 |
| M2：Go 登录、Roundcube 交接与协议授权 | R-008—R-013 | 实施中 |
| M3：邮箱、别名与管理页面 | R-004—R-007、R-014—R-017、R-033、R-067—R-068 | 实施中 |
| M4：公司目录、事件与多端撤权 | R-019—R-027、R-034 | 实施中 |
| M5：云端收件、外部 SMTP 与配置引导 | R-038—R-041、R-043—R-050、R-052、R-054、R-056—R-066、R-069—R-077 | 实施中 |
| M6：持久保存、恢复及发布证据 | R-028—R-031、R-035—R-037 | 实施中 |

各里程碑的功能判定已覆盖跨版本基线，冻结制品复验和发布情况见文末。

M1 → M2 → M3；M4 的目录读取可在 M1 后推进，最终撤权依赖 M2。M5 的配置与接口准备可在 M1 后推进，完整云端验收依赖 M2/M3，云端恢复部分与 M6 联合执行。M6 的保存清单从 M1 就维护，最终验收待 M3/M4/M5 完成并汇总前五阶段结果，不重复认领需求 ID。二期共享联系人不建一期里程碑，不把尚未实现的共享 CRUD 算作遗漏或已交付。

### 发布前清单（2026-12-17）

按下方结果表累计 73 项有效要求，已废弃的 R-042 不计入。跨版本证据中 73 项均通过。原始逐项判定 `mail-requirement-assessment-20261202.json`（SHA256 `2a2a35c41287ca76cbf39f4fb577fd66ff6e894e548b239fb46252ae103fec1c`）保存在 nans `~/anas-mail-acceptance-evidence/`，后续增量以各轮记录为准。尚未在同一发布候选上重验全部要求。

- **A 已验证的接入功能**
  - [x] R-039 入站失败原因与恢复、R-041 目标不明时隔离并报告，见 MAIL-INBOUND-20261216。
  - [x] R-040 真实 Worker 规则增删及重启恢复，配合受控响应超时和 429 后的云端回读、实际收件验证，见 MAIL-INBOUND-20261216。
  - [x] R-062 显式切换收件来源，T-127 正常路径、T-128 故障续行已通过，用户接受剩余分支的存储与单元证据。
  - [x] R-077 从直接收件无损切换到 Worker/R2，见 SOURCE-ENABLE-20261205-R13。
  - [x] R-060 两种来源在 NAS 离线时独立持久保存，见 CLOUD-INTAKE-20261215。
  - [x] R-075 自管 VPS 安装与收信、容量耗尽、告警与恢复重投均已实测，见 MAIL-RETEST-20261216。
  - [x] R-056、R-057、R-059 两种真实来源均通过签名通知、提前取信、迟到通知、离线重试与恢复补取，见 MAIL-NOTIFY-20261216。
  - [x] R-050 独立外网检查已由 finance 执行，nans 核验两份有效的完整握手报告，过期、空输入和本机报告均为未知。见 MAIL-VPS-PATH-20261216。
  - [x] R-043、R-044、R-070 已完成 Resend 三身份往返及独立接收核验，见 MAIL-ROUNDTRIP-20261217。
  - [x] R-049 已完成 Cloudflare 与 Resend 真实往返、eusend 受管外发和 126 收件核对，见 MAIL-EUSEND-20261217。
  - [x] R-073 公开 MX、地址、受信 TLS、信封分箱、拒绝转发、交付及故障恢复已核对，见 MAIL-DIRECT-PROOF-20261217。
- **B 直接收件启用**
  - [x] R-065 已用新信验证常驻服务经队列释放、跨 60 秒自动续验后的入站启用，见 MAIL-DIRECT-LIVE-20261217。
  - 若首发不含某种收件/外发方式，须由用户确认缩小范围；不得静默豁免。
- **C 当前版本回归与发布收尾**
  - [x] 已补齐候选源码、参数展示、VPS 与页面回归，修复仓库门禁并复核依赖与发布状态。首次失败见 MAIL-PREFLIGHT-20261217。
  - [x] nans 上对前一轮工作树制品 `9075f0eb-wb49f017ee3b2` 完成受影响路径回归，包括安装与冷启动、登录与交接、地址管理、撤权、备份恢复及两种云来源收信。`9075f0eb-wdeaafa6f1149` 对入站改动重新安装并复测 T-129、T-130。通知专项在 `9075f0eb-w392a6edb27e8` 对应运行镜像及独立测试 Hook 上执行 T-131、T-132。
  - [x] 工作树快照在 nans 全新安装，冷启动及 R-068 地址移交 15 项均通过。
  - [x] 冻结发布提交并核对源码、构建方式与制品差异，按变更范围用 `test-env/scripts/mail-acceptance` 重跑受影响项。
  - [ ] 执行发布门禁，记录源码/制品摘要和共享证据位置；全部适用项通过后标 done 并归档。

后续项（2026-12-06，选项 B，不阻塞本版）：未启用邮件目录时门户建号不预留地址。首次启用时
`bootstrap-mail-directory` 的主箱导入为这些人员补建主箱与占用；但引导完成后只核查，邮件目录启用后又关闭期间新建的
人员，再次启用时不会补建。需要时另立判据，补“再次启用时的补建”或禁止启用后关闭。

未验证观察（2026-12-06，nans r2，不阻塞本版）：在已运行、邮件目录关闭的 LLNG 测试栈上就地开启
（`config import` 后 `apply --allow-risky`），候选 samba_dc 的 `bootstrap-mail-directory` 失败（脚本按设计不输出原因），
健康检查超时后运行器回滚到原容器；栈内当时有门户写入账号与 PORTAL-T-007 夹具对象。初始化即开启的新栈引导正常。
原因未定位，是否为缺陷待在独立快照上重现后判定；“已有部署后开启”是真实使用路径，建议补一次专门验证。

遗留观察：MAILMOD-T-123 首次正式运行在 `observe-replacement` 出现一次 503，此后 9 次正式运行未复现，原因未定位；移交页面的新提示未经浏览器实测。二者不新增验收条件，若在回归中复现则按 R-068 重开。

## 4. 正式验收记录

下表按需求 ID 记录跨版本判定。正式用例见 `test-env/cases/mail-integration/`。旧节号及逐次失败记录的查阅方式见表后索引。

| 需求 ID | 脚本/入口 | 环境与基线 | 日期 | 结果 |
| --- | --- | --- | --- | --- |
| MAILMOD-R-001 | 正式三组件部署及门户入口 | §4.228（nan.hlong.wang，冻结源 `ca2abd0a`+工作树，产品源至 `79ec664f` 未变；`requirements-final.json` SHA256 `99db2d20…`）：正式 Core 安装 AD/IAM/Portal/Mail，Casdoor 与 LLNG 各自真实 AD 浏览器经 Portal 卡片→Go→本人 Roundcube，仅向 IAM 提交一次人员密码；复用共享 PostgreSQL | 2026-11-14 | 通过 |
| MAILMOD-R-002 | 稳定身份与同名重建 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：已完成实际同用户名新生产anchor、新密码LDAP绑定及APP_mail准入、fresh无旧Cookie的真实IAM拒绝。 | 2026-12-02 | 通过 |
| MAILMOD-R-003 | 系统主地址边界 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：正式管理员/普通角色的主址与primary保护负例、本人/代办alias与追加箱真实UI已经完成；独立AD回读证明mail、sAMAccountName及其他人员属性不变，PG/DMS/RC身份稳定。 | 2026-12-02 | 通过 |
| MAILMOD-R-004 | 别名收发与历史保留 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：history r1 seed/add/default实际PASS＋r2原commit只读续测完整PASS：同箱alias原生双向收发； | 2026-12-02 | 通过 |
| MAILMOD-R-005 | 独立邮箱隔离 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：本人正常UI追加箱、管理员代办、普通跨人/跨箱拒绝与无额外AD登录用户已实际完成； | 2026-12-02 | 通过 |
| MAILMOD-R-006 | AD 受管别名写入 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：真实本人/代办增加与原commit移除经独立AD proxy精确delta回读，primary mail/sAMAccountName/人员其他属性保持； | 2026-12-02 | 通过 |
| MAILMOD-R-007 | 跨入口地址竞争 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：实际普通两人race r2只有一个AD/PG/Postfix有效owner，operation重放不多建箱；primary/独立地址冲突与修改operation拒绝已实际； | 2026-12-02 | 通过 |
| MAILMOD-R-008 | 真实 IAM 无感进入 | §4.228（nan.hlong.wang，冻结源 `ca2abd0a`+工作树，产品源至 `79ec664f` 未变；`requirements-final.json` SHA256 `99db2d20…`）：MAILMOD-T-001 在 Casdoor、LLNG 两种真实 IAM 下已有 IAM 会话无感进入 Go 与本人 Roundcube；OIDC 声明负向由单元覆盖 | 2026-11-14 | 通过 |
| MAILMOD-R-009 | 交接单次兑换与错误绑定/过期/重放拒绝 | §4.228（nan.hlong.wang，冻结源 `ca2abd0a`+工作树，产品源至 `79ec664f` 未变；`requirements-final.json` SHA256 `99db2d20…`）：正式 Core 两种 IAM 下真实 Go→Roundcube 交接成功且 URL 无交接码；错误会话/邮箱绑定、并发唯一兑换、过期与重放负向由实际 PostgreSQL/HTTP 组件测试（受控对端）覆盖 | 2026-11-14 | 通过 |
| MAILMOD-R-010 | 协议单箱凭据 | §4.228（nan.hlong.wang，冻结源 `ca2abd0a`+工作树，产品源至 `79ec664f` 未变；`requirements-final.json` SHA256 `99db2d20…`）：实际 DMS OAuth IMAP/授权 SMTP 拒绝错箱用户名，PostgreSQL 绑定协议身份/邮箱/发件人；正式 Roundcube 正常协议收发通过 | 2026-11-14 | 通过 |
| MAILMOD-R-011 | 凭据到期/轮换/撤销 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：当前 actual native rotation 在旧 access 尚余 83.819 秒时拒绝旧 IMAP/SMTP 和 refresh 重放，新 grant 可用且父会话保留； | 2026-12-02 | 通过 |
| MAILMOD-R-012 | 信封与可见 From 反例 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：实际SMTP提交已覆盖信封和可见From的他人、同人另箱和已移除地址拒绝，必须精确554/5.7.1授权原因；本人主址/同箱别名正控通过，健康且旧凭据仍有效。 | 2026-12-02 | 通过 |
| MAILMOD-R-013 | Go 故障提交门禁 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：Go pause及PostgreSQL pause两组actual outage r2已PASS； | 2026-12-02 | 通过 |
| MAILMOD-R-014 | 管理权限/CSRF/审计 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：实际三角色UI/API覆盖普通跨人/跨箱、伪造owner、域、Origin/CSRF、primary删除拒绝及admin代办；独立只读AD/PG/DMS与绑定审计无秘密已PASS。 | 2026-12-02 | 通过 |
| MAILMOD-R-015 | 管理页与 Webmail 跳转 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：当前正式 profile/primary/追加箱列表和未验证公网状态、匿名 API/页面拒绝已实际检查；真实 DMS 停止使卡片 pending/关闭、恢复后同页自动 ready，进入实际 RC 并可见返回管理。 | 2026-12-02 | 通过 |
| MAILMOD-R-016 | 别名移除与保留 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：原alias.remove真实saved/AD回读并保持retained占用与不可再占用；r2新fresh同box观察者核原response及completed audit，不重放操作。 | 2026-12-02 | 通过 |
| MAILMOD-R-017 | 实际配置就绪 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：真实DMS故障pending/按钮禁用，服务端提交后响应丢失显示结果未知且新签发被拒；同PG Mail重启、DMS恢复、同操作ID重试后确认AD/PG/DMS一致再进入真实RC。 | 2026-12-02 | 通过 |
| MAILMOD-R-018 | 受限绑定与内部操作 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：本轮 T094 实际五类 Secret 分离、reader LDAPS、三身份真实 LDAP 读取/越权属性写拒绝/无特权组； | 2026-12-02 | 通过 |
| MAILMOD-R-019 | 用户/组/成员目录变化 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：T092 r3真实AD profile、direct/nested/primaryGroup变化到实际RC公司目录已PASS，公开人员集合/来源核对准确。 | 2026-12-02 | 通过 |
| MAILMOD-R-020 | Roundcube 目录与补全 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：T092 r3真实RC list/autocomplete精确publicSet和私有地址/系统账号排除；新增group-routing r2实际PASS10. | 2026-12-02 | 通过 |
| MAILMOD-R-021 | 公司通讯录来源与能力反例 | §4.228（nan.hlong.wang，冻结源 `ca2abd0a`+工作树，产品源至 `79ec664f` 未变；`requirements-final.json` SHA256 `99db2d20…`）：Casdoor、LLNG 真实 AD 公司人员与组在 Roundcube 只读可见且与私人来源分离；未启用来源、写操作、缺服务认证、伪造 owner、无效会话等负向由服务单元覆盖 | 2026-11-14 | 通过 |
| MAILMOD-R-022 | 人员目录访问边界 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：T092 r3正式actual forged owner/mailbox/group参数不扩权、无效group name精确503+Unavailable+无地址后正常200正控、本人primary→additional… | 2026-12-02 | 通过 |
| MAILMOD-R-023 | AD 撤权与旧连接 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：四种真实AD准入丧失触发均已实际完成：disable、direct退组、nested退组与delete。 | 2026-12-02 | 通过 |
| MAILMOD-R-024 | 应用/IAM 双向登出 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：原文逐项已充分：保留既有 Casdoor 真实 IAM-origin 与故障退出；当前 LLNG 经正常官方 Mail hook 升级后，原冻结12项原生IAM退出实测14. | 2026-12-02 | 通过 |
| MAILMOD-R-025 | 会话精确撤销与重新启用 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：新发现的 LLNG 独立会话误撤已修复并按原断言实际复验：唯一生产更改为Mail通用注册要求logout SID； | 2026-12-02 | 通过 |
| MAILMOD-R-026 | 事件属性与失败游标 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：根独立校验原native归档/两项Linux实际PASS日志、原真实LLNG LDAP故障不清空人员、六个未变生产/测试源和当前四组实际journal结果。 | 2026-12-02 | 通过 |
| MAILMOD-R-027 | 独立游标与全量补偿 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：当前四组真实journal重启/重复突发、不完整记录及周期核对、实际inode轮转、保留缺口全部通过；producer及LDAP不重启，原属性/日志与完整健康恢复。 | 2026-12-02 | 通过 |
| MAILMOD-R-028 | 实际持久挂载清单 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：独立component组合已充分：旧真实DMS GTUBE过滤拒收且实际raw.eml原文逐字保留，三项生产源与固定子例同字节； | 2026-12-02 | 通过 |
| MAILMOD-R-029 | 正式命令空环境恢复 | §4.228（nan.hlong.wang，冻结源 `ca2abd0a`+工作树，产品源至 `79ec664f` 未变；`requirements-final.json` SHA256 `99db2d20…`），§4.228.5：正式 Core 停写备份→空工作区恢复逐项相等；新登录后正文、约 21 MiB 附件摘要、移动文件夹/Flagged、发件身份及每页 173 条偏好保持 | 2026-11-14 | 通过 |
| MAILMOD-R-030 | 真实队列恢复投递 | §4.228（nan.hlong.wang，冻结源 `ca2abd0a`+工作树，产品源至 `79ec664f` 未变；`requirements-final.json` SHA256 `99db2d20…`），§4.228.5：真实 deferred 后 hold 的 `9D9D56FB1` 随备份恢复，原文/信封/目标相同，释放后恰好一次入箱，未丢弃或重新提交 | 2026-11-14 | 通过 |
| MAILMOD-R-031 | 共享依赖恢复与再登录 | §4.228（nan.hlong.wang，冻结源 `ca2abd0a`+工作树，产品源至 `79ec664f` 未变；`requirements-final.json` SHA256 `99db2d20…`），§4.228.5：同一停写基线保存并恢复 AD/IAM/共享 PostgreSQL/Secret/配置及全部数据；恢复后真实 IAM 登录、公司目录与跨箱拒绝保持；缺 Secret 副本恢复被 `meta_incomplete` 拒绝 | 2026-11-14 | 通过 |
| MAILMOD-R-032 | 生命周期及 Provider 矩阵 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：原文契约+e2e已充分：两provider均保留真实正式Core/通用binding/OIDC/RC证据，Casdoor保留实际冷备份与空workspace恢复； | 2026-12-02 | 通过 |
| MAILMOD-R-033 | 地址操作中断/超时/重放及重启恢复 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：原实际LDAP占用/写边界与真实PG持久intent，加当前实际UI服务端提交后丢响应、下游pending、原PG保留下Mail重启、同operation重试一次收敛、AD/PG/DMS/audit独立回读，覆盖地址中断… | 2026-12-02 | 通过 |
| MAILMOD-R-034 | 正式 T004：真实浏览器、AD 离线、Go 重启及 DMS 恢复 | §4.29；Mail47/Samba51，fixture55/run56，全序列及旧 Go/RC Cookie 拒绝通过；固定结果/制品已存 finance 持久档案 | 2026-10-26 | 通过 |
| MAILMOD-R-035 | 正式 Core 备份与 T085 四项停机故障 | §4.228.5 真实声明停机、Btrfs 冷捕获、正式备份与空工作区恢复通过；§4.229.3 在同一 Core ELF 补齐停机失败、实际超时、假成功仍运行和真实停止后状态未知。四例均 `stop_failed`，无备份/快照，补偿后原容器及配置不变且健康 | 2026-11-14 | 通过 |
| MAILMOD-R-036 | 不一致状态的访问门禁 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：当前四类实际故障已完整组合：Secret preflight meta_incomplete；file late restore_failed+持久guard阻apply； | 2026-12-02 | 通过 |
| MAILMOD-R-037 | v15 启动撤销及实际进程重启子集通过 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：root已读11个实际组件与5个生产源后接受pass_with_composite_actual_evidence：A真实Core冷备份/空恢复+持久fence、仍未过期Go拒绝、旧RC匿名授权消失+新IAM/nativ… | 2026-12-02 | 通过 |
| MAILMOD-R-038 | Tutorial 草稿/权限/域选择候选已实现 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：Retained independent UI choice/draft and ordinary-user refusal evidence plus actual normal ConfigService/manag… | 2026-12-02 | 通过 |
| MAILMOD-R-039 | Worker/R2 与 VPS 实际收件、故障原因及恢复 | 2026-12-05 T-124 `20261205T084449Z-source-enable-llng-0d077f1f82`（`0d077f1f`，sha256 `525d2d36…`，基线 `20261205T083429Z-baseline-llng-0d077f1f82` sha256 `d6180d9a…`）：所选 Worker/R2 来源经真实 public MX → Worker → R2 → Mail → DMS 存入并激活后，入站才判为可用（激活前 `inbound_enabled=false`）。MAIL-INBOUND-20261216 的 T-005、T-073 在受控 DNS 与浏览器中验证 MX 主机、优先级、目标 IP 变化和解析失败。T-129、T-130 真实验证缺少证明、来源不可达、暂存压力、规则冲突、同域回环及恢复，公网 DNS 未改动 | 2026-12-16 | 通过 |
| MAILMOD-R-040 | 逐地址规则管理，重启、超时及限流后的回读与恢复 | 2026-12-15 nans `1c0d8571`：T-129 `20261215T103541Z-cloud-intake-llng-1c0d85714c`（`50341326…`）、T-130 `20261215T101413Z-vps-intake-llng-1c0d85714c`（`6dde560b…`），见 CLOUD-INTAKE-20261215：真实增删、重新加入、重启后单条收敛、未纳管规则不变均通过；2026-12-16 两次重启后重新验证，既有规则保留，暂停期间待发布别名补建，详见 MAIL-RETEST-20261216。本轮 T-129 复测通过，另用受控故障验证真实写入后客户端超时、一次注入 429 后的重试、云端唯一规则和实际投递。历史间歇失败缺当时日志，未推定根因，详见 MAIL-INBOUND-20261216 | 2026-12-16 | 通过 |
| MAILMOD-R-041 | 两种来源信封分箱、撤址拒收、目标不明时隔离与恢复 | 2026-12-15 nans `1c0d8571`：T-129 `20261215T103541Z-cloud-intake-llng-1c0d85714c`（`50341326…`）、T-130 `20261215T101413Z-vps-intake-llng-1c0d85714c`（`6dde560b…`），见 CLOUD-INTAKE-20261215：Worker 与 VPS 均按信封分箱，伪造头/Bcc 不改归属，撤址后（含遗留规则）SMTP 拒收、主地址照常。MAIL-INBOUND-20261216 的 T-008、T-009 覆盖缺失目标与分页。T-129、T-130 在两种实际来源上验证目标失效不入队、不确认，管理员看到错误，同批其他收件正常，恢复后仅投正确邮箱一次 | 2026-12-16 | 通过 |
| MAILMOD-R-042 | 用户取消 | 2026-10-26 明确不使用 SMTP2GO；移出一期及阻塞清单，不复用 ID | 2026-10-26 | 已废弃 |
| MAILMOD-R-043 | Resend 三身份真实投递 | MAIL-ROUNDTRIP-20261217。经 DMS 分别提交主地址、同箱别名和独立箱。126 收件人逐封确认发件地址、正文及附件。 | 2026-12-17 | 通过 |
| MAILMOD-R-044 | 外部代发授权与回复回箱 | MAIL-ROUNDTRIP-20261217。沿用原授权边界测试，补齐三种 From 的真实回复。三封各一次回到所属箱，收件方回复地址未被中继替代。 | 2026-12-17 | 通过 |
| MAILMOD-R-045 | 额度/拒绝/重试/投递结果 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：Original R045 now has sufficient actual component and e2e evidence. | 2026-12-02 | 通过 |
| MAILMOD-R-046 | 独立凭据/TLS 与固定权限候选部分通过 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：Root original-clause decision combines retained T099/T098/v5 evidence with independently audited T105 r2 compl… | 2026-12-02 | 通过 |
| MAILMOD-R-047 | 显式服务切换与队列处置 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：Full R047 evidence is sufficient by independently preserved actual components plus existing unchanged no-fallb… | 2026-12-02 | 通过 |
| MAILMOD-R-048 | 来源版本、迟到操作及未知状态授权子集通过 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：Original cold backup contains real managed source configuration and Secret references, routing and draining mo… | 2026-12-02 | 通过 |
| MAILMOD-R-049 | Cloudflare 与 Resend 真实往返、eusend 受管外发通过 | MAIL-ROUNDTRIP-20261217 与 MAIL-EUSEND-20261217。已核对套餐、额度、测试域及服务商投递结果。126 收件人确认发件身份、正文与附件。 | 2026-12-17 | 通过 |
| MAILMOD-R-050 | 独立外网逐地址 TCP、SMTP、TLS 状态和有效期 | T-037 定向回归通过。修复后 finance 的两份独立报告在 nans 通过 T-133，完整核对当前 MX、唯一 A、问候与 TLS，过期后为未知。失败样本及网络波动见 MAIL-VPS-PATH-20261216 | 2026-12-16 | 通过 |
| MAILMOD-R-052 | 正式 Consumer/账本/原生入库与回执重试子集通过 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：Recommendation: sufficient combined unit + actual PG/native/production-relay evidence for the stated paginatio… | 2026-12-02 | 通过 |
| MAILMOD-R-054 | 管理员来源状态、固定错误与 Tutorial 卡片候选已实现 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：The original R054 status, retention/limits, safe failure classification and durable history clauses are eviden… | 2026-12-02 | 通过 |
| MAILMOD-R-056 | 两种来源在保存原文及目标后发出签名通知 | T-131/T-132 实测独立的 v2 签名和目标校验、202 前持久登记、提前取信与 60 秒轮询。单元覆盖未完成原件、伪造签名、拒绝错误字段和登记失败。见 MAIL-NOTIFY-20261216 | 2026-12-16 | 通过 |
| MAILMOD-R-057 | 通知送达与最终交付分开记录 | T-129/T-130 验最终回执重放 200、冲突 409。T-131/T-132 在云端回读通知与交付记录，迟到通知不回退交付时间或重投，原件仍保留。见 MAIL-INBOUND-20261216、MAIL-NOTIFY-20261216 | 2026-12-16 | 通过 |
| MAILMOD-R-058 | 正式 Consumer/PG 已验部分并发和回执恢复；实际通知及完整恢复待完成 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：Two completed stored tasks and one rejected unfinished task survive cold recovery. | 2026-12-02 | 通过 |
| MAILMOD-R-059 | 通知失败有界重试，轮询独立补取 | T-131/T-132 实测 Mail 停机、202 正文超时、429、503、三次耗尽与恢复。两种真实来源保留原文和目标，NAS 恢复后仅投递一次。受控断连、认证失败和重试终止另有单元回归。见 MAIL-NOTIFY-20261216 | 2026-12-16 | 通过 |
| MAILMOD-R-060 | Worker/R2 与自管 VPS 云端持久保存 | 2026-12-15 nans `1c0d8571`：T-129 `20261215T103541Z-cloud-intake-llng-1c0d85714c`（`50341326…`）、T-130 `20261215T101413Z-vps-intake-llng-1c0d85714c`（`6dde560b…`），见 CLOUD-INTAKE-20261215：两种来源均先在云端持久保存原文与可信目标，Mail 停止期间路由不变，恢复后补取入箱 | 2026-12-15 | 通过 |
| MAILMOD-R-061 | 正式 Go 持续取信与 60 秒调度候选已实现 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：All three actual 18-field comparisons completed without mismatch. | 2026-12-02 | 通过 |
| MAILMOD-R-062 | 管理员显式按地址切换收件来源：逐地址持久记录、每步读回、重放幂等；目标未就绪不切；重启后不重发写入，重新验证目标后同一切换改绑续行；部分切换时未切换地址仍由旧来源接收补取；不改归属、出站，不转 NAS 直投 | 2026-12-15 nans：T-127 `20261214T160906Z-source-switch-llng-19237b1844`（`8884f418…`）正常路径通过；T-128 `20261214T185659Z-source-switch-faults-llng-5aed9d0052`（`1248637d…`）故障路径通过。写入已发出后回应丢失的 reconcile 分支与 Cloudflare 429 限流由 T-120 存储/单元层覆盖，用户确认接受为完成 | 2026-12-15 | 通过 |
| MAILMOD-R-063 | 管理员 Tutorial 及确认方案选择，MAILMOD-T-005；2026-11-11 六步向导候选见 §4.227 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：R063 is Tutorial selection/re-entry/guidance and unverified gating. | 2026-12-02 | 通过 |
| MAILMOD-R-064 | 材料、官方指引及仅接受 Secret 引用 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：Original materials/permissions guidance plus actual full T099 current-source twelve-combination matrix and nor… | 2026-12-02 | 通过 |
| MAILMOD-R-065 | v16 草稿、版本竞争与未核验不启用；云来源按实际证据启用通过 | 2026-12-05 T-124 `20261205T084449Z-source-enable-llng-0d077f1f82`（`0d077f1f`，sha256 `525d2d36…`，基线 `20261205T083429Z-baseline-llng-0d077f1f82` sha256 `d6180d9a…`）：无来源和已安装未核验时不可启用；云端存取、原文往返、路由、本地存入、DNS、限额、依赖全部通过后 `inbound_enabled=true`，出站未核验时总启用仍为否。MAIL-DIRECT-LIVE-20261217 补齐直收常驻服务正例。准备后未启用，实际入箱并清理队列后两个接口均确认入站启用，跨周期复核通过。 | 2026-12-17 | 通过 |
| MAILMOD-R-066 | 日期/官方来源、共享限额及未知状态 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：Direct cloud_storage remains correctly not-applicable.Unknown is an allowed actual result; | 2026-12-02 | 通过 |
| MAILMOD-R-067 | 建号地址冲突查询及处理选择 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：Composite actual pass recommendation.Original whole-run failed because its observer expected 200; | 2026-12-02 | 通过 |
| MAILMOD-R-068 | 2026-12-04 运行器从 `e273de4a` 连续 6 次正式运行扩展版 MAILMOD-T-123，每次 15 项全部通过：冲突准备、三方确认绑定、按序移交、重放/恢复幂等、单次归属转移、在途邮件隔离、新旧人员各见其箱；原箱草稿/附件/私人联系人/Roundcube 偏好保留且不进新箱；旧箱回复使用 Y、X 不再可发信、历史头未改写；系统主地址、唯一默认地址和普通移除别名不获释放。见文末 T123-EXTENDED-FORMAL-20261204-R2 | 无 | 2026-12-04 | 通过 |
| MAILMOD-R-069 | 直发候选、隔离原生 TLS/明文回退及 finance 草稿页面子集通过 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：T101 now proves actual controlled MX/A and private TCP25, explicit default and managed-domain direct routes wi… | 2026-12-02 | 通过 |
| MAILMOD-R-070 | 入站和独立出站核验通过 | MAIL-ROUNDTRIP-20261217。沿用 T-124 分层检查，补齐独立 126 IMAP 实收、旧证明失效及重新激活后两个接口的正向结果。 | 2026-12-17 | 通过 |
| MAILMOD-R-071 | 普通用户收发状态提示 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：No additional current-formal repeat is needed. | 2026-12-02 | 通过 |
| MAILMOD-R-072 | Worker 与 VPS 受限安装候选 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：依 root §328 原判据对账关闭 R072：复用既有安装/冲突/受限凭据/中断恢复与真实 Debian/systemd 证据，加 §327 唯一实际 Worker/R2 PrepareRuntime、独立 immu… | 2026-12-02 | 通过 |
| MAILMOD-R-073 | 直接收件草稿与离线风险提示 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：MAIL-DIRECT-20261217 补充公网 25、主地址、别名、密送、拒绝转发、离线和网络恢复。MAIL-DIRECT-PROOF-20261217 补齐公开 MX/A/AAAA 查询、受信 TLS、真实验证信清理后原件及 HTTP 分项复核。 | 2026-12-17 | 通过 |
| MAILMOD-R-074 | 本人逐封逐收件人状态 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：Original R074 unit + e2e criterion is fully supported by retained T114 11 top-level/85 subtests, same-source U… | 2026-12-02 | 通过 |
| MAILMOD-R-075 | VPS 直接收件完整链路和容量恢复 | 2026-12-15 nans `1c0d8571`：T-129 `20261215T103541Z-cloud-intake-llng-1c0d85714c`（`50341326…`）、T-130 `20261215T101413Z-vps-intake-llng-1c0d85714c`（`6dde560b…`），见 CLOUD-INTAKE-20261215：经受限 SSH 安装 VPS 中转，公网 MX→VPS→NAS→DMS 入站验证激活；未绑定/已移除地址在 VPS 拒收；离线保留、恢复补取、重复抑制、最终入箱均通过。2026-12-16 T-130 在 9075f0eb 及修复制品上通过容量、暂拒、告警和恢复重投（5d177f01…、c3bbc283…），见 MAIL-RETEST-20261216 | 2026-12-16 | 通过 |
| MAILMOD-R-076 | 逐步引导和只读 MX 观察候选；§4.227 分步向导显示服务端分项状态 | 2026-12-02 逐项判定（`mail-requirement-assessment-20261202.json`，SHA256 `2a2a35c4…`，nans 证据目录）：Recommendation: sufficient for the original guidance/state-separation/unverified-blocking requirement. | 2026-12-02 | 通过 |
| MAILMOD-R-077 | DMS 启动时“先排空再切换”迁移与 Hook 只读校验（`MAILMOD-T-125` 单元）；正式验收随 `MAILMOD-T-124` 在 nans 由直接收件切到 Worker/R2 | 通过：T-125 单元通过；T-124 `20261205T084449Z-source-enable-llng-0d077f1f82`（`0d077f1f`，sha256 `525d2d36…`，基线 `20261205T083429Z-baseline-llng-0d077f1f82` sha256 `d6180d9a…`） 在已排空的直接收件基线上换新代次切到 Worker/R2，DMS 采用新声明并实际收到验证信 | 2026-12-05 | 通过 |

### 历史基线与证据索引

表内 §4.x、R 批次号及早期脚本路径对应 Git `9075f0eb7c13147e2af97c55c4c27a5fde9fc091` 的同名计划。自 Worker/R2 原型到身份、目录、备份恢复及接入实测的逐轮记录（含失败、未知和重试）保留在该版本。精简前完整计划和旧测试快照另存 nans 私有目录 `~/anas-mail-acceptance-evidence/mail-history-FPAkMwLh.tar.gz`，SHA256 `f97f9aa0ec5d8adbac32635a97092d38c0541c56f0300943facb087363eae28e`。逐项结论以本表和后续复验为准，历史候选不能代表当前制品。

#### ln 当前版本与配置重生成复测（2026-10-30）

当时浏览器 16 项通过，render_env 与 runtime_restore 重生成一致，地址写入凭据仅挂载到 Mail，门户冲突检查没有触发建号。该记录仅作历史对照，本轮未访问生产环境。

### T123-EXTENDED-FORMAL-20261204-R2

R-068 将撤下后的投影权限与声明移走后的操作权限分开。修复 `e273de4a` 后 nans 连续六次移交测试通过，每次 15 项。原基线、拒绝码和分轮归档见历史同名章节。

### SOURCE-ENABLE-20261205-R13（`0d077f1f`，通过）

- 基线 `20261205T083429Z-baseline-llng-0d077f1f82` 通过（sha256 `d6180d9a…`）。T-124 `20261205T084449Z-source-enable-llng-0d077f1f82` 通过（259.7 s，sha256 `525d2d36…`）：DNSBL 关闭确认；无来源不可启用；直接收件声明换为新代次；Core 安装 Worker/R2 并 apply；Mail 显示来源地址 `https://anas-acc-719358.<子域>.workers.dev` 并存入草稿；激活前不可启用；公网 MX → Worker → R2 → Mail → DMS 存入并激活，验证信绑定所选邮箱；激活后入站检查全部通过、`inbound_enabled=true`，出站未核验故总启用为否。
- 云端清理：Worker、R2（3 个对象）和本次规则均删除，读回 `worker=false bucket=false rules=0`；用户的 catch-all 规则未动。
- 结论：R-077 通过；R-039、R-065、R-070 的 Worker/R2 入站正向条款通过，其余条款见上表。

### SOURCE-SWITCH-20261205（R-062，`MAILMOD-T-127`）

R-062 在 nans 的正常切换 T-127（`19237b18`）与故障续行 T-128（`5aed9d00`，归档 `1248637d…`）通过。前序失败包括 DNS、观察锁竞争、目标重新验证后绑定过期。修复后覆盖目标未就绪拒绝、部分写入重启、重新验证续行和无重复规则。响应丢失与限流分支的证据范围见发布前清单。

### CLOUD-INTAKE-20261215（T-129、T-130）

在 `1c0d8571` 分别验证 Worker/R2 和自管 VPS 的信封分箱、NAS 离线持久化、恢复投递和去重。具体运行编号和摘要见历史同名章节。容量与失败原因的缺口由下文 12 月 16 日复验覆盖。

### MAIL-RETEST-20261216（慢速取信、容量、规则与回归）

本轮使用 nans.lan 的隔离测试环境。日期按新加坡时区，运行 ID 按 UTC。以下 SHA256 可在 nans 的 `~/anas-mail-acceptance/commits/<制品标识>/` 查阅完整清单。运行证据存于 `~/anas-mail-acceptance-evidence/`。测试制品来自 `9075f0eb7c13147e2af97c55c4c27a5fde9fc091` 加指定工作树补丁，未创建发布提交。

- `9075f0eb-w990a83b45c40` 包含中转与路由摘要的 Go 修复。源码包 `4248560d…`，制品清单 `fe18c3c8…`，Mail 和 DMS 镜像归档 `3fb8ce0f…`、`3dae58e7…`。默认域名安装 `20261215T161906Z-baseline-llng-9075f0eb-w` 通过（证据 `4fe48b02…`，磁盘 `16554ac7…`）。VPS 基线首次同秒目录冲突，重试 `20261215T161918Z-baseline-llng-9075f0eb-w` 时三台 6 GiB 虚拟机并行，内核因内存不足终止其中一台，Core 安装 SSH 退出 255（`21e36f07…`）。此后本轮按可用内存排队启动。另一轮测试在本轮开始后又启动了第三台，保留内存和进程快照供复查。
- `9075f0eb-wb49f017ee3b2` 在前一版上补管理页错误提示。源码包 `081eda2a…`，制品清单 `9b5f9812…`，Mail 包 `387f0fef…`，Mail 和 DMS 镜像归档 `cded815b…`、`a130d363…`。两版均用 Go 1.26.10 交叉构建 Linux/amd64 可执行文件，在 nans 用原运行阶段打包，沿用并校验 11 份未改的镜像。两版 Linux/arm64 中转二进制相同（`081052ea…`）。

**复现与修正**

- T-048（R-052、R-058、R-075 取信路径）在 nans 用中转和 NAS 客户端限速下载 5,242,860 字节。修复前 64 KiB/s 在 61.73 秒中断，仅读到 4,036,856 字节。认证后的原文下载改为每写完 64 KiB 续期，仍受 60 秒单次写入和整封任务时限约束。修复后 64、128 KiB/s 分别用时 80.11、40.06 秒，字节数和内容均匹配。
- T-012、T-080（R-040、R-054、R-062）在 nans 独立 PostgreSQL 18.7 和受控 HTTPS 服务中，四项旧测试全部复现失败。按现行配置注册来源并区分未发出和已发出的切换操作后，3 项通过，剩余一项暴露路由摘要错误码丢失。修复后四项通过，临时库和容器已清理。此处没有实测 Cloudflare 公网限流。
- T-005、T-102（R-054）管理页只在路由栏解释 10 个已知 Cloudflare 码，保持其他通道和任意文本过滤。八语言受控浏览器测试首轮 75/79，旧模拟响应缺失 `inbound_enabled` 与 `outbound_verified`，补齐后受影响组 6/6 通过。合计 79 项有通过证据。
- T-130 旧容量用例在 5 MiB 上限、4 MiB 控制预留下，等大 256 KiB 邮件重投后仍放不下下一封，告警继续存在符合容量规则。保留原限制，改为先存 3 封约 300 KiB 邮件，再提交约 192 KiB 邮件。只接受 DATA 阶段 451，逐封核对摘要、原文保留、恢复入箱、回执和重投后的余量与告警。
- T-129 在加别名后立刻重启，原运行时的发布凭据会失效。记录暂停时的规则和操作，以主地址重新验证入站，再检查别名仅有一条规则且指向原 Worker，已有规则 ID 不变，持续 60 秒。此前 `25451f4d` 缺少现场记录，无法反推那一轮的唯一原因。
- 复现与修复前后的 PostgreSQL、限速和本地测试记录见 nans `mail-retest-20261216-b49f017e.tar.gz`（`ac1aa5da…`，含首轮 T-129 脚本）。修复后 PG 日志 `014677b4…`，限速日志 `6db74bc6…`。本地 Mail Go 测试 733 项通过、172 项跳过，Worker 49/49，Core 运行时绑定定向检查及 Mail 的 go vet 通过。增加管理页文案后另跑 Mail service 测试和 go vet 通过。跳过项未按通过计算。

**nans 运行记录**

- T-129 首轮 `20261215T163052Z-cloud-intake-llng-9075f0eb-w`（`9075f0eb-w990a83b45c40`，证据 `0c16c889…`，脚本 `d1d23cc1…`）21 项通过。R-040 观察到旧发布凭据已过期，原因为 `runtime_not_healthy`。此时新增别名已有一条规则，重新验证主地址后原规则 ID 和 Worker 不变，持续一分钟无重复。R-041 验证信封分箱、伪造头、Bcc 与撤址后遗留规则拒收。R-057 回执重放 200、冲突 409。R-059/R-060 离线保留、恢复补取和再次重启不重复均通过。未纳管规则未变，清理读回 Worker 与桶均不存在、匹配规则 0，虚拟机正常关闭。该轮未覆盖重启时尚未生成的规则。
- T-130 历史容量扩展在 `1c0d8571` 上遇到配置接口 404（`b1600b9b…`）、告警未清（`2c0838be…`）及三封邮件仍在下载（`52f91d69…`、`82231fb6…`）。并行旧版本 `20261215T163237Z-vps-intake-llng-9075f0eb7c`（`d074e0e1…`）仍用 256 KiB 等大重投，5,242,880 字节已用 4,989,926 字节，余量 252,954 字节，告警未清，本次失败保留。
- T-130 新容量用例 `20261215T165601Z-vps-intake-llng-9075f0eb7c`（`9075f0eb` 未加工作树补丁，VPS 基线 `20261215T162102Z-baseline-llng-9075f0eb7c` 证据 `3df91d2e…`，脚本 `6567189a…`，证据 `5d177f01…`）通过：3 封约 300 KiB 邮件被接收保留，第 4 封在 DATA 得 451 且状态告警 `capacity-or-admission-limit`；Mail 恢复后经约 5—8 KB/s 的 nans→mm2 链路补取 3 封并确认，约 192 KiB 重投得 250 并只入箱一次，已用 5,014,483 字节、余量 228,397 字节（需 196,816），告警清除。R-075 容量部分在该提交上通过；Mail 侧 `source-storage-pressure` 未在本用例断言。
- T-130 修复版 `20261215T172023Z-vps-intake-llng-9075f0eb-w`（`9075f0eb-wb49f017ee3b2`，VPS 域基线 `20261215T165459Z-baseline-llng-9075f0eb-w` 证据 `59835990…`、磁盘 `92c6de76…`，脚本 `6567189a…`，证据 `c3bbc283…`）18 项通过。实装的中转摘要为 `081052ea…`。R-075 在 5 MiB 下已用 5,123,724 字节，第四封在 DATA 得 451 且告警。恢复后重投成功，4 个不同摘要逐一核对，均为 stored、完成且已确认，仅入箱一次。余量 228,395 字节超过下一封所需 196,816 字节，告警解除。结合受限 SSH 安装、收件人授权、离线恢复和抑重判 R-075 通过。R-041、R-057、R-059、R-060 的 VPS 分箱、撤址拒收、回执重放与冲突、离线保留与补取通过。虚拟机正常关机，删除本轮临时中转容器和上传文件，恢复原有专用测试容器并检查 SSH 和中转均 active。保留共用的域名、证书和测试环境。
- 默认域名 `9075f0eb-wb49f017ee3b2` 安装 `20261215T170511Z-baseline-llng-9075f0eb-w`（证据 `1437c00a…`、磁盘 `393d5fcd…`）通过。T-123 `20261215T171557Z-transfer-llng-9075f0eb-w`（`6797502a…`）15 项通过，覆盖冷启动、LLNG 登录与 Roundcube 交接、地址管理和 R-068 的冲突准备、各方确认、归属移交、幂等及原箱内容隔离。虚拟机正常关闭。
- T-129 加强版 `20261215T172039Z-cloud-intake-llng-9075f0eb-w`（`9075f0eb-wb49f017ee3b2`，脚本 `40f5cf00…`，证据 `c1e03577…`）23 项通过。R-040 重启时已有的规则保留，暂停期间新加的另一个别名完成本地投影且没有发布操作。主地址重新验证后，待发布别名仅有一次已确认的 create，两条规则各自唯一，指向原 Worker，一分钟后不变。R-041、R-057、R-059、R-060 同首轮覆盖项通过。虚拟机正常关机，清理后 Worker、桶和匹配规则均无残留。两轮补足重启恢复证据，仍缺 R-040 真实超时和限流回读、R-041 目标不明的隔离与报告、R-057/R-059 通知部分。
- R-023 定向回归 `20261215T174126Z-mail-revocation-llng-9075f0eb-w`（`d41c9082…`）通过。真实 AD 禁用后 2.549 秒内 Go 和 Roundcube 旧会话、现有 IMAP 访问、SMTP 新提交和刷新请求均被拒，数据库记录撤权时访问凭据仍有效，另一用户访问正常，相关服务未重启。本次仅复测禁用路径，删除和退组沿用历史证据。
- R-029、R-031、R-035、R-037 定向回归 `20261215T174354Z-mail-recovery-llng-9075f0eb-w`（`f44db03b…`）通过。正式停机快照备份 `20261215T174850Z-a95240ff`，校验后恢复到新建空工作区，离线逐项核对元数据、data 的 3,158 个条目（181,758,707 字节）和 userdata。新部署启动后用 LLNG 登录，邮件、草稿与附件摘要、发件身份、联系人、时区和邮箱归属一致，跨箱访问被拒。旧 Go 和 Roundcube 会话、未兑换交接码、原刷新凭据均被拒，核对到会话撤销记录且刷新凭据尚余 477 秒。短期访问凭据恢复时已自然到期，本轮未单独证明其提前失效。未重跑 R-030 队列恢复、R-035 停机故障或全部旧凭据组合。

**证据与结论**

- nans `~/anas-mail-acceptance-evidence/mail-retest-20261216-llng-b49f017e.tar.gz`（`65599b71…`）保存主机快照、并行运行的内存记录、逐轮校验结果、最终 T-129/T-130 脚本和本轮隔离虚拟机使用的临时 LLNG 撤权与恢复脚本。逐轮原始包在同一目录，10 份摘要均已核对。9 次通过，另一次为上述内存不足的安装失败。一次性磁盘及 SSH 客户端私钥均已移除，保留可复用的安装基线与制品。
- 本轮工作树制品的两次全新安装、T-123、T-129、T-130、禁用撤权和冷恢复均通过。R-075 已补齐。当前仍有 7 项部分通过、6 项外部受阻，不能发布或归档。先补 R-039 的原因区分、R-041 隔离和 R-040 超时与限流证据，通知、外发和 NAS 公网直收依赖见发布前清单。

### MAIL-INBOUND-20261216（入站原因、目标隔离与规则恢复）

沿用 MAIL-RETEST-20261216 的 nans 隔离环境及证据目录。以下运行 ID 使用 UTC，摘要为 SHA256 前缀。

**制品与安装**

- 正式验收制品 `9075f0eb-wdeaafa6f1149` 来自 `9075f0eb7c13147e2af97c55c4c27a5fde9fc091` 加本轮 Mail 生产代码和管理页工作树差异，包含上一轮修复。源码包 `f200f765…`，差异 `deaafa6f1149…`，制品清单 `a312ed45…`，Mail 包 `76ca91b7…`，Mail 和 DMS 镜像归档 `9fd4fce2…`、`d9e61af3…`，ARM64 中继 `63188a1f…`。核对 16 个生产文件与构建目录一致，沿用且校验另 11 个镜像。故障注入仅用于另一个测试构建。
- 两次全新安装均通过并正常关机。Worker 域基线 `20261216T023229Z-baseline-llng-9075f0eb-w`（证据 `4f388053…`，磁盘 `0cff522b…`），VPS 域基线 `20261216T023302Z-baseline-llng-9075f0eb-w`（证据 `6acc2adf…`，磁盘 `79a4d1b3…`）。组测试从各自的基线启动，并重新复制对应的访客脚本。

**本地和 nans 专项验证**

- 本地 Mail 全包 Go 测试按顶层计 741 项通过，172 项有环境前提而跳过，`go vet` 通过。T-005、T-073 的 Chrome 浏览器测试首轮 79/80，旧用例将保存请求的 50 毫秒超时也用于重载，收窄为只注入一次后 80/80 通过。覆盖连接失败、限流、容量压力、MX 和地址变化、规则冲突、未知错误及纠正同域转发。T-080 的测试专用来源过滤器及轮询定向竞态检查通过。
- nans 的 PostgreSQL 18.7 临时库与受控 HTTPS 服务验证 21 项全部通过、零跳过。T-005、T-008、T-009、T-012 覆盖 R-039 的新旧证明冲突和 DNS 观测、R-040 的丢响应回读、R-041 的目标缺失、绑定边界、跨十页扫描和重启。DNS 变更采用受控查询结果，未改公网记录。随后在 T-012 增补首次创建返回 429、重试先回读、写入后响应丢失、重启仅确认原操作和唯一规则的连续故障，单项复测通过。该专项仅将对应测试操作的下次重试时间调到当前。两次临时库和容器均已清理，日志摘要 `e9209db8…`、`19dd1a2c…`。

**T-130 自管 VPS（R-039、R-041、R-057、R-059、R-060、R-075）**

- 首轮 `20261216T024503Z-vps-intake-llng-9075f0eb-w` 失败（证据 `c4d00925…`，VPS 脚本 `193bd224…`，共享脚本 `84fa204d…`）。目标失效已记入轮询错误，后续邮件已正常入箱，但登录后读取 `/api/ingress` 收到 404，管理页断言未完成。后台取信早于浏览器入口可用，测试补上重启后的 `/healthz` 检查和轮询历史诊断，不重试或跳过业务断言。
- 相同制品、全新虚拟机和中继容器复测 `20261216T030600Z-vps-intake-llng-9075f0eb-w` 通过 22 项（证据 `f77f785f…`，VPS 脚本 `a0982482…`，共享脚本 `60ea40c4…`）。重启后健康请求依次为 404、404、404、404、200，随后真实管理员登录和故障历史检查通过。两轮均正常关机。每轮保留原测试容器，退出时验证实装中继摘要 `63188a1f…`，清除本轮容器和暂存文件，恢复原容器的 SSH 与中继服务。
- R-039 同域转发在安装前返回 `forwarding-loop`。安装后缺少的验证逐项可见，公网 MX 到 VPS、Mail、DMS 的实际验证成功后入站就绪。断开 Mail 到 VPS 的 HTTPS 连接时 `source-unreachable` 且入站未就绪，解除后恢复。R-075 容量耗尽时三封留存、第四封在 DATA 收到 451，Mail 核验返回 `source-storage-pressure` 并阻止就绪。重发后四封各完成一次，剩余 226,994 字节大于所需 196,816 字节，压力告警消失。旧证明失效时暂存检查回到待验证。
- R-041 伪造头、密送、撤址拒收通过。停 Mail 后先发附加箱邮件（To 写主地址），再发主地址邮件。仅在一次性 VM 中临时缩短附加地址绑定的有效序号区间。第一封不入队、不进 Maildir、不确认，原文仍可回读，轮询检查点保留。第二封正常完成。管理员看到 `source-binding-unconfirmed`，恢复绑定后同一历史记录 2 标记恢复，原文摘要 `f56f2402…` 不变。重启后两轮成功轮询仍只有原附加箱一份。R-057 回执重放 200、冲突 409。R-059 的补取、确认、去重与 R-060 离线留存通过，未覆盖通知。

**T-129 Worker/R2（R-039、R-040、R-041、R-057、R-059、R-060）**

- 首轮 `20261216T024354Z-cloud-intake-llng-9075f0eb-w` 失败（证据 `c2c3728e…`，脚本 `84fa204d…`）。保留测试遗留规则并重加别名时已验证 `cloudflare-rule-conflict`，Mail 没有改写或接管该规则。删除冲突规则后新受管规则可见，测试误期望旧证明能直接恢复入站就绪。实际核验要求 `current-activation-proof-required`。核对 `verificationTarget` 和 `readSetupInboundReadiness`，增删别名后邮箱版本变化会使旧证明失效。测试改为先核对版本和旧证明不可用，再实际重验主地址，仍要求入站就绪。初次虚拟机正常关闭，清理读回 Worker、桶和规则均无残留。
- 同一制品复测 `20261216T031114Z-cloud-intake-llng-9075f0eb-w` 通过 30 项（证据 `3859b659…`，脚本 `142517c8…`）。R-039 验证冲突期间入站未就绪，删除遗留规则后已换用新受管规则，实际邮箱版本不同于原验证版本。重新完成公网主地址验证后入站就绪，别名可正常收件。R-040 确认地址增删重加、发布暂停中新别名未提前发布，重启后重验，已有规则及待建规则各一条，未纳管规则不变。
- R-041 信封分箱、密送、伪造头及撤址后遗留规则拒收通过。与 T-130 相同的绑定故障下，原文 `07840c0d…` 保留且未确认，正常收件未受阻。重启时入口先返回两次 404 再返回 200，随后管理员读到错误及同一历史记录 1 的恢复。原件仅按信封目标进入附加箱一次，重启后两次成功轮询未重复。R-057 回执重放 200、冲突 409，R-059 补取和去重通过，R-060 离线保留且云端规则未变。虚拟机正常关机，Worker 和桶均不存在，残留规则 0。

**R-040 超时和限流专项**

按 M5 以受控故障验证错误分支，另以正式制品 T-129 检查正常云端链路。专项 `9075f0eb-waad20cedce45` 仅修改测试副本的 Cloudflare 规则请求传输，限定本次测试 Worker 的两个随机别名。正式制品无故障开关。源码 `cf083ee1…`，制品清单 `4e33cbb0…`，Mail 包 `3912f892…`，镜像 `6f50984f…`，注入代码 `d918a6d9…`，访客入口 `6d28c8ce…`，故障断言 `7ce60e3d…`。安装基线 `20261216T030035Z-baseline-llng-9075f0eb-w`（证据 `788d7cc6…`，磁盘 `531d08ec…`）通过。此组仅使用 T-129 的安装、主地址验证和新增地址步骤，再执行专项断言，不计作另一次完整 T-129。

- 首轮 `20261216T034335Z-cloud-intake-llng-9075f0eb-w` 失败（证据 `a90b40a8…`）。故障注入前，Worker 安装 prepare 收到 409 `install-conflict`。Core 仅记录 `cloud resource conflict`，无法确定具体冲突环节。清理核对无残留，重新从基线使用新测试资源。后续为验收脚本补充只记录本次安装阶段名称的错误诊断，核对真实安装日志的 13 个阶段及模拟冲突时的脱敏和异常传递。该诊断单独验证，未在整组中重新触发 409。
- 复测 `20261216T035026Z-cloud-intake-llng-9075f0eb-w` 通过 14 项（证据 `88c54abf…`）。超时场景仅送出一次真实创建请求。Cloudflare 已接受规则 `c30a9f55…`，测试传输层扣留响应至客户端 30 秒超时。操作 `f5e8f4db…` 记录 `cloudflare-outcome-unknown`，列表回读确认原规则，另一条未发出的操作取消。
- 限流场景由传输层返回一次 429，该次未发往 Cloudflare，未耗尽供应商配额。操作 `6d984b60…` 记录 `cloudflare-rate-limited`。回读后只向供应商发出一次创建请求，两条操作记录最终确认同一规则 `d7c3f505…`。每个地址各一条启用规则，指向原 Worker。两封公网邮件各自存入正确邮箱，均已确认完成，未纳管规则未变。

**结论与证据**

R-039 按契约和真实入站链路通过。MX 与目标 IP 变化使用受控 DNS 观测，回环检查覆盖转发域等于收件域。R-040 按正式 T-129、T-012 与受控故障专项通过，未观察到供应商主动限流。R-041 两种来源均通过。此前旧版重启的间歇失败缺失原始日志，无法据本轮重跑倒推其原因。相同测试基线重试未复现本轮安装冲突。

nans 的 `~/anas-mail-acceptance-evidence/` 保留九次运行的原始归档，包括三次首轮失败。逐一验证归档摘要、虚拟机正常关机、临时磁盘及密钥移除。四次 Worker 运行均回读确认 Worker、存储桶及匹配规则无残留。临时 PostgreSQL 和 VPS 容器、故障专项磁盘和可执行制品已清理，保留正常测试基线。补充归档 `mail-inbound-20261216-deaafa6f1149.tar.gz`（SHA256 `fff9bfda21da9596aac6bc0edff6a715000ef2777749dbc743fc830103ac48c2`）包含运行摘要、主机快照、脚本、制品清单与差异及专项日志。

本轮后跨版本 63 项通过、4 项部分通过、6 项外部受阻。尚未达到整体发布和归档条件。下一步优先准备公网可达的 Mail 测试入口，验证 R-056、R-057、R-059 通知送达、超时重试及迟到通知。外发资格、直接收件和同一发布候选的复验见发布前清单。

### MAIL-NOTIFY-20261216（两种来源的签名通知、重试与交付确认）

沿用 nans 的 LLNG 隔离环境。运行 ID 使用 UTC，摘要为 SHA256 前缀，虚拟机原始归档位于 `~/anas-mail-acceptance-evidence/<运行 ID>.tar.gz`。

**故障与回归**

- 两种来源在收到 HTTP 200/202 后，回执正文超时或连接中断曾被记为永久配置错误。现保留已知状态码，分别记录 `timeout` 或 `unreachable`，按原计划重试。完整的无效回执仍停止重试。Worker 第三次发送已登记但未写回结果时，下一次扫描曾抛出 `notification-state-invalid` 并阻断后续邮件。现在按版本条件写入 `unknown`，继续扫描，不发第四次请求。该次仍在途的回执可以写回，既有交付记录不回退。
- Worker 测试 51/51 通过。VPS 定向竞态测试通过。Go 中继、安装器、来源、来源证明、Mail 服务和 Store 按顶层计 573 项通过，162 项因环境条件跳过，`go vet` 通过。nans 上另用两个临时 PostgreSQL 18.7 实例跑通知相关的 5 个跳过项，全部通过。Schema 41→42 迁移与就绪检查日志 `7c20c3d8…`，持久去重、错误历史、拒绝歧义签名及真实调度日志 `8207f31f…`。受控 HTTPS 端点下空闲周期 60.013 秒、通知唤醒 0.004 秒。两个数据库容器均已移除。

**制品与范围**

- `9075f0eb-w392a6edb27e8` 取自 `9075f0eb7c13147e2af97c55c4c27a5fde9fc091` 加 19 个 Mail 生产文件的工作树差异，包含上一轮入站修复。源码包 `af67095f…`，差异 `392a6edb27e8…`，清单 `73a1bef2…`，普通 Mail 包 `d2295ad7…`，Mail、DMS 镜像归档 `d263f872…`、`c0930a1d…`，专用 arm64 中继 `c0152029…`。
- 测试入口使用临时 Quick Tunnel，Linux amd64 客户端 `55a73f40…`。仅将通过来源签名检查的 `POST /api/ingress/notify` 原样交给正式 Mail 入口复核。管理员请求限定在虚拟机内，未对外开放登录和管理界面。两个临时探测 Worker 已删除并回读 404。同账户 Worker 互调返回 1042，直接访问隧道成功。固定长度小响应被缓冲，故超时用例分块发送回执前缀。两次预检分别在 2.50、1.36 秒收到 202 响应头。
- 测试专用副本只调整 Mail Hook 输出的主机名和 HTTPS 地址，使用虚拟机私有证书颁发机构为原证书增加本轮隧道的确切域名。运行时仍验证 TLS、签名目标和正式的激活证明。生产 Hook 不带该设置。本专项不验证标准安装自动提供公网入口，也不作为开放公网登录、修改公网 DNS 或直接入站 25 端口的证据。

**失败与处理**

- 首版专项清单 `2f2c8999…`，Hook 差异 `2bd2915a…`，Mail 包 `cb39b6f2…`。安装 `20261216T045941Z-baseline-llng-9075f0eb-w`、`20261216T045943Z-baseline-llng-9075f0eb-w` 均通过，证据 `dce2fc2b…`、`241c0476…`。
- T-131 `20261216T051125Z-cloud-notify-llng-9075f0eb-w`（`63cf2554…`）因基线诊断留下 root 所有的 Python 缓存，无法替换访客脚本。改为在一次性磁盘中移开旧目录。第二轮 `20261216T051221Z-cloud-notify-llng-9075f0eb-w`（`ee396b04…`）创建隧道收到 429，未发邮件。创建阶段改为最多两次延迟重试，不计入 R-059。虚拟机解析新域名失败时改用公共 DNS over HTTPS 查询并验证目标 TLS。
- T-132 `20261216T051130Z-vps-notify-llng-9075f0eb-w`（`f8137576…`）及 T-131 `20261216T051551Z-cloud-notify-llng-9075f0eb-w`（`ac3f731a…`）均完成了来源安装。首版夹具只改了公网地址，内部协议主机名仍是原地址。Mail 启动拒绝该配置，日志为 `mail protocol binding invalid`。确认错误后中断等待，保留失败证据并核对清理。第二版同步设置两处主机名，保留产品校验。制品 `9075f0eb-w392a6edb27e8-notify288135cb`，清单 `34592640…`，Hook 差异 `288135cb…`，Mail 包 `104959fe…`。

**第二版安装与首次真实验证**

- VPS 域安装 `20261216T052051Z-baseline-llng-9075f0eb-w`（证据 `99c696a2…`，磁盘 `167e2770…`）及 Worker 域安装 `20261216T052317Z-baseline-llng-9075f0eb-w`（证据 `a19c10c3…`，磁盘 `8ec885cb…`）均通过。两组使用受管安装、真实 SMTP、公网 MX、真实来源存储和虚拟机内的 Mail、PostgreSQL、DMS。仅测试入口控制通知响应和时机。沿用 T-129/T-130 的虚拟机 DNSBL 设置，未验垃圾邮件评分。
- 首次应用来源时，Samba 尝试将不属于本区域的临时域名登记到本地区域，启动停在 DNS 同步。两台一次性虚拟机均手动用原 Mail 私域名重新执行标准 DNS 同步，保留其他记录和验证。T-132 `20261216T053154Z-vps-notify-llng-9075f0eb-w`（`b0717c17…`）、T-131 `20261216T053414Z-cloud-notify-llng-9075f0eb-w`（`3929c0b7…`）各通过 24 项检查。访客脚本 `27cc7c5c…`，共同断言 `725b2356…`。这两轮包含手动环境处理。
- 两种来源的校验信均在管理页独立确认通知已就绪。相对于前次空闲轮询完成时间，VPS 和 Worker 的签名通知分别在 9.52 和 12.73 秒触发下一次取信。返回 503 后分别在 60.95 和 60.55 秒由轮询建立收件任务。先送达、后重放时，错误签名得到 401，原签名得到 202。原交付记录含确认时间均未变化。
- 停止 Mail 后，真实来源第一次收到 202 响应头后读取正文超时，第二次收到 429，第三次收到 503 并耗尽。两次重试计划相隔 240 秒。VPS 在首次请求后 60.653、300.535 秒到达，Worker 在 115.238、354.094 秒到达。Worker 由每分钟执行的定时任务扫描到期项目，计划时间不代表网络请求的准确时刻。再观察 75 秒没有第四次发送，原文和目标仍可回读。恢复后原文摘要分别为 `ebca87f4…`、`a8b44508…`，DMS 均持久保存，通知状态仍为耗尽，每封只入目标箱一次。

**无人干预复跑与结论**

在相同的第二版安装基线上重新创建两个一次性虚拟机。测试脚本在 Samba 同步时将本区域的 Mail 记录恢复为原私域名，隧道名只用于本次通知及内部 HTTPS 校验。两轮均自动完成安装来源、核验、停启、补取和清理。运行器 `groups.py` 为 `28db5d25…`，访客入口 `notification.py` 为 `243629d1…`，共同断言仍为 `725b2356…`。本次从工作树差异制作包，另用 `prepare.py`（`ecf9d9cd…`）的 `--notification` 补丁函数核对了 Hook 文件和补丁逐字节一致，未另跑该命令的整套构建与上传。

| 来源 | 用例与运行 ID | 归档 | 业务检查 | 提前取信 / 故障后轮询 | 三次请求相对首次到达的秒数 | 恢复后原文 |
| --- | --- | --- | --- | --- | --- | --- |
| 自管 VPS | T-132 `20261216T055429Z-vps-notify-llng-9075f0eb-w` | `83eedfbc…` | 24/24 | 10.75 秒 / 60.48 秒 | 0、61.458、300.632 | `e2dc9d6c…` |
| Worker/R2 | T-131 `20261216T055713Z-cloud-notify-llng-9075f0eb-w` | `d55f47a9…` | 24/24 | 13.32 秒 / 60.70 秒 | 0、81.461、322.444 | `890975b5…` |

- **R-056 通过**。表中提前取信和轮询均从上一次空闲轮询完成时算起。两种来源的有效签名通知均在下一次定时轮询前触发取信和任务创建，返回来源 202 前已持久登记。管理员核验只在收到真实校验信通知后显示就绪。
- **R-057 通过**。两种来源均保留原件，最终交付状态与 NAS 持久接收记录、回执及摘要一致。轮询交付后重放篡改签名的通知返回 401，原签名返回 202。结合 T-129、T-130 验证最终回执幂等，迟到通知未改变已确认记录或造成重复投递。
- **R-059 通过**。停用虚拟机中的 Mail 服务，在公网测试入口依次注入 202 正文超时、429 和 503。两种来源均记录三次尝试，耗尽后再观察 75 秒没有第四次请求。恢复后由轮询补取并确认，保留通知失败记录。同组的三封业务邮件在目标箱均各一份。

**证据、清理与剩余项**

- nans 上核对 12 份安装、失败和成功归档的完整 SHA256，确认虚拟机均正常关机且临时磁盘与私钥已回收。三个创建过云资源的 Worker 运行均回读确认临时 Worker、存储桶及规则无残留。VPS 原专用容器 `f85673ec…` 已恢复，SSH 及中继服务活动。两套专项制品副本、四块专项基线磁盘和两个临时测试工具已移除，保留普通制品。未修改公网 DNS 或操作生产服务器。
- 运行清单、测试脚本、失败和还原记录、安装清单、主机前后快照、PG 日志和源码差异在 nans 私有归档 `~/anas-mail-acceptance-evidence/mail-notify-20261216-392a6edb27e8.tar.gz`，SHA256 `b42f5ee3f9eb3eb692e03ececb2e21c249f3c0effebb9e240306d2a7e2466281`。主机快照仅作诊断。
- 当前跨版本累计 66/73 通过。R-050 仍需独立外网节点及受管探测。补齐 R-073 的 NAS 公网直收环境后验证 R-065 的直接收件启用，取得 Resend 和 eusend 测试域发信条件后验证 R-043、R-044、R-049 及 R-070 的最终投递。随后按确定的发布候选复核制品和受影响的回归项。M5 保持实施中。

### MAIL-VPS-OBSERVATION-20261216（自管中继公网握手）

**R-050 仍受外部条件阻塞**。nans 是验收端。本轮使用同一测试域和原专用中继，仅执行 DNS 与 SMTP 握手。未在独立外网节点运行，未修改公网记录、防火墙或服务，未发邮件。T-133 的正向实机断言没有完成，累计仍为 66/73，M5 保持实施中。

**实现与失败回归**

- 原 SMTP 检查在对端只写半行后断开或超时时可能确认问候，截断的 EHLO 也可能被当作没有提供 STARTTLS。修复前 T-037 的 7 个新增反例失败。现要求每行以 CRLF 结束，多行状态码一致，检查完整终止行和已缓冲的多余答复，沿用 8192 字节总上限。追加的 EHLO 后多余响应、汇总与明细矛盾及过早开始三个反例先失败后通过。
- 新增单次 `anas-mail mail-observe-vps DOMAIN MX_HOST`，复用固定公共加密 DNS、受管中继主机匹配和逐地址检查。每个地址 3 秒，检查只执行问候、EHLO 和可选 STARTTLS。记录来源、MX、每个地址及其结果，保留最早 DNS 到期时间，上限 5 分钟。接收端 `--check OBSERVER DOMAIN MX_HOST` 校验同版原始输出。报告无签名，管理员须从已认证的连接独立确认节点身份及网络位置。命令不持有远端登录凭据，不自动调度节点或改变管理页就绪状态。
- 代码基于 `9075f0eb7c13147e2af97c55c4c27a5fde9fc091` 加 23 个 Mail 生产文件的工作树差异，含前轮修复。差异 SHA256 `f8e88ab9f69e…`，本轮测试差异 `066d92c7…`。按服务 Dockerfile 的 Go 参数交叉编译 Linux amd64，最终 Mail 程序 `a8da3060…`、测试程序 `531d013c…`。本轮直接执行命令，未部署整套服务镜像。
- 本地定向竞态测试通过。服务、入站和来源证明包按顶层计 310 项通过，28 项因环境或实机输入缺失跳过，含独立观察正例。`go vet`、模块文档生成检查、用例目录生成、检查和差异审阅通过。nans 定向 16 项通过（`final-test.log`，`5a0cd44a…`）。

**实机结果（UTC）**

- 测试域 `vps.nan.hlong.wang` 的 MX 为 `10 mx.vps.nan.hlong.wang`，只发布 A `140.238.244.119`。本轮真实环境没有 AAAA，双栈部分失败只在受控用例中验证。
- 06:29:57 初版程序 `591ad61f…` 完成问候和 TLS（`7de6a0f6…`）。最终版省略缺失的时间字段，增加 T-133 实机断言。06:34:18 收到问候后超时，TLS 未确认，汇总为 `unknown`（`500f5267…`）。保留首次失败。06:34:54 单独诊断自连接开始后 0.391 秒收到问候、0.972 秒完成 EHLO、1.166 秒获准 STARTTLS、1.373 秒验证 TLS 1.3（`e7f711f3…`），无法由此确定上次超时的具体阶段或根因。06:35:11 同一最终制品、同一时限重试通过（`9f895240…`）。
- 空输入为 `observer-unavailable`，本节点报告为 `observer-not-independent`，结果均为未知。将本机报告作为反例送入 `TestRelayObservationNansLive`，断言按预期拒绝（`40afc49a…`）。这不计作独立外网通过。
- nans 私有证据 `~/anas-mail-acceptance-evidence/mail-r050-20261216-f8e88ab9f69e.tar.gz`，SHA256 `1d550dde33654557dbbb9067e26d1989948e44bcff3981ce45193baff4742495`。含测试前后宿主诊断快照、逐次结果、失败与重试记录、差异和完整摘要。已校验归档并清除两个临时程序。

**下一步** 在获准的独立外网节点运行同版单次命令，核验公开 MX 和逐地址结果。在报告到期前将原始输出和独立取得的节点名交给 nans，运行 T-133 正例。历史 finance 到旧目标的结果不沿用。R-073 的 NAS 入站 25 端口限制另行处理。

### MAIL-VPS-FINANCE-20261216（独立外网实测）

**R-050 实测失败，T-133 正例 0/6**。用户授权 finance 后，通过核对主机密钥的 SSH 独立取得观察节点名 `fengoffice`。两端路由使用不同网关。07:16 UTC 在专用中继容器只读记录端口 25 的连接状态，分别在 finance、nans 的对照时间窗看到不同的来源地址摘要，证据 `smtp-states.log`（SHA256 前缀 `30aa8f14…`）。两端从未以中继本机充当观察节点。

**源码和验证**

- 前三次沿用上一轮 Mail 程序 `a8da3060…` 和测试程序 `531d013c…`。报告中的 `timeout` 无法区分 TCP 未建立和建连后未收到问候。补充 `tcp`、`phase` 分别记录 TCP 状态和实际到达的协议阶段，接收端拒绝与 SMTP、TLS 结果矛盾的记录。保留每个地址 3 秒的原时限、固定 TCP 25 和单次执行方式。
- 后三次使用 `9075f0eb7c13147e2af97c55c4c27a5fde9fc091` 加 23 个 Mail 生产文件的工作树差异（`9dc4fe33fa10…`），T-037、T-133 测试差异 `3a2d5df7…`。两端 Linux amd64 Mail 程序 `d11ba296…`，nans 测试程序 `2a3aac6d…`。未重新部署服务镜像。finance 沿用 `CHINESE_SPEEDUP=true` 的公共加密 DNS，未更改系统设置。
- 本地 Mail 服务包 200 项通过、22 项因环境条件或实机输入缺失跳过。定向竞态、`go vet`、用例目录检查与审阅及双语模块文档检查通过。nans 定向测试 16 项通过（`f8f83c88…`）。独立实机正例单独运行，没有把跳过计为通过。

**实机结果**（时间为 UTC，摘要为 SHA256 前缀）

6 次均解析到 `vps.nan.hlong.wang` 的唯一 MX，优先级 10，主机 `mx.vps.nan.hlong.wang`，仅发布 A `140.238.244.119`。真实 IPv6 路径未测。逐次比对 finance 原件和 nans 输入，字节一致。每次在 nans 显式运行 `TestRelayObservationNansLive`，均返回 FAIL。

| 报告 | 时间 | 原件 | 观察 | nans 判定 |
| --- | --- | --- | --- | --- |
| 01 | 07:14:39 | `85053776…` | 未确认问候，超时 | 未完成 |
| 02 | 07:17:28 | `070a0ef2…` | 已收到问候，后续超时 | 未完成 |
| 03 | 07:18:09 | `fbca7718…` | 未确认问候，超时 | 未完成 |
| 04 | 07:21:53 | `06eff27b…` | TCP 已建立，等待问候超时 | 未完成。07:22:26 到期后再次核验得到过期 |
| 05 | 07:23:08 | `a0aee956…` | TCP 已建立，收到问候后等待 EHLO 回复超时 | 解析时 A 记录只剩 1 秒有效期，握手结束时已过期 |
| 06 | 07:23:46 | `5097b820…` | A 记录剩余 262 秒，TCP 已建立，等待问候超时 | 未完成 |

- 单独诊断中，finance 曾在 0.006 秒建连，等候 12 秒仍无完整问候。另一次 0.610 秒收到问候，随后 EHLO 超时。第 03 次正式检查对应的中继连接呈已建立状态，发送队列持续有 47 字节未确认（`finance-03-smtp-states.log`，`5f734585…`）。时长放宽的诊断没有计入验收。
- nans 与 finance 的同期对照在 2.879 秒完成 TLS 1.3。新版 nans 本机命令先在 TLS 阶段超时（`50f98d3b…`），同参数重试通过（`7cbfa3b5…`）。该结果显示路径存在波动，不能据此判定故障具体发生在哪一段，也不能证明运营商封锁。没有向其他地址发信或改变 DNS、防火墙及路由。
- nans 私有归档 `~/anas-mail-acceptance-evidence/mail-r050-finance-20261216-9dc4fe33fa10.tar.gz`，SHA256 `f59cce7752b57745088d98de9ccf96a8cea0fbd2f64cced7c18ef478a160381a`。含两个节点的前后快照、逐次报告、回验结果、连接计时与脱敏记录、源码和测试差异及摘要。已校验归档并清除 finance 临时目录及 nans 临时程序。

**下一步** 联合核对 finance 出口和测试中继之间的回程传输情况。路径恢复后从 finance 按原时限重跑 T-133。当前累计 66/73，M5 保持实施中。

### MAIL-VPS-PATH-20261216（独立外网检查的时限与实机复核）

**MAILMOD-R-050 通过。** T-133 使用 finance 独立取得的原件在 nans 完成两次正例，均验证了 TLS 证书。旧版上轮 0/6，本轮按原时限重测 0/3。修复版 2/7，最后两个样本连续通过。通过的是单次检测、逐地址核验与未知状态处理，网络仍有波动。M5 仍在实施，跨版本累计 67/73。

**原因与修复**

- 对同一专用中继按时间对照连接计数。finance 的 Mail 连接和 Xray 出口连接状态不同步。path02 在中继侧看到 47 字节问候重传三次。path04 在中继收到 EHLO 后，126 字节约 9 秒未获确认，随后 STARTTLS 回复也重传。finance 时钟未同步，每轮用 SSH 往返估算偏移，时间对齐仅用于诊断。两端接口的短时采样不足以确定丢包位置或归因给代理、运营商。
- 临时计时程序使用同一握手实现，finance 到 2.768 秒才收到完整问候，3.152 秒收齐 EHLO，4.567 秒通过 TLS。nans 对照为 1.148 秒。计时程序不计入验收。原命令共用 3 秒的单地址时限，会截断仍在推进的握手。用模拟时钟复现了第 3 秒在 EHLO 阶段失败。
- 仅调整独立命令 `mail-observe-vps`。建连仍限 3 秒，单地址自建连开始至握手结束共限 12 秒，8 个地址最多分两批，每批最多 4 个并发。含 DNS 的整轮仍限 30 秒，DNS 更早到期即停止，不自动重试。管理页与 NAS 直收沿用原时限。R-050 和 T-133 的正例断言未更改。原 3 秒完整握手目标未通过，以下成功结果均来自修复版。

**制品与实测**

- 基线 `9075f0eb7c13147e2af97c55c4c27a5fde9fc091` 加 23 个 Mail 生产文件的工作树差异，SHA256 前缀 `b75b4b5cf5f1`，T-037、T-133 测试差异 `08d150628991`。旧版命令和测试程序分别为 `d11ba296…`、`2a3aac6d…`，修复版 Linux amd64 命令 `0ad8fd19f2cd…`、测试程序 `74af05e76a8b…`。只在测试目录运行，未替换服务。
- 沿用已核验主机身份的 SSH 和独立网络出口。finance（`fengoffice`）沿用 `CHINESE_SPEEDUP=true` 的公共加密 DNS。成功报告均核对唯一 MX（优先级 10）`vps.nan.hlong.wang` → `mx.vps.nan.hlong.wang`，仅发布 A `140.238.244.119`，固定 TCP 25。两个正例均为 `connected`、`smtp-greeting`、`phase=tls`、`tls=verified`。实际 IPv6 路径未测，双栈部分失败用受控用例覆盖。
- 十份原件与 nans 输入逐字节比对，逐次显式运行 `TestRelayObservationNansLive`，无跳过。最后三次预先固定每隔 45 秒启动一次。下表列出 UTC 完成时间、原件 SHA256 前缀及每次正例的判定。计时包含 DNS 查询。

| 程序及报告 | UTC | SHA256 前缀 | nans 上的 T-133 |
| --- | --- | --- | --- |
| 旧版 path01 | 07:47:15 | `4f977c0bcf88` | 失败，TLS 超时 |
| 旧版 path02 | 07:48:47 | `4a5ecfb2c456` | 失败，EHLO 超时 |
| 旧版 base03 | 07:52:23 | `aa65c694fa81` | 失败，EHLO 超时 |
| 修复版 fixed01 | 07:59:34 | `c8da8f9ac97a` | 失败，MX 有效期仅 1 秒，等待问候时过期 |
| 修复版 fixed02 | 07:59:46 | `639b36d7b1f2` | 失败，公共 DNS 未确认，未连接 |
| 修复版 fixed03 | 08:01:01 | `3bdbda04da21` | 失败，EHLO 超时 |
| 修复版 path04 | 08:01:43 | `75ae4bf0f789` | 失败，STARTTLS 超时 |
| 修复版 sample1 | 08:03:21 | `b87b491c6e9e` | 失败，MX 与 A 有效期仅 1 秒，等待问候时过期 |
| 修复版 sample2 | 08:04:09 | `045841613a99` | 通过，4.182 秒，08:04:46 到期 |
| 修复版 sample3 | 08:05:00 | `b002bd42de07` | 通过，7.667 秒，08:09:52 到期 |

- nans 本机对照完成 TLS，提交本机结果和空输入均为未知。08:05:01 重读 sample2 返回 `unknown/observation-stale`。本地 Mail 服务包 201 项通过，22 项因环境或实机输入缺失跳过。定向竞态与 nans 定向回归各 17 项通过，含慢 EHLO、无响应、上级时限先到和原短时限对照。服务包 `go vet`、双语模块文档、用例目录生成和检查通过，已审阅用例差异。
- nans 私有归档 `~/anas-mail-acceptance-evidence/mail-r050-path-20261216-b75b4b5cf5f1.tar.gz`，SHA256 `faefde325add255e30429ada9f3761d106ede911b44336faf72edaacdcb67761`。含两端前后快照、脱敏连接计数、原件与回验结果、测试日志、源码差异和校验值。归档校验后清除 finance 本轮目录和 nans 三个临时程序。未修改 DNS、代理、路由和防火墙，未发送邮件。

**下一步** 取得测试域的 Resend、eusend 发信条件后实测 R-043、R-044、R-049、R-070。NAS 直收公网 25 环境就绪后验证 R-073、R-065。发布前仍需在同一候选版本回归受影响项。

### MAIL-OUTBOUND-PREFLIGHT-20261216（Resend、eusend 外发预检）

**R-043、R-044、R-049 外部受阻，R-070 仍部分通过。** 08:14–08:17 UTC 在 nans 与 finance 检查公开 DNS 和 SMTP 握手。未进行 SMTP 认证、发信、回信或 DNS 写入。没有改变 67/73 的累计判定。

- nans 公共加密 DNS 返回 `nan.hlong.wang` 的三个 Cloudflare MX 和 Cloudflare SPF。查询 `resend._domainkey`、`eusend._domainkey` 及 `send` 子域得到 NXDOMAIN。旧隔离域 `mail-poc.hlong.wang` 可见两家的 DKIM 公钥。仅据这些查询无法认定供应商账户已获得当前域的发信资格。
- 沿用 MAIL-VPS-PATH-20261216 的源码及 Linux 测试程序 `74af05e76a8b…`。finance 显式执行 `TestOutboundSMTPProbeFinanceLive`，Resend 587 的两个 IPv4 地址均收到问候并通过 STARTTLS 验证，eusend 465 超时，结果为未知。此用例验证接口返回结构，进程成功不代表全部地址成功。
- nans 宿主系统解析到 `198.18.*` 地址，未用这些地址连接。独立对照使用 nans 的公共加密 DNS 返回的公网地址，按原主机名验证证书，Resend 587 和 eusend 465 均完成 TLS 1.3 与 EHLO。finance 访问该公共 DNS 时 TLS 连接中断，改用其系统返回的公网地址作独立对照，两家均完成 TLS 1.3 与 EHLO。该对照未验证验收虚拟机内的 DMS 或实际投递。
- finance 原测试目录 `~/anas-mail-runtime-20261026/` 和本机原登记目录均已不存在。先前的 SMTP 认证成功只适用于历史基线。两家控制台均显示登录页。下一步登录核对测试域及发送权限，使用限定域的发送密钥验证 SMTP 认证。实际发信须明确本轮受控目标与次数，保留单次提交和结果未知时不重发的约束。
- 两台主机的前后快照、诊断程序及日志已存入 nans 私有归档 `~/anas-mail-acceptance-evidence/mail-outbound-precheck-20261216-Z8IjBtcN.tar.gz`，SHA256 `3a0d04e4635ea031eb3022b0ba6f42217c69e538a409513a772fe31fa265336d`。归档不含凭据。finance 临时测试目录已清理。

**登录后复核。** 两家控制台均仅列出已验证发送域 `mail-poc.hlong.wang`，没有 `nan.hlong.wang`。原发送密钥仅显示摘要，保留原配置，未删除密钥或调整域名。两家新建限域发送密钥时均要求独立邮箱验证码。用户授权两家各向同一指定 126 测试邮箱提交一封带合成附件的邮件，提交状态未知时不重发。针对该范围的 nans 隔离脚本 `3878b4e28bff…` 已离线验证单一收件人、附件和正文。另用模拟传输验证成功及提交后超时均能阻止重复提交。此阶段尚未取得新密钥或实际发信。隔离域的 SMTP 结果单独记录，当前域的 Roundcube、DMS 和回复回箱仍待实测。

### MAIL-OUTBOUND-SMTP-20261216（隔离域单封投递）

- Resend 已生成仅限 `mail-poc.hlong.wang` 的发送密钥，旧密钥保留。nans 的首轮临时脚本没有返回连接对象，在 SMTP 认证和发送意图写入前失败。核实无提交后修正，脚本 SHA256 `349b4f044a463a0ca7e2d524f6e59713d67dec3309309ebb71cb82b14c9a04f0`。单一收件人、附件及重复提交保护均经离线检查。
- 13:25:21 UTC，nans 经 `smtp.resend.com:587` 完成 STARTTLS、TLS 1.3 证书验证及 AUTH 235。仅向已授权的 126 邮箱提交一封带文本附件的合成信，MAIL、RCPT、DATA 均为 250。按收件人和主题 `ANAS Mail resend 9e9ece082a4a` 在 Resend 控制台确认 Delivered。收件文件夹、正文与附件尚未由收件端验证。本轮 Resend 授权次数已用完，不重发。
- eusend 拒绝本次验证码，已申请新码，未发信。nans 归档 `~/anas-mail-acceptance-evidence/resend-b1GtxV2t.tar.gz`，SHA256 `aa05f2e7d86c1f825c6ecc0171c2485eb5c0d4c5d62adcf5c241916a26a00a0b`。归档不含密钥。此次为独立 SMTP 投递，未经过 Roundcube 和 DMS，未验证当前域和回复回箱。R-043、R-044、R-049 仍受阻，R-070 仍部分通过。
- 后续 eusend 新验证码通过，控制台提示套餐只允许一把正式密钥。经用户明确授权删除 `anas-mail-isolation-20261026` 后创建 `anas-mail-test-20261216`，仅允许 `mail-poc.hlong.wang` 发信。旧密钥已失效。13:29:32 UTC 从 nans 经 `smtp.eusend.dev:465` 完成 TLS 1.3、AUTH 235 与 MAIL、RCPT、DATA 250。按指定收件人和 `ANAS Mail eusend 9fc7f1fd448e` 核对控制台为 Delivered。两家各提交一封，授权均已用完。下一步核对收件端正文与附件，正式域和模块全链路仍待验收。
- 合并证据位于 nans `~/anas-mail-acceptance-evidence/mail-outbound-b1GtxV2t.tar.gz`，SHA256 `44e67093fe3d54ef55e34dfdbe47fa489f17a07639e0e4668ef4b49902d51f98`，包含前后快照、两份提交意图与结果、控制台核对摘要。归档比对通过，临时测试程序已清理。密钥单独留在本机私有临时目录，未进入归档或仓库。
- **126 收件端已确认两封正文与附件。** 用户提供的 eusend（`9fc7f1fd448e`）与 Resend（`9e9ece082a4a`）正文在合并换行后均与发送模板及对应提交记录一致。用户随后确认两份文本附件内容与各自正文一致。发送端重新计算的附件摘要与日志相符。收件端为人工核对，未取得原始邮件和附件字节，未核验所在文件夹。两家各一封的授权已用完。

### MAILMOD-T-115 组件复验（2026-12-16）

- 基线为 `9075f0eb7c13147e2af97c55c4c27a5fde9fc091` 加工作区改动，R-050 生产源码清单 23 项摘要一致。Go 1.26.10，Linux amd64，关闭 CGO，使用 `go test -c -trimpath`。store、service 首版、service 修正版、dms、smtpconfig 测试程序 SHA256 前缀依次为 `49c92f6d9202`、`74af05e76a8b`、`cd1affb5e7a2`、`8c19d173934b`、`534a6ed2b0b0`，完整摘要见归档。
- nans 首轮 service 的 world-readable 反例失败。运行脚本的 `umask 077` 将创建权限 0644 收紧为 0600。修正测试，在私有目录内创建后显式将该样本改为 0644。保留相同 umask 重跑 service，26 个顶层测试全部通过。生产权限检查未改。
- 逐项比对 T-115 登记的 25 个 Go 顶层测试，全部通过。含单次 SMTP 提交、未知结果不重放、权限撤销、有限 IMAP 查询和完整邮件校验。5 个 PostgreSQL 测试各使用独立无外网容器、全新数据库和随机专用角色，保留原超时，覆盖并发、历史记录、锁等待及 schema 40→41。连同扩展回归，service 26、store 13、独立 PG 5、dms 30、smtpconfig 8，合计 82 个顶层测试通过，零跳过。DMS 部分限于 Go 测试。
- 本机 Playwright 首轮因缺少 Chromium headless shell 未启动，指定本机 Google Chrome 重跑 `npm run test:mail-verification-canary-ui`，9 个顶层和 14 个子测试全部通过。nans 归档 `~/anas-mail-acceptance-evidence/mail-t115-20261216-pxJnRwpj.tar.gz`，SHA256 `6be65d3bbbeb57ad24910451074ab75febea5657cbb41b35ffffa71884941d8b`，含主机前后快照、失败和重试日志、脚本及摘要。归档比对通过，本轮数据库容器与远端临时测试程序已清理。
- R-065、R-070 补充组件通过证据，仍部分通过。R-043、R-044、R-049 的正式域、Roundcube 经 DMS 投递及回复回箱仍待验证。R-073 直收入站仍受公网 25 端口限制。本轮未新增外发或更改 DNS。下一步比对两封实收原件的 Message-ID 与发送记录，确认服务商是否改写当前 IMAP 核验所用的检索字段。正式域接入和新增外发须另行确认。

### eusend 收件源码核对（2026-12-16）

- 126 收件端粘贴的邮件源码中，From、To、主题和编号与提交记录一致。Coremail 在 13:29:45 UTC 收到，距邮件 Date 约 13 秒。Authentication-Results 报告 SPF 通过（eusend.dev），mail-poc.hlong.wang 和 eusend.dev 的 DKIM 均通过。按粘贴内容还原 MIME 边界及 CRLF 后，正文 SHA256 的 Base64 与两条 DKIM 的 bh 一致。未独立验证签名，未见 DMARC 结论。
- 附件 `anas-mail-9fc7f1fd448e.txt` 解码为 70 字节，SHA256 `2c1aa151b04fad132849895e9967e93d91923cf05b8af5bdeebd973fd7412ebf` 与 nans 提交日志一致。发送时 Message-ID 为 `<anas-mail-9fc7f1fd448e@mail-poc.hlong.wang>`，收到时为 `<226ff571-e0cb-2f84-df1a-15fa67466fc4@mail-poc.hlong.wang>`。可确认链路中发生改写，无法仅凭收件源码确定改写节点。
- R-070 的 IMAP 查询依赖原 Message-ID，后续 `SetupReceiverMessageMatches` 也逐项比较该字段。本机临时 Go overlay 在原有合法验证信上仅替换 Message-ID 的本地部分，原件通过，改写件被拒绝（`/tmp/mail-eusend-check-3he3lb1r`，仅本机临时材料）。本次外发是独立多段 MIME 探针，未实测模块的纯文本验证信经该链路是否同样被改写。保留原验证条件，R-070 仍部分通过。下一步核对 Resend 实收源码，评估两条链路的检索和校验兼容性。

### Resend 收件核对与 MAILMOD-R-070 中继改写兼容复验（2026-12-16）

- 126 收件端提供的 Resend 邮件源码与 nans 提交的收发地址、主题、正文及编号一致。Coremail 收到时间为 13:25:23 UTC，距 Date 约 2 秒。收件服务器报告 SPF 与 mail-poc.hlong.wang、amazonses.com 两条 DKIM 均通过，未提供 DMARC 判定。按粘贴文本恢复 MIME 边界与 CRLF 后，正文摘要与两条 DKIM 的 bh 相符，未独立验签。附件 `anas-mail-9e9ece082a4a.txt` 解码 70 字节，SHA256 `7d4e5e1ee520b321570a5cb70f48a505fe5c029967397bfc795f69d1b27bfbcd` 与提交日志完全一致。
- 原 `<anas-mail-9e9ece082a4a@mail-poc.hlong.wang>` 变为 `<010601a27f0767af-ca2d2e29-1ff5-4da1-a034-4efa3c751717-000000@ap-northeast-1.amazonses.com>`。两条隔离域链路均观察到改写。修复仅限出站验证信的独立收件检查。用一次只读 IMAP 查询查找原 Message-ID 或正文中的原随机码，合并结果必须只有一个 UID。允许单个普通中继 ID，拒绝另一 ANAS 验证 ID。其他固定头、完整正文、原生投递关联与权限检查保留。
- 在上述 T-115 工作区基线上修改 service/setup_receiver_imap.go 与 store/setup_receiver.go，SHA256 前缀为 `1707786fa8e6`、`db25c416927d`。nans 运行 Linux amd64 service.test 与 store.test（`5c1a7bf4fe11`、`9d182e594aec`）的 TestSetupReceiver 系列，3 + 5 个顶层全部通过，含子测试共 76 项，零跳过。模拟 IMAP 和合成邮件覆盖两种 ID 格式、错误随机码、缺失或冲突 ID、重复命中等。主机快照、源码摘要与日志归档至 nans `~/anas-mail-acceptance-evidence/mail-relay-hj6ABSPL.tar.gz`，SHA256 `f9e2fbbdab69fa2946cc2a8db4da10f9d7a348c52088b47a84d4194412a5ae67`，比对后清理两个远端测试程序。
- R-070 仍部分通过。未新增外发、修改 DNS 或部署正式服务。下一步在授权的独立 IMAP 邮箱验证正文检索，再经模块实际发送纯文本验证信，检查 Date、字符集和正文是否保留，核对原生投递记录与最终收件结果。新外发需另行授权。

### MAIL-LOOP-20261217（nans 收发闭环验收）

- 本轮限定 nans、`nan.hlong.wang` 和 Resend。用户授权主地址、别名、独立箱、自动验证各向同一受控 126 地址最多一封，结果不明不重发，前三封由收件人回复。保留原收件 MX、旧发件域和密钥，不付费。重复使用旧隔离域的投递结果不能证明本轮往返。
- nans 公网加密 DNS 查询确认测试域已有三个 Cloudflare MX，旧隔离域无 MX。宿主默认 DNS 返回非公网地址，改用加密 DNS 的公网地址和原主机名验证，Resend 587 两个地址、eusend 465 一个地址 TLS 1.3 握手通过。126 IMAP 993 两个 IPv4 证书与 CAPABILITY 通过，两个 IPv6 连接失败。未据此认定账户已具备读取能力。
- 以 `9075f0eb7c13147e2af97c55c4c27a5fde9fc091` 加当前 Mail 25 个生产文件差异构建 `9075f0eb-w681e128b6a01`，清单 SHA256 `96105fe8fb53dac17374b290f58492c80c8f2b301112f918dbcebef450f22007`。Mail 包、服务镜像、DMS 镜像、沿用的 Roundcube 镜像 SHA256 前缀分别为 `0c9f25ef6b4d`、`5eaedc088aeb`、`74544e2aae9d`、`def2a8f240a9`。nans 全新安装通过，验收虚拟机正常关闭，基线磁盘 `b88145dd0206`。安装归档在 nans `~/anas-mail-acceptance-evidence/20261216T161528Z-baseline-llng-9075f0eb-w.tar.gz`，SHA256 `cb3578c1897cdc8187c5ce5a5432b9fe9cefef1e2ae00e0174ac1d01fb933f39`。
- R-070 组件补证。隔离网络真实 Dovecot 2.4.1 使用合成邮件。首次脚本错误要求本地回环满足独立公网来源条件，实际被拒绝。修正临时测试断言，保留生产检查。观察到改写 ID 的邮件由正文随机码命中，完整正文取回并登出，回环来源仍拒绝作为公网证明。两份匹配时在 FETCH 前拒绝，doveadm 核对均未读。两个临时容器已清理。
- R-043、R-044、R-049 本地路径补证。断外网的验收虚拟机完成 IAM 登录、创建别名与独立箱并核对 Roundcube 身份范围。通过 Roundcube 经 DMS 分别从主地址、同箱别名投到独立箱，再从独立箱投到别名。三次均在预期存储中找到一封，From、To、正文标记、附件文件名和解码字节通过。正常关机，临时磁盘清理。nans 同目录 `20261216T162552Z-internal-loop-llng-9075f0eb-w.tar.gz` SHA256 `99d7c09afc626c52308f7be2ff1d42c0558164e0755adb3672990c2c987a47f2`。前后快照、诊断和测试脚本 `mail-loop-EyFv2gzW.tar.gz` SHA256 `6a8383514a3aec048c5149fd671688752153d767c6bb0f9dc1b08d7ec454278f`。
- Resend 接受添加 `nan.hlong.wang`，东京区域，自定义退信前缀 `rsend`，未付费。控制台要求添加 `rsend.nan.hlong.wang`、`rrsend.nan.hlong.wang` 两个 CNAME，分别指向 `send.forge.rmta.net` 和 `rsend-apne1.forge.rmta.net`，另有 `resend._domainkey.nan.hlong.wang` TXT。Cloudflare 只读检查三处均无已有记录。自动授权因范围不明被拒绝，人工录入尚未保存。等待用户确认完整名称与目标，未写 DNS、未新建密钥、对外提交 0/4。下一步验证域、限域密钥及回复路由，然后验证三种身份的真实往返。R-070 另需独立邮箱 IMAP 授权和模块实际验证信。累计仍为 67/73。

### MAIL-LOOP-20261217（Resend 正式测试域与联网预检）

- 用户确认三个完整名称后，逐条新增上述两个仅 DNS 的 CNAME 和 DKIM TXT。未授权 Resend 自动管理 DNS。nans 16:34 UTC（本地 12 月 17 日 00:34）经 Cloudflare 只读 API 检查名称、内容、类型及代理状态，并查询公网 DNS。原有 `nan.hlong.wang` 三个收件 MX 及优先级仍为 41 route3、85 route2、88 route1（均在 mx.cloudflare.net）。未更改 DMARC。Resend 读取新旧域均为 verified，新建 `anas-nan-loop-20261217` 仅限新域发送，保留旧密钥。首次本机接收页拒绝无来源请求，修正同源策略后保存同一密钥。密钥不在测试证据中。
- 沿用上节基线，nans 联网虚拟机 `20261216T163825Z-real-loop-llng-9075f0eb-w` 通过 Mail 草稿、受管密钥和 Core apply 配置 Resend，安装临时 Worker 和 R2。虚拟机沿用 T-124 的 DNSBL 设置，不验垃圾评分。首次草稿缺入站凭据引用，补齐 `secrets.MAIL_INGRESS_CREDENTIALS` 后 draft 通过。来源已激活运行，路由发布仍待入站验证。DMS 读取实际路由为 smtp.resend.com:587 STARTTLS。容器内单独 SMTP 验证 TLS 1.3、AUTH 235，未使用 Postfix 提交。管理接口两地址首次 TLS 探测超时，原配置复测均通过。测试脚本空 POST 未带 Origin 得到 403，按浏览器请求补 Origin 后返回 200、无待发。Roundcube 新建邮件页的三个可选发件身份及邮箱边界正确。
- R-043、R-044、R-049、R-070 尚未闭环。启用回信规则需要先向本轮独立 nans 邮箱执行一次公网入站验证。此时 126 提交为 0/4，入站自测为 0。nans 预检归档 `~/anas-mail-acceptance-evidence/real-WbLY7NqS-preflight.tar.gz`，SHA256 `b5df43f9ac746bbd790d149ba2893dcf17c56b78a99307c18a6791662df61b02`。

### MAIL-ROUNDTRIP-20261217（nans 真实往返和独立接收）

- 基线沿用 `9075f0eb-w681e128b6a01`、LLNG 和 T-124 的隔离虚机 DNSBL 设置，不验垃圾评分。上轮预检实例到时退出，未发信，云资源已清理。新实例 `20261216T195355Z-real-loop-llng-9075f0eb-w` 在新加坡时间 03:53–04:22 运行。真实提交使用原镜像 `41d9cf6ec2a4`。后续接收命令与修复镜像使用同一个 Linux amd64 二进制，SHA256 为 `ed773a4d64021b10431b08387155a28c5c0bc66ddb940ecc851a0e0f62eab433`，镜像 ID 为 `f4563ad5e87b06dbccbefe66bc3f0873fd46ff77c436e906937a53dfaf98a6e0`。这是增量验收，尚未在同一发布制品上重跑全套。
- **R-043、R-044 通过。** 使用受管限域密钥，Roundcube 经 DMS 和 Resend 587 STARTTLS 分别提交 nan.hlong.wang 的 nan_mail_user、alias58260316、box58260316。原生队列编号依次为 `7BE661076`、`0F75610A2`、`7F56D10BB`。逐一检查可用身份范围、信封、From、正文及已发送附件字节，均为 SMTP 250。用户在 126 确认三封发件地址、正文与附件，分别回复。回信均有 In-Reply-To。主地址和别名各一封进入同一存储，独立箱一封进入另一存储，Worker 回执 ID 与 SHA256 逐一符合本地记录。未见串箱或重复。沿用此前授权拒绝证据，未越权进行负例外发。
- **R-049 部分通过。** 已验证三条实际 Worker 路由和 Cloudflare → Mail → DMS，区域为 Free。Resend 东京区 Transactional Free 控制台读数为日 5/100、月 5/3000、域 2/3、API 10 请求/秒。本轮四封均显示 Delivered。eusend 现有套餐允许一个域和一把正式密钥，见前述隔离域 465/TLS 实收记录。未用该密钥在当前域发信，也未变更其域名。下一步在匹配已验证域的隔离配置补测兼容 SMTP 经 DMS 外发，另行取得外发授权。
- **R-070 通过。** 两次单独授权的入站自测均经公网 MX 到达主箱。第四封为一次自动验证，队列编号 `0FC8D10EE`。管理命令原先未按服务启动顺序降权，服务令牌属主校验失败。126 登录后缺 IMAP ID 会拒绝 EXAMINE，OR 查询漏报，分查原 Message-ID 和正文完整随机码合并后唯一命中。中继改写 ID、日期（晚 30 秒）及 quoted-printable UTF-8 编码，解码后完整正文逐字节一致。修复后在原期限内仅复核该信，04:11:52 写入独立接收证据，原始收件 SHA256 为 `c41973a11703bdaea6607661f20eb8c94b9db8615673f6a0a56a448d6ff4d249`。已删除临时 IMAP 授权码文件与会话文件。旧版服务仍报出站未知，修复版只读查询同库正确。临时 Compose 覆盖使运行绑定不匹配，重建期间一次 404，随后 /readyz 为 503，原路由仍收到回复。改由隔离虚机原 Compose 文件部署修复镜像，保留 DMS 和 Roundcube。再次验证入站后，`/api/setup/verify` 与 `/readyz` 均为 200，enabled、can_enable、inbound_enabled、outbound_verified 均为 true。通知不适用，非必需的账号额度仍显示未知。两次入站加三封回信均存储并确认，外发 4/4，队列为空。
- **运行器结果保留 failed。** 业务断言完成，虚机关机正常、临时磁盘已移除。首次清理删除四条本轮路由、Worker 和 11 个对象，删桶 409。复查仍有一个对象，删除后确认列表为空、删桶 200、回读 404，Worker 不存在且仅余原有路由。已修正清理脚本，409 时重新列举并最多尝试三次，读回失败时报错。六个模拟情形通过，未重发真实邮件以重跑清理脚本。
- nans 的 `~/anas-mail-acceptance-evidence/` 保留原始失败包 `20261216T195355Z-real-loop-llng-9075f0eb-w.tar.gz`（SHA256 `d537a6cf510eabafdce511eaf40587f6d4670326c67d44f4e1f9549ce032d662`）及主机快照、脚本、投递、接口和清理补证 `real-WbLY7NqS-b-loop.tar.gz`（SHA256 `c246ed6dee7ca73ff38d43855ceed8e55644bb3edd145347e9cdf72a5c8a784e`）。本机 service、store 的 go test 和 go vet 通过。沙箱无法绑定回环端口后在正常环境复测。Playwright 缺默认浏览器，使用已安装的 Chrome 通过验证信页面 23 项和检查页 80 项。
- 跨版本累计 70/73，R-049、R-065 部分通过，R-073 外部受阻。M5 保持实施中，直接收件仍需公网 25 端口。未变更生产环境。

### MAIL-EUSEND-20261217（nans 兼容 SMTP 真实外发）

- 沿用 `9075f0eb-w681e128b6a01`、LLNG 和已验证的 `mail-poc.hlong.wang`。本次保留原有域、MX、密钥和套餐。独立基线 `20261216T203444Z-baseline-llng-9075f0eb-w` 安装和冷启动通过，基线磁盘 SHA256 为 `6c5d04541d5ddfeb2d0cb81fd812ea9a24654f9bac6afcfdfbec9fbcfee2f25f`。测试副本 `20261216T204514Z-eusend-loop-llng-9075f0eb-w` 使用 Mail、DMS、Roundcube 镜像 ID 前缀 `41d9cf6ec2a4`、`9f88fa940379`、`df8ac7083204`。仅在副本沿用 T-124 的 DNSBL 设置，不验垃圾评分或公网直收。
- 通过 IAM 登录并绑定主箱。Mail 保存兼容 SMTP 草稿，通过受管凭据接口配置，Core apply 生效。Postfix 的默认传输为 `anas_smtps`，中继为 `[smtp.eusend.dev]:465`，强制验证证书，无按域覆盖。DMS 容器内预检 TLS 1.3、AUTH 235 通过。启动期间首次查询队列失败，Roundcube 就绪前两次交接返回 404。待容器健康后写信页正常，以上检查未提交邮件。
- 12 月 17 日 04:49（新加坡时间）按单封授权，Roundcube 用 `nan_mail_user@mail-poc.hlong.wang` 向受控 126 邮箱提交 `anas-eusend-eaa0167a3c79`。已发送副本的 From、To、正文标记、附件文件名和解码字节符合预期，附件 SHA256 为 `dfd6322bb8c066e70ace930ea472cd39a3072a988e09eda7267b97cf2c9f1e51`。队列 `4jqQy815Y4z1RW` 经验证的 TLS 1.3 向 eusend 提交一次，返回 SMTP 250、DSN 2.0.0，随后队列清空。未重发。
- 投递记录最初为 queued，下一轮采集后为 upstream-accepted。唯一记录匹配原人员、邮箱、信封、可见 From 及唯一收件人，跟踪连续，无退信。使用新登录会话访问 `/api/outbound-delivery`，结果同为 upstream-accepted 及 250。eusend 控制台按收件地址及主题核对到一条 delivered 记录，ID 为 `400a1a0c-6175-4558-862a-14ebde970b0d`。Free 套餐每月 3000 封，每天最多 100 个收件人，先前实测仅可使用一个域和一把正式密钥。
- nans 运行器通过，临时密钥输入文件已移除，正常关机并清理临时磁盘。证据在 nans 的 `~/anas-mail-acceptance-evidence/`。运行包 `20261216T204514Z-eusend-loop-llng-9075f0eb-w.tar.gz` 的 SHA256 为 `f5ecae2a28dbe150c2f33d7afc7fd29fe9871e9b6dc366cbcfac420e1038e2ff`，前后主机快照、脚本、日志与控制台核对摘要包 `mail-eu-NKcF1B3j.tar.gz` 的 SHA256 为 `4d5ee4ae584f05a6e79adecd23cf2ac2ff42e1f7805f6232d04579d557248605`。本机 `go test ./modules/mail/smtpconfig` 通过（缓存）。未修改生产环境。
- **R-049 通过。** 126 收件人确认本次发件人、正文和附件均正确。收件端为人工核对，字节摘要来自已发送副本。本次仅授权一封，未重发，未测试 eusend 回信。Cloudflare 与 Resend 的三身份回复回箱见 MAIL-ROUNDTRIP-20261217。
- 跨版本累计 71/73 通过。R-065 仍缺直接收件启用，R-073 受 nans 公网入站 25 端口限制。下一步在可接收公网 SMTP 的环境经授权验证直接收件，并在同一发布候选上完成受影响路径回归。M5 仍在实施中。

### MAIL-DIRECT-20261217　nans 公网直收

- R-073 的端口诊断。nans 只有内网 IPv4，网关 WAN 也是私网地址。已有 TCP 25 转发到 nans，无需启用 DMZ。通过网关动态域名和 finance 观察到的来源交叉确认公网 IPv4。2026-12-17 05:09 新加坡时间，finance 收到 nans 一次性监听器的专属 220 问候，网关规则计数从 52 增至 53，随后监听退出。撤销此前对运营商封锁的推断。nans 从内网回连同一公网地址超时，单独记录该限制。
- R-065/R-073 的命令诊断。隔离基线 `9075f0eb-w681e128b6a01`，原命令 `a5b818fa…` 以 root 读取服务账户令牌失败，数据库为 `unknown/observation_unavailable`，无绑定。读取启动配置后切换服务账户，Linux 测试命令 `c95b7156…` 在同一虚机记录 `waiting-producers/binding-recorded`。无 MX 时两次均未输出 EML。服务与存储包 go test、go vet 通过。nans 诊断运行 `20261216T210450Z-direct-pre-llng-9075f0eb-w`，归档 SHA256 `a3871b5b…`。这些结果尚不足以判定直收已启用。
- 独立域 `direct.nan.hlong.wang` 的 LLNG 基线 `20261216T211015Z-baseline-llng-9075f0eb-w` 安装通过，产品清单 SHA256 `96105fe8…`，磁盘 `25e15af2…`，归档 `75a1f0d8…`。运行 `20261216T212038Z-direct-mx-llng-9075f0eb-w` 使用限 finance 来源的临时端口转发和 nans 内网回连规则。DMS 看到 finance 的真实公网来源。DMS 仅在测试环境沿用 T-124 的 DNSBL 设置。登记 nans 真实内网主机名后，内网问候从 3.26 秒缩短至 0.14 秒。未改公网 MX 解析逻辑。
- R-073 部分通过。finance 观察到隔离 NAS 暂停时无问候，恢复后收到 220。隔离 NAS 运行时单独阻断 finance 入站 32 秒，丢弃 16 个包，finance 等待超时，解除后恢复 220。第一次故障注入规则语法错误，计为未注入，已纠正后重测。finance 按公网 IPv4 连接，使用仅本次客户端信任的内部 CA 验证主机名和 TLS 1.3。未知用户 550，非受管域 554 拒绝转发。未证明公网 CA 信任或 MX 选路。
- 恢复后已用 4/8 封授权。首封密送因来源反查异常等被 Rspamd 以 13.5/11 分拒绝，未入队。在隔离 DMS 登记与公网 A 记录相符的 finance 主机名后，使用新编号，未修改分数阈值。别名、密送、主地址队列分别为 `4jqRq30NDBz1Sr`、`4jqRqN4Glvz1TQ`、`4jqRqS42pXz1Tr`，均有 LMTP 成功记录。逐一核对 Maildir 唯一副本、storage_ref、正文和 To。密送信 To 为主地址，仅投递到信封指定的独立箱，无 Bcc 头。队列为空。
- R-065 未完成。保存草稿后入站与总体状态均未启用，云来源和云存储为不适用。DMS 的准入序号为 3，清理后保留记录为 0。独立回归测试在 `directAdapterFixture` 上复现，清理前 `nativeDirectStateRecord` 成功，调用 `releaseNativeAdmissions` 后立即失败。原始准入与队列释放两项分开的测试通过。清理按队列移除日志、每 15 秒及其他触发点执行，原观察与续验都依赖已释放的记录。不能关闭正常释放，否则会重现 T-123 满额拒收。
- 运行按未完成归档（结果 failed，SHA256 `c6552552…`）。两端主机快照、SMTP 与分箱核对、故障计数、权限对照和失败回归测试保存在 nans 私有归档 `~/anas-mail-acceptance-evidence/mail-direct-C785Xkdt.tar.gz`，权限 0600，SHA256 `1773780d4eac976a17c5cc65bb4a767fdaba68fe8186b86067ff4be05d22e979`。finance 文件逐项复核后清理，隔离虚机已退出，nans 临时规则和 25、25252 监听均已撤销。未改路由器、生产环境或公共 DNS，未签发证书。
- 当前 71/73 通过，R-065 与 R-073 部分通过。下一步确认直收证明保留方案，修复后同时复测容量释放与证明续验。确认公开证书订户协议、临时 DNS 记录后验证公网 MX、A、AAAA 查询、TLS 和实际验证信交付，跨清理周期复核配置页与 /readyz。M5 仍在实施中。

### MAIL-DIRECT-PROOF-20261217

- 使用 nans 的 LLNG 基线 `9075f0eb-w681e128b6a01` 和隔离运行 `20261217T041727Z-direct-proof-llng-9075f0eb-w`。在虚机增量替换 Core、DMS 和 Mail。工作树基于 `9075f0eb`，本轮直收相关 Go 差异 SHA256 `5623a4ec…`。Core 二进制 `9fbd7ba0…`，DMS 镜像 `dc51b652…`、二进制 `511a4c9d…`，首轮 Mail 镜像 `e23d9b87…`、运行二进制 `0e0e8035…`，验证命令 `b1576a83…`。使用隔离网络转发限制来源，保留真实公网对端。沿用前轮 DMS 测试主机名映射、DNSBL 设置及 nans 回连规则。未改路由器和生产环境。
- R-073 跨版本通过。按授权为 `direct.nan.hlong.wang` 配置临时 MX 和 mailstore 的 A，查询 AAAA 无地址。通过临时 DNS TXT 获取 Let's Encrypt YE1 证书，指纹 SHA256 `FE094C52…CC1308F7`。finance 核对域名解析、系统 CA、主机名、TCP 25 与 TLS 1.3。主地址、别名、密送目标分别得到 250，未知用户 550，外域中继 554。实际三类信封分箱、离线、网络阻断和恢复沿用 MAIL-DIRECT-20261217。这里仅验证 IPv4，无 IPv6 可达性结论。
- R-065 直收排障。安装阶段出现 Postfix 进程尚未退出，增加有界复查后连续三次冷启动通过。接续前轮的四次投递，本轮四封均为 Mail 生成的原始 EML。队列 `4jqd5w0SzLz1bW` 缺少 cleanup 阶段 TLS 宏，改从 smtpd 的 MAIL 阶段取值。队列 `4jqd8q2BlSz1fV` 已有 TLS，发现已应用投影仍带初始 pending 快照。核对实际生效标志和当前目标后，`4jqdGV2bncz1mF` 在清理后可复核原件，但 Core 拒绝无云来源标识的直收绑定。分模式校验后 `4jqdLT4y9Mz1nt` 由真实命令观察并入库。准入序号 4，保留数由 1 降为 0，Maildir 唯一原件、Dovecot 唯一 GUID，Postfix 队列为空。
- 入库后旧常驻服务仍未启用。JSON 截止时间比 PostgreSQL 多 449 纳秒，历史证明匹配失败。修正微秒精度，在原容器以临时验收程序 `fc0f1c69…` 运行修复后的实际协调循环与 HTTP 处理器，连接原数据库、DMS、Core 和真实 DNS，沿用管理员会话和未改写的原件。仅运行发布复核时依赖项为未知，完整协调后通过。04:45:30 和 04:46:46 UTC 两次 HTTP 请求相隔 76 秒，`/api/setup/verify` 返回 200，`/readyz` 返回 503，两者均为 `inbound_enabled=true`。云来源及存储不适用，隔离草稿未配置出站，总体未启用。发布版本从 1 续到 9，原始证明 MD5 `a16145bcf90ac73a61cf27ec0f2a96ea` 和首次记录时间未变。
- 常驻 Mail 更新到镜像 `6be20c51…`、二进制 `ac6c6fb6…`。原绑定进入 terminal，版本 10。健康检查启动期首次请求 404，恢复后原证明不能启用入站，符合预期。新命令准备成功，截止时间为微秒精度，未自动发信。
- Go 单测及 vet 覆盖 Mail service、DMS、store，Core 运行 MailPublication 和 MailVerification 定向测试及 anasd vet。DMS 直收、准入和 Milter 定向 race 通过。nans 独立无网络 PostgreSQL 18 运行 `TestPostgreSQLSetupDirectSchema42To43Readiness` 通过，容器已清理。用例摘要复核后重新生成，用例目录和模块文档检查通过。
- 初次 OpenSSL 握手报 wrong version number，未获得证书，不计通过。finance 后续通过 Python SMTP STARTTLS 和 OpenSSL 显式 STARTTLS 双重核验，证书链与主机名均通过。发布版本 1 → 9 包括两次单独触发的复核和周期循环。临时 HTTP 入口使用同一容器的本机端口，未经过常驻服务的外层代理。常驻服务负例和临时入口正例分别留存。
- 两轮合计使用 8/8 封，未追加投递。已通过 Cloudflare 核对本次 A、MX、TXT 均为零，原域 MX 不变。finance 文件逐项校验后删除。隔离虚机、含证书私钥的临时磁盘、nans 临时转发均已清理，25 与 25252 无监听。运行因常驻服务正例未完成按 failed 归档，nans 私有目录 `~/anas-mail-acceptance-evidence/` 下运行归档 SHA256 `90b8a8ea7d0afbdcb4765627dc1747d1f3f3ee1db91ba14d7e31f7d06ef1e083`，两端快照、验收程序和分项证据 `mail-proof-041727.tar.gz`（0600）SHA256 `a4a9ae75082bdf67f132ea9d3531dfaadaf96224918e2c79af683c4f186be54d`。
- 跨版本累计 72/73，R-065 部分通过，M5 仍在实施中。下一步经授权临时恢复独立测试域和证书，在同一修复版常驻镜像从 finance 向隔离主箱投递一封新验证信，清理后核对真实配置接口和 /readyz，跨 60 秒复核。随后确定候选制品并回归受影响路径。

### MAIL-DIRECT-LIVE-20261217

- R-065 通过。nans 隔离运行 `20261217T052051Z-direct-proof-llng-9075f0eb-w`，LLNG 基线 `9075f0eb-w681e128b6a01`，直收相关 Go 差异 SHA256 `5623a4ec…`。虚机内增量部署 Core 二进制 `9fbd7ba0…`、Mail 镜像 `2393599f…`（二进制 `ac6c6fb6…`）、DMS 镜像 `924e1b38…`（二进制 `a0fbc29b…`）。调用安装的 `/anas-mail mail-verify-direct` 和常驻服务 HTTP 入口，未使用临时 HTTP 处理器。复核前后两容器健康、启动时间和二进制摘要相同。
- 经授权恢复 `direct.nan.hlong.wang` 临时 MX、mailstore A 和证书验证 TXT。公开查询符合预期，无 AAAA。Let's Encrypt YE2 证书指纹 SHA256 `A55C918A…90803D0C`。沿用隔离环境的 finance 来源限制、本机回连、主机名映射与 T-124 DNSBL 设置。finance 经公网 TCP 25、TLS 1.3 核验主机名和证书，三个有效地址 250，未知地址 550，外域中继 554。
- 本轮仅投递 1 封，由 finance 向隔离主箱原样发送，EML SHA256 `676cde6d81eb2221d3d3d3df1b7b8cf6cbed1e44e6218cae6d177072ad344f87`。准备后两接口均未启用入站。队列 `4jqfPB5YH6z1Tb` 完成 LMTP 交付并移除，准入记录 1 → 0。独立读取 Maildir 确认恰好一份，邮箱归属、发件人、收件人、主题、Message-ID 及正文一致。清理后 observe 成功。
- 05:25:43 与 05:27:00 UTC 两次检查，`/api/setup/verify` 和 `/readyz` 均为 `inbound_enabled=true`。入站、限额与依赖检查通过，云来源及云存储不适用。隔离草稿未配置出站，整体启用为否，/readyz 按预期返回 503。首次证明 05:26:24 到期，自动续验后发布版本从 1 递增至 6，有效期到 05:27:55，原始证明 MD5 `22839654d607e7fdfe4a06621a6b24eb` 和首次记录时间未变。
- 运行结果 passed。nans 私有目录 `~/anas-mail-acceptance-evidence/` 的运行归档 SHA256 `832bebb65c434621f4cde4003a90c0a4ed0d1c5a026ecc1daf285ef49b2a83d1`，两端快照、网络、交付、接口、续验及脚本证据 `mail-direct-live-052051.tar.gz`（0600）SHA256 `abefc1b4728fbdd8d38d63e962daac9d5326b172b61bc8f924e971af29e530ff`。finance 临时文件核对摘要后清理。Cloudflare 回读本次 A、MX、TXT 均已移除。虚机与临时磁盘、端口转发已撤销，nans 的 25、25252 均无监听。未变更原域 MX、路由器或生产环境。
- 跨版本累计 73/73 项通过。M5 保持实施中，下一步确定同一发布候选，核对制品并完成受影响路径回归和发布门禁。

### MAIL-PREFLIGHT-20261217

**首次检查结论** 当时工作树未通过发布检查。73/73 是历史跨版本验收结果。保留各轮通过基线，下面的失败和未执行项阻止候选签收。本次仅做检查，未切换生命周期、提交代码或发布制品。

- 源码基于 `9075f0eb7c13`。从 HEAD 归档叠加 Mail、Core 及相关验收输入，文件清单 SHA256 `542d7c9258f2b33a8f647bffe573dd2d5f3d60e01731e0a20647eeda7a01607c`，测试标识 `9075f0eb-w542d7c9258f2`。工作树未提交。模拟遗漏未跟踪的 `modules/mail/service/setup_vps_observation.go` 时，Linux 构建在 main.go:223 缺少 vpsObservationCommand。对应测试文件、通知验收的 notification.py 和 notification_checks.py 也未跟踪。版本 0.1.0-r1 仍为 developing，check-release-modules 拒绝指定 mail。隔离副本只调整状态后依赖审查通过。
- 工作树的官方 package-module 在 linux/amd64 与 linux/arm64 均能生成包，SHA256 分别为 `a2d37207…` 和 `63a92a8d…`。ARM64 的 Mail、DMS 已交叉编译，未做 ARM64 实机验收。nans 使用快照独立索引打包，包内提交为 unknown，products.json SHA256 `d7aa3d49…`，测试包 `707ab1e9…`，不能作为正式发布包。
- Mail 包 Go 测试中 3665 个测试及子测试通过，209 个跳过。go vet ./... 通过。go test ./... 的 cmd/anasd、cmd/check-shared-build、internal/runner 失败。Mail 直接相关的两处为 native_inbound 缺少 presentation，以及 T-072 在 Mac 和 nans Linux 均报告安装冲突。跟踪至 relay_handoff.go 的来源校验，测试 SMTP 主机名以 .test 结尾，违反公开主机名规则。在临时副本同步替换证书和主机名后测试通过。其余失败涉及进程调用清单、Gopeed 离线构建、NetBird、IAM 耦合、部署及 PostgreSQL 恢复场景。独立 check-shared-build 报 Gopeed Dockerfile 缺 internal/userinstance/auth，check-upgrade-tests 报 ai_agent 目录 r3 与清单 r4 不一致。
- R-068、R-065、R-070 相关 Worker 与浏览器测试初次 407 通过、3 失败、1 跳过。补指定浏览器后原跳过的 CSP 检查通过，三项失败均复现。移交词条实际 Mail 66、Portal 60，断言 63、59，八种语言中 59 个共用词条逐项一致。管理链接多出 lang=en，VPS 模拟响应缺 inbound_enabled 和 outbound_verified。隔离副本按当前接口补全两项预期后相应测试通过，原用例仍失败。没有据此推翻历史真实投递或地址归属结论。
- 按 CI 固定版本 govulncheck v1.7.0 扫描，全仓源码 10 项，Mail 与 anasd 范围 9 项，涉及 Go 1.26.10、x/net、go-smtp 和 go-jose。单独检查 Go 1.26.12 的 Mail、DMS 镜像二进制，各报告 9 项，涉及 x/net、x/crypto、go-jose。范围和扫描模式不同，数量不能相加。CI 将扫描设为报告项，需逐项复核可达性及修复版本。未执行推送后的镜像扫描。
- nans 使用原 Dockerfile 构建，普通在线构建和锁定依赖缓存构建的 Mail、DMS 可执行文件分别一致，SHA256 为 `e320f2a0…`、`febb681d…`。安装使用在线 Mail、缓存构建的 DMS 和上一轮未改源码的 Webmail，其余依赖镜像复用上轮。镜像配置摘要分别为 `0ff07d3e…`、`8202da06…`、`df8ac708…`。在线 DMS 和 Webmail 的镜像配置摘要与测试所用不同。新 Webmail 构建上下文在解包时采用私有权限，六个应用层按路径比对的 29 项中仅健康检查脚本权限 0600 与原 0644 不同。正式候选应使用干净检出和同批原始制品复核。
- 首次虚机创建时 QMP 套接字路径过长，改用短目录后从头运行。新装 `20261217T070930Z-baseline-llng-9075f0eb-w` 通过，归档 SHA256 `73f455a2…`。R-068 的 T-123 `20261217T072012Z-transfer-llng-9075f0eb-w` 通过，归档 `1169f25d…`。实测冷启动、旧箱交付、移交授权、重放恢复、唯一归属、新旧箱隔离、旧草稿与附件、联系人、偏好、回复身份、历史头保留及受保护地址拒绝，共 15 项。两次虚机均已退出，临时磁盘已清理，未改生产、公共 DNS 或向外部邮箱投递。
- 文档生成检查、文档测试、状态检查、模块版本计算与镜像扫描脚本自测通过。两端检查摘要、候选清单、失败与隔离复测、主机快照和漏洞报告位于 nans `~/anas-mail-acceptance-evidence/mail-preflight-542d7c9258f2.tar.gz`（0600，SHA256 `b8147d9c887d1b86d0a2868b263a3c44009a48d7b2f83b56620e96611c5ffaed`）。本轮没有在同一版复跑外部云服务、真实外发及公网直收闭环，也没有执行完整线上发布流程。
- 下一步先补齐源码与参数展示、修复失败的自动化并排查全仓阻塞，再复核安全更新和生命周期状态。使用冻结提交重新构建同批候选，按改动回归后再决定发布。M5 保持实施中。

### MAIL-PREFLIGHT-RECHECK-20261217

- 本地工作树以 `9075f0eb7c13` 为基础。4 个遗漏文件已加入 Git 索引。Mail `0.1.0-r1` 的清单改为 `release`，未提交、推送或发布。nans 的源码清单 SHA256 为 `43e862b0002c132242f6c8347b269b0e7fa1144e60315338440f58b9adcb46b4`。冻结后仅调整本地测试断言、文档和忽略规则，未再改运行代码。
- R-065、R-068、R-070 的界面与 Worker 回归共 414 项通过，无跳过。R-072 的 VPS 安装用例在 macOS 和 nans Linux 均通过。修复的是测试主机名、页面断言和服务参数 `native_inbound` 展示，实际域名限制保持不变。
- 修正共享构建目录、Mail 两个命令的离线编译路径、子进程清单、虚拟存储夹具与升级目录。NetBird 保持仅 OIDC，结构化 SAML 在参数校验时被拒绝。全仓 Go 测试及子测试 11,091 项通过、343 项跳过，其中 Mail 3,665 项通过、209 项跳过。跳过项不计入实机结论。go vet、模块依赖校验、共享构建、模块发布资格、升级目录、375 项用例目录、文档生成检查及版本计算与镜像扫描脚本自测均通过。
- Go 1.26.12 与依赖更新后，govulncheck v1.7.0 扫描全仓源码和 nans 镜像内 Mail、DMS 以及部署用 anasd 均未发现已知漏洞。三个二进制 SHA256 分别为 `99761b3d…`、`d38afa34…` 和 `2ae9c81e…`。未执行发布仓库镜像的 Trivy 扫描。
- 本地 linux/amd64 与 linux/arm64 模块包 SHA256 分别为 `4f150ad8…`、`01c04024…`。ARM64 仅打包和交叉编译。nans 安装包为 `69c27428…`，产品清单为 `bd8e53c3…`。三包各 475 个文件，473 个文件的内容和权限相同，差异在 Hook 和 package.yml。本地 Hook 带工作树修改标志，隔离索引包的提交为 unknown，均不可直接当正式发布包。
- 首次 nans 构建 `3d5a8a136ff8` 发现 .dockerignore 漏放行 cloudrelay，修复后使用原 Dockerfile 和锁定的本地 Go 依赖重新构建 Mail、DMS、Roundcube、Bookkeeping 和 Portal。下载辅助 Ubuntu 镜像停滞，终止该构建，核对标签后复用已有 Ubuntu 和 Adminer 镜像。Mail 三个镜像归档 SHA256 依次为 `e1e159c2…`、`193ab70c…`、`9e52e9cb…`。
- nans 使用 `9075f0eb-w43e862b0002c`，LLNG，linux/amd64。R-001 新装 `20261217T075052Z-baseline-llng-9075f0eb-w` 通过，管理服务、DMS 和 Roundcube 均健康，归档 SHA256 `48544ac8…`。从基线 `24ec9976…` 冷启动后，R-068 的 T-123 `20261217T080152Z-transfer-llng-9075f0eb-w` 通过 15/15，归档 `d5377d58…`。覆盖移交前后分箱、权限、恢复与重放、旧箱状态和受保护地址拒绝移交。
- 两次运行均正常关机。两份同名运行归档及 `mail-preflight-43e862b0002c.tar.gz` 位于 nans `~/anas-mail-acceptance-evidence/`。汇总包 SHA256 `fe3a51db2a3766bf7083fceec5e74a466cc130b0e38832b0672ba4fb88bf8811`，包含清单、构建失败记录、检查摘要、镜像摘要和主机快照。核对归档后删除了本轮临时构建目录、运行副本及隔离磁盘。
- **判定** 工作树发布前复查通过。此次未向外部邮箱发信，未重做公网直收、云端和全部 73 项验收。正式发布仍需确定 Git 提交，用该提交重建并核对产物、按变化复验。保留实施中状态，未发布。

### MAIL-RELEASE-20261217

- 版本 `0.1.0-r1`，上次成功发布基线 `image-release/46-2`。初次源码 `c4e08f3c` 的 Linux CI 暴露 R-072 完整交接夹具仍用保留域。修正两份测试证书与 SMTP 主机名，nans 通过 `TestMailVPSFullHostHandoff` 和 `TestMailVPSHostPublishesAndActivatesBoundSource`。初次制品 `a91ab70f` 的归档保留在 nans，不用于发布。
- 冻结提交 `da5e54aa129049c188e397fdaac38d04cf72bb28` 与 master `33615460` 内容一致。CI 随后暴露 GNU stat 输出污染权限值、清理测试的反例目录误入允许范围。独立修复 `c947780b` 仅改两个升级测试脚本。nans 七项升级脚本及 [GitHub CI](https://github.com/anas-project/ANAS/actions/runs/50023148930) 五个任务均通过。
- 链接工作树构建的 Hook 缺少 Git 信息，已弃用。从独立干净克隆用 `cmd/package-module --module mail --platform all` 打包两次，逐字节相同。nans 核对全部 11 个输入文件、包清单、两种 ELF 架构和干净提交信息。包 SHA256 `f14ec05d1312d6a812534c2ba9c3b406912a07d2b75b17d7e58b2f175ea75ecf`。ARM64 仅核对二进制，未在本轮实机运行。
- nans 重新构建 Mail、DMS、Roundcube，管理服务和 DMS 二进制分别与复查基线 `99761b3d…`、`d38afa34…` 一致。R-001 安装 `20261217T093652Z-baseline-llng-da5e54aa12` 通过，归档 SHA256 `0773dfd0…`。从该磁盘冷启动的 R-068 移交 `20261217T094818Z-transfer-llng-da5e54aa12` 通过 15/15，归档 `9d369bad…`。未重新外发。两台虚机均正常关闭。
- 证据位于 nans `~/anas-mail-acceptance-evidence/`，含同名运行归档、`mail-0.1.0-r1-da5e54aa129049c188e397fdaac38d04cf72bb28.tar.gz` 和检查汇总 `mail-release-da5e54aa129049c188e397fdaac38d04cf72bb28.tar.gz`（SHA256 `d7f61d51f9d7364b993fd8f2e8e216b1e9016cdfbff2e21a4b9e19a6862e31bd`）。

### 2026-12-18 · Web UI 候选 0.1.0-r2

- `e41a4a47`，Linux amd64、LLNG、nans.lan 独立 KVM。MAILMOD-R-001 新装通过，基线镜像 SHA-256 前 14 位 `9083ce615d3d24`。MAILMOD-R-068 在冷启动副本执行 MAILMOD-T-123，15/15 通过，含 Samba 账号投影、浏览器登录、投递到旧邮箱、移交确认、重试和内容隔离。两台虚机正常关机。
- 运行编号和摘要见 [Web 改版计划](web-ui-redesign.md)，nans 归档在 `~/ui-e41a4a47/evidence/`。仅验证本轮隔离场景，未执行涉及公网资源的来源切换、投递或通知。
- 在旧测试盘副本中显式指定 LLNG 2.23.4-r20，核对快照及运行版本。Mail、Portal、记账从 0.1.0-r1 升到 r2，LLNG 从 r19 升到 r20。首次升级后移交查询超时，换新副本增加临时交换空间后，运行 `20261218T081351Z-upgrade-llng-e41a4a4773` 的 MAILMOD-T-123 通过 15/15。仅适用于上述测试盘及配置，不作为正式发布升级结论。
