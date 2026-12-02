# nans 上 sy.hlong.wang 干净部署记录

基线：2026-11-23，提交 `b3f4a806` 加当前未提交工作树，发布包版本 `0.0.0-native.20261123.1`，`anas_linux_amd64.tar.gz` SHA-256 `19deee90…5e8f`。版本信息里的提交号不代表工作树改动。

## 当前状态

- 按现有流程部署：本地 `scripts/ci/build-anas-release.sh` 构建，经真实 `install.sh` 安装（用本地 curl 替身提供发布包），`ANAS_MANAGEMENT_PORT=9000`。
- anasd 运行在 `http://192.168.20.248:9000`，页面返回 200，HTTPS 因没有证书而拒绝握手。
- `anasd.yml` 没有工作区、没有 TLS、`allowed_dns_hosts` 为空。按用户要求停在首次配置前，`sy.hlong.wang` 尚未配置，DNS 未改，也没有申请证书。
- 引导令牌未生成，由用户执行 `sudo anas console token`。
- 原 windy 控制台配置、状态、二进制和 systemd 单元移到或复制到 nans `/root/anas-windy-backup-20261123`。`/srv/anas` 工作区保留未动，原 8443 不再监听。

## 部署中发现的问题

| 编号 | 严重度 | 类型 | 问题 | 依据 | 建议 |
| --- | --- | --- | --- | --- | --- |
| DEP-1 | 高 | 安全风险 | LAN 模式在所有接口明文提供引导入口，令牌经 HTTP 提交。nans 的旧 8443 日志自 11-16 起有 785 条 TLS 握手错误，来源含公网地址，说明路由器很可能转发过该端口。9000 是否被转发未确认 | anasd 日志、`anas console status` | 输入令牌前确认路由器没有转发 9000；产品上考虑默认只允许私网来源访问明文引导 |
| DEP-2 | 中 | 已确认（2026-11-26 实测），已处理 | systemd 单元只允许写 `/var/lib/anas`、`/srv/anas`、`/srv/anas-backups`。工作区放在其他路径（如 `/srv/anas-hlong`）时，控制台作业预计无法写入 | 已安装单元的 `ReadWritePaths` | 用户配置时验证；修复方式是注册工作区时同步可写路径，或在文档写明 drop-in |
| DEP-3 | 中 | 易用性 | 安装结束只提示已启动，不提示下一步要运行 `anas console token`，也不显示访问地址 | 安装输出 | 安装成功后打印访问地址和令牌命令 |
| DEP-4 | 低 | 缺陷，已修复 | `anas` 每条命令结束都向 stderr 输出 `done`，包括 `version` 和 `console status` | `cmd/anas/main.go:23` | 去掉无条件输出 |
| DEP-5 | 低 | 缺陷 | 发布包时间戳用本地时区 `touch -t 197001010000`，在 UTC 以东的机器上早于 Unix 纪元，安装时 tar 报 `implausibly old time stamp`，且不同时区构建结果不一致 | 安装输出、`build-anas-release.sh` | 构建时固定 `TZ=UTC` |
| DEP-6 | 低 | 流程缺口 | 一台主机换域名或重新开始没有受支持的流程，本次靠手工停服务并移走 `/etc/anas` 和控制台状态 | 本次操作 | 确认是否需要；需要时补文档，不必新增命令 |

## 后续处理（2026-11-26）

用户在 nans 上执行 `anas init /data` 后反馈：控制台只提示 `anas init`，不说明目录和登记方法；Btrfs 上的配额说明显示为 `warning:`；输出没有颜色；希望 `anas init` 改为引导式。按用户确认的方案处理：

| 问题 | 处理 | 验证 |
| --- | --- | --- |
| DEP-2 | 新增 `anas console register`：写入 `anasd.yml` 并按全部 workspace 与备份目标重新生成 `anasd.service.d/50-anas-workspaces.conf`，再重启 anasd | 已实测确认问题存在：按安装器生成的单元配置写 `/var/tmp/...` 报 `Read-only file system`，加上生成的 drop-in 后写入成功；登记命令用临时 anasd 配置在 nans 上以 root 运行通过，重复登记不改动 |
| DEP-4 | 去掉无条件输出的 `done`；失败以 `error:` 开头 | 单元测试与 nans 实测 |
| 提示级别与颜色 | Btrfs 配额说明改为 `note:`（JSON 为 `notice`）；仅在终端、未设 `NO_COLOR`、`TERM` 非 `dumb` 时上色 | nans 伪终端输出含颜色，管道输出为纯文本 |
| 引导式 init | 不带参数、在终端运行时先做环境检查（可安装缺失软件），再逐步选择目录、确认文件系统、导入配置、登记控制台 | nans 伪终端逐题作答：tmpfs 目录列出非 Btrfs 不可用功能并重新选择；非空目录列出内容并重新选择；相对路径被拒；root 所有的父目录下经 sudo 创建并交给 `nan`，workspace 内容全部归 `nan`，`data/` 为子卷 |
| 环境检查 | 新增 `anas doctor`，`--install` 在 Debian/Ubuntu 上安装 Docker（发行版包或 docker-ce）、Compose v2、btrfs-progs；`--chinese-speedup` 用清华 TUNA，系统 apt 源不变 | nans（Ubuntu 26.04）以私有 apt 状态只下载不安装：发行版包 + TUNA、docker-ce + TUNA、docker-ce 官方源均能解析全部包（TUNA 约 8–10 秒，官方源约 326 秒）；实际安装未执行 |
| 镜像统一 | 构建与 Incus 安装的 apt/apk 镜像从阿里云改为 TUNA；Docker Hub 与 GitHub 代理 TUNA 不提供，保持 DaoCloud | 相关包单元测试通过 |
| 控制台提示 | “尚未登记工作区”改为分步说明（八种语言） | 前端单元测试与类型检查通过 |

| 网页首次初始化 | 2026-11-27 升级到 `0.0.0-native.20261127.6`（经 `install.sh`，`hostd.json` 带 `setup` 开关，`anasd.yml` 补上 `host_actions: true`）；接口驱动的端到端初始化通过，测试工作区已删除 | 结果见[控制台首次初始化计划](../plans/console-initial-setup.md) e2e 记录；nans 现为无工作区，可在浏览器中走初始化向导 |

新发现的限制：sudo 默认 `use_pty` 时会读走用户提前键入的后续回答，逐题作答不受影响，提前粘贴一串答案会丢失后面的回答。

仍未验证：在缺少 Docker 的干净主机上实际执行 `anas doctor --install`；引导式 init 中登记到真实 anasd（会重启 nans 上正在测试的 anasd，故只用临时配置验证）。用户的 `/data` 工作区目前未登记。

## 未验证

未执行引导、Owner 注册、工作区创建、证书申请和 Module 部署，这些留给用户测试配置流程时验证。

## 恢复 windy

停止 anasd，把备份里的 `etc-anas`、`console`、二进制和单元放回原位，再 `systemctl daemon-reload` 并启动 anasd。
