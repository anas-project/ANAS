# 持久目录、Provider 卷归档与原地恢复评审

> 状态：2026-10-13 设计评审快照，**未实施**。评审涉及 Module、compute 和全工作区备份，故放根目录。
> 对照 [AI Agent 持久化设计](../../modules/ai_agent/docs/architecture/persistence-and-recovery.md)，
> 不新增或缩小验收范围；实施结果、检查日志与基线摘要归入 [AI Agent 计划 §18、§20](../../modules/ai_agent/dev-docs/plans/ai-agent.md)。

基线为 `ad1e0b982b9eb8bedf369740558f7e2c77c45799` 加开始时未提交工作树。下面区分已观察到的代码事实、
草案缺口和仍需实机核验的建议。新持久化方案尚未运行，不能将其缺口描述为已发生的生产数据损坏。

## 结论

不需要新增存储/备份服务、下载端点、通用挂载框架或第二套恢复状态库。推荐只保留目录清单、既有卷
操作的受控扩展、meta 内的卷归档清单，以及现有停机事务/恢复保护记录的必要字段。

目录与导出接入复杂度**中等**；原地恢复仍为**高**：data、秘密和 Incus 对象不能一起原子替换，必须处理
中断、旧卷保留和空间不足。推荐验证“保留池名/source，只恢复普通数据和卷”，但它会改变现有 data
整体替换方式，**尚未定稿**。仅验证空 daemon 恢复不能替代原地恢复，也不能把 VM/ZFS 从既有范围静默删掉。

## F1 · P1：父 data 整体替换与池位置冲突，原地恢复尚无闭合流程

**代码事实**：[snapshot_restore.go](../../internal/runner/snapshot_restore.go) 的 `restoreDataSubvolume` 和
[backup_restore.go](../../internal/runner/backup_restore.go) 的 `installBackupData` 都先将整个 data 改名，
成功后删除旧树。Incus 池若位于其中，普通父快照没有池子卷的数据，也不能保证现存 daemon 的后端引用已停止。

**草案缺口**：“Provider 解绑后再绑定”没有对应实现或已验证的可逆语义；只写禁止活跃挂载不等于解释如何恢复。
父 data 的 pre-restore 快照也不能作为卷的撤回副本。

**简化建议**：优先验证池名/source 不变，普通数据恢复保护唯一已登记池边界，受管卷单独导入。复用现有
预检、恢复前材料和 `dataRestoreGuard`，不写能移动任意 dataset 的框架。代价是普通 data 不能继续全用父卷
一次替换的快捷路径，需要明确部分切换与撤回。替代方案“拆池重建”牵涉更多 daemon/其他租约状态，不推荐。
该方向已回写设计 §7 为候选；源池切换方案没有被擅自认定已获用户确认。

## F2 · P1：卷导入不是覆盖，也不能用“同名存在”判定恢复成功

