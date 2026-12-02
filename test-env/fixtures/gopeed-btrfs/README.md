# Gopeed 私有 Btrfs 内核夹具

这是通用私有用途卷的后端测试，不启动 Gopeed/Docker，也不代表 GPD 正式 E2E 通过。执行器只能由管理员显式调用，不安装到服务，不向普通请求开放。

先在仓库构建 Linux 测试制品并记录未压缩二进制的 SHA-256：

```sh
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go test -c -ldflags='-s -w' -o /tmp/runner.test ./internal/runner
sha256sum /tmp/runner.test
gzip -c /tmp/runner.test > /tmp/runner.test.gz
```

在已授权 Linux 测试宿主创建本人临时目录 `/tmp/anas-gopeed-btrfs-upload-XXXXXX`，上传为该目录下的 `runner.test.gz`。将目录、二进制摘要和本脚本一并审阅后，由管理员运行：

```sh
sudo bash prepare-image.sh /tmp/anas-gopeed-btrfs-upload-ABC123/runner.test.gz <未压缩二进制的64位SHA256>
```

脚本要求 root、已加载的 loop、Btrfs 工具和至少 1 GiB 的 /tmp 可用空间。它只格式化 root 私有新目录中的 512 MiB 稀疏常规文件，在私有 mount namespace 挂载、仅对此新文件系统开启并等待 qgroup、运行固定三个测试，120 秒超时后也会卸载和删除自己的镜像。它不选择块设备，不修改既有 /data、挂载配置、网络或 Docker。完成后删除自己的上传目录；不要以通配符清理其他任务目录。

测试包含：普通父快照与未知子卷拒绝；已取消消费者的用途卷 snapshot/send/send-file/copy 四种真实往返、冻结后源写入、原硬配额重建及不复活授权；非 UTF-8 文件名/链接目标的摘要区别及文件往返。异常字节路径检查放在新镜像内，不要求开发机文件系统支持这些名字。

工作区不包含已运行制品和原始日志。配套计划记录每次源码/制品摘要、失败重试与最后结果；这里的测试不能替代 Provider、真实容器、共享带宽、低水位、完整数据量和升级/中断矩阵。

## hostd 配额与共享池后端夹具

同一 prepare-image.sh 也可接收以 `go test -c ./internal/hostaction` 构建的
Linux 测试制品（上传时仍使用 runner.test.gz 名称），只执行固定的
`TestHostRuntimeLimitsNativePrivateBtrfs`。它额外创建私有网络命名空间；管理员需事先
准备 IFB，不在测试中改变全局模块状态。核对真实额度修改/回读、原 registry 更新、
共享池准备、运行写入者与过期版本拒绝，以及非 root 属主的读取和更新。

这里用固定私有测试 seam 代替实际 Docker/服务配置，内核 qgroup 和 IFB/HTB 真实执行；
不代表安装版 hostd、systemd、Docker 或完整 Gopeed 验收通过。
