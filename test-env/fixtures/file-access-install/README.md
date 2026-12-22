# 文件接入的隔离 Docker/Compose 验证

此夹具在 Apple Silicon Mac 上启动一台**没有网卡、宿主共享目录或远程控制端口**的新 Linux VM；唯一磁盘是本次独占创建的 5 GiB 临时文件。不会调用 Mac 已有 Docker、Multipass、远程服务器或生产 AD。VM 内启动独立 Docker 28.5.1、Compose v2.40.3，完成当前源码的文件准备、实际身份和 Core 生命周期验证后关机。

默认执行通用运行链路子集，**身份使用明确的合成数据，不验证 LDAP/Winbind、SMB 登录、Gopeed 协议/UI、宿主限速、配额或恢复**；可选的实际 Gopeed HTTP/API 和 Samba 身份子集见文末。不带 --samba-identity 时，Samba 4.23.6 根文件系统仅提供 Linux 用户空间和版本探测，不配置域或用户。不能把退出 0 汇总为 FILEACCESS/GPD 整体通过。

## 准备与执行

`assets.json` 固定所有输入的大小和 SHA-256。需要预先准备两个目录：一个含 `vfkit`、`Image` 和 `initramfs-virt`，另一个含 `samba-dc-rootfs.tgz`、`docker-28.5.1.tgz`、`docker-compose`、`modloop-virt`。驱动不下载文件，摘要不匹配时在启动 VM 前拒绝。内核/模块固定为 Alpine v3.22 的 6.12.115-0-virt ARM64；Samba 根文件系统为 `anas-project/anas-samba-dc:4.23.6-r7` 的 ARM64 层，准确内容以摘要为准，不能跟随 mutable 标签替换。

使用现有 Go 1.26 工具链和模块缓存，以普通用户执行：

```sh
python3 test-env/fixtures/file-access-install/run_vm.py \
  --assets /path/to/verified-assets \
  --kernel-dir /path/to/verified-kernel-assets \
  --go-root /path/to/go-toolchain \
  --output /path/to/new-evidence-directory
```

输出目录必须不存在，父目录必须已存在。驱动使用 `GOTOOLCHAIN=local`、`GOPROXY=off` 编译仓库中的准备入口、启动检查以及两个测试包；不修改全局工具链。VM 分配 2 vCPU、2560 MiB 内存；所有运行按固定超时结束，仅终止本次启动的 VM。最终删除本次临时磁盘/initramfs，保留编译日志、串口日志、二进制和 `evidence.json`。本机目录不是共享耐久证据库。

## 判据

`FILEACCESS-T-022` 使用真实 Docker 容器。准备入口只获得 CHOWN、DAC_OVERRIDE、FOWNER，进程状态实查三项 capability 与 no-new-privileges。正确引擎身份能够写本人文件和 state；配置为内核只读。错误 UID、额外组、目录对象替换、配置可写、配置挂载范围不准确和嵌套覆盖都必须在负载写文件前拒绝。

`FILEACCESS-T-023` 使用非 root 控制进程和真实 Core/Compose。Provider 身份固定为合成账号，实际目录准备调用 Samba `DirectoryPreparer`；Core 经声明操作调用它、运行三能力准备容器、投影真实用户/组/挂载，再 create/start 并由实际写入证明生效。重复准备保留状态；缺少受保护 runtime projection 时阻止再次启动，stop/down 仍可执行。夹具不包含 Gopeed 产品分支，也不冒充已验证真实目录身份。

Go 测试直接在普通环境运行会跳过这些安装用例。只有上述驱动创建的 VM 才有固定 marker、内核参数、Docker data-root 和显式环境变量；skip 不计通过。原始失败和修复后的结果应记录在 `dev-docs/plans/userdata-file-access.md`。

## 可选的实际 Gopeed API 子集

以下 1.9.3 的引擎及 UI 步骤仅适用于历史基线。当前客户端要求 2.0.0-beta.4，构建按 modules/gopeed/service/Dockerfile 固定的标签、提交和补丁执行。

另行从固定 commit `a5cd53f94c18ac65add684b1113fa5f0b47cc4da` 加仓库 `0001-unix-web-listener.patch` 构建 ARM64 引擎后，可给驱动增加 `--gopeed-binary /path/to/gopeed`。Go 构建使用 `nosqlite,web` 标签并标记版本 1.9.3。用于本子集的 `dist/index.html` 可以是明确的测试占位页；不能把它当成正式 Flutter UI。驱动只复制显式给出的二进制并记录 SHA-256，不拉取源码、下载依赖或自动信任一个版本名称。

`FILEACCESS-T-024` 用当前准备入口及 file/engine guard 运行真实 Gopeed，loopback 提供固定 HTTP 内容。控制面 UID 1000 跨 UID 调用 Unix API，检查任务完成、下载字节、uid/gid/0600、初始配置，以及同一实例停止重启后任务和 socket。第三 UID 实际连接得到 EACCES，错误 API token 得到 401。测试使用明确的 fixture-only root guard release，**不代表 hostd 的网络/配额/完整准入已经通过**；也没有 AD、OIDC、UI、HTTPS/BT 或备份恢复结论。缺少二进制的普通测试会 skip 此项。

## 可选的真实 Samba 身份与 Home 子集

