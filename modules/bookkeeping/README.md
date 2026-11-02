# 个人记账工具

状态：M1 基础阶段及 M2 原件上传子集已验证，产品继续开发。已有 Go 程序、基础模型、PostgreSQL 存储和 OIDC 登录代码；已在隔离 Linux/amd64 环境通过 PostgreSQL 18.6 与真实 Dex v2.43.1 的 HTTP 组合验证；ANAS Provider 组合和浏览器界面尚未验收。当前没有 `module.yml`、发布镜像或 ANAS 安装入口。

## 当前范围

交易支持消费、收入、退款、转账与信用卡还款；一笔交易可有多次付款／退款和多份分类证据。初始来源为购物记录、支付记录、银行卡记录、收据与发票。金额使用十进制字符串和显式币种，来源分类与邮箱别名／用户上传分别表达。

页面提供 IAM 登录、个人账目摘要、原件上传／列表／下载、删除确认及退出。API 提供分类、交易详情、材料元数据和原件操作。内部存储方法用于后续接入和测试，没有面向用户的任意手工编辑入口。邮箱同步、插件、金额汇总、双状态、报表和 AI 尚未实现。

## 开发运行

需要仓库指定的 Go 版本、专用 PostgreSQL 数据库、受信任的 HTTPS 反向代理和 OIDC Provider。复用仓库的 `pgx/v5`、`go-oidc/v3` 依赖，没有新增依赖。独立运行也需要 PostgreSQL。

```bash
go build -o /tmp/anas-bookkeeping ./modules/bookkeeping/service
/tmp/anas-bookkeeping /absolute/private/bookkeeping.json
```

配置文件必须是普通文件且没有组／其他用户权限，例如 `0600`，不能是符号链接。下面仅为结构示例；凭据、域名和连接参数须由部署者配置。程序启动会在所选数据库中创建 `bk_*` 表，请使用记账专属数据库。

```json
{
  "listen": "127.0.0.1:8080",
  "url": "https://bookkeeping.example.test",
  "database_url": "postgres://bookkeeping:REPLACE_ME@db.example.test/bookkeeping?sslmode=verify-full",
  "issuer": "https://iam.example.test",
  "client_id": "bookkeeping",
  "client_secret": "REPLACE_ME",
  "token_auth_method": "client_secret_basic",
  "ca_file": "",
  "anas": false,
  "max_original_bytes": 20971520
}
```

`url` 是不带路径及结尾斜杠的公开 HTTPS 地址。HTTP 监听端口只供受控反向代理访问；代理保留公开 Host，程序不根据转发头推断可信地址。`ca_file` 可追加 IAM 的私有 CA，数据库 TLS 参数由 `database_url` 配置。认证方式可为 `client_secret_basic`、`client_secret_post` 或无秘密的公共客户端 `none`；选 `none` 时不能配置 secret。

IAM 注册回调 `/oidc/callback`，退出回调 `/oidc/logout-callback`。`anas: true` 要求 subject 为 ANAS 身份锚点；独立 IAM 保留其不透明 subject。两种模式均使用 issuer 与 subject 关联账本，姓名／邮箱不会转移数据。程序不会自动迁移更换 issuer 后的账本。

## 原件上传

登录后从“原件与上传”保存 XLSX 对账文件或 PDF／JPEG／PNG 收据。上传仅保存待识别原件，不创建账目；银行模板解析和 OCR 尚未实现。文件按原始字节保存在 PostgreSQL，下载校验 SHA-256。每份默认 20 MiB；`max_original_bytes` 以字节设置，省略或 0 使用默认值，正值不得超过 1073740800。代理的上传限额也需容纳该文件及表单开销；服务端上传期限为两分钟。

删除前显示原件和引用数；仍有证据或附件引用时禁止删除，内容与引用均保留。无引用原件经本人确认后删除元数据及内容。当前列表最多显示最近 100 份。邮件来源及原邮箱删信后的副本验证仍待接入。设计见[原件保存与上传](docs/architecture/material-ingestion.md)。

## 会话与退出边界

本地会话存于 PostgreSQL，Cookie 为 Secure／HttpOnly／SameSite，最长一小时且不超过 ID token 到期时间。数据库故障拒绝访问。退出先撤销本地会话；Provider discovery 有标准退出端点时再跳转 IAM，否则仅本地退出。

`POST /oidc/backchannel-logout` 已有签名、事件及重放验证候选。IAM 主动退出和管理员后台撤销均需真实 Provider 测试；目前不声称这两项已经验收。准入组移除、目录停用等通知接线属于 ANAS 集成未完成项，不能据当前代码宣布可发布。没有本地应急登录或密码管理入口。

## 验证与限制

```bash
go test -race ./modules/bookkeeping/...
go vet ./modules/bookkeeping/...
```

OIDC 测试使用本机临时 TLS 端口和合成 RSA 令牌，不访问真实 IAM。真实数据库测试需显式设置 `BOOKKEEPING_TEST_CONFIG`，指向 `0600` JSON 文件，内容为 `{"database_url":"..."}`。数据库名必须以 `bookkeeping_test_` 开头；测试创建独立随机 schema，并仅删除该 schema。未配置时数据库测试显示 `SKIP`，不能视为通过。

真实双用户测试入口为 `bash test-env/scripts/bookkeeping-iam-test.sh`，要求 `BOOKKEEPING_LIVE_CONFIG` 指向 0600 JSON 文件，包含 `database_url`、候选 `binary` 绝对路径、TLS `cert`／`key`、`client_secret` 和两个 `users`（`Email`／`Password`／`ID`）。专用数据库名须以 `bookkeeping_test_` 开头并位于回环；独立命名空间内配置两个测试域名、Dex 5556 和候选 HTTP 18080／TLS 19443。该用例会启动实际候选程序，验证错误密码、跨用户读取／写入拒绝及退出后的旧 Cookie。测试账号与配置不得指向生产身份或数据库。

2026-11-01 的 M2 远端回归为 20 项顶层测试通过、0 失败、0 跳过；这是独立 Dex／PostgreSQL 的协议及 API 结果，不代表浏览器、ANAS 安装或 Casdoor／LLNG 组合已验收。

尚未完成邮件原件接入、备份恢复、完整升级和真实部署验证。请勿用于真实个人账务。需求／计划中的已确认功能仍全部保留，具体进度见[实施计划](dev-docs/plans/bookkeeping.md)，实现边界见[技术说明](docs/technical.md)和[基础设计](docs/architecture/bookkeeping.md)。
