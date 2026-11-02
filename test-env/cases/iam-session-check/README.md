<!-- Generated from cases.yml by cmd/gen-test-case-docs. DO NOT EDIT. -->

# 门户 IAM 隐藏检查与无刷新回退

> 需求来源：[`iam-session-check.md`](../../../modules/user_portal/dev-docs/requirements/iam-session-check.md)
>
> 实施计划：[`iam-session-check.md`](../../../modules/user_portal/dev-docs/plans/archived/iam-session-check.md)
> 本文由同目录 `cases.yml` 生成；修改用例后运行 `go run ./cmd/gen-test-case-docs`。

## 覆盖总览

| 用例 ID | 级别 | 需求 ID | 实现 |
| --- | --- | --- | --- |
| `PORTALSSO-T-001` | unit | `PORTALSSO-R-001`、`PORTALSSO-R-002`、`PORTALSSO-R-003`、`PORTALSSO-R-004`、`PORTALSSO-R-005`、`PORTALSSO-R-006` | modules/user_portal/portal/iam_session_check_test.go<br>modules/user_portal/portal/iam_check_test.go |
| `PORTALSSO-T-002` | unit | `PORTALSSO-R-001`、`PORTALSSO-R-002`、`PORTALSSO-R-003`、`PORTALSSO-R-004`、`PORTALSSO-R-006` | test-env/playwright/portal-iam-session-check.test.mjs |
| `PORTALSSO-T-003` | e2e | `PORTALSSO-R-001`、`PORTALSSO-R-002`、`PORTALSSO-R-003`、`PORTALSSO-R-004`、`PORTALSSO-R-006` | test-env/playwright/portal-iam-native.mjs |

## `PORTALSSO-T-001` OIDC 与隐藏结果的一次性会话确认

- 级别：`unit`
- 覆盖需求：`PORTALSSO-R-001`、`PORTALSSO-R-002`、`PORTALSSO-R-003`、`PORTALSSO-R-004`、`PORTALSSO-R-005`、`PORTALSSO-R-006`
- 需求复核摘要：`sha256:4a22bc025d966b1578c78bb53a7a55ffe8c7a63f74a3939eb81e5eac151ad78b`
- 实现复核摘要：`sha256:3bff82fc2d51234563f606cb1caab6ed370d916a6c192d25d3a36f4f05311293`
- Fixture：本地 HTTPS IAM、内存目录与临时审计目录
- 目标能力：`go`
- Oracle 来源：`return-value`、`api`
- 有效性证明：`counterexample`
- 有效性证据：移除 state/浏览器绑定、父窗口校验或将 iframe 改为整页导航时，对应拒绝或主文档请求数断言失败
- 超时：`2m`
- 敏感数据：不输出 Cookie、认证码、令牌或临时密码；原始日志留在测试私有目录

前置条件：

- 安装锁定依赖；Chromium 可由 PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH 指定

执行步骤：

- 执行对应测试并观察返回值、会话及页面导航；先运行反例再核对成功分支

可观察断言：

- 原生授权包含 prompt=none、nonce、PKCE/S256
- 错误与重放不建立会话，iframe 不直接写登录 Cookie
- 原匿名会话和 CSRF 确认只消费一次且旋转会话，auth_time 不提升
- 业务页禁止嵌入，只有结果文档允许同源父页

反例与故障路径：

- 错浏览器 Cookie、错 state、重复错误参数、混合 code/error
- CSRF、未知 nonce、过期、退出及手动登录后的迟到结果

清理：

- 关闭临时浏览器与测试监听；原生测试由专属夹具回收自建容器、引擎、假域数据和凭据，不修改主 Docker

执行入口：

```bash
go test ./modules/user_portal/portal -run TestIAM
```

有效性验证入口：

```bash
go test ./modules/user_portal/portal -run TestIAM
```

## `PORTALSSO-T-002` 主文档不刷新、消息绑定与取消回退