增加 `--samba-identity` 后，仅在本次离线 VM 内建立新 Docker internal 网络、新 `FILEACCESS.TEST` 测试域及成员机。VM 仍无网卡或宿主共享，不能连接已有域。使用已校验的 Samba 4.23.6 镜像根文件系统，覆盖当前仓库的成员模板、原生Home VFS、身份 CLI 和固定身份 schema；这不是已构建的完整 Samba FS 发布镜像，未包含完整应用端口、发现或宿主 LAN 配置验收。

测试使用专用 CA 和证书，真实 LDAPS 校验证书、非管理员只读账号查询、真实成员 Winbind SID/UID/组映射、SMB 登录与本地文件往返。合成的用户名/密码仅属于新建测试域，均在 VM 退出时销毁。禁止接收外部域地址、生产凭据或任意宿主 Docker endpoint。

`FILEACCESS-T-025` 比较 Consumer 首次创建 Home 与 SMB 首次创建 Home 两种顺序，共用生产准备核心；检查未使用用途不预建、Home inode 不改变、真实数字属主/权限、文件通过两条路径一致可见，以及错误 TLS 目标、停用人员或跨用户访问拒绝。缺少显式 fixture 条件为 skip，不算通过。它不验证已运行 SMB 会话的主动撤销、四种共享策略、OIDC、BT、hostd 限速、正数硬配额或完整恢复。

任何失败会保留隔离容器诊断和本次源码/二进制摘要；只清理本次确切名字的容器与网络，再由驱动关闭 VM、删除其独占磁盘。DC 初始化的 SYS_ADMIN 仅授予可销毁 VM 内的测试 DC，不授予成员 Provider 或应用消费者，也不改变正式部署权限。

## 同一真实身份链上的 Gopeed 验证

同时提供 `--samba-identity` 与 `--gopeed-binary` 时，T026 在该新域仍运行时，以 `gopeed` Consumer 上下文重新调用正式 Provider ensure。其完整请求与观察通过固定 root-owned 0600 文件原样交给实际引擎测试；不手填 UID/GID/附加组，不重新创建或 chown 已准备的 Home/Downloads。引擎复用三能力准备、file guard、engine guard 和原生 API。

普通账号及单引号账号分别完成实际 HTTP 下载、同实例重启、任务与文件保留、两代跨 UID socket 和错误访问拒绝。普通与单引号账号均经SMB读回这个Gopeed文件，确认没有第二个文件存储区。原生适配器保持原始账号，不把单引号改成下划线；本用例不证明 OIDC/完整 UI 或 hostd 网络/配额准入。

`evidence.json` 现在单列请求用例的 `checks` 和总体 `passed`。精确匹配测试全名，父测试失败不能被子测试 PASS 的名称前缀误判。即使 VM 正常关机、下载子集成功，T025 的特殊名称失败仍使总体退出非零。

## 原生 Home 扩展构建输入

`--samba-identity` 必须另选 `--native-build-bundle` 或 `--native-module`。前者为本机预先准备的离线tar，包含 `manifest.json`、固定 `samba_4.23.6+dfsg.orig.tar.xz` 和该测试Ubuntu版本的编译器/开发包deb；manifest逐项记录单层文件名和SHA-256，guest在解包安装前复核。源码固定摘要为 `5bdfd84a100c16b28e81afa3226cbc4df6c33687ddbb606999a60b7aa4e0703f`；编译只发生在本次VM，不安装Mac软件。构建使用仓库 `modules/samba_fs/samba_fs/native/build.sh`，生成真实Samba头文件并只链接本扩展对象，拒绝不匹配的Samba运行包版本。

构建输出通过串口 `ANAS_NATIVE_MODULE_BASE64` 留作本地证据，后续可将同一已核验ARM64 `.so` 显式传给 `--native-module`。驱动记录源码输入及二进制摘要，模块加载还检查完整运行版本。此复用不等于可把模块复制到其他Samba版本。正式Dockerfile有独立build stage，最终镜像不含编译器或源码，也不增加daemon。

T027验证原生认证token与有长度边界的二进制请求、共同Home准备及实际SMB。`o'brien`、`o_brien`、空格及`sam%U`同时测试；百分号账号用Samba库的明确用户名setter，避免命令行客户端在认证文件中把%解析成密码分隔符。测试没有删除对其字面名称的要求。


## 精确 Dockerfile 的双架构镜像验证

`--release-build-bundle /path/to/release-build.tar --samba-identity` 使用当前 `modules/samba_fs/samba_fs/Dockerfile` 的全部阶段构建 ARM64、AMD64 镜像，再用镜像自身的默认入口、初始化脚本、CLI 和原生模块启动成员服务；不挂载替代这些产品文件的测试版本。这个选项与 `--native-module`、`--native-build-bundle` 互斥。镜像仅载入本次 VM 的 Docker，不推送仓库，也不部署到已有服务。

这类 VM 为4 GiB内存、12 GiB独占稀疏磁盘，仍无网卡、宿主共享或远程控制端口。构建中的host网络只指这个离线VM，工具只能访问其loopback只读镜像；APT使用原始签名InRelease与Packages及校验的deb，OCI保留原始index/manifest/blob摘要，Go依赖使用go.sum，Samba源码仍检查Dockerfile内固定SHA。不能以关闭签名或修改构建脚本替代缺失输入。

