---
doc_type: plan
status: implementing
created: 2026-09-20
updated: 2026-12-06
---

# 目录身份键实施计划

> 2026-12-06 用户决定删除 Casdoor 与 Authelia Module，LLNG 是唯一 IAM Provider。下文 Casdoor 相关待办不再执行，其历史证据保留但不计入 LLNG 验收；Casdoor 专属判据的处理以配对需求为准，未标记为通过。

验收依据是[目录身份键要求](../requirements/directory-identity-key.md)的需求矩阵。规则本身在
2026-09-20 成文,触发它的是 Forgejo 身份收敛为 OIDC-only 时发现的一件事:改名之后按用户名对账
会误杀在职者,而这个坑在每一个"按标签认人"的 Module 里都存在,只是还没有人逐个看过。

本阶段原先以全新部署、没有历史账号为前提，主体标识符直接取 anchor，不建
`sub ↔ anchor` 映射层。该前提不能套用于已保留数据的工作区；finance 旧 UID 账号的
单实例手工迁移见 §10，通用旧账号升级兼容仍未实现。

## 1. 里程碑

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M0：把规则写进规范与文档标准 | R-001、R-002、R-004、R-005、R-010、R-011 | 已完成；2026-09-20 成文 |
| M1：逐 Module 盘点与文档补全 | R-006 | 已完成；2026-09-20，12 个在范围内的 Module 的中英文 README 与技术文档补齐，`module-iam-support` 增加匹配键列 |
| M2：主体标识符切换为 anchor | R-007—R-009、R-012、R-013 | 实施中；Casdoor r10 OIDC 与签名 SAML 协议、两 client 隔离已通过；LLNG r12 OIDC anchor 通过；Authentik 已过时，不纳入当前发布整改；LLNG SAML 待完成 |
| M3：改名复用身份的真实 E2E | R-003 | 实施中；Casdoor/LLNG + Nextcloud r11 同账号与原文件通过，其他 Module 和协议仍待完成 |

## 2. M0 检查表

- [x] 新增[目录身份键要求](../requirements/directory-identity-key.md),把"anchor 是唯一身份键、
      标签只用于登录/搜索/显示"从 `samba-ad-user-planning` §5 的枚举升级为可验收的规范条目。
- [x] [Module 文档生成标准](../../docs/developer/module-documentation.md) §3 增加《目录属性变更说明》
      必需章节(中英文),要求逐行回答七种目录侧变更,并单独写明匹配键与兜底路径、标注证据等级。
- [x] 同标准 §4 要求技术文档写清实现侧:身份存在哪张表/哪个字段、每次登录刷新什么、撤权经哪个
      接口、没有自动路径时技术阻碍是什么。
- [ ] [Samba AD 用户与权限规划](../../docs/architecture/samba-ad-user-planning.md) §5 的枚举改写为
      指向本要求的规范陈述。

## 3. M1 盘点范围与结论

逐个 Module 回答三件事,结论写进它自己的 README 与技术文档:

1. 它实际用什么键认人——OIDC `sub`、SAML `NameID`、LDAP UUID/anchor、用户名还是邮箱;
2. 这个键在目录改名后是否稳定,证据等级是 `已验证` 还是 `推断`;
3. 不稳定时的后果与兜底动作。

范围判据是 `module.yml` 声明 `iam` capability 或消费 `SAMBA_DC_*`。按此复核,**成文时的起点表漏了
四个 Module**:`llng`(IAM Provider)、`lam`、`samba_fs`、`ai_agent`。实际范围是下表的 12 个。
`samba_dc` 不在范围内——它是目录本身,不是消费侧。

### M1 检查表

- [x] 以 `module.yml` 为准复核范围,补齐起点表遗漏的 `llng`、`lam`、`samba_fs`、`ai_agent`。
- [x] 12 个 Module 的中英文 README 补《目录属性变更说明》:七行表 + 匹配键 + 兜底路径,逐行标注
      `已验证` / `推断` 并给出证据入口。
- [x] 12 个 Module 的中英文技术文档补实现侧小节:身份存在哪张表/哪个字段、每次登录刷新什么、
      撤权经哪个接口、有无对账/事件订阅路径、没有自动路径时技术阻碍是什么。
- [x] 每个 OIDC/SAML Consumer 给出 `R-013` 投影结论(见 §4 的对应检查项)。
- [x] [Module IAM / OIDC 支持清单](../../docs/reference/module-iam-support.md)与英文镜像补"匹配键"列。

### 盘点结论

下表与四条发现记录 2026-09-20 的起点快照；Casdoor r10 和 Nextcloud r11 的当前变化见 M2/M3，
不能把历史 NameID 来源或用户名回调当作当前实现。

