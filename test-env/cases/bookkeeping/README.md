<!-- Generated from cases.yml by cmd/gen-test-case-docs. DO NOT EDIT. -->

# 记账工具模型、身份与原件存储

> 需求来源：[`bookkeeping.md`](../../../modules/bookkeeping/dev-docs/requirements/bookkeeping.md)
>
> 实施计划：[`bookkeeping.md`](../../../modules/bookkeeping/dev-docs/plans/bookkeeping.md)
> 本文由同目录 `cases.yml` 生成；修改用例后运行 `go run ./cmd/gen-test-case-docs`。

## 覆盖总览

| 用例 ID | 级别 | 需求 ID | 实现 |
| --- | --- | --- | --- |
| `BOOK-T-001` | unit | `BOOK-R-018`、`BOOK-R-019`、`BOOK-R-020`、`BOOK-R-021`、`BOOK-R-022`、`BOOK-R-073` | modules/bookkeeping/ledger/model_test.go |
| `BOOK-T-002` | unit | `BOOK-R-023` | modules/bookkeeping/ledger/model_test.go |
| `BOOK-T-003` | contract | `BOOK-R-076` | modules/bookkeeping/ledger/store_test.go<br>test-env/scripts/bookkeeping-postgres-test.sh |
| `BOOK-T-004` | e2e | `BOOK-R-003`、`BOOK-R-004` | modules/bookkeeping/service/live_test.go<br>test-env/scripts/bookkeeping-iam-test.sh |
| `BOOK-T-005` | contract | `BOOK-R-081`、`BOOK-R-082` | modules/bookkeeping/ledger/originals_test.go |
| `BOOK-T-006` | unit | `BOOK-R-011`、`BOOK-R-012`、`BOOK-R-081` | modules/bookkeeping/service/materials_test.go |
| `BOOK-T-007` | e2e | `BOOK-R-009`、`BOOK-R-011`、`BOOK-R-012`、`BOOK-R-016`、`BOOK-R-081`、`BOOK-R-082` | modules/bookkeeping/service/live_test.go<br>modules/bookkeeping/service/materials_live_test.go<br>modules/bookkeeping/service/materials_test.go<br>test-env/scripts/bookkeeping-originals-test.sh |
| `BOOK-T-008` | contract | `BOOK-R-076` | modules/bookkeeping/ledger/mail_test.go<br>modules/bookkeeping/service/mail_test.go |

## `BOOK-T-001` 五类来源、多次收付、多证据及精确金额

- 级别：`unit`
- 覆盖需求：`BOOK-R-018`、`BOOK-R-019`、`BOOK-R-020`、`BOOK-R-021`、`BOOK-R-022`、`BOOK-R-073`
- 需求复核摘要：`sha256:f23df86af49c9740416442c7d944e4a5a794b975f002d3543b0dc4ac5a837568`
- 实现复核摘要：`sha256:90f573ab6a78e2a5ba65e57e8e84b1116d7875997d036422124b42f2a91140da`
- Fixture：纯合成交易与凭证元数据，不包含真实邮箱或银行格式样本
- 目标能力：`go`
- Oracle 来源：`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：测试显式构造无币种、错误引用或字段类型等非法输入；PostgreSQL 用例另核对回滚、越权与版本竞争
- 超时：`2m`
- 敏感数据：只使用合成数据；数据库连接信息从私有配置读取，不输出 DSN 或凭据

前置条件：

- 使用仓库 Go 版本；真实 PostgreSQL 用例另需 BOOKKEEPING_TEST_CONFIG 的专用测试数据库

执行步骤：

- 执行指定测试并读取返回模型或数据库回读结果
- 执行所列反例，确认拒绝且原数据不变

可观察断言：

- 五类初始来源均容纳多证据和附件；多次付款与退款独立表达
- 五类业务可表达；JSON 往返保留超过浮点安全范围的金额和币种

反例与故障路径：

- 缺币种、非法日期、未知来源、重复 ID、未知资金引用或错误金额类型必须拒绝

清理：

- 纯模型无外部状态；数据库测试仅删除本轮随机 schema

执行入口：

```bash
go test ./modules/bookkeeping/ledger -run TestModel -count=1
```

有效性验证入口：

```bash
go test ./modules/bookkeeping/ledger -run TestModel -count=1
```

## `BOOK-T-002` 来源分类与邮箱或上传取得途径分离

- 级别：`unit`
- 覆盖需求：`BOOK-R-023`
- 需求复核摘要：`sha256:d8187ea67e39d55aa4860cfa18cb989b547b592f06451f767d92bf0ea3daa0a1`
- 实现复核摘要：`sha256:a79a7150182a4e15151bc9032bce58c74ba8b2f49dc634879bea7d849f3f9165`
- Fixture：纯合成交易与凭证元数据，不包含真实邮箱或银行格式样本
- 目标能力：`go`
- Oracle 来源：`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：测试显式构造无币种、错误引用或字段类型等非法输入；PostgreSQL 用例另核对回滚、越权与版本竞争
- 超时：`2m`
- 敏感数据：只使用合成数据；数据库连接信息从私有配置读取，不输出 DSN 或凭据

