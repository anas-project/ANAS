---
doc_type: architecture
status: partial
created: 2026-10-24
updated: 2026-11-27
---

# 管理控制台界面改版

本文是 `anasd` 管理控制台（`web/`）与应急页（`web/emergency/`）的改版设计。外壳、主题、八种界面语言、任务抽屉、
会话失效后原地重新登录与未保存修改拦截（§2—§4、§7 的界面部分），以及参数展示元数据（§6.2）已实现；Module 设置页与各页面重做尚未实现。
要求与验收标准见[需求矩阵](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/console-redesign.md)
（`CONSOLEUX-R-*`），落地顺序见[实施计划](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/console-redesign.md)。
当前已实现的控制台行为仍以 [Web API 与管理前端要求](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/web-api-admin-console.md)
（`CONSOLE-R-*`）为准。

2026-10-24 用户确认：界面不受当前实现约束重新设计；支持暗色模式；界面文字、Module 参数的名称与说明、内置应用目录条目的显示名与简介都补齐
与门户相同的八种语言；Module 设置页单独设计，按参数特征决定控件与保存流程。

## 1. 不变的边界

改版只换界面，不放宽既有安全与部署约束：

- 后端只服务 OpenAPI 登记的路由（`CONSOLE-R-053`），没有 SPA catch-all；前端继续用 hash 地址区分页面。
- CSP 保持 `default-src 'self'`，不允许内联脚本与样式，不加载外部字体、图片或 CDN；任务日志仍按不可信文本渲染。
- 应急页保持独立的小型嵌入包（`CONSOLE-R-113`）。
- 运行时依赖为 `vue`、`openapi-fetch` 与基础组件库 Element Plus（2026-11-27 起，见下文 §8）；不引入路由库。
  组件库的颜色变量在 `web/src/element-theme.css` 中映射到主题变量，组件按需从 `web/src/ui.ts` 导入。
- 敏感值永不回显，敏感字段继续用 `unchanged` / `set` / `unset` 三种显式操作提交。

## 2. 信息架构

### 2.1 外壳

未登录时只显示居中的入口卡片（迁移模式、引导令牌、创建管理员、登录、代理认证不可用），不显示导航。
登录后进入「顶栏 + 左侧边栏 + 内容区」布局：

- **顶栏**：workspace 切换器、运行中任务数（点击打开任务抽屉）、会话剩余时间、语言、主题、退出。
  会话剩余时间平时是小标签，进入最后 5 分钟才升级为横幅并提供「延长」。
- **侧边栏**分组：

| 分组 | 页面 |
| --- | --- |
| — | 概览 |
| 工作区 | 全局设置、Module、部署、网络 |
| 运维 | 备份与快照、宿主（Incus）、任务 |
| 安全 | 审计、访问与证书 |

原「生命周期」「Module 管理」「Module 本地管理员」合入 Module 页；原「配置」拆为「全局设置」与各 Module 的设置页。
窄屏（< 768px）时侧边栏收为抽屉，表格改为卡片列表。

### 2.2 地址

地址形如 `#/w/<workspace>/<page>[/<sub>]`，例如 `#/w/main/modules/nextcloud/settings`。Module 详情为
`#/w/<workspace>/modules/<module>[/<标签>]`，标签取 `settings`、`commands`、`admins`、`leases`，省略时为概览；
任务页的第三段是状态筛选（`active`、`failed`、`succeeded`），概览的“失败的任务”直接链接到 `#/w/<ws>/jobs/failed`。
旧地址 `#/w/<ws>/modules/manage|lifecycle|admins|settings` 打开 Module 列表。workspace 进入地址后，
刷新、前进后退和分享链接都保持同一上下文；不属于当前账号可见范围的页面回到概览。
只有一个 workspace 时切换器只显示名称，不显示下拉。

## 3. 视觉与主题

### 3.1 颜色变量

所有颜色来自 `:root` 上的语义变量，组件不写字面颜色：

