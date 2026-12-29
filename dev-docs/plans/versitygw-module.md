---
doc_type: plan
status: implementing
created: 2026-08-21
updated: 2026-12-17
---

# VersityGW S3 兼容 Module 实施计划

验收依据是[VersityGW S3 兼容 Module 集成要求](../requirements/versitygw-module.md)的需求矩阵。
M1、M1.1 Capability 与 M1.2 Resource 扩展已完成；M2 的 amd64 真实 SDK、Resource、重启和空 workspace
恢复已于 2026-12-06 在 nans 用当前源码复验通过（见文末）。`module.yml` 的 `status` 由发布评审统一修改。

## 1. 里程碑

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M1：Module、Hook、安全入口、文档与静态门禁 | R-001—R-013 | 已完成 |
| M1.1：`object_storage/s3` Capability、统一输出与隔离 | R-016—R-023 | 已完成 |
| M1.2：`object_storage` Contract、per-Module bucket/凭据与 lifecycle | R-024—R-028、R-030—R-032 | 已完成 |
| M2：真实 S3 客户端、恢复与发布验收 | R-014—R-015、R-029 | 已完成；amd64，2026-12-06 nans 当前源码完整复验通过，首发无旧版升级起点；2026-12-17 mm2 ARM64 追加实测通过，发布平台清单未改 |

## 2. M1 检查表

- [x] 新增 `modules/versitygw` manifest、Compose、派生镜像与非 root entrypoint。
- [x] Hook 生成稳定 root Secret，并派生 endpoint、region、容器名和持久目录。
- [x] 单元测试覆盖配置派生、Secret 稳定性和 Compose/入口安全边界。
- [x] 补齐双语 README、技术文档和 `localization.yml`。
- [x] 登记 `.github/modules.json`、`.github/images.json` 与中英文文档索引。
- [x] 更新配置 inventory 精确基线。
- [x] 通过 `go test ./...`。
- [x] 通过 `go run ./cmd/gen-module-docs --check`。
- [x] 通过 `go run ./cmd/gen-contract-docs --check`。
- [x] 通过 `npm run docs:check-requirements`。
- [x] 通过实际 render 产物的 `docker compose config --quiet`。

## 3. M1.1 Capability 检查表

- [x] Runner 注册 `object_storage/s3`，并支持单 interface 的 name-only Consumer 声明。
- [x] `versitygw` 声明 Provider，Hook 发布统一 `ANAS_OBJECT_STORAGE_S3_*` 配置。
- [x] Runner 在 Provider calculate 后投影 per-Consumer binding，并在 Consumer 前校验完整性。
- [x] binding Secret 保持敏感，只进入目标 Consumer 的渲染环境。
- [x] synthetic resolver 测试覆盖自动绑定、依赖顺序、完整投影、隔离和缺失输出失败。
- [x] 同步 Capability 开发标准、架构说明及中英文 Module 文档。

## 4. M1.2 Resource 检查表

- [x] 新增 `contracts/object_storage` 1.0.0、双语文档与 operation schemas。
- [x] Runner 泛化 Resource Secret、Provider 输入、Consumer 输出和持久状态。
- [x] 每个 Resource 生成独立 AK/SK，拒绝重复 bucket/access key，并保留未声明 Module 的空边界。
- [x] VersityGW 启用持久 internal IAM 和仅容器网络可达的 Admin listener。
- [x] Provider 实现幂等 ensure、inspect 和 rotate_credential；bucket owner 冲突 fail closed。
- [x] 移除声明继续使用 retained 安全语义，不隐式执行破坏性 delete。
- [x] 单元测试覆盖隔离、敏感性、状态引用、Provider operation 与 Compose 管理面边界。

## 5. CI 门禁

| 门禁 | 最近全绿提交 |
| --- | --- |
| `go test ./...`（Hook、`object_storage/s3` 解析与 Resource 泛化） | `25433bd`（GitHub CI，2026-08-29），已包含 `e9e15af`。`5306b63` 上 `modules/versitygw/hook` 通过，Capability 与 Resource 用例所在的 `internal/runner` 包因无关用例失败；其后提交均未经 CI |
| `go run ./cmd/gen-module-docs --check`、`go run ./cmd/gen-contract-docs --check` | `5306b63`（GitHub CI，2026-09-05） |
| `npm run docs:check-requirements` | `5306b63`（GitHub CI）；本计划与要求文档在那之后直到本次补写检查表都没有改动；最近本地记录 `6823232` |
| 渲染产物 `docker compose config --quiet` | 不在 CI 中；M1 检查表记为通过，未注明日期与提交 |

## 6. M2 真实验收记录

