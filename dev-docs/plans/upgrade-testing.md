---
doc_type: plan
status: implementing
created: 2026-09-03
updated: 2026-12-30
---

# 版本升级 E2E 测试实施计划

> 2026-12-06 用户决定删除 Casdoor 与 Authelia Module，LLNG 是唯一 IAM Provider。下文 Casdoor 相关待办不再执行，其历史证据保留但不计入 LLNG 验收；Casdoor 专属判据的处理以配对需求为准，未标记为通过。

验收依据是[版本升级 E2E 测试要求](../requirements/upgrade-testing.md)。当前已建立统一 catalog、精确
基线校验和 Core 真实旧版升级 E2E；服务器 Module runner 与数据探针已经落地，尚需在隔离测试服务器
逐 suite 执行并补齐 Web 首次发布后的第一条历史升级用例。

## 1. 需求归属与状态

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M0：统一 catalog 与版本漂移门禁 | R-001—R-006、R-023—R-025 | 已完成 |
| M1：Core 历史 workspace 升级 E2E | R-007—R-010 | 已完成 |
| M2：Web 首发基线与后续迁移 E2E | R-011—R-013 | 实施中；当前无历史 Web 发布，首发浏览器基线已登记 |
| M3：全部已发布 Module 的服务器升级往返 | R-014—R-019、R-026—R-030 | 实施中；`modules-base` 已通过真实往返，其他适用 suite 的运行结果待补 |
| M4：发布编排、证据与旧测试重新分类 | R-020—R-022 | 实施中；发布前静态门禁、结构化报告和旧测试分类已完成，真实报告待采集 |

## 2. 已落地机制

- [x] `test-env/upgrades/catalog.yml` 登记 Core、Web 和 `.github/modules.json` 的全部 Module。
- [x] `cmd/check-upgrade-tests` 严格解析 catalog，校验文件、ID、Module 完整性和 manifest 当前版本。
- [x] `--base-ref --scope modules` 以基线可达的 `module/<name>/<version>-rN` 标签确定已发布旧端；从未发布的
      Module 只允许当前版本的 `no_prior_release`，已发布 Module 变化必须匹配旧/新 `version-rN`。没有任何
      Module 标签时按基线 manifest 从严判断。
- [x] `--base-ref --scope core,web` 解析 Git commit 身份；已有产品必须从同一 commit 建 transition，
      历史树不存在 Web 时才允许首次发布 baseline。
- [x] `scripts/ci/core-upgrade-e2e.sh` 从 tag 构建旧 CLI，创建旧 workspace/deployment，再由当前 CLI
      更新同一 workspace；已覆盖 `v0.1.0` 和 `v0.1.1`。
- [x] `server-module-upgrade-e2e.sh` 统一旧版启动、新版升级、兼容回退和再次升级的生命周期。
- [x] 四组 Module suite 使用独立的跨版本 fixture；校验器要求 suite 模块均被 config 显式选择，镜像发布
      门禁还会分别用精确旧版与当前版 CLI 执行 `init`。
- [x] catalog 静态拒绝 Module 升级 fixture 启用构建期加速或顶层 `env`，确保旧端可以直接复用
      registry 中的不可变发布镜像，而不会被旧 CLI 强制重建漂移后的 Dockerfile。
- [x] Module seed/verify 在旧容器持久目录写入唯一标记；应用与 Authentik 组复用既有深度探针。
- [x] 旧端写种子前与每个往返验证阶段统一检查容器 readiness；长期服务必须 running 且健康，只有
      成功退出且 restart policy 为 `no` 的 `*_init` 一次性容器可豁免。默认 1200 秒窗口覆盖当前
      最大的 Nextcloud 900 秒 start period 与 retry 窗口；真实 `modules-base12` 发现并修复了原 90 秒
      窗口恰好早于 SambaFS 第一次有效 healthcheck 的问题。
- [x] Module runner 要求进程与隔离 Docker daemon 位于同一个显式测试网络 namespace，避免在生产
      namespace 探测网卡或创建 host-LAN 资源。
- [x] Module runner 清理时先用当前 CLI 删除本次 workspace 的 Btrfs 快照，再删除普通目录；路径门禁
      和单元测试阻止清理触及升级测试范围之外的位置。
- [x] 精确历史 `samba_fs 4.23.6-r5` 的已知 macvlan host 隔离由测试环境兼容 helper 临时处理：
      预置成员 A 记录并在 netns 内启用 proxy ARP；当前版本激活前与最终清理都会恢复原网络状态，
      当前镜像仍须在没有兼容垫片时通过，旧发布产物不被重建或改写。
- [x] 精确历史 `authentik 2026.5.6-r8` 的冷库 migration 可能超过旧镜像自带的 270 秒健康
      窗口；runner 只对结构化 `start_failed` 启用最多三次的旧端启动尝试，复用同一旧镜像和
      持久数据库继续 migration，并为每次失败和兼容判定保留脱敏证据。其他错误、版本或 suite
      不得使用该重试。
- [x] 每组 config 有与 catalog 严格一致的 `.targets` inventory；runner 以旧发布 Module 树为基底，
      仅覆盖本 suite 负责的当前 Module。真实 `modules-base10` 发现此前会把未分配的 Samba DC r7
      顺带升级到 data-breaking r11；隔离根机制已阻止这类跨 suite 升级和错误归因。
- [x] 当前目标 Module 构建可用格式受限的 `ANAS_UPGRADE_CURRENT_BUILD_GHCR_REGISTRY` 覆盖
      `GHCR_REGISTRY`；它只注入新 CLI 的 targets-only build 子进程，不写入 fixture、旧端或 deployment，
      并在报告目录留下非敏感审计记录。真实 `modules-authentik19` 发现 GHCR blob CDN TLS 超时后补齐。
- [x] 真实 `modules-authentik20` 发现 sealed deployment 为 root-only，而当前 Authentik worker 以 UID
      1000 运行，直接 bind mount 令生成 blueprint 不可遍历。init 服务现只将非 Secret blueprint
      模板复制到私有 data tree 并移交给运行 UID，server/worker 只读挂载该副本；deployment 其他权限
      不放宽。
- [x] 真实 `modules-authentik22` 暴露根路径 `403`，最初被误归因为匿名 tenant 策略；run23 的
      discovery 非 JSON 与 fresh run24 诊断确认响应实际来自 Docker client 注入到 Traefik 的
      Ubuntu-only 构建代理。内部 HTTPS probe 现强制直连且只接受根路径 `200/302`；runner 在创建
      容器前还要求 Docker client `noProxy` 覆盖 localhost、loopback 与全部 RFC1918 CIDR，既保留
      构建代理，也阻止旧/新运行容器把私有 backend 请求送往出站代理。
- [x] 成功和失败都会生成权限 `0600` 的 JSON、JUnit、Markdown 脱敏报告，记录 source/deployment
      身份、逐阶段断言、环境和清理结果；普通 CI 覆盖报告格式。
- [x] 普通 CI 运行 catalog 校验和两条 Core E2E；ANAS release 与 Module artifact workflow 在构建发布
      产物前执行基线校验。

## 3. 待完成

- [ ] 在隔离测试服务器从 `image-release/46-2` 构建旧二进制/Module 树，依次执行 `modules-base`、
      `modules-app`、`modules-authentik`、`modules-ddns`，修复真实升级发现的问题。
- [ ] 执行四组服务器 suite 并收集已经由 runner 生成的 JSON、JUnit、Markdown 脱敏报告，将实际
      from/to、deployment、数据与清理结果登记到本计划。
- [ ] Web 首次正式发布后，保留旧发布二进制、console store 与浏览器 fixture，新增旧 Web → 当前 Web
      的 owner 登录、静态资源、API 和浏览器存储迁移用例；届时删除首次发布豁免。
- [x] `test-upgrade.sh`/`test-upgrade-render.sh` 已在脚本输出和 `test-env/README.md` 中明确标记为
      lock/render compatibility，避免它们被误报为真实升级证据。
- [ ] 数据库与目录服务从文件标记扩展到业务对象：PostgreSQL/MariaDB 行、Samba 用户/组、Nextcloud
      WebDAV 文件，并验证升级与往返后对象身份不变。

## 4. 当前版本矩阵

- Core：`v0.1.0 → worktree`、`v0.1.1 → worktree`。
- Web：worktree 为首个包含完整嵌入式 Web UI 的发布候选，当前执行首次发布浏览器基线。
- 已发布 Module：以 `image-release/46-2` 为旧端，catalog 为每个发生变化的 Module 登记精确 transition。
- 新 Module：Casdoor、Forgejo、Incus、VersityGW、Vikunja 在该镜像基线不存在，登记
  `no_prior_release`；任一进入成功镜像发布后再次变化，校验器会强制要求 transition。

## 5. 验证命令

