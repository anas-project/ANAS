<!-- Generated from cases.yml by cmd/gen-test-case-docs. DO NOT EDIT. -->

# IAM 登录入口与后台登出体验

> 需求来源：[`auth-entry-and-signout.md`](../../../dev-docs/requirements/auth-entry-and-signout.md)
>
> 实施计划：[`auth-entry-and-signout.md`](../../../dev-docs/plans/archived/auth-entry-and-signout.md)
> 本文由同目录 `cases.yml` 生成；修改用例后运行 `go run ./cmd/gen-test-case-docs`。

## 覆盖总览

| 用例 ID | 级别 | 需求 ID | 实现 |
| --- | --- | --- | --- |
| `AUTHUX-T-002` | unit | `AUTHUX-R-003`、`AUTHUX-R-006`、`AUTHUX-R-007` | test-env/playwright/auth-entry-and-signout.test.mjs |
| `AUTHUX-T-003` | e2e | `AUTHUX-R-003`、`AUTHUX-R-006`、`AUTHUX-R-007` | test-env/playwright/portal-session-llng-native.mjs |
| `AUTHUX-T-004` | unit | `AUTHUX-R-004` | modules/user_portal/portal/oidc_language_test.go<br>test-env/playwright/auth-language.test.mjs |
| `AUTHUX-T-008` | unit | `AUTHUX-R-006` | modules/user_portal/portal/session_feedback_test.go |
| `AUTHUX-T-010` | unit | `AUTHUX-R-003`、`AUTHUX-R-007` | modules/user_portal/hook/main_test.go<br>modules/llng/hook/authentication_test.go<br>test-env/scripts/llng-session-scope-test.sh |
| `AUTHUX-T-011` | e2e | `AUTHUX-R-001`、`AUTHUX-R-002`、`AUTHUX-R-004` | test-env/playwright/auth-llng-entry-native.mjs |
| `AUTHUX-T-012` | e2e | `AUTHUX-R-005` | test-env/playwright/llng-password-oidc.config.mjs<br>test-env/playwright/llng-password-oidc.spec.mjs<br>test-env/scripts/llng-directory-fixture.py |

## `AUTHUX-T-002` 后台退出反馈

- 级别：`unit`
- 覆盖需求：`AUTHUX-R-003`、`AUTHUX-R-006`、`AUTHUX-R-007`
- 需求复核摘要：`sha256:57f01d153c589aca7ee7dc7c30ea86ac4974a40c4d42997f559cf20d3ef51554`
- 实现复核摘要：`sha256:66f79737bb2b62cdc5f1dda05b7b931001005544ff47aa9853aa9907cf5b1535`
- Fixture：专属假域Samba与候选门户；本地页面使用生产源和受控API
- 目标能力：`node`、`playwright-chromium`
- Oracle 来源：`return-value`、`ui`、`api`
- 有效性证明：`counterexample`
- 有效性证据：去掉退出抑制或迟到响应检查会破坏对应断言；故障返回不得报告成功。
- 超时：`2m`
- 敏感数据：不记录密码、Cookie、JWT或完整授权URL；私有输入仅在测试目录且结束即删除

前置条件：

- 安装锁定依赖；页面测试可用 PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH 指定Chrome

执行步骤：

- 先核对正常入口，再测试恢复、协议目标与退出失败边界；实际流程按脚本断言执行

可观察断言：

- 退出立即回匿名首页，临时卡片按应用名称汇总，完成必须有确认
- 退出意图跨标签页和刷新保留，迟到结果不能恢复个人内容
- 短期回执无身份或票据，关闭继续清理，未知与重试保留真实性

反例与故障路径：

- 错误组织、禁用/删除/需改密、协议路径和迟到会话响应
- 失败与超时不得伪报成功；保留重试与主页

清理：

- 关闭浏览器；原生测试按专属标签回收容器、引擎、假域和凭据；默认Docker只读比较

执行入口：

```bash
node test-env/playwright/auth-entry-and-signout.test.mjs
```

有效性验证入口：

```bash
node test-env/playwright/auth-entry-and-signout.test.mjs
```

## `AUTHUX-T-003` 真实目录和恢复登录、门户跳转及独立浏览器退出