| 需求 ID | 脚本 | 环境 | 日期 | 结果 |
| --- | --- | --- | --- | --- |
| R-014 | `test-env/scripts/server-versitygw-s3-e2e.py`、`test-env/fixtures/versitygw-s3-consumer`；ARM64 驱动见文末 | finance 原生 amd64 + QEMU ARM64 | 2026-11-02—03 | 两架构 SDK 协议、TLS、两账号隔离、旧凭据拒绝、重启后对象保持通过；ARM64 不代表独立 ARM 主机部署 |
| R-015 | 同一真实 workspace 驱动的 `--verify-existing --recovery-only` | finance amd64，空初始化目标恢复 | 2026-11-02 | 原对象、IAM、root/Resource Secret 和 deployment metadata 恢复通过，报告见文末 |
| R-029 | 同一 workspace 驱动及 ARM64 原生 Provider 脚本 | 两个 Resource、owner 冲突与凭据隔离 | 2026-11-02—03 | amd64 ensure/inspect/owner 冲突/rotate 全部通过；ARM64 重复 ensure/inspect/owner 冲突拒绝、显式 rotate_credential 与隔离通过 |

M2 必须记录固定镜像 digest、客户端版本、path-style 配置与对象样本摘要。只完成静态 Compose
解析或未签名 health 请求不能替代 S3 协议与恢复验收。

## 7. 文档同步

| 文档 | 需要的变更 | 状态 |
| --- | --- | --- |
| `versitygw` 的 README、技术文档与 `localization.yml`（中英文），以及中英文 Module 文档索引 | M1 新建 | 已完成 |
| [对象存储 Capability 设计](../../docs/architecture/object-storage-capability-design.md)与英文镜像、[Capability 开发标准](../../docs/developer/capability-development.md)、[Module、Contract 与 Resource 设计](../../docs/architecture/module-contract-resource-design.md) | M1.1 的 `object_storage/s3` 与统一输出，M1.2 的 per-Resource 模型 | 已完成（`e9e15af`） |
| `contracts/object_storage` 的 README 与技术文档（中英文） | M1.2 新建 Contract | 已完成（`e9e15af`） |
| `versitygw` 的 README、技术文档与 `module.yml` | M2 通过后按真实证据更新 `status: developing` 与文档中的成熟度说明 | 未开始 |

## 8. 当前阻塞

- 无验收阻塞：2026-12-06 nans 当前源码 amd64 复验通过 R-014/R-015/R-029（见文末）。`status: release` 待发布评审修改 `module.yml`。下面两条里“门禁未收口”是当时的记录。
- 当前模块文档生成检查通过；11月4日最新需求/用例目录校验通过（34份活跃需求文档、1082项要求；23主题、259个活动用例；Mail Access 已由并行任务归档）。此前 Mail 摘要陈旧失败保留。Contract生成与站点构建保留各自当时的通过基线；冻结I基线120包与唯一失败包J重验、11项非root宿主原生回归均已通过，具体摘要见文末，不覆盖此后移动中的整个工作树。
- 首发范围已从既有升级catalog与远端成功发布基线核实，无历史正式版升级起点；此前等待用户确认的阻塞撤销，不制造旧版升级记录。用户已确认保留候选修订号，发布规则修复及本机/finance回归通过，预演保留r4，最终bundle复建逐字节一致。全仓prepare仍有另行Gopeed元数据漂移，未执行或计为通过；本模块最终发布门禁尚未整体收口，未对外发布。
- 上游 POSIX versioning 仍为实验性；首期不启用，也不承诺 object lock/WORM。


## 2026-11-02 发布标准复核

评审基线：`master` `6e6a777ed6e9765ad2aca4222851b7a5ed1dd4ac` 加本轮评审工作树，versitygw `1.7.0-r4`；目标为 manifest 既有范围的 release、linux/amd64 与 linux/arm64。

当前结论：不通过发布评审。S3-R-014/015/029 的真实 S3 操作、两个 Consumer 权限隔离、owner 冲突和空 workspace 恢复继续未执行。R-029 含“单元 + e2e”，现从已完成 M1.2 调整到未开始 M2，不改变要求或验收范围。

确认发布检查表 §6 缺陷：provision.sh 的 create-user/update-user/rotate 都以 --secret 参数传 Resource SK。本轮实际执行原脚本，假 CLI 只记录参数，固定虚拟标记确实进入 argv；没有使用真实 Secret，没有调用真实 S3/Admin 服务。单元测试通过没有检查此项。

本轮 Hook/vet、双架构 hook bundle、静态 Compose 通过。下一步先修传密路径，再补已经列出的真实 S3/隔离/恢复脚本及双平台运行证据；不得用匿名健康请求代替协议或数据恢复。

