<!-- Generated from cases.yml by cmd/gen-test-case-docs. DO NOT EDIT. -->

# IAM 登录入口与后台登出体验

> 需求来源：[`auth-entry-and-signout.md`](../../../dev-docs/requirements/auth-entry-and-signout.md)
>
> 实施计划：[`auth-entry-and-signout.md`](../../../dev-docs/plans/auth-entry-and-signout.md)
> 本文由同目录 `cases.yml` 生成；修改用例后运行 `go run ./cmd/gen-test-case-docs`。

## 覆盖总览

| 用例 ID | 级别 | 需求 ID | 实现 |
| --- | --- | --- | --- |
| `AUTHUX-T-001` | unit | `AUTHUX-R-001`、`AUTHUX-R-002` | modules/casdoor/hook/portal_entry_test.go |
| `AUTHUX-T-002` | unit | `AUTHUX-R-001`、`AUTHUX-R-002`、`AUTHUX-R-003`、`AUTHUX-R-006`、`AUTHUX-R-007` | test-env/playwright/auth-entry-and-signout.test.mjs |
| `AUTHUX-T-003` | e2e | `AUTHUX-R-001`、`AUTHUX-R-002`、`AUTHUX-R-003`、`AUTHUX-R-006`、`AUTHUX-R-007` | test-env/playwright/auth-entry-native.mjs<br>test-env/playwright/portal-session-llng-native.mjs |
| `AUTHUX-T-004` | e2e | `AUTHUX-R-004` | modules/user_portal/portal/oidc_language_test.go<br>test-env/playwright/auth-language.test.mjs<br>test-env/playwright/auth-language-native.mjs |
| `AUTHUX-T-005` | unit | `AUTHUX-R-005` | test-env/scripts/casdoor-password-state-test.sh |
| `AUTHUX-T-006` | unit | `AUTHUX-R-005` | test-env/playwright/casdoor-password-state.test.mjs |
| `AUTHUX-T-007` | e2e | `AUTHUX-R-005` | test-env/playwright/casdoor-password-state-native.mjs |
| `AUTHUX-T-008` | unit | `AUTHUX-R-006` | modules/user_portal/portal/session_feedback_test.go |
| `AUTHUX-T-009` | unit | `AUTHUX-R-001`、`AUTHUX-R-002` | test-env/scripts/casdoor-portal-entry-test.sh<br>test-env/playwright/casdoor-native-navigation.test.mjs |
| `AUTHUX-T-010` | unit | `AUTHUX-R-003`、`AUTHUX-R-007` | modules/user_portal/hook/main_test.go<br>modules/llng/hook/authentication_test.go<br>test-env/scripts/llng-session-scope-test.sh |

## `AUTHUX-T-001` 默认目录、恢复组织与固定门户扩展

- 级别：`unit`
- 覆盖需求：`AUTHUX-R-001`、`AUTHUX-R-002`
- 需求复核摘要：`sha256:f40d1f93bff070407167e6bdcb11937f69d44f1e876c5f542a57968847e604bb`
- 实现复核摘要：`sha256:1bca485f98c18408dfc73a9071c712ee27161bdc3d40e7193091e7c40b2fa4f2`
- Fixture：固定Casdoor 3.143.0、专属假域Samba与候选门户；本地页面使用生产源和受控API
- 目标能力：`go`
- Oracle 来源：`return-value`
- 有效性证明：`counterexample`
- 有效性证据：源码页面或真实原生请求断言；去掉组织、路径、迟到检查或把后台进度重新显示时相应用例失败
- 超时：`2m`
- 敏感数据：不记录密码、Cookie、JWT或完整授权URL；私有输入仅在测试目录且结束即删除

前置条件：

- 安装锁定依赖；页面测试可用 PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH 指定Chrome

执行步骤：

- 先核对正常入口，再测试恢复、协议目标与退出失败边界；实际流程按脚本断言执行

可观察断言：

- 默认应用为目录应用，恢复入口明确独立，门户URL编码不能逃逸脚本

反例与故障路径：

- 错误组织、禁用/删除/需改密、协议路径和迟到会话响应
- 失败与超时不得伪报成功；保留重试与主页

清理：

- 关闭浏览器；原生测试按专属标签回收容器、引擎、假域和凭据；默认Docker只读比较

执行入口：

```bash
go test ./modules/casdoor/hook -run TestDirectoryDefaultKeepsAnExplicitRecoveryEntry
```

有效性验证入口：

```bash
go test ./modules/casdoor/hook -run TestDirectoryDefaultKeepsAnExplicitRecoveryEntry
```

## `AUTHUX-T-002` 原生页面扩展边界及后台退出反馈

