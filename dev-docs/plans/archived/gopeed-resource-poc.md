---
doc_type: plan
status: done
created: 2026-11-03
updated: 2026-11-03
---

# Gopeed 两实例资源实测计划

依据：[需求矩阵](../../requirements/gopeed-resource-poc.md)、[接入提案](../../../docs/architecture/gopeed-integration.md)。仅执行资源实验，不实现 Module。复杂度中：两套无特权 namespace、独立 Gopeed 运行组、限速 HTTP/BT 源与 BT 接收端；不修改宿主网络或既有 Docker。

## 里程碑与需求归属

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M1：限定实验与准备 | GPRES-R-001 | 已完成；本次运行组与进程已停止，47 个既有 Docker 容器三次基线一致 |
| M2：真实负载与采样 | GPRES-R-002、GPRES-R-003、GPRES-R-004 | 已完成；六阶段 416 条样本，8 份下载及 2 份真实做种接收校验通过 |
| M3：结论与证据 | GPRES-R-005 | 已完成；范围内 5/5 通过，证据与文档通过；全仓 catalog 的无关登记错误另记 |

## 基线与执行范围

- 主机：ln，Linux 5.15.0-198-generic x86_64，约 7.6 GiB RAM；准备时 MemAvailable 约 3.3 GiB、磁盘余量约 5.8 GiB。
- 复用官方 Gopeed Web v1.9.3，ELF SHA-256 `8a581d66d1420f9cd188a0cfe1324e26bbaf3270aa251e08158deb685066f208`；Bubblewrap 从历史私有工具目录读取，无系统安装。
- 最终工作区：`/home/whl/anas-gopeed-resource-test-20261103-9c82af`；首轮 `...-7c9e31` 的采样能力差异及清理记录保留。每实例独立 mount/PID/net/user namespace；独立 systemd user scope 计量 Gopeed，源和接收端另组，不使用 Docker 部署。
- 负载：128 MiB 文件，HTTP 4 连接，HTTP 与 BT 各自聚合限源速率 2 MiB/s；HTTP 两任务、BT 两任务、混合四任务；每实例一个 BT 接收端完整取回 128 MiB。空闲前后各 60 秒，1 秒采样，下载完成后另留 5 秒尾部。
- 保护：Gopeed 各运行组 MemoryMax=768 MiB、swap=0，CPU 不限额；源/接收端各 128 MiB；MemAvailable <768 MiB 或剩余磁盘 <2 GiB 时停止本次负载。限制为实验保护，不是发布默认值。

## e2e 执行记录

| 需求 ID | 脚本/用例 | 环境 | 日期 | 结果 |
| --- | --- | --- | --- | --- |
| GPRES-R-001 | `server-gopeed-resource-poc.py` / GPRES-T-001 | ln 最终 9c82af | 2026-11-03 | 通过；独立进程/运行组已停止；47 个既有容器 ID、镜像、StartedAt、RestartCount 前后与独立复核一致；只执行 ps/inspect |
| GPRES-R-002 | 同上与 `fixtures/gopeed-resource/peer.py` | 同上 | 2026-11-03 | 通过；两人分别完成 HTTP、BT、混合 HTTP、混合 BT 四份 128 MiB 文件，8 份文件大小/SHA-256 一致；协议探针同时观察混合阶段 http/bt 均为 running |
| GPRES-R-003 | 同上真实 BT 接收端 | 同上 | 2026-11-03 | 通过；每人经 Gopeed 6882 BT 端口向接收端发送 134217728 字节，接收端完整 SHA-256 一致；API seedBytes 同步增长 |
| GPRES-R-004 | 同上 cgroup、proc、文件分配空间采样 | 同上 | 2026-11-03 | 通过；六阶段 416 条逐秒样本，Gopeed scope 与源/接收端分离；proc RSS/PSS/CPU/I/O、cgroup 内存与匿名/文件页、空间均有原始记录；io.stat 不可用已披露 |

## 实施检查表与阻塞

- [x] 只读预检；独立 user scope 的 CPU/memory/IO accounting 可用。
- [x] 六阶段真实负载及逐文件校验。
- [x] Docker 前后基线、定向清理与证据归档。
- [x] 原始时间序列与汇总复核。
- [x] 需求/计划索引及文档门禁；全仓用例登记错误单独记录，未代其他主题修正。

原始日志与采样放 Git 外的 `test-env/reports/gopeed-resource-20261103-9c82af/` 及远端 evidence；不另建重复验收报告。现有业务共享宿主，不能将整机 I/O 变化全部归因于本实验。本次用户确认范围 5/5 通过，计划归档；正式容量与接入属于后续范围，不能宣称完整项目 CI 全绿。

## 实测结果与审阅结论

测试在新加坡时间 2026-11-03 04:01:49—04:08:59 完成，含准备约 430.5 秒。4 核/4 线程 Xeon E3-1225 v3、约 7.6 GiB RAM，ext4/LVM；主机 MemAvailable 样本最小 3195.6 MiB。实验限制下没有 OOM、重启、余量保护触发。所有阶段沿用同一实例及文件/会话，不能当成互相独立的冷启动结果。

