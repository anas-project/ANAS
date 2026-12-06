# IAM 退出与撤权契约

> 状态：**规范已确认**（2026-12-05）。LLNG 按本文实现；其余 Consumer 按本文适配中。2026-12-06 用户决定删除 Casdoor 与 Authelia Module。

本文规定 IAM Provider 与 OIDC Consumer Module 之间“退出”和“撤权”通知的统一格式与双方义务。
它最初由已删除的 Casdoor Module 方案整理而来，**所有现有和新增的 IAM Provider（含 LLNG）与应用 Module 都必须遵守**。
验收条件仍在[双向登出要求](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/module-iam-bidirectional-logout.md)
与[IAM Provider 准入要求](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/iam-provider.md)中；
本文是这些要求的技术契约，二者冲突时先修正文档再实施。

关键词“必须”“不得”“应该”具有规范性。

## 1. 两类通知

| 类型 | 何时发出 | 作用范围 | Consumer 应撤销什么 |
| --- | --- | --- | --- |
| **普通退出** | 用户退出 IAM、退出某个应用后 IAM 通知同一 SSO 会话的其他应用、管理员结束某个会话 | 一个 `sid` 对应的那次授权 | 只结束该 `sid` 的应用会话；用户自建的 API Key、分享链接、PAT 等独立凭据保留 |
| **策略撤权** | 目录中账号停用、删除，被移出该应用的准入组（`APP_<app>`、`APP_all`、管理员组），或失去管理员角色 | 该用户（`sub`）在该应用的全部访问 | 撤销该用户在 `event_timestamp` 之前签发或创建的全部会话与凭据，包括 API Key、分享、PAT、已建立的长连接 |

