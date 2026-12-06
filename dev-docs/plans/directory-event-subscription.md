---
doc_type: plan
status: implementing
created: 2026-08-27
updated: 2026-12-06
updated: 2026-12-06
---

# Samba 目录事件订阅与实时同步实施计划

> 2026-12-06 用户决定删除 Casdoor 与 Authelia Module，LLNG 是唯一 IAM Provider。下文 Casdoor 相关待办不再执行，其历史证据保留但不计入 LLNG 验收；Casdoor 专属判据的处理以配对需求为准，未标记为通过。

> 2026-12-06 用户确认：本主题不是 nextcloud 与 user_portal 晋升 release 的门禁，这两个 Module 可在本主题未完成时按各自判据验收发布；本主题的判据与里程碑不变，继续实施。范围记录见[发布状态与依赖验证计划](release-validation.md#2026-12-06-八个-module-晋升-release-的范围决定)。

验收依据是[Samba 目录事件订阅与实时同步要求](../requirements/directory-event-subscription.md)的需求矩阵，
既有事件格式、生产者和游标设计见[Directory event journal](../../docs/architecture/directory-event-journal.md)。
当前里程碑是 M1：盘点并接入尚未订阅事件的 IAM 与 LDAP Module。

## 1. 里程碑

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M0：通用订阅契约与安全边界 | DIRSYNC-R-001—R-004、R-011、R-014 | 实施中；Authentik 与 Casdoor 已有实现，其余消费者待盘点 |
| M1：可靠消费与全量兜底 | DIRSYNC-R-006—R-010 | 实施中；既有 watcher 覆盖部分场景，统一缺口恢复尚未验收 |
| M2：全消费者实时同步 E2E | DIRSYNC-R-005、R-012 | 未开始 |
| M3：准入丧失即时会话撤销 | DIRSYNC-R-013 | 实施中；Casdoor r10 完整 OIDC 故障矩阵、两 client 隔离与 Nextcloud r11 真实 Cookie 撤权通过；Authentik→Immich 的分轮主机证据见私有计划；Casdoor→Immich、SAML 与其他消费者仍待验收 |

## 2. M0 检查表

- [ ] 从 Manifest/渲染结果生成 IAM Provider 与直接 LDAP/LDAPS 消费者清单，门禁漏接事件目录的 Module。
- [ ] 为每个消费者只读投影 `ANAS_DIRECTORY_EVENTS_DIR` 与事件文件名，并使用消费者独立游标。
- [ ] 为尚未接入的 IAM Provider 和 LDAP Module 实现事件过滤与刷新/缓存失效入口。
- [ ] 验证 Samba 生产者不持有任何消费者 API Secret，事件中没有属性值或 Secret。
- [ ] 在同一份清单标注每个 Module 上游是否同时支持 LDAP 同步与 OIDC/SAML 登录；双支持的必须双接入，
      单支持的在 README 与技术文档写明缺失方向和兜底路径（R-014）。

## 3. M1 检查表

- [ ] 为各消费者声明防抖、最小调用间隔、最大传播时间和周期全量 reconcile 周期。
- [ ] 统一验证成功后提交游标、失败重试、轮换、重启、不完整尾记录和重复事件处理。
- [ ] 增加游标落后于日志保留窗口的检测，并以全量 reconcile 修复缺口。
- [ ] 对不保存影子目录的 LDAP Module 明确缓存失效或受影响对象重读行为。
- [ ] 在事件过滤层区分“属性刷新”与“准入变化”两类事件，为后者留出会话撤销入口（R-013 前置）。

## 4. M2 检查表

- [ ] 为每个 IAM Provider 执行新增、修改、删除、停用、直接/递归组、突发、重启和缺口恢复 E2E。
- [ ] 为每个直接 LDAP/LDAPS Module 执行与其功能相关的同类 E2E，并断言最终认证、授权或目录视图。
- [ ] 在同一批 E2E 中加入准入丧失后已有会话失效的断言，并确认未受影响用户会话保持有效。
- [ ] 把最大传播时间、全量兜底周期、测试入口和结果同步到各 Module 技术文档。
- [ ] 运行 `npm run docs:check-requirements` 与 `npm run docs:check-requirement-status`。

## 5. M3 检查表

2026-10-03 已细化 Casdoor 的
[定向撤权与持久重试方案](../../docs/architecture/directory-event-journal.md#casdoor-session-revocation-proposal)。
实现复用现有 `anas_casdoor_dirwatch` 和状态目录：先持久化旧用户/client/`sid`/token 目标，再更新
影子状态、定向撤销 Provider 会话与 token，通知失败独立重试。新增窄接口只接受 Module 自己的
服务凭据。OIDC 授权使用独立 sid，Token 记录父 Beego 会话；refresh 保留 sid 并重查应用准入和
身份。按应用撤权保留共享中央会话，重放保留后续独立授权。启动与每 300 秒全量对账覆盖日志缺口。

**Casdoor OIDC 实现及本轮实机故障矩阵已完成，M3 保持实施中。** 不计作 SAML SLO、
直接 LDAP Consumer 会话终止或其他 Provider 已完成。没有新增服务、数据库或消息总线。

- [x] Casdoor 生产补丁、helper 持久目标与重试接入；源码重放范围、helper 重启恢复及 Hook 护栏测试通过。
- [x] `server-casdoor-oidc-client-scope-e2e.sh` 实机通过：受影响 client 旧 Cookie/refresh 失效，同用户其他 client 和其他用户保持有效。
- [x] `server-casdoor-nextcloud-identity-e2e.py` 实机通过：改名和直接组撤权终止原 Nextcloud Cookie，其他用户保持有效；LDAP 映射与文件归属保持。
- [x] 执行 `CASDOOR_DIRECTORY_LOGOUT_E2E=1 server-casdoor-oidc-logout-e2e.sh`，核验旧 Cookie、真实刷新、
      接收失败、watcher 重启和重新授权后的新会话隔离。

证据、候选二进制摘要和范围见[2026-10-04 实机验收记录](../reviews/2026-10-04-casdoor-directory-identity-acceptance.md)。
Nextcloud r11 已改用统一 anchor UID 与官方 8.11.0，不再修改插件控制器；原样制品实机
结果独立记录，其他 Provider、客户端和完整镜像生命周期仍需发布前回归。

- [ ] **待实现，非当前 OIDC 发布阻塞项**：Casdoor 的 SAML SLO 与目录事件驱动的 SAML 应用
      会话终止。OIDC 为主要支持协议；未来实现 SAML 能力时仍须按 `CASDOOR-R-031` 与
      `DIRSYNC-R-013` 验证原 Cookie 失效及未受影响会话隔离。当前仅本地退出，不发布 SLO。

- [ ] 为每个 IAM Provider 实现“目录事件 -> 标准登出通知”的转换：停用、删除、改名、锚点变化和
      直接/递归组变更导致不满足 `ALLOW_GROUPS` 时，向受影响 Consumer 发出 OIDC Back-Channel
      Logout 或 SAML SLO，撤销范围只限该用户。
- [ ] 为自持会话的 LDAP Module（`nextcloud` LDAPS provision、`meshcentral`、`lam`）实现本地会话终止入口。
- [ ] 按双向登出要求的断言标准执行 E2E：保存变更前 Cookie，事件生效后访问受保护资源断言未认证，
      同时断言未受影响用户与其他 client 的会话未被误撤销。
- [ ] 把准入丧失的最大传播时间与撤销范围写入各 Module 中英文技术文档和 `docs/reference/module-iam-support.md`。

## 6. 当前阻塞

Authentik→Immich 的真实链和全 workspace 灾备需明确授权的专用 Linux/Btrfs 主机、network namespace 与空隔离 daemon；当前尚未提供。其余消费者的盘点与实现可独立继续。

## 7. CI 门禁

2026-10-03 未提交工作树补齐 Authentik→Immich 的 M3 子集，见下节；此前 M0、M1 的「实施中」指的是早于本计划（`1d7bb42`，2026-08-27）的 Casdoor
与 Authentik 既有实现，检查表各项均未勾选。下表记录这些既有实现与本计划文档所在门禁的实际状态：

| 门禁 | 最近全绿提交 |
| --- | --- |
| `go test ./...`（Samba 生产者与 Authentik、Casdoor 的 Hook） | `25433bd`（GitHub CI，2026-08-29）；`5306b63` 上三个 Hook 包通过，整体因 `internal/runner` 的无关用例失败；其后提交均未经 CI |
| Casdoor helper 的 `directory_watch_test.go`（`modules/casdoor/casdoor/helper`，独立 `go.mod`） | 从未记录：`go test ./...` 不进入嵌套 module，`test-env/scripts/test-static.sh` 单独列出的嵌套 module 也不包括它 |
| Authentik 的 `test_directory_watch.py` | 没有 CI 记录：CI 没有 Python 步骤，只有本地 `test-env/scripts/test-static.sh` 会运行它 |
| `go run ./cmd/gen-module-docs --check` | `5306b63`（GitHub CI，2026-09-05） |
| `npm run docs:check-requirements`、`docs:check-requirement-status` | `5306b63`（GitHub CI），校验的是补入 `R-013`、`R-014` 与 M3 之前的版本；`40a8b2e`（2026-09-09）之后没有 CI 记录，本地 `6823232` 通过 |

## 8. e2e 执行记录

| 需求 ID | 脚本 | 环境 | 执行日期 | 结果 |
| --- | --- | --- | --- | --- |
| R-001 | 待新增 `test-env/scripts/server-directory-event-iam-matrix-e2e.sh` | Samba AD + 每个 IAM Provider | — | 待实现 |
| R-005 | 待新增 `test-env/scripts/server-directory-event-consumer-matrix-e2e.sh` | Samba AD + 每个 IAM/LDAP 消费者 | — | 待实现 |
| R-006 | `server-directory-event-consumer-matrix-e2e.sh burst` | 事件突发与消费者防抖配置 | — | 待实现 |
| R-009 | `server-directory-event-consumer-matrix-e2e.sh restart-rotation` | 日志轮换、不完整尾记录与消费者重启 | — | 待实现 |
| R-010 | `server-directory-event-consumer-matrix-e2e.sh retention-gap` | 游标落后保留窗口 + 全量 reconcile | — | 待实现 |
| R-012 | `server-directory-event-consumer-matrix-e2e.sh full` | 全部 IAM Provider 与直接 LDAP/LDAPS Module | — | 待实现 |
| R-013 | `server-directory-event-consumer-matrix-e2e.sh admission-revoke` | Samba AD + 每个持会话消费者，真实浏览器 Cookie | — | 待实现 |
| R-014 | `server-directory-event-consumer-matrix-e2e.sh dual-attach` | 双接入 Module（`nextcloud`、`meshcentral` 及盘点新增项） | — | 待实现 |

## 9. 文档同步

| 文档 | 需要的变更 | 状态 |
| --- | --- | --- |
| [Module IAM / OIDC 支持清单](../../docs/reference/module-iam-support.md)与英文镜像的「Samba 目录事件订阅规范」 | 订阅义务、准入丧失会话撤销（R-013）与双接入（R-014）的规范摘要 | 已完成（`40a8b2e` 补入 R-013、R-014 两段） |
| 同上 | `forgejo` 的盘点已于 2026-09-20 完成：固定 `15.0.7` 没有按不可变 ID 绑定 OIDC 与 LDAP 账号的接口，双接入无法安全成立，因此保持 OIDC-only 并按 `R-014` 写明缺失方向与兜底（管理员在 Forgejo 停用账号）。`vikunja` 一句仍待盘点 | 已完成（`forgejo` 部分，2026-09-20） |
| 各 IAM Provider 与直接 LDAP/LDAPS Module 的 README 与技术文档（中英文） | M0：单支持的写明缺失方向与兜底路径（R-014）；M2：最大传播时间、全量兜底周期、测试入口与结果；M3：准入丧失的最大传播时间与撤销范围。目前只有 `casdoor` 的技术文档有目录事件一节，`authentik` 已消费事件但文档未提及 | 未开始 |
| [英文架构索引](../../docs/en/architecture/index.md) | 按文档标准 §2 至少补 [Directory event journal](../../docs/architecture/directory-event-journal.md) 的英文摘要；目前没有条目 | 未开始 |

## 10. 2026-10-03 Immich 所需 M3 子项

复用现有 Samba watcher、Authentik LDAP 同步及 PostgreSQL Task，未增加事件 ABI、调度器或状态机。
仅对注册并协商 `OIDC_CAEP_EVENTS=session-revoked` 的 Consumer 生效；其他 Provider/Consumer 不据此声明完成。

- [x] Authentik 2026.5.6-r15 原生成功同步后重算准入；删除账号与受信 Admins 角色丧失在相同事务入队。
- [x] 使用目录不可变 anchor 与 canonical sub，未持有 AccessToken 的旧 API key/分享也可收到 subject 级事件。
- [x] 固定源码的 partial-sync、无缓存失败、事务持久入队、原事件时间重试及非 200/204 重试测试。
- [x] Immich 接收端撤销旧 grant 派生的 session/API key/分享，阻止延迟旧 callback 与凭据竞态，断开对应实时连接。
- [ ] `server-immich-workspace-e2e.sh` 的真实 Samba/Authentik/Immich 停用、删除、准入组与 Admins 降权链验收。

本机 signed IdP + 普通 PG + HTTP/WebSocket 和固定 Authentik 原生方法通过，不代表真正 LDAP/任务重启/浏览器
最大传播时间验收。发送端和接收端范围及本机证据见 Immich 私有计划与
[实施核对记录](../../modules/immich/dev-docs/plans/immich-module.md#执行记录归并)。M3 总表与全消费者检查表保持未完成。


## 2026-11-02 Casdoor 故障路径复核

当前源码 HEAD `6e6a777ed6e9765ad2aca4222851b7a5ed1dd4ac` 加工作树。DIRSYNC-R-009/013 的 Casdoor 失败重试路径不通过：临时 overlay 在相同准入撤销后令 LDAP 同步连续失败，三次 sync 得到三条不同时间的策略任务；首个已删除用户错误又阻止后续独立用户 revoke。M1/M3 保持实施中，r10 健康固定组合历史通过保留。源码及本机反例结果、证据路径和下一步由[重开的 Casdoor 计划](https://github.com/anas-project/ANAS/blob/e9511188/modules/casdoor/dev-docs/plans/casdoor-iam.md)维护；本轮没有修改产品代码或执行真实目录事件。

## 2026-12-02 Authelia OIDC 候选

DIRSYNC-R-013 本次未通过。专属 Samba 中移除普通用户的嵌套准入组后，新的授权请求被拒，另一名获准用户保持通过。两分钟后原 Forgejo 会话仍能访问同一私有仓库。已恢复测试目录成员关系。实现与证据位置见[Authelia 计划](https://github.com/anas-project/ANAS/blob/e9511188/modules/authelia/dev-docs/plans/authelia-oidc.md)。
