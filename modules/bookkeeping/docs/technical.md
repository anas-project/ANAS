# 记账工具技术说明

状态：内部实现候选，PostgreSQL 18.6 与 Dex v2.43.1 的隔离 HTTP 组合已验证；ANAS 安装和浏览器尚未验收，没有可安装 Module。

`ledger/model.go` 定义基础模型。五类来源使用稳定键，每类初始提供 `reference`、`party`、`date`、`amount` 四个可选字段，分别校验文本、日期及金额类型。未知分类或字段拒绝，不隐式扩展结构。每笔金额必须为非负十进制字符串（最多 64 位整数、32 位小数）并附 3—12 位大写币种代码；代码只校验格式，不声称币种代码已通过外部目录认证。方向由资金记录类型表达，不执行统计或分摊。资金发生日期未知时留空，不用材料收取时间补齐。

`ledger/schema.sql` 和 `store.go` 使用 PostgreSQL 精确 `numeric`、结构化字段 JSONB 和带账本 ID 的复合外键。交易／资金／证据／附件关系在同一事务替换，版本比较拒绝并发过期更新；错误回滚原版本。v2 的 `ledger/originals.sql` 新增原件内容表，保存精确 `bytea`、大小、SHA-256 和创建时间；`SaveOriginal` 原子保存元数据与内容。历史只有元数据的材料不会被虚构为已保存文件。材料 ID 不可被后续导入静默覆盖。读取详情在只读可重复读事务中完成，列表最多返回 100 条摘要；完整分页和筛选属于后续界面阶段。

启动迁移在事务锁下依次核对 v1／v2 SQL 摘要；未知版本、缺失历史或摘要变化拒绝启动，不自动覆盖。所有表使用 `bk_` 前缀，应用应使用专用数据库。数据库连接与业务错误经固定错误码返回，不输出 DSN 或驱动细节。

`ledger/session.go` 仅接收已通过 OIDC 验证的身份；公开 HTTP 不允许客户端直接构造该身份。账本唯一键为 issuer 与 subject，会话保存令牌摘要、sid、令牌签发时间及到期时间。登录 state 与浏览器 secret 的摘要用于一次性消费，流程期限为五分钟。登录建立与后台退出按 issuer 串行；退出记录阻止迟到回调恢复已撤销会话，jti 重放被拒绝。退出记录保留十分钟，覆盖五分钟登录流程窗口。系统五态、用户四态及确认记录尚未实现。

`service/oidc.go` 复用 go-oidc 的 RS256 验证；只接受 HTTPS 且与 issuer 同源的 discovery 端点，不跟随重定向。回调验证签名、issuer、audience／azp、nonce、时效和可选 access-token hash。ANAS 模式要求 UUID 形式的身份锚点，独立模式接受不透明 subject。回调、会话和内容 API 始终使用配置的 issuer。

`service/http.go` 仅从受保护 Cookie 推导账本，忽略请求中的所有者。写操作包括原件上传、删除、退出和协议回调；浏览器退出校验 Origin 与 CSRF，back-channel 拒绝携带浏览器 Cookie 或 Origin。来源定位仅作为数据返回，不代用户下载或执行。最小页面输出经 HTML 转义，API 返回 JSON，禁用缓存。后台明文 HTTP 监听应置于受控 HTTPS 代理之后。

`service/materials.go` 提供 `GET /materials`、`POST /materials/upload`、`GET /materials/{id}` 及确认删除表单。API 为 `GET/POST /api/materials`、`GET /api/materials/{id}/content`、`GET /api/materials/{id}/usage`、`POST /api/materials/{id}/delete`。上传为 multipart，且仅接受 `csrf` 和 `file`；删除为表单 `csrf` 和 `confirm`（原件 ID）。写入口要求配置的同源 Origin 和当前会话 CSRF。201 表示原子保存，204 表示删除；400 为格式／确认无效，404 不可访问，409 仍被引用，413 超限，503 为存储或完整性错误。

