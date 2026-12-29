# PostgreSQL 技术实现

本文面向 Module 维护者，记录 `postgres` 当前实现、安全边界和验证入口。用户操作见[中文 README](../README.md)。

<!-- generated:module-identity:start -->
> 状态：当前实现；对应 `18.4.0-r5` / `anas.module/v1`.
<!-- generated:module-identity:end -->

## 依赖的 Module、Capability 与 Contract

| 依赖 | 类型 | 接口/版本 |
| --- | --- | --- |
| `traefik` | Module | — |
| `relational_database` | 提供 Contract | `1.0.0` / `postgres` |

## Compose 拓扑

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_postgres` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-postgres:18.4.0-r5` | `postgres` | 1 |
| `anas_postgres_adminer` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-mirror-adminer:5.5.0` | `postgres, traefik` | 0 |
| `anas_postgres_provision` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-postgres:18.4.0-r5` | `postgres` | 1 |
<!-- generated:compose-topology:end -->

## 配置契约

| 路径 | 类型 | 约束 | 默认值 | 默认来源 | 环境变量 | 输入必填 | 必须解析 | 敏感 | 可编辑性 | 影响 | 作用 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `postgres.adminer_enabled` | bool | — | `false` | `static` | `POSTGRES_ADMINER_ENABLED` | 否 | 否 | 否 | 是 | `container_recreate` | 是否启用 Adminer |
| `postgres.forward_auth_interface` | enum (`auto`, `http`) | — | `auto` | `static` | `POSTGRES_FORWARD_AUTH_INTERFACE` | 否 | 否 | 否 | 是 | `container_recreate` | Adminer 所用认证网关的接口，`auto` 由 Runner 选择 |
| `postgres.password` | string | — | — | `generated` | `POSTGRES_PASSWORD` | 否 | 是 | 是 | 否：`rotate-postgres-password` | `credential_rotate` | 管理员或服务密码 |
| `postgres.username` | string | — | `postgres` | `static` | `POSTGRES_USERNAME` | 否 | 否 | 否 | 否：`migrate-postgres-owner` | `data_migrate` | 数据库管理员用户名 |

参数库存的权威来源是 `module.yml`；CLI 负责合并默认值、类型、required、环境变量映射、敏感性和变更执行器。技术文档不得另造可设置参数。

## 身份与授权数据流

数据库服务不使用目录或 IAM。每个 Consumer 获得独立数据库、角色和生成凭据。

| 能力 | 当前声明 |
| --- | --- |
| Directory / LDAPS | 不支持/不适用 |
| IAM | 不支持/不适用 |
| Group | 未声明 |
| 目录密码回写 | 不支持/不适用 |

当前没有通用的 `anas user/group/password` 子命令。目录型 Module 会按自身机制自动同步；用户、Group 和目录密码应在 Samba AD/LAM 或具备受限 LDAPS password-writeback 的应用中管理，不能用 `anas config set` 或 `env.<KEY>` 冒充目录操作。

## 管理面与 Secret 生命周期

超级用户密码是 Provider 凭据，不是本地管理员。Adminer 启用后使用数据库账号登录。

本 Module 没有由 `anas admin local` 管理的本地账号。Provider 超级用户凭据以 `postgres.superuser` 接入统一生命周期，可用 `anas credential rotate postgres.superuser -w /srv/anas`，或随 `anas credential rotate --module postgres` / `--all` 执行。Resource 账号口令仍不在此轮换范围。

### Secret 边界

- `POSTGRES_PASSWORD`

生成值和 lifecycle-managed 凭据以稳定逻辑键保存在 workspace 的 `.anas/secrets.yml`（`0600`）；它是受权限保护的明文，不是加密保险库。明文不得写入 README、lock、日志或普通 `config list`。本地管理员名称和 Secret 引用保存在不含密码的 `.anas/local-admins.yml`；Hook 只在所需生命周期阶段取得明文。`bcrypt` 类型只向运行配置持久化 hash，`plaintext_on_bootstrap` 类型通过 `.anas/runtime-secrets/local-admins/<module>/<id>.password` 的 `0600` 临时投影交给应用。snapshot/backup 必须把 Secret Store、账号库存和应用数据保持在同一恢复点。

