---
doc_type: plan
status: implementing
created: 2026-10-24
updated: 2026-12-27
---

# 管理控制台界面改版实施计划

范围与验收依据见[要求](../requirements/console-redesign.md)，机制见[设计](../../docs/architecture/console-redesign.md)。

## 2026-12-27 回滚提交时重新验证身份

- 现状：控制台此前只能预览回滚，执行仍在宿主 CLI；`POST /actions/rollback` 可以执行，但只校验影响确认，不要求 step-up 证明。用户确认回滚属于 `CONSOLE-R-117` 的高危操作。
- 服务端：控制台会话执行回滚必须提交 `step_up_proof`，缺失返回 428 `step_up_required`。证明动作为 `deployment.rollback`，绑定会话、工作区、目标部署、当前部署、预览摘要和受保护变更，最长 5 分钟、单次。预览不要求证明。
- 证明复用 Module 命令与查看管理员密码的消费方式，在创建任务前核对并消费。创建任务随后失败时证明已作废，需重新输入密码。同一 `Idempotency-Key` 重试时证明不计入请求摘要，仍返回原任务。
- 控制台：点“预览回滚影响”立即打开对话框，显示影响并要求输入工作区名称，点“回滚部署”后才弹出密码框，取得证明后立即提交。密码错误或取消时保留预览，影响变化时要求重新预览。通过身份服务登录时不弹密码框，检查近期认证。
- 不变：`anas rollback` 经 anasd 本机 socket 以终端命令任务执行，不经过该接口；本机 socket 直接调用该接口也不要求证明。回滚接口只在完整状态开放，首次部署不涉及。
- 已确认：用户接受回滚预览不签发 confirmation，以完整影响确认加执行时新签发的证明代替；证明在创建任务前消费，与任务创建不是原子的。`CONSOLE-R-115` 已注明。
- 验证：`internal/api/httpapi/deployment_lifecycle_routes_test.go`、`internal/terminalrelay/policy_test.go`、`web/src/deployment/WorkspaceDeployment.test.ts`、`web/src/api/lifecycle.test.ts`（模拟服务）。未上真机。
- [ ] 在 nans 从控制台预览并执行一次回滚，核对密码时机、任务结果与审计记录。

## 2026-12-27 选择 Gopeed 时命令行修改配置失败

- 根因：主机装有 anasd 时，命令行经 anasd 以 root 执行，所以 nan 和 sudo 结果相同。已有活动部署时 `anas config set` 会立即生成并激活新部署，其中包括各 Module 的 `render_env`。Gopeed Hook 在该阶段拒绝 root，并把所有失败都写成同一句 `invalid Gopeed Hook configuration or binding`。控制台部署改用登记的工作区所有者，因此成功。与凭据目录或 anasd 注入的绑定无关。
- 实证：在 nans 用同一份虚构请求运行已部署的 gopeed 0.1.0-r2 Hook，uid 1000 退出 0，root 退出 2 并输出上述错误。
- 修复：`config set` 和 `apply` 以 root 执行且涉及 Gopeed 时，复用控制台的所有者子进程，身份取工作区目录属主。需要确认的操作不能中途询问，未加 `-y` 时拒绝。所有者为 root、不能使用 Docker 或 Module 不在缓存中时，以 `owner_unavailable` 说明原因。
- 先前“重启、回滚可能被拒绝”的疑点经读码成立，控制台也受影响：重启先停止容器，再以 root 执行 Gopeed 的 `runtime_restore`，因此整体重启会留下全部停止的应用。启动、重启和回滚已改用同一子进程，在停止容器之前切换。
- 仍以 root 准备 Gopeed 的入口：`anas render`、`anas build`、备份恢复，以及涉及 Gopeed 的凭据轮换。本次只把 Hook 错误改为说明原因和替代办法。Hermes 的 Hook 同样拒绝 root，但控制台只为 Gopeed 切换身份，未处理。
- 验证：`internal/runner/owner_operation_test.go`（模拟 root 与子进程）。Linux 子进程只做了编译和静态检查，未上真机。
- [ ] 用新安装包在 nans 以 nan 和 sudo 执行 `anas config set`，并从控制台和命令行重启 Gopeed、整体重启、回滚。

## 2026-12-27 重新验证身份改到提交应用时

- 根因：服务端的计划接口在完整状态强制要求 step-up 证明，把证明写进计划确认，并把确认有效期压到证明的到期时间。因此只看计划也要密码，查看超过 5 分钟后只能重新生成计划并再次输入密码。
- 修复：计划接口不再接受 `step_up_proof`。计划确认仍绑定主体、会话、动作、工作区、目标、配置版本和计划摘要，完整状态有效 15 分钟（原最多 5 分钟），没有证明不能使用；首次部署仍为 5 分钟。
- 应用接口在创建任务前核对证明与当前会话、目标和计划摘要，再与确认一起原子消费。证明仍最长 5 分钟、单次，没有登录后免密时段。
- 控制台在“确认并提交 apply”的确认框之后才弹出密码框，取得证明后立即提交。密码错误或取消时保留计划；校验期间取消则不提交。计划在查看期间变化时提示重新生成。
- 同一 `Idempotency-Key` 重试时，证明不计入请求摘要：响应丢失后重新输入密码仍返回原任务，不重复部署。
- 通过身份服务登录时不弹密码框，近期认证同样改在提交应用时检查。首次部署与查看本地管理员密码的流程不变；回滚见上文“回滚提交时重新验证身份”。
- 验证：`internal/api/httpapi/deployment_routes_test.go`、`internal/consolejobs/store_test.go`、`web/src/deployment/WorkspaceDeployment.test.ts`（模拟 API）。未上真机。

## 2026-12-26 PostgreSQL 维护成功后清除维护意图记录

- 根因：维护改动数据前，`recordPostgresMaintenanceIntent` 在当时生效的部署上写入 `failure` 与 `postgres_maintenance_target`，用于阻止旧制品启动。激活成功时只清除新部署自己的 `failure`，旧部署转为 `previous` 后记录仍在，API 与命令行继续返回它。
- 影响：维护意图只从当前生效的部署读取，因此残留记录不阻止回滚预览或执行。例外是回滚到该部署时，若进程恰好在写入 `active.yml` 之后、清除该部署记录之前中断，会被误判为维护未完成。
- 修复：`active.yml` 与新部署状态都写入后，`clearCompletedPostgresMaintenance` 清除已被取代的部署上、目标部署已有 `verified_at` 的维护意图；其他失败记录和数据恢复标记不变。维护失败、中断或目标未验证时仍保留，重试条件不变。
- 已有残留记录由下一次成功的应用或回滚清除，无需手工改状态文件。清除失败不影响已生效的部署，下次再清除。
- 验证：`internal/runner/postgres_maintenance_test.go` 与 `deployment_application_test.go`（模拟 Docker）。未上真机。

## 2026-12-26 应用不再启动手工停止的 Module

- CONSOLEUX-R-070。单元测试通过；真机只验证了应用时保持停止并警告（见下表 .13），依赖拒绝、回滚和失败恢复未上真机。根因：具名停止只执行 `docker compose down`，没有留下记录；`active.yml` 只在整个部署停止时写 `runtime_status`。改时区会改变 `ddns_updater` 的制品摘要，激活因此把它列入启动范围。
- 修复：`active.yml` 新增可选字段 `stopped_modules`。具名停止成功后记录实际停止的 Module（含依赖方），启动或重启前清除。`startDeployment` 统一跳过记录中的 Module，因此应用、回滚、失败恢复和 PostgreSQL 维护后的恢复启动都遵守；任务和命令行显示 `stopped_modules_skipped` 警告。激活后的容器状态与临时目录检查不再包括这些 Module。
- 其他 Module 依赖已停止的 Module，或 PostgreSQL 提供者已停止而本次需要维护时，在改动容器前以 `module_dependency_stopped` 拒绝，任务显示原因。
- 不变：不带名称的整体停止不写记录，之后的应用仍恢复其余 Module。
- 验证：`internal/runner/stopped_modules_test.go`（模拟 Docker）。未上真机。

## 2026-12-26 nans.lan 真机复验（anasd 0.0.0-native.20261225.10 至 .12）

工作区 `/srv/anas`，21 个 Module 全选（含 Gopeed），基础域名 `nas.hlong.wang`，Cloudflare DNS，开启国内镜像加速。源码为本地未提交工作树，Module 来自官方目录。原始任务记录在主机 `/var/lib/anas/console/jobs.jsonl`，未入库。

| 版本 | 项目 | 结果 |
| --- | --- | --- |
| .10 | 全选首次部署 `20261225T174931Z-b392dd8a` 激活，32 个容器均来自 CNB 镜像，通配证书签发至 2027-03-25 | 通过；`anas_user_portal` 反复重启，手工把 `data/user_portal` 改为 root:root 后健康（见“用户门户反复重启”） |
| .10 | 基础域名锁定、密码至少 8 位提示、Module 列表与详情的访问链接、VersityGW 停止与启动（依赖不重启）、网络、宿主、访问与证书、审计、备份、概览各页 | 通过 |
| .10 | 经 Traefik 9000 端口探测 auth、collabora、git、lam、photos、portal 返回 200，其余跳转登录，s3 返回 403；Nextcloud Office 的 `wopi_url` 指向 Collabora | 通过 |
| .10 | 时区 UTC 改 Asia/Shanghai 后应用，任务 `job_0c0c22c51ce1920c09646d63919e7386` | 失败：`postgres_recovery_coverage_incomplete`（见“修改时区无法应用”） |
| .11 | 同一变更重试，任务 `job_d86a6db76f8e3d60c624f2e60ea24ffe`，部署 `20261226T064850Z-a4a0823b` | 通过；走完整维护，约 6 分钟，产生快照 `20261226T065000Z-0b55b93f`；重复的动态 DNS 警告只出现一次 |
| .12 | 时区改 Asia/Tokyo，计划页无 PostgreSQL 维护提示；任务 `job_2893fce55f6a316983475fc43ce12bfa`，部署 `20261226T090232Z-ab8a8182` | 通过；约 4 分钟，未产生新快照，容器逐个重建而非全部停止，postgres、nextcloud、traefik 显示 JST，auth、git、photos、portal、collabora 返回 200 |
| .13 | 两个动态 DNS Module 按名称停止后，时区改回 Asia/Shanghai；任务 `job_ddda17e6d34cb2965232d0199ddaaac4`，部署 `20261226T195353Z-80557b7e` | 通过；约 4 分钟，`ddns_go`、`ddns_updater` 保持停止并有 `stopped_modules` 记录和跳过警告，未产生新快照，`index.yml` 中 `b392dd8a` 的维护意图记录已自动清除，postgres、nextcloud 显示 CST，auth、git、photos、portal 返回 200 |
| .13 | 概览“最近部署”显示当前生效部署；部署历史 `previous` 显示“历史部署”，仅其提供“预览回滚影响” | 通过 |
| .14 | 以 nan 执行 `anas config set --defer global.timezone Asia/Tokyo` 后 `anas apply -y`（经 anasd 切换到工作区所有者）；部署 `20261226T204426Z-f9f9c321` | 通过；约 5 分钟，未产生新快照，两个动态 DNS Module 保持停止并有跳过警告，postgres 显示 JST，auth、git、photos、portal 返回 200；控制台的新密码时机、重启与回滚未在真机执行 |
| .14、.15 | 控制台生成计划不要求密码；计划生成 5 分多钟后点“确认并提交 apply”才弹密码框。.15 上时区改回 Asia/Shanghai，任务 `job_9dfc91fe9b2e089da4cf87fae3d6ec10`，部署 `20261226T212319Z-7166bc4e` | 通过；约 5 分钟，未产生新快照，动态 DNS Module 保持停止，postgres 显示 CST，auth、git、photos、portal 返回 200 |
| .15 | 控制台回滚：预览不要求密码，点“回滚部署”并输入工作区名后才弹密码框 | 通过；任务 `job_39dc09dadba2acfbbff3716c0411b671` 约 4.5 分钟，回到 `20261226T204426Z-f9f9c321`，未产生新快照，Gopeed 重启后健康，动态 DNS Module 保持停止并有跳过警告，postgres 显示 JST，auth、git、photos、portal 返回 200 |
| .16 | 控制台回滚：点“预览回滚影响”立即弹出对话框（目标与当前部署、在框内输入工作区名），密码框显示“将回滚到部署…当前生效的部署…”；任务 `job_04b66d5ff69759acdf54716d456dfc43`，回到 `20261226T212319Z-7166bc4e` | 通过；约 4 分钟，未产生新快照，动态 DNS Module 保持停止，postgres 显示 CST，auth、git、photos、portal 返回 200；提交应用的密码框说明未在真机查看 |
| .17 | 安装 | 通过；未做功能验证，随即被 .18 取代 |
| .18 | 禁用 `ddns_updater`、`oauth2_proxy` 后应用：计划只列两项移除，无 PostgreSQL 维护提示；密码框显示“将应用部署计划 21f74f6f1656…，受影响的 Module 数量：2”；任务 `job_38a852a9cedd57600078305b8f1a645c`，部署 `20261228T203028Z-112bac77` | 通过；约 90 秒，未产生新快照，未全量停止（traefik、nextcloud、forgejo、immich 等未重建），只重建 postgres、mariadb、llng、samba_dc、user_portal；postgres `.env` 中 `ANAS_FORWARD_AUTH_MIDDLEWARE` 消失；auth、git、photos、portal 返回 200，nc 返回 302 |
| .18 | 重新启用 `oauth2_proxy` 后应用：计划只列一项新增，无维护提示；任务 `job_313a6641b8eec325ff40a928554d1712`，部署 `20261228T203919Z-2d32dab8` | 通过；约 90 秒，未产生新快照，未全量停止，postgres `.env` 中 `ANAS_FORWARD_AUTH_MIDDLEWARE` 恢复；任务给出激活警告“user_portal、meshcentral 有不健康容器”（`CONSOLEUX-R-069` 首次在真机出现）；user_portal 随后健康，meshcentral 持续不健康（见下） |
| .18 | 计划确认 15 分钟过期后提交（两次） | 被拒绝，未产生应用任务；提示为“配置或部署计划已变化，请重新生成计划”，未说明是过期 |
| .19 | 禁用 Gopeed（11 项已保存设置）→ 应用 → 启用 → 生成计划 → 应用：禁用对话框显示“数据目录和已保存的设置都会保留”；禁用后 `modules.gopeed` 保留 11 项设置并标记 `enabled: false`；移除任务 `job_b1f34b096ee14f20d81ab8a20c60fcc9`、部署 `20261229T120824Z-84d9f375`；重新启用后未重填设置即生成计划（仅新增 gopeed）；新增任务 `job_aa1248440a3d5cce5d90484c85023478`、部署 `20261229T121803Z-759de64f` | 通过；两次应用均未重建 PostgreSQL、无新快照，应用后 Gopeed 健康、无不健康容器。带密钥设置的 Module 与“被依赖时禁用失败”未在真机验证 |