输入tar由管理员预先准备，包含`context/`（Samba FS构建目录原样副本）、`shared/`（Dockerfile显式COPY的公共源码和go.mod/go.sum）、`assets/`及根`manifest.json`。manifest每项为相对文件路径、SHA-256和字节数。assets包含经OCI清单校验的BuildKit 0.25.1工具包、Ubuntu的qemu-user 10.2.1 ARM64包、原始Ubuntu/Go registry对象、两架构的APT元数据和包闭包、Go模块代理及固定Samba源tar。归档/构建输入和最终镜像ID留在证据中；本夹具不根据一个版本标签自动下载或信任任意文件。

`build-release.sh`仅在显式marker和准确Docker data-root匹配时工作，使用QEMU包自带的转义ASCII规则为本VM登记AMD64解释器。**AMD64构建及运行属于ARM64 VM内的用户态模拟，不等于物理AMD64内核验收。** 最终镜像中不保留编译器、构建源树或模拟器。

T028包含离线mirror的路径/HEAD/Range反例、构建依赖源契约，以及真实镜像启动后的身份/SMB检查。`evidence.json`分开记录两架构构建与运行结果；构建成功而服务未就绪仍是失败。它不覆盖正式hostd准入、完整Gopeed UI/OIDC、全部共享策略、事件撤权或备份恢复，准确执行状态以配套计划为准。

## 有限范围的 DNS 诊断

与 `--release-build-bundle`、`--samba-identity` 一起增加 `--release-dns-probe`，只构建原 Dockerfile 的 AMD64 `samba_runtime` 阶段并运行其原始初始化。用于快速复现入域、机器信任和 DNS 登记，不编译或验证原生文件扩展，不能代替完整双架构镜像验收。该测试使用独立 `samba-fs-dns` 镜像标签，结果明确带有 diagnostic-only scope 和独立 DNS 用例名称，不冒充 T028 通过。

生产登记脚本提供固定阶段/退出码/错误类别；原始工具输出和票据缓存不写入服务日志。T029 注入认证、初次/最终查询、更新、读回及进程失败，核验未知查询错误不会触发DNS写入、成功缺项仍被拒绝、诊断没有秘密和临时目录被清理。真实运行仍只在离线新域完成，不允许使用现有域凭据。

## 原生 AMD64 的独立复测

用户态模拟中的 `fexecve` 失败不能作为原生 AMD64 运行结论，也不能据此让产品退回可替换的路径执行。原生复测由实验所有者在已授权测试机上新建 KVM 虚拟机，校验只读基础镜像和输入摘要、核实可用内存，以非 root hypervisor 运行；网络为限制外连的用户网络，仅开放准确的 loopback SSH 转发，不连接宿主目录、既有Docker socket或生产网络桥。实验前后比较宿主容器/网络/服务/路由基线，正常关闭并确认监听器和独占磁盘消失。

`native-guest.sh` 只能在该新建客户机内部执行：要求root、x86_64内核、准确内核marker和临时cloud-init身份，且不存在 `/fixture` 或Docker socket。核对输入后才安装提供的Docker工具，并使用独立data-root与既有 `build-release.sh` 构建当前Dockerfile；不注册用户态模拟器。脚本不是宿主安装命令，不能直接在现有服务器运行。

离线bundle在构建前核对作用域、逐文件SHA以及Dockerfile/go.mod/go.sum和非空模块zip配套元数据，空代理立即拒绝；真实依赖图和模块内容仍由Go及go.sum验证，不使用测试自制校验替代。

两种实验使用相同镜像准入与SMB测试断言。结果解析的架构范围必须由调用者明确给出：默认仍要求ARM64和AMD64都出现；原生AMD64专测才可显式指定 `architectures=("amd64",)`。缺项、重复或错误架构依旧拒绝，不能从输出反推一个较小的通过范围。SIGTERM/中断分别记录非零退出，不把超时当作成功。

本次实际执行的客户机脚本、编译输入、镜像ID、测试退出和清理证明以统一文件计划§16记录的逐文件摘要为准；本机源契约测试不代替原生运行验收。

## 实际 Core／任务队列／hostd 准入子集

`--gopeed-admission --gopeed-binary /verified/api-engine` 在新建无网卡/宿主共享VM中运行GPD-T-003；与release-build或samba-identity模式互斥，不能混合来源后冒充全部通过。普通文件准备/Core/固定引擎回归仍独立执行；新增准入用例不使用测试root直接release，而是调用实际非root任务服务与真实anas-hostd二进制。

测试专用 `admission-init` 作为客户机PID1，为固定hostd socket提供真实Accept=yes连接fd，使客户端的PID1/root peer检查仍执行。它只在准确内核marker和新建fixture中启动并回收子进程，不是产品服务管理器或正式systemd unit/capability sandbox验收。当前产品不新增daemon。固定版本/commit注入所有测试二进制，并写入该VM的root-owned安装登记；不更改已有系统登记。

人员合成，但DirectoryPreparer、窄范围三能力准备、当前v5投影、受管Compose start/stop、journal/lease、hostd凭据/动作、veth 网络隔离和 Gopeed API都实际运行。用隔离内部桥上的HTTP源执行下载，既无物理外网流量，也不把此测试视为真实AD/IAM或饱和稳态带宽测量。部署清单可写、低空间或不支持硬限时拒绝启动。运行中拒绝过期代次的准备请求，按当前代次检查工具后仍须就绪。真实ready后撤权或最终审计失败必须确认原实例退出，旁观服务保持原generation。

