# Hermes 网关和仪表盘

共享网关把 TCP 连接固定到 Core 返回的实例端点，忽略客户端提供的转发地址。Hermes 适配层仅接受本站和已配置 IAM 的 HTTPS 跳转或站内绝对路径，筛选允许的 Cookie 后保存在该会话内。

仪表盘只需要私有状态目录。Core 不为它创建文件授权配置目录，恢复时也无需为仪表盘提供文件授权回执。

Core 在开通和启动前核验绑定的 Samba Provider，通过 `inspect_application` 发送 `anas.application-access/v1` 请求。答复必须匹配部署、应用、提供方和永久身份编号，全程不创建文件申请。网关从只读登记快照恢复就绪实例，通过 Core 核验运行策略后才允许无人登录时启动。每位用户的仪表盘与网关共享单独的内部网络，只有仪表盘加入对应出口网络。

Core 为每个仪表盘使用部署时确定的 DNS 服务器，将网关使用的 CA 证书包只读挂载到 `/run/anas/ca.pem`。仪表盘通过 `SSL_CERT_FILE` 使用该证书包验证 IAM 服务。该设置也会影响读取此环境变量的其他 HTTPS 客户端，证书包需要包含这些服务所需的信任根。

跨部署保留网关时，Core 在工作区锁内重新执行 `runtime_restore`，将当前部署编号原子写入 `data/hermes/configs/controller/deployment-id`。网关只读挂载其父目录，每次查询策略或操作实例时重新读取。编号文件缺失或无效时拒绝操作。

<!-- generated:module-identity:start -->
> 状态：当前实现；对应 `0.1.0-r1` / `anas.module/v1`.
<!-- generated:module-identity:end -->

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `gateway` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-hermes:0.1.0-r1` | `proxy` | 6 |
<!-- generated:compose-topology:end -->

## 配置契约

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