未在真机执行：改其他全局设置时计划出现维护提示；激活时对反复重启容器的警告（只有模拟 Docker 的单测）；user_portal r3（未发布）。

真机发现、尚未修复：

- [ ] `ddns_updater` 与 `ddns_go` 看到的出口地址不同，每 10 至 15 分钟轮流改写同一组 A 记录；现有警告称“通常一致”，措辞偏轻（措辞已修复，未真机验证：警告写明两者会互相覆盖记录，应只启用一个或管理不同的域名；该警告只有英文，由 Runner 生成）。`ddns_updater` 还显示 unhealthy（未处理）。
- [x] 应用会重新启动手工停止的 Module（`ddns_updater` 三次应用后均被启动）。已修复，未上真机，见“应用不再启动手工停止的 Module”。
- [x] 部署历史把状态 `previous` 显示为“失败”；概览“最近部署”显示未应用的 `ready` 记录。已修复，未上真机。
- [ ] 失败提示不会自动消失，并遮住“保存并生成计划”按钮。已修复，未真机验证：通知 6 秒后离开角落，失败通知移到页面顶部，按 CONSOLEUX-R-016 保留到关闭。
- [ ] 任务进度先显示 99% 再回落到真实进度。已修复，未真机验证：服务端百分比按阶段计算，每阶段重新开始；控制台运行中改为显示当前步骤，结束后才显示百分比。
- [ ] Module 详情页加载需 6 至 10 秒。已修复，未真机验证：状态查询逐个 Module 执行 `docker compose ps`，且详情页先后触发两次；另每次都从远端下载目录。现改为最多 8 个 Module 同时查询，控制台的目录缓存 5 分钟。本机模拟 16 个各 0.2 秒的 Module，由 3.8 秒降到 1.0 秒，验证见 `internal/runner/runtime_status_test.go`。
- [ ] 命令行只读命令（如 `anas deployments list`）也生成“终端命令”任务和审计记录（已修复，未真机验证：`status`、`deployments`、`issues`、`plan` 不再产生任务和审计记录，`TERMINAL-R-013` 已按用户确认修订）；审计事件筛选只支持完全匹配（已修复，未真机验证：操作者与动作按包含匹配，不区分大小写）。
- [ ] 任务抽屉跨页面保持打开并在操作后自动弹出（已修复，未真机验证：不再自动打开，切换页面即关闭；CONSOLEUX-R-015 已于 2026-12-30 经用户确认改为不自动打开）；失败部署仍提供“预览回滚影响”（已修复，未真机验证：服务端也以 `rollback_target_not_activated` 拒绝从未激活过的部署）；部署页“类型化部署计划”“确认并提交 apply”中英混排（已修复，未真机验证）；登录后立即生成计划仍要求重新验证身份。
- [ ] forgejo、versitygw、user_portal、immich_valkey、nextcloud_redis 镜像没有 tzdata，设置时区后 `date` 仍为 UTC，对应用的影响未核实。
- [x] 选了 Gopeed 的工作区上，命令行 `anas config set`（nan 和 root）以 `gopeed hook render_env: exit status 2` 失败，配置未改。已修复，未上真机，见“选择 Gopeed 时命令行修改配置失败”。
- [x] 重新验证身份的凭证 5 分钟过期且绑定计划：生成计划后超过 5 分钟再提交应用会被拒绝，需重新生成计划并再次输入密码。已修复，未上真机，见“重新验证身份改到提交应用时”。
- [x] 点“预览回滚影响”后预览出现在页面底部，页面不滚动过去，看起来像没有反应。已修复，.16 真机通过：预览改在对话框中显示，打开时即有加载提示，关闭后焦点回到原按钮。
- [x] 重新验证身份的密码框未说明动作与目标，输完密码就直接执行。已修复，回滚密码框 .16 真机通过，应用密码框未上真机：回滚显示目标与当前生效的部署 ID，提交应用显示计划摘要短码和受影响 Module 数量，查看本地管理员凭据显示 Module 与账号。
- [ ] 应用开始时 anasd 日志出现 `HTTP publication paused: context deadline exceeded`，原因未查。已修复，未真机验证：不是缺陷。应用持有工作区锁期间，anasd 每 3 秒一次的 HTTP 发布核对最多等 2 秒就跳过本轮，已发布路由不变；只改日志措辞。
- [ ] PostgreSQL、LLNG 被重建后 MeshCentral 不恢复：先因 `ENOTFOUND anas_postgres` 内部重启，重启时 LLNG 尚未就绪，OIDC 发现返回 404 后被永久禁用，健康检查持续 503，需手工重启 Module（.18 第二次应用后出现）。已修复，未真机验证：OIDC 发现连续失败时服务进程退出，由 MeshCentral 自带父进程每 5 秒重试，直到 LLNG 就绪；需重建 MeshCentral 镜像后在 nans 复现验证。
- [x] 禁用 Module 会清掉它已保存的设置（已修复，.19 真机通过，见“禁用 Module 时保留设置”）：`ddns_updater` 禁用再启用后生成计划报“DNS 服务商的设置不完整…needs zone_identifier”；禁用对话框只说“数据目录保留”，未提示设置丢失。nans 上 `ddns_updater` 因此保持未选择。
- [ ] 计划确认过期后提交，提示“配置或部署计划已变化”，应说明已过期。已修复，未真机验证：控制台在要求密码前按到期时间判断，并识别错误码 `plan_expired`；服务端先于重新验证身份的证明检查到期时间，返回 409 `plan_expired`，计划已变化的错误码不变。
- [ ] Module 列表页没有启用/禁用入口，只在详情页；列表页“更新已选 Module”紧邻且无确认，点击即创建更新任务。已修复，未真机验证：列表每行与详情页共用启用/禁用组件，更新前列出 Module 并确认。
- [ ] `POSTGRES_ADMINER_URL` 列为无害变量（.18）未在真机验证：需改 Traefik 端口才能触发，会改变所有服务地址，未执行。

## 2026-12-29 禁用 Module 时保留设置

- 根因：`SetModuleEnabled` 禁用时删除整个 `modules.<name>`，敏感参数随之移除；重新启用只写入空对象。
- 修复：禁用改写已有字段 `modules.<name>.enabled: false`，启用时删除该字段，密钥不换位置。已禁用 Module 的设置不进入环境变量、不参与校验，列表显示为“可用”，应用前可直接重新启用。
- 行为变化：仍被其他已启用 Module 需要时，禁用以 `config_candidate_invalid` 失败并显示原因。以前显示成功，但它仍作为依赖运行且设置丢失。锁定的动态 DNS 实现被禁用时，改用用户已启用的另一个实现。
- 验证：`internal/runner/module_management_application_test.go`、`dynamicdns_test.go`、`web/src/config/model.test.ts`。2026-12-29 nans .19 真机通过（Gopeed，见真机复验表）。

## 2026-12-26 只改时区不再触发 PostgreSQL 维护

- CONSOLEUX-R-067、RDBEXT-R-022、RDBEXT-R-033、RDBEXT-R-037。用户确认：修改无害配置不应触发全部停机、恢复点和镜像归档。
- 版本、修订不变，两次部署都没有本地构建镜像，且磁盘上两个已渲染制品只有 `.env` 的 `TZ` 不同时，按普通配置变化处理。制品缺失或与记录摘要不符、其他任何差异以及备份恢复仍走完整保护。
- 时区写入每个 Module 的 `.env`，因此应用时各 Module 的容器仍会重新创建，但不再等待快照和镜像归档，也不再要求 Btrfs。
- 只差时区的历史部署现在也可以回滚，此前会以 `postgres_restore_required` 拒绝。
- 计划在 `module_plans` 的 `postgres_maintenance` 中说明将停止全部 Module 并创建恢复点，命令行和控制台部署页（8 种语言）均显示。计划阶段不渲染制品，按版本、锁摘要、绑定和设置预判；只改了 PostgreSQL 所依赖 Module 的设置时显示“可能”。
- 局限：主机网络探测值变化、命令行 `apply --build` 同时改时区，以及改时区时当前部署的 PostgreSQL 制品与记录摘要不符，计划不会预先提示，应用时仍按完整保护执行，均为 RDBEXT-R-037 的例外。2026-12-27 起，PostgreSQL 依赖的 Module、可向它提供变量的 Module 及其依赖增减、升级或改设置时，计划提示“可能”；可能误报，未上真机。
- 2026-12-27 用户确认，`ANAS_FORWARD_AUTH_MIDDLEWARE` 与 `TZ` 同样按无害变量处理。它只决定 Adminer 的 Traefik 标签，因此增减 `oauth2_proxy`、升级或设置它及身份服务不再提示“可能”，也不触发维护。Traefik 和 lego 是 PostgreSQL 的直接依赖，仍会提示。仅本地验证，未上真机。
- 2026-12-27 用户确认，`POSTGRES_ADMINER_URL` 也按无害变量处理。它只是控制台打开 Adminer 的链接，数据库不读取。用官方 Module 在本机渲染核对：只改 Traefik 的 `base_port` 时，PostgreSQL 制品只有这一行不同，应用不再要求维护。计划仍提示“可能”：计划阶段不运行 Hook，无法确定 Traefik 或 lego 的变化只影响这一项。未上真机。
- 真机复验见下节“nans.lan 真机复验”：只改时区已通过。改其他全局设置时计划出现维护提示这一项未在真机执行。

