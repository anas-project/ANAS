---
doc_type: plan
status: implementing
created: 2026-09-28
updated: 2026-10-04
---

# 备份与恢复统一执行实施计划

验收依据是[备份与恢复统一执行要求](../requirements/backup-execution.md)的需求矩阵。本文只回答「先做什么」，
不复述验收标准。

## 1. 给实施者

**当前状态：M1 已实现，共享与网络文件系统上的两主机并发验收未运行；M2—M6 未开始。** 2026-09-28 按操作者同意的方案立项。

依赖：

- job 记录与合流依赖[统一动作 ABI](action-abi.md) 的 job 模型与单一 job 存储；
- hostd 执行依赖[宿主特权动作通道](host-action-channel.md)。新增的宿主动作按 `HOSTACT-R-012` 回答五问，
  并进入动作清单；
- 目的地临时目录误删的修复已于 2026-10-04 合入（`internal/runner/backup_temp.go`），按 M1 验收。

## 2. 里程碑

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M1：目的地并发安全 | R-011、R-012 | 实施中；归属记录与证明式清理已实现并有单元测试，两主机共享目的地 e2e 未运行 |
| M2：统一目的地登记 | R-013—R-015 | 未开始 |
| M3：job 记录与合流 | R-001、R-003、R-005、R-006 | 未开始 |
| M4：CLI 在线提交与离线执行 | R-002、R-004 | 未开始 |
| M5：hostd 执行与恢复确认 | R-007、R-008 | 实施中 |
| M6：宿主串行与写任务协调 | R-009、R-010、R-016 | 未开始 |

### M1：目的地并发安全

- [x] 临时目录写入归属记录（主机、启动 ID、进程、心跳时间），清理只删除被证明已废弃的临时目录
- [ ] 在共享与网络文件系统上验证两台主机同时备份到同一目的地

### M2：统一目的地登记

- [ ] CLI 读取与控制台相同的 `backup_targets` 登记并按 ID 选择；未登记路径改为显式选项
- [ ] 控制台列表包含 CLI 写入登记目的地的备份

### M3：job 记录与合流

- [ ] 备份类操作进入统一 job 存储，定义合流与拒绝的参数键
- [ ] 离线执行的记录方式，以及 anasd 启动时对离线 job 的处理

### M4：CLI 在线提交与离线执行

- [ ] CLI 判断 anasd 是否在运行，在线时提交到队列并跟随 job 进度
- [ ] 离线路径的端到端验收，包括新主机恢复

### M5：hostd 执行与恢复确认

- [ ] 特权步骤作为编译动作接入 hostd，并通过五问评审
- [ ] 恢复的 plan 与一次性确认，绑定所选备份和目标工作区

2026-12-20 BACKUP-R-007、HOSTACT-R-012 的 `backup.copy` 分项评审如下。完整 M5 仍待验收。

| 问题 | 本次范围 |
| --- | --- |
| 是否需要 root | 工作区属主不能读取其他 UID 的 0600 文件，恢复原 UID、GID 需要特权。事务和发布仍由属主执行。 |
| 权限边界 | 只接受已登记的工作区和目标 ID，固定编号格式、方向、data 或 userdata。拒绝链接、特殊文件、嵌套挂载及已有输出。未开放外部命令或路径参数。 |
| 特权产物 | 混合属主文件、目录及 POSIX ACL。安装配置需要绑定备份目标和恢复暂存目录。 |
| 对称撤销 | 不改源文件，不覆盖原目标。已有不完整目录拒绝重用，未增加任意删除权限。 |
| 中断后重跑 | 创建沿用临时认领与发布检查。恢复预复制失败不会发布，原暂存目录保留，受限清理和同编号重试仍待处理。 |

