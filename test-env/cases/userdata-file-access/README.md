<!-- Generated from cases.yml by cmd/gen-test-case-docs. DO NOT EDIT. -->

# userdata 个人与公共目录、SMB 与运行绑定契约及隔离内核子集

> 需求来源：[`userdata-file-access.md`](../../../dev-docs/requirements/userdata-file-access.md)
>
> 实施计划：[`userdata-file-access.md`](../../../dev-docs/plans/userdata-file-access.md)
> 本文由同目录 `cases.yml` 生成；修改用例后运行 `go run ./cmd/gen-test-case-docs`。

## 覆盖总览

| 用例 ID | 级别 | 需求 ID | 实现 |
| --- | --- | --- | --- |
| `FILEACCESS-T-001` | contract | `FILEACCESS-R-002`、`FILEACCESS-R-003` | internal/fileaccess/model_test.go<br>internal/fileaccess/schemas_test.go |
| `FILEACCESS-T-002` | contract | `FILEACCESS-R-002`、`FILEACCESS-R-015` | internal/fileaccess/model_test.go<br>internal/fileaccess/json_test.go |
| `FILEACCESS-T-003` | contract | `FILEACCESS-R-015` | internal/fileaccess/model_test.go |
| `FILEACCESS-T-004` | contract | `FILEACCESS-R-002`、`FILEACCESS-R-015` | internal/fileaccess/path_test.go |
| `FILEACCESS-T-005` | contract | `FILEACCESS-R-001`、`FILEACCESS-R-002`、`FILEACCESS-R-003` | internal/runner/file_access_test.go |
| `FILEACCESS-T-006` | contract | `FILEACCESS-R-015` | internal/runner/file_access_test.go |
| `FILEACCESS-T-007` | contract | `FILEACCESS-R-005` | modules/samba_fs/fileaccess/ldap_test.go<br>modules/samba_fs/fileaccess/resolver_test.go |
| `FILEACCESS-T-008` | contract | `FILEACCESS-R-005` | modules/samba_fs/fileaccess/winbind_test.go |
| `FILEACCESS-T-009` | contract | `FILEACCESS-R-005`、`FILEACCESS-R-015` | modules/samba_fs/fileaccess/resolver_test.go<br>modules/samba_fs/fileaccess/cmd/main_test.go |
| `FILEACCESS-T-010` | contract | `FILEACCESS-R-015` | modules/samba_fs/fileaccess/home_claim_test.go |
| `FILEACCESS-T-011` | contract | `FILEACCESS-R-015` | modules/samba_fs/fileaccess/preparation_test.go<br>modules/samba_fs/fileaccess/preparation_linux_test.go |
| `FILEACCESS-T-012` | contract | `FILEACCESS-R-015` | modules/samba_fs/fileaccess/ldap_test.go<br>modules/samba_fs/fileaccess/resolver_test.go |
| `FILEACCESS-T-013` | contract | `FILEACCESS-R-015` | modules/samba_fs/fileaccess/provider_test.go |
| `FILEACCESS-T-014` | contract | `FILEACCESS-R-015` | modules/samba_fs/fileaccess/cmd/main_preparation_test.go |
| `FILEACCESS-T-015` | contract | `FILEACCESS-R-001`、`FILEACCESS-R-005` | modules/samba_fs/fileaccess/smb_test.go<br>modules/samba_fs/fileaccess/cmd/main_test.go<br>internal/fileaccess/revoke_test.go |
| `FILEACCESS-T-016` | contract | `FILEACCESS-R-015` | internal/fileaccess/runtime_test.go<br>internal/fileaccess/runtime_linux_test.go<br>internal/fileaccess/runtime_native_linux_test.go |
| `FILEACCESS-T-017` | contract | `FILEACCESS-R-003`、`FILEACCESS-R-015` | internal/fileaccess/application_test.go<br>internal/fileaccess/application_linux_test.go<br>internal/runtimeguard/file_access_native_linux_test.go |
| `FILEACCESS-T-018` | contract | `FILEACCESS-R-002`、`FILEACCESS-R-015` | internal/runner/file_access_runtime_test.go |
| `FILEACCESS-T-019` | contract | `FILEACCESS-R-002`、`FILEACCESS-R-003`、`FILEACCESS-R-015` | modules/gopeed/hook/main_test.go |
| `FILEACCESS-T-020` | contract | `FILEACCESS-R-002`、`FILEACCESS-R-015` | internal/runner/runtime_limits_test.go<br>internal/hostaction/runtime_limits_native_linux_test.go<br>internal/hostaction/runtime_write_profile_test.go<br>internal/consoleconfig/runtime_file_access_test.go |
| `FILEACCESS-T-021` | contract | `FILEACCESS-R-003`、`FILEACCESS-R-015` | internal/fileaccess/socket_watch_native_linux_test.go |
| `FILEACCESS-T-022` | contract | `FILEACCESS-R-003`、`FILEACCESS-R-015` | internal/fileaccess/docker_install_linux_test.go<br>test-env/fixtures/file-access-install/run_vm.py<br>test-env/fixtures/file-access-install/guest-init.sh<br>test-env/fixtures/file-access-install/guest-bootstrap.sh<br>test-env/fixtures/file-access-install/poweroff.py |
| `FILEACCESS-T-023` | contract | `FILEACCESS-R-001`、`FILEACCESS-R-003`、`FILEACCESS-R-015` | internal/runner/file_access_docker_linux_test.go<br>test-env/fixtures/file-access-install/run_vm.py<br>test-env/fixtures/file-access-install/guest-init.sh<br>test-env/fixtures/file-access-install/guest-bootstrap.sh<br>test-env/fixtures/file-access-install/poweroff.py |
| `FILEACCESS-T-024` | contract | `FILEACCESS-R-003`、`FILEACCESS-R-015` | internal/fileaccess/gopeed_docker_linux_test.go<br>test-env/fixtures/file-access-install/run_vm.py<br>test-env/fixtures/file-access-install/guest-init.sh<br>test-env/fixtures/file-access-install/guest-bootstrap.sh<br>test-env/fixtures/file-access-install/poweroff.py |
| `FILEACCESS-T-025` | contract | `FILEACCESS-R-005`、`FILEACCESS-R-015` | modules/samba_fs/fileaccess/installed_linux_test.go<br>test-env/fixtures/file-access-install/run_vm.py<br>test-env/fixtures/file-access-install/guest-init.sh<br>test-env/fixtures/file-access-install/guest-bootstrap.sh<br>test-env/fixtures/file-access-install/poweroff.py<br>test-env/fixtures/file-access-install/samba-identity-guest.sh<br>test-env/fixtures/file-access-install/samba-identity-people.py<br>test-env/fixtures/file-access-install/samba-identity-client.py |
| `FILEACCESS-T-026` | contract | `FILEACCESS-R-003`、`FILEACCESS-R-005`、`FILEACCESS-R-015` | internal/fileaccess/gopeed_docker_linux_test.go<br>modules/samba_fs/fileaccess/installed_linux_test.go<br>test-env/fixtures/file-access-install/run_vm.py<br>test-env/fixtures/file-access-install/guest-bootstrap.sh<br>test-env/fixtures/file-access-install/samba-identity-guest.sh<br>test-env/fixtures/file-access-install/samba-identity-people.py |
| `FILEACCESS-T-027` | contract | `FILEACCESS-R-005`、`FILEACCESS-R-015` | modules/samba_fs/fileaccess/smb_test.go<br>modules/samba_fs/fileaccess/smb_session_test.go<br>modules/samba_fs/fileaccess/installed_linux_test.go<br>modules/samba_fs/samba_fs/native/build.sh<br>test-env/fixtures/file-access-install/build-native.sh<br>test-env/fixtures/file-access-install/run_vm.py<br>test-env/fixtures/file-access-install/guest-bootstrap.sh<br>test-env/fixtures/file-access-install/samba-identity-guest.sh<br>test-env/fixtures/file-access-install/samba-identity-people.py<br>test-env/fixtures/file-access-install/samba-identity-client.py |
| `FILEACCESS-T-028` | contract | `FILEACCESS-R-005`、`FILEACCESS-R-015` | modules/samba_fs/fileaccess/release_build_test.go<br>modules/samba_fs/fileaccess/installed_linux_test.go<br>test-env/fixtures/file-access-install/dns_readback_test.py<br>test-env/fixtures/file-access-install/native_transport_probe.py<br>test-env/fixtures/file-access-install/run_vm.py<br>test-env/fixtures/file-access-install/guest-init.sh<br>test-env/fixtures/file-access-install/guest-bootstrap.sh<br>test-env/fixtures/file-access-install/build-release.sh<br>test-env/fixtures/file-access-install/native-guest.sh<br>test-env/fixtures/file-access-install/release-server.py<br>test-env/fixtures/file-access-install/release_server_test.py |
| `FILEACCESS-T-029` | contract | `FILEACCESS-R-005`、`FILEACCESS-R-015` | modules/samba_fs/hook/dns_registration_test.go<br>modules/samba_fs/fileaccess/installed_linux_test.go<br>test-env/fixtures/file-access-install/dns_readback_test.py<br>test-env/fixtures/file-access-install/native_transport_probe.py<br>test-env/fixtures/file-access-install/run_vm.py<br>test-env/fixtures/file-access-install/build-release.sh |
| `FILEACCESS-T-030` | unit | `FILEACCESS-R-003`、`FILEACCESS-R-015` | internal/runner/file_access_diagnostic_test.go |
| `FILEACCESS-T-031` | e2e | `FILEACCESS-R-006`、`FILEACCESS-R-009`、`FILEACCESS-R-010`、`FILEACCESS-R-012`、`FILEACCESS-R-013`、`FILEACCESS-R-014`、`FILEACCESS-R-015`、`FILEACCESS-R-016`、`FILEACCESS-R-020`、`FILEACCESS-R-030` | modules/samba_fs/fileaccess/shared_test.go<br>modules/samba_fs/fileaccess/shared_linux_test.go<br>test-env/fixtures/file-access-install/native-shared-guest.sh |
| `FILEACCESS-T-032` | e2e | `FILEACCESS-R-004`、`FILEACCESS-R-005`、`FILEACCESS-R-006`、`FILEACCESS-R-007`、`FILEACCESS-R-012`、`FILEACCESS-R-013`、`FILEACCESS-R-014`、`FILEACCESS-R-016`、`FILEACCESS-R-017`、`FILEACCESS-R-030` | modules/samba_fs/fileaccess/shared_installed_linux_test.go<br>modules/samba_fs/fileaccess/shared_linux_test.go<br>test-env/fixtures/file-access-install/samba-shared-people.py<br>test-env/fixtures/file-access-install/samba-shared-member.sh<br>test-env/fixtures/file-access-install/samba-shared-client.py<br>test-env/fixtures/file-access-install/native-shared-guest.sh |
| `FILEACCESS-T-033` | e2e | `FILEACCESS-R-031`、`FILEACCESS-R-033`、`FILEACCESS-R-038` | internal/runner/home_quota_native_linux_test.go |
| `FILEACCESS-T-034` | e2e | `FILEACCESS-R-037` | modules/samba_fs/fileaccess/restore_rebind_native_linux_test.go |
| `FILEACCESS-T-035` | e2e | `FILEACCESS-R-031`、`FILEACCESS-R-032`、`FILEACCESS-R-033`、`FILEACCESS-R-035`、`FILEACCESS-R-036`、`FILEACCESS-R-037`、`FILEACCESS-R-038` | internal/runner/home_quota_fullchain_linux_test.go<br>test-env/fixtures/home-quota/guest.sh<br>test-env/fixtures/home-quota/run.py |
| `FILEACCESS-T-036` | e2e | `FILEACCESS-R-032`、`FILEACCESS-R-033`、`FILEACCESS-R-034`、`FILEACCESS-R-038` | test-env/playwright/portal-usage-limits.mjs<br>test-env/fixtures/home-quota/portal-host.py<br>internal/api/httpapi/service_userdata_limits_test.go |

