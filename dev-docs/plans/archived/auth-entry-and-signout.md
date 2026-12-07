---
doc_type: plan
status: done
created: 2026-10-31
updated: 2026-12-07
---

# IAM 登录入口与后台登出实施计划

> 2026-12-06 用户决定删除 Casdoor 与 Authelia Module，LLNG 是唯一 IAM Provider。下文 Casdoor 相关待办不再执行，其历史证据保留但不计入 LLNG 验收；Casdoor 专属判据的处理以配对需求为准，未标记为通过。

2026-11-02 重新打开：以下旧实现说明及验收表保留历史基线，新范围以末尾本轮记录为准。

规范来源：[需求矩阵](../../requirements/auth-entry-and-signout.md)。用户已确认入口变更。复杂度中等：配置调整默认 Application 和恢复组织的明确 Application；通过 Casdoor 原生 `pageHtml` 扩展补一个固定用途的页面脚本，观察原生单页路由并核对当前 IAM 会话后返回冻结门户。没有新服务、依赖、用户副本或协议签发逻辑。登出只改变展示，复用既有中央注销及隐藏 Module 桥，保留成功判据和失败重试。

固定 Casdoor 3.143.0 源码核对发现：普通 `/login` 的默认应用原为 `app-built-in`，组织不同使 ANAS 账号无法在该入口登录；原生登录完成进入 IAM `/apps` 页，`homepageUrl` 本身不是自动跳转配置。扩展仅在顶层的 `/`、`/apps`、`/login`、`/login/anas` 核对原生 get-account，ANAS 且无禁用/删除/需改密标志才转向冻结门户 URL；其他路径和恢复用户不跳转。原生 OAuth/SAML 回调不参与扩展。已有会话直接打开 IAM 管理首页仍遵循原生管理页；本项保证独立目录登录完成后的去向，不把所有 IAM 管理页面替换成门户。

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M1：LLNG 目录登录入口 | R-001 | 已完成；2026-12-07 nans AUTHUX-T-011 通过（r18 `authux-t011g`，r19 `authux-t011j`） |
| M2：LLNG 入口登录后直接进入门户 | R-002 | 已完成；2026-12-07 nans AUTHUX-T-011 通过 |
| M3：退出首页与临时结果 | R-003 | 已完成 |
| M4：门户向 LLNG 传递语言及改密入口提示 | R-004 | 已完成；门户侧 AUTHUX-T-004，LLNG 侧显示与改密入口 2026-12-07 nans AUTHUX-T-011 通过 |
| M5：LLNG 识别 AD 532/773 并页内改密 | R-005 | 已完成；2026-12-06 确认页内改密不转门户；2026-12-07 LLNG r19 补丁 0002 后 AUTHUX-T-012 全部通过 |
| M6：主动退出抑制与迟到结果 | R-006 | 已完成 |
| M7：临时回执与重试 | R-007 | 已完成 |

## 实现检查表与 E2E 记录

| 需求 ID | 脚本/入口 | 环境与基线 | 日期 | 结果 |
| --- | --- | --- | --- | --- |
| AUTHUX-R-001 | AUTHUX-T-001/002/003、finance 匿名原生表单核对 | 下述固定制品；ln 专属 Samba/Casdoor、finance:10000 | 2026-10-31 | 通过：根入口、普通 login、明确目录入口均选择 ANAS；记住 Built-in 的普通根访问也恢复目录入口；原生目录身份不能登录恢复组织；假恢复管理员仍有原生管理权限；生产仅匿名核对，不提交生产凭据 |
| AUTHUX-R-002 | AUTHUX-T-002/003 | 同上 | 2026-10-31 | 通过：真实目录登录经原生 /apps 返回固定门户，无 token/任意 returnUrl；恢复管理员及真实门户 OAuth 保留目标；需改密/禁用/删除、协议路径和迟到响应的反例由页面测试验证；生产扩展回读与固定目标核对通过 |
| AUTHUX-R-003 | AUTHUX-T-002/003、原门户/LLNG 界面回归、finance 匿名退出 | 同上 | 2026-10-31 | 通过：本地、IAM、Module 各阶段均不显示进度；严格确认后才提示成功，失败重试/主页可用；真实 IAM 与门户保护 API 确认已退出，另一浏览器仍在线；生产匿名 IAM/Nextcloud/Immich 均确认退出，主页面导航 0 次 |

- [x] 配置、页面反例和旧 OIDC/门户回归；相关 Go 包及 vet 通过，最终五组浏览器回归 85/85，无跳过。
- [x] ln 专属 Docker 的真实目录登录、恢复管理员、固定门户、退出及另一浏览器隔离 11/11。
- [x] finance:10000 定向部署、原生扩展与配置回读、生产匿名浏览器 8/8；初始门户仅 1 次主文档请求，IAM 检查留在隐藏 iframe。
- [x] finance 两个目标健康，其余 39 个容器严格快照相同；仅授权配置文件和门户镜像变化；保留回退。
- [x] ln 本轮及上轮专属容器、socket、netns、引擎和假域凭据清理完毕；默认 Docker 配置与身份核对通过，运行状态差异如后文记录。
- [x] 最终文档生成、需求覆盖与状态门禁、全量文档构建通过；证据摘要已封存。

## 源码与制品基线

从 `37121d17` 导出独立源码，叠加本任务 Casdoor Hook 和门户变更，锁定 Go 1.26.6 和原依赖；未把当前工作树中其他任务的依赖升级或 Module 改动带入生产。冻结树共 3135 个文件，清单摘要见下表。完整 Dockerfile/远程仓库发布未执行：门户在已验证运行镜像上离线替换可执行文件；Casdoor 使用原 r12 镜像，仅更新原生配置与冻结 Hook，没有新增 Go 服务端补丁。

| 制品 | SHA-256 |
| --- | --- |
| source-manifest.json | `dfa79d5dea123e6f5c0e2fbda3ba1ffdde231641190c24a243bcadd3d92ef879` |
| portal-binary | `ac4a47bfa7bc7e5c8878b1f8e4ec3be763fd9bca2c7b8c86e3c75dbb6456665f` |
| casdoor-hook | `8efc212f54f4d0784e9b490cbdaddf475c924dd6d9a64efae4f7c272dc542c64` |
| portal-entry.js | `714e501abfd6a12a3fa2db49370d056d5cdda6734a436f043e3f2180c4fae807` |
| finance 门户镜像 | `4e5c9f6f08f8936701db1e83878a8fb5b7a66ee303ed53bcf35efb5ea65aaca6` |
| finance Casdoor 镜像（未变） | `24b118d6aeb1d3235ef176320508aa66958c02249c6bd54688a62445c56394bd` |
| 原生测试及生产 Casdoor /server | `437db9325c25f20576bb8d518c862044e17a6b93d05f5c7d50dc1ac059cbda34` |

finance 活动 deployment 仍为 `20261030T045229Z-5a28887a`。门户旧镜像 `217fea1bc89b80be091b85bdbaaba870cbe0c3bc0e9f98cc615051e9acbaedf5` 保留为 `anas-local/finance-auth-entry-20261031:rollback`。Casdoor 四个文件备份位于 `/home/whl/anas-finance-auth-entry-20261031/casdoor-backup-retry4/`；仅改 `.env` 的恢复 URL、`conf/app.conf` 的默认应用、`conf/init_data.template.json` 的两处 pageHtml 与恢复组织默认应用，以及 `.hook.bin`。其他模板字段、Compose、门户配置和 local-admin registry 摘要一致。恢复用户名、密码来源和权限不变；CLI 从 Module env 解析恢复 URL，无需重写 registry。

## 失败历史与验证边界

1. 先前将登录后页面当作根路由、提出服务器补丁，后用原生浏览器确认实际为 `/apps`；已撤回该方案，改为原有 pageHtml 扩展，无 Casdoor 重建。早期假目录未带隐藏门户条目，补齐后重测；长时间等待远程执行审批触发旧测试控制器期限，旧栈已自行清理，新一轮完整重建并通过。登录后跨页跳转会释放浏览器响应体，原生驱动改为读取公开请求组织/应用并以真实门户及 IAM API 核验成功，没有把单独 HTTP 200 当作登录成功。
2. 本地受限监听、初始命令目录/文件选择错误及远程审批超时均保留在外部证据，不计为产品通过。最终 Go 回归与正确五组浏览器 85 项通过；原生 11 项和生产匿名 8 项均无跳过。
3. 首次生产验收错误地要求 curl 的 `/login` 初始 HTML 标题为 ANAS。固定上游 `routers/theme_filter.go` 对此路径固定读取 Built-in 主题，前端稍后才按公开配置选择登录应用。三次候选因此自动回退；前两次不能从后来的输出补推全部失败细节，第三次直接记录已应用新配置与扩展但标题仍是 Built-in。最终改用原生 `jsonWebConfig.defaultApplication`、应用扩展回读及真实浏览器表单组织/应用判据；最后一次通过。浏览器渲染后的标题和表单均为 ANAS。一次重复启动命令被备份目录存在性守卫拒绝，未覆盖备份。
4. 生产浏览器入口检查只使用本地截获的假表单提交，没有向生产发送账号密码，也未登录真实生产用户；真实登录、恢复权限及另一浏览器保留由相同源码/二进制的 ln 原生测试覆盖。生产原生退出只在全新匿名浏览器验证；已登录 Module 会话清理由原有真实桥测试及本轮生产源界面桥回归覆盖，不声称本轮新建了生产已登录 Module 会话。
5. 生产门户切换后代理路由短暂返回 404，第二次就绪轮询全部 200、资源摘要一致。首次公网回环浏览器连接超时，改用专属 SSH 本地转发，浏览器结束即关闭；服务端 curl 另行使用实际 CA 验证 TLS，浏览器忽略私有 CA 不作为证书验收。
6. 最终配置审计首次把旧模板“未定义 pageHtml”错误还原为 null，修正比较程序后验证授权字段之外完全相同。未因此修改生产模板或放宽字段范围。
7. 一次自动审批拒绝输出远程日志尾部，原因是可能包含敏感内容；改为仅输出预先限定的公开结果、文件存在性、摘要和容器状态，检查继续完成，未导出该日志。

