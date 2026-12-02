---
doc_type: plan
status: done
created: 2026-09-30
updated: 2026-12-02
---

# Nextcloud 回收站配置测试实施计划

验收依据：[回收站配置要求](../../requirements/nextcloud-trashbin.md)。本主题没有独立架构文档；
实现入口与边界见[技术文档](../../../docs/technical.md)。

## 里程碑与归属

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M0：默认值、occ 类型及失败路径 | R-002 | 已完成 |
| M1：真实运行配置、WebDAV 行为与测试清理 | R-001、R-003—R-009 | 已完成；最终双架构运行证据及清理已记录 |

## 实施检查表

- [x] Hook 测试验证默认值、合法覆盖及非法布尔值拒绝。
- [x] 执行真实启动脚本配置块，捕获 occ 参数并注入两条写入失败。
- [x] 新增专用服务端 E2E 脚本，接入 domain-separation 的 full 测试级别。
- [x] 编写 E2E 判据反例：认证失败、跨用户路径、清理故障和密码参数泄漏。
- [x] 新增机器用例、双向 TEST_CASES 标记和生成用例目录。
- [x] 在固定 Nextcloud 34.0.2 的专用 amd64 部署执行并封存真实报告。12 月较早的 ARM64 制品也通过了完整 WebDAV 矩阵。
- [x] 在最终 ARM64 制品上完成开启手动删除后的永久删除和清空。
- [x] 在最终 ARM64 制品上完成同一轮 NCT-T-002 的五组断言。

## e2e 执行记录

下表记录首次通过各项断言的制品。12 月最终 ARM64 制品的整套超时及 R-005 定向结果见本页末尾。

| 需求 ID | 脚本 | 环境 | 执行日期 | 结果 |
| --- | --- | --- | --- | --- |
| R-001 | `server-nextcloud-trashbin-e2e.sh` | finance 独立 Docker amd64 / nans 专属 QEMU ARM64 | 2026-11-03 / 12-02 | amd64：默认值与真实运行类型通过；ARM64 配置运行通过 |
| R-003 | `server-nextcloud-trashbin-e2e.sh` | finance 独立 Docker amd64 / nans 专属 QEMU ARM64 | 2026-11-03 / 12-02 | amd64：已认证单项永久删除和清空403，内容保留通过；ARM64 配置运行通过 |
| R-004 | `server-nextcloud-trashbin-e2e.sh` | finance 独立 Docker amd64 / nans 专属 QEMU ARM64 | 2026-11-03 / 12-02 | amd64：原生MOVE还原、GET内容逐字节比对通过；ARM64 配置运行通过 |
| R-005 | `server-nextcloud-trashbin-e2e.sh` | finance 独立 Docker amd64 / nans 专属 QEMU ARM64 | 2026-11-03 / 12-02 | amd64：启用后单项永久删除、清空及列表为空通过；ARM64 配置运行通过 |
| R-006 | `server-nextcloud-trashbin-e2e.sh` | finance 独立 Docker amd64 / nans 专属 QEMU ARM64 | 2026-11-03 / 12-02 | amd64：真实Expiration服务59/61/366天和disabled边界通过；未声称长期cron实测；ARM64 配置运行通过 |
| R-007 | `server-nextcloud-trashbin-e2e.sh` | finance 独立 Docker amd64 / nans 专属 QEMU ARM64 | 2026-11-03 / 12-02 | amd64：显式隔离socket/data-root/workspace正例及本地拒绝反例通过；ARM64 配置运行通过 |
| R-008 | `server-nextcloud-trashbin-e2e.sh` | finance 独立 Docker amd64 / nans 专属 QEMU ARM64 | 2026-11-03 / 12-02 | amd64：成功与失败轮配置恢复、临时用户删除通过；ARM64 配置运行通过 |
| R-009 | `server-nextcloud-trashbin-e2e.sh` | finance 独立 Docker amd64 / nans 专属 QEMU ARM64 | 2026-11-03 / 12-02 | amd64：stdin传密和0600报告、9项本地反例通过；ARM64 配置运行通过 |

