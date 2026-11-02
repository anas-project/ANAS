<!-- Generated from cases.yml by cmd/gen-test-case-docs. DO NOT EDIT. -->

# Mail Access 登记、身份绑定与订阅配置（内容投递尚未验收）

> 需求来源：[`mail-access.md`](../../../dev-docs/requirements/mail-access.md)
>
> 实施计划：[`mail-access.md`](../../../dev-docs/plans/mail-access.md)
> 本文由同目录 `cases.yml` 生成；修改用例后运行 `go run ./cmd/gen-test-case-docs`。

## 覆盖总览

| 用例 ID | 级别 | 需求 ID | 实现 |
| --- | --- | --- | --- |
| `MAILACCESS-T-001` | contract | `MAILACCESS-R-004` | modules/mail/store/mail_api_test.go |
| `MAILACCESS-T-002` | unit | `MAILACCESS-R-008` | modules/mail/store/mail_api_test.go |
| `MAILACCESS-T-003` | contract | `MAILACCESS-R-008` | modules/mail/service/mail_api_test.go |
| `MAILACCESS-T-004` | contract | `MAILACCESS-R-004`、`MAILACCESS-R-008`、`MAILACCESS-R-051` | modules/mail/store/mail_webhooks_test.go |
| `MAILACCESS-T-005` | contract | `MAILACCESS-R-003`、`MAILACCESS-R-008`、`MAILACCESS-R-045` | modules/mail/service/mail_webhooks_test.go |
| `MAILACCESS-T-006` | unit | `MAILACCESS-R-044`、`MAILACCESS-R-051` | test-env/playwright/mail-webhook-settings.test.mjs |
| `MAILACCESS-T-007` | contract | `MAILACCESS-R-004` | modules/mail/store/mail_webhooks_test.go |
| `MAILACCESS-T-008` | contract | `MAILACCESS-R-004` | internal/runner/mail_access_test.go |

## `MAILACCESS-T-001` 应用登记幂等且不授予邮箱权限

- 级别：`contract`
- 覆盖需求：`MAILACCESS-R-004`
- 需求复核摘要：`sha256:0ef82afb09f128ee117d1242d6556a75bdb03e934a5da3a986df2a06395ee12e`
- 实现复核摘要：`sha256:92db72f8d96510ea454109e0204269226015862f68446cee70a7484987e64d07`
- Fixture：finance 专用网络和 PostgreSQL；仅合成人员及邮箱；HTTP 的目录为受控夹具，不是真实 IAM／DMS 内容验收
- 目标能力：`go`、`postgresql`、`ssh`
- Oracle 来源：`database`、`api`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：测试构造绑定替换、代码重放、目录故障与撤销后重试；断言拒绝，正常对照继续成功。真实 IAM、DMS 内容和 Webhook 不在本轮完成范围。
- 超时：`3m`
- 敏感数据：合成数据；秘密仅私有配置／内存，不写日志；测试证据不包含数据库凭据或应用秘密

前置条件：

- MAIL_STORE_TEST_CONFIG／MAIL_API_TEST_CONFIG 指向本轮私有隔离数据库配置；不得指向正式数据库
- 数据库名为 anas_mail_model_1025，隔离数据库集群在本轮专用命名空间内

执行步骤：

- 执行对应测试，核对实际返回值、数据库回读与 HTTP 响应
- 执行错应用／身份／回调／重放等反例，保留失败及修复记录

可观察断言：

- 并发重复登记得到同一 ID，重试不回显秘密
- 改变回调配置或重新登记已注销实例被拒绝；登记后无用户委托

反例与故障路径：

- 已注销应用重复登记不可复活
- 错应用／错 owner／错误 PKCE 或过期凭据不可取得访问权

清理：

- 停止并移除本轮专用 PostgreSQL、数据、配置及命名空间；保留去秘密日志及摘要

执行入口：

```bash
go test ./modules/mail/store -run TestPostgreSQLMailAPIRegistration -count=1
```

有效性验证入口：

