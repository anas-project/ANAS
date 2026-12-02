<!-- Generated from cases.yml by cmd/gen-test-case-docs. DO NOT EDIT. -->

# Mail Access 登记、稳定身份、内容交付及恢复（完整验收见计划）

> 需求来源：[`mail-access.md`](../../../dev-docs/requirements/mail-access.md)
>
> 实施计划：[`mail-access.md`](../../../dev-docs/plans/archived/mail-access.md)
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
| `MAILACCESS-T-009` | contract | `MAILACCESS-R-004`、`MAILACCESS-R-045` | internal/runner/mail_access_bookkeeping_test.go<br>modules/bookkeeping/hook/main_test.go<br>modules/bookkeeping/service/module_test.go |
| `MAILACCESS-T-010` | e2e | `MAILACCESS-R-008`、`MAILACCESS-R-044`、`MAILACCESS-R-055`、`MAILACCESS-R-056`、`MAILACCESS-R-065`、`MAILACCESS-R-069` | test-env/playwright/mail-access-install-native.mjs<br>test-env/scripts/mail-access-install-prepare.py<br>test-env/fixtures/mail-access-install/main.go |
| `MAILACCESS-T-011` | unit | `MAILACCESS-R-023`、`MAILACCESS-R-037`、`MAILACCESS-R-061`、`MAILACCESS-R-067` | modules/mail/access/protocol_test.go<br>modules/mail/dms/access_test.go |
| `MAILACCESS-T-012` | e2e | `MAILACCESS-R-019`、`MAILACCESS-R-029`、`MAILACCESS-R-030`、`MAILACCESS-R-053`、`MAILACCESS-R-058`、`MAILACCESS-R-059` | modules/mail/store/mail_delivery_test.go |
| `MAILACCESS-T-013` | e2e | `MAILACCESS-R-029`、`MAILACCESS-R-049`、`MAILACCESS-R-055`、`MAILACCESS-R-056`、`MAILACCESS-R-058`、`MAILACCESS-R-061` | modules/bookkeeping/service/mail_delivery_test.go<br>modules/bookkeeping/ledger/mail_delivery_test.go |
| `MAILACCESS-T-014` | e2e | `MAILACCESS-R-023`、`MAILACCESS-R-024`、`MAILACCESS-R-030`、`MAILACCESS-R-041` | modules/mail/dms/access_live_test.go<br>test-env/scripts/server-mail-access-delivery-e2e.py |
| `MAILACCESS-T-015` | e2e | `MAILACCESS-R-016`、`MAILACCESS-R-017`、`MAILACCESS-R-023`、`MAILACCESS-R-026`、`MAILACCESS-R-027`、`MAILACCESS-R-037`、`MAILACCESS-R-039`、`MAILACCESS-R-052`、`MAILACCESS-R-053`、`MAILACCESS-R-054`、`MAILACCESS-R-057`、`MAILACCESS-R-058`、`MAILACCESS-R-059`、`MAILACCESS-R-060`、`MAILACCESS-R-066`、`MAILACCESS-R-067`、`MAILACCESS-R-070`、`MAILACCESS-R-041`、`MAILACCESS-R-035`、`MAILACCESS-R-050` | modules/mail/service/mail_delivery_native_test.go<br>modules/mail/service/mail_delivery_address_native_test.go |
| `MAILACCESS-T-016` | e2e | `MAILACCESS-R-028`、`MAILACCESS-R-029`、`MAILACCESS-R-032`、`MAILACCESS-R-039`、`MAILACCESS-R-049`、`MAILACCESS-R-056`、`MAILACCESS-R-058`、`MAILACCESS-R-061` | modules/bookkeeping/service/mail_delivery_postgres_test.go |
| `MAILACCESS-T-017` | e2e | `MAILACCESS-R-014`、`MAILACCESS-R-015`、`MAILACCESS-R-016`、`MAILACCESS-R-021`、`MAILACCESS-R-023`、`MAILACCESS-R-024`、`MAILACCESS-R-026`、`MAILACCESS-R-027`、`MAILACCESS-R-028`、`MAILACCESS-R-029`、`MAILACCESS-R-037`、`MAILACCESS-R-039`、`MAILACCESS-R-049`、`MAILACCESS-R-058`、`MAILACCESS-R-059`、`MAILACCESS-R-060`、`MAILACCESS-R-061`、`MAILACCESS-R-066` | test-env/scripts/server-mail-access-installed-content.py<br>test-env/playwright/mail-access-install-native.mjs |
| `MAILACCESS-T-018` | unit | `MAILACCESS-R-035`、`MAILACCESS-R-050` | modules/mail/store/mail_delivery_test.go |
| `MAILACCESS-T-019` | e2e | `MAILACCESS-R-013`、`MAILACCESS-R-048`、`MAILACCESS-R-061`、`MAILACCESS-R-070` | modules/mail/store/mail_delivery_test.go |
| `MAILACCESS-T-020` | e2e | `MAILACCESS-R-020`、`MAILACCESS-R-068` | test-env/scripts/server-mail-access-installed-content.py |
| `MAILACCESS-T-021` | e2e | `MAILACCESS-R-005`、`MAILACCESS-R-007`、`MAILACCESS-R-009`、`MAILACCESS-R-010`、`MAILACCESS-R-020`、`MAILACCESS-R-021`、`MAILACCESS-R-022`、`MAILACCESS-R-068`、`MAILACCESS-R-070` | modules/mail/store/mail_subscription_isolation_test.go |
| `MAILACCESS-T-022` | unit | `MAILACCESS-R-009`、`MAILACCESS-R-044`、`MAILACCESS-R-057` | modules/mail/service/mail_delivery_consent_test.go |
| `MAILACCESS-T-023` | e2e | `MAILACCESS-R-009`、`MAILACCESS-R-020`、`MAILACCESS-R-044`、`MAILACCESS-R-057`、`MAILACCESS-R-068` | modules/mail/service/mail_delivery_permissions_postgres_test.go |
| `MAILACCESS-T-024` | e2e | `MAILACCESS-R-005`、`MAILACCESS-R-009`、`MAILACCESS-R-010`、`MAILACCESS-R-021`、`MAILACCESS-R-034`、`MAILACCESS-R-051` | test-env/playwright/mail-access-install-native.mjs |
| `MAILACCESS-T-025` | e2e | `MAILACCESS-R-020`、`MAILACCESS-R-068` | test-env/scripts/server-mail-access-installed-content.py<br>modules/mail/service/mail_delivery_owner_test.go |
| `MAILACCESS-T-026` | e2e | `MAILACCESS-R-033` | test-env/playwright/mail-access-install-native.mjs<br>modules/casdoor/casdoor/helper/directory_password_test.go |
| `MAILACCESS-T-027` | e2e | `MAILACCESS-R-028`、`MAILACCESS-R-047`、`MAILACCESS-R-048`、`MAILACCESS-R-049`、`MAILACCESS-R-050`、`MAILACCESS-R-052`、`MAILACCESS-R-053`、`MAILACCESS-R-054`、`MAILACCESS-R-070` | test-env/scripts/server-mail-access-installed-content.py<br>test-env/playwright/mail-access-install-native.mjs |
| `MAILACCESS-T-028` | e2e | `MAILACCESS-R-006`、`MAILACCESS-R-007`、`MAILACCESS-R-014`、`MAILACCESS-R-024`、`MAILACCESS-R-037`、`MAILACCESS-R-038`、`MAILACCESS-R-052`、`MAILACCESS-R-064` | test-env/scripts/server-mail-access-installed-content.py |
| `MAILACCESS-T-029` | e2e | `MAILACCESS-R-019`、`MAILACCESS-R-023`、`MAILACCESS-R-029`、`MAILACCESS-R-047`、`MAILACCESS-R-054` | test-env/scripts/server-mail-access-installed-content.py<br>test-env/scripts/server-mail-access-cold-restore.py<br>modules/mail/service/mail_delivery_owner_test.go<br>modules/mail/store/mail_delivery_projection_test.go |
| `MAILACCESS-T-030` | e2e | `MAILACCESS-R-012`、`MAILACCESS-R-065` | test-env/scripts/server-mail-access-secret-audit.py<br>test-env/playwright/mail-access-install-native.mjs |
| `MAILACCESS-T-031` | e2e | `MAILACCESS-R-004`、`MAILACCESS-R-062`、`MAILACCESS-R-064` | test-env/scripts/server-mail-access-installed-content.py |
| `MAILACCESS-T-032` | e2e | `MAILACCESS-R-036`、`MAILACCESS-R-039`、`MAILACCESS-R-049`、`MAILACCESS-R-055`、`MAILACCESS-R-056`、`MAILACCESS-R-061` | test-env/scripts/server-mail-access-installed-content.py |
| `MAILACCESS-T-033` | e2e | `MAILACCESS-R-028`、`MAILACCESS-R-029`、`MAILACCESS-R-033`、`MAILACCESS-R-047` | test-env/scripts/server-mail-access-installed-content.py<br>modules/mail/service/mail_delivery_owner_test.go<br>modules/mail/store/mail_delivery_projection_test.go |
| `MAILACCESS-T-034` | e2e | `MAILACCESS-R-005`、`MAILACCESS-R-007`、`MAILACCESS-R-013`、`MAILACCESS-R-022`、`MAILACCESS-R-038`、`MAILACCESS-R-039`、`MAILACCESS-R-064`、`MAILACCESS-R-066`、`MAILACCESS-R-067` | test-env/fixtures/mail-access-receiver/main.go<br>test-env/scripts/server-mail-access-secondary-app.py<br>test-env/playwright/mail-access-install-native.mjs |
| `MAILACCESS-T-035` | e2e | `MAILACCESS-R-009`、`MAILACCESS-R-034`、`MAILACCESS-R-035`、`MAILACCESS-R-041`、`MAILACCESS-R-053`、`MAILACCESS-R-057`、`MAILACCESS-R-070` | test-env/playwright/mail-access-install-native.mjs<br>test-env/scripts/server-mail-access-alias-narrow.py |
| `MAILACCESS-T-036` | e2e | `MAILACCESS-R-017`、`MAILACCESS-R-018`、`MAILACCESS-R-019`、`MAILACCESS-R-020`、`MAILACCESS-R-056`、`MAILACCESS-R-068` | test-env/scripts/server-mail-access-person-disabled.py |
| `MAILACCESS-T-037` | e2e | `MAILACCESS-R-009`、`MAILACCESS-R-034`、`MAILACCESS-R-044`、`MAILACCESS-R-050` | test-env/playwright/mail-access-install-native.mjs |
| `MAILACCESS-T-038` | e2e | `MAILACCESS-R-011`、`MAILACCESS-R-015`、`MAILACCESS-R-021` | test-env/playwright/mail-access-install-native.mjs |

## `MAILACCESS-T-001` 应用登记幂等且不授予邮箱权限

- 级别：`contract`
- 覆盖需求：`MAILACCESS-R-004`
- 需求复核摘要：`sha256:0ef82afb09f128ee117d1242d6556a75bdb03e934a5da3a986df2a06395ee12e`
- 实现复核摘要：`sha256:d36615539726a2460a303c4edfb6e58f0c890e2b9f7dff2a3fe16bea705474c9`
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
- 实现复核摘要：`sha256:d4fe8ee3e12c7ec70906da0ba042c8d659cefafec7d9621fb5a1b7fa8e4bf735`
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
- 实现复核摘要：`sha256:255693b97b5ef89b7defe77e5f7d117e2bbec8d73c0a8ad970bcddc9a14587f5`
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
- 实现复核摘要：`sha256:f29d00e2d6b5cf1424281042ceea2baab5463ea1c1d727ad8d5044e588ba5365`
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
- 实现复核摘要：`sha256:7b9528629ecfd83b0323a57a6934de156d72752991bf49494af789422d192c56`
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
- 实现复核摘要：`sha256:56ce083f103aaec2c2dafcc8693d50ab3efc84900a97ec472fd8ff7ab8fb0314`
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
- 实现复核摘要：`sha256:0266a2412b1396eb459fb4aece1dffcda7ee1f492101fa670bf0866c25b85876`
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
- 冻结启动／重试／撤销读取各模块自己的冻结地址与身份域；当前全局配置不能改写投递目标，缺失冻结环境拒绝执行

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

