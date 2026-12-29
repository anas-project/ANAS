<!-- Generated from cases.yml by cmd/gen-test-case-docs. DO NOT EDIT. -->

# LLNG 上线验收

> 需求来源：[`llng-production-readiness.md`](../../../modules/llng/dev-docs/requirements/llng-production-readiness.md)
>
> 实施计划：[`llng-production-readiness.md`](../../../modules/llng/dev-docs/plans/llng-production-readiness.md)
> 本文由同目录 `cases.yml` 生成；修改用例后运行 `go run ./cmd/gen-test-case-docs`。

## 覆盖总览

| 用例 ID | 级别 | 需求 ID | 实现 |
| --- | --- | --- | --- |
| `LLNG-READY-T-001` | e2e | `LLNG-READY-R-002`、`LLNG-READY-R-003`、`LLNG-READY-R-005` | test-env/playwright/llng-portal.spec.mjs<br>test-env/playwright/llng-portal.config.mjs<br>test-env/scripts/llng-directory-fixture.py<br>test-env/scripts/llng-event-fixture.py<br>test-env/scripts/llng-event-status.py<br>modules/user_portal/portal/llng_logout_test.go<br>test-env/playwright/llng-logout-ui.test.mjs |
| `LLNG-READY-T-002` | e2e | `LLNG-READY-R-004`、`LLNG-READY-R-005` | test-env/playwright/llng-passkey.spec.mjs<br>test-env/playwright/llng-passkey.config.mjs<br>test-env/playwright/llng-portal-passkey.spec.mjs<br>test-env/playwright/llng-portal-passkey.config.mjs<br>test-env/scripts/llng-passkey-fixture.py<br>test-env/scripts/llng-directory-fixture.py<br>modules/user_portal/portal/llng_passkey_test.go<br>test-env/playwright/llng-passkey-lifecycle.spec.mjs<br>test-env/playwright/llng-passkey-lifecycle.config.mjs |
| `LLNG-READY-T-003` | e2e | `LLNG-READY-R-005` | test-env/playwright/llng-public-oidc.spec.mjs<br>test-env/playwright/llng-public-oidc.config.mjs |
| `LLNG-READY-T-004` | e2e | `LLNG-READY-R-007` | test-env/playwright/llng-theme.spec.mjs<br>test-env/playwright/llng-theme.config.mjs |
| `LLNG-READY-T-005` | e2e | `LLNG-READY-R-008` | test-env/scripts/llng-recovery-fixture.py<br>test-env/playwright/llng-recovery.spec.mjs<br>test-env/playwright/llng-recovery.config.mjs<br>test-env/scripts/llng-rotation-fixture.py<br>test-env/playwright/llng-key-rotation.spec.mjs<br>test-env/playwright/llng-key-rotation.config.mjs<br>test-env/scripts/llng-client-rotation-fixture.py<br>test-env/playwright/llng-client-rotation.spec.mjs<br>test-env/playwright/llng-client-rotation.config.mjs<br>test-env/scripts/llng-service-rotation-fixture.py<br>test-env/playwright/llng-service-rotation.spec.mjs<br>test-env/playwright/llng-service-rotation.config.mjs<br>test-env/playwright/llng-recovery-failure.spec.mjs<br>test-env/playwright/llng-recovery-failure.config.mjs<br>test-env/playwright/fixture-control.mjs |
| `LLNG-READY-T-006` | e2e | `LLNG-READY-R-003`、`LLNG-READY-R-010` | test-env/playwright/llng-nextcloud.spec.mjs<br>test-env/playwright/llng-nextcloud.config.mjs<br>test-env/scripts/llng-directory-fixture.py<br>test-env/scripts/llng-event-status.py |
| `LLNG-READY-T-007` | e2e | `LLNG-READY-R-009` | test-env/scripts/llng-resource-benchmark.py |
| `LLNG-READY-T-008` | e2e | `LLNG-READY-R-001` | test-env/scripts/llng-upgrade-fixture.py<br>test-env/playwright/llng-upgrade.spec.mjs<br>test-env/playwright/llng-upgrade.config.mjs<br>test-env/playwright/fixture-control.mjs |
| `LLNG-READY-T-009` | unit | `LLNG-READY-R-001`、`LLNG-READY-R-002`、`LLNG-READY-R-003`、`LLNG-READY-R-010` | modules/llng/llng/tests/native-perl-e2e.sh<br>modules/llng/llng/tests/policy.t<br>modules/llng/llng/tests/watch.t<br>modules/llng/llng/tests/health.t<br>modules/llng/llng/tests/sid.t |
| `LLNG-READY-T-010` | e2e | `LLNG-READY-R-006` | test-env/playwright/llng-saml-native.mjs<br>test-env/fixtures/saml-consumer/main.go<br>test-env/fixtures/saml-consumer/main_test.go<br>test-env/scripts/saml-consumer-unit.sh<br>test-env/scripts/llng-saml-fixture.py<br>test-env/playwright/fixture-control.mjs |
| `LLNG-READY-T-011` | unit | `LLNG-READY-R-003`、`LLNG-READY-R-010` | modules/oauth2_proxy/hook/main_test.go<br>modules/oauth2_proxy/oauth2_proxy/logout_test.go<br>modules/oauth2_proxy/oauth2_proxy/revocations_test.go<br>test-env/scripts/oauth2-proxy-revocation-unit.sh |
| `LLNG-READY-T-012` | unit | `LLNG-READY-R-003`、`LLNG-READY-R-010` | modules/meshcentral/meshcentral/protect-oidc-logout.test.js |
| `LLNG-READY-T-013` | unit | `LLNG-READY-R-003`、`LLNG-READY-R-010` | modules/meshcentral/meshcentral/oidc-state.test.js |
| `LLNG-READY-T-014` | unit | `LLNG-READY-R-003`、`LLNG-READY-R-010` | test-env/scripts/meshcentral-oidc-revocation-unit.sh<br>modules/meshcentral/meshcentral/oidc-verifier.test.js<br>modules/meshcentral/meshcentral/oidc-session.test.js<br>modules/meshcentral/hook/main_test.go |
| `LLNG-READY-T-015` | unit | `LLNG-READY-R-006` | modules/llng/hook/iam_test.go |
| `LLNG-READY-T-016` | e2e | `LLNG-READY-R-003`、`LLNG-READY-R-010` | test-env/scripts/llng-meshcentral-native.py<br>test-env/scripts/llng-meshcentral-native-ws.js<br>test-env/scripts/llng-meshcentral-native-fixture.py |