```bash
go test ./modules/mail/store -run TestPostgreSQLMailAPIRegistration -count=1
```

## `MAILACCESS-T-002` 委托及代码绑定和生命周期基础

- 级别：`unit`
- 覆盖需求：`MAILACCESS-R-008`
- 需求复核摘要：`sha256:be7d91c76a14db6c1ad6ea0b153480e66fb97f8800f923bfdfa1d5d6b60619e6`
- 实现复核摘要：`sha256:4c1aa6459d928d39e1179e3bbbc698c25ab256b021d17af565a2846c7c4f724a`
- Fixture：finance 专用网络和 PostgreSQL；仅合成人员及邮箱；HTTP 的目录为受控夹具，不是真实 IAM／DMS 内容验收
- 目标能力：`go`、`postgresql`、`ssh`
- Oracle 来源：`database`、`api`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：测试构造绑定替换、代码重放、目录故障与撤销后重试；断言拒绝，正常对照继续成功。真实 IAM、DMS 内容和 Webhook 不在本轮完成范围。
- 超时：`3m`
- 敏感数据：合成数据；秘密仅私有配置／内存，不写日志；测试证据不包含数据库凭据或应用秘密

前置条件：

- MAIL_STORE_TEST_CONFIG／MAIL_API_TEST_CONFIG 指向本轮私有隔离数据库配置；不得指向正式数据库
- 数据库名为 anas_mail_model_1025，隔离数据库集群在本轮专用命名空间内

执行步骤：

- 执行对应测试，核对实际返回值、数据库回读与 HTTP 响应
- 执行错应用／身份／回调／重放等反例，保留失败及修复记录

可观察断言：

- 错应用、错 verifier、错回调或错 owner 被拒绝；八路兑换仅一次成功
- 退出后仍可续取；单项撤销不影响其他应用；失权恢复不复活旧授权

反例与故障路径：

- 已注销应用重复登记不可复活
- 错应用／错 owner／错误 PKCE 或过期凭据不可取得访问权

清理：

- 停止并移除本轮专用 PostgreSQL、数据、配置及命名空间；保留去秘密日志及摘要

执行入口：

```bash
go test ./modules/mail/store -run MailAPI -count=1
```

有效性验证入口：

```bash
go test ./modules/mail/store -run MailAPI -count=1
```

## `MAILACCESS-T-003` 统一 HTTPS 授权基础和能力声明

- 级别：`contract`
- 覆盖需求：`MAILACCESS-R-008`
- 需求复核摘要：`sha256:be7d91c76a14db6c1ad6ea0b153480e66fb97f8800f923bfdfa1d5d6b60619e6`
- 实现复核摘要：`sha256:f7844e245384a630b533110d616a3557d51a10e20c423964cfff8077c06ac10b`
- Fixture：finance 专用网络和 PostgreSQL；仅合成人员及邮箱；HTTP 的目录为受控夹具，不是真实 IAM／DMS 内容验收
- 目标能力：`go`、`postgresql`、`ssh`
- Oracle 来源：`database`、`api`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：测试构造绑定替换、代码重放、目录故障与撤销后重试；断言拒绝，正常对照继续成功。真实 IAM、DMS 内容和 Webhook 不在本轮完成范围。
- 超时：`3m`
- 敏感数据：合成数据；秘密仅私有配置／内存，不写日志；测试证据不包含数据库凭据或应用秘密

前置条件：

- MAIL_STORE_TEST_CONFIG／MAIL_API_TEST_CONFIG 指向本轮私有隔离数据库配置；不得指向正式数据库
- 数据库名为 anas_mail_model_1025，隔离数据库集群在本轮专用命名空间内

执行步骤：

- 执行对应测试，核对实际返回值、数据库回读与 HTTP 响应
- 执行错应用／身份／回调／重放等反例，保留失败及修复记录

可观察断言：

- 实际 HTTPS 配合 PostgreSQL 验证人员／应用／邮箱绑定
- 未实现内容／Webhook 能力为 false；缺 Origin／同意、浏览器取件、代码重放和撤销后访问被拒绝

