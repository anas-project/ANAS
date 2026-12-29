# `anasd` 服务配置

`anasd` 使用独立于 workspace `config.yml` 的宿主级配置。默认路径是
`/etc/anas/anasd.yml`；启动时只可用 `--config` 选择另一个绝对路径，HTTP 请求和进程环境变量都不能覆盖其中的监听、workspace、存储或证书设置。

配置文件必须由 `root` 管理。现行 root 服务仍要求权限不得宽于 `0600`，且必须是普通文件而非符号链接。为显式准备的非 root Linux 服务增加了独立读取路径：文件必须恰为 `0640`、单硬链接、root 所有、属组等于进程的实际 primary GID；从 `/` 开始逐级拒绝链接和可共享写入的祖先，并在读取后复核身份。不会因此允许服务账号拥有或修改配置，也不会自动改权限。格式是严格的单份 YAML 文档；未知字段、第二份 YAML 文档、读取期间被替换或修改以及超过 1 MiB 都会使服务拒绝启动。

```yaml
api_version: anas.console-config/v1
mode: lan
port: 8080
allowed_dns_hosts:
  - anas.example.test
console_store: /var/lib/anas/console
workspaces:
  - id: main
    path: /srv/anas
backup_targets:
  - id: local_archive
    path: /srv/anas-backups
tls:
  lego:
    base_domain: example.test
    certificate: /var/lib/anas/lego/example.test.crt
    private_key: /var/lib/anas/lego/example.test.key
    issuer: /var/lib/anas/lego/example.test.issuer.crt
    trust_bundle: /var/lib/anas/lego/anas-trust-bundle.crt
    internal_ca: /var/lib/anas/lego/anas-internal-ca.crt
    issuer_marker: /var/lib/anas/lego/.issuer
  temporary:
    certificate: /var/lib/anas/console-tls/temp-console.crt
    private_key: /var/lib/anas/console-tls/temp-console.key
    dns_names:
      - bootstrap.example.test
    ip_addresses:
      - 192.0.2.10
trusted_proxy:
  bind_address: 0.0.0.0
  port: 8443
  public_url: https://anas.example.test:9000
  allowed_source_ips:
    - 172.18.0.5
  allowed_dns_hosts:
    - anas.example.test
  oidc_issuer: https://iam.example.test:9000
  platform_admin_group: Admins
  client_ca: /etc/anas/trusted-proxy/traefik-client-ca.crt
  client_spki_sha256:
    - 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
```

示例路径只说明字段形状；lego 路径应指向当前部署实际发布的 `ANAS_TLS_*` 制品。

证书、issuer、trust bundle 和内部 CA 的 PEM 块之间允许 ASCII 空白和空行；仍拒绝非证书内容、无效块和不符合规则的重复证书，证书链与域名校验保持不变。

## 字段