## `MAILACCESS-T-009` 记账 Module 包装与真实 manifest 的私有资源接线候选

- 级别：`contract`
- 覆盖需求：`MAILACCESS-R-004`、`MAILACCESS-R-045`
- 需求复核摘要：`sha256:9d5000c8d0abcf8ae9a852c57abf791ba0c962cda58f8796f4fcd5af7fbeacaf`
- 实现复核摘要：`sha256:fc49e328631813736108265480f86e6beeb48fa8b082e0a09e06709edf1b304c`
- Fixture：真实记账 manifest、Core 临时 Secret Store 和合成 Provider 端点；Hook 输出由真实配置读取器验证；无真实 PG、Compose 或 IAM 验收
- 目标能力：`go`
- Oracle 来源：`api`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：正常安装配置与 unsafe/missing binding 反例配对；真实安装和 IAM 双用户配置尚未执行，不将本地配置测试等同于完整要求验收。
- 超时：`3m`
- 敏感数据：只用合成秘密；失败输出不记录 DSN 或应用密钥；无生产服务访问

前置条件：

- 仅使用 Go 临时目录及合成凭据；允许本机临时 HTTP 端口

执行步骤：

- 由实际 manifest 解析数据库及 Mail Resources，生成受限安装请求并核对私有投影
- 生成并恢复私有 JSON，由服务端严格读取；检查不安全绑定和健康探针失败反例

可观察断言：

- 实际 manifest 的 webhook 接口、固定接收路径、正文／取件声明解析成功；凭据仅本 Module 可见
- 数据库密码中的保留字符不改变 DSN；运行时恢复不改变应用身份，环境补丁不泄密
- 缺失或不安全绑定被拒绝，生成 JSON 通过服务严格配置检查；服务／数据库失败及重定向探针失败
- 真实表单所需 Origin 与固定 Mail／IAM 跳转可用；CSP 不允许任意来源、通配或注入值

反例与故障路径：

- 错应用 ABI／Module、缺失资源密钥、错误身份域、非 HTTPS 端点、CA 路径越界、错误数据库端口
- 服务未启动、数据库故障、健康检查重定向

清理：

- Go 自动删除本次临时目录并关闭本机测试端口

执行入口：

```bash
go test ./internal/runner -run '^TestMailAccessBookkeeping' -count=1
go test ./modules/bookkeeping/hook ./modules/bookkeeping/service -run 'Test(Runtime|Hook|ModuleHook|Healthcheck|BrowserFormPolicy)' -count=1
```

有效性验证入口：

```bash
go test ./modules/bookkeeping/hook ./modules/bookkeeping/service -run 'Test(Runtime|Hook|ModuleHook|Healthcheck|BrowserFormPolicy)' -count=1
```

## `MAILACCESS-T-010` 全新 AD／原生 Casdoor 与记账订阅配置浏览器闭环

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-008`、`MAILACCESS-R-044`、`MAILACCESS-R-055`、`MAILACCESS-R-056`、`MAILACCESS-R-065`、`MAILACCESS-R-069`
- 需求复核摘要：`sha256:19b9f92dee1261288dbf11ca99f629682d1b9c260c1ea4eccc33c1effcfa8340`
- 实现复核摘要：`sha256:6812f302e6db736393bf92683ff9682137c2a03f923bbdbcb018456bce2d2c29`
- Fixture：明确授权主机的全新AD、原生Casdoor、PG和候选服务。formal_core配置使用正式Core安装与真实工作进程创建的邮箱；历史配置夹具的手工投影范围必须在报告中区分，不能推成内容验收。
- 目标能力：`go`、`docker`、`browser`、`ssh`
- Oracle 来源：`ui`、`api`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：正常双端配置与无绑定、错账号、回跳重放反例并列；不注入OIDC会话、不改CSP。正式Core或历史夹具以报告和计划区分；内容交付由T017及组件用例验收。
- 超时：`15m`
- 敏感数据：仅合成人员、秘密与邮箱投影；凭据只在0600私有配置或进程内存，不在日志／URL／报告输出读取token。

前置条件：

- 用户明确授权隔离测试主机，工作区为全新绝对路径 anas-mail-access-test-* 或 anas-mail-delivery-test-*；不得读取或修改生产配置和邮箱
- 正式Core包经init/lock/plan/apply安装且服务健康；或明确使用历史配置夹具准备脚本。报告必须记录formal_core与内容后端标志，不能混用通过范围
- MAIL_ACCESS_NATIVE_CONFIG 指向0600合成人员配置，MAIL_ACCESS_NATIVE_CA为本轮CA，MAIL_ACCESS_NATIVE_REPORT在Git外；仅通过loopback隧道访问测试域
- 浏览器仅信任本轮CA公钥并阻断测试域以外请求；应用及API客户端校验证书和主机名
- 若正向保存后测试中断，只能在同一基线上以 MAIL_ACCESS_NATIVE_PHASE=resume-mismatch 继续反例阶段，并保留前次正向日志；不得重置已有订阅以冒充首次配置
- content阶段须先完成T017服务端原生内容脚本，MAIL_ACCESS_NATIVE_CONTENT指向其无秘密结果；此阶段会显式撤销本轮合成订阅

执行步骤：

- 准备全新隔离域及服务，等待原生目录同步，核对Provider重复登记身份不变
- 使用真实AD密码和原生OIDC建立记账会话，核对sub为目录anchor且尚无订阅
- 从记账提交真实CSRF表单，在Mail选择本人邮箱，保持历史默认关闭，保存并通过固定回跳建立绑定
- 用第二个真实用户及双端错账号验证待绑定／拒绝；回跳重放拒绝；浏览器会话请求不能冒充签名事件

可观察断言：

- 真实记账会话subject等于目录anchor；登记和普通登录不自动产生订阅
- Mail仅展示当前人员邮箱，历史默认none，真实表单保存可回到固定记账地址且不含读取凭据
- 回跳重放、无绑定和双应用账号不一致不能产生错误绑定或收到内容；浏览器会话不能确认未验证事件

反例与故障路径：

- 无消费端绑定的真实人员直接打开Mail
- 记账Alice会话与Mail Bob会话同时存在
- 已消费回跳重放；浏览器Cookie／Origin不允许调用签名接收入口

清理：

- 归档去秘密源码／制品摘要和全部失败重试证据
- 仅停止并删除本轮Compose项目、专用网络、数据库、测试凭据和本机隧道；不执行全局prune

执行入口：

```bash
node test-env/playwright/mail-access-install-native.mjs
```

有效性验证入口：

```bash
node test-env/playwright/mail-access-install-native.mjs
```

## `MAILACCESS-T-011` 签名协议与完整 MIME／附件处理

- 级别：`unit`
- 覆盖需求：`MAILACCESS-R-023`、`MAILACCESS-R-037`、`MAILACCESS-R-061`、`MAILACCESS-R-067`
- 需求复核摘要：`sha256:4e5400060549ffe44ff5f1ced3a66390dd54f0e8d1dcfb9f9ef092388b36a04c`
- 实现复核摘要：`sha256:3e2f2b058b027c7f848fb4df54fc0f67c2b09d30984af509ab88cc00f9917f8b`
- Fixture：本机协议单元或用户授权 ln 全新隔离目录／标签容器／PG；仅合成人员和邮件；依赖就绪和实际结果见配对计划
- 目标能力：`go`
- Oracle 来源：`api`、`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：每项正向流程与真实拒绝／中断／缺失反例配对；实际执行、跳过、失败、基线与未完成范围只记录在配对计划。
- 超时：`10m`
- 敏感数据：只用合成数据；凭据和私钥限私有配置，不进入日志／URL／归档

前置条件：

- 仅显式私有测试配置，绝不连接生产数据库或邮箱
- 原生DMS／PG测试缺少环境必须跳过，不据单元结果推定真实IAM或Core安装

执行步骤：

- 编译记录本次源码与制品摘要，再执行对应测试
- 核对返回值、完整内容摘要、数据库状态和所有反例，保留失败及重试

可观察断言：

- 篡改目标／正文／时效及重复头被拒绝
- 大于20 MiB附件和超1 MiB正文完整处理，取件不能选择私有路径或其他人员

反例与故障路径：

- 签名篡改及目标替换
- 路径、owner、命令参数和伪造追踪头

清理：

- 仅清理本轮标签容器／网络／测试数据库与私有目录；不执行全局prune
- 秘密扫描后共享归档全部失败／重试证据及必要制品摘要

执行入口：

```bash
go test ./modules/mail/access ./modules/mail/dms -run "Test(Signature|Limits|MIME|PrivateContent|NativeUID)" -count=1
```

有效性验证入口：

```bash
go test ./modules/mail/access ./modules/mail/dms -run "Test(Signature|Limits|MIME|PrivateContent|NativeUID)" -count=1
```

## `MAILACCESS-T-012` 真实 PG 稳定标识、提交窗口、快照与升级

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-019`、`MAILACCESS-R-029`、`MAILACCESS-R-030`、`MAILACCESS-R-053`、`MAILACCESS-R-058`、`MAILACCESS-R-059`
- 需求复核摘要：`sha256:fa76d2dc24b5e558987ff2a785aa3230b1f62da0337949e8e6ea9b4aec19d62a`
- 实现复核摘要：`sha256:4be8e7a725bb0bffbb112a1e82bb24c7e7d0083d99cb9dd117349c394a6061c8`
- Fixture：本机协议单元或用户授权 ln 全新隔离目录／标签容器／PG；仅合成人员和邮件；依赖就绪和实际结果见配对计划
- 目标能力：`go`、`postgresql`、`docker`、`ssh`
- Oracle 来源：`api`、`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：每项正向流程与真实拒绝／中断／缺失反例配对；实际执行、跳过、失败、基线与未完成范围只记录在配对计划。
- 超时：`10m`
- 敏感数据：只用合成数据；凭据和私钥限私有配置，不进入日志／URL／归档

前置条件：

- 仅显式私有测试配置，绝不连接生产数据库或邮箱
- 原生DMS／PG测试缺少环境必须跳过，不据单元结果推定真实IAM或Core安装

执行步骤：

- 编译记录本次源码与制品摘要，再执行对应测试
- 核对返回值、完整内容摘要、数据库状态和所有反例，保留失败及重试

可观察断言：

- 同资源原生GUID保持UUID，跨资源复制独立；固定窗口和续接不遗漏
- 中断／容量失败不留部分内容，ACK独立于快照，到期保留状态并可恢复；v28升级保留配置
- 扫描持久进度、UID有效期变化、停止重试与显式恢复及撤销清理状态可回读

反例与故障路径：

- 跨应用和篡改游标
- 未提交序号、容量溢出、丢失读流、撤销后恢复请求

清理：

- 仅清理本轮标签容器／网络／测试数据库与私有目录；不执行全局prune
- 秘密扫描后共享归档全部失败／重试证据及必要制品摘要

执行入口：

```bash
go test ./modules/mail/store -run "Test(PostgreSQLDelivery|DeliveryAddress)" -count=1
```

有效性验证入口：

```bash
go test ./modules/mail/store -run "Test(PostgreSQLDelivery|DeliveryAddress)" -count=1
```

