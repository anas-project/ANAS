---
doc_type: plan
status: implementing
created: 2026-08-26
updated: 2026-12-05
---

# Casdoor IAM Provider 实施计划

r10 的正式双架构镜像、OIDC/Nextcloud、目录撤权、受管凭据轮换、空工作区恢复与
生命周期验收是 2026-10-06 的历史通过基线，见本文对应记录。
**2026-11-02 重开：当前 3.143.0-r13 为 `developing`。撤权重试缺陷已修复并通过定向反例，当前正式镜像发布验收未闭合。**
ARM64 为 QEMU 目标 helper 执行，SAML 应用会话终止与 SLO 待实现；首次建号延迟保留观察。
以下历史快照保留 2026-08-26—27 与 r10 的结果，不用旧结果代替当前 r13 验收。

验收依据是[Casdoor IAM Provider 集成要求](../requirements/casdoor-iam.md)的需求矩阵。通用架构依据为
[IAM Capability 设计](../../../../docs/architecture/iam-capability-design.md)；没有另建 Casdoor 专属架构文档。
历史 M1—M5 已完成；真实 Samba/Casdoor 目录收敛、OIDC/SAML 登录、OIDC 用户/管理员会话撤销、
恢复管理员、空 workspace 备份恢复、多架构生命周期与受管凭据轮换均已通过隔离 E2E。固定版本
SAML SLO 的不发布决策已有源码审计。当前计划的 M2/M5 重开，历史生命周期提升不代表当前候选通过。

服务器地址与连接信息只登记在 Git 忽略的 `docs/private/test-servers.md`。远程测试只能在用户明确
指定的服务器执行，并必须使用独立 network namespace、Docker socket、data-root 和 workspace，
不得接触服务器现有容器或数据。

## 1. 需求归属与状态

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M1：Module、数据库、协议注册、恢复账号与静态边界 | R-001—R-005、R-017—R-018、R-020—R-021、R-026、R-030、R-032—R-033、R-040 | 已完成 |
| M2：Samba 目录事件订阅与运行时 E2E | R-006—R-014 | 实施中；历史通过保留，当前失败重试与任务处理反例已修复，真实候选验收待完成 |
| M3：删除/停用、Group 门禁、永久锚点与 OIDC/SAML 登录 | R-015—R-016、R-019、R-022—R-025 | 已完成 |
| M4：OIDC 会话撤销与 SAML SLO | R-027—R-029、R-031 | 已完成 |
| M5：恢复、备份、升级、密钥轮换与发布 | R-034—R-039 | 实施中；历史通过保留，r13 正式制品与发布复验未完成 |
| 2026-10-20 缺陷：并发 LDAP 导入串行化 | R-041 | 单元通过；finance 新镜像复验待执行，见文末 |

## 2. 已完成落地快照

- M1 已固定 Casdoor `3.143.0`，接入 PostgreSQL Resource、Traefik、OIDC/SAML registration、
  稳定 Secret 和 `admin_casdoor` 本地恢复账号；Hook/Helper 单元测试覆盖已声明边界。
- M2 已接入 Samba 持久目录事件日志，完成事件过滤、防抖、最小间隔、日志轮换、不完整尾记录、
  失败重试、原子游标和受限 profile 刷新。
- 2026-08-26 在用户明确指定服务器的隔离 Docker daemon 完成新增用户、profile 更新、突发合并和
  游标重启恢复 E2E；测试脚本清理一次性目录账号。
- M3 已落地并通过目录权威 E2E 的实现：目录订阅器按永久锚点收敛改名/停用/删除，把 Samba 锚点写入
  Casdoor `ExternalId` 而不修改其不可变 User ID，并直接查询受信任
  LDAPS 计算递归受管组，并以 Casdoor Group/Role/Application Permission 执行 `ALLOW_GROUPS`；
  OIDC custom claim 与 SAML 属性均从同一永久锚点和受管 Role 发出。
- 2026-08-26 在同一隔离环境复验事件订阅，并完成目录权威 E2E：直接/递归组加入与移除、账号
  停用/恢复、改名和删除均收敛；恢复与改名保持 Casdoor 不可变 User ID 和 Samba `ExternalId`。
- r8 从 Casdoor `3.143.0` 固定提交和校验过的源码包构建，受控补丁只扩展 SAML
  `$user.displayName`/`$user.externalId` 模板、OIDC exact `sid` 用户/管理员 back-channel、两分钟
  Logout Token、失败可观测性和 PostgreSQL 保留列安全查询；OIDC access/refresh token 有效期固定为
  1 小时/30 天。
- 2026-08-27 在同一隔离环境完成真实 OIDC 与 SAML E2E：RS256/JWKS 和 assertion 签名、协议字段、
  目录属性、六类授权矩阵、停用/撤权/改名/删除、永久锚点应用建号以及 `Admins` 应用权限与降权均通过。
- 2026-08-27 真实 OIDC logout Consumer E2E 已覆盖用户正常退出、管理员无浏览器精确删除 session、
  同用户多 session/其他用户隔离、原 Cookie 撤销、Logout Token 签名与字段、重放拒绝以及测试后
  Consumer 配置恢复。
- 固定版本源码只有 SAML assertion `SessionIndex` 生成，没有 `LogoutRequest`、`LogoutResponse` 或
  Single Logout 消费路由，因此继续不发布 SLO endpoint/binding。
- M5 已完成 `admin_casdoor` 真实登录、成功轮换和注入失败回滚；候选 bcrypt 应用后失败时恢复旧值，
  Secret Store 和 active deployment 保持不变。
- Btrfs snapshot 备份已恢复到空 workspace；PostgreSQL、签名材料、Consumer Secret、订阅游标、
  本地管理员 inventory 和 deployment metadata 均恢复，原 Samba 锚点、Casdoor `sub` 与 JWKS 签名保持。
- amd64 最新 r8 已完成真实冷启动、直接容器重启、r9 测试 revision 升级及 `data_touched=false` 制品
  回滚；arm64 使用 build-platform 原生交叉编译和固定摘要静态 QEMU 非特权运行探针，未修改宿主 binfmt。
- 签名密钥轮换验证新 `kid`、旧 token 一小时重叠信任；Portal client secret 轮换验证新值可用、旧值
  立即拒绝；注入失败时上一 deployment、应用值与 Store generation 全部恢复。

## 3. M3 实施检查表

- [x] 扩展目录同步，使删除、禁用和组移除在 Casdoor 本地影子记录及新凭据签发上确定性收敛。
- [x] 为通用 `ALLOW_GROUPS` 建立 Casdoor 可证明等价的 Application/Permission/Role 策略；若固定版本
  无法表达，则停止发布级评估并回到需求范围决策。
- [x] 让 OIDC 与 SAML 使用可由 Samba `anasIdentityAnchor` 证明的稳定身份映射，覆盖改名不重复建号。
- [x] 建立真实 OIDC Authorization Code 和 SAML HTTP fixture，检查签名、claim、允许/拒绝、
  应用建号、管理员映射与撤权结果。

## 4. M4 实施检查表

- [x] 用声明 back-channel endpoint 的真实 OIDC Consumer 验证用户退出和管理员删除 IAM session。
- [x] 保存登出前应用 Cookie，断言目标会话失效、其他会话不受影响，并验证 Logout Token 字段与重放拒绝。
- [x] 审计固定 Casdoor 版本的 SAML SLO；因没有 LogoutRequest/LogoutResponse 消费路由，不发布
  metadata/binding，也不伪造无法执行的浏览器 E2E。
- [x] 对不支持的登出方向保持字段为空，并同步 README、技术文档和 IAM 支持清单。

## 5. M5 实施检查表

- [x] 运行真实 `admin_casdoor` 登录、成功轮换与失败回滚 E2E。
- [x] 从空 workspace 恢复 PostgreSQL、签名材料、Consumer Secret、订阅游标、账号 inventory 和
  deployment metadata，复验原用户登录及锚点映射。
- [x] 完成 amd64/arm64 固定源码构建、冷启动、重启、升级与安全回滚证据。
- [x] 定义签名密钥和 client credential 的轮换/信任重叠/失败恢复语义，并复验登录及旧凭据失效。
- [x] 补齐运维与迁移文档；全部需求完成后生成索引状态并单独审阅生命周期提升。

## 6. e2e 执行记录