## 2026-12-26 首次部署成功但用户门户反复重启

- CONSOLEUX-R-066。nans 部署 `20261225T174931Z-b392dd8a`（21 个 Module，含 Gopeed）于 18:04:22Z 激活并写入 `verified_at`，而 `anas_user_portal` 自 17:59:02Z 起一直重启，日志为 `unsafe portal data mount owner or mode`。该次部署的门户不可用，全选组合仍未通过。
- 根因在已发布的 user_portal 0.1.0-r2 Hook：未启用服务接口时，它在 `render_env` 预建 `data/user_portal/service-client`，父目录随之归 Hook 进程身份。选择 Gopeed 时 Hook 以工作区所有者（1000:1000）运行，门户镜像只接受 root 或 65532 的数据目录，因此拒绝启动。root 执行时目录归 root，不会触发。镜像检查用于拒绝其他用户拥有的门户数据，保持不变。
- 工作树已有修复：Hook 改用 `runtime-state` 下的 `disabled-client`，数据目录由 Docker 创建、容器初始化。尚未发布，nans 使用官方目录，无法验证。未在 core 增加改属主的特例：Gopeed、Hermes 的数据目录必须归工作区所有者，core 无法统一改为 root。
- 已存在的 1000:1000 目录不会随重新部署或 Module 升级修正，需在主机上把 `data/user_portal` 本身改为 root:root 0700 一次。
- 同类排查：mail 的 Hook 也预建 `data/mail/service-client`，但容器分别挂载子目录且不核对该目录属主，未受影响。gopeed 按设计归所有者，forgejo 和 ddns_go 的属主分别来自容器用户和 Hook 的主动交还。
- [ ] 发布包含该修复的 user_portal 新 revision，在 nans 以空数据目录、含 Gopeed 复验门户健康。
- [x] 用户已确认只警告、不失败（见下节）：激活不检查容器是否稳定运行。启动只执行 `docker compose up -d`，再运行 Module 自带的 `after_start` 检查；门户没有该检查，所以反复重启的容器不会阻止激活。同样没有自带检查的 Module 均受影响。

## 2026-12-26 激活时警告反复重启或不健康的 Module

- CONSOLEUX-R-069。激活状态保存后，复用状态页的容器查询检查一次全部 Compose Module，总时限 15 秒。容器正在重启、健康检查为 `unhealthy`，或多次重启后以非零退出时，发出警告 `module_containers_unstable`，列出 Module、容器和状态。部署仍为活动状态，不失败、不回滚。再次应用当前部署时同样检查。
- `health: starting`、健康和正常退出的一次性容器不警告。查询失败不影响部署，只在任务日志写明未能检查的 Module，不含 Docker 原始错误。
- 警告沿用现有约定，为英文原文，控制台不翻译。
- 动态 DNS 警告重复的原因：apply 会重新计算计划以核对摘要，随后生成部署包，两步各报告一次。任务事件接收处现在对代码和内容都相同的警告只记录一次。
- 局限：只检查一次。最后启动的 Module 可能尚未开始重启，或恰好处于两次重启之间的运行状态，此时不会警告。
- 仅本地单测（模拟 Docker 命令）验证，未上真机。

## 2026-12-26 首次部署后修改时区无法应用

- CONSOLEUX-R-067、RDBEXT-R-033。nans 在 `20261225T174931Z-b392dd8a` 激活后只把 `global.timezone` 改为 Asia/Shanghai，部署 `20261225T192029Z-fee54750` 以 `postgres_recovery_coverage_incomplete` 失败，应用未停止，控制台只显示错误码。
- 根因：时区写入 PostgreSQL 的 `.env`，部署内容摘要变化，按现有规则需要全部停机和 Btrfs 恢复点。停机前用 `btrfs subvolume list -o` 检查嵌套子卷，该命令需要 `CAP_SYS_ADMIN`。选择 Gopeed 时部署以工作区所有者运行，没有该权限。已在 nans 以相同身份和权限只读复现。数据覆盖本身没有问题：`data/` 下没有嵌套子卷、外部挂载或逃逸链接。与此前的首次部署重试无关。
- 已改为在既有目录遍历中按 inode 256 识别嵌套子卷，与 userdata 快照检查的做法相同，不需要特权，root 部署也走同一路径。外部挂载、链接和嵌套子卷仍会拒绝，保护范围未变。
- 任务错误为 `postgres_recovery_coverage_incomplete` 和 `postgres_recovery_point_required` 带 `detail.reason`，控制台 8 种语言说明原因和下一步。
- 仅本地单测（模拟命令）验证，未上真机。待用新安装包在 nans.lan 复验时区修改，包括以所有者身份创建快照、保存镜像和重新启动。
- 用户已决定：无害配置变化不触发维护，见上文「只改时区不再触发 PostgreSQL 维护」。

## 2026-12-26 PostgreSQL 就绪后失败的首次部署无法重试

- CONSOLEUX-R-067。nans 部署 `20261225T164853Z-c30f79f2` 在 Collabora 失败并已停止全部容器，但保留了 `llng`、`nextcloud` 的 PostgreSQL 资源记录。重试 `20261225T172714Z-e26717e0` 在启动容器前被 `postgres_restore_required` 拒绝。没有活动部署，也没有快照，控制台和命令行都没有可用的恢复途径。
- 该保护原本针对移除后重新加入的 PostgreSQL。现在从未有过活动部署的工作区可以重试，要求全部 PostgreSQL 资源记录都由失败部署声明、Provider 名称和大版本不变、版本不低于此前各次失败部署。曾有活动部署、恢复未完成、记录或制品缺失时仍拒绝。与邮件的首次部署重试共用同一套历史检查。
- 控制台 8 种语言显示原因和下一步，任务错误带 `detail.reason`。
- 仅本地单测验证，未上真机。待用新安装包在 nans.lan 复验「PostgreSQL 就绪后失败，再次部署成功」。
- 未解决：首次部署被中断（如断电）而没有失败记录时仍会拒绝，只能改用新的空工作区。

## 2026-12-25 选择 Gopeed 时首次部署失败

- nans 首次部署 20 个 Module（含 Gopeed 与 Collabora）以 `temp_preflight_failed` 失败。Gopeed 使整次 apply 以工作区所有者（uid 1000）运行，Collabora 声明的临时目录归 0:0，该进程无权更改属主，anasd 日志记录 `operation not permitted`。随后 root 执行 `anas temp status` 报告的登记文件属主错误是失败后的次生现象。
- 已改为让该进程保留 `CAP_CHOWN`、`CAP_DAC_OVERRIDE`、`CAP_FOWNER`，临时目录登记文件固定归 root。跨身份用例 `TestOwnerApplySharesTemporaryStorageWithRoot` 已在 nans 以 root 运行通过，nans 真实部署不再出现 `temp_preflight_failed`。
- 预检通过后，nans 部署 `20261225T164853Z-c30f79f2` 在 Collabora 以 `start_failed` 失败：临时挂载未指向登记目录。根因与 Gopeed、属主及重试无关：anasd 执行 Compose 时，`internal/compose` 把当前 Module 的 `ANAS_TEMP_*` 当作继承值删除，空的挂载源被解析为部署包目录。证据：登记目录未被写入，`systemplate` 和 `.office.init` 出现在该部署包的 `modules/collabora/` 下。命令行直接执行不经过该路径。
- 已改为 anasd 传给 Compose 的完整环境保留当前 Module 的挂载源，进程自身环境中的 `ANAS_TEMP_*` 仍会剔除，挂载核验规则未变。单测覆盖命令行与 anasd 两种方式的首次启动和失败后重试（TEMP-R-007、009），撤回修复时 anasd 用例以同一错误失败。跨身份用例已扩展到启动与挂载核验，扩展后未在 Linux root 下运行。nans 真实部署未复测。
- 未解决：root 直接执行的重启、回滚和 `sudo anas apply` 在启动 Gopeed 时会被非 root 所有者检查拒绝，待确认处理方式。（2026-12-27 已改用工作区所有者执行，未上真机。）

## 2026-12-25 首次部署期间的会话延长与旧失败提示

- CONSOLEUX-R-012、016、066。引导会话发起的 Module 更新或部署运行期间，执行器每分钟延长该 transaction 会话的空闲期限，任务结束后剩余约 29 至 30 分钟。从兑换令牌起 2 小时的绝对期限不变，已过期或已撤销的会话不会恢复。顶栏在任务运行时显示距绝对期限的时间。
- 旧提示的来源：任务跟踪不会为已结束的任务再次通知，但未关闭的失败通知在会话结束后仍留在页面上。现在会话结束时清除，失败记录仍在任务列表。
- 仅本地单测验证，未上真机。待确认：首次部署超过 2 小时上限时仍需重新取令牌。

## 2026-12-25 全选回归失败 1、2 的修复（未上真机）

- CONSOLEUX-R-053、061、066。DDNS Updater：`internal/dns/providers.yml` 为 Cloudflare 声明必需参数 `zone_identifier`，设置页按生效的服务商（含继承）标必填，确认页列为缺项，plan 以 `dns_credentials_invalid` 拒绝。没有现成机制可自动取得区域 ID，未新增 Cloudflare API 调用。
- Incus：Module 列表返回 `host_prerequisite`，选择页显示「需先准备主机」并禁止选择，确认页拦截。引导阶段校验、保存和所有 plan 以 `module_host_not_prepared` 拒绝。配置指定其他 daemon 时不受限。引导阶段仍不能准备宿主，因此全选组合不含 Incus，除非宿主已登记。
- 仅本地单元测试与构建。待用新安装包在 nans.lan 复验两项提示。改动在 core 与控制台，不依赖重新发布 Module。

## 2026-12-25 选择全部 Module 的首次部署回归（未通过）

- 环境：nans.lan 全新安装 `0.0.0-native.20261225.7`（源码基线 25518b22 加未提交改动），基础域名 nas.hlong.wang，Cloudflare DNS，官方目录共 22 个 Module（不含 Hermes、NetBird、记账，三者未发布）。结论：未完成首次部署，CONSOLEUX-R-066 的全选组合未通过。
- 通过：工作区创建与重启后会话保持；目录下载约 1 分钟；Lego 的 DNS 服务商显示"继承全局：Cloudflare"；其余 Module 页无必填项。
- 失败 1：DDNS Updater 使用 Cloudflare 时要求 `zone_identifier`，设置页未标必填，确认页仍显示"配置已就绪"，部署以 `calculate_failed` 失败。去掉后继续。
- 失败 2：Incus 需要宿主连接凭据（`/var/lib/anas/incus-host` 不存在），引导阶段没有宿主页可先行准备，同样 `calculate_failed`。去掉后继续。
- 失败 3：含 Gopeed 时 `temp_preflight_failed`，见下节。去掉后继续。
- 失败 4：一次失败的首次部署会留下 `data/mail`、`data/user_portal` 空目录和已封存的部署记录，重试时邮件目录初始化检查（要求数据目录与部署历史为空）拒绝。手工删除这些残留后继续。已改为重试时接受无文件的目录和从未激活的部署记录；启动阶段失败且当次已通过空目录检查的，沿用已写入的数据。保留目录和记录，因为已封存的部署仍可按 ID 应用，并绑定挂载这些目录。单测覆盖，未上真机。
- 失败 5：19 个 Module 的部署在 Nextcloud 启动处失败（`start_failed`）。镜像下载约 36 分钟（GHCR 约 550 KB/s，未开国内镜像加速），Nextcloud 安装完成后约 10 分钟被判不健康，首次部署整体回退，全部容器停止。容器日志随回退删除，原因未确定，怀疑与下载应用过慢有关。
- 其他观察：失败任务只显示错误码（已在下节一并修改，未上真机）；引导会话 30 分钟过期，长时间部署中途需重新取令牌，重新进入后旧的失败提示重复弹出；部署过程没有镜像下载进度；选择页未提示两个动态 DNS 冲突，仅在任务警告中出现且重复两次；选中 MariaDB 后卡片显示 Nextcloud 等依赖它，但实际仍使用 PostgreSQL。
- 未验证：DNS 指引、HTTPS 交接、管理员密码 8 位限制、Module 管理地址链接、LLNG r21 端口修复。
- 证据：nans `/var/lib/anas/console/jobs.jsonl`（任务 `job_55e2a57d…`、`job_c346cea4…`、`job_6f657677…`），工作区 `/srv/anas` 保留失败现场。