| 字段 | 约束与作用 |
| --- | --- |
| `api_version` | 必须是 `anas.console-config/v1`。 |
| `mode` | `lan`（默认）或 `loopback`。这是静态策略，不随管理员、证书、IAM、Traefik、网卡或 workspace 状态变化。 |
| `port` | 固定管理端口，默认 `8080`，范围 `1..65535`；同一端口承载受状态限制的 HTTP 与 TLS。 |
| `host_actions` | 默认 `false`。显式连接已安装的 Linux anasd、固定宿主 socket 和同版本动作注册表；默认 root/root，v4 可登记固定非 root 账号用于 runtime 动作；要求至少一个 workspace、管理端口不低于 1024 和正式 version/commit 构建。不接受身份、socket 路径或处理器覆盖，也不代表 compute 已验收。 |
| `allowed_dns_hosts` | 额外允许的精确 ASCII DNS Host；不接受 IP、端口或 wildcard。数值 Host 仍必须等于该连接实际命中的本机地址。 |
| `console_store` | 审计、单向 capability state、认证与任务事件状态的绝对路径；目录为 `0700`、私有状态文件为 `0600`，且必须在所有注册 workspace 之外，避免 snapshot/backup/restore 覆盖控制面状态。 |
| `workspaces` | 服务端注册的 `id -> absolute path`；客户端 API 只提交 ID。workspace 必须已存在并包含 `.anas/`。 |
| `service_api` | 可选的服务身份授权与私有令牌文件交付配置，包含 `credentials_dir` 和 `clients`。令牌只授权显式服务 API，不映射控制台 owner；完整配置见[服务 API](/architecture/service-api)。目录必须在 workspace、备份目标之外，建议 `/var/lib/anas/service-clients`。 |
| `workspaces[].runtime_file_access_root` | 可选，由 root 管理员准确登记 `<workspace>/userdata`；宿主资源动作读取当前冻结文件声明及 root-owned receipt 后核验实际目录/身份。当前 profile 仅只读绑定 workspace/userdata，不写用户文件。旧字段不接受；浏览器/服务请求不能指定路径。 |
| `backup_targets` | root 注册的 `id -> absolute path` 备份目的地 allowlist；浏览器和 API 只能选择 ID，不能提交或覆盖宿主路径。ID 与路径都必须唯一，目标不得与 `console_store`、任何 workspace 或其他目标重叠。 |
| `tls.lego` | lego 发布的长期证书、私钥、issuer、trust bundle、独立 `anas-internal-ca.crt` 和 `.issuer` marker。`anasd` 只消费并验证这些文件，不签发长期证书。 |
| `tls.temporary` | 可选的临时自签叶证书路径和显式 SAN；至少给出一个 `dns_names` 或具体 `ip_addresses`，不做主机名、网卡或环境变量发现。文件名必须是示例中的固定名称，供显式 CLI 生成。 |
| `trusted_proxy.bind_address` / `port` | 可选的独立 TLS-only 监听器；地址必须是 IP literal，端口必须与直连端口不同。它不接受明文，也不复用直连 listener。 |
| `trusted_proxy.public_url` / `allowed_dns_hosts` | Traefik/OIDC 对外 HTTPS origin 与该 listener 接受的精确 DNS Host。`public_url` 的 Host 必须在清单中。 |
| `trusted_proxy.allowed_source_ips` | 可连接该 listener 的精确 Traefik 源 IP；不接受 CIDR、未指定地址或“全部 RFC1918”。这是 mTLS 之外的纵深限制，不能替代客户端证书。 |
| `trusted_proxy.oidc_issuer` / `platform_admin_group` | 固定、规范的 HTTPS issuer 和解析后的目录管理员组。只有 issuer+subject 稳定且属于该组的身份才映射为 `owner`。 |
| `trusted_proxy.client_ca` / `client_spki_sha256` | 验证 Traefik 客户端证书的 root-owned CA 文件，以及允许的叶公钥 SPKI SHA-256（64 位小写 hex）。CA 验证与 SPKI allowlist 必须同时通过。 |

`tls.lego` 与 `tls.temporary` 都配置时，验证通过的 lego 证书优先。每次 TLS 握手都经动态 `GetCertificate` 读取当前验证快照；新 pair 只有在私钥匹配、有效期、ServerAuth、SAN、链和 issuer marker 全部通过后才原子切换。更新失败会继续使用 last-known-good，不会回退到临时证书或扩大明文能力。

服务身份可显式登记 `runtime.instances.control`，范围必须是已有 workspace 与准确 Module 名，只授权该 Module 已冻结实例的 inspect/start/stop；不授予 Docker exec/create、宿主命令或限流池准备权限。已注册服务的停用和缩权继续在每次请求及写操作前后重查，不扩大控制台 owner 权限。

对于已由非 root 控制面准备的文件实例，root 管理进程读取当前工作区已有的私有运行状态，并锁定同一生命周期文件；目录、属主、0600 单链接文件与路径对象均需匹配，缺失或变化则拒绝。它不会创建另一套状态、自动改属主，或把实际应用 UID 改成 root。工作区路径仍来自 root 管理的注册，不由服务请求提供；这不改变 TLS 私钥必须由 root 保持0600的要求。

端口、模式、Host、workspace、store、受信代理、TLS 路径和服务凭据目录在 `anasd` 启动时固定，修改后必须重启。服务 API 每次鉴权与令牌维护会重新读取宿主配置中的客户端启用状态与授权范围，缩权或停用立即用于下一次请求；配置读取失败拒绝服务请求。证书路径指向的直连服务证书制品也是例外：进程会在后续 TLS 握手重新校验并热切换，无需重启。

`backup_targets` 的路径会在启动时清理并检查可解析的符号链接边界；直接路径或解析后的路径只要与控制面、workspace 或另一备份目标互相包含，服务就拒绝启动。HTTP 的 capability、plan、list 与终端 descriptor 响应公开目标 ID，不把 root 配置路径当作请求输入；只有执行 CLI 所必需的服务器生成 descriptor `argv` 会包含已注册的规范路径。

