# anas 使用指南

*[English version](/en/guide/usage)*

这是面向任务的指南：怎么建起一套部署、怎么日常运行、怎么改、出问题怎么救回来。
每条命令产出的确切 JSON 与退出码见 [CLI JSON 契约](/reference/contracts/)。

---

## 一、workspace

一套部署拥有的全部内容都在一个目录里：

```text
<workspace>/
  config.yml          由 CLI 管理的规范化期望状态，不要手工编辑
  config.lock.yml     解析出的 module 版本、能力绑定与快照策略
  data/               业务数据
  userdata/           用户文件；deployment 回滚不修改它
  snapshots/          时间点副本
  .anas/              运行时状态（0700，里面的东西不要手工改）
```

**恢复这套部署不需要这个目录之外的任何东西。** 这是布局存在的理由，也是 `data/`
没有可配置位置的原因：一旦可配置，自足性就变成了"只要没人挪过它才成立"。数据要放
大盘，就把整个 workspace 放过去。

但"自足"不等于"打个包就行"。**请用 `anas backup`**（第七节），不要直接复制目录：

- `snapshots/` 是 `data/` 的副本。btrfs 上它们共享 extent、几乎不占额外空间，但
  `cp` 和 `tar` 是逐文件读出再写入的，所以 1.3 GB 数据的五个快照会**实打实展开成
  约 6.5 GB 归档**——而这些数据已经在 `data/` 里有一份了。
- `.anas/` 绝大部分可重建。线上实测 402 MB，其中真正不可重建的只有 **52 KB**
  （`state/` 和 `secrets.yml`），活动制品再加 42 MB，剩下约 360 MB 是历史
  deployment 和构建缓存。
- 服务运行中复制出来的副本，最好也只是崩溃一致的。`anas backup` 会在拍快照的那一刻
  把它们停下来。

`anas backup` 已经知道该收哪些、不该收哪些。"单目录"是**使这件事成为可能的性质**，
不是"请手工打包这个目录"的指示。

### 命令怎么找到 workspace

按顺序：`-w` 参数、`$ANAS_WORKSPACE`、当前目录——但**当前目录必须已经含有
`.anas/`** 才算数。

任何命令都不会凭空创建 workspace。一次打错的 `cd` 不该悄悄长出第二套平行部署，
所以 `anas init` 是唯一会创建它的命令。

**`rollback`、`snapshot restore`、`backup restore` 只接受 `-w`。** 它们是会替换
东西的操作，而残留在 shell 配置里的环境变量，是把破坏性命令指向错误部署的最容易
的途径。

---

## 二、第一次运行

登录后，概览页列出当前工作区的待处理事项。可从卡片进入模块、部署、任务、备份或证书页面。若状态显示“未知”，请刷新并核对对应服务。手机上通过左上角菜单切换页面。

在部署页，如果确认已过期或计划已变化，请重新生成计划并核对差异。已受理的部署可从任务页查看进度，断线后先核对原任务。要查看回滚影响，请在部署历史中选择目标。切换目标后只显示最后一次选择的预览，查看预览不会执行回滚。

### 在控制台中初始化

用 `install.sh` 安装了控制台（anasd）时，可以不进终端，直接在浏览器中创建第一个 workspace。
在服务器上运行 `sudo anas console token` 生成一次性令牌，打开管理端口并输入令牌，还没有
workspace 时总览页会显示「首次初始化」。

向导顶部显示检查环境、创建工作区和完成三个步骤。手机上可直接在顶栏切换语言和深浅色，左上角菜单可打开控制台导航。检查结果中的“可修复”表示可以生成修复计划，查看计划不会安装软件。