## 2026-12-25 未选择 Gopeed 时的首次部署 HTTPS 接入

- CONSOLEUX-R-066。真机首次部署未选 Gopeed 时，控制台不加载 Lego 证书，停在引导阶段。原因是证书路径和管理域名仅由 Gopeed 登记推导。现复用该登记和重启续接流程，每次首次部署都登记工作区与域名，仅选择 Gopeed 时授予服务权限。Go 单测覆盖登记、重启后读取、重复保存及取消 Gopeed。
- 真机复测通过（nans.lan，基础域名 nas.hlong.wang，Cloudflare DNS，选择 Forgejo 与 LAM，不含 Gopeed）。全新安装 `0.0.0-native.20261225.4`（源码基线 25518b22 加未提交改动）：确认后控制台自动重启并保留引导会话，部署约 4 分钟完成，证书签发者为 ACME，页面自行进入局域网 DNS 确认，通配记录显示 `*.nas.hlong.wang`，HTTP 到 HTTPS 交接无需新令牌，创建本地管理员后进入完整控制台，8 个 Module 运行中。

## 2026-12-25 完整控制台真机检查与修复

- 环境同上，原地升级到 `0.0.0-native.20261225.6` 后在浏览器复验。安装包位于本机会话临时目录，未归档。
- 通过：Module 列表与详情的"打开"链接和统一按钮样式、LAM 重启/停止/启动（依赖未被重启）、首次部署后 `global.base_domain` 只读并显示"已锁定"、审计页结果列与细节、宿主页标题与表单、ACME 证书下隐藏内部 CA 指引并折叠其他恢复地址、部署页说明与历史表头。git、lam、auth 经 Traefik 9000 端口返回 200 且证书受信任。
- 根因记录：生产路径从未写入 `state/config-applied.yml`，首次部署后受保护字段一直可编辑，保存后在下一次 apply 被 `guarded_changes` 拒绝；现改为以活动部署判定。
- 未验证：`inherits_from` 的首次部署显示（需全新安装）、7 个非中文语言、浅色主题与窄屏、选择全部 Module 的组合。
- 遗留：`auth-manager` 未登录跳转参数中的回跳地址端口为 `:80` 而非 Traefik 的 `:9000`，未做登录验证；LAM、LLNG 等未声明管理地址的 Module 没有"打开"链接；审计"结果"筛选按原始值精确匹配。
- 下一步：全新安装并选择全部可选 Module 重跑首次部署。

## 2026-12-25 运行诊断与任务日志

- CONSOLEUX-R-027、066、067。25518b22 工作树，测试包 0.0.0-ui.25518b22.diag，SHA-256 529fa1f7cd36db78ce924ffcb143c6fdce421aafcda6e201df17a31b3718161e。前端 178 项通过。Chrome 模拟接口首次 11/12，模块列表夹具缺 ETag，补齐后模块异常详情及新增 DNS 缓存断言均通过，已完成任务刷新可回放带名称的事件。旧事件不补造名称。
- nans 测试虚机部署 20261224T184548Z-2a557489。工作区收紧到 0700，保留 root:root 的空锁，仅修正门户数据目录本身，门户重启后健康。只读运行检查确认 18 个 Module 均运行，两个初始化服务和已禁用的 Actions 控制器按正常完成处理，实例查询返回空列表。未创建用户实例，未重新部署或发布门户包。更新前后 anasd.yml、config.yml、config.lock.yml 校验和一致。独立 Chrome 仅在进程内指定解析，真实 HTTPS 首页和主脚本均返回 200，脚本与本地构建逐字节一致，登录页可见。未使用管理员会话验证真实内页。
- Go 控制台、HTTP、宿主、应用包通过。runner 初跑仅 Docker 端点夹具未适配完整 ID 参数，补充 inspect 命令、时间与重启次数断言后端点、状态和备份停机定向回归通过，未重复整包或运行隔离备份实机子例。Linux 锁夹具显式设置 0700 后，空锁与非空锁、相邻文件以及初始化任务判断均通过。临时证据 /tmp/anas-diag/（live.log、update.log、target.log、chrome.log、retry.log），未共享归档。后续在真实新部署复核启动事件及门户发布包。

## 2026-12-25 注册阶段刷新 HTTP 的 DNS 指引

- CONSOLEUX-R-066、CONSOLE-R-085、093。取代上一版注册阶段明文根路径 308 行为。刷新返回 200 静态只读指引，用户点击后进入规范 HTTPS 地址。原页面和刷新页面均列出管理域名及通配子域名。完整管理阶段保持原策略。
- 25518b22 工作树，0.0.0-ui.25518b22.dnsrefresh，包 SHA-256 a4371e80b63ccee9a94a5c3be12032dcdc54911bb95d121b2e26d100312f4605。nans.lan:18080 保留部署 20261224T184548Z-2a557489，anasd.yml、config.yml、config.lock.yml 更新前后校验和一致。178 项前端测试、10 项 Chrome 回归通过。沙箱无法绑定套接字，沙箱外重跑 cmd/anasd 和 internal/api/httpapi 通过。
- 独立 Chrome 159 在 390px 宽度访问真实 HTTP 根路径并连续刷新两次，三次均返回 200，无 Location 或提前 HTTPS 请求。管理域名和通配记录均完整，无横向溢出。仅在浏览器进程内指定管理域名解析，点击确认后到达 HTTPS 注册恢复页。未修改公网记录或本机 DNS，未验证实际局域网通配解析。临时证据 /tmp/anas-dns-refresh/guide.png、live.log，未共享归档。

## 2026-12-25 任务提示与局域网 DNS 确认

- CONSOLEUX-R-004、016、066 和 CONSOLE-R-093。首次 apply 保持自动执行，成功后等待 DNS 确认，取代下方历史版本的自动跳转。已打开的部署页及 HTTPS 注册恢复页都在用户确认后才签发并提交一次性凭据。直接重新访问注册阶段 HTTP 根路径仍有 308 跳转，配置期间请保留原标签页。
- 25518b22 工作树，178 项前端测试、HTTP API 包测试、10 项 Chrome 回归通过。含深浅主题橙色任务与绿色成功、纯文字成功通知、模拟部署后等待及重新加载 HTTPS 确认页、移动端宽度及确认后一次跨源提交。
- nans.lan:18080 的 20261224T171308Z-3d252fe8 已结束。更新至 dnsconfirm 后，独立 Chrome 159 仅在进程内指定解析，使用恢复令牌进入真实 HTTPS 确认页，刷新仍无凭据请求。确认后 handoffs 201、exchange 303，显示创建本地管理员，未创建账号。真实 HTTP 原标签页从 apply 到确认的连续过程本轮未重跑。该部署仍使用旧门户包，出现目录属主错误，未计为门户验收通过。
- 补齐概览任务色后的测试包 0.0.0-ui.25518b22.dnscheck，SHA-256 0d6d6bcbcb92c39a99c10fa5355acf26f4ba194355a30341e0b1de53b77082c6。清空后容器、数据卷、工作区均为零，Chrome 159 经 nans.lan:18080 显示「开始首次配置」。临时证据 /tmp/anas-dns-release/、/tmp/anas-dns-{web,http,chrome}.log，未共享归档。

## 2026-12-24 初始化单次确认与 HTTPS 切换

- CONSOLEUX-R-017、018、066，CONSOLE-R-093、120。初始化确认覆盖模块更新、生成计划和一次普通 apply。日常部署仍检查差异和确认，风险覆盖仍需输入目标。178 项 Web 测试及 9 项 Chrome 回归通过，含模拟重启、更新失败不提交、重试后自动 apply 和证书就绪后一次表单 POST。安装器测试通过。
- nans.lan:18080 当前工作区实际选择 18 个模块，Chrome 单次提交后自动启动 apply。旧版以 root 渲染触发 Gopeed 拒绝。经用户确认，登记的工作区所有者在守护进程持锁期间执行，复用已有 Docker 组，父进程仅代调受限的网桥工具。测试机显式 User=root 与系统调用过滤并用时丢失 CAP_SETUID，改用系统服务默认身份后子进程 UID 1000，保留 NoNewPrivileges。文件归属、缓存越界与网桥操作的 3 项 Linux 回归通过。
- 基线 25518b22 工作树，测试包 0.0.0-ui.25518b22.ownerapply，SHA-256 3a9cd47178eb43df51ed0b4d61af273fdeee3a248ca15aa27671a87780e79fce。失败候选 20261224T062038Z-5cb29d62 在创建网桥前终止，核实无容器和用户数据后移到测试机 /srv/anas-failed-20261224T062038Z-5cb29d62。重试 job_a23f47a3bbd52774fca3a6a7013dc33e 已通过渲染及网桥创建，实际部署 ID 为 20261224T062509Z-f5e0ddf6。本机临时记录位于 /tmp/anas-autodeploy/，不作为共享归档。
- 测试虚机内存 3.35 GiB，临时启用了 5 GiB 交换文件 /var/anas-test.swap。公网可查 TXT，但测试网络的 DNS 预检超时，使用本次容器的证书脚本临时设置 --dns.propagation.wait 90s 后由 Let’s Encrypt 完成验证并签发证书。未更改定时续签配置。
- 用户门户未启用服务接口时，旧版 render_env 创建了 UID 1000 的门户目录，容器拒绝启动。确认新目录只有 service-client 后，仅将顶层交回 root，门户自行降权到 65532 并通过健康检查。源码改为运行目录中的禁用标记，渲染和恢复测试已通过。当前部署仍使用发布版，未验证新模块包。cmd/anasd、internal/runner、internal/jobexecutor 测试和测试包清单检查通过。
- 06:55:35 UTC，18 模块 apply 成功，29 个容器运行，26 个配置健康检查的容器全部健康，另有 3 个一次性容器正常退出。CONSOLEUX-R-066 及 CONSOLE-R-120 的单次确认路径实测通过。CONSOLEUX-R-017、018 的日常及高风险确认仅做自动化回归。原 Chrome 标签页自动进入 https://anas.nas.hlong.wang:18080/api/v1/auth/enrollment/exchange ，本机 DNS 报 DNS_PROBE_FINISHED_NXDOMAIN。独立 Chrome 159 仅在进程内指定 192.168.20.248，正常校验证书 YE2，HTTPS 根页 200，显示「继续 HTTPS 注册」。CONSOLE-R-093 原会话兑换至管理员创建页仍待本机 DNS 恢复后验证。无管理员创建或二次部署。临时证据 host-before.log、host-after.log 和 chrome-live.log 见上述目录。

## 2026-12-24 Mail 与 17 个模块的首次部署计划

- CONSOLEUX-R-037、061、066 和 CONSOLE-R-120 的本次初始化至计划生成范围通过。基于 25518b22 工作树，nans.lan:18080 测试包 0.0.0-ui.25518b22.maildns，包 SHA-256 b88fd28eef3e966a3e17576740c6d59e3f89f26dd7fadbede898fa2969194c3c。使用原工作区的隔离副本，Chrome 159 未手填 Mail 参数，确认页展示 home.example.test 及 2 个额外邮箱、10 个别名、每箱 2 GiB、每分钟 30 封。
- 上次 Mail 前置配置阻塞已解决。首次复测锁更新通过，计划因全局动态 DNS 缺少服务商返回 412。补充初始化必填提示并在副本填入 NameSilo 测试凭据后，校验、保存、Gopeed 重启续接、更新锁成功，POST /plans 返回 200。逐项比对响应与所选集合一致，包含 lego、samba_dc、traefik、postgres、llng、oauth2_proxy、ddns_updater、eturnal、forgejo、samba_fs、gopeed、immich、lam、user_portal、mail、meshcentral、nextcloud。
- 本机临时证据位于 `/tmp/anas-mail-auto/`，含 missing-ddns.log、live.log、review.png、plan.png、go.log、hooks.log、host-before.log、host-after.log 和 restore.log。已恢复原工作区，配置、锁和宿主配置校验和一致，已清除测试副本和临时凭据。未执行 apply，实际部署、邮件收发及真实 DNS 更新待另行验证。