## 验证入口与文档同步

`test-env/cases/nextcloud-trashbin/cases.yml` 为用例来源；README 由生成器生成。
模块 README、双语技术文档和 `test-env/README.md` 同步记录执行入口。
本地执行结果只证明 Hook、测试判据和文档契约，不替代上述真实运行验收。

## 当前结论

回收站子主题已完成。整体发布的升级和其他应用组合见配套发布计划。

## 2026-11-02 发布标准复核

评审基线：`master` `6e6a777ed6e9765ad2aca4222851b7a5ed1dd4ac` 加本轮评审工作树，nextcloud `34.0.2-r12`；目标为 manifest 既有范围的 release、linux/amd64 与 linux/arm64。

当前结论：不通过完整发布评审，M1 保持实施中。NCT-R-002 的 Hook/启动配置单元边界通过；本轮 `test_nextcloud_trashbin_e2e.py` 9 项反例通过。NCT-R-001 的真实运行部分及 R-003—R-009 的 WebDAV、保留期、环境和清理仍未执行，不能以驱动测试关闭。

双架构 hook bundle、静态 Compose 和 Hook 本轮通过。门户计划 §21.10/21.11 已补齐 Casdoor 四方联动及真实原生菜单，不再沿用其早期退出失败；它们不覆盖本回收站矩阵，也不覆盖根计划的全部 Provider/协议或真实版本往返升级。下一步在明确指定的隔离部署执行既有回收站脚本并保全证据，再补完整发布范围。本轮未连接或修改远程部署。

本轮未发布 bundle 的源码上下文 `sha256:7f0bfadd513f74f436de8fb21b81839ee89e7c17b615d2d873d27a7b2eb84b1b`，内容 `sha256:b83b8f4207ab06021b9c12cccdba0f12514f6f6daa3a3cdc3927fc1c149d207e`，tar SHA-256 `af180e28e5e69b1ee094c4807ce1dcc13223fb3e0d81679d1c7cff941570bf88`。由 `package-module --platform all` 生成；内容包含双平台 hook，不代表容器构建/运行验收。该输入基线不含随后本轮计划及链接整理。

审查发现与后续顺序见[七模块发布评审](../../../../../dev-docs/reviews/2026-11-02-seven-modules-release-readiness.md)。本轮原始日志、反例及包保存在 `/tmp/anas-release-review-20261102/`；它是本地临时证据，不是共享耐久归档。关键撤权及传密代码清单 `reviewed-source-sha256.json` 的 SHA-256 为 `e0dd189514427f3378318ccec68393c8c92a6656668a92203f90358f0955c8c2`。未执行本轮真实服务器 E2E，也未将历史通过自动计给当前候选。

## 2026-11-02 OIDC 退出扩展与 finance 验证（进行中）

用户已确认小型扩展 `anas_oidc_logout`：只拦截受管 `anas` OIDC Provider 的原生 SLS，先撤销本地登录和 OIDC session 映射、提交匿名会话，再请求 IAM；回跳以 300 秒签名 cookie 和服务端一次性 nonce 验证 state，拒绝重放、跨浏览器和新登录后旧退出流程。IAM 故障显示本地已退出、统一退出未完成，并允许限时重试。不新增数据库或独立服务。

已在 finance 的隔离、只读、无网络 PHP 容器执行控制器原生测试，7 组判据通过；Nextcloud Hook 测试通过。此结果仅覆盖实际控制器与服务替身，不代表全局 middleware/DI、真实 cookie 属性和浏览器退出已验收。当前 amd64 正式 Dockerfile 镜像已构建成功，证据 `/home/whl/anas-release-test-20261102/build-nextcloud.log`；当前仍待真实 ANAS 新装、回收站矩阵、浏览器一次性 state 及 IAM 故障测试，M1 未关闭。

### 2026-11-03 新装网络失败与传密修复