### ln 默认 Docker 的运行变化

严格运行快照对照为**失败**，不能写成“普通服务器运行状态完全不变”。41 个原容器的 ID、镜像、配置摘要和运行状态均一致，仅既有 `/ln-mesh-v2fly` 重启次数从测试前 510 增至结束时 522，启动时间随之变化；隔离引擎停止后后续只读核对仍增至 529，OOM 标记为 false。没有修改此服务，也没有向默认 Docker 发出写操作；历史事件查询为空，尚未证明重启原因，不能由时间关系推断或排除原因。本主题不修复既有 mesh 服务，保留该失败诊断；“不修改默认 Docker 容器”的配置/身份核对与三个产品要求均已通过，不用严格运行快照失败替换产品验收结论。

隔离清理回执为 socket removed、fake runtime removed、netns removed，专属 Docker/containerd unit inactive、cleanup_errors 为空。没有停止或重建普通 Docker、ln-mesh-v2fly 或其他既有服务。

## 证据位置与剩余动作

- 本地原始材料：`/tmp/anas-auth-entry-20261031/`，关键回执 `native-final-accepted.json`（11 项）、`ui-release-all.log`（85 项）、`prod-release-result.json`（8 项）、`finance-final-audit.json`、`privacy-cleanup.log`。日志、截图、JSON 与失败重试不入 Git。
- ln 最终轮：`/home/whl/anas-auth-entry-final-20261031/`；旧失败轮 `/home/whl/anas-auth-entry-test-20261031/`；假域运行目录、密码、密钥和输入已删除，保留脱敏结论及运行变化证据。使用独立 socket `/run/anas-pm-ln-1030b-test.sock`，现已移除。
- finance 发布及回退：`/home/whl/anas-finance-auth-entry-20261031/`，含 `casdoor-result.json`、门户 `result.json`、`final-audit.json` 和受限备份。验收摘要已封存于同目录 `acceptance/`。远端工作目录不是已发布的共享制品库；不把本地临时目录称为共享持久归档。
- 封存包 `acceptance-public.tar.gz` SHA-256：`6e2303b435a6ba7236e6c60871e9623c15bec5af68d085ab8423d3c62f74e431`；10 个公开文件逐个校验，未包含凭据、Cookie、JWT 或私有配置。
- 最终门禁：用例生成/校验、需求覆盖、需求与计划状态索引、文档状态及全量版本化文档构建通过。三个要求的本轮范围已完成，无待补产品验收；本任务尚未作新的 Git 提交。ln 既有重启原因仍未调查，不把该诊断失败写成通过。

## 2026-10-31 语言增量（重新打开）

以上 R-001—R-003 为第一轮已通过的历史基线。用户新增 R-004，并明确选择不补齐 Casdoor 原生整页翻译：繁体回退简体，韩语及未支持语言回退英文，其余开放原生英/简中/日/法/德/西；改密入口仍提供门户八语提示。

复用已有原生语言参数、现有 pageHtml 适配器与门户 lang 参数，不新增服务、依赖或共享语言存储。门户登录请求保留标准 ui_locales；Casdoor 额外接收原生 language。只在固定门户改密链接上替换文字并添加 lang；直接目录登录后的固定门户跳转同样带语言。已登录门户仍以账号偏好为准，不暗中改写账号语言。

| 需求 ID | 脚本/入口 | 环境与基线 | 日期 | 结果 |
| --- | --- | --- | --- | --- |
| AUTHUX-R-004 | AUTHUX-T-004，Go 语言映射与开始流程、八语界面、ln 原生八语往返及原生选择器 | 本轮候选，独立 ln 假域及后续 finance:10000 | 2026-10-31 | 通过：Go 四包/静态检查、110 项界面回归、同一制品 11 项隔离匿名原生语言汇总及 11 项生产匿名语言检查；真实原生按钮六语、八语提示/往返、原生菜单、强制默认与恢复入口均覆盖；未使用生产账号密码 |

- [x] 确认原生语言资源、language 参数、原生提示 label 不支持多语，并确认回退方案。
- [x] 实现门户语言传递、原生六语选项及八语改密提示、固定链接带语言。
- [x] 本轮相关 Go 四包及 vet、110 项界面回归通过；最终 Hook 编译后相关 Go/界面复验通过。
- [x] ln 原生语言 11 项汇总通过：同一最终制品的八语登录按钮与往返 8 项、公开强制语言/原生菜单/恢复入口 3 项。
- [x] ln 专属栈、密钥和输入清理完成；41 个默认容器的 ID/镜像/配置/状态相同，严格运行快照仍因既有 mesh 重启变化失败，未将其改写为通过。
- [x] finance:10000 两阶段定向部署，线上匿名 11 项通过；两个目标健康，其余 39 容器严格快照相同，保留回退。
- [x] 文档生成/门禁、逐项结果及公开证据摘要封存；最终归档后复核。

本轮原始材料在 `/tmp/anas-language-20261031/`，ln 专属目录 `/home/whl/anas-language-test-20261031/`。首次本地 Go 测试因禁止临时监听失败，随后改在允许本机临时 HTTPS 的锁定 Go 1.26.6 源码上执行。首次页面夹具未声明 UTF-8，非 ASCII 提示被浏览器按错误编码解释，已修正夹具后重测；不是生产 Casdoor 资源编码变更。

本轮源码从第一轮冻结运行源码复制，继续使用 Go 1.26.6 和原依赖；本轮运行源码清单 3136 文件，SHA-256 `536d7eb7cc846a8acd9b6cb0b59c65b2d7c435107abb362d77f380906a1fff32`。门户二进制 `dc050e48ead8910dcad4e66eae759586032cfeaaa79873a86f817924467f8924`，最终 Hook `65897cf9fa4154f74d741ba618327d815456cd4617ec6f7ef4ca8bff5ec8536e`，扩展 JS `70c2539b9330cb79a8f5b92d5eb39d54b1dae35669820e73bec9156a1af4cec4`。语言增量已应用 finance:10000；制品及验收如下。

本轮失败保留：首次语言夹具缺 UTF-8 声明，修复后通过；模拟首次 get-account 查询和模拟登录的竞争导致测试上下文提前跳转，补齐初始查询就绪等待；真实原生八语往返通过后，菜单切换用例在短等待内找不到改密链接。适配器补齐 characterData 监听，并改为更新原 Text.data，保留 React 引用；新增节点身份不变的反例校验。原生驱动原先只对页面操作设 60 秒、expect 仍为默认 5 秒，现对按需加载的翻译资源同样等待实际表单就绪并配置 60 秒断言，最终结果在后续原生回执确认，不能用界面模拟代替。

一次自动审批拒绝导出完整假域浏览器输入，理由是可能包含密码并跨主机传输；改为严格只读取 issuer/portal 两个公开 URL，匿名语言验收无需任何账号密码。ln 没有可用的已安装浏览器环境；本轮不重跑需密码的第一轮真实认证及另一浏览器保留验收，不把其历史 11 项记录算作本轮新制品通过。本轮变化的 Go/界面入口和退出保护已回归，新增 R-004 以匿名原生语言往返验收；此处没有删除或降低 R-001—R-003 的既有要求。


本轮后续原生定位：延长等待后仍失败，证明不是仅有资源加载等待；默认目录应用会忽略 forgetUrl，原生链接实际为 `/forget`，先前只匹配门户 URL 的更新器没有处理它。最终仅在普通目录登录入口识别该原生链接并改到冻结门户；捕获点击，避免 React Router 按原来的 /forget 继续导航。恢复管理员与其他协议/密码路径不接管。40 项相关界面（含节点身份、React Router 点击及恢复入口反例）通过，最后完整六组界面 110/110；最终 Hook Go 回归通过。

最终原生八语报告还记录了真实登录按钮文字，包括中文、日文、法文、德文、西文，不只检查 localStorage；11 项在同一 `65897c…` Hook 与 `dc050e…` 门户上汇总通过。第一个完整尝试后 8 项通过，但“无缓存的中文浏览器应显示中文提示”的断言错误；实际公开 jsonWebConfig.forceLanguage 为 en，原生 UI 也显示英语，因此改为验证原生强制语言优先浏览器语言，并复验该项、菜单切换与恢复入口 3/3。该修正没有让提示与原生当前语言不同，也未放宽八语门户往返判据。汇总报告明确标记 mode=aggregate，保留失败原报告及尾部重试；不冒充一次完整 11 项执行。