## 数据库支持

本 Module 提供 `relational_database/postgres` Contract，版本 `1.0.0`。

当前扩展组合为 PG `18.4` / Alpine + `vector 0.8.2`、`cube 1.5`、`earthdistance 1.2`，需要的
`shared_preload_libraries` 为精确空值。pgvector 源码归档及 SHA-256 固定在 `postgres/Dockerfile`，
构建时采用通用 CPU 参数；运行时不下载、不编译。服务与 provision 使用同一 `anas-postgres` 镜像。

Resource 投影 `ANAS_RESOURCE_POSTGRES_EXTENSIONS` 为经 Runner 校验的逗号列表。Provider 写入前检查
全列表 allowlist、镜像默认版本、实例 HBA/preload 及已有扩展版本。`earthdistance` 隐式补 `cube`，并
在任何请求顺序下先创建 `cube`；未知、重复或非法输入均失败。普通 ensure 只创建缺失扩展，不运行 ALTER。

就绪先由 Provider 权限检查固定 PG 版本、SCRAM HBA 与 preload，再使用实际应用口令经 TCP 连接，
检查角色无 superuser/createdb/createrole/replication/bypassrls 权限及获授角色成员关系、扩展精确版本，并执行向量距离和
earthdistance 函数。PG 限制普通角色读取 preload 参数，因此该实例级检查由 Provider 完成，不授予
`pg_read_all_settings`。inspect 只读并输出 Contract 的 `exists/ready`；任一实际检查失败退出非零。

`postgres/entrypoint.sh` 复用固定官方入口函数。新装使用 SCRAM initdb；既有目录通过不监听 TCP、
私有 Unix socket 的临时 PG 修改管理员 SCRAM 并原子替换受管 HBA，然后才启动正式 TCP 监听。
普通 Resource 口令由随后的 ensure 重新投影为 SCRAM，管理员凭据从不投影到 Consumer。

## 环境变量所有权

### 导出

—

### 显式消费

—

依赖闭包不会自动授予全部环境变量。敏感值只有在所有权或 `config.consumes` 明确允许时才进入该 Module 的 Hook/容器作用域。

## Hook、变更与回滚

- Hook command: `go run ./hook`
- `credential_rotate`、`data_migrate` 和 `immutable` 禁止普通编辑；声明的生命周期操作必须更新应用持久状态。
- 本地管理员轮换只在 Module handler 成功后提交生成 Secret；失败会保留或恢复旧应用凭据。

PG `after_start` 是消费者启动前的 Provider barrier：等待有上限的真实 TCP 管理员登录后，默认执行
`anas-postgres-extensions inspect`。仅 Runner 在 workspace 停写及 ANAS 恢复点成功后向本次请求传入
`ANAS_POSTGRES_EXTENSION_MAINTENANCE=true` 才运行固定升级；此值不得持久化为普通部署配置。
备份暂停后的补偿仍使用 `compose start` 恢复既有容器，但会在 PostgreSQL Provider 启动后执行同一只读
`after_start` 资格检查，再启动后续消费者。Provider 启动或资格检查失败时立即停止补偿并保留事务供重试；
即使该 Provider 已没有当前 Resource 请求，该屏障仍生效。普通补偿不会取得扩展升级授权。
维护只枚举带 `ANAS relational_database resource` 数据库注释且普通角色拥有的受管库，先检查所有来源，
仅接受 `vector 0.8.1 → 0.8.2` 与已处于目标的库；未知来源在任何升级写入前失败。
0.8.2 的上游升级 SQL 不改函数定义，本路径无需 Consumer 专用索引重建；真实旧 HNSW 索引的普通角色
距离查询已在容器验证。后续版本或其他路线必须重新核对索引维护，不扩大该固定脚本的适用范围。

成功后按实际版本复查；部分跨库操作完成后可重试尚未完成的已知路径。失败时保留服务停止和 ANAS 恢复点，
由 Runner 的既有作业错误阻止不安全自动回退。使用 `anas apply --deployment <原候选ID> -w <workspace> -y`
重试时仍验证原完整恢复点及匹配镜像；其他失败候选不能跨越该保护。移除请求不会 DROP 扩展，卸载仍 retain；
即使所有消费者已移除，保留的 PostgreSQL Provider 制品变化仍须维护保护。PG 大版本迁移不支持。

