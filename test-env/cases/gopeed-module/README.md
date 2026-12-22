<!-- Generated from cases.yml by cmd/gen-test-case-docs. DO NOT EDIT. -->

# Gopeed 配置、受管准入与多用户隔离子集

> 需求来源：[`gopeed-module.md`](../../../modules/gopeed/dev-docs/requirements/gopeed-module.md)
>
> 实施计划：[`gopeed-module.md`](../../../modules/gopeed/dev-docs/plans/gopeed-module.md)
> 本文由同目录 `cases.yml` 生成；修改用例后运行 `go run ./cmd/gen-test-case-docs`。

## 覆盖总览

| 用例 ID | 级别 | 需求 ID | 实现 |
| --- | --- | --- | --- |
| `GPD-T-001` | unit | `GPD-R-031`、`GPD-R-045` | modules/gopeed/config/config.go<br>modules/gopeed/config/json.go<br>modules/gopeed/config/config_test.go<br>modules/gopeed/cmd/gopeed-config/main.go<br>modules/gopeed/cmd/gopeed-config/main_test.go |
| `GPD-T-002` | contract | `GPD-R-020`、`GPD-R-059` | internal/runner/managed_admission_test.go<br>internal/runner/managed_instances_test.go<br>internal/runtimelimits/network_test.go |
| `GPD-T-003` | e2e | `GPD-R-020` | internal/runner/gopeed_admission_docker_linux_test.go<br>test-env/fixtures/file-access-install/admission-init/main.go<br>test-env/fixtures/file-access-install/run_vm.py<br>test-env/fixtures/file-access-install/guest-bootstrap.sh<br>test-env/fixtures/file-access-install/guest-init.sh |
| `GPD-T-004` | e2e | `GPD-R-020` | internal/runner/gopeed_systemd_linux_test.go<br>internal/runner/gopeed_admission_docker_linux_test.go<br>test-env/fixtures/file-access-install/native-systemd-guest.sh |
| `GPD-T-005` | contract | `GPD-R-020` | modules/gopeed/auth/gateway_lifecycle_test.go<br>internal/userinstance/control/lifecycle_test.go<br>internal/userinstance/control/external_generation_test.go |
| `GPD-T-006` | contract | `GPD-R-020` | internal/consoleconfig/runtime_service_api_test.go<br>internal/runner/managed_workspace_linux_test.go<br>modules/gopeed/service/diagnostic_test.go |
| `GPD-T-007` | e2e | `GPD-R-020` | internal/runner/gopeed_http_linux_test.go<br>internal/runner/gopeed_admission_docker_linux_test.go<br>test-env/fixtures/file-access-install/native-http-guest.sh |
| `GPD-T-008` | e2e | `GPD-R-004`、`GPD-R-006`、`GPD-R-008`、`GPD-R-009`、`GPD-R-013`、`GPD-R-014`、`GPD-R-015`、`GPD-R-016`、`GPD-R-018`、`GPD-R-020`、`GPD-R-027`、`GPD-R-028`、`GPD-R-042`、`GPD-R-043`、`GPD-R-050`、`GPD-R-051`、`GPD-R-054` | internal/runner/gopeed_multi_http_linux_test.go<br>internal/runner/gopeed_pressure_linux_test.go<br>internal/runner/gopeed_capacity_linux_test.go<br>internal/runner/gopeed_bt_source_test.go<br>internal/runner/gopeed_http_linux_test.go<br>internal/runner/gopeed_admission_docker_linux_test.go<br>internal/runner/file_access_docker_linux_test.go<br>test-env/fixtures/file-access-install/native-multi-guest.sh |
| `GPD-T-009` | contract | `GPD-R-051` | modules/gopeed/auth/gateway_lifecycle_test.go |
| `GPD-T-010` | e2e | `GPD-R-004`、`GPD-R-006`、`GPD-R-007`、`GPD-R-011`、`GPD-R-020`、`GPD-R-054` | internal/runner/gopeed_llng_ui_linux_test.go<br>internal/runner/gopeed_http_linux_test.go<br>internal/runner/gopeed_admission_docker_linux_test.go<br>test-env/playwright/gopeed-llng-official-ui.mjs<br>test-env/fixtures/file-access-install/native-llng-ui-guest.sh<br>modules/gopeed/gateway/shell_test.go<br>modules/gopeed/auth/server_test.go<br>modules/gopeed/auth/status_test.go |
| `GPD-T-011` | e2e | `GPD-R-004`、`GPD-R-009`、`GPD-R-021`、`GPD-R-022`、`GPD-R-025` | internal/runner/gopeed_ad_llng_linux_test.go<br>internal/runner/gopeed_llng_ui_linux_test.go<br>internal/runner/gopeed_http_linux_test.go<br>internal/runner/gopeed_admission_docker_linux_test.go<br>test-env/playwright/gopeed-llng-official-ui.mjs<br>test-env/fixtures/file-access-install/native-ad-llng-ui-guest.sh<br>test-env/fixtures/file-access-install/gopeed-ad-directory.sh<br>test-env/fixtures/file-access-install/gopeed-ad-configure.py<br>test-env/fixtures/file-access-install/gopeed-ad-audit.py<br>test-env/fixtures/file-access-install/gopeed-ad-change.py |
| `GPD-T-012` | e2e | `GPD-R-009`、`GPD-R-010`、`GPD-R-013`、`GPD-R-025`、`GPD-R-054` | internal/runner/gopeed_ad_recovery_linux_test.go<br>internal/runner/gopeed_ad_recovery_state_test.go<br>internal/runner/gopeed_ad_llng_linux_test.go<br>internal/runner/gopeed_llng_ui_linux_test.go<br>internal/runner/gopeed_http_linux_test.go<br>internal/runner/gopeed_admission_docker_linux_test.go<br>test-env/fixtures/file-access-install/gopeed-ad-change.py<br>test-env/fixtures/file-access-install/native-ad-llng-ui-guest.sh<br>test-env/playwright/gopeed-llng-official-ui.mjs<br>test-env/playwright/gopeed-ad-recovery.mjs |
| `GPD-T-013` | contract | `GPD-R-009` | modules/gopeed/auth/delayed_policy_test.go<br>modules/gopeed/auth/server_test.go |
| `GPD-T-014` | contract | `GPD-R-009`、`GPD-R-010`、`GPD-R-013` | modules/gopeed/auth/recovery_test.go<br>modules/gopeed/auth/server_test.go |
| `GPD-T-015` | e2e | `GPD-R-009`、`GPD-R-010`、`GPD-R-013`、`GPD-R-017`、`GPD-R-021`、`GPD-R-022`、`GPD-R-025`、`GPD-R-054` | internal/runner/gopeed_partial_source_linux_test.go<br>internal/runner/gopeed_ad_recovery_linux_test.go<br>internal/runner/gopeed_admission_docker_linux_test.go<br>internal/runner/gopeed_llng_ui_linux_test.go<br>test-env/playwright/gopeed-ad-recovery.mjs<br>test-env/playwright/gopeed-llng-official-ui.mjs |
| `GPD-T-016` | e2e | `GPD-R-002`、`GPD-R-017`、`GPD-R-023`、`GPD-R-025`、`GPD-R-054` | modules/gopeed/engine/patches/bt-permissions-test.go.in<br>internal/runner/gopeed_bt_source_test.go<br>internal/runner/gopeed_bt_recovery_linux_test.go<br>internal/runner/gopeed_admission_docker_linux_test.go<br>internal/runner/gopeed_llng_ui_linux_test.go<br>internal/runner/gopeed_ad_recovery_linux_test.go<br>test-env/fixtures/file-access-install/native-ad-llng-ui-guest.sh<br>test-env/playwright/gopeed-llng-official-ui.mjs<br>test-env/playwright/gopeed-ad-recovery.mjs |
| `GPD-T-017` | e2e | `GPD-R-002`、`GPD-R-007`、`GPD-R-015`、`GPD-R-016`、`GPD-R-017`、`GPD-R-025`、`GPD-R-054` | modules/gopeed/engine/patches/completed-seed-stop_test.go.in<br>internal/runner/gopeed_bt_seed_peer_test.go<br>internal/runner/gopeed_bt_seeding_linux_test.go<br>internal/runner/gopeed_capacity_linux_test.go<br>internal/runner/gopeed_bt_source_test.go<br>internal/runner/gopeed_bt_recovery_linux_test.go<br>internal/runner/gopeed_admission_docker_linux_test.go<br>internal/runner/gopeed_http_linux_test.go<br>internal/runner/gopeed_llng_ui_linux_test.go<br>test-env/fixtures/file-access-install/native-ad-llng-ui-guest.sh<br>test-env/playwright/gopeed-llng-official-ui.mjs<br>test-env/playwright/gopeed-bt-seeding.mjs |
| `GPD-T-018` | e2e | `GPD-R-015`、`GPD-R-017`、`GPD-R-025`、`GPD-R-054` | internal/runner/gopeed_seed_persistence_linux_test.go<br>internal/runner/gopeed_bt_seed_peer_test.go<br>internal/runner/gopeed_bt_source_test.go<br>test-env/fixtures/file-access-install/native-seed-persistence-guest.sh |
| `GPD-T-019` | e2e | `GPD-R-006`、`GPD-R-010`、`GPD-R-011`、`GPD-R-015`、`GPD-R-016`、`GPD-R-017`、`GPD-R-025`、`GPD-R-054` | modules/gopeed/engine/client/seeding_test.go<br>modules/gopeed/auth/seeding_gateway_test.go<br>modules/gopeed/auth/server_test.go<br>modules/gopeed/auth/gateway_lifecycle_test.go<br>modules/gopeed/hook/main_test.go<br>modules/gopeed/engine/patches/seeding-config_test.go.in<br>internal/runner/gopeed_admission_docker_linux_test.go<br>internal/runner/gopeed_bt_seeding_linux_test.go<br>internal/runner/gopeed_capacity_linux_test.go<br>test-env/playwright/gopeed-llng-official-ui.mjs<br>test-env/playwright/gopeed-bt-seeding.mjs |
| `GPD-T-020` | e2e | `GPD-R-015`、`GPD-R-016`、`GPD-R-017`、`GPD-R-025`、`GPD-R-054` | internal/runtimeguard/shutdown_test.go<br>internal/runner/gopeed_bt_ratio_test.go<br>internal/runner/gopeed_bt_ratio_linux_test.go<br>internal/runner/gopeed_bt_seeding_linux_test.go<br>internal/runner/gopeed_capacity_linux_test.go<br>internal/runner/gopeed_bt_seed_peer_test.go<br>internal/runner/gopeed_bt_source_test.go<br>test-env/playwright/gopeed-bt-seeding.mjs |
| `GPD-T-021` | 已废弃 | — |  |
| `GPD-T-022` | contract | `GPD-R-002`、`GPD-R-015`、`GPD-R-017`、`GPD-R-025` | modules/gopeed/engine/patches/verified-completion_test.go.in<br>test-env/fixtures/file-access-install/verify-gopeed-completion.py |
| `GPD-T-023` | 已废弃 | — |  |
| `GPD-T-024` | 已废弃 | — |  |
| `GPD-T-025` | e2e | `GPD-R-025`、`GPD-R-048`、`GPD-R-054` | internal/runner/managed_apply_test.go<br>internal/runner/gopeed_apply_preflight_linux_test.go<br>internal/api/httpapi/deployment_managed_plan_test.go |
| `GPD-T-026` | e2e | `GPD-R-025`、`GPD-R-048`、`GPD-R-054` | internal/hostaction/runtime_sealed_linux_test.go<br>internal/hostaction/runtime_deployment_identity_test.go<br>internal/runner/gopeed_apply_publish_linux_test.go<br>internal/runner/file_access_verification_test.go |
| `GPD-T-027` | e2e | `GPD-R-020`、`GPD-R-021`、`GPD-R-025`、`GPD-R-048`、`GPD-R-054` | internal/runner/gopeed_formal_hook_test.go<br>internal/runner/gopeed_formal_publish_linux_test.go |
| `GPD-T-028` | e2e | `GPD-R-025`、`GPD-R-031`、`GPD-R-032`、`GPD-R-048`、`GPD-R-054` | internal/deployment/managed_selective_test.go<br>internal/runner/managed_selective_test.go<br>internal/runner/gopeed_selective_linux_test.go<br>internal/runner/gopeed_power_linux_test.go<br>internal/runner/gopeed_apply_publish_linux_test.go<br>internal/runner/gopeed_admission_docker_linux_test.go<br>internal/runner/gopeed_formal_publish_linux_test.go<br>test-env/fixtures/file-access-install/gopeed-power-barrier.sh<br>test-env/fixtures/file-access-install/gopeed-power-reboot.sh<br>internal/hostaction/runtime_selective_linux_test.go<br>internal/runtimelimits/isolation_stability_test.go<br>modules/gopeed/hook/selective_test.go<br>test-env/fixtures/file-access-install/native-ad-llng-ui-guest.sh |
| `GPD-T-029` | e2e | `GPD-R-004`、`GPD-R-006`、`GPD-R-007`、`GPD-R-008`、`GPD-R-010`、`GPD-R-011`、`GPD-R-013`、`GPD-R-021`、`GPD-R-048`、`GPD-R-049`、`GPD-R-054` | internal/runner/gopeed_origin_linux_test.go<br>test-env/playwright/gopeed-published-origin.mjs<br>internal/userinstance/control/external_generation_test.go |
| `GPD-T-030` | e2e | `GPD-R-002`、`GPD-R-052`、`GPD-R-053`、`GPD-R-054` | modules/gopeed/service/release_build_test.go<br>test-env/fixtures/file-access-install/native-gopeed-release-guest.sh<br>test-env/fixtures/file-access-install/verify-gopeed-release.py<br>test-env/fixtures/file-access-install/release-build-dns.py<br>test-env/fixtures/file-access-install/release_build_dns_test.py<br>test-env/fixtures/file-access-install/verify-release-proxy.py<br>test-env/fixtures/file-access-install/verify-release-engine.py<br>test-env/fixtures/file-access-install/native-gopeed-release-check-guest.sh |
| `GPD-T-031` | e2e | `GPD-R-004`、`GPD-R-053`、`GPD-R-054` | test-env/fixtures/file-access-install/native-gopeed-identity-release-guest.sh<br>test-env/fixtures/file-access-install/verify-release-identity.py<br>test-env/fixtures/file-access-install/release_identity_fixture_test.py |
| `GPD-T-032` | e2e | `GPD-R-004`、`GPD-R-006`、`GPD-R-007`、`GPD-R-008`、`GPD-R-010`、`GPD-R-011`、`GPD-R-013`、`GPD-R-021`、`GPD-R-048`、`GPD-R-049`、`GPD-R-053`、`GPD-R-054` | internal/runner/gopeed_release_stack_linux_test.go<br>internal/runner/gopeed_reboot_linux_test.go<br>internal/runner/gopeed_apply_publish_linux_test.go<br>test-env/fixtures/file-access-install/gopeed-guest-boot.sh<br>test-env/fixtures/file-access-install/gopeed_boot_owner.py<br>modules/gopeed/hook/provider_contract_test.go<br>test-env/fixtures/file-access-install/load-release-stack.py<br>test-env/playwright/gopeed-published-origin.mjs<br>test-env/playwright/gopeed-owner-instances.mjs |
| `GPD-T-033` | e2e | `GPD-R-021`、`GPD-R-022`、`GPD-R-023`、`GPD-R-054` | modules/samba_fs/fileaccess/gopeed_shared_installed_linux_test.go<br>modules/samba_fs/fileaccess/shared_installed_linux_test.go<br>test-env/fixtures/file-access-install/native-gopeed-shared-guest.sh |
| `GPD-T-034` | e2e | `GPD-R-021`、`GPD-R-022`、`GPD-R-023`、`GPD-R-044`、`GPD-R-054` | modules/gopeed/config/targets_test.go<br>modules/gopeed/hook/shared_targets_test.go<br>modules/gopeed/gateway/targets_test.go<br>modules/gopeed/gateway/file_bindings_test.go<br>modules/gopeed/auth/shared_targets_gateway_test.go<br>modules/samba_fs/fileaccess/gopeed_hook_shared_linux_test.go<br>internal/runtimeguard/native_linux_test.go<br>test-env/fixtures/file-access-install/native-gopeed-public-integration-guest.sh |
| `GPD-T-035` | e2e | `GPD-R-002`、`GPD-R-021`、`GPD-R-022`、`GPD-R-023`、`GPD-R-054` | modules/samba_fs/fileaccess/gopeed_shared_bt_linux_test.go<br>modules/gopeed/engine/patches/private-creation_test.go.in<br>modules/gopeed/engine/patches/bt-permissions-test.go.in<br>test-env/fixtures/file-access-install/native-gopeed-public-integration-guest.sh |
| `GPD-T-036` | e2e | `GPD-R-004`、`GPD-R-006`、`GPD-R-007`、`GPD-R-008`、`GPD-R-010`、`GPD-R-011`、`GPD-R-013`、`GPD-R-021`、`GPD-R-022`、`GPD-R-023`、`GPD-R-048`、`GPD-R-054` | internal/runner/gopeed_public_core_linux_test.go<br>internal/runner/gopeed_public_journal_test.go<br>internal/runner/gopeed_release_stack_linux_test.go<br>test-env/fixtures/file-access-install/prepare-public-runtime-image.py<br>test-env/playwright/gopeed-published-origin.mjs |
| `GPD-T-037` | e2e | `GPD-R-002`、`GPD-R-004`、`GPD-R-005`、`GPD-R-006`、`GPD-R-007`、`GPD-R-008`、`GPD-R-009`、`GPD-R-010`、`GPD-R-011`、`GPD-R-012`、`GPD-R-019`、`GPD-R-021`、`GPD-R-022`、`GPD-R-023`、`GPD-R-024`、`GPD-R-025`、`GPD-R-026`、`GPD-R-042`、`GPD-R-046`、`GPD-R-047`、`GPD-R-048`、`GPD-R-053`、`GPD-R-054`、`GPD-R-055`、`GPD-R-056`、`GPD-R-057`、`GPD-R-058` | modules/gopeed/service/release_build_test.go<br>internal/runner/hermes_release_linux_test.go<br>internal/runner/gopeed_reboot_linux_test.go<br>test-env/playwright/hermes-instance.mjs<br>test-env/fixtures/file-access-install/gopeed-ad-change.py<br>test-env/fixtures/file-access-install/gopeed-ad-directory.sh<br>test-env/fixtures/file-access-install/gopeed-guest-boot.sh<br>test-env/fixtures/file-access-install/gopeed_boot_owner.py<br>internal/runner/gopeed_home_usage_linux_test.go<br>internal/runner/gopeed_public_core_linux_test.go<br>internal/runner/gopeed_apply_publish_linux_test.go<br>internal/runner/gopeed_release_stack_linux_test.go<br>internal/runner/gopeed_https_linux_test.go<br>internal/runner/gopeed_removal_linux_test.go<br>internal/runner/gopeed_admission_docker_linux_test.go<br>internal/runner/gopeed_formal_publish_linux_test.go<br>test-env/fixtures/file-access-install/verify-public-release-image.py<br>test-env/fixtures/file-access-install/native-ad-llng-ui-guest.sh<br>test-env/playwright/gopeed-published-origin.mjs<br>modules/samba_fs/fileaccess/gopeed_shared_installed_linux_test.go<br>test-env/fixtures/file-access-install/native-gopeed-public-integration-guest.sh |
| `GPD-T-038` | e2e | `GPD-R-002`、`GPD-R-017`、`GPD-R-021`、`GPD-R-023`、`GPD-R-054` | modules/samba_fs/fileaccess/shared_installed_linux_test.go<br>modules/samba_fs/fileaccess/gopeed_shared_bt_resume_linux_test.go<br>modules/samba_fs/fileaccess/gopeed_shared_bt_linux_test.go<br>modules/samba_fs/fileaccess/gopeed_shared_installed_linux_test.go<br>test-env/fixtures/file-access-install/native-gopeed-public-bt-resume-guest.sh |
| `GPD-T-039` | e2e | `GPD-R-036` | internal/runner/gopeed_release_stack_linux_test.go<br>test-env/fixtures/file-access-install/native-ad-llng-ui-guest.sh<br>test-env/playwright/gopeed-published-origin.mjs |
| `GPD-T-040` | e2e | `GPD-R-033`、`GPD-R-034`、`GPD-R-035`、`GPD-R-037` | internal/runner/gopeed_bt_source_test.go<br>internal/runner/gopeed_apply_publish_linux_test.go<br>internal/runner/gopeed_formal_publish_linux_test.go<br>internal/runner/gopeed_admission_docker_linux_test.go<br>internal/runner/gopeed_http_linux_test.go<br>internal/runner/gopeed_release_stack_linux_test.go<br>test-env/fixtures/file-access-install/native-ad-llng-ui-guest.sh |