最终清理回执 `cleanup-final.json`：专属 socket/netns 移除，Docker/containerd unit inactive，fake runtime removed，stage/base failure 为 null、cleanup_errors 为空；默认 41 容器配置/身份/状态均相同。严格运行快照为失败：既有 `/ln-mesh-v2fly` 从 611 次重启增至 655 次，启动时间从 11:41:40Z 变为 12:25:45Z；仅记录，不推断原因、不修改该服务。首次 finance SSH 连接在执行前被关闭；只读确认没有备份或部署结果后重试，未覆盖回退目录。


### 语言增量部署与最终验收

2026-10-31 finance:10000 激活新门户镜像 `sha256:c6fe9d280812885ccbcbaf38a67561245cb4df00931f5f56aeb6caffafa29f0f`，二进制 `dc050e…`；运行基底为第一轮镜像 `4e5c9f…`，离线替换已验收二进制，没有推送公共镜像或重建完整 Dockerfile。Casdoor 继续原 `24b118…` 镜像，仅 `conf/init_data.template.json` 与 `.hook.bin` 内容变化：两组织的六语选项、托管应用 pageHtml 和目录改密提示；其他模板字段、`.env`、`app.conf`、Compose、local-admin registry、门户配置均相同。逐个原生应用扩展回读与真实 CA 下的公开入口检查通过。

原生及生产均核对了八语门户登录请求的 language/ui_locales、原生实际登录按钮、改密提示与返回 lang。原生配置 forceLanguage=en 优先于无缓存中文浏览器，提示与原生英语界面一致；门户明确选择语言时按已确认的映射覆盖。生产还等待原生菜单切换后的按钮翻译完成，再保存法语截图；不是只检查本地存储。两个目标 healthy，其他 39 个容器的 ID、镜像、配置、状态、启动时间及重启次数均与部署前相同。门户原生匿名 iframe 链 303→302→200、未暂存确认 401、错误 Origin 403、静态资源摘要及 no-store 均通过。生产没有提交真实账号、密码或执行登录写入。

回退：`anas-local/finance-language-20261031:rollback` 保留第一轮门户镜像 `4e5c9f…`，四个 Casdoor 文件备份位于 `/home/whl/anas-finance-language-20261031/casdoor-backup/`；仅目标容器使用 --no-deps 定向替换。

证据：本机 `/tmp/anas-language-20261031/`，ln `/home/whl/anas-language-test-20261031/`（假域数据、密钥、输入、socket/netns 已清理），finance `/home/whl/anas-finance-language-20261031/`（`casdoor-result.json`、门户 `result.json`、`final-audit.json`、受限备份和公开验收摘要）。`acceptance-public.tar.gz` 包含 12 个公开回执/摘要/截图，SHA-256 为 `b95c0296bb2590c889b91478da3bd008243dcb8fc5868271fa3157efc1c57be8`；不含凭据、Cookie、JWT 或私有配置。远端工作目录不是共享发布制品库，本地临时目录不作为共享持久归档。

最终回归：相关 Go 四包和 vet 通过，最终 Hook 再测通过，六组界面 110/110，匿名语言原生 11 项汇总及生产 11/11，39 份运行源文件与冻结候选相同。需求/用例、状态索引及全量文档构建门禁通过。三个旧要求保留第一轮固定制品的历史认证验收，本轮语言范围的全部适用条件通过；ln 既有 mesh 运行快照变化仍明确为失败诊断，不宣称已修复。无剩余约定产品动作，未新增 Git 提交。


## 2026-10-31 AD 登录受限状态（重新打开）

以上四项为先前固定制品的历史通过基线。用户明确确认中等复杂度方案：在既有 Casdoor 固定源码补丁链增加第 11 个补丁，从 ANAS AD 用户的 LDAP Bind 失败保留 532/773，控制器保持 error 响应并附协议化原因；现有 pageHtml 扩展观察原生同源 /api/login POST 响应，将顶层页面转到冻结门户，仅携带 lang/reason。门户新增八语原因说明，现有受限改密 API 仍重读目录状态并使用旧密码 delete/add unicodePwd，不授予 Casdoor Reset Password 权限。不新增服务、产品依赖、目录状态副本或密码转交。既有会话不触发密码绑定时不属于本次新识别范围。

| 需求 ID | 脚本/入口 | 环境与基线 | 日期 | 结果 |
| --- | --- | --- | --- | --- |
| AUTHUX-R-005 | AUTHUX-T-005/006/007，固定源码、生产页面与真实 Samba | 本轮 r13 候选；ln 独立 Docker/假域；通过后 finance:10000 | 2026-10-31 | 通过：固定补丁链/Go/vet、124 项界面；ln 真实改密 26 检查、原生入口/退出 11、语言 11；finance:10000 同一制品健康、匿名 27 项与其他 39 容器严格核对通过 |

- [x] 复核固定源码：原 Bind 错误会被归为通用密码错误，原生 needUpdatePassword 是登录后路径，不能代替 AD 到期状态。
- [x] 服务端新分类/错误响应、同源响应驱动的固定页面跳转、门户八语原因说明。
- [x] 最终固定源码补丁及 Go/界面回归、Linux 制品和摘要。
- [x] ln 实际 Samba 强制改密/到期、旧密码处理和重新登录；错误密码、锁定/禁用、不存在与恢复入口反例；无认证会话或令牌。
- [x] 清理专属栈与测试密码，对照默认 Docker 配置/身份，记录独立运行变化。
- [x] finance:10000 定向部署、匿名上线检查、其余容器和配置核对、回退与证据。
- [x] 文档/用例生成及门禁；按 R-005 记录结果后归档。

本轮本机证据 `/tmp/anas-casdoor-password-20261031/`；ln 专属目录 `/home/whl/anas-casdoor-password-test-20261031/`。固定上游提交与 tar 摘要仍为 Dockerfile 中的 1ee6deb…/365d61…，应用既有 10 个补丁后再加 0011；无新 Go 依赖。测试浏览器在独立 Docker 内，不转移假域密码到 Mac；默认 Docker 只读记录，不写现有容器。r13 已按以下基线定向部署。

本轮固定源码 object/controllers/routers 的全部 TestAnas 回归通过，门户/Casdoor/门户 Hook/LLNG Hook 四包及 vet 通过，七组界面 124/124。ln 内使用独立 Playwright 1.62.1 浏览器容器，无密码跨主机转移；真实改密 9 场景共 26 检查通过，含两种 AD 状态、错误密码不泄露状态、无认证会话、固定语言/原因 URL、错误旧密码拒绝、真实旧密码修改、目录状态自动清除、新密码正常 OAuth、锁定/禁用/不存在及伪造 reason。另在同一最终制品上重跑真实入口/恢复管理员/OAuth/后台退出/独立浏览器 11/11、原生语言 11/11。不是沿用前轮登录验收。

本轮 ln 清理通过：Casdoor stage/base failure 为 null，cleanup_errors 为空；专属容器、引擎/socket/netns、假域运行数据/密钥/密码已清除。默认 41 容器的配置、身份、镜像、状态、启动时间及重启数全部与本轮前快照相同。此前两轮 mesh 运行变化的历史诊断仍保留，不推断其原因。

本轮首次公开浏览器镜像直连下载超时，改用公开镜像代理成功，不修改宿主软件或默认 Docker。Samba 夹具首次将字符串 DN 直接交给修改接口，修正为 ldb.Dn。首次带 language 为首参数的直接入口被原生 Casdoor 删除语言参数后留下 &ui_locales 路径，测试改为与正常授权流程相同的有效参数顺序；此次不增加原生前端修复。正确跳转曾使调试接口无法读取已离开页面的响应，测试改为在浏览器内先观察真实响应的 status/协议/原因及是否含数据，再交给生产适配器；不拦截或伪造请求/响应，不复制密码或令牌。以上失败与重试均未计为通过。一次自动审批拒绝导出原始远程日志尾部，改为结构化结果及在 ln 再次剔除秘密的错误摘要。

### r13 部署、基线与回退

finance:10000 两个目标均 healthy、restart=0。新 Casdoor 镜像 `sha256:4f42e6d6e7a9975d357ff13f3ecf743ddcbbea89372c375853e343f277c3655d`，门户镜像 `sha256:2f75f8b328dc3bc52a10f1e4cda5d41c8ca4549043d0c68deb3ef11bba0036c9`。两者分别基于部署前已验证镜像离线复制新二进制，未发布公共镜像或执行完整 Dockerfile 构建；旧运行时的前端/helper/入口保持原内容。Casdoor 构建目标仍固定 Go 1.25.8，当前独立编译及测试使用 Go 1.26.6，不把后者写成完整 Dockerfile 构建验收。11 个补丁从校验过的上游 tar 重新应用后，893 个文件与编译源码逐个相同。

运行制品 SHA-256：Casdoor `/server` 为 `2c3fd81774e470fc08aff1a95b3b52505fac9b704e32e84e9fbd11c9d4cc2f69`，Hook `7d036a41cdfc1b7507b94a0de665174307b1ec5f9947634a35cc8db7bfb6428e`，门户 `65400428f4a1624f3f5bdfd8c684a92613c27b06252907c8e13e2c3e02d05fac`。生产容器内实际读取二进制摘要一致。ANAS 编译源码清单 `f291c41057e0f35a21d7ef0375a2832abcc250771ab494d6313d11bc765c2cc4`；固定 Casdoor 编译源码清单 `c9b84d38d8d3cb8ca40b46ac5003248868cceaf133e59ddb6fb755349842a677`。

