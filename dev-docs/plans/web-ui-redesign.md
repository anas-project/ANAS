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

2026-12-18，仓库 HEAD `844f4dd1`，本地另有未提交改动，含控制台生成文件。设计来源为 [Stitch 15732920612623332408](https://stitch.google.com/projects/15732920612623332408)。已核对 63 份 HTML 与一份设计规范和原包一致，完成 63 张本机静态预览。原包摘要及位置见交接说明。M1–M5 已完成本轮界面改动，M6 已执行本地和 nans.lan 受控回归。后续在 nans.lan 的虚机部署了候选版本，正式验收尚未完成。各入口原始记录保留，后续复测见 M6。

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
- [x] 分别对照四组手机稿检查导航收纳、长地址、主操作和键盘顺序。小屏与桌面共用数据和动作，不另建手机路由。先解决跨页面差异，再批量改动。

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

Chrome 加载本次构建制品，`test-env/playwright/console-initial-setup.test.mjs` 三组受控接口测试通过。日志、基线和六张深浅色预览在本机 Git 忽略目录 `test-env/reports/g2-20261218/`。该批次的全站文档构建受上述 9 处失效链接阻塞。未执行干净虚拟机初始化或手机真机验收，其余条目未逐项复验。当时 C1 和四入口联合验证待办，后续见 M6。

### M2 · 门户、登录及人员管理

- [x] P2–P5、P4b 沿用现有搜索、本人资料、安全、改密和退出流程，更新布局及深浅色。沿用 Portal 哈希路由、登录检测和退出桥接。LLNG 改动限于现有主题目录。
- [x] A1–A4、A4b 统一人员列表、建号、二次认证、危险操作、审计及图标主题样式。
- [x] 用普通用户、受限管理员和域级操作者回归。核验建号结果复制、冲突转 Mail、取消验证及授权刚失效的返回路径。

验收依据：[门户矩阵](../../modules/user_portal/dev-docs/requirements/index.md) 中人员、会话和 PORTALUX-R-020–033 有效条目，[登录与退出](../requirements/auth-entry-and-signout.md) AUTHUX-R-001–007，[邮件](../requirements/mail-integration.md) MAILMOD-R-067–068。

### M3 · 邮箱、应用订阅与服务配置

- [x] M2–M5 在 `modules/mail/service/ui/` 分批更新发信结果、地址与订阅，联动 Portal 的 `mail-transfer.*`。保留 Roundcube 交接与会话失效处理。
- [ ] 用部分投递、别名冲突、撤销、过期版本和中断续查做回归。
- [x] S1、S1b–S1f 对应同一 `setup.html` / `setup.js` 六步。统一草稿、版本冲突、限额、部署、出站与核验的步骤及操作栏。S2–S5 分别更新 checks、canary、inbound、source-switch 页面。
- [ ] 核对只读历史与执行按钮，避免重发或重复切换。
- [x] 与[邮件计划](mail-integration.md)同步未完成能力及阻塞。Mail 实机验收仅在 nans.lan 运行，留存主机快照、业务断言、失败证据及清理结果。无关进程变化不判业务失败。外发与 DNS 变更沿用真实授权，不以原型代替许可。

验收依据：[邮件](../requirements/mail-integration.md) MAILMOD-R-017、033–037、065、067–077，[邮件访问](../requirements/mail-access.md) MAILACCESS-R-008、010、011 及配置、历史与撤权条目。

### M4 · 引导、控制台与运维

- [x] G1–G5 及分屏接入 `web/src/App.vue`、SetupWizard、FirstRunGuide 和 ModuleSelection。应急页保留 `web/emergency/` 独立包，错误页继续由 `internal/api/httpapi/error_page.go` 输出。
- [ ] 覆盖初始化条件不符、失败恢复、主包不可用。
- [x] C2–C5、C2b 先列表与详情，再做配置控件、部署差异与网络。O1–O5 对应 maintenance、jobs、audit 和 App 访问页。沿用 `web/src/nav.ts`、现有 API 类型、工作区深链、未保存保护及任务跟踪。
- [x] 复核计划过期、风险确认、断线后续查和回滚预览。使用受控接口验证浏览器行为，实机边界见 M6。
- [x] 与[初始化计划](console-initial-setup.md)和[控制台计划](console-redesign.md)核对未完成项。先隔离已有 dist 改动，再用构建脚本生成嵌入资源，避免手改或覆盖他人工作。

验收依据：[管理入口](../requirements/web-api-admin-console.md) CONSOLE-R-087 等安全与会话条目，[首次初始化](../requirements/console-initial-setup.md) SETUP-R-*，[控制台矩阵](../requirements/console-redesign.md) CONSOLEUX-R-007–029、036–046、053–057、066 及相关有效条目。

### M5 · 配套应用与文档

- [x] X1、X1b/c 在 `modules/bookkeeping/service/` 更新模板与材料页面，复用已有翻译。
- [x] 回归引用保护、上传限额和邮件补取，不启用草稿中的未来记账能力。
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

- [x] 工作区原有 Forgejo 元数据过期，未带入候选版本。从独立检出的 `e41a4a47` 对照 `844f4dd1` 完整模块版本校验通过，五个运行上下文变更符合预期。见 version-candidate.log。

#### 2026-12-18 · nans.lan 隔离验收

用户将本轮环境限定在 nans.lan，外部验收保留待办。所有部署均使用一次性 Debian 13 amd64 KVM 客户机。真实身份、应用与邮件服务使用测试目录和测试数据。没有向外投递、调整公网 DNS、配置 Cloudflare 或操作生产服务器。

- [x] 候选 `e41a4a47`。从干净提交构建 Core 与八个模块包，远端校验，products.json SHA-256 前 16 位 `b84ee3cc6b769a2f`。宿主机 docker0 缺失，首次 LLNG chmod 失败，备用构建器读取基础镜像元数据停滞。保留原始日志。重用缓存，通过本次目录内的构建文件用无网络 RUN 和本地 Go 模块代理完成编译，未更改宿主机网桥。13 个镜像用于测试，不作为正式发布制品。
- [x] SETUP-R-017。首次运行发现 Debian 13 安装缺少 docker-cli，`edb44c2a` 修正，`e21ae210` 继续修正浅色和深色告警正文。最终安装包 SHA-256 `e717a5a417d4de45c071cc6675acff4da870ed0b484c116b2819940742871640`，主 JS / CSS 摘要前 12 位为 `f59cdaea6108` / `f3d05e603800`。四个相关 Go 包、170 项前端用例及 5 项浏览器用例通过，双语文档站构建通过。详见[初始化计划](console-initial-setup.md)。
- [x] MAILMOD-R-001、068。新装成功，控制台完成登记，十个服务健康。冷启动后 MAILMOD-T-123 通过 15/15，包含旧箱投递、冲突、移交授权、幂等、所有权及内容隔离，见[邮件计划](mail-integration.md)。
- [x] PORTALUX、AUTHUX、MAILMOD-R-071、CONSOLEUX 相关页面。首次 Chromium 真实会话完成 LLNG 登录、门户资料与权限视图、Mail、管理控制台十条深链及退出。21 个页面在 320 浅色、390 和 1440 深浅色共 105 组无整页横向溢出。首次缺少 CJK 字体，只计流程与几何结果。仅访问页面不代表每种写操作或失败分支通过。

| 运行编号 | 结论 | 归档 SHA-256 前 16 位 |
| --- | --- | --- |
| 20261218T073750Z-baseline-llng-e41a4a4773 | 新装通过 | f8bc98f7e3a8410a |
| 20261218T074851Z-transfer-llng-e41a4a4773 | 地址移交通过 | 5961db2cfcbf20ce |
| 20261218T075016Z-ui-llng-e41a4a4773 | 登录后布局检查通过，字体待补 | f9c34f742946296e |
| 20261218T075352Z-setup-llng-e21ae21023 | 最终 G2 通过，含安装后刷新与重启 | 6fd7eb471b9a6130 |
| 20261218T075937Z-checks-llng-e41a4a4773 | 27 项 Linux 测试通过，零跳过 | 36aa1211a6c4b53f |

GPD-R-015、016、044 与 BOOK-R-079–083 相关的补充检查使用无外网的 KVM 客户机。首次未附 Gopeed 的 testdata/config.json，保留失败记录，补齐样本后五组通过，覆盖本地 BT 对端的真实载荷、设置读回、撤权、空闲判定、记账 OIDC 和邮件配置等。未将本地协议用例计为 Gopeed 整套部署验收。

#### 2026-12-18 追加联调

| 运行编号 | 结论 | 归档 SHA-256 前 16 位 |
| --- | --- | --- |
| 20261218T080744Z-roles-llng-e41a4a4773 | Portal 取消创建未产生对象，创建一人后复制临时密码，离页清除。移出 Admins 后访问人员接口返回 401 | 32cb3ac384712434 |
| 20261218T081136Z-fullui-llng-e41a4a4773 | 32 页 × 5 组通过，注销后 Mail /api/me 返回 401 | 7914375b50302e3a |
| 20261218T075313Z-upgrade-llng-e41a4a4773 | 首次升级保留了隐式引入的 LLNG r19 | 63b250abc3b9e71d |
| 20261218T080336Z-upgrade-llng-e41a4a4773 | 显式锁定 r20 后升级和健康检查通过，移交测试查询撤回状态超过 30 秒 | 99ae2c76033b4234 |
| 20261218T081916Z-book-llng-e41a4a4773 | 记账 ledger 10 项、service 1 项 PostgreSQL 测试全部通过，无跳过 | c575c13bced14b82 |
| 20261218T081351Z-upgrade-llng-e41a4a4773 | 快照校验、升级、服务健康及升级后 MAILMOD-T-123 全部通过，15/15 | 401089b0b6e29004 |

- PORTALUX-R-001–033 有效项、AUTHUX-R-001–007、MAILMOD-R-067–068。真实 LLNG 会话已覆盖建号、撤权和退出。另在本地 390 px 测试取消密码复核后输入消失，无自动重试、展示或复制，凭据套件通过 9/9。当时未验证受限管理员和域级操作者，后续结果见下方角色复测。
- MAILMOD-R-071、CONSOLEUX-R-001–029、036–046、053–057、066 和 BOOK-R-079–083 涉及的页面使用候选模块和 `e21ae210` 控制台，补齐 Noto CJK。修正测试选择器和退出后读取状态的方式，保留早期失败。覆盖 LLNG、Portal、Mail 配置及来源切换页、控制台和记账 OIDC。每页测 320 浅色、390 和 1440 深浅色，160 组无整页横向溢出。手机宽度由 Chromium 模拟。原图索引在本机 `test-env/reports/redesign-m6/nans.html`，含 64 张应用截图和 9 张 G2 截图。
- BOOK-R-079–083 对照现有行为，MAILACCESS-T-016 使用无外网容器内的 PostgreSQL 18.4 和 TLS 测试提供方。验证引用阻止删除、并发删除、用户隔离、分页游标、漏收恢复、拒绝后显式补取和原件保存。未验证外部真实提供方，未扩展记账草稿范围。
- MAILMOD-R-001、068。使用旧测试盘 `9075f0eb-w681e128b6a01-llng`（SHA-256 前 16 位 `b88145dd02068565`）。仅更新直接选择的模块会保留隐式 LLNG 版本。已在双语指南说明如何显式选择版本。第二次运行出现内存压力和查询超时，因果未确认。第三次在全新副本中为客户机增加 3 GiB 临时交换空间，未改超时和断言。

#### M6 余项

- [ ] 补齐实体手机触控操作和控制台真实部署中断恢复、回滚联调。命令行升级及快照校验未覆盖控制台回滚。
- [ ] Gopeed 完整恢复和 BT 做种仍缺适配候选版本的双虚机测试流程。既有启动脚本仅适配旧发布场景。按仓库高复杂度确认规则，重建流程待确认。单项协议测试结果保留。
- [ ] 按用户要求，Cloudflare Worker、R2、真实路由与外部投递继续待办。M6 保持实施中，不归档。

本轮 19 次运行均正常关机，包含早期失败与重试。已校验归档并清理临时磁盘、镜像和构建缓存，宿主机前后 anasd 均 active，PID 2727585。nans.lan 的 `~/ui-e41a4a47/` 保留运行日志、evidence、fixed/evidence、final/evidence 和前后快照。`runs-summary.json`、`artifact-hashes.txt` 的 SHA-256 前 16 位分别为 `1b4d6822fb070aaf`、`fe56050fc0f7648e`。这些是测试机留存记录，尚未另行长期归档。

#### 2026-12-18 控制台与角色复测

基于 `c2453479` 加本轮控制台修复。嵌入 main.js、main.css、Linux amd64 anasd、Portal 的 SHA-256 前 16 位分别为 `bdefb71bfc295d00`、`fea4d7c84eb85f69`、`c12a47c5d4ae64c3`、`c2986993ef71bd70`。控制台构建、双语文档站和 internal/webui 嵌入资源检查通过，31 个测试文件共 170 项通过。Chrome 使用受控接口，G2 和控制台套件 7/7 通过。

- CONSOLEUX-R-023、046。手机侧栏原先打开后仍聚焦外部按钮。修复后 Enter 打开，Tab 进入导航，Esc 退回触发按钮，切到 768 px 不会锁住工作区。C1 概览的八种语言在 390 深色和 1440 浅色下检查页面、卡片和主按钮宽度，16 组通过。未据此判定所有控制台页面通过。
- CONSOLE-R-115、122、131 和 CONSOLEUX-R-017、018、026 的相关分支。原先 409 拒绝后仍显示可提交计划，连续选两个历史目标又可能丢失第二个预览。现已丢弃无效计划并忽略旧预览响应。校验重新生成、确认词区分大小写、取消无写入、事件流断开后读取原任务至完成及无重复提交。预览只提交目标 ID，未执行实际回滚。另对 CONSOLE-R-022、115、117、118 相关 HTTP 处理器运行 17 项测试，确认凭据、回滚影响校验、事件重放、连接恢复和撤权均通过，见 nav-http.log。
- M1 四入口。对照 P1、M1、G2、C1 深色手机稿，复核导航、地址折行、主要动作和 390 px 键盘顺序。实际应用使用登录身份、权限及数据，工作台保留搜索与偏好，邮件展示投递状态，初始化按实际检查项生成计划，概览显示当前任务。G2 单选、复选按可见标签检查。证据见本机 Git 忽略目录 `test-env/reports/redesign-m6/` 的 review.png、keys.log、lang-check.log、nav-final-build.log、nav-final-browser.log、nav-before.log、nav-transition.log、deploy-before.log。

nans.lan 使用 `9075f0eb` 旧测试盘的写时复制副本，通过只读挂载替换 Portal 程序，并替换客户机中的 anasd。目录、LLNG 与浏览器真实运行，未重新打包整套模块。与前次不同，本轮使用单独的委派组和显式启用域级操作的测试配置。未写入真实域级权限。

| 运行编号 | 结果 |
| --- | --- |
| 20261218T103114Z-roles2-llng-c2453479e3 | 使用 APP_mail 无法构造预期的普通账号，改用单独的委派组 |
| 20261218T103433Z-roles2-llng-c2453479e3 | 普通账号、受限查询和撤权通过。自动滚动使高级操作落在固定底栏下，点击被拦截 |
| 20261218T103723Z-roles3-llng-c2453479e3 | 滚动到可见位置并核对点击命中，域级确认和取消通过。侧栏完全关闭后打开未聚焦，Chrome 本地复现。按钮继承了隐藏状态的过渡，已限制过渡属性 |
| 20261218T104210Z-roles4-llng-c2453479e3 | 最终程序通过三种角色、撤权、域操作取消、手机侧栏焦点与 390 px 深色部署历史检查，归档 SHA-256 前 16 位为 `d05dfbc5bdfb59f9` |

PORTALUX-R-022、030 和 PORTAL-R-075 相关分支。普通用户打开管理深链返回工作台，跨人查询返回 403。受限管理员仅能查询授权的一人，无建号、审计和主题入口。移出委派组后原会话无法继续读取详情。域级组操作显示目标并要求本人密码，按 Esc 取消后密码框消失。建号、复制、冲突转 Mail 和移交另见本节前面的 roles、transfer、upgrade 记录。手机宽度来自 Chromium 模拟，真实触控及底栏边缘点击仍待实体验机。

四次运行均正常关机，校验了成功与失败证据，虚拟磁盘和测试程序均已清理。nans.lan 的 `~/ui-e41a4a47/roles-summary.json` 校验和前 16 位为 `2aafce15d2af2931`，宿主机快照见 after-nav.log，anasd 仍为 active，PID 2727585。