## `GPD-T-001` Module 自有配置、明确容量与默认覆盖语义

- 级别：`unit`
- 覆盖需求：`GPD-R-031`、`GPD-R-045`
- 需求复核摘要：`sha256:da83f7dab7126c8d0708446546e60985eab5bd92f3ef8a3d57232e134c759137`
- 实现复核摘要：`sha256:22317608347f356015c9238fc1b3146dd66958bfc7556a8b2b9eede0aa7a8295`
- Fixture：modules/gopeed/testdata/config.json；本机纯 Go，无 Docker/网络/宿主写入
- 目标能力：`go`
- Oracle 来源：`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：测试使用独立的输入变异表和固定预期值；非法类型、字段省略和重复字段均经真实解码器返回拒绝，不以 mock 复制判断。该用例不验证 manifest/Hook/Web 接线，也不表示 GPD-R-029 已整体验收。
- 超时：`2m`
- 敏感数据：仅测试用 UUID 和合成配置；无真实目录账号、服务 token 或文件路径。

前置条件：

- 仓库 Go toolchain 可用；不需要运行或配置 ANAS 服务

执行步骤：

- 解码完整 Module 配置，按 anchor 查询默认策略和用户覆盖
- 删除每个必填总量及默认策略字段，逐项验证拒绝
- 构造显式零、未知/重复/大小写字段、null、非法单位和数值范围反例
- 经 CLI 同一解码器验证成功及失败输入，检查机器输出和诊断不反射用户配置

可观察断言：

- 未指定覆盖继承默认，显式 0 只在带宽和文件额度字段表示该层不限
- 已禁用用户仍计入开通数，重复 anchor 拒绝；配置记录改名不改变 anchor 的有效策略
- 所有容量字段均显式存在，零 CPU/内存/PID/任务数、负数和整数/时长转换溢出拒绝
- 单一解码器由 Module 包拥有并供 CLI 使用，未将 Gopeed 参数规则加入 Core
- 非法输入返回固定错误类别，CLI 失败 stdout 为空且诊断无原始字段值

反例与故障路径：

- 各层重复/未知字段、大小写别名和 null 不得被 encoding/json 宽松解码接受
- 缺少字段不能隐式退化为 0 无限容量或静默跳过用户
- 非法输入中的 secret-marker 不得出现在诊断中

清理：

- 测试只使用内存输入与临时缓冲；Go 测试进程退出后释放，不清理任何宿主或业务资源。

执行入口：

```bash
go test ./modules/gopeed/config ./modules/gopeed/cmd/gopeed-config -count=1
```

有效性验证入口：

```bash
go test ./modules/gopeed/config -run 'TestAllCapacityChoicesMustBeExplicit|TestRejectAmbiguousOrUnsafeJSON|TestRejectInvalidPolicyAndCapacity' -count=1
```

## `GPD-T-002` 当前文件声明下的准确容器失败停机及仅隔离的网络程序

- 级别：`contract`
- 覆盖需求：`GPD-R-020`、`GPD-R-059`
- 需求复核摘要：`sha256:9ba058186581c48f2582384efe357054568096cc22f3847065f1e02b33a27bdd`
- 实现复核摘要：`sha256:d25d6b975d5fef13909d2e47d143ca87188f511e393de5826469123ed5fb3ce1`
- Fixture：临时冻结部署/当前file_access Provider观察、记录命令的假Docker、实际Go模板与纯网络程序生成
- 目标能力：`go`、`filesystem`、`process`
- Oracle 来源：`return-value`、`error-contract`、`filesystem`
- 有效性证明：`fault-injection`
- 有效性证据：生产模板以missingkey=error真实执行；独立假工具记录准确命令与固定观测，不依据被测函数生成预期。安装测试另复现Health字段错误和tc burst out of range后才修改代码，未放宽速率或身份条件
- 超时：`3m`
- 敏感数据：固定测试主体与错误哨兵，不含真实用户或服务secret

前置条件：

- 普通非root开发测试，不连接Docker或执行宿主网络命令；真实运行由GPD-T-003另行验证
- 使用当前v5文件声明，不以旧private或工作区引擎身份替代

执行步骤：

- 在Docker模板缺少Health及具备明确健康状态时，核对同一ID/标签/状态可被准确读取
- 模拟启动返回不明、放行失败、放行后grant失效和最终审计失败
- 检查原始容器ID的stop和实际退出读回，分别注入仍运行/错ID/坏JSON/命令失败
- 生成已连接veth的网络程序，只含clsact与按前缀丢弃的flower规则；停止实例无命令；非法范围、物理网卡、重复接口或前缀拒绝

可观察断言：

- Health缺失仅表示none，不丢失ID/项目/工作区/配置hash/generation校验
- 启动尝试后的任一失败均停止写前确认的原始容器ID，不依赖可变Compose名称或重新认领其他容器
- stop返回0不足以确认停机，实际同ID必须PID为0且处于created或exited；未确认返回outcome_unknown且不发布ready结果
- 失败补偿不创建/重建/删除实例，不泄露原始审计错误；正常路径和inspect范围不变
- 网络程序不含HTB、IFB、matchall或mirred重定向，宿主不再保留下载限速；只对已连接veth下发隔离丢弃规则

反例与故障路径：

- 启动命令已产生副作用但返回错误、guard失败、最终授权失效及最终审计失败
- 假stop成功但进程仍运行、不同容器ID、无效JSON、stop或inspect失败
- 缺少Health字段的已复现错误输入；物理网卡名、重复接口、重复实例和非规范前缀

清理：

- 仅清除本次临时文件/假工具与进程，恢复环境；不操作宿主Docker/网络/业务文件

执行入口：

```bash
go test ./internal/runner ./internal/runtimelimits -count=1 -run '^Test(Managed|Program|StoppedInstances|NetworkRejects)'
```

有效性验证入口：

```bash
go test ./internal/runner ./internal/runtimelimits -count=1 -run '^Test(Managed|Program|StoppedInstances|NetworkRejects)'
```

## `GPD-T-003` Core到实际hostd及下载器的受限启动链路e2e子集

- 级别：`e2e`
- 覆盖需求：`GPD-R-020`
- 需求复核摘要：`sha256:f3b4b1a68955b86560aebe1fa18508c18e735dff957539fbcfde32a734e2474f`
- 实现复核摘要：`sha256:38bb36f947da6c8c2438ad63939797da6a89998d9ac04b10c78aedb836abdf2f`
- Fixture：新建无网卡/宿主共享ARM64 VM，合成人员加真实目录准备，非root Core与任务journal、实际激活hostd、Docker、内核网络隔离和固定Gopeed API引擎
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`api`、`runtime`、`filesystem`、`error-contract`、`return-value`
- 有效性证明：`fault-injection`
- 有效性证据：新建VM运行当前非root Core、正式任务服务和真实hostd二进制，实际网络后端查验后启动固定Gopeed下载151552字节，两代任务一致。晚期失败检查先确认ready次数增加，再核对引擎退出及旁观服务generation，未使用假hostd结果
- 超时：`8m`
- 敏感数据：合成人员及固定测试API token，仅临时VM的专用hostd登记；失败日志只固定阶段，不回显请求/路径/凭据

前置条件：

- 必须显式 --gopeed-admission 与校验过的 --gopeed-binary，验证内核marker/PID1/独立Docker data-root；普通go test缺少条件为skip，不计运行通过
- 测试PID1只模拟Accept=yes连接fd交付，真实hostd仍校验内核凭据、root登记和版本；不代表正式systemd sandbox安装通过
- 合成人员与实际DirectoryPreparer，不代表本用例使用真实AD或OIDC；固定API构建无正式Flutter UI，不验证完整带宽稳态吞吐、BT、内存预算或正数硬限能力

执行步骤：

- 非root Core冻结当前文件/限制声明，实际准备state/config/IPC并创建停止实例；经既有journal/lease建立实际HostActionService
- 验证可写部署清单被拒绝，恢复只读清单并经管理员受限动作检查工具后由真实hostd核对绑定/进程/veth/内核限制并放行
- 完成实际HTTP下载、停止重启和同任务/文件保留，运行时拒绝旧代次的准备请求，当前代次检查成功且原就绪证明仍有效
- 注入低空间策略和不支持正数配额，检查未启动且generation不变
- 在真实hostd已返回ready后分别注入grant撤销和最终审计失败，确认原实例退出与结果不ready

可观察断言：

- 本用例不直接调用root guard release，必须经过实际非root客户端、任务队列和受认证的hostd后端
- 清单可写、空间不足或不支持硬限时不允许启动；运行中只接受当前代次，网络隔离与写入保护仍有效
- 下载文件内容匹配独立源，UID/GID为20001/20000且0600，控制面为1000，重启保留同一任务与文件
- 失败断言发生在实际ready之后，不以更早失败冒充审计/grant撤销；最终进程退出，不返回可用路由
- Provider/controller/HTTP源三旁观服务的ID和StartedAt前后相同且仍运行，补偿只作用原登记引擎
- VM结束和PASS分别判定，失败/跳过不被poweroff成功掩盖；现有物理宿主Docker和业务网络不参与测试

反例与故障路径：

- 清单可写、运行中使用过期代次准备、超出实际空间的低水位、不受支持的正数目录配额
- hostd成功放行后撤销grant及最终Record失败，检查真实退出和保留文件
- 错UID/额外组/配置RW等原有安装反例在同次驱动独立执行，不以其替代本用例

清理：

- 只停止本次准确项目的容器/网络，任务owner与激活子进程有界回收，VM正常关机后删除本次独占磁盘/initramfs；保留日志和制品摘要

执行入口：

```bash
go test ./internal/runner -count=1 -run '^TestGopeedInstalledCoreHostdAdmission$'
```

有效性验证入口：

```bash
go test ./internal/runner -count=1 -run '^TestGopeedInstalledCoreHostdAdmission$'
```

## `GPD-T-004` 原生systemd模板和只读文件profile下的hostd启动准入

- 级别：`e2e`
- 覆盖需求：`GPD-R-020`
- 需求复核摘要：`sha256:f3b4b1a68955b86560aebe1fa18508c18e735dff957539fbcfde32a734e2474f`
- 实现复核摘要：`sha256:99552e2d9df03ba6787d9ae8b27621c92c7c6a22e66fde58dabc46c4a03c41b4`
- Fixture：全新native x86 KVM、真实systemd PID1、仓库hostd服务模板/生成只读profile，独立Docker及Core任务/下载链
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`runtime`、`filesystem`、`network`、`api`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：不根据unit文本推断限制生效，ExecStartPre在同一个sandbox中实际文件操作并要求EROFS/隐藏结果；下载、停机和旁观generation沿用独立Core安装断言。真实执行结果及失败轮次只记入配套计划，不把脚本存在视为通过
- 超时：`8m`
- 敏感数据：合成人员、一次性VM密钥与固定测试凭据；原始证据受控保存，不输出业务token或真实账号

前置条件：

- 只能在准确kernel marker与cloud instance身份的可销毁VM执行，禁止存在既有fixture、Docker socket或hostd安装
- 安装仓库hostd模板，仅socket按安装器规则登记UID/GID；使用生产生成的只读文件profile，不放宽sandbox
- 本用例不执行公共下载器install.sh、不运行真实anasd HTTP服务或官方UI/IAM；人员和控制面作用域仍为明确夹具

执行步骤：

- 验证全部输入摘要，启动独立Docker，以systemd-run执行固定测试入口
- 安装当前hostd和原始unit/socket，增加无额外权限的ExecStartPre探针及生成的精确只读文件profile
- 探针实测NoNewPrivileges、工作区写入EROFS及未登记Home不可见，然后执行真实hostd
- 复用实际Core/任务队列/hostd/内核/Gopeed下载链，验证清单只读、低空间、配额不支持、运行中代次检查及放行后审计和授权失败

可观察断言：

- 固定正式hostd经真实systemd Accept=yes socket激活，客户端仍核验PID1凭据，未使用测试PID1替代
- 启动核验期间sandbox确实使准确工作区只读、未登记Home隐藏且NoNewPrivileges生效；探针失败阻止服务激活
- 当前文件绑定与真实进程/内核限制核验后才放行下载，任务和私人文件在重启后保留
- 启动前限制缺失拒绝、晚期审计或grant失败确认原实例退出，不操作旁观服务
- 失败/跳过/VM关机不得代替用例通过；外层owner核对物理宿主基线并定向清理VM

反例与故障路径：

- 直接写入只读工作区和读取隐藏Home、缺少sandbox或准入证明
- 清单可写、低空间、不支持正数硬配额、运行中使用过期代次准备及成功放行后的审计/grant失败

清理：

- 仅停止新VM内明确安装的socket和模板实例，清理本次Compose项目；外层owner正常关机并回收独占磁盘/密钥/loopback端口，核对物理宿主基线

执行入口：

```bash
go test ./internal/runner -count=1 -run '^TestGopeedInstalledSystemdHostdAdmission$'
```

有效性验证入口：

```bash
go test ./internal/runner -count=1 -run '^TestGopeedInstalledSystemdHostdAdmission$'
```

## `GPD-T-005` 原生准备后的授权重检与认证代理受限生命周期

- 级别：`contract`
- 覆盖需求：`GPD-R-020`
- 需求复核摘要：`sha256:f3b4b1a68955b86560aebe1fa18508c18e735dff957539fbcfde32a734e2474f`
- 实现复核摘要：`sha256:2aa5f99d6a5d609c1fc83fa8747a69e85600780cc60c7d9c2c70777fbd9b43cf`
- Fixture：本机真实TLS OIDC签名验证、认证状态文件、Unix HTTP代理和生命周期；容器运行时明确为测试替身
- 目标能力：`go`、`filesystem`、`process`、`network`
- Oracle 来源：`api`、`filesystem`、`network`、`return-value`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：先运行确定性反例，修改前因撤权仍返回lease而失败；修改后通过，并以真正Unix HTTP listener的零命中验证没有误发布。签名与网络是真实组件，运行时仍是假实现，未将其标为Docker/IAM正式组合e2e
- 超时：`2m`
- 敏感数据：仅临时签名密钥和合成token；日志只记录断言，不打印cookie/JWT/后端凭据

前置条件：

- 不连接Docker、真实IAM或任何生产服务；由测试生成签名密钥和合成人员
- 此用例覆盖授权到准确实例动作的契约子集，人数/内存/退出/撤权联动不代表对应完整e2e需求已经验收

执行步骤：

- 通过签名ID token与nonce/PKCE完成真实认证中间件登录，访问固定个人Unix后端
- 已运行实例健康检查中断后验证名额保留，下一次访问重新观察并准备原实例，不额外启停
- 在native preparation返回前改变有效准入，观察是否发布响应lease或访问实际后端
- 分别限制运行人数和总内存预算，核对第二用户不产生start或后端命中
- 名额已满时，将已有用户的最后请求时间设为一小时前，验证新请求仍被拒绝且未停止已有实例
- 完成普通退出与再次登录，发送签名CAEP撤权并观察真实长响应取消、持久停止待办及确认后的名额释放

可观察断言：

- native设置成功不代表授权仍有效；发布前再次核对当前准入，拒绝返回lease，实际后端命中为零
- 拒绝发布不释放未知运行名额，也不把普通会话退出等同策略停机；独立撤权确认退出后才释放
- 伪造主体/token头不能选择他人后端，超出人数或内存预算不启动第二实例
- 名额不足时不为新请求停止其他用户的实例，即使对方已长时间没有请求
- 普通退出不停止背景工作；已签名策略撤权取消实际Unix HTTP流并持久记录准确主体的停止待办
- 只有确认对应实例退出才清除停止待办与占用；其他用户和旧cookie不能清除本人的撤权锁

反例与故障路径：

- 原生准备期间准入从允许变为拒绝，旧实现实际返回有效lease
- 伪造跨用户选择头、超额人数/内存、普通退出释放名额、撤权后旧cookie和未确认停机

清理：

- 关闭测试TLS/Unix服务和流、释放认证文件锁并删除本次短路径临时目录；不操作宿主服务

执行入口：

```bash
go test ./modules/gopeed/auth ./internal/userinstance/control -count=1 -run '^Test(GatewayFreshOIDC|GatewayLoginCapacity|LifecycleRechecksAdmission)'
go test ./internal/userinstance/control -race -count=1 -run '^TestLifecycleRechecksRecoveredRunningEngineAfterReadinessFailure$'
go test ./internal/userinstance/control -race -count=1 -run '^TestFullAdmission'
go test ./internal/userinstance/control -race -count=1 -run '^TestLifecycleObservesExternalGenerationBeforeWake$'
```

有效性验证入口：

```bash
go test ./modules/gopeed/auth ./internal/userinstance/control -count=1 -run '^Test(GatewayFreshOIDC|GatewayLoginCapacity|LifecycleRechecksAdmission)'
```

## `GPD-T-006` 精确实例服务授权与root读取非root工作区的边界

- 级别：`contract`
- 覆盖需求：`GPD-R-020`
- 需求复核摘要：`sha256:f3b4b1a68955b86560aebe1fa18508c18e735dff957539fbcfde32a734e2474f`
- 实现复核摘要：`sha256:4fc428c5b8a6701be5e01970424320b81a4ce29a95d739c31d21cc04feaf8e18`
- Fixture：严格配置变异、真实子进程诊断和新Linux VM内不同属主的私有状态/原生命周期锁
- 目标能力：`go`、`filesystem`、`process`、`linux`
- Oracle 来源：`filesystem`、`error-contract`、`return-value`、`runtime`
- 有效性证明：`fault-injection`
- 有效性证据：先运行服务授权反例再修复；root边界测试在独立VM中创建真实不同UID文件并改变内核对象，使用并发flock拒绝验证，没有以模拟owner返回值替代
- 超时：`3m`
- 敏感数据：仅测试权限字符串和错误哨兵，不含生产用户、密码或服务token

前置条件：

- 普通开发测试只覆盖配置/诊断；root状态测试必须使用明确标记的新VM，缺少条件skip不计原生通过
- 不放宽通用securefs或TLS私钥，管理器只读取登记工作区现有状态并复用原锁

执行步骤：

- 解析既有runtime.instances.control精确workspace/Module grant，再替换成未知权限、其他workspace或通配范围
- root核对已准备工作区的非root属主、0700祖先、0600单链接对象及生命周期锁互斥
- 分别改变属主、权限、链接、父目录和原对象inode，观察拒绝并验证没有改属主
- 以含秘密哨兵的非法参数启动诊断子进程，只允许固定stage输出

可观察断言：

- 已有实例服务API可由管理员精确授权，不新增任意Docker/宿主动词或wildcard
- root管理身份不替换应用ControllerUID，仍核对当前登记工作区属主和既有私有元数据
- 错owner、共享写、硬链接、符号链接和对象替换均拒绝；root不能绕过另一持有者的原锁，也不自动重建/认领状态
- 诊断不输出参数、路径、凭据或原始错误，仅固定阶段；TLS0600和root拥有要求不变

反例与故障路径：

- 修改前真实配置拒绝runtime.instances.control；未知权限、跨workspace、wildcard与工作区内凭据目录继续拒绝
- 错属主、0640状态文件、硬链接/符号链接/共享父目录、同owner新inode和被占用的锁
- 不可信参数含PRIVATE_CONFIGURATION_SENTINEL，输出不得包含该内容

清理：

- 仅删除本次临时私有文件与测试子进程，VM结束回收独占资源；不改其他workspace或宿主容器

执行入口：

```bash
go test ./internal/consoleconfig ./internal/runner ./modules/gopeed/service -count=1 -run '^Test(RuntimeInstanceServiceGrant|ManagedRootReads|StartupDiagnostic)'
```

有效性验证入口：

```bash
go test ./internal/consoleconfig ./internal/runner ./modules/gopeed/service -count=1 -run '^Test(RuntimeInstanceServiceGrant|ManagedRootReads|StartupDiagnostic)'
```

## `GPD-T-007` 真实anasd与Gopeed网关HTTP授权和撤权恢复子集

- 级别：`e2e`
- 覆盖需求：`GPD-R-020`
- 需求复核摘要：`sha256:f3b4b1a68955b86560aebe1fa18508c18e735dff957539fbcfde32a734e2474f`
- 实现复核摘要：`sha256:9ab40b7fae8545dbdc44bd15b7038f24d7adb4943dab912786969a699444a479`
- Fixture：ln的新原生x86 KVM内独立Docker、真实root anasd及服务token、非root网关进程、systemd hostd与固定API引擎；合成签名OIDC及人员
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`api`、`runtime`、`filesystem`、`network`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：使用实际子进程、TLS与Docker/hostd观察，动态修改仅客户机root授权文件，并用旧generation保持或真实退出证明；原始失败和最终结果记配套计划，不以脚本存在、关机成功或独立子集拼装为通过
- 超时：`12m`
- 敏感数据：全部账号/短期证书/密码为新VM合成数据；cookie/JWT/实际服务token不写诊断，原始证据仅在受控临时目录

前置条件：

- 显式新VM marker/cloud身份、独立Docker data-root和已校验输入；绝不使用ln现有Docker socket或业务挂载
- root-only TLS私钥与既有systemd保护保持；签名IAM、TLS代理、一次性console初始化为测试夹具，不是正式IAM/UI/公共安装器验收

执行步骤：

- 非root Core准备并冻结实例、文件绑定和共享池，root anasd提供实际TLS服务API并交付专用token
- 启动实际Gopeed网关完成nonce/PKCE和签名校验登录，动态停用服务grant验证拒绝唤醒
- 重新授权后通过网关请求触发Core/任务/hostd放行，完成实际HTTP下载
- 普通退出撤销cookie但保留运行任务，再发签名策略撤权让实际worker确认实例退出
- 新登录仍要求显式恢复，恢复本身不启动；后续请求唤醒并核对原任务和文件

可观察断言：

- 服务权限来自root配置和实际凭据管理器，调用真实anasd HTTP而非替换Control返回值；撤销授权的请求不能启动引擎
- 网关在完成真实文件/hostd证明后才转发下载，匿名与受管配置写入/缺少Origin拒绝
- 普通退出不停止背景工作，签名策略撤权使现有授权失效并真实停止本人实例，保留任务与原文件
- 新会话不能自动清除撤权锁；准确CSRF恢复动作只清锁不启动，后续请求才唤醒原实例
- 下载151552字节内容、UID/GID20001/20000和0600权限独立验证，现有物理宿主容器与网络基线不变

反例与故障路径：

- 匿名请求、原生写设置、缺失Origin、伪造后端选择头以及已停用服务grant
- 普通退出误停任务、策略撤权后旧cookie、新认证未显式resume就唤醒

清理：

- 停止本次网关/daemon/确切Compose项目和socket实例，外层owner关闭新VM并回收磁盘/密钥/端口，核对ln物理宿主10项基线且保留证据

执行入口：

```bash
go test ./internal/runner -count=1 -run '^TestGopeedInstalledHTTPGateway$'
```

有效性验证入口：

```bash
go test ./internal/runner -count=1 -run '^TestGopeedInstalledHTTPGateway$'
```

## `GPD-T-008` 真实双用户网关容量、任务文件隔离与选择性撤权

- 级别：`e2e`
- 覆盖需求：`GPD-R-004`、`GPD-R-006`、`GPD-R-008`、`GPD-R-009`、`GPD-R-013`、`GPD-R-014`、`GPD-R-015`、`GPD-R-016`、`GPD-R-018`、`GPD-R-020`、`GPD-R-027`、`GPD-R-028`、`GPD-R-042`、`GPD-R-043`、`GPD-R-050`、`GPD-R-051`、`GPD-R-054`
- 需求复核摘要：`sha256:c21bfc43c4a4aadaae48163cf0eaf0b883c90128d6f2cd3eb2ad55886f5b1734`
- 实现复核摘要：`sha256:2adc42bbefffa140a9ec2342decc26830fb4df56eb211820692f6801be37fc9f`
- Fixture：nans.lan 新建原生 x86 KVM 内两独立 UID 的真实引擎、实际anasd/网关/systemd hostd；OIDC人员和Provider目录身份明确合成
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`api`、`runtime`、`filesystem`、`network`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：实际不同身份的两个引擎与HTTPS请求作对照；仅调整已声明网关预算后第二人必须能启动，排除一律拒绝；跨用户写入核对独立原任务/文件并加入本人删除正向对照，不以HTTP状态代替效果。目录身份和IAM明确为合成，完整发布矩阵不据此归档
- 超时：`12m`
- 敏感数据：新VM的合成账号和测试凭据；不记录cookie/JWT/服务token，不读取生产文件或账号

前置条件：

- 仅在准确marker/cloud实例和独立Docker data-root的新VM执行；宿主容器/网络/volume/防火墙/路由均只读比对，不挂现有业务目录或Docker socket
- 两个不同anchor/UID/私有目录/实例/凭据经当前Provider准备与Core冻结，不以共享引擎假装隔离；未宣称正式IAM/UI或真实AD同场通过

执行步骤：

- 两个真实任务传输期间停止引擎，将并发上限从二降到一。源端检查重启期间零请求，用户继续后检查排队和串行完成
- 记录首个引擎的空闲、并发下载、文件取回、下载校验解压各阶段资源计数及停机后唤醒时延
- 仅在标记客户机内核对两个独立引擎 cgroup，向第一个引擎的控制组分别加入短时 CPU、线程数和内存负载
- 合成 OIDC 签发用户名、邮箱和空 UUID 主体，回调均拒绝。错误签名、时间、受众和缺少范围不能退出任何人。核对 sid、sub、错配与事件重放，普通退出不停止引擎
- 两人登录；同一用户四请求并发唤醒，读取真实Docker start事件和运行generation
- 撤权停机并重新准入后，并发读取本人原任务与停止旧代次，复核只有一次启动、原容器和任务保持，旧代次再次停止不影响新代次和另一人
- 直接提高引擎并发被拒绝，连续提交三个限速 HTTP 任务，核对两个传输和一个等待，普通退出后不续会话，逐字节确认三个文件完成
- 下载相同 ZIP 的两个副本，分别配置正确和错误的 SHA-256，均在传输时普通退出，使用独立引擎观察确认校验与自动解压结果
- 单独重启网关，在本人引擎套接字模拟健康检查持续失败，五秒内多次探测、任务请求不转发并返回 503，恢复后核验原任务、容器和代次，另一实例保持停止
- 隔离 BT 节点收到磁力链接元数据请求后暂停响应，普通退出并等待 6.5 秒，再放行元数据和全部分片
- 文件传输跨过四秒静默窗口，随后仅发匿名请求，核验完成任务自动停机、匿名不能唤醒、本人重新读取原任务及耗时
- 分别设置人数满但内存充足、人数有余但内存不足，要求第二实例保持created且第一实例不被抢占
- 重启仅网关观察既有运行实例；普通退出不释放后台名额，两个引擎共 512 MiB、控制面 128 MiB，预算 639 MiB 时拒绝，增加至 640 MiB 后第二实例可启动
- 两人各自提交HTTP任务，核对本人任务/文件可读、跨用户读取拒绝、伪造选择头无效以及跨用户删除不改变原资产
- 已传输本人文件正文后发送签名策略撤权，检查响应中断和本人实例实际退出，另一实例generation和任务不变
- 新认证需显式恢复且恢复本身不启动；后续唤醒读回原任务与两人的原始文件

可观察断言：

- 内核分别记录 CPU 节流、PID 拒绝和内存触限杀死测试进程。每次核验另一实例代次及文件，最后核验两人的原任务和文件
- 同一用户四请求产生一个真实start事件；两独立容器/UID/任务库/凭据，未创建替代实例或泄露Docker/hostd socket
- 人数与控制面加实例内存预算分别拒绝第二人，503附capacity_full提示；已运行人的generation不变，普通退出仍占名额
- 退出后旧会话返回 401，正确摘要任务完成并解压出逐字节一致的 4 MiB 文件，错误摘要任务失败且未解压，另一人的代次不变
- 等待磁力链接元数据时旧会话返回 401，跨过四秒静默窗口仍保持原代次，另一实例保持停止，放行后任务完成且文件逐字节一致
- 健康检查失败时观察到重复探测，任务转发计数为零，恢复原套接字后原任务仍为已完成
- 网关重启不唤醒或重启引擎，不恢复旧cookie；实际现存实例继续计入额度
- 两个下载内容/属主/0600权限真实验证，匿名及跨用户查询/文件读取不成功，伪造身份头不能选择他人后端
- 对不匹配任务的幂等DELETE不能仅以200判断；独立原属主读取验证任务未变，额外本人DELETE正向对照必须实际移除对应任务
- 在途文件响应在策略撤权后截断，本人确认退出，另一人的ready/generation/任务保留；显式恢复无预先启动
- 最终结果区分测试与清理，必须核对 nans.lan 原有资源十项基线一致，不能以VM正常退出代替通过

反例与故障路径：

- 满运行人数、有空余人数但预算不足、普通退出误释放名额、网关重启漏计已有运行实例
- 跨用户任务/文件、伪造选择头或后端token、跨用户DELETE成功码但实际原任务必须不变
- 撤权前已经开始的响应、另一人的容器被误停、旧cookie复活、新登录未显式恢复

清理：

- 仅停止客户机内本次网关/daemon/确切Compose项目与socket实例，外层owner正常关闭新VM并回收覆盖盘/种子/密钥/端口，保留原始证据及宿主只读基线

执行入口：

```bash
go test ./internal/runner -count=1 -run '^TestGopeedInstalledMultiUserHTTP$'
```

有效性验证入口：

```bash
go test ./internal/runner -count=1 -run '^TestGopeedInstalledMultiUserHTTP$'
```

## `GPD-T-009` 容量不足的精确提示与身份信息保密

- 级别：`contract`
- 覆盖需求：`GPD-R-051`
- 需求复核摘要：`sha256:0339513a50f54041a01cc5980c9ec63590c33cea66011aeff704542c0874e0eb`
- 实现复核摘要：`sha256:1f2e27762ca77e91f9bf5364e62d859cc37fb833359ead404013cc523ab116be`
- Fixture：本机真实TLS认证与Unix代理，容量/生命周期为生产代码、容器运行时明确替身
- 目标能力：`go`、`filesystem`、`process`、`network`
- Oracle 来源：`api`、`error-contract`、`return-value`
- 有效性证明：`counterexample`
- 有效性证据：修改前实际失败，新增已知ErrCapacity分支后同一断言通过；通过运行时失败和身份哨兵对照防止泛化标记或信息泄漏
- 超时：`2m`
- 敏感数据：仅合成账号与临时签名密钥，断言不打印凭据

前置条件：

- 不连接生产IAM或Docker，沿用本机合成认证与后端夹具

执行步骤：

- 分别耗尽人数和总内存额度，向第二用户请求原生接口
- 对照无容量限制但运行时不可观察的失败，核对错误类别不混淆

可观察断言：

- 确认的容量不足返回503和capacity_full标识，给出等待活跃实例停止后重试的说明
- 普通运行时失败不伪装为容量耗尽，错误提示不含其他人的anchor、实例ID或任务
- 不自动排队、不抢占、不提升既有额度；仅改善用户可见的失败原因

反例与故障路径：

- 修改前人数/内存反例只得到笼统不可用信息；未知运行时错误仍不得带容量标识

清理：

- 关闭本机临时TLS/Unix服务及认证锁，只删除测试临时目录

执行入口：

```bash
go test ./modules/gopeed/auth -count=1 -run '^TestGatewayCapacityFailureIsSpecificWithoutLeakingOtherUsers$'
```

有效性验证入口：

```bash
go test ./modules/gopeed/auth -count=1 -run '^TestGatewayCapacityFailureIsSpecificWithoutLeakingOtherUsers$'
```

## `GPD-T-010` 原生LLNG协议与官方Gopeed UI浏览器联合子集

- 级别：`e2e`
- 覆盖需求：`GPD-R-004`、`GPD-R-006`、`GPD-R-007`、`GPD-R-011`、`GPD-R-020`、`GPD-R-054`
- 需求复核摘要：`sha256:0b4a24c3314c6e867cf70890bc8bcb24fcebacfb17975924f01a5308bce8a0dc`
- 实现复核摘要：`sha256:94fca550507541bc300df2f5a20b0f2172068c0bb6e4d5a8f1dbe39508ff2d78`
- Fixture：ln全新原生KVM内独立Docker/systemd、固定LLNG2.23.4原生Demo登录、同commit的Gopeed1.9.3官方UI和Unix补丁引擎、实际anasd/网关/hostd；浏览器仅经准确loopback转发
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`api`、`runtime`、`filesystem`、`network`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：使用原生登录页面与真实授权交换、官方UI表单/网络资源、实际不同UID容器和磁盘观察。传输、脚本、浏览器、产品和清理结果分别记录；缺少显式环境的Go测试skip不算实装通过，实际轮次结果见配套计划
- 超时：`12m`
- 敏感数据：Demo账号为公开合成数据，证书和服务token为本次临时材料；不打印Cookie/JWT/授权码或完整URL查询，不输出真实用户信息

前置条件：

- 外层owner验证缓存输入摘要、新VM身份、内核marker及独立Docker data-root，测试前后记录ln十项只读宿主基线；不操作原有容器
- LLNG人员为公开Demo账户和明确anchor映射，不是实际AD或完整ANAS LLNG镜像
- UI字节来自固定官方发布包，逐文件校验后嵌入同一源码commit的引擎；不是重新运行Flutter完整构建流水线
- 浏览器只接受指定客户机origin/issuer与该轮证书SPKI；没有任意URL/生产凭据输入，不跟随外部资源

执行步骤：

- 当前CLI与测试重新编译，固定LLNG镜像导入后按准确issuer验证真实discovery
- 浏览器分别填写两名人员的原生LLNG表单，经真实OIDC交换建立应用session，加载官方Flutter视图
- 逐项比对实际返回的UI资源SHA，使用官方表单解析URL和创建下载，不以直接POST创建冒充UI
- 经实际anasd/Core/hostd唤醒两个不同UID引擎，浏览器观察任务完成，独立核对磁盘原文件内容与属主0600
- 浏览器交叉查询/取文件和受管设置写入，执行RP退出及原生IAM退出回调并核对另一人不受影响
- 官方UI首页带ANAS账户菜单脚本，经菜单完成RP退出；会话失效后API 401使整页转到ANAS登录而非原生密码页，待恢复的403转到恢复页
- 冷启动页面加载先得到本地化“正在启动”页，经一次同源wake后进入官方UI；未开通账号、登录失败和IAM退出回调显示本地化说明页

可观察断言：

- token endpoint/JWKS/登录与退出由真实固定LLNG处理，应用不伪造OIDC响应或降级为原生Gopeed密码
- 两浏览器context仅访问各自后端，匿名/跨用户文件与受管设置写入拒绝，后端token不进入API正文或浏览器请求
- 已固定官方UI的关键资源按内容摘要比对，下载动作由实际UI控件发起，实际文件由原引擎身份创建
- 普通退出撤销本地cookie并完成IAM退出回调，但两人的后台实例和持久内容保持
- 仅本人已授权首页加入同源账户脚本，无法加入时503而非提供无退出入口的界面；其他资源不改写
- 状态页与X-ANAS-Download-State只描述本人状态；冷启动页不等待也不启动引擎，wake只启动本人实例且要求同源POST
- 失败/未执行与正常关机分开判定；物理ln资源基线一致且本次VM/端口/密钥准确回收

反例与故障路径：

- 初始镜像导入40秒超时和上游只改备用nginx配置导致的端口未就绪均保留，不放宽认证检查修复
- 跨用户任务ID/文件、受管设置写入、退出后旧访问、其他用户被误停和后端凭据泄露
- 压缩/非HTML/超限/无head的首页、匿名脚本请求、匿名写请求的重定向

清理：

- 仅结束本次精确Compose项目与客户机LLNG/服务，再由owner正常关机并回收独占盘/密钥/转发；保留受控证据，不触碰ln现有Docker

执行入口：

```bash
go test ./modules/gopeed/gateway ./modules/gopeed/auth -race -count=1 -run '^Test(OfficialIndex|BrowserSessionBindsIdentity|PolicyRevocationIsDurable|Fail|TopLevelNavigation|SignInOutcomes|StatusPageKinds|ColdPageLoad|GatewayRefusals)'
go test ./internal/runner -count=1 -run '^TestGopeedInstalledLLNGOfficialUI$'
node test-env/playwright/gopeed-llng-official-ui.mjs
```

有效性验证入口：

```bash
go test ./internal/runner -count=1 -run '^TestGopeedInstalledLLNGOfficialUI$'
node test-env/playwright/gopeed-llng-official-ui.mjs
```

## `GPD-T-011` 新建真实AD、Winbind与原生IAM官方UI的目录撤权子集

- 级别：`e2e`
- 覆盖需求：`GPD-R-004`、`GPD-R-009`、`GPD-R-021`、`GPD-R-022`、`GPD-R-025`
- 需求复核摘要：`sha256:040e5227ecd0ee41e01cc3ca12bfe3939ba052afade4c060518f9b5aa8a8f099`
- 实现复核摘要：`sha256:57a8b5991118eb2adc8a5789ac5dad7a734277d90a32778af571ba705d4482dc`
- Fixture：ln新原生x86 KVM内全新Samba域/成员、固定LLNG加当前插件与官方Gopeed UI；同场真实LDAP、文件身份、管理服务和下载器
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`api`、`runtime`、`filesystem`、`network`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：真实目录变更、原生登录签名和实际内核文件/容器观察；不引入远程测试管理API，不伪造目录事件或直接调用Gopeed撤权；运行结果与失败轮次只记录配套计划
- 超时：`21m`
- 敏感数据：仅新域合成账号与短期证书，密码/会话和原生日志不进入普通诊断，受控证据位置写计划

前置条件：

- 准确新VM marker、独立Docker data-root、已校验固定输入与新域；ln或finance现有容器和业务数据不作写操作
- 固定Samba/LLNG基础镜像加当前CLI/插件是受限集成制品，不冒称完整ANAS Provider镜像、公共安装器或所有恢复场景
- 普通开发测试缺少显式ANAS_GOPEED_AD时skip，不计作实装通过

执行步骤：

- 在新域配置实际人员anchor、准入组、LDAP证书及只读查询账号，成员真实加入域并核验机器信任
- Core调用生产Samba CLI而非合成Provider，冻结实际UID/GID/组/目录对象并准备窄范围state/config/IPC
- 浏览器以真实AD密码登录原生LLNG，官方UI分别创建两人的真实下载并检查文件/任务隔离及普通退出
- 先用严格CA/主机名/CRL的只读verify核验目录修改客户端及错误IP证书反例，再从客户机执行固定LDAPS移组/停用，真实DSDB审计生成journal并由原生watcher签名通知
- 验证已普通退出者的后台实例也被撤权停止，另一用户保持运行，后续停用准确用户，所有原文件保留

可观察断言：

- 签名sub来自真实LDAP anchor，Provider身份来自该域实际Winbind映射并独立双向核对，不从RID推导或用静态UID替代
- 两用户官方UI操作的下载内容与实际属主/0600一致，控制面和用户引擎不同身份且无根目录/管理socket授权
- 目录操作走真实DC生成审计；准确DN/属性和事件序号与原生watcher已提交cursor、零pending以及实际停止一起核验，不直接生成logout token或调用应用撤权
- 失去准入组后，已普通退出用户的后台实例经真实worker/anasd确认退出，其他用户运行代次保持
- 停用另一用户只影响对应实例，已有任务和私人文件不删除或放宽权限

反例与故障路径：

- 合成身份或合成token endpoint不能替代本用例的真实AD/Winbind/LLNG观察
- 日志读取/事件订阅失败不能当作撤权通过，静态绑定和有效旧会话不能覆盖当前目录停用或移组
- 原生cursor的整数/十进制数字字符串均按准确序号解析；负数、小数、指数、null、缺项或布尔值拒绝
- 普通退出本身误停后台、移组误停旁观用户、没有真实Modify事件、用户文件被删改均拒绝

清理：

- 仅清理新VM内的确切项目/测试DC及网络，外层owner关机回收独占磁盘密钥与转发，物理宿主前后基线独立核对

执行入口：

```bash
go test ./internal/runner -count=1 -run '^TestGopeed(InstalledADLLNGUI|DirectoryCursorEncoding)$'
```

有效性验证入口：

```bash
go test ./internal/runner -count=1 -run '^TestGopeed(InstalledADLLNGUI|DirectoryCursorEncoding)$'
```

## `GPD-T-012` 真实目录重新准入、显式恢复与原生通知失败重试

- 级别：`e2e`
- 覆盖需求：`GPD-R-009`、`GPD-R-010`、`GPD-R-013`、`GPD-R-025`、`GPD-R-054`
- 需求复核摘要：`sha256:c638ef14c84df7bc8871e5345e3f858856b68799850afbb3929ca06265db471d`
- 实现复核摘要：`sha256:f6f89c0808e62da1847fcfd2c4fc4faef15ba39d07cf3d14e9080e90cf21fc2f`
- Fixture：全新原生KVM内真实AD/Winbind、LLNG当前插件、独立原生会话库、官方UI与真实anasd/Core/hostd；浏览器分阶段恢复及准确回调路径的503故障注入
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`api`、`runtime`、`filesystem`、`network`、`return-value`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：真实目录变更与本次原生监听器持久状态、真实浏览器context/旧新cookie、管理API的实际代次和磁盘文件分别观察。故障只在既有测试TLS代理的固定callback路径，不读取或合成令牌；执行结果单独写计划，不从源码存在推断通过
- 超时：`23m`
- 敏感数据：仅隔离域的合成账号和临时证书；不导出旧新cookie、JWT或真实密码，跨owner文件只携带固定阶段结果和非凭据任务标识

前置条件：

- 明确ANAS_GOPEED_AD_RECOVERY及原有AD/IAM/UI标记；固定输入、独立Docker data-root和外层宿主基线保护
- 先完成同场真实目录停机用例，再在同一新域和原实例上恢复，不以新容器或新任务代替恢复
- 普通开发平台skip或静态构建不能作为真实运行通过；实际轮次、失败及制品见配套计划

执行步骤：

- 通过严格LDAPS将原Alice重新入组、Bob重新启用，观察真实事件及原生政策记录收敛，并确认原实例保持停止
- 新浏览器填写真实AD密码；新登录仍拒绝任务访问，错误CSRF拒绝，同源显式resume后由管理API独立确认仍未启动
- 仅在上述观察完成后读取本人原任务，验证新运行代次以及原任务ID和文件保留
- 在原TLS测试代理只让真实backchannel POST返回503，移出Alice准入组，检查真实事件和持久待办保存原撤权时间，游标推进到该事件或之后
- 精确停止并重启非root目录监听器，验证待投递通知及cutoff延续；再重新入组并以另一个浏览器context进行晚于cutoff的真实认证
- 恢复正常投递，等原生监听器重签并送达原通知；确认旧会话失效、新会话与另一人实例generation保持，游标覆盖重新准入事件且待办归零

可观察断言：

- 实际LDAP重新准入不等于自动启动；实际新登录仍受resume_required限制，只有准确浏览器绑定与CSRF可以显式恢复
- resume本身不唤醒容器，独立检查原停止代次；之后本人请求复用原实例、原任务ID和下载内容
- 接收端503只影响固定通知路径，不影响原生登录或其他API；不生成测试token、不改签名或直接调用应用撤权
- 监听器重启后仍按原撤权时间重试；通知仍被拒绝时，游标已覆盖重新准入事件，原待办仍在
- 晚到的真实签名通知使旧会话失效，但不得重设新会话的恢复闩锁或停止新授权/旁观实例；原文件保持

反例与故障路径：

- 错误CSRF、新登录直接访问引擎、仅重新入组/启用或仅显式resume导致自动唤醒
- 投递失败阻塞目录游标、监听器重启丢失待办、再次准入更新原cutoff，以及晚到通知误停新实例
- 把测试代理扩大到普通API，或用伪造通知/直接撤权/替换目录及重建任务来满足断言

清理：

- 准确客户机目录监听器按UID及argv验证后重启，不停止原生IAM或宿主服务；结束时只清理本次VM及独占资源，保留前后完整宿主快照与私有证据

执行入口：

```bash
go test ./internal/runner -count=1 -run '^Test(GopeedInstalledADRecovery|ADRecoveryFailureScope|ADRecoveryPolicyEncoding)$'
node test-env/playwright/gopeed-ad-recovery.mjs
```

有效性验证入口：

```bash
go test ./internal/runner -count=1 -run '^Test(GopeedInstalledADRecovery|ADRecoveryFailureScope|ADRecoveryPolicyEncoding)$'
node test-env/playwright/gopeed-ad-recovery.mjs
```

## `GPD-T-013` 晚到策略首次交付与新旧授权时间边界

- 级别：`contract`
- 覆盖需求：`GPD-R-009`
- 需求复核摘要：`sha256:0115f6c658431fc0670fcc63ec87ad48457c54b7eb00cd8c35daae0b7a1c59a9`
- 实现复核摘要：`sha256:a1d7b29cd8f6ef27b88ef66d22e9c48d14c4e876f26bba2b4c5bf6efe19efa20`
- Fixture：本机真实TLS/签名OIDC与Gopeed持久会话状态；非真实AD/容器验收
- 目标能力：`go`、`filesystem`、`network`
- Oracle 来源：`api`、`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：三个真实认证上下文与两种相对时间顺序，检查HTTP结果和持久停止映射；不把运行时替身或本机测试作为实机停机证明
- 超时：`2m`
- 敏感数据：合成临时签名和cookie仅在测试内存使用，不输出token或生产用户信息

