---
doc_type: plan
status: implementing
created: 2026-12-06
updated: 2026-12-22
---

# 每用户实例框架实施计划

验收依据是[每用户实例框架要求](../requirements/user-instances.md)的需求矩阵，设计见
[每用户实例框架设计](../../docs/architecture/user-instances.md)。本文只回答先做什么、还剩什么。

**当前状态**　两种认证模式的五项实机检查均有通过记录。第 140 轮通过双应用恢复、Hermes 双层登录、退出和撤权检查。不同轮次制品有变化，完整矩阵仍按 §5 跟踪。

## 1. 现有基础

| 已有 | 位置 | 与本计划的关系 |
| --- | --- | --- |
| 已登记实例的 `inspect/start/stop` | `internal/deployment/managed_instances.go`、anasd 服务 API | 保留；新增开通动作，登记从“apply 冻结名单”改为“冻结模板 + 运行时登记表” |
| OIDC 登录与会话 | 原 `modules/gopeed/auth` | 已移到 `internal/userinstance/auth`（2026-12-06）；Gopeed 包只剩恢复页、状态页和适配 |
| 唤醒、空闲停止、撤权、容量 | 原 `modules/gopeed/control` | 已移到 `internal/userinstance/control`（2026-12-06）；Gopeed 包只剩配置与引擎工作状态的适配 |
| anasd 客户端 | 原 `modules/gopeed/runtime` | 已移到 `internal/userinstance/instanceclient`（2026-12-06） |
| 反向代理 | `modules/gopeed/gateway/http.go` | 通用部分抽出；做种页、限速、文件绑定留在 Gopeed |
| 应用组 | manifest `identity.application_group` | 直接作为使用权来源 |

## 2. 开工前要先解决的事

- **Gopeed 需求修订：已完成（2026-12-06）。** 用户确认后，Gopeed 需求新增 §0 说明并修改 `GPD-R-012`
  的措辞；`GPD-R-013`、`GPD-R-026` 的原文在新方式下仍然成立，未改，对应测试用例的摘要不受影响。
- **与 Gopeed 在途工作的交叉。** Gopeed 正式验收尚未完成，M1 抽取会改动它正在使用的代码。M1 只搬
  代码、不改行为，以 Gopeed 现有测试全过为准。
- **Hermes 小验证。** M3 之前在隔离环境确认固定版本的 Hermes：自带 OIDC 在网关之后的登录回调、
  WebSocket 是否正常、退出时应用会话能否清除。结果决定它用“应用自带 OIDC”还是退回“网关登录 +
  可信头”。研究基线见[个人 AI Agent 研究](../../docs/research/personal-ai-agent-anas-integration.md) §5.2。

## 3. 里程碑

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M1：抽取共享网关，Gopeed 行为不变 | R-003、R-004、R-008、R-021、R-022、R-025—R-027、R-031、R-041、R-042 | 已完成；代码抽取完成，未签署正式验收，见 §3.2 |
| M2：声明、模板冻结、开通动作与登记表 | R-001、R-002、R-005、R-009—R-015、R-017—R-019 | 已完成；模板、登记、接口契约和双容器已分项测试，已验证应用组准入分项，停止状态创建和 hostd 已分项验证，两人真实登录与首访通过，两代发布及正式入口登录通过，第 65、69 轮入组和授权更新分项通过，第 116 轮双盘恢复、属主和重新准入通过 |
| M3：隔离网络与应用自带 OIDC | R-006、R-007、R-016、R-032 | 已完成；Hermes 正式镜像双层登录、错配拒绝、应用退出和双网桥分项通过，IAM 主动退出和跨模块隔离第 140 轮通过 |
| M4：运行策略与撤权 | R-020、R-023、R-024、R-028—R-030 | 已完成；已测策略范围和空闲分支，Gopeed 的三种目录撤权已实测，常驻和手动停止通过网关及隔离客户机重启验证 |
| M5：用户控制台、管理员页面与门户入口 | R-033—R-040 | 已完成；共享状态和启停页面、门户详情链接已接线，策略选择和管理员页面已接线，独立删除已接线，用户控制台实测通过，Gopeed 管理页查询、启停限制与删除实测通过 |
| M6：Hermes 接入与框架验收 | R-043、R-044 | 已完成；Gopeed 五类分项有实机记录，Hermes 五项第 140、149、150 轮通过，其他框架判据见 §5 |

覆盖统计：44 项需求全部有且只有一个里程碑归属。

### 3.1 M1 进度与剩余

| 包 | 状态 | 抽取时要处理的耦合 |
| --- | --- | --- |
| anasd 实例客户端 | 已完成（2026-12-06）；`go test ./internal/userinstance/... ./modules/gopeed/...` 通过，`GOOS=linux go vet ./internal/runner/` 通过；Linux 专属的 runner 测试只做了编译检查，未运行 | — |
| `control` | 已完成（2026-12-06）。共享包的输入是中性的 `Settings`（运行名额、内存预算、三个超时、每人内存上限和一个“变了就要先停机”的不透明策略值）与 `Work`（观测是否可信、需要保持运行的原因）。Gopeed 把完整生效策略作为该策略值，把队列、下载、后处理归为 `background_work`，做种归为 `seeding_required`，停机判断与迁移前一致。原测试随包迁移并改用中性输入，Gopeed 侧新增适配测试；`go test -race` 两个 control 包通过，Linux 专属 runner 测试仍只做编译检查 | — |
| `auth` | 已完成（2026-12-06）。共享包负责 OIDC 登录、浏览器会话、退出、后端通道退出通知、撤权界线与显式恢复；Cookie 名和状态文件 schema 由 Module 名生成，Gopeed 的取值不变，已有状态文件无需迁移，另一个 Module 打不开它。Module 通过 `Pages` 提供自己的页面：登录结果页、无需会话的静态资源、需会话的脚本、恢复页、登录后可返回的固定视图（Gopeed 只有做种页）和状态头名。Gopeed 的 26 个原有测试未改动并全部通过；共享包新增 4 个测试覆盖 Module 名、页面与视图；两个包 `go test -race` 通过。anchor 格式校验已合并到 internal/userinstance | — |
| `gateway` 的转发部分 | 已抽出（2026-12-18），通用 Unix socket 转发和头过滤在共享包，模块保留页面、文件和限速逻辑 | Hermes TCP 和应用自带 OIDC 见 §3.22 |

各里程碑要点：

- **M1**：把四个包移到共享位置，Gopeed 改为引用；网关补上 WebSocket 与 SSE 转发。不新增配置键。
- **M2**：manifest 增加每用户实例声明；Core 冻结实例模板并校验（拒绝 Docker socket、privileged、
  未声明的可写挂载）；anasd 增加开通动作和登记表，登记表进工作区备份；网关改为按应用组授权并在
  首次访问时调用开通。Gopeed 的 Hook 不再手写实例清单。
- **M3**：只能 TCP 监听的后端使用每实例内部网络，只有网关加入；实现“应用自带 OIDC”认证类型和
  两层会话的退出。
- **M4**：三种运行策略、管理员收紧范围、用户选择、手动停止与常驻的关系；撤权路径复用目录事件。
- **M5**：网关内的用户控制台；管理控制台的“用户实例”页；应用目录增加控制台入口字段，门户在应用
  信息或按钮中显示，不出独立图标。
- **M6**：新增 Hermes Module（默认常驻），与 Gopeed 一起在 `nans.lan` 跑固定验收项。

### 3.2 2026-12-18 分项验证

基线为 `e41a4a47` 加本轮工作区修改，Linux 三个测试程序在 v7 模板改动前构建。证据在本机
`/tmp/anas-uinst-1218/`，仅为临时副本。nans.lan 为 x86_64，Docker 29.1.3，主机容器 ID 和名称排序后
SHA-256 为 `b60e673b6cc4959d88a27aee54e73a422021b92b026ef9b614957c12a16ff4bc`。未启动产品容器。
`linux.log` 保存完整程序摘要和首轮结果，`gateway-retry.log` 保存补齐测试配置后的重试及目录清理结果。

| 需求 | 本轮结果 | 剩余 |
| --- | --- | --- |
| UINST-R-026 | 真实 WebSocket 消息和 SSE 事件均可达，调用 Revoke 后两端关闭。nans.lan control 31 项通过（程序 SHA-256 前 12 位 35561461b373） | 应用自身认证组合待测 |
| UINST-R-003、008、041、042 | 本机框架与 Gopeed 全包竞态测试通过。nans.lan 网关首轮缺 testdata/config.json，补齐后 10 项通过（2c4665464837） | 仍需核验真实身份与 Gopeed 全矩阵 |
| UINST-R-010、012、013、030 | 满额拒绝不再提前停止他人实例。登记测试在 nans.lan 通过（runner 622d67c9e600），模拟容器失败后 8 个并发重试复用原编号，授权失败不返回编号，损坏或丢失登记拒绝访问 | 尚未连接实际容器、Samba 和授权服务 |
| UINST-R-001、017、018 | 本机部署和 runner 定向测试通过，见 template.log。v7 模板限定字段，拒绝任意 volumes 和 privileged | 实际容器挂载和资源核验待做 |

已确认开通时先持久登记，再准备目录、创建容器。失败保留阶段及错误码，下次访问重新核验身份和目录，
复用原编号。apply 冻结文件用途及权限上限，开通时由 Core 调 Samba Provider 取得实际身份与挂载，
启动前由 hostd 核验。后者为已确认设计，尚未实现。Hermes v0.22.6 源码包下载中断，单独读取的
认证路由显示回调为 /auth/callback，退出为 POST /auth/logout，应用撤销刷新令牌仅尽力执行。未验证真实登录与退出。

### 3.3 同日 v7 复测