Module 文档门禁首次发现 localization.yml 仍为 revision 12，已按 module.yml 同步为 13 并生成/复验文档。最终源码清单 `c0434778960063c7c4fd77f87995e82c6d2b3f097b37825694fb316f6e6d9ebb` 相对编译清单仅这一处元数据变化；从最终源码重编译的 Hook/门户均与已验收部署制品字节相同，无运行变更或额外部署。工作区无关 Go 1.26.10 依赖变更未带入制品。

原生应用扩展逐个回读通过。仅 Casdoor 模板的托管 pageHtml、`.hook.bin` 和 Compose 镜像 revision 改变；`.env`、app.conf、模板其他字段、门户配置及 local-admin registry 均相同，文件模式保持原值。Compose 两个镜像引用改到 r13，实际只重建主 Casdoor；dirwatch 的 helper 未变化，其既有容器未重建。其余 39 容器的 ID/镜像/配置/状态/启动时间/重启数均相同。全站路由切换初次匿名探测 404，2 秒后第二次所有静态摘要及健康均匹配；不是忽略失败或修改成功判据。

生产匿名原生检查 27/27：八语登录/恢复往返 8、原生强制语言/菜单/恢复入口 3、八语两种原因提示 16。另以真实 CA 验证静态摘要与 no-store、健康/bootstrap、原生匿名 iframe 303→302→200、未暂存完成确认 401 与错误 Origin 403。生产未使用任何账号密码或创建真实登录/改密。两种 AD 状态与实际密码变更的验收在 ln 同一二进制执行，不声称已对生产用户制造过期或改密状态。

回退目录 `/home/whl/anas-finance-casdoor-password-20261031/`：`casdoor-backup/` 保存五个原配置/Hook 文件，摘要逐个与部署前相同；`anas-local/finance-password-20261031:casdoor-rollback` 保留原 `24b118…` 镜像，`:portal-rollback` 保留原 `c6fe9d…` 镜像。`finance-rollback.py` 已校验语法、激活部署/镜像/配置守卫，只恢复这两个目标，使用 --no-deps；未在成功上线后人为执行切回。单阶段错误自动回退，后阶段失败恢复两个目标。后续若配置或激活部署变化，回退脚本拒绝覆盖，需按新基线审阅。

本轮全部约定产品验收通过，无剩余产品动作；未新增 Git 提交。原始输出、失败与执行控制在本机临时目录和 ln/finance 专属目录，不入 Git。公开摘要封存位置及校验值见下。

公开证据已在 finance 本轮目录的 `acceptance/` 逐文件校验，`acceptance-public.tar.gz` 共 17 个文件，SHA-256 `67af3f37ca324a4739e68b271df854c243b5910b6dcb7ec5125dc799b9b94186`。内容限测试汇总、原生/生产结果、源码与制品摘要、最终元数据一致性证明、七项文档门禁结果和匿名截图；不含私有配置、密码、Cookie、JWT、授权码或原始私有日志。远端工作目录不是共享发布制品库，本地临时目录不作为共享持久归档。

最终门禁：需求/用例覆盖及生成、需求状态、计划状态、文档状态、Module 文档生成一致性、全量版本化文档构建、相关 diff 空白检查均通过；测试目录为 17 主题、197 active 用例。归档后复核状态与索引。

## 2026-11-01 用户名预填与 finance 定向发布

用户确认自动引导只传用户名、预填且允许修改，旧密码重新输入；并授权测试后部署 finance。
复杂度低：仅在既有 fetch 引导中保留本次提交的 username，门户通过 input.value 预填，不增加接口、存储、依赖或密码交接状态。
最多64字符、拒绝控制字符；提示不参与认证，所有密码字段保持空白，不读取 URL 密码参数。

| 需求 ID | 验证与范围 | 结果 |
| --- | --- | --- |
| AUTHUX-R-005（用户名增量） | casdoor-password-state.test.mjs 16/16；六个协议路径/原因组合、错误状态不跳转、延迟响应、特殊字符/超长/控制字符、密码参数不预填 | 通过；旧/临时密码仍需重新输入 |
| AUTHUX-R-001/002/003、PORTALUX-R-018/021/029 | auth-entry-and-signout、portal-experience、password-state 首轮51/51；Casdoor Hook及门户Go测试两包通过 | 通过；原生服务测试首次因本机监听权限失败，授予测试进程权限后两包通过 |
| AUTHUX-R-005（线上页面交接） | finance真实Casdoor原生表单提交，浏览器拦截登录请求并模拟expired/change_required响应；线上门户接收 | 两状态均预填、可编辑、密码全空、无密码交付，390px无横向滚动，门户API仍401；恢复管理员入口正常 |

线上检查只模拟受限登录响应，不使用生产密码、不修改目录账号，不声称重做真实AD改密。既有532/773识别和真实改密通过基线保留在上一节。

发布源：上一轮已验收的冻结源码 `/tmp/anas-casdoor-password-20261031/source`，仅覆盖当前
`modules/user_portal/portal/ui/app.js`、`style.css` 和 `modules/casdoor/hook/portal-entry.js`；
包含本聊天前一轮窄屏修复，未带入工作树其他后端改动。构建工具Go1.26.10，linux/amd64、CGO_ENABLED=0。
门户二进制SHA256 `7133439c4b90d6a853245b508543498fe190c248acce48ce046d739c75c4bbf5`；
Hook `0c70b00ac8bb78cbbb6b96b5dbb11f2088398801864cea76da019931ecb99ac4`；
扩展JS `903e2fa39859cf73a38ab0f9c058827b6474718d4c2560d34d703f5e819807cc`。

finance活动部署仍为 `20261030T045229Z-5a28887a`。门户镜像
`sha256:c082320ca2a387ecb8267ca73404170fedc7cdc932760ecee14c30f642547f34`；
Casdoor保持 `sha256:4f42e6d6e7a9975d357ff13f3ecf743ddcbbea89372c375853e343f277c3655d`，
只替换模板各托管应用pageHtml及`.hook.bin`并定向重建Casdoor容器。先部署门户接收端，再部署引导发送端。
两个目标healthy，其余39容器严格快照一致；活动部署、其他配置、Compose、恢复账户registry不变。
线上CSS/app.js/i18n.js摘要与候选一致，经真实CA验证。

回退：finance `/home/whl/anas-finance-username-20261101/backup/` 保存原模板和Hook，
`anas-local/finance-username-20261101:portal-rollback` 保留旧门户镜像 `2f75f8b328dc3bc52a10f1e4cda5d41c8ca4549043d0c68deb3ef11bba0036c9`。
部署脚本在失败时恢复两目标；成功后未人为切回。后续回退前须核对当前配置基线再恢复文件和镜像，使用--no-deps定向重建。

证据本机 `/tmp/anas-username-20261101/`，finance `/home/whl/anas-finance-username-20261101/`。
公开验收材料及摘要封存到远端acceptance目录；此目录不是共享发布制品库，不把本机临时文件称为持久共享归档。
需求覆盖/用例生成、Module文档生成及需求/计划状态检查通过。未新增Git提交。
本轮约定实现、测试、finance部署及线上页面复核完成；无需用户追加操作。

本轮公开验收包 `acceptance.tar.gz` 为116623 bytes，SHA256 `f7f2d46a3adb1d19a3f04c9821a7093687f1b586b810c86f1778db11a912c7c0`，远端逐文件回读校验通过。

## 2026-11-02 登录跳转与退出体验（功能已发布，文档门禁待清理）

用户确认 [会话与临时反馈方案](../../../docs/architecture/portal-session-feedback.md)，本次不启用通行密钥、不实现通知中心。复杂度中等：复用门户 OIDC、后台退出和原生应用桥；新增 Casdoor 固定入口过滤、主动退出抑制及同页临时卡片，不新增服务或依赖。历史通过记录不代表本轮扩展要求通过。

- [x] R-002：Casdoor 普通入口服务端跳转，门户有效会话快路径，保留恢复/协议/改密与语言。
- [x] R-003/R-006/R-007：同页匿名首页、具名临时卡片、抑制与竞态、未知/重试、LLNG 回执。
- [ ] 本地 Go、浏览器及本任务文档检查通过；全仓文档门禁尚有无关 TEMP-T-021 摘要失效，保留为归档阻塞。
- [x] ln 专用隔离栈原生验收与清理；本任务未写默认 Docker，额外容器变化单独记录。
- [x] 产品适用验收通过后定向部署 finance:10000，保留回退并复验。

本轮证据工作目录 `/tmp/anas-session-20261102/`；起始受影响文件已备份于其 `baseline/`。本地、ln 产品验收及 finance 定向发布/生产复核已通过。全仓文档门禁失败尚未清理，计划保持 partial，不归档。

