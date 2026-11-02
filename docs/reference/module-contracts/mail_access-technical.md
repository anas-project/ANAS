> 本页由 Contract 技术文档生成，请勿直接编辑。

# Mail Access 技术说明

## 安装登记

Core 为每个 `(consumer, resource_id)` 在 Secret Store 保存稳定的应用 UUID 与 `mwa_` 密钥。安装重试复用该凭据；Provider 仅保存密钥哈希，不返回密钥。资源状态记录 `application_credential_secret` 引用。消费方仅收到自己资源的 `ANAS_MAIL_ACCESS_RESOURCE__<CONSUMER>__<RESOURCE>__{INTERFACE,BASE_URL,IDENTITY_DOMAIN,APPLICATION_ID,APPLICATION_SECRET}`。

资源声明固定 `webhook_path`、`configuration_path`、显示名、`anas.mail.event/v1`、支持/必需的模式和取件接口，以及是否支持历史。消费方 Hook 必须发布自身 `<MODULE>_URL` HTTPS origin；Core 组合固定路径，用户不能传入回调地址。身份域来自 Mail 的私有目录 BaseDN，不采用邮箱地址或任意 OIDC issuer。

`ensure/inspect/revoke` 使用 Mail 的一次性 Compose Provider 作业。Core 通过作业环境中的 `ANAS_MAIL_ACCESS_REQUEST` 交付私有 JSON；命令输出只有登记元数据。`ensure` 不创建用户绑定或订阅；重复登记只接受原身份、声明和密钥。改变地址、轮换后的旧凭据或已撤销登记均不能被安装重试覆盖。

删除资源前先在旧 Mail/数据库仍运行时执行 `revoke`，失败则阻止移除。保留元数据和已撤销订阅用于审计，不保留访问权。重新接入使用新的 resource ID，重新配置用户订阅；回滚旧安装不会自动恢复撤销。当前不支持 Core 自动轮换；私有管理命令的轮换必须同步更新消费方，旧安装凭据不可用于恢复旧值。

## 用户配置

消费方服务端访问公开的 `/api/mail/v1/discovery`，校验版本、域与固定 HTTPS 配置 URL。以本地已验证的 ANAS anchor 生成 5 分钟单次绑定请求，再跳转 Provider 返回的配置 URL。应用不得使用浏览器传入的 owner、用户邮箱或未验证的 OIDC sub。

用户在 Mail 选择邮箱、过滤条件、模式、取件接口及 `none/since/all` 历史范围。历史支持由登记声明，具体选择由用户订阅保存。保存即授权，无第二次授权弹窗。模块回跳须校验原登录会话与单次 state，再服务端读取订阅并核对 Provider、应用、身份域和人员，才建立本地账本绑定。

发现中的内容/投递能力仍为 false。配置成功不等于已投递；消费者不得对尚未持久处理的事件返回成功。最终事件必须按稳定邮件 ID 幂等处理，完整正文不嵌入附件字节，附件和原始 MIME 通过有范围、可撤销的授权 URL 取得。遗漏恢复、历史分页和真实投递验收仍由主题计划跟踪。
