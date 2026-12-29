---
doc_type: plan
status: implementing
created: 2026-11-27
updated: 2026-12-19
---

# 控制台首次初始化实施计划

验收依据为[需求矩阵](../requirements/console-initial-setup.md)。2026-11-27 用户确认了范围：
Web 全流程含装软件、仅首次、属主默认是安装用户、路径任意加校验、默认开启。
具体设计待用户确认（见下文的复杂度）。

## 设计

在现有的宿主特权动作通道 anas-hostd 上新增三组具名动作，anasd 只做转发和展示（设计细节见
`docs/architecture/host-action-channel.md` §5.0）：

| 动作 | 类型 | 内容 |
| --- | --- | --- |
| `setup.check` | 只读 | 运行 `anas doctor` 的检查，列出可选属主账号和磁盘，检查候选目录 |
| `setup.packages.plan` / `setup.packages` | 二段确认 | `hostsetup.BuildInstallPlan` 生成计划；确认后由 hostd 以 root 执行 |
| `setup.workspace.plan` / `setup.workspace` | 二段确认 | 建目录并交给属主；以属主身份执行 `anas init PATH -y --json`；登记并生成 drop-in |

- **共用代码**：`internal/hostsetup` 收纳 doctor 检查、安装计划、目录与账号检查、登记，CLI 与 hostd 都调用它。
- **只用于首次**：hostd 每个动作执行前自己读取 `anasd.yml`，有工作区就拒绝；任务记在保留作用域 `host:setup`。
- **身份**：首次运行还没有 Owner，引导令牌会话可以发起（只限 `host:setup` 任务、当前引导事务）；Owner 也可以。
- **开关与属主**：hostd 安装策略 v3 增加 `setup` 字段（`enabled`、`owner_uid`、`cli`），`install.sh` 写入，
  默认开启，`ANAS_WEB_SETUP=0` 关闭并在升级时保留；属主取 `SUDO_USER`。包自带的服务配置加 `host_actions: true`。
- **沙箱**：hostd 不能写 workspace 路径，建目录与 `anas init` 经 `systemd-run` 在临时 unit 中执行；
  hostd 的 `ProtectHome` 改为 `read-only` 以检查 home 下的目录。
- **重启**（与初版设计不同）：任务执行中重启 anasd 会让任务记为中断并阻塞整个宿主动作队列，所以改为
  anasd 在任务终态记录后自己重启（`POST /api/v1/setup/restart`，`systemctl restart --no-block`）。
- **输出**：公开结果只含固定失败消息和固定步骤名；命令输出写入 `/var/lib/anas/setup-logs/<job>.log`，
  经 `GET /api/v1/setup/jobs/{id}/log` 显示。
- **撤销**：只在终端执行，见使用指南。

## 复杂度：高

- **组件多**：hostd 动作和策略 schema、anasd 接口、OpenAPI、Web 向导、install.sh 都要改。
- **特权边界扩大**：hostd 会以 root 执行 apt 并创建任意路径的目录，需要逐项校验和审计。
- **自重启**：anasd 在任务中途被重启，依赖调用记录恢复终态。
- **升级迁移**：现有安装的策略要迁移。
- **验收**：需要干净虚拟机做实机测试（ln Incus 实验虚拟机）。

更简单的方案是 Web 只显示检查结果和可复制的终端命令，复杂度低，但不满足 Web 内完成初始化的要求。

## 实施检查表

| 里程碑 | 需求 ID | 状态 |
| --- | --- | --- |
| M0：设计确认 | R-014 | 已完成；2026-11-27 用户确认，实施中的调整见上文“重启” |
| M1：hostd 动作与安装策略 | R-001、R-002、R-003、R-004、R-005、R-007、R-008、R-009、R-010、R-011、R-015 | 实施中；部分实机路径已验证，见执行记录 |
| M2：anasd 接口与 OpenAPI | R-006、R-012 | 实施中；部分实机路径已验证，见执行记录 |
| M3：Web 向导 | R-013、R-016 | 实施中；已在 nans 虚拟机验证浏览器主流程 |
| M4：文档 | R-018 | 实施中；使用指南、安装、宿主动作设计已更新 |
| M5：干净虚拟机实机验收 | R-017 | 已完成；见 2026-12-18 Debian 13 浏览器记录 |
| M6：nans 浏览器试用反馈修订（2026-11-27；同时修订 R-004、R-005、R-013） | R-019、R-020 | 实施中 |