## 2026-12-24 Gopeed 服务自动登记

- CONSOLEUX-R-037、066 和 CONSOLE-R-120、126 的本次 Gopeed 初始化回归通过。nans.lan:18080 测试包 0.0.0-ui.25518b22.gopeedauto，SHA-256 fd62e27c1a356356b8fba70d89bf55abf9ddb363f28ce03293840bfc1888428d。Chrome 159 使用隔离工作区和真实接口，8 个模块组合无需填写服务参数。保存、重启、续接更新、生成含 Gopeed 的计划均成功。专用令牌权限 0400。另在副本使用 Lego 内部 CA 脚本和本地地址映射完成 HTTPS 主机名与信任链检查。
- 17 个模块组合的更新在 95% 失败。CLI 重现 Mail 要求显式准备 Samba 邮件目录，未验证该组合及真实容器部署。若验收含 Mail 的组合，先按 Mail 需求配置目录与配额策略。未执行 apply。原配置和锁文件校验和不变，临时副本已清理。
- Go、177 项前端单测和 9 项 Chrome 受控回归通过。临时证据在本机 `/tmp/anas-gopeed-auto/` 的 solo.log、solo-review.png、solo-resume.png、live.log、tls.log、restore.log、build.log、go.log 和 chrome.log。

## 2026-12-24 模块选择恢复和初始值

- CONSOLEUX-R-037、053、066 和 CONSOLE-R-126 定向回归通过。恢复仅使用工作区、配置版本和模块名。Chrome 检查勾选后刷新、进入设置后刷新、保存后清理、空白域名和隐藏固定文件接口。177 项 Web 单测、9 项 Chrome 回归、HTTP API 和服务授权 Go 测试通过。
- nans.lan:18080 已更新至 0.0.0-ui.25518b22.picks，安装包 SHA-256 为 b7de77e1244248fd3cc1b11ef0319add4c3522219b920bd340e4830337e15864。Chrome 直接加载测试机资源，以模拟业务接口复核上述交互通过。工作区、模块锁和服务配置校验和不变。临时证据位于本机 /tmp/anas-picks/ 的 build.log、chrome.log、update.log、site.log。真实 Gopeed 接入仍待 HTTPS 和服务授权配置。

## 2026-12-24 Gopeed 默认值与服务配置

- CONSOLEUX-R-035、037、053、066 和 CONSOLE-R-120 本次回归通过。初始化留空示例邮箱，隐藏 Gopeed 默认项，旧模块在最终校验前补齐缺省值。服务端单测覆盖凭据目录和服务地址，Web 构建、176 项单测、9 项 Chrome 测试通过。
- nans.lan:18080 已更新到 0.0.0-ui.25518b22.gopeed，安装包 SHA-256 为 27a343b0a2e5c41dc567d2c453963359695172182b3c0a974aa71c04498ff30e，配置和锁文件校验和不变。Chrome 加载测试机页面并使用模拟业务接口通过。测试机尚未配置 HTTPS 服务接口及专用授权，真实部署待验证。临时日志见本机 /tmp/anas-gopeed-defaults/ 的 build.log、chrome.log、site.log 和 validation.log。

## 2026-12-23 初始化选择、继承与逐页校验

基线为 25518b22 加本地工作树，nans.lan:18080 已安装 0.0.0-ui.25518b22.defaults。Linux amd64 包 SHA-256 为 `234e74e09e3b2f0e3d5f4c9ec6a6d90262fb1877884f77ade98e08fa926ae59e`，线上 main.js 与本地一致，SHA-256 为 `f906b0a9b073157a6345a50670d248530a441074666e1b869a65c0746aae3440`。保留工作区、模块锁、控制台配置和登录记录。

- CONSOLEUX-R-053、059，空选择、缺依赖和必需契约提供者的判断由前端执行，缺少 IAM 提供者时 Chrome 实测禁止继续，选好后可以继续。选择页不检查业务参数。
- CONSOLEUX-R-035、037，Chrome 验证含旧模板的 Samba 域继承、Gopeed 开通人数预填、无效域名和越界数字定位、缺项留到统一确认。初始模板与 Samba hook 定向 Go 测试通过，真实工作区配置服务可校验不固定 AD 域的模板。17 个模块的本地临时校验仅剩 Gopeed 服务地址和凭据目录缺失，补齐通过。未评估生产容量。
- Web 编译、176 项单测和 9 项受控 Chrome 测试通过。Chrome 另从 nans.lan:18080 加载页面与资产，业务 API 使用隔离应答，未重发用户令牌、写入实际参数或执行部署。真机完整部署验收仍待实际配置。临时证据在本机 `/tmp/anas-workspace-defaults/` 的 build.log、chrome.log、site.log、gopeed.log 和 `/tmp/anas-{init-domain,inherit-api,samba-inherit}.log`，未共享归档。

## 2026-12-23 首次配置草稿与统一检查

本次替代下文逐页校验和保存的行为。基线为 25518b22 加本地修改，测试版 0.0.0-ui.25518b22.draft，amd64 包 SHA-256 为 `ac171d31ec18e06b4d98a06e50b63eca585f0784534a02388047f8d7361dc562`，nans.lan:18080 返回的 main.js 与构建一致，SHA-256 为 `a1b9e4b38072e2f6c982bac485c7f7443acd53106f36e1ff923bd55c3f526dee`。首次单独替换 anasd 时安装版本校验失败并回滚，随后同步安装配套二进制和版本记录，服务正常。

- CONSOLEUX-R-053、057，Chrome 159.0.8154.113 在测试虚机选择原 17 个模块并设置内部域名，逐页继续至确认，没有提交配置。确认页列出 Gopeed 的 11 项缺失参数，禁止提交，链接能返回 Gopeed。补填示例后可确认，真实 validate 返回 200。未逐一组合测试全部模块。
- CONSOLEUX-R-066，真实环境拦截 PUT，未写入测试值。工作区配置、锁和 anasd.yml 校验值未变。受控 Chrome 测试验证按校验、保存、更新、计划的顺序执行，更新失败后只重试更新，无自动应用。未在测试机执行实际保存、更新或部署，完整真机验收仍待使用实际配置。
- Web 构建和类型检查、171 项单元测试、9 项 Chrome 回归通过。临时证据在本机 `/tmp/anas-final-draft/` 的 live.log、missing.log、review.png、final-chrome.log 与 `/tmp/anas-draft-full.log`，未共享归档。

## 2026-12-23 首次部署确认顺序

基线为 `f6adcf62` 加本轮控制台修改，内嵌 `main.js` SHA-256 为 `da7efecf33d17eb798479428c9a60cee0b91a81f2f315ea5495c672ac33883a3`。以下记录替代旧三步向导及保存后立即更新锁的判据，保留历史实测范围。

- CONSOLEUX-R-038、040，CONSOLE-R-121：Go 服务实际校验、保存并读回基础域名和布尔型内部证书开关，写入已应用基线后拒绝改域名。首次编辑和锁定显示的单元测试通过。
- CONSOLEUX-R-053、057、066：引导流程分选择、全局、Module、确认、部署五步。Chrome 使用当前 runner 输出的 release 清单，22 个模块均可选（含依赖和附加组件），移动端受控测试确认选择与配置阶段只校验和保存，更新失败不创建计划，重试成功生成计划，不自动 apply。构建含 170 项单元测试，控制台浏览器两组 9 项通过。
- 证据在本机 `/tmp/anas-dec22-{go,web-final,play,browser-final}.log`，不作为共享归档。未在真实宿主执行本轮部署。随后以 `25518b22` 在 nans.lan 实测两个源的首次更新和配置读取，用真实列表复测选择均为 22/22，通过。写操作仍为受控接口，见[发布计划](release-validation.md)。

> 2026-12-18 概览、十条深链和应急页完成受控回归。nans.lan 的隔离虚机已验证真实控制台登录及深链，后续以 `a368583f` 验证 CONSOLEUX-R-015、017、026 的普通部署和任务重连分支。断网后自动打开原任务，无重复部署。历史页只做回滚预览，同会话 API 验证过期摘要拒绝、不同 PostgreSQL 制品保护及兼容部署回滚，回滚后十项服务健康。未验证实体触控及真实高风险变更。受控接口复测 CONSOLEUX-R-023、046 和部署交互，修正手机侧栏焦点、过期计划仍可提交及切换历史目标时丢失预览的问题。范围与证据见 [Web 改版计划 M6](web-ui-redesign.md)。既有验收结论保持原范围。

## 1. 当前基线与确认

基线 HEAD `a9242c2a`，工作区另有大量未提交的其他任务改动，本计划只触碰 `web/`、配置元数据相关代码、
Module manifest 的 `config.presentation` 与对应文档。

起点：控制台 10 个平铺页面，只有中文与英文；应急页没有多语言；暗色只覆盖少数卡片；
`ConfigField` 无参数名称、分组与展示形态，参数说明只有 `changes.<param>.description` 的英文修改影响说明。
202 个 Module 参数中 128 个为 `string`。

用户已确认：不受当前实现约束重做；暗色模式；八种语言覆盖界面文字及 Module 参数名称与说明；
Module 设置页按参数特征设计。

2026-11-10 用户确认：结构化字段的控制台可写范围与修改影响改由一张声明表决定
（`internal/runner/config_cli.go` 的 `structuralSettings`），接口和 CLI 共用；需要更新 lock 的修改
标为 `update-modules-then-apply`，控制台可写范围不缩小，不新增结构化字段表单。

复杂度中等：不新增服务、数据库或运行时依赖；改动面是全部控制台页面重写、manifest schema 与生成器扩展、
`ConfigField` 契约扩展，以及 25 个 Module 与全局参数的八语言元数据（约 220 个参数 × 2 项文本 × 8 种语言），
另有 16 个内置应用目录条目的显示名与简介补 6 种语言。
主要风险是翻译量与准确性，以及既有 `CONSOLE-R-*` 界面测试的迁移。

## 2. 里程碑与需求归属

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M1：外壳、主题与语言框架 | R-001—R-013、R-020—R-025、R-042—R-045 | 实施中；本地实现、单元与 CI 检查通过（R-021 随 M4 完成），finance e2e 未执行 |
| M2：参数展示元数据与目录文本 | R-030—R-035、R-047、R-050 | 实施中；本地实现与门禁通过（R-035 前端换算已随 M3 验证），待提交前计算 Module revision |
| M3：Module 与全局设置页 | R-036—R-041 | 实施中；本地实现、单元测试与模拟 API 浏览器检查通过，R-041 finance e2e 未运行 |
| M4：页面重做 | R-014—R-019、R-026—R-029、R-051—R-067、R-069—R-070 | 实施中；本地实现、单元测试与模拟 API 浏览器检查通过，finance e2e 未运行 |
| M5：验收与文档收口 | R-046、R-048—R-049 | 实施中；R-048、R-049 完成，R-046 本地扫描通过；finance 验收部分执行，受 B1—B3 阻塞 |
| M6：Element Plus 整体重做 | R-068 | 实施中；2026-11-27 用户确认整体重做、分批交付。第 1 批：外壳与导航、登录入口、对话框、任务抽屉、通知；第 2 批：概览、Module、配置；第 3 批：部署、任务、审计、网络、维护等其余页面 |

M2 可与 M1 并行；M3 依赖 M1 与 M2；M4 依赖 M1。

## 3. 里程碑内容

### M1：外壳、主题与语言框架

验收：设计 §2、§3、§4、§7。

