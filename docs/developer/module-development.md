# Module 开发

新建、升级或评审 Module 时，使用 [Module 设计与发布检查表](/developer/module-design-checklist)
统一记录机械门禁、人工评审和真实环境证据。

## 基本职责

Module 是独立的发布和部署单元。它拥有：

- `module.yml` 中的身份、版本、ABI、依赖、能力和配置声明；
- Docker Compose 定义；
- 需要时使用的 Hook；
- 模板、构建上下文和运行资产。

Module 不应依赖仓库检出的相对路径才能启动。冻结后的 deployment 必须携带运行所需的 Compose、环境、文件和 Hook 二进制。

`module.yml` 声明 Module 身份；没有该文件的开发目录不进入运行时或文档 inventory。
已列入发布清单的 Module 缺失 manifest、已存在的 manifest 无效，或有效 Module 未登记发布清单时，门禁仍然失败。

Module 参数的业务语义属于 Module，不属于 Core。跨参数校验放入 `validate` Hook，派生值放入
`calculate` Hook，持久状态协调使用 lifecycle operation/reconciler；不要要求 Core 添加
Module 名称分支或直接改写私有参数。完整边界见 [Core 实现标准](/architecture/core-implementation-standard)。

只有确实需要管理员显式调用、且不属于通用生命周期或 Contract 的特有运维动作，才使用
[Module 专属命令](/reference/module-commands)。命令必须声明类型化参数和固定 executor；不得以命令
为名暴露 shell、argv、Docker、systemd 或 SSH 透传。

## 上游源码补丁

如需新增或修改针对 Module 上游源码的补丁，必须先询问用户并取得明确确认，再实施。询问时说明补丁的必要性、修改范围，以及对后续上游升级和维护的影响。

## 持久数据归属

按**恢复语义**划分目录，不按“是否由用户上传”划分：

- Module 的用户数据若必须结合数据库与文件存储才能完整恢复，数据库和相应文件都必须进入受管
  `data/`（`${DATA_PATH}`）范围，不得将文件放入 `userdata/`。共享数据库仍由 Provider 保管，
  不要求和文件处在同一个子目录，但必须具有匹配的恢复点。
- 只有数据脱离数据库仍可独立存在和使用，或者数据库仅是可从数据重建的辅助索引/缓存时，才可放入
  `userdata/`（`${USER_DATA_PATH}`）。文件能被图片查看器打开，并不代表应用的资产归属、相册、
  权限和路径关系能恢复；这些关系依赖数据库时，仍属于前一类。
- 一个 Module 可以同时有两类目录，但必须逐目录记录事实来源、数据库依赖、备份覆盖和恢复顺序。
  普通 Samba 共享文件是可独立数据的例子；Immich 受管媒体与数据库应共同归入 `data/`。
  只读外部图库沿用源目录所有权，源文件与 Immich 内的元数据分别说明恢复边界。

把路径写在 `data/` 下不等于已经被备份：外部挂载、符号链接、嵌套子卷及外置数据库必须核对实际
覆盖。使用 ANAS 的备份机制协调停写、捕获与恢复；部署回滚会回退 `data/` 中的数据库和文件，必须
说明快照之后新增内容可能丢失。不得通过把耦合文件放入 `userdata/` 来规避这项影响。

本规则适用于新 Module 和后续存储变更；既有不符合项应单独评审迁移。迁移必须停写、备份、验证数据
与路径关系并具备失败恢复，不得只改挂载路径或在普通 apply 中静默搬迁。

### 持久目录声明草案（2026-10-13，未实施）

目标由 Module 逐目录声明稳定名称、服务或 compute Resource、运行时路径、UID/GID、权限和敏感性。
后续评审建议仅作为冻结目录清单：Compose 复用既有 DATA_PATH 挂载，compute 复用受管卷接口，不增加
一套自动挂载变量、账号模板或备份策略字段。guest UID 不等于宿主 UID；sensitive 不是备份/加密开关。
声明移除不自动删数据，保留映射仍需覆盖备份。既有目录不因新声明自动迁移；数据库/Secret Store 状态不复制。

字段草案 `persistent_directories` 和认证/临时代码示例见[AI Agent 持久化设计](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/docs/architecture/persistence-and-recovery.md)。
当前 manifest 尚未支持该声明，现有 `temporary_directories` 仅用于 Compose 临时目录，不能跨用于 Incus。
本段是后续契约设计，不能据此修改现有 module.yml 或宣称受管池已加入备份。

同机复用 Samba FS 的个人/公共用途目录时，参见[Samba FS 用户文件接入规范](/developer/samba-fs-file-access)。它区分文件系统权限与 SMB 共享限制，列出适合的 Module 和四种共享配置；Home/Share 优先、公共写入者共同编辑/覆盖/删除和首期基础权限范围已确认，具体 Module 接线仍须实施与验证，不表示当前通用挂载接口已可用。

## 版本与 revision 所有权

`version` 跟随规范化的上游应用版本；`revision` 表示同一上游版本下已经发布的 ANAS 镜像
修订。日常功能、修复和文档提交不得为了“有修改”而手工提升 `revision`。正式值由变更合并到
`image-release` 后的发布流程计算，并同步写回 `module.yml`、`localization.yml`、Compose 镜像
标签和生成文档，再随发布结果回到 Git。

本地唯一需要临时修改 `revision` 的场景，是 E2E 必须编译一个不同于已发布镜像的测试版本。
此时所有 revision 投影必须保持一致；普通功能分支通常在提交前恢复已发布 revision，由
`image-release` 决定下一个正式编号。只测试 Hook、配置生成或不需要新镜像的用例，不应修改
revision。

发布候选已按声明修订号完成验收时，保留该编号及全部投影，避免发布时更换制品身份。
发布流程按[发布规则](release.md)保留较高的已声明编号；允许跳号，不因重复计算继续加号。

## 修改 Module 参数

Module 参数的机器契约只在 `modules/<name>/module.yml` 的 `config` 下声明。参数集合是
`types`、`defaults`、`input_required`、兼容字段 `required`、`must_resolve` 与 `changes` 中键的
并集；每个内置参数都必须有显式 `types.<parameter>`。修改时按以下顺序完成：

1. 在 `config.types` 声明 `string`、`bool`、`int` 或 `enum`，并在需要时写
   `constraints` 与非字面量 `default_source`；字面量默认值只写入 `config.defaults`。
2. 只有调用者必须输入时才加入 `input_required`；最终解析结果必须非空时加入
   `must_resolve`。不要为新代码增加旧式 `required`。
3. 在 `config.changes` 写明 `effect`、`apply` 和真实运行影响；敏感参数同时声明
   `sensitive: true`。需要让用户输入由 Secret Store 保管时，可对 `container_recreate`
   的敏感参数显式声明 `store_input: true`；该输入可通过配置事务设置、更新或删除，
   与应用内凭据轮换（`credential_rotate`）不同。旧明文配置必须迁移，冲突不会覆盖；
   `anas config set` 不接收此类值，使用受保护的配置事务或配置导入。
   跨字段规则由 `validate` Hook 或共享应用层执行，派生值由
   `calculate` Hook 产生。
4. 同步 Compose、Hook、模板、测试和迁移/兼容逻辑中的实际消费方。参数重命名不是简单删除再新增，
   必须说明旧配置如何迁移或被拒绝。
5. 在 `README.md`、`README.en.md`、`docs/technical.md`、`docs/technical.en.md` 的参数表中
   增加、删除或重命名同一路径。新增时可复制一行，只填写正确的第一列路径和最后一列人工审核的
   “作用/Purpose”；生成器会重写中间的类型、默认值、约束、环境变量和 effect 等机器列。删除
   Module 的最后一个参数时，同时移除四份文档中的参数表；可以保留明确说明“无参数”的章节，
   但不能留下空表或旧行。

