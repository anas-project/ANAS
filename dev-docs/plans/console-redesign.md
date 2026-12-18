---
doc_type: plan
status: implementing
created: 2026-10-24
updated: 2026-12-18
---

# 管理控制台界面改版实施计划

范围与验收依据见[要求](../requirements/console-redesign.md)，机制见[设计](../../docs/architecture/console-redesign.md)。

> 2026-12-18 概览、十条深链和应急页完成受控回归。nans.lan 的隔离虚机已验证真实控制台登录及深链，后续以 `a368583f` 验证 CONSOLEUX-R-015、017、026 的普通部署和任务重连分支。断网后自动打开原任务，无重复部署。历史页只做回滚预览，同会话 API 验证过期摘要拒绝、不同 PostgreSQL 制品保护及兼容部署回滚，回滚后十项服务健康。未验证实体触控及真实高风险变更。受控接口复测 CONSOLEUX-R-023、046 和部署交互，修正手机侧栏焦点、过期计划仍可提交及切换历史目标时丢失预览的问题。范围与证据见 [Web 改版计划 M6](web-ui-redesign.md)。既有验收结论保持原范围。

## 1. 当前基线与确认

基线 HEAD `a9242c2a`，工作区另有大量未提交的其他任务改动，本计划只触碰 `web/`、配置元数据相关代码、
Module manifest 的 `config.presentation` 与对应文档。

起点：控制台 10 个平铺页面，只有中文与英文；应急页没有多语言；暗色只覆盖少数卡片；
`ConfigField` 无参数名称、分组与展示形态，参数说明只有 `changes.<param>.description` 的英文修改影响说明。
202 个 Module 参数中 128 个为 `string`。

用户已确认：不受当前实现约束重做；暗色模式；八种语言覆盖界面文字及 Module 参数名称与说明；
Module 设置页按参数特征设计。

2026-11-10 用户确认：结构化字段的控制台可写范围与修改影响改由一张声明表决定
（`internal/runner/config_cli.go` 的 `structuralSettings`），接口和 CLI 共用；需要更新 lock 的修改
标为 `update-modules-then-apply`，控制台可写范围不缩小，不新增结构化字段表单。

复杂度中等：不新增服务、数据库或运行时依赖；改动面是全部控制台页面重写、manifest schema 与生成器扩展、
`ConfigField` 契约扩展，以及 25 个 Module 与全局参数的八语言元数据（约 220 个参数 × 2 项文本 × 8 种语言），
另有 16 个内置应用目录条目的显示名与简介补 6 种语言。
主要风险是翻译量与准确性，以及既有 `CONSOLE-R-*` 界面测试的迁移。

## 2. 里程碑与需求归属

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M1：外壳、主题与语言框架 | R-001—R-013、R-020—R-025、R-042—R-045 | 实施中；本地实现、单元与 CI 检查通过（R-021 随 M4 完成），finance e2e 未执行 |
| M2：参数展示元数据与目录文本 | R-030—R-035、R-047、R-050 | 实施中；本地实现与门禁通过（R-035 前端换算已随 M3 验证），待提交前计算 Module revision |
| M3：Module 与全局设置页 | R-036—R-041 | 实施中；本地实现、单元测试与模拟 API 浏览器检查通过，R-041 finance e2e 未运行 |
| M4：页面重做 | R-014—R-019、R-026—R-029、R-051—R-067 | 实施中；本地实现、单元测试与模拟 API 浏览器检查通过，finance e2e 未运行 |
| M5：验收与文档收口 | R-046、R-048—R-049 | 实施中；R-048、R-049 完成，R-046 本地扫描通过；finance 验收部分执行，受 B1—B3 阻塞 |
| M6：Element Plus 整体重做 | R-068 | 实施中；2026-11-27 用户确认整体重做、分批交付。第 1 批：外壳与导航、登录入口、对话框、任务抽屉、通知；第 2 批：概览、Module、配置；第 3 批：部署、任务、审计、网络、维护等其余页面 |

M2 可与 M1 并行；M3 依赖 M1 与 M2；M4 依赖 M1。

## 3. 里程碑内容

### M1：外壳、主题与语言框架

验收：设计 §2、§3、§4、§7。

- [x] 颜色变量（`web/src/theme.css`）、三档主题、对话框/确认/通知组件；字面颜色、两套配色对比度、依赖与内联资源检查在 `npm test`（`style-contract.test.ts`）。
- [x] 登录前入口卡片与登录后侧边栏外壳；`#/w/<workspace>/<page>` 地址、旧地址兼容与访问守卫；维护页拆为「备份与快照」「宿主」，启停与本地管理员并入 Module 页标签。
- [x] 任务抽屉、通知、确认对话框分级、会话标签、会话失效后原地重新登录、断网提示、未保存修改拦截。
- [x] 文本按页面拆分到 `web/src/i18n/pages/`，界面 371 键与错误码 191 条补齐八种语言；键集合、语言匹配（与门户同一组用例）与 `Intl` 格式化测试。
- [x] 应急页八种语言与三档主题，仍独立打包（6.3 kB）。
- [x] 列表首次加载骨架屏与统一空状态（R-021）：随 M4 完成（`SkeletonList`、`EmptyState`），用于概览、Module、网络、快照、备份、本地管理员、任务与审计。
- [ ] finance 浏览器 e2e：R-009、R-011、R-013、R-023。

