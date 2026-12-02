---
doc_type: architecture
status: proposed
created: 2026-11-03
updated: 2026-11-06
---

# 用户私有文件区

> 状态：原独立文件区与通用冻结声明已有未发布内部候选，完整 Docker/恢复未验收。2026-11-05 用户确认合适的 Module 优先复用 Samba FS Home/Share；Gopeed 未发布，不做旧候选布局迁移。下文保留原候选设计和实现记录，不再作为 Gopeed 目标布局。已确认的目录规则见[Samba FS 文件接入规范](/developer/samba-fs-file-access)。

## 1. 目录用途与默认布局

建议在现有 `${USER_DATA_PATH}` 下划分 `private/`，由 ANAS 管理每个人的独立目录，普通用户无需填写宿主路径。这是平台提供的文件区域，不隶属于某个消费它的 Module。

```text
${USER_DATA_PATH}/
  samba_fs/Home/…                 # 现有 Samba FS 个人目录
  private/                       # 平台管理的私有区域
    .anas/registry.json           # 归属和 Module 授权，0600
    <用户存储目录编号>/
      downloads/                 # Gopeed 首个候选用途
      media/                     # 可授权 Jellyfin 只读访问
      documents/                 # 其他 Module 按需要申请访问
```

`media/`、`documents/` 是用途示例，按需建立，不要求每个用户预建空目录。多个获授权 Module 可以读取同一份文件；新区域与 Samba Home 各自保存文件，不建立自动同步副本，也不自动搬迁已有文件。

现有 Samba FS 使用 `/userdata/Home/%U`，创建用户目录时设置 `0700` 并归对应 AD 用户所有。新区域独立处理服务进程的 UID/GID 和文件权限，避免为了兼容应用而放宽现有 Home 权限。代码依据：`modules/samba_fs/samba_fs/root/etc/samba/smb.conf.envsubst` 与 `modules/samba_fs/samba_fs/root/usr/local/bin/samba_create_user_dir.sh`。

## 2. 文件归属与账号绑定

建议为每位用户分配不变的存储目录编号，内部记录 `anasIdentityAnchor → 存储目录编号`。编号只用于定位目录，不替代 anchor 成为另一套身份来源；用户名仅用于显示。这样账号改名后仍使用原目录，同名新账号不会继承旧文件。

不能直接把 anchor 放进路径；现行 `DIRKEY-R-010` 默认禁止该投影，Nextcloud 的例外不适用于本区域。也不能从用户名、邮箱或磁盘上同名目录猜测文件归属。映射缺失或冲突时停止授权，先恢复或核对归属。[目录身份键要求](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/directory-identity-key.md)。

建议账号停用或删除时撤销访问、保留文件及归属记录；Module 停用或卸载也不删除用户文件。永久清理另走显式的数据删除操作。当前候选由 Core 消费 `runtime.private_files_file`，在管理员 apply 登记并准备目录；普通启动仅核验。记录位于 `private/.anas/registry.json`，使用随机 128 位编号，包含稳定归属和 Module/用途读写授权，权限为 0600/0700。

## 3. Module 访问边界

- **文件系统权限**：只向 Module 暴露获授权用户的指定子目录，默认只读；确有上传或编辑需求时才授予相应目录写权限。不把整个 `private/` 根目录挂给所有 Module，也不统一放宽为所有服务可读写。
- **应用内权限**：一个服务进程即使能读多个人的目录，也必须按当前登录用户限制访问。路径分开不等于应用自动隔离；管理员和有权读取文件的服务进程仍处于信任边界内。
- **路径与写入**：授权绑定固定目录及读写范围，不能接受普通用户传入任意宿主路径；需防止越界路径和符号链接绕过。可写 Module 新建文件后的权限也要保持相同访问边界。
- **撤销**：应用侧访问与服务挂载/文件权限分别处理，不能只隐藏门户入口。挂载变更是否需要重建容器、授权如何及时生效，需要用首个消费者验证。

对 Jellyfin，候选接法是只读开放用户的 `media/`，管理员或 Module 适配逻辑创建对应媒体库，并只授权该用户。OIDC 只负责登录和身份绑定；不会自动建立目录或媒体库，也不会把 Samba 权限转换成 Jellyfin 库权限。自动化时还需防止新用户默认访问全部库，以及认证插件在后续登录时覆盖私人库授权。固定版本依据与身份缺口见 [Jellyfin 接入研究](/research/jellyfin-integration)。

## 4. 数据分类与恢复

本区域只存放**能脱离应用数据库独立存在和使用的用户文件**，例如作为外部库读取的电影、音乐、普通文档。Jellyfin 的用户、库权限、观看进度和插件映射建议放在 `${DATA_PATH}/jellyfin/config`。