## `FILEACCESS-T-001` 封闭用途声明、稳定主体与 schema 一致性

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-002`、`FILEACCESS-R-003`
- 需求复核摘要：`sha256:f55f0c255b97dd04e4537c3caa7d483039f21090d9a4364c22f64d8db60d7571`
- 实现复核摘要：`sha256:e8cb0863d29b3cbebde83148ef467cb6996c972408b19a4a4b5b4856be5fde41`
- Fixture：内存中的普通文件申请与仓库 file_access schema，不接触用户目录
- 目标能力：`go`、`filesystem`
- Oracle 来源：`return-value`、`error-contract`、`filesystem`
- 有效性证明：`counterexample`
- 有效性证据：表驱动反例逐项变更合法输入并要求解析失败；schema anchor 模式另以账号名和大写 UUID 反证，不以生产校验函数生成期望值
- 超时：`2m`
- 敏感数据：仅使用固定虚构主体和路径，不读取真实凭据

前置条件：

- 本catalog采用R001/R002/R003/R005/R015的已实施契约与隔离组合子集；不代表全部30项要求或主题整体完成
- 仅验证声明契约；状态与凭据的实际存放和挂载仍待运行验收

执行步骤：

- 解析合法用途声明，逐项替换主体、用途、服务、target 和访问方式
- 比较变更前后 spec digest，并核对文件申请和纯应用授权的 schema 必填字段与 Go wire 类型

可观察断言：

- 只接受规范稳定 anchor、获准普通文件用途、准确服务和规范 target
- UID/GID/groups、source、命令与 credential 等调用者自报字段被拒绝
- database、state 和 credentials 用途被拒绝，保留策略不得省略或改为删除
- 每项可变用途声明改变 digest；schema 为封闭对象且必填字段与 wire 类型一致

反例与故障路径：

- 注入任意 UID、宿主 source、命令、凭据或非文件用途
- 使用账号名、空 UUID、错误大小写、路径逃逸、根 target 或缺少保留策略

清理：

- 测试只读仓库 schema；内存夹具由测试进程释放

执行入口：

```bash
go test ./internal/fileaccess -count=1 -run '^Test(SpecRejects|EveryIntent|Schema)'
```

有效性验证入口：

```bash
go test ./internal/fileaccess -count=1 -run '^Test(SpecRejects|EveryIntent|Schema)'
```

## `FILEACCESS-T-002` 严格请求及结果 JSON 与资源上下文绑定

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-002`、`FILEACCESS-R-015`
- 需求复核摘要：`sha256:97e70e6d53d92c583376fd602d5293c7cc1ffda9e2173f9def641ba95ce6b84e`
- 实现复核摘要：`sha256:d101f1bd4774dd460baaf70d2f63ec2cb263176281332f9f3b7a6585c35c84e9`
- Fixture：有效公共 Request/Result JSON 及单字段变异的内存夹具
- 目标能力：`go`
- Oracle 来源：`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：原始 wire 值变异后明确断言发生了实际变化并要求 ParseRequest/ParseResult 拒绝；上下文错配要求返回未核验错误
- 超时：`2m`
- 敏感数据：只使用固定虚构身份与协议内容

前置条件：

- 本用例只验证协议解析和交叉请求拒绝，不证明真实 Provider 或运行权限

执行步骤：

- 解析完整请求和 prepared 结果
- 独立修改 deployment、Consumer、Resource、Provider、版本、spec digest 和 actor
- 在原始 JSON 注入重复字段、大小写别名、未知字段和无效数字

可观察断言：

- Provider 结果必须与请求的所有上下文字段、spec digest 和主体一致
- 重复、未知、大小写别名、缺失、null、尾随 JSON、超限及错误编码被拒绝
- UID 必须为范围内整数，prepared 的显式 RO、设备与组字段不得缺失或含混

反例与故障路径：

- 让合法结果携带另一部署、资源、主体或申请摘要
- 注入重复 uid、ready 布尔值、负数或浮点 UID、缺失 read_only、日志前缀和第二个结果

清理：

- 无持久化或外部资源

执行入口：

```bash
go test ./internal/fileaccess -count=1 -run '^Test(ResultCannot|Strict)'
```

有效性验证入口：

```bash
go test ./internal/fileaccess -count=1 -run '^Test(ResultCannot|Strict)'
```

## `FILEACCESS-T-003` 身份观察、准备结果与运行授权保持分离

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-015`
- 需求复核摘要：`sha256:bc03097ff5a7fad524d8cc34276562e3d45f1cb1aa12130c88c73cab1aa47324`
- 实现复核摘要：`sha256:5496f09f29f78943a38580670e538d485a7e579c7ac6c397051cf04fb64378e0`
- Fixture：identity_resolved/prepared 结果、UID/GID map 文本和 JSON/YAML 往返
- 目标能力：`go`
- Oracle 来源：`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：对合法结果逐项破坏字段和身份映射并要求拒绝，同时由独立字段与 round-trip 比较证明状态没有丢失显式 RO 或整数精度
- 超时：`2m`
- 敏感数据：仅使用虚构身份和映射文本

前置条件：

- 映射文本和 ACL 字段校验不是宿主身份或实际 ACL 验收
- prepared 仅表示 Provider 观察，尚不允许 Consumer 运行

执行步骤：

- 分别验证身份观察和带准确目录证据的准备结果
- 改变阶段、权限上限、身份数字、映射文本和必需目录字段
- 将带大整数 inode 的结果经 JSON/YAML 往返

可观察断言：

- identity_resolved 不得携带 Binding，prepared 必须携带完整目录证据，ready 阶段被拒绝
- 结果只读上限必须匹配申请，root/sentinel UID、root 或重复组被拒绝
- 仅接受完整恒等 UID/GID map 文本，YAML 保留显式字段和大整数 inode

反例与故障路径：

- 注入 ready、未知 Windows ACL profile、缺失 inode/ACL 摘要或将 RO 申请改为 RW
- 使用偏移/多段 UID 映射、root 身份、缺失组和重复组

清理：

- 无持久化或外部资源

执行入口：

```bash
go test ./internal/fileaccess -count=1 -run '^Test(IdentityAnd|MappingObservation|ObservationState)'
```

有效性验证入口：

```bash
go test ./internal/fileaccess -count=1 -run '^Test(IdentityAnd|MappingObservation|ObservationState)'
```

## `FILEACCESS-T-004` Provider 源路径的规范文本边界

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-002`、`FILEACCESS-R-015`
- 需求复核摘要：`sha256:97e70e6d53d92c583376fd602d5293c7cc1ffda9e2173f9def641ba95ce6b84e`
- 实现复核摘要：`sha256:5d44964341bbc6ccd6dfeba6e5f6c31a2b3d81a857c068091fa3e4c4be9a3033`
- Fixture：固定批准根及合法子目录、相似前缀和逃逸路径文本
- 目标能力：`go`
- Oracle 来源：`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：独立固定路径表验证严格后代关系，尤其要求字符串前缀相似的兄弟目录和批准根本身失败
- 超时：`2m`
- 敏感数据：所有路径均为虚构文本

前置条件：

- 仅证明文本为批准根的严格规范后代，不覆盖符号链接、路径替换或 TOCTOU；FILEACCESS-R-009 不在本 catalog scope

执行步骤：

- 对合法子目录和每种越界或非规范 source 调用路径边界校验

可观察断言：

- 准确批准根下的规范子目录通过
- 根自身、相似前缀兄弟、上层逃逸及非规范路径被拒绝，宿主根不能作为批准根

反例与故障路径：

- 批准根自身、相似前缀、双斜线、尾部斜线、相对路径、插值、反斜线、冒号和换行

清理：

- 不创建或访问这些路径

执行入口：

```bash
go test ./internal/fileaccess -count=1 -run '^TestSourceMustBeCanonicalDescendantOfTrustedRoot$'
```

有效性验证入口：

```bash
go test ./internal/fileaccess -count=1 -run '^TestSourceMustBeCanonicalDescendantOfTrustedRoot$'
```

## `FILEACCESS-T-005` 通用 Consumer 声明接线、无凭据物化与固定操作

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-001`、`FILEACCESS-R-002`、`FILEACCESS-R-003`
- 需求复核摘要：`sha256:d694bcfb058a41051ee13af04c5d0ae272a4bb422fbdf6f60715f89dcef1439d`
- 实现复核摘要：`sha256:bddcbde913774d1af82c9f378443c711e4096ae05b6af79a05e4ead223198d0f`
- Fixture：临时 workspace 中无 Gopeed 分支的 sample_editor/sample_files 与当前测试二进制模拟 Compose CLI
- 目标能力：`go`、`filesystem`、`process`
- Oracle 来源：`return-value`、`error-contract`、`filesystem`
- 有效性证明：`counterexample`
- 有效性证据：表驱动无效声明必须失败；固定 argv 与独立预期切片比较；模拟 config --services 返回两服务后直接断言主服务仍可启动，夹具未模拟这些决策
- 超时：`2m`
- 敏感数据：只使用固定假 secret 哨兵确认无写入，不读取真实凭据

前置条件：

- 不调用 Docker、网络或真实 Provider；仅覆盖已有生命周期的声明/inspect 接线子集
- 完整 ensure/revoke 生命周期、实际挂载与通用 Consumer 读写撤权仍待实现验收，FILEACCESS-R-001 不因本用例整体完成

执行步骤：

- 重复物化通用文件资源，核对原声明与 secret store
- 注入超出契约的字段和非文件用途并验证拒绝
- 加载含 exec 主服务及 run 准备服务的 Provider，核对固定参数与自动启动服务筛选

可观察断言：

- 物化保持通用资源声明，不生成或改写密码/租约，尚未实现 runtime 时不发布环境变量
- 只接受受信声明；自报 UID、source、command、state/config/IPC 用途和各类 credential 字段被拒绝
- compose_exec 仅允许 file_access，固定参数显式关闭 TTY 和交互输入，只转发 ANAS_FILE_ACCESS_REQUEST 名称
- exec 主服务保留在正常启动清单，只有 compose_run 准备服务进入 OperationSvcs 排除清单

反例与故障路径：

- 任意身份/路径/命令注入、缺失主体、非法 deployment、错误接口版本和删除保留策略
- 非 file_access 契约使用 compose_exec，或 operation 声明含无效 runtime、service、命令和控制字符

清理：

- Go 测试框架删除临时 workspace 并回收 fake CLI 子进程

执行入口：

```bash
go test ./internal/runner -count=1 -run '^TestFileAccess(SyntheticConsumer|ResourceRejects|ExecArguments)'
```

有效性验证入口：

```bash
go test ./internal/runner -count=1 -run '^TestFileAccess(SyntheticConsumer|ResourceRejects|ExecArguments)'
```

## `FILEACCESS-T-006` 观察绑定、状态不放行与受限 Provider 子进程

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-015`
- 需求复核摘要：`sha256:bc03097ff5a7fad524d8cc34276562e3d45f1cb1aa12130c88c73cab1aa47324`
- 实现复核摘要：`sha256:961c8f2fb36d4d48ca1a3755ec5a6a615951115f626081a1114f79ae5a57daa8`
- Fixture：临时 workspace、替换的 project owner 查询与固定测试二进制输出
- 目标能力：`go`、`filesystem`、`process`
- Oracle 来源：`filesystem`、`return-value`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：固定 fake 子进程提供错误结果、超限输出和失败诊断；断言状态内容或不存在、原状态字节不变、全局 env 不变、执行捕获不存在以及实际 stderr 为空，不以退出码代替行为检查
- 超时：`2m`
- 敏感数据：仅用固定假 secret 验证错误不泄露，不读取或输出真实目录凭据

前置条件：

- 不连接 Docker；owner 夹具只验证拒绝顺序，不证明真实目标服务存在或实际挂载
- identity_resolved/prepared 都不是 ready；本用例不证明运行授权、撤权或容器内进程超时退出

执行步骤：

- 通过 fake 子进程记录身份观察与准备结果，读取 0600 状态文件及请求 env/argv
- 逐项破坏结果上下文、资源身份和 prepared source，比较拒绝前后的状态
- 注入外 workspace owner、超限输出与包含假 secret 的失败 stderr/stdout

可观察断言：

- 状态只记录实际观察阶段、retain 和匹配上下文，发布及 Consumer activation 仍明确拒绝
- deployment/Consumer/Resource/Provider/版本/主体/digest 错配不写状态，错误资源不覆盖原记录
- prepared source 必须处于批准根的严格子目录；请求只经命名环境变量传递且不污染全局 env
- foreign workspace 在执行前拒绝；stdout 64 KiB 边界精确，超限和失败输出不回传 secret

反例与故障路径：

- 错误上下文、伪造 ready、actor 错配、错误资源覆盖及根外 prepared source
- 空 .env 回退导致全局 env 污染、foreign owner、64 KiB 加一输出和 stderr/stdout secret

清理：

- Go 测试恢复 owner 查询与 stderr，删除临时 workspace 和捕获文件并回收子进程

执行入口：

```bash
go test ./internal/runner -count=1 -run '^TestFileAccess(Observation|RejectsMismatched|SaveObservation|PreparedSource|RejectsForeignWorkspace|ProviderOutput)'
```

有效性验证入口：

```bash
go test ./internal/runner -count=1 -run '^TestFileAccess(Observation|RejectsMismatched|SaveObservation|PreparedSource|RejectsForeignWorkspace|ProviderOutput)'
```

## `FILEACCESS-T-007` Samba 目录权威查询与只读配置契约

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-005`
- 需求复核摘要：`sha256:e6df4cfed921c6b66e86efa4304f70a7bd7b9fd350b0cb6a239945055a2c12c4`
- 实现复核摘要：`sha256:0d710414c2eef5808718424e82a83e73aacd3dc8e9b510423e3a59c28f8e83af`
- Fixture：固定 LDAP Entry/SearchResult、二进制 SID/GUID 和显式只读绑定环境
- 目标能力：`go`
- Oracle 来源：`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：LDAP fixture 只返回固定目录记录并记录查询；逐字段反例要求 resolver 拒绝，独立断言搜索根、唯一性限制、组查询对象和连接关闭，不在 fixture 重写生产授权判断
- 超时：`2m`
- 敏感数据：仅虚构 AD 对象和固定假密码；失败诊断不得暴露哨兵

前置条件：

- 使用注入 LDAP connection，不连接 AD；不证明真实 TLS、目录 ACL 或 FILEACCESS-R-006 的运行验收

执行步骤：

- 查询域 SID、全域唯一 anchor 与已核验人员对象的 tokenGroups
- 独立改变人员范围、账号状态、anchor、SID、查询完整性和只读配置
- 核对请求 scope/filter/size limit 及连接关闭行为

可观察断言：

- 目录观察使用唯一稳定 anchor、域/账号 SID、People 普通人员范围及核验对象的 tokenGroups
- 二进制 GUID 与稳定 anchor 一致，账号必须启用且未过期
- 仅接受严格 LDAPS 配置及显式只读绑定字段，缺少只读密码不能用管理员密码替代
- 查询缺失、冲突或失败时拒绝并关闭连接，不回传目录错误中的假 secret

反例与故障路径：

- 重复/缺失 anchor、GUID 不一致、错误域 SID、服务/计算机/系统账号、禁用和过期
- referral、查询失败、组查询期间身份变化、无效过滤输入及不安全 LDAP 配置

清理：

- 关闭 fake LDAP connection，无外部目录或数据变更

执行入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^Test(LDAPResolves|LDAPRejects|BinarySID|ConfigUses)'
```

有效性验证入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^Test(LDAPResolves|LDAPRejects|BinarySID|ConfigUses)'
```

## `FILEACCESS-T-008` Winbind 实际命令观测、SID 往返和执行边界

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-005`
- 需求复核摘要：`sha256:e6df4cfed921c6b66e86efa4304f70a7bd7b9fd350b0cb6a239945055a2c12c4`
- 实现复核摘要：`sha256:f29b53dcb30a5a3d3178d07a199d6208929d3e3361cb4f141f881b751ccb5ff8`
- Fixture：隔离 PATH 中的假 wbinfo 可执行文件、固定响应表与参数捕获文件
- 目标能力：`go`、`filesystem`、`process`、`shell`
- Oracle 来源：`filesystem`、`return-value`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：fake 可执行文件通过真实子进程协议输出独立固定数据、超限内容和错误；读取 argv 捕获并核对非 RID 计算的 ID，取消要求保留 deadline 错误且不返回结果
- 超时：`2m`
- 敏感数据：仅固定假诊断哨兵，不读取真实 Winbind 或 AD 数据

前置条件：

- 执行本地 fake wbinfo 子进程，不连接真实 Winbind、Docker 或网络
- 本用例只验证查询协议；实际 idmap、组有效性和宿主身份仍待运行验收

执行步骤：

- 运行固定域、SID/UID/GID、账号信息与组查询并读取捕获参数
- 使用刻意不符合 RID 算术的 UID/GID 响应验证映射来源
- 注入映射往返错配、过期组响应、输出超限、失败诊断和取消

可观察断言：