两类通知都走同一个标准 [OIDC Back-Channel Logout](https://openid.net/specs/openid-connect-backchannel-1_0.html)
接收端，用 Logout Token 的 `events` 区分：策略撤权额外带
[CAEP `session-revoked`](https://openid.net/specs/openid-caep-1_0.html) 事件成员。
这是 ANAS 选定的事件扩展，不是完整的 SSF（Shared Signals Framework）部署，没有事件流管理接口。

## 2. 主体标识

- 所有 ID Token、UserInfo、Logout Token 的 `sub`，以及 SAML NameID，必须是目录永久锚点
  `anasIdentityAnchor` 的值，与用户名、邮箱、显示名和 IdP 内部 ID 无关。
- 应用按 `iss` + `sub` 定位本地用户。改名不改变 `sub`；同名新账号有新的 `sub`。
- Consumer 请求策略撤权时，必须在注册的 `ATTRIBUTES` 中声明 `sub:<SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE>:1`。
  Provider 必须在渲染时拒绝没有该声明、或把 `sub` 映射为其他属性的注册。

## 3. 注册与协商

沿用现有通用 IAM 注册字段，不新增请求接口：

| 字段 | 谁写 | 含义 |
| --- | --- | --- |
| `ANAS_IAM_CLIENT__<APP>__OIDC_LOGOUT_URI` | Consumer | 后台退出接收端 HTTPS 地址 |
| `ANAS_IAM_CLIENT__<APP>__OIDC_LOGOUT_METHODS` | Consumer | 含 `backchannel` |
| `ANAS_IAM_CLIENT__<APP>__OIDC_LOGOUT_SESSION_REQUIRED` | Consumer | 普通退出为 `true`；请求策略撤权时必须为 `false`（允许只带 `sub` 的通知） |
| `ANAS_IAM_BINDING__<APP>__OIDC_CAEP_EVENTS` | Provider | Provider 支持的事件集合，当前只有 `session-revoked` |
| `ANAS_IAM_CLIENT__<APP>__OIDC_CAEP_EVENTS` | Consumer | 仅当 Provider 绑定中出现 `session-revoked` 时才写入同值；否则删除 |

规则：

1. Consumer 只能请求 Provider 已发布的事件；Runner 与 Provider Hook 必须在渲染前拒绝未知值、非 OIDC 协议、
   缺少 back-channel 地址或 `SESSION_REQUIRED` 不是 `false` 的组合。
2. 上游应用没有后台退出能力时，Module 必须省略全部 `OIDC_LOGOUT_*` 与 `OIDC_CAEP_EVENTS`，
   并在 README 写明“仅本地退出”，不得登记普通退出页冒充接收端。
3. 只有协商成功的应用才会收到策略撤权通知；未协商的应用只收到普通退出。

## 4. Logout Token 格式

两类通知共有的要求：RS256（或 Provider 公布的其他非对称算法）签名；`iss` 为 Provider issuer；
`aud` 为该应用的 client ID；`iat`、`exp`（有效期不超过几分钟）、唯一的 `jti`；不得含 `nonce`；
`events` 必须含 `http://schemas.openid.net/event/backchannel-logout`，其值为空对象。

**普通退出**：

```json
{
  "iss": "https://auth.example", "aud": "client-id", "iat": 1796401000, "exp": 1796401120,
  "jti": "…", "sub": "<anchor>", "sid": "<该次授权的 sid>",
  "events": { "http://schemas.openid.net/event/backchannel-logout": {} }
}
```

**策略撤权**：

```json
{
  "iss": "https://auth.example", "aud": "client-id", "iat": 1796401000, "exp": 1796401120,
  "jti": "…", "sub": "<anchor>",
  "sub_id": { "format": "iss_sub", "iss": "https://auth.example", "sub": "<anchor>" },
  "events": {
    "http://schemas.openid.net/event/backchannel-logout": {},
    "https://schemas.openid.net/secevent/caep/event-type/session-revoked": {
      "initiating_entity": "policy",
      "event_timestamp": 1796400990
    }
  }
}
```

- 策略撤权**不得**带 `sid`；`events` 恰好两个成员；`sub_id` 必须与 `iss`、`sub` 一致。
- `event_timestamp` 是 Provider 首次捕获目录变化的时间（Unix 秒），重试时保持不变，不得晚于 `iat` 30 秒以上。

## 5. Provider 义务

1. **`sid` 按授权区分**：每次授权码签发生成独立 `sid`，写入 ID Token，刷新时保留原 `sid`。
   普通退出只通知持有该 `sid` 的应用，不得因一个应用退出而撤销同一浏览器会话中其他应用的独立授权。
2. **监听目录**：必须消费 [目录事件日志](directory-event-journal.md)，识别第 1 节列出的撤权情形；
   不能依赖“用户下次登录时才发现”。账号停用、删除和移出准入组都必须触发。
3. **先持久后投递**：发现撤权后，先把“用户锚点、目标应用、`event_timestamp`、待通知的 `sid`”原子写入持久待办
   （fsync），再撤销 Provider 内部的会话与令牌，最后逐个投递。重启后从待办继续。
4. **重试**：接收端返回非 2xx 或连接失败时按退避持续重试，直到成功；每次重试重新签发 Logout Token
   （新 `jti`、`iat`、`exp`），`event_timestamp` 不变。单个应用失败不得阻塞其他应用和目录游标。
5. **无活跃令牌也要通知**：用户已退出 IAM 或没有活跃令牌时，策略撤权仍按锚点投递给所有协商应用，
   因为应用自己的会话和凭据可能仍然有效。
   例外：不保存用户目录副本的 Provider（如 LLNG）可以把“所有协商应用”限定为曾经通过本 Provider 授权过任一应用的用户；
   此时用户第一次经本 Provider 授权任一应用，就必须登记为所有协商应用的接收对象。应用凭据只来自更早的其他 IAM
   且从未经本 Provider 授权的用户不在覆盖范围内。
6. **复查准入**：授权码兑换和刷新令牌时必须重新检查用户状态与应用准入组，已撤权的请求必须拒绝。
7. **重新准入**：用户恢复准入后的新授权不受旧事件影响；新的撤权产生新的 `event_timestamp`。
8. **可观测**：提供待办数量、最早待办时间和最近错误的健康状态；日志不得记录完整令牌。

## 6. Consumer 义务

1. **接收端**：接受 HTTPS `POST`、`application/x-www-form-urlencoded` 的 `logout_token`；
   不依赖 Cookie、CSRF 或浏览器交互；限制请求体大小。
2. **校验**：经 discovery 的 JWKS 验签；校验 `iss`、`aud`（多个 `aud` 时校验 `azp`）、`iat` 时效窗口、`exp`、
   `jti` 防重放、`events` 结构；拒绝含 `nonce` 或格式不符第 4 节的令牌。拒绝时返回 4xx 且不改变任何会话。
3. **普通退出**：只结束该 `sid` 对应的应用会话（含由它派生的长连接），不撤销独立凭据。
4. **策略撤权**：撤销该 `sub` 在 `event_timestamp` 当时及之前签发或创建的全部会话与凭据；
   之后新建的凭据必须保留，这样重试不会误伤重新准入后的新登录。
5. **先持久再应答**：撤权结果必须持久化（跨重启生效）后才返回 200；本地存储失败时返回 503，让 Provider 重试。
   重复投递必须幂等。
6. **不扩大范围**：同一用户在其他应用、其他用户的会话不受影响；不得因校验失败或普通退出而撤销独立凭据。
7. **登记与文档**：Module 只在接收端真实可用时登记第 3 节字段，并在技术文档写明撤销了哪些凭据、
   哪些不受影响，以及对应的验收记录。

## 7. 参考实现

- Provider：LLNG Module——授权码会话 `sid` 补丁 `modules/llng/llng/patches/0001-oidc-authorization-sid.patch`、
  OIDC 撤权扩展 `modules/llng/llng/AnasOIDC.pm`、目录事件监听 `DirectoryWatch.pm`、撤权投递 `DirectoryRevoke.pm`
  与按应用准入计算接收方 `PolicyRecipients.pm`（均在 `modules/llng/llng/`），见 [LLNG 技术实现](/reference/modules/llng/technical)。
- Consumer 接收端：oauth2_proxy 网关（`modules/oauth2_proxy/oauth2_proxy/logout.go`）、
  MeshCentral（`modules/meshcentral/meshcentral/oidc-session.js`），以及 Immich、Gopeed 的 Module 实现。
- 其他 Provider 必须按本文补齐，不得以 Provider 私有字段或格式替代。

## 8. 与标准的关系

普通退出完全是标准 OIDC Back-Channel Logout。策略撤权在同一 Logout Token 中加入标准 CAEP 事件成员，
标准协议本身无法表达“目录撤权”与“用户退出”的区别、按应用撤权和原始事件时间，因此由本契约补足。
目前 LLNG 和 ANAS 接入的应用都没有 SSF 实现，改走完整 SSF 需要更多补丁，暂不采用；
背景见历史研究[Casdoor 上游升级与补丁缩减](../research/casdoor-upstream-patch-reduction.md)。