| 需求 ID | 脚本/入口 | 环境与基线 | 日期 | 结果 |
| --- | --- | --- | --- | --- |
| AUTHUX-R-002 | AUTHUX-T-003/009 | 本轮冻结候选，ln 专属栈 | 2026-11-02 | 通过：服务端过滤反例、ln 16 项原生入口/会话/退出；finance 匿名 11/11 与真实 CSRF 恢复 8/8 通过 |
| AUTHUX-R-003 | AUTHUX-T-002/003 | 本轮候选界面，ln 专属栈 | 2026-11-02 | 通过：同页首页、具名可折叠卡片、真实 Casdoor 与 LLNG；finance 匿名 11/11 与真实 CSRF 恢复 8/8 通过 |
| AUTHUX-R-006 | AUTHUX-T-002/003/008 | 本轮冻结候选，ln 专属栈 | 2026-11-02 | 并发/通过：同页首页、具名可折叠卡片、真实 Casdoor 与 LLNG；finance 匿名 11/11 与真实 CSRF 恢复 8/8 通过 |
| AUTHUX-R-007 | AUTHUX-T-002/003 | 本轮候选及 LLNG 界面 | 2026-11-02 | 临时回执通过：同页首页、具名可折叠卡片、真实 Casdoor 与 LLNG；finance 匿名 11/11 与真实 CSRF 恢复 8/8 通过 |

### 本轮 LLNG 扩展与隔离结果

用户在得知 LLNG 原生双浏览器验收失败后明确选择“先修复 LLNG，再发布 finance”。问题发生在主动点击退出时，与关闭浏览器无关：原门户注册 `OIDC_LOGOUT_SESSION_REQUIRED=false`，LLNG 按 subject 通知使同一用户其他门户会话也失效。

采用中等复杂度修复，无新服务或依赖：门户绑定 LLNG 时登记 `sid` 范围，Casdoor 注册保持原值；LLNG 允许重新认证父应用使用该登记。目录安全事件从重新认证客户端转交父应用时显式保存按用户撤销范围，原生通知期间用 Perl `local` 暂时省略 sid，成功或失败均恢复正常配置。不将子客户端 sid 当成父会话，不降低禁用/撤权能力。

- 本地相关 Go/race/vet 与 Casdoor 固定源码入口反例通过；七组界面 122/122，新增 320px 窄屏 1/1；移动端截图检查登录按钮位置与卡片可操作性通过。
- ln Casdoor 原生 16/16（含有效门户快路径、IAM-only 一轮授权、恢复入口、多标签页、后退、独立浏览器）；八语原生 11/11；AD 必须改密/到期及负例 9 场景、26 检查通过。
- LLNG 固定 2.23.4 的 4 组 Perl 回归、Hook Go 测试与真实 Hook 渲染通过；仅两个登出范围字段变化，未轮换签名密钥。原生 6/6 包括独立浏览器保留、原生往返回执、刷新抑制、真实密码重新认证和真实禁用账号。目录协调实际执行 19 项动作、6 次通知，其中 1 次重新认证父应用按用户通知；目标两份门户会话失效，Bob 保持有效。
- 失败保留：LLNG 夹具首次门户先于 Provider 就绪而返回 502；就绪后发现真实按用户注销缺陷，改用同源浏览器 fetch 复核后仍重现，不能归为 HTTP 测试客户端差异。修复后原生 4 项及扩展 6 项分别通过。早期 320px 测试点击了桌面隐藏按钮，改为实际窄屏账户菜单后通过。
- ln 专属引擎、容器、socket、netns、假域数据库/凭据已移除，两个专属 unit inactive，cleanup_errors 为空。默认 Docker 严格快照**不一致**：42→47 个容器，新增 5 个 comment-atlas 服务，comment-atlas-egress 的 ID/配置/状态改变；其余原有容器一致。本任务对默认 Docker 只读，无写操作，不调查或回退这些额外变化，也不将严格快照差异记为通过。
- 首次清理程序在严格默认清单断言处停止；后续完成独立的隐私清理，删除可能含旧参数的原始日志，保留公开报告及哈希清单。记录于 ln `/home/whl/anas-session-test-20261102/ln-accepted.json`、`ln-cleanup.json`、`default-container-diff.json`。

| 本轮制品 | SHA-256 |
| --- | --- |
| 门户二进制 | `bed82ff112b949581c284b4d54289fddc58380b49a591e6a974a44083c37ba30` |
| Casdoor /server | `78d4bd9305aa97685cfc63d8424fda77bdc46a96b37fb2d7d2981bdf5a8c4665` |
| Casdoor Hook | `fb4fb88eb4909564c75be495ee67dd1c12d7f5fc1bac00740cae0636a01cba94` |
| 门户 Hook（LLNG 登记修复） | `3aeeebdc36a6a4926e1f59ec24bc6f592d1f3547c6ffae0c1d892064a3ce2fd7` |
| LLNG Hook | `509aabf78e2f41034dbb7c8a3307bc7372ffd9e9d036f4da4962e6d90e30e5e6` |
| DirectoryRevoke.pm | `e1dc8d0b558e9d00b2209d14447f09cfded86499382b1584fe48e15c8e3c9163` |

运行源码以此前生产冻结源为基底，仅叠加本任务变更；保留生产已核对的新卡片/置顶 UI。Go 1.26.10 编译；Casdoor 固定上游仍为 `1ee6deb8d8f1c64ffb54847fc0e4780b91c34c6e`，在生产 0011 基线上增加 0013，未将其他任务的 0012 撤销补丁带入本次候选。门户及 Casdoor Hook 从冻结源重建字节相同。完整当前工作树 Dockerfile/公共镜像发布不属于本次定向热修复验收。


本轮文档检查：Module 文档一致性、需求覆盖（33 文档/1074 要求）、文档状态、完整 VitePress 构建通过。全仓 `docs:check-requirements` 的用例校验仍失败，当前唯一剩余是无关 `TEMP-T-021` implementation_digest 过期；未替其他任务重新批准摘要。五个本任务用例目录在临时完整目录副本中生成，仅回写这五份生成 README；临时树为完成生成而刷新其他摘要，不把临时全仓通过声称为原工作树门禁通过。本任务 AUTHUX/PORTALSSO/门户相关摘要已按实际断言复核。

最终冻结源清单：ANAS 3108 文件，manifest SHA-256 `05fed8de8865d14a507e075f98d8fb1e692d3ef3338d28a9fe859cbe089a7084`；Casdoor 895 文件，manifest SHA-256 `1fc643b731e0f6d35605d16eeaab1e46df77f875b8d639593dae319b2b71a5dc`。清单排除工具缓存与编译输出，原始文件清单不入 Git。


发布过程中 finance 负载较高，镜像导出和临时探针清理耗时较长；两个二进制探针最终成功。首次切换前的 URL 守卫因“必须有末尾 /”而拒绝合法的无斜杠 root URL，尚未修改线上服务。只读确认生产所有配置/容器基线相同后，续行脚本允许这两个等价 root 表达，回调仍要求精确匹配。复用已验收并有双探针校验回执的不可变候选镜像，不重建、不更换运行制品，保留全部基线/回退守卫。一次远程只读诊断的自动审批超时，重试后完成，没有把超时当成安全拒绝或跳过校验。


### finance:10000 发布回执

两个目标健康，活动 deployment 仍为 `20261030T045229Z-5a28887a`。门户候选镜像 `sha256:b55bdf42851a687e6ff00cca4af897def4a46c783f3e54382ca57fe059d8951a`，Casdoor 候选 `sha256:c240539b33e29860a13197615343fee2cef83b41c2aa1b0ef054dfa8d1a1af4a`；实际 `/server` 和门户二进制通过镜像内探针校验。八个托管 Application 的扩展逐个回读一致，其他模板字段不变；仅 Casdoor 模板与 Hook 文件变化。其余 39 个容器 ID/镜像/配置/状态/启动时间/重启数严格相同，恢复账户 registry 与活动部署未变。真实 CA 下三个静态资源摘要、auth 根、`/login`、`/login/anas` 的固定 303/no-store 通过。

发布与回退目录 `/home/whl/anas-finance-session-20261102/`；`backup/` 保存原模板和 Hook。`anas-local/finance-session-20261102:portal-rollback` 保留 `sha256:d75dc357f9b9bb6d2fb5fcf99ffd724e027ef32e64bb6f7d50169996346d4fb3`；`:casdoor-rollback` 保留 `sha256:4f42e6d6e7a9975d357ff13f3ecf743ddcbbea89372c375853e343f277c3655d`。`finance-rollback.py` 校验活动 deployment、当前配置/镜像及原备份摘要后，仅用 `--no-deps` 恢复两个目标并检查健康。脚本语法及守卫已检查，未在成功发布后人为执行回切。

finance 继续使用 Casdoor。本轮 LLNG 修复已进入源码并在 ln 通过原生验收，没有将 finance 切换到 LLNG，也未替换该主机的其他 Module。


首次生产匿名表单脚本只匹配 `/api/login` 完整 URL，未截获 OAuth 查询参数，导致等待截获结果超时。固定上游源码确认普通 code 登录带 query 后，改为精确 origin+pathname 匹配再重跑。首次使用的是不存在的合成用户名和本地假密码，不是生产用户凭据；不将该次超时计为通过，也不声称首次请求已被本地截获。


