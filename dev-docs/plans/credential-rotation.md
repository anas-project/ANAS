---
doc_type: plan
status: implementing
created: 2026-09-04
updated: 2026-12-02
---

# 凭据轮换覆盖面实施计划

验收依据是[凭据轮换覆盖面与语义要求](../requirements/credential-rotation.md)的需求矩阵；设计
依据是[凭据库存与 deployment 驱动轮换设计](../../docs/architecture/credential-rotation.md)；
发现来源是[凭据轮换机制审查](../reviews/2026-09-04-credential-rotation-review.md)。

**当前状态：M4 已完成（amd64，2026-12-06 nans 复验）；整体仍实施中，其余里程碑未开始。**
已实现的事务型轮换器不在本计划范围内——本计划只补它覆盖不到的部分。

排序原则是**先修表述、再补声明位、最后动认证基线**：前两者风险低且能立即减少误解，最后一项要
动运行中部署的认证方式，必须有 e2e 兜底。

## 1. 需求归属与状态

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M0：表述修正与差异记录 | R-008、R-009、R-013 | 未开始 |
| M1：资源凭据声明位与两侧契约 | R-001—R-005、R-016—R-018 | 未开始 |
| M2：compute 客户端证书接入 + `lease_secret` 专属命令 | R-006、R-007、R-015 | 未开始 |
| M3：跨类清单与轮换时效 | R-010、R-011 | 未开始 |
| M4：PostgreSQL 认证基线修正 | R-012、R-014 | 已完成；amd64，2026-12-06 nans 当前源码复验 CLI 三入口轮换、旧 trust/MD5→SCRAM 与扩展迁移通过；注入失败恢复沿用 2026-11-02/04 finance 证据；共享升级往返另见升级计划 |

覆盖统计：18 项需求全部有且只有一个里程碑归属。

## 2. M0：表述修正（低风险，先做）

- 把 `internal/runner/credential_plan.go` 的阻断原因从 `"... is not reconcile"` 改为同时承认
  `overlap`；
- 修正[命令契约](../../docs/reference/contracts/commands.md)中 `--all` 只选 `reconcile` 的表述；
- 补写 `--module` 与 `--all` 对 manual 目标处置相反的说明；
- 在 PostgreSQL 相关文档区分本次 SCRAM 认证前置修复与尚未交付的统一口令轮换。

这一组不改行为，只消除误解，因此不需要 e2e。

## 3. M1：资源凭据的声明位与两侧契约

- `spec.credential` 增加 `rotation_mode`，复用既有四档的校验；
- 定义**两侧**生命周期。provider 侧 reconcile 之后必须用新凭据**实际登录一次**——`ALTER ROLE`
  没报错只证明 SQL 执行了。consumer 侧默认取「以新投影重新激活后 healthcheck 通过」，不强制每个
  消费者写 verify 处理器；重新激活在提交之前发生，证据来得及用；
- 补齐“生成新值”的触发——今天 `secrets.Ensure` 见到已有值即返回；
- 在两侧契约可用之前，库存继续把资源凭据报告为 `unsupported`。

## 4. M2：compute 的两条凭据

同一资源内模式不同，是 M1 那条“不得一刀切”的第一个真实用例：

| 凭据 | 模式 | 验收要点 |
| --- | --- | --- |
| 客户端证书 | `overlap` | 轮换期间运行中实例不被杀掉 |
| `lease_secret` | **专属命令** | 它不是凭据——轮换改变的是已发布 URL 而非认证材料。不进凭据通道、不被 `--all` 选中 |

## 5. M3：跨类清单

只读视图，合并五类展示，标注类别、轮换入口与上次轮换时间。**不合并执行路径**——本地管理员轮换
要改活动系统账号、配置参数轮换要走 plan/apply 守卫，塞进同一事务会让失败恢复无法推理。

## 6. M4：PostgreSQL 认证基线

2026-10-03 协同说明：[relational_database 扩展计划](archived/relational-database-extensions.md)依赖本节的安全认证
基线。新装/既有 HBA 修复可提前作为独立子项交付，不必等待 compute 或跨类库存工作全部完成；资源口令
轮换仍由本主题验收。`CRED-R-012`、`CRED-R-014` 的归属不变，认证子项不代表完整轮换已交付。

已定走 (a)：`postgres.password` 由 ANAS 生成而非用户指定，因此必须与其他生成凭据同标准——可单独
轮换、也可随 `--all` 轮换。这使修正 `trust` 基线成为**前置条件**而不是备选项。必须验证改基线后
既有部署仍能启动，且 provider 的资源账号创建路径不受影响。

2026-10-03 落地子项：`modules/postgres/postgres/entrypoint.sh` 在正式 TCP 监听前完成新装/既有目录的
SCRAM HBA 和管理员口令投影；Provider ensure 为普通 Resource 角色写 SCRAM 并使用实际口令连接验证。
普通应用不得具有数据库特权或任何已授予角色成员关系。管理员凭据仍为 Provider 私有，Secret 键不变。
`postgres.password` 接入跨类库存与完整轮换事务没有在本任务扩张实现，仍待本主题后续验收。