全新 finance 候选已完成原生 Nextcloud 34.0.2 初始化；官方应用元数据 13,783,868 字节在每次 120 秒限制内仅收到部分内容，重试后耗尽健康窗口并进入补偿，不记新装通过。下一轮仅预置同版本官方公开 custom_apps，再由原生安装器启用和验证；官方元数据 SHA-256 `72040d3adf97ce74a69a6bb5c9e73928b1c14709edc9fe123caa33fe5e71ab14`，previewgenerator 5.14.0 `8a9e20a883f67224f8e73947afb476d9809bd7991ac0cd92d7fafcedbe65ca87`、notify_push 1.3.5 `8f23bd4c355cff1527a54c30dc668e635239c7eae8900c6de4526d32bab54806`、user_oidc 8.11.0 `887920504c2f0e0d055abd66225ee7b66d756f50fe5a3739779d6b2ce108633f`。未复制旧账户、配置或业务数据。

按发布检查表 §6 修复两处已观察的 Secret argv：OIDC 使用固定上游支持的 `--clientsecret-env`，LDAP 密码经 stdin 进入小型 PHP launcher，随后在进程内调用原生 `ldap:set-config`，保留其加密存储/缓存清理；原生错误输出不带回密码。当前正式 amd64 修复构建通过，index `sha256:36103c8435c0c16533c4caecc885ec0bccc260d39916bd7d2e3a6cb637578255`，日志 `build-nextcloud-secret.log`；新增 `modules/nextcloud/tests/ldap-password-e2e.sh` 验证 UID33 下的实际 OS argv/console 输入边界。此修复和应用退出扩展仍等待实际安装、浏览器和 WebDAV 全矩阵收口。

保留 c 候选的真实检查进一步发现 launcher 未按 Nextcloud 34.0.2 原生 console 的两阶段参数绑定运行：先后遇到 `loadCommands` 输出接口类型不符、全局定义不接受 ArrayInput 的命令参数。修正为与原生一致的 ConsoleOutputInterface 和进程内 ArgvInput，不修改 OS argv 或 `$_SERVER['argv']`；严格替身同步验证这两个实际边界。2026-11-03 finance 保留候选的 UID33 原生 `ldap:set-config` 检查退出码 0，凭据仅在 finance 经 stdin 传递。证据 `/home/whl/anas-release-test-20261102/nextcloud-native-cli-diagnostic.json` 与私有日志；这只是对失败候选的诊断，不计为 ANAS apply 成功或完整新装通过。源码增量16 SHA-256 `c34e0f4872079f248a4a66ccf31340dffbd4e62ebe48ef56bfd11e99a33a1582`；当前仍需在重建镜像上验收新装和完整功能。

### 2026-11-03 当前正式镜像的补验边界

f 全新工作区 `/data/anas-release-llng-1102f` 的正常 ANAS apply 已通过，
当前 Nextcloud 镜像为 `sha256:b293fe5eddc06440c3657ad9f4701264d39344565f76f3eee93520a3502a6c63`。
原生 HTTP 四项双向退出和13项故障/state检查通过；每个方向均有同用户独立 SID 与
另一用户对照，旧 Cookie 明确401，错误/跨浏览器/篡改/重放403，新登录上的迟到
退出回调409且新会话仍有效。精确执行记录和失败重试保留在 LLNG 配套计划。

目录事件 b 仍为失败记录：已建立三个真实会话，随后状态查询超时，缺少应用撤销的
最终断言；不能用中央会话已删或后续队列自然清空代替该轮验收。当前排队按同一镜像
重测目录事件及正式 WebDAV 回收站入口，原始证据只留 finance。真实浏览器整套尚未
通过，NCT M1 不变。公开源码增量35为9文件/37209字节，SHA-256
`8230e423f3f87f2d9e44a0a57fa5650b2ba79badf0bd1c976ab32882f14c738e`；
浏览器用例已收紧为只接受明确200身份或401拒绝，5xx及缺身份的200不能算撤权通过。