```bash
go test ./internal/upgradetest ./cmd/check-upgrade-tests
go run ./cmd/check-upgrade-tests
go run ./cmd/check-upgrade-tests --base-ref v0.1.1 --scope core,web
go run ./cmd/check-upgrade-tests --base-ref image-release/46-2 --scope modules
bash scripts/ci/module-upgrade-fixture-compatibility.sh image-release/46-2
bash scripts/ci/module-upgrade-fixture-compatibility-test.sh
bash test-env/scripts/test-upgrade-report.sh
bash test-env/scripts/test-upgrade-service-readiness.sh
bash test-env/scripts/test-upgrade-workspace-cleanup.sh
bash test-env/scripts/test-upgrade-old-compat.sh
bash test-env/scripts/test-upgrade-suite-targets.sh
bash test-env/scripts/test-authentik-upgrade-probes.sh
bash test-env/scripts/test-upgrade-proxy-boundary.sh
bash scripts/ci/core-upgrade-e2e.sh v0.1.0
bash scripts/ci/core-upgrade-e2e.sh v0.1.1
bash -n scripts/ci/core-upgrade-e2e.sh test-env/scripts/server-*upgrade*.sh
npm run docs:check-requirements
npm run docs:check-requirement-status
npm run docs:check-plan-status
```

服务器 runner 的八个显式参数依次为旧/新 `anas`、旧/新 Module 根、suite config、seed、verify 和
一次性 workspace；环境还必须给出 `ANAS_UPGRADE_SUITE`、`ANAS_UPGRADE_FROM`、
`ANAS_UPGRADE_TO`、`ANAS_UPGRADE_NETNS_PATH`。测试网络不能稳定访问 GHCR 时，可额外设置
`ANAS_UPGRADE_CURRENT_BUILD_GHCR_REGISTRY` 为 registry host；它只影响当前目标构建且会记录到报告。
runner 拒绝默认 Docker socket、非测试 data-root、namespace 不匹配、非升级测试路径和已存在
workspace；Docker client 配置构建代理时，还会拒绝未用 `noProxy` 覆盖 localhost、loopback、
`10.0.0.0/8`、`172.16.0.0/12` 与 `192.168.0.0/16` 的环境。报告保留在
`${workspace}.reports`。

## 6. CI 门禁

§2 最后一项所说的「普通 CI 运行 catalog 校验」在 `ci.yml` 里配置成立，但这一步从未真正执行过：

| 门禁 | 最近全绿提交 |
| --- | --- |
| `go run ./cmd/check-upgrade-tests`（`ci.yml` Go 作业） | 从未在 CI 中运行：它排在 `go test ./...` 之后，`5306b63` 与 2026-09-13 基于 `5306b63` 的 dependabot PR 都因 `go test` 失败而跳过此步 |
| 升级证据写入器等 8 个 Shell 测试（`test-upgrade-report.sh` 等，同一作业） | 同上，从未在 CI 中运行 |
| `go test ./...`（`internal/upgradetest`） | 从未全绿：本计划随 `2b44a2b` 落地，包含它的唯一一次 master CI 是 `5306b63`，整体因 `internal/runner` 的无关用例失败；`internal/upgradetest` 包本身通过 |
| `scripts/ci/core-upgrade-e2e.sh`（`v0.1.0` 与最新 tag `v0.1.1`，`ci.yml` Shell 作业） | `5306b63`（GitHub CI，2026-09-05），首次运行即通过；2026-09-13 的 dependabot PR 上再次通过 |
| 发布工作流里的基线校验（`anas-release.yml` 的 `--scope core,web`；`container-images.yml` 的 `--scope modules` 与 `module-upgrade-fixture-compatibility.sh`） | 从未运行：两条发布工作流最近一次运行在 2026-08-20，早于本计划 |
| `npm run docs:check-requirements`、`docs:check-requirement-status`、`docs:check-plan-status` | `5306b63`（GitHub CI）；本计划与要求文档在那之后直到本次补写检查表都没有改动；最近本地记录 `6823232` |

## 7. e2e 执行记录

| 需求 ID | 脚本 | 环境 | 执行日期 | 结果 |
| --- | --- | --- | --- | --- |
| R-007 | `core-upgrade-e2e.sh v0.1.0`、`v0.1.1` | `core-workspace-compatibility` / macOS arm64、真实旧 CLI → worktree | 2026-09-03 | 通过 |
| R-008 | `core-upgrade-e2e.sh v0.1.0`、`v0.1.1` | 同一旧 workspace、lock 与不可变 deployment | 2026-09-03 | 通过 |
| R-009 | `core-upgrade-e2e.sh v0.1.0`、`v0.1.1` | 配置摘要与旧 deployment 前后读取 | 2026-09-03 | 通过 |
| R-011 | 待新增首个 Web transition runner | 历史 console store 迁移；当前尚无历史完整 Web 产物 | — | 待执行 |
| R-012 | `server-console-m1c-browser-e2e.sh` | `web-first-release-browser` / Linux + Chromium | — | 待执行 |
| R-013 | `server-console-m1c-browser-e2e.sh` | `web-first-release-browser` / Linux + Chromium | — | 待执行 |
| R-014 | `server-module-upgrade-e2e.sh` | `image-release/46-2 → worktree`，四组隔离 Docker suite | — | 待执行 |
| R-016 | `server-upgrade-seed-markers.sh` + verify | 旧端持久标记、升级/往返逐阶段核对 | — | 待执行 |
| R-017 | app/authentik upgrade probes | `modules-authentik20` 补修 root-only blueprint staging；run23/fresh run24 识别代理 403，probe 强制直连并验证 OAuth2 provider、公开 discovery 与精确 issuer | 2026-09-05 | fresh run24 通过 / 完整往返待执行 |
| R-018 | `server-module-upgrade-e2e.sh` | 旧 deployment 回退与新 deployment 再应用 | 2026-12-06 | `modules-postgres` 快照恢复往返与拒绝直接回退负向用例通过；其他组待执行 |
| R-019 | isolation/netns guard + `test-upgrade-workspace-cleanup.sh` | 专属 Docker socket/data-root、匹配 namespace 与受限 Btrfs-aware 清理；真实 suite 待执行 | 2026-09-05 | 单元通过 / e2e 待执行 |
| R-021 | `server-upgrade-write-report.sh` | JSON/JUnit/Markdown 脱敏格式已验证；真实 suite 证据待采集 | — | 待执行 |
| R-026 | `test-upgrade-service-readiness.sh` + server suite | readiness 状态组合单元测试；真实旧端/往返阶段待执行 | 2026-09-05 | 单元通过 / e2e 待执行 |
| R-027 | `server-upgrade-old-compat.sh` + `test-upgrade-old-compat.sh` | 精确 r5 门禁、proxy ARP/A 记录准备、升级前撤销与失败清理；真实往返待执行 | 2026-09-05 | 单元通过 / e2e 待执行 |
| R-028 | catalog `.targets` 校验 + `server-module-upgrade-e2e.sh` | suite 专属旧树基底/当前目标覆盖；`modules-base10` 发现并复现跨 suite Samba DC 升级后补门禁 | 2026-09-05 | 单元通过 / 修复后 e2e 待执行 |
| R-029 | `server-module-upgrade-e2e.sh` + `test-upgrade-suite-targets.sh` | `modules-authentik19` 发现 GHCR blob CDN TLS 超时；当前目标构建可显式使用受限 registry host，旧端与 fixture 不变 | 2026-09-05 | 静态通过 / e2e 待执行 |
| R-030 | proxy-boundary guard + Authentik probe | `modules-authentik23` 与 fresh run24 复现 Docker client 构建代理污染 Traefik backend；完整 RFC1918 `noProxy` 后 discovery `200`、issuer 精确且深度 probe 通过 | 2026-09-05 | 单元 + fresh e2e 通过 / 完整往返待执行 |

## 8. 文档同步

| 文档 | 需要的变更 | 状态 |
| --- | --- | --- |
| `test-env/README.md` | 升级 catalog、`check-upgrade-tests` 与服务器 runner 的用法；`test-upgrade.sh`/`test-upgrade-render.sh` 标为 lock/render compatibility | 已完成 |
| [Module 上游升级 SOP](../../docs/developer/module-upgrade-sop.md)、[Module 升级检查表](../../docs/developer/module-upgrade-checklist.md)与英文镜像 | 既有 Module 相对基线发生变化时必须在 `test-env/upgrades/catalog.yml` 登记匹配的 transition，否则 CI 与发布前校验失败；目前这几页都没有提到升级 catalog | 未开始 |
| [测试](../../docs/developer/testing.md)、[ANAS、Module 与容器发布](../../docs/developer/release.md)与英文镜像 | Core 升级 E2E 在 CI、Module 升级在隔离服务器执行、发布前基线校验，这三层的分工 | 未开始 |
| 同上发布文档 | M2：Web 首次正式发布后删除首发豁免，补旧 Web → 当前 Web 的迁移说明 | 未开始 |

