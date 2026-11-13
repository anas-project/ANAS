<!-- Generated from cases.yml by cmd/gen-test-case-docs. DO NOT EDIT. -->

# 正式邮件 Module 分阶段验收

> 需求来源：[`mail-integration.md`](../../../dev-docs/requirements/mail-integration.md)
>
> 实施计划：[`mail-integration.md`](../../../dev-docs/plans/mail-integration.md)
> 本文由同目录 `cases.yml` 生成；修改用例后运行 `go run ./cmd/gen-test-case-docs`。

## 覆盖总览

| 用例 ID | 级别 | 需求 ID | 实现 |
| --- | --- | --- | --- |
| `MAILMOD-T-001` | e2e | `MAILMOD-R-001`、`MAILMOD-R-008` | test-env/playwright/mail-formal-sso.mjs |
| `MAILMOD-T-002` | e2e | `MAILMOD-R-024` | test-env/playwright/mail-formal-sso.mjs |
| `MAILMOD-T-003` | e2e | `MAILMOD-R-019`、`MAILMOD-R-020` | test-env/playwright/mail-formal-sso.mjs |
| `MAILMOD-T-004` | e2e | `MAILMOD-R-034` | test-env/playwright/mail-formal-sso.mjs<br>test-env/scripts/server-mail-revocation-fault-e2e.py<br>test-env/scripts/run-mail-revocation-fault-e2e.py<br>modules/samba_dc/hook/structure_script_test.go |
| `MAILMOD-T-005` | e2e | `MAILMOD-R-063`、`MAILMOD-R-064`、`MAILMOD-R-065`、`MAILMOD-R-066`、`MAILMOD-R-054` | test-env/playwright/mail-formal-sso.mjs<br>test-env/playwright/mail-setup-ui.test.mjs<br>modules/mail/service/setup_test.go<br>modules/mail/store/setup_test.go<br>modules/mail/service/ingress_status_test.go |
| `MAILMOD-T-006` | e2e | `MAILMOD-R-045` | modules/mail/dms/outbound_live_test.go<br>test-env/scripts/server-mail-dms-runtime-e2e.py<br>modules/mail/service/ingress_native_test.go |
| `MAILMOD-T-007` | e2e | `MAILMOD-R-052`、`MAILMOD-R-058`、`MAILMOD-R-057` | modules/mail/dms/intake_live_test.go<br>modules/mail/dms/intake_forgery_live_test.go<br>modules/mail/dms/intake_trace_counterexample_live_test.go<br>modules/mail/dms/intake_test.go<br>test-env/fixtures/mail-filter-probe/experiment.py<br>test-env/fixtures/mail-filter-probe/milter_observation.py<br>test-env/fixtures/mail-filter-probe/copy_binding.py<br>test-env/fixtures/mail-filter-probe/test_copy_binding.py<br>test-env/scripts/server-mail-dms-runtime-e2e.py<br>modules/mail/service/ingress_native_test.go<br>test-env/fixtures/mail-filter-probe/copy_store.py<br>test-env/fixtures/mail-filter-probe/test_copy_store.py<br>test-env/scripts/test_mail_runtime_runners.py<br>modules/mail/dms/proof_crash_live_test.go<br>modules/mail/dms/proof_message_test.go<br>modules/mail/dms/proof_store_test.go<br>modules/mail/service/mail_delivery_address_native_test.go<br>test-env/fixtures/mail-filter-probe/filter_edits.py<br>test-env/fixtures/mail-filter-probe/native_copy_matrix.py |
| `MAILMOD-T-008` | e2e | `MAILMOD-R-052`、`MAILMOD-R-058` | modules/mail/store/ingress_test.go<br>modules/mail/store/ingress_consumer_test.go<br>modules/mail/ingress/source_test.go<br>test-env/scripts/server-mail-store-runtime-e2e.py<br>test-env/scripts/test_mail_runtime_runners.py |
| `MAILMOD-T-009` | unit | `MAILMOD-R-040`、`MAILMOD-R-041`、`MAILMOD-R-046`、`MAILMOD-R-048`、`MAILMOD-R-052`、`MAILMOD-R-057`、`MAILMOD-R-058`、`MAILMOD-R-054`、`MAILMOD-R-062` | modules/mail/cloudflare/worker.test.mjs<br>modules/mail/ingress/routes_test.go<br>modules/mail/ingress/status_test.go<br>modules/mail/ingress/config_test.go<br>modules/mail/hook/main_test.go<br>modules/mail/ingress/cloudflare_rules_test.go<br>modules/mail/ingress/cloudflare_forward_test.go<br>modules/mail/ingress/cloudflare_forward_live_test.go<br>modules/mail/ingress/forward_destination_sync_test.go<br>modules/mail/ingress/forward_rule_sync_test.go<br>modules/mail/ingress/forward_sync_test.go<br>modules/mail/ingress/forward_cutover_test.go<br>modules/mail/ingress/consumer_test.go<br>modules/mail/ingress/preflight_test.go<br>modules/mail/service/ingress_test.go<br>modules/mail/service/config_finance_readonly_test.go<br>modules/mail/ingress/cloudflare_vps_live_test.go<br>test-env/fixtures/mail-cloudflare-vps-forward-live/remote.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/prepare.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/dns.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/dns.test.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/destination-cleanup.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/destination-cleanup.test.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/verification-probe.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/verification-meta.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/verification-meta-test.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/verification-await.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/native-signal.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/native-signal.test.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/quick-tunnel.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/quick-tunnel.test.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/remote-tunnel.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/phase-diagnostic.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/phase-diagnostic.test.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/dns-readiness.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/dns-readiness.test.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/send-public.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/send-public-test.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/send-direct.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/send-direct-test.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/send-resend.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/send-resend-test.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/verify-public.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/verify-public-test.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/verification-auth.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/verification-auth-test.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/wait-user.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/wait-user.test.mjs |
| `MAILMOD-T-010` | e2e | `MAILMOD-R-041`、`MAILMOD-R-048`、`MAILMOD-R-052`、`MAILMOD-R-057`、`MAILMOD-R-058` | test-env/scripts/mail-cloudflare-runtime-e2e.mjs<br>test-env/fixtures/mail-cloudflare-runtime/fixture.mjs<br>modules/mail/ingress/cloudflare_smtp_live_test.go<br>modules/mail/service/ingress_worker_native_test.go<br>modules/mail/service/ingress_worker_tunnel_test.go<br>modules/mail/service/ingress_worker_tunnel_unit_test.go<br>test-env/fixtures/mail-cloudflare-native/worker-proxy.mjs<br>test-env/fixtures/mail-cloudflare-native/worker-proxy.test.mjs<br>test-env/fixtures/mail-cloudflare-native/socks-fetch.mjs<br>test-env/scripts/mail-cloudflare-native-e2e.mjs<br>test-env/scripts/mail-cloudflare-rcpt-check.py<br>test-env/scripts/mail-cloudflare-rcpt-check_test.py<br>test-env/scripts/mail-cloudflare-smtp-e2e.mjs<br>test-env/scripts/mail-cloudflare-smtp-send.py<br>test-env/scripts/mail-cloudflare-smtp-send_test.py<br>test-env/scripts/mail-cloudflare-direct-smtp-send.py<br>test-env/scripts/mail-cloudflare-direct-smtp-send_test.py |
| `MAILMOD-T-011` | e2e | `MAILMOD-R-061` | modules/mail/store/ingress_schedule_test.go<br>test-env/scripts/server-mail-store-runtime-e2e.py |
| `MAILMOD-T-012` | e2e | `MAILMOD-R-033`、`MAILMOD-R-052`、`MAILMOD-R-058`、`MAILMOD-R-041`、`MAILMOD-R-054`、`MAILMOD-R-048`、`MAILMOD-R-040`、`MAILMOD-R-036`、`MAILMOD-R-062`、`MAILMOD-R-066` | modules/mail/store/ingress_routes_test.go<br>modules/mail/store/forward_destinations_test.go<br>modules/mail/store/forward_rules_test.go<br>modules/mail/ingress/forward_destination_postgres_test.go<br>modules/mail/ingress/forward_sync_postgres_test.go<br>modules/mail/store/ingress_route_sync_test.go<br>modules/mail/service/reconcile_postgres_test.go<br>test-env/scripts/server-mail-store-runtime-e2e.py<br>modules/mail/store/cloudflare_rules_test.go<br>modules/mail/ingress/cloudflare_sync_postgres_test.go<br>modules/mail/store/ingress_reservations_test.go<br>modules/mail/ingress/reservation_test.go |
| `MAILMOD-T-013` | e2e | `MAILMOD-R-040` | modules/mail/ingress/cloudflare_live_test.go<br>test-env/scripts/mail-cloudflare-rules-e2e.mjs |
| `MAILMOD-T-014` | e2e | `MAILMOD-R-015`、`MAILMOD-R-014` | modules/user_portal/portal/mail_test.go<br>test-env/playwright/mail-management-ui.test.mjs<br>modules/mail/service/addresses_test.go<br>modules/mail/identity/addresses_test.go<br>modules/mail/store/address_audit_test.go<br>test-env/scripts/server-mail-store-runtime-e2e.py<br>modules/user_portal/portal/mail_management_live_test.go<br>test-env/scripts/server-mail-directory-schema-e2e.sh |
| `MAILMOD-T-015` | e2e | `MAILMOD-R-068` | internal/directorymail/preparation_test.go<br>internal/directorymail/transfer_record_test.go<br>modules/mail/identity/transfer_record_test.go<br>modules/mail/store/transfer_record_test.go<br>modules/mail/store/address_transfer_test.go<br>modules/mail/dms/intake_transfer_live_test.go<br>test-env/scripts/server-mail-dms-runtime-e2e.py |
| `MAILMOD-T-016` | e2e | `MAILMOD-R-017`、`MAILMOD-R-033` | modules/mail/dms/live_test.go<br>modules/mail/dms/startup_test.go<br>test-env/scripts/server-mail-dms-runtime-e2e.py |
| `MAILMOD-T-017` | e2e | `MAILMOD-R-069`、`MAILMOD-R-038`、`MAILMOD-R-047` | modules/mail/smtpconfig/config_test.go<br>modules/mail/outbound/commit_test.go<br>modules/mail/outbound/default_test.go<br>cmd/anasd/mail_outbound_test.go<br>cmd/anasd/mail_outbound_admin_socket_linux_test.go<br>modules/mail/service/setup_outbound_socket_live_linux_test.go<br>test-env/fixtures/mail-outbound-admin/run.py<br>internal/api/httpapi/service_mail_outbound_test.go<br>internal/runner/mail_outbound_snapshot_test.go<br>modules/mail/dms/outbound_test.go<br>modules/mail/dms/outbound_live_test.go<br>modules/mail/dms/outbound_queue_test.go<br>modules/mail/service/setup_outbound_queue_test.go<br>modules/mail/service/setup_outbound_apply_test.go<br>test-env/fixtures/mail-vps-native/run.py<br>modules/mail/store/setup_test.go<br>modules/mail/service/setup_test.go<br>test-env/playwright/mail-setup-ui.test.mjs<br>test-env/scripts/server-mail-dms-runtime-e2e.py |
| `MAILMOD-T-018` | e2e | `MAILMOD-R-071` | modules/mail/service/ui_test.go<br>test-env/playwright/mail-home-ui.test.mjs |
| `MAILMOD-T-019` | e2e | `MAILMOD-R-070`、`MAILMOD-R-071` | modules/mail/dms/outbound_status_test.go<br>modules/mail/dms/outbound_queue_test.go<br>modules/mail/service/setup_outbound_queue_test.go<br>modules/mail/dms/live_test.go<br>test-env/scripts/server-mail-dms-runtime-e2e.py<br>test-env/playwright/mail-setup-ui.test.mjs |
| `MAILMOD-T-020` | e2e | `MAILMOD-R-073` | modules/mail/store/setup_test.go<br>modules/mail/service/setup_test.go<br>test-env/playwright/mail-setup-ui.test.mjs |
| `MAILMOD-T-021` | e2e | `MAILMOD-R-073`、`MAILMOD-R-057`、`MAILMOD-R-058` | modules/mail/dms/intake_live_test.go<br>test-env/scripts/server-mail-dms-runtime-e2e.py<br>test-env/scripts/server-mail-roundcube-runtime-e2e.py |
| `MAILMOD-T-022` | unit | `MAILMOD-R-071` | modules/mail/service/protocol_test.go<br>test-env/scripts/mail-roundcube-status-test.sh<br>test-env/scripts/server-mail-roundcube-runtime-e2e.py<br>modules/mail/service/roundcube_native_test.go |
| `MAILMOD-T-023` | unit | `MAILMOD-R-072` | modules/mail/cloudflare/install-preflight.test.mjs |
| `MAILMOD-T-024` | e2e | `MAILMOD-R-072` | test-env/scripts/mail-cloudflare-preflight-e2e.mjs |
| `MAILMOD-T-025` | e2e | `MAILMOD-R-072` | test-env/scripts/mail-cloudflare-create-only-e2e.mjs |
| `MAILMOD-T-026` | unit | `MAILMOD-R-072` | modules/mail/cloudflare/installer/reserve_test.go |
| `MAILMOD-T-027` | e2e | `MAILMOD-R-072` | test-env/scripts/mail-cloudflare-r2-identity-e2e.mjs |
| `MAILMOD-T-028` | unit | `MAILMOD-R-072` | modules/mail/cloudflare/installer/cloudflare_test.go |
| `MAILMOD-T-029` | e2e | `MAILMOD-R-072` | modules/mail/cloudflare/installer/cloudflare_live_test.go |
| `MAILMOD-T-030` | e2e | `MAILMOD-R-072` | modules/mail/cloudflare/installer/cloudflare_live_test.go |
| `MAILMOD-T-031` | unit | `MAILMOD-R-072` | modules/mail/cloudflare/installer/version_test.go |
| `MAILMOD-T-032` | e2e | `MAILMOD-R-072` | modules/mail/cloudflare/installer/cloudflare_live_test.go |
| `MAILMOD-T-033` | e2e | `MAILMOD-R-072` | modules/mail/cloudflare/installer/cloudflare_live_test.go |
| `MAILMOD-T-034` | unit | `MAILMOD-R-072` | modules/mail/cloudflare/installer/version_secrets_test.go |
| `MAILMOD-T-035` | unit | `MAILMOD-R-072` | modules/mail/cloudflare/installer/schedule_test.go |
| `MAILMOD-T-036` | e2e | `MAILMOD-R-072` | modules/mail/cloudflare/installer/cloudflare_live_test.go |
| `MAILMOD-T-037` | e2e | `MAILMOD-R-070`、`MAILMOD-R-073`、`MAILMOD-R-076`、`MAILMOD-R-050` | modules/mail/service/setup_dns_test.go<br>modules/mail/service/setup_outbound_dns_test.go<br>modules/mail/service/setup_vps_smtp_probe_test.go<br>modules/mail/service/setup_outbound_smtp_probe_test.go<br>modules/mail/service/setup_dns_live_linux_test.go<br>test-env/playwright/mail-setup-ui.test.mjs |
| `MAILMOD-T-038` | e2e | `MAILMOD-R-075` | modules/mail/store/setup_test.go<br>test-env/playwright/mail-setup-ui.test.mjs |
| `MAILMOD-T-039` | e2e | `MAILMOD-R-056`、`MAILMOD-R-057`、`MAILMOD-R-059` | modules/mail/cloudrelay/notification_test.go<br>modules/mail/cloudrelay/notification_task_test.go |
| `MAILMOD-T-040` | e2e | `MAILMOD-R-072`、`MAILMOD-R-046` | modules/mail/cloudflare/installer/endpoint_test.go |
| `MAILMOD-T-041` | e2e | `MAILMOD-R-072`、`MAILMOD-R-046` | modules/mail/cloudflare/installer/cloudflare_live_test.go |
| `MAILMOD-T-042` | e2e | `MAILMOD-R-072`、`MAILMOD-R-046` | modules/mail/cloudflare/installer/provision_test.go<br>modules/mail/cloudflare/installer/handoff_test.go<br>modules/mail/cloudflare/installer/config_commit_test.go<br>modules/mail/cloudflare/installer/routing_preflight_test.go<br>modules/mail/cloudflare/installer/install_test.go<br>internal/api/httpapi/service_mail_install_test.go<br>cmd/anasd/mail_install_test.go<br>internal/consoleconfig/service_api_test.go<br>modules/mail/cloudflare/installer/cloudflare_test.go<br>modules/mail/service/setup_worker_install_test.go<br>modules/mail/hook/service_api_test.go<br>test-env/playwright/mail-setup-ui.test.mjs<br>modules/mail/service/setup_install_fields_test.go |
| `MAILMOD-T-043` | e2e | `MAILMOD-R-072`、`MAILMOD-R-046` | modules/mail/cloudflare/installer/cloudflare_live_test.go<br>modules/mail/cloudflare/installer/install_cloudflare_live_test.go |
| `MAILMOD-T-044` | e2e | `MAILMOD-R-046`、`MAILMOD-R-070`、`MAILMOD-R-072` | modules/mail/cloudflare/installer/cloudflare_live_test.go |
| `MAILMOD-T-045` | unit | `MAILMOD-R-041`、`MAILMOD-R-062`、`MAILMOD-R-075` | modules/mail/cloudrelay/routes_test.go |
| `MAILMOD-T-046` | unit | `MAILMOD-R-041`、`MAILMOD-R-058`、`MAILMOD-R-062`、`MAILMOD-R-075` | modules/mail/cloudrelay/envelope_test.go |
| `MAILMOD-T-047` | unit | `MAILMOD-R-041`、`MAILMOD-R-052`、`MAILMOD-R-058`、`MAILMOD-R-062`、`MAILMOD-R-075` | modules/mail/cloudrelay/original_test.go |
| `MAILMOD-T-048` | unit | `MAILMOD-R-041`、`MAILMOD-R-052`、`MAILMOD-R-057`、`MAILMOD-R-058`、`MAILMOD-R-062`、`MAILMOD-R-075` | modules/mail/cloudrelay/source_http_test.go |
| `MAILMOD-T-049` | unit | `MAILMOD-R-056`、`MAILMOD-R-057`、`MAILMOD-R-058`、`MAILMOD-R-059` | modules/mail/cloudrelay/source_notification_test.go |
| `MAILMOD-T-050` | unit | `MAILMOD-R-052`、`MAILMOD-R-054`、`MAILMOD-R-057`、`MAILMOD-R-058`、`MAILMOD-R-075` | modules/mail/cloudrelay/retention_test.go |
| `MAILMOD-T-051` | unit | `MAILMOD-R-054`、`MAILMOD-R-065`、`MAILMOD-R-070`、`MAILMOD-R-075` | modules/mail/cloudrelay/source_status_test.go |
| `MAILMOD-T-052` | unit | `MAILMOD-R-046`、`MAILMOD-R-048`、`MAILMOD-R-056`、`MAILMOD-R-059`、`MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/cloudrelay/runtime_test.go |
| `MAILMOD-T-053` | unit | `MAILMOD-R-041`、`MAILMOD-R-052`、`MAILMOD-R-062`、`MAILMOD-R-075` | modules/mail/cloudrelay/smtp_test.go<br>modules/mail/cloudrelay/forward_smtp_test.go<br>modules/mail/ingress/forward_target_test.go |
| `MAILMOD-T-054` | unit | `MAILMOD-R-041`、`MAILMOD-R-048`、`MAILMOD-R-052`、`MAILMOD-R-058`、`MAILMOD-R-075` | modules/mail/cloudrelay/recovery_test.go |
| `MAILMOD-T-055` | unit | `MAILMOD-R-041`、`MAILMOD-R-052`、`MAILMOD-R-056`、`MAILMOD-R-058`、`MAILMOD-R-059`、`MAILMOD-R-075` | modules/mail/cloudrelay/smtp_runtime_test.go |
| `MAILMOD-T-056` | unit | `MAILMOD-R-046`、`MAILMOD-R-048`、`MAILMOD-R-052`、`MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/cloudrelay/initialize_test.go |
| `MAILMOD-T-057` | unit | `MAILMOD-R-046`、`MAILMOD-R-048`、`MAILMOD-R-056`、`MAILMOD-R-062`、`MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/cloudflare/installer/relay_handoff_test.go |
| `MAILMOD-T-058` | unit | `MAILMOD-R-046`、`MAILMOD-R-048`、`MAILMOD-R-062`、`MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/cloudflare/installer/relay_install_test.go |
| `MAILMOD-T-059` | unit | `MAILMOD-R-046`、`MAILMOD-R-048`、`MAILMOD-R-062`、`MAILMOD-R-072`、`MAILMOD-R-075` | internal/api/httpapi/service_mail_relay_test.go<br>cmd/anasd/mail_relay_install_test.go<br>modules/mail/service/setup_relay_install_test.go<br>test-env/playwright/mail-relay-setup-ui.test.mjs<br>modules/mail/service/setup_install_fields_test.go |
| `MAILMOD-T-060` | unit | `MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/cloudrelay/preflight_test.go |
| `MAILMOD-T-061` | unit | `MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/cloudrelay/install_prepare_test.go |
| `MAILMOD-T-062` | contract | `MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/cloudrelay/systemd_test.go<br>test-env/scripts/mail-relay-systemd-isolated.sh<br>test-env/scripts/mail-incus-systemd-isolated.sh |
| `MAILMOD-T-063` | unit | `MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/cloudrelay/systemd_publish_test.go<br>test-env/scripts/mail-incus-systemd-isolated.sh<br>modules/mail/cloudrelay/bootstrap_libexec_test.go |
| `MAILMOD-T-064` | contract | `MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/cloudrelay/systemd_inspect_test.go<br>modules/mail/cloudrelay/systemd_probe_test.go<br>test-env/scripts/mail-relay-systemd-isolated.sh<br>test-env/scripts/mail-incus-systemd-isolated.sh |
| `MAILMOD-T-065` | contract | `MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/cloudrelay/systemd_activate_test.go<br>modules/mail/cloudrelay/systemd_activate_live_test.go<br>test-env/scripts/mail-relay-systemd-isolated.sh<br>test-env/scripts/mail-incus-systemd-isolated.sh |
| `MAILMOD-T-066` | unit | `MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/cloudrelay/bootstrap_test.go |
| `MAILMOD-T-067` | unit | `MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/cloudflare/installer/relay_ssh_test.go |
| `MAILMOD-T-068` | unit | `MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/cloudflare/installer/relay_provision_test.go |
| `MAILMOD-T-069` | contract | `MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/cloudflare/installer/relay_provision_remote_test.go<br>modules/mail/cloudflare/installer/relay_provision_test.go |
| `MAILMOD-T-070` | contract | `MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/cloudflare/installer/relay_provision_handoff_test.go<br>modules/mail/cloudflare/installer/relay_provision_test.go |
| `MAILMOD-T-071` | contract | `MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/cloudflare/installer/relay_remote_bind_test.go |
| `MAILMOD-T-072` | contract | `MAILMOD-R-072`、`MAILMOD-R-075` | internal/api/httpapi/service_mail_vps_test.go<br>cmd/anasd/mail_vps_install_test.go<br>cmd/anasd/mail_vps_install_host_test.go<br>cmd/anasd/mail_vps_install_full_test.go<br>cmd/anasd/mail_vps_install_real_linux_test.go<br>cmd/anasd/mail_vps_admin_socket_linux_test.go<br>test-env/scripts/mail-vps-access-crosshost.py |
| `MAILMOD-T-073` | contract | `MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/service/setup_vps_install_test.go<br>test-env/playwright/mail-vps-install-ui.test.mjs<br>modules/mail/service/setup_install_fields_test.go<br>modules/mail/service/setup_vps_socket_live_linux_test.go<br>cmd/anasd/mail_vps_admin_socket_linux_test.go<br>test-env/scripts/mail-vps-access-crosshost.py |
| `MAILMOD-T-074` | contract | `MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/cloudflare/installer/relay_ssh_live_test.go<br>cmd/anasd/mail_vps_install_real_linux_test.go<br>test-env/scripts/mail-vps-access-crosshost.py |
| `MAILMOD-T-075` | contract | `MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/cloudrelay/bootstrap_publish_test.go<br>modules/mail/cloudrelay/bootstrap_libexec_test.go |
| `MAILMOD-T-076` | contract | `MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/cloudrelay/bootstrap_access_test.go<br>modules/mail/cloudrelay/bootstrap_account_test.go<br>modules/mail/cloudrelay/bootstrap_access_install_test.go<br>test-env/scripts/mail-bootstrap-access-isolated.sh<br>test-env/scripts/mail-vps-access-crosshost.py |
| `MAILMOD-T-077` | contract | `MAILMOD-R-056`、`MAILMOD-R-058` | modules/mail/ingress/notification_strict_test.go<br>modules/mail/store/ingress_notify_strict_test.go |
| `MAILMOD-T-078` | e2e | `MAILMOD-R-056`、`MAILMOD-R-057`、`MAILMOD-R-058` | test-env/fixtures/mail-notification-live/main.go<br>test-env/fixtures/mail-notification-live/server.py<br>test-env/fixtures/mail-notification-live/fixture.mjs<br>test-env/fixtures/mail-notification-live/run.mjs |
| `MAILMOD-T-079` | e2e | `MAILMOD-R-041`、`MAILMOD-R-056`、`MAILMOD-R-057`、`MAILMOD-R-058` | test-env/fixtures/mail-notification-live/main.go<br>test-env/fixtures/mail-notification-live/server.py<br>test-env/fixtures/mail-vps-notification-live/remote.py<br>test-env/fixtures/mail-vps-notification-live/send.py<br>test-env/fixtures/mail-vps-notification-live/run.mjs |
| `MAILMOD-T-080` | e2e | `MAILMOD-R-041`、`MAILMOD-R-052`、`MAILMOD-R-056`、`MAILMOD-R-057`、`MAILMOD-R-058`、`MAILMOD-R-059`、`MAILMOD-R-062`、`MAILMOD-R-075` | modules/mail/service/ingress_direct_postgres_test.go<br>modules/mail/service/ingress_cutover_postgres_test.go<br>modules/mail/service/ingress_vps_native_test.go<br>modules/mail/service/ingress_vps_crosshost_test.go<br>modules/mail/service/ingress_cloudflare_vps_guard_test.go<br>modules/mail/service/ingress_cloudflare_vps_guard_contract_test.go<br>modules/mail/service/ingress_cloudflare_vps_guard_postgres_test.go<br>modules/mail/service/ingress_cloudflare_vps_guard_native_test.go<br>modules/mail/service/ingress_cloudflare_vps_public_test.go<br>modules/mail/service/ingress_native_test.go<br>modules/mail/service/ingress_worker_native_test.go<br>modules/mail/service/roundcube_native_test.go<br>test-env/scripts/server-mail-dms-runtime-e2e.py<br>test-env/scripts/server-mail-roundcube-runtime-e2e.py<br>test-env/fixtures/mail-vps-native/run.py<br>test-env/fixtures/mail-vps-crosshost/run.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/verification-await.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/remote.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/native-signal.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/native-signal.test.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/quick-tunnel.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/quick-tunnel.test.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/remote-tunnel.py |
| `MAILMOD-T-081` | contract | `MAILMOD-R-046`、`MAILMOD-R-072`、`MAILMOD-R-075` | cmd/anasd/mail_install_socket_test.go<br>internal/api/httpapi/mail_install_socket_test.go<br>internal/consoleconfig/mail_install_socket_test.go<br>modules/mail/service/setup_socket_test.go<br>modules/mail/hook/service_socket_test.go<br>cmd/anasd/mail_install_socket_container_linux_test.go<br>cmd/anasd/mail_install_daemon_linux_test.go<br>cmd/anasd/mail_worker_cloud_socket_test.go<br>modules/mail/cloudflare/installer/install_cloudflare_live_test.go<br>modules/mail/service/setup_socket_live_linux_test.go<br>modules/mail/service/setup_worker_cloud_live_test.go<br>test-env/playwright/mail-worker-admin-cloud.mjs<br>cmd/anasd/mail_vps_admin_socket_linux_test.go<br>cmd/anasd/mail_outbound_admin_socket_linux_test.go<br>modules/mail/service/setup_outbound_socket_live_linux_test.go<br>test-env/fixtures/mail-outbound-admin/run.py<br>modules/mail/service/setup_vps_socket_live_linux_test.go<br>test-env/scripts/mail-vps-access-crosshost.py |
| `MAILMOD-T-082` | e2e | `MAILMOD-R-043` | modules/mail/service/roundcube_native_test.go<br>test-env/scripts/server-mail-dms-runtime-e2e.py<br>test-env/scripts/server-mail-roundcube-runtime-e2e.py<br>test-env/fixtures/mail-vps-native/run.py |
| `MAILMOD-T-083` | e2e | `MAILMOD-R-035` | internal/runner/runner.go<br>internal/runner/backup_txn.go<br>internal/runner/backup_stop_confirmation_test.go<br>internal/runner/backup_stop_native_linux_test.go<br>test-env/fixtures/mail-vps-native/backup_stop.py |

