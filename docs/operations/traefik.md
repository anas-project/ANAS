# Traefik 运维

Traefik 是 ANAS 的 HTTPS 入口。当前 Module 使用 Traefik `3.7.10`，依赖 `lego` 提供证书；Traefik 自身不运行 ACME challenge。

## 请求路径

```text
客户端 -> 主机 TRAEFIK_BASE_PORT -> Traefik https entrypoint
       -> Docker provider 或 file provider 路由 -> 目标服务
```

默认端口是 `9000`，容器内外使用同一端口。Dashboard 默认地址为：

```text
https://traefik.<base_domain>:9000
```

如果将 `base_port` 改为标准 HTTPS 端口 `443`，URL 可以省略端口。

## 配置

```yaml
modules:
  lego:
    config:
      dns_provider: cloudflare
  traefik:
    config:
      base_port: 9000
      domain_prefix: traefik

global:
  base_domain: nas.example.com
  email: admin@example.com

secrets:
  cloudflare_dns_api_token: replace-me
```

`lego` 通过 DNS-01 获取通配符证书，并将证书目录只读挂载给 Traefik。DNS 厂商凭据属于 Secret，不应提交到仓库。修改 `base_port` 或 `domain_prefix` 会重建 Traefik 容器及相关路由。

Traefik 容器每 5 秒检查证书变化，校验新证书与私钥匹配后自动更新并重载 TLS 配置；还需等待 file provider 的配置处理时间。首次签发较慢、内部证书切换到公网证书或后续续签时，无需手工重启 Traefik。证书缺失、过期或更新尚未写完整时保留上一次可用配置。升级旧部署时需同时部署 Lego 的有效公网证书保留修复和 Traefik 的自动重载修复。

Dashboard 使用托管的 `primary` BasicAuth 账号，固定实际用户名为 `admin_traefik`。
用户名由 ANAS 管理，不能通过全局模板、Module override、`config.yml` 或命令修改；
`primary` 是 CLI 使用的逻辑账号 ID，不是用户名。密码由 Secret Store 生成，不能通过
argv、`config.yml` 或顶层 `env` 输入。

```bash
anas admin local credential traefik -w /srv/anas
anas admin local rotate traefik --prompt -w /srv/anas
```

Traefik 的活动 file-provider 文件只保存 bcrypt 校验值，不保存明文；轮换通过候选密码
生成新校验值，再以候选 BasicAuth 请求真实 Dashboard，验证后提交 Secret，失败则恢复旧配置。

## 路由来源

同一 Traefik Docker 网络中的容器使用 Docker labels 声明路由。Traefik 只发现显式设置 `traefik.enable=true`、匹配当前 ANAS 实例 label 且接入当前 Traefik 网络的容器。

host 网络、Docker 外进程或只能按地址访问的服务使用 file provider。Module 通过以下环境变量发布路由：

```text
ANAS_TRAEFIK_ROUTE__<NAME>__RULE          必填，Traefik 规则表达式
ANAS_TRAEFIK_ROUTE__<NAME>__URL           必填，上游地址
ANAS_TRAEFIK_ROUTE__<NAME>__MIDDLEWARES   可选，逗号分隔
ANAS_TRAEFIK_ROUTE__<NAME>__ENTRYPOINTS   可选，默认 https
ANAS_TRAEFIK_ROUTE__<NAME>__TLS           可选，默认 true
```

这些变量是 Module 间契约，不建议用户在普通配置中手写。开发 Module 时，发布方还必须在 `config.exports` 中声明 `ANAS_TRAEFIK_ROUTE__*`。

## 安全边界

- Docker socket 以只读方式挂载，但仍具有很高的宿主机可见性；只允许受信任的 Traefik 镜像访问。
- 不要关闭 Dashboard 的 BasicAuth，也不要将真实密码写入公开配置示例。
- `DOCKER_SOCKET_PATH` 可通过顶层 `env` 指向兼容 socket；这是高级宿主机设置，不是 Module 参数。
- 防火墙只需放行实际使用的入口端口。默认 `9000` 不是 `80/443`。

## 排查

```bash
anas status -w /srv/anas
docker logs anas_traefik
```

按以下顺序检查：

1. 域名是否解析到 ANAS 主机，访问 URL 是否包含非标准端口；
2. `lego` 是否成功生成证书，证书目录是否已挂载；
3. 目标容器是否接入当前 Traefik 网络并带有实例 label；
4. file-provider 路由的上游地址是否能从 Traefik 容器访问；
5. 改端口后，防火墙与其他服务是否存在端口冲突。

通用网络检查见[网络运维](networking.md)，Module 参数见[配置结构参考](/reference/configuration)。

若磁盘已是公网证书但浏览器仍看到内部证书，应比较实际 TLS 握手的 issuer/指纹与 Lego 输出，并检查 Traefik 镜像是否包含自动重载修复。`dynamic/cert.yml` 含私钥且权限为 `0600`，不要直接打印或上传该文件。