- [x] 用户确认设计与复杂度（2026-11-27）。
- [x] 共用包 `internal/hostsetup`；CLI 改用它，测试迁移。
- [x] hostd 动作、安装策略 `setup` 字段、结果投影、setup 日志；`install.sh` 与其契约测试。
- [x] anasd：`host:setup` 作用域、引导会话授权、`/api/v1/setup/*` 八个接口、OpenAPI、自重启。
- [x] Web 向导与八语文案。
- [x] SETUP-R-017 干净虚拟机浏览器实机验收（nans.lan）。
- [ ] 补齐其余 e2e 分支，包括安装中断和刷新后的状态恢复。
- [ ] M6 用户反馈：属主不在 docker 组列为检查项并可在页面修复（计划含 `usermod -aG docker`，显示执行输出），
  终端 `anas doctor` 同样检查运行命令的账号；控制台引入 Element Plus（修订 `CONSOLEUX-R-005`）并用它重建向导；
  新工作区缺少 Module 定义时返回 `module_view_missing`，Module 页自动获取并显示进度。
  （代码、单元测试与 nans 接口验证完成；浏览器流程待用户走一遍。）
- [x] （2026-11-28 修复）选了 ddns_go/ddns_updater 后保存选择报“配置草稿无效”：配置校验要求 `dns_provider` 与 `provider` 同时存在，而 DNS 服务商在下一步才选。改为草稿可只有 `provider`，参数页把“域名 DNS 服务商”标为必填，`anas plan` 缺少时拒绝。
- [x] （2026-11-28 修复）nans 上确认创建工作区时报“The host changed after the plan was made”：计划的主机指纹包含所在文件系统的剩余空间，`/data` 与系统共用一个 Btrfs，其他服务一写入数值就变；指纹改为不含剩余空间（目录、属主、已登记工作区仍在其中）。
- [x] （2026-11-28 修复）保存选择后自动刷新 Module 锁报“Module 依赖解析失败”：锁刷新与配置校验一样，推迟“尚未选择的提供者”（如 DNS 服务商），部署计划仍严格检查。
- [ ] 阻塞（待用户决定）：以 root 运行的 anasd 在工作区里新建的文件（`.anas/state/lock`、`.anas/module-view.json`、
  `config.lock.yml`）归 root，之后属主在终端运行 `anas plan` 报 `permission denied`。2026-11-28 用户选择“所有命令经 anasd”，设计见 `docs/architecture/cli-via-anasd.md`，待确认。

## e2e 执行记录