前置条件：

- 使用合成签名提供方和临时状态，不连接真实人员或宿主服务

执行步骤：

- 建立旧Alice会话、旁观Bob会话和晚于撤权cutoff的新Alice认证
- 首次交付此前尚未送达的签名策略，再用新jti重试原cutoff
- 检查旧cookie拒绝、新Alice和Bob有效、没有pending stop或resume latch
- 再交付真实晚于新认证的撤权作为反向对照

可观察断言：

- 新iat/jti不能把原cutoff推进为新的撤权时间，晚到通知仍使旧cookie失效
- 已完成且晚于cutoff的新认证和无关用户不被误停或重设恢复要求
- 之后真正更晚的策略仍撤销对应新会话并排入准确cutoff的停止待办

反例与故障路径：

- 旧cookie、晚到首次通知、同cutoff新jti重试，以及不能被旧通知保护机制忽略的真正新撤权

清理：

- 关闭本机临时TLS服务与认证锁并清除本测试临时状态

执行入口：

```bash
go test ./modules/gopeed/auth -count=1 -run '^TestDelayedPolicyKeepsNewAuthorizationAndRejectsOldCookie$'
```

有效性验证入口：

```bash
go test ./modules/gopeed/auth -count=1 -run '^TestDelayedPolicyKeepsNewAuthorizationAndRejectsOldCookie$'
```

