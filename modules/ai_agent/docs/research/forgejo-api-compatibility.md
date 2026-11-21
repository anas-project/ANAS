---
doc_type: research
created: 2026-10-09
updated: 2026-10-23
evidence_as_of: 2026-10-23
---

# Forgejo API 与 AI Agent 编排兼容性

本文核对固定版 16.0.5 与旧部署版 15.0.7 的外部接口，并补充 2026-11-22 改定的 17.0.1 基线，供[编排设计](../architecture/orchestration-design.md)使用。
它是版本研究，不是部署验收报告；真实验收仍记录在[实施计划](../../dev-docs/plans/ai-agent.md)。

## 版本与方法

2026-10-12 用户指定后续设计/验收基线为 **16.0.5**；当前 ANAS `modules/forgejo/module.yml` 固定
**15.0.7**。本文围绕用户指定版本核验，不把可变的“latest”作为接口依据，也不替代部署升级评估。
本轮没有升级部署。16.0.5 定义重新下载后摘要不变，管理员 token 与 hook handler 也已重读。

直接下载两个固定 tag 的 `templates/swagger/v1_json.tmpl`，比较路径、operation 与相关 definitions，
再读 16.0.5 的 API 路由、管理员 token handler 和 webhook 常量。不是比较可变的 `main` 分支，也未
把“接口存在”当成“端到端可用”。15.0.9 的全部接口未单独比较，因此不推断新 API 是否回移到该补丁版。

