---
doc_type: research
status: proposed
created: 2026-10-31
updated: 2026-11-01
evidence_as_of: 2026-11-01
---

# 通知项目、Casdoor 免密与 Module 接入研究

**状态：调研与候选建议，未实施。** 2026-11-01 按用户要求重新研究，撤回上一版把退出反馈与通知中心合在一起的设计。新的两份独立提案为[门户会话与临时操作反馈](/architecture/portal-session-feedback)、[用户通知与门户公告](/architecture/portal-notifications)。保留用户已经选择的“首版通知中心复用门户后端”；这不自动授权增加 Apprise 网关、启用免密或部署服务。

## 1. 结论

1. 退出提示与通知系统分开合理。退出提示属于当前浏览器的一次操作，不进个人历史、不增加未读数、不发送 IM。用户通知按身份保存，用户离线仍能接收；门户公开公告另有明确的公开受众，不能把个人通知广播给匿名页面。
2. **多 IM/邮箱发送优先考察 Apprise**；它负责渠道适配，门户仍负责收件人、授权、偏好、历史和可靠发送。若首版只有 Telegram、SMTP 两种渠道，直接使用这两个协议更省组件。Shoutrrr 可嵌入 Go，但稳定 release 较旧；Novu 功能全面，部署及身份衔接成本明显更高。
3. Casdoor 固定版本有 WebAuthn 和验证码登录实现，但 ANAS 受管应用目前只配置 Password。WebAuthn 可绑定 Touch ID、Windows Hello、安全密钥等；它与 Telegram 通知绑定是两种独立关系。当前版本的 MFA、重新认证和 AD 改密门禁需要补齐验证，**不能只在后台勾选后就宣称可上线**。
4. Module 通常需要一个很薄的适配器，把自己的事件转成统一通知；这是代码职责，不代表每个 Module 必须增加一个常驻容器。来源适配器决定事件含义、合法收件人、过滤及去重；门户决定显示、订阅、免打扰和推送目的地。
5. Nextcloud 34.0.2 有 OCS 通知读取 API、Webhook Listeners 和公开的通知接收扩展接口。Immich 3.2.4 **已有工作流 Webhook**，但只覆盖特定资源事件；它还有本人通知 API、原生 SMTP。接入应按事件范围选接口，不能把其中任意一个说成“所有通知自动汇总”。

## 2. 范围、版本与证据

本轮用于 ANAS 家庭/小团队部署的技术选型，不宣称穷尽所有通知项目。核心候选是可自部署的多渠道发送器和通知平台；手机推送服务、邮件转发器作为相邻候选。托管平台仅作能力基准。生产规模、吞吐、ARM 镜像及渠道实际可达性尚未测量。

仓库基点为 `311362ee` 加当前工作树。核对的 manifest 为 Casdoor `3.143.0-r13`、Nextcloud `34.0.2-r12`、Immich `3.2.4-r2`。这是本地源码基线，**没有重新读取 finance/ln 的全部运行版本**。Casdoor 使用此前留存的固定提交 `1ee6deb8d8f1c64ffb54847fc0e4780b91c34c6e` 与现有补丁；Nextcloud、Immich 核对相应上游 tag 源码。没有登录生产账号、注册凭据、发送消息或改动容器。

发现来源包括 awesome-selfhosted 的通知条目、selfh.st 历史项目记录、AlternativeTo 的 Pushover/OneSignal 替代目录，以及官方仓库。以 Knock/Courier 的多渠道编排、OneSignal 的应用推送、Pushover 的终端收件作为商业基准；部分 filtered alternatives 页面无法读取，未据此宣称完整候选排名。目录发现的客户端、后端平台和 Matrix 专用转发器未混入通用发送器排名。最终功能、许可证与版本结论来自官方资料及固定源码。

目录也可能过时：awesome-selfhosted 把 Apprise 标为 MIT，本轮读取 `v2.1.0/LICENSE` 得到 **BSD-2-Clause**；Apprise API 则为 MIT。两个项目不能混写。