- 返回值来自实际命令输出并核对正反向 SID 映射、主组与 tokenGroups 中的附加组
- 固定查询以参数数组执行，含 shell 元字符的参数保持字面值
- 域、账号、组或 ID 不一致时拒绝；输出超限、取消和失败诊断不会返回有效结果或 secret

反例与故障路径：

- 错误域、非主域、root ID、非规范数字、账号/映射往返错配、缺失或重复组、过期组
- 70 KB 输出、包含假 secret 的 stderr、超时忙循环及含 shell 元字符参数

清理：

- Go 测试恢复 PATH、删除临时脚本和捕获文件，取消并回收 fake 子进程

执行入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^Test(Winbind|WBInfo)'
```

有效性验证入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^Test(Winbind|WBInfo)'
```

## `FILEACCESS-T-009` Samba 公共身份请求 CLI 与一致身份观察

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-005`、`FILEACCESS-R-015`
- 需求复核摘要：`sha256:c23117b33ea24a07efe3e938db1cb93f10bab2c3b748bb6851758b782ed13e49`
- 实现复核摘要：`sha256:47b9116fa6ad9396e3f12ba250c95ab11cdcb13a023af5893feb0bc38b8258be`
- Fixture：注入的目录/Winbind resolver、临时 UID/GID map 文件及公共 Request/Result CLI 输入
- 目标能力：`go`、`filesystem`
- Oracle 来源：`return-value`、`error-contract`、`filesystem`
- 有效性证明：`counterexample`
- 有效性证据：fixture 前后返回不同固定身份并要求拒绝；直接修改映射文件和 CLI wire 输入，断言查询/构造未发生、stdout 无结果以及错误诊断不含假 secret
- 超时：`2m`
- 敏感数据：仅虚构身份和假只读密码，输出不得含密码、Home 候选路径或未核验授权

前置条件：

- 该用例验证 inspect-identity 和 inspect-application；Provider 注册和 ensure/revoke 另由对应用例验证
- 个人准备见 T013/T014，SMB/撤权确认见 T015，运行内核与投影子集见 T016—T018

执行步骤：

- 比较前后两次目录与 Winbind 观察，并从实际临时文件读取映射
- 分别从 stdin 与固定命名 env 提交公共请求并解析公共结果
- 注入双输入、无效 JSON、未实现命令、目录失败和观察变化
- 核对纯应用查询的授权、身份不符和撤权响应，检查平台管理员回执不能与应用授权互用

可观察断言：

- 前后账号、组或 UID 映射发生变化及复核失败时不返回稳定候选身份
- 非恒等映射在查询目录前拒绝，缺失或超限映射文件失败关闭
- CLI 只接受一种输入来源，结果绑定完整上下文，身份查询仅返回 identity_resolved，不输出 Binding/Home 路径
- 非法请求及未知命令在 resolver 构造前拒绝，失败不输出有效结果或假 secret
- 纯应用授权不签发文件权限，组授权缺失或身份不符时拒绝

反例与故障路径：

- 改名、组变化、映射变化、目录复核失败及 remapped namespace
- 双输入、未知 UID、重复字段、尾随 JSON、超限输入、未知命令和错误主体

清理：

- Go 测试删除映射临时文件，无真实目录或运行时资源

执行入口：

```bash
go test ./modules/samba_fs/fileaccess/... -count=1 -run '^Test(Resolver|MappingObservation|InspectApplicationAccess|InspectAdministratorAccess|CLIUsesShared|CLIRejectsMalformed|CLIFailureAndInvalid)'
```

有效性验证入口：

```bash
go test ./modules/samba_fs/fileaccess/... -count=1 -run '^Test(Resolver|MappingObservation|InspectApplicationAccess|InspectAdministratorAccess|CLIUsesShared|CLIRejectsMalformed|CLIFailureAndInvalid)'
```

## `FILEACCESS-T-010` 个人 prepared 结果的稳定 Home 归属证据

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-015`
- 需求复核摘要：`sha256:bc03097ff5a7fad524d8cc34276562e3d45f1cb1aa12130c88c73cab1aa47324`
- 实现复核摘要：`sha256:bed6ec3bf34be7607c10249958377ad713583b24eaf668c6c9dd92ec4a849c49`
- Fixture：内存中的 Candidate、HomeClaim 与独立目录 device/inode 观察值
- 目标能力：`go`
- Oracle 来源：`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：从独立固定的合法记录逐项改变一个身份或对象字段，要求拒绝；另保留 device 为零的合法观察以避免把字段数值当作缺失证明
- 超时：`2m`
- 敏感数据：只使用虚构主体及目录对象数字

前置条件：

- 只验证 prepared 结果依赖的归属证据比较，不证明记录的实际存放权限、真实 AD 或旧 Home 接入
- FILEACCESS-R-008 的改名、域重建及恢复 e2e 仍不在本 catalog 采用范围

执行步骤：

- 接受稳定主体、数字身份、准确位置及目录对象一致的 HomeClaim
- 分别替换账号名、anchor、域/账号 SID、UID/GID、位置和对象身份
- 区分显式 device 为零与缺少有效 inode

可观察断言：

- 旧记录必须与稳定主体、域/账号 SID、数字身份、准确 Home 位置和实际对象证据全部一致
- 无记录、改名、同名不同主体、身份映射变化及目录替换均拒绝，不认领或改写资产
- 显式 device 为零可以是观察值，inode 缺失不能成为有效目录证据

反例与故障路径：

- 删除归属记录，回收账号名，更换 anchor、SID、域、UID/GID 或 device/inode
- 改名、相对位置错配、路径逃逸和分隔符注入

清理：

- 无文件或外部资源变更

执行入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^TestHomeClaim'
```

有效性验证入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^TestHomeClaim'
```

## `FILEACCESS-T-011` 个人准备的真实目录对象与私有归属记录

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-015`
- 需求复核摘要：`sha256:bc03097ff5a7fad524d8cc34276562e3d45f1cb1aa12130c88c73cab1aa47324`
- 实现复核摘要：`sha256:45220dfe96da1f55453ff320f876bad01d5d6ce2b2c242033e766a3cfa9cfaed`
- Fixture：独立临时目录中的实际 Linux openat2、chown、xattr 与 flock；配置反例可在非 Linux 执行
- 目标能力：`go`、`filesystem`
- Oracle 来源：`filesystem`、`return-value`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：直接改变实际临时文件、xattr、身份输入及记录字节，用独立 Lstat/ReadFile、对象数字和结果错误核对拒绝与保留；pending 夹具设置中断状态后验证原对象，未模拟生产权限决策；Linux 运行证据仍待具备前置条件的隔离环境
- 超时：`2m`
- 敏感数据：仅虚构 AD 主体和测试 UID/GID；全部文件与记录在独立临时根，不接触真实用户数据

前置条件：

- 目录用例要求隔离 Linux、euid/egid 都为零、完整恒等 UID/GID map、支持 openat2/xattr 及所需 chown 权限；TMPDIR 位于仓库外受保护临时根
- 缺少 root 身份、恒等映射或 xattr/openat2 时明确 skip，单个 ACL 夹具不受文件系统支持也会 skip；跳过或交叉编译不算 Linux 目录执行通过
- 本轮尚无 Linux 目录执行证据；macOS 只执行配置/用途及平台拒绝反例，不连接 AD、SMB 或 Docker
- 仅采用 R015 的准备证据子集；R008/R009/R024 等真实资产、路径竞态与双入口 e2e 仍不在本 catalog scope

执行步骤：

- 准备 Home 后按需准备 downloads，使用独立 stat 检查实际身份、权限、对象及未申请目录，重复调用并只读 inspect
- 对旧 Home、身份复用、改名、链接、目录替换、宽权限和不安全记录注入反例
- 构造受保护 pending 记录，分别检查发布前后恢复、未记录目标冲突和非空 root 目录拒绝
- 并发调用 Home 与用途入口，取消锁等待，并设置真实 ACL/xattr 与非规范记录字节

可观察断言：

- 目录归准确 UID/GID 且为 0700，只创建申请的用途；重复准备不改变已有子文件的 owner、mode 或 inode
- inspect 不创建 Home 根、私有状态或 lock，不准备缺少的用途且不改写归属记录
- 旧 Home 即使 UID 相同也不能认领，改名/主体或映射变化及原目录丢失不能重建接管
- 链接、替换对象、宽权限、硬链接记录及 FIFO 被拒绝，目录外链接目标不被修改
- pending 恢复只继续记录的同一对象，inspect 不把 pending 报为 prepared；非空 root 目录和占用目的地不被转交或覆盖
- 并发准备共享锁，取消锁等待不创建用途；最小默认 ACL 可接受，宽 ACL、named user/mask、Windows 元数据（含空值）和 Samba 继承元数据拒绝且不改权
- 状态要求规范且显式字段，device 为零可记录，缺字段、重复字段和尾随 JSON 拒绝；不安全根配置和用途在准备前拒绝

反例与故障路径：

- 根路径逃逸、相互包含、插值、非法用途和非 Linux 平台
- 无 HomeClaim、同名新 anchor、不同 SID/域/UID/GID、改名、丢失或替换目录
- Home/根/用途链接、记录或锁硬链接、FIFO、宽权限、未记录目的地与非空 root pending 目录
- 锁超时、宽默认 ACL、masked named user、非空/空值 NTACL、SAMBA_PAI、缺失/重复状态字段与尾随对象

清理：

- Go 测试释放文件描述符、flock 和取消上下文，并删除仅本次 t.TempDir 的目录及归属记录

执行入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^Test(PreparationRejects|DirectoryPreparation)'
```

有效性验证入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^Test(PreparationRejects|DirectoryPreparation)'
```

## `FILEACCESS-T-012` Home 适配账号到稳定主体的可信观察

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-015`
- 需求复核摘要：`sha256:bc03097ff5a7fad524d8cc34276562e3d45f1cb1aa12130c88c73cab1aa47324`
- 实现复核摘要：`sha256:a5440753ee3a13739a2e4fa8b5734f42303c435c45f0bbc4fc50a90e4fa71ba0`
- Fixture：固定 LDAP 查询响应及注入的账号、anchor、Winbind 观察序列
- 目标能力：`go`
- Oracle 来源：`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：固定目录 fixture 只返回记录并捕获查询；独立比较查询 filter 与精确观察顺序，逐项改变前后记录或注入错误后要求无可用 Candidate，安全前置失败若查询目录则测试直接失败
- 超时：`2m`
- 敏感数据：仅虚构账号、SID/anchor 和固定假密码哨兵

前置条件：

- 只验证 prepared 结果前置的稳定主体观察；不认证 SMB 会话，不证明用户名经过安全的 SMB 参数传输
- 不连接真实 LDAP/Winbind，不接管目录；SMB 模板与旧 helper 保持原接线

执行步骤：

- 按整个受管域内唯一 sAMAccountName 查得稳定 anchor，再按该 anchor 复用身份与组核验
- 核对 LDAP filter 转义、查询范围、二次读取与连接关闭
- 在前后账号或 Winbind 观察间注入改名、身份变化、取消和错误

可观察断言：

- 名字唯一查询覆盖整个域，不能先按 People 过滤掉同名冲突；tokenGroups 查询绑定已核验的 anchor
- 域别名、UPN、路径标签和非规范名字拒绝，大小写别名不能替代返回的准确账号；LDAP 元字符保持数据而非语法
- 账号前后观察与 anchor/Winbind 结果一致才返回 Candidate，改名、回收、状态/到期/组变化或取消不返回可用身份
- 不支持的 namespace 在账号查询前拒绝；查询缺失、冲突或错误关闭连接且不泄露诊断哨兵

反例与故障路径：

- 域别名、UPN、大小写别名、空白边界、路径逃逸、控制字符与 LDAP filter 注入
- 缺失/重复名字、缺失或冲突 anchor、非 People、禁用/到期、错误域 SID、referral 和查询失败
- 前后账号名、anchor、域/账号 SID、状态、到期或组变化，Winbind 主体错配、取消和 remapped namespace

清理：

- 关闭 fake LDAP connection，释放内存夹具与取消函数，无外部资源

执行入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^Test(LDAPAccountLookup|ResolveAccount)'
```

有效性验证入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^Test(LDAPAccountLookup|ResolveAccount)'
```

## `FILEACCESS-T-013` 共用准备服务的身份复核与可信 prepared 结果

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-015`
- 需求复核摘要：`sha256:bc03097ff5a7fad524d8cc34276562e3d45f1cb1aa12130c88c73cab1aa47324`
- 实现复核摘要：`sha256:0b4c03c245d831982290885ff7a6e36d940c972ed10e50a3ca13ea5cf6da609e`
- Fixture：注入固定身份序列与 DirectoryPreparation 观察的 PreparedProvider，不运行目录命令
- 目标能力：`go`
- Oracle 来源：`return-value`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：fake 只返回固定观察并记录调用，测试独立比较精确调用序列；在前后观察间注入变化或错误后要求无 Binding，不能用早先的准备成功覆盖复核失败
- 超时：`2m`
- 敏感数据：只使用虚构身份和固定假错误哨兵

前置条件：

- 只验证服务调用顺序与公共结果绑定，不证明真实目录、SMB 会话、Docker 挂载或运行授权
- 本用例只测内部共同准备；原生认证会话与真实双入口由T025/T027另验，不从本fixture推导协议结果

执行步骤：

- 对 ensure/inspect 的 RO 与 RW 申请，记录身份查询、目录操作、再次查询和最终目录复核的精确顺序
- 在第二次身份观察或最终目录观察时改变结果，或注入错误和取消
- 调用 Home-only 内部适配器，确认不会准备 Consumer 用途目录

可观察断言：

- 成功结果满足原 Request 的上下文和 spec 摘要，阶段仅 prepared，RO 上限准确
- 在身份二次复核后重新检查目录，身份、位置、inode 或 ACL 摘要变化时不返回 Binding
- ensure、inspect 与 Home 适配器都拒绝错误用途或 source、非规范路径、无效 inode 和非规范权限摘要
- shared、state 用途、错误主体、未支持映射和已取消请求不会进入目录操作
- SMB 内部适配器只调用 EnsureHome/InspectHome，账号标签或身份变化时拒绝

反例与故障路径：

- 身份 UID、组、账号标签变化，prepare/inspect 失败，以及 inode、ACL 摘要或 source 变化
- 空观察、错用途/账号路径、非规范 source、零 inode、非十六进制或大写权限摘要
- 准备后取消、shared 申请、state 用途、错误主体、remapped namespace 和不同 SMB 标签

清理：

- 内存夹具与取消函数由测试释放，无目录或外部服务变更

执行入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^Test(PreparedProvider|SMBAdapter)'
```

