# Gopeed Module

状态、恢复访问和做种管理页跟随系统外观。做种管理需主动加载，打开管理页不会启动下载引擎。

> 最新测试：按人明确的公共Downloads授权已接入正式Hook、冻结双用途挂载和服务端目标检查。真实HTTP／普通单文件BT四种Samba分享组合、私人权限和独立公共卷低水位通过；另在同一真实Core两代发布中通过官方页面公共选择、RO任务拒绝、归属保留和双向退出，见计划§62。浏览器组合使用当前程序与原UI的明确测试派生镜像，不是完整发行镜像重建；当前源码的原Dockerfile重建尚未完成（§64）。公共多文件torrent/magnet的暂停、重启与续传功能在隔离VM通过，但该轮严格宿主基线门禁未通过，整轮不计通过（§65）。共享迁移撤权、正数硬配额与完整恢复仍另验。

状态：内部接线候选（developing）。当前代码按统一 `file_access/local_posix` 需求实现，不保留原 private 布局、同 UID 引擎或旧宿主授权的兼容分支。已有真实身份、文件及受管应用子集通过；完整发布安装及所有Provider/资源/恢复组合仍未验收，不能把限定实测当作上线证明。

Hook 只声明每人的稳定主体、Downloads 用途、服务和目标。Samba FS 解析真实 Winbind 身份并准备本人 Home/Downloads；Core 准备窄范围 state/config/IPC，再生成准确 UID/GID/附加组和挂载。引擎执行前核验内核进程与目录对象，宿主放行端再次核验当前部署、受保护 receipt、Docker 观察及真实 PID。没有旧 private grant 回退，不将控制面 UID 当成引擎 UID。

控制面与引擎使用不同 UID。配置由 root 持有并精确授予只读权限，state 仅引擎可用，socket 在瞬时目录。API socket 的创建、重建和 chmod 通过 inotify 事件重设准确控制面 ACL；异常替换使现有 guard 取消负载，不新增常驻文件服务或按秒全用户权限扫描。

