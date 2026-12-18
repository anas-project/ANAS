# 邮件 Module 技术说明

邮件入口和 Roundcube 使用 `anas.client-ip.mode=edge`：客户端地址以 Traefik 访问日志为准，
后端不从任意 `X-Forwarded-For` 恢复人员身份或授权信息。Roundcube 的 IP 会话绑定和登录 IP 日志保持关闭。

<!-- generated:module-identity:start -->
> 状态：当前实现；对应 `0.1.0-r2` / `anas.module/v1`.
<!-- generated:module-identity:end -->

管理服务负责身份、地址和核验，DMS 负责邮件存储和协议，Roundcube 提供网页邮箱。需求见 `dev-docs/requirements/mail-integration.md`，验收结果见配套计划。 下文按实现阶段保留旧版本的限制与迁移条件。各阶段的待验收说明仅对应当时版本，当前判定见计划第 4 节。

## 边界与数据模型

`store/schema.sql` 定义人员/组锚点、邮箱和统一地址表。邮箱、协议登录、存储引用及 Roundcube 用户键分别随机生成，不从 anchor、用户名或邮件地址派生。主箱唯一约束及按 anchor 的事务锁保证重复协调返回原资源；全局地址主键覆盖大小写规范化后的占用、保留和既有归属。地址改名未实现；人员认证通过 Go 的 OIDC/实时目录路径。正式协调器消费 AD 的稳定 mailbox_id，不通过 `EnsurePrimary` 创建第二份目录权威。

新资源为 `pending`，人员目录状态为 `unknown`；没有“已保存即可以登录”的路径。普通移除保留地址占用；只有后述匹配持久证明的内部事务允许受限移交，没有通用地址删除接口。组准入锚点和只读公司通讯录已接线；不创建二期共享联系人。

初始化以事务级 advisory lock 串行执行，校验内嵌 SQL 的 SHA-256，确认版本后才提交。并发冷初始化不竞争 DDL，失败不会留下部分迁移；不认识的版本或源码漂移拒绝启动。每个已应用版本都核对校验和并要求连续编号，未知后续版本、历史版本漂移或中间记录缺失均拒绝；`sessions.sql` 为 v2，`login_flows.sql` 为 v3，`iam_logout.sql` 为 v4，`webmail_handoffs.sql` 为 v5，`mailbox_projection.sql` 为 v6，`protocol_credentials.sql` 为 v7，`submissions.sql` 为 v8，`revocation_tasks.sql` 为 v9；已有迁移文本和校验和保持不变。不能修改已发布迁移后自动覆盖数据库。

`store/session.go` 是 M2 HTTP 调用的内部持久层：消费已验证的人员 anchor、HTTPS issuer、IAM sid、认证时间和到期时间；调用方必须先验证 OIDC、实时目录准入并限制会话到期时间。256 位随机 Cookie 只返回一次，数据库保存 SHA-256 和独立会话 UUID。查询总是读取 PostgreSQL，检查到期、永久撤销和人员 enabled 状态；没有内存授权回退。同人多会话可分别撤销，重复撤销幂等。存储方法不自行验 OIDC、不直接接收浏览器输入、不持有人员密码。`AdmitSession` 仅由可信回调在实时目录核验后调用，事务中登记本地准入和会话，不创建邮箱；重新准入先终结非 enabled 状态下遗留的旧会话。下游踢线与事件撤权沿用持久任务；恢复旧会话失效候选见后述 v15，完整实际协议及恢复仍须 M4/M6 验收。

## AD 邮箱配置投影

`store/projection.go` 接收邮件只读目录端已经核验的单箱事实，直接使用 AD 的 mailbox_id；协议登录名、存储引用和 Roundcube 键另行随机分配，并在后续地址/状态变更中保持。v6 保存规范化快照、摘要、本地修订号、AD 配置版本、授权版本、应用确认和有限错误码，不保存人员密码。主箱已被另一内部 ID 占用、异主箱/地址、未知对象或不完整状态都拒绝自动接管。

暂存以人员事务锁和本地修订号比较串行更新，保留旧地址占用、关闭登录/发送就绪并增加授权版本。别名移除不会转让地址或移动历史邮件。附加箱分别分配协议、存储和 Webmail 键；人员禁用或单箱停用的接收配置与访问许可分别处理。配置投影不将人员设为 enabled；只有 IAM/目录准入路径可以登记人员登录。

`ConfirmMailbox` 要求同一待应用修订号、与新鲜 AD 读取相同的配置摘要，以及未被其他撤权动作推进的授权版本。pending 地址/邮箱不能确认；停用箱可确认接收配置但保持不能登录。调用方仍必须在真实 DMS 回读后调用确认，不能把该库方法当作下游就绪证明。固定 DMS 适配及正式协调循环已接线，实际 AD→PG→DMS 配置回读结果见根邮件计划 §4.22—4.24；这不代表公网收发已就绪。

## 身份校验与短期登录流程

`identity/oidc.go` 复用已有 go-oidc，使用 HTTPS discovery、同源认证/token/JWKS 端点及 RS256 签名验证；HTTP 请求拒绝重定向。授权码使用 S256 PKCE、随机 state/nonce，兑换校验 issuer、audience/azp、nonce、人员 anchor、认证时间及可选 access-token hash，不把 email 或用户名当身份。此库只确认 IAM 身份，不自动授予邮箱或创建会话；LLNG 真实浏览器组合验收尚未执行。

`store/login_flow.go` 创建 5 分钟流程，数据库保存 state 与浏览器 secret 的 SHA-256、nonce、PKCE verifier 和到期时间。HTTP 调用方将浏览器 secret 放在 Secure/HttpOnly/SameSite=Lax Cookie；回调须先按 state 和浏览器绑定原子删除，再兑换授权码。错误浏览器不消费流程，8 路并发只有一个成功，重启不丢绑定，过期记录在新建流程时回收。内部 HTTP 登录调用该流程，正式 Hook/Compose 通过私有 runtime 文件交付身份配置；已完成隔离三组件启动，真实双 Provider 登录仍须分别验收。该流程不替代 Roundcube 交接码。

`identity/directory.go` 只有服务绑定和 Search，没有人员密码绑定或 AD 写方法。LDAPS 使用 TLS 1.2 以上并校验证书；默认校验 URL 主机名，受信调用方可通过标准 TLS ServerName 指定已知证书名以连接同一服务的内网地址。按固定 `anasIdentityAnchor` 在受管人员边界查唯一对象，核验账号状态、有效期、密码状态和域人员 SID；未知密码有效状态不能仅凭 lockoutTime=0 放行，已提供的密码到期计算值也须有效；按稳定组 anchor 查询 AD 嵌套链及主组。目录超时、referral 或不完整读取拒绝准入，不将故障当作人员删除。

`proxyAddresses` 仅作为内部 SMTP 地址事实读取，不推断所有地址归主箱，也不公开为公司通讯录。两类非登录 AD 对象及离线安装器已接入正式引导，门户建号、系统主址、别名和附加箱共用占用；邮件端已接入只读绑定及后台投影，管理员移交仍待完成。身份读取器不写目录数据；`identity/addresses.go` 使用独立受限身份维护地址，不改写系统 `mail`。