- 级别：`e2e`
- 覆盖需求：`AUTHUX-R-003`、`AUTHUX-R-006`、`AUTHUX-R-007`
- 需求复核摘要：`sha256:57f01d153c589aca7ee7dc7c30ea86ac4974a40c4d42997f559cf20d3ef51554`
- 实现复核摘要：`sha256:9b4e484990231cacf8f61373853f07b392c8f00d1f44abb4f36df6ae312936ac`
- Fixture：固定 LLNG 2.23.4、专属假域 Samba 与候选门户；本地页面使用生产源和受控 API
- 目标能力：`node`、`playwright-chromium`、`ssh`、`isolated-docker`、`native-oidc`
- Oracle 来源：`return-value`、`ui`、`api`
- 有效性证明：`counterexample`
- 有效性证据：去掉服务端入口过滤、退出抑制或迟到响应检查会破坏对应断言；故障返回不得报告成功。
- 超时：`10m`
- 敏感数据：不记录密码、Cookie、JWT或完整授权URL；私有输入仅在测试目录且结束即删除

前置条件：

- 原生用例的 ANAS_AUTH_BROWSER_INPUT 为本轮0600假域输入，ANAS_AUTH_BROWSER_REPORT 指向非Git报告；不得使用生产账号
- PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH 可指定本机Chrome
- finance 可通过 ANAS_TEST_BROWSER_WS_ENDPOINT 使用同机隔离浏览器；未获明确授权时测试凭据留在主机，不导出管理员凭据或远端浏览器控制端点；本轮两个普通测试账号已获本机 Chrome 授权

执行步骤：

- 先核对正常入口，再测试恢复、协议目标与退出失败边界；实际流程按脚本断言执行

可观察断言：

- 退出立即回匿名首页，临时卡片按应用名称汇总，完成必须有确认
- 退出意图跨标签页和刷新保留，迟到结果不能恢复个人内容
- 短期回执无身份或票据，关闭继续清理，未知与重试保留真实性

反例与故障路径：

- 错误组织、禁用/删除/需改密、协议路径和迟到会话响应
- 失败与超时不得伪报成功；保留重试与主页

清理：

- 关闭浏览器；原生测试按专属标签回收容器、引擎、假域和凭据；默认Docker只读比较

执行入口：

```bash
node test-env/playwright/portal-session-llng-native.mjs
```

有效性验证入口：

```bash
node test-env/playwright/portal-session-llng-native.mjs
```

## `AUTHUX-T-004` 门户语言随登录与静默检查传递

- 级别：`unit`
- 覆盖需求：`AUTHUX-R-004`
- 需求复核摘要：`sha256:88ab290c0fb0ad09cf2418bac256f8ca8569d9bb63e01411ba4e655901d1fb32`
- 实现复核摘要：`sha256:9e01f2dbe47832f992f88a7696efd0fdab3f2e5c002a9e5c438668fc6c13e06e`
- Fixture：专属假域Samba与候选门户；本地页面使用生产源和受控API
- 目标能力：`go`、`node`、`playwright-chromium`、`ssh`、`isolated-docker`
- Oracle 来源：`return-value`、`ui`、`api`
- 有效性证明：`counterexample`
- 有效性证据：删除门户语言传递或标准化，Go/页面八语断言失败
- 超时：`8m`
- 敏感数据：不记录密码、Cookie、JWT或完整授权URL；私有输入仅在测试目录且结束即删除

前置条件：

- 安装锁定依赖；页面测试可用 PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH 指定Chrome

执行步骤：

- 先核对正常入口，再测试恢复、协议目标与退出失败边界；实际流程按脚本断言执行

可观察断言：

- 八种门户语言随门户登录、静默检查和标准 OIDC ui_locales 传递；不支持或非法语言不进入授权请求

反例与故障路径：

- 错误组织、禁用/删除/需改密、协议路径和迟到会话响应
- 失败与超时不得伪报成功；保留重试与主页

清理：

- 关闭浏览器；原生测试按专属标签回收容器、引擎、假域和凭据；默认Docker只读比较

执行入口：

```bash
go test ./modules/user_portal/portal -run "TestAuthorizationLanguage|TestLoginNormalizesLanguage"
node test-env/playwright/auth-language.test.mjs
```

有效性验证入口：

```bash
go test ./modules/user_portal/portal -run "TestAuthorizationLanguage|TestLoginNormalizesLanguage"
node test-env/playwright/auth-language.test.mjs
```

## `AUTHUX-T-008` 退出抑制及回调并发撤销

- 级别：`unit`
- 覆盖需求：`AUTHUX-R-006`
- 需求复核摘要：`sha256:f559a7ffdde2e98821a1002f1c87ae5cdef8c274f9bd6bc88b1c7ca5f607943f`
- 实现复核摘要：`sha256:1faf3135d51f7b073668a7a9b0a0c07fdab9a644700ed22cd5982f0e2c49bad9`
- Fixture：专属假域Samba与候选门户；本地页面使用生产源和受控API
- 目标能力：`go`
- Oracle 来源：`return-value`
- 有效性证明：`counterexample`
- 有效性证据：反例断言拒绝旧会话恢复、未登记目标和协议路径改写。
- 超时：`2m`
- 敏感数据：不记录密码、Cookie、JWT或完整授权URL；私有输入仅在测试目录且结束即删除