### M2：参数展示元数据与目录文本

验收：设计 §6.2。

- [x] 每个 Module 目录新增随包发布的 `presentation.yml`（设计 §6.2 说明为何不放进 `module.yml`），全局参数用嵌入的
  `internal/runner/globals.presentation.yml`；严格解码，未知键、词表外分组/格式、错误单位、未声明参数、非界面语言与空文本拒绝加载。
- [x] `ConfigField` 增加 `label`、`help`、`group`、`format_hint`、`units`、`advanced`；`anasd` 按 `Accept-Language` 选语言（与门户同一匹配规则），
  八语言原文不出进程；OpenAPI 与 `web/src/api/schema.d.ts` 已重新生成，控制台读取与保存配置时发送界面语言。
- [x] 26 个 Module 与 18 个全局参数共 246 项补齐分组与八语言名称、说明（作者稿与生成脚本在本机临时目录，产物是各 `presentation.yml`）。
- [x] 18 个内置应用目录条目的 `display_name` 与 `summary` 补齐 zh-TW、ja、ko、fr、de、es；门禁 `TestBuiltinCatalogEntriesNameAndSummaryInEveryLanguage`。
- [x] 同步[应用目录设计](../../docs/architecture/app-catalog-design.md)、门户技术文档（中英）、[Module 开发规范](../../docs/developer/module-development.md)与[配置参考](../../docs/reference/configuration.md)（含英文）。
- [x] R-033 范围：2026-11-03 用户确认只覆盖全局参数；`identity.*`、`dynamic_dns.*`、`rollback.*` 等结构化字段不纳入（需求措辞已改）。
- [x] R-035 服务端部分已成立（校验不读取展示信息）；前端换算随 M3 实现并由 `controls.test.ts` 验证。为此 `units` 增加 `B`，并约定
  `int` 参数以第一项为存储单位（`TestBuiltinIntSizesAndDurationsDeclareStoredUnit`）；`user_portal` 三个 JSON 数组参数去掉了 `json_object`
  展示格式（`TestBuiltinJSONObjectDefaultsAreObjects`）。
- [ ] 提交前运行 `scripts/ci/module-revisions.sh --write`：新增 `presentation.yml` 与目录文本会改变 Module 内容，revision 由该脚本统一计算。

### M3：Module 与全局设置页

验收：设计 §6.3、§6.4。

- [x] 形态到控件、来源到默认值显示、影响到标记与流程的映射及单元测试（`web/src/config/controls.ts`、`controls.test.ts`）。
- [x] 分组、高级折叠、搜索；保存栏、修改对比抽屉、数据迁移按输入工作区名确认、版本冲突后重放本地修改并标出对方也改过的参数（`SettingsForm.vue`）。
- [x] 全局设置页与 Module 页「设置」标签复用同一表单；Module 的启用与停用留在 Module 管理，设置页不再选择 Module。
- [x] 变更计划含执行方式 `update-modules-then-apply` 时，确认抽屉在保存前提示先“更新 Module”再应用。
- [ ] finance 浏览器 e2e：R-041（含真实版本冲突与数据迁移确认）。

### M4：页面重做

验收：设计 §5。

- [x] 概览、Module 列表与详情、部署步骤条、网络、备份与快照、宿主、任务、审计、访问与证书（设计 §5 已按实现改写）。
- [x] Module 列表与详情显示应用目录的显示名与简介：`ModuleState.applications` 由服务端按 `Accept-Language` 解析（R-051）。
- [x] 接口补充：`GET /audit-events` 增加 `type`、`actor`、`outcome`、`since`、`until`，在分页前筛选（R-029）；
  `GET /system` 增加 `certificate_expires_at`（R-014）。均为只读字段或查询参数，不新增路由。
- [x] 顶栏运行中任务数与完成/失败通知（`shell/jobs.ts`，只在会话开始读一次任务列表，之后订阅单个任务事件，不轮询）。
- [x] 高危确认统一为输入 workspace 名称：部署风险变更（原确认词 `APPLY`）、Incus 供给与镜像清理；快照/备份恢复与删除、回滚
  在控制台只生成命令或预览，不在浏览器执行。
- [x] 2026-11-11 用户确认：生成部署计划创建的计划任务只跟踪、不打开任务抽屉（计划随响应返回，抽屉会遮住差异表）；
  已写入 R-015 的例外。