| 需求 ID | 脚本 | 环境 | 执行日期 | 结果 |
| --- | --- | --- | --- | --- |
| R-014 | `test-env/scripts/server-casdoor-directory-events-e2e.sh` | 用户明确指定服务器；专用 netns、workspace、Docker socket 与 data-root | 2026-08-26 | **通过**：停止订阅时保持陈旧，恢复后新增导入、profile 刷新、三事件合并为一次同步、游标重启不重放与清理通过 |
| R-015 | `server-casdoor-directory-authority-e2e.sh` + OIDC/SAML 协议 E2E | 同一隔离 Samba AD + Casdoor + Consumer | 2026-08-27 | **通过**：停用/删除均清组并禁止新登录与 token/assertion；恢复后复用原永久身份 |
| R-016 | `server-casdoor-directory-authority-e2e.sh` + OIDC/SAML 协议 E2E | 同一隔离 Samba AD + Casdoor + Consumer | 2026-08-27 | **通过**：直接/递归组加入与移除传播，撤权后 OIDC/SAML 均停止签发应用凭据 |
| R-019 | `test-env/scripts/server-casdoor-oidc-e2e.sh` | 真实 confidential Consumer HTTP fixture + RS256/JWKS verifier | 2026-08-27 | **通过**：Authorization Code 交换、签名/claim/有效期、允许/拒绝、永久锚点建号及最终应用权限通过 |
| R-022 | `test-env/scripts/server-casdoor-saml-e2e.sh` | 固定 Go SAML SP fixture + metadata trust/assertion verifier | 2026-08-27 | **通过**：签名、request ID、Destination、Issuer、Audience、NameID、时效、属性和应用权限通过 |
| R-023 | OIDC/SAML 协议 E2E | Samba 六类账号矩阵 + 两类 Consumer | 2026-08-27 | **通过**：直接 `APP_nextcloud`、`APP_all`、`Admins`、递归组允许；无组和禁用账号拒绝 |
| R-024 | OIDC/SAML 协议 E2E | Samba 改名 + 永久锚点键控的 Consumer fixture | 2026-08-27 | **通过**：改名保持 Samba 锚点和 Casdoor 身份，Consumer 更新原应用账号且账号总数不增加 |
| R-025 | OIDC/SAML 协议 E2E | 管理员授权、普通组不提权、`Admins` 移组降权 | 2026-08-27 | **通过**：`Admins` 映射 `app-admin`；保留 `APP_nextcloud` 并移出 `Admins` 后同一应用账号降为 `user` |
| R-027 | `test-env/scripts/server-casdoor-oidc-logout-e2e.sh` | 真实 Authorization Code Consumer + back-channel receiver | 2026-08-27 | **通过**：用户正常退出后原应用 Cookie 被拒绝，同用户和其他用户会话不受影响 |
| R-028 | `test-env/scripts/server-casdoor-oidc-logout-e2e.sh` | Casdoor 管理 API + 同用户双 session | 2026-08-27 | **通过**：无用户浏览器参与，按 exact `sid` 删除目标 session 并只撤销目标 Cookie |
| R-029 | `test-env/scripts/server-casdoor-oidc-logout-e2e.sh` | RS256/JWKS verifier + Logout Token 重放负例 | 2026-08-27 | **通过**：`iss/aud/sub/iat/exp/jti/events/sid`、两分钟时效、签名、多会话隔离与重放拒绝通过 |
| R-031 | 固定提交源码审计 + Module 不发布断言 | Casdoor `1ee6deb8…` 路由与 SAML 实现 | 2026-08-27 | **满足条件**：固定版本没有 SLO 消费路径，故不声明 SAML SLO；若未来声明，必须先新增完整签名浏览器 E2E |
| R-034 | `test-env/scripts/server-casdoor-local-admin-e2e.sh` | 真实 Casdoor + PostgreSQL | 2026-08-27 | **通过**：`admin_casdoor` 登录、新密码生效、旧密码失效；应用接收候选后的注入失败恢复旧 bcrypt、Store 与 active deployment |
| R-035 | `test-env/scripts/server-casdoor-restore-e2e.sh` | Btrfs snapshot → 空 workspace | 2026-08-27 | **通过**：数据库、签名、Consumer Secret、游标、inventory 与 deployment metadata 恢复；原锚点、`sub`、JWKS 签名和真实登录保持 |
| R-036 | `test-env/scripts/server-casdoor-lifecycle-e2e.sh` | amd64 真实运行 + arm64 固定源码构建/非特权运行 | 2026-08-27 | **通过**：最新 r8 冷启动/直接重启、r9 测试 revision 升级、`data_touched=false` 回滚和状态保持；arm64 返回 `aarch64` |
| R-037 | `test-env/scripts/server-casdoor-key-rotation-e2e.sh` | 签名密钥、client credential 与真实 Consumer | 2026-08-27 | **通过**：新 `kid` 签发、旧 token 重叠信任；Portal 新 Secret 可用且旧值拒绝；注入失败恢复 deployment、应用值与 Store generation |

## 7. 发布审阅记录

| 需求 ID | 审阅材料 | 日期 | 结果 |
| --- | --- | --- | --- |
| R-038 | `docs/operations/casdoor-iam.md` + 英文镜像 + Module README/技术文档 | 2026-08-27 | **通过**：轮换、恢复、升级/回滚、故障恢复、Provider 切换、弃用和未支持能力均已记录 |
| R-039 | Module/需求/计划/支持清单同步 + 发布门禁 | 2026-08-27 | **通过**：R-001—R-040 强制范围均有证据或明确不支持决策，生命周期提升为 `release` |

## 8. 验证命令

```bash
go test ./modules/casdoor/hook
(cd modules/casdoor/casdoor/helper && go test ./...)
(cd modules/casdoor/casdoor/helper && go vet ./...)
go run ./cmd/gen-module-docs --check
npm run docs:check-requirements
npm run docs:requirement-status
npm run docs:check-requirement-status
npm run docs:check-status
npm run docs:build
bash -n test-env/scripts/server-casdoor-directory-events-e2e.sh
bash -n test-env/scripts/server-casdoor-directory-authority-e2e.sh
bash -n test-env/scripts/server-casdoor-oidc-e2e.sh
bash -n test-env/scripts/server-casdoor-oidc-logout-e2e.sh
bash -n test-env/scripts/server-casdoor-saml-e2e.sh
bash -n test-env/scripts/server-casdoor-local-admin-e2e.sh
bash -n test-env/scripts/server-casdoor-restore-e2e.sh
bash -n test-env/scripts/server-casdoor-lifecycle-e2e.sh
bash -n test-env/scripts/server-casdoor-key-rotation-e2e.sh
(cd test-env/fixtures/casdoor-oidc-logout-consumer && go test ./... && go vet ./...)
(cd test-env/fixtures/casdoor-saml-consumer && go test ./...)
```

远程 E2E 必须由用户明确指定服务器，并显式设置该测试专用的 `DOCKER_HOST`；脚本首先 source
`server-require-isolated-docker.sh`。报告写入 Git 忽略且权限为 `0600` 的 `test-env/reports/`。

## 9. 已知限制与发布观察

- 固定版本 SAML SLO 已完成不支持决策并保持不发布；未来上游新增消费路径时必须重新进入需求与 E2E，
  不能沿用本次条件满足结论声明支持。
- arm64 在指定服务器以固定源码交叉构建并用固定摘要 QEMU 做非特权目标运行探针；真实 IAM 协议、
  数据恢复和升级/回滚运行矩阵在 amd64 隔离部署完成，未声明 arm64 性能或宿主特定结论。
- 制品回滚不会回退数据；R036 只验证 `data_touched=false`。需要回退数据时必须使用独立、显式的
  snapshot restore 流程，不能把两者混为同一操作。


## 当前发布范围验收结论（2026-10-06，2026-10-07 整理）

验收依据为当前 Casdoor 需求矩阵。已确认的发布范围以 OIDC 为主，SAML SLO/应用会话终止列为后续待实现，首发不要求旧账号迁移；不把该范围扩大为全部 SAML 功能通过。

正式 Dockerfile amd64/arm64 构建、OIDC 身份/refresh/UserInfo、目录撤权/持久重试与双 client 隔离、真实 Nextcloud 改名原 UID/文件与 Cookie 撤权、恢复管理员/签名密钥/Portal secret 轮换及注入失败恢复、Btrfs 空工作区恢复、冷启动/直接重启/临时 revision 切换和回滚全部通过。可选 SAML 签名协议回归通过，SLO 未执行且未声明。ARM64 仅完成 QEMU 目标 helper 探针，不代表完整 ARM 服务器部署。Module 已标 release，没有据此推送镜像或发布外部发行版。

amd64 镜像：`sha256:9c843a8e6300beb659b05872f8a646715ad50f2bf2c318939e585e4f46559b04`；ARM64 导出索引：`sha256:89432941730c0ea5d351803d16d98ad7dfa9e6a65e51f36163e207303a0cd7a8`。20 个生产文件和 4 个生命周期/轮换脚本摘要与当轮本地一致。首次建号延迟和一次 45 秒回调超时原因仍待定位；后续复验通过不能解释为根因已修复，不自动新增性能门槛，若需要新门槛须先确认需求。

远端证据：finance `/home/whl/anas-casdoor-test-20261003/casdoor-release-20261006/`，包含正式构建、各阶段失败与最终复验。原始凭据和恢复包不进入 Git。本地脱敏 evidence、source-hashes、test-hashes 及原报告已迁入 Git 忽略的 `test-env/reports/2026-10-07-review-consolidation/`，逐文件 SHA-256 见该目录 manifest；本机副本尚未成为共享持久归档。

下一步：当前已确认 OIDC 发布验收范围无阻塞；SAML SLO/应用会话退出仍按已有待办推进，首次建号延迟继续观察。

## 2026-10-20：并发 LDAP 导入产生 `<uid>_` 重复账号

**现象。** finance 门户验收（夹具前缀 `pua7597e3c2`）在 05:56:32—33（+08）新建 7 个 AD 测试用户后，
其中 6 个在 Casdoor 各有两条记录：`<uid>` 与 `<uid>_`，`ldap` 相同，均由 `app-anas-directory`
在同一秒创建。目录订阅器此后每轮报 `Casdoor users X and X_ share identity anchor` 并整批失败，
`anas_finance_casdoor_dirwatch` 持续 unhealthy，目录到 IAM 的同步全部停滞。

**根因。** 上游 `object.SyncLdapUsers` 先按 LDAP UUID 查已有用户，再逐个插入缺失用户，中间无锁。
5 分钟自动同步 goroutine 与订阅器调用的 `sync-ldap-users` API 在同一 Casdoor 进程内并发执行时，
两边都判定新用户缺失；后插入者经 `buildLdapUserName` 重名回退得到 `<uid>_<uidNumber>`，
AD 用户 `uidNumber` 为空，所以是 `<uid>_`。