## `LLNG-READY-T-001` 目录事件与实际门户会话

- 级别：`e2e`
- 覆盖需求：`LLNG-READY-R-002`、`LLNG-READY-R-003`、`LLNG-READY-R-005`
- 需求复核摘要：`sha256:260280b30597eb0bfe09c4de8bf328439c51cd293ce6d6a86474882904acad0f`
- 实现复核摘要：`sha256:eb4809fac857c590573eab084a74600f0059820a3f9a6d6253743c0402bd9dd8`
- Fixture：finance 独立 Docker、独立 LLNGTEST.INVALID Samba 域、实际 LLNG 2.23.4 与 user_portal/Vikunja，Chromium 虚拟认证器
- 目标能力：`docker`、`ssh`、`browser`、`samba`、`llng`
- Oracle 来源：`api`、`ui`、`filesystem`、`return-value`
- 有效性证明：`counterexample`
- 有效性证据：在同一事务执行拒绝反例和实际会话正例，不以登录页面跳转代替应用用户 API
- 超时：`20m`
- 敏感数据：不得记录密码、token、Cookie、授权码或 Passkey 私钥；禁用 trace/视频，截图只允许匿名主题页面

前置条件：

- 明确指定隔离 socket 与 finance 测试主机
- 测试凭据只在私有 0600 文件中
- 实际服务已完成配置且事件消费者健康

执行步骤：

- 从实际门户建立会话并保存旧 Cookie
- 通过 LDAPS 改变隔离账户和直接/嵌套组
- 阻断回调，重新启用目录账户并重启消费者，再恢复回调
- 保留真实审计记录，依次制造未完整尾行、重复轮转、保留缺口及游标损坏，再恢复事件流
- 执行本人资料、改密及委派写操作
- 执行门户标准 OIDC 双向退出及 IAM 不可用时的本地退出
- 启用已确认 Vikunja 例外后禁用实际账户，重启消费者并验证应用旧会话的实际差异
- 通过真实 LDAPS 锁定和撤销 Admins 成员，事件确认后恢复权限，再重放受影响与另一用户的旧 Cookie

可观察断言：

- 受影响旧 Cookie 在 AD 恢复后仍失效
- 未受影响用户和同用户无关应用保持认证
- 失败回调期间游标保持，重启后继续重试
- 本人和委派写操作保持 CSRF、范围、版本及近期认证边界
- 未完整记录不提交游标，轮转/缺口/游标损坏恢复后真实旧 Cookie 被精确撤销
- 退出回调校验一次性 state 与浏览器绑定；原门户和 IAM Cookie 不再认证，其他用户保持会话
- Vikunja 显式例外持久记录且不阻塞游标；其旧应用会话仍有效，LLNG 与门户旧会话失效
- 锁定及管理员角色撤销清除受影响旧会话，恢复权限不会复活旧 Cookie，另一用户保持登录

反例与故障路径：

- 回调不可达
- 过期成员关系
- 越权目标
- 错误旧密码
- 缺失 CSRF
- 无换行尾记录
- 重复序号
- 日志保留缺口
- 损坏游标
- 退出回调重放/错浏览器/过期
- IAM 不可达时本地退出

清理：

- 恢复临时账户密码策略与组关系
- 关闭浏览器上下文，私钥保留在私有恢复验收文件
- 全部验收后清理独立测试环境

执行入口：

```bash
npm run e2e:llng-portal
go test ./modules/user_portal/portal ./modules/user_portal/hook
node test-env/playwright/llng-logout-ui.test.mjs
```

有效性验证入口：

```bash
npm run e2e:llng-portal
```

## `LLNG-READY-T-002` 原生与实际门户 Passkey

- 级别：`e2e`
- 覆盖需求：`LLNG-READY-R-004`、`LLNG-READY-R-005`
- 需求复核摘要：`sha256:5ba1a1538fd71d31e01ad4dbcd895412d4c27e5cf0fa919440d30358c78ff9d4`
- 实现复核摘要：`sha256:cb7030951d477ce43095b4d6eccad6a8629f76a0e0d6a040e3167a59d186f014`
- Fixture：finance 独立 Docker、独立 LLNGTEST.INVALID Samba 域、实际 LLNG 2.23.4 与 user_portal/Vikunja，Chromium 虚拟认证器
- 目标能力：`docker`、`ssh`、`browser`、`samba`、`llng`
- Oracle 来源：`api`、`ui`、`filesystem`、`return-value`
- 有效性证明：`counterexample`
- 有效性证据：在同一事务执行拒绝反例和实际会话正例，不以登录页面跳转代替应用用户 API
- 超时：`5m`
- 敏感数据：不得记录密码、token、Cookie、授权码或 Passkey 私钥；禁用 trace/视频，截图只允许匿名主题页面

前置条件：

- 明确指定隔离 socket 与 finance 测试主机
- 测试凭据只在私有 0600 文件中
- 实际服务已完成配置且事件消费者健康

执行步骤：

- 登记两台认证器并使用原生 Passkey 登录实际应用
- 设置强制改密和真正自然到期，核对门户签名登录方式与稳定身份
- 再次使用 Passkey 完成近期认证并验证本人资料写入
- 禁用、锁定、账户到期和设备撤销后再尝试登录
- 删除临时目录账号，复用用户名并重新登记；在恢复基线验收后执行

可观察断言：

- 强制改密和自然到期仍可使用有效 Passkey
- 禁用、锁定、账户到期和已撤销设备拒绝
- 改名保持真实应用用户 ID
- 门户只接受已验证 LLNG ID Token 中的明确 Passkey 声明
- 备用认证器与密码仍可用
- 真实 LDAPS 删除旧身份后旧 SSO 和 Passkey 拒绝；复用用户名不能继承旧凭据，新登记产生不同应用身份

反例与故障路径：

- 错误 nonce
- 非 LLNG 声明
- 缺失/冲突 AMR
- 目录状态未知
- 已删除设备

清理：