## `MAILMOD-T-001` 真实门户登录、IAM 会话自动复用与 Roundcube 交接

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-001`、`MAILMOD-R-008`
- 需求复核摘要：`sha256:1c1b185b19946c3aea699623c494a2ffea2119be5f43678757680d012e014b99`
- 实现复核摘要：`sha256:43ad606c05a8e32cbf67221f0756e62cf962354210728ab17ab189eb4174327c`
- Fixture：正式 ANAS lock/render/apply 的独立邮件工作区，固定 Go/DMS/Roundcube 和实际 AD；Casdoor、LLNG 分别运行，不使用 PoC 身份服务
- 目标能力：`browser`、`ssh`、`oidc`、`ldaps`、`private-docker`、`https`
- Oracle 来源：`ui`、`network`、`api`
- 有效性证明：`counterexample`
- 有效性证据：第 30 轮真实浏览器在缺少 enableAutoSignin 时停留账号选择，手工选择后因 no-referrer 产生 Origin: null，Roundcube 401；两阶段均未误报成功，原始私有证据与修正版基线见配套计划 §4.25
- 超时：`5m`
- 敏感数据：不记录密码、OAuth token、交接正文或 URL 查询；失败信息脱敏，截图遮盖输入框，结果留在 Git 忽略的私有证据目录

前置条件：

- MAIL_FORMAL_BROWSER_INPUT 是绝对路径的 0600 合成凭据文件，父目录 0700；MAIL_FORMAL_BROWSER_OUTPUT 是独立 0700 证据目录
- MAIL_FORMAL_CHROME_EXECUTABLE 可指定本机已有 Chrome；使用隔离临时资料，不访问日常浏览器会话
- 独立 SSH 转发将测试 namespace 的 10000 转到本机 127.0.0.1:10000；只接受 *.mail-lab.test 测试 origin
- 私有输入从正式服务绑定导出 CA/叶证书及四个 origin，provider 为 casdoor 或 llng；已确认至少一个本人邮箱投影

执行步骤：

- 先独立验证真实证书链与域名，再启动仅信任该叶 SPKI 的隔离浏览器
- 通过实际 IAM 密码表单登录门户，确认 /api/me 成功
- 从门户实际 ANAS Mail 应用卡片进入 Go，等待自动登录与本人 ready 邮箱
- 点击邮箱进入实际 Roundcube，核对三次导航 POST 来源及消息列表

可观察断言：

- 门户实际应用卡片使用正式邮件入口，同一 Module 的 Go/DMS/Roundcube 和共享 IAM/AD/PG 实际可协作
- 人员密码仅提交到 IAM 一次；Go 和 Roundcube 均不要求再次输入或点击已有账号选择
- 正式 /api/mailboxes 返回本人已确认邮箱，实际 Roundcube 消息列表可见
- 交接码和短期凭据不进入 Webmail URL；三次表单 POST 保留固定 Origin，Referer 不含路径或查询
- 独立 HTTPS 探针校验 CA 链和主机名，不使用全局跳过证书校验

反例与故障路径：

- IAM 停在账号选择或密码表单，Go 邮箱列表不能出现，应超时失败
- Origin: null 或交接返回 401，不能以 Go 页面可用替代 Roundcube 登录成功
- 人员密码发送到非 IAM、再次提交密码或 Webmail URL 出现 code/token/signature 必须失败

清理：

- 关闭隔离浏览器；调用夹具完成信号后由服务器停止该 run，关闭 SSH 转发并删除两端临时凭据；保留私有结果和校验和

执行入口：

```bash
node test-env/playwright/mail-formal-sso.mjs
```

有效性验证入口：

```bash
node test-env/playwright/mail-formal-sso.mjs
```

## `MAILMOD-T-002` Roundcube 发起真实 IAM 退出及旧会话拒绝

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-024`
- 需求复核摘要：`sha256:f5a3d737e54615b454d7f51fdf63cd0d683f37b395353421221b60293a28e45a`
- 实现复核摘要：`sha256:8440642564e6028c968a8d30bcdc470e97bbbade2a2678fbac101a4624ffcbbe`
- Fixture：正式 ANAS lock/render/apply 的独立邮件工作区，固定 Go/DMS/Roundcube 和实际 AD；Casdoor、LLNG 分别运行，不使用 PoC 身份服务
- 目标能力：`browser`、`ssh`、`oidc`、`ldaps`、`private-docker`、`https`
- Oracle 来源：`ui`、`network`、`api`
- 有效性证明：`counterexample`
- 有效性证据：第 35 轮实际 Chrome 报 Roundcube form-action 阻止 Go 303 转到 IAM，停在中转页且未误报成功；第 36 轮修复的实际重验结果见配套计划 §4.25
- 超时：`5m`
- 敏感数据：不记录密码、OAuth token、交接正文或 URL 查询；失败信息脱敏，截图遮盖输入框，结果留在 Git 忽略的私有证据目录

前置条件：

- MAIL_FORMAL_BROWSER_INPUT 是绝对路径的 0600 合成凭据文件，父目录 0700；MAIL_FORMAL_BROWSER_OUTPUT 是独立 0700 证据目录
- MAIL_FORMAL_CHROME_EXECUTABLE 可指定本机已有 Chrome；使用隔离临时资料，不访问日常浏览器会话
- 独立 SSH 转发将测试 namespace 的 10000 转到本机 127.0.0.1:10000；只接受 *.mail-lab.test 测试 origin
- 私有输入从正式服务绑定导出 CA/叶证书及四个 origin，provider 为 casdoor 或 llng；已确认至少一个本人邮箱投影
- 使用 --central-logout 参数；实际 IAM end-session 与邮件 logout callback 已注册

执行步骤：

- 先独立验证真实证书链与域名，再启动仅信任该叶 SPKI 的隔离浏览器
- 通过实际 IAM 密码表单登录门户，确认 /api/me 成功
- 从门户实际 ANAS Mail 应用卡片进入 Go，等待自动登录与本人 ready 邮箱
- 点击邮箱进入实际 Roundcube，核对三次导航 POST 来源及消息列表
- 点击 Roundcube 原生注销链接；若 LLNG 显示原生退出确认则点击 Accept，等待真实 IAM 往返及固定 Go logout callback
- 在独立上下文重放原 Go/RC Cookie，再尝试新登录

可观察断言：

- Roundcube 原生 CSRF 注销经服务端撤销及签名交接，到达已注册 IAM end-session，再返回固定 callback 200
- 旧 Go Cookie 在独立上下文为 401；旧 Roundcube Cookie 为 401，或仅沿固定 Go 跳转至精确 IAM origin 的新密码表单且无认证用户/邮件列表
- 完整退出后的新邮件登录显示 IAM 密码表单，不能自动复用旧 IAM 会话
- 三次登录交接保持固定 Origin，人员密码仅向真实 IAM 提交一次，凭据不进入 Webmail URL

反例与故障路径：

- CSP 拦截表单后重定向导致停在中转页面，必须超时失败
- 仅本地退出或 callback 出错不能代替 IAM 退出；旧 Cookie 可用或仍能静默登录必须失败

清理：

- 关闭隔离浏览器；调用夹具完成信号后由服务器停止该 run，关闭 SSH 转发并删除两端临时凭据；保留私有结果和校验和

执行入口：

```bash
node test-env/playwright/mail-formal-sso.mjs --central-logout
```

有效性验证入口：

```bash
node test-env/playwright/mail-formal-sso.mjs --central-logout
```

## `MAILMOD-T-003` 真实 Roundcube 公司只读通讯录与 AD 分组

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-019`、`MAILMOD-R-020`
- 需求复核摘要：`sha256:e41003c324c506aad021e686f0781a18e1f9c7b67504c5d02758fdb43b5155aa`
- 实现复核摘要：`sha256:0e04d81ac9d55aaeb9469383f93e3260a891495ef4ee9f383a68552cda6adb1a`
- Fixture：正式 ANAS lock/render/apply 的独立邮件工作区，固定 Go/DMS/Roundcube 和实际 AD；Casdoor、LLNG 分别运行，不使用 PoC 身份服务
- 目标能力：`browser`、`ssh`、`oidc`、`ldaps`、`private-docker`、`https`
- Oracle 来源：`ui`、`network`、`api`
- 有效性证明：`counterexample`
- 有效性证据：显式断言公司来源、readonly、独立私人来源以及两个实际列表非空；原型 HTTP/模拟数据不能满足正式夹具前提。初始真实 UI 子集与后续正式用例执行见配套计划 §4.26
- 超时：`5m`
- 敏感数据：不记录密码、OAuth token、交接正文或 URL 查询；失败信息脱敏，截图遮盖输入框，结果留在 Git 忽略的私有证据目录

前置条件：

- MAIL_FORMAL_BROWSER_INPUT 是绝对路径的 0600 合成凭据文件，父目录 0700；MAIL_FORMAL_BROWSER_OUTPUT 是独立 0700 证据目录
- MAIL_FORMAL_CHROME_EXECUTABLE 可指定本机已有 Chrome；使用隔离临时资料，不访问日常浏览器会话
- 独立 SSH 转发将测试 namespace 的 10000 转到本机 127.0.0.1:10000；只接受 *.mail-lab.test 测试 origin
- 私有输入从正式服务绑定导出 CA/叶证书及四个 origin，provider 为 casdoor 或 llng；已确认至少一个本人邮箱投影
- 使用 --company-directory 参数；测试人员属于 APP_mail 且具有公司目录主地址

执行步骤：

- 先独立验证真实证书链与域名，再启动仅信任该叶 SPKI 的隔离浏览器
- 通过实际 IAM 密码表单登录门户，确认 /api/me 成功
- 从门户实际 ANAS Mail 应用卡片进入 Go，等待自动登录与本人 ready 邮箱
- 点击邮箱进入实际 Roundcube，核对三次导航 POST 来源及消息列表
- 进入 Roundcube 原生通讯录，点击公司来源和 APP_mail 分组

可观察断言：

- 公司来源实际标为 readonly，具有自动补全能力，私人可写来源独立存在
- 点击公司来源和实际 AD 的 APP_mail 组后，原生联系人表均显示至少一条联系人
- 完整真实门户/IAM/Go/RC 身份链通过，不能以仅展示来源名称代替联系人数据

反例与故障路径：

- 来源缺失、误为可写或联系人始终为空必须失败
- 只有私人来源不能当作公司 AD 通讯录通过

清理：

- 关闭隔离浏览器；调用夹具完成信号后由服务器停止该 run，关闭 SSH 转发并删除两端临时凭据；保留私有结果和校验和

执行入口：

```bash
node test-env/playwright/mail-formal-sso.mjs --company-directory
```

有效性验证入口：

```bash
node test-env/playwright/mail-formal-sso.mjs --company-directory
```

## `MAILMOD-T-004` AD 停止及 Go 重启期间的真实持久撤权

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-034`
- 需求复核摘要：`sha256:84ee4db268f110e81c0001484e497032379276fbbcff9db1be817105a718fde8`
- 实现复核摘要：`sha256:2d84402c41bcb6f51189cbc8cce655a14fa5196b8f9541e4be2731f1175dd7db`
- Fixture：finance formal-runtime-26 正式隔离工作区、独立 Docker socket/data-root；当前运行制品须包含撤权先于在线授权初始化的修复
- 目标能力：`browser`、`ssh`、`oidc`、`ldaps`、`private-docker`、`https`
- Oracle 来源：`ui`、`network`、`database`、`runtime`
- 有效性证明：`counterexample`
- 有效性证据：第 39 轮正式制品在 AD 停止后反复以 IAM discovery unavailable 退出，持久任务保持未完成，真实故障验收失败；40 修复制品及 43 自动协调验证子集见配套计划 §4.26，迁入的新入口须单独执行
- 超时：`30m`
- 敏感数据：仅传入单向会话哈希；PG 密码只经 stdin 使用，不进入 argv/日志；浏览器及原始证据保持私有，输出不含密码、Cookie、交接码或协议 token

前置条件：

- MAIL_FORMAL_BROWSER_INPUT 是绝对路径的 0600 合成凭据文件，父目录 0700；MAIL_FORMAL_BROWSER_OUTPUT 是独立 0700 证据目录
- MAIL_FORMAL_CHROME_EXECUTABLE 可指定本机已有 Chrome；使用隔离临时资料，不访问日常浏览器会话
- 独立 SSH 转发将测试 namespace 的 10000 转到本机 127.0.0.1:10000；只接受 *.mail-lab.test 测试 origin
- 私有输入从正式服务绑定导出 CA/叶证书及四个 origin，provider 为 casdoor 或 llng；已确认至少一个本人邮箱投影
- SSH whl@finance.hlong.wang 可用；已运行的 browser-N 夹具至少剩余 30 分钟，命令第一个参数为 N，第二个参数为未使用的运行编号
- 仅支持准备好的 mail-lab.test 域及 anas-mail-test-1024 daemon；不得用业务 Docker 或目录代替
- 服务和数据库健康，输入人员已具有真实 ready 邮箱；新建证据目录不得存在

执行步骤：

- 自动完成真实门户/IAM/Go/Roundcube 登录，并将单向 Cookie 哈希送到受限夹具定位实际会话
- 暂停专用 DMS，浏览器调用真实本地撤销；核验 PG 未完成任务且已经尝试
- 保持 AD 停止并重启 Go，核对宿主 cgroup/PID、65532 UID 与零有效权限，不依赖精简镜像内部命令
- 恢复 DMS，保持 AD 停止，等待同一任务完成且 Go 未再次重启；目录读取故障不能清空人员
- 恢复 AD 与所有被影响服务，独立上下文重放旧 Go/RC Cookie 验证拒绝；对比默认业务容器清单

可观察断言：

- 任务对应实际浏览器会话，目标服务暂停期间不能完成且不会丢失
- AD 停止、Go 降权重启后同一持久任务仍可执行；只有真实 DMS 回执后数据库标完成
- 授权初始化未成功时不能发布新的登录或协议凭据；UID 65532、CapEff 为零
- 故障不清空人员；恢复后旧 Go 与 RC Cookie 继续拒绝
- 清理和恢复无错误，默认 Docker 业务容器 ID/名称清单完全不变

反例与故障路径：

- 原先在线 IAM discovery 阻塞启动时，任务不能完成必须失败
- 任务未持久化、目标不可用却 completed、Go 退出/维持 root、故障清空人员或恢复旧 Cookie 均失败
- 精简 Go 镜像没有 cat，权限证明须从限定 cgroup 的宿主 PID 读取，探针失败不能算产品或验收成功

清理：

- 服务器 finally 解除专用 DMS 暂停、启动并确认测试 AD/Go/DMS 健康，删除远端会话哈希证明；中断/SSH 断开也进入恢复
- 关闭隔离浏览器，保留私有结果与校验和；外层 browser-N 夹具负责最终正式停机、资源清理及临时登录文件删除

执行入口：

```bash
python3 test-env/scripts/run-mail-revocation-fault-e2e.py 38 44
go test ./modules/samba_dc/hook
```

有效性验证入口：

```bash
python3 test-env/scripts/run-mail-revocation-fault-e2e.py 38 44
```

## `MAILMOD-T-005` 真实管理员配置向导与非秘密草稿子集

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-063`、`MAILMOD-R-064`、`MAILMOD-R-065`、`MAILMOD-R-066`、`MAILMOD-R-054`
- 需求复核摘要：`sha256:2175d360e5c461178806e50e6031c0b4c0a3cf926148d3de179b412a50d33881`
- 实现复核摘要：`sha256:f810f96a73eca3e0373fdb2e4a83e6436248f107122a1959166afb387c31144a`
- Fixture：正式隔离 IAM/AD/Go/PostgreSQL/DMS/Roundcube；向导实际持久草稿子集，云部署、真实核验和启用另按配套计划验收
- 目标能力：`browser`、`ssh`、`oidc`、`ldaps`、`private-docker`、`https`
- Oracle 来源：`ui`、`network`、`api`、`database`
- 有效性证明：`counterexample`
- 有效性证据：初始受控浏览器的保存/冲突提示索引错误导致 22/24 失败，修复后通过；真实目录/数据库结果记录于计划 §4.31
- 超时：`6m`
- 敏感数据：只填合成域、来源与 Secret 引用；不提交真实密钥；输入和结果均留私有证据目录

前置条件：

- 沿用 MAILMOD-T-001 的正式私有输入、证书核验和隔离 SSH 转发
- 当前制品包含 v16，输入人员是真实钉住管理员组成员
- 使用 --setup；仅保存合成来源和 Secret 引用，不调用真实云端或 SMTP

执行步骤：

- 通过真实 IAM 登录门户并从实际卡片进入 Go
- 从管理员入口打开中文 Tutorial，选择 Worker/R2，明确设置已确认限额并保存
- 重新进入读取实际 PG 草稿；直接 PUT 旧版本及未知密码字段；受控 HTTP 验证嵌套重复字段及保存后管理员组变化
- 返回邮箱并完成既有 Roundcube 交接
- 补充受控八语言、手机暗色布局和 HTTP 撤权/角色移除检查；真实 PG 验证并发版本及撤销后的拒绝

可观察断言：

- 真实管理员入口、PG 修订增加及重入草稿一致；密钥只接受引用且浏览器无持久存储
- 服务端拒绝陈旧版本、未知秘密字段、非管理员、写前角色撤销与无效会话
- 草稿保存已提交但响应丢失时显示未确认并禁止继续保存或基于旧草稿安装；重新读取成功后恢复操作
- 保存进行中修改草稿时保留页面未保存输入，明确提示旧版本已保存并要求重新读取后再操作
- 仅两种已确认收件选择；Resend/兼容 SMTP 与服务限制、日期、官方链接可见，SMTP2GO 不可选
- 保存不宣称云就绪，实际账号额度及本地交付未知且启用禁用；本用例只认草稿子集，不代替完整云启用验收
- 运行状态分别显示云观测、本地待办/错误、通知配置及未知账号额度；读取失败或浏览器超时清空陈旧卡片并允许重试，不自动启用；只读 API 在观测后重验管理员角色

反例与故障路径：

- 旧版本覆盖、秘密字段被保存/回显、撤权后写入、误显示就绪或自动发信均失败
- 仅受控 API 的 UI 通过不能代替真实 IAM/PG 子集

清理：

- 关闭隔离浏览器，外层正式夹具停止独立工作区并核对业务容器未变；删除临时输入，保留私有结果

执行入口：

```bash
node test-env/playwright/mail-formal-sso.mjs --setup
node test-env/playwright/mail-setup-ui.test.mjs
go test ./modules/mail/service ./modules/mail/store
```

有效性验证入口：

```bash
node test-env/playwright/mail-formal-sso.mjs --setup
```

## `MAILMOD-T-006` 原生 SMTP TLS 投递与失败队列子集

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-045`
- 需求复核摘要：`sha256:a7f03c86e714b636fa7511e863a2248f386eaf215c1ab62a3981a2e2fd03403c`
- 实现复核摘要：`sha256:38bac98b9bacf96030f4d323fcdd9b6cfa8ffd288fc5cdc3b2f810b722869a90`
- Fixture：固定 DMS 16.0.1 原生 Postfix，专用 Docker daemon 内部网络的受控 STARTTLS/隐式 TLS SMTP；不暴露宿主端口或连接真实供应商
- 目标能力：`ssh`、`private-docker`、`tls`、`smtp`、`postgres`
- Oracle 来源：`runtime`、`network`、`database`
- 有效性证明：`counterexample`
- 有效性证据：早期原生夹具监听回环地址而 Postfix 按 DNS 使用 eth0，实际队列未投递并正确失败；修复及本轮拒绝测试结果见配套计划 §4.30/4.32
- 超时：`15m`
- 敏感数据：仅合成 SMTP 账号；不记录 AUTH、真实密钥或消息原文，原始证据留 Git 忽略私有目录

前置条件：

- MAIL_RUNTIME_TEST_ROOT 是不存在的专用 anas-mail-runtime-test-N 绝对目录
- DOCKER_CMD 与 ANAS_TEST_DOCKER_ROOT 指向已授权专用 daemon；固定镜像 ID 和冻结 ELF 已核对
- MAIL_DMS_NATIVE_OUTBOUND=1；脚本创建合成凭据，真实供应商密钥禁止进入该夹具

执行步骤：

- 组装固定 DMS 并启动两路受控证书/认证 SMTP
- 原生 Postfix 队列实际投递两封到不同 TLS/账号路径
- 依次返回 451 临时拒绝、550 永久拒绝及 535 认证失败
- 回读真实 postqueue JSON、捕获实际退信，并继续既有 Go/PG/DMS/Roundcube 组合

可观察断言：

- 两路实际 TLS/认证和原生队列投递完成，发件域映射正确
- 451、535 对应原邮件仍在原生队列且保留相应失败原因
- 550 原邮件结束重试，并实际产生投给原发件人的匹配退信；不能仅按原队列消失判断成功
- 清理无错误、临时输入删除；受控拒绝只证明故障子集，不证明真实供应商或管理页面结果展示
- 受控 TLS 来源经正式 Consumer/PG 进入真实 DMS 两箱并在 Roundcube 显示；相同来源消息 ID 与不同目标不合并，伪造 To/Received 不改变目标；源回执成功后 503 只补回执，重复拉取不重投、确认后冗余原文释放。此项不是真实 Cloudflare SMTP 验收

反例与故障路径：

- 队列丢失或错误服务/发件人、认证绕过、无退信的永久失败必须失败
- DMS/RC 组合失败或清理失败均不能报告整套通过

清理：

- finally 只移除本轮带标签容器/网络，保留原生队列与私有日志供诊断，删除临时凭据；外层停止专用 daemon 并对比业务容器清单

执行入口：

```bash
python3 test-env/scripts/server-mail-dms-runtime-e2e.py
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-dms-runtime-e2e.py
```

## `MAILMOD-T-007` 原生云邮件交接、去重及过滤配额子集

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-052`、`MAILMOD-R-058`、`MAILMOD-R-057`
- 需求复核摘要：`sha256:10583448c0d854a489230c9deb2e7e3c43d54ea633aedaa1251350e4666b7a42`
- 实现复核摘要：`sha256:8ff6e61bf8c9dc5a9b788c611cc5526a7109147d38ebd0b3e1dedbbc6343838f`
- Fixture：固定 DMS 内的实际私有 TLS 接口、原生 Postfix/Dovecot，专用 daemon；云来源/IAM 仍是受控输入，不代替实际云端组合
- 目标能力：`ssh`、`private-docker`、`tls`、`smtp`
- Oracle 来源：`api`、`runtime`、`network`
- 有效性证明：`counterexample`
- 有效性证据：显式区分 queued/unknown/stored/processed，并以原生 mailbox readback、Sieve 丢弃无副本及配额失败构成反例；真实执行结果见配套计划 §4.33
- 超时：`15m`
- 敏感数据：不使用真实云端/供应商密钥，不在输出中记录原文、Token 或 AUTH；证据保存在私有忽略目录

前置条件：

- 沿用 MAILMOD-T-006 的专用父目录/daemon/固定镜像及冻结 ELF 条件
- MAIL_DMS_NATIVE_INTAKE_QUOTA=1 只将本轮隔离 DMS 每箱降为 1 MiB，finance 正式已确认的 2 GiB 不变
- 仅合成邮件及固定测试过滤脚本，不能对业务 DMS 执行

执行步骤：

- 通过真实 DMS API 配置独立原生目标，提交可信信封/目标及伪造 To/保留头的原文
- 实际回读存箱、MIME/附件与原文副本；并发八次重放验证唯一副本
- 实际重启监督进程下的固定控制程序，再次重放核对持久回执
- 最终交付后调用固定清理两次，只释放冗余原文；重放仍由永久回执阻止重复入箱
- 临时配置原生 Sieve 分箱及丢弃，分别检查 stored/processed 与实际箱内容
- 提交超过 1 MiB 的原文，确认原生配额拒绝且云来源不能按已交付处理
- 中断隔离过滤器连接，核对 SMTP 临时拒绝且不入箱；恢复过滤器后确认正常投递
- 显式开启投递副本原型，核对完整原文、过滤变换、私有副本、本机 Received 替换及同 UID 篡改/重放；不把该观察当成产品回执或完整恢复验收
- 使用受控投递端，验证投递副本在 21 个持久化/响应边界实际 SIGKILL 后恢复、4 进程争用及容量上限；不得外推为真实 LMTP 崩溃验收

可观察断言：

- 正常 SMTP/Dovecot 管道保留 MIME 正文及附件，完整原文仍在私有 DATA_PATH；伪造头不能改变受信目标或回执
- 重复/并发与控制程序实际重启后不再次入箱；实际进程 PID 必须改变，同一私有投递意图保持绑定
- 用户过滤实际入目标文件夹，丢弃只称 processed，不宣称存箱
- 原生配额超限不产生箱副本或最终成功回执；排队或明确原生拒绝证据必须实际存在
- 本机模拟提交后中断保持 unknown、恢复只查证；内容/元数据漂移和符号链接不能进入原生 SMTP；私有随机投递意图先于提交持久保存，结果未知不再生成或提交，损坏或歧义意图拒绝读取
- 显式启用隔离过滤观察时，记录合成普通、丢弃、附件及折叠头邮件在 Postfix/Rspamd 后的原始头部和正文变化；用合成队列标识检验同 Postfix UID 读取及伪造内容的反例；观察不等同可信消息绑定或完整过滤验收
- 清理要求最终原生结果及云确认；保留真实箱和永久回执，未确认或符号链接不可释放
- 受控 TLS 来源经正式 Consumer/PG 进入真实 DMS 两箱并在 Roundcube 显示；相同来源消息 ID 与不同目标不合并，伪造 To/Received 不改变目标；源回执成功后 503 只补回执，重复拉取不重投、确认后冗余原文释放。此项不是真实 Cloudflare SMTP 验收
- 显式隔离 Milter 原型仅观察现有 Rspamd 协议和最终 LMTP 字节；正常、折叠头、附件、Sieve 丢弃和 GTUBE 拒绝有实际证据。协议中缺失的最终头字段须记为内容绑定阻塞，不能将原型观察完成算成可信投递验收。

反例与故障路径：

- 只看 SMTP 250 或队列消失即报告交付必须失败
- Postfix 队列编号复用时旧日志不能令新消息变为 processed/rejected；历史 processed 记录不能确认新交付或释放原文
- 绕过原生过滤/配额、多个副本、伪造头成为可信回执、重启未实际发生或原文改变均失败

清理：

- finally 删除固定测试 Sieve/config 并重载 Dovecot；外层只移除本轮带标签容器/网络、删除临时凭据、停止专用 daemon，核对业务容器不变

执行入口：

```bash
python3 test-env/scripts/server-mail-dms-runtime-e2e.py
go test ./modules/mail/dms
python3 test-env/fixtures/mail-filter-probe/test_copy_binding.py
python3 test-env/fixtures/mail-filter-probe/test_copy_store.py
python3 test-env/scripts/test_mail_runtime_runners.py
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-dms-runtime-e2e.py
```

## `MAILMOD-T-008` PostgreSQL 取信账本、HTTPS 原文及确认丢失恢复子集

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-052`、`MAILMOD-R-058`
- 需求复核摘要：`sha256:ffe2c2cab0c79e18001e6570f5bc075ae5f32c97575211cbbe249b9771c085be`
- 实现复核摘要：`sha256:43a7680125b4a4a7c8a39771581ffb00412cb2bc83c4672bccc19c464218ea38`
- Fixture：finance 专用无网 PostgreSQL、受控本机 TLS 来源和受控 Native 接口；不冒充真实 Worker/R2 或原生 DMS 完整组合
- 目标能力：`ssh`、`private-docker`、`postgres`、`https`
- Oracle 来源：`database`、`api`、`network`、`filesystem`
- 有效性证明：`counterexample`
- 有效性证据：显式注入 queued、云保存回执但返回 503、冗余清理失败及租约过期，核对实际 PG 中间状态；执行基线见配套计划 §4.34
- 超时：`15m`
- 敏感数据：只用合成原文/凭据；DSN 和原始日志不入 Git，输出不记录原文或 Token

前置条件：

- 沿用专用 PostgreSQL 脚本的固定镜像、冻结测试 ELF、绝对专用目录及私有 DSN
- 不接受业务数据库；原生提交及云确认只操作本例合成邮件

执行步骤：

- 实际执行 v5 到当前迁移，确认新许可必须匹配已应用箱投影
- 八路登记/抢任务，关闭源许可并核对最后接受序号及旧归属
- 保存下载/未知/待云回执等阶段，以新 Store 回读并回收过期租约
- 通过实际 TLS 客户端下载原文，受控 Native 返回 queued；禁止提前云确认及重复提交
- 原生确认后模拟云已记录但响应丢失、清理失败；重建消费对象从 PG 续行
- 重扫已交付保留副本，核对唯一导入和永久账本

可观察断言：

- 同一消息/目标只有一个任务租约，元数据/人员变化拒绝，不能把 queued/unknown 记为云交付
- 云关闭边界不能扩大或重开；关闭前接受的邮件仍属于原箱，关闭后序号拒绝
- 未知只核对；原生最终确认后云回执丢失只补回执，不再次提交
- 清理失败仍保留待恢复阶段；双确认后释放冗余原文，永久账本保留
- 分页游标与来源代次持久且互斥、路由版本不能倒退；保留副本重扫不重复导入
- 受控 TLS 来源与 Native 替身只证明消费合同，实际两种云源和真实 DMS 完整组合另验

反例与故障路径：

- 未应用投影、旧/外来归属、变更原文/ETag、过期租约、倒退游标许可均不得推进
- 下载不完整、queued/unknown、回执失败或清理失败不能报告任务完成

清理：

- 仅删除本例数据行及临时 TLS 服务；外层删除合成凭据/专用容器、停止专用 daemon，核对业务容器不变

执行入口：

```bash
python3 test-env/scripts/server-mail-store-runtime-e2e.py
go test ./modules/mail/store ./modules/mail/ingress
python3 test-env/scripts/test_mail_runtime_runners.py
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-store-runtime-e2e.py
```