## `MAILACCESS-T-013` 消费端签名拒绝和持久进度隔离

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-029`、`MAILACCESS-R-049`、`MAILACCESS-R-055`、`MAILACCESS-R-056`、`MAILACCESS-R-058`、`MAILACCESS-R-061`
- 需求复核摘要：`sha256:872791a0050ab99d7b5faf8fdefd522d13fd0a0ff8cbed82d8d0e621a38d9b37`
- 实现复核摘要：`sha256:b0145ec1e70ed5e41584ff26ce0f6e920be1b142eb12daca0883c569e7fdd2c4`
- Fixture：本机协议单元或用户授权 ln 全新隔离目录／标签容器／PG；仅合成人员和邮件；依赖就绪和实际结果见配对计划
- 目标能力：`go`、`postgresql`、`docker`、`ssh`
- Oracle 来源：`api`、`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：每项正向流程与真实拒绝／中断／缺失反例配对；实际执行、跳过、失败、基线与未完成范围只记录在配对计划。
- 超时：`10m`
- 敏感数据：只用合成数据；凭据和私钥限私有配置，不进入日志／URL／归档

前置条件：

- 仅显式私有测试配置，绝不连接生产数据库或邮箱
- 原生DMS／PG测试缺少环境必须跳过，不据单元结果推定真实IAM或Core安装

执行步骤：

- 编译记录本次源码与制品摘要，再执行对应测试
- 核对返回值、完整内容摘要、数据库状态和所有反例，保留失败及重试

可观察断言：

- 签名、目标、Provider当前授权及本地绑定均通过才接收
- 记录与分页进度同事务；重复／重叠事件仅一份材料，损坏及超额内容不记成功

反例与故障路径：

- 篡改签名、Cookie、时效、人员或当前授权拒绝
- 跨用户页面、未知绑定、内容超额与损坏摘要

清理：

- 仅清理本轮标签容器／网络／测试数据库与私有目录；不执行全局prune
- 秘密扫描后共享归档全部失败／重试证据及必要制品摘要

执行入口：

```bash
go test ./modules/bookkeeping/service ./modules/bookkeeping/ledger -run "Test(Receiver|PostgresMail)" -count=1
```

有效性验证入口：

```bash
go test ./modules/bookkeeping/service ./modules/bookkeeping/ledger -run "Test(Receiver|PostgresMail)" -count=1
```

## `MAILACCESS-T-014` 固定 DMS 完整取件、原生 GUID 与停机恢复

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-023`、`MAILACCESS-R-024`、`MAILACCESS-R-030`、`MAILACCESS-R-041`
- 需求复核摘要：`sha256:efefab93ec3800c1eaa1c5e96ad3138011e4f26c4eff07e296aeaa420470135a`
- 实现复核摘要：`sha256:5ed9165c79ab42feb083d3e6b0295e92aa4a28e933eb638708624bf1d8c52e06`
- Fixture：本机协议单元或用户授权 ln 全新隔离目录／标签容器／PG；仅合成人员和邮件；依赖就绪和实际结果见配对计划
- 目标能力：`go`、`postgresql`、`docker`、`ssh`
- Oracle 来源：`api`、`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：每项正向流程与真实拒绝／中断／缺失反例配对；实际执行、跳过、失败、基线与未完成范围只记录在配对计划。
- 超时：`10m`
- 敏感数据：只用合成数据；凭据和私钥限私有配置，不进入日志／URL／归档

前置条件：

- 仅显式私有测试配置，绝不连接生产数据库或邮箱
- 原生DMS／PG测试缺少环境必须跳过，不据单元结果推定真实IAM或Core安装

执行步骤：

- 编译记录本次源码与制品摘要，再执行对应测试
- 核对返回值、完整内容摘要、数据库状态和所有反例，保留失败及重试

可观察断言：

- 实际DMS读取完整21 MiB附件及原文且不改变已读状态
- 移动／UID有效期变化／同箱副本保持原生身份，跨资源复制受各自作用域保护
- 仅停止本轮卷后备份到新目录并恢复原文／GUID；未有可信最终投递证明时地址事实明确unknown

反例与故障路径：

- 同内容独立追加、错误owner拒绝
- 伪造To和追踪头不能作为地址权限；合法地址筛选仍由前置证明阻塞，不在本用例伪记完成

清理：

- 仅清理本轮标签容器／网络／测试数据库与私有目录；不执行全局prune
- 秘密扫描后共享归档全部失败／重试证据及必要制品摘要

执行入口：

```bash
python3 test-env/scripts/server-mail-access-delivery-e2e.py
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-access-delivery-e2e.py
```

## `MAILACCESS-T-015` 真实 PG／DMS Provider 的签名和遗漏恢复

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-016`、`MAILACCESS-R-017`、`MAILACCESS-R-023`、`MAILACCESS-R-026`、`MAILACCESS-R-027`、`MAILACCESS-R-037`、`MAILACCESS-R-039`、`MAILACCESS-R-052`、`MAILACCESS-R-053`、`MAILACCESS-R-054`、`MAILACCESS-R-057`、`MAILACCESS-R-058`、`MAILACCESS-R-059`、`MAILACCESS-R-060`、`MAILACCESS-R-066`、`MAILACCESS-R-067`、`MAILACCESS-R-070`、`MAILACCESS-R-041`、`MAILACCESS-R-035`、`MAILACCESS-R-050`
- 需求复核摘要：`sha256:6b91d6fa6a57973e0e39c70cab62129944ce5faf5ce9825c9259f1a50ed9965e`
- 实现复核摘要：`sha256:0be90e9bce1c8832c542a478de849435ce01cd37d208d1a0691b24b06710da38`
- Fixture：本机协议单元或用户授权 ln 全新隔离目录／标签容器／PG；仅合成人员和邮件；依赖就绪和实际结果见配对计划
- 目标能力：`go`、`postgresql`、`docker`、`ssh`
- Oracle 来源：`api`、`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：每项正向流程与真实拒绝／中断／缺失反例配对；实际执行、跳过、失败、基线与未完成范围只记录在配对计划。
- 超时：`10m`
- 敏感数据：只用合成数据；凭据和私钥限私有配置，不进入日志／URL／归档

前置条件：

- 仅显式私有测试配置，绝不连接生产数据库或邮箱
- 原生DMS／PG测试缺少环境必须跳过，不据单元结果推定真实IAM或Core安装

执行步骤：

- 编译记录本次源码与制品摘要，再执行对应测试
- 核对返回值、完整内容摘要、数据库状态和所有反例，保留失败及重试

可观察断言：

- 实际Provider HTTP读取原生完整MIME和附件，当前会话原文定位不支持时明确501
- 不可信接收证书被拒绝，签名重试事件ID不变，ACK不清快照；大正文通知和完整补取不丢内容
- 删失事件经源扫补建；仅新邮件基线不依赖时间猜测，移动旧邮件／UID重建不扩大历史
- 撤销后复用连接的分页和取件拒绝，快照容量告警保持可见
- 真实原生证明导出的GUID／地址／SHA进入PG筛选与签名完整正文；To伪造的已拥有别名不能扩大范围；普通未证明追加保持持久gap且跨应用不能取原文
- 地址匹配／不匹配及none／all历史原生子集；since与完整历史策略联验仍见计划缺口，不据本用例标整项通过

反例与故障路径：

- 接收端证书不可信、接收503后重试
- 旧邮件移动、丢失扫描进度／事件、容量不足及撤销后的原文入口

清理：

- 仅清理本轮标签容器／网络／测试数据库与私有目录；不执行全局prune
- 秘密扫描后共享归档全部失败／重试证据及必要制品摘要

执行入口：

```bash
go test ./modules/mail/service -run "^TestPostgreSQLNativeMailDelivery$" -count=1
go test ./modules/mail/service -run "^TestPostgreSQLNativeAddressFiltering$" -count=1
```

有效性验证入口：

```bash
go test ./modules/mail/service -run "^TestPostgreSQLNativeMailDelivery$" -count=1
```

## `MAILACCESS-T-016` 记账真实签名接收、完整副本与遗漏补齐

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-028`、`MAILACCESS-R-029`、`MAILACCESS-R-032`、`MAILACCESS-R-039`、`MAILACCESS-R-049`、`MAILACCESS-R-056`、`MAILACCESS-R-058`、`MAILACCESS-R-061`
- 需求复核摘要：`sha256:858c2ffd7b140414b0083f5750813af26e5be3c82872e8e7b27ef2496f752988`
- 实现复核摘要：`sha256:d9b01a89b5b3cf101bc061198498ee839a2c1c4238855604106811e9f5f8a35f`
- Fixture：本机协议单元或用户授权 ln 全新隔离目录／标签容器／PG；仅合成人员和邮件；依赖就绪和实际结果见配对计划
- 目标能力：`go`、`postgresql`、`docker`、`ssh`
- Oracle 来源：`api`、`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：每项正向流程与真实拒绝／中断／缺失反例配对；实际执行、跳过、失败、基线与未完成范围只记录在配对计划。
- 超时：`10m`
- 敏感数据：只用合成数据；凭据和私钥限私有配置，不进入日志／URL／归档

前置条件：

- 仅显式私有测试配置，绝不连接生产数据库或邮箱
- 原生DMS／PG测试缺少环境必须跳过，不据单元结果推定真实IAM或Core安装

执行步骤：

- 编译记录本次源码与制品摘要，再执行对应测试
- 核对返回值、完整内容摘要、数据库状态和所有反例，保留失败及重试

可观察断言：

- 真实接收端先提交pending再202，完整21 MiB原件独立保存且大小／摘要一致
- 必要能力不支持或本地映射缺失时拒绝；重复事件不会重复材料
- 未收到Webhook仍通过分页持久补取，明确撤权保持blocked，显式恢复再次核验授权

反例与故障路径：

- 缺少Provider必要内容能力、无本地绑定
- 撤权不写入、分页遗漏Webhook、重复接收和部分内容不成功

清理：

- 仅清理本轮标签容器／网络／测试数据库与私有目录；不执行全局prune
- 秘密扫描后共享归档全部失败／重试证据及必要制品摘要

执行入口：

```bash
go test ./modules/bookkeeping/service -run "^TestPostgresSignedReceiverPersistsAndRecoversOriginals$" -count=1
```

有效性验证入口：

```bash
go test ./modules/bookkeeping/service -run "^TestPostgresSignedReceiverPersistsAndRecoversOriginals$" -count=1
```

## `MAILACCESS-T-017` 正式Core真实目录与Mail／记账完整取件、离线恢复和撤销

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-014`、`MAILACCESS-R-015`、`MAILACCESS-R-016`、`MAILACCESS-R-021`、`MAILACCESS-R-023`、`MAILACCESS-R-024`、`MAILACCESS-R-026`、`MAILACCESS-R-027`、`MAILACCESS-R-028`、`MAILACCESS-R-029`、`MAILACCESS-R-037`、`MAILACCESS-R-039`、`MAILACCESS-R-049`、`MAILACCESS-R-058`、`MAILACCESS-R-059`、`MAILACCESS-R-060`、`MAILACCESS-R-061`、`MAILACCESS-R-066`
- 需求复核摘要：`sha256:79adfebca2033b25b03fcd7d9ee1eec4f335870e4bcdff7beeaf83cf6a516f4c`
- 实现复核摘要：`sha256:3c39e31c08f756e8509bcda29b74f19b5847ec396553fbba7a72e893584a904c`
- Fixture：用户授权ln新建独立daemon／netns中的正式Core模块包与源码镜像；真实AD、原生DMS和Mail／记账服务；仅合成人员和邮件，无SQL权限／邮箱投影种子
- 目标能力：`docker`、`postgresql`、`browser`、`ssh`
- Oracle 来源：`ui`、`api`、`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：完整大小／摘要与实际PG进度、签名ACK、暂停期间不存在事件及ACK前分页保存构成独立观察；网络或TLS错误不能当作协议凭据拒绝。实际执行和未覆盖项以配对计划为准。
- 超时：`15m`
- 敏感数据：只用本轮合成邮件；配置及应用秘密在私有文件或进程内存，不输出或归档。结果只有身份／事件范围、状态和摘要。