**方案取舍（复杂度：低）。** 选用 `0009-ldap-user-sync-serialization.patch`：在 `SyncLdapUsers`
入口加进程内互斥锁，自动同步、API 和管理界面三条路径共用该入口，后一次导入必然看到前一次的结果。
新增约 10 行代码和 1 个源码测试，不新增组件、配置或运维步骤；Casdoor 为单副本容器，进程内锁覆盖全部
导入方。未选方案：关闭上游自动同步会违反 R-013 的兜底要求；在订阅器侧加锁覆盖不到上游 goroutine；
由订阅器按锚点预建用户或自动修复 `_` 重复，需要复制上游建号字段或删除账号，逻辑多且有误删风险。
若将来 Casdoor 多副本运行，进程内锁不再充分，须重新评估（例如数据库唯一约束）。

**验证。** 源码测试 `TestAnasLdapUserSyncSerializesImports` 用上游“先查后插”模型并发导入同一用户：
不经锁时复现 `alice`、`alice_`，经 `SyncLdapUsers` 时只得到 `alice`；临时去掉锁后该测试失败。
Dockerfile 构建阶段运行此测试。2026-10-20 在固定源码（0001—0009 依次应用）上本地通过 `go test`
与 `go vet ./object`。R-041：单元通过。finance 尚未部署含 0009 的镜像，真实并发导入复验待执行。

**finance 存量清理。** `anas` 组织开启了软删除，`delete-user` API 只会再次置 `isDeleted`，
6 条 `_` 记录已是 `isDeleted=true`，API 删除无效，只能在 Casdoor 数据库硬删除。清理前只读核对：
每条 `_` 记录的 `name = ldap || '_'`、`isDeleted`、`signupApplication = app-anas-directory`、
创建于 05:56:3x、存在同 `ldap` 的未删除原记录；`casbin_user_rule`、`permission_rule`、`session`、
`token` 中无引用。清理脚本在单个事务内按上述全部条件选择记录，数量不等于 6 即回滚；删除前把整行
导出为 JSONL，证据目录为 finance `/home/whl/anas-casdoor-dup-cleanup-20261020/`（`0700`，
文件 `0600`，含 `SHA256SUMS`）。执行结果见下方记录。

**清理记录（2026-10-20 用户批准后执行）。** 事务筛中 6 条，`DELETE 6` 后提交：`pua7597e3c2{domain,manager,normal,other,privileged,target}_`。
`deleted-rows.jsonl` SHA-256 `7adec7178058f0d2dc53118ce580b922958c109bb059e099f0399686c83b1042`，
`result.txt` SHA-256 `a8131761d496f766de21acfe5fd6065d76a202c1c13a20d0f24c67a066ca5da7`。锚点冲突随之消失。
订阅器仍未恢复：故障期间每轮同步都在锚点检查失败前写入待撤权记录，`pending-logouts.json` 累积到 6547 条，
全部属于测试用户；其中 3260 条指向已删除的 `_` 用户（无 token、无 session，只有 Immich 策略通知）。
撤权接口对这些用户返回 `directory user no longer exists`，`revokePreparedLogouts` 遇到首个错误即停，
健康状态报 `directory logout is overdue`。暴露独立缺陷：失败轮次因策略通知 `eventTimestamp` 每次不同而
无法去重，待撤权记录无限增长；用户被删除后，引用它的待撤权记录无法完成，会一直阻塞后续记录。

经用户批准，停止订阅器、备份后只移除指向 6 个已删除 `_` 用户 ID 的 3260 条记录（6547→3287，全部无 token/session），再启动。`pending-logouts.before.json` SHA-256 `321fd9d7fa9dba2c399680148e876937a12fbd29bae905ade6956e872312b838`，`pending-logouts.removed.json` SHA-256 `c002ec60a5648da3b5aeaea70ecefae7f6f8c6bdd9e1722644d0a5a2ea09d941`，同在上述证据目录。此后 LDAP 同步恢复（游标 286→310，触发无错误），但仍 unhealthy：其余 3260 条属于 5 个原记录测试用户，快照 `subject` 为空，只有 Immich 策略通知目标；`0006` 的 deliver 对空 subject 返回 `captured directory subject is invalid`，这些记录永远无法完成，同属上述“无法完成的记录永久挂起”缺陷。

经用户再次批准，停止订阅器、备份后只移除 `name` 以 `pua7597e3c2` 开头、`subject` 为空且无 token/session 的 3260 条记录（3268→8，保留另一会话夹具 `pua96083604` 的 8 条），再启动。`pending-logouts.before2.json` SHA-256 `7e8f8efb57547e972629808b8b19ba66106061e0d564370f5e71b26e191a4338`，`pending-logouts.removed2.json` SHA-256 `00db7cb098d2e51d152c42e7a471ebaba3518659e1c3909561f4e21759099408`。10:24:30（+08）订阅器恢复 healthy，`ready=true`、`pending_logouts=0`（保留的 8 条已正常投递），Casdoor `anas` 组织 157 个用户中无 `ldap` 重复、无 `_` 结尾账号。

**后续。** 上述两个撤权缺陷（失败轮次待撤权记录无限增长；引用已删除用户或空 subject 的记录永久挂起并使健康检查失败）未在本次修复，另行处理。finance 尚未部署含 0009 的镜像，R-041 的实机并发复验待新镜像部署后执行。


## 2026-11-02 发布标准复核

评审基线：`master` `6e6a777ed6e9765ad2aca4222851b7a5ed1dd4ac` 加本轮评审工作树，casdoor `3.143.0-r13`；目标为 manifest 既有范围的 release、linux/amd64 与 linux/arm64。

当前结论：不通过发布评审，M2/M5 重开。r10 的真实通过基线及其归档证据继续保留；本轮不是全套实机验收。

| 判据 | 本轮结果 |
| --- | --- |
| DIRSYNC-R-009/013、当前目录故障收敛 | 失败：临时 overlay 调用真实 sync，固定同一组撤权、LDAP 同步持续失败，三次重试产生 3 条 pending；真实 revokePreparedLogouts 的首个缺失用户错误使另一用户调用数为 0。没有修改仓库测试或连接真实目录 |
| CASDOOR-R-036/039 | 未完成当前 r13 发布复验：双架构 hook bundle 成功；本轮未构建/启动正式容器、执行真实升级或恢复。r10 历史结果不覆盖新增补丁链 |
| CASDOOR-R-040 | 文档漂移：README 的手写 release 与 manifest developing 不一致；R-001 仍固定 r10，与当前 r13 不一致，尚未改需求 |
| CASDOOR-R-041 | 既有 0009 源码测试与后续补丁链通过记录保留；真实并发导入专项复验仍缺记录。10 月 20 日“尚未部署 0009”为历史快照，后续 AUTHUX r13 部署已包含该补丁 |

当前 helper 全包与 vet 通过；两个审查反例均按预期检出缺陷并返回非零。完整根 Go 回归的三组 Runner 失败来自 macOS 不具备所需 Linux 文件系统，不能算 Linux 通过。下一步修复失败重试时间、不可完成任务及独立任务推进，补回归，再用同一正式候选完成既定实机范围；SAML SLO 后置决策不变。

本轮未发布 bundle 的源码上下文 `sha256:58cc7caa8f3ee661f8f6677fc0e20c9afe9463599b1cce5bcb083998907feaf8`，内容 `sha256:006fdf6843912ead9a483532045635cfb0cf645a6db6c5bc83828aa10b69a892`，tar SHA-256 `e4e615377a92f278dbe92856b77828a1c3c4d5983e2e228330e33ae61e9f9abe`。由 `package-module --platform all` 生成；内容包含双平台 hook，不代表容器构建/运行验收。该输入基线不含随后本轮计划及链接整理。

审查发现与后续顺序见[七模块发布评审](../../../../dev-docs/reviews/2026-11-02-seven-modules-release-readiness.md)。本轮原始日志、反例及包保存在 `/tmp/anas-release-review-20261102/`；它是本地临时证据，不是共享耐久归档。关键撤权及传密代码清单 `reviewed-source-sha256.json` 的 SHA-256 为 `e0dd189514427f3378318ccec68393c8c92a6656668a92203f90358f0955c8c2`。未执行本轮真实服务器 E2E，也未将历史通过自动计给当前候选。

## 2026-11-02 缺陷修复与候选验证（进行中）

已修复目录同步失败时重复创建撤权任务、已删除用户阻塞其他用户撤权、失败回调占满交付预算的问题。待同步任务复用既有 cutoff，同步成功后才进入已同步状态；交付按用户轮转，单目标失败不阻断其他目标。固定上游源码补丁 `0012-directory-revocation-retries.patch` 允许按捕获的 subject/授权完成已删除用户清理，并兼容没有捕获授权的旧空任务。

当前回归：helper 全包通过；固定上游源码、Go 1.25.8 的 `TestAnasRevocationDeletedUserAndLegacySubject` 通过。它们关闭已观察缺陷的单元反例，不替代真实目录通知、旧 cookie、故障重试和当前正式镜像验收。当前仍为实施中。

本轮修复源码摘要清单位于 `/tmp/anas-release-fixes-20261102/implemented-source-digests.json`，SHA-256 `2bbe7f74eadaa2ca62dccd062613fd6b5c37ed7b24aa3b68e043ee381dcd4e9a`；它是本地临时证据。finance 仅使用 `/home/whl/anas-release-test-20261102`、独立 Docker socket `/run/anas-release-test-1102.sock` 和 network namespace `anas-release-test-1102`，不切换生产 IAM。