## `GPD-T-014` 有效新登录后的可见恢复页及无隐式启动

- 级别：`contract`
- 覆盖需求：`GPD-R-009`、`GPD-R-010`、`GPD-R-013`
- 需求复核摘要：`sha256:62e9eb1e743a7f588580c69cc8e1a0a0c1c35b7b83bce466ca1f0d6c9e28aa31`
- 实现复核摘要：`sha256:f7f001c3e03e62f6ce44058d3cde9a69212703f63aaee3f55bf05201a1602bd8`
- Fixture：真实共享OIDC校验的Go认证夹具；生产模板/JS/CSS由认证层内嵌，实际浏览器另随GPD-T-015运行
- 目标能力：`go`
- Oracle 来源：`api`、`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：真实OIDC验签/认证状态与生产HTTP handler，独立后端调用计数；无实际容器，不将本机结果当成实装通过
- 超时：`2m`
- 敏感数据：仅合成测试Cookie/签名，断言不输出Cookie、JWT或后端token

前置条件：

- 本机Go工具链即可；不使用Docker、宿主操作或生产凭据

执行步骤：

- 撤权后获取新OIDC身份，读取根页面及准确恢复资产，记录后端调用数
- 验证停止待确认、错误CSRF/Origin、旧会话和恢复中再次撤权均不清除阻断
- 正确确认后仍不调用后端，只有用户随后访问下载器才进入原后端
- 验证三种文字、非法语言/外部回跳不反射及页面安全响应头

可观察断言：

- 页面与资产只对当前有效身份开放，匿名/旧身份无法恢复，渲染不包含anchor/会话或后端凭据
- 页面状态读取和恢复确认不启动引擎或调用后端，正确确认之后仍由用户主动打开原下载器
- 现有停止确认、同源CSRF和撤权版本检查继续生效，后台故障不能返回假成功
- CSP/no-store/防嵌入与固定链接保持，非法查询不引入脚本或外部跳转

反例与故障路径：

- 未认证资产、旧cookie、未确认停止、错误Origin/CSRF、恢复中有真正新撤权
- 非法语言与next外链、POST静态资产、页面秘密反射、提前获取后端

清理：

- 测试独占临时认证目录与TLS listener，测试结束自动清理

执行入口：

```bash
go test ./modules/gopeed/auth -count=1 -run '^Test(RecoveryPage|NewRevocationDuringRecovery)'
```

有效性验证入口：

```bash
go test ./modules/gopeed/auth -race -count=1 -run '^Test(RecoveryPage|NewRevocationDuringRecovery)'
```

## `GPD-T-015` 可见恢复按钮、原HTTP断点与人工暂停保留

- 级别：`e2e`
- 覆盖需求：`GPD-R-009`、`GPD-R-010`、`GPD-R-013`、`GPD-R-017`、`GPD-R-021`、`GPD-R-022`、`GPD-R-025`、`GPD-R-054`
- 需求复核摘要：`sha256:c6b1772bd34856996452ab09e1e7d9fd559ed946f28f394f29c5dceecb5a41b6`
- 实现复核摘要：`sha256:3511a9ddabe65ebcfd4e693b6461c23027c8308b396dded6ac43f213d4c6da28`
- Fixture：nans.lan 新建隔离 KVM 中的真实AD/Winbind/LLNG/官方UI/anasd/Core/systemd hostd，两条受控2MiB原生HTTP任务
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`api`、`runtime`、`filesystem`、`network`、`return-value`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：真正进行中的HTTP源在原native AD撤权时中止，页面只解除本人恢复门槛；文件对象、源码固定内容、源端Range记录和真实运行代次独立观察，缺少marker导致skip不算通过
- 超时：`24m`
- 敏感数据：仅新测试域账号/证书，原生诊断仅私有证据，不记录凭据和浏览器Cookie/JWT

前置条件：

- 复用明确--recovery隔离marker、固定输入、原子阶段交付及前后宿主基线；禁止在物理宿主运行客户机脚本
- 完成任务仍经官方Flutter控件创建；两条精确断点探针使用本人认证的公共API，不能称为全部Flutter任务按钮验收

执行步骤：

- 单独验证受控HTTP源的真实Range字节、取消及固定文件范围，测试marker不是用户接口
- 本人创建两条真正未完成任务，其中一条明确人工暂停，随后经过实际目录移组/停用停机
- 重新入组/启用和新登录后，由浏览器点击产品恢复确认按钮，独立确认容器仍停止，再点击打开Gopeed
- 对比原任务ID/已下载进度，仅继续原运行任务，最终核对非零Range、原inode与完整字节；人工暂停内容保持
- 保持既有真实通知失败/重启/延迟投递和另一用户不受影响的全部断言

可观察断言：

- 恢复由产品页面真实控件发起，不由测试直接POST成功恢复；页面/确认期间不启动原引擎
- 原引擎重新加载后未完成任务保留暂停，只有选中的原任务被明确继续，人工暂停任务未改变
- 同一task ID/文件inode和完整内容成立，HTTP源独立记录恢复后的非零Range，不能以新建任务或从零下载冒充断点恢复
- 文件属主/0600与原绑定保持，另一用户generation和原任务不受影响，现有ln容器及基线不修改

反例与故障路径：

- 仅凭预分配文件大小或任务存在不能证明续传，必须有断点字节和Range/完整内容核验
- 读恢复页面自动启动、错误CSRF清除恢复门槛、暂停任务被自动继续、替换文件或新任务ID均拒绝

清理：

- 仅清理新客户机的准确项目/源目录，外层owner正常关机回收独占盘/密钥/转发，记录十项宿主基线与独立回收复核

执行入口：

```bash
go test ./internal/runner -count=1 -run '^Test(GopeedInstalledADRecovery|PartialHTTPSourceRangeAndCancellation)$'
node test-env/playwright/gopeed-ad-recovery.mjs
```

有效性验证入口：

```bash
go test ./internal/runner -count=1 -run '^Test(GopeedInstalledADRecovery|PartialHTTPSourceRangeAndCancellation)$'
node test-env/playwright/gopeed-ad-recovery.mjs
```

## `GPD-T-016` BT实际分片、magnet与原任务中途恢复

- 级别：`e2e`
- 覆盖需求：`GPD-R-002`、`GPD-R-017`、`GPD-R-023`、`GPD-R-025`、`GPD-R-054`
- 需求复核摘要：`sha256:9dd99076bd8c7cc8c56340309115007fcf9e04db1128a217959794d93c7e64dc`
- 实现复核摘要：`sha256:a2179b83000ee72cc8bd5be65eee162e72a53fa9ef85c54e0eab9c964242990d`
- Fixture：新原生x86客户机、真实AD/Winbind及LLNG/官方UI/当前控制链；source容器内仅固定两份私有torrent与标准BT peer
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`api`、`runtime`、`filesystem`、`network`、`return-value`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：真实BT传输只公布部分piece造成未完成任务；实际目录撤权停机后依据原task/file对象、正确piece内容与独立peer请求记录核对。精确消息反例和源单测不替代安装结果，后者只在配套计划记录
- 超时：`23m`
- 敏感数据：固定生成数据和新域测试账号；日志只含分片/非凭据任务标识，不输出Cookie或JWT

前置条件：

- 整体验收必须显式BT recovery和已有目录/网关环境标记，仅在独立KVM内运行；本机loopback仅执行源协议反例
- 不接公网tracker/peer或webseed，不挂宿主Docker/业务目录，不放宽原资源准入或超时
- 元数据和任务操作经本人认证公共API，恢复页实点；不代表全部Flutter BT控件、公网群集、持续做种或正式发布通过

执行步骤：

- 构造两份固定2MiB私有torrent及实际分片SHA；验证BT握手、元数据交换、范围/消息长度和未知infohash拒绝
- 同一实际用户分别以torrent元数据和magnet创建任务，只有收到两个完整分片后才记录运行/人工暂停状态
- 经真实目录事件停止实例，独立核验两个原文件含两个正确分片但均未完成
- 真实重新认证及确认恢复后保持停止，显式打开才唤醒；继续原active任务，检查已持有分片声明、后续分片和完整内容
- 先验证另一任务暂停状态/进度及实际字节不变，再单独显式继续magnet，验证真实peer元数据及原文件完成
- 保持原延迟撤权通知重试和新旧会话隔离回归，核对十项宿主前后基线及定向清理

可观察断言：

- torrent与magnet都必须取得实际数据，不能只取得元数据、依赖HTTP正文或新建替代任务
- 未完成时原part文件对象和正确分片保留，完成后同一inode提升为最终名且part消失；源端必须在同一新连接请求其余片之前观察到已持有原分片；跨连接拼接、事后HAVE或重新下载原片不能充当该证据
- 私人part/完成文件均保持本人0600，完成不增加group/other读取，现有只读文件的写入失败不得自动chmod重试
- 原手动暂停任务不自动写入或执行，只在独立检查后经本人显式动作继续
- 错误infohash、越界/超大block、重复或畸形bencode拒绝；测试源只有准确既定目标
- 实验只作用于新客户机，失败不能因正常关机或辅助用例通过算成功

反例与故障路径：

- 未知infohash、越界block、畸形/重复元数据、事后分片声明或跨连接拼接、原生完成改宽文件权限、被拒绝的写入自动chmod、只预分配未下载、人工暂停自动继续、文件对象替换及新建任务掩盖恢复

清理：

- 新source随准确客户机项目退出，保留有界日志后回收其独占目录；外层核对VM和端口/磁盘/密钥并记录宿主基线，不操作既有容器

执行入口：

```bash
go test ./internal/runner -count=1 -run '^Test(BTFixtureProtocolAndValidation|BTResumeProofRequiresPriorSameConnectionPieces|BTRecordedRecoveryWitness|GopeedInstalledBTRecovery)$'
```

有效性验证入口：

```bash
go test ./internal/runner -count=1 -run '^Test(BTFixtureProtocolAndValidation|BTResumeProofRequiresPriorSameConnectionPieces|BTRecordedRecoveryWitness|GopeedInstalledBTRecovery)$'
```

## `GPD-T-017` 完成BT持续做种、普通退出与显式停止后的空闲回收

- 级别：`e2e`
- 覆盖需求：`GPD-R-002`、`GPD-R-007`、`GPD-R-015`、`GPD-R-016`、`GPD-R-017`、`GPD-R-025`、`GPD-R-054`
- 需求复核摘要：`sha256:cbf944c82428c4826b7f379a850cdb7c5fd53daab654170cfb952f4ea68c03c5`
- 实现复核摘要：`sha256:5304a296aac02ac0c25ec249cd633b47da2f3285068affa4a55af09cb2e248b3`
- Fixture：nans.lan 新建隔离 KVM、真实AD/Winbind/LLNG/当前官方UI与anasd/Core/systemd hostd；准确source容器通过BT请求并校验用户实际上传
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`api`、`runtime`、`filesystem`、`network`、`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：独立生产源码Pause对照、真实BT数据接收及同客户机另一实际实例的空闲退出三种事实分开核对；缺少原生场景marker会skip，不计运行通过
- 超时：`23m`
- 敏感数据：仅合成临时域和固定数据；不打印原生token/浏览器Cookie，原始IAM诊断仅0600私有证据

前置条件：

- 只接受固定--bt-seeding及既有严格客户机标记、独立Docker作用域和输入摘要；禁止在宿主或已有容器执行
- 隔离夹具关闭第三方 Tracker 订阅与自动更新，只使用本轮私有 Tracker。本次新引擎起初seedKeep=false并保留固定HTTP协议默认；用户在ANAS本人页面先验证有限时条件再选择持续做种；设置和浏览器阶段仍用3600秒idle，之后测试管理员只重启准确网关把观察窗口设为30秒，两个引擎代次不变；不放开用户config写入
- 产品补丁仅扩展本人已认证公共Pause API对准确完成BT上传的处理，不删除记录/文件或把普通进程关闭变为停止做种

执行步骤：

- 只读采集本人引擎在零上传保活和受控接收方取回分片时的资源计数
- 先以固定生产源码反例确认原版完成种子Pause拒绝、补丁接受；检查普通process close保留意图、保存/关闭失败及另一任务不受影响，并关闭重开原生Bolt库核对持久停止
- 原生两用户经官方UI完成HTTP，Alice经本人页面选择停止条件及持续做种，再创建完整BT并普通退出；初始没有接收方请求上传
- 完成浏览器阶段后只按准确控制面容器重启设置30秒观察窗，确认两个引擎代次保持；无浏览器请求超过两个窗口，做种实例保持而仅完成HTTP的对照实例自动停止
- 本轮专用文件标记出现后，接收端用独立节点编号主动连接原下载引擎的固定测试端口，仅限客户机内部网络，逐块请求并逐字校验实际上传，不能以API上传计数代替
- 新真实AD登录后通过本人ANAS页面按钮及确认框调用受限停止接口，确认实际上传停止；原idle worker停止实例而原文件/任务保留

可观察断言：

- 真正done但保留做种的任务在无peer和零上传时不被误判为空闲，独立正向对照证明idle worker确实停止没有后台工作的实例
- 普通退出不能撤销上传；实际BT peer校验收到正确数据且原实例generation不变，不接受只看uploading或速度读数
- 手动停止只关闭准确任务的上传，保留done、task ID和文件；关闭/保存失败不得报告成功，HTTP或其他ID不被影响
- 实际上传停止后才能由原空闲规则回收容器；文件inode、UID/GID、0600及完整字节保持
- 实验及中断只操作准确新客户机，宿主严格基线差异必须保留失败，不能过滤或修复宿主规则来取得通过

反例与故障路径：

- 固定原版完成任务Pause返回task-not-found；错误ID/HTTP/缺少worker/实际Close失败、任务或fetcher状态保存失败不能当成完成停止，异步WaitUpload回调写入失败不能覆盖保守状态，准确选择不能关闭另一种子
- 错误上传块不能计作实际上传；无peer的保留seed不能仅因done或零速停止
- 另一用户也不停止会掩盖未工作idle机制，必须有真实普通HTTP空闲回收对照
- 普通退出错误清除做种意图、手动停止改文件/重建任务、未核验原实例和宿主资源均不通过

清理：

- 只停止本次客户机准确测试unit/容器/owner，关机后定向回收独占磁盘/密钥/端口；保留所有失败与宿主前后原始基线，不操作现有Docker

执行入口：

```bash
go test ./internal/runner -count=1 -run '^Test(BTSeedingPeerVerifiesActualPayload|GopeedInstalledBTSeeding)$'
go test ./modules/gopeed/engine/client ./modules/gopeed/control -count=1 -run '^Test(NativeObservationTracksQueuesExtractionAndZeroPeerSeeding|IdleRequiresAllWorkAndResponsesToEnd)$'
node test-env/playwright/gopeed-bt-seeding.mjs
```

有效性验证入口：

```bash
go test ./internal/runner -race -count=1 -run '^TestBTSeedingPeerVerifiesActualPayload$'
go test ./modules/gopeed/engine/client ./modules/gopeed/control -count=1 -run '^Test(NativeObservationTracksQueuesExtractionAndZeroPeerSeeding|IdleRequiresAllWorkAndResponsesToEnd)$'
```

## `GPD-T-018` 固定引擎实际上传与普通重启及手动停止的持久区别