**上游事实**：[Incus 卷备份文档](https://linuxcontainers.org/incus/docs/main/howto/storage_backup_volume/)说明同名卷
存在时 import 失败；导出到已有文件会覆盖它。**本地事实**：[volumes.go](../../internal/computeclient/volumes.go)
的 `CreateVolume` 遇到同名卷直接返回成功，解决的是创建重试，不验证归档内容、恢复操作或数据代次。

**简化建议**：在现有恢复保护记录中补操作 ID 和逐卷进度，用该 ID 派生临时归档/卷名；先导入校验，再保留旧卷、
切换稳定名。重试根据身份和内容证据查证，不加永久卷别名服务或通用多版本路由。上游支持[同池移动/改名](https://linuxcontainers.org/incus/docs/main/howto/storage_move_volume/)，
但挂载引用、停止条件、guest UID 映射和失败中断必须实测。空间预检要包含旧卷、临时卷、归档及普通数据副本，
也要检查租约卷数/容量；不能静默放宽配额，更不能为了腾空间先删唯一旧卷。

导出/导入建议已补入设计 §5；固定接口名和宿主动作评审尚未完成。

## F3 · P1：已有停止事务可以复用，但不能据此宣布 Incus 已静止

**代码事实**：[backup_txn.go](../../internal/runner/backup_txn.go) 有 `before_stop`、事务先写入、`cleanup_pending`
及只恢复原先运行服务的逻辑；[Forgejo Hook](../../modules/forgejo/hook/before_stop.go) 已使用停止控制器的路径。
但 `checkedRunningModules` 仅查询 Compose，控制面不运行时 guest 仍可能写认证卷，停止 API 控制器也不等于停止 guest。

**简化建议**：沿用停止 Hook 与事务，Provider 再按冻结/保留 Resource 独立核验实际 writer 和卷引用；维护期间
复用调度暂停状态阻止新写入，不新增停写协调服务。声明删除后的卷、控制面失联后的实例同样不能漏盘点。
只撤销证书不能停止已经运行的 CLI。备份失败补偿与数据恢复失败不同，后者保持停止。

这是复用边界的修正，尚未补实现；设计 §4、§6 已明确。

## F4 · P1：归档可以复用 meta，但新恢复点必须阻止旧读取器静默遗漏卷

**代码事实**：[snapshot_images.go](../../internal/runner/snapshot_images.go) 已将镜像索引/归档放入 meta，
[backup_transfer.go](../../internal/runner/backup_transfer.go) 已传输整个 metadata 通道；
[snapshot.go](../../internal/runner/snapshot.go) 和 [backup_dest.go](../../internal/runner/backup_dest.go) 各自有
api_version/complete 检查。backup restore 的 `verifyMaterialized` 不能仅靠一个新增、旧版不认识的 meta 文件保证拒绝。

**简化建议**：只新增一份 `meta/incus-volumes.yml` 和归档，复用 coverage、complete、verify 和传输通道。
不在 snapshot.yml 与 backup.yml 双写卷清单；但格式版本必须演进，并逐入口证明旧版拒绝新恢复点。
这项兼容门禁不能以“少一个字段”为由省去。源快照已捕获的归档直接发送，不在发送时重新读取活跃卷。

设计 §5 已收敛；具体版本未定，尚未改任何可执行 schema。

## F5 · P2：静态目录声明不需要扩成第二套挂载与备份能力协议

**代码事实**：[temporary.go](../../internal/deployment/temporary.go) 和
[temporary_manifest.go](../../internal/runner/temporary_manifest.go) 已有目录名、service、路径、UID/GID、权限
及冲突校验；现有 compute 已有配额、卷名/路径、project 边界。它们可复用，但临时目录生命周期不能直接套给持久目录。

**简化建议**：`persistent_directories` 仅保留 name、service/resource 二选一、target、uid/gid/mode、sensitive。
Compose 继续用既有 DATA_PATH 挂载；compute 继续用现有卷接口。冻结清单复用 deployment，动态账号映射留在
现有凭据/作业记录，不要求 Core 认识账号。池位置/备份能力只在 Provider 与恢复预检使用，无需在 consumer
result/env 再复制一份。sensitive 不是加密/备份开关，保留期也不另建一套。

**不能省略的细节**：guest UID 不等于宿主 UID；目录祖先/后代重叠、已有 Compose source 与声明一致性、
声明删除后的保留映射均需验证。当前 `CreateVolume` 只有容量参数，不能声称 UID/mode 已接通。新目录可用固定
模块目录约定，既有不规则目录的映射仍待评审，不能靠改名隐式迁移。设计 §3、§4 已改为这一较小草案。

## F6 · P2：旧草案误把回滚、恢复与恢复运行写成同一件事

**代码事实**：[snapshot_restore.go](../../internal/runner/snapshot_restore.go) 明确区分 rollback 与 restore：
普通回滚保留数据，数据恢复才一起回退秘密；snapshot/backup 恢复都返回后续 start/apply 提示，不自动启动。
[restore_guard.go](../../internal/runner/restore_guard.go) 使用现有 deployment 故障记录保留不完整恢复状态。

**修正**：撤销“普通部署回滚也回退认证卷”的表述；数据恢复成功默认保持停止，用户启动后才认证预检/外部对账。
复用 restore guard，卷恢复未完成前不得提前清除；不新增恢复状态数据库或自动启动阶段。设计 §6、§7 已修正。

## F7 · P2：旧草案把计划中的宿主串行和按工作区建池当成了现成机制

**代码事实**：[backup_temp.go](../../internal/runner/backup_temp.go) 有目的地 owner 记录和原子认领，明确不用
目的地 flock；[备份执行计划](../plans/backup-execution.md) 的宿主串行 M6 尚未开始。
[宿主供给](../../internal/incusprovision/runtime.go) 的 `EnsureStoragePool` 创建固定 `anas-btrfs`，只传 size 和
owner 标记，没有 DATA_PATH source 或每 workspace 建池机制。

**简化建议**：继续使用 workspace lock、owner 记录与既有宿主动作协调方向，不为 AI Agent 建三层新锁。
补池 source/工作区归属读回即可，不先建设多池服务；已有共享池不能自动收编。Btrfs 普通 loop 文件会进入
父快照，和嵌套子卷的排除行为不同；必须按实际 source 做覆盖检查，不能靠池目录名称放行。

设计 §1、§4—§6 已纠正现状；这些缺口仍是实施阻塞，不是可以免除的验收。

## F8 · P2：认证白名单和临时代码保留需要具体边界，不需要文件同步框架

**草案问题**：为了不保存整个 CLI HOME 而增加任意文件映射/同步器，会引入 token 两份可变副本与路径策略。
“刷新失败保住最后可用 token”也超出本地系统能保证的范围，外部服务可能已经轮换或吊销它。

**简化建议**：优先使用固定 CLI 支持的认证目录/文件配置，认证卷是唯一可变副本；无法验证的组合暂不标就绪，
保留支持要求并记录阻塞。按 credential 用现有队列串行，不新增刷新锁服务。临时代码只有保存确认后才可回收，
保存失败的停止实例需与所有清理入口一致；不能把其他 Consumer 的根盘也视为临时数据。

设计 §3 已收敛。未核验任何真实账号或 CLI 认证文件布局，不把这些建议写成已支持能力。

## F9 · P1：只增加 guard 字段不足以保证切换后还能续做/撤回

**代码事实**：`finishDataRestore` 从恢复点载入 deployment 状态，随后提交 active 并清除 guard；普通数据
恢复函数会在成功替换后清旧树。若直接复用它们，新增逐卷进度可能被目标旧状态覆盖，旧副本也会提前消失。

**细化建议**：保池路径复用恢复目标与复制能力，只有通向池的祖先目录不整体换位，普通单元按现用/目标并集
切换；恢复记录随目标 deployment 写回时显式保留。准备所有卷与普通数据后再切换，统一决定继续或反序撤回，
不开放逐卷“成功即释放旧卷”的低空间模式。未知操作先查证，空间不足保留旧材料及停止状态；清理失败与
数据未恢复分开报告。设计 §7 给出中断位置、设备引用、容量/配额和 GC 保护边界。

**仍未解决**：固定驱动下断电落盘、同文件系统单元切换、池祖先权限、峰值空间与恢复记录接管必须实测。
这是原 R-096 的流程细化，不是新增已支持能力；不能宣布失败撤回闭合。

## F10 · P2：卷导出/导入不应预先增加 root 动作或新的传输服务

**代码事实**：`modules/incus/provisioner/client.go` 已有固定证书 TLS、异步操作与镜像流式上传，
`main.go` 只有 ensure/inspect/revoke；JSON 响应限 4 MiB，镜像等待验证 fingerprint，不能直接装入大卷归档。

**简化建议**：先用 Provider 管理 API 和受限 staging，内部只定义捕获、分阶段恢复及复用 inspect/清理。
复用连接与流式通道，针对卷补参数/操作查证；不加 OS root 权限、消费者 export 权限、公开下载端点或
独立状态库。设计 §5.1 已答宿主动作五问；若实测 API 缺能力才评审那一个额外动作。

## 本次多项目登录问题的关联边界

现有编排文档的常驻讨论容器、认证代理候选与本评审早先“一次性实例”示例须区分。讨论缓存可以随容器
停止保留但仍不备份；同一可刷新凭据在讨论/执行间也须交还单写者。独立授权、Claude 官方 token 和 Codex
实验性外部 token 是不同候选，代理未确认前不能据此删掉受管卷恢复范围。具体比较统一放
[编排设计 §5.5.3](../../modules/ai_agent/docs/architecture/orchestration-design.md)。

## 后续取舍

保池恢复的有限路径/失败撤回与 Provider 内部操作已细化为候选；下一步核验原生登录体验与固定驱动边界，
再定格式版本和接口，不先创建通用存储框架。
如果保池方案不能满足具体文件系统/共享池要求，应带实测原因比较另一方案，而不是直接增加迁移服务。
这些高复杂度取舍尚未定稿，本轮不要求用户批准实施；验证计划与未完成条目留在配套计划。