- [x] 浏览器直接打开的地址出错时显示本地化 HTML 错误页，不再显示 problem JSON（R-052，2026-11-12 用户要求）。
- [x] 2026-11-12 nans 首装反馈：引导阶段 Module 选择页与配置分页（R-053）；选项显示名与两栏排版（R-054）；部署失败显示失败的
  Module（R-055）。同批服务端修正：只在 ACME 证书时发送 HSTS（`CONSOLE-R-156` 改措辞）；部署成功后才进入 enrollment
  （`CONSOLE-R-089` 改措辞）；Module 列表与图标在引导阶段可读。
- [x] 2026-11-29 nans 验收：IAM 按协议分开指定（R-064 的配置接口与 runner 部分）。用本地源码交叉编译的 `anas`
  （sha256 前缀 `0efbcc22b8d0a16a`）与带预编译 Hook 的源码 Module 树，在 `~/anas-iam-split-20261129` 下建临时 workspace，
  只跑 init/lock/plan/render，不启动容器、不触碰 `/data`。通过：单 IAM（llng）plan/render 不变，llng 看到全部 OIDC
  客户端；旧版 `anas`（`b3f4a806`）生成的锁由新版 plan 接受；`oidc_provider: casdoor` + `saml_provider: llng` 时
  nextcloud 绑定 casdoor，锁仍写 `provider: casdoor`，llng 看到的客户端列表为空、拿不到 Nextcloud 注册与密钥，
  门户归 casdoor；`provider` 与不同的 `saml_provider` 冲突、未选中的第二个 IAM、`nextcloud.iam_protocol: saml`、
  只配 `saml_provider` 时缺 OIDC IAM 均按预期报错。发现并已修：未绑定的 IAM 原先能看到并注册另一个 IAM 的客户端。
  未覆盖：真实容器登录、控制台选择页（现有 Module 没有 SAML 消费方，SAML 一侧无法端到端验证）。另见既有问题：casdoor
  与 meshcentral 同时部署时 render 报 `CAEP requires directory anchor sub`，旧版同样复现，与本次改动无关。证据：
  nans `~/anas-iam-split-20261129/out/`。
- [ ] nans 验收第七轮：首次 apply 在 calculate 阶段失败：`nextcloud` 的 calculate Hook 写共享键 `APPS_LIST`，与
  `meshcentral` 冲突。官方目录中的 Module 包仍使用 2026-10-14 已从核心删除的 `APPS_LIST` 协作协议，与当前核心不兼容；
  需发布基于当前仓库的 Module 包后才能在 nans 完成部署（阻塞）。已修：该类失败原因在任务中可见；动态 DNS 提供者随
  选择写入（R-065）。发现：plan 不执行 calculate Hook，这类不兼容到 apply 才暴露。
- [x] nans 验收第六轮：控制台 Module 更新任务 78 秒后失败，命令行同操作成功——服务沙箱 `ProtectHome=read-only` 使
  `~/.cache/anas` 不可写；服务单元改为 `CacheDirectory=anas` + `ANAS_MODULE_CACHE=/var/cache/anas/modules`。任务事件与
  失败原因可见（R-067）。
- [x] nans 验收第五轮（全面检查首次部署）：用 nans 当前配置建临时 workspace，`anas module update` 后 `anas plan` 通过，
  IAM=llng、三个 DNS 引擎均为 cloudflare 且凭据共用；剩余问题：引导阶段无法刷新 Module 锁（R-066 已修）、freeradius 与
  netbird 为开发中 Module 却可直接选择（R-065 标注）；apply 未在临时 workspace 执行（会占用与正式部署相同的端口）。
- [x] nans 验收第四轮：部署提示“Module 依赖解析失败”的原因是选择页没有写 `identity.iam.provider`（R-063、R-064）；
  IAM 互斥在界面与配置接口两层检查（R-064）；logo 去边框、按圆角裁切并垫底色（R-060 改措辞）。
  发现：控制台添加 samba_dc 时不能填写其 `domain`（`immutable`，首次部署前也被锁定），只能用默认值；待定。
- [x] nans 验收第三轮：选择页保存按钮改为主按钮样式；Nextcloud `phone_region` 留空时取全局地区格式的国家（hook 推断，
  删除静态默认 `CN`，Module 需升 revision）；“生成部署计划”提示无权执行的原因是另一标签页/刷新轮换了 CSRF（R-062）；
  DNS 服务商统一在全局设置（R-061）。
- [x] nans 验收发现：Module 图标路由开放给引导会话，但引导令牌的路由清单漏了它（403）；作业取消同样遗漏。已补齐并新增
  `TestBootstrapTokenRoutesCoverBootstrapHTTPRoutes` 防止两份清单再不一致；旧会话需重新签发令牌才生效。
- [x] 2026-11-13 用户重新定义应用类：叶子可选、被依赖者为基础设施，按分类分组（R-059 改措辞）；Module 名称与简介八语言、
  卡片图标与门户主题一致（R-060）。