`max_original_bytes` 默认 20971520；0 或省略取默认值，正值上限为 1073740800。流式读取限制文件及额外 64 KiB 表单开销，两分钟期限，不写临时文件。全部 multipart 完整读取后才保存；中断、未知字段或重复文件不登记成功材料。文件名用于展示及附件下载，不作路径。XLSX 检查 OOXML 工作簿／工作表关系及类型；PDF 检查签名和结束标记；PNG／JPEG 读取图片头。此为格式初检，不是完整文件解析、银行模板识别或 OCR。关系目标不联网加载，参见 [Microsoft 的 SpreadsheetML 结构说明](https://learn.microsoft.com/en-us/office/open-xml/spreadsheet/structure-of-a-spreadsheetml-document)。

原件列表／下载／删除均按会话账本过滤；下载校验大小及摘要并强制附件响应。既有证据和附件外键阻止仍被引用的材料删除；新引用与删除竞争也由数据库约束裁决。无引用材料删除时级联删除内容，失败时完整回滚。原件列表仅最近 100 份，引用数按证据与附件关系计数。

`service/config.go` 读取受限配置，支持 ANAS 与独立运行同一模型；私有配置可选 `mail_access` 连接项（见下节）；尚未生成 ANAS Hook 或 manifest，也没有由安装流程注入的邮件连接配置。页面与代码存在不能证明 IAM 双向退出、目录撤权或独立部署已通过。

测试入口为 `go test -race ./modules/bookkeeping/...`、`go vet ./modules/bookkeeping/...`。模型测试和使用合成 TLS Provider 的协议测试可以本地运行；`ledger/store_test.go` 与 `originals_test.go` 的真实 PostgreSQL 测试要求显式测试配置，未配置则跳过。`service/live_test.go` 另启动实际候选程序，使用真实 Dex 密码账号、证书校验及真实 PostgreSQL 验证登录、归属、越权拒绝、写入回滚和退出；该测试需要私有 live 配置，否则跳过。2026-11-01 的 Linux/amd64 M2 回归共 20 项通过、无失败或跳过，未覆盖浏览器 UI 或 ANAS Provider 组合。正式逐 ID 结论、源码摘要、证据位置和阻塞项见[计划](../dev-docs/plans/bookkeeping.md)。


## Mail 配置与身份绑定（2026-11-02 候选）

私有 JSON 可增加 `mail_access: {base_url, identity_domain, application_id, application_secret}`，对应 Core `ANAS_MAIL_ACCESS_RESOURCE__BOOKKEEPING__<RESOURCE>__*` 投影；密钥只在服务端读取，不进入页面或回跳。仅 `anas=true` 的可信 anchor 模式接受此配置，独立部署的普通 OIDC sub 不自动映射到 ANAS 目录。

登录后的 `/settings/mail` 从发现接口核对 Provider、身份域、API 版本和固定 HTTPS 配置 URL；同源 CSRF 表单发起单次链接，owner 只取当前会话。用户在 Mail 保存邮箱、过滤与历史，回到同一入口时验证原会话、5 分钟 state，并经应用认证回读订阅的 Provider／应用／域／人员。PG v3 追加绑定和待回跳表；状态只存哈希，退出删除待回跳，跨用户／过期／并发重放不会绑定到其他账本。已保存绑定用于后续事件归属，不能视作已处理邮件。

当前可查看配置状态和跳转；`POST /api/mail/webhook` 明确返回 503，不确认尚未落库的邮件。签名、稳定邮件 ID 幂等、附件／MIME、分页和实际账单导入均待实现。M7 正式 Module manifest/Hook/Compose 包装尚未交付，当前由现有私有配置入口使用此候选。包装时的资源声明应固定 `webhook_path=/api/mail/webhook`、`configuration_path=/settings/mail`，声明正文模式、原始 MIME／附件／分页需求；具体用户范围只在 Mail 配置。
