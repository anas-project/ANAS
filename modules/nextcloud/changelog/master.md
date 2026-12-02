# Unreleased

### Removed

- 移除 SAML 登录，只支持 OIDC。原 `iam_protocol: saml` 配置需改为 `oidc` 或 `auto`；升级后启动任务停用遗留的 `user_saml`。

### Fixed

- 分块上传失败时保留其他重试请求已成功提交的分块，避免延迟失败误删分块导致最终合并 400。

- OIDC client secret 改用固定上游的环境变量输入选项；LDAP 密码经 stdin 调用原生控制台命令，避免进入进程参数。

- 统一退出先清除 Nextcloud 会话，并校验一次性回调；认证服务故障时保留本地退出和限时重试。

- 新装时等待上游安装完成，再写入系统配置。启动任务核对固定应用包的 SHA-256，复制或启用退出扩展失败时阻止就绪。

- ARM64 镜像禁用 PHP 跟踪 JIT，保留 OPcache 字节码缓存，避免 Web 请求卡住。