- [x] 2026-11-13 用户确认：缺少 IAM 等提供者时的提醒方案与 Collabora 作为 Nextcloud 附加组件（R-059）；不标推荐提供者。
- [x] 2026-11-13 nans 首装反馈第二轮：概览首次部署向导（R-057）；选择页应用在前、系统组件折叠，浏览器时区/语言一键填入，
  无修改可继续（R-058）；设置页前部只放必填无默认、不可修改与 DNS 项（R-040 改措辞）。
- [ ] nans 上的官方 Module 包是旧 revision，不含 `presentation.yml`，参数只显示键名、没有中英文名称与说明；需发布新的 Module 包。
- [x] 2026-11-13 用户确认补上：DNS 服务商凭据在 Module 分页填写，经敏感操作 `secrets.<KEY>` 存为共享 workspace 密钥（R-056）。
- [ ] finance 浏览器 e2e：R-014、R-015、R-019、R-026、R-028、R-029。

### M5：验收与文档收口

- [ ] finance 浏览器验收：浅色/深色 × 八种语言 × 390px/桌面，覆盖 e2e 条目。
- [x] 新增[界面语言支持](../../docs/reference/interface-languages.md)参考页（中英），侧边栏已加入；矩阵页的互链写在生成器
  `cmd/gen-module-docs`，重新生成时一并带入了工作区里他人未提交的 Module 变化（bookkeeping、gopeed、casdoor、samba_fs）。
- [x] 复核 `CONSOLE-R-*`（2026-11-11）：没有整条都是纯界面且被取代的条目，因此没有标记废弃。两条混合条目按 §7“改措辞”处理、
  编号不变：`CONSOLE-R-120` 去掉“Module 选择”（由 `CONSOLE-R-032` 与 `CONSOLEUX-R-008` 承担），`CONSOLE-R-182` 去掉
  “系统与审计”页名（由 `CONSOLEUX-R-008`、`CONSOLEUX-R-029` 承担），安全与只读约束保留。`CONSOLE-R-128`、`R-183` 只要求
  zh 与 en，仍然成立，八种语言由 `CONSOLEUX-R-042`—`R-044` 加强；首版要求 §6.1 页面表加注已被改版取代。
- [ ] 逐 ID 记录结果；全部通过后把稳定结论沉淀到设计文档并归档本计划。

## 4. 实施检查表

### CI 门禁

| 门禁 | 最近全绿提交 |
| --- | --- |
| `npm run build`（web） | 未提交；本地 2026-11-02 通过 |
| `npm run docs:check-requirements` | — |

### M1 本地验证（2026-11-02）

基线 HEAD `311362ee` 加本轮未提交改动；工作区仍有其他任务的未提交改动，未纳入本轮范围。

- `npm --prefix web run typecheck`、`npm --prefix web test`（24 文件 125 项）、`build:main`、`build:emergency`、`check:api` 通过。
- `go test ./internal/webui/... ./internal/api/...` 通过；`TestProblemCodesHaveConsoleMessagesInEveryLanguage` 改为逐语言检查八张错误码表，内嵌样式标记改为 `data-theme=dark`。
- 本机浏览器 + 模拟 API（仅本地临时文件，未入库）检查：浅色/深色、中文/德语/法语、1280px 与 390px 无横向滚动、窄屏导航抽屉、未保存修改拦截与放弃离开、会话失效后原地重新登录且草稿保留、未知 workspace/页面回到概览并提示。这是界面自检，不代替 finance e2e。
- 主包 491 kB（gzip 147 kB），改版前 242 kB（gzip 73 kB）；增量主要是八种语言的文本与错误码表。固定路由只登记 `main.js`，因此不按语言拆分加载。

| 需求 ID | 测试 / 审阅 | 结果（2026-11-02） |
| --- | --- | --- |
| CONSOLEUX-R-001 | `preferences.test.ts`；浏览器切换三档 | 通过 |
| CONSOLEUX-R-002 | `style-contract.test.ts` | 通过 |
| CONSOLEUX-R-003 | `style-contract.test.ts`（22 组颜色 × 浅/深） | 通过 |
| CONSOLEUX-R-004 | 审阅 | 2026-11-10 随 M4 完成，见 M4 本地验证 |
| CONSOLEUX-R-005 | `style-contract.test.ts` | 通过 |
| CONSOLEUX-R-006 | 审阅：未改服务端路由，地址全部为 hash | 通过 |
| CONSOLEUX-R-007 | `nav.test.ts`；浏览器入口卡片 | 通过 |
| CONSOLEUX-R-008 | 审阅：分组导航与页面集合 | 通过 |
| CONSOLEUX-R-009 | 本地浏览器 | 本地通过；finance e2e 未执行 |
| CONSOLEUX-R-010 | `nav.test.ts`；本地浏览器 | 通过 |
| CONSOLEUX-R-011 | 本地浏览器 390px | 本地通过；finance e2e 未执行 |
| CONSOLEUX-R-012 | 审阅：顶栏会话标签与 5 分钟横幅 | 通过 |
| CONSOLEUX-R-013 | 本地浏览器 + 模拟会话失效 | 本地通过；finance e2e 未执行 |
| CONSOLEUX-R-020 | 审阅：页面内错误与断网横幅 | 通过 |
| CONSOLEUX-R-021 | 审阅 | 2026-11-10 随 M4 完成，见 M4 本地验证 |
| CONSOLEUX-R-022 | 本地浏览器（设置页草稿） | 通过 |
| CONSOLEUX-R-023 | 原生模态 `dialog`；本地浏览器 | 本地通过；finance e2e 未执行 |
| CONSOLEUX-R-024 | 审阅：`theme.css` reduced-motion 规则 | 通过 |
| CONSOLEUX-R-025 | `messages.test.ts` | 通过 |
| CONSOLEUX-R-042 | `messages.test.ts` | 通过 |
| CONSOLEUX-R-043 | `messages.test.ts`、`preferences.test.ts` | 通过 |
| CONSOLEUX-R-044 | `messages.test.ts`、`problems.test.ts`、Go 错误码门禁 | 通过 |
| CONSOLEUX-R-045 | `messages.test.ts`；审计时间、计划到期、备份大小已改用 `Intl` | 通过 |