## `MAILMOD-T-009` 云来源许可、规则与目标协调本地合同

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-040`、`MAILMOD-R-041`、`MAILMOD-R-046`、`MAILMOD-R-048`、`MAILMOD-R-052`、`MAILMOD-R-057`、`MAILMOD-R-058`、`MAILMOD-R-054`、`MAILMOD-R-062`
- 需求复核摘要：`sha256:8e1bc661defa34035f46457b342483f6d57b8e703b9184354ad613f6405fd3c6`
- 实现复核摘要：`sha256:22d1dc4c5a95a96430cf2c464898b4847153925b050748a15cdc29bc802bd568`
- Fixture：Node 内置测试及条件写语义的 R2 替身；Go 路由默认使用受控 RoundTripper，另有显式启用的 Cloudflare 账号目标只读子例
- 目标能力：`node`、`go`
- Oracle 来源：`runtime`、`api`
- 有效性证明：`counterexample`
- 有效性证据：六种已提交但响应丢失、并发清理、晚到上传和每秒写限额形成反例；真实目标列表读取子例见配套计划，目标创建、验证及真实收信仍待验。
- 超时：`2m`
- 敏感数据：仅合成邮件和 Token；故障错误不回显真实存储响应，输出不记录原文

前置条件：

- 默认仅本地内存对象及合成邮件，不提供真实 Cloudflare 管理 Token；真实只读子例须单独提供受限账号目标令牌的私有文件
- 允许临时本机 TLS 单元服务；实际云及 SMTP 验收独立执行
- 真实 Cloudflare→VPS 目标验证夹具仍在准备；必须显式选择隔离测试域及私有凭据，未启用时跳过
- 隔离验证邮件 DKIM 只读核验显式提供测试用途的 dkimpy；HTTPS 查询公开公钥，未单独验证 DNSSEC
- 实际 finance 身份配置兼容性子例仅在授权主机显式启用，只读文件且不输出字段值或秘密

执行步骤：

- 预期版本更新和重放云路由，拒绝旧快照覆盖及关闭许可重开
- 上传等待时移交地址，核对接受序号边界与旧人员/箱
- 并发预留和确认原文，按七天及压力清理已交付副本
- 在原文占位、压缩意图、根计数、控制证明、日志移除及最终占位六步注入写已提交但响应丢失
- 让旧上传在过期占位及释放预算后完成，并验证不能复活
- 模拟同对象每秒一次写入并验证有界退避和最终回执
- 通知返回重复、大小写变体或额外字段时不得确认通知，原文仍可取
- 新来源不可达、容量/留存/通知不符时阻止撤下旧入口；直接 VPS 不可达也在旧来源操作前失败；核验暖缓存不能代替来源独立回读，公开预检只读取受管且精确已知的旧规则
- 核验 Cloudflare 目标 status 字段及其与 verified 时间的矛盾；显式启用时以受限账号令牌只读实际目标列表
- 显式隔离条件下先验证 OSA IPv6 转发目标路由、合成 SMTP 与来源读取；真实 Cloudflare 目标创建和验证仍待实施
- 以隔离 DNS 和目标替身检查记录身份、持久意图、响应丢失及安全清理；显式启用时另核对真实 Cloudflare 测试子域临时 DNS 的创建与删除
- 在显式隔离的真实转发测试中由授权人员确认目标，并用不同消息身份核对公开投递的伪造 To、正文和附件；邮件读取不得伪造 DMS 收据
- 以合成状态模拟拟由 PostgreSQL 预登记的单地址来源路由，严格拒绝来源、版本、归属、序号及其他绑定不一致
- 对来源公开描述、嵌套云绑定和来源凭据注入重复键及大小写变体，确认部署和安装共享的解析入口保守拒绝
- 分批准备转发目标并重新核对验证与地址归属；公开规则预检拒绝未知创建、缺失、禁用、重复和漂移
- 显式启用时以候选配置读取器只读核对 finance 实际身份文件、来源容量和信任绑定

可观察断言：

- 相同接收地址在任一版本只有一个有效归属，上传中的旧消息保持原箱
- 路由冲突不会静默读取新版本再覆盖，Reader 不能写路由
- 只接受 stored/processed 的匹配回执，原文/目标先持久再列举
- 未交付完整原文不自动删除，压力清理优先最早接受的已交付副本，足够后停止
- 并发/重试或确认丢失不重复释放容量；压缩控制记录先于减少预留
- 迟到 create-only 写入被占位拒绝；剩余永久最小记录继续计入容量
- 本地替身不代替实际 R2 写入限制、Cloudflare SMTP、通知或完整恢复
- 逐地址规则客户端固定 zone/HTTPS/独立凭据，拒绝越域、超过提供商长度、缺页、漂移及修改外部规则；此为客户端单元子集，尚非 R-040 完整同步
- 转发规则候选只使用已记录且已验证的精确账号目标和独立凭据；拒绝错误归属及含糊响应，写入回执丢失保留未知，仍需持久化协调和真实云验收
- 转发规则预检扫描全部分页并拒绝外部地址冲突、旧归属目标、重复 ID 和不一致或含糊的分页，观察结果不作为规则归属证明
- 目标创建前检查完整账号分页并拒绝既有地址；仅发送派生地址并返回 ID，不能证明已验证，回执丢失、伪造结果及重复字段保留未知且不自动重试；status 已知值可兼容但不能代替 verified 时间，矛盾或未知状态拒绝
- 目标协调器先记录发起状态，验证后再次确认当前绑定，待验证及结果未知的重试不重复创建
- 公开规则创建回执先持久化后独立回读，响应未知不重发；删除只在来源关闭后执行，丢失回执通过读回不存在恢复；同源其他地址不阻塞预检
- 同步单轮最多处理 20 个地址或清理任务，使用固定失败退避及短时成功观察，分页工作未全部确认时不能报告完成；缓存失效和重建后重新观察
- 转发账号目标和区域规则凭据分离且仅进入 Go 私有绑定；来源状态必须与实际 VPS 投递域完全一致，含糊字段拒绝
- 本地暂存目录不私有时，在下载和 DMS 提交前拒绝并登记本地暂存错误，不误报为云不可达；生产权限要求不放宽
- 新源失败前不接触旧源；公开预检不修改提供商规则，不能采纳漂移/未知 ID；仅协议子集，不代替正式逐地址切换
- 转发规则删除兼容完整规则或 ID 回执；完整回执必须匹配原规则，仍需独立读回；测试域 DNS 与账号目标清理只使用已记录身份，结果未知不得盲目重试或认领
- 验证邮件元数据只输出未经认证的发件域和 HTTPS 主机名，不输出邮箱、正文或一次性链接；发件头不能单独证明真实身份
- 目标必须由提供商独立读回已验证才能创建规则；规则及其来源归属须回读，真实 SMTP 提交不能代替下游取回或 DMS 入箱；测试邮件正文与附件必须匹配
- 组合夹具的预登记路由检查只接受全新来源的唯一精确绑定，异常不修改来源或创建提供商目标；此检查本身不能证明 PostgreSQL 意图已提交
- 公开 SMTP 测试仅将明确 DATA 拒绝和全部收件人拒绝记录为已知拒绝，输出只含固定标记及受限状态码；连接丢失等情况保持提交结果未知且不自动重发
- 显式代理直投只允许固定 Cloudflare MX 和临时测试信封地址，仅在 DATA 前至多进行两轮有界 RCPT 检查，拒绝时记录有限状态码且不发正文，DATA 尝试后不重发；可选探测模式始终不提交正文，接受也不保证其他网络地点或后续真实投递成功；验证外部可见 To 和原文附件，不代表 finance 或供应商发送成功
- 显式 Resend 发送只使用 finance 的受限测试凭据、校验 TLS，提交时固定测试信封地址与受控外部可见 To 分离；允许供应商改写 Message-ID 和 To，仅以随机主题、正文、附件及独立来源路由共同核验，不将改写后的 To 当作伪造 To 验收；明确拒绝和结果未知不混淆，不代替实际目标取回
- 验证信读取失败只允许输出单个固定诊断，其他或多义输出保持泛化并隐藏原始日志
- 创建临时目标前要求公开 DNS 同时读到精确 MX 和 AAAA，缺失、其他地址和重复记录均不触发验证信；单个解析器可见不代表全部缓存一致
- 本地假签名器的头字段约束测试拒绝重复 From、To、Subject、错误目标及未签名字段；不将替身通过称为真实密码学校验
- 目标验证等待同时受创建时间和最长九分钟约束，仅在收到完整明确确认后继续；超时、输入结束或其他输入均停止并释放输入监听
- 同一来源配置不能因重复或大小写变体而产生不同解释；规范来源与独立凭据仍可解析，错误不泄露秘密
- 普通来源或凭据字段显式 null 不能被误当作零值，兼容可选云绑定对象的 null

反例与故障路径：

- 旧版本、外来目标、已关闭许可重开、原文写失败、queued 回执均拒绝
- 未验证、错误地址或 ID、重复及大小写混淆字段、过大响应、目标归属变化和丢失写入回执不能确认转发规则
- 清理失败保持可恢复意图；不能静默增加容量或删除未交付原文

清理：

- 关闭临时 TLS 客户端，丢弃本地内存对象；不创建或删除任何云资源

执行入口：

```bash
node modules/mail/cloudflare/worker.test.mjs
go test ./modules/mail/ingress ./modules/mail/service ./modules/mail/hook
go test ./modules/mail/ingress -run ^TestCloudflareForwardAccountListLive$
node test-env/fixtures/mail-cloudflare-vps-forward-live/prepare.mjs
node test-env/fixtures/mail-cloudflare-vps-forward-live/dns.test.mjs
node test-env/fixtures/mail-cloudflare-vps-forward-live/destination-cleanup.test.mjs
python3 test-env/fixtures/mail-cloudflare-vps-forward-live/verification-meta-test.py
python3 test-env/fixtures/mail-cloudflare-vps-forward-live/send-public-test.py
python3 test-env/fixtures/mail-cloudflare-vps-forward-live/send-direct-test.py
python3 test-env/fixtures/mail-cloudflare-vps-forward-live/send-resend-test.py
node test-env/fixtures/mail-cloudflare-vps-forward-live/phase-diagnostic.test.mjs
node test-env/fixtures/mail-cloudflare-vps-forward-live/native-signal.test.mjs
node test-env/fixtures/mail-cloudflare-vps-forward-live/dns-readiness.test.mjs
python3 test-env/fixtures/mail-cloudflare-vps-forward-live/verify-public-test.py
python3 test-env/fixtures/mail-cloudflare-vps-forward-live/verification-auth-test.py
node test-env/fixtures/mail-cloudflare-vps-forward-live/wait-user.test.mjs
```

有效性验证入口：

```bash
node modules/mail/cloudflare/worker.test.mjs
```

## `MAILMOD-T-010` 真实 Worker/R2 协议、真实 SMTP 目标与配额留存子集

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-041`、`MAILMOD-R-048`、`MAILMOD-R-052`、`MAILMOD-R-057`、`MAILMOD-R-058`
- 需求复核摘要：`sha256:77b07918058da35452368f93873150c5f535fbc7d94c279cc7c4156c1ee6ad4a`
- 实现复核摘要：`sha256:39e7e243b0ae444f3f83a0f67550ff6d32504d2b879daf573e2616a86483806e`
- Fixture：独立运行覆盖到期 HTTP 夹具及真实 SMTP/来源读取；另有显式开启的真实 Worker 到 finance 隔离 PostgreSQL、DMS 与 Roundcube 组合，结果逐次记录
- 目标能力：`https`、`cloudflare`、`r2`、`ssh`、`smtp`、`database`、`docker`
- Oracle 来源：`api`、`runtime`、`network`
- 有效性证明：`counterexample`
- 有效性证据：实际 R2 注入控制写失败、满额和时间推进；第 102 轮 7/7 及失败/清理条件见配套计划 §4.35；174—181 真实 SMTP/网络拒绝及明确未通过边界见配套计划 §4.41
- 超时：`15m`
- 敏感数据：管理 Token 留本机；受限路由/Reader/Control 绑定仅在 0600 文件和 Worker Secret，临时传入授权 finance 目录后删除；日志不含密钥、原文或未筛选提供商响应

前置条件：

- MAIL_CLOUDFLARE_TEST_CREDENTIAL_FILE 指向本机已授权、0600 的 Worker/R2 测试管理 Token，管理凭据不传 NAS
- MAIL_CLOUDFLARE_TEST_REPORT_DIR 为独立私有目录；只可新建随机命名、预先确认不存在的测试资源
- R2 按量订阅已获用户明确授权；仅少量隔离数据，正式 2 GiB 参数不被小总量测试改变
- 真实 SMTP 另需已启用的 mail-poc.bengbu.cc.cd 子域 MX、独立 0600 区域路由 Token、mail-poc.hlong.wang 的 Resend 或 eusend 发送凭据和 Linux amd64 ingress 测试二进制；管理 Token 留本机，受限来源绑定仅传已授权 finance 私有目录
- MAIL_CLOUDFLARE_SMTP_VISIBLE_TO 默认 foreign；main 模式仅验 To 为主地址、其他目标只在 SMTP 信封的 Bcc 子集，不能替代伪造外域头的完整验收
- 原生组合另需已授权 finance 专用 daemon、固定 Linux 制品包及本机回环 SOCKS 隧道；临时代理只允许本次随机 Worker，保留端到端 TLS。可显式用 MAIL_CLOUDFLARE_NATIVE_RCPT_SOCKS_PORT 指定本机代理进行三地址 SMTP 预检，预检来源与真实发信来源分别记录；默认 main 可见主地址模式。controlled-external 模式须由调用方另指定受控 126 地址作为可见头，不将其加入信封收件人，结果与 foreign 独立记录
- 通知组合须显式设置 MAIL_CLOUDFLARE_NATIVE_NOTIFICATION=1，并具备 cloudflared；临时 HTTPS 源站证书和签名凭据仅供本轮使用
- 显式设置 MAIL_CLOUDFLARE_NATIVE_PUBLIC_SYNC=1 时，finance 临时测试程序使用获授权的区域规则 Token 和真实产品同步器；测试代理只额外允许 Cloudflare API 的 HTTPS，管理 Token 仍留本机
- 显式设置 MAIL_CLOUDFLARE_NATIVE_SEND_MODE=direct-mx 时，仅在受控外部可见头模式下经本机 SOCKS 向预检通过的固定 Cloudflare MX 发送合成邮件；不代表 finance 直发或上游服务验收
- 若显式设置 MAIL_CLOUDFLARE_NATIVE_SKIP_INTAKE=1，只跳过独立 DMS intake 套件并记录 native_intake_executed=false；保留冷启动回读，不能将该组合代替已失败的 Sieve 丢弃验收
- MAIL_CLOUDFLARE_NATIVE_SCHEDULED_RETRY=1 只在离线模式下启用，为本轮独立 Worker 创建并读回每分钟定时任务；须在清理时移除并核对

执行步骤：

- 核验 Token、现存资源及 workers.dev，创建唯一私有 bucket 和到期夹具
- 用独立 Control 修改许可并回读/重放，拒绝 Reader 越权
- 在真实 Worker 持久原文及两个箱目标，四路并发并列举完整结果
- 注入原文已存但控制记录失败，维护后保持原接收键
- 填满小配额，确认拒收不会删除未交付原文；受控最终回执后按顺序清理并接受新件
- 推进留存时钟，检查只清理已交付原文；finally 删除所有本轮对象/Worker/bucket
- 另行部署未修改的正式 Worker/通知模块，只开放正式来源 API；Go CAS 设置主地址/别名/附加箱三个目标并用受限规则凭据发布、独立回读
- 提交一次真实 SMTP，三个信封收件人、同一 Message-ID、伪造可见 To；Go 延迟 70 秒取信，核对每个真实目标和完整 MIME/二进制附件，重复取信不产生终态回执；新 Worker 的 NAS 首次就绪读取仅对网络 unavailable 有界重试，身份或认证错误立即失败
- 先删除本轮公共规则，再临时替换本轮 Worker 为仅清理该私有 bucket 的处理器；删除所有合成对象、Worker、bucket 及本机/NAS 临时绑定，确认无关规则不变
- 原生组合从持久投影协调真实 Worker 路由并独立读取公开规则；finance 以 IPv4 或显式授权的本机代理，以证书校验和仅 MAIL/RCPT 检查目标，不发 DATA，全部 250 才提交真实 SMTP
- 提交同一封三目标真实 SMTP，停止消费者 70 秒，再验证正式 Go 消费、DMS 回执、IMAP 原文及 Roundcube；通知未启用
- 显式启用通知组合时，通过临时 HTTPS 隧道将真实 Worker 签名通知发往 finance 隔离 PG 和正式处理器；先完成消费者初始扫描再发送 SMTP，分别核对通知、唤醒、DMS 回执、IMAP 和 Roundcube
- 显式启用产品规则同步组合时，由正式 CloudflareRuleSync 记录意图、创建并回读三条公开规则；控制器独立核对本轮地址，不重复创建规则
- 显式关闭通知隧道并停止消费，核验真实 Worker 通知失败和原文留存，保持断连至少 70 秒后恢复取信并检查去重
- 显式启用定时重试时先恢复通知入口但保持消费停止，创建并读回 Worker 定时任务，要求三个目标均有真实重试成功及通知账本记录、尚无交付回执，再恢复取信

可观察断言：

- 实际私有 R2、TLS 与独立角色可用；错误身份拒绝
- 原文字节/附件及可信目标完整，伪造头不参与归属；相同 Message-ID 不误合并其他箱
- 四路实际 CAS 预留均持久，不遗失已接受原文
- 记录确认失败后相同消息续行，不提前列举未完成接收
- 容量不足保留未交付完整邮件，先清理最早接受的已交付副本，足够后停止，剩余最小记录继续计入总量
- 终态回执重复一致，七天清理不处理未交付原文；记录真实耗时、源摘要、版本和清理结果
- 原 HTTP 夹具的原文入口/Native 回执为受控输入；独立真实 SMTP 运行不注入 EmailEvent、不伪造 DMS 回执，未执行 PG/DMS/通知/完整恢复继续另验
- 真实 SMTP 三个收件目标分别保持许可中的 mailbox_id/owner/claim_version；主地址及别名同箱、附加地址异箱，伪造 To 不改变归属
- 真实 SMTP 运行重复下载的字节和摘要一致，正文/附件完整且云端仍为未交付；不将读取成功等同原生入箱
- foreign、受控外部可见地址与 main 结果分别记录；提供商拒绝 foreign 不被掩盖，main 的成功仅确认本轮 Bcc/来源读取子集。受控外部地址不加入 SMTP 信封
- 原生组合须在两个授权箱中分别核验主址加别名的两封、附加箱一封的原文与附件，重复轮询不得重投；main 和 foreign 分别记录，不将 main 冒充伪造头验收，也不当作 Webhook、真实 AD 或生产部署验收
- RCPT 探测不得发送正文；任一目标未得到 250 或探测不可用时不提交测试邮件，也不宣称公网路由可用
- 直投模式实际 SMTP 会话须再次接受所有三个信封收件人后才发送 DATA；部分拒绝时 RSET，不发送正文，提交结果未知时不重发
- 通知组合须在下一次一分钟扫描前登记并暂存三目标任务，在独立限时内完成入箱并记录来源通知成功；重复来源扫描不得重复投递，通知成功不能替代 DMS 回执
- 产品规则同步组合须确认三项区域规则和 PostgreSQL 账本已回读；失败及未知结果不得冒充公开路由已生效

反例与故障路径：

- Reader 改路由、错误 Token、越箱取原文或只存一部分原文均不得成功
- 满额不得静默丢弃未交付邮件或扩大配额；清理失败不得报告整轮通过

清理：

- 仅删除预先验证不存在且本轮创建的随机 Worker/bucket 和全部合成对象；清理失败保留资源名及结果，不修改任何既有资源

执行入口：

```bash
node test-env/scripts/mail-cloudflare-runtime-e2e.mjs
node test-env/scripts/mail-cloudflare-smtp-e2e.mjs
node test-env/scripts/mail-cloudflare-native-e2e.mjs
python3 test-env/scripts/mail-cloudflare-rcpt-check_test.py
python3 test-env/scripts/mail-cloudflare-smtp-send_test.py
python3 test-env/scripts/mail-cloudflare-direct-smtp-send_test.py
node test-env/fixtures/mail-cloudflare-native/worker-proxy.test.mjs
```

有效性验证入口：

```bash
node test-env/scripts/mail-cloudflare-runtime-e2e.mjs
```

## `MAILMOD-T-011` 真实一分钟取信调度与通知提前唤醒子集

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-061`
- 需求复核摘要：`sha256:1bfb6103c3b89670fbd87213995099b32edda6967d4061d280972ee8e5764e16`
- 实现复核摘要：`sha256:63a95af29dec570f23eabb663411705911d83bed7eaac91f854f16716edb984c`
- Fixture：finance 专用 PostgreSQL、实际 Go Consumer.Run 与受控 TLS 来源；等待真实一分钟，不推进虚拟时钟
- 目标能力：`ssh`、`private-docker`、`postgres`、`https`
- Oracle 来源：`database`、`api`、`network`、`filesystem`
- 有效性证明：`counterexample`
- 有效性证据：明确等待实际一分钟并比较 HTTPS 接收时间；结果及源基线记录在计划 §4.37，未执行前不标通过
- 超时：`15m`
- 敏感数据：只用合成原文/凭据；DSN 和原始日志不入 Git，输出不记录原文或 Token

前置条件：

- 沿用专用 PostgreSQL 脚本及冻结 store.test；不得指向业务数据库
- 无人员会话、无云原文或 Native 工作，单测仅核验真实调度与游标提交

执行步骤：

- 建立独立来源并立即运行 Consumer.Run
- 记录首次真实 HTTPS 列举时间，发送通知唤醒同一扫描路径
- 等待原一分钟周期下一次列举，核对不因唤醒重置周期
- 检查 PostgreSQL 来源代次/成功进度，取消并等待所有循环退出

可观察断言：

- 正常空闲真实周期为 59—65 秒，通知唤醒为三秒内，周期保持原一分钟起点
- 每次列举通过实际 TLS 与固定来源身份，成功进度写入 PG
- 调度不要求用户登录，取消后循环和租约回收；完整两云源与服务部署另验

反例与故障路径：

- 只有常量检查、虚拟时钟或模拟定时器不能作为本用例通过
- 超过周期窗口、唤醒未触发、游标未持久或循环不能退出均失败

清理：

- 仅删除本例数据行及临时 TLS 服务；外层删除合成凭据/专用容器、停止专用 daemon，核对业务容器不变

执行入口：

```bash
python3 test-env/scripts/server-mail-store-runtime-e2e.py
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-store-runtime-e2e.py
```

## `MAILMOD-T-012` 实际 PG 与 HTTPS 的云路由意图恢复及旧备份保护子集

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-033`、`MAILMOD-R-052`、`MAILMOD-R-058`、`MAILMOD-R-041`、`MAILMOD-R-054`、`MAILMOD-R-048`、`MAILMOD-R-040`、`MAILMOD-R-036`、`MAILMOD-R-062`、`MAILMOD-R-066`
- 需求复核摘要：`sha256:6960133b1f4cfe6a8dc0941edbf3d5d6ab44ce43b8808c9a722205baa8da38b0`
- 实现复核摘要：`sha256:f6334f5a49f5e73c401d0c86f7a58dfbc6f164bd96fc6374d98a359327e6f353`
- Fixture：finance 专用 PostgreSQL、正式 RouteSync、受控 TLS 云源和 DMS 回读；不是真实 Cloudflare 或完整地址移交验收
- 目标能力：`ssh`、`private-docker`、`postgres`、`https`
- Oracle 来源：`database`、`api`、`network`
- 有效性证明：`counterexample`
- 有效性证据：独立 TLS 服务提交云状态但返回 503；数据库直接核查持久操作，重建同步器及伪造未来版本反例，基线/结果记计划 §4.38
- 超时：`15m`
- 敏感数据：只用合成地址/Token；私有 DSN、日志不入 Git，不输出原文或真实凭据

前置条件：

- 冻结源码和 store/service 测试 ELF，使用既有专用数据库脚本，禁止业务数据库
- 云 HTTP 使用独立 Reader/Control；故障源持久提交路由后返回 503

执行步骤：

- 验证待确认投影不能发布，DMS 精确回读许可才允许登记操作
- 并发登记同一意图，确认网络前存在 prepared、POST 前存在 issued
- 源提交后丢失回执，重建同步器回读恢复且不重复写
- 确认关闭序号保留旧邮件原箱，拒绝拓宽、重开或未登记的新云版本
- 在临时 DMS 撤权及目录另一地址 pending 时保留已发布且未变的地址；新别名仍等待回读
- 云未确认或云返回后目录改变时，本地投影不得确认
- 实际 PG 与独立 TLS 提供商夹具运行正式 CloudflareRuleSync，分别注入创建/删除成功后 503，重建同步器读取持久意图并恢复；核对外部漂移不被覆盖及缓存不延后复查时间
- 对既有 applied 邮箱分别注入未知云版本、来源身份改变、公开规则漂移及临时不可达，检查本地授权、持久撤权、原收件地址和恢复后旧授权失效
- 独立建立非空 v20 来源库升级至 v21，核对已知修订/接受序号不变；实际 PG 并发启动、漏配、身份复用、缩容和不足预算均不得释放旧来源预留
- 以实际 PG 旧规则记录与独立 TLS API 运行新来源预检，确认旧入口及接收许可仍保留，漂移旧规则不能被新源接受
- 单独空数据库中预置非空 v22 来源记录，再启用 MAIL_FORWARD_UPGRADE 验证当前版本升级；常规脚本默认跳过此子例
- 模拟目标待验证与批次处理中，在已确认 DMS 和来源后验证本人本地凭据与撤权；原始待处理、混合冲突和目录变更不得放行

可观察断言：

- 意图/预期版本先持久；同一意图并发幂等，未 issued 的云变化不能被采纳
- 新同步器从匹配历史恢复实际 TLS 已提交但 503 的操作；不会读新版本后覆盖未知云状态
- 旧序号邮件仍指原箱，关闭不可拓宽/重开；临时登录或 DMS 撤权不关闭未变收信地址
- DMS 和源确认不替代最终 AD 新鲜检查；只证明确切子集，完整两源/移交/恢复另验
- 目录已撤销的开放云许可不得新增本地任务，即使云清理未确认；已有任务及其他有效地址仍可恢复
- 实际 PG 汇总保留待办/错误、未知观测和已知路由版本；未识别云版本留下固定告警，旧回读不能确认新配置
- 公开规则意图在已确认源版本之后持久，单地址租约排他；迟到创建只记录提供商配置并安排删除，不能重开源许可；本例不调用真实提供商
- 公开规则丢失回执只核对已有对象或删除结果，真实 API 前存在 issued；受控提供商符合第 141 轮实际观察的重复地址 409 语义，不能当真实云互通通过
- 明确来源不一致冻结旧邮箱授权并持久登记撤权，不改收件归属；普通来源超时保留既有本地访问；核对恢复后新授权可用而旧授权不复活。此例不替代完整 ANAS 恢复验收
- active/draining 的配置预留在 PG 重建后保持；漏配或缩容不腾出容量，并发不同新来源最多一方注册，失败事务不留半项；旧 poll 无路由状态也不能遗漏。本例不等于云端实际容量、正式排空退休或完整切换通过
- 替代源预检经实际 PG 核验旧规则事实，不发布第二个同地址规则、不撤下旧许可；完整真实来源切换另验
- 逐地址目标的来源/账号/区域/投递域不可漂移；并发发起只有一个成功，已发起状态跨重建保留，迟到响应只记历史，不复活已撤销归属；非空 v22 来源升级不改变已有版本、序号和容量预留
- 实际 PG 保存逐地址规则响应并要求独立回读；旧规则未确认删除时新地址版本不能建立规则，丢失删除回执可回读不存在恢复
- 实际 PG 多地址协调中，主地址超时或待验证不阻止同箱别名建立规则；别名撤销先关闭本地来源，删除响应丢失后回读恢复，主地址规则保留

反例与故障路径：

- 旧备份、未知操作、未确认 DMS、云回执丢失、并发旧请求晚到和目录中途改变
- 模拟源不作为真实 Cloudflare、NAS 全量恢复或 R-068 地址移交通过

清理：

- 清理本例源操作/绑定、投影与合成人员；删除外层凭据并停止专用 daemon，核对业务容器清单

执行入口：

```bash
python3 test-env/scripts/server-mail-store-runtime-e2e.py
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-store-runtime-e2e.py
```

## `MAILMOD-T-013` 正式 Go 客户端的真实 Cloudflare 逐地址规则合同

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-040`
- 需求复核摘要：`sha256:2f4156896651499a93893e38979a1ed32776593fe47c11ae7e2ea9b4a28d2420`
- 实现复核摘要：`sha256:4815a848254268bc4d9c96d9481d4ce1f7e36c43bbce959e4c8975a7596138a4`
- Fixture：本机正式 Go 客户端、真实 Cloudflare API、随机拒收 Worker 与 mail-poc.bengbu.cc.cd 地址；不改 DNS、不发信，不含 PG 或 DMS
- 目标能力：`cloudflare`、`https`、`private-secrets`
- Oracle 来源：`api`、`network`
- 有效性证明：`counterexample`
- 有效性证据：实际创建后的独立 GET、重复创建冲突和删除后的 GET；外层与 Go 客户端独立核对其他规则，结果及基线记邮件计划
- 超时：`8m`
- 敏感数据：Token 只从本机私有文件读取，不输出、不传 NAS；原始 API/测试日志在 Git 忽略的私有证据目录

前置条件：

- 现有管理 Token 只在本机 0600 文件，具备隔离 Worker 和授权测试子域规则权限
- 显式提供新建私有证据目录及本机编译的 ingress 测试程序；固定账号/区域，禁止复用既有地址或 Worker

执行步骤：

- 记录其他规则快照并创建随机拒收 Worker
- 正式 Go 客户端列举、创建规则、独立读取及逐项核验
- 再次创建同一完整地址，实际提供商应返回冲突且列表只有一项
- 正式 Go 客户端只删除精确己方规则，独立 GET 确认不存在
- 外层独立回读并清理本轮规则/Worker、移除私有测试输入及核对其他规则快照

可观察断言：

- 真实提供商响应满足正式 Go 客户端的 ID、名称、Worker、匹配条件及分页合同
- 同完整地址重复创建被拒绝；删除独立回读为不存在
- 其他规则快照不变，临时凭据文件及己方资源完成清理
- 仅为实际提供商配置合同子集，不能替代 SMTP、来源许可、DMS/RC 或完整 R-040 验收

反例与故障路径：

- 重复地址必须返回冲突，不能创建第二条规则
- 已有规则、外部漂移或清理失败不得覆盖/删除未知对象，记录失败并保留待核对状态

清理：

- 仅删除本例唯一命名且完整形状匹配的规则和随机 Worker；删除本机临时绑定，原管理 Token 留原位置

执行入口：

```bash
node test-env/scripts/mail-cloudflare-rules-e2e.mjs
```

有效性验证入口：

```bash
node test-env/scripts/mail-cloudflare-rules-e2e.mjs
```

## `MAILMOD-T-014` 邮件地址管理、权限及门户建号冲突入口

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-015`、`MAILMOD-R-014`
- 需求复核摘要：`sha256:36ee31ff91a14ac471df01c0968f8d2d77a3ca86157b635b7f64e1737abcbeff`
- 实现复核摘要：`sha256:4b7cba222cabb90dc6583fefdf4411f39955b7d2cb3eb13b4caae67386cdfcc8`
- Fixture：本机受控 IAM/目录 HTTP、正式邮件和门户 UI；专用 Docker 中的真实 PostgreSQL 与新建 MAILSCHEMA.INVALID 目录。真实 IAM 和完整邮件下游另验
- 目标能力：`https`、`browser`、`ssh`、`docker`
- Oracle 来源：`api`、`ui`、`database`
- 有效性证明：`counterexample`
- 有效性证据：源码/冻结基线、实际执行结果及范围限制记配对计划；入口不能改变 mail_ready 或替代 Go 授权
- 超时：`30m`
- 敏感数据：仅合成数据，不读取业务用户 Cookie、Token 或邮箱正文