本轮未发布 bundle 的源码上下文 `sha256:ba6a7820c72487ac84ff7015fee316ce282d00cf4a20c6171959fdf3f33dc26b`，内容 `sha256:fd004df238291b0d97252900b2c981c4e1641bceec0465c64249bfab2056deb3`，tar SHA-256 `05a7e37919fbd18b99b27679789e83c4a0f40be4257f1755e30049970f830f27`。由 `package-module --platform all` 生成；内容包含双平台 hook，不代表容器构建/运行验收。该输入基线不含随后本轮计划及链接整理。

审查发现与后续顺序见[七模块发布评审](../reviews/2026-11-02-seven-modules-release-readiness.md)。本轮原始日志、反例及包保存在 `/tmp/anas-release-review-20261102/`；它是本地临时证据，不是共享耐久归档。关键撤权及传密代码清单 `reviewed-source-sha256.json` 的 SHA-256 为 `e0dd189514427f3378318ccec68393c8c92a6656668a92203f90358f0955c8c2`。未执行本轮真实服务器 E2E，也未将历史通过自动计给当前候选。

## 2026-11-02 传密修复与真实 SDK 驱动（进行中）

已从 provision 的 create/update/rotate 移除 Resource SK 的 `--secret` argv。固定 v1.7.0 源码只为两条上游 CLI secret flag 增加 `ANAS_RESOURCE_SECRET_ACCESS_KEY` 环境读取，正式 Dockerfile 编译并替换该二进制；固定源码 SHA-256 不变，没有新增运行依赖。原生上游 CLI 环境读取回归通过，尚待真实 Admin API 确认。

新增 `test-env/scripts/server-versitygw-s3-e2e.py` 统一执行原 M2 的协议、Resource 与恢复判据。两个 Consumer 为私有测试 Module；测试客户端 `test-env/fixtures/versitygw-s3-consumer` 使用固定官方 AWS SDK for Go v2（仅测试依赖），以 stdin 接收凭据并验证 CRUD、ListObjectsV2、range、multipart、presigned URL、错误凭据/跨账号拒绝、重启和空 workspace 一致恢复。驱动和 SDK 编译不代表协议已通过，R-014/015/029 保持待验收。

finance amd64 正式镜像构建通过（含原生 CLI 环境传密测试），日志 `/home/whl/anas-release-test-20261102/build-versitygw.log`。首次真实驱动因候选尚未完成而在 apply 拉取旧远端 tag 失败，未进入协议断言，保留 `/data/anas-s3-workspace-1102a4b7.reports/`。驱动现要求显式 `--image-id`，在建 workspace 前验证候选 ID，并在恢复后核对运行 ID；第二轮使用 `/data/anas-s3-workspace-1102b8c9`，结果待完成，不将首轮环境失败计作协议通过。

2026-11-02 第二轮 ANAS 新装/两个真实 Resource provision 与健康通过，随后驱动因从不消费 TLS 字段的 VersityGW `.env` 读取 CA 名称而 KeyError，未执行协议。已改从证书 Provider lego 读取公开 CA 路径；`--verify-existing` 只允许本驱动标记的测试 workspace、匹配候选镜像与 Compose working_dir，并把重试报告写入独立 verification 子目录，拒绝其他容器及已经开始恢复的路径。

第三轮真实官方 AWS SDK 验证通过：bucket CRUD、两 Resource 对象读写/hash、ListObjectsV2、range、multipart、presigned URL、错误凭据及跨账号拒绝，共 25 项客户端断言；Provider ensure 幂等、inspect、owner 冲突拒绝/对照账号仍有效、单 principal rotate、旧凭据拒绝及对账回原受管凭据也通过。对象样本 SHA-256 `60b114c56b6c6512786077d020a10144309c1bd64ff44982baa8af4fc5a21bfd`。R-014 的重启部分、R-015 空 workspace 恢复和 ARM 平台仍待本轮后续步骤，不宣告 M2 完成。日志 `/home/whl/anas-release-test-20261102/s3-native-attempt3.log`，分项 JSON 在 `/data/anas-s3-workspace-1102b8c9.reports/verification-*/`。

同一 amd64 候选的重复 apply 与重启后原对象/跨账号拒绝已通过，R-014 的 amd64 子矩阵已完整执行。恢复前第一次 `backup create` 按契约正确拒绝不存在的目标目录（`dest_not_exist`）；这是驱动漏建目录，未进入数据恢复。已修正驱动创建 0700 目标目录，新增只从本驱动已标记夹具执行的 `--verify-existing --recovery-only`，先核对原对象再完整执行备份/空 workspace 恢复，单独报告 `scope: recovery`。原协议结果不重写，恢复结果继续待完成。