前置条件：

- 安装锁定依赖；页面测试可用 PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH 指定Chrome

执行步骤：

- 先核对正常入口，再测试恢复、协议目标与退出失败边界；实际流程按脚本断言执行

可观察断言：

- 退出抑制及回调并发撤销及恢复/协议/任意跳转反例

反例与故障路径：

- 错误组织、禁用/删除/需改密、协议路径和迟到会话响应
- 失败与超时不得伪报成功；保留重试与主页

清理：

- 关闭浏览器；原生测试按专属标签回收容器、引擎、假域和凭据；默认Docker只读比较

执行入口：

```bash
go test -race ./modules/user_portal/portal -run "TestExplicitLogout|TestLogoutWins|TestConcurrentLogout|TestSuppressed"
```

有效性验证入口：

```bash
go test -race ./modules/user_portal/portal -run "TestExplicitLogout|TestLogoutWins|TestConcurrentLogout|TestSuppressed"
```

## `AUTHUX-T-010` LLNG 当前会话退出与目录安全撤销分离

- 级别：`unit`
- 覆盖需求：`AUTHUX-R-003`、`AUTHUX-R-007`
- 需求复核摘要：`sha256:bafcec330b09ed8bc01821cde027b18914fbf17d84df440efdfe8c16779d6768`
- 实现复核摘要：`sha256:a77e809b2bf5dcd8219288a11977a08e63e7828039495fb2abb765a19a57d1c7`
- Fixture：固定 LLNG 2.23.4、真实 Hook 渲染与 Perl 原生扩展测试
- 目标能力：`go`、`docker`
- Oracle 来源：`return-value`
- 有效性证明：`counterexample`
- 有效性证据：去掉 sid 登记会重现真实双浏览器退出失败；省略局部恢复时 Perl 成功与失败分支断言失败。
- 超时：`2m`
- 敏感数据：不记录密码、Cookie、JWT或完整授权URL；私有输入仅在测试目录且结束即删除

前置条件：

- 在安装固定 LLNG 依赖的隔离镜像中运行 Perl 用例

执行步骤：

- 验证门户按提供方登记注销范围、重新认证父应用映射及目录回执失败恢复

可观察断言：

- LLNG 普通退出携带 sid
- 重新认证客户端的目录撤销按用户通知父应用；成功或失败都恢复原生按会话注销设置

反例与故障路径：

- 错误客户端、无接收能力、失败通知均不伪报成功
- 目录撤销不得把子客户端 sid 错当成父应用 sid

清理：

- 关闭浏览器；原生测试按专属标签回收容器、引擎、假域和凭据；默认Docker只读比较

执行入口：

```bash
go test ./modules/user_portal/hook ./modules/llng/hook
sh test-env/scripts/llng-session-scope-test.sh
```

有效性验证入口：

```bash
go test ./modules/user_portal/hook ./modules/llng/hook
sh test-env/scripts/llng-session-scope-test.sh
```

## `AUTHUX-T-011` LLNG 目录登录入口直达门户与语言传递

- 级别：`e2e`
- 覆盖需求：`AUTHUX-R-001`、`AUTHUX-R-002`、`AUTHUX-R-004`
- 需求复核摘要：`sha256:20e06b8bb8f6f2fb76ecfeb75bec2daf504bffe7eccacf8287b4a0811e262733`
- 实现复核摘要：`sha256:a2b6eccc850eaf24704434908f1ee2bbf6177329fbee101c9d9b9dcc99f9f9aa`
- Fixture：nans 任务专属引擎上的 LLNG、候选门户与 llngtest.invalid 假域 Samba；一名不属于管理员组的普通测试账号
- 目标能力：`node`、`playwright-chromium`、`ssh`、`isolated-docker`、`native-oidc`
- Oracle 来源：`ui`、`api`、`return-value`
- 有效性证明：`counterexample`
- 有效性证据：LLNG 停留在应用菜单、丢失 ui_locales、改密入口缺失或丢失语言时对应断言失败；2026-12-07 nans r3（LLNG r18）执行 37/37 通过。
- 超时：`10m`
- 敏感数据：不记录密码、Cookie、JWT或完整授权URL；私有输入仅在测试目录且结束即删除

前置条件：

- ANAS_AUTH_BROWSER_INPUT 为本轮0600假域输入（portal、iam、manager、username、password），ANAS_AUTH_BROWSER_REPORT 指向非Git报告；不得使用生产账号
- ANAS_TEST_ENTRY_IP 指向测试入口；PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH 可指定本机Chrome