## 9. 当前阻塞

- 当前工作树同时包含尚未完成的 Incus/Forgejo 等改动；它们在最近成功镜像发布中不存在，因此本轮
  只建立首次发布边界，不把未执行的首次发布 smoke test 伪装成升级通过。
- 四组 Module suite 需要 Linux、隔离 Docker daemon、网络和较长镜像构建时间；脚本存在不计通过，
  必须完成服务器运行并回收证据后才能关闭 M3。
- 测试服务器为 `finance.hlong.wang`；四组 Module suite 正在该服务器的隔离
  Docker daemon 与专属 network namespace 中执行。
- 当前尚无包含完整 Web UI 的历史不可变发布产物，无法制造“旧 Web → 新 Web”；M2 先以首发浏览器
  基线守门，第一次 Web 发布后自动转为真实历史升级边界。

## 2026-11-04 七模块验收中的发布基线核对

上节四组suite的“正在执行”属于旧轮次快照；本轮没有重跑并完成全部四组，不据此关闭M3。
已只读查询远端成功标签，最新 `image-release/46-2` 与 `module-release/46-2`
均解引用到 `6171f59dce6c20516eef04b8ecbe1e4243f564c0`。该提交没有Casdoor或
VersityGW，且不存在两者的单Module发布标签。VersityGW的既有no_prior_release登记
保持；Casdoor补充当前r13首发baseline，并保留r8/r10→r13的候选兼容transition。
这落实UPGRADE-R-004，不能替代任何真实候选升级、首次启动或业务验收。

`check-upgrade-tests --base-ref image-release/46-2 --scope modules` 首轮准确拒绝
Casdoor缺首发baseline，补登记后的B轮通过。原日志
`/tmp/anas-release-fixes-20261102/upgrade-catalog-release-baseline{,-b}-1104.log` 保留。

发布prepare的只读修订号预演另发现：Casdoor r13→r1、LLNG r13→r1、Nextcloud r12→r8、
PostgreSQL r5→r4、Immich r2→r1、VersityGW r4→r1；User Portal保持r1。
会与已验收制品身份和当前catalog端点冲突。已将“新组件/新上游版本沿用当前号，
同版本变更取当前号与已发布号+1的较大值”的方案提交用户确认；复杂度低、无新服务，
代价是允许跳号。用户随后明确确认该方案；现修改既有脚本，不直接重写全工作树版本。
运行上下文未变仍使用成功基线号，单改revision不触发发布。

`module-revisions-test.sh` 通过，覆盖新组件高修订号、新上游版本保留号、同版本候选高号、
旧声明递增、重复write/check及localization/多个Compose镜像同步。只读release-base预演
七项分别为Casdoor3.143.0-r13、LLNG2.23.4-r13、Nextcloud34.0.2-r12、PostgreSQL18.4.0-r5、
Immich3.2.4-r2、VersityGW1.7.0-r4、User Portal0.1.0-r1，均保留验收候选身份。
精确目录门禁通过2产品、28模块、6suite、22transition。完整修订号check仍只报另行开发的
Gopeed元数据漂移；未擅自改写该模块或将全发布prepare宣称通过。
本机日志 `module-revisions-preserve-1104.log`、`release-revisions-fixed-1104.tsv`、
`release-revisions-fixed-check-1104.log`、`upgrade-catalog-revision-fixed-1104.log`
均位于 `/tmp/anas-release-fixes-20261102/`。中英文发布规则已同步；真实发布与各模块
剩余验收尚未完成，继续归各模块配套计划。

同一公开脚本/双语说明增量随后在finance独立原生回归通过（14.86秒），
`revision-rule-native-1104-result.json` 与 `revision-rule-native-1104.log` 留原机任务根。
公开源码包17500字节、SHA-256
`0c9ddcf967dbe1759d86ff1395acdc3ca534b46d6857fdb305ee2436da2da27c`；
原机回归日志SHA-256
`73f0163a1cefa2a5c3121907e1d623aed6b99a9ab84c37b5c9727b58812199a0`。
该回归只使用新建临时Git夹具，不改实际模块版本，不读取测试配置或生产数据。

2026-11-05补齐规则文档交叉引用：中英文Module开发规范、上游升级SOP与升级检查表
不再强制已验收新版本候选重置r1；普通功能分支沿用既有版本所有权，已验收发布候选
明确保留声明号和所有投影。脚本内容及已通过的原生回归基线未变，无需重复运行。
Module生成check、需求/用例目录（34文档1082要求、23主题259用例）、双索引check、
文档站构建17.50秒均通过。首次本机检查漏设既有GOMODCACHE而失败，修正环境后
重验通过；不把环境失败记录改写为通过。日志在本机任务目录
`module-docs-rule-j-retry-1105.log`、`docs-requirements-rule-j-retry-1105.log`、
`docs-build-rule-j-1105.log`，未发布站点。

最终规则/双语开发与升级规范10文件公开包为66145字节，SHA-256
`d7cc0ed77fa51f5e0eaa4db0d7e665790ae1a85cba588cb0f42581a449bf8c80`，
`release-source-revision-docs-l-1105.tar.gz`及摘要清单已留finance，并纳入
`archives/20261105-immich-ijk-revision-docs.tar.gz`（31项、646842字节，SHA-256
`c8b059dd619bf35f2435743737aeff4b3c6fae70abb70d4ac49f1479224ae822`）。
源包不含私有配置或凭据；这份归档不表示各模块实机验收通过。

### 2026-11-05 prepare组成门禁补验

当前工作树的打包相关完整包通过：`internal/modulepackage`2.284秒、
`cmd/gen-module-docs`1.811秒、`cmd/materialize-module-docs`1.226秒，
`cmd/package-module`编译通过且无测试。日志`release-package-gates-q-1105.log`位于本机任务目录。
双索引check仍通过，各42份文档；前述需求/用例目录通过基线保持。

`module-upgrade-fixture-compatibility.sh image-release/46-2`实跑失败：modules-app和modules-base
在旧/新端四次init均通过，随后旧端modules-casdoor以`config_import_failed`拒绝未知casdoor。
精确46-2确实没有该模块，夹具自身注释也已记录这一边界；不能用catalog校验通过替代
旧/新端真实CLI解析，也不能把整个suite跳过，因其还覆盖已发布的eturnal和netbird。
日志`release-fixture-gate-q-1105.log`保留；本轮未改旧源码、未替换IAM拓扑或豁免该失败。
首发Casdoor当前基线与既有两模块的精确升级fixture仍须分别取得有效执行路径，完整prepare
继续未通过。该init兼容性检查没有启动Docker，不计真实数据升级、会话或恢复验收。

### 2026-11-05 首发与已发布目标的夹具修复

保留全部升级目标及Casdoor r8/r10候选transition，未降低UPGRADE-R-004或R-028范围。
NetBird原本已经在modules-app的LLNG配置中；现将NetBird/Eturnal的目标与transition归入该组，
并显式选择Eturnal。modules-casdoor仅覆盖Casdoor，去掉两项已迁移目标及其配置，避免将
已发布两模块的升级依赖换成正式基线不存在的IAM。

夹具门禁先对精确base执行原catalog校验，只有全部targets均在base缺席且首发登记有效
才将旧端记为not_applicable；新端仍必须通过。任一目标已经发布就要求整个配置通过旧CLI，
混合组不能绕过。catalog输出先写文件，修复进程替换可能隐藏“已输出部分内容后失败”的边界。
五个临时Git/CLI回归覆盖两端都测、首发含既有依赖、混合组拒绝、catalog部分输出后失败、
首发新端失败；全部通过，已加入既有容器发布工作流。

首轮修复后的S实跑已正确完成Casdoor当前端并将旧端标为不适用，但在DDNS旧端再次失败：
其IAM配置也曾被改成正式基线没有的Casdoor。保留`release-fixture-gate-s-real-1105.log`，
将DDNS已有目标的IAM依赖改回两端均有的LLNG后，S2对精确46-2实跑通过：app/base/ddns
三组旧新端共6次init，Casdoor新端1次init；Casdoor旧端明确不适用，没有伪造旧升级通过。
`internal/upgradetest`完整包0.640秒通过；check-upgrade-tests编译通过。
本机日志`release-fixture-gate-s-unit-1105.log`、`release-fixture-gate-s2-real-1105.log`及
`upgrade-catalog-s-1105.log`；均无Docker运行。当前CLI夹具门禁由失败转为通过，
NetBird render守卫、真实四组数据/往返与IAM矩阵仍未通过，Gopeed修订号漂移另行保留，
不能据此宣称完整prepare或发布成功。