1. **检查环境**：先选择属主，即之后拥有工作区目录、在终端运行 `anas` 命令的普通登录账号（默认是
   安装时执行 `sudo` 的用户）。检查项与 `anas doctor` 相同，并检查这个账号是否在 `docker` 组中。
   缺少 Docker、Docker Compose v2、btrfs-progs，或属主不在 `docker` 组时，这些项目列在「需要修复」中：
   可以选择 Docker 来源（发行版软件包或 docker-ce）、是否从清华 TUNA 镜像下载，然后生成修复计划。
   计划列出要装的包、要写入的文件和要执行的命令（包括 `usermod -aG docker 用户名`；docker 组成员
   等同于 root），确认后才执行，页面显示当前步骤和服务器输出，完成后重新检查。加入 docker 组后，
   属主要重新登录服务器，终端中的新权限才生效。
2. **创建工作区**：选择目录。页面列出服务器上的磁盘及可用空间，规则与终端相同：系统目录被拒绝；目录不为空时列出
   其中内容，需要勾选「仍然使用」；不在 Btrfs 上时列出不可用的功能，需要勾选接受。确认计划后，
   控制台创建目录并交给属主，以属主身份运行 `anas init`，再登记到 `/etc/anas/anasd.yml` 并补上写权限，
   结果与终端 `anas init` 加 `anas console register` 相同。
3. **完成**：控制台重启一次以加载新 workspace，页面在重启后自动刷新。新 workspace 还没有 Module 定义，
   第一次打开 Module 页时会自动从 Module 源下载，页面显示进度和执行记录，完成后即可选择 Module、
   继续配置和部署。

只在还没有登记任何 workspace 时可用；之后再建 workspace 用终端。安装时设 `ANAS_WEB_SETUP=0`、
控制台以非 root 身份运行或服务配置没有开启 `host_actions` 时，页面显示终端步骤并说明原因。
每一步都作为任务记录在审计日志中。撤销方法：软件用 `sudo apt remove` 卸载；docker 组用 `sudo gpasswd -d 用户名 docker` 移出；workspace 从
`/etc/anas/anasd.yml` 删除登记后运行一次 `sudo anas console register` 登记其余 workspace（或删除
`/etc/systemd/system/anasd.service.d/50-anas-workspaces.conf`），再重启 anasd。

### 引导式初始化

在终端里以平时登录的普通用户直接输入 `anas init`（不带路径和其他参数），会进入引导：

1. **检查环境**：与 `anas doctor` 相同，检查系统、Docker、Docker Compose v2、当前用户能否使用
   Docker、btrfs-progs 和 anasd。缺少可安装的软件时询问是否安装：Docker 可选发行版自带的包
   或 Docker 官方 docker-ce 源，也可选择从清华 TUNA 镜像下载。安装前列出全部包、要写的文件和
   要执行的命令，确认后才执行。
2. **选择目录**：默认 `/srv/anas`。目录已是 workspace 或已有 `config.yml` 时要求换一个；目录
   非空时列出其中内容，默认要求换一个空目录，明确选择“仍然使用”才继续；目录不存在时询问是否
   创建。上级目录属于 root（例如 `/srv`）时用 sudo 只创建这一个目录并交给当前用户，可能要求
   输入密码；workspace 内的内容都由当前用户创建。
3. **文件系统**：在 Btrfs 上说明可用的能力；不在 Btrfs 上时列出不可用的功能（快照与数据恢复、
   升级前自动快照、增量备份、每个用户 Home 的磁盘用量上限），确认后才继续，否则重新选择目录。
4. **配置**：输入已有外部配置文件的路径导入，或留空写出配置骨架；可选择把 `ANAS_WORKSPACE`
   写进 shell 配置。
5. **登记到控制台**：已安装 anasd 时询问是否登记。登记通过 sudo 执行
   `anas console register`，见下文。

带路径、`-y`、`--json` 或 stdin 不是终端时不进入引导，行为与下文的脚本用法相同。

### 检查环境：`anas doctor`