- 级别：`e2e`
- 覆盖需求：`GPD-R-015`、`GPD-R-017`、`GPD-R-025`、`GPD-R-054`
- 需求复核摘要：`sha256:6f5aa1f69b00f4b6328f0ed3366c90aa145f37bbd84a4019b08a843f4026abdd`
- 实现复核摘要：`sha256:103ccf9aa43e59474ef3f04b03d2ad2c5ae80e575f86f89b7b71939e278cb909`
- Fixture：全新1GiB原生x86客户机中的固定补丁引擎、实际Bolt库和受控BT peer，身份为明确的合成UID，不运行AD/IAM/Core/hostd
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`api`、`runtime`、`filesystem`、`network`、`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：同一固定引擎和原任务依次经历普通停止与显式停止两种顺序，独立peer接收实际BT块；每次重开原生任务库后再观察，文件对象和源容器与初始值比较，不通过内存字段或仅配置值推断
- 超时：`6m`
- 敏感数据：只有固定合成UID和测试API token，无生产账号；错误日志保留客户机0600私有证据，不对外输出token

前置条件：

- 必须显式ANAS_GOPEED_SEED_PERSISTENCE且准确内核/cloud/文件marker匹配，独立Docker data-root；缺少标记skip不算通过
- 物理宿主保留512MiB且不使用swap补预算；本实验小内存不代表缩小完整AD/IAM/UI验收预算或通过其条件
- 输入与当前源码/固定三补丁引擎摘要一致，只有内部网络，无宿主Docker/业务目录挂载或公网peer

执行步骤：

- 以UID20001运行固定Gopeed，下载准确2MiB私有torrent并逐字核验文件内容、属主和0600
- 无peer时由真实原生观察确认保留做种意图，随后受控peer实际接收并逐块校验上传
- 正常停止并启动原容器，原Bolt库重新打开后原task ID/done/进度和上传意图保持，实际peer继续收到新增数据
- 错误task ID的暂停必须失败且不影响原种子，准确原ID的显式暂停才停止上传并保存意图
- 再次正常停止并启动原容器，独立读回Uploading=false，实际peer没有新增上传，原文件inode/权限/内容及源容器保持

可观察断言：

- 持续做种由真实原生意图确认，零peer不是空闲；实际上传由独立peer核验字节，不能只看API计数
- 普通进程停止保留做种意图和原任务；重开原数据库后实际继续上传，不创建替代任务或容器
- 用户明确停止上传的决定在第二次进程重启和数据库重开后仍有效，没有自行恢复上传
- 错误ID拒绝，准确种子保持done状态/下载进度及原文件inode/本人UID/GID/0600，源容器没有被替换或停止
- 实机测试与宿主基线、回收分别通过才报告该限定子集通过；不推导完整认证/真实目录/资源准入或UI验收

反例与故障路径：

- 只检查指针/内存标记不足以证明持久化，必须停止原进程并重新打开原生Bolt后检查行为
- 已完成状态或无peer不能单独使仍需做种的任务空闲，错误ID不能关闭种子
- 手动停止后重开重新上传、文件对象/权限/内容变化、源容器替换或宿主基线不一致均失败

清理：

- 客户机只清理准确测试容器/网络/镜像，外层正常关机定向回收本次覆盖盘/密钥/端口，保留原始宿主前后快照；不操作现有业务容器

执行入口：

```bash
go test ./internal/runner -count=1 -run '^TestGopeedInstalledSeedPersistence$'
```

有效性验证入口：

```bash
go test ./internal/runner -count=1 -run '^TestGopeedInstalledSeedPersistence$'
```

## `GPD-T-019` 本人可见做种设置、完成种子停止与配置保存边界

- 级别：`e2e`
- 覆盖需求：`GPD-R-006`、`GPD-R-010`、`GPD-R-011`、`GPD-R-015`、`GPD-R-016`、`GPD-R-017`、`GPD-R-025`、`GPD-R-054`
- 需求复核摘要：`sha256:5c04b3845531cf9ee1446f40396e60c1a5f4f81709fb4a6853be9b2df2342b41`
- 实现复核摘要：`sha256:6a2b60968faa93f9bdac5b48173b4d297e9fb7d01e49c8d97be5f618f449e525`
- Fixture：本机严格输入/原生Unix客户端/OIDC与生命周期契约，以及 nans.lan 新建隔离 KVM 内真实AD/Winbind、原生LLNG、未修改官方UI和本人ANAS控制页
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`api`、`runtime`、`filesystem`、`network`、`return-value`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：固定原PutConfig在真实失败存储注入时发布新内存值，补丁后旧值保持；实际任务条件和页面停止由生产引擎、可见控件、原生文件及独立BT peer核对，不以JSON字段回显代替上传/停止
- 超时：`23m`
- 敏感数据：合成测试域及固定数据，普通输出仅状态；不记录或输出浏览器Cookie、JWT或原生API token

前置条件：

- 全部安装操作只能在准确新客户机，既有hostd/生命周期/身份/资源证明保持；缺标记会skip，不等于安装通过
- 个人配置只写固定BT三字段，复用原Gopeed存储；官方Flutter字节不变，ANAS同域页面独立提供管理入口
- 原生补丁按固定源码应用；纯源码回归与真实浏览器/peer证据分别记录，未执行的上游全套或发布镜像不算通过

执行步骤：

- 先验证页面与静态资产不唤醒，固定登录返回view不接受外部地址，畸形或无授权写入在Acquire前拒绝
- 验证严格三字段配置保留所有管理员及非做种设置，错误原生写入/读回或取消不得返回成功，Prepare与用户保存共用互斥
- 真实AD登录后的本人页面选择有限时间，实际新magnet完成后开始上传并因启用条件停止，不调用Pause伪造该结果
- 用户页面勾选持续做种，原受控peer/无请求窗口验证保持运行；另一用户设置不变
- 重新登录后用户用可见按钮和确认框停止原done任务，原空闲机制回收而任务/文件对象保持

可观察断言：

- 页面不Acquire且无轮询，用户明确加载/保存/停止才使用本人固定后端；另一用户策略、任务和凭据不暴露或改变
- Origin、会话CSRF、准入恢复和lease取消继续约束新动作；未知重复空值类型/字段或caller主体不能进入原生配置
- 三字段保存不改路径、并发、其他协议或原管理员配置，原config任意写仍拒绝；保存失败不把新内存值伪装为已保存
- 实际新worker采用用户页面选择的条件而非夹具预设持续模式；保存不重配已运行种子或自动继续暂停任务
- 停止按钮只作用本人准确已完成BT，确认后保留done/task ID/file inode/本人0600；后台无上传后才允许空闲停止

反例与故障路径：

- 缺少或错误CSRF、跨源、伪造anchor/backend、额外并发/目录字段、空/重复/大小写JSON、隐式不限时、未知task或HTTP/未完成任务、原生写失败与读回不符、写入中撤权、另一用户任务、原生配置未持久化就发布内存

清理：

- 仅回收本次准确VM/客户机容器和临时盘/密钥/端口，保留宿主严格前后基线和全部失败；不操作已有Docker或业务文件

执行入口：

```bash
go test ./modules/gopeed/auth ./modules/gopeed/engine/client -race -count=1 -run '^Test(Seeding|PersonalSeeding|SeedStop)'
go test ./modules/gopeed/hook -count=1 -run '^TestHookValidationAndCalculationArePureAndReusePolicy$'
go test ./internal/runner -count=1 -run '^TestGopeedInstalledBTSeeding$'
```

有效性验证入口：

```bash
go test ./modules/gopeed/auth ./modules/gopeed/engine/client -race -count=1 -run '^Test(Seeding|PersonalSeeding|SeedStop)'
```

## `GPD-T-020` 真实比率停止与页面设置随原引擎重开保留

- 级别：`e2e`
- 覆盖需求：`GPD-R-015`、`GPD-R-016`、`GPD-R-017`、`GPD-R-025`、`GPD-R-054`
- 需求复核摘要：`sha256:9187c3fb8afe3fcd4d683d61d3399b98b589c4b64e70ac8925b9203b1e167fb4`
- 实现复核摘要：`sha256:c5294b0e3f6043730534d8c8564219764a2c1a62779559ad248bc03dfeba5564`
- Fixture：继承新原生KVM中实际AD/Winbind、LLNG、本人做种页及anasd/Core/systemd hostd；独立固定BT接收方和原生任务库
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`api`、`runtime`、`filesystem`、`network`、`return-value`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：同一原生任务先在256KiB接收门槛保持上传，再释放至0.25并自然停止；独立接收记录和原生状态双重核对，两个实际重启排除仅内存保留设置/停止状态
- 超时：`23m`
- 敏感数据：仅新建合成域和固定数据；精确原生API token只在测试进程和私有socket使用，不记录/输出浏览器Cookie或凭据

前置条件：

- 仅准确新客户机与独立Docker/data-root，原预算及宿主前后保护不变；缺少fixture标记skip不算通过
- 页面真实保存keep=false/ratio=0.25/seconds=0并手动停止原连续种子，旧空闲对照仍须通过
- 后续新torrent创建是准确原生Unix API探针而非官方Flutter控件声明，原配置/任务库不直接编辑

执行步骤：

- 原idle停止后由受管API启动相同容器，核对三字段及原任务停止状态来自原生库
- 实际下载新2MiB固定私有torrent，关闭时间条件时无接收方仍保持上传意图
- 接收方全连接共享256KiB门槛，核对实际内容、原生0.125比率及仍在上传
- 释放固定marker后实际收到至少512KiB，自然达到0.25后停止上传，引擎代次不变且无Pause调用
- 正常停止和再次重开原容器/数据库，完整配置及原任务状态保持，独立peer无新增上传，所有原文件对象和另一用户不变

可观察断言：

- 同一已认证人员在页面选择的ratio/seconds在原进程停止并重开后仍一致，不通过测试改配置或新增副本伪造
- 实际0.125低于目标时不会因无新字节停止，解除接收方门槛后独立已验证字节和原生比率同时证明达到0.25
- 比率任务始终同一ID/done/进度，停止上传时原引擎仍运行且代次不变；不得以Pause、进程停止或source重启冒充
- 再重开原生库仍不恢复旧上传，配置完整语义及原文件inode/真实UID/GID/0600/内容保持，另一用户状态不变

反例与故障路径：

- 只记录请求、缺少握手、迟到请求、重复回执、跨连接匹配、错误数据、错位/长度、截断/过大记录均不得计为真实比率字节
- 多连接不得倍增低于阈值的接收预算，取消必须终止等待；释放marker不能绕过取消
- 时间条件未禁用、低于阈值自行停止、管理停止伪装或重启后恢复上传均失败
- 正常退出须真实子进程Wait成功，超时/非零/信号失败/关闭通道或先发生的guard故障不能因后来的停止信号而成为成功

清理：

- 仅回收本次准确客户机与覆盖盘/密钥/端口，保留宿主十项严格基线和所有失败；不操作现有容器或业务文件

执行入口：

```bash
go test ./internal/runtimeguard -race -count=1 -run '^Test(RequestedShutdown|PayloadExit)'
go test ./internal/runner -race -count=1 -run '^Test(BTRatio|BTSeedingPeer)'
go test ./internal/runner -count=1 -run '^TestGopeedInstalledBTSeeding$'
```

有效性验证入口：

```bash
go test ./internal/runner -race -count=1 -run '^TestBTRatio'
```

## `GPD-T-021` 宿主双人带宽饱和与文件正文限速（2026-11-22 随宿主限速删除退役）

- 状态：已废弃；替代用例：`GPD-T-002`

## `GPD-T-022` 原生BT校验和文件提交前不得发布完成

- 级别：`contract`
- 覆盖需求：`GPD-R-002`、`GPD-R-015`、`GPD-R-017`、`GPD-R-025`
- 需求复核摘要：`sha256:55f7245ebbe6d1f5d686920418fba45d9a686acb48dd48704a31ac67ac2e883e`
- 实现复核摘要：`sha256:87fdfb6e69ae58949440255a827050ceb11fef39b905df396fdfe6fab49533f1`
- Fixture：显式隔离固定Gopeed构建树、实际anacrolix库和file storage，唯一回环peer；只将最后分片MarkComplete阻塞在测试通道
- 目标能力：`go`、`filesystem`、`network`、`process`
- Oracle 来源：`runtime`、`filesystem`、`network`、`return-value`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：原生网络下载和存储仍是真实实现，唯一注入为末片提交通道；原版误报完成而修复版拒绝，释放后文件内容与完成状态均正确
- 超时：`2m`
- 敏感数据：只生成固定字节和临时目录，记录布尔状态与有限协议计数，不涉及用户凭据或生产数据

前置条件：

- ANAS_GOPEED_COMPLETION_SOURCE必须为已备妥的离线临时源树，拒绝共享模块缓存、未知源摘要和任意附加参数
- 原包Fetcher.isDone、原生校验与part提升仍执行，不复制一份生产判定逻辑代替
- 独立源仅回环TCP，DHT/PEX/tracker/UPnP/uTP/IPv6/webseed关闭，不连接公网

执行步骤：

- 在原固定源执行相同探针，真实载荷全部收到而最后存储提交被阻止，必须复现原生误报完成的准确反例
- 对修复源保持同一阻塞条件，核对part存在、最终名不存在且不得完成
- 释放MarkComplete，独立等候原生分片确认而非等待被测返回值，最终同名文件内容正确后生产判定才为完成
- 执行竞态检测；中断与异常准备不能被记为正确的产品反例

可观察断言：

- 已收到的字节不能代替原生hash完成和storage提交，part未提升时生产完成状态必须为false
- 提交之后生产完成状态和真实最终文件内容同时正确，不靠固定延时掩盖竞态
- 原版反例必须命中准确误报而不是握手准备失败、panic或数据竞态；修复源须通过同一测试
- 不修改共享Go缓存、产品状态、真实用户文件或其他源码，临时测试文件仅由该次执行独占创建并回收

反例与故障路径：

- 原版收到数据便报完成、MarkComplete尚被阻塞、part存在但最终文件缺失、非固定源摘要、共享缓存路径、握手未建立、意外panic或DATA RACE

清理：

- 关闭准确回环listener/client及原生storage，移除独占临时测试文件，保留编译/原失败/修复日志，不编辑缓存或用户文件

执行入口：

```bash
python3 test-env/fixtures/file-access-install/verify-gopeed-completion.py
python3 test-env/fixtures/file-access-install/verify-gopeed-completion.py --original-counterexample
```

有效性验证入口：

```bash
python3 test-env/fixtures/file-access-install/verify-gopeed-completion.py --original-counterexample
```

## `GPD-T-023` 共享限流后端故障与管理员恢复（2026-11-22 随宿主限速删除退役）

- 状态：已废弃；替代用例：`GPD-T-002`

## `GPD-T-024` 已发布额度的旧策略拒绝与重新准入（2026-11-22 随宿主限速删除退役）

- 状态：已废弃；替代用例：`GPD-T-002`

## `GPD-T-025` 真实配置计划绑定与受管实例apply前置保护

- 级别：`e2e`
- 覆盖需求：`GPD-R-025`、`GPD-R-048`、`GPD-R-054`
- 需求复核摘要：`sha256:7085bf3b19b61b06cc21e394986a40c100954f0f902f7418c827055f68b8bc18`
- 实现复核摘要：`sha256:4080f12ceda201dd260bfb0182c705936239fcc57ab7f0a59080fa4804e6e1fb`
- Fixture：本机真实配置交易/计划/公共Apply边界与记录命令的Docker反例；另在新nans客户机运行真实AD/LLNG/官方UI双用户和实际Docker状态
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`api`、`runtime`、`filesystem`、`return-value`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：单元反例以固定Docker观测与命令记录验证无写操作，实机以原浏览器任务/实际容器状态和文件构成独立正控；固定候选仅用于调用真实Apply拒绝，不冒称由Web完整发布
- 超时：`20m`
- 敏感数据：合成测试域、稳定不透明ID和固定文件；计划不输出路径/原配置，检查点只固定模式/序号/固定错误码，无token或Cookie

前置条件：

- 原需求不改变；此用例只证明计划确认和变更前拒绝，不代表个人策略选择性应用或候选完整成功发布
- 实机只接受固定--apply-preflight及新客户机的kernel/cloud标记、准确私有Docker与已核验输入；物理宿主不接受故障操作

执行步骤：

- 经真实Web共享应用层PutConfig及CLI config set --defer提交配置，核对原计划失效与运行部署不被隐式切换
- 真实CLI和HTTP计划投影已有module_plans，包含条件性停机前置说明、当前登记范围与前驱摘要，不输出宿主路径或凭据
- 注入运行/暂停/重启中、退出但PID非0、缺失或null PID、外来归属、歧义对象、无效JSON与查询失败，执行生产只读前置判据
- 实际公共Apply对ready候选和snapshot/allow-risky均须在停止或快照前拒绝活跃实例，完整未变Module不被查询或停止
- 新客户机两用户经真实官方UI下载，再由原UID1000协调器调用公共Apply；两人运行及仅另一人运行时均拒绝，所有原对象与任务保持
- 两人均由服务API显式停止后，只执行实际停止前置正控，不将其记为完整apply成功；原文件身份和内容保持

可观察断言：

- 计划不假称进程已停；配置validator或前驱登记范围变化须使确认digest失效，CLI与HTTP保留同一条件元数据
- 活跃或不确定的受管状态不进入快照/before_stop/Compose down，allow-risky不是停止其他用户的许可
- 只有准确身份、配置hash及显式PID0和created/exited才可通过，成功查询确认无对象与查询失败不能混同
- 未变Module保持原活动状态；整个部署需静默快照时仍需先显式停止所有受管写入者
- 实机两次拒绝保持原容器ID/PID/StartedAt/RestartCount、原浏览器task ID与文件inode/UID/GID/0600/内容，candidate仍ready而非active

反例与故障路径：

- 过期配置确认、前驱登记变化、仅另一用户仍运行、暂停/重启中、退出却PID非0、缺失PID、null PID、外来归属、重复对象、坏JSON、查询失败、allow-risky或snapshot绕过

清理：

- 原始失败与前后宿主基线独立保存，只回收准确新VM/覆盖盘/密钥/转发，不改现有业务服务或用过滤差异制造通过

执行入口：

```bash
go test ./internal/runner -race -count=1 -run '^TestManaged(Apply|ConfigCommit)'
go test ./internal/api/httpapi -race -count=1 -run '^TestDeploymentHTTPPreservesManagedStopCondition$'
go test ./internal/runner -count=1 -run '^TestGopeedInstalledApplyPreflight$'
```

有效性验证入口：

```bash
go test ./internal/runner -race -count=1 -run '^TestManagedApply'
go test ./internal/runner -count=1 -run '^TestGopeedInstalledApplyPreflight$'
```

## `GPD-T-026` 封存候选真实物化激活与引擎限速

- 级别：`e2e`
- 覆盖需求：`GPD-R-025`、`GPD-R-048`、`GPD-R-054`
- 需求复核摘要：`sha256:7085bf3b19b61b06cc21e394986a40c100954f0f902f7418c827055f68b8bc18`
- 实现复核摘要：`sha256:e927f7ee4257158f04f5b6305332b92bd0bb4b3ace259fc23a7057f0ab8662d0`
- Fixture：新KVM客户机内真实AD/LLNG/官方UI及Core/materializer/hostd；明确使用固定网络的fixture Module renderer而非正式发布包
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`api`、`runtime`、`filesystem`、`network`、`return-value`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：独立mode/文件对象反例调用真实读取边界；实机必须完成两次真实物化激活并独立核对隔离和引擎速度，新任务正文与原对象构成正控，不用手工manifest覆盖冒充发布
- 超时：`20m`
- 敏感数据：固定合成身份和私有fixture凭据不写普通日志；仅保留布尔结论、模式和摘要，原始私有报告在Git外

前置条件：

- 仅明确的--apply-publish新客户机及独占Docker，输入SHA和物理宿主十项基线保持
- 可变active文件0600与封存manifest/env0400分别校验，不通过改回可写规避发布问题

执行步骤：

- 原生校验sealed0400和mutable0600的正控与错误权限、owner、链接、尺寸反例
- 真实官方UI创建两名用户任务后，核对引擎下载和上传上限，双流超额供给，按完成字节差测量收敛和个人上限恢复
- 显式停止两个引擎
- 真实config import和lock建立fixture bundle，从生产Plan/materialize/seal/Apply激活第一代
- CLI config set --defer改变可用空间下限并实际发布第二代，旧部署和失效代次不得授权启动
- 两代重新准入后读取原task并创建新HTTP下载，核对原文件对象、属主和0600及另一Module运行代次

可观察断言：

- frozen输入准确0400、可变状态准确0600，owner/nlink/命名对象/尺寸仍必须符合，不改变原权限
- 运行时只读核验不替换部署者的资源记录，UID/inode/0600/内容保持，当前身份/组/source/对象变化仍拒绝
- 两个成功deployment由真实物化及激活形成，不覆写旧manifest或伪造active成功状态
- 旧部署和已变更的实例代次拒绝启动，当前部署通过隔离校验后按需启动
- 原任务ID、进度及用途文件inode/真实UID/GID/0600/内容保持，第二代rate-only更新不重启独立Provider

反例与故障路径：

- 真实大写时间戳部署ID错误拒绝、部署ID路径或控制字符、封存文件可写、可变状态错误mode、组或其他人可读、执行位、symlink、hardlink、错误owner、超限文件、旧deployment、旧内核限额、隐式启动、文件或其他Module变化

清理：

- 仅回收准确本次VM/磁盘/密钥/端口并保存失败与原始报告，不修改物理宿主现有Docker或网络

执行入口：

```bash
go test ./internal/hostaction -count=1 -run '^TestRuntime(ScopeDistinguishesSealedArtifactAndMutableState|SealedReadRetainsObjectAndOwnerGuards)$'
go test ./internal/runner -race -count=1 -run '^Test(FileRuntimeVerification|FileReadOnlyObservation)'
go test ./internal/runner -count=1 -run '^TestGopeedInstalledApplyPublish$'
```

有效性验证入口：

```bash
go test ./internal/hostaction -count=1 -run '^TestRuntime(ScopeDistinguishesSealedArtifactAndMutableState|SealedReadRetainsObjectAndOwnerGuards)$'
```

## `GPD-T-027` 正式Gopeed声明与Hook经Core物化发布及受管重新准入

- 级别：`e2e`
- 覆盖需求：`GPD-R-020`、`GPD-R-021`、`GPD-R-025`、`GPD-R-048`、`GPD-R-054`
- 需求复核摘要：`sha256:e0489bd543fa3b76f8abd630b14bcf21e26278cf8c7fb919ec8d8b80ffc3082d`
- 实现复核摘要：`sha256:2ad4e60b8e8d77d0ef42db73382af04f0be300234657b622614bd3e83b104f54`
- Fixture：新KVM客户机内正式Gopeed manifest/Hook原字节及真实Core/文件Provider/hostd；依赖Module端点元数据与启动OIDC发现为固定替身，不签发token，运行镜像为当前制品离线组装
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`api`、`runtime`、`filesystem`、`network`、`return-value`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：原正式声明丢弃ANAS_DEPLOYMENT_ID的失败与精确consumes修复构成反例；实机核对真实封存Hook及两代原任务/正文，不用手写渲染器或active标志替代发布
- 超时：`20m`
- 敏感数据：固定合成域及已有测试绑定不公开，日志只记录阶段/布尔值/制品摘要，不输出完整配置、Cookie或token

前置条件：

- 固定--formal-hook及已标记新客户机，使用独占Docker根；两次真实发布前均显式停止全部受影响写入者
- 初始真实AD/LLNG/官方UI与新正式Hook控制面启动分开核验，不将新域名登录、完整发行镜像或个人选择性apply记为已完成

执行步骤：

- 读取正式module.yml经过Core.scopedEnv，确认必需部署ID与TLS/IAM字段保留而无关runner私有参数被过滤
- 初始登记为空，两用户通过真实目录及官方UI首次开通和建立原任务，验证不同的实例编号和令牌摘要
- 复制正式Gopeed Module和当前Hook二进制，不改其渲染输出，经真实Config/Plan/materialize/seal/Apply发布第一代
- 按需唤醒，两人读取原任务并完成新下载，核对个人上下行限速和真实双人下载超额后的收敛
- 实际CLI config set --defer改变可用空间下限，再发布第二代，旧部署请求和失效代次的启动必须拒绝
- 每代逐字比对封存manifest与Hook，检查实际正式gateway健康与只读受限配置，核对六份文件和Provider归属记录保留

可观察断言：

- 缺少部署ID的实际作用域反例必须失败，补声明不放开无关runner字段
- 封存正式module.yml和Hook可执行文件与输入逐字一致，生成的用途/实例/策略/Compose由该Hook执行而非测试替代
- Apply不能隐式启动引擎，当前授权和网络隔离核验后才可就绪
- 每代实际gateway健康且非privileged/只读根，原任务和新HTTP正文实际可用
- 六份文件对象、实际身份/0600/内容以及Home claim保持，第二代可用空间下限变更不重启文件Provider，root核验不改写部署者记录

反例与故障路径：

- 缺失部署ID声明、无关runner字段泄漏、Module或Hook替换、旧部署、失效代次、隐式启动、控制面不健康、原任务或文件变化、Provider重启

清理：

- 逐轮保存原始失败与宿主前后基线，仅回收准确新VM/磁盘/密钥/监听，不操作物理宿主业务Docker或网络

执行入口：

```bash
go test ./internal/runner -race -count=1 -run '^TestGopeedModuleClaimsRequiredRuntimeInputs$'
go test ./internal/runner -count=1 -run '^TestGopeedInstalledFormalHookPublish$'
```

有效性验证入口：

```bash
go test ./internal/runner -count=1 -run '^TestGopeedModuleClaimsRequiredRuntimeInputs$'
```

## `GPD-T-028` 单用户策略选择性发布、无变化应用及双制品升级断电恢复

- 级别：`e2e`
- 覆盖需求：`GPD-R-025`、`GPD-R-031`、`GPD-R-032`、`GPD-R-048`、`GPD-R-054`
- 需求复核摘要：`sha256:543d35372b5110abb9de33a3d9d05d4adc923f2390a885c524444f7df19de878`
- 实现复核摘要：`sha256:3d5721c8c42a3d9689a4716e4e0d9d5c96d0d44f536f5d268c0a6684b3c2d831`
- Fixture：新隔离Linux客户机中正式Gopeed Module/Hook与真实Core/hostd、实际Samba身份及HTTP正文；IAM/代理依赖元数据仍为明确替身
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`api`、`runtime`、`filesystem`、`network`、`return-value`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：独立负例调用生产比较/内核更新边界；实机持续读取原Unix API及实际容器/receipt，最终完整正文校验，不能以新容器或新任务冒充无中断
- 超时：`20m`
- 敏感数据：合成测试域与固定正文；只报告阶段和布尔结果及摘要，不输出token、Cookie或完整运行配置

前置条件：

- 只接受固定--selective或--selective-power及标记的新客户机、独占Docker、核验输入SHA，物理宿主十项基线不变
- 不增加用户操作权限、旧布局兼容或后台任务复制，不把初始登录等同于新正式入口登录

执行步骤：

- 验证Hook本人有效策略摘要与稳定绑定，Core独立核对网络/服务/env/文件意图/Provider及共享上限
- 正式 Hook 两次发布并核验动态登记和独立令牌后，让 Bob 持续下载 128 MiB 固定正文
- 两人运行时将开通与运行上限同时降为一，再单独将运行上限降为一，要求发布拒绝且不切换活动部署
- 通过配置命令拒绝重复身份、零任务数和未知覆盖字段，逐次确认配置未变。成功发布后改策略记录名，复核两人编号、令牌摘要与容器不变
- 改Alice策略但未显式停她时必须拒绝且不修改两名用户对象；只停Alice后发布，Bob继续原任务
- 验证旧部署拒绝Alice启动，重新核验后按需启动；宿主不再有个人限速规则
- Alice执行新下载，重复无变化apply保持两引擎，旧受保护receipt和Bob原任务持续有效
- 完成Bob全部正文逐字验证，核对owner/0600、容器代次及原任务文件，定向停止并回收新VM
- 独立断电场景使用两套原始镜像与对应 Hook。两人任务完成并显式停机后，记录实例、令牌摘要、任务、文件对象和旁观容器，切换到新版包
- 在旧服务停止、新服务启动前等待，外部仅通过已核验名称的本次客户机专用 QMP 退出虚拟机。以同一磁盘重新启动，核对新启动编号和原活动部署，按原工作区身份重试 apply
- 重启后核验新网关、两个引擎的实际镜像 ID、原任务与用户文件，以及其他模块和旁观容器归属。只中止进程、重建磁盘或仅改标签不能计入通过

可观察断言：

- 改变者必须明确停止，旁观者的容器ID/PID/启动时间/重启次数、API task及单调进度保持
- 保留只来自已核验封存来源，未知/改变网络、env、文件意图、Provider、共享上限或代码不能沿用原授权
- 原root receipt、应用配置inode/owner/0600/字节不改，身份和目录仍实时复核
- 管理员准备不改动旁观者的隔离规则；新策略准备完成前改变者不能启动
- 无变化apply不重启两引擎，最终128MiB正文逐字正确且真实属主与私有权限保持
- 断电后原实例编号与令牌、原任务 ID、文件 inode、UID/GID、权限与摘要保持；升级不能替换其他模块容器。断电导致的客户机进程重启不等同于替换容器

反例与故障路径：

- 改变者仍运行、共享额度变化、Provider变化、绑定/文件意图变化、镜像或Hook变化、网络/env偏离、外部配置、旧子类额度、未分类直通、其他子类偏离、旧代次请求、原任务中断或进度回退

清理：

- 保留每轮失败和物理宿主原始基线，仅回收准确新VM、覆盖盘、密钥、进程和监听，不修改既有业务

执行入口：

```bash
go test ./internal/deployment ./modules/gopeed/hook -race -count=1 -run '^Test(InstanceLimitProofScope|ManagedConfigurationDigestsClosed|HookSelectivePolicyDigests)$'
go test ./internal/runner -race -count=1 -run '^TestSelective'
go test ./internal/hostaction -count=1 -run '^TestRuntimeFenceMatchesInstancePolicy$'
go test ./internal/runtimelimits -race -count=1 -run '^TestIsolationPrefixesIgnoreOnlyAlreadyDeniedHostAddresses$'
go test ./internal/runner -count=1 -run '^TestGopeedInstalledSelectiveApply$'
```

有效性验证入口：

```bash
go test ./internal/runner -race -count=1 -run '^TestSelectiveComparison'
```

## `GPD-T-029` 正式发布后新入口的真实LLNG登录与双向退出

- 级别：`e2e`
- 覆盖需求：`GPD-R-004`、`GPD-R-006`、`GPD-R-007`、`GPD-R-008`、`GPD-R-010`、`GPD-R-011`、`GPD-R-013`、`GPD-R-021`、`GPD-R-048`、`GPD-R-049`、`GPD-R-054`
- 需求复核摘要：`sha256:671a8b82047aba9b058faa2ffe5d07514404af0061a79db3d4c4b7f489cdfeba`
- 实现复核摘要：`sha256:d013fd33f46e5478c28a9fc1bffe8a119c771acdb3ac9b677e0b690008770aa3`
- Fixture：nans新标记KVM客户机、正式Gopeed Module/Hook两代Core发布、独立真实LLNG2.23.4和AD；TLS传输及依赖声明仍为固定fixture，不等于完整Traefik或IAM发行安装
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`、`browser`
- Oracle 来源：`ui`、`api`、`filesystem`、`runtime`、`network`、`report`
- 有效性证明：`fault-injection`
- 有效性证据：测试只退出真实IAM会话，原应用页及cookie保持，旧访问由401证明backchannel实际生效，另一用户同时可读构成正控；实际磁盘内容/UID与认证取回相互验证
- 超时：`20m`
- 敏感数据：固定合成测试账号，原生私密日志仅Git外0600；浏览器不留完整URL查询、Cookie、JWT或私钥，只保留布尔断言及受限阶段信息

