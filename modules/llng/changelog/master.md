# Unreleased

## Added

- 控制台现在提供登录门户和 LLNG 管理后台两个链接。链接在下次部署后出现。

## Changed

- 登录页沿用应用目录配色。手机上可切换登录方式，验证和跳转仍由 LLNG 处理。
- **不兼容（从 2.23.2-r9 升级）**：OIDC `sub` 已由用户名改为目录锚点 `anasIdentityAnchor`（r12 起设置 `oidcRPMetaDataOptionsUserIDAttr`，r15 起强制）。升级后应用看到新主体，按 `sub` 匹配账号的应用（如 Vikunja）会新建账号而不复用旧账号；管理员须在应用内手工重新关联或合并旧账号。LLNG 的配置、数据库、中央会话与签名公钥保留。（2026-12-07 用户确认）

## Fixed

- LLNG r21：修复未登录访问 LLNG 管理界面或测试站点时，登录后跳回 `https://…:80` 而打不开的问题。返回地址现在使用实际的 HTTPS 发布端口，端口为 443 时不带端口号。已有配置在容器启动时自动更正。

- LLNG r17：直接登录 LLNG 后回到绑定的门户首页；密码登录页增加转到门户改密页的入口；按 OIDC `ui_locales` 显示登录页语言，不支持的语言回落英语。修复再次登录不提升策略接收对象标志，导致在 dirwatch 观察到重新授予管理员之前登录的用户之后降权时不向 Immich 等 CAEP 应用发撤权。dirwatch 对没有后台退出通道的 SAML SP 和旧版无锚点会话，在撤销中央会话后记为限制并写日志，不再留下永不完成的待办使健康检查一直失败。LLNG 现为每个 OIDC Consumer 发布 `OIDC_END_SESSION_URL`（discovery 的 `end_session_endpoint`），Immich 配置 `browser_logout_return_url` 后可在 LLNG 下渲染。

- LLNG r19：必须改密或密码到期的用户被锁定（AD Bind 775）时，凭有效临时密码不再看到 LLNG 改密表单；新增上游补丁 `0002-ad-change-form-bind-codes.patch`，只在 Bind 错误为 532/773 时进入改密，其他失败直接拒绝。

- LLNG r18：IAM Cookie 丢失后重新登录，再从 Nextcloud 等应用退出时，LLNG 不再停在退出确认页：`id_token_hint` 免确认只要求用户一致，不再要求其 `sid` 属于当前会话（补丁 `0001-oidc-authorization-sid.patch` 变更，故不沿用已发布的 r17）。

- 按契约补齐 LLNG（r16）：新增上游补丁 `0001-oidc-authorization-sid.patch`（+43/−7 行），每次授权生成独立 `sid` 并在刷新时保留，退出开始即拒绝该会话新的授权码兑换，IAM 退出和目录撤权按授权逐个通知，撤销一个应用不影响同一浏览器会话中的其他应用，旧重试不会结束同一应用的新授权；普通退出投递失败时写入 dirwatch 既有持久待办，按退避重试并每次重新签名。用户经 LLNG 授权任一应用即登记为所有协商 CAEP 应用的策略接收对象，策略撤权可到达从未经 LLNG 登录过的这些应用。

- 按 [IAM 退出与撤权契约](../../../docs/architecture/iam-logout-revocation.md) 补齐 LLNG（r15）：渲染时拒绝把 `sub` 映射到非目录锚点的注册，以及缺少 `sub:anasIdentityAnchor:1` 或 `OIDC_LOGOUT_SESSION_REQUIRED` 不是 `false` 的 CAEP 注册；所有后台退出接收端的普通退出都带 `sid`；授权码兑换和刷新令牌时重新检查目录状态与应用准入；策略撤权的 `event_timestamp` 改为整数秒（向上取整）；持久待办写入后即推进目录游标，单个接收端失败按 5 秒起、最长 5 分钟的退避重试，健康文件增加最早待办时间与最近错误类别。

- 修正通用 SAML 注册的属性映射方向：按目录会话字段读取，再发送客户端声明的属性名；角色在原生 per-SP 宏中按当前目录组计算，重建注册时清理旧 SP 宏。

- 增加协商后的 CAEP 策略通知及持久接收对象，覆盖中央会话结束后的长效凭据撤权；普通退出保持 sid 隔离，失败重试保留原撤权截止时间。真实 LLNG→Immich 全链路仍待验收。

- 修复 LLNG 固定上游镜像只有 amd64 导致 ARM64 无法构建；改用逐包校验的官方 2.23.4 软件包和固定 Debian 多架构基础镜像，保留上游入口、默认配置和现有认证扩展。
- 修复真实 ANAS 部署中非 root 工作进程无法读取冻结账户策略而返回 500；通过原生 LLNG 配置投影策略，并在容器内安装可读的主题调色板。
- 配置修改经 stdin 进入固定原生 CLI 的进程内参数，避免签名私钥和 OIDC client secret 进入 OS argv 或原生错误输出。

目录健康探针延后完整 Portal 加载，避免周期性探针重复初始化大型 Perl 依赖；健康条件保持。
