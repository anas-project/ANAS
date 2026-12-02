---
doc_type: review
status: proposed
created: 2026-10-22
updated: 2026-10-22
---

# 邮箱 Module 研究复核与实施建议

状态：实施前评估，未选定最终后端、未修改运行代码、未部署邮件服务。本次核对当前需求、代码及两个优先候选的上游资料；不是服务验收，也不替代后续配对需求和计划。

基线：ANAS `403c538db297faf943f1bec75e20c51ba6a20769` 加 2026-10-22 当前未提交工作树。门户、架构和开发标准已有其他任务的修改，本评估使用其当前内容，不将其归为本次成果。

## 1. 结论

**优先做 docker-mailserver（DMS）的固定版本验证，再决定正式 Module；Stalwart 暂不作为无需适配即可满足需求的并列首选。** 不需要继续扩大产品名单，当前主要工作已从选功能转为证明身份、地址和生命周期的正确性。

10 月 16 日[接入研究](../../docs/research/mail-server-anas-integration-research.md)正确区分了完整邮箱、外部转发和隐私别名，也正确提出 AD 认证、多地址共箱与原生接口优先。不过，本次追踪 Stalwart v0.16.26 的真实调用路径发现：LDAP 结果没有独立稳定身份字段，本地账号按邮箱地址查找；别名同步只补加，未在该路径撤销目录中删除的别名。因此其原生 LDAP 路径不能直接作为当前需求的实现基础，详见 §3。

DMS 有清楚的 AD bind、LDAP 收件和发信查询、Dovecot 存储映射配置，适合作为第一个实验对象；但它也没有现成满足 ANAS 的个人别名管理面、全局地址占用和稳定邮箱绑定。这里推荐的是验证顺序，不是宣称 DMS 已通过选型。

完整方案复杂度为**高**：涉及 Samba、邮件后端、门户及 IAM 的不同状态，包含地址保留、已有连接撤销、主地址迁移和恢复。单独验证 SMTP/IMAP + AD 的复杂度为**中**。先完成小规模验证，确认必要的状态保存和接口边界，再实施完整功能，避免先造通用邮箱平台。

## 2. 当前需求与可复用基础

| 项目 | 当前依据 | 对实施的约束 |
| --- | --- | --- |
| 系统主地址 | `MAIL-R-001`—`007`；Samba `mail_policy.py`、门户 `create.go` | AD `mail` 由用户名和配置后缀生成，默认后缀可继承目录域；不允许手工改主地址，不等于已开通邮箱 |
| 一人一箱、多个人别名 | [已确认方案](../../docs/architecture/portal-account-mail-administration.md) §3、§10 | 别名共用邮箱、配额与历史；首期用户可增删自己的个人别名，管理员可代办 |
| 永久身份 | `DIRKEY-R-001`—`004`、`010` | 持久绑定使用 `anasIdentityAnchor`，不能用地址、登录名或 DN；当前仅 Nextcloud 获准把 anchor 用于内部路径，邮件没有此例外 |
| 目录事件 | `DIRSYNC-R-002`—`009`、`013`、`014` | LDAP 消费者须订阅持久事件、维护游标和全量兜底；准入丧失还须撤销既有会话，不能只等待下一次认证 |
| 门户身份和写入 | `PORTAL-R-003`、`045`、`047`、`064`、`067` 及现有近期认证、CSRF、审计实现 | 扩展现有“我的账号 → 邮箱”，服务器由当前 anchor 确定目标；未接后端时保持只读 |
| 密码与主数据 | AD 为人员、密码、主地址权威 | 邮件客户端优先经 TLS 使用 AD bind，不复制密码散列；网页登录和 SMTP/IMAP OAuth 必须分别证明 |
| 数据和恢复 | [Module 开发标准](../../docs/developer/module-development.md)《持久数据归属》 | 邮件若依赖身份/归属元数据才能完整恢复，二者应同属受管 `data/` 恢复集合，不能机械地把正文放 `userdata/` |

