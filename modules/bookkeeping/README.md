# 个人记账工具

手机上的原件列表按文件分组显示来源、时间、大小与引用数。页面跟随系统深浅色。

状态：M1 基础阶段及 M2 原件上传子集已验证，产品继续开发。已有 Go 程序、基础模型、PostgreSQL 存储和 OIDC 登录代码；已在隔离 Linux/amd64 环境通过 PostgreSQL 18.6 与真实 Dex v2.43.1 的 HTTP 组合验证；另已通过隔离 AD／Casdoor 的邮件配置浏览器闭环；完整业务界面仍未验收。已补齐开发中的 `module.yml`、Hook、Compose 和镜像构建入口；发布镜像与真实 ANAS 安装仍未验收。

<!-- generated:module-facts:start -->
| 项目 | 值 |
| --- | --- |
| Module | `bookkeeping` |
| 版本 / revision | `0.1.0-r2` |
| 状态 | `developing` |
| 类别 | `app` |
| 运行时 | `compose` |
<!-- generated:module-facts:end -->

## 当前范围

交易支持消费、收入、退款、转账与信用卡还款；一笔交易可有多次付款／退款和多份分类证据。初始来源为购物记录、支付记录、银行卡记录、收据与发票。金额使用十进制字符串和显式币种，来源分类与邮箱别名／用户上传分别表达。

页面提供 IAM 登录、首页概览（原件数量与最近上传、Mail 订阅绑定与接收情况、账目描述列表）、原件上传／列表／下载、删除确认及退出；各页面有空状态和本地化错误页，API 仍返回 JSON 错误码。页面支持八种界面语言，优先级为：本应用内的选择（页内切换，只保存在本应用 Cookie，不写回门户；可选“跟随门户语言”清除）→ 门户语言（打开应用时链接带 `?lang`，本应用记住）→ `Accept-Language` → 部署默认语言 → 英文。API 提供分类、交易详情、材料元数据和原件操作。内部存储方法用于后续接入和测试，没有面向用户的任意手工编辑入口。Mail 订阅原文保存已有候选；通用外部邮箱同步、插件、金额汇总、双状态、报表和 AI 尚未实现。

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

删除前显示原件和引用数；仍有证据或附件引用时禁止删除，内容与引用均保留。无引用原件经本人确认后删除元数据及内容。当前列表最多显示最近 100 份。Mail 订阅原文保存及恢复规则见技术说明；完整实机验收仍由配对计划记录。设计见[原件保存与上传](docs/architecture/material-ingestion.md)。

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

2026-11-01 的 M2 远端回归为 20 项顶层测试通过、0 失败、0 跳过；这是独立 Dex／PostgreSQL 的协议及 API 结果，不代表浏览器、ANAS 安装或 LLNG 组合已验收。

邮件原件接入与持久恢复已有实现候选，完整备份恢复、升级和真实部署验证尚未完成。请勿用于真实个人账务。需求／计划中的已确认功能仍全部保留，具体进度见[实施计划](dev-docs/plans/bookkeeping.md)，实现边界见[技术说明](docs/technical.md)和[基础设计](docs/architecture/bookkeeping.md)。

## 时区与语言

<!-- generated:localization:start -->
## 时区与语言 / Timezone and language

> 本节由 `localization.yml` 生成；请勿手工编辑。 / Generated from `localization.yml`; do not edit manually.

- Module version / 版本：`0.1.0-r2`（reviewed 2026-11-11）
- Timezone / 时区：`configured` — Inherits TZ; persistent timestamps use PostgreSQL timestamptz and UTC. No user timezone selector exists yet.
- Language scope / 语言范围：Bookkeeping pages (sign-in, home, originals, Mail settings and error pages); JSON API error codes stay language-neutral
- Selection / 选择方式：`application`
- ANAS global defaults / 全局默认：`default_language=applied`; `default_locale=not_consumed`
- Upstream format / 上游格式：BCP 47
- Fallback / 回退：Order: in-app choice (page switcher, kept only in this application), portal language (?lang on launch, remembered), Accept-Language, DEFAULT_LANGUAGE, then English; an unsupported explicit choice resolves to English. All eight dictionaries use the same named keys.
- Supported languages / 支持语言（8）：`zh-CN`, `zh-TW`, `en`, `ja`, `ko`, `fr`, `de`, `es`
- Notes / 说明：Unit tests cover selection, fallback and dictionary completeness; real ANAS installation and IAM browser acceptance remain pending. Portal launch links carrying lang are an uncommitted candidate not yet tested end to end with this application; the IAM sign-in page language is not passed through yet.

Evidence / 证据：