```bash
anas doctor                                    # 只检查
anas doctor --install                          # 安装缺少的软件并加入 docker 组（Debian、Ubuntu）
anas doctor --install --docker-source docker-ce --chinese-speedup
```

在 Debian 13 上，初始化向导和 `anas doctor --install` 使用发行版源安装 Docker 时会同时安装 `docker-cli`，供环境复查和 Compose 使用。

每项结果标为 ok、note（提示）、warning（需要注意）或 error（缺少必需软件）。自动安装只支持
Debian 和 Ubuntu，其他发行版只检查并说明要装什么。`--docker-source` 取 `distro`（默认，
`docker.io` 与 Compose v2 包，随系统更新）或 `docker-ce`（Docker 官方源，ANAS 内置并校验
Docker 的签名公钥，写入 `/etc/apt/sources.list.d/docker.sources`）。`--chinese-speedup` 从
`https://mirrors.tuna.tsinghua.edu.cn` 下载：发行版的包通过 `/etc/anas/apt-mirror/` 下的独立
apt 配置读取，不修改系统原有的 apt 源；选 docker-ce 时其源地址也指向 TUNA。

doctor 检查运行命令的账号（经 `sudo` 运行时是执行 `sudo` 的用户）是否在 `docker` 组中。不在时列为
warning，`--install` 的计划中包含 `usermod -aG docker 用户名`，与其他步骤一起列出、确认后执行。
docker 组成员等同于 root，所以计划会写明；加入后要重新登录，新权限才生效。

装有以 root 运行的 anasd 时，`install.sh` 会创建 `anas` 组，doctor 和初始化向导还检查属主是否在这个组中
（检查项 `anas_access`），修复计划包含 `usermod -aG anas 用户名`；初始化完成后属主仍不在组内时，控制台顶部会显示提示和加入命令。`anas` 组成员可以通过 anasd 的终端
socket（`/run/anas/cli/anasd.sock`）以 root 身份执行任意 anas 操作，所以计划同样会写明。终端里的
`anas` 命令会交给 anasd 执行（见[命令行经 anasd 执行](/architecture/cli-via-anasd)）：输出、确认提示和退出码
与直接执行相同。会修改工作区的命令在控制台任务列表中记为 `terminal.command`，排在控制台的修改任务之后；
`status`、`deployments`、`issues`、`plan` 只读取信息，立即执行，不产生任务和审计记录。这样工作区里新建的文件都归 root，属主之后再运行命令也不会遇到权限错误。没有登记到 anasd 的工作区
仍以当前用户直接执行。`-c` 和路径参数必须在工作区内，`--root`、`--module-root`、`--cache-dir` 只能用
`sudo anas`。anasd 不应答时，普通用户的命令被拒绝，`sudo anas` 会提示后直接执行。`anas console ping`
检查这条路径：anasd 是否应答、当前账号能否使用、已登记的 workspace。撤销：`sudo gpasswd -d 用户名 anas`。

### 登记到控制台：`anas console register`

控制台（anasd）只显示 `/etc/anas/anasd.yml` 中登记的 workspace。在终端运行 `anas init`（不论是否带路径，未加 `-y` 或 `--json`）且已安装 anasd 时，结束前会询问是否登记；也可单独执行：

```bash
sudo anas console register /srv/anas           # ID 默认取目录名，可用 --id 指定
```

它把 workspace 写入 `anasd.yml`（保留文件原有内容和权限），并在 workspace 不在
`/srv/anas`、`/srv/anas-backups` 之下时，按 `anasd.yml` 中全部 workspace 与备份目标重新生成
`/etc/systemd/system/anasd.service.d/50-anas-workspaces.conf`。anasd 服务启用了
`ProtectSystem=strict`，只有列出的目录可写，安装时只能预先列出默认路径。最后重启 anasd
（会中断正在运行的控制台任务，需确认或 `-y`）。重复登记同一目录不做任何修改。

### 脚本用法

准备 workspace 外部的配置文件后，在初始化时导入：