反例与故障路径：

- 已注销应用重复登记不可复活
- 错应用／错 owner／错误 PKCE 或过期凭据不可取得访问权

清理：

- 停止并移除本轮专用 PostgreSQL、数据、配置及命名空间；保留去秘密日志及摘要

执行入口：

```bash
go test ./modules/mail/service -run TestMailAPI -count=1
```

有效性验证入口：

```bash
go test ./modules/mail/service -run TestMailAPI -count=1
```

## `MAILACCESS-T-004` Webhook 登记、绑定与订阅存储隔离

- 级别：`contract`
- 覆盖需求：`MAILACCESS-R-004`、`MAILACCESS-R-008`、`MAILACCESS-R-051`
- 需求复核摘要：`sha256:4bac6c414b4c5c64a235d08872a4ad19afc0174a6b12bc785bfe62c2865dea64`
- 实现复核摘要：`sha256:5038f9f0f253c3cf70af550437e42d2130c30cd511db3cfd1948902ad55dbed5`
- Fixture：隔离 PostgreSQL／真实 HTTPS／原生 Mail 命令；IAM 与目录为受控事实；页面使用合成 API，不代表真实消费者或邮件内容验收
- 目标能力：`go`、`postgresql`、`ssh`
- Oracle 来源：`database`、`api`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：正例与错人员／应用／邮箱、重放、过期、并发和旧版本反例共同验证；内容投递、真实 IAM 和消费者未在该用例验收。
- 超时：`3m`
- 敏感数据：合成数据；秘密仅私有配置／内存，不写日志；测试证据不包含数据库凭据或应用秘密

前置条件：

- MAIL_STORE_TEST_CONFIG／MAIL_API_TEST_CONFIG 指向本轮私有隔离数据库配置；不得指向正式数据库
- 数据库名为 anas_mail_model_1025，隔离数据库集群在本轮专用命名空间内

执行步骤：

- 执行对应测试，核对实际返回值、数据库回读与 HTTP 响应
- 执行错应用／身份／回调／重放等反例，保留失败及修复记录

可观察断言：

- 并发登记返回同一应用且不授予人员／邮箱访问
- 错身份域／人员／应用／邮箱及过期请求被拒绝；并发绑定仅一次提交
- 历史处理声明不产生订阅；历史由保存配置明确选择
- 编辑／撤销检查当前版本；人员、邮箱或应用恢复不复活旧订阅

反例与故障路径：

- 已注销应用重复登记不可复活
- 错应用／错 owner／错误 PKCE 或过期凭据不可取得访问权

清理：

- 停止并移除本轮专用 PostgreSQL、数据、配置及命名空间；保留去秘密日志及摘要

执行入口：

```bash
go test ./modules/mail/store -run '^Test(WebhookValidation|PostgreSQLWebhook(Registration|BindingAndConsent|ConfigurationAndVersion|Revocation))$' -count=1
```

有效性验证入口：

```bash
go test ./modules/mail/store -run '^Test(WebhookValidation|PostgreSQLWebhook(Registration|BindingAndConsent|ConfigurationAndVersion|Revocation))$' -count=1
```

## `MAILACCESS-T-005` HTTPS 配置发现、身份绑定及原生命令

- 级别：`contract`
- 覆盖需求：`MAILACCESS-R-003`、`MAILACCESS-R-008`、`MAILACCESS-R-045`
- 需求复核摘要：`sha256:986bfa82c596298160f8c87ac477934f78732ec4ea663d432dbf3e4186688bd6`
- 实现复核摘要：`sha256:e72904f1fb06808a59dc0eea5bf3621664c66877b3174520d34a0f553ca9e583`
- Fixture：隔离 PostgreSQL／真实 HTTPS／原生 Mail 命令；IAM 与目录为受控事实；页面使用合成 API，不代表真实消费者或邮件内容验收
- 目标能力：`go`、`postgresql`、`ssh`
- Oracle 来源：`database`、`api`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：正例与错人员／应用／邮箱、重放、过期、并发和旧版本反例共同验证；内容投递、真实 IAM 和消费者未在该用例验收。
- 超时：`3m`
- 敏感数据：合成数据；秘密仅私有配置／内存，不写日志；测试证据不包含数据库凭据或应用秘密