空目标恢复按备份契约须先 `anas init`（不启动或创建 Resource）。驱动已按契约修正；恢复后的配置/Secret 一致，但启动暴露真实通用缺陷：不含 PostgreSQL 时没有镜像清单，继承 Module 自包含处理被一起跳过，manifest 仍指向未备份的旧部署。R-015 未通过，已重开 workspace-backup 历史计划；正在修复共享恢复路径并增加反例，不手工补历史制品冒充恢复成功。

2026-11-02 amd64 完整空恢复复验通过：使用修复 CLI `sha256:a68e14d2b2479f244fc7e5d699e48d30daf4e3b400a159a4ed7270ded4d4fa6d` 从原测试源重新创建新备份（不修改旧缺陷备份），空初始化后恢复并启动，原 Resource AK/SK、IAM、对象内容及跨账号拒绝通过。报告 `/data/anas-s3-workspace-1102b8c9.reports/verification-47996c60/report.json`，日志 `/home/whl/anas-release-test-20261102/s3-core-fixed-restore.log`；源失败现场保留为 `.restore-failed`。结合先前协议/轮换/重启证据，R-014/015/029 的 amd64 子矩阵通过，ARM 子矩阵与最终发布门禁仍待完成，不提升 release。


## 2026-11-03 ARM64 正式构建与协议验收

finance 为 x86_64；用户确认无额外 ARM64 主机，本轮继续使用任务专属 BuildKit 内置 QEMU 用户态模拟，不安装宿主全局 binfmt。正式 Dockerfile 的目标为 `linux/arm64`；Go 编译阶段为原生 x86_64 编译器交叉编译，运行阶段实际执行 ARM64 VersityGW、entrypoint、Provider 与官方 AWS SDK 客户端。未把交叉编译本身当作运行通过。

正式镜像归档 `/home/whl/anas-release-test-20261102/versitygw-arm64-current-1103.tar`，38,460,928 字节，SHA-256 `e096fdbabd23a5999af9ea120795bfe17afac6a6c3a4570f93bfa606d4b26425`；镜像 config ID `sha256:f1e619a82baf6276b228902e88b1496c6a0f537515bc75827429a8b4e7c1c259`。固定上游源码校验仍为 `7e63315ced171ced2dc32482e8c2916121bdf77a63c0ef3e3124d6b5e1b2201a`，构建阶段上游环境传密回归通过。公共源码增量 36（7 文件、6,927 字节）SHA-256 `ef6eee8783fec5f2b31f40f5b0eb0f9c9e9f7002b8deb5d1ad37e87890d3fff6`。

目标运行通过 `uname -m=aarch64`，非 root entrypoint、真实 TLS/CA/SNI、两个真实 principal/bucket 的 Provider ensure/inspect、同一官方 AWS SDK 25 项协议断言、错误/跨账号拒绝、单 principal Secret 对账后旧值拒绝、新值和对照账号有效，以及进程重启后双方对象/隔离保持。对象样本摘要仍为 `60b114c56b6c6512786077d020a10144309c1bd64ff44982baa8af4fc5a21bfd`。测试 TLS 证书和虚拟凭据仅在 finance 生成或使用。ARM64 的第一轮通过以 ensure 执行 Secret 对账，显式 `rotate_credential`、重复 ensure 和 owner 冲突另补一轮，不能直接计为这些判据已通过。

最终结果文件为 `versity-arm-current-1103-result.json`（`passed=true`、`formal_passed=true`、`stage=complete`，3931.29 秒）；中途的 `versity-arm-formal-1103-result.json` 只记录正式构建阶段，不作为完整测试结果。构建/运行日志、驱动、测试源及制品摘要已在 finance 原机归档到 `/home/whl/anas-release-test-20261102/archives/20261103-versity-arm64.tar.gz`（16,952 字节，SHA-256 `da6089034f044ad6a3fab2033d73e97588a4d0a3a83c62431357c7c550ab37b0`）。归档权限 0600，目录 0700；没有把原始日志或私钥传回本机，也没有据此宣告发布。


ARM64 b 轮补验通过（`versity-arm-native-b-1103-result.json`，`passed=true`、`finished=true`，含等待476.86秒、实际目标运行132.4秒）：重复 ensure、两个 Resource inspect、第二 principal 争取第一 bucket 的 owner 冲突明确拒绝且双方 inspect/读写仍正常；实际调用 `rotate_credential` 后旧 SK 拒绝、新 SK 与对照账号均有效，重启后对象与隔离保持。测试脚本 SHA-256 `3505fde3540b48517c866ee937b16ee28a4a6108779ebcb513c6279d36367e63`。原机归档 `/home/whl/anas-release-test-20261102/archives/20261103-versity-arm64-owner-rotate.tar.gz`，4,016字节，SHA-256 `8d8761e537965199b71d55a4ba3cc1a5839d95615417ce32a17b4ea5f1300c9a`。正式 ARM64 归档另核对 manifest `sha256:7fcd2cf2a946d8dc742023369a6449f68c28fd0f77186bf98e19043f50ca8c72`，config 与上节一致，二者不混称。