- [x] 颜色变量（`web/src/theme.css`）、三档主题、对话框/确认/通知组件；字面颜色、两套配色对比度、依赖与内联资源检查在 `npm test`（`style-contract.test.ts`）。
- [x] 登录前入口卡片与登录后侧边栏外壳；`#/w/<workspace>/<page>` 地址、旧地址兼容与访问守卫；维护页拆为「备份与快照」「宿主」，启停与本地管理员并入 Module 页标签。
- [x] 任务抽屉、通知、确认对话框分级、会话标签、会话失效后原地重新登录、断网提示、未保存修改拦截。
- [x] 文本按页面拆分到 `web/src/i18n/pages/`，界面 371 键与错误码 191 条补齐八种语言；键集合、语言匹配（与门户同一组用例）与 `Intl` 格式化测试。
- [x] 应急页八种语言与三档主题，仍独立打包（6.3 kB）。
- [x] 列表首次加载骨架屏与统一空状态（R-021）：随 M4 完成（`SkeletonList`、`EmptyState`），用于概览、Module、网络、快照、备份、本地管理员、任务与审计。
- [ ] finance 浏览器 e2e：R-009、R-011、R-013、R-023。

### M2：参数展示元数据与目录文本

验收：设计 §6.2。

- [x] 每个 Module 目录新增随包发布的 `presentation.yml`（设计 §6.2 说明为何不放进 `module.yml`），全局参数用嵌入的
  `internal/runner/globals.presentation.yml`；严格解码，未知键、词表外分组/格式、错误单位、未声明参数、非界面语言与空文本拒绝加载。
- [x] `ConfigField` 增加 `label`、`help`、`group`、`format_hint`、`units`、`advanced`；`anasd` 按 `Accept-Language` 选语言（与门户同一匹配规则），
  八语言原文不出进程；OpenAPI 与 `web/src/api/schema.d.ts` 已重新生成，控制台读取与保存配置时发送界面语言。
- [x] 26 个 Module 与 18 个全局参数共 246 项补齐分组与八语言名称、说明（作者稿与生成脚本在本机临时目录，产物是各 `presentation.yml`）。
- [x] 18 个内置应用目录条目的 `display_name` 与 `summary` 补齐 zh-TW、ja、ko、fr、de、es；门禁 `TestBuiltinCatalogEntriesNameAndSummaryInEveryLanguage`。
- [x] 同步[应用目录设计](../../docs/architecture/app-catalog-design.md)、门户技术文档（中英）、[Module 开发规范](../../docs/developer/module-development.md)与[配置参考](../../docs/reference/configuration.md)（含英文）。
- [x] R-033 范围：2026-11-03 用户确认只覆盖全局参数；`identity.*`、`dynamic_dns.*`、`rollback.*` 等结构化字段不纳入（需求措辞已改）。
- [x] R-035 服务端部分已成立（校验不读取展示信息）；前端换算随 M3 实现并由 `controls.test.ts` 验证。为此 `units` 增加 `B`，并约定
  `int` 参数以第一项为存储单位（`TestBuiltinIntSizesAndDurationsDeclareStoredUnit`）；`user_portal` 三个 JSON 数组参数去掉了 `json_object`
  展示格式（`TestBuiltinJSONObjectDefaultsAreObjects`）。
- [ ] 提交前运行 `scripts/ci/module-revisions.sh --write`：新增 `presentation.yml` 与目录文本会改变 Module 内容，revision 由该脚本统一计算。

### M3：Module 与全局设置页

验收：设计 §6.3、§6.4。

- [x] 形态到控件、来源到默认值显示、影响到标记与流程的映射及单元测试（`web/src/config/controls.ts`、`controls.test.ts`）。
- [x] 分组、高级折叠、搜索；保存栏、修改对比抽屉、数据迁移按输入工作区名确认、版本冲突后重放本地修改并标出对方也改过的参数（`SettingsForm.vue`）。
- [x] 全局设置页与 Module 页「设置」标签复用同一表单；Module 的启用与停用留在 Module 管理，设置页不再选择 Module。
- [x] 变更计划含执行方式 `update-modules-then-apply` 时，确认抽屉在保存前提示先“更新 Module”再应用。
- [ ] finance 浏览器 e2e：R-041（含真实版本冲突与数据迁移确认）。

### M4：页面重做

验收：设计 §5。

- [x] 概览、Module 列表与详情、部署步骤条、网络、备份与快照、宿主、任务、审计、访问与证书（设计 §5 已按实现改写）。
- [x] Module 列表与详情显示应用目录的显示名与简介：`ModuleState.applications` 由服务端按 `Accept-Language` 解析（R-051）。
- [x] 接口补充：`GET /audit-events` 增加 `type`、`actor`、`outcome`、`since`、`until`，在分页前筛选（R-029）；
  `GET /system` 增加 `certificate_expires_at`（R-014）。均为只读字段或查询参数，不新增路由。
- [x] 顶栏运行中任务数与完成/失败通知（`shell/jobs.ts`，只在会话开始读一次任务列表，之后订阅单个任务事件，不轮询）。
- [x] 高危确认统一为输入 workspace 名称：部署风险变更（原确认词 `APPLY`）、Incus 供给与镜像清理；快照/备份恢复与删除、回滚
  在控制台只生成命令或预览，不在浏览器执行。
- [x] 2026-11-11 用户确认：生成部署计划创建的计划任务只跟踪、不打开任务抽屉（计划随响应返回，抽屉会遮住差异表）；
  已写入 R-015 的例外。
- [x] 浏览器直接打开的地址出错时显示本地化 HTML 错误页，不再显示 problem JSON（R-052，2026-11-12 用户要求）。
- [x] 2026-11-12 nans 首装反馈：引导阶段 Module 选择页与配置分页（R-053）；选项显示名与两栏排版（R-054）；部署失败显示失败的
  Module（R-055）。同批服务端修正：只在 ACME 证书时发送 HSTS（`CONSOLE-R-156` 改措辞）；部署成功后才进入 enrollment
  （`CONSOLE-R-089` 改措辞）；Module 列表与图标在引导阶段可读。
- [x] 2026-11-29 nans 验收：IAM 按协议分开指定（R-064 的配置接口与 runner 部分）。用本地源码交叉编译的 `anas`
  （sha256 前缀 `0efbcc22b8d0a16a`）与带预编译 Hook 的源码 Module 树，在 `~/anas-iam-split-20261129` 下建临时 workspace，
  只跑 init/lock/plan/render，不启动容器、不触碰 `/data`。通过：单 IAM（llng）plan/render 不变，llng 看到全部 OIDC
  客户端；旧版 `anas`（`b3f4a806`）生成的锁由新版 plan 接受；`oidc_provider: casdoor` + `saml_provider: llng` 时
  nextcloud 绑定 casdoor，锁仍写 `provider: casdoor`，llng 看到的客户端列表为空、拿不到 Nextcloud 注册与密钥，
  门户归 casdoor；`provider` 与不同的 `saml_provider` 冲突、未选中的第二个 IAM、`nextcloud.iam_protocol: saml`、
  只配 `saml_provider` 时缺 OIDC IAM 均按预期报错。发现并已修：未绑定的 IAM 原先能看到并注册另一个 IAM 的客户端。
  未覆盖：真实容器登录、控制台选择页（现有 Module 没有 SAML 消费方，SAML 一侧无法端到端验证）。另见既有问题：casdoor
  与 meshcentral 同时部署时 render 报 `CAEP requires directory anchor sub`，旧版同样复现，与本次改动无关。证据：
  nans `~/anas-iam-split-20261129/out/`。
- [ ] nans 验收第八轮：含 Gopeed 的 21 个 Module 首次部署四次均停在 PostgreSQL 凭据检查。原因与 Gopeed、工作区所有者身份无关：
  主机上的 `docker.cnb.cool/anas.dev/anas/anas-postgres:18.4.0-r5`（`504329032415`）是 2026-11-22 在本机构建的旧镜像，缺少
  `anas-postgres-credential`；镜像源上的同名镜像（`8a1277947a60`）正确。此前成功的部署使用 ghcr 镜像。samba_dc r13、
  samba_dc_anchor r13、traefik r8、lego r6 的 CNB 本地镜像同样是旧的本机构建。待办：重新下载这五个镜像后重跑（阻塞）。
  已修：凭据检查失败的原因在任务中可见（R-067）。
- [ ] nans 验收第七轮：首次 apply 在 calculate 阶段失败：`nextcloud` 的 calculate Hook 写共享键 `APPS_LIST`，与
  `meshcentral` 冲突。官方目录中的 Module 包仍使用 2026-10-14 已从核心删除的 `APPS_LIST` 协作协议，与当前核心不兼容；
  需发布基于当前仓库的 Module 包后才能在 nans 完成部署（阻塞）。已修：该类失败原因在任务中可见；动态 DNS 提供者随
  选择写入（R-065）。发现：plan 不执行 calculate Hook，这类不兼容到 apply 才暴露。
- [x] nans 验收第六轮：控制台 Module 更新任务 78 秒后失败，命令行同操作成功——服务沙箱 `ProtectHome=read-only` 使
  `~/.cache/anas` 不可写；服务单元改为 `CacheDirectory=anas` + `ANAS_MODULE_CACHE=/var/cache/anas/modules`。任务事件与
  失败原因可见（R-067）。
- [x] nans 验收第五轮（全面检查首次部署）：用 nans 当前配置建临时 workspace，`anas module update` 后 `anas plan` 通过，
  IAM=llng、三个 DNS 引擎均为 cloudflare 且凭据共用；剩余问题：引导阶段无法刷新 Module 锁（R-066 已修）、freeradius 与
  netbird 为开发中 Module 却可直接选择（R-065 标注）；apply 未在临时 workspace 执行（会占用与正式部署相同的端口）。
- [x] nans 验收第四轮：部署提示“Module 依赖解析失败”的原因是选择页没有写 `identity.iam.provider`（R-063、R-064）；
  IAM 互斥在界面与配置接口两层检查（R-064）；logo 去边框、按圆角裁切并垫底色（R-060 改措辞）。
  发现：控制台添加 samba_dc 时不能填写其 `domain`（`immutable`，首次部署前也被锁定），只能用默认值；待定。
- [x] nans 验收第三轮：选择页保存按钮改为主按钮样式；Nextcloud `phone_region` 留空时取全局地区格式的国家（hook 推断，
  删除静态默认 `CN`，Module 需升 revision）；“生成部署计划”提示无权执行的原因是另一标签页/刷新轮换了 CSRF（R-062）；
  DNS 服务商统一在全局设置（R-061）。
- [x] nans 验收发现：Module 图标路由开放给引导会话，但引导令牌的路由清单漏了它（403）；作业取消同样遗漏。已补齐并新增
  `TestBootstrapTokenRoutesCoverBootstrapHTTPRoutes` 防止两份清单再不一致；旧会话需重新签发令牌才生效。
- [x] 2026-11-13 用户重新定义应用类：叶子可选、被依赖者为基础设施，按分类分组（R-059 改措辞）；Module 名称与简介八语言、
  卡片图标与门户主题一致（R-060）。
- [x] 2026-11-13 用户确认：缺少 IAM 等提供者时的提醒方案与 Collabora 作为 Nextcloud 附加组件（R-059）；不标推荐提供者。
- [x] 2026-11-13 nans 首装反馈第二轮：概览首次部署向导（R-057）；选择页应用在前、系统组件折叠，浏览器时区/语言一键填入，
  无修改可继续（R-058）；设置页前部只放必填无默认、不可修改与 DNS 项（R-040 改措辞）。
- [ ] nans 上的官方 Module 包是旧 revision，不含 `presentation.yml`，参数只显示键名、没有中英文名称与说明；需发布新的 Module 包。
- [x] 2026-11-13 用户确认补上：DNS 服务商凭据在 Module 分页填写，经敏感操作 `secrets.<KEY>` 存为共享 workspace 密钥（R-056）。
- [ ] finance 浏览器 e2e：R-014、R-015、R-019、R-026、R-028、R-029。

### M5：验收与文档收口

- [ ] finance 浏览器验收：浅色/深色 × 八种语言 × 390px/桌面，覆盖 e2e 条目。
- [x] 新增[界面语言支持](../../docs/reference/interface-languages.md)参考页（中英），侧边栏已加入；矩阵页的互链写在生成器
  `cmd/gen-module-docs`，重新生成时一并带入了工作区里他人未提交的 Module 变化（bookkeeping、gopeed、casdoor、samba_fs）。