Immich 受管照片、依赖数据库才能恢复资产归属和相册关系的文件，以及其他应用内部存储，继续遵循各自的 `DATA_PATH` 恢复规则；不能仅因它们是私人文件就搬进本区域。[持久数据归属](/developer/module-development#持久数据归属)。

新增文件区需要纳入实际用户数据备份覆盖，目录归属与授权记录也必须可恢复。应用回滚后不能把保留下来的文件重新授权给错误账号；映射恢复不完整时应拒绝访问，不自动认领未知目录。外部挂载、符号链接和嵌套子卷需核对覆盖，不能仅凭位于 `userdata/` 下宣称备份已生效。

## 5. 复杂度与实施边界

单独划分目录的复杂度低；加上稳定归属、多个 Module 的选择性访问和恢复后的正确授权，复杂度为**中**。建议复用现有 ANAS 状态持久化与生命周期入口，不新增独立文件服务、文件副本同步或通用存储框架。Jellyfin 的 OIDC 会话撤销仍是另一项较复杂的接入工作，新目录不会解决它。

通用 `runtime.private_files_file` 已有内部候选，冻结到 `anas.deployment/v3`；仅接受精确服务、目录、target 和读写声明，不接受请求传入任意宿主路径。render 只读提出编号，Core 先持久登记再幂等建目录；正常 start、恢复和服务请求不能重新认领丢失的归属。成功激活后收敛旧授权，保留所有者和文件。详见[Gopeed 私有文件设计](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/docs/architecture/private-files.md)及[开发规范](/developer/module-development#用户私有文件冻结声明)。

当前 Gopeed 候选只支持与非 root 执行器相同 UID/GID 的应用容器；不扩大现有 Home 权限。真实隔离、完整用户数据恢复、硬配额和文件导入仍待实施/验收；Jellyfin 库权限尚未自动接线。此声明不是通用文件服务，也不代表未实现的 `persistent_directories` 可用。


## 受管用途卷恢复策略（内部候选）

需要保留子卷结构的用途在同一 registry v2 所有者记录内保留来源 Module 和最后接受的额度；不是第二份人员映射。撤销消费者 grant 后仍保留该策略与文件，以便完整备份。记录入口只供已停写、核实真实子卷/额度的受信生命周期使用，hostd 首开已有内部候选，尚未实装验收。逐卷 snapshot/backup v2、内容校验和暂存恢复已有候选，普通目录沿用 v1，具体实现/实测结果见 Gopeed 配套计划。恢复不能复活旧授权或把不支持的正数额度改成 0。

### 宿主限额动作更新恢复策略

Gopeed 资源候选复用现有 hostd：通过冻结 grant 和 workspace 属主打开授权目录 FD，
不更改进程 UID，也不放宽普通调用的 current-owner 规则。已有受管卷在停止写入、应用
并回读 qgroup 后，hostd 使用原 registry.lock 原子更新同一 registry 的额度，保留
0600、原属主/属组及全部 grant。只允许更新已登记用途卷，不凭磁盘内容认领新人员或
迁移目录。普通授权目录在显式不限额时可由宿主只读检查，无需写子卷恢复策略。

当前为内部接线候选；实际 Module 开通/恢复仍必须完成完整生命周期验证，结果见
[Gopeed 计划](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/dev-docs/plans/gopeed-module.md)。

### 空目录首开与中断恢复（内部候选）

2026-11-05 候选允许 hostd 在管理员明确登记的私有根内，把已授权且仍为空的普通用途目录开通为 Btrfs 子卷。只在已有配额功能可用且状态一致时执行，不启用整个文件系统的配额，不搬迁非空目录，也不认领未登记子卷。正数硬配额只支持此已验证后端；其他文件系统的普通目录可继续使用显式零额度。

恢复意图 `preparing` 写入原 registry v2 的用途卷策略，使用原锁和原子替换。目录转换、额度回读与原属主/权限恢复成功后才发布就绪；中断可凭同一授权重试。准备中的用途拒绝普通访问与备份枚举，避免把未完成开通当作完整备份。已在独立 Btrfs 镜像验证各中断点恢复、非空拒绝及实际内核配额；真实安装、完整 Module 与恢复组合仍待验收。

宿主的可写路径由 root 配置 `workspaces[].runtime_private_files` 精确登记。`anas-hostd --runtime-write-profile` 只输出可审阅的 systemd 配置：工作区元数据只读，登记私有根可写，其余 Home 隐藏；不会安装或重载服务。隔离测试结果及剩余范围见 Gopeed 配套计划 §16。


## Samba FS 目录复用决定

2026-11-05 用户要求把适合使用 Samba FS 的 Module、个人/公共用途目录和权限对应关系整理为[文件接入规范](/developer/samba-fs-file-access)。规范已核对现有两种共享模式与访客开关，不把 SMB write list 等同于文件系统 ACL。用户随后确认合适的 Module 优先 Home/Share；Gopeed 未发布，不考虑从其 private 候选布局迁移。本文独立区域记录保留为历史候选，不再作为 Gopeed 目标布局；其他不适合 Samba FS 的 Module 仍须按其存储边界单独评估。2026-11-06 用户进一步确认公共写入者共同编辑、覆盖和删除，首期支持基础权限模式；复杂 Windows ACL 不属于首期本地挂载范围。当前同 UID 接线尚未改为按 AD UID 运行，没有迁移或修改现有文件。