M2 三项真实判据现均有结果：R-014 双架构协议/重启，R-015 amd64 空 workspace 恢复，R-029 双架构 Provider/隔离。最终发布门禁仍未全绿，未提升 `release`。2026-11-03 本轮文档检查中，需求归属34份/1135项与两个状态索引通过；全仓 `docs:check-requirements` 在用例 catalog 阶段因并行 Mail 工作的未登记测试与陈旧摘要失败，没有修改无关 Mail 登记以制造全绿。


现有 M2 驱动已登记为 `S3-T-001`，关联 R-014/015/029；增加 `server-versitygw-s3-e2e.sh` 把显式 ANAS_TEST_* 输入交给既有 Python 驱动，仍由专属 netns、空隔离daemon、固定候选ID和真实Btrfs守卫。驱动/SDK/共享helper仅新增追溯注释，验收逻辑未改；既有实机基线的原始源码和锁文件仍在增量36及证据归档，未把新注释混称为旧二进制字节一致。1主题1项用例的目录验证/README生成及新增wrapper语法通过；这不替代此前真实协议结果，也不宣称新wrapper另跑过一次全套。


2026-11-03 当前源码补门禁：`go test ./modules/versitygw/hook ./internal/runner -run 'Test.*(ObjectStorage|ObjectResource|ResourceSecret|ResourceCredential|ResourceProvider|Snapshot.*Inherit)' -count=1` 通过，六个目标Module Hook定向vet通过，`GOOS=linux GOARCH=amd64 go vet ./...`全仓静态检查通过。原Mac全仓vet曾在并行Gopeed源码写入期间报 `privatefiles.LookupOwner` 未定义，失败日志保留；不能把这次失败隐去或归为S3运行缺陷。

当前未发布双架构bundle `/tmp/anas-release-fixes-20261102/versitygw-current-1103.tar.gz`，SHA-256 `bceace6a116955b15387f5f1a8b22cb48e5c23cdf620ba05dbcb88386dc9fb84`；context digest `da9e4f200ad9f863ae27e0838f7b2b41ffb79f72abbbc3f59eb4dc3b01d8b5c5`，content digest `bca46b994704c9805b82254a6e8bb1e7815e001fc65947c8865550c5310674ec`。source.commit为打包时HEAD `feb3934a65ecfb66c6832bd8de9af2125412568e` 加工作树，不能单用commit识别未提交源码。包同时包含amd64/arm64 Hook，不等于已推Registry。

全仓 `docs:check-requirements` 的归属检查通过（34文档/1135项），测试catalog仍因并行Mail的MAILACCESS-T-010、MAILACCESS-T-017和MAILMOD-T-083摘要过期失败；本轮S3/LLNG/Nextcloud scoped catalog均通过，不替别的任务改摘要。当前发布门禁未全绿，S3保持developing。原始日志在本机 `/tmp/anas-release-fixes-20261102/go-vet-current-1103.log`、`go-vet-linux-current-1103.log`、`docs-requirements-final-1103.log`，不是共享耐久归档。


共享workspace测试helper的HTTP传密路径后续修正为curl配置stdin和0600正文临时文件；它不在已执行的S3 SDK/Resource路径上，未改变S3产品代码或既有协议断言。40项共用驱动测试（39通过/1原有平台跳过）及原生curl配置解析检查通过。S3-T-001 implementation_digest随实际共享源码更新为 `sha256:dd66a309c747a10cc4dcda2af3b2fad81ab6a970efca41f11db97498a4185ed0`，单主题目录与README生成通过；旧运行证据保留各自冻结源码基线。


后续当前工作树全仓文档门禁已恢复通过：Module与Contract生成check、需求归属35文档/1151项、23主题238活跃测试目录、双索引check与站点构建（19.59秒，DOCS_PUBLISH_RELEASES=false，未发布）。此前Mail摘要失败记录保留，不再作为当前阻塞。结果日志 `module-docs-current-1103.log`、`contract-docs-current-1103.log`、`docs-requirements-post-nc-1103.log`、`docs-build-post-nc-1103.log` 位于本机任务临时目录；原生Linux全Go测试及最终发布判断仍待补齐。


### 2026-11-03 Linux 发布门禁的测试输入与环境补全