- 恢复临时账户密码策略与组关系
- 关闭浏览器上下文，私钥保留在私有恢复验收文件
- 全部验收后清理独立测试环境

执行入口：

```bash
npm run e2e:llng-portal-passkey
npm run e2e:llng-passkey
go test ./modules/user_portal/portal ./modules/llng/hook
npm run e2e:llng-passkey-lifecycle
```

有效性验证入口：

```bash
npm run e2e:llng-portal-passkey
npm run e2e:llng-passkey
go test ./modules/user_portal/portal ./modules/llng/hook
```

## `LLNG-READY-T-003` 公共 OIDC 协议与近期认证

- 级别：`e2e`
- 覆盖需求：`LLNG-READY-R-005`
- 需求复核摘要：`sha256:b6703e69a7e1e0f4d6cbacc7d3f4dcd491fc9f87e245b5693411f24ba6bce4ac`
- 实现复核摘要：`sha256:fe894a31d2088d47388dce2ccca498734694aaf3393566a650bb46afe253c177`
- Fixture：finance 独立 Docker、独立 LLNGTEST.INVALID Samba 域、实际 LLNG 2.23.4 与 user_portal/Vikunja，Chromium 虚拟认证器
- 目标能力：`docker`、`ssh`、`browser`、`samba`、`llng`
- Oracle 来源：`api`、`ui`、`filesystem`、`return-value`
- 有效性证明：`counterexample`
- 有效性证据：在同一事务执行拒绝反例和实际会话正例，不以登录页面跳转代替应用用户 API
- 超时：`5m`
- 敏感数据：不得记录密码、token、Cookie、授权码或 Passkey 私钥；禁用 trace/视频，截图只允许匿名主题页面

前置条件：

- 明确指定隔离 socket 与 finance 测试主机
- 测试凭据只在私有 0600 文件中
- 实际服务已完成配置且事件消费者健康

执行步骤：

- 执行授权码与 S256 PKCE 交换
- 验证签名 issuer、audience、nonce 和 auth_time
- 保留 SSO 再发起近期认证并完成真实交互
- 禁用目录账户后尝试旧 token 和新授权

可观察断言：

- 公开客户端正确回跳
- 再次认证产生真实近期 auth_time
- 本人 API 绑定原主体及当前目录状态
- PKCE 降级、错误 verifier 和匿名 API 拒绝

反例与故障路径：

- plain PKCE
- 缺失 challenge
- 错误 verifier
- 禁用后的旧 token

清理：

- 恢复临时账户密码策略与组关系
- 关闭浏览器上下文，私钥保留在私有恢复验收文件
- 全部验收后清理独立测试环境

执行入口：

```bash
npm run e2e:llng-public-oidc
```

有效性验证入口：

```bash
npm run e2e:llng-public-oidc
```

## `LLNG-READY-T-004` 原生主题与语言

- 级别：`e2e`
- 覆盖需求：`LLNG-READY-R-007`
- 需求复核摘要：`sha256:fca6382b3d9d928b34fcbde0ec7c902ef67294e107c37b9e502251c1ecd62dc6`
- 实现复核摘要：`sha256:0810ee640f4a45ced5cdb3fac2d06e99ccb887c1b5a3a7ef9b56edd8fa46d967`
- Fixture：finance 独立 Docker、独立 LLNGTEST.INVALID Samba 域、实际 LLNG 2.23.4 与 user_portal/Vikunja，Chromium 虚拟认证器
- 目标能力：`docker`、`ssh`、`browser`、`samba`、`llng`
- Oracle 来源：`api`、`ui`、`filesystem`、`return-value`
- 有效性证明：`counterexample`
- 有效性证据：在同一事务执行拒绝反例和实际会话正例，不以登录页面跳转代替应用用户 API
- 超时：`5m`
- 敏感数据：不得记录密码、token、Cookie、授权码或 Passkey 私钥；禁用 trace/视频，截图只允许匿名主题页面

前置条件：

- 明确指定隔离 socket 与 finance 测试主机
- 测试凭据只在私有 0600 文件中
- 实际服务已完成配置且事件消费者健康

执行步骤：

- 分别以中英文桌面和 390px 视口打开原生登录页
- 切换固定明暗与系统主题
- 检查密码和 Passkey 原生控件及匿名截图

可观察断言：

- 主题持久化并跟随系统变化
- 本地品牌图标加载
- 窄屏无横向溢出
- 中英文文案和原生认证控件可见
- 无浏览器脚本错误

反例与故障路径：

- 深色模式
- 窄屏
- 异步原生语言载入

清理：

- 恢复临时账户密码策略与组关系
- 关闭浏览器上下文，私钥保留在私有恢复验收文件
- 全部验收后清理独立测试环境

执行入口：

```bash
npm run e2e:llng-theme
```

有效性验证入口：

```bash
npm run e2e:llng-theme
```

## `LLNG-READY-T-005` 空库恢复既有 Passkey、签名密钥与服务凭据轮换

- 级别：`e2e`
- 覆盖需求：`LLNG-READY-R-008`
- 需求复核摘要：`sha256:95e448a52c61edad49771cd6230d151bd012f18ed4a4ccbf49736b26808d3016`
- 实现复核摘要：`sha256:a1c3fa3ce49836b6c1315f2f20274141c0f7f4412babfa794ea954f8e0cb1f0c`
- Fixture：finance 独立 Docker、独立 LLNGTEST.INVALID Samba 域、实际 LLNG 2.23.4 与 user_portal/Vikunja，Chromium 虚拟认证器
- 目标能力：`docker`、`ssh`、`browser`、`samba`、`llng`
- Oracle 来源：`api`、`ui`、`filesystem`、`return-value`
- 有效性证明：`counterexample`
- 有效性证据：空目标和备份完整性前置检查；恢复后用原有认证器和实际应用验证，不用新登记代替恢复
- 超时：`20m`
- 敏感数据：不得记录密码、token、Cookie、授权码或 Passkey 私钥；禁用 trace/视频，截图只允许匿名主题页面

前置条件：

- 明确指定隔离 socket 与 finance 测试主机
- 测试凭据只在私有 0600 文件中
- 实际服务已完成配置且事件消费者健康

执行步骤：

