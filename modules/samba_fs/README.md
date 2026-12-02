# Samba file server

> 当前镜像验证：原生AMD64 KVM已按完整Dockerfile构建当前r8镜像，用镜像原始入口通过真实AD/DNS、Winbind、原生Home及普通/特殊账号SMB/Consumer检查；无用户态模拟、无替代产品二进制。DNS读回和原生文件描述符执行均通过，VM正常关机，10项宿主基线一致。前轮ARM64证据单独保留；用户态模拟的fd失败未被改写为支持。完整Core/hostd、UI/OIDC、公共用途及撤权恢复仍待验收，未发布或部署；准确范围见统一计划§16。

> 文件接入候选：源码接线不等于部署或整体验收。已有 Home 缺少可信归属时会拒绝连接；不自动导入旧资产，不能把该候选当作无感升级。

加入 Samba AD 的 SMB 文件共享服务。

## 快速信息

<!-- generated:module-facts:start -->
| 项目 | 值 |
| --- | --- |
| Module | `samba_fs` |
| 版本 / revision | `4.23.6-r8` |
| 状态 | `release` |
| 类别 | `storage` |
| 运行时 | `compose` |
<!-- generated:module-facts:end -->

## 依赖的 Module、Capability 与 Contract

| 依赖 | 类型 | 接口/版本 |
| --- | --- | --- |
| `samba_dc` | Module | — |

## 最简配置

```yaml
modules:
  samba_fs: {}
```

## 身份、用户与 Group

SMB 客户端直接使用目录身份。`FS Share RW`/`FS Admins` 等 Group 控制读写权限；用户和 Group 在 Samba AD/LAM 中管理，不在本 Module 内同步副本。

| 能力 | 当前声明 |
| --- | --- |
| Directory / LDAPS | AD domain / SMB authentication (`users, groups`) |
| IAM | 不支持/不适用 |
| Group | `FS Share RW`, `FS Admins` |
| 目录密码回写 | 不支持/不适用 |

当前没有通用的 `anas user/group/password` 子命令。目录型 Module 会按自身机制自动同步；用户、Group 和目录密码应在 Samba AD/LAM 或具备受限 LDAPS password-writeback 的应用中管理，不能用 `anas config set` 或 `env.<KEY>` 冒充目录操作。

### 目录属性变更说明

SMB 身份沿用 AD 的对象 SID 和现有 Winbind idmap；文件系统记录 UID/GID，`acl_xattr` 保存 SID 形式的 NT ACL。用户名是可变路径标签，不能凭名字或碰巧相同的 UID 判断旧资产归属。统一文件接入候选另外核验 `anasIdentityAnchor`、域/账号 SID，并保存普通用户不可写的 Home 归属记录；Consumer 不自行计算 UID。

下表区分当前 SMB 适配与个人目录准备候选。源码核对不等同真实 SMB 会话、改名或撤权验收。

| 目录侧变更 | samba_fs 的行为 | 证据 |
| --- | --- | --- |
| `sAMAccountName` 改变 | 当前原生会话扩展使用账号原名并调用统一准备，遇到账号名与原 Home 记录不一致时阻塞，保留原目录，不认领新位置或自动搬迁 | 推断（当前模板/helper：源码核对；旧 SMB 改名后的实际表现：推断，无改名 e2e；新候选的测试与范围见统一计划；不表示完整运行验收） |
| `mail` 改变 | 不参与 SMB 或 Home 归属绑定 | 推断（源码核对；无邮箱变更 e2e；不表示完整运行验收） |
| `displayName` 与其他 profile 属性 | 不参与 Home 路径或文件身份，未保存人员副本 | 推断（源码核对；不表示完整运行验收） |
| 直接或递归组成员变更 | 当前 SMB 由 Winbind 与共享/ACL 规则判定，既有会话及缓存影响收敛；新准备请求重新查询权威组，已运行 Consumer 的事件撤权尚未实现 | 推断（当前配置与 resolver：源码核对；真实会话收敛：推断；不表示完整运行验收） |
| 账号停用 | 新身份解析拒绝停用账号；当前 SMB 新认证由 DC 裁决，既有会话不能据此宣称已撤销 | 推断（resolver：源码核对；SMB 会话失效：未验证；不表示完整运行验收） |
| 账号删除 | 新身份解析因主体不存在而拒绝，用户文件保留；不会自动转交或清理旧 Home | 推断（resolver：源码核对；SMB 已有会话处理：推断；不表示完整运行验收） |
| 标识符回收再分配 | 当前统一准备要求 anchor、域/账号 SID、数字身份和目录对象证据一致，同名、同 UID 或旧目录存在都不能替代证明 | 推断（旧 helper 与 HomeClaim：源码核对；真实域重建/恢复：未验证；不表示完整运行验收） |

停用或删除人员后，已有 SMB 会话仍须按既有运维流程主动断开，例如在明确授权的服务中使用 `smbcontrol smbd close-share <share>`；这不是统一文件层已经实现的事件撤权。处理历史目录前保留文件与对应 Samba 状态并停止相关访问，按独立迁移/恢复流程核验资产。新候选没有旧 Home 自动认领、改名迁移或递归改权入口；不能用手工复制归属记录或批量 `chown` 代替可信证明。

