> 本页由 Contract 根目录 README 生成，请勿直接编辑。

# file_access Contract

供 Module 声明普通用户文件用途并取得可信文件身份、目录准备结果与受管运行绑定的 `local_posix` 契约。

> 状态：`partial`。Samba FS 已登记个人目录 Provider，SMB 与 Consumer 共用按需准备核心；Core 的声明冻结、窄范围应用准备、UID/组/挂载投影和引擎启动前验证已有候选实现，Gopeed Hook 已消费新声明。共享目录、完整事件撤权、恢复、真实 AD/SMB/Compose 组合以及 Gopeed 宿主启动能力尚未整体验收；这不是生产发布完成声明。参见[技术说明](./file_access-technical.md)。

## 范围与身份

只承载不依赖应用数据库也可独立使用的用户文件。数据库、任务库、token、配置和 IPC 留在应用自己的受管位置。应用直接通过获准本地挂载进行 IO，不增加文件正文代理、人员副本或高频目录扫描。

接口 `local_posix`、版本 `1.0.0`，资源标识仍为 `consumer + resource_id`。Consumer 只声明稳定 actor、personal/shared scope、downloads/documents/media purpose、访问方式、服务、容器目标与 retain 策略。UID/GID/groups、宿主 source、命令和密码不属于申请字段。

## 操作与阶段

| 操作/结果 | 当前语义与限制 |
| --- | --- |
| `ensure` | Samba 对获准个人用途查询真实 AD/Winbind 身份，核验稳定 Home 归属与实际目录对象，幂等准备缺失目录 |
| `inspect` | 重新核验已有个人目录；不创建 Home、目录或锁文件 |
| `identity_resolved` | 身份观察，不含目录 Binding，也不是运行授权 |
| `prepared` | 个人目录及实际权限的观察；Context、spec digest、source、RO、device/inode、ACL profile/digest 均须核验 |
| `revoke` / `provider_revoked` | Provider 侧确认，不查询已删除账号、不删除文件；不能代替 Core 停止旧进程/撤除挂载的完成证明 |

Samba Provider 的固定操作通过现有成员服务 `compose_exec` 运行，复用真实 Winbind，不重复入域初始化。SMB 的 `ensure-smb-home` 校验同一连接的路径标签、Unix 身份与域，再调用同一 Home 核心；不接受任意根路径，不开通应用或创建用途目录。

## 声明与运行投影

Module 的 `runtime.file_access_file` 指向严格 JSON `anas.file-access-declaration/v1`，包含已登记实例、服务、IPC target 和 Resource intent，不包含 UID 或 source。它与旧 `private_files_file` 互斥；冻结部署使用 `anas.deployment/v5`，旧格式不能默默接受新授权。

Core 在 Provider 就绪后调用 ensure，生成每服务 `anas.file-access-runtime/v1`。一次性准备任务只收到平台推导的 `/state`、`/config`、`/ipc` 三个 bind 及已观察的目录对象身份；状态归引擎，配置 root 所有且精确授权引擎/控制面只读，IPC 使用对应两个 UID 的命名 ACL。只读 runtime receipt 与配置一起交付，不放入 userdata。

引擎经 `/file-access-guard` 启动。它核对实际四种 UID/GID、附加组、user namespace、无提权状态与能力集合，并核对已挂载目录的 device/inode、RO 和权限摘要。挂错对象、额外组、可写根或嵌套挂载均拒绝执行应用。只生成正确 Compose 或只存在 `prepared` 状态不构成通过。

## 失败与兼容边界

旧 Home 没有可信归属、改名/同名重建、域或 UID 映射变化、符号链接、目录替换和未知 ACL 都拒绝，不递归修改或自动认领。现有 SMB 数据没有自动导入方案，不能把该候选当作旧目录无感升级。

当前运行profile支持私人0700及受信Provider准备的root拥有2770共享基础目录，后者仍须准确ACL摘要、人员和只读挂载一致。共享四组合的限定运行结果见文件计划§32；任意Windows ACL、rootless/userns-remap、完整备份恢复及事件撤权仍须独立验收。正数硬配额没有可信后端时拒绝，不改成 0。Gopeed 仍有自己的宿主资源/启动验证依赖，不属于通用文件层的必需条件。

## 验证与文档