nans.lan 普通用户执行 TestBackupCopyRegistration、TestBackupTreeBoundaries、TestBackupTreeRegisteredRoundTrip 通过。第 74 轮跨目录发布失败后，恢复在工作区预建同级 .anas-restore-data、.anas-restore-userdata，按原身份复制，使用 RENAME_NOREPLACE 发布。第 75 轮发布完成，独立观察进程因属主不符无法读取登记。TestPublishRegisteredTreeNoReplace 在 nans.lan 验证已存在空目录不会被替换。第 76 轮由 UID 1000 核验两人的登记与令牌，独立进程核验恢复的私有数据、下载内容、属主和模式，均通过。证据见 [Gopeed 计划 §72.14](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。测试 Provider 的归属记录在工作区外，未覆盖正式 samba_fs 的重绑定。原 RebindRestored 要求 root，工作区属主无法直接执行。当前由 Gopeed 联合测试接入队列，尚未证明生产入口、Btrfs 操作、在线与离线统一提交或恢复确认。

2026-12-20 BACKUP-R-007、HOSTACT-R-012 已确认扩展 backup.copy 的固定 rebind 方向。root 仅在登记工作区、正式目录尚未发布时，打开两个固定暂存目录，按原 UID 或工作区属主核验顶层，拒绝可由组或其他人写入的目录。Samba 通过打开的目录描述符核验 Home、共享和用途归属后更新副本的目录标识，原备份保持不变。第 86 轮发现原 root 属主被误拒，修正后第 87、88 轮浏览器提前失败。第 89 轮两人 Home、三份下载及恢复后登记验证通过。各轮输入和重试见 [Gopeed 计划 §72.17](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。仍需中断恢复、生产入口和一次性确认验收。

nans.lan 的 /home/nan/anas-staged.dm0VEYgH 中 staged89.test 的 SHA-256 为 c3526c9905fed3dff540e903e6ba488a82fc3cd9f224cd633d284446af50ea48。TestRebindStaged 在无网络、只读根的 Alpine 694479177966 临时容器通过。缺 Home、属主不符、Home 或根目录是符号链接时拒绝且登记字节不变。正确目录只更新一次，重复执行零变化。临时日志在本机 /tmp/anas-uinst-1218/linux89.log。

2026-12-20 BACKUP-R-004、008、009 的自动发布实施中。确认 CLI 恢复时一并确认发布和启动，目标必须具备模块包和运行镜像。每用户应用从目标主机配置选择专用控制授权。备份原配置不能指定新目标的凭据目录。安装完成后在部署记录保存待发布标识，绑定备份清单、目标、来源、配置、锁和密钥。恢复与 apply 共用工作区锁，失败保留数据，同一请求重试发布。独立源工作区需要先退出同名 Compose 项目。未完成 anasd 入口的一次性确认和多主机故障验收。

2026-12-20 nans.lan 第 95 轮隔离客户机通过空目标复制恢复。原工作区核验后释放停机容器，目标使用预先登记的专用凭据自动发布并启动控制服务。hostd 在临时副本验证并更新私有目录编号。两个用户的后续首次授权均成功，原编号、令牌、私有数据、三个下载文件和文件权限保留。备份缺件拒绝分项、宿主快照和清理通过。仅覆盖恢复协调逻辑及已登记目标，未测完整 CLI 交互和恢复后续传。基线、原始证据位置、失败及重试见 [Gopeed 计划 §72.18](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。

2026-12-21 BACKUP-R-004、008、009 第 96 轮新增暂停下载后的恢复启动检查。目标授权通过，实际启动因缺少 runtime_file_access_root 失败。已在恢复前检查目标登记，允许首次激活备份目标时 userdata 尚未创建。证据与后续复验见 [Gopeed 计划 §72.19](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。

2026-12-21 nans.lan 第 98 轮 BACKUP-R-004、008、009 的 Gopeed 复制恢复分项通过，两位用户恢复授权和启动，暂停的 HTTP 下载从非零位置继续到完整内容。未据此判定快照或其他应用通过。证据见 [Gopeed 计划 §72.19](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。

第 106 轮在 Btrfs 上验证 BACKUP-R-007 与 FILEACCESS-R-037 的登记式复制时，工作区属主无法遍历私有共享目录。现有 hostd 文件复制不保留嵌套子卷和上限，不得以删除扫描或扩大工作区账号权限解决。详见 [Gopeed 计划 §72.19](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。

2026-12-21 已确认继续实现 BACKUP-R-007、FILEACCESS-R-037。已登记的停机复制由 hostd 逐项遍历用户数据，在备份认领目录写入只读子卷索引，backup.yml 保存摘要。仅接受对应备份编号和当前遍历得到的相对路径摘要，目标不支持 Btrfs 或正数上限时拒绝。保留单独登记的旧私有卷拒绝逻辑。普通复制、快照与 send 路径不使用此索引。跨机器恢复时须保留 root 属主及只读模式。临时证据、构建摘要与实机进度见 [Gopeed 计划 §72.20](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。

2026-12-21 nans.lan 第 116 轮 BACKUP-R-007 的 Gopeed 登记式复制分项通过。空目标恢复两份 Home 和一个共享子卷后，上限分别保持 256、320 和 192 MiB。两位用户的旧会话均被拒绝，重新准入后 HTTP 续传通过。证据及限制见 [Gopeed 计划 §72.20](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。


本地 /tmp/anas-uinst-1218/guard91.log 首次失败，备份部署目录的固定名称与安装编号不同。改为校验备份清单声明的编号后，guard91b.log 中 TestRestoreDedicatedGrant、TestRestorePublicationRetryPreservesInstalledData 和跨工作区测试通过。实机记录见 [Gopeed 计划 §72.18](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。

### M6：宿主串行与写任务协调

- [ ] 同一宿主上 create/restore 串行排队，verify 与列表可以并发
- [ ] 经 anasd 执行时，作为工作区写任务进入领取前协调

## 3. e2e 执行记录

| 需求 ID | 脚本 | 环境 | 执行日期 | 结果 |
| --- | --- | --- | --- | --- |
| R-001 | 待新增 | 同一 job 由 CLI 发起后在控制台查看，反之亦然 | — | 待实现 |
| R-002 | 待新增 | anasd 运行时 CLI 发起 create/restore/verify | — | 待实现 |
| R-004 | 待新增 | anasd 停止与未安装两种情况下的 CLI 恢复，含新主机 | — | 待实现 |
| R-008 | 待新增 | 计划后替换所选备份或改动目标工作区，再执行确认 | — | 待实现 |
| R-011 | 待新增 | 两个工作区或两台主机同时备份到同一目的地 | — | 待实现 |
| R-012 | 待新增 | 目的地位于 NFS 或 SMB 共享 | — | 待实现 |
| R-015 | 待新增 | CLI 写入登记目的地后在控制台列表查看 | — | 待实现 |

## 4. 待决

- CLI 在线提交需要控制台会话；现有 `anas host` 命令经标准输入传入会话，备份命令是否沿用同一方式。
- 以什么判定「anasd 在运行」：执行租约 `jobs.execution.lock` 是否被持有，还是 API 是否可达。
- CLI 离线执行期间 anasd 启动时的行为：启动失败后重试，还是等待离线 job 结束。
