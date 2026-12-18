---
doc_type: plan
status: implementing
created: 2026-12-18
updated: 2026-12-18
---

# ANAS Web 前端改版实施计划

[设计交接](../design/stitch/README.md) · [画板索引](../design/stitch/catalog.md) · [场景说明](../design/stitch-web.md) · [设计规范](../design/stitch/DESIGN.md)

本计划协调已有主题的前端工作。对应架构见[用户门户](../../docs/architecture/user-portal-design.md)、[应用主题](../../docs/architecture/application-themes.md)、[邮件订阅](../../docs/architecture/mail-access-webhooks.md)和[控制台](../../docs/architecture/console-redesign.md)。各阶段引用既有需求矩阵，列出的 ID 是优先回归项，完整适用范围沿用各主题计划。画板编号仅定位视觉参考。

## 当前基线

2026-12-18，仓库 HEAD `844f4dd1`，本地另有未提交改动，含控制台生成文件。设计来源为 [Stitch 15732920612623332408](https://stitch.google.com/projects/15732920612623332408)。已核对 63 份 HTML 与一份设计规范和原包一致，完成 63 张本机静态预览。原包摘要及位置见交接说明。M1–M5 已完成本轮界面改动，M6 已执行本地和 nans.lan 受控回归。未部署候选版本，正式验收未完成。各入口原始记录保留，后续复测见 M6。

复杂度评估为中。Portal 与 Mail 各自交付原生网页，控制台用 Vue 与 Element Plus，应急页独立，其他入口还有 Go 模板和 VitePress。复用各自构建、会话、权限、翻译与接口，只统一颜色、字号、间距和交互含义。无需增加服务、运行时依赖、共享登录状态或跨模块构建步骤。跨系统移交、外部投递与宿主操作仅调整呈现，沿用已确认的执行流程。

## 实施顺序与交付

每项按独立可回退的变更交付。先完成一条真实路径并评审深浅色与手机布局，再扩展同类页面。M1 后可独立推进 M2 和 M4，M3 的地址移交联调依赖 M2，M5 记账订阅联调依赖 M3。

### M0 · 固定设计输入

- [x] 建立画板编号、原文件映射和校验清单。55 张基础画板加 8 张手机对照稿，覆盖 37 个场景。
- [x] 标记下列原型差异。没有后端依据的数字直接移除，涉及产品范围的差异先确认再改需求。

| 画板 | 落地处理 |
| --- | --- |
| P1、P2 | 不照抄示例健康、用量、记账笔数及管理员链接。用实际授权目录、搜索范围和应用入口。保留个人与全站图标主题。 |
| P4、G1 | 门户登录交给 LLNG 原生表单。一次性令牌、本地管理员和代理入口维持独立。 |
| M1、M4、M5 | 别名没有独立打开入口。订阅、代管、移交分别从服务端取权限及版本，原型不能授权。 |
| S1–S5 | 方案、启用能力、切换步骤按部署支持情况呈现。先核对旧来源排空及代次要求，不能只凭进度图推断已切换。 |
| G5b、O1、X3b | 502 仅作排版样例，保留实际错误码与返回入口。终端命令来自现行契约与文档，不能照抄原型命令。 |

### M1 · 四个入口试点

- [x] 完成 P1 工作台实现与本地回归。改动 `modules/user_portal/portal/ui/style.css` 与 `app.js`，沿用账号偏好、系统主题和应用图标回退。核对搜索、收藏排序、详情与新窗口访问。
- [x] 完成 Mail「我的邮箱」M1 的桌面与手机布局、深浅色和本地回归，改动 `modules/mail/service/ui/{index.html,mail.css,mail.js}`。
- [x] 完成 G2 首次初始化的三步布局、窄屏和深浅色适配。沿用属主、检查、修复和创建计划及终端回退。
- [x] 复用相同语义配色和尺寸，完成 `web/src/overview/WorkspaceOverview.vue` 的 C1。浅色主色 #0F5C58，深色主色 #2DD4BF，映射到已有主题变量，复核实际对比度。
- [ ] 分别对照四组手机稿检查导航收纳、长地址、主操作和键盘顺序。小屏与桌面共用数据和动作，不另建手机路由。先解决跨页面差异，再批量改动。

验收依据：[门户体验](../../modules/user_portal/dev-docs/requirements/portal-experience.md) PORTALUX-R-001–018、021、029 的有效条目，[主题](../requirements/application-themes.md)，[邮件](../requirements/mail-integration.md) MAILMOD-R-071，[初始化](../requirements/console-initial-setup.md) SETUP-R-001–006，[控制台](../requirements/console-redesign.md) CONSOLEUX-R-001–015。

#### P1 本地回归记录 · 2026-12-18

基线为 `844f4dd1` 加工作区 Portal `0.1.0-r2`。直接加载模块静态文件，app.js 和 style.css 的 SHA-256 前 12 位分别为 `375d90b24dda`、`af1c766243b4`。Chrome 使用模拟接口与账号，执行 `user-portal-*.test.mjs` 和 `application-themes.test.mjs`，70 项全部通过。`go test ./modules/user_portal/... ./internal/apptheme` 四个包通过。

| PORTALUX-R 编号 | 本地回归通过范围 |
| --- | --- |
| 001、003、004、005 | 多语言、跟随系统与固定深浅色、访客回归、自定义配色与部分导入时的默认色 |
| 006、011、012 | 偏好保存请求、常用应用排序与键盘操作，未验证真实账号跨设备同步 |
| 014、015、016 | 应用搜索、按权限显示入口、工作台导航 |
| 018、021、029 | 整卡打开与独立操作、窄屏长文本和触控区域、详情与 Esc 关闭 |

本机证据在 Git 忽略目录 `test-env/reports/portal-p1-20261218/`，含测试日志、版本检查日志与 1440、390、320 像素深浅色视口截图。全仓模块版本检查受已有 bookkeeping、forgejo、llng 改动阻塞。仅在基线上应用本批 Portal 改动后，版本检查与生成文档检查通过。需求覆盖、测试目录、需求与计划索引检查通过。全站文档构建受 MariaDB、Postgres 和 Authelia 研究文档中的 9 处失效链接阻塞，详见同目录 anas-p1-build.log。其余条目未逐项复验，真实登录、权限、偏好持久化及手机真机操作待验证，M1 尚未验收。

#### Mail「我的邮箱」本地回归记录 · 2026-12-18

基线为 `844f4dd1` 加工作区 Mail `0.1.0-r2`。直接加载静态文件，index.html、mail.css、mail.js 的 SHA-256 前 12 位依次为 `e04dc323cf1b`、`6046cb13b696`、`3e1ff4bbf92a`。仅首页支持本页明暗选择，默认跟随系统。容量、账号验证徽标没有接口依据，未展示。

- MAILMOD-R-071（MAILMOD-T-018）受控浏览器回归通过。本地可用和公网未验证分开显示，未知与未配置提示不同，目录读取失败后可重试。待配置、停用邮箱不可打开。覆盖八种语言、320/390/768/901/1440 像素长地址与别名、系统主题变化及手动切换。
- `go test ./modules/mail/service/...` 通过。Chrome 使用模拟接口，首页、地址管理、地址移交、发信结果和邮件订阅五组共 55 项通过。MAILMOD-T-089 仅覆盖模拟状态刷新，未在 nans.lan 验证 DMS 恢复、真实 Roundcube 交接或真机操作。本轮未重新判定完整 Mail 验收。
- 本机证据位于 Git 忽略目录 `test-env/reports/mail-m1-20261218/`，含 final.log、go.log 和 1440/390/320 像素深浅色截图。模块文档生成校验通过，版本检查识别 Mail r2，全仓仍受 bookkeeping、forgejo、llng 版本及上述 9 处文档失效链接阻塞。

#### G2 首次初始化本地回归记录 · 2026-12-18

基线为 `844f4dd1` 加工作区控制台改动。改版前以 `build:main` 独立生成的文件与工作区原有 main 目录逐字节一致，已保留副本。`npm --prefix web run build` 完成类型检查、170 项测试及主包、应急包构建。main.js、main.css、emergency.css 的 SHA-256 前 12 位分别为 `9bd227c0d888`、`af422281a970`、`2d0b9864ae0a`。应急包因引用同一主题文件而重新生成，G2 配色只在初始化界面生效。

| SETUP-R 编号 | 本轮本地验证 |
| --- | --- |
| 001、002、003 | 模拟引导会话、空工作区、安装策略关闭和运行身份受限，验证进入向导或显示终端说明。未在真实宿主重设策略。 |
| 004、005 | 验证属主检查、修复计划和确认顺序，生成计划后没有自动安装。hostsetup 与 httpapi 的 Setup、InstallPlan、CheckHost 相关 Go 测试通过。 |
| 006 | 模拟运行进度和安装失败，确认日志自动展开且没有重复提交。未验证断线后从真实 hostd 恢复。 |
| 008、011、012 | 模拟检查目录、预览和确认创建计划、登记完成及显示重启按钮，未执行真实注册、重启或重连。 |
| 016、020 | 八种语言窄屏检查，320、390、767、768、1440 像素布局，跟随系统及手动主题切换，菜单和步骤焦点、长路径与命令换行通过。 |

Chrome 加载本次构建制品，`test-env/playwright/console-initial-setup.test.mjs` 三组受控接口测试通过。日志、基线和六张深浅色预览在本机 Git 忽略目录 `test-env/reports/g2-20261218/`。全站文档构建仍受上述 9 处失效链接阻塞。未执行干净虚拟机初始化或手机真机验收，其余条目未逐项复验。M1 待 C1 实现及四入口联合验证。

### M2 · 门户、登录及人员管理

- [x] P2–P5、P4b 沿用现有搜索、本人资料、安全、改密和退出流程，更新布局及深浅色。沿用 Portal 哈希路由、登录检测和退出桥接。LLNG 改动限于现有主题目录。
- [x] A1–A4、A4b 统一人员列表、建号、二次认证、危险操作、审计及图标主题样式。
- [ ] 用普通用户、受限管理员和域级操作者回归。核验建号结果复制、冲突转 Mail、取消验证及授权刚失效的返回路径。

验收依据：[门户矩阵](../../modules/user_portal/dev-docs/requirements/index.md) 中人员、会话和 PORTALUX-R-020–033 有效条目，[登录与退出](../requirements/auth-entry-and-signout.md) AUTHUX-R-001–007，[邮件](../requirements/mail-integration.md) MAILMOD-R-067–068。

### M3 · 邮箱、应用订阅与服务配置

- [x] M2–M5 在 `modules/mail/service/ui/` 分批更新发信结果、地址与订阅，联动 Portal 的 `mail-transfer.*`。保留 Roundcube 交接与会话失效处理。
- [ ] 用部分投递、别名冲突、撤销、过期版本和中断续查做回归。
- [x] S1、S1b–S1f 对应同一 `setup.html` / `setup.js` 六步。统一草稿、版本冲突、限额、部署、出站与核验的步骤及操作栏。S2–S5 分别更新 checks、canary、inbound、source-switch 页面。
- [ ] 核对只读历史与执行按钮，避免重发或重复切换。
- [ ] 与[邮件计划](mail-integration.md)同步未完成能力及阻塞。Mail 实机验收仅在 nans.lan 运行，留存主机快照、业务断言、失败证据及清理结果。无关进程变化不判业务失败。外发与 DNS 变更沿用真实授权，不以原型代替许可。

验收依据：[邮件](../requirements/mail-integration.md) MAILMOD-R-017、033–037、065、067–077，[邮件访问](../requirements/mail-access.md) MAILACCESS-R-008、010、011 及配置、历史与撤权条目。

### M4 · 引导、控制台与运维

- [x] G1–G5 及分屏接入 `web/src/App.vue`、SetupWizard、FirstRunGuide 和 ModuleSelection。应急页保留 `web/emergency/` 独立包，错误页继续由 `internal/api/httpapi/error_page.go` 输出。
- [ ] 覆盖初始化条件不符、失败恢复、主包不可用。
- [x] C2–C5、C2b 先列表与详情，再做配置控件、部署差异与网络。O1–O5 对应 maintenance、jobs、audit 和 App 访问页。沿用 `web/src/nav.ts`、现有 API 类型、工作区深链、未保存保护及任务跟踪。
- [ ] 复核计划过期、风险确认、断线重连和回滚预览。
- [x] 与[初始化计划](console-initial-setup.md)和[控制台计划](console-redesign.md)核对未完成项。先隔离已有 dist 改动，再用构建脚本生成嵌入资源，避免手改或覆盖他人工作。

验收依据：[管理入口](../requirements/web-api-admin-console.md) CONSOLE-R-087 等安全与会话条目，[首次初始化](../requirements/console-initial-setup.md) SETUP-R-*，[控制台矩阵](../requirements/console-redesign.md) CONSOLEUX-R-007–029、036–046、053–057、066 及相关有效条目。

### M5 · 配套应用与文档

- [x] X1、X1b/c 在 `modules/bookkeeping/service/` 更新模板与材料页面，复用已有翻译。
- [ ] 回归引用保护、上传限额和邮件补取，不启用草稿中的未来记账能力。
- [x] X2、X2b/c 更新 Gopeed 状态、恢复和做种页的 recovery.css 与 seeding.css。
- [ ] 检查未主动加载、容量不足、恢复、停止做种与后台任务保留。
- [x] X3、X3b 在 `docs/index.md`、英文首页及 VitePress 主题落地，保留中英文导航、锚点及代码块。生成内容改上游输入。

验收依据：[记账草稿](../../modules/bookkeeping/dev-docs/requirements/bookkeeping.md) BOOK-R-079–083 仅对照现有功能，未确认项保持待定；[Gopeed](../../modules/gopeed/dev-docs/requirements/gopeed-module.md) GPD-R-015、016、044 等适用条目及[文档规范](../../docs/developer/documentation-standard.md)。

### M6 · 回归与交付

- [ ] 每批先跑对应 Go 包测试和现有浏览器用例。优先复用 `test-env/playwright/` 的 llng-portal、mail-home-ui、mail-address-transfer-ui、mail-webhook-settings、mail-setup-ui、gopeed-ad-recovery 和 gopeed-bt-seeding。控制台运行 `npm --prefix web run build`，文档运行 `npm run docs:build`。按仓库规则同步双语说明、模块版本和变更记录。
- [ ] 对照各主题矩阵，在 1440、390 和控制台 768 断点两侧检查浅色、深色、跟随系统、已有语言与长文本、键盘焦点、加载、空数据、拒绝、断网和会话失效。优先检查触控区、抽屉、弹层、长地址换行和危险动作。原型渲染不计入业务验收。
- [ ] 每批记录源码、制品摘要、环境及逐 ID 结果到配套计划，原始证据留在 Git 外。失败时回退该批源码及对应构建制品，核对登录、访问和任务仍可用。已受理的部署、投递和切换先查原任务，不因界面回退而重放。所有适用项通过后才归档。

#### 2026-12-18 受控回归

- [x] 以 `844f4dd1` 加本地改动为基线，Portal、Mail、Gopeed、记账均为 0.1.0-r2，LLNG 为 2.23.4-r20。同步模块版本、双语说明和变更记录，生成控制台主包和应急包。主 CSS、JS、应急 CSS 的 SHA-256 前 12 位分别为 `6e602d334d46`、`c80939dcd116`、`1198851d71d2`。
- [x] Go 相关 20 个包、控制台构建及 170 项测试、应急页单独构建通过。修复 PostgreSQL、MariaDB 和 Authelia 研究文档中的 9 处失效链接后文档站构建通过，解除 M1 记录中的构建阻塞。
- [x] Chrome 首轮 449 项中通过 445 项，两个旧色值断言和 Mail 手机步骤栏溢出失败，一项缺少指定 Chrome 路径而跳过。更新断言、修正负边距并指定 Chrome 后，受影响套件连同 G2 共 131 项全部通过，含先前跳过项。C1 与十条控制台路径另测通过。
- [x] nans.lan 核对 Linux amd64 测试程序摘要，首轮 Gopeed 缺配置样本，补齐后六组共 20 项顶层测试通过。保留前后快照、失败与复测记录，清理两批临时目录。anasd 持续 active，PID 2727585。没有部署、外发或更改 DNS。

| 需求范围 | 已验证部分 | 待验部分 |
| --- | --- | --- |
| PORTALUX-R-001–033 有效项、AUTHUX-R-001–007、MAILMOD-R-067–068 | 模拟目录、个人偏好、搜索、人员授权和移交，服务端核对授权与 LLNG 主题 | LLNG 实际登录、撤权、角色切换和退出联调 |
| MAILMOD-R-017、033–037、065、067–077，MAILACCESS-R-008、010、011 | 本地邮箱、地址、订阅、配置及核验页面，nans 测试程序核对本人邮箱与发信读取重新鉴权 | nans 候选版本新装、升级、真实投递、来源切换和撤权 |
| SETUP-R-001–006、008、011、012、016、020，CONSOLE-R-087 | 见 G2 记录，另验引导令牌、无效请求、属主限制、错误页和独立应急页 | 干净虚拟机、真实重启重连和会话 |
| CONSOLEUX-R-001–029、036–046、053–057、066 | C1 摘要、关注项、数据不可用，五档宽度 320/390/767/768/1440。其余十条深链检查选中导航、部分服务不可用时的布局及无写请求 | 真实部署、风险确认、断线恢复与回滚 |
| BOOK-R-079–083 草稿、GPD-R-015、016、044、文档规范 | 记账语言、空状态、上传限制，Gopeed 恢复、唤醒限制、做种授权与任务保留。模板样本、G5 与中英文首页及指南共 11 页 × 3 宽度 × 2 主题，无横向溢出 | 记账邮件补取、真实恢复与做种。模板样本只核对呈现，未运行真实服务操作 |

证据在本机 Git 忽略目录 `test-env/reports/redesign-m6/`，含构建前副本、web、go、apps、rerun、overview、surfaces、docs 日志、截图及 nans-before、nans-tests、nans-retry 日志。文件清单 `SHA256SUMS` 和 `linux/SHA256SUMS` 的 SHA-256 前 12 位分别为 `b2d9fe32f264` 和 `a2e4a8d542ef`。本机副本未共享归档。

- [ ] 全仓模块版本检查受工作区已有 Forgejo 版本元数据过期阻塞。本次五个模块在隔离基线检查通过，见 revisions-isolated.log。
- [ ] 固定含本次改动的候选提交后，在 nans.lan 按邮件计划执行完整验收。补齐测试身份、Gopeed 隔离任务、干净虚拟机及真机检查。逐项回填各主题结果，未覆盖项保持待验，不据此归档。
