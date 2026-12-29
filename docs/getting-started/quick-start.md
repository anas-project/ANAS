# 首次部署

## 通过控制台首次部署

创建工作区时，填写路径后点击「检查目录」。检查通过并确认适用的提示后才能继续。修改路径后需要重新检查。

首次打开 Module 选择页时，工作区会获取缺少的模块目录。选择应用并点击「继续配置」后，在「全局设置」填写应用基础域名，选择内部域名（内部 CA）或公网域名（ACME）。内部模式需要客户端信任内部 CA，并在局域网配置域名解析。公网模式需要为证书验证配置 DNS 服务商和凭据。Samba AD 的 DNS 域名默认继承应用基础域名，需要独立目录域时可手动覆盖。首次部署后域名锁定。

选择页只检查模块及其必要依赖和提供者。逐页填写 Module 参数，已填值的常见格式和范围会在当前页检查，点击「继续」暂存到当前标签页。此浏览器按工作区记住模块选择，刷新或关闭后仍需重填未提交的参数和凭据。配置版本变化或已选模块不再可用时，重新选择。应用基础域名和管理员邮箱初始留空，确认前请填写。确认页顶部显示还差几项必填，并列出所有已选 Module 的缺项，点击缺项可前往补填。补齐后显示「配置已就绪」。已填参数连同取值一并列出，仍为默认值的会标明，凭据不显示。对已保存的凭据点击「替换」后留空，会保留原值，不计为修改。点击「确认配置并部署」会校验并保存配置、更新模块锁、生成计划并自动执行首次部署。保存后控制台会重启一次以启用 HTTPS 地址，随后自动继续。请保持页面打开。若工作区此前已部署且证书就绪，重启后页面直接进入 DNS 确认步骤，新配置已保存但未部署，创建管理员并登录后在「部署」页继续。若控制台约 90 秒内未恢复，页面会停止等待并提供「重新加载」。部署成功后，**保留此标签页**。在路由器或局域网 DNS 中，将管理域名和通配子域名两条记录（例如 `anas.home.example.test` 和 `*.home.example.test`）都指向 NAS 的局域网 IP。注册期间刷新 HTTP 页面仍显示 DNS 指引，确认后进入 HTTPS，若提示恢复注册，请在 NAS 终端运行 `sudo anas console token`。在该 HTTPS 地址输入令牌后直接创建管理员，不再重复确认 DNS。hosts 不支持通配符，单机测试须逐个添加实际主机名，例如 `192.168.1.20 anas.home.example.test`，替换为实际 IP 和域名，不含端口。修改解析后，请等待客户端和路由器的 DNS 缓存失效，再在新标签页试开完整 HTTPS 地址，确认注册页可访问后，回到原页面点击**我已确认可以访问，前往 HTTPS**，继续创建管理员。该管理员没有用户名，登录时只需密码；密码至少 8 个字符，最长 1024 字节，没有其他格式要求。失败时请检查任务记录，修复后再重试。高风险变更仍需单独确认。

Gopeed 未设置时默认允许 8 人、同时运行 2 人，总内存预算 1.25 GiB，每人存储 100 GiB，全局文件取回 8 MiB/s。可在高级设置中调整。在以 root 运行、启用宿主操作的 LAN 控制台初始化时，文件接入固定使用 `local_posix`。选择 Gopeed 并最终确认后，系统自动配置当前工作区的服务授权、HTTPS 地址和凭据目录。需要重启时请保持页面打开，控制台会自动继续。首次部署时由 Lego 签发证书，请确保容器能解析并访问 `anas.<应用基础域名>`。

首次创建独立域时，选择 Mail 会自动启用 Samba 邮件目录。邮件域默认继承 Samba AD 域。确认页会列出默认配额，每人可额外开通 2 个邮箱、设置 10 个别名，每邮箱 2 GiB，每分钟最多发送 30 封。可在 Samba 高级设置中自定义策略。只有从未部署且 `data` 和 `userdata` 均为空时才能自动初始化。空目录基线不能用于恢复数据。已有数据或加入现有域时，请按迁移流程暂停写入并验证全量快照。

启用全局动态 DNS 更新时，即使使用内部域名，也需在全局设置中选择 DNS 服务商并提供对应凭据。DDNS Updater 使用 Cloudflare 时，还需在它的设置页填写区域 ID。

首次部署时 Incus 显示「需先准备主机」且不能选择，因为它要连接本机的 Incus，而安装 Incus 的「宿主」页在首次部署完成后才可用。请先完成首次部署，再到「宿主」页安装、配置并登记 Incus，然后在 Module 页启用。已登记的主机可直接选择。

以下为终端操作步骤。

## 1. 准备外部配置

在 workspace 外创建 `anas.yml`，选择需要的 Module，并至少设置域名、管理员邮箱、时区和必要凭据。配置结构以仓库中的 [`config.example.yml`](https://github.com/anas-project/ANAS/blob/master/config.example.yml) 为起点：

```yaml
module_source: cn

modules:
  traefik: {}
  lego:
    config:
      dns_provider: cloudflare

global:
  base_domain: nas.example.com
  email: admin@example.com
  timezone: Asia/Singapore

secrets:
  cloudflare_dns_api_token: replace-me
```

不要把真实密码或 API token 提交到 Git。

## 2. 初始化并导入

```bash
anas init /srv/anas --config ./anas.yml
```

`init` 创建 workspace，并把外部配置规范化写入受管的 `/srv/anas/config.yml`；外部
`anas.yml` 不会被修改。当 `module_source: cn` 且没有声明 `global.chinese_speedup` 时，
受管配置自动写入：

```yaml
module_source: official-cn
global:
  chinese_speedup: true
```

这会在容器环境中生成 `CHINESE_SPEEDUP=true`。显式写
`global.chinese_speedup: false` 会保留，不会被默认值覆盖。若 workspace 已经初始化，
使用 `anas config import ./anas.yml -w /srv/anas` 更新，不要直接编辑受管配置。

`init` 还会创建 `data/`、`userdata/`、`snapshots/` 和受保护的 `.anas/` 运行目录。在
Btrfs 上，`data/` 与 `userdata/` 会创建为独立 subvolume。

## 3. 规划并应用

首次部署执行：

```bash
anas module update -w /srv/anas
anas plan -w /srv/anas
anas apply -w /srv/anas
```

`module update` 从配置的 source 解析 Module release，把 OCI/content digest、能力绑定和快照
策略写入 lock，并建立 workspace Module 视图。正式发布用户直接拉取固定镜像；只有源码
构建者才启用 `global.chinese_build_speedup`、使用本地 `--module-root` 并添加 `--build`。
后续普通配置修改通常只需要：

```bash
anas apply -w /srv/anas
```

## 4. 验证

```bash
anas status -w /srv/anas
anas deployments list -w /srv/anas
```

部署失败时不要直接修改 `.anas/`。先查看命令错误和容器日志，再参考[故障排查](/operations/troubleshooting)。

## 下一步

- [配置指南](/guide/configuration)
- [服务生命周期](/guide/service-lifecycle)
- [备份与恢复](/guide/backup-and-restore)
- [完整任务指南](/guide/usage)