以 root 运行、开启 `host_actions` 且 `anasd.yml` 未配置 `tls.lego` 的 LAN 控制台，会在首次部署的配置保存成功后登记工作区和应用基础域名并重启一次。登记写入 `console_store/gopeed-bootstrap.json`，不修改 `anasd.yml`，是否选择 Gopeed 都会执行。此后每次启动都从 `<workspace>/data/lego/certs/certificates` 加载 Lego 证书，并接受 `anas.<base_domain>`。请保持 `host_actions` 开启，否则登记不生效。之后在 `anasd.yml` 配置 `tls.lego` 时，以该配置为准。

手工配置 `tls.lego` 时，`allowed_dns_hosts` 不会从 `tls.lego.base_domain` 自动派生。完整级直连应使用 `anas.<base_domain>`，管理员必须同时把该名字加入 `allowed_dns_hosts`，并确保客户端 DNS 能解析到 NAS。lego leaf 必须同时覆盖 `<base_domain>` 与 `anas.<base_domain>`；长期 CA/ACME 流程不得为管理面向 `ca.sh` 增加 `IP:` SAN。需要按 IP 使用 TLS 时，只能在 `tls.temporary` 中显式声明短期自签证书的具体地址。

所有 TLS 制品都必须是 root-owned 普通文件且不能是符号链接。私钥不得对 group/others 开放，其他证书、issuer、trust bundle、internal CA 与 marker 不得由 group/others 写入，任何制品都不得带执行位；CLI 生成的临时 cert/key 均为 `0600`。issuer marker 只接受精确的 `internal` 或 `acme`（可带一个换行）。内部 CA 必须是当前有效的单个自签 CA，并包含在 trust bundle 中；服务证书切换为 ACME 后仍保留它供客户端下载。

last-known-good 只保存在当前 `anasd` 进程内；服务重启后仍必须从磁盘验证出至少一个候选证书。没有有效候选时 TLS 握手失败，但明文 HTTP 仍只按当前 console state 和路由 allowlist 处理，不会因此开放额外能力。

## systemd 权限边界

初始化新工作区时使用 `0700`。每用户实例管理要求工作区归非 root 工作区用户所有。部署器以 root 身份创建的 `.anas/state/lock` 只允许是 root:root、`0600`、单链接的空普通文件。其他受管文件仍须通过工作区属主检查。不要递归更改业务数据目录的属主。

### 宿主动作队列（代码已接线，实机验收待完成）

`host_actions: false` 时不启动宿主动作队列、不暴露宿主动作 HTTP 路由，现有 root 部署保持原行为。
显式开启后，`anasd` 在 HTTP 监听前启动同进程的 `HostActionService`，复用原 `console_store`、
执行租约、授权存储与审计；队列就绪后才装配接口。固定宿主 socket 缺失、
非 Linux、开发版本或未登记身份均不能开启这条路径。v3 为 root:root 0600；v4 显式登记
服务 UID/主 GID，socket 为 root:登记组 0660，非 root 仅能使用 runtime 动作及本人结果查询，
工作区必须登记且归服务 UID 所有。Incus 仍 root-only，不核验调用方属于哪个 systemd 单元。配置开关不证明
Incus 或 compute ready。

新增接口为 `POST /api/v1/workspaces/{ws}/host/actions/incus.status`，只接受空 JSON 对象 `{}`
（最多 4096 字节），不接受 query、路径、命令、密码、UID 或任意 parameters。它只在 `full`、
TLS、已认证 owner 下可见，直连与受信代理使用同一队列；沿用各自的会话、Origin 和 CSRF 检查。
`Idempotency-Key` 必填：相同请求重试返回原 job，等价的在途请求合流；与其他 workspace 或
冻结版本冲突时返回不泄漏其他 job ID 的 `409`。`202` 和 `Location: /api/v1/jobs/{id}` 表示
已经入队，不表示执行成功。结果通过既有 job 查询读取；执行不依赖请求或 SSE 连接存活。

仅排队中的预检允许显式取消，运行中的预检取消返回 `409`，不编造 cancelled。入队、开始前和
终态提交前重新核对持久化 actor；本地 owner 任务不因浏览器退出而撤销。代理任务只根据当前
配置的 issuer/group 和仍有效的本地代理会话判断，不续期、不保存 Cookie，也不声称实时查询 IdP。
旧 running 宿主 job 的启动恢复复用既有 `daemon_restarted` 持久阻断，关闭配置也不会抹掉阻断。

