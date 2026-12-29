# 2026-12-18 非 Mail 模块发布复核

基线为 `844f4dd1` 加当时工作树，含未提交的 Forgejo 控制器 Dockerfile 和 ARM64 验收补记。共 26 个模块。按[发布检查表](../../docs/developer/module-design-checklist.md)、[晋升决定](../plans/release-validation.md)、[平台清单](../../.github/modules.json)和[升级目录](../../test-env/upgrades/catalog.yml)核对。以下是发布前审查，实机结果引用配对计划。本轮未重新部署、签收远端制品或触发线上发布。

**20 个 release 均通过依赖筛选，6 个 developing 被排除。** 对 20 个候选，5 个优先进入制品核对，3 个需专项核对，12 个受共享升级组影响。分组按最需要先处理的事项互斥统计。已确认的范围决定继续有效，不把延期项算作当前版本失败。没有证据证明全部 20 个当前构建已通过所有实机门禁。

## 优先核对正式制品的 5 个

| 模块 | 已有依据 | 发布前核对 |
| --- | --- | --- |
| user_portal 0.1.0-r1 | [门户验收](../../modules/user_portal/dev-docs/plans/archived/user-portal.md)已归档。199 补测门户 OIDC、改密、委派与 Passkey | 首发。核对双架构正式包与测试输入；已决定不以应用目录和目录事件整体计划收尾为前提 |
| versitygw 1.7.0-r4 | [S3 计划](../plans/versitygw-module.md)本版 amd64 通过，mm2 原生 ARM64 11 组通过 | 首发。当前只发 amd64；可评审加入 ARM64，须同步平台清单和打包 |
| postgres 18.4.0-r5 | [独立升级组](../plans/upgrade-testing.md)通过 r3→r5、拒绝直接回退、快照恢复、再应用与逐行 SQL 对照；[认证与轮换](../plans/credential-rotation.md)通过 | 已确认可独立结算。轮换专项为 amd64，199 有 ARM64 联合使用与恢复；核对正式双架构镜像，不将联合使用写成 ARM64 全量轮换 |
| mariadb 12.3.2-r5 | modules-base 第五轮真实往返通过 | 核对当前双架构镜像启动、健康和已测版本对应关系 |
| samba_fs 4.23.6-r8 | 同组通过，含原生扩展构建和持久标记 | 核对 ARM64 正式构建、挂载与健康证据。旧版网络兼容辅助只用于历史端 |

后两项见[基础组记录](../plans/upgrade-testing.md)。未从这份往返报告确认当前两种架构的全部实机结果。

## 需专项核对的 3 个

| 模块 | 已通过范围 | 未闭合或需复核 |
| --- | --- | --- |
| immich 3.2.4-r2 | 已晋升，非手机业务 M1—M3、媒体与恢复、队列故障通过 | [私有计划](../../modules/immich/dev-docs/plans/immich-module.md)仍写 developing、M4 开放，与根晋升记录冲突。核对当前正式镜像、依赖组合及共享门禁，再统一记录。真实手机上传、后台备份与退出已确认延期 |
| forgejo 17.0.1-r3 | [amd64 首发范围](../../modules/forgejo/dev-docs/plans/archived/forgejo-module.md)已验收。ARM64 纯托管含 Git、LFS、包、重复部署和恢复通过 | 当前控制器构建由 go install 改为 go build，核对最终 amd64 构建与 Actions 回归。ARM64 纯托管可单独评审；Actions R-052/053 仍缺真实 Runner |
| incus 7.3.0-r5 | [amd64 验收](../plans/incus-module.md)已通过，M8 延期。ARM64 控制程序连接 amd64 KVM 完成 63 项 | 源码 images/catalog.json 为 []，核实正式打包使用已签收的 Runner 目录和完整镜像字节。扩 ARM64 需原生 KVM 宿主、客体、正式包和 Runner 联验 |

后三项均按首发登记。Forgejo 与 Incus 现仅发 amd64，已签收的历史包不能直接证明本次重新构建的内容。

## 受共享升级组影响的 12 个 release 模块

以[升级计划 M3](../plans/upgrade-testing.md)的 UPGRADE-R-014—019、026—030 为依据。当前四组配置均可导入。以下缺口影响组合验收，未把组内每个组件判为单独故障。

| 组 | 模块与版本 | 还需验收 |
| --- | --- | --- |
| modules-ddns（4） | ddns_go 6.17.4-r7、ddns_updater 2.10.0-r5、lego 5.3.1-r6、oauth2_proxy 7.15.3-r6 | 准备受控 DNS 区，解决旧 OAuth2 Proxy 的 issuer 兼容路径；执行真实记录写入、旧新升级、回退和再应用，逐阶段核对 DNS、证书与入口认证 |
| modules-app（8） | collabora 26.4.2-r7、eturnal 1.12.2-r7、lam 9.6.0-r9、llng 2.23.4-r19、meshcentral 1.2.4-r9、nextcloud 34.0.2-r13、samba_dc 4.23.6-r13、traefik 3.7.10-r8 | 提供可复现的 Samba DC 旧 OID 迁移制品，复验当前 CLI 恢复旧 LLNG 时对不存在的 LLNG_adminer 服务的处理，解决 NetBird 注册阻塞，按目录完成正式十目标往返 |