当前 `modules/*/module.yml` 清单中没有邮件后端；门户 `ui/app.js` 的邮箱页只显示主地址和说明，没有别名写入。目录主邮箱的完成记录不能当作邮件收发验收。

已有机制可复用：Samba 规范化事件日志、Casdoor helper 的游标/重试/对账实现经验、门户受控写入与审计、Compose 生命周期、TLS 证书、备份和升级机制。Casdoor watcher 是私有实现，不能宣称已有一个可直接调用的通用邮件同步组件；先复用协议和经过验证的逻辑，不为此提前建设跨应用同步框架。

需求来源：[主邮箱要求](../requirements/directory-primary-email.md)、[身份键要求](../requirements/directory-identity-key.md)、[目录事件要求](../requirements/directory-event-subscription.md)、[门户要求](../../modules/user_portal/dev-docs/requirements/user-portal.md)。

## 3. 研究中需要修正或补足的判断

### 3.1 Stalwart 原生 LDAP 路径存在两项具体阻碍

本次固定在研究采用的 **v0.16.26**，不把滚动文档当成其他版本的源码。

1. `crates/directory/src/lib.rs::Account` 只有 email、aliases、secret、groups、description 等信息，没有独立 anchor。`backend/ldap/config.rs` 和 `lookup.rs::map_entry` 也没有相应映射。
2. `common/src/auth/authentication.rs` 的 LDAP 认证结果进入 `build_directory_token`，再调用 `synchronize_account`。
3. `common/src/cache/directory.rs::synchronize_account` 以主邮箱拆出的 local/domain 查找本地 account；查不到则创建。**改主地址可能走到新建分支，不能据此保证同一个 AD 人始终对应原邮箱。** 这不是仅缺少一条配置示例，而是已核到的匹配机制限制；是否能通过原生管理操作协调迁移仍未实测。
4. 同一函数只向现有 aliases 补加新地址，没有根据当前 LDAP 列表移除旧地址。**只从 AD 删除个人别名不能以这条同步路径证明收发权限已撤销。** 可能还需显式修改后端账号、清理缓存并验证最终 SMTP/IMAP/JMAP 行为。

