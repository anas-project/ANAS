---
doc_type: architecture
status: proposed
created: 2026-11-03
updated: 2026-11-07
---

# Gopeed 经通用 userdata 接入 Samba Home/Share

已确认通过[通用 userdata 文件接入层](https://github.com/anas-project/ANAS/blob/master/docs/architecture/userdata-file-access.md)接入 Samba FS，沿用[Samba FS 文件访问规范](https://github.com/anas-project/ANAS/blob/master/docs/developer/samba-fs-file-access.md) D1（Home/Share 复用且不迁移未发布候选）、D2（公共协作写）、D3（首阶段基本 POSIX/default ACL）。通用[需求](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/userdata-file-access.md)和[计划](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/userdata-file-access.md)拥有跨 Module 的接口与交付边界，本文只说明 Gopeed 的用途。

`file_access`、`local_posix` 及 `ensure/inspect/revoke` 是尚待实现的设计名称，不是当前可用 manifest 字段或 Contract 操作。当前源码仍使用原 private registry 和统一工作区 UID；跨 UID 挂载、state/config/IPC、runtimeguard 与完整下载验收尚未完成。方向已确认，不能把本轮文档更新写成实现已交付；Gopeed 进度继续记录在[实施计划](../../dev-docs/plans/gopeed-module.md)。

## 通用声明与职责

Module 声明本人/公共用途、访问模式和容器 target，平台统一协调声明式 `ensure/inspect/revoke`：`ensure` 幂等准备已授权对象，`inspect` 只读核验当前身份、权限和绑定，`revoke` 撤销消费者授权并协调停止或重建实际消费者，保留文件。普通请求不能借这些操作提交任意宿主路径、UID 或命令。

| 层次 | 责任 |
| --- | --- |
| 平台 userdata 接入层 | 冻结用途与授权关系，协调 Provider 和 runtime，保留可审阅的失败与恢复状态 |
| Samba FS 首个 Provider | 解析稳定身份和真实 Winbind 凭据，核验/准备本人 Home 与公共 Share 用途及基础 POSIX/default ACL |
| ANAS runtime | 将核验后的 source、target、access、subject、service 绑定到真实挂载和进程凭据；授权变化时停止或重建消费者 |
| Gopeed | 使用获准挂载直接读写 userdata 原生文件，保持任务库和应用状态独立，不维护第二份用户或任务库 |

该层协调文件授权和生命周期，不代理全部文件字节；下载引擎通过挂载直接读写原生文件。Gopeed 已有浏览器 `/fs` 认证代理继续承担自身 Web 访问职责，不因此成为所有 Module 的文件代理。

## 身份与 Provider 边界

OIDC 已验证的 `sub=anasIdentityAnchor` 继续识别人，`anchor → 不透明 instance_id` 只负责实例绑定。Provider 的用户绑定同时核对域 SID、用户 `objectSid`、anchor、主组/嵌套组和 Samba/Winbind 当前实际 UID/GID/附加组，并核验其 Home。用户名和 Home 目录名只是可变标签；不能使用浏览器传入的路径、UID、组名，不能从 RID 推算 UID，也不能因同名目录存在就认领。

Samba FS Provider 沿既有只读 LDAPS 边界按 anchor 唯一查询对象、域与组关系，再由该 Samba FS 实例的 Winbind 取得实际 UID/GID；目录查询仍为只读，授权后的用途准备由 `ensure` 承担。Gopeed 消费经验证的中立结果，不自行连接目录、复制身份数据或新增账号数据库。现有 `samba_create_user_dir.sh` 对已有目录不验证属主，不能直接作为新授权证明；Provider 操作及通用契约仍待实现。

本地直挂实例使用本人的真实非 root UID/GID/附加组；存在容器 user namespace 时还需证明宿主可见映射一致。统一工作区 UID 加不同路径不能代替这一身份模型。改名、删除重建、组变化或身份解析冲突必须重新核验，无法证明归属时拒绝启动。

Home 和 Downloads 按已授权用途的实际需要准备，不默认遍历 AD 为所有人员预建 Home。已有目录先核验归属和权限；未知/冲突对象拒绝认领，不通过递归修复把旧内容强行变成新授权。

## 用途目录与有效权限

| 内容 | 宿主目标 | 接入边界 |
| --- | --- | --- |
| 本人下载 | `${SAMBA_FS_USERDATA_PATH}/Home/<当前账号目录>/Downloads` | 仅该用途目录映射为 `/downloads`；默认目录 0700、文件 0600，属主为核验后的本人 |
| 公共下载 | `${SAMBA_FS_USERDATA_PATH}/${SHARE_DIR_NAME}/Downloads` | 单独明确授权，使用当前分享配置；不得硬编码分享名或挂整个 Share |
| 任务、断点元数据、配置及凭据 | `${DATA_PATH}/gopeed` 下本人实例或控制面目录 | 保持应用状态与用户文件分离，不开放到 Home/Share |
| Unix socket/PID/临时通信 | `ANAS_MODULE_SHARED_RUNTIME_STATE_PATH/communications/<instance_id>` | 瞬时目录，恢复后重建；跨 UID IPC 待实现与实测 |

有效权限取用途授权、Samba 分享级上限、真实 UID/组对应的 POSIX/default ACL、挂载只读属性的交集。只允许本人 Downloads 和获准的公共 Downloads；不挂整个 Home、Samba FS 根、其他用户 Home 或宿主管理路径。冻结声明须精确关联 source、target、access、subject 和 service，并由 runtime 核验实际 bind 与凭据；具体字段与兼容实现按通用计划交付，当前 `runtime.private_files_file` 不能通过换路径自动具备这些语义。

| 分享模式 | `SHARE_GUEST_READ_ONLY` | 普通已认证域用户 | `FS Share RW` / `FS Admins` | SMB guest |
| --- | --- | --- | --- | --- |
| `all_rw` | `No` | 授权后读写 | 授权后读写 | 拒绝 |
| `all_rw` | `Yes` | 授权后读写 | 授权后读写 | 只读 |
| `all_read_group_write` | `No` | 最多只读 | 授权后读写 | 拒绝 |
| `all_read_group_write` | `Yes` | 最多只读 | 授权后读写 | 只读 |

Gopeed Web 全路径继续要求登录，不继承 SMB guest。获准公共写入者可互相编辑、覆盖、删除公共文件，不能套用仅创建者可写规则。写入公共 Downloads 的未完成文件按现有公共权限立即可见；不自动复制或在完成后发布。共享写入必须验证默认 ACL 的实际继承与新文件可协作写，现有引擎全局 0077 umask 的旧候选不能直接当作公共写入已满足。

首阶段只支持已核验的基本 POSIX/default ACL；任意 Windows 细粒度自定义 ACL 未经证明不能通过本地直挂声明等价。无法满足时拒绝该本地接入，不用 `ignore system acls=yes`、777、统一共享 UID 或重写 ACL 解决；需要这类 ACL 时，SMB 访问须另行支持和验证，本候选尚未支持且不自动回退。

## 目录准备、状态与权限执行

基本目录、ownership 和基础 ACL 可由受限 rootful Samba FS Provider 及通用一次性 root 目录准备任务完成，不强制依赖宿主 hostd。Provider 只操作已冻结并获准的 userdata 用途；一次性准备工具复用既有 `compose_run`，固定操作并只挂所需窄路径，按最小权限创建/核验本人 state/config 或 IPC 目录。Samba FS 不接管全部 DATA_PATH，应用 state/config/IPC 不进入 userdata；Gopeed 引擎继续以本人非 root 身份运行。受管准备不等于向浏览器、引擎或任意 Module command 提供 root 命令能力。

Unix 后台保持每实例独立通信目录，只给本人引擎和授权网关所需访问；state/config 单独准备精确 ownership/ACL，不能直接把旧单 UID 的 0600/0700 目录挂给不同 UID，或开放所有人的通信目录。该准备任务、跨 UID IPC 与 runtimeguard 适配尚待实现验证；不直接回退到存在网络封锁和 `/fs` 认证风险的 TCP 后台。

hostd 是宿主网络、硬配额或 guard 等能力的可选特权后端，不是基本 userdata 文件接入的前置条件。Gopeed 已配置的正数个人配额仍必须有可靠硬限，声明的网络限制和启动保护仍须有效执行；通用文件授权成功不能替代这些证明。缺少相应能力时拒绝相关启用或启动，不能因 hostd 对基础接入可选而无上限运行。

## 启动、撤权与恢复边界

开通、启动、恢复、配置变更及相关身份事件复用现有生命周期核验，不增加持续轮询或第二份用户库。组撤销后必须停止或重建实际持有旧组凭据的进程，不能仅更新记录。恢复缺失身份、owner/ACL、用途或配置时保持入口关闭，不随机补配归属。取消开通、撤权、卸载保留个人/公共文件和任务状态。

`revoke` 不删除数据，也不通过删除声明假装旧进程已经失去能力。runtime 须核验实际停止或重建结果，失败保持拒绝新访问并保留可恢复状态。一次性准备任务可重建经验证的派生配置与瞬时通信目录，不能随机补配缺失身份、修改其他 Module 的目录或扩大既有 ACL。

个人正数配额只作用于已登记的本人 Downloads，公共容量单列。普通 Samba Home 目录不自动变成 Btrfs 子卷，不自动启用全盘 quota；缺少可靠硬限能力就拒绝正数配额，不能静默变软。备份必须同时覆盖内容、owner/ACL、域身份映射、应用状态及配额，并证明嵌套子卷或外部挂载覆盖，见[备份边界](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/docs/architecture/backup.md)。

## 旧候选与本次变更范围

2026-11-03 确认的通用 private 声明、`${USER_DATA_PATH}/private/.anas/registry.json`、`anchor → storage_id` 与 v3/v4 冻结链仍是当前源码和历史测试事实。本次正式目标为通用 userdata 接入层及 Samba FS 首个 Provider，Gopeed 尚未发布，不为旧 `private/<storage_id>/downloads` 增加迁移、兼容、同步或回退，不移动既有候选数据。获准的窄目录准备允许必要的创建与 ownership/基础 ACL 设置，不在 render 或 ensure 中递归 chown/chmod 既有业务树、重写 Home/Share 根 ACL 或自动转子卷。历史验收不扩展为新接口、Samba/cross-UID 验收；正式通过数仍为 0/54。