隔离 Linux amd64 Docker 的历史基线已验证新装、旧 trust 数据目录替换镜像后启动、正常 Resource 建库、错误/空口令、
冒用管理员、跨库拒绝、只读 inspect 不改口令及重启。复用脚本
`modules/postgres/tests/container-e2e.sh --local-task-fixture`；真实服务器入口为
`test-env/scripts/server-relational-database-extensions-e2e.sh`，强制现有隔离 Docker daemon guard。
工作区未找到可定位的专用测试服务器 target，真实 ANAS apply 和一致恢复仍待验收，不记录为服务器全绿。

## 7. CI 门禁

本轮 PG Hook 定向单测、脚本语法检查及隔离 Docker 认证/扩展测试通过；未 git 提交，未跑真实主机门禁。
已实现的事务型轮换器不在本计划范围内，它的门禁记录也不算本计划的证据。

文档门禁也**没有 CI 记录**：本计划与要求文档随 `a4c4d0c`（2026-09-07）加入，而 GitHub CI 在 master
上最近一次运行是 `5306b63`（2026-09-05），其后的提交均未推送。只有本地记录：`6823232` 的提交说明记载
`docs:check-requirements`、`docs:check-requirement-status`、`docs:check-plan-status` 与
`docs:check-status` 通过，2026-09-13 在该提交上复核一致。

## 8. e2e 执行记录

| 需求 ID | 脚本 | 环境 | 日期 | 结果 |
| --- | --- | --- | --- | --- |
| R-006 | 待新增 `test-env/scripts/server-resource-credential-rotation-e2e.sh` | compute 租约 + 运行中实例 | — | 待执行 |
| R-010 | 待新增 `test-env/scripts/server-credential-inventory-e2e.sh` | 五类凭据齐备的部署 | — | 待执行 |
| R-012 | `postgres-rotation-native.py`、`postgres-rollback-native.py`，见文末基线；2026-12-06 `pg-rotation-cli.py` | finance 隔离 amd64，原生 ANAS CLI 与两个真实 Resource；ARM64 为 QEMU；2026-12-06 nans 当前源码 | 2026-11-02—03、2026-12-06 | 2026-12-06 nans 三入口 dry-run/实际轮换/Resource 保持复验通过；amd64 单项、模块、全量轮换及 dry-run、旧口令拒绝、失败回滚通过；ARM 启动/健康、Resource、探针/轮换与重启数据保持通过，详见 f2 基线 |
| R-016 | 待新增 `test-env/scripts/server-resource-credential-rotation-e2e.sh` | 登录测试挡住「ALTER 成功但连不上」 | — | 待执行 |
| R-018 | 待新增 `test-env/scripts/server-resource-credential-rotation-e2e.sh` | 消费者未拿到新值时 healthcheck 失败并回滚 | — | 待执行 |
| R-014 | `modules/postgres/tests/container-e2e.sh --local-task-fixture`；服务器包装 `test-env/scripts/server-relational-database-extensions-e2e.sh` | finance 原生 linux/amd64，PG18.4/Alpine，旧 trust→SCRAM及Resource账号创建 | 2026-10-03 | 本地及finance原生amd64真实trust/MD5→SCRAM通过；ANAS新装/重复apply/重启通过 |

## 9. 文档同步

| 文档 | 需要的变更 | 状态 |
| --- | --- | --- |
| [凭据轮换覆盖面与语义要求](../requirements/credential-rotation.md)、[凭据库存与 deployment 驱动轮换设计](../../docs/architecture/credential-rotation.md) | `lease_secret` 不走凭据轮换通道、改用专属命令（`CRED-R-007`、`CRED-R-015`），去掉旧的 `migrate` 答案 | 已完成（`6823232`） |
| [Incus 宿主供给与镜像烘焙](../../docs/architecture/incus-host-provisioning.md) §5.1.3.2 | 表中 `lease_secret` 仍写 `migrate`，与 `CRED-R-007` 及同文后面「专属命令，不走凭据轮换通道」的结论矛盾 | 未开始 |
| [部署与配置命令 JSON 契约](../../docs/reference/contracts/commands.md)与英文镜像的 `credential` 一节 | M0：改正「`--all` 只选 `reconcile` 目标」，写明 `--module` 与 `--all` 对 manual 目标的处置相反；M3：跨类清单落地后改写 `list` 的接入范围说明 | 未开始 |
| `postgres` 的 README 与技术文档（中英文） | M4：说明 SCRAM 新装/既有认证迁移、普通角色真实检查和完整轮换未交付边界 | 已完成（本轮工作树，未提交） |
| `docs/developer/module-development.md` 的 `resources.requires` 示例与 Contract 技术文档（`contracts/*/docs/technical*.md`） | M1：`spec.credential` 增加 `rotation_mode` 与两侧生命周期 | 未开始 |
| `contracts/compute` 的 README 与技术文档（中英文） | M2：客户端证书 `overlap` 与 `lease_secret` 专属命令的轮换语义 | 未开始 |
| [英文架构索引](../../docs/en/architecture/index.md) | 按文档标准 §2 至少补凭据轮换设计的英文摘要；目前没有条目 | 未开始 |

## 10. 待决

- 两侧生命周期契约中 consumer 侧 verify 的调用时机（激活屏障之前还是之后）。

