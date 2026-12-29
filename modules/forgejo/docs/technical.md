# Forgejo 技术实现

Debian guest 的 release builder 必须有发行版提供的 Debian archive keyring。实际 Ubuntu
构建已观察到 debootstrap 缺少该文件时警告后继续、不检查 Release 签名；HTTPS 和同源
包摘要不替代认证。镜像工件 CLI 现于占用 revision 前检查固定 root-owned keyring、禁止
关闭验签及歧义字段；运行日志若仍报告未验签，即使子进程最终退出0也不记录镜像。此检查
不安装宿主软件、不接收调用方 keyring 路径，错误只保留固定原因，不公开原始构建日志。

## Runner 的用户命名空间策略

Ubuntu的非特权userns调节会作用到Incus子AppArmor namespace；外层nesting策略允许
userns，并不保证未加载内层策略的Debian guest程序可创建它。固定镜像新增仅匹配
`/usr/bin/podman`、允许`userns`的公开策略。其`flags=(unconfined)`保留guest原有的内层
基线，不移除宿主叠加策略，也不修改全局sysctl、privileged或raw配置。

官方parser包与固定条件oneshot在该内核机制存在时加载策略，engine user manager明确
依赖它完成；失败不能忽略。策略不放入通用自动加载目录，普通guest程序不因此获得许可。
新配方必须产出新不可变revision，原生门禁核对自动加载、普通userns拒绝及实际OCI执行。
原因、独立策略对照与新镜像验收分别记录于
[`2026-09-24-forgejo-runner-userns-policy.md`](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-24-forgejo-runner-userns-policy.md)。

首次新策略镜像虽已构建、导出并重复复用，但普通userns拒绝门禁失败，不能交付为运行
就绪。官方parser包同时启用了发行版完整profile加载器，带入允许userns的fallback。
现在用固定drop-in把guest `apparmor.service` 的启动及reload都限定到同一Podman策略；
服务保持启用、真正执行parser，原no-unload停止语义不变。发行版profile文件仍保留，
但不作为额外权限来源自动加载；不关闭AppArmor内核机制、不卸载宿主叠加策略或改写
旧镜像。诊断写层对照与新不可变镜像的完整原生验收分别记录，不由单元通过推导。

2026-09-25 的新 `policy-loader-r1` 已在全新 Ubuntu 26.04 amd64 上实际完成烘焙、
导出和重复复用，十项镜像/策略/rootless OCI 门禁与五种真实工作流全部通过。原始事件
另经唯一run/pass及包终态核验；普通userns仍拒绝、宿主限制保持、没有手工加载guest
策略或CA。正常关机及物理宿主Docker/网络对照一致。此结果不等于正式签名发布、
完整业务栈或其他平台验收，证据见
[固定策略加载器](../../../dev-docs/reviews/2026-09-25-forgejo-fixed-policy-loader.md)。

## 停止前清理

OIDC 的固定容器 helper 需要依次运行上游 CLI 的读取、添加/更新、复核，整体执行预算为
180 秒；其他普通容器命令仍为 45 秒。更短的调用方 deadline 优先，失败输出不向外透传。
该预算不改变 readiness、OIDC 校验或失败补偿规则。失败仅公开 helper 固定的读取、配置、复核
阶段原因；原生 CLI、Docker 或发现端点的任意响应文本仍不透传。

停止前清理显式接入 `before_stop`。Core 从原 deployment 的冻结 Hook 与私有环境执行，
先验证 workspace 对 Compose 项目的归属。该阶段的 secrets 映射为空，不把当前 Secret
Store 中的新代凭据追加给旧 Hook；清理只使用原私有投影。Hook 只向精确观测的旧 controller 容器 ID
发送有界 SIGTERM 停止，API 与控制网桥保持到清理结束，随后两次读取固定入口、运行
模式与 exit 0；未知、替换、异常退出或未完成清理均阻止后续拆除。此阶段不修改账号。
应用启动失败后，禁用的 controller 若仍为 Created，Hook 会启动这个精确 ID 的清理进程，
再确认同一 ID 成功退出。启用模式的 Created 和已失败退出仍保持拒绝，不重试失败进程。
新禁用部署中的 `local_account_apply` 再按既有归属规则使管理口令失效；重启/重新启用
不由任意退出状态或同名容器授权。真实联合验收与完整业务栈验收分别记录。

2026-09-25 在显式可路由的Ubuntu26.04 amd64夹具中，完整十阶段与五个Core停止用例
通过：实际运行作业、实例/根盘/有效注册回收、关闭后的口令拒绝、同账号重新启用并
执行新工作流，以及清理失败时保留容器/状态/口令。Forgejo软删除registration历史行
不当作有效注册；只读数据库事实与在线scope API分别核验，不删除历史来制造空库存。
正常关机与物理宿主Docker/网络对照相同。该结果不是默认Docker DROP兼容或完整
IAM/PostgreSQL业务栈验收，详见
[停止联合验收](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-25-forgejo-stop-forwarding-continuation.md)。

## Runner 的内部 CA 投影

2026-09-24：新不可变 `trust-r2` 已在独立 Debian 13 amd64 VM 实际完成 build/export，
第二次 build 复用原摘要；9 项镜像启动/引擎门禁及正常、失败、取消、崩溃恢复、未授权
仓库五种工作流场景均通过。生产 stdin CA 路径没有手工 guest 信任安装替身；一份独立
运行中观察还确认系统根与镜像相同、临时 bundle 恰好加入本次公开 CA。最终资源回收、
正常 VM 退出和物理宿主 Docker/网络对照通过。详见
[验收记录](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-24-forgejo-runner-trust-projection.md)。

Actions controller 与 preflight 只读挂载固定的公开 `anas-internal-ca.crt`，不挂载 CA 私钥
或整个证书目录。启用 Actions 时校验打开的单链接文件、root 所有权、不可写权限和有界
读回；内容只接受当前有效、可签名的 CA 证书，拒绝叶证书、私钥、重复、未知或畸形 PEM。
没有 Module 挂载的独立 controller 可继续使用 guest 公共系统根；已存在但无效的文件
不能以回退掩盖。部署 CA 的更新随 controller 重新创建生效，不静默接纳工作负载提供的 CA。

注册 token 仍只经 stdin 的前 40 字节进入 guest；可选公开 CA 紧随其后，argv 仅带最多
32 KiB 的长度和 SHA-256 承诺，不带证书或 token。引擎 rootless 准入先完成，随后固定
`anas-forgejo-runner-input` 以 runner-agent 而非 root 创建排他、无符号链接的 0600 文件，
拒绝截断、尾随输入和摘要不符。它把公开系统根与部署 CA 合成 `/run` 下的临时文件，
仅通过固定 `SSL_CERT_FILE` 交给这次 one-job；不修改 guest 系统 CA、Podman trust、
工作流 OCI 镜像或 Incus 管理信任。one-job 结束/信号及启动失败均清理 token 和该文件。