应用组另含已独立结算的 postgres 与仍开发的 netbird。九目标诊断往返的新版和再应用均通过 18 个服务与 6 个持久标记，旧端恢复借助旧 CLI，使用 r11 诊断迁移镜像且排除了 NetBird。该结果无法替代完整组。NetBird 移出 LLNG 本版业务范围的决定未删除升级目录里的目标。

- [Nextcloud](../plans/module-iam-bidirectional-logout.md) 本版 amd64 已晋升。199 完成双向退出 5/5、重启、恢复、目录禁用和 r7→r13 手工迁移，具备 ARM64 评审依据。旧 UID 未迁移时登录 400。复制五分钟内完整签名 Cookie 可重复回跳，不能恢复登录。手工演练仅覆盖单个未加密账号。
- [LLNG](../../modules/llng/dev-docs/plans/llng-production-readiness.md) 本版 amd64 已晋升。ARM64 重建 r9→r19 的 T-008 通过，历史官方镜像仍含 x86-64 程序。扩 ARM64 前应补对 R-010 全部适用应用，尤其 oauth2_proxy、Immich、bookkeeping 的真实旧会话、组和角色撤权；本次排除 Mail。T-008 未覆盖当前 CLI 恢复历史部署。

## 仍在开发的 6 个

| 模块 | 已有结果与缺口 |
| --- | --- |
| vikunja 2.8.0-r1 | [归档计划](../../modules/vikunja/dev-docs/plans/archived/vikunja-module.md)覆盖旧 r4。199 已验真实登录、身份变化与 LLNG 恢复。按[当前要求](../../modules/vikunja/dev-docs/requirements/vikunja-module.md)补齐或核实 VIK-R-017—019、021—027 对应制品的双架构、双数据库、浏览器退出、业务数据与附件恢复、API、CalDAV、Webhook、凭据轮换和负载。后台强退属已接受限制 |
| netbird 0.76.1-r7 | [当前 LLNG Hook](../../modules/llng/hook/iam.go)明确拒绝注册。补目录管理员映射、Dashboard 令牌、已接入设备和个人访问令牌的撤权，验证跨重启、退出和应用组往返。旧记录中的普通用户 URL 判断已变化，以当前实现为准 |
| freeradius 3.2.10-r5 | [现有脚手架](../../modules/freeradius/docs/technical.md)通过基础组往返，健康检查仅运行 freeradius -XC，未见完整业务验收矩阵。建议先确认生产认证范围，再补真实客户端允许/拒绝、计费、密钥与恢复验证 |
| gopeed 0.1.0-r1 | [M0—M7](../../modules/gopeed/dev-docs/plans/gopeed-module.md)未闭合。补新版引擎及管理/用户界面、Linux 实例隔离与回收、登录撤权、Samba 配额、个人限速与全局预算、故障恢复；旧宿主限速证据不适用 |
| ai_agent 0.1.0-r4 | [计划](../../modules/ai_agent/dev-docs/plans/ai-agent.md)有独立 Forgejo 回复与授权实测。仍缺真实模型和执行环境、队列调度、运行中撤权、写入与审核、预算和出网限制、正式部署与恢复 |
| bookkeeping 0.1.0-r1 | [计划](../../modules/bookkeeping/dev-docs/plans/bookkeeping.md)基础模型与部分接入通过。补原件与凭证保存、插件隔离、对账撤销、报表附件、模型插件和正式安装、门户联调、业务回归 |

## 本轮复核方法

- 运行 check-release-modules --module all，仓库共 21 项 release，扣除 Mail 后 20 项，需审查的依赖为零。升级目录校验通过，27 模块、6 组、21 条迁移。以 image-release/46-2 为历史端，4 组模块配置在两端成功导入；本机非 Btrfs，未验证真实快照。
- 发布筛选测试及 25 个非 Mail Hook 包通过。FreeRADIUS 无 Hook 包。Incus 首次因沙箱禁止在主目录建测试目录失败，单独重跑通过。配置兼容检查首次遇 Go 缓存权限限制，重跑通过。
- 模块文档生成校验、需求覆盖、测试目录、计划和需求索引检查通过。未更改产品实现、发布状态、平台清单或验收标准。建议先完成 DDNS 和应用两组的实机往返，再按相同构建输入核对正式包。