前置条件：

- 仅固定--formal-origin及客户机kernel/cloud标记，独占Docker与SSH SOCKS到该客户机，物理宿主十项基线不得变化
- 保留服务端TLS证书核验；浏览器仅信任本轮准确SPKI，不通过模拟OIDC发现、token、JWKS或注销响应获得通过

执行步骤：

- 模拟管理员在控制面初始化后启停实例，首次唤醒须重新观察准确代次；观察不可用拒绝，外部已运行实例不重复start
- 初始双用户真实AD登录与官方UI建任务后，实际Module和Hook从Config/Plan/materialize/seal/Apply完成两代发布
- 独立原生LLNG使用新issuer和正式Hook产生的callback，真实AD认证及PKCE令牌交换，准确新域名进入发布后的控制面
- 显式停止两引擎后，让两个普通用户经新入口唤醒本人实例并使用官方UI创建HTTP下载
- 从本人认证文件路径取回正文，与完整固定内容及真实UID/GID/0600交叉核验；跨用户任务/文件和管理配置写入拒绝
- 直接在IAM退出Bob，保留原应用页和cookie，等待真实签名backchannel使其访问拒绝，同时Alice保持访问
- Alice从应用发起标准退出并完成原生确认，旧应用访问拒绝，重新登录须回到真实IAM交互；两引擎保持Ready

可观察断言：

- 冷启动先核对一次真实状态，不能使用控制面初始化时的过期停止代次；稳定请求与原生健康等待不反复轮询宿主，未知启动结果不能盲目重放
- 新origin不是初始手工网关，实际封存Module/Hook/正式控制面不替换，初始登录不能代替发布后认证
- 原生token与JWKS成功响应及至少一次真实backchannel确认，测试不签发替代令牌或直接改写应用会话
- 匿名UI资产/API/文件均拒绝，跨用户task与正文及直接管理设置不可访问，浏览器不出现实例token
- 两个新文件实际内容、真实身份和0600正确，官方UI核心资源逐字hash匹配固定上游
- IAM退出只撤销匹配用户，应用退出同时移除应用/IAM访问；普通退出后两个实际引擎仍Ready且文件保持

反例与故障路径：

- 匿名资产/API/文件、跨用户任务和正文、管理设置直写、错误回调或TLS、后台凭据泄漏、真实IAM退出未撤会话、误停另一用户或后台引擎

清理：

- 所有AD和网络写入仅在本次新VM，逐轮保存失败/源码/制品摘要和严格宿主基线，独立回收准确VM盘密钥进程监听，不改现有业务

执行入口：

```bash
go test ./internal/userinstance/control -race -count=1 -run '^TestLifecycleObservesExternalGenerationBeforeWake$'
go test ./internal/runner -count=1 -run '^TestGopeedInstalledFormalOrigin$'
node test-env/playwright/gopeed-published-origin.mjs
```

有效性验证入口：

```bash
go test ./internal/runner -count=1 -run '^TestGopeedInstalledFormalOrigin$'
```

## `GPD-T-030` 原始Gopeed与认证代理发行Dockerfile的隔离原生构建

- 级别：`e2e`
- 覆盖需求：`GPD-R-002`、`GPD-R-052`、`GPD-R-053`、`GPD-R-054`
- 需求复核摘要：`sha256:03b9dbdbbe4ab01f6cb13d5c9702eec7cbcac9937f5a089344c603b028439e07`
- 实现复核摘要：`sha256:6b111d674035a509af4ff96af4d0d8390ffadd56b652ea6c1e865457b2c136a6`
- Fixture：用户授权nans的新标记AMD64 KVM客户机、独占Docker与固定BuildKit、原始源码上下文；构建公网HTTP(S)只在客户机出站，宿主既有资源不变
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`runtime`、`filesystem`、`network`、`return-value`、`report`
- 有效性证明：`fault-injection`
- 有效性证据：源guard仅说明必需保护不丢失；完整通过另须实际Dockerfile日志、镜像ID/元数据、版本命令及原始源摘要，任何未执行stage均阻止通过
- 超时：`60m`
- 敏感数据：无业务凭据或用户文件，匿名公共依赖下载；所有原始日志Git外，镜像与源码摘要不包含认证会话

前置条件：

- 外层核验物理宿主基线与内存保留，内层同时核对root、原生架构、cloud/kernel标记、空/fixture与独占Docker socket、完整输入SHA
- 不向用户宿主安装builder或操作现有Docker，不挂载宿主业务目录和凭据，不把镜像构建通过等同正式Module组合安装

执行步骤：

- 源码与固定构建器校验通过后，在独立客户机限制出站目的和端口，启动/fixture下独占builder与Docker
- 逐个执行未改写stage的Traefik、LLNG与Gopeed原Dockerfile，保存全部步骤与实际构建元数据
- Gopeed固定源码与补丁、Flutter UI和所有当前Go程序真实编译；LLNG固定包与当前入口插件、Traefik版本与入口逐项核对
- 导出镜像归档并核对架构、入口、非root Gopeed执行配置、许可证和补丁来源，执行实际固定版本命令
- 返回原始制品/日志/摘要，正常关机，独立核对宿主基线与本次盘密钥进程监听零残留

可观察断言：

- 不能用docker import、旧编译程序、改写Dockerfile或跳过Flutter阶段代替发行构建
- 新客户机是唯一Docker/网络规则写入作用域，任意宿主对象不能进入输入与清理名单
- 三镜像真实构建后实际版本、架构、原入口、代码/补丁/许可证来源与固定需求一致
- failed或缺少阶段/制品/检查不记通过；只构建AMD64不宣称ARM64或完整登录组合完成

反例与故障路径：

- 无客户机标记、错误架构、已有fixture或Docker socket、输入或BuildKit摘要错误、下载/构建失败、缺少镜像、错误入口或版本、制品来源不符、宿主基线变化

清理：

- 构建器及Docker进程仅在客户机，外层逐轮正常关机并独立核对准确VM盘密钥进程端口；公共制品/输入和报告保留

执行入口：

```bash
go test ./modules/gopeed/service -race -count=1 -run '^TestReleaseBuildFixtureRequiresNewGuestAndOriginalDockerfiles$'
python3 test-env/fixtures/file-access-install/release_build_dns_test.py
python3 test-env/fixtures/file-access-install/verify-release-proxy.py
python3 test-env/fixtures/file-access-install/verify-release-engine.py
bash test-env/fixtures/file-access-install/native-gopeed-release-guest.sh
bash test-env/fixtures/file-access-install/native-gopeed-release-check-guest.sh
```

有效性验证入口：

```bash
go test ./modules/gopeed/service -count=1 -run '^TestReleaseBuildFixtureRequiresNewGuestAndOriginalDockerfiles$'
```

## `GPD-T-031` 原发行Hook和Compose的代理数据库IAM接线与真实OIDC

- 级别：`e2e`
- 覆盖需求：`GPD-R-004`、`GPD-R-053`、`GPD-R-054`
- 需求复核摘要：`sha256:5259799694155d2ba856ea99cde650b9938e8f9fc679ed3c5a04d495b0f24a01`
- 实现复核摘要：`sha256:bebfa17487bd639c98ca9258ebe9bff22e5067cac5e8ac27ebc143ec16407ee7`
- Fixture：新标记AMD64客户机、已核验原始发行镜像及实际Hook/Compose/入口、原PostgreSQL资源Provider和新Samba测试域；生命周期输入仍由fixture协调，不是Core安装器或Gopeed应用会话验收
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`runtime`、`filesystem`、`network`、`api`、`report`、`return-value`
- 有效性证明：`fault-injection`
- 有效性证据：独立输入测试只验证fixture拒绝边界；真实验收另需原镜像入口、实际DB/AD、原生token签名及重启前后对象和会话。没有用预签名ID token或配置回显代替认证
- 超时：`20m`
- 敏感数据：仅新测试域与合成数据库凭据，原始命令输出保存在Git外0600，不打印密码、私钥、ID token或授权码

前置条件：

- root/cloud/kernel标记与新fixture/Docker根全部成立，原发行镜像归档及image ID必须准确核对，客户机断公网
- 不改写正式Compose或Hook输出，不手工预置LLNG原生RP配置，不修改物理宿主业务数据库、DNS、信任或网络

执行步骤：

- 原发行Traefik入口发布本次测试证书，使用原Compose的Docker provider和准确路由接入LLNG
- 原PostgreSQL Hook和入口启动独立数据库，原Provider创建普通应用角色/库并从真实应用连接复核
- 实际Gopeed calculate输出通用OIDC声明，再由正式LLNG Hook及原启动配置器建立PKCE RP和目录anchor规则
- 通过严格CA与主机名TLS访问实际代理，读取原生发现、公钥及真实DB表，核对注册映射与LDAP严格校验
- 两个独立原生会话经真实AD密码认证取得authorization code，PKCE兑换并用真实JWKS公钥验证RSA签名和issuer/audience/nonce/subject/expiry
- 确认LLNG实际停止后重启同一容器，原会话prompt=none仍可获取有效令牌，数据库和代理代次保持

可观察断言：

- 原Module/Compose字节不改变，实际镜像ID和原入口保持，非Core协调器不能被表述为正式Config/Plan/Apply安装验收
- 数据库资源来自原Provider，真实ordinary角色可连且会话表由LLNG原入口生成，不能用假DB或文件会话替代
- 发现及token均由实际原生LLNG提供，不能由测试签发；严格CA/SNI、真实签名和全部身份声明核对不可跳过
- 重启后仍使用同一LLNG容器及原生数据库会话，代理与数据库不重启，不用新密码登录冒充会话保持
- 无标记、错误制品、命令失败或缺失检查不算通过，逐轮严格宿主基线与准确回收证据必须独立保存