前置条件：

- MAIL_STORE_TEST_CONFIG／MAIL_API_TEST_CONFIG 指向本轮私有隔离数据库配置；不得指向正式数据库
- 数据库名为 anas_mail_model_1025，隔离数据库集群在本轮专用命名空间内

执行步骤：

- 执行对应测试，核对实际返回值、数据库回读与 HTTP 响应
- 执行错应用／身份／回调／重放等反例，保留失败及修复记录

可观察断言：

- 发现发布固定配置 URL 和实际能力，未实现投递不宣称可用
- 安装结果为私有文件，登记重试不回显秘密
- 绑定双方人员一致、固定返回地址和 state；模块 Basic 身份不能替用户保存
- 同源 JSON、重复字段、大小写别名、查询参数和版本守卫拒绝反例

反例与故障路径：

- 已注销应用重复登记不可复活
- 错应用／错 owner／错误 PKCE 或过期凭据不可取得访问权

清理：

- 停止并移除本轮专用 PostgreSQL、数据、配置及命名空间；保留去秘密日志及摘要

执行入口：

```bash
go test ./modules/mail/service -run '^Test(WebhookIdentityDomain|WebhookPageAndInstallationGuards|WebhookRejectsAmbiguousJSON|PostgreSQLWebhookHTTP)$' -count=1
```

有效性验证入口：

```bash
go test ./modules/mail/service -run '^Test(WebhookIdentityDomain|WebhookPageAndInstallationGuards|WebhookRejectsAmbiguousJSON|PostgreSQLWebhookHTTP)$' -count=1
```

## `MAILACCESS-T-006` Webhook 设置页的范围、历史和身份交互

- 级别：`unit`
- 覆盖需求：`MAILACCESS-R-044`、`MAILACCESS-R-051`
- 需求复核摘要：`sha256:737599e973445f8dd77dff2805d0a48db293dc80fb7121051381c511bb3b6352`
- 实现复核摘要：`sha256:ea624270b53390a45859ebee7683e38a5d27e7151c546d798f6e8fc401487fb9`
- Fixture：隔离 PostgreSQL／真实 HTTPS／原生 Mail 命令；IAM 与目录为受控事实；页面使用合成 API，不代表真实消费者或邮件内容验收
- 目标能力：`node`、`browser`
- Oracle 来源：`database`、`api`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：正例与错人员／应用／邮箱、重放、过期、并发和旧版本反例共同验证；内容投递、真实 IAM 和消费者未在该用例验收。
- 超时：`3m`
- 敏感数据：合成数据；秘密仅私有配置／内存，不写日志；测试证据不包含数据库凭据或应用秘密

前置条件：

- 安装仓库 Playwright 依赖；MAIL_UI_BROWSER 可指定现有 Chrome 二进制
- 页面和 API 均为合成路由拦截，不访问用户账号或真实邮箱

执行步骤：

- 执行对应测试，核对实际返回值、数据库回读与 HTTP 响应
- 执行错应用／身份／回调／重放等反例，保留失败及修复记录

可观察断言：

- 历史默认关闭，模块支持历史不自动选择导入
- 保存正文／附件／地址范围，编辑和撤销携带当前版本
- 未绑定模块不可保存；账号不一致阻断且不触发保存
- 八语文案齐全；明确配置可保存但尚不投递

反例与故障路径：

- 已注销应用重复登记不可复活
- 错应用／错 owner／错误 PKCE 或过期凭据不可取得访问权

清理：

- 关闭本轮独立浏览器配置和上下文

执行入口：

```bash
node test-env/playwright/mail-webhook-settings.test.mjs
```

