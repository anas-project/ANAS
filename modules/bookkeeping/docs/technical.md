# 记账工具技术说明

<!-- generated:module-identity:start -->
> 状态：当前实现；对应 `0.1.0-r1` / `anas.module/v1`.
<!-- generated:module-identity:end -->

状态：内部实现候选，PostgreSQL 18.6 与 Dex v2.43.1 的隔离 HTTP 组合已验证；已有开发中的 Module 包装候选；隔离 AD／Casdoor 邮件配置浏览器闭环已验证，真实 Core 安装和完整业务界面尚未验收。

`ledger/model.go` 定义基础模型。五类来源使用稳定键，每类初始提供 `reference`、`party`、`date`、`amount` 四个可选字段，分别校验文本、日期及金额类型。未知分类或字段拒绝，不隐式扩展结构。每笔金额必须为非负十进制字符串（最多 64 位整数、32 位小数）并附 3—12 位大写币种代码；代码只校验格式，不声称币种代码已通过外部目录认证。方向由资金记录类型表达，不执行统计或分摊。资金发生日期未知时留空，不用材料收取时间补齐。

`ledger/schema.sql` 和 `store.go` 使用 PostgreSQL 精确 `numeric`、结构化字段 JSONB 和带账本 ID 的复合外键。交易／资金／证据／附件关系在同一事务替换，版本比较拒绝并发过期更新；错误回滚原版本。v2 的 `ledger/originals.sql` 新增原件内容表，保存精确 `bytea`、大小、SHA-256 和创建时间；`SaveOriginal` 原子保存元数据与内容。历史只有元数据的材料不会被虚构为已保存文件。材料 ID 不可被后续导入静默覆盖。读取详情在只读可重复读事务中完成，列表最多返回 100 条摘要；完整分页和筛选属于后续界面阶段。

启动迁移在事务锁下依次核对 v1／v2 SQL 摘要；未知版本、缺失历史或摘要变化拒绝启动，不自动覆盖。所有表使用 `bk_` 前缀，应用应使用专用数据库。数据库连接与业务错误经固定错误码返回，不输出 DSN 或驱动细节。

`ledger/session.go` 仅接收已通过 OIDC 验证的身份；公开 HTTP 不允许客户端直接构造该身份。账本唯一键为 issuer 与 subject，会话保存令牌摘要、sid、令牌签发时间及到期时间。登录 state 与浏览器 secret 的摘要用于一次性消费，流程期限为五分钟。登录建立与后台退出按 issuer 串行；退出记录阻止迟到回调恢复已撤销会话，jti 重放被拒绝。退出记录保留十分钟，覆盖五分钟登录流程窗口。系统五态、用户四态及确认记录尚未实现。

`service/oidc.go` 复用 go-oidc 的 RS256 验证；只接受 HTTPS 且与 issuer 同源的 discovery 端点，不跟随重定向。回调验证签名、issuer、audience／azp、nonce、时效和可选 access-token hash。ANAS 模式要求 UUID 形式的身份锚点，独立模式接受不透明 subject。回调、会话和内容 API 始终使用配置的 issuer。

`service/http.go` 仅从受保护 Cookie 推导账本，忽略请求中的所有者。写操作包括原件上传、删除、退出和协议回调；浏览器退出校验 Origin 与 CSRF，back-channel 拒绝携带浏览器 Cookie 或 Origin。来源定位仅作为数据返回，不代用户下载或执行。最小页面输出经 HTML 转义，API 返回 JSON，禁用缓存。 页面模板在 `service/pages.go`，文案按具名键存于 `service/i18n.go` 的八语字典，测试校验各语言键与格式占位符一致。语言依次取本应用内选择（切换链接 `?set_lang=`，存 `__Host-bookkeeping-lang`，只在本应用有效，`?set_lang=portal` 清除）、门户语言（启动链接 `?lang=`，存 `__Host-bookkeeping-portal-lang`）、`Accept-Language`、私有配置 `default_language`（Hook 投影 `DEFAULT_LANGUAGE`）、英文；两种查询参数读取后都从查询串移除，不影响 `/settings/mail` 等严格查询校验；显式指定不支持的语言直接用英文。首页读取最多 100 份原件摘要（达到上限显示“至少”）、本地邮件接收记录，并以 5 秒期限调用与 `/settings/mail` 相同的 Mail 订阅查询；任一部分失败只在对应卡片提示，不影响其他部分。HTML 路由（`/`、`/materials*`、`/settings/mail*`）的失败按原状态码渲染本地化错误页，`/api/*` 仍返回 JSON 错误码。时间以 UTC 显示。后台明文 HTTP 监听应置于受控 HTTPS 代理之后。