例外：版本和修订不变、当前与目标部署都没有本地构建镜像，且两个已渲染制品只有 `.env` 中允许列表内的键不同，此时按普通配置变化
重建容器，不取恢复点，`after_start` 只执行 `inspect`。允许列表目前有三项。`TZ`：PostgreSQL 的时区设置来自 `initdb` 写入的
`postgresql.conf`，容器变量不影响已有数据、扩展或服务端程序。`ANAS_FORWARD_AUTH_MIDDLEWARE` 只用于 Adminer 的 Traefik 标签，
`POSTGRES_ADMINER_URL` 只用于控制台打开 Adminer 的链接，数据库入口脚本和 PostgreSQL 都不读取这两项。比较使用磁盘上的两个制品，制品缺失或与记录的摘要不符时仍按维护处理；
备份恢复过程不适用此例外。plan 尚未渲染制品，因此按版本、锁摘要、绑定和设置预判，并在 `postgres_maintenance` 中说明；
Provider 所依赖 Module 的设置变化只提示“可能”（包括只影响 `POSTGRES_ADMINER_URL` 的 Traefik 端口），主机网络探测值的变化无法预判。apply 始终以渲染结果为准。

若 Provider 本身已从当前部署移除，再加入 PG Provider 时不能把 retain 数据视为新装空库。
Runner 在任何容器启动或 Resource ensure 前检查既有 Resource 记录及 `PreviousDeployments` 制品；
发现先前 PG、保留 PG 资源，或无法核对的缺失历史时，会要求先恢复包含该 Provider、匹配镜像及完整数据的
ANAS 恢复点。`--allow-risky`、`--no-snapshot` 和更换 Provider 名称不能绕过；没有 PG 历史或资源记录的
首次安装仍可正常进行。从未有过活动部署的 workspace 没有恢复点，因此允许重试失败的首次部署：每条 PG 资源记录都必须
由失败部署的制品声明，Provider 名称和大版本不变，且版本不低于此前各次失败部署。重试不取得扩展升级授权，仍只执行 `inspect`。
其他情况返回 `postgres_restore_required`。这是保守的容器启动保护，不证明任意手工替换数据或其他恢复范围已经过验收。

