---
doc_type: research
status: proposed
created: 2026-11-02
updated: 2026-11-02
evidence_as_of: 2026-11-02
---

# 门户接入 Apprise 与每用户 IM 绑定研究

面向门户维护者，研究如何复用 Apprise 发送通知，以及用户如何自助绑定自己的即时通信（IM）接收地址。

**状态：研究结论与候选建议，正式功能尚未实施。** 用户明确提出“每个用户绑定自己的 IM”，随后确认先做 Telegram 两用户隔离及解绑/换绑的最小验证；当前处于验证准备，之后用户进一步询问更简单的渠道，尚未决定切换。推荐门户管理绑定、订阅和通知历史，Apprise 作为内部发送网关。完整通知中心上线范围及维护成本仍需另行确认。具体候选流程并入[通知设计](/architecture/portal-notifications#_7-用户设置和目的地绑定)，本文记录事实、比较和限制，不建立新的验收矩阵。

## 1. 结论

可以接入，但 **Apprise 解决发送协议，不会自动完成 ANAS 用户与个人 IM 的身份绑定**。不应让每个用户登录 Apprise 后台，也不需要每人部署一个 Apprise。建议同一部署复用一个内部网关，由门户按用户分别选择已验证的目的地，每次只提交一个目的地。

推荐使用无状态 `POST /notify/`：门户保存绑定，发送时才组合 Apprise URL。相较于在 Apprise 再保存一份每用户配置，解绑、换绑和备份恢复只需要维护一个绑定事实来源。此选择基于官方的无状态/有状态接口能力，属于本项目的选型判断。[Apprise API 端点](https://appriseit.com/api/endpoints/)

首个个人渠道建议 Telegram：管理员创建部署共用 Bot，用户分别与该 Bot 私聊并完成验证，不需要每人提供 Bot token。国内企业场景可研究企业微信自建应用的个人接收者映射；飞书、钉钉、企业微信群机器人应单独标为“共享目的地”，不能因为用户提交了 webhook 就认定它是私人地址。

## 2. 当前门户能复用什么

本地基线为 `6e6a777ed6e9765ad2aca4222851b7a5ed1dd4ac` 加 2026-11-02 当前工作树；工作树已有其他未提交改动。本轮核对当前文件，没有部署或修改门户运行代码。

| 当前代码 | 已观察能力 | 接入含义 |
| --- | --- | --- |
| `modules/user_portal/portal/oidc.go` | 验证 OIDC `sub` 格式；账号响应与认证主体对应 | 绑定归属复用 AD 稳定 anchor，不用用户名、邮箱或 IM 昵称作为永久键 |
| `modules/user_portal/portal/server.go`、`reauth_password.go` | 已有会话、目录校验、同源/CSRF 和近期认证判断 | 可复用这些门禁；后台发送还需独立检查当前账号准入，不能依赖浏览器在线 |
| `modules/user_portal/portal/prefs.go` | 按 anchor 保存语言、主题等展示偏好；明确不存凭据和身份事实 | 不把 IM token/绑定状态塞入 `preferences.json` |
| `modules/user_portal/portal/store.go` | 会话及短期流程主要在内存 | 不能作为绑定主存储或可靠发送队列 |
| `modules/user_portal/module.yml`、`docker-compose.yml` 与门户路由 | 未发现通知数据库、个人目的地 API、发送 worker 或 Apprise 接线 | 通知中心与 Apprise 接入仍是新增功能，不是打开现有配置即可完成 |

仓库已有 pgx 依赖及 PostgreSQL Provider，但门户尚未接入通知数据库。既有[通知中心提案](/architecture/portal-notifications)已建议门户专属数据库和后台发送任务；不为接入 Apprise 再引入 Redis、消息总线或另一个用户系统。上述“尚未接入”限当前门户调用路径，不表示其他 Module 没有自身通知。

## 3. Apprise 能提供的边界

本轮核对 **Apprise `v2.1.0`** 的相关插件和 **Apprise API `v2.0.2`** 的 README/发送处理源码，并以滚动官方文档补充说明。这是研究基线，不是已拉取或验收的容器组合，也不宣称它们永远是最新版本。上游镜像实际内置库版本、镜像 digest、amd64/arm64 行为和资源占用均未验证。

| 接入方式 | 代价 | 判断 |
| --- | --- | --- |
| Go 门户调用内部 Apprise API | 增加一个网关容器；统一 HTTP 调用 | **多渠道时推荐**，Python 依赖与门户镜像分开升级 |
| 门户镜像安装 Python/Apprise CLI | 不增容器，但增加镜像、子进程、超时和凭据传递管理 | 不优先；若使用，Secret 不能放在命令行参数 |
| 门户直接实现少数渠道 | 不需要通用发送网关，但各平台适配由项目维护 | 如果最终只用 Telegram，可更简单；用户绑定流程仍不可省略 |

### 3.1 无状态发送与有状态配置

Apprise API 支持随请求传入 `urls`，也支持在 `/add/{KEY}` 保存配置后调用 `/notify/{KEY}`。这些配置标识和 tags 是网关的组织/路由机制，不能直接代替门户用户的授权检查。[固定版 API 说明](https://github.com/caronc/apprise-api/blob/v2.0.2/README.md)

有状态方案会产生“门户绑定记录 + Apprise 配置”两处状态，必须额外处理换绑、删除失败、恢复后配置不一致。当前需求没有要求独立运营 Apprise 配置后台，因此推荐门户保存全部绑定，使用无状态发送；无需每用户 Config ID 或按用户名创建 tag。

可考察 `APPRISE_STATEFUL_MODE=disabled`、`APPRISE_STATELESS_STORAGE=no`、`APPRISE_API_ONLY=yes` 和有限的 `APPRISE_ALLOW_SERVICES`。它们分别控制配置接口、插件持久状态、后台界面和可用插件；不是用户隔离、端口隔离或鉴权的替代品。**无状态也不等于不接触 Secret**：网关请求内存、临时文件和诊断输出仍需检查。[固定版环境配置](https://github.com/caronc/apprise-api/blob/v2.0.2/README.md#environment-variables)

### 3.2 发送成功不等于用户收到或已读

固定版普通 JSON 请求在发送调用完成后返回结果，响应为 `error` 与日志性质的 `details`；发送失败使用 `424`。没有据此获得跨渠道统一的业务错误码或用户已读回执。因此不应通过匹配英文日志来决定“token 失效”或“应按 Telegram retry_after 等待多久”。[固定版发送与响应源码](https://github.com/caronc/apprise-api/blob/v2.0.2/apprise_api/api/views.py)

官方同时提供实时事件流；该模式开始时即可返回 HTTP `200`，最终失败要看结束事件。因此候选接入采用普通 JSON，检查完整响应，不把任意 `2xx` 直接记为已送达。即使发送器报告成功，也只表示按该渠道协议发送成功，不表示用户阅读。[响应码及流式结果说明](https://appriseit.com/api/reference/response-codes/)

每次只发一个目的地，且一个 URL 只含一个接收目标。否则多个目标部分成功后整体重试，会再次打扰已成功的用户。正文保持简短，不附图片/附件、不自动拆成多条，也能缩小部分成功的范围；网络超时仍可能造成重复，不能承诺 exactly-once。

## 4. “绑定自己的 IM”逐渠道意味着什么

| 渠道 | Apprise 能发送到哪里 | 个人绑定判断与建议 |
| --- | --- | --- |
| Telegram `tgram://` | Bot 向明确的 chat ID 发送消息 | **首选个人渠道**。共用 Bot、每人独立私聊 ID；由门户接收绑定交互并验证 |
| 企业微信应用 `wechat://` | 企业自建应用向成员、部门、标签发送 | 可用于组织内个人通知；管理员保管应用凭据，用户完成企业身份关联。需要另外核验映射及应用可见范围 |
| 企业微信群机器人 `wecombot://` | 群 webhook | 共享目的地；不能认定为私人账号 |
| 飞书 `feishu://` | 自定义机器人的群 webhook | 固定插件没有完成飞书个人账号授权/私聊绑定；需要个人私聊时另研究企业应用 API |
| 钉钉 `dingtalk://` | 群机器人；手机号目标用于消息中的 `atMobiles` | 填手机号是群内提醒，不是给该手机号对应账号发私人消息 |
| 个人微信 | 本轮核对的 `wechat://` 是企业微信应用协议 | 不能承诺直接绑定任意微信号发私信；第三方桥接服务属于另一项依赖与隐私选择 |

Telegram 的 URL 明确区分 Bot token 与 chat ID。[Telegram 插件说明](https://appriseit.com/services/telegram/) 企业微信应用可定向组织成员，与群机器人不同。[企业微信应用](https://appriseit.com/services/wechat/)、[企业微信群机器人](https://appriseit.com/services/wecombot/) 飞书固定插件使用 `/open-apis/bot/v2/hook/`；钉钉使用 `/robot/send`，手机号写入 `atMobiles`，上述群/个人区别来自实际调用路径。[飞书固定插件](https://github.com/caronc/apprise/blob/v2.1.0/apprise/plugins/feishu.py)、[钉钉固定插件](https://github.com/caronc/apprise/blob/v2.1.0/apprise/plugins/dingtalk.py)

企业微信应用的发送能力不自动带来可信的 ANAS anchor→企业 UserID 映射。不能按相同姓名、邮箱或用户自填 UserID 自动绑定；正式个人绑定需补充企业授权回调或其他可证明身份的流程，本轮没有完成该平台的授权协议验证。

其他 Apprise 渠道可以逐项开放，但“上游有插件”不等于“门户可以安全开放自助绑定”。Matrix 房间、Slack/Discord webhook 等也需先确认实际受众和控制权，不能统一标成个人 IM。

## 5. 推荐的个人绑定体验

### 5.1 Telegram：平台 Bot + 用户主动验证

推荐体验是“门户设置 → 添加 Telegram → 打开 Bot → 回门户输入收到的验证码”。管理员只配置一次 Bot token；每人保存自己的接收者标识。门户可以展示二维码，但不要求用户手工寻找 chat ID 或复制 Bot Secret。

Telegram 官方 deep link 支持 `https://t.me/<bot>?start=<payload>`，Bot 接收 `/start <payload>`；payload 最长 64 字符，适合不可猜的短期随机关联码。它只能关联一次绑定请求，不是身份认证结果，链接被转发后也不能自动完成换绑。[Telegram deep linking](https://core.telegram.org/bots/features#deep-linking)

候选流程在[设计文档](/architecture/portal-notifications#_7-用户设置和目的地绑定)中展开：先建立短期绑定请求，只接受私聊；向候选私聊发送不含业务内容的验证码；当前门户用户输入后才启用。这样同时验证门户会话和接收能力。仅按“点击发送成功”激活，无法证明用户实际控制接收端。

Bot 的收消息逻辑由门户负责，Apprise 只负责出站。**禁止共享 Bot 使用无 chat ID 的 `tgram://<token>/` 自动发现目标**：固定版插件会通过 `getUpdates` 探测目标；这既无法证明 ANAS 归属，也会与门户的收消息消费者产生竞争。[固定版 Telegram 探测与发送源码](https://github.com/caronc/apprise/blob/v2.1.0/apprise/plugins/telegram.py)

官方托管 Bot webhook 支持端口 `443/80/88/8443`，且配置 webhook 时不能再用 `getUpdates`。对于当前使用非标准端口的门户，出站长轮询是可行候选；需要单 Bot 单消费者、持久 offset 和去重，不能擅自删除已有 webhook。上游只暂存未消费更新有限时间，不能以此存储永久绑定。[Telegram 接收更新与 webhook](https://core.telegram.org/bots/api#getupdates)

### 5.2 自带 Apprise URL：可以保留，但不宜直接作为默认入口

用户粘贴 URL 的开发量较少，却把 token 获取、URL 语法和受众判断都交给用户；URL 还可能含多个收件人、自定义服务器或本地动作。推荐先开放经过核验的渠道表单，服务端组合 URL；高级自带渠道只在有限插件和字段白名单内考虑。

通用验证可向待绑定地址发送一次性验证码，再让同一门户用户输入；但这最多证明有人能读取该目的地，**不能证明它只有该用户能读**。群机器人即使通过验证码，也仍是共享目的地。普通个人通知默认只走已验证个人渠道；共享目的地的启用、内容范围和授权应独立确认。

目的地列表只显示渠道、名称、脱敏标识和验证/故障状态；Secret 首次提交后不回显。一个用户可拥有多条独立目的地，并分别测试、启停或解绑；不强制用户绑定后才能登录，也不让管理员统一群地址替代所有人的个人绑定。

### 5.3 不创建 Bot 的更简单候选

用户进一步询问是否有更简单的渠道。这些候选主要提供个人通知接收，不等同于普通聊天账号的私信；选择前需要区分“必须是 IM”与“手机能收到提醒”。

| 候选 | 用户侧接入 | 管理员侧工作 | 适合的取舍 |
| --- | --- | --- | --- |
| Pushplus 微信个人推送 | 用户取得自己的推送 token，提交门户后验证收到的验证码 | 开放该渠道和管理外发策略，不需要为 ANAS 创建 Bot | 想在微信里接收、减少初始配置时优先考察；消息经第三方服务且受其额度/规则约束 |
| Bark | iPhone 安装 App，复制自己的设备推送地址后验证 | 开放允许的服务器地址；自建服务另有运维工作 | iPhone 用户的简易个人推送候选，不作为 Android 通用方案 |
| ntfy | 安装 Android/iOS App，配置受保护的私人主题 | 使用受控托管服务或自建，并落实主题访问控制 | 跨平台、愿意使用独立通知 App；不把公开主题名难猜当成个人隔离 |

Pushplus 提供给自己发送的一对一消息；Apprise 的简单形式是 `pushplus://<token>`，无须配置 group/topic。其发送接口是异步的，请求成功仍不等于消息最终送达。[个人推送说明](https://pushplus.plus/doc/function/one.html)、[Apprise Pushplus](https://appriseit.com/services/pushplus/)

Bark 官方定位为 iOS App，Apprise 支持按服务器及设备 key 构造目标。[Bark](https://github.com/Finb/Bark)、[Apprise Bark](https://appriseit.com/services/bark/) ntfy 有 Android/iOS 客户端，个人主题应配合用户、token 和访问控制。[ntfy 手机客户端](https://docs.ntfy.sh/subscribe/phone/)、[ntfy 访问控制](https://docs.ntfy.sh/config/#access-control)

WxPusher 另有扫码取得 SPT（个人简易推送令牌）的极简模式，不要求创建应用或管理 UID；但本轮读取的 Apprise 渠道文档只明确列出 appToken + UID/Topic。不能把“WxPusher 提供 SPT”直接解释为“既定 Apprise 接口已支持 SPT”；需要核对固定插件或增加适配后再考虑。[WxPusher SPT](https://wxpusher.zjiecode.com/docs/spt.html)、[Apprise WxPusher](https://appriseit.com/services/wxpusher/)

若主要使用微信，推荐优先比较 Pushplus 个人 token 方案；若以 iPhone 为主，可优先比较 Bark。它们能省去 Telegram 的 Bot 接收和 `/start` 关联流程，但仍要证明接收能力、按用户保存绑定，以及验证解绑/换绑后的待发任务处理。此处没有替用户决定切换渠道，也没有将 Telegram 的真实验证标为通过。

### 5.4 Discord 是否合适

**频道通知合适；严格的个人私信不会比 Telegram 更简单。** 用户询问 Discord 的适用性，本轮核对官方 API、Apprise 文档及临时环境中的 Apprise 2.1.0 插件，没有创建 Discord 应用、读取真实 webhook 或发送消息，也没有替用户决定切换验证渠道。

| 方式 | 接入成本 | 与个人绑定的关系 |
| --- | --- | --- |
| 每个用户提交自己的频道 webhook | 不需要部署共用 Bot；Apprise 原生支持 | 可以各自管理目的地，但它仍是频道通知；谁能读取由 Discord 服务器角色与频道权限决定 |
| 部署共用 Bot 向用户发送 DM（个人私信） | 需要注册应用/Bot、证明 Discord 账号归属、检查 DM 可达性并实现发送适配 | 更贴近个人 IM 绑定；当前核对的 Apprise Discord 插件不提供这条路径 |

Discord 官方将 incoming webhook 定义为向频道发消息的简便方式，不需要 Bot 用户。固定 Apprise 插件的目标为 webhook ID/token，实际调用 `/api/webhooks/<id>/<token>`；URL 中可选的 `botname` 只是显示名称，不是 Bot token，也不把频道消息变成私信。[Discord webhook](https://docs.discord.com/developers/resources/webhook)、[Apprise Discord](https://appriseit.com/services/discord/)、[固定插件源码](https://github.com/caronc/apprise/blob/v2.1.0/apprise/plugins/discord.py)

**Discord 可以实现其他普通用户看不到的个人通知。** 在共用服务器中，可禁止 `@everyone` 查看通知频道，只允许指定用户查看；但服务器所有者拥有全部权限，带 `ADMINISTRATOR` 的角色会绕过频道权限覆盖，因此不能承诺连共用服务器管理员都看不到。另一条简单候选是每个用户各自创建仅本人加入、没有其他管理员或具备读权限 Bot 的服务器，再绑定其中的频道 webhook；在该成员与权限状态保持不变时，其他 ANAS 用户不会因属于同一门户就取得访问权。这能满足按用户隔离接收的目标，同时继续使用 Apprise webhook。此结论限 Discord 用户间的访问控制，不是端到端加密保证。[Discord 权限及覆盖规则](https://docs.discord.com/developers/topics/permissions)

因此，如果用户已使用 Discord，且接受“自己的服务器/通知频道”，可优先验证“创建频道 webhook → 门户提交 → 在频道收到验证码并回填 → 激活”。管理员只治理渠道开放和外发规则，无需为 webhook 路径创建共用 Bot。两个测试用户应分别使用不同频道的 webhook，验证互不串发、解绑取消待发任务及换绑不重投旧消息。验证码证明接收能力，不能证明该频道永远只有本人可见；私有频道也不能直接标成个人 DM。对私密内容仍沿用 §6 的最小摘要政策。

如果要求通知直接进入每个人的 Discord 私信，应另走 Bot API 的 DM 创建与消息发送，并核验账号关联和用户授权；OAuth2 账号识别本身不能保证可发送私信。Discord 要求 DM 通常由用户主动操作触发，并可能限制大量创建 DM；还需处理隐私设置或拉黑导致的发送失败。[创建 DM](https://docs.discord.com/developers/resources/user#create-dm)、[发送消息](https://docs.discord.com/developers/resources/message#create-message)、[隐私设置](https://support.discord.com/hc/en-us/articles/217916488-Blocking-Privacy-Settings)

建议按接收习惯选择：已长期使用 Discord 且接受频道提醒时，webhook 路径很轻；明确要求个人私信时，保留 Telegram 候选更省新增适配。不预设“一键授权绑定”或自动创建每人频道；它们属于后续体验设计，不是本次最小验证的必要组件。

## 6. 接入时必须处理的限制

以下是本研究识别的实施风险与候选处理方向，不是已通过的验收结论。

| 限制 | 推荐处理方向 |
| --- | --- |
| 跨用户访问和目的地替换 | 从当前认证身份确定 owner；读取、测试、启停和删除都检查归属；绑定变更复用近期认证与 CSRF |
| Secret 存储 | 部署共用 Bot/应用凭据通过既有 Secret 交付；用户私有凭据加密保存，密钥与数据库备份分开保管，并验证恢复 |
| 任意出站地址 | 表单及插件白名单只允许已确认的参数；限制自定义主机、代理、跳转和附件。需要自托管渠道时单独允许域名及出口，不能只检查 URL scheme |
| 网关访问 | 仅门户能调用，不发布公网域名或宿主端口；按固定镜像核对服务鉴权。关闭 UI 不是关闭 API；普通业务容器也不能任意调用 |
| 诊断泄漏 | 不记录请求体、完整 URL、Bot token；网关日志和返回的 `details` 也需做泄漏测试，不直传到前端 |
| 限流/发送失败 | 门户拥有持久任务、限流和有界重试；Apprise `424` 无法一概判断为可重试，网关限流与上游平台限流分开观察 |
| 超时和解绑竞争 | 请求可能已经发送后才超时；记录结果未知。解绑取消未发送任务，不能保证撤回在途消息；换绑不自动继承旧任务 |
| 离线及撤权 | 用户退出门户不影响有效订阅；账号禁用或失去准入后停止投递，权限未知时不外发私密内容 |
| 外发隐私 | 默认简短摘要和需登录的原应用入口；不发重置链接、完整邮件、文件路径、相册内容或原始日志 |

## 7. 复杂度与后续决策

**个人绑定加 Apprise 发送的局部方案为中等复杂度**：新增一个网关容器，门户增加绑定记录、Bot 接收流程和发送任务；共用通知数据库，不增加第二套身份系统或配置同步。完整通知中心连同多 Module 来源、权限变化和持久恢复，仍是[现有设计](/architecture/portal-notifications#_10-复杂度、独立范围与建议顺序)所述的高复杂度工程。

不引入网关的简单替代是先做 Telegram 个人绑定和原生发送，可省一个组件，但无法得到 Apprise 的多渠道适配收益。若目标确实是多种 IM，推荐确认“门户绑定 + 单个内部无状态 Apprise API”，先限定 Telegram 私聊，之后按真实需求开放其他个人渠道；不为数量而开放所有插件。

实施前需要确认首批 IM 名单，以及是否需要共享群渠道。最小技术验证应覆盖两个用户互不串发、绑定码过期/重放、群聊拒绝、换绑取消旧任务、账号撤权、网关中断/超时和重启恢复；使用真实渠道账号时还需验证消息实际可达、限流、日志脱敏及镜像基线。它们是候选验证项目，确认后再进入配套需求和计划。

本轮完成仓库阅读与官方文档/固定源码核对；后续最小验证准备中，已在临时目录取得 PostgreSQL 18.6 测试二进制及 Apprise API 2.0.2 源码，并安装独立 Apprise 2.1.0 虚拟环境，供各渠道共用。尚未完成门户绑定原型或启动网关/数据库验证。没有读取生产 token、注册 Bot、绑定真实用户、发送消息或执行部署；真实投递、两用户绑定隔离、解绑/换绑、容量和恢复均未验收。临时环境准备不代表最小验证已通过。