有效性验证入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^Test(PreparedProvider|SMBAdapter)'
```

## `FILEACCESS-T-014` 个人准备 CLI 固定根路径与 Home 适配结果隔离

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-015`
- 需求复核摘要：`sha256:bc03097ff5a7fad524d8cc34276562e3d45f1cb1aa12130c88c73cab1aa47324`
- 实现复核摘要：`sha256:d09dff3b2e626aec9101ac2ec7d44305a6234f2ab879ecf91435146d0552fd8d`
- Fixture：进程内 CLI、注入的身份/目录实现、固定 Module 环境与公共 Request
- 目标能力：`go`
- Oracle 来源：`return-value`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：捕获 factory 配置并与独立固定路径比较；故障注入后断言 stdout 无结果、错误不含哨兵；无效输入若触及依赖构造则失败；io.Pipe 先确认已进入读/写再取消，要求两秒内返回失败，输入取消另要求无结果
- 超时：`2m`
- 敏感数据：固定假绑定密码与诊断哨兵只用于验证输出隔离

前置条件：

- 不执行真实 DirectoryPreparer、LDAP、Winbind、Docker 或 shell，根路径只在捕获的 factory 参数中核对
- 此用例不证明 Linux 权限、SMB 参数传递或已启用生产 Provider

执行步骤：

- 执行 ensure/inspect 并捕获固定目录配置，解析公共 prepared 结果
- 执行二进制 ensure-smb-session：非root拒绝，root只交付内部Home回复，不发布Consumer资源结果
- 注入 shared、混合输入、额外参数、目录错误、无效观察和输出短写，并取消阻塞的输入/结果管道

可观察断言：

- DataRoot 固定为 /userdata，StateRoot 固定为 /var/lib/samba/anas-file-access，HostRoot 只来自 SAMBA_FS_USERDATA_PATH
- ensure/inspect 返回与原 Request 匹配的 prepared 结果，并在准备后再次 inspect；伪造根环境不被采用
- ensure-smb-session只接受受限二进制会话，不接受Resource环境；返回内部Home对象回复，不发布Result/Binding或创建用途目录；旧名称命令已删除
- shared、混合输入和多余参数在构造依赖前拒绝；失败无有效 stdout，诊断不含假 secret，输出短写报告失败
- ensure、Home 适配器及 env 请求在取消时关闭可关闭输入，不能一直等待尚未 EOF 的管道或发布成功
- 结果输出阻塞在可关闭管道时，取消必须结束等待并返回失败；不能把已准备目录当作输出成功

反例与故障路径：

- 伪造 DataRoot/StateRoot 环境，shared 请求，Home 混入 Resource env/stdin、超限输入或 --uid 参数
- 目录错误、无效 inode、不支持的平台、结果输出短写及 stdin/stdout 管道阻塞后的取消

清理：

- 测试关闭 io.Pipe 并取消上下文，内存 fixture 由测试释放，无实际目录或外部资源

执行入口：

```bash
go test ./modules/samba_fs/fileaccess/cmd -count=1 -run '^TestCLI(PrivatePreparation|HomeAdapter|PreparationFailures|RejectsShared|ReportsIncomplete|Cancellation)'
```

有效性验证入口：

```bash
go test ./modules/samba_fs/fileaccess/cmd -count=1 -run '^TestCLI(PrivatePreparation|HomeAdapter|PreparationFailures|RejectsShared|ReportsIncomplete|Cancellation)'
```

## `FILEACCESS-T-015` SMB 会话身份共用准备与 Provider 撤权确认边界

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-001`、`FILEACCESS-R-005`
- 需求复核摘要：`sha256:20b262a518fc17adf1f35a64c5bf6112bfc23c2491e29ff4ee2c884210b3f685`
- 实现复核摘要：`sha256:08b196660137b687af27d89f514433205cef4137605f623e01a51f1ee2e3340e`
- Fixture：原生Home模板的强制入口，以及无需AD查询的公共revoke请求；会话token解析由T027覆盖
- 目标能力：`go`、`filesystem`
- Oracle 来源：`return-value`、`error-contract`、`filesystem`
- 有效性证明：`counterexample`
- 有效性证据：模板必须保留原生入口及严格身份配置；会话变异移至T027；禁止resolver构造反证revoke不依赖存活账号，确认阶段与request上下文逐项比较
- 超时：`2m`
- 敏感数据：仅虚构账号、域和 anchor，无真实目录凭据

前置条件：

- 模板测试不替代原生VFS加载或真实登录，安装行为由T025/T027覆盖
- provider_revoked 只确认 Provider 侧，不代表 Core 已停止进程或撤除挂载

执行步骤：

- 检查Home无有损名称展开，入口固定为受管根且要求原生连接扩展
- 核对guest拒绝、force-user/admin提权禁用，无旧root-preexec回退
- 调用 revoke 并让任何 resolver 构造触发失败，解析上下文绑定的确认结果

可观察断言：

- 模板包含准确原生入口并禁止%U/%u、valid-users名称替换和root-preexec；会话错配由T027拒绝
- SMB原生适配器委托共同Provider Home核心，生产配置不选择第二套建目录脚本
- 被删除或禁用的账号仍可获得无文件副作用的 Provider 侧确认，跨上下文或完整 revoked 冒充被拒绝

反例与故障路径：

- 移除原生扩展、恢复名称展开，或启用guest/force-user/admin身份覆盖
- 恢复root-preexec回退或用Provider回执宣称已撤除运行访问

清理：

- 仅只读源码与内存输入，无 Samba 服务或用户目录修改

执行入口：

```bash
go test ./modules/samba_fs/fileaccess/... ./internal/fileaccess -count=1 -run '^Test(SMB|CLIProviderRevocation|ProviderRevocation)'
```

有效性验证入口：

```bash
go test ./modules/samba_fs/fileaccess/... ./internal/fileaccess -count=1 -run '^Test(SMB|CLIProviderRevocation|ProviderRevocation)'
```

## `FILEACCESS-T-016` 受信运行绑定与实际 Linux 身份和挂载核验

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-015`
- 需求复核摘要：`sha256:bc03097ff5a7fad524d8cc34276562e3d45f1cb1aa12130c88c73cab1aa47324`
- 实现复核摘要：`sha256:999c6acb0d0f5ac9a707e5240b7e1ab2f132197624ad28d17f0445d70897b4c7`
- Fixture：运行绑定内存反例；另在新建无磁盘/网络/宿主共享的 Linux VM 使用真实 UID、mount namespace 和只读根
- 目标能力：`go`、`filesystem`、`process`、`linux`
- Oracle 来源：`return-value`、`error-contract`、`runtime`、`filesystem`
- 有效性证明：`counterexample`
- 有效性证据：Linux 子进程真实 chroot/mount/setuid/setgroups 后调用生产 VerifySelf；父进程同时经 pidfd/目标 proc 与 root 调用 VerifyProcess。两端均核对错误身份/对象及正确对照；RO 用实际写入 EROFS 确认
- 超时：`2m`
- 敏感数据：使用虚构 IDs、临时 RAM 文件和内存绑定，无真实用户数据

前置条件：

- 本机执行协议反例；Linux native 测试必须显式设置 ANAS_FILEACCESS_APP_TEST_ROOT 并使用可销毁 VM，缺少条件为 skip 不是通过
- 不在已有业务宿主直接执行 root namespace 试验；内核子集不代替实际 Docker/AD/恢复验收

执行步骤：

- 生成仅含实际 user/group_add 和准确 bind 的投影，破坏部署/服务/资源或目标关系
- 对实际四类 UID/GID、组、映射、能力和 mountinfo 观察逐项注入反例
- 隔离 Linux 中建立真实 RO/RW bind、只读根并降权，分别从应用与宿主侧验证同一活进程，以实际文件写入验证 RO 拒绝

可观察断言：

- prepared 只有与冻结 Request 一致时才可生成投影，跨服务、重复资源、重叠 target 拒绝
- 实际 UID/GID、额外组、userns、capabilities、可写根、错误 mount object 或权限摘要均阻止 payload
- 真实正确身份 RW 可写，RO 经核验后仍由内核以 EROFS 拒绝写入

反例与故障路径：

- 替换 inode/device、增添附加组、改变 effective/filesystem UID、假冒 mountpoint 或叠加子挂载
- 保持 Compose 文本正确但实际进程或挂载错误，或把 RO 申请挂成 RW

清理：

- 内存夹具释放；Linux 子进程退出撤除 mount namespace，整台纯内存 VM 正常关机且不留下磁盘或服务

执行入口：

```bash
go test ./internal/fileaccess -count=1 -run '^TestRuntime'
```

有效性验证入口：

```bash
go test ./internal/fileaccess -count=1 -run '^TestRuntime'
```

## `FILEACCESS-T-017` 精确三目录准备、跨 UID 权限及 guard 观察者隔离

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-003`、`FILEACCESS-R-015`
- 需求复核摘要：`sha256:fbb7537b436bae3c5e827d2a59ee064984cf007011697a15fd8ce1db2685fc10`
- 实现复核摘要：`sha256:1e2a68bd499187673354acad3ee0b9ab0373315057c2003f313e54c5784decbb`
- Fixture：固定 ApplicationPlan；全新纯内存 Linux VM 中三个准确目录对象及引擎/控制面/第三用户
- 目标能力：`go`、`filesystem`、`process`、`linux`
- Oracle 来源：`return-value`、`error-contract`、`filesystem`、`runtime`
- 有效性证明：`fault-injection`
- 有效性证据：保留独立的固定 ACL 编码与三个真实 UID 子进程，通过实际 open/socket peer 验证生产准备与 guard；中断、替换与错误 owner 使用真实文件对象反例
- 超时：`2m`
- 敏感数据：合成 token 与测试 UID，不读取真实 secrets、Docker socket 或用户文件

前置条件：

- Linux 测试只允许显式 ANAS_FILEACCESS_APP_TEST_ROOT 的可销毁环境，缺少条件会 skip
- 真实内核 ACL 结果不等于 Docker 的三 capability 镜像组合或实际 Gopeed API socket 已验收

执行步骤：

- 拒绝任意路径、重复对象和冲突身份的准备声明
- 准备准确 state/config/IPC，重试并保留任务内容，单独重建瞬时 IPC
- 模拟恢复后目录编号变化，分别检查错误账号、权限不符和正确归属的重复恢复
- 使用真实三个不同 UID 读写状态和配置，再运行非 root PID1 guard 与不同 UID 控制面客户端

可观察断言：

- state 仅引擎身份可读写，root 所有配置只给精确引擎/控制面读权限，第三用户拒绝
- 未知已有资产、链接、对象替换和取消不发布有效 runtime receipt，不递归改写任务内容
- 瞬时 IPC 可独立重建但不能借此更换 state/config 身份；socket 重建后 ACL 精确
- 控制面可以查询实际 engine peer 状态但不能调用 root release/revoke；第三用户不可查询

反例与故障路径：

- 用 /etc 或 ../ 路径、同一目录充当多个根、未知旧 owner、非空旧 state 或配置凭据替换申请
- 用户越权读取别人的 task state，控制面写配置，第三用户连接 guard，非 root 调用 release/revoke

清理：

- 只删除显式 Linux fixture 内临时子目录；终止自建 guard 子进程和其 PID namespace，VM 正常关机

执行入口：

```bash
go test ./internal/fileaccess ./internal/runtimeguard -count=1 -run '^Test(Application|RestoredApplication|GuardNativeDistinctObserver)'
```

有效性验证入口：

```bash
go test ./internal/fileaccess ./internal/runtimeguard -count=1 -run '^Test(Application|RestoredApplication|GuardNativeDistinctObserver)'
```

## `FILEACCESS-T-018` Core 冻结声明、精确应用挂载与未准备实例拒绝启动

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-002`、`FILEACCESS-R-015`
- 需求复核摘要：`sha256:97e70e6d53d92c583376fd602d5293c7cc1ffda9e2173f9def641ba95ce6b84e`
- 实现复核摘要：`sha256:69322664ae5adebe000a4f9b79f22dec92bb1557494402d1ea3ce3b05f82ed5d`
- Fixture：t.TempDir 下合成 Module/Compose/v5 部署与 RuntimeSet，不连接 Docker daemon
- 目标能力：`go`、`filesystem`
- Oracle 来源：`return-value`、`error-contract`、`filesystem`
- 有效性证明：`counterexample`
- 有效性证据：每条反例直接修改独立 Compose/manifest 输入并核验真实校验返回错误；旧观察记录与缺少 runtime receipt 分别尝试启动，不以生成状态代替实际授权
- 超时：`2m`
- 敏感数据：仅虚构部署和账号标识，假 Compose 无业务凭据

前置条件：

- 仅执行 TestFileAccess 命名测试，Compose 使用假测试二进制或静态文件
- 完整 Linux Compose 激活、宿主资源门禁和运行撤权另行验收

执行步骤：

- 读取文件用途声明并与受管实例、Provider 和冻结 Resource 集合核对
- 破坏入口 guard、capability、network、restart、只读 config 或准确 source
- 尝试在缺少 runtime receipt 或只有 prepared 观察时调用启动参数生成
- 将同一声明放入旧版本、缺少/重复/其他 Provider 资源的冻结部署

可观察断言：

- Consumer 不能从声明输入 UID/source/凭据，v5 及精确资源匹配不可省略
- 基础应用只挂平台推导的 state/config/IPC，准备 helper 不能继承任意挂载/namespace/命令
- 缺少真实准备 receipt 不启动应用；停用/撤除操作不被该缺口锁死

反例与故障路径：

- 取消 guard、放宽 capability、宿主 network、自动 restart、config 可写或挂任意 /etc
- v4 携带新声明、资源缺失/重复/未知凭据，以及只有 Provider prepared 就启动

清理：

- Go 测试自动清理 t.TempDir，无外部运行时变更

执行入口：

```bash
go test ./internal/runner -count=1 -run '^TestFileAccess'
```

有效性验证入口：

```bash
go test ./internal/runner -count=1 -run '^TestFileAccess'
```