前置条件：

- 使用仓库 Go 版本；真实 PostgreSQL 用例另需 BOOKKEEPING_TEST_CONFIG 的专用测试数据库

执行步骤：

- 执行指定测试并读取返回模型或数据库回读结果
- 执行所列反例，确认拒绝且原数据不变

可观察断言：

- 购物邮箱的材料仍能作为银行卡来源证据
- 上传材料保留用户上传标记，不冒用邮箱别名

反例与故障路径：

- 邮箱缺失 mailbox ID 拒绝
- 上传材料携带邮箱标记拒绝

清理：

- 纯模型无外部状态；数据库测试仅删除本轮随机 schema

执行入口：

```bash
go test ./modules/bookkeeping/ledger -run TestSourceOriginSeparateFromCategory -count=1
```

有效性验证入口：

```bash
go test ./modules/bookkeeping/ledger -run TestSourceOriginSeparateFromCategory -count=1
```

## `BOOK-T-003` 真实 PostgreSQL 结构化字段、所有者约束与原子存储

- 级别：`contract`
- 覆盖需求：`BOOK-R-076`
- 需求复核摘要：`sha256:76995ff041b1900efc4355b4757dbdfe92e07dd9fbf52ffcae461d78eb960bbf`
- 实现复核摘要：`sha256:baf7b6018facf4d456f7b2344086637012bae2b44c4142f404e92d580dba8bfd`
- Fixture：显式配置的 bookkeeping_test_* PostgreSQL 数据库；每轮独立随机 schema，身份为合成 OIDC 验证结果，不能代替真实 IAM e2e
- 目标能力：`go`、`postgresql`
- Oracle 来源：`database`、`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：测试显式构造无币种、错误引用或字段类型等非法输入；PostgreSQL 用例另核对回滚、越权与版本竞争
- 超时：`2m`
- 敏感数据：只使用合成数据；数据库连接信息从私有配置读取，不输出 DSN 或凭据

前置条件：

- 使用仓库 Go 版本；真实 PostgreSQL 用例另需 BOOKKEEPING_TEST_CONFIG 的专用测试数据库

执行步骤：

- 执行指定测试并读取返回模型或数据库回读结果
- 执行所列反例，确认拒绝且原数据不变

可观察断言：

- 结构化分类字段及条目值写入后可按类型回读
- 跨账本引用拒绝，失败事务保留原版本与完整证据
- 两个并发写入仅一个版本成功；会话撤销、过期与迁移漂移均可观察

反例与故障路径：

- 跨用户读写、无效材料引用、旧版本写入、登录流程重放、退出重放及迁移摘要漂移

清理：

- 纯模型无外部状态；数据库测试仅删除本轮随机 schema

执行入口：

```bash
bash test-env/scripts/bookkeeping-postgres-test.sh
```

有效性验证入口：

```bash
bash test-env/scripts/bookkeeping-postgres-test.sh
```

## `BOOK-T-004` 真实 Dex 双用户登录、个人隔离与退出

- 级别：`e2e`
- 覆盖需求：`BOOK-R-003`、`BOOK-R-004`
- 需求复核摘要：`sha256:a51f78d492e96281674483f3ad5038408da89fc930c27f727ec2dbe8af769054`
- 实现复核摘要：`sha256:0873023ab1b6c3232264d4e3f4686d601a738379faa15a802ac90e975bc2cab0`
- Fixture：独立网络命名空间内的真实 Dex v2.43.1、本轮专用 PostgreSQL 及编译的记账候选程序；两个合成密码账号，不使用 mock Provider
- 目标能力：`go`、`postgresql`、`oidc`、`https`、`ssh`
- Oracle 来源：`api`、`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：同一真实服务链运行错误密码、越权、事务回滚、CSRF 和会话重放反例，逐项断言状态与数据库回读，不以跳转或日志作为成功依据
- 超时：`2m`
- 敏感数据：不输出密码、client secret、Cookie、state、授权码或令牌；私有 fixture 与数据库不进入源码或共享证据

