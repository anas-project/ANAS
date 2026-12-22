# Hermes 仪表盘适配

开发中的 Linux amd64 模块。隔离客户机已验证两名用户分别通过网关和仪表盘登录。已验证空工作区恢复、客户机重启和目录撤权。完整安装验收仍在进行。

- 用固定的 Hermes v0.22.6 提交 `f0d94882e89ab8d4098b5bb2f166adfb9ee0a0ab`，在上游根目录执行 `patch -p1` 应用 `patches/0001-bind-dashboard-owner.patch`，再应用 `patches/0002-single-dashboard-provider.patch`、`patches/0003-dashboard-startup.patch` 和 `patches/0004-dashboard-secure-cookies.patch`。由 Core 为每个实例写入 `ANAS_INSTANCE_OWNER`，取值为已核验的永久身份编号。缺失时拒绝登录。上游核验签名、颁发者、受众和有效期后，补丁再检查 `sub`，同样覆盖已有会话和刷新。
- `config.Registration` 为整个 Module 生成一个公共 OIDC 客户端。网关使用 `/oidc/callback`，应用使用 `/auth/callback`。仅启用上游的 self-hosted 身份提供方。
- `gateway.New` 接收固定实例端点。调用方须持有本人的生命周期租约直到响应或升级连接结束。网关只在同一浏览器会话内保存指定的应用 Cookie，私网 HTTP 不改变公开 HTTPS 地址要求的 Secure 属性。IAM 通知、会话过期和退出均使它们失效。

在仓库根目录运行 `go test -race ./modules/hermes/... ./internal/userinstance/auth`。在已安装上游仪表盘测试依赖的环境中，将 `HERMES_SRC` 指向应用补丁后的上游根目录，运行下面的身份核对测试。

```sh
PYTHONPATH="$HERMES_SRC:$HERMES_SRC/tests/plugins/dashboard_auth" python -m pytest -q modules/hermes/patches/test_owner.py modules/hermes/patches/test_dashboard.py
```

正式验收范围和结果见[每用户实例计划](../../dev-docs/plans/user-instances.md)。

网关处理请求时获取实例租约，所有者、端点或部署代次变化时丢弃仪表盘会话。Core 已有生成独立内部网络、出口网络和检查成员的代码。镜像启动脚本 `patches/dashboard.py` 要求唯一的实例内网地址和固定公共客户端，解析失败就停止启动。`config.InstanceTemplate` 从 IAM 绑定取得颁发者并检查撤权事件。容器内运行 `dashboard.py --health` 检查专属地址的 `/api/health`，仅当 `ok` 和 `auth_required` 均为真时通过。状态目录和 HOME 使用 `/opt/data`。两套真实仪表盘容器已通过网络隔离与测试网关重连检查。启动时显式注册模板指定的 OIDC 提供方。完整登录链仍待实测。

从仓库根目录运行 `docker build -f modules/hermes/Dockerfile.dashboard modules/hermes` 构建 Linux amd64 候选镜像。使用固定的 v0.22.6 镜像摘要，并在应用补丁前核验四个文件的 SHA-256。在部署主机上为该镜像设置标签 `ghcr.io/anas-project/anas-hermes-dashboard:0.1.0-r1`，自定义镜像仓库时同步替换前缀。网关由 Compose 单独构建。

<!-- generated:module-facts:start -->
| 项目 | 值 |
| --- | --- |
| Module | `hermes` |
| 版本 / revision | `0.1.0-r1` |
| 状态 | `developing` |
| 类别 | `app` |
| 运行时 | `compose` |
<!-- generated:module-facts:end -->

<!-- generated:localization:start -->
## 时区与语言 / Timezone and language

> 本节由 `localization.yml` 生成；请勿手工编辑。 / Generated from `localization.yml`; do not edit manually.

- Module version / 版本：`0.1.0-r1`（reviewed 2026-12-20）
- Timezone / 时区：`utc` — The gateway persists absolute revocation times.
- Language scope / 语言范围：Gateway recovery confirmation
- Selection / 选择方式：`fixed`
- ANAS global defaults / 全局默认：`default_language=not_consumed`; `default_locale=not_consumed`
- Upstream format / 上游格式：none
- Fallback / 回退：Recovery confirmation is currently in Simplified Chinese.
- Supported languages / 支持语言（1）：`zh-CN`