文件用途遵守 [Samba FS 文件接入规范](https://github.com/anas-project/ANAS/blob/master/docs/developer/samba-fs-file-access.md)。当前 Gopeed 接个人用途及明确授权的公共Downloads；公共Provider/SMB与通用Consumer四种权限组合已有独立实测，公共HTTP／普通单文件BT的创建及协作已有明确实测，完整事件撤权和备份恢复仍待完成。正数硬配额在缺少 Provider 硬限能力时明确拒绝；显式 0 仍核对实际目录、空间与独立网络/启动保护，不自动转换 Home/Downloads、放宽权限或修改管理员额度。

严格配置、容量准入、OIDC/会话、受管实例客户端、生命周期协调、原生空闲观测和文件正文限速继续由对应包负责。宿主 veth/tc/IFB 与网络共享池归独立资源能力，基础文件接入不要求 hostd；Gopeed 配置的资源证明不可省略。应用不挂 Docker 或 hostd socket。源码与证据见[技术说明](docs/technical.md)及[实施计划](dev-docs/plans/gopeed-module.md)。

## 个人与公共下载目标

管理员可在 `modules.gopeed.config.users` 的单个人员记录中设置 `shared_downloads`：省略或 `none` 不挂公共目录；`read_only` 申请公共只读用途；`read_write` 申请公共可写用途。仍须由 Samba Provider 核验真实身份、分享级上限和 ACL，申请超权直接拒绝，不悄悄降级。该字段不是资源额度覆盖、宿主路径或匿名 Web 开关。

`/downloads` 继续作为默认个人目标和唯一个人配额目标；明确获准的公共用途挂入 `/shared-downloads`。登录用户可通过 `GET /_anas/targets` 查询本人容器侧目标与读写模式，查询不唤醒引擎。在官方创建页面的“下载目录”中可填写获准可写根，或其下最多 8 层的子目录（如 `/downloads/movies`）；只读、未知、非规范和更深的路径在任务准入前拒绝，内核挂载与原生白名单仍独立生效。

官方下载界面顶部中间有 ANAS“账户”菜单，可打开做种管理或退出登录；会话失效时页面自动转到 ANAS 登录，需要显式恢复时转到恢复页。服务未运行时先显示“正在启动”页，就绪后自动进入；容量、空间或服务问题会显示原因页。同时运行人数已满时，会先停掉一个至少 1 分钟没人使用且没有任务或做种的其他实例，腾出名额后再启动。官方设置页的主题、语言等由 ANAS 管理，修改不会保存，界面会给出提示。

公共未完成文件按相同共享策略可见，获准写入者可编辑、覆盖、改名和删除彼此的文件；不在下载后用 chmod/chown 修补权限。状态、配置和 socket 仍私有。HTTP／普通单文件 BT 四组合、个人0600/0700回归及独立公共卷低水位结果见计划§62；当前Core／浏览器联装结果在那里单独记录，不据此批量宣称发行验收完成。

## 本人的做种设置与停止

从 ANAS 应用目录打开“Gopeed 做种管理”，或访问本应用的 `/_anas/seeding`。这是独立的 ANAS 同域控制页；官方下载界面除首页加入账户菜单脚本外保持原资源。打开页面不会唤醒引擎，点击“加载我的服务”后才检查并按需启动本人服务；页面不定时轮询。

可选择持续做种，或关闭该选项并填写上传／下载比率、做种秒数。零只表示禁用该项；非持续模式至少一项大于零，达到任一启用条件即停止。策略在 BT 工作器下一次初始化时使用，不隐式重配已有上传、不自动继续手动暂停任务。当前仍在做种的已完成任务会显示保持运行的原因，可点击“停止做种”并确认，任务和文件保留；普通退出不等于停止做种。

这些操作只使用本人会话及固定后端，设置仅有三字段；路径、并发、带宽、资源和硬配额仍由管理员管理。`/api/v1/config` 任意写入继续拒绝，失败不显示保存成功。原生配置保存先持久写入再发布，详细边界及本轮验证状态见[计划§47](dev-docs/plans/gopeed-module.md)。页面支持英语、简体和繁体中文；停止入口不是对官方Flutter已有按钮能力的声明。

## 撤权后恢复使用

访问权限恢复后重新登录，在恢复页点击“确认恢复”。确认不会启动服务；准备继续时再点击“打开Gopeed”。固定引擎重新加载的未完成任务保持暂停，进入后按需继续任务；此前手动暂停的任务不自动执行。页面显示尚未停止或暂不可用时可手动重新检查，不会自动重试启动。英语、简体/繁体中文仅覆盖这个ANAS恢复页，官方界面保持原资源。

当前开发验证：

```bash
go test -race -count=1 ./modules/gopeed/...
go vet ./modules/gopeed/...
go run ./modules/gopeed/cmd/gopeed-config < modules/gopeed/testdata/config.json
```

最后一条仅检查规范化的 `modules.gopeed.config` JSON；测试数据不是部署配置或推荐容量。成功输出只含计数，不显示身份与策略内容。工具不调用 Docker、IAM 或宿主写动作。

服务授权由管理员在现有 anasd 登记精确 workspace/Gopeed grant，Manager 交付并轮换专用凭据。控制面为非 root 工作区身份，引擎为 Provider 核验的本人身份；窄范围 root 准备任务不赋予引擎 root。宿主检查另需 root 管理员登记 `runtime_file_access_root`，不得由浏览器指定目录。

正式支持范围和参数见[需求](dev-docs/requirements/gopeed-module.md)，执行结果及阻塞见[计划](dev-docs/plans/gopeed-module.md)，实现边界见[技术文档](docs/technical.md)。当前未完成正式验收，不能把模型测试当作容器隔离、硬配额、带宽或 OIDC 通过结论。

<!-- generated:module-facts:start -->
| 项目 | 值 |
| --- | --- |
| Module | `gopeed` |
| 版本 / revision | `0.1.0-r2` |
| 状态 | `developing` |
| 类别 | `app` |
| 运行时 | `compose` |
<!-- generated:module-facts:end -->

<!-- generated:localization:start -->
## 时区与语言 / Timezone and language

> 本节由 `localization.yml` 生成；请勿手工编辑。 / Generated from `localization.yml`; do not edit manually.

- Module version / 版本：`0.1.0-r2`（reviewed 2026-11-15）
- Timezone / 时区：`utc` — Controller revocation timestamps use absolute time. Engine timezone integration has not been accepted.
- Language scope / 语言范围：ANAS recovery confirmation and seeding control pages only; generic API diagnostics and upstream Flutter language selection remain independent
- Selection / 选择方式：`application`
- ANAS global defaults / 全局默认：`default_language=not_consumed`; `default_locale=not_consumed`
- Upstream format / 上游格式：BCP 47 (ANAS recovery and seeding pages)
- Fallback / 回退：Recovery and seeding pages choose an explicit language or Accept-Language, then English. Other controller diagnostics remain English; no global language configuration is consumed.
- Supported languages / 支持语言（3）：`en`, `zh-CN`, `zh-TW`
- Notes / 说明：Recovery and seeding text covers English and simplified/traditional Chinese, not every official Flutter page. Eight-language administrator metadata is separate.

Evidence / 证据：

- [0.1.0 — modules/gopeed/auth/recovery.go](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/auth/recovery.go)
- [0.1.0 — modules/gopeed/gateway/seeding.go](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/gateway/seeding.go)
<!-- generated:localization:end -->

## 所有可用配置参数

| 路径 | 类型 | 约束 | 默认值 | 默认来源 | 环境变量 | 输入必填 | 必须解析 | 敏感 | 可编辑性 | 影响 | 作用 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `gopeed.controller_memory_limit_bytes` | int | `>= 1` | — | — | `GOPEED_CONTROLLER_MEMORY_LIMIT_BYTES` | 是 | 是 | 否 | 是 | `container_recreate` | 入口内存额度（字节）; 必须明确选择；零不是无限容量的缺省值。 |
| `gopeed.default_user_policy` | string | `max length: 1048576`; `format: json_object` | — | — | `GOPEED_DEFAULT_USER_POLICY` | 是 | 是 | 否 | 是 | `container_recreate` | 默认用户策略（JSON）; 管理员维护的 JSON；按稳定 anchor 绑定用户，省略的覆盖继承默认值，显式零遵守文档单位。 |
| `gopeed.domain_prefix` | string | `length: 1..63`; `pattern: ^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$` | `downloads` | `static` | `GOPEED_DOMAIN_PREFIX` | 否 | 否 | 否 | 是 | `container_recreate` | 子域名前缀; 与应用基础域名组成 HTTPS 访问地址。 |
| `gopeed.file_access_interface` | enum (`local_posix`) | — | `local_posix` | `static` | `GOPEED_FILE_ACCESS_INTERFACE` | 否 | 否 | 否 | 否：`` | `immutable` | 文件接入接口；固定 local_posix，由平台解析 Provider 并核验身份与挂载。 |
| `gopeed.global_file_serve_bps` | int | `>= 0` | — | — | `GOPEED_GLOBAL_FILE_SERVE_BPS` | 是 | 是 | 否 | 是 | `container_recreate` | 共享文件取回速率（字节/秒）; 全体用户合计的字节/秒上限；明确填写零只取消这一层限制。 |
| `gopeed.iam_protocol` | enum (`oidc`) | — | `oidc` | `static` | `GOPEED_IAM_PROTOCOL` | 否 | 否 | 否 | 是 | `container_recreate` | 登录协议; 本候选仅接入 OIDC，使用稳定 anchor 识别人。 |
| `gopeed.idle_timeout_seconds` | int | `>= 1` | `600` | `static` | `GOPEED_IDLE_TIMEOUT_SECONDS` | 否 | 否 | 否 | 是 | `container_recreate` | 空闲等待（秒）; 单位为秒；停止还要求没有在途响应、后台任务或需要保留的做种。 |
| `gopeed.max_running_users` | int | `>= 1` | — | — | `GOPEED_MAX_RUNNING_USERS` | 是 | 是 | 否 | 是 | `container_recreate` | 同时运行人数; 必须明确选择；零不是无限容量的缺省值。 |
| `gopeed.max_users` | int | `>= 1` | — | — | `GOPEED_MAX_USERS` | 是 | 是 | 否 | 是 | `container_recreate` | 开通人数上限; 必须明确选择；零不是无限容量的缺省值。 |
| `gopeed.min_free_bytes` | int | `>= 1` | — | — | `GOPEED_MIN_FREE_BYTES` | 是 | 是 | 否 | 是 | `container_recreate` | 剩余空间低水位（字节）; 必须明确选择；零不是无限容量的缺省值。 |
| `gopeed.revocation_max_seconds` | int | `>= 1` | — | — | `GOPEED_REVOCATION_MAX_SECONDS` | 是 | 是 | 否 | 是 | `container_recreate` | 撤权时限（秒）; 要求的撤权传播时限（秒）；策略撤权会停止工作并保留文件。Provider 实测仍待执行。 |
| `gopeed.runtime_memory_budget_bytes` | int | `>= 1` | — | — | `GOPEED_RUNTIME_MEMORY_BUDGET_BYTES` | 是 | 是 | 否 | 是 | `container_recreate` | 总内存预算（字节）; 必须明确选择；零不是无限容量的缺省值。 |
| `gopeed.service_api_credentials_dir` | string | `max length: 4096`; `pattern: ^/[^\r\n]*$` | — | — | `GOPEED_SERVICE_API_CREDENTIALS_DIR` | 是 | 是 | 否 | 是 | `container_recreate` | 受管凭据目录; 复用现有 anasd 对本工作区和 Gopeed 的服务授权。挂载受管凭据目录，不单独挂载 token 文件；此处不填写 token。 |
| `gopeed.service_api_url` | string | `max length: 2048`; `pattern: ^https://[^/?#]+/?$` | — | — | `GOPEED_SERVICE_API_URL` | 是 | 是 | 否 | 是 | `container_recreate` | anasd HTTPS 地址; 复用现有 anasd 对本工作区和 Gopeed 的服务授权。挂载受管凭据目录，不单独挂载 token 文件；此处不填写 token。 |
| `gopeed.service_api_workspace` | string | `pattern: ^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$` | — | — | `GOPEED_SERVICE_API_WORKSPACE` | 是 | 是 | 否 | 是 | `container_recreate` | anasd 工作区标识; 复用现有 anasd 对本工作区和 Gopeed 的服务授权。挂载受管凭据目录，不单独挂载 token 文件；此处不填写 token。 |
| `gopeed.startup_timeout_seconds` | int | `1..300` | `60` | `static` | `GOPEED_STARTUP_TIMEOUT_SECONDS` | 否 | 否 | 否 | 是 | `container_recreate` | 启动超时（秒）; 等待启动和健康确认的最长秒数；失败不开放后端。 |
| `gopeed.stop_timeout_seconds` | int | `1..300` | `30` | `static` | `GOPEED_STOP_TIMEOUT_SECONDS` | 否 | 否 | 否 | 是 | `container_recreate` | 停止超时（秒）; 运行时停止超时秒数；未确认退出仍占名额。 |
| `gopeed.users` | string | `max length: 1048576`; `format: json_object` | — | — | `GOPEED_USERS` | 是 | 是 | 否 | 是 | `container_recreate` | 用户开通清单（JSON）; 管理员维护的 JSON；按稳定 anchor 绑定用户，省略的覆盖继承默认值，显式零遵守文档单位。 |