生产首次完整匿名退出显示“部分退出未确认”，未提前保存逐项回执，不能从这份失败报告判断是哪个目标或断言为特定根因。后续带安全路径/状态诊断的同一制品复测 6/6：IAM/Nextcloud/Immich 原生匿名状态均确认、门户首页/折叠产品名/刷新抑制与显式登录通过。独立真实 CSRF 恢复 8/8，实际收到一次 403 后使用新 CSRF 获得 200；四项目标全部已确认，业务清单仍 401。原始失败保留；不将首次不确定结果伪写为成功。


最终生产完整浏览器核对 **11/11**，不是前两轮拼接：三个入口与记住 Built-in 的反例均通过服务端 303 进入门户 OIDC，明确恢复入口不变；匿名初始检查只有一次主文档加载，资源摘要吻合；真实匿名 IAM/Nextcloud/Immich 桥均确认退出，同页首页/具名折叠卡片/刷新抑制/显式重新登录通过。另一个原生 CSRF 场景 **8/8**，403→200 恢复真实执行。此后只读审计核对生产配置、目标与其余 39 容器没有变化，回退备份与发布前摘要吻合。

验证边界：生产只用匿名浏览器及合成表单，不使用真实生产账号密码；实际登录、其他浏览器保留、重新认证和 AD 改密/禁用在 ln 同一运行制品上验证。生产已登录 Nextcloud/Immich 会话未在本轮重新创建；其原生桥的已登录流程由既有验收及本轮源码界面回归覆盖，本轮生产验证真实匿名桥和失败恢复，不把匿名检查写成已登录 Module 端到端通过。

剩余项仅为无关工作区 `TEMP-T-021` 用例摘要导致全仓文档门禁失败。该摘要不由本任务盲目批准；本任务功能及目标发布已完成，计划保持 partial，门禁处理后再归档。本轮没有新的 Git 提交；通知中心和通行密钥仍不在本次实施范围。


最终公开验收包已封存在 finance 本轮目录 `acceptance-public.tar.gz`，16 个文件逐一回读校验通过，SHA-256 `bd0727f5bd0f82945024f3d647301df2539598acae7ba31d6f09408301ddf27c`。包含安全汇总、制品/源码摘要、生产成功与失败重试、匿名截图；不含密码、Cookie、JWT、授权码或私有配置。远端本次发布目录不是公共制品库，本机 `/tmp/anas-session-20261102/` 也不作为共享持久归档。最终文档构建、需求/计划状态和相关 diff 空白检查通过；无关 TEMP-T-021 门禁失败仍如实保留。


### 2026-11-02 退出提示排版修复（重新打开 M3）

用户反馈退出提示排版异常。回看生产截图并核对样式，确认退出段落与账号操作的 `dl.operation-summary` 共用网格规则，桌面正文误入 150px 窄列；关闭按钮绝对定位也不能随翻译宽度让位。此前通过的浏览器验收只检查无横向溢出和登录位置稳定，未发现正文列宽异常；保留历史结论，本轮重新打开 AUTHUX-R-003。

候选修复限定定义列表的网格规则，卡片正文和关闭按钮各占独立列，详情与重试横跨卡片，应用名称和结果分列换行。无协议、会话或服务依赖变化。待完成八语言桌面/窄屏视觉回归、finance:10000 门户定向更新与回退验证。

本地验证：相关三组浏览器测试 **89/89** 通过，包含八语 × 320/390/1280px × 未确认/完成两种状态的 48 次页面检查，以及正在退出、关闭、重试和原门户操作回归。旧 CSS 在新增桌面英文检查中确实失败：343px 段落内的文本仅占约 120.5px；候选截图已人工复核。前一轮两条英文断言把自然单词换行误判为空白，改为检测实际文本是否使用至少 70% 可用列宽，再确认旧样式仍失败。测试使用的全部 UI 文件与构建冻结源完全一致。

finance 已定向更新门户，镜像 `sha256:0d2242e54dcbe054c11ac9f61fdaab5ef462543a3f70f6176476b81b5411668b`，二进制 SHA-256 `907bb353414b33e330d0cddc1a6799502829e23f6160d4a4483809f8be02d7af`，CSS SHA-256 `c92d30c9dc061332864704e224b9e46f2652d21fe5785c4d2f73ac650d55be2c`。相对上轮 3108 文件冻结源仅 `style.css` 改变，app.js/i18n.js 与生产既有摘要相同；未混入当前工作区的其他后端修改。门户 healthy，其他 **40** 个容器的身份、镜像、配置、运行状态、启动时间与重启数未变，部署配置和恢复入口登记未变。公开静态资源经过真实 CA 校验且摘要匹配；生产浏览器验收仍在执行。

回退镜像为 `anas-local/finance-logout-layout-20261102:portal-rollback`（`sha256:b55bdf42851a687e6ff00cca4af897def4a46c783f3e54382ca57fe059d8951a`），受保护目录 `/home/whl/anas-finance-logout-layout-20261102/` 包含基线、制品、定向发布和 `finance-rollback.py`。回退脚本已语法核对，成功发布后没有实际执行回退。

本轮文档门禁：需求归属、状态索引、文档状态、Module 文档生成检查通过；全量用例检查受并行 Mail Access 的 `MAILACCESS-T-008` 实现摘要过期阻塞，文档构建受 `reference/module-contracts/mail_access.md` 及英文镜像指向 `docs/architecture/mail-access-webhooks`、`architecture/mail-access-delegation.md` 指向 `contracts/mail_access/docs/technical` 的三处断链阻塞。未调整这些无关文件或批准其摘要；与上轮 TEMP-T-021 阻塞记录分开保留。

生产浏览器 **10/10** 通过：公开资源摘要、匿名隐藏 IAM 检查、同文档退出、原生 IAM/Nextcloud/Immich 匿名桥的确认、具名详情、刷新保持匿名及显式登录可用；另以本浏览器原生结果回执复显英文 1280px、简中 390px、法语 320px、德语 390px 的布局，均没有横向溢出或关闭按钮重叠。英文完成提示正文实际使用约 281.6px（可用 283.7px），生产桌面/中文手机截图人工复核通过。生产验收没有提交真实账号密码，真实身份流程仍沿用上一轮 ln 固定制品结果；本次纯样式修复不重新启动 ln 隔离栈。AUTHUX-R-003 本轮排版缺陷关闭，M3 恢复完成；全计划仍因上述全量文档门禁保持 partial，不归档。

原始结果、前后对照与截图在本机 `/tmp/anas-logout-layout-20261102/`；公开验收材料另同步至 finance 本轮受保护目录。远端任务目录不是共享发布制品库，本机临时目录不视为持久共享归档。剩余动作仅为无关 Mail Access 文档门禁恢复后再完成全计划归档；本轮没有新增 Git 提交。

本轮公开验收归档 `acceptance-public.tar.gz` 共 15 个文件、304924 字节，SHA-256 `dfbecb9bbdf5c2ce9e297658a5f041da382f1394dac03932d3b6fe91c9856571`；生产浏览器测试后的最终只读快照再次确认门户与 Casdoor healthy、其他 40 个容器未变。


### 2026-11-03 内部导航未跳转（重新打开 M2）

用户确认 ANAS 目录账号在 auth 应用卡片页仍未跳转，且邮件和门户各出现两个卡片。实际浏览器核对组织为 anas；同一会话新开 auth 根地址进入门户，但 Casdoor「我的账户」内点击「首页」经 React 路由进入 `/apps`，没有经过服务端入口过滤器。当前 `/apps` DOM 中没有受保护登录扩展。此前原生验收只覆盖顶层新文档导航，缺少内部首页链接与历史导航的反例；AUTHUX-R-002 重新打开，保留此前通过基线。

重复卡片对应 `app-anas-mail-reauth`、`app-anas-user-portal-reauth` 两个无 homepageUrl 的内部再次验证客户端，不能删除其认证登记。候选修复继续复用 Go 补丁：为原生 HTML 加入只把内部入口导航交回同源服务端的短脚本，不自行判断登录身份、不接收跳转地址、不额外检查 IAM；原生应用卡片接口排除受管 reauth 客户端，保留认证与管理 API。无新增服务、依赖或前端构建链。待单元/浏览器反例、ln 隔离、finance 定向发布及回退核验。

本轮候选验证：固定 Casdoor Go 1.25.8 的入口、HTML 普通/压缩输出及条件缓存反例、内部客户端卡片测试通过；JavaScript 导航反例 11/11。ln 使用本次专用引擎和全新 Samba 假域，实际浏览器 19/19，包含内部首页链接、history 进入 apps、卡片去重而 reauth 登记仍在、普通/已有 IAM/已有门户会话、恢复管理员及退出隔离。候选 Casdoor 二进制 `3dd6642b85f78d6b5a6ca2a15d2f49e943fd507abdaf75670a8d06650e301ab2`；从上一轮生产固定 Casdoor 源加 0014，不包含并行任务的 0012 撤权改动；门户使用已部署排版修复制品 `907bb353414b33e330d0cddc1a6799502829e23f6160d4a4483809f8be02d7af`。

两次夹具失败保留：首轮浏览器脚本默认 macOS Chrome 路径导致 Linux 镜像无法启动；修正为采用 Playwright 自带浏览器。第二轮门户只读目录被父进程 umask 收紧为 0700，门户启动失败并使登录入口 502；确认目录实际权限后显式设为 0755、补齐隔离图标并等待健康，再完成完整 19 项重跑。没有用失败场景拼接通过结果。