前置条件：

- MAIL_ACCESS_INSTALLED_ROOT为本轮anas-mail-delivery-test-*绝对路径，专用daemon根必须等于ROOT/core-docker；显式socket与ma_*_root_前缀，不允许默认Docker端点
- 正式Core安装及各必需服务健康，真实工作进程已建立两个anchor／主箱；先由T010真实表单保存Alice whole-mailbox／none历史订阅
- 私有测试输入0600；记账原件上限显式32MiB以容纳21MiB合成附件。Provider使用已确认默认值
- MAIL_ACCESS_NATIVE_CONTENT为服务端结果；浏览器仅通过回环隧道和经过真实CA验证的叶公钥pin访问测试域

执行步骤：

- 原生SMTP及Dovecot追加合成邮件，核对最终native原文、Provider及记账副本完整大小与摘要；超1MiB正文按通知补取
- 暂停本轮Mail期间入箱，验证当时无事件，恢复后源扫补建；暂停本轮记账并仅延后指定合成事件下次推送，验证ACK之前经分页保存，再恢复推送时刻
- 移动原文及重建UID有效期，模拟快照过期并从仍在的源取件；删除一封已保存合成源，先用未过期快照，再验证过期后410
- content浏览器阶段核对本人下载与另一实际账号拒绝、正常Webmail、明确不可用原文入口、真实页面撤销及Webmail会话继续
- after-revoke阶段核对授权API拒绝与持久清理，仍活动的应用凭据在真实IMAP／SMTP的XOAUTH2及OAUTHBEARER均被拒绝

可观察断言：

- 完整21MiB附件／MIME和超限正文不截断，真实接收202后本人业务副本与native摘要一致，不改变已读
- Mail停机期间没有事件但恢复能补建；指定推送延后时分页已保存且ACK仍为空，恢复推送后签名ACK成功
- 移动／UID变化保持消息和事件ID，快照过期源仍在可读取；已ACK不提前删缓存，源与缓存均无时410
- 另一真实用户无隐式订阅且不能读本人原文；撤销后API／原文入口拒绝、清理完成，已打开Webmail及本人业务副本仍可读
- 应用凭据仍能访问公钥接口，不能用两种已支持机制登录真实IMAP或SMTP；写请求拒绝

反例与故障路径：

- 实际接收端离线、Mail进程离线、推送重试单事件延后
- 源删除和快照过期、跨账本原文、撤销旧事件／分页、HTTP写入和协议误用

清理：

- finally恢复仅本轮暂停的容器及被延后的单个事件，不改变其他容器
- 原始私有日志留Git外，归档审核后的源码／制品／结果摘要；最终精确清理本轮资源，不执行全局prune

执行入口：

```bash
python3 test-env/scripts/server-mail-access-installed-content.py
node test-env/playwright/mail-access-install-native.mjs --phase content
python3 test-env/scripts/server-mail-access-installed-content.py --phase after-revoke
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-access-installed-content.py
node test-env/playwright/mail-access-install-native.mjs --phase content
python3 test-env/scripts/server-mail-access-installed-content.py --phase after-revoke
```

## `MAILACCESS-T-018` 历史起点与可信地址筛选取交集

- 级别：`unit`
- 覆盖需求：`MAILACCESS-R-035`、`MAILACCESS-R-050`
- 需求复核摘要：`sha256:c03fda93de77229e00e8b1534d5341a905d2c3d7cdcf42edb5d95bb9a6ebee2c`
- 实现复核摘要：`sha256:457ad3b8dc72ef124e0a4d98ad8799282c4f0b4f9d74e62a89939445c614a6af`
- Fixture：无需外部服务的时间与可信投递事实边界
- 目标能力：`go`
- Oracle 来源：`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：通过正向与权限／边界反例独立比较结果；实际执行、跳过和未完成范围只在配对计划记录。
- 超时：`10m`
- 敏感数据：只用合成数据；凭据和私钥限私有配置，不进入日志／URL／归档

前置条件：

- 使用固定UTC历史起点和合成可信／未知地址事实

执行步骤：

- 运行执行入口；保留本轮结果、失败与制品摘要

可观察断言：

- 起点前邮件明确排除，不因缺少地址证明造成gap
- 起点包含在历史内；选中别名匹配，其他地址拒绝
- 范围内未知事实保持gap，不扩大授权

反例与故障路径：

- 起点前一纳秒的未知邮件
- 起点时刻未知地址与错误可信地址

清理：

- 仅清理本轮标签容器／网络／测试数据库与私有目录；不执行全局prune
- 秘密扫描后共享归档全部失败／重试证据及必要制品摘要

执行入口：

```bash
go test ./modules/mail/store -run TestDeliveryHistoryAndAddressIntersection -count=1
```

有效性验证入口：

```bash
go test ./modules/mail/store -run TestDeliveryHistoryAndAddressIntersection -count=1
```

## `MAILACCESS-T-019` 轮换保持同意与业务ID且旧密钥到期

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-013`、`MAILACCESS-R-048`、`MAILACCESS-R-061`、`MAILACCESS-R-070`
- 需求复核摘要：`sha256:6ce88eba8bcc68aa00ef716cb4bc9c800996729a087a10518e6005a4e5789841`
- 实现复核摘要：`sha256:7d8bde83a16dbfd1727ee3fa163a3ea738be215e377212f04fd98082da6dff79`
- Fixture：全新专用PostgreSQL；MAIL_STORE_TEST_CONFIG私有配置
- 目标能力：`go`、`postgresql`、`ssh`
- Oracle 来源：`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：通过正向与权限／边界反例独立比较结果；实际执行、跳过和未完成范围只在配对计划记录。
- 超时：`10m`
- 敏感数据：只用合成数据；凭据和私钥限私有配置，不进入日志／URL／归档

前置条件：

- 只允许anas_mail_model_1025等显式夹具数据库
- 配置文件0600，不指向生产库

执行步骤：

- 运行执行入口；保留本轮结果、失败与制品摘要

可观察断言：

- 旧应用秘密拒绝、新秘密可用；订阅同意和版本保持
- 旧验签公钥仅在宽限期发布，到期移除
- 旧游标明确要求重启；重启遍历保持事件与邮件ID
- 应用注销后不能轮换且无订阅读取权

反例与故障路径：

- 过期前一代签名公钥
- 旧游标和注销后的轮换

清理：

- 仅清理本轮标签容器／网络／测试数据库与私有目录；不执行全局prune
- 秘密扫描后共享归档全部失败／重试证据及必要制品摘要

执行入口：

```bash
go test ./modules/mail/store -run TestPostgreSQLDeliveryRotationPreservesConsentAndExpiresOldKeys -count=1
```

有效性验证入口：

```bash
go test ./modules/mail/store -run TestPostgreSQLDeliveryRotationPreservesConsentAndExpiresOldKeys -count=1
```

## `MAILACCESS-T-020` 原生目录失权及恢复不复活订阅

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-020`、`MAILACCESS-R-068`
- 需求复核摘要：`sha256:92cb21401f17086aea6117a332c5f9de082d76045f6ba7267363fb22df9ba0c0`
- 实现复核摘要：`sha256:7a05eab45f92de8f1cf8cd96bf29784d9df9488444f8699116cfb95ae12274e7`
- Fixture：全新隔离正式Core、真实SamDB合成用户ma_alice及已实际投递订阅
- 目标能力：`docker`、`postgresql`、`ssh`
- Oracle 来源：`database`、`api`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：通过正向与权限／边界反例独立比较结果；实际执行、跳过和未完成范围只在配对计划记录。
- 超时：`10m`
- 敏感数据：只用合成数据；凭据和私钥限私有配置，不进入日志／URL／归档

前置条件：

- 显式MAIL_ACCESS_INSTALLED_ROOT/PREFIX/DOCKER且专用daemon根匹配
- 仅合成ma_alice，原APP_mail成员关系必须存在
- 活动history none正文订阅至少有一条真实事件

执行步骤：

- 运行执行入口；保留本轮结果、失败与制品摘要

可观察断言：

- 移除真实APP_mail成员后订阅永久撤销并完成清理
- 旧分页和原文403，应用本身仍活动
- finally恢复原成员；旧订阅不复活

反例与故障路径：

- 目录成员移除；恢复后旧分页仍403
- 原成员关系缺失必须在变更前失败

清理：

- 仅清理本轮标签容器／网络／测试数据库与私有目录；不执行全局prune
- 秘密扫描后共享归档全部失败／重试证据及必要制品摘要

执行入口：

```bash
python3 test-env/scripts/server-mail-access-installed-content.py --phase directory-loss
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-access-installed-content.py --phase directory-loss
```

## `MAILACCESS-T-021` 多箱／双应用撤销隔离和邮箱恢复不复活

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-005`、`MAILACCESS-R-007`、`MAILACCESS-R-009`、`MAILACCESS-R-010`、`MAILACCESS-R-020`、`MAILACCESS-R-021`、`MAILACCESS-R-022`、`MAILACCESS-R-068`、`MAILACCESS-R-070`
- 需求复核摘要：`sha256:a86ec71945bceb58089cded6e4fb5165e0f6beff7e3d2699cdeb9d8ce759290d`
- 实现复核摘要：`sha256:aba5c6a3db07a691aade4ea80b17480375a73fd5acb479917f8017903776571a`
- Fixture：真实隔离PG中的同一合成人员、主／附加箱、两个应用；目录与UI不在本用例覆盖范围
- 目标能力：`go`、`postgresql`、`ssh`
- Oracle 来源：`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：通过正向与权限／边界反例独立比较结果；实际执行、跳过和未完成范围只在配对计划记录。
- 超时：`10m`
- 敏感数据：只用合成数据；凭据和私钥限私有配置，不进入日志／URL／归档

前置条件：

- MAIL_STORE_TEST_CONFIG为0600且只指向本轮夹具库

执行步骤：

- 运行真实PG组件链断言；新箱只验证无继承，完整扩缩权HTTP／UI仍按计划执行

可观察断言：

- 新增邮箱不继承订阅；同一应用撤一箱保留另一箱和另一应用
- 正常会话与协议凭据保持可用；应用注销使其全部订阅失效
- 邮箱停用／保留／移交后恢复不能复活旧同意，新同意用新ID
- 旧SQL NULL边界明确needs_boundary且不阻断其他有效订阅

反例与故障路径：

- 跨应用复用其他箱订阅拒绝
- 旧邮箱状态／归属恢复后旧订阅仍拒绝
- SQL NULL旧边界不自动补同意

清理：

- 仅清理本轮标签容器／网络／测试数据库与私有目录；不执行全局prune
- 秘密扫描后共享归档全部失败／重试证据及必要制品摘要

执行入口：

```bash
go test ./modules/mail/store -run "TestPostgreSQL(Webhook(RevocationIsolatesMailboxAndApplication|MailboxLossCannotReviveConsent)|DeliveryNullBoundaryDoesNotBlockOtherScopes)" -count=1
```

有效性验证入口：

```bash
go test ./modules/mail/store -run "TestPostgreSQL(Webhook(RevocationIsolatesMailboxAndApplication|MailboxLossCannotReviveConsent)|DeliveryNullBoundaryDoesNotBlockOtherScopes)" -count=1
```

