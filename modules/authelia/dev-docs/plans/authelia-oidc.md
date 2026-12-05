---
doc_type: plan
status: implementing
created: 2026-12-02
updated: 2026-12-04
---

# Authelia OIDC 接入

候选为 Authelia 4.39.28-r1，状态为 developing。执行依据为[新 IAM Provider 准入要求](../../../../dev-docs/requirements/iam-provider.md)、[目录身份键](../../../../dev-docs/requirements/directory-identity-key.md)、[目录事件](../../../../dev-docs/requirements/directory-event-subscription.md)和[应用双向登出](../../../../dev-docs/requirements/module-iam-bidirectional-logout.md)。[上游问题及替代方案](../../../../docs/research/authelia-iam-feasibility.md)独立记录。

| 验收项 | 2026-12-02 结果 |
| --- | --- |
| 协议选择与路由 | Runner 使用真实 Authelia Manifest 检查 OIDC 单供方、缺少 SAML 供方、误指定 Authelia 服务 SAML、Authelia 和独立 LLNG 同时服务各自协议，四组通过。必需 SAML 客户端为测试 Module。 |
| DIRKEY-R-008，原版对照 | 固定原版对首次登录用户生成的公共 UUID 与目录锚点不同。用官方 CLI 给另一名用户预设映射后，原版签名令牌的公共主体与锚点一致。原版未通过按应用裁剪 groups 和投影人类可读登录名断言。 |
| DIRKEY-R-008，候选 | nans 隔离 Samba AD、Traefik、Authelia、Forgejo 中，探针检查真实授权码与 PKCE、JWKS 签名、issuer、audience、nonce、过期时间和 UserInfo。新建目录用户，以及先由原版预设映射的既有用户，在改名前、改名后均通过相应检查。独立读取目录，核对二进制 mS-DS-ConsistencyGuid、文本 anasIdentityAnchor 和初次建号记录。 |
| 应用数据连续性 | 原版下普通 Samba 用户通过 Forgejo 网页创建私有 Git 仓库。相同 issuer、同一应用登录源升级候选，再改 AD 登录名，均能通过网页访问原仓库。Forgejo 账号 ID 保持 3，README 的 SHA-256 为 ff0a5cd743c87e8a5ba8917020de852503d99ccbc73345347ede825217e0d776，匿名访问被拒。数据库独立核对了仓库 ID 1 与同一 owner。跨 issuer 迁移尚未验证。 |
| 应用准入 | 隔离目录通过嵌套 ROLE_staff 获取 APP_forgejo 的用户可登录；无准入组用户被拒。签名令牌的 groups 按客户端投影，准入组和发布组分别处理。 |
| DIRKEY-R-010、R-013 | 新注册的 Forgejo 用户使用 AD 登录名，旧账号原版生成的 UUID 仓库路径保留，不能宣称自动修复历史路径。NetBird 的主体 URL 投影被阻止。其他消费方仍需分别核对。 |
| DIRSYNC-R-001、R-005、R-012、R-013 及双向登出 | 真实反例未通过。移出嵌套准入组后，新登录被拒，另一名用户仍能登录；超过两分钟后旧 Cookie 仍可读原私库。已恢复组成员。仅声明登出回调的应用保留 OIDC 登录并收到能力提示；依赖 CAEP 或门户再认证时明确报错。 |
| 正式准入 | 仍需按准入要求完成所有适用消费方、灾备恢复、受管凭据和多架构制品验收。未发布。 |

## 上游候选