然后在仓库根目录运行：

```bash
go run ./cmd/gen-module-docs
go run ./cmd/gen-module-docs --check
go test ./internal/runner ./cmd/gen-module-docs
```

普通生成模式保留四张表的人工“作用/Purpose”，刷新机器列及全局 Module 目录、配置统计、架构表和
inventory golden；`--check` 完全只读。不要手改这些全局生成块、golden 或正式 `revision`。
功能分支仍应提交可通过 `--check` 的完整语义和文档；`image-release` 发布会在计算最终 revision 后
再次生成全部持久输出，由 Bot 提交到发布分支，并在制品全部成功后安全快进回 `master`。

## 依赖和能力

- 硬依赖必须显式声明并参与选择与排序；
- 可替代实现通过能力 Provider 绑定；
- 仅排序关系不能隐式选择另一个 Module；
- 持久资源通过 Resource/Provider operation 管理，而不是共享数据库密码约定。

新增或修改 `capabilities.provides`、`dependencies.requires_capabilities`、Runner capability
registry 或 capability binding 时，必须遵守 [Capability 开发标准](/developer/capability-development)。

## Module 临时目录

Module 需要可丢弃的容器工作目录时，在 `module.yml` 顶层显式声明：

```yaml
temporary_directories:
  - name: runtime
    service: anas_example
    target: /var/lib/example/runtime
    lifecycle: container
    uid: 1001
    gid: 1001
    mode: "0750"
    min_free_bytes: 1073741824
    min_free_inodes: 1000
    required_features: [hardlink, exec]
```

`name` 使用小写字母、数字和下划线，以字母开头。`service` 可使用 Compose 原名或省略
`anas_` 的现有短名；Runner 冻结实际 service 名。`target` 必须是规范的容器绝对路径，
不能与该 service 的其他 volume/tmpfs 或临时目标重叠。声明的 service 只支持单个副本。
所有者、权限和两个容量下限必须显式填写；权限需允许所有者读、写、执行，组和其他用户均不能可写（例如允许 `0700`、`0750`、`0755`，拒绝 `0770`、`0775`、`0777`）。声明校验与启动前预检使用相同规则；历史冻结声明也不能绕过权限预检。
可选 `filesystem: [ext4, btrfs]` 限定实际文件系统类型；`required_features` 当前支持
`hardlink` 和 `exec`，仅声明应用确实需要的条件。没有固定 inode 总量的 Btrfs 以动态容量
检查，状态不把 inode 数量显示为零余量。

Runner 自动生成 `create_host_path: false` 的长格式 bind，source 使用
`${ANAS_TEMP_<大写NAME>}`。模块不得自行再挂同一目标，不得在配置、Secret、Hook 输出或
`config.exports` 中写入 `ANAS_TEMP_*`。实例路径只在该模块执行 Compose 时注入，不写进
冻结 `.env` 或 deployment；容器重建重新分配，自动重启继续使用同一实例目录。
目录内容不参与备份、快照或回滚；Module 必须能从空目录启动。需要初始化模板时，复用
模块自身的冻结 Hook/启动入口，不要让 Core 识别应用目录或管理编辑会话。

## 配置与 Secret

只声明 Module 实际消费和导出的配置。不要依赖全量环境注入；生成的 `.env` 应只包含当前 Module、依赖闭包和显式声明的键。敏感值不得写入日志或非必要容器。

开始实现前阅读[Module、Contract 与 Resource 设计](/architecture/module-contract-resource-design)和[环境变量契约](/reference/module-environment-variables)。

## ANAS 管理凭据的轮换范围

ANAS 生成、保存或有权写入应用内部状态的密码、shared secret、client
secret 和签名/加密密钥，都必须记录 owner、consumer、authority 和轮换状态。
声明为可轮换时，发布验收必须覆盖三个作用域：

1. **单目标**：轮换一个逻辑凭据或一个 Module 本地账号；
2. **Module 全部**：按依赖顺序原子轮换某 Module 拥有的全部 ANAS-managed 凭据；
3. **deployment 全部**：用同一 planner/ready barrier 轮换活动部署中所有纳入统一 lifecycle 的凭据。

每个范围都必须说明 candidate 生成、应用内更新、probe/verify、Secret Store 提交、
停机面和失败回滚。多次手工执行单凭据命令不能冒充 Module/deployment 级原子轮换。

当前 CLI 只部分覆盖这个目标：`anas credential rotate <id>`、
`anas credential rotate --module MODULE` 与 `anas credential rotate --all` 分别覆盖
`credentials.provides` 统一 lifecycle 的单目标、Module owner 批次和 deployment 批次；
`anas admin local rotate MODULE [ACCOUNT]` 覆盖单个本地账号。尚无通用的跨凭据类别事务，
`credential rotate --module/--all` 也不包含 Resource credential、本地管理员或
外部 API token。在这些范围实现前，Module 文档和发布检查必须标为 manual/unsupported，
不得宣称“全部 ANAS Secret 可轮换”。

## 新 Module 的 IAM 协议选择

新集成的应用 Module，如果固定上游版本支持 OIDC，ANAS 就只接入 OIDC：即使上游同时支持
SAML，也不增加 SAML 实现、配置入口或 fallback。Manifest 的 IAM 消费接口只声明 `oidc`，
Hook 注册、应用配置和登录/登出验收均围绕 OIDC 实现。仅当上游不支持 OIDC 时，才考虑 SAML。

这条规则约束新应用的 IAM 登录接入，不要求移除既有 Module 的 SAML 支持，也不限制 IAM
Provider 对外提供的协议。LDAP/LDAPS 目录同步和托管应急账号仍按各自规范处理。

## 使用 OIDC/SAML 的 Module：双向登出设计规范

任何直接消费 `iam` capability 并使用 OIDC 或 SAML 建立应用会话的 Module，都必须在设计
阶段分别回答以下问题：

1. 用户从应用点击退出时，应用会话是否失效，IAM 中央会话是否也失效？
2. 用户从 IAM 退出时，IAM 能否通知应用并使原应用会话失效？
3. 管理员在无用户浏览器参与时撤销 IAM session，应用会话是否立即失效？

Module 设计必须遵守以下边界。规范来源是[使用 OIDC/SAML 的 Module 双向登出要求](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/module-iam-bidirectional-logout.md)（仓库
`dev-docs/`，不在本站发布），本节是它对 Module 作者那一面的摘要；两者冲突以要求文档的需求矩阵为准。

### Provider-neutral 注册

Module 只读取自己的 `ANAS_IAM_BINDING__<APP>__*`，并在 `calculate` Hook 发布自己的
`ANAS_IAM_CLIENT__<APP>__*`。不得按 Provider 名称分支，也不得生成 LLNG 或其他实现的私有字段。

OIDC Module 支持 IAM 主动登出时发布：

```dotenv
ANAS_IAM_CLIENT__<APP>__POST_LOGOUT_REDIRECT_URIS=https://app.example/logged-out
ANAS_IAM_CLIENT__<APP>__OIDC_LOGOUT_URI=https://app.example/oidc/backchannel-logout
ANAS_IAM_CLIENT__<APP>__OIDC_LOGOUT_METHODS=backchannel,frontchannel
ANAS_IAM_CLIENT__<APP>__OIDC_LOGOUT_SESSION_REQUIRED=true
```

SAML Module 支持 SLO 时发布：

```dotenv
ANAS_IAM_CLIENT__<APP>__SAML_SLS_URL=https://app.example/saml/sls
ANAS_IAM_CLIENT__<APP>__SAML_SLS_BINDINGS=redirect,post
```