2026-11-03 顺序启动 b 轮已通过：停止本任务闲置 MeshCentral 和 finance 浏览器，保持门户运行，精确核对当前 Nextcloud `b293fe5e…` 与 workspace 标签后，5个服务（主服务、cron、Redis、imaginary、push）均运行且健康。结果 `/home/whl/anas-release-test-20261102/nextcloud-current-start-b-1103-result.json`。这是原生启动健康子项，不是回收站 WebDAV 或浏览器退出验收；这两项下一步顺序执行。主机内存 PSI 阻塞仍明显，未据此调整产品健康窗口、停止生产容器或清空目录队列。


本机浏览器a轮原始结果为5项失败，首项144.924秒时未能回到应用origin，之后四项连接拒绝；不是5项业务断言都已执行。独立SSH隧道随后确认远端关闭，本机监听消失；finance侧Traefik/Nextcloud仍健康、未OOM、无重启。测试会话和账号清理通过，临时凭据删除。b轮使用重新建立并带存活探测的任务ControlMaster/回环转发，另有本机端口监控；未沿用中断的授权流程或放宽原断言，结果待完成。


浏览器b轮两个标准退出方向通过，目录事件/IAM故障/迟到回调三个边界未完成或失败，整轮不通过。准确阶段和后续观察器优化见LLNG计划当前记录，不能用前两项替代NCT真实WebDAV或其余退出边界；c轮仅重跑三项失败，60秒传播上限不变。


2026-11-03 WebDAV b轮真实运行未通过：默认配置与类型、禁止永久删除和清空两组通过，随后恢复文件MOVE返回HTTP412（期望201/204），未执行后续保留期和启用删除。报告 `/home/whl/anas-release-test-20261102/release-source-increment35/test-env/reports/nextcloud-trashbin-6ilefjnk.json`；驱动结果 `nextcloud-trash-current-b-1103-result.json`。清理通过：配置已恢复，临时用户已删除。当前正核对固定34.0.2的RestoreFolder和SabreDAV请求前置，尚不把412归因为产品不允许还原；NCT-R-004/005/006仍未通过。浏览器d轮也仍失败，详细阶段和下一f轮测试编排见LLNG配套计划，未放宽目录60秒要求。