- 用既有门户及备用 Passkey 登录，记录稳定应用身份和公开签名密钥摘要
- 停止写入后备份配置、会话数据库、签名密钥及消费者状态
- 恢复至新空数据库与新配置目录，核对表内容摘要
- 再次使用原有凭据登录并核对应用身份和签名公钥
- 在隔离环境演练原生 OIDC 密钥过渡、提前撤旧反例与回滚
- 通过原生接口分两端轮换 Nextcloud OIDC 客户端凭据，验证不一致失败、恢复与回滚
- 使用专用 LDAP 绑定账户、克隆数据库与强制 SCRAM 的专用角色，分别轮换目录/数据库和 LLNG 配置
- 截断私有备份，分别验证恢复校验和守卫与空库原生导入失败，然后用既有门户 Passkey 重新登录
- 只在隔离域将旧密码宽限窗口缩短到 1 分钟，验证窗口内旧/新密码均可用，到期后仅新密码可用，最后恢复原策略

可观察断言：

- 恢复前后数据库表内容一致
- 两名用户既有 Passkey 仍有效
- 真实应用内部用户 ID 与目录 anchor 保持
- 原签名公钥保持
- 原数据库与配置保留供回退
- 原生预发布/提升签名密钥期间旧令牌继续可验，实际门户和 Nextcloud 接受新签名；提前撤旧会破坏旧令牌，回滚恢复原签名
- 签名切换前预发布公钥并确认 Nextcloud 缓存已更新；客户端旧秘密失效、两端不一致拒绝登录，更新与回滚后身份不变
- 新建 LDAPS/SCRAM 连接拒绝旧凭据、接受新凭据；实际应用新登录保持身份并写入新库，回滚原配置后可用
- 损坏备份与部分导入失败不改变原库/原配置；原签名公钥、真实门户身份和已登记 Passkey 仍可用
- Samba 旧密码宽限按实测期限退役，不把改密成功误判为立即撤销；原域策略在 finally 恢复

反例与故障路径：

- 恢复目标数据库已经存在时拒绝
- 备份摘要不符时拒绝
- 未完成通知必须原样保留，不能作为备份清理项
- 退役目录/数据库密码被拒绝；不得以 trust 认证或既有连接证明轮换成功
- 备份校验和不符、原生归档导入失败

清理：

- 恢复临时账户密码策略与组关系
- 关闭浏览器上下文，私钥保留在私有恢复验收文件
- 全部验收后清理独立测试环境
- 恢复 LLNG 原共享服务配置；专用账户、库和 SCRAM 规则仅保留于隔离环境供复核

执行入口：

```bash
npm run e2e:llng-recovery
npm run e2e:llng-key-rotation
npm run e2e:llng-client-rotation
npm run e2e:llng-service-rotation
npm run e2e:llng-recovery-failure
```

有效性验证入口：

```bash
npm run e2e:llng-recovery
```

## `LLNG-READY-T-006` 实际 Nextcloud OIDC 双向退出与目录通知

- 级别：`e2e`
- 覆盖需求：`LLNG-READY-R-003`、`LLNG-READY-R-010`
- 需求复核摘要：`sha256:256a75726d3037a83980aa24be0413bee17e6ae5f6bcfda30b094a4da7856838`
- 实现复核摘要：`sha256:16a77fa60de27e8cb912d583e8e966ac0ffb6f71398771628fd7fb52b9d3a64e`
- Fixture：finance 独立 Docker 与 Samba 域；LLNG 2.23.4；实际 Nextcloud 34.0.2-r13 / user_oidc 8.11.0 / user_ldap
- 目标能力：`docker`、`ssh`、`browser`、`samba`、`llng`
- Oracle 来源：`api`、`ui`、`filesystem`、`return-value`
- 有效性证明：`counterexample`
- 有效性证据：真实旧 Cookie API 拒绝与同用户另一 session/另一用户成功对照；停用期间不向受影响应用发送请求
- 超时：`15m`
- 敏感数据：不得记录密码、token、Cookie、授权码或 Passkey 私钥；禁用 trace/视频，截图只允许匿名主题页面

前置条件：

- 明确指定隔离 socket 与 finance 测试主机
- 测试凭据只在私有 0600 文件中
- 实际服务已完成配置且事件消费者健康

执行步骤：

- 建立同用户两个独立会话及另一用户会话
- 分别从应用和 LLNG 发起 OIDC 退出
- 经 LDAPS 停用用户，等待原生授权撤销及 Nextcloud 回调确认，再启用 AD
- 使用实际旧 Cookie 调用 Nextcloud OCS 用户 API
- 在本任务隔离环境暂停 IAM 并清理 discovery 缓存，验证本地退出、恢复后的限时重试
- 验证浏览器 cookie 属性、错误 state、跨浏览器、HMAC 篡改、重放以及新登录后旧回调拒绝

可观察断言：

- 稳定目录 anchor 成为实际应用 UID
- 用户退出只撤销对应 session，其他 session/用户保留
- 停用事件撤销该用户旧应用会话，重新启用 AD 后旧 Cookie 仍拒绝
- 其他应用不支持通知时，Nextcloud 的通知仍执行且未删除原失败队列
- 受管 Nextcloud RP 退出携带非空 state，回跳由 5 分钟有效的 Secure/HttpOnly/SameSite=Lax 签名 Cookie 绑定，成功后清除 Cookie
- IAM 不可达时先撤销本地旧会话，其他用户保持；IAM 恢复后可限时重试
- 错误 state、无签名 Cookie、篡改和新登录后的旧回调均拒绝；有效期内复制完整签名 Cookie 可跨浏览器重放回跳，但不能恢复登录或撤销新会话

反例与故障路径：

- 已退出旧 Cookie 重用
- 账号重新启用后旧 Cookie 重用
- 其他客户端无后台接收端
- IAM 故障后的旧 cookie
- 错误 state/跨浏览器/HMAC 篡改/重放
- 新登录后旧退出回调

清理：

- 恢复临时账户密码策略与组关系
- 关闭浏览器上下文，私钥保留在私有恢复验收文件
- 全部验收后清理独立测试环境

执行入口：

```bash
npm run e2e:llng-nextcloud
```

有效性验证入口：

```bash
npm run e2e:llng-nextcloud
```