## `FILEACCESS-T-019` Gopeed Hook 消费文件声明而不创建或认领 userdata

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-002`、`FILEACCESS-R-003`、`FILEACCESS-R-015`
- 需求复核摘要：`sha256:059c11d0bfe56c9d1544f0c8edb066f7752b4b4a975871825f963ecd4816cad2`
- 实现复核摘要：`sha256:24949d1174204ae3fe02ff4f44f0c1b7ea15fb89dc383f378729e6d3a9acada6`
- Fixture：本机非 root Hook，两名虚构用户与临时 Secret Store/应用配置，不运行容器
- 目标能力：`go`、`filesystem`
- Oracle 来源：`return-value`、`filesystem`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：测试从实际 Hook 输出解析声明/Compose，并检查临时文件系统不存在被误创建的用户或引擎目录；修改冻结 actor 后再次执行真实 restore 入口要求拒绝
- 超时：`2m`
- 敏感数据：合成 API token 与虚构用户 UUID，派生 config 不输出到日志

前置条件：

- Hook 采用真实非 root 执行用户；root 会 skip，不能视为有效测试
- 仅验证 Consumer 接口和 RuntimeFiles；完整 Gopeed 仍受独立宿主授权/配额等未完成项阻塞

执行步骤：

- calculate/render 两用户配置，解析 file-access.json 和 Compose
- 核对 engine 不包含 private source/真实 UID，存在前置 file guard 和窄准备服务
- runtime_restore 交付每实例 config RuntimeFiles，确认不创建本人 userdata 或引擎 state/config
- 修改冻结 actor 或删除仍有保留状态的 Secret Store 身份后重试

可观察断言：

- 每用户只声明本人 Downloads，旧 private registry、storage_id 和浏览器来源路径不构成授权
- 引擎身份等待平台投影，实际 config 交平台准备，Hook 不自行 chown 或伪造 Provider 结果
- 冻结声明和持续身份秘密不能被可变配置或同名重建替换

反例与故障路径：

- 替换冻结 actor、重造已保留实例 ID、向 Compose 泄漏 anchor 或挂 Docker socket
- 由 Hook 预建 userdata 或直接写已属于引擎的 private state/config

清理：

- 测试临时 workspace 与秘密由 Go 测试清理，不连接 AD/SMB/Docker

执行入口：

```bash
go test ./modules/gopeed/hook -count=1 -run '^TestHookRenderAndRestoreDeclareFileAccess'
```

有效性验证入口：

```bash
go test ./modules/gopeed/hook -count=1 -run '^TestHookRenderAndRestoreDeclareFileAccess'
```

## `FILEACCESS-T-020` 当前文件绑定下的宿主资源校验与旧私有授权拒绝

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-002`、`FILEACCESS-R-015`
- 需求复核摘要：`sha256:97e70e6d53d92c583376fd602d5293c7cc1ffda9e2173f9def641ba95ce6b84e`
- 实现复核摘要：`sha256:4e451a42036a92f8de4314ced7cafda9f9d4e4352ffbf75882bd3b73450f3278`
- Fixture：临时冻结声明与 root 登记；隔离 Linux tmpfs 中真实三身份目录/只读 receipt，Docker 容器元数据为独立固定夹具
- 目标能力：`go`、`filesystem`、`linux`
- Oracle 来源：`filesystem`、`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：内核实际源对象和 root receipt 与固定非生产 Docker 元数据分开构造；每个元数据变异要求字节实际改变并被拒绝；独立固定 ACL/权限摘要与文件内容不由被测决策生成
- 超时：`2m`
- 敏感数据：虚构人员与数字身份，无生产凭据和真实业务文件

前置条件：

- 普通测试只执行配置与声明校验；TestHostRuntimeCurrent 仅在显式 ANAS_FILEACCESS_APP_TEST_ROOT=/fixture 的全新 root Linux tmpfs 运行，否则 skip
- 不连接实际 Docker、AD 或网络执行器；真实文件/ACL 证据不等同完整 hostd 或下载限速验收

执行步骤：

- 冻结当前 file_access 与 limits 的实例及个人写入目标，删除旧 private 授权分支
- 核对当前 root 登记、deployment、Provider、actor、精确资源与 root-owned receipt
- 以 controller=1000 和 engine=20001 检查真实源目录对象、权限与显式零额度
- 分别改变实际文件、receipt 或独立 Docker 元数据中的身份/组/挂载/入口/运行 generation

可观察断言：

- 限制仅消费当前 file_access 声明和受保护准备结果，不以工作区 UID、private grant 或旧版本替代文件授权
- 当前部署/Provider/actor/资源和控制身份匹配，实际引擎 UID/附加组/准确挂载与配置只读要求不可省略
- 替换目录、ACL 放宽、receipt 链接或旧上下文均拒绝；没有创建 private 树、改写归属或自动转换子卷
- 显式零额度读取实际后端；当前 Provider 未提供硬限能力时正数明确拒绝，不改为零
- root 配置只登记本 workspace 的 userdata，生成 profile 不给 userdata 可写绑定或读写路径

反例与故障路径：

- 删除当前 file_access、混入旧 private 授权、v4 部署、错 Resource target、错 actor/Provider/controller 或过期部署
- 额外/缺少组、错误源目录、额外挂载、可写配置、绕过 file guard、启用健康检查及旧 generation
- 目录替换、宽权限、receipt 符号链接、注册移除、旧配置字段与不受支持的正数额度

清理：

- 仅清除本次临时工作区并恢复注入函数，Linux VM 关机释放全部 tmpfs；不执行全局 Docker 或宿主网络清理

执行入口：

```bash
go test ./internal/runner -count=1 -run '^Test(RuntimeLimitsRequireCurrentFileIntent|FileAccessCurrentGopeedManifestResolvesProvider)$'
go test ./internal/hostaction ./internal/consoleconfig -count=1 -run '^Test(HostRuntimeCurrent|RuntimeWriteProfile|RuntimeFileAccessRegistration)'
```

有效性验证入口：

```bash
go test ./internal/runner -count=1 -run '^Test(RuntimeLimitsRequireCurrentFileIntent|FileAccessCurrentGopeedManifestResolvesProvider)$'
go test ./internal/hostaction ./internal/consoleconfig -count=1 -run '^Test(HostRuntimeCurrent|RuntimeWriteProfile|RuntimeFileAccessRegistration)'
```

## `FILEACCESS-T-021` 不同 UID 的 API socket 事件授权与重建

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-003`、`FILEACCESS-R-015`
- 需求复核摘要：`sha256:fbb7537b436bae3c5e827d2a59ee064984cf007011697a15fd8ce1db2685fc10`
- 实现复核摘要：`sha256:1c754d1c2a2b8cfddf8760a84ad4bc01fe8a8ee261bbe8cc8717573c35bd4711`
- Fixture：全新纯内存 Linux VM 中真实 Unix listener、引擎 20001、控制面 1000 与第三用户 30001
- 目标能力：`go`、`linux`、`filesystem`、`process`
- Oracle 来源：`runtime`、`filesystem`、`return-value`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：用实际 Unix listener 的两次创建/关闭及 chmod 触发内核事件，两个不同身份客户端执行真实 connect/read；错误对象触发生产观察器退出，不以日志存在代替权限证明
- 超时：`2m`
- 敏感数据：仅固定测试 UID 和 generation 文本，不生成或输出业务 token

前置条件：

- 必须显式 ANAS_FILEACCESS_APP_TEST_ROOT=/fixture 且 root，仅在无宿主共享/磁盘/网络的可销毁 VM 执行
- 缺少前提会 skip；本用例运行真实测试 listener，不代表已执行固定 Gopeed 完整镜像

执行步骤：

- 引擎启动前安装准确 socket 父目录的 inotify 观察
- 两次创建 listener 并显式 chmod 0600，分别使用控制面和第三用户真实连接
- 关闭第二次 listener 后在 socket 位置创建指向普通文件的符号链接

可观察断言：

- 两次 socket 创建和重置权限后，只有引擎/准确控制面可访问，连接回读匹配本次 generation
- 第三用户不能连接，不通过 group/world 放宽实现跨 UID 访问
- 替换为非 socket 对象使观察器失败关闭；符号链接目标内容与权限不被修改
- 使用文件事件处理重建和 chmod，没有按秒全用户权限扫描

反例与故障路径：

- listener 创建后恢复 owner-only 权限，证明不能只依赖目录默认 ACL
- 第三个真实 UID 尝试连接，socket 位置替换为符号链接，验证目标保持 0600

清理：

- 结束仅本次测试子进程，清除 RAM 临时目录并恢复夹具根权限，VM 正常关机

执行入口：

```bash
go test ./internal/fileaccess -count=1 -run '^TestSocketWatcherNative'
```

有效性验证入口：

```bash
go test ./internal/fileaccess -count=1 -run '^TestSocketWatcherNative'
```

## `FILEACCESS-T-022` 真实 Docker 三能力准备、内核身份与配置只读门禁

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-003`、`FILEACCESS-R-015`
- 需求复核摘要：`sha256:fbb7537b436bae3c5e827d2a59ee064984cf007011697a15fd8ce1db2685fc10`
- 实现复核摘要：`sha256:7f84049405f63da69d3a0ed24c1a5364aaf6a60c57ca2db9ab36854ebd1248e3`
- Fixture：新建无网卡/宿主共享的 ARM64 Linux VM、独立 Docker daemon、真实 ext4 三目录与明确合成的用户身份
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`
- Oracle 来源：`runtime`、`filesystem`、`error-contract`、`return-value`
- 有效性证明：`fault-injection`
- 有效性证据：初轮真实 Docker 中 config-rw 反例在下载目录留下负载文件，证明原入口遗漏配置 mount 只读检查；修复后同一反例及独立身份/路径反例均在写入前拒绝，正常对照仍成功
- 超时：`4m`
- 敏感数据：仅固定测试 UID、合成配置和 RAM/临时磁盘；无真实人员、域凭据或业务文件

前置条件：

- 安装执行必须由 file-access-install 驱动新建可销毁 VM；普通 Go 测试缺少显式 marker、内核参数、root 与准确 Docker data-root 会跳过或拒绝，不计通过
- 身份是固定测试数据，不验证 AD/Winbind、SMB 登录、Gopeed 协议或整体恢复；只验证本用例列明的真实运行边界

执行步骤：

- 导入仅含当前准备入口、文件 guard 和测试负载的独立镜像
- 真实容器只获得 CHOWN/DAC_OVERRIDE/FOWNER，使用三个准确 bind 完成准备并重复执行
- 以本人实际 UID/GID/附加组启动负载，实查宿主写入文件的 owner/mode 和状态内容
- 改变用户/组、目录对象或配置挂载的只读/准确性，要求在任何负载写入之前拒绝

可观察断言：

- 准备进程的实际 permitted/effective capability 仅为三项且 nnp 开启，无 privileged 或宿主挂载替代
- 本人进程可以写入本人下载和 state，生成文件归本人且为 0600；配置写入由内核以 EROFS 拒绝
- 错 UID、额外组、错误 inode、配置可写、配置非准确 mountpoint 或嵌套覆盖都在负载执行前拒绝
- 拒绝用例不仅检查退出码，还确认目标目录不存在负载试图写出的文件

反例与故障路径：

- 保持配置文件 owner/ACL 正确，但把配置目录 bind 改成 RW
- 把完整配置放入更大只读挂载，或用嵌套 bind 覆盖配置文件
- 额外组、错误实际 UID 和同权限的不同 inode

清理：

- 只删除本用例的精确容器/镜像与临时目录；驱动关闭本次 VM 并删除其独占临时磁盘/initramfs，保留日志与摘要，不操作既有 Docker

执行入口：

```bash
go test ./internal/fileaccess -count=1 -run '^TestDockerInstalled'
```

有效性验证入口：

```bash
go test ./internal/fileaccess -count=1 -run '^TestDockerInstalled'
```

## `FILEACCESS-T-023` 非 root Core 经真实 Compose 的通用文件准备与启停

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-001`、`FILEACCESS-R-003`、`FILEACCESS-R-015`
- 需求复核摘要：`sha256:a70b0f8b04f0ae72c516ba2e4c7397ae4774ef431926a9802ea3c45237761ca8`
- 实现复核摘要：`sha256:ffb95d52d4ea02876a489516006a59a811feaccacde97b2309e862a723187472`
- Fixture：同一专用离线 VM 中非 root 控制进程、真实 Core/Compose、Samba DirectoryPreparer 和没有 Gopeed 产品分支的文件 Consumer
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`
- Oracle 来源：`runtime`、`filesystem`、`return-value`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：真实守护进程和非 root 控制进程执行完整资源调用；通过宿主文件 owner/内容及再次 inspect 证明结果。移除当前投影是独立故障注入，后续 start 必须拒绝而撤除命令可执行
- 超时：`4m`
- 敏感数据：合成人员 anchor 与数值身份，不查询真实 AD，也不使用现有服务 token

前置条件：

- 必须有准确 VM marker 和独立 Docker data-root；没有安装条件为 skip 而非通过
- Provider 的人员身份为明确合成值，实际目录及资源/准备/运行调用为生产代码；不作为真实目录身份或全部文件生命周期的验收

执行步骤：

- 非 root 控制进程建立冻结资源及真实 Compose 服务，通过 Provider 固定操作获取个人用途目录
- Core 调用三能力准备容器，再 inspect、写入受保护投影并通过真实 Compose create/start
- 负载实际写本人文件和 state，确认重复 prepare 保留对象与状态
- 删除受保护 runtime projection 后再次 start，并验证 stop/down 仍可执行

可观察断言：

- Core 以 controller=1000 调用当前资源及准备流程，实际 payload 以 engine=20001 运行，无同 UID 或旧 private 回退
- 下载文件实际 owner/GID/mode 正确，重复准备不替换用途目录或清空状态
- 缺少 runtime projection 阻止重新启动已保留容器，实际 stop/down 不因该缺失而被封锁
- Provider 和 Consumer 使用真实 Compose exec/run/create/start，不把静态 YAML 或替换 Docker 输出当成运行事实

反例与故障路径：

- 删除 runtime projection 后对已存在容器请求 start
- 重复 prepare 时检测原目录 inode/权限绑定与应用进度是否被替换

清理：

- 仅按本用例准确 Compose 项目 down，删除本次镜像和临时工作区；驱动关闭该 VM 并回收其独占磁盘，不触及现存服务

执行入口：

```bash
go test ./internal/runner -count=1 -run '^TestFileAccessInstalledCoreComposeLifecycle$'
```

有效性验证入口：

```bash
go test ./internal/runner -count=1 -run '^TestFileAccessInstalledCoreComposeLifecycle$'
```

