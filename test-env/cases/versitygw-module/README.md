<!-- Generated from cases.yml by cmd/gen-test-case-docs. DO NOT EDIT. -->

# VersityGW S3 真实协议与恢复验收用例

> 需求来源：[`versitygw-module.md`](../../../dev-docs/requirements/versitygw-module.md)
>
> 实施计划：[`versitygw-module.md`](../../../dev-docs/plans/versitygw-module.md)
> 本文由同目录 `cases.yml` 生成；修改用例后运行 `go run ./cmd/gen-test-case-docs`。

## 覆盖总览

| 用例 ID | 级别 | 需求 ID | 实现 |
| --- | --- | --- | --- |
| `S3-T-001` | e2e | `S3-R-014`、`S3-R-015`、`S3-R-029` | test-env/scripts/server-versitygw-s3-e2e.sh<br>test-env/scripts/server-versitygw-s3-e2e.py<br>test-env/scripts/immich-workspace-e2e.py<br>test-env/fixtures/versitygw-s3-consumer/main.go |

## `S3-T-001` 真实 SDK、两个 Resource、轮换重启与空 workspace 恢复

- 级别：`e2e`
- 覆盖需求：`S3-R-014`、`S3-R-015`、`S3-R-029`
- 需求复核摘要：`sha256:1e4daec377d94aababa969f109d8e41f643958da6a2967867b255f75414f9809`
- 实现复核摘要：`sha256:9ffb57165bbe2f729f47abfcb2ead4f36c4d1de9e047250b9b3e05fadd3f5305`
- Fixture：用户指定 Linux/Btrfs 主机的专属 netns、空隔离 Docker、固定 VersityGW 1.7.0 候选与两个私有 Resource Consumer；官方 AWS SDK for Go v2
- 目标能力：`linux`、`btrfs`、`isolated-docker`、`native-s3`、`go`、`python3`、`bash`
- Oracle 来源：`api`、`return-value`、`error-contract`、`filesystem`
- 有效性证明：`counterexample`
- 有效性证据：真实签名S3请求使用错误和退役Secret、另一principal与冲突owner，须失败且正确对照仍可用；恢复只读取备份前已存在的固定hash对象，不接受匿名健康或新建替身对象
- 超时：`2h`
- 敏感数据：不打印密码、AK/SK、Cookie或完整配置；stdout只含检查名、对象摘要及有限结果

前置条件：

- 用户明确指定测试主机；进入 ANAS_UPGRADE_NETNS_PATH，DOCKER_HOST 指向任务专属 socket/data-root
- 显式设置 wrapper 所需 ANAS_TEST_* 路径、三个已分配私网地址、HTTPS端口与已构建候选镜像不可变 ID
- ANAS_TEST_S3_CLIENT 从列出的固定 Go module 构建；新 workspace /data/anas-s3-workspace-<hex>、报告和备份路径均不存在

执行步骤：

- 原生 ANAS init/apply 创建两个真实 Resource，核对候选镜像 ID 与 CA
- 官方 SDK 验证 bucket/object CRUD、list、range、multipart、presigned URL、错误凭据与跨账号拒绝
- 执行 ensure/inspect、owner冲突、单 principal 轮换及恢复受管Secret；重复apply和重启后复核对象
- 创建一致备份，原 workspace 改名保留；空初始化后恢复、启动并以原Resource客户端读取原对象

可观察断言：

- 客户端25项协议断言通过，TLS验证测试CA/SNI，对象SHA-256一致
- owner冲突明确失败且对照账号仍有效，轮换旧值拒绝，新值及另一账号保持有效
- 重复apply、重启及空workspace恢复后数据、internal IAM、Resource凭据、配置/Secret和deployment metadata一致，运行镜像ID匹配

反例与故障路径：

- 错误SK、跨principal读取与错误bucket owner均拒绝，保留同轮正确账号正例
- 恢复后不能以新建对象或重新生成Resource凭据冒充恢复原对象
- 非Linux/Btrfs、错误netns/默认Docker、非空daemon、非驱动标记路径或候选ID不符，在变更前拒绝

清理：

- 驱动保留明确标记的测试workspace、原副本、备份和0600私有报告供核验；后续仅按该前缀和Compose working_dir停止/回收，不删除其他容器
- 凭据经stdin传给SDK，完整CLI/HTTP输出仅留0700证据目录，不进入Git或普通输出

执行入口：

```bash
bash test-env/scripts/server-versitygw-s3-e2e.sh
```

有效性验证入口：

```bash
bash test-env/scripts/server-versitygw-s3-e2e.sh
```