| 变量组 | 用途 |
| --- | --- |
| `--bg`、`--surface`、`--surface-raised`、`--border` | 页面、卡片、浮层、分隔 |
| `--text`、`--text-muted`、`--text-inverse` | 正文、次要文字、反色 |
| `--accent`、`--accent-hover`、`--focus-ring` | 主操作、焦点 |
| `--ok`、`--warn`、`--danger`、`--info` 及其 `-bg` 变体 | 状态色与浅底 |

深色值在 `@media (prefers-color-scheme: dark)` 下用 `:root:not([data-theme="light"])` 重定义，
并在 `:root[data-theme="dark"]` 下再定义一次，使「跟随系统」「浅色」「深色」三档都只改变量。

### 3.2 主题选择

三档：跟随系统（默认）/ 浅色 / 深色，存在本浏览器 `localStorage`，读写异常时按跟随系统处理。
CSP 不允许内联脚本，也不为主题新增控制台路由，因此首屏由 CSS 按系统偏好直接渲染；`main.ts`
在挂载前读取手动选择并设置 `data-theme`。只有手动选择与系统偏好不同时才可能出现一次短暂切换，
这是为不增加路由所接受的代价。

### 3.3 对比度与状态表达

正文与背景在两种主题下都达到 WCAG AA（正文 4.5:1、大字与图标 3:1）。状态不只靠颜色：
徽章同时带图标或文字（例如「● 运行中」「▲ 需要处理」）。尊重 `prefers-reduced-motion`。

### 3.4 组件

按钮（主要、次要、危险、幽灵）、输入框、下拉、分段按钮、开关、标签输入、键值编辑器、徽章、表格、
空状态、骨架屏、提示条、确认对话框、抽屉、通知。所有组件可键盘操作，焦点可见。对话框与抽屉关闭后焦点回到打开它的
元素；操作完成后自动打开的任务抽屉回到最后获得焦点的触发按钮（按钮在请求期间被禁用，浏览器自身无法恢复）。

## 4. 通用交互

### 4.1 危险操作分级

| 级别 | 例子 | 确认方式 |
| --- | --- | --- |
| 普通 | 刷新、筛选、生成计划 | 无 |
| 有影响 | 启停 Module、普通 apply | 对话框列出影响范围 |
| 高危 | 数据迁移、恢复、删除快照、宿主动作、回滚 | 对话框列出影响并要求输入目标名称 |

需要近期认证（step-up）的操作在对话框内完成重新认证，成功后继续原操作，不丢失已填内容。目前用于生成部署计划与查看
Module 本地管理员密码；代理认证来源不弹窗，由代理断言近期登录。高危操作统一要求输入 workspace 名称：部署的风险变更
（原确认词 `APPLY` 改为 workspace 名）、Incus 供给与镜像清理、设置页的数据迁移。快照恢复、快照删除与备份恢复在控制台
只生成宿主命令，不在浏览器执行，因此不经过此确认。

### 4.2 长任务

任何创建 job 的操作完成提交后自动打开右侧任务抽屉，显示实时事件、可取消状态与结果；
关闭抽屉不影响任务。完成或失败时出现通知，失败通知保留到用户关闭。任务页保留完整历史与筛选。

控制台只跟踪本页面创建的任务和会话开始时仍在运行的任务（登录或刷新时读取一次 `/jobs`），之后逐个订阅任务事件流，
不定时轮询任务列表：轮询本身是已认证请求，会不断推迟会话的空闲超时。顶栏任务按钮显示正在运行的数量。
生成部署计划会创建一条计划任务，但计划随响应一起返回，抽屉此时会遮住要检查的差异，所以这类任务只跟踪、不打开抽屉。

### 4.3 加载、空状态与错误

首次加载用骨架屏（`SkeletonList`）；空状态（`EmptyState`）说明下一步（例如「还没有 workspace，在宿主执行 `anas init`」）。
错误显示在出错的表单或卡片内，给出原因与可执行的下一步；断网与会话失效使用全局提示条。
会话失效后弹出重新登录，登录后回到原地址，未保存的表单内容保留在内存中。

### 4.4 未保存修改

设置页有未保存修改时显示标记，离开页面或切换 workspace 前确认。

## 5. 页面