R-004 不在 M1 归属内，记录在此只为说明现状。顶栏“运行中任务数”已随 M4 的 R-015/R-016 实现。

### M2 本地验证（2026-11-03）

基线 HEAD `90750a9b` 加本轮及 M1 未提交改动；工作区另有他人未提交改动（含新增的 bookkeeping、mail 相关文件）。

| 需求 ID | 测试 / 审阅 | 结果（2026-11-03） |
| --- | --- | --- |
| CONSOLEUX-R-030 | `configschema` 与 `runner` 的 presentation 测试 | 通过 |
| CONSOLEUX-R-031 | `TestPresentationFileRejectsUnknownKeysAndVocabulary` | 通过 |
| CONSOLEUX-R-032 | `TestBuiltinParametersHaveCompletePresentation`（26 个 Module，228 项） | 通过 |
| CONSOLEUX-R-033 | 同上（全局 18 项） | 通过（范围按 2026-11-03 确认限定为全局参数） |
| CONSOLEUX-R-034 | `TestGetConfigLocalizesFieldPresentationFromAcceptLanguage`；`web/src/api/config.test.ts` | 通过 |
| CONSOLEUX-R-035 | 审阅：校验路径不读取展示信息；`web/src/config/controls.test.ts` 换算用例 | 通过（前端部分 2026-11-10 随 M3 验证） |
| CONSOLEUX-R-047 | 审阅：前端只读取 `ConfigField` 的单语文本，无 Module 字典 | 通过 |
| CONSOLEUX-R-050 | `TestBuiltinCatalogEntriesNameAndSummaryInEveryLanguage`（18 条） | 通过 |

- `go test ./internal/configschema ./internal/application ./internal/api/... ./internal/appcatalog ./internal/modulepackage ./internal/moduledocs ./internal/webui ./cmd/...` 通过；`go run ./cmd/gen-module-docs --check` 通过。
- 完整 `go test ./internal/runner` 有 4 项失败，均与本轮无关：3 项是 macOS 上“managed temporary storage requires a local Linux filesystem”的已知平台限制；
  `TestBundledParameterSchemaEvidenceInventory` 的差异只有他人新增的 `bookkeeping.*` 约束。需在 Linux 上复验完整 Runner 门禁。
- 前端：`typecheck`、`npm test`（125 项）通过。

### M3 本地验证（2026-11-10）

基线同 M2，另加本轮未提交改动。浏览器检查使用本机模拟 API（数据由内置 Module 的真实 `GET /config` 结果导出），不是 finance 验收。

| 需求 ID | 测试 / 检查 | 结果（2026-11-10） |
| --- | --- | --- |
| CONSOLEUX-R-036 | `controls.test.ts` 控件选择；浏览器检查开关、分段、单位、列表、成对值、JSON、时区建议与域名完整地址 | 通过 |
| CONSOLEUX-R-037 | `controls.test.ts` 默认来源与必填；浏览器检查默认值、继承与恢复默认 | 通过 |
| CONSOLEUX-R-038 | `controls.test.ts` 影响标记与只读判定；浏览器检查只读原因与操作指引 | 通过 |
| CONSOLEUX-R-039 | 浏览器检查：敏感字段只显示已设置/未设置，替换后浏览器存储只有语言偏好 | 通过 |
| CONSOLEUX-R-040 | `controls.test.ts` 分节顺序、高级折叠与搜索 | 通过 |
| CONSOLEUX-R-041 | `controls.test.ts` 修改列表与冲突重放；`model.test.ts` 新增响应式回归用例；模拟 API 下确认抽屉、412 冲突重载与保存后跳转部署页 | 本地通过；finance e2e 未运行 |