同一公开12文件增量已传finance：41396字节，SHA-256
`f3265d5c3756c5e6dafc026fbb00010ed53e6f72a41adec841c774341e615251`。
finance五项回归2.91秒通过，`release-fixture-native-s-1105-result.json`，原机日志SHA-256
`c51f2c9cced6937c4918c256d9d040c170ed682e8ef487ae6c9dfdd07d130047`，与本机回归输出一致。
原机源包、摘要、原生回归日志/回执归档
`archives/20261105-release-fixture-s-source-native.tar.gz`，4项、43246字节，SHA-256
`2d22c31a4ed72fce4f90ca6f08883523c37a87d1b78eb8c730d07521600b208f`。
归档没有配置、运行凭据或实机业务报告。S2旧新CLI导入日志仍在本机，摘要
`f2224492a43c2ecdcb6579a3c3cff9572277d0419b675edf06ff24b22ae9f8a9`，未把Mac配置导入
误记成finance原生实机升级。最新需求/用例目录通过34文档1082要求、23主题259用例；
文档站构建19.54秒通过，`DOCS_PUBLISH_RELEASES=false`，没有发布站点。

### 2026-11-14 修订号误报及 nans 当前实测补充

只读查询 GitHub 成功标签后，最新仍为 `image-release/46-2`，解引用仍为
`6171f59dce6c20516eef04b8ecbe1e4243f564c0`，没有新的正式发布基线。
本轮确认此前 Gopeed“元数据漂移”实际是共享修订脚本的解析缺陷：`version: "0.1.0"`
与 Compose 的 `0.1.0-r1` 一致，但脚本将引号也读入版本。修复当前文件和成功 Git 基线的
单/双引号标量读取，不改 Gopeed 源码或版本，不执行整个工作树的 `--write`。
回归覆盖两种引号、两端读取、正确投影不重写、真实运行变更后递增和重复检查；完整脚本
回归通过。对精确46-2的全仓库 `--check` 已通过，七项已验收修订号均保留。
日志在本机任务目录 `/tmp/anas-release-nans-20261113/` 的
`revision-quoted-regression-1114.log` 和 `release-revision-quoted-check-1114.log`。