安装、配置、登记和卸载分别通过 `POST /api/v1/workspaces/{ws}/host/actions/incus/{phase}/plan`
与对应 `/apply` 入队；`POST .../host/actions/confirm` 从同一 actor/workspace 的已完成计划签发
一次性确认。原始 token 不进入共享任务或审计；有效期从原计划起算五分钟，过期必须重新计划。
执行前还会独立 Claim 并检查实际参数与当前宿主状态，不能把入队成功当成真实操作成功。

`/api/v1/system` 分别公开 `host_actions.incus_status` 与 `incus_provision` 的入口能力。维护页面
只在相应能力存在时显示操作，提供类型化选项和服务端计划，不要求粘贴 token 或参数 JSON；
刷新过期计划后必须重新勾选确认。CLI 的预检/计划/确认/执行命令使用同一 HTTPS 服务和 job，
会话及执行确认请求只从 stdin 输入；`anas host actions` 仍仅是本机编译清单。

**不再要求迁移为非 root anasd，也不放宽 TLS 私钥的 root-only 策略。** 安装器已打包并安装
同版本 hostd、固定 socket/service 与连接策略；Incus 控制连接由 configure 改为直接监听控制网桥网关，
不再有转发程序（2026-09-30）。升级/卸载前检查活动宿主动作并停止准入；操作未排空或
服务停止失败时，不覆盖可执行文件。真实 Linux/systemd/Incus 安装链尚未验收，不能仅以开关
或本机测试通过将开发实现作为生产支持承诺。

### 当前默认服务

Linux 系统服务使用 systemd 默认的 root 身份。不要额外指定 User 和 Group。在测试机上，显式指定 root 并启用系统调用过滤会导致服务无法切换部署账户。启用 Gopeed 自动登记的工作区由 anasd 持锁，使用登记的非 root 所有者执行包含 Gopeed 的 apply。该进程及其 Hook 保留 `CAP_CHOWN`、`CAP_DAC_OVERRIDE` 和 `CAP_FOWNER`，用于创建 Module 声明的其他属主目录，以及读写此前由 root 部署留下的文件。临时目录登记文件始终归 root 所有。该账户必须已有 Docker 组权限。部署进程读取临时只读模块副本，重新核验计划，完成后清除副本。配置与私有状态文件使用工作区账户，保留原有私有权限。

正式 Release 的 `anasd.service` 设置 `UMask=0077`、
`NoNewPrivileges=true`、`ProtectSystem=strict`，并把默认可写范围限制为控制面状态、标准
workspace 与备份根：`/var/lib/anas`、`/srv/anas`、`/srv/anas-backups`。其他 workspace 或
backup target 用 `sudo anas console register WORKSPACE` 登记时，ANAS 按 `workspaces` 与
`backup_targets` 重新生成 `/etc/systemd/system/anasd.service.d/50-anas-workspaces.conf`，只为
这些精确目录扩展 `ReadWritePaths`，然后重启 anasd；该文件由命令生成，不要手改。手工编辑
`anasd.yml` 登记其他路径或改用其他 console store 时，管理员须自行写 drop-in。不能通过移除
`ProtectSystem` 把整台主机重新变为可写。

主目录在服务内只读（`ProtectHome=read-only`），因此控制台发起的 Module 更新/同步任务把包缓存写到
systemd 管理的 `/var/cache/anas/modules`（`CacheDirectory=anas`，并设置 `ANAS_MODULE_CACHE`）。
命令行以 root 运行时仍使用 `~/.cache/anas/modules`；两处缓存的 Module 视图对服务都可读。

确认 ledger 由 `RuntimeDirectory` 在 `/run/anas/confirmations` 准备，权限 `0700`，同一次开机内重启
保留确认消费记录。hostd 的调用记录在它自己的 `/var/lib/anas-hostd/invocations`，保留 30 天。执行实际软件包
和账户/网络动作的 `anas-hostd` 单元另有 `/etc`、`/usr`、`/var`、`/run` 与私有临时目录的写权限；
它是经具名动作、确认、审计和资源归属约束的完整 root 执行器，不是 DAC-only 沙箱。

