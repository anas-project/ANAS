<!-- Generated from cases.yml by cmd/gen-test-case-docs. DO NOT EDIT. -->

# Gopeed 四任务布局对照

> 需求来源：[`gopeed-layout-comparison.md`](../../../dev-docs/requirements/gopeed-layout-comparison.md)
>
> 实施计划：[`gopeed-layout-comparison.md`](../../../dev-docs/plans/archived/gopeed-layout-comparison.md)
> 本文由同目录 `cases.yml` 生成；修改用例后运行 `go run ./cmd/gen-test-case-docs`。

## 覆盖总览

| 用例 ID | 级别 | 需求 ID | 实现 |
| --- | --- | --- | --- |
| `GPLAYOUT-T-001` | e2e | `GPLAYOUT-R-001`、`GPLAYOUT-R-002`、`GPLAYOUT-R-003`、`GPLAYOUT-R-004`、`GPLAYOUT-R-005` | test-env/scripts/server-gopeed-layout-comparison.py<br>test-env/fixtures/gopeed-layout/peer.py<br>test-env/scripts/server-gopeed-resource-poc.py<br>test-env/fixtures/gopeed-resource/peer.py |

## `GPLAYOUT-T-001` 相同四任务、等预算的 ABBA 实例布局对照

- 级别：`e2e`
- 覆盖需求：`GPLAYOUT-R-001`、`GPLAYOUT-R-002`、`GPLAYOUT-R-003`、`GPLAYOUT-R-004`、`GPLAYOUT-R-005`
- 需求复核摘要：`sha256:f7e5c98b9ae2d66f73c1338429be1d5136955a077ef8d6c6be48927a09a9f8d3`
- 实现复核摘要：`sha256:59f1bd34479d7837491741d73eb8c3fd79a62481d7c97b908b5ce7531407291d`
- Fixture：ln:2200 本次私有 workspace；独立用户 namespace/cgroup，不使用现有 Docker 部署
- 目标能力：`ssh`、`linux-userns`、`systemd-user-cgroup`、`cpu-affinity`
- Oracle 来源：`api`、`filesystem`、`network`、`runtime`
- 有效性证明：`manual`
- 人工复核理由：受控 BT 源与 Gopeed 协议实现独立，文件逐项 SHA-256 校验；人工复核源端实际速率、四任务同时进展、运行组和 PID 归因，以及原始样本与整组聚合，不以单一成功退出码断定公平或性能上限。
- 超时：`20m`
- 敏感数据：合成文件；随机 API token 仅保存在各轮 0600 私有文件，不写 Git、不进证据归档。

前置条件：

- 固定摘要 Gopeed Web v1.9.3 与普通用户 namespace 可用，至少四个逻辑 CPU
- GOPEED_LAYOUT_WORKSPACE 为本次新目录，驱动和依赖夹具已传入
- 源和输出所在文件系统有保护阈值以上的余量

执行步骤：

- 生成相同四份不同内容/不同 infohash 的种子与受控源
- 按四实例、单实例、单实例、四实例依次运行空目录轮次
- 设置相同总内存、PID、CPU affinity 与总源速率，并读取实际限制
- 四任务建立源连接后释放屏障，核对稳态窗口四任务均在运行
- 保留逐实例与整组原始样本、任务状态、源速率、文件哈希及清理结果

可观察断言：

- 两布局各完成两轮，16 份下载大小与对应源 SHA-256 一致
- 总内存 1536 MiB、swap=0、总 pids 256，相同两 CPU affinity，每任务 2 MiB/s 源上限
- 屏障后第 15 至 55 秒至少 30 个样本中四任务同时 running 且下载进度介于零和总大小之间
- 源运行组不混入 Gopeed 内存、CPU 与 I/O 计量
- 开始时记录的既有 Docker 容器逐项不变，外部作业新增容器保留差异；所有本次进程与运行组停止

反例与故障路径：

- 单实例实际只运行两个任务时稳态并发断言失败
- 内存限制或实际 CPU affinity 不符时不得继续对照

清理：

- 仅停止本次唯一前缀的 scopes，校验 namespace holder PID 启动时间后定向终止
- 每轮核验后删除本轮合成输出以恢复磁盘余量，保留文件摘要；不清除全机缓存
- 只读核对既有 Docker，保留私有证据

执行入口：

```bash
python3 test-env/scripts/server-gopeed-layout-comparison.py --workspace "$GOPEED_LAYOUT_WORKSPACE" run
```