nans 当前冻结候选的真实 PG 扩展升级、SIGKILL 后重试、两个 Consumer、旧/新恢复点与全
工作区备份恢复通过，记录及耐久有限证据归
[Immich 配套计划](../../modules/immich/dev-docs/plans/immich-module.md#2026-11-14-nans-完整-amd64-组合及双角色网页通过)。
这些是本次实际执行的边界，不替代此计划尚未完成的四组真实历史版本往返或 IAM 全矩阵。

修订脚本同源公开4文件包18756字节，SHA-256
`6bc82536cdbbf523e67c96b583eb35aee5d0afe385752a97fa87c8e34dc046a0`；nans 原生回归4.52秒
通过，回执 `private/revision-quotes-native-result.json`。公开测试日志 SHA-256
`73f0163a1cefa2a5c3121907e1d623aed6b99a9ab84c37b5c9727b58812199a0`。
源包/日志/有限回执归档
`/srv/anas-release-test-nans-1113/archives/20261114-release-revision-quotes-source-native.tar.gz`，
3项、19434字节，SHA-256
`1e70928bc5c13d918d4aab1cf782d6c4b57770c0957c70910f3e5fb8c2f41736`。

当前目录复验另发现 `samba_fs` manifest 已为r8而catalog仍指r7；保持实际候选不变，将
current及既有transition目标同步为r8，来源仍精确r5，稳定ID不变。此项只修复UPGRADE-R-006
端点漂移，不代表r5→r8数据往返已执行；NetBird投影守卫与其余真实升级矩阵仍需处理。

同步后精确catalog再次通过2产品、28模块、6suite、22transition；旧新CLI夹具对46-2
再次通过三组旧新端6次init及Casdoor新端1次init，Casdoor旧端明确不适用。
`internal/upgradetest`完整包1.772秒、`internal/modulepackage`4.261秒通过；Module文档
生成check通过。需求覆盖34文档1081项、用例目录24主题324项、43份双索引check通过。
日志在上述本机任务目录 `upgrade-catalog-aligned-1114.log`、
`release-fixture-compatibility-env-1114.log`、`upgrade-unit-1114.log`、
`package-unit-1114.log`、`module-docs-check-1114.log`、`docs-requirements-final-1114.log`。
首次本机夹具命令未显式继承已有Go模块缓存，因只读默认缓存路径失败；修正环境后完整
重跑通过，原失败日志保留，不把CLI导入当作Btrfs或真实服务数据升级。

直接打包未提交工作树在已移动Casdoor计划的旧Git路径处失败，未改打包器或恢复旧计划。
另以校验过的a40a36d6公开源包在任务临时目录建立独立文件索引，Casdoor/PG/Immich的
两架构Hook审阅包8.16秒构建完成并逐一检查ELF amd64/arm64；目录
`/tmp/anas-release-nans-20261113/module-bundles-frozen/`。源包不含Git历史，metadata明确
记录commit为unknown；这些是冻结源审阅产物，不是正式发布包，也未跨机传输二进制或
推Registry。正式发布仍须在确定的源码提交上重建并验证全部制品及真实升级门禁。

最终将引号兼容严格限制于版本字符串 `version/module_version`，`revision` 继续要求未加引号
的正整数，不扩大既有Manifest类型契约；新增带引号revision拒绝反例。本机完整脚本回归及
精确46-2全仓库check通过。最终同源4文件包18854字节，SHA-256
`f38e9237962dcbd3f85ab490b6e277a153c5f2a99ec8b19f17a278875feef06b`；nans完整原生回归
3.27秒通过，回执 `private/revision-version-native-result.json`。源包、公开日志与有限回执
归档 `/srv/anas-release-test-nans-1113/archives/20261114-release-version-string-source-native.tar.gz`，
19528字节，SHA-256 `bd876042cf31ac2d47caa5e1e38c3a2e2d16e02fcc00ccdf2ad9cd978197a043`。
上述早期宽泛读取尝试保留为历史，当前发布依据是本次仅版本字符串兼容的最终脚本。

### 2026-12-02 modules-base 历史端与当前构建

nans 隔离环境取得 `image-release/46-2` 的正式提交 `6171f59dce6c20516eef04b8ecbe1e4243f564c0`，核对 405 项相关 Git 文件的内容与模式，构建旧 CLI 及 helper，并按不可变摘要核对八个正式旧镜像。旧端引导记录 `old-stage.json` SHA-256 为 `9b316b36236bea8423982ce53ef29ef7c4605739c5781e57b829d1055778606f`。当前目标为 Samba FS r8、MariaDB r5、FreeRADIUS r5。每轮都使用独立 Btrfs 工作区，保留报告。

第一轮旧端 apply 缺少该旧版 Go 依赖。单独提供经旧 go.sum 校验的缓存后，第二轮旧端启动成功、持久标记写入成功，当前 CLI 可读取旧部署。当前源树尚缺 `file_access` 契约导致构建拒绝。第三轮补入当前 81 个公开契约文件后，构建进入真实 Samba FS Dockerfile，默认构建网络内解析 Ubuntu 官方软件源失败。三轮均保留失败结果及清理断言。第三轮报告 SHA-256 为 `c9b01c93e3b24da7b7cdf555537cf3e6fea0a4af0384e180629d4fa1d15e010a`。尚未由此证明新端运行、回退或再应用。

下个验收窗口可复用 nans 任务目录 `private/resume-1202b/history-base/source3` 和已核验的 46-2 文件。专属网络命名空间内可访问 Ubuntu 官方软件源，现有构建配方支持 `DOCKER_BUILD_NETWORK=host`。下一轮将它限定到该任务网络命名空间，保留旧端标记、新端升级、回退、再应用及清理断言。`history-ready.py` 保存了本次准备的命令和参数，执行前须按新窗口设置截止时间。当前没有第四轮通过结果。

12 月 2 日的 Nextcloud 双架构、门户双架构及 LLNG amd64 候选已在 nans 独立保存。归档目录 `/srv/anas-release-test-nans-1113/archives/20261202-seven-modules-initial/` 含五份已核对 SHA-256 的镜像副本，`finite.tar.gz` 含 37 份运行回执的校验值、通过和失败断言及公开验收输入，SHA-256 为 `edcc7c7cd502d3f7a9428484d4fc624c47b9ad6c44defca5e99fbf82cfbab87b`。原始日志留在同机任务私有目录。

nans 上，门户会话、LLNG 上线和 Nextcloud 回收站三个当前主题的 90 个源码及文档输入已通过原生需求覆盖、用例生成、生成结果检查和两份浏览器脚本语法检查。`current-three-gates.json` SHA-256 为 `244b860c5ea51c1617d36ba8e50b4b2aa828ef6040bc84dccc30c8fabfc0c5d5`。另外，用 123 份文档的状态、需求及里程碑表字段和原始索引执行两个状态生成器，重新生成后两个索引均逐字节相同，覆盖和状态检查通过。该输入仅含生成器所需字段，回执 `documentation-status.json` SHA-256 为 `20e34d4748a404f40ca978c4a7b3b60490062fb933ecdc2e1754eaa8e935c520`。当前工作树的全仓用例生成门禁仍缺完整执行记录；四主题摘取的源码缺少 Mail 关联用例，保留原失败。

北京时间 12 月 2 日 07:46 已安全暂停。最后一个 Nextcloud 工作区原生 stop 退出 0，15 个任务容器全部停止并移除。核对专属数据根后，后台测试单元、BuildKit 工作进程及容器数均为 0。仅停止本轮独占的 Docker 和 containerd 服务，两项状态均为 inactive，原有挂载命名空间持有进程保留。暂停回执 `private/resume-1202b/nans-pause-state.json` 的 SHA-256 为 `1df021eba90675ab350d82bb977ad544b66586785c36fd2221c8307a5d73d3ae`。

收尾归档位于 nans 的 `/srv/anas-release-test-nans-1113/archives/20261202-seven-modules-closing/`，含 LLNG ARM64 正式候选镜像及 `finite.tar.gz`。后者收录 25 份回执和 14 份原始日志的校验值、有限断言结果与公开驱动，SHA-256 为 `db26734e8185ab47f8c2b0d57414552ae8eb5abdd7afe86a1871afb6fbafcb01`。恢复后的 Passkey 登录和 ARM64 的 R-005 定向实测均已通过。下个窗口从 Nextcloud ARM64 完整 WebDAV、双用户浏览器的 HTTP 首字节超时及本节历史升级构建继续；LLNG 其余 OIDC 组合见模块计划 M5。

### 2026-12-02 续跑 `modules-base`

第四轮将 Docker 构建的 host 网络限定在原任务网络命名空间。旧版启动、持久标记写入和清理通过，新版仍在 `new-build-targets` 阶段失败。Samba FS 基础阶段两次正常从 Ubuntu 软件源下载，失败发生在覆盖运行文件后的原生编译依赖安装阶段。结构化报告 SHA-256 为 `7a95c7791e89366236243f156be25a30c7e9f8292fc1f28c6f1dd8b4c6a0ce2d`。

同一独立构建器内，基础 Ubuntu 镜像在默认和 host 两种构建网络都解析了三个官方软件源域名。单独加入 Samba 运行时 NSS 配置后，最小查询仍成功。因此现有探测无法把失败单独归因于 NSS 文件。候选 Dockerfile 将运行文件移至最终阶段，原生扩展编译先沿用基础镜像的名称解析配置。版本、源码校验和及最终镜像的运行配置保持原值。Dockerfile SHA-256 为 `f3b90acc2cb53f55fa145b9ac8da9c09626c04bcfc4cb50e98cdf2ef2beb5db4`。第五轮在新的测试工作区执行。

第五轮在 724.53 秒内通过 `modules-base`。Samba FS 固定版本和原生扩展构建通过。旧版启动并写入持久标记，新版升级、回退和再次升级每次核对 4 个持久标记及 8 个服务，配置摘要相同。原生清理后专属引擎为零个容器。正式报告 SHA-256 为 `8ed4c770edd325e1a65ad66c0a3f721c8c2b02a4a9c82d2d7facb1a1d5ad74df`，原始运行日志为 nans 的 `private/resume-1202b/history-base/native-roundtrip5.private.log`。

第五轮按历史配置使用 CNB 镜像。七份实际装载的旧端镜像与此前按摘要核对的 GHCR 镜像具有相同的 amd64 文件系统层和运行配置。Adminer 只有 GHCR 镜像缓存，未进入该轮启动集合。镜像核对回执 `modules-base-registry-provenance.json` 的 SHA-256 为 `69f1decba293dd0d8991953fc2ad350c9d395a3624f7be32a85d485a4e2fdfa9`。构建并运行的 Samba FS r8 镜像为 `sha256:a0fb469a8c3534bae896a567d1140709544102e3fa99ff9a3fc5c43d2c83b723`。

已核对应用组与 DDNS 组历史 Compose 直接引用的 24 个不同旧镜像，注册表返回 SHA-256 匹配的公开清单。该检查覆盖制品可用性。其余组的 E2E 结果仍按本节逐项补齐。

应用组的 LLNG Hook 仍会拒绝注册会把目录锚点放入普通用户 API URL 的 NetBird。该防护对应 DIRKEY-R-013，需修正 Consumer 的 URL 投影后再执行完整真实往返。Casdoor 在精确的 46-2 基线无历史端，当前首次安装及候选验收按 Casdoor 配套计划记录。

北京时间 10:41 完成续跑清理。nans 本任务引擎零个容器，无剩余测试单元和构建进程，专属 Docker 与 containerd 均已停止。暂停回执 SHA-256 为 `6fde190ac5b5b6f1b1aad720ae1b99bc5816f5b5fc0acd516e13c6da16360d61`。新归档位于 `/srv/anas-release-test-nans-1113/archives/20261202-seven-modules-resume/`。其中 `finite.tar.gz` 包含 39 份回执和 12 份原始日志的校验值，SHA-256 为 `e6a4578bc0062618512428b37c3046a29a23fe1af2d4b10c3995f2b2aa6dd13f`，同目录有两份校验过的最终 Nextcloud 镜像。

### 2026-12-02 全仓用例门禁与后续升级组

nans 上执行 `go run -mod=readonly ./cmd/gen-test-case-docs --check`，24 个现有主题通过。按 SHA-256 逐一核对 1,000 个源码、定义与生成文档输入，并提供 24 份需求表和 24 份计划头部供校验器读取。首次准备因 15 个现有测试源码的 `0600` 权限被脚本拒绝，重试保留原权限。通过回执 `private/resume-1202b/full-gate-receipt-1218b.json` 的 SHA-256 为 `f5a2d0f1db5879e010f8f2188b9a60b5c0b407cbd3341413c989ee60d2f316ad`。

用户决定暂缓 NetBird，继续其他验收。保留当前注册防护和正式 `modules-app` 的目标清单。nans 另用九目标夹具验证其余应用及依赖，范围为 Collabora、Eturnal、LAM、LLNG、MeshCentral、Nextcloud、PostgreSQL、Samba DC、Traefik。两端 Nextcloud 的探针按固定依赖分别检查 `user_oidc` 8.10.1（旧端及回退）和 8.11.0（升级及再次应用）。WebDAV 读取当前 Nextcloud 的受管本地账号，LLNG 登录使用同一工作区的 Samba 管理账号。探针通过标准输入或私有临时文件传认证值，退出时清理文件。nans 旧端的两个凭据来源及 Nextcloud 账号存在性已验证，用该 Nextcloud 账号执行只读 WebDAV `PROPFIND` 返回 207。

旧端实际锁文件显示应用组使用 PostgreSQL，未选择 MariaDB。移除探针的 MariaDB 等待项，同时检查 PostgreSQL 版本及 Nextcloud 业务查询。九目标工作区在当前目标构建前修正数据库等待项及登录凭据，实际验证脚本 SHA-256 为 `c84ecefc210e2ef33cd1ea30105f5e04ed2b5474706765681a4020ac22db389c`。两次 nans 诊断夹具使用 GHCR 旧制品镜像及专属网络内的构建设置，正式 catalog 夹具保持原样。

`modules-ddns` 从 `image-release/46-2` 拉取旧发布镜像后，旧 CLI 的 apply 返回成功。随后旧端在 `seed` 的健康检查截止时仍不满足 UPGRADE-R-026。`ddns_updater` 2.10.0-r3 持续报告夹具的 Cloudflare Zone ID 无效（404），旧 OAuth2 Proxy 7.15.3-r3 也因旧 LLNG 2.23.2-r9 返回带尾斜线的 issuer 而重启。当前 LLNG 已输出与 discovery 完全一致的 issuer，旧端仍需单独验证。此轮未写入标记，升级、回退和再次应用未执行。清理通过，专属引擎归零。报告 `/srv/anas-upgrade-ddns-1202e1218.reports/modules-ddns.json` 的 SHA-256 为 `26f84f0cbfd73a680f6a242560ab5a5504fd5ca3eb245b6aae416935fda269e4`。

九目标第一轮在 2093.59 秒结束。旧端 17 个容器通过就绪检查（含已正常退出的目录初始化容器），写入 7 个持久标记，当前 CLI 可读旧部署。新版构建在请求 `docker.io/library/nextcloud:34.0.2-apache` 元数据时发生 TLS 握手超时，未激活新版。运行清理通过，专属引擎归零。报告 `/srv/anas-upgrade-app9-1202e1218.reports/modules-app-without-netbird.json` 的 SHA-256 为 `4fa7c20c30fce91df276068db952fdbd59d8b6b00f49eb0e35a3f0ed5073e84e`。同一网络命名空间的 Docker Hub TLS 连通后，在新工作区重试，沿用旧发布制品和当前候选。

第二轮从已拉取的官方 Nextcloud 基础镜像继续，暴露验收源包遗漏 Dockerfile 所需的嵌套 `root/` 文件。报告 SHA-256 为 `29baa18fb72d6239612e59689c5f84cf12829f3f370f6fe0239d7222d40621a1`，旧端及标记通过，新版未激活，工作区和容器已清理。对照九目标运行目录补齐 Nextcloud 和 Samba DC 共 19 个源文件，源码增量 SHA-256 为 `2989ae9a807b78b40114703d426fcd216decfadf444d60e2ac4b49406ef0b678`。第三轮核对第一轮的报告、旧部署身份、配置摘要和 7 个既有标记，使用旧 CLI 恢复同一部署并读取原标记，随后沿用原生目标构建、升级、回退和再应用步骤。

第三轮恢复旧部署后，复核标记时发现 LAM 的容器可写层已随容器重建而清空。该版本的 LLNG 持久挂载也只覆盖 `/var/lib/lemonldap-ng/conf`。修复种子脚本，使已登记的标记必须位于可写绑定挂载内，LLNG 标记改用持久配置目录，LAM 和 Eturnal 仍由就绪及业务探针检查。第三轮在 `verify-retained-old` 结束，报告 SHA-256 为 `a8556adc3cdc272457f1ca2bcc497fc6a85ba615fac9c43fef0d2680559eb5af`。第四轮保留原标记清单，重读原有的五份持久标记并从同一旧部署执行修正后的种子探针。

第四轮重读原有 5 个标记，修正后写入并读回 6 个标记，旧端 17 个容器满足就绪规则。Samba DC Hook 验证时公开 Go 下载返回 EOF，报告在 `new-build-targets` 停止，SHA-256 为 `c4adaa70b096d14d32bead9fd4e0cde5245466bf9ab1860f2fb17ff55f1c58b8`。第五轮复用旧部署和 6 个标记，原生配置导入发现保留工作区的 lock 与模块树摘要不匹配，报告 SHA-256 为 `2ea3db9a71a0a5e1631ec21d74e3abe8a2387d4f5ad547d5a5f641980e856fe9`。改用旧模块树导入时，lock 中 Traefik 已是 r8。两次导入均被拒绝，配置、凭据、活跃部署及标记未改动。

后一轮使用全新隔离工作区，初始化时即指定 Go 公共依赖的本地缓存。复用已由旧版验证的公开 Memories 地图库 ZIP，SHA-256 为 `b443fc32dfdd26dd27b3c2def96da865841b6210473e3360da191f725f14dc55`。ZIP 在旧端启动前放入下载缓存，应用安装、数据写入和业务探针仍按原生流程执行。此轮继续作为九目标诊断，正式 `modules-app` 仍使用原配置及目标清单。

该轮旧端及 6 个持久标记通过，9 个新版目标构建成功。`new-apply` 阶段 Samba DC 未就绪，候选停止成功，原部署自动恢复失败。升级、回退和再应用未完成。报告 `/srv/anas-upgrade-app9-1202g1416.reports/modules-app-without-netbird.json` 的 SHA-256 为 `702774d26087b5ee95fff91068e3c279a1eb1cbb95ed702fe8bc0415820e7e1e`。保存该轮冷快照，并通过 `anas snapshot verify`。

在冷快照的副本上复现同一 Samba DC r13 镜像启动失败。离线 `--check` 确认 `46-2` 中的 Samba DC 4.23.6-r7 数据仍使用可迁移的旧 OID。公开仓库返回 Runbook 指定的 `4.23.6-r11` 清单不存在。仅在 nans 用 r11 固定提交 `2ec31d4d55ece9ed3873e337e6c317d9f5b6e70a` 构建诊断镜像 `sha256:7cc1b45a1bf361fb55869892832f65480d8e5885e9956b40f5fdad70bb6b6e54`。对独立副本完成离线迁移、迁移证据校验及 9 个既有身份锚点复核。回执 SHA-256 为 `aaad37dcb2a09c44549fd4c269935e582a3ef3d1da886e7ddf90e34161896324`。

同一个 r13 镜像 `sha256:2debea7c62a4a436f57a167105b9c61ba3fe734a1d383aa1646e4312aec61fd9` 在迁移后副本健康，schema 就绪标记及 People、Groups 两个组织单元的访问控制检查通过。回执 SHA-256 为 `4efdc7098596ad4bf32043716f753ea9f7432ca8b37e4b0fcdcc534f106446a9`。正式迁移制品和带离线迁移、整卷恢复的 `modules-app` 往返仍待验收。迁移步骤仍按[离线迁移 Runbook](../../docs/guide/migrate-identity-anchor-oid.md)。

从同一未迁移冷快照另取副本，发布版 Samba DC r7 启动健康，目录持久标记逐字节一致。回执 SHA-256 为 `ed8cd5a4556a6065f64a9328667d7b7e5a519b977977223c4f7876afe369a451`。迁移后的副本随后用 r13 的真实 anchor worker 验证写权限。worker 健康，为一个停用且未加入应用组的合成用户写入身份锚点，文本 UUID 与二进制 GUID 一致；该用户及本轮容器均清理。回执 SHA-256 为 `365255be88631d05f3e2d4ae374ab04f2b7c0e8ecca73b00bb2350fcf23209ff`。

收尾确认 nans 专属容器、测试单元和 BuildKit 进程为零，仅停止本轮独占 Docker 和 containerd。保留冷快照和原始日志。原机终版证据清单 `/srv/anas-release-test-nans-1113/archives/20261202-seven-modules-1218/final.json` 收录 52 项路径、校验和或有限结果，SHA-256 为 `1414fb808d287a62c4ff9c24e6ee8ffdb23fe57d1f90dc4fcec911eb5ce87429`。暂停回执 SHA-256 为 `0f5acf4aa093a8151ff9687b7e644dc76dd602ac48d3f73f8d752fc83bd01f16`。

### 2026-12-02 接续九目标应用组原生恢复

重新核对 nans 专属环境归属。前次原工作区 `/srv/anas-upgrade-app9-1202g1416` 的冷快照 `20261202T063044Z-58e6aa68` 通过 `anas snapshot verify`、恢复预演和原生恢复。活跃部署回到旧端 `20261202T061639Z-eae0ffb4`，服务保持停止，失败的新部署及原始报告留存。正式 GHCR 中 Samba DC 和 anchor worker 的 `4.23.6-r11` 清单均仍缺失。

复用原九目标源码和历史依赖，重新构建得到新的就绪部署。采用前次同一个固定 r11 源码诊断镜像离线迁移，9 个既有身份锚点及迁移证据校验通过。首次切换通过 Samba 启动，后因独占引擎缺少 PostgreSQL r5 镜像、仓库拒绝拉取而失败。`anas build` 只构建 Compose 声明的配方，PostgreSQL r5 由 `.github/images.json` 单独登记。按发布清单在 nans 对照 4 个源码文件摘要补建 Linux amd64 PostgreSQL r5 镜像 `sha256:47fe7d720b9772d42d51083a72d17b4f98735abd32c0d36a4f3f32b82ece77ec`。该标签仅存于任务专属引擎。第二次切换从原冷快照重新开始。

第二次切换再次完成离线迁移和 9 个锚点复核，成功激活九目标新版 `20261202T100842Z-539b58b1`，配置摘要保持一致，6 个持久标记和 18 个就绪服务通过。此后在同一部署修正业务探针：由 Bash 执行脚本；用运行中数据库容器的 SCRAM 凭据查询 Memories；验证 Nextcloud 和 MeshCentral 重定向的实际目标；用 LAM 的受限目录查询账号做 LDAPS bind；按 Nextcloud 路由定位 LLNG 应用菜单项。新版 Nextcloud 的 Memories 表实际有 497,024 行。

LLNG 登录探针发送原生页面的完整隐藏字段，校验实际会话 Cookie 后正常退出。最终新版业务探针全部通过，涵盖 Nextcloud WebDAV 和应用集成、Collabora、LAM LDAPS、MeshCentral 与 LLNG 登录。实际九目标探针 SHA-256 为 `ad95357d83387e0172c1c21884ece898a8c2340ed9bd908934783ee689113e3f`，从工作树同名脚本按既定规则排除 NetBird 检查后计算一致。

直接 `anas rollback --allow-risky` 返回 `postgres_restore_required`，活跃部署和容器清单未改变。当前 CLI 完成冷快照整卷恢复，但启动旧部署时，旧 LLNG Hook 请求禁用旧 Compose 本来就没有的 `LLNG_adminer` 和 `anas_LLNG_adminer`，当前 CLI 严格验证拒绝。停止这一轮已启动的部分容器后，用 `46-2` 同源 CLI 启动同一恢复部署，17 个服务、6 个标记及同一组业务探针通过。当前 CLI 启动旧 LLNG 的兼容性问题保留为阻塞。

从通过恢复验收的旧端正常停机，创建并校验新冷快照 `20261202T104353Z-bf2dd21c`。使用同一 r11 源码诊断镜像离线迁移，复核 9 个锚点及证据摘要，再次激活新版 `20261202T104426Z-26f6208e`。6 个标记、18 个就绪服务及全部九目标业务探针通过，配置摘要保持一致。原生重应用回执 SHA-256 为 `0a7f19824cfded85155224a322fde6cd6fb8837333d910e095eb4b80432d99d0`，旧 CLI 恢复验证回执 SHA-256 为 `ea79d332c8bce171c617fd0f7f439db90630d596a6337afad2c8435028226313`。九目标诊断往返通过；正式 `modules-app` 仍缺公开迁移制品、当前 CLI 对旧 LLNG 的启动兼容性及暂缓的 NetBird。

原生 stop 将 18 个任务容器清理为零，隔离引擎与 containerd 已停止。保留冷快照、原始日志和失败回执。nans 的 `/srv/anas-release-test-nans-1113/archives/20261202-seven-modules-1753/final.json` 收录 48 项证据，SHA-256 为 `e44640e4cc75732d2f273037ea65b85b36a4425c6ff0a4c087158af4ce2ad604`。DDNS 仍需受控测试 DNS 区及旧版 OAuth2 Proxy 的 issuer 兼容路径。

同日从 14 个已逐一校验的当前源码输入，在 nans 以 `GOPROXY=off` 单独运行 `ddns_go`、`ddns_updater` Hook 与 `ddns-go/reconcile` 的 Go 测试，全部退出 0。有限回执 `private/fresh-llng-2206/ddns-unit/result.json` 的 SHA-256 为 `738439e95d617dcbea70ae6ed80bb9d0367fcc1585115c60440b18e8b7a93f84`。本次未向真实 DNS 区写入记录，历史 DDNS 组的端到端结论保持待验收。

### 2026-12-06 PostgreSQL 独立升级组 `modules-postgres`：通过

用户 2026-12-06 决定：PostgreSQL 的升级往返放进独立组，不再等被阻塞的 `modules-app`；回退接受用快照恢复完成。

新增内容：

- catalog 增加 transition `postgres-r3-r5-restore`（18.4.0-r3→18.4.0-r5）与 suite `modules-postgres`。配置只选 Traefik 与
  PostgreSQL，目标只有 `postgres`；Traefik 及其依赖 Lego 保持旧发布版。`modules-app` 原有的 `postgres-r3-r4` 不变。
- suite runner 是 `server-module-upgrade-restore-e2e.sh`，它只给共用 runner 设 `ANAS_UPGRADE_ROLLBACK=snapshot-restore`。
  这一模式下：播种后停旧服务、用当前 CLI 拍冷快照；回退一步改为 `anas snapshot restore` 后 `start`，并核对活跃部署回到旧部署、
  配置摘要不变；恢复同时回退了 Secret Store，原新部署因 `credential_store_mismatch` 不能再激活（这是正确的拒绝），
  所以“再应用”是从恢复后的旧状态重新构建目标并激活。其他 suite 默认 `switch`，行为不变。

nans 实测（独立网络命名空间 `anas-e2e-rel1206` 与独立 Docker 29.1.3，工作区在 Btrfs `/srv`）：

| 轮次 | 结果 |
| --- | --- |
| 1 | 旧端 `old-apply` 失败：nans 没有 Go，旧 Lego Hook 无法 `go run`。测试环境缺口，补预编译 Hook 后重跑 |
| 2 | 播种通过，冷快照失败 `image_capture_failed`：当前 CLI 要求未启用的 Adminer 也有本地镜像。**产品缺陷**，见下 |
| 探查 | 同一缺陷在当前 CLI 新建的 Traefik+PostgreSQL 工作区（Adminer 默认关闭）上复现；修复后 `snapshot create` 通过 |
| 3 | 升级、快照恢复回退均通过；再应用用旧方式切回原新部署被 `credential_store_mismatch` 拒绝。按上面改为重新升级 |
| 4 | **通过**：`module_upgrade=pass round_trip=true`，三个阶段各 2 个持久标记、3 个服务；清理完成 |

第 4 轮旧部署 `20261205T205140Z-43b33ae1`，冷快照 `20261205T205233Z-95b1f891`，再应用部署 `20261205T205419Z-590ec9b6`，
配置摘要 `5b54e8ef8351e9b459df62f351cf9183381e160009322b5c4a7d6b90058381b7`。隔离 daemon 的容器启动事件依次为：
旧 r3（`anas-mirror-postgres:18.4-alpine`）→ 升级后 `anas-postgres:18.4.0-r5`
（`sha256:500497569e45f57189433a7f959b70d0d78ed972c28b18df29b0eff6eaf9f61a`）→ 恢复后按 ID 固定的旧镜像
`sha256:448df360ee1b78c2e8627f2a1ba3c7c3493bc6a33bf19d838843b6249dd0782b` → 再应用的 r5。

缺陷与修复：快照/备份的 PostgreSQL 恢复镜像清单要求每个 Compose service 都有本地镜像。未启用的可选 service（Adminer）
从未拉取，于是所有 Adminer 关闭的 PostgreSQL 工作区都无法 `snapshot create`，`anas build` 在有活跃部署时也会以
`postgres_recovery_images_missing` 失败——从已发布版本升级会直接卡住。修复在 `internal/runner/snapshot_images.go`：
没有容器、且所配镜像经 `docker image ls` 确认不在本机的 service 记为 `absent`，不进 archive，恢复时保留原镜像引用；
其他查询失败仍拒绝。单元测试 `TestSnapshotImagesRecordNeverPulledInactiveServiceAsAbsent` 覆盖两种情况，
在 Linux（nans）上与快照、PostgreSQL 重新加入相关测试一起通过；快照契约文档（中英）已同步。

测试输入：旧端为 `image-release/46-2` 源码包（SHA-256 `eb81d7daf7401f2307120ce14a797e7620105f21db9a279ba86e901b4926c2bd`），
新端为当前工作树（含本修复，源码包 SHA-256 `56a6935f7a3bdaf9b59c6b344f74f654698ac8186a57e568fb6d0443e0c0b19b`）；
新 CLI SHA-256 `1fe23d49dc9ba4dfb0bcef540aadbe36ce142cecec7d26c6707e0acb076ce0ed`。Hook 在 Mac 交叉编译为预编译文件
（nans 无 Go），摘要在证据包 `inputs.sha256`。r5 未发布，按 `.github/images.json` 用其 Dockerfile 在隔离 daemon 构建。

证据：nans `/srv/anas-e2e-rel1206-evidence/20261206-pg-upgrade-pg1206.tar.gz`（24,119 bytes，85 项，SHA-256
`43fa33350caffc6d4341a0732cfbc19893a6e8e7772d9b2dbea876803cafa602`），含四轮报告目录、日志、探查、容器启动事件与输入摘要，
不含 Secret。隔离环境与工作区已清理。

`go run ./cmd/check-upgrade-tests` 只报已有的 `ai_agent` 版本不一致（catalog r3，module.yml r4），与本组无关；
`scripts/ci/module-upgrade-fixture-compatibility.sh` 依赖该校验，因此本机未单独跑，旧/新两端 `init` 已由实机轮次覆盖。
按需求编号（仅 `postgres-r3-r5-restore` 这一 transition）：

- UPGRADE-R-014、R-016、R-019：通过（真实 46-2 旧二进制与旧发布镜像、当前二进制与 helper；持久标记三阶段一致；独立 socket、data-root 与网络命名空间门禁）。
- UPGRADE-R-018（第 4 轮时）：往返按用户接受的“快照恢复即回退”完成并逐阶段验证。“直接 `anas rollback` 被拒绝”的负向用例本组没有执行，
  依据仍是 2026-12-02 九目标诊断里的 `postgres_restore_required` 与单元测试。
- UPGRADE-R-017（第 4 轮时）：只验证了服务健康与数据目录标记，没有在升级前后核对 SQL 数据或数据库连接；本计划 §3 的“扩展到业务对象”仍未完成。

2026-12-06 补测（用户要求 R-017、R-018 完整通过）：

- 负向用例：恢复模式的 runner（`server-module-upgrade-e2e.sh`）在升级验证后、快照恢复前执行
  `anas rollback <旧部署> --allow-risky --json`，必须失败且错误码为 `postgres_restore_required`，活动部署仍为新部署，
  随后以 `rollback-refused` 阶段重跑数据核对。
- SQL 数据核对：本组的 seed/verify 换成 `server-upgrade-seed-postgres-sql.sh` / `server-upgrade-verify-postgres-sql.sh`
  （公共部分 `server-upgrade-postgres-sql.sh`）。它们先跑原有持久标记，再用服务自己的密码经 TCP 登录 PostgreSQL：
  播种建库 `anas_upgrade_e2e` 和一行 `seed`；每个阶段核对 `seed` 行内容与完整行集合，再写入本阶段一行。
  预期行集合：升级后 `seed`；拒绝回退后 `seed,upgraded`；快照恢复后 `seed`（恢复点在升级前，升级后写的行应消失）；
  再应用后 `rolled-back,seed`。

nans 实测（独立网络命名空间 `anas-e2e-pg1207`、独立 Docker 29.1.3，工作区在 `/srv`）：

| 轮次 | 结果 |
| --- | --- |
| 1 | 播种 SQL 步骤失败：新脚本没有从活动部署导出容器名前缀（测试脚本缺陷，未执行断言）；改为复用 `server-upgrade-export-runtime.sh` |
| 2 | **通过**：`module_upgrade=pass round_trip=true`；`rollback_direct=refused code=postgres_restore_required`；四个阶段 SQL 行集合与预期一致，服务器版本均为 18.4 |

第 2 轮旧部署 `20261206T120221Z-7ceff63e`，冷快照 `20261206T120315Z-04eaec2c`，再应用部署 `20261206T120500Z-f008c7b5`。
拒绝信息：`PostgreSQL provider postgres major migration or downgrade requires an ANAS matching-data restore; an older image cannot open the current data`。
r5 镜像在隔离 daemon 中按 `.github/images.json` 重新构建，ID `sha256:56325e0e65de6f64b6d6079046331cd244249c8b611f953273bbb28a9efd0ce5`。
输入：旧端 `image-release/46-2` 源码包 `eb81d7da…c2bd`（同第 4 轮）；新端为基线 `8874ce70` 加当前工作树，源码包
`e3ab7d39b0fc61b84df117d9967fc854d258c1c6ded2379a31ebea4c8c96ea34`；新 CLI `bbddb323071f38d3f3fb92bc5c9e4d57d6ac946b2392396e04d7ddc0dd9264cd`；
其余摘要见证据包 `pg/inputs.sha256`。

证据：nans `/srv/anas-e2e-rel1206-evidence/20261206-incus-allowance-pg-sql.tar.gz`（3,369,773 bytes，SHA-256
`def63929799dbfedd85a47dd3f0209cdce4f42ae42e1e1adb79090ccf81c83aa`）的 `pg/`：两轮报告目录（含 `rollback-direct.json`）、日志、
容器启动事件与输入摘要，不含 Secret。隔离环境、工作区和测试根目录已清理（只删除创建时记录的精确路径）。

按需求编号（`postgres-r3-r5-restore`）：

- UPGRADE-R-017：**通过**。服务健康、持久标记之外，SQL 数据经真实密码连接在升级、拒绝回退、恢复、再应用四个阶段逐行核对。
- UPGRADE-R-018：**通过**。旧版→新版→旧部署（快照恢复）→新部署往返逐阶段验证，拒绝直接回退的负向用例通过且不改变部署与数据。
- UPGRADE-R-014、R-016、R-019：本轮再次通过。

M3 其余组（`modules-app` 等）状态不变。

### 2026-12-30 `image-release/50-1` 之后的发布批次：登记升级边界

用户决定本批先发布、后做实机升级。以下只是登记状态，**没有执行任何实机升级 suite，不计为通过**。

| Module | 升级边界 | suite | 状态 |
| --- | --- | --- | --- |
| collabora | 26.4.2-r7 → r8 | `modules-app` | 已登记 suite、未执行 |
| lam | 9.6.0-r9 → r10 | `modules-app` | 已登记 suite、未执行 |
| llng | 2.23.4-r20 → r21 | `modules-app` | 已登记 suite、未执行 |
| meshcentral | 1.2.4-r9 → r10 | `modules-app` | 已登记 suite、未执行 |
| netbird（developing） | 0.76.1-r4 → r8 | `modules-app` | 已登记 suite、未执行；r5—r7 从未发布，旧端仍是 r4 |
| ddns_updater | 2.10.0-r5 → r6 | `modules-ddns` | 已登记 suite、未执行 |
| mail | 0.1.0-r2 → r3 | `modules-mail`（新增） | 已登记 suite、未执行 |
| user_portal | 0.1.0-r2 → r3 | `modules-mail`（新增） | 已登记 suite、未执行 |
| bookkeeping、hermes（developing） | 从未发布 | 无 | 首次发布登记 `no_prior_release`，不涉及升级 |
| forgejo | 17.0.1-r3 → r4 | 无 | 本批不发布，r4 改动已撤回待补测试 |
| gopeed（2026-12-30 改为 developing） | 0.1.0-r2 → r3 | 无 | 本批不发布，线上保持 r2；改回 release 前必须登记 r2 起的升级用例，见下 |

`modules-mail` 部署 Traefik、Samba DC、PostgreSQL、LLNG、用户门户和 Mail，只把 Mail 与用户门户换成新版。沿用共用
runner、持久标记和 PostgreSQL 查询脚本。旧端在 Mail 从目录创建的真实邮箱里存一封信，在用户门户数据目录写标记；
升级、回退、再升级后各核对一次：服务健康、邮箱仍启用、该信恰好一封、标记原值、两个应用的登录都跳转到 LLNG。
它不覆盖公网收发、Webmail 页面操作、完整登录，以及依赖 anasd 的服务接口。`test-upgrade-mail-suite.sh` 用假的
docker 和 curl 检查脚本判定，不是升级证据。

两项都没有可用的 suite，本批都不发布。gopeed 的共享上下文 `internal/deployment` 有变化，无法靠撤回 Module 内容保持 r2，
经用户确认（2026-12-30）改为 `status: developing`；门禁对当前不是 release 的 Module 不要求升级用例（UPGRADE-R-004）。
用户同时确认按下面做法 1 补 gopeed suite（含 UPGRADE-R-026 的按需用户引擎例外），尚未实施：

- **forgejo**（本批不发布）：Actions 默认关闭时，`forgejo_actions_preflight` 与 `forgejo_actions_controller` 会正常退出；UPGRADE-R-026
  只接受名称以 `_init` 结尾且 restart policy 为 `no` 的容器退出，suite 必然失败。放宽判据需要确认。另外，r4 相对 r3 的
  变化只在 Actions 控制器镜像的构建方式，关闭 Actions 的 suite 不会用到它；要真正覆盖须同时部署 Incus。
- **gopeed**：按当前代码核实，仅把 runner 改为非 root 并启动 anasd 还不够，因此没有登记 transition，也没有新增 suite：
  - 非 root 与 anasd 不是硬障碍。r2 同源 CLI（`image-release/50-1`）以工作区所有者身份运行时，不会因 root 检查被拒绝；
    runner 自己启动的 anasd 可用独立配置登记工作区和服务授权。这条路径未实际运行。
  - 用户首次访问后，Core 为其创建 `<前缀>gopeed-engine_<编号>-1` 容器，状态为 `created`，空闲停止后为 `exited`。
    部署新版时，Core 有意保留已有的用户引擎（`internal/runner/runner.go` 的 `startModuleContainers`）。
    `server-upgrade-verify-services.sh` 会拒绝这两种状态（2026-12-30 用假的 docker 复现，引擎为 `running` 时通过），
    UPGRADE-R-026 也没有写明按需启动的容器如何判定。为通过检查而在测试中删除引擎，会跳过“新版接管已有引擎”这一步，不采用。
  - 让引擎真正运行还需要 anas-hostd。它只认固定的系统路径和 systemd 激活，并连接 `/var/run/docker.sock`，不能放进
    现有的“独立 Docker + 网络命名空间”环境，只能在一次性虚拟机中完整安装。

  可选做法（用户已选 1）：
  1. 在 UPGRADE-R-026 写明按需用户引擎的停止状态可接受，并限定条件（只认 Core 登记的引擎容器、退出码为 0）。
     suite 复杂度中等，可核对真实登录、实例编号、本人下载目录和文件；不启动引擎，不能证明 r3 能读取 r2 的下载任务。
  2. 在一次性虚拟机中安装两端的 Core、anasd 和 anas-hostd，创建真实下载任务并往返。无需改 R-026，覆盖最完整；
     复杂度高，涉及虚拟机、两端安装切换、runner 的非 root 模式、登录与下载脚本，以及隔离门禁的适配。
  3. 本批不发布 gopeed，r3 改动撤回到 r2，待 suite 补齐后再发布。