本机契约与定向回归以及新建纯内存 Linux ARM64 虚拟机中的真实目录、ACL、跨 UID、RO/RW mount、inode 替换和 guard 观察者边界已有结果。虚拟机不挂宿主目录、不带磁盘或网卡；这些结果不是实际 Samba 登录、Docker 镜像或完整 Gopeed 的通过证明。具体命令、基线、失败与未执行项见[统一计划](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/userdata-file-access.md)。

修改本目录源文件后由 `go run ./cmd/gen-contract-docs` 生成引用块与站点镜像，不手改生成文件。

<!-- generated:contract-reference:start -->
## 生成的 Contract 参考

> 本节由 `contract.yml`、schemas、Module manifests 与 `documentation.yml` 生成，请勿手工编辑。

- Version / 版本：`1.0.0`
- Status / 状态：`partial`（reviewed 2026-11-08）
- Interfaces / 接口：`local_posix`
- Resource identity / 资源标识：`consumer`, `resource_id`
- Resource schema / 资源 Schema：`schemas/resource.yml`

### Operations / 操作

| Operation | Required | Request schema | Result schema |
| --- | --- | --- | --- |
| `ensure` | `true` | `schemas/request.yml` | `schemas/observation-result.yml` |
| `inspect` | `true` | `schemas/request.yml` | `schemas/observation-result.yml` |
| `inspect_application` | `false` | `schemas/application-request.yml` | `schemas/application-result.yml` |
| `inspect_identity` | `false` | `schemas/request.yml` | `schemas/identity-result.yml` |
| `reconcile_home` | `false` | `schemas/request.yml` | `schemas/identity-result.yml` |
| `revoke` | `true` | `schemas/request.yml` | `schemas/revoke-result.yml` |

### Schemas / 字段

| Schema | Type | Required fields | All fields |
| --- | --- | --- | --- |
| `schemas/application-request.yml` | `object` | `schema`, `deployment`, `consumer`, `provider`, `anchor` | `anchor`, `consumer`, `deployment`, `provider`, `schema` |
| `schemas/application-result.yml` | `object` | `query`, `allowed` | `allowed`, `query` |
| `schemas/binding.yml` | `object` | `source`, `read_only`, `device`, `inode`, `acl_profile`, `acl_digest` | `acl_digest`, `acl_profile`, `device`, `inode`, `read_only`, `source` |
| `schemas/context.yml` | `object` | `deployment_id`, `consumer`, `resource_id`, `provider`, `binding_version` | `binding_version`, `consumer`, `deployment_id`, `provider`, `require_application_group`, `resource_id` |
| `schemas/identity-result.yml` | `object` | `api_version`, `stage`, `spec_digest`, `context`, `identity`, `mapping` | `api_version`, `context`, `home_label`, `identity`, `mapping`, `spec_digest`, `stage` |
| `schemas/identity.yml` | `object` | `anchor`, `authority`, `principal`, `uid`, `gid`, `groups` | `anchor`, `authority`, `gid`, `groups`, `principal`, `uid` |
| `schemas/mapping-observation.yml` | `object` | `uid_map`, `gid_map` | `gid_map`, `uid_map` |
| `schemas/observation-result.yml` | `object` | - | - |
| `schemas/prepared-result.yml` | `object` | `api_version`, `stage`, `spec_digest`, `context`, `identity`, `mapping`, `binding` | `api_version`, `binding`, `context`, `identity`, `mapping`, `spec_digest`, `stage` |
| `schemas/request.yml` | `object` | `api_version`, `context`, `spec` | `api_version`, `context`, `spec` |
| `schemas/resource.yml` | `object` | `actor`, `scope`, `purpose`, `access`, `service`, `target`, `deletion_policy` | `access`, `actor`, `deletion_policy`, `purpose`, `scope`, `service`, `target` |
| `schemas/revoke-result.yml` | `object` | `api_version`, `context`, `spec_digest`, `stage` | `api_version`, `context`, `spec_digest`, `stage` |

### 当前 Provider 与 Consumer

| Role | Module | Version constraint | Interface | Implementation |
| --- | --- | --- | --- | --- |
| provider | `samba_fs` | `1.0.0` | `local_posix` | `providers/file_access/provider.yml` |
| consumer | `gopeed` | `>=1.0.0 <2.0.0` | `local_posix` | - |
| consumer | `hermes` | `>=1.0.0 <2.0.0` | `local_posix` | - |
<!-- generated:contract-reference:end -->