驱动要求新输出目录，保存每个独立检查和scope，VM退出与测试通过分开判断。最终VM必须回收自身磁盘/initramfs。此入口不验证正式UI/OIDC、服务HTTP授权入口、全部预算/BT/硬配额/目录事件及恢复；相关结果属于Gopeed计划与用例，不放入通用文件共享需求。

## 原生 systemd 激活子集

`native-systemd-guest.sh` 只能由外层受控实验 owner 在全新 x86 KVM 客户机运行：要求准确内核 marker、cloud instance 身份、systemd PID1，且不存在此前的 Docker socket、fixture 和 hostd 安装。输入须逐项校验摘要。它安装离线 Docker 工具、启动独立 data-root，再由 `systemd-run` 执行 `TestGopeedInstalledSystemdHostdAdmission`，不会在物理宿主安装服务或修改既有 Docker。

测试使用仓库原始 hostd 服务模板、按安装器规则登记 UID/GID 的 socket，以及生产 `RuntimeWriteProfile` 生成的精确只读绑定。固定的启动前探针不授予额外权限，在同一个服务隔离环境内实际验证 `NoNewPrivileges`、工作区写入 EROFS 和未登记 Home 不可见；任一失败会阻止激活。实际 Core、任务队列、hostd、内核网络隔离、API 引擎和晚期失败停机的断言复用原安装用例。

该入口不是公共 `install.sh` 下载与安装验证，也不等于运行了完整 anasd HTTP 服务、真实 IAM、正式 Gopeed UI、共享撤权或完整恢复。人员仍为明确合成身份。准确通过与失败轮次、制品摘要和宿主保护结果记入 Gopeed 计划 §35，不能从脚本存在或客户机关机推断用例通过。外层 owner 必须验证基础镜像、预置单次 SSH host key、记录物理宿主前后只读基线，并定向清理本次 VM、磁盘、密钥和转发端口。

## ln 上的实际 HTTP 服务授权与网关进程

`native-http-guest.sh` 只供既有隔离 owner 流程创建的新原生 x86 KVM 客户机执行；它检查内核、cloud 实例和全新 Docker 作用域，不是 ln 宿主安装脚本。客户机内部运行 root `anasd`、UID1000 Gopeed 网关和用户身份引擎，hostd 使用当前 systemd socket/template 与准确只读文件配置。TLS 私钥保持 root:root 0600，不引入非 root 私钥例外。

GPD-T-007 使用真实二进制、网络HTTP/TLS、服务凭据交付和动态宿主授权；OIDC签名提供方和人员明确是测试合成数据，外部TLS代理也为仅客户机loopback的夹具。网关的host网络仅用于这个无外部业务连接的客户机测试，并非正式产品拓扑。验证账号登录、服务grant撤销不唤醒、代理实际下载、普通退出保留任务、策略撤权实际停机以及新认证后的显式恢复。不据此宣称正式IAM/UI、双用户预算或完整安装器通过。

外层 owner 在测试前后只读核对 ln 既有容器、Docker服务/网络/volume、防火墙及路由10项基线。所有写入仅发生在新VM、该轮独占磁盘/密钥/种子/loopback端口及证据目录；不重启或重建 ln 的既有容器，不挂宿主 Docker socket、不执行全局清理。结果必须同时满足测试断言、退出/清理和宿主基线一致，失败或未执行不能因正常关机而计为通过。

## 双用户实际容量与选择性撤权

`native-multi-guest.sh` 沿用同一新建原生KVM隔离边界，运行GPD-T-008。它不是宿主安装脚本，禁止在已有Docker环境执行。独立客户机中为两个不同UID准备真实Home/Downloads、state、只读配置与IPC，使用不同实例和token；实际anasd、网关、systemd hostd与固定API引擎处理全部启动和停止。人员和签名OIDC仍明确合成，不能代替真实AD/正式IAM/UI验收。

场景依次为人数上限一但内存充足、人数上限二但内存仅容纳一人、两人均可运行。测试只重启准确网关并改变其既有运行配置，核对引擎generation不变及启动恢复正确计数；这不是正式plan/apply配置流程。满容量不抢占原任务，普通退出不释放名额。同用户并发唤醒核对真实Docker start事件。跨用户任务/文件读取及伪造身份头配合正向本人访问验证；固定Gopeed对未匹配任务的DELETE可能返回成功，故必须以原属主任务/文件不变判断，并加入本人删除实际生效的正向对照。

撤权发生在已开始的真实认证文件响应期间，要求流被截断、本人实例实际退出、另一人的generation/任务保留。新认证必须显式恢复，恢复动作自身不启动。文件字节、两种真实属主和权限均独立检查。预设的小流量和低文件响应速度用于可复核撤权，不是饱和稳态吞吐测量；全部结果和失败轮次只记录于Gopeed配套计划§37。外层owner仍须逐轮验证ln原容器及网络等十项基线、定向清理本次VM与密钥端口；不能从脚本存在或干净关机推断测试通过。


## 原生 LLNG 与官方 Gopeed UI 子集

`native-llng-ui-guest.sh` 继续要求全新 KVM/cloud/内核 marker、独立 Docker data-root 和逐项输入摘要；它不能在 ln 宿主直接运行。`GPD-T-010` 使用真实固定 LLNG 2.23.4 处理 Demo 登录和 OIDC，使用真实 gateway/anasd/systemd hostd 唤醒两个独立引擎。测试数据不属于生产 AD，未构建完整 ANAS LLNG Module 镜像。