## `LLNG-READY-T-007` LLNG 自身资源与登录耗时测量

- 级别：`e2e`
- 覆盖需求：`LLNG-READY-R-009`
- 需求复核摘要：`sha256:610555504fb1e4ed5935ce594790a44b98bc2925283d7f7b2e27cd3d67bca16c`
- 实现复核摘要：`sha256:13d2be8e85a049aabb920abfc843b4e490548bac2014ffc7bdf85ba7aae98aa1`
- Fixture：ANAS 部署的隔离 LLNG、Samba 与 PostgreSQL；单个临时用户；直接 HTTP 访问 LLNG 容器
- 目标能力：`docker`、`samba`、`llng`
- Oracle 来源：`api`、`filesystem`、`return-value`
- 有效性证明：`counterexample`
- 有效性证据：每次请求校验真实授权码、签名令牌存在和 UserInfo subject；错误及缺失会话不能计作成功
- 超时：`20m`
- 敏感数据：不得记录密码、token、Cookie 或授权码

前置条件：

- 仅在指定隔离 socket 的测试栈运行，生产服务不参与
- ANAS_LLNG_FIXTURE_HOST 指明前缀与 socket，临时用户凭据经 stdin 传入
- 不与其他浏览器或夹具测试并行

执行步骤：

- 记录 LLNG 与必需目录事件消费者的镜像、限制、worker 数与主机负载
- 预热四次，采样空闲 30 秒
- 并发二执行 60 次全新 OIDC 授权、密码表单、换码及 UserInfo
- 再次记录主机负载并写聚合报告

可观察断言：

- 60 次登录全部成功并保持同一 subject
- 计入必需目录事件消费者
- 记录 working set、swap、CPU、延迟、吞吐、容器限制、worker 数、版本与镜像；实测与容量建议分开

反例与故障路径：

- 认证、换码或 UserInfo 失败即停止并记录失败
- 缺少必需进程不得记为完成

清理：

- 只保存聚合报告，不保存令牌、Cookie 或密码

执行入口：

```bash
python3 test-env/scripts/llng-resource-benchmark.py <report.json>
```

有效性验证入口：

```bash
python3 test-env/scripts/llng-resource-benchmark.py <report.json>
```

## `LLNG-READY-T-008` 历史 2.23.2 到 2.23.4 的真实持久状态升级

- 级别：`e2e`
- 覆盖需求：`LLNG-READY-R-001`
- 需求复核摘要：`sha256:a91d3493078209f29800d005a8e106a976a0e90c26022a3669654ffc85c10e7a`
- 实现复核摘要：`sha256:4cf32cb1a81efae7d0facd3b5dee014556fa5ca46a5678651b323f98fca90624`
- Fixture：finance 独立 Docker、历史提交 058d5c2 的 2.23.2 Module、当前候选 2.23.4、单独配置目录和数据库
- 目标能力：`docker`、`ssh`、`browser`、`samba`、`llng`
- Oracle 来源：`api`、`ui`、`filesystem`、`return-value`
- 有效性证明：`counterexample`
- 有效性证据：使用固定历史源码镜像和实际包版本，先在旧版登录，再原地升级持久配置和数据库；不以新版改标签冒充旧基线
- 超时：`20m`
- 敏感数据：不得记录密码、token、Cookie、授权码或 Passkey 私钥；禁用 trace/视频，截图只允许匿名主题页面

前置条件：

- 明确指定 finance 独立 Docker socket，其他验收暂停
- 原候选容器和数据库保留，旧版本使用全新配置和数据库
- 私密凭据仅通过 0600 文件加载

执行步骤：

- 启动历史 Module，核对实际原生包版本
- 通过真实 Vikunja 登录记录应用身份、中央会话与公开签名密钥
- 以当前候选镜像升级同一份原生配置与数据库
- 核对数据库内容、旧中央会话与签名公钥保留；应用身份按已记录的不兼容变化改为新账号（旧 `sub` 为用户名、新 `sub` 为目录锚点），再恢复原候选服务

可观察断言：

- 实际旧版本为 2.23.2，新版本为 2.23.4
- 升级启动不丢弃原生会话表内容
- 旧中央会话、公钥和实际应用身份保持
- 原候选测试环境能够恢复，旧基线证据保留

反例与故障路径：

- 拒绝复用已存在的升级目标数据库
- 旧版启动或升级失败时保留基线并恢复原候选服务

清理：

- 恢复原候选容器及目录消费者；旧版独立数据和私密日志保留在测试目录

执行入口：

```bash
npm run e2e:llng-upgrade
```

有效性验证入口：

```bash
npm run e2e:llng-upgrade
```

## `LLNG-READY-T-009` 策略撤权接收对象、会话隔离与失败重试

- 级别：`unit`
- 覆盖需求：`LLNG-READY-R-001`、`LLNG-READY-R-002`、`LLNG-READY-R-003`、`LLNG-READY-R-010`
- 需求复核摘要：`sha256:bfe79eca75af407ea473b3188cc0989ec1d6e6a7fd7aa9ea18cc7aeb21a17d47`
- 实现复核摘要：`sha256:134e539b389e07de08a6beb6a64ffb8e9f2ddf29f2ef112403d8731a7f96b84b`
- Fixture：固定 LLNG 镜像的原生 Perl；无网络、只读根目录、独立 tmpfs，全部身份和 token 均为公开合成值
- 目标能力：`docker`、`linux`、`llng`
- Oracle 来源：`return-value`、`filesystem`
- 有效性证明：`counterexample`
- 有效性证据：以变更前 DirectoryRevoke 覆盖公开无网络测试夹具时，必须在无中央 grant 的实际撤权规划断言失败；同套保留接收端和状态损坏负例。此单元证据不替代真实应用旧 Cookie/key/share 验收。
- 超时：`15m`
- 敏感数据：只使用公开合成值，不挂载运行 .env、数据库或目录，不记录真实密码/Cookie/JWT。

前置条件：

- 显式选择隔离 Docker socket 与候选镜像
- 镜像包含当前 PolicyRecipients 和 DirectoryRevoke，不挂载真实运行配置

执行步骤：

