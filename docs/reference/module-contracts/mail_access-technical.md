> 本页由 Contract 技术文档生成，请勿直接编辑。

# Mail Access 技术说明

## 安装登记

Core 为每个 `(consumer, resource_id)` 在 Secret Store 保存稳定的应用 UUID 与 `mwa_` 密钥。安装重试复用该凭据；Provider 仅保存密钥哈希，不返回密钥。资源状态记录 `application_credential_secret` 引用。消费方仅收到自己资源的 `ANAS_MAIL_ACCESS_RESOURCE__<CONSUMER>__<RESOURCE>__{INTERFACE,BASE_URL,IDENTITY_DOMAIN,APPLICATION_ID,APPLICATION_SECRET}`。

资源声明固定 `webhook_path`、`configuration_path`、显示名、`anas.mail.event/v1`、支持/必需的模式和取件接口，以及是否支持历史。消费方 Hook 必须发布自身 `<MODULE>_URL` HTTPS origin；Core 组合固定路径，用户不能传入回调地址。身份域来自 Mail 的私有目录 BaseDN，不采用邮箱地址或任意 OIDC issuer。

冻结部署的启动、重试和移除从对应 Provider／消费模块的冻结 `.env` 读取可信地址与身份域；不会依赖全局环境中不存在的模块值，也不会用当前配置覆盖冻结目标。冻结模块环境缺失时拒绝执行。

`ensure/inspect/revoke` 使用 Mail 的一次性 Compose Provider 作业。Core 通过作业环境中的 `ANAS_MAIL_ACCESS_REQUEST` 交付私有 JSON；命令输出只有登记元数据。`ensure` 不创建用户绑定或订阅；重复登记只接受原身份、声明和密钥。改变地址、轮换后的旧凭据或已撤销登记均不能被安装重试覆盖。

删除资源前先在旧 Mail/数据库仍运行时执行 `revoke`，失败则阻止移除。保留元数据和已撤销订阅用于审计，不保留访问权。重新接入使用新的 resource ID，重新配置用户订阅；回滚旧安装不会自动恢复撤销。当前不支持 Core 自动轮换；私有管理命令的轮换必须同步更新消费方，旧安装凭据不可用于恢复旧值。

## 用户配置

消费方服务端访问公开的 `/api/mail/v1/discovery`，校验版本、域与固定 HTTPS 配置 URL。以本地已验证的 ANAS anchor 生成 5 分钟单次绑定请求，再跳转 Provider 返回的配置 URL。应用不得使用浏览器传入的 owner、用户邮箱或未验证的 OIDC sub。

用户在 Mail 选择邮箱、过滤条件、模式、取件接口及 `none/since/all` 历史范围。历史支持由登记声明，具体选择由用户订阅保存。保存即授权，无第二次授权弹窗。模块回跳须校验原登录会话与单次 state，再服务端读取订阅并核对 Provider、应用、身份域和人员，才建立本地账本绑定。

有私有内容后端绑定时，发现声明已实现的内容、Webhook 和分页能力；无绑定仍不可用。配置成功不等于已投递，接收确认仅表示事件及待补取义务已持久化，不等于保存全部内容。消费者按 Provider／邮箱／稳定消息 ID 幂等保存，完整正文不嵌入附件字节；MIME、正文和附件通过当前授权下的受控 URL 完整流式取得。接口、Ed25519 签名、分页窗口和恢复规则见 Mail 技术说明及接入规范；真实安装与双端 IAM 验收由配对计划记录。


内容请求复用应用访问凭据，不要求每五分钟刷新 token；五分钟配置绑定与签名时效均不改变长期订阅。游标过期或授权版本变化需要重开分页，保留本地未保存状态。收到 202 后 Provider 仍按临时快照规则保留内容。有限容量、七天保留／重试、1 MiB 正文推送和 50／200 分页等可配置默认值遵循需求 §8。消费方自己的原件大小与保留政策必须单独明确，不得把超额或部分内容记为保存成功。


修改密码只终止相关登录会话，既有长期邮件订阅保留；普通退出同样保留。停用账号、失去Mail准入或注销应用仍永久撤销，条件恢复不自动复活（2026-11-03用户确认）。