UI 来自固定 Gopeed 1.9.3 官方发布包的内嵌文件，保留源提交与逐文件摘要；本轮引擎只应用已登记的 Unix listener/umask 补丁，并嵌入核验后的完整 UI。浏览器观察资源摘要，通过真实 Flutter 控件创建下载，再核对实际文件、独立 UID、跨用户拒绝和普通退出。不把同版本 API 占位构建或直接 POST 任务当作 UI 验收，也不宣称重建了正式 Flutter 镜像流水线。

`gopeed-llng-official-ui.mjs` 必须收到本次 owner 发布的有限 ready 文件，只允许准确 issuer/origin 和本轮证书 SPKI；浏览器不访问其他来源。LLNG 在无 ID token hint 时的原生退出确认由真实按钮完成，不强行要求无确认跳转、不把 ID/access token 送到 URL。退出后原应用访问拒绝，再次授权需实际 IAM 交互；后台任务与另一用户保持。

镜像导入预算与普通 Docker 操作分开，设置阶段仍有硬截止时间。测试会校验实际 nginx 端口及 discovery issuer，不以进程存活当作就绪。产品、浏览器、guest退出、VM清理和物理宿主基线分别判定；任何一项失败都不能因为正常关机而报告通过。原生访问日志可能含授权查询参数，仅限 root-private 证据，不进入常规输出；浏览器报告只含阶段、去查询的页面地址、控件元数据及源码摘要，不保存凭据值。最新结果见 Gopeed 计划 §38。


## 真实 AD 与原生 IAM/UI 组合

`native-ad-llng-ui-guest.sh` 在准确标记的新原生KVM客户机执行GPD-T-011；外层owner必须继续检查宿主可用物理内存、已核验输入和前后十项基线，不操作现有Docker。finance是用户授权的可选测试机，不代表允许复用其已有业务容器；本轮只读预检后仍在ln的新VM执行。

新域来自核验过、未含sam.ldb/secrets/keytab的固定Samba镜像，人员仅为本次临时账号。目录CLI使用只读AD绑定和实际Winbind，LLNG使用真实AD密码/anchor，浏览器沿当前官方UI操作。测试成员只运行文件身份需要的Winbind；这条组合不代替之前独立原生SMB验收或完整镜像重建。

运行前从本轮固定的 LLNG 2.23.4 官方镜像提取 `/usr/share/perl5/Lemonldap/NG/Portal/{Issuer/OpenIDConnect.pm,Auth/AD.pm}`，按 `modules/llng/llng/Dockerfile` 应用 0001 和 0002 补丁。将补丁后的文件按相对 `/usr/share/perl5` 的路径放入 `/inputs/llng/` 并加入校验清单。测试只读挂载这两个文件，确保目录撤权能按授权识别会话。

生产AuditFollower/normalize_change/EventJournal由一个仅客户机的读取程序跟随真实DSDB日志；它不是完整身份锚点维护daemon验收。实际移组/停用通过DC LDAP产生审计，不能写合成journal行或直接调用Gopeed撤权来冒充事件链。LLNG使用当前AnasOIDC与DirectoryWatch/DirectoryRevoke模块、真实原生会话及策略接收者记录；状态在客户机内保留到结束。没有新的HTTP管理接口。 测试在首次登录前按正式 `lmConf.json` 的会话/授权分离边界，给SSO与OIDC配置不同的原生File存储目录；这代替正式模板的两张独立SQL表，不将已发授权转移到空库，也不把官方默认的混合存储当作完整Module配置。

目录变更客户端使用明确的测试管理员DN和严格LDAPS绑定：临时CA除服务器证书外还生成并验证签名CRL，保持 `tls verify peer=as_strict_as_possible`。在浏览器执行前只读核验同一修改客户端能查询准确anchor，并要求连接同一监听器但使用证书未包含的IP主机名时失败；不关闭证书校验或用本地sam.ldb修改代替网络审计。普通异常只输出阶段、类型及数字LDAP结果，完整异常仅写客户机内0600的私有诊断。

目录移组/停用验收同时要求准确DN/属性的新Modify事件、递增事件序号、原生watcher已提交的cursor/健康状态和零pending，以及真实运行实例已停止。只出现事件或仅观察容器退出都不足以通过，不在断言中强制触发reconcile。旁观用户的generation和原文件仍需核验。

跨进程结果文件必须先写本目录临时文件，再原子rename发布：包括客户机ready、外层browser-stage、SCP送达的browser-result和最终客户机结果。仅存在/非空不能证明JSON已传完；不能用捕获解析错误并假报通过代替原子交付。SCP临时文件只在完整传输成功后更名，客户机安装也先写私有临时名；该约定不改变产品状态或放宽验收。

每轮输出必须区分初始化、实际浏览器、实际目录停机和回收；缺少任何断言不能因正常关机而通过。私有AD/IAM诊断逐文件保存，缺少一项不能丢掉其他已有日志；普通输出只给阶段与摘要。历史宿主基线差异必须保留失败，不得用后续一致覆盖。当前执行结果、制品和未覆盖范围见Gopeed计划§40。

## 真实目录重新准入与失败通知重试