## 3. 可以整合哪些现成项目

| 项目与定位 | 已确认能力 | 放在 ANAS 的位置 | 主要代价与建议 |
| --- | --- | --- | --- |
| **Apprise / Apprise API**，多渠道发送库/HTTP 网关 | Telegram、邮件、Slack、Discord、Matrix 等；另有飞书、钉钉、企业微信适配 | 门户发送任务之后的渠道适配器 | **多渠道首选 PoC**。Python 库不能直接作为 Go 包；HTTP 网关新增一个进程/容器，CLI 方式则把 Python 依赖与子进程管理带进门户镜像 |
| **Shoutrrr**，Go 发送库 | Telegram、SMTP、Slack、Discord、Matrix、Teams 等 | 编入门户，不新增通知服务 | **少量渠道备选**。稳定版 `v0.8.0` 发布于 2023 年；需要验证当前 API、限流错误、超时和凭据脱敏，不能因语言相同直接选定 |
| **Novu**，通知编排平台 | 站内 Inbox、偏好、模板、摘要及多渠道工作流 | 可替代较大部分通知中心 | **暂不优先**。官方 community Compose 有 API、worker、WebSocket、dashboard、MongoDB、Redis 六类服务；还要接入 AD 身份与模块授权 |
| **ntfy**，主题订阅与手机/桌面推送 | HTTP 发布、订阅客户端、访问控制，配置支持邮件 | 一种可选推送目的地 | 适合自托管手机提醒；不等同于覆盖各 IM 的网关，也不自动具备 ANAS 用户、资源权限和业务处理状态 |
| **Gotify**，用户/应用/客户端推送 | 应用令牌发布、用户消息与优先级；当前 3.x 文档提供 OIDC | 可选终端渠道，或独立推送产品 | 可对接 IAM，但仍要维护账号关联和消息状态边界；不能沿用“完全没有 SSO”的旧印象，也不能视为原生多 IM/邮件汇总 |
| **Mailrise**，SMTP → Apprise 转换器 | 将应用发出的邮件按收件配置转成 IM 等通知 | 只有 SMTP 出口的旧软件兼容层 | 可降低旧应用改造量；不提供 ANAS 人员授权、门户收件箱或完整业务状态。邮件正文解析脆弱，不能把密码重置邮件默认转到聊天群 |