```bash
anas init /srv/anas --config ./anas.yml
```

建立上面的目录结构并将外部配置规范化写入受管的 `config.yml`。源文件保持不变；若不传
`--config`，则写出配置骨架。已有 workspace 使用
`anas config import ./anas.yml -w /srv/anas`。在 Btrfs 上还会把 `data/` 和
`userdata/` 建成独立 subvolume。普通快照默认只包含 `data/`；备份默认同时包含
`userdata/`。不在 Btrfs 上时会说明哪些能力将不可用（快照、数据恢复、升级前自动快照，以及每个用户 Home 的磁盘用量上限），并等你确认。

当外部配置写 `module_source: cn` 且没有 `global.chinese_speedup` 时，受管配置会自动写入
`module_source: official-cn` 和 `global.chinese_speedup: true`，渲染后即
`CHINESE_SPEEDUP=true`。显式 `false` 不会被覆盖。

`init` 会打印一行 `export ANAS_WORKSPACE=…`，但**不会写进任何文件**。要写进
shell 配置得显式要求：

```bash
anas init /srv/anas --shell-init write     # 幂等，带标记块
anas init /srv/anas --shell-init remove    # 撤销
```

默认不写是因为 `ANAS_WORKSPACE` 是机器级全局的：一旦进了配置文件，无论 `cd` 到
哪都以它为准，正好把目录解析要避免的"在错地方跑对命令"重新引了回来。而且它对
cron 和 systemd 单元不生效。

### module 定义从哪来

正式安装从 `module_source` 指向的 OCI catalog 发现 Module。`init --config` 在没有本地
Module 时引导缓存当前包；随后用以下命令解析配置、依赖闭包和不可变 lock：

```bash
anas module update -w /srv/anas
```

缓存位于 `~/.cache/anas/modules/`，workspace 的 `.anas/module-view.json` 指向按
OCI/content digest 组装的只读视图。`plan`、`lock`、`render`、`apply` 和 `config` 命令会
自动使用该视图；deployment 仍冻结完整 Module，因此启动、回滚与恢复活动 deployment 不
依赖 Registry 或缓存继续存在。

源码开发仍可显式覆盖：

```bash
export ANAS_MODULE_ROOT=/opt/anas/modules
```

这个变量要的是 bundle 目录**本身**，不是它的上级。显式 `--module-root` 和
`ANAS_MODULE_ROOT` 的优先级高于 workspace 远程视图。

而且只有一部分命令需要它们：

| 需要 modules | 不需要 |
| --- | --- |
| `module update` `plan` `lock` `render` `build` `apply` | `module list/versions/install` `status` `start` `stop` `restart` |
| `config set` `config explain` `config plan` | `deployments` `rollback` `snapshot *` `backup *` |

这条分界是**改东西 vs 跑东西**。渲染好的 deployment 自带了启动所需的一切——这正是
把 workspace 恢复到一台裸机上、modules 根本不在场也能起来的原因。渲染一个**新的**才
需要那些定义。

新主机已有远程 lock 但缓存缺失时运行 `anas module sync -w /srv/anas`；它只恢复 lock 中
的 digest，不升级。找不到本地覆盖或 workspace 视图时才会报
`could not locate module bundle directory`。

### 启动

初始化时导入外部配置，或用 `config import` / `config set` 更新受管配置，然后：

```bash
anas module update -w /srv/anas
anas apply -w /srv/anas
```

未指定模块名时，`anas module update` 更新配置中直接选择的模块。若 LLNG 只通过 `identity.iam.provider` 引入，已有的锁定版本会保留。要一并更新登录页，请在要导入的配置中显式声明 `modules.llng`，保留已有配置并检查版本约束，再执行上述更新和部署步骤。

`module update` 是普通流程中唯一改变已锁 Module release 的命令，同时固化能力绑定和宿主
快照策略。正式发布用户直接拉取固定镜像；源码构建者才用本地 Module 覆盖并添加
`--build --update-lock`。