Evidence / 证据：

- [0.1.0 — modules/hermes/service/main.go](https://github.com/anas-project/ANAS/blob/master/modules/hermes/service/main.go)
<!-- generated:localization:end -->

## 所有可用配置参数

| 路径 | 类型 | 约束 | 默认值 | 默认来源 | 环境变量 | 输入必填 | 必须解析 | 敏感 | 可编辑性 | 影响 | 作用 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `hermes.budget_mib` | int | `>= 1` | — | — | `HERMES_BUDGET_MIB` | 是 | 是 | 否 | 是 | `container_recreate` | 网关与所有运行实例的内存总预算，单位 MiB。 |
| `hermes.controller_mib` | int | `>= 1` | — | — | `HERMES_CONTROLLER_MIB` | 是 | 是 | 否 | 是 | `container_recreate` | 共享网关内存上限，单位 MiB。 |
| `hermes.cpu_millis` | int | `>= 1` | — | — | `HERMES_CPU_MILLIS` | 是 | 是 | 否 | 是 | `container_recreate` | 每个仪表盘的 CPU 上限，1000 表示一个核心。 |
| `hermes.domain_prefix` | string | `length: 1..63`; `pattern: ^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$` | `hermes` | `static` | `HERMES_DOMAIN_PREFIX` | 否 | 否 | 否 | 是 | `container_recreate` | 仪表盘域名前缀。 |
| `hermes.file_access_interface` | enum (`local_posix`) | — | `local_posix` | `static` | `HERMES_FILE_ACCESS_INTERFACE` | 否 | 否 | 否 | 否：`` | `immutable` | 使用 Samba 核验应用组，不申请文件挂载。 |
| `hermes.iam_protocol` | enum (`oidc`) | — | `oidc` | `static` | `HERMES_IAM_PROTOCOL` | 否 | 否 | 否 | 是 | `container_recreate` | 网关和仪表盘共用的登录协议。 |
| `hermes.idle_seconds` | int | `>= 1` | `600` | `static` | `HERMES_IDLE_SECONDS` | 否 | 否 | 否 | 是 | `container_recreate` | 选择空闲停机后，无活动请求的等待秒数。 |
| `hermes.max_running` | int | `>= 1` | — | — | `HERMES_MAX_RUNNING` | 是 | 是 | 否 | 是 | `container_recreate` | 同时运行的仪表盘数量上限。 |
| `hermes.max_users` | int | `>= 1` | — | — | `HERMES_MAX_USERS` | 是 | 是 | 否 | 是 | `container_recreate` | 最多登记的用户数。 |
| `hermes.memory_mib` | int | `>= 1` | — | — | `HERMES_MEMORY_MIB` | 是 | 是 | 否 | 是 | `container_recreate` | 每个仪表盘的内存上限，单位 MiB。 |
| `hermes.revoke_seconds` | int | `>= 1` | — | — | `HERMES_REVOKE_SECONDS` | 是 | 是 | 否 | 是 | `container_recreate` | 一次撤权停机请求的超时秒数。 |
| `hermes.service_api_credentials_dir` | string | `max length: 4096`; `pattern: ^/[^\r\n]*$` | — | — | `HERMES_SERVICE_API_CREDENTIALS_DIR` | 是 | 是 | 否 | 是 | `container_recreate` | 只读挂入网关的服务凭据目录。 |
| `hermes.service_api_url` | string | `max length: 2048`; `pattern: ^https://[^/?#]+/?$` | — | — | `HERMES_SERVICE_API_URL` | 是 | 是 | 否 | 是 | `container_recreate` | 网关访问 anasd 的 HTTPS 地址。 |
| `hermes.service_api_workspace` | string | `pattern: ^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$` | — | — | `HERMES_SERVICE_API_WORKSPACE` | 是 | 是 | 否 | 是 | `container_recreate` | 服务身份获准控制的工作区编号。 |