S3-R-001—R-032 的已有 amd64/ARM64 协议、Resource、轮换、恢复证据保持原基线；
本轮未据此直接发布。Linux Go 门禁使用的公开源码包遗漏 `api/openapi.yaml`，
临时 Git 文件清单缺新仓库，过长的源码路径触发邮件 Unix socket 长度边界，
`/data` 的0711祖先和继承的0077 umask 影响非 root 文件权限回归。
Gopeed 编译门禁还错误地把构建上下文当作主包；已按实际 Dockerfile 改编译
`modules/gopeed/service`，保留原有三消费者存在断言并自动编译新声明的消费者。
当前工作树四消费者离线双架构编译通过（6.445秒）。

公开增量47补齐 OpenAPI 和编译目标，48补齐两个已失效的测试夹具：Gopeed 文件代理
需要真实有效策略，输入必填清单需包含已经声明的 Gopeed 参数。后者本机回归通过，
Unix socket 用例在沙箱外的本机原生回归通过（0.502秒）。这些都是测试与执行环境修正，
未把原 Linux 失败改记通过，也未放宽安全/权限断言。新的 Linux 门禁会使用短真实路径、
0022 umask、仅在子进程私有 mount namespace 内的空 `/var/lib/anas` 和根据公开源码清单
新建的单提交 Git 测试仓库；不复制本机 Git 历史，不改宿主目录或生产服务。
完整门禁及11项宿主原生动作回归尚待最终结果，生命周期继续 developing。


2026-11-04 Linux Go门禁补验已通过：冻结基线
`46c0b075ac50914f8e97724cd05623b61646574fa6d8b62a0d70acaeb2317d21` 的120包已通过，
仅Gopeed gateway因测试包漏带fixturePolicy辅助函数编译失败，原结果保留。
公开增量49将该测试直接读取同一公开策略夹具，未更改运行代码；唯一失败包原生
重验通过（40.12秒，含冻结复制），其余120包源码摘要不变。
原机证据 `native-ci-gate-i-current-1103-result.json`、`gateway-gate-retry-1104-result.json`。
11项非root宿主原生回归已通过。并行Mail用例摘要及MAILACCESS-T-038的中间门禁
失败保留；最新 `docs-requirements-resume-1104.log` 已恢复通过：35文档/1151项、
23主题/259活跃用例。双索引check通过。这些结果各自对应当时工作树。
本轮公开 bundle 中 `modules/versitygw` 与 `contracts/object_storage` 文件逐一核对，
与当时工作树一致。该时点误把旧版升级起点列为待确认项；后续查得已有明确首发登记，
以下记录撤销该阻塞，保留此前询问过程，不将未发生的旧版升级计作通过。

### 2026-11-04 首发范围与实际发布门禁

当前HEAD及冻结h源码均已登记 `versitygw-first-release-r3`、1.7.0-r4、
`reason: no_prior_release`。远端只读标签查询核对最新成功
`image-release/46-2` / `module-release/46-2`，提交
`6171f59dce6c20516eef04b8ecbe1e4243f564c0`（2026-08-20）不含versitygw；
无 `module/versitygw/*` 标签。按UPGRADE-R-004既有首发规则，不要求虚构旧发布升级，
也不承诺支持未定义的旧版迁移。此前升级起点问题无需用户再答。

实际release-base检查先发现Casdoor缺首发登记：catalog只有手工候选r8/r10→r13边界，
但同一远端成功基线及单模块标签中均无Casdoor。现增加r13首发登记，并保留原候选
transition，不把它们改记实机通过。

发布脚本只读预演另确认：versitygw r4会被重算为r1；同批Casdoor/LLNG/Nextcloud/
PostgreSQL/Immich也会降号。此问题涉及对外版本身份，已准备具体方案并按AGENTS请求
确认；未修改发布算法、版本号或推送。旧运行镜像、协议/隔离/轮换/恢复证据保持，
本轮只修正过时的“真实恢复仍未验证”和“首发必须有旧版升级”文档表述。
本机只读证据 `versitygw-remote-release-refs-1104.json`、
`casdoor-remote-release-refs-1104.json`、`release-revisions-dry-run-1104.tsv`；
最终制品、目录门禁和发布身份收口前保持developing。

用户已明确确认保留候选修订号方案。现有发布脚本已修复并通过完整脚本回归：
新Module/新上游版本沿用声明号，同版本上下文变化取声明号与成功基线号加一的较大值。
基于最新成功46-2的只读预演保留VersityGW1.7.0-r4，七项任务候选身份均保留；
精确升级目录门禁通过2产品28模块6suite22transition。全仓revision check仅另行开发的
Gopeed存在元数据漂移，未替它改版本，亦未执行发布prepare或推送。
规则、测试和日志归根升级计划2026-11-04接续记录；S3-T-001复用工具文件补齐internal
夹具源码后刷新实现摘要，未改变S3协议/恢复断言，不据此重新计实机通过或晋级release。