`linux-v7.log` 记录同目录第二组 Linux 程序的完整 SHA-256、逐项结果和清理确认。四组共 45 个顶层测试通过。
宿主容器 ID 和名称摘要与 §3.2 一致。测试全部由普通用户运行，未安装服务或执行正式 e2e。

| 程序与 SHA-256 前 12 位 | 顶层测试 | 覆盖与限制 |
| --- | --- | --- |
| runner 0f0d82b00907 | 2 | UINST-R-010、012、013、018、019、030 的登记、目录、CPU 和内存配置分项，未实际创建容器 |
| deployment 2affb5b43c12 | 1 | UINST-R-001、017、018、020 的模板、版本和策略范围校验 |
| control 240aa83e8c67 | 32 | UINST-R-021、022、025、026 等。常驻策略不参与空闲停止，重启恢复未测 |
| gateway 7dc29fd5ffd5 | 10 | UINST-R-003、008 分项，含后端令牌反射到跳转和其他响应头时的过滤 |

### 3.4 2026-12-18 跨属主登记、开通请求和双容器

本轮源码为 `c2453479` 加工作区修改。临时证据仍在本机 `/tmp/anas-uinst-1218/`。
不同批次以各自制品摘要为准，未将后续模板校验改动计入早期容器结果。

| 需求 | 结果与证据 |
| --- | --- |
| UINST-R-009、003 | 服务 API 和客户端契约测试通过。网关从已登录的会话取 anchor，模块和工作区来自受控配置。伪造实例、命令、挂载等字段、重复键、跨模块、授权变化、审计失败均未返回实例编号。路由仅在配置开通处理函数后启用，生产 anasd 尚未绑定。 |
| UINST-R-010、013、014、015、030 | nans.lan 隔离容器通过。实际 anasd 子进程按工作区 UID/GID 12345 写入 0600 登记，失败重试复用编号，拒绝过期写入、硬链接和锁属主变化。普通用户用 tar 打包并恢复 data 后再次访问返回原编号。详见 owner-archive.log，anasd SHA-256 前 12 位 caa4801e4a56，测试程序 06aee9508742。仅覆盖登记归档，平台备份与完整实例数据恢复未执行。 |
| UINST-R-018、019 | nans.lan 使用 Compose 2.40.3 和本地 Alpine 镜像 694479177966，两容器各只挂载本人的一个状态目录，Docker 读回每个 250000000 NanoCPUs、67108864 字节、非特权。写入不同标识，重启逐个读回正确。测试专用网络为 none，未验证实际网关连接。compose.log 的测试程序 SHA-256 前 12 位 58a69d7493dd。 |
| UINST-R-001 | 本机补测冻结时拒绝缺失网关、模板服务混入常规启动和外部 include，见 owner-final.log。 |

宿主快照与 §3.2 摘要相同。临时项目 `uinst8b376d29e448f5c13d156a21` 已独立核对容器、网络、卷和测试目录均无残留。
本机 owner-regression.log 记录首轮 API 错误码缺翻译，改用已有的实例错误码后相关测试通过。框架、Gopeed、anasd 竞态测试通过。

### 3.5 2026-12-18 应用组准入

用户明确 `APP_all` 授予所有应用使用权，包括首次开通。UINST-R-005 基线为 `c2453479` 加工作区修改。
Core、Gopeed 和 LLNG 允许 `APP_gopeed`、`APP_all` 或平台管理员组（默认 `Admins`）。Samba 在两种过滤设置下都把 `APP_all` 嵌入强制应用组。此前排除 `APP_all` 的测试结论已作废，旧日志保留供排查。
nans.lan 一次性 Samba 4.23.6-r13 容器 `23ae30ba815f` 中先关闭、开启、再关闭全局过滤。三轮均验证仅有域管理员身份时无 Gopeed 组 SID，加入 `APP_all` 后获得，叠加再移除直接授权仍保留，最后移出 `APP_all` 才失去。原有直接成员保留。证据在本机临时目录 `/tmp/anas-uinst-1218/` 下 ad-all.sh、ad-all.log、all-tests.log、all-catalog.log。
仍须在开通时校验实际成员，接入实例文件授权和 hostd 核验，验证真实登录和 UINST-R-028 撤权。

同日增加 v7 文件授权请求的应用组检查。Core 生成请求，Samba FS 以本域应用组 SID 核对 tokenGroups。nans.lan 同一镜像的隔离域中，按真实目录路径和过滤器检索安全组，加入前、加入后、移出后分别为否、是、否（ad.sh、ad.log）。本机竞态回归见 runner2.log、ldap.log、ldap2.log，首轮 runner.log 中沿用旧管理员输入的测试已更正。此处只验证目录查询和请求契约，尚未跑真实 LDAPS 到网关的完整链路。

UINST-R-010、013、030 分项。共享生命周期新增 `RegisterProvisioned`，只接收 Core 返回的绑定，注册不代表可以转发。12 个并发注册与访问共用一次启动，冲突编号、跨主体复用及撤权后重复登记被拒绝。模拟运行时竞态测试见 register.log。实际网关仍使用预配列表。开通接口只返回编号，新增实例的令牌交付方式见 §3.7。

UINST-R-009、018 分项。v7 模板可冻结文件用途、范围、读写权限和容器目标。禁止混入固定用户资源。实例请求按登记编号和已验证的 anchor 展开，必须核对绑定的提供方，未接入实际挂载和启动流程。测试见 files.log。

### 3.6 2026-12-18 平台管理员准入

UINST-R-005、028 分项，基线同 §3.5。用户确认平台管理员可直接使用应用。上轮只验证了 `Domain Admins`，它和 `Admins` 是不同的组。复核 Nextcloud 默认 LDAP 过滤器和 Nextcloud、Immich、Vikunja 的 IAM 注册均允许平台管理员。Gopeed 对齐原有规则，Samba FS 同步核对平台管理员组 SID，文件身份仍取本人。
nans.lan 相同隔离镜像中，三轮验证仅有 `Admins` 时通过 Gopeed 组判断和 Nextcloud 递归成员过滤，移出后按剩余组授权，全部移出后拒绝。临时证据同目录 ad-admin.sh、ad-admin.log、admin-tests.log、admin-provider.log。未执行浏览器登录、真实自动开通和会话撤销。

### 3.7 2026-12-18 首次开通预检和独立令牌

基线 `c2453479` 加工作区修改，证据为本机临时目录 `/tmp/anas-uinst-1218/`。用户确认每实例独立随机令牌，网关只读挂载。M2 尚未完成。

- UINST-R-001、005、009、010、012、013 分项。v7 固定正整数 `max_users`。工作区锁内检查维护状态和活动部署，校验模块、提供方及容器。登记前只读检查身份和权限，准备后再核对 UID 和目录。模拟提供方测试覆盖拒绝登记、映射变化、目录替换、保留编号重试和撤权。未跑实际部署的成功开通，服务端人数满额响应和客户端专用错误已通过竞态测试（capacity.log）。运行预算和页面提示待接入。
- UINST-R-013、014、015 分项。令牌按编号写入 `data/.user-instances/<module>/tokens`，登记表记录摘要。已登记令牌缺失、权限异常、硬链接、串换时拒绝使用。nans.lan 隔离容器中降权执行、失败后重试、所有者归档还原通过。尚未走平台备份和还原命令。
- UINST-R-016、018、019 分项。nans.lan 两个无网络 Alpine 容器分别挂载私有状态，每个限制 0.25 CPU、64 MiB，重启后状态独立。另一个容器只读挂载令牌目录，能读取两个文件，不能写入或看到登记表。尚未验证真实跨模块后端隔离。
- hostflow.log、hosttoken.log 记录两轮主机测试，运行容器 ID 和名称快照前后一致。第二轮 Linux AMD64 测试及 anasd 的 SHA-256 分别为 `c0fee5527b97b0ef5d0d32246cc2c515c8df5e6b223b570af468408a87f88855`、`259d6b99c0f4eb2e6e0bf3926e814ee012d36e2f6752997cd47892cca4561977`。该轮在摘要函数提取和 Gopeed 网关改动之前。竞态回归见 flowrace.log、tokenrace.log。下一步接通受控容器创建、hostd 和服务端入口。

UINST-R-009、018 追加验证。Core 根据活动模板、登记人员与编号重建每项文件请求，再校验提供方、控制器 UID、身份和目录。nans.lan 第三轮（hostprojection.log，Linux AMD64 测试程序 SHA-256 `da332531f7f8f42ecb4210310307c510afe7081d33518054fc9020e38b7e69fc`）使用两个宿主可写临时目录和模拟提供方凭据。容器内 UID/GID 为 1000:1000，附加组 21200，个人目录写入成功，共享目录可读，写入返回只读文件系统错误。7 个顶层测试通过，主机运行容器快照前后一致。此轮未经过真实 Samba、hostd 或 Gopeed 网关。定向竞态及静态检查见 receipt.log、receiptvet.log，部署、Samba 文件接口、共享框架和 Gopeed 回归见 projection-regression.log。

### 3.8 2026-12-18 动态实例的受控创建和 hostd 检查

基线 `a368583f` 加工作区修改。nans.lan 的原始日志在本机临时目录 `/tmp/anas-uinst-1218/`，下表列 Linux AMD64 程序 SHA-256 前 12 位，完整摘要见相应日志。各轮运行容器 ID 和名称摘要前后一致。测试资源已按本轮作用域清理。

