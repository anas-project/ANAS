---
doc_type: architecture
status: proposed
created: 2026-11-03
updated: 2026-11-07
---

# Gopeed 文件备份边界与原 Btrfs 子卷候选

当前目标通过已确认的[通用 userdata 接入层](https://github.com/anas-project/ANAS/blob/master/docs/architecture/userdata-file-access.md)取得 [Samba Home/Share 用途](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/docs/architecture/private-files.md)。文件是 userdata 中直接读写的原生内容，没有另一份代理文件副本。恢复必须同时覆盖本人/公共 Downloads、实际 owner/ACL、anchor/域 SID/用户 `objectSid` 绑定与当前 Winbind 身份映射，以及 DATA_PATH 中的任务/配置/必要凭据及个人限制。socket/PID 不备份，按已核验身份重建。先保持入口关闭和实例停止，缺少归属、ACL 或可靠正数额度时拒绝唤醒。

平台 `inspect` 先核验恢复后的身份、目录和权限，`ensure` 只对已确认归属的授权用途做幂等准备，不能按新用户名或随机 UID 重新认领旧内容；`revoke` 撤销消费者授权但不删除个人/公共文件，也不删除其备份覆盖。Samba FS Provider 仅负责 userdata 用途，state/config/IPC 由 runtime 复用 `compose_run` 的一次性 root 窄路径任务准备，保持应用状态和用户文件分离。基本准备不依赖 hostd；实际正数硬配额和 guard 等已声明资源能力仍必须在受管启动前验证。

只包含 userdata 或重建同名 Home 都不能证明完整恢复；嵌套子卷、外部挂载、配置覆盖路径须有实际内容覆盖证据。公共内容不能算入个人子卷或借撤销开通删除。新通用接口、跨 UID IPC/runtimeguard 及完整恢复仍待实现验收，实施分工见通用[需求](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/userdata-file-access.md)和[计划](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/userdata-file-access.md)。

以下保留原 private registry 与 Btrfs 下载子卷的已确认设计和历史实验，不能扩展为新 userdata 接口或 Samba/cross-UID 恢复已验收。Gopeed 尚未发布，不增加旧 private 迁移，不自动改 Samba Home/Downloads 为子卷，不通过递归修改既有 owner/ACL 修复不匹配的身份。

2026-11-03 用户已明确选择下述受管子卷覆盖方案；该高复杂度具体扩展已确认，不重复征询。已有逐卷格式/恢复内部候选，本机回归通过，临时 Linux/Btrfs 的四模式完整往返、原配额重建和撤销授权保留已通过；正式 Gopeed 整体验收仍未完成。它落实既有 GPD-R-046/R-047，不新增验收要求。已有 Btrfs qgroup 内核测试通过，并不意味着嵌套子卷已被现有备份覆盖。

## 问题与独立修复

现有快照仅捕获 userdata 父卷，Btrfs 不递归包含子卷。backup copy 在可快照环境也先读父快照，不能靠选择 copy 避免遗漏。无快照复制路径还存在准备函数返回时提前恢复服务的问题；这是既有停写契约的缺陷，应直接修复，不需要新增备份方案授权。

在新布局交付前，包含 userdata 的新快照须检查嵌套子卷、外部挂载及逃逸/失效链接，不符合覆盖条件则明确失败，不报告已完整捕获。部署专用快照仍按原约定排除 userdata；现有历史快照无法事后证明原始源树是否被遗漏，不能追认完整。该保护不等于实现完整子卷备份。

## 原 private 候选：复用现有快照与备份，增加受管子卷覆盖

不增加服务或第二份文件归属库。只支持冻结私有文件/限制声明授权的下载子卷，未知嵌套子卷或挂载仍拒绝，不建设任意文件系统拓扑复制器。

1. 在既有 workspace 排他锁和停写事务内，从当前 deployment 与平台 registry 校验每个 storage_id、用途、服务与真实子卷；不是从任意目录扫描结果认领人员。快照侧保存相对用途路径、原平台归属/授权依据、内容捕获编号与限制摘要。subvolume ID/UUID 是当前内核对象，不充当用户身份。
2. 先停写，再分别快照 userdata 父卷和已登记下载子卷。每个子卷快照放在快照根的独立私有目录，父快照始终只读，不往只读卷内塞入内容。全部数据和清单持久化后才写 complete，并恢复原来运行的服务；中断保持现有事务可恢复。
3. 现有 snapshot、send、send-file、copy 都按同一受管清单处理附加内容通道；未知/缺失/重复/越界通道拒绝。copy 可把独立只读子卷内容放回对应逻辑文件位置，备份清单保留恢复子卷所需的最小信息。附加用户子卷首发全量发送，复用现有 userdata 的全量语义，不新增每用户增量祖先链。
4. 恢复保持停机和现有 data restore guard。先在受控暂存区恢复父内容与归属记录，再依清单恢复下载子卷，不从用户名或恢复后的新 subvolume ID 推导人员。copy 恢复到 Btrfs 时在填充文件前创建目的子卷；恢复到其他文件系统时，正数配额无法落实则保持不可启动并明确说明原因，不能把额度清零。
5. 恢复完成后由已确认的宿主限制链核验当前子卷、qgroup 记账及原额度，再允许受管启动。备份自身不承担开启全盘 quota。删除/保留策略只操作本备份清单记录的对象，子卷先删、容器目录后删；未知残留拒绝自动认领或越界清理。
6. 需要新的 snapshot/backup 格式版本，旧执行器明确拒绝新格式；新执行器继续读取原有格式。普通无子卷 workspace 保留现有格式/行为。清单完整性、内容摘要及版本检查进入已有 verify/restore，不另建旁路恢复命令。

### 当前开销与验证边界

文件摘要按顺序读取内容，捕获、传输核验和恢复核验会各自读取数据，增加磁盘 I/O；使用复用的 32 KiB 缓冲，不按整文件或人数分配大内存。全部父/子树冻结后已有释放停写事务的时点，摘要不再读活文件。真实实验数据很小，尚未量化大文件、多用户下的耗时与 CPU/I/O，也未证明真实 Gopeed 后台任务经过普通备份后的自动恢复；后者仍依赖受管实例生命周期接线。

### 复杂度与代价

复杂度高：跨现有捕获、四种传输、校验、删除及恢复入口；需要新格式与旧读取兼容、逐通道失败恢复、恢复后归属及配额核验。好处是保留项目 Btrfs 快照/send 能力与短停写窗口，不会默默漏文件；成本是维护覆盖清单与这些入口的真实回归。新增的清单描述不可重建的备份内容，不同步第二份在线用户/任务库。

更简单的可行替代是“启用个人配额时只允许停机全量 copy”，从原始树复制并在恢复时重建子卷；停机持续到全部文件复制完，snapshot/send/send-file 对这类 workspace 显式不可用。它能降低格式与传输复杂度，但改变现有 Btrfs 备份能力和停机预期，不能未经确认缩小范围。目录大小轮询虽简单，但无法提供已要求的硬配额。

## 已接线的内部候选

- 同一私有文件 registry 在有受管卷策略时使用 v2，保存按用途保留的来源 Module 和最后接受的额度；撤销 grant 不删除该策略，避免取消开通后文件漏备份。没有第二份所有者表。登记方法只能由已停写并验证真实卷/额度的受信生命周期调用，尚未接生产 hostd 的开通动作。
- 含受管卷的 snapshot/backup 使用 v2，普通目录维持 v1。每卷编号由已有 storage_id 与用途生成，物理 subvolume ID 不进入人员绑定。userdata 父快照携带平台记录，独立 user-volumes/<id> 捕获文件；清单校验、内容摘要及送达的 stream 摘要分别验证。
- 原停止事务在全部父/子卷冻结后即可恢复服务，内容摘要随后从只读捕获计算，不在下载期间重新读取活文件。无快照 copy 仍保持全程停写，将逻辑父树中的受管子目录作为空占位并分别传输内容，避免复制两份大文件。
- 四种传输已接内部入口；附加卷均为全量，不加入新的逐人增量祖先链。恢复先完整核对内容/归属，在同一 workspace 旁边暂存重建，复核新目录的内核配额后再替换 userdata。非 Btrfs 对正数配额拒绝，明确 0 可保留普通目录恢复。中断保留既有 restore guard，不自动删除未知暂存数据或放行服务。
- 排除用户文件时同时排除附加卷并生成明确的元数据投影，不改原快照。逐卷回收处理本私有容器内的固定对象；未知目录仍拒绝。当前 Module 仍未启用生产子卷布局或解除资源执行门禁。

## 实施与验收顺序

先完成明确失败与停写保护，再在确认后实施格式/清单及一个本机捕获恢复闭环，随后接四种传输和回收，最后连接 hostd 的私有子卷准备/配额核验。非空普通目录自动转子卷另需明确迁移方案，首轮不执行。验证沿用 GPD-R-038—R-041、R-046—R-048，包含临时真实 Btrfs 中的文件摘要、快照后源修改、copy 与 send 全量往返、缺失清单/内容/归属、恢复后配额及中断不放行。真实 Docker/Provider 与带宽验收仍单独进行。

参考：[当前资源边界](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/docs/architecture/resources.md)、[userdata 文件接入](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/docs/architecture/private-files.md)、[现有 snapshot 契约](https://github.com/anas-project/ANAS/blob/master/docs/reference/contracts/snapshot.md)、[现有 backup 契约](https://github.com/anas-project/ANAS/blob/master/docs/reference/contracts/backup.md)。