root 身份不是低权限沙箱。`anasd` 需要读取 root-only TLS 私钥、修改 workspace 中的配置、
deployment、快照与备份制品，并可连接 Docker socket。Docker socket 本身允许创建特权容器、
挂载宿主路径，实际权限近似 root；能替换 workspace 内容或 TLS 私钥的主体也能控制服务输出或
管理入口。因此这些路径、`/etc/anas/anasd.yml` 与 `/var/run/docker.sock` 的访问权必须只授予
受信任管理员。unit 的写路径限制是误写防护，不是对恶意 root 或 Docker 管理员的安全边界。

安装器首次创建 root-owned `0600` 配置，升级时保留其内容，只更新二进制和 unit。卸载默认保留
配置、workspace 与 console state；`--purge` 也只删除服务配置和源偏好，不删除状态或用户数据。

## 监听与引导风险

`lan` 会绑定 `0.0.0.0`，并在系统支持时绑定 `[::]`。它表示全部接口，不是“识别出的局域网”：Wi-Fi、VPN、容器网桥和公网接口都可能被包含。首次引导明文 HTTP 不具备机密性或抗主动劫持能力；接口隔离和防火墙由管理员负责。这是 NAS 启动后可立即从同网设备访问的已接受产品边界。

管理界面随 `anasd` 二进制嵌入，不需要单独部署 Web 服务。`bootstrap` 状态下，根路径可从直连明文 HTTP 或 TLS 加载主界面；`enrollment` 的 HTTP 根路径显示只读 DNS 指引，点击确认后进入 HTTPS。仅 `full` 的无凭据 HTTP 根路径直接跳转到规范 HTTPS origin。TLS 根路径加载主界面。固定的 `/emergency` 页面使用不依赖 Vue 的独立小包，可在主 SPA 损坏时执行最小健康检查；它遵循相同的 state、transport 与直连 listener 限制，不是认证绕过入口。

不接受该边界时，把 `mode` 设为 `loopback`，仅绑定 `127.0.0.1`/`[::1]`，并使用 `ssh -L`。也可在当前 SSH 会话显式执行：

```bash
sudo anas console tls --self-signed
```

该命令只使用 `tls.temporary` 中声明的 SAN，打印临时证书与 SPKI 的 SHA-256 指纹，并同时签发一个默认 20 分钟的 bootstrap token。也可单独执行 `sudo anas console token --ttl 20m`；允许范围是 15—30 分钟。原 token 只显示一次，服务端只保存 SHA-256 摘要，重新签发会撤销旧 token 和旧 bootstrap session。`anasd` 重启不会撤销 bootstrap session。会话最长 2 小时，空闲 30 分钟后失效。由该会话发起的 Module 更新或部署运行期间，`anasd` 每分钟自动延长空闲期限，关闭页面也有效；任务结束后重新按 30 分钟计时。从兑换 token 起 2 小时的上限不变，到期后任务继续运行，可重新签发 token 接回。会话只在兑换 token 的来源地址有效。改用其他 IP、主机名或 HTTPS 地址时，须由原页面跳转，或重新签发 token。进入 `enrollment` 后，该命令只能签发同一 transaction 的恢复 token，路由仅含 system/CA、job/events 与 handoff；不会重新开放 config、plan 或 apply。进入 `full` 后拒绝再签发 bootstrap token。

`anasd` 已持久化 `bootstrap → enrollment → full` 单向状态。验证通过的 lego `internal` 或 `acme` 证书会把 `bootstrap` 原子推进到 `enrollment`；临时自签证书不会改变 capability state。首次部署成功后，浏览器通过已认证的会话获取目标 HTTPS 地址，显示 DNS 指引，用户确认可以访问后才在旧 origin 用受限 bootstrap session 签发一次性 handoff，再以顶层 form POST 到 `https://anas.<base_domain>:<port>` 兑换 Secure enrollment session；服务端把 handoff 绑定到源/目标 origin 和该 TLS 连接握手时实际选中的证书 SPKI。直连管理 TLS 禁用 session resumption，确保每条连接都实际选择证书并记录该 SPKI。exchange 成功时设置 HttpOnly session Cookie 和同源 SPA 可读的独立 CSRF Cookie，并以 `303` 回到目标 origin 根路径，不在 URL 或 JSON 暴露 CSRF。创建首个 owner 时，CSRF Cookie 必须与 `X-CSRF-Token` 精确相等且通过服务端 session digest 校验；成功响应删除 enrollment session、CSRF 和 bootstrap Cookie。创建首个本地 owner 与撤销全部引导凭据、进入 `full` 使用可恢复事务；WAL 持久化后，即使浏览器断开也会在独立有界 context 中完成提交或回滚仲裁。整个流程不开放 CORS。enrollment 明文/TLS 可下载已验证的公开 `anas-internal-ca.crt`，enrollment/full 明文根路径只跳到上述规范 HTTPS origin；跳转不使用请求 Host、query、Cookie、Authorization 或 body。首次 config/plan/apply 与 full 直连本地 step-up HTTP 路由已经开放；完整级受信代理 listener 通过 mTLS、精确源 IP、固定身份头和 OIDC session 提供同一能力。本地登录、引导、注册与应急 UI 在受信代理源始终返回 `404`。