同一受控 `native-ad-llng-ui-guest.sh` 只接受额外的固定 `--recovery` 选项，运行GPD-T-012；不接受任意测试名称或命令。它先走完整AD/IAM/UI子集，再用原账户和原实例核验重新入组/启用、实际新登录和同源显式resume。恢复阶段通过固定schema和原子文件交换有限的阶段结果，不开HTTP管理接口，也不导出浏览器cookie/JWT。

故障注入只让真实回调经过的测试TLS代理返回503，不修改或生成token，不拦截普通API。监听器只按准确PID、UID和argv定向重启；持久pending与原cutoff必须继续存在，再次准入不能清空未交付通知。接收方持续返回 503 时，目录游标须覆盖撤权和后续重新准入事件，不能等待应用确认。投递恢复后，真实旧会话应失效，新授权与另一人的实例不能被旧通知停止。Go管理API独立检查恢复动作自身未启动实例，随后本人请求复用原task ID和文件。

该用例不声称验证官方Flutter恢复按钮、全部故障/保留期溢出、生产数据库会话库或完整Provider发布镜像。实际结果、失败和ln保护状态记录于Gopeed计划§41；不能以浏览器成功、静态检查或正常关机单独判定通过。

恢复场景在原生ext4客户机中明确要求Docker overlay2，并核对实际driver；默认旧场景仍使用vfs。选择写时复制以减少一次性准备容器复制大型UI镜像的成本，不改变Core准备期限，overlay2不可用时直接失败。这个选项只影响本次新客户机的独立Docker，不安装/更改物理宿主Docker配置。

## BT中途恢复固定子集

`native-ad-llng-ui-guest.sh --bt-recovery` 只在现有严格标记的新x86/systemd客户机中运行。它继承真实目录/IAM/UI与恢复确认流程，使用原source容器内的固定Go标准库BT peer，不添加产品运行服务。两份固定私有torrent分别从data元数据和magnet创建，最初只公布两个完整分片；其余分片只能由客户机测试的独占文件marker开放，没有HTTP管理入口或公网peer。

真实peer的元数据、block、bitfield/have记录与任务状态、文件inode/实际内容相互核对；文件长度可能来自预分配，不能代表已下载。暂停任务在独立内容检查后才允许显式继续。此测试不等于公网BT群集、全部UI控件、稳态限速、持续做种或完整发布镜像验收。新增源协议反例可通过 `go test ./internal/runner -run '^TestBTFixtureProtocolAndValidation$'` 在本机loopback执行，与实际安装结论分开。

记录回放只能证明已保存的wire观察，不触发新的安装：设置 `ANAS_BT_RECORDED_WIRE_LOG` 为本次已保存的 `bt-source-requests.jsonl` 的准确绝对路径，再执行 `go test ./internal/runner -count=1 -run '^TestBTRecordedRecoveryWitness$'`。缺少显式路径会skip，不算运行通过；读回有1MiB上限。观察器要求同一已见handshake的连接先通过bitfield或HAVE声明原片，再请求缺失片，重新下载原片、跨连接合并或事后HAVE均不是该证明。对应纯反例为 `TestBTResumeProofRequiresPriorSameConnectionPieces`。

固定依赖权限探针见 `modules/gopeed/engine/patches/bt-permissions-test.go.in`：在独立固定上游构建树中以非root执行生产storage公开API，比较part提升前后对象/0600以及0400写入拒绝。这个专用探针不是整个上游测试套件；所用实际Linux二进制、固定源码及补丁SHA由配套计划§43追踪，不能以只运行本机源协议反例替代。


## 完成种子的真实空闲与退出行为

`native-ad-llng-ui-guest.sh --bt-seeding` 仅选择GPD-T-017新原生客户机测试，不接受任意命令或宿主Docker。两个真实AD人员通过原生IAM及官方UI创建普通下载，Alice的受控BT任务完成后保留做种，普通退出后关闭浏览器。测试源最初不请求数据，超过两个30秒idle窗口后，应只有普通HTTP用户的实例自动停止。

随后通过本次准确source目录下的文件marker让原peer成为leecher，它逐块校验Gopeed发来的真实上传。无HTTP控制API、外部peer或webseed；上传字节不是从状态计数推断。新真实登录后通过本人的公共Pause API停止原done上传，再独立核对无新上传、自动空闲退出以及原文件对象/权限/内容。操作不是Flutter已有完成任务停止按钮的声明。

原始测试超时、中断、客户机清理与宿主严格基线分别记录；路由或其他基线变化不能通过删除变化项来消除。单纯正常关机或源码对照通过均不代表完整安装成功。当前已知范围与实际执行见Gopeed计划§44。

## 独立的小内存原生做种持久化

`native-seed-persistence-guest.sh`只供准确内核/cloud/文件标记的全新1024MiB原生客户机执行，外层仍保留512MiB宿主余量并核对十项严格基线。输入只有固定引擎、当前runner与离线Docker工具；不启动AD、IAM、浏览器或Core/hostd，不把小场景冒充缩减后的完整验收。

GPD-T-018实际接收BT上传，依次检查普通停止/重开继续上传与显式停止/再重开不上传，原任务库和文件对象不变。所有Docker指令显式使用客户机独立socket/data-root，仅移除准确测试容器/网络/镜像。结果必须同时包含测试PASS、正常退出/定向回收与宿主保护，不能因从API读到Uploading=false而忽略真实peer或数据库重开。执行范围与失败记录见Gopeed计划§45。