## `FILEACCESS-T-024` 固定 Gopeed 引擎的真实 HTTP 文件与跨 UID socket 重启

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-003`、`FILEACCESS-R-015`
- 需求复核摘要：`sha256:fbb7537b436bae3c5e827d2a59ee064984cf007011697a15fd8ce1db2685fc10`
- 实现复核摘要：`sha256:71c62c225ee85e3a9978bc1f47a70edf1144f10a44e33533a98d1e0cd074b248`
- Fixture：同一独立离线 Docker VM，固定 commit 加仓库 Unix listener 补丁的 Gopeed API 测试构建、当前两个 guard 与准备入口
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`
- Oracle 来源：`api`、`runtime`、`filesystem`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：真实 upstream API、HTTP 下载器、Bolt 状态和当前 guard 运行；两轮检查实际文件及任务，权限反例使用不同真实 UID 与错误 token，不以模型工作状态替代下载成功
- 超时：`4m`
- 敏感数据：合成 API token 与明确测试数据，未配置真实域账号；token 不下发真实浏览器或写入公共日志

前置条件：

- 驱动显式接收另行构建的 pinned ARM64 Gopeed 二进制并记录摘要；测试缺少显式 engine 标志则 skip，不计通过
- 人员身份为合成值，fixture root 直接放行 PID1 guard；不验证 AD、OIDC、正式 Flutter UI、hostd 网络/配额准入、HTTPS/BT 或磁盘备份恢复
- VM 没有网卡或宿主共享，HTTP 内容源只监听引擎容器的 loopback

执行步骤：

- 三能力准备容器交付与当前 Hook 相同形状的引擎配置和受保护身份记录
- 运行当前 file-access-guard 与 engine-guard，再由明确 fixture-only root 客户端放行准确 PID/UID 的等待实例
- 以真实控制面 UID 1000 调用引擎 20001 的 Unix API，创建实际 HTTP 任务并检查完成内容和文件 owner/mode
- 停止并启动同一容器，确认新 socket、原任务/文件和配置；第三 UID 与错误 API token 均被拒绝

可观察断言：

- 真实 API 版本为 1.9.3，初始及重启后默认目录 /downloads 与 maxRunning=2 正确
- 实际 HTTP 任务完成，内容逐字节匹配独立源，文件 uid=20001/gid=20000 且 mode=0600
- 重启保留同一任务 ID 与数据，API socket 确实重建后控制面仍可连接
- 第三 UID 在 Unix connect 处得到 EACCES，错误 API token 得到 401

反例与故障路径：

- 实际容器停止后重启，旧 socket 不能作为新运行代际证明；固定旧 fd 防止 inode 重用使断言含混
- 第三用户连接准确 socket 和控制面提交错误 API token

清理：

- 只停止移除本次准确命名引擎容器/镜像，清理其临时目录；VM 关机释放独立运行环境，保持现有业务服务不变

执行入口：

```bash
go test ./internal/fileaccess -count=1 -run '^TestDockerInstalledPinnedGopeedHTTPAndRestart$'
```

有效性验证入口：

```bash
go test ./internal/fileaccess -count=1 -run '^TestDockerInstalledPinnedGopeedHTTPAndRestart$'
```

## `FILEACCESS-T-025` 真实 LDAPS 与 Winbind 身份、SMB 和 Consumer 共用 Home

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-005`、`FILEACCESS-R-015`
- 需求复核摘要：`sha256:c23117b33ea24a07efe3e938db1cb93f10bab2c3b748bb6851758b782ed13e49`
- 实现复核摘要：`sha256:ddf6cbb963e0e38ebc42a037bf35692690d64678865cf38d1323629dcae65178`
- Fixture：无网卡/宿主共享的新 ARM64 VM 内独立 Docker internal 网络、新建 Samba 4.23.6 测试域与成员，生产身份CLI、原生Home VFS与模板
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`api`、`runtime`、`filesystem`、`error-contract`、`return-value`
- 有效性证明：`fault-injection`
- 有效性证据：最初真实目录测试分别暴露域根转介和本人 SID 附加项导致拒绝的问题；修复保留唯一性/TLS/映射校验。成功与反例通过真实 Samba 协议、Winbind 命令及实际 inode/文件内容观察，不依赖替换 LDAP/SMB 返回值
- 超时：`4m`
- 敏感数据：仅隔离域的公开合成测试密码、短期证书和虚构账号；不使用或输出真实服务密码/用户数据

前置条件：

- 仅通过已校验资产的 file-access-install 驱动 --samba-identity 执行；必须有固定 marker、内核参数及独立 Docker data-root，无外部域/宿主 endpoint 可选项
- 明确的临时人员、测试证书和密码只属于新建测试域；不是在既有 AD 或现有共享目录操作
- 使用固定 Samba 根文件系统及当前 FS 配置/CLI，不表示完整发布镜像、生产 LAN、全部 Windows ACL 或运行撤权通过

执行步骤：

- 新建离线测试域、人员/只读服务账号与可信 TLS，成员真实入域并通过 Winbind trust 查询
- 由 Consumer ensure 首次准备 Alice，再由 SMB 首次准备 Bob，比较两入口的 Home inode 与用途创建时机
- 通过实际 Winbind UID 写文件，再经已认证 SMB 读取，比较文件内容、目录 owner/GID/mode 和当前 inspect
- 测试空格/单引号账号的参数传输，以及错误 TLS 主机名、跨用户读取、账号停用和同名目录对象替换

可观察断言：

- 真实 LDAPS 以只读服务账号核验 anchor/SID/状态，真实 Winbind 提供 UID/GID 和可双向复核的 AD 组，无合成数字身份替代
- Consumer-first 与 SMB-first 进入同一准备核心，已有可信 Home inode 保持，SMB 访问不预建未申请的 Downloads
- 实际属主与 Winbind 相符，私人目录 0700，SMB 可读取本人由本地映射身份写入的同一文件
- 空格/单引号不会拆分为其他参数或认领不同 Home；错误证书目标、跨用户读取及停用账号被拒绝
- 活跃账号的 Home 被同名同属主新目录替换时，Provider 不发布绑定且 SMB 因原生连接检查失败拒绝连接，原文件保持

反例与故障路径：

- 普通域根搜索返回一名有效用户和三个转介；限定域控制解决范围问题，但非预期转介/重复/不支持 critical control 仍由独立单元反例拒绝
- 实际 Winbind user-groups 包含本人 SID 的 GID 自映射，该项不当作 AD 组授权；未确认组与映射错误仍拒绝
- 错误 TLS 主机名、第三人员读私人文件、目录账号停用，以及同名同 owner 但不同 inode 的 Home

清理：

- 按本次准确容器及 network 名移除资源，再删除该临时目录；驱动关机并删除独占磁盘/initramfs，不调用既有 Docker 或生产域

执行入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^TestSambaInstalledIdentityAndSharedHomeEnsure$'
```

有效性验证入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^TestSambaInstalledIdentityAndSharedHomeEnsure$'
```

## `FILEACCESS-T-026` 真实 Samba Provider 身份驱动 Gopeed 下载与重启

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-003`、`FILEACCESS-R-005`、`FILEACCESS-R-015`
- 需求复核摘要：`sha256:3f47f9fc8ea458a52c1e1af2b516ed3deb3df708925531222b610938ba12383c`
- 实现复核摘要：`sha256:21483825b6aa3626717fada4fed285b508d037455c4fc5ed36e1e0e5676d61a4`
- Fixture：独立离线 VM 内新建真实 AD/Winbind 成员，生产 Provider ensure 的 root-only 原样结果与固定 Gopeed API 引擎
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`api`、`runtime`、`filesystem`、`error-contract`、`return-value`
- 有效性证明：`fault-injection`
- 有效性证据：生产 Provider 在同一新域中取得真实映射并交给实际 Gopeed；观察实际下载内容/属主、两个运行代际的任务/socket 和 SMB 读回。绑定没有人为改成20001等固定身份，文件源也不由测试重新准备或改属主
- 超时：`4m`
- 敏感数据：只有新域测试账号、临时证书和合成 API token；无生产凭据或用户文件

前置条件：

- file-access-install 同时显式指定 --samba-identity 和固定 --gopeed-binary；普通测试缺少条件则 skip，不计通过
- Provider 使用真实 LDAPS/Winbind，下载与准备流程运行实际容器；运行绑定交接为明确 fixture-only root 文件，不代替生产 Core/hostd 完整准入
- root 仅通过既有 guard 的准确 PID/UID 接口释放测试负载；不验证 OIDC/Flutter UI、hostd 网络/配额、BT/HTTPS 或备份恢复

执行步骤：

- 对普通账号与单引号账号分别以 gopeed Consumer 上下文调用实际 Provider ensure
- 原样交付其 Resource、身份、组、source/inode/ACL 观察，不重算或替换为固定 UID，不 chown 已准备的用户源目录
- 三能力准备任务交付 state/config/IPC，实际引擎按 Provider UID/GID/必要组运行并完成 HTTP 下载
- 同实例停止重启后检查相同任务/内容及重新创建的 API socket，第三 UID 与错误 token 被拒绝
- 普通和单引号账号均通过SMB读回Gopeed实际下载文件并与源内容比较

可观察断言：

- 两个真实目录人员各自使用 Provider 观察到的 UID/GID 和组，实际文件属主对应本人、mode=0600，不按用户名或 RID 推算权限
- 单引号路径按原名本地挂载，文件没有写入下划线替代路径，HTTP 内容实际完成且重启保留任务/结果
- 非 root 控制面能跨 UID 访问两代 socket，第三身份在 connect 处被拒绝，错误 API token 得到401
- 普通和单引号账号的SMB读取与Gopeed下载指向同一原生文件，不复制另一份用户文件区
- 驱动结果区分 VM 正常退出、每个请求用例与全部通过；父测试失败不能被其子测试的 PASS 前缀误当成通过

反例与故障路径：

- 真实实例停止重启后要求新 socket，固定前代 fd 避免 inode 复用混淆
- 第三真实 UID 和错误 token 的访问拒绝
- 与T025同时执行时任何SMB登录或文件结果失败都使驱动失败，不因下载子集通过而抹去

清理：

- 只移除本次确切命名 Gopeed 容器/镜像及应用临时目录，保留 Provider 文件至整个域夹具结束；驱动清理自建 VM/磁盘，不接触已有服务

执行入口：

```bash
go test ./internal/fileaccess -count=1 -run '^TestDockerInstalledGopeedFromSambaBinding$'
```

有效性验证入口：

```bash
go test ./internal/fileaccess -count=1 -run '^TestDockerInstalledGopeedFromSambaBinding$'
```

## `FILEACCESS-T-027` 原生 Samba 认证会话与无损 Home 入口

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-005`、`FILEACCESS-R-015`
- 需求复核摘要：`sha256:c23117b33ea24a07efe3e938db1cb93f10bab2c3b748bb6851758b782ed13e49`
- 实现复核摘要：`sha256:15e46fa1627b7dcfa96f03ba1bed1e4e9768acccf163f28943e843d5558787f9`
- Fixture：二进制会话单元反例与独立离线VM实际Samba VFS编译/加载，原始SID和实际Unix token，真实临时域
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`runtime`、`filesystem`、`api`、`return-value`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：前轮%U/%u实际丢失单引号，当前用同一人员和真实SMB重跑成功；百分号初测在客户端被截断，改用库的独立用户名setter后实际传递全名并验证同一内容。Home替换反例同时检查连接拒绝和未产生文件，不把通用NT_STATUS_UNSUCCESSFUL误当成成功
- 超时：`8m`
- 敏感数据：固定合成域人员、短期CA与测试密码；原始名称可出现在测试诊断，生产helper只输出通用错误

前置条件：

- 普通Go测试执行解析/准备顺序反例；实际VFS验证必须通过专用无网卡VM驱动及准确marker，不在既有宿主或AD安装模块
- 原生模块按固定Ubuntu Samba4.23.6包及校验源码编译，动态加载核对完整版本和VFS版本；没有猜测私有ABI偏移
- 安装用例要求显式native模块或离线构建包；不代表正式UI/OIDC、hostd资源准入、完整共享撤权或发布镜像已完成

执行步骤：

- 解析长度前缀的原始账户/域/SID/UID/GID，逐项注入截断、溢出、尾数据和不同身份
- 原生连接读取真实认证会话，固定fexecve调用共享ensure-smb-session，无shell与%U/%u替换
- 真域创建单引号和下划线的两个独立账号及空格/百分号账号，SMB-first后Consumer准备保持同一Home
- 用字面Credentials接口实际传递百分号名称，避免smbclient自身把它解析成username/password分隔符
- 比较真实文件内容，替换同名Home后要求连接失败且写入文件不存在；保留其他账号/证书拒绝反例

可观察断言：

- 错SID/UID/GID/域、被有损替换的名称在目录准备前拒绝，准备期间身份变化不返回Home
- 字面单引号、空格、下划线和百分号保持原名；同时存在的相似名账号不串用Home或文件
- helper只用固定已核验root-owned可执行fd，二进制输入输出有限长/截止时间；无shell、用户选路径或任意命令
- 原生侧复核Home真实owner/mode/device/inode并拒绝链接/嵌套挂载，然后才设置连接路径；失败没有父目录或旧shell回退
- 目录替换失败时客户端不能完成tree connect，也不能向替代目录写出文件；原文件保留

反例与故障路径：

- root或最大值UID/GID、错误SID/域、截断/尾数据/巨大长度/空名字、路径逃逸和无效UTF8
- 相似但不同人员o'brien与o_brien同时存在，原始名称不能经替换映射到另一人
- 同名同owner但不同inode的Home，错误TLS目标及停用人员

清理：

- 只回收本次子进程/容器/网络和独占VM磁盘，保留编译/输入摘要和日志；不操作现有Docker或人员文件

执行入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^Test(SMBSession|SMBTemplate|SambaInstalledIdentity)'
```

有效性验证入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^Test(SMBSession|SMBTemplate|SambaInstalledIdentity)'
```

## `FILEACCESS-T-028` r8精确Dockerfile构建与双架构镜像原始入口验证

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-005`、`FILEACCESS-R-015`
- 需求复核摘要：`sha256:c23117b33ea24a07efe3e938db1cb93f10bab2c3b748bb6851758b782ed13e49`
- 实现复核摘要：`sha256:3884989a8d9046e7799e6686f71cbb6ae03d36bc2586f50a6c99710205580c0e`
- Fixture：无网卡/宿主共享的新VM；原始OCI和签名APT离线输入，实际BuildKit多阶段构建与镜像自己的入口/CLI/Native
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`runtime`、`filesystem`、`api`、`return-value`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：Dockerfile完整构建生成实际镜像ID，使用各自镜像入口入域/SMB；反例复用真实协议和原生文件检查，不把source contract或跨平台编译代替实际运行
- 超时：`35m`
- 敏感数据：临时测试域与合成凭据，输入原始公共资产及SHA；无生产用户或服务凭据

