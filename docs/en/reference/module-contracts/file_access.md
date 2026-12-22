> This page is generated from the Contract root README. Do not edit it directly.

# file_access Contract

The `local_posix` contract declares ordinary user-file purposes and obtains verified file identity, directory observations and managed runtime bindings.

> Status: `partial`. Samba FS now registers a personal-directory Provider. SMB and Consumers share on-demand preparation. Core has candidate declaration freezing, narrow application preparation, UID/group/mount projection and pre-exec verification; Gopeed's Hook consumes the new declaration. Shared directories, complete event revocation, recovery, the real AD/SMB/Compose combination and Gopeed host enforcement are not fully accepted. This is not a production-release claim. See the [technical guide](./file_access-technical.md).

## Scope and identity

Only independently usable ordinary user files belong here. Databases, tasks, tokens, configuration and IPC keep their application-managed locations. Applications perform IO directly through authorized local mounts; no file-body proxy, personnel replica or frequent directory scan is added.

The interface is `local_posix`, version `1.0.0`, with `consumer + resource_id` identity. Consumers declare a stable actor, personal/shared scope, downloads/documents/media purpose, access, service, container target and retain policy. Numeric identities, host sources, commands and passwords are not request fields.

## Operations and stages

| Operation/result | Current meaning and limit |
| --- | --- |
| `ensure` | Samba resolves actual AD/Winbind identity, checks stable Home ownership and directory objects, and prepares missing personal-purpose directories idempotently |
| `inspect` | Rechecks existing personal directories without creating Homes, directories or lock files |
| `identity_resolved` | Identity observation without a directory Binding; not runtime authorization |
| `prepared` | Directory and permission observation, bound to Context, spec digest, source, RO, device/inode and permission profile/digest |
| `revoke` / `provider_revoked` | Provider acknowledgement without querying a deleted account or deleting files; not evidence that Core withdrew old processes/mounts |

Fixed Samba operations use `compose_exec` in the existing member service, preserving its actual Winbind context without repeating domain initialization. The SMB `ensure-smb-home` adapter compares the connection's path label, Unix identity and domain before the same Home core; it accepts no arbitrary root and enrolls no application.

## Declarations and runtime projection

A Module's `runtime.file_access_file` names strict `anas.file-access-declaration/v1` JSON: registered instances, services, IPC targets and Resource intents, without UIDs or sources. It is mutually exclusive with `private_files_file`. Frozen deployments use `anas.deployment/v5`; old formats cannot silently accept this authority.

After Provider readiness, Core calls ensure and produces per-service `anas.file-access-runtime/v1`. A one-shot task receives only platform-derived `/state`, `/config` and `/ipc` binds plus observed directory identities. State belongs to the engine; root-owned configuration grants exact engine/controller read access; IPC uses named ACLs for the two identities. Runtime receipts and configuration remain outside userdata.

The engine starts through `/file-access-guard`. It verifies actual real/effective/saved/filesystem UIDs/GIDs, supplementary groups, namespace mapping, no-new-privileges and capabilities, then checks the mounted object's device/inode, RO state and permission digest. Wrong objects, extra groups, writable roots or nested mounts prevent payload execution. Correct Compose text or a `prepared` record alone is insufficient.

## Failure and compatibility limits

Unclaimed old Homes, renamed/recreated identities, changed domains or ID mappings, symlinks, replaced objects and unknown ACLs fail closed without recursive repair or automatic adoption. Existing SMB directories have no automatic import workflow; this candidate is not an invisible upgrade for old data.

Runtime profiles cover private 0700 directories and trusted-Provider-prepared root-owned 2770 shared basic directories, still requiring exact ACL digests, identities and RO mounts. Shared plan section 32 records the bounded four-mode results; arbitrary Windows ACLs, rootless/remapped runtimes, complete backup/recovery and event revocation require independent acceptance. Requested positive hard quotas fail without a verified backend and never silently become zero. Gopeed has independent host-resource/start proofs; those are not prerequisites for all file-access consumers.

## Verification and documentation

Local contract/focused regressions and a new RAM-only Linux ARM64 VM cover real directories, ACLs, distinct UIDs, RO/RW mounts, object replacement and the guard observer boundary. The VM has no host directory shares, disks or NICs. These results are not real Samba login, Docker image or complete Gopeed acceptance. Commands, baselines, failures and unexecuted criteria are in the [shared plan](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/userdata-file-access.md).

Edit these sources and run `go run ./cmd/gen-contract-docs` to generate reference blocks/site mirrors; do not edit generated files.

<!-- generated:contract-reference:start -->
## Generated contract reference

> Generated from `contract.yml`, schemas, Module manifests, and `documentation.yml`; do not edit this block manually.

- Version / 版本：`1.0.0`
- Status / 状态：`partial`（reviewed 2026-11-08）
- Interfaces / 接口：`local_posix`
- Resource identity / 资源标识：`consumer`, `resource_id`
- Resource schema / 资源 Schema：`schemas/resource.yml`

### Operations

| Operation | Required | Request schema | Result schema |
| --- | --- | --- | --- |
| `ensure` | `true` | `schemas/request.yml` | `schemas/observation-result.yml` |
| `inspect` | `true` | `schemas/request.yml` | `schemas/observation-result.yml` |
| `inspect_application` | `false` | `schemas/application-request.yml` | `schemas/application-result.yml` |
| `inspect_identity` | `false` | `schemas/request.yml` | `schemas/identity-result.yml` |
| `reconcile_home` | `false` | `schemas/request.yml` | `schemas/identity-result.yml` |
| `revoke` | `true` | `schemas/request.yml` | `schemas/revoke-result.yml` |

### Schemas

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

### Current providers and consumers

| Role | Module | Version constraint | Interface | Implementation |
| --- | --- | --- | --- | --- |
| provider | `samba_fs` | `1.0.0` | `local_posix` | `providers/file_access/provider.yml` |
| consumer | `gopeed` | `>=1.0.0 <2.0.0` | `local_posix` | - |
| consumer | `hermes` | `>=1.0.0 <2.0.0` | `local_posix` | - |
<!-- generated:contract-reference:end -->