## `MAILACCESS-T-022` 当前同意与旧事件权限取交集

- 级别：`unit`
- 覆盖需求：`MAILACCESS-R-009`、`MAILACCESS-R-044`、`MAILACCESS-R-057`
- 需求复核摘要：`sha256:e972e9875f0dab33e645deff8b110d5acbfc4ec832ff584025b44eb9ae0e9d2d`
- 实现复核摘要：`sha256:5f50e3e2c5d41a26c472d06f83942504054eb54af8dde3dfad1e4a0c41d03320`
- Fixture：无需外部服务的真实发送器权限判断；不冒充HTTP／目录e2e
- 目标能力：`go`
- Oracle 来源：`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：通过正向与权限／边界反例独立比较结果；实际执行、跳过和未完成范围只在配对计划记录。
- 超时：`10m`
- 敏感数据：只用合成数据；凭据和私钥限私有配置，不进入日志／URL／归档

前置条件：

- 使用固定UTC时刻、可信投递事实和旧／当前同意版本

执行步骤：

- 运行执行入口；保留本轮结果、失败与制品摘要

可观察断言：

- 地址／历史扩权不能扩大旧事件范围
- 地址／历史收窄立即排除旧事件内容
- 旧通知不取得新内容权限；移除内容权限立即生效
- 新邮件模式的已存在GUID不能被旧事件绕过

反例与故障路径：

- 旧事件地址不在原许可内
- 历史收窄排除、内容权限移除、新邮件基线排除

清理：

- 仅清理本轮标签容器／网络／测试数据库与私有目录；不执行全局prune
- 秘密扫描后共享归档全部失败／重试证据及必要制品摘要

执行入口：

```bash
go test ./modules/mail/service -run TestDeliveryConsentChangesCannotExpandOldEvents -count=1
```

有效性验证入口：

```bash
go test ./modules/mail/service -run TestDeliveryConsentChangesCannotExpandOldEvents -count=1
```

## `MAILACCESS-T-023` 实际HTTPS取件按当前与旧同意交集执行

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-009`、`MAILACCESS-R-020`、`MAILACCESS-R-044`、`MAILACCESS-R-057`、`MAILACCESS-R-068`
- 需求复核摘要：`sha256:357c580415c58a7a2a9c39310e0fadf0954ad3f8baca7c0e88dfe2625dc0de0e`
- 实现复核摘要：`sha256:0bb7ccbeadfef722c2fa6e9efd6bad39a8c194cdabe8e52cb9aceacd20ff6972`
- Fixture：真实PG快照、真实TLS HTTP handler；目录事实受控，无原生AD／DMS替代结论
- 目标能力：`go`、`postgresql`、`ssh`
- Oracle 来源：`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：通过正向与权限／边界反例独立比较结果；实际执行、跳过和未完成范围只在配对计划记录。
- 超时：`10m`
- 敏感数据：只用合成数据；凭据和私钥限私有配置，不进入日志／URL／归档

前置条件：

- 私有MAIL_STORE_TEST_CONFIG仅指向本轮隔离PG
- 使用测试CA信任的实际HTTPS客户端，原文通过PG large object保存

执行步骤：

- 在隔离PG运行实际HTTPS处理器与受控目录事实；完整AD验收仍归配对计划

可观察断言：

- 正向原文完整下载；旧事件扩权后新增body接口仍403
- 收窄到另一别名后原文403且分页不列出旧事件
- 临时目录故障503，恢复后原文200且授权未永久撤销
- 邮箱禁用后403，重新启用旧订阅仍403

反例与故障路径：

- 旧事件不能借新权限扩权
- 当前地址收窄和临时目录故障
- 邮箱永久失权与临时故障处理不同

清理：

- 仅清理本轮标签容器／网络／测试数据库与私有目录；不执行全局prune
- 秘密扫描后共享归档全部失败／重试证据及必要制品摘要

执行入口：

```bash
go test ./modules/mail/service -run TestPostgreSQLDeliveryHTTPConsentAndTransientDirectory -count=1
```

有效性验证入口：

```bash
go test ./modules/mail/service -run TestPostgreSQLDeliveryHTTPConsentAndTransientDirectory -count=1
```

## `MAILACCESS-T-024` 真实浏览器新箱不继承、逐箱同意及单项撤销隔离

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-005`、`MAILACCESS-R-009`、`MAILACCESS-R-010`、`MAILACCESS-R-021`、`MAILACCESS-R-034`、`MAILACCESS-R-051`
- 需求复核摘要：`sha256:18e1bc43d8dfc09d2bedbeeccaa4d95be3e2ae38a5ec4397382a122a70543350`
- 实现复核摘要：`sha256:d1ba7b2ad0b439b17af7554ad964802864493e9178f8bbcdc8d6d3286d170efd`
- Fixture：新正式Core、原生Samba用户／邮箱、真实Casdoor和Roundcube；先有本人主箱的实际内容投递
- 目标能力：`docker`、`postgresql`、`browser`、`ssh`
- Oracle 来源：`ui`、`api`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：真实UI授权前后API元数据及独立既有Roundcube会话构成正反对照；尚未实际执行的阶段只在配对计划记录，不因catalog登记算通过。
- 超时：`15m`
- 敏感数据：仅合成人员、秘密与邮箱投影；凭据只在0600私有配置或进程内存，不在日志／URL／报告输出读取token。

前置条件：

- MAIL_ACCESS_NATIVE_CONFIG/CA为本轮新环境的私有用户输入／公有CA
- 先完成all及实际内容基线，主箱订阅仍活动
- MAIL_ACCESS_NATIVE_CONTENT指向本轮5项passed内容基线
- 附加箱目标为本轮合成ma_access_extra@ad.mailaccess.test；不得已有活动订阅

执行步骤：

- 经实际地址管理UI创建本人附加邮箱，等待真实投影ready
- Mail订阅页显式保存附加箱，核对主箱订阅保持
- 保持普通主邮箱Roundcube会话，撤销主箱订阅后核对附加箱同意不变与Webmail继续可用

可观察断言：

- 新箱无隐式订阅，默认history none
- 显式保存形成另一订阅ID
- 只撤销主箱，附加箱版本／状态保持，既有Webmail仍可用

反例与故障路径：

- 新箱创建不得继承主箱许可
- 单项撤销不得影响其他箱订阅或普通会话

清理：

- 归档去秘密源码／制品摘要和全部失败重试证据
- 仅停止并删除本轮Compose项目、专用网络、数据库、测试凭据和本机隧道；不执行全局prune

执行入口：

```bash
node test-env/playwright/mail-access-install-native.mjs --phase multiple-mailboxes
```

有效性验证入口：

```bash
node test-env/playwright/mail-access-install-native.mjs --phase multiple-mailboxes
```

## `MAILACCESS-T-025` 原生AD暂时故障与附加箱停用、保留、归属改变后的订阅生命周期

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-020`、`MAILACCESS-R-068`
- 需求复核摘要：`sha256:92cb21401f17086aea6117a332c5f9de082d76045f6ba7267363fb22df9ba0c0`
- 实现复核摘要：`sha256:8b922a76ab18004565bbbd51bb7183f896097eacc0a31c6f9fe461df28c36061`
- Fixture：本轮新正式Core与原生Samba；合成附加箱已获真实UI同意且至少实际交付一封邮件
- 目标能力：`docker`、`postgresql`、`ssh`
- Oracle 来源：`api`、`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：原生AD事实、正式HTTP拒绝／恢复与只读PG订阅状态互证；结果和未执行范围仅记录在配对计划。
- 超时：`15m`
- 敏感数据：仅合成人员、秘密与邮箱投影；凭据只在0600私有配置或进程内存，不在日志／URL／报告输出读取token。

前置条件：

- 显式MAIL_ACCESS_INSTALLED_ROOT/PREFIX/DOCKER及附加箱MAIL_ACCESS_INSTALLED_MAILBOX，所有容器绑定本轮独立根
- 目录故障前有活动订阅，永久失权各阶段前必须重新经UI显式同意
- 仅合成ma_alice／ma_bob及本轮additional箱，禁止修改主箱或其他目录资源

执行步骤：

- 停止且恢复本轮Samba容器，读取API与订阅状态作对照
- 通过原生SamDB事务修改附加箱状态或箱及地址claims归属，等待撤销清理
- finally恢复原生AD状态，验证旧订阅不复活；不写SQL授权或投影

可观察断言：

- 真实目录故障时503且不永久撤销，恢复后相同版本订阅读原件200
- 真实箱失权403且持久撤销／清理，恢复后旧订阅仍403
- 应用凭据本身仍有效

反例与故障路径：

- 不得将暂时目录故障误判为永久失权
- 不得在箱恢复或归属回迁后复活旧订阅

清理：

- 归档去秘密源码／制品摘要和全部失败重试证据
- 仅停止并删除本轮Compose项目、专用网络、数据库、测试凭据和本机隧道；不执行全局prune

执行入口：

```bash
python3 test-env/scripts/server-mail-access-installed-content.py --phase directory-outage
python3 test-env/scripts/server-mail-access-installed-content.py --phase mailbox-disabled
python3 test-env/scripts/server-mail-access-installed-content.py --phase mailbox-retained
python3 test-env/scripts/server-mail-access-installed-content.py --phase mailbox-reassigned
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-access-installed-content.py --phase directory-outage
python3 test-env/scripts/server-mail-access-installed-content.py --phase mailbox-disabled
python3 test-env/scripts/server-mail-access-installed-content.py --phase mailbox-retained
python3 test-env/scripts/server-mail-access-installed-content.py --phase mailbox-reassigned
```

