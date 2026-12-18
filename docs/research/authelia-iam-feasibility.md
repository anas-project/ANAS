---
created: 2026-12-04
updated: 2026-12-04
evidence_as_of: 2026-12-04
---

# Authelia 作为 ANAS IAM Module 的可行性

结论：Authelia 可以接入 ANAS 作为 **仅 OIDC 的 IAM Provider，用于开发和受限部署**；按[新 IAM Provider 准入要求](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/iam-provider.md)，**目前不能达到发布质量**。登录、目录认证、应用准入和身份主体这些部分可以满足；登出通知、目录事件撤权和 SAML 是上游固定版缺少的能力，ANAS 侧无法用配置补齐。上游 v4.40.0 计划带来应用发起登出和后台登出，但只在用户显式登出时通知应用，目录撤权仍需 ANAS 另行补齐，见[上游规划](#上游规划)。

本报告重新从源码、要求文档和上游现状核对，不沿用 2026-12-02 版结论。执行结果以[实施计划](https://github.com/anas-project/ANAS/blob/e9511188/modules/authelia/dev-docs/plans/authelia-oidc.md)为准。

## 核对基线

| 项 | 值 |
| --- | --- |
| 上游版本 | v4.39.28，2026-12-04 仍为 GitHub 最新稳定版，未见 4.40.x |
| ANAS Module | `modules/authelia` 4.39.28-r1，`status: developing`，只声明 `iam` 的 `oidc` 接口 |
| 本地补丁 | `public-subject.patch`（`sub` 取目录锚点）、`client-claims.patch`（按客户端投影 claim） |
| 核对范围 | `modules/authelia/hook/main.go`、Compose、Dockerfile；各应用 Module 的 IAM 注册代码；IAM、目录身份键、目录事件、双向登出要求 |

## 按准入要求逐项判断

“满足”指代码路径已实现且计划中有真实环境证据；“代码已实现”指有代码但缺对应 E2E。

| 要求 | 判断 | 依据 |
| --- | --- | --- |
| Samba AD 为唯一来源，本地账号不作业务身份 | 满足 | 只用 LDAP 后端；关闭改密、找回密码；无自注册或社交登录 |
| LDAPS + 只读 bind + 证书校验 | 满足 | Hook 拒绝非 `ldaps://` 地址，挂载 ANAS 信任链 |
| 停用账号先于授权被拒 | 代码已实现 | `users_filter` 包含 `SAMBA_DC_USER_ENABLED_FILTER`；停用用户的真实 E2E 未在计划中记录 |
| 嵌套组 | 满足 | `groups_filter` 用 AD 递归匹配规则 `1.2.840.113556.1.4.1941`；计划中 `ROLE_staff → APP_forgejo` 通过 |
| 允许组 `APP_<app> OR APP_all OR Admins` | 满足 | 每个客户端生成独立授权策略，多组为“任一即可”；无允许组用户被拒已验证 |
| DIRKEY-R-007/R-008：`sub` 等于 `anasIdentityAnchor` | 依赖本地补丁满足 | 原版 `sub` 是 Authelia 自己生成的随机 UUID，与锚点不同（已复现）。补丁版新用户、预置映射用户、改名前后均通过；冲突映射拒绝授权 |
| `preferred_username=sAMAccountName`、`email=mail`、`groups` 为数组 | 依赖本地补丁满足 | 原版只能把规范用户名（此处为锚点）发成 `preferred_username`；第二份补丁按客户端改为 AD 登录名并投影 groups |
| DIRKEY-R-010：锚点不出现在登录名、URL、路径 | 部分 | 新 Forgejo 用户用 AD 登录名；原版下已建的锚点路径会保留。NetBird 会把主体放进 URL，Hook 直接拒绝 |
| 签名密钥持久化、公钥发布 | 满足 | RSA 3072 存 Module secret store，JWKS 发布 |
| 密钥轮换 | 未实现 | 上游 `jwks` 支持多把密钥，但 Hook 只渲染一把，无轮换流程 |
| DIRSYNC-R-001：订阅 Samba 目录事件 | **不满足** | Authelia 无事件订阅机制，只在登录时查 LDAP，并按 `refresh_interval`（默认 5 分钟）刷新自身会话里的组、邮箱和显示名 |
| DIRSYNC-R-013：失去准入后已有应用会话失效 | **不满足（已复现）** | 移出准入组后新登录被拒，但旧 Forgejo Cookie 两分钟后仍能读私库。Authelia 不能向应用发登出通知 |
| OIDC 后台登出（Back-Channel Logout） | **不满足，固定版缺失** | 固定版支持表：Back-Channel、Front-Channel、RP-Initiated Logout、Session Management 均为 None；discovery 无 `end_session_endpoint`。上游 PR 待合并，见下文 |
| SAML IdP | 不提供 | 上游开发中，无目标版本，见下文。Runner 只允许 Authelia 占 OIDC 槽位，SAML 须另选 Casdoor 或 LLNG |
| 备份恢复后锚点映射不变 | 未验证 | 文档要求备份 SQLite 与密钥；恢复 E2E 未执行 |
| 审计 | 部分 | 认证失败与策略拒绝写入 Authelia 日志；客户端配置变更只体现在渲染文件摘要，未做专门审计 |
| 多架构制品 | 部分 | amd64/arm64 离线包已构建，只在 amd64 运行 |

## 现有 OIDC 应用能否接到 Authelia

按当前各 Module 的注册代码与 Authelia Hook 的拒绝规则判断（静态核对，未逐个实测）：

| 结果 | 应用 | 原因 |
| --- | --- | --- |
| 可注册，已实测 | forgejo | 登录、准入、改名连续性通过；Hook 提示无法收到登出通知 |
| 可注册，未实测 | bookkeeping、meshcentral、nextcloud、oauth2_proxy、vikunja | 声明的登出回调会被忽略并给出警告；meshcentral、oauth2_proxy 的会话撤销事件（CAEP）只在 Provider 支持时才声明 |
| 被拒绝 | gopeed、immich | 固定声明 CAEP `session-revoked`，Authelia 不支持；immich 还要求 `anasRole` claim，Hook 无此映射 |
| 被拒绝 | mail、user_portal | 需要独立的“再认证”客户端（`REAUTHENTICATION_CLIENT_ID`），Authelia 不支持 |
| 被拒绝 | netbird | 把主体投影进用户 API URL，违反 DIRKEY-R-013 |

因此 Authelia 与 Casdoor/LLNG 不能互换：选它作为 OIDC Provider 时，上表被拒绝的 5 个应用无法启用。

## 补齐缺口的选项

| 缺口 | 选项 | 评估 |
| --- | --- | --- |
| `sub` 取锚点 | A. 维护本地补丁；B. 只用官方 CLI `authelia storage user identifiers add/import` 为每个用户预置映射 | A 已实现；B 需在每个新用户首次登录前写入映射，要额外跟随目录事件，时序复杂。上游 #11091 以 not planned 关闭，相近需求官方指向 CLI。较窄的 LDAP UUID 选项尚未提交给上游 |
| 登出与撤权 | A. 升级到 4.40 使用上游后台登出；B. 在 A 之上补目录事件撤权；C. ANAS 绕过 Provider，直接调用各应用的撤销接口 | A 覆盖用户显式登出，PR 待合并；B 见[后台登出的复杂度](#后台登出的复杂度)；C 等于在 Provider 外重建会话跟踪，需要知道每个应用的会话与 `sid` 关联，复杂度高，不建议 |
| 缩短残留窗口 | 降低 `refresh_interval`、缩短 token 有效期 | 只影响 Authelia 自身会话和新签发 token，不撤销应用已建立的会话，不能满足 DIRSYNC-R-013 |
| SAML | 与 Casdoor/LLNG 分协议组合 | Runner 已支持且已测；代价是两个 Provider 各自的会话与运维 |

## 上游规划

核对时间 2026-12-04。来源为上游路线图、GitHub issue/PR 及 PR 代码。路线图把下列 OIDC 项都写成“未开始”，但 GitHub 上已有维护者的 PR，以 PR 为准。

| 能力 | 上游状态 | 对 ANAS 的作用 |
| --- | --- | --- |
| 应用发起登出（RP-Initiated Logout） | [authelia/authelia#13809](https://github.com/authelia/authelia/pull/13809)，维护者提交，里程碑 v4.40.0，等待审阅，约 9,100 行新增。增加 `end_session_endpoint`、`post_logout_redirect_uris`、ID Token 的 `sid`，会话结束时撤销在线 refresh token | 满足“应用内登出后结束中央会话” |
| 后台登出（Back-Channel Logout） | [authelia/authelia#13134](https://github.com/authelia/authelia/pull/13134)，叠在 #13809 之上，里程碑 v4.40.0，等待审阅，约 3,400 行新增。登记 `backchannel_logout_uri`，签名 Logout Token 后台投递，失败重试至 token 过期（默认 24 小时） | 用户从 Authelia 门户登出、或经任一应用发起登出时，通知其余应用 |
| Front-Channel Logout、Session Management | 路线图 Beta 9，未开始，未见 PR | 无 |
| 目录变化后撤销已有会话 | 未见规划；路线图仅把“用户登出或过期时撤销 token”列为可能项 | 见下文缺口 |
| SAML IdP | [authelia/authelia#493](https://github.com/authelia/authelia/issues/493) 开放，无里程碑。维护者 2026-11-22 称已 fork 一个 Go SAML 库并修复大部分问题，计划在 4.40 打 tag 后推送集成代码 | 最早在 4.40 之后，版本未定 |

v4.40.0 里程碑 12 月 4 日为 65 项关闭、28 项未关闭，无截止日期。

### 4.40 落地后仍缺的部分

按 #13134 的代码，只有两个入口会排队发送 Logout Token：Authelia 自身登出接口和 `end_session_endpoint`。会话因过期或闲置被回收时，后台任务（每 5 分钟检查一次）只撤销在线 refresh token，不通知应用。上游也没有“按用户结束会话”的管理接口或 CLI。

因此，把用户停用或移出准入组后，Authelia 只在该用户下次访问 Authelia 时拒绝；用户留在应用里的会话不会收到通知。DIRSYNC-R-013 和 IAM 准入要求中“管理员无浏览器删除 IAM session”这两项仍不满足。

## 后台登出的复杂度

| 做法 | 复杂度 | 说明 |
| --- | --- | --- |
| ANAS 自己在 4.39 上实现后台登出 | 高，不建议 | 需要会话与 `sid` 关联、存储迁移、任务队列、签名、重试和发现元数据，上游两个 PR 合计约 12,500 行新增 |
| 等 4.40，接入用户登出触发的后台登出 | 低到中 | Hook 改为登记 `backchannel_logout_uri` 和 `post_logout_redirect_uris`，去掉当前的登出警告；两份本地补丁要按 4.40 重做；逐个应用做登出 E2E。会话结束后新签发的 `sub` 取自同一主体函数，本地补丁下即为锚点 |
| 在 4.40 上补目录事件撤权 | 中到高 | 需要两部分：一是本地补丁，让过期或被删除的会话也排队发送 Logout Token（改动集中在会话回收任务）；二是一个新组件，读取 Samba 目录事件，找到受影响用户的 Authelia 会话并删除。上游没有按用户删会话的接口，要么自己加接口（补丁变大），要么改用 Redis 会话存储并由外部组件按用户删键（新增依赖，且 Redis 中能否按用户定位会话尚未核实）。按仓库规则，这部分实施前需用户确认设计 |

## `sub` 取 LDAP 属性的上游 PR

上游目前没有这样的 PR，任何人都没有提交过。

- 相关讨论都已关闭：[#2313](https://github.com/authelia/authelia/issues/2313)（2021，要求在 OIDC 中返回 LDAP UUID）、[#6634](https://github.com/authelia/authelia/issues/6634)（2024，要求把 LDAP UUID 放进请求头，not planned）、[#11091](https://github.com/authelia/authelia/issues/11091)（2026-01，从用户文件声明标识符，not planned，维护者建议用 `authelia storage user identifiers` CLI）。
- ANAS 已准备好上游候选补丁（基于 master，含 `public_subject_from_uuid_username` 和 `preserve_existing_public_subject` 两个选项、文档、schema 与测试），见[实施计划](https://github.com/anas-project/ANAS/blob/e9511188/modules/authelia/dev-docs/plans/authelia-oidc.md)。按 Authelia 的 AI 政策，需由提交人审阅、撰写正文并在首行披露 AI 参与后才能提交。
- 风险：维护者此前对相近需求都选择“用 CLI 管理映射”，接受概率不确定。#13809、#13134 也修改了主体与 `internal/model/user_opaque_identifier.go` 一带的代码，候选补丁要在 4.40 合并后重新对齐。

## 维护成本

- 两份补丁跟随每次上游升级重做和复测；上游 OIDC Provider 仍标为 open beta，配置项可能变化。
- 改 `domain_prefix` 会改变 issuer，应用侧已存的 `iss+sub` 需迁移；跨 issuer 迁移未验证。
- 从原版切换到补丁版时，已有随机 `sub` 映射与锚点冲突会被拒绝登录，需要先核对并迁移。

## 建议

1. 保持 `developing`，不发布，不作为默认 Provider。适用场景：只需 OIDC、应用集中在上表“可注册”一列、能接受“撤权只对新登录生效”的部署。
2. 不自行实现后台登出。等 v4.40.0 发布后，升级并接入应用发起登出与后台登出，同时重做两份本地补丁。
3. 目录事件撤权在 4.40 后仍是缺口；是否投入“会话回收也通知应用 + 目录事件删会话”的方案，需要单独确认设计后再定。否则 Authelia 只能保持受限状态。
4. `sub` 补丁若想减少长期维护，可在 4.40 合并后把候选补丁对齐再提交上游；提交需提交人本人完成。
5. 不依赖上游、现在即可做的：停用账号 E2E、JWKS 轮换、备份恢复 E2E、其余“可注册”应用的逐个实测。

## 来源

- [Authelia OIDC 支持表](https://www.authelia.com/integration/openid-connect/introduction/)
- [Authelia OIDC Provider 配置](https://www.authelia.com/configuration/identity-providers/openid-connect/provider/)
- [LDAP 配置与 refresh_interval](https://www.authelia.com/configuration/first-factor/ldap/)
- [SAML IdP 路线图](https://www.authelia.com/roadmap/planning/security-assertion-markup-language-saml-2.0-identity-provider/)
- [上游 #11091](https://github.com/authelia/authelia/issues/11091)、[#2313](https://github.com/authelia/authelia/issues/2313)、[#6634](https://github.com/authelia/authelia/issues/6634)
- [RP-Initiated Logout PR #13809](https://github.com/authelia/authelia/pull/13809)、[Back-Channel Logout PR #13134](https://github.com/authelia/authelia/pull/13134)、[SAML #493](https://github.com/authelia/authelia/issues/493)
- [Authelia 路线图](https://www.authelia.com/roadmap/)
- [Authelia Releases](https://github.com/authelia/authelia/releases)
- ANAS：[IAM 准入要求](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/iam-provider.md)、[目录身份键](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/directory-identity-key.md)、[目录事件订阅](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/directory-event-subscription.md)、[双向登出](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/module-iam-bidirectional-logout.md)
