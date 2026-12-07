---
doc_type: plan
status: implementing
created: 2026-11-02
updated: 2026-12-07
---

# 发布状态与依赖验证实施计划

> 2026-12-06 用户决定删除 Casdoor 与 Authelia Module，LLNG 是唯一 IAM Provider。下文 Casdoor 相关待办不再执行，其历史证据保留但不计入 LLNG 验收；Casdoor 专属判据的处理以配对需求为准，未标记为通过。

规范：[发布状态与依赖验证](../requirements/release-validation.md)。沿用现有分支、双 Registry 和版本计算流程，不增加服务。

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M1：依赖提醒与验收审查门禁 | RELPUB-R-001 | 实施中；扫描和前置阻断已实现，本机反例通过；线上候选与人工依赖审查尚未收口 |
| M2：仅 release 的发布范围与目录保持 | RELPUB-R-002 | 实施中；镜像/mirror/Module 范围过滤及旧目录合并已接线，shell 回归通过；线上发布未执行 |

## 本轮候选与限制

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
