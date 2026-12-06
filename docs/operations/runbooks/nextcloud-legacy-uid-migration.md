---
doc_type: runbook
status: current
created: 2026-10-23
updated: 2026-10-23
---

# 将 Nextcloud 旧 LDAP 用户 UID 迁移到目录 UUID

此方法用于修复已有 LDAP 账号的内部 UID 仍是旧用户名，而 OIDC `sub` 已改为目录身份 UUID 的部署。迁移后目录登录名和显示名保持原值，Nextcloud 内部 UID 与目录 UUID 一致，原文件及权限继续归属同一个目录对象。

English: [Migrate a legacy Nextcloud LDAP UID to the directory UUID](/en/operations/runbooks/nextcloud-legacy-uid-migration)

已执行基线为 Nextcloud `34.0.2`、`user_oidc 8.11.0`、PostgreSQL、单个 LDAP 账号和未启用服务端文件加密的数据。其他版本、数据库或插件组合先只读核实。通用自动迁移器尚未实现；一次性脚本必须按目标实例的实际结构复核。

## 1 先确认是否需要迁移

分别从目录、IAM 和 Nextcloud 读取同一个人的身份，记录以下关系：

| 项目 | 迁移前应确认的值 |
| --- | --- |
| 目录对象 | 当前登录名、DN、不可变的 `anasIdentityAnchor` 或实际配置的 anchor 属性 |
| IAM | 当前 IAM Provider 中表示目录用户锚点的字段（LLNG 为 OIDC `sub`），与 anchor 相等 |
| OIDC | 当前 client 的 `sub` 来源为 anchor；Nextcloud 的 UID 映射为 `sub` |
| Nextcloud | `ldap_user_mapping.directory_uuid` 为该 anchor，`owncloud_name` 为旧内部 UID；账号后端是 LDAP |

修改 `ldapExpertUsernameAttr` 不会重写既有 `owncloud_name`，因此一次配置 apply 不能完成旧 UID 迁移。若 `owncloud_name` 已等于 anchor，转入 §6 完整验证存储、目录和数据归属，不要重跑写入。若目标 UID、`home::<anchor>` 存储或 UUID 用户目录存在冲突，先查明是否重复建号或曾部分迁移，不能直接合并。缺失或重复的 anchor、目录对象不一致，以及本地恢复账号，都不属于这里的旧 LDAP UID 迁移。

迁移复杂度为高：多个应用表及文件路径共同引用旧 UID。先确认准确服务器、工作区、账号、维护窗口和恢复范围，再执行写操作。已有明确确认且范围没有变化时沿用该确认。

## 2 在每台服务器重新收集参数和基线

至少记录 SSH 目标、工作区、Nextcloud 与 cron 容器、数据库容器及库名、数据库 schema、表前缀、旧 UID、目标 anchor、宿主机数据挂载路径、`instanceid` 和私有备份目录。**存储编号、文件 ID、UUID、目录路径和受影响行数全部从目标机读取。**

下面是只读命令，变量须先填为该实例的真实值；`www-data` 对应上述已验证镜像：

```bash
docker inspect --format '{{.Image}}' "$NC_CONTAINER"
docker exec --user www-data "$NC_CONTAINER" php occ status --output=json
docker exec --user www-data "$NC_CONTAINER" php occ user:info "$OLD_UID" --output=json
docker exec --user www-data "$NC_CONTAINER" php occ config:system:get instanceid
```

记录旧用户的显示名、邮箱、组、管理员资格、配额、首次使用时间和已用空间。导出其文件清单和内容 SHA-256、属主、属组、权限、大小及修改时间；另外记录 home storage 的 `numeric_id`、完整文件缓存行摘要、原日历和个人通讯录的 ID/URI。数据库及配置备份含凭据，需要私有存储；普通基线报告和日志不输出密码、token 或完整容器环境。

对目标 schema 的文本列做只读引用审计，分别检查完整旧 UID、路径中的旧 UID，以及 JSON、principal、系统联系人等结构化引用。核实已安装应用的数据，包括停用插件的遗留数据。若存在文件加密、外部存储、联合共享或额外插件引用而没有对应迁移方案，先补齐该部分设计与确认。

## 3 停写并备份

进入 Nextcloud 维护模式，停止它自己的 cron 及已识别的写入 worker，并确认活动编辑和请求已结束。维护开关本身不能证明所有后台进程已停写。

```bash
docker exec --user www-data "$NC_CONTAINER" php occ maintenance:mode --on
docker stop -t 30 "$CRON_CONTAINER"
```

在同一个静止状态下备份整个 Nextcloud 数据库、`config/`、旧用户完整目录，以及对应的头像和 Office 用户配置目录。目录通常位于 `data/<OLD_UID>`、`data/appdata_<instanceid>/avatar/<OLD_UID>`、`data/appdata_<instanceid>/richdocuments/userconfig/<OLD_UID>`；以实际挂载和目录审计为准。

备份目录使用 0700、文件使用 0600，文件归档保留数值属主和权限。为数据库归档、文件归档、前置清单和实际迁移脚本保存 SHA-256，并检查数据库归档可读取。归档格式检查不等于完整恢复演练；恢复前还要确认同机备份可用、容量足够及数据库角色仍存在。