WebDAV412的源码边界已确认：固定镜像的 `apps/files_trashbin/lib/Sabre/RestoreFolder.php::getChild()` 返回null，SabreDAV `DAV/Server.php::getCopyAndMoveInfo()` 把未抛NotFound的查询视为目标已存在，因测试请求 `Overwrite: F` 提前拒绝；尚未调用还原本身。测试现使用该特殊还原接口所需的 `Overwrite: T`；上传后删除阶段已明确确认活跃路径404，仍须GET比对还原内容，不放宽NCT-R-004。官方[回收站API](https://docs.nextcloud.com/server/stable/developer_manual/client_apis/WebDAV/trashbin.html)确认MOVE至特殊restore目录，由服务还原至原位置；固定34.0.2的具体Overwrite行为以安装源码核对为准。产品代码未改。9项原测试反例通过，NCT-T-002 implementation_digest `sha256:0803235d868ee007ca2cc0145e8521e3e6f5dba469b49fdc01e35c14703ad973`，配套1主题3项catalog/README检查通过。公开增量40为5文件/9532字节，SHA-256 `e737201743953c552993ef795b2e7712925b24dfc45f057de7605b0c4d98b37b`；c轮在浏览器清理结束后顺序重跑完整WebDAV判据。

浏览器f轮目录撤权及IAM故障/state检查通过，迟到回调仍未完成，清理通过，详见LLNG配套计划。不能据前两项关闭NCT整体或尚未通过的WebDAV恢复。


2026-11-03 WebDAV c轮完整5组通过，实际候选仍为 `sha256:b293fe5eddc06440c3657ad9f4701264d39344565f76f3eee93520a3502a6c63`：默认配置/类型、禁止永久删除与清空/还原内容一致、真实Expiration合成时间边界及disabled、启用删除后单项/清空/列表消失、恢复配置与删除临时用户。报告 `/home/whl/anas-release-test-20261102/release-source-increment40/test-env/reports/nextcloud-trashbin-vkca3x45.json`，passed=true、cleanup_passed=true。b失败和c通过的报告/日志/驱动及公开增量40一并封存在 `/home/whl/anas-release-test-20261102/archives/20261103-nextcloud-trashbin-current.tar.gz`，12375字节，SHA-256 `3359aad566d66419ebb06172dd0a57c9633a01a255fa2d695606154e202d359d`。未把修测试请求头说成产品修改，也未将amd64证据复制成ARM64或整体发布通过。


2026-11-03 当前amd64组合的真实浏览器完整5项在最终l轮同轮通过：应用与IAM两个退出方向、目录后台撤权33.831秒、IAM故障时本地优先退出/恢复重试/一次性state安全边界、旧回调拒绝且新登录保留；测试会话、账号与Mac凭据清理全部通过。精确脚本/镜像/报告摘要及原失败保留见LLNG配套计划最终l记录。结合WebDAV c轮5组，当前amd64这两套范围已补齐。仍不宣称ARM64、其他Provider及完整升级/发布门禁已通过，NCT M1保留目标ARM64待验。

2026-11-04 ARM64正式镜像构建、实际aarch64 PHP执行及退出扩展语法检查已通过；
manifest、归档与日志摘要归[双向登出计划](../../../../../dev-docs/plans/module-iam-bidirectional-logout.md)
“Nextcloud ARM64 正式构建与原生 PHP 检查”。它未运行ARM64 WebDAV/回收站或完整
目标部署，NCT M1的R-001、R-003—R-009仍保留目标实测缺口。

2026-11-14 共享用例门禁发现 NCT-T-001 的整文件实现摘要过期。审阅
`modules/nextcloud/hook/main_test.go` 当前 diff，变更仅为既有地区格式测试增加默认/显式
电话区号断言，未修改回收站判据、故障注入或实现。Hook 完整包本机通过（4.387秒），
据审阅将 NCT-T-001 implementation_digest 更新为
`sha256:0344815625e6fa2414e07dc98fcabef3c5b0ecf1d80d173a2cd9bc022f655134`，
并由生成器同步用例文档。此项是追溯维护，不追加产品验收范围，也不关闭 ARM64 缺口。

### 2026-12-02 当前 ARM64 镜像与分块重试

nans 私有命名空间使用原候选 Dockerfile 构建了包含分块上传修复的 34.0.2-r12 ARM64
镜像。15 项源码/测试输入逐项核对，5 个变化文件及清单的增量包 SHA-256 为
`742ac57c966b652c1a18dad2bfc1358b3c25dd60305e89ab7f6779fa753ebf80`。正式镜像
tar 为 692482560 字节，SHA-256 为 `4cd0e5075da91e1698fc30e11dd6ed96ad45ac3f9ab907c2b18b77fe54571819`，
镜像 config SHA-256 为 `15f14c3c42d4ee7995b9bcd1ee6a5e7487527f1a4eb787c005426b2d0cb8f05b`。
在复用相同构建层的测试阶段核对 aarch64，并用目标 PHP 运行分块重试用例：首次成功写入，
重试已提交的分块在原请求迟到失败后仍存在。正式包和测试阶段分开，构建及验证耗时
302.22 秒，专用构建器已停止。原始记录位于 nans
`/srv/anas-release-test-nans-1113/private/resume-1202b/nc-arm-build.json`。
该分块测试没有执行 WebDAV 回收站请求；NCT-R-001、003—009 的 ARM64 配置运行仍待取证。

### 2026-12-02 NCT-T-002 目标架构实测

在 nans 的独占网络和 Docker 引擎中，当前 CLI 全新初始化工作区并在 656.34 秒内
完成原生 apply。核对 Web 和 cron 的 ARM64 manifest
`447df3670f6477841de49f3b00108625052853df1cd66c6ee249998637c1db42`、服务目录标签、
目标进程的 aarch64 和 Traefik 的专属 Docker socket。辅助服务使用 amd64。

首轮默认类型、禁止手工删除、还原内容匹配和失败清理通过，后续命令返回非零。
该轮没有记录失败命令名，仅凭日志无法确定根因。原报告 SHA-256
`ea55ab4a57efe0398a5397317bc9b9e88f4d23f1f36ff1eace4909dc67be9b31`。
单独读取真实 Expiration 服务时，59/61/366 天的返回值符合默认配置。第二轮保留原脚本、
配置和时限，附加仅记录操作类别、耗时和退出码的观察器，50 条命令全部返回 0。
默认值与类型、单项及全量禁止删除后可恢复且字节一致、真实保留期及 disabled、开启后
永久删除和清空、恢复原配置及删除临时用户共 5 组通过。耗时 283.95 秒，报告 SHA-256
`4bff588c64b33c0fac319ce3c150b1d8552f4c95da1450313bad287cffd9c2e1`，
nans 原始记录在 `/srv/anas-release-test-nans-1113/private/resume-1202b/nc-dav2.json`。

### 2026-12-02 新装候选的三个运行差异

在 nans 的专属引擎上分别保留了三种失败现场。最初的 ARM64 镜像带有 root 专用的扩展目录，Web 用户仅复制了空的子目录。原生 SLS 返回 303，但没有发出 state。修复后的镜像统一设置扩展读取权限，安装任务在复制或启用失败时退出。随后 AMD64 新装发现应用商店元数据下载不完整，旧回退路径启用了 `user_oidc 8.13.0`、`notify_push 1.4.2` 和 `previewgenerator 5.15.0`。固定版本安装现按六个既定发布包的 SHA-256 验证下载和缓存，仅在校验通过后解包。自定义应用商店仍可提供下载地址。

新装时上游安装器与 ANAS 任务同时写系统配置，导致部分设置丢失，Nextcloud 内部访问 IAM discovery 返回 404。第一次修复使用上游 `before-starting` 钩子，实测该钩子的 UID 为 33，无法执行需 root 的现有任务。该候选已拒绝并完成补偿。当前实现继续以原身份启动任务，等 Apache 监听本地 80 端口且 `occ status` 确认安装完成后再写配置。

当前公开构建输入共 15 项，包 SHA-256 为 `c71f65bcc9b4bd29385581b5880cd90ef49bbf7f2f7f43f962c8c0aa0fdc5e04`。固定版本为 `34.0.2-r12`。源码在 nans 通过正式双架构构建、分块上传回归及 Web 用户复制完整扩展的检查。amd64 镜像 manifest 为 `sha256:657ddae82767daf57d2608891486a98ea3e8ea006967ab95244afa313eafb6e9`，arm64 为 `sha256:32958a4e9e501d4211d8f39344f3f0e56b1ff1d0a093fba69f59ed51a3c902de`。

AMD64 在全新工作区 `/srv/anas-llng-workspace-1202d79f` 原生 apply 用时 195.29 秒，实际启用 `user_oidc 8.11.0`、`notify_push 1.3.5`、`previewgenerator 5.14.0` 和退出扩展 0.1.0。两个普通目录账号在 Chromium 完成 LLNG OIDC 登录，Nextcloud ID 与各自目录 anchor 一致。两次应用发起退出均观察到 state 和成功回跳，第一个账号退出后，另一个账号仍能访问应用。结果 `stable-browser-amd64.json` SHA-256 为 `c2445b8e77805849dae0173c6c3299a13e808b2cdc00b9646f4d991d3f5744c4`。

NCT-T-002 在上述正式制品上通过全部五组 WebDAV 和清理断言，耗时 17.09 秒，回执 `stable-dav-amd64.json` SHA-256 为 `f33913a04e2600b6ca87f5a537b3c3fb83b96851291f482e9064cd786c9bfffd`。12 月较早的 ARM64 WebDAV 结果仍对应旧制品，本次新 ARM64 制品须独立复验。原始运行记录均位于 nans 的 `/srv/anas-release-test-nans-1113/private/resume-1202b/`。

最终 ARM64 Web 与 cron 镜像的全新安装在 QEMU 下用时 447.15 秒，七个关键服务均核对了镜像或工作区归属。NCT-T-002 首轮通过运行配置类型、禁止删除与还原、保留期和清理。打开手动删除后，第一个永久删除请求等待 120 秒后 curl 返回 28，未取得 204，后续清空未执行。配置已恢复，临时用户已删除。报告 SHA-256 为 `f5797b4911a43bdf6bd0f55ab674baa0bafa4392f2991ec6aa2c9c891e388d21`。另在 Casdoor 双用户 Chromium 中观察到两个真实 OIDC 回调返回 303，两个用户接口返回 200；首次等待同伴页面超时，第二次等待登录页面超时。两轮均清理了两名临时用户，ARM64 的浏览器退出仍缺成功断言。

当前 amd64 与 LLNG 的故障退出复验通过八项，包含本地先退出、同伴仍在线、用户确认重试和有效 state 回跳。`ll-stable-outage2.json` 的摘要及测试细节见 [LLNG 计划](../../../../llng/dev-docs/plans/llng-production-readiness.md)。

在同一 ARM64 工作区原生重启后，以原脚本和原 120 秒的 HTTP 时限复验。此轮在写入另一份合成文件时超时。TCP 建连用时 0.000173 秒，TLS 用时 0.004519 秒，120 秒内未收到首字节。还原和清理通过；该轮未到达开启永久删除的步骤。另一次只在浏览器跟随真实 OIDC 回调、使用用户 API 核对身份的双用户复验，第一人通过，第二人的身份请求超时。两个测试账号已清理。用宿主原生 curl 访问该 Web 容器的回环状态页和对应 HTTPS 入口均返回 200，当时 PostgreSQL 除诊断查询外只有空闲连接。上述观察尚不能将超时归因为删除权限、数据库阻塞或某个具体产品组件。证据为 `stable-dav-arm64b.json`、`stable-browser-arm64c.json` 和 `stable-arm64/webdav3-finite-steps.jsonl`。

R-005 在相同 ARM64 镜像上定向通过。复用正式驱动的环境校验、WebDAV、occ、列表和清理方法，从默认配置新建用户与文件，启用手动删除后，单项永久删除返回 204，列表确认该项已消失。再次写入并移入回收站的两份文件经清空返回 204，随后列表为空。恢复两项配置并确认测试用户已删除，耗时 111.34 秒。`focused-r005.json` SHA-256 为 `d80aeaea85645e0057fdb9e5eda88d3666e09c5379f484c391fe3d769af4f347`。完整五组测试及双用户 OIDC 仍保留上述失败记录。

### 2026-12-02 续跑 ARM64 HTTP 超时定位

相同制品、相同运行配置的正式 WebDAV 驱动再次验证了默认类型、拒绝永久删除及还原，随后 PUT 等待 120 秒仍未收到首字节，配置和测试账号清理通过。在 PUT 未返回的 25 组观测中，访问容器回环状态页有 6 组超时，隔离 HTTPS 入口有 4 组超时，两条路径同时超时 3 组。有 16 个 Apache 进程在 2 秒采样内各消耗超过 1.5 秒用户态 CPU。浏览器随后在首次提交凭据阶段超时，删除了两名临时账号并清空专属引擎的 15 个容器。观察将问题定位到目标 Web 进程或其用户态模拟环境，尚无证据区分二者。

`nc-today-dav.json` SHA-256 为 `0c7e684b704c6bf432c6a0a5faf4110fb087d1fd8270afdedd71b6bcb2ff8539`。`arm-today-observe.jsonl` SHA-256 为 `42e1fba3acb1cf121aa92594c325337cb5f97fee73d17793bf4f28b68db72e46`，只记录请求方法、状态、耗时及进程统计。

仅将模拟 CPU 换为 Cortex-A72 后，永久删除和第二个用户的身份检查仍然超时，架构和镜像摘要相同。最小对照用相同镜像、原模拟 CPU、独立回环和合成静态文件及 PHP 文件，32 次请求全通过。对照回执 `nc-arm-apache-control.json` 的 SHA-256 为 `5ae41c9d0b16f79ec92594cdcb3ca2cb42c0828fc978998b37e4c9b0d59e70b5`。

在镜像内实测到 PHP 跟踪 JIT 配置为 `1255`、缓冲区为 `8M`。只关闭 JIT 并保留 OPcache 后，原模拟 CPU 下的正式 WebDAV 脚本 50 个命令及全部五组断言通过，用时 103 秒。诊断回执 `nc-arm-jitoff-dav.json` SHA-256 为 `526c96da694a9c0977c177f25a811db9e508f3de178e261052a2e922653f4f38`。上游也记录了 ARM64 启用跟踪 JIT 时的故障。[上游问题](https://github.com/nextcloud/docker/issues/2576)

正式 Dockerfile 仅在 ARM64 写入关闭跟踪 JIT 的 PHP 配置。15 项构建输入包 SHA-256 为 `a0642142fe707dacc352cc1b93f97961560a1d4ab9084f660eccb91152f40d48`，两种架构都完成构建、分块上传回归及扩展安装权限检查。AMD64 候选 `sha256:e62dfaaa6850c3697284a5052290299a3ad3f2a71716f4918bbb4d8e3eeebba1` 与先前已通过 E2E 的镜像具有相同的运行配置和原有文件系统层。新增层的 tar 内容为空，核对回执 SHA-256 为 `5b0ea2fcee95b3f4b9967610fb6f09d8253530dac621ef4455fa6a78374ec338`。

正式镜像全新安装在 nans 的独占工作区 `/srv/anas-nextcloud-workspace-1202e7d1` 完成。Web 和 cron 的 ARM64 manifest 均为 `sha256:1ba27dae8f626b082d9cae84bba9139ed46a284f4db4ed26c8ea17ae39499f38`。本主题的五组断言已通过。NCT-T-002 原脚本的 50 个命令均成功，耗时 96.52 秒，最长单步 14.264 秒，未改 120 秒限时。原生拒绝、还原字节、保留期、开启永久删除与清空、临时用户删除及配置复原都通过。报告权限为 `0600`，`jitfix-dav-arm64.json` SHA-256 为 `f7b06d359e711461e4f11ad3ce04b44d3a850170318ed3cd3bfa7eea189b261b`。这补齐了当前制品的 NCT-R-001、R-003—R-009。

同一正式 ARM64 制品与 Casdoor 的 Chromium 组合通过五个断言，用时 51.83 秒。两名普通目录用户的身份锚点均正确，两次退出均送出 state 并通过固定回调。首位用户退出后同伴仍可访问。两名测试用户已删除，运行前后的专属容器集合一致。`jitfix-browser-arm64.json` SHA-256 为 `9a682252ff00af0f06083cd3ab17a484cd72adfb3fb075d89baa8528d8b8c4be`。该轮覆盖 Casdoor OIDC，LLNG 及其他客户端矩阵继续在各自计划跟踪。

归档后，相关三个主题的需求覆盖、用例目录生成及检查均通过。使用文档索引所需字段重新生成后，两份根索引逐字节相同。`jitfix-three-gates.json` 的 SHA-256 为 `1bfd4985c3b7c0b0275c52a13b3369a137ef85142f8577fa8b44e714ef21d0d4`。正式镜像与证据归档见[共享升级计划](../../../../../dev-docs/plans/upgrade-testing.md#2026-12-02-续跑-modules-base)。
