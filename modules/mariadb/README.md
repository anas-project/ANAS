# MariaDB

提供 `relational_database/mariadb`，并可选启用 Adminer。

## 快速信息

<!-- generated:module-facts:start -->
| 项目 | 值 |
| --- | --- |
| Module | `mariadb` |
| 版本 / revision | `12.3.2-r5` |
| 状态 | `release` |
| 类别 | `database` |
| 运行时 | `compose` |
<!-- generated:module-facts:end -->

## 依赖的 Module、Capability 与 Contract

| 依赖 | 类型 | 接口/版本 |
| --- | --- | --- |
| `traefik` | Module | — |
| `relational_database` | 提供 Contract | `1.0.0` / `mariadb` |

## 最简配置

```yaml
modules:
  mariadb: {}
```

## 身份、用户与 Group

数据库服务不使用目录或 IAM。每个 Consumer 由 Provider operation 创建独立数据库和专属账号。

| 能力 | 当前声明 |
| --- | --- |
| Directory / LDAPS | 不支持/不适用 |
| IAM | 不支持/不适用 |
| Group | 未声明 |
| 目录密码回写 | 不支持/不适用 |

当前没有通用的 `anas user/group/password` 子命令。目录型 Module 会按自身机制自动同步；用户、Group 和目录密码应在 Samba AD/LAM 或具备受限 LDAPS password-writeback 的应用中管理，不能用 `anas config set` 或 `env.<KEY>` 冒充目录操作。

## 管理员登录与 IAM 故障恢复

root 密码是 Provider 管理凭据，不是 Module 本地管理员。Adminer 启用后使用数据库账号登录。

本 Module 没有声明由 `anas admin local` 管理的账号；`credential` 和 `rotate` 对它不可用。

### 经 OAuth2 Proxy 进入 Adminer 时的会话失效

启用 Adminer 后，浏览器请求先经 Traefik ForwardAuth 交给 `oauth2_proxy`，通过后才到达 Adminer。
三层会话各自失效，任何一层退出都不会清除另外两层。