- 原生 Perl 执行持久接收对象、普通目录撤权和队列回归
- 在 SSO/access/refresh grant 全空时撤销管理员角色
- 阻断接收端、重复 reconcile 并重启消费者，再确认原始截止时间
- 验证重新授予后再次撤销的版本及损坏状态失败
- 在打补丁的原生 Issuer 上执行 IAM 退出扇出，并让失败普通退出经共享目录进入持久待办

可观察断言：

- UID33 可加载镜像中的实际插件及接收对象模块，公开代码父目录可以遍历
- 普通通知保留原生 sid；策略事件不带 sid/nonce，issuer/sub_id/audience 一致
- 所有中央 grant 消失后仍规划受影响应用的策略通知
- 新登录不覆盖未处理策略；无变化不产生版本或通知
- 每次投递使用新 jti，但原截止时间跨重试和重启不变
- 仅接收端 200/204 确认；错误目标、未来截止时间和损坏状态均拒绝
- 目录健康探针仅读取原状态，禁止初始化 Portal；pending、过期、缺失与损坏仍拒绝健康
- IAM 退出按每次授权的 sid 各发一次，只有失败的那次交给重试；补丁前会话按派生 sid 通知
- 失败普通退出以 0600 文件交接后并入待办，按退避重试同一 sid，成功后离开待办

反例与故障路径：

- 中央会话结束后的孤立长期凭据
- 301/500 接收端响应
- 原生 subject 不匹配
- 未来截止时间
- 接收对象文件损坏
- 重新登录覆盖待处理策略
- 无变化却重复推进状态
- root 可读而 UID33 不可遍历的代码父目录

清理：

- 测试容器 --rm，tmpfs 自动释放；File::Temp 清理合成状态
- 原始 TAP 与反例输出保存在 Git 外的私有证据目录

执行入口：

```bash
bash modules/llng/llng/tests/native-perl-e2e.sh --isolated-server "$ANAS_TEST_LLNG_IMAGE"
```

有效性验证入口：

```bash
bash modules/llng/llng/tests/native-perl-e2e.sh --isolated-server "$ANAS_TEST_LLNG_IMAGE"
```

## `LLNG-READY-T-010` 真实 SAML 提供能力、签名与目录身份

- 级别：`e2e`
- 覆盖需求：`LLNG-READY-R-006`
- 需求复核摘要：`sha256:277a61c85c146e5b6e265db3786e97c45a70dcafced96a63dc65a94247470fd3`
- 实现复核摘要：`sha256:4ed26ee28b41fad4701d30fb9db44a3f65d918fcf771ab0cd2635db53bfaa1b6`
- Fixture：finance 隔离 LLNG 2.23.4、Samba 假域、固定 crewjam SAML 验证器与同机浏览器
- 目标能力：`node`、`playwright-chromium`、`native-saml`、`isolated-docker`
- Oracle 来源：`return-value`、`api`
- 有效性证明：`counterexample`
- 有效性证据：实际已签断言的 anchor 被替换后，固定 crewjam 验证器必须返回非零。
- 超时：`30m`
- 敏感数据：输入、断言和错误留在 finance 私有目录；只导出布尔结果、数量和摘要，不导出密码、Cookie、JWT 或控制端点

前置条件：

- ANAS_SAML_BROWSER_INPUT 为同机 0600 输入，包含已注册测试 SP、metadata 路径、固定 crewjam 验证器及标记用户；不得使用生产身份
- ANAS_TEST_BROWSER_WS_ENDPOINT 仅在 finance 内连接隔离浏览器；先暂停测试目录生产者/消费者，完成后恢复；应用侧 SAML/SLO 后置
- 测试专用目录变更器只接受标记用户、固定假域和本任务 Docker socket，结束恢复目录并删除本协议夹具的 SSO

执行步骤：

- 从真实 SP AuthnRequest 开始完成目录登录，截获实际 ACS POST 并验证签名、issuer、request ID、audience 和永久 NameID
- 逐项验证直接组、嵌套组、APP_all、Admins、改名；缺少准入和 anchor 时不能获得成功断言

可观察断言：

- 真实签名断言的 NameID 与 anchor 属性相同，格式为 persistent；改名不换号
- 直接/嵌套/APP_all 准入通过，Admins 准入并投影 admin，其他用户投影 user
- 缺少 anchor 或不在允许组不能获得成功断言；篡改已签断言被验证器拒绝

反例与故障路径：

- 无准入、缺 anchor、已签断言篡改均拒绝

清理：

- 关闭浏览器；恢复标记用户名字、anchor 和原始组成员，移除专用嵌套组、SP 登记及本协议 SSO；恢复两个目录进程

执行入口：

```bash
bash test-env/scripts/saml-consumer-unit.sh
node test-env/playwright/llng-saml-native.mjs
```

有效性验证入口：

```bash
node test-env/playwright/llng-saml-native.mjs
```

## `LLNG-READY-T-011` 网关持久撤权、签名后台通知与本地优先退出

- 级别：`unit`
- 覆盖需求：`LLNG-READY-R-003`、`LLNG-READY-R-010`
- 需求复核摘要：`sha256:256a75726d3037a83980aa24be0413bee17e6ae5f6bcfda30b094a4da7856838`
- 实现复核摘要：`sha256:fd038ff949b605a392d6a08f086a1582f6d1c3e26cfa7995e2f3aaf8eaa971cb`
- Fixture：固定 go-oidc 3.21.0、真实 RSA/JWKS HTTP/TLS 夹具、私有临时状态文件及现有网关 bridge
- 目标能力：`docker`、`linux`、`llng`
- Oracle 来源：`return-value`、`api`、`filesystem`
- 有效性证明：`counterexample`
- 有效性证据：改为对 Cookie 原始列表取摘要会被额外/重组分片绕过；删除 bridge 撤权检查会让已验证但已撤销的旧 Cookie 返回202而非401。
- 超时：`5m`
- 敏感数据：所有密钥、JWT 和 Cookie 均为单测随机夹具，不读实际凭据或生产配置

前置条件：

- 允许临时回环监听，不使用实际用户或生产 IAM
- 使用固定 Go 依赖和当前 gateway 候选源码

执行步骤：

- 原生 Perl 执行持久接收对象、普通目录撤权和队列回归
- 在 SSO/access/refresh grant 全空时撤销管理员角色
- 阻断接收端、重复 reconcile 并重启消费者，再确认原始截止时间
- 验证重新授予后再次撤销的版本及损坏状态失败