前置条件：

- 必须显式 --release-build-bundle，使用准确marker、内核参数和独立Docker data-root；普通安装测试缺少开关为skip，不算通过
- 输入bundle包含逐文件摘要、原始签名APT元数据和原始OCI摘要，镜像只在本次VM导入，不推送、不替换现有服务
- ARM64本机VM、AMD64用户态模拟与原生x86 KVM分开记录；原生验证仅在新建受限VM中执行，要求基线/资源与退出清理证明，不在既有宿主直接运行客户机脚本
- 不将镜像构建或本子集当作完整hostd资源放行、OIDC/UI、共享策略及撤权恢复通过

执行步骤：

- 本机检查运行依赖/固定源码摘要/最终镜像分层，并测试只读离线mirror的manifest摘要、路径与HTTP范围请求
- VM内使用仓库Dockerfile和准确shared源码，分别构建ARM64与AMD64完整镜像；核验运行版本与编译工具不留在最终镜像
- 镜像默认入口自行载入CA、生成配置、入域/登记DNS和启动服务，不替换其生产CLI或原生模块
- 实际LDAPS/Winbind和SMB执行普通/特殊名称、共同Home、文件往返及账号/对象/权限拒绝反例

可观察断言：

- 实际镜像架构与请求一致，保留固定Samba包/源码摘要，最终镜像不含编译器或构建源树
- 运行使用镜像原始entrypoint和内置CLI/原生模块，不以fixture覆盖产品文件来掩盖构建缺项
- 同网段DC不要求无用默认路由，需跨macvlan路由时仍验证接口后精确配置
- 原始签名/内容地址输入保持核验，mirror路径逃逸/未知对象/越界Range被拒绝，tag和digest返回同一manifest字节
- 构建和运行分别记录；父用例或任一请求架构失败不能因另一架构成功被标成完成
- 默认结果要求两架构，单架构只接受明确专测范围；中断和超时必须非零退出，不将正常清理当通过

反例与故障路径：

- 错误mirror路径、目录链接逃逸、非法range、缺少映射输入或摘要错误
- 同网段没有默认路由与需要路由但无合法接口的独立分支
- 沿用真实身份/SMB用例的跨用户、错误证书、停用和同名同owner新inode替换

清理：

- 只清理本次临时VM的精确容器/网络及BuildKit和只读mirror进程，关机后删除独占磁盘/initramfs；不操作现有Docker或外部目录账号

执行入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^Test(SMBRelease|SambaInstalledReleaseImages)'
python3 test-env/fixtures/file-access-install/release_server_test.py
```

有效性验证入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^Test(SMBRelease|SambaInstalledReleaseImages)'
python3 test-env/fixtures/file-access-install/release_server_test.py
```

## `FILEACCESS-T-029` DNS注册失败的私有诊断、拒绝盲目更新与实际运行阶段探针

- 级别：`contract`
- 覆盖需求：`FILEACCESS-R-005`、`FILEACCESS-R-015`
- 需求复核摘要：`sha256:c23117b33ea24a07efe3e938db1cb93f10bab2c3b748bb6851758b782ed13e49`
- 实现复核摘要：`sha256:104e66bc6989f2297c1745e47ed142fb9e61a37e0e35133b76d32eb16c477c17`
- Fixture：命令故障注入与独立离线VM内AMD64真实runtime阶段、新建AD；不在已有域执行
- 目标能力：`go`、`filesystem`、`process`、`linux`、`docker`、`network`
- Oracle 来源：`filesystem`、`runtime`、`return-value`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：生产脚本处理独立命令输出和退出码；测试检查真实调用顺序、无后续写入、工作目录清理及无敏感哨兵。真实安装使用新域和原始runtime镜像入口，不替换登记脚本
- 超时：`10m`
- 敏感数据：故意输出的固定假密码哨兵与全新离线域的合成凭据；不会读取真实域密码

前置条件：

- 单元用例运行生产DNS脚本和记录调用的假命令；实际DNS探针必须显式 --release-dns-probe、--release-build-bundle、--samba-identity
- 探针仅原Dockerfile的samba_runtime阶段，不含原生模块或完整镜像运行验收；普通环境的skip不算通过

执行步骤：

- 对取票、初次/最终RPC查询、更新和DNS读回分别注入非零退出与秘密输出
- 对明确不存在记录与未授权/连接/进程错误使用独立反例，检查是否发生后续DNS操作
- 使用原始AMD64运行阶段入口复现真实DNS登记，保留阶段和失败退出；完整双架构验收另由T028执行

可观察断言：

- 日志仅固定阶段、退出码和允许类别，不含密码、原始远端消息、命令参数或私有票据路径
- 临时输出及票据缓存退出后移除；认证或未知查询失败后不盲目增加/删除记录
- 仅明确的初次记录不存在可创建，创建后仍需RPC及真实DNS读回一致
- 数值退出状态非零或最终内容不符时不声称登记成功，不绕过启动拒绝
- 明确向数字DC的53端口查询A记录，校验事务ID、问题/回答名称、类型/类、唯一IP和报文完整性；错来源、错误码、截断/尾数据或超时拒绝，不以hosts/NSS/RPC代替DNS
- DNS-only范围与完整发布镜像用不同标签/测试名/证据scope；不通过其中一个替代另一个

反例与故障路径：

- 取票/查询/更新/读回错误、伪造秘密输出、模拟信号退出、返回错误地址
- 初次查询拒绝访问与确切record-absent的不同处理，读回有正确地址但进程失败仍拒绝
- 使用独立struct编码压缩DNS应答；错ID/名称/类型/类/IP、多回答、错误码、截断/尾数据和真实UDP非权威源/静默服务

清理：

- 单元临时目录与子进程清理；实际运行只移除本次准确容器/网络和独占VM磁盘，无已有服务或业务数据操作

执行入口：

```bash
go test ./modules/samba_fs/hook -count=1 -run '^TestDNSRegistration'
go test ./modules/samba_fs/fileaccess -count=1 -run '^TestSambaInstalledDNSRegistration$'
python3 test-env/fixtures/file-access-install/dns_readback_test.py
```

有效性验证入口：

```bash
go test ./modules/samba_fs/hook -count=1 -run '^TestDNSRegistration'
go test ./modules/samba_fs/fileaccess -count=1 -run '^TestSambaInstalledDNSRegistration$'
python3 test-env/fixtures/file-access-install/dns_readback_test.py
```

## `FILEACCESS-T-030` 应用准备错误分类与私密输出隔离

- 级别：`unit`
- 覆盖需求：`FILEACCESS-R-003`、`FILEACCESS-R-015`
- 需求复核摘要：`sha256:fbb7537b436bae3c5e827d2a59ee064984cf007011697a15fd8ce1db2685fc10`
- 实现复核摘要：`sha256:caeff2352550d139c8459b4b1280f1c900fe1e54357d4631a076b09c152d3837`
- Fixture：本机纯Go的应用准备结果分类与现有Provider返回值校验，不运行Docker或改目录
- 目标能力：`go`
- Oracle 来源：`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：直接运行生产分类函数，将固定秘密哨兵分别放在error/output并检验不泄露；普通平台单测不代表真实Docker准备通过
- 超时：`1m`
- 敏感数据：只使用合成哨兵，不输出真实计划或凭据

前置条件：

- 使用固定合成错误和输出，不读取真实目录凭据

执行步骤：

- 分别输入成功ack、deadline、cancel、普通执行错误和非法输出
- 在错误原因及输出中嵌入私密哨兵，检查返回诊断只含固定分类
- 验证false、额外字段、重复JSON均不发布成功

可观察断言：

- 本地context超时与取消可区别于执行失败和非法ack，不延长现有期限
- 原始cause、Provider输出和准备配置不进入诊断，不以截断私密字符串替代固定分类
- 只有原约定prepared:true的准确ack可成功，错误或模糊输入始终拒绝

反例与故障路径：

- 私密错误cause、私密stdout、prepared:false、额外字段和重复JSON

清理：

- 无外部资源或状态写入

执行入口：

```bash
go test ./internal/runner -count=1 -run '^TestFileApplicationPreparationFailureIsBounded$'
```

有效性验证入口：

```bash
go test ./internal/runner -count=1 -run '^TestFileApplicationPreparationFailureIsBounded$'
```

## `FILEACCESS-T-031` 共享策略上限、准确ACL准备与实际只读挂载

- 级别：`e2e`
- 覆盖需求：`FILEACCESS-R-006`、`FILEACCESS-R-009`、`FILEACCESS-R-010`、`FILEACCESS-R-012`、`FILEACCESS-R-013`、`FILEACCESS-R-014`、`FILEACCESS-R-015`、`FILEACCESS-R-016`、`FILEACCESS-R-020`、`FILEACCESS-R-030`
- 需求复核摘要：`sha256:403006b704dd0e3967b58a451f0c39307d300008748fc1bced73c965d848eb74`
- 实现复核摘要：`sha256:442a9e4e71f779a73409d93e94926a10ec8bd8da5bb8d4045a70548e79a23361`
- Fixture：本机封闭共享策略/LDAP反例及准确标记的新原生Linux客户机，通用Consumer的真实UID/组/RO bind和内核ACL
- 目标能力：`go`、`linux`、`filesystem`、`process`
- Oracle 来源：`filesystem`、`runtime`、`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：可信策略和实际共享对象分别变异，独立无Gopeed的子进程以真实uid/groups及RO挂载做文件IO，显式0600作为继承收窄对照，不仅检查权限字符串
- 超时：`3m`
- 敏感数据：只使用合成身份和临时目录，不读取生产凭据

前置条件：

- 本机策略与模拟LDAP结果不等于实机身份验证；真实内核部分必须显式ANAS_FILEACCESS_SHARED_TEST及新客户机标记
- 沿用批准的基础POSIX/default ACL，不读取既有业务目录或以复杂Windows ACL为已支持配置

执行步骤：

- 逐一验证四种模式中普通人员、写入者、管理员、陌生域和访客的RO/RW上限；过量请求在目录操作前拒绝
- 检查安全组唯一性、域SID及GID双向映射前后的策略/身份变化，不按调用者传入的数字或目录名授权
- 在root控制的新暂存目录建立ACL和持久归属，再排他发布用途；重复准备不改已有文件或创建个人Home
- 启动独立挂载命名空间，以准确非root身份检查源对象和实际RO/RW；两个写入者共同覆盖、改名和删除
- 验证主动RO写入者同样EROFS，显式0600新文件压缩共享权限；权限mask、默认ACL、Windows元数据、根/叶替换和符号链接拒绝

可观察断言：

- 共享策略只来自受信安装与当前目录事实，拒绝额外RW而不静默升级或降级申请
- 正确read_only投影在实际内核挂载上禁止写入，即使相同UID或写入组拥有底层文件权限
- 仅新建准确描述符可设置owner/ACL，未登记旧用途、对象替换和异常ACL不被接管或修复
- 新0666文件继承共同写权限，主动0600收窄后另一写入者被拒绝；不能把默认ACL存在当成所有创建方式都安全
- 原prepared结果仍须在实际fd/挂载和kernel identity上核验，不向非root消费者赋予root或额外挂载能力

反例与故障路径：

- 错误域/角色/GuestUID、普通人RW、重复或不完整LDAP安全组、前后策略变化、根或用途替换、收窄mask、缺省ACL丢失、Windows元数据、未登记旧目录、RO挂载写入

清理：

- 只清理测试临时目录和子命名空间；实机外层正常关机并回收准确新VM资源，保留宿主严格前后基线

执行入口：

```bash
go test ./modules/samba_fs/fileaccess -race -count=1 -run '^TestShared(Policy|Provider|LDAP)'
go test ./modules/samba_fs/fileaccess -count=1 -run '^TestShared(Kernel|Preparation)'
```

有效性验证入口：

```bash
go test ./modules/samba_fs/fileaccess -race -count=1 -run '^TestShared(Policy|Provider|LDAP)'
```

## `FILEACCESS-T-032` 四种实际Samba共享组合与通用本地Consumer一致性

- 级别：`e2e`
- 覆盖需求：`FILEACCESS-R-004`、`FILEACCESS-R-005`、`FILEACCESS-R-006`、`FILEACCESS-R-007`、`FILEACCESS-R-012`、`FILEACCESS-R-013`、`FILEACCESS-R-014`、`FILEACCESS-R-016`、`FILEACCESS-R-017`、`FILEACCESS-R-030`
- 需求复核摘要：`sha256:0b503bd8c9c9d76477cd06ac6d1915e45e0c4c5e3a68d61844c3f9392e67a13a`
- 实现复核摘要：`sha256:c84d493f1f0e376a5ac0c5f641ce06c5db928533e936b6a73f0cd859c8a2fc2b`
- Fixture：新ln原生KVM和专用Docker、新合成AD/LDAPS及真实Winbind、生产smb.conf与fix_perm脚本、当前Provider CLI和不含Gopeed的实际挂载Consumer
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`filesystem`、`runtime`、`network`、`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：相同真实目录身份通过SMB和精确本地挂载两条独立路径访问同一文件；两种模式与guest开关分别正反对照，实际内核RO检查不以配置字符串替代
- 超时：`15m`
- 敏感数据：仅新合成域的固定测试账号；原始域日志存客户机私有证据，不外传生产密码或token

前置条件：

- 准确新客户机和独立Docker data-root，原2048MiB客户机与512MiB宿主保留，缓存镜像/输入摘要验证；缺标记skip不算通过
- 四组合使用各自新建非默认名称共享根，五人覆盖两个普通人、两个写入者及文件管理员，不改变真实账号或现有目录
- 生产根初始化/共享模板与当前CLI真实运行；不声称完整发布镜像、Gopeed公共下载或运行中变更撤权验收

执行步骤：

- 通过当前只读LDAPS和真实Winbind解析各人的文件身份、共享安全组和自定义用途路径
- 逐一配置all_rw和all_read_group_write及Guest No/Yes，运行生产初始化及SMB配置，按需准备唯一公共Downloads
- 真实smbclient执行本人及跨创建者的读、覆盖、改名和删除，普通只读人员拒绝写，guest仅Yes能读且始终不能写
- 当前CLI读回prepared结果，外部通用Consumer核验真实source、非root身份和实际bind mount，再进行相同文件读写
- 四组合分别核对只读挂载和共同写入语义，发布准确结果后回收新客户机并比较宿主十项基线

可观察断言：

- 普通模式仅影响已认证共享上限，No禁止访客而Yes只读；任何组合不把nobody当作应用登录人
- Writer和文件管理员只以实际用户身份在本地访问，不把SMB admin users映射成Consumer root
- 共享目录名和数字组来自真实安装/权威解析，不能写死Share、手填UID或复用旧个人目录权限
- SMB创建后的同一文件由本地Consumer真实读写并遵守RO，允许写入者共同覆盖/改名/删除，不以复制文件伪造一致
- 全部四组合功能与严格宿主前后保护分别通过才能声明该限定子集通过，不因VM已回收忽略宿主变化

反例与故障路径：

- 普通人受限模式RW请求、SMB guest写入、Guest No读取、写入者RO挂载写入、已准备目录出现不支持ACL、虚拟机标记或固定镜像不匹配

清理：

- 只移除新客户机准确测试容器/网络，外层正常关机回收本次盘/密钥/端口，保留原始基线及失败，不操作现有业务容器

执行入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^TestSambaInstalledSharedMatrix$'
```