有效性验证入口：

```bash
node test-env/playwright/mail-webhook-settings.test.mjs
```

## `MAILACCESS-T-007` v27 升级保留旧数据且不生成新同意

- 级别：`contract`
- 覆盖需求：`MAILACCESS-R-004`
- 需求复核摘要：`sha256:0ef82afb09f128ee117d1242d6556a75bdb03e934a5da3a986df2a06395ee12e`
- 实现复核摘要：`sha256:daf3f8e2cba9726a6acd08de19079ef4a040bd838413d9defceec7ef86959560`
- Fixture：隔离 PostgreSQL／真实 HTTPS／原生 Mail 命令；IAM 与目录为受控事实；页面使用合成 API，不代表真实消费者或邮件内容验收
- 目标能力：`go`、`postgresql`、`ssh`
- Oracle 来源：`database`、`api`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：正例与错人员／应用／邮箱、重放、过期、并发和旧版本反例共同验证；内容投递、真实 IAM 和消费者未在该用例验收。
- 超时：`3m`
- 敏感数据：合成数据；秘密仅私有配置／内存，不写日志；测试证据不包含数据库凭据或应用秘密

前置条件：

- MAIL_STORE_TEST_CONFIG 指向本次专用空数据库 anas_mail_cold_1025，不能与其他测试并行使用该数据库
- 私有配置文件为 0600，MAIL_WEBHOOK_UPGRADE_TEST=1 明确启用冷库升级夹具

执行步骤：

- 执行对应测试，核对实际返回值、数据库回读与 HTTP 响应
- 执行错应用／身份／回调／重放等反例，保留失败及修复记录

可观察断言：

- v27 非空邮箱／应用／整箱授权在升级及重复升级后保持不变
- v28 Provider ID 与空订阅表建立；不把旧授权自动转换为订阅

反例与故障路径：

- 已注销应用重复登记不可复活
- 错应用／错 owner／错误 PKCE 或过期凭据不可取得访问权

清理：

- 停止并移除本轮专用 PostgreSQL、数据、配置及命名空间；保留去秘密日志及摘要

执行入口：

```bash
go test ./modules/mail/store -run ^TestPostgreSQLWebhookUpgradeFrom27$ -count=1
```

有效性验证入口：

```bash
go test ./modules/mail/store -run ^TestPostgreSQLWebhookUpgradeFrom27$ -count=1
```

## `MAILACCESS-T-008` Core 应用凭据投影及移除撤销

- 级别：`contract`
- 覆盖需求：`MAILACCESS-R-004`
- 需求复核摘要：`sha256:0ef82afb09f128ee117d1242d6556a75bdb03e934a5da3a986df2a06395ee12e`
- 实现复核摘要：`sha256:b1e846f7c4d328efe2daeebb62ea1e8d50a72e2e98626dcd38e247e6acee3234`
- Fixture：Core 私有 Secret Store 与 Compose 命令记录夹具；不代替真实 ANAS 安装
- 目标能力：`go`
- Oracle 来源：`database`、`api`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：构造跨模块访问、端点替换和 Provider 撤销失败，对照稳定重试及正常撤销。
- 超时：`3m`
- 敏感数据：合成数据；秘密仅私有配置／内存，不写日志；测试证据不包含数据库凭据或应用秘密

前置条件：

- 本地测试临时目录，不接触生产 Secret Store

执行步骤：

- 执行 Core 登记投影、固定端点和撤销回归

可观察断言：

- 安装重试复用凭据，其他模块不可见且资源状态仅存 Secret 引用
- 不安全端点和悄然切换 Provider 被拒绝；移除调用 revoke，失败阻止移除

反例与故障路径：

- 跨模块读取、非 HTTPS origin、错误回调路径、失败撤销

清理：

- 删除 Go 测试临时目录

执行入口：

```bash
go test ./internal/runner -run '^TestMailAccess' -count=1
```

有效性验证入口：

```bash
go test ./internal/runner -run '^TestMailAccess' -count=1
```