## Traefik / OIDC 受信入口

启用 `oauth2_proxy.console_proxy_enabled` 后，Module 会发布 `anas.<base_domain>` 路由、现有 `ANAS_FORWARD_AUTH_*` 中间件，以及名为 `ANAS_CONSOLE_MTLS` 的 Traefik `serversTransport`。oauth2-proxy 仍是 OIDC 客户端；`anasd` 不做 OIDC discovery、code exchange，也不接收 IdP 密码。它只在独立受信 listener 上消费 ForwardAuth 验证后生成的固定七个身份字段，并拒绝重复、逗号歧义、issuer/subject 缺失或不匹配的字段；直连 listener 会无条件剥离这些 Header。

Traefik Hook 为每个命名 transport 在 Secret Store 生成稳定的专属 CA 和客户端证书，将 CA 公钥、客户端 cert/key 与 SPKI 摘要投影到 Traefik 专用 runtime `dynamic/client-identities/ANAS_CONSOLE_MTLS/`；CA 私钥不投影。`anasd` 配置中的 `client_ca` 与 `client_spki_sha256` 必须取自该身份。将 CA 公钥复制到稳定的 root-owned `0600` 路径后再启动服务。当前 M1.5 尚未由安装器自动完成这一步；不要把 lego 服务端 CA、普通路由 TLS 或仅来源 IP allowlist 当作代理身份。

`allowed_source_ips` 必须填 Traefik 容器当前连接宿主时使用的单个精确地址，可通过 `docker inspect` 核对 `anas_traefik` 的网络地址。Docker 重建导致地址变化时，先更新 root-managed 配置并重启 `anasd`；请求在 mTLS 通过前不会进入 HTTP handler。代理高危操作只接受不超过 5 分钟的 OIDC `auth_time`，签发的 StepUpProof 还绑定 issuer、subject、动作/计划、一次使用和短 TTL；过旧时要求用户回到 IdP 重新认证，不回退到本地或 IdP 密码输入。

随时运行以下命令记录两个入口；它不依赖控制台页面：

```bash
sudo anas console status
```

`Direct recovery (local owner)` 是 IAM 故障时的直连恢复地址，`Traefik / OIDC` 是日常代理地址。控制台访问页也显示两者，但代理源上的直连地址仅为不可点击文本，不会发布本地账号 fallback 链接。

`anasd` 还会在开放监听器前验证或创建 `console_store/jobs.jsonl`，并在整个进程生命周期独占 `jobs.execution.lock`。只有取得该租约的 daemon 才执行启动恢复并把遗留 `running` 任务标记为 `interrupted`；第二个 daemon 会在恢复和监听前失败，不会改写首个 daemon 的活动任务。未变化的稳态读取复用已验证状态；同进程协作 Store 的追加只有在有界 receipt 链完整时才增量校验新 tail，跨进程或其他来源不明的增长会保守地全量重验。所有受支持任务/事件 writer 都必须经 `consolejobs.Store`/`jobs.lock`。调用方导致的 record/批次超限返回输入错误而不会毒化 Store。job journal 会在预计大小跨越内部 64 MiB 边界时评估 prospective state 的实际可回收量；达到收益门槛时写入带 generation、counts 和 SHA-256 seal 的分块 checkpoint，经 temp fsync、原子 rename 与目录 fsync 后才截断旧 inode。已打开且发现 canonical inode 换代的旧 Store 必须在 `jobs.lock` 下全量验证，只接受带完整 seal、更高 generation 且相对已验证状态无回退的 checkpoint，再切换到新 FD；receipt 不跨 inode。