- [x] 复核 `CONSOLE-R-*`（2026-11-11）：没有整条都是纯界面且被取代的条目，因此没有标记废弃。两条混合条目按 §7“改措辞”处理、
  编号不变：`CONSOLE-R-120` 去掉“Module 选择”（由 `CONSOLE-R-032` 与 `CONSOLEUX-R-008` 承担），`CONSOLE-R-182` 去掉
  “系统与审计”页名（由 `CONSOLEUX-R-008`、`CONSOLEUX-R-029` 承担），安全与只读约束保留。`CONSOLE-R-128`、`R-183` 只要求
  zh 与 en，仍然成立，八种语言由 `CONSOLEUX-R-042`—`R-044` 加强；首版要求 §6.1 页面表加注已被改版取代。
- [ ] 逐 ID 记录结果；全部通过后把稳定结论沉淀到设计文档并归档本计划。

## 4. 实施检查表

### CI 门禁

| 门禁 | 最近全绿提交 |
| --- | --- |
| `npm run build`（web） | 未提交；本地 2026-11-02 通过 |
| `npm run docs:check-requirements` | — |

### M1 本地验证（2026-11-02）

基线 HEAD `311362ee` 加本轮未提交改动；工作区仍有其他任务的未提交改动，未纳入本轮范围。

- `npm --prefix web run typecheck`、`npm --prefix web test`（24 文件 125 项）、`build:main`、`build:emergency`、`check:api` 通过。
- `go test ./internal/webui/... ./internal/api/...` 通过；`TestProblemCodesHaveConsoleMessagesInEveryLanguage` 改为逐语言检查八张错误码表，内嵌样式标记改为 `data-theme=dark`。
- 本机浏览器 + 模拟 API（仅本地临时文件，未入库）检查：浅色/深色、中文/德语/法语、1280px 与 390px 无横向滚动、窄屏导航抽屉、未保存修改拦截与放弃离开、会话失效后原地重新登录且草稿保留、未知 workspace/页面回到概览并提示。这是界面自检，不代替 finance e2e。
- 主包 491 kB（gzip 147 kB），改版前 242 kB（gzip 73 kB）；增量主要是八种语言的文本与错误码表。固定路由只登记 `main.js`，因此不按语言拆分加载。

| 需求 ID | 测试 / 审阅 | 结果（2026-11-02） |
| --- | --- | --- |
| CONSOLEUX-R-001 | `preferences.test.ts`；浏览器切换三档 | 通过 |
| CONSOLEUX-R-002 | `style-contract.test.ts` | 通过 |
| CONSOLEUX-R-003 | `style-contract.test.ts`（22 组颜色 × 浅/深） | 通过 |
| CONSOLEUX-R-004 | 审阅 | 2026-11-10 随 M4 完成，见 M4 本地验证 |
| CONSOLEUX-R-005 | `style-contract.test.ts` | 通过 |
| CONSOLEUX-R-006 | 审阅：未改服务端路由，地址全部为 hash | 通过 |
| CONSOLEUX-R-007 | `nav.test.ts`；浏览器入口卡片 | 通过 |
| CONSOLEUX-R-008 | 审阅：分组导航与页面集合 | 通过 |
| CONSOLEUX-R-009 | 本地浏览器 | 本地通过；finance e2e 未执行 |
| CONSOLEUX-R-010 | `nav.test.ts`；本地浏览器 | 通过 |
| CONSOLEUX-R-011 | 本地浏览器 390px | 本地通过；finance e2e 未执行 |
| CONSOLEUX-R-012 | 审阅：顶栏会话标签与 5 分钟横幅 | 通过 |
| CONSOLEUX-R-013 | 本地浏览器 + 模拟会话失效 | 本地通过；finance e2e 未执行 |
| CONSOLEUX-R-020 | 审阅：页面内错误与断网横幅 | 通过 |
| CONSOLEUX-R-021 | 审阅 | 2026-11-10 随 M4 完成，见 M4 本地验证 |
| CONSOLEUX-R-022 | 本地浏览器（设置页草稿） | 通过 |
| CONSOLEUX-R-023 | 原生模态 `dialog`；本地浏览器 | 本地通过；finance e2e 未执行 |
| CONSOLEUX-R-024 | 审阅：`theme.css` reduced-motion 规则 | 通过 |
| CONSOLEUX-R-025 | `messages.test.ts` | 通过 |
| CONSOLEUX-R-042 | `messages.test.ts` | 通过 |
| CONSOLEUX-R-043 | `messages.test.ts`、`preferences.test.ts` | 通过 |
| CONSOLEUX-R-044 | `messages.test.ts`、`problems.test.ts`、Go 错误码门禁 | 通过 |
| CONSOLEUX-R-045 | `messages.test.ts`；审计时间、计划到期、备份大小已改用 `Intl` | 通过 |

R-004 不在 M1 归属内，记录在此只为说明现状。顶栏“运行中任务数”已随 M4 的 R-015/R-016 实现。

### M2 本地验证（2026-11-03）

基线 HEAD `90750a9b` 加本轮及 M1 未提交改动；工作区另有他人未提交改动（含新增的 bookkeeping、mail 相关文件）。

| 需求 ID | 测试 / 审阅 | 结果（2026-11-03） |
| --- | --- | --- |
| CONSOLEUX-R-030 | `configschema` 与 `runner` 的 presentation 测试 | 通过 |
| CONSOLEUX-R-031 | `TestPresentationFileRejectsUnknownKeysAndVocabulary` | 通过 |
| CONSOLEUX-R-032 | `TestBuiltinParametersHaveCompletePresentation`（26 个 Module，228 项） | 通过 |
| CONSOLEUX-R-033 | 同上（全局 18 项） | 通过（范围按 2026-11-03 确认限定为全局参数） |
| CONSOLEUX-R-034 | `TestGetConfigLocalizesFieldPresentationFromAcceptLanguage`；`web/src/api/config.test.ts` | 通过 |
| CONSOLEUX-R-035 | 审阅：校验路径不读取展示信息；`web/src/config/controls.test.ts` 换算用例 | 通过（前端部分 2026-11-10 随 M3 验证） |
| CONSOLEUX-R-047 | 审阅：前端只读取 `ConfigField` 的单语文本，无 Module 字典 | 通过 |
| CONSOLEUX-R-050 | `TestBuiltinCatalogEntriesNameAndSummaryInEveryLanguage`（18 条） | 通过 |

- `go test ./internal/configschema ./internal/application ./internal/api/... ./internal/appcatalog ./internal/modulepackage ./internal/moduledocs ./internal/webui ./cmd/...` 通过；`go run ./cmd/gen-module-docs --check` 通过。
- 完整 `go test ./internal/runner` 有 4 项失败，均与本轮无关：3 项是 macOS 上“managed temporary storage requires a local Linux filesystem”的已知平台限制；
  `TestBundledParameterSchemaEvidenceInventory` 的差异只有他人新增的 `bookkeeping.*` 约束。需在 Linux 上复验完整 Runner 门禁。
- 前端：`typecheck`、`npm test`（125 项）通过。

### M3 本地验证（2026-11-10）

基线同 M2，另加本轮未提交改动。浏览器检查使用本机模拟 API（数据由内置 Module 的真实 `GET /config` 结果导出），不是 finance 验收。

| 需求 ID | 测试 / 检查 | 结果（2026-11-10） |
| --- | --- | --- |
| CONSOLEUX-R-036 | `controls.test.ts` 控件选择；浏览器检查开关、分段、单位、列表、成对值、JSON、时区建议与域名完整地址 | 通过 |
| CONSOLEUX-R-037 | `controls.test.ts` 默认来源与必填；浏览器检查默认值、继承与恢复默认 | 通过 |
| CONSOLEUX-R-038 | `controls.test.ts` 影响标记与只读判定；浏览器检查只读原因与操作指引 | 通过 |
| CONSOLEUX-R-039 | 浏览器检查：敏感字段只显示已设置/未设置，替换后浏览器存储只有语言偏好 | 通过 |
| CONSOLEUX-R-040 | `controls.test.ts` 分节顺序、高级折叠与搜索 | 通过 |
| CONSOLEUX-R-041 | `controls.test.ts` 修改列表与冲突重放；`model.test.ts` 新增响应式回归用例；模拟 API 下确认抽屉、412 冲突重载与保存后跳转部署页 | 本地通过；finance e2e 未运行 |

- 前端：`typecheck`、`npm test`（132 项）、两个构建与 `check:api` 通过。`main.js` 548 kB（gzip 160 kB），超过 Vite 500 kB 提示线，主要来自八种语言文本。
- Go：`configschema`、`application`、`api/httpapi`、`webui` 通过；`runner` 的 presentation 测试通过。
- 浏览器检查中发现并修复：草稿新增键不触发界面更新（`documentValue` 用 `hasOwnProperty` 读取 Vue 响应式对象不被追踪）。

### M4 本地验证（2026-11-10）

基线同 M3，另加本轮未提交改动。浏览器检查使用本机模拟 API（不入库），不是 finance 验收。