### 中国大陆镜像

选择 CN Module 源会默认同时打开运行时开关：

```yaml
module_source: cn
global:
  # chinese_speedup: true  # 省略时自动补入；显式 false 可关闭
```

它把全部运行镜像切换到 CNB，并代理 Nextcloud App Store 与运行时 GitHub 下载。
只有从源码重新构建镜像时才同时设置：

```yaml
global:
  chinese_build_speedup: true
```

该构建开关作用于 Docker Hub、GHCR、APT、Alpine APK、npm、Go modules 和构建期
GitHub 下载；修改后必须执行 `anas apply --build`。任何端点都能在 `env` 中显式覆盖；
完整变量表和 CNB 国内制品发行方案见
[中国大陆镜像与 CNB 发行方案](/developer/china-mainland-build-and-distribution)。

若不是运行预编译的 `anas`，而是第一次执行 `go run ./cmd/anas`，Go 必须先把 ANAS
本身编译出来，此时程序尚未读取配置。首次运行需在宿主机执行
`go env -w GOPROXY=https://goproxy.cn,direct`；启动后的 module hook 构建会自动继承
构建开关生成的代理。

---

## 三、日常运行

```bash
anas status                 # 当前活动的是哪个，验证是否通过
anas start
anas stop
anas restart
anas deployments list
anas deployments inspect <id>
```

以上都接受 `-w`，或者直接在 workspace 目录里运行；也都**不需要 module 树**——它们读的
是已经渲染好的 deployment。

---

## 四、修改配置

重新导入 workspace 外部的 YAML，或者使用 `config` 系列命令。不要直接编辑受管的
`config.yml`。这些命令读取 workspace Module 视图；源码开发覆盖时才需要设置
`ANAS_MODULE_ROOT`（见第二节）：

```bash
anas config import ./anas.yml -w /srv/anas
anas config set global.timezone Europe/Berlin -w /srv/anas
anas config explain nextcloud.domain_prefix        # 改它的代价是什么
anas config plan -w /srv/anas                      # 当前待应用的改动会做什么
```

然后应用：

```bash
anas apply -w /srv/anas
```

每次 apply 产出一个**新的不可变 deployment**，上一个仍留在磁盘上——这正是回滚
得以可能的原因。

有些设置无法靠普通重启生效，因为它们改的是服务**内部**的状态：存在 LDAP 目录里
的口令、需要迁移的数据库。`apply` 会以退出码 4 拒绝并指名是哪一项。安排好迁移之后
用 `--allow-risky` 继续。

移除一个 compute 消费者（或关闭它的 Actions 之类能力）时，`apply` 会撤销该租约在 Incus 上的
受限证书、关闭租约网络并停止其中运行的实例，project 与实例磁盘保留。daemon 不可达导致撤销失败时，
本次 apply 失败并恢复上一个部署；确认 daemon 已永久不存在时才用 `--allow-risky` 继续，此时撤销记为未确认。

声明了端口绑定的 Module（把宿主端口原样转到 Incus 实例）要求宿主先运行过 `incus.configure`，它在二段确认里
批准可用端口范围（默认 30000–32767）。显式写的宿主端口被宿主进程或 Docker 占用时 apply 失败；运行中出现的
冲突、端口占位丢失或规则被改动，记在运行问题里：

```bash
anas issues -w /srv/anas        # 存在未解决的错误时退出码为 1，适合放进 cron
```

端口绑定不带 ANAS 的认证，实例里的服务必须自己认证；HTTP 发布经 Traefik，可以挂 ForwardAuth。

---

## 五、出问题的时候

这是最值得认真区分的一处。

| 情形 | 命令 | 数据会怎样 |
| --- | --- | --- |
| 配置改坏了服务，数据是好的 | `anas rollback` | **不动** |
| 数据本身出了问题——升级失败、迁移搞砸 | `anas snapshot restore <id>` | **回退** |