- 前端：`typecheck`、`npm test`（132 项）、两个构建与 `check:api` 通过。`main.js` 548 kB（gzip 160 kB），超过 Vite 500 kB 提示线，主要来自八种语言文本。
- Go：`configschema`、`application`、`api/httpapi`、`webui` 通过；`runner` 的 presentation 测试通过。
- 浏览器检查中发现并修复：草稿新增键不触发界面更新（`documentValue` 用 `hasOwnProperty` 读取 Vue 响应式对象不被追踪）。

### M4 本地验证（2026-11-10）

基线同 M3，另加本轮未提交改动。浏览器检查使用本机模拟 API（不入库），不是 finance 验收。

| 需求 ID | 测试 / 检查 | 结果（2026-11-10） |
| --- | --- | --- |
| CONSOLEUX-R-004 | `components.test.ts` 状态徽章同时输出符号与文字；审阅各页状态改用 `StatusBadge` | 通过 |
| CONSOLEUX-R-014 | 模拟 API：概览卡片、待处理列表与跳转；`TestOpenAPISystemCertificateAccessContract` | 本地通过；finance e2e 未运行 |
| CONSOLEUX-R-015 | `jobs.test.ts`；模拟 API：启停确认后打开任务抽屉、顶栏计数 | 本地通过（计划任务例外 2026-11-11 已确认）；finance e2e 未运行 |
| CONSOLEUX-R-016 | `jobs.test.ts` 终态只通知一次；`components.test.ts` 失败通知保留 | 通过 |
| CONSOLEUX-R-017 | `components.test.ts` 影响列表；模拟 API：行内停止列出实际操作链、应用前列出受影响 Module | 通过 |
| CONSOLEUX-R-018 | `components.test.ts` 未输入名称时确认按钮禁用；`deployment/model.test.ts` 风险确认改为 workspace 名 | 通过 |
| CONSOLEUX-R-019 | 模拟 API：生成计划与查看本地管理员密码在对话框内重新认证后继续 | 本地通过；finance e2e 未运行 |
| CONSOLEUX-R-021 | 审阅：列表首次加载骨架屏与空状态下一步说明 | 通过 |
| CONSOLEUX-R-026 | `modules/model.test.ts` 差异分组与移除置顶；模拟 API：三步流程与差异表 | 本地通过；finance e2e 未运行 |
| CONSOLEUX-R-027 | 审阅与模拟 API：详情标签按内容显示，破坏性命令只显示 CLI 命令 | 通过 |
| CONSOLEUX-R-028 | 模拟 API：无宿主动作服务时整页说明原因；确认对话框列出变更并要求输入名称 | 本地通过；finance e2e 未运行 |
| CONSOLEUX-R-029 | `TestAuditListFiltersByTypeActorOutcomeAndTimeBeforePagination`；`audit/model.test.ts`；模拟 API 筛选 | 本地通过；finance e2e 未运行 |
| CONSOLEUX-R-051 | `TestModuleReadRoutesExposePublicStateAndConfigETag`、`TestModuleManagementEnableDisableUsesManagedConfigCAS`、`api/modules.test.ts` | 通过 |
| CONSOLEUX-R-052 | `TestBrowserNavigationErrorsRenderAnHTMLPage`（2026-11-12 用户要求：页面出错不显示 JSON） | 通过 |
| CONSOLEUX-R-053 | `TestModuleSelectionReadsAreOpenInBootstrap`、`modules/selection.test.ts`、`nav.test.ts`；本机预览（真实 config/Module 路由 + 临时 workspace）：选中记账连带 Traefik/Lego、`iam` 提示、保存后转到配置分页、390px 无横向滚动 | 本地通过；nans e2e 未运行 |
| CONSOLEUX-R-054 | Go `options` 投影经本机预览核对（DNS 服务商 22 项、ddns_go 获取方式中文名）；`vitest` 全部通过；浏览器核对两栏排版、语言名与时区偏移 | 本地通过；nans e2e 未运行 |
| CONSOLEUX-R-055 | `TestPublicJobErrorNamesFailedModuleAndStepOnly`、`TestFailedJobKeepsActivationFailureLocation`、`TestActivationFailureNamesTheFailedModule`、`api/problems.test.ts` | 通过 |
| CONSOLEUX-R-056 | `TestWorkspaceConfigDNSCredentials`（设置、未知凭据拒绝、清除、响应不泄露）、`config/controls.test.ts`；本机预览：lego 分页填写测试令牌 → 确认对话框 1 项 → 保存后三个 DNS 引擎均显示已设置 | 本地通过；nans e2e 未运行 |
| CONSOLEUX-R-057 | 本机预览：引导阶段概览显示三步与“前往部署”；无证书时显示“还没有证书” | 本地通过；nans e2e 未运行 |
| CONSOLEUX-R-058 | `config/controls.test.ts`（主次字段划分）；本机预览：应用在前、系统组件折叠计数、浏览器时区按钮、无修改可继续 | 本地通过；nans e2e 未运行 |
| CONSOLEUX-R-059 | `modules/selection.test.ts`（叶子/基础设施/附加组件分组、能力标签、契约默认提供者与数据库归入基础设施）；本机预览：缺少 IAM 提示与提供者对话框、概览第 1 步 | 本地通过；nans e2e 未运行 |
| CONSOLEUX-R-060 | `TestBuiltinParametersHaveCompletePresentation`（28 个 Module 的名称与简介八语言齐全）、`TestModuleIconUsesThePortalThemeFirst` | 通过；修改了 28 个 Module 的 `presentation.yml`，发布前需按 Module revision 规则升 revision |
| CONSOLEUX-R-061 | `TestWorkspaceConfigDomainDNSProvider`、`TestEnginesInheritTheDeploymentDNSProvider`、`config/controls.test.ts` | 本地通过；nans e2e 未运行 |
| CONSOLEUX-R-062 | `go test ./internal/api/httpapi`（授权映射）；nans 审计中复现 `csrf_mismatch` 后修正 | 本地通过；nans e2e 未运行 |
| CONSOLEUX-R-063 | `go test ./internal/api/httpapi`；nans 复现：MeshCentral 需要 IAM 但未设置 `identity.iam.provider` | 本地通过；nans e2e 未运行 |
| CONSOLEUX-R-064 | `TestWorkspaceConfigRejectsTwoIAMProviders`、`TestWorkspaceConfigAcceptsIAMProviderFromConsole`、`TestConsoleIAMSelectionAcceptsConfiguredPair`、`modules/selection.test.ts`（含 `splitIAMProviders`） | 本地通过；2026-11-29 按协议分开指定 IAM 后改写需求并重跑单元，nans e2e 未运行 |
| CONSOLEUX-R-065 | `modules/selection.test.ts`（规则驱动的互斥与配置路径）、`go test ./internal/api/httpapi` | 本地通过；nans e2e 未运行 |
| CONSOLEUX-R-066 | `TestBootstrapTransactionMayRefreshTheModuleLock`、`TestBootstrapTokenRoutesCoverBootstrapHTTPRoutes`；nans 临时 workspace：`module update` 后 `plan` 通过 | 本地通过；nans e2e 未运行 |
| CONSOLEUX-R-067 | `TestPublicJobErrorExplainsModuleUpdateFailures`、`jobs/model.test.ts` | 本地通过；nans e2e 未运行 |