前置条件：

- BOOKKEEPING_LIVE_CONFIG 为 0600 私有文件，配置测试数据库、候选程序、证书与两个合成账号
- 固定测试域名 bookkeeping.test 与 iam.bookkeeping.test 在独立命名空间解析到回环
- PostgreSQL 只在独立命名空间回环监听；数据库名以 bookkeeping_test_ 开头；Dex 在 127.0.0.1:5556 运行
- 独立 workspace、网络命名空间和端口范围 18080/19443；如使用容器，还须独立 Docker socket/data root 和容器前缀

执行步骤：

- 启动实际候选程序及仅本轮使用的 HTTPS 代理
- 错误密码不能建立记账会话；两个真实 IAM 账号分别完成授权码、PKCE 和 Cookie 登录
- 分别通过内部 fixture 存储方法创建两人的合成凭证与交易，再从实际 HTTP API 读取
- 尝试跨用户详情、材料、列表所有者参数和写入口；在真实存储中尝试跨账本引用并确认完整回滚
- 退出 A 后用保留的旧 Cookie 请求，确认被拒绝且 B 仍有效；A 再登录账本归属稳定

可观察断言：

- 两次真实 Provider 登录建立不同且与所选 Dex 用户相符的账本身份
- 本人数据读取成功，其他用户交易与材料返回 404；列表所有者不能被参数改变
- 跨账本写入拒绝且无部分记录；一期未确认的任意编辑入口仍不可调用
- 退出和旧 Cookie 重放不能继续访问，另一人会话保持有效，再登录不会创建第二账本

反例与故障路径：

- 真实错误密码
- 匿名请求
- 跨用户查询与跨账本引用
- 伪造列表所有者
- 跨站退出
- 退出后的旧 Cookie 重放

清理：

- 测试退出时结束本轮候选进程与 TLS 代理
- 运行器只清理本轮 PostgreSQL、Dex、专用 daemon、网络与凭据，保存脱敏证据

执行入口：

```bash
bash test-env/scripts/bookkeeping-iam-test.sh
```

有效性验证入口：

```bash
bash test-env/scripts/bookkeeping-iam-test.sh
```

## `BOOK-T-005` 原件原子存储、迁移与引用删除竞争