- 级别：`unit`
- 覆盖需求：`AUTHUX-R-001`、`AUTHUX-R-002`、`AUTHUX-R-003`、`AUTHUX-R-006`、`AUTHUX-R-007`
- 需求复核摘要：`sha256:706486b2f0f53d52a39da984e688a20111aabe4aba5eb1b7ec280dd6ecc22af6`
- 实现复核摘要：`sha256:042cc030e9b013441fdea01c6240aa5cefaea46397d85f484a211ffbd645f604`
- Fixture：固定Casdoor 3.143.0、专属假域Samba与候选门户；本地页面使用生产源和受控API
- 目标能力：`node`、`playwright-chromium`
- Oracle 来源：`return-value`、`ui`、`api`
- 有效性证明：`counterexample`
- 有效性证据：去掉服务端入口过滤、退出抑制或迟到响应检查会破坏对应断言；故障返回不得报告成功。
- 超时：`2m`
- 敏感数据：不记录密码、Cookie、JWT或完整授权URL；私有输入仅在测试目录且结束即删除

前置条件：

- 安装锁定依赖；页面测试可用 PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH 指定Chrome

执行步骤：

- 先核对正常入口，再测试恢复、协议目标与退出失败边界；实际流程按脚本断言执行

可观察断言：

- 普通 auth 入口先完成门户 OIDC，无 Casdoor 管理首页绘制或第二轮静默检查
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
- 覆盖需求：`AUTHUX-R-001`、`AUTHUX-R-002`、`AUTHUX-R-003`、`AUTHUX-R-006`、`AUTHUX-R-007`
- 需求复核摘要：`sha256:706486b2f0f53d52a39da984e688a20111aabe4aba5eb1b7ec280dd6ecc22af6`
- 实现复核摘要：`sha256:2918325ee73000eed1be22137c4499b3f1b2745d4c1919c1ea24565665108b46`
- Fixture：固定 Casdoor 3.143.0 或 LLNG 2.23.4、专属假域 Samba 与候选门户；本地页面使用生产源和受控 API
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