## 管理员登录与 IAM 故障恢复

没有 Web 管理员或本地恢复账号。目录或域加入故障时需恢复 Samba AD 链路。

本 Module 没有声明由 `anas admin local` 管理的账号；`credential` 和 `rotate` 对它不可用。

## 数据库支持

本 Module 不消费或提供关系数据库 Contract。

## 所有可用配置参数

以下清单来自当前 `module.yml` 和 `anas config list`。`环境变量` 是渲染后的 Module 私有键；不要把它当成首选配置接口。

| 路径 | 类型 | 约束 | 默认值 | 默认来源 | 环境变量 | 输入必填 | 必须解析 | 敏感 | 可编辑性 | 影响 | 作用 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `env.SHARE_ACCESS_MODE` | enum (`all_rw`, `all_read_group_write`) | — | `all_read_group_write` | `static` | `SHARE_ACCESS_MODE` | 否 | 否 | 否 | 是 | `reconcile` | 共享访问模式 |
| `env.SHARE_DIR_NAME` | string | — | `Share` | `static` | `SHARE_DIR_NAME` | 否 | 否 | 否 | 否：`migrate-share-directory` | `data_migrate` | 共享目录名 |
| `env.SHARE_GUEST_READ_ONLY` | enum (`Yes`, `No`) | — | `No` | `static` | `SHARE_GUEST_READ_ONLY` | 否 | 否 | 否 | 是 | `reconcile` | Guest 是否只读 |
| `env.USE_DEFAULT_DOMAIN` | enum (`yes`, `no`, `true`, `false`) | — | `yes` | `static` | `USE_DEFAULT_DOMAIN` | 否 | 否 | 否 | 是 | `container_recreate` | 是否使用默认域 |
| `samba_fs.hostname` | string | — | `SambaFS` | `static` | `SAMBA_FS_HOSTNAME` | 否 | 否 | 否 | 否：`rejoin-samba-member` | `data_migrate` | 主机名 |
| `samba_fs.log_level` | int | — | `1` | `static` | `SAMBA_FS_LOG_LEVEL` | 否 | 否 | 否 | 是 | `container_recreate` | 日志级别 |
| `samba_fs.wsdd_log_level` | int | — | `0` | `static` | `SAMBA_FS_WSDD_LOG_LEVEL` | 否 | 否 | 否 | 是 | `container_recreate` | WSDD 日志级别 |

### 查询和修改

```bash
anas config list samba_fs -w /srv/anas
anas config explain samba_fs.share_access_mode
anas config set samba_fs.share_access_mode all_rw -w /srv/anas
anas config plan -w /srv/anas
```

`editable=false` 的参数不能用普通 `config set` 完成；表中的专用流程名称是生命周期声明，不保证存在同名通用子命令。原始 `env.<KEY>` 仅是兼容逃生口，不能用来轮换应用内部密码。

## 存储、备份与验证

持久数据应随 workspace 的 snapshot/backup 一起保护。数据库 Consumer 还必须备份所绑定的数据库 Resource；生成 Secret 和本地管理员状态也必须与数据保持同一恢复点。

```bash
anas plan -c /srv/anas/config.yml
anas config list samba_fs -w /srv/anas
anas status -w /srv/anas
```

## 当前限制

修改主机名需要重新加入域；修改共享目录名需要迁移文件，普通 apply 不会搬运数据。

统一文件接入候选现已登记个人 `file_access/local_posix` Provider，SMB 与 Consumer 调用同一稳定归属/实际路径/基础 ACL 准备核心。SMB 模板使用路径标签、已认证 Unix 用户与域三项信息并在失败时关闭连接，不再调用另一套 mkdir/chown。旧 Home 无可信记录仍拒绝自动认领；共享 scope、真实 AD/SMB/Compose、完整事件撤权及恢复尚未验收。Core 运行身份/挂载和窄范围应用准备已接候选，`prepared` 本身仍不放行应用；正式结果见[统一计划](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/userdata-file-access.md)。

## 技术文档

密码存储、环境作用域、Hook、网络、Resource 和测试细节见[技术文档](docs/technical.md)。

<!-- generated:localization:start -->
## 时区与语言 / Timezone and language

> 本节由 `localization.yml` 生成；请勿手工编辑。 / Generated from `localization.yml`; do not edit manually.

- Module version / 版本：`4.23.6-r8`（reviewed 2026-08-13）
- Timezone / 时区：`container` — The file server receives TZ and includes tzdata; client-visible timestamps are also affected by SMB client behavior.
- Language scope / 语言范围：SMB protocol service
- Selection / 选择方式：`client`
- ANAS global defaults / 全局默认：`default_language=not_applicable`; `default_locale=not_applicable`
- Upstream format / 上游格式：none
- Fallback / 回退：File-manager language belongs to each SMB client, not the server Module.
- Supported languages / 支持语言：not applicable / 不适用

Evidence / 证据：

- [4.23.6 — server protocol configuration; no Module Web UI](https://www.samba.org/samba/docs/current/man-html/smb.conf.5.html)
<!-- generated:localization:end -->