| 需求分项 | 证据 | 观察和边界 |
| --- | --- | --- |
| UINST-R-001、009、017、018、019 | hostguard.log，`5b4a21f93f84` | 6 个顶层测试通过。hostd 使用内存盘上的真实目录、ACL 和受保护记录，模拟 Docker 观察。拒绝未就绪、改绑以及镜像、网络、CPU、内存、进程上限变化。未运行真实引擎和网络放行。 |
| UINST-R-009、013、016、019 | guard-compose.log，`355227b31007`，guard-retry.log，`8c1841b8653a` | 实际 Docker Compose 创建停止状态的 Alpine 容器。独立网桥、双重入口、禁用镜像自检、只读根和 32 进程上限符合预期。用标准输入重复创建保留容器 ID，改成 33 后拒绝接管，原容器保留。未执行跨容器攻击面验证。 |
| UINST-R-013、015、018 | owner-prepare.log，测试 `fe6d11b8d342`、anasd `34f2063b69e4` | 降权后按登记准备三处目录，失败重试保留设备号和 inode，就绪后拒绝再次准备。归档还原通过，未走平台备份。 |
| UINST-R-009、013、018 | prepare-real.log，测试 `218929c07b66`、准备程序 `3f098e2fc049`、临时镜像 `32f11d9507fa` | 使用仓库的真实准备程序和模拟文件提供方结果。标准输入交付测试令牌，控制器可读不可改写。首轮准备完成后模拟中断，第二轮复用目录并通过授权记录校验。 |

UINST-R-009、013、028 追加分项。动态实例在既有控制入口重建服务摘要，沿用代次检查和失败回收，按 Docker ID 操作。启动还要检查令牌、提供方当前授权和主机放行。prepare-control.log（测试 `e20f1b6416aa`）验证令牌丢失时仍能为停止操作解析原实例并拒绝启动。hostguard-control.log（测试 `0e51158a9df1`）验证共用登记读取逻辑后的 hostd 判断。未执行真实动态引擎启停、会话撤销和网络放行。

UINST-R-009、013、018 追加分项。guard-restart.log（测试 `d6b9ab8a36c0`）只启动静态网关，排除一次性准备程序，重启网关前后相同的停止实例 ID 均存在。prepare-apply.log（测试 `865d3a77f045`）覆盖首次建立登记表和只读挂载源、重新准备控制器和缺令牌拒绝，未跑完整 apply 事务。control-race.log、control-vet.log 为动态控制定向竞态测试和 Linux 静态检查。

启动路径定向竞态测试和 Linux 静态检查通过（apply-race.log、apply-vet.log）。复核共享启动代码涉及的 MAILMOD-T-083，普通模块仍按原逻辑启动，BackupStop 竞态测试和 BackupStop、SnapshotImage 普通测试通过，未重跑邮件环境。扩大竞态测试范围后，runner 包累计运行 10 分钟超时，当时正在生成门户图标，未见竞态报告。其余受测包通过（guard-final-race.log）。runner 全包普通测试通过，耗时 221.398 秒（runner-normal.log），全包竞态测试仍无完整结论。

该轮未覆盖 UINST-R-011。私有配置方案的后续决定见 §3.9。

### 3.9 2026-12-18 首次开通与凭据交付

基线为 `a368583f` 加工作区修改。用户确认由 Hook 提供不含令牌的冻结模板，Core 按实例生成独立随机令牌，填入私有配置。网关只读挂载令牌目录。以下日志位于本机临时目录 `/tmp/anas-uinst-1218/`，没有共享归档。

- UINST-R-001、005、009—015、017—019 分项。实际编译的 Gopeed Hook 在无预配用户时输出模板，Core 将其冻结到 v7 部署清单。校验重复键、数值精度、保留字段和用户覆盖。网关在开通前后检查登录身份和授权，通过 anasd 调用登记、文件授权、准备和受控创建。备份停止时核验登记关系，恢复启动时只启动网关。定向测试见 frozen.log、frozen-integration.log、route.log、frozen-stop.log 和 extra.log。
- nans.lan 的 prepare-frozen.log 记录 Linux 测试程序和准备助手（SHA-256 前 12 位分别为 `b0bb60d730cb`、`3f098e2fc049`）。真实容器验证配置与令牌一致、控制器不可改写、中断后重试、缺令牌禁止启动且仍能解析停止目标。授权回执使用测试数据，测试前后运行容器摘要一致，已清理。
- UINST-R-006、007、032 预验证。Hermes v0.22.6（`f0d94882e89ab8d4098b5bb2f166adfb9ee0a0ab`）在本机隔离测试中通过外部回调、PKCE、错误 state 拒绝、签名验证、WebSocket 票据和应用退出。上游 59 项通过，1 条弃用警告。见 hermes-probe.log、hermes-pytest.log。网关、身份服务和 WebSocket 端点为测试替身，不能证明真实双层登录、跨账号拒绝或 IAM 退出。
- M2 仍需真实 IAM、Samba 和 hostd 联合首访（UINST-R-011），验证重新部署后授权刷新、备份恢复后重建实例。已确认不迁移未发布的旧版预配实例，保留旧资产，新工作区使用新版规则。M3 双层登录身份比对待确认，UINST-R-016 仍需实测网络隔离。

### 3.10 2026-12-18 恢复、撤权和用户控制台

同一基线继续修改。原始证据仍在本机临时目录 `/tmp/anas-uinst-1218/`。

- UINST-R-009、010、013、014。nans.lan 的 gateway-real.log 记录准备助手 `3f098e2fc049`、runner 测试程序 `f96ee07dcf47` 和网关测试程序 `2c12bc979341`（Linux AMD64、SHA-256 前 12 位）。非 root 网关在断网容器中从只读挂载恢复编号和令牌，验证文件回执。8 个并发访问仅调用一次模拟开通。真实引擎和目录服务未参与。容器清单摘要前后一致，已清理。
- UINST-R-015。备份和快照恢复在发布前验证令牌和状态目录，已就绪记录回到目录准备阶段，保留编号和令牌。恢复、拒绝无权访问、复用原进度、缺凭据和缺状态目录测试通过（restore-race.log）。仍需整机恢复、重新部署与真实授权刷新。
- UINST-R-005、012、028—030。明确禁用的用户无法通过模板开通或启动，仍可停止。撤权早于登记也阻止迟到的结果，重新同意前须验证新会话，恢复操作本身不启动。admission.log 定向竞态通过。控制台已补齐开通人数上限的八语提示。目录变更及停止时限仍需实测。
- UINST-R-033—036。共享页面支持状态、启动、停止、重启和扩展设置。网关只用当前登录者的身份，拒绝携带额外目标、无效表单令牌和跨站操作。门户主应用详情链接到同源页面。运行策略与管理员视图后续进展见 §3.11。本机无头 Chrome 的 31 个门户测试通过（portal-ui.log，模拟接口），包括只显示一个应用图标、打开详情查看中文入口和主入口不变。控制台与应用目录竞态测试、Linux 静态检查通过（console.log、catalog-check.log）。尚未验证真实门户与应用跨域登录。

补充验证。frozen-all-race.log 中两项参数清单仍要求手工填写 users，一项人数上限提示未翻译。修正后 final-all-race.log 所列包竞态测试全部通过，含 runner 807.765 秒、anasd、部署、共享实例、Gopeed、hostaction 和 HTTP API。后续新增的控制台与目录入口另见 console.log、catalog-check.log 和 portal-ui.log。

nans.lan 原生 Linux AMD64 分项（linux3.log、linux3-retry.log、linux3-freeze.log）。auth `e3e084e20dcb`、control `aff248494e5f` 共 40 项顶层测试通过。runner `f254872817cb` 首轮子进程相对路径错误且缺 Compose，第二轮缺 Samba Provider 声明，改绝对路径并补齐输入后 8 项全部通过。包括实际 Gopeed Hook `69a0bff38af0`、空用户模板冻结、拒绝错误授权、恢复和重试，未连接真实 Samba 服务。测试目录已清理。

### 3.11 2026-12-18 Core 运行策略和管理入口

沿用 a368583f 加工作区变更。用户确认不自动迁移旧版预配实例。使用干净工作区验收，不覆盖既有下载和密钥。策略和禁用状态由 Core 持久化，网关使用受限服务接口。此轮变更晚于 Gopeed 第三轮发行输入。

- UINST-R-020、023、024、029、033、034。Gopeed 允许后台任务和常驻两种策略。手动停止先落盘，重启读取策略并重新核验授权，只有本人访问或启动才能恢复。仅策略读取结果不明时有界重试。未实测宿主重启和真实撤权。
- UINST-R-037—039。工作区所有者通过管理控制台的 Module 页面按应用查看实例，停止、禁用和启用需核对活动部署、容器和记录状态。已就绪的实例须核验容器。开通中断的登记只允许禁用和重新启用，不操作容器。授权核验失败显示未知。最近活跃为唤醒请求及运行中每分钟至多一次的认证请求。UINST-R-040 独立二次确认删除的范围待确认，现有操作保留数据。
- 本机证据位于 /tmp/anas-uinst-1218/。admin-final.log 的 HTTP 安全清单仍预期 79 条，核对新增的服务开通、策略和控制台管理接口后改为 82 条，admin-http.log 全包通过。web-final.log 类型检查、170 项测试、生产构建通过，构建提示主包超过 500 kB。仍需真实控制台、双用户权限及断电验证。

