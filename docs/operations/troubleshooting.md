# 故障排查

## 先确定故障层级

按下面顺序收集证据，避免一开始就修改持久状态：

```bash
anas status -w /srv/anas
anas deployments list -w /srv/anas
docker compose version
docker ps --format 'table {{.Names}}\t{{.Status}}'
```

然后查看失败命令的 stderr、对应容器的健康状态和日志。不要手工编辑 `.anas/state`、冻结 deployment 或生成的 Secret。

## 常见分界

| 现象 | 优先检查 |
| --- | --- |
| 找不到 Module bundle | `ANAS_MODULE_ROOT`、安装布局、`--module-root` |
| `apply` 前置条件失败 | 配置、锁文件、权限、磁盘与文件系统能力 |
| 容器启动失败 | deployment 中的 Compose 配置、镜像、容器日志 |
| HTTPS 无法访问 | DNS、Traefik router、证书、端口与防火墙 |
| 登录或目录服务异常 | 时间同步、Samba/IAM 健康状态、协议绑定 |
| 升级后应用数据异常 | 停止继续写入，判断使用 deployment rollback 还是 snapshot restore |

## 首次部署失败后重试

修复原因后直接重新部署，不需要删除 `data/`、`userdata/` 或 `.anas/` 中的内容。失败记录保留在
`anas deployments list` 中。启动阶段才失败时，已写入的数据会保留并在重试时沿用。

选择邮件后，以下情况仍提示「无法自动初始化邮件目录」，ANAS 不会删除其中的文件：

- 数据目录中的文件不是由此前选择邮件的首次部署写入的，例如先前的部署未选择邮件，或文件在部署前就存在。
- 首次部署在启动途中被中断（如断电），未留下失败记录，但已写入数据。

确认这些文件不再需要后自行清空，或使用停写和快照迁移流程。

包含 PostgreSQL 的部署也可沿用已写入的数据重试，要求提供者不变、大版本相同，且版本不低于此前各次失败部署。
提示 `postgres_restore_required` 时部署没有启动，数据未改动，任务详情给出无法匹配的原因：

- 工作区曾部署成功：先恢复包含该数据库的快照或备份。
- 从未部署成功：没有可恢复的快照。先把 PostgreSQL Module 更新到不低于失败部署的版本再重试。如果首次部署被中断而未留下
  失败记录，或数据来源不明，请改用新的空工作区。

## 修改配置后因 PostgreSQL 快照被拒绝

PostgreSQL 的部署配置变化时，部署会先停止全部应用并创建数据快照，完成后再启动。只修改全局时区，或只增减、升级 `oauth2_proxy` 或修改其设置时除外。部署计划会事先说明，[少数例外](../guide/service-lifecycle.md#按需实例的更新保护)见服务生命周期。
以下两种错误都发生在停止应用之前，任务详情给出原因：

- `postgres_recovery_coverage_incomplete`：快照无法完整保存 `data/`。把其中的外部挂载、嵌套 Btrfs 子卷，以及失效或指向外部的
  符号链接移出后重试。
- `postgres_recovery_point_required`：没有启用快照，或 `data/` 不是 Btrfs 子卷。如果上次变更中途失败，它也表示当时的快照
  缺失或不完整，此时应用可能已停止，需先恢复匹配的数据。

## 选择 Gopeed 后命令行部署失败

Gopeed 只能由非 root 的工作区所有者部署。`anas config set`、`apply`、`start`、`restart` 和 `rollback` 以 root 执行时
（包括经 anasd 执行）会自动改用工作区目录的所有者。相关错误：

- `owner_unavailable`：按提示处理。工作区归 root 时改用普通账户的工作区；所有者不能使用 Docker 时执行
  `sudo usermod -aG docker <用户>`。
- 提示操作需要 `-y`：这类部署不能在中途询问。`anas config set` 没有 `-y`，改用 `anas config set --defer` 保存，再执行
  `anas apply -y`。没有数据快照时，`-y` 表示接受无法恢复到当前数据。
- `this Module must be prepared by the non-root workspace owner`：`anas render`、`anas build` 等命令仍以 root 准备
  Module，改用 `anas apply`（需要构建镜像时加 `--build`）或控制台。旧版本只显示
  `invalid Gopeed Hook configuration or binding`，更新 ANAS 后重试。

## 凭据检查失败但容器正常启动

任务原因形如 `<Module> hook credential_probe failed for credential <凭据>` 时，表示 ANAS 在容器内执行的检查命令失败，
不一定是密码错误。为避免泄露密钥，ANAS 不记录命令输出；先看 Docker 自己的日志：

```bash
sudo journalctl -u docker --since '1 hour ago' | grep 'Error running exec'
```

提示检查脚本 `no such file or directory` 时，通常是主机上有同名的旧镜像，例如曾在本机用正式版本号构建过。
Docker 发现本地已有该标签就不再下载。核对本地镜像与镜像源的摘要：

```bash
docker images --digests | grep <镜像名>
docker buildx imagetools inspect <镜像>:<标签>
```

两者不一致时用 `docker pull <镜像>:<标签>` 重新下载，再重新部署，不需要删除数据目录。

## 不要混淆两类回退

- 代码、镜像或配置制品有问题：使用 `anas rollback`。
- 数据库或用户数据已经发生错误迁移：使用 `anas snapshot restore`。

恢复前先阅读[备份与恢复](/guide/backup-and-restore)，并显式指定 `-w`。

## 取消任务后仍被补偿检查阻塞

`compensation_checked` 事件的 `result=failed` 表示取消后的恢复未完成；任务虽然进入 canceled，
`NeedsCompensationCheck` 仍保留并阻塞后续变更。事件不包含原始子进程错误。检查 daemon 日志和未完成事务，
修复 Docker/文件访问问题后通过原有补偿恢复流程重试；不要仅删除标记来放行任务。
部署激活失败时先看 `error.detail.primary`，再看 `recovery` 中各阶段结果，避免把恢复失败误当首因。