反例与故障路径：

- 非root调用、未标记或已有工作区、归档或镜像ID变化、Compose或Module改写、环境插值损坏、原生注册或证书偏离、签名或身份错误、会话丢失、其他服务重启、宿主基线变化

清理：

- 只在新客户机回收本次Compose/DC/网络和临时密钥，恢复guest自身转发值；外层独立核对原宿主十项基线并清理本次VM盘密钥进程监听，保留原始失败

执行入口：

```bash
python3 test-env/fixtures/file-access-install/release_identity_fixture_test.py
bash test-env/fixtures/file-access-install/native-gopeed-identity-release-guest.sh
```

有效性验证入口：

```bash
python3 test-env/fixtures/file-access-install/release_identity_fixture_test.py
```

## `GPD-T-032` 原发行代理数据库IAM和Gopeed的同一Core发布与浏览器应用链路

- 级别：`e2e`
- 覆盖需求：`GPD-R-004`、`GPD-R-006`、`GPD-R-007`、`GPD-R-008`、`GPD-R-010`、`GPD-R-011`、`GPD-R-013`、`GPD-R-021`、`GPD-R-048`、`GPD-R-049`、`GPD-R-053`、`GPD-R-054`
- 需求复核摘要：`sha256:6e1b07f98cc160aef78eb9b48c1d2dbdf72943c219937810d0246cbb95523a3a`
- 实现复核摘要：`sha256:7bdca34f3206fe35efdb78a1f969c14698f68b8c2392cc83ea736f41c452845a`
- Fixture：新标记nans客户机和准确原发行镜像，真实Core发布四个Module、原数据库Provider与原生IAM；测试AD/证书bootstrap和Core loopback适配明确保留，非全套发行安装
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`network`、`browser`
- Oracle 来源：`ui`、`api`、`runtime`、`filesystem`、`network`、`report`
- 有效性证明：`fault-injection`
- 有效性证据：同一VM真实发布/文件与原生浏览器断言，匿名及跨用户负例、旧部署/失效代次拒绝及退出正控共同观察；原始报告不足或缺失检查均阻止通过
- 超时：`20m`
- 敏感数据：固定新测试域，所有私密日志Git外0600；不输出完整配置、Cookie、授权码、JWT或业务凭据

前置条件：

- 仅固定release-stack分支和准确新客户机，独占Docker根、image ID与归档摘要、私有凭据、前后十项宿主基线
- 不覆盖发行镜像为scratch制品，不改写正式Module或Compose，不向物理宿主安装代理或改DNS/信任

执行步骤：

- 使用原AD与Winbind取得两用户原下载后，由真实Config/Plan/materialize/seal/Apply统一发布Gopeed/Traefik/PostgreSQL/LLNG两代
- 核对封存Module/Hook与原输入、真实容器image ID，数据库资源由Core调用原Provider，LLNG原入口生成注册和会话存储
- 双人超额供给核对个人上限、总速收敛和恢复，停止两引擎后由两个普通用户在新域名经原Traefik和真实LLNG/AD认证并唤醒本人实例
- 官方重建UI创建HTTP下载并取回完整文件，独立磁盘属主/权限/正文核对；匿名和跨用户访问拒绝
- 直接IAM退出和应用发起退出分别撤销旧访问，另一用户与后台引擎保持，实际代理日志交叉核对成功令牌/公钥/后端注销路径
- 管理列表扩展在双用户开通后使用隔离隧道和客户机证书公钥摘要，核对 anasd 返回的两位所有者与页面一致。仅 --public-owner 新客户机启用管理写入，验证停止、收紧和解除策略、禁用与启用，再输入完整编号删除 Alice 的测试实例，核对重新开通和下载保留
- 保存当前来源/制品/失败与回收原始证明，确认测试VM零残留、物理宿主十项状态保持

可观察断言：

- 四个原Module在同一真实Core发布，不用手工写active或固定Hook响应替代实际代理/IAM/数据库/Gopeed
- 运行image ID和入口来自准确原构建，正式Compose与Module不改写；新UI摘要来自同一实际镜像
- 新origin的认证/token/JWKS及注销由原发行LLNG产生，应用和IAM TLS由原Traefik处理，客户端标准证书/域名核验保留
- 两人真实文件内容/UID/GID/0600正确，原任务保持，匿名/跨用户/管理员配置写入拒绝且浏览器无后端token
- 直接IAM退出撤销原应用会话但不影响另一人，普通退出不停止引擎，不以不同测试轮次拼接整体成功

反例与故障路径：

- 错误归档或image ID、未标记客户机、旧部署/失效代次启动、匿名资产/API/文件、跨用户任务/文件、后台token泄漏、IAM退出未撤销、普通退出误停引擎、宿主基线变化

清理：

- 新VM内准确项目/目录/凭据定向回收，外层核对原始宿主基线和VM盘密钥进程监听零残留，保留所有失败

执行入口：

```bash
go test ./modules/gopeed/hook -race -count=1 -run '^TestHook(ConsumesActualProviderContract|StillRequiresProviderPolicyRevocation)$'
go test ./internal/runner -count=1 -run '^TestGopeedInstalledReleaseStack$'
python3 test-env/fixtures/file-access-install/load-release-stack.py
node test-env/playwright/gopeed-published-origin.mjs
node test-env/playwright/gopeed-owner-instances.mjs
```

有效性验证入口：

```bash
go test ./internal/runner -count=1 -run '^TestGopeedInstalledReleaseStack$'
```

## `GPD-T-033` 原Gopeed引擎共享Downloads的真实HTTP创建与四组合协作

- 级别：`e2e`
- 覆盖需求：`GPD-R-021`、`GPD-R-022`、`GPD-R-023`、`GPD-R-054`
- 需求复核摘要：`sha256:ec457543280a99946b7efb29fb52fe1b6f55444a06e91786e20cc04802c16035`
- 实现复核摘要：`sha256:64a0f188f611d66239a4090d7d452cc2215b6332e86fd0e870b354fe82bacb6c`
- Fixture：nans新标记AMD64客户机、固定原Gopeed发行镜像、真实AD/Winbind与共享Provider/SMB四组合；准确共享binding与原文件guard，native API/loopback数据源为固定fixture，不是正式Module公共选择或完整Web发布
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`runtime`、`filesystem`、`api`、`network`、`report`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：同一实际下载源和引擎分别在RW/RO binding运行，以实际文件正文和SMB其他身份操作核对结果；只读原生任务失败及文件不存在为负控，不能用不同数据源或错误启动代替权限拒绝
- 超时：`15m`
- 敏感数据：合成测试域、固定正文和fixture API token，原日志Git外0600；不输出真实凭据或用户文件，不能将native API fixture表述为Web认证验收

前置条件：

- 新guest的root/cloud/kernel标记、独占Docker根、准确镜像归档与ID核验先于任何写入，物理宿主基线保持
- 只使用本次新四共享根，数据目录按Provider返回的UID/GID/组及只读属性挂载，不chown/chmod已有公共文件或事后补ACL

执行步骤：

- 原Provider/SMB/通用Consumer四组合全部保留并执行，再使用同一真实准备结果启动原Gopeed非root引擎
- 原file-access-prepare准备私有state/config/IPC，原file-access-guard核验准确共享对象和进程后执行原引擎
- 固定HTTP源发送前缀后保持未完成，普通域用户通过SMB读取实际部分文件；释放后完整内容及属主/继承组/ACL独立核对
- 普通读者和访客按配置只读，获准写入组/文件管理员覆盖、改名和删除真实引擎创建的公共文件
- 第二用户原引擎在all_rw实际完成下载，在受限模式使用只读绑定必须报错且不得创建文件；私有state仍0700

可观察断言：

- 原镜像引擎而非os.WriteFile模拟下载，继承ACL在创建和完成后仍允许原协作策略，未完成公共文件按原规则可见
- 真实Samba身份与准确用途绑定不变，普通人受只读挂载限制，SMB guest No不准入而Yes只读，两模式均不能访客写
- 共享目录名称由配置返回而非硬编码Share，原状态配置和socket不混入userdata，无全目录权限修复
- 原Provider/SMB/Generic测试通过不能代替Gopeed子测试，任一失败或缺少标记均阻止该轮通过

反例与故障路径：

- 非标记客户机、错误镜像或摘要、共享申请超出授权、只读引擎写入、访客写入、完成ACL收窄、状态权限扩大、根目录挂载扩大、宿主基线变化

清理：

- 仅回收准确新guest的容器/目录/测试输入，外层正常关机并独立核对本次VM盘密钥进程端口与宿主十项基线；保留每轮失败

执行入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^TestGopeedInstalledSharedDownloads$'
bash test-env/fixtures/file-access-install/native-gopeed-shared-guest.sh
```

有效性验证入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^TestGopeedInstalledSharedDownloads$'
```

## `GPD-T-034` 公共用途显式授权的正式Hook与双目标真实身份挂载

- 级别：`e2e`
- 覆盖需求：`GPD-R-021`、`GPD-R-022`、`GPD-R-023`、`GPD-R-044`、`GPD-R-054`
- 需求复核摘要：`sha256:fa112cb14de7d7b53695835825d25e185ca9d259321ee3e423e2970f32e67ab8`
- 实现复核摘要：`sha256:7240b56c187f028aec2396d22313df78ede1026247338d3ff9c3894008f7e2d8`
- Fixture：新标记nans客户机，真实AD/Winbind/Provider四组合，当前非root正式Hook与生产guard，原固定发行引擎；native API协调而非全平台Core/Web安装
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`api`、`runtime`、`filesystem`、`report`、`return-value`
- 有效性证明：`fault-injection`
- 有效性证据：显式错误输入与冻结意图反例；原生另用实际Provider和内核RO/两独立tmpfs空间反例，不使用配置回显冒充写入与停写结果
- 超时：`25m`
- 敏感数据：合成域与凭据，原始Hook/私密日志仅Git外0600，不输出token/密码/个人文件

前置条件：

- 无其他VM且满足冻结内存预算，宿主十项基线与准确新scope独立回收，不操作既有Docker
- shared_downloads只能由管理员在单人记录明确选择，省略无公共挂载，不接受宿主路径或覆盖私有配额目标

执行步骤：

- 验证配置省略和none保持个人用途，read_only和read_write分别生成准确双用途，未知/空/null/路径型授权拒绝
- 实际非root Hook calculate/render/runtime_restore生成和核对冻结声明、原生白名单和配置；个人quota目标保持且只有改变者摘要变化
- 用真实Provider CLI ensure每份原Hook意图，控制面准确核对两份receipt并以实际UID/GID/组运行file guard与engine guard
- 四种分享组合分别实际下载个人和公共HTTP文件，只读目标不能写，非白名单路径拒绝，原个人文件保持0600
- 使用两个独立16MiB tmpfs，公共低水位而个人空间足够时原PID1 guard暂停写入并在释放空间后恢复，原拒绝放行和撤销检查保持

可观察断言：

- 授权缺省不扩大挂载，共享只读不得被配置/批量创建或内核访问绕过，未知/错误actor/目标/部署/多余receipt拒绝
- 可写目标根及其下最多8层规范子目录可作保存目录，网关预检与原生filepath.Match白名单逐路径结果一致
- 已验证会话查询本人目标不唤醒实例，伪造身份参数不能切换授权；未知或只读创建/修改请求在生命周期和Unix后端调用前拒绝
- 两用途来自同一人的真实Provider身份与原Hook意图，私人目录/状态不公开，默认下载目录和个人quota仍是downloads
- 真实进程权限通过exec前设置而非多线程Go进程内单线程setuid伪装，实际RO/mode/ACL与文件正文核对
- 所有RW用途均受空间保护，不以个人空闲掩盖公共耗尽，不将公共写入计入个人硬配额
- 单元追踪不能替代四组合实机，所有失败和原始宿主/回收证明保留

反例与故障路径：

- 未授权公共路径、只读任务创建、大小写和重复路径键、批量项目越界、错误和缺失receipt、个人与公共身份冲突、公共空间不足、未知空间、宿主基线变化

清理：

- 定向停止新客户机实例/源/测试域，只清理新tmpfs与测试根；外层严格十项宿主基线和VM盘密钥进程端口回收，保留失败证据

执行入口：

```bash
go test ./modules/gopeed/config ./modules/gopeed/hook ./modules/gopeed/gateway -race -count=1 -run '^Test(SharedDownloads|HookSharedTargets|TaskTargetSelection|EngineWhitelist|PublicReceipt)'
go test ./modules/gopeed/auth -race -count=1 -run '^TestGatewaySharedTargetsRejectBeforeWake$'
go test ./modules/samba_fs/fileaccess -count=1 -run '^TestGopeedInstalledHookSharedDownloads$'
go test ./internal/runtimeguard -count=1 -run '^TestGuardNativePrivatePIDNamespace$'
bash test-env/fixtures/file-access-install/native-gopeed-public-integration-guest.sh
```

有效性验证入口：

```bash
go test ./modules/gopeed/config ./modules/gopeed/hook ./modules/gopeed/gateway -race -count=1 -run '^Test(SharedDownloads|HookSharedTargets|TaskTargetSelection|EngineWhitelist|PublicReceipt)'
```

## `GPD-T-035` 真实公共BT分块下载与完成后协作ACL四组合

- 级别：`e2e`
- 覆盖需求：`GPD-R-002`、`GPD-R-021`、`GPD-R-022`、`GPD-R-023`、`GPD-R-054`
- 需求复核摘要：`sha256:0ce899556b8c9e18b7c415d09f0d51ba6a71bb47623b3ca96f99dc6fa4e2e0c3`
- 实现复核摘要：`sha256:e2391ee0aea73faf95793ce40172d6675f4e749e1fdf441ae06ed256b42c94ac`
- Fixture：新隔离VM中的真实AD/Winbind共享绑定、原固定镜像外壳及固定源码和 torrent v1.66.2 权限选项构建的引擎、原官方UI资源；network=none内受控私有BT peer，非公网swarm或完整浏览器接线
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`process`、`network`
- Oracle 来源：`runtime`、`filesystem`、`network`、`api`、`report`
- 有效性证明：`fault-injection`
- 有效性证据：实际piece请求/原part内容与未完成状态正控，最终hash正文及同inode/ACL和SMB拒绝反例独立观察；缺失任何原生阶段不得通过
- 超时：`25m`
- 敏感数据：固定合成内容和测试身份，真实域/用户目录均不读取；私密运行证据留Git外

前置条件：

- 准确镜像归档及image ID验证、当前引擎二进制与固定上游commit及补丁摘要核对、原文件guard核验实际身份/挂载、四模式独立共享根、物理宿主状态保持

执行步骤：

- 原BT协议完成infohash握手/bitfield/request/piece，不使用webseed或HTTP载荷代替分块传输
- 受控peer只发送第一块，读取原part文件对应偏移实际内容并保存inode/mode/ACL，确认尚未done
- 放行剩余块，等待原引擎hash校验及done，最终正文与完整原数据一致，part到成品保留同一inode及ACL
- 四组合分别从真实SMB验证普通用户/写入组/管理员/访客的读取、覆盖、改名和删除
- 同一当前引擎在私人目录完成BT且保持0600；真实存储库新建私人目录保持0700，已有只读文件不能通过自动chmod获得写入

可观察断言：

- 原Gopeed实际下载512KiB且正文SHA一致，不把元数据/零字节/测试写文件算作BT完成
- part完成升格不收窄协作ACL或改换文件对象，不在测试后chmod/chown补救
- all_rw普通用户可写，受限模式普通用户不能覆盖，写入组与文件管理员可协作，guest始终不可写且读取由No/Yes决定
- 创建mode允许原父目录默认ACL继承，固定0077 umask仍保护个人目录；不修改已有文件mode/ACL或以递归修权限代替正确创建
- 仅测试普通单文件torrent，magnet/多文件/完整Core公共入口不得凭此推导通过；缺失场景和宿主变化不签通过

反例与故障路径：

- 未知infohash和非法块请求、完成前仅有部分数据、组或只读权限不足、访客写入、完成chmod收窄ACL、内容不符、宿主变化

清理：

- 仅新guest准确测试引擎/peer/域/目录回收，外层复核十项宿主基线及VM盘密钥进程端口，原始失败保留

执行入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^TestGopeedInstalledSharedBTDownloads$'
bash test-env/fixtures/file-access-install/native-gopeed-public-integration-guest.sh
```

有效性验证入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^TestGopeedInstalledSharedBTDownloads$'
```

## `GPD-T-036` 真实Core双用途发布与官方浏览器公共目标选择

- 级别：`e2e`
- 覆盖需求：`GPD-R-004`、`GPD-R-006`、`GPD-R-007`、`GPD-R-008`、`GPD-R-010`、`GPD-R-011`、`GPD-R-013`、`GPD-R-021`、`GPD-R-022`、`GPD-R-023`、`GPD-R-048`、`GPD-R-054`
- 需求复核摘要：`sha256:c5d45982dbbe2574ee90ccf18a6488c75cd7faabf505758d29bc1a6b3c206a6c`
- 实现复核摘要：`sha256:00e40069865fbfa2417406c18a495ac71d30c06073414c7d3757d57c962a0a45`
- Fixture：新隔离nans客户机，当前正式Gopeed Hook/控制面/guard/修补引擎装入明确测试派生镜像；真实Core两代发布、原Traefik/LLNG/PostgreSQL、AD/Winbind及生产文件Provider；目录/证书bootstrap和Core服务适配保留
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`network`、`browser`
- Oracle 来源：`ui`、`api`、`runtime`、`filesystem`、`network`、`report`
- 有效性证明：`fault-injection`
- 有效性证据：同轮两个真实目录身份分别RW与RO，官方UI正控和原任务集合不变负控，原生文件与匿名/跨用户拒绝及真实注销回调共同观察；限定派生镜像不替代全发行重建
- 超时：`25m`
- 敏感数据：仅合成测试域及固定正文；运行日志Git外0600，不输出密码令牌Cookie或私钥

前置条件：

- 无其他VM并满足4GiB客户机加512MiB保留，严格十项宿主基线及准确scope回收；不使用既有Docker或业务目录
- 所有运行程序及引擎补丁独立核对，原发行镜像只作已核验基础，派生镜像不能冒称原Dockerfile重新构建
- Alice仅按原写入组获得read_write，普通Bob明确read_only，个人目录始终保留，不直接授权root或全员共享

执行步骤：

- 真实Config/Plan/物化/封存/Apply发布四个Module两代，由原Provider按每份准确用途准备个人和公共目录及身份
- 检查引擎个人上限、双人下载总速收敛和网络隔离，普通用户通过实际代理和LLNG/AD登录，官方UI继续默认个人Downloads
- 本人目标查询只返回准确容器侧个人/公共根和访问模式，普通用户修改授权拒绝，匿名无法读取
- 官方创建页面明确选择shared-downloads，真实HTTP任务完成且认证响应与磁盘正文、真实UID/继承组/ACL核对
- Bob的公共resolve和任务创建在服务端拒绝且原任务集合不变；公共文件可共享不等于可以访问Alice的私有任务API
- IAM和应用双向退出、另一用户隔离及后台引擎保留均在同轮继续执行，完整代理原日志单独复算

可观察断言：

- 真实Core执行正式Hook与资源准备，不手写active或改写正式Provider响应；个人quota不转移到公共根
- 只有明确公共写权限的目标可创建，实际只读挂载和前置任务拒绝同时保留，匿名/跨用户任务/管理员配置不得旁路
- 官方Flutter资源与原构建UI一致，用户在原页面选择公共目录，不以测试直接创建任务代替这个交互
- 当前镜像中的程序摘要及真实运行image ID必须核对，根文件系统内无业务秘密或宿主控制socket
- 协议回调经真实代理/原生IAM，严格TLS保留；完整原始日志与同轮浏览器/文件/宿主/回收结果独立一致

反例与故障路径：

- 未标记或已有测试根、错误镜像和程序摘要、缺失用途receipt、只读公共任务、修改本人授权、跨用户私有任务访问、匿名文件、IAM退出不撤销、宿主基线变化

清理：

- 仅回收准确新guest的容器/目录/镜像派生对象，外层正常关机并独立核对十项宿主基线及VM盘密钥进程端口，保留失败

执行入口：

```bash
go test ./internal/runner -count=1 -run '^TestGopeedInstalledPublicTargets$'
go test ./internal/runner -count=1 -run '^TestPublicJournalAppendPreservesAllPriorHomeClaims$'
python3 test-env/fixtures/file-access-install/prepare-public-runtime-image.py
node test-env/playwright/gopeed-published-origin.mjs
```

有效性验证入口：

```bash
go test ./internal/runner -count=1 -run '^TestGopeedInstalledPublicTargets$'
```