| Module | 实际匹配键 | 改名是否稳定 | 证据等级 |
| --- | --- | --- | --- |
| `meshcentral` | **anchor 直接作为用户 id**(`user//~oidc:<anchor>`);LDAP 侧 `ldapUserKey` 同取 anchor | 是 | `已验证`(`server-authentik-oidc-login-e2e.sh`、`server-llng-oidc-login-e2e.sh` 各断言一次) |
| `nextcloud` | anchor 同时作为 `directory_uuid` 和新账号内部 UID | 是；anchor UID 保持不变 | `已验证`(同上两个脚本断言 `directory_uuid == anchor`) |
| `casdoor` | 消费侧 anchor(`externalId`);签发侧 OIDC `sub` = 不可变 User ID,**SAML `NameID` = 用户名** | 消费侧是;OIDC `sub` 是;**SAML NameID 否** | `已验证`(`server-casdoor-directory-authority-e2e.sh` 改名复用、`server-casdoor-oidc-e2e.sh` 一 anchor 一 `sub`、`server-casdoor-saml-e2e.sh` NameID 随改名变化) |
| `authentik` | 消费侧 anchor(`object_uniqueness_field` → `UserSourceConnection.identifier`);签发侧内部用户 UUID | 是,但签发的不是 anchor | `已验证`(`server-authentik-oidc-login-e2e.sh` 断言 `identifier == anchor`) |
| `samba_fs` | 对象 SID,经 `idmap backend = rid` 定成 UID/GID;NT ACL 存 SID | 是 | `已验证`(`smb.conf.envsubst` 的 idmap 与 `acl_xattr` 配置) |
| `lam` | **无持久键**,每次登录按 `sAMAccountName` 检索后 bind DN | 不适用 | `已验证`(`server-lam-admins-e2e.sh` 覆盖组、停用、撤销) |
| `oauth2_proxy` | **无持久键**,透传 `sub`;控制台取 `sha256(issuer‖sub)` 作 principal id | 随 Provider | `已验证`(`internal/consoleauth/job_owner_test.go`) |
| `vikunja` | OIDC `(issuer, sub)`,**上游不可配置** | 随 Provider | 用户名取自 `preferred_username`:`已验证`(`server-vikunja-oidc-e2e.sh` 查库断言);`sub` 稳定性:`推断` |
| `forgejo` | OIDC `sub`,存入 `login_name` | 随 Provider | `推断`(无探针,见 `forgejo-interop` §1 的纪律) |
| `netbird` | OIDC `sub`(`AuthUserIDClaim` **可配置**) | 随 Provider | `推断`(无身份类 E2E) |
| `ai_agent` | **Forgejo 用户名**(`agent_grant`/`agent_grant_deny`/`policy_override`/`audit_record` 四张表) | 依赖 Forgejo 冻结用户名这一 `推断` 性质 | `推断` |
| `llng` | **`whatToTrace` = 小写 `sAMAccountName`**;`sub` 与 SAML `NameID` 都由它派生 | **否** | `推断`(依据本仓的 `lmConf.json`/`llng-config.sh` 与上游回退行为,**未跑探针**) |

### 四条值得单独记住的发现

1. **`llng` 发出的主体标识符是标签。** 起点表没有列 `llng`,而它的 `sub` 与 `NameID` 都等于
   小写化的 `sAMAccountName`。这意味着在 LLNG 部署下,目录改名会让 `forgejo`、`vikunja`、
   `netbird` 各建出第二个账号,回收用户名则直接让新人继承旧人全部资产(fail-open)。M2 的
   Provider 能力核实必须包含 LLNG,不能只看 authentik 与 Casdoor。
2. **`casdoor` 的 SAML `NameID` 是用户名**,且已由 E2E 证实随改名变化。SAML Consumer 的稳定关联
   必须使用显式锚点属性——`nextcloud` 的 SAML 模式正是这样配的。
3. **起点表关于 `netbird` 的记载有误**:它**没有**请求 `anasIdentityAnchor` claim,注册的是
   `name`/`cn`/`sAMAccountName`/`email`。好消息是它的 `AuthUserIDClaim` 可配置,M2 反而好办。
4. **`meshcentral` 已经在跑 M2 的目标形态**:anchor 直接作为应用内用户 id,且 anchor 只出现在
   账号 id 与管理员视图里。它是 `DIRKEY-R-010` 的现成实证,也是 M2 的参照实现。

盘点只读不改实现。发现不符合 `DIRKEY-R-002` 的 Module(`llng`、`ai_agent`),按 `DIRKEY-R-004`
已把缺口、技术阻碍与后果写进文档,整改归 M2。

## 4. M2 切换主体标识符

### Casdoor 进展（2026-10-04）

- [x] 校验 Dockerfile 固定归档，在实际上游函数上验证六项配置边界：JWT-Custom 可覆盖 `sub`，
      但 UserInfo 与 Logout Token 仍取内部 ID，SAML 只取用户名/邮箱，缺锚点不会拒绝自定义签发。
- [x] 在测试夹具内验证统一主体标识符候选补丁：四种格式的签名 access/refresh token、UserInfo、
      签名 Logout Token、SAML 2.0 模板一致；缺锚点拒绝，恢复管理员 OIDC 不受影响。
- [x] Netbird 固定 0.76.1 已确认 `sub` 进入普通用户 PAT API URL；Casdoor 在发布 binding 和渲染应用前拒绝组合。
- [x] 将统一主体补丁接入 Dockerfile（0005），刷新/sid/定向撤权补丁同时接入（0006）；复验完整固定归档通过。
- [x] 同一 r10 候选通过签名 SAML 2.0 SP 协议、OIDC 真实刷新与两 client 隔离；协议 fixture 不计作 Nextcloud SAML 会话通过。
- [x] Nextcloud r11 统一 LDAP 内部 UID 与 OIDC `sub` 为 anchor，补齐 LDAP 搜索与登录过滤器，移除身份查询补丁；真实改名后同 UID、同 anchor 与原 DAV 文件通过。
- [x] 官方原样 user_oidc 8.11.0、正式 Nextcloud Dockerfile 的 amd64 构建及 Web/cron 启动通过；HTML/OCS 显示名称与 anchor UID 分离，改名/文件/定向撤权回归通过。其他 Provider、客户端与 ARM64 发布验收不计入本项。
- [x] 在同一候选部署完成真实 token/refresh grant、签名 assertion、Nextcloud 改名账号归属和 Casdoor 标签回收隔离 E2E；不计作 Nextcloud SAML 应用会话通过。