ln 已回收本次测试容器、专用引擎/socket/netns 和假域数据/凭据；Docker/containerd 专属 unit inactive，默认 Docker **47→47 严格快照相同**（身份、配置、镜像、状态、启动时间和重启计数）。无默认 Docker 写操作。本轮文档构建、Module 文档、需求归属及状态门禁通过；全量用例门禁仍受无关 LLNG-READY-T-002、LLNG-READY-T-006、TEMP-T-021 摘要过期阻塞。finance 待定向发布与生产验证。


finance 发布前两次严格基线守卫停止，尚未写入运行镜像：第一次是并行 Mail Access 新增四个 `ma20261103-7fe2c1-a2` 临时容器，第二次为其中 IAM 夹具重新启动。原有 41 个生产容器及配置完整相同。发布守卫仍严格比较全部生产容器和配置，只把已观察到的这四个独立测试容器单独留存前后记录；不把它们的并行变化声称为未变，也不操作这些容器。

第三次守卫另发现同一 Mail Access 隔离项目新增 mail/bookkeeping 两个容器，生产 41 个仍严格相同。最终独立记录的范围是该已核实项目的六个容器（database、directory、iam、proxy、bookkeeping、mail），其他名字仍受新增/删除/变更守卫约束。


本轮 finance 发布完成：Casdoor 镜像 `sha256:3744fcff0697eae6840158d221f2f60d64b2989ace0aa950b0cc2f2f979f5bd2`，`/server` SHA-256 `3dd6642b85f78d6b5a6ca2a15d2f49e943fd507abdaf75670a8d06650e301ab2`，HTML 导航脚本 SHA-256 `b450e7d4ed9d6f9375dfc62e7e8f5b9a4f2628f51646c7c600ad30611d051cf3`。活动 deployment 仍为 `20261030T045229Z-5a28887a`；门户及 Casdoor healthy。原有其余 **40 个生产容器**的身份、镜像、配置、状态、启动时间与重启计数严格相同；生产配置、Hook、模板及恢复登记均未变。独立 Mail Access 六个测试容器单独保留前后快照，不作运行状态未变结论。

生产真实 CA 检查通过：auth 根、`/login`、`/login/anas` 返回固定门户入口 303；恢复入口 200；`/account` HTML 为 no-store 且新导航脚本摘要精确一致。当前用户浏览器的旧 IAM/门户会话已不可用，旧 Casdoor 文档内部导航曾进入 404/原生目录登录；刷新普通入口后进入正确的门户 OIDC 授权页，加载新脚本一次，密码恢复链接指向门户。新开根地址及新加载账户页也正确进入该门户授权流程；浏览器网络回执确认新授权文档不是磁盘缓存或 service worker 响应。本轮未输入生产密码、未重建真实生产用户登录，因此不宣称生产已登录卡片 UI 和生产账号登录后流程已重新实测；这两项以同一二进制的 ln 19 项真实身份验收为依据。已打开的旧 Casdoor 页面应刷新一次。

| 本轮要求 | 结果与依据 |
| --- | --- |
| AUTHUX-R-002 | 通过：Go 入口/普通及压缩 HTML/条件缓存检查、11 项导航反例、ln 内部首页链接与 history 跳转及普通/已有会话真实登录、生产固定入口与加载脚本回执；M2 恢复完成 |
| AUTHUX-R-001、R-003、R-006、R-007 | ln 19 项内包含恢复入口隔离、正常 OAuth、退出本地/IAM、另浏览器仍登录及刷新/后退抑制回归通过 |
| AUTHUX-R-004、R-005 | 沿用前轮已通过基线，本轮未更改对应语言和 AD 密码处理实现；不把未重跑的专用矩阵写成本轮新测 |
| APPCAT-R-001、R-007（本轮子范围） | ln 原生卡片 API 只保留一个门户和一个邮件主入口，reauth 认证登记仍可读取；不替代完整应用目录矩阵验收 |

回退标签 `anas-local/finance-auth-navigation-20261103:casdoor-rollback` 保留原镜像 `sha256:c240539b33e29860a13197615343fee2cef83b41c2aa1b0ef054dfa8d1a1af4a`。受保护发布目录 `/home/whl/anas-finance-auth-navigation-20261103/` 保存固定候选、基线、定向部署和 `finance-rollback.py`；回退脚本核对活动部署/配置/当前候选后仅恢复 Casdoor 并等待 healthy。脚本已语法核对，成功发布后未实际回切。

本轮产品修复及 ln/生产所述验证范围完成。全计划仍保留 partial，不归档：最终全量文档门禁阻塞为无关 LLNG-READY-T-002、LLNG-READY-T-006、TEMP-T-021 的 implementation_digest 过期；需求覆盖 33 文档/1081 条通过，VitePress 构建通过。下一步由这些任务复核其摘要后再完成全计划归档。本轮没有新增 Git 提交。


发布后最终只读复核通过：两个目标健康、原有其余 40 个生产容器及配置相同，回退标签仍指向原镜像；邮件和门户的主客户端、重新认证客户端四个原生公开登记均可读取。公开证据包 `acceptance-public.tar.gz` 已同步并在 finance 校验，16 个文件/32143 字节，SHA-256 `dd2a88e81a5b09c5eccde32ff504712b46287d944c250582e0a67abae5672650`。本地材料 `/tmp/anas-auth-navigation-20261103/`，ln 脱敏记录 `/home/whl/anas-auth-navigation-test-20261103/`，finance 发布与回退目录 `/home/whl/anas-finance-auth-navigation-20261103/`。临时本地副本不是共享持久归档，远端受保护任务目录不是共享发布制品库。需求/计划状态索引最终校验通过。

### 2026-11-03 finance 原生 LLNG 会话复验（待执行）

AUTHUX-T-003 的原生门户驱动补支持 finance 同机的 Playwright 连接及明确测试用户参数，保留只接受两个既有假域的守卫，不导出密码/浏览器控制端点。源码增量21 SHA-256 `c90fca082096988ad99f04f1e388e568b627201faf96969f16932c101fa5c32e`。排队等待 f 的 Nextcloud 测试结束后再验证普通退出、另一浏览器保留、真实重新认证和目录禁用撤销；独立测试驱动最后恢复标记用户启用。尚未获得结果，不复用旧镜像通过结论。


2026-11-03 当前 LLNG95/门户ac946 候选的 AUTHUX-T-003 本机 Chrome 首轮建立两个真实独立会话，但全应用退出反馈仍为部分未确认，整轮不通过。当前测试 Nextcloud 被停止，正恢复依赖后定位，不能把失败直接归于 state 或放宽完整确认断言。账号启用、中央会话撤销与本机临时凭据删除均已清理。当前源摘要/失败诊断和逐步复验统一记入 [LLNG 上线计划](../../../modules/llng/dev-docs/plans/llng-production-readiness.md)，不沿用旧6项通过替代新制品验收。


随后当前LLNG95/门户ac946的本机Chrome b轮6/6通过，含原生一次回跳确认、两浏览器隔离、重新认证及真实目录撤销；测试账号/中央会话/本机凭据清理通过。实际源和报告摘要见上述LLNG计划，a轮依赖未启动造成的部分反馈记录保留，不把子矩阵通过扩大为全应用整体发布通过。

## 2026-12-06 R-001/002/004/005 改由 LLNG 承接

用户确认四项判据改由 LLNG 承接、ID 不变，判据原文已在需求中改写。上文 Casdoor 时期的通过记录只保留为历史，
不计入 LLNG。逐项核对现有 LLNG 证据：

| 需求 | 现有 LLNG 证据 | 是否覆盖 | 状态 |
| --- | --- | --- | --- |
| R-001 | AUTHUX-T-003 与 LLNG 上线计划 2026-12-02 门户 8 项：经门户发起的真实目录登录 | 只覆盖门户发起的登录，不覆盖直接打开 LLNG 入口及管理权限边界 | 2026-12-07 AUTHUX-T-011 通过，见末节 |
| R-002 | 同上 | 同上，未验证直接打开 LLNG 根入口后进入门户 | 2026-12-07 AUTHUX-T-011 通过，见末节 |
| R-004 | AUTHUX-T-004 门户侧八语 `ui_locales`（单元/页面）；LLNG-READY-T-004 原生中英文主题 | 门户侧覆盖；LLNG 是否按 `ui_locales` 显示、改密入口是否带语言未验证 | 2026-12-07 AUTHUX-T-011 通过，见末节 |
| R-005 | [LLNG 改密计划](../../../modules/llng/dev-docs/plans/llng-password-change.md)：PE25/PE22 页内改密、错误旧密码 PE5、原 OIDC 回跳 | 覆盖（2026-12-06 用户确认采用 LLNG 页内改密，判据与 LLNG-PWD-R-003/004/005 一致）；但证据基线是 LLNG 2.23.2 候选镜像 | 2026-12-07 当前制品重跑：LLNG-PWD 部分通过，需求另列反例未测，见末节 |