- [0.1.0 — modules/bookkeeping/service/i18n.go](https://github.com/anas-project/ANAS/blob/master/modules/bookkeeping/service/i18n.go)
<!-- generated:localization:end -->

## ANAS 安装候选

Module 使用一个 Go 服务、独立 PostgreSQL Resource、OIDC Capability 和 `mail_access/webhook` Contract，经 `traefik` 提供 HTTPS。ANAS 自动解析 Provider 及各实例凭据，不需要手工复制邮件或数据库密钥。邮件配置入口为 `/settings/mail`。签名 Webhook 先持久记录待补取，再保存完整原文为邮件材料；分页可恢复遗漏。保存订阅或接收确认不代表原文已保存，也不代表已生成账单。完整安装验收状态见专项计划。

```yaml
modules:
  bookkeeping: {}
```

`render_env`／`runtime_restore` 在 Runner 指定的 Module 运行目录生成 `config/config.json`，文件权限为 0600，只读挂载，只接收记账自己的 Mail Resource。没有挂载邮件数据库、Maildir、IMAP 或 SMTP 凭据。Hook 将自身 UID/GID 作为容器运行身份，使进程能读取同一 Runner 用户写入的私有文件；禁用全部 Linux capability，并使用只读文件系统。受管 PostgreSQL 经独立 Provider 内部网络连接，使用 `sslmode=disable`；独立部署可在 DSN 配置校验证书的 TLS。移除数据库时保留 Resource。备份恢复及真实 Compose 构建仍待验收。

## 身份与用户管理

使用公开 OIDC 客户端 `anas-bookkeeping` 和 PKCE。ANAS 登记固定登录、退出及后台登出回调，声明 `sub:anasIdentityAnchor:1`。启用目录应用过滤时，准入组为 `APP_bookkeeping`、`APP_all` 及配置的管理员组；管理员只获得自己的账本，不自动获得他人内容。姓名和邮箱不参与归属，没有 LDAP 密码回写或本地密码库。

| 目录侧变更 | 候选行为与证据等级 |
| --- | --- |
| `sAMAccountName` 改变 | 推断：issuer／anchor 不变时沿用账本；不保存用户名字段。真实目录 E2E 待验收。 |
| `mail` 改变 | 推断：不用于绑定，没有邮箱唯一约束。真实目录 E2E 待验收。 |
| `displayName` 与其他 profile 属性 | 推断：不复制或刷新用户 profile。 |
| 直接或递归组成员变更 | 推断：IAM 控制新登录；既有应用会话尚无目录事件接线。 |
| 账号停用 | 推断：既有会话需可靠后台登出，或等待最长一小时／令牌到期；没有应用 API key、SSH／部署密钥。 |
| 账号删除 | 推断：会话限制同上；原账本与原件保留在旧 anchor 下。 |
| 标识符回收再分配 | 合成协议测试已验证 subject 绑定：不同 anchor 分开建账本；真实目录 E2E 待验收。 |

持久匹配键为 `(issuer, sub)`；ANAS 模式要求 `sub` 是目录稳定 anchor。组失权、停用和删除的实时撤权尚未验收。兜底操作是通过工作区 Compose 运行入口停止 `anas_bookkeeping`，在 IAM 停用人员，待受影响会话过期或可靠撤销完成后再恢复服务；不能用删除账本数据代替撤权。目前没有单用户管理撤销命令。

## 管理员登录与 IAM 故障恢复

日常与管理员均经 IAM 登录，管理员持有自己的个人账本；没有本地应急管理员或独立密码。IAM 故障时先恢复 IAM 及 TLS 信任，再重试登录。应用退出先撤销本地会话，再使用发现的 IAM 标准退出端点。登记的 `POST /oidc/backchannel-logout` 验证签名登出令牌，按 issuer 与 sid/sub 撤销；真实 IAM 主动退出与后台管理员撤销均未验收，退出后的回跳只负责导航。

## 管理命令

使用 `anas config list bookkeeping -w /srv/anas --json` 查看参数，`anas config set bookkeeping.max_original_bytes 20971520 -w /srv/anas --defer` 修改原件上传限额，应用前按工作区常规流程检查计划。`anas-bookkeeping healthcheck PRIVATE_CONFIG_JSON` 检查当前本机 HTTP 服务与数据库，不重新初始化 IAM。没有查询本地账号、取本地密码或专项凭据轮换命令；资源秘密保留在 ANAS Secret Store。

## 所有可用配置参数

| 路径 | 类型 | 约束 | 默认值 | 默认来源 | 环境变量 | 输入必填 | 必须解析 | 敏感 | 可编辑性 | 影响 | 作用 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `bookkeeping.db_type` | enum (`postgres`) | — | `postgres` | `static` | `BOOKKEEPING_DB_TYPE` | 否 | 否 | 否 | 是 | `container_recreate` | 受管 PostgreSQL Provider。 |
| `bookkeeping.domain_prefix` | string | `length: 1..63`; `pattern: ^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$` | `bookkeeping` | `static` | `BOOKKEEPING_DOMAIN_PREFIX` | 否 | 否 | 否 | 是 | `container_recreate` | 公开 HTTPS 域名前缀。 |
| `bookkeeping.iam_protocol` | enum (`oidc`) | — | `oidc` | `static` | `BOOKKEEPING_IAM_PROTOCOL` | 否 | 否 | 否 | 是 | `container_recreate` | OIDC 认证 Capability。 |
| `bookkeeping.mail_interface` | enum (`webhook`) | — | `webhook` | `static` | `BOOKKEEPING_MAIL_INTERFACE` | 否 | 否 | 否 | 是 | `container_recreate` | 邮件订阅 Contract 使用的 Webhook 接口。 |
| `bookkeeping.max_original_bytes` | int | `1..1073740800` | `20971520` | `static` | `BOOKKEEPING_MAX_ORIGINAL_BYTES` | 否 | 否 | 否 | 是 | `container_recreate` | 新上传原件的最大字节数。 |