| 官方输入 | 路径数 / definitions 数 | SHA-256 |
| --- | --- | --- |
| [15.0.7 OpenAPI](https://code.forgejo.org/forgejo/forgejo/src/tag/v15.0.7/templates/swagger/v1_json.tmpl) | 314 / 244 | `718e520e48dcdcb6796b11ecfd6b524f2d762edd8debfbba912846a06578a5d2` |
| [16.0.5 OpenAPI](https://code.forgejo.org/forgejo/forgejo/src/tag/v16.0.5/templates/swagger/v1_json.tmpl) | 326 / 246 | `5047480080ab408814b3a1b13db5fb17aac084831556be17b6e28321afb2c332` |

原始文件与比较输出在 `/tmp/anas-ai-agent-refinement-20261009/`，不进 Git，也不声称这是共享耐久证据库。
固定官方 tag 与上表摘要是可重新获取和复核的输入。

## 对设计有影响的变化

路径新增 12 个、删除 0 个。新增并不意味着原有接口的所有行为保持不变；以下只覆盖编排相关调用面。

| 接口或 schema | 比较结果 | 编排影响 |
| --- | --- | --- |
| `GET/POST /admin/users/{username}/tokens`、`DELETE .../tokens/{token}` | 16.0.5 新增；handler 不要求 basic auth，路由要求站点管理员与 admin scope | 目标设计采用管理员 API token；旧客户端仍走 15.0.7 basic auth + Sudo 路径，迁移/实机未完成 |
| `CreateAccessTokenOption` | `name`、`scopes`、`repositories` 形状未变；返回 `AccessToken` 增加 `created_at` | 仓库限定模型继续使用，不能由 schema 相同推断所有 scope 组合已实测 |
| `Create/Update/DeleteFileOptions`、`ChangeFilesOptions` | 新增 `force_overwrite_new_branch` 布尔值 | 不发送或固定 false；不得用强推覆盖已存在的工作分支来“修复”冲突 |
| `IssueMeta` | 16.0.5 将 `owner`、`repo`、`index` 列为 required | 建依赖必须始终发送完整三字段，沿用旧版实测要求 |
| Actions | 新增 run 取消、run jobs/logs、job logs、仓库/run artifacts 与 zip 下载；另有 `/actions/run` | 提高 Actions 可观察性，不构成切换执行后端的理由 |
| `/user/activitypub/follow` | 新增路径 | 与当前编排无关 |

管理员 token 认证结论来自固定版本的[路由](https://code.forgejo.org/forgejo/forgejo/src/tag/v16.0.5/routers/api/v1/api.go)
和[handler](https://code.forgejo.org/forgejo/forgejo/src/tag/v16.0.5/routers/api/v1/admin/user_token.go)，不是仅凭端点名字推断。
真实最小 scope、仓库限定、轮换失败和禁登录机器人账号行为仍需对选定镜像验证。

## 已复核仍可用的能力与限制

| 调用面 | 固定定义的结果 | 本地实现/设计处理 |
| --- | --- | --- |
| 标签 CRUD | `CreateLabelOption` 必填 name/color；修改支持 color；返回颜色示例无 `#` | 使用语义配色，比较时规范化；控制/状态两种固定颜色不足以表达失败与风险 |
| 评论（2026-10-23 纠正） | 16.0.5 的 `/issues/{index}/comments` 只提供 since/before，一次返回全部；`/issues/comments` 和 timeline 才提供 page/limit | 原“单 issue 评论只读一页”的判断不成立；移除误加的翻页循环，仍需持久上下文和状态 ID 恢复 |
| contents / PR / dependencies / hooks / teams / tracked time | 相关核心路径保留；应连同引用的 schema 检查，不能只看路径数 | 保留现有 REST 方案；重试、并发和授权仍需真实测试 |
| Projects | 两版 OpenAPI 无 project/board/column 路径，16.0.5 webhook 常量也没有 Projects 事件 | 继续只作人类视图，不开发猜测性的看板同步 |
| 模板 | 默认分支仓库模板可有多份 YAML；无条件显示字段或模板自动指派的已核验能力 | 以配置生成多场景模板，执行模板冻结文档；指派由程序完成；标签预选不充当批准 |

Projects 事件依据：[16.0.5 webhook 常量](https://code.forgejo.org/forgejo/forgejo/src/tag/v16.0.5/modules/webhook/type.go)。
模板依据：[官方模板文档](https://forgejo.org/docs/v16.0/user/repository/issue-pull-request-templates/)及旧版历史实测；
本轮没有重新提交 16.0.5 表单，因此不能宣称答案渲染和浏览器行为全部通过新版验收。

## OIDC 组映射

上游支持 `groups` claim 到组织/team 的静态映射，以及受控成员移除；也提供动态映射。这属于 Forgejo 自身的
仓库协作权限配置。2026-10-23 确认的 ai_agent 单组方案不再依赖 team 投影；不需要为它增加 LDAP 登录源。
动态“移除全部未映射 team 成员关系”影响更大，不作为默认。
映射配置依据：[官方 OIDC 组映射](https://forgejo.org/docs/v16.0/admin/advanced/oidc-group-mappings/)。

本地 `modules/forgejo/forgejo/entrypoint.go` 已配置 groups claim 与管理员组，但未配置 group-team-map
和 removal。登录时映射不能代替目录事件同步；目标设计由 ai_agent 通过稳定身份对应、只读 LDAPS 和
目录事件复核 `CAP_ai_agent_use` 与账号状态，并单独核对仓库访问。单组授权尚未接通，真实撤权时延仍需实测。

## 后续验证边界

升级到已选定的 16.0.5 后仍需验证：管理员 token 发放与吊销、scope/仓库限制、机器人禁交互登录而 API 仍可用、
完整评论的状态恢复、状态评论超时查证、文件 SHA 冲突、依赖与 webhook payload，以及实际 IAM 的组新增/移除。
不能因 OpenAPI 没有删除路径，就把 15.0.7 的历史通过结果复制成 16.0.5 的验收结果。


## 2026-10-12 补充核验

重新下载的 OpenAPI 仍为 326 条路径、246 个 definitions，SHA-256 与上表一致。新增读取的
[admin/hooks handler](https://code.forgejo.org/forgejo/forgejo/src/tag/v16.0.5/routers/api/v1/admin/hooks.go)
接受分页并返回系统 hook 列表；这不足以判定旧“列表恒空”现象的全部成因，但足以要求新版重新实测，
不能沿用绝对结论。输入和日志在 `/tmp/anas-ai-agent-design-20261012/`，不属于耐久共享归档。

模板文件在默认分支生效，因此设计增加 issue 驱动的配置 PR：Agent 起草配置，程序生成/校验模板，
有权人员合并后刷新。此为 ANAS 目标流程，并非 Forgejo 自带“用聊天配置模板”的功能。
本轮只改变文档基线，没有运行 16.0.5 实例，也没有把旧探针结果改名为新版通过。


## 2026-10-23：评论分页假设纠正

真实固定 Forgejo 16.0.5 在传入 page=2 时再次返回相同的 issue 评论，使先前误加的翻页循环报无进展。
重新读取[固定版 `ListIssueComments` 源码](https://code.forgejo.org/forgejo/forgejo/src/tag/v16.0.5/routers/api/v1/repo/issue_comment.go)
及运行实例的 OpenAPI 后确认：`/repos/{owner}/{repo}/issues/{index}/comments` 不读取 page/limit，查询选项
只有 issue、since/before 和普通评论类型；仓库级评论与 timeline 的处理函数才设置 `ListOptions`。
因此旧客户端的单次请求不是单页遗漏，先前研究与评审将不同接口混淆了。已修正当前设计/客户端，并保留历史失败记录。

issue 列表仍需分页。单 issue 评论完整响应若超过客户端 4 MiB 限额或损坏，应拒绝而不是用于上下文。
105 个 issue/105 条评论与响应丢失用例的执行结果、源码摘要及镜像基线统一记入[计划 §33](../../dev-docs/plans/ai-agent.md)，
不以此替代登录、授权或完整恢复验收。

## 2026-11-22：基线改为 17.0.1

用户将设计/验收基线改为与 `forgejo` Module 一致的 **17.0.1**。读取固定 tag 源码（SHA-256）：
[`routers/api/v1/api.go`](https://code.forgejo.org/forgejo/forgejo/src/tag/v17.0.1/routers/api/v1/api.go)（`889589a7…55e3a`）、
[`admin/user_token.go`](https://code.forgejo.org/forgejo/forgejo/src/tag/v17.0.1/routers/api/v1/admin/user_token.go)（`82fbc60f…42f2`）、
[`utils/access_token.go`](https://code.forgejo.org/forgejo/forgejo/src/tag/v17.0.1/routers/api/v1/utils/access_token.go)（`313e1c45…a502`）、
[`repo/issue_comment.go`](https://code.forgejo.org/forgejo/forgejo/src/tag/v17.0.1/routers/api/v1/repo/issue_comment.go)（`244fdad9…e264`），以及 `permissions/` 中间件。

| 事实 | 对编排的影响 |
| --- | --- |
| `/admin/users/{u}/tokens` 的 GET/POST、`/{id}` DELETE 位于 admin 组，中间件为 `tokenRequiresScopes(admin)`、`reqToken()`、`reqSiteAdmin()` | `ReqToken` 只要求已登录，`TokenRequiresScopes` 在非 token 认证时直接放行，因此管理员口令认证可用；客户端改用此路径并去掉 `Sudo` |
| 旧 `/users/{u}/tokens` 的 POST/DELETE 仍挂 `reqBasicOrRevProxyAuth()` | 只接受口令或反向代理认证；不再使用 |
| 共用 `utils.CreateAccessToken` 按 `ctx.Doer()`（调用的管理员）判定 `repositories` 可见性，随后 `ValidateAccessToken` 校验仓库限定 token | 管理员发放时 Agent 不是 collaborator 也能成功，Agent 使用时仍按自身权限；“先授 collaborator 再发 token”保留 |
| 单 issue `ListIssueComments` 仍只解析 before/since | 完整读取结论不变 |

只读了源码，未运行 17.0.1 实例；scope 组合限制、禁交互登录、轮换与 webhook 行为仍需真实验收。
