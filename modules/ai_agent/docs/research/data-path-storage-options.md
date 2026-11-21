---
doc_type: research
created: 2026-10-12
updated: 2026-10-13
evidence_as_of: 2026-10-12
---

# AI Agent 数据保存到 DATA_PATH 的方案比较

本研究回答“能否直接把执行卷绑定到 DATA_PATH”。用户已确认任务分支 + PR，以及恢复到能继续正确工作，
不要求 CLI 内部状态还原；本轮只整理设计。结论用于[设计 §5.7](../architecture/orchestration-design.md)，
不是存储迁移或真实宿主验收。DATA_PATH 指当前工作区实际承载持久数据的目录，不是执行机器上的同名变量。

> **2026-10-13 决定**：按 DATA_PATH 与 Incus 同宿主、受管池后端位于 DATA_PATH 下继续设计，暂不实现。
> 当前方案与持久目录/备份流程以[持久化设计](../architecture/persistence-and-recovery.md)为准。下面保留
> 10-12 的方案比较作为选择依据；跨机移交与 raw host path 不在本期选定范围。实际文件系统仍待核验。

## 结论与选择条件

**同一宿主文件系统有可能省掉跨机回传；不同宿主不能只靠 bind mount 共享文件。**

- 同宿主优先评估 Provider 管理的存储池后端位于 DATA_PATH 专用子目录，实例仍只挂自己的受管卷。
- 不同宿主推荐只回传继续工作/发布所需的检查点，不同步 CLI HOME、私有 session 或完整卷。
- 不为这项功能专门引入 NFS、分布式文件系统或常驻同步服务；这会把一次结果移交变成长期存储依赖。
- 10-12 尚未选择宿主拓扑；10-13 已选择同宿主受管池。隔离要求更新为只在 compute 管理的隔离实例
  执行代码，不能在控制面进程或宿主 shell 执行。文件系统、池 source 和备份覆盖仍需实测。

## 上游能力与本仓库边界

| 事实 | 来源 / 影响 |
| --- | --- |
| disk 的 host path 在 Incus daemon 所在宿主解析 | [官方 disk 文档](https://linuxcontainers.org/incus/docs/main/reference/devices_disk/)；客户端主机的 DATA_PATH 不会由远程 API 自动共享 |
| `restricted.devices.disk=managed` 只允许受管池设备；host path 需要不同的权限设置 | [官方 project 配置](https://linuxcontainers.org/incus/docs/main/reference/projects/)；不能只改一个实例的 source 绕过当前租约 |
| `dir` 驱动允许以既有目录为 source | [官方 dir 文档](https://linuxcontainers.org/incus/docs/main/reference/storage_dir/)；上游能做，不表示本项目准入 |
| Btrfs 后端支持专用子卷作为 source，存储位置取决于驱动 | [官方存储概念](https://linuxcontainers.org/incus/docs/main/explanation/storage/)、[Btrfs 驱动](https://linuxcontainers.org/incus/docs/main/reference/storage_btrfs/)；普通目录或同名变量不等于 Btrfs 子卷 |
| Provider 只准入 btrfs/zfs，消费者只能指定卷名与 guest 内路径 | [compute 契约](../../../../contracts/compute/docs/technical.md)、[Incus 技术文档](../../../incus/docs/technical.md)；当前没有 raw host path / DATA_PATH 参数 |
| 当前受管卷位于执行宿主池，删除实例后保留 | 同上；该事实不证明位于 ANAS DATA_PATH 或被其备份覆盖 |
| `computeclient.ExecStdin` 返回 error 而非文件内容，底层 stdout 有 4 MiB 上限 | `internal/computeclient/client.go` 与 `exec.go`；不能把现有秘密注入接口当作已可用的产物下载接口 |

上游文档为 2026-10-12 查阅的 main 文档，只作候选能力依据；选定 Incus 镜像、容器/VM、存储驱动和备份
方式仍需实测。本轮没有创建卷、调整 project 权限、迁移池或挂载路径。

## 同宿主的两种方式

**受管池落在 DATA_PATH 下**：若文件系统与部署边界允许，由管理员/Provider 准备专用存储后端，消费者
仍通过受管卷接口使用。它减少同步需求，也保留现有租约约束；但属于存储供给布局变更，不能在已有池上
直接改 source。实际子卷/挂载点、UID/GID、quota、容器/VM、删除保留行为和备份恢复都需验证。

**直接挂业务子目录**：上游 disk 可以挂宿主目录，但当前 managed-only 契约明确不允许。若以后采用，
需由 Provider 限定到每个作业的受管子目录，不能把整个 DATA_PATH 或任意 source 交给 Agent；它要求额外
宿主路径管理与隔离验证，不是当前配置可直接开启的选项。

把池放到 DATA_PATH 下也不代表可以直接用普通文件复制备份运行中的池；还需保持 Incus 元数据与卷的
恢复一致性。ZFS dataset 名称、Btrfs source 和实际目录可见性不能混用。当前 ANAS 备份通过结论不自动覆盖它。

## 不同宿主的最小方案

只传一次需要保留的文件检查点，发布消费同一份结果：

1. 工作摘要、来源消息 ID、游标、授权、作业状态由控制面存数据库；Git 保留已发布文档/代码。
2. 在关键回合、变更里程碑、取消与发布前保存必要的未发布变更、测试/工具结果和清单；记录基线、序号与摘要。
3. 同一个受控结果通道完成 DATA_PATH 保存和发布移交，不另做全卷、双向或实时文件同步。
4. 保存失败保留唯一远端副本，恢复后重试；确认前不得删除卷或标记“已保存”。从最近已确认检查点重新开始，
   先查证可能已发生的外部操作，不重复执行副作用。

具体传输 API 尚待选择，应先评估租约内受控文件读取或现有作业通信的最小扩展；当前并未实现。
它比完整 session 同步更简单，仍要做路径/大小/归属校验、完整落盘确认和失败重试。