## 可见的本人做种策略与停止

GPD-T-019沿用 `--bt-seeding` 原生场景：初始keep=false，用户真正点击ANAS页面的加载/保存控件。先选5秒和禁用比率，以准确第二magnet任务观察done/uploading后自然结束；之后用户勾选持续做种，才建立原连续种子任务。客户端独立比较除三字段外完整配置、另一用户配置、错误CSRF和管理员配置写拒绝。

第二浏览器新认证后停留同一固定做种页，确认读取到之前本人设置；改变未来默认条件不应停止已运行worker，再点击原task对应“Stop seeding”和确认框。原生观察继续核验65秒无peer期间正确保留/普通HTTP对照退出、真实peer上传及停止后原inode/0600保留；有限条件任务未被顺带删除或重启。BT测试任务的创建仍通过本人公共API，不能表述为全部Flutter BT控件验收。

0004配置发布补丁的失败存储、并发和原生Bolt重开探针在独立固定生产包中运行；它不替代安装或完整发布。页面控制选择和实际有限时停止与比率阈值场景须区分：本场景实际验证时长条件；比率字段保存和原生映射验证不自动算作实际达到阈值的上传实验。测试仍只对准确新客户机操作，宿主保护失败不因页面或BT通过而覆盖。

## 比率阈值与原设置实际重开

GPD-T-020延续 `--bt-seeding`，第二浏览器通过当前ANAS控件保存keep=false/ratio=0.25/seconds=0，并明确停止原连续种子。旧空闲检查仍完整运行。随后本次隔离管理API重开原容器，读取原生库；第三份固定bt-ratio.bin由精确私有Unix API创建，不将其冒充Flutter任务按钮，也不从测试写原生配置。原文件和另一用户继续保留。

source对所有连接共用256KiB接收预算，达到该预算时原生0.125比率必须仍在上传；只能由本次客户机固定marker开放后续请求。每个被计入的16KiB块先有同一握手连接上的准确请求并且实际内容校验成功。只发请求、坏数据、重复/错位回执和跨连接拼接都不能当作阈值证据。达到0.25后自然停止时原进程仍须运行、代次不变，不能由Pause或终止进程替代。

原容器再次正常停止/重开后，用户三字段、其他完整配置、原task ID/完成状态及全部原文件inode/实际UID/GID/0600/内容必须保持；独立peer无新上传，source和另一用户运行代次不变。设置和协议精确探针、单元/race、实际运行以及十项宿主保护的范围分别记Gopeed计划§48。比率不是硬字节上限，本用例不证明公网群集、稳态吞吐或所有磁盘故障。

## 多用户饱和带宽

`native-ad-llng-ui-guest.sh --bandwidth`只在准确新原生KVM客户机中选择`TestGopeedInstalledBandwidth`，与原恢复/做种行为场景分开。它重用当前身份与受管运行链，不接受任意测试命令。新的固定源在原source容器提供四份8MiB载荷；HTTP支持Range，TCP BT按标准握手/流水线请求传输并逐块验证，无源端节流。模式变化只能通过客户机准确目录的固定文件marker，读回统计接口不允许写操作。

外层owner沿用浏览器checkpoint传输，固定阶段为`bandwidth-files → bandwidth-running → bandwidth-window → bandwidth-complete`。它只交换schema/阶段/测量结果，不传浏览器Cookie或后端凭据。两个原生登录浏览器各两条正文流与内核上传窗口重叠；原始HTB JSON和完整窗口结果分别保存在客户机私有日志。测量窗口、突发与容差在计划§49执行前冻结。新增纯反例可运行`go test ./internal/runner -race -count=1 -run '^TestBandwidth'`；缺少真实安装标记而skip，不算实机通过。

## BT完成提交的固定源码反例

`GPD-T-022`直接运行固定Gopeed的`Fetcher.isDone`、实际torrent客户端和原生file storage。先把准备好的独立构建树绝对路径放入`ANAS_GOPEED_COMPLETION_SOURCE`，再执行`python3 test-env/fixtures/file-access-install/verify-gopeed-completion.py`。树中必须已应用固定补丁并有离线依赖；脚本禁止取网，校验模块和完成函数源码摘要，不修改共享模块缓存。它只在准确包目录中独占创建一个临时测试文件，退出时回收。

在不含0005的固定原源码树使用同一命令加`--original-counterexample`，只有准确观察到“存储未提交却报完成”、且没有panic或DATA RACE，才算反例建立。常规模式必须通过同一探针。测试阻止最后分片的`MarkComplete`，独立观察`.part`与最终名，然后释放并验证最终内容；不能用延迟或等待被测返回值来掩盖错误。原失败、修复后的本机race与真实安装结果分别记Gopeed计划§49。

带宽浏览器在管理员受管重启后，对首个明确503的本人GET允许且仅允许一次额外读取。它不重放写请求或401/403，保留两次状态用于核对旧运行代次失效与新状态确认。精确任务路由、跨用户Range与正文内容仍必须通过。

## 限流故障与管理员准备恢复

