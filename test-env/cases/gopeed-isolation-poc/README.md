<!-- Generated from cases.yml by cmd/gen-test-case-docs. DO NOT EDIT. -->

# Gopeed 两用户隔离验证

> 需求来源：[`gopeed-isolation-poc.md`](../../../dev-docs/requirements/gopeed-isolation-poc.md)
>
> 实施计划：[`gopeed-isolation-poc.md`](../../../dev-docs/plans/archived/gopeed-isolation-poc.md)
> 本文由同目录 `cases.yml` 生成；修改用例后运行 `go run ./cmd/gen-test-case-docs`。

## 覆盖总览

| 用例 ID | 级别 | 需求 ID | 实现 |
| --- | --- | --- | --- |
| `GPPOC-T-001` | e2e | `GPPOC-R-002` | test-env/scripts/server-gopeed-isolation-poc.py<br>test-env/fixtures/gopeed-isolation/source.go<br>test-env/scripts/server-gopeed-process-poc.py |
| `GPPOC-T-002` | e2e | `GPPOC-R-003` | test-env/scripts/server-gopeed-isolation-poc.py<br>test-env/fixtures/gopeed-isolation/source.go<br>test-env/scripts/server-gopeed-process-poc.py |
| `GPPOC-T-003` | e2e | `GPPOC-R-004` | test-env/scripts/server-gopeed-isolation-poc.py<br>test-env/playwright/gopeed-isolation-poc.js<br>test-env/scripts/server-gopeed-process-poc.py |
| `GPPOC-T-004` | e2e | `GPPOC-R-001`、`GPPOC-R-005`、`GPPOC-R-006` | test-env/scripts/server-gopeed-isolation-poc.py<br>test-env/playwright/gopeed-isolation-poc.js<br>test-env/scripts/server-gopeed-process-poc.py |

## `GPPOC-T-001` HTTP 与严格 HTTPS 下载

- 级别：`e2e`
- 覆盖需求：`GPPOC-R-002`
- 需求复核摘要：`sha256:6a1de9dce22e845e210971418ff87161d9482bf71d1419a1eaa0912f277c4fb5`
- 实现复核摘要：`sha256:c0f079565b497b5497e0a2e9b3816aa9ce64499263fa60d4bce2867964c1f28a`
- Fixture：用户本轮指定的 ln:2200；普通用户 Bubblewrap 进程沙箱、每用户私有网络/文件系统与 Unix socket、临时 Nginx 回环入口；不创建或修改 Docker 容器
- 目标能力：`ssh`、`linux-userns`
- Oracle 来源：`api`、`filesystem`
- 有效性证明：`counterexample`
- 有效性证据：真实跨用户/匿名请求及原生文件认证失败基线验证反例；使用实际 API、挂载和落盘字节作 oracle，不以退出码或 HTTP 200 单独证明通过。
- 超时：`20m`
- 敏感数据：合成数据；密码/API token/私钥只在 0600 私有文件，不输出到命令行、普通日志或 Git；proxy 的 htpasswd 散列允许仅在隔离挂载内供 Nginx worker 读取。

前置条件：

- 无特权 user/mount/PID/network namespace 探针与端口预检通过，不使用测试 Docker 部署
- GOPEED_POC_WORKSPACE 为本次目录，沙箱无 Docker socket 挂载
- prepare 已执行；凭据仅存私有配置，受控文件/CA/BT 源已就绪

执行步骤：

- 只读记录既有 Docker 容器基线
- 执行两个进程沙箱上的真实协议和隔离断言；保存 API、文件哈希与 namespace 证据

可观察断言：

- 两名用户均从 HTTP/HTTPS 测试源下载，逐文件比较 SHA-256
- HTTPS 使用夹具 CA，未设置 skipVerifyCert

反例与故障路径：

- 错误凭据与匿名请求必须被拒绝

清理：

- 仅按 PID 与启动时间核对本次进程组后终止
- 复核 Docker 容器基线，保留私有原始证据；不安装系统软件、不修改宿主网络或 Docker

执行入口：

```bash
python3 test-env/scripts/server-gopeed-process-poc.py --workspace "$GOPEED_POC_WORKSPACE" run
```

有效性验证入口：