- 级别：`contract`
- 覆盖需求：`BOOK-R-081`、`BOOK-R-082`
- 需求复核摘要：`sha256:b6ba530d204edc04b700e61637951798d3a391b0268526c8f6002d25af3d984c`
- 实现复核摘要：`sha256:2eb41aa787be7547f49de8998c186664bfe093942763d61064acdcb4da8e9d1f`
- Fixture：合成 XLSX／PDF／JPEG／PNG 及独立 PostgreSQL 随机 schema；不包含真实银行或商家样本
- 目标能力：`go`、`postgresql`
- Oracle 来源：`database`、`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：显式反例核对返回错误、原字节和数据库回读；测试环境缺失时专用入口失败，不能以跳过代替通过
- 超时：`2m`
- 敏感数据：只使用合成数据；数据库连接信息从私有配置读取，不输出 DSN 或凭据

前置条件：

- 使用仓库 Go 版本；真实 PostgreSQL 用例另需 BOOKKEEPING_TEST_CONFIG 的专用测试数据库

执行步骤：

- 配置所列隔离前置条件，执行指定入口
- 核对正例结果、错误反例及数据库／下载回读

可观察断言：

- 精确字节、摘要、大小及来源回读一致，重名 ID 不覆盖
- v1 升级保留原数据；未知版本和历史缺失拒绝
- 证据和附件均阻止删除；并发引用／删除不留下悬空引用

反例与故障路径：

- 超限不留元数据
- 跨所有者读删拒绝
- 内容损坏拒绝下载
- 有引用删除完整回滚

清理：

- 纯模型无外部状态；数据库测试仅删除本轮随机 schema

执行入口：

```bash
go test ./modules/bookkeeping/ledger -run '^TestPostgresOriginal' -count=1 -v
```

有效性验证入口：

```bash
go test ./modules/bookkeeping/ledger -run '^TestPostgresOriginal' -count=1 -v
```

## `BOOK-T-006` 上传格式、完整请求和可配置限额

- 级别：`unit`
- 覆盖需求：`BOOK-R-011`、`BOOK-R-012`、`BOOK-R-081`
- 需求复核摘要：`sha256:1298eb91482c6e2ed504ac558db3e417aa1ca5f0ee6518679f48068ae1d10e93`
- 实现复核摘要：`sha256:5eb55e2f43dd836e50b82bd132cfb75dec0f8e42a19fd6bcc0960c3c0c31067e`
- Fixture：合成 XLSX／PDF／JPEG／PNG 及独立 PostgreSQL 随机 schema；不包含真实银行或商家样本
- 目标能力：`go`、`postgresql`
- Oracle 来源：`database`、`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：显式反例核对返回错误、原字节和数据库回读；测试环境缺失时专用入口失败，不能以跳过代替通过
- 超时：`2m`
- 敏感数据：只使用合成数据；数据库连接信息从私有配置读取，不输出 DSN 或凭据

前置条件：

- 使用仓库 Go 版本；真实 PostgreSQL 用例另需 BOOKKEEPING_TEST_CONFIG 的专用测试数据库

执行步骤：

- 配置所列隔离前置条件，执行指定入口
- 核对正例结果、错误反例及数据库／下载回读

可观察断言：

- XLSX／PDF／JPEG／PNG 初检与原字节读取通过
- 20 MiB 默认及自定义限额生效，恰好边界可接收

反例与故障路径：

- 改名伪装、宏工作簿及外部工作簿拒绝
- 上传中断、错误 CSRF 与超限拒绝

清理：

- 纯模型无外部状态；数据库测试仅删除本轮随机 schema

执行入口：

```bash
go test ./modules/bookkeeping/service -run 'TestUploadFormats|TestMultipartBoundsAndCompleteness|TestOriginalLimitConfig' -count=1
```

有效性验证入口：

```bash
go test ./modules/bookkeeping/service -run 'TestUploadFormats|TestMultipartBoundsAndCompleteness|TestOriginalLimitConfig' -count=1
```

## `BOOK-T-007` 真实身份后的原件上传、下载与删除保护

- 级别：`e2e`
- 覆盖需求：`BOOK-R-009`、`BOOK-R-011`、`BOOK-R-012`、`BOOK-R-016`、`BOOK-R-081`、`BOOK-R-082`
- 需求复核摘要：`sha256:f3bb767820517c8ac157aa098268cf9a5a598bcbc70dec33ca48eea4538f5e35`
- 实现复核摘要：`sha256:f88638a12f5b1f279c434112581f68eac18cdeaaadf1ec1442d8c382ed9fc769`
- Fixture：独立网络命名空间内的真实 Dex v2.43.1、本轮专用 PostgreSQL 及编译的记账候选程序；两个合成密码账号，不使用 mock Provider
- 目标能力：`go`、`postgresql`、`oidc`、`https`、`ssh`
- Oracle 来源：`api`、`database`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：显式反例核对返回错误、原字节和数据库回读；测试环境缺失时专用入口失败，不能以跳过代替通过
- 超时：`2m`
- 敏感数据：不输出密码、client secret、Cookie、state、授权码或令牌；私有 fixture 与数据库不进入源码或共享证据