审计独立使用 `audit.jsonl`、固定不换代的 `audit.lock` 与 reserved temp path `audit.jsonl.compacting`。首次初始化先持久化 checksummed pristine lock slot，其中固定 StoreID、携带当次策略且 generation/sequence/prune 均为 0、没有 commit time，再 fsync 匹配的 journal header；首次非零策略随后固定。空 lock 可配对既存空 journal，兼容旧格式时也可配对可明确识别为旧 Event 编码、没有完整 record 的单条残尾；首槽 torn 且无有效 revision 时只可配对精确空 journal 并重写 revision 1，或在 journal 完整验证为旧 Event-only 格式时按其既有水位/commit time 重试首次 metadata 迁移。已有有效 pristine 首槽时，仅可用原 StoreID/策略补完既存空或可证明同 StoreID 的规范 partial header。完整 envelope header 却没有有效 metadata 必须拒绝；非空 torn 首槽配任何 partial journal 也必须拒绝且不得截断。锁元数据位于两个固定 512-byte slot，每槽带递增 revision 与覆盖 revision/metadata 的 SHA-256；更新交替 `WriteAt` 且永不 truncate。恢复选择最高完整有效 revision，最新槽 torn 时回退旧槽，初始化完成后两槽均无效则 fail closed；旧单行 metadata 迁移到双槽期间若新槽 torn，也会回退仍完整的旧前缀。metadata 后续记录 generation、`last_sequence`、`pruned_through` 与 `last_recorded_at`；每个新已确认 append/compaction 在解锁和成功返回前更新。journal 已持久而 metadata 尚旧是允许的后续 crash window：Open 完整验证其为同 lineage 前进状态后写新槽追平；journal 缺失/空、相对 metadata 回退，或固定后的 policy mismatch 均 fail closed。`audit.Writer` 按 Writer commit time 淘汰连续 sequence 前缀，调用方 occurrence timestamp 不参与判断；旧 Event-only journal 以 inode mtime 作为 legacy `recorded_at` 并在首次 append 强制迁移，其他自动换代只在 obsolete history 与实测收益均达标时发生。checkpoint 封存 lineage、水位、event count、retained `recorded_at` 与 SHA-256 seal，拒绝时间倒退并要求 snapshot begin/end time 精确相等；temp fsync、原子 rename 与目录 fsync 后才确认换代并截断旧 inode。旧 Writer 只在锁内接受同 lineage、更高 generation 且 retained event/水位无回退的替代。尚未尝试 rename 且 temp 清理完全成功的取消不毒化 Writer，其他歧义或持久化故障 fail closed。rename 前中断留下的安全 temp 由下一次锁内 Open/Compact 清理；symlink、hardlink、权限过宽或非普通文件不删除并 fail closed。完整行按 2 MiB 上限有界拒绝，调用方超限不毒化 Writer，ENOSPC 保留底层原因并 fail closed。能无视锁篡改 root-owned `0600` journal 的本地 root 等价进程不在该威胁模型内。

当前 `anasd` 仍调用无破坏性保留默认的 `audit.Open`：`MaxEvents=0` 与 `Retention=0` 表示相应淘汰维度关闭，服务配置也尚无覆盖字段。也就是说 crash-safe retention/compaction 机制已经具备，但生产保留值、周期 `Compact` 维护与 `GET /api/v1/audit-events` 查询仍待接线；接线时 daemon 与 CLI 的全部协作 Writer 必须使用相同 Options。在这些产品值冻结前不会暗自删除审计历史。

`GET /api/v1/jobs`、`GET /api/v1/jobs/{id}` 与 `GET /api/v1/jobs/{id}/events` 提供脱敏后的只读任务历史和 SSE 重放；bootstrap 与 enrollment 状态中的恢复凭据只能读取同一 transaction 创建的任务，full 状态的本地 owner 只能读取已注册 workspace 的任务。SSE 支持严格的 `Last-Event-ID`、事件缺口 `410`、heartbeat、逐次写期限和进程级连接上限；每个 replay batch、poll 与 heartbeat 边界都会以当前状态重做 session 和对象授权且不延长 idle TTL，失权后静默关闭。terminal job 会先排空最终事件再关闭，携已追平 `Last-Event-ID` 的重连返回 `204` 以停止浏览器 `EventSource`。任务创建与执行路由尚未开放。