稳定版维护 `authelia/public-subject.patch` 与 `authelia/client-claims.patch`。12 月 2 日上游候选基于 master `b6d5d8a935bb3294d430b341fa9e70f036e5b83b`，仅包含公共主体选项、文档、配置模板、schema 与回归测试。该次候选补丁 SHA-256 为 `46cb3e921daba64df9f1b8d3a64ae42a600660a8a655ea2bc2885d705a1c594e`。Go 1.27.4 的上游 Go 单测（race）、前端 186 个文件的 1,863 项测试、Go/Web/docs lint、yamllint、ShellCheck 和 REUSE 均通过。未运行上游托管集成流水线。PR 等待提交人审阅并撰写正文，首行须披露 AI 参与。[Authelia 贡献规则](https://www.authelia.com/policies/artificial-intelligence/)

12 月 4 日的候选在相同源码基线上新增 `preserve_existing_public_subject`。规范用户名相同时，选择保留可继续签发旧公共主体。ANAS 使用严格模式，继续执行 DIRKEY-R-008。切换 LDAP 属性导致规范用户名改变时，旧记录需要显式迁移。上游候选 SHA-256 为 `053551f4d12fcb40ce3299ae3596581f397abe7ccd679ee22d428c44bb52e229`，固定版补丁为 `08e59b68cce061bfc6207a1115e636c6032163832f4e13e72addba4fdd1ff910`。本地上游候选在 `test-env/reports/authelia-public-subject-20261204/upstream-public-subject.patch`。隔离机证据和两份补丁保存在 `/home/nan/authelia-e2e-20261202.OvllWB/public-subject-20261204.nf3iy2`。

最终补丁在 nans.lan 通过两个版本的 `go test -race`（`internal/oidc` 和 `internal/configuration/...`）及上游对应包的 Go lint。SQLite 回归覆盖切换前创建的旧用户、首次签发、关闭 UUID 来源和 pairwise 旧映射。浏览器使用独立 Samba AD 和 Authelia 库副本，登录同一有冲突的合成账号。默认模式拒绝授权，保留模式签发包含旧 `sub` 的 ID Token，签名与 UserInfo 主体均通过核对。数据库按用户名和旧主体双向核对通过。首次尝试因测试文件归属未能取到预期值，第二次因旧测试证书到期未进入登录。最终运行使用同机原测试密钥签发的隔离证书。见 `final-{stable,master}-go.log`、`final-lint.log`、`e2e-3.log` 和 `final-verification.log`。本轮临时容器、网络和 Samba 卷已清理。12 月 2 日的全仓门禁结果仅适用于当时的补丁。

## 隔离基线与续跑

原始执行日志及合成账号数据在 nans.lan 的独占目录 `/home/nan/authelia-e2e-20261202.OvllWB`，目录权限 0700。Docker 网络 `aute2e-OvllWB` 不发布入口，资源标签为 `anas.fixture=authelia-OvllWB`。原始记录包含原版对照、CLI 预置、授权拒绝、候选签名、普通用户私有仓库及改名回归。敏感配置及会话仅留在测试机。Git 忽略的本地证据目录为 `test-env/reports/authelia-20261202.NFu1Pq`。没有推送 ANAS 分支或制品。


## 最终制品和停点

- ANAS 基于 `b3f4a806b6a972ee828a8ee7abb4e8318ecaede3` 的现场工作树。真实 CLI 在独占 Btrfs workspace 完成 `init → plan → lock → render`；打包后的 Authelia 原生命令验证该配置，私有配置权限为 0600。最后一版 Hook 与浏览器验收使用的 Forgejo 配置字节一致。无消费方配置及公开 PKCE 客户端仅请求 `openid` 的配置也通过原生校验。
- 固定版上游源码 SHA-256 为 `2bdc11ef2462d1565dd444d1baab3034bfc2dc486e95349a2ba669a890a414a6`，Web 资源为 `2009c5f499f92179c0b4c8a3185a8bc4f3e1666d169818d382242103c09a380f`。完整 Dockerfile 在隔离网络从缓存的相同官方字节构建。linux/amd64 本地镜像 ID 为 `sha256:37b86b2da6765413808d2a24e772cd228cbb34c5650a8d2e77b49b56918da00e`。ANAS Module 的 amd64、arm64 包完成离线候选构建，包校验和见 `package-checksums.log`。这次运行应用的架构为 amd64。
- 最终 Compose 镜像验证了新建无邮箱用户的签名主体及空邮箱、既有冲突映射明确拒绝、改名后旧私库仍归同一账号。只申请 `openid` 时 ID Token 和 UserInfo 都未披露额外的账号、组或邮件属性。数据库按用户名和主体反向查找各得唯一行；冲突测试保留了原库映射。
- 现场运行记录包括 `upstream/go-clean.log`、`upstream/lint-clean.log`、`upstream/web-1.log`、`final-new-user.log`、`final-conflict.log`、`final-continuity.log`、`mapping-storage.log` 和 `revocation-observation-2.log`。远端 `raw-log-checksums.json` 记录 91 份日志摘要，`resume-summary.json` 记录制品、断言及 6 个保留容器。北京时间 05:02 已确认该标签下运行容器为零。Samba 测试容器停机状态为 exited/127，未报告 OOM；若续跑需先确认它可正常启动。数据、隔离网络和补丁保留，未改生产。