这是 controller→Runner 服务连接的信任交付，不等于给任意工作流镜像安装内部 CA，也
不声明 job 内 git checkout/私有 registry 的 CA 已解决。旧镜像会在读 token 前拒绝新参数，
必须生成新不可变 recipe/revision；不能原地改写旧镜像或在 apply 自动重烘焙。原生 one-job
入口已经去除手工 `file push`/`update-ca-certificates` 的测试替身，真实结果按新工件另记。

## 计算控制器镜像的共享构建输入

Forgejo entrypoint、controller 与镜像内 Incus CLI 的 Go 构建层固定为 `1.26.12-alpine`，
避免复用缺少标准库安全修复的浮动旧层。仓库 Go 最低版本同步为 1.26.12；
HTTP/SSH 依赖采用 `x/net v0.64.0` 与其要求的 `x/crypto v0.60.0`。


Actions controller 与一次性 compute 初始化服务共用同一 Dockerfile。源码 checkout 的
`shared` 上下文默认指向 `../..`；构建已复制到 staging 的 Module 时，必须通过
`ANAS_SHARED_BUILD_CONTEXT` 指向版本匹配的绝对 ANAS 源码根，不把运行数据目录当源码。

Go 构建层和 Alpine 运行层均使用 `DOCKER_HUB_REGISTRY`，显式 `GO_BUILDER_REGISTRY`
只覆盖 Go 层。先用 `GO_MODULE_PROXY` 下载 go.mod/go.sum 固定的外部依赖 `golang.org/x/sys`，
再以 `GOPROXY=off` 编译来自 shared 的控制器代码，禁止回退到已发布的仓库副本。
独立固定的上游 Incus CLI `v7.3.0` 也使用 `GO_MODULE_PROXY`，依次回退到 `GOPROXY_URL` 与官方源。CLI 自报版本为
`7.3`，不能把这个展示值与 Go 模块 tag 的末尾 `.0` 混淆。CLI 在独立构建模块中保留
该上游版本，并将 HTTP/SSH 依赖固定到上述安全版本；这些工具依赖不进入 ANAS 模块。传输设置不进入业务环境，不关闭
Go checksum database，也不传入代理凭据。
交叉编译时，构建阶段按目标平台用 `go build -o /out/incus` 生成客户端。Go 不允许在设置
`GOBIN` 后用 `go install` 安装其他架构的程序。

`check-shared-build --json` 只校验和描述构建输入，不执行 Docker，不读取运行时 `.env`。
独立 VM 的六次源码/staging 构建门禁见仓库 `test-env/fixtures/incus-shared-build/README.md`；
它核对控制器与 CLI 的实际二进制、非 root 身份和两种路径的输入摘要，但不替代真正的
Forgejo one-job、guest 启停、正式镜像分发或完整 Core 部署验收。

## OCI create/exec 的 cgroup 一致性

`anas-podman.service` 与 socket 属于 engine 的 systemd **用户管理器**，只为该账号离线
启用 socket；不再把“system service 配上相同 UID”当作同一个 cgroup 授权范围。Podman
使用 `--cgroup-manager=systemd`，OCI create、exec 与作业限额均由同一用户管理器维护。
固定 `user@1002.service` drop-in 在系统管理器侧建立 PrivateTmp/ProtectSystem=strict，
只开放 engine home、共享 socket 父目录及 engine 私有 runtime 写入，然后由用户单元继承。
`Delegate=true`、CPU/内存/PID 限制、no-new-privileges、非特权身份及 socket 0660 均保留。
不会为全部用户启用引擎，也不会给 agent 开放 engine 私有 bus 或 runtime。

`.config`、其 systemd/user 子目录及 sockets.target.wants 全部显式归 engine:actions-engine、
模式 0700。只对最深层运行 install -d 会留下 root 所有的中间目录，阻断引擎首次配置写入；
已经运行过的旧 guest 可能掩盖这个问题，因此不可变镜像还要求冷启动的目录所有权检查。

被保留的 `lab-r9` cgroupfs 候选证明了 create/exec 可以成功而实际限额未落地：inspect
声称 128 MiB/32 PID，实际任务仍在服务 cgroup，读回 memory.max=max。该候选被拒绝，
不能以 Podman 配置字段或 exec 成功代替限额执行，更不能通过关闭 cgroups 换取通过。

不可变镜像门禁新增 `rootless-oci-exec-limits`：以 agent 身份通过固定 socket，使用固定摘要
OCI 输入执行 create 与 exec，并按任务 cgroup 及其可见祖先计算 cpu.max、memory.max、
pids.max 的有效上限，同时读取 NoNewPrivs。要求 0.5 CPU、128 MiB、32 PID 与 NNP=1；
它们低于外层配额，不能仅靠读到外层限制通过。podman info 或手工修改 guest 的诊断对照
均不能通过此不可变镜像门禁。
真实工作流另验证正常、显式失败、controller SIGTERM 清理及 SIGKILL 后保留 state 的恢复；
它不代替 Forgejo 网页取消、state volume 丢失恢复、VM/ARM64 或生产发布验收。

## Runner 启动权限修复（2026-09-22）

真实镜像复测确认私有构建 umask 曾把 guest `/` 生成为 0700，非 root systemd 服务因此
发生 200/CHDIR；配方显式设置 guest 根目录 0755，归档与私有用户 home 的权限不变。
`runner-engine` 的 passwd 主组必须与 service `Group=actions-engine` 一致，否则 newuidmap
拒绝它的进程身份。两个执行账号的 UID、私有 home 与 token 所有权保持分离。

引擎 API 改由 `anas-podman.socket` 创建固定路径，权限 0660、所有者 runner-engine、组
actions-engine；Podman 继承 systemd 的监听 FD，不再自行创建 0600 socket。tmpfiles 只创建
固定的共享父目录 0770 与 engine 私有运行目录 0700。service 请求 cgroup 委派，不等于允许
privileged job 或任意 volume。后续为实际 OCI 执行调整的 Provider namespace 策略见下文。

这些是源码修复，候选镜像与真实 one-job 的实际通过范围见
[本轮验证记录](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-22-incus-onejob-runtime-completion.md)。

本文记录 `forgejo` 的容器适配、Hook、安全边界与验证入口。用户操作见[中文 README](../README.md)。

默认 Runner 配方显式将 `/etc/forgejo-runner` 与 `/usr/local/libexec` 设置为 root:root、0755，
它们只容纳公开配置和可执行程序。构建侧的私有 umask 不能让父目录变成 0700，从而使
`runner-agent` 无法读取 0644 的配置文件。该设置不递归修改 home、token 或镜像归档权限；
配方变化需要新的不可变 revision。原生镜像门禁还以实际 Runner 账号检查配置可读性，
不能只凭 root 身份的 `--version` 或 engine API 成功放行。