## 4 生成该实例的精确修改清单

表名前缀以实际配置为准。下表列的是已遇到的引用类型，不能替代整库与插件审计：

| 引用类型 | 典型数据与处理 |
| --- | --- |
| 用户归属 | `ldap_user_mapping.owncloud_name`、`accounts.uid`、`accounts_data.uid`、`preferences.userid`；调整 UID，保留邮箱、显示名、LDAP DN 和 anchor |
| 权限及状态 | LDAP/本地组的**用户成员字段**、圈子成员、两步认证、通知、用户状态；组 ID 本身保持不变 |
| 文件及历史 | 挂载中的用户 ID、回收站用户/删除者、活动记录中的用户字段、JSON 的用户键，以及实际存在的分享所有者/用户接收者引用 |
| 存储及路径 | `storages.id` 从 `home::<OLD_UID>` 改为 `home::<ANCHOR>`，保留 `numeric_id`；调整挂载路径和必要的 appdata 文件缓存路径 |
| DAV | 日历、个人通讯录等的 `principals/users/<OLD_UID>` 改为新 principal，保留集合 ID、URI 和内容 |
| 系统联系人 | 通过原生 `OCA\DAV\CardDAV\SyncService` 更新新用户卡片并删除旧系统卡片；个人联系人不能一起替换 |

保留 home storage 的文件缓存行及原文件 ID，避免重新导入或扫描建出第二套数据。实际基线中的 `preferences` 项 `user_ldap.uid` 保存 LDAP 登录标签，不能仅因值等于旧 UID 就替换；同样不能全局替换字符串 `admin`，它可能是组名、邮箱的一部分、文件名或普通内容。

路径变化还要更新对应的哈希。上述版本的 `mount_point_hash` 使用 `hash('xxh128', path)`，`filecache.path_hash` 使用 `md5(path)`；两者都可能是 32 个字符，不能按长度判断算法。核对目标容器中的 `lib/private/Files/Config/UserMountCache.php`、`lib/private/Files/Cache/Cache.php` 及已有行，再生成更新值。

## 5 先事务回滚演练 再提交

为每项更新明确表、列、旧值、目标值和预期行数，并使用绑定参数。事务前重新验证源 LDAP 映射唯一、目标身份没有冲突、目录与备份仍匹配，防止误用其他机器的清单。

先在数据库事务内执行完整更新并检查：预期行数一致；用户归属字段没有残留旧 UID；home storage 编号与全部文件 ID 保持；其他用户映射及组身份未变。**演练最后必须回滚。**

正式操作保持停写，在同一文件系统内重命名已审计的用户、头像和 Office 配置目录，并提交已演练的数据库修改。文件系统重命名不在数据库事务内，需要显式记录其完成状态。如果 SQL 失败，先确认数据库确实回滚，再恢复原目录名；如果提交结果不明，先只读核对数据库和路径，不能猜测后回滚或直接重跑。

## 6 恢复并验证

清理相关 LDAP 缓存。按目标版本的正常认证初始化方式加载 LDAP 用户及组后端；维护模式下应用后端可能未加载，不能把此时的空用户结果当作迁移失败。退出维护并重启后，根据启动任务、日志和 health 判断是否完成；一次固定时限到期不等于启动失败，不要因此反复重启。

最终逐项检查：

1. `loginName2UserName(anchor)` 和用户管理器按 anchor 查找都命中新 UID；后端仍为 LDAP，目录登录名和显示名保持原值，管理员及组权限符合操作前基线。
2. 用户目录、头像和 Office 配置的文件内容与权限清单一致；home storage 的编号、文件 ID、容量以及原日历和通讯录数据保留。
3. 使用有效凭据实测 OCS 用户身份、原文件 GET 与内容 SHA-256、WebDAV/CalDAV/CardDAV；按原有集合 URI 核对个人数据，不把系统虚拟通讯录、调度 inbox/outbox 算成个人集合数量。
4. 从门户实际完成浏览器 SSO，确认进入原文件；临时应用凭据的 API 成功不能替代这一项。使用原生 CLI 临时签发应用凭据时，按目标命令的真实输出格式解析，使用后撤销并确认清理。
5. 维护模式关闭、Nextcloud healthy、cron 和其他原有 worker 恢复原状态，正常登录入口仍指向原 OIDC Provider。

若操作者没有当前用户密码，可以先完成身份查找与临时凭据的 API 核验，再由用户完成浏览器登录。将该项保留为“未执行”，不要把初始引导密码当作当前密码，也不要为验证而重置用户密码。

## 7 回退和操作记录

验证失败时保留维护状态并停止写入，先保存失败现场。需要恢复时，按同一备份点恢复数据库、配置和全部受影响目录，核对原始清单后再清理迁移产生的冲突目录；不能只把 LDAP 映射那一行改回去。若服务已恢复写入，先保全之后的变化，完整数据库恢复会覆盖它们。

在配套计划中记录目标范围、镜像 ID、版本、逐项结果、失败和重试、备份位置及摘要、恢复是否演练，以及浏览器登录是否完成。原始日志、JSON 和文件清单留在受保护的证据目录。跨机器复用前先完成新目标预检；全新部署验证通过不能证明已有账号升级安全。