URI 与 method/binding 必须成对。`POST_LOGOUT_REDIRECT_URIS` 只是导航允许列表，不能替代
OIDC 通知 endpoint；普通 `/logout` 页面不能冒充 back-channel。协议切换、域名变化和重复
apply 必须清除另一协议或旧域名的残留字段。

需要目录管理员与普通用户两级角色映射的 Consumer，可在现有 `ATTRIBUTES` 中按需声明
`<claim>:anasRole:1`。`anasRole` 是 ANAS 的逻辑属性来源，不是 LDAP 属性或 OIDC 标准 claim；
Provider 根据受信 `SAMBA_DC_ADMIN_GROUP_NAME` 组成员资格计算 `admin` / `user`，不得读取用户可编辑
profile/Properties。Consumer 自行选择 claim 名和应用的 `roleClaim`；不需要两级角色的 Module 不声明。
此映射不改变 `sub`，也不替代目录变更后旧会话和独立凭据的撤销。当前 LLNG 的固定
实现按 RP 宏负责受信组计算；支持情况必须有对应版本验证，不能将一方通过结果推广到另一方。

Consumer 需要把准入组之外的目录组用于应用内权限映射时，可发布
`ANAS_IAM_CLIENT__<APP>__CLAIM_GROUPS`，值为组名的 JSON 数组。Provider 必须从真实目录成员资格
生成这些组的 claim 投射，不能把组名追加到 `ALLOW_GROUPS`，也不能据此创建目录组或信任用户自报属性。
Forgejo 用它请求 team 映射组及管理员组。LLNG
原本返回实际目录组集合，无须另造一份成员副本。