本轮最终双平台Hook bundle复建与先前候选逐字节一致：1842402字节、tar SHA-256
`520dd5b7eb15f9a6a6c561d4eae76358e5381fc058223f82c007c3d33e91ae4b`，
context `7e7303b22d3dbe5985e4f2f2b58232d6ec5b5964c5d117323c6c5741953c657d`，
content `2dc8573e0819d472f28e215a8e9d7f0533f673ddbc887e76c01525b5e0a09b81`，
身份1.7.0-r4。文件在本机任务目录 `versitygw-final-h-1104.tar.gz`，尚未对外发布。
Module文档生成check、双索引check均通过；全仓发布prepare未执行，Gopeed元数据漂移仍保留。

2026-11-05补验prepare的打包组成门禁：modulepackage、gen-module-docs、materialize-module-docs
完整包通过，package-module编译通过；双索引check通过。精确46-2升级夹具门禁实际仍失败：
app/base两组旧新init通过，但modules-casdoor配置在不含Casdoor的旧端被拒绝。S3本身的
首次发布登记与已有协议/恢复结果不变；此全仓门禁失败未被跳过或改记通过，详见根升级计划
同日记录。不能据局部打包通过把本模块或整批候选宣称为已发布。

随后按既有首发规则修复夹具选择和目标归属，S2精确46-2的四组CLI兼容性检查已通过：
三组旧新端、Casdoor当前端，Casdoor缺席的正式旧端记不适用；原失败保留。五项防绕过
回归及upgradetest完整包通过。该已修复的夹具失败不再作为当前阻塞；仍未完成的真实
数据/会话矩阵、Gopeed元数据漂移及整个prepare未通过状态没有被豁免。