可观察断言：

- 正常 sid 通知精确撤权、保留独立会话，原生验证后的旧 Cookie 不能通过实际 bridge
- 真实签名及 issuer/audience/expiry/nonce/事件/subject 负例；CAEP 重试保留原截止点与新授权
- 持久化失败不确认，损坏状态拒绝启动；重启保留撤权；本地撤权先于上游、回跳状态一次性且保留新登录
- Cookie 原生分片重组、重复名字和未使用分片不改变实际凭据的撤权摘要

反例与故障路径：

- 错误签名/issuer/audience/事件/nonce/过期或未来签发/错误 CAEP subject
- 旧 Cookie 分片或附加重复名字重放、重复/外来回跳、磁盘写失败、状态损坏

清理：

- 自动关闭回环服务器并删除临时状态文件

执行入口：

```bash
bash test-env/scripts/oauth2-proxy-revocation-unit.sh
```

有效性验证入口：

```bash
bash test-env/scripts/oauth2-proxy-revocation-unit.sh -run TestGatewayCookieCanonicalizationCannotEvadeLocalRevocation
bash test-env/scripts/oauth2-proxy-revocation-unit.sh -run TestGatewayRejectsPreviouslyValidCookieAtProtectedBridge
```

## `LLNG-READY-T-012` MeshCentral 共享退出地址与敏感日志保护

- 级别：`unit`
- 覆盖需求：`LLNG-READY-R-003`、`LLNG-READY-R-010`
- 需求复核摘要：`sha256:256a75726d3037a83980aa24be0413bee17e6ae5f6bcfda30b094a4da7856838`
- 实现复核摘要：`sha256:762c3b60cd1b7bc2b49415a13ceef17056ed4cecb360f4d64e2ffa80c6ffdb17`
- Fixture：固定 1.2.4 共享策略的双登录反例，公开合成令牌和客户端秘密
- 目标能力：`docker`、`linux`、`llng`
- Oracle 来源：`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：同一用例先执行旧实现并确认端点改写和敏感日志，再执行补丁验证修复；主动破坏三个源码锚点必须失败
- 超时：`5m`
- 敏感数据：只使用合成值；不读取真实 Cookie、TokenSet 或配置

前置条件：

- 无。

执行步骤：

- 用两个不同登录提示执行旧共享策略，确认原实现改写端点且记录敏感值
- 应用固定源码补丁，核对端点不变及日志中无令牌/客户端秘密
- 注入源码锚点漂移和重复补丁并要求失败关闭

可观察断言：

- 两个登录不改写 discovery 退出端点
- 原生退出地址和完整配置不进入日志
- 锚点漂移和重复应用拒绝

反例与故障路径：

- 旧实现记录两个合成用户提示及客户端秘密
- 改动原生配置/退出日志锚点或重复打补丁被拒绝

清理：

- 仅使用内存 VM 和公开合成值

执行入口：

```bash
node modules/meshcentral/meshcentral/protect-oidc-logout.test.js
```

有效性验证入口：

```bash
node modules/meshcentral/meshcentral/protect-oidc-logout.test.js
```

## `LLNG-READY-T-013` MeshCentral 持久原生会话撤权候选

- 级别：`unit`
- 覆盖需求：`LLNG-READY-R-003`、`LLNG-READY-R-010`
- 需求复核摘要：`sha256:256a75726d3037a83980aa24be0413bee17e6ae5f6bcfda30b094a4da7856838`
- 实现复核摘要：`sha256:be1c2d1c055df6fd7d692469e96987958282dccdd5d53fd314e8d9540951da26`
- Fixture：Node 原生私有临时目录与合成原生会话/subject/sid/事件时钟
- 目标能力：`docker`、`linux`、`llng`
- Oracle 来源：`return-value`、`error-contract`、`filesystem`
- 有效性证明：`counterexample`
- 有效性证据：写入/替换故障直接注入；移除SID或截止时间检查的公开合成源码反例均被检测，证据位置见配套计划
- 超时：`5m`
- 敏感数据：仅使用合成标识符；磁盘只存引用摘要，无真实凭据

前置条件：

- 无。

执行步骤：

- 建立同用户独立会话及另一用户会话，按sid/sub撤权并重开状态文件
- 投递含小数的策略截止时间并以新jti重试，核对旧/新授权与分享凭据时间
- 验证本地退出和浏览器绑定的一次性flow
- 注入原子改名失败、存储损坏、外部替换和错误issuer/client命名空间

可观察断言：

- 精确sid/sub隔离和跨重启撤权
- 策略重试保留原截止时间，新授权保留
- 旧回跳与错误/跨浏览器/到期state拒绝
- 写入失败不确认，损坏/替换失败关闭，私有文件只存摘要

反例与故障路径：

- 主动注入rename失败和外部状态替换
- 错误命名空间、未知原生Cookie和过期/错误回跳拒绝

清理：

- 删除测试私有临时目录

执行入口：

```bash
node modules/meshcentral/meshcentral/oidc-state.test.js
```

有效性验证入口：

```bash
node modules/meshcentral/meshcentral/oidc-state.test.js
```

## `LLNG-READY-T-014` MeshCentral 签名通知与原生会话适配候选

- 级别：`unit`
- 覆盖需求：`LLNG-READY-R-003`、`LLNG-READY-R-010`
- 需求复核摘要：`sha256:256a75726d3037a83980aa24be0413bee17e6ae5f6bcfda30b094a4da7856838`
- 实现复核摘要：`sha256:dddc2b1ac594dd5da79bae653a1fa0bcbbf58476e8a2ed1bbb01f4cb51c5ce82`
- Fixture：固定 JOSE 真实 RSA/EC 签名、临时私有状态、合成原生 Cookie/中继和连接
- 目标能力：`node`、`npm`、`go`
- Oracle 来源：`return-value`、`error-contract`、`filesystem`
- 有效性证明：`counterexample`
- 有效性证据：真实签名反例和存储损坏直接注入；原生函数测试核对实际拒绝、连接状态和新会话保留，不以源码字符串替代安全结果
- 超时：`5m`
- 敏感数据：只使用临时合成密钥、JWT 和身份；不读取实际服务凭据

前置条件：

- 无。

执行步骤：

- 验证真实 RSA/EC 签名、issuer/client、SID/sub、CAEP 截止时间及签名/声明负例
- 核对旧原生 Cookie、中继凭据、已建立连接和独立会话，重开私有状态
- 验证本地优先退出、双 Cookie 浏览器绑定、重放/旧回跳与新登录
- 注入状态损坏，后台接收端必须拒绝确认

可观察断言：

- 真实签名通知在落盘和关闭目标连接后才确认，其他会话保留
- 原始小数截止时间重试不移动，新授权保留
- 回跳同时绑定浏览器与原生匿名会话，只能消费一次，旧回跳保留新登录
- 错误签名/声明、跨浏览器/重放和损坏存储拒绝

反例与故障路径：

- 篡改 JWT、外来签名、错误 issuer/audience/azp/nonce/时间/事件/sub_id
- 旧原生 Cookie、错浏览器/重复 state 与损坏存储

清理：

- 删除测试私有临时目录

执行入口：

```bash
bash test-env/scripts/meshcentral-oidc-revocation-unit.sh
```

有效性验证入口：

```bash
bash test-env/scripts/meshcentral-oidc-revocation-unit.sh
```

## `LLNG-READY-T-015` LLNG 通用 SAML 属性别名与角色注册

- 级别：`unit`
- 覆盖需求：`LLNG-READY-R-006`
- 需求复核摘要：`sha256:277a61c85c146e5b6e265db3786e97c45a70dcafced96a63dc65a94247470fd3`
- 实现复核摘要：`sha256:2c0492991e7e55b991afb249b1add8dd1a1db7bfec35db08c94df94ef94845d4`
- Fixture：Linux Bash4+ 执行实际 SAML/OIDC 注册脚本片段并捕获原生 CLI 参数
- 目标能力：`linux`、`go`、`bash4`
- Oracle 来源：`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：finance在独立源码根先替换旧公开脚本，捕获指定SAML子测试失败，再恢复候选并执行；不以Bash3跳过作为通过
- 超时：`10m`
- 敏感数据：只用公开合成属性名及组名，不读取真实配置或密钥