退出与撤权的完整格式和双方义务以 [IAM 退出与撤权契约](../architecture/iam-logout-revocation.md) 为准。
需要区分目录准入丧失与普通退出的 OIDC Consumer，可请求现有通用注册字段
`ANAS_IAM_CLIENT__<APP>__OIDC_CAEP_EVENTS=session-revoked`。Provider 在自己的 calculate Hook 发布
`ANAS_IAM_BINDING__<APP>__OIDC_CAEP_EVENTS` 支持集合；Runner 校验交集、backchannel URI 和
subject-wide (`OIDC_LOGOUT_SESSION_REQUIRED=false`) 语义，未知值、错协议或未支持 Provider 拒绝。
通知以 `sub` 标识主体，因此请求 CAEP 的 Consumer 必须在 `ATTRIBUTES` 中声明
`sub:<SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE>:1`；LLNG 缺少该声明时拒绝渲染。这是 ANAS 注册约定，不是
CAEP 规范条款。
当前固定 LLNG/Immich 实现采用 [CAEP session-revoked](https://openid.net/specs/openid-caep-1_0.html)
事件成员及原有签名 backchannel 投递，普通 logout 不携带该成员；没有声明完整 SSF/CAEP 部署。
应用应按原事件时间和已验证身份定位旧凭据，持久重试不得扩大到恢复准入后的新凭据。

### OIDC 实现边界

- Module 发起登出必须通过 discovery 的 `end_session_endpoint`，使用标准
  `id_token_hint`/`client_id`、已登记的 `post_logout_redirect_uri` 和随机 `state`；应用会话
  必须在离开应用前失效。
- IAM 发起登出优先声明 back-channel。Endpoint 必须验证 Logout Token 的签名、算法、
  `iss`、`aud`、`events`、时间、`jti` 防重放和 `sid`/`sub`，并只撤销目标应用会话。
- 只支持 front-channel 时必须明确浏览器、iframe、SameSite/CSP 限制，并标注不支持管理员
  无浏览器后台撤销。
- 上游固定版本没有标准通知 endpoint 时，Module 必须省略 `OIDC_LOGOUT_*`，明确记录“仅
  本地登出”或“只支持应用发起登出”，不得自建一个不符合标准的猜测路径。

### SAML 实现边界

- SP 发起登出必须使用 IAM binding/metadata 发布的 SLO URL，保存并使用登录时的 `NameID`、
  format 和 `SessionIndex`，验证签名、Destination、Issuer、`InResponseTo`、状态和时效。
- IdP 发起登出只有在固定应用版本正式暴露 SLS 时才能声明。Redirect SLS 只保证浏览器参与
  的双向登出；管理员无浏览器撤销必须有正式 POST/back-channel 支持和独立真实 E2E。
- Provider 不发布可选 `SAML_SLO_URL` 时，Module 必须清除旧值并执行本地登出，不能继续
  调用历史 endpoint。

### 发布门禁

双向登出是 `Provider × 协议 × Module` 的组合能力，不是看到 discovery/metadata 或配置字段
就算完成。Module 单元测试必须覆盖字段发布、协议切换、缺项和非法值；真实容器 E2E 必须
保存登出前应用 Cookie，并分别验证应用发起、IAM 发起和声称支持时的管理员无浏览器撤销。
只检查 302、退出页或 token TTL 不算通过。

经 `oauth2-proxy`/ForwardAuth 间接接入的 Module 必须分别说明 IAM 会话、网关 Cookie 和后端
应用会话的失效范围；网关支持退出不自动证明后端应用支持双向登出。

进入 `release` 前必须逐条完成：

1. 按固定上游版本盘点全部标准 logout 机制并声明真实能力。不支持的方向明确留空；上游支持但
   尚未接入的，记录原因、风险和后续接入条件——留空和「上游没有」是两回事。
2. Hook/Runner 测试证明通用字段发布、协议切换、缺项和非法值处理正确。
3. 每个声称支持的方向完成真实会话 E2E。OIDC 声称后台撤销时必须覆盖「管理员无浏览器删除
   session」；SAML Redirect binding 必须明确写出它不覆盖该场景。
4. README 中英文记录登出入口、两个方向、method/binding、后台撤销能力和限制。
5. 技术文档中英文记录会话标识、数据流、签名验证、重放保护、失败降级、实现文件和测试入口。
6. 在[Module IAM / OIDC 支持清单](/reference/module-iam-support)中更新状态。

验收证据按 `Provider × 协议 × Module` 逐组合记录六列：版本（Provider／应用／插件／Module
revision）、环境、自动化入口、会话断言、限制、结果。「配置成功」不能代替会话结果。

## 管理界面与本地管理员账号

每个有管理界面的 Module 都必须先判断实际登录拓扑，再决定是否声明
`management.local_accounts`。判断的是上游应用真实能力，不是希望它具备的能力：

| 应用能力 | Module 要求 |
| --- | --- |
| 已接入 IAM；可以设置本地管理员；存在跳过 IAM、直接用本地账号登录的入口 | 必须实现托管本地管理员，通常声明为 `break_glass` |
| 已接入 IAM；不能创建/设置本地管理员，或所有入口都无法绕过 IAM | 不声明本地管理员；在 Module README 明确说明缺失的是哪项能力，以及 IAM 故障时的真实恢复方式或“无应用内恢复入口” |
| 未接入 IAM；管理界面使用应用自身的用户名密码 | 必须实现托管本地管理员，通常声明为 `primary` |
| 未接入 IAM；应用没有用户数据库或没有人机管理登录 | 不声明本地管理员；在 README 说明管理界面如何受保护，或说明该 Module 没有管理登录 |

不能因为应用带有 `admin` 字段就声明本地管理员。数据库 root、LDAP bind、API token、
`svc_*` 和容器内部服务凭据都属于服务身份或 Resource Secret，不进入本契约。也不能为没有
真实直登入口、密码更新 API/CLI 或验证路径的应用伪造 `break_glass`、`apply` 或 `rotate`
能力。

实现本地管理员的 Manifest 示例：

```yaml
management:
  surfaces:
    - id: web
      uri_from: EXAMPLE_DOMAIN_FULL
      authentication:
        primary: iam
    - id: local_recovery
      uri_from: EXAMPLE_BREAK_GLASS_URL
      authentication:
        primary: local
  local_accounts:
    - id: break_glass
      purpose: break_glass
      credential:
        policy: generated_per_module
        container_format: plaintext_on_bootstrap
      lifecycle:
        apply: apply-example-break-glass
        rotate: rotate-example-break-glass
```

契约规则：

1. `id` 是 CLI 中的 `ACCOUNT`，是稳定的逻辑账号 ID，不是用户名。允许的用途为
   `primary`、`break_glass`、`embedded_guard`。CLI 省略 `ACCOUNT` 时按 `primary`、唯一账号、
   歧义错误的顺序解析。
2. 用户名不可由用户配置。上游固定账号由 Module 声明 `fixed_username`；否则 Runner 使用
   固定的 ANAS 默认模板 `admin_{module}`。用户名首次物化后锁定，不提供 rename 命令。
3. 密码只能由版本化 `.anas/secrets.yml`（0600）持久化，以稳定 key 和
   owner/kind/provenance 区分来源。外部导入 YAML 可提供一次性 bootstrap 值，成功导入后
   workspace config 必须移除；Module 不得从 argv、workspace YAML、`.env` 或长期容器环境
   接受托管明文。bootstrap-only 上游使用 0600 runtime Secret 文件；能使用 hash 的上游只
   发布 hash。DNS API token 等普通部署 Secret 不属于 lifecycle-managed，继续留在受管配置。
4. `apply` 必须把当前托管 Secret 写入或核对应用内部状态，并验证账号确实可登录；仅设置
   容器环境变量不算完成。`rotate` 接收候选 Secret，更新应用、验证候选值，成功后才允许
   Runner 提交 Secret。失败必须恢复旧应用凭据；无法可靠回滚时不得声明 rotate。
5. IAM Module 的 `break_glass` 必须给出不经过 IAM 的真实入口，例如上游 direct-login URL；
   普通 IAM 登录页不能冒充恢复入口。
6. Module README 必须有“管理员访问”小节，列出 IAM 状态、本地账号支持状态、账号 ID、
   purpose、物理用户名及其来源、直登/恢复入口、apply/rotate 实现及限制。只要存在应急账号，
   必须写出可操作的登录地址（完整 URL，或明确的 `<DOMAIN_FULL>` 加固定 path）、实际用户名，
   以及通过 `anas admin local credential <module> <account-id> -w <workspace>` 获取密码的命令；
   不得把密码值写进文档。没有本地账号也必须写明原因和 IAM 故障时的真实恢复路径，不能靠
   Manifest 缺字段让操作者猜测。
7. 测试至少覆盖：Manifest 非法声明、明文不进入 deployment env/lock/manifest、CLI 查询
   显式敏感、apply 真实更新、rotate 成功、验证失败回滚、直登入口；声明为稳定支持前必须
   在真实容器上验证旧密码失效和新密码成功。

当前状态必须显式记录：Traefik 声明模板
用户名的 `primary`，有真实 apply/rotate handler；MeshCentral 当前强制 OIDC-only，
并在中心认证器拒绝本地和 LDAP 密码认证，因此没有同 domain 的 `break_glass` 绕过入口。
LAM 主登录使用目录账号并限制为已启用的 Samba `Admins` 组成员；每位用户使用自己的
`sAMAccountName` 和目录密码。其 Module 私有密码只保护无用户名的配置/profile 编辑器。
`Admins` 只控制能否进入 LAM，实际目录读写能力仍由 Samba AD ACL 和高权限组决定。
Collabora 使用自己的 Module 参数并在省略密码时生成独立 Secret，但尚无可验证回滚的
热轮换 handler，因此不声明托管账号；LLNG 当前只使用 AD/目录管理员组，删除
无人消费的 `LLNG_PASSWORD` 后也不伪造 `break_glass`。CLI 必须明确报不支持。

共享的 `global.default_service_root_password` 已删除。每个账号或服务身份必须使用所属
Module 的参数或独立生成 Secret。若以后提供批量轮换，应由 Runner 对每个账号分别执行其
handler 并报告逐账号结果，不能重新引入共享密码。

## 关系数据库选型与接入

Module 主要支持 PostgreSQL。上游固定版本支持 PostgreSQL 时，使用 `postgres`，不因为同时支持 MySQL、镜像默认值或部署方便而新增 MariaDB 分支。只有上游明确不支持 PostgreSQL 的 Module 才使用 MySQL/MariaDB；应在技术文档记录固定版本的官方支持说明与例外原因。ANAS 对外使用 `mariadb` interface，上游的 `mysql` 名称只在 Module 内部转换。

数据库 Consumer 通过 `relational_database` Contract 接入，不写死对具体 Provider Module 的硬依赖，不读取 Provider 管理员凭据。PostgreSQL Consumer 的最小结构如下：

```yaml
dependencies:
  contracts:
    - name: relational_database
      version: ">=1.0.0 <2.0.0"
      selected_by: db_type
      interfaces: [postgres]
      default: postgres
resources:
  requires:
    - id: primary_database
      contract: relational_database
      binding: db_type
      spec_from:
        name: db_name
      spec:
        principal: example_app
        credential:
          policy: generated
        deletion_policy: retain
config:
  defaults:
    db_type: auto
    db_name: example_app
  types:
    db_type:
      enum: [auto, postgres]
  changes:
    db_type:
      effect: data_migrate
      apply: migrate-example-app-database
    db_name:
      effect: data_migrate
      apply: migrate-example-app-database
```

实现必须遵守以下边界：

1. `auto` 只能在 Module 声明的 interface 中解析；只声明 PostgreSQL 时不得回落到 MariaDB。例外 Module 只声明实际验证的 `mariadb`，不声明未经验证的 PostgreSQL 支持。
2. Runner 解析完成后发布 `<PREFIX>_DB_TYPE`、`_DB_HOST`、`_DB_PORT`、`_DB_NAME`、`_DB_USERNAME`、`_DB_PASSWORD`、`_NETWORK_DB`。Hook 只消费这些 Consumer 私有值，不读取 `POSTGRES_PASSWORD`、`MARIADB_PASSWORD` 或 `MYSQL_ROOT_PASSWORD`。
3. Compose 通过 `*_NETWORK_DB` 加入所选 Provider 的 external network。不得同时连接两个数据库网络，也不得用 Compose `depends_on` 跨 Project 模拟资源依赖。
4. 镜像只需包含实际支持引擎的客户端/驱动。上游专有的 `POSTGRES_*` 或 `MYSQL_*` 配置由 Module 内部映射，不构成跨 Module 契约。
5. 初始化 SQL 必须可重复执行。数据库和专属用户由 Provider `ensure` 创建；应用入口点只负责自身 schema，不应创建全局用户或授予管理员权限。
6. Hook、render/Compose 与真实容器验收覆盖所声明的引擎、专属凭据、网络映射、空库初始化、重启和重复 apply。单一 PostgreSQL Module 不承担未声明的 MariaDB 验收矩阵。

已有双引擎 Module 收敛时必须单独记录兼容范围、旧配置拒绝或显式迁移路径及数据保留。更改默认值不能自动搬迁、改绑或删除既有数据库；保留兼容分支期间仍须验证该分支。不得以本指南更新替代已有需求的明确调整。

## 升级与兼容

新增 Module 时应让初始化、迁移和 reconcile 幂等：全新安装、重复 `apply`、重启和中断重试应收敛到同一状态。上游入口或声明式配置能完成适配时，不增加自有升级脚本；必须使用脚本时，脚本应检查实际状态、可重复执行，并明确适用版本和删除条件。

后续 release 可以停止兼容适配前的来源版本并删除旧脚本，优先与上游 major 版本升级合并。删除时必须在同一 release 提高 `upgrade.from` 下界；若新版本还改写了旧版本不能读取的磁盘数据，同时在 `upgrade.data_breaking` 标出断代版本。两者的判断和测试按 [Module 上游升级 SOP](/developer/module-upgrade-sop)执行。

### 参数在控制台中的展示

控制台设置页的参数名称、说明和排布写在 `modules/<name>/presentation.yml`，随 Module 包发布；
它只影响显示，参数类型、约束和校验仍以 `module.yml` 为准。每个参数一项：

```yaml
module:                     # Module 自身在控制台的名称与一句话简介，八种语言
  title: {zh-CN: …, zh-TW: …, en: …, ja: …, ko: …, fr: …, de: …, es: …}
  summary: {zh-CN: …, zh-TW: …, en: …, ja: …, ko: …, fr: …, de: …, es: …}
parameters:
  memory_limit:
    group: resources        # access identity storage features resources schedule logging localization credentials integration other
    format: size            # 可选：list size duration url port pair，或 module.yml 已有的校验格式
    units: [M, G]           # 仅 size（B K M G T）和 duration（seconds minutes hours days）
    advanced: true          # 可选：默认折叠
    label: {zh-CN: …, zh-TW: …, en: …, ja: …, ko: …, fr: …, de: …, es: …}
    help: {zh-CN: …, zh-TW: …, en: …, ja: …, ko: …, fr: …, de: …, es: …}
    values:                 # 可选：enum 各取值的显示名，例如 url → “查询外部网址”
      url: {zh-CN: …, en: …}
```

未知键、词表外的分组或格式、未声明的参数、非界面语言和空文本都会使 Module 加载失败。内置 Module
的每个参数都必须有 `group`，`label` 与 `help` 八种语言齐全（`TestBuiltinParametersHaveCompletePresentation`）；
第三方 Module 可以缺省，缺少的语言按应用目录相同规则回退。`help` 写参数做什么，`config.changes.*.description`
继续写修改带来的影响。部署自身的全局参数写在 `internal/runner/globals.presentation.yml`。
控制台用 `values` 显示 enum 选项；没有译文时显示存储值。名为 `dns_provider` 的参数在 DNS 引擎 Module
（lego、ddns_go、ddns_updater）中不用写 `values`：控制台按 `internal/dns/providers.yml` 列出该引擎支持的服务商名称。

内置 Module 必须提供完整的 `module` 名称与简介（同一测试检查）。选择页卡片的图标先取门户全站图标主题中该 Module
应用的图片（与门户一致），没有时再用 Module 包里的 `assets/icon.svg`（优先）或 `assets/icon.png` 是首次部署选择页卡片上的图标，不超过 1 MiB；
没有图标时卡片显示名称首字母。

`units` 按 1024 进位。`int` 参数以 `units` 第一项为存储单位，控制台把用户选的单位换算回它，例如
`max_original_bytes` 写 `[B, M, G]`，选「20 MB」保存为 `20971520`；内置 `int` 的 size/duration 参数必须声明
`units`（`TestBuiltinIntSizesAndDurationsDeclareStoredUnit`）。`string` 参数保存为数字加单位字母，例如 `512M`。
`json_object` 只用于值为 JSON 对象的参数，控制台按键值行编辑；JSON 数组不要声明展示格式。值无法用对应控件
表示时，控制台退回原文编辑。

## 文档、时区与语言

每个 Module 必须维护 `README.md` 和与当前 `module.yml` 版本一致的 `localization.yml`。支持语言必须从当前固定版本的源码、官方文档或精确镜像中取证，并以规范 BCP 47 记录；浏览器协商、部署默认、固定语言和无 UI 必须明确区分。

字段、fallback 策略和生成命令见 [Module 文档规范](/developer/module-documentation)。每次升级上游版本必须执行 [Module 上游升级 SOP](/developer/module-upgrade-sop)。

## 结构化资源参数

`spec_from` 的标量简写继续将参数作为文本传递。使用
`{parameter: image, projection: singleton}` 把 JSON 对象转为单元素数组；`projection: values`
按键排序后取映射值（compute 同时保留键→摘要关联）；`projection: value` 传递解码后的 JSON。
结构化配置声明为 string 与 `constraints: {format: json_object}`；
`modules.<module>.config.<parameter>` 下的 YAML 对象和 JSON 对象字符串归一成同一环境值，
在变更影响分析中保持一个参数身份。未知投影、无效 JSON 和空来源值在资源供给前失败。

## 应用入口与目录消费者

Module 在 module.yml 的 applications 发布人员入口，独立于 IAM client 注册。声明双语文案（内置条目的
display_name 与 summary 须补齐 zh-CN、zh-TW、en、ja、ko、fr、de、es 八种语言）、
kind: user/admin、第一项为主分类的 categories、url 或自身 url_from，以及明确的 access/visibility。
没有人员 UI 的 Module 用 applications_not_published 说明原因。已有执行点使用 visibility.mode: access，
本地 URL 使用 subjects，管理条目必须只解析到 platform_admin。条件 UI 的 enabled_by 引用已声明 bool。
原生权限的 groups_from 必须经过环境读取声明。PNG 源图保存在 Module 内，Runner 生成缺少尺寸，
不导出源文件系统路径或 IAM 凭据。

IAM 消费者声明 application_catalog.consumes: true、limitations，以及固定的私有只读
/run/anas/application-catalog 挂载和单独的公网 assets 挂载。render Hook 读取临时的
ANAS_APP_CATALOG_FILE 并投射到已有原生 IAM 对象。源目录仍是事实来源，独立 user_portal 复用相同私有目录制品，按当前 IAM/AD 权限保护 API 和图标。
细节见[目录设计](/architecture/app-catalog-design)。

### 门户后台凭据

新增 Module、新增管理入口，或调整既有本地后台认证时，**凡提供未接入 IAM、使用 ANAS
可管理用户名和密码的后台，必须接入门户凭据获取与复制**，不能只发布登录链接。
适用的内置 `kind: admin`、`access.mode: local` 条目必须显式声明 `credentials`：使用
`local_account: primary` 引用本 Module 已声明、管理入口相同的本地账号，或使用
`username_from` / `password_from` 引用本 Module 环境前缀内的两个不同变量。
两种来源互斥，不允许 IAM、外部或用户条目声明。Runner 在 deployment manifest 冻结引用，
应用目录和卡片仅发布 `credentials_available`，不包含来源键、密码或服务令牌。

anasd 只读取当前运行部署的已声明入口：本地账号从现有 Secret Store 获取当前值，环境来源
从当前部署 `.env` 读取已应用值。新增入口还需宿主 `service_api.clients[].grants` 明确授权；
单独修改目录不能扩大服务授权。门户逐次检查当前管理员权限，并复用 5 分钟本人认证。
接口和部署接线见[服务 API](/architecture/service-api)。

这项义务不要求每个 Module 自建令牌或密码接口；Module 负责声明正确来源，复用门户和
anasd 的共同实现。后台凭据必须由本 Module 拥有，来源对应同一个真实登录入口。
优先采用已声明的托管本地账号；现有应用确实使用配置型管理员账号时，可引用当前部署的
用户名/密码环境变量。禁止为了接入而复制完整 Secret Store、持久保存第二份后台密码，
或将密码放入目录、URL、日志、偏好和文档。

无独立用户名/密码的 IAM/ForwardAuth 后台不适用；目录用户登录、单独配置口令、数据库
root 或 IAM 应急恢复账号不能冒充普通后台凭据。确实不适用的 Module 必须在中英文
README 和技术说明写明实际认证方式及原因，不得用 `access.mode: local` 推断可复制性。
此规则面向后续接入，不表示尚未登记的既有入口已经支持。

接入验收必须覆盖：当前管理员可获取并分别复制用户名/密码；普通用户、撤权、不可见或
禁用条目拒绝；复用现有 5 分钟本人认证，过期验证本人密码；轮换/重新部署后读取当前值；
服务未就绪安全失败，令牌恢复后自动可用；审计不含秘密，关闭弹框后清除页面结果。
真实部署还须以返回的凭据验证对应后台登录。宿主授权由部署者明确登记应用 ID，Module
声明或工作区恢复不得自行增加授权。证据和未完成项写入所属 Module 的配套实施计划。


### 分组介绍与共享清单

在所属 Module 的 `identity.groups` 列表声明 `id`、`name`（或 `name_from` / `names_from`）、`parent_dn_from`、`managed`、`category`、`order`、`risk`、`display_name` 和 `description`。英文必填，简体中文可选；`risk` 为 normal/resource/domain，只描述风险，不能决定目录授权。动态能力列表须声明 `select_prefix: <module>_`、`name_prefix: CAP_`，文本可用 `{name}`。`when` 引用已解析布尔开关；系统组仅由所选目录 Provider 声明 `sid` 或 `domain_rid`，不由清单创建。不要复制已有 `identity.application_group` 的 APP_ 名单。

需要读取的 Compose Module 声明 `identity.group_catalog: true` 并挂载 `${ANAS_IDENTITY_GROUPS_DIR}:/run/anas/identity-groups:ro`；禁止可写或 Web 公开目录。路径和摘要由 Core 设置。部署制品位置为 `.anas/deployments/<id>/shared/identity-groups/catalog.json`，可供多个 Module 读取，禁止消费者另写同步副本。成员关系和实际权限始终从 AD 获取。

### 新 Module 必须提供应用图标

凡有人员网页入口或注册IAM登录应用的Module，都必须在 `assets/` 保存专属至少512×512的PNG，并在 `applications[].icons.source` 声明，不能使用通用占位图。优先使用官方高清PNG或矢量；缺失时按原标志重绘。保留原件、出处、摘要及 `icon-source.json`，重绘须注明生成方式。Runner从原图生成16/32/48/64/128/256/512七档圆角PNG，原件保持不变；IAM 登录门户使用512px，避免放大低分辨率图片。

不需要目录卡片的IAM客户端仍须提供隐藏品牌声明（如 `user_portal` 的 `hidden: true`、`access.mode: iam`、`visibility.mode: authenticated`）。该声明只补齐原生登录logo，不生成可见自链；无准入组的IAM品牌不得通过override取消隐藏。有准入组的应用仍用既有access过滤。没有任何人员入口的纯后端Module才使用 `applications_not_published` 写明原因。
新增入口时同时更新两套内置主题和来源记录，运行 `node scripts/application-themes.mjs --render` / `--check`，并验证原生IAM应用列表、登录及再次验证logo。主题来源与导入边界见[主题指南](/guide/application-themes)。

公开多个 Web 名称的 Module 可声明 `features.domain: true` 和 `features.additional_domains: [<本模块的附加_DOMAIN键>]`。列表最多八项，只能引用本 Module 自己的非敏感 `*_DOMAIN` 主机名键，不能引用其他 Module、URL、端口或秘密。Root 在 calculate 后核验并以相同 Module owner 追加至既有 DOMAINS 协议；附加名称同样保留给该 Module，不能与计算租约发布范围重叠。未声明此特性的旧 Module 保持单域行为。

## 已登记的 Compose 按需实例

状态：内部候选，已完成本机契约及隔离Docker/Core/hostd按需启动子集，正式服务安装与完整产品验收待执行。普通 Module 无此声明时行为不变。

在 `identity.application_group: true` 下声明 `identity.require_application_group: true` 可强制要求应用组成员身份。每用户模板自动启用此规则。`ALLOW_GROUPS` 依次注册 `APP_<模块名>`、`APP_all` 和 `SAMBA_DC_ADMIN_GROUP_NAME` 指定的平台管理员组（默认 `Admins`），任一组均可授予本人实例使用权。关闭全局过滤本身不授予使用权。

可选的 `runtime.user_instance.files` 列表逐项冻结 `scope`、`purpose`、`access` 和容器内 `target`，须绑定通过 `compose_exec` 实现 `inspect_identity`、`ensure` 和 `inspect` 的 `file_access.local_posix` 提供方。Core 填入已核验的用户身份和生成的服务名。目标路径不得相互覆盖或与私有、系统挂载重叠。删除策略固定为保留。

新开通的停止实例只能按 Core 返回的绑定调用 `Lifecycle.RegisterProvisioned`。注册本身不授权转发，每次请求仍须调用 `Acquire`。

每用户实例可在 `runtime.user_instance` 内声明固定模板，或通过 `runtime.user_instance_file` 指定 Hook 在渲染阶段生成的 JSON 文件。两者互斥。后者最多 64 KiB，支持带准备服务的令牌认证 Unix 套接字引擎，或使用独立私网端口和应用自带 OIDC 的仪表盘。Core 在 apply 时校验并将模板写进部署清单。首次访问只读取当前清单，不再调用 Hook。开通人数已满时，服务接口返回 HTTP 409 和 `instance_enrollment_limit`，客户端返回 `userinstance.ErrEnrollmentLimit`。它要求 Compose 和 `identity.application_group: true`，与固定的 `instances_file`、`private_files_file`、`file_access_file` 和 `limits_file` 互斥。声明网关服务 `controller`、模板服务 `service`、镜像 `image`、可选命令 `command`、容器内状态路径 `state_target`、`socket` 或 `port`、`health_path`、`auth`、`default_policy`、`policies`、`memory_bytes`、`cpu_millis`、正整数开通人数上限 `max_users` 及 `revoke_seconds`。策略为 `idle`、`background` 或 `always`。模板不接收宿主挂载或特权选项。含此声明的部署使用 `anas.deployment/v7`。

应用自带 OIDC 的仪表盘须绑定提供 `inspect_application` 操作的 Samba 服务。每个 Module 使用一个客户端，分别登记网关和应用回调。应用在验证签名后还须核对 `sub` 与实例所有者。网关只为当前会话保存应用 Cookie，从任一层退出后都要清除。空的个人策略沿用部署模板的默认值。恢复授权后，应先完成新的 IAM 登录并由本人确认恢复，再访问原实例。

渲染每用户模块时，Core 提供 `ANAS_MODULE_SHARED_RUNTIME_STATE_PATH`。网关只读挂载其下的 `communications` 目录以连接本模块实例的套接字。共享运行目录不会随数据备份恢复。文件准备服务须使用模板指定的镜像，并声明 `pull_policy: never`。发布时应先准备好镜像。首次开通时 Core 只使用本地镜像。

应用目录为声明每用户实例的 Module 主用户应用生成 `instance_console_url`。应用名必须与 Module 同名，入口必须使用 HTTPS。门户在原应用详情中显示同源的 `/_anas/instance` 链接。外部目录条目和其他入口不生成此字段。

Core 在工作区登记表保存运行策略、手动停止和管理员禁用状态。网关只允许当前用户修改本人策略。手动停止后，常驻策略也要等本人再次访问或启动。网关启动时先向 Core 查询策略并核验授权。管理控制台的 Module 页面可展开“每用户实例”，查看永久身份、权限、运行状态、运行策略、最近活动和内存。最近活动按唤醒请求及运行中每分钟至多一次的认证请求记录。无法核验时显示未知。管理员可停止、禁用或重新启用已就绪的实例，操作都保留数据。尚未开通完成的记录也可禁用或重新启用，禁用期间不重试。实例停止后，管理员可限定该实例只使用应用默认策略，原有自选策略随之清除。解除限制后用户可重新选择。

删除请求须带上部署、记录版本及与实例编号相同的 `confirm_instance`。Core 先持久写入 `deleting`，再核对容器身份、配置摘要和停止状态。失败后只能重新确认删除。网关发现令牌文件消失时，必须获得 Core 返回的新编号及对应的授权回执才能更换路由。

Core 按冻结模板、登记人员和编号重建文件请求。生成服务配置时先核对提供方根目录和控制器 UID，再写入已核验的 UID、GID、附加组与挂载读写权限。采用令牌认证时，每实例独立随机凭据位于 `data/.user-instances/<module>/tokens`，网关只读挂载该目录。Gopeed 还单独只读挂载登记文件用于启动时核对已就绪实例，运行期间只按 Core 返回的编号添加实例。不得挂载整个实例数据目录。

附加组变化后，旧文件回执不能用于启动。再次开通时，若所有文件授权仅有附加组变化、当前目录身份仍获准且实例已停止，Core 重新准备授权和容器，复用原编号、令牌及数据。属主、身份映射、目录或权限不一致时拒绝按此路径更新。

`guard.config_json` 是不含令牌的 JSON 对象字符串，最多 32 KiB。Core 拒绝重复字段和预填的 `guard.token_field`，开通时仅在对象顶层加入该字段并通过标准输入交付 `config.json`。可选的 `overrides` 按永久身份覆盖文件用途、配置、CPU、内存、进程和配额，不能更换镜像或入口。

采用令牌认证和 Unix 套接字的引擎可声明 `runtime.user_instance.guard`，冻结准备服务 `preparation_service`、个人可写目录目标 `file_target`、最低剩余字节数 `min_free_bytes` 和进程上限 `pids_limit`。后两项必须为正。状态路径固定为 `/state`。套接字目录必须在 `/run` 下且不得与 `/run/anas` 重叠。模板不允许覆盖启动命令。准备服务使用引擎镜像，禁用网络，入口固定为 `/file-access-prepare`。

apply 初始化登记表、令牌目录和套接字目录。网关启动时排除一次性准备服务，并保留其他 Compose 文件中定义的动态实例。Core 通过标准输入交付私有配置。准备完成后复核 root 持有的授权记录和提供方当前结果，再创建停止状态的容器。重复创建须核对 Compose 配置摘要、部署目录和不可变容器 ID。网关通过套接字访问，独立网桥只接入引擎。hostd 根据已就绪登记核对冻结服务、镜像、挂载、进程身份、资源上限和网络。未就绪或核验期间登记变化时拒绝放行。动态实例控制使用已核验的容器 ID。启动要求令牌一致且提供方当前授权有效。令牌丢失后，停止流程仍可定位原实例。Gopeed 网关已接入首次开通。

跨部署发布时，Core 比较每位用户实际生效的模板、依赖和文件授权，并核对现有容器使用的镜像 ID 与本地目标镜像 ID。标签相同但镜像 ID 不同的容器不能复用。冻结清单的 `instance_origins` 逐实例指定可继续使用的授权来源。只有当前部署的服务凭据可发起控制请求。Core 仍须复查提供方权限，hostd 按登记的容器 ID、创建目录和配置摘要核验引擎。用户配置变化时，应先停止受影响的实例。发布不会替用户停止下载。新授权开通时，Core 只移除已核验、已停机且需要重建的容器，保留挂载目录、编号和令牌。中断后下次访问继续核验和创建。备份恢复清除容器来源，重新核验后才允许启动。

已授权的 `POST /api/v1/service/workspaces/{ws}/applications/{application}/instances/provision` 使用 120 秒开通期限和 130 秒响应写入期限，保留时间用于授权复核和审计。调用方提前取消或更短的上下文期限仍然有效。若响应丢失，下次访问按同一身份核对已登记的阶段和实例编号。

冻结时，`controller` 必须存在于渲染后的 Compose 服务中，`service` 不得作为普通服务随部署启动。开通接口契约只接收已验证的 `anchor`，未绑定开通处理函数时不注册路由。登记保存在工作区 `data/.user-instances/<module>/registry.json`。Linux 上，root 运行的 anasd 持有工作区锁，通过已核验的目录描述符让工作区属主子进程读写登记文件。子进程不继承服务环境或附加组。

Compose Module 可声明 `runtime.instances_file: managed-instances.json`。文件由源码或现有 `render_env.files` 产生；路径须为 Module 内规范相对路径，不能是符号链接或越出 Module。Core 在管理员 apply 时读取最多 64 KiB 的严格 JSON，将映射冻结到 deployment 的 `managed_instances`，以后不读可变 Module 源来认领实例。启用该能力的部署使用 `anas.deployment/v2`，旧执行器会拒绝加载，避免忽略按需语义后启动全部实例；同时声明私有文件时使用 v3；未声明者继续使用 v1，当前读取器支持 v1/v2/v3/v4/v5。

```json
{"schema":"anas.managed-instances/v1","controller_service":"gateway","instances":{"opaque_a":"worker_a"}}
```

实例编号不承载用户名或人员 anchor；Module 负责持久人员绑定，Core 只认识不透明编号与精确 Compose 服务。controller 和实例必须存在且互不重复；按需实例不能配置自动 restart、deploy 覆盖或多副本。受管 Compose 文件不接受 extends/merge/include；普通服务不能通过 depends_on、links、volumes_from 或 service namespace 依赖按需实例，防止常驻启动隐式拉起全部用户。

管理员启动先对按需服务执行 Compose create（不启动），再只对普通服务执行 up。服务请求对既有实例仅执行 start/stop，不允许 create/up/remove 或任意 exec，不接受 Docker ID、镜像、宿主路径、命令或新登记。当前文件绑定的只读复核可调用平台已冻结的 Provider inspect，不向服务请求开放命令选择。实例配置变化可能在管理员 create 阶段重建对应对象，持久数据归属和升级前置校验仍由 Module 承担。备份后的普通恢复只启动控制服务，由消费者在复核授权后恢复需要后台工作的实例；不能把所有停止实例都当成应恢复用户。

服务入口为 `POST /api/v1/service/workspaces/{ws}/applications/{application}/instances/{instance}/actions/{action}`，仅 full 状态、direct TLS 与服务 token；精确授权为 `runtime.instances.control`、workspace 和 Module resource，管理员配置的现有服务凭据交付机制保持唯一来源。动作仅 inspect/start/stop；body 含 deployment_id、用于审计关联的 request_id 和 1—300 秒 timeout_seconds。start/stop 还须提交 inspect 返回的 expected_generation；容器重建或新一轮启动会改变 generation，旧停止请求被拒绝。request_id 不是持久幂等承诺。

每次操作检查当前冻结部署、制品摘要、Compose endpoint/项目/workspace 归属、唯一服务容器和配置 hash，写前后重新核对服务 grant 并审计。不确定结果返回失败，消费者须保留运行名额并重新 inspect；不能假定超时代表进程已退出。维护、事务或恢复未完成时拒绝请求，不在服务凭据权限下自动恢复其他 Module。start 还要求该 Module 的 controller 正在运行，避免越过显式 Module 停止。后端健康由返回的 state/health 分别表示，running 不等于下载器就绪。

一旦尝试start，随后命令返回不明、观测不一致、grant失效或审计失败时，Core在释放生命周期锁之前以原始已核验容器ID执行有限停止，并再次读取同ID的PID及状态。不得依赖已改变的Compose配置重新选择目标，也不将stop返回成功当作进程已退出。无法确认则返回outcome_unknown；文件与其他容器不受补偿影响。读取Docker可选Health字段使用安全索引，缺失仅表示none。

此通用入口不实现用户准入、配额、限速、后台任务识别或下载进度恢复，也不扩大宿主特权动作范围。详见 [OpenAPI](https://github.com/anas-project/ANAS/blob/master/api/openapi.yaml)；Compose [create](https://docs.docker.com/reference/cli/docker/compose/create/) 与 [start](https://docs.docker.com/reference/cli/docker/compose/start/) 是不同操作。

## 统一 userdata 文件访问声明

当前为已实现候选，不能把源码注册等同完整安装验收。Compose Module 可声明 `runtime.file_access_file: file-access.json`，与 `private_files_file` 互斥，采用 `anas.file-access-declaration/v1` 严格 JSON。每个已登记实例只提交 `id`、`service`、`ipc_targets` 和资源 `id/spec`；Spec 使用稳定主体、用途、访问方式与容器目标，不接收 UID、宿主 source、命令或凭据。Core 将声明与受管实例、Provider、准确 Resource 集合冻结到 `anas.deployment/v5`；旧版本不能忽略新字段后启动。

Provider 就绪后，Core 先确认引擎停止，调用受信 ensure，准备平台推导的 state/config/IPC，最后生成真实 UID/GID/附加组及准确 bind 的运行 override。一次性准备服务固定入口 `/file-access-prepare`，无网络、无 DATA_PATH 全树/用户根/Docker socket；只接受 `/state`、`/config`、`/ipc` 三个准确对象。应用入口先执行 `/file-access-guard`，根只读、no-new-privileges、cap_drop ALL，禁用镜像健康检查，不能通过 includes/继承/其他挂载绕过。

Hook 的 runtime_restore 以私有 `RuntimeFiles` 提供 `applications/<instance>/<config-file>`，不自行创建或 chown 引擎状态。root-owned 配置和运行 receipt 只给本人引擎、控制面精确读取权限；状态归引擎，IPC 使用精确 ACL 并允许仅重建瞬时目录。应用在 bind 已建立后验证实际进程和目录对象，再执行负载；prepared 单独不构成运行放行。

当前 Samba Provider 和 Gopeed Hook 已有接线及独立 Linux 内核子集证据，但共享 scope、实际 AD/SMB/Compose 组合、完整事件撤权及恢复尚未验收；Gopeed 独立宿主资源门禁仍待适配。详见 [file_access Contract](/reference/module-contracts/file_access) 和[技术说明](/reference/module-contracts/file_access-technical)。不自动认领已有 Home，不转换目录或将正数硬配额降为零。

## 用户私有文件冻结声明

状态：保留的独立私有区候选，Gopeed 已改为上节 file_access 声明；这里不是它当前接线的授权来源。真实 Docker、完整备份恢复和硬配额仍按原计划验收。

Compose Module 可声明 `runtime.private_files_file: private-files.json`，沿用受管相对路径与 64 KiB 严格 JSON 边界。Core 冻结到 `anas.deployment/v3` 的 `private_files`，旧执行器必须拒绝，不能忽略后启动。示例：

```json
{"schema":"anas.private-files/v1","grants":[{"owner_anchor":"11111111-1111-4111-8111-111111111111","storage_id":"0123456789abcdef0123456789abcdef","directory":"downloads","access":"write","service":"worker_a","target":"/downloads"}]}
```

平台唯一归属与 Module/用途授权记录位于 `${USER_DATA_PATH}/private/.anas/registry.json`，文件 0600、目录 0700。`internal/privatefiles.Propose` 在 render 只读复用已有归属或提出随机编号；不能把 render 变成持久目录分配。管理员 apply 先核验真实 Compose 的 source/service/target/读写关系，再持久登记、幂等准备目录；激活成功后收敛旧授权。准备中断按同一记录修复，失败补偿保留旧授权，普通 start 和服务请求只校验，不补建归属。取消开通保留所有者和文件，先停止实际消费者，不能把删除授权记录当作卸载容器。

首个支持的 Compose 形态必须显式 bind 且 `bind.create_host_path: false`；精确挂载本人 `private/<storage_id>/<directory>`，禁止私有根、其他人的目录、重叠 target、named volume/uninspectable source、include/extends/merge、volumes_from、devices、privileged 和宿主 PID。路径、权限、所有者、单链接文件、符号链接、未知现有目录或记录缺失/冲突均按拒绝处理。拥有同一执行器 UID 的受信进程仍属于信任边界；声明本身不替代容器/网络、账号准入或硬配额验证。

此能力的 Hook 可使用 Core 注入的只读绑定 `ANAS_MODULE_SHARED_RUNTIME_STATE_PATH` 放置共享瞬时通信目录；路径指向 workspace 的 `.anas/runtime-state/shared/<module>`，不能覆盖、持久保存为用户文件或依赖其参与数据备份。runtime_restore 必须使用当前激活 deployment ID；保留的消费者也需刷新该投影，不能继续提交旧部署 ID。

恢复须同时恢复用户文件和归属记录，不能凭用户名、anchor 路径或同名目录重新认领。旧 Gopeed 候选曾沿用执行器 UID/GID；现有 Hook 已转向上节 Provider 身份，不能把此旧规则当作新接法。其他执行器形态不得通过放宽文件权限接入。详见[用户私有文件区](/architecture/user-private-files)。

## 受管资源限制冻结声明

状态：已确认的内部候选；实际Core/任务队列/hostd及内核限制子集已验证，正式服务安装、全部资源计量与恢复仍待验收。

`runtime.limits_file: limits.json` 使用 Module 相对路径、64 KiB 严格 JSON 并冻结到当前 v5 部署。它要求 managed instances 与 file_access 个人写用途精确匹配实例 ID、service、file_target；不再接受 private grant 双轨分支。请求不能选择设备、接口、目录或命令。示例中的正数额度只是管理员意图，当前 Provider 没有硬限能力时拒绝：

```json
{"schema":"anas.runtime-limits/v1","download_bps":8388608,"upload_bps":2097152,"min_free_bytes":1073741824,"instances":{"opaque_a":{"service":"worker_a","file_target":"/downloads","quota_bytes":10737418240,"download_bps":4194304,"upload_bps":1048576}}}
```

当前宿主动作直接读取受保护运行 receipt，与部署、Provider、主体、实际目录和容器身份/挂载逐项匹配；guard 放行前还核验真实内核进程。未完成准备或缺少网络/空间/启动证明均拒绝，没有旧 private 授权回退。正数硬限不受支持时明确报错；显式零仍检查实际后端，不修改目录或自动转换子卷。真实安装与完整网络/恢复仍须独立验收。

## Go 镜像共享构建检查

`go run ./cmd/check-shared-build` 按每个 Dockerfile 实际 COPY 的源码跨平台检查依赖；同一个本地
构建 context 内未复制的其他程序不算该镜像输入。Compose 按 context 与 Dockerfile 一起匹配，允许
同一 context 的不同镜像有不同共享输入。这是静态门禁，不能替代镜像构建。

## Mail Access Webhook 接入

状态：2026-11-02 已确认的目标接入规范，正式 Contract／订阅接口尚未完整实现。接入邮件的 Module 必须遵守 [Mail Webhook 与 Module 接入规范](/architecture/mail-access-webhooks)，不能将本文示意字段直接写作已有 manifest 能力。

Module 登记自己的接收端点、协议版本及必需／支持的通知、完整正文、订阅分页和附件／原文取件能力；登记不授权。邮件配置页使用 Provider 发布的 `configuration_url`，用户在 mail 选择接收模块、本人邮箱、过滤条件、实际模式及历史范围，模块声明不能自动开启历史读取。

配置与事件按同一可信身份域的人员 anchor 绑定本地用户，验证签名、目标和当前权限；不能按邮件地址、任意账本 ID 或当前浏览器账号分派内容。持久保存事件接收状态，按用户和稳定邮件 ID 幂等处理推送、历史、重试、重叠订阅及分页；持久接收后才确认，通知确认不能当作完整原件已保存。附件／MIME 取件、撤销、游标失效和遗漏恢复遵循该规范，并在 Module 配套计划进行真实消费验收。