2026-11-14 最新核对：Gopeed“漂移”实际是发布脚本把YAML版本引号读进镜像tag，已修复
共享解析并通过本机/nans原生回归；精确46-2的全仓修订号check已通过，VersityGW仍为
1.7.0-r4。升级catalog及四组旧新CLI导入检查复验通过，详见
[根升级计划](upgrade-testing.md#2026-11-14-修订号误报及-nans-当前实测补充)。
本模块原SDK/隔离/轮换/恢复和候选包证据保持各自基线；真实历史服务往返及其余共享
门禁尚未全部闭合，仍不晋级release或声明已对外发布。

### 2026-12-02 VersityGW 候选复核

对照 nans 冻结候选与当前工作树，11 个运行、配置及测试输入的差异限于 `presentation.yml` 和 `module.yml` 的首发说明注释。镜像、对象存储 Provider 和凭据传递实现沿用上文双架构 SDK、隔离、轮换及恢复的验收基线。升级目录仍将本版登记为 `no_prior_release`。本轮未重复执行这组 SDK 用例，最终发布状态随[共享升级计划](upgrade-testing.md)核定。

### 2026-12-06 本版只验收 amd64

用户确认 versitygw 本版发布只验收 amd64。上文 2026-11-03 的 ARM64（QEMU 模拟）协议、隔离、owner 冲突、
轮换与重启结果保留为后续基线，不计入本版，也不阻塞本版。`.github/modules.json` 与 `.github/images.json`
已把 versitygw 改为只含 `linux/amd64`。恢复 ARM64 发布时，用当时候选重跑上述 ARM64 用例后再加回 arm64。

### 2026-12-06 nans 当前源码复验与发布结算

用当前工作树（基线提交 `732991a6`，源码包 SHA-256 `e8aac2a018f275d1400adadb31e6262bb8c1449e4825207af688791b4027d8e5`）
在 nans 的独立网络命名空间、独立 Docker/containerd 与真实 Btrfs 上重跑 `S3-T-001`。候选镜像由正式 Dockerfile
在该引擎内构建，ID `sha256:ff1f22db79d11baf098add1e1bebe233b382788fd57d2a360771dc68df42e9cf`，构建阶段的上游
环境传密回归通过；proxy.golang.org 首次下载停滞，改用 `GO_MODULE_PROXY=https://goproxy.cn,direct` 重建（与
`chinese_build_speedup` 同一构建参数，go.sum 校验不变）。CLI SHA-256 `4b38c3368ef1910c30c7bf7c9cc59238b212173ffae58ec339b33fce6351f6e5`，
SDK 客户端 `b17c7f1a536d8a69006ecf4b8140a75c49710c874e157f5843127896aa80a33b`。

| 轮次 | 结果 | 处理 |
| --- | --- | --- |
| r1 | 失败于 apply：CLI 把命令转给 nans 上运行的 anasd，anasd 拒绝 `--module-root` | 测试环境问题；之后在私有挂载命名空间里遮住 `/run/anas` 直接以 root 执行，没有改 anasd |
| r2 | 部署成功；apply 返回时 VersityGW 尚未健康，Traefik 还没有路由，第一次 SDK 请求得到 404；`--verify-existing` 复验时 restart 后同样在健康前发请求 | 驱动缺少就绪等待。`server-versitygw-s3-e2e.py` 增加 `wait_ready`：等待容器健康且匿名请求得到网关自身的 403 后再发客户端请求，断言未改 |
| r3（新 workspace） | 通过，11 组检查 | — |

r3 结果按需求：

| 需求 | 结果 |
| --- | --- |
| S3-R-014 | 通过：官方 AWS SDK 25 项协议断言（bucket CRUD、ListObjectsV2、range、multipart、presigned URL、错误凭据与跨账号拒绝），重复 apply、restart 后对象保持；对象样本 SHA-256 `60b114c56b6c6512786077d020a10144309c1bd64ff44982baa8af4fc5a21bfd` |
| S3-R-015 | 通过：`backup create/verify` 后空 workspace `init` + `restore` + 启动，原 Resource 凭据、IAM 与对象可读，备份 `20261205T195636Z-c6d9491c` |
| S3-R-029 | 通过：ensure 幂等、inspect、他人 bucket 的 owner 冲突被拒且对方不受影响、单 principal `rotate_credential` 后旧凭据被拒、对账回受管凭据 |

发布结算：升级目录对 versitygw 的 `versitygw-first-release-r3`（`no_prior_release`）仍成立，最新成功发布基线
`image-release/46-2` 不含该 Module，按 UPGRADE-R-004 不需要旧版往返；`go run ./cmd/check-release-modules`
当前把 versitygw 列为排除项（`developing`），它自身不依赖任何 `developing` Module。本版只发布 amd64，
`.github` 两份清单已只含 `linux/amd64`。M2 判据全部通过；状态改为 `release` 由发布评审执行。

`S3-T-001` 的实现摘要随驱动修改更新为 `sha256:9ffb57165bbe2f729f47abfcb2ead4f36c4d1de9e047250b9b3e05fadd3f5305`；
该摘要同时覆盖并行任务尚未提交的共享 helper `immich-workspace-e2e.py`，若那边再改需要重算。

证据：nans `/srv/anas-e2e-rel1206-evidence/20261206-incus-pg-s3-rel1206.tar.gz`
（154 项，909,875 字节，SHA-256 `cefd849f8a8dc01f5ccaf09817e18de2677724af39aa0945d6d50fc755e0318a`，与 PostgreSQL、Incus 同包），
`s3/` 下含三轮报告与日志（r3 日志 SHA-256 `dd2781e3a48666256ccbbddc0f7f854d0e414f82067af9f95d2c5d2c23e01fd8`），不含 Secret 或 fixture 副本。
测试 workspace、独立引擎、网络命名空间和 iptables 规则已全部清理。

### 2026-12-17 mm2 原生 ARM64 增补验收

`S3-T-001` 全部 11 组检查通过。以 `c947780b` 的正式 Dockerfile 在 nans 独立构建引擎生成
ARM64 镜像，在 mm2 原生执行。mm2 初次构建遇到隔离网络解析失败，修复临时测试接口转发后可下载，
本机重复编译在 nans 构建成功后取消。构建阶段 Go 测试在 amd64 上执行，实际服务、ANAS CLI、Hook
和 SDK 均为 ARM64。独立网络、Docker、containerd 与真实 Btrfs，临时 Compose v2.39.4。
镜像 `1.7.0-r4` 的配置 ID 为 `sha256:0412e6ab8301c31d489f981ff24af11b558e43d2ebc930ddf54e9723d666f696`。

| 需求 | 结果 |
| --- | --- |
| S3-R-014 | 通过，AWS SDK 验证桶和对象读写、列举、范围下载、分段上传、预签名、错误凭据与跨账号拒绝，重复部署和重启后对象保留 |
| S3-R-015 | 通过，备份 `20261217T101441Z-4bfe6e67` 校验后恢复到空工作区，凭据、IAM、对象与配置校验通过 |
| S3-R-029 | 通过，重复 ensure、inspect、桶归属冲突及另一账号不受影响，单账号轮换后旧密钥拒绝，恢复受管密钥 |

mm2 `/home/ubuntu/anas-arm-1217.OtnMUxge/s3report.json` 的 SHA-256 为
`7b1dba90e8f243abc7a4174a48f67a23a8843b7a1d551b9e6e5428f3746d29a1`，含 CLI、SDK 摘要。
构建日志在 nans `/srv/anas-armtest17/arm17-evidence.tgz` 的 `evidence/s3cross.log`。
本轮 ARM64 业务验收通过，正式发布目录、打包及上传另行处理。