- UINST-R-011、013、030。网关启动时跳过旧部署的文件回执，Core 在下一次获准访问时检查旧回执的服务、主体和控制器，再按当前模板重新准备，沿用编号和令牌。同部署已就绪记录仍要验证回执和实时授权。rebind.log、rebind2.log 竞态测试与 Linux 静态检查通过。尚未实测不同配置下容器替换和真实重新部署。
- nans.lan Linux AMD64 非容器分项。linux4.log 身份 5 项、控制 36 项通过。首次 runner 测试缺少 Compose 文件且子进程路径错误，补齐测试包并使用绝对路径后 linux4-retry.log 的 9 项通过。测试程序 SHA-256 前 12 位依次为 ce786cfe0566、1cc17e0c8928、0550d6289519，Hook 为 69a0bff38af0。此基线早于下述管理员策略限制。
- UINST-R-020、037—039。管理员可在停机后限定为应用默认策略或恢复选择。web3.log 包含类型检查、170 项测试和生产构建，主包体积仍有提示。admin-browser3.log 是本机无头 Chrome 配模拟接口，已检查无有效版本的行不可操作、取消不发请求、禁用结果不明时不重放、手动刷新及策略限制。不能替代真实 anasd 管理验收。admin3.log 包含 HTTP、anasd、Gopeed、共享控制、hostaction 和 runner 定向竞态测试，以及 Linux 静态检查。confirm.log 的额外测试覆盖未完成登记的禁用、旧版本请求拒绝、切换策略和保留令牌。
- UINST-R-043、044 未通过。Gopeed 第三轮构建受宿主内存不足影响，详见[Gopeed 计划 §72.1](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。Hermes 仍待双层身份校验方案确认。

- UINST-R-009、010、013、014 分项。nans.lan 复测使用 gateway-rebind.log 和 gateway-rebind2.log。第一次 mktemp 大写后缀生成非法 Compose 项目名。改为小写项目名且在准备前校验。复测使用 runner 7e9bba36e74e、网关 e5e0695a1554、准备助手 3f098e2fc049（SHA-256 前 12 位）。正式只读挂载在断网容器中可读不可写，变更部署编号后不恢复旧回执，8 次并发访问只模拟开通一次。两轮宿主容器摘要前后一致，辅助镜像已移除。没有使用真实 IAM 开通。

- 本机 runner-final.log 的完整 runner 竞态测试用时 778.013 秒，通过。随后 Linux 验收代码有改动，交叉编译和静态检查通过，见 Gopeed 计划 §72.3。真实首访和重启仍未验收。

- 2026-12-19，UINST-R-009、010、013、014、043、044 仍未完成。nans.lan 的 GPD-T-030 和 031 已分别通过镜像和 IAM 协议验收。GPD-T-032 第三轮首次开通失败，详见 [Gopeed 计划 §72.6—72.7](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。

### 3.12 2026-12-19 首访、登录与发布

- UINST-R-008、009、010、011、013、014、043 分项。nans.lan 的 GPD-T-032 第 10 轮完成两个 AD 账号首次开通、真实下载和隔离，用户退出不影响另一人。两枚令牌摘要不同。初始部署由受控夹具写入，正式发布失败，不能据此勾选完整里程碑。证据与后续轮次见 [Gopeed 计划 §72.7](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。
- 模板准备服务要求冻结 pull_policy 为 never。Core 在 render_env 阶段为声明 user_instance_file 的模块提供 ANAS_MODULE_SHARED_RUNTIME_STATE_PATH，用于独立引擎与网关的通信套接字。未声明相关能力的模块不增加该变量。定向验证见 /tmp/anas-uinst-1218/pull.log、shared.log 和 compile12.log。
- GPD-T-032 第 20、22、23、24 轮在首次正式发布后续签返回 503。第 23 轮已等待 Docker 与 HTTP 均健康，定位到旧引擎的 Compose 工作目录仍指向上一部署。当前保留来源检查，不自动替换旧容器。当轮跨部署方案待确认，后续见 §3.13。第 24 轮无诊断插桩的正式制品复现。详见 [Gopeed 计划 §72.8–72.9](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。

### 3.13 2026-12-19 跨部署实例来源

用户确认复用未变更容器，变更实例停机并核验后重建，保留原编号、令牌和数据。Core 登记 Docker ID、配置摘要和创建目录所属部署。新清单只为通过逐人比较的实例保留原授权。hostd 对照 Docker 实测值和当前部署重新核验。重建只按 ID 移除停止的容器，先记录旧容器已移除，再创建新容器。备份恢复清空原容器来源。

UINST-R-009 至 015、042 分项测试覆盖来源不匹配、错误 ID、未停机、移除失败、登记写入中断、恢复后重试和单用户差异。Hook、网关、服务和部署包定向测试通过。nans.lan 已通过真实两代发布和双用户下载。第 28 轮发行入口 IAM 授权失败，完整恢复仍待验收。Gopeed 的动态实例联合用例见 [Gopeed 计划 §72.10](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。

UINST-R-009、010、013、014 分项在 nans.lan 通过。GPD-T-028 第 29 轮 zB8muLJZ 核验 Alice 停机重建前后的编号、令牌和原任务，Bob 持续下载 128 MiB，重复发布双方容器不变。原始报告与制品摘要见上述 Gopeed 计划。此项未执行 UINST-R-015 跨工作区恢复。

UINST-R-032 的 Gopeed 分项在 GPD-T-032 第 30 轮 JSBOL7Ho 通过。修正测试域组查询范围后，正式入口双人登录、私有任务隔离、IAM 后端退出和应用退出均通过。UINST-R-007 适用于自带 OIDC 的应用，Hermes 的双层登录与退出仍待验证。

UINST-R-015 本机 copybackup.log 竞态测试通过。TestUserInstanceRestoreRechecksAuthority 使用实际 copy 备份和恢复到空工作区的流程，核对恢复后先拒绝未授权访问、再以同一编号和令牌取回原进度，令牌缺失时拒绝。容器和目录授权使用测试回调，仍缺实机恢复。

nans.lan 的 /home/nan/anas-fa-native-20261218.3gE2pjz5/reports/native-build.log 记录 Linux AMD64 非 root 测试程序 8c9863db6d1f66c36a91ab48e23fb4d9802e2b29b9635ba895840fc4bff74018 的四项通过结果，覆盖停机核验、选择性复用、失败重试、真实 copy 备份及空目录恢复。仍须在运行 Gopeed 的工作区完成恢复验收。

第 16 轮发行制品的联合复测见 Gopeed 计划 §72.10。GPD-T-028、030、031、032、037 通过，含第 38 轮停机重建与 170 次持续下载采样、第 39 轮正式入口登录和退出。UINST-R-015、016、023、028、043、044 仍需独立实机验证，不据此完成 M2 至 M6。两项设计随后均已确认。

### 3.14 2026-12-19 管理员删除和 Hermes 身份核对

基线为 152d0c0b 加工作区修改，临时证据位于本机 `/tmp/anas-uinst-1218/`。

- UINST-R-040 单元测试通过。工作区所有者禁用后须输入完整编号，Core 核验版本、容器和停机状态，再分阶段清理。nans.lan 的 `/home/nan/anas-uinst-delete.lKYLsyYj/test.log` 记录 Linux AMD64 测试程序 SHA-256 `a5b31e58bf55856b6ee6609c87f8e48910e8071a2254900afacf62ad06436aaf` 的四项通过结果，包括过期确认拒绝、重复清理、保留下载和另一用户数据、恢复重新授权。Web 构建见 admin-web2.log。remove-race.log 记录旧路由替换、旧请求取消与撤权保持。真实容器删除和重新开通待联合验证。
- UINST-R-006、007、032 分项。用户确认使用单个客户端并核验两次登录。固定 Hermes v0.22.6 上应用 0001 补丁后，hermes-owner3.log 记录五项测试及带签名的换账号拒绝、本人回调、WebSocket 票据和退出。hermes-gateway.log 记录网关会话隔离、同源退出、IAM 通知取消与 Gopeed 网关竞态测试通过。上游身份服务与 WebSocket 端点仍为替身，暂未在真实部署注册客户端或跑完两层联合登录。
- UINST-R-015、016、023、028、043、044 仍待完整实机验证。Hermes 的 TCP 网络、部署和恢复尚未完成。

### 3.15 2026-12-20 Gopeed 发行镜像的隔离和删除验证

基线、输入摘要及证据见 [Gopeed 计划 §72.11](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。第 40 轮 KaHu4twy 在 nans.lan 使用第 17 轮原始发行镜像。UINST-R-016 的 Gopeed 分项、UINST-R-040 的实际容器清理和用户重开通过。两名用户的引擎各有不同的套接字，网关挂载视图可连接。使用真实进程根目录核验另一引擎及 PostgreSQL 看不到目标套接字，额外确认它们没有将对应宿主目录挂载到其他路径。管理员控制台操作待浏览器验证。UINST-R-006 的 Hermes 注册函数测试通过（hermes-hook.log），两个回调共用一个公共客户端，真实部署注册待验证。

UINST-R-028、029 的 Gopeed 分项在第 47、48 轮通过。两轮使用独立测试域，移出最后一个应用组、停用目录账号及删除目录账号后，旧会话与任务接口均返回 401，实例在 3.768 至 8.050 秒内停止，下载保留。只撤销 Alice 时 Bob 仍可访问。未证明撤权与长连接并发、宿主重启后的行为。详见同一 Gopeed 计划 §72.11。

### 3.16 2026-12-20 运行策略与工作区恢复

证据和输入摘要见 [Gopeed 计划 §72.12](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。UINST-R-020、023 第 51 轮发现浏览器表单来源被拒，已修正并通过本地竞态测试。UINST-R-015、043 第 52 轮复制备份在事务日志属主核验处中止，不能据此判断恢复是否通过。现有工作区属主和容器文件属主不同，受限特权复制方案已确认，待实机验证。UINST-R-044 仍待 Hermes 部署与双应用实机验收。

UINST-R-011 的 Gopeed 分项在第 65 轮通过。发布后新加入 APP_all 的用户从无登记状态直接开通。仅凭平台 Admins 的用户可访问本人的原实例。UINST-R-020、023、024 的 Gopeed 控制台及网关重启分项在第 61 轮通过，整机重启仍待验。第 58 轮手动启动曾返回 503，未确认根因。详见 [Gopeed 计划 §72.13](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。

第 66、68 轮角色切换后立即访问均返回 503。第 69 轮文件服务在 228.635 秒观察到只有附加组变化。Core 在旧回执不能启动、工作区已锁定且实例停止的条件下，复用重新开通流程，核验新组、本人身份和每个目录。UINST-R-011、013、014 的既有实例重新访问分项通过。未证明缓存同步前可立即重开。详见 Gopeed 计划 §72.13。

已确认的高复杂度工作包括 Hermes 独立内网与出口网络、备份时工作区属主和 hostd 的职责划分，以及隔离虚拟机重启前后两阶段验收。当前一次性测试进程负责启动 Docker、anasd 和回环代理，不能直接用网关重启替代整机验收。

### 3.17 2026-12-20 隔离客户机重启和混合属主复制

- UINST-R-023、043 第 70 轮未通过 LLNG 退出确认。第 71 轮两个浏览器阶段通过，客户机重启后常驻引擎启动。探针错误地使用只允许逐项读取的客户端查询整个任务列表，未通过。后续直接核对发布域名下创建的任务 ID、完成状态和字节数。构件与证据见 [Gopeed 计划 §72.14](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。
- UINST-R-015、043 增加工作区属主通过队列请求 hostd 分别复制 data 和 userdata 的路径。nans.lan 普通用户临时目录通过参数边界、拒绝非属主与复制往返测试。真实工作区恢复、旧会话拒绝与授权刷新待验证。权限范围与未完成项见[备份计划 M5](backup-execution.md)。

第 72 轮 UINST-R-023、043 的 Gopeed 重启分项通过。原任务和手动停止均保留。第 73 轮恢复目标尚未初始化，anasd 拒绝启动。UINST-R-015 仍未通过。详见 Gopeed 计划 §72.14。

UINST-R-009、016 的 Hermes 分项增加专属内网和出口桥接配置、成员校验、网关重新接入后的读回与仪表盘监听地址限制。本机 TestUserInstanceDashboardBridges 和 Python 地址选择测试通过。尚未接入完整开通流程，未验证容器间实际连通性。

第 74 至 76 轮详见 Gopeed 计划 §72.14。UINST-R-037、039 的管理员列表分项通过。模块配置不可用时仍由 anasd 验证工作区所有者身份，Chrome 实测展示两位不同所有者的 Gopeed 实例。目录错误保留。第 81 轮 UINST-R-037 至 040 的 Gopeed 管理页分项通过，含停止、收紧及解除策略、禁用、启用、输入错误编号拒绝确认、单独删除和重新开通，见 Gopeed 计划 §72.15。

UINST-R-015 的 Gopeed 分项第 76 轮通过。UINST-R-009、016 的网络分项于 2026-12-20 在 nans.lan 复测。前两次 Alpine 缺少 httpd，容器退出，Core 拒绝接入。换用测试程序内置 HTTP 服务后，TestDashboardNativeIsolation 在 7.41 秒内完成。实际 Compose 配置生成两组专属内部和出口网络，按非 root 工作区属主运行。网关逐个接入、断开重连后读取对应编号，两个后端互访失败，容器与网络编号清单前后一致。使用 Alpine 694479177966，测试程序 SHA-256 为 8e825353b97068ab95b1be1c65888172d7e8321c0bd1ff9a6d2543b7aa38e2cf。证据在 nans.lan 的 /home/nan/anas-dash.Ai7a57HR 和本机 /tmp/anas-uinst-1218/native76.log 至 native78.log。未使用 Hermes 发行镜像。

UINST-R-001、003、006、009 的 Hermes 模板和身份分项增加 IAM 绑定、会话首次开通调用与健康探针。固定上游补丁测试八项通过，回调使用隔离的令牌交换，证据为 hermes78.log、hgateway78.log。完整网关启动、镜像和可安装 Module 仍待完成。

网络启动前核验复测通过。nans.lan 的 /home/nan/anas-dash.7VQzQP2b 和本机 native80.log 记录测试程序 7d70da280ea87a3670ce1fed24585443328d5e3e1ad97f8630444d337e939429 的结果。故意让网关接入出口网桥时禁止启动，移除后重查通过，重连和跨实例拒绝通过，容器与网络清单一致。

第 82 轮 UINST-R-032 的 Gopeed 传输中退出分项通过。IAM 退出后四条已返回 206 的下载连接中断，原会话返回 401，另一用户不受影响。详见 Gopeed 计划 §72.15。

第 83 轮 UINST-R-009、016 的 Hermes 实例网络分项通过。nans.lan 上首次拉取 v0.22.6 基础镜像超时，重试构建得到 ba75d43a3aaa。第 81、82 轮仪表盘启动因未注册认证提供方拒绝监听。改为启动时显式注册模板指定的唯一 OIDC 提供方，保留认证检查。Linux amd64 镜像 SHA-256 为 3198c0aeddf651e1d061fd170ddda96aae4d780179945e0b11fcb15686d92e0d，测试程序为 36aab9b932bc57e81d56257c38782106fe771b3e248cdd23e0f3e0b89944608f。TestDashboardNativeIsolation 用时 18.28 秒，两套真实仪表盘通过健康检查，测试网关重连后能查询唯一提供方，实例之间双向直连失败，网络和容器清单恢复。上游隔离测试八项通过，另验签名账号切换、单次 WebSocket 票据和退出，令牌交换使用测试替身。未覆盖其他 Module、可安装网关及真实 IAM 双层登录，UINST-R-043、044 保持未完成。

本机 /tmp/anas-uinst-1218 下的 hermes-image80.log、extended80.log、hermes-image83.log、smoke81.log 至 smoke83.log 和 h83.log 保留构建与重试证据。nans.lan 上构建目录为 /home/nan/anas-hermes.usuNNR20，测试目录为 /home/nan/anas-dash.{UQnEDAfD,ENlNNYWG,ufCXfmjr}。

### 3.18 2026-12-20 恢复前核验与无文件挂载的应用授权

两项权限边界均已确认。本轮基于 152d0c0b 工作树。nans.lan 各轮输入、二进制摘要及故障见 [Gopeed 计划 §72.17](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。本机 /tmp/anas-uinst-1218/broad87.log 保留首次失败，修正 Hermes 模块清单、配置和引擎镜像测试数据后，recheck88.log 和 broad88.log 通过，覆盖 runner、部署、模块打包、文件授权、hostd、Samba Provider、Hermes、Gopeed 服务及共享实例包。临时证据未共享归档。

- UINST-R-015、043 的恢复分项接入已登记的 hostd 复制队列。在发布前核验 Samba 暂存目录，恢复时根据冻结模板和原令牌核对受保护引擎配置，清除旧引擎登记。第 89 轮 Gopeed 双人登记、域身份和下载文件恢复通过，详细结果见 §72.17。未验证跨工作区重新发布和请求准入。
- UINST-R-023、028 的 Hermes 分项采用 Samba Provider 的 inspect_application。Core 按冻结的服务和当前身份查询应用组，启动、常驻策略恢复和管理操作不依赖旧文件授权。CLI 正常、错误所有者、撤权及错误操作测试通过。未验证无人登录时的真实目录和撤权时限。
- UINST-R-016、032、041 的 Hermes 分项已接入模块清单、配置钩子、网关入口、共享空闲停机及撤权重试。TestGatewayStartup 在本机和 nans.lan 使用 TLS 测试身份服务验证探活、匿名拒绝、登录跳转及回调目标。远端 /home/nan/anas-staged.dm0VEYgH/hermes89.test 的 SHA-256 为 020b0ce9c3827cc24e7fa0fe8e3ada22f61e116a84536a07f175e783634e461a，日志为本机 linux89.log。第 83 轮的网络检查不能证明新网关与真实 IAM 和应用的双层登录、身份切换及退出。
- M3 和联合验收保持未完成。UINST-R-043、044 仍需两种认证方式各自跑完双人隔离、撤权、重启和备份恢复。

## 4. 执行环境

真实主机验收在测试服务器 `nans.lan` 进行，不在 `ln` 上做任何改动。原始日志、截图和执行 JSON 留在
Git 之外，本文只记录证据位置和摘要。

## 5. e2e 执行记录

| 需求 ID | 脚本 | 环境 | 日期 | 结果 |
| --- | --- | --- | --- | --- |
| R-007 | hermes-instance.mjs | 非所有者持有效会话访问他人实例及回调 | 2026-12-21 | 第 137 轮应用回调拒绝另一有效身份，应用 API 请求 401，伪造身份头不能读取另一人的设置 |
| R-011 | GPD-T-032 | 新入组用户首次直达应用 | 2026-12-20 | Gopeed 第 65 轮发布后加入 APP_all 自动开通通过，Hermes 第 137 轮两人首次登录创建独立容器通过 |
| R-015 | GPD-T-032 扩展 | 备份、清空、恢复后登记与数据对应 | 2026-12-21 | Gopeed 第 76、140 轮空工作区恢复通过。Hermes 第 140 轮原编号、令牌摘要及个人设置通过。 |
| R-016 | GPD-T-032 | 从其他实例和其他 Module 容器连接后端 | 2026-12-21 | Gopeed 套接字隔离及 Hermes 两个方向的跨用户、跨模块拒绝通过，见 §3.22。 |
| R-023 | GPD-T-032 扩展 | Module 重启与宿主重启后常驻实例 | 2026-12-21 | 第 61 轮网关、第 72 轮客户机重启通过，Hermes 第 140 轮网关重启、第 149 轮客户机重启后常驻自动启动通过 |
| R-028 | GPD-T-032 扩展 | 移出应用组、停用、删除三种撤权 | 2026-12-21 | Gopeed 第 47、48 轮通过，Hermes 第 140 轮移组和第 150 轮停用、恢复、删除通过。 |
| R-032 | GPD-T-032 | 应用退出与 IAM 退出 | 2026-12-21 | Gopeed 通过，含第 82 轮传输中退出。Hermes 第 140 轮应用退出及 IAM 主动退出后双层失效通过。 |
| R-043 | GPD-T-032 扩展 | Gopeed 与 Hermes 各跑固定验收项 | 2026-12-21 | 分轮通过。Gopeed 见 §3.21，Hermes 第 140 轮见 §3.22。 |
| R-044 | TestGopeedInstalledPublicRelease --hermes | 两个认证类型不同的 Module 均通过 | 2026-12-21 | 通过。Gopeed 由网关认证，Hermes 还验证应用 OIDC。两者均有五项实机记录。 |

## 6. 文档同步

| 文档 | 需要的变更 | 状态 |
| --- | --- | --- |
| [每用户实例框架设计](../../docs/architecture/user-instances.md) | 随实现把提案改为当前模型 | 已区分当前接入和目标方案（2026-12-21） |
| [Module 开发规范](../../docs/developer/module-development.md) | 实现后把接入规则从设计文档移入，成为正式规范 | 已补模板、授权、策略和应用目录字段，后续随验收更新 |
| [Gopeed 接入方案](../../docs/architecture/gopeed-integration.md)与 Gopeed 需求、计划 | 预配名单改为应用组与自动开通；通用机制改为引用本框架 | 需求与设计说明已改（2026-12-06）；计划和技术文档随 M2 更新 |
| Module manifest 与应用目录的参考文档及英文镜像 | 新声明字段和控制台入口字段 | 已补中英文 Module 开发规范，参考页待核对 |
| 管理控制台用户指南及英文镜像 | Module 页面每用户实例区域 | 已补中英文服务生命周期指南 |

### 3.19 2026-12-20 管理员角色和恢复发布

UINST-R-015、043 的恢复分项在目标工作区锁内重新绑定服务授权并发布。旧部署不作为失败补偿的启动目标。管理员查询沿用 Core 的服务授权、审计和 Provider，应用成员资格与管理角色单独校验。仅在收到请求时执行。Gopeed 详细基线、证据与剩余检查见[模块计划 §72.18](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。UINST-R-044 和两个模块完整联合验收仍未完成。

第 91 至 94 轮在 nans.lan 复验真实目录增删管理员，Core 依次返回 403、200、403。恢复发布通过后，复制的私有配置仍持有旧文件系统编号，准备容器拒绝重新开通。恢复时校验并刷新私有目录编号，保留正常开通的替换检测。首次本机回归误拒无文件挂载的 OIDC 应用，修复后 TestUserInstanceRestoreRechecksAuthority 和备份恢复组通过。

第 95 轮在 nans.lan 用正式构建验证目标工作区自动发布和两个实例重新授权，均保留原编号和令牌。UINST-R-015、043 的该分项通过，清理和宿主基线一致。未覆盖恢复后再次实际下载，UINST-R-044 保持开放。详细结果见上述 §72.18。

### 3.20 2026-12-21 实例 Home 统计与恢复启动

UINST-R-015、043 第 96 轮复验时，恢复后的首次授权成功，但启动因目标没有登记文件访问根目录失败。已增加目标登记检查。Core 的实例用量接口在当前部署下核验会话主体、目标实例归属和文件授权。跨用户查询要求当前平台管理员角色，未授予调整配额或读取任务的权限。基线、实机结果与限制见[模块计划 §72.19](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。

2026-12-21 nans.lan 第 98 轮 UINST-R-015、043 的 Gopeed 空目标恢复启动与 HTTP 续传通过，两个用户重新授权并保留编号。Hermes 的完整联合验收仍未完成，UINST-R-044 保持开放。证据见 [Gopeed 计划 §72.19](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。

2026-12-21 nans.lan 第 116 轮 UINST-R-015、043 的 Gopeed 登记式复制分项通过。空目标恢复两份 Home 和一个共享子卷后，上限分别保持 256、320 和 192 MiB。两位用户的旧会话均被拒绝，重新准入后 HTTP 续传通过。证据及限制见 [Gopeed 计划 §72.20](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。

### 3.21 2026-12-21 Gopeed 固定验收项核对

UINST-R-043 的 Gopeed 部分有以下 nans.lan 实机记录。各轮构建不同，不能视为同一套制品的一次全量验收。原始证据位置及制品摘要见 [Gopeed 计划 §72](../../modules/gopeed/dev-docs/plans/gopeed-module.md)。

| 检查 | 结果和证据 |
| --- | --- |
| 双人隔离 | 第 116 轮双用户下载、私有任务和套接字隔离通过。 |
| 越权拒绝 | 第 116 轮普通用户跨用户查询拒绝。第 122 轮合成身份配真实网关，跨用户任务与文件读写拒绝。 |
| 撤权停机 | 第 47、48 轮移组、账号停用和删除均停机并拒绝原会话，另一用户不受影响。 |
| 重启恢复 | 第 72 轮客户机重启后原任务和手动停止策略保持。预热期间曾返回 503。 |
| 备份恢复 | 第 116 轮保留编号、令牌、文件及限额，旧会话拒绝，重新核验授权后原任务续传通过。 |

Hermes 的对应检查见 §3.22。Gopeed 模块自己的发行条件仍按 GPD-R-053 单独核对。

### 3.22 2026-12-21 Hermes 联合验收

按 UINST-R-007、032、043、044，复用 nans.lan 的一次性 QEMU 客户机。客户机运行真实 Samba AD、LLNG、Traefik、PostgreSQL、Gopeed、Hermes，目录和证书由用例引导，Core 服务入口使用限定工作区和应用的转发器。宿主机证据沿用 `/home/nan/anas-fa-native-20261218.<后缀>/reports/`，本机证据在 `/tmp/anas-uinst-1218/`，均非共享归档。

- 基线为 152d0c0b 加工作区改动。Hermes v0.22.6 仪表盘镜像 ID e9f6e05ca0ec77f935565bfd9f7d28a0ffb125ff22d086f83ad9d645782ceb07，网关 f9f9567e4c681f245ace11f604698a7b5aeeeca937bdd71acec5e5db16105124。anasd 7ccc0533d410dcc64d5b65ca79787581cb903b72952c9d28745d81b6fa01593f。仪表盘使用部署 DNS 和只读 CA 包验证应用自己的 OIDC 请求。
- 第 125 轮 7ho7BeBb 输入 ebdc981fb876197307a25c5809e1a7b99113c7274709e82482fd072cdc84653b，发布失败，客户机清理通过。第 126 轮 IuoUuhxl 输入 f03875664a778dfedf2146c15032da3d935cbd881ea5be4599c0c409fc5ce8dd，双人目录登录和下载通过，Hermes 配置预检失败。记录脚本的日志变量覆盖导致缺少最终 JSON，另查十项宿主基线均一致、客户机目录为空且对应 QEMU 已退出。两轮均未到 Hermes 浏览器检查。
- 配置预检只读取已配置参数，模板标志、管理员组与 TLS 输出在部署阶段校验。第 127 轮 dCRUMcEG 输入 ca661244f1020e2d8ab71082ba545ea0ecebcd87ae308bd0b23741b70e1a2c86，Hook 8693ce4918ae263bc5d671349dfed51c9583bf706086fe4b482d0e1a1920e1fe，runner fd45ddf365165d0fca0e796a39a6b5366bc5bdd149482c87d9c1f5575ba4e6fd。
  本轮在 Gopeed 初始页被 Core 拒绝启动，未执行 Hermes 登录。详见 Gopeed 计划 §72.22。
- 第 128 轮 ViUxaa4A 输入 bd9ccf9218a91ba98c6b9511cdd84f9b0dbd5c1518e4187b4cd99857b43de18a，runner fd810da471673c274be8c1fd76c8426158741a67a8b116882705ebeb70af0e94。两次发布、网关镜像核验及真实浏览器网关登录通过。日志中模块数固定写成 4，本轮实际逐项检查了含 Hermes 的 5 个模块，后续日志使用检查列表长度。Alice 的 /oidc/login 和 /oidc/callback 均为 303，Core provision 返回 503，/auth/login 返回 503。hermes-source.json 摘要 e1ab99d685490f5effe272a0e5cdff0844feea39dd407dbdded12a3b058baeed。UINST-R-007、032、043、044 未通过，待开通修复后复验。第 127、128 轮均正常关机并清理。
- 诊断轮次使用 Git 外 Go overlay 输出固定代码行号，首次发布即发起受限开通请求，随后主动结束，均不算正式通过。第 129 轮 6zYFYWAI 输入 7a09c365280922e97fdadab8ef47f5a655e1eb353e79ce61c4f1892bea7cfc7f，网关容器核验失败，293 ms 返回 503。第 130 轮 aqi89h3Y 输入 9b95f7f1600ae075b0fd93613d7d8d6fe0126de15ddb1611a62f5b6fc91d7f23，发布后等待 20 秒，服务和 Samba 授权核验通过，生成仪表盘 Compose 摘要失败，4002 ms 返回 503。两轮客户机均已清理。使用同版 Docker Compose v2.21.0 独立复现 `gw_priority` 不支持，去掉该字段后配置摘要生成成功。保留内部隔离网和唯一外部出口，并继续核对实际连接成员、地址与只读 CA 挂载配置。
- 第 131 轮 Ug8YNBUT 在 Gopeed 续期中断，见 §72.22。第 132 轮 AC7IMJjM 输入 97b4a4254542e8bb2b4f8a0460a7a5073bf01db8fe0f1a16b546e403e440a5d0，anasd 6729212a5dd6635c61ec44f25c0d182c9ba7c574ff86c82e096d7c083d5b6bdb，runner d9ba36c31ba0257e1c734b3708254824cf7e41323c17ada54e8b29992c893688。五模块两次发布和 Gopeed 浏览器通过，Hermes 首次开通进入 ready，容器已创建，策略接口返回 412，应用登录仍返回 503。两轮清理通过。复核发现保留的网关用旧环境变量中的部署编号，且刷新部署编号的逻辑只处理旧私有文件声明。已将每用户实例纳入已有刷新步骤，Hermes 通过只读目录读取原子更新的编号。保留制品更新及 Hook 连续写入两代编号的单元测试通过。
- 第 133 轮 uO8Sb4dy，输入 393a06ac7e2e1c2ff179d3a4679ebc8e6e64fe31271f684cd11203eedb555fd2。新网关镜像 96a7e7419951eb60097a299bafd7a5d203e592be637523ce8fdd48b15b386132，Hook c775b6fc2f6e92ce028387894d18cf881fef0f3791c2cc8849ad3b980b8e59c4，anasd 9b4ca2e20908ef8e4e8a3060b08d42f7e7fabca333fff54da40abe92af3449f7，runner 9f5f3d782b53bc5d383f518515d863f0f0669836223515ccffe96b81f03fbdb4。已创建并运行仪表盘，应用登录仍为 503。第 134 轮 xEE7rjsw 输入 0d314c2ec23fa804ac9098392a048e8cb37f346ea7aece2035fdcf69e0e1c772，runner 014cdfa61aea457904d90c391cb92a373e576862611645e8a73ac950931d2d40。开通、策略、启动和检查均 200，仪表盘健康，DNS 解析成功，应用访问 OIDC 发现地址时证书验证失败。两轮客户机清理通过。使用相同签发参数在本地执行 OpenSSL 严格验证，原测试根缺少 keyUsage，错误 92。测试根显式添加 CA 约束和签名用途后严格验证通过，应用证书核验保留。共享测试脚本影响 FILEACCESS-T-025、026、027，用例摘要更新不代表这三项单独重跑。
- 第 135 轮 O9cRzNP1 输入 3d3d9389bac7df19cc8cd488faf9f1b20f868e1280c389053c3b2b70020a9001，在 Gopeed Home 用量传输中断。第 136 轮 mdU8G98q 输入 8ac236753f869aa4b8541a6cd64c2fcd51f56ac304f74b346b58ca0b88d97dbf，调整检查次序，所有断言保留。OIDC 发现请求 200，应用登录 302，回调 400，缺少 PKCE 状态。上游只信任本机代理，在动态私网将 Cookie 判为非 HTTPS，网关按预期拒收。仪表盘补丁固定启用安全 Cookie，仍由启动器强制验证 HTTPS 地址，不扩大代理信任范围。上游适配测试 9 项通过。
- 第 137 轮 0OIVVU3f 输入 a5f996618624a286aa782dcd122fecf43d7c8b0fd12bbf637aba156033f09e65，仪表盘镜像 ec9ebf1f1894e5e09ab16b1f5c1d467a3e222bc3cf4c8687f4fff0805f8a7667，runner 与第 136 轮同为 30433a516fa14f31f90d8f2de27f12391ff97394c5d1604847aaef201ff8a36f。UINST-R-007 实际切换 IAM 账号后，应用回调以 Wrong instance owner 拒绝，回调 400、身份读取 401。UINST-R-032 应用退出后两层 401，IAM 主动退出待查。UINST-R-043 双人双回调、本人身份、WebSocket 票据、不同语言设置和伪造身份头隔离通过。两人实例停止后重启网关，无人登录即自动启动，重新登录后设置保留。此项是服务重启，未重启整台客户机。源端浏览器证据在 anas-gopeed-bandwidth-core-release-0OIVVU3f-1，hermes-source.json 为 86d8198d6b51bfc962b438bd09fb92a2a5da3e36bb43aca28c8fc9041567ca7c，hermes-restarted.json 为 694bfe7b4b81e8b2f3b5f42ae4b9eb1e6b974452f6ecf13ff27ac1de6908283d。Home 用量权限依次 200、403、200、403。空工作区恢复在 hostd 重绑阶段失败。仪表盘复用文件引擎目录准备逻辑产生空配置目录，恢复端据此要求出示文件授权记录。已分开目录准备，仪表盘仅创建独立状态目录，未放宽恢复校验。第 135 至 137 轮均清理通过。

第 138、139 轮在 Gopeed 阶段退出，输入与失败证据见 Gopeed 计划 §72.22。第 140 轮 KcdDPAtQ 输入 d33b931b02d799ddb015fdd2d7328c43d88abac6430f7c50b425621f5adea85f，anasd e3536d2064a135aee414bc2fcb7810d258f974a8afe1cc98ae5ae1e1675bf34b，runner 6c720e6cdd3267af455ebce3968cac2b0530f86c17b826b122caf35493279295。使用同一隔离客户机，UINST-R-016 以网关连接成功为对照，分别从另一用户和 PostgreSQL 网络检查连接拒绝。浏览器按 source、restarted、enrolled、restored 交接结果，enrolled 表示恢复后两人已重新登录，浏览器保持原会话直至目录撤权验证结束。仅有 enrolled 不能认定恢复与撤权通过。

第 140 轮 TestGopeedInstalledPublicRelease 通过，耗时 813.98 秒。UINST-R-007、015、016、032、043、044 的检查如下。

- 双方各自完成网关和应用登录，偏好分别为 ja 和 de。切换 IAM 账号访问应用回调返回 400，随后应用身份请求为 401。网关到两个实例可达，另一实例与 PostgreSQL 到对应端点均被拒。
- 应用退出及 IAM 主动退出分别令网关和应用会话失效。网关重启后两个常驻实例自动启动。恢复到空工作区后，容器均为新建，编号和令牌摘要不变，设置仍分别为 ja 和 de。
- UINST-R-028 移除 Alice 的 APP_hermes 后 7.005 秒确认停机，原浏览器的两层请求均为 401，Bob 仍返回 200 且设置不变。停机耗时与会话断言分别观测。
- 正常关机、清理及十项宿主基线通过。远端 KcdDPAtQ 的 native-iam-ui.log SHA-256 为 5e69a018f324d311a0106ccf8a078f5af4bb88057abc1cb6079b6ce2a2488a93，iam-ui-checks.json 为 244e434becb5f80f4661898eddea15057cdf5d218d6f8f3860ea90db9bb514d5。本地 kvm-stack/anas-gopeed-bandwidth-core-release-KcdDPAtQ-1/hermes-restored.json 为 533ced29b9bff8bd019e46898f7bce8fe91fcdeb713e449be7e28de91d898f3a。

- 第 141 轮 3cMSTu3d，输入 2e89fef4ae81dc72d1db9a91a27d2fd8da460e5b63173672506659cea37c6382，runner 37e11468e9aba749b9c1930c497727d6fcfaf5612ade17f0a4b10bea76e3c4b6。应用发布拒绝文件授权结果，未到 UINST-R-023 重启。发现测试提供方仅在备份用例声明 inspect_application，补齐 Hermes 重启场景。仍需复测。
- 第 142 轮 s6vS1b66，输入 54310b6b8b1cce0164040303abfdaebf79aa5b89c12e9c2c736a300a91da3ce0，runner 0bbc6eabd2aa04b2e8724b6a686c93f73e2a4240372e9516e20de04c82a8c5ed。UINST-R-028 停用 Bob 后 7.885 秒确认停机，设置文件逐字节相同，双层会话失效，Alice 仍有访问权。启用 Bob 后网关回调 303，浏览器未确认恢复即请求 /auth/login 返回 403，未执行删除。两轮均正常退出并清理。

- 第 143 轮 E0rBdSKK，输入 5e2ae24bd8c0a6d34865348ee0f9301cfbcfaf8dd0c6822cff75daf1c3edc55c，runner 684995c01465ff9930ab59239d87a29fafe9a9489a4c640b3b3621d76e39d0fa。两代发布、Gopeed 启停及网关重启、Hermes 登录通过。尚未重启客户机，观察器把空的个人策略当作非常驻，后续使用活动部署模板的 ResolvePolicy 计算有效策略。
- 第 144 轮 LOJ8JyuD，输入 0e4b356c1cc5b5cdc06b672212cb1ce2cab31d3c80b34614f4de066809cdb89d，runner f0d4f55533e6921e51a4ea7be9ba4056705c61108ef942a0edb940de9bf0d956。Gopeed 正式入口退出跳转失败，未到账号重启用。两轮均正常关机并清理。

- 第 145 轮 CMaWaLNU，输入 eb80bc25e7ff5027711d90d0826440786f5ce8928e0e881b9de821d18ef4d82a，runner 99169c4f2c9badcdb6d4075b07c6a0867946a2d9b56cd601135df81580dd2443。重启前检查均通过，客户机重启后测试目录服务和文件服务退出，GUEST_BOOT_EXIT=1，已清理。暂存的 directory.sh 没有恢复分支；仓库内旧分支也不支持公共共享。后续使用仓库脚本，读取原加入域密钥和原共享配置，核对已初始化标志，启动 Winbind 与 SMB，不重新加入域或改 ACL。

联合复测使用 GPD-T-037 中的三种 Hermes 参数。浏览器继承同轮正式入口的 ANAS_ORIGIN_UI_EVIDENCE 和代理，ANAS_HERMES_PHASE 对应 source、restarted、restored。客户机启动验证只需 source，后续由 gopeed_boot_owner.py 检查新启动编号。账号场景在 restarted 之后先以 disabled 阶段写入 enrolled，再复用上下文观察停用。重新启用后以 restored 阶段核对拒绝、错误 CSRF 拒绝及本人点击确认，写入 reenrolled，再复用该上下文观察删除。客户机等待 /fixture/hermes-阶段.ready 对应的同名 JSON，外侧观察器只传无凭据结果。任一断言失败或缺少最终关机清理均不能通过。

第 146 至 148 轮未到重启或撤权检查，失败证据见 Gopeed 计划 §72.22。第 149 轮 1MlvUvsZ，输入 9bc9f69c99dbe1ebf525954cf71d4f7e925912254ec32459cd83acd2579c23d3，runner 83ce6aab4e3982de32f86084501490751d2850d560459d619cdf493c98126506，anasd 同第 140 轮。UINST-R-023、024 通过。客户机启动编号由 6b8c107b 变为 e8cdba9e，TestGopeedAfterGuestBoot 用时 68.27 秒。两个 Hermes 实例的 Docker 重启策略均为 no，重启后无人登录时原容器均启动，实例编号未变。Gopeed 常驻用户原任务完成且内容匹配，手动停止用户未启动。正常关机清理，十项基线通过。native-iam-ui.log SHA-256 为 a4a3e2856e0268a5ec7bea29c3741207c352391a9a63db23212eec8c54541997，iam-ui-checks.json 为 ba7753d6d297eacaa3a31dbd8b7c56c4439ddfe8ae31059112ce69b15db2bf73。

第 150 轮 Y8JwpSJS，输入 c70f40d5b4348e588fc75a3a26f8bd0c8c0f8f19cbb49ca1f99f6adb38e102ae，runner 同第 149 轮。TestGopeedInstalledPublicRelease 通过，用时 821.20 秒。UINST-R-028、029、030 的账号场景通过。恢复到空工作区后停用 Bob，7.404 秒确认停机。重新启用后在原浏览器之外新登录，未确认前请求和无效 CSRF 均为 403。点击“确认恢复”返回 204，两层登录后本人仍为原编号、令牌摘要及设置。删除该账号后 8.690 秒确认停机。两次均确认旧浏览器的两层请求返回 401、偏好文件不变，Alice 的身份接口 200 且偏好仍为 ja。十项宿主基线一致，正常关机清理。native-iam-ui.log SHA-256 为 5a74c5e92079cbc3b7343b634ebef4da2661e259f89570604ef85d589733421d，iam-ui-checks.json 为 244e434becb5f80f4661898eddea15057cdf5d218d6f8f3860ea90db9bb514d5。竞态检查见本机 race150.log，覆盖共享框架、Hermes、Gopeed 认证、服务和网关。未将 Gopeed 发布结论并入框架通过记录。

### 3.23 2026-12-21 共享转发复核

- UINST-R-002、014。核对 Core 的 user_instance 系列实现和 internal/userinstance，共享代码不按 Gopeed 或 Hermes 名称选择实现。两个服务启动时读取 Core 只读登记快照，均以受限客户端查询策略和控制实例。新会话按认证主体申请开通，网关不写独立的归属登记。
- UINST-R-041。复核发现 Hermes 单独构造 ReverseProxy，重开 M1 转发检查。共享网关现在统一创建 Unix 和 TCP 反向代理，固定拨号地址，过滤身份、转发、认证和路由头。应用层保留 IAM 重定向、Cookie 和退出逻辑。新增合法与非法跳转、两种方向的头过滤测试。proxyrace152.log 记录共享包、Hermes、Gopeed 网关与认证竞态检查通过。实机复测使用新镜像。
- UINST-R-042。保留 Gopeed 全部适用判据。旧的预配及内核带宽池逻辑已按已确认的需求调整，未把 Gopeed 发布检查折算成框架测试。

### 3.24 2026-12-21 个人目录改名

GPD-R-005 的实例控制路径已接入停机核验和挂载重建。复用已有工作区锁、登记和令牌，文件提供方保留中断记录。待验证真实双用户身份变化与恢复。

第 152 和 152b 轮重建通过探针，宿主比对未通过。第 158、159 轮使用第 98 轮镜像预检现有实例的 visit 和 activity 恢复路径，前者遇到 Winbind 用户记录核验失败，未到达后者。证据及摘要见 Gopeed 计划 §72.24。UINST-R-041 仍需验证重建后的正式镜像。

### 3.25 2026-12-21 共享代理与改名复测

第 152、152b 轮仅外部 cuejar-test 容器变化，用户确认后复核快照、QEMU 和资源回收通过。证据及判定条件见 Gopeed 计划 §72.25。

第 156 轮 v8ZaFaA4 通过，使用第 152b 轮 Gopeed 和新版 Hermes 网关镜像 f6ad688fb31c172fcc421930e7cc8c3bfb0027337302a26554bb81de8aa17080，网关归档 6aaa747378dea76d99b8493780ea80f533d782967173430c39422a4b634752d9。UINST-R-041 两种转发复测通过，关闭 M1 共享代理复核。UINST-R-043、044 的 Hermes 双人双层登录、错配拒绝、网络隔离、重启、恢复、停用和删除通过。Bob 停用和删除后分别在 7.77 和 8.75 秒停止，设置保留，另一人可用，重新启用后本人明确恢复。第 156 轮 native-iam-ui.log SHA-256 4a085959cbf9651cc74b1d37249e0d15176ffff26c2f44a8c0ada6e0cf9d4db5，十项基线及回收通过。

第 161 轮 CyOWIHB9 的两人改名、新人复用原用户名及失败后并发重试通过，见 Gopeed 计划 §72.25。第 155 轮管理员核验超时需保留，未签署 Gopeed 发布。

第 157 轮 vSr81xE7，UINST-R-043、044 重启分项通过。Hermes 两人无人值守启动，Gopeed 保留常驻、手动停止及原任务。第 163 轮双人容量与 OIDC 反例通过。第 162 轮改名停机后访问 503，重新打开改名复核。输入、制品及日志见 Gopeed 计划 §72.26。

第 164 轮 gf6i1OSK，恢复后第一人续期在容器阶段返回 503。第 167 轮 cu7lDgxc，选择性发布及策略记录改名保留两人归属。第 168 轮 L9pYErzH 诊断运行通过 UINST-R-012 开通计数分项及两人改名，未复现意外 503。制品、分项结果和限制见 Gopeed 计划 §72.26。

### 3.26 运行人数核验

第 169 轮 cWQ8LIK4 发现 Gopeed 调低运行上限时只核验了登记人数。冻结模板新增可选的 max_running_users。已声明的上限必须在激活前与运行实例数比较，超过时拒绝切换，沿用现有锁和 Docker 状态检查。详见 Gopeed 计划 §72.27。UINST-R-012 的运行内存预算检查与这项发布前核验分别记录。

第 170 轮 yN5xUAOS，使用未插桩程序复测。UINST-R-012 第四人触限在故障、停止、禁用状态均返回 409。开通冲突解除后的并发重试保持同一编号。保留早期间歇性 503 待查，证据见 Gopeed 计划 §72.27。

第 172 轮 4Gm7BMXB，GPD-R-032 发布前两种人数限制拒绝均通过，容器代次与原授权保持，128 MiB 任务逐字节一致。新版 Hook 和 Core 证据见 Gopeed 计划 §72.27。

第 174 轮 QfBVjTts 在新制品上复验 UINST-R-012 的开通冲突重试、故障及停止和禁用实例计数，原编号和文件保留。第 175 轮 2qSwcEnF 验证 HTTP 在途保护、静默停机与本人唤醒。第 181 轮 PirDi9P4 的预配实例零上传保活通过，后续接收端未收到足量数据。具体制品、失败与证据见 Gopeed 计划 §72.28、72.29。

第 186 轮 UQcHKhAZ，预配双实例的 GPD-R-015、016 做种保活与 HTTP 对照停机、实际上传、手动停止和两次重启通过。GPD-R-019 维护拒绝仅完成本地测试。详见 Gopeed 计划 §72.29。

第 187 轮 i0qK9FTi，GPD-R-014 同人并发唤醒、重新准入时并发启停和旧代次保护的隔离客户机运行通过。应用实际运行，身份签发使用夹具，详见 Gopeed 计划 §72.30。

### 3.27 升级切换期间断电

Gopeed 计划 §72.31 记录第 188 至 191 轮原始基线与证据。第 191 轮 zrDmexv3 在停旧服务、启动新服务之前中断隔离客户机，原盘重启先核验旧部署，再显式重试 apply。新网关和引擎、两人实例编号、令牌、任务、原文件及四个旁观容器验证通过。此结论限于两套采用新版实例规则的制品。第 189 轮第二人续期返回 503，发生在切换之前，保留为 GPD-R-018 未解决问题。

### 3.28 健康检查失败后的名额与再次访问

2026-12-21，第 193 轮在网关重启后复现健康检查超时、恢复后仍拒绝原任务。共享生命周期改为在未核验时重新查询实际实例，已核验请求继续复用，无新增后台轮询。第 194 轮核验失败期间八次探测、零转发，恢复后复用原任务和代次，另一实例保持停止。共享控制、Gopeed 和 Hermes 相关五包竞态检测通过。第 192 轮连续发布未复现之前的续期 503，问题仍开放。基线、范围和证据见 Gopeed 计划 §72.32。

2026-12-22，第 195 轮重建发行镜像，第 196 轮用镜像内的网关及引擎复测同一场景通过。身份仍使用夹具，详见 Gopeed 计划 §72.32。

### 3.29 续期、维护与后台工作

2026-12-22，第 202 轮在隔离客户机保持 Compose 标准输入打开，复现文件核验超时及两种 503 登记状态。Core 对环境变量传参的文件请求显式关闭交互，第 204 轮同样条件下 72 次调用、六次续期通过。历史现场缺少输入管道证据。第 205 轮核对配置事务、网关停机和备份锁阻止开通，恢复后两人重新准入并续传。第 207 轮覆盖普通退出后的校验及解压。基线、失败轮次和证据见 Gopeed 计划 §72.33，未据此签署框架联合验收。

第 209 轮确认普通退出后磁力链接解析跨越四秒静默窗口，原实例完成下载。第 208 轮个人设置页失败，第 210 轮拆分保存及刷新观察后正式入口 23 项通过。恢复前后共六次续期均返回 200，旧会话拒绝，两份 Home 与共享目录配额恢复，原任务续传。第 208 轮的失败步骤仍无法回溯。详见 Gopeed 计划 §72.33。

第 218 轮整模块停止和卸载后两人旧授权均不能唤醒，流被中断，实例持久状态和文件留存。第 219 轮在新发行镜像完成恢复和续传。两轮共十次正常续期均返回 200。停止或卸载期间请求开通的预期 503 单独记录。证据见 Gopeed 计划 §72.35。