前置条件：

- 只使用合成账号和受控 API；浏览器运行独立临时资料，不读取日常用户会话
- 远端仅使用明确授权目标、独立 Docker/containerd/网络/目录、合成账号和固定镜像；禁止接管已有资源

执行步骤：

- 在邮件中维护本人地址，管理员搜索并代办；门户旧地址路由返回 404，建号只读核对并链接邮件
- 拒绝异源、跨人员、过期认证、重复字段和无审计写入；在目录写边界撤销会话/管理员角色
- 八语言界面验证新增、移除确认、原操作重试、手机宽度；门户冲突返回后再次读取占用
- 在真实 PostgreSQL 从非空 v25 升级，验证审计与邮箱身份；在新建 Samba 上验证 Mail 适配器、受限 ACL、撤权、重放和门户地址竞争

可观察断言：

- 门户仅保留建号冲突检测及正式 mail Module 已授权入口，不再有地址写路由；创建提交仍核对目录占用
- 邮件写接口拒绝重复/大小写字段、null、未知字段和跨人员越权；过期认证需重新验证，不自动重放
- 写前持久记录审计，撤权或审计故障不伪报成功；未知操作继续使用原 ID 和版本
- 八语言、目标姓名及长地址手机布局可用；目录保存仍不表示邮件下游就绪
- 真实 LDAP 的 Mail 适配器可读取与受限写入；撤权后目录不变，门户建号和别名竞争仅一方成功；v25 升级保留邮箱身份且不伪造审计历史

反例与故障路径：

- IAM 拒绝、目录组撤销、隐藏/停用应用、外部同名或其他 Module、不安全 URL
- 受控后端结果不能当作公开无感登录已通过

清理：

- 关闭隔离浏览器和临时资料，停止测试 HTTPS 服务
- 按本轮名称与专属 Docker 清理容器，移除临时凭据并停止本轮引擎；保留私有证据

执行入口：

```bash
go test ./modules/user_portal/portal -run "TestPortalMail|TestCreationConflict"
go test ./modules/mail/service ./modules/mail/identity -run TestAddress
node test-env/playwright/mail-management-ui.test.mjs
go test ./modules/mail/store -run ^TestPostgreSQLAddressAudit
python3 test-env/scripts/server-mail-store-runtime-e2e.py
bash test-env/scripts/server-mail-directory-schema-e2e.sh addresses
```

有效性验证入口：

```bash
go test ./modules/user_portal/portal -run "TestPortalMail|TestCreationConflict"
go test ./modules/mail/service ./modules/mail/identity -run TestAddress
node test-env/playwright/mail-management-ui.test.mjs
bash test-env/scripts/server-mail-directory-schema-e2e.sh addresses
```

## `MAILMOD-T-015` 移交目标准备、撤下证明及原生拒收隔离子集

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-068`
- 需求复核摘要：`sha256:b47d081a1cb29f4e1110ebd339b5dccf7d3ed4cceb9ac2b02a87c1f1a225e65c`
- 实现复核摘要：`sha256:ad309986306cd01bb8b892b5f3077ac638f366d677237f81d9d44eb13827aa9c`
- Fixture：目录模型、正式读取/投影、finance 专用 PG 和实际 DMS；目录授权及供应商事实受控，不代表完整管理员移交；覆盖 Cloudflare→VPS 未完成规则阻止移交，及剩余默认地址已确认转发规则的严格匹配；2026-10-30 管理入口改归邮件，本用例仍只验内部移交子集，不证明新增管理员页面已完成
- 目标能力：`go`、`postgres`、`ssh`、`private-docker`
- Oracle 来源：`database`、`return-value`、`error-contract`、`api`、`runtime`、`network`
- 有效性证明：`counterexample`
- 有效性证据：配对计划逐轮记录目录、实际 PG 和原生结果；受控事实、原生过滤与真实 AD/供应商不混淆，未运行和失败均不算通过
- 超时：`15m`
- 敏感数据：记录只有 UUID/地址/意图摘要，不含密码、Cookie、Token 或邮件正文；原始日志在私有证据目录

前置条件：

- 只使用合成身份与专用数据库，真实 PG 阶段由既有服务器脚本驱动；普通本机跳过不计实机成功
- 原生拒收分支显式设 MAIL_DMS_TRANSFER_REJECT_TEST=1，其他原生模式均关闭

执行步骤：

- 保留冲突旧 claim，重复准备新人员的 pending 非登录邮箱；注入 Add 回执/回读丢失并重建目录客户端
- 读取既有多值 OwnershipHistory，检查严格字段、当前地址/owner/box 匹配及顺序无关；未知/重复/歧义不得采纳
- 核对无历史的旧 v1 投影字节与摘要不变；实际 PG 中即使携带合法形状回执也不能把 active 或 retained 旧地址转给新箱
- 实际 PG 核验全部来源、默认地址、已关闭旧绑定、版本与撤权完成后登记撤下证明；重复请求保持证明 UUID，登记不改变归属
- 真实 DMS 先证明复用地址归新箱，再导入已接受且绑定原箱的邮件；原生过滤拒收后检查新箱没有旧正文且未确认原文保留
- 已知证明并发消费为同一个 pending 新箱；注入后续地址冲突核对证明/人员/地址全部回滚；已关闭绑定的积压仍只能进入原箱

可观察断言：

- 准备只创建 pending 邮箱和无密码建号意图，既有 claim 不变、无人员对象，重试保持 target ID；没有地址占用仍不能开始建号
- 历史记录本身不授予权限，当前目录映射必须匹配，旧 v1 无历史投影的原摘要兼容
- 未知证明不能改变 PG 地址归属，失败事务不遗留新人员，原箱 protocol/storage/Roundcube 键保留；本子集不证明完整真实 AD/管理员端到端移交
- 遗漏/漂移/未完成事实不写证明；证明仅绑定确定目标且没有消费就不能给地址授权
- 原生拒收须有实际队列、过滤原因及原目标记录；夹具未进入拒收不能判隔离成功
- 新箱不继承原协议、存储或 Roundcube 键；变更原箱快照或重放不复活已关闭来源
- 已接受旧邮件经真实 Sieve reject 后，不得把包含旧内容的 DSN/MDN 发给新持有人；原始信封元数据及未确认原文保持

反例与故障路径：

- 已开始建号或不同资料意图不能被认作新准备目标；大写地址仍统一规范化
- 原主地址冒充可移交种类、同一 owner/box、丢失有效默认地址、未知/重复/大小写混淆 JSON 键、非当前历史及超限历史
- 不允许用未验证 AD 回执字符串绕过原地址占用

清理：

- 清除合成地址/箱/人员投影，删除运行凭据、停止专用 daemon 并核对业务容器不变

执行入口：

```bash
go test ./internal/directorymail ./modules/mail/identity ./modules/mail/store
python3 test-env/scripts/server-mail-store-runtime-e2e.py
python3 test-env/scripts/server-mail-dms-runtime-e2e.py
```

有效性验证入口：

```bash
go test ./internal/directorymail ./modules/mail/identity ./modules/mail/store
python3 test-env/scripts/server-mail-store-runtime-e2e.py
```

## `MAILMOD-T-016` 三邮箱原生冷启动及持久意图恢复

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-017`、`MAILMOD-R-033`
- 需求复核摘要：`sha256:142bb0db1bf66b5c14050eb4b88c3f8b6cffd078cec39895dfd43a308f2745c9`
- 实现复核摘要：`sha256:827141af655af9ccaf1a130b10fab98b3555070fbce857f2556b23a3ed3e443f`
- Fixture：固定 DMS 16.0.1 的全新私有容器；先三邮箱冷启动回读，再执行收信和 Roundcube 组合，禁止复用业务数据
- 目标能力：`ssh`、`private-docker`、`tls`、`smtp`
- Oracle 来源：`api`、`runtime`、`network`
- 有效性证明：`counterexample`
- 有效性证据：finance 冻结源 190 的首次部署实际出现三账号输入/同代校验点但仅一原生账号、PG 仅一 applied，R-017 检查及 UI 未误报成功；计划 §4.43 保留事故与恢复证据。
- 超时：`15m`
- 敏感数据：仅合成账号与邮件；原始日志和配置留私有目录，长期归档排除运行凭据

前置条件：

- 沿用 MAILMOD-T-006 的专用父目录、daemon、固定镜像及冻结 ELF 条件
- 首次冷启动账户文件为空；真实身份均为合成且不与其他原生测试重用
- 不使用 MAIL_DMS_COMBINED_ONLY 或 MAIL_DMS_TRANSFER_REJECT_TEST；它们不能宣称本用例执行

执行步骤：

- 原生 DMS 等待初始账号时连续提交三个不同邮箱意图，再等待逐箱实际确认
- 回读三个协议账号、存储、容量及 SMTP 地址路由；继续测试漂移恢复
- 显式启用重复回读时，在启动和配置漂移恢复后分别对三箱各检查五次，保留真实失败检查与状态；状态命令超时不得确认配置
- 单元补充初始化期间并发请求只有一个意图落盘、新修订阻塞和同修订修复
- 单元补充已保存多箱意图在监督进程启动前恢复完整配置，保留身份与历史 receipt

可观察断言：

- 首个真实邮箱可解除 DMS 空账号等待，但监测器未运行前不能确认应用或推进新配置
- 三箱最终由原生 Dovecot/Postfix 实际回读确认，不以输入文件或保存的 receipt 冒充生效
- 监测命令按独立有界时间等待，并遵守调用方较短截止时间；超时返回未确认及固定检查原因
- 写入中断后重试不改变协议身份，启动前恢复完整既有输入
- 必须先执行全新容器 cold-start.log；其他测试运行后的温热状态不算冷启动通过

反例与故障路径：

- 监测器未启动时新增箱或修订不得修改已保存代次
- 监测器不可用时历史已应用 receipt 必须返回未确认
- 只有一个原生账号而输入三箱时不得显示三箱就绪

清理：

- 只删除本轮带归属标记的隔离容器和网络、删除合成运行凭据并停止专用 daemon；业务容器清单必须保持

执行入口：

```bash
go test -race ./modules/mail/dms/...
python3 test-env/scripts/server-mail-dms-runtime-e2e.py
```

有效性验证入口：

```bash
go test -race ./modules/mail/dms/...
```

## `MAILMOD-T-017` 管理员显式选择直发与 SMTP 中继的路由和队列保护

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-069`、`MAILMOD-R-038`、`MAILMOD-R-047`
- 需求复核摘要：`sha256:22e787e02888d69a86e169e42268dbb151d1ea5c79348180e494cf1e67ce081e`
- 实现复核摘要：`sha256:6af1cce016850493fe5c2f6cc56d55f9ae9f45778bb1d3538b7be6f0c0424ff7`
- Fixture：受控浏览器和固定 DMS/Postfix，使用独立 Docker daemon、合成 SMTP 服务器与合成 DNS/域名；不连接业务队列
- 目标能力：`ssh`、`private-docker`、`tls`、`smtp`、`postgres`
- Oracle 来源：`runtime`、`network`、`database`
- 有效性证明：`counterexample`
- 有效性证据：finance 的实际未配置出站队列和已确认 126 Resend 测试见配套计划 §4.44；反例须证明已有队列不会被新直发配置暗中释放。
- 超时：`15m`
- 敏感数据：仅合成域名、凭据及邮件；实际外部 SMTP 与业务消息不得用于本测试

前置条件：

- 专用 anas-mail-runtime-test-N 目录和隔离 Docker daemon；固定 DMS 镜像及测试 ELF 已核对
- 仅合成邮箱、DNS、凭据和消息；真实外部直发验收单独执行
- 直发 TLS 策略由用户确认后执行对应正反例

执行步骤：

- 验证空配置保持 retry，直发仅能显式配置且不要求 SMTP 凭据
- 验证默认直发和按发件域覆盖与 Resend/兼容 SMTP 共存，实际原生 Postfix 路由及认证不串用
- 旧队列存在时验证未配置→直发以及中继→直发均阻塞，消息和原配置不改变
- 核验配置引导可选择直发、无需提供 Secret，未知 DNS/投递状态不显示就绪
- 模拟直发 TLS 可用及不可用，按已确认策略核验结果
- 队列目录缺失、残缺或失效时拒绝切换；管理员只读观察实际 Postfix 队列，说明结果可能漏项且含入站邮件
- 真实工作区配置事务验证完整发信路由与受管密码原子提交、旧配置及旧秘密并发校验、审计失败和丢回执后的只读核对
- 更新默认发信服务时保留按域覆盖和密码，数量已满时不自动删除服务
- 受限宿主读取和提交前重新检查服务授权与审计，提交前撤权不改变配置
- 受限 Unix 套接字只接受独立发信授权，收件令牌不得修改发信配置，撤权后拒绝请求；宿主操作期间撤权或身份变化时不得返回成功
- 管理员以当前会话和已保存草稿提交默认发信配置；提交后草稿变化或读取失败时返回未知，检查临时密码、页面未知结果提示与禁止盲目重试
- 隔离非 root 邮件服务经 TLS Unix 套接字调用真实宿主和工作区事务，核对合成直发及中继配置和业务容器不变

可观察断言：

- 未选择出站时只保留 retry，不自动使用公网直发
- 直发不复用或泄露 SMTP 密钥；不同发件域使用明确指定的出口
- 待发队列存在时不静默改投，失败不删除或改写邮件
- 仅保存配置草稿不等同端口、身份认证和真实公网投递通过
- 队列检查仅展示有邮件、未观察到或未知，不返回地址、队列 ID 或邮件内容；未观察到不能证明可切换

反例与故障路径：

- 将旧队列转到直发或另一 SMTP 服务、暗中使用默认中继替代直发必须失败
- 未配置、额外凭据或非法输入不能触发直发
- 未进行 SPF/DKIM/PTR/DMARC 及真实收件确认不得报告公网已就绪

清理：

- 只删除本轮隔离容器、网络和合成凭据；停止专用 daemon 并比较业务容器清单

执行入口：

```bash
go test -race ./modules/mail/smtpconfig ./modules/mail/dms/... ./modules/mail/store ./modules/mail/service
go test -race ./internal/api/httpapi ./cmd/anasd ./modules/mail/outbound ./internal/runner -run "TestOutboundCommit|TestMailOutboundSnapshot|TestDefaultConfig|TestMailOutboundHost|TestServiceMailOutbound"
node test-env/playwright/mail-setup-ui.test.mjs
python3 test-env/scripts/server-mail-dms-runtime-e2e.py
```

有效性验证入口：

```bash
go test ./modules/mail/smtpconfig ./modules/mail/dms -run "TestDirect|TestUnconfiguredQueue"
```

## `MAILMOD-T-018` 普通用户区分本地邮箱与未验证公网收发

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-071`
- 需求复核摘要：`sha256:18fad132435a98155759f6a92675ae7a193ad0f55e7e1dc8247f9bbc2f458dd1`
- 实现复核摘要：`sha256:a4b9701997552192ac7dac6a5382ea93c84495a3844d0815ab6b1deb9ef86f7a`
- Fixture：受控目录、会话和浏览器，显示本人邮箱的本地状态及当前未验证提示
- 目标能力：`browser`
- Oracle 来源：`ui`、`api`
- 有效性证明：`counterexample`
- 有效性证据：受控目录/浏览器仅覆盖首页未验证提示，不代替实际公网检查或 Roundcube 内提示。
- 超时：`5m`
- 敏感数据：仅合成账号和地址

前置条件：

- 使用合成邮箱与受控 API，不访问实际用户邮件或真实服务

执行步骤：

- 以本人会话加载已确认和未确认的本地箱
- 验证八语言首页均提示公网收发未验证，普通用户不能看到管理员配置入口
- 验证会话退出或目录不可用后不保留人员数据

可观察断言：

- 本地投影通过只标本地邮箱可用，不把它当作公网可收发
- 未验证时显示联系管理员，不泄露其他人员或内部配置
- 失效会话不能返回或保留人员数据

反例与故障路径：

- 本地投影通过时不能伪报公网收发已验证
- 目录故障或登出后不得继续显示邮箱和提示

清理：

- 关闭隔离浏览器和会话；不修改业务资源

执行入口：

```bash
go test -race ./modules/mail/service -run TestMailboxPageRequiresCurrentPersonnelAndReportsAppliedState
node test-env/playwright/mail-home-ui.test.mjs
```

有效性验证入口：

```bash
go test ./modules/mail/service -run TestMailboxPageRequiresCurrentPersonnelAndReportsAppliedState
```

## `MAILMOD-T-019` 实际出站路由回读与未配置提示

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-070`、`MAILMOD-R-071`
- 需求复核摘要：`sha256:9a1c49e16d9b83e7e7088af47f7790f44e9ed8bee82926e7f4a55be2512fc55d`
- 实现复核摘要：`sha256:e9f577970e68e8a709f4283d3554fdd0de7d397eb8e21eeda597f302489e7e48`
- Fixture：受控管理员及用户页面与独立 DMS/Postfix，使用合成邮箱和专用 Docker daemon
- 目标能力：`browser`、`private-docker`、`tls`
- Oracle 来源：`runtime`、`api`、`ui`
- 有效性证明：`counterexample`
- 有效性证据：实际 Postfix 回读仅验证路由粗粒度状态，不代替 DNS、公网或收件确认。
- 超时：`15m`
- 敏感数据：仅合成凭据和邮箱

前置条件：

- 不连接业务邮件队列，DMS 使用固定基础镜像及合成凭据

执行步骤：

- 读取未配置 Postfix 的默认路由及覆盖项，核验管理员与用户提示
- 读取有直发或中继配置的实际路由，只显示未验证实际投递
- 拒绝未认证控制请求及异常响应；保存草稿不能改变已读取的运行配置
- 管理员显式检查 Postfix 全局队列，只显示有邮件、未观察到或未知，复核权限并标示观察时间

可观察断言：

- 只有默认 retry 且不存在覆盖或 relayhost 时可判未配置
- 读取失败和未知响应不报告可用，其他路由不冒充投递成功
- 普通用户只能看到粗粒度结果，不能读取密钥或内部配置

反例与故障路径：

- 未认证客户端不能访问内部状态
- 伪造通过、泄露端点及错误响应不能作为有效结果

清理：

- 仅移除隔离容器、网络和合成凭据

执行入口：

```bash
go test -race ./modules/mail/dms ./modules/mail/service
node test-env/playwright/mail-setup-ui.test.mjs
python3 test-env/scripts/server-mail-dms-runtime-e2e.py
```

有效性验证入口：

```bash
go test ./modules/mail/dms -run TestOutboundStatus
```

## `MAILMOD-T-020` 直接收件草稿及离线风险提示

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-073`
- 需求复核摘要：`sha256:62c831cb00a33b8d26c61126c09ca2b55016dcd891393760176a75e2b637ca12`
- 实现复核摘要：`sha256:9630a13d457ff78229bff39a4945f3c7b38212c73f81593d3ee24c8586370b0d`
- Fixture：受控管理员页面和合成草稿，公网监听与 DNS 不发生变更
- 目标能力：`browser`
- Oracle 来源：`api`、`ui`
- 有效性证明：`counterexample`
- 有效性证据：仅验证草稿和提示，不代替公网 SMTP、安全收件或 NAS 离线验收。
- 超时：`5m`
- 敏感数据：仅合成域和密钥引用

前置条件：

- 页面使用受控 API、合成域名与非秘密草稿

执行步骤：

- 选择直接收件，检查离线与投递风险提示
- 保存直接收件草稿，检查不携带云端来源密钥或云存储限额
- 检查未执行真实检测时不能启用

可观察断言：

- 直接收件是管理员可明确选择的独立草稿，云服务保留
- NAS 离线需依赖发件方重试，不能保证保管或最终送达
- 草稿保存不能修改公网 DNS、启用监听或伪报就绪

反例与故障路径：

- 直接收件草稿带云来源或通知 Secret 被拒绝
- 未核验真实入口时启用按钮必须保持禁用

清理：

- 关闭受控浏览器，不修改业务资源

执行入口：

```bash
go test -race ./modules/mail/store ./modules/mail/service
node test-env/playwright/mail-setup-ui.test.mjs
```

有效性验证入口：

```bash
go test ./modules/mail/store ./modules/mail/service -run "TestDirectReceiving"
```

## `MAILMOD-T-021` 公网 SMTP 不得伪造云导入回执

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-073`、`MAILMOD-R-057`、`MAILMOD-R-058`
- 需求复核摘要：`sha256:f73c9d8baa55402222e14f35ef30b72e397c83493c0e928255cfb6b35c8add75`
- 实现复核摘要：`sha256:0367e4db163c59acc38932e3dbca405c68569a3485bc47ab7864302fa69a4827`
- Fixture：隔离 DMS/Postfix/Dovecot 与合成用户和邮件，外部 SMTP 伪造内部跟踪头
- 目标能力：`private-docker`、`smtp`、`tls`
- Oracle 来源：`runtime`、`network`
- 有效性证明：`counterexample`
- 有效性证据：需先在实际 Postfix/Dovecot 上重现或排除，再于修复后以相同反例复验。
- 超时：`15m`
- 敏感数据：仅合成邮箱、标记与正文

前置条件：

- 专用隔离 Docker daemon，不发布公网端口，不使用业务邮件

执行步骤：

- 准备本地测试邮箱及未提交的云导入目标
- 通过普通 SMTP 投递含伪造跟踪头的邮件
- 实际在邮箱观察该伪造邮件后核验云导入不能标 stored 或 processed
- 正常受控云导入仍可回读并保持原文
- 在同网络独立容器核验普通 SMTP 可连而内部导入端口不可连

可观察断言：

- 外部可控跟踪头不能制造云端交付确认
- 正常云导入仍能证明目标箱收件且不重复
- 云导入专用监听不能由同网络其他容器访问

反例与故障路径：

- 伪造邮件尚未到箱、没有发生实际 SMTP 或跳过观察不计通过
- 不同消息复用可见跟踪头不能伪造完成

清理：

- 只清理独立容器、网络和合成凭据

执行入口：

```bash
python3 test-env/scripts/server-mail-dms-runtime-e2e.py
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-dms-runtime-e2e.py
```

## `MAILMOD-T-022` Roundcube 收件箱状态、提交提示与会话撤销

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-071`
- 需求复核摘要：`sha256:18fad132435a98155759f6a92675ae7a193ad0f55e7e1dc8247f9bbc2f458dd1`
- 实现复核摘要：`sha256:5ef9a2f3115393af3762aa33b262d664d7b52054dc33724cb41e670610a4a99e`
- Fixture：合成 Roundcube 登录会话、受控 Go 身份和 PHP 渲染，不接触业务邮箱
- 目标能力：`http`、`php`
- Oracle 来源：`api`、`ui`
- 有效性证明：`counterexample`
- 有效性证据：隔离 PHP 渲染与 Go 授权单测不能代替真实 Roundcube 浏览器及公网验证。
- 超时：`2m`
- 敏感数据：仅合成账号和地址

前置条件：

- 使用受控服务 Token 与合成会话；无真实凭据

执行步骤：

- 仅对收件箱主页面请求粗粒度状态
- 验证未配置、未知和公网未验证的提示并转义文案
- 验证八种语言的发信确认仅表示本地 SMTP 接收且最终投递未知，发送错误和草稿提示不变
- 在状态读取期间撤销会话，拒绝返回状态
- 真实隔离 Roundcube 收件箱显示 DMS 实际回读的未配置提示
- 真实隔离 Roundcube 向本人提交邮件并检查 SMTP 成功提示；伪造发件地址提交时不得显示成功

可观察断言：

- 未知不能显示正常，非主页面与未登录会话不插入提示
- 撤销会话不能得到状态响应
- 提示仅包含可理解信息及邮件管理入口
- 成功提示不声称对方服务器或收件箱收到，失败与草稿提示不被替换；该子集不证明逐封逐收件人状态
- 真实隔离 Roundcube 主界面显示未配置状态；不可将模拟 PHP 渲染当作真实 UI 通过
- 真实 Roundcube 的 SMTP 成功提示仅表示本地接收；拒绝时不得显示成功，不以这项子集声称逐封追踪完成

反例与故障路径：

- 伪造服务授权或重复状态头不得获得状态
- 状态读取期间撤销会话不得继续显示

清理：

- 结束隔离进程，不修改业务邮箱

执行入口：

```bash
go test -race ./modules/mail/service -run TestWebmailSessionOptionallyReturnsCoarseStatus
sh test-env/scripts/mail-roundcube-status-test.sh
```

有效性验证入口：

```bash
go test ./modules/mail/service -run TestWebmailSessionOptionallyReturnsCoarseStatus
sh test-env/scripts/mail-roundcube-status-test.sh
```

## `MAILMOD-T-023` Cloudflare 安装预检分页冲突与凭据保护

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-072`
- 需求复核摘要：`sha256:33ffb2ebebd7d7ea598378773afbd646c1eb4c755f281dbea90dcc17bff912aa`
- 实现复核摘要：`sha256:0a0db79fb0561645d3d42eba215c08d697d53caa4fc26e162d7b27e5e67a9f02`
- Fixture：合成 Cloudflare 只读 API 与本机临时凭据文件
- 目标能力：`http`
- Oracle 来源：`api`
- 有效性证明：`counterexample`
- 有效性证据：仅验证受控只读预检，不验证写入权限、云上安装或真实额度。
- 超时：`2m`
- 敏感数据：仅合成凭据

前置条件：

- 不连接真实 Cloudflare，不创建资源

执行步骤：

- 检查 Token 状态、Worker 和每页 R2 bucket
- 验证分页后的重名和重复游标
- 以不安全文件权限和符号链接尝试读取凭据

可观察断言：

- 预检只能发送 GET，不回显凭据
- 重名、分页异常和权限不明不能伪报安装完成
- 不安全凭据文件在请求前被拒绝

反例与故障路径：

- 后续页的同名 bucket 不得漏检
- 提供商异常不得回显敏感内容

清理：

- 删除合成临时凭据

执行入口：

```bash
node modules/mail/cloudflare/install-preflight.test.mjs
```

有效性验证入口：

```bash
node modules/mail/cloudflare/install-preflight.test.mjs
```

## `MAILMOD-T-024` 真实 Cloudflare 安装前只读检查

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-072`
- 需求复核摘要：`sha256:33ffb2ebebd7d7ea598378773afbd646c1eb4c755f281dbea90dcc17bff912aa`
- 实现复核摘要：`sha256:fc38480cbe9c3e581606a0c9c60a9e107a212ba8152982db0248f906b62caec7`
- Fixture：明确授权的 Cloudflare 测试账号、私有 Token 和随机合成资源名
- 目标能力：`network`、`cloudflare`
- Oracle 来源：`network`、`api`
- 有效性证明：`counterexample`
- 有效性证据：只覆盖真实只读子集，不验证安全安装、故障恢复或 R-072 完整验收。
- 超时：`2m`
- 敏感数据：凭据文件仅本地读取，不在输出中记录

前置条件：

- 已授权只读访问，无资源创建或 DNS 变更

执行步骤：

- 以私有凭据文件查询真实 Token、Worker 及 R2 bucket
- 核对写权限、计费和安装结果仍为未知或未开始

可观察断言：

- 真实账号可完成只读查询且不创建资源
- 读取成功不代表写权限、额度或邮件接入成功

反例与故障路径：

- 未指定凭据时在任何提供商请求前失败

清理：

- 不创建资源；测试凭据仍由原授权期限控制

执行入口：

```bash
node test-env/scripts/mail-cloudflare-preflight-e2e.mjs
```

有效性验证入口：

```bash
node test-env/scripts/mail-cloudflare-preflight-e2e.mjs
```

## `MAILMOD-T-025` Cloudflare Worker 创建冲突与受控清理

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-072`
- 需求复核摘要：`sha256:33ffb2ebebd7d7ea598378773afbd646c1eb4c755f281dbea90dcc17bff912aa`
- 实现复核摘要：`sha256:d2b1405f31bbb39aea67dc0f34f935d4d8d212fcd5c6f76688376eac53c173a3`
- Fixture：授权测试账号、随机隔离 Worker、私有凭据与新建追加式日志
- 目标能力：`network`、`cloudflare`
- Oracle 来源：`network`、`api`
- 有效性证明：`counterexample`
- 有效性证据：真实同名反例仅验证创建和受控删除；请求丢失、版本部署及完整安装仍需故障注入。
- 超时：`3m`
- 敏感数据：仅本地读取测试凭据，不写入日志或输出

前置条件：

- 明确提供私有凭据与不存在的日志路径；不修改邮件路由或 DNS

执行步骤：

- 先持久记录创建意图，再创建随机 Worker 并按不可变 ID 回读
- 对同名资源再次创建，确认拒绝码并验证原对象不变
- 核对 ID 与名称后删除本次资源并回读确认

可观察断言：

- 同名创建不能覆盖原 Worker
- 归属不明或网络结果未知时不盲目删除或宣称成功
- 只读结果与安装及邮件投递状态分别记录

反例与故障路径：

- 同名请求必须返回观察到的明确冲突
- 丢失创建回执不能盲目重试或接管同名对象

清理：

- 按本轮确认的 ID 和名称删除随机测试 Worker；未知结果保留日志并停止

执行入口：

```bash
node test-env/scripts/mail-cloudflare-create-only-e2e.mjs
```

有效性验证入口：

```bash
node test-env/scripts/mail-cloudflare-create-only-e2e.mjs
```

## `MAILMOD-T-026` Cloudflare 资源预留意图与中断恢复

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-072`
- 需求复核摘要：`sha256:33ffb2ebebd7d7ea598378773afbd646c1eb4c755f281dbea90dcc17bff912aa`
- 实现复核摘要：`sha256:41608bbd0a386b2d2b95f8fb6dfc1913da507c400b3be05a8d8c7abd286fbd71`
- Fixture：私有临时日志和受控 Cloudflare 创建与回读客户端
- 目标能力：`filesystem`
- Oracle 来源：`filesystem`、`api`
- 有效性证明：`fault-injection`
- 有效性证据：受控客户端故障注入不证明真实 Cloudflare 的中断恢复或 bucket 身份语义。
- 超时：`2m`
- 敏感数据：仅合成资源名和 ID