有效性验证入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^TestSambaInstalledSharedMatrix$'
```

## `FILEACCESS-T-033` 私有loop Btrfs上的Home子卷、用量限制开关、内核写满与嵌套子卷备份恢复

- 级别：`e2e`
- 覆盖需求：`FILEACCESS-R-031`、`FILEACCESS-R-033`、`FILEACCESS-R-038`
- 需求复核摘要：`sha256:1f0836acb23ccb3100f960f0174e1fc08c7d40e42c38e59dccae94f07ae0e1f9`
- 实现复核摘要：`sha256:3a0c226ee873e25634abbe1bd8e51f3644ba79fbe57e69f908eb3d2cf5cd2a76`
- Fixture：测试主机上新建的私有1GiB loop Btrfs镜像（/tmp/anas-home-quota-XXXXXX，带标记文件）；以root运行交叉编译的runner测试二进制
- 目标能力：`go`、`linux`、`filesystem`
- Oracle 来源：`filesystem`、`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：2026-11-22 nans（内核7.0.0-43、btrfs-progs 6.17.1）首轮暴露40字节配额状态记录不被接受、第二轮暴露旧userdata嵌套子卷无法删除，修复后第三轮通过；结论记在userdata计划§39.5
- 超时：`5m`
- 敏感数据：只写合成文件，不含账号或凭据

前置条件：

- 只接受匹配路径、带标记且实际为/dev/loop挂载的Btrfs；配额开关作用于整个文件系统，绝不选宿主根盘或现有工作区
- 镜像在测试后卸载并删除，不保留宿主状态
- 以root运行并设置ANAS_HOME_QUOTA_FIXTURE指向该镜像目录；未设置时跳过，跳过不算通过

执行步骤：

- 用samba_fs相同的无特权建子卷函数建两个Home和公共目录，写入文件
- 从关闭开始开启配额并等待统计完成，给Home设8MiB上限后写入直到内核报EDQUOT，读回用量和上限，并拒绝低于用量的新上限
- 关闭配额后确认不再限制写入，再次开启后确认旧上限已消失并可重新写入
- 发现全部嵌套子卷，覆盖检查通过；只读快照父目录并逐个捕获子卷，修改源文件后恢复
- 核对恢复后的Home与公共目录都是子卷、内容回到快照时刻、可写入上限，且旧userdata副本已删除

可观察断言：

- 内核在上限处返回EDQUOT，读回的上限等于设定值，低于用量的上限被拒绝
- 关闭配额后不再限制且不报告上限；重新开启后旧上限不存在，记录的上限可重新写入
- 快照覆盖不因嵌套子卷失败，恢复后每个子卷内容正确且仍是子卷，旧副本不残留

反例与故障路径：

- 写超上限、上限低于已用量、配额关闭时写入、非loop或无标记的目录、恢复前修改源文件

清理：

- 卸载并删除本次私有镜像目录，不操作宿主根盘、现有工作区或容器

执行入口：

```bash
go test ./internal/runner -count=1 -run '^TestHomeQuotaToggleLimitAndNestedBackupNative$' -v
```

有效性验证入口：

```bash
go test ./internal/runner -count=1 -run '^TestHomeQuotaToggleLimitAndNestedBackupNative$' -v
```

## `FILEACCESS-T-034` 恢复后由Provider重新核定Home归属并拒绝属主不符

- 级别：`e2e`
- 覆盖需求：`FILEACCESS-R-037`
- 需求复核摘要：`sha256:13c7b2e5ed41294e3e84872c78cd4d0086235c9ae0c92438caf87072c5a9035b`
- 实现复核摘要：`sha256:f874543637347c8bc339c0609f058507867e25489f210fefb4b7c8851ff9a1bd`
- Fixture：测试主机上root新建的私有1GiB loop Btrfs镜像（/tmp/anas-home-quota-XXXXXX，带标记）；交叉编译的samba_fs测试二进制以root运行
- 目标能力：`go`、`linux`、`filesystem`
- Oracle 来源：`filesystem`、`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：2026-11-22 nans（内核7.0.0-43）首轮暴露设备号复用使模拟无效，调整后通过；结论记在userdata计划§39.6
- 超时：`5m`
- 敏感数据：只用合成身份与文件

前置条件：

- 只接受匹配路径、带标记且由root创建的私有镜像；不触碰宿主根盘、现有工作区或容器
- 以root运行并设置ANAS_HOME_QUOTA_FIXTURE；未设置时跳过，跳过不算通过

执行步骤：

- 建两个Home子卷与对应的合规归属记录
- 对一个Home做快照、删除、占用释放的设备号后再快照回来，模拟恢复使其设备号改变
- 先把另一个Home属主改掉执行重新核定，确认整次失败且记录字节不变
- 恢复属主后重新核定，确认只更新被恢复Home的设备号和inode，其余字段及未变Home不改，第二次执行无变化

可观察断言：

- 恢复后设备号改变的Home在路径与属主核对通过后才被重新记录
- 属主不符时拒绝且不写入记录
- 身份、账号、路径与未变的Home保持不变，重复执行幂等

反例与故障路径：

- 恢复后Home属主被改、设备号复用导致模拟无效、重复执行

清理：

- 卸载并删除本次私有镜像目录

执行入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^TestRebindRestoredHomeOwnershipNative$' -v
```

有效性验证入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^TestRebindRestoredHomeOwnershipNative$' -v
```

## `FILEACCESS-T-035` 一次性VM内真实AD、当前samba_fs镜像、systemd hostd与Core限额服务的Home用量全链路

- 级别：`e2e`
- 覆盖需求：`FILEACCESS-R-031`、`FILEACCESS-R-032`、`FILEACCESS-R-033`、`FILEACCESS-R-035`、`FILEACCESS-R-036`、`FILEACCESS-R-037`、`FILEACCESS-R-038`
- 需求复核摘要：`sha256:e9728c410315b901fb0677284aa7b9c85ad5eacf7f7b3f2457a23ab3f940631a`
- 实现复核摘要：`sha256:c96b7c0469190a3665611de9bc1e7a568757987412162fb3f5c547bde9678448`
- Fixture：测试主机上的一次性Debian 13 QEMU虚拟机（用户态NAT只出站，仅回环SSH，无共享目录）；VM内独立Docker、按当前Dockerfile构建的samba_fs镜像、固定Samba AD镜像、loop Btrfs工作区、loop ext4工作区、内核SMB客户端与真实systemd hostd
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`filesystem`、`runtime`、`network`、`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：结论记在userdata计划§39.7
- 超时：`90m`
- 敏感数据：只使用新建测试域的固定合成账号与密码，不含生产凭据

前置条件：

- 驱动只接受用户家目录下新建的运行目录，核对基础镜像和输入摘要，同一时间只运行一台测试VM
- VM联网仅用于拉取构建镜像所需的基础镜像、apt包、Go依赖和buildx；不连接宿主Docker、windy环境或任何现有服务

执行步骤：

- 用当前源码构建samba_fs镜像，以其原始入口启动成员服务器并加入新建测试域
- 确认公共目录在初始化时建成子卷、Btrfs上加载vfs_btrfs，alice首次SMB登录写入后Home为子卷
- 登记工作区并安装systemd hostd，Core限额服务经真实任务队列先关闭再开启配额并等待统计
- 设16MiB上限后经SMB写入32MiB被拒绝，读回用量与上限，拒绝低于用量的新上限
- 按anas init的工作区创建流程分别在Btrfs和ext4上建工作区，读取安装提示
- 设置公共目录上限并经SMB写入公共目录
- 以alice的UID运行Module式容器经绑定目录写入超过上限
- 经内核SMB客户端把Home文件复制到公共目录，核对数据块共享与公共目录用量
- 关闭配额后写入不再受限，再开启后读取用量时上限自动写回
- 停止成员，逐个捕获嵌套子卷后修改文件，恢复并由Provider重新核定归属，重启成员后SMB读回恢复内容，Home与公共目录上限均生效
- 在ext4工作区启动第二个真实成员，SMB首登建Home，Core读取用量、设上限与开关

可观察断言：

- 成员服务器使用镜像原始入口；Home和公共目录都是子卷，Btrfs上加载vfs_btrfs
- 上限经Core与hostd写入并由内核在SMB写入时执行，低于用量的上限被拒绝
- 关闭即配额关闭且不再限制；重新开启后记录的上限自动生效
- Btrfs上安装提示需管理员开启用量限制，ext4上提示不提供用量限制
- Module写入超过上限返回Disk quota exceeded，已有文件不变
- Home到公共目录的服务器端复制数据块全部共享（exclusive=0），并计入公共目录用量
- 恢复后Home经SMB可读且内容回到备份时刻，Home与公共目录上限仍生效
- ext4上Home和公共目录是普通目录、不加载vfs_btrfs；Core报告不支持而非无限，拒绝设上限和开关

反例与故障路径：

- 超过上限的SMB写入、超过上限的Module写入、低于用量的上限、配额关闭时写入、恢复后修改的内容、非Btrfs上的上限与开关

清理：

- VM关机后删除磁盘、种子和密钥，保留运行目录中的日志与结果

执行入口：

```bash
go test ./internal/runner -count=1 -run '^TestHomeQuotaInstalledFullChain$' -v
```

有效性验证入口：

```bash
go test ./internal/runner -count=1 -run '^TestHomeQuotaInstalledFullChain$' -v
```

## `FILEACCESS-T-036` 一次性VM内真实安装的Core、hostd、LLNG登录与门户界面的用量上限和开关

- 级别：`e2e`
- 覆盖需求：`FILEACCESS-R-032`、`FILEACCESS-R-033`、`FILEACCESS-R-034`、`FILEACCESS-R-038`
- 需求复核摘要：`sha256:d8d637adec0d43e4e9b400b1a48a0789aebc14dfa7fc25df98883dcab074be90`
- 实现复核摘要：`sha256:000640413eb0fafa808fdc49d783d53534ceb82099d081382fbc83f550145c1b`
- Fixture：测试主机上的一次性Debian 13 QEMU虚拟机（用户态NAT只出站，仅回环SSH，无共享目录），第二块磁盘为Btrfs工作区；VM内用当前源码的发布包经install.sh安装anasd与hostd，部署traefik、lego内部CA、samba_dc、samba_fs、postgres、LLNG与门户，Debian Chromium加playwright-core
- 目标能力：`linux`、`docker`、`filesystem`、`process`、`network`、`browser`
- Oracle 来源：`ui`、`api`、`filesystem`、`runtime`、`network`、`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：结论记在userdata计划§39.9
- 超时：`30m`
- 敏感数据：只使用新建测试域的合成账号与VM内随机生成的密码，不含生产凭据；报告不写入密码

前置条件：

- anasd.yml登记工作区、runtime_file_access_root、host_actions与user-portal服务身份（userdata.limits.read/write），anasd处于full；hostd已安装anas-hostd --runtime-write-profile生成的drop-in
- 门户配置service_api_url、service_api_workspace与service_api_credentials_dir；AD中有admin（管理员）与新建的普通用户alice
- 私有夹具（0600，经PORTAL_QUOTA_FIXTURE传入）只在VM内保存门户地址、两个测试账号密码和宿主检查所需的samba_fs地址；宿主检查只运行固定操作
- 用量限制初始关闭，alice的Home与公共目录没有上限

执行步骤：

- 管理员与alice经LLNG真实登录门户，alice经SMB首登建Home
- 管理员在用户详情页看到“不可用”和开启说明、没有上限表单；直接提交上限被拒绝
- 在“用户”页开启用量限制，核对宿主配额已开启
- 给alice设0.2 GB上限，核对内核qgroup上限；经SMB写160 MiB成功，页面用量等于内核统计
- 设0.1 GB（低于已用量）被页面拒绝，内核与页面上限不变；再写300 MiB返回空间不足、已有文件不变
- 在“用户”页给公共目录设0.2 GB上限并核对内核
- alice在账户页看到本人上限与用量、没有表单；以alice身份调用管理接口全部403且没有改变任何状态
- 关闭用量限制：取消确认时保持开启；确认后宿主配额关闭，alice看到“不可用”，300 MiB写入不再受限
- 再次开启：Home与公共目录上限在页面和内核恢复，超限写入再次被拒绝
- 核对门户审计中本轮的上限与开关记录

可观察断言：

- 只有管理员看到并能使用上限表单和开关；普通用户写和读管理接口均为403，状态不变
- 配额关闭时显示“不可用”而不是“不限”，提交上限被拒绝（usage_limit_unsupported）
- 页面保存的上限就是内核qgroup上限；页面显示的用量与内核统计一致
- 低于已用量的上限在页面明确拒绝，内核与显示的上限不变
- 关闭就是宿主配额关闭；关闭后上限不再执行，重新开启后记录的上限自动恢复并再次执行
- 每次修改上限和开关都有意图与结果审计，拒绝记为refused
- 服务接口路由按固定资源userdata授权，不依赖路径中的应用名

反例与故障路径：

- 配额关闭时设上限、低于用量的上限、超过上限的SMB写入、普通用户写管理接口、普通用户读管理接口、取消关闭确认、关闭后写入

清理：

- VM关机后删除磁盘、种子和密钥，保留运行目录中的结果

执行入口：

```bash
node test-env/playwright/portal-usage-limits.mjs
go test ./internal/api/httpapi -count=1 -run '^TestServiceUserdataLimitRoutesAuthorizeTheUserdataResource$'
```

有效性验证入口：

```bash
go test ./internal/api/httpapi -count=1 -run '^TestServiceUserdataLimitRoutesAuthorizeTheUserdataResource$'
```