| 层 | 凭据 | 何时失效 | 主动退出 |
| --- | --- | --- | --- |
| IAM 会话 | IAM Provider（当前为 LLNG）的 SSO 会话 | 按 IAM Provider 自身的会话时长，或管理员删除会话 | 在 IAM 门户退出；不删除网关 Cookie 和 Adminer 会话 |
| 网关 Cookie | `_oauth2_proxy`，作用域 `.<base_domain>`，所有经网关的服务共用 | 自登录起固定 168 小时（`--cookie-expire=168h`）。未配置 `--cookie-refresh`，期间不回 IAM 刷新，ID Token 到期也不会让 Cookie 提前失效 | `/oauth2/sign_out` 只清网关 Cookie。IAM 侧撤销后由网关的撤权通知拒绝旧 Cookie，范围与验收状态见 [oauth2_proxy README](https://github.com/anas-project/ANAS/blob/master/modules/oauth2_proxy/README.md) |
| Adminer 会话 | `adminer_sid`，PHP 浏览器会话 Cookie（无过期时间），会话数据存放在容器 `/tmp` | 关闭浏览器时 Cookie 消失。服务端数据按镜像的 PHP 默认值 `session.gc_maxlifetime=1440`：空闲超过 24 分钟后可被概率回收，具体时刻不确定；容器重建时全部清空 | 点击 Adminer 的“退出”。若登录时勾选“永久登录”，另写 30 天有效的 `adminer_permanent` Cookie，口令用容器内 `/tmp/adminer.key` 加密，容器重建后该 Cookie 无法再解密 |

由此产生的行为：

- 网关 Cookie 失效后，必须重新经 IAM 登录才能再到达 Adminer。这只挡住入口；若 Adminer 会话仍在，重新通过网关后会直接回到已登录的数据库界面。
- 退出 Adminer 不影响网关和 IAM，在 IAM 退出也不清 Adminer 会话。共用电脑上离开时应先在 Adminer 退出，再退出 IAM 并访问 `/oauth2/sign_out`。
- Adminer 用数据库账号登录，与 IAM 身份无关；停用 IAM 账号不会撤销已知的数据库口令。

以上依据固定 Adminer 5.5.0 与 oauth2-proxy 7.15.3 的源码和镜像配置核对，未做真实浏览器的计时 E2E。

## 数据库支持

本 Module 提供 `relational_database/mariadb` Contract，版本 `1.0.0`。

## 所有可用配置参数

以下清单来自当前 `module.yml` 和 `anas config list`。`环境变量` 是渲染后的 Module 私有键；不要把它当成首选配置接口。

| 路径 | 类型 | 约束 | 默认值 | 默认来源 | 环境变量 | 输入必填 | 必须解析 | 敏感 | 可编辑性 | 影响 | 作用 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `mariadb.adminer_enabled` | bool | — | `false` | `static` | `MARIADB_ADMINER_ENABLED` | 否 | 否 | 否 | 是 | `container_recreate` | 是否启用 Adminer |
| `mariadb.forward_auth_interface` | enum (`auto`, `http`) | — | `auto` | `static` | `MARIADB_FORWARD_AUTH_INTERFACE` | 否 | 否 | 否 | 是 | `container_recreate` | Adminer 所用认证网关的接口，`auto` 由 Runner 选择 |
| `mariadb.root_password` | string | — | — | `generated` | `MARIADB_ROOT_PASSWORD` | 否 | 是 | 是 | 否：`rotate-mariadb-root-password` | `credential_rotate` | 数据库 root 密码 |

### 查询和修改

```bash
anas config list mariadb -w /srv/anas
anas config explain mariadb.adminer_enabled
anas config set mariadb.adminer_enabled false -w /srv/anas
anas config plan -w /srv/anas
```

`editable=false` 的参数不能用普通 `config set` 完成；表中的专用流程名称是生命周期声明，不保证存在同名通用子命令。原始 `env.<KEY>` 仅是兼容逃生口，不能用来轮换应用内部密码。

### 敏感参数与生成 Secret

- `mariadb.root_password` → `MARIADB_ROOT_PASSWORD`

```bash
anas config secret list -w /srv/anas
anas config secret get MARIADB_ROOT_PASSWORD -w /srv/anas
```

`secret get` 只在该值由 Module 生成并保存到 Secret Store 时可用。用户显式写入配置的值不会由安全库存命令回显。对于 `credential_rotate`，不能用 `config set` 或 `env.<KEY>` 代替应用内部轮换；对于仍标为普通重建的敏感参数，当前 CLI 虽接受 `config set`，但值会进入 argv/shell history，建议省略并使用生成 Secret，或在受保护的配置编辑流程中设置。

## 存储、备份与验证

持久数据应随 workspace 的 snapshot/backup 一起保护。数据库 Consumer 还必须备份所绑定的数据库 Resource；生成 Secret 和本地管理员状态也必须与数据保持同一恢复点。

```bash
anas plan -c /srv/anas/config.yml
anas config list mariadb -w /srv/anas
anas status -w /srv/anas
```

## 当前限制

普通 `config set` 不能完成 root 密码轮换；必须使用声明的凭据生命周期流程。

## 技术文档

密码存储、环境作用域、Hook、网络、Resource 和测试细节见[技术文档](docs/technical.md)。

<!-- generated:localization:start -->
## 时区与语言 / Timezone and language

> 本节由 `localization.yml` 生成；请勿手工编辑。 / Generated from `localization.yml`; do not edit manually.

- Module version / 版本：`12.3.2-r5`（reviewed 2026-08-13）
- Timezone / 时区：`container` — MariaDB and optional Adminer receive TZ; this does not populate MariaDB timezone tables or change SQL session time_zone.
- Language scope / 语言范围：optional Adminer 5.5.0 Web UI; MariaDB itself has no UI language
- Selection / 选择方式：`browser`
- ANAS global defaults / 全局默认：`default_language=not_consumed`; `default_locale=not_consumed`
- Upstream format / 上游格式：Adminer language code
- Fallback / 回退：Adminer negotiates browser language and falls back to English.
- Supported languages / 支持语言（47）：`ar`, `bg`, `bn`, `bs`, `ca`, `cs`, `da`, `de`, `el`, `en`, `es`, `et`, `fa`, `fi`, `fr`, `gl`, `he`, `hi`, `hr`, `hu`, `id`, `it`, `ja`, `ka`, `ko`, `lt`, `lv`, `ms`, `nl`, `no`, `pl`, `pt-BR`, `pt`, `ro`, `ru`, `sk`, `sl`, `sr`, `sv`, `ta`, `th`, `tr`, `uk`, `uz`, `vi`, `zh-TW`, `zh`

Evidence / 证据：

- [v5.5.0 — Adminer language files; xx test locale excluded](https://github.com/vrana/adminer/tree/v5.5.0/adminer/lang)
<!-- generated:localization:end -->