2026-10-03 补充原生主机证据：finance专用daemon native-pg-r4完成真实trust HBA、三角色旧MD5
到全SCRAM迁移和普通Resource登录；ANAS新装、重复apply、重启与Immich/Authentik实际共享
消费者也通过。证据见[实施核对](../../modules/immich/dev-docs/plans/immich-module.md#执行记录归并)。
仅交付本任务所需PG认证前置子项；完整跨类凭据轮换、消费者接线与本计划其他里程碑不因此完成。


## 2026-11-02 发布标准复核

评审基线：`master` `6e6a777ed6e9765ad2aca4222851b7a5ed1dd4ac` 加本轮评审工作树，postgres `18.4.0-r5`；目标为 manifest 既有范围的 release、linux/amd64 与 linux/arm64。

PostgreSQL 当前结论：不通过发布评审。CRED-R-012 仍未实现：manifest 的 apply 文本为 rotate-postgres-password，但没有 credentials.provides 接入，Provider 也只有 ensure/inspect，不能单独或随 --all 执行既定轮换。CRED-R-014 的真实 trust/MD5→SCRAM 及共享 Consumer 历史通过继续保留，不把认证前置项算作完整轮换交付。

另确认发布检查表 §6 缺陷：entrypoint 的 --set=admin_password 和 Resource provision 的 --set=resource_password 把密码放进 psql argv；admin_sql 直接透传参数。关闭 SQL 日志不消除 argv 明文，未声称真实凭据已经泄露。

本轮 PG Hook/vet、双架构 hook bundle、静态 Compose 通过；扩展生命周期的历史升级、失败/SIGKILL 和匹配恢复不因此作废。完整根 Go 测试有三组 Runner 因 macOS 缺少所需 Linux 文件系统失败，Linux 门禁和当前真实版本往返升级仍需补验。下一步先修传密路径，再完成既定 CRED-R-012 和对应真实轮换/失败恢复；不以新装容器重建代替凭据事务。

本轮未发布 bundle 的源码上下文 `sha256:a1e01db70025ab7eacdd033ef74e0b25d453a913d630816b41e2f8b63e91863a`，内容 `sha256:cc3593f7958210919bc6e1c116df187e1bb6dfaab06e2050a4aea5e0f5202f96`，tar SHA-256 `e170e1cee3c4853ad8abcfe54a9388e7f5964a6a0d11b076d994a80ad213ac58`。由 `package-module --platform all` 生成；内容包含双平台 hook，不代表容器构建/运行验收。该输入基线不含随后本轮计划及链接整理。

审查发现与后续顺序见[七模块发布评审](../reviews/2026-11-02-seven-modules-release-readiness.md)。本轮原始日志、反例及包保存在 `/tmp/anas-release-review-20261102/`；它是本地临时证据，不是共享耐久归档。关键撤权及传密代码清单 `reviewed-source-sha256.json` 的 SHA-256 为 `e0dd189514427f3378318ccec68393c8c92a6656668a92203f90358f0955c8c2`。未执行本轮真实服务器 E2E，也未将历史通过自动计给当前候选。

## 2026-11-02 PostgreSQL 轮换实现与 finance 候选（进行中）

CRED-R-012 已补实现：`postgres.superuser` 通过 `credentials.provides` 接入现有单项、`--module postgres` 和 `--all` 轮换事务；Hook 的 probe/reconcile/verify 使用容器内真实 TCP 登录，期望密码经 stdin 传递。启动和 Resource provision 的 SQL 使用 psql `\getenv`，移除密码 argv。此实现尚不能记作完整验收通过，仍需真实轮换、旧密码拒绝、共享 Consumer 与失败恢复证据。

Hook 回归通过；finance 隔离 Docker 的 amd64 正式 Dockerfile 构建通过，镜像 index 为 `sha256:607a6eeac517c6c79b229fd57f7db76771ad70c2eb08ef262cb2395cc5284d3c`，日志 `/home/whl/anas-release-test-20261102/build-postgres-attempt3.log`。公开基础镜像和 pgvector 下载分别遇到 EOF 后，使用公开基础镜像归档及同源码缓存重试；pgvector 固定 SHA-256 校验仍生效。

Linux 全量 Go 首轮未通过：源包漏含 `api/openapi.yaml`、非 root 环境的目录/临时存储权限及共享构建超时等均有失败记录；补文件后在任务私有网络和挂载命名空间重跑相关包。不得把本地 Hook 通过或镜像构建算作 Linux 全量门禁通过。

2026-11-02 finance 当前 amd64 镜像的 `modules/postgres/tests/container-e2e.sh --isolated-server`（未指定旧镜像）通过：真实 probe/reconcile、旧口令拒绝、陈旧引导口令无法对账时拒绝、重启恢复、新装/重复 ensure/重启、普通角色 SQL、vector/cube/earthdistance、错误口令、跨数据库拒绝、inspect 不改角色、保留扩展及数据。日志 `/home/whl/anas-release-test-20261102/postgres-container-current.log`。此轮不含旧 0.8.1/trust 迁移子矩阵，也不等于 ANAS `credential rotate` 单项/`--module`/`--all` 事务已经通过。

2026-11-02 finance 原生 ANAS CLI 三种轮换均通过：`postgres.superuser`、`--module postgres`、`--all`。各自先验证 dry-run 不改值，再验证实际事务激活新密码、TCP 拒绝旧密码；两个真实 Resource 的独立密码及预存表记录均保持有效，清单显示 superuser 可轮换。CLI SHA-256 `a68e14d2b2479f244fc7e5d699e48d30daf4e3b400a159a4ed7270ded4d4fa6d`，候选镜像同上。私有驱动 `/home/whl/anas-release-test-20261102/postgres-rotation-native.py`，报告 `/data/anas-pg-rotation-1102.reports/report.json`，日志 `postgres-rotation-native.log`。该证据关闭 CRED-R-012 的 amd64 正常轮换子项；失败事务恢复及当前 ARM 镜像运行仍待补验，不据此关闭整个要求或计划。

同一候选的真实失败恢复已通过。仅该夹具的 Docker 包装器在第二次原生密码 probe 已返回 match 后，向验证屏障注入一次 mismatch；没有跳过数据库变更或模拟数据库恢复。CLI 拒绝候选、恢复前一部署和密码，Secret Store 整体字节不变、事务关闭，两个 Resource 的凭据及预存 SQL 数据仍有效。报告 `/data/anas-pg-rotation-1102.reports/rollback-report.json`，私有驱动 `postgres-rollback-native.py`、日志 `postgres-rollback-native.log`。CRED-R-012 的 amd64 正常事务与失败恢复均已有真实证据；当前 ARM 候选仍未运行，整个计划其他跨类要求不受此子项结论替代。

### 2026-11-03 当前 ARM64 构建与运行补验

正式 Dockerfile 的 linux/arm64 构建通过（1916.03秒），
`postgres-arm64-current-1103-result.json` passed=true。导出制品
`/home/whl/anas-release-test-20261102/postgres-arm64-current-1103.tar`
为117940224字节，SHA-256
`264867bd97673578566b094175d0afae228b763eef984d48c0b2666a8d35eb5b`；
配置摘要 `sha256:d3cab505b49eaec7d9c585b9a50620d28e31c033a4dc4a4154eb0ba3bf3d29ca`，
实际配置为 linux/arm64。Dockerfile、entrypoint、extensions、credential 四个运行源文件
与当前本机逐字摘要相同；源码摘要保存在该 result JSON。

finance 是 x86_64；跨架构 RUN 使用本任务 BuildKit 自带的 QEMU，没有注册全局 binfmt。
首轮在同时进入私有挂载命名空间后被旧 netns 文件守卫拒绝，尚未编译；b 构建以进入前
核验的 namespace inode 验证后通过，不放宽目标隔离。

实际 ARM 程序检查仍未通过。a 运行脚本把3秒 libpq 连接预算传给了引导阶段，初始化
连接超时；b 改为30秒测试预算后仍在TCP连接超时退出2，248.92秒，不能声明扩展、
轮换或 ARM 健康通过。产品 `credential.sh` 原有5秒预算未修改。证据分别为
`postgres-arm-native-1103-result.json` / `postgres-arm-native-1103.log` 与
`postgres-arm-native-b-1103-result.json` / `postgres-arm-native-b-1103.log`，均在 finance
本任务目录。尚未判定是模拟运行限制、共享宿主压力还是产品路径问题；下一步补明确
运行阶段和最小启动/健康诊断，保留 amd64 已通过结论，M4 继续实施中。


### 2026-11-03 ARM64 运行复验进展（c/d）

用户确认无可用的独立 ARM64 Linux 主机，继续在 finance x86_64 上以任务专属 BuildKit/QEMU 执行 ARM64。正式镜像和四个产品文件摘要仍以上节记录为准，不修改宿主全局 binfmt。

c 轮修正测试环境把 `PGCONNECT_TIMEOUT` 提前带入 bootstrap 的问题后，原生 entrypoint 成功启动、Unix/TCP 就绪通过、postmaster PID 与实际子进程一致、运行 UID 为 postgres；PG18.4、正确密码、普通 Resource 创建、vector/cube/earthdistance 版本及向量查询通过。c 轮随后错误地要求 photos 账号不能连接系统库 postgres；既有判据及 `container-e2e.sh` 验证的是两个 Resource 之间不能互连。此断言为新脚本错误，不据此添加或修改产品权限，也不删除失败记录。

d 轮改为 photos/otherapp 两个真实 Resource，要求跨库负例明确返回 `permission denied for database`，错误密码负例明确返回 `password authentication failed`，不再接受任意非零退出码作为这两项通过。两个 Resource 的自身读写、跨库拒绝、第一账号原数据保持均通过。管理员旧值 probe、reconcile 新值和新值实连也已成功；后续探针断言失败，尚未执行到重启。`postgres-arm-native-d-1103-result.json` 为 `passed=false`、`native_health_passed=true`，314.72 秒。e 轮增加有限类别返回值与就绪耗时记录，以定位失败，不放宽断言或产品超时。

这纠正此前将历史运行写为 ARM64 的表述：既有 2026-10-03 主机记录为原生 amd64，不把它计作当前 ARM64 通过。当前两轮失败日志及驱动继续保留于 finance `/home/whl/anas-release-test-20261102/`，计划仍不完成。


e 轮已定位真实探针缺陷：旧密码实际被数据库拒绝，但 `probe` 返回 `unavailable`；同一时刻 `pg_isready -t 1` 退出 2，`-t 5` 退出 0，均约 1 秒余。原实现的五次 1 秒握手会全部超时，并不能累计出一次完整握手。新实现与 psql 使用相同的 5 秒握手预算，只检查一次，由现有调用方负责启动重试，最多三次连接/握手仍在 Hook 的 20 秒命令预算内。没有更改认证规则或把失败计为通过。产品修复 SHA-256 `162590a8aeb839ec8a4e0148169cd12ae3e0f74dac430c571443ff1feb05f19b`；公开增量38（7文件、8,816字节）SHA-256 `ab93add6ede3ec3be34e60d9ab8776f75169d3dfabc774df2fe6fdd02f99cec0`。Hook Go 测试与 vet、shell 语法通过，正式双架构重建/目标运行待 f2 轮完成。

f 轮在正式 amd64 构建阶段由执行者主动停止：预先发现新驱动把 containerd 镜像 ID 与 config digest 直接比较，二者在本任务 Docker image store 中并不相同；该断言尚未执行。`postgres-rebuild-f-1103-aborted.json` 保留原因，未给出验收结论。f2 同时记录归档的 manifest/config digest，并验证 Docker 实际 ID 对应其一，再以该不可变 ID 测试；不跳过制品来源校验。


f2 轮正式 amd64/arm64 镜像均构建通过，ARM64 目标运行全部通过：5秒就绪修复后旧密码 probe 正确返回 mismatch，新值 match，陈旧 reconcile 拒绝，重启后旧启动值恢复、新旧密码判定正确，photos/otherapp 原数据与跨库拒绝保持。原生目标运行383.9秒；amd64完整容器回归仍执行中。正式源文件除 `credential.sh` 外与上一基线相同，两个归档分别为 `postgres-amd64-f2-1103.tar`（120,119,296字节，SHA-256 `87aeeeeed999c5844433e923b6bd1f56b10a4019ad178ad181032fdd766ad7a8`）及 `postgres-arm64-f2-1103.tar`（117,941,248字节，SHA-256 `1a5795d1b7ea12be480bdfad1f2523546b746af1c83b107143a7c6dfdfcb7ddb`），均位于 finance 任务根目录。未把这些运行子项等同于旧 trust/vector 迁移或完整主题完成。


f2 最终 `passed=true`、`finished=true`（988.74秒）。amd64 也通过完整 `container-e2e.sh --isolated-server <immutable-id>` 的新装/重复 ensure、实际 probe/reconcile、旧值拒绝、重启恢复、扩展依赖/版本、普通角色/错误口令/跨库拒绝、只读 inspect、不支持扩展和角色越权负例、preload drift 拒绝及恢复后数据保持。未传旧 vector 镜像，本轮没有执行旧 trust/MD5 + 0.8.1→0.8.2 分支，不能误记该分支通过。

正式 amd64 manifest/Docker ID `sha256:5454df534880a0f9dbb3d62424838b8a882e841b7fcde1a8f682d05aca6827fe`，config `sha256:5ba02d346d3c992bc1862ee4e5624854c0568d1ad6e693480aa4629c8a36247f`；ARM64 manifest `sha256:8fa8afa58864a874efc7cefc7e9352ee44e51de597884f24b832b176c14bda90`，config `sha256:58a3333434097fde8845f634b4f1734cded97d509a63f71cb7f6746c201ba92a`。原机诊断和最终证据归档 `/home/whl/anas-release-test-20261102/archives/20261103-postgres-current-f2.tar.gz`（28,063字节，SHA-256 `5a7186ef69e3b7c8fce35c7ba011033f0bc35adc38edcce3f7ce6b66d6bae4c8`），含 c/d/e 失败、f 主动中止原因、f2 驱动/构建与两架构原生日志及公开源码增量38。没有将私有原始日志传回本机。


2026-11-03 PostgreSQL旧夹具首轮在下载固定pgvector0.8.1公开源码时URLError，11.28秒结束，未构建或启动数据库，不是MD5/升级断言失败。原结果 `/home/whl/anas-release-test-20261102/postgres-legacy-probe-1103-result.json` 保留，临时凭据文件不存在。已由本机取得官方固定源码123177字节，SHA-256 `a9094dfb85ccdde3cbb295f1086d4c71a20db1d26bf1d6c39f07a7d164033eb4`，按既有源码授权补缓存后重跑b，尚不修改原夹具或宣称旧数据迁移通过。

本机共用维护故障Hook测试已修复仅编译main.go而遗漏当前credential.go的测试编排；以实际Go1.26.10编译所有非测试伴随源码，40项驱动检查39通过/1原有平台跳过。未改PG产品行为或降低维护失败/暂停/重试断言；完整真实旧认证/扩展与CLI当前候选复验继续待完成。


PostgreSQL原夹具b轮取得明确反例：真实trust存在、vector=0.8.1，但 `SHOW password_encryption` 为scram-sha-256，重置后的管理员哈希也非MD5；因此没有构造既定旧认证状态。712.61秒结束，临时容器和凭据文件清理通过。原夹具源码 `0f12f2d77b7874b3c9e5b1d13c45965eee67c33bf0b15aff74e66c83ba053558`，镜像manifest `6aa60e88acb0e2e7c9376ff3873daab282bee07262b239cf21afce169e6409df`、config `9093971a1cb37096ee3141800fc11967d22b6d011b3eab39e89d27ba69a65401`，b轮归档为 `postgres-legacy-original-b-amd64-1103.tar`，SHA-256 `19c3c807450ec49914d8b05570008c83eed0dd1b8697b10e6828cb4315b83383`。原反例结果 `postgres-legacy-probe-b-1103-result.json` 保留，不能把它算产品迁移失败或通过。

现仅修测试旧镜像CMD为postgres/password_encryption=md5，保留真实0.8.1二进制和trust，并仍要求实际旧角色哈希MD5。夹具新源码 `f91abd1df856e99101991c75ecb2736c8bf192d76ec2bd9520052eec62815d39`；公开增量42为4文件/6190字节，SHA-256 `bac9bc2d31341c0398ebe7bebbaa894a619c8cb4c702673a907fe20017940771`。c轮先证明旧状态，再对当前正式f2 amd64镜像 `sha256:5454df534880a0f9dbb3d62424838b8a882e841b7fcde1a8f682d05aca6827fe` 执行完整container-e2e的fresh及真实legacy两分支，检查无新临时容器/网络/卷遗留。原MD5要求未放宽，当前仍待结果。


### 2026-11-03 当前 f2 旧认证与扩展迁移通过

c 轮修正夹具构建在 BuildKit 队列超时，1814.74秒，尚未启动数据库或执行 MD5/升级断言；保留 `postgres-legacy-probe-c-1103-result.json` 与 TimeoutExpired 原日志。d 轮复用已校验的真实 0.8.1 镜像，以 PostgreSQL 原生 `postgres -c password_encryption=md5` 参数构造旧状态。升级前实际证明 trust、MD5 管理员哈希和 vector=0.8.1；完整脚本还要求三个旧角色均为 MD5，没有放宽旧认证标准。测试脚本允许向旧镜像传原生命令参数，未修改产品认证流程。

d 轮在当前正式 f2 amd64 `sha256:5454df534880a0f9dbb3d62424838b8a882e841b7fcde1a8f682d05aca6827fe` 上通过 fresh 与 legacy 两分支，399.63秒：旧扩展未升级时拒绝 ensure、未知旧版本在任何数据库变更前拒绝、真实部分升级后重试、两库 vector=0.8.2、普通角色向量查询和原 HNSW 索引继续可用、另一消费者原记录=9、错误口令拒绝、最终全部 HBA 为 SCRAM 且三个角色均为 SCRAM 哈希。新临时容器/网络/卷遗留均为零，探针容器及临时凭据已删除。仅 amd64 运行了该旧状态分支，不能由此推定 ARM64 旧状态迁移通过。

公开增量43为4文件/6283字节，SHA-256 `fc483da592ca116c8655de8c59f49c68761644030a27d4ebb00287d55121cf51`；实际 E2E 脚本摘要 `316a0be4ddb0d8e00c044f278610ec57d991b919d7ca38e9085d69931aecee4e`。结果 `postgres-current-legacy-d-1103-result.json`，日志摘要 `da9549949f177a6788b554b70cd95d2758dd6a23be38f93d07f0e1cf0e67f8eb`。finance 原地证据归档 `/home/whl/anas-release-test-20261102/archives/20261103-postgres-current-legacy-d.tar.gz`，13609字节/9成员，SHA-256 `728f0ad18928f5a573265464991600c21853609ba6ff15487b1b1e771a3c28c2`，包含 c 超时、d 完整驱动/结果/原日志及增量43；未传回私有原日志。

当前 f2 的 CLI 重验 a 在初始化前被旧 CLI 不识别的新 Gopeed 清单字段阻断，b 的最小夹具缺默认 lego 模块，也在初始化前拒绝；均未运行数据库或轮换。两个失败报告分别保留 `/data/anas-pg-rotation-f2-1103.reports/report.json`、`/data/anas-pg-rotation-f2b-1103.reports/report.json`。为避免把旧 CLI 与新清单混用，现从已校验的公开快照 `cd2f8ec8f508a96e5f1a3ee35a9c1d3345a177d3e1c8eaec613c5b7c57f47a77` 在 finance 原生构建同源 CLI/helper，再用全新 f2c workspace 执行单项、--module、--all 的 dry-run/实际轮换及原生修改后注入验证失败的回滚。此矩阵尚未给出通过结论，M4 不完成。


### 2026-11-03 当前 f2 CLI 冷启动反例与修复（待实机重验）

CRED-R-012/014 的当前制品复验仍未通过。原生 Go 1.26.10 从公开快照
`cd2f8ec8f508a96e5f1a3ee35a9c1d3345a177d3e1c8eaec613c5b7c57f47a77` 构建 CLI/helper
成功（306.79秒）；CLI SHA-256 `16d7da2ea5dcededd4e1bd689a65bbe8be25dcc16d378ac236d12b831e133060`。
f2d 因测试服务缺 GOPATH/GOMODCACHE 在 calculate 阶段失败；补齐专用缓存后，f2e/f2f
进入真实 f2 数据库启动，但只读 credential probe 命令超过20秒预算被当作致命错误。
f2f 仅增加私有诊断，不改变凭据行为，不计为正式验收。

公开增量45（6文件/14329字节，SHA-256
`a7fefef40f9886aa9d7fcbb38e689b107a28cd26eacd81deff1ce12c8b911d97`）保留命令的
context 超时原因，仅把 probe/verify 的 DeadlineExceeded 映射为 unavailable 交还启动屏障重试；
reconcile 超时仍失败并触发恢复。对应 Hook 单元与 vet 通过，没有放宽修改阶段的失败语义。

f2g 使用该 Hook、上述 CLI 和不可变镜像
`sha256:5454df534880a0f9dbb3d62424838b8a882e841b7fcde1a8f682d05aca6827fe` 仍在 apply
失败；Docker 事件证明数据库启动约70秒后开始补偿停止，而约80秒才出现 healthy。
原屏障20次快速 unavailable 探针提前耗尽，不能代表数据库永远不可用。
已将 unavailable 改为五分钟重试启动窗口，missing 保留原短重试，取消及时终止；
修改不增加服务、配置或依赖。以80秒就绪为输入的旧实现反例失败，新实现及全部
`TestCredential*` 回归、vet 通过。此结果是单元证据，不能替代当前 f2 CLI 实机矩阵。

公开增量46为7文件/28800字节，SHA-256
`63d20661251fc490010144f65ba5fd835abceec828a621b4ebc694badd6aaaa7`。
finance 新冻结源码 `935a7cda36b252db1a1e4defb755acb8ca4cb7b693b7335ffe726b169ba7f5a0`
共3406文件，包含43—47增量；修复后 CLI 构建及全新 f2h 轮换/注入恢复待执行。
原始失败与事件只保存在 finance `/data/anas-pg-rotation-f2{d,e,f,g}-1103.reports/`，
构建及源码清单在 `/home/whl/anas-release-test-20261102/`；这些原机目录尚不是共享持久归档。
ARM64 旧认证迁移仍未执行，M4 保持实施中。


### 2026-11-04 当前 f2 CLI 三入口与失败恢复通过

CRED-R-012/014 的当前 amd64 CLI 实测通过。冻结源码
`935a7cda36b252db1a1e4defb755acb8ca4cb7b693b7335ffe726b169ba7f5a0`、Go1.26.10
CLI SHA-256 `afd6d6c185d5230f43f1fca2a9dac5dcfa8272202617998196dbf85fd87bc42a`，
配合不变的 f2 镜像 `sha256:5454df534880a0f9dbb3d62424838b8a882e841b7fcde1a8f682d05aca6827fe`。
单项、--module、--all 的 dry-run/实际轮换全部完成：新密码实连、旧密码拒绝，两个资源
账号密码与数据不变；原生候选密码已被接受后注入验证拒绝，恢复旧 deployment/密码，
Secret Store 字节保持、事务关闭、两个资源数据仍正确。f2h 共6577.11秒（含构建等待）。

原机结果 `postgres-rotation-f2h-current-1103-result.json` 与
`/data/anas-pg-rotation-f2h-1103.reports/{report,rollback-report}.json`；证据归档
`/home/whl/anas-release-test-20261102/archives/20261104-postgres-f2h-casdoor-c768.tar.gz`，
179332字节，SHA-256 `72379b85fb4101cdb90f489fd7cd681d063d3a356dd2a4c8665449a60a5d69af`。
未将此结果扩展为 ARM64 旧认证迁移或全部发布门禁通过；M4 仍待这些剩余项闭合。

2026-11-04 ARM64旧认证迁移补验已启动：复用f2正式运行源码与固定旧0.8.1源码，
在同一专用BuildKit的QEMU目标内先用原生官方入口生成trust/三个MD5角色、两消费者和
原HNSW索引，再将真实数据交给当前入口执行SCRAM及0.8.2迁移。断言还覆盖未知版本
提前拒绝、部分升级重试、普通角色索引查询、跨库拒绝及重启保留。
驱动 `postgres-arm-legacy-1104.py`，结果 `postgres-arm-legacy-1104-result.json`，
日志 `postgres-arm-legacy-1104.log` 均在finance任务根目录。仅启动，不预记通过；
这是实际ARM程序的构建阶段旧数据迁移，不是独立ARM宿主或整工作区恢复验收。

A轮在APK安装gcc阶段十多分钟无新输出，已核对专属unit/PID后主动停止，仅保存准备
失败，不计迁移通过。B轮 `postgres-arm-legacy-b-1104.py` 复用f2已缓存的原生ARM编译
阶段，固定旧0.8.1源码在独立DESTDIR安装；旧运行阶段仍从原干净PG基底复制真实旧文件，
不携带新扩展SQL。seed/upgrade两份断言脚本字节不变。B结果与日志分别为
`postgres-arm-legacy-b-1104-result.json`、`postgres-arm-legacy-b-1104.log`，正在执行。

B轮最终通过，1091.15秒。实际aarch64 PG18.4先核对旧trust规则、三个MD5角色、
vector0.8.1与原HNSW索引，再由当前入口完成SCRAM及0.8.2迁移；未知版本提前拒绝、
部分升级重试、原索引查询、两个普通消费者、错误密码/跨库拒绝与重启保留均通过。
日志SHA-256 `8ba75867a646499316609b95509fde268c0e7d4c9361118985a2b20a7219331a`。
这关闭CRED-R-014的本轮ARM64旧状态迁移缺口，不等于独立ARM宿主、ARM整workspace
恢复或所有其他Module发布验收。

原机证据归档
`/home/whl/anas-release-test-20261102/archives/20261104-postgres-arm-legacy.tar.gz`，
10398字节、11项，SHA-256 `29c42ec9bc06681a1839678005784fa7059b1a2247d732a390cf5591e59f3425`。
包含A轮主动中止、B轮通过、两份断言脚本、精确测试配方和f2正式镜像/运行源码基线，
不含数据库或运行配置。旧失败和历史通过均保留，M4最终发布门禁继续核对。

### 2026-12-02 PostgreSQL 候选复核

对照 nans 的冻结候选与当前工作树，PostgreSQL 的 16 个运行、配置及测试输入中，仅新增或修改了 `presentation.yml`。认证、轮换、扩展迁移和恢复仍对应上文 finance 的 amd64 及 QEMU ARM64 基线。本轮 nans 组合验收使用同一 PostgreSQL 候选作为 IAM 数据库，观察到普通账号真实登录、会话分离及退出。此次组合结果只补充数据库在线运行证据。模块发布仍须通过[共享升级计划](upgrade-testing.md)中的适用门禁。

### 2026-12-06 nans 当前源码复验（M4 结算）

源码为当前工作树（基线提交 `732991a6`，源码包 SHA-256 `e8aac2a018f275d1400adadb31e6262bb8c1449e4825207af688791b4027d8e5`），
在 nans 的独立网络命名空间与独立 Docker/containerd 中执行。正式 Dockerfile 构建的 amd64 镜像
`anas-postgres:18.4.0-r5` ID `sha256:7674103dd7fb2e8887da3f23a01d1ba8c17468307e12a1cb61b2088fdef875a5`，旧状态夹具镜像
`sha256:2898ed598f845581df6f1f4b632bdb5d3f6487915ed84a5fb6f551485ea56148`（pgvector 0.8.1）。CLI SHA-256 `4b38c3368ef1910c30c7bf7c9cc59238b212173ffae58ec339b33fce6351f6e5`，
PostgreSQL Hook 预编译 SHA-256 `d501af1b2aa8af60eb4b7e28c687d9521f027c39c1c7df3397eff1f03ea05e4b`。

| 需求 | 用例 | 结果 |
| --- | --- | --- |
| CRED-R-012 | 私有驱动 `pg-rotation-cli.py`（SHA-256 `aeca484ef7949759dd9d2215b61e122158808764aa50e39b9739cbb3fb716fa7`），两个私有 Consumer 各持一个真实 `relational_database` Resource | 通过：`anas credential list` 显示 `postgres.superuser` 为 `reconcile`/可轮换；单项、`--module postgres`、`--all` 三种入口各自先 `--dry-run`（deployment 与口令不变、旧口令仍可登录），再实际轮换（新 deployment、新口令可登录、旧口令被拒）；每次轮换后两个 Resource 的账号、口令、数据不变且跨库访问被拒；`restart` 后新口令与数据保持。共 12 项检查 |
| CRED-R-014 | `modules/postgres/tests/container-e2e.sh --isolated-server <当前镜像> <旧夹具>`，36 秒 | 通过 3 组：凭据 probe/reconcile、旧口令拒绝与启动恢复；新装/重复 ensure/重启、普通角色 SQL、扩展依赖、鉴权与隔离、只读 inspect；既有 trust 数据目录与 MD5 角色迁移到 SCRAM、pgvector 0.8.1→0.8.2、部分升级重试、普通角色索引与另一 Consumer 数据保持。日志 SHA-256 `814298bfaf50e798985bdfb977f5234320acf9d8cdde7815b5a0403237693499`；容器、卷、网络无遗留 |

本轮没有重跑“验证屏障注入失败后回滚”的子项；它的通过证据仍是 2026-11-02 与 2026-11-04 的 finance 记录，
此后 PostgreSQL 的运行文件只增加了 `presentation.yml`（2026-12-02 复核）。ARM64 按本版范围不验收，历史 QEMU 结果保留。
CRED-R-012/R-014 的判据至此全部有 amd64 通过结果，M4 完成。

同日 PostgreSQL 18.4.0-r3→r5 的升级往返在独立升级组 `modules-postgres` 通过（快照恢复作为回退，用户已接受），
途中发现并修复：Adminer 关闭时快照恢复镜像清单要求 Adminer 镜像，导致 `snapshot create` 与有活跃部署时的 `anas build` 失败。
当天补测了直接回退被拒（`postgres_restore_required`）的负向用例与四阶段 SQL 数据核对，均通过；结果与证据见[升级计划](upgrade-testing.md) 2026-12-06 记录。

首轮 container E2E 因测试用独立 containerd 的 cgroup 挂载不全，`docker run` 退出码 125（1 秒，未执行断言），
修正测试环境后重跑通过；首轮日志一并保留。证据：nans
`/srv/anas-e2e-rel1206-evidence/20261206-incus-pg-s3-rel1206.tar.gz`（SHA-256
`cefd849f8a8dc01f5ccaf09817e18de2677724af39aa0945d6d50fc755e0318a`）的 `pg/` 目录，不含 Secret。测试资源已清理。