执行步骤：

- 匿名直接打开 LLNG 入口并以目录账号登录，确认落到门户首页
- 已有会话再次打开入口、普通账号访问 Manager、携带不可信 url 参数登录
- 按门户八语打开门户，检查静默检查与登录请求的 ui_locales、LLNG 页面语言及改密入口回到门户改密页

可观察断言：

- 直接打开 LLNG 入口登录后进入门户首页，URL 不含令牌，/api/me 为 200
- 普通目录账号不能打开 LLNG Manager
- 门户语言经 ui_locales 传给 LLNG，LLNG 页面无未翻译空白标签
- LLNG 登录页改密入口打开门户改密页并保持同一语言

反例与故障路径：

- 不可信 url 参数不能成为登录后目标
- 非管理员访问 Manager 必须失败

清理：

- 关闭浏览器；按专属标签回收测试会话、容器与假域凭据

执行入口：

```bash
node test-env/playwright/auth-llng-entry-native.mjs
```

有效性验证入口：

```bash
node test-env/playwright/auth-llng-entry-native.mjs
```

## `AUTHUX-T-012` LLNG 页内改密：语言、拒绝场景与原始 OIDC 请求（复用 LLNG 改密用例）

- 级别：`e2e`
- 覆盖需求：`AUTHUX-R-005`
- 需求复核摘要：`sha256:650309e1e4274a5e5648f70debae164252624e3b950db9efbea81e25ef89b6ae`
- 实现复核摘要：`sha256:6ee62cbd13679f7b3df4e057bb3528d8baf4e8a8185a3d620de1a0193c42991d`
- Fixture：nans 任务专属引擎上的 LLNG、用户门户、Vikunja 与 llngtest.invalid 假域 Samba；pwdLastSet=0 用户与临时缩短 maxPwdAge 后真正到期的用户；控制目录执行锁定/停用测试用户与暂停 samba_dc
- 目标能力：`docker`、`ssh`、`samba`、`browser`
- Oracle 来源：`api`、`ui`
- 有效性证明：`counterexample`
- 有效性证据：拒绝场景使用本可进入改密表单的有效临时密码，同一用户随后正常进入表单并完成改密，作为正向对照；锁定由目录计算标志 0x10 确认；语言比较以英文文本为反例。
- 超时：`20m`
- 敏感数据：关闭 trace、截图、视频；报告不保存密码、token、授权码或 state 值

前置条件：

- 只使用一次性测试域账号；浏览器凭据 JSON 文件权限为 0600
- ANAS_TEST_PASSWORD_FLOW=reset 或 expired
- reset 模式需要 ANAS_TEST_CONTROL_DIR，由宿主侧执行 llng-directory-fixture（只改本次运行创建的测试用户）和 pause/unpause samba_dc

执行步骤：

- 从门户以 8 种语言发起登录（ui_locales），以正确旧/临时密码进入改密表单，核对 LLNG 显示语言与提示文本，不改密、不建会话
- reset 模式：从 Vikunja 发起 OIDC，分别在测试用户锁定、停用、用户不存在、目录不可达（暂停 samba_dc）时提交可进入改密表单的密码，之后恢复
- 从 Vikunja 发起 OIDC，先提交错误旧密码
- 以正确旧/临时密码进入 LLNG 页内改密表单并改密
- 以新密码重新登录，核对原 OIDC 请求回跳与应用会话
- 全程记录请求与页面 URL，核对不含密码、令牌或令牌参数

可观察断言：

- 改密表单按门户所传语言显示（LLNG currentLanguage 为预期语言、可见标签无空白、非英文语言的提示文本不同于英文）
- 错误旧密码、锁定、停用、不存在和目录不可达均不出现改密表单、不产生 LLNG 会话 Cookie、不回调授权码、应用无令牌
- 773/532 用户在 LLNG 页内改密后重新登录，回跳 state 与原请求一致且只回调一次，应用用户 API 200
- 所有请求与页面 URL 不含所用密码、应用令牌，也不含 access_token/id_token/refresh_token/token/password 参数

反例与故障路径：

- 错误旧密码
- 账号锁定
- 账号停用
- 用户不存在
- 目录不可达（网络故障）
- URL 携带密码或令牌

清理：

- 解锁、启用测试用户并恢复 samba_dc，恢复测试域 maxPwdAge，关闭浏览器，删除临时凭据与专用测试栈

执行入口：

```bash
npm run e2e:llng-password-oidc
```

有效性验证入口：

```bash
npm run e2e:llng-password-oidc
```