Rootless engine 还依赖 guest 内 UID 1002 的真实 systemd 用户会话：配方显式安装
`dbus-user-session`，离线启用 `runner-engine` lingering，服务依赖 `user@1002.service`，
并使用 `/run/user/1002` 的私有 runtime 与 bus。共享 API socket 仍是 actions-engine 组的
0660 独立路径，agent 不获得 engine 的私有 runtime。实际容器启动曾因 aardvark-dns 无法
连接 user scope bus 而失败，不能靠只读 `podman info` 排除此问题。没有为 runner-agent
启用常驻 Runner；用户会话配置本身不改变 Incus 策略或业务宿主的 systemd 服务。

容器档现由 Provider 固定允许内层 OCI namespace，客户端不覆盖或接受调用方 nesting 值。
这与嵌套虚拟机不同，但确实扩展了 guest 可使用的内核操作范围；宿主设备/raw/privileged
禁令仍由 project 执行。跨信任域继续使用 VM。解释及回归边界见
[Forgejo 设计](/architecture/forgejo-module-design#_4-3-单作业执行实例)。

<!-- generated:module-identity:start -->
> 状态：当前实现；对应 `17.0.1-r3` / `anas.module/v1`.
<!-- generated:module-identity:end -->

## Compose 拓扑

Actions 的预检和 controller 经各自 compute Resource 投影连接独立 `compute-control` 网络；
本机供给时该网络引用宿主已创建的 external 控制桥，Compose 不负责创建/删除它。Forgejo Web
不因此加入宿主控制网络。原 `actions-control` 以 `gw_priority: 1` 保持默认业务出口；该声明要求
Compose 2.33.1+。这是连接配置，不是 mTLS、隔离或 one-job 实机验收记录。

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_forgejo` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-forgejo:17.0.1-r3` | `actions-control, db, traefik` | 2 |
| `anas_forgejo_actions_controller` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-forgejo-actions-controller:17.0.1-r3` | `actions-control, compute-control` | 2 |
| `anas_forgejo_actions_preflight` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-forgejo-actions-controller:17.0.1-r3` | `actions-control, compute-control` | 1 |
<!-- generated:compose-topology:end -->

Web/API 仅在 Traefik network 暴露 `3000/tcp`；内置 SSH server 的容器端口 `2222/tcp` 直接发布为
`FORGEJO_SSH_PORT`。`db` 是数据库 Resource 绑定的 PostgreSQL external network。rootfs read-only，
`/tmp` 是 tmpfs，完整 `/var/lib/gitea` 是唯一应用数据 bind mount。

自定义 image 基于 `codeberg.org/forgejo/forgejo:17.0.1-rootless`。静态入口仅在 mount 根目录不是
`1000:1000` 时用不跟随 symlink 的 `WalkDir`/`Lchown` 修正树，再不可逆降权并 `exec` 上游
entrypoint。健康检查同样降权后请求 `/api/healthz`，要求 HTTP 200 且 JSON `status=pass`，
由 Forgejo 的数据库和 cache 检查确认就绪；旧 `/-/healthcheck` 路径返回 404。

## 配置契约

| 路径 | 类型 | 约束 | 默认值 | 默认来源 | 环境变量 | 输入必填 | 必须解析 | 敏感 | 可编辑性 | 影响 | 作用 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `forgejo.actions_allowed_scopes` | string | — | `""` | `static` | `FORGEJO_ACTIONS_ALLOWED_SCOPES` | 否 | 否 | 否 | 是 | `container_recreate` | 可使用 ANAS Runner 的组织或仓库 scope，逗号分隔 |
| `forgejo.actions_enabled` | bool | — | `false` | `static` | `FORGEJO_ACTIONS_ENABLED` | 否 | 否 | 否 | 是 | `container_recreate` | Actions 服务端与 one-job Runner controller 的唯一共同开关 |
| `forgejo.actions_isolation` | enum (`auto`, `incus_vm`, `incus_container`) | — | `auto` | `static` | `FORGEJO_ACTIONS_ISOLATION` | 否 | 否 | 否 | 是 | `container_recreate` | 向 compute Provider 申请的隔离档 |
| `forgejo.actions_runner_image` | string | `format: json_object` | `""` | `static` | `FORGEJO_ACTIONS_RUNNER_IMAGE` | 否 | 否 | 否 | 是 | `container_recreate` | 结构化镜像引用；Core 在渲染前冻结摘要 |
| `forgejo.custom_git_hooks_enabled` | bool | — | `false` | `static` | `FORGEJO_CUSTOM_GIT_HOOKS_ENABLED` | 否 | 否 | 否 | 是 | `container_recreate` | 是否允许仓库自定义 Git Hooks；Hook 会以 Forgejo 用户身份执行服务端代码 |
| `forgejo.db_name` | string | — | `forgejo` | `static` | `FORGEJO_DB_NAME` | 否 | 否 | 否 | 否：`migrate-forgejo-database` | `data_migrate` | 应用数据库名 |
| `forgejo.db_type` | enum (`auto`, `postgres`) | — | `auto` | `static` | `FORGEJO_DB_TYPE` | 否 | 否 | 否 | 否：`migrate-forgejo-database` | `data_migrate` | 关系数据库类型或自动选择 |
| `forgejo.domain_prefix` | string | `length: 1..63`; `pattern: ^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$` | `git` | `static` | `FORGEJO_DOMAIN_PREFIX` | 否 | 否 | 否 | 是 | `container_recreate` | 服务域名前缀 |
| `forgejo.iam_protocol` | enum (`auto`, `oidc`) | — | `auto` | `static` | `FORGEJO_IAM_PROTOCOL` | 否 | 否 | 否 | 是 | `container_recreate` | IAM 登录协议；仅支持 OIDC |
| `forgejo.language` | string | — | — | `inherited` | `FORGEJO_LANGUAGE` | 否 | 是 | 否 | 是 | `reconcile` | 默认 UI 语言；浏览器和用户偏好优先 |
| `forgejo.local_path_import_enabled` | bool | — | `false` | `static` | `FORGEJO_LOCAL_PATH_IMPORT_ENABLED` | 否 | 否 | 否 | 是 | `container_recreate` | 是否允许从 Forgejo 容器内已可见的本地路径导入；不会增加宿主路径挂载 |
| `forgejo.oidc_group_team_map` | string | `max length: 65536`; `format: json_object` | `{}` | `static` | `FORGEJO_OIDC_GROUP_TEAM_MAP` | 否 | 否 | 否 | 是 | `reconcile` | IAM 组到已有 Forgejo 组织和 team 的 JSON 映射；登录时增加及移除成员 |
| `forgejo.ssh_port` | int | `1..65535` | `2222` | `static` | `FORGEJO_SSH_PORT` | 否 | 否 | 否 | 是 | `container_recreate` | 对外 SSH Git 端口 |

Hook 把固定版本支持的 31 个 locale 与 `DEFAULT_LANGUAGE` 做 BCP 47 匹配，并把匹配项移到完整
`[i18n] LANGS/NAMES` 列表首位。无法匹配时 warning 后回退 `en-US`；浏览器和用户保存偏好优先。
所有 `FORGEJO__[SECTION]__[KEY]` 上游配置键统一输出为 ANAS Hook ABI 接受的大写形式；双下划线
分隔语义不变，避免小写 section 键在 Runner 边界被拒绝。

## 数据库与持久状态

Module 是 `relational_database` Consumer，申请 retained `primary_database` Resource。PostgreSQL 映射
上游 `postgres`；其他数据库类型明确拒绝，不自动迁移或删除旧数据。连接使用 provider internal network，`SSL_MODE=disable`。
数据库保存用户、组织、仓库元数据、Issue、权限和 session；数据目录保存 repository、LFS、Package、
附件、SSH state、索引及应用配置。`db_type`/`db_name` 为显式数据迁移边界。

## OIDC 数据流与会话边界

`calculate` 发布 provider-neutral registration：client id `forgejo`，redirect URI
`<domain>/user/oauth2/anas/callback`，scopes `openid,profile,email,groups`，以及 name、username、email、
groups claim。应用过滤打开时准入组为 `APP_forgejo,APP_all,<admin group>`。

`render_env` 只消费自己的 OIDC binding discovery/issuer 信息。`after_start` 通过 stdin 把 registration
送入容器 helper；helper 使用固定版本 `forgejo admin auth add-oauth/update-oauth` 幂等维护名为 `anas`
的 `openidConnect` source，并把管理员组映射为 site admin。CLI 没有 secret-stdin，所以 secret 会在
容器内部短暂成为 helper 子进程 argv，但不会进入宿主 `docker exec` argv、Hook 输出或错误文本。
这一上游限制也是 OIDC secret 使用 `rotation_mode: migrate` 而非统一事务轮换的原因。

自动外部注册开启，开放注册关闭，账号自动 linking 关闭。外部用户不能删除自己或管理应用密码，
仍可管理 SSH/GPG keys。session 使用数据库 provider。`/user/logout` 先清应用 session，再按下节发起
RP-Initiated Logout；Hook 登记 `POST_LOGOUT_REDIRECT_URIS=<FORGEJO_DOMAIN_FULL>/user/oauth2/anas/logout-callback`。
端口为 443 时 `FORGEJO_DOMAIN_FULL` 不带 `:443`：Forgejo 会从 `ROOT_URL` 去掉默认端口并以此生成回调地址，
LLNG 按字符串精确比对已登记 URI，两边必须一致。

### OIDC 双向退出（后台退出接收端与 RP-Initiated Logout）

上游 17.0.1 既没有 OIDC Back-Channel Logout receiver，也没有 RP-Initiated Logout（源码检索无
`backchannel`/`logout_token`/`end_session`/`post_logout`，`SignOut` 只销毁本地 session 并跳回首页），
也没有可替代的配置项。镜像构建从 Forgejo 官方源码包 `forgejo-src-17.0.1.tar.gz`（内含 vendor、前端产物与
bindata；SHA-256 `d6b32ac7…f2fd4d`，与上游发布的 `.sha256` 一致）重新编译 `/app/gitea/gitea`，运行镜像、路径与
用户仍是上游 rootless 镜像。改动分两部分：

- `forgejo/oidclogout/`：只依赖 Go 标准库的验证与匹配逻辑，原样复制为 Forgejo 树内
  `modules/oidclogout`，构建时先跑其单元测试。从 auth source `anas` 的 discovery 读取 `issuer` 与 `jwks_uri`
  （须 HTTPS），密钥缓存 5 分钟，遇未知 `kid` 至多每 30 秒重取一次；只接受 RS256/ES256（RSA ≥2048、P-256），
  拒绝 `crit`、非 logout 的 `typ`；校验 `iss`、`aud`（多 audience 时 `azp` 必须是本 client）、`iat` 不早于 5 分钟且
  不晚于 30 秒、可选 `exp`、`jti`、唯一的 back-channel event（空对象）、无 `nonce`、至少一个合法 `sid`/`sub`。
  `jti` 防重放保存在进程内存，覆盖 `iat` 时效窗口；重启后时效窗口内的同一 token 可再处理一次，只会再次
  删除已结束的 IdP 会话对应的 Forgejo 会话。
- `forgejo/patches/0001-oidc-logout.patch`（两个方向共用一个补丁）：OIDC 登录成功写 `uid` 时，同一次会话再生成写入
  `anas_oidc_provider/sid/sub` 及原始 ID Token `anas_oidc_id_token`（取自 token endpoint 返回的 ID Token，
  超过 8 KiB 不保存）；注册无 session/CSRF 中间件的
  `POST /user/oauth2/{provider}/backchannel-logout`；处理时遍历 `session` 表、用 Forgejo 自身的 gob 解码判定，
  删除匹配行，并向该用户发送与 `/user/logout` 相同的 eventsource `logout` 事件，使该会话已建立的事件流断开、
  页面离开。ANAS 配置的 OIDC source 带 `--skip-local-2fa`，不经过本地 2FA 分支。

RP-Initiated Logout（应用发起退出）：补丁在上游 `SignOut` 中先读出会话里的 provider 与 ID Token，执行上游
`HandleSignOut`（删除数据库 session、清 remember Cookie，事件流 `logout` 事件照旧），之后才取 `end_session_endpoint`：
复用后台退出同一份 discovery 缓存（须 HTTPS，5 秒超时）。有端点时生成 32 字节随机 `state`，写入 HttpOnly、
SameSite=Lax、5 分钟的 `anas_oidc_logout_state` Cookie，303 跳到端点并带 `id_token_hint`、`client_id`、
`post_logout_redirect_uri`、`state`（保留端点自带查询参数）。会话没有 OIDC 记录（break-glass 等本地账号）、
source 不存在、discovery 取不到或未公布端点时，直接回首页，即仅本地退出。新增
`GET /user/oauth2/{provider}/logout-callback`：无论结果都先删除 state Cookie；`state` 与 Cookie 常量时间比较
一致才 303 回首页，否则 400 `invalid sign-out response`；带 `Cache-Control: no-store`、`Referrer-Policy: no-referrer`。
IAM 结束中央会话后会向同一 SSO 会话的其他 RP 发后台通知（含 Forgejo 自己，此时已无匹配会话，返回 200）。
升级前登录的会话没有保存 ID Token，跳转不带 `id_token_hint`。

匹配规则：带 `sid` 时只结束记录了同一 provider、同一 `sid`（且 token 带 `sub` 时 `sub` 也一致）的会话；只带
`sub` 时经 `external_login_user` 找到该 source 下的账号，结束该账号全部 Web 会话及
`long_term_authorization_sso` 令牌。break-glass 等本地会话、其他用户和同一用户其他 IdP 会话不受影响。
响应：成功（含无匹配）200，token 无效或重放 400，未知 provider 404，取不到密钥 503，数据库失败 500 且释放
`jti` 以便重试；均带 `Cache-Control: no-store`。日志只记录 `jti`/`sid` 的 SHA-256 前缀与结束数量，不记录 token。

不在退出范围内的长期凭据：access token（PAT）、SSH/GPG/部署密钥、Forgejo 作为 OAuth 提供方的 grant、
Actions/Runner 凭据、非 SSO 的本地“记住我”令牌。它们独立于登录会话，普通退出不得误删；目录撤权仍按下节处理。

当前 Module 不消费目录 Capability，不配置 LDAP source，不发布或消费 `anasIdentityAnchor`，也不支持
SAML。固定版本没有"按不可变 ID 把 OIDC 身份关联到预配 LDAP 用户"的接口——OIDC source 只能按用户名或
邮箱回退绑定——因此不实现 LDAP + OIDC 双链路；用户由 OIDC JIT 创建，Organization/Team 仍由 Forgejo
管理。决策与升级复核触发点见[Forgejo Module 设计](/architecture/forgejo-module-design) §2.2。

## 单链路身份的边界

只有 OIDC 一条链路意味着 Module 不保存目录副本，因此不落入[目录事件订阅要求](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/directory-event-subscription.md)
的适用范围，没有目录事件 watcher 进程；OIDC 一侧按 `LOGOUT-R-021`/`R-022`，应用退出先结束本地会话再结束 IAM 中央会话；IAM 主动退出经上节接收端结束对应
Web 会话，但只覆盖会话，不覆盖目录停用/撤权后的账号与长期凭据。目录撤权没有自动路径，按 `DIRSYNC-R-014`
在此声明缺失方向与兜底：

| 目录侧变更 | Forgejo 侧的收敛路径 |
| --- | --- |
| 账号停用、删除、移出 `APP_forgejo` | **无自动路径**：管理员必须在 Forgejo 停用或删除该账号 |
| 组成员变更 | 该用户下次 OIDC 登录时随 groups 声明到达 team |
| 改名、邮箱变更 | **同一个账号**：按 `sub` 匹配，用户名与邮箱只在建号时写一次，改名后用户名冻结在旧值（17.0.1 测试 OIDC Provider 已验证；真实 IAM 目录改名另验） |

access token 与 SSH key 不经过登录，所以"下次登录才收敛"对它们不成立。撤权动作必须落到账号本身。

**17.0.1 实测**：管理员 PATCH 只带 `prohibit_login` 可停用测试 OIDC 用户；API token 返回 403，
Git HTTP/SSH push 均失败，已有 Web 会话只能得到 HTTP 200 的停用提示页，无法读取私有文件。
这是停用期间的访问阻断，不是凭据删除；永久撤权仍显式吊销 token 与 SSH key。
新版管理员 token 创建/删除 API 已实测，独立认证源/会话 API 未发现；见[互操作基线](/developer/forgejo-interop) §1.1。

### 目录属性变更的实现侧

与 README 的《目录属性变更说明》一一对应。

- **身份存在哪里**：Forgejo 的 `user` 表。OIDC `sub` 落在 `login_name` 列，`name` 列是
  `preferred_username`、`email` 列是 `mail`，两者都只在 JIT 建号时写入。另有
  `external_login_user` 关联 OAuth2 source 与同一个 `sub`。Module 不持有任何目录副本。
- **匹配键**：`login_name` 里的 `sub`。Module 自己不选择这个键，它由上游的 OAuth2 source 实现
  固定；固定版本没有"按 anchor claim 绑定既有账号"的配置项，这就是 §2.2 里双链路不成立的原因。
- **每次登录刷新什么**：groups 声明 → team 与站点管理员映射。**不刷新**用户名、邮箱和显示名。
- **撤权经哪个接口**：没有目录撤权接口。Module 不注册目录事件 watcher；OIDC 后台退出接收端只结束
  Web 会话，不停用账号、不吊销 token/SSH key。撤权由管理员经 Forgejo 管理端或 API 执行；CLI 不提供 `prohibit_login` 子命令。
- **对账路径**：当前没有。可解开的入口见下一条。
- **技术阻碍**：上游 OAuth2 source 不接受可配置的身份字段，`ACCOUNT_LINKING` 只能按用户名或
  邮箱回退绑定。这是 `DIRKEY-R-004` 意义上的缺口，按 `DIRKEY-R-005` 在每次变更固定版本时复核
  （复核触发点即 `FORGEJO-R-066`）。

**`DIRKEY-R-013` 投影结论：Forgejo 侧已由 17.0.1 协议探针验证，真实 IAM 迁移另验。** Forgejo 把 `sub` 存进 `login_name`，这是一个
只对站点管理员可见的内部字段；应用内用户名取 `preferred_username`，URL 与仓库路径用的是这个
用户名，不是 `sub`。因此 M2 把主体标识符切成 anchor 之后，界面上不会出现 UUID，Forgejo 无需先
改造。探针已确认管理端用户列表的 `login_name` 与固定 `sub` 一致；不把这一结果当成 M2 的
真实 Provider 切换验收。

切换完成后这里会多出一条现在没有的能力：`login_name` 里的值将直接是 anchor，列出 Forgejo 的外部
账号、与目录准入集合取差、对差集撤权即可精确对账，不会误伤改过名的在职者。这条路不需要 LDAP
source，也不改变账号的产生方式。

## 本地恢复与 Secret 边界

`break_glass` 使用 ANAS `generated_per_module` 密码，默认用户 `admin_forgejo`。`local_account_apply`
通过 docker stdin 把 JSON 交给 helper。首次创建时 helper 要求 Forgejo CLI 生成临时随机密码，再用
loopback Basic-auth admin API 把密码改为托管值并重新认证；托管密码从不进入 CLI 或 docker argv。
Forgejo 固定用 bcrypt 保存本地账号 hash，与 Manifest 的 `container_format` 一致。若同名账号已存在
但密码漂移，apply fail closed，不会覆盖未知账号。

Module 未声明 rotate：Forgejo CLI 的 change-password 只接收 argv，且当前没有满足 Runner
rotate/verify/rollback 合约的无泄漏原语。`FORGEJO_SECRET_KEY` 与 OIDC secret 是稳定随机 32-byte hex，
数据库密码来自 Resource。明文仅保存在 `.anas/secrets.yml` 并投影到获权渲染制品。

## Actions controller 与 compute 边界

`forgejo.actions_enabled` 是唯一功能开关。Hook 把同一值写入 Forgejo `[actions].ENABLED` 和 controller
环境；开启时 `validateActionsConfig` 校验三项 Forgejo 自己拥有的输入：`FORGEJO_ACTIONS_ALLOWED_SCOPES`
的形状（只接受 `{owner}` 或 `{owner}/{repo}`）、`FORGEJO_ACTIONS_CONTROLLER_PASSWORD`、以及 64 位
image fingerprint，缺失即失败。**Incus endpoint 与客户端证书不再是 Forgejo 配置项**，它们由 compute
contract 供给并投影到 controller，因此 Hook 阶段不可能校验它们；project/quota/profile 由下面的
preflight 在运行时验证。Forgejo 应用 service 使用显式环境白名单，不读取 module-wide `.env`，因此
Incus credential 与 controller 口令不会进入应用容器。

### 隔离档

`forgejo.actions_isolation` 选择 compute contract 的 interface，`module.yml` 的 contract 默认值把 `auto`
解析为 `incus_container`。`incus_container` 是非特权 Incus 系统容器，与宿主共享内核；`incus_vm` 是
QEMU/KVM，有独立 guest kernel 但要求宿主具备 KVM。默认取容器档的理由是目标硬件不保证提供 KVM
（`INCUS-R-052`、`FORGEJO-R-024`）；不按宿主能力自动升降级。

两档在 Provider 侧受同一组约束：restricted project、四类配额、受限 egress、唯一 managed NIC、无 host
disk/physical NIC/任意 device；容器档另由 project 强制 `restricted.containers.privilege=unprivileged`。
差别只在内核边界，因此跨信任域或执行不受信输入的 scope 应显式选 `incus_vm`（`FORGEJO-R-025`）。

`TestModuleIsolationTierDefaultsToTheContainerTier` 钉住两档集合与默认容器档（`R-024`）。
Core 冻结结构化镜像引用；Incus Provider 在发放租约凭据前验证 fingerprint、实例档位和目标架构
（`R-026`）。这不等同于四份 amd64/arm64 × 容器/VM guest image 均已完成真实验收。

### 控制面账号

`local_account_apply` 先通过已有 helper 核验独立的 `break_glass` 恢复管理员，再调用
`reconcileActionsAccount`。固定 `actions-account` 子命令从 stdin 接收类型化输入，管理的
controller 口令与恢复管理员口令不进入宿主 argv、容器环境或公开输出。创建的固定账号
`anas_actions_controller` 仍是**站点管理员**；该既有权限偏差没有借停用流程被隐藏。

controller 的调用集合有四个端点，全部限定在获批 scope：`GET .../actions/runners`、`GET .../actions/runners/jobs`、
`POST .../actions/runners`、`DELETE .../actions/runners/{id}`（`orgs/{owner}` 或
`repos/{owner}/{repo}`），使用 basic auth。这些端点要的是组织 owner 或仓库 admin，不是全站权限；
站点管理员是"没有按 scope 授权的调和路径"的后果，属于已登记偏差（`FORGEJO-R-069`）。调用集合本身由
`TestForgejoClientNeverLeavesTheApprovedScopeRunnerAPI` 钉住：org 与 repo 两种 scope 各四条请求，全部
落在该 scope 的 `actions/runners` 子树内，不含 `/admin/`（`FORGEJO-R-068`）。

关闭 Actions 时，先限时等待同一不可变 Docker 容器 ID 的禁用 controller 退出，连续两次
读取都必须是正确 UID/GID、固定入口、无参数、exit 0、未重启。等待期限传到实际 inspect
子进程；不完整/重复/大小写别名字段、替换容器、取消和异常退出均不授予口令修改权限。
controller 没有租约却仍有未完成 workload 时失败并保留状态，不以缺少连接代替清理。
状态读取必须是私有目录内当前用户所有的单链接 0600 普通文件，4 MiB 有界、前后身份不变；
不跟随链接，拒绝缺少 workload 清单、重复 JSON 字段和不支持的状态。真正缺失的全新状态
不产生写操作。启用状态下的孤儿回收另由下述周期性核对负责。

账号 helper 仅连接固定回环 API，并验证独立恢复管理员及目标账号的数值 ID。私有回执
以管理口令的 HMAC 绑定 ID、固定用户名/邮箱与 pending/final 状态；历史账号首次纳管还须
证明现存管理口令确实可登录该账号。禁用在持久化意图后把密码改为不保存的随机值，再验证
旧密码得到 401/403；重复禁用不再改密码。重新启用只恢复同一已记录账号的管理密码。
它不删除用户、不收窄原站点权限、不撤销另建 token/SSH key。账号 API 的独立实机入口为
`test-env/scripts/server-forgejo-account-e2e.py`，完整 Core/Compose 开关与运行作业排空另验；
不能用仅账号成功推导整条停用路径已完成（`FORGEJO-R-070`）。

Compose 先运行同一 controller image 的一次性 `preflight`。Actions 开启时，它通过共享客户端验证
租约输入、固定证书连接与受限 project 的实例列表读取；完整 project、quota 与 profile 就绪检查
属于 Provider 的 ensure/inspect，不能由这次只读连接成功推导。只有成功退出后 Forgejo 和长驻 controller 才能启动。Actions 关闭时
preflight 不访问 Incus 并直接成功。该 service 没有独立开关或状态，不构成第二个 Runner 功能。

controller 通过 provider-neutral `ComputeProvider` 和 `compute` Contract 目录表达 create/inspect/start/
exec-stdin/stop/delete/list-managed 生命周期。首个适配器用固定 remote/project/profile 调用 Incus CLI；
变更前验证 project `restricted=true`、instance/CPU/memory/disk quota、受限 egress 标记、唯一 managed
NIC，以及不存在 cloud-init secret、host disk、physical NIC 或任意 device。调用方不能传 Incus raw
config、device、mount 或 socket。

每 15 秒按获批 scope 查询 waiting jobs，默认空队列为零 registration/实例。每个 job 创建 ephemeral
registration 和一个固定指纹实例，token 只通过 Incus exec stdin 进入 guest tmpfs，再以 `--handle`、
`--wait` 运行 `one-job`。全局并发上限 4、每 scope 上限 2、waiting TTL 10 分钟、job timeout 1 小时。
state 只持久化 handle、scope、registration/实例 identity 和时间，不含 token；正常结束、取消、超时、
关闭和重启残留均走同一 cleanup/janitor。state 存在 named volume `forgejo_actions_state`，不在 `R-003` 的备份
一致点内，重建部署时仍须保留。周期性 `Reconcile` 和 `CleanupAll` 均核对实际实例及分页 Runner
清单，带 scope/租约归属签名的 registration 可以在 state 丢失后安全收敛。无法证明归属的对象保留，
不自动认领；变更 scope/租约/口令前先排空，详见下文孤儿回收边界及 `FORGEJO-R-046`。

guest image 资产位于 `runner-image/`：`runner-agent` 运行 Runner，`runner-engine` 运行 rootless Podman；
capacity=1、`privileged=false`、`valid_volumes=[]`，并设置 CPU/memory/PID/no-new-privileges。镜像不启动
daemon Runner，也不提供 `host` label。独立 Incus 宿主、真实防火墙/egress 和两档各一遍的 one-job E2E
仍是发布门禁。

工作流引擎连接使用两个路径：Runner 进程的 `container.docker_host` 和启动环境连接 guest 内
`unix:///run/anas-podman/podman.sock`；Runner 将该 socket 映射到工作流容器的 `/var/run/docker.sock`，
因此 `runner.envs.DOCKER_HOST` 必须使用 `unix:///var/run/docker.sock`。仅暴露单次任务 guest 的
rootless 引擎，不连接 ANAS 宿主 Docker。配方变更须重烘焙，并用真实无 Secret 容器构建验收。

## Actions 取消、未确认创建与持久退役

控制器在初始化 compute 连接前接入退出信号。创建实例之前先持久化确定的实例名、workload
与 `create_pending`；CLI 超时或取消不能被解释为 daemon 没有副作用。暂时查不到未确认创建
的实例时保留记录，后续观察到匹配 workload 的实例后才继续删除，不能复用同名任务绕过它。

供给失败的补偿使用不继承原取消状态、最多两分钟的 context，并保留原错误身份。退役意图
先保存再清理；周期调和先处理未完成或超时任务，再查询 Forgejo 队列，避免队列故障饿死清理。
删除前核对持久实例身份与 workload；不匹配的实例也不能被随后孤立实例扫描绕过检查删除。
终态保存失败时保留内存中的退役记录，其他成功保存不能悄悄遗忘它。注册已发生但首次保存
失败时，仍按本次 registration 回执尝试补偿，不要求另一轮写盘成功后才注销。

状态写入使用独有临时文件并同步文件及目录，不覆盖之前的固定 `.tmp` 文件。状态仍不保存
token；新可选字段不构成旧二进制安全降级承诺。状态彻底丢失后的孤立 registration、真实
daemon 取消/迟到创建及 one-job 仍需独立验收，不由本机适配器回归冒充完成。

## 安全默认与运维边界

- Actions 默认关闭且只有一个开关；controller 不共享 host Docker socket，空队列不创建 Runner/实例。
- 默认隔离档 `incus_container` 与宿主共享内核；需要独立 guest kernel 的 scope 必须显式选 `incus_vm`。
- Actions 的 `anas_actions_controller` 仍为站点管理员；停用调和只使已管理的口令失效，
  不替代泄露后的账号停用及其他 token/SSH key 撤销，完整开关排空仍须实机验证。
- Git hooks 与 local-path import 默认关闭且可独立开启；Hook 将以 Forgejo 用户身份执行服务端代码，
  local import 只能读取容器内本来已可见的路径，Compose 不为它增加宿主挂载；LFS 与内置 SSH 开启。
- Web port 只在 Compose network，且覆盖 v15 image 的 `REVERSE_PROXY_TRUSTED_PROXIES=*` 默认值，
  仅信任 loopback 与 RFC 1918 container source。
- 本地恢复需要 internal sign-in 和 Basic API authentication；开放注册仍关闭。
- SMTP、S3 与外部搜索不在当前自动配置范围；Actions 的真实 Incus 宿主 E2E 尚未完成。
- 备份必须一致覆盖数据目录、数据库、Secret Store 与部署元数据。

## Hook 与测试位置

- [`hook/main.go`](../hook/main.go)：域名/语言、OIDC registration、数据库与上游配置、after-start 和本地账号 apply。
- [`hook/main_test.go`](../hook/main_test.go)：Secret 稳定性、数据库映射、安全默认、语言、Group 与 stdin 边界。
- [`forgejo/entrypoint.go`](../forgejo/entrypoint.go)：降权、健康检查、OIDC auth source 与恢复管理员适配。
- [`forgejo/entrypoint_test.go`](../forgejo/entrypoint_test.go)：symlink 安全、REST 凭据 bootstrap、OIDC CLI 参数。
- [`actions-controller/`](../actions-controller/)：scope queue、ephemeral registration、compute adapter、state 与 janitor。
- [`runner-image/`](../runner-image/)：one-job 启动器、rootless Podman unit 与固定 guest 配置。
- [`module.yml`](../module.yml) 与 [`docker-compose.yml`](../docker-compose.yml)。

设计决策见[Forgejo Module 设计](/architecture/forgejo-module-design)，剩余工作与明确排除项见
[Forgejo Module 实施计划](../dev-docs/plans/archived/forgejo-module.md)。

本轮 `release` 验收范围为 PostgreSQL、amd64、LLNG/Casdoor 浏览器登录、IAM-down、
HTTP/SSH clone/push、LFS、Package 和备份恢复。首发基线为 17.0.1，不要求未发布开发版本兼容；
存在已发布旧版本后，再执行相应升级回滚 E2E。ARM64 经用户确认延期，不阻止本轮 amd64 结算，
也不能据此宣称 ARM64 已实测。纯代码托管与 Actions 按 R-054 分组结算，当前证据见实施计划。

## compute 镜像配置冻结

镜像配置改为结构化对象：Forgejo 为单对象，AI Agent 为 runtime→对象映射。Core 通过显式
`spec_from` 投影，在 Hook calculate 前解析。运行时容器只接收冻结摘要：Forgejo 读取租约
allowlist，AI Agent 读取 JSON 镜像绑定。Agent Hook 使用与 manifest 参数一致的
`AI_AGENT_AGENT_RUNTIMES`，Compose 向 orchestrator 映射为 `AI_AGENT_RUNTIMES`。本轮未引入新依赖。

Incus 的 `image_architecture` 必须显式描述目标 daemon。ensure 在登记信任前检查租约 project
中镜像的 fingerprint、架构与类型；缺失时只从匹配冻结引用的本地供给导入并重新读回，没有
相同字节则失败，不查询 alias 或在 apply 中重建。发布侧烘焙和导入已有实验候选验证，但
正式签名发布及完整 Runner engine/one-job 仍未验收。快照及回滚语义见
[compute 契约](../../../contracts/compute/docs/technical.md)。

## 租约命名密钥生命周期

Core 已接入独立的 32 字节 compute `LEASE_SECRET`，与客户端证书分开生成和复用。Deployment 与
resource state 只保存引用；消费者接收敏感 base64 投影，备份恢复保留同一密钥，不参与凭据轮换。
详见 [compute 生命周期契约](../../../contracts/compute/docs/technical.md#独立租约命名密钥)。
专属轮换命令和生产 HTTP 发布仍待实现。

## 失败补偿仍计入 scope 配额（2026-09-22）

controller 在同一轮调和中，根据 provisioning 后实际保留的工作记录更新 scope 名额。
引擎准入失败、创建结果未确认或退役尚未完成，都不能仅因为调用返回错误而释放名额；
确认补偿并移除记录后才释放。这与下一轮从持久状态重建配额的口径一致，避免每 scope
限额为 1 时，一轮内因连续清理失败而创建两个实例。全局并发、实例所有权和重试退避不变。
回归同时覆盖失败占位、下一轮释放及补偿成功不产生虚假占位；接口替身不等于真实 one-job 验收。

## Runner API 的传输与真实兼容性门禁（2026-09-22）

controller HTTP 客户端拒绝所有重定向，避免 Basic auth、注册或删除请求离开已获批 scope 的
`actions/runners` 路径。成功的队列响应必须是一个完整、最多 4 MiB 的 JSON 可空数组；空队列
`null`（2026-09-22 在 Forgejo 15.0.7 实测观察到）与 `[]` 都归一为空数组，但截断、第二个 JSON 值
与超限响应不能当作空队列触发清理。当前固定 17.0.1 的空队列响应体是 `null` 还是 `[]` 没有单独记录；
两者都被接受，17.0.1 下 30 分钟空闲门禁的 120 次真实队列请求无调和错误（实施计划 §17.3）。传输与解析错误使用固定消息，保留调用方
取消身份，但不回显 endpoint、工具响应或私密错误文本。未知 JSON 字段仍允许，以兼容 API 扩展。

`test-env/scripts/server-forgejo-runner-api-e2e.py` 在指定的可销毁 QEMU VM 中，以普通用户
启动独立、仅监听回环地址的 Forgejo / SQLite，版本由 `--forgejo-version` 指定且须与夹具自报版本一致；
VM 内需有 `git`（Forgejo 迁移需要）。共享生产客户端实际访问 repo/org 两种
scope 的 jobs/create/delete，脚本独立读回 registration 已清空。一次性账号密码不放入命令参数，
测试配置为私有文件；这不是站点管理员权限收敛、生产数据库矩阵或真实 one-job 验收。
该脚本在 15.0.7（2026-09-22）通过，并于 2026-12-06 在固定版本 17.0.1（官方 rootless 镜像内的静态二进制，
测试服务器上的一次性 QEMU VM）重跑通过：两种 scope 均通过，事后确认 registration 已清空。17.0.1 空队列
响应体的具体形式仍未单独记录。

## Runner token 读取前的引擎准入（2026-09-22）

共享客户端的 `WaitForGuest` 仅证明 guest 入口可执行，不证明 Podman 服务已就绪。新版本
`anas-forgejo-runner-start` 在创建 token 目录或读取 stdin 前，以 `runner-agent` 身份、清空的
环境和固定 guest socket 调用 Podman 的只读 info。只有命令成功且明确返回 rootless=true
才能继续；非 rootless、输出不符、超时或错误不能凭服务 active 状态代替。每次探测限制
2 秒并给予 1 秒终止宽限，最多八次、间隔七次一秒；名义等待上限 31 秒，调度开销另计。
失败返回固定错误和退出码 69，不消费 token，不启动 one-job，也不重启或放宽 engine。
已有 active one-job 的重复调用沿用原行为，不读取第二份 token。

测试执行原始 shell 文件，使用仅测试 PATH 命令在首次文件操作处截停；真实 coreutils timeout
验证挂起探测不会凭提前输出的 true 获得准入。controller 回归另外证明准入失败后的实例与
registration 补偿，以及删除失败时在队列故障之前重试持久退役。它们不是实际 Podman 或
Forgejo 工作流测试。镜像原生门禁新增 35 秒独立就绪观察和固定枚举/数字诊断；原始 journal
不进入报告，诊断不能把失败改成通过。

该变更进入新配方后须使用新 revision 构建；已归档的 `lab-r4` 字节保持不变。本轮指定主机
SSH 未能完成握手，尚未执行增强后的原生门禁，也没有把旧 engine 退出 125 的问题标为修复。

## 应用目录

人员入口在 module.yml 的 applications 声明，包含中英文文案、稳定 URL 来源、分类与权限事实。
Runner 生成七档 PNG 和 deployment 目录制品，只有显式消费目录的 IAM Module 获得共享文件。
本地认证入口的目录可见规则不保护目标 URL。原生显示限制与真实会话验收见
[目录设计](/architecture/app-catalog-design)。

### 应用图标来源

应用入口的512px PNG由 `applications.icons.source` 声明。`assets/icon-source.json` 保存官方出处、原件摘要、是否重绘及生成输入；官方原件一同保留。`node scripts/application-themes.mjs --check` 校验来源与原始/简约两套包；修改矢量后用 `--render` 重新生成，不在运行时加载SVG或下载外部图片。全站主题沿用共享应用目录，个人主题只影响门户。

## 2026-10-30：PostgreSQL、组映射与状态丢失恢复

当前候选为 `17.0.1-r1`，数据库只支持 PostgreSQL；旧 MySQL/MariaDB 明确拒绝且保留数据。
Hook 将 team 映射组及管理员组以通用 `CLAIM_GROUPS` JSON 数组交给 IAM，由 Provider 投射受信成员；
它与 `ALLOW_GROUPS` 分离，不授予应用准入，不创建目录组。LLNG 已返回实际目录组集合。
旧 `auto` 配置若已绑定 MariaDB，Core 也会依据 Resource state 或当前部署记录拒绝引擎变更，
不会把同一应用指向新建的 PostgreSQL 空库。
`oidc_group_team_map` 使用 `{"IAM组":{"组织":["team"]}}`，经 Hook stdin 传给 helper，再显式设置
`--group-team-map` 和 `--group-team-map-removal=true`。空对象清除配置；不会自动撤销已从映射中删掉
的旧 team 成员。组织/team 必须预先存在，变更在登录时发生；没有目录同步或即时撤权承诺。

常规 `Reconcile` 和 `CleanupAll` 都核对租约内 `ListManaged` 与获批 scope 的分页 Runner 列表。
实例名必须与 workload ID 的确定性名称一致；Runner 名附带由既有托管口令计算的 HMAC，绑定
scope 和租约 sandbox。已登记 workload 始终受保护，不能用孤儿扫描绕过失败的归属校验。
列表失败阻止新供给，但不阻塞已超时 workload 的回收；分页会读到空页，重复身份或超限均报错。

这一恢复路径适用于首发基线创建的 Runner；未发布实验版本不属于兼容验收范围。
未带有效归属签名的 registration 无法安全认领，保留原状；正常升级前必须保留 state 并关闭/排空 Actions。
迁移 controller 口令、sandbox 或授权 scope 前同样先排空。不要把删除 state 当成日常操作。

Forgejo Module 只调和自己的 OIDC source、恢复账号及 controller 账号，不注册业务 webhook，
不清理外部消费者的账号、token、SSH key 或 hook。消费者负责自身管理凭据的保管、审计和撤销。

## VM Runner 的 EFI 引导

VM 专用包由生成器按目标架构直接选择，不再依赖易混淆的构建器架构过滤，避免内核和引导包被静默跳过。VM 配方显式安装 Debian 签名 GRUB 和 shim，在 post-files 阶段安装 EFI/BOOT fallback 与 EFI/debian 引导文件，并按 distrobuilder 提供的根文件系统 UUID 写入 GRUB 配置。仅安装 EFI 软件包不会自动填充镜像 EFI 分区，本轮真实开机及只读分区检查已复现空引导分区。新增的签名引导依赖只用于 VM，配合现有 compute client 的 Secure Boot=true；不通过关闭 Secure Boot 绕过失败。变更必须生成新的配方和不可变制品修订，容器配方不受影响。