前置条件：

- 必须在 Linux Bash4+ 执行，Mac Bash3 的跳过不计为验收

执行步骤：

- 执行实际 SAML 属性循环，输入角色、邮件和组的不同客户端属性别名
- 核对 native session source→SP attribute 的方向、原生per-SP角色宏和OIDC不变
- 以旧脚本在隔离源码根运行同一测试，必须检出指定SAML反例

可观察断言：

- SAML从目录session字段读取并以声明属性名发送
- 角色仅由目录组计算，SAML用原生per-SP宏，OIDC原有导出保留

反例与故障路径：

- 旧脚本写反属性方向或把SAML角色仅放全局宏时测试失败

清理：

- 只在Go临时目录保存参数日志，反例仅修改隔离源码副本并恢复

执行入口：

```bash
go test ./modules/llng/hook -run TestTrustedOIDCRoleAttributeLoop
```

有效性验证入口：

```bash
go test ./modules/llng/hook -run TestTrustedOIDCRoleAttributeLoop
```

## `LLNG-READY-T-016` MeshCentral真实Cookie、控制与中继的双向退出和独立会话

- 级别：`e2e`
- 覆盖需求：`LLNG-READY-R-003`、`LLNG-READY-R-010`
- 需求复核摘要：`sha256:256a75726d3037a83980aa24be0413bee17e6ae5f6bcfda30b094a4da7856838`
- 实现复核摘要：`sha256:5534ff42e713f1acea2e2e48d5eed7b8d9969b8ad5228407cb4af61e748d6bad`
- Fixture：finance任务隔离f工作区正常apply的固定LLNG/MeshCentral镜像、已标记Samba测试身份、原生ws控制及中继
- 目标能力：`ssh`、`docker`、`samba`、`llng`、`meshcentral`、`node`、`python3`
- Oracle 来源：`api`、`runtime`、`filesystem`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：先用每份原生凭据完成实际认证/中继传输，再使用同一凭据重放；同时保留同用户独立SID和另一用户正例，防止用服务不可用冒充撤权。
- 超时：`30m`
- 敏感数据：原生Cookie、控制/中继凭据、口令、HTML与日志仅在finance私有目录；本机只读布尔/数值/公开镜像摘要。

前置条件：

- 只连任务socket、网络namespace及Docker data root；测试身份有固定标记
- 正常apply产生mesh-f-source-baseline.json且两服务健康
- finance本地私有fixture保存测试口令，固定Node22与公开原生ws库可用
- 同一隔离目录的原生/目录/故障用例须串行

执行步骤：

- 实际密码表单、OIDC回调及原生主页建立两个同用户和一个其他用户会话
- 核对HTTPS CA验证及Secure/HttpOnly/Lax原生签名Cookie，使用原生控制协议验证anchor与普通角色
- 请求实际原生控制/中继凭据，完成三组原生中继配对和随机负载传输
- 分别从应用与Provider退出；检查目标连接关闭及独立会话连接保留
- 重放原浏览器Cookie、原生控制和中继凭据，要求原生明确拒绝，不把网络错误或超时当成成功

可观察断言：

- 真实原生认证与中继随机负载在退出前可用，身份等于anchor且普通用户无管理员权限
- 两个退出方向均关闭目标控制/中继且两独立会话保持
- 三类原凭据均收到明确拒绝消息或关闭帧，握手错误与超时不算通过
- 恢复测试目录原始成员列表，凭据和原始HTML/控制输出只留finance私有证据

反例与故障路径：

- 原生旧Cookie、控制和中继凭据重放
- 同用户另一SID和其他用户不得被误撤
- 错误socket/namespace/data root/镜像基线立即拒绝

清理：

- 关闭测试控制/中继，逐个退出测试中央会话，按原始快照恢复APP_meshcentral成员
- 保留0600原始证据及被测镜像/源码摘要，不导出凭据

执行入口：

```bash
python3 test-env/scripts/llng-meshcentral-native.py
```

有效性验证入口：

```bash
python3 test-env/scripts/llng-meshcentral-native.py
```