| 需求 ID | 脚本 | 环境 | 执行日期 | 结果 |
| --- | --- | --- | --- | --- |
| SETUP-R-001 | `setup-drive.py`（接口驱动） | ln 一次性 VM，Ubuntu 26.04（基础镜像 4908fb59…87bc），8 GiB Btrfs 数据盘 | 2026-11-27 | 通过：无工作区时 `GET /api/v1/setup` 可用；登记后检查请求返回 409，重启后 setup 路由不再提供 |
| SETUP-R-002 | `setup-drive.py`（接口驱动） | ln 一次性 VM，Ubuntu 26.04（基础镜像 4908fb59…87bc），8 GiB Btrfs 数据盘 | 2026-11-27 | 通过：`install.sh` 写入 `setup.enabled=true`、`owner_uid=1000`、`cli`，为包自带配置加 `host_actions: true`；升级保留开关且不重复添加（关闭/沿用由 `install-test.sh` 覆盖） |
| SETUP-R-005 | `setup-drive.py`（接口驱动） | ln 一次性 VM，Ubuntu 26.04（基础镜像 4908fb59…87bc），8 GiB Btrfs 数据盘 | 2026-11-27 | 通过：docker-ce + TUNA 计划经确认后安装 docker-ce/cli/containerd/buildx/compose-plugin，128 秒；系统 `ubuntu.sources` 未改，仅新增 `docker.sources` |
| SETUP-R-006 | `setup-drive.py`（接口驱动） | ln 一次性 VM，Ubuntu 26.04（基础镜像 4908fb59…87bc），8 GiB Btrfs 数据盘 | 2026-11-27 | 部分通过：步骤（apt-update/apt-install/verify 等）与输出经 setup 日志接口可见；页面刷新后的恢复未在页面中验证 |
| SETUP-R-009 | `setup-drive.py`（接口驱动） | ln 一次性 VM，Ubuntu 26.04（基础镜像 4908fb59…87bc），8 GiB Btrfs 数据盘 | 2026-11-27 | 部分通过：系统目录 `/etc/anas`、`/home`、`/tmp/x` 被拒；不存在的目录被创建并交给属主；非空目录与非 Btrfs 的勾选只在单元测试中覆盖 |
| SETUP-R-010 | `setup-drive.py`（接口驱动） | ln 一次性 VM，Ubuntu 26.04（基础镜像 4908fb59…87bc），8 GiB Btrfs 数据盘 | 2026-11-27 | 通过：以 anas-test 身份初始化，内容全部归属主，`data/`、`userdata/` 为子卷 |
| SETUP-R-011 | `setup-drive.py`（接口驱动） | ln 一次性 VM，Ubuntu 26.04（基础镜像 4908fb59…87bc），8 GiB Btrfs 数据盘 | 2026-11-27 | 通过：写入 `anasd.yml`，drop-in 0644 生成，`ReadWritePaths` 含 `/data/anas` |
| SETUP-R-012 | `setup-drive.py`（接口驱动） | ln 一次性 VM，Ubuntu 26.04（基础镜像 4908fb59…87bc），8 GiB Btrfs 数据盘 | 2026-11-27 | 通过：重启后控制台载入工作区 `anas`，引导会话保持；初始化后未登记的目录重跑时直接登记（resume） |
| SETUP-R-017 | `setup-drive.py`（接口驱动） | ln 一次性 VM，Ubuntu 26.04（基础镜像 4908fb59…87bc），8 GiB Btrfs 数据盘 | 2026-11-27 | 部分通过：干净 Ubuntu 26.04 虚拟机（无 Docker）从 `install.sh` 起经接口完成全流程；浏览器页面流程未执行（引导令牌需用户输入） |
| SETUP-R-001、R-010、R-011、R-012 | `setup-drive.py`（接口驱动） | nans.lan，Ubuntu 26.04，Btrfs 根，发行版 docker.io 已装，发布包 `0.0.0-native.20261127.6` | 2026-11-27 | 通过：经 `install.sh` 升级后写入开关、补上 `host_actions`；以 nan 创建并初始化 `/srv/anas-setup-e2e`（内容全归 nan，子卷），登记、drop-in 0644、重启载入；`/data`（nan 已初始化未登记）识别为可直接登记，`/srv/anas`（root 所有）不可；测试工作区随后删除，恢复为无工作区，初始化再次可用 |
| SETUP-R-005 | `setup-drive2.py`（接口驱动） | nans.lan，Ubuntu 26.04，发布包 `0.0.0-native.20261127.8`（SHA-256 `e8c9ecf1…086b`） | 2026-11-27 | 通过：属主 nan 不在 docker 组时检查列出 `docker_access`（warning）且 `missing=[docker-group]`；修复计划只含 `usermod -aG docker nan`，确认后执行，日志显示 `docker-group` 步骤，复查后该项消失，`id nan` 含 docker；`/data` 识别为可直接登记并重新登记、重启载入 |
| SETUP-R-013 | `setup-drive2.py`（接口驱动） | nans.lan，Ubuntu 26.04，发布包 `0.0.0-native.20261127.8`（SHA-256 `e8c9ecf1…086b`） | 2026-11-27 | 通过：属主 nan 不在 docker 组时检查列出 `docker_access`（warning）且 `missing=[docker-group]`；修复计划只含 `usermod -aG docker nan`，确认后执行，日志显示 `docker-group` 步骤，复查后该项消失，`id nan` 含 docker；`/data` 识别为可直接登记并重新登记、重启载入 |
| SETUP-R-019 | `setup-modules.py`（接口驱动） | nans.lan，发布包 `.8`→`.9`→`.10`（`.10` SHA-256 `4c82c1c8…bb09`） | 2026-11-27 | 通过：登记后 `GET config` 返回 412 `module_view_missing`；`update-modules` 任务完成后 `module-view.json` 写入，config 与 Module 列表均返回 200、18 个 Module。页面自动获取与进度显示只做了源码契约测试，浏览器中未走（需要用户输入令牌） |
| SETUP-R-020 | 浏览器（内置） | nans.lan，发布包 `.10` | 2026-11-27 | 部分通过：登录入口在真实 CSP（`default-src 'self'`）下渲染正常、无 CSP 报错；Element Plus 下拉框弹层定位与选择在同一 CSP 下单独验证通过。登录后的向导与外壳未在浏览器中走 |
| SETUP-R-017 | `setup-drive2.py`（接口驱动） | nans 上的一次性 QEMU VM（`~/anas-lab/r1-ddns-setup`，Ubuntu 26.04 云镜像 7b90593f…cab9，8 GiB Btrfs 数据盘，用户态 NAT），发布包 `0.0.0-native.20261128.11` | 2026-11-28 | 部分通过：从 `install.sh` 起经接口完成全流程——缺 docker/compose/docker 组 → docker-ce + TUNA 安装并加入 docker 组 18 秒 → 新建 `/data/anas`（子卷）→ 登记、重启载入 → `module_view_missing` → Module 更新 48 秒（优化前 nans 上约 20 分钟）→ 18 个 Module；浏览器流程未执行 |
| SETUP-R-019 | `ddns-save.py`（接口驱动） | 同上 VM，发布包 `.12`（SHA-256 `5d4d1b6b…242a`） | 2026-11-28 | 通过（选 DDNS 部分）：选 ddns_go 并写 `dynamic_dns.provider: auto` 后校验 200、保存 200；参数页“域名 DNS 服务商”字段 `input_required=true`；`anas plan` 拒绝并指出缺少 `dynamic_dns.dns_provider` |
| SETUP-R-019 | `setup-drive2.py` + `ddns-save.py`（接口驱动） | nans 上的一次性 QEMU VM（`~/anas-lab/r2-ddns-lock`），发布包 `0.0.0-native.20261128.13`（SHA-256 `551d6bb3…499c`） | 2026-11-28 | 通过：全新安装 → 初始化（docker-ce 16 秒、Module 42 秒）→ 选 ddns_go 并保存 → 选择页自动发起的 Module 锁刷新成功（此前报 `resolution_failed`：锁刷新做依赖解析时不允许“尚未选择的提供者”） |
基线：提交 `b3f4a806` 加未提交工作树，发布包 `0.0.0-native.20261127.5`（ln）与 `.6`（nans，SHA-256 `ff39ac8b…8104`）。证据在 ln
`/data/anas-setup-lab-20261127.qVVFmB/`（`setup-lab.py`、`inputs/setup-drive.py`、`r1-setup-ubuntu2604/reports/`，VM 内
`/var/lib/anas/setup-logs/`），不入 Git。