前置条件：

- BOOKKEEPING_LIVE_CONFIG 为 0600 私有文件，配置测试数据库、候选程序、证书与两个合成账号
- 固定测试域名 bookkeeping.test 与 iam.bookkeeping.test 在独立命名空间解析到回环
- PostgreSQL 只在独立命名空间回环监听；数据库名以 bookkeeping_test_ 开头；Dex 在 127.0.0.1:5556 运行
- 独立 workspace、网络命名空间和端口范围 18080/19443；如使用容器，还须独立 Docker socket/data root 和容器前缀

执行步骤：

- 配置所列隔离前置条件，执行指定入口
- 核对正例结果、错误反例及数据库／下载回读

可观察断言：

- 实际候选程序接受四类原件，下载字节和 SHA-256 一致
- 上传取得途径不携带邮箱别名；列表与表单限额可见
- 配置的 4096 字节边界可上传，超限及中断无成功记录
- 实际 HTML 上传表单、详情和文件名转义正确
- 证据与附件引用删除均为 409，原件和引用保留；本人确认删除无引用原件成功

反例与故障路径：

- 真实双用户跨人下载／引用查询拒绝
- 格式伪装、错误 CSRF、跨站上传及删除拒绝
- 缺少删除确认拒绝
- 中断与超限上传不留记录

清理：

- 测试退出时结束本轮候选进程与 TLS 代理
- 运行器只清理本轮 PostgreSQL、Dex、专用 daemon、网络与凭据，保存脱敏证据

执行入口：

```bash
bash test-env/scripts/bookkeeping-originals-test.sh
```

有效性验证入口：

```bash
bash test-env/scripts/bookkeeping-originals-test.sh
```

## `BOOK-T-008` 邮件配置回跳与账本绑定隔离

- 级别：`contract`
- 覆盖需求：`BOOK-R-076`
- 需求复核摘要：`sha256:76995ff041b1900efc4355b4757dbdfe92e07dd9fbf52ffcae461d78eb960bbf`
- 实现复核摘要：`sha256:de42c4e785c4f31cdb29e61ebb3b94672146cf4e0db15601318394cf53be4140`
- Fixture：隔离 PostgreSQL 与受控 HTTPS Mail 响应，非真实 IAM/投递 e2e
- 目标能力：`go`、`postgresql`
- Oracle 来源：`database`、`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：真实 PG 中回读 ledger_id、竞争单次 state；HTTPS 反例拒绝错用户/跳转与未经持久处理的事件。
- 超时：`2m`
- 敏感数据：只使用合成数据；数据库连接信息从私有配置读取，不输出 DSN 或凭据

前置条件：

- BOOKKEEPING_TEST_CONFIG 指向 bookkeeping_test_* 合成数据库

执行步骤：

- 执行邮件配置 HTTPS 客户端和 PG 绑定、迁移测试

可观察断言：

- 原会话/Provider/应用/身份域/anchor 必须一致，单次 state 并发只成功一次
- 注销、过期、重放、账号切换与错误回跳不能写入其他账本；配置页不泄漏密钥

反例与故障路径：

- 错用户、Provider、应用、身份域、state、来源和回跳地址

清理：

- 测试自行移除隔离 schema；停止专用 PG 并移除凭据

执行入口：

```bash
go test ./modules/bookkeeping/ledger -run '^TestPostgresMail' -count=1
go test ./modules/bookkeeping/service -run '^TestMail' -count=1
```

有效性验证入口：

```bash
go test ./modules/bookkeeping/ledger -run '^TestPostgresMail' -count=1
go test ./modules/bookkeeping/service -run '^TestMail' -count=1
```