入口为 `test-env/scripts/test-casdoor-identity-source.sh`，结论见
[固定源码可行性核实](../../docs/research/casdoor-directory-subject.md)。两份生产补丁已接入 r10 Dockerfile；源码测试仍**不记为 `R-008` 的实机通过**。独立实机结果见
[2026-10-04 验收记录](../reviews/2026-10-04-casdoor-directory-identity-acceptance.md)。
2026-10-06：Casdoor r10 正式双架构构建、OIDC/真实 Nextcloud、轮换、恢复和生命周期验收通过，
已标为 `release`，见 [发布验收](https://github.com/anas-project/ANAS/blob/e9511188/modules/casdoor/dev-docs/plans/casdoor-iam.md)。
SAML 应用会话/SLO 仍待实现；其他 Provider、Consumer 和客户端的待办不因此变为完成。
产品尚未发版，无需迁移或兼容映射。

### Provider 范围调整（2026-10-05）

用户确认 Authentik 标记为过时。保留其历史核实记录，不要求继续实施 anchor 主体整改；现有实例不自动迁移或删除。当前发布整改聚焦 Casdoor，LLNG 已有验收结果继续保留。

### LLNG 进展（2026-10-05）

- [x] 在固定 `2.23.2-1` 源码核对 per-RP `oidcRPMetaDataOptionsUserIDAttr`；ID Token、UserInfo、refresh 与 Logout Token 使用同一主体来源，无需修改上游代码。
- [x] r12 的所有 OIDC RP 取 `anasIdentityAnchor`，准入规则拒绝缺失或空 anchor；登录、日志标签与显示名称保留原有目录属性。
- [x] 补齐仅监听 loopback 的配置 reload 入口；正式 Dockerfile amd64 构建和启动、跨容器访问拒绝通过。
- [x] 真实 Nextcloud r11 / 官方 user_oidc 8.11.0 登录、同 UID 与原文件改名复用、Portal 原 Cookie 撤销与另一用户隔离通过；签名主体与 refresh 链路通过。
- [x] 回收标签的新对象取得不同 anchor/UID/sub，原文件访问被拒；有效的缺 anchor SSO 反例及最终六项整体复验通过，退出码 0；原 Nextcloud Provider 已恢复。
- [x] Netbird 未批准的 anchor URL 投影在 calculate/render_env 拒绝；同步移除 LLNG 正向测试 fixture 中的 Netbird。
- [ ] SAML NameID 与真实应用会话验收列为待实现，不作为本轮主要协议。
- [ ] Samba AD 事件触发的既有会话撤销仍未实现；不能把 Portal 登出当作目录事件撤权。

证据见[LLNG r12 隔离实机验收](directory-identity-key.md)。
产品尚未发版，不实现旧账号迁移。M2/M3 仍是跨 Provider、跨 Consumer 的实施中里程碑。

### 跨 Provider 检查表

- [ ] **核实 Provider 能力**：当前范围为 Casdoor 与 LLNG；Authentik 已过时，以下其配置问题仅作历史记录。authentik 的 `sub_mode` 能否取到
      anchor 所在的属性(当前 anchor 落在 LDAP source 写入的 `attributes.ldap_uniq`,而 `sub_mode`
      是固定枚举);Casdoor 的 OIDC `sub` 与 **SAML `NameID`** 能否配成 `ExternalId`(M1 已证实
      NameID 当前是用户名,且该 Module 已有一个改 SAML 模板的受控补丁,可能说明这里也要补丁);
      LLNG 的 per-RP `oidcRPMetaDataOptionsUserIDAttr` 能否取到 `anasIdentityAnchor` 这个 exported
      var,以及 SAML NameID 来源能否独立于 `whatToTrace` 配置。必须在真实固定版本上验证,不得凭
      上游文档定稿。Casdoor 的源码能力边界已按上节核实，配置无法覆盖完整链路，受控候选补丁
      已通过源码与实机测试；LLNG OIDC 本轮也已核实，Authentik 不纳入当前整改，LLNG SAML 待实现。
- [ ] 当前支持的 Provider 可配时,按 `R-008` 把 `sub`/`NameID` 切成 anchor;任一家不可配时,按 `R-012` 在该
      Provider 的 Module 文档声明缺口,该部署下所有 Consumer 走 `R-004` 缺口路径。
- [ ] 切换前按 `R-013` 逐个 OIDC/SAML Consumer 验证主体标识符没有进入用户名、URL 标识符或
      文件路径，应用 R-010 的明确例外。**M1 已逐个给出结论并写进各 Module 技术文档,汇总如下**；
      `netbird` 仍需整改，Nextcloud 新 UID 配置的显示名与客户端体验仍需真实验证：

      | Consumer | 主体标识符是否被投影 | 结论证据 |
      | --- | --- | --- |
      | `oauth2_proxy`(→ ANAS 控制台) | 否。principal id 取 `sha256(issuer‖sub)`,原值只进内部绑定字段与审计 | `已验证`,`internal/consoleauth/job_owner_test.go` |
      | `nextcloud` | 是；用户已确认新部署内部 UID 和技术路径使用 anchor 的 R-010 例外。OIDC mapping 取 `sub`，LDAP 内部 UID 来源取 anchor | Casdoor / LLNG 新配置 `已验证`；Authentik 已过时；客户端待回归 |
      | `vikunja` | 否。用户名取 `preferred_username`,`sub` 只进内部 `subject` 列 | `已验证`,`server-vikunja-oidc-e2e.sh` 查库断言 `users.username` 等于目录用户名 |
      | `meshcentral` | 不适用。读显式 anchor claim,根本不读 `sub`;且已经是目标形态 | `已验证`,两个 Provider 的 OIDC E2E |
      | `forgejo` | 否。`sub` 进 `login_name`(内部字段),用户名取 `preferred_username` | `推断`,复核入口待加进 `forgejo-agent-api-probe.sh` |
      | `netbird` | **是,需先改或先确认**。`AuthUserIDClaim = "sub"` 使 `sub` 成为用户 id,出现在 `/api/users/{userId}` 与 Dashboard 用户管理视图 | `推断`,**M2 的唯一 `R-013` 待办** |

      验证**不得只在 LLNG 部署上跑**:M1 中 LLNG 的 `sub` 曾是用户名,任何投影会被掩盖成"看起来
      正常",必须至少覆盖 Casdoor。
- [ ] provider-neutral 契约声明主体标识符取自 anchor(`R-012`),Consumer 不读 Provider 私有配置。

**不做**:`sub ↔ anchor` 映射服务。它需要一个中立契约扩展、一条撤权时在线的查询路径和每个
Provider 各自的适配器,用更多零件换同一个结果;只有在 M2 第一项证明主体标识符确实不可配置时
才重新评估。

## 5. M3 边界

M3 只验收一件事——**目录里改个名,应用里还是同一个人**,覆盖至少一个 OIDC Consumer 与一个
LDAP Consumer。

2026-10-05：全新部署统一 anchor UID 的 Casdoor + Nextcloud 隔离实机验收通过，
不再需要身份查询补丁；官方 `user_oidc 8.11.0` 替代退出补丁的实机验收独立记录。
用户确认允许 Nextcloud anchor UID 出现在技术路径，登录名与显示名继续使用人类可读属性。
LLNG r12 的 OIDC/Nextcloud 组合也已通过改名复用与标签回收隔离；
Authentik 已过时，不纳入当前发布整改；客户端体验、独立 LDAP 登录和全部 Module 的改名验收未完成，不把局部通过
汇总为 `DIRKEY-R-003` 全局完成。

## 6. E2E 验收用例

本节是待实现用例的规范来源。脚本写出来之后,每条搬进
`test-env/cases/directory-identity-key/cases.yml` 并登记 `requirement_scope`——正式用例目录不接受
"待实现"状态(`status` 只有 `active`/`retired`,且 active 用例的实现文件必须已存在),所以在那之前
用例留在这里。

每条用例的断言都必须落在**最终结果**上:同一个应用账号 id、资产归属未变、请求被拒。只断言
"同步 API 已调用"、"claim 里有 anchor"或 HTTP 302 都不算。

### DIRKEY-T-001 改名后复用身份(`R-003`)

| 项 | 内容 |
| --- | --- |
| 级别 | e2e |
| 脚本 | 待新增 `test-env/scripts/server-directory-rename-identity-e2e.sh` |
| 环境 | Samba AD + 一个 IAM Provider + 一个 OIDC Consumer 与一个 LDAP Consumer |
| 前置 | 目标用户已在两个 Consumer 中各登录一次并留下可识别资产(仓库/任务/文件) |
| 步骤 | 记录两侧的应用账号 id 与资产归属 → 在 AD 改 `sAMAccountName` → 等待或触发同步 → 再次登录两侧 |
| 断言 | 两侧的应用账号 id **不变**;资产仍属于该账号;没有新建第二个账号;应用内用户名的变化(跟随/冻结)与该 Module 文档《目录属性变更说明》里写的一致 |
| 反例 | 改名后若出现第二个账号,或原账号资产变为孤儿,必须失败 |
| 清理 | 改回原 `sAMAccountName`,删除测试用户与资产 |

**"与文档一致"是这条用例的重点**:用户名是跟着改还是冻结,两种都可能合规,但文档写的那个必须是
真的。这条同时验收 `DIRKEY-R-011` 的证据等级从 `推断` 升为 `已验证`。

### DIRKEY-T-002 LDAP source 的唯一性字段是 anchor(`R-007`)

| 项 | 内容 |
| --- | --- |
| 级别 | e2e |
| 脚本 | 待新增 `test-env/scripts/server-directory-identity-key-e2e.sh` |
| 环境 | Samba AD + LLNG、Samba AD + Casdoor 各一轮 |
| 步骤 | 读取 Provider 侧实际生效的 LDAP source 配置 → 比对 `SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE` |
| 断言 | 唯一性字段等于 anchor 属性名;**不是** `sAMAccountName`、DN 或 `mail` |
| 反例 | 把唯一性字段改成 `sAMAccountName` 后重新调和,断言调和拒绝或告警,不得静默接受 |

### DIRKEY-T-003 主体标识符的值就是 anchor(`R-008`)

| 项 | 内容 |
| --- | --- |
| 级别 | e2e |
| 脚本 | 同 `DIRKEY-T-002` |
| 步骤 | 完成一次真实 OIDC 登录,取出 ID Token 的 `sub`(SAML 取 `NameID`)→ 从目录读同一对象的 `anasIdentityAnchor` |
| 断言 | 两个值**逐字节相等**;不是 Provider 内部 id、用户名或邮箱;改名后再取一次仍相等 |
| 反例 | Provider 配置为内部 id 时断言失败——这条用例存在的意义就是挡住"看起来也很稳定"的替代实现 |

这条用例是 M2 的验收核心。它无法在 Provider 侧能力核实(§4 第一项)完成前通过。

### DIRKEY-T-004 主体标识符不进入展示层(`R-013`)

| 项 | 内容 |
| --- | --- |
| 级别 | e2e |
| 脚本 | 同 `DIRKEY-T-002`,逐 Consumer 循环 |
| 步骤 | 每个 OIDC/SAML Consumer 各登录一次 → 抓取应用内用户名、个人主页 URL、API 路径、以及该应用为用户创建的文件/目录路径 |
| 断言 | 除 R-010 明确允许的 Nextcloud 内部 UID、技术路径和内部存储目录外，anchor 不得出现在登录名、显示名或其他未获例外允许的位置；Nextcloud 另验证 UID 等于 anchor、改名后文件保留 |
| 反例 | 已知高风险形态:把主体标识符直接当成应用内用户 id 的应用。命中任何一个,该 Consumer 必须先整改,不得以"多数 Consumer 没问题"放行 |

### DIRKEY-T-005 标识符回收再分配必须 fail closed(`R-001`,同时覆盖 `R-002`)

| 项 | 内容 |
| --- | --- |
| 级别 | e2e |
| 脚本 | 待新增 `test-env/scripts/server-directory-identifier-reuse-e2e.sh` |
| 环境 | 同 `DIRKEY-T-001` |
| 前置 | 用户 A 已在各 Consumer 建号并留下资产 |
| 步骤 | 删除 A(或停用并移出准入组)→ 新建用户 B,把 A 原来的 `sAMAccountName` 与 `mail` 赋给 B(anchor 必然不同)→ B 登录每个 Consumer |
| 断言 | B **不得**进入 A 的应用账号,不得看到 A 的任何资产;要么建出全新账号,要么因唯一性冲突拒绝建号 |
| 反例 | 这条用例本身就是故障注入:任何一个 Consumer 让 B 接管 A 的账号即为严重失败 |
| 清理 | 删除 B 与两侧账号、资产 |

这是整份要求里唯一会造成**权限被他人继承**的失败模式,因此必须独立成例,不能并进 `DIRKEY-T-001`。

### DIRKEY-T-006 anchor 不可得时 fail closed(`R-009`,单元级)

| 项 | 内容 |
| --- | --- |
| 级别 | 单元 |
| 入口 | Casdoor 候选：`test-env/scripts/test-casdoor-identity-source.sh`；其他 Provider 待新增 |
| 步骤 | 构造一个明确请求 anchor claim 的 Consumer,让 Provider 侧取不到 anchor(目录对象缺该属性) |
| 断言 | 调和或登录**拒绝**,并给出可诊断错误;不得静默降级成 `sAMAccountName` 或邮箱 |

### 执行记录

| 需求 ID | 脚本 | 用例 | 日期 | 结果 |
| --- | --- | --- | --- | --- |
| R-003 | 待新增 `test-env/scripts/server-directory-rename-identity-e2e.sh` | DIRKEY-T-001 | — | 待执行 |
| R-007 | 待新增 `test-env/scripts/server-directory-identity-key-e2e.sh` | DIRKEY-T-002 | — | 待执行 |
| R-008 | 同上 | DIRKEY-T-003 | — | 待执行 |
| R-013 | 同上 | DIRKEY-T-004 | — | 待执行 |
| R-001 | 待新增 `test-env/scripts/server-directory-identifier-reuse-e2e.sh` | DIRKEY-T-005；同时覆盖 R-002 | — | 待执行 |

## 7. 文档同步

| 文档 | 需要的变更 | 状态 |
| --- | --- | --- |
| [Module 文档生成标准](../../docs/developer/module-documentation.md)与英文镜像 | 《目录属性变更说明》必需章节与技术文档实现侧要求 | 已完成（2026-09-20） |
| [Samba AD 用户与权限规划](../../docs/architecture/samba-ad-user-planning.md) §5 | 把"哪些系统用 anchor"的枚举改写为指向本要求的规范陈述 | 未开始 |
| 各 Module 的 README 与技术文档（中英文） | 按新章节补全匹配键与目录变更行为 | 已完成（2026-09-20）；12 个在范围内的 Module 各四份文档 |
| [Module IAM / OIDC 支持清单](../../docs/reference/module-iam-support.md)与英文镜像 | 盘点结论出来后补一列"匹配键" | 已完成（2026-09-20）；Provider 分消费侧/签发侧两项 |

## 8. 当前阻塞

- Authentik 已标记为过时，不再作为当前发布整改的阻塞项；Casdoor r10 与 LLNG r12 的 OIDC anchor 已完成本轮真实协议及 Nextcloud 账号归属验证。LLNG SAML NameID 待实现。
- `netbird` 固定源码已验证主体标识符进入普通用户 PAT API URL，违反 `R-013`；Casdoor 与 LLNG 均已拒绝该组合。恢复支持需要先改变 NetBird 的用户 URL 设计。

### 2026-12-02 NetBird 固定版本的公开标识边界

在 nans 对 Management `v0.76.1` 及 Dashboard `v2.90.9` 的固定源码复核。后端以 `User.Id` 为持久主键，并通过当前用户、用户列表及设备归属字段将它用于 HTTP API。Dashboard 使用返回的 ID 构造个人令牌和用户操作 URL，也用它和设备的 `user_id` 关联。增加个人令牌的别名路由只覆盖其中一条路径，尚不能关闭 DIRKEY-R-010/013。

候选方案是在现有 NetBird 数据库中加入独立的公开用户 ID，由 HTTP API 使用公开 ID，认证和归属检查沿用目录锚点。此方案涉及数据库迁移、多组 API 及双用户隔离验收，复杂度高。用户决定暂缓 NetBird，继续其他验收。Casdoor 和 LLNG 的注册限制继续生效，完整 `modules-app` 往返仍缺 NetBird 的验收证据。

公开源码归档位于 nans 的 `/srv/anas-release-test-nans-1113/private/resume-1202b/netbird-projection-review/`。Management 归档 SHA-256 为 `5c6fd84e19e751f1450aa9110b7819c89f7d6ed3ce3768f50379755df37c49c9`，Dashboard 为 `1af82fd2f2fba5ed22cdaf93f157427542819318882996d703bd712b5dd48472`。
- `forgejo`、`vikunja` 等其他 Consumer 的主体稳定性及账号归属仍需实机验证；LLNG 已有独立协议与 Nextcloud 探针，不再属于未核实链路。
- M3 的 Casdoor / LLNG + Nextcloud 改名及标签回收已通过；其他 Provider、Consumer、桌面/移动客户端仍待完成。
- LLNG 的 Samba AD 事件监听与实时会话撤销待实现；现有会话可能保留旧目录属性。


## 9. 已执行的局部验收与未完成范围

| 日期与候选 | 对应需求 | 验收结果与限制 |
| --- | --- | --- |
| 2026-10-05，LLNG 2.23.2-r12 正式 Linux/amd64 镜像 | DIRKEY-R-001/002/003/007/008/009/012/013 的 LLNG OIDC 与 Nextcloud 子集 | 六项真实断言通过：首次登录、签名主体/UserInfo/refresh、Portal 注销、改名原账号和文件、标签回收新身份隔离、缺 anchor 拒绝；Provider 配置恢复、测试账号清理 |
| 2026-10-05，Nextcloud 34.0.2-r11 + 官方原样 user_oidc 8.11.0 | DIRKEY-R-003/010/013 的 Nextcloud 子集 | 正式 amd64 构建/启动、插件完整性、anchor 内部 UID、可读姓名、改名同 UID/原文件、组撤权后 Cookie 失效和无关用户保留通过 |

以上仅是明确子集验收成功，M2/M3 的全 Provider × Consumer × 协议矩阵仍未完成。LLNG 保持 developing，SAML NameID、目录事件实时撤权、全新 workspace apply、ARM64、历史升级与全 Consumer 未验收。Nextcloud 保持 developing，桌面/移动客户端、ARM64 和完整升级/编辑矩阵未验收；不能把身份子集通过当作整个 Module 发布通过。

LLNG 镜像摘要：`2df0357521b47b31a9df85bfb218c17fe71225e1deee05fea73cd93643b9d950`。Nextcloud 镜像摘要：`89bb0c1f8f896444cedd386998971ed4ba952504e3ea3b568263583b9d3e4593`；官方 user_oidc 归档 SHA-256：`887920504c2f0e0d055abd66225ee7b66d756f50fe5a3739779d6b2ce108633f`。

执行入口为 `test-env/scripts/server-llng-nextcloud-identity-e2e.py` 与 `server-casdoor-nextcloud-identity-e2e.py`。远端材料保留于 finance `/home/whl/anas-casdoor-test-20261003/`（LLNG 位于 `llng-anchor/`）。本地原报告与脱敏 evidence、源码/夹具摘要已迁入 Git 忽略的 `test-env/reports/2026-10-07-review-consolidation/`；这是本机副本，未发布共享归档。完整材料可按本地 manifest 逐文件校验。

下一步：完成现有矩阵的其他 Consumer 和协议；新增验收条件先确认再更新需求，既有未通过项继续修复。

## 10. 2026-10-23 finance 旧 admin 的一次性手工迁移

后续主机操作方法见[Nextcloud 旧 LDAP UID 迁移手册](../../docs/operations/runbooks/nextcloud-legacy-uid-migration.md)。
每台目标机重新进行只读预检，历史脚本中的 UUID、存储编号、文件 ID、路径和行数不作为默认值。

### 范围与基线

用户明确确认迁移 finance 的旧 `admin` 到目录 anchor，保留数据和权限，并接受短暂维护、
备份与失败恢复的高复杂度操作。本次是已部署实例的运维修复，没有实现通用迁移器、
更换 IAM Provider、修改 OIDC 插件或增加兼容登录入口。

故障账号在 Nextcloud 的旧内部 UID 为 `admin`，而目录 anchor 与 Casdoor ExternalId 均为
`e06acc02-a557-47ec-94e8-0afa3afc6099`。`9fc699cb` 将 Nextcloud 的 OIDC UID 来源从
`preferred_username` 改为 `sub`，同时改变新 LDAP 账号的 UID 来源；配置更新不会改写既有
`owncloud_name`。实机复现为 LDAP 可以把 anchor 解析成 `admin`，但 OIDC 继续以 anchor
直接查内部 UID，得到空账号。此前全新部署与改名测试不覆盖这一旧 UID 升级场景。

操作目标是 `/home/whl/anas-finance`，仅处理其 Nextcloud 数据。运行制品为 Nextcloud
`34.0.2`、`user_oidc 8.11.0`，镜像 ID 为
`sha256:e9bb49d4defe7dabb41d72a886b1ec039f844fce5da028f5ebddc9a88878b5e0`。

### 已执行与验证结果

- 在维护模式、cron 停止后备份整个 Nextcloud 数据库、配置、原用户目录、头像与 Office
  用户配置；事务回滚演练通过后提交 UID 引用调整，并重命名三个对应目录。
- 保留 home storage 编号 `3`、原文件 ID 与 `files` 根目录 ID `117`。用户目录的 68 个文件，
  共 `64,951,245` 字节，以及 6 个头像文件、1 个 Office 配置文件，其内容 SHA-256、
  属主、属组、权限、大小和修改时间在最终核验中全部一致。
- home storage 的完整 `oc_filecache` 行摘要在提交前后及最终 HTTP 验证后均为
  `adec599a09f166b2ba92eeea1b1ce72908ed92fe7a3c29a43edb376dbeb5448e`。
  其他 LDAP 用户映射和组身份在事务内分别核验未变，没有把名为 `admin` 的组当作用户改名。
- 账号、偏好、活动中的用户引用、通知、回收站、挂载、圈子、LDAP 组成员、两步认证记录、
  日历和通讯录 principal 随 UID 调整；仅该用户的系统联系人通过原生 DAV API 更新。
- 正常模式下，OIDC subject 的 LDAP 解析和用户查找均返回目标 UID；账号仍启用，
  显示名为 `Administrator`，组为 `Admins`，原生 `isAdmin` 为 true。邮箱、配额、
  首次使用时间及已用容量与操作前一致，目录登录名仍为 `admin`。
- 使用临时应用凭据实测 OCS 用户 API 200、原文件 GET 200 且内容摘要匹配，WebDAV、
  CalDAV、CardDAV 均 207；原有两个个人日历和一个个人通讯录的 URI 全部可访问。
  通讯录列表另含系统虚拟集合，没有将其计作新增个人数据；临时凭据均已撤销。
- 重启后的 Nextcloud healthy、维护模式关闭、cron 恢复运行；主机 loopback 连接使用
  系统信任根验证 TLS，`/status.php` 为 200，`/login` 为 302 到原 OIDC provider 1。
  本次没有验证公网转发链路。

| 相关需求 ID | 本次结果与限制 |
| --- | --- |
| `DIRKEY-R-013` | 已验证当前实例内部 UID 等于 anchor、显示名保持可读、原文件及 DAV 集合保留；本次不包含目录改名和桌面/移动客户端验收，不扩大既有通过范围 |
| `DIRKEY-R-003` | 已消除本实例旧 UID 与 OIDC subject 的不一致；未重跑目录改名与标签回收，不计为新增的完整 R-003 验收 |
| `DIRKEY-R-008` | 保留原 Provider 与 `mapping-uid=sub` 配置；未重跑签发协议和当前用户密码的浏览器 SSO，不新增该项协议验收结论 |

### 证据、重试与下一步

备份和执行证据保存在 finance 的 root 私有目录
`/home/whl/anas-finance-runtime/manual-nextcloud-admin-uid-20261023`（目录 0700、文件 0600）。
其中包含 `final-summary.json`、前后文件清单、`applied.json`、原生及 HTTP 验证结果、
最终脚本、恢复说明和制品校验清单。它是服务器同机恢复副本，没有宣称异地备份或恢复演练通过。

| 备份制品 | SHA-256 |
| --- | --- |
| `nextcloud-before.dump` | `b88bbbba7dd7eaa1cfd222c2db7c9c17f88d3b0da99f62c50a9d6d7b22d041fe` |
| `admin-files-and-config-before.tgz` | `6b9b4c941951043dbc7ef8cd65949747c6246301bc8b019921895d7847ae0412` |
| `file-manifests-before.json` | `6b1b3d1c18b05f95f648be7300f9d235eda8039c8706949b4ac31b24a69283f5` |

初次事务演练在挂载路径哈希守卫处回滚，按运行版本改为 `xxh128` 后通过，文件缓存路径仍按
原生 `md5` 处理。维护模式下的初次控制台核验因 LDAP backend 未加载而未通过；正常模式
复验通过。重启的初次 90 秒观察窗口到期后，同一启动继续完成并恢复健康。两次 HTTP 验证
重试分别修正原生命令的 72 字符凭据解析和系统虚拟通讯录计数，三次临时凭据均已清理；
这些结果保存在 `retry-notes.json` 与 `http-verification-attempt-*.json`，没有改写为首次即通过。

当前 admin 密码没有用于浏览器登录验证，服务端身份关联及应用 HTTP 访问通过不能替代完整
浏览器 SSO。下一步：用户从门户以 `admin` 重新登录 Nextcloud，完成该项实用复验；本计划的
跨 Provider、Consumer、协议及升级矩阵仍保持实施中。

## 11. 2026-10-23 ln 旧 UID 迁移只读预检

用户提供 `whl@ln.hlong.wang:2200` 后，已定位工作区 `/data/anas`。发现该机仍使用旧版
LLNG，且有 9 个旧 UID 的 LDAP 映射，范围与 finance 单账号修复不同。说明全账号迁移及
认证配置联动的高复杂度后，用户明确选择“只做预检，暂不变更”。因此本次没有迁移、
进入维护、停止 cron、重启容器、修改配置或签发临时凭据；没有安排后续自动执行。

### 当前基线与结论

- Nextcloud 为 `34.0.2`、镜像 `34.0.2-r7`，镜像 ID 为
  `sha256:cae8cadea77988b3a3bdec7cb81ca60622ab5c575b08fc7a6058f32a88cae0df`；
  `user_oidc` 为 `8.10.1`，不同于 finance 已验证的 `8.11.0`。
- IAM 为 LLNG `2.23.2-r9`，镜像 ID 为
  `sha256:efc7aa27b499d37e145efc98c901f170b4a2184055b842e26380d337e8f257b7`。
  当前 Nextcloud RP 没有显式配置 `oidcRPMetaDataOptionsUserIDAttr`，
  `whatToTrace=_whatToTrace` 的宏仍按登录标签派生；这是配置事实，未签发实际 token 验证 `sub`。
- Nextcloud LDAP 的 `ldap_expert_username_attr=sAMAccountName`，目录 UUID 属性已取
  `anasIdentityAnchor`；OIDC `mappingUid=preferred_username`，LLNG 对应 claim 来自
  `sAMAccountName`。现有用户名 UID 与该登录配置对应，没有观察到 finance 的
  “已切到 anchor 登录、内部 UID 仍是旧用户名”这一配置组合；不能据此宣称浏览器登录已通过。
- 9 个映射的 anchor 均与当前 Samba 同名对象一致，对象均启用。没有发现目标 UUID 与
  现有 LDAP UID、本地 UID、home storage 或用户根目录冲突。`admin` 的 anchor 为
  `f4ed3e30-a6f1-424b-9782-16a4c342a8e5`，当前 home storage 编号为 `3`。
- 4 个 LDAP 账号已有 home storage，各有 2 个日历及 1 个个人通讯录。`admin`、
  `tianfeng`、`wangdanyi` 的文件缓存容量分别为 `65,539,400`、`64,942,006`、
  `70,401,582` 字节；`wanghailong` 为 `222,581,440,109` 字节（约 207 GiB），
  home storage 编号 `5`，包含 `53,029` 条文件缓存记录。其余 5 个映射没有 home storage。
  这些数字来自现有数据库缓存，没有扫描全部文件或校验内容摘要。
- 当前文件缓存的加密标志均为零，未启用服务端文件加密；存在 1 条用户直接共享，
  `share_external` 为空。额外发现 Talk 的 `actor_id` 及房间 `object_id` 引用旧 `admin`，
  包含 `note_to_self` 和 `sample` 类型，不能套用 finance 的单账号引用清单或全局替换文本。
- 预检结束时 Nextcloud 与 LLNG healthy、cron 运行，Nextcloud 维护模式关闭。
  用户选择只读预检后，没有开展完整插件引用迁移设计、数据库备份、恢复演练、
  大文件内容校验或浏览器 SSO；不新增 `DIRKEY-R-003`、`R-008`、`R-013` 的验收通过结论。

### 证据与下一步

脱敏预检 JSON 仅保存在操作者本机
`/private/tmp/anas-ln-nextcloud-preflight-20261023/`（目录 0700、文件 0600），
这是临时证据副本，不是服务器恢复材料或共享持久归档：

| 文件 | SHA-256 |
| --- | --- |
| `preflight.json` | `bdad01b2f534e9ae4321890a0064c9dbb03b548fdcb01f20682b7d9cebc93816` |
| `auth-config.json` | `51a91bc7ab76f6177fd9e8346cbf3c6ab5ac9eeeec5a7cb0bf06f177993eb24c` |

配置读取接口第一次返回 UID 映射默认值，随后直接只读查询 `oc_appconfig`，确认实际值为
`preferred_username`，证据保留实际来源。下一步维持服务器现状；若用户以后重启迁移任务，
先确认账号范围和维护窗口，复核全部受影响账号及 Talk 等插件引用，并按实际数据量准备
一致备份与恢复方案。未经新指示，不执行升级或身份配置切换。

## 2026-12-02 Authelia OIDC 候选

DIRKEY-R-008 的隔离对照验证了原版、新用户补丁和官方 CLI 预设映射三种路径。候选签名令牌和 UserInfo 的公共主体与单独读取的 Samba 二进制、文本锚点一致。Forgejo 同 issuer 下的原账号及私有仓库经 AD 改名保持归属。DIRKEY-R-010、R-013 仍有迁移限制：原版先前把锚点写入仓库 URL 的账号会保留原路径；补丁下新注册的 Forgejo 用户使用 AD 登录名。测试范围、制品与证据定位见[Authelia 计划](https://github.com/anas-project/ANAS/blob/e9511188/modules/authelia/dev-docs/plans/authelia-oidc.md)。