| 阶段 | 秒 | RSS 均值 MiB，A/B | RSS 峰值 MiB，A/B | 单核 CPU 均值，A/B | cgroup 峰值 MiB，A/B | 存储层写入 MiB，A/B |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 全新空闲 | 60.5 | 26.3 / 25.8 | 26.3 / 25.8 | 0.07% / 0.05% | 14.1 / 14.1 | 0 / 0 |
| 同时 HTTP | 69.7 | 30.9 / 30.6 | 31.8 / 31.1 | 2.64% / 2.50% | 149.3 / 149.3 | 132.03 / 132.03 |
| 同时 BT | 73.1 | 93.4 / 93.4 | 163.9 / 163.6 | 3.30% / 3.31% | 253.0 / 252.1 | 134.32 / 134.28 |
| 每人 HTTP+BT | 74.4 | 97.1 / 96.1 | 165.6 / 165.1 | 4.77% / 4.77% | 412.7 / 412.1 | 272.68 / 272.68 |
| 真实做种上传 | 76.7 | 105.6 / 105.0 | 166.2 / 165.5 | 3.00% / 2.97% | 412.6 / 410.8 | 4.16 / 4.16 |
| BT 后空闲 | 61.0 | 165.0 / 164.7 | 165.6 / 165.5 | 0.31% / 0.36% | 398.9 / 398.5 | 0.004 / 0.004 |

每实例 4 个下载结果逻辑共 512 MiB、分配约 512.016 MiB；状态逻辑 128 KiB、分配 120 KiB。做种各发送 128 MiB，进程归因存储层读取分别约 27.34 / 25.52 MiB，不能把缓存命中推导为冷盘无读取开销。两实例 RSS 同时峰值 331.7 MiB，cgroup 同时峰值 824.7 MiB；后者含文件缓存，不与 RSS 相加。

`GPRES-R-005` 审阅：制品、源码、宿主、负载、限额、证据和限制均已记录。此结果只支持受控低速单 peer/单接收端下的开销判断；没有测 512 MiB 限额、大量公网 peer、高吞吐、多文件 torrent、长期留种、正式入口、Docker/其他架构成本或存储饱和时延。计量不混入其他运行组，整机 diskstats 仅作背景记录，不归因于本实验。结果已沉淀到研究 §12 和接入提案资源段。

## 源码、重试与证据

| 实际输入 | SHA-256 |
| --- | --- |
| Gopeed v1.9.3 Web ELF | `8a581d66d1420f9cd188a0cfe1324e26bbaf3270aa251e08158deb685066f208` |
| 实际执行 driver.py / 仓库资源测试驱动 | `ab43a138ef813346ae725d5c0591372289b9227ba9ca8f99b564027980e73958` |
| 实际执行 peer.py / 仓库受控源与接收端 | `b7e73e3c098067e083b5347e01dac106a742ed36dfacf9dd515596a6f27a6778` |
| 128 MiB 合成内容与全部下载/接收文件 | `9b9b57a3158732bac0a5d23798d06326bbe0aabbfbaf778fd2f0981fd59bcd40` |

首次 7c9e31 在首条采样时发现 user scope 的 I/O controller 没有下放，读取 `io.stat` 失败；该次进程全部停止，Docker 基线一致。未改宿主控制器，改为将不支持的字段记 null，保留 proc I/O 计数；以全新 9c82af 状态完整重跑。首轮 driver、日志及失败结果随最终归档保存，未当成 Gopeed 内存/协议缺陷。

远端归档 `/home/whl/anas-gopeed-resource-test-20261103-9c82af/evidence.tar.gz`，SHA-256 `d0d2e172aeefb1684a04745fb50b35434ea4cfc865bf1ffb5c4aa22e2193594a`，251204 字节；取回本地副本摘要一致。包含 416 条样本、汇总、有效配置、协议/上传审计、进程归属、文件摘要、三次 Docker 基线、实际源与首次重试；不含随机 API token。两处私有副本尚不是已发布的共享耐久证据仓库。

结束后按 PID/启动时间及唯一 unit 前缀定向停止本次工作进程；独立复核没有存活 Gopeed PID 或活动测试 scope，47 个容器基线一致。哈希校验后只移除两次实验的 10 份合成大文件，释放约 1.25 GiB，文件摘要仍在 `payload-manifest.json`；应用状态、证据与测试源码保留。没有删除旧隔离 PoC 或业务数据。

## 检查结果

| 检查 | 结果 |
| --- | --- |
| Python 语法检查 | 通过；两份实际执行源与本地源 SHA-256 一致 |
| 本主题独立 catalog 生成/校验 | 通过；1 个主题、1 个 active 用例，包含本次全部 5 个要求 |
| 独立原始证据交叉审阅 | 通过；416 条样本、8 份文件与 2 个接收端、实际协议、scope/PID 归属、无 OOM、文件摘要与 Docker 三次基线一致 |
| `docs:check-requirement-status`、`docs:check-plan-status`、`docs:check-status` | 通过；归档后再次校验索引 |
| `docs:build`、本次文件 `git diff --check` | 通过；站点只有既有的大 bundle 提示 |
| `docs:check-requirements` | 需求覆盖通过：归档前 34 份活动文档、1086 项需求，归档后 33 份、1081 项；全仓 catalog 两次均失败：`modules/mail/access/protocol_test.go`、`modules/mail/dms/access_test.go` 声明未登记的 `MAILACCESS-T-011`。本次未修改邮件主题或代其登记用例，最终日志已保存 |

上述全仓错误不属于本次实验行为结论，不能用本主题独立通过替代全仓门禁。日志位于本地证据目录的 `docs-check-*.log`、`docs-build.log`，前次测试门禁不作为本次通过依据。下一步建议另行测确定的 512 MiB 限额与更高吞吐/peer 规模，不自动扩展本次验收范围或部署生产实例。