上游证据：[pgvector 0.8.2 变更](https://github.com/pgvector/pgvector/blob/v0.8.2/CHANGELOG.md)、
[固定升级 SQL](https://github.com/pgvector/pgvector/blob/v0.8.2/sql/vector--0.8.1--0.8.2.sql)。

普通 `start`/`restart` 在 Compose 探测及 restart 停止操作前核对持久保护，保留
`postgres_recovery_required` 或 `data_restore_incomplete` 前置错误，不包装成通用启动失败。

## 测试与实现位置

- [`main_test.go`](../hook/main_test.go)
- [`module.yml`](../module.yml)
- [`docker-compose.yml`](../docker-compose.yml)
- [`container-e2e.sh`](../tests/container-e2e.sh)：隔离网络/卷的真实 PG 新装、重复 ensure、重启、依赖、
  错误/空口令、冒用管理员、跨库、inspect 只读、缺扩展、retain、旧 trust 及 0.8.1 升级/部分重试。
- [`pgvector-0.8.1.fixture`](../tests/pgvector-0.8.1.fixture)：固定源码的旧二进制测试镜像，仅用于测试。

旧认证迁移测试以 PostgreSQL 原生 `password_encryption=md5` 参数构造旧状态，
并在升级前核对实际 trust 规则、三类旧角色的 MD5 哈希和 0.8.1 扩展版本。
仅加载旧扩展文件不能算作旧认证迁移验收。

```bash
docker build -t anas-postgres:test modules/postgres/postgres
docker build -t anas-postgres:old-vector -f modules/postgres/tests/pgvector-0.8.1.fixture modules/postgres/tests
bash modules/postgres/tests/container-e2e.sh --local-task-fixture anas-postgres:test anas-postgres:old-vector
```

## 当前限制

普通 `config set` 不能安全轮换数据库超级用户密码。

2026-11-03 finance 隔离环境已通过当前候选的原生 amd64 新装、重启、认证、扩展和 preload 漂移测试，
并通过 QEMU ARM64 目标运行的认证、Resource、向量查询、凭据对账及重启数据保留；没有独立 ARM64 主机验收。
amd64 的真实旧 trust/MD5 与 pgvector 0.8.1→0.8.2、旧 HNSW 索引及两个消费者数据保留也已通过。
2026-11-04当前f2镜像与同源h CLI的三种轮换入口、dry-run、旧口令拒绝和注入验证失败后的
事务恢复通过，两个Resource口令及数据均保留；QEMU中的真实ARM64程序也已通过旧trust/MD5、
vector0.8.1→0.8.2、原索引、两消费者及重启保留，未验证独立ARM宿主或ARM整workspace恢复。
制品摘要和剩余发布边界见配套凭据轮换计划。
该结果不证明 Immich、IAM 或任意其他消费者已完成真实主机业务验收。

目标构建前，Runner 为当前 PG workspace 的实际运行镜像建立 workspace/服务专属本地保留引用。Docker 的 containerd 镜像存储可能在构建替换标签后无法按旧 ID 导出；这些固定服务引用随下一次构建更新，不推送、不改动其他部署标签。恢复点仍按不可变 ID 导出无标签 archive，服务停写后才捕获数据。

## 应用目录

Adminer 5.5 的服务器名校验不接受下划线。PostgreSQL 在自己的数据库网络发布 `postgres`
别名，Adminer 默认填写此地址，用户仍须输入独立数据库账号与密码。

人员入口在 module.yml 的 applications 声明，包含中英文文案、稳定 URL 来源、分类与权限事实。
Runner 生成七档 PNG 和 deployment 目录制品，只有显式消费目录的 IAM Module 获得共享文件。
本地认证入口的目录可见规则不保护目标 URL。原生显示限制与真实会话验收见
[目录设计](/architecture/app-catalog-design)。

### 应用图标来源

应用入口的512px PNG由 `applications.icons.source` 声明。`assets/icon-source.json` 保存官方出处、原件摘要、是否重绘及生成输入；官方原件一同保留。`node scripts/application-themes.mjs --check` 校验来源与原始/简约两套包；修改矢量后用 `--render` 重新生成，不在运行时加载SVG或下载外部图片。全站主题沿用共享应用目录，个人主题只影响门户。


### 超级用户凭据与安全传递

构建参数 `PGVECTOR_SOURCE_URL` 可指向同一公开源码包的内部缓存；Dockerfile 的固定 SHA-256 校验保持生效，不允许借缓存替换源码版本。

`credentials.provides` 声明 `postgres.superuser`，复用现有 candidate、停启/就绪屏障、Secret Store 提交和失败回滚。启动入口在 TCP 开放前写入期望 SCRAM 密码；Hook 通过容器内实际 TCP 登录 probe/verify，必要时以容器原启动凭据执行 reconcile。候选密码经 stdin 进入 `anas-postgres-credential`，SQL 通过 psql 的 `\getenv` 读取环境，不把管理员或 Resource 密码放入 argv。若应用内值无法对账，执行失败并由现有事务恢复，不报告部分成功。

密码探针的连接与就绪握手各使用最多 5 秒；就绪检查只执行一次，由调用方处理启动重试，使一次探针保持在 Hook 的 20 秒总预算内。避免在模拟运行或主机繁忙时反复使用 1 秒握手，把已就绪服务误判为不可用。
只读 probe/verify 命令达到该期限时返回 `unavailable`，由现有就绪屏障有界重试，
不将未知口令状态当作匹配或错配。reconcile 修改超时仍报错并进入事务失败恢复。
authority 不可达时，Runner 提供五分钟的重试发起窗口；快速返回不可用不会提前耗尽次数。
已发起的命令仍受单次期限与作业取消约束；服务可达但凭据缺失时保留原来的短重试。