```bash
python3 test-env/scripts/server-gopeed-process-poc.py --workspace "$GOPEED_POC_WORKSPACE" run
```

## `GPPOC-T-002` 受控 torrent 与 magnet 下载

- 级别：`e2e`
- 覆盖需求：`GPPOC-R-003`
- 需求复核摘要：`sha256:eed0e79b638bc6f0becc66c051cf42160c8046067cad86e747742a8c0e902c7c`
- 实现复核摘要：`sha256:c0f079565b497b5497e0a2e9b3816aa9ce64499263fa60d4bce2867964c1f28a`
- Fixture：用户本轮指定的 ln:2200；普通用户 Bubblewrap 进程沙箱、每用户私有网络/文件系统与 Unix socket、临时 Nginx 回环入口；不创建或修改 Docker 容器
- 目标能力：`ssh`、`linux-userns`
- Oracle 来源：`api`、`filesystem`、`network`
- 有效性证明：`manual`
- 人工复核理由：受控 seed 只实现标准握手、元数据与分块，不复制 Gopeed 决策；独立核验 task.protocol、种子块计数与落盘 SHA-256。未自动变异 BT 库，人工复核源码及真实传输证据。
- 超时：`20m`
- 敏感数据：合成数据；密码/API token/私钥只在 0600 私有文件，不输出到命令行、普通日志或 Git；proxy 的 htpasswd 散列允许仅在隔离挂载内供 Nginx worker 读取。

前置条件：

- 无特权 user/mount/PID/network namespace 探针与端口预检通过，不使用测试 Docker 部署
- GOPEED_POC_WORKSPACE 为本次目录，沙箱无 Docker socket 挂载
- prepare 已执行；凭据仅存私有配置，受控文件/CA/BT 源已就绪

执行步骤：

- 只读记录既有 Docker 容器基线
- 执行两个进程沙箱上的真实协议和隔离断言；保存 API、文件哈希与 namespace 证据

可观察断言：

- 两名用户均完成 torrent/magnet，协议为 bt，文件哈希与做种源一致
- 独立 tracker/seed 观察到元数据及块传输

反例与故障路径：

- 无真实块传输或协议不是 bt 时断言失败

清理：

- 仅按 PID 与启动时间核对本次进程组后终止
- 复核 Docker 容器基线，保留私有原始证据；不安装系统软件、不修改宿主网络或 Docker

执行入口：

```bash
python3 test-env/scripts/server-gopeed-process-poc.py --workspace "$GOPEED_POC_WORKSPACE" run
```

## `GPPOC-T-003` 跨入口与跨任务操作拒绝

- 级别：`e2e`
- 覆盖需求：`GPPOC-R-004`
- 需求复核摘要：`sha256:8684b305896cdace89eba1d2e766ff33fb175965df2422d1f455ecf9f1896c2a`
- 实现复核摘要：`sha256:5c3b599a0f68ebf8947f1876b6597d07d304a26b4d9f1cf8b7c31054cc735ede`
- Fixture：用户本轮指定的 ln:2200；普通用户 Bubblewrap 进程沙箱、每用户私有网络/文件系统与 Unix socket、临时 Nginx 回环入口；不创建或修改 Docker 容器
- 目标能力：`ssh`、`linux-userns`
- Oracle 来源：`api`、`filesystem`
- 有效性证明：`counterexample`
- 有效性证据：真实跨用户/匿名请求及原生文件认证失败基线验证反例；使用实际 API、挂载和落盘字节作 oracle，不以退出码或 HTTP 200 单独证明通过。
- 超时：`20m`
- 敏感数据：合成数据；密码/API token/私钥只在 0600 私有文件，不输出到命令行、普通日志或 Git；proxy 的 htpasswd 散列允许仅在隔离挂载内供 Nginx worker 读取。

前置条件：

- 无特权 user/mount/PID/network namespace 探针与端口预检通过，不使用测试 Docker 部署
- GOPEED_POC_WORKSPACE 为本次目录，沙箱无 Docker socket 挂载
- prepare 已执行；凭据仅存私有配置，受控文件/CA/BT 源已就绪
- 可选真实 Web 验证使用两个本机回环隧道、独立 Chrome context 和固定证书 SPKI；GOPEED_POC_EVIDENCE 指向私有凭据与截图目录