- 普通 auth 入口先完成门户 OIDC，无 Casdoor 管理首页绘制或第二轮静默检查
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
node test-env/playwright/auth-entry-native.mjs
node test-env/playwright/portal-session-llng-native.mjs
```

有效性验证入口：

```bash
node test-env/playwright/auth-entry-native.mjs
```

## `AUTHUX-T-004` 门户语言、Casdoor原生回退与八语改密往返

- 级别：`e2e`
- 覆盖需求：`AUTHUX-R-004`
- 需求复核摘要：`sha256:6dc3e317e7a2aafe7729edac290337994a67311480f526745ae44abf27be38b4`
- 实现复核摘要：`sha256:09eb0bd9685502f85f250b1eab354153704ed174c6d0405ff385813d700f567d`
- Fixture：固定Casdoor 3.143.0、专属假域Samba与候选门户；本地页面使用生产源和受控API
- 目标能力：`go`、`node`、`playwright-chromium`、`ssh`、`isolated-docker`
- Oracle 来源：`return-value`、`ui`、`api`
- 有效性证明：`counterexample`
- 有效性证据：删除标准/原生语言传递、回退映射或固定链接语言，Go/页面与原生八语断言失败
- 超时：`8m`
- 敏感数据：不记录密码、Cookie、JWT或完整授权URL；私有输入仅在测试目录且结束即删除

前置条件：

- 安装锁定依赖；页面测试可用 PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH 指定Chrome
- 原生语言用例的 ANAS_AUTH_BROWSER_INPUT 只需 issuer/portal 两个公开假域URL，不需要或传输账号密码；ANAS_AUTH_BROWSER_REPORT 指向非Git报告

执行步骤：

- 先核对正常入口，再测试恢复、协议目标与退出失败边界；实际流程按脚本断言执行

可观察断言：

- 八种门户语言传到原生登录及改密往返，原生六语按确认方案回退
- 原生选择器变更更新单语提示与固定改密URL；OAuth/恢复目标和账号偏好优先级不变

反例与故障路径：

- 错误组织、禁用/删除/需改密、协议路径和迟到会话响应
- 失败与超时不得伪报成功；保留重试与主页

清理：

- 关闭浏览器；原生测试按专属标签回收容器、引擎、假域和凭据；默认Docker只读比较

执行入口：

```bash
go test ./modules/user_portal/portal -run "TestAuthorizationLanguage|TestLoginNormalizesLanguage"
node test-env/playwright/auth-language.test.mjs
node test-env/playwright/auth-language-native.mjs
```

有效性验证入口：

```bash
go test ./modules/user_portal/portal -run "TestAuthorizationLanguage|TestLoginNormalizesLanguage"
node test-env/playwright/auth-language.test.mjs
node test-env/playwright/auth-language-native.mjs
```

## `AUTHUX-T-005` AD 诊断分类与失败响应边界

- 级别：`unit`
- 覆盖需求：`AUTHUX-R-005`
- 需求复核摘要：`sha256:c0b185d3c622650c279d41405f8a200c531a258fe2caaf04a8575906f84a5ce9`
- 实现复核摘要：`sha256:11f0c17aeca558860626baa78fac8530f766414319aac15df0fbff81c7b6ddbd`
- Fixture：固定Casdoor 3.143.0、专属假域Samba与候选门户；本地页面使用生产源和受控API
- 目标能力：`go`
- Oracle 来源：`return-value`、`ui`、`api`
- 有效性证明：`counterexample`
- 有效性证据：删除诊断/组织/状态/固定目标校验，或绕过旧密码目录修改时，对应单元、页面与实际假域流程断言失败
- 超时：`3m`
- 敏感数据：不记录密码、Cookie、JWT或完整授权URL；私有输入仅在测试目录且结束即删除

前置条件：

- 固定上游源码先应用既有补丁及 0011；单元脚本使用 ANAS_CASDOOR_TEST_SOURCE 指向该目录

执行步骤：

- 先核对正常入口，再测试恢复、协议目标与退出失败边界；实际流程按脚本断言执行

可观察断言：

- 仅 ANAS AD 用户 Bind 的 532/773 返回受限失败，其他诊断、组织和连接类型不识别
- 控制器维持错误响应，不进入认证、MFA 或令牌交付

反例与故障路径：

- 错误组织、禁用/删除/需改密、协议路径和迟到会话响应
- 失败与超时不得伪报成功；保留重试与主页

清理：

- 关闭浏览器；原生测试按专属标签回收容器、引擎、假域和凭据；默认Docker只读比较

执行入口：

```bash
sh test-env/scripts/casdoor-password-state-test.sh
```

有效性验证入口：

```bash
sh test-env/scripts/casdoor-password-state-test.sh
```

## `AUTHUX-T-006` 固定恢复跳转及迟到/无关响应反例

- 级别：`unit`
- 覆盖需求：`AUTHUX-R-005`
- 需求复核摘要：`sha256:c0b185d3c622650c279d41405f8a200c531a258fe2caaf04a8575906f84a5ce9`
- 实现复核摘要：`sha256:a0f211d9ee6efa102ac845c3481f6e323dec1955d96d85b99dd6679e2b17f314`
- Fixture：固定Casdoor 3.143.0、专属假域Samba与候选门户；本地页面使用生产源和受控API
- 目标能力：`node`、`playwright-chromium`
- Oracle 来源：`return-value`、`ui`、`api`
- 有效性证明：`counterexample`
- 有效性证据：删除诊断/组织/状态/固定目标校验，或绕过旧密码目录修改时，对应单元、页面与实际假域流程断言失败
- 超时：`3m`
- 敏感数据：不记录密码、Cookie、JWT或完整授权URL；私有输入仅在测试目录且结束即删除

前置条件：

- 安装锁定 Node/Playwright 依赖；可指定本机 Chrome

执行步骤：

- 先核对正常入口，再测试恢复、协议目标与退出失败边界；实际流程按脚本断言执行

可观察断言：

- 普通、OAuth、SAML 登录失败只到固定门户并保留语言/原因，密码字段清空
- 恢复管理员、错误协议、普通失败、HTTP 失败、异常认证数据及迟到结果不跳转

反例与故障路径：

- 错误组织、禁用/删除/需改密、协议路径和迟到会话响应
- 失败与超时不得伪报成功；保留重试与主页

清理：

- 关闭浏览器；原生测试按专属标签回收容器、引擎、假域和凭据；默认Docker只读比较

执行入口：

```bash
node test-env/playwright/casdoor-password-state.test.mjs
```

有效性验证入口：

```bash
node test-env/playwright/casdoor-password-state.test.mjs
```

## `AUTHUX-T-007` 真实 Samba 强制改密、到期和重新登录

- 级别：`e2e`
- 覆盖需求：`AUTHUX-R-005`
- 需求复核摘要：`sha256:c0b185d3c622650c279d41405f8a200c531a258fe2caaf04a8575906f84a5ce9`
- 实现复核摘要：`sha256:c3c4432743d2a8075b1cb7b1146f12b68e92d4b8a4394029987c410e78e85689`
- Fixture：固定Casdoor 3.143.0、专属假域Samba与候选门户；本地页面使用生产源和受控API
- 目标能力：`node`、`playwright-chromium`、`ssh`、`isolated-docker`、`native-oidc`
- Oracle 来源：`return-value`、`ui`、`api`
- 有效性证明：`counterexample`
- 有效性证据：删除诊断/组织/状态/固定目标校验，或绕过旧密码目录修改时，对应单元、页面与实际假域流程断言失败
- 超时：`20m`
- 敏感数据：不记录密码、Cookie、JWT或完整授权URL；私有输入仅在测试目录且结束即删除

前置条件：

- 专属假域 Samba、Casdoor 和门户已启动；脚本只接受 *.mailschema.invalid
- ANAS_AUTH_BROWSER_INPUT/ANAS_AUTH_BROWSER_REPORT 为测试机私有输入/公开摘要路径；ANAS_PASSWORD_SCENARIO 选择控制器已准备的状态
- 浏览器和假域密码均留在 ln 专属引擎内，不跨主机导出

执行步骤：

- 先核对正常入口，再测试恢复、协议目标与退出失败边界；实际流程按脚本断言执行

可观察断言：

- 实际 Samba 状态触发受限失败并引导，IAM/门户保持匿名，URL 无秘密或令牌
- 错误旧密码与伪造 reason 不可改密，正确旧密码完成目录改密后可重新正常登录
- 错误密码、禁用、锁定和不存在不误跳；原生恢复、正常 OAuth 和后台退出回归

反例与故障路径：

- 错误组织、禁用/删除/需改密、协议路径和迟到会话响应
- 失败与超时不得伪报成功；保留重试与主页

清理：

- 关闭浏览器；原生测试按专属标签回收容器、引擎、假域和凭据；默认Docker只读比较

执行入口：

```bash
node test-env/playwright/casdoor-password-state-native.mjs
```

有效性验证入口：

```bash
node test-env/playwright/casdoor-password-state-native.mjs
```

## `AUTHUX-T-008` 退出抑制及回调并发撤销

- 级别：`unit`
- 覆盖需求：`AUTHUX-R-006`
- 需求复核摘要：`sha256:f559a7ffdde2e98821a1002f1c87ae5cdef8c274f9bd6bc88b1c7ca5f607943f`
- 实现复核摘要：`sha256:1faf3135d51f7b073668a7a9b0a0c07fdab9a644700ed22cd5982f0e2c49bad9`
- Fixture：固定Casdoor 3.143.0、专属假域Samba与候选门户；本地页面使用生产源和受控API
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

## `AUTHUX-T-009` Casdoor 服务端入口、内部导航和内部客户端卡片过滤

- 级别：`unit`
- 覆盖需求：`AUTHUX-R-001`、`AUTHUX-R-002`
- 需求复核摘要：`sha256:f40d1f93bff070407167e6bdcb11937f69d44f1e876c5f542a57968847e604bb`
- 实现复核摘要：`sha256:fcdaca75b074017b733119ec299e89e79f6493a1509fef7f956c222f32aa5984`
- Fixture：固定Casdoor 3.143.0、专属假域Samba与候选门户；本地页面使用生产源和受控API
- 目标能力：`go`、`node`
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

- Casdoor HTML 前的固定入口过滤及恢复/协议/任意跳转反例
- 内部首页链接及 history 导航交给同源入口规则，恢复/协议/其他页面保持原流程；原生卡片不显示受管 reauth 客户端，认证登记仍存在

反例与故障路径：

- 错误组织、禁用/删除/需改密、协议路径和迟到会话响应
- 失败与超时不得伪报成功；保留重试与主页

清理：

- 关闭浏览器；原生测试按专属标签回收容器、引擎、假域和凭据；默认Docker只读比较

执行入口：

```bash
sh test-env/scripts/casdoor-portal-entry-test.sh
node test-env/playwright/casdoor-native-navigation.test.mjs
```

有效性验证入口：

```bash
sh test-env/scripts/casdoor-portal-entry-test.sh
```

## `AUTHUX-T-010` LLNG 当前会话退出与目录安全撤销分离

- 级别：`unit`
- 覆盖需求：`AUTHUX-R-003`、`AUTHUX-R-007`
- 需求复核摘要：`sha256:bafcec330b09ed8bc01821cde027b18914fbf17d84df440efdfe8c16779d6768`
- 实现复核摘要：`sha256:cb249418dbcf7b9ad63a0cf7ad4d1884db05c6ee812c552ed40e8c5cb231a062`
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

- LLNG 普通退出携带 sid，Casdoor 注册保持原兼容行为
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