## 2026-11-03 当前 14 补丁组合与隔离候选

在校验过的固定上游源码（SHA-256 `365d61c7e8cae30a6b1a135204c74145c9ce6c692068d3fc044404703c0f9460`）依次应用当前 0001—0014 全部补丁，均无 fuzz。`object`、`routers`、`controllers` 的认证时间、并发导入、密码状态、删除用户及无 subject 历史撤权任务、门户入口/导航/应用卡片等组合定向测试通过；helper 完整测试通过。Go 1.25.8、CGO 关闭、`-trimpath -ldflags='-s -w'` 构建 Linux amd64/arm64 server 和 helper，未混用另一任务缺少 0012 的导航候选。

当前 server 摘要：amd64 `bb17308f8bffcdf7ed5cdaaec5c1b2cf95709147b11a73c98df2c4668b39f8ec`；arm64 `06b9f1dca95c6b151d88fdec36907916b731c600312c11ee054c812fa6dd68dc`。helper 从 Git 外的干净公开源码复制目录重建，避免带入本地工作树 VCS 标记；amd64 `52f72b4867f1d5987f6e56b093e2e9b2395bce408f26559c68b7da608fbcf9f1`，arm64 `c53be72dfdd96f0e9231d8d48fc29efc8bb3e745399a15427c3843e334ec66b5`。

用户明确批准后，候选包传到 finance `/home/whl/anas-release-test-20261102/casdoor-current14-linux-candidates-1103.tar.gz`（77,790,505 字节，SHA-256 `e7e77f3395f2da9f7b1373727872395435bda27d8ffcc0bfb49fc28d98532068`），原机核验包、10 个文件及 4 个二进制摘要通过。包只含二进制、构建信息与配方，不含运行配置/密钥/用户数据。它可用于临时隔离运行验收，不代表正式 Dockerfile 双架构构建或真实目录重试已经通过。

正式 Dockerfile 的 server/helper 两个构建阶段新增可覆盖的 `GOMAXPROCS=2`、`GOMEMLIMIT=768MiB`、`GOFLAGS=-p=1` 默认构建参数，以约束共享测试机上的 Go 编译并发；不改变运行时或 Go 版本，无新增依赖。双语技术文档已同步，原模块文档生成器在仅含 Casdoor 的临时公共输入目录执行通过。公开源码增量 37（30 文件、56,243 字节）SHA-256 `f483a644deb929d9bc363744808bd25faf91b5caac99f9fc839625303ee1da1f`。

下一步仍为当前候选真实目录事件/撤权失败重试、并发 LDAP 导入、现有协议与生命周期复验，以及正式镜像发布门禁；不得用这轮组合单元测试替代真实主机验收。


2026-11-03 Portal6项及Nextcloud完整浏览器5项/WebDAV5组通过，测试会话与Mac凭据清理已完成。已精确核对Compose工作区标签后停止本任务f前缀的14个闲置容器以释放内存，保留数据，不操作默认Docker或其他任务。正式14补丁双架构构建已从队列进入amd64阶段，仍以实际Dockerfile/source校验执行；前述拷贝二进制的临时运行镜像继续只算临时验收工具。PostgreSQL旧夹具修正构建由同一maxParallelism=1 BuildKit排队；没有并发启动两组Go重编译。

Linux全仓Go门禁已排在正式Casdoor构建结束之后。使用普通用户whl、专属测试网络/缓存，768MiB内存上限与单核配额。公开源码快照3404文件/10863955字节，SHA-256 `cd2f8ec8f508a96e5f1a3ee35a9c1d3345a177d3e1c8eaec613c5b7c57f47a77`，HEAD `feb3934a65ecfb66c6832bd8de9af2125412568e` 加冻结工作树，沿用原包公开分组及排除项，逐文件摘要验证。该快照早于仅测试用途的PG MD5夹具修正；所有Go源码未因该修正改变。队列结果将记录真实通过/失败/跳过，不以Mac或静态交叉检查替代。


### 2026-11-03 正式构建分层重试（b768，进行中）

正式尝试 a 的四组原生回归均已通过：object 认证时间/并发导入/密码状态/删除用户历史撤权、routers 静默授权/门户入口/导航、object 应用卡片、controllers 目录密码响应。它们在同一个 RUN 内累计2633.5、3085.0、3494.1、3970.5秒完成；随后服务器二进制编译仍未完成。执行者主动停止本任务 a 构建并保留 `casdoor-formal-current14-attempt-a-aborted-1103.json` 与原构建日志，不把主动中止算作产品测试失败或正式镜像通过。未停止 BuildKit、默认 Docker 或其他任务。

当前 Dockerfile 把补丁/依赖、原生回归、目标二进制分开，目标架构 ARG 放在原生回归之后，amd64/arm64 共用原生测试层。原有全部测试选择器合并到一次 `go test -json -trimpath ./object ./routers ./controllers -count=1`，没有删测试；BuildKit Go 编译缓存不跳过实际回归。Hook 检查已随命令形式更新且通过，双语技术文档同步。公开增量44为4文件/29493字节，SHA-256 `319993103ea501940031513b651f25e3a2531213c65e4464142c2575aa881da9`；新 Dockerfile 摘要 `98ff578db995591fc34c3fdc07e8acb12e370550a4cc9fabfab82568a7c98daa`。

仅从本任务已验证 Casdoor 公共源码构建进程保存公开 Go module @v 源码缓存（4028文件/362532618字节，清单摘要 `b79aa3aa4f71c9e9c748eb51cc8dd287b4fb042f184cd75e9f7b63550be9da7d`）和已完成的 Go 内容寻址编译缓存（16388文件/2474477756字节，清单摘要 `fd7da3d9482e04e440fb9076bb47328aa86a05e5c4479213a0a321e4833b080c`），均留在 finance，不含运行配置/凭据/用户数据。后者只用作同一 BuildKit 的临时缓存预热，不作为发布制品或运行验收。

b768 保持固定源码与全部14补丁、helper 源码摘要，GOMAXPROCS=1、GOFLAGS=-p=1，使用既有默认 GOMEMLIMIT=768MiB。较低软预算可能增加 GC 成本是排查假设，不宣称已证明本次慢构建由 GC 引起。当前正在预热同任务缓存，后续实际构建双架构、ARM helper 非 root/0600 探针和 amd64 导入；规范结果仍写 `casdoor-formal-current14-1103-result.json`，其 finished=false 继续阻止 Linux 全量 Go 提前启动。非 root 原生 socket/ledger 的11项既有门禁已排在该全量 Go 之后，未把排队记作通过。真实目录重试、协议、生命周期与所有剩余发布标准继续待验收。


### 2026-11-03 正式镜像 B768 原生回归通过、制品构建超时

CASDOOR-R-036/039 仍未闭合。公开增量44将固定原生回归合并为一次三包调用，
置于目标架构参数之前，并复用 BuildKit Go 编译缓存；没有删减原回归选择器。
当前正式 Dockerfile SHA-256
`98ff578db995591fc34c3fdc07e8acb12e370550a4cc9fabfab82568a7c98daa`。
B768 的 object、routers、controllers 原生回归均通过，分别2247.7、3978.3、5473.9秒；
后续 amd64 server 编译超过7200秒构建预算，整轮7780.8秒，结果为 TimeoutExpired，
没有产出可验收的正式镜像。不能把回归通过或已获准的临时二进制算成正式双架构通过。

原结果保留为 finance 任务根目录
`casdoor-formal-current14-attempt-b768-timeout-1103.json`，原日志
`build-casdoor-formal-current14-amd64-b768-1103.log`。C768 排队等待 Linux/门户/新CLI
构建结束后，复用相同源码、已完成回归层及缓存继续正式双架构构建；仅延长外部
构建等待预算，不改变产品超时或验收标准。真实目录失败重试、升级恢复、
受管凭据轮换和当前 Provider/Consumer 矩阵仍需完成。


### 2026-11-04 当前14补丁正式双架构镜像通过

CASDOOR-R-036 的固定源码构建子项通过：C768 共10890.92秒，复用 B768 已通过的原生
回归层，amd64/arm64 正式镜像均完成；ARM64 实际目标非 root helper 与0600输出通过。
amd64 归档95473152字节，SHA-256
`c9b953a32975251084d16ea8d0915f6e3e122b49fa306c066da4b1656bdef547`，
manifest/Docker ID `9bbdc2508c83edf5e69c5e6ec5939f71534af6e4847a1d2724eda1a72a834646`；
ARM64归档88738304字节，SHA-256
`7232e41eb602eb5a1bd8094799628d6b3a299e1b9a7e84a953f566539adaf1c0`，
manifest `71413f5caf87cba10e17a07aa6a68250770bb8f1ca08cb61d1314a925789125b`。
归档文件为 finance 任务根目录 `casdoor-formal-current14-{amd64,arm64}-c768-1103.tar`；
驱动、构建日志、结果与此前超时记录已纳入 PostgreSQL 配套记录所列
`20261104-postgres-f2h-casdoor-c768.tar.gz`（SHA-256
`72379b85fb4101cdb90f489fd7cd681d063d3a356dd2a4c8665449a60a5d69af`）。
真实目录重试、升级恢复和完整 Provider/Consumer 会话矩阵仍未完成，R-036其余子项及
R-039继续未闭合，不据构建成功晋级 release。