- **概览**：Module 运行汇总（运行中、需检查、已停止）、最近部署与工作区运行状态、运行中与失败的任务、最近一次备份与快照、
  证书签发方与到期时间，以及“待处理”列表：明文 HTTP 访问、未应用的 Module 变更、失败任务、状态异常的 Module、
  临时证书或 14 天内到期的证书；Module 列表不可用时，工作区运行状态为「部分异常」也列入。每张卡片与每条待处理项都链接到
  对应页面。各卡片的数据源独立读取，一个来源失败只让该卡片留空；快照列表与运行状态可能较慢，只让各自卡片显示「正在读取」，
  不阻塞整页。证书到期时间来自 `GET /api/v1/system` 的 `certificate_expires_at`（服务证书的 NotAfter）。
- **全局设置**：`global.*` 参数，使用与 Module 设置页相同的字段组件（§6）。身份、动态 DNS、回滚快照等结构化字段
  不在配置字段列表中，本次改版不提供表单，仍通过 CLI 或配置文件修改。配置接口仍接受其中一部分字段的修改
  （见[配置结构参考](/reference/configuration#原生结构化字段)）；变更计划把改变 lock 记录的修改标为
  `update-modules-then-apply`，设置页与部署页据此提示先“更新 Module”再应用，而不是等 apply 报 `lock_stale`。
- **首次部署（引导阶段）**：概览顶部显示「选择 Module → 填写参数 → 部署」三步的完成情况和一个“下一步”按钮。
  导航顺序为「Module → 全局设置 → 部署」。Module 页是选择页，应用在前，系统组件收在折叠区，附加组件（如 Nextcloud 的 Collabora）在主应用卡片下勾选；
  已选 Module 缺少统一登录等能力的提供者时，保存栏提示并可打开对话框选择提供者：每个 Module 一张卡片，
  显示包内图标（`GET /api/v1/workspaces/{ws}/modules/{module}/icon`，SVG 带沙箱 CSP）、显示名、简介与依赖；
  选中时连同 `requires` 依赖一起选中，仍被其他已选 Module 依赖的不能取消，缺少 `iam` 等能力时列出可选提供者。
  保存走与设置页相同的 validate → 保存，然后进入配置。配置页按「全局 + 每个有参数的已选 Module」分页，
  非最后一页的按钮是「保存并继续」，最后一页保存后进入部署。部署成功、证书就绪后才进入 enrollment。
  DNS 服务商字段下方列出所选服务商需要的凭据（取自 `internal/dns/providers.yml`），只显示已设置/未设置；
  填写后经敏感操作 `secrets.<KEY>` 存为共享 workspace 密钥，lego 与 DDNS 使用同一服务商时共用，服务端只接受
  注册表中的凭据名，请求体里的原始 `secrets` 仍被拒绝。
- **Module 列表**：显示应用目录的显示名与简介（`ModuleState.applications`，服务端按 `Accept-Language` 解析并沿用
  应用目录的语言回退顺序，控制台不另存文本）、版本、运行与健康状态、待应用变更（待部署、待更新、待移除），行内
  启动、停止、重启。默认只列出已启用或已部署的 Module，其余放在“显示未启用的 Module”后面。多个 Module 一起启停与
  临时存储状态放在列表下方的折叠区。
- **Module 详情**：标签为「概览」「设置」「命令」「本地管理员」「计算租约」，Module 没有对应内容时不显示该标签：
  没有参数或未启用时无「设置」，活动部署未冻结命令时无「命令」，没有本地管理员或计算租约时也不显示。启用、停用与
  更新到目录新版本在概览标签，启停按 §4.1 确认。`risk: destructive` 的命令需要一次性 step-up 证明，而现有 step-up 接口
  不签发该动作，因此控制台只显示对应的 `anas module invoke` 命令，不显示禁用按钮。
- **部署**：步骤条「生成计划 → 查看差异 → 应用」。差异按 Module 列出新增、更新、移除，每项带符号与文字标记，
  移除排在最前并标为有风险。差异由计划的 Module 集合与 Module 列表的已部署、已安装版本比较得出；部署计划本身不含
  “相对当前部署”的对比，参数层面的修改不在此表中，可在“计划详情”中查看。应用前的确认对话框列出这些 Module。
  回滚以「部署历史」列表呈现，每行提供「预览回滚影响」；回滚的执行仍在宿主 CLI。
- **网络**：租约网络、地址、规则三个视图，可按租约、实例、地址、域名或端口搜索。
- **备份与快照**：快照与备份各一个列表，「创建快照」在右上角并以对话框填写；恢复与删除只生成宿主命令。
- **宿主（Incus）**：预检、供给、镜像清理统一为「计划 → 确认 → 执行」，确认对话框列出将执行的变更并要求输入
  workspace 名称。完整会话下宿主页始终列在导航中；没有宿主动作服务，或 `anasd` 不以 root 运行而只能执行运行时动作时，
  整页说明原因，不显示禁用的控件。
- **任务**：历史列表、状态筛选（地址第三段）、详情与事件流。
- **审计**：按日期范围、操作者、动作前缀、结果筛选，筛选在服务端分页前完成（`GET /api/v1/audit-events` 的
  `type`、`actor`、`outcome`、`since`、`until` 参数），游标只在相同筛选条件下有效。
- **访问与证书**：证书签发方与到期时间、直连与代理入口、CA 下载及 Windows、macOS、iOS、Android、Linux 的安装说明、
  应急页说明。页面不出现里程碑代号（例如原页面上的「M1C」）。

## 6. Module 设置页

### 6.1 现状与缺口

配置接口 `ConfigField` 已提供：`type`（`string`/`bool`/`int`/`enum`）、`allowed_values`、`constraints`
（数值范围、长度、`pattern`、`format`：`iana_timezone`/`language_tag`/`locale`/`ipv4`/`dns_name`）、
`sensitive` 与 `sensitive_state`、`default_source`、`input_required`、`must_resolve`、`editable`、
`edit_command`、`effect`、`apply`、`description`。

缺口：

- 202 个 Module 参数中 128 个是 `string`，其中大量实际是结构化值：逗号分隔列表（`repository_allowlist`）、
  带单位的大小（`memory_limit: 1G`）、JSON 对象（`agent_runtime_images`）、成对数值（`trashbin_retention_obligation: "60,365"`）。
  只看 `type` 只能渲染成文本框。
- 没有面向用户的参数名称；`description` 只有一段英文，而且写在 `changes.<param>` 下，讲的是修改影响而不是参数含义。
- 没有分组和「高级」标记，25 个 Module 的参数只能平铺。

### 6.2 参数展示元数据

每个 Module 目录新增 `presentation.yml`（随 Module 包发布），全局参数使用嵌入的
`internal/runner/globals.presentation.yml`，每个参数一项：

```yaml
parameters:
  memory_limit:
    label: { zh-CN: 内存上限, zh-TW: 記憶體上限, en: Memory limit, ja: …, ko: …, fr: …, de: …, es: … }
    help:  { zh-CN: PHP 进程可用的最大内存。, …八种语言… }
    group: resources
    format: size
    units: [M, G]
    advanced: true
```

不写进 `module.yml` 的原因：八种语言的名称与说明每个 Module 约有上百行，放在 manifest 里会淹没行为声明，
也让只改文案的修改触碰行为审查；单独文件与已有的 `localization.yml` 同样位于 Module 目录，打包规则只排除
README 与 `localization.yml`，因此会随 Module 发布。

- `label` 与 `help` 只接受八种界面语言且不得为空；内置 Module 必须八种齐全（CI）。第三方 Module 可缺省，
  缺失语言按应用目录规则回退。`changes.<param>.description` 保留为修改影响说明，不再当作参数说明显示。
- `group` 取固定词表：`access`（访问与域名）、`identity`（身份与登录）、`storage`（存储与数据库）、
  `features`（功能开关）、`resources`（资源限制）、`schedule`（定时与间隔）、`logging`（日志）、
  `localization`（语言与时区）、`credentials`（凭据）、`integration`（外部集成）、`other`（其他，缺省值）。
- `format` 在既有校验格式之外增加只用于展示的形态：`list`、`size`、`duration`、`url`、`port`、`pair`。
  展示形态不放宽校验：保存时仍按原 `type` 与 `constraints` 由服务端校验。
- `units` 只用于 `size`（B、K、M、G、T，按 1024 进位）与 `duration`（seconds、minutes、hours、days）；存储值保持
  Module 原本接受的写法：`int` 参数以第一项为存储单位并换算回去，`string` 参数保存为数字加单位字母（如 `512M`）。
- `advanced: true` 的参数默认折叠。
- 未知键、词表外取值、未声明的参数都会使 Module 加载失败。

`ConfigField` 增加 `label`、`help`（按请求 `Accept-Language` 选出的一种文本）、`group`、`format_hint`、`units`、`advanced`。
服务端选择语言，前端不携带全部 Module 的八语言字典。

### 6.3 按四个特征决定界面

**值的形态 → 控件**

| 形态 | 判定 | 控件 |
| --- | --- | --- |
| 开关 | `type: bool` | 开关 |
| 少量枚举 | `enum` 且 ≤ 4 项 | 分段按钮；选项含义写在参数说明里（展示元数据没有逐项说明） |
| 较多枚举 | `enum` 且 > 4 项 | 下拉 |
| 整数 | `int` | 数字框，显示 `minimum`/`maximum` |
| 时长 | `format: duration` | 数字 + 单位，保存时换算回原单位 |
| 大小 | `format: size` | 数字 + 单位下拉 |
| 列表 | `format: list` | 标签输入，逐项按 `pattern` 校验 |
| 成对值 | `format: pair` | 两个并排数字框 |
| JSON 对象 | `format: json_object` | 键值编辑器，可切换原文 |
| 时区、语言、地区 | `format` 为 `iana_timezone`/`language_tag`/`locale` | 可搜索下拉 |
| 域名、IP、URL、端口 | 对应 `format` | 带即时校验的输入框 |
| 域名前缀 | 参数名 `domain_prefix` | 输入框后实时显示完整地址 |
| 敏感值 | `sensitive: true` | 只显示「已设置/未设置」，操作为「替换」「清除」 |
| 其他字符串 | 其余 | 文本框；有 `pattern` 时即时校验 |

`enum` 中的 `auto` 选项必须说明自动时会选什么（例如「自动：已启用 PostgreSQL 时用 PostgreSQL」）。

**值的来源 → 默认值显示**

| `default_source` | 显示 |
| --- | --- |
| `static` | 占位文字显示默认值，修改后出现「恢复默认」 |
| `inherited` | 「继承全局：zh-CN」，可切换为单独覆盖 |
| `host` / `runtime` | 「由宿主/运行时决定」，并显示当前解析值 |
| `generated` | 「自动生成」，不提供输入框 |
| `none` 且 `input_required` | 标为必填，页面顶部提示直到填写 |

**修改影响（`effect`）→ 标记与保存流程**

| `effect` | 字段旁标记 | 保存后 |
| --- | --- | --- |
| `hot_reload` | 无 | 应用后不重启 |
| `reconcile` | 同步 | 进入部署计划 |
| `container_recreate` | 重启容器 | 计划中列出受影响容器 |
| `data_migrate` | 数据迁移（警告色） | 提示先备份，按高危确认 |
| `credential_rotate` | 轮换凭据 | 表单内只读，跳转到轮换操作 |
| `immutable` | 锁定 | 只读，显示不可修改的原因 |

`editable: false` 的字段一律只读，并显示 `edit_command` 给出的操作指引。

**重要程度 → 排布**：按 `group` 分节，固定顺序同 §6.2 词表；`advanced` 字段在每节末尾折叠。
提供跨分组搜索，按名称、说明和参数键匹配。

### 6.4 页面与保存

- 顶部：Module 名称、运行状态、待应用修改数。
- 中部：分组表单与搜索。每个字段显示名称、说明、控件、默认值来源标记、影响标记与参数键
  （例如 `modules.nextcloud.config.memory_limit`），方便与 CLI 对照。宽屏（≥60rem）每行左侧是名称与说明，
  右侧是控件与默认值。表单前部只放必填且无默认值、首次部署后不可修改、DNS 服务商及其凭据这几类字段，
  其余收在表单末尾的同一折叠区，仍按分组分小节。时区、默认语言与地区格式默认取主机设置，并可一键改用浏览器设置。
- 选项显示名称：enum 用 `presentation.yml` 的 `values`；DNS 服务商用下拉框列出注册表中的服务商名称；
  语言与地区格式用浏览器 `Intl.DisplayNames`；时区附当前 UTC 偏移；`auto` 与布尔默认值按界面语言显示。
- 底部常驻保存栏：「N 项修改，其中 1 项会重启容器」，按钮「保存并生成计划」。
  点击后右侧抽屉列出每项修改前后对比与影响，确认后保存（带 `If-Match` 版本校验）并跳到部署步骤条；
  版本冲突时提示重新加载并保留本地修改供对比。
- 全局设置页使用同一套字段组件与保存栏。
- Module 设置在 M3 先作为 Module 页的「设置」标签，用下拉选择已启用的 Module；M4 的 Module 详情页再承接。
  Module 的启用与停用不再放在设置页，统一由 Module 管理完成。
- 值无法用对应控件表示时（例如 `pair` 参数写成 `auto`），字段退回原文编辑；切换界面语言只重新获取参数文案，
  不丢弃草稿。版本冲突时重新加载最新配置并重放本地修改，对方也改过的参数会被标出。

## 7. 语言

- 控制台与应急页支持与门户相同的八种语言：`zh-CN`、`zh-TW`、`en`、`ja`、`ko`、`fr`、`de`、`es`，
  选择器顺序与名称写法与门户一致。
- 初始语言按浏览器语言匹配；匹配规则与门户相同：繁体地区归 `zh-TW` 并先回退简体中文，其余未支持语言回退英文。
  手动选择存在本浏览器。
- 界面文本按页面拆文件，八种语言键集合必须一致，测试在缺键时失败。
- 日期、数字、文件大小、相对时间统一用 `Intl` 按当前语言格式化。
- Module 参数的名称与说明来自 §6.2 的 manifest 元数据，由服务端按请求语言选择。
- 内置 Module 应用目录条目（manifest 的 `applications[]`）的 `display_name` 与 `summary` 补齐八种语言，
  manifest 校验在缺任一语言时失败；门户与控制台都经 `internal/appcatalog` 解析，回退规则不变。
  条目的 `description`、`documentation_url` 与分类文案仍只要求 `zh-CN` 与 `en`。
- 控制台 Module 页的应用名与简介直接取自应用目录，不另存一份控制台文本。
- 实现后新增参考页「界面语言支持」（中英双语），列出控制台、应急页、门户、应用目录、Module 参数元数据、
  CLI 各自支持的语言、语言选择方式、回退规则、新增语言的步骤与负责校验的测试；
  各应用自身界面语言仍见 [Module 时区与语言支持矩阵](/reference/module-localization)。

## 8. 否决的方案

| 方案 | 否决理由 |
| --- | --- |
| 不用组件库、全部自行实现（2026-11-27 撤销） | 原先为控制依赖、体积与 CSP 而否决组件库。实际页面增多后，原生下拉框等基础控件与整体样式不一致，用户确认改用 Element Plus：它的弹层定位通过 DOM 样式属性设置，不需要放宽 CSP；颜色经主题变量映射，深浅主题与对比度检查仍然有效 |
| history 模式路由 | 需要服务端 catch-all，违反固定路由登记 |
| 为主题首屏新增 `theme.js` 路由 | 只为避免少数情况下的一次切换而扩大路由面，收益不足 |
| 只按参数名推断控件 | 名称约定不稳定，新 Module 容易渲染错；改为 manifest 显式声明，名称推断只保留 `domain_prefix` |
| 前端打包全部 Module 八语言文本 | 体积随 Module 增长，且与运行时安装的 Module 版本不同步；改为服务端按语言返回 |
| 运行时机器翻译 | 质量不可控、需要外部服务，与离线部署冲突 |

## 9. 与既有要求的关系

`CONSOLE-R-*` 中的安全、认证、会话、路由登记和 API 契约要求继续有效。改版中被替换的纯界面要求
（例如导航顺序、页面划分）在实施时逐条复核，按[需求编写规范](/developer/requirement-authoring) §7
标为已废弃并写明由哪条 `CONSOLEUX-R-*` 取代，不静默删除。