```bash
anas rollback -w /srv/anas              # 回到上一个 deployment
anas rollback <deployment-id> -w /srv/anas
```

`rollback` 只切换制品，**永不触碰数据**。这一点很重要，因为最常见的情况就是
"我把配置改坏了"——用回退数据来回答它，等于把上次 apply 之后写入的一切都扔掉。

回退数据只有 `snapshot restore` 一条路，它把配置、锁、密钥、状态、制品、数据
一并放回同一个时间点。

### 被拒绝的回滚

如果一次回滚要跨过某个"改写了磁盘数据格式"的 module 版本，它不可能成功：旧代码读
不了新数据。`anas` 直接拒绝，**不提供 `--allow-risky` 绕过**，并指向应该恢复的
快照。

如果 module 对自己的数据格式什么都没声明，版本变化一律按"未知"阻断，可用
`--allow-risky` 覆盖。

---

## 六、快照

快照是**本机的、瞬时的，为撤销一次变更而存在**。需要 btrfs。

```bash
anas snapshot create --label "升级前"
anas snapshot list
anas snapshot show <id>
anas snapshot path <id>          # 打印只读数据路径，用于捞单个文件
anas snapshot restore <id> -w /srv/anas
anas snapshot verify             # 记录在案的快照是否还在
```

`verify` 值得挂进 cron。备份最常见的失效方式，是有人手工删掉了底层子卷，而在真正
需要它的那天之前没有任何人发现。

### 自动快照

省略 `rollback.snapshot.backend` 时，`anas lock` 会检查工作区。若工作区位于 Btrfs
且 `data/` 是子卷，就锁定 `backend: btrfs` 和 `keep_auto: 5`；否则锁定
`backend: none`。普通 render/apply 不会重新探测，只有显式更新 lock 才会重选。

`apply` 会在无法撤销的变更之前自己拍一张：

- module 升级跨过了该 module 声明为"改写数据格式"的版本
- 某项设置的 effect 是 `data_migrate` 或 `credential_rotate`

例行 apply **不会**拍快照。拍了会让保留槽位被普通配置编辑填满，把真正要紧的那张
挤掉。

```bash
anas apply --snapshot        # 强制拍一张
anas apply --no-snapshot -y  # 跳过；必须带 -y，因为这是在放弃唯一的退路
```

### 保留策略

锁定的 `keep_auto` 默认是 5；在 `config.yml` 显式配置后，会在下一次更新 lock 时
覆盖默认值。手动创建的和 pin 住的既不计入数量，也不会被回收。

```bash
anas snapshot pin <id>
anas snapshot prune --dry-run    # 永远先看一眼
anas snapshot prune --keep 3
```

---

## 七、备份与灾难恢复

备份是**把快照送到别处**，这样它能在磁盘损坏后幸存。

规划之前先问清楚这台机器实际能做什么：

```bash
anas backup capabilities --to /mnt/backup
```

它会报告四种模式各自能否运行，不能运行的给出枚举化的原因——"文件系统不对"和
"读不到数据"的补救办法完全不同。

| 模式 | 需要 | 说明 |
| --- | --- | --- |
| `snapshot` | 目标与源在同一个 btrfs 上 | 最快，但副本就在你要防的那块盘上——因此永远不会被推荐 |
| `send` | 两端都是 btrfs，**需要 root** | 支持 `--parent` 增量 |
| `send-file` | 源是 btrfs，**需要 root** | 产出流文件，只能还原到 btrfs |
| `copy` | 目标可写，**且数据全部可读** | 到处都能用；非 btrfs 上唯一可用的模式 |

```bash
anas backup plan --to /mnt/backup          # 只说会做什么，不做
anas backup create --to /mnt/backup
anas backup list   --to /mnt/backup
anas backup verify --to /mnt/backup        # 这个也挂 cron
```