前置条件：

- 不连接真实云账号，测试目录由当前用户独占

执行步骤：

- 持久记录创建意图并执行受控 Worker 和 bucket 创建
- 分别模拟两个创建阶段的回执丢失后重新打开日志
- 模拟回读暂时故障、同名冲突、并发锁和部分日志

可观察断言：

- 未知结果不自动重试或认领同名对象
- 已确认资源须重新回读后才能继续
- 不安全路径、损坏日志和并发安装不能修改云状态

反例与故障路径：

- 两个创建阶段丢失响应后不能再次创建
- 回读故障时不能创建后续 bucket

清理：

- 测试临时目录自动删除

执行入口：

```bash
go test -race ./modules/mail/cloudflare/installer
```

有效性验证入口：

```bash
go test -race ./modules/mail/cloudflare/installer
```

## `MAILMOD-T-027` Cloudflare R2 空桶创建、身份回读和安全清理

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-072`
- 需求复核摘要：`sha256:33ffb2ebebd7d7ea598378773afbd646c1eb4c755f281dbea90dcc17bff912aa`
- 实现复核摘要：`sha256:b1d5ac9857746106d5ce6f46b01d7fbe601feac35b5d1d6a2499ac783936b3d1`
- Fixture：授权 R2 测试账号、随机空桶与私有追加日志
- 目标能力：`network`、`cloudflare`
- Oracle 来源：`network`、`api`
- 有效性证明：`counterexample`
- 有效性证据：仅验证随机空桶的真实回读和同名反例；桶身份不可变性、非空故障和丢失回执仍需独立验证。
- 超时：`3m`
- 敏感数据：只读取本地测试凭据，日志不包含凭据或邮件

前置条件：

- 明确提供私有凭据与不存在的日志路径；不操作现有 bucket 或邮件

执行步骤：

- 记录意图后创建随机空桶，并独立回读创建元数据
- 验证同名创建的明确冲突且原桶不变
- 确认元数据与空对象列表后删除测试空桶并回读 404

可观察断言：

- 同名创建不能覆盖已有 bucket
- 未确认归属、内容或创建结果时不得删除
- 对未交付邮件不执行任何清理

反例与故障路径：

- 同名请求必须返回明确冲突
- 桶非空或归属未知时必须保留并停止

清理：

- 仅按匹配的创建元数据及空列表删除本轮随机桶；未知时保留日志

执行入口：

```bash
node test-env/scripts/mail-cloudflare-r2-identity-e2e.mjs
```

有效性验证入口：

```bash
node test-env/scripts/mail-cloudflare-r2-identity-e2e.mjs
```

## `MAILMOD-T-028` Cloudflare 预留客户端固定目标与异常分类

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-072`
- 需求复核摘要：`sha256:33ffb2ebebd7d7ea598378773afbd646c1eb4c755f281dbea90dcc17bff912aa`
- 实现复核摘要：`sha256:9a32565356ca9240fade6154d68ee63f091cc2845d6d5a163e955a015f2d128a`
- Fixture：固定 Cloudflare 目标的受控 HTTP transport 与合成资源和 Token
- 目标能力：`http`
- Oracle 来源：`api`
- 有效性证明：`counterexample`
- 有效性证据：受控响应仅验证客户端分类，不证明真实云上原子性或完整安装。
- 超时：`2m`
- 敏感数据：仅合成 Token

前置条件：

- 不发送真实网络请求

执行步骤：

- 模拟 Worker 和 bucket 创建、身份回读
- 模拟同名冲突、非预期错误、重定向和身份变化
- 检查服务端响应不暴露凭据

可观察断言：

- 凭据只发往固定 HTTPS 目标，不跟随重定向
- 只有明确的冲突码才视为已拒绝，其他异常保持未知
- bucket 元数据变化阻断恢复

反例与故障路径：

- 无关 409 和 5xx 不当作安全可重试
- 元数据变化不继续安装

清理：

- 只创建进程内 HTTP 对象

执行入口：

```bash
go test -race ./modules/mail/cloudflare/installer
```

有效性验证入口：

```bash
go test -race ./modules/mail/cloudflare/installer
```

## `MAILMOD-T-029` Cloudflare 受管资源预留与重复回读

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-072`
- 需求复核摘要：`sha256:33ffb2ebebd7d7ea598378773afbd646c1eb4c755f281dbea90dcc17bff912aa`
- 实现复核摘要：`sha256:780b89e2f961d94e546a802111f579bd153d979d80f378c55a3a0820b9217155`
- Fixture：明确授权的 Cloudflare 测试账号、私有日志及随机 Worker/R2 空桶
- 目标能力：`network`、`cloudflare`、`filesystem`
- Oracle 来源：`network`、`api`、`filesystem`
- 有效性证明：`counterexample`
- 有效性证据：真实随机资源测试仅覆盖创建、回读及清理；真实回执丢失、Worker 发布和完整安装仍待故障注入。
- 超时：`4m`
- 敏感数据：Token 仅本地读取，私有日志不包含 Token

前置条件：

- 提供私有测试凭据和当前用户独占的空测试目录；不改路由或 DNS

执行步骤：

- 持久记录操作并创建随机 Worker 和 R2 空桶
- 再次执行预留，验证只读回查且不创建重复资源
- 按 ID、元数据和空列表确认后清理测试资源并回读 404

可观察断言：

- 真实重复执行不重复创建
- 未知归属或非空 bucket 保留，不能盲目删除
- 不上传 Worker、不启用邮件路由或声称收信成功

反例与故障路径：

- 未指定凭据或测试目录不得执行真实云操作
- 未知创建结果不能自动认领或删除

清理：

- 只删除经本次创建记录、Worker ID 或 bucket 元数据及空对象列表确认的随机资源

执行入口：

```bash
go test -run TestCloudflareReservationReal ./modules/mail/cloudflare/installer
```

有效性验证入口：

```bash
go test -run TestCloudflareReservationReal ./modules/mail/cloudflare/installer
```

## `MAILMOD-T-030` 真实云资源创建后模拟回执丢失与重启

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-072`
- 需求复核摘要：`sha256:33ffb2ebebd7d7ea598378773afbd646c1eb4c755f281dbea90dcc17bff912aa`
- 实现复核摘要：`sha256:e9272ecc39d691b52804aba4c2602a418f9fba2c71ba69f45acf938eaa91c0b0`
- Fixture：授权 Cloudflare 测试账号、随机 Worker/R2 与只供测试清理使用的独立见证
- 目标能力：`network`、`cloudflare`、`filesystem`
- Oracle 来源：`network`、`api`、`filesystem`
- 有效性证明：`fault-injection`
- 有效性证据：在真实云资源成功后由测试包装器模拟回执丢失，不等同于网络中途断连或完整安装恢复。
- 超时：`4m`
- 敏感数据：仅本地读取 Token；私有日志和见证不包含 Token

前置条件：

- 明确提供私有测试凭据、空测试目录及 Worker 或 bucket 故障阶段

执行步骤：

- 真实云接口成功创建随机资源后，由测试包装器丢弃回执
- 重启并重新打开持久日志，确认未知结果不再调用创建
- 测试见证独立核对资源及空桶后清理随机资源

可观察断言：

- 真实资源存在但响应被丢弃时保持未知且不重复创建
- 正式安装代码不得使用测试专用见证认领未知资源
- 仅测试见证可协助清理经独立回读确认的随机资源

反例与故障路径：

- Worker 或 R2 丢失回执后重新启动不得重发创建
- 没有测试见证时不得推断未知资源归属

清理：

- 以测试见证、独立 Worker ID 或 bucket 元数据及空列表清理本轮资源

执行入口：

```bash
go test -run TestCloudflareReservationLostReplyReal ./modules/mail/cloudflare/installer
```

有效性验证入口：

```bash
go test -run TestCloudflareReservationLostReplyReal ./modules/mail/cloudflare/installer
```

## `MAILMOD-T-031` Worker 版本请求的源码、绑定及回读校验

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-072`
- 需求复核摘要：`sha256:33ffb2ebebd7d7ea598378773afbd646c1eb4c755f281dbea90dcc17bff912aa`
- 实现复核摘要：`sha256:cdba2f927919a423eb08afec2c1b7e6af05de0b6329a639c53afe1ddff74355c`
- Fixture：固定来源和受控 Cloudflare HTTP transport、合成源凭据
- 目标能力：`http`
- Oracle 来源：`api`
- 有效性证明：`counterexample`
- 有效性证据：受控响应不证明版本部署、运行时凭据或实际收信。
- 超时：`2m`
- 敏感数据：仅合成随机凭据

前置条件：

- 不访问真实云，不输出凭据

执行步骤：

- 生成固定 Worker 模块和区分 Reader/Control 的部署请求
- 模拟按不可变 Worker ID 发布及读取版本
- 修改源码或输入并验证拒绝

可观察断言：

- 仅向固定 Cloudflare HTTPS Worker ID 提交
- 源码或非秘密绑定不符时不确认
- Secret 内容与提供商错误不出现在错误中

反例与故障路径：

- 两个 source 凭据相同时不得发出请求
- 变更模块内容的回读不能确认

清理：

- 只创建进程内 HTTP 对象

执行入口：

```bash
go test -race ./modules/mail/cloudflare/installer
```

有效性验证入口：

```bash
go test -race ./modules/mail/cloudflare/installer
```

## `MAILMOD-T-032` 隔离 Worker 版本发布和绑定回读

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-072`
- 需求复核摘要：`sha256:33ffb2ebebd7d7ea598378773afbd646c1eb4c755f281dbea90dcc17bff912aa`
- 实现复核摘要：`sha256:03191d376ebf09d9be7a11ae41693027f73bbb96fdcc62210f630976ba676ca6`
- Fixture：授权测试账号、随机 Worker/R2 空桶、虚构收件域和合成源凭据
- 目标能力：`network`、`cloudflare`、`filesystem`
- Oracle 来源：`network`、`api`、`filesystem`
- 有效性证明：`counterexample`
- 有效性证据：真实版本与元数据回读不证明源凭据值、定时任务或实际 SMTP/DMS 收信。
- 超时：`5m`
- 敏感数据：随机源凭据写入 0600 私有文件，不进入操作日志；确认资源清理后删除，失败则保留供恢复

前置条件：

- 明确提供私有凭据、空测试目录和版本测试开关；不配置邮件路由

执行步骤：

- 预留随机 Worker 与 R2 空桶并持久记录发布意图
- 确认 Worker 无既有部署后按不可变 ID 发布固定版本
- 重新打开日志并验证当前生效版本、源码及非秘密绑定
- 依次核验删除 Worker 和空桶

可观察断言：

- 发布版本的源码及非秘密配置与固定输入一致，当前部署为该版本
- 重启回读不会再次发布
- 无邮件路由、通知目标或真实用户数据
- 仅删除本轮已核验资源
- 重开日志后从私有文件恢复相同源凭据，不重新生成

反例与故障路径：

- 未知发布结果不能直接当作成功
- 源码或非秘密绑定不匹配不能确认

清理：

- 先验证并删除随机 Worker，再验证空桶并删除

执行入口：

```bash
go test -run TestCloudflareVersionReal ./modules/mail/cloudflare/installer
```

有效性验证入口：

```bash
go test -run TestCloudflareVersionReal ./modules/mail/cloudflare/installer
```

## `MAILMOD-T-033` 真实 Worker 发布后模拟回执丢失

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-072`
- 需求复核摘要：`sha256:33ffb2ebebd7d7ea598378773afbd646c1eb4c755f281dbea90dcc17bff912aa`
- 实现复核摘要：`sha256:5fa2948085393469720af3620ef17bc6b817c0160381da09289983f3cccd99db`
- Fixture：授权 Cloudflare 测试账号、随机 Worker/R2 空桶及仅测试使用的版本见证
- 目标能力：`network`、`cloudflare`、`filesystem`
- Oracle 来源：`network`、`api`、`filesystem`
- 有效性证明：`fault-injection`
- 有效性证据：在真实云版本成功后模拟丢回执，不覆盖任意网络故障、定时维护或实际收件。
- 超时：`5m`
- 敏感数据：随机源凭据写入 0600 私有文件，不进入操作日志；确认资源清理后删除，失败则保留供恢复

前置条件：

- 明确提供私有凭据、空测试目录和发布回执丢失测试开关，不启用邮件路由

执行步骤：

- 按持久意图对随机 Worker 发布固定版本
- 由测试包装器丢弃成功回执，独立见证确认版本已实际生效
- 重开日志，验证安装器保持未知且不再发布，再核验清理测试资源

可观察断言：

- 版本实际生效但回执丢失时不得伪报成功或重复发布
- 生产协调器不使用测试专用见证接管未知版本
- 仅删除经归属核验的随机测试资源
- 重开日志后从私有文件恢复相同源凭据，不重新生成

反例与故障路径：

- 发布回执丢失后重启不得再次发布
- 资源归属不明时不得清理

清理：

- 先按不可变 ID 验证并删除测试 Worker，再验证空桶后删除

执行入口：

```bash
go test -run TestCloudflareVersionLostReplyReal ./modules/mail/cloudflare/installer
```

有效性验证入口：

```bash
go test -run TestCloudflareVersionLostReplyReal ./modules/mail/cloudflare/installer
```

## `MAILMOD-T-034` 云收件源私有凭据持久化及失败关闭

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-072`
- 需求复核摘要：`sha256:33ffb2ebebd7d7ea598378773afbd646c1eb4c755f281dbea90dcc17bff912aa`
- 实现复核摘要：`sha256:fb5ab0235e201c7c36daa84750687cc47dfe08acad20475ca4ad540bf2c34af6`
- Fixture：受控安装日志及 0700 临时目录
- 目标能力：`filesystem`
- Oracle 来源：`api`
- 有效性证明：`fault-injection`
- 有效性证据：本机故障注入不证明已交接到正式服务或实际收信。
- 超时：`2m`
- 敏感数据：仅合成随机源凭据

前置条件：

- 已预留的合成 Worker 与 R2 资源

执行步骤：

- 生成私有源凭据并重新打开安装日志
- 检查配置变更、损坏、符号链接和发布后凭据丢失

可观察断言：

- 0600 私有文件重启后恢复相同凭据，日志不包含明文
- 不合法输入不产生文件，已发布后丢失不再生成

反例与故障路径：

- 损坏文件、符号链接不能作为有效凭据
- 更改输入不能复用既有凭据

清理：

- 测试临时目录由测试框架删除

执行入口：

```bash
go test -race ./modules/mail/cloudflare/installer
```

有效性验证入口：

```bash
go test -race ./modules/mail/cloudflare/installer
```

## `MAILMOD-T-035` Worker 定时维护候选的写入与故障关闭

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-072`
- 需求复核摘要：`sha256:33ffb2ebebd7d7ea598378773afbd646c1eb4c755f281dbea90dcc17bff912aa`
- 实现复核摘要：`sha256:2632edbafbfc6efc8f98e5c2747067bc02a244a1f1a94682470a9f8e5e4b7544`
- Fixture：受控 Worker 客户端和私有日志
- 目标能力：`filesystem`
- Oracle 来源：`api`
- 有效性证明：`fault-injection`
- 有效性证据：受控客户端不证明 Cloudflare 定时触发、传播或实际清理。
- 超时：`2m`
- 敏感数据：仅合成测试凭据

前置条件：

- 已确认的合成 Worker 版本

执行步骤：

- 确认原有计划为空后同步写入意图并设置每分钟计划
- 模拟回执丢失并重启
- 检查已有计划和不完整回读

可观察断言：

- 计划存在时不覆盖，确认成功后重复执行只回读
- 回执丢失重启保持未知且不重发
- 缺少计划列表不能当成空列表

反例与故障路径：

- 已有计划时不得覆盖
- 不完整响应不得判作空列表

清理：

- 测试临时目录由测试框架删除

执行入口：

```bash
go test -race ./modules/mail/cloudflare/installer
```

有效性验证入口：

```bash
go test -race ./modules/mail/cloudflare/installer
```

## `MAILMOD-T-036` 隔离 Worker 定时计划配置和恢复

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-072`
- 需求复核摘要：`sha256:33ffb2ebebd7d7ea598378773afbd646c1eb4c755f281dbea90dcc17bff912aa`
- 实现复核摘要：`sha256:535dae9fa952ae01248698ca5f6d1912b383363f0c43640abcc18e4aeb5e2d1e`
- Fixture：授权 Cloudflare 测试账号、随机 Worker/R2 空桶和私有操作日志
- 目标能力：`network`、`cloudflare`、`filesystem`
- Oracle 来源：`network`、`api`、`filesystem`
- 有效性证明：`counterexample`
- 有效性证据：仅验证计划配置回读，不能证明事件触发或数据清理；失败和丢回执须单独运行。
- 超时：`5m`
- 敏感数据：仅随机测试源凭据，确认资源删除后清理私有文件

前置条件：

- 明确提供私有凭据、空测试目录和定时计划测试开关，不启用邮件路由

执行步骤：

- 预留资源并发布固定版本
- 回读空计划并写入每分钟维护计划
- 重开日志后回读计划，不重复写入
- 确认测试资源归属与空桶后删除

可观察断言：

- 独立回读计划与目标一致且重启不重复写入
- 仅删除已核验的隔离资源

反例与故障路径：

- 已有计划不覆盖
- 模拟回执丢失后不重复写入

清理：

- 先验证并删除随机 Worker，再验证空桶并删除

执行入口：

```bash
go test -run TestCloudflareScheduleReal ./modules/mail/cloudflare/installer
```

有效性验证入口：

```bash
go test -run TestCloudflareScheduleReal ./modules/mail/cloudflare/installer
```

## `MAILMOD-T-037` 管理员 DNS 与收发 SMTP/TLS 观察及状态边界

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-070`、`MAILMOD-R-073`、`MAILMOD-R-076`、`MAILMOD-R-050`
- 需求复核摘要：`sha256:97a94d5c18768c8cd33224050d9082c59e253e3c97a5b01cb23cff5dd254683f`
- 实现复核摘要：`sha256:102494b6e554e65f635e6cae38a980f2bc489a0a030b849cb49f2596581255b1`
- Fixture：受控身份目录、DNS 和 SMTP 响应与隔离浏览器；另有显式启用的 finance 测试域 DNS 和已授权 OSA 的 SMTP 观察
- 目标能力：`filesystem`、`browser`、`network`
- Oracle 来源：`api`
- 有效性证明：`counterexample`
- 有效性证据：受控测试覆盖 DNS 和 SMTP 故障反例；finance 实机子例观察测试域 DNS 及从 finance 到 OSA 的 SMTP 结果，不证明 Cloudflare 可连接、全网公开端口、TLS 或邮件交付。
- 超时：`2m`
- 敏感数据：测试域名，不含凭据

前置条件：

- 管理员会话及固定源校验可用；finance DNS、VPS 与出站 SMTP 实机子例分别显式设置 MAIL_DNS_FINANCE_LIVE=1、MAIL_VPS_SMTP_PROBE_FINANCE_LIVE=1 和 MAIL_OUTBOUND_SMTP_PROBE_FINANCE_LIVE=1

执行步骤：

- 查询测试域的受控 MX
- 分别查询 MX 主机的 A 和 AAAA，模拟单项失败及重复主机
- 模拟 DNS 故障、权限撤销、输入变化、不完整结果以及 Null MX 和混用记录
- 显式启用时在 finance 查询授权测试域的真实 MX、A、AAAA 与指定发件域 TXT
- 用独立发件域和可选 DKIM 选择器观察 SPF、DMARC 和 DKIM TXT；模拟记录缺失、重复、查询故障和权限撤销
- 检查 NAS 或 VPS 主机各公网 A/AAAA 的 TCP 25、SMTP 问候和 STARTTLS；覆盖证书有效、名称不符、未受信任、不提供或响应失败，以及输入变更或重新读取不同收件方案时旧结果失效
- 按页面输入的主机、端口及 TLS 模式检查出站 SMTP，覆盖直接 TLS、STARTTLS、证书失败、非公网目标、撤权及旧结果失效；显式启用时在 finance 观察 Resend 和 eusend 端点

可观察断言：

- 仅管理员可发起 DNS 查询，读取后重新核验准入
- 记录不等于选定路由或最终投递，失败为未知，修改域后清除旧观察
- 唯一 MX 0 . 显示域名不接收邮件；混用或非零优先级的空 MX 显示无效，不能将预期主机标为通过
- A 与 AAAA 各自显示观察结果，单项失败不隐瞒或替代另一项，均不代表端口或投递成功
- 发件域与收件域独立，TXT 内容不回显；存在、缺失、重复和未知分别显示，不以观察到记录声称认证或投递成功
- 入站 SMTP 检查仅连接解析后的公网地址和固定 25 端口；出站检查只连接输入的公网端口，均不发送凭据或邮件，分别呈现各地址及 TLS 观察，不冒充认证或最终投递

反例与故障路径：

- 错误源和非法域不能触发 DNS
- 查询中撤权不得返回记录

清理：

- 删除远端本轮隔离测试程序和目录；不修改 DNS 或邮件服务

执行入口：

```bash
go test ./modules/mail/service
go test ./modules/mail/service -run ^TestSetup(DNS|OutboundDNS)FinanceLive$
go test ./modules/mail/service -run ^TestVPSSMTPProbeFinanceLive$
go test ./modules/mail/service -run ^TestOutboundSMTPProbeFinanceLive$
node test-env/playwright/mail-setup-ui.test.mjs
```

有效性验证入口：

```bash
go test ./modules/mail/service
node test-env/playwright/mail-setup-ui.test.mjs
```

## `MAILMOD-T-038` 不依赖 Cloudflare 的 VPS 收件草稿

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-075`
- 需求复核摘要：`sha256:876e6784a8bbc02a14ad7204da054fbcb6741f159a153909b04b57d3be06d9f9`
- 实现复核摘要：`sha256:64f6d27ff319a12a54d13c67ce0c14bd320a2c67e53b926b96a5765df0640736`
- Fixture：受控门户草稿与八语言浏览器
- 目标能力：`filesystem`、`browser`
- Oracle 来源：`api`
- 有效性证明：`counterexample`
- 有效性证据：仅草稿校验和受控界面，不证明 VPS 安装、离线补取或 DMS 入箱。
- 超时：`2m`
- 敏感数据：合成域名及 Secret 引用，无真实密钥

前置条件：

- 配置页使用合成数据

执行步骤：

- 选择 VPS 直接收件并验证材料与提醒
- 提交合成草稿并检查仍未启用

可观察断言：

- 可选择不经 Cloudflare 的 VPS 并保存为草稿
- 草稿不能自动安装服务或显示已启用

反例与故障路径：

- 取消的 Gmail 收件方案不能重新选择
- 保存草稿不得冒充实际服务就绪

清理：

- 仅本地受控测试

执行入口：

```bash
go test ./modules/mail/store
node test-env/playwright/mail-setup-ui.test.mjs
```

有效性验证入口：

```bash
go test ./modules/mail/store
node test-env/playwright/mail-setup-ui.test.mjs
```

## `MAILMOD-T-039` VPS 通知协议与持久重试候选

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-056`、`MAILMOD-R-057`、`MAILMOD-R-059`
- 需求复核摘要：`sha256:a0d728d41e60d2563ee47709a1d7c1c61f9c31bc7f7b14226a00c00ea7ac6c04`
- 实现复核摘要：`sha256:1ba53cc1997a2741d508e07a7c4ee2a39d64a1aa24469ecb81cf97a90bfda723`
- Fixture：受控 TLS 及真实 NAS 通知处理器
- 目标能力：`filesystem`
- Oracle 来源：`api`
- 有效性证明：`fault-injection`
- 有效性证据：本机及隔离 VPS 的受控 TLS、文件与登记替身测试；未接入正式 VPS 收信调度、真实公网通知或邮件交付。
- 超时：`2m`
- 敏感数据：仅合成随机密钥和消息身份

前置条件：

- 受控测试使用不同的 Reader、Control 和通知凭据

执行步骤：

- 使用 VPS 候选发送器将签名通知发送至 NAS 处理器，登记器使用受控替身
- 在私有消息目录持久化发送意图，模拟回执丢失、重试、并发和中断
- 模拟存储失败、响应不完整、重复或大小写变体回执字段和不安全配置

可观察断言：

- NAS 在受控登记器成功后才唤醒并回执
- 持久意图先于网络发送；重试固定通知 ID，最多三次
- 非匹配回执不得报告通知成功，通知不代表邮件交付且不删除原文

反例与故障路径：

- 重复使用其他用途密钥或 HTTP 地址被拒绝
- 存储失败不能返回通知成功
- 目标、密钥绑定漂移和符号链接被拒绝

清理：

- 仅进程内临时 TLS 服务

执行入口：

```bash
go test ./modules/mail/cloudrelay
```

有效性验证入口：

```bash
go test ./modules/mail/cloudrelay
```

## `MAILMOD-T-040` Worker 取信入口写入与中断恢复

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-072`、`MAILMOD-R-046`
- 需求复核摘要：`sha256:3359bbe8d7d6dd0c5271918e59c1f5f971860598629e9d6bfdd197aa21606a60`
- 实现复核摘要：`sha256:1fd432276b192f9c98036f08ae133d47df4e93d2546f94a59b41638e6185cb29`
- Fixture：受控 Cloudflare 客户端与私有操作日志
- 目标能力：`filesystem`
- Oracle 来源：`api`
- 有效性证明：`fault-injection`
- 有效性证据：受控客户端不代表真实 Cloudflare 端点可用。
- 超时：`5m`
- 敏感数据：仅合成测试源凭据，私有存储并按确认结果清理

前置条件：

- 仅使用隔离测试资源和私有凭据

执行步骤：

- 模拟已确认 Worker 和定时配置
- 验证入口写入、回读、重启及网络错误

可观察断言：

- 成功后只读复验，写入回执丢失不得重发
- 探测失败保持未确认并可安全重读，子域变更阻止确认

反例与故障路径：

- 未知写入结果不能重发
- 已有入口或账号子域漂移不能接管

清理：

- 仅本地临时目录

执行入口：

```bash
go test ./modules/mail/cloudflare/installer
```

有效性验证入口：

```bash
go test ./modules/mail/cloudflare/installer
```

## `MAILMOD-T-041` 真实隔离 Worker HTTPS 取信入口

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-072`、`MAILMOD-R-046`
- 需求复核摘要：`sha256:3359bbe8d7d6dd0c5271918e59c1f5f971860598629e9d6bfdd197aa21606a60`
- 实现复核摘要：`sha256:2fc5e2a2b3fad07eac40e3d45c5e0f8643bb9f61c7d41e60c43309ddc496bddc`
- Fixture：随机隔离 Worker/R2，授权私有账号和代理
- 目标能力：`filesystem`、`network`、`cloudflare`
- Oracle 来源：`api`
- 有效性证明：`counterexample`
- 有效性证据：真实 Worker 入口、认证和来源状态子集；定时调度为受控模拟，不包含邮件路由或真实收信。丢回执在服务成功后由测试包装器注入，不代表任意网络故障。
- 超时：`5m`
- 敏感数据：仅合成测试源凭据，私有存储并按确认结果清理

前置条件：

- 仅使用隔离测试资源和私有凭据

执行步骤：

- 发布隔离版本、模拟定时步骤并启用 HTTPS 入口
- 验证无凭据拒绝及真实来源客户端认证读取，重开日志再回读
- 独立运行测试包装器丢弃真实成功回执的场景，验证不重写
- 核验并清理测试资源

可观察断言：

- 访问需要源凭据，来源身份及容量状态一致
- 重启不重复写入入口
- 真实启用成功后模拟丢回执时，重启保持未知且不重复写入

反例与故障路径：

- 不匹配身份或未知结果不能确认
- 未授权读取不得通过

清理：

- 仅清理经核验归属的隔离资源

执行入口：

```bash
go test -run TestCloudflareEndpointReal ./modules/mail/cloudflare/installer
```

有效性验证入口：

```bash
go test -run TestCloudflareEndpointReal ./modules/mail/cloudflare/installer
```

## `MAILMOD-T-042` Worker 安装步骤串联和幂等恢复

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-072`、`MAILMOD-R-046`
- 需求复核摘要：`sha256:3359bbe8d7d6dd0c5271918e59c1f5f971860598629e9d6bfdd197aa21606a60`
- 实现复核摘要：`sha256:8aa5b3aa5aae933034d555e68c58a084845dae89307d2893eea5b97f491540d2`
- Fixture：受控资源、定时和入口客户端
- 目标能力：`filesystem`
- Oracle 来源：`api`
- 有效性证明：`fault-injection`
- 有效性证据：受控云客户端不证明真实 Cloudflare、Secret 交接、邮件规则或收件。
- 超时：`5m`
- 敏感数据：合成凭据及私有测试身份，不输出管理 Token

前置条件：

- 仅使用隔离测试资源和私有凭据

执行步骤：

- 从持久日志运行资源预留、版本、定时及入口步骤
- 重启后只读确认并核对资源未重复创建
- 模拟入口回执丢失，重启保持未知
- 生成公开描述及私有凭据并验证现有来源配置解析
- 以真实隔离工作区事务提交配置及 Secret，验证相同重试和不同凭据冲突
- 在云写入前只读验证路由 Token，拒绝无权限或未知结果
- 以持久输入绑定和云操作审计串联准备与实际配置事务，模拟提交回执丢失并重开日志恢复
- 分两次准备与提交并在提交时重验授权；从受管来源快照恢复排空前状态，阻止旧操作恢复已独立移除的来源
- 用受控服务身份调用宿主接口，检查独立授权、人员声明、域策略、审计和工作区安装锁；操作期间撤权或服务身份变化时不得返回成功
- 管理员保存草稿并通过邮件服务发起准备与提交，核对同源、实时管理员、专用服务令牌和临时 Token 清理
- 安装请求未返回时修改非敏感安装参数；返回成功后核对页面保留原操作 ID 并显示结果未知

可观察断言：

