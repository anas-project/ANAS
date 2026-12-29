---
doc_type: plan
status: implementing
created: 2026-08-28
updated: 2026-12-18
---

# Module IAM 双向登出实施计划

验收依据是[使用 OIDC/SAML 的 Module 双向登出要求](../requirements/module-iam-bidirectional-logout.md)
的 `LOGOUT-R-###` 矩阵。固定版本能力结论见
[Module IAM / OIDC 支持清单](../../docs/reference/module-iam-support.md#固定版本登出矩阵)。实现已经落地；当前里程碑
只在真实 Provider、固定 Consumer 和真实会话证据齐全时升级状态，不以 Hook、render 或空 Playwright
报告替代 E2E。

2026-12-06 用户决定删除 Casdoor 与 Authelia Module。Casdoor 专属 R-029—R-042 已在需求矩阵废弃；下文 Casdoor 证据与待执行项保留为历史，不计入 LLNG 验收。

## 1. 需求归属与状态

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M0：已确认的例外与 SAML 降级边界 | R-024 | 已完成；历史不支持记录保留，全部 OIDC Consumer 新范围另归 M2；R-031—R-032 随 Nextcloud 移除 SAML 废弃；R-038 随删除 Casdoor 废弃 |
| M1：Nextcloud OIDC 双向登出复验 | R-015—R-016 | 已完成；2026-12-05 LLNG r15/r16 nans 新装矩阵通过（§11）；R-029—R-030 随删除 Casdoor 废弃；R-017—R-018 随 Nextcloud 移除 SAML 废弃 |
| M2：全部适用应用的双向 OIDC | R-019—R-023、R-027—R-028 | 实施中；r15/r16 结果见 §11；R-021、R-022 于 2026-12-06 nans r17 候选通过（§12）；R-020/R-028 仍有未测子项；R-033—R-037、R-039—R-042 随删除 Casdoor 废弃；旧 Authentik 证据只保留历史边界 |
| M3：后续版本（移出本版发布） | R-025—R-026 | 未开始；2026-12-06 用户确认 NetBird 移出本版，LLNG Hook 仍拒绝注册 NetBird |

## 2. 实施检查表

- [x] Runner 校验 HTTPS URL、成对字段、枚举、布尔值和当前协议字段，拒绝 OIDC/SAML 遗留字段。
- [x] LLNG、Casdoor adapter 在声明消失、协议切换、域名变化和重复 apply 后收敛旧配置。
- [x] Nextcloud OIDC/SAML、MeshCentral、NetBird 和 oauth2-proxy 固定版本 endpoint 与降级语义落地。
- [x] 后续接入的 Forgejo、Vikunja 纳入完整组合空间；不支持方向逐格明示。
- [x] 中英文 Module 文档与支持清单区分本地、应用发起、浏览器双向和后台双向登出。
- [x] 统一 Playwright 入口、脱敏 reporter、`0600` 报告权限及非空/fixture/结果/泄密报告门禁已实现。
- [x] 2026-10-10 按用户要求移除 Authentik，并废弃专属 R-001—R-014；不重新分配旧 ID。
- [ ] 在专用隔离 Docker fixture 重跑 LLNG × OIDC/SAML 矩阵并归档非空报告。
- [ ] 在专用隔离 Docker fixture 重跑 Casdoor × OIDC 矩阵及 SAML no-SLO 本地降级并归档非空报告。
- [ ] 对每个声称支持的组合核对原应用会话、IAM 中央会话、静默恢复、会话隔离和安全负例。

## 3. CI 门禁

| 门禁 | 最近全绿提交 |
| --- | --- |
| `go test ./...`（Runner 字段校验与各 Provider/Consumer Hook 的登出契约） | `25433bd`（GitHub CI，2026-08-29），已包含实现 `836564c` 与证据加固 `918bae6`。`5306b63` 上全部 20 个 `modules/*/hook` 包通过，Runner 侧校验所在的 `internal/runner` 包因无关用例失败；其后提交均未经 CI |
| `go run ./cmd/gen-module-docs --check` | `5306b63`（GitHub CI，2026-09-05） |
| `npm run docs:check-requirements`、`docs:check-requirement-status` | `5306b63`（GitHub CI）；本计划与要求文档在那之后直到本次补写检查表都没有改动，该次运行校验的就是现行归属表与 e2e 记录；最近本地记录 `6823232` |
| `npm run test:iam-logout-report` | 不在 CI 中；本地记录见 §6（2/2） |
| `bash -n test-env/scripts/server-iam-logout-matrix-e2e.sh`、`npm run docs:build` | 不在 `ci.yml` 中，没有带提交号的记录 |

## 4. e2e 执行记录

| 需求 ID | 脚本 | 环境 | 执行日期 | 结果 |
| --- | --- | --- | --- | --- |
| R-015 | LLNG r15/r16 nans 矩阵驱动（证据包见 §11） | LLNG 2.23.4-r15/r16 + Nextcloud（g2） | 2026-12-05 | 通过：应用发起退出同时结束 Nextcloud 与 IAM 会话，旧会话失效，另一用户保持 |
| R-016 | 同上 | 同上 | 2026-12-05 | 通过：IAM 浏览器退出只结束对应 `sid` 的会话；无浏览器的目录移组/停用/删除 6–8 秒撤销；r16 逐次授权 `sid` 与 A/B 契约检查通过 |
| R-016 | `release-lifecycle.mjs` `life5` | nans LLNG r17 候选 + Nextcloud | 2026-12-06 | 管理员无浏览器删除会话：真实结果为不发通知、123 秒后两端仍为 200，见 §12 |
| R-015 | PORTAL-T-010 `t010n` | nans LLNG r18 + Nextcloud r13 | 2026-12-06 | 通过（含 IAM Cookie 丢失后重新认证再退出），见 §13 |
| R-016 | `t010n` `portal`；`release-lifecycle.mjs` `life6d` | 同上 | 2026-12-06 | 浏览器 Portal 退出通过；管理员无浏览器删除会话真实结果与 r17 相同（不发通知），见 §13。按 `sid` 的 back-channel 精确撤销沿用 §11（r13 未改 `user_oidc` 后台通知处理） |
| R-019 | 同上 | LLNG r15/r16 + MeshCentral（g1） | 2026-12-05 | LLNG 计划记为通过：应用发起退出结束应用与 IAM 会话；本表待按判据逐项（`state`、静默恢复）复核后再计入里程碑 |
| R-020 | 同上 | 同上 | 2026-12-05 | 部分：签名后台通知、精确 `sid`、目录撤权与另一会话保留通过；中继/已建立连接本轮未重测，跨重启未测 |
| R-021 | — | LLNG r15/r16 + Forgejo | 2026-12-05 | 未实现：Forgejo `/user/logout` 只清本地会话，不发起 IAM 退出，实测 IAM 会话保持 |
| R-021 | `forgejo-llng-logout.mjs` `fglogout1` | nans LLNG r17 候选 + Forgejo（:443 回调修复后） | 2026-12-06 | 通过，见 §12 |
| R-022 | LLNG r15/r16 nans 矩阵驱动 | LLNG r15/r16 + Forgejo（g2） | 2026-12-05 | 部分：IAM 退出按 `sid` 结束 Forgejo 会话、旧会话失效、另一会话保持，目录移组/停用/删除通过；跨重启持久与管理员角色撤销未测 |
| R-022 | `fglogout1`、`fglogout2` | nans LLNG r17 候选 + Forgejo | 2026-12-06 | 通过：sid、跨重启与管理员角色撤销（10 秒），见 §12 |
| R-023 | 同上 | LLNG r15/r16 + Vikunja 2.8.0 | 2026-12-05 | LLNG 计划记为通过；IAM 不可用时本地优先失效本轮未单独记录，待复核 |
| R-025 | `server-iam-logout-matrix-e2e.sh` | LLNG + NetBird Dashboard `2.90.9` | — | 移出本版（M3）；待执行：通过前保持“上游支持、待接入” |
| R-026 | 原生会话矩阵（待实现/执行） | LLNG + NetBird 候选 | — | 移出本版（M3）；待执行：Dashboard/API sid、目录策略对 peer/长期凭据/角色的截止时间及跨重启 |
| R-027 | LLNG r15/r16 nans 矩阵驱动 | LLNG r15/r16 + oauth2-proxy + Adminer（g1） | 2026-12-05 | LLNG 计划记为通过；IAM 故障时本地旧 Cookie 拒绝本轮未单独记录，待复核 |
| R-028 | 同上 | 同上 | 2026-12-05 | 部分：后台通知、精确 `sid`、策略撤权与新授权保留通过；撤权跨网关重启未测 |
| R-029 | `server-iam-logout-matrix-e2e.sh` | Casdoor + Nextcloud OIDC + Chromium | — | 待执行：Provider Consumer fixture 不能替代本组合 |
| R-030 | `server-casdoor-oidc-logout-e2e.sh`、统一 logout matrix | Casdoor + 标准 Consumer / Nextcloud receiver | 2026-08-27；Nextcloud 待重跑 | Provider exact-`sid`、多会话隔离和重放已通过；固定 Nextcloud receiver 待复验 |
| R-033 | `server-iam-logout-matrix-e2e.sh` | Casdoor + MeshCentral `1.2.4` | — | 待执行：通过前保持“上游支持、待接入” |
| R-034 | 原生会话矩阵（待实现/执行） | Casdoor + MeshCentral 1.2.4 候选 | — | 待执行：真实旧 Cookie/控制与中继凭据、精确 sid、已建立连接、独立会话和跨重启 |
| R-035 | 原生会话矩阵（待实现/执行） | Casdoor + 当前固定 Forgejo 候选 | — | 待执行：原生本地优先、标准 IAM 退出、一次性 state 与原会话拒绝 |
| R-036 | 原生会话矩阵（待实现/执行） | Casdoor + 当前固定 Forgejo 候选 | — | 待执行：原生接收端、精确 sid、独立会话及目录角色收敛 |
| R-037 | `server-iam-logout-matrix-e2e.sh` | Casdoor + Vikunja `2.8.0` | — | 待执行：RP logout 与 IAM-down 本地优先失效 |
| R-039 | `server-iam-logout-matrix-e2e.sh` | Casdoor + NetBird Dashboard `2.90.9` | — | 待执行：通过前保持“上游支持、待接入” |
| R-040 | 原生会话矩阵（待实现/执行） | Casdoor + NetBird 候选 | — | 待执行：Dashboard/API sid、目录策略对 peer/长期凭据/角色的截止时间及跨重启 |
| R-041 | `server-iam-logout-matrix-e2e.sh` | Casdoor + oauth2-proxy `7.15.3` | — | 待执行：暂停 IAM 后验证网关 Cookie 清理 |
| R-042 | 网关原生会话矩阵（待执行） | Casdoor + oauth2-proxy 7.15.3 候选 | — | 待执行：真实旧 Cookie、精确 sid、跨重启及策略截止时间；本轮单元/JWKS 结果不替代 |

## 5. 文档同步

| 文档 | 需要的变更 | 状态 |
| --- | --- | --- |
| [Module IAM / OIDC 支持清单](../../docs/reference/module-iam-support.md#固定版本登出矩阵)与英文镜像的「固定版本登出矩阵」 | 区分本地、应用发起、浏览器双向与后台双向登出，不支持方向逐格明示 | 已完成 |
| `nextcloud`、`meshcentral`、`netbird`、`oauth2_proxy`、`vikunja`、`forgejo` 的技术文档（中英文） | 各自的登出能力与降级语义 | 已完成 |
| 同上两处 | M1、M2 的统一矩阵重跑通过后，把「上游支持、待接入」等条目改为实测结论 | 未开始 |

## 6. 本轮执行状态

- 2026-08-28 本地 `go test ./...` 通过，覆盖 Runner 与各 Provider/Consumer Hook 的登出契约。
- `test:iam-logout-report` 2/2 通过；Playwright `--list` 产生的零执行结果已由新报告门禁拒绝。
- Authentik/LLNG OIDC/SAML 与 Casdoor OIDC 相关 render 均通过；完整 render 随后被既有 Forgejo
  Actions 陈旧断言阻塞，该断言不属于本主题。
- npm 依赖已同步为仓库锁定的 Playwright `1.62.1`；对应 Chromium 下载因 CDN 长时间无进展中止，
  不记录为浏览器执行证据。
- 已登记专用测试主机 `finance.hlong.wang` 和 `192.168.0.222` 在本轮均于 SSH 建连阶段超时；没有执行
  远端 Docker 重启或容器变更。
- `test-env/reports/iam-logout-playwright.json` 的 fixture 为 `unset` 且结果为空，继续视为无效证据；
  只有带固定 Provider/Consumer、非空结果和 `0600` 权限的报告才能更新上表状态。

## 7. 验证命令

```bash
go test ./...
go run ./cmd/gen-module-docs --check
npm run docs:check-requirements
npm run docs:requirement-status
npm run docs:check-requirement-status
npm run docs:build
bash -n test-env/scripts/server-iam-logout-matrix-e2e.sh
```

远端恢复可达后，必须显式使用专用 test Docker socket，并从 `0600` session artifact 读取一次性测试
账号；不得把凭据写入命令、计划或报告。完整矩阵通过前，M1/M2 保持“实施中”。

## 8. 已移除 Provider 的历史记录（2026-10-10）

Authentik 的专属需求与用例已经废弃，原脚本已移除、不可执行。以下仅保全此前执行边界，
不进入保留 Provider 的验收覆盖；Casdoor 不继承旧通过结果。

- 原记录： /  R-001  /  `server-iam-logout-matrix-e2e.sh`  /  Authentik + Nextcloud OIDC + Chromium  /  —  /  待重跑：Module→IAM、原 Cookie 与静默恢复  /
- 原记录： /  R-002  /  `server-authentik-oidc-login-e2e.sh`、统一 logout matrix  /  Authentik + Nextcloud OIDC  /  历史 2026-08-21；本轮待重跑  /  历史浏览器/管理员撤销已有结论；当前统一报告缺少非空 fixture 证据  /
- 原记录： /  R-003  /  `server-authentik-nextcloud-login-e2e.sh`、统一 logout matrix  /  Authentik + Nextcloud SAML Redirect  /  历史已通过；本轮待重跑  /  历史 SP/IdP Redirect 路径已有会话断言；本轮报告待归档  /
- 原记录： /  R-004  /  `server-authentik-nextcloud-login-e2e.sh`、统一 logout matrix  /  Authentik + Nextcloud SAML Redirect + Chromium  /  历史已通过；本轮待重跑  /  浏览器 SLO；不覆盖管理员无浏览器撤销  /
- 原记录： /  R-005  /  `server-iam-logout-matrix-e2e.sh`  /  Authentik + MeshCentral `1.2.4`  /  —  /  待执行：通过前保持“上游支持、待接入”  /
- 原记录： /  R-009  /  `server-vikunja-e2e.sh`、`vikunja-browser.spec.mjs`  /  Authentik + Vikunja `2.4.0`  /  2026-08-24  /  通过：正常 RP logout 与 IAM-down 本地优先失效 2/2  /
- 原记录： /  R-011  /  `server-iam-logout-matrix-e2e.sh`  /  Authentik + NetBird Dashboard `2.90.9`  /  —  /  待执行：通过前保持“上游支持、待接入”  /
- 原记录： /  R-013  /  `server-iam-logout-matrix-e2e.sh`  /  Authentik + oauth2-proxy `7.15.3`  /  —  /  待执行：暂停 IAM 后验证网关 Cookie 清理  /


## 9. 2026-10-19 finance 当前浏览器联动复验

本轮按用户要求在 finance 的 10000 入口验证现有门户、Casdoor、Nextcloud OIDC 与 Immich；未新增 Casdoor/Nextcloud 补丁。门户基线是部署 `20261018T194224Z-f4c09715`，镜像 `sha256:4b5bc59177b8ba3281cc327c5891a6be349a2b7de76684bb241da7954eafc06e`。其余制品标识及宿主健康记录在 finance `/home/whl/anas-portal-session-20261019/evidence/`。只使用标记的随机测试用户；原生 OIDC/API 回调签发真实 Cookie，未注入会话、伪造 auth_time 或用登录页外观推断退出。

| 需求/检查范围 | 入口与原始结果 | 2026-10-19 结论 |
| --- | --- | --- |
| LOGOUT-R-029 当前会话功能路径 | `native-cross-sls.json`；Nextcloud `user_oidc` 原生 `/apps/user_oidc/sls` | 四个服务退出前均为同一身份的有效会话；退出后门户/Nextcloud/Immich 的受保护 API 均 401，IAM 无账号；重新访问门户进入 IAM，未静默恢复。功能路径通过，不代表统一矩阵全绿 |
| LOGOUT-R-030 当前会话联动观察 | `cross-logout-final.json` 的 portal 场景 | 门户退出后 IAM/门户/Immich 先失效，首次 Nextcloud 仍有效；等待后第二次 Nextcloud 为 401，再访问也未恢复。证明异步联动，未单独验证 exact sid、多浏览器隔离、token 重放或错误签名 |
| 独立本地认证边界 | 当前应用目录：Collabora 管理、Traefik 管理为 local；Adminer 未启用 | 不声称本地管理凭据会随 IAM 登出，不把可见卡片当作已认证会话 |

测试更正：早期脚本在缺少退出菜单链接时退回 Nextcloud 通用 `/logout`，观察到它只结束 Nextcloud 本地会话；此结果不能代替用户菜单的 OIDC 单点退出结论。固定 `user_oidc` 的 Backend 为 OIDC 会话提供 `/sls`，该入口先清本地会话再使用 discovery 的 end_session_endpoint。统一测试的 OIDC fallback 因此改为 `OC.generateUrl('/apps/user_oidc/sls')`，SAML fallback 保留原路径。原先断言未放宽；统一固定版本矩阵本轮没有完整重跑，M1/M2 保持实施中。

宿主限制：经用户授权重启现有测试 Samba DC 后 LDAP 曾恢复，随后再次健康超时；观测到主机 load 48.81、swap 约 4 GiB、I/O 等待 34–37%。本轮功能正例有独立原始 API 结果支撑，不据此宣布宿主健康或此前全部回归通过。早期账号回归失败、浏览器导航等待与 SSH 转发失效记录均保留。门户功能及清理结果继续记在[门户计划 §19](../../modules/user_portal/dev-docs/plans/archived/user-portal.md#19-2026-10-19-退出主页分级验证与跨应用退出检查)，完整矩阵仍按本计划原标准验收。


最终证据与清理：同一 finance 目录的 `final-browser-evidence.tgz`，SHA256 `5d66b14b029e5cd2807ac6f0c486a05fdf1bb2368e58ca87f9c4c58c8a814ffb`，含 106 个成员及摘要清单；计划及最后门禁在 `final-closure/`。两轮 16 个 IAM 名称均已停用/删除或不存在，活动身份 0；原 67 个目录身份/安全/锚点不变，其他 30 个容器及 8 恢复点保留，4 个正式受限绑定保留；测试密码及 SSH 转发已清理。最后 Samba/门户/anchor/dirwatch healthy，但资源压力未根治，完整矩阵仍未完成。


## 10. 2026-10-19 旧网页会话反例与覆盖补齐

用户报告门户退出后 Immich 仍可使用。本轮通过当前 Chrome 的真实刷新确认 `/api/users/me` 等受保护请求仍为 200，不能归为纯页面缓存。§9 的同批 API 授权/Cookie 检查保留为当时局部证据，**不得扩展为任意既有网页会话都能退出**。只读查询显示该 Immich 会话使用较早的授权，父会话与近期门户授权不同，原 OIDC Token 为一小时而 RP 会话未设 expiresAt；未根据 Token 已到期直接推断 RP 会话失效。

新增稳定入口 [PORTAL-T-010](../../test-env/cases/user-portal/README.md)，实际执行 `test-env/playwright/user-portal-logout.mjs`。默认检查分类及门户/Nextcloud/Immich 三个退出来源、旧 Bearer、刷新和另一浏览器隔离，并增加仅丢失 IAM Cookie 与缓存登录数据后正常重新登录、保留旧 RP Cookie 的场景。没有完成原生网页前置认证的运行不得记作登出结果，5xx/无身份字段不能算退出。旧会话场景的产品范围/新增流程需用户确认，不擅自改成撤销该用户所有设备，也不放宽 exact sid 与重放要求。

当前结果与失败明细统一记录在[门户计划 §20](../../modules/user_portal/dev-docs/plans/archived/user-portal.md#20-2026-10-19-e2e-覆盖核查分类范围调整与旧会话反例)。M1/M2 继续实施中，完整固定 Provider 矩阵和真实移动端未因此完成。本轮未新增 Casdoor 源码补丁。

最终定向驱动已通过原凭据 200、仅 IAM 站点数据丢失、旧 RP Cookie 保留及 IAM 正常重新认证的前置对照；门户退出后观测到门户 401、IAM 明确未登录，Nextcloud/Immich 仍 200。这是可重复的 IAM 会话变化后的联动缺口；有效 Logout Token 的签名及接收端处理仍按既有矩阵独立验收。还需按确认后的范围补齐流程，不能用撤销其他设备来规避隔离要求。最终结果、刷新和旧凭据状态继续由门户计划收口。

## 2026-11-03 全 OIDC 范围的网关适配候选

用户已确认全部现有 OIDC Consumer 和高复杂度适配；旧的“不支持”格保留历史版本边界。oauth2_proxy 候选复用同一 bootstrap，增加持久摘要撤权、精确 sid 通知、协商 CAEP、旧 Cookie 拒绝和本地优先/一次性回跳。依赖复用仓库固定 go-oidc 3.21.0；JSON 为撤权状态而非目录身份副本。相关 Hook、bootstrap 与真实签名/JWKS 合成回归通过。LOGOUT-R-027/028/041/042 的真实 Provider/会话矩阵仍未执行，M2 保持实施中；LLNG 当前整栈健康失败记录归其配套计划，不以本地单测代替。


### 2026-11-03 全部现有 OIDC Consumer 的确认范围

用户明确确认首批覆盖全部现有 OIDC 应用并接受高复杂度。原稳定 R-020—R-022、R-026、R-034—R-036、R-040 从“上游不支持即可完成”更新为实际适配及会话验收，移入 M2 实施中；保留旧固定版本限制和通过历史，不把旧单元检查算为新标准通过。Vikunja 的后台退出例外及本轮应用侧 SAML/SLO 后置边界不变。NetBird 的 anchor 公共 API 投影守卫继续阻止未经证明的接入。

本轮当前结果归 LLNG [配套计划](../../modules/llng/dev-docs/plans/llng-production-readiness.md) 的 2026-11-03 执行记录：Nextcloud 双向退出三会话 HTTP 检查通过，但故障重试/state 完整检查尚未完成；网关正式 amd64 镜像及非 root 私有写入检查通过，真实用户/业务路由、ARM64 和 Provider 矩阵待验收；MeshCentral 共享退出端点和敏感日志路径候选修复通过反例，接收端和持久连接撤权仍待完成；Forgejo、NetBird 尚无本轮实现通过结论。全部适用标准通过前本计划保持 implementing。


### 2026-11-03 MeshCentral 同进程会话适配候选

LOGOUT-R-019/020/033/034继续未验收。r10候选已有原生SID/anchor会话绑定、签名后台接收端、持久撤权、旧Cookie/中继检查、连接关闭及本地优先/一次性state；固定新增依赖jose6.2.4，无新增服务。21项Node测试（含真实RSA/EC）和Hook测试通过，对完整公开1.2.4源码应用五文件补丁并通过语法检查。尚未构建正式镜像或完成LLNG/Casdoor真实登录、设备连接、角色变化、重启及架构矩阵；完整测试与历史失败记录归LLNG配套计划，不能以这些函数级结果关闭里程碑。


MeshCentral补充：正式amd64测试镜像构建及镜像内21项测试通过，已在finance隔离f工作区正常apply，LLNG与MeshCentral健康；原生会话矩阵仍在执行，不能以健康和函数级结果关闭上述条目。正式源码revision保持9，测试副本临时r10。Nextcloud故障/state的13项原生HTTP补验已通过，目录事件和浏览器完整矩阵仍未通过。当前精确镜像、证据归档与失败重试归LLNG配套计划，保留历史边界。


MeshCentral当前原生补验：LLNG95e820b0 / MeshCentral bc87d65f 上双向退出4项、目录/角色/重启7项通过，原生Cookie/控制/中继有退出前真实认证/随机传输正例和退出后明确拒绝，独立SID与另一用户保留。原始基线、各阶段限制与私有归档校验和归LLNG配套计划；Casdoor、实际Agent、完整目录事件和state/故障及架构矩阵未完成，LOGOUT-R-019/020/033/034保持未闭合。

后续补验：T-016 跟踪源码入口的4项双向退出再次通过，另有14项真实 state/IAM 故障
边界通过，含本地优先、原凭据拒绝、错误/跨浏览器/篡改/重放/服务端过期拒绝、延迟
回调409保留新会话及独立用户保持；基线未变。证据位置与两份归档校验和见 LLNG
配套计划“MeshCentral 跟踪入口与退出边界补验”。剩余应用组撤销、锁定/删除、实际
设备 Agent、Casdoor 和当前双架构矩阵尚未通过，相关要求与 M2 继续实施中。


### 2026-11-03 Forgejo 原生适配的隔离源码候选（未交付）

LOGOUT-R-021/022/035/036 继续未验收。固定17.0.1的隔离源码中，候选复用原生
login_source 和 session 表，新增一张摘要撤权表；原生 Source 行事务串行化授权写入与
后台通知，保存精确 sid、签发时间/认证时间、JTI 和原策略截止时间。会话换 ID 时留下
旧键撤销记录，原生 UpdateSession 拒绝把缓存 uid 写回已撤会话；原生认证方法额外验证
受管来源的数据库绑定。明确的受管 Source 标志默认关闭，避免把本地自动化账号或
普通上游 OAuth Source 隐式接入。候选还移除上游 Trace 的 RawData/IDToken 输出，
并增加原生 CLI 客户端 secret 的 stdin 输入。

这是仍位于本机 `/tmp/anas-release-fixes-20261102/forgejo-native-adapter-1103/` 的候选源码，
尚未接入 Module Dockerfile、Hook 或正式镜像，不代表已实现的产品能力。
候选复用固定 go-oidc/v3 3.21.0；没有新增服务或目录身份副本。此前真实 RSA/TLS 签名
验证原型通过，当前原生 CLI/SQLite 模型回归仍在下载锁定依赖并构建，新增认证调用链用例尚未执行；
未把准备或中止记作通过。完整原生登录/新 nonce、接收端路由、一次性退出回跳、
目录角色与长期凭据截止时间处理、正式构建以及 LLNG/Casdoor 真实矩阵均待完成。
这些未完成项继续阻止 M2 完成。


2026-11-04 原生候选四包回归通过：cmd 3.845秒、models/auth 3.701秒、
services/auth/method 2.378秒、签名验证 modules/anasoidc 0.502秒。
测试实际覆盖精确sid/独立会话、重放、原截止时间/新授权保留、事务失败整体回滚、
换ID旧键拒绝、旧缓存uid认证拒绝、stdin秘密精确字节及受管标志默认关闭。
首轮因固定公开依赖下载 EOF/HTTP2错误未进入测试；B轮发现原生最小 SessionStore
接口不含ID，已改为对实际存储作接口断言，受管来源缺ID时拒绝，C轮通过。
日志 `/tmp/anas-release-fixes-20261102/forgejo-native-combined-c-1104.log` 和
`forgejo-native-unit-passing-1104-manifest.json` 保留准确源码摘要。
候选尚未安装到Module，真实OIDC回调、通知路由、退出state、角色/长期凭据及
双Provider E2E继续未完成，不能以这四包通过关闭LOGOUT-R-021/022/035/036。

随后隔离候选补充原生Source组件的ManagedCallout/ManagedCallback，复用现有Goth会话
存储与固定OpenID Connect Provider；保存一次性state/nonce/S256挑战和五分钟时限，
每次实际交换新授权码，不使用上游的缓存FetchUser捷径。真实RSA/TLS回归覆盖旧缓存
token仍须交换、错误state/nonce/PKCE、重复state、超期、停用Source、重放授权码和
回调参数不能覆盖redirect_uri/code_verifier。没有新增服务或依赖。

五包组合D轮通过：cmd4.891秒、models/auth1.853秒、认证method1.732秒、
oauth2 Source0.888秒、anasoidc0.775秒；原始日志在本机任务目录
`forgejo-native-combined-d-1104.log`。15文件候选补丁对固定上游执行apply --check通过。
公开源码及摘要保全于finance
`/home/whl/anas-release-test-20261102/archives/forgejo-native-wip-source-1104.tar.gz`，
18629字节、SHA-256 `982bc565cb9d3dc9f307559ef1f3d69bbc628b7f83d3e9dde6da39a793b1c3fd`。
包不含运行配置、凭据、会话、二进制或原始报告。新增Source方法尚未接入Web登录回调
及原生uid/session绑定，实际持久会话消费、通知路由、退出state、角色/长期凭据、
正式构建和双Provider E2E仍未完成；不把组件回归扩大为产品已交付。

2026-11-05 E轮接续：隔离Forgejo候选的原生公开Source.Callout/Callback现实际分派到
上述新授权码流程，避免新增安全方法存在却未被原生入口调用。回调仅在内存携带不可由
JSON声明/缓存Goth用户伪造的已验证身份，绑定source ID、issuer/client namespace、subject
及有效期；source停用、切换、主体替换及序列化后重用均拒绝。保留普通非受管Source路径，
没有新服务或依赖。10个RSA/TLS子场景已改为经真实公开入口执行，新增伪造/缓存及来源
变更反例；五包E轮通过：cmd4.083秒、models/auth2.433秒、method2.042秒、oauth2Source0.983秒、
anasoidc0.776秒。日志 `forgejo-native-public-callout-e-1105.log` 留本机任务目录。

16文件补丁对同一固定17.0.1 pristine清单执行apply --check通过。公开源码归档已在finance
`/home/whl/anas-release-test-20261102/archives/forgejo-native-wip-source-1105.tar.gz`，19847字节，
SHA-256 `5cc366dffdeb6411c10622b16582a0aaf09667967eb7e38264ab318a2955ecbd`；不含配置、
凭据、会话、二进制、Git历史或原始报告。尚未接入Web完成登录和原生uid/session绑定，
也未安装Module；通知/退出路由、一次性state、角色/长期凭据、正式镜像和真实双Provider
矩阵仍阻止LOGOUT-R-021/022/035/036关闭。

F轮继续补齐原生模型边界：绑定与每次授权均只读核对原生user表的login_type/source/subject，
拒绝给另一个uid或Source绑定已验证身份；已过期身份不得完成绑定。原账号改成本地/其他来源
后，带受管标记的旧会话仍必须拒绝，不能借缓存uid降级为普通本地会话；真正未受管的原生
认证路径保留。模型层用原表查询避免import cycle，无身份副本或新增服务。
五包F轮通过：cmd1.975秒、auth模型1.542秒、method1.603秒、oauth2Source0.889秒、anasoidc0.562秒。
另补两包全量回归：auth模型2.301秒、method4.713秒通过。首轮全量method因固定上游
`TestFlexibleClaimsUnmarshal` 使用time.Local而出现8小时时区差异失败；查明固定Makefile
明确要求TZ=UTC，补齐同一环境后通过，未改断言或生产代码，失败日志保留。

澄清依赖范围：固定Forgejo隔离候选新增go-oidc/v3 v3.21.0及其go-jose/v4 v4.1.4，分别
承担标准OIDC/JWT验证与JOSE签名处理，避免手写协议校验；只链接进候选Go程序，不新增
运行服务，ANAS根go.mod未改变。代价是后续固定Forgejo升级须一起重验这些依赖和协议边界。

16文件F补丁对固定17.0.1执行apply --check通过，公开包保全于finance
`/home/whl/anas-release-test-20261102/archives/forgejo-native-user-binding-f-1105.tar.gz`，
20851字节、SHA-256 `4f16dfe6ed57c2a8de23b18023d0f3004f5ecf4637db29ad2d7f04916ff8348a`。
没有配置、凭据、会话、二进制或原始报告。此轮仍未接入Web完成登录/真实会话绑定或安装
Module，原有路由、角色/长期凭据、镜像及双Provider实机验收待办保持，不晋级产品能力。

2026-11-05 G隔离原型继续补原生Web身份查找入口：Managed source先验证fresh callback
的私有类型证明，再查原生`login_type/login_source/login_name`，跳过remote用户提升及
external-linked-user fallback。新增反例证明：即使原生三元组已有匹配账号，缓存Goth或
仿造JSON proof也不能成为登录身份；非Managed原生查找保留。定向Web包2.784秒通过，
`routers/web/auth`完整包2.065秒通过（固定上游要求的TZ=UTC及sqlite标签），日志为本机
任务目录`forgejo-native-web-primary{-full,}-g-1105.log`，未把单元结果计为真实登录通过。
17文件累积补丁对固定17.0.1的apply --check通过，公开归档
`/home/whl/anas-release-test-20261102/archives/forgejo-native-web-primary-g-1105.tar.gz`，
21188字节，SHA-256 `9d27756aed908ca51e333dc96aa18e146b56bbabc4ecf3d772de6babc8894966`。
此原型仍未安装进Module；Web完成登录/新SID绑定、JIT及已登录账号link分支、角色和
长期凭据、通知接收/原生退出仍未接齐，NetBird与双Provider完整实机矩阵待办不变。

2026-11-05 H原型补全通用external-account写入口的拒绝边界：显式Managed标志即使
provider/client配置不完整也不得退回旧绑定逻辑。直接link与原生Store缓存重放均拒绝，
不改原账号或新增外部绑定；Managed登录更新不把Goth access/refresh token另存外部账号表，
非Managed原生绑定继续工作。原生回调的已登录账号attach、缺claim/关闭自动注册时的
link页面fallback及注册冲突自动绑定也已禁用；缓存注册表单在创建用户前拒绝Managed来源。
该修正不声称已清除历史外部token副本，旧数据迁移与完整JIT/session/权限事务仍待处理。

完整五包通过：auth模型3.534秒、method4.684秒、oauth2Source0.895秒、externalaccount1.535秒、
Web auth1.871秒；TZ=UTC、sqlite标签，纯本机临时数据库/回环TLS。新增回归覆盖配置不完整
但Managed=true的直接/缓存绑定拒绝、无token副本/无账号转换及原生非Managed对照。
日志`forgejo-native-link-h-1105.log`留本机任务目录，不替代真实IAM会话或已安装模块验收。
20文件累积补丁对固定17.0.1的apply --check通过，公开归档finance任务根
`archives/forgejo-native-link-h-1105.tar.gz`，22868字节，SHA-256
`633b1429742f3506842eed5305a8ecdd952de95f65261041d89494e5b35f9177`，无配置、凭据、会话、
二进制或原始报告。仍未安装进Module，不晋级产品能力或关闭完整Consumer矩阵。

I轮发现并复现H隔离原型中的另一条降级路径：`VerifyAnasOIDCUserSession`以namespace
为空判断是否普通Source，显式Managed=true但provider/client/discovery配置损坏时，
未绑定元数据的缓存uid会返回nil。三个真实临时数据库反例在修复前均失败；现以明确
Managed标志决定是否必须核验原生会话，非法配置继续拒绝，非Managed原生路径保留，
已受管session row仍不能因配置变化降级。没有新增服务、依赖或身份副本。

完整auth模型包4.251秒通过；完整method包首次因本机受限环境禁止回环监听而中止，
原生回环重验6.936秒通过。随后补实际`Session.Verify`缓存uid入口的配置缺失断言，
定向包2.063秒通过。日志`forgejo-native-invalid-source-i-{before,after,method-native,method-entry}-1105.log`
留本机临时目录；不能据此声称Web登录或真实Provider已验收。
20文件累积补丁对固定17.0.1的apply --check通过，公开补丁/摘要/说明归档finance任务根
`archives/forgejo-native-invalid-source-i-1105.tar.gz`，23518字节，SHA-256
`ace7461aec86f86f64e040a76fdf9c67afb84ce614f32f9b49bed8775a7cce0c`；
原H归档摘要也已在远端复核一致。原型仍未安装，完整原生会话完成、角色/长期凭据、
通知/退出、正式制品及双Provider实机矩阵继续待完成。

J轮进一步实测：删除Goth flow并保存响应不足以使旧状态全局一次性。重放原保存Cookie、
使用相同state但另一枚真实签名流程的新授权码，修复前第二次仍成功；旧授权码重放此前
只是被token endpoint拒绝，不能证明state已消费。反例日志`forgejo-native-flow-j-before-1105.log`保留。
现复用候选已有`AnasOIDCRevocation`表的flow种类，只存带Source namespace的state摘要与
过期时间，在原Source行锁内原子消费，之后才交换授权码；未增加表、运行服务或依赖。
flow年龄及待绑定身份的有效期在取得行锁后再次核对，防止等待跨越期限。

临时SQLite实测覆盖8路同state仅一次消费、错authority/停用来源拒绝、事务回滚、过期/
未来flow拒绝；真实RSA/TLS公开Callback覆盖保存Cookie、旧码重放及新码重用旧state，
重放均在第二次token交换前拒绝。三个完整包首次通过auth模型4.120秒、Source3.398秒、
method5.765秒；锁后复核补全后auth模型3.855秒、Web auth2.428秒、externalaccount1.972秒
完整通过，实际Source完整包最终1.944秒通过。日志为本机任务目录
`forgejo-native-flow-j-{after,native-entry,final-source}-1105.log`；不声明已实测PostgreSQL
长时间锁等待、已安装模块或真实Provider浏览器会话。

21文件累积补丁对固定17.0.1的apply --check通过；公开补丁/摘要/说明归档finance任务根
`archives/forgejo-native-flow-j-1105.tar.gz`，24509字节，SHA-256
`24fcd71a46be6a51944cb3152c83b3c743cd4990642b1063189a31cdd7574af6`。
原型继续未安装；完整原生Web登录/新SID绑定、JIT/角色及长期凭据事务、通知/退出、
正式镜像与双Provider实机矩阵仍未完成，不关闭LOGOUT-R-021/022/035/036。

K轮补核通知事务的当前权限边界：两个真实临时SQLite反例在验证方仍持有active快照、
但数据库Source已停用时，调用正常session通知和policy通知均未被拒绝，期望ErrDenied却
返回nil。该检查在模型入口提供已验证事件，不声称执行了HTTP接收端或本轮真实签名流程。
现于原Source行锁内补查当前IsActive，拒绝发生在消费JTI、改原生session及运行policy
回调之前；没有新服务、依赖或表。完整models/auth包2.329秒通过，反例及修复日志
`forgejo-native-authority-k-{before,after}-1105.log`留本机任务目录。

21文件累积补丁对固定17.0.1的apply --check通过；公开补丁/摘要/说明保全于finance任务根
`archives/forgejo-native-authority-k-1105.tar.gz`，25727字节，SHA-256
`ba9aa0ddaa42c9b3a4ea5fe29f9b39d2603b0f33f26119e14ebac9c070fab6fd`。
原J及更早通过基线保留；原型仍未安装，Web完成/JIT/角色与长期凭据、通知/退出路由、
正式镜像及真实双Provider矩阵继续待完成，不将模型回归计为整体Consumer通过。

L轮将固定Source的受信发现/签名校验接到原生撤权事务入口。调用者不能传入issuer/JWKS，
policy回调只接收校验后的事件；未配置policy回调时不确认策略事件。真实回环RSA/TLS及
临时SQLite联动验证错误audience/token类型/nonce/过期拒绝、数据库来源停用、输入大小、
精确sid及重放、缺policy处理、原生权限写入失败的整体回滚和同事件重试，以及另一用户/
截止时间后新会话保留。权限回调仅为测试中的原生管理员字段写入，不等于完整生产凭据
及角色处理；本轮仍未安装HTTP接收路由。

首次测试因受限环境禁止回环监听而中止，原日志保留；本机原生回环完整Source包1.611秒
通过，`forgejo-native-source-logout-l-native-1105.log`留本机任务目录。22文件累积补丁对
固定17.0.1的apply --check通过；finance公开归档
`archives/forgejo-native-source-logout-l-1105.tar.gz`，27530字节，SHA-256
`f741f655e6dbef0ba66d0c249b072272f2a9cd0f82dd9a1d7584dc1bde99f7f9`。
无配置、凭据、会话、二进制或原始报告；完整原生Web登录/JIT/角色和长期凭据、通知与
本地优先退出路由、正式制品及真实双Provider矩阵仍待完成，不关闭完整需求。

M轮候选新增原生POST `/user/oauth2/{provider}/backchannel_logout`及HTTP处理入口，以配置
来源的签名令牌认证，明确从浏览器CSRF检查中排除该后台通知路由。Cookie/Origin/CSRF或
URL token不能代替签名认证；限制form/body/token大小，拒绝重复/额外字段，不回显输入，
响应为空且no-store、不发新Cookie。正常签名通知及重放均204，持久撤销精确SID并保留
独立会话。完整原生凭据/角色policy回调尚未接入，CAEP仍拒绝而非只确认会话部分。

本机回环TLS/临时SQLite直接调用真实HTTP handler→Source→模型，覆盖上述输入拒绝、
未知来源、签名通知/重放、独立session保留及policy拒绝。首轮受限回环失败、第二轮未知
来源误分503的中间失败保留；改用原生DB查询明确区分不存在与DB错误后，完整Web auth包
2.899秒通过，原生router包编译通过。日志`forgejo-native-http-logout-m{,2}-native-1105.log`。
这些是HTTP handler测试，尚未通过部署后的完整中间件栈、真实Cookie/Provider或浏览器。

25文件累积补丁对固定17.0.1的apply --check通过；finance公开归档
`archives/forgejo-native-http-logout-m-1105.tar.gz`，29635字节，SHA-256
`98ed849123ff803f2000ff1d6bf39fc1b81b47cfba2011cf10c399f9d37fbb5a`。
原型仍未安装进Module；完整Web登录/JIT/角色与长期凭据、本地优先退出及state、正式镜像
和真实双Provider矩阵继续待完成，不关闭完整Consumer要求。

N轮真实签名反例进一步发现：同一subject的签名ID token声明role=user、groups=Users，
Goth随后读取的未签名UserInfo可把RawData替换为role=admin、groups=Admins。修复前反例
实际读到admin而失败，日志`forgejo-native-signed-claims-n-before-1105.log`保留。现仅在
受管provider私有副本启用上游已有SkipUserInfoRequest，签名/nonce校验后从同一ID token
取角色和身份属性；必需属性必须由ID token携带。未增加声明解析器、依赖、表或服务，
普通非受管来源行为保持。

真实回环RSA/TLS完整Source包2.762秒、完整Web auth包2.376秒通过，日志
`forgejo-native-signed-claims-n-after-1105.log`留本机任务目录。25文件累积补丁对固定17.0.1
的apply --check通过；finance公开归档
`archives/forgejo-native-signed-claims-n-1105.tar.gz`，29599字节，SHA-256
`2bf7cac0a33f10ac7efe43b9e93ffee4232b57625077b3fd325f6461902bbf3e`。
仍为未安装候选，全部Web完成/长期凭据/真实Provider矩阵待办保持，不能计为发布通过。

O轮新增原生登录事务helper：只接收fresh callback证明和已存在的匿名原生DB session，
在原Source行锁中串行JIT，原生账号、受信角色/团队/配额映射、uid Gob数据及OIDC绑定
同事务提交或回滚；不以邮箱/link回退，不自动提升首个普通用户，并允许受信目录移除
最后一个受管管理员。它尚未接入Web完成入口或新SID生成；不能把该helper当作真实登录
已完成，迟到回调/退出并发边界仍待接齐。

真实回环授权码/RSA签名及临时SQLite七场景通过：首个individual用户不升管理员、最后
管理员降权、撤权后新账号/旧角色写入回滚、8路并发JIT只创建一个账号、重复anchor拒绝、
序列化缓存证明拒绝。首轮夹具删除被外键拦截的失败保留；最终保留外键和被引用记录，
以原生CountUsers所用individual计数构造首用户条件，未关闭约束。完整Web auth包3.017秒
通过，日志`forgejo-native-login-o{,2-native}-1105.log`留本机任务目录。

27文件累积补丁对固定17.0.1的apply --check通过；finance公开归档
`archives/forgejo-native-login-o-1105.tar.gz`，32928字节，SHA-256
`6ea23d65fc62617963183561e646e45cbda45e82c6e04e941621f300d84f73fb`。
原型继续未安装，完整Web会话生命周期、生产凭据policy、本地优先退出/state、正式制品
和真实Provider矩阵仍阻止LOGOUT-R-021/022/035/036关闭。

### 2026-11-04 Nextcloud ARM64 正式构建与原生 PHP 检查

冻结公开源码 `935a7cda36b252db1a1e4defb755acb8ca4cb7b693b7335ffe726b169ba7f5a0`
的34.0.2-r12正式ARM64镜像构建通过，manifest
`75c6936d6248c25e62b0dd98375a21ea4cf7f2653714a2a83063e6b2d60d5ad4`；
原机归档 `nextcloud-current-arm64-1104.tar`，692481536字节，SHA-256
`f929b87582a4f31a7b1822f9f90f50a0fce8897b5ced1fb94f5fa89915626c03`。
实际aarch64 PHP执行及退出扩展全部PHP语法检查通过，日志摘要
`4c9faf4e2e1c01afa277112ff58c2b1d7461c12430e0393433118c105d5292dd`。
结果 `nextcloud-arm-build-1104-result.json`，1941.12秒，均在finance本任务目录。
这关闭ARM64构建/PHP执行缺口；实际ARM64登录、退出、目录事件、升级恢复尚未完成，
不能据此将LOGOUT-R-015/016/029/030或整体发布计为通过。

## 11. 2026-12-05 LLNG r15/r16 矩阵结果（2026-12-06 写回）

来源：[LLNG 上线计划](../../modules/llng/dev-docs/plans/llng-production-readiness.md)“2026-12-05 r15 契约对齐与 OIDC Consumer 矩阵”和“r16 逐次授权 sid 与普通退出重试”两节。
nans 隔离环境 `/srv/anas-release-test-nans-1113`，每轮新装，LLNG `2.23.4-r15`（g2 镜像
`sha256:3318c855634602b4538db4ca74dda2e57d0b7dc98eb72f6deb26d28a7e274648`）与 `2.23.4-r16`（g2-r16a 镜像
`sha256:cfb1c777126f9d7b2c64aaa265f87545c8b257acb7eefdc681c31491cf36bd32`）。每个应用的断言：同一用户两个
LLNG 会话加另一用户；IAM 退出只结束对应 `sid`；应用发起退出；目录移组、停用、删除后旧会话失效且新登录被拒；
重新加入后可登录。证据包 SHA-256：r15 `c5ae3a012372548be60e05464c8ab026185f34220c4f048a1d8bf5d7bae61572`，
r16 `0cc80f52021d5e1d55e8fa15deb6e3e5c8b56a63c9f1799d675465182341dd3f`，均在 nans
`/srv/anas-release-test-nans-1113/archives/`。

结论：R-015、R-016 通过，M1 完成。R-022 的会话与准入部分通过，但判据中的跨重启持久和管理员角色撤销未测，
不计为通过；R-021 在 Forgejo 未实现（应用 `/user/logout` 不发起 IAM 退出），M2 保持实施中。R-024 继续按
Vikunja 不支持记录。2026-12-06 用户确认 NetBird（R-025/026）移出本版，归 M3；R-017/018 已因 Nextcloud 移除
SAML 废弃。Nextcloud 本版只验收 amd64，§“2026-11-04 Nextcloud ARM64 正式构建”的结果保留为历史，
arm64 已从 `.github/modules.json`、`.github/images.json` 的 nextcloud 条目移除。

## 12. 2026-12-06 nans r17 候选发布验收

环境：nans 隔离 Docker（前缀 `anas_oidcm1203_`，域 `llngtest.invalid:18443`），r2 栈 `/srv/llngrel-r2`（已删除），
LLNG `2.23.4-r17` 候选。证据：nans `/srv/anas-release-test-nans-1113/archives/20261206-llng-release/evidence-r2.tgz`
（JSON 中的测试口令与 API key 已替换为 `[redacted]`），SHA-256
`3f017afe5d5db8fa00fa3a7e7b08aac2af38f19369d069359e0a664449e6f9c3`。

本轮修复：Forgejo Hook 生成的 IAM 回调地址在入口端口为 443 时不再带 `:443`，否则与 LLNG 登记的
`post_logout_redirect_uri` 不一致，退出回调被拒（见 Forgejo 变更记录）。

| 需求 ID | 运行 | 结果 |
| --- | --- | --- |
| R-016 | `release-lifecycle.mjs` `life5`（管理员无浏览器删除一个 LLNG 会话） | 按判据记录真实结果：管理员经 LLNG 会话存储删除一个会话后等待 123 秒，该会话对应的 Nextcloud 会话与 LLNG `/mysession` 仍为 200，另一会话保持 200。直接删除会话存储不触发 back-channel 通知，也未立即使 LLNG 本身的该会话失效（LLNG 各 worker 有本地会话缓存）。浏览器 Portal 退出路径已在 §11 通过。报告 SHA-256 `199b8bc8bdf7850806292030f341a6a2be69b555d2151cad3acb1a2d39287d4b` |
| R-021 | `forgejo-llng-logout.mjs` `fglogout1` | 通过：Forgejo 先结束本地会话，再带 `id_token_hint`、`client_id`、登记回跳与 `state` 转到 LLNG；回调只接受一次同 `state` 并删除 state Cookie；中央会话结束、旧 Cookie 被拒、再次登录要求凭据；重放或伪造 `state` 返回 400；另一浏览器两端会话保持；LLNG 暂停时 `/user/logout` 仍结束 Forgejo 会话且不到达完成回调（7 项） |
| R-022 | `fglogout1`（sid 与重启）、`fglogout2`（管理员角色） | 通过：LLNG 退出按 `sid` 结束对应 Forgejo 会话、保留另一会话；Forgejo 重启后已结束会话仍被拒、另一会话可用；移出目录管理员组后 10 秒结束现有会话，再次登录不再是站点管理员。`fglogout1` 的管理员段因登录页 90 秒超时中断，单独以 `fglogout2` 重跑通过。报告 SHA-256 `af04df4d…`（fglogout1）、`74d1351e…`（fglogout2） |

结论：R-021、R-022 本轮通过，M2 的 Forgejo 两项关闭；R-016 的管理员无浏览器路径已记录真实结果（不发通知），
不改变 §11 的通过结论。M2 其余未测子项（R-020 中继/跨重启、R-028 网关跨重启）不变。

2026-12-06 补充（PORTAL-T-010 场景，详见[门户计划](../../modules/user_portal/dev-docs/plans/archived/user-portal.md)“2026-12-06 nans LLNG
承接验收”）：IAM Cookie 丢失后重新登录，应用持有的 `id_token_hint` 的 `sid` 属于被替换的旧中央会话，LLNG 原先因此停在退出
确认页。已改 LLNG 补丁：免确认只要求 `sub` 一致（`sid` 不再要求属于当前会话），重建后 LLNG 直接回跳。Nextcloud 回调
`/apps/anas_oidc_logout/complete` 在退出页仍有飞行中请求时可能读不到会话中的一次性 state 而返回 403；已按用户决定改为只用签名 Cookie（Nextcloud r13），结果见下节。

## 13. 2026-12-06/07 Nextcloud r13 与 LLNG r18 发布复验

变更：Nextcloud `34.0.2-r13`（r2 镜像 `sha256:50aeb5add63b75787fee9bd89ce2a9bdc7a79c394f14bdfed84834d6038815e6`）只改
`anas_oidc_logout` 退出回调：一次性 state 只保存在 5 分钟 HMAC 签名 `__Host-` Cookie 中，不再依赖 Nextcloud 服务端会话
（用户 2026-12-06 决定，接受“有效期内同一浏览器可重放回调”的剩余风险；`__Host-` 前缀要求 Path=/，因此未限定到回调路径）。
LLNG `2.23.4-r18`（退出确认只要求 `sub` 一致，见 LLNG 上线计划“r18 退出确认修复与复验”）。环境：nans r2 栈
（`/srv/llngrel-r2`，前缀 `anas_oidcm1203_`，域 `llngtest.invalid:18443`，amd64）；该栈本轮重建后未部署 Forgejo。

| 需求 ID | 运行 | 结果 |
| --- | --- | --- |
| R-015 | PORTAL-T-010 `t010n`（`nextcloud`、`nextcloud-after-central-cookie-loss`、`nextcloud-without-portal`） | 通过：Nextcloud 发起退出先结束本地会话再结束 LLNG 中央会话并回跳门户，旧 Cookie 被拒、不静默恢复；IAM Cookie 丢失后重新认证再退出也完成（r17 下失败的两个场景）。报告 SHA-256 `016cf8bd…`，证据 `evidence-t010n.tgz` SHA-256 `a65b294c7f2addfdfe17a9e7d54daf080296d862359029fb2ce5166f09907197` |
| R-016 | 浏览器 Portal 路径：`t010n` `portal`；管理员无浏览器路径：`release-lifecycle.mjs` `life6d` | 浏览器 Portal 退出后 Nextcloud 会话结束（通过）。管理员经 LLNG 会话存储删除一个会话后 123 秒，该会话的 Nextcloud 会话与 LLNG `/mysession` 仍为 200、另一会话 200——与 r17 相同的真实结果（直接删会话存储不发 back-channel），按判据记录 |
| 生命周期（重复 apply、重启、备份/恢复） | `life6d`（部署 `20261206T170254Z-63e0afa4` 重复 apply 后） | 通过：重复 apply 与重启 Immich、Valkey、Nextcloud、LLNG 后身份与数据不变；全 workspace 备份（send，`20261206T172138Z-083030cc`）后删除相册与 Nextcloud 文件，恢复后 Nextcloud 文件、Immich 相册、Valkey 键与 SSO 身份一致，共享 PostgreSQL 的其他 Consumer（vikunja 2 行、nextcloud 9 行）不变 |

运行说明：`life6`、`life6b`、`life6c` 未完成，均非产品失败——`life6` 缺少 Immich 种子状态（`immich8` 要求空 Immich 库，r2 已有
T-010 账号；改以 `immich9` 只跑 r002/r007 生成种子，5 项通过）；`life6b` 的驱动在重复 apply 后等待不存在的 `git.` 主机
（本栈无 Forgejo，驱动改为只等待实际部署的主机）；`life6c` 重复 apply 与重启两项通过后，在共享库对照查询不存在的 `forgejo`
数据库时出错。判据不变（“共享 PostgreSQL 其他 Consumer 行数不变”），对照集合按本栈实际部署的 Consumer 取 vikunja、nextcloud：
`release-lifecycle.mjs` 增加 `ANAS_LIFECYCLE_PEERS`（缺省仍为 forgejo、vikunja、nextcloud）。Forgejo 属本版范围，其生命周期
不由本轮覆盖，结果以 Forgejo 自身计划为准。报告 SHA-256：`life6d` `f6d502cd88c1dd00a3e4745c5975791679fffacb3b77bf3635b97af49305c13f`；
`immich9`、`life6b`—`life6d` 报告归档于 nans `/srv/anas-release-test-nans-1113/archives/20261206-llng-release/evidence-nc13-life.tgz`，
SHA-256 `b96537ba0a8602d72a9c05d0627983c1d3eef3354c3ebf2bc9a4fc840a594275`（已核对不含测试口令、API key 与 JWT）。

清理：`life6d` 的备份目录 `/srv/llngrel-r2-backup` 内两个子卷按记录路径逐一删除后移除目录。r2 栈保留，供后续晋升。

结论：Nextcloud r13 下 R-015、R-016 与生命周期/备份恢复项通过；M1 结论不变。

## 14. 2026-12-17 mm2 ARM64 增补验收

基线 `c947780b`，Nextcloud 34.0.2-r13 与 LLNG 2.23.4-r19 均由 mm2 按正式 Dockerfile 构建。
Nextcloud 镜像 ID 为 `sha256:167d246b530c2cc077970acd5c5a59de3897144fe4a9d54c6f37b9ab773a99e6`。
上传重试、OIDC 退出 state、故障及重放、LDAP 密码输入、JIT 关闭检查通过。
证据位于 mm2 `/home/ubuntu/anas-arm-1217.OtnMUxge/` 的 `ncbuild.log` 与 `nctests.log`。

以 mm2 一次性 Btrfs、独立 Docker/containerd 和网络命名空间部署，域为 `llng.nas.test:9000`，
部署 ID `20261217T103902Z-6ee536d7`。浏览器为本机 ARM64 Chromium。临时驱动复用仓库
Playwright 脚本，限定本次测试域、容器和账号。首轮浏览器网络超时，改用专用测试命名空间。
`nc2` 等待全部资源加载超过 90 秒。完整浏览器 `nc1` 实测登录、WebDAV 写入再读回原文；
后续轻量驱动跳过 Nextcloud 静态资源，使用登录页面的用户和请求令牌，实际请求应用与 IAM。

| 需求 | mm2 实测结果 |
| --- | --- |
| LOGOUT-R-015 | `nc1` 和 `nc7` 通过。应用发起退出，回调携带匹配的 state，原应用 Cookie 返回 401，重放中央 Cookie 需要重新认证，独立会话保持 200。清除 IAM 站点数据后重新认证再退出也通过。本次未部署 user_portal |
| LOGOUT-R-016 | `nc3` 通过。门户退出撤销目标 Nextcloud 会话，独立会话继续可用。`nc5` 按审计标签筛选未匹配，改为同时匹配真实会话 ID 与临时账号 sAMAccountName。`nc6` 无浏览器删除 1 行，156 秒后原 Nextcloud、另一会话及 LLNG /mysession 均为 HTTP 200。直接删存储没有实现即时后台登出，与第 13 节的限制一致 |
| LOGOUT-R-021 | `dual1` 通过。Forgejo 先失效本地会话，LLNG 回调 state 匹配且仅消费一次，重放及伪造均 400，原会话不能静默恢复。暂停 LLNG 时本地仍退出，未到达完成回调 |
| LOGOUT-R-022 | `dual1` 通过。LLNG 退出按 sid 结束匹配的 Forgejo 会话，另一会话保留，重启后结果不变。移出管理员组后原会话在 10 秒轮询时失效，再次登录已无站点管理员权限 |

生命周期部分通过。重复 apply 到 `20261217T111415Z-e4372065`，`nc10` 从全新登录会话
读取同一文件，与 `nc1`、`nc3` 的 SHA-256 一致
（`f4d4755d86cf200c4c128d7528d038f5435a2c1ae650299376914999686616f5`）。
联合备份在镜像捕获时因空间风险人工中止，未验证 Nextcloud 服务重启持久性、变更后恢复。
故 ARM64 尚不能结项。首次失败和清理详情见发布验证计划，保留第 13 节 amd64 结果。

### 2026-12-18 whlspad ARM64 续验

沿用 mm2 候选版本，部署与镜像基线见[发布验证计划](release-validation.md)。
199 首次部署成功，Nextcloud 状态探针通过，测试用户的目录身份标识已生成。
本机 Nextcloud 34.0.2-r13，镜像 ID 前缀 `9fb3b490dd62`。通过 Chromium 登录
LLNG，`nc1` 写入并回读 WebDAV 文件，`nc10` 重复 apply 后读回，`nc9` 单独执行
`anas restart nextcloud` 后读回。三次均使用新会话，内容与上节同一测试样本摘要一致。
备份后 `nc11` 复读通过，`nc12` 覆写后读到新内容，SHA-256 为
`fb405357ba50c7215e1f08bf6dd74e50d3dea3ab752782ca775ec7dbc6077fcf`。
恢复后 `nc13` 读回原文件，SHA-256 与 `nc1` 一致。此次同机重启与备份恢复通过。

恢复后 LOGOUT-R-015 的 `nc14`、`nc16` 通过，含中央站点 Cookie 丢失后重新认证，
回调 state 匹配。LOGOUT-R-016 的 `nc15` 门户退出通过。三组目标会话均返回 401，
独立会话保持 200，中央 Cookie 不能恢复登录。未复测无浏览器删除，保留 mm2 观察结果。
LOGOUT-R-021、022 沿用 mm2 证据。上述结果不覆盖目录事件、升级等其余 ARM64 范围。

同日再次续验时 199 SSH 超时。Nextcloud 旧版标签 `module/nextcloud/34.0.2-r7`
指向 `e5c74ad7664eb8ef0969fc77c530a812103f7419`，模块清单含 linux/arm64。
已提取旧版源码，未运行升级。针对 LOGOUT-R-015、016 的增补用例
（LLNG-READY-T-006）仅完成本地发现，待实测目录禁用后 60 秒内撤销及其他用户会话
隔离、IAM 故障时本地退出、旧回调不影响新会话等。上轮实测结果保持不变。

### 2026-12-18 whlspad 目录撤销、升级及旧 UID 迁移

受限证据根目录 `/home/whl/anas-arm199-1217/r18`，沿用上节 CLI、Chromium 和当前镜像。
首次使用 at17_，后续另建 Btrfs 工作区 `/data/anas-nc-upgrade18`（at18_）。
均在独立网络和 Docker 中执行，未改发布清单。

- LOGOUT-R-015、016 / LLNG-READY-T-006。原 n1 通过 4/5。复制完整有效签名 Cookie 后
  回调产生 303，浏览器跟随到 404，旧 r12 用例预期 403。首次诊断遇到容器解析问题，
  改用隔离入口 IP 和 Host 后 diag2 通过。按用户确认更新 r13 用例，保留 5 分钟内携带
  完整签名 Cookie 可重放回跳的风险，不能据此恢复登录。未改变产品实现。
  在 at18_ 全量重跑 final/result.json 通过 5/5，含双向退出、IAM 暂停时先本地退出、
  恢复后重试、缺失 Cookie、错误 state、签名篡改、重放及新会话保护。禁用目录账号后
  2.192 秒观察到游标 29、待办和目标会话清零。重新启用后原会话仍失效，另一用户保持。
  目录事件与直接删除数据库行是不同路径，未改变上节对后者的记录。
- Nextcloud 升级。按 `module/nextcloud/34.0.2-r7` 源码编译 ARM64 Hook 与镜像
  `7a86d86055f9e7085e3b7d047db6401f555d1ec7542e675221fa026b41cfac10`。
  首次预检缺 contracts，补齐后部署 `20261217T175805Z-eaa14960`，nc181 写入并回读。
  保持 LLNG r19，apply 到 r13（`20261217T180053Z-9bfc2e8a`）成功，直接升级后的
  旧账号登录失败，OIDC 回调 HTTP 400，nc182 未读到文件。磁盘文件内容不变，
  LDAP 映射仍用旧登录名，r13 按 sub 查找目录 UUID。不能宣称自动迁移通过。
- 经用户确认只在 at18_ 按[旧 UID 迁移手册](../../docs/operations/runbooks/nextcloud-legacy-uid-migration.md)
  演练。无加密、无分享、无目标账号或存储冲突。进入维护并停 cron、push 后备份整个
  Nextcloud 数据库、配置、用户和头像目录并校验归档。首轮事务发现后台任务已消费，
  按停写后的引用清单改为处理首次使用通知，再回滚演练通过。迁移 UID、存储、挂载、
  DAV、活动和用户引用，移除旧令牌和 OIDC 会话，改名目录，更新路径哈希与系统联系人。
  迁移后 home 存储编号 3、样本文件 ID 152、72 条缓存记录的 ID/路径/大小摘要、
  文件及头像内容和权限、日历 4/5 与通讯录 3 的 URI、其他 LDAP 映射不变。
  清缓存脚本首次缺少 LDAP 构造参数，改用容器依赖注入后 LDAP 查找及用户后端检查通过。
  退出维护并重启，cron、push 恢复。原测试用户未填 AD displayName，迁移后显示 UUID，
  仅给此测试用户补齐与原显示名相同的 displayName。check2.log 记录实际门户 SSO、
  OCS 身份与显示名、文件 GET 200 和原始 SHA-256、WebDAV/两个日历/通讯录 PROPFIND
  均为 207。组、配额、使用量和首次使用时间保持一致。手工演练通过，未实现自动迁移，
  未验证加密、多账号、共享或跨版本降级。归档与一次性脚本位于受限目录，不能直接复用于别的实例。

2026-12-18 用户确认，Nextcloud 旧 LDAP 账号采用手工迁移。升级前核对内部 UID
与目录 UUID，仍用旧用户名的账号按上述手册备份、停写、迁移并逐项验收。按此方式，
199 上单个未加密测试账号的迁移验收通过。保留直接升级后 HTTP 400 的兼容性记录，
不承诺自动转换，也不将这一结果外推至共享或加密数据。