执行步骤：

- 只读记录既有 Docker 容器基线
- 执行两个进程沙箱上的真实协议和隔离断言；保存 API、文件哈希与 namespace 证据

可观察断言：

- 列表仅含本实例任务；本人凭据进入他人入口返回 401
- 本人实例查询他人 ID 无任务，暂停/删除不能改变他人任务

反例与故障路径：

- 用 Alice 凭据访问 Bob 入口
- 将 Bob 任务 ID 发给 Alice 实例

清理：

- 仅按 PID 与启动时间核对本次进程组后终止
- 复核 Docker 容器基线，保留私有原始证据；不安装系统软件、不修改宿主网络或 Docker

执行入口：

```bash
python3 test-env/scripts/server-gopeed-process-poc.py --workspace "$GOPEED_POC_WORKSPACE" run
node test-env/playwright/gopeed-isolation-poc.js
```

有效性验证入口：

```bash
python3 test-env/scripts/server-gopeed-process-poc.py --workspace "$GOPEED_POC_WORKSPACE" run
```

## `GPPOC-T-004` 文件、挂载与运行清理

- 级别：`e2e`
- 覆盖需求：`GPPOC-R-001`、`GPPOC-R-005`、`GPPOC-R-006`
- 需求复核摘要：`sha256:079f31996a80a8e985cac5215035413c4339b4e6762fd7c0b6649ce97f825140`
- 实现复核摘要：`sha256:5c3b599a0f68ebf8947f1876b6597d07d304a26b4d9f1cf8b7c31054cc735ede`
- Fixture：用户本轮指定的 ln:2200；普通用户 Bubblewrap 进程沙箱、每用户私有网络/文件系统与 Unix socket、临时 Nginx 回环入口；不创建或修改 Docker 容器
- 目标能力：`ssh`、`linux-userns`
- Oracle 来源：`api`、`filesystem`、`runtime`
- 有效性证明：`counterexample`
- 有效性证据：真实跨用户/匿名请求及原生文件认证失败基线验证反例；使用实际 API、挂载和落盘字节作 oracle，不以退出码或 HTTP 200 单独证明通过。
- 超时：`20m`
- 敏感数据：合成数据；密码/API token/私钥只在 0600 私有文件，不输出到命令行、普通日志或 Git；proxy 的 htpasswd 散列允许仅在隔离挂载内供 Nginx worker 读取。

前置条件：

- 无特权 user/mount/PID/network namespace 探针与端口预检通过，不使用测试 Docker 部署
- GOPEED_POC_WORKSPACE 为本次目录，沙箱无 Docker socket 挂载
- prepare 已执行；凭据仅存私有配置，受控文件/CA/BT 源已就绪
- 可选真实 Web 验证使用两个本机回环隧道、独立 Chrome context 和固定证书 SPKI；GOPEED_POC_EVIDENCE 指向私有凭据与截图目录

执行步骤：

- 只读记录既有 Docker 容器基线
- 执行两个进程沙箱上的真实协议和隔离断言；保存 API、文件哈希与 namespace 证据

可观察断言：

- 最终入口匿名与跨用户访问均拒绝，合法文件字节核验通过
- 每用户 mount/net/PID/user namespace 不同，沙箱内看不到宿主 Home、他人目录或 Docker socket
- 不执行 Docker 变更命令，既有容器 ID/镜像/StartedAt/RestartCount 前后相同；只清理本次进程组

反例与故障路径：

- 固定版原生匿名 /fs 读取作为已知失败基线；标准入口应拒绝同一请求
- 编码越界路径、其他用户保存路径
- 检查其他用户真实文件不变

清理：

- 仅按 PID 与启动时间核对本次进程组后终止
- 复核 Docker 容器基线，保留私有原始证据；不安装系统软件、不修改宿主网络或 Docker

执行入口：

```bash
python3 test-env/scripts/server-gopeed-process-poc.py --workspace "$GOPEED_POC_WORKSPACE" run
node test-env/playwright/gopeed-isolation-poc.js
```

有效性验证入口：

```bash
python3 test-env/scripts/server-gopeed-process-poc.py --workspace "$GOPEED_POC_WORKSPACE" run
```