- 公开结果不含源凭据且不代表对外收发已启用
- 恢复不重复创建或覆盖云端资源
- 仅确认入口后返回隔离凭据交接；域和路由输入无效时不创建资源
- 恢复必须使用相同请求；容量、审计、排空或私有绑定不符时不产生新的云写入
- 只读重试也需要新鲜授权；旧事务不能覆盖独立变更，恢复过程不向浏览器提供旧来源凭据
- 仅精确 mail 服务授权可调用；域策略、授权和审计失败不会提交来源，日志及响应不输出秘密
- 普通用户、撤权管理员、跨来源请求及过期草稿不能启动安装；Provider Token 不进入草稿或浏览器存储
- 安装入口拒绝大小写变体和重复字段，且字段白名单覆盖输入类型
- 三个安装入口只接受显式非负草稿版本；版本缺失或 null、网络模式显式 null 和重复 Content-Type 均在调用安装器前拒绝，显式零版本仍有效
- 请求期间当前非敏感安装参数变化不能将旧请求结果显示为当前成功，结果未知展示实际提交的操作 ID；秘密不进入参数快照或草稿
- 宿主安装回执只接受精确键及单一值，重复、大小写变体和未知字段保持未知

反例与故障路径：

- 入口回执未知时不能重复写入
- 探测失败不得报告准备完成
- 同一个部署凭据不能用于路由；打印或公开描述不得包含凭据
- 重试时更换路由凭据、代理、区域、来源范围或操作 ID 不得复用已有结果；不完整绑定和先前未知写入不自动修复
- 跨工作区、跨应用、被撤销授权、未准备完成的提交及不安全日志目录均拒绝
- 大小写变体字段不得调用安装器

清理：

- 由测试框架删除临时文件

执行入口：

```bash
go test ./modules/mail/cloudflare/installer
go test ./internal/api/httpapi ./internal/consoleconfig ./cmd/anasd
go test ./modules/mail/service ./modules/mail/hook
node test-env/playwright/mail-setup-ui.test.mjs
```

有效性验证入口：

```bash
go test ./modules/mail/cloudflare/installer
```

## `MAILMOD-T-043` Worker 串联准备的真实云子集

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-072`、`MAILMOD-R-046`
- 需求复核摘要：`sha256:3359bbe8d7d6dd0c5271918e59c1f5f971860598629e9d6bfdd197aa21606a60`
- 实现复核摘要：`sha256:e0573ffa2185b7ba1be1377d76516609af339798a3807e14116cc386dca57ec1`
- Fixture：随机隔离 Worker/R2 和明确授权凭据
- 目标能力：`filesystem`、`network`、`cloudflare`
- Oracle 来源：`api`
- 有效性证明：`counterexample`
- 有效性证据：既有入口子例模拟定时步骤；两步安装子例读取真实定时配置并提交隔离工作区，但不验证定时执行、真实管理员、邮件规则、通知或 NAS 入箱。
- 超时：`5m`
- 敏感数据：合成凭据及私有测试身份，不输出管理 Token

前置条件：

- 仅使用隔离测试资源和私有凭据；真实安装事务显式启用 MAIL_CLOUDFLARE_INSTALL_TEST 并提供独立部署/路由令牌，令牌保留在本机

执行步骤：

- 从持久日志运行资源预留、版本、定时及入口步骤
- 重启后只读确认并核对资源未重复创建
- 模拟入口回执丢失，重启保持未知
- 将实际来源的交接结果交给现有配置解析器，路由凭据为合成值
- 对已授权测试域以真实 Cloudflare 和独立路由令牌运行两步安装，在临时受管工作区提交配置/Secret，重开日志核对相同结果及不重复写入

可观察断言：

- 公开结果不含源凭据且不代表对外收发已启用
- 恢复不重复创建或覆盖云端资源
- 真实来源配置写入隔离工作区，路由凭据只进入私有 Secret；准备不提交配置，相同重试不改变配置或秘密

反例与故障路径：

- 入口回执未知时不能重复写入
- 探测失败不得报告准备完成

清理：

- 仅删除确认归属的隔离 Worker 和空桶

执行入口：

```bash
go test -run TestCloudflareEndpointReal ./modules/mail/cloudflare/installer
go test -run TestCloudflareInstallAndWorkspaceCommitReal ./modules/mail/cloudflare/installer
```

有效性验证入口：

```bash
go test -run TestCloudflareEndpointReal ./modules/mail/cloudflare/installer
```

## `MAILMOD-T-044` 受限 Cloudflare 路由凭据的真实只读预检

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-046`、`MAILMOD-R-070`、`MAILMOD-R-072`
- 需求复核摘要：`sha256:d324f9f6aecaa07b34c8ef1060561b2af8058078799e5a948470bc10ebb7d822`
- 实现复核摘要：`sha256:937d229d50e17f90b67bfef378f1741a88b7fc128e439c0987b1c26d41eda3c3`
- Fixture：已授权测试域的受限只读/规则凭据
- 目标能力：`filesystem`、`network`、`cloudflare`
- Oracle 来源：`api`
- 有效性证明：`counterexample`
- 有效性证据：真实提供商只读响应；不证明安装、写权限、通知或入箱。
- 超时：`5m`
- 敏感数据：已授权本机私有 Token，禁止输出或转移

前置条件：

- 仅使用用户已授权的隔离测试域和主机本地私有凭据

执行步骤：

- 以独立路由 Token 查询一页 Cloudflare 邮件路由规则
- 核对请求为只读并且不输出凭据

可观察断言：

- 真实受限 Token 可读取规则；不以此证明写权限或实际投递

反例与故障路径：

- 认证拒绝、不可达或响应不完整不创建资源

清理：

- 不创建资源；清理隔离测试二进制

执行入口：

```bash
go test -run TestCloudflareRoutingPreflightReal ./modules/mail/cloudflare/installer
```

有效性验证入口：

```bash
go test -run TestCloudflareRoutingPreflightReal ./modules/mail/cloudflare/installer
```

## `MAILMOD-T-045` VPS 路由账本持久化与地址归属边界候选

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-041`、`MAILMOD-R-062`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:1fdd3630bf307eb82dd1de4e738be8e63e6b33423f7f650424c3f164b5c62b3b`
- 实现复核摘要：`sha256:15ddf87f6c475bac144d413523c51efb1fc08ac64c59e210a8d325ef6fad29e2`
- Fixture：私有临时目录、合成来源与地址身份
- 目标能力：`filesystem`
- Oracle 来源：`filesystem`
- 有效性证明：`fault-injection`
- 有效性证据：仅测试路由账本和信封预留；尚未接入 SMTP 原文暂存或真实取信。
- 超时：`2m`
- 敏感数据：仅合成地址与身份

前置条件：

- 目录由当前进程所有且权限为 0700

执行步骤：

- 初始化路由账本并持久化主地址和别名
- 使用信封预留序号后移交地址并重启读取
- 通过受控 TLS 使用现有来源客户端验证读写协议与权限
- 检查并发、错误状态、文件权限和重复操作

可观察断言：

- 提交和重试保持版本及指纹一致
- 原归属在当前序号关闭，新归属从下一序号开始
- 状态缺失或损坏不重建，并发写入最多一个成功
- 读写权限分离，重复或异常字段拒绝

反例与故障路径：

- 陈旧版本、已关闭身份复用及域不匹配被拒绝
- 损坏、符号链接及不安全权限阻止读取

清理：

- 删除测试临时目录

执行入口：

```bash
go test -race -run '^TestRouteLedger' ./modules/mail/cloudrelay
```

有效性验证入口：

```bash
go test -race -run '^TestRouteLedger' ./modules/mail/cloudrelay
```

## `MAILMOD-T-046` VPS 信封归属预留、移交并发与重试候选

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-041`、`MAILMOD-R-058`、`MAILMOD-R-062`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:69d58c9e7cfa1afc1398ab1f7ebe35bfb42b0b04271fbb05e0765df6dcee7e0e`
- 实现复核摘要：`sha256:1c27d10a2c4cc50dc36d0b3071e07268d5d070be15108a7b31cff1e567116850`
- Fixture：私有临时目录、合成信封和邮箱归属
- 目标能力：`filesystem`
- Oracle 来源：`filesystem`
- 有效性证明：`fault-injection`
- 有效性证据：只验证持久信封预留与路由竞争；未连接原文、SMTP、通知或 DMS，不能证明实际收件。
- 超时：`2m`
- 敏感数据：仅合成身份和原文摘要

前置条件：

- 测试源、邮箱和事务身份均为合成值

执行步骤：

- 为多个可信信封地址预留归属及序号，移交地址后重启重试
- 并发执行归属预留与地址移交，检查两种顺序的序号边界
- 注入错误收件人、重复事务、损坏状态和预留容量耗尽

可观察断言：

- 信封地址和归属在同一持久事务固定，重试不改变旧归属
- 移交前后的预留分别落在旧、新绑定的序号范围内
- 无效或容量耗尽不写入新状态，已有预留仍可幂等重试

反例与故障路径：

- 未知或重复收件人、变更原文摘要或发件人的重试被拒绝
- 损坏的序号导致账本不可读，不触发崩溃或猜测归属

清理：

- 测试临时目录自动清理

执行入口：

```bash
go test -race -run '^TestEnvelopeReservation' ./modules/mail/cloudrelay
```

有效性验证入口：

```bash
go test -race -run '^TestEnvelopeReservation' ./modules/mail/cloudrelay
```

## `MAILMOD-T-047` VPS 原文与信封归属持久化候选

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-041`、`MAILMOD-R-052`、`MAILMOD-R-058`、`MAILMOD-R-062`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:809434de358306e5096fb54845d82ef5ccfcbb62d08f4db7bfa502c3f3f18267`
- 实现复核摘要：`sha256:c012ac320ca2f32e8b352efe231799bb782c36edeb2f1c9d418f8eaea2f75f8c`
- Fixture：私有文件系统、合成原文和信封目标
- 目标能力：`filesystem`
- Oracle 来源：`filesystem`
- 有效性证明：`fault-injection`
- 有效性证据：使用隔离文件模拟中断窗口，未运行生产 SMTP、客户端取信、通知或 DMS 入箱。
- 超时：`2m`
- 敏感数据：仅合成原文与身份

前置条件：

- 独立来源账本与容量限制均为测试数据

执行步骤：

- 保存并重读主地址、别名的原文与信封，移交地址后重试
- 并发保存原文和移交地址，校验已固定的归属及序号
- 模拟待完成归属落盘后的原文中断、地址移交、容量满和文件损坏

可观察断言：

- 仅保存完成的原文和绑定账本可返回成功，重试核对原文及旧归属
- 待完成预留、孤立原文及临时文件计入容量，无归属的孤立原文不能自动认领
- 错误目标、损坏原文和不安全文件不产生新的已提交目标

反例与故障路径：

- 原文缺失、损坏或符号链接均不能报告成功
- 容量不足、错误发件人或未知目标不增加路由序号

清理：

- 测试临时目录自动清理

执行入口：

```bash
go test -race -run '^TestOriginalStore' ./modules/mail/cloudrelay
```

有效性验证入口：

```bash
go test -race -run '^TestOriginalStore' ./modules/mail/cloudrelay
```

## `MAILMOD-T-048` VPS 来源取信与逐目标回执候选协议

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-041`、`MAILMOD-R-052`、`MAILMOD-R-057`、`MAILMOD-R-058`、`MAILMOD-R-062`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:bc7ad0b1837fbd23a22ab341ab4cfb4efb09d981ef1131b54f2d19b8233a40f4`
- 实现复核摘要：`sha256:aecea2f474dfff5df9b01cd14a8831d567df938282407b6e63c5f2deedf9943c`
- Fixture：私有文件系统、受控 TLS 与正式 NAS 来源客户端
- 目标能力：`filesystem`、`https`
- Oracle 来源：`api`、`filesystem`
- 有效性证明：`fault-injection`
- 有效性证据：只验证候选来源和正式客户端的受控 TLS 协议；回执为合成数据，未证明实际 DMS 入箱、SMTP 或公网通知。
- 超时：`2m`
- 敏感数据：仅合成身份、原文和凭据

前置条件：

- 来源身份、凭据、原文和回执均为合成测试数据

执行步骤：

- 通过正式客户端读取主地址、别名、独立邮箱的目标及原文
- 按目标确认回执，重启并验证其他目标与原文保留
- 验证超过 100 个目标分页、待完成项目屏障、错误凭据和损坏原文
- 注入短暂及持续来源账本锁竞争

可观察断言：

- 目标由持久信封归属确定，地址移交不改先前归属
- 仅匹配的最终回执标记对应目标且重复确认幂等
- 分页不跳过待完成项目，取信或回执均不删除原文
- 短暂争锁仅重试锁获取，持续争锁返回暂时不可用

反例与故障路径：

- 错误令牌、浏览器来源、异常参数及跨目标回执被拒绝
- 原文损坏时不可下载或确认交付

清理：

- 受控 TLS 服务和测试临时目录自动清理

执行入口：

```bash
go test -race -run '^TestSourceHTTP' ./modules/mail/cloudrelay
```

有效性验证入口：

```bash
go test -race -run '^TestSourceHTTP' ./modules/mail/cloudrelay
```

## `MAILMOD-T-049` VPS 暂存逐目标通知与交付状态分离候选

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-056`、`MAILMOD-R-057`、`MAILMOD-R-058`、`MAILMOD-R-059`
- 需求复核摘要：`sha256:e2bb4ae069b8fc3eae0d9a0a4722b0c3947ce8500d718773f7e633e99dc465da`
- 实现复核摘要：`sha256:106106ca8b615786d928911d258bbb1407843747e647373cc6e3849407669fe9`
- Fixture：候选 VPS 暂存、受控 TLS 与正式 NAS 通知处理器及替身登记器
- 目标能力：`filesystem`、`https`
- Oracle 来源：`api`、`filesystem`
- 有效性证明：`fault-injection`
- 有效性证据：NAS 通知 handler 使用进程内替身登记，回执为合成数据；未验证真实公网、正式 PG/DMS 或 VPS 服务启动。
- 超时：`2m`
- 敏感数据：仅合成邮件、身份和凭据

前置条件：

- 使用互不相同的合成通知、读取和路由凭据

执行步骤：

- 持久保存多目标原文后通过正式通知处理器发送和重试
- 模拟通知响应延迟期间收到 DMS 交付回执并验证两种状态
- 模拟未完成邮件、损坏原文、通知失败耗尽、重启和密钥漂移

可观察断言：

- 通知前核验原文和目标，登记成功才唤醒并标记通知成功
- 同目标重试保持通知 ID，失败耗尽或未知不删除原文
- 迟到通知不能回退或覆盖目标的交付回执

反例与故障路径：

- 未完成、原文损坏或未完成通知的密钥漂移不能发送
- 通知失败和不确定不伪报邮件交付

清理：

- 测试 TLS 服务和私有临时目录自动清理

执行入口：

```bash
go test -race -run '^TestSourceNotification' ./modules/mail/cloudrelay
```

有效性验证入口：

```bash
go test -race -run '^TestSourceNotification' ./modules/mail/cloudrelay
```

## `MAILMOD-T-050` VPS 已交付副本留存、容量清理与回执恢复候选

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-052`、`MAILMOD-R-054`、`MAILMOD-R-057`、`MAILMOD-R-058`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:1f942c93472eda6987a6ca46d377b8107ca95ef7ffd967f2d1d79a88d1b463c2`
- 实现复核摘要：`sha256:f8b18a2023fc32163ec1ab8d4329e78db6fb32fae0db540523987cb38a046e73`
- Fixture：私有来源目录、合成原文和逐目标回执
- 目标能力：`filesystem`、`https`
- Oracle 来源：`api`、`filesystem`
- 有效性证明：`fault-injection`
- 有效性证据：隔离文件和合成 DMS 回执模拟中断，未验证真实断电、公网服务、告警及完整 DMS 交付。
- 超时：`2m`
- 敏感数据：仅合成原文、地址及回执

前置条件：

- 留存期设为七天，测试容量和身份均隔离

执行步骤：

- 逐目标确认后模拟达到或未达到七天的保留期
- 制造容量压力，检查最老已交付副本及未交付原文
- 模拟清理中断、证明损坏或缺失，并重试已确认回执

可观察断言：

- 所有目标完成之前和保留期到达之前不按时间清理
- 容量不足先清理最老完全交付的副本，未交付原文不删除
- 先持久化证明再删除原文，重启可续行且旧回执可重放

反例与故障路径：

- 证明损坏或缺失不得伪报回执或复活已清理的事务
- 没有已交付副本时拒收并保留所有原文

清理：

- 测试临时目录和受控 TLS 服务自动清理

执行入口：

```bash
go test -race -run '^TestRetention' ./modules/mail/cloudrelay
```

有效性验证入口：

```bash
go test -race -run '^TestRetention' ./modules/mail/cloudrelay
```

## `MAILMOD-T-051` VPS 来源容量状态、告警与恢复候选

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-054`、`MAILMOD-R-065`、`MAILMOD-R-070`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:d9eae3f7a6eacf15c5128da60b2cf71021caf0cc844a823b58b6d3d3d68b3034`
- 实现复核摘要：`sha256:88a4aea95868f0e6d501d7f6e69e6e77f48efd43136d098fb77678a154bda2e1`
- Fixture：私有来源目录、受控 TLS 和正式 NAS 来源客户端
- 目标能力：`filesystem`、`https`
- Oracle 来源：`api`、`filesystem`
- 有效性证明：`fault-injection`
- 有效性证据：受控 TLS 和文件系统状态测试；未接真实管理员页面、物理磁盘告警或公网收发。
- 超时：`2m`
- 敏感数据：仅合成地址、原文和凭据

前置条件：

- 容量、邮箱和通知凭据均为隔离测试数据

执行步骤：

- 读取来源容量、保留期和通知配置状态
- 制造容量不足及待完成上限并重启来源
- 确认交付、清理副本后核对告警恢复，检查凭据绑定漂移

可观察断言：

- 容量不足告警持久保留且阻止来源存储预检通过
- 完成清理后核对容量和任务限制再清除告警
- 通知绑定漂移报告配置错误，未知账号额度不显示为免费无限
- 受认证 VPS 状态报告已绑定投递域，转发与直收模式不符时不得确认来源

反例与故障路径：

- 错误凭据、额外查询参数和未完成通知的错误绑定被拒绝或标为错误
- 逻辑容量检查不能作为公网 SMTP 或最终入箱证明

清理：

- 测试服务和临时目录自动清理

执行入口：

```bash
go test -race -run '^TestSourceStatus' ./modules/mail/cloudrelay
```

有效性验证入口：

```bash
go test -race -run '^TestSourceStatus' ./modules/mail/cloudrelay
```

## `MAILMOD-T-052` VPS 来源服务 TLS 启动、调度和恢复候选

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-046`、`MAILMOD-R-048`、`MAILMOD-R-056`、`MAILMOD-R-059`、`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:406d4e2da09b8f428f82f02f038ce6c7900bc0e432766388daa1b4dfb6a0b7da`
- 实现复核摘要：`sha256:56808cde13db09c44d3727ad06184dcc6c6aec126e81c75b9805bb75978a9c63`
- Fixture：私有配置、隔离来源目录、受控 TLS 与 NAS 通知处理器
- 目标能力：`filesystem`、`https`
- Oracle 来源：`api`、`filesystem`
- 有效性证明：`fault-injection`
- 有效性证据：真实本机 TLS 与候选运行循环；NAS 通知登记为替身，未部署或验证公网 SMTP/DMS。
- 超时：`2m`
- 敏感数据：仅合成测试证书、密钥及原文

前置条件：

- 所有配置、证书、凭据及邮件内容均为合成数据

执行步骤：

- 启动来源 TLS 监听及通知和留存循环，使用正式 NAS 客户端读取
- 重启并验证已确认通知不重发，验证单来源互斥与端口冲突恢复
- 注入不安全配置权限、符号链接、错误证书、共享密钥与来源不匹配

可观察断言：

- 只读取私有配置并验证证书主机名，错误输入不得开放服务
- 通知调度使用证书验证并在重启后保留状态
- 同一来源只允许一个进程运行，端口冲突不遗留实例锁

反例与故障路径：

- 无效证书、共享密钥或来源状态缺失时启动失败
- 启动或受控通知不代表公网 SMTP 或真实 DMS 交付

清理：

- 测试监听和私有临时目录自动清理

执行入口：

```bash
go test -race -run '^TestRuntime|^TestRunRuntimeFile' ./modules/mail/cloudrelay
```

有效性验证入口：

```bash
go test -race -run '^TestRuntime|^TestRunRuntimeFile' ./modules/mail/cloudrelay
```

## `MAILMOD-T-053` VPS SMTP 信封、持久保存与地址移交候选

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-041`、`MAILMOD-R-052`、`MAILMOD-R-062`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:9c1ecccb5a5a508ca6ad58637770caa1eb386f36414bd72a061d6774408782fd`
- 实现复核摘要：`sha256:46ed85d0d3af89330c2606514d613c5b1f675364ad3cfc01827186367659b626`
- Fixture：隔离来源目录、本机 SMTP 和合成 TLS 证书
- 目标能力：`filesystem`、`smtp`
- Oracle 来源：`api`、`filesystem`
- 有效性证明：`fault-injection`
- 有效性证据：受控本机 SMTP 和文件账本；未接生产监听、真实 DMS 或公网投递。
- 超时：`2m`
- 敏感数据：仅合成证书、地址与原文

前置条件：

- 所有地址、证书、路由及邮件原文均为合成数据

执行步骤：

- SMTP 经 STARTTLS 发送真实信封和含伪造头的原文
- 在 DATA 期间移交地址并检查提交时归属
- 注入存储锁冲突、地址移除和 DATA 读取失败

可观察断言：

- 成功响应前原文和目标归属均已持久保存
- 重复 RCPT 不重复创建目标，邮件头不决定目标
- 移交后的新信与先前已接受信各自保持正确归属
- 转发模式下公开地址各有独立目标；旧目标不得交给新归属，重启和重复请求保留原绑定

反例与故障路径：

- 未知地址拒收，路由移除或存储冲突不返回成功
- DATA 中断和超限不得保存原文
- 转发域漂移、目标碰撞、移交后的旧目标及 DATA 中移交不得伪报成功

清理：

- 监听及隔离临时目录自动清理

执行入口：

```bash
go test -race -run '^TestSMTPBoundaryCandidate$|^TestSMTPDataReadErrorsDoNotStore$|^TestForward' ./modules/mail/cloudrelay ./modules/mail/ingress
```

有效性验证入口：

```bash
go test -race -run '^TestSMTPBoundaryCandidate$|^TestSMTPDataReadErrorsDoNotStore$|^TestForward' ./modules/mail/cloudrelay ./modules/mail/ingress
```

## `MAILMOD-T-054` VPS 原文暂存进程中断与归属恢复候选

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-041`、`MAILMOD-R-048`、`MAILMOD-R-052`、`MAILMOD-R-058`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:992a17ea1b96c0952bd88a08c23157ab560b0b0bf6241e7dc78e12ec2bf6b130`
- 实现复核摘要：`sha256:b995965872770c116489f499d9b18766bdde6278688b943b6ede4f4caebaf75c`
- Fixture：隔离来源账本、私有原文目录和崩溃子进程
- 目标能力：`filesystem`、`process`
- Oracle 来源：`filesystem`、`api`
- 有效性证明：`fault-injection`
- 有效性证据：实际终止子进程及构造故障状态；不模拟断电或文件系统故障。
- 超时：`2m`
- 敏感数据：仅合成地址和邮件原文

前置条件：

- 全部地址、原文及凭据均为合成数据

执行步骤：

- 在临时原文同步、信封持久、原文发布和账本就绪后分别终止子进程
- 地址移交后以持有服务锁的启动流程恢复，并再次重启
- 注入缺失、损坏、重复和没有归属的文件

可观察断言：

- 完整原文及已持久信封恢复原归属和原序号
- 未绑定文件保留并计入容量，不能自动认领或覆盖
- 不完整或不一致的原文不能成为就绪邮件

反例与故障路径：

- 缺原文的待完成记录保持待完成
- 损坏或同时存在两份原文时恢复失败且不删除

清理：

- 子进程退出和私有临时目录自动清理

执行入口：

```bash
go test -race -run '^TestPendingRecovery' ./modules/mail/cloudrelay
```

有效性验证入口：

```bash
go test -race -run '^TestPendingRecovery' ./modules/mail/cloudrelay
```

## `MAILMOD-T-055` VPS SMTP 来源服务、限制及退出候选

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-041`、`MAILMOD-R-052`、`MAILMOD-R-056`、`MAILMOD-R-058`、`MAILMOD-R-059`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:a5aef58bd91cc51c4d62caddd80c55d3a1b873a63c02701bfbb0587d63b1e1c4`
- 实现复核摘要：`sha256:77ef7ab02191c47c7c6878452b56453e2a24523a293f67082b041f4a51a90ce8`
- Fixture：隔离来源账本、SMTP 和 HTTPS 回环监听、通知登记替身
- 目标能力：`filesystem`、`smtp`、`https`
- Oracle 来源：`api`、`filesystem`
- 有效性证明：`fault-injection`
- 有效性证据：隔离回环及本机 TLS；通知登记为替身，未验证真实公网、DMS 或持久 NAS。
- 超时：`3m`
- 敏感数据：仅合成证书、地址和邮件原文

前置条件：

- 全部地址、证书、凭据及邮件原文均为合成数据

执行步骤：

- 运行 SMTP 和来源 HTTPS，验证 STARTTLS 收信、目标、原文、通知和重启
- 检查双监听端口冲突及资源释放
- 注入未完成分块正文、连接上限、正文并发及大小边界
- 注入收件人查询的短暂与持续账本锁竞争

可观察断言：

- SMTP 确认后来源能按实际信封下载原文，通知独立记录
- 最多处理八条 SMTP 连接和一个正文，停止时等待正文任务退出
- 恰好 25 MiB 成功，超限失败且不保存
- 短暂争锁后继续检查，持续争锁返回临时错误

反例与故障路径：

- 端口冲突不遗留监听或来源锁
- 分块传输中断不能保存不完整原文

清理：

- 监听及私有临时目录自动清理

执行入口：

```bash
go test -race -run '^TestSMTPRuntime' ./modules/mail/cloudrelay
```

有效性验证入口：

```bash
go test -race -run '^TestSMTPRuntime' ./modules/mail/cloudrelay
```

## `MAILMOD-T-056` VPS 来源私有初始化和不覆盖恢复候选

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-046`、`MAILMOD-R-048`、`MAILMOD-R-052`、`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:46f5399ba35648d7469f826e1eaa70e0412e14379e0a68e78095c365e21a2275`
- 实现复核摘要：`sha256:709848daf07dc137e7d10ffd0c4e37274d023ef977c759cb16e8e5948062686f`
- Fixture：私有配置和隔离目录，合成证书、凭据、来源及原文
- 目标能力：`filesystem`、`process`
- Oracle 来源：`filesystem`、`api`
- 有效性证明：`fault-injection`
- 有效性证据：隔离文件系统及并发测试，不安装 systemd、修改 DNS 或验证公网投递。
- 超时：`2m`
- 敏感数据：仅合成证书、凭据和原文

前置条件：

- 不操作真实云服务、DNS 或系统服务

执行步骤：

- 初始化来源后创建路由和原文，再重复初始化
- 模拟发布前中断并恢复已核验暂存
- 注入已有目标、不完整暂存、符号链接、凭据漂移和并发

可观察断言：

- 只在私有目标缺失时无覆盖发布，重复执行保留已有邮件和路由
- 认证摘要不含凭据原文，配置变化不能认领来源
- 已验证暂存可续行，不完整或未知状态不能覆盖

反例与故障路径：

- 证书错误及不安全父目录不能初始化
- 已有目标、符号链接和不完整暂存保留现场

清理：

- 私有测试目录自动清理

执行入口：

```bash
go test -race -run '^TestInitializeRuntime' ./modules/mail/cloudrelay
```

有效性验证入口：

```bash
go test -race -run '^TestInitializeRuntime' ./modules/mail/cloudrelay
```

## `MAILMOD-T-057` VPS 受限凭据核验与配置事务交接候选

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-046`、`MAILMOD-R-048`、`MAILMOD-R-056`、`MAILMOD-R-062`、`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:09d9e48c4ded96266d7b2d6a88c54ce203ad5230f3d55a54bd05292343b91ab2`
- 实现复核摘要：`sha256:c2c0ed9fff53d8a3f0a09a7b671369bb7e73dcd2309e5b325b90fe54d1628658`
- Fixture：隔离 VPS 来源、TLS、合成凭据和真实隔离工作区配置事务
- 目标能力：`filesystem`、`https`
- Oracle 来源：`filesystem`、`api`
- 有效性证明：`fault-injection`
- 有效性证据：受控本机 TLS 和实际隔离工作区事务；不证明公网通知、自动安装或 DMS 入箱。
- 超时：`2m`
- 敏感数据：仅合成凭据及证书

前置条件：

- 全部证书、来源及凭据为合成数据

执行步骤：

- 通过 HTTPS 验证来源读取、控制、域和通知密钥
- 注入身份、域、凭据、容量及 TLS 错误，重放旧通知证明
- 提交配置和 Secret 后丢弃回执，再核验并只读重试

可观察断言：

- 受限读取与控制密钥分别校验，通知证明绑定一次性挑战
- 凭据仅写入 Secret 输入，公开配置和结构化输出不含秘密
- 回执丢失后相同状态可只读确认，路由未改变

反例与故障路径：

- 错误证书、身份、容量、域或任一密钥不得交接
- 控制接口拒绝读取令牌及无效挑战，旧挑战证明不可重放

清理：

- 隔离 TLS 服务与私有工作区自动清理

执行入口：

```bash
go test -race -run '^TestRelayHandoff' ./modules/mail/cloudflare/installer
```

有效性验证入口：

```bash
go test -race -run '^TestRelayHandoff' ./modules/mail/cloudflare/installer
```