用例目录调整：AUTHUX-T-002/003 不再映射 R-001/R-002（其入口断言针对 Casdoor）；新增 AUTHUX-T-011
（`test-env/playwright/auth-llng-entry-native.mjs`）覆盖 R-001、R-002、R-004 的 LLNG 侧，驱动已写但尚未执行；
R-005 暂不在 `requirement_scope`；2026-12-06 确认采用 LLNG 页内改密后，由重跑 LLNG 改密用例（LLNG-PWD-R-003/004/005）承接，重跑后补入映射。

注意：R-005 要求改到门户改密，而已完成的 LLNG-PWD-R-003/R-004 验收的是 LLNG 页内改密后继续原 OIDC 请求。
两者是否并存（例如改密后是否仍须回到原 OIDC 请求）需用户确认，本次未改 LLNG 改密要求。

## 2026-12-07 nans LLNG r18 新栈实测（R-001/002/004 通过，R-005 部分）

环境：nans 新建 r3 栈（`/srv/llngrel-r3`，前缀 `anas_oidcm1203_`，域 `llngtest.invalid:18443`，amd64，当前工作树源码），部署 `20261206T174047Z-a3994b6c`；LLNG `2.23.4-r18` 镜像 `sha256:b1e9731500b4c4e8ff126b7cbb40958aa38ae5157ba8b16929116dd7bca4f92f`，门户 `0.1.0-r1` `sha256:bc6d9b6fe9789671feb4497c2df978570cf94265eada16420d6a7a1b1b9d3078`，Vikunja `2.8.0-r1` `sha256:53a257f17348dfdbfa2de9982f817aed82ba732f0900c3b0d7c68e6c7af3f359`。r1 栈 2026-12-05 的 `authux-t011f`（LLNG r17 开发构建，部署 `20261205T200939Z-27451dcc`）同为 37/37，但其后
LLNG Hook 改为由门户登记回调推导门户首页（`LLNG_PORTAL_HOME_URL`，R-002 所依赖），r18 只改退出确认、与本组判据无关；
为按当前代码验收，以当前源码新建 r3 栈重跑，不沿用 r1 结果。

| 需求 ID | 用例 / 运行 | 结果 |
| --- | --- | --- |
| AUTHUX-R-001 | AUTHUX-T-011 `authux-t011g` | 通过：匿名打开 LLNG 入口显示目录登录表单；无独立恢复管理员入口；普通目录账号（非管理员组）不能打开 LLNG Manager |
| AUTHUX-R-002 | 同上 | 通过：直接打开 LLNG 入口登录后进入门户首页，URL 不含令牌；已有 LLNG 会话再次打开入口直接回门户首页；不可信 `url` 参数不成为登录后目标 |
| AUTHUX-R-004 | 同上 | 通过：门户八语的静默检查与登录请求均带 `ui_locales`；LLNG 按固定回退显示（zh-CN→zh、zh-TW→zh_TW、fr/es 原生，ja/ko/de 因 LLNG 无该语言包回退 en），无未翻译标签；改密入口打开门户改密页并保持语言。37 项检查，报告 SHA-256 `3d6f2bf871a701ee592203c9987d0274a2353510f2ee9058f1ce47806b50ed61` |
| AUTHUX-R-005 | AUTHUX-T-012（LLNG-PWD-T-001/002/003：`pwd-t001`、`pwd-reset`、`pwd-expired`） | **部分通过**：LLNG 改密开关新装与持久化检查通过；`pwdLastSet=0`（773）与自然到期（532，`maxPwdAge` 临时缩短后恢复）两类用户从 Vikunja 发起 OIDC，错误旧密码不出改密表单也无 SSO 会话，正确旧密码出 PE25/PE22 表单，改密（PE35）后重新登录，回调 `state` 与原请求一致且只回调一次，Vikunja 用户 API 200。报告 SHA-256 `392973a7…`（reset）、`1dd5aa0e…`（expired）。**未覆盖**：改密表单按所传语言显示；锁定、禁用、不存在账号与网络故障不得取得改密表单/会话/授权码；URL 不传密码/令牌未单独断言 |

证据：nans `/srv/anas-release-test-nans-1113/archives/20261206-llng-release/evidence-authux-r3.tgz`，SHA-256 `dbb51b258ce5cb295fae90271321259bcef789d480bdec647331bf82bc8903f9`（已核对不含测试口令与 JWT）。测试栈 r3 已按记录路径删除。

用例：AUTHUX-R-005 补入 `requirement_scope`，新增 AUTHUX-T-012（复用 LLNG 改密驱动，覆盖范围如上）；AUTHUX-T-011 改为已执行。

结论：R-001、R-002、R-004 通过；R-005 判据中“与 LLNG-PWD-R-003/004/005 一致”的部分通过，但需求原文另列的语言显示及
锁定/禁用/不存在/网络故障反例未实测。计划保持 partial，待确认：补测这些反例，或按 LLNG-PWD-R-003/004/005 收窄 R-005。2026-12-07 决定补测，不收窄，结果见下节。

## 2026-12-07 R-005 补测与 LLNG r19 修复（完成）

AUTHUX-T-012 扩展（同一驱动 `llng-password-oidc.spec.mjs`）：门户八语言发起登录后核对改密表单语言；reset 模式下以测试用户
**本可进入改密表单的有效临时密码**分别在锁定、停用、用户不存在、目录不可达（暂停 `samba_dc`）时提交，核对无改密表单、无 LLNG 会话 Cookie、
无授权码回调、应用无令牌，随后同一用户正常改密作正向对照；全程核对请求与页面 URL 不含所用密码、应用令牌及
`access_token`/`id_token`/`refresh_token`/`token`/`password` 参数。锁定与停用经 `llng-directory-fixture.py`（只允许改本次运行创建的用户）
走 Samba 认证 LDAP 写入。

环境：nans 新建 r4 栈（`/srv/llngrel-r4`，同前缀与假域，当前工作树源码），部署 `20261206T180335Z-9b4fe762`（LLNG r18）。

失败记录（r18，保留）：`authux-t012a`/`authux-t012b` 中**锁定**失败：目录计算标志含 `0x10`，Samba Bind 返回 `data 775`，
LLNG 仍对有效临时密码显示改密表单。原因在上游 `Auth/AD.pm` `authenticate`：Bind 失败时只对 `52e` 显式拒绝，其余错误只要
`pwdLastSet=0` 或到期标志就进入改密。改密提交本身仍会被拒（改密步骤只接受 532/773），但违反“锁定不得取得改密表单”。
停用、不存在、目录不可达、语言与 URL 检查在 r18 已通过。

修复：LLNG r19 新增补丁 `0002-ad-change-form-bind-codes.patch`（+8 行），只在 Bind 错误为 532/773 时进入改密/到期路径，其余失败按原错误拒绝。
r4 上重建 LLNG：部署 `20261206T181513Z-6760bb3a`，镜像 ID `sha256:c39e01952a3728c12ceabb697946389b930d94049ba169bbc79147ec53f95887`
（平台清单 `sha256:63503c0d1ed7304dea40b5c9fffdfd5ba24edb394357be94e31950ae171ccf24`）；门户 `0.1.0-r1` `sha256:12239c96…`，Vikunja `2.8.0-r1` `sha256:0178642a…`。

| 需求 ID | 用例 / 运行（r19） | 结果 |
| --- | --- | --- |
| AUTHUX-R-005 | AUTHUX-T-012 `authux-t012d`（reset）、`authux-t012e`（expired） | **通过**：两模式八语言改密表单按所传语言显示（zh-CN→zh、zh-TW→zh_TW、fr/es 原生，ja/ko/de 按固定回退 en；非英文提示文本不同于英文，无空白标签），出示表单不建会话；锁定、停用、不存在均为 PE5、目录不可达为 PE6，均无改密表单、无 SSO Cookie、无授权码、无应用令牌；错误旧密码同样拒绝；773/532 改密后重新登录，回调 `state` 与原请求一致且只回调一次，Vikunja 用户 API 200；所有 URL 不含密码或令牌。不新增目录写权限：LLNG 仍以用户自身凭据改密（LLNG-PWD-T-001 `pwd-t001` 通过） |
| AUTHUX-R-001、R-002、R-004 | AUTHUX-T-011 `authux-t011j`（r19 回归） | 通过：37 项，报告 SHA-256 `3d6f2bf8…`（与 r3 相同） |

`authux-t011h`/`authux-t011i` 失败为测试环境所致：到期模式临时缩短的 `maxPwdAge` 尚未恢复，回归账号密码已到期（LLNG 正确走 532 路径）；恢复策略后 `authux-t011j` 通过。

证据：nans `/srv/anas-release-test-nans-1113/archives/20261206-llng-release/evidence-authux-r19.tgz`，SHA-256
`b86f39b0421db7272d5212cab75a823a5e0ad1dc3a2df2298edcda6653d6c733`（t012a–e、t011h–j、upgrade8、prove、pwd-t001 与构建输出；已核对不含测试口令与 JWT）。

用例：AUTHUX-T-012 步骤、断言与反例更新，实现文件加入 `test-env/scripts/llng-directory-fixture.py`；复审后更新 AUTHUX-T-012、LLNG-PWD-T-002/003、
LLNG-READY-T-001/002/006 实现摘要。

结论：R-001—R-007 均已通过（R-003/006/007 见 2026-11-02 与 2026-11-03 记录），计划完成归档。