容器只在**拍快照期间**停机，随后立即启动，再进行传输。所以停机时长由拍快照的
耗时决定（秒级），而不是由数据量决定。备份中途失败时服务会被重新启动，这个补偿
在进程被强杀之后依然生效。

多个 workspace 或多台主机可以同时备份到同一个目标。`create` 开始时只清理能证明已被
放弃的中断产物，别人正在写的临时目录不会被动；共用目标的主机时钟需大致同步。判定
规则见 [backup 契约](/reference/contracts/backup)。

### 恢复到一台新机器

```bash
anas init /srv/anas                 # workspace 必须先存在
anas backup restore --from /mnt/backup -w /srv/anas
```

确认恢复后自动发布配置并启动服务。目标主机需要能找到对应的模块包和运行镜像。每用户应用还需预先登记目标工作区和控制服务的专用授权。详见[备份与恢复](backup-and-restore.md)。

---

## 八、哪些操作需要 root，以及为什么

`anas` 以普通用户身份运行。引导式 `anas init` 和 `anas doctor --install` 只在你确认后，为
安装软件、在 root 所有的目录下创建 workspace 目录、登记到 anasd 这几步调用 sudo，并先列出
要执行的内容。除此之外，有三类操作不行，它会如实报告而不是自行提权：

| 操作 | 原因 |
| --- | --- |
| 回收快照（`delete`、`prune`） | `btrfs subvolume delete` 需要 `CAP_SYS_ADMIN`，除非文件系统以 `user_subvol_rm_allowed` 挂载 |
| `send` / `send-file` 备份 | `btrfs send` 需要 root |
| 对已经跑过的部署做 `copy` 备份 | 容器以 root 身份写数据，非特权读不到 |

第一条和第三条的根因是同一个：**容器数据归 root**。所以回收或读取它的任何一份
副本都需要特权，跟用不用快照无关。

实际做法是用 systemd timer 以 root 跑那些定时操作——它们本来就是要定时的：

```ini
# anas-prune.service / anas-backup.service，配对的 .timer 单元触发
ExecStart=/usr/local/bin/anas snapshot prune -w /srv/anas -y
ExecStart=/usr/local/bin/anas backup create -w /srv/anas --to /mnt/backup -y
```

以 `user_subvol_rm_allowed` 挂载也可行，但它作用于**整个文件系统**且无法收窄到
单个子卷，因此它被写成可选项而不是要求。

---

## 九、没有 btrfs 的情况

除了依赖快照的部分，其余都能用：

- 没有 `snapshot` 系列命令，也没有升级前的自动快照
- 没有"数据可回退"这层保护——但 `rollback` 本身照常工作
- 备份只有 `copy` 模式，而服务跑起来之后它需要特权
- 不能限制每个用户 Home 和公共目录的磁盘用量

`anas init` 会在你还来得及换一块盘的时候把这些讲清楚。

### 每个用户 Home 的磁盘用量上限

在 Btrfs 上，Samba FS 把每个用户的 Home 和公共目录各建成一个子卷，管理员在门户里给每个人（以及公共目录）设上限。用量限制默认关闭，由管理员在门户“用户”页的“磁盘用量限制”里开启或关闭：

- 开启就是打开 Btrfs 配额统计（`btrfs quota enable`）。已有大量数据时第一次统计要花一段时间，统计完成后已设定的上限自动生效。
- 关闭就是 `btrfs quota disable`：所有上限立即失效、不再统计用量；已设定的上限由 Core 保留，再次开启后自动恢复。配额统计对整个文件系统生效，开启会带来少量写入开销。

门户通过 Core 的服务接口读写用量与上限，宿主需要先由 root 做一次配置，否则页面只显示“暂时无法获取存储用量”：

