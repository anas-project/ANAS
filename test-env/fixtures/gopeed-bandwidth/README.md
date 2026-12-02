# Gopeed 共享 BT 限速内核夹具

管理员显式执行的 Linux 一次性测试，不是安装器或 hostd 入口。使用两个官方
Gopeed Web v1.9.3 进程、两个用户网络命名空间和一个外层私有网络/挂载/PID
命名空间，不创建或修改 Docker 容器，不配置物理接口、宿主路由、防火墙或 NAT。
仅在管理员授权后加载当前内核 IFB（`numifbs=0`），不自动卸载可能被使用的模块。

夹具需要已安装的 iproute2（ip/tc）、Python 3、unshare/nsenter、timeout、mount、
modprobe；不安装软件，不使用第三方 Python 包。测试期间使用临时文件和约几个百
MiB 内存，整个内层执行上限 220 秒。结束后清理执行目录/网络；原始日志、结果和清理收据保存在另建的 root 私有
/tmp/anas-gpd-bandwidth-evidence-* 目录，便于 SSH 中断后核对。取回并归档后可删除这份
证据目录；它不是共享耐久验收档案。失败也检查宿主接口清单。

## 构建与执行

在仓库根目录构建 Linux amd64 测试制品并归档；macOS 应禁用附加资源条目：

```sh
GOOS=linux GOARCH=amd64 go test -c -o /tmp/gopeed-m8-network.test ./internal/runtimelimits
COPYFILE_DISABLE=1 tar -czf /tmp/anas-gpd-bandwidth-inputs-fixture.tar.gz \
  -C /tmp gopeed-m8-network.test \
  -C "$PWD/test-env/fixtures/gopeed-bandwidth" run.py \
  -C "$PWD/test-env/fixtures/gopeed-resource" peer.py
sha256sum /tmp/anas-gpd-bandwidth-inputs-fixture.tar.gz # macOS: shasum -a 256
```

将归档与 prepare.py 放到被授权的测试宿主，确认归档摘要后以管理员执行：

```sh
sudo python3 /path/to/prepare.py \
  /tmp/anas-gpd-bandwidth-inputs-fixture.tar.gz ARCHIVE_SHA256 /path/to/gopeed
```

Gopeed 必须匹配固定官方制品 SHA-256
`8a581d66d1420f9cd188a0cfe1324e26bbaf3270aa251e08158deb685066f208`。
prepare.py 有解压大小、文件种类/名称及摘要限制，只把预期文件复制进 root 私有临时目录。
不要直接在宿主初始网络命名空间运行测试二进制或 run.py。

## 测量边界

两人各下载同一个 32 MiB 测试 torrent 的独立副本，下载共享 2 MiB/s、个人分别
1.5 / 0.75 MiB/s；随后两名真实 BT peer 取回各自完整文件，上传共享 1 MiB/s、
个人分别 0.75 / 0.5 MiB/s。下载与上传均以真实 peer 端 payload 字节计量并核对
SHA-256；另外以无节流 loopback 传输验证源供给明显超过共享上限。

测量跳过 2 秒启动窗口，下载观察 12 秒、上传观察 15 秒，允许 8% 的时间窗口/突发
误差；这是本夹具的保护阈值，不另设正式发布验收标准。内核同时回读 HTB rate/ceil
和双向重定向；额外放入外部过滤规则，确认拒绝修改且原共享池仍完整。

这只证明当前内核上实际 TCP BT 流量经过共享池；不证明 Docker 启动门控、补丁版 UI、
OIDC、UDP/uTP、公网 swarm、后台限制失效处理、连续空间保护或完整 GPD 矩阵通过。
正式结果和制品基线统一记录于 Gopeed 配套计划。