`service/materials.go` 提供 `GET /materials`、`POST /materials/upload`、`GET /materials/{id}` 及确认删除表单。API 为 `GET/POST /api/materials`、`GET /api/materials/{id}/content`、`GET /api/materials/{id}/usage`、`POST /api/materials/{id}/delete`。上传为 multipart，且仅接受 `csrf` 和 `file`；删除为表单 `csrf` 和 `confirm`（原件 ID）。写入口要求配置的同源 Origin 和当前会话 CSRF。201 表示原子保存，204 表示删除；400 为格式／确认无效，404 不可访问，409 仍被引用，413 超限，503 为存储或完整性错误。

`max_original_bytes` 默认 20971520；0 或省略取默认值，正值上限为 1073740800。流式读取限制文件及额外 64 KiB 表单开销，两分钟期限，不写临时文件。全部 multipart 完整读取后才保存；中断、未知字段或重复文件不登记成功材料。文件名用于展示及附件下载，不作路径。XLSX 检查 OOXML 工作簿／工作表关系及类型；PDF 检查签名和结束标记；PNG／JPEG 读取图片头。此为格式初检，不是完整文件解析、银行模板识别或 OCR。关系目标不联网加载，参见 [Microsoft 的 SpreadsheetML 结构说明](https://learn.microsoft.com/en-us/office/open-xml/spreadsheet/structure-of-a-spreadsheetml-document)。

原件列表／下载／删除均按会话账本过滤；下载校验大小及摘要并强制附件响应。既有证据和附件外键阻止仍被引用的材料删除；新引用与删除竞争也由数据库约束裁决。无引用材料删除时级联删除内容，失败时完整回滚。原件列表仅最近 100 份，引用数按证据与附件关系计数。

`service/config.go` 读取受限配置，支持 ANAS 与独立运行同一模型；私有配置可选 `mail_access` 连接项（见下节）；Module Hook 已将受管数据库、可信 IAM 及私有 Mail Resource 投影到仅运行时存在的 JSON 文件。页面与代码存在不能证明 IAM 双向退出、目录撤权或独立部署已通过。

测试入口为 `go test -race ./modules/bookkeeping/...`、`go vet ./modules/bookkeeping/...`。模型测试和使用合成 TLS Provider 的协议测试可以本地运行；`ledger/store_test.go` 与 `originals_test.go` 的真实 PostgreSQL 测试要求显式测试配置，未配置则跳过。`service/live_test.go` 另启动实际候选程序，使用真实 Dex 密码账号、证书校验及真实 PostgreSQL 验证登录、归属、越权拒绝、写入回滚和退出；该测试需要私有 live 配置，否则跳过。2026-11-01 的 Linux/amd64 M2 回归共 20 项通过、无失败或跳过，未覆盖浏览器 UI 或 ANAS Provider 组合。正式逐 ID 结论、源码摘要、证据位置和阻塞项见[计划](../dev-docs/plans/bookkeeping.md)。


## Mail 配置与身份绑定（2026-11-02 候选）

私有 JSON 可增加 `mail_access: {base_url, identity_domain, application_id, application_secret}`，对应 Core `ANAS_MAIL_ACCESS_RESOURCE__BOOKKEEPING__<RESOURCE>__*` 投影；密钥只在服务端读取，不进入页面或回跳。仅 `anas=true` 的可信 anchor 模式接受此配置，独立部署的普通 OIDC sub 不自动映射到 ANAS 目录。

登录后的 `/settings/mail` 从发现接口核对 Provider、身份域、API 版本和固定 HTTPS 配置 URL；同源 CSRF 表单发起单次链接，owner 只取当前会话。用户在 Mail 保存邮箱、过滤与历史，回到同一入口时验证原会话、5 分钟 state，并经应用认证回读订阅的 Provider／应用／域／人员。PG v3 追加绑定和待回跳表；状态只存哈希，退出删除待回跳，跨用户／过期／并发重放不会绑定到其他账本。已保存绑定用于后续事件归属，不能视作已处理邮件。

配置状态和跳转已实现；签名接收、完整 MIME 保存和分页恢复规则见下方内容交付候选。只有事件和待补取义务持久提交后才确认；邮件到业务账单的解析仍未实现。开发中的 Module manifest/Hook/Compose 包装复用现有私有配置读取入口。资源声明固定 `webhook_path=/api/mail/webhook`、`configuration_path=/settings/mail`，声明正文模式、原始 MIME／附件／分页需求；具体用户范围只在 Mail 配置。

## 运行拓扑

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_bookkeeping` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-bookkeeping:0.1.0-r1` | `proxy, database` | 2 |
<!-- generated:compose-topology:end -->

Hook 的 `validate` 只检查声明配置，不依赖上游尚未计算的目录角色或未创建的 Resource；`calculate` 仍要求真实目录角色。Hook 不在环境补丁中返回数据库或 Mail 秘密；`render_env` 与 `runtime_restore` 均要求完整私有 Resource 投影，绑定不变时生成同一配置。登录使用公开 OIDC 客户端、PKCE、固定 anchor 声明和回调，并登记后台登出。生成 JSON 与独立部署共用严格配置读取器。镜像使用仓库 Go 工具链与已有依赖。健康探针通过 loopback 加公开 Host 检查既有 HTTP 进程和数据库；重定向、服务停止或数据库失败均返回失败，不触发 IAM discovery 或邮件请求。

应用目录当前使用 ANAS 自动占位图标。这是开发中的候选：签名、完整原文保存与持久恢复已经接入，实际验收见配对计划；目录事件消费仍未实现。Resource 声明固定正文、分页、MIME 和附件接口，运行时必须核对 Provider 的实际能力。

## 配置契约

| 路径 | 类型 | 约束 | 默认值 | 默认来源 | 环境变量 | 输入必填 | 必须解析 | 敏感 | 可编辑性 | 影响 | 作用 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `bookkeeping.db_type` | enum (`postgres`) | — | `postgres` | `static` | `BOOKKEEPING_DB_TYPE` | 否 | 否 | 否 | 是 | `container_recreate` | 受管 PostgreSQL Provider。 |
| `bookkeeping.domain_prefix` | string | `length: 1..63`; `pattern: ^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$` | `bookkeeping` | `static` | `BOOKKEEPING_DOMAIN_PREFIX` | 否 | 否 | 否 | 是 | `container_recreate` | 公开 HTTPS 域名前缀。 |
| `bookkeeping.iam_protocol` | enum (`oidc`) | — | `oidc` | `static` | `BOOKKEEPING_IAM_PROTOCOL` | 否 | 否 | 否 | 是 | `container_recreate` | OIDC 认证 Capability。 |
| `bookkeeping.mail_interface` | enum (`webhook`) | — | `webhook` | `static` | `BOOKKEEPING_MAIL_INTERFACE` | 否 | 否 | 否 | 是 | `container_recreate` | 邮件订阅 Contract 使用的 Webhook 接口。 |
| `bookkeeping.max_original_bytes` | int | `1..1073740800` | `20971520` | `static` | `BOOKKEEPING_MAX_ORIGINAL_BYTES` | 否 | 否 | 否 | 是 | `container_recreate` | 新上传原件的最大字节数。 |

浏览器表单使用 `Referrer-Policy: same-origin`，保留同源和 CSRF 检查所需的 Origin，同时不发送跨源 Referer。`no-referrer` 会把普通表单 POST 导航的 Origin 序列化为 null，与该检查冲突，规则见 [Fetch Origin 算法](https://fetch.spec.whatwg.org/#append-a-request-origin-header)。原生配置浏览器用例提交真实表单，不注入合成 Origin。

`form-action` 只允许应用本身和私有 IAM／Mail 绑定的 HTTPS origin，以支持固定的配置、登录和退出回跳；不会增加任意目标、脚本或 connect 权限。带凭据、查询参数或 CSP 分隔字符的端点不能扩展此策略。原生 Chrome 用例验证实际跨应用表单重定向。


### 签名邮件与遗漏恢复候选（2026-11-03）

`POST /api/mail/webhook` 检查 Ed25519 签名、固定目标、时效及 Provider 当前授权和人员映射；不接受浏览器 Cookie、Origin 或 Basic 凭据。只有 `(provider_id,event_id)` 待处理记录提交后才返回 202，原文尚未保存时保持 pending。未知本地映射不创建账号或替其他用户入账。

后台每五秒恢复分页进度和待补取任务，分页游标与全部待补取记录在同一事务提交。当前授权有效后取完整 MIME，以 `(ledger_id,provider_id,message_id)` 保留一份邮件材料，重试及重叠订阅不重复建材料。每次取件最多两分钟，与工作租约一致；失败不会保存部分内容。明确撤权进入 blocked，临时故障退避重试；七天停止自动重试后保留记录，用户可从邮件配置页显式重新补取。已保存业务副本不依赖 Provider 快照保留。

现有 `max_original_bytes`／`BOOKKEEPING_MAX_ORIGINAL_BYTES` 仍约束本应用保存的原件（默认 20 MiB，可调），独立于 Mail 不新增固定取件大小上限的规则。超出本应用限制时显示 `original_size_limit` 并保留待补取；提高配置后可恢复，不能截断报成功。`/settings/mail` 显示扫描、待处理、保存及失败状态；已保存原文通过本人会话下的 `/api/mail/received/{provider}/{message}/raw` 下载，读取前流式核对保存的大小／摘要。材料保存不等于自动解析账单；该业务处理与目录事件消费仍有独立未完成工作。

记账容器只挂载公开的 TLS 信任 bundle 单个文件，不挂载整个证书目录，因此不会因为运行 UID 与文件 owner 相同而读到 CA／服务私钥。