- 前端：`typecheck`、`npm test`（28 文件 143 项）、两个构建与 `check:api` 通过。`main.js` 657 kB（gzip 195 kB）。
- Go：`api/httpapi`、`application`、`appcatalog`、`webui` 与 runner 的 Module 测试通过。
- 浏览器检查中发现并修复：任务完成会让部署页丢弃刚生成的计划（任务完成曾递增 `configRevision`）；Module 设置标签在
  390px 下嵌套卡片溢出 7px。
- `WorkspaceLifecycle.vue` 保留为 Module 列表下方的多 Module 启停区：临时存储测试 `TEMP-T-010` 依赖该组件。

### M5 本地检查（2026-11-11）

- R-046 预检：本机模拟 API 上 8 种语言 × 桌面（1009px）与 375px，逐页（概览、全局设置、Module 列表、详情四个标签、部署、网络、
  备份、宿主、任务、审计、访问）检查元素是否越出视口右边缘与按钮文字截断。发现并修复两处：审计页在桌面宽度被长审计详情撑宽
  （页面区块作为 grid 子项缺 `min-width: 0`）；375px 下「命令」标签的 CLI 命令行不换行。修复后全部通过。深色与浅色抽查德语
  概览与 Module 列表。这是预检，不代替 finance 验收。
- R-048：审阅参考页所列文件、函数与测试名均存在。
- R-049：见 M5 检查表。

### e2e 执行记录

