# master

- 修复在 amd64 主机上构建 ARM64 Actions Controller 镜像时，Incus 客户端安装失败的问题。

- 应用发起退出（revision 3）：`/user/logout` 先结束 Forgejo 本地会话，再按 OIDC RP-Initiated Logout 跳转到 IAM discovery 的 `end_session_endpoint`（带登录时保存的 `id_token_hint`、`client_id`、已登记的 `post_logout_redirect_uri` 与一次性 `state`），IAM 结束中央会话并通知同一 SSO 会话的其他应用；回跳 `/user/oauth2/anas/logout-callback` 只接受与本浏览器 Cookie 一致的 `state`。IAM 不可用或未发布 `end_session_endpoint` 时只做本地退出。
- 后台退出补丁与 RP 退出合并为同一个源码补丁 `0001-oidc-logout.patch`；Hook 向 IAM 登记 `POST_LOGOUT_REDIRECT_URIS`。真实 LLNG 双向登出 E2E 待验收。
- 默认端口 443 时，Forgejo 地址与向 IAM 登记的登录回调、退出回跳和后台退出 URI 都不再带 `:443`。Forgejo 会从 `ROOT_URL` 去掉协议默认端口，而 LLNG 按字符串精确比对已登记 URI；此前在 443 部署上会拒绝登录和退出回跳。非默认端口保持原样。