实测发现并已修复：
- （2026-11-27 第二轮）anasd 的 `UMask=0077` 使 Module 解包文件变成 0600，内容摘要包含权限位而校验失败（控制台发起的任何 Module 更新都受影响）；解包后显式 chmod。
- 11 月 13 日缓存的 Module 视图格式已过时，`BuildView` 直接报错；改为校验不通过时重建视图。
- 一次全量更新对每个 Module 重新拉取目录并重新下载已缓存的包，nans 上约 20 分钟；改为每次操作只拉一次目录、按清单摘要复用缓存。
- 任务作用域 `_setup` 不符合确认绑定的 ID 格式，确认返回 400；改为 `host:setup`。
- `anas init --json` 输出为缩进 JSON，按单行解析失败；改为按 JSON 文档解码。
- 初始化成功但登记前失败时无法重跑；增加 resume：同一属主的已有工作区直接登记。
- hostd `UMask=0077` 使 drop-in、apt 源与密钥为 0600、apt 列表目录为 0700；改为显式 0644/0755，安装时 umask 0022。
- 引导令牌的路由清单缺少 setup 路由；已加入。日志接口改为 JSON（不提供文本下载，INCUS-R-083）。

待完成：浏览器中走一遍向导（含安装软件、非空目录与非 Btrfs 勾选、页面刷新恢复），以全新 VM 复测 R-005 的发行版来源。

## 2026-12-18 · Web 改版回归