- 级别：`unit`
- 覆盖需求：`PORTALSSO-R-001`、`PORTALSSO-R-002`、`PORTALSSO-R-003`、`PORTALSSO-R-004`、`PORTALSSO-R-006`
- 需求复核摘要：`sha256:07e35700e7faffeb4801ad6054d953d288a1cf1cb50d0401708d8eeeab4c70b5`
- 实现复核摘要：`sha256:e977604ca78f9e5cd0e2d9432be3a55f6c18bafcff4c2003d1cd5aafcb32e93a`
- Fixture：Chrome 加载生产静态资源、拦截接口与原生脚本结果消息
- 目标能力：`node`、`playwright-chromium`
- Oracle 来源：`return-value`、`api`、`ui`
- 有效性证明：`counterexample`
- 有效性证据：移除 state/浏览器绑定、父窗口校验或将 iframe 改为整页导航时，对应拒绝或主文档请求数断言失败
- 超时：`2m`
- 敏感数据：不输出 Cookie、认证码、令牌或临时密码；原始日志留在测试私有目录

前置条件：

- 安装锁定依赖；Chromium 可由 PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH 指定

执行步骤：

- 执行对应测试并观察返回值、会话及页面导航；先运行反例再核对成功分支

可观察断言：

- 普通进入只检查一次且主文档始终保留
- 已授权结果经确认后在原文档恢复目标路由
- 退出、恢复和已有门户会话不检查
- 错误、超时、浏览器阻止或会话 Cookie 无效时提供重试
- 离开页面、恢复页和手动登录取消旧检查
- 身份切换清除旧应用、弹窗及迟到偏好响应，不泄露前一用户界面

反例与故障路径：

- 伪造 origin、窗口、nonce、协议和状态
- 20 秒超时、CSP 拒绝、确认失败、Cookie 无效和迟到消息

清理：

- 关闭临时浏览器与测试监听；原生测试由专属夹具回收自建容器、引擎、假域数据和凭据，不修改主 Docker

执行入口：

```bash
node test-env/playwright/portal-iam-session-check.test.mjs
```

有效性验证入口：

```bash
node test-env/playwright/portal-iam-session-check.test.mjs
```

## `PORTALSSO-T-003` Casdoor 与 LLNG 原生 iframe 授权

- 级别：`e2e`
- 覆盖需求：`PORTALSSO-R-001`、`PORTALSSO-R-002`、`PORTALSSO-R-003`、`PORTALSSO-R-004`、`PORTALSSO-R-006`
- 需求复核摘要：`sha256:07e35700e7faffeb4801ad6054d953d288a1cf1cb50d0401708d8eeeab4c70b5`
- 实现复核摘要：`sha256:cc0a97a2e38d3bfb267d8459a38809c1106cae43bed876d9b5ddd538ea53141a`
- Fixture：ln 的专属 Docker socket/root/netns、全新 mailschema.invalid AD、固定 Casdoor 与 LLNG 2.23.4
- 目标能力：`node`、`playwright-chromium`、`ssh`、`isolated-docker`、`native-oidc`、`samba`
- Oracle 来源：`return-value`、`api`、`ui`
- 有效性证明：`counterexample`
- 有效性证据：移除 state/浏览器绑定、父窗口校验或将 iframe 改为整页导航时，对应拒绝或主文档请求数断言失败
- 超时：`10m`
- 敏感数据：不输出 Cookie、认证码、令牌或临时密码；原始日志留在测试私有目录

前置条件：

- 仅使用专属测试栈；原生测试的 ANAS_TEST_BROWSER_INPUT 为 0600 临时假域凭据，ANAS_TEST_BROWSER_REPORT 指向非 Git 报告位置

执行步骤：

- 执行对应测试并观察返回值、会话及页面导航；先运行反例再核对成功分支

可观察断言：

- 原生匿名检查在同一主文档回退且无门户认证
- 正常密码登录保持准入，已有真实 IAM Cookie 在 iframe 恢复原目标页
- 页面内 401 刷新匿名绑定后原地恢复
- state 重放、无暂存结果及 CSRF 反例拒绝
- 退出结果与恢复页不触发检查，网络阻止后可原地重试

反例与故障路径：

- 只清除门户 Cookie 保留 IAM Cookie，检查整页导航请求数
- 浏览器阻止隐藏检查请求、重复 callback 和伪造确认

清理：

- 关闭临时浏览器与测试监听；原生测试由专属夹具回收自建容器、引擎、假域数据和凭据，不修改主 Docker

执行入口：

```bash
node test-env/playwright/portal-iam-native.mjs
```

有效性验证入口：

```bash
node test-env/playwright/portal-iam-native.mjs
```