1. 在 `/etc/anas/anasd.yml` 打开 `host_actions`，为该工作区登记 `runtime_file_access_root: <工作区>/userdata`，并按[服务 API](/architecture/service-api)登记门户客户端及 `userdata.limits.read`、`userdata.limits.write` 授权（资源只能是 `userdata`），重启 anasd。
2. 运行 `sudo /usr/local/lib/anas/anas-hostd --runtime-write-profile`，审阅输出后保存为 `/etc/systemd/system/anas-hostd@.service.d/` 下的 drop-in，执行 `systemctl daemon-reload`。开关配额和写入上限都要对 `<工作区>/userdata` 有写权限，宿主动作服务默认没有。
3. 在门户参数中设置 `service_api_url`、`service_api_workspace` 和 `service_api_credentials_dir`，然后 apply。门户服务端要能解析 anasd 的域名并用部署 CA 验证其证书。

开启后：

- 门户“账户”页显示本人已用空间和上限；管理员在用户详情页修改某人的上限，在用户列表页修改公共目录的上限。0 表示不限，不能低于已用空间。
- 上限由内核执行：经 SMB 或任何模块写满时都会提示空间不足。
- 文件在本人 Home 内移动是瞬间完成的；移到公共目录跨了子卷，Samba 会用快速复制，用量改计入公共目录。
- 快照和备份会逐个保存这些子卷。恢复后上限需要重新生效：门户会提示“设定的上限尚未生效”，管理员再保存一次即可。

---

## 十、脚本调用

每条命令都接受 `--json`：

- stdout 上**恰好一个** JSON 文档，不需要过滤即可解析
- 进度、警告、日志走 stderr，格式是 JSON Lines
- 退出码取自固定的表

| 码 | 含义 |
| --- | --- |
| 0 | 成功 |
| 1 | 工作已经开始并失败了 |
| 2 | 命令行写错了 |
| 3 | 需要确认但无法取得确认 |
| 4 | 机器不在能执行这件事的状态 |

`code` 和 `reason` 字段是固定枚举。`message` 是给人看的，**不要解析它**。不带
`--json` 时的输出是散文，不构成契约。

非交互调用方应在需要确认的地方带 `-y`；不带且没有终端时，命令会立刻以退出码 3
失败，而不是阻塞等待一个没人会给的输入。

完整细节见 [CLI JSON 契约](/reference/contracts/)。

---

## 十一、常见提示

**`… is not a workspace: no .anas/ directory`** —— 你不在 workspace 里。加 `-w`、
`cd` 进去，或者 `anas init`。

**`could not locate module bundle directory`** —— 这条命令需要 module 定义，而且
workspace 还没有远程 Module 视图。已有远程 lock 时运行
`anas module sync -w WORKSPACE`；需要首次解析或升级时运行 `anas module update -w WORKSPACE`。
源码开发中，`ANAS_MODULE_ROOT` 要指向 `modules` 本身，不是它的上级目录。见第二节。

**`anas rollback requires an explicit -w`** —— 设计如此，见第一节。

**`no backup mode can run against …`** —— 跑 `anas backup capabilities --to …`，
它会逐个模式说明原因。

**`left …/.tmp-… in place: it has no owner.yml`** —— 早于所有权记录的版本留下的中断
产物，或者这样的版本此刻正在写它。确认没有备份在写这个目标之后手工删除；里面的
received 子卷要先用 `btrfs subvolume delete` 删。

**`… is no longer the directory this backup was writing`**（`backup_temp_lost`）——
传输期间临时目录被别处拿走了：旧版本的 `create`、另一台主机在心跳停了 30 分钟之后的
清理，或手工删除。什么都没有发布，重跑即可；反复出现时检查共用这个目标的主机时钟。

**`cannot delete Btrfs subvolume …: needs CAP_SYS_ADMIN`** —— 快照回收，见第八节。

**`crosses data-breaking version …`** —— 你要的这次回滚不可能成功，改用恢复快照。
见第五节。
