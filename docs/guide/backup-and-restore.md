# 备份与恢复

## 不要直接打包 workspace

`snapshots/` 可能共享 Btrfs extent，`.anas/` 又包含大量可重建的制品和缓存。直接使用 `tar` 或 `cp` 会展开快照、放大备份，并且无法保证运行中服务的一致性。

使用 ANAS 提供的备份命令：

```bash
anas backup capabilities --to <destination> -w /srv/anas
anas backup plan --to <destination> -w /srv/anas
anas backup create --to <destination> -w /srv/anas
anas backup verify --to <destination>
```

以当前 CLI 帮助和[备份 JSON 契约](/reference/contracts/backup)中的精确参数为准。

需要停机的备份在捕获数据前，会使用当前部署的固定环境重新查询 Compose 容器，包括已停止及孤立容器；停止完成后的状态可能短暂延迟更新；对仍在停止中的有效状态最多观察三次，间隔250毫秒。只有全部处于已退出或尚未启动状态，才继续捕获。固定环境不可读、停机命令失败、查询超时、状态未知或发现容器仍在运行时，备份失败并尝试按既有恢复记录启动原先运行的服务。未确认的停机清理仍会阻止自动重启。恢复镜像清单也包含未启用profile中的初始化服务；同一配置镜像优先沿用运行中服务的实际镜像ID，不随标签变化。该检查不代替对外部写入者及未纳入备份的数据的核验。

## 三种恢复工具

| 问题 | 工具 |
| --- | --- |
| 当前发布制品或配置失败 | `anas rollback` |
| 本机应用数据需要回到时间点 | `anas snapshot restore`；只有显式 `--restore-userdata` 才替换用户文件 |
| workspace 丢失或迁移到另一台主机 | `anas backup restore` |

`rollback`、`snapshot restore` 和 `backup restore` 必须使用显式 `-w`。备份默认包含 `userdata/`；只有明确只备份部署状态时才使用 `backup create --skip-userdata`。恢复前先验证备份，再确认目标路径、空闲空间和文件系统能力。详细流程见[完整任务指南](usage.md)。

新目标先执行 `anas init <workspace> -y`。确认 `backup restore` 同时授权在同一工作区锁内自动 apply 并启动服务。可先用 `--dry-run` 检查目标。每个采用每用户实例的应用需在目标主机的服务配置中登记一个已启用的专用控制客户端。恢复时按目标工作区选择凭据目录及工作区编号。缺失或存在多个匹配授权时拒绝发布。如果沿用另一工作区的 Compose 项目名，需先停用源工作区。导入的部署记录不能用于启停源服务。安装完成后发布失败时，使用相同备份和目标重复恢复可重试发布，不重复覆盖数据。绑定或配置变化时拒绝重试。

使用文件接入的每用户应用还需要启用宿主操作，并将目标工作区的 `runtime_file_access_root` 登记为该工作区下的 `userdata`。替换数据前会核对登记。使用已登记备份目标时，宿主服务允许全新工作区尚无该目录。安装数据后，启动实例仍须核验实际目录和权限。

> 通过 hostd 登记式 `copy` 备份用户数据时，保留备份目录中的 `registered-userdata.json` 及其 root 属主和只读权限。恢复含子卷的备份需要 Btrfs 目标，有正数上限时须先启用配额并完成重扫。源文件系统能报告文件空洞时，复制会跳过这些未写入的区段。恢复会核验原上限，核验失败不发布。不含索引的旧副本不用于此登记式恢复。

在 Btrfs 上，每个用户的 Home 和公共目录都是独立子卷。快照和备份会逐个保存 userdata 里的嵌套子卷，恢复时按层级重建，并删除旧副本。恢复完成后，Samba FS 按记录的路径和属主重新核定每个 Home 和公共目录的归属（恢复会改变目录的设备号）；属主对不上时恢复命令报错，不会放行。用量上限保存在 Core 中，恢复后第一次读取用量时自动重新生效。

## 临时目录

`snapshot`、`send`、`send-file`、`copy` 和 workspace 快照均排除受管临时内容以及 `.anas/temp/` 源租约。备份使用明确的持久数据与制品清单；外部临时根不加入备份。恢复或克隆后的启动重新分配目录并核验目标文件系统，不能取得源 workspace 的挂载或清理权限。备份暂停后用 `compose start` 复启原容器时，仅复核有效原租约，不分配新目录。

目标首次配置 apply 会将外来的 active 记录保留为诊断文件，并解除其运行授权；计划不把源 Module 纳入旧部署停启范围。缺少源租约也不会跳过这一检查。同 workspace 快照恢复且冻结路径仍绑定本 workspace 时，保留本地 active 授权和有效租约。
