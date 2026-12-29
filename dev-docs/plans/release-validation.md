---
doc_type: plan
status: implementing
created: 2026-11-02
updated: 2026-12-23
---

# 发布状态与依赖验证实施计划

> 2026-12-06 用户决定删除 Casdoor 与 Authelia Module，LLNG 是唯一 IAM Provider。下文 Casdoor 相关待办不再执行，其历史证据保留但不计入 LLNG 验收；Casdoor 专属判据的处理以配对需求为准，未标记为通过。

规范：[发布状态与依赖验证](../requirements/release-validation.md)。沿用现有分支、双 Registry 和版本计算流程，不增加服务。

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M1：依赖提醒与验收审查门禁 | RELPUB-R-001 | 实施中；扫描和前置阻断已实现，本机反例通过；本批无需跨状态依赖复核 |
| M2：仅 release 的发布范围与目录保持 | RELPUB-R-002 | 实施中；镜像/mirror/Module 范围过滤及旧目录合并已接线，shell 回归通过，本批双源目录及保留版本通过，见下节 |

## 2026-12-23 全量 release 批次

用户确认标准发布按状态覆盖全部 release Module，并允许同步已有提交。此次仅触发 Module 工作流。基线为 `image-release/46-2`，输入 `f6adcf62`，运行 [51141072246](https://github.com/anas-project/ANAS/actions/runs/51141072246)。两源原 stable 目录层 SHA-256 为 `374d192b4698a8090c016276bcfec8797527a1512d9f2e53c986edfe0dbe35e7`，均缺 Forgejo、Gopeed、Immich、Incus、Mail、User Portal、VersityGW。

- RELPUB-R-001：依赖检查通过，22 个 release，无需复核的跨状态依赖。版本、文档、升级目录和四组配置兼容预检通过。该检查不覆盖业务升级和回滚。
- RELPUB-R-002：标准批次共享同一名单，22 个模块、23 个派生镜像、13 个 mirror，排除 ai_agent、bookkeeping、freeradius、hermes、netbird、vikunja 的新制品。保留既有目录版本。工作流与目录合并测试通过。[第三轮 51159393121](https://github.com/anas-project/ANAS/actions/runs/51159393121) 全部 61 项通过，GitHub 和 CNB 的 master、image-release 均指向 `1dab1242`。两边匿名拉取 stable 目录文件 SHA-256 均为 `4f6f8b80c4387ba609fb808ad8e74537070130a2df78e37b653104a61f8f4146`。22 项正式包均在目录，另保留 authentik、freeradius、netbird 旧版本。
- 第一轮 Ubuntu 不再提供 samba_fs 固定修订 2.2。核对两架构 6 个包后改用同一 Samba 4.23.6 的 Ubuntu 修订 2.8。第二轮 [51149405848](https://github.com/anas-project/ANAS/actions/runs/51149405848) 以 `94a0fdae` 通过双架构镜像构建，但 CNB Docker 仓库拒收 Module 制品。第三轮将模块和目录迁至 oci.cnb.cool，容器仍走 docker.cnb.cool。旧版国内源需要更新 Core。本次未发 Core，也未复验原生 Samba 扩展在真实工作负载下的行为。
- 第三轮虽然发布成功，两源首次加载均因旧包的 relational_database 契约冲突失败。最终 [51163246267](https://github.com/anas-project/ANAS/actions/runs/51163246267) 以 `25518b22` 修正，61/61 任务通过。标准目录 modules 恰为 22 个 release，retained_modules 保留另 3 个原版本，可按名称查询，未重新发布。未变化的固定版本保留原始 Git 标签。GitHub 与 CNB 的 master、image-release 均核实为 `25518b22`，两份 stable 目录文件 SHA-256 均为 `32c5ed84e8b6fdbf190535ebd8d43a7497dec15ba9d5b938764e154b097554c2`。
- RELPUB-R-002 最终验证通过。macOS 不含对应平台的 Samba 校验程序，改用 nans.lan Linux amd64，独立临时缓存和工作区分别调用 official、official-cn 的 UpdateModules、ListModules、GetConfig，均成功。两份视图 SHA-256 同为 `96681a84a5b0418123277465f63621b890214387307fa41de51e162e6c676554`。Chrome 使用两份真实列表与受控写接口分别验证 22/22 可选。测试目录已清理，/tmp 使用量恢复 22 MiB。日志在本机 `/tmp/anas-dec22-{live,cn}-{linux,browser}.log`。不代表 ARM64 全量支持、实际应用部署或完整业务验收。
- 本地证据 `/tmp/anas-dec22-check.log`、`/tmp/anas-dec22-preflight2.log`、`/tmp/anas-dec22-matrix.out`，不作为共享归档。

## 历史候选与限制

用户选择当前提交中的12个release Module，加Forgejo/Incus已验收的amd64候选，并同时发布Core。
原基线`6e6a777e`已推master以运行CI；未将原工作区的其他并行修改带入。Core下一自动版本计算为`0.1.2`。
Module正式revision仍由上次成功边界`image-release/46-2`计算，不把本地开发修订当作已发布身份。

拟发布14项：collabora、ddns_go、ddns_updater、eturnal、forgejo、incus、lam、lego、mariadb、meshcentral、oauth2_proxy、samba_dc、samba_fs、traefik。
本次排除12项：ai_agent、casdoor、freeradius、immich、llng、mail、netbird、nextcloud、postgres、user_portal、versitygw、vikunja。
Forgejo/Incus在依赖审查结束前保留developing；不得为了凑足14个自动改状态或放宽新门禁。

## RELPUB-R-001：当前审查结果

`check-release-modules`复用现有inventory校验与YAML/semver依赖，无新增第三方依赖。
输出release及排除名单、非release依赖链、条件与Provider类型；遍历防环，Provider依照接口及Contract版本匹配。
这是所有可能Provider的保守检查，不猜测某台部署的实际选择；`--list`仅用于状态筛选，不作为放行结果。
前置工作流在revision写入和制品上传之前执行，未核实依赖则失败并写GitHub summary。

对原基线12个release Module实际扫描，需审查的developing依赖为casdoor、llng、nextcloud、postgres。
例如collabora直接依赖nextcloud；meshcentral/oauth2_proxy的IAM候选包含casdoor/llng；间接数据库依赖包含postgres。
当前记录核对：Casdoor旧生命周期通过但存在撤权积压缺陷、LDAP并发修复未完成实机复验；LLNG目录事件/适用消费者/SAML/恢复范围仍有未结项；Nextcloud新增回收站真实验收未执行。
PostgreSQL已有原生认证、扩展升级及一致恢复通过基线，但需确认当前版本连续性；user_portal的计划完成不证明当前提交包含实测源码，相关iframe会话检查等仍在未提交修改中。
不能据“已发布旧包”自动放行当前源码，也不自动把这些依赖加入本批发布。

本机扫描按预期返回非零并保留机器报告，属于新门禁成功拦截，不是依赖已验收通过。
未向image-release推送候选，未上传新制品，Core发布独立等待线上CI通过。

## CI发现与修复

原基线线上CI：[41408071627](https://github.com/anas-project/ANAS/actions/runs/41408071627)。
Web、脚本和漏洞扫描通过；文档因四份relational_database生成页陈旧失败，已在隔离候选从现有源文件重新生成。
Go的Incus连接包测试在Linux默认/tmp下失败：生产检查正确拒绝可写祖先目录；原测试把/tmp当安全根。
测试改用经同一安全检查验证的私有home临时目录，并保留0600、symlink和内容反例；生产安全策略不改，本机Hook全包通过。后续线上CI仍需重验。

## 证据与下一步

原始CI日志、当前扫描JSON和回归日志暂存Mac `/tmp/anas-online-ci-*`、`/tmp/anas-release-dependency-*`，不是共享持久档案。
既有GHCR stable目录只读核对digest为`sha256:2997468033d84ac40f8bc262e8188a8c5eb146bf36e17b1cc822b1c3e30a34fd`，source_commit为6171f59d。
新的catalog仅替换本次实际发布条目，保留其他已发布版本；两Registry既有stable不一致或取回失败时中止，不视为空目录。
Incus的正式发布还需把ln已签收的完整Runner目录与字节接入打包任务；源码catalog仍为空，不能直接重新打包冒充已签收版本。本次门禁阻止提前上传该空目录候选。
下一步：完成工作流与新门禁的线上验证，向用户结算开发依赖的实际发布标准，再推进获准的Module发布；Core可独立推进。

## 2026-12-06 八个 Module 晋升 release 的范围决定

用户确认 forgejo、immich、nextcloud、user_portal、incus、postgres、versitygw、llng 按以下范围验收后晋升 `status: release`。本节只记录范围；判据和结果写回各配对需求与计划，`module.yml` 状态在验收全部通过后再改，本次未改。

| 决定 | 记录位置 | 对发布的影响 |
| --- | --- | --- |
| 1. 本版只验收 amd64：llng、forgejo、versitygw、nextcloud（incus 已于 2026-10-30 延期 ARM64） | LLNG、VersityGW 计划的 ARM64 后续节；Nextcloud 见[双向登出计划](module-iam-bidirectional-logout.md) §1；Forgejo 私有文档正由并行任务修改，本次未改，范围以本节为准 | `.github/modules.json` 与 `.github/images.json` 中这四个 Module 的 bundle 与派生镜像已改为只含 `linux/amd64`，不发布未测的 arm64 制品；Nextcloud 的四个上游 mirror 仍保留双架构，但不再被 arm64 bundle 引用 |
| 2. Gopeed、NetBird 与应用侧 SAML（LOGOUT-R-017/018、R-025/026）移出本版；LLNG-READY-R-001 旧版升级不豁免 | [LLNG 上线要求](../../modules/llng/dev-docs/requirements/llng-production-readiness.md)及计划、[双向登出计划](module-iam-bidirectional-logout.md) §1 | LLNG-READY-R-010 在本版只按其余 OIDC Consumer 结算；R-017/018 此前已因 Nextcloud 移除 SAML 废弃 |
| 3. Incus M8（INCUS-R-039—R-042、R-046）拆到后续计划 | [Incus 计划](incus-module.md) M8 行及 §8.3 | 不阻塞 incus 本版发布；ID 仍在原计划登记，以满足需求覆盖门禁 |
| 4. APPCAT、DIRSYNC 不是 nextcloud 与 user_portal 的发布门禁 | [应用目录计划](app-catalog.md)、[目录事件订阅计划](directory-event-subscription.md)开头说明 | 这两个主题的未完成项不阻止这两个 Module 晋升；主题本身继续实施 |
| 5. AUTHUX-R-001/002/004/005 与 PORTALUX-R-033 改由 LLNG 承接 | [入口与登出要求](../requirements/auth-entry-and-signout.md)、[门户体验要求](../../modules/user_portal/dev-docs/requirements/portal-experience.md) | 判据已改写、ID 不变；LLNG 改密计划只证明 LLNG 页内改密，不覆盖“转到门户改密页”，全部待 nans 实测 |
| 6. LLNG-READY-R-009 只测 LLNG 自身，不再与 Casdoor 比较 | LLNG 上线要求与计划 M1b | 2026-10-23 finance 基线保留为历史；当前候选待 nans 重测 |

postgres 与 immich 本次无范围变化，按各自现有判据验收。

2026-12-06 用户追加两项决定：PostgreSQL 升级往返改在独立组 `modules-postgres` 执行，回退接受用快照恢复完成
（结果见[升级计划](upgrade-testing.md)）；Incus 镜像仍存各租约 project，Provider 在 `limits.disk` 上加白名单镜像大小
作为余量（用户当天重新决定，见 [Incus 计划](incus-module.md) §18.3）。

### 2026-12-06 nans LLNG 与应用验收的测试资源清理

r2 栈（`/srv/llngrel-r2`）经驱动 `clean` 删除，备份目录 `/srv/llngrel-r2-backup` 的 4 个子卷按记录路径逐一删除后移除目录；
g1-r17a/b/c 栈及其测试账号已删除（专属容器、卷、工作区为零）；旧基线镜像 `anas-llng-old-baseline:20261023`、私有
配置与测试口令文件、探针脚本及 `/tmp` 下本任务脚本已删除；Go 模块代理已停止。任务 Docker/containerd 暂留，供门户
建号决定后复测，复测结束后停止。结果与证据见 [LLNG 上线计划](../../modules/llng/dev-docs/plans/llng-production-readiness.md)
“2026-12-06 M2 收口与 r17 镜像基线”。

## 2026-12-06 晋升结果

- 已晋升 release：versitygw、incus（revision 5）、llng 与 postgres（同批，互为依赖）。
- 2026-12-07 追加晋升：forgejo（revision 3）、immich（revision 2）、nextcloud（revision 13）、user_portal（revision 1）。
  LLNG 因退出确认补丁变更升为 revision 18（镜像 ID `sha256:e675a6f2…`），r17 基线作废，r18 复验结果见 LLNG 上线计划
  “r18 退出确认修复与复验”。LLNG R-001 按用户决定（2026-12-07）保留 r9→r18 升级路径，但应用账号不保留（`sub` 自 r12
  改为 `anasIdentityAnchor`），需管理员手工重新关联。
  2026-12-07 AUTHUX-R-005 补测发现锁定（AD Bind 775）且须改密的用户仍可看到改密表单，LLNG 加补丁
  `0002-ad-change-form-bind-codes.patch` 升为 revision 19（平台清单 `sha256:63503c0d…`，镜像 ID `sha256:c39e0195…`）；
  升级路径改为 r9→r19。r19 复验（改密、原生 Perl、r9→r19 升级、缩减复核）全部通过，见 LLNG 上线计划
  “r19 AD 改密表单修复与复验”；[登录入口计划](archived/auth-entry-and-signout.md)已完成归档。
  r18 各次重建镜像 ID 不同仅因 BuildKit 构建证明清单，平台清单相同，内容未变。
- 证据：nans `/srv/anas-release-test-nans-1113/archives/20261206-llng-release/`（SHA256SUMS 同目录）；
  逐项结果见各模块配对计划。
- `go run ./cmd/check-release-modules` 通过（无待审依赖）。

## 2026-12-17 mm2 原生 ARM64 初验

用户指定 mm2 执行 ARM64 验收。五个 Module 尚未完成 ARM64 发布验收，发布目录保持 amd64。
本轮在 aarch64、1 vCPU、5.8 GiB RAM、根盘可用 14 GiB 的共享主机串行执行，未改动已有服务。
测试夹具取自 `9075f0eb`，Hook 测试程序由当前工作树（含未提交的 go.mod/go.sum）使用 Go 1.26.12
交叉编译，GOOS=linux、GOARCH=arm64、CGO_ENABLED=0。测试包 SHA-256
`65831e7c1f07f441f0cc30d6f06943ae7edf930a1fec17c8190c49d65e511a61`。

- Hook 顶层测试通过且无跳过，Forgejo 37、Incus 18、Nextcloud 32、VersityGW 5、LLNG 34。
  LLNG 首轮因宿主缺 jq 失败 4 项，改用 mm2 已有 r19 arm64 镜像
  `sha256:fabf5c4fb41a834711816327e4678a881da82f86dcf905cbecc5819f66b9bdfb` 只读断网重跑通过。
  LLNG-READY-T-009 在同一镜像通过 UID 33 加载检查及 8 文件 190 项 Perl 断言，尚未验证正式构建来源。
- RELPUB-R-001/002 不据此结项。仍需验证正式候选构建、LLNG-READY-R-010 消费者矩阵、
  Nextcloud 与 Forgejo 登录退出及生命周期、VersityGW S3 协议与隔离轮换恢复、Incus 真实计算流程。
  mm2 无 /dev/kvm，INCUS-R-030 需独立 Incus/KVM 后端。共享主机上尚未部署完整测试栈。
- mm2 证据目录 `/home/ubuntu/anas-arm-1217.OtnMUxge/`，SHA256SUMS 摘要
  `8ec30979381ed840807a2412f71dad93c87bac85e845d58d68e78deecfbbc40e`。
  本机 `/tmp/anas-arm-mm2-1217-r01/evidence.tgz` 已逐项校验。远端临时测试包与解压目录已清理。

## 2026-12-17 mm2 原生 ARM64 增补验收

### 构建与制品

源码基线 `c947780b` 加 Forgejo Actions Controller 的 Dockerfile 修复，见 Forgejo 计划。
打包时 HEAD 为 `844f4dd1`，已核对上述提交间 modules、cmd、internal、contracts、.github 无差异。
使用临时清单补入 linux/arm64，按工作流执行 `package-module --platform all`，包含预编译 Hook。
五份包在 mm2 校验 SHA-256、解包执行 VerifyUnpacked、检查两种 ELF 架构，并以 ARM64 Hook
实测拒绝未知 ABI，全部通过。未上传，也未改正式清单。实机业务测试由源码工作区部署，
不代表已从远程仓库安装这些包。临时本机目录 `/tmp/anas-arm-mm2-1217-r01/bundles/`。

| Module | 候选包 SHA-256 |
| --- | --- |
| forgejo | `d07ca1aec0ea92e8b6c84114d9397f7d4b388b6c3c9a07dae87368a57b6d2150` |
| incus | `36dfbb91a61fe73fb384980924a76e7bc8368978d6bc61406d50944cf7020a79` |
| llng | `46f194668e303ec3ef4286cb6ab95658fd289ec1dc765dd906953edc05aceb6c` |
| nextcloud | `98c3a826d96e0a4f597a5246e374feb8e9e3a01ca28408e63a1933e79653517d` |
| versitygw | `fd1e9c2625c9aa6ca1412e0f65b7454e26876ceadb5c5e621b4640896c103434` |

mm2 工作目录 `/home/ubuntu/anas-arm-1217.OtnMUxge/`，`pack17.log` SHA-256
`09ecbee9f600c639099e1c17b4e12230398a18a9754ae8596903b1669cb0dc7c`。
nans 独立构建及 Incus/KVM 证据 `/srv/anas-armtest17/arm17-evidence.tgz`，SHA-256
`f918abc9993dba2fffbbaa42cee2edd9c742ac8182d2104f9125ba78cb195fa3`。
首次辅助构建连接了 nans 系统 containerd，已停掉该测试引擎，未清除系统镜像缓存。
后续构建改用新建的专属 containerd。两机的本地副本均非共享持久归档。

### ARM64 结果与限制

| Module | 实测 | 未完成 |
| --- | --- | --- |
| VersityGW | S3-T-001 全部 11 组通过，含双资源隔离、轮换、重启与空工作区恢复 | 可进入 ARM64 发布准备，尚未更改正式清单或上传 |
| Incus | mm2 原生 provisioner 控制 nans 的独立 KVM 测试环境，容器、卷、虚拟机及网络 63 项通过 | 后端及客体是 amd64，未验证完整 ARM64 宿主及 Runner |
| Nextcloud | LOGOUT-R-015/016 浏览器路径、WebDAV、重复部署通过。直接删除 LLNG 存储不触发即时登出 | 服务重启持久性及联合备份恢复 |
| Forgejo | R-050 的 Git、LFS、Package 与重复部署，R-051、R-060、LOGOUT-R-021/022 通过 | R-050 恢复未验；R-052/053 无真实 ARM64 Actions Runner 验收 |
| LLNG | T-009、持久密码配置、密码策略、Nextcloud、MeshCentral 与 Forgejo 部分实机路径通过 | R-010 全消费者矩阵、升级与恢复等判据仍缺 ARM64 证据。本轮排除 Mail |

### 联合备份中止与清理

mm2 使用独立 Docker、containerd、网络命名空间及 Btrfs 回环盘。两次 OIDC 配置失败及
PostgreSQL 拒绝复用未确认数据见 Forgejo 计划。测试命名空间修正入口转发后，九模块普通
apply 和重复 apply 通过。为容纳快照，临时盘由 2400 MiB 扩至 3584 MiB。联合备份
`20261217T111509Z-adad9c5c`（事务 ID）在导出恢复镜像阶段中止。独立测试引擎镜像占用约
7.05 GB，导出还要在 Docker 临时目录和工作区写入归档。当时根盘仅余约 4 GiB，工作区约
1.5 GiB。主动终止指定导出客户端后后台仍写入，为避免根盘写满，停止测试引擎。最低观察到
根盘剩余 1.6 GiB。CLI 报 `image_capture_failed`，测试栈自动重启未完成，无可验证联合备份。
未更改业务工作区。后续在有充足独立空间的 ARM64 环境重新部署，验证备份、修改数据、恢复与逐项对照。

2026-12-17 11:20 UTC 清理复核：临时引擎和 containerd 已停止，专用挂载、回环盘、网络、
转发规则、测试密钥和数据已清理。mm2 原有 25 个运行容器名称与 ID 前后一致，无需恢复业务服务。
根盘恢复约 14 GiB 可用。mm2 目录下 `evidence17.tgz` SHA-256
`80b877686e54a37a09c224ea12bf70558c53e003188342b500cff06df543b31b`，已核对内部摘要。
含运行结果与临时驱动，原始日志和宿主对照留在同一受限目录。RELPUB-R-001/002 不因增补实测改变状态。

### 2026-12-17 ARM64 备用设备可行性

whlspad（OnePlus Pad 2 Pro，Ubuntu 26.04，aarch64）8 核、14 GiB 内存，/home 为 Btrfs，
可用 154 GiB。临时网络命名空间内 bridge、veth 和 NAT 检查通过。同一批五个双架构候选包
离线复验通过，含包摘要、VerifyUnpacked、双架构 ELF 和 ARM64 Hook 拒绝未知 ABI。
初次 umask 077 解包改变模式位导致校验失败，在私有目录内改用 022 重新解包通过，临时目录已清理。
未安装 Docker、Compose 和 btrfs-progs，chrony 未同步，设备时钟为 2026-07-27 UTC，
GHCR、Docker Hub 与 Ubuntu 源 TLS 校验均失败。校时并准备隔离引擎后适合补测联合备份恢复。
内核明确未启用 CONFIG_KVM，不能补 ARM64 KVM 验收。未改变发布结论。

### 2026-12-17 199 续验环境准备

已按用户授权将 whlspad 系统时钟对齐工作站、写入并回读硬件时钟；Ubuntu 源返回
HTTP 200，GHCR 和 Docker Hub 均完成 TLS 握手并返回预期的未认证 401。未确认长期 NTP 同步。
安装并保留 Docker 29.1.3、Compose 2.40.3、Buildx、Btrfs 工具。系统 Docker 已启用。
临时验收引擎使用独立 containerd、Docker 套接字及网络命名空间。内核没有 dummy 网卡驱动，
在专属网络命名空间创建桥接口代替。工作目录为 `/home/whl/anas-arm199-1217/`，临时
`/data` 绑定此目录下的 Btrfs 子目录。已加载 Forgejo 与控制器 ARM64 镜像。部分依赖标签
返回 manifest unknown。下载与构建期间 SSH 断开，重连超时，未确认进程及临时挂载终态。
恢复连接后先复核时间、电源、隔离环境与镜像，再补齐依赖并执行联合验收。
本次没有新增业务通过项，Nextcloud 与 Forgejo 的恢复仍待验证。

### 2026-12-18 whlspad ARM64 联合部署

恢复 SSH 后复核系统时间、电源、Btrfs 绑定与隔离引擎。沿用 12 月 17 日候选源码与
Forgejo 修复镜像，CLI SHA-256 为
`1a7e02dac6abec405ea44518e540f31622ccc17a8fd0e4eaeeb5bbfac1d9398e`。
其余依赖使用本机 ARM64 构建或镜像仓库拉取，Lego 首次解析上游失败，重试通过。
16 个部署镜像逐一核对 arm64。独立网络内为应用回访入口 9000 配置回流转发。
首次 apply 成功，部署 `20261217T164704Z-a35981ba`。九个模块包括 Samba DC、Lego、
Traefik、PostgreSQL、LLNG、eturnal、MeshCentral、Nextcloud、Forgejo。

Forgejo 托管 5 组通过。浏览器构建期间设备挂起，唤醒后临时阻止再次挂起。
首次构建 flite 下载中断，改为并行拉取依赖并用 apk 校验安装 Chromium Headless Shell
159.0.8154.58。含浏览器的 17 个镜像 ID 见同一受限目录的 `full/ids`，该文件 SHA-256
`260c78a9f244aae598789be47a2fbacbb337b201df6e162edacca47c55def3fe`。
重复 apply 到 `20261217T165928Z-80e74de8`，再单独重启 Nextcloud，两个阶段均复验
Git 分支提交、LFS、包和 WebDAV 文件通过。详见 Forgejo 与双向登出计划。

`anas backup create --mode snapshot` 生成 `20261217T170251Z-bfd20f89`，报告停服
150 秒。`anas backup verify` 检查 1 份、0 个问题。镜像归档 `meta/compose-images.tar`
5,527,017,472 字节，SHA-256
`a3f13d403e78f122ff37ec873c37291a1dffb9171137c8ff0aea2717d87f0f6f`。
CLI 提醒配置与生成的密钥为明文。备份保留在 199 的 `/data/anas-iam-backup17`，
该目录及上级均为 root 0700，未复制到仓库或外部。备份后两应用均读回原数据，再分别
创建 Git 分支、改写 WebDAV 文件并确认变更生效。

同机恢复校验 7 项、0 个问题。按返回指令启动后，新增分支消失，原有分支、LFS、
包和 WebDAV 文件一致。`full/base17` 与 `full/after17` 逐字节相同，涵盖配置、
锁文件、密钥文件的摘要与 18 个容器的镜像 ID。恢复后的 Nextcloud 浏览器退出
3 组通过。证据包 `/home/whl/anas-arm199-1217/evidence199.tgz` 为 199 本机
root 0600，SHA-256 `d03146b2d18bed991694ddb2bcf9766a7adbce25c01a16e6af82b22a1b6c2775`。
原始日志留在同一受限工作目录，未做异机归档。此次补齐同机恢复，不覆盖空机迁移、
ARM KVM 或其余消费者矩阵。RELPUB-R-001/002 状态不变，未调整正式发布平台。

收尾：`anas stop` 成功，隔离引擎运行容器数为 0，保留 17 个镜像、工作区及备份。
系统与隔离 Docker 均运行，系统 Docker 已启用自启。解除临时挂起限制，确认
`suspend.target` 回到原始 static 状态。临时网络命名空间与绑定挂载未配置开机恢复。

#### 2026-12-18 199 上的 Nextcloud 与 LLNG 补验

沿用以上 ARM64 环境，当前仓库 HEAD `844f4dd1`，包含未提交的验收用例调整。
RELPUB-R-001/002 状态不变，暂不能判定两模块已完整通过 ARM64 发布验收。

- [Nextcloud 34.0.2-r13](module-iam-bidirectional-logout.md) 双向退出 5/5，
  五分钟内完整签名 Cookie 可重放回跳，未恢复登录。r7 直接升级后旧用户登录 400。
  经确认仅在独立工作区手工迁移一个旧 UID，文件 ID、内容、DAV 引用及原用户登录
  核对通过。自动升级未解决该兼容问题。
- [LLNG 2.23.4-r19](../../modules/llng/dev-docs/plans/llng-production-readiness.md)
  已补验目录事件、门户、Passkey、OIDC、SAML、恢复、轮换及 MeshCentral 实际撤权。
  T-008 历史 r9 标签标记 ARM64，镜像内为 x86-64，未能在本机原生建立升级前状态。
  需先解决历史基线问题，再验证升级保留和应用账号变化。

199 受限目录 `/home/whl/anas-arm199-1217/r18/evidence18.tgz` 共 42 项，root 0600，
SHA-256 `88dfb5bc907f789056efc0fd7c398cb9d856c6c0474737249a27dd4b073e7718`。
原始失败日志、备份、测试专用角色与工作区保留在本机，未异机归档。anas stop 成功，
隔离引擎无残留容器。系统与隔离 Docker 均 active，取消临时挂起限制及恢复定时器，
suspend.target 为 static。

#### 2026-12-18 199 升级验收结论更新

- Nextcloud 旧 LDAP 账号按用户确认走[手工迁移](../../docs/operations/runbooks/nextcloud-legacy-uid-migration.md)。
  199 上单个未加密账号的演练满足该路径。直接升级后旧账号登录 400 的风险保留，
  升级前须确认 UID 并安排迁移。
- LLNG-READY-R-001 / T-008 在 199 使用 r9 标签源码、原版 2.23.2 软件包与 ARM64
  原生依赖重建，升级至 r19 通过。确认四张会话表内容、中央会话和公钥，Vikunja
  账号按已知变化从 5 变为 6。首次旧版启动密钥未就绪，复测等待密钥可用后通过。
  [LLNG 计划](../../modules/llng/dev-docs/plans/llng-production-readiness.md)记录基线和限制。
  已发布的 r9 ARM64 镜像仍不能原生启动，不可直接用于回退。
- 本轮两条约定升级路径已完成，未变更正式发布范围及 RELPUB-R-001/002。
  证据包 `/home/whl/anas-arm199-1217/r19/evidence19.tgz` 在 199 本机，root 0600，
  SHA-256 `f3773b3676f7d759c4166845e53b23250a33aed9acea80253727cf3edac78c45`。
  已停栈，隔离引擎无容器。系统及隔离 Docker 均保留运行，suspend.target 为 static。