- SETUP-R-005、006、017、020。nans.lan 上 Debian 13 x86_64，独立 KVM 虚机，预装 Chromium 和 Btrfs 工具，无 Docker。安装器的发布下载使用本地候选包。首次测试环境 PATH 缺少 /usr/sbin，补齐后在 `e41a4a47` 复现 docker.io 已运行、docker-cli 缺失，页面同时显示修复完成和仍需安装。保留 `~/ui-e41a4a47/runs/20261218T074303Z-setup-llng-e41a4a4773/`。
- `edb44c2a` 显式安装 Debian 13 的 CLI，复查无缺项和错误才显示成功。安装包 SHA-256 `cf95fa704565a9981a85d7a5c715fc7921777832c7644eb9d2fa9ff2187f1d5a`。SETUP-R-017 通过。运行 `20261218T074740Z-setup-llng-edb44c2a47` 从 install.sh 和一次性令牌起，浏览器操作完成环境检查、确认安装、检查目录、确认创建、重启与自动进入 `#/w/anas/overview`。读回 UID 1000、data 和 userdata 子卷及 anasd PID 变化。390 px 深色八处检查无整页横向溢出。
- 证据在 nans.lan 的 `~/ui-e41a4a47/fixed/evidence/`，同名归档 SHA-256 `2b0fd18c326d1e7493ff35c37b97d6e4aa9285269679e53651d7f3b262df92b1`。虚机正常关机，临时磁盘与密钥已清理。SETUP-R-001、004、005、008、010–013、020 覆盖上述正常路径。未据此判定全部分支通过。后续修正 Element Plus 警告说明的颜色继承，并验证 HTTP 引导的深浅色正文与标题颜色一致。

再次从无 Docker 镜像启动，`e21ae210` 在 `20261218T075352Z-setup-llng-e21ae21023` 复测 SETUP-R-017 通过，安装后刷新不再请求安装。重启后告警标题和正文均为 #FFE6AA。证据在 nans.lan 的 `~/ui-e41a4a47/final/evidence/`，归档摘要见 [Web 改版计划](web-ui-redesign.md)。刷新发生在安装完成后，未模拟安装中断。

## 2026-12-19 · Google Chrome 首次初始化复测

基线为 `152d0c0b` 加本地工作树及现有内嵌 Web 产物，Linux amd64 包 SHA-256 `5eb398939bf3f7949b417d1cb4f0baadb84ea52a4b33a9e124f77372a7fb80e0`。nans.lan 独立 Debian 13 KVM，预装 Btrfs 工具，未装 Docker。install.sh 使用本地候选包代替发布下载。本机 Google Chrome 159.0.8154.112 经隧道保留虚机 IP 和端口访问。宿主机 anasd PID 保持 2727585。截图和包在本机 `/tmp/anas-chrome.ZzGhzw/`，仅作临时诊断。

- SETUP-R-017 正常路径通过。一次性令牌登录，选择发行版 Docker，确认执行后刷新，自动复查通过。创建并登记 /srv/anas，重启后 PID 从 9239 变为 10324，自动进入工作区概览。属主 anas-test 属于 docker 和 anas 组，data 和 userdata 均为子卷。
- SETUP-R-019 成功路径通过。可见进度、当前 Module 和执行记录，18 个定义下载后自动显示列表，刷新仍可用。未注入失败或测试重试。
- 后续首次部署有阻碍。概览显示必填项已填完，全局设置及 Samba 设置分别将 global.base_domain 和 samba_dc.domain 以 example.test 锁定，浏览器无法换成实际域名。默认值可生成 lego、samba_dc 计划，未提交应用。需核对首次部署前的修改规则和示例值提示。修复清单另有未翻译的 anas-group。未据此判定全部验收通过。

### 2026-12-23 目录检查提示与首次选择模块排查

基线为 25518b22 加本地工作树，前端 main.js SHA-256 `7f46ef9ad9f1c875dbad30f3eb43f9e8af63028f86a3080d4904032135881fe2`。SETUP-R-008、SETUP-R-009 的目录提示交互通过 Google Chrome 模拟接口回归，未检查时突出检查按钮并禁用后续操作，修改路径后重新提示。类型检查通过，console-initial-setup 4 项通过。本次未重跑真机创建、非空目录与非 Btrfs 验收。临时日志在本机 /tmp/anas-directory-chrome.log。

nans.lan:18080 的 0.0.0-ui.25518b22 在 Chrome 选择 17 个模块后，配置校验连续三次返回 400。用仓库模块定义和相同选择在本地复现，Gopeed 的 11 个 input_required 参数未填写，仅去掉 Gopeed 后校验通过。临时证据在本机 /tmp/anas-repro.log。当时首次保存前没有这些参数的填写入口。后续已改为确认页统一检查并在测试虚机复测，见[控制台改版计划](console-redesign.md)。