## `MAILMOD-T-058` VPS 来源操作记录、配置事务与防复活候选

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-046`、`MAILMOD-R-048`、`MAILMOD-R-062`、`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:ee969a5ce53ac46d45cdf1fae8bf8c8f918dc430e5dc504f2365651c204114da`
- 实现复核摘要：`sha256:3c020812775647fb0781cfbe94c2fc0f3fbca8056518cc8ab1cab13da1e38f5d`
- Fixture：合成 VPS 来源、私有操作目录和真实隔离工作区配置事务
- 目标能力：`filesystem`、`https`
- Oracle 来源：`filesystem`、`api`
- 有效性证明：`fault-injection`
- 有效性证据：受控 TLS 和实际隔离配置事务，不代表正式管理员授权或 VPS 自动安装。
- 超时：`2m`
- 敏感数据：仅合成凭据及证书

前置条件：

- 合成凭据和回环 TLS，不操作真实云服务或工作区

执行步骤：

- 授权后绑定输入并验证来源，分别准备和提交
- 模拟提交回执丢失、重新打开记录并核验后只读续行
- 注入撤权、来源控制失败、旧来源移除、损坏日志及多来源排空

可观察断言：

- 日志不保存明文凭据，提交在来源重新验证和持锁审计后执行
- 旧工作区版本不能重新增加被独立移除的来源
- 排空旧来源后恢复原输入并保留旧来源凭据

反例与故障路径：

- 撤权、错误来源及审计失败不得提交
- 缺失、损坏或符号链接操作记录不得自动修复

清理：

- 私有临时目录和 TLS 服务自动清理

执行入口：

```bash
go test -race -run '^TestRelayInstall' ./modules/mail/cloudflare/installer
```

有效性验证入口：

```bash
go test -race -run '^TestRelayInstall' ./modules/mail/cloudflare/installer
```

## `MAILMOD-T-059` 管理员页面和受限宿主接口接入已有 VPS 来源

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-046`、`MAILMOD-R-048`、`MAILMOD-R-062`、`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:ee969a5ce53ac46d45cdf1fae8bf8c8f918dc430e5dc504f2365651c204114da`
- 实现复核摘要：`sha256:4f5773db7529114c6b349593c417e6b973de1870b37b914e53d6ea8f65f577fa`
- Fixture：合成凭据、受控 TLS 来源、管理员会话和隔离工作区
- 目标能力：`filesystem`、`https`
- Oracle 来源：`filesystem`、`api`
- 有效性证明：`fault-injection`
- 有效性证据：隔离 TLS、实际配置事务和受控浏览器；不代表真实 VPS 自动安装或公网收发。
- 超时：`2m`
- 敏感数据：仅合成凭据及证书

前置条件：

- 合成凭据和回环 TLS，不操作真实云服务或工作区

执行步骤：

- 保存 VPS 草稿与明确限额，浏览器检查并提交来源
- 通过受限宿主接口审计授权并执行配置事务
- 检查提前提交、撤权、混用操作号和凭据清理
- 安装请求未返回时修改非敏感安装参数；返回成功后核对页面保留原操作 ID 并显示结果未知

可观察断言：

- 浏览器仅向受限接口发送令牌且不保存到草稿或浏览器存储
- 宿主验证来源及授权并持锁交接配置；提前提交不阻止后续准备
- 成功仅表示配置已保存，不表示公网收发已启用
- 安装入口拒绝大小写变体和重复字段，且字段白名单覆盖输入类型
- 请求期间当前非敏感安装参数变化不能将旧请求结果显示为当前成功，结果未知展示实际提交的操作 ID；秘密不进入参数快照或草稿
- 接入既有 VPS 的回执必须匹配提交的来源 ID，错误来源不报告成功，冲突错误保留原语义

反例与故障路径：

- 撤权、错误身份、混用来源操作号和不匹配草稿不得成功
- 未知结果不得伪报成功
- 大小写变体字段不得调用安装器

清理：

- 私有临时目录和 TLS 服务自动清理

执行入口：

```bash
go test -race ./modules/mail/service ./internal/api/httpapi ./cmd/anasd -run '^TestMailRelay|^TestRelayInstall'
npm run test:mail-relay-setup-ui
```

有效性验证入口：

```bash
go test -race ./modules/mail/service ./internal/api/httpapi ./cmd/anasd -run '^TestMailRelay|^TestRelayInstall'
npm run test:mail-relay-setup-ui
```

## `MAILMOD-T-060` VPS 安装前本机预检与冲突观察

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:6b5aa12519479d68b368a59cc71934d417185eb093f3e5ceb24216321d8cdc5a`
- 实现复核摘要：`sha256:08aa1d05076f503092668d5e62629996a1bb3df03d5e858adbe331bf903797ea`
- Fixture：合成私有配置、回环端口、自签证书及临时目录
- 目标能力：`filesystem`、`network`
- Oracle 来源：`filesystem`、`api`
- 有效性证明：`fault-injection`
- 有效性证据：本地快照检查不代表公网、DNS、部署或真实收信。
- 超时：`2m`
- 敏感数据：仅合成凭据及证书

前置条件：

- 合成凭据和回环 TLS，不操作真实云服务或工作区

执行步骤：

- 检查私有配置、TLS 证书、空目录、磁盘和端口
- 注入端口占用、监听重叠、已有目录、空间不足及错误证书

可观察断言：

- 只返回非秘密检查状态，端口瞬时绑定后释放，不写入来源目录
- 公网可达性始终未知，已存在来源不能被认领

反例与故障路径：

- 无效配置、证书、空间或端口不能报告通过
- 自签证书不能报告系统信任通过

清理：

- 回环监听及临时目录自动清理

执行入口：

```bash
go test -race -run '^TestInstallPreflight' ./modules/mail/cloudrelay
```

有效性验证入口：

```bash
go test -race -run '^TestInstallPreflight' ./modules/mail/cloudrelay
```

## `MAILMOD-T-061` VPS 安装准备预检、初始化与安全重试

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:6b5aa12519479d68b368a59cc71934d417185eb093f3e5ceb24216321d8cdc5a`
- 实现复核摘要：`sha256:f2a1c8dbab89a04b3fbd15d3bc43cbefe95fb42839590a57ee46ae2ea8faea7d`
- Fixture：合成私有配置、回环端口、自签证书及临时目录
- 目标能力：`filesystem`、`network`
- Oracle 来源：`filesystem`、`api`
- 有效性证明：`fault-injection`
- 有效性证据：回环 TLS、磁盘及隔离状态，不代替服务安装或公网验收。
- 超时：`2m`
- 敏感数据：仅合成凭据及证书

前置条件：

- 合成凭据和回环 TLS，不操作真实云服务或工作区

执行步骤：

- 执行证书、端口及磁盘检查后初始化来源
- 写入邮件并在端口被占用时重试封存验证
- 注入不受信证书、端口冲突、外来目录和配置漂移

可观察断言：

- 新来源仅在检查通过后初始化，重复执行保留邮件
- 已有来源必须核验封存身份，运行中占用端口不阻止恢复
- 初始化后配置漂移返回结果未知

反例与故障路径：

- 不受信证书和端口冲突不得创建来源
- 外来目录及已有邮件不得覆盖

清理：

- 回环监听及临时目录自动清理

执行入口：

```bash
go test -race -run '^TestPrepareInstall' ./modules/mail/cloudrelay
```

有效性验证入口：

```bash
go test -race -run '^TestPrepareInstall' ./modules/mail/cloudrelay
```

## `MAILMOD-T-062` 受限 systemd VPS 服务启动与重启保留

- 级别：`contract`
- 覆盖需求：`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:6b5aa12519479d68b368a59cc71934d417185eb093f3e5ceb24216321d8cdc5a`
- 实现复核摘要：`sha256:37ffe20ae68797040529a63aaf578098721df43c359ef3810b175b1ef40856c9`
- Fixture：Linux systemd 临时单元、动态用户、合成凭据和回环 SMTP/HTTPS
- 目标能力：`filesystem`、`network`
- Oracle 来源：`filesystem`、`api`
- 有效性证明：`fault-injection`
- 有效性证据：隔离 systemd、回环 SMTP/HTTPS，不代表公网、真实 DMS 或自动安装验收。 可选 Incus 子例使用独立 systemd，不代表公网、AD 或 DMS 验收。
- 超时：`5m`
- 敏感数据：仅合成凭据及证书

前置条件：

- 隔离 Linux systemd 主机、可用 sudo、测试制品与合成证书；不修改业务服务
- 固定服务子例仅在明确隔离、无网卡的临时 Incus 项目运行，使用合成数据和测试证书

执行步骤：

- 创建随机隔离单元并注入合成凭据，检查受限用户启动
- 配置主地址及别名并通过回环 SMTP 投递，读取原文
- 重启单元并验证原文保留；测试异常状态路径拒绝

可观察断言：

- 动态用户受限运行并读取本人专属凭据
- 重启后保留已接收原文，不依赖外部网络
- 状态路径不接受越界或数据目录符号链接
- 真实固定服务的主地址、同箱别名和独立邮箱在 SMTP 及重启后维持原文与归属

反例与故障路径：

- 错误数据路径不得启动或改变符号链接目标
- 非法令牌不得读来源状态

清理：

- 停止随机单元并确认停止，删除仅本轮隔离单元及数据；不能确认停止时保留并报告

执行入口：

```bash
go test -race -run '^TestSystemdRuntime' ./modules/mail/cloudrelay
bash test-env/scripts/mail-relay-systemd-isolated.sh BUNDLE_DIRECTORY
```

有效性验证入口：

```bash
go test -race -run '^TestSystemdRuntime' ./modules/mail/cloudrelay
bash test-env/scripts/mail-relay-systemd-isolated.sh BUNDLE_DIRECTORY
```

## `MAILMOD-T-063` 受限 systemd 材料发布、冲突与暂存恢复

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:6b5aa12519479d68b368a59cc71934d417185eb093f3e5ceb24216321d8cdc5a`
- 实现复核摘要：`sha256:f1e4e6bcbf73bb706a2b6f17157de0bad72533fde7a79a43dd1d2d4fd24e2a64`
- Fixture：隔离私有配置、合成服务材料和目录
- 目标能力：`filesystem`
- Oracle 来源：`filesystem`、`api`
- 有效性证明：`fault-injection`
- 有效性证据：仅本地目录发布，未启动 systemd 或验证公网邮件。 可选 Incus 子例使用独立 systemd，不代表公网、AD 或 DMS 验收。
- 超时：`2m`
- 敏感数据：仅合成凭据及证书

前置条件：

- 隔离临时目录和合成凭据；无 systemd 或业务文件变更
- 固定服务子例仅在明确隔离、无网卡的临时 Incus 项目运行，使用合成数据和测试证书

执行步骤：

- 发布私有配置、固定程序和单元并重复核验
- 模拟完整与不完整暂存，检查冲突和输入变更

可观察断言：

- 记录绑定配置和制品但不包含明文令牌
- 相同材料可重试；完整暂存可续行并保持权限
- 未知目录、现有单元和其他搜索路径冲突不得覆盖
- 标准 libexec 缺失时安全创建，已有符号链接、不可遍历或可写目录被拒绝

反例与故障路径：

- 不完整暂存保留，不得自动重建
- 输入符号链接与更换制品不得通过

清理：

- 隔离临时目录自动清理

执行入口：

```bash
go test -race -run '^TestPublishSystemd' ./modules/mail/cloudrelay
```

有效性验证入口：

```bash
go test -race -run '^TestPublishSystemd' ./modules/mail/cloudrelay
```

## `MAILMOD-T-064` 已发布 VPS 服务归属与本机来源回读

- 级别：`contract`
- 覆盖需求：`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:6b5aa12519479d68b368a59cc71934d417185eb093f3e5ceb24216321d8cdc5a`
- 实现复核摘要：`sha256:3de706b06f579a94b231807acacd150eaab90a9d5bd2e2c8b77a6e0cbe461ef3`
- Fixture：隔离发布目录、合成管理器状态、TLS 来源和动态用户 systemd 单元
- 目标能力：`filesystem`、`network`
- Oracle 来源：`filesystem`、`api`
- 有效性证明：`fault-injection`
- 有效性证据：本地系统进程和 TLS 来源检查，不证明公网投递、Webhook 或真实 DMS。 可选 Incus 子例使用独立 systemd，不代表公网、AD 或 DMS 验收。
- 超时：`5m`
- 敏感数据：仅合成凭据及证书

前置条件：

- 合成凭据与私有测试目录；实机部分限隔离 systemd 单元
- 固定服务子例仅在明确隔离、无网卡的临时 Incus 项目运行，使用合成数据和测试证书

执行步骤：

- 持锁核验配置、程序、单元和覆盖目录
- 检查管理器字段、动态非 root 进程和认证 TLS 回读
- 注入文件漂移、未知字段、并发锁、错误令牌及证书

可观察断言：

- 材料漂移、覆盖和并发操作不得通过
- 本机运行需核验进程制品和来源身份，公网状态不推断

反例与故障路径：

- 系统管理器状态缺失、重复或被覆盖不得认领
- 错误证书、令牌、来源代次及外部监听地址不得报告本机验证通过

清理：

- 回环服务和隔离单元自动清理；不能确认停止时保留并报告

执行入口：

```bash
go test -race -run '^TestSystemdInspection' ./modules/mail/cloudrelay
bash test-env/scripts/mail-relay-systemd-isolated.sh BUNDLE_DIRECTORY
```

有效性验证入口：

```bash
go test -race -run '^TestSystemdInspection' ./modules/mail/cloudrelay
bash test-env/scripts/mail-relay-systemd-isolated.sh BUNDLE_DIRECTORY
```

## `MAILMOD-T-065` 受限 systemd 启用、启动及丢回执保护

- 级别：`contract`
- 覆盖需求：`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:6b5aa12519479d68b368a59cc71934d417185eb093f3e5ceb24216321d8cdc5a`
- 实现复核摘要：`sha256:c13be2cc7a9cec0a93dce89584d552339a9ba7c18534c1db1b0a5503be485e17`
- Fixture：隔离材料、合成 systemd 状态及随机 systemd 单元
- 目标能力：`filesystem`、`network`
- Oracle 来源：`filesystem`、`api`
- 有效性证明：`fault-injection`
- 有效性证据：隔离 systemd 状态机和回环服务，不证明远程安装或公网收发。 可选 Incus 子例使用独立 systemd，不代表公网、AD 或 DMS 验收。
- 超时：`5m`
- 敏感数据：仅合成凭据及证书

前置条件：

- 仅合成来源与 TLS 凭据；实机仅随机隔离单元
- 固定服务子例仅在明确隔离、无网卡的临时 Incus 项目运行，使用合成数据和测试证书

执行步骤：

- 检查来源目录、证书、磁盘和端口并记录意图
- 启用和启动来源，重试核对不重复执行
- 模拟启用或启动回执丢失、未确认结果与外来状态

可观察断言：

- 固定单元受限启动并通过身份和本机来源回读
- 回执丢失已实际生效时只读确认，不重复动作
- 未确认或外来状态不覆盖也不盲目执行
- 私有 systemd 中先拒绝清空服务凭据的全局覆盖，再核验固定服务启动和重复检查

反例与故障路径：

- 外来目录、错误单元、错误证书或端口冲突阻止启动
- 无法验证运行来源不得报告成功

清理：

- 确认隔离单元停止并禁用，检查启用链接后清理专用数据

执行入口：

```bash
go test -race -run '^TestActivateSystemd' ./modules/mail/cloudrelay
bash test-env/scripts/mail-relay-systemd-isolated.sh BUNDLE_DIRECTORY activate
```

有效性验证入口：

```bash
go test -race -run '^TestActivateSystemd' ./modules/mail/cloudrelay
bash test-env/scripts/mail-relay-systemd-isolated.sh BUNDLE_DIRECTORY activate
```

## `MAILMOD-T-066` VPS 固定远程助手请求与私有临时配置

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:6b5aa12519479d68b368a59cc71934d417185eb093f3e5ceb24216321d8cdc5a`
- 实现复核摘要：`sha256:8b16c757b9de1991fa922634dc8e311431d20db6665e96caf484c583f2843c44`
- Fixture：合成配置、私有临时目录及受控操作回调
- 目标能力：`filesystem`
- Oracle 来源：`filesystem`、`api`
- 有效性证明：`fault-injection`
- 有效性证据：受控回调和文件，不证明真实 sudoers 或远程服务安装。
- 超时：`2m`
- 敏感数据：仅合成凭据及证书

前置条件：

- 不操作正式 systemd 或 SSH

执行步骤：

- 向固定入口传递三种允许的操作和私有配置
- 校验暂存权限、重复输入规范化和清理
- 注入未知操作、重复字段、过大请求和失败回执

可观察断言：

- 只调用固定操作，不接受命令、路径或可执行文件
- 配置只进入私有文件，不输出密钥，正常结束后清理
- 故障结果保持未知或冲突，不伪报成功

反例与故障路径：

- 重复/未知字段及未支持操作不得执行
- 上下文撤销不得执行操作

清理：

- 隔离私有目录自动清理

执行入口：

```bash
go test -race -run '^TestBootstrap' ./modules/mail/cloudrelay
```

有效性验证入口：

```bash
go test -race -run '^TestBootstrap' ./modules/mail/cloudrelay
```

## `MAILMOD-T-067` 受限 SSH 主机公钥钉扎及固定远程命令

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:6b5aa12519479d68b368a59cc71934d417185eb093f3e5ceb24216321d8cdc5a`
- 实现复核摘要：`sha256:3ebae6e29c0eeb67790ac22651f7ae075a27bd40ab6651c03ebbcc59ee3f682d`
- Fixture：回环 SSH 服务、合成主机与客户端密钥及私有配置
- 目标能力：`network`
- Oracle 来源：`filesystem`、`api`
- 有效性证明：`fault-injection`
- 有效性证据：回环受控 SSH，不代表真实服务器强制命令、权限或端到端安装。
- 超时：`2m`
- 敏感数据：仅合成 SSH 密钥和配置

前置条件：

- 不操作正式 systemd 或 SSH

执行步骤：

- 使用固定主机公钥和专用密钥建立 SSH 会话
- 仅向固定助手命令的标准输入发送配置
- 注入错误主机密钥、重复响应和连接中断

可观察断言：

- 主机公钥不匹配时不会发送配置
- 只执行固定命令且配置和凭据不进入命令行或返回值
- 丢回执保持未知且不自动重试

反例与故障路径：

- 错误主机密钥、畸形响应或错误结果不得成功

清理：

- 关闭回环 SSH 服务与合成密钥

执行入口：

```bash
go test -race -run '^TestRelaySSHBootstrap' ./modules/mail/cloudflare/installer
```

有效性验证入口：

```bash
go test -race -run '^TestRelaySSHBootstrap' ./modules/mail/cloudflare/installer
```

## `MAILMOD-T-068` VPS 来源凭据固定生成和安全恢复

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:6b5aa12519479d68b368a59cc71934d417185eb093f3e5ceb24216321d8cdc5a`
- 实现复核摘要：`sha256:08a35d38c91e58ba48163aed32ec3582fc99b3461d5c58d3434959ce7ef4e609`
- Fixture：隔离操作目录、合成 SSH 密钥和 TLS 配置
- 目标能力：`filesystem`
- Oracle 来源：`filesystem`、`api`
- 有效性证明：`fault-injection`
- 有效性证据：私有操作记录，不代表远程安装或真实用户授权。
- 超时：`2m`
- 敏感数据：仅合成凭据及证书

前置条件：

- 仅合成凭据，不连接真实主机

执行步骤：

- 生成来源身份和独立令牌并重开操作记录
- 修改主机密钥、配置或破坏私有记录后重试
- 校验转发域和账号区域绑定、令牌隔离以及令牌改变后的冲突

可观察断言：

- 相同操作复用同一来源身份和凭据，SSH 私钥不写入记录
- 主机、部署公钥和配置变化不得认领旧操作

反例与故障路径：

- 凭据记录缺失、损坏或符号链接不能重新生成
- 外来目录不写入锁文件

清理：

- 隔离操作目录自动清理

执行入口：

```bash
go test -race -run '^TestRelayProvision(Generates|Refuses|ForwardBinds)' ./modules/mail/cloudflare/installer
```

有效性验证入口：

```bash
go test -race -run '^TestRelayProvisionGenerates|^TestRelayProvisionRefuses' ./modules/mail/cloudflare/installer
```

## `MAILMOD-T-069` 来源凭据与受限 SSH 安装动作协调

- 级别：`contract`
- 覆盖需求：`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:6b5aa12519479d68b368a59cc71934d417185eb093f3e5ceb24216321d8cdc5a`
- 实现复核摘要：`sha256:554dad9ee865b9a8c85a48541c018c13d9ca35af825e0a66976773953acd5562`
- Fixture：合成来源、受控 SSH 服务、撤权及审计替身
- 目标能力：`filesystem`、`network`
- Oracle 来源：`filesystem`、`api`
- 有效性证明：`fault-injection`
- 有效性证据：SSH 服务与授权替身，不代替真实强制命令、管理员或公网验收。
- 超时：`2m`
- 敏感数据：仅合成凭据及证书

前置条件：

- 仅合成凭据，不连接真实主机

执行步骤：

- 授权后生成固定来源，并向受控 SSH 固定命令发布
- 模拟审计失败、握手前后撤权及远程丢回执
- 重开操作并明确重试，校验来源凭据保持一致

可观察断言：

- 未确认发布不能启用，远程动作前审计和重新授权
- 响应后撤权不记录完成，丢回执不自动重发
- 明确恢复只复用绑定来源与主机身份

反例与故障路径：

- 授权或审计失败不得发出远程动作
- 丢回执和异常响应不得记录成功

清理：

- 回环 SSH 和私有临时目录自动清理

执行入口：

```bash
go test -race -run '^TestRelayProvisionRemote' ./modules/mail/cloudflare/installer
```

有效性验证入口：

```bash
go test -race -run '^TestRelayProvisionRemote' ./modules/mail/cloudflare/installer
```

## `MAILMOD-T-070` 生成的 VPS 来源交接至工作区 Secret 事务

- 级别：`contract`
- 覆盖需求：`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:6b5aa12519479d68b368a59cc71934d417185eb093f3e5ceb24216321d8cdc5a`
- 实现复核摘要：`sha256:88ac42eb05b02c778e3601995eb9a9446d555b3f0883aec8aac9b1095c84d062`
- Fixture：合成 SSH 结果、受控 TLS 来源及真实隔离工作区事务
- 目标能力：`filesystem`、`network`
- Oracle 来源：`filesystem`、`api`
- 有效性证明：`fault-injection`
- 有效性证据：受控 TLS 和隔离事务，远端发布/启动结果为替身；不代表真实邮件投递。
- 超时：`2m`
- 敏感数据：仅合成凭据及证书

前置条件：

- 仅合成来源与认证，不操作生产配置

执行步骤：

- 生成来源并模拟远端发布和启动确认
- 使用读取、控制及通知挑战核验来源
- 注入缺失完成标记后拒绝提交，再交接配置与 Secret
- 使用真实本地转发来源验证投递域及两类 Cloudflare 令牌进入正确配置和 Secret；发布的 VPS 配置不含令牌

可观察断言：

- 未确认远端启动不得准备或修改工作区
- 同一来源的独立令牌通过受限事务交接
- 沿用既有来源快照、审计和防复活规则

反例与故障路径：

- 缺失远端完成标记不得提交配置
- TLS 来源身份或授权失败不得伪报成功

清理：

- 受控 TLS 服务与隔离工作区自动清理

执行入口：

```bash
go test -race -run '^TestRelayProvision(Handoff|ForwardHandoff)' ./modules/mail/cloudflare/installer
```

有效性验证入口：

```bash
go test -race -run '^TestRelayProvisionHandoff' ./modules/mail/cloudflare/installer
```

## `MAILMOD-T-071` VPS 远程操作绑定来源配置并防止旧操作复活

- 级别：`contract`
- 覆盖需求：`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:6b5aa12519479d68b368a59cc71934d417185eb093f3e5ceb24216321d8cdc5a`
- 实现复核摘要：`sha256:0b7b874e7151cc453d45ec3da6cba909e63a812df79b6155be55ae1bbf4976c0`
- Fixture：隔离目录与合成凭据、受控授权或浏览器替身
- 目标能力：`filesystem`、`network`
- Oracle 来源：`filesystem`、`api`
- 有效性证明：`fault-injection`
- 有效性证据：使用受控替身；不代表真实远程安装或邮件投递。
- 超时：`2m`
- 敏感数据：仅合成凭据

前置条件：

- 仅使用合成凭据与隔离工作区

执行步骤：

- 运行定向测试，注入授权及状态变化

可观察断言：

- 授权失败不建立绑定
- 相同配置可重开重试，变化被拒
- 提交意图出现后拒绝远程操作

反例与故障路径：

- 错误权限、输入或状态不得继续安装

清理：

- 测试自动清理隔离数据

执行入口：

```bash
go test -race -run '^TestRelayRemotePlan' ./modules/mail/cloudflare/installer
```

有效性验证入口：

```bash
go test -race -run '^TestRelayRemotePlan' ./modules/mail/cloudflare/installer
```

## `MAILMOD-T-072` VPS 受限宿主安装请求和操作类型隔离

- 级别：`contract`
- 覆盖需求：`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:6b5aa12519479d68b368a59cc71934d417185eb093f3e5ceb24216321d8cdc5a`
- 实现复核摘要：`sha256:9b5a4cd2a3904d63d02d0f01b9a48916f8cd681527c231e82b1d8a1bf09dbd9c`
- Fixture：隔离目录、合成凭据、受控 SSH 服务、实际回环 TLS 来源与工作区事务
- 目标能力：`filesystem`、`network`
- Oracle 来源：`filesystem`、`api`
- 有效性证明：`fault-injection`
- 有效性证据：SSH 远端状态由受控替身返回，Linux 使用实际受控 TLS 来源及隔离工作区；不代表真实远程安装或邮件投递。 跨主机组合子例仅覆盖隔离发布或拒绝；无真实 AD、浏览器、systemd 激活、真实收发和完整恢复。
- 超时：`2m`
- 敏感数据：仅合成凭据

前置条件：

- 仅使用合成凭据与隔离工作区
- 跨主机子例只在明确授权的两台隔离主机上运行，使用一次性凭据、私有命名空间及临时隧道
- 真实 Worker 云组合仅显式启用、使用本机独立 Cloudflare 测试凭据及私有临时工作区，不将管理令牌传往其他主机；浏览器子例使用隔离 Chrome 进程及合成管理员会话

执行步骤：

- 运行定向测试，注入授权及状态变化

可观察断言：

- 仅授权服务可以调用四步安装
- 私钥不出现在返回或格式化输出
- 目录类型冲突、符号链接、缺失记录均拒绝
- 宿主发布与启动复用凭据，撤权及提交后旧操作被拒
- Linux 以模拟 SSH 响应连接真实受控 TLS 来源及隔离配置和 Secret 事务
- 实际宿主处理器通过受限 SSH 保留拒绝结果，不记录完成；隔离发布成功及重复执行复用来源

反例与故障路径：

- 错误权限、输入或状态不得继续安装

清理：

- 测试自动清理隔离数据
- 跨主机子例按租约停止隧道和隔离 sshd，删除临时容器、凭据与测试目录

执行入口：

```bash
go test -race -run '^TestMailVPS' ./internal/api/httpapi ./cmd/anasd
```

有效性验证入口：

```bash
go test -race -run '^TestMailVPS' ./internal/api/httpapi ./cmd/anasd
```

## `MAILMOD-T-073` 管理员 VPS 安装草稿绑定和浏览器凭据处理

- 级别：`contract`
- 覆盖需求：`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:6b5aa12519479d68b368a59cc71934d417185eb093f3e5ceb24216321d8cdc5a`
- 实现复核摘要：`sha256:6d799969480a85308597f9ae1896ce5a588698e60287a49cef77d6efef22c99f`
- Fixture：隔离目录与合成凭据、受控授权或浏览器替身
- 目标能力：`filesystem`、`network`
- Oracle 来源：`filesystem`、`api`
- 有效性证明：`fault-injection`
- 有效性证据：同实例组合子例使用受控会话及目录，覆盖真实 systemd 四步安装、合成 SMTP、签名通知及非超级用户 PostgreSQL 持久登记；不代表真实 AD、浏览器、DMS、外部邮件投递或完整恢复。跨主机子例仅覆盖隔离发布或拒绝。
- 超时：`2m`
- 敏感数据：仅合成凭据

前置条件：

- 仅使用合成凭据与隔离工作区
- 跨主机子例只在明确授权的两台隔离主机上运行，使用一次性凭据、私有命名空间及临时隧道

执行步骤：

- 运行定向测试，注入授权及状态变化
- 安装请求未返回时修改非敏感安装参数；返回成功后核对页面保留原操作 ID 并显示结果未知

可观察断言：

- 仅当前管理员和已保存草稿可调用
- 撤权和草稿变化被拒绝
- 浏览器提交后清除私钥和 Cloudflare 令牌且不保存在草稿或存储中
- 跨主机转发子例确认隔离 VPS 发布的投递域，并核对其运行配置不含 Cloudflare 令牌；此子例不启动服务
- 安装入口拒绝大小写变体和重复字段，且字段白名单覆盖输入类型
- 受控管理员会话调用真实邮件 API，经非 root 容器、真实 anasd、SSH 助手和隔离 systemd 完成四步安装及来源 Secret 提交；可写入主地址与别名路由、SMTP 收件、验证签名通知并拉取原文
- 显式启用 PostgreSQL 子例时，以非超级用户持久登记签名通知；重复登记不增加记录，冲突重复拒绝，来源记录通知已确认
- 请求期间当前非敏感安装参数变化不能将旧请求结果显示为当前成功，结果未知展示实际提交的操作 ID；秘密不进入参数快照或草稿

反例与故障路径：

- 错误权限、输入或状态不得继续安装
- 大小写变体字段不得调用安装器

清理：

- 测试自动清理隔离数据
- 跨主机子例按租约停止隧道和隔离 sshd，删除临时容器、凭据与测试目录

执行入口：

```bash
go test -race -run '^TestVPSInstallRequires' ./modules/mail/service
node test-env/playwright/mail-vps-install-ui.test.mjs
```

有效性验证入口：

```bash
go test -race -run '^TestVPSInstallRequires' ./modules/mail/service
```

## `MAILMOD-T-074` 真实受限 SSH 助手只读调用及拒绝未知主机

- 级别：`contract`
- 覆盖需求：`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:6b5aa12519479d68b368a59cc71934d417185eb093f3e5ceb24216321d8cdc5a`
- 实现复核摘要：`sha256:a05f78b997abae7dd2d612c8d95e105c1da8894785f0d48cad374664f679cf9a`
- Fixture：显式提供的隔离真实 SSH 服务、一次性受限账号和助手；缺少夹具则跳过
- 目标能力：`filesystem`、`network`
- Oracle 来源：`api`
- 有效性证明：`fault-injection`
- 有效性证据：仅在显式真实 SSH 夹具运行，不代表发布、启动或邮件投递；直接读取返回值以区分网络失败。 跨主机组合子例仅覆盖隔离发布或拒绝；无真实 AD、浏览器、systemd 激活、真实收发和完整恢复。
- 超时：`2m`
- 敏感数据：仅临时测试密钥与合成凭据