## `GPD-T-037` 原Dockerfile重建公共接入发行镜像与同场Core浏览器验收

- 级别：`e2e`
- 覆盖需求：`GPD-R-002`、`GPD-R-004`、`GPD-R-005`、`GPD-R-006`、`GPD-R-007`、`GPD-R-008`、`GPD-R-009`、`GPD-R-010`、`GPD-R-011`、`GPD-R-012`、`GPD-R-019`、`GPD-R-021`、`GPD-R-022`、`GPD-R-023`、`GPD-R-024`、`GPD-R-025`、`GPD-R-026`、`GPD-R-042`、`GPD-R-046`、`GPD-R-047`、`GPD-R-048`、`GPD-R-053`、`GPD-R-054`、`GPD-R-055`、`GPD-R-056`、`GPD-R-057`、`GPD-R-058`
- 需求复核摘要：`sha256:27fe36a2eb8f2cf208fd4684c94da2a0ffcb7b9ef4e92d917cb70b9185582aa6`
- 实现复核摘要：`sha256:84ce215e4a5e624faf13cdaaebc039c40b59d91f375702703fecf54db164625d`
- Fixture：新隔离构建VM执行原Gopeed/Traefik/LLNG多阶段Dockerfile，另一离线VM使用准确新镜像执行真实Core发布和公共目标浏览器；目录证书bootstrap与Core适配保留
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`network`、`browser`
- Oracle 来源：`runtime`、`filesystem`、`ui`、`network`、`api`、`report`
- 有效性证明：`fault-injection`
- 有效性证据：源guard仅验证限定提取路径，真实镜像另逐份核验五程序和七份补丁；既有只读任务与匿名跨用户反例同轮执行，缺失或不匹配禁止通过
- 超时：`80m`
- 敏感数据：公共构建依赖与合成测试域，私密协议日志Git外0600，不携带真实业务凭据，不推送镜像

前置条件：

- 无其他QEMU，构建8GiB及运行4GiB均另保留512MiB，物理宿主十项基线与定向回收
- 原Dockerfile字节和当前执行源冻结，构建仅允许公共HTTP(S)依赖，不挂宿主Docker或修改已有业务
- 运行镜像必须匹配新归档及构建image ID，不能通过测试复制程序或docker commit替代正式构建

执行步骤：

- 在带 https-source 标记的隔离客户机只转发 raw.githubusercontent.com 的 443 端口，在已登录的正式入口创建 go1.22.0/LICENSE 下载，保持引擎证书校验，从本人任务取回文件核对长度和完整摘要
- 在独立的 module-removal 客户机内先用新网络命名空间核验 TCP/UDP 对宿主与私网的隔离，再重新登录两个账号并开始文件传输。由工作区所有者停止 Gopeed，再从期望配置移除该模块并重新发布。每一步都尝试旧授权启动和重新开通
- 从固定上游源码及七份补丁重建Gopeed引擎、官方Flutter UI、控制面和guard，并按原Dockerfile重建代理及IAM
- 在未启动无挂载的提取容器中只读回五个运行程序及补丁记录，逐份匹配原构建证据，保留原image ID
- 新离线客户机由真实Core两代发布四Module，原Provider准备真实个人与公共文件用途
- 在改名场景先设置配置事务标记和单独停止网关，分别请求开通和按当前代次启动，再恢复并对照启动；登记式备份复制期间发起一次有限等待的开通请求
- 官方UI本人默认个人目录、Alice选择获准公共目录完成真实下载，Bob只读公共解析和创建被拒绝
- 检查原任务文件和Home登记、匿名跨用户边界、真实IAM及应用退出和后台引擎保留
- 客户机内核对两人实际引擎凭据与浏览器候选摘要，扫描代理、网关、IAM 和两台引擎的日志、镜像元数据及五个已核验程序，只记录命中来源类别
- 从完整原代理日志独立复算协议计数，核对同一镜像UI及源码，逐轮严格宿主基线与VM回收
- 另建2GiB原生矩阵客户机，四种HTTP和普通单文件BT直接使用同一原镜像，无程序覆盖挂载，核对ACL/正文/只读及两卷低水位
- 使用只读 Home 用量服务检查本人、跨用户、管理员和撤权后拒绝，普通文件系统报告统计不可用
- 用 --public-home 在官方设置页把并发数从 1 改为 2，核对真实 PUT 内容、拒绝状态、可访问性树内提示与配置读回
- 用 --public-home 按两个实际容器的 PID 核对独立 cgroup 的 CPU、内存和 PID 限额。退出验证后重新登录两人，保留浏览器上下文到目标网关健康，重新准入前用旧会话访问会话和任务接口
- 用 --public-home 在隔离客户机的两块全新 1 GiB Btrfs 测试盘上启用配额，核对两个不同的 Home 上限和实际用量、管理页与个人页读数，再核对恢复后的两份 Home 和共享目录上限
- 在管理场景核对伪造身份和实例头仍只返回本人任务，错误 CSRF 的个人设置写入及普通用户带有效 CSRF 的管理员写入均返回 403。
- 个人页超过上限与指定其他用户的请求均返回 400。合法设置写入返回 204，页面确认后核对生效值，手动刷新后等待新的 200 响应和刷新后的页面读数
- 在 --public-copy 用普通账号和管理员验证本人限速、并发、越权拒绝、暂停与继续。实例停止时管理页禁用暂停，直接调用返回 409 且不唤醒，手动启动保留暂停的任务。备份前暂停部分下载，恢复后检查两人旧任务、非零 Range 续传和最终内容
- 使用 --public-copy 依次查询 APP_all、添加和撤销平台管理员的结果，再复制到已登记的空工作区并自动发布，核对两位所有者的新目录与登记，分别临时移开令牌、登记和配置验证拒绝
- 用 --public-rename 在恢复后分别通过 visit 和 activity 触发两次账号改名，核对原文件、任务、编号、令牌和新挂载。新建另一域账号复用腾出的名字，核对独立编号、令牌与空下载目录。首次开通故意占用新目录并核对失败登记，解除冲突后并发重试两次，再重复请求，核对唯一编号和容器。第三个登记处于失败、已创建未启动和管理员禁用状态时，第四个已授权账号均须收到人数上限错误，原登记与下载内容保持不变。
- 联合用例额外装载 Hermes 正式网关和仪表盘。--hermes 检查移组，--hermes-accounts 检查停用、重新启用后本人确认和删除，--hermes-reboot 只重启带标记的客户机。保持 Gopeed 的两人下载和隔离断言。

可观察断言：

- HTTPS 下载完成，文件为 1479 字节，SHA-256 为 2d36597f7117c38b006835ae7f537487207d8ec407aa9d9980794b2030cbc067
- 在 300 秒内停止两人引擎，原会话无法读取任务，已开始的响应被截断。停机及卸载后均不能重新唤醒，保留登记与持久状态，三份个人及公共文件和目录的属主、模式与 ACL 保持不变
- 两人登记凭据互异，浏览器候选摘要均未命中，两份原始令牌均未出现在上述日志、程序和镜像元数据中
- 配置事务期间开通返回 412 和 managed_instance_maintenance，网关停止时返回 503 和 managed_instance_unavailable，启动拒绝且两人停止代次不变，解除后正常启动。备份复制期间开通在工作区锁处超时且未进入授权
- 联合恢复时检查两应用原实例编号和个人数据。重启后 Gopeed 原任务可用且手动停止未解除，Hermes 双人常驻实例无须登录即可启动。两种退出均使对应会话失效。
- 管理员限速和本人低限额及并发读回匹配，普通用户不能越权、指定他人或提高上限。管理员可以暂停，用户自行继续后同一任务进度增加
- 两人编号、令牌和 Samba 身份保持，目录标识匹配新副本，旧引擎不再登记，缺失材料时检查失败且不补发。新工作区用专属服务凭据重新核验两人的授权并返回原编号，重启后旧任务存在，续传请求偏移大于零且成品与源一致。--public-home 中两人的会话与任务接口均从 200 变成 401，内核分别限制为一核、256 MiB 和 128 个 PID。管理员核验前后返回 403、200、403
- 构建执行原多阶段Dockerfile，不用预编译程序或派生镜像假称发行重建，固定源码补丁和完整UI来源可核对
- 新运行镜像image ID必须等于原构建ID，提取只读不能写回或启动容器，归档程序与许可证/补丁均一致
- 全部GPD-T-036公共授权和浏览器正负检查保持，真实Core/Provider执行不替换成手工active或假绑定
- 原生HTTP/BT矩阵的实际image ID匹配新发行，五个程序不能被bind覆盖，原part到成品的inode/ACL和四模式协作边界保持
- 原始协议、文件身份、权限、宿主和清理同轮可复核；构建与运行失败分别保留，不把本组合提升为全部产品验收

反例与故障路径：

- 未标记客户机、源或归档变化、不同image ID、派生替换程序、错误补丁记录、只读目标写入、匿名跨用户访问、退出未撤销、宿主变化

清理：

- 构建及运行各独占新VM，停止本次服务并正常关机，独立核对VM盘密钥进程监听和原宿主基线；保留所有原始失败与制品

执行入口：

```bash
go test ./modules/gopeed/service -race -count=1 -run '^Test(ReleaseBuildFixture|PublicReleaseFixture|ReleaseRegistryRetry)'
go test ./internal/runner -count=1 -run '^TestGopeedInstalledPublicRelease$'
python3 test-env/fixtures/file-access-install/verify-public-release-image.py
bash test-env/fixtures/file-access-install/native-ad-llng-ui-guest.sh --public-release
bash test-env/fixtures/file-access-install/native-gopeed-public-integration-guest.sh --original-release
bash test-env/fixtures/file-access-install/native-ad-llng-ui-guest.sh --public-home
bash test-env/fixtures/file-access-install/native-ad-llng-ui-guest.sh --public-copy
bash test-env/fixtures/file-access-install/native-ad-llng-ui-guest.sh --hermes
bash test-env/fixtures/file-access-install/native-ad-llng-ui-guest.sh --hermes-accounts
bash test-env/fixtures/file-access-install/native-ad-llng-ui-guest.sh --hermes-reboot
node test-env/playwright/hermes-instance.mjs
```

有效性验证入口：

```bash
go test ./modules/gopeed/service -race -count=1 -run '^TestPublicReleaseFixtureExtractsWithoutRuntimeSubstitution$'
```

## `GPD-T-038` 公共多文件torrent与magnet的真实分片续传和ACL保持

- 级别：`e2e`
- 覆盖需求：`GPD-R-002`、`GPD-R-017`、`GPD-R-021`、`GPD-R-023`、`GPD-R-054`
- 需求复核摘要：`sha256:f884c20180c00f043022a7adb99ef2d6a8f19938622d71e15cfb390bb0a65969`
- 实现复核摘要：`sha256:db9b79eb2e7debc5d0b7574d951a2604963672017c7a1f0a44734102a3dba804`
- Fixture：ln全新2GiB原生KVM客户机、独立Docker和真实Samba测试域/Provider；准确缓存引擎含已审阅六补丁，四共享模式各torrent与magnet的三文件跨分片数据
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`network`、`process`
- Oracle 来源：`runtime`、`filesystem`、`network`、`api`、`report`
- 有效性证明：`fault-injection`
- 有效性证据：纯元数据/续传证据正负例拒绝旧epoch、跨连接和后置事件；实际引擎先被缺失片约束，再经历真实pause与同容器stop/start后明确continue，抓取原始metadata/piece/bitfield/HAVE并独立核对磁盘内容与SMB内容
- 超时：`25m`
- 敏感数据：合成临时域/短期证书和固定测试正文，协议日志Git外0600；不读取生产凭据或用户数据

前置条件：

- 明确新客户机marker、内核参数、cloud身份及独立Docker data-root，至少2GiB加512MiB宿主保留量，无其他QEMU
- 客户机不挂物理宿主目录或Docker socket；输入逐项摘要、固定镜像与当前引擎补丁来源均核对
- 使用原image外壳及明确只读当前引擎覆盖，不标作未完成的原Dockerfile发行重建或完整Core/UI组合

执行步骤：

- 为all_rw/all_read_group_write与No/Yes四模式解析真实目录身份及用途绑定，复用原SMB/Consumer正反例
- 网络为none的实际引擎内启用私有BT peer，三文件边界跨piece，magnet必须通过BEP9传输元数据
- 只提供两个真实分片并核对磁盘正文，手动暂停后停止并启动同一容器，验证原任务继续暂停且part inode和内容保持
- 明确继续后开放其他分片，用新source epoch的同一连接先报告已有片再请求缺片作为续传证据
- 完成后逐文件核对全部正文摘要、UID/GID、ACL、嵌套目录default ACL/setgid及原part到成品对象保持
- SMB读取三份内容，其他获准写入者覆盖/改名/删除嵌套文件，最后核对并回收本次客户机

可观察断言：

- 四共享模式各自执行torrent和magnet真实三文件下载，不以仅元数据、任务done或webseed代替BT分片正文
- 人工暂停在同容器正常重启后仍保持，原task和已完成分片不靠新任务或空目录替换
- 续传证明绑定新进程epoch和同一连接，在请求缺片前声明两个原片；后置HAVE、跨连接拼接或旧epoch不成立
- 每文件字节与独立生成内容一致，实际用户/组和继承ACL正确，嵌套目录default ACL/setgid及协作写入不丢失
- 原生内核文件约束和SMB角色矩阵不被绕过，现有ln业务容器/服务/网络前后保持，只有本次资源可清理

反例与故障路径：

- 未标记或已有客户机根、摘要错配、错误BT哈希或非规范元数据、续传证明来自旧epoch/不同连接/下载后HAVE、重新下载旧分片、重启后人工暂停变running、错owner或ACL、跨用户和未授权共享写、宿主基线变化

清理：

- 只移除本次精确容器/网络及客户机内目录，外层owner正常关机回收独占盘密钥与端口，独立检查十项物理宿主基线及残留，保留失败与协议日志

执行入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^Test(PublicBTResumeProofAndMetadata|GopeedInstalledPublicBTResume)$'
bash test-env/fixtures/file-access-install/native-gopeed-public-bt-resume-guest.sh
```

有效性验证入口：

```bash
go test ./modules/samba_fs/fileaccess -count=1 -run '^TestPublicBTResumeProofAndMetadata$'
```

## `GPD-T-039` 已登录用户并发取回文件的个人和全局限速

- 级别：`e2e`
- 覆盖需求：`GPD-R-036`
- 需求复核摘要：`sha256:5ee5ce0abc0ee58ba974cbdb0de71d92e3e6290d3e10e8793840f3cd4e2d0e58`
- 实现复核摘要：`sha256:a3ea23d8839b736dc5580bc00fbb3bb0a13137fa0bb2f089242e61dc05c22b10`
- Fixture：nans.lan 一次性隔离客户机，沿用 GPD-T-032 的发行镜像和发布流程。输入 gopeed-policy.json 将 global_file_serve_bps 和 default_user_policy.file_serve_bps 分别设为 98304 和 65536
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`network`、`browser`
- Oracle 来源：`ui`、`api`、`runtime`、`filesystem`、`network`、`report`
- 有效性证明：`fault-injection`
- 有效性证据：同一用户并发和两用户并发的实收时间、字节、范围与内容对照，明确拒绝低供给和无有效认证的结果
- 超时：`25m`
- 敏感数据：原始报告只存 Git 外私有目录，不输出令牌、身份凭据或 Cookie

前置条件：

- 新建并标记独占客户机，核验输入和镜像摘要，仅允许客户机内的合成域账号和测试文件

执行步骤：

- 通过真实入口完成两人登录、下载和文件全文核对
- 先让 Alice 并发发起四个 128 KiB Range 请求，再让两人分别同时发起四个请求，每段起点相差 1024 字节，禁用缓存
- 各轮从提交到全部正文接收完成计时，逐段比对响应与独立构造的预期内容
- Bob 在独立标签页再次取回四段，观察到 206 和已收到部分正文后，在 IAM 标签退出，保留原页面与读取器

可观察断言：

- 各响应均为 206，Content-Range 的起止位置及总长度准确，正文摘要逐段一致
- 两轮各自计入一次初始 32 KiB 突发，单人和双人总量分别不超过个人和全局额度。实收速度低于目标的 75% 时不能证明供给充足
- 未认证和跨用户取回失败，控制服务、原生 IAM 退出和磁盘内容正常
- 退出后至少一条已经收到部分数据的流异常结束，旧会话重新取回返回 401，Alice 的原任务仍可读

反例与故障路径：

- 跨用户取回、匿名请求、Range 被忽略、并发独占额度、两人合计超速、供给不足

清理：

- 关机回收独占虚拟机和转发端口，保存宿主快照与失败诊断

执行入口：

```bash
bash test-env/fixtures/file-access-install/native-ad-llng-ui-guest.sh --release-stream
node test-env/playwright/gopeed-published-origin.mjs
```

有效性验证入口：

```bash
go test ./modules/gopeed/gateway -race -count=1 -run '^Test(SharedFileBandwidth|PersonalLimit|FileBandwidth)'
```

## `GPD-T-040` 正式入口双人下载与隔离 BT 接收端实测个人和全局限速

- 级别：`e2e`
- 覆盖需求：`GPD-R-033`、`GPD-R-034`、`GPD-R-035`、`GPD-R-037`
- 需求复核摘要：`sha256:9770b46bb5eff466f3765917b730d3a9d64d3631e5a97ece12229528a94314f3`
- 实现复核摘要：`sha256:c89c3ac427351aa95ff80f031deb9f93c8252774ec0408e1b1b364da6c0fc369`
- Fixture：三个独立的 nans.lan 临时客户机，均沿用 GPD-T-032，私有种子限定客户机内的唯一 tracker 和接收端
- 目标能力：`go`、`linux`、`docker`、`filesystem`、`network`、`browser`
- Oracle 来源：`api`、`runtime`、`filesystem`、`network`、`report`
- 有效性证明：`fault-injection`
- 有效性证据：由真实接收方独立计算已验证字节，故意错误内容的对照必须被拒绝，样本与引擎读回和文件检查共同判定
- 超时：`45m`
- 敏感数据：固定合成数据，原始日志与浏览器结果仅存 Git 外私有目录

前置条件：

- 镜像和输入经摘要核验，专用客户机无其他用户或工作负载，原始引擎及网关不替换

执行步骤：

- 三轮均回读个人限速，用双人并发 HTTP 下载验证总速超额后收敛，随后发布两代应用，浏览器验证登录、真实文件、隔离和退出
- 单人轮从 Bob 实例提交真实私有种子，完成后接收端切换为持续请求，校验每个 16 KiB 分片，预热后计时 12 秒，再停止并复查
- 双人轮各自完成不同内容的种子，接收端并发请求，按文件分开统计实收有效字节，间隔两秒读回引擎限速，停止两人后复查个人设置
- 运行中调速轮从模块私有配置把 Bob 下载上限改为 128 KiB 每秒，读回后以首个分片到完整下载的时间核验 2 MiB 文件，并恢复原上限
- 混合下载轮在收到 BT 首个分片时启动同一实例的 2 MiB HTTP 下载，检查两项任务进度同时增加并比对两份文件

可观察断言：

- 混合轮的个人下载限额为每秒 128 KiB，两份文件合计 4 MiB，从 BT 首个分片至两项均完成用时 30.5 至 38 秒
- 上传个人 512 KiB 每秒，稳态实收在预期的 80% 至 105% 内。停止后不再上传，保留原文件
- 并发上传个人上限 1024 和 512 KiB 每秒，总上限 960 KiB 每秒。实际峰值超出总上限 10% 以上，20 秒内连续三窗两人均有实收且合计在总上限的 70% 至 120% 内，较快用户被限速，停止后两个个人上限恢复
- HTTP 实收进度、总速收敛、磁盘文件属主和字节均符合预期。实际 BT 上传不能由 API 速度值代替

反例与故障路径：

- 分片内容错误、供给不足、未降速、未恢复个人上限、停止后继续上传、身份错配、镜像替换

清理：

- 仅回收各轮临时虚拟机、转发端口及磁盘，保留快照与失败证据

执行入口：

```bash
bash test-env/fixtures/file-access-install/native-ad-llng-ui-guest.sh --release-seed
bash test-env/fixtures/file-access-install/native-ad-llng-ui-guest.sh --release-dual-upload
bash test-env/fixtures/file-access-install/native-ad-llng-ui-guest.sh --release-bt-rate
bash test-env/fixtures/file-access-install/native-ad-llng-ui-guest.sh --release-mixed-rate
```

有效性验证入口：

```bash
go test ./internal/runner -race -count=1 -run '^TestBTSeedingPeerVerifiesActualPayload$'
go test ./modules/gopeed/service -race -count=1 -run '^TestRatePolicyAndConvergence$'
```