依据：[Account 类型](https://github.com/stalwartlabs/stalwart/blob/v0.16.26/crates/directory/src/lib.rs)、[LDAP 配置](https://github.com/stalwartlabs/stalwart/blob/v0.16.26/crates/directory/src/backend/ldap/config.rs)、[LDAP 映射](https://github.com/stalwartlabs/stalwart/blob/v0.16.26/crates/directory/src/backend/ldap/lookup.rs)、[认证调用链](https://github.com/stalwartlabs/stalwart/blob/v0.16.26/crates/common/src/auth/authentication.rs)、[账号同步](https://github.com/stalwartlabs/stalwart/blob/v0.16.26/crates/common/src/cache/directory.rs)。

当前[官方 LDAP 文档](https://stalw.art/docs/auth/backend/ldap/)也说明按需创建不会自动删除离职用户，不能由 LDAP 登录失败推导邮箱生命周期已处理。[版本比较](https://stalw.art/compare/)仍将 SCIM provisioning 放在企业功能中；不能用它补齐免费社区路线。

**处置建议：**Stalwart 保留为需要额外身份/生命周期适配的备选。若继续使用，应先证明原生接口能安全补齐这些缺口；若必须修改上游源码，按开发标准另行确认维护成本，不能把补丁隐含在普通配置工作中。本次没有证明其他版本存在相同问题，也没有运行服务复现。

### 3.2 DMS 的 AD 示例不能直接复制

[v16.0.1 LDAP 文档](https://github.com/docker-mailserver/docker-mailserver/blob/v16.0.1/docs/content/config/account-management/provisioner/ldap.md)支持用户 bind 和 userdb 映射；但 Samba 示例有三个不适合原样落地的地方：

- 邮箱 home 使用当前用户名，不能保证改名保箱。
- 发送方过滤包含 Domain Admins 任意发信例外，应去掉；还须分别测试 envelope sender 和可见 `From`，不能仅凭 `SPOOF_PROTECTION=1` 就认定两层均受保护。
- 通用 person 查询不足以表达指定人员 OU、启用状态及邮件准入；认证、收件、别名和发信查询要分别落实策略。

建议验证“anchor 内部绑定 → 独立、不可变的邮箱 ID → 存储目录”。不能直接写 `/var/mail/<anchor>` 来跳过当前 `DIRKEY-R-010`；也不要占用已有的用户 home 属性而改变其他服务语义。若这种分离需要新增持久映射，其保存位置与恢复方式必须在选型时明确。

### 3.3 别名、建号、后缀迁移必须共用地址占用规则

当前 `mail_policy.py::mail_occupants`、Worker `ensure_mail/reconcile_mail`、门户 `LDAPDirectory.Create` 都只检查 AD 的 `mail` 和 SMTP `proxyAddresses`。门户源码也明确说明：该预检查不构成所有外部写入者共享的全局唯一约束。

这是**接入缺口，非当前未安装邮件服务时的已复现故障**。例如 Alice 在后端申请 `bob@example.com`，Bob 随后由门户建号；若别名只在后端，现有建号检查看不到它。即使先投影到 AD，两次并发的“检查后写入”仍不能自动提供原子占用。

正式设计必须决定一个地址占用权威，覆盖主地址、个人别名、兼容旧址、保留名称和移除后的占用记录。地址可否继续收信与是否允许转让是两种状态；不能为保留占用而让已删除别名继续收信。

优先验证后端原生对象是否能同时提供这些语义；仅有 `proxyAddresses` 列表不够。若上游不能满足，才讨论邮件 Module 私有的最小持久元数据及受控写入入口。届时门户建号和目录后缀迁移也必须参与地址预留/冲突处理；不能只给别名页面加锁。AD 仍决定主地址值，地址占用机制只负责允许或拒绝，不获得改写系统规则的权力。

### 3.4 事件与撤销不能留到最后

当前 Samba Hook 默认事件属性包含 `mail`、组、账号状态和 anchor，但不含 `proxyAddresses`、`pwdLastSet`。如果邮件实现读取这些属性或要求密码重置触发撤销，就要补充生产端和消费端的相关属性覆盖；仅启动一个 watcher 不够。

对账号禁用、退出准入组、密码重置和 IAM 登出分别定义结果：阻止新认证、清理认证缓存、终止已有连接、撤销应用密码/token、是否继续收信。沿用已确认范围，不擅自把所有动作等同于清空邮箱，也不把未实现的立即撤销解释成“等 token 过期即可”。

### 3.5 旧文案与当前规则存在漂移

[门户邮箱方案](../../docs/architecture/portal-account-mail-administration.md) §3 仍有“只在开通时建议默认地址”“mail_domain 必须显式配置”“冲突时选择合法地址”的早期表述，与后续 `MAIL-R-001`—`007` 及实际代码不一致。实施依据应是：系统持续生成主地址、后缀可继承、非法或冲突明确失败，不开放手工替代地址。该方案其余已确认的别名自助、保留和权限边界仍有效。

8 月研究中按“邮件正文属于 userdata”分类的建议也不能直接照搬，应按当前恢复语义重新评估。以上只记录修订建议，本次没有修改既有方案或需求。

## 4. 建议的最小实施边界

建议采用一个邮件后端和一个 Module 私有适配实现，复用现有门户。各自职责如下，均为待确认设计：

| 组件 | 职责 |
| --- | --- |
| Samba | 人员、密码、anchor、系统主地址；生产目录事件 |
| 邮件 Module | 消费主地址和准入信息；邮箱绑定、别名归属/保留、发信许可、事件撤销、备份恢复 |
| DMS 候选后端 | SMTP、IMAP、邮件存储、队列、原生配置和限制 |
| 用户门户 | 复用 Casdoor 登录；本人别名和管理员代办的 UI、鉴权、近期认证、CSRF 与审计 |
| Casdoor | 门户的交互式身份；不保存邮箱密码副本或成为邮箱地址权威 |

门户服务端应只调用少量固定的邮件操作，例如查询本人邮箱、新增/移除别名、管理员代办及查询操作结果。接口必须绑定操作者与目标 anchor，后台验证权限；不能向浏览器下发邮件管理员凭据，也不能给门户 Docker socket 或任意命令执行权。

DMS 没有现成的此类 REST 管理面。优先把配置应用、目录事件处理和少量管理操作放在同一个 Module 私有 helper 中；具体采用内部 API 还是固定类型化操作，应在 PoC 中验证权限与运行边界。这里不新建通用 `mail` Contract，不给 Core 加邮件业务分支，也不把所有应用 SMTP 通知纳入本轮。

**需要明确确认的复杂度选择：**若原生后端不能提供不可变邮箱绑定、原子地址占用和删除后保留记录，完整需求就需要持久元数据、多个现有写入入口的协调及失败后对账。这正是高复杂度来源，不能用“简单增加一个别名页面”掩盖。可行的简化方案是先提供固定人员、静态地址的实验室邮箱，但它不能作为已确认自助别名功能的交付，不能据此缩小正式验收范围。

## 5. 实施顺序与每步交付

以下是建议顺序，不是已启动或已完成的里程碑。正式开始时再把已确认判据整理进所选 Module 的配对需求矩阵与计划；跨 Module 影响引用现有 MAIL、DIRKEY、DIRSYNC、PORTAL 标准，避免重复定义。

| 顺序 | 工作 | 进入下一步前的证据 |
| --- | --- | --- |
| 1. 固定版本实验 | 从 DMS v16.0.1 研究基线起，核对镜像 digest/架构；隔离 Samba 测试域和邮件域；用两名不同 anchor 的人员验证 AD bind、收发与多个地址共箱 | 主地址变化仍使用原箱；同名新 anchor 不继承旧邮件；别名增删同时改变收发许可；未授权发信拒绝；禁用后新旧连接的实际结果 |
| 2. 决定保存与写入方式 | 明确稳定邮箱 ID、别名/地址占用的唯一保存处、保留语义和受限接口；同时处理门户建号与 Worker 迁移冲突 | 并发申请/建号只有一个地址占用者；超时、重放、中断不误转让；原生做不到时给出最小补充方案并确认复杂度 |
| 3. 封装 Module | 按仓库格式建立 manifest、Compose、Hook、版本锁、权限、准入组、证书、持久目录；接目录事件和全量兜底 | 冻结 deployment 独立启动；重启续游标；日志缺口可对账；按已确定时限撤销准入且不影响其他用户 |
| 4. 扩展门户 | 接入现有邮箱页、本人增删、管理员代办、配额/域限制、可见操作状态；复用现有安全机制与八种界面语言体系 | 越权/CSRF/过期认证/重放拒绝；主地址及受保护旧址不可删；后端不可达和结果未知不会显示成功 |
| 5. 恢复与上线 | 做配套元数据、邮箱、队列和密钥的一致恢复；完成固定版升级演练；再验证真实域的 DNS、TLS、端口和收发 | 空环境恢复后身份/地址/旧信/排队信一致；公网收件和发信分别验证；全部适用判据通过才可交付 |

步骤 1 只使用隔离环境，无需先修改生产 MX、AD schema 或 Casdoor。若 DMS 的稳定存储、发信限制或撤销能力必须依靠大量补丁，停止扩大封装，重新比较 Stalwart 等候选的总维护成本，而不是因已写 Compose 就默认继续。

邮件后端有了真实数据后，主后缀迁移应按已确认方案执行：准备新域和地址占用、迁移目录主地址、把新地址绑定原箱并保留允许的旧址、核对收发和 IAM 投影。部分失败显示待同步并保留旧数据；这条跨系统迁移需要在步骤 2 明确协调机制，不能假定现有 Worker 一次改完 `mail` 就完成邮件迁移。

公网依赖单列：25 入站、出站直投或受信 relay、受控 MX/A、PTR、SPF/DKIM/DMARC、邮件 TLS。Traefik HTTP 入口不能替代邮件 TCP 入口。实验室收发通过不等于公网投递、信誉和可达性通过。

## 6. 尚待明确的产品参数

这些不阻止研究和隔离 PoC，但应在正式交付范围/部署配置确定前确认：

- 邮件域及可自助使用的别名域；与现有主地址后缀的关系。
- 首版是否必须提供 Webmail、所需客户端及浏览器单点登录。门户账号管理页不是收发信客户端，DMS 也不自带完整 Webmail；若需要应计入组件、登录和恢复成本。
- 用户规模、每箱容量、每人别名数量和申请频率；研究中的 5–50 人只是研究假设。
- 停用后继续收信还是拒收；地址保留/人工释放的具体政策。沿用“移除别名后不自动转让给其他身份”的已确认方向。
- 公网部署位置、25 端口和 PTR 条件，以及直投还是 relay。

后端、Webmail 和持久元数据方案尚未确认。本次没有新增正式验收标准、改变已确认策略或豁免失败项。

## 7. 证据与验证边界

本次完成源码和文档静态核对；未运行 DMS/Stalwart、未测 SMTP/IMAP、公网 DNS、并发、长连接撤销、备份恢复、升级或 amd64/arm64 启动，未据本次结果宣布任何邮件要求通过。原研究 10 月 16 日的版本/资源数据仍是历史快照，本次没有重做全部候选活跃度调查，也未把所用 tag 称为当前最新版。

本地关键文件 SHA-256：

| 文件 | SHA-256 |
| --- | --- |
| `docs/research/mail-server-anas-integration-research.md` | `c58cd4b9108b64661f9c0c06de49bbe6e2dfe832e4d5887d65c25a6462242857` |
| `docs/architecture/portal-account-mail-administration.md` | `705d427b6b03c1ea71ab33754b909ae18f98735fc07661a059767ce6157dce0b` |
| `modules/samba_dc/anchor_worker/mail_policy.py` | `599111c9860d13161c4ac48b1ea76951bf0fce6a2426f52cfdb8c12475e421fb` |
| `modules/samba_dc/hook/main.go` | `8739fdff546ca11fb4418fc695aeaa612d4d0033de4948bfc1bf3768c137c2d8` |
| `modules/user_portal/portal/create.go` | `5127f2f255d1189e9df1d1ad475b122f58a899c375fd576bb53e65eb70d6bf62` |

Stalwart v0.16.26 抓取文件 SHA-256：

| 上游文件 | SHA-256 |
| --- | --- |
| `crates/directory/src/backend/ldap/config.rs` | `a01e7d2c531aad6d882e83469d6fe658ca7a7352f0d60faaf188dec747512f02` |
| `crates/directory/src/backend/ldap/lookup.rs` | `03eb8437a68278a5ab6ddfaae356f766f4c2f63fbad14510cc60e8ea1b0fe7e9` |
| `crates/common/src/auth/authentication.rs` | `2d33a99517844c1846622c444a5419a0e36c6da0342ad2913116f4c1f515a209` |
| `crates/common/src/cache/directory.rs` | `de170c90b3548c96afd1fc954b8e1510353e0491ac9a551419c8a494851af804` |

抓取副本位于 `/tmp/anas-mail-review-20261022/`，不是共享持久档案；公开固定版本链接和必要摘要已保留在本文。项目连接器 `open_workspace` 返回内部错误，已改用本机文件只读检查；DMS GitHub 页面抓取失败后通过固定 tag 的 raw 文档读取成功，Stalwart 通过 GitHub 连接器读取固定源码。

本次仅新增评估文档及评审索引条目。`npm run docs:check-status` 通过（119 份架构/需求/计划文档；该脚本不扫描 reviews），本文 frontmatter 状态已单独核对；8 个本地链接均存在，新增文档无行尾空白，评审索引 `git diff --check` 通过。未改需求/计划的成员或进度，不重新生成它们的状态索引；本文件不进入文档站点，因此未运行站点构建。未运行应用测试或实机验收。
