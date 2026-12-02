<!-- Generated from cases.yml by cmd/gen-test-case-docs. DO NOT EDIT. -->

# Gopeed 两实例资源实测

> 需求来源：[`gopeed-resource-poc.md`](../../../dev-docs/requirements/gopeed-resource-poc.md)
>
> 实施计划：[`gopeed-resource-poc.md`](../../../dev-docs/plans/archived/gopeed-resource-poc.md)
> 本文由同目录 `cases.yml` 生成；修改用例后运行 `go run ./cmd/gen-test-case-docs`。

## 覆盖总览

| 用例 ID | 级别 | 需求 ID | 实现 |
| --- | --- | --- | --- |
| `GPRES-T-001` | e2e | `GPRES-R-001`、`GPRES-R-002`、`GPRES-R-003`、`GPRES-R-004`、`GPRES-R-005` | test-env/scripts/server-gopeed-resource-poc.py<br>test-env/fixtures/gopeed-resource/peer.py |

## `GPRES-T-001` 两实例真实下载、做种与逐组资源归因

- 级别：`e2e`
- 覆盖需求：`GPRES-R-001`、`GPRES-R-002`、`GPRES-R-003`、`GPRES-R-004`、`GPRES-R-005`
- 需求复核摘要：`sha256:24f61ca6969e4a26288b9a24e59a910cf068183525185288e422cfb161e97bec`
- 实现复核摘要：`sha256:799019a9bb91fdcfecca7dafa4a8bb8987cd41ffb0a0d0b3d916805c9845a5d9`
- Fixture：ln:2200 本次私有目录；独立 Bubblewrap namespace 与 systemd user scope，不使用 Docker 部署
- 目标能力：`ssh`、`linux-userns`、`systemd-user-cgroup`
- Oracle 来源：`api`、`filesystem`、`network`
- 有效性证明：`manual`
- 人工复核理由：独立 stdlib BT 接收端核对整文件哈希；人工交叉复核 Gopeed task.protocol、真实上传计数、按 PID/cgroup 归因的时间序列与 Docker 清理，未把运行成功当成性能上限证明。
- 超时：`20m`
- 敏感数据：只用合成内容；随机实例 token 存私有 0600 文件，不进入 Git 或归档，原始计量与日志在 Git 外。

前置条件：

- 用户指定目标，普通用户 namespace 和 cgroup 内存/CPU 计量可用
- GOPEED_RESOURCE_WORKSPACE 指向全新私有目录，已有固定摘要 Gopeed 与只读工具制品
- 目标 MemAvailable 和磁盘余量达到驱动保护条件

执行步骤：

- 只读记录 Docker 基线和宿主、源与脚本摘要
- 建立两个私有 namespace，Gopeed、下载源与接收端分别进入独立 scope
- 每秒采集空闲、HTTP/BT 同时下载、混合下载、真实上传和有历史任务的空闲
- 核对八份下载及两份 BT 接收结果，保存原始计量和汇总

可观察断言：

- 每实例四份文件大小和 SHA-256 与合成源一致
- BT 接收端通过 Gopeed 的 6882 peer 端口取回完整且哈希一致的文件
- 六阶段均有 Gopeed 本进程 RSS/PSS、CPU、I/O 与独立 cgroup 内存时间序列
- 既有 Docker 基线不变，本次进程和运行组停止

反例与故障路径：

- 无接收端实际字节或哈希不符不能宣称完成做种阶段
- 宿主余量不足时停止本次负载，不继续挤占现有业务

清理：

- 仅停止本次唯一前缀的 user scopes 和校验 PID 启动时间的 namespace holders
- Docker 只执行 ps/inspect；保留私有证据，不安装系统包、不修改宿主网络或既有容器

执行入口：

```bash
python3 test-env/scripts/server-gopeed-resource-poc.py --workspace "$GOPEED_RESOURCE_WORKSPACE" run
```