| 需求 ID | 脚本/入口 | 环境与基线 | 日期 | 结果 |
| --- | --- | --- | --- | --- |
| CONSOLEUX-R-009 | 手工 | finance 浏览器（Chrome，经 SSH 隧道）；anasd-finance `0.0.0-native.20261111.4`，基线 HEAD `feb3934a` 加未提交改动 | 2026-11-11 | 通过：刷新、后退、前进与直接打开地址保持同一 workspace 与页面；未知 workspace 回到概览并提示 |
| CONSOLEUX-R-011 | 待新增 | finance 浏览器 | — | 未运行 |
| CONSOLEUX-R-013 | 待新增 | finance 浏览器 | — | 未运行 |
| CONSOLEUX-R-014 | 手工 | finance 浏览器（Chrome，经 SSH 隧道）；anasd-finance `0.0.0-native.20261111.4`，基线 HEAD `feb3934a` 加未提交改动 | 2026-11-11 | 部分通过：修复后概览逐卡加载，部署、任务、备份、证书卡片与跳转正确；Module 卡片因 Module 接口 500（见阻塞 B1）未显示 |
| CONSOLEUX-R-015 | 手工 | finance 浏览器（Chrome，经 SSH 隧道）；anasd-finance `0.0.0-native.20261111.4`，基线 HEAD `feb3934a` 加未提交改动 | 2026-11-11 | 部分通过：`按锁同步` 后自动打开任务抽屉并显示实时事件、顶栏计数，Esc 关闭后焦点回到按钮；结束通知未验证（任务被阻塞 B3） |
| CONSOLEUX-R-019 | 待新增 | finance 浏览器 | — | 未运行 |
| CONSOLEUX-R-023 | 待新增 | finance 浏览器 | — | 未运行 |
| CONSOLEUX-R-026 | — | finance 浏览器（Chrome，经 SSH 隧道）；anasd-finance `0.0.0-native.20261111.4`，基线 HEAD `feb3934a` 加未提交改动 | 2026-11-11 | 阻塞：B1 |
| CONSOLEUX-R-028 | 手工 | finance 浏览器（Chrome，经 SSH 隧道）；anasd-finance `0.0.0-native.20261111.4`，基线 HEAD `feb3934a` 加未提交改动 | 2026-11-11 | 通过：anasd-finance 无宿主动作服务，宿主页整页说明原因、无禁用控件 |
| CONSOLEUX-R-029 | 手工 + API | finance 浏览器（Chrome，经 SSH 隧道）；anasd-finance `0.0.0-native.20261111.4`，基线 HEAD `feb3934a` 加未提交改动 | 2026-11-11 | 通过：时间、操作者、事件前缀、结果组合筛选正确，空结果有下一步说明；带筛选的服务端分页 4+1 条正确；页面「加载更多」未触发（finance 仅 36 条，页大小 50） |
| CONSOLEUX-R-041 | — | finance 浏览器（Chrome，经 SSH 隧道）；anasd-finance `0.0.0-native.20261111.4`，基线 HEAD `feb3934a` 加未提交改动 | 2026-11-11 | 阻塞：B1 |
| CONSOLEUX-R-046 | 待新增 | finance 浏览器 | — | 未运行 |
| CONSOLEUX-R-068 | 手工（内置浏览器） | nans.lan，发布包 `0.0.0-native.20261127.10`（第 1 批：外壳、登录入口、对话框、任务抽屉、通知） | 2026-11-27 | 部分通过：登录入口在真实 CSP 下渲染正常、无 CSP 报错；登录后的外壳、导航、对话框未在浏览器中走（需要用户输入令牌）；第 2、3 批未开始 |

finance 验收发现（2026-11-11）：

- 已在本轮修复并在 finance 复验：概览改为逐卡加载，慢数据源只让本卡显示「正在读取…」；运行状态为「部分异常」时列入待处理；
  对话框关闭后焦点回到触发元素（异步打开的任务抽屉原先因按钮请求期间被禁用而丢失焦点，且 Chrome 对无用户手势打开的对话框
  不接受取消 Esc，需在所有关闭路径恢复焦点）。
- 阻塞 B1：finance workspace 锁定本地 bundle（`bundle:*`），没有 `.anas/module-view.json`，anasd 读取配置 schema 失败
  （`config_schema_unavailable`），全局设置、Module 列表与详情、计划都不可用。`module sync` 只支持 OCI 来源。
- 阻塞 B2（后端，自 `d7403c02` 起）：列出快照时对每个快照做完整校验，逐个哈希约 3 GB 的镜像归档，finance 上单次超过数分钟，
  且持有 workspace 共享锁，期间写任务拿不到独占锁。
- 阻塞 B3（后端）：anasd 重启时运行中的写任务被标记 `needs_compensation_check`，之后同一 workspace 的写任务全部排队；
  没有 API 或 CLI 清除该标记。finance 当前因本轮重启处于此状态（`job_776bfa98`），另有 3 个排队的 `module.sync`。
- 待改进：审计「事件」按前缀匹配但无提示；任务页没有取消排队任务的入口。

### 文档同步

| 文档 | 状态 |
| --- | --- |
| [管理控制台界面改版设计](../../docs/architecture/console-redesign.md) | 已更新：M1、M3、M4 已实现部分；§2.2 地址、§4 确认与任务跟踪、§5 页面按实现改写 |
| [服务生命周期指南](../../docs/guide/service-lifecycle.md)（含英文） | 已更新：行内启停与多 Module 启停区、Module 详情地址 |
| `api/openapi.yaml` | 已更新：`ModuleState.applications`、审计筛选参数、`certificate_expires_at` |
| `web/README.md` | 已更新：外壳、主题、语言与检查 |
| 界面语言支持参考页 | 待 M5 |
| Module 接入规范、配置参考（含英文） | 已更新：presentation.yml、配置 API 展示字段、`B` 单位与存储单位约定 |
| 应用目录设计、门户技术文档（目录文本语言范围） | 已更新 |
| [应用目录要求](../requirements/app-catalog.md) `APPCAT-R-040` 措辞与 §1.1 | 已更新，指向 `CONSOLEUX-R-050` |