2026-11-04发布目录补验：远端最近成功image/module-release基线均不含Casdoor，
也无单Module Casdoor正式标签；现补充r13的no_prior_release baseline，保留原候选
r8/r10→r13 transition。精确release-base目录检查由失败转为通过，归根升级计划。
发布算法预演仍会把当前r13重算为r1，版本身份处理已请求用户确认；尚未改发布规则或
版本号。补登记不代表旧候选升级、真实目录并发导入及完整会话矩阵已验收。

用户随后确认保留已验收修订号；发布脚本修复及回归已通过，最新成功46-2基线预演
保留Casdoor3.143.0-r13，精确升级目录检查通过。未改写本模块版本或推送；全仓发布
prepare仍受另行Gopeed元数据漂移及各模块未完成验收约束，不能据版本修复晋级release。

### 2026-11-05 当前密码版本逻辑与冻结候选差异

逐文件对比当前七模块源码与ac1105o发现，Casdoor的helper目录撤权及Hook已新增pwdLastSet
观察、属性映射和密码变更时会话退出逻辑；当前C768镜像不含这些新增字节，不能把其既有
构建及正在进行的Immich组合结果直接计为当前源码通过。原14补丁server/Dockerfile未变。
本轮不覆盖正在运行的冻结源或镜像，不擅改其他任务的源码。

当前helper完整包1.449秒、Hook完整包2.903秒通过；日志本机任务目录
`casdoor-{helper,hook}-source-drift-q-1105.log`。这只证明本机组件回归，不代表真实改密后
旧会话退出或不影响长期授权的实机结果。公开八文件增量48880字节，SHA-256
`f5cba0968e2a40072e228d078c8388972177693ed24324b6dc7df3ffc35fd2d3`，已传finance。
新副本`/home/whl/ac1105r`以P的测试清理修复为基底，仅覆盖上述八个公开文件；包含新增
测试后为3407文件。产品增量与测试增量分别登记，不把产品变化称作测试输入修正。

R构建队列`anas-release-casdoor-formal-r-1105`等待Immich Q接续结束后，动态核验原42
BuildKit/Docker/containerd共同私有挂载、原网络inode、data root及无运行容器，运行finance
helper/Hook完整包、原固定Dockerfile双架构构建及实际aarch64非root helper检查。
复用B768已通过server原生回归缓存；不导入镜像、不改变现有候选tag。源码与驱动准备不计
正式构建或改密会话验收通过。控制回执`casdoor-formal-after-q-r-1105-result.json`，
构建回执`casdoor-formal-current14-r-1105-result.json`；公开驱动包4881字节，SHA-256
`5ad6a93d1fb47d241f35ff2b21d53705f46f6129cab67894ddb406186221301b`。

源码、3407文件摘要及公开驱动已在finance任务根原地归档
`archives/20261105-casdoor-password-r-source-drivers.tar.gz`，7项、220418字节，SHA-256
`bd28105d672dcb737952392be68d84148b51fe0f9c40f1a98ec5432f6bf85d32`；不含运行配置、
凭据、二进制或原始业务报告，尚不包含R最终构建结果。

全仓46-2配置夹具门禁已补首发适用性及原LLNG目标归属修复，当前端Casdoor init通过，
正式旧端因不存在Casdoor明确记不适用；r8/r10候选transition保留，其真实升级仍待执行。
详细旧失败、S中间失败、S2通过及五项防绕过回归归根升级计划，不计Casdoor已通过发布。

2026-11-05原R父队列因旧私有挂载中的命名网络句柄为普通文件，在启动构建子脚本前失败。
仅修复任务引擎私有挂载内原netns句柄，宿主句柄、三引擎PID、容器及镜像集合保持；详见
Immich配套计划同日记录和`isolated-42-netns-handle-repair-1105-result.json`，没有放宽保护。
T2随后9.89秒完成公开helper依赖准备：从原BuildKit缓存导出102个公开下载文件，补84个
缺失文件，逐项核对六个所需模块及已有.mod/.zip/.ziphash相等；不传Mac依赖缓存、不编译
产品，不含私有凭据。下载清单SHA-256
`69b6538481af4695193d5377ad9174f8d1d3106712ce717153b5c95bb4977757`。

新R2父队列`anas-release-casdoor-formal-r2-1105`等待O2结束后运行同一R子脚本，当前finance
helper/Hook完整回归通过、正式amd64构建进行中。父回执
`casdoor-formal-after-o2-r2-1105-result.json`，子回执仍为原尚未执行过的
`casdoor-formal-current14-r-1105-result.json`。公开恢复驱动及T2有限回执已归档finance任务根
`archives/20261105-isolation-arm-native-queue-v.tar.gz`（21项31344字节，SHA-256
`fcf4b43b88c2b157ec1ac5a34b53e22a66ca88e01f8d145fafaf0977c3ee484d`），未归档未结束的
构建结果。原C768与当前R候选继续区分，不据原生回归或排队状态关闭实机/发布要求。

R当前amd64正式构建已通过，ARM64构建继续进行。新amd64归档
`casdoor-formal-current14-amd64-r-1105.tar`为95473152字节，SHA-256
`8b79f9a3f2db7f0aa51460655ed0912e6e6fe6c4aa0ecf99263f8ead1c34551d`，config
`720efa4669592bd43a3a52d28ab29a451ea6525059d7db4bb553725377611ad4`，manifest
`d55d8a37447151af915d5d995289dc30e7a37895c4b56f62d43ada4731442064`。
它包含当前密码版本helper，与旧9bbdc250不能混用。单独阶段回执
`casdoor-r-amd64-baseline-1105.json`明确总体构建尚未完成，不改写运行中的双架构回执。
该阶段回执、源码清单、构建驱动和amd64/helper/Hook原生日志已finance原地归档
`archives/20261105-casdoor-r-amd64-native.tar.gz`，6项166566字节，SHA-256
`24d7a915121362596d8f0a3b566f89aac3a0cd4e254eabcb56c997d1e0afdfd5`。
未导入或对外发布此候选，仍待ARM64及真实目录/Consumer/升级恢复验收。

### 2026-11-05 R当前密码版本候选双架构构建完成

R最终6179.11秒通过：finance helper/Hook完整包、固定Dockerfile的amd64/arm64正式构建，
以及实际aarch64非root render-init/0600 bcrypt输出均通过。amd64沿用上述阶段摘要；ARM64
`casdoor-formal-current14-arm64-r-1105.tar`为88738304字节，SHA-256
`744f8607670a3c52578f102072c48fb2efbd2850a04004cc1ed190fa525321a6`，config
`dfe875904f0b534b84b46198f6de50888973c400a44d206f16ed36abb7b984b2`，manifest
`cb24ae1374d6670fc7a3dd6e571e569091e218d0d03045927a89b5fb541a2b82`。
父/子有限结果保留原finance回执。严格类型筛选的构建/Q2结果、校验过的公开源码包和公开
构建驱动原地归档`archives/20261105-casdoor-r-finite-source.tar.gz`，3项52624字节，SHA-256
`98dd49e71517c9c361bee32f0b9a6a7ce0e2c9f54696e2e960932768ce6505e6`；不含原始日志、
运行配置或凭据。原日志仍留原机私有路径，不把本机副本视作共享归档。

仅CASDOOR-R-036的当前构建子项完成，真实改密/目录任务失败重试、Consumer完整会话矩阵、
候选升级和恢复尚未完成。S2已将校验过的新amd64候选导入原43任务引擎的专用测试tag，
保留旧9bbdc250镜像；这属于隔离组合验收，没有推Registry或发布。

### 2026-11-14 当前 R 候选在 nans 的真实 Consumer 组合通过