| 需求 ID | 测试 / 检查 | 结果（2026-11-10） |
| --- | --- | --- |
| CONSOLEUX-R-004 | `components.test.ts` 状态徽章同时输出符号与文字；审阅各页状态改用 `StatusBadge` | 通过 |
| CONSOLEUX-R-014 | 模拟 API：概览卡片、待处理列表与跳转；`TestOpenAPISystemCertificateAccessContract` | 本地通过；finance e2e 未运行 |
| CONSOLEUX-R-015 | `jobs.test.ts`；模拟 API：启停确认后打开任务抽屉、顶栏计数 | 本地通过（计划任务例外 2026-11-11 已确认）；finance e2e 未运行 |
| CONSOLEUX-R-016 | `jobs.test.ts` 终态只通知一次；`components.test.ts` 失败通知保留 | 通过 |
| CONSOLEUX-R-017 | `components.test.ts` 影响列表；模拟 API：行内停止列出实际操作链、应用前列出受影响 Module | 通过 |
| CONSOLEUX-R-018 | `components.test.ts` 未输入名称时确认按钮禁用；`deployment/model.test.ts` 风险确认改为 workspace 名 | 通过 |
| CONSOLEUX-R-019 | 单元测试：密码框显示将执行的动作与目标；模拟 API：提交应用与查看本地管理员密码在对话框内重新认证后继续 | 本地通过；回滚密码框说明 nans.lan .16 真机通过，应用密码框说明未上真机；finance e2e 未运行 |
| CONSOLEUX-R-021 | 审阅：列表首次加载骨架屏与空状态下一步说明 | 通过 |
| CONSOLEUX-R-026 | `modules/model.test.ts` 差异分组与移除置顶；模拟 API：三步流程与差异表 | 本地通过；finance e2e 未运行 |
| CONSOLEUX-R-027 | 审阅与模拟 API：详情标签按内容显示，破坏性命令只显示 CLI 命令 | 通过 |
| CONSOLEUX-R-028 | 模拟 API：无宿主动作服务时整页说明原因；确认对话框列出变更并要求输入名称 | 本地通过；finance e2e 未运行 |
| CONSOLEUX-R-029 | `TestAuditListFiltersByTypeActorOutcomeAndTimeBeforePagination`；`audit/model.test.ts`；模拟 API 筛选 | 本地通过；finance e2e 未运行 |
| CONSOLEUX-R-051 | `TestModuleReadRoutesExposePublicStateAndConfigETag`、`TestModuleManagementEnableDisableUsesManagedConfigCAS`、`api/modules.test.ts` | 通过 |
| CONSOLEUX-R-052 | `TestBrowserNavigationErrorsRenderAnHTMLPage`（2026-11-12 用户要求：页面出错不显示 JSON） | 通过 |
| CONSOLEUX-R-053 | `TestModuleSelectionReadsAreOpenInBootstrap`、`modules/selection.test.ts`、`nav.test.ts`；本机预览（真实 config/Module 路由 + 临时 workspace）：选中记账连带 Traefik/Lego、`iam` 提示、保存后转到配置分页、390px 无横向滚动 | 本地通过；nans e2e 未运行 |
| CONSOLEUX-R-054 | Go `options` 投影经本机预览核对（DNS 服务商 22 项、ddns_go 获取方式中文名）；`vitest` 全部通过；浏览器核对两栏排版、语言名与时区偏移 | 本地通过；nans e2e 未运行 |
| CONSOLEUX-R-055 | `TestPublicJobErrorNamesFailedModuleAndStepOnly`、`TestFailedJobKeepsActivationFailureLocation`、`TestActivationFailureNamesTheFailedModule`、`api/problems.test.ts` | 通过 |
| CONSOLEUX-R-056 | `TestWorkspaceConfigDNSCredentials`（设置、未知凭据拒绝、清除、响应不泄露）、`config/controls.test.ts`；本机预览：lego 分页填写测试令牌 → 确认对话框 1 项 → 保存后三个 DNS 引擎均显示已设置 | 本地通过；nans e2e 未运行 |
| CONSOLEUX-R-057 | 本机预览：引导阶段概览显示三步与“前往部署”；无证书时显示“还没有证书” | 本地通过；nans e2e 未运行 |
| CONSOLEUX-R-058 | `config/controls.test.ts`（主次字段划分）；本机预览：应用在前、系统组件折叠计数、浏览器时区按钮、无修改可继续 | 本地通过；nans e2e 未运行 |
| CONSOLEUX-R-059 | `modules/selection.test.ts`（叶子/基础设施/附加组件分组、能力标签、契约默认提供者与数据库归入基础设施）；本机预览：缺少 IAM 提示与提供者对话框、概览第 1 步 | 本地通过；nans e2e 未运行 |
| CONSOLEUX-R-060 | `TestBuiltinParametersHaveCompletePresentation`（28 个 Module 的名称与简介八语言齐全）、`TestModuleIconUsesThePortalThemeFirst` | 通过；修改了 28 个 Module 的 `presentation.yml`，发布前需按 Module revision 规则升 revision |
| CONSOLEUX-R-061 | `TestWorkspaceConfigDomainDNSProvider`、`TestWorkspaceConfigInheritsFrom`、`TestEnginesInheritTheDeploymentDNSProvider`、`config/controls.test.ts`、`config/inherited.test.ts`（含未保存草稿的继承显示） | 本地通过；nans e2e 未运行 |
| CONSOLEUX-R-062 | `go test ./internal/api/httpapi`（授权映射）；nans 审计中复现 `csrf_mismatch` 后修正 | 本地通过；nans e2e 未运行 |
| CONSOLEUX-R-063 | `go test ./internal/api/httpapi`；nans 复现：MeshCentral 需要 IAM 但未设置 `identity.iam.provider` | 本地通过；nans e2e 未运行 |
| CONSOLEUX-R-064 | `TestWorkspaceConfigRejectsTwoIAMProviders`、`TestWorkspaceConfigAcceptsIAMProviderFromConsole`、`TestConsoleIAMSelectionAcceptsConfiguredPair`、`modules/selection.test.ts`（含 `splitIAMProviders`） | 本地通过；2026-11-29 按协议分开指定 IAM 后改写需求并重跑单元，nans e2e 未运行 |
| CONSOLEUX-R-065 | `modules/selection.test.ts`（规则驱动的互斥与配置路径）、`go test ./internal/api/httpapi` | 本地通过；nans e2e 未运行 |
| CONSOLEUX-R-066 | `TestBootstrapTransactionMayRefreshTheModuleLock`、`TestBootstrapTokenRoutesCoverBootstrapHTTPRoutes`；nans 临时 workspace：`module update` 后 `plan` 通过 | 本地通过；nans e2e 未运行 |
| CONSOLEUX-R-067 | `TestPublicJobErrorExplainsModuleUpdateFailures`、`TestExecutorStoresPreflightFailureReason`、`TestRedactSensitiveValuesKeepsTheReason`、`TestActivationFailurePublishesOnlyTheBarrierReason`、`TestStartDeploymentPublishesFailedCredentialBarrier`、`jobs/model.test.ts` | 本地通过；nans e2e 未运行 |

- 前端：`typecheck`、`npm test`（28 文件 143 项）、两个构建与 `check:api` 通过。`main.js` 657 kB（gzip 195 kB）。
- Go：`api/httpapi`、`application`、`appcatalog`、`webui` 与 runner 的 Module 测试通过。
- 浏览器检查中发现并修复：任务完成会让部署页丢弃刚生成的计划（任务完成曾递增 `configRevision`）；Module 设置标签在
  390px 下嵌套卡片溢出 7px。
- `WorkspaceLifecycle.vue` 保留为 Module 列表下方的多 Module 启停区：临时存储测试 `TEMP-T-010` 依赖该组件。

### M5 本地检查（2026-11-11）

- R-046 预检：本机模拟 API 上 8 种语言 × 桌面（1009px）与 375px，逐页（概览、全局设置、Module 列表、详情四个标签、部署、网络、
  备份、宿主、任务、审计、访问）检查元素是否越出视口右边缘与按钮文字截断。发现并修复两处：审计页在桌面宽度被长审计详情撑宽
  （页面区块作为 grid 子项缺 `min-width: 0`）；375px 下「命令」标签的 CLI 命令行不换行。修复后全部通过。深色与浅色抽查德语
  概览与 Module 列表。这是预检，不代替 finance 验收。
- R-048：审阅参考页所列文件、函数与测试名均存在。
- R-049：见 M5 检查表。

### e2e 执行记录

| 需求 ID | 脚本/入口 | 环境与基线 | 日期 | 结果 |
| --- | --- | --- | --- | --- |
| CONSOLEUX-R-009 | 手工 | finance 浏览器（Chrome，经 SSH 隧道）；anasd-finance `0.0.0-native.20261111.4`，基线 HEAD `feb3934a` 加未提交改动 | 2026-11-11 | 通过：刷新、后退、前进与直接打开地址保持同一 workspace 与页面；未知 workspace 回到概览并提示 |
| CONSOLEUX-R-011 | 待新增 | finance 浏览器 | — | 未运行 |
| CONSOLEUX-R-013 | 待新增 | finance 浏览器 | — | 未运行 |
| CONSOLEUX-R-014 | 手工 | finance 浏览器（Chrome，经 SSH 隧道）；anasd-finance `0.0.0-native.20261111.4`，基线 HEAD `feb3934a` 加未提交改动 | 2026-11-11 | 部分通过：修复后概览逐卡加载，部署、任务、备份、证书卡片与跳转正确；Module 卡片因 Module 接口 500（见阻塞 B1）未显示 |
| CONSOLEUX-R-015 | 手工 | finance 浏览器（Chrome，经 SSH 隧道）；anasd-finance `0.0.0-native.20261111.4`，基线 HEAD `feb3934a` 加未提交改动 | 2026-11-11 | 部分通过：`按锁同步` 后自动打开任务抽屉并显示实时事件、顶栏计数，Esc 关闭后焦点回到按钮；结束通知未验证（任务被阻塞 B3） |
| CONSOLEUX-R-019 | 待新增 | finance 浏览器 | — | 未运行 |
| CONSOLEUX-R-023 | 待新增 | finance 浏览器 | — | 未运行 |
| CONSOLEUX-R-026 | — | finance 浏览器（Chrome，经 SSH 隧道）；anasd-finance `0.0.0-native.20261111.4`，基线 HEAD `feb3934a` 加未提交改动 | 2026-11-11 | 阻塞：B1 |
| CONSOLEUX-R-028 | 手工 | finance 浏览器（Chrome，经 SSH 隧道）；anasd-finance `0.0.0-native.20261111.4`，基线 HEAD `feb3934a` 加未提交改动 | 2026-11-11 | 通过：anasd-finance 无宿主动作服务，宿主页整页说明原因、无禁用控件 |
| CONSOLEUX-R-029 | 手工 + API | finance 浏览器（Chrome，经 SSH 隧道）；anasd-finance `0.0.0-native.20261111.4`，基线 HEAD `feb3934a` 加未提交改动 | 2026-11-11 | 通过：时间、操作者、事件前缀、结果组合筛选正确，空结果有下一步说明；带筛选的服务端分页 4+1 条正确；页面「加载更多」未触发（finance 仅 36 条，页大小 50） |
| CONSOLEUX-R-041 | — | finance 浏览器（Chrome，经 SSH 隧道）；anasd-finance `0.0.0-native.20261111.4`，基线 HEAD `feb3934a` 加未提交改动 | 2026-11-11 | 阻塞：B1 |
| CONSOLEUX-R-046 | 待新增 | finance 浏览器 | — | 未运行 |
| CONSOLEUX-R-068 | 手工（内置浏览器） | nans.lan，发布包 `0.0.0-native.20261127.10`（第 1 批：外壳、登录入口、对话框、任务抽屉、通知） | 2026-11-27 | 部分通过：登录入口在真实 CSP 下渲染正常、无 CSP 报错；登录后的外壳、导航、对话框未在浏览器中走（需要用户输入令牌）；第 2、3 批未开始 |
| CONSOLEUX-R-070 | 手工 | nans.lan，anasd `0.0.0-native.20261225.13`，部署 `20261226T195353Z-80557b7e`；源码为未提交工作树 | 2026-12-26 | 部分通过：`ddns_go`、`ddns_updater` 按名称停止后应用时区变更，二者保持停止并有跳过警告；依赖拒绝、回滚和失败恢复未在真机执行，只有 `internal/runner/stopped_modules_test.go` |

finance 验收发现（2026-11-11）：

- 已在本轮修复并在 finance 复验：概览改为逐卡加载，慢数据源只让本卡显示「正在读取…」；运行状态为「部分异常」时列入待处理；
  对话框关闭后焦点回到触发元素（异步打开的任务抽屉原先因按钮请求期间被禁用而丢失焦点，且 Chrome 对无用户手势打开的对话框
  不接受取消 Esc，需在所有关闭路径恢复焦点）。
- 阻塞 B1：finance workspace 锁定本地 bundle（`bundle:*`），没有 `.anas/module-view.json`，anasd 读取配置 schema 失败
  （`config_schema_unavailable`），全局设置、Module 列表与详情、计划都不可用。`module sync` 只支持 OCI 来源。
- 阻塞 B2（后端，自 `d7403c02` 起）：列出快照时对每个快照做完整校验，逐个哈希约 3 GB 的镜像归档，finance 上单次超过数分钟，
  且持有 workspace 共享锁，期间写任务拿不到独占锁。
- 阻塞 B3（后端）：anasd 重启时运行中的写任务被标记 `needs_compensation_check`，之后同一 workspace 的写任务全部排队；
  没有 API 或 CLI 清除该标记。finance 当前因本轮重启处于此状态（`job_776bfa98`），另有 3 个排队的 `module.sync`。
- 待改进：审计「事件」按前缀匹配但无提示；任务页没有取消排队任务的入口。

### 文档同步

| 文档 | 状态 |
| --- | --- |
| [管理控制台界面改版设计](../../docs/architecture/console-redesign.md) | 已更新：M1、M3、M4 已实现部分；§2.2 地址、§4 确认与任务跟踪、§5 页面按实现改写 |
| [服务生命周期指南](../../docs/guide/service-lifecycle.md)（含英文） | 已更新：行内启停与多 Module 启停区、Module 详情地址 |
| `api/openapi.yaml` | 已更新：`ModuleState.applications`、审计筛选参数、`certificate_expires_at` |
| `web/README.md` | 已更新：外壳、主题、语言与检查 |
| 界面语言支持参考页 | 待 M5 |
| Module 接入规范、配置参考（含英文） | 已更新：presentation.yml、配置 API 展示字段、`B` 单位与存储单位约定 |
| 应用目录设计、门户技术文档（目录文本语言范围） | 已更新 |
| [应用目录要求](../requirements/app-catalog.md) `APPCAT-R-040` 措辞与 §1.1 | 已更新，指向 `CONSOLEUX-R-050` |