`identity/mailbox.go` 新增按人员 anchor 和独立 mailbox_id 读取单箱配置的库方法。固定 OU 的单层、限量查询核对类、唯一 ID、owner、确定 DN、默认地址、配置版本、操作及状态；地址只取该箱记录，额外核查默认地址是否被其他箱占用。有效地址必须同时出现在当前人员 mail/SMTP proxy 中；主箱默认地址必须等于人员 mail。未关联 proxy 不会自动归箱；有效地址另按最多 64 个一批核对全域既有 mail/SMTP proxy，包括无锚点和非人员对象，发现其他归属即拒绝，查询不完整不视为无冲突。此处使用 critical `LDAP_SERVER_DOMAIN_SCOPE_OID`，把查询限定在已配置域的单一命名上下文，避免 DNS 等其他分区的 continuation reference；不支持控制或仍有引用时拒绝，不跟随外部地址。控制语义见 [Microsoft 文档](https://learn.microsoft.com/en-us/previous-versions/windows/desktop/ldap/ldap-server-domain-scope-oid)。pending、disabled、retained 保留为配置事实，停用箱的有效接收地址不会被改为停用。受管占用沿用 `directorymail.Address` 的现有 ASCII 地址格式；其他合法 SMTP 字符串只作为目录事实，不自动成为受管地址。

资源读取后再次检查人员/组准入，最后回读箱版本及字段；不一致返回固定配置错误，目录读取故障/referral 返回不可用，不缓存上次结果。协议 API 已用此方法核对当前 AD 与已确认投影；方法本身不签发读信/发信权限，也不把 AD active 当成 DMS/云端已就绪；它不是跨对象 LDAP 事务或完整撤权实现。

## 内部 HTTP 登录与退出

`service/login.go` 接线 `GET /login`、`GET /oidc/callback` 和 `GET /api/me`。回调先原子消费流程，再验证 IAM 和实时 AD 准入，持久会话最长为 2 小时且不超过已验证 ID token 的有效期；不保存 IAM token 或人员密码。两种 Cookie 均为 `__Host-`、Secure、HttpOnly、Path=/、SameSite=Lax，不设置 Domain。重复 query/Cookie、错误浏览器、回调重放及 issuer 混用被拒绝。Host 必须等于配置的固定 HTTPS 地址，不从转发头构造跳转。

`/api/me` 仅返回本人 anchor、用户名、显示名和主地址，每次先读 PG，再读实时目录，最后复查会话；不返回个人别名、其他箱、组 DN 或服务凭据。权威准入拒绝调用 `DenyPerson` 持久撤销本地旧会话，保持箱和地址不变；目录故障返回 503，不记录删除。

`POST /api/session/revoke` 要求固定 Origin 并只声明本地退出，数据库失败不得返回成功。`POST /oidc/backchannel-logout` 校验 RS256、issuer/audience/azp、jti、目标、事件、时间及禁止 nonce；通知在 PG 中登记后再确认，重放幂等，sid/subject 同时提供时须同时匹配，不依赖 LDAP。v4 退出记录与会话创建共享 issuer 事务锁，阻止“通知先到、回调后到”及并发复活。subject-only 通知拒绝该时间及以前的认证，新的 IAM 认证仍可使用。退出记录尚无自动清理，维护策略须在正式上线前完成。此处不代表应用发起 IAM 退出或 DMS/Roundcube 踢线已实现。

仅供隔离开发的 `MAIL_IDENTITY_CONFIG` 指向非公开普通 JSON 文件（0400/0600、无组/其他权限，最大 64 KiB）。包含固定 `URL`、`OIDC`（Issuer/ClientID/Callback）、`Directory`（只读 LDAPS 绑定、人员边界、邮件域、允许组的 DN/anchor）及 `CAFile`；回调必须为 URL + `/oidc/callback`。秘密不回显，未知字段、尾随 JSON、缺失/不可信 CA 或无效绑定拒绝启动，不回退匿名访问。运行容器 UID 须能读取该只读文件。当前 Hook/Compose 不生成、挂载或公开该开发绑定，不能把它当作已完成的正式 Secret/最小权限契约。

## 单次邮箱交接的内部持久层

v5 在邮箱本地投影增加 `authorization_epoch`，追加 `webmail_handoff`，不安装 AD 字段或改变人员登录。`IssueHandoff` 从已认证人员 Cookie 查实际会话，验证 enabled 人员、同人归属、active 邮箱及默认地址，签发最长 30 秒且不超过人员会话到期的随机码。数据库只存交接码和 Roundcube 浏览器状态的 SHA-256；持有内部码不等于 IMAP/SMTP 凭据。

`RedeemHandoff` 核验码、人员会话 ID、指定 mailbox_id 和目标浏览器状态，一次 DELETE 消费，再检查当前会话、人员、地址、邮箱及授权版本。错误绑定不消费正确流程；正确绑定但已失效的码消费后拒绝，不能等待重新准入而恢复。并发兑换仅一个成功，独立 Store 可续接，无内存授权回退。返回的是内部标识，后续凭据签发仍须事务中重查，不得把返回结构当可复用的协议授权。

`WithholdMailbox` 只关闭本地登录/发送就绪并递增授权版本，重复调用幂等；保留地址和邮件，不写 AD，也不关闭另一箱。未来确认目录和下游后重新启用时保留这个版本，旧交接码不能复活。正式协调器仅在新鲜 AD 与 DMS 实际回读均通过后确认投影。

交接方法只供可信服务端调用；内部 HTTP 接线如下，Roundcube 插件及正式服务 Secret 交付已接线；短期协议凭据见下节。码通过 POST 正文交付，不进入 URL、日志或浏览器持久存储。此处的数据库/HTTP 验证不代替真实 Roundcube/DMS 无感进入验收。测试为 `TestPostgreSQLHandoffBindings`、`TestPostgreSQLConcurrentHandoffRedemption`、`TestPostgreSQLHandoffRevocation`、`TestPostgreSQLMailboxHandoffIsolation`；复用显式授权的 0600 PG 测试配置，缺失时跳过，不冒充实机通过。

## 内部 HTTP 邮箱交接

`MAIL_IDENTITY_CONFIG` 可选 `Webmail` 对象含固定 HTTPS `URL`（无路径/query、与 Go 不同 host）及 `ServiceToken`（随机 32 字节的小写 hex，存于同一私有文件）。未配置时两条交接路径返回 404；Hook/Compose 仍不交付这一开发绑定。没有新增库、常驻服务或 AD 写权限。

`POST /api/webmail/handoff` 只接受 Go 固定 Origin、唯一人员 Cookie 及 form 正文的 mailbox_id/browser_state/issued_at/signature，不接受 Authorization、query、重复或额外字段。Roundcube 插件在其服务端浏览器会话中生成并保存 32 字节随机状态（43 字符无 padding base64url），以解码后的 ServiceToken 作 HMAC-SHA256 key，签名 UTF-8 `anas-mail-webmail-handoff-v1\n<mailbox_id>\n<browser_state>\n<issued_at>`，没有结尾换行；issued_at 为十进制 Unix 秒，最多 60 秒前、允许最多 5 秒未来偏差，signature 为小写 hex。签名只证明挑战来源，不授予人员身份。Go 检查当前会话/issuer、实时 AD 后由 store 重新检查箱归属与就绪；返回码、真实 session_id/mailbox_id、expires_at 及固定 Roundcube POST 目的地 `/?_task=login&_action=plugin.anas_login`，不使用浏览器提供的回跳地址。

`POST /internal/webmail/redeem` 在解析正文/访问数据库前要求唯一 `Authorization: Bearer <ServiceToken>`，拒绝浏览器 Cookie/Origin；只接受 form 正文的 code/session_id/mailbox_id/browser_state。正确绑定的码消费后重新读目录，最后 `CheckMailboxGrant` 检查当前人员会话、issuer、归属、箱/默认地址及授权版本，阻止 LDAP 读取期间发生的登出或停用。目录故障返回 503，已消费码不复活，需要重新交接；目录准入拒绝持久撤销人员会话。未启用 Protocol 时仅返回内部标识。启用后要求内部 TLS，核对当前 AD 与已确认投影，再在事务中重新检查授权并签发单箱短期凭据；不返回 AD 密码或服务 Secret。

所有错误为固定机器码；正文最大 2 KiB，响应 no-store/no-referrer，固定 Host 检查继续适用。Go 浏览器半端和 Roundcube 插件已加入正式 Compose，实际浏览器验收仍须通过，不能仅以接口存在宣称 R-008/R-009 已完成。

`POST /api/webmail/start` 接受当前 Go Origin、人员 Cookie 和单个 mailbox_id，实时核对归属/目录/投影后返回固定 Roundcube begin 目的地及签名。开始签名的原文为 `anas-mail-webmail-start-v1\n<mailbox_id>\n<start_nonce>\n<issued_at>`，字段格式和时间窗口与挑战相同，nonce 为 32 字节随机值。Roundcube 验证后销毁旧浏览器会话并更换 ID，保存自己生成的 browser_state，自动 POST Go `/webmail/continue`；Go 验证固定 Roundcube Origin、签名及当前人员 Cookie，签发一次码后自动 POST 回插件。所有授权码只在正文出现，不进入 URL 或浏览器存储。Go 与 Webmail 正式地址须位于同一站点，使 Lax Cookie 可用于该 HTTPS POST 往返。

`roundcube/plugins/anas_mail` 是固定 1.7.5 的薄适配。SQL 用户名使用随机 roundcube_key，IMAP `storage_connect` 钩子使用独立 protocol_login，保证偏好/私人通讯录和实际邮件存储各按邮箱隔离。插件逐次请求 Go session 接口检查当前目录/会话，剩余少于 30 秒时轮换；只将加密的 SMTP/刷新值及加密 IMAP 密码写入服务端会话。固定 256 个文件锁桶串行化同一会话，取得锁后从 SQL 重读完整快照，缺失的已认证会话不得复活；提交会话后释放锁。新挑战清除旧会话，旧窗口不能借陈旧草稿切换到新箱。发件身份仅同步当前箱有效地址，邮箱地址不能在 Roundcube 自行增删/修改。依赖故障不回退为人员密码。原生组合验证正在补齐，实际 IAM/AD 与正式发布仍为独立验收。

`roundcube/config.php` 读取固定私有 0600 JSON，复用现有 CA，强制 PostgreSQL、TLS、服务秘密分离和 Host Cookie。镜像显式将不含秘密的 PHP 配置安装为 0644，保证 Apache 的 www-data 可读，不继承打包上下文的 0600 权限；含凭据的运行时 JSON 仍为 www-data 所有的 0600。Roundcube 不持有 AD 或上游代发服务凭据，默认皮肤为 Elastic。原生 Docker entrypoint 加载该配置；只使用固定基础镜像与内置插件，无额外 Composer 下载。

## 单箱协议凭据与逐封发件授权

v7 仅保存 IMAP、SMTP、刷新凭据的 SHA-256，分别使用不同的 256 位随机值。IMAP/SMTP 有效期最多 90 秒，刷新最多 15 分钟，均不超过人员会话期限。签发、查询和刷新要求人员 enabled、有效会话、单箱 active、当前授权版本，以及已确认的同版本配置投影。刷新只允许一个并发请求成功，事务提交即使旧代 IMAP/SMTP 凭据失效；重放旧刷新值不撤销已成功的新代。人员或邮箱重新启用不会恢复旧代许可。凭据只交给已认证的 Roundcube 服务端，浏览器不接触它们。

开发绑定可显式增加 Protocol（InternalURL、CertFile、KeyFile、DovecotToken、SenderToken、SendPerMinute）。内部 URL 必须是同一固定主机的 HTTPS 8443，三个服务秘密各不相同，限速必须显式给出。服务使用现有证书/信任设施，不创建第二套 CA。公开 8080 监听始终拒绝 `/internal`；内部监听要求 TLS 和固定 Host，拒绝 Cookie/Origin，认证后才读取正文。正式 Hook/Compose 生成并交付这些私有绑定；协议许可仍要求实时人员、单箱和已确认投影。

Dovecot 使用独立 Basic 服务身份调用 `POST /internal/protocol/introspect`，通过唯一 X-Dovecot-Auth-Protocol 区分 imap/smtp。Go 先检查凭据，再读取 AD 单箱事实、核对已确认投影摘要和授权版本，最后重查本地会话与凭据。SMTP 返回该代专用提交身份；不能把 IMAP、刷新或其他箱凭据作为 SMTP 凭据。权威 AD 准入拒绝持久撤销人员会话，AD 故障返回 503，不误登记删除。Roundcube 的 `/internal/webmail/refresh` 同样先核对新鲜目录和投影，再原子轮换。

`POST /internal/protocol/sender` 供 DMS 每次提交调用，要求独立 sender 服务身份、一个信封发件地址、恰好一个可见 From、DMS 队列 ID，以及 Rspamd 为本次扫描产生的随机请求标识。两个地址都须属于该凭据当前箱的有效地址。目录核验后在同一事务重新检查授权、记录授权并执行每箱滚动 60 秒限速；同一请求标识只允许完全相同的凭据、队列、箱、会话及发件地址重试，其他情况拒绝。新扫描即使使用相同队列 ID 也重新计数。限速返回 429，依赖故障返回 503，DMS 适配必须临时拒绝而不能放行。SMTP 重新提交会产生新扫描，可能再次计数；授权成功不证明 SMTP 最终接受。

v25 保留 v24 历史授权记录以继续限速，但不为历史记录伪造请求标识。队列 ID 可被复用，参见 [Postfix postqueue](https://www.postfix.org/postqueue.1.html)；随机标识只用于本次扫描的授权请求去重，不绑定收件人或内容，也不能作为逐封状态或投递证明。新旧 DMS 适配器与 Go 协议必须配套更新；旧适配器缺少标识时拒绝提交。真实固定镜像兼容性、完整 SMTP 及迁移仍须实际验收。

## 自动目录配置协调

可选 DMS 绑定启用后台协调器，定期读取受限邮箱 OU、核对已知人员准入并同步 AD→PG→DMS。读取收件配置的 `MailboxConfiguration` 仍验证人员 anchor、正常人员对象、所有权/版本/占用/默认地址，但不以停用、过期或退组删除收件路由；认证始终使用严格 `Mailbox`。准入组先按不可变 anchor 在本域唯一定位，再于当前 DN 验证嵌套或主组成员，改组名不改变身份，重复 anchor 或异域结果拒绝。

每次应用先保存 PG 意图，DMS 实际回读与新鲜 AD 摘要一致才确认。已经确认的配置漂移会撤回本地许可并提升授权版本；回读失败可返回已知旧修订，但必须 Applied=false，使更新的 AD 配置能以精确 CAS 恢复。损坏到无法识别版本时不能强制覆盖。目录读取失败不造资源、不永久登记删除；明确不存在/无效的旧资源只关闭使用，不删除历史邮件或地址保留。全局就绪仍不开放。

`primaryGroupID` 单独变更也触发准入和公司组关系刷新。Samba Hook 在保留自定义过滤的同时补齐该字段，生产者只发布属性名；消费者在刷新与快照保存成功后才提交游标。此补正已有生产者/消费者回归，真实事件到多端收敛仍需单独实测。

可选 DirectoryEvents 绑定启用固定只读 `/run/anas/directory-events/events.jsonl` 消费，v12 保存本 Module 的独立序列游标。每秒观察文件变化，合并突发事件后进行同一权威全量协调，正常兜底间隔 15 秒；失败保留游标、至少间隔 5 秒重试，撤权工作循环独立运行。轮换文件 `.1` 与当前文件一起读取；重复、缺口、生产者序列重置和消费者重启均处理。不完整尾行不提交；损坏/未知结构不推进，并继续定期权威核对。只在刷新成功或明确无关后比较保存游标，陈旧消费者不能覆盖进度。已接入邮箱/准入及公司目录刷新，正式 Compose 只读挂载事件日志。

Roundcube CLI 初始化/升级数据库时不注册浏览器钩子；HTTP 请求仍全部校验。不能因启动了 Apache 就声称数据库可用，原生夹具另核对 session/users/identities/contacts 表已建立。

## 公司通讯录

可选 CompanyDirectory 与固定业务 GroupsDN 启用 company 只读来源。读取人员 OU 与业务组 OU，每页 250 个、每类最多 5000 个对象，按 anchor 验证唯一性；公开人员仅包含启用且未过期的正常人员、主地址及指定联系方式。服务/系统身份不公开。直接 member 和主组 SID 构成直接关系，递归组关系在有界图中展开并处理循环；不把组自动生成为可投递地址。源返回 LDAP 错误、引用、缺失分页确认或分段 member 范围时拒绝发布部分结果；当前尚不支持超过该成员范围的组，不能据此宣称任意目录规模通过。

v13 在 PG 中原子保存一个完整、仅含公开字段的快照与指纹。AD 读取或写入失败保留旧快照；事件游标须等邮箱与公司目录两侧刷新成功后才能提交。原始 DN、SID、proxyAddresses、附加箱地址及服务秘密不进入快照。来源 API 使用固定 TLS 服务身份及当前单箱刷新许可，重新核验 AD/会话；只支持 sources/search/groups/contact，source 必须是 company，没有共享来源或写操作。搜索分页、组筛选与 ID 查询只查公开快照，不把浏览器自报的 owner/组名用于授权；超过 60 秒未成功刷新的数据拒绝查询，不无限使用旧目录。

Roundcube 的 anas_company 后端只读查询该 API，并保留原有 SQL 私人联系人；发件人补全同时查询本人当前箱私人联系人及公司来源。界面只列人员主地址，组仅作筛选。可选 language 绑定映射八种 ANAS 语言到 Roundcube locale；company_directory 开关只由部署绑定交付。

## DMS 固定操作适配

Roundcube 在 Compose 中等待 DMS 的原生 `service_healthy`，让 DMS 启动准备阶段拒绝出站路由切换时，正常启动操作也能返回依赖失败。Go 协调器保持并行启动：DMS 首次初始化需要它写入第一个真实邮箱配置，不能让 Go 反过来等待 DMS 健康。这里的健康检查确认原生必需进程运行，不等同于公网收发或最终投递验证；有待投递邮件时，原路由和队列原件仍由 DMS 的准备门禁保护。

`dms/` 是 DMS 容器内的受限控制进程，基于固定 DMS 16.0.1 镜像，不新增独立服务或 Docker socket。TLS 9443 仅接受固定 Host、独立 Bearer 服务秘密及无 Cookie/Origin 的内部请求；接口只有应用单箱投影、回读配置和按真实人员会话 ID 踢线，不接受命令或路径。该镜像已加入正式 Compose，公网收发和完整恢复仍须单独验收。

应用前核对目录快照摘要、修订前提和不可更改的 owner/协议/存储/Roundcube 键；先 fsync 保存完整意图，再原子替换 DMS 账号、别名和容量输入。崩溃或加载失败保留 unapplied，原请求可恢复。默认地址和有效别名指向随机内部账号，目录停用箱仍有收件路由，retained 地址不再生成路由。账号保存不可恢复的随机密码摘要，Dovecot 只开放 OAuth 机制，没有向人员签发另一份密码。容量写入账号 userdb 字段并显式设置零宽限，清空 DMS quota 文件以避免其自动追加 10% 宽限；实际回读同时核对容量与零宽限。

首次启动必须先提交一个真实邮箱，DMS 才能完成初始化。适配器在原生校验点有效且 changedetector 为 RUNNING 前，只允许保存首个邮箱意图及重试同一修订；不添加其他邮箱或替换修订，也不返回已应用。这样避免 DMS 加载早期账号配置却记录后续配置的校验值，永久漏载其余账号。同修订重试仍能修复中断的文件写入；prepare 还会在 supervisord 启动前从已保存意图恢复完整配置，避免既有多箱配置写入中断后再次发生初始化漏载。监测器运行后继续同步并执行原有实际回读。普通容器重启保留原生校验点，遵循 DMS 跳过初始化的行为，不删除该文件。

changedetector 状态命令单独允许最多 10 秒，并服从调用方更短的截止时间；其他 DMS 固定命令仍保持原有 3 秒上限。私有 DMS 接口在该状态命令超时时返回 `native-initialization-timeout` 检查原因；仍报告未确认，不推断监测器已停止或启动。其他启动检查失败继续使用 `native-initialization`，不返回命令输出。

适配通过固定 `doveconf`、`doveadm user`、`postmap` 命令和不执行 DATA 的本地 SMTP 收件人检查核对实际配置，未确认时返回 503，并给出固定检查环节；磁盘中的成功标记本身不算当前就绪。输入仍按完整状态检查，实际协议探测只针对所选箱。SMTP 探测允许 Postscreen 的首次延迟欢迎语，期限 12 秒，固定客户端上限 20 秒；各调用方仍可施加更短的撤权任务期限。命令不经过 shell，路径和过滤字段固定。人员会话踢线使用 `user_anas_sid`；单箱踢线使用 `user_anas_context`（会话 UUID + 点号 + 邮箱 UUID），均只执行固定 `doveadm kick -f`，不以邮箱名或全员踢线代替。当前单进程串行控制，原生 DMS 配置检测器消费生成输入；持久撤权工作循环已接线，正式目录协调器已接线。

启动前固定 prepare 动作生成 Dovecot OAuth/零认证缓存、双向会话字段和 Rspamd 提交适配，复用现有 CA 信任。Rspamd 每封已认证提交请求 Go；失败或限速临时拒绝，403 拒绝发件，204 继续正常垃圾邮件检查，未添加测试用的 accept 覆盖。API 行为依据 [DMS 16.0.1 账号处理](https://github.com/docker-mailserver/docker-mailserver/blob/v16.0.1/target/scripts/helpers/accounts.sh)、[配置检测](https://github.com/docker-mailserver/docker-mailserver/blob/v16.0.1/target/scripts/helpers/change-detection.sh)和 [Rspamd HTTP API](https://docs.rspamd.com/lua/rspamd_http/)，兼容性必须由固定镜像实测确认。

## 持久撤权任务

v9 用同一数据库事务内的触发器，将会话撤销和邮箱授权版本变化登记为撤权任务；过期会话也由独立清理步骤撤销。会话任务停止该会话全部箱，单箱任务只停止该会话对应的箱。任务保存目标、修订、尝试次数、下次时间和 20 秒租约；多个工作者以 SKIP LOCKED 竞争领取，完成必须匹配当前修订和租约。后来的目录变更会重新排队，旧工作结果不能清掉新任务。失败以有限退避重试，最大间隔 60 秒，既不伪报完成，也不依赖内存队列。

`service/revocation.go` 的工作循环只依赖 PG 和固定 DMS 客户端，不调用 LDAP。开发绑定可增加 DMS（固定 HTTPS 9443 URL 和独立 ServiceToken），沿用 CAFile 的 TLS 信任并拒绝跳转；服务秘密不能与 Dovecot、sender 或 Roundcube 共用。数据库失败不能发送未登记任务；DMS 成功但完成记录失败仍保留重试，固定踢线幂等。该循环与新鲜 AD 读取/目录配置循环分别执行，目录故障不阻塞已有任务。新登录、协议认证和 SMTP 提交仍遵循已有失败关闭规则。

触发器、租约并发/崩溃、精确单箱和后续修订由显式独立的 `MAIL_REVOCATION_TEST_CONFIG` 数据库验证；没有此配置时跳过，不标实机通过。

## 运行、身份与 Secret

可选身份/协议绑定下增加 Go 管理首页与 `/api/mailboxes`。服务端检查当前人员会话、实时目录准入，并仅读取本人资源；页面显示主箱/附加箱、当前有效地址和已确认/处理中/停用状态。未确认投影不能打开，停用显示继续收件；返回数据不含随机协议、存储或 Roundcube 内部键。页面提供邮件内地址管理和 Webmail 交接，认证与运行投影继续用只读 AD 身份，地址写入另用受限身份。界面包含八种语言及系统暗色外观，默认语言由可选 Language 绑定指定；PortalURL 是固定 HTTPS Origin。正式 binding 已接线，Tutorial、主题与完整原生浏览器验收尚待完成。

统一退出候选使用 `/api/session/logout`，先提交本地撤销并清除人员 Cookie，再创建独立 purpose=logout 的有界持久状态（v11），跳转经过同源 discovery 验证的 end_session_endpoint。回跳必须绑定独立 HttpOnly Cookie、一次状态及固定注册地址；不能把登录状态用于退出或反过来。IAM 不可用不撤回本地退出，也不报告统一退出成功。Roundcube 核对 Core CSRF 后先销毁其会话，再通过服务端刷新值终止对应 Go 人员会话；该终止接口不查 LDAP，允许过期/已轮换代值，仅对原会话幂等撤销。返回的短期签名与当前 Go Cookie 对应的同 issuer/session 匹配后，浏览器才能继续 IAM 退出；不能退出同人其他独立登录。后台 IAM 签名通知继续沿用原有持久撤销路径。此接线尚需实际两家 IAM 和固定 Roundcube 的退出验收，不能据单元测试判 R-024 通过。

Mail 的普通 OIDC 客户端注册要求 `OIDC_LOGOUT_SESSION_REQUIRED=true`，使 LLNG 的后台退出通知包含当前 IAM 会话的 `sid`。同一人员的另一独立登录不得因此被撤销；该注册不订阅 CAEP 人员级策略事件。接收器仍接受合法的 subject-only 安全撤权，并按其认证时间界限撤销受影响会话，不能为修复普通退出的范围而删除这条路径。实际 Provider 配置回读与独立登录保留结果见根计划中的验收证据。

当前 Hook 声明 calculate/validate/render_env/runtime_restore，要求已准备的 Samba 邮件资源/应用组、通用 OIDC 和 Go/Webmail 两份 PostgreSQL Resource。calculate 登记 public PKCE 客户端，在既有 Secret Store 保存五个稳定且不同的服务/加密键；render_env/runtime_restore 生成三个私有 runtime JSON，不回显到普通 Env。Go 的认证与运行投影获得 AD reader，地址管理另获独立受限 address_writer，DMS 获得固定协议校验凭据，Roundcube 获得交接凭据和自己的数据库连接，不交付 creator、域管理员或人员密码；address_writer 仅在 Go 私有 identity binding 中交付。Root 负责冻结、私有文件和 Resource 生命周期；Hook 不执行 Docker、SQL 或远程命令。Go 读取配置/TLS 后降到 UID/GID 65532，根文件系统只读，没有宿主发布端口。

Core 不向只读 `validate` 交付秘密值。`validateConfiguration` 使用 `smtpconfig.ParseRouting` 校验公开发送路由，使用 `ingress.ParseSourceDescriptions` 校验公开来源描述，并保留标识引用、域策略和来源总容量检查；`native_inbound` 声明直接收件时若同时存在云来源也会拒绝，避免配置事务保存无法部署的组合；它不读取 `MAIL_OUTBOUND_PASSWORDS` 或 `MAIL_INGRESS_CREDENTIALS`，不补造凭据，也不证明 Secret 已存在。`calculate`、`render_env` 和 `runtime_restore` 则统一经 `deploymentSettings` 调用完整的 `smtpconfig.Parse` 与 `ingress.ParseSources`，仍严格校验所需凭据、一一对应、角色隔离和跨来源去重；`render_env`/`runtime_restore` 随后才经 `runtimeFiles` 生成私有绑定。公开校验或配置保存均不代表已部署、来源已可取信或公网收发已就绪。

`/healthz` 仅检查基础服务和数据库；`/readyz` 按当前部署的完整证据返回 200，否则返回 503。未配置内部身份绑定时，其他路径均为 404。容器基础健康不等于完整邮件就绪。数据库初始化失败不会打开 HTTP 监听，错误日志不输出连接串或密码。没有本地管理员、静态凭据回退或开放的邮箱操作 API。

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_mail` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-mail:0.1.0-r2` | `proxy, database, mail` | 6 |
| `anas_mail_access_provision` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-mail:0.1.0-r2` | `database` | 1 |
| `anas_mail_dms` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-mail-dms:0.1.0-r2` | `mail` | 6 |
| `anas_mail_webmail` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-mail-webmail:0.1.0-r2` | `proxy, mail, webmail_database` | 3 |
<!-- generated:compose-topology:end -->

## 配置契约

| 路径 | 类型 | 约束 | 默认值 | 默认来源 | 环境变量 | 输入必填 | 必须解析 | 敏感 | 可编辑性 | 影响 | 作用 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `mail.access_limits` | string | — | `{}` | `static` | `MAIL_ACCESS_LIMITS` | 否 | 否 | 否 | 是 | `container_recreate` | 分页、正文推送、临时快照、重试和撤销清理的 JSON 局部覆盖；空对象使用已确认默认值。 |
| `mail.db_type` | enum (`postgres`) | — | `postgres` | `static` | `MAIL_DB_TYPE` | 否 | 否 | 否 | 是 | `container_recreate` | 使用受管 PostgreSQL Resource；接口固定。 |
| `mail.domain_prefix` | string | — | `mail` | `static` | `MAIL_DOMAIN_PREFIX` | 否 | 否 | 否 | 是 | `container_recreate` | Go 邮件管理页的 HTTPS 子域前缀 |
| `mail.iam_protocol` | enum (`oidc`) | — | `oidc` | `static` | `MAIL_IAM_PROTOCOL` | 否 | 否 | 否 | 是 | `container_recreate` | 使用通用 OIDC 绑定，支持的两个 Provider 仍须分别实测 |
| `mail.ingress_capacity_bytes` | int | `0..9007199254740991` | `0` | `static` | `MAIL_INGRESS_CAPACITY_BYTES` | 否 | 否 | 否 | 是 | `container_recreate` | 全部 active/draining 来源的显式云暂存总预算；0 只允许未绑定来源，不自动购额或删除邮件。 |
| `mail.ingress_credentials` | string | — | `""` | `static` | `MAIL_INGRESS_CREDENTIALS` | 否 | 否 | 是 | 是 | `container_recreate` | 按来源 UUID 索引的 Reader/Control/通知/路由与代理秘密，仅进入 Go 私有绑定。 |
| `mail.ingress_sources` | string | — | `""` | `static` | `MAIL_INGRESS_SOURCES` | 否 | 否 | 否 | 是 | `container_recreate` | 公开来源 JSON：UUID/代次、域、容量、留存及可选 Cloudflare 规则绑定；不含密钥。 |
| `mail.language` | string | — | — | `inherited` | `MAIL_LANGUAGE` | 否 | 是 | 否 | 是 | `container_recreate` | 邮件界面八语言默认值，继承全局设置后映射至 Go 与 Roundcube |
| `mail.native_inbound` | string | — | `""` | `static` | `MAIL_NATIVE_INBOUND` | 否 | 否 | 否 | 是 | `container_recreate` | 原生 SMTP 接收配置 JSON：显式代次、完整 smtpd 服务集合及有界持久队列预留；留空表示覆盖范围未知，仅保存配置不构成地址移交授权。 |
| `mail.outbound_passwords` | string | — | `""` | `static` | `MAIL_OUTBOUND_PASSWORDS` | 否 | 否 | 是 | 是 | `container_recreate` | 按服务 ID 关联的 SMTP 密码 JSON，仅交付 DMS 私有运行绑定。 |
| `mail.outbound_routing` | string | — | `""` | `static` | `MAIL_OUTBOUND_ROUTING` | 否 | 否 | 否 | 是 | `container_recreate` | 默认 SMTP 服务及按发件域覆盖的 JSON；密码单独输入。 |
| `mail.service_api_credentials_dir` | string | — | `""` | `static` | `MAIL_SERVICE_API_CREDENTIALS_DIR` | 否 | 否 | 否 | 是 | `container_recreate` | anasd 交付令牌的专用只读挂载目录。 |
| `mail.service_api_socket_dir` | string | — | `""` | `static` | `MAIL_SERVICE_API_SOCKET_DIR` | 否 | 否 | 否 | 是 | `container_recreate` | 可选的 anasd 邮件安装套接字专用目录，只读挂载。 |
| `mail.service_api_url` | string | — | `""` | `static` | `MAIL_SERVICE_API_URL` | 否 | 否 | 否 | 是 | `container_recreate` | 邮件安装器访问 anasd 的可选直连 HTTPS 地址。 |
| `mail.service_api_workspace` | string | — | `""` | `static` | `MAIL_SERVICE_API_WORKSPACE` | 否 | 否 | 否 | 是 | `container_recreate` | 邮件安装受限授权对应的工作区 ID。 |
| `mail.webmail_domain_prefix` | string | — | `webmail` | `static` | `MAIL_WEBMAIL_DOMAIN_PREFIX` | 否 | 否 | 否 | 是 | `container_recreate` | Roundcube Webmail 的独立 HTTPS 子域前缀，与管理页共用站点但隔离浏览器会话 |

## 验证与保存

云导入专用 SMTP 服务固定使用展开后的原生过滤器列表，并设置 `milter_default_action=tempfail`、清空 `receive_override_options`。提交及观察前回读专用服务的过滤器、故障策略和 cleanup 绑定；列表为空、过滤器自行覆盖故障策略、禁用过滤、配置漂移或读取失败均拒绝确认。过滤器连接失败产生临时 SMTP 拒绝，不能绕过扫描继续投递。此保护不等于完整内容绑定，也不解决现有 Sieve 丢弃回执缺口。

真实 PostgreSQL 重启用例分两个进程执行：第一阶段保留合成账号与许可，第二阶段验证旧许可失效后按该账号的 `owner_anchor` 清理自身记录；清理在测试数据库连接关闭前执行。宿主串行入口随后运行 HTTP/ingress 用例，不应依赖阶段间删除整个 schema。

`MAIL_DMS_MILTER_PROBE=1` 只供固定 DMS 的独立隔离夹具使用。标准库实验代理原有 Rspamd 的 Milter 帧并观察最终 LMTP 字节，覆盖合成普通邮件、折叠头、附件、Sieve 丢弃和 GTUBE 拒绝。它不生成可信回执或云确认；原型完成只表示观察执行完成，完整内容绑定的阻塞及未执行安全项必须另记在计划。此模式不能与公网、其他来源或 Roundcube 组合模式混用，且结束时恢复测试容器配置。

实机运行器按固定仓库摘要核验镜像，兼容经典 Docker 与 containerd 镜像存储的 ID 差异；异常必须记录类型并以非空状态判定失败。 对丢失 RepoDigests 的离线 PostgreSQL 包，只额外接受已经核验的固定 OCI 索引下的 amd64 配置摘要；不放宽为任意镜像 ID。`MAIL_DMS_NATIVE_OUTBOUND_ONLY=1` 须同时启用原生外发，只执行冷启动回读和外发协议组，并要求具体通过标记；结果明确记录未执行 intake 或 Roundcube，不替代完整收件验收。真实 Cloudflare 规则/SMTP 测试仅允许已授权的旧测试域与 `hlong.wang`，使用随机精确地址，核对其他规则不变并清理自身资源。SMTP 来源夹具的 `MAIL_CLOUDFLARE_SSH_TARGET=whl@ln.hlong.wang` 使用 2200 端口，在该主机运行正式取信客户端；发信沿用 finance 上原有测试凭据，只交接无秘密的合成信封。ln 访问 Worker 可经仅绑定回环、限定本轮 Worker 和 API 的 SSH CONNECT 测试代理，TLS 仍由客户端校验。此网络路径及测试结果不自动成为产品配置或完整交付验收。

叠加 `MAIL_DMS_BOUND_COPY_PROBE=1` 可执行已确认的投递副本隔离原型：协商保留头值前导空白，严格比较私有原文、见证 Rspamd 允许的修改、保存过滤副本，并在转交 Dovecot 前替换唯一额外的本机 `Received`。原有头顺序、折叠和正文必须完全匹配；不支持的操作拒绝。它仍是独立实验，不签发产品回执；并发、进程恢复、容量与全部攻击矩阵须分别验收，不能由正常路径推定通过。

原型的 `CopyStore` 使用同一私有目录下的文件锁串行处理投递，默认最多 8 项、每项预留两份邮件及原子写暂存空间；消息上限为 1 MiB。写盘使用独占暂存、文件与目录同步，发送前持久记 `started`，原生成功后记 `completed`。新进程可以读取既有事实；已开始但未完成时保持未知，重复完成不重投，内容或目标不匹配仍拒绝。它不自动清理记录，未做整机断电验证，也不构成产品状态迁移或吞吐保证。受控投递端的多进程及 SIGKILL 测试与真实 Dovecot 恢复验收分开记录。

`go test ./modules/mail/...` 覆盖 ID/主址校验、未实现入口拒绝及错误信息。`MAIL_STORE_TEST_CONFIG` 指向 0600 JSON 文件 `{"dsn":"..."}` 时启用真实模型测试；仅允许数据库名 `anas_mail_model_1025` 、`anas_mail_lifecycle_1025` 或 `anas_mail_cold_1025`，并在已授权的专用 PostgreSQL 上运行。模型检查包含并发迁移/地址竞争、资源稳定性、地址保留与历史迁移漂移；会话检查包含独立令牌、哈希保存、并发撤销、到期、人员状态、重新实例化及数据库故障拒绝。设置 `MAIL_STORE_TEST_UPGRADE=1` 仅执行升级测试时，要求保留的非空模型，`MAIL_STORE_TEST_FROM_VERSION` 显式选择历史版本（默认 1），升级至当前版本后核对标识/地址逐项不变。地址竞争/保留模型用例需要空的专用库，不能在保留验收数据上无条件重复整套测试；故障反例可显式按子用例续测。运行结果由根计划记录，未配置时为跳过。

身份单元测试使用 TLS 模拟 IAM，覆盖签名、issuer/audience/azp、nonce、PKCE、过期/未来时间、重定向、目录边界、账号状态、组归属及读取故障。`TestPostgreSQLLoginFlows` 检查浏览器绑定、一次消费、并发及过期回收。新增 `TestPostgreSQLAdmissionAndLogout`、`TestPostgreSQLLoginLogoutRace` 验证持久撤权和竞争；`service/TestPostgreSQLLoginHTTPProtocol` 在同一显式测试库中使用真实 TLS/OIDC 模拟签发端及 HTTP 处理器，验证回调一次消费、资料授权及 LDAP 故障下退出，不冒充真实 IAM/AD 端到端通过。`MAIL_IDENTITY_TEST_CONFIG` 只用于显式授权的 finance 真实只读 LDAPS 夹具，包含服务绑定、公开 CA、测试人员/组和可选证书名，须 0600 并在测试后删除；不配置时跳过。使用既有服务账号读通 AD 不等于已验证其拒绝写入，也不等于正式邮件绑定已交付。

Compose 将 DMS 邮件、状态、配置与网页邮箱临时附件保存到 DATA_PATH/mail。PostgreSQL 管理服务与 Roundcube 的数据库。构建管理服务时需包含 Cloudflare 安装程序及其依赖的 cloudrelay 包。

正式绑定预留私有输入路径：Go 可在启动时读取 0600 配置与 TLS 后降为 UID/GID 65532，再开放监听和协调任务；Roundcube 自有 pre-setup 任务将私有输入复制为 www-data 可读的 0600 运行绑定，post-setup 任务必须确认 SQL 表可用。通讯录保留固定镜像的原生 addressbook 任务名称及模板映射，不修改上游文件。

正式引导候选支持 `AdmissionGroups` 中 application/all/administrator 的初始固定 DN；v14 在 PG 保存逻辑角色对应的 AD anchor，首次只读查询必须确认全域唯一，事务冲突不得重绑定。已有角色启动时直接使用已存 anchor，不因组改名或同 DN 重建而重新采用新对象。它与显式 `Directory.AllowGroups` 互斥，缺组、歧义、数据库或目录故障均不开放权限。v14 原生迁移已在第 21 轮通过；正式隔离环境已确认三个角色锚点持久保存；组变更与恢复仍须验收。

`TestLiveIsolatedSambaCompanyDirectory` 仅接受显式私有配置与 mailschema.invalid 全新测试域，使用真实受限 reader 经 LDAPS 验证公司来源、主组/嵌套关系、资料/禁用/组改名及隐私字段隔离。`server-mail-bootstrap-runtime-e2e.py` 在强制隔离 daemon 内先对停机目录取快照，再执行候选离线引导与两阶段只读 Go 检查。脚本存在不代表已运行或完整正式部署通过；结果归入根计划。


## 部署与身份接入

Manifest 现在声明 Go/DMS/Roundcube 三个服务、通用 OIDC、Samba/门户依赖、主库与 Webmail 独立数据库，以及实际管理应用入口。Go 和 Webmail 在同站点的不同 HTTPS 名称；`features.additional_domains: [MAIL_WEBMAIL_DOMAIN]` 由 Root 追加至既有 DNS 发布协议，并参与计算服务域名冲突检查。DMS 仅在 Module 私网通过 mailstore.<BASE_DOMAIN> 互联，没有 NAS 公网 SMTP 端口。内容、DMS 队列/控制数据、配置及 Webmail 临时附件位于 DATA_PATH/mail 的固定目录。

当前使用 LLNG 提供 OIDC。注册信息包括 APP_mail、APP_all 和提供方管理员组。容器健康与收发就绪分开检查，完整收发状态由 `/readyz` 返回。

浏览器交接页面和 Go 管理首页使用 `Referrer-Policy: origin`，只发送固定来源而不发送路径或查询；HTML meta 与响应头一致。`no-referrer` 会使跨来源导航 POST 产生 `Origin: null`，导致严格来源校验失败，见 [Fetch 标准](https://fetch.spec.whatwg.org/#append-a-request-origin-header)。接口和错误响应继续使用 no-referrer；接收端不放宽为接受 null。交接码、签名及服务凭据不进入 URL。

Roundcube 发起统一退出时，Go 在同一个已验证 POST 中先持久撤销本地会话、登记退出状态并设置独立 Cookie，然后返回 Go HTML 页面，由带 nonce 的脚本发起已验证 IAM 地址的 GET。该页面禁止表单、使用 no-store/no-referrer，并保留普通链接作为无脚本回退。POST 不直接 303 到 IAM，避免 Chrome 将后续跳转继续按 Roundcube 的 form-action 限制处理。Roundcube 只需信任 Go 来源，不增加 IAM 地址绑定；一次状态和回跳校验保持。浏览器失败证据及重验见根邮件计划，导航规则见 [CSP 标准](https://www.w3.org/TR/CSP/#directive-form-action)。

### 授权初始化与已有撤权任务

启动先读取私有配置、信任链及内部 TLS 身份，并校验固定 DMS 服务绑定。进程降为 UID/GID 65532 后，已有持久撤权任务立即进入独立工作循环；该循环不等待 LDAP 准入组解析或 IAM discovery。在线授权初始化仅对依赖故障每 5 秒重试，每次最多 15 秒；本地配置错误保持失败，不重试为可用。

IAM/目录依赖尚不可用时，不启动登录及协议监听器，不签发凭据，也不报告邮箱就绪；撤权仍可经已验证的内部 TLS DMS 接口执行。恢复后重新完成原有身份验证流程再开放入口，不使用过期人员快照或降低 TLS 校验。配置及私钥只在降权前读取，重试不重新读取私有挂载。

### 停机恢复后的会话隔离（v15）

v15 保存上次邮件启动核对的 PostgreSQL `pg_postmaster_start_time()`。正式 ANAS snapshot/backup restore 先安全停止整个工作区，包括 Go、PostgreSQL、DMS、Roundcube 与共享身份服务，再替换一致恢复集合；Go 在开放任何监听及签发凭据前，于既有迁移事务和排他锁内比较当前数据库进程启动时间。首次升级或启动时间变化会永久撤销全部已有邮件会话，删除未用交接码及登录/登出流程，并通过原触发器持久登记 DMS 撤权任务。旧 Roundcube 会话后续访问、access/refresh 许可仍经过同一已撤销会话核验。仅重启 Go、数据库进程不变时不撤销当前会话；数据库重启后重新启动 Go 会要求重新进入邮箱。邮箱归属、协议/存储标识和历史邮件不变，当前 IAM 与 AD 核验成功后可重新进入。

该机制只针对已确认的停机一致恢复，不承诺在线 SQL 回灌或单应用恢复。事务失败导致启动失败，不能继续开放监听。事务级测试中的旧启动值注入不等于真实恢复通过；正式停机恢复、旧 Cookie/交接码/协议凭据及新登录仍须按 R-037 实机验收。

### 外部 SMTP 配置候选

`smtpconfig` 已实现默认发送服务和按完整发件域覆盖的校验及 Postfix 配置生成。Resend 有固定服务器预设，兼容 SMTP 可使用 STARTTLS 或隐式 TLS；两种模式使用固定的独立 Postfix transport。证书验证强制开启，凭据只写入 DMS 内部的 0600 SASL 文件，不进入公开配置副本、命令或 Roundcube。没有配置外部 SMTP 时，远程投递进入原生 retry transport，不自动直投公网 25。

邮件首页区分本地邮箱配置与公网收发验证：本地投影就绪只显示“本地邮箱可用”。当前完整公网验收尚未接入，登录用户均看到“公网收发尚未通过验证，请联系管理员”。现有 DMS 内部认证接口只读 `postconf` 的默认路由、覆盖映射和 relayhost；确认全部为空且为未配置 retry 时提示未配置，读取失败为未知，其余仅表示路由已读取、不代表可投递。管理员草稿页单独展示这个运行观察并可只读刷新，不覆盖未保存的草稿；普通用户只看粗粒度结果。Roundcube 收件箱提示候选仅在打开主页面时通过已认证会话获取同样的粗粒度状态；获取后重新核对完整邮箱授权、当前目录及会话；目录不可用或授权变化时不返回旧状态，状态未知不能显示正常。此候选尚需真实 Roundcube 浏览器验收；完整配置检查仍未完成；逐封结果由下文的独立原生证据合同提供，其完整正式验收仍未完成。

Roundcube 发信确认候选把原生“发送成功”改为“本地邮件服务器已接收邮件，最终投递结果尚未确认”。它仅替换 SMTP 成功后的确认文案，不更改发送失败或草稿保存提示；不能将本地接收解释为对方服务器接受或收件箱到达，逐封、逐收件人状态由下文独立原生证据路径按其实现合同提供，完整正式验收仍未完成。

邮件首页的地址管理入口指向本服务 `/addresses`；门户链接仅打开账号资料，由邮件服务执行地址权限和目录写入检查。配置草稿新增无需 Cloudflare 的 VPS 直接收件选项；它仅保存计划，不安装或启用。管理员可对输入域名执行有界只读 MX 查询，并临时填写预期主机比较观察结果；服务区分已观察到、未观察到及无法核验，查询后重新检查会话与管理员资格。普通 MX 的每个主机分别查询 A 和 AAAA，逐项报告地址、未查到或未知；部分解析失败不影响其他查询结果，重复主机复用本次观察；超时或临时故障即使同时带有未找到标记也显示未知。唯一的 `MX 0 .` 按 [RFC 7505](https://www.rfc-editor.org/rfc/rfc7505.html) 显示域名明确不接收邮件；空 MX 与其他记录混用或优先级不为 0 时显示配置无效，不将混用记录中的预期主机标为通过。预期主机仅存在于当前页面，不保存到草稿；观察到某条记录不排除其他 MX，也不能证明 25 端口或邮件交付。其他逐步检查及 VPS 正式启用仍未完成。

收件 MX 查询拒绝重复、大小写变体或显式空值造成的歧义请求。收件和发件 DNS 查询返回的域名或预期目标与本次输入不一致时，页面显示 DNS 结果不可用，不保留空白或展示不匹配的观察；输入改变后已完成或正在执行的旧结果仍会丢弃。这些检查不会启用邮件服务。

管理员还可临时输入独立发件域与可选 DKIM 选择器，只读查询该域的 SPF、`_dmarc` 及所选 `_domainkey` TXT，分别显示观察到、未找到、多条或未知；输入和观察不写草稿。查询后重新核对会话与管理员身份，结果不回传 TXT 原文。它只检查精确输入的名称，不验证 SPF 语法、DKIM 公钥、DMARC 策略或签名，SPF 信封域可能不同且 DMARC 可能继承上级域；因此记录存在不能证明认证或投递成功。

管理员还可检查当前页面填写的 SMTP 主机、端口与 STARTTLS 或直接 TLS：从邮件服务所在网络分别解析 IPv4/IPv6，只连接受限数量的公网地址，观察 SMTP 问候并验证 TLS 证书和主机名。探测不发送认证信息、信封或邮件；主机、端口或 TLS 模式变化时页面丢弃旧结果。其只证明当次输入与连接的观察，不验证已部署配置、SMTP 账号、发件域或最终投递；无法连接或验证时显示失败/未知，不能据此启用服务。

Cloudflare 安装候选在发布 Worker 前将随机来源 Reader/Control 凭据同步至进程锁保护的 0600 私有文件，重启时复用；损坏、危险路径或发布意图记录后文件缺失时停止，不自动重建。私有来源文件尚未交接给 ANAS Secret 或运行配置，安装入口、调度、路由和端到端收件仍未完成。真实隔离版本测试和模拟回执丢失的范围见根计划，不代表正式安装可用。

可选通知配置以 NAS 的 HTTPS origin 和独立随机凭据加入 Worker 发布候选，实际通知地址为 origin 加 `/api/ingress/notify`；无通知配置时保持原来的轮询路径。通知凭据和地址随来源配置进行持久恢复，禁止与 Reader/Control 共用，Worker 非秘密绑定与 Secret 类型可独立回读，但提供商元数据不能证明 Secret 值或通知实际到达。VPS 候选来源使用同一签名协议，并将每个目标的通知任务写入来源账本；发送前校验原文并同步意图，最多按首次、1 分钟和 5 分钟尝试，结果未知时保留同一通知 ID 供 NAS 去重。通知结果与 DMS 交付分别保存，延迟通知回执不会覆盖交付结果，通知也不删除原文。候选调度循环可扫描持久任务并在失败后等待，但尚未由正式 VPS 服务启动；未完成任务的目标或密钥变化需要恢复处理，当前不静默切换。真实 SMTP、公网通知和安装仍未接线。

配置草稿的云源通知区域明确标识 HTTPS origin、固定接收路径和 Secret 引用，Worker/R2 与 VPS 均可保存并恢复这些非秘密输入。此步骤不创建 Secret、不发布服务，也不证明通知端能访问或接收协议。

VPS 路由账本候选将来源、允许域、版本、地址绑定及历史关闭序号写入私有目录，并通过文件锁、原子替换和同步持久化；丢失或损坏的状态不会自动重建。重复提交同一操作可恢复，旧版本、重复占用和复用已关闭绑定会失败。候选 `/v1/routes` 处理器区分读写令牌，严格校验请求字段，受控 TLS 测试使用现有 NAS 来源客户端读写；实际 TLS 监听和安装尚未接线。

信封归属预留候选在同一锁事务中为可信收件地址分配序号，记录当时的邮箱、人员、地址占用版本、信封发件人和原文摘要。相同事务重试保留原归属；更改发件人、摘要、大小或目标的重试被拒绝，多个目标中有未知地址时全部拒绝。当前最多 64 笔待完成预留、每笔 100 个地址；活动记录还受 5000 笔和 4 MiB 控制账本上限约束，达到上限拒绝新预留但允许既有事务重试。

原文存储候选在同一来源锁内先同步完整临时原文及目录，再同步待完成信封及其归属，发布原文后把账本状态改为就绪；待完成状态不能读取为已保存邮件。持有服务独占锁的启动恢复会核对已绑定原文的字节数和摘要，并继续原来的归属；缺少原文仍保留待完成记录，损坏、重复文件或权限异常阻止恢复。没有可信账本的孤立原文和临时文件不会自动认领或覆盖，未完成的已绑定同事务临时文件可以重写。孤立文件计入容量，需后续受控核查处理。容量采用原文字节数加 4 MiB 控制区预留，并计入孤立原文、其他临时文件及待完成预留的完整大小；这不是文件系统实际剩余空间保证。原文保存或恢复不代表 DMS 已入箱或通知已送达，尚不能启用为 VPS 收件。

保留清理候选仅处理所有目标均已有最终回执的原文：达到配置保留期后清理；容量不足时先清理最早完全交付的副本，仍不足则拒收。先同步清理意图和逐目标回执证明，再删除原文并完成账本；中断可续行，已清理事务的旧回执仍可幂等重放，证明缺失时不猜测成功。未交付原文不会自动删除。候选清理循环尚未由正式服务启动，回执证明及其索引持续占用容量且有上限；容量报警、真实断电恢复与完整上线配置尚未完成。

VPS 来源协议候选提供受限 `/v1/messages` 列表、按消息及目标获取元数据/原文、逐目标最终回执和通知状态，并沿用读写分离的 `/v1/routes`。列表按序号分页；早于后续项目的待完成信封形成屏障，避免游标越过未完成项目。回执必须匹配来源、目标、DMS 接收键、原文摘要和完成状态，重复回执保留首次结果；回执不会立即删除原文，也不代表 Webhook 已送达。受控 TLS 测试使用现有 NAS 来源客户端，不伪造 DMS 运行结果。该服务尚未正式部署，不能启用或声称真实收发通过。

来源状态、列表、读取及回执遇到短暂账本锁竞争时有限重试锁获取；操作一旦开始执行就不在此层重放。持续竞争仍返回暂时不可用，NAS 保留任务并按既有机制重试。

VPS 来源服务候选 `cloudrelay` 读取当前用户拥有的私有配置文件，检查来源身份、目录及容量配置、独立凭据、证书有效期与证书主机名；只打开已初始化的来源，使用进程锁防止同一来源重复运行。它通过 TLS 提供来源接口，并在同一进程启动留存循环和可选通知循环；通知连接验证系统或显式配置的 CA。私有配置增加可选 `smtp_listen` 和 `smtp_hostname`，两者同时填写时启用 SMTP 监听并检查证书覆盖该主机名；两者均为空时不启动 SMTP。当前测试候选配置必须显式包含这两个字段，与此前仅用于隔离测试的候选配置不兼容。停止时先关闭监听及客户端连接，等待正在处理的 SMTP 正文退出后才释放来源锁。通知已收到响应但账本暂时被其他请求占用时，有限重试写入结果，不重发通知；持续无法提交仍记录为结果未知。该程序尚未由自动安装入口生成配置，也没有真实公网及 DMS 验收；启动成功只证明本地来源进程启动。

候选 `cloudrelay init PRIVATE_CONFIG_PATH` 仅初始化来源，不启动服务或修改 DNS。父目录必须是当前进程持有的私有目录；先在同目录建立私有暂存，初始化空路由与原文存储，写入绑定完整配置的认证摘要，再以不覆盖已有目录的方式发布。重试会核验同一配置和已有状态，保留已有路由及邮件；已完成但未发布的暂存可继续发布，不完整暂存、未知目标或配置漂移拒绝自动覆盖，保留现场供受控恢复。认证摘要不含原始凭据；改变证书或凭据不能通过重复 init 自动迁移，轮换和异常暂存运维尚待实现。此命令不生成凭据、服务单元或配置，不能替代受限自动安装、公开连通及完整收发验收。

VPS 来源交接候选复用现有多来源配置与 Secret 事务：在准备交接时通过证书验证的 HTTPS 分别核验读取令牌、来源身份、存储容量和保留期，再以控制令牌读取来源允许域；可选通知还用一次性随机挑战验证通知目标和密钥一致。挑战证明不能证明通知真正到达 NAS，也不等于 SMTP 或最终入箱通过。控制检查不改路由，读取令牌不能调用控制接口；交接对象不向公开配置输出凭据。候选操作记录用不含明文凭据的认证摘要绑定安装输入，提交前重新核验来源及调用方授权，并在工作区配置锁内审计、固定提交前版本；回执丢失后可核验同一结果，已移除来源不能由旧操作恢复。具体服务端管理员与服务授权、工作区级安装互斥、记录备份恢复和安装接线尚未完成，不能将此候选直接开放为正式安装入口。

SMTP 接收候选使用 `github.com/emersion/go-smtp` 解析协议，间接引入 `go-sasl`；无需自行实现 SMTP 协议。按 SMTP 信封收件人检查路由，完整读取正文后在来源锁内保存当前归属和原文，仅保存成功才允许响应 250；邮件头不决定分箱，未知收件人拒收，路由或存储故障返回临时失败。候选最多同时处理 8 条连接、1 个正文，其他已连接发送方遇到正文忙返回临时失败；支持 STARTTLS，未要求远方服务器必须使用 TLS。原文上限为 25 MiB，协议库 SIZE 通告多 1 字节以处理其边界实现，声明超限或实际超过上限均拒收。上游在收不到最终响应后可能重新投递，不能据此宣称上游重投恰好一次。已测试完整暂存的进程中断恢复；孤立或损坏文件的运维处置、生产安装和全链验收尚未完成，不能用于生产收件。

候选 `/v1/status` 使用读取凭据返回来源身份、逻辑容量和使用量、保留期、待完成数及通知配置状态；账号整体额度仍为未知。容量或待完成上限拒收时同步记录告警，重启后保留；清理或恢复后只有实际重查仍能容纳此前被拒绝的最大原文、并且任务和账本数量未达上限时才清除。未完成通知的凭据绑定变化显示配置错误。该状态不检查物理剩余磁盘、公网 SMTP、通知是否可达或最终交付，认证失败、文件异常或容量无法可靠核对时返回不可用；管理员页面的正式运行和真实告警验收仍待完成。

定时维护协调候选仅在 Worker 身份、当前版本及空计划回读成功时设置每分钟计划，先同步意图；回执丢失保持未知，已确认计划重读而不重写。现有计划、漂移及不完整回读阻止写入；提供商接口按名称替换计划，不能保证阻止其他管理员在检查与写入之间并发更改。隔离云测试已验证设置与回读，以及真实写入后模拟丢回执不重写；尚未接入产品或验证真实触发和清理。

Worker 取信入口协调候选仅对已确认的独立 Worker 构造 `workers.dev` origin：先记录启用意图，回执丢失时保持未知；有明确启用回执但探测失败时只重读而不重写。它检查账号子域、版本、R2、定时计划、禁用预览，验证无凭据请求遭拒且真实来源客户端可使用 Reader 凭据读取匹配的容量、保管和通知配置，之后再次回读云状态。此检查不验证 Control 凭据的实际写操作、外部 SMTP 收件或通知到达；API 按名称操作不能原子排除其他管理员并发更改。隔离云测试使用模拟定时步骤，正式安装入口和完整启用仍待接线。

安装内部协调候选在创建云资源前检查收件域、容量、保留期、通知地址和取信代理参数，再将资源预留、来源凭据、Worker 版本、定时计划和取信入口按顺序串联；恢复时逐项回读，不重新执行已确认步骤，结果未知的写入不重发。对外结果不包含凭据，也不代表邮件已启用。候选配置页已接入准备和 Secret 事务，但尚未完成地址规则发布验收；测试的真实云串联仍使用模拟定时，首次冲突原因尚未定位，不能计完整验收通过。

来源准备前使用独立路由 Token 只读查询一页 Cloudflare 规则；明确的认证拒绝、其他不可确认结果都阻止创建资源。该检查不证明规则写权限、域名归属或实际收信，代理和提供商错误不会回显凭据或响应正文。

Worker/R2 安装还要求一个只读观察 Token（Zone Read、Workers Scripts Read）。它必须与部署 Token、路由 Token 以及其他来源的 Token 都不同。准备前先用它读取 zone 和账号的 Worker 脚本列表；被拒绝或结果无法确认时不创建资源。安装成功后，来源描述 `ingress_sources` 带 `public_ingress`（账号 ID、Worker ID、R2 桶），观察 Token 与其他来源凭据一起存入敏感配置 `ingress_credentials`。入站验证的 public-send 和启用步骤用这两项读取公网 MX、Worker 当前部署版本和 R2 绑定；缺少任一项时，公网入口观察返回不可用，入站无法启用。在此之前安装的 Worker 来源没有这两项，需要用新的来源重新安装。

public-send 和启用步骤因公网观察或步骤许可不符被拒时，接口仍只返回 `409 source-verification-unconfirmed`；Mail 服务日志另记一行 `mail: setup verification inbound refused: ...`，写明哪一步、哪项检查失败（例如 `public-send before public observation: provider-mx-differs-from-public-mx`）。公网 SMTP 未被接受时，日志写明阶段和原因分类（例如连接超时）。公网观察失败返回 503 `verification-unavailable` 时，日志行 `mail: setup verification inbound failed: ...` 列出各层（dns、provider-mx、rule、destination、artifact、forward-dns）的状态和原因分类，以及是否超时。Worker 安装的 prepare/commit 失败时，接口仍返回 `install-unknown` 或 `install-conflict`，anasd 日志另记 `mail install <操作 ID> <步骤> failed: ...`，写明失败的安装步骤和状态码；安装器访问 Cloudflare API 失败时另记 `mail cloudflare <方法> <路径>: ...`，路径中的账号、Worker、版本 ID 替换为 `:id`，只写失败类别（超时、网络、取消）、HTTP 状态码、Cloudflare 错误码和耗时。Mail 后台协调失败（配置核验的“依赖”项显示 `dependencies-unavailable`）时，每次连续失败期间，每种原因只记一次 `mail: reconciliation incomplete: ...`（来源路由未确认时附带底层原因），恢复后记 `mail: reconciliation recovered`；来源切换被拒（`source-switch-precondition-changed` 或 `source-switch-unavailable`）时记 `mail: source switch refused/unavailable: ...` 写明内部原因；配置核验和来源状态页读取每个来源（本地摘要、云端状态、收件路由规则）共用 12 秒，代理网络下单次 Cloudflare 调用可能需要数秒；访问 Cloudflare API、Worker 来源和公网观察的只读请求（GET）在连接失败、超时或返回 502/503/504 时自动重发，最多共 6 次，间隔从 0.25 秒加倍到 2 秒，仍受原有调用时限约束，每次重发记 `mail cloudflare GET <主机>: <原因>, retry n of 5`；请求失败日志的原因写成“类别/阶段”，例如 `network/dns-not-found`、`network/connection-reset`、`network/closed-by-peer`、`network/proxy`、`timeout/dial`、`timeout/tls-handshake`、`timeout/response-headers`，只记分类名，不记错误原文、地址或主机；写请求不重发，结果未知时仍按原规则处理；发起来源切换或执行切换步骤时，若后台正在观察发布绑定（持有同一把锁，每次宿主调用最长 25 秒），最多等待 30 秒再继续，而不是立即以 `source-switch-precondition-changed` 拒绝；等不到则返回 503 `source-switch-unavailable`，可稍后重试；后台观察来源发布绑定时，若 Core 只是暂时无法确认（没有回答、超时、`workspace_busy`、`runtime_not_healthy`、`runtime_transition` 等表示 Core 忙或 Mail 正在重启的回答），不再把绑定标为永久失效（`terminal`），只记录原因，保留上次确认及其 1 分钟有效期，下次观察可重新确认同一绑定；Core 明确回答绑定已撤销、变化或不匹配时仍永久失效，需重新入站验证；切换步骤在未向云端发出写入前被中断时记为 `failed`/`external-unavailable`，不再写成“结果未知”；Mail 重启会使目标来源的发布绑定失效（Core 按容器启动时间识别运行时），未完成的切换因此暂停，下一步会被拒；管理员重新对目标来源做入站验证后，执行下一步时同一切换改绑到目标的新发布绑定并继续，要求来源、代次和结构不变、目标已重新激活，且该切换没有已发出但未结算的步骤（先用 reconcile 读回结算）；Mail 读写 Cloudflare 收件路由规则失败时记 `mail cloudflare <方法> email/routing/rules: ...`，只含失败类别或状态码和耗时。日志只含检查名和分类，不含凭据、地址或 DNS 内容。

公网发送只连接事先观察到的 MX。新写入的 Cloudflare 路由规则约需一分钟才在 MX 生效，此前 MX 会在 RCPT 阶段以 550 拒绝收件人。由于这时还没有发送 DATA，邮件没有投递，公网发送会在 120 秒内每 10 秒重新连接再试；每次交换仍限 30 秒，并始终为后续观察保留至少一分钟的步骤许可。其他拒绝、TLS 或连接失败以及 DATA 之后的任何结果都不重试。

配置核验和 `/api/setup/dns` 的收件 MX 及其 A/AAAA 查询改用与公网收件证明相同的 DoH 查询，不再用邮件容器的本地 DNS。邮件域同时是 AD 域时，本地区域没有公网 MX，原先会误判为没有收件路由。只返回 NOERROR 空答案时报“未找到”；NXDOMAIN、空 MX（`MX 0 .`）和非公网地址被严格解析拒绝，报“未知”。`GET /api/ingress` 的每个来源新增非机密的 `origin`；配置页在来源卡片上显示该地址，并可一键填入草稿的来源地址。Worker/R2 安装后，管理员须保存这个地址，就绪判断才能把激活证明对应到该来源。

公网 DNS 查询按固定顺序依次尝试 DoH 服务器，单台超时 10 秒，且不超过剩余时间按剩余服务器数平分的份额，整次查询仍以 30 秒为上限；调用方时限较短时（例如配置核验的 DNS 检查为 10 秒），卡住不应答的服务器也不会耗尽全部时间，后面的服务器仍有机会。只有连接、TLS 或 HTTP 失败才换下一台，DNS 答案本身的错误不会换服务器重试。默认顺序为 Cloudflare（`1.1.1.1`、`1.0.0.1`）、Google（`8.8.8.8`、`8.8.4.4`）。开启 `global.chinese_speedup`（容器环境 `CHINESE_SPEEDUP=true`）时只用阿里 DNS（`dns.alidns.com`，`223.5.5.5`、`223.6.6.6`），因为大陆网络常连不上境外 DoH。每台服务器都按其主机名校验证书，只连事先固定的 IP。

管理员的已绑定来源状态另显示 Cloudflare 规则读取结果：有界读取成功、认证失败、不可用或未配置。它不返回规则正文，也不证明写权限、地址路由或投递；显示该观察不改变启用条件。

安装库提供受控的运行配置交接候选：先检查允许域、Cloudflare 区域和独立路由凭据，再准备来源，并生成与现有 `ingress_sources`、`ingress_credentials` 格式一致的公开描述与私有凭据。凭据只能由调用者明确写入私有目标，格式化结果默认隐藏凭据；合并时保留既有及排空中来源，检查域冲突、全部来源的容量和重复身份，完全相同的重试可复用。准备接口本身不写 Secret Store、不证明路由写权限或发布规则；配置页通过后续事务提交，实际部署仍待验收。

`ingress_credentials` 与 `outbound_passwords` 已声明 `store_input`，配置事务可将其作为受管输入保存在 Secret Store；公开配置不含明文。安装库的事务候选可新增来源并保留已提供的活动和排空中来源，在同一事务内核对配置版本和原有私有凭据，再提交来源、总容量和凭据；不同来源或凭据拒绝覆盖，相同重试通过只读验证恢复。原有凭据须与 Secret Store 保存的字节完全一致，无法核对时保守拒绝。替换时可显式指定旧来源进入排空状态，但新来源须覆盖该旧来源的全部域，事务本身不撤销云路由；实际切换仍由运行时检查。配置页已连接候选事务，实际部署和真实收件尚未完成；配置提交不等于服务启用。 发信事务候选由受限宿主读取同一锁内的完整公开路由与受管密码快照，校验归属和配置一致性，再以配置版本和原私有值为条件原子写入完整显式路由及密码；直发的密码映射为空对象，不含 SMTP 凭据。旧式明文、环境覆盖、并发改动、审计失败或结果未知均不自动覆盖或报告成功。默认发信路径的候选合并会保留其他服务与按域覆盖；若原默认服务被域覆盖引用，会为新默认服务分配独立 ID，达到服务数量上限时拒绝变更，不自动删除其他服务。受限宿主处理器候选在读取和提交前分别检查服务授权并写审计，不接受调用方提供完整路由或私有工作区路径。服务 API 使用单独的 `mail.outbound.configure` 授权，不能以收件安装权限代替；当前用户授权由调用方负责。管理员页面候选可在核对当前会话、管理员组和已保存草稿后提交默认服务；密码只随请求交付、提交后清空，未知结果提示先核对且阻止页面直接重试。宿主返回后再次读取草稿及复核权限；若草稿已变化或无法读取，可能已经写入旧配置，因此返回结果未知而非可直接重试的冲突。请求前后复核不构成跨系统原子撤权或草稿与宿主提交的原子事务：提交期间人员撤权及最后一次读取后的并发变更仍可能发生，须继续验证并处理结果。候选尚未部署；提交不检查或处置队列，实际部署仍须执行 DMS 队列保护。

安装协调候选将受控 Worker 准备与上述配置事务串联：先检查容量和排空计划、要求调用方提供云操作审计，再在私有日志目录持久绑定请求，随后准备来源并提交配置。绑定只保存以路由凭据计算的校验值，恢复必须使用相同请求；云操作回执未知时不重发，配置回执丢失后以相同输入只读确认。此接口要求调用方另外完成服务身份和管理员授权，提交事务不意味着邮件路由或服务已启用；候选管理员界面已连接，真实环境仍待验收。

协调器也支持分两次调用：准备云端后，提交前重新检查管理员及服务授权，写入事务时再次检查授权和审计；只读重试同样要求授权。首次提交的基础配置版本在持锁事务写入前持久记录，旧操作不得覆盖后来独立修改的配置。宿主内部可在配置锁下读取邮件模块专用的来源描述和所属 Secret 快照，不提供通用 Secret 读取接口；当新来源已提交时，可从当前快照反推原有来源和显式排空状态，并通过原请求绑定验证，避免在浏览器保存旧凭据。调用方必须实现实时管理员验证及受限服务授权。

anasd 新增受限服务接口候选 `mail.ingress.install`：只接受明确登记的 `mail` 服务身份、工作区及固定 Worker 或 VPS 安装输入，直接 TLS 调用。宿主读取受管 Samba 邮件域策略，不接受调用方扩大域范围；读取现有来源前审计，准备和提交前再次鉴权，云 API 每次请求及配置持锁提交时重验服务 grant。逐工作区安装操作互斥，私有日志不返回凭据。接口的人员锚点仅是服务声明；邮件服务在两次调用前实际检查管理员身份及已保存草稿。日志备份恢复、实际云端操作和端到端收发仍待验收。 管理员安装请求和宿主接口仅接受精确字段名；重复字段及大小写变体在调用安装器前拒绝。

邮件服务的 Worker、已有 VPS 接入和受限 VPS 安装请求必须显式提供非负草稿版本；零是合法版本，但缺失或 null 不等同于零。`ipv4_only` 可以省略，但显式 null 不等同于 false；多个 Content-Type 也在调用宿主安装器前拒绝。已发送的安装操作仍须按原操作记录核对，输入校验不改变结果未知的处理。

管理员配置页可在工作区显式配置 `service_api_url`、`service_api_workspace` 和 `service_api_credentials_dir` 后调用该接口。地址必须是 anasd 直连 TLS origin，而不是 trusted-proxy listener；宿主须给独立邮件服务身份授予该工作区的 `mail.ingress.install` 和 `mail` 资源，并将其专用交付目录只读挂载给 UID 65532。先保存 Worker 收件方案与显式限额，再填写账号、区域、资源名称和操作 ID；准备与提交是两次独立操作，每次重新验证管理员，Secret 不进入草稿、URL、日志或浏览器存储，请求结束后清空输入。保留操作 ID 和非秘密设置以便恢复；结果未知时不能盲目重建。提交仅保存期望配置，不表示已部署、路由已生效或邮件已送达。 如同时设置 `service_api_socket_dir`，邮件容器只读挂载该专用目录，并在该套接字上仍使用配置的 HTTPS 地址验证证书和 Host；套接字异常不会回退到网络。宿主需单独启用 `mail_install_socket` 并准备权限正确的目录。

显式选择 `direct` 时，独立原生 SMTP transport 按收件域 DNS 路由经 25 端口投递，不使用上游凭据。直发使用机会式 TLS（`may`）：对方支持 STARTTLS 时加密，不支持时允许明文，不强制验证对方证书；第三方服务仍要求验证证书。直发可作为默认路径或完整发件域的覆盖；服务商失败时不自动切换。公网可用性须另行检查 IP、PTR、SPF、DKIM、DMARC 和实际投递，草稿状态不代表就绪。

接收配置草稿现在可选直接 SMTP、Worker/R2 或自管云。直接收件草稿不要求云来源 Secret 和云容量，并提示 NAS 离线期间依赖发件方有限重试、不能保证邮件保管或送达；页面不发布 25 端口、修改 MX 或启用直接收件。直接发件说明 IP 信誉可能导致拒收或垃圾邮件，第三方发件也不能保证进入收件箱。直接收件的正式监听、地址校验及真实外网投递仍待实现和验收。

DMS 私有启动绑定新增 `Outbound`。固定启动准备器生成原生 sender-dependent relay、transport 和认证表，沿用 DMS 官方 `postfix-main.cf` 与启动前 `user-patches.sh` 入口，不修改上游源码。路由按 SMTP 信封发件域选择。已持久化的路由公开副本位于 `/var/mail-state/anas-outbound/public.json`；若路由改变且原生队列仍有消息，启动拒绝改路由，须先用旧配置完成队列再切换。凭据轮换不改变路由时允许重启。检查同时覆盖持久 `/var/mail-state/spool-postfix` 与当前 `/var/spool/postfix` 的真实队列目录，未知状态拒绝，不删除或重新提交消息。

已有公开路由状态的容器重建另有一个受限分支：原双根检查失败时，仅在持久 spool 是真实目录、原 `queuePending` 独立检查完整返回空且相关目录可读可遍历，以及镜像 spool 为权限 `0755` 的真实目录、只含权限同为 `0755` 的空 `dev` 真实目录时，才允许准备新路由。该分支拒绝非空队列、额外条目、部分初始化、链接及检查错误，不移动、删除或更改队列权限；不改变原无旧路由首次初始化、缺失根处理或相同路由凭据轮换路径，也不证明挂载或卷身份。

上述受限重建分支以外，路由变更时两个队列根目录均缺失、已有根目录的关键队列子目录缺失、损坏或指向未声明位置的根符号链接、关键子目录重定向均视为未知，拒绝写入新路由。固定上游镜像首次启动前尚未创建队列目录；仅在无旧路由状态、无持久队列且镜像 spool 存在而各队列子目录均不存在时允许首次初始化。相同路由可重试；初始化不完整时不得更改路由。这种判定不能证明宿主挂载或数据卷身份，恢复验收仍须独立核验。管理员可显式请求 DMS 通过 [Postfix 队列列表](https://www.postfix.org/postqueue.1.html) 做有界只读观察，只返回“观察到邮件 / 未观察到邮件 / 未知”和检查时间，不暴露队列 ID、地址或邮件。列表包含入站邮件，队列变化时可能漏项或重复；未观察到邮件并不保证队列为空，也不授权切换。查看后再次核验管理员与会话；该检查不触发重试、删除或投递。

当前已接通正式参数与私有绑定，原生配置生成和单元检查通过；原生 DMS 两种 TLS 与既有 RC 组合的隔离子集已通过；管理员 Tutorial、服务切换界面及公网完整收发仍待接线与验收。直接 SMTP 探针成功不能替代 Roundcube/DMS 实际发信；服务商 accepted、接收服务器 delivered 与用户可见到信分别记录。

### 管理员配置向导候选（v16）

Cloudflare 安装器新增只读预检候选 `modules/mail/cloudflare/install-preflight.mjs`：使用仅当前用户可读的本机凭据文件检查 Token 状态、Worker 名称及逐页 R2 bucket 冲突。检查只发 GET，写权限、配额与计费仍为未知，结果不代表接入就绪。创建时的并发重名、安装失败恢复和真实云资源验收尚未实现，预检通过不能授权覆盖同名资源。

资源预留候选 `modules/mail/cloudflare/installer` 使用私有追加日志、文件锁和每步持久意图；创建响应丢失时停止而不重试，已确认的 Worker ID 和 bucket 元数据指纹在再次运行时回读。固定 Cloudflare HTTPS 目标的创建/回读客户端与日志引擎已完成真实随机资源预留及清理子集，尚未接入配置页。bucket 元数据只是漂移检查，不是不可变身份；真实云请求中断、生产发布协调和完整收信仍需验证，不能当作自动安装已完成。

固定 Worker 源码的版本协调候选使用不可变 Worker ID 和不同的 Reader/Control Secret，发布前记录意图并检查没有既有部署；隔离真实测试覆盖源码及非秘密绑定、当前生效版本、重启回读和模拟丢回执不重发。该过程尚未接入产品入口与 Secret 持久交接，元数据回读不能证明 Secret 值或实际接收；定时维护和路由启用仍待实现与验收，预检也不等于其他管理员无法并发修改。

`/setup` 与 `GET/PUT /api/setup` 已接入，管理员身份来自持久钉住的 `administrator` 组 anchor 及每次新鲜 AD 成员查询，不按用户名或组标签授予权限。写入要求同源 Origin、严格 JSON、当前有效会话；解析后及响应前再次核对人员/组。v16 单表保存全站非秘密草稿、版本、编辑人员及时间，沿用现有 PostgreSQL 和备份集，不增加服务或 Secret 存储。存储事务锁定人员、会话与管理员组记录，以版本比较拒绝并发覆盖；撤销会话不能继续读写。

草稿写入必须明确提供 revision 和 draft；顶层及草稿、发信设置和限额中的字段名只能精确出现一次，拒绝重复、大小写变体和显式 null。最终复核必须仍是同一人员及钉住的管理员组；如果保存后授权已变化，保存可能已经完成，不以错误响应推断未写入。

草稿接受直接收件或两种云来源、域名、无用户信息/查询/路径的 HTTPS Origin、SMTP 公开端点、`secrets.MAIL_*` 引用和显式限额。选择直接收件时，云存储与来源通知检查显示不适用；账号额度只有在收件和发件均明确选择 direct 时才显示不适用。直接收件搭配 Resend、SMTP 中继或未选择出站提供商时，账号额度仍为未知。草稿读取与只读核验使用相同判定，无法读取的额度不报告为通过。真实密码、Token、部署与核验状态没有可写字段；未知字段或非法输入统一拒绝，不回显原值。草稿不会向 DNS、云端、Core 配置或 SMTP 写入；实际凭据继续通过既有 ANAS Secret/参数和 Hook 私有绑定交付。

八语言界面列出账号/资源准备、官方获取指引、2026-10-26 核查的公开套餐、共享额度与计费边界。实际账号额度无法读取时为未知；通知、存取、分箱及 DMS 交付分项显示。当前与配置绑定的端到端验证执行器未完成，因此保存只更新草稿，最终步骤提供只读核验，不提供启用入口；不报告接入就绪，也不冒充完整 R-063—066 通过。浏览器不保存草稿/秘密，陈旧版本冲突保留未保存编辑并要求显式重新读取。

草稿读写请求在浏览器端设十五秒期限。保存后响应丢失或其他未知结果可能已经提交；页面标明未确认，禁止继续保存及基于旧草稿安装，并要求重新读取。明确版本冲突同样要求重新读取；读取本身失败不会解除限制。此约束不自动重发或证明下游配置生效。

`/setup` 页面为分步向导（2026-11-11 候选）：收件方案、域名与前置材料、限额与通知、部署收件、出站服务、核验与启用六步，一次显示一步，步骤条可随时重新进入，地址栏 `#step-<名称>` 保留当前步。每步状态只取服务端 `checks`，显示未配置、待验证、通过、失败、未知或不适用，以及状态读取时间；有未保存修改时提示先保存。草稿仍为同一份全站草稿，保存按钮在各步共用。安装操作 ID 由页面生成并隐藏保存，结果未知时随提示显示以便核对；接入已有 VPS 时可从运行状态中已观察到的来源选择来源 ID 与代次，未观察到时才展开手动输入。SSH/TLS 私钥及各安装令牌只留在本页输入框，同一次向导内后续步骤不再要求粘贴；最后一步成功、点击清除或离开页面（pagehide）时清空，从不写入草稿或浏览器存储。页面文案改为具名键，八种语言键集合一致。收件方案和发件方式选定后，对应步骤显示邮件流向图示（直接收件、Worker+R2、Cloudflare 转发至 VPS、VPS 直接收件；直接发送、Resend、通用 SMTP），标明各段协议、MX 指向及 NAS 主动拉取；图示只说明流向，不表示该路径已配置或已验证。最后一步提供“核验已保存配置”，公网收发的最终启用闭环仍未实现。

“部署收件”步骤的共用清除入口在存在所选收件安装能力，或出站配置可用且选择 Resend/SMTP 时显示。直接收件搭配外部 SMTP 的临时密码因此也能显式清除；清除包含当前页面所有临时秘密字段，不提交草稿或安装请求。各收件安装表单仍分别受收件方式和服务端能力控制；直接收件搭配直接发送，或没有出站配置能力时，不额外显示清除入口。此显示规则不改变服务端授权或凭据交付。

只读 `POST /api/setup/verify` 只接受已保存草稿的修订号；严格核验同源请求、当前会话及管理员身份，在有界观察后重新读取草稿和权限。它把草稿完整性、所选来源的公开绑定、近期依赖观察、DNS、来源读取权限及端到端投递分开显示，附检查时间、稳定原因码和下一步提示。草稿字段或修订变化、权限丧失和未知结果不会返回旧的通过状态。实际来源认证成功仅证明读取能力；历史投递计数、DNS 记录存在、已部署外发配置均不证明当前配置已完成实际投递。来源存取、可信分箱、本地交付、外部发送及所选通知缺少对应证明时保持待验证或未知；核验不写启用状态、修改 DNS、部署或发送测试邮件。页面编辑、重新读取和部署动作使旧核验结果失效。

`/healthz` 继续用于本地进程与数据库存活检查；`/readyz` 返回不包含来源身份、DNS 或草稿内容的分项概要。数据库和已初始化授权入口可单独显示通过，完整启用证明未具备时仍返回 HTTP 503 与 `setup-verification-required`，不能据此对外宣告邮件收发就绪。

若管理员在保存请求进行时继续编辑，成功响应不会覆盖当前输入；页面提示提交的版本已保存、当前修改尚未保存，要求先复制修改并重新读取，再继续保存或安装。

### 云邮件持久交接候选

固定内部 `/v1/intake/{id}` 接收原始 RFC 5322 正文，可信元数据在受控请求头中提交；沿用 9443 TLS 和 Go 服务凭据，不公开 NAS SMTP。来源 UUID、来源消息编号与目标箱生成幂等键，人员/箱必须匹配已确认且实际可用的 DMS 配置。原文最大 25 MiB，与元数据以私有目录原子发布到 `/var/mail-state/anas-control/intake/`，纳入原有 DATA_PATH 恢复集。原文不被改写；发送给本机原生 SMTP 的副本替换保留追踪头，不按 To/Cc/Received 决定归属。

直接收件隔离反例证实，普通 SMTP 可伪造云导入追踪头并误导本机回执。修复候选为普通 SMTP 清除该保留头，云导入使用容器回环上的独立 Postfix SMTP 和 cleanup 服务，并保留其他原生头检查；归档原文不变。由于上游容器可能在启动脚本失败后继续运行，提交及未决回执观察前均核对规则文件和 Postfix 服务配置，无法确认时保持待重试或未知，不报告成功。修复仍需真实 DMS 伪造、原有过滤与恢复回归验收，不能据此开放公网 25；旧版本和测试结果见根计划。

2026-11-03 的原生投递证明候选已接入同一个 Go DMS 控制进程，不新增部署服务或第三方库。配置 HTTP 先提供首个邮箱引导；待原生进程及 Postfix 持久队列初始化完成后才绑定私有套接字，就绪检查核对其实际 inode，避免上游迁移目录后留下陈旧套接字；云导入专用 Milter 代理只连接固定单一 Rspamd，回读其实际端点、专用服务、协议版本、临时拒绝策略和空 content_filter，配置漂移拒绝确认。源原文不变；私有传输副本将换行规范为 SMTP CRLF、替换全部保留追踪头，缺少 Date／Message-ID 时由私有意图补齐。代理要求完整输入逐字节匹配，再见证并重建已支持的加头、修改／删除头及正文替换；涉及隐藏头索引的插入、信封修改或其他未验证操作拒绝。

收件方式变更（2026-12-05，R-077）：DMS 启动时若 `native_inbound` 与持久状态不同，只在旧代次已排空时采用新声明，即没有保留的接收记录、且 Postfix 队列为空（含重建容器时已证明为空的持久队列）。新声明必须使用从未用过的代次；旧原生状态先原样写入状态目录 `native-history/<旧代次>.json`（0600），再以新代次重新初始化收件绑定，邮箱状态不变。未排空、改配置却沿用代次或复用已归档代次时拒绝启动，Core 回滚并保留原部署，管理员排空后重试；归档后、写新状态前中断可同样重试。改为非直接收件后 25 端口仍经原生准入接收，按旧 MX 到达的邮件不会被永久拒收。移除 `native_inbound` 仍不支持。

私有 LMTP 监听核对 Postfix 对端 UID、唯一目标、单次随机意图及完整过滤副本。调用者增加的唯一前导本机 Received 不进入 Dovecot；由私有事实及独立随机 nonce 构造、持久保存的 Received 替换它，其他头顺序、折叠和正文不能忽略或改写。Sieve 若匹配这一条本机追踪头，会看到新的控制进程记录；归档原文及其他头保持其既定语义。所有处理文件在 `/var/mail-state/anas-control/delivery-proof/`，与 intake 原文一起纳入 DATA_PATH 恢复。

发送前持久保存开始状态；实际 Dovecot 逐目标结果和完成事实持久后才响应 Postfix。`processed` 只表示原生处理完成，可涵盖合法 Sieve 丢弃；`stored` 另需在目标箱找到唯一 GUID，其完整保存字节在仅处理固定 Dovecot 前缀和换行后与私有投递副本一致。封存 GUID、实际保存摘要及可信信封地址，读取时核对摘要；追踪头只定位候选。旧 stored／processed、队列号或日志不能代替新证明，无法核验时保持未知并保留原文。DATA 前明确拒绝且已持久记录的尝试可由原生队列重试；已开始 DATA 后没有可靠完成、连接丢失或持久化失败均不自动重复投递。原生250尝试结果已持久而completed尚未发布时，只修复完成事实，不再次发送DATA；准备intent之前容量失败留下的空目录或未发布临时文件可清理重试，发现任何已开始或意外文件保持未知。配额拒绝保留固定错误分类和原生状态码，不回显服务器原始响应。

暂存容量同时计入 intake 原文及证明文件，预算为已有 DMS 容量与四份 26 MiB 传输副本所需空间的较大值；这一最低暂存空间不增加邮箱硬配额。新原文预留空间不足、磁盘满或 fsync 失败不得确认，原文留在上游。只有源确认后，固定 release 接口才按持久清理意图释放冗余原文和三份私有内容；完整回执与 GUID／地址／摘要事实保留。完整Go原生过滤链、33个实际进程SIGKILL边界与并发重放、专用64KiB文件系统ENOSPC恢复已通过隔离验收；正式安装仍需使用最终源码重打包复验，不据此发布业务服务。

DMS 官方 pre-daemon Hook 追加固定 header_checks 追踪表，保留既有检查；常规原生投递仍执行过滤及硬配额。当前仅候选，云消费账本、源回执和管理核验尚未接线，不能把内部 HTTP 成功当成完整 R-052/R-058 通过。

交接回执以固定失败步骤及 SMTP 状态码区分临时拒绝、永久拒绝和 DATA 确认丢失，不回显服务器原始回复。Postfix 原文上限固定为 26 MiB，配合 25 MiB 输入上限留出传输头空间；仍执行每箱硬配额。

### 云取信客户端与账本候选

`ingress` 使用两种来源共用的 `anas.mail-source/v1` 固定 HTTPS 协议；来源 UUID/代次、受管域、TLS 和私有读信凭据均钉住，不接受来源返回的任意下载 URL。列举、原文及回执都有严格大小/字段限制；原文必须匹配 ETag、长度及已知摘要。禁止跳转及环境隐式代理，可在私有绑定显式设置现有出站代理。仅启用 HTTP/1，验证系统 CA 或明确附加 CA，不关闭证书校验。Cloudflare 管理 Token 不作为读信凭据。

v17 追加接收许可、逐封账本和分页进度三表，复用 PostgreSQL。许可绑定完整地址、AD 配置版本及不可变人员/箱；新许可要求已生效投影。关闭许可保存云确认的最后接受序号，旧积压继续进入原箱，超过边界拒绝，不重开旧许可。消费阶段为 download → native → ack → cleanup → complete，使用有期限的数据库租约；原文先以私有临时文件校验、fsync 和不覆盖发布，再进入 DMS。结果未知只回读；已在 DMS 最终处理但云回执丢失只补回执。原文/任务不依赖人员会话或新的 AD 查询。

云端确认后才持久进入 cleanup。固定 DMS `/v1/intake/{id}/release` 只移除该接收键的冗余原文，要求相同箱/摘要/最终状态及云确认声明，先保存清理意图；回执和真实邮箱内容保留。NAS 再删除自身冗余原文并结束任务。中断可重复清理，queued/unknown 及符号链接不能释放。恢复后的 ack 阶段再次核对当前 DMS；分页到末尾保留尾页起点，后续只重读尾页及新增项目；一致旧备份保留较早游标及逐项任务，云已交付标记本身不能跳过本地恢复。

上述为库及固定接口候选，尚未从 Hook/服务调度器或 Tutorial 启用；正式 Worker/R2、自管云协议、通知、保留/总配额和云路由许可同步仍待实现。受控 HTTPS/数据库与原生 DMS 测试分别记录，不能合称实际云完整验收。

### Worker/R2 候选实现

`cloudflare/worker.mjs` 新增与 Go 共用的协议实现和独立 Reader/Control 凭据。路由使用预期版本及操作 UUID 比较更新，关闭的许可不复活；容量预留与接受序号共用 R2 条件写，上传中的邮件持有接受时的原箱/人员。原文和控制记录持久后才列举；回执只接受匹配接收键、箱、摘要的 stored/processed。

显式总量计入 4 MiB 根记录及每封 4 KiB 元数据预留。已交付原文按 7 天留存或容量压力清理，最早接受的已交付副本优先，足够后停止；不清理未交付完整原文。清理以永久微小占位阻止迟到写入，压缩后的回执/占位继续计 2 KiB；跨对象释放容量有持久日志及 CAS 复核，不能重复减计。上传不完整也先占位后释放原文预算。具体输入和当前限制见 `modules/mail/cloudflare/README.md`。

R2 同一 key 每秒写入限制需要控制文档有界退避；邮件流已消费时不重新发送。单元已涵盖该协议/故障子集，真实 R2 性能、实际 SMTP、通知、Go 调度/部署与完整恢复仍待验，不能标启用。当前通知明确 unconfigured。

### 通知与定点取信候选

Worker 的独立通知组件使用可选 `NOTIFY_ORIGIN`/独立 `NOTIFY_TOKEN`，仅向固定 `/api/ingress/notify` 发送来源、代次、通知/消息/箱 UUID，不含正文、邮件头或人员凭据。HMAC-SHA256 覆盖秒级时间及完整 JSON，HTTP 验证 TLS、禁止重定向、5 秒超时；仅匹配的 200/202 持久接收回执可记 notified。初次、60 秒、300 秒最多三次，发送前先占用尝试；通知未配置、错误或耗尽不影响原文保管和拉取。配置变更按新绑定重置尝试。通知成功与原生交付分开，迟到失败不覆盖后来成功，通知不能回退 delivery。

Worker 和 VPS 的 5 秒时限覆盖响应头和回执正文。收到 200 或 202 后读取正文超时，来源记录 `timeout`，连接中断则记录 `unreachable`。两种情况均保留已收到的 HTTP 状态码，按既定计划重试。完整但无效的回执仍记为配置错误。第三次尝试已经登记却丢失发送结果时，后续扫描将该通知标为 `unknown` 并继续处理其他邮件。不会发送第四次，也不会据此标记邮件交付完成。

Go 增加来源/代次/独立密钥校验、±300 秒窗口、严格 4 KiB 请求及常量时间签名比较。v18 追加通知表：先持久幂等提示再返回 202/唤醒；重复同一通知不重开已处理提示，改箱或改正文的同 ID 拒绝。解析提示后通过认证来源的定点元数据接口读取，再按既有许可入逐封账本；提示本身不授予分箱或登录权限。来源已过留存窗口记 expired 告警，不把未找到邮件当完成。

### 来源配置与持续执行候选

新增 `ingress_sources`（最多八项公开 JSON）与敏感 `ingress_credentials`（按来源 UUID 索引的 Reader/Control/Notification/代理），凭据仅随原有私有身份文件进入 Go。来源须明确 active/draining、UUID/代次、Origin、域、容量及留存；同域不能配置两个 active，密钥不能跨角色/来源或与既有服务凭据共用。来源公开描述、嵌套 Cloudflare 绑定及按来源索引的私有凭据只接受精确字段名，不接受重复键、大小写变体或普通字段的显式 null；可选 Cloudflare 绑定对象仍可为 null。旧的含糊格式必须先核对并规范化，才能重新部署。旧源继续取信不等于云端切换完成，当前路由操作与回读协调仍待实现。

Go 准备固定 `/var/lib/anas-mail-ingress`，绑定 DATA_PATH/mail/ingress，并在 root 引导时将该目录设为 65532:65532/0700，随后沿现有流程降权。只为这个固定目录增加启动 CHOWN；运行进程无 Docker socket。Scratch 镜像复制 Go 构建镜像已有的系统 CA。配置来源后在在线 AD/IAM 初始化之前启动一分钟列举及独立逐项/通知任务恢复；公开通知仍随正常 HTTP 启动，失联不阻止拉取。通知与轮询共享接收键和账本。单封邮件的取信任务时限为 90 秒加按 32 KiB/s 计算的下载时间（25 MiB 约 15 分钟），任务租约再多 30 秒；下载原文不受来源请求 30 秒总时限约束，改为 30 秒没有收到数据即放弃，因此慢速链路也能取完大邮件。

VPS 中转只为通过认证的原文下载分块续期。每成功写入 64 KiB 后，下一块最多再等 60 秒，整个响应受同一封邮件的取信任务时限限制。其他 HTTPS 响应仍使用 60 秒写入时限。

源列举先快照接受序号和未完成上传边界，不能让分页跳过更早尚未发布的消息；固定占位或发布完成后再前进。NAS 保留尾页起点作增量读取；旧一致备份保留较早位置和待办，不按云已交付标记跳过。上述接线为候选，实际一分钟/新镜像完整启动、两云源、路由协调及 Tutorial 启用仍待验，readyz 保持未完成。

### 云路由操作与恢复候选（v19）

复用 PostgreSQL 保存来源已确认版本及 prepared/issued/confirmed 路由操作，历史请求改为 superseded 时仍保留识别迟到提交的依据。网络写入前持久化操作与旧版本；响应未知时只回读已登记操作。未知未来版本、倒退或缺失历史均停止，不把云当前版本当作自动覆盖许可。返回已知旧配置时如有未决请求，仍以新 CAS 操作封住该版本，避免旧请求晚到改变路由。

DMS 临时不可用、登录撤权或其他地址修改中，保留当前 AD 快照仍有效的已发布地址；新增地址等待精确 DMS 回读和当前目录配置。云关闭后保存原接收序号边界，旧积压仍投原箱，已关闭许可不能重开或拓宽。重新添加地址使用 AD 新 claim version；切回旧供应商用新的来源实例，旧实例继续排空。首次配置必须对应空来源，不自动认领已有未知云路由。

服务在 DMS 回读、AD 复核之后协调来源，云确认后再次核对 AD 才确认本地投影；相同路由最多一分钟复查一次，配置变化立即协调。旧源 draining 仍需 Control 凭据以撤下接受路由，保留 Reader 处理积压。候选尚待实际 PG/云全链路和恢复验收，Tutorial 尚不允许启用，不能视为 finance 已部署。


若云端清理尚未确认，新的本地接收任务还会核对当前目录投影中的完整地址和 claim version；撤下或 pending 的地址拒绝新增任务。已有任务继续执行，不受临时 AD 故障影响。云关闭已确认时，以永久关闭序号核验旧积压，保持原人员/箱。此保护不依赖人员登录状态。

### 收件运行状态候选

管理员 `GET /api/ingress` 使用持久钉住的管理员组与新鲜 AD 身份，在实际观测前后均检查授权。最多八个来源各在十二秒上下文内读取 PG 汇总及认证云 `/v1/status`；只返回本地最近成功取信、待办/错误数量、下一重试时间、过期提示、已确认路由版本，以及云已用/上限、保留天数、压力告警及通知配置。响应不包含凭据、任意原文 URL、邮件/人员标识或内部游标；数据库错误不直接回显。配置量与实际云容量/保留/通知不符显示 configuration-changed，认证与来源身份变更分别显示。未知云路由版本留下 source-state-unrecognized，不把成功读取容量当作路由已确认。

配置页读取上述状态时另设十秒浏览器期限；超时或网络错误清除旧状态卡片、显示读取失败并允许管理员重试。该期限不改变后台来源任务，也不将超时判作来源已停用或邮件丢失。

本地摘要分别返回最近实际轮询开始 `last_attempt`、最近成功取信 `last_poll`、合并轮询退避与限流截止后的 `next_poll`、持久化的 429 等待截止 `retry_after`、连续失败次数 `failure_count`，以及未完成邮件任务各自的最早 `next_attempt`。`last_interval_seconds` 取最近两次实际轮询开始时间之差；不足两次时为 null，不能称为邮件投递延迟。`error_counts` 汇总未完成邮件任务的固定安全错误类别，不含地址、邮件标识、队列 ID 或上游错误原文；轮询与路由错误也只返回受限类别，其他值归为 `unknown-error`。

路由摘要 `route_error` 保留 Cloudflare 同步产生的固定错误码，包括服务不可达、限流、等待目标验证和规则冲突。管理页在路由一栏解释这些错误，即使尚未读到路由版本，也显示已知的失败原因。存储的任意文本仍归为 `unknown-error`。

配置检查区分来源连接失败、响应无法读取和来源限流。已认证的云端状态显示暂存受限，或收件地址与 Cloudflare 规则冲突时，即使曾有成功投递，入站也不能显示就绪。自管 VPS 直收还要核对配置的 SMTP 主机。核验时分别提示 MX 记录集变化与已验证目标地址变化，无法解析时保持未知。安装前拒绝转发域与收件域相同的配置。

单封邮件无法确认投递目标时，轮询将原文留在来源端，不下载、不确认。管理员可从轮询状态和故障历史看到 `source-binding-unconfirmed`。其他目标明确的邮件仍可入箱。持久化游标停在受影响的页，每轮先复核该页，再向后检查，每轮最多十页，向后扫描的位置仅保存在内存。目标绑定可验证后，按原有去重机制补取并投递。来源身份异常或记录格式损坏仍会使整页检查失败。

状态卡片显示云端实际 `cloud.delivered_days`，不使用草稿保留天数代替；即使与配置不同也展示实际观测值并保留 `configuration-changed`。来源限流、项目不存在和副本过期分别显示 `rate-limited`、`source-missing`、`source-expired`，云端状态不可用时保留同次读取的本地任务和重试信息。时间、计数与错误分类采用八语言具名文案；缺失、无效或无证据的值显示未知，空错误分类集合只表示未观察到任务错误。没有轮询退避记录不代表已经送达，记录的重试时间不保证执行或交付。前端也只映射已知错误分类，不直接显示未知字符串。

Tutorial 增加八语言运行状态卡片及手动刷新；未绑定、不可用、已观测和未知账号额度分开显示。通知 configured 仅说明配置存在，不能当 NAS 接收或 DMS 交付成功。当前 `public_ready` 仍为 false，状态读取与保存草稿不启用服务。云路由写入后的独立回读必须仍匹配精确操作/版本/指纹，陈旧回读保持未确认。真实 PG/两云与公开完整收发验收按配对计划继续执行。

### 来源故障与恢复历史候选（v31）

v31 只追加 `mail.ingress_observation`，前 30 个迁移原文和校验值不变。记录按来源 UUID、代际、内部观察对象和操作阶段保留故障段；对象分为状态检查、轮询、邮件任务和通知提示。相同未恢复故障累计实际观察次数，保存首次/最近观察时间、最近操作开始时间，以及已观测的最晚限流截止；成功后只登记对应阶段的恢复时间，不删除记录。次数单位分别为检查、尝试和持久限流截止延长，不能相加解释为收信量或 HTTP 请求总数。查询不公开内部对象键、邮件/通知/邮箱/队列标识、原文、任意错误原文或凭据。

任务、轮询、通知的故障写入与原租约/CAS 状态更新处于同一事务。过期租约或被拒绝的状态更新不能写入或清除历史。旧代际的真实观察可保留在该代际中，但不能计入或关闭另一代际的故障。下载完成、原生交付确认、来源 ACK 确认和本地清理确认各自只关闭同一对象、同一阶段且早于本次操作开始的故障；`native→native` 或 `ack→ack` 不代表阶段恢复，排队及 ACK 未知仍维持原保护。历史事务失败会回滚该本地状态更新，后续继续以原确定性键核对既有 DMS 回执及幂等 ACK，不开辟重新导入或跳过 ACK 的路径。

正常原生交付尚未完成时，DMS 使用独立的 `ErrIntakePending` 契约，HTTP 保持 503，仅精确的 `intake-pending` 可被 Client 解释为已知非终态。该判断要求同一次仍活动的原生调用，或与原 queue/token/source 严格一致的持久投递意图、原文及过滤/ready 证明；重启后仅有 started 标记不能恢复一次发送权限。Consumer 核对原任务身份和租约后保留原 native 阶段与退避，不把正常等待新记成故障，不提前 ACK，也不重新提交 DATA。已有真实故障不会被这次非终态观察清除；拒收、配额、损坏、I/O 及无法判定的状态仍按原错误契约处理。最终确认 `stored` 或 `processed` 后才进入原 ACK 流程。

状态检查的故障保留实际请求开始时间；并发或迟到的成功不能关闭其开始之后才观察到的故障。迟到错误仍作为已经发生的观察保存，后续真正开始并成功的同类检查才能确认恢复。状态读取完成原有四秒观测及规则读取后，另用最多三秒的独立上下文保存诊断和读取历史汇总，不补发来源请求。记录失败以 `history_recording_check=unavailable` 单独报告，不丢弃已观察到的 Local/Cloud。命中已有本地 429 截止显示 `local-retry-wait`，不再计为一次远端拒绝。原一分钟轮询、退避、持久 Retry-After 与唤醒门禁不变。

`GET /api/ingress` 另给出公开来源 `generation`、当前代际的 `history` 汇总、`history_check`、`history_recording_check`。本地 `notice_error_counts` 汇总未接受的通知提示错误，包括仍待重试的 404 和已过期的 410；它不混入邮件任务 `error_counts`，更不把提示接受当原生投递。新增 `GET /api/ingress/history` 只查询本地持久记录，前后两次检查同一新鲜管理员身份。可选参数只有 `source_id`、`generation`、`before` 和 `limit`；每项只允许一个非空值，generation 须配 source_id，默认 25 条、最多 100 条，before 为十进制字符串键游标。来源/代际过滤明确保留旧代际查询；未指定时可查看本数据库历史来源。返回的 `next_before` 用于更早分页，查询不会轮询、claim、发送通知或写来源。页面按需读取每页 25 条，原当前状态卡片与历史分区独立。

HTTP 404 保持 `source-missing`，普通 410 保持 `source-copy-expired` 且清理原因未知。精确原因使用独立于原 26 个安全错误类别的 `reason`：仅 `retention-window-elapsed`、`capacity-pressure` 或 `unknown`。其中容量压力只指该受管来源自身为新接收腾出已确认副本空间，不代表云提供商的套餐额度判断。来源在第一次已交付对象清理意图持久化时固定原因和决策时间；重试及重启沿用原决定，不从对象缺失或当前压力反推。认证 metadata/raw 的 410 可返回严格八字段 `anas.mail-source-error/v1`，绑定 source_id、generation、message_id、mailbox_id、error、reason 和 occurred_at。客户端要求路径、目标及来源身份完全一致，限制响应大小和字段，并校验时间；已知邮件的决定时间不得早于接收或已确认交付。ACK 路径不解释这类诊断，也不改变确认顺序；旧占位或旧回执没有决策时返回 unknown/null。

历史不补造迁移前记录，也不补写本数据库快照之外的事件，响应明确 `pre_migration_history_unknown=true`。持久性只适用于已成功保存且仍在当前恢复集合中的事实；不能宣称所有离线或灾难恢复窗口都有永久完整历史。没有恢复记录表示尚无对应后续恢复观察，不等于来源当前必然故障；历史恢复也不证明公网送达、无限保管或自动购买额度。T106 的三个原始真实 PostgreSQL 组件已在独立 R10 环境通过，包括冻结 schema31 的 30→31 迁移；首次夹具失败仍保留，修复后比较全部45张旧表及原迁移记录。R11 的 T108 已实际执行首次原生捕获并通过，随后 prepare 因干净认证场景出现一条 `native-queued` 故障历史而失败；后续来源故障/自然恢复、管理员 API/UI 和正常冷备份恢复阶段均未执行。T117 针对此契约完成 5 个顶层、59 个子例的增量本地验证，并保留同一跨 Adapter/HTTP/Client/Consumer 测试在旧生产代码上的失败；此前夹具失败也保留。修复后的 schema31 ELF 与官方包已正常重建，T108 原断言和完整时间预算未改，完整实机重试仍待执行，R054 仍未完整通过。

### Cloudflare 逐地址规则客户端候选

Email Routing 子域需 literal 逐地址规则，根域 catch-all 不能代替 `mail-poc.bengbu.cc.cd` 的公开规则。新增规则客户端固定 Cloudflare HTTPS API、zone 与 Worker，复用来源的证书验证和明确代理，使用独立 API Token；接口限于读取/建立逐地址 Worker 规则及核对后删除己方规则，不提供 DNS、Worker 部署或计费动作。规则名绑定来源 UUID、代次和完整地址摘要；删除前按 ID 独立读取并比对完整己方配置，外部或漂移规则拒绝。失去提交回执保持未知，不自动盲目重试。

列表分页最大 50 条/页，完整计数与唯一 ID 必须吻合；提供商当前 matcher 地址最长 90 字符。限制与独立权限不替代每地址持久操作和回读协调，该客户端尚未从服务或 Tutorial 启用，也未将当前管理 Token 交给 NAS。Cloudflare API 未承诺跨多个规则的事务；不能宣称对任意外部管理员并发改写具有原子排他。按 R-040/R-048 继续实现受管操作和漂移恢复。


v20 候选为 Cloudflare 每地址保存提供商规则 ID/配置摘要和持久操作。登记要求已知源版本/指纹一致，请求前保存 issued 与时间；两分钟租约排他。撤下地址会取消未发请求并保留已发请求历史，迟到结果仅用于核对配置及后续清理，不能重新授予 Worker 接收许可。该账本尚待实际 PG 和公开规则协调验收，未启用。


公开规则接线候选新增 `ingress_sources` 项的可选 `cloudflare: {zone_id, worker}`，对应敏感 `ingress_credentials` 的独立 `routing` Token，限 Worker/R2 来源；只进入 Go，与 Reader/Control/Notification 及内部服务凭据均不能共用。Worker 缺少公开规则绑定时不确认新的邮箱投影，已有取信任务仍运行。VPS 直接收件不依赖 Cloudflare，在来源地址路由核验后可继续协调；公网 MX、TCP 25 和真实投递仍需另行验证。涉及缺少受管公开规则的来源切换仍失败关闭，不自动撤销旧来源。仅提供规则权限不等于已经允许 DNS、Worker/R2 部署或新订阅。

协调按已确认源许可登记每地址意图，创建与删除均先保存 issued，再调用固定 API 和独立回读；不因丢失回执重复赋予邮箱身份。公开 API 当前以 409/2014 拒绝重复同地址规则，未知创建先回读精确己方对象，缺失后按同地址重试；外部规则或漂移阻断，不覆盖。原源许可已永久关闭时可取消尚未观察到的旧创建，迟到配置仍凭 issued 历史识别并清理。相同配置成功缓存至多一分钟、失败五秒退避，命中不顺延起点；重启必做独立回读。当前为候选，真实 PG/公开链路、来源切换预检及 Tutorial 启用仍待验收。


真实 Cloudflare 规则 API 的分页以必需的 total_count、per_page 和 page/count 核验，不能要求响应存在 total_pages；若提供该可选字段，仍校验其一致性。固定每页 50、最多 5,000 条，跨页总数变化、遗漏、重复 ID 或计数漂移均拒绝，不据不完整列表推断可用地址。真实合同测试 mail-cloudflare-rules-e2e.mjs 使用随机拒收 Worker/地址，管理凭据留本机；独立核对其他规则并清理，不能代替邮件投递验收。


云来源绑定新增 `ingress_capacity_bytes`：显式的全部云暂存容量预算，默认 0 只允许未绑定来源。Hook 的 validate/render/restore 以及 Go 启动均核验 active 与 draining 来源的 capacity_bytes 总和不超过预算，不按离线来源的未知已用量释放预留；finance 初始化仍为总计 2 GiB。此检查不自动购买、删除邮件或调整提供商容量。配置缩减/删除旧来源的持久生命周期门禁、来源切换及云端容量变更回读仍待实现，不能把静态预算检查当完整启用/切换通过。Tutorial 草稿的 cloud_bytes 不直接改此运行绑定，仍等待核验启用流程。


消费者将本地暂存目录权限、创建/同步及本地副本冲突记为 local-staging-unavailable，与认证、云端不可达和云原文变化分开；仍要求 0700 目录、0600 原文和摘要核验，不自动覆盖损坏的已发布副本。本地故障保留任务及云原文，按原账本重试。

已应用投影的快速核验也区分来源故障：未知云版本、来源身份改变或公开规则漂移会撤下当前邮箱的本地登录/发件授权，推进授权代次并持久登记下游撤权；保留地址及历史邮件归属。普通来源连接超时不撤销既有本地邮箱访问。来源精确核验恢复后只能签发新代次授权，旧授权不复活。这项候选修复不等于完整 ANAS 备份恢复已经验收。

v21 在既有 ingress_route_state 保存公开来源身份摘要与容量预留，Go 在消费/授权初始化前事务核对整个来源集合。所有持久来源（含旧绑定、poll 和通知）都须明确配置；遗漏、缩小已预留容量、改变原点/提供商/Cloudflare 目标或复用代次均拒绝启动。active 与 draining 共同占用总预算，并发启动串行登记，失败回滚，不改云修订或邮件。旧 v20 行初始未绑定，由显式匹配来源配置补登记；不是自动采纳云路由。当前尚无独立排空后退休/缩容接口，因而拒绝这些变化；实际云容量匹配、切换前置核验和 Tutorial 启用仍须另外完成。

地址移交准备/历史候选：共用目录库可只准备目标 pending 非登录主箱，保留原地址占用并保持重试 ID；未占用地址不能开始建号。目录只读器按既有多值 anasMailOwnershipHistory 读取 anas.mail-address-transfer/v1 记录，严格拒绝未知/重复字段及归属歧义；最多 64 条/总 64 KiB、单条 4 KiB。投影仅保存与当前地址/owner/箱一致的规范记录，空记录省略，保留旧 v1 摘要；公开邮箱列表不输出归属历史。记录本身不授予地址，未知证明仍拒绝跨箱占用；已知证明的持久登记/内部消费见下节。旧许可及供应商事实的生产协调、管理员确认 API 和完整恢复仍待完成，不能用这些准备接口表示 R-068 完成。


## 地址移交撤下证明候选

v22 的 `address_transfer.sql` 和 `RecordAddressWithdrawal` 仅登记可信协调方核验的撤下事实：旧 claim/箱版本、授权代次、全部预留来源与关闭边界、剩余默认公开规则及已完成撤权。相同意图重试返回原证明；缺失、漂移或未完成操作拒绝。Cloudflare→VPS 转发规则只要仍在准备、创建或删除过程中，也会阻止生成移交证明；已取消或确认删除的规则不阻止。剩余默认地址可使用已确认的 Cloudflare→VPS 规则作为证据，规则 ID、指纹和仍开放的原邮箱绑定必须一致。记录不移动地址、不创建新人员；地址证明外键只有在证明已由确定目标消费后才可关联。`StageMailbox` 已增加内部消费路径，只允许精确已知证明把 retained、非默认旧址分配给确定的准备主箱；证明消费、地址外键及 pending 投影同一事务提交，并按稳定顺序锁两个人员。未知记录仍拒绝，原箱稳定键和来源已接受目标保持。当前没有生产证明协调调用者或管理员移交入口；真实 AD、下游及完整恢复继续按根计划验收。


云端已接受邮件的本机 SMTP 导入使用空反向路径 `MAIL FROM:<>`。原始 EnvelopeFrom 仍保存为不可变元数据，原始 RFC 5322 字节及可见 From/Reply-To 不改写；本机垃圾过滤、Sieve 和配额仍执行。该本地传输不代表原发件人再次发送，原生拒收不得把含历史内容的 DSN/MDN 自动发到可能已经移交的地址；遵循 [RFC 5429](https://www.rfc-editor.org/rfc/rfc5429.html#section-2.2.1) 的空反向路径规则。原生 Sieve 的 envelope-from 因此是本地空值；原始信封供受信来源审计使用。已认证用户的对外发信路径保持当前有效发件人。170 隔离实机复现修复前误投；171—172 已通过修复后的真实拒收隔离及 MIME/附件、Sieve、硬配额、Consumer/PG/DMS/Roundcube 回归。目录/IAM/云来源仍是受控依赖，不代表完整管理员移交、真实云 SMTP 或一致恢复通过；固定基线及证据见根计划。

真实 SMTP 来源验证另用 `test-env/scripts/mail-cloudflare-smtp-e2e.mjs`：部署未修改的正式 Worker，由已授权的 Resend/eusend 一次 SMTP 信封投向主地址、别名和附加箱；finance 的正式 Go 来源客户端延迟取信，核对可信目标及 MIME/附件。它不伪造 EmailEvent 或 DMS 回执；未接 PG/原生投递时，读取保持未交付。运行前显式提供私有凭据与编译制品，管理 Token 留本机；结束仅清理本轮隔离资源与临时绑定，记录源码/制品摘要及无关规则比较。实际结果归根邮件计划，不从测试代码存在推断通过。

来源 HTTP 客户端的空闲连接保留 30 秒，短于正常 60 秒轮询间隔，避免下一轮复用可能被 NAS NAT 静默回收的连接；不会中断活动请求或放宽 TLS、响应头/正文及来源身份校验。真实 SMTP 测试的只读列举允许在总期限内对 unavailable 重试并记录实际延迟，身份或认证错误仍立即失败。foreign 可见地址与 main/Bcc 两种测试结果分别保存，后者不能替代伪造外域头的完整验收。


## 来源切换前检查候选

Worker 到 Cloudflare 转发 VPS、转发 VPS 到新 Worker，以及转发 VPS 到另一个 Cloudflare 转发 VPS，均通过逐地址的显式来源切换请求推进。每个目标本地路由、目的地、新公开规则建立、旧公开规则关闭、公开路径核验和旧本地路由关闭都有独立步骤与当前授权。公开规则原地交接：Cloudflare 同一地址只允许一条规则，所以 target-public 不新建规则，而是用一次更新（PUT）把旧来源已登记且未变的那条规则（ID 与指纹一致）改写成目标来源的规则，规则 ID 不变；其他同地址规则仍视为冲突，旧规则已不存在时才新建。close-old-public 读到该 ID 已是目标来源已确认的规则时，只清除旧来源的登记，不再删除规则。因此该地址始终有专属规则，不会落到域名兜底规则（catch-all，可能是丢弃）。更新结果未知时与未知创建一样按原操作只读核对，不重复发送。schema44 把转发规则的 Cloudflare 规则 ID 唯一约束从全局改为按来源唯一，交接期间新旧来源可同时登记同一规则 ID。升级前已按旧顺序（先删后建）推进的地址按记录的原因继续旧顺序直到完成；目标就绪或一次预检成功不会自动执行下一步。目标待验证时保留仍开放且有效的旧收信范围，已关闭的原 claim 不会重新打开。目的地缓存不证明公开规则存在；规则禁用或漂移、未知创建及已登记规则缺失均阻止相应推进。未知删除只读核对原操作的原规则 ID，不重复删除；任何原观察都不能延长旧许可。缺少受管公开规则或真实公网证明的切换保持阻断。正常后台只维护已确认范围；真实服务、中断恢复与邮件投递仍须独立验收，不保证无中断切换。

同域 active 与 draining 并存时，普通协调器在首次运行和重启后只维护已确认仍开放且归属、claim 与来源门禁仍有效的范围；不会自动调用目标 CheckReady 或 Prepare，也不会因这些模式配置撤下旧入口或发布待切换的新规则。容量、留存、通知、内部许可及公开规则的只读核验只是相应显式步骤所需的当前事实，不能代替该步骤的独立授权；压力、满额、不可达、未纳管规则或漂移仍阻止需要这些前置的推进。目标本地路由与目的地准备、旧公开规则关闭、新公开规则建立和后续验证各自遵循原请求、步骤与版本。失败或未知结果不自动继续；未知结果的恢复先只读核对原操作的原对象，读取成功不会重放写入、延长旧许可或复活已关闭的 claim。旧来源继续按已接受的原目标取信。

上述只读核验和普通维护不构成实际 SMTP 写入 canary、正式 Tutorial 逐地址切换执行链、安全退休/缩容或两云完整故障验收的通过证据；这些真实运行与恢复边界仍须按各自案例验收。观察后失联仍可能中断投递，不承诺原子切换。旧来源的持久容量预留继续保留，不因预检或空列表释放。

管理员配置页的 VPS 直收草稿可接入**已运行**的云中转：保存域、来源 HTTPS 地址、通知地址和明确限额后，使用操作 ID、来源 ID、代次和相互独立的读取/控制/通知令牌，分别检查来源并保存配置。服务在每次请求前后验证管理员，宿主按工作区授权、审计并锁定事务，再核对域、容量和通知挑战；令牌不进入草稿或浏览器存储，输入发送后立即清空。操作 ID 应保留以恢复未知结果。该入口不安装 VPS、不配置公网路由，成功仅表示配置已保存；Cloudflare→VPS、真实通知和收发仍需独立实现及验收。

VPS 候选程序提供 `cloudrelay preflight PRIVATE_CONFIG_PATH`：使用同一私有配置读取与证书检查，输出无秘密的 JSON 检查项，包括当前本机 HTTPS/SMTP 端口是否可绑定、数据目录是否被占用、当前可用磁盘与计划容量的比较、证书域名/有效期及系统信任链。检查会短暂绑定端口但不写文件或访问外网；存在的数据目录一律显示占用，须由初始化恢复流程另行核验。磁盘、端口检查只是瞬时观察，不预留资源；无 SMTP 配置、系统权限不足和端口被占用不得视作公网可达，外部防火墙、MX、通知、实际邮件投递始终显示未知或需另测。预检命令以结构化状态表达失败，进程正常退出不表示检查通过或服务已安装。

`cloudrelay prepare-install PRIVATE_CONFIG_PATH` 将本机预检与既有封存初始化连接起来：新来源要求证书通过系统信任、明确配置 SMTP、当前磁盘余量足够且两端口可绑定；随后按同一配置快照初始化。已有目录只通过封存身份和存储核验才能作为重试，运行中占用端口不阻止读取既有状态。末尾重新读取配置；初始化后的配置漂移或操作失败返回结果未知，需要保留配置与目录检查恢复，不得盲目重建。此命令尚不安装或启动服务，也不证明域名、公网连通性、Webhook 或实际投递。

VPS systemd 单元候选使用 `DynamicUser`、私有 `StateDirectory` 和 systemd `LoadCredential`，仅授予绑定低端口所需的 `CAP_NET_BIND_SERVICE`。`run-systemd` 在同一进程中读取受限凭据、验证来源目录必须为状态目录下 `data/source`，检查后初始化并运行，避免准备与运行使用不同配置；数据目录不接受符号链接。配置由 systemd 从 `/etc/anas-mail-relay/runtime.json` 提供，服务启动状态仍不能证明公网收信或投递。`LoadCredential` 需要 systemd 247 及以上，例如 Ubuntu 20.04 的 systemd 245 不支持，该单元无法在其上运行；当前安装前检查不识别这一点，失败只在启动服务时出现。受限自动安装候选可发布该单元；证书续期、凭据轮换、真实主机安装与完整恢复仍需实现和验收。

`run-systemd` 使用独立的只读凭据读取器，固定打开凭据目录中的 `runtime.json`，并在初始化前后通过同一个已打开目录重新核验配置。目录路径逐级拒绝符号链接及其他身份可写的父目录；凭据必须位于只读 tmpfs/ramfs，文件必须是单链接普通文件。读取器支持服务 UID 持有的文件 `0400` / 目录 `0500`，以及 systemd 保留 root 所有权的文件 `0440` / 目录 `0550`；后一种权限中的组位是 ACL 掩码，实际 ACL 必须只允许 root 与当前服务 UID 读取，不能增加其他用户或组权限。普通 `PRIVATE_CONFIG_PATH` 仍要求当前用户持有的私有文件，不因兼容 systemd 而接受普通组可读配置。

`cloudrelay publish-systemd PRIVATE_CONFIG_PATH` 是受限文件发布候选，要求 root 持有的私有输入，固定发布当前程序、内嵌 systemd 单元和私有配置；输入的来源目录必须是 `/var/lib/anas-mail-relay/data/source`。首次发布前检查同名状态目录、常见 systemd 单元及覆盖目录；以控制令牌计算的绑定摘要固定配置、程序及单元，私有记录不含凭据。使用独占写入、同步和不覆盖重命名；相同输入可重复核验，完整暂存可续行，损坏或未知暂存停止并保留供检查，不自动覆盖。此命令不执行 daemon-reload、启用或启动服务，不代表完成安装；systemd 管理器内存态、所有覆盖来源、证书信任、端口和公网收发仍须在后续安装步骤重新核验。程序升级、配置或证书轮换也尚不受支持。

`cloudrelay inspect-systemd PRIVATE_CONFIG_PATH` 只读检查已发布材料和当前 systemd 单元：持发布锁核对私有绑定、配置、程序、固定单元和覆盖目录，再检查管理器的单元路径、动态用户及运行状态。运行中的服务还需在 Linux `/proc` 核验非 root 进程及程序摘要，并以证书验证的回环 HTTPS 和读取令牌核对来源身份、容量及保留期，前后确认进程未变化；不支持的监听地址或任何不确定结果返回未知。`active-local-verified` 仅表示本机来源响应经核对，不证明公网 SMTP、路由、通知、空间充足或实际入箱。该命令不会重载、启用或启动服务。

`cloudrelay activate-systemd PRIVATE_CONFIG_PATH` 是受限启用候选：以发布锁核验绑定和材料、重载并核对 systemd 单元归属，检查新来源目录不存在、证书信任、磁盘和端口后记录持久意图，再分别启用并启动固定单元。启用或启动回执丢失时只按实际状态确认；无法确认或来源目录已出现时停止，不能盲目重发。重复调用在服务已运行时检查动态用户、程序和受认证本机来源；已发启动意图但服务已停止时返回未知，不自动覆盖管理员的停止操作。`active-local-verified` 不证明公网路由、Webhook 或投递。此入口仅供 root 本机执行，受限 SSH 助手可代为调用；部分故障仍需人工恢复，证书/凭据轮换与升级尚未实现。

VPS 远程安装候选增加固定 `cloudrelay bootstrap` 入口：仅 root 可执行，从标准输入接收受限 JSON，只允许发布、启用或检查固定服务，不接受可执行文件、命令或文件路径。配置规范化后暂存于 `/run` 的 root 私有目录，正常结束即删除；进程异常中断可能留下该私有临时目录，需按运维流程核验清理。SSH 客户端仅使用专用私钥与预先核对的主机公钥，握手只协商该公钥的算法（RSA 为 rsa-sha2-512/256），因此主机同时持有 ECDSA、RSA 等其他主机密钥时仍出示所固定的那把；命令固定为 `sudo -n /usr/local/libexec/anas-mail-relay-bootstrap/cloudrelay bootstrap`，不使用 SSH agent 或交互式认证；配置通过 SSH 标准输入发送，错误或连接中断不自动重试。VPS 须先由管理员安装固定助手，并为该部署账号配置强制命令与仅允许此精确 sudo 命令的规则；受限账号安装入口见下文；实际远程主机及完整安装仍待验收。程序使用项目已有 `golang.org/x/crypto/ssh`，没有新增第三方依赖。

VPS 发布的配置、程序和单元分别记录持久意图和完成标记：完成后文件或程序目录被删除时，旧操作拒绝重建；只有未完成且暂存文件完整匹配时才能续行。意图已写但目标和暂存均缺失、部分暂存或标记损坏时保留未知，需运维核验；不从已存在的文件推断整个安装完成。启动检查也要求三项完成标记齐全。

VPS 自动配置候选在独占的私有操作目录中一次生成来源 ID、代次以及相互独立的读取、控制和可选通知令牌，并将运行配置（含 TLS 私钥）保存在 0600 文件；SSH 私钥不写入该记录，只绑定客户端公钥指纹及 SSH 主机公钥指纹。相同输入可重开并复用，配置、主机或公钥变化拒绝，记录缺失或损坏不再生成另一组密钥。SSH 发布与启用调用分别要求授权、远程动作前审计，以及握手后命令执行前再次授权；响应后撤权不得记录完成。只在确认发布后允许启用，网络失败不会自动重发；明确重试沿用相同凭据和远端不覆盖规则。调用方仍须持工作区锁、核对受管域与来源容量，并完成实际管理员身份验证、Secret 事务与页面接线；该候选不等于远程服务安装或公网收发已通过。

VPS 自动来源交接候选将确认发布、启用后的生成凭据接到既有来源准备和工作区配置／Secret 事务。准备和提交均要求重新授权，并检查发布、启用意图与完成标记；来源仍须通过受限 HTTPS 读取、控制及通知挑战核验。配置提交沿用现有来源快照、排空及防止旧操作恢复已删除来源的保护。测试中的 SSH 结果为受控替身；此调用不启用公网路由。


管理员配置页候选为 VPS 直收提供 `publish`、`activate`、`prepare`、`commit` 四步；先保存来源地址与限额，预先安装受限助手并独立核验 SSH 主机公钥，提供来源域的受信任证书。请求使用服务身份及当前管理员会话，宿主重读受管域和来源快照，并在远程动作前持久绑定配置；提交意图出现后禁止旧操作再次启动远端。SSH 私钥仅用于请求，页面提交后清空；TLS 私钥会保存在宿主 0600 私有操作记录中以恢复相同操作，不写入配置草稿或响应。SSH 和 TLS 私钥每步需重新输入。Mail 容器使用 Samba DC 的 DNS 解析来源地址；默认 AD DNS 域即邮件域，该区域对不存在的名称直接返回不存在、不向外转发，因此 VPS 主机名若位于邮件域下（如 `mx.<邮件域>`），须先在内部 AD DNS 中添加同名 A 记录，否则取信失败。安装把 VPS 的 SMTP 主机名记入来源的公网入口，入站验证据此核对邮件域 MX 指向该主机；经 Cloudflare 转发的 VPS 来源因安装尚不收集观察令牌，暂不能完成公网核验。成功仅确认当前步骤，不代表公网 MX、Webhook、路由或真实收发已通过；受限助手的安装、权限、凭据恢复及完整验收仍待完成。


`cloudrelay publish-bootstrap` 仅供 root 调用；可信 `/usr/local` 下缺少标准 `libexec` 目录时会创建并校验它，拒绝符号链接、不安全权限及不可遍历目录，将当前可执行文件发布到 `/usr/local/libexec/anas-mail-relay-bootstrap/cloudrelay`；应先独立核对制品摘要。`/etc/anas-mail-relay-bootstrap` 中的私有持久绑定固定程序摘要，并记录目录与文件的意图/完成状态。相同程序可重试核验；已有目标、内容变化、已完成文件或目录缺失、未完成的目录创建及损坏暂存均停止，不接管或重建。文件使用独占暂存及同步，完整暂存可续行。该命令不建立 SSH 用户、公钥和 sudo 规则、不启动邮件服务，也不代表自动安装完成；操作记录备份、升级及凭据轮换仍需补齐。


`cloudrelay bootstrap-access-plan PUBLIC_KEY_FILE` 只读生成固定账户、公钥强制命令和 sudoers 材料；公钥必须为 root 持有、不可被组或其他用户写入的普通文件，只接受一个无自带选项的 Ed25519 公钥，去除注释并拒绝额外密钥。`bootstrap-sshd-check REMOTE_IP REMOTE_HOST LOCAL_IP LOCAL_PORT` 以受限环境执行 `sshd -T -C`，检查该具体连接条件的认证方式、密钥来源、强制命令和 Ed25519 支持。检查通过仅描述该上下文，不证明其他来源地址的 Match 规则、sudo 授权、账号、后续配置变化或服务安装安全；两个命令均不创建账号或修改 SSH/sudo。


通知接收端按版本校验完整签名正文：兼容 v1 的六个字段，v2 则恰好多一个规范化 `endpoint` 字段；拒绝重复字段、大小写变体、缺失字段和尾随对象。格式错误不会登记通知或唤醒取信。签名通过仍只代表通知已登记，不表示原文已投递；v1 不产生 v2 的目标绑定证明。


`cloudrelay bootstrap-sudo-check` 只读检查固定 `anasmaildeploy` 账号当前的 sudo 生效列表，要求恰好只有一条以 root 运行固定助手命令的免密授权；额外条目、命令、运行用户或组及其他选项均拒绝。该检查依赖 sudo 的 C 语言长列表格式，支持条目不显示来源或显示固定规则文件 `/etc/sudoers.d/anas-mail-relay-bootstrap`，其他未知格式失败关闭。它不创建账号或安装规则，不固定后续策略，不验证其他 SSH 连接条件，该检查已被受限账号安装入口调用。


`cloudrelay bootstrap-install-access PUBLIC_KEY_FILE REMOTE_IP REMOTE_HOST LOCAL_IP LOCAL_PORT` 为 root 显式执行的受限账号安装候选。先独立核对程序摘要和 SSH 主机公钥，公钥文件及其每级父目录必须由 root 持有、不得被组或其他用户写入且不能经符号链接；连接参数必须对应 SSH 服务端看到的具体连接。程序发布固定助手，创建锁定密码的 `anasmaildeploy` 专用系统账号和 root 持有的主目录、公钥及固定 sudo 规则；核验指定 SSH 上下文启用 PAM 与 StrictModes，并在开放公钥前后检查 sudo 实际权限。公钥携带强制命令与 `restrict`，账号不得有附加组。若已安装后检测到 sudo 或 SSH 策略漂移，命令报告失败但不会自动撤销已发布公钥，须由管理员停止使用并处理；重复执行只核对原绑定；已有外来资源、不同公钥或已完成文件缺失会停止。创建账号回执丢失后，只可核验匹配该操作绑定的账号；目录创建意图存在但结果不明确时保留未知，由管理员核验恢复，不自动接管。`.hushlogin` 由 root 持有，但某些 PAM 配置仍可能输出额外内容；必须通过实际受限 SSH 连接检查协议，成功信息只表示账号材料安装，不代表远程邮件服务或收发已就绪。该命令不修改 sshd 配置、启动邮件服务或变更 DNS；当前账户安装、实际 PAM、跨机操作和恢复尚未完成一期验收。


VPS 服务发布同样会在验证输入后准备可信 `/usr/local/libexec`；不会修改已有目录权限，也不会覆盖同名程序。

通用 `cloudrelay preflight` 按给定来源目录的现有父目录检查；systemd 首次安装前，该父目录由服务启动创建，通用检查可能显示目录失败。`activate-systemd` 使用独立的固定状态目录冲突、磁盘、端口和证书检查；不能把通用预检目录结果当成 systemd 已就绪，配置引导仍需将两者区分。

VPS 中转的私有运行配置候选可选 `forward_domain`，用于 Cloudflare 转发至独立投递子域。它为每个公开地址的来源、代次、邮箱和地址版本确定一个独立 SMTP 投递目标；目标是路由标识，不是认证凭据。SMTP 只接收当前目标，保存时在同一锁内核验当前绑定并记录公开地址与原归属；目标在 DATA 完成前撤销或移交则临时拒绝，不转给新归属。已接受邮件重启及重试仍保持原绑定；历史目标碰撞、投递域变化或损坏账本失败关闭。旧配置不含该字段时仍为直接收件。此为中转接收候选，目标和规则协调现已接入服务调用，但管理员引导和真实验证信访问尚未验收，不能启用或视为实际公网收件成功。

Cloudflare 转发规则的底层客户端候选使用与区域规则令牌分离的账号目标令牌，只按已记录的目标 ID 查询，并核对精确投递地址及提供商验证时间后才允许创建规则；外来目标、未经验证或含糊响应均拒绝。删除前重新读取并比较完整规则，写入回执丢失视为结果未知。候选支持向账号创建精确投递目标，调用此创建接口需要目标编辑权限；创建返回 ID 不代表验证完成，调用方须先记录已发起意图并检查目标是否已存在，回执未知时不能盲目重试或认领已有目标。此客户端没有接入持久操作账本、管理员引导或自动启用；调用方仍须先持久记录意图、检查既有规则并独立回读。提供商不保证跨管理员操作的原子互斥，读取后仍可能发生外部修改；实际云端验证和完整同步尚未完成。

规则预检候选逐页读取整个区域，要求分页总数与每页数量一致、ID 唯一且字段无歧义；已有规则占用所需地址或该地址的受管规则名称指向其他归属时停止。最多读取 5,000 条，遇到无法识别的规则结构也停止；同来源的其他地址不因此被当成冲突。返回的匹配项只是提供商观察，不能代替操作账本证明归属或确认对外收件，也不能据此自动认领外来规则。

创建投递目标前，客户端也逐页只读检查账号目标列表，发现同地址、分页不完整或字段不明确就拒绝创建；不会向调用方返回其他人的地址或 ID。检查仅是当时的观察，不排除其他管理员在检查后并发创建。账号目标编辑权限覆盖整个账号，实际安装须明确告知并限制用途；调用仍未接入产品流程。

v23 增加转发目标持久意图候选。记录绑定精确来源代次、账号、区域、投递域、地址版本及目标，不保存令牌；创建前须有已回读的开放来源许可和当前目录投影，且一个目标只有一个进程可标记发起。发起后丢失响应或进程中断保持未知，不盲目重发或认领已有目标，需要管理员核查；这也可能在请求实际未发出时暂停等待。迟到响应可记入原归属的历史，但验证完成后还要重新检查该归属仍开放，不能复活已撤销地址。记录的提供商 ID 不是验证结果，必须再次读取提供商状态。此协调器已与 v24 规则候选及服务来源协调调用组合；账号目标未知结果的人工恢复、验证邮件访问、真实云验证及完整收发尚未实现或验收。

v24 增加公开转发规则持久意图候选，按原始来源许可记录逐地址规则及精确提供商 ID/配置摘要。创建前核对已验证目标、完整规则列表和当前来源归属；发送请求前持久登记发起，收到响应先保存 ID/摘要，再独立回读并确认。响应已保存但回读失败可继续回读；创建结果未知不自动重复或认领外部规则，仍需人工核查。来源已关闭时，未发起规则可取消；已知规则先核对原 ID 和完整配置再持久登记删除，响应丢失后仅在独立读回确认规则不存在时完成，不盲目重发。旧规则未确认移除前，同源的新地址版本不能建立新规则；已完成的旧规则事实保留历史。候选已接入服务来源协调调用，但尚未接入管理员安装引导，不代表公网已就绪。删除旧规则时只检查该规则所属绑定的归属：归属已失效时，即使同地址已有新归属也可清理；归属仍有效时必须由管理员明确切换。

转发来源批量协调候选按已确认来源快照处理各地址并清理旧规则；单个目标待验证、超时或规则失败不停止其他任务，但整轮仍报告未完成。每轮最多执行 20 个任务，单任务 5 秒、整轮 45 秒，按顺序轮转，失败至少退避 5 秒，成功观察最多复用 1 分钟；内存观察不跨进程，重启须重新回读。若批次尚未全部观察，返回处理中而不报告成功。该协调器已接入邮件服务的来源协调调用，但真实验证信访问、旧未知创建结果的人工恢复和真实云收发验收仍未完成。

`ingress_sources` 的自管云条目可选 `cloudflare_forward`（账号 ID、区域 ID、投递子域），对应 `ingress_credentials` 必须分别提供 `routing` 和 `destination` 令牌；不能与 Worker 模式或其他来源/服务凭据共用。该来源身份包含账号、区域及投递域，旧直收或 Worker 配置的身份摘要不变，不能将既有来源静默切换为转发模式。自管云经认证状态接口返回实际投递域；服务同步前和来源就绪检查核对预期模式，转发域错误或把转发源当直收时拒绝路由写入。状态接口只证明配置，不证明公网端口、目标验证或邮件送达。已部署的旧版直收源不返回该可选字段，仍按直收识别。若 DMS 回读、所有来源的本地地址路由以及最新目录归属均已确认，且唯一未完成项是转发目标待验证或受限批次尚在处理中，则允许本人登录本地邮箱；公网地址仍显示未验证并持续重试。任何来源故障、身份不符、规则冲突、目录变化或混合错误都不能使用此例外。该机制旨在解除验证信的先后顺序问题，但真实验证信访问、管理员安装页、账号权限交付、切换恢复及完整收发验收均未完成，不得启用正式服务。

管理员 VPS 自动安装候选现同时接受“Cloudflare + VPS”草稿：每一步输入独立投递子域、Cloudflare 账号和区域 ID、区域路由令牌及账号目标令牌，并沿用固定操作 ID、来源限额和受限 SSH 发布/启动/检查/配置事务。账号目标编辑令牌影响整个 Cloudflare 账号，管理员须独立核对权限；投递子域的 DNS/MX 和每个目标验证仍须单独完成。令牌每次提交后从页面清空，不写草稿、审计、VPS 配置或普通安装日志；安装器的受保护绑定检查重试输入不变，并经现有 Secret 事务交接给邮件服务。投递域与来源身份及 VPS 本地配置绑定，不允许当作直收来源。页面步骤完成不代表公开路由、验证信、Webhook 或实际收发已验收；真实管理员安装及云端端到端验证仍待完成。

转发规则删除候选接受 Cloudflare 的完整规则回执或仅 ID 的简短回执。完整回执必须严格匹配删除前已核对的规则；未知或不一致回执保持结果未知。调用方仍须持久记录删除意图并独立读回，不能仅凭响应认定删除已生效。

Cloudflare 转发目标的列表、创建响应与详情可包含 `status` 字段；兼容缺省以及 `verified`、`unverified`，未知或格式错误的状态保守拒绝。仅创建返回成功不代表目标已验证；启用规则前仍须独立回读精确目标及有效验证时间，若状态与验证时间相矛盾则拒绝，不根据状态猜测已验证。

配置页可由管理员显式检查 NAS 或 VPS 的 SMTP 主机名：从邮件服务器所在网络分别解析 IPv4/IPv6，逐个尝试每类不超过八个地址的 TCP 25，读取有限长度的 SMTP 问候，并仅发送 EHLO 和 STARTTLS，不发送邮件。每个成功问候的地址分别报告 STARTTLS 是否提供、证书是否与输入主机名匹配且受信任，或结果未知。非公网及保留地址不连接；地址解析后直接连接该地址，避免再次解析导致目标变化。结果区分收到 220 问候、拒绝、异常问候、非公网与未知，并显示时间；DNS 不可用或结果过多为未知。检查前后复核会话与管理员身份，并发检查有上限。此观察不验证 MX 指向、Cloudflare 或其他发件方的访问、邮箱路由或实际投递；邮件服务器与目标可能处于同一网络，不能仅凭本观察认定公网就绪。


SMTP 连接探测通过 `checked_at` 保留检查时间，并分别记录连接状态与 TLS 观察。未知的地址族或单地址结果仅可附加稳定的 `reason` 白名单代码：`timeout`、`canceled`、`network-unreachable`、`host-unreachable`、`connect-failed`、`dns-error`、`dns-incomplete`、`smtp-response-incomplete`、`tls-handshake-incomplete`。包装后的系统错误及上下文截止按类型分类，不回传原始错误串、DNS 诊断、服务端问候内容或令牌。DNS 结果为空、非法或超过上限时属于不完整；解析器返回的未找到记录仍与超时或暂时失败区分。已完成汇总的地址族中，每个返回的 A/AAAA 地址分别保留状态、TLS 与原因，IPv4 成功不会覆盖 IPv6 失败。总截止到达时尚未汇总的地址族仍为未知，附超时原因及空地址列表。收件和发件界面共享八种语言的原因文案，展示检查时间，并在目标改变或开始新检查时清除旧结果。总计 8 秒、每地址 3 秒的上限、公网地址过滤及探测前后管理员复查保持不变；不发送 SMTP 事务或凭据。网络/主机不可达原因仅描述本次探测观察到的错误，不判定防火墙或服务商封锁；成功或失败的探测均不构成就绪、公网可达或邮件投递结论。Worker/R2 不适用此 SMTP 探测。

重新读取的草稿改变收件方案时，页面清除原有 SMTP 观察并丢弃尚未返回的旧检查；需要重新检查新方案。

**自管中继的独立外网检查**

管理员可通过已验证身份的连接，在独立于 NAS 和中继的外网主机上运行一次 `anas-mail mail-observe-vps DOMAIN MX_HOST`。使用已授权的投递域和预期中继全名。程序通过公共加密 DNS 核对 MX，分别查询 A 和 AAAA。路由不匹配、DNS 结果不完整或含非公网地址时不连接。仅对核实的最多 8 个地址连接固定 TCP 25，最多 4 个地址并发。每个地址建连最多 3 秒，含建连在内的完整握手最多 12 秒。整次检查含 DNS 查询最多 30 秒。若 DNS 记录更早到期，停止握手并报告未知。只读取问候、执行 EHLO 和可选 STARTTLS，不登录、不发信。

保留观察节点退出成功后输出的原始 JSON。在接收端运行 `anas-mail mail-observe-vps --check OBSERVER DOMAIN MX_HOST < observation.json`。从已验证的连接独立取得观察节点主机名 `OBSERVER`。报告没有签名，主机名本身不能证明来源或网络独立性。只使用可信通道取得的同版本原件。没有节点或执行失败时用空输入，结果为 `unknown`。命令拒绝本机同名结果，核对目标、逐地址结果、时间和汇总。过期后重新检查返回未知，有效期取 DNS 最早到期时间且最长 5 分钟。

结果为 `reachable`、`partial`、`unreachable` 或 `unknown`，每个地址保留 TCP、SMTP、TLS、最后到达的阶段、检查时间和适用的原因。例如 `tcp=connected`、`phase=greeting`、`reason=timeout` 表示已建立 TCP 连接，但在截止前未收到完整问候。其他阶段为等待执行（`pending`）、建立连接（`connect`）、问候应答（`ehlo`）、请求加密（`starttls`）和 TLS 握手（`tls`）。声称 TCP 未建立却已校验证书的结果会被拒绝。全部被拒绝或收到非预期问候才判不可达。观察端网络错误和超时单独记录。TLS 证书无效即使收到了问候也不会显示证书通过。所有 SMTP 连接检查要求响应行以 CRLF 完整结束，多行响应的状态码一致，截断或超限不能当作完整答复。命令不修改收件配置或启用状态，管理页的连接检查仍从 NAS 发起。

Worker 安装、接入现有 VPS 和受限 VPS 安装的管理服务在宿主操作返回后再次读取原草稿，并再次核对当前管理员；草稿已变化或无法读取时返回结果未知，不将可能已经执行的操作说成当前草稿已生效。三个入口的页面还会比较提交时与返回时的非敏感安装参数，包括操作 ID、来源 ID 或 VPS 主机等；参数变化时显示结果未知。接入已有 VPS 时，宿主返回的来源 ID 必须与所选来源一致；安装回执只接受精确字段名，重复或大小写变体不能当作成功。敏感输入不参与页面快照，结果未知时显示本次原操作 ID 供检查，即使页面上输入的 ID 已变更。此核对不构成跨系统原子事务，仍须按操作记录核对实际状态。

宿主入站安装和发信配置服务接口在返回成功前再次检查同一服务身份及工作区授权。调用期间授权撤销或身份变化时返回结果未知；操作可能已经执行，不应盲目重试。此复核不替代管理员目录检查，也不使跨系统操作和撤权原子化。

Worker 和 VPS 通知只接受包含各协议字段一次的明确 JSON 回执；重复字段、大小写变体、额外字段或字段缺失均不会标记通知成功。通知是否成功与邮件投递及原文保留独立；异常回执不能证明 NAS 收信。

从 Cloudflare 来源切换到不经 Cloudflare 的 VPS 时，协调器先检查新 VPS 并为当前主地址和别名准备、回读独立来源路由；同时保留旧来源上仍有效且已开放的路由和公开规则。此阶段返回直接 VPS 的 MX 切换未确认，不关闭旧来源，也不表示公网可用。实际 MX 切换、确认与旧来源退出尚未接通。

云邮件每次明确可重试的本地提交在 SMTP 前先生成并持久保存独立随机投递意图，私有文件绑定原始来源、邮箱、地址版本及原文摘要；结果未知或已经排队时不重新生成或提交。保留既有 intake 状态名，另加私有 delivery_proof 标记；旧记录可以没有该意图或证明；内容不进入 API 回执或日志。2026-11-03 候选已连接同进程的私有 Milter／LMTP 证明与持久结果；只有完整新证明才可确认 processed，删除还须满足云确认和持久清理意图，不能仅凭这一份投递意图。

### 邮件内的地址管理（2026-10-30 候选）

`/addresses` 和 `GET/POST /api/addresses` 管理本人独立附加箱及同箱别名；管理员可按姓名/用户名搜索人员并代办，目标人员在页面中明确展示。普通用户不能通过 owner 参数管理他人；服务端复查当前会话、目录准入、稳定管理员组及目标 objectGUID，受保护人员限制沿用目录检查。主地址仍为只读，删除别名仍保留占用，完整地址移交 R-068 继续未完成。

独立附加箱可把本箱一个有效个人别名设为默认地址（`additional.default`，2026-11-11 候选）：请求只带 mailbox_id 和新默认地址，旧默认地址由目录读出并写入意图，浏览器不能指定。主箱的待处理意图使每一步可重放：先把新地址的占用改为附加箱默认、再切换箱的 `anasMailDefaultAddress`、最后把旧默认改为同箱别名；两个地址始终保留在 `proxyAddresses`，任何时刻只有箱属性决定默认地址，不释放地址也不改主箱系统主地址。切换中途邮件身份读取器看到类型不一致会失败关闭并等待重试。之后旧默认是可移除的普通别名，移除仍保留占用，作为 R-068 移交的前置条件。跨人员移交（撤下证明、目录归属切换、门户建号衔接）仍无生产调用者和管理入口，R-068 未完成。

写操作复用 `internal/directorymail` 的全局占用、版本、幂等 ID、配额和中断恢复，每个写边界重新检查会话与目标。只接受同源 JSON 请求及精确字段；重复字段、null、未知字段和其他 owner 注入拒绝。最近真实认证超过 5 分钟时通过独立 `anas-mail-reauth` 客户端重新验证，同一人员与真实 `auth_time` 校验后方可重试；不会自动重放之前的写入。正常登录和再次认证都可返回原地址管理目标。

AD 的受限写身份从 Samba 提供，只进入私有 `identity/config.json` 的 `Addresses`；原 reader 继续用于认证、目录与运行投影。PostgreSQL v26 的 `mail.address_audit` 在目录写入前持久记录操作者、目标及操作意图，再写结果；中断保持 unknown，审计失败不报告完整成功。原生目录占用仍是权威，不把审计表变成地址副本。目录保存不表示 DMS 或公网收发就绪。

本轮为本地代码、Go 与浏览器候选验证。真实 AD 写身份 ACL、v25→v26 数据库升级、LLNG 再认证及正式部署仍需按根计划验收。

## 旧 Mail API 基础（历史候选）

当前服务增加 `/api/mail/v1/discovery`、`authorizations`、`token`、`grants`、`grants/revoke` 和只返回当前授权的 `grant`。v27 `mail_api.sql` 追加应用登记、长期整箱委托、一次性代码和短期 token；历史 SQL 保持原文。授权入口要求现有已验证会话、近期认证、固定 Origin、明确同意、精确回调及 S256；兑换和续取只接受服务端应用身份，不接受 Cookie／Origin。目录故障拒绝且不在预检时消费授权码，响应前再次检查本地授权。普通退出不取消长期委托，明确失权永久撤销；普通地址配置变化使旧 token 失效，确认投影后可按原整箱同意续取。

服务端 `mail-api-register PRIVATE_REQUEST PRIVATE_RESULT` 和 `mail-api-rotate PRIVATE_REQUEST PRIVATE_RESULT` 是安装接线前的受控基础入口，使用已有 MAIL_DB_* 配置。输入为 0600／0400 普通 JSON；输出必须不存在，创建为 0600，不向日志输出秘密。登记输入为 instance_key、display_name、redirect_uri，轮换输入为 application_id。重复登记只返回原元数据；秘密丢失可显式轮换。应用秘密／代码／token 分别使用 map_／mac_／mat_ 前缀并仅存摘要；代码有效 2 分钟、token 有效 5 分钟，长期委托不固定到期。轮换终止旧代码和 token，保留用户委托。

这还不是完整 Mail API 交付：该历史阶段的正式 Provider、用户配置与客户端缺口已由下文配置候选推进；HTTPS 内容适配和邮件投递仍未接通。发现只报告实际能力，content、webhooks 为 false；不能据本阶段推断真实 IAM／DMS 内容或最终邮件投递通过。旧授权不转换为新版订阅。完整设计见根 docs/architecture/mail-access-contract.md，验收记录见根 dev-docs/plans/archived/mail-access.md。


## Mail Access Webhook 配置（2026-11-02 候选）

`mail_access` 现在专注 Webhook；应用 IMAP 和通用整箱主动读取独立延后。v28 追加 `mail_webhooks.sql`，保留 v1—v27 原文；新表保存 Provider ID、应用声明、短期绑定、人员映射和有版本的订阅，旧整箱授权不迁移。

`GET /api/mail/v1/discovery` 发布固定 HTTPS `configuration_url`、Provider ID、目录身份域与实际能力。身份域由私有 `Directory.BaseDN` 规范化成 `ldap-dn:<DN>`；anchor 来自已验证目录人员。模块可经服务端 Basic 身份发起 `POST /api/mail/v1/link-requests`，随后用户在 `/mail-access/settings` 保存本人订阅。两端 anchor 相同用于校验同一人，点击保存表达所选邮箱／过滤／权限范围的授权，无额外授权确认页。

私有命令 `mail-access-register|inspect|rotate|revoke PRIVATE_REQUEST PRIVATE_RESULT` 读取既有 `MAIL_DB_*` 和 `MAIL_IDENTITY_CONFIG`。登记输入为 `declaration`，含 `instance_key`、`display_name`、`identity_domain`、同一固定 HTTPS origin 下的 `webhook_uri`／`configuration_entry_uri`、`event_version=anas.mail.event/v1`、`delivery_modes`、可选 `required_delivery_mode`、`interfaces`／`required_interfaces` 和 `supports_history`。模式为 notification/body；接口为 message_content/attachments/raw_mime/pagination。其他操作只传 application_id。输入为私有普通 JSON 文件；输出必须不存在，创建为 0600。应用秘密使用 mwa_ 前缀且仅存摘要，登记重试不回显原秘密；mwl_ 绑定请求有效 5 分钟且仅一次保存可消费。轮换作废未使用的绑定请求；注销永久撤销应用的绑定和订阅，不能原实例重登复活。

配置 API 只接受 mail 会话与同源、无查询参数、无重复／大小写别名字段的 JSON。保存一箱一订阅，选择 mailbox/addresses 范围、通知／完整正文、独立内容权限和 none/since/all 历史；默认不导入历史。地址过滤仅可选择当前邮箱的活动地址。版本冲突返回 409；人员／应用／邮箱不能借编辑改变。`subscriptions/revoke` 只撤销本人的指定版本；普通退出不影响长期订阅，目录停用／邮箱停用或归属改变永久撤销。临时目录错误拒绝保存，不误记永久撤权。配置页支持八种界面语言。切换语言保留尚未保存的应用、邮箱、地址条件、模式、接口和历史起点，避免改动待授权的目标或范围。

登记、Core 凭据和配置能力保留；内容后端绑定后，发现按下方 2026-11-03 候选规则声明 `webhooks`、`content` 与 `pagination`。没有内容后端时仍为 pending_implementation。邮件／事件 ID、签名、授权取件及遗漏恢复已经接入，真实正式安装、地址事实与完整验收范围见根 dev-docs/plans/archived/mail-access.md。

### 管理页面界面（2026-11-11）

首页只在实际邮箱响应含有待同步邮箱时，每两秒重新读取 `/api/mailboxes`；确认就绪后自动启用打开按钮，不要求用户手动刷新。打开邮箱、退出及离开页面时停止刷新，并用请求代次丢弃在途旧响应，避免退出后重新显示邮箱。同步失败仍保持不可用；本地箱就绪不改变公网验证状态。

首页、`/addresses`、`/setup` 和 `/mail-access/settings` 共用 `mail.css` 中的同一套亮/暗配色、顶部导航、卡片和状态标记；样式只来自同源样式表，不放宽 CSP。界面语言优先取地址中的 `?lang=`，其次为服务默认语言；首页切换语言后，跳转其他管理页的链接带上同一 `lang`，不写入浏览器存储。Webhook 页仅在查询只含一个已知 `lang` 时正常显示，与 `link_request` 混用或取值未知仍返回 400。

Webhook 页按配置响应的 `delivery_status` 显示“投递可用”或“尚不可用”提示，撤销订阅前需在页面对话框中确认，选择“仅所选地址”时至少勾选一个地址才会提交。首页打开邮箱或退出失败时显示对应错误，而非“无法读取邮箱”。地址管理页对非 JSON 错误显示本地化提示，人员搜索使用正确标签并在无结果时说明。上述为浏览器受控接口测试结果，不代表真实主机验收。

### 正式 Contract Provider 与 Core 凭据（2026-11-02）

`contracts/mail_access` 与 `providers/mail_access/provider.yml` 已声明 `webhook` 接口；Core 在 Secret Store 为资源生成固定应用 UUID／密钥，只向所属消费方投影。Provider 作业 `mail-access-provider ensure|inspect|revoke` 读取私有作业环境，返回非秘密元数据；登记只存摘要，安装重试不能覆盖地址、轮换或撤销。`installation_contract=true` 只表示该登记协议可用，不表示投递/内容能力可用。

移除消费资源先在旧 Mail／数据库运行时撤销应用，失败阻止移除；元数据保留，旧安装回滚不会恢复订阅。重新接入须使用新资源身份并重新保存订阅。Core 自动轮换仍未实现。消费资源字段、Secret 投影名及操作边界见 `contracts/mail_access/docs/technical.md`。记账已接入服务端配置跳转和本地人员绑定，正式记账 Module 包装仍由记账 M7 跟踪。

### Mail Access 内容交付候选（2026-11-03）

候选复用同一个 Mail Go 服务、现有 PostgreSQL 和 DMS 私有适配器，不增加消息中间件或独立服务。需求及验收进度见 `dev-docs/requirements/mail-access.md` 与配对计划；以下是实现规则，不能代替正式安装或双端 IAM 通过结论。

- 对外 `message_id` 是数据库持久 UUID，唯一键为资源邮箱 UUID 与原生 Dovecot GUID；Message-ID、内容摘要、可读地址和 UID 均不作身份。移动及同箱副本沿用原生 GUID；跨资源复制仍得到独立 UUID。源定位单独更新。必须同时备份 PostgreSQL、Maildir 和 DMS 私有状态，不能只恢复邮件文件而宣称标识连续。
- `MAIL_ACCESS_LIMITS`／Module `access_limits` 接受 JSON 局部覆盖，空对象使用默认值：`page_size=50`、`max_page_size=200`、`body_push_bytes=1048576`、`snapshot_bytes=1073741824`、`snapshot_seconds=604800`、`retry_initial_seconds=30`、`retry_max_seconds=3600`、`retry_stop_seconds=604800`、`revocation_seconds=30`。非法字段和值拒绝。
- 应用以安装生成的 Basic 凭据访问 HTTPS API，每次请求检查当前授权、人员准入、邮箱归属及已应用投影；不新增内容 token 的五分钟续期。GET `/api/mail/v1/subscriptions/{subscription}/messages` 接受 `limit` 与 `cursor`。第一页冻结已提交序号上界；`next_cursor` 遍历该窗口，`resume_cursor` 开启后续窗口。游标绑定应用、人员、订阅与授权版本，24 小时过期或授权版本不符返回 409，需要重新分页。`complete` 仅表示当前窗口遍历完，须另查 `backfill_status`／`backfill_error`，不能据空页认定历史完成。
- GET `/subscriptions/{subscription}/events/{event}`（以下均相对 API base）交付允许的正文／附件元数据；`/status` 返回轻量身份和当前取件入口；`/raw`、`/body`、`/attachments/{part}` 流式交付完整 MIME、完整 JSON 正文和解码附件。没有新增固定 20 MiB 取件上限；原文不先完整装入内存。MIME 解析拒绝过大头、过深嵌套或不可解析内容，原始 MIME 仍可独立取得。新收件沿用原有 25 MiB 入站规则，Dovecot `quota_mail_size=26M` 对齐 Postfix 的传输余量；收件限制与读取既有原文的范围独立。
- 正文模式的最终 JSON 超过推送上限时，只发送无正文／附件内容的补取通知。事件持久存在，不能截断报成功。Ed25519 签名独立于应用访问秘密，覆盖固定目标 HTTPS URL、UTC 时间、每次尝试 UUID 和原始 JSON 摘要；接收端核对五分钟时效和当前授权版本。`/application/signing-keys` 提供公钥；轮换保留上一把公钥五分钟，连续轮换会替换更早一把。发送验证系统或私有绑定 CA，不跟随重定向。
- 原始 MIME 快照以 PostgreSQL large object 分块存取，按应用计量；中断／超额事务回滚，临时内容不会被当成完整快照。默认七天到期，释放内容但保留期限／大小／摘要元数据。ACK 不清理快照。容量不足保留可见 `capacity_exceeded`，源仍在且授权有效时可直接补取；恢复容量后显式重试可重新缓存。消费端业务副本独立保留。
- 仅新邮件保存前以两次一致的文件夹 GUID／UID 有效期／UIDNext 目录夹住全箱原生 GUID 和已知缓存身份清单；变化重试，失败不授予订阅，不根据可回填的邮件时间猜测新旧。此保存最多等待三分半钟，旧的无 GUID 基线配置需明确重新保存。每个订阅持久保存文件夹／UID 有效期与扫描进度，事件和连续序号同事务提交；周期性重新观察源邮件以补建遗漏事件。地址过滤必须使用可信最终投递证明绑定的 GUID／信封收件地址；To/Cc 和追踪头都不构成权限。新候选仅使用完整原生证明封存的 GUID、实际内容摘要和可信信封地址；旧 stored 回执、普通 SMTP／手工追加等未证明来源仍返回 unknown，地址筛选记录 gap。PG 历史事实没有摘要见证时不授予地址范围；后续可靠观察可补齐，已有见证不能被不可靠观察改写。快照及源补取都必须符合保存的内容摘要；真实PG／DMS地址筛选、可见未知缺口、签名正文及完整取件已通过隔离验收；内容后端就绪时discovery声明地址筛选，正式组合仍待复验。停止自动重试后仍保留事件和显式恢复入口。撤销先失效权限并取消在途操作；只有操作退出及快照清理成功才标记清理完成，故障／超时持久保留 pending。
- `/source` 提供经当前权限检查的来源标识及地址事实。事件的人工原文入口 `/mail-access/original` 再检查当前登录人员与授权；当前 Roundcube 集成尚无无歧义的 GUID 定位能力，因此明确返回 501 `source-navigation-unsupported`，不猜 UID、不跳邮箱首页。完整 MIME 仍由授权取件接口提供。


修改密码只终止相关登录会话，既有长期邮件订阅保留；普通退出同样保留。停用账号、失去Mail准入或注销应用仍永久撤销，条件恢复不自动复活（2026-11-03用户确认）。

## OIDC 协议客户端复用

OIDC/登出协议已提取到 `internal/iamoidc`，Mail 的 identity 包保留现有接口并继续独立做目录/邮箱准入。共享客户端校验非零规范 subject、HTTPS/CA、PKCE/nonce、受众与签名，拒绝重定向和超长 token 响应；可验证带 iss/sub 绑定的 CAEP 原始 cutoff，但不据此宣称 Mail 新增了 Gopeed 的实例停止语义或完成 Provider 验收。Mail 两个 Go 镜像构建上下文同步包含该包，没有新运行服务。

指定起点历史与地址筛选取交集：早于起点的邮件先排除，其缺少地址证明不应使本订阅持续报告 gap；位于起点及之后的邮件仍须验证可信地址事实，起点时刻本身包含在所选范围内。

旧v28订阅可能没有source_boundary。读取此空值必须保留needs_boundary状态，要求用户明确重新保存；不能因此中断其他有效订阅的扫描，也不能自动猜测历史授权边界。

### 目录邮箱归属改变的旧授权终止

确认完整的权威目录邮箱资源归属改变后，协调器先持久禁用旧箱授权并记录directory-owner-changed，再返回不一致状态。新归属无法复用旧存储／投影的失败不能使旧订阅继续有效。恢复原归属也不复活旧订阅，必须重新显式同意。该规则不将目录暂时不可用当作归属改变；读取失败仍拒绝当前访问但不永久终止。

DMS在重启或完整恢复期间尚未确认配置时，先使本地投影失去就绪并推进协议授权epoch，持久撤下旧协议连接；不将此暂态写为目录邮箱停用。投影、来源路由和当前目录资源重新确认前拒绝内容访问；确认后沿用同一显式应用订阅及版本。仅目录权威停用／保留、归属改变、人员失权或应用注销永久终止同意。此修复针对完整冷备暴露的错误撤销；完整恢复验收以根计划中的实际结果为准。

投影暂未确认的应用取件返回503，和真实失权的403分开；后台调度略过该暂不可用邮箱，继续处理其他有效订阅。消费端据503保留可自动重试的待取原件，不应将其记作永久权限阻断；重新确认后恢复完整保存。

### 持久来源暂存目录的安全启动

Linux Mail 在启动来源工作线程和丢弃 root 身份前准备固定的 `/var/lib/anas-mail-ingress` 持久目录。目录必须是真实目录，最终权限为 `0700`，所有者为服务用户 `65532:65532`。正常容器仅保留原有 `CHOWN`、`DAC_OVERRIDE`、`SETUID` 和 `SETGID`，不新增 `FOWNER`。

首次启动后目录已经属于服务用户。再次启动时，只有完整目录模式恰为 `ModeDir|0700` 才略过重复 `chmod`，随后仍执行原所有权设置和权限回读。非私有权限或 sticky/setuid/setgid 位不会被当作合格目录；不能按原权限修复时拒绝启动。该判断不更改暂存原文、来源配置、租约、ACK 或恢复顺序。正常重建和完整冷恢复的实际验收结果分别保留在 Mail 配对计划中。

### 出站原生结果观测的持久边界

DMS 在既有受信 HTTPS/service-token 接口增加固定 `POST /v1/outbound/observations/read`，仅接受有界的私有 `cursor`。它只读 `/var/log/mail/mail.log`，不接受文件路径或队列命令。单次最多8秒、256KiB和200条结果记录；完整前缀校验上限512MiB，超限或读取失败返回不可用，不返回成功的空历史。文件必须是受信所有者的普通单链接文件，拒绝符号链接和不安全写权限，打开的文件描述符与原路径身份前后核对。

观察来源身份、日志段身份和游标签名密钥存于原 DMS 控制卷的私有目录，沿用既有 `securefs` 文件锁及0600/0700、原子替换和fsync纪律。原始邮件或日志不会复制进这份元数据。事件键是 source、segment、原始记录起始字节；普通观察进程重启保留 source/segment 并报告重启缺口。日志替换、截断或相同inode的前缀改写产生新segment；身份丢失产生新source。每个返回游标绑定完整已验证前缀和本次实际解析的字节，响应丢失时从旧游标重复读取仍使用同一事件键。保留窗口外的记录已经删除，不能声称仍持有它们的冲突证明。

解析器只识别当前原生生产者的RFC3339日志格式及 `postfix/smtp` 结果。原生status/DSN决定类别，上游文本不能覆盖原生结果；地址中伪造的字段边界和不明确布局标为缺口。SMTP码只取受支持的实际回复包装，限流/额度仅接受固定上游报告类别。无法识别的格式不提供完整观察或零失败保证。

追加schema32引入观察状态和有界事件表，前31项迁移保持原字节及顺序。Mail既有进程每60秒最多发起一次采集：父预算25秒，claim/read/persist分别最多2/20/3秒，持久租约120秒；`has_more`不触发立即补读。token、version、精确旧cursor和数据库时间共同约束提交；安全事件、游标、观察截止及缺口同事务提交，保留事件键出现不同payload时整批回滚。payload保留UTC纳秒时间用于冲突对照，PostgreSQL查询时间精度不用于掩盖差异。提交结果未知时不重发邮件或立即重新采集；下一分钟重新读取数据库已提交的真实游标。

管理页 `POST /api/setup/outbound-results` 只读取本地库，要求正常管理员会话、唯一同源Origin、无query和零字节body，并在最多3秒的查询前后复核同一人和权限组。`anas.mail-outbound-results/v1` 返回安全观察摘要，隐藏内部source/segment/cursor/lease。计数按当前source的原生事件时间窗口聚合，范围为当前观察来源建立时间与最近七天中的较晚者，到实际已追上的读取开始时间；不是去重邮件数。正常清理最多保留100000行并持续标记保留缺口，不触碰邮件队列。读失败不推进游标或截止，不丢弃已有正数；缺少可靠完整观察时使用null。账号余额和重置时间固定未知，收件箱到达为未验证。

数据库诊断行与DMS私有身份随各自原受管卷备份。冷恢复后必须重新核对当前日志身份、前缀及游标；不匹配留下缺口，不能把恢复的历史记录当作恢复期间的新投递。组件、真实 PostgreSQL、正式原生 API/UI 及恢复证据在配套计划中分别记录，并保留各版本结果与原始失败。编译或受控日志/HTTP 测试不能替代真实运行证据；聚合诊断也不替代下文 R074 独立逐封、逐收件人观察路径的验收。

### 验证前的宿主运行绑定

宿主服务接口 `POST /api/v1/service/workspaces/{ws}/applications/mail/mail-verification-binding` 使用独立的 `mail.verification.read` 权限，只在 Full Console 的受限服务通道开放。请求只允许 `capture` 或 `revalidate`、有界的声明操作者和操作编号；重验证另带私有 opaque receipt。声明操作者用于隔离观察，不授予权限。宿主在读取前后重新校验当前服务身份和工作区/Mail授权，并记录固定操作、状态和安全原因，不记录receipt、运行文件、Secret或其摘要。

一次观察在两次短暂的共享运行锁内读取受管desired配置版本、真实active部署及其保留的Mail制品、私有Secret和实际运行配置；只打开既有的私有运行锁，缺失或权限不符时返回unknown，不创建目录或锁、不修改权限、不迁移配置或执行恢复。在两个快照之间，仅用有界的固定Docker只读命令核对实际Mail/DMS实例、健康状态、Compose来源和只读挂载，不持锁等待外部命令。当前desired配置与已部署输入、私有凭据、来源/出站规则和实际限额必须相符；首次观察也核对正式Hook生成的三组授权DN/角色、目录事件与企业目录标记、语言和Portal地址。`managed_input`的Generation不是秘密版本，active状态中的`running`也不是完整部署证明。

运行配置文件必须位于对应保留制品的正式私有目录，通过只读bind挂载进入当前实例，且其mtime不晚于实例的实际StartedAt。后来重写文件，即使字节相同，也只能返回unknown；不得通过重启或写入元数据来补造加载证明。这是保守的文件/实例绑定观察，不提供进程内存证明或ELF构建摘要证明。响应为`complete`、`mismatch`或`unknown`；complete只表示本次宿主绑定闭合，不表示公网可达、收发成功、验证通过或已启用。

成功capture生成随机receipt，按工作区、规范路径、服务client和声明操作者绑定。每个daemon进程最多保留128个，寿命15分钟，重验证不延长到期时间；重启、到期、同一授权范围内的绑定漂移、读取不明或授权变化使旧receipt失效。后续成功的新capture不恢复旧receipt，持久验证账本也不得重新激活它。此入口不修改配置、Secret、队列、来源状态或启用状态；后述持久账本记录该观测，完整投递验证和首次启用仍需各自的可信生产路径及实际验收。

同一scope的有效重验证请求进入宿主handler后，首次授权复核或审计失败也会使旧receipt永久失效；权限或审计恢复不能复活它。其他scope不能撤销该receipt。外层中间件在解析请求前拒绝的未认证流量不会识别或更新receipt缓存，持久操作账本仍须在自身边界处理并保留相应失败。

同一权限下的 `POST /api/v1/service/workspaces/{ws}/applications/mail/mail-publication-binding` 用于后续观察同一运行基线。`bind` 以仍有效的receipt绑定一个来源及代际，不延长receipt，返回只在当前daemon进程内有效的私有handle；`observe` 用handle核对原基线。云来源须提供来源和代际UUID；`nas-direct` 须将两者留空，并且只匹配没有云来源的NAS直接收件运行配置。每次完整观察有效60秒，漂移、结果不明、授权变化或daemon重启使handle失效。此接口不发布或启用来源，也不证明公网可达或邮件送达。receipt和handle不得进入浏览器响应、公开账本或日志。

### 持久验证记录与一次效果意图

追加的 schema33 使用原邮件 PostgreSQL 保存 `setup_verification_run`、`setup_verification_step` 和 `setup_verification_effect`，前32项迁移的内容及顺序不变。操作绑定非秘密草稿版本、原管理员会话和权限组、当前邮箱/地址归属、claim版本、已应用的投影版本与授权epoch。原cookie不保存；宿主receipt、租约及内部claim留在私有数据中，不进入公开JSON、普通格式化或日志。最多保留4096个运行记录，每次运行最多128次绑定观察；容量不足时拒绝新增工作，保留已有历史。

`POST /api/setup/verification` 只接收操作编号、草稿版本和来源/邮箱/地址目标，创建观察操作后调用受限宿主绑定。相同编号与完全相同输入返回已有记录，不再次调用宿主；不同输入不能复用该编号。`POST /api/setup/verification/recheck` 按操作编号和当前版本申请新的有界观察，`POST /api/setup/verification/cancel` 仅作负向取消。写请求要求精确同源Origin、严格字段、当前真实管理员权限和版本CAS，不能提交effect、receipt、任意proof、成功布尔或启用指令。写入还要求原会话、操作者、权限组和目标仍然匹配。

`GET /api/setup/verification?operation_id=...` 的验证数据查询使用最多3秒的只读、repeatable-read事务，不调用宿主、来源或effect。查询前后的 `setupAccess/currentPerson` 仍使用真实LDAP目录鉴权；明确 `ErrAdmission` 可沿用 `DenyPerson` 写入安全撤销并清除cookie。因此只读边界是验证数据路径，不是整个HTTP入口绝无外部读取或数据库安全写入。当前投影的过期或未知状态可以与 `persisted_state` 不同；GET不为补齐历史而制造一次持久验证结果。

运行寿命为15分钟，宿主绑定观察和效果租约最多60秒，均不能超出本次运行期限。宿主receipt保持原到期时间，重验证不续期；PostgreSQL时间精度不用于延长收到的原始截止。观察前后重新检查权限、草稿和目标；宿主成功只把 `runtime-binding` 分项置为通过，整体进入 `waiting-producers`。实际失败、撤权、绑定漂移、到期及未知租约保留终态，较早发出的同次负向结果也不能被较晚成功的只读重验证覆盖。失败记录另用最多3秒的数据库上下文尝试提交；数据库不可用时不声称记录已经持久化，也不许可重发。公开的 `enabled` 和 `can_enable` 始终为false。

内部effect接口要求同一不可变授权中的固定种类、发件人及收件人，且准备与开始时的运行绑定观察仍在5秒新鲜范围内。它先提交单一 `planned` 意图，再将其原子改为 `started`，只有提交确认后才返回私有执行标记。提交结果不明返回零标记，调用方不能发送或重试；已经开始、过期或未知的意图不能重置为planned。明确拒绝、未知结果及取消有独立终态。当前实现不执行SMTP、来源写入或DNS修改，也没有接受任意布尔或队列计数的成功接口；真实生产者必须另行提供受理、导入和交付事实。

现有 `Migrate` 用真实 `pg_postmaster_start_time()` 识别恢复后的运行边界。新增约束触发器延迟到原会话撤销之后执行，先按稳定ID顺序锁定全部相关非终态run，再只对这组已锁ID写step、effect和run，保持session→run→step/effect顺序。这样不会先占下一版本step唯一键再等待run，也不把随后新快照才出现的未锁run纳入写入。已提交的负向终态不被覆盖；未开始effect取消，已开始effect保留unknown，私有receipt与租约清空。Go单独重启不会重新授予过期租约，恢复的数据库历史也不能恢复宿主进程内已失效的receipt。

这部分 B 路由提供运行绑定观察、持久历史及防重复执行基础，本身不接受效果授权或发送邮件。下述 D 独立路由现已接入一次显式授权的原生验证邮件；云端真实存取、可信分箱、本地最终交付及控制真实路由发布的首次启用 CAS 仍未闭合。`/readyz`继续返回503，不能以旧邮件数、客户端上报、手写enabled或配置保存成功代替这些生产者。T112分别记录8组本地合同的分阶段证据，以及在独立 R10 环境通过的4项原始真实 PostgreSQL 门禁；该实测使用冻结 schema33 测试制品。受控epoch/lease值及数据库内恢复围栏验证不等于真实服务器重启或正常冷恢复验收，R065/R070及整体验收仍未完成。

### 绑定下的实际只读检查

schema34 追加 `setup_verification_checks`，前33项迁移内容与顺序不变。`POST /api/setup/verification/checks` 只接收已有操作编号和当前版本，不接受客户端的检查结果、来源URL、凭据、proof或成功布尔。每次检查在同一原始宿主receipt的前后两次重验证之间，读取已应用策略、实际来源Status与ReadRoutes、原有受管provider规则/目的地、DMS投影及DNS；依赖项明确使用最多两分钟内的协调器观察并保留其实际时间。它不调用Prepare、Synchronize、Poll、ACK、通知、部署或发送，不采纳未登记规则；现有来源429持久截止仍约束读取。

检查租约独立最多120秒，并受原运行和原宿主receipt到期时间约束；原绑定观察/效果的60秒租约、A的25秒和来源客户端30秒不改变。四次管理员检查各最多10秒，claim与commit各3秒，A前25秒、读取组30秒、A后25秒，加原429持久化尾部最多3秒，总成功边界129秒；另有3秒负向记录尾部。该精确POST的请求上下文135秒、连接写截止140秒，原全局HTTP写截止不改；无法设置专属写截止时在claim前拒绝。写入前后继续重新确认真实权限，授权结果的时间来自A后实际进行的那次鉴权，不借用较早的时间。

检查写入前在同一投影读取中核对邮箱当前 authorization epoch；失配保留先前已成功的历史，将当前 attempt 标记为 unknown，不显示尚未提交的正向结果。此边界修正不代表新的 PostgreSQL 复测通过，原始失败证据保留。

每次运行最多128个检查attempt；保存十个固定分项及其真实起止时间、安全状态/原因和必要的非秘密来源/投影标识。当前输入、投影epoch或权限变化会终止操作。POST只返回数据库已确认保存的当前recorded attempt；终态提交返回409，未知提交不附内存中的正向数组。GET验证记录在原只读repeatable-read事务内有界读取最近一个attempt，公开为 `observed_checks`；没有检查为null，未完成项的checks为空，已存结果标记 `historical=true`，失效不改写先前结果。该投影不读取input、receipt或lease字段；外围LDAP鉴权与明确拒绝时的原安全撤销仍保留。

这些观察只证明其固定读层：Status可证明认证来源及配置容量，DMS Read可证明当前投影，不能证明云端实际存取、可信分箱、原文导入、SMTP受理、上游接受、最终收件或通知送达。当前绑定没有可信expected MX目标时DNS仍为 `dns-expected-target-unknown`；不得猜供应商MX。整体仍为waiting-producers或明确终态，enabled/can_enable为false。D 的独立原生 canary 实现见下节，其实际服务器验收和首次启用门禁仍待完成。T113区分r1/r2/r3增量本地合同与尚未执行的四项真实PG门禁；编译或受控依赖不构成正式宿主、来源、LDAP或冷恢复验收。

#### C 检查页面与可重新进入的历史

独立 `GET /setup/checks` 沿用 `setupAccess/currentPerson` 的真实管理员入口及独立 CSP，三个页面资源通过明确 embed 与资产白名单接线。原 `/api/setup/verify` 与设置向导旧按钮不改。页面初次读取 `/api/setup`、`/api/ingress`、`/api/mailboxes`，其中来源状态读取包含原真实观察；历史按钮只请求已有 B GET，不调用 C、A、source 或 effect 生产者。GET 外层当前 LDAP 鉴权与明确 `ErrAdmission` 的安全撤销行为保留，不能把整个端点称为绝无外部读取或数据库安全写入。

新 Start 只提交原五字段 `operation_id/revision/source_id/mailbox_id/address`，不含客户端 proof、effect 或 pass。Recheck、Checks、Cancel 只提交原操作编号和当前版本。公开 B view 不公开原私有目标 tuple 或操作许可：页面用操作编号、草稿修订、版本明确要求确认服务器保留的原目标，不把当前表单选择宣称为历史目标。导入清除旧确认，但有效非终态记录可以经新的明确确认重新进入；换目标必须新 Start。每个操作先 GET 最新版本，变化即停止 POST 并清除确认。未知 POST 不自动重发；只读历史成功后，也要重新确认才可执行新的明确操作。服务端原会话、当前授权、原 receipt/期限、目标和版本 CAS 继续决定是否可执行。

页面分别校验运行当前状态、持久状态和最近 `observed_checks`。GET 的历史 attempt 版本允许落后于较晚 Recheck/Cancel 后的运行版本；C POST 成功则必须同操作、运行版本为提交版加二、attempt 版为提交版加一、attempt 编号为前次加一，并与同次回包 `checks` 的十项结果完全对应。`unknown` attempt 可保留十项已提交历史，不能转成当前成功；`requires_revalidation` 仅说明未终态运行仍需服务端当前复核，不是 ready 或可绕过授权的能力。十五个 B 阶段和十项 C 结果分别展示，不用 Status、DMS Read、连接或 SMTP 250 填补 canary、存储、上游或最终投递证明。

| 请求 | 原服务端 context / write | 浏览器单请求等待 | 动作前读取加 POST |
| --- | --- | --- | --- |
| B Start | 35 / 35 秒 | 40 秒 | 单一 Start；不自动续接 |
| B Recheck | 35 / 35 秒 | 40 秒 | 30 + 40 秒 |
| C Checks | 135 / 140 秒 | 145 秒 | 30 + 145 秒 |
| B History / Cancel | 20 / 25 秒 | 30 秒 | Cancel 为 30 + 30 秒 |

这些是页面请求账单，不是实机 scope 准入预算，也不延长 B 60 秒、C 120 秒、A 25 秒、Source 30 秒或运行 15 分钟的原界限。每次请求的 fetch 和响应体消费共用其浏览器截止，非 2xx 响应仍正常消费后按固定状态处理；原始内容不显示。页面离开后 generation 失效、AbortController 取消及拒权清空阻止迟到回包恢复确认。所有可见数据通过文本节点输出，只保留最小公有投影，不写浏览器持久存储。新增受控 UI 与真实服务路由/嵌入组件测试不替代真实 LDAP、Full Console、PG、来源、DNS、D/E、公网及首次启用验收。

### 显式授权的单次原生验证邮件（v36）

schema36 在既有 B 运行/效果账本上追加 canary 状态，旧 35 项迁移不变。`POST /api/setup/verification/canary` 只接受操作编号、保存修订及 source/mailbox/address/recipient，服务端核实当前管理员、原会话和实际邮箱/地址归属后，固定一位收件人的不可变同意与一次消息材料，再执行原 A 运行绑定。它不立即发信。完全相同的操作重放只返回已有历史，不自动续接捕获、准备或发送；不同参数不能复用操作编号。独立 `/prepare` 与 `/send` POST 使用原操作和当前版本，保持同源 Origin、严格字段及新鲜人员权限检查；浏览器不能提供 SMTP 地址、凭据、完成 proof 或成功布尔。

发送仍受原 B 60 秒效果租约、原运行及宿主 receipt 到期约束，重新验证不能续期。实际发送前再次完成 A25 观察，随后重新检查当前管理员，才允许原 once CAS 从 planned 进入 started；A 后撤权不能借用先前权限签发或发送。私有专属 SMTP credential 最多 90 秒，并受原授权边界约束；在实际 SenderGrant/freshGrant 与额度事务的正常路径中，还必须匹配唯一 scan、sender 和 recipient 的持久 CAS。该凭据不能被普通发信复用，也不会把其他凭据当成验证操作。未确认的提交、已开始/过期/未知意图都不能生成第二次发送许可。

SMTP client 仅由已准备的私有 `cfg.DMS` 和 CA 构造，固定实际 DMS 的 587/STARTTLS，验证服务器身份并要求 TLS 1.2 以上，通过原 XOAUTH2 授权执行一组 MAIL、RCPT、DATA。消息由服务器生成，受 256 KiB 和 20 秒固定窗口限制，不接收任意正文或终点覆盖。DATA 后的原生 250 只证明该次原生提交已受理；逐收件人的后续事实沿下节 R074 的独立原生观察路径记录，不宣称已到最终收件箱。明确拒绝、响应丢失、未确认提交和记录失败分别保留其安全状态；未知结果不自动重发，终态记录与专属凭据撤销遵循同一持久边界。

三个 canary POST 使用专属 140 秒请求上下文和 145 秒写截止，未改变全局 HTTP 截止或原 A/B/SMTP 子窗口。`GET /api/setup/verification/canary` 仅在现有真实人员鉴权外围读取已保存历史，不捕获新宿主状态、不发送，也不由读取延长授权；响应不公开私有凭据、lease 或 dispatch 标记，`enabled`、`can_enable` 仍为 false。独立验证邮件页面按下述合同接入这些 API，正向首次启用仍未完成。

T115 已登记原 40 分钟合同范围。现有证据是 D 的 8 个顶层、65 个子例增量结果，以及正常路由、私有配置构造、专属截止和真实 Store 调用接线的 4 个顶层、34 个子例；A 后撤权时序的旧负例失败保留。四项专用真实 PostgreSQL 门禁已编译但尚未执行，受控 SQL/SMTP transport 不能代替实际 PG、原生服务、公网往返或冷恢复。此实现不关闭 R065/R070 或整体验收。

#### `/setup/canary` 的明确同意与历史恢复

`GET /setup/canary` 使用与 `/setup` 相同的新鲜管理员检查及独立 CSP 页面。页面首次加载实际读取 `/api/setup`、`/api/mailboxes` 和 `/api/ingress`，因此首次加载包含正常来源状态观察，不能整体称作只读历史查询。发送选择限于当前用户可用邮箱的实际地址和 active 来源；直接收件使用空来源选择。已保存草稿必须包含已确认的限制，页面不接受任意 SMTP 终点、秘密输入或浏览器提供的完成证明。

“准备验证”和“发送一封邮件”是两个明确动作。准备时，浏览器仅在内存绑定完整已保存草稿、修订、操作编号、本人发信选择、来源、收件人和勾选同意，向 `POST /api/setup/verification/canary` 提交正常字段。服务端新操作完成持久准备和 A 绑定，但不发送；页面随后读取 B 运行与 D canary 历史，不自动调用 `/prepare` 续接丢失响应。Send 仅在原同意仍匹配、未到期且当前记录允许时发送操作编号和版本，保留服务端重新鉴权、A 复核和一次效果 CAS；客户端 150 秒上限不改变原 140/145 秒或任何子窗口。

两个历史 GET 必须返回同一操作和相同版本，B 运行恰有一个 `outbound-canary` 效果，且该效果 ID 在全部效果中只出现一次并精确等于 D 的 `effect_id`。运行状态及效果状态必须对应。唯一额外接受的历史投影是 B 效果已开始而 D 因 `effect-outcome-unknown` 显示未知；它不能重新启用 Send。缺字段、重复效果、版本或状态不一致时丢弃两份视图并显示未知，不合成接受或失败记录。Send 回包也须匹配请求前固定的效果 ID，版本不能倒退。

浏览器在发出 Send 前锁住本次发送；失败、未知回包或后来的正常历史读取都不能解除这一锁。“读取已记录历史”只调用两个受当前真实人员鉴权保护的账本 GET，不触发宿主、来源、效果 claim 或发送，也不续期；重新打开页面不会从历史重建发送同意。开始新的验证必须显式建立新的操作与同意，不能作为原未知发送的自动恢复。权限拒绝及 `pagehide` 清除内存同意和收件地址；离页还清除操作编号、使迟到回包失效并中止浏览器请求，但不回滚服务器已开始的发送。页面不使用浏览器存储保存这些选择。

页面只用固定安全文字和文本节点显示状态，始终把公网收发标为未验证。DATA 后的本地 250 仅映射为原生提交受理；`/outbound-delivery` 链接仍受本人邮箱授权，后续事实必须来自独立原生观察。页面受控响应回归与真实管理员/PG/SMTP/新制品验收分开记录，不由 UI 成功推定 R039、R065、R070 或整体验收通过。

### 逐封、逐收件人的原生发信证据

迁移 35 只追加 `outbound_delivery_*` 表，旧迁移和 `smtp_submission` 的授权/额度含义不变。Rspamd 使用实际 SMTP envelope recipient 向量；正常 `SenderGrant`、目录/本地授权复核及额度事务之后，将真实 credential ID、原始 owner/mailbox/session/epoch、scan ID 与独立 DMS 原生观察绑定。绑定须匹配同一原生 SASL birth 的 queue ID 与专属 SMTP login；它不以 From、Message-ID、退信正文或时间上“最新”的队列记录推断归属。D 的专属 canary credential 另在原额度授权之前执行一次精确 scan/sender/recipient 持久 CAS，普通凭据不因此获得额外权限。

DMS 只读取固定原生日志，核对真文件身份、单链接、权限和完整已读前缀。一个观察进程代际保留有界实例、碰撞集合与事件游标；重启或不可连续证明的日志产生新代际。历史日志只建立碰撞保护，不产生旧消息的正向归属。`bound` 仅表示同一 queue occurrence 已绑定；重复地址仍按原 ordinal 永久保留逐收件人未知，即使 qmgr 去重后能证明整封邮件进入本地队列。收件人展开、缺少排队记录、相互矛盾或无法唯一关联的结果同样不成为逐收件人成功。

收集事务使用独立 60 秒租约，将精确事件、原生游标与持久投影原子提交；收集窗口至多 20 秒，正常每 15 秒观察，不拥有 SMTP 或队列控制。原生临时失败仍由原生队列重试。丢失提交回复只导致下一次按数据库实际游标观察，不重放 DATA。新注册与收集使用共同状态行的锁顺序，避免双方均提交但漏关联；后续 credential 撤销不删除授权时已固定的历史证据。日志缺口或代际变化令未完成收件人未知，不能跨代际只凭 queue ID 恢复正向归属。

公开 `GET /api/outbound-delivery?mailbox_id=…` 是持久数据读取。它在读取前后检查同一真实会话、当前目录/投影/邮箱 epoch，数据库同时限制当前 mailbox owner 与记录的原始 owner；没有管理员越权分支。分页只返回该本人邮箱中的不透明记录 ID，响应不公开 credential、SMTP login、queue ID、scan、内部 occurrence、原始日志或服务器回复文本。界面只使用固定八语言标签与文本节点，区分当前观察新鲜度、历史原生事实和未知，且不提供重发按钮。

页面对非成功 HTTP 响应读取并丢弃同一响应的正文，然后进入原有 `unavailable` 分支；正文读取失败，包括触发原中止信号时，仍使用原有失败处理。页面不渲染错误正文，也不追加 GET。原 25 秒中止信号保持有效，因此不可用提示可能等待正文读取结束或原中止信号触发。此处理不改变本人邮箱的数据权限，也不把拒绝响应转换为成功。

本节描述实现合同。新的纯组件、受控 UI、真实 PostgreSQL 升级/并发与正式原生端到端验收分别登记证据；旧聚合统计、旧 T100 或旧发送成功不替代迁移 35 与逐收件人新路径的验收。

### 跨 Mail／Portal 的显式移交协调

R068 的专用协调器与普通地址维护分离。`GET /api/address-transfers` 读取本管理员的持久操作；`POST /api/address-transfers/review`、`/confirm` 和 `/step` 只接收操作编号、版本、明确动作及确认。公开视图来自数据库已保存的完整 tuple，私有 effect、来源证明、Portal 授权引用和会话引用不向浏览器公开。迁移 37 仅追加 `address_transfer_operation`、`address_transfer_effect` 和 `address_transfer_step`；已启动的相同步骤具有唯一约束。锁顺序为稳定排序的 owner、实际会话、操作、effect，外部调用不持数据库锁。GET 的操作查询使用只读事务，但外围真实目录鉴权及既有 `DenyPerson` 安全撤销仍可能访问 LDAP、写安全状态或撤销 cookie。

Core 的目的专属票据绑定精确 workspace、source、target、action 和请求体摘要，15 秒有效、最多 128 个、只消费一次。Mail 仅通过原 Unix socket 取得 `mail.address-transfer.issue` 或消费 `mail.address-transfer.authority.consume`；Portal 通过正常 HTTPS Core 使用独立的 `mail.address-transfer.consume`／`mail.address-transfer.authority.issue`。配置要求同一工作区中的精确双方 grant 和匹配控制台权限组；机器票据不能替代人员授权。双方使用固定正常 HTTPS origin 和受信 TLS，禁止重定向、转发人员或服务 token，私有回调不接收浏览器 cookie。公网入口拒绝其他所有 `/internal/` 路径，仅允许 Portal 以 POST 调用 `/internal/mail-address-transfer-authority`；该调用不携带服务凭据，仍须通过一次性Core票据和实时人员权限检查。

Mail 审阅先把完整内容存入 PG，再次核对当前 Mail 会话后，通过独立的 `review` 票据动作将 PG 返回的同一份审阅绑定到门户操作日志；摘要匹配后才返回成功。`review` 只允许在 `prepared` 阶段绑定，不创建人员、不确认，也不更新或延长授权。绑定失败或响应丢失时返回 `409 transfer-portal-review-required`，以同一操作编号重试；相同内容只读回，不同内容或已变化的目录版本仍按冲突拒绝。门户须明确确认已绑定的审阅，随后 Mail 的 `authorize` 只核对绑定和确认，不再写入审阅。Core、Mail 和门户必须配套更新；旧版 Core 或门户不支持 `review` 时，审阅不会返回成功。

两端分别重读真实当前会话和目录人员，以稳定 GUID 交叉确认同一操作者。Portal 的反向 `authority` 回调由 Mail 依原 operation、effect、review、原会话和 consent epoch 重读当前 Mail 权限、邮箱 epoch 及配置；每次实际 LDAP Add／Modify 前都必须成功。原确认最多 90 秒，短证明最多 5 秒，Core 票据不能延长它们。慢预检或撤权会安全拒绝，不以新的本地时间替换旧观察时间。CreateBind 仅由 Portal 持有。

撤下开始时，Mail 把经替代地址观察绑定的完整旧箱投影存入同一效果记录。撤下读回确认后，记证和后续效果准入与 Portal 回调可沿用原同意，仅限实际投影与邮箱授权代次一致、至少推进一次且投影已应用的情况。当前投影的指纹必须由原投影、同一撤下效果 ID 和原操作的实际目录读回精确重建。仅旧别名的保留状态、撤下效果 ID、地址版本和对应的邮箱目录版本可变化。缺少实际读回、替代默认地址或其他配置变化均拒绝。旧数据缺少撤下前投影时仍按原代次匹配规则判断。原会话、双方同意和各自截止维持原值，旧访问许可仍受邮箱新代次约束。数据库迁移不变。

旧址声明移走后，目录同步会把它从旧箱投影中移除，代次再增加一次。`transfer-claim` 准入时，Mail 在持有邮箱和投影行锁的事务中保存当时完整的旧箱资源、授权代次和同意代次，确认读回后才把同一移交记录写入该效果。`create`、`confirm` 和 `complete` 及其 Portal 回调只接受已应用且不含该地址的投影；沿用原同意时，代次须大于保存值，完整指纹须等于保存资源仅去掉该已撤下声明后的结果。其他变化、撤权、过期或缺少保存内容均拒绝，原会话、双方确认和截止保持不变。投影未完成时，Mail 在任何人员授权和收件检查前最多只读等待 30 秒，仍未完成则返回 `409 transfer-mailbox-update-pending`；此时没有效果开始，可重试同一步骤。每步开始前仍重新获取绑定当前投影的收件证明，不沿用旧证明。升级前未保存旧箱资源的操作，须在旧箱投影完成后由双方重新确认。无需数据库迁移。

`withdraw` 撤下旧址后，旧箱已打开的网页邮件、IMAP 等会话由后台撤权任务关闭，失败时数秒后重试。证明要求这些任务全部完成，因此 `record-proof` 在接收观察和效果开始前同样最多只读等待 30 秒；仍未完成则返回可重试的 `409 transfer-mailbox-update-pending`，不会开始效果。此前在撤权未完成时发出的 `record-proof` 会在效果开始后被拒绝并留下结果未知的效果。

撤下或声明移走后，旧箱代次可能推进多次：对账器可能先看到目录两阶段写入的中间状态并暂存一次投影，或在 DMS 读回丢失后重新确认同一投影。每次推进都已关闭旧访问许可，因此上述沿用原同意的判断只要求代次增加，授权依据是已应用投影的完整指纹精确匹配。此前要求恰好推进一次，这种时序下 `record-proof` 会永久返回 `409 transfer-changed`，移交停在 `withdrawn`。

审阅对确定的拒绝返回 409，不再与暂时不可用混用 503：门户明确拒绝该准备或准备不是 `prepared`／地址不符时为 `transfer-preparation-invalid`；目录判定地址为系统主地址或受保护地址时为 `transfer-address-protected`；独立箱交出默认地址而替代地址不是同箱另一个有效别名（即唯一默认地址）时为 `replacement-default-invalid`。门户或目录无法确认时仍返回 `503 transfer-not-confirmed`，可稍后重试。地址维护接口 `POST /api/addresses` 维持原约定：已受理并记审计的请求返回 200，正文 `directory` 给出 `saved`、`conflict`、`protected` 等结果。

默认替换和撤销继续使用现有 `additional.default`／`alias.remove` 的版本化目录请求。未知回复只能以原请求、actor、GUID、策略、LastResult 和版本的完整回读确认，不能根据碰巧相同的最终地址状态推断成功。原 `RecordAddressWithdrawal` 仍要求 DMS 与来源/公开规则的真实关闭证据；新只读观察覆盖完整有界规则分页、来源代际、旧地址缺席及剩余默认地址，不能调用 Prepare、Synchronize、provider 写入或发送。无来源／direct-only 场景暂不能满足该移交证明，外部 403 也不会被本地模型替代。

目录声明的所有权变更是一个旧版本 CAS，保留原 ownership history，并指向 Portal 已持久准备的精确新 owner、mailbox 和 creation operation。门户的 `StartCreation` 原子选择唯一 User Add，随后分段确认 objectGUID 和完成目录资源；已经 started 或结果未知不能重新 Add。已接受的旧来源邮件仍指向原 mailbox，旧邮箱、草稿和 Roundcube 不迁移。完成目录操作不产生 `ready`、发送验证或首次启用证明。

新端点分别设置独立请求／写出截止：Mail POST 为 700／710 秒，history GET 为 55／60 秒，反向 authority 为 40／45 秒；Portal prepare 为 260／265 秒，browser read/authorize 为 65／70 秒，peer inspect/recover 为 180／185 秒，peer authorize 为 85／90 秒，peer commit 为 540／545 秒。原 LDAP 的单次连接、bind、操作各 10 秒、OIDC 每次 10 秒和既有其他端点截止均未缩减。真正 effect 额外受原 90 秒确认截止约束；这些外层上限不是授权续期或保证完成时间。Mail 未确认 effect 的持久负尾最多 5 秒，包含在 10 秒写出余量内。

T116 的新增组件、五项受控浏览器检查、真实 PostgreSQL，以及双控制器、真实 AD、来源关闭和旧邮件归属的业务端到端证据，在配套计划中分别记录，并保留各版本结果、原始失败和完整预算限制。完整的双控制器 AD／来源业务端到端验收仍未完成；纯模型、配置成功和目录 readback 不能单独关闭 R068 或整体验收。

### `/setup/inbound` 的逐项确认和历史恢复

独立页面沿用 `setupAccess` 当前管理员检查及同源 CSP。入口读取 `/api/setup`、本人 `/api/mailboxes` 和 `/api/ingress`；后者包含正常来源状态观察，不能将整个页面首次加载称作仅数据库历史读取。选择只使用 ready 本人邮箱地址与 active 来源的实际 ID、generation 和域。Start 再读保存修订及完整草稿，随后只提交 `operation_id/revision/source_id/mailbox_id/address/stimulus_mode`。操作编号沿用真实 B 格式 `verify-` 加 32 位小写十六进制，浏览器每次明确 Start 生成一次；不接受 nonce、receipt、凭据、任意 SMTP 终点或完成证明。

`automatic-public-mx-once` 与 `source-chain-external-eml` 为不可变模式。新 Start 只记录运行绑定，其返回记录的 `effects` 必须为空数组；首个 `prepare` claim 才创建 `inbound-canary` 效果行。API 对已有操作的幂等回读可包含历史效果，但页面的新 Start 不将其接受为新的同意。Start 返回 B 记录后必须读取 `GET /api/setup/verification/inbound?operation_id=…`，不能从 B 的状态推导后续许可。页面只接受有界、完整的 inbound 字段、固定步骤/状态及不重复的 `permitted_actions`、`reconcilable_actions`。同一操作的 source、generation、mode、已出现的 canary ID 必须保持；run version、gate version 和 checked time 不得倒退，原 expiry 不得延长。未知字段或动作形状不授予能力，未知原因只显示本地固定通用说明，原始错误不进入 DOM。

当前页 Start 同意与每一步的确认勾选分开保存于内存。准备、来源路由、目的地、公网规则、公网发送、激活、取消、两个关闭动作和手工下载均为单独按钮，没有自动步骤链。每次点击先重新 GET 原操作；若 version/gate 已变化，清除勾选并显示新观察，不将旧确认套用到新版本。实际 POST 只带原操作、读到的 version、gate_version 和不可变 mode，仍由后端重新鉴权、观察和 CAS。`permitted_actions` 只是该数据库快照中可申请的动作，不是缓存授权。任何已发出的效果动作在本页都不会再次提交。

不明确 POST 回包先显示未知并仅保留历史/已列出的只读 reconcile。reconcile 只提交原操作和原动作名称，不新增 CREATE、DELETE、SMTP 或原始许可；紧凑的 reconcile/closure 回复之后必须重新 GET，不从回复合成动作数组。公网发送的唯一同页收敛例外要求原 Start 同意、相同 canary/目标/mode 和未延长 expiry 都还存在，且新的历史明确原 `public-send` 步骤为 observed、服务器当前允许 activate。所有旧勾选仍清除，用户需重新明确选择 Activate；public-send 永久保持本页已提交标记。unknown/issued、不同 child 或缺失同意均不能激活。重新加载、导入编号或历史读取本身不能恢复原始创建/发送/激活同意。

取消和关闭不依赖已过期原许可的续期，但必须由当前历史明确列出且再次确认。取消只撤回本地许可；关闭仅缩减本次拥有的来源/公网规则，保留借用规则的实际观察。closed/activated 不允许取消或新的创建。历史 `source_chain_verified`、`public_path_verified` 分层显示，native stored 与 processed 分别标注，整体 enabled 始终为 false，不能用某层正事实替代 Mail 全部就绪。

手工模式的 `download-message` 才能 GET `/message`。响应必须为固定 `message/rfc822` 附件且不超过 4096 字节；页面将其作为短寿命 Blob 下载，不解析或显示 challenge，不保存到 localStorage/sessionStorage/URL。自动模式不会请求 raw。Blob URL 在触发下载后撤销，离页立即撤销剩余 URL 并清除同意、操作、版本视图和所有等待控制器；晚到回复受页面 generation 检查丢弃。浏览器中止等待不能解释为服务端效果已取消。

客户端上限保持在已冻结服务器请求/写出截止之外，不缩短任何子窗口：

| 操作 | 请求 / 写出（秒） | 浏览器等待（秒） |
| --- | --- | --- |
| Start | 90 / 95 | 100 |
| History、ManualEML | 25 / 30 | 35 |
| prepare | 135 / 140 | 145 |
| source-route、destination、两个 close、reconcile | 260 / 265 | 270 |
| public-rule、public-send | 330 / 335 | 340 |
| activate | 195 / 200 | 205 |
| cancel | 35 / 40 | 45 |

每个按钮仍受当前服务端原始到期及足够剩余窗口限制；这些等待上限不会延长许可。新增 T119 UI 仅登记为候选受控 DOM/API 范围；它不代表 schema38 PostgreSQL、公网 DNS/Cloudflare/SMTP 或实际部署验收通过，既有 R068、R074 和整体未完成边界保持。

### 明确来源切换管理页（R062 / T120 草稿）

`/setup/source-switch` 以当前管理员权限读取实际部署来源，允许输入两个来源共有域名内的 1–5,000 个唯一小写地址。公开请求只含原操作编号、旧/新 source 与 generation 和地址；服务器自行锁定邮箱归属、claim、投影、授权 epoch、发布观察与受管 provider 原记录。UI 不提交 owner、provider rule、宿主 handle、租约或成功布尔，既有 E 收件验证页面及其许可边界不变。

普通协调器通过 `IngressNormalRouteSelection` 在 repeatable-read 只读事务中核对已部署 source/generation、模式、域名、结构指纹与当前来源启用门禁。对 draining 来源以及与其共享域的 active 目标，本地范围取“数据库已知仍开放、经认证远端仍开放、当前地址声明仍有效”的精确 tuple 交集；它不复活远端已关闭路由，也不因配置模式扩大目标。未配对的普通 active 来源保留原来的新地址发布流程。

已激活来源的 publication 观察在 Core apply、Mail 或 Postgres 重启后会失效且不自动恢复。此后该来源暂停：继续接收已确认地址的邮件（收取时逐封复核地址声明，已撤权地址在本地拒收），但不发布新路由，也不撤下云端旧路由，直到重新验证。暂停只影响该来源自身，其他邮箱投影照常确认。draining 来源不会再验证，暂停不计为依赖失败，其云端旧路由在下线该来源时清理；active 来源记为待验证（`mail-source-activation-pending`），依赖检查在此期间显示失败。

Local 与 Public 分别计算：原 Worker 的精确 ID、已观察指纹及时间，或已创建 Forward 规则的原 tuple 与声明历史，才构成已有公开事实。关闭本地路由不会自动删除仍有效的旧公开事实。公开事实未知或 Local/Public 范围不一致时，整次 provider 同步暂停并返回 `explicit-switch-pending`；不能把省略地址解释为删除许可。只有所有适用本地同步均已成功，且没有认证、网络、存储、上下文、配置或数据库错误时，该等待状态才允许确认本地投影，不表示公网就绪或切换完成。

账号或邮箱 disabled、以及投影 pending 本身不撤销原有有效收件声明；地址 retained/removed、owner/claim 改变或权威目录确认资源不存在才会缩减对应范围。只读选择不提供任何写许可，不调用目标 Prepare、目的地创建或切换预检；真实变更仍须现有 Stage/Issue 的当前权限、epoch、lease 与精确 provider 身份守卫。组件正负对照与独立 PG 结果按各自冻结输入记录，不能合称最终部署或公网验收通过。

读取 `/api/ingress/switches` 或 `/api/ingress/switch?operation_id=...` 只查看切换数据库记录，不启动 provider 工作；外围管理员目录鉴权仍会执行。来源选择另用正常 `/api/ingress` 状态读取，不能把这项来源观察说成纯数据库查询。每个地址只显示当前 `allowed_actions`，每次明确点击都重新 GET 原记录，版本/不可变目标变化即清除确认。新变更使用独立随机 `step_operation_id`；`reconcile` 则必须使用原 Step 的公开 `operation_id`（不是内部 `step_id`），配当前 request version，只核对已经发出的原效果。

GET 的原 request/write 为 25/30 秒，POST 入队为 80/85 秒；浏览器分别等待 35/90 秒。真实后台变更窗口按动作保持 300/300/360/360/240/300 秒，独立只读核对保持 180 秒，均不因浏览器重新读取或断开而续期。202 只代表已记录/接受，不能改写为完成；GET 不发工作，不自动轮询或执行下一步。核对记录展示 `reading/observed/history-only/failed`、原请求版本及 `advanced_child`；history-only 不表示地址推进。

回复丢失、HTTP 错误、版本漂移与离页均不会重发原变更；同页保留原公开 ID 以供核对，凭据、provider 回包及内部 claim 不进入 DOM 或浏览器持久存储。401/403 清除当前可见权限和确认，晚到回包不能恢复页面状态。T120 仍为候选受控 UI 范围，不外推真实 SQL39、公网切换、正常重启或完整 R062 通过。

### T122 owner、浏览器交接与正常关闭边界

本候选将 MAILMOD-T-122 限定为 R065/R070 的检查、历史、明确复入及权限相关子句。一次固定序列为普通人员 capture、管理员 capture、实际 checks observer；原进程预算分别为 140、140、1775 秒，每项保留原 30 秒进程清理和 20 秒返回包络。三个任务共用 CASE4 的累计 30 秒工具检查，不为每个任务重置。浏览器层总计 2235 秒。原 B 900 秒仍为 865 秒逐步操作加 35 秒账务，五次验证 POST、六次验证 GET、C 135/140 与 B/History/Cancel 窗口不变；240 秒 capture freshness 是额外门禁。

完整候选调用账为 `185 + 10120 + 20 + 305 + 15 + 1945 = 12590`，独立 post-release 为 450 秒。最后一次原 common-job poll 的 20 秒另列，15 秒 completion 是 bridge join、实际父 worker 终态、hash、fsync 与返回的共享额度。私有导出保持 300 秒，含完整 tar 成员比较及其中一次 5 秒 ACK；新 export 使用 Popen、原 675c 精确出生身份和有界 wait，超时不向该进程发信号、不重放。原正常关闭的 1945 秒及 450 秒后置保留，只有原有 normal-close SSH timeout 仍按原许可处理本地 SSH 客户端。

只有唯一执行者观察到 default supervisor 的真实外层工具终结、原 exit 0 或 1 及 `normal_close_ready=true` 输出后，才可另外调用 closer。worker 私有 summary/result 或缺少 inspection 文件不能替代该外层回执。已知 capture exit1 保留为失败，但少于完整三个任务不自动恢复或关闭；observer 或后续 guest 断言失败仅在完整三任务、原草稿/Config/Secret 正常恢复、Full 停止、证据导出与 ACK 均确定时允许保留 FAIL 正常收尾。未知写入、body、fsync、进程、工具或 ACK 阻止重放和自动 close。零例仅接受确实从未派发且路径、意图及精确进程全部不存在，不以空账本代替证明。


### CASE4 浏览器工具与正式运行副本

逐封结果的浏览器验收在下一次真实运行前，绑定固定 Node、Chrome、Playwright 和 Python 的实际输入。T118 三个独立 scope 与 T122 分别使用自己的一份累计 30 秒工具检查账，不能逐次重置；它与原浏览器操作、清理及返回窗口分开计费。新增关闭诊断仅记录完成、拒绝或原 5 秒定时器先完成的固定类别和耗时，不记录任意异常正文。受控试验没有复现历史关闭失败，不能据此声称该真实失败已修复。

仓库中的 T118 guest 与 browser bridge 保留已审的禁用模板；目录中的命令只说明入口。正常 schema39 完整源码和产品先分别冻结，再由唯一 owner 以实际产品、scope 和完整输入摘要生成独立可运行副本，保留整文件逆变证明。公开包源码与该运行时绑定副本明确区分，不将包的自身摘要写回包内源码，也不因绑定常量重新声称业务通过。三个 T118 场景的原完整门为 13665/13660/13090 秒，分别另计一次工具总额 30 秒；带原 65 秒保守启动余量后的实际前置门为 13760/13755/13185 秒。原自然等待 4800、正常关闭 1945 和独立 post-release 450 秒均保持；真正是否能启动只由实际余量决定。

### 当前配置 readiness 与独立收件观察

候选把现有 `ingress_source_activation` 的原始激活、原始公网/原生完整收件链和每分钟运行发布观察连接到 `Store.SetupRuntimeReadiness`。当前发布的 PG 启动代、来源 ID/generation、原运行绑定、草稿修订与完整草稿、最新地址声明及原生投影均须匹配。原始 canary/DNS 证明按它当时的时间验证，当前有效期取现有发布观察；不会把原始 canary 的短期授权到期误作已激活来源永久关闭，也不重新捕获人类收据。`/api/setup/verify` 还保留当前来源、DNS、依赖和最后管理员复核；`/readyz` 使用本进程已经安装的来源身份，不新增公网、云端或 IMAP 轮询。

`inbound_enabled` 仅投影已满足的入站及公共依赖条件。原 C-policy 拆为入站与出站纯校验后仍同时要求两部分，readiness 单独消费对应部分。`outbound_verified` 只来自独立最终收件证明；总体 `enabled/can_enable` 仍要求全部必需检查。通知保持单独状态。前端接受真实布尔结果，保留配置变化与最终授权检查，不再拒绝任何正向结果。

独立收件复用 `/anas-mail` 的私有维护命令边界：

```text
/anas-mail mail-verify-receiver observe /absolute/private/receiver-input.json
```

输入为执行进程本人所有、单链接、非符号链接的 0600 常规文件，最多 16384 字节。只接受 `operation_id`、当前 `version`、实际管理员 `session` 和 `receiver`；后者只接受 `host/account/mailbox/authentication/password/access_token`，认证方式为 `password` 或 `XOAUTH2`，二选一。它不接受原始 MIME、nonce、成功布尔值、外部报告、发送者或目标邮箱替换。会话、密码、OAuth token 及原私有主机收据不进入输出或新持久记录。不得把真实输入放进源码、命令行正文、报告或日志。

该命令必须在正常服务已应用 schema41 后使用，不自行迁移、重启或启动后台 worker。它通过现有受管登录配置和真实目录建立当前管理员权限，核对本人 mailbox grant/authorization epoch，读取同一原始、明确同意且已提交的 SMTP canary，复用 `OutboundDeliveryProofForSubmission` 的 credential/request/owner/mailbox/session/epoch/envelope/from/单收件人精确关联。前后都重新观察原运行主机绑定并复核当前权限。新命令不会发送邮件、授予新的发送同意、修改路由或写入收件邮箱。

命令沿用服务引导顺序。先读取私有输入、身份配置和信任材料，再降权到服务账号，使用该账号持有的令牌向主机复核配置绑定。

外部收件主机须公开且独立于 Mail、Webmail、原生服务和已选来源。使用 993 端口及系统信任的 TLS，单次观察上限 90 秒，每个网络步骤上限 6 秒。登录后仅对 `imap.126.com` 发送固定客户端名称和版本的 IMAP ID，再以 EXAMINE 只读打开邮箱。通常用一次 UID SEARCH 查原 Message-ID 或完整正文随机码。126 的合并查询可能漏报，改为分别检索两项。所有结果合并后必须恰好一个 UID。使用 `BODY.PEEK[]` 读取整封邮件，核对 UID 和大小，确认前后 UIDVALIDITY 一致后退出。无自动重连、重试、STORE、MOVE 或 DELETE。

中继可以改写单一 Message-ID，不能换成另一封 ANAS 验证信的标识。仅当标识被中继改写时，允许日期落在原信生成起 15 分钟内，并支持 UTF-8 纯文本的 quoted-printable 编码。From、To、主题、MIME 版本和解码后的完整正文（含随机码）必须匹配。允许增加传输头。重复关键头、多封匹配、短读取、TLS、权限、原绑定或时效异常均不能通过。

Migration41 仅在现有 canary 行增加一份原始 receiver_result 和记录时间，不新增服务、队列或 ready 开关。事务再次核对原 run version、当前权限、配置/目标及唯一原生证据后，写入原 `upstream-acceptance`/`final-delivery` 分层步骤并增加原 run version。readiness 在同一一致读中选取当前精确配置/主体/地址元组最新的原始结果，重新核对完整 MIME、原生身份、原始截止时间及当前投影；缺失外部结果保留出站未知，不能撤销入站通过。

这些是尚未覆盖产品的隔离候选行为。定向本地协议与状态测试不等于真实 PostgreSQL 迁移、受管镜像、独立接收账号或公网验收。应用时仍须在新的对应制品中实测正常迁移、原 canary 一次发送及唯一原生记录、真实独立 IMAP 持久化，再观察同配置 `/api/setup/verify` 与 `/readyz` 的正向和配置/权限变化后的拒绝；旧 normal40 制品及既有验收记录保持原义。

### 签名通知目标与独立状态候选（schema42）

Worker 与 VPS 发送端使用同一个规范化 HTTPS 地址构造 v2 正文中的 `endpoint` 和实际 HTTP 请求目标。该地址包含 scheme、host、非默认 port 及固定 `/api/ingress/notify` 路径；HMAC 覆盖时间与完整正文，沿用系统 TLS 校验及禁止重定向。接收端从受信 `MAIL_URL` 部署配置计算固定目标，不把请求的 Host、Forwarded 或代理头视作部署事实。v1 仍按原协议登记提示；ACK 继续只确认提示已持久接收，不替代后续元数据处理或原生投递。

Migration42 只向原 `ingress_notice` 追加 nullable `endpoint` 与 `endpoint_signed_at` 及关联约束、索引，原 1–41 迁移内容和次序不变。只有实际完成 v2 签名及目标核验的私有类型回执可写入这对字段；Store 在短时消费窗口内再次核对来源、代次、通知 ID、消息、目标箱及原正文摘要。`ON CONFLICT` 后只读原行，仅对严格匹配原消息、目标及对应版本正文摘要的兼容重试返回 ACK；不相容的消息、目标或摘要被拒绝且不改原行。同一旧 v1 通知的兼容 v2 重试不会补写 endpoint、改写摘要或刷新原时间。旧行继续为 NULL，不凭配置或重试升级。

readiness 复用已验证的当前部署、PG 启动代、草稿修订、来源代次、地址归属和有效发布观察，再沿原 canary、chosen task、原生观察及精确 message/mailbox 关联读取该通知；任意较新的无关通知不能补齐证明。通知读取在入站与独立收件事务提交后单独进行，最多 250 毫秒且不延长原调用截止时间。当前精确 v2 提示已被原消费者接受时，仅通知项为通过；expired 为失败，pending 或读取不可用为未知。页面八语言说明与这些原因对应，通知读取失败不回滚已证明的入站，也不产生出站最终收件证明。

本候选的本地协议、状态与界面检查不构成 schema41→42 真实 PostgreSQL 迁移或公网通知验收。新 PG 选择器已准备但尚未执行；它使用受控外部输入，不能证明实际邮件接收。既有 v1 Worker/VPS 部署及旧通知证据不具备 v2 资格，仍须更新对应制品并对同一真实验证邮件另行观察。源故障提示、退避、幂等和原文留存语义保持独立。

### 纯 NAS direct 原始外部收件与当前消费（schema43 候选）

本分支对应原 R065/R070/R073 和 T020/T021/T037 的直接收件边界。schema43 在不改动 1–42 字节的前提下新增 `mail.setup_verification_direct`，关联原 B run/effect、管理员/会话/草稿/目标投影、原邮件、原 DNS 绝对有效期、一次观察 lease，以及原始 DMS proof。通知仍由独立 schema42 负责；direct 不伪造 cloud source、notification 或最终出站收件。

正常配置入口使用 `modules.mail.native_inbound` 原 JSON descriptor 的可选 `receiving_mode="direct"`。Hook 正常 calculate/render/restore 将相同完整 descriptor 交给 Go/DMS，拒绝与云 sources 混用。Core snapshot 只在受保护 env、Go identity、DMS descriptor 一致时输出 `NativeDirect`。原 `mail.verification.read` / Full-state service API 扩展 `mode="nas-direct"` 的 publication scope；该请求的 `source_id`、`generation` 必须为空，服务端仍须读出实际 direct 声明和空云来源。所有原 deployment/config/Secret/runtime 版本、原 A receipt、60 秒观察期和 terminal 不复活规则保持有效；read grant 不提供任何配置写权限。

正常 `install-native-admission` 生产入口只在 Postfix 已停止时处理 direct 服务转换。受保护 descriptor 必须通过原 Validate，实际完整旧 smtpd 集合必须仅以 `smtpd/pass` 替代目标集合中的 `smtp/inet`，且旧 frontend/pass 必须符合已确认的 DMS 16 原服务形状。它保留旧 smtpd 参数，将 `smtp/inet` 改为 smtpd 并移除旧 pass，逐项核对其他 master 服务未变；已满足完整 direct 集合时不改 master。未知额外服务、失败或读回漂移均 fail closed，不写安装 seal，也不自动重试修补。原安装父预算 60 秒、原命令子预算 3 秒保持；原安装完整配置核验、正常启动及运行期覆盖检查保持，观察器不能调用这个配置生产步骤，也不会在停止状态下提前 reload。

容器重启（主机重启或 `docker restart`）时，docker-mailserver 保留已改写的 Postfix 配置，但跳过 `user-patches.sh`；旧安装 seal 绑定上一个容器实例，原生 admission 监听器因此不会启动，入站 SMTP 全部暂时拒绝。入口的 `prepare` 在 supervisord 启动 Postfix 之前检查 DMS 重启标记 `/CONTAINER_START`：标记存在且启用原生入站时，执行同一个 `install-native-admission` 生产步骤，按当前实例重写 seal；新容器仍由 `user-patches.sh` 在 DMS 初始配置之后安装。重装失败只写错误日志，不中止容器：入站 SMTP 保持 tempfail，`/readyz` 报告不可用，IMAP 等其他服务照常运行。

原生准入记录不再无限保留。DMS 每 15 秒、每次读取原生接收证据前以及每次新准入前，增量读取 `/var/log/mail/mail.log` 及轮转后的 `mail.log.1`，只采信 `postfix/qmgr` 的固定 `<队列 ID>: removed` 记录。队列文件被删除后（已投递、退信或被删除）不会再投递，对应准入记录即被释放，序号不回退。读不到或漏掉的日志只会让记录继续保留，不会误释放。因此 `max_admissions` 限制的是同时未完成的入站邮件数，而不是累计收件数；超出时仍返回暂时失败，由发信方重试。原生接收证据中的 `retained_unknown_admissions` 因此可以小于 `sequence`。

原生接收证据不再要求每个声明的 SMTP 服务都有当前 Postfix 进程的实时队列快照（队列见证）：正常邮件不到一秒即投递完成，生产中取不到这种快照。固定内部收件人改写改由安装封印（绑定当前容器实例）以及读取时重新核对的 Hook、监听和配置指纹保证；已有的队列见证仍须逐项精确有效。只要还有收件人为待移交地址、Postfix 尚未完成的准入记录，DMS 就不给出接收证据，移交步骤返回可重试的 `transfer-receiving-coverage-required`，待这些邮件投递完成并被释放后再继续。DMS 观察结果中的 `queue_contract` 相应改为 `configured-fixed-recipients`。

安装服务级 milter 宏列表时，Postfix `postconf -P` 不接受值内空格；生产入口先移除该项旧覆盖，读回单个服务，再以 `postconf -M` 的 `-o {name=value}` 形式写入，保留该服务的其他参数。无空格及空值仍用 `-P`，原完整读回核验与安装时限不变。

正常安装还显式置空 `virtual_alias_domains`，由 `/etc/postfix/vhost` 确定托管域，地址别名仍通过 `virtual_alias_maps` 重写。Postfix 没有 `pid_directory` 配置参数；运行身份继续读取固定队列目录下真实的 `pid/master.pid` 并核验 master 进程，不能依赖不存在的参数。

DMS 的最小能力集合还需 `SYS_PTRACE`，供原生收件在容器内跨 UID 读取 Postfix 的 `/proc/<pid>/exe` 与文件描述符并核验进程身份；否则正常收件过滤器握手会关闭连接。能力仅授予 DMS 容器，仍保留 `cap_drop: ALL` 和 `no-new-privileges`，不授予宿主 PID 命名空间或 privileged 模式。

Native 代理兼容 Rspamd 4.1.5 固定的 `0x000ff080` 中间事件 no-reply 掩码及原逐项回复模式。Postfix 侧仅协商保留首空格，仍发送完整 CONNECT、MAIL、RCPT、头、正文与 EOM；代理核验并转发中间事件后返回 continue，不据此预留或认定收件。EOM 必须等待真实 Rspamd 接受/拒绝，再执行原身份、配置、收件人、正文及队列边界；断链、EOM 前意外回复、重复最终回复及其他协商位均关闭连接。监听枚举排除 master 已连接的数据报 IPC；版本检查仅兼容实测同一警告的裸命令名与绝对命令名前缀，其他诊断仍拒绝。正常安装失败只记录阶段名，不包含配置或凭据。

SMTP 连接回调的 `{daemon_name}` 与最终 EOM 的该宏属于不同执行阶段。生产入口保留每个 SMTP 服务的独立连接标识，并为现有 `cleanup/unix` 显式设置 `anas-native-cleanup` 及完整 EOM 宏。运行期将连接标识与真实 UNIX peer 的 SMTP 服务绑定，EOM 另核对 cleanup 标识和消息队列宏；不得把 cleanup 阶段错误地当成 SMTP 服务阶段，也不得省略任一阶段的校验。

受限命令沿现有 `/anas-mail` 维护入口运行：

```text
/anas-mail mail-verify-direct prepare /absolute/private/prepare.json
/anas-mail mail-verify-direct observe /absolute/private/observe.json
```

输入须为执行用户所有、单硬链接、0600、无符号链接的规范绝对路径文件；命令读取输入和启动配置后切换到服务账户，输出 EML 的目录须归服务账户（容器内 UID 65532）所有、权限为 0700，文件以 0600 独占创建且不能覆盖。`prepare` 仅接受 `operation_id`（原 `verify-` ID）、`revision`、`session`、`mailbox_id`、`address`、`stimulus_mode="nas-direct-external-eml"`、`message_file`。`observe` 仅接受同一 `operation_id`、prepare 返回的 `version` 和当前 `session`。会话不得放入命令行或日志；接口没有 report/proof/receipt 导入字段。两个动作都沿原管理员会话、LDAP 管理组和精确本人邮箱授权核验。准备阶段先读实际运行绑定并执行原公网 DNS/逐地址 CA 检查，才持久化原随机完整邮件并导出 EML；标准输出仅含非秘密状态、版本和原到期时间。

管理员自行从外部网络将导出的 EML 原样发送一次，再在原有效期内执行 observe。选择手动模式不产生资格。DMS 的现有认证 UNIX smtpd 通道先绑定 root-owned executable、原 master/进程 birth、服务名和静态配置 seal，再记录 CONNECT 的数值公网 peer/端口及同一事务中 smtpd 在 MAIL 阶段提供的 TLS 宏。direct 禁用并读回 global 与 `smtp/inet` 的 XCLIENT/XFORWARD/proxy protocol 地址代报入口；拒绝私网、loopback、link-local、保留地址、已知本机接口和当前 NAS 公网 MX 地址。客户端不能注入原受保护 admission header。原 canary 全 body 必须对应唯一受保护 admission；Dovecot 以其原 nonce 查询唯一 GUID，完整读取 MIME、校验原字段和 body，再查一次同一 GUID，并重读 runtime 和当前 pin。重复、改写、过期、投影漂移或缺少 TLS 均 fail closed。

导出验证信前，Mail 通过经过认证的 `/v1/native-direct/canary/register` 向 DMS 登记验证信。DMS 在内存中各保留一份待验证和已观察的证明，仅为匹配的验证信保留准入证据。队列释放照常归还容量。重复匹配使证明失效，DMS 重启后须重新验证。已应用的投影可能保留邮箱初始 pending 状态，仍须核对当前收件人和准确的邮箱身份。cleanup 在 EOM 提供队列标识。安装前若进程尚未退出，每隔 100 毫秒复查一次，最多重试十次，通过后才修改配置。

命令读取启动配置后切换到服务账户。Core 要求 `nas-direct` 的云来源和代次标识均为空，云模式则必须同时提供两项。验证截止时间按 PostgreSQL 的微秒精度写入，与旧 JSON 时间比较时也使用相同精度。续验保留首次交付时间。

`/v1/native-direct/canary/read` 与 `/v1/native-direct/runtime/read` 都只在原 DMS service-token 边界内。后者只对原 canary/admission/peer/配置/pin 读取当前连续性，不再生成 GUID/落箱事实，也不更新历史收件时间。DB 正向写入仅由受限 observe 的原 claim 完成一次；失败可将该原 lease 标记 unknown，不能复活。后续原 coordinator 以 3 秒取 claim、25 秒 DNS/CA、并行 25 秒 Core publication 与 20 秒 DMS 连续性、3 秒 DB 写入及独立 3 秒负向收尾运行；direct 分支总观察预算 61 秒、含原 45 秒协调的外层预算 110 秒。云分支原 31/80 秒不变，运行验收 owner 的历史 caps 不变。原 proof 保持不可变，当前 observations 受真实 60 秒/原 DNS TTL 限制，未知或漂移终止原 publication handle，不能自动重新 capture。

readiness 按当前草稿和精确归属重新读原记录，再消费当前 Core/DMS/DNS 事实。仅 direct 分支把 cloud source/storage 保留为 not-applicable；不会把 unknown 改成 passed。原 native 收件与完整落箱不提供出站最终接收资格。所选出站仍复用原独立 receiver 记录及 `OutboundDeliveryProofForSubmission` 全关联。浏览器中的新 DNS 失败也不能被旧 positive 覆盖。

定向本地测试只证明各自覆盖的配置、协议和模型边界。schema43 实际迁移、真实外部邮件、Postfix 在 MAIL 阶段提供 TLS 宏的实际互操作、同配置启动与故障恢复必须分别提供原 owner 的实机证据，不能用 schema41/42 或已有云链 PASS 代替。

### 原生直收的地址移交接收证明（R068）

显式 `native_inbound.receiving_mode=direct` 且正常运行配置没有云来源时，R068 复用现有完整 Native 接收面证据：原地址与剩余默认地址必须不同，保留原 owner/mailbox/claim、完整当前 Postfix 代次、待移交地址无未完成入站邮件、旧地址关闭边界和剩余默认地址的确切受管 pin。独立 Direct canary 的同地址查询不能替代这份移交证明，也不产生公网或出站送达结论。

受保护的服务构造器把 Direct mode 和原配置摘要传入 Store；服务观察同时要求正常 ingress runtime 的 Direct policy 与同一个受认证 DMS client 匹配。客户端空来源数组本身不授权。只有该模式能写入 `anas.address-withdrawal-receiving-union/v2`、`receiving_kind=native-direct`，其中 current/original sources 都是明确的 `[]`，原 Native 证据、首次观察时间和同一操作/移交 tuple 必须保留。旧 cloud union/v1 和 legacy arrays 仍要求至少一个云来源；旧空数组、NULL 或旧云证明不能因模式设置转换成 Direct 证明。

创建、替代默认地址观察、刷新、后续 effect 及首次目录投影消费均核对当前受保护策略。Direct 路径在原来源 reservation 锁内检查整个 `ingress_route_state` 恰为零成员，连停用行也不能忽略，并继续执行原旧地址尚未收尾的云 binding/operation/rule 检查；它只以完整 Native 的剩余默认地址 pin 替代“默认地址已在云端发布”这一前提。四个后续 effect 在读取 owner/session/operation 前取得同一 reservation 锁，防止空成员观察与并发来源登记交错。刷新仍遵守原 CheckedAt、同代次配置摘要及 sequence 单调，不能改写原 B 审阅、目的身份、确认或已消费证明。

数据库仍为 schema43，迁移 1–43 与 SQL 不变；新语义仅使用原 JSONB 证据字段。35 秒观察、20 秒 DMS、30 秒云读及原授权截止保持。新增定向单元覆盖受保护模式、显式历史、刷新顺序和旧云语义；真实零来源 PostgreSQL 持久化与并发、正常双控制器及真实 AD/DMS 地址移交必须分别验收，不能凭配置或 typed fixture 关闭 R068。

已经保存 v2 证明的未完成移交需要支持该格式的版本继续处理。旧版本不能把它重新标为 v1，也不能通过回滚跳过当前接收面观察。已消费证明仍只允许原精确目标的恢复，不改写原始证据或授予新的移交。

停止状态核验在枚举 `/proc` 后，只把读取进程可执行文件时的 `ENOENT` 或 `ESRCH` 视为进程已退出；权限及其他读取错误仍拒绝，存活的 master、smtpd、cleanup 仍阻止安装。失败阶段分别记录 Postfix 状态命令与进程扫描，不输出进程或凭据内容。