前置条件：

- 提供隔离 SSH 监听、核验的主机公钥和临时受限客户端私钥
- 测试助手所在主机没有同名邮件中转安装
- 跨主机子例只在明确授权的两台隔离主机上运行，使用一次性凭据、私有命名空间及临时隧道

执行步骤：

- 通过固定强制命令只读调用真实助手
- 检查缺失安装的明确冲突及错误主机公钥拒绝

可观察断言：

- 真实助手返回冲突且不安装服务
- 固定客户端返回冲突，不可信主机公钥导致未知且不继续
- 可指定独立测试身份，并以固定路径执行真实助手
- finance 的真实 Go SSH 客户端经临时隧道访问 OSA 隔离 sshd，错误主机公钥仍拒绝

反例与故障路径：

- 错误主机公钥拒绝
- 缺失来源不得伪报已安装

清理：

- 测试夹具负责停止独立 SSH 服务及清除临时材料
- 跨主机子例按租约停止隧道和隔离 sshd，删除临时容器、凭据与测试目录

执行入口：

```bash
go test -race -run '^TestRelaySSHRealRestrictedInspect$' ./modules/mail/cloudflare/installer
```

有效性验证入口：

```bash
go test -race -run '^TestRelaySSHRealRestrictedInspect$' ./modules/mail/cloudflare/installer
```

## `MAILMOD-T-075` VPS 受限助手二进制安全发布与恢复

- 级别：`contract`
- 覆盖需求：`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:6b5aa12519479d68b368a59cc71934d417185eb093f3e5ceb24216321d8cdc5a`
- 实现复核摘要：`sha256:0b3812ca5bc47185d5fba7f5adcd859e819a53c3a31291644968b4517327d40d`
- Fixture：临时目录、合成二进制及中断状态
- 目标能力：`filesystem`
- Oracle 来源：`filesystem`
- 有效性证明：`fault-injection`
- 有效性证据：模拟文件删除和中断状态；不代表 SSH 授权、实际安装或邮件投递。
- 超时：`2m`
- 敏感数据：仅合成程序

前置条件：

- 隔离目录，无生产助手和凭据

执行步骤：

- 发布并重复核验相同程序
- 注入完整或缺失暂存、状态缺失和已有目录

可观察断言：

- 目标私有绑定和程序文件权限正确
- 相同程序幂等重试
- 完整暂存可恢复
- 标准 libexec 缺失时安全创建，已有符号链接、不可遍历或可写目录被拒绝

反例与故障路径：

- 未知目录、符号链接和程序变化不接管
- 已完成目标缺失不重建
- 中断目录创建或暂存缺失保持未知

清理：

- 隔离目录由测试自动清理

执行入口：

```bash
go test -race -run '^TestBootstrapPublish' ./modules/mail/cloudrelay
```

有效性验证入口：

```bash
go test -race -run '^TestBootstrapPublish' ./modules/mail/cloudrelay
```

## `MAILMOD-T-076` VPS 受限账户安装、授权检查及恢复

- 级别：`contract`
- 覆盖需求：`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:6b5aa12519479d68b368a59cc71934d417185eb093f3e5ceb24216321d8cdc5a`
- 实现复核摘要：`sha256:9d6974e55b0388ec07d7eb5006980f059ec3e75816fa1dec1ab036d1562624a1`
- Fixture：合成公钥、受控 sshd/sudo 策略和私有日志；真实系统工具仅在显式隔离命名空间执行
- 目标能力：`filesystem`
- Oracle 来源：`filesystem`
- 有效性证明：`fault-injection`
- 有效性证据：故障注入和 OSA 私有挂载命名空间的实际系统工具、简化 PAM 及回环 SSH；不证明真实宿主 PAM、其他 SSH 条件或完整远程安装。 跨主机组合子例仅覆盖隔离发布或拒绝；无真实 AD、浏览器、systemd 激活、真实收发和完整恢复。
- 超时：`2m`
- 敏感数据：仅合成公钥

前置条件：

- 只用合成公钥，不修改生产 SSH 配置
- 真实系统测试仅在隔离主机以 root 显式运行，使用私有挂载命名空间和合成 SSH 密钥
- 跨主机子例只在明确授权的两台隔离主机上运行，使用一次性凭据、私有命名空间及临时隧道

执行步骤：

- 生成固定身份、公钥强制命令及 sudoers 材料
- 注入额外认证方式和不安全公钥文件
- 检查 sudo 当前生效列表，注入额外规则、其他命令、运行用户和选项
- 安装绑定账号、公钥和 sudo 规则；重复执行并注入外来资源、丢失回执、额外组、额外权限和文件删除

可观察断言：

- 单个 Ed25519 公钥生成固定受限规则
- 指定上下文启用公钥且禁用其他认证来源
- 公钥文件拒绝符号链接及可写文件
- 固定账号当前 sudo 列表仅有一条 root 固定助手免密命令；额外授权被拒绝
- 外来账号和文件不接管；先检查 sudo 再开放公钥；完整暂存可恢复，未确认目录或缺失暂存保持未知
- 独立命名空间的真实 useradd、sudo、sshd 和受限强制命令可运行，额外组与权限被拒绝
- 隔离账号数据库结合 OSA PAM 公共配置，通过实际 sshd、sudo 和 Go SSH 客户端完成受限检查

反例与故障路径：

- 多个密钥和已有命令选项不得注入
- 额外认证方式、可覆盖的强制命令和缺少算法被拒绝
- 拒绝多条 sudo 授权、ALL、附加参数、其他运行用户或组以及未识别选项
- 已完成的账号、公钥或规则被删除或变化时不得重建；不明创建结果不得盲目重复

清理：

- 测试临时文件自动清理
- 真实系统子例关闭测试 sshd 并清理私有命名空间目录，不修改宿主账号配置
- 跨主机子例按租约停止隧道和隔离 sshd，删除临时容器、凭据与测试目录

执行入口：

```bash
go test -race -run '^TestBootstrap(Access|Account|SSHD|Sudo)' ./modules/mail/cloudrelay
```

有效性验证入口：

```bash
go test -race -run '^TestBootstrap(Access|Account|SSHD|Sudo)' ./modules/mail/cloudrelay
```

## `MAILMOD-T-077` 签名通知拒绝有歧义的 JSON 字段

- 级别：`contract`
- 覆盖需求：`MAILMOD-R-056`、`MAILMOD-R-058`
- 需求复核摘要：`sha256:652028a52936c43a895b5a9cfb4b2fe85ba0574462828256eaa21d8e29c58a05`
- 实现复核摘要：`sha256:6c90fd09a54ffefedcadc090e829bcb50b926c3f67e0395c020616e719c5d87b`
- Fixture：合成来源身份和 HMAC 通知；显式配置隔离 PostgreSQL 才执行数据库子例
- 目标能力：`filesystem`
- Oracle 来源：`api`
- 有效性证明：`fault-injection`
- 有效性证据：本地记录器和显式隔离 PostgreSQL；不代表真实 Worker/VPS 或邮件入箱。
- 超时：`2m`
- 敏感数据：仅合成密钥

前置条件：

- 使用合成来源及记录器

执行步骤：

- 对重复字段、大小写变体、缺失字段和尾随对象签名并提交

可观察断言：

- 仅精确字段且无重复的通知可进入处理
- 格式异常不得写通知任务或唤醒取信
- 真实隔离 PostgreSQL 中无效通知不落库、正常重复通知仅一条

反例与故障路径：

- 合法签名的重复字段和大小写变体返回 400
- 缺失字段或尾随对象被拒绝

清理：

- 测试自动清理

执行入口：

```bash
go test -race -run '^TestNotificationRejectsAmbiguousSignedJSON' ./modules/mail/ingress
go test -race -run '^TestPostgreSQLNotificationRejectsAmbiguousSignedJSON' ./modules/mail/store
```

有效性验证入口：

```bash
go test -race -run '^TestNotificationRejectsAmbiguousSignedJSON' ./modules/mail/ingress
```

## `MAILMOD-T-078` 真实 Worker/R2 通知到 finance 正式处理器和隔离 PostgreSQL 子集

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-056`、`MAILMOD-R-057`、`MAILMOD-R-058`
- 需求复核摘要：`sha256:6f48ef3b577b6d64517977dc453914b419f174b8ee0da8b98b8f910b4ae5a18e`
- 实现复核摘要：`sha256:d41e72ff25661b1089c7beade726085c041f01e55d38dbdf99c28d7fc31f099a`
- Fixture：真实隔离 Worker/R2、短期受限事件夹具、临时 HTTPS 隧道、finance 正式通知处理器及独立 PostgreSQL
- 目标能力：`https`、`cloudflare`、`r2`、`ssh`、`database`
- Oracle 来源：`api`、`database`、`network`、`runtime`
- 有效性证明：`counterexample`
- 有效性证据：验证对照使用真实 Cloudflare 来源与隔离 PG；EmailEvent 合成，未执行真实 SMTP、消费者或 DMS。
- 超时：`15m`
- 敏感数据：云管理 Token 留本机；仅测试密钥进入私有临时输入，报告不含私钥或原文

前置条件：

- 显式配置受限测试 Token、测试制品和私有报告位置；R2 订阅已获授权
- finance 使用随机测试容器，连接只绑定回环；无需修改现有 DNS 或邮箱
- 测试注入合成事件，不代表真实 SMTP 或 DMS

执行步骤：

- 使用一次性来源密钥、主地址、别名和附加箱地址创建随机来源和测试规则
- 经真实 R2 保存原文后由正式 Worker 发送通知到 finance
- 核对 PG 通知落库、重复和伪造通知、原文保留和来源通知标记
- 验证并删除本轮资源及临时数据库

可观察断言：

- 公开 TLS 和本地来源证书均验证
- 每个原文的真实签名通知在 PG 只登记一次
- 重复、伪造及歧义通知不增加任务
- 未产生 DMS 回执时来源保留原文
- 主地址与别名归属同一邮箱、附加地址归属另一邮箱，均关联各自 claim 版本

反例与故障路径：

- 签名错误 401；签名正确但字段歧义 400
- 来源、云资源或清理结果未知不得报告通过

清理：

- 只按创建的 Worker ID 删除本轮来源及空桶；关闭隧道、专用测试容器和临时凭据；未知对象保留

执行入口：

```bash
node test-env/fixtures/mail-notification-live/run.mjs
```

有效性验证入口：

```bash
node test-env/fixtures/mail-notification-live/run.mjs
```

## `MAILMOD-T-079` OSA VPS SMTP 暂存和通知至 finance 隔离 PostgreSQL 子集

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-041`、`MAILMOD-R-056`、`MAILMOD-R-057`、`MAILMOD-R-058`
- 需求复核摘要：`sha256:7b214da7fd4d07e15d8d54adad6c90eb6655d74f90742ae959b2ab58c249a23b`
- 实现复核摘要：`sha256:dde760698c9da3b2932fb78c4bce6f40900d63fa6b61a899d6ed2780e12a4b94`
- Fixture：OSA 非特权临时 VPS 中转、回环 SMTP/HTTPS、临时 HTTPS 隧道、finance 正式通知处理器及独立 PostgreSQL
- 目标能力：`https`、`ssh`、`smtp`、`database`
- Oracle 来源：`api`、`database`、`network`、`runtime`
- 有效性证明：`counterexample`
- 有效性证据：以未知 SMTP 地址、错误来源读取令牌和实际断开通知接收链路作反例；使用真实 SMTP 与跨主机通知，但未接消费调度或 DMS。
- 超时：`15m`
- 敏感数据：仅一次性合成凭据与测试原文；私有输入与报告，生产凭据不参与

前置条件：

- 显式提供两份 Linux 测试制品和私有报告路径；两个远端主机均已获测试授权
- 使用 example.test 合成地址和独立凭据；不修改 DNS、现有账户、系统服务或业务邮箱
- 测试只覆盖 SMTP 到通知登记子集，不代表 DMS 入箱或生产端口连通

执行步骤：

- 以短期证书和独立凭据启动隔离 PostgreSQL、finance 通知处理器与 OSA VPS 中转
- 通过受限控制接口设置主地址、别名和独立邮箱路由，使用 STARTTLS 逐个提交测试邮件
- 验证原文摘要、邮箱和地址版本、通知成功标记及 finance 持久任务，并拒收未知地址
- 断开接收隧道后再次 SMTP 收件，核验来源记录失败并保留原文；恢复连接并等待通知重试
- 停止测试进程，核验并清理临时来源、数据库和凭据

可观察断言：

- STARTTLS 验证隔离证书，公开通知 HTTPS 验证服务证书
- SMTP 信封分别确定主地址、别名及独立箱目标，伪造 To 不改变目标
- 来源记录成功通知，finance 持久登记对应任务；无 DMS 回执时原文仍可读取
- 未知地址拒收，错误读取令牌拒绝
- 临时资源清理结果可核验
- 通知链路中断时原文保留，恢复后至少第二次尝试成功且任务持久登记

反例与故障路径：

- 未知收件人 SMTP 拒收；错误读取令牌 401
- 来源、任务或清理结果未知不得报告通过
- 接收隧道中断时通知失败，不能伪报通知成功或清除原文

清理：

- SSH 租约终止后仅删除本轮独占临时目录和随机标记数据库；停止临时隧道和转发

执行入口：

```bash
node test-env/fixtures/mail-vps-notification-live/run.mjs
```

有效性验证入口：

```bash
node test-env/fixtures/mail-vps-notification-live/run.mjs
```

## `MAILMOD-T-080` VPS 实际 SMTP、Webhook 与真实 DMS/Roundcube 隔离组合

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-041`、`MAILMOD-R-052`、`MAILMOD-R-056`、`MAILMOD-R-057`、`MAILMOD-R-058`、`MAILMOD-R-059`、`MAILMOD-R-062`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:3b5b55bd51803567be020deada5cfc2765670cd349dc46b18b432a4094d446a2`
- 实现复核摘要：`sha256:db392d258405454792dbdd6967d21ae25e854866923d724810009638a76919d3`
- Fixture：finance 专用隔离 Docker daemon 的正式 VPS 来源、PostgreSQL、DMS 及 Roundcube；另提供显式启用的 OSA 来源跨主机 TLS 隧道夹具
- 目标能力：`database`、`smtp`、`https`、`docker`、`ssh`
- Oracle 来源：`api`、`database`、`network`、`runtime`
- 有效性证明：`counterexample`
- 有效性证据：邮件使用伪造 To 且对来源重复扫描；可显式关闭通知入口验证定时补取。跨主机子例通过临时 HTTPS 与受限隧道连接隔离组件；它不等同整台 NAS 离线，也不验证 Cloudflare 公开转发或真实 AD。
- 超时：`12m`
- 敏感数据：仅使用合成身份和测试密钥；私有测试结果不含业务邮件

前置条件：

- 显式提供测试制品和专用 daemon，业务容器不参与
- 以合成目录和地址验证主箱、别名和附加箱；普通子例不使用公网邮件 DNS；公网联合子例须显式配置隔离测试域及受限凭据，来源切换子例要求仅含隔离数据库 DSN 的私有 MAIL_STORE_TEST_CONFIG
- 跨主机子例须使用已授权的测试包及两台目标；普通子例的 OSA 仅回环监听，公网联合子例使用限时隔离 SMTP 监听，临时 HTTPS 通知只接受签名请求

执行步骤：

- 启动固定 DMS 与 Roundcube、独立数据库和正式 Go 来源、通知处理器及 Consumer
- 通过实际协调器从 PostgreSQL 投影同步并核对 VPS 三地址绑定，分别用 STARTTLS SMTP 提交附带二进制附件的测试邮件
- 检查通知、导入及来源最终回执；分别以 IMAP 和 Roundcube 检查实际目标邮件
- 重新轮询来源并验证不重复投递
- 显式开启中断子例时关闭通知入口，重启消费调度并等待初次扫描，提交第四封邮件并等待真实一分钟定时扫描
- 清理隔离资源并核对业务容器清单
- 在独立 PG 和两个真实 TLS 路由处理器中核对多来源先确认本地路由，再处理公开目标；任一来源不可用不得开放邮箱（DMS、目录及公开目标为受控替身）
- 显式开启转发子例时，以真实 DMS 应用新投影、正式 VPS 转发目标和受控待验证结果验证 SMTP 收件、通知、IMAP 与 Roundcube；非真实 Cloudflare 验证信
- 显式关闭通知隧道并停止消费，核验真实 Worker 通知失败和原文留存，保持断连至少 70 秒后恢复取信并检查去重
- 显式启用跨主机子例时，由 OSA 正式来源接收同一批合成邮件并通知 finance；以正式协调器、DMS 回执、IMAP 和 Roundcube 验证分箱及去重
- 以实际 PG、来源路由处理器和受控 Cloudflare TLS 替身验证 Worker 与转发 VPS 双向切换、两个转发 VPS 切换、待验证、漂移阻断及删除响应丢失后的协调器重建
- 显式启用公网联合子例：先完成 finance PG 的路由登记并回读 OSA 来源，确认目标后仅将两条消息标识传给 finance，再验证测试邮件的 DMS 回执、IMAP 和 Roundcube；预备模式只验证路由及中断清理

可观察断言：

- 主地址与别名进入同一主箱，附加地址进入独立邮箱；伪造 To 不改变目标
- 直收来源无需 Cloudflare 规则，但 Worker 缺少规则时不能报告成功；直收重试清理旧 Cloudflare 错误；从 Worker 准备直收 VPS 时主地址和别名保持在两个来源且旧公开规则不撤销，MX 切换仍未确认
- 隔离 PG 协调器拒绝直收/转发模式不匹配且不写源路由；受控转发替身被调用并保持待验证，不能代表真实云验收
- 通知持久登记和 DMS 原生回执各自完成，重复来源扫描不重复导入
- 真实 IMAP 正文和二进制附件及 Roundcube 展示均匹配
- 隔离模式先经真实 PG 协调路由，保护验证信不被导入，再以真实 DMS、IMAP 和 Roundcube 核对合成测试邮件及附件；不等同真实 Cloudflare 验收
- 通知不可达时邮件保存在来源，定时扫描将其投递到 DMS，确认后重扫不重复投递
- 真实 Cloudflare 转发联合夹具不得下载、确认或转送目标验证信；缺失验证信、目标漂移、额外消息和分页不明确时拒绝测试输入；测试专用过滤视图不代替生产消费者完整验收
- 公网联合夹具只允许与已验证消息 ID 完全匹配的测试邮件；来源注册、信号发布、异常清理和独立 DMS intake 是否执行必须按实际结果记录
- 不满足显式隔离条件时禁止执行

反例与故障路径：

- 伪造 To 不决定目标
- 重复轮询不能重复投递
- 任何服务、回执或清理失败不能报告整项通过

清理：

- 停止隔离 DMS、PG、Roundcube 和专用 daemon，删除一次性运行凭据并核对业务容器清单

执行入口：

```bash
python3 test-env/scripts/server-mail-dms-runtime-e2e.py
node test-env/fixtures/mail-vps-crosshost/run.mjs
go test ./modules/mail/service -run '^TestCloudflareVPSFixture'
go test ./modules/mail/service -run '^TestPostgreSQLVPSFixtureProtectsVerification$'
go test ./modules/mail/service -run '^TestNativePublicVPS'
node test-env/fixtures/mail-cloudflare-vps-forward-live/native-signal.test.mjs
go test ./modules/mail/service -run '^TestPostgreSQLWorkerToForwardCutoverPreservesOldUntilVerified$'
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-dms-runtime-e2e.py
```

## `MAILMOD-T-081` 邮件安装专用 Unix 套接字权限、TLS 与授权边界

- 级别：`contract`
- 覆盖需求：`MAILMOD-R-046`、`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:a72b1d6c7279f1787f5d3c487f53e53a4c84fe9346cc9849c32ec3263203b641`
- 实现复核摘要：`sha256:bd31993881241cf1c000f8e008a239f04b65688adfcc3b784567cdbb9d6a7a24`
- Fixture：私有目录、真实 Unix 套接字和受控 TLS、服务令牌及工作区
- 目标能力：`filesystem`、`network`、`https`
- Oracle 来源：`api`、`filesystem`、`network`
- 有效性证明：`fault-injection`
- 有效性证据：本机和 finance 隔离测试验证接口边界与只读容器挂载；同实例组合子例覆盖隔离 systemd 安装、合成 SMTP、签名通知及非超级用户 PostgreSQL 持久登记；Worker 云组合的管理员和目录为替身。均无真实 AD、浏览器、DMS、外部投递和完整恢复。跨主机子例仅覆盖隔离发布或拒绝。
- 超时：`5m`
- 敏感数据：仅使用合成令牌及一次性测试证书

前置条件：

- 仅在明确隔离的临时目录运行，普通子例使用合成凭据；真实 Cloudflare 子例须显式启用并使用已授权的本机受限测试令牌
- 邮件服务和 anasd 使用相同 TLS 身份及受控工作区
- 真实容器子例仅在显式设置 MAIL_SOCKET_DOCKER_LIVE=1、root 和固定镜像时执行
- 真实 anasd 启动子例仅在隔离 Linux 主机显式设置 MAIL_SOCKET_ANASD_LIVE=1 且以 root 运行
- 容器直连真实 anasd 子例还须显式设置 MAIL_SOCKET_DOCKER_LIVE=1 并使用已核对的固定镜像
- 真实邮件客户端子例还须提供隔离 Linux 测试程序 MAIL_SOCKET_CLIENT_BINARY；仅使用合成工作区
- 跨主机子例只在明确授权的两台隔离主机上运行，使用一次性凭据、私有命名空间及临时隧道

执行步骤：

- 校验只接受专用目录、匹配服务组和工作区 grant 的配置
- 创建套接字并使用 TLS 与正式服务路由、客户端分别联调
- 注入错误令牌、撤权、错误证书、外来文件、活动监听、陈旧套接字及并发实例
- 验证其他管理接口不可达、故障不回退 TCP，并清理本轮套接字
- 在 finance 用无网络、只读挂载和 UID 65532 的隔离容器验证 TLS 套接字访问
- 启动真实 anasd 并使用其实际签发的服务令牌，通过 TLS 套接字调用实际安装处理器；隔离工作区缺配置时确认失败关闭，验证错误 Host、撤权和退出清理
- 同机以合成管理员经正式邮件 API、服务身份和 TLS 套接字调用实际宿主安装器，连接随机真实 Cloudflare 来源并提交隔离配置/Secret，核对重复提交
- 使用真实浏览器在实际管理员页面填写隔离配置并触发相同调用，核对请求结果、凭据清除及不得显示邮件启用

可观察断言：

- 独立监听只接受邮件安装路由，仍需 TLS、精确服务 grant 和实时重验
- 目录、锁和套接字权限符合策略，未知或被替换文件不能被删除
- 活动监听不会被覆盖，仅可恢复符合身份要求的失效套接字
- 客户端验证 HTTPS 证书，套接字不可用不回退 TCP
- Linux 容器以 65532:65532 通过只读目录挂载连接并验证证书
- Unix 套接字的 Host 必须是回环地址或显式允许的 DNS 名，端口须匹配控制台端口；真实 daemon 的令牌和路由策略生效
- 隔离非 root 容器只读挂载真实令牌和套接字时，能经证书校验到达真实安装处理器，同时拒绝其他接口和错误 Host
- 实际邮件安装客户端以 UID 65532 使用真实签发令牌及证书拨号，并由宿主核对独有操作记录证明到达实际处理器
- 受控管理员会话与配置草稿通过实际管理员安装 API、真实客户端和真实 anasd；缺失配置返回未确认而非成功
- 真实管理员 VPS API 经服务令牌及 TLS Unix 套接字调用隔离真实 anasd，完成固定服务四步安装、来源事务及合成别名收件和签名通知
- 合成管理员调用真实受限服务身份和宿主处理器完成随机 Worker 来源与隔离工作区事务，未将配置保存当作收信启用
- 真实浏览器使用合成会话完成隔离云安装及重复提交，凭据清空且不写入页面和浏览器存储；依操作身份确认资源清理

反例与故障路径：

- 拒绝无授权、撤权、错误证书、其他接口及不安全路径
- 并发、未知文件和替换文件不被覆盖或删除

清理：

- 测试删除本轮专用目录并关闭监听
- 跨主机子例按租约停止隧道和隔离 sshd，删除临时容器、凭据与测试目录

执行入口：

```bash
go test -race ./cmd/anasd ./internal/api/httpapi ./internal/consoleconfig ./modules/mail/service ./modules/mail/hook
go test -run ^TestWorkerAdminRealHostCloudSocket$ ./cmd/anasd
```

有效性验证入口：

```bash
go test -race ./cmd/anasd ./internal/api/httpapi ./internal/consoleconfig ./modules/mail/service ./modules/mail/hook
```

## `MAILMOD-T-082` 主箱、别名和附加箱通过 Resend 外发及附件验证

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-043`
- 需求复核摘要：`sha256:a90844c12a151b7c7b7fa36b3825367c939a78e53c5f2f0ae15ad076661d1691`
- 实现复核摘要：`sha256:664c38cca1cb7aea6ffe581da80e8e90a8292920961c2b188be7edda83f390dc`
- Fixture：finance 专用隔离 Docker、固定 DMS 与 Roundcube、合成目录和邮箱；仅显式启用时使用受限 Resend 测试凭据及用户控制的收件箱
- 目标能力：`database`、`smtp`、`https`、`docker`、`ssh`
- Oracle 来源：`api`、`database`、`network`、`runtime`
- 有效性证明：`counterexample`
- 有效性证据：分别保存真实外发轮和收件箱观察，合成目录、测试域及独立轮次的限制写入邮件计划；不能代替真实 Samba、正式域或全部一期验收。
- 超时：`15m`
- 敏感数据：仅使用受限测试凭据和合成正文；不上传业务邮件或账号管理令牌

前置条件：

- 本地轮不连接公网，不使用服务商凭据；三种身份分别运行并使用不同测试标识
- 真实外发须明确授权服务商测试密钥和固定受控收件人，使用独立测试域、独立队列及全新一次性标识；结果未知不得盲目重发

执行步骤：

- 经真实 Roundcube 会话选择受管身份并上传合成附件
- 本地轮发送到隔离目标，以实际 IMAP 原文检查 From、正文与附件字节
- 外发轮在持久记录唯一提交意图后，经真实 DMS 和 Resend SMTP 向固定受控目标至多提交一封
- 分别检查本地队列、服务商事件及收件箱原文；逐身份保留来源和失败边界
- 清理临时容器与运行凭据，核对业务容器清单

可观察断言：

- 主箱、别名及附加箱仅可使用其受管发件身份
- 收件箱原文保留正确 From、正文和附件字节
- SMTP 接受、供应商接受和实际收件分开记录；不可观察时不得显示成功
- 提交标记持久化先于外发；不确定结果不得自动重复提交

反例与故障路径：

- 未显式启用或不具备隔离配置时不发送公网邮件
- 未授权发件身份被拒绝；临时标记已存在时不得再次提交
- 任何收件、验证或清理失败不能报告整轮通过

清理：

- 清理隔离容器、网络和运行凭据，核对业务容器清单；测试密钥按授权留待剩余联调后撤销

执行入口：

```bash
go test ./modules/mail/service -run ^TestRoundcubeNativeMailProtocol$
python3 test-env/fixtures/mail-vps-native/run.py /absolute/private-fixture-directory EXPECTED_SHA256
```

有效性验证入口：

```bash
go test ./modules/mail/service -run ^TestRoundcubeNativeMailProtocol$
```

## `MAILMOD-T-083` 停机备份在捕获前确认容器状态

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-035`
- 需求复核摘要：`sha256:240cfe87748bc9f1110006dc5e0deb5688eab68d7225c55abcdf999f8c45e122`
- 实现复核摘要：`sha256:0e1198f0e0266fc4c806740c6b0ca5de9ea393680ac5ef6cde454669ba849151`
- Fixture：独立模拟 Compose 停机事务；明确启用时在 finance 专用 Docker daemon 的无网络临时容器验证
- 目标能力：`filesystem`、`docker`、`ssh`
- Oracle 来源：`filesystem`、`runtime`
- 有效性证明：`fault-injection`
- 有效性证据：隔离实机子例使用实际 Docker 容器和 Compose；注入由测试包装器控制，不运行完整正式备份、邮件服务、目录或恢复流程，结果与剩余验收见邮件计划。
- 超时：`15m`
- 敏感数据：仅合成配置，无业务邮件或凭据

前置条件：

- 本机测试使用临时发布目录和受控 Compose 子进程，不连接业务容器
- 实机子例只允许专用 Docker socket、固定 daemon 数据目录和固定镜像；容器无公网端口、网络或业务挂载

执行步骤：

- 记录原运行模块并执行声明的停机流程
- 模拟停机命令成功但容器仍运行、状态失败、超时和坏状态；核对失败不进入捕获
- 在专用 daemon 创建隔离容器，使用实际 Compose 停止并回读退出状态，再恢复原运行状态
- 对真实容器注入伪成功及查询失败，核对失败和恢复；删除测试容器并核对业务容器清单

可观察断言：

- 停机失败、超时、模块制品或冻结环境缺失、状态读取失败均阻止捕获
- 正在运行、暂停、重启中、未知和坏 JSON 均不能证明已停止
- 实际容器停机后回读退出状态，恢复只重启原先运行的容器
- 停止前后模块清单变化不能作为成功备份

反例与故障路径：

- 停止命令返回成功但容器仍运行必须失败
- 状态查询超时、不可用或输出无效必须失败
- 失败保留现有恢复边界，不将不确定状态标成备份成功

清理：

- 停止并删除本轮容器及专用 daemon，核对业务 Docker 容器清单

执行入口：

```bash
go test -race ./internal/runner -run ^TestBackupStop
python3 test-env/fixtures/mail-vps-native/backup_stop.py /absolute/private-fixture-directory EXPECTED_SHA256
```

有效性验证入口：

```bash
go test -race ./internal/runner -run ^TestBackupStop
```