## `MAILACCESS-T-026` 真实普通登出和门户改密后保留长期邮件订阅

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-033`
- 需求复核摘要：`sha256:c2975359752c62975364436d0cbac67ac5bfbc2b16cf10e7e22497088008433c`
- 实现复核摘要：`sha256:ad3c93c88831553fb7671748e1c6ec2df1ee5122b028f916194712592b4ee10d`
- Fixture：本轮新正式Core、Casdoor、Mail与自助门户；本人附加箱已有显式活动订阅
- 目标能力：`docker`、`postgresql`、`browser`、`ssh`
- Oracle 来源：`ui`、`api`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：实际浏览器操作、目录写入saved、旧会话401和新登录相同订阅互证；不据此推定其他未测生命周期条件。
- 超时：`15m`
- 敏感数据：仅合成人员、秘密与邮箱投影；凭据只在0600私有配置或进程内存，不在日志／URL／报告输出读取token。

前置条件：

- MAIL_ACCESS_NATIVE_CONFIG为本轮0600合成用户输入，CA验证真实TLS
- MAIL_ACCESS_NATIVE_MAILBOX指定本轮已同意邮箱；改密成功即更新私有输入，秘密不入报告
- 记录本轮独立AD最小密码年龄；新建合成用户即时改密时临时设0，阶段结束恢复原值，不改其他目录策略

执行步骤：

- 通过真实Mail退出按钮结束会话，再以原密码登录核对同一订阅
- 经Mail提供的可信门户链接进入账号安全表单，实际自助改密
- 核对旧Mail会话401，新密码登录后订阅ID／版本／状态不变

可观察断言：

- 普通退出只结束会话，不撤销长期邮件同意
- 实际目录改密结束旧Mail会话，新登录不需要重新同意

反例与故障路径：

- 不能因普通退出或改密自动撤销长期订阅
- 旧登录会话不得在改密后继续有效

清理：

- 恢复本轮AD原最小密码年龄，改密成功后私有合成登录输入保留新密码至环境清理
- 归档去秘密源码／制品摘要和全部失败重试证据
- 仅停止并删除本轮Compose项目、专用网络、数据库、测试凭据和本机隧道；不执行全局prune

执行入口：

```bash
node test-env/playwright/mail-access-install-native.mjs --phase session-lifecycle
```

有效性验证入口：

```bash
node test-env/playwright/mail-access-install-native.mjs --phase session-lifecycle
```

## `MAILACCESS-T-027` 真实since/all历史、扫描中断／实时交接、分页与跨订阅业务幂等

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-028`、`MAILACCESS-R-047`、`MAILACCESS-R-048`、`MAILACCESS-R-049`、`MAILACCESS-R-050`、`MAILACCESS-R-052`、`MAILACCESS-R-053`、`MAILACCESS-R-054`、`MAILACCESS-R-070`
- 需求复核摘要：`sha256:2bea17921418f52fa2a852dfb9718ac877591f7e4aeb25d107876e4692c140c8`
- 实现复核摘要：`sha256:1989cf030adc0b8fc34e5b9819d0e9ccd868105dbdbad690666e109bc4e7e5af`
- Fixture：本轮正式Core／AD／DMS与真实记账；仅合成附加箱，既有早期21MiB消息与205封新历史；通过真实页面同意
- 目标能力：`docker`、`postgresql`、`ssh`
- Oracle 来源：`api`、`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：真实UI同意、独立原生GUID／Unix收件时间、实际进程死亡、PG持久事件及正式分页／记账材料互证；未执行阶段仍开放，不因catalog登记记通过。
- 超时：`20m`
- 敏感数据：仅合成人员、秘密与邮箱投影；凭据只在0600私有配置或进程内存，不在日志／URL／报告输出读取token。

前置条件：

- 无活动订阅时执行history-prepare，MAIL_ACCESS_INSTALLED_HISTORY指定since/all
- 先启动history-watch等待真实同意，再用configure-again及MAIL_ACCESS_NATIVE_HISTORY在真实UI选择；since起点读取prepared文件
- since浏览器passed报告上传为本轮browser-input/history-since-browser-finished.json后释放隔离PG事件插入锁；不写授权或投影
- 所有进程／锁／邮件仅在显式本轮root与独立Docker endpoint内

执行步骤：

- 原生Dovecot记录独立GUID／收件Unix时间并实际保存205封历史，保留已有业务材料计数
- 真实UI显式选择since，观察空窗口但backfill scanning；在已提交一批且扫描未完成时实际SIGKILL Mail
- Mail停止期间真实SMTP新收件，恢复后核对已提交message/event/sequence及旧分页游标保持
- 与原生全部GUID及收件时间独立比较实际事件集合，完整分页并核对记账均保存且旧材料不重复
- 显式撤销后重新同意all，验证早期消息ID保持及全部当前源覆盖

可观察断言：

- since排除真实早期源，all包含且保持原message_id；none的旧源不导入由既有新同意阶段互证
- 历史未完成与空窗口分别表示，SIGKILL前已提交ID／序号在恢复后不变
- 原生GUID／收件时间期望集合与事件／分页完全一致，无遗漏重复
- 真实消费者完整保存，跨订阅旧材料不重复

反例与故障路径：

- 不得越过尚未可靠提交的扫描进度
- 不得把空窗口当历史全部完成
- 不得将since范围外旧邮件交付或对all遗漏仍存在的源
- 重复历史与已保存材料不得重复生成业务副本

清理：

- finally释放本轮事件插入测试锁并恢复本轮Mail；不恢复已撤销同意
- 保留全部失败与重试后统一归档；仅最终删除本轮环境，不动其他容器

执行入口：

```bash
python3 test-env/scripts/server-mail-access-installed-content.py --phase history-prepare
python3 test-env/scripts/server-mail-access-installed-content.py --phase history-watch
node test-env/playwright/mail-access-install-native.mjs --phase configure-again
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-access-installed-content.py --phase history-prepare
python3 test-env/scripts/server-mail-access-installed-content.py --phase history-watch
node test-env/playwright/mail-access-install-native.mjs --phase configure-again
```

## `MAILACCESS-T-028` 完整文本／HTML实际签名接收及正式HTTP只读／身份／取件边界

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-006`、`MAILACCESS-R-007`、`MAILACCESS-R-014`、`MAILACCESS-R-024`、`MAILACCESS-R-037`、`MAILACCESS-R-038`、`MAILACCESS-R-052`、`MAILACCESS-R-064`
- 需求复核摘要：`sha256:f9239ab3fbf2bf643e3bbe6b01f387ef6acc5472709a15b245f7e08aeaa87d83`
- 实现复核摘要：`sha256:cb23184b7085aaae8abd388ff151932a64c977fa8247178cef754251c5240818`
- Fixture：本轮正式Core／原生AD／DMS和真实记账；仅显式隔离root、独立daemon与合成邮箱
- 目标能力：`docker`、`postgresql`、`ssh`
- Oracle 来源：`api`、`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：正式HTTP／真实接收事务、独立原生GUID与完整原文摘要、PG及记账材料互证；结果归配套计划，登记用例不等于通过。
- 超时：`30m`
- 敏感数据：仅合成人员、秘密与邮箱投影；凭据只在0600私有配置或进程内存，不在日志／URL／报告输出读取token。

前置条件：

- 已取得本轮隔离环境授权，不操作其他容器
- 真实页面创建活动正文订阅，显式MAIL_ACCESS_INSTALLED_ROOT／PREFIX／DOCKER／MAILBOX，秘密保留在私有配置

执行步骤：

- 原生保存含中文／金额／引号的multipart/alternative合成邮件
- 用短期测试观察表记录实际记账接收事务的body，防止后续分页通知覆盖观察结果；不写身份／授权／投递
- 核对签名ACK、完整文本和HTML、完整原文摘要、未读不变
- 对正式端点执行写方法、猜事件、跨箱事件、错应用／密钥、浏览器头、owner／mailbox查询替换及运行期登记负例

可观察断言：

- HTTP正文、实际接收事务与独立预期文本／HTML逐字相同
- 完整原文与真实源大小／SHA-256一致且未读不变
- 四个写方法均拒绝，猜测／跨箱事件403，身份和参数替换拒绝
- 应用凭据不得代替用户同意或安装操作

反例与故障路径：

- 分页通知覆盖记录不能误报正文推送不完整
- 不得把404／403等拒绝当作内容成功
- 观察器必须匹配真实表的text标识列；不得因测试对象权限错误误归产品缺陷

清理：

- finally移除本轮测试观察对象／恢复本轮服务；保留失败与成功证据
- 最终只删除本轮隔离资源，不操作其他daemon或容器

执行入口：

```bash
python3 test-env/scripts/server-mail-access-installed-content.py --phase html-boundaries
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-access-installed-content.py --phase html-boundaries
```

## `MAILACCESS-T-029` 正式Core全量冷备恢复的稳定身份／内容／授权／撤销与业务副本

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-019`、`MAILACCESS-R-023`、`MAILACCESS-R-029`、`MAILACCESS-R-047`、`MAILACCESS-R-054`
- 需求复核摘要：`sha256:1013b1cf6cac3f7c7156852f10d08001afd6709d6748e9aefd2717e2ee5e802a`
- 实现复核摘要：`sha256:386f0201ce0aac866b9f7b03e45bbf05715aaa4c38500e5aff8e4a4cf8ac0579`
- Fixture：本轮正式Core／原生AD／DMS和真实记账；仅显式隔离root、独立daemon与合成邮箱
- 目标能力：`docker`、`postgresql`、`ssh`
- Oracle 来源：`api`、`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：正式HTTP／真实接收事务、独立原生GUID与完整原文摘要、PG及记账材料互证；结果归配套计划，登记用例不等于通过。
- 超时：`30m`
- 敏感数据：仅合成人员、秘密与邮箱投影；凭据只在0600私有配置或进程内存，不在日志／URL／报告输出读取token。

前置条件：

- 已取得本轮隔离环境授权，不操作其他容器
- 真实页面创建活动正文订阅，显式MAIL_ACCESS_INSTALLED_ROOT／PREFIX／DOCKER／MAILBOX，秘密保留在私有配置
- MAIL_ACCESS_COLD_ATTEMPT可选短标签区分重试，禁止覆盖既有快照基线／执行记录
- 正式Core重建测试入口网络时，只在本轮netns按实际地址适配原有精确fixture规则并留证

执行步骤：

- 冻结provider／应用／全部订阅与撤销记录、全量message/event/sequence映射、原生GUID、记账材料及签名公钥
- 正式Core stop、snapshot create --include-userdata并verify；仅本轮workspace
- 重新启动，实际SMTP新收件并保存业务副本，写入快照之后的合成userdata探针
- 正式stop／snapshot restore --restore-userdata／start；逐段比对冻结状态和21MiB原文摘要

可观察断言：

- 所有冻结身份／映射／授权／材料均精确保持
- 快照后真实邮件、事件、业务副本与userdata探针确实回退
- 备份内既有撤销记录恢复后仍403；活动订阅保持原ID／版本
- 正式Core退出、完整coverage及独立verify均成功；11项服务恢复healthy

反例与故障路径：

- 不能只以创建／恢复命令退出0声称数据已恢复
- 不得拿单元测试或单个Maildir复制替代完整Core恢复
- 仅比对快照内既有撤销；没有假定早于撤销的旧快照具备快照外撤销历史

清理：

- finally移除本轮测试观察对象／恢复本轮服务；保留失败与成功证据
- 最终只删除本轮隔离资源，不操作其他daemon或容器

执行入口：

```bash
python3 test-env/scripts/server-mail-access-cold-restore.py "$MAIL_ACCESS_COLD_SCRIPT_SHA256"
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-access-cold-restore.py "$MAIL_ACCESS_COLD_SCRIPT_SHA256"
```

## `MAILACCESS-T-030` 真实浏览器持久存储／输入／响应和隔离服务日志凭据边界

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-012`、`MAILACCESS-R-065`
- 需求复核摘要：`sha256:392e69736cb76615cd5b9734b76272859838b87df981853ac05d9b8ff119593c`
- 实现复核摘要：`sha256:bc79bdd5014f46314b5a8642b3e45c0c3ca6c2a43d048c1b22863eab329c1ad4`
- Fixture：本轮正式Core／原生AD／DMS和真实记账；仅显式隔离root、独立daemon与合成邮箱
- 目标能力：`docker`、`postgresql`、`ssh`
- Oracle 来源：`api`、`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：实际浏览器与本轮服务日志的有限范围实测，输出类别／数量／布尔结论，不将其泛化为所有未来日志无泄漏。
- 超时：`30m`
- 敏感数据：仅合成人员、秘密与邮箱投影；凭据只在0600私有配置或进程内存，不在日志／URL／报告输出读取token。

前置条件：

- 已取得本轮隔离环境授权，不操作其他容器
- 真实页面创建活动正文订阅，显式MAIL_ACCESS_INSTALLED_ROOT／PREFIX／DOCKER／MAILBOX，秘密保留在私有配置

执行步骤：

- 通过实际IAM登录记账、Mail与Webmail并完成真实邮箱交接
- 检查localStorage／sessionStorage／既有IndexedDB、表单值、浏览器请求URL／输入和JSON／HTML响应，仅返回匹配布尔值
- 对仅本轮11服务stdout／stderr、DMS挂载日志和公开结果JSON检查应用／协议凭据格式及实际私有配置中的秘密
- 同时检测URL编码和base64编码；不输出匹配原文或私有日志

可观察断言：

- 三类真实页面存储／输入／请求／检查响应均不含Mail应用／协议凭据
- 本轮服务日志及公开证据无实际应用／内部服务秘密或合成人员密码
- 实际私有配置只在内存用于比对，不将其或匹配值写入报告

反例与故障路径：

- Core私有安装ABI输出可能包含受控凭据交付，必须明确排除并保留root-only边界，不冒充去秘密日志
- 不得只检查固定前缀而遗漏base64或URL编码
- 不得读取其他容器或把匹配原文写入终端／公开报告

清理：

- finally移除本轮测试观察对象／恢复本轮服务；保留失败与成功证据
- 最终只删除本轮隔离资源，不操作其他daemon或容器

执行入口：

```bash
python3 test-env/scripts/server-mail-access-secret-audit.py
node test-env/playwright/mail-access-install-native.mjs --phase credential-boundary
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-access-secret-audit.py
node test-env/playwright/mail-access-install-native.mjs --phase credential-boundary
```

## `MAILACCESS-T-031` 正式私有Provider操作的同实例幂等／冒实例和目的地变更拒绝

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-004`、`MAILACCESS-R-062`、`MAILACCESS-R-064`
- 需求复核摘要：`sha256:7252c042971343af7a8b576f89fd1a22afaa022ab9ea752f22321851f8ba822c`
- 实现复核摘要：`sha256:edd09ce74d4eb8c052bf0f0aee91849396f9363d2a7a1b66393d728c6c4c4108`
- Fixture：本轮正式Core／原生AD／DMS和真实记账；仅显式隔离root、独立daemon与合成邮箱
- 目标能力：`docker`、`postgresql`、`ssh`
- Oracle 来源：`api`、`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：实际正式Mail镜像的私有安装入口与现有声明／凭据，不以存储单元调用代替真实操作；只检查退出和元数据，不输出秘密。
- 超时：`30m`
- 敏感数据：仅合成人员、秘密与邮箱投影；凭据只在0600私有配置或进程内存，不在日志／URL／报告输出读取token。

前置条件：

- 已取得本轮隔离环境授权，不操作其他容器
- 真实页面创建活动正文订阅，显式MAIL_ACCESS_INSTALLED_ROOT／PREFIX／DOCKER／MAILBOX，秘密保留在私有配置

执行步骤：

- 从本轮真实安装绑定读取应用ID／凭据及可信声明，只在内存与0600临时env文件中使用
- 执行真实运行镜像mail-access-provider inspect／两次ensure，核对复用同一登记
- 对ensure／inspect／revoke替换密钥，对inspect／revoke替换实例ID；对ensure替换实例名／身份域／固定目的地／固定回跳及未知owner字段
- 逐字核对应用声明／登记数量及全部订阅ID／版本／许可未变，最后删除临时env文件

可观察断言：

- 真实实例inspect与重复ensure通过且created=false，复用原ID
- 冒实例或声明替换全部失败，未新建或撤销任何应用／订阅
- 运行期HTTP登记拒绝由T-028互证；真实安装私有操作也必须校验凭据与固定声明

反例与故障路径：

- 不得通过其他实例ID或错密钥变更现有登记
- 不得用重复ensure悄悄改变Webhook或固定回跳地址
- 不把未实现的managed rotate当作已通过；轮换仍由独立用例验收

清理：

- finally移除本轮测试观察对象／恢复本轮服务；保留失败与成功证据
- 最终只删除本轮隔离资源，不操作其他daemon或容器

执行入口：

```bash
python3 test-env/scripts/server-mail-access-installed-content.py --phase installation-boundaries
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-access-installed-content.py --phase installation-boundaries
```

## `MAILACCESS-T-032` 正式接收端签名／目标／时效／全字段身份拒绝与未读ACK重试幂等

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-036`、`MAILACCESS-R-039`、`MAILACCESS-R-049`、`MAILACCESS-R-055`、`MAILACCESS-R-056`、`MAILACCESS-R-061`
- 需求复核摘要：`sha256:fcdc06f81e0ab1e219f9615efa6a8ff64e547c07aa7ec3b3b6a9d5cc17f012c3`
- 实现复核摘要：`sha256:75af5adb6578abbaa762d65ee5bbaa2239af08691f3c040dd22e80e17dbd2baa`
- Fixture：本轮正式Core／原生AD／DMS和真实记账；仅显式隔离root、独立daemon与合成邮箱
- 目标能力：`docker`、`postgresql`、`ssh`
- Oracle 来源：`api`、`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：本轮正式安装服务／真实接收事务与独立状态比对，保留修复前反例和成功重验；不因catalog登记写为通过。
- 超时：`30m`
- 敏感数据：仅合成人员、秘密与邮箱投影；凭据只在0600私有配置或进程内存，不在日志／URL／报告输出读取token。

前置条件：

- 已取得本轮隔离环境授权，不操作其他容器
- 真实页面创建活动正文订阅，显式MAIL_ACCESS_INSTALLED_ROOT／PREFIX／DOCKER／MAILBOX，秘密保留在私有配置

执行步骤：

- 在本轮root-only私有目录短期使用现有签名种子，OpenSSL Ed25519生成与正式协议逐字一致的签名字节；不输出密钥
- 真实HTTPS向正式记账接收端投递同一合法事件及重复attempt，验证202与材料不重复
- 观察接收事务提交后不读取ACK而关闭连接，再真实重试
- 用有效签名分别替换身份全字段、版本、序号、目标和时间；另测正文篡改及未知公钥

可观察断言：

- 有效当前事件及窗内重复请求幂等接收，完整业务材料始终一份
- 已提交接收记录在ACK未读取后仍存在，重试不重复写材料
- 过期／过早／错目标／正文篡改／未知key／无效attempt拒绝
- 具有有效签名的跨Provider／应用／订阅／域／人员／邮箱／邮件／事件／版本／序号以及不兼容协议均拒绝

反例与故障路径：

- 有效时间窗内的重复ACK不等于重复业务副本；不得凭重复HTTP成功判失败
- 不得使用无效签名来冒充已测通过签名后的身份核对
- 私有种子和临时DER私钥不得进入公开报告，finally精确删除临时密钥／签名字节文件

清理：

- finally移除本轮测试观察对象／恢复本轮服务；保留失败与成功证据
- 最终只删除本轮隔离资源，不操作其他daemon或容器

执行入口：

```bash
python3 test-env/scripts/server-mail-access-installed-content.py --phase signed-receiver-boundaries
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-access-installed-content.py --phase signed-receiver-boundaries
```

## `MAILACCESS-T-033` 真实DMS暂态回读丧失后保留长期同意且未确认期间拒绝访问

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-028`、`MAILACCESS-R-029`、`MAILACCESS-R-033`、`MAILACCESS-R-047`
- 需求复核摘要：`sha256:ecb19890eb876f5b48601caedbbc8866891b06cacc28cc91462f9ccafc7257bb`
- 实现复核摘要：`sha256:6d472de43ac9024e0635bbfb3b6d11d9670b69d95f2a0006c0b6d78cc8f2d3c7`
- Fixture：本轮正式Core／原生AD／DMS和真实记账；仅显式隔离root、独立daemon与合成邮箱
- 目标能力：`docker`、`postgresql`、`ssh`
- Oracle 来源：`api`、`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：本轮正式安装服务／真实接收事务与独立状态比对，保留修复前反例和成功重验；不因catalog登记写为通过。
- 超时：`30m`
- 敏感数据：仅合成人员、秘密与邮箱投影；凭据只在0600私有配置或进程内存，不在日志／URL／报告输出读取token。

前置条件：

- 已取得本轮隔离环境授权，不操作其他容器
- 真实页面创建活动正文订阅，显式MAIL_ACCESS_INSTALLED_ROOT／PREFIX／DOCKER／MAILBOX，秘密保留在私有配置

执行步骤：

- 真实UI明示同意并准备实际已交付原件；先保存原订阅ID／版本
- 仅停止本轮DMS，等投影失去确认；取件拒绝而订阅未永久撤销
- finally启动本轮DMS；重新确认后原事件取件200，同订阅ID／版本保持
- 真实PG验证旧协议epoch／连接撤下任务、未确认取件拒绝、重复暂停不增加epoch及重新确认后沿用同意
- 用仅本轮PG领取调度锁暂缓真实待取原文任务，实际SMTP投递并等待正式消费者持久接收；不插入回执或同意
- DMS未就绪时取件必须503，释放调度锁后消费状态须retry；恢复DMS后无需新同意或人工重试即完整保存

可观察断言：

- 修复前纯协调器与真实场景反例保留，不能把DMS临时故障记成目录停用
- 暂停就绪时仍拒绝访问，协议撤下持久可恢复
- 重新确认后同意保持，但旧协议凭据不复活
- 真实权威归属变更反例继续永久撤销，不能以暂态修复放宽失权
- 已持久接收但未取原件在暂态503后保持retry，不能变成永久blocked
- 恢复后同一订阅／事件自动保存完整原件且摘要与真实入箱一致

反例与故障路径：

- 不能仅保留同意却继续以未经确认的投影取件
- 不能用SQL清除revoked_at来达到恢复效果
- 不得修改其他容器或数据库

清理：

- finally移除本轮测试观察对象／恢复本轮服务；保留失败与成功证据
- 最终只删除本轮隔离资源，不操作其他daemon或容器
- finally释放精确PG调度锁并移除本轮trigger/schema，启动被本轮停止的Book和DMS

执行入口：

```bash
python3 test-env/scripts/server-mail-access-installed-content.py --phase dms-outage
python3 test-env/scripts/server-mail-access-installed-content.py --phase dms-pending-recovery
go test ./modules/mail/service -run TestDMSReadbackLossWithdrawsReadinessWithoutRevokingConsent
go test ./modules/mail/store -run TestPostgreSQLProjectionReadinessLossPreservesSubscription
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-access-installed-content.py --phase dms-outage
go test ./modules/mail/service -run TestDMSReadbackLossWithdrawsReadinessWithoutRevokingConsent
go test ./modules/mail/store -run TestPostgreSQLProjectionReadinessLossPreservesSubscription
```

## `MAILACCESS-T-034` 第二应用真实授权隔离、凭据轮换及HTTPS投递边界

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-005`、`MAILACCESS-R-007`、`MAILACCESS-R-013`、`MAILACCESS-R-022`、`MAILACCESS-R-038`、`MAILACCESS-R-039`、`MAILACCESS-R-064`、`MAILACCESS-R-066`、`MAILACCESS-R-067`
- 需求复核摘要：`sha256:4376e1b944f781c7142db5bf997f5a6606536ade61239e99ee28893a2e330539`
- 实现复核摘要：`sha256:92f5b96b08e74de994daa9fa1da0c63348fb11518929a2a8524d4f78e8724d8a`
- Fixture：本轮独立Core／AD／DMS，真实记账及仅本轮netns内的第二个合成通知接收器
- 目标能力：`docker`、`postgresql`、`ssh`
- Oracle 来源：`api`、`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：正式发送器、实际SMTP、原生页面同意、独立TLS目标对照及持久事件状态；登记不等于通过。
- 超时：`30m`
- 敏感数据：仅合成人员、秘密与邮箱投影；凭据只在0600私有配置或进程内存，不在日志／URL／报告输出读取token。

前置条件：

- 仅已授权的本轮隔离资源，实际Mail正式候选及原生用户
- 第二应用由可信安装CLI登记，初始无订阅；真实IAM页面同意后测试

执行步骤：

- 原生用户通过真实Mail页面给第二应用显式授权，回跳校验nonce及当前订阅
- 实际SMTP入箱，以坏证书阻止投递、重定向目标实际可达但不转发
- 可信CLI轮换应用秘密，验证旧凭据失效、权限不变及签名轮换宽限
- 接收器持久化后主动丢弃ACK，发送器同事件重试且仅一个持久回执
- 验证通知无主题正文，原文可取而未授权分页／正文及跨应用取件拒绝
- 两箱分别显式授权，注销第二应用终止所有订阅且不影响原记账应用

可观察断言：

- 安装不授权，跨应用和未授接口拒绝
- 只有真实页面同意建立订阅；既有应用订阅不变
- 坏证书不产生HTTP投递、307不跟随且目标正向对照可达
- 凭据轮换不改变同意，旧凭据403，新凭据完整原文hash正确
- 持久回执早于丢弃ACK，同一事件重试不重复
- 注销终止第二应用全部订阅且不复活

反例与故障路径：

- 不以伪造签名替代实际发送器重试
- 不通过SQL写入同意或事件
- 不关闭证书验证或触碰其他容器

清理：

- 停止仅本轮接收器进程并清除私有测试配置
- 保留各次失败及通过证据，最终只清理本轮资源

执行入口：

```bash
python3 test-env/scripts/server-mail-access-secondary-app.py --phase prepare
node test-env/playwright/mail-access-install-native.mjs --phase secondary-configure
python3 test-env/scripts/server-mail-access-secondary-app.py --phase tls
python3 test-env/scripts/server-mail-access-secondary-app.py --phase redirect
python3 test-env/scripts/server-mail-access-secondary-app.py --phase rotate
python3 test-env/scripts/server-mail-access-secondary-app.py --phase ack
python3 test-env/scripts/server-mail-access-secondary-app.py --phase verify
python3 test-env/scripts/server-mail-access-secondary-app.py --phase revoke
python3 test-env/scripts/server-mail-access-secondary-app.py --phase signing-grace
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-access-secondary-app.py --phase tls
python3 test-env/scripts/server-mail-access-secondary-app.py --phase ack
```

## `MAILACCESS-T-035` 原生多别名筛选与真实排队订阅收窄

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-009`、`MAILACCESS-R-034`、`MAILACCESS-R-035`、`MAILACCESS-R-041`、`MAILACCESS-R-053`、`MAILACCESS-R-057`、`MAILACCESS-R-070`
- 需求复核摘要：`sha256:1a36e8c67c9d71a51a4f20846fd593d808ecf9c0ab68609bb35bf401b1980176`
- 实现复核摘要：`sha256:63401aba16a9ea00d2c4b8d9d35ffb6f344d8abf4fea30dfc31884c216963bf8`
- Fixture：本轮独立Core／原生AD／DMS／真实Mail与记账；用户页面新增别名；现有受认证入箱API触发真实SMTP／Milter／LMTP私有最终证明
- 目标能力：`docker`、`postgresql`、`ssh`
- Oracle 来源：`api`、`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：实际SMTP信封／原生证明与真实UI收窄，独立业务材料和分页对照；待执行不代表通过。
- 超时：`30m`
- 敏感数据：仅合成人员、秘密与邮箱投影；凭据只在0600私有配置或进程内存，不在日志／URL／报告输出读取token。

前置条件：

- 本轮隔离环境正式候选、实际活动正文订阅和原生邮箱
- 真实IAM用户通过Mail管理页创建两个别名，不写SQL同意

执行步骤：

- 真实Mail管理页面创建别名A及B，等待原生路由就绪
- 仅暂停本轮记账接收器，调用现有认证入箱API并经实际SMTP过滤链形成可信别名B未ACK事件，保存旧分页游标
- 真实用户编辑原订阅仅允许别名A；恢复接收器，原排队B取件403且旧游标409
- 用与可信投递地址相反的To/Cc分别经认证入箱链投递A和B，验证完整原文和地址事实
- 普通SMTP无私有地址证明须保持unknown和可见gap；不得按头部推断授权
- 检查原B未写业务材料，A实际保存，分页仅列当前范围

可观察断言：

- 别名由原生目录生效且同箱独立地址
- 排队旧许可在用户收窄后不可投递或取件，旧游标要求显式重启
- To/Cc伪造不影响实际地址授权，A/B正反对照准确
- 其他应用及订阅的同意版本与配置不变

反例与故障路径：

- 不得以邮件头推断投递地址
- 不得用SQL写同意或制造已接收回执
- 不得改变其他容器

清理：

- finally恢复本轮被暂停的记账接收器
- 只清理本轮别名及隔离资源，保留失败证据

执行入口：

```bash
node test-env/playwright/mail-access-install-native.mjs --phase alias-setup
python3 test-env/scripts/server-mail-access-alias-narrow.py --phase prepare
node test-env/playwright/mail-access-install-native.mjs --phase alias-narrow
python3 test-env/scripts/server-mail-access-alias-narrow.py --phase verify
node test-env/playwright/mail-access-install-native.mjs --phase alias-broaden
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-access-alias-narrow.py --phase verify
```

## `MAILACCESS-T-036` 正式原生账号停用、真实在途取消与故障清理恢复

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-017`、`MAILACCESS-R-018`、`MAILACCESS-R-019`、`MAILACCESS-R-020`、`MAILACCESS-R-056`、`MAILACCESS-R-068`
- 需求复核摘要：`sha256:1a6915b8d19165421bef608ed8729e639d63bde91100a5eeec75d3262fe11707`
- 实现复核摘要：`sha256:b265ad3034dd67809491976d379bc7e8b402fa8f21b426cd074ef9d89c7803d3`
- Fixture：本轮正式Core／AD／DMS／Mail／Book，明确合成ma_alice及现有真实同意
- 目标能力：`docker`、`postgresql`、`ssh`
- Oracle 来源：`api`、`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：正式安装服务、原生账号状态、实际HTTPS在途响应及真实数据库故障；未执行不代表通过。
- 超时：`30m`
- 敏感数据：仅合成人员、秘密与邮箱投影；凭据只在0600私有配置或进程内存，不在日志／URL／报告输出读取token。

前置条件：

- 本轮完整可信别名和真实UI同意已通过，A范围内有有效订阅
- 仅本轮daemon和合成账号，原userAccountControl按0600记录并在finally精确恢复

执行步骤：

- 暂停本轮Book及Mail扫描，通过认证入箱链投递21MiB合成原文并等待最终存储；恢复Mail真实生成事件
- 以当前应用凭据正向核验原文大小／SHA，开启真实HTTPS原文响应读1KiB后维持在途
- 仅对本轮订阅安装测试清理完成SQL故障，真实SamDB停用ma_alice；后续取件403、订阅持久撤销但清理pending
- 实际HTTPS响应由对端结束且未交付完整原件，本地超时不计取消成功
- 重启本轮Mail确认pending和撤权仍保持；删除精确故障对象后自动清理完成
- 恢复Book，核对停用用户及其他用户均无新增业务写入；恢复原账号标志，旧订阅不能复活

可观察断言：

- 当前真实AD账号停用立即拒绝内容并永久撤销相关同意
- 实际在途原件终止，不能以客户端本地超时冒充取消
- SQL清理故障保持pending，重启不丢失；恢复依赖后自动complete
- 消费者没有为失效用户或其他人员写入新材料
- 原账号标志精确恢复而旧同意不复活；应用登记保持有效

反例与故障路径：

- 不得写SQL同意或伪造事件／回执
- 不得修改其他账号、组策略、容器或数据库
- 不得将本地读取超时当作服务端取消

清理：

- finally删除精确本轮trigger/schema并恢复原账号flags
- finally恢复仅本轮Mail／Book服务，保留各次失败和私有诊断

执行入口：

```bash
python3 test-env/scripts/server-mail-access-person-disabled.py --phase person-disabled
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-access-person-disabled.py --phase person-disabled
```

## `MAILACCESS-T-037` 真实配置页切换语言保留未保存的授权目标和范围

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-009`、`MAILACCESS-R-034`、`MAILACCESS-R-044`、`MAILACCESS-R-050`
- 需求复核摘要：`sha256:ed414ef9ea0343092440700f842669bdee763d809478e00a4dccd05045be15f4`
- 实现复核摘要：`sha256:ecbae7fb9caf2d5e6cfce46e3f8291bad46f178103eb9225b4c034d1fdecd784`
- Fixture：本轮正式Mail／Book及真实原生IAM用户，Book实际配置跳转；不保存测试草稿
- 目标能力：`docker`、`postgresql`、`ssh`
- Oracle 来源：`api`、`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：旧候选实际页面复现与正式UI修复后的同字段对照；fixture预检查失败不算产品反例。
- 超时：`10m`
- 敏感数据：仅合成人员、秘密与邮箱投影；凭据只在0600私有配置或进程内存，不在日志／URL／报告输出读取token。

前置条件：

- 已有可信A/B别名和原生附加箱，真实用户可以进入Book及Mail
- 显式本轮私有测试输入及MAIL_ACCESS_NATIVE_MAILBOX

执行步骤：

- 真实Book页面生成一次性链接并进入Mail
- 选择附加箱、A地址条件、接口模式及since历史起点，保存草稿字段快照
- 切换简体中文及英文，逐项对照应用、邮箱、条件、模式、接口、历史策略及起点
- 关闭浏览器而不保存订阅；保留旧候选失败及修复后通过记录

可观察断言：

- 切换语言不能把目标改为默认主箱或重置条件／权限／历史
- 页面显示语言改变，实际待保存范围逐项一致
- 测试不创建新同意或导入历史

反例与故障路径：

- 旧候选应能复现重置，不能靠测试重新选择目标掩盖产品问题
- 不得修改其他容器

清理：

- 关闭本轮浏览器上下文，未保存的一次性链接自然到期

执行入口：

```bash
node test-env/playwright/mail-access-install-native.mjs --phase language-draft
```

有效性验证入口：

```bash
node test-env/playwright/mail-access-install-native.mjs --phase language-draft
```

## `MAILACCESS-T-038` 正式Webmail正常收发与应用访问撤销独立

- 级别：`e2e`
- 覆盖需求：`MAILACCESS-R-011`、`MAILACCESS-R-015`、`MAILACCESS-R-021`
- 需求复核摘要：`sha256:e8d1f8484c1e056f7e1010a2d6fc5504ad79090f9fd5960aa012af6261c510d1`
- 实现复核摘要：`sha256:9c5dd599c71de8fd7ae9e424eef3b17e4f9462c69d871104dc63564c31b99309`
- Fixture：本轮正式Core原生合成账号和Roundcube，固定本地自发自收，不联系实际人员或外部邮箱
- 目标能力：`docker`、`postgresql`、`ssh`
- Oracle 来源：`api`、`database`、`error-contract`
- 有效性证明：`manual`
- 人工复核理由：真实正常客户端自发自收及最终独立登录，发送与独立收取为正向协议对照；表单观察或应用凭据拒绝不能替代实际收发。
- 超时：`15m`
- 敏感数据：仅合成人员、秘密与邮箱投影；凭据只在0600私有配置或进程内存，不在日志／URL／报告输出读取token。

前置条件：

- 本轮最终候选和正常目录／DMS就绪
- 仅合成ma_bob本地地址及ma_alice恢复后的正常Webmail

执行步骤：

- 真实原生IAM登录并进入Bob正常Webmail
- 观察实际写信表单，填写唯一合成主题和正文，发送给Bob自己
- 从正常收件箱独立检索该主题并打开正文确认实际投递
- 在全部旧Mail Access订阅撤销后，Alice正常Webmail仍能新登录

可观察断言：

- 正常IMAP读取和SMTP发送仍由独立用户协议凭据完成
- 本地真实邮件收到且主题／正文一致
- Mail Access旧许可不复活，正常Webmail独立可用

反例与故障路径：

- 表单观察不算发送或接收通过
- 不得发送到外部或实际人员邮箱
- 不得记录实际协议token或登录秘密

清理：

- 关闭本轮浏览器会话，合成邮件随本轮数据根最终清理

执行入口：

```bash
node test-env/playwright/mail-access-install-native.mjs --phase webmail-send
node test-env/playwright/mail-access-install-native.mjs --phase webmail
```