用户授权将上述正式 amd64 归档传入 nans；摘要及47个构建/Hook文件与冻结候选逐项一致。
真实 Samba/Casdoor/Immich 组合、升级/故障与整工作区恢复，以及两角色原生网页登录和
双向退出均通过；五种目录撤权在恢复后重测约56—62秒，保留身份与媒体，注销测试会话并
原生 stop 完成。详细制品、需求对应与证据摘要集中在
[Immich 计划的 nans 最终结果](../../../immich/dev-docs/plans/immich-module.md#2026-11-14-nans-完整-amd64-组合及双角色网页通过)。
这是 Immich Consumer 的当前真实组合证据，不据此关闭全部 Consumer、目录投递故障重试、
改密全路径或共享发布门禁；没有推送 Registry 或发布。

### 2026-11-14 当前 Provider 的真实故障重试补测

复用同一 nans 独立引擎/冻结 R 工作区，保留所有原协议断言，将通用协议夹具的临时注册
指向已部署 Immich client。此处验证 Provider 的普通/管理员退出、真实目录、投递失败和
重启/重新授权，不把协议夹具当成原生 Immich 或整个 Consumer 矩阵。

首轮仅因独立 Go module 的构建目录错误而在部署前失败，清理通过。第二轮普通退出、
精确管理员删除、旧刷新令牌拒绝及目录移组通过；接收端503、持久待投递记录、订阅器
重启/重新授权已执行，但新测试会话期望有效却返回401，完整轮次失败（560.43秒）。
原回执 `private/casdoor-retry2-result.json` 与日志保留，恢复注册及原生stop通过。

固定源码核查确认通用夹具原本只实现标准SID/sub退出，未实现Immich已声明的CAEP策略
截止语义；主体级策略通知被错误解释为“退出该人的所有新旧会话”。仅修复测试夹具：
从已验签ID Token记录授权时间，验证策略事件的类型、发起方和有界数值截止时间，按原
截止值撤销旧授权并保留后来授权；普通SID退出和无策略sub退出的原语义保持。12个表驱动
子用例及普通退出对照本机通过，nans同源原生回归通过。产品47文件和正式镜像未改。

公开两文件源码增量10614字节，SHA-256
`a9dd3adff6b2f9e47faeb314e70ca08d6a7abaaaca5016d804622ff13a15589c`。
第三轮因复用已删除账号标签会触发既有防接管隔离而主动停止，保留中断回执。中断时
Bash未执行EXIT清理，原生stop后遗留一个协议夹具；按精确名字、镜像、二进制路径/摘要、
私有状态目录核对后单独删除。没有操作原Docker或全局prune。

第四轮改为每轮随机测试标签，先清理旧轮合成账号，由原生启动重新导入受管注册；驱动
中断路径先给Bash进程组TERM及有界清理机会，再做原生stop。驱动SHA-256
`9d96af35f8e4c746d4918e084afa0b4c058ab6c168c030c8d3ede730683bfa91`，
unit `anas-release-test-nans-1114-casdoor-retry4.service`，回执
`private/casdoor-retry4-result.json`。Linux夹具回归、编译、原生start和旧账号清理已通过，
完整故障业务仍在运行，R-011/014—016/024及会话可靠性子项不能提前记通过。

第四轮最终695.75秒全部通过：普通退出、管理员精确删除、原Cookie和刷新授权拒绝、
接收端失败后的持久记录/订阅器重启/重新授权、恢复投递仅撤旧会话而保留新会话及其他人，
改名不换anchor、停用、递归组撤权、删除及同名新anchor隔离均通过。原受管redirect与
backchannel恢复已回读验证，测试账号清理和原生stop通过，独立引擎零容器、原引擎状态
未变。R-011及R-015/016/024/027—029的上述子项取得当前实机证据；完整Consumer、
SAML提供能力、改密、轮换与历史版本矩阵继续按各自范围验收。

最终回执SHA-256 `9b4292a8af025d7885a326ad0d294c7f6b35f4edf423a8bc26109a2583d4a3c1`，
运行日志 `a9014a4e4d49eea0252bbaa8d6ffec8ff74fc2c3961d7eb994602bef097a4b02`，
夹具原生回归日志 `b450274ea41449dfe0e902d8ceef73b7e779920f02c992706adc4040c5a35a82`。
冻结源包/夹具增量/公开驱动/有限结果及中断恢复完成记录原地归档
`/srv/anas-release-test-nans-1113/archives/20261114-casdoor-provider-retry-source-finite.tar.gz`，
8项、11132187字节，SHA-256
`da9b8261ac52c666bf966fec6aaba1f28b9ea60ad42c575b5a79a8099eb378a8`。
原始失败、中断及通过日志仍在原机私有路径；归档不含账号、会话、SID、凭据或配置。

同一正式R镜像接续真实AD密码重置子项：新增独立合成用户，不改其他用户密码或域策略；
新密码经stdin进入LDAP监听器，90秒命令上限，核对pwdLastSet实际改变，并要求旧Cookie/
refresh/密码拒绝、新登录anchor保持、其他会话有效。原全部目录/故障断言继续执行。
公开脚本17629字节、SHA-256
`383a86bddf3adf12396a0fe55250af62a6b288429d7313e70e1d2c911a9263b4`；驱动
`d62c9a82d562e3226d0c81df67727dedcdc48b7c82bccca6ef60fa146cc0890e`。
unit `anas-release-test-nans-1114-casdoor-password.service`，回执
`private/casdoor-password-result.json`；尚未取得最终结果。这是原生管理员重置路径，不
扩大为所有门户/用户改密入口或各Consumer旧会话均已验证。

该轮最终332.67秒失败，清理通过：真实LDAP密码重置成功且pwdLastSet改变，但旧应用
Cookie在等待截止仍200（期望撤销），因此不关闭改密要求。原机按该独立测试用户筛选
审计，仅输出操作/属性名统计，确认重置产生 `Modify/unicodePwd` 而没有列出计算属性
`pwdLastSet`；原生产者和Casdoor订阅过滤都未包含unicodePwd，低延迟事件被丢弃。
此前“上游自动同步覆盖密码投影”的假设经固定提交
`1ee6deb8d8f1c64ffb54847fc0e4780b91c34c6e` 的 `object/ldap_conn.go` 调用路径核查不成立：
既有用户导入只更新组，不能把该假设记作本轮缺陷原因。

失败回执 SHA-256 `36a8171b6f66b06bef8f48491291127fb6076388dbd7b25ffc0a04219d02f068`，
私有运行日志 `273112fc3b6e83860ce6728356effccd3efc6079f49c61540e66b226c45bb98d`。
冻结源包/原驱动及公开协议脚本/有限失败结论原地归档
`/srv/anas-release-test-nans-1113/archives/20261114-casdoor-password-failed-source-finite.tar.gz`，
6项、11131092字节，SHA-256
`b62d32d3219e37519f337b86eafe53a067c836ebe684910521069d4e1e244aaf`。
归档不含密码、账号、SID、原始审计或HTTP响应，原始证据仍留原机私有目录。

最小产品修复只补属性名：Samba默认/升级后过滤包含unicodePwd，规范事件仍不携带属性值；
Casdoor默认及沿用pwdLastSet的旧过滤自动补齐unicodePwd，保持自定义项及幂等性。未新增
服务、状态存储或运行时依赖，Casdoor helper/固定服务端构建输入未改。本机Samba Hook、
Casdoor Hook及19项规范日志测试通过。首次原生全包回归以root运行，权限拒绝反例
`TestAnasZoneJournalWriteFailurePreventsDNSMutation` 未能得到预期拒绝；保留该环境失败，
后续改为nan普通用户运行完整包，未跳过用例或降低权限断言。

nans使用a40a36d6冻结源加6项最小覆盖（3产品文件、3定向回归），公开7文件增量12716字节，
SHA-256 `6d63dd1d306ec579ca7d27f2bfb96fae767c53f7a7834f93d0aa195a1706f65d`，
没有混入工作树其他并行变更。普通用户Linux完整Hook/规范日志回归均通过；原生
`anas build samba_dc` 正在只重建Samba并保留旧镜像ID，随后原生apply及过滤投影核对。
准备unit `anas-release-test-nans-1114-password-event-prepare2.service`，回执
`private/password-event-prepare2-result.json`；驱动
`9ba217f70f63afed931ab586e8a8f5e48e140091f9d0070be2ff13182e9b57fc`。

业务接续队列 `anas-release-test-nans-1114-casdoor-password-fixed.service` 只在上述准备及清理
全部通过后运行，回执 `private/casdoor-password-fixed-result.json`。公开协议脚本18410字节，
SHA-256 `93932b918acaa34ad1d4d8f1a789625a6418f4818435b8988e6c6dfd7f79caa8`，驱动
`39fef08e959a7e45c58f48909c9be2f4df2470cc253666150abe10913b7ce20d`。除原全部断言外，
还要求本次unicodePwd变更真实进入规范日志并现场核对两端订阅字段；不以周期兜底或源码
修改替代本轮通过，当前改密业务继续未完成。

准备轮最终587.06秒通过：普通用户完整回归、Samba原生构建/apply、现场两端过滤投影及
原生stop均通过。新增Samba镜像 `sha256:71c48007dfdd09c3f0d366973dae2c4d12aac5316b464121d93a4f0938ea6fe2`，
anchor镜像 `sha256:afefbf0fc4b9484e3aa75ce25d7bc2a901fb7161428318d7403f24e09f2bb185`；
Casdoor、PostgreSQL及Immich镜像仍为原已验收基线。

接续改密轮857.56秒结束（含准备排队时间），清理通过，但整体失败。实际已通过本次
unicodePwd进入规范日志、旧Cookie撤销、refresh拒绝及其他用户会话保留；随后明确触发
`old directory password unexpectedly authenticated`，故不能把会话撤销子项等同于改密完整验收。
正在用独立一次性AD用户直接比较LDAP simple bind改密前后结果，区分目录宽限行为与
IAM登录问题，原始密码与响应只留原机。诊断驱动
`668fa48e945ef3b9ed1021c9ba08672a24e4b09bd09d1e4212327eee610a295d`，回执
`private/password-bind-diagnostic-result.json`；不替代后续修复及完整业务重跑。

首轮SAML队列因改密前置失败在业务启动前退出，未执行协议断言；其cleanup字段因未取得
业务前置快照而为false，不能解释为原Docker被修改。改为在独立诊断清理完成后顺序执行
Provider SAML验收，与改密缺陷分别记账；仍使用原有签名/永久anchor/授权脚本，不增加
应用SAML适配或SLO通过声明。新驱动
`1b71a26164b752af0bb156cb46eb03817e11ac07caca1c77f2a1d129545faed1`，回执
`private/casdoor-saml-provider2-result.json`。

直接明文LDAP探测返回Strong Auth Required（8），不能据此判断新旧密码；虽驱动命令执行及
清理成功，该轮不作为认证通过。改用现有Samba CA和证书DNS名验证的LDAPS，并增加
改密前“旧密码成功/尚未设置的新密码49拒绝”的必要正例和反例，避免把传输拒绝误算为
密码拒绝。新驱动 `f189a5ef3d01017bfc3abb8d0f4059329a674fa54ce29e981422d5a2d098db1e`，
回执 `private/password-bind-tls-result.json`。固定Samba 4.23.6源码
`source4/auth/ntlm/auth_sam.c` 已确认LDAP simple bind也可进入前一密码宽限路径；实际配置
读取为60分钟，目前等待受信LDAPS原机结果，不先把源码推断记作实机结论。

SAML第2轮153.97秒在初始化复用Suite时失败：子进程环境设置了DOCKER_HOST，但Python
当前进程环境未设置，Suite读取抛KeyError；协议脚本/应用配置尚未执行。原生stop、独立
引擎清空和原Docker不变均通过；整体cleanup因尚无配置快照被保守标false。第3轮明确
给当前Python进程设置独立DOCKER_HOST，顺序等待上述LDAPS诊断清理后执行，保留全部
SAML断言；驱动 `70d4c1fba30c3aee9974707f9dd2d05eef18d15cbd1930f917c2d4b28d5e5a73`，
回执 `private/casdoor-saml-provider3-result.json`。以上准备失败不记作Casdoor协议缺陷。

受信LDAPS原机对照99.03秒完成且清理通过：改密前旧密码成功（0）、新密码拒绝（49），
真实重置后pwdLastSet改变，新旧密码均成功（0），配置宽限期60分钟，CA及证书DNS名验证
通过。这把“前一密码宽限期”从源码推断变为原机复现。最小修复在现有Samba配置模板固定
`old password allowed period = 0`，不新增参数、服务或状态；既有目录容器重建也会生成此
配置。其余客户端须改用新密码重新认证，正常历史密码记录保留。公开8文件增量14349字节，
SHA-256 `9dac8240d181081d3860111a584dbb254903cc3cc3b0c674a57bc0d6c2e951bd`；尚待
新的原生构建和真实LDAP/IAM回归通过，不能先关闭改密项。

SAML第3轮253秒实际在首个已签名assertion的email比较失败：测试硬编码了初建输入邮箱，
但Samba主邮箱维护会规范为目录当前mail；修正为读取目录当前mail并等待Casdoor投影一致，
仍严格验证签名、issuer/audience/请求关联、永久NameID、所有属性和权限。另发现协议测试
恢复仅采用登录redirect，遗漏Hook合并的post-logout redirect；两份OIDC/SAML公开包装
脚本均补全登录及退出集合。第3轮除redirect集合外其余7字段恢复，独立引擎已清空、原Docker
不变，保留cleanup失败；后续队列因前置失败未构建或部署。该问题属于测试夹具恢复缺陷，
不能直接归因Casdoor服务端。SAML HTTPS测试同时改为显式验证既有CA，取消curl -k。

修正公开3脚本包7888字节，SHA-256
`e34ad050c747ef05d243b96811fdbe199c14625c054c7583fbe66eac925c1ef5`。
第4轮复用active deployment执行apply返回4，未进入SAML；保留失败，未把它作为恢复完成。
第5轮使用既有OIDC夹具AUTH_ONLY恢复受管配置并核对第3轮之前的8字段摘要，然后执行完整
SAML。驱动 `4899105ec0f5272a72f9bb05d7b67c650ea07d195cbd27f0dc032cfb144ab5b9`，回执
`private/casdoor-saml-provider5-result.json`；尚未取得完成结论。当前SAML和改密发布项均未关闭。

改密诊断及最小修复源码已在nans原地耐久归档：
`/srv/anas-release-test-nans-1113/archives/20261114-casdoor-password-diagnosis-source-finite.tar.gz`，
8项、42533字节，SHA-256 `4db61b9e54717a78e0eb83865221155714ae3160dd14836729ca931150368129`。
引用既有a40a36d6完整源码耐久归档，并包含两阶段增量、公开协议修正、有限失败/受信LDAPS
结论及校验和；不含原始审计、HTTP响应、密码、账号或会话。

第5轮已核对受管配置恢复到第3轮之前的8字段摘要
`032bde419ae62ffd5a12edb966acfb56df962df7f3591a57b81b03821e19530d`，AUTH_ONLY授权
检查通过，真实SAML继续运行。后接原生修复链：
`private/password-immediate-prepare3-result.json` → `private/password-bind-immediate3-result.json`
→ `private/casdoor-password-immediate3-result.json`，仅在前轮及清理通过后执行；对应驱动
`70379874405c8c7c7550368d8442e89dd811f2f16c2ff3547abe0deb7e91aec9`、
`42131a94455c9a7464eb2303e7861aa8233ca0ff4b3665ea3296ca880c6552a3`、
`e7b88d2f6450ade8b05fa394ecdb577631e57842dad2cca5670548b66420e725`。
早期两条因SAML前置失败的队列保留，未创建产品源码副本、构建或apply，不能视为产品验收。
模块文档生成check和需求/用例覆盖检查通过；新文档完整构建23.99秒通过，原始检查日志在
本机任务目录，不替代等待中的真实业务结论。

### 2026-11-14 当前R的SAML Provider协议子项通过

第5轮最终570.23秒通过，`private/casdoor-saml-provider5-result.json`：真实签名assertion的
7次允许/6次拒绝，RSA-SHA256签名与证书信任、Destination/Issuer/Audience/InResponseTo、永久anchor
NameID及格式、目录属性、直接APP/APP_all/Admins/递归组、禁用/恢复、撤权/恢复、管理员
降权、改名保持账号及删除均通过。HTTPS使用现有CA验证。CASDOOR-R-020—025的Provider
协议子项取得当前证据；这不是原生Immich/其他应用SAML接入或SLO，也不关闭全部OIDC
Consumer矩阵或完整发布M5。Casdoor镜像仍为R `sha256:d55d8a37447151af915d5d995289dc30e7a37895c4b56f62d43ada4731442064`。

本轮开始前已恢复第3轮遗漏的post-logout redirect，结束前8字段精确归一化核对无差异；
配置恢复、原生stop、独立引擎清空、原Docker不变全部通过。回执SHA-256
`c7d64619a1a5153222d61abf7001cf3105bd5cc7783dea0fd724099d88a5a005`，运行日志摘要
`03308ea41f0798aaafb7942d8127231a3cddd099b8d94259812e6ee9055a3bd7`；验证器原生构建及回归
使用固定crewjam/saml 0.5.1，二进制摘要
`8363ad216c3211e921e63a875056a889a1d6c4255c34929525bbde8d3d12156e`。

源包引用、最小源码增量、公开协议修正及驱动、有限通过回执/原生工具结果在nans原地归档
`/srv/anas-release-test-nans-1113/archives/20261114-casdoor-saml-provider-source-finite.tar.gz`，
6项、26886字节，SHA-256 `961929c2c1cdd8aa89eba17773b7c4eea0936e7acc5c6dcd3f1ae9dc70bc24e7`。
原失败轮及私有原始证据保留，归档不含运行配置、账号、密码、Cookie或SAML原文。

### 2026-11-14 关闭前一密码宽限期后的原生部署与LDAPS通过

`password-immediate-prepare3`构建及apply通过，部署 `20261114T062622Z-e25fd2ca`，现场
过滤字段仍含unicodePwd、旧密码宽限期为0；608.49秒包含SAML排队。Samba镜像
`sha256:84ae7d59857a861f64287f78d828ed7006aac3193ff09e5fff2927586bed04ef`，anchor镜像
`sha256:016f1d61f3c1ff396eb31550d8dd49448058f4476372ee84934253d01f126dcf`；R服务端、PG和
Immich保持前述精确镜像ID。产品增量仍为9dac8240源包，仅4产品文件及3回归文件覆盖，
冻结原始输入未修改；Go代码与已经通过普通用户完整回归的第一阶段相同。

`password-bind-immediate3`受信LDAPS正反例通过：改密前旧密码0/新密码49，改密后旧密码49/
新密码0，pwdLastSet改变，配置0及证书信任均验证。705.45秒包含前置排队，实际LDAP诊断约
97秒。两轮原生stop、独立引擎清空及原Docker不变均通过。接续完整Cookie/refresh/旧密码/
新anchor/其他用户及原全部故障重试流程仍在执行，不能提前记为整体改密完成。

后续既有恢复管理员、签名/受管client轮换及失败回滚已排队等待完整改密通过，驱动
`6a13a2b3e70bb4a33e8957514a3196a0437e33335f8fe9dda68a4fe4be05e029`，回执
`private/casdoor-current-rotations-result.json`；进一步原生Immich旧Bearer/Cookie、真实照片
及anchor保持的改密组合回归等待其清理，驱动
`5e285118de09ea6c27456f4699bc17f57d1e59234d755fa93ec82ad9f700b50e`，回执
`private/immich-native-password-result.json`。均只在独立工作区使用一次性假账号和合成数据，
尚不继承历史r10轮换通过，也不代表全部密码入口、全部Consumer或手机验收。

### 2026-11-14 06:36:41 UTC隔离环境被重建，完整回归中断

`casdoor-password-immediate3`已输出改密通过标记：旧Cookie/refresh/旧密码拒绝、新登录
anchor保持及其他用户有效；随后在接收端503/重启/重授权阶段收到SIGTERM，1070.05秒
（含前置排队）以KeyboardInterrupt结束，原生stop失败，cleanup未通过。整轮为**中断**，
不得记录为完整改密/故障重试通过。待执行的轮换、原生Immich测试同秒被终止，尚未进入
业务阶段，不能沿用历史通过或把这次中断归为其产品缺陷。

只读核查：主机未重启；本任务Docker和containerd transient单元已不存在，原socket消失。
原mount单元也在该秒重建，当前inode4026532870不等于验收记录4026532864；netns仍为
4026532748。原Docker容器数仍0。本轮驱动没有重建mount的调用，现有授权继续有效，但
新挂载环境归属和是否有并行清理未知，已询问用户确认；确认前不恢复引擎或容器，先保存
有限证据并完成本机检查。须恢复后核对所有制品、清理旧夹具/假账号与应用注册，并用全新
标签和回执重跑完整流程。上述SAML570.23秒及修复后LDAPS正反例通过历史保留，不追溯
改写其源/镜像/隔离基线。

当前工作树与实测增量比较：Casdoor Hook、日志生产者及Samba配置模板摘要相同；Samba
Hook main.go仅相差解释unicodePwd的注释，行为行相同。源码基线仍以归档manifest为准，
不声称整个未提交工作树具有同字节实机通过结论。

中断轮公开修复源码、各阶段驱动、有限通过/中断回执及校验和已归档
`/srv/anas-release-test-nans-1113/archives/20261114-casdoor-password-interrupted-source-finite.tar.gz`，
9项、34886字节，SHA-256 `6f6879e4a908846837e750303be0e8e6d97c7b148d74b92b416e991b4a1c2f35`。
包含原生build/apply及受信LDAPS完整通过证据，并明确完整协议中断、cleanup失败、后续两项
未执行，不携带原始日志、审计、配置或凭据。没有恢复未知归属的新挂载环境，也未发布。

### 2026-12-02 nans 隔离环境恢复

续跑目录为 nans 的 `/srv/anas-release-test-nans-1113/private/resume-1202b/`。
只读核对确认，专用 mount 单元从 11 月 14 日起保持同一次启动，私有挂载命名空间
4026532870 仅有该单元的持有进程，专用网络命名空间仍为 4026532748。恢复前未发现
操作本任务的作业或资源锁。逐个核验数据根中的 10 个工作区容器及 1 个独立 OIDC 夹具后，
按原参数启动专用 containerd 和 Docker，核对两者实际命名空间与数据根。
宿主默认引擎在此期间新增了其他前缀的容器，第一次尝试在启动前停止；第二次以启动前后
的实际容器清单校验，默认引擎的 1 个容器保持一致。新环境回执为 `engine.json`；
11 月的隔离回执及中断记录保留。

`recover.json` 记录 34.96 秒完成恢复。按镜像、入口、挂载和容器 ID 清理了已退出的
原夹具，按上次运行的唯一随机后缀清理 6 个目录测试账号和 1 个组并核实已消失。
原生工作区启动通过，六个相关服务镜像与 11 月修复后组合相符；应用注册读回的 8 字段
摘要为 `032bde419ae62ffd5a12edb966acfb56df962df7f3591a57b81b03821e19530d`。
原生停止、独立引擎清空及默认引擎前后清单核对通过。上述结果只关闭中断恢复事项。

随后在新随机账号上运行完整协议脚本，759.58 秒。改密后的旧 Cookie、refresh 和密码均被
拒绝，新登录保持原锚点；用户退出、管理员精确撤销、接收端故障后持久重试、订阅器重启
与重新授权、目录改名和旧标签隔离、受管应用注册恢复全部到达原脚本的 7 个通过标记。
协议脚本和原生 stop 都退出 0，专属引擎清空。运行日志 SHA-256 为
`f05a954d137be769933d2ba5e7ae6ff0b3f1bbbb92b7bb219b3ed94c1ae8b851`。

本轮宿主默认引擎的全量容器清单发生变化，原驱动的 `original_containers_unchanged`
及 `cleanup_passed` 为 false，`protocol.json` 保留原结果，SHA-256 为
`fdb88ad9016618b7f18ff7e43f07469a72b8cdc3c9ea70c8444b7b7ec679cb43`。
`protocol-scope.json` 另行核对了原始 7 个标记、专属工作区停止与 0 个容器，
默认引擎当时的 4 个容器均无本任务前缀，可查询事件中也没有 11 个确切任务容器名的事件。
当前业务断言和本任务资源清理有据，宿主全量清单相等这项检查仍记失败。

### 2026-12-02 CASDOOR-R-037 及恢复管理员轮换

在上述专属工作区对 R 镜像执行真实轮换，`rotations.json` 记录 218.62 秒。
恢复管理员原登录、新密码生效、旧密码拒绝，以及服务端密码已写入后注入失败时恢复原密码、
原部署和凭据存储均通过。签名轮换后新登录使用新 kid、旧签发令牌仍在重叠窗口可验；
受管 Portal OAuth 客户端实际换取令牌成功，轮换后新 Secret 成功、旧 Secret 被拒。
注入部署失败后，旧部署、凭据存储与在线凭据恢复，旧令牌仍可验证。两个脚本均退出 0。

本次修正了验收脚本中的独立 `! grep` 和 `! cmp` 断言。现在明确要求退出码为 1，
命中、文件相同或读取错误都会使验收失败。用合成文件核对匹配、不匹配及文件缺失三种
返回值后，再执行真实轮换。三个脚本增量 SHA-256 为
`9b944ee84dd75ee96b84e25f8be841a8df27c0eaa59b2d7f1ddcea6f750252b5`。
两个业务日志摘要分别为 `68ed33288e0d563ecf27267955cfd63cd8e14a8027c9ebaddf395d69442a218b`
及 `13ba5d6d2660f08fdc97395ad7ec59c17a904643afec9e96f0de2320f47d4273`。

原生停止退出 0，专属引擎 0 个容器。`rotations-scope.json` 核对默认引擎当时的 6 个
容器均无任务前缀，可查询事件中没有 11 个确切任务名的事件。原
`rotations.json`（SHA-256 `c596ac1588ade7ec19c728331329acd18530420a457016dec44af72e79aab787`）
仍如实记录宿主全量清单变化及整体 false。R-037 的业务用例取得当前制品证据，
全部 Consumer、历史版本升级和整体验收继续开放。

本次目录协议、轮换和 Immich 改密组合的公开测试源码与有限结果共 18 项，已在 nans
归档为 `/srv/anas-release-test-nans-1113/archives/20261202-casdoor-rotations-immich-password-source-finite.tar.gz`，
18481 字节，SHA-256 `331aa86703d336afa1bae7eeaccdbc01d9b03ca52ac1518f08f2e3ea8a554e75`。
原始运行日志保留在同机任务私有目录。

### 2026-12-04 NetBird 在 Casdoor 下的缺口实测（测试专用放行）

用户决定 LLNG 弃用后只测 Casdoor，故在 nans 隔离环境（任务区 `private/netbird-casdoor-1204d`）
用 Casdoor 测 NetBird 0.76.1。仅测试副本去掉 Hook 中的 NetBird 拒绝；产品仍拒绝。部署
`20261204T162303Z-6caa60f7` 含 netbird、eturnal、casdoor、postgres、samba_dc、traefik。
第 3 轮跑通，结论是 **NetBird 不通过**：

- 首个应用组用户以 anchor 作为 `sub` 和用户 ID 成为 owner；无应用组用户被 IAM 拒绝。
- 目录管理员登录后仍是待审批 `user`（blocked、pending），访问返回 403，未映射为管理员。
- 目录撤权后约 9 秒新登录被拒；但已有 Dashboard ID Token 与 PAT 调用管理 API 仍返回 200，
  约 8 分钟后复查仍为 200。NetBird 内手动封禁后两者立即 403。
- 管理日志不含令牌；4 个测试账号已删除，容器和卷为 0，工作区已删除。

缺口在 NetBird 一侧（无角色映射、无后台退出/CAEP 接收端），与 IAM 提供者无关。Casdoor Hook
拒绝理由已从被否定的 DIRKEY-R-013 投影改为上述实测理由。

本轮另发现：PostgreSQL Adminer 引入的 `oauth2_proxy` 声明 CAEP，但其属性未显式声明 `sub:<anchor>`
（Casdoor 实际发出的 `sub` 已是 anchor，只是注册检查要求显式声明），
Casdoor 渲染报 `oidc client oauth2_proxy CAEP requires directory anchor sub`。本轮以
`adminer_enabled: false` 绕过。2026-12-05 已在 oauth2_proxy Hook 修复：向 IAM 申请
`sub:<anchor>`。

### 2026-12-05 CAEP Consumer 声明 anchor sub 的真实渲染

在 nans 隔离环境用当前源码执行真实 `anas init` 与 `anas render`（不建镜像、不起容器）：

- 修复前 Casdoor + MeshCentral 渲染失败：`oidc client meshcentral CAEP requires directory anchor sub`。
  MeshCentral 账号 ID 取自 anchor claim，Casdoor 发出的 `sub` 也已是 anchor，失败只因注册未显式声明。
- MeshCentral Hook 补上 `sub:<anchor>:1` 后渲染通过；Casdoor + PostgreSQL（Adminer 开启）带 oauth2_proxy
  修复后渲染通过；含 NetBird 的配置按新理由被拒。
- 仅为渲染验证，未做部署和浏览器流程。证据
  `/srv/anas-release-test-nans-1113/archives/20261205-casdoor-caep-render-1205a/evidence.tgz`，8 KB，SHA-256
  `f46dc2e5d9dcdfd58e37683f11d4709d3a63cf81a5013994ed1ac2990efc113e`；测试工作区已删除，模块代理和任务引擎已停止。前两轮失败分别是该渲染错误和构建容器内 Go 下载经
HTTP/2 卡住；后者改由网络命名空间内 HTTP 代理提供预取模块缓存解决。

证据归档 `/srv/anas-release-test-nans-1113/archives/20261204-netbird-casdoor-1204d/evidence.tgz`，
28 KB，SHA-256 `66915e5041dcadf8b8acfbd6f8313be0b236d88458b3a996d3a92f3778053f6a`
（不含源码、模块缓存与私密配置）。测试代理与任务 Docker 引擎已停止。
