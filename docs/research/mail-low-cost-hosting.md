---
doc_type: research
status: proposed
created: 2026-12-13
updated: 2026-12-13
evidence_as_of: 2026-12-13
---

# ANAS 邮件 Module 的免费和低成本托管选项

**保留现有 ANAS 邮箱且以零月费为目标，优先用 Cloudflare Email Routing + Worker + R2 收件。** 收件人已明确同意接收、用量较小时，发件可评估 Resend SMTP。一般对外业务通信应按实际用途选 SMTP 中继。如果必须脱离 Cloudflare，优先评估在 Oracle Cloud Always Free VM 上运行已有的 ANAS 邮件中转。整套 ANAS 邮件服务离开 NAS 则需要常驻 Linux VM，Oracle A1 是免费额度内值得验证的候选。本文查阅当前仓库 `d0b2afa8` 和供应商公开资料，未创建云资源、变更 DNS 或执行收发测试。

## 当前模块需要什么

ANAS Mail 以 Docker Compose 运行 Go 邮件服务、Docker Mailserver（DMS，提供 Postfix/Dovecot）和 Roundcube。Go 使用 Samba AD 和 OIDC，依赖 PostgreSQL 存放会话及投递状态。邮件和队列需要持久磁盘，Web 入口经 Traefik。只迁公网入口或出口可以复用现有邮箱、目录权限、备份和升级路径。整套迁至 VM 时，需要一并处理持久卷、PostgreSQL、OIDC 回调、Traefik 入口和 ANAS 恢复。若目录留在 NAS，NAS 下线仍会影响目录相关功能。现有一期包括 Worker/R2、Cloudflare 转发到 VPS、VPS 直收和 NAS 直收，正式上线仍按原计划验收。[Module 声明](https://github.com/anas-project/ANAS/blob/master/modules/mail/module.yml)、[运行组件](https://github.com/anas-project/ANAS/blob/master/modules/mail/docker-compose.yml)、[邮件一期计划](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/mail-integration.md)

## 候选与免费边界

| 方案 | 可承接的工作 | 免费额度和主要限制 |
| --- | --- | --- |
| Cloudflare Email Routing + Worker + R2 | 公网 MX、暂存原文和收件目标、NAS 恢复后补取。复用已有来源。 | Email Routing 免费，最大原始邮件 25 MiB。Workers Free 每日 10 万请求、每次 10 ms CPU。R2 Standard 每月含 10 GB·月存储、100 万次 A 类操作和 1,000 万次 B 类操作。积压和同账户用量影响实际费用。[邮件价格](https://developers.cloudflare.com/email-service/platform/pricing/)、[邮件限制](https://developers.cloudflare.com/email-service/platform/limits/)、[Workers 限额](https://developers.cloudflare.com/workers/platform/limits/)、[R2 价格](https://developers.cloudflare.com/r2/pricing/) |
| Resend SMTP | 只换发件出口。DMS 已有 Resend 预设。 | 免费计划每日 100 封、每月 3,000 封，收发共用邮件额度。发件时多个收件人分别计数，且使用政策要求收件人明确同意。Cloudflare 自有免费发件仅覆盖账号里已验证的收件地址，往其他地址发件需要 Workers Paid。[Resend 额度](https://resend.com/docs/knowledge-base/account-quotas-and-limits)、[使用政策](https://resend.com/legal/acceptable-use)、[SMTP 接入](https://resend.com/docs/send-with-smtp)、[Cloudflare 发件价格](https://developers.cloudflare.com/email-service/platform/pricing/) |
| Oracle Cloud Always Free VM | 运行现有 VPS 中转，或验证整套 ANAS 邮件栈。 | Ampere A1 当前额度为 2 OCPU、12 GB 内存，免费块存储池共 200 GB。存在主区域缺容量及低负载实例被回收的风险。A1 为 `arm64`，整套迁移前需验证目标版本的镜像。直收要实测公网入站 TCP 25。新租户默认限制出站 TCP 25，发信可走外部 SMTP 中继。[免费资源](https://docs.oracle.com/en-us/iaas/Content/FreeTier/freetier_topic-Always_Free_Resources.htm)、[出站限制](https://docs.oracle.com/en-us/iaas/releasenotes/changes/f7e95770-9844-43db-916c-6ccbaf2cfe24/) |
| Amazon SES + S3 + Lambda Event Functions | SES 接公网邮件，S3 保存原文，Lambda 处理接收事件，再由 ANAS 拉取。需要新增收件适配。 | Lambda 每月有 100 万次请求和 40 万 GB·秒免费额度。新客户自 2026-07-21 起没有 SES 专属免费额度。SES 传统收件公开价为每千封 US$0.10，另计消息分块、S3 等费用。新 AWS 账号的限时抵扣金可用于试验。新加坡有 SES 接收端点。[Lambda 价格](https://aws.amazon.com/lambda/pricing/)、[SES 价格](https://aws.amazon.com/ses/pricing/)、[AWS 免费额度变更](https://aws.amazon.com/blogs/messaging-and-targeting/introducing-amazon-simple-email-service-ses-pricing-plans/)、[地区端点](https://docs.aws.amazon.com/general/latest/gr/ses.html) |
| Google Compute Engine `e2-micro` | 可评估做轻量 VPS 中转。 | 免费额度限美国指定区域，含 30 GB·月标准磁盘。标准 VM 的公网 IPv4 每小时 US$0.005，每月有 1 小时免费，常驻约 US$3.65/月。多数项目限制对公网出站 TCP 25，587/465 可接外部 SMTP。[免费计算与磁盘](https://docs.cloud.google.com/free/docs/free-cloud-features)、[IP 价格](https://cloud.google.com/vpc/network-pricing)、[SMTP 限制](https://docs.cloud.google.com/compute/docs/tutorials/sending-mail) |
| Zoho Mail Free | 把邮箱直接交给托管商，适合只需少量普通自定义域邮箱。 | 美国、欧洲和印度数据中心的免费方案支持一个域、至多 5 人、每人 5 GB，免费版无 IMAP/POP/ActiveSync。用户使用 Zoho 邮箱，ANAS 的 Roundcube、目录分箱及 Mail Access 集成需另行评估。[Zoho 官方比较](https://www.zoho.com/mail/compare/overview.html) |

## Cloudflare Email Routing 配 AWS Lambda

可行。域名 MX 仍指向 Cloudflare，Email Routing 把邮件交给 Email Worker。Worker 拿到原始 MIME 流及实际 SMTP 信封目标 `message.to`，再通过受认证的 HTTPS 调用 Lambda，或先写对象存储后触发 Lambda。公网接收由 Cloudflare 承担，因此这条路径无需 SES。[Cloudflare 路由规则](https://developers.cloudflare.com/email-service/configuration/email-routing-addresses/)、[Email Worker API](https://developers.cloudflare.com/email-service/api/route-emails/email-handler/)、[Lambda Function URL](https://docs.aws.amazon.com/lambda/latest/dg/urls-invocation.html)

| 目标 | 路径 | 与现有 ANAS 的衔接 |
| --- | --- | --- |
| 让 Lambda 执行解析附件或业务自动化 | Worker → R2，原文和收件记录持久化后，由独立任务通知 Lambda，或由 Lambda 定时拉取。Lambda 按权限读取所需原文。 | NAS 继续通过原有接口补取。独立任务将跨云调用移出 SMTP 接收过程，Lambda 处理失败可另外重试。重复通知按来源、消息和目标幂等处理。[现有 Worker](https://github.com/anas-project/ANAS/blob/master/modules/mail/cloudflare/worker.mjs)、[Cloudflare SMTP 完成时序](https://developers.cloudflare.com/email-service/api/route-emails/email-handler/#smtp-replies-and-retries) |
| 用 AWS 存储替换 R2 | Worker 将原文直传私有 S3，S3 事件触发 Lambda，再供 NAS 补取。 | 需要把真实信封目标及接收时的邮箱归属与原文持久绑定，并让 ANAS 能列出、下载和确认待投递记录。S3 事件可能重复，原文和收件记录成功保存后才能确认接收。[S3 授权上传](https://docs.aws.amazon.com/AmazonS3/latest/userguide/using-presigned-url.html)、[S3 事件通知](https://docs.aws.amazon.com/AmazonS3/latest/userguide/EventNotifications.html) |

Cloudflare 的入站原始邮件上限为 **25 MiB**，常规 Lambda Event Functions 的同步请求上限为 **6 MB**，所以通用链路应通过对象存储传递原文，函数请求携带引用。分箱使用 `message.to` 绑定收到邮件当时的目标邮箱。Cloudflare 按信封收件人调用 Worker，发送端重试可能再次触发已处理的目标，需保留现有逐目标确认及幂等机制。[Cloudflare 邮件上限](https://developers.cloudflare.com/email-service/platform/limits/)、[分收件人与重投](https://developers.cloudflare.com/email-service/api/route-emails/email-handler/#smtp-replies-and-retries)、[Lambda 限额](https://docs.aws.amazon.com/lambda/latest/dg/gettingstarted-limits.html)

Lambda Event Functions 每月含 100 万次请求与 40 万 GB·秒免费用量。将原文改存 S3 后，存储、请求和流量按 S3 的适用规则另计。单纯保证 NAS 离线期间能收件，现有 Worker/R2 已提供持久暂存路径。Lambda 适合有具体的 AWS 处理任务时接入。本组合尚未实机验证。[Lambda 价格](https://aws.amazon.com/lambda/pricing/)、[S3 价格](https://aws.amazon.com/s3/pricing/)

## 收件替换需要核对的行为

- **AWS。** 常规 Lambda Event Functions 由事件驱动，公网 SMTP 入口由 SES 提供。SES 接收规则可先保存原文再触发函数，接收事件提供匹配的 SMTP 信封收件人。要替换现有来源，还要持久绑定原文、收件地址和接收时的邮箱归属，在 NAS 离线、事件迟到或重复时仍能正确补取。现有一期暂未纳入该方案。[AWS 接收规则](https://docs.aws.amazon.com/ses/latest/dg/receiving-email-concepts.html)、[SES 事件字段](https://docs.aws.amazon.com/ses/latest/dg/receiving-email-notifications-contents.html)、[既有接入研究](./mail-non-cloudflare-inbound.md)
- **Resend 收件。** 有自定义域、Webhook、API 和原文下载，可研究独立业务地址。API 的 `received_for` 从 `Received` 邮件头读取，现有资料未证实它能为 Bcc（密送）和跨邮箱投递提供可信的 SMTP 信封目标。接入 ANAS 多邮箱前需验证这一点和离线补取。[接收介绍](https://resend.com/docs/dashboard/receiving/introduction)、[原文和收件字段](https://resend.com/docs/api-reference/emails/retrieve-received-email)
- **ImprovMX 免费转发。** 可将一个域的最多 25 个别名转往其他已存在的邮箱，每日最多转发 500 封，免费版带 7 天邮件日志。日志与转发适合简单别名，NAS 离线后恢复需要独立的持久原文与补取能力。[ImprovMX 套餐](https://www.improvmx.com/pricing/)

AWS 也可以只做发件出口。SES SMTP 可使用 DMS 的兼容 SMTP 配置，按 SES 发件规则计费。新 SES 账号发往未验证的收件地址前需申请退出沙盒。[SES SMTP](https://docs.aws.amazon.com/ses/latest/dg/send-email-smtp.html)、[生产访问](https://docs.aws.amazon.com/ses/latest/dg/request-production-access.html)

如果只需要 NAS 断网期间继续收信，优先保留现有云端暂存路径。如果必须更换公网入口，先比较已有 VPS 中转与 Oracle 实际可用资源。选择任何新入口前，用隔离子域验证真实入站、NAS 离线补取、Bcc 或多目标分箱以及恢复后去重。整套迁移还需实际验证登录、备份恢复和升级。