`native-ad-llng-ui-guest.sh --limits-recovery`选择GPD-T-023，复用严格新客户机标记、2048MiB客户机/512MiB宿主保留及独立Docker。真实目录/IAM/官方下载任务建立正对照后，先受管停止两用户，再仅改变本次准确IFB的root、个人类/ceil、direct queue或alias。真实start须在启动前拒绝；恢复使用已运行的UID1000管理员任务队列和产品hostd，不用测试tc直接重建成功规则。固定检查点只传序号和prepare/stale-generation/stale-digest三种模式，不是产品接口。

外来alias、过期请求和有活跃写入者时的prepare均应拒绝；恢复之后原task及文件对象/属主/权限/字节和旁观服务必须保持。目录监听器就绪失败只记录health是否可读/可解码、checked/pending和观察时刻，原25秒期限与10秒新鲜度不变，不记录完整会话、cursor或通知token。

该场景不验证运行中删规则的即时监测，也不代表完整管理员plan/apply。功能、实际VM/密钥/进程/端口回收和十项宿主前后基线分别判定：即使本次资源全部移除，既有容器/路由等变化也不得算保护通过。当前失败、备用主机条件及证据见Gopeed计划§50；缺少最终断言的运行不因编译或初始化通过而被记为通过。

## 公共BT多文件、magnet与人工暂停重启

`native-gopeed-public-bt-resume-guest.sh`只接受零参数并要求新客户机的内核/cloud/文件marker和独立Docker data-root。外层在启动前检查2GiB加512MiB保留量、无其他QEMU与十项宿主基线；部署后的测试域/成员/下载器均只在客户机内，不能用已有宿主Docker或业务目录替代。

它执行GPD-T-038：四种共享模式各自进行三文件torrent和magnet，源只广播两片、手动暂停、同容器正常重启、明确继续及缺片完成，逐文件核验原生权限和SMB协作。magnet走真实BEP9元数据，不以HTTP正文或task=done代替。原始peer事件限定epoch/连接/操作/片号，不存生产凭据。输入归档、CLI/测试和六补丁当前引擎逐份摘要留存；当前使用测试引擎覆盖，原发行镜像重建仍是独立阻塞项。

客户机退出后外层须先确认关机，再定向删除本次磁盘、seed、密钥和转发监听，并独立比较宿主基线。目录校验、跳过测试或正常关机都不是功能通过，准确轮次结果集中于Gopeed计划§65。

### Gopeed 原生客户机的触限、可信下载和模块移除

以下检查只用于 nans.lan 上有独占磁盘、无宿主共享、启用受限网络的临时 KVM 客户机，沿用原生客户机引导、发行制品摘要、双人浏览器及宿主清理检查。

- GPD-T-008 使用客户机现有的 /usr/bin/python3 作为有界负载进程。需要 cgroup v2 和支持直接在指定控制组创建子进程的内核。核对实例和限额后只在 Alice 引擎的控制组运行，不能退回到上级控制组。另用内核事件计数与 Bob 文件读取证明触限和隔离。
- GPD-T-037 的 HTTPS 分支在 --public-home 输入内加入只含一行 raw.githubusercontent.com:443 的 https-source 文件。客户机所有者在启动 guest-run.sh 的同一条 SSH 连接上增加 -o ExitOnForwardFailure=yes -R 127.0.0.1:19443:raw.githubusercontent.com:443。临时文件源经隔离网桥转发原始 TLS 字节，只有 Alice 客户机容器的 hosts 文件加入该源映射。引擎使用原镜像的 CA 证书及原域名。只请求固定版本的 Go LICENSE。不要配置通用转发或关闭证书校验。
- GPD-T-037 的移除分支使用另一台 --public-release 客户机，输入中加入只含一行 gopeed 的 module-removal 文件。两人重新登录并开始读取后，将浏览器 ordinary.json 作为第一阶段 origin-ui-browser-result.json 交给客户机。客户机内工作区所有者执行停止和移除。检测到 /fixture/removed-ready 后在浏览器证据目录创建 removed-ready，最后送回 browser-result.json 至 /fixture/removed-result.json。会话保留在浏览器内，拒绝未开始的流、完整读完且没有截断的流或缺少最终检查的结果。独立检查 MODULE_REMOVAL_VERIFIED 和客户机、宿主清理结果。

### torrent 权限回归

从 Gopeed v2.0.0-beta.4 的干净源码依次应用发行镜像中的补丁，包括 0010。保持原始模块缓存只读。在该临时源码树的独立测试子目录，将 private-creation_test.go.in 放为 private_test.go，使用 go test -c -mod=readonly -tags nosqlite 构建 bt-storage.test。将 bt-permissions-test.go.in 放为独立的 main.go，使用 go build -mod=readonly -tags nosqlite 构建 bt-permissions。两个程序均按客户机架构编译并进入输入包 bin 目录。公共共享测试先以非特权账号检查文件完成、拒绝写入与私有目录创建，再使用原发行镜像检查真实下载和共享 ACL。

GPD-T-008 和 GPD-T-017 的 ENGINE_USAGE 记录来自隔离客户机内首个引擎容器。按 Compose 项目和服务定位唯一运行实例，再核对 PID 和 cgroup v2 路径。cpu_us 是区间 CPU 时间，memory 和 file_cache 是结束时的内存及文件缓存字节，缓存已计入内存。read、write 是块设备计数字节增量，rx、tx 是非回环网卡收发字节增量。页缓存、延迟回写和 Unix 套接字会使读数与任务字节不同。download-verify-extract 包含下载和校验解压全过程。读数仅用于对应制品、并发和限额下的观察。