上表依据：[Apprise 固定版说明](https://github.com/caronc/apprise/tree/v2.1.0)、[API 使用方式](https://appriseit.com/api/usage/)、[Shoutrrr 服务列表](https://containrrr.dev/shoutrrr/v0.8/services/overview/)、[Novu 功能与许可边界](https://github.com/novuhq/novu)、[Novu Compose](https://github.com/novuhq/novu/blob/next/docker/community/docker-compose.yml)、[ntfy 配置](https://docs.ntfy.sh/config/)、[Gotify OIDC](https://gotify.net/docs/oidc)、[Mailrise](https://github.com/YoRyan/mailrise/blob/main/README.rst)。

“支持企业微信”具体指企业应用/机器人协议，不是可以任意向个人微信账号发消息。飞书群机器人、钉钉机器人和个人 Telegram 私聊的授权/绑定方式也不同；渠道库能发送，不代表已经证明目的地属于某个 ANAS 用户。[飞书](https://appriseit.com/services/feishu/)、[钉钉](https://appriseit.com/services/dingtalk/)、[企业微信](https://appriseit.com/services/wechat/)

### 3.1 同日仓库快照与商业边界

以下数据来自 2026-11-01 查询官方 GitHub API，时间按 UTC 原值；Star 仅用于识别规模，不用于评分。所有下列仓库当日均未归档。没有完成近 90 天人工提交分类、维护者响应或运行容量实测，不能把最近 push 等同于活跃功能开发。

| 仓库 | Star | 最近 push | 查询到的 release | 许可/付费边界 |
| --- | ---: | --- | --- | --- |
| caronc/apprise | 17,682 | 2026-10-31 | v2.1.0，2026-10-24 | 核心 BSD-2-Clause；自部署发送库不要求厂商订阅；第三方渠道仍可能收费 |
| caronc/apprise-api | 1,335 | 2026-10-28 | v2.0.2，2026-10-24 | MIT；自部署 HTTP 网关；不把其配置 key 当作 ANAS 用户权限 |
| containrrr/shoutrrr | 1,710 | 2026-07-01 | v0.8.0，2023-08-20 | MIT；Go 库，旧 release 不表示仓库已归档，但升级/API 漂移是选型风险 |
| binwiederhier/ntfy | 35,199 | 2026-10-31 | v2.35.0，2026-10-30 | 服务端 Apache-2.0；客户端须分别核验许可；官方托管套餐限制不等于自部署限制 |
| gotify/server | 16,158 | 2026-10-28 | v3.1.1，2026-09-15 | 服务端 MIT，logo 单独 CC BY 4.0；不可把 API 的 NOASSERTION 误判为闭源 |
| novuhq/novu | 40,244 | 2026-10-31 | API latest 返回 framework 包 v2.14.0；不作为服务端版本 | MIT 核心 + enterprise 商业目录；本轮 Compose 镜像为 3.19.0，社区版具体 Inbox/SSO/审计能力须按该版验收 |
| YoRyan/mailrise | 1,608 | 2025-11-24 | releases/latest 返回 404 | MIT；成熟度与更新节奏需谨慎；404 不表示没有可用包/tag |

版本事实可复核于各官方仓库的 Releases/API；许可证以各仓库 LICENSE 文件为准。Novu 免费自部署与 Cloud/Enterprise 不能混写，未核实的企业功能不计入首版收益。ntfy/Gotify 自建与手机平台推送依赖需在 PoC 核对，不能承诺所有终端完全离线。

### 3.2 推荐组合

**共同部分：门户保存用户通知和公告，来源 Module 负责业务转换。** 发送层再按需求选择：

- 首版明确只要 **Telegram + SMTP**：门户内实现有限的发送适配器；复用受控 SMTP 服务，不为通知另建邮箱管理系统。不先部署通用网关。
- 希望较快覆盖 **飞书/钉钉/企业微信/Slack/Discord 等多种 IM**：优先 PoC Apprise API，作为私网发送网关。通知规则、绑定关系及发送意图仍由门户管理，Apprise 不成为第二个通知中心。增加网关是新运维成本，尚未获实施确认。
- 严格要求 Go 单进程且更多渠道：PoC Shoutrrr；若错误分类/当前平台兼容性不能满足，再取舍原生渠道或 Apprise，不能默默维护一个未评估的 fork。

不建议为了省写两个发送接口就引入 Novu 全套；也不建议在已经使用 Novu 时另造第二套工作流/历史主存储。Mailrise 只作兼容选项，不以解析所有原生邮件作为 Nextcloud/Immich 的首选集成。

每个外部目的地独立一个发送任务；避免一次 Apprise 调用同时发多个渠道，部分成功后整体重试造成重复。库/网关返回成功只代表其已接受或上游已接受，要按响应能力记录；不等于用户已读。目的地 URL 含 token/密码，应只存在受控 Secret 中，不能出现在前端、普通日志或命令行参数。

## 4. Casdoor 能否免密、如何绑定

### 4.1 上游功能与当前部署必须分开

| 方式 | 当前固定源码证据 | ANAS 建议 |
| --- | --- | --- |
| **WebAuthn / Passkey** | `controllers/webauthn.go`、`object/user_webauthn.go` 有注册与登录流程，包括 discoverable login 分支 | 优先研究：设备 PIN/生物识别或安全密钥；不需把 AD 密码交给门户 |
| 邮箱/短信验证码 | `LoginPage.js`、`application_util.go` 与认证控制器有 Verification code | 可行候选，需要 Email/SMS Provider、可信且唯一的目的地绑定；邮箱由自身 IAM 保护时须考虑登录循环依赖 |
| Magic Link（邮件登录链接） | 最新官方文档有，但当前固定源码相关控制器、应用定义及登录 UI 未找到实现 | **不能按当前版本可配置功能交付**；升级或回移植另评估 |
| 复用已有 IAM 会话 | 当前门户 OIDC + 静默检查已支持相关机制 | 是 SSO，会话有效时少输密码；不是新绑定一把免密凭据 |

官方操作流程见[WebAuthn 设置](https://casdoor.ai/docs/how-to-connect/webauthn/)与[登录方式](https://casdoor.ai/docs/application/signin-methods/)。这两页是滚动文档，其 MFA/Magic Link 描述不能直接覆盖当前 `3.143.0` 固定实现。

### 4.2 建议的绑定体验

1. 用户先以已有可信方式登录，完成必要的 AD 首次/到期改密；进入门户“账号安全 → 通行密钥”。
2. 门户发起一次近期重新认证，再转到 Casdoor 的账号凭据管理页。**在 auth 域顶层页面调用 WebAuthn**，不在门户隐藏 iframe 中注册，也不把凭据跨域复制。
3. 用户通过设备提示新增通行密钥，可登记第二把备用安全密钥；Casdoor 保存公钥及凭据信息，门户不保存私钥。跨设备同步由用户的凭据提供方决定，不承诺私钥永远只在一台设备上。
4. 下次从门户授权流程进入 Casdoor，选择 WebAuthn，完成设备验证后照常回门户 OIDC callback。删除/丢失设备可撤销对应凭据，保留经确认的恢复方式。

当前 Hook 写入 `origin/originFrontend=CASDOOR_DOMAIN_FULL`；finance 的预期 origin 是 `https://auth.finance.hlong.wang:10000`。固定 `GetWebAuthnObject` 的 RP ID 是主机名，不含端口；origin 包含协议和端口，必须与真实浏览器访问一致。域名更换、代理配置、Safari/Chrome/Firefox 和硬件密钥都要实测。

现有普通入口重定向设计必须明确放行受控 `/account` 凭据管理入口；不能“登录了就把所有 Casdoor 路径重定向回门户”，否则无法绑定。当前用户账号页是否向受管目录用户显示凭据项，也要随配置验收。

### 4.3 现有代码的上线缺口

- `modules/casdoor/hook/iam.go` 对目录入口及受管业务 Application 都写入仅 Password 的 `signinMethods`。手工后台修改可能被下一次协调覆盖，正式启用应成为受管配置，并检查重新认证专用应用。
- 固定 `WebAuthnSigninFinish` 直接验证 WebAuthn 后调用 `HandleLoggedIn`，没有密码路径调用的 `checkMfaEnable`；并且没有传入现有 ANAS 补丁使用的近期认证时间。不能用最新文档保证这个版本的 MFA/敏感操作重新认证已覆盖。
- 已交付的 AD 532/773 引导只观察**真实 LDAP 密码 Bind 失败**。WebAuthn、邮箱验证码不会执行同一个 Bind，因此不能自动发现同样的改密状态。需要明确的目录状态检查，并保留禁用、撤权、锁定等门禁；未知不能当通过。
- 默认建议延续现有“必须改密先处理”的政策，不能通过启用免密无意绕过它。`pwdLastSet`、有效密码策略与到期信息应由受支持的目录读取流程判断，不能只按固定天数推算；具体锁定/密码过期是否阻止免密属于需要确认的产品政策。
- 凭据绑定的是 Casdoor 用户记录；须验证当前 AD anchor 与 Casdoor 用户标识的生命周期，重命名、删除后重建不能让新用户继承旧凭据。

这些是固定源码调用路径发现，尚未做 WebAuthn 原生安全验收。建议把免密作为独立议题，先验证虚拟认证器/MFA/重新认证/AD 状态，再在 ln 验证实际设备。验证码邮件属于 IAM 认证通道，不应依赖用户可静音、合并、延后的普通通知规则。

## 5. Module 是否需要“中间层”

**需要语义适配，未必需要新服务。** 没有结构化适配，门户只能拿到原始日志、邮件或文件变化，无法可靠判断“通知谁、是否该通知、是否重复”。

| 职责 | 来源 Module / 适配器 | 门户通知系统 |
| --- | --- | --- |
| 事件含义 | 判定上传完成、共享邀请、任务失败等；排除过程噪声 | 验证登记的类型与 schema |
| 收件人 | 从应用实际权限确定，映射到 AD anchor；不能用显示名或 email 当永久身份 | 检查发布者范围、账号状态、受众及可见性 |
| 内容 | 生成允许公开的参数/摘要，删除密钥、路径、EXIF 等不必要内容 | 按模板和语言渲染；不执行来源提供的 HTML/脚本 |
| 过滤 | 业务规则、事件合并和源端去重 | 用户订阅、级别、免打扰、摘要、推送渠道 |
| 可靠性 | 来源稳定 event ID、断线补发/扫描能力声明 | 幂等入库、逐收件人状态、发送任务与重试 |

优先顺序：已有标准协议直接发 → 原生 webhook 加转换 → 官方插件扩展 → 本人授权 API 拉取 → 上游小补丁。SMTP 转换是兼容备选；抓网页、扫日志、直接读应用内部库不作为默认集成。

适配器代码归属 `modules/<name>/`，例如 Nextcloud app、Immich 工作流配置/同步器；运行可复用原生应用后台任务或现有 Module 后端。当前部署 Hook 是生命周期任务，**不会因为写一段 Hook 代码就自动具备常驻轮询能力**；如需长期 worker，要明确由谁调度及如何停止、恢复，不能隐式增加后台进程。

新通知发布凭据应限定 Module、事件类型和受众；不复用用户密码，也不把一个全局发布 token 放进所有用户可编辑的工作流。当前 anasd 服务令牌只能由自己的验证边界识别；新的通知接口不能把它当作已有门户 bearer token。

## 6. Nextcloud 34.0.2 的接入方案

### 6.1 已确认的出口

| 出口 | 能做什么 | 不能据此推断什么 |
| --- | --- | --- |
| OCS Notifications API v2 | 读取**当前认证用户**通知、ETag 等；包含 app、对象、文本及动作 | 管理员凭据可以列出所有用户通知；门户已读可以等同于源端删除/处理 |
| `webhook_listeners` | 将支持序列化的业务事件投递到配置地址，可用过滤器；通过后台任务发送 | 文件创建一定要通知每个共享者；所有铃铛通知都会触发 webhook |
| `OCP\Notification\IApp` | 公开接收扩展有 `notify`、`markProcessed`、`getCount`，由通知 Manager 调用 | 已经有 ANAS 插件、历史补发或 exactly-once；源端生成与外部提交天然同一事务 |
| `notify_push` | 当前 Module 已安装，服务 Nextcloud 客户端推送 | 它已是通用 IM 网关或持久通知导出 API |

依据：[通知 API](https://github.com/nextcloud/notifications/blob/master/docs/ocs-endpoint-v2.md)、[固定 v34.0.2 IApp](https://github.com/nextcloud/server/blob/v34.0.2/lib/public/Notification/IApp.php)、[Manager](https://github.com/nextcloud/server/blob/v34.0.2/lib/private/Notification/Manager.php)、[Webhook listener](https://github.com/nextcloud/server/blob/v34.0.2/apps/webhook_listeners/lib/Listener/WebhooksEventListener.php)。OCS 文档来自通知应用当前分支，固定部署仍须做 capabilities 探测。滚动管理文档已显示 Nextcloud 35，因此本结论优先采用 v34.0.2 源码。

### 6.2 推荐：小型 Nextcloud app 接收通知

要汇总共享邀请、提及、任务提醒等，优先在 Module 增加小型 Nextcloud app，注册 `IApp` 接收端，复用原生通知生成逻辑，而不是从文件事件重新猜用户意图。

候选流程：`原生通知 → ANAS app → 本地待发记录 → Nextcloud 后台任务 → 门户`。每条来源记录有自己的稳定 ID，按原生对象关联处理/撤回。不要在用户上传请求中同步等待门户或 Telegram。`getCount` 等协议行为须按扩展规范实现，避免把门户镜像计为额外源端通知。

风险与待验证点：

- `IApp` 是公共扩展，但不能未经验证假定能拿到通知应用数据库主键；使用适配器自身 ID，并定义更新/处理匹配规则。
- `notify` 到适配器持久记录的失败、异常隔离、原生事务与回放能力必须测量。公共接口存在不等于承诺无丢失；若不能可靠补发，就明确为新事件镜像，不声称完整审计历史。
- ANAS 已配置 LDAP 与 OIDC 使用稳定身份锚点；仍需识别旧版 legacy UID 用户并解析映射，不能把所有已有 uid 都假定为 anchor。
- 原生 notifier 的文案准备可能依赖语言/资源上下文；首批按类型白名单投影安全摘要，保留源对象链接。过期资源或撤权时隐藏详情。
- 门户“已读”只更新门户状态；共享接受、拒绝等动作先跳回 Nextcloud，重新验证权限。不自动执行 OCS 返回的 POST/DELETE 动作，也不把源通知消失一律解释为业务已完成。

若只接少数文件/日历业务事件，可先用 webhook，维护更轻；如果不接受插件，退而用用户授权 OCS 拉取，但要管理每人凭据与轮询，且用户在源端快速删除的通知可能漏收。当前 Nextcloud task.sh 没有登记 ANAS 通知出口，只有相关候选 app 名称注释不能算已启用。

## 7. Immich 3.2.4 的接入方案

### 7.1 这个固定版本确实已有 Webhook

`packages/plugin-core/manifest.json` 与 `src/index.ts` 提供 `webhook` 方法，类型为 `AssetV1`，可配置 URL、POST/PUT 和一个附加请求头；发送 `{type, trigger, data}`。固定 `server/src/utils/workflow.ts` 登记 `AssetCreate`、`AssetMetadataExtraction`、`AssetTagged` 三种触发器。[固定插件定义](https://github.com/immich-app/immich/blob/v3.2.4/packages/plugin-core/manifest.json)、[方法实现](https://github.com/immich-app/immich/blob/v3.2.4/packages/plugin-core/src/index.ts)、[触发器](https://github.com/immich-app/immich/blob/v3.2.4/server/src/utils/workflow.ts)

据此可接“新资源入库/处理后的摘要”，但 `AssetCreate` 不等于整个上传批次及所有后台处理完成。该 webhook 也不等于相册邀请、共享成员变化或所有后台故障通知出口。先按用户/时间窗聚合，避免每张照片一条推送。

源码中 payload 的 `data` 由资源记录构成，适配器应删除路径、定位/EXIF 等无关信息；通用 webhook 本身没有输出工作流 run ID，也没有传出内部 workflow authToken。不能杜撰稳定事件序号，亦不能用 `assetId + trigger` 永久去重可重复发生的打标签事件。

工作流属于用户。URL/附加头可能由用户查看或编辑，所以其中只能放**绑定该用户、该工作流及少数事件**的接入凭据，绝不能放可向任意人/全门户广播的 Module 管理凭据。接收端据凭据固定收件人，不相信 payload 自报的 ownerId；更高权限接入需要 Module 服务端证明。

### 7.2 原生通知中心及邮件

固定 `NotificationController` 提供 `GET /api/notifications` 等接口，读取需要 `notification.read`；`NotificationService.search` 使用 `auth.user.id`。可读相册邀请/更新等本人通知，API key 也受认证 guard 和权限范围约束。没有据此发现通用的“管理员列出所有人通知”接口；管理员创建通知是另一种方向。[控制器](https://github.com/immich-app/immich/blob/v3.2.4/server/src/controllers/notification.controller.ts)、[服务](https://github.com/immich-app/immich/blob/v3.2.4/server/src/services/notification.service.ts)

原生通知 DTO 有稳定通知 ID、创建时间、类型、级别及 readAt；查询过滤没有发现增量游标/分页参数。因此适配器需要有界周期读取、ID 去重、重启续扫与原生清理窗口评估。不能只订阅 WebSocket `on_notification` 后声称离线不漏。[DTO](https://github.com/immich-app/immich/blob/v3.2.4/server/src/dtos/notification.dto.ts)、[存储实现](https://github.com/immich-app/immich/blob/v3.2.4/server/src/repositories/notification.repository.ts)

Immich 原生 SMTP 可发送新用户、共享相册邀请及相册更新邮件，有用户偏好与模板；ANAS 当前 Hook 未因此自动配置统一通知出口。只需要邮件时，原生 SMTP 成本最低；要汇总到门户/IM，不能把配置 SMTP 等同于完成通知中心集成。[官方邮件通知](https://docs.immich.app/administration/email-notification/)

### 7.3 推荐按两类能力接入

| 目标 | 首选路径 | 授权与限制 |
| --- | --- | --- |
| 新资源、元数据处理、打标签摘要 | 原生工作流 webhook → 受限适配器 | 每用户绑定，过滤与聚合；交付重试、乱序及漏收边界需 PoC |
| 相册邀请/更新等已有铃铛通知 | 本人授权 API → 适配器 → 门户 | 使用本人最小 `notification.read` 凭据，不能收集 AD 密码；源 ID 去重；不把“门户已读”写回原生 readAt |
| 管理员故障 | 经确认的管理员通知/API 或 Module 操作结果 | 仅发送受权管理员；不能转为普通门户广播 |
| 全用户零手工绑定、严格补发/撤回 | 新的 Module 服务端导出扩展/上游扩展 | 当前接口不能直接保证；需要额外维护成本确认，不作为首版默认 |

Immich 内部 UUID 不等于 AD anchor；当前 Module 通过 OIDC `sub=anchor`，用户内部 `oauthId` 记录关联。普通用户 DTO 未提供 oauthId，不能假定 `getMe` 就能验证该映射。可通过 Module 内部最小身份解析接口或原生授权回调证明 UUID→anchor，不能按邮箱碰撞合并。若走本人 API key 绑定，必须明确用户授权与账号一致性证明方法。

ANAS 的 Immich 补丁还为 API key/会话记录 OIDC 来源并处理撤权；新增拉取器须遵守这套机制，不绕过它创建长期万能密钥。原生通知与门户推送可能双发，需逐事件决定哪个系统负责外发，不能静默关闭全部原生邮件。

## 8. 与当前其他 Module 的关系

Mail 的 `anas.mail-notification/v1` 是唤醒收件拉取协议，不是最终用户通知；确认本地入箱/投递结果后才能投影新事件。AI Agent/Forgejo 可从已确认终态、待处理事项或原生 webhook 接入，不能把每条执行日志/评论变成提醒。基础设施 Module 的故障默认面向管理员。此次未重新验收其余全部 Module 的上游通知出口，不把前一轮 26 份 manifest 扫描当成“全接入完成”。

## 9. 尚未实证与后续决策

本轮交付外部调查、固定版本源码核对和新设计文档，不是功能验收。后续应分别确认临时操作反馈、用户通知、免密三项范围；新增 Apprise 服务、Nextcloud app、Immich 全员导出补丁均不能由本研究自动批准。

建议 PoC 依次验证：Nextcloud 一条真实通知及处理回调；Immich 一条资源 webhook 与一条本人通知；两边账号映射、撤权、重复及断线恢复；Telegram/SMTP 单目的地结果；最后评估是否引入 Apprise。免密另测注册/撤销/MFA/AD 状态/重新认证，不能混在通知验收里。

公开源码/API 原始采集暂存 `/tmp/anas-notification-research-20261101/`；它不是共享持久证据库。本文保留固定版本、关键调用路径和官方链接作为可复核依据。完整镜像、多架构运行、资源用量、第三方实际发送均未测试；部分滚动文档或发现页读取失败，已用固定源码核对关键结论。
