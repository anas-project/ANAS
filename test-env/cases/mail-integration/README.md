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
| `MAILMOD-T-005` | e2e | `MAILMOD-R-039`、`MAILMOD-R-063`、`MAILMOD-R-064`、`MAILMOD-R-065`、`MAILMOD-R-066`、`MAILMOD-R-054`、`MAILMOD-R-070`、`MAILMOD-R-076` | test-env/playwright/mail-formal-sso.mjs<br>test-env/playwright/mail-setup-ui.test.mjs<br>modules/mail/service/setup_test.go<br>modules/mail/store/setup_test.go<br>modules/mail/service/ingress_status_test.go<br>modules/mail/service/setup_verify_test.go<br>modules/mail/store/setup_receiver_postgres_test.go<br>modules/mail/service/setup_readiness_test.go<br>modules/mail/service/setup_receiver_test.go<br>modules/mail/store/setup_readiness_test.go<br>modules/mail/store/setup_receiver_test.go<br>modules/mail/service/setup_notification_observation_test.go<br>modules/mail/service/setup_notification_test.go<br>modules/mail/service/setup_notification_ui_test.mjs<br>modules/mail/store/setup_notification_postgres_test.go<br>modules/mail/store/setup_direct_postgres_test.go<br>modules/mail/store/setup_direct_test.go |
| `MAILMOD-T-006` | e2e | `MAILMOD-R-045` | modules/mail/dms/outbound_live_test.go<br>test-env/scripts/server-mail-dms-runtime-e2e.py<br>modules/mail/service/ingress_native_test.go |
| `MAILMOD-T-007` | e2e | `MAILMOD-R-052`、`MAILMOD-R-058`、`MAILMOD-R-057` | modules/mail/dms/intake_live_test.go<br>modules/mail/dms/intake_forgery_live_test.go<br>modules/mail/dms/intake_trace_counterexample_live_test.go<br>modules/mail/dms/intake_test.go<br>test-env/fixtures/mail-filter-probe/experiment.py<br>test-env/fixtures/mail-filter-probe/milter_observation.py<br>test-env/fixtures/mail-filter-probe/copy_binding.py<br>test-env/fixtures/mail-filter-probe/test_copy_binding.py<br>test-env/scripts/server-mail-dms-runtime-e2e.py<br>modules/mail/service/ingress_native_test.go<br>test-env/fixtures/mail-filter-probe/copy_store.py<br>test-env/fixtures/mail-filter-probe/test_copy_store.py<br>test-env/scripts/test_mail_runtime_runners.py<br>modules/mail/dms/proof_message_test.go<br>modules/mail/dms/proof_store_test.go<br>modules/mail/dms/proof_crash_live_test.go<br>modules/mail/service/mail_delivery_address_native_test.go<br>test-env/fixtures/mail-filter-probe/native_copy_matrix.py<br>test-env/fixtures/mail-filter-probe/filter_edits.py |
| `MAILMOD-T-008` | e2e | `MAILMOD-R-041`、`MAILMOD-R-052`、`MAILMOD-R-058` | modules/mail/store/ingress_test.go<br>modules/mail/store/ingress_consumer_test.go<br>modules/mail/ingress/source_test.go<br>test-env/scripts/server-mail-store-runtime-e2e.py<br>test-env/scripts/test_mail_runtime_runners.py |
| `MAILMOD-T-009` | unit | `MAILMOD-R-040`、`MAILMOD-R-041`、`MAILMOD-R-046`、`MAILMOD-R-048`、`MAILMOD-R-052`、`MAILMOD-R-057`、`MAILMOD-R-058`、`MAILMOD-R-054`、`MAILMOD-R-062` | modules/mail/cloudflare/worker.test.mjs<br>modules/mail/ingress/routes_test.go<br>modules/mail/ingress/status_test.go<br>modules/mail/ingress/config_test.go<br>modules/mail/hook/main_test.go<br>modules/mail/ingress/cloudflare_rules_test.go<br>modules/mail/ingress/cloudflare_forward_test.go<br>modules/mail/ingress/cloudflare_forward_live_test.go<br>modules/mail/ingress/forward_destination_sync_test.go<br>modules/mail/ingress/forward_rule_sync_test.go<br>modules/mail/ingress/forward_sync_test.go<br>modules/mail/ingress/forward_cutover_test.go<br>modules/mail/ingress/consumer_test.go<br>modules/mail/ingress/preflight_test.go<br>modules/mail/service/ingress_test.go<br>modules/mail/service/config_finance_readonly_test.go<br>modules/mail/ingress/cloudflare_vps_live_test.go<br>test-env/fixtures/mail-cloudflare-vps-forward-live/remote.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/prepare.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/dns.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/dns.test.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/destination-cleanup.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/destination-cleanup.test.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/verification-probe.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/verification-meta.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/verification-meta-test.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/verification-await.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/native-signal.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/native-signal.test.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/quick-tunnel.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/quick-tunnel.test.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/remote-tunnel.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/phase-diagnostic.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/phase-diagnostic.test.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/dns-readiness.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/dns-readiness.test.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/send-public.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/send-public-test.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/send-direct.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/send-direct-test.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/send-resend.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/send-resend-test.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/verify-public.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/verify-public-test.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/verification-auth.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/verification-auth-test.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/wait-user.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/wait-user.test.mjs<br>modules/mail/service/ingress_switch_normal_test.go |
| `MAILMOD-T-010` | e2e | `MAILMOD-R-041`、`MAILMOD-R-048`、`MAILMOD-R-052`、`MAILMOD-R-057`、`MAILMOD-R-058` | test-env/scripts/mail-cloudflare-runtime-e2e.mjs<br>test-env/fixtures/mail-cloudflare-runtime/fixture.mjs<br>modules/mail/ingress/cloudflare_smtp_live_test.go<br>modules/mail/service/ingress_worker_native_test.go<br>modules/mail/service/ingress_worker_tunnel_test.go<br>modules/mail/service/ingress_worker_tunnel_unit_test.go<br>test-env/fixtures/mail-cloudflare-native/worker-proxy.mjs<br>test-env/fixtures/mail-cloudflare-native/worker-proxy.test.mjs<br>test-env/fixtures/mail-cloudflare-native/socks-fetch.mjs<br>test-env/scripts/mail-cloudflare-native-e2e.mjs<br>test-env/scripts/mail-cloudflare-rcpt-check.py<br>test-env/scripts/mail-cloudflare-rcpt-check_test.py<br>test-env/scripts/mail-cloudflare-smtp-e2e.mjs<br>test-env/scripts/mail-cloudflare-smtp-send.py<br>test-env/scripts/mail-cloudflare-smtp-send_test.py<br>test-env/scripts/mail-cloudflare-direct-smtp-send.py<br>test-env/scripts/mail-cloudflare-direct-smtp-send_test.py |
| `MAILMOD-T-011` | e2e | `MAILMOD-R-061` | modules/mail/store/ingress_schedule_test.go<br>test-env/scripts/server-mail-store-runtime-e2e.py |
| `MAILMOD-T-012` | e2e | `MAILMOD-R-033`、`MAILMOD-R-052`、`MAILMOD-R-058`、`MAILMOD-R-041`、`MAILMOD-R-054`、`MAILMOD-R-048`、`MAILMOD-R-040`、`MAILMOD-R-036`、`MAILMOD-R-062`、`MAILMOD-R-066` | modules/mail/store/migration_fixture_test.go<br>modules/mail/store/ingress_routes_test.go<br>modules/mail/store/forward_destinations_test.go<br>modules/mail/store/forward_rules_test.go<br>modules/mail/ingress/forward_destination_postgres_test.go<br>modules/mail/ingress/forward_sync_postgres_test.go<br>modules/mail/store/ingress_route_sync_test.go<br>modules/mail/service/reconcile_postgres_test.go<br>test-env/scripts/server-mail-store-runtime-e2e.py<br>modules/mail/store/cloudflare_rules_test.go<br>modules/mail/ingress/cloudflare_sync_postgres_test.go<br>modules/mail/store/ingress_reservations_test.go<br>modules/mail/ingress/reservation_test.go |
| `MAILMOD-T-013` | e2e | `MAILMOD-R-040` | modules/mail/ingress/cloudflare_live_test.go<br>test-env/scripts/mail-cloudflare-rules-e2e.mjs |
| `MAILMOD-T-014` | e2e | `MAILMOD-R-015`、`MAILMOD-R-014` | modules/user_portal/portal/mail_test.go<br>test-env/playwright/mail-management-ui.test.mjs<br>modules/mail/service/addresses_test.go<br>modules/mail/identity/addresses_test.go<br>modules/mail/store/address_audit_test.go<br>test-env/scripts/server-mail-store-runtime-e2e.py<br>modules/user_portal/portal/mail_management_live_test.go<br>test-env/scripts/server-mail-directory-schema-e2e.sh<br>test-env/scripts/test_mail_runtime_runners.py |
| `MAILMOD-T-015` | e2e | `MAILMOD-R-068` | internal/directorymail/preparation_test.go<br>internal/directorymail/transfer_record_test.go<br>modules/mail/identity/transfer_record_test.go<br>modules/mail/store/transfer_record_test.go<br>modules/mail/store/address_transfer_test.go<br>modules/mail/store/address_transfer_receiving_test.go<br>modules/mail/dms/intake_transfer_live_test.go<br>modules/mail/dms/native_generation_test.go<br>modules/mail/dms/native_postfix_version_test.go<br>modules/mail/dms/native_queue_test.go<br>modules/mail/sourceproof/native_receiving_test.go<br>test-env/scripts/server-mail-dms-runtime-e2e.py<br>modules/mail/sourceproof/native_receiving_direct_test.go<br>modules/mail/store/address_transfer_direct_postgres_test.go |
| `MAILMOD-T-016` | e2e | `MAILMOD-R-017`、`MAILMOD-R-033` | modules/mail/dms/live_test.go<br>modules/mail/dms/startup_test.go<br>test-env/scripts/server-mail-dms-runtime-e2e.py |
| `MAILMOD-T-017` | e2e | `MAILMOD-R-069`、`MAILMOD-R-038`、`MAILMOD-R-047` | modules/mail/smtpconfig/config_test.go<br>modules/mail/outbound/commit_test.go<br>modules/mail/outbound/default_test.go<br>cmd/anasd/mail_outbound_test.go<br>cmd/anasd/mail_outbound_admin_socket_linux_test.go<br>modules/mail/service/setup_outbound_socket_live_linux_test.go<br>test-env/fixtures/mail-outbound-admin/run.py<br>internal/api/httpapi/service_mail_outbound_test.go<br>internal/runner/mail_outbound_snapshot_test.go<br>modules/mail/dms/outbound_test.go<br>modules/mail/dms/outbound_live_test.go<br>modules/mail/dms/outbound_queue_test.go<br>modules/mail/service/setup_outbound_queue_test.go<br>modules/mail/service/setup_outbound_apply_test.go<br>test-env/fixtures/mail-vps-native/run.py<br>modules/mail/store/setup_test.go<br>modules/mail/service/setup_test.go<br>test-env/playwright/mail-setup-ui.test.mjs<br>test-env/scripts/server-mail-dms-runtime-e2e.py |
| `MAILMOD-T-018` | e2e | `MAILMOD-R-071` | modules/mail/service/ui_test.go<br>test-env/playwright/mail-home-ui.test.mjs |
| `MAILMOD-T-019` | e2e | `MAILMOD-R-070`、`MAILMOD-R-071` | modules/mail/dms/outbound_status_test.go<br>modules/mail/dms/outbound_queue_test.go<br>modules/mail/service/setup_outbound_queue_test.go<br>modules/mail/dms/live_test.go<br>test-env/scripts/server-mail-dms-runtime-e2e.py<br>test-env/playwright/mail-setup-ui.test.mjs |
| `MAILMOD-T-020` | e2e | `MAILMOD-R-073` | modules/mail/store/setup_test.go<br>modules/mail/service/setup_test.go<br>test-env/playwright/mail-setup-ui.test.mjs<br>internal/api/httpapi/service_mail_direct_publication_test.go<br>internal/runner/mail_direct_publication_test.go<br>internal/runner/mail_direct_snapshot_test.go<br>modules/mail/dms/native_direct_test.go<br>modules/mail/hook/native_direct_test.go<br>modules/mail/service/setup_direct_test.go<br>modules/mail/service/setup_direct_ui_test.mjs<br>modules/mail/sourceproof/direct_test.go<br>modules/mail/store/setup_direct_postgres_test.go<br>modules/mail/store/setup_direct_test.go<br>modules/mail/dms/native_direct_services_test.go<br>modules/mail/dms/native_listener_unix_test.go<br>modules/mail/dms/native_milter_daemon_test.go<br>modules/mail/dms/native_rspamd_noreply_test.go<br>modules/mail/dms/native_service_parameter_test.go |
| `MAILMOD-T-021` | e2e | `MAILMOD-R-073`、`MAILMOD-R-057`、`MAILMOD-R-058` | modules/mail/dms/intake_live_test.go<br>test-env/scripts/server-mail-dms-runtime-e2e.py<br>test-env/scripts/server-mail-roundcube-runtime-e2e.py<br>modules/mail/dms/native_direct_test.go<br>modules/mail/hook/native_direct_test.go<br>modules/mail/service/setup_direct_test.go<br>modules/mail/dms/native_direct_services_test.go<br>modules/mail/dms/native_listener_unix_test.go<br>modules/mail/dms/native_milter_daemon_test.go<br>modules/mail/dms/native_rspamd_noreply_test.go<br>modules/mail/dms/native_service_parameter_test.go |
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
| `MAILMOD-T-037` | e2e | `MAILMOD-R-070`、`MAILMOD-R-073`、`MAILMOD-R-076`、`MAILMOD-R-050` | modules/mail/service/setup_dns_test.go<br>modules/mail/service/setup_outbound_dns_test.go<br>modules/mail/service/setup_vps_smtp_probe_test.go<br>modules/mail/service/setup_outbound_smtp_probe_test.go<br>modules/mail/service/setup_dns_live_linux_test.go<br>test-env/playwright/mail-setup-ui.test.mjs<br>modules/mail/dms/native_direct_test.go<br>modules/mail/service/setup_direct_test.go<br>modules/mail/service/setup_direct_ui_test.mjs<br>modules/mail/sourceproof/direct_test.go<br>modules/mail/store/setup_direct_postgres_test.go<br>modules/mail/store/setup_direct_test.go<br>modules/mail/dms/native_direct_services_test.go<br>modules/mail/dms/native_listener_unix_test.go<br>modules/mail/dms/native_milter_daemon_test.go<br>modules/mail/dms/native_rspamd_noreply_test.go<br>modules/mail/dms/native_service_parameter_test.go<br>modules/mail/service/setup_smtp_probe_reasons_test.go |
| `MAILMOD-T-038` | e2e | `MAILMOD-R-075` | modules/mail/store/setup_test.go<br>test-env/playwright/mail-setup-ui.test.mjs |
| `MAILMOD-T-039` | e2e | `MAILMOD-R-056`、`MAILMOD-R-057`、`MAILMOD-R-059` | modules/mail/cloudrelay/notification_test.go<br>modules/mail/cloudrelay/notification_task_test.go<br>modules/mail/cloudflare/notification_v2_test.mjs<br>modules/mail/cloudrelay/notification_v2_test.go<br>modules/mail/sourceproof/notification_v2_test.go<br>modules/mail/store/setup_notification_postgres_test.go<br>modules/mail/store/setup_notification_test.go |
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
| `MAILMOD-T-062` | contract | `MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/cloudrelay/systemd_test.go<br>modules/mail/cloudrelay/systemd_credentials_linux_test.go<br>test-env/scripts/mail-relay-systemd-isolated.sh<br>test-env/scripts/mail-incus-systemd-isolated.sh |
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
| `MAILMOD-T-073` | contract | `MAILMOD-R-039`、`MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/service/setup_vps_install_test.go<br>test-env/playwright/mail-vps-install-ui.test.mjs<br>modules/mail/service/setup_install_fields_test.go<br>modules/mail/service/setup_vps_socket_live_linux_test.go<br>cmd/anasd/mail_vps_admin_socket_linux_test.go<br>test-env/scripts/mail-vps-access-crosshost.py |
| `MAILMOD-T-074` | contract | `MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/cloudflare/installer/relay_ssh_live_test.go<br>cmd/anasd/mail_vps_install_real_linux_test.go<br>test-env/scripts/mail-vps-access-crosshost.py |
| `MAILMOD-T-075` | contract | `MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/cloudrelay/bootstrap_publish_test.go<br>modules/mail/cloudrelay/bootstrap_libexec_test.go |
| `MAILMOD-T-076` | contract | `MAILMOD-R-072`、`MAILMOD-R-075` | modules/mail/cloudrelay/bootstrap_access_test.go<br>modules/mail/cloudrelay/bootstrap_account_test.go<br>modules/mail/cloudrelay/bootstrap_access_install_test.go<br>test-env/scripts/mail-bootstrap-access-isolated.sh<br>test-env/scripts/mail-vps-access-crosshost.py |
| `MAILMOD-T-077` | contract | `MAILMOD-R-056`、`MAILMOD-R-058` | modules/mail/ingress/notification_strict_test.go<br>modules/mail/store/ingress_notify_strict_test.go |
| `MAILMOD-T-078` | e2e | `MAILMOD-R-056`、`MAILMOD-R-057`、`MAILMOD-R-058` | test-env/fixtures/mail-notification-live/main.go<br>test-env/fixtures/mail-notification-live/server.py<br>test-env/fixtures/mail-notification-live/fixture.mjs<br>test-env/fixtures/mail-notification-live/run.mjs |
| `MAILMOD-T-079` | e2e | `MAILMOD-R-041`、`MAILMOD-R-056`、`MAILMOD-R-057`、`MAILMOD-R-058` | test-env/fixtures/mail-notification-live/main.go<br>test-env/fixtures/mail-notification-live/server.py<br>test-env/fixtures/mail-vps-notification-live/remote.py<br>test-env/fixtures/mail-vps-notification-live/send.py<br>test-env/fixtures/mail-vps-notification-live/run.mjs |
| `MAILMOD-T-080` | e2e | `MAILMOD-R-041`、`MAILMOD-R-052`、`MAILMOD-R-056`、`MAILMOD-R-057`、`MAILMOD-R-058`、`MAILMOD-R-059`、`MAILMOD-R-062`、`MAILMOD-R-075` | modules/mail/service/ingress_direct_postgres_test.go<br>modules/mail/service/ingress_cutover_postgres_test.go<br>modules/mail/service/ingress_source_fixture_test.go<br>modules/mail/service/ingress_vps_native_test.go<br>modules/mail/service/ingress_vps_crosshost_test.go<br>modules/mail/service/ingress_cloudflare_vps_guard_test.go<br>modules/mail/service/ingress_cloudflare_vps_guard_contract_test.go<br>modules/mail/service/ingress_cloudflare_vps_guard_postgres_test.go<br>modules/mail/service/ingress_cloudflare_vps_guard_native_test.go<br>modules/mail/service/ingress_cloudflare_vps_public_test.go<br>modules/mail/service/ingress_native_test.go<br>modules/mail/service/ingress_worker_native_test.go<br>modules/mail/service/roundcube_native_test.go<br>test-env/scripts/server-mail-dms-runtime-e2e.py<br>test-env/scripts/server-mail-roundcube-runtime-e2e.py<br>test-env/fixtures/mail-vps-native/run.py<br>test-env/fixtures/mail-vps-crosshost/run.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/verification-await.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/remote.py<br>test-env/fixtures/mail-cloudflare-vps-forward-live/native-signal.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/native-signal.test.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/quick-tunnel.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/quick-tunnel.test.mjs<br>test-env/fixtures/mail-cloudflare-vps-forward-live/remote-tunnel.py<br>modules/mail/service/ingress_direct_explicit_fixture_test.go<br>test-env/fixtures/mail-native-history/owner_orchestration.py<br>test-env/fixtures/mail-native-history/owner_host.py |
| `MAILMOD-T-081` | contract | `MAILMOD-R-046`、`MAILMOD-R-072`、`MAILMOD-R-075` | cmd/anasd/mail_install_socket_test.go<br>internal/api/httpapi/mail_install_socket_test.go<br>internal/consoleconfig/mail_install_socket_test.go<br>modules/mail/service/setup_socket_test.go<br>modules/mail/hook/service_socket_test.go<br>cmd/anasd/mail_install_socket_container_linux_test.go<br>cmd/anasd/mail_install_daemon_linux_test.go<br>cmd/anasd/mail_worker_cloud_socket_test.go<br>modules/mail/cloudflare/installer/install_cloudflare_live_test.go<br>modules/mail/service/setup_socket_live_linux_test.go<br>modules/mail/service/setup_worker_cloud_live_test.go<br>test-env/playwright/mail-worker-admin-cloud.mjs<br>cmd/anasd/mail_vps_admin_socket_linux_test.go<br>cmd/anasd/mail_outbound_admin_socket_linux_test.go<br>modules/mail/service/setup_outbound_socket_live_linux_test.go<br>test-env/fixtures/mail-outbound-admin/run.py<br>modules/mail/service/setup_vps_socket_live_linux_test.go<br>test-env/scripts/mail-vps-access-crosshost.py |
| `MAILMOD-T-082` | e2e | `MAILMOD-R-043` | modules/mail/service/roundcube_native_test.go<br>test-env/scripts/server-mail-dms-runtime-e2e.py<br>test-env/scripts/server-mail-roundcube-runtime-e2e.py<br>test-env/fixtures/mail-vps-native/run.py |
| `MAILMOD-T-083` | e2e | `MAILMOD-R-035` | internal/runner/runner.go<br>internal/runner/backup_txn.go<br>internal/runner/backup_stop_confirmation_test.go<br>internal/runner/backup_stop_native_linux_test.go<br>test-env/fixtures/mail-vps-native/backup_stop.py<br>internal/runner/snapshot_images_test.go |
| `MAILMOD-T-084` | e2e | `MAILMOD-R-003`、`MAILMOD-R-004`、`MAILMOD-R-007`、`MAILMOD-R-014`、`MAILMOD-R-016`、`MAILMOD-R-033`、`MAILMOD-R-068` | modules/user_portal/portal/mail_management_default_live_test.go<br>test-env/scripts/server-mail-directory-schema-e2e.sh<br>test-env/scripts/server-mail-bootstrap-runtime-e2e.py<br>test-env/scripts/test_mail_runtime_runners.py |
| `MAILMOD-T-085` | e2e | `MAILMOD-R-035` | test-env/scripts/server-mail-backup-stop-faults-e2e.py |
| `MAILMOD-T-086` | e2e | `MAILMOD-R-036` | test-env/scripts/server-mail-restore-faults-e2e.py<br>test-env/scripts/server-mail-restore-replay-e2e.py |
| `MAILMOD-T-087` | e2e | `MAILMOD-R-037` | test-env/playwright/mail-restore-replay.mjs<br>test-env/scripts/server-mail-restore-replay-e2e.py |
| `MAILMOD-T-088` | e2e | `MAILMOD-R-024`、`MAILMOD-R-025`、`MAILMOD-R-032` | test-env/playwright/mail-formal-sso.mjs |
| `MAILMOD-T-089` | e2e | `MAILMOD-R-003`、`MAILMOD-R-005`、`MAILMOD-R-006`、`MAILMOD-R-014`、`MAILMOD-R-015`、`MAILMOD-R-017` | test-env/playwright/mail-formal-sso.mjs<br>test-env/playwright/mail-home-ui.test.mjs |
| `MAILMOD-T-090` | e2e | `MAILMOD-R-011`、`MAILMOD-R-012`、`MAILMOD-R-013`、`MAILMOD-R-016`、`MAILMOD-R-023`、`MAILMOD-R-025` | test-env/scripts/server-mail-native-authorization-e2e.py<br>test-env/scripts/server-mail-sender-policy-e2e.py<br>test-env/scripts/server-mail-directory-revocation-e2e.py<br>test-env/playwright/mail-owned-additional-create.mjs |
| `MAILMOD-T-091` | e2e | `MAILMOD-R-002`、`MAILMOD-R-003`、`MAILMOD-R-004`、`MAILMOD-R-005`、`MAILMOD-R-006`、`MAILMOD-R-007`、`MAILMOD-R-014`、`MAILMOD-R-016`、`MAILMOD-R-017`、`MAILMOD-R-033`、`MAILMOD-R-067` | test-env/playwright/mail-address-acceptance.mjs<br>test-env/playwright/mail-portal-address-conflict.mjs<br>test-env/playwright/mail-recycled-identity.mjs<br>test-env/scripts/server-mail-address-e2e.py<br>test-env/scripts/server-mail-address-history-e2e.py<br>test-env/scripts/server-mail-address-recovery-e2e.py<br>test-env/scripts/server-mail-recycled-identity-e2e.py |
| `MAILMOD-T-092` | e2e | `MAILMOD-R-019`、`MAILMOD-R-020`、`MAILMOD-R-022`、`MAILMOD-R-026` | test-env/playwright/mail-formal-sso.mjs<br>test-env/scripts/server-mail-directory-evolution-e2e.py<br>test-env/scripts/server-mail-company-group-routing-e2e.py |
| `MAILMOD-T-093` | e2e | `MAILMOD-R-026`、`MAILMOD-R-027` | test-env/scripts/server-mail-journal-recovery-e2e.py |
| `MAILMOD-T-094` | e2e | `MAILMOD-R-018`、`MAILMOD-R-028` | test-env/playwright/mail-temp-attachment.mjs<br>test-env/scripts/server-mail-runtime-audit-e2e.py<br>test-env/scripts/server-mail-temp-attachment-e2e.py |
| `MAILMOD-T-095` | e2e | `MAILMOD-R-071` | test-env/playwright/mail-formal-sso.mjs |
| `MAILMOD-T-096` | e2e | `MAILMOD-R-047` | test-env/scripts/server-mail-outbound-queue-e2e.py<br>test-env/scripts/server-mail-outbound-delivery-observe-e2e.py |
| `MAILMOD-T-097` | e2e | `MAILMOD-R-038`、`MAILMOD-R-063`、`MAILMOD-R-064`、`MAILMOD-R-065`、`MAILMOD-R-066`、`MAILMOD-R-076` | test-env/playwright/mail-setup-options.mjs |
| `MAILMOD-T-098` | e2e | `MAILMOD-R-038`、`MAILMOD-R-046`、`MAILMOD-R-064`、`MAILMOD-R-069` | test-env/scripts/server-mail-outbound-core-e2e.py |
| `MAILMOD-T-099` | e2e | `MAILMOD-R-046`、`MAILMOD-R-064` | test-env/scripts/server-mail-setup-host-e2e.py<br>test-env/playwright/mail-setup-secret-submit.mjs |
| `MAILMOD-T-100` | e2e | `MAILMOD-R-048`、`MAILMOD-R-054`、`MAILMOD-R-058`、`MAILMOD-R-061`、`MAILMOD-R-062` | test-env/scripts/server-mail-source-restore-e2e.py<br>test-env/scripts/mail-core-config-fixture.py<br>test-env/scripts/server-mail-source-cold-e2e.py<br>test-env/playwright/mail-source-status-observe.mjs<br>test-env/playwright/mail-source-status-r061-observe.mjs<br>test-env/playwright/mail-source-status-r061-admin-capture.mjs |
| `MAILMOD-T-101` | e2e | `MAILMOD-R-069` | test-env/scripts/server-mail-direct-mx-e2e.py |
| `MAILMOD-T-102` | e2e | `MAILMOD-R-054`、`MAILMOD-R-061` | modules/mail/ingress/source_retry_test.go<br>modules/mail/store/ingress_retry_test.go<br>modules/mail/store/ingress_retry_process_test.go<br>modules/mail/store/ingress_retry_upgrade_test.go<br>modules/mail/service/ingress_retry_status_test.go<br>test-env/playwright/mail-setup-ui.test.mjs |
| `MAILMOD-T-103` | unit | `MAILMOD-R-038`、`MAILMOD-R-046`、`MAILMOD-R-064` | modules/mail/smtpconfig/public_validation_test.go<br>modules/mail/ingress/public_validation_test.go<br>modules/mail/hook/public_validation_test.go |
| `MAILMOD-T-104` | unit | `MAILMOD-R-038`、`MAILMOD-R-047` | modules/mail/dms/outbound_recreate_test.go |
| `MAILMOD-T-105` | e2e | `MAILMOD-R-046` | test-env/scripts/server-mail-secret-observation-e2e.py<br>test-env/scripts/server-mail-secret-observation-peer.py |
| `MAILMOD-T-106` | e2e | `MAILMOD-R-054` | modules/mail/store/ingress_observation_test.go<br>modules/mail/ingress/source_failure_test.go<br>modules/mail/service/ingress_history_test.go<br>modules/mail/cloudrelay/source_retirement_test.go<br>modules/mail/cloudflare/worker.test.mjs<br>test-env/playwright/mail-source-history-ui.test.mjs |
| `MAILMOD-T-109` | unit | `MAILMOD-R-048`、`MAILMOD-R-058`、`MAILMOD-R-062` | modules/mail/service/bootstrap_storage_linux_test.go |
| `MAILMOD-T-108` | e2e | `MAILMOD-R-054` | test-env/scripts/server-mail-source-history-e2e.py<br>test-env/scripts/server-mail-source-history-cold-e2e.py<br>test-env/playwright/mail-source-history-admin-capture.mjs<br>test-env/playwright/mail-source-history-actual-observe.mjs |
| `MAILMOD-T-107` | e2e | `MAILMOD-R-045` | modules/mail/dms/outbound_observation_parse_test.go<br>modules/mail/dms/outbound_observation_test.go<br>modules/mail/store/outbound_observation_test.go<br>modules/mail/service/outbound_observation_test.go<br>modules/mail/service/setup_outbound_results_test.go<br>test-env/playwright/mail-outbound-results-ui.test.mjs<br>modules/mail/store/ingress_observation_test.go |
| `MAILMOD-T-111` | unit | `MAILMOD-R-065`、`MAILMOD-R-070` | internal/runner/mail_verification_binding_test.go<br>internal/runner/mail_verification_snapshot_test.go<br>internal/runner/mail_verification_docker_test.go<br>internal/runner/mail_verification_lock_test.go<br>internal/consoleconfig/mail_verification_test.go<br>internal/api/httpapi/service_mail_verification_test.go<br>internal/api/httpapi/openapi_test.go<br>cmd/anasd/mail_verification_test.go |
| `MAILMOD-T-112` | contract | `MAILMOD-R-065`、`MAILMOD-R-070` | modules/mail/store/setup_verification_test.go<br>modules/mail/service/setup_verification_host_test.go<br>modules/mail/service/setup_verification_ledger_test.go |
| `MAILMOD-T-113` | contract | `MAILMOD-R-065`、`MAILMOD-R-070` | modules/mail/store/setup_verification_checks_test.go<br>modules/mail/ingress/verification_checks_test.go<br>modules/mail/service/setup_verification_checks_test.go<br>modules/mail/store/setup_verification_live_epoch_test.go<br>modules/mail/service/setup_checks_page_test.go<br>test-env/playwright/mail-verification-checks-ui.test.mjs |
| `MAILMOD-T-115` | contract | `MAILMOD-R-065`、`MAILMOD-R-070` | modules/mail/service/setup_verification_canary_smtp_test.go<br>modules/mail/service/setup_verification_canary_test.go<br>modules/mail/store/setup_verification_canary_test.go<br>modules/mail/service/setup_verification_canary_integration_test.go<br>modules/mail/store/setup_verification_canary_integration_test.go<br>modules/mail/service/outbound_delivery_test.go<br>test-env/playwright/mail-verification-canary-ui.test.mjs<br>modules/mail/store/setup_receiver_postgres_test.go<br>modules/mail/service/setup_receiver_test.go<br>modules/mail/store/setup_receiver_test.go<br>modules/mail/store/setup_notification_postgres_test.go |
| `MAILMOD-T-117` | contract | `MAILMOD-R-054` | modules/mail/dms/intake_pending_fixture_test.go<br>modules/mail/dms/intake_pending_chain_test.go<br>modules/mail/dms/intake_pending_test.go<br>modules/mail/ingress/native_pending_test.go<br>modules/mail/dms/intake_test.go<br>modules/mail/dms/client_test.go<br>modules/mail/ingress/source_failure_test.go |
| `MAILMOD-T-110` | e2e | `MAILMOD-R-045` | test-env/scripts/server-mail-outbound-results-e2e.py<br>test-env/scripts/mail-outbound-results-core-primitives.py<br>test-env/scripts/mail-outbound-results-oracle.py<br>test-env/scripts/server-mail-outbound-results-peer.py<br>test-env/playwright/mail-outbound-results-admin-capture.mjs<br>test-env/playwright/mail-outbound-results-actual-observe.mjs<br>test-env/scripts/mail-outbound-results-browser-handoff.py |
| `MAILMOD-T-116` | contract | `MAILMOD-R-068` | internal/api/httpapi/openapi_test.go<br>internal/api/httpapi/service_mail_transfer_test.go<br>internal/consoleconfig/mail_transfer_test.go<br>internal/directorymail/management_transfer_test.go<br>internal/serviceauth/mail_transfer_ticket_test.go<br>modules/mail/ingress/address_transfer_observation_test.go<br>modules/mail/service/address_transfer_test.go<br>modules/mail/service/address_transfer_receiving_test.go<br>modules/mail/service/address_transfer_review_test.go<br>modules/mail/store/address_transfer_claim_postgres_test.go<br>modules/mail/store/address_transfer_operation_test.go<br>modules/mail/store/address_transfer_receiving_test.go<br>modules/user_portal/portal/mail_transfer_authority_test.go<br>modules/user_portal/portal/mail_transfer_review_test.go<br>modules/user_portal/portal/mail_transfer_test.go<br>test-env/playwright/mail-address-transfer-ui.test.mjs<br>modules/mail/sourceproof/native_receiving_direct_test.go<br>modules/mail/service/address_transfer_direct_receiving_test.go<br>modules/mail/store/address_transfer_direct_receiving_test.go<br>modules/mail/store/address_transfer_direct_postgres_test.go |
| `MAILMOD-T-114` | contract | `MAILMOD-R-074` | modules/mail/dms/outbound_delivery_test.go<br>modules/mail/store/outbound_delivery_test.go<br>modules/mail/service/outbound_delivery_test.go<br>test-env/playwright/mail-outbound-delivery-ui.test.mjs |
| `MAILMOD-T-118` | e2e | `MAILMOD-R-074` | test-env/playwright/mail-outbound-delivery-actual-observe.mjs<br>test-env/playwright/mail-outbound-delivery-role-capture.mjs<br>test-env/scripts/mail-delivery-core-primitives.py<br>test-env/scripts/mail-delivery-native-read-primitives.py<br>test-env/scripts/mail-outbound-browser-tools.py<br>test-env/scripts/mail-outbound-delivery-browser-handoff.py<br>test-env/scripts/mail-outbound-delivery-oracle.py<br>test-env/scripts/server-mail-outbound-delivery-e2e.py<br>test-env/scripts/server-mail-outbound-delivery-peer.py |
| `MAILMOD-T-119` | contract | `MAILMOD-R-065`、`MAILMOD-R-070` | internal/api/httpapi/service_mail_publication_test.go<br>internal/runner/mail_publication_binding_test.go<br>internal/runner/mail_verification_public_ingress_drift_test.go<br>cmd/anasd/mail_publication_test.go<br>modules/mail/cloudflare/worker-origin.test.mjs<br>modules/mail/cloudrelay/source_origin_test.go<br>modules/mail/ingress/activation_bounds_test.go<br>modules/mail/ingress/activation_steps_test.go<br>modules/mail/ingress/public_dns_expiry_test.go<br>modules/mail/ingress/public_dns_test.go<br>modules/mail/ingress/public_observation_test.go<br>modules/mail/ingress/public_provider_subdomain_mx_test.go<br>modules/mail/ingress/public_worker_metadata_test.go<br>modules/mail/ingress/source_origin_test.go<br>modules/mail/service/ingress_event_publication_test.go<br>modules/mail/service/setup_ingress_pages_integration_test.go<br>modules/mail/service/setup_publication_host_test.go<br>modules/mail/service/setup_verification_inbound_cancel_budget_test.go<br>modules/mail/service/setup_verification_inbound_test.go<br>modules/mail/service/setup_verification_public_smtp_test.go<br>modules/mail/sourceproof/origin_test.go<br>modules/mail/store/ingress_activation_clock_postgres_test.go<br>modules/mail/store/ingress_activation_clock_test.go<br>modules/mail/store/ingress_activation_postgres_test.go<br>modules/mail/store/ingress_activation_test.go<br>modules/mail/store/ingress_activation_view_test.go<br>modules/mail/store/ingress_forward_target_order_postgres_test.go<br>modules/mail/store/ingress_forward_target_order_test.go<br>test-env/playwright/mail-verification-inbound-ui.test.mjs<br>modules/mail/store/setup_receiver_postgres_test.go<br>internal/api/httpapi/service_mail_direct_publication_test.go<br>internal/runner/mail_direct_publication_test.go<br>internal/runner/mail_direct_snapshot_test.go |
| `MAILMOD-T-120` | contract | `MAILMOD-R-062` | modules/mail/service/ingress_switch_http_test.go<br>modules/mail/service/ingress_switch_readback_test.go<br>modules/mail/service/ingress_switch_runtime_test.go<br>modules/mail/service/setup_ingress_pages_integration_test.go<br>modules/mail/store/ingress_switch_contract_test.go<br>modules/mail/store/ingress_switch_existing_test.go<br>modules/mail/store/ingress_switch_locks_test.go<br>modules/mail/store/ingress_switch_observation_test.go<br>test-env/playwright/mail-ingress-switch-ui.test.mjs<br>modules/mail/service/ingress_switch_normal_test.go<br>modules/mail/store/ingress_switch_postgres_test.go |
| `MAILMOD-T-122` | e2e | `MAILMOD-R-065`、`MAILMOD-R-070` | test-env/playwright/mail-verification-checks-actual-observe.mjs<br>test-env/scripts/mail-outbound-browser-tools.py<br>test-env/scripts/mail-verification-checks-browser-handoff.py<br>test-env/scripts/mail-verification-checks-core-adapter.py<br>test-env/scripts/server-mail-verification-checks-e2e.py<br>test-env/scripts/server-mail-verification-checks-owner.py<br>test-env/fixtures/mail-verification-checks/close_runtime.py<br>test-env/playwright/mail-verification-checks-capture-contract.test.mjs<br>test-env/playwright/mail-verification-checks-observer-contract.test.mjs<br>test-env/scripts/mail-verification-checks-owner-contract-test.py<br>test-env/scripts/mail-verification-checks-runner-contract-test.py<br>test-env/scripts/mail-verification-checks-prestop-contract-test.py<br>test-env/scripts/mail-verification-checks-timestamp-contract-test.py |
| `MAILMOD-T-124` | e2e | `MAILMOD-R-065`、`MAILMOD-R-070`、`MAILMOD-R-077` | test-env/scripts/mail-acceptance/guest/source_enable.py<br>test-env/scripts/mail-acceptance/groups.py |
| `MAILMOD-T-125` | unit | `MAILMOD-R-077` | modules/mail/dms/native_switch_test.go |
| `MAILMOD-T-126` | unit | `MAILMOD-R-065` | modules/mail/cloudflare/installer/public_ingress_handoff_test.go |
| `MAILMOD-T-127` | e2e | `MAILMOD-R-062` | test-env/scripts/mail-acceptance/guest/source_switch.py<br>test-env/scripts/mail-acceptance/guest/source_enable.py<br>test-env/scripts/mail-acceptance/groups.py |
| `MAILMOD-T-128` | e2e | `MAILMOD-R-062` | test-env/scripts/mail-acceptance/guest/source_switch_faults.py<br>test-env/scripts/mail-acceptance/guest/source_switch.py<br>test-env/scripts/mail-acceptance/guest/source_enable.py<br>test-env/scripts/mail-acceptance/groups.py |
| `MAILMOD-T-129` | e2e | `MAILMOD-R-039`、`MAILMOD-R-040`、`MAILMOD-R-041`、`MAILMOD-R-057`、`MAILMOD-R-059`、`MAILMOD-R-060` | test-env/scripts/mail-acceptance/guest/cloud_intake.py<br>test-env/scripts/mail-acceptance/guest/source_switch.py<br>test-env/scripts/mail-acceptance/guest/source_enable.py<br>test-env/scripts/mail-acceptance/groups.py |
| `MAILMOD-T-130` | e2e | `MAILMOD-R-039`、`MAILMOD-R-041`、`MAILMOD-R-057`、`MAILMOD-R-059`、`MAILMOD-R-060`、`MAILMOD-R-075` | test-env/scripts/mail-acceptance/guest/vps_intake.py<br>test-env/scripts/mail-acceptance/guest/cloud_intake.py<br>test-env/scripts/mail-acceptance/guest/source_enable.py<br>test-env/scripts/mail-acceptance/groups.py |
| `MAILMOD-T-131` | e2e | `MAILMOD-R-056`、`MAILMOD-R-057`、`MAILMOD-R-059` | test-env/scripts/mail-acceptance/groups.py<br>test-env/scripts/mail-acceptance/guest/notification.py<br>test-env/scripts/mail-acceptance/guest/notification_checks.py<br>test-env/scripts/mail-acceptance/guest/source_enable.py<br>test-env/scripts/mail-acceptance/guest/cloud_intake.py<br>test-env/scripts/mail-acceptance/guest/vps_intake.py<br>test-env/scripts/mail-acceptance/prepare.py |
| `MAILMOD-T-132` | e2e | `MAILMOD-R-056`、`MAILMOD-R-057`、`MAILMOD-R-059` | test-env/scripts/mail-acceptance/groups.py<br>test-env/scripts/mail-acceptance/guest/notification.py<br>test-env/scripts/mail-acceptance/guest/notification_checks.py<br>test-env/scripts/mail-acceptance/guest/source_enable.py<br>test-env/scripts/mail-acceptance/guest/cloud_intake.py<br>test-env/scripts/mail-acceptance/guest/vps_intake.py<br>test-env/scripts/mail-acceptance/prepare.py |
| `MAILMOD-T-133` | e2e | `MAILMOD-R-050` | modules/mail/service/setup_vps_observation_test.go |

## `MAILMOD-T-001` 真实门户登录、IAM 会话自动复用与 Roundcube 交接

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-001`、`MAILMOD-R-008`
- 需求复核摘要：`sha256:1c1b185b19946c3aea699623c494a2ffea2119be5f43678757680d012e014b99`
- 实现复核摘要：`sha256:a3a14bea0039d9ac9b9cc6b63f2ab99245f1479b062c1081a600bd3a046c6307`
- Fixture：正式 ANAS lock/render/apply 的独立邮件工作区，固定 Go/DMS/Roundcube 和实际 AD；使用 LLNG，不使用 PoC 身份服务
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
- 私有输入从正式服务绑定导出 CA/叶证书及四个 origin，provider 为 llng；已确认至少一个本人邮箱投影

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
- 实现复核摘要：`sha256:397f589698a3d1f29e6637f1be645717077941c7a9f9160ce87bdba60c8733bb`
- Fixture：正式 ANAS lock/render/apply 的独立邮件工作区，固定 Go/DMS/Roundcube 和实际 AD；使用 LLNG，不使用 PoC 身份服务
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
- 私有输入从正式服务绑定导出 CA/叶证书及四个 origin，provider 为 llng；已确认至少一个本人邮箱投影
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
- 实现复核摘要：`sha256:a0fc8975a0790ad4f215321b4551bc0b03e37cacfa95620d13d10dd4648960f3`
- Fixture：正式 ANAS lock/render/apply 的独立邮件工作区，固定 Go/DMS/Roundcube 和实际 AD；使用 LLNG，不使用 PoC 身份服务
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
- 私有输入从正式服务绑定导出 CA/叶证书及四个 origin，provider 为 llng；已确认至少一个本人邮箱投影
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
- 实现复核摘要：`sha256:8047a697399b36218cd3849f0ea53ff817ac57d014044188ce059809ee626f69`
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
- 私有输入从正式服务绑定导出 CA/叶证书及四个 origin，provider 为 llng；已确认至少一个本人邮箱投影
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

## `MAILMOD-T-005` 真实管理员配置草稿、分步导航与分层只读核验子集

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-039`、`MAILMOD-R-063`、`MAILMOD-R-064`、`MAILMOD-R-065`、`MAILMOD-R-066`、`MAILMOD-R-054`、`MAILMOD-R-070`、`MAILMOD-R-076`
- 需求复核摘要：`sha256:99f85f4c9cc296dcfbee14a299c48944a93c2f60cb9ba7dab5d037459d1d1523`
- 实现复核摘要：`sha256:b269f32bd5421bacc93484424cca044fe5f2e2b14583bd78c9dcb6c64b5c7e62`
- Fixture：正式隔离Core/IAM/AD/Go/PostgreSQL/DMS/Roundcube；六步向导、实际草稿与分层只读核验子集，完整云部署、配置绑定端到端验证和最终启用另按配套计划验收
- 目标能力：`browser`、`ssh`、`oidc`、`ldaps`、`private-docker`、`https`
- Oracle 来源：`ui`、`network`、`api`、`database`
- 有效性证明：`counterexample`
- 有效性证据：初始受控浏览器的保存/冲突提示索引错误导致 22/24 失败，修复后通过；真实目录/数据库结果记录于计划 §4.31；2026-11-14续轮增加实际只读核验与六步导航，原hidden/#enable/凭据生命周期夹具首轮失败保留；完整激活仍无生产端到端证明，详见§4.229。
- 超时：`6m`
- 敏感数据：只填合成域、来源与 Secret 引用；不提交真实密钥；输入和结果均留私有证据目录

前置条件：

- 沿用 MAILMOD-T-001 的正式私有输入、证书核验和隔离 SSH 转发
- 当前制品包含 v16，输入人员是真实钉住管理员组成员
- 使用 --setup，按真实步骤导航；仅保存合成来源和Secret引用，核验执行只读DNS/运行观察，不发送测试邮件或修改云资源

执行步骤：

- 通过真实 IAM 登录门户并从实际卡片进入 Go
- 从管理员入口打开中文六步Tutorial，逐步选择方案并设置显式限额，保存后在最后一步执行已保存修订的只读核验
- 重新进入读取实际PG草稿；核验来源/依赖/DNS/权限与端到端未验证分层；编辑、重新读取、部署或403/409使旧核验结果失效；直接PUT旧版本及未知密码字段，受控HTTP验证重复字段及观察后管理员/会话变化
- 返回邮箱并完成既有 Roundcube 交接
- 补充八语言、手机暗色布局和HTTP撤权/角色移除检查；实际PG并发版本及撤销后的拒绝与受控HTTP反例分别记录，不把观察成功当最终启用

可观察断言：

- 真实管理员入口、PG 修订增加及重入草稿一致；密钥只接受引用且浏览器无持久存储
- 服务端拒绝陈旧版本、未知秘密字段、非管理员、写前角色撤销与无效会话
- 草稿保存已提交但响应丢失时显示未确认并禁止继续保存或基于旧草稿安装；重新读取成功后恢复操作
- 保存进行中修改草稿时保留页面未保存输入，明确提示旧版本已保存并要求重新读取后再操作
- 已确认的直接收件、Worker/R2、Cloudflare转发至VPS、VPS直接收件四种显式选择；Resend/兼容 SMTP 与服务限制、日期、官方链接可见，SMTP2GO 不可选
- 保存不宣称云就绪；最后一步可实际核验但不存在无实现的启用入口，enabled/can_enable保持false；本用例只认草稿与只读观察子集，不代替完整云启用验收
- 运行状态分别显示云观测、本地待办/错误、通知配置及未知账号额度；读取失败或浏览器超时清空陈旧卡片并允许重试，不自动启用；只读 API 在观测后重验管理员角色
- 只读核验绑定修订与当前管理员，在网络观察后重新核验会话、角色和草稿；陈旧修订、角色撤销、会话撤销和歧义输入均不得返回旧通过状态
- 草稿完整、来源读取认证或历史投递计数不提升为当前配置端到端通过；公开readyz仅返回安全分层概要且保持503，healthz存活独立
- 来源公开绑定比对通知选择，DNS使用精确完整域名；向导状态聚合不能把未知枚举、DNS/依赖失败或部分通过误显示为全步通过
- 来源连接失败、限流、暂存压力、MX 或目标 IP 变化和规则冲突分别显示具体原因。当前失败时历史投递记录不能使入站就绪。

反例与故障路径：

- 旧版本覆盖、秘密字段被保存/回显、撤权后写入、误显示就绪或自动发信均失败
- 仅受控 API 的 UI 通过不能代替真实 IAM/PG 子集
- 只删旧禁用按钮断言、跳过隐藏向导步骤或强制可见性不能代替真实导航；任意观察成功导致整体已启用均失败

清理：

- 关闭隔离浏览器，外层正式夹具停止独立工作区并核对业务容器未变；删除临时输入，保留私有结果

执行入口：

```bash
node test-env/playwright/mail-formal-sso.mjs --setup
node test-env/playwright/mail-setup-ui.test.mjs
go test ./modules/mail/service ./modules/mail/store
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLSetupReceiverSchema40To41Readiness$'
```

有效性验证入口：

```bash
node test-env/playwright/mail-formal-sso.mjs --setup
```

## `MAILMOD-T-006` 原生 SMTP TLS 投递与失败队列子集

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-045`
- 需求复核摘要：`sha256:a7f03c86e714b636fa7511e863a2248f386eaf215c1ab62a3981a2e2fd03403c`
- 实现复核摘要：`sha256:53db63947a680f9ebc677ea5ada89ea5cdf4bba03b729b49e5532a1ca508b7e0`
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
- 实现复核摘要：`sha256:8f2f6f3ad25bfead288aaf0d506acbe91c29530d8ae53cb7b684a64979f4fffa`
- Fixture：固定 DMS 内的实际私有 TLS 接口、原生 Postfix/Dovecot，专用 daemon；云来源/IAM 仍是受控输入，不代替实际云端组合
- 目标能力：`ssh`、`private-docker`、`tls`、`smtp`
- Oracle 来源：`api`、`runtime`、`network`
- 有效性证明：`counterexample`
- 有效性证据：显式区分 queued/unknown/stored/processed，并以原生 mailbox readback、Sieve 丢弃无副本及配额失败构成反例；真实执行结果见配套计划 §4.33 配额夹具使用超过 1 MiB 且每行小于 998 字节的 CRLF 原文；必须同时观察原生队列配额拒绝、绑定该投递的 native-quota 持久结果、完整保留原文及无邮箱副本。SMTP 自动折行后的内容证明拒绝不能代替配额验收。
- 超时：`25m`
- 敏感数据：不使用真实云端/供应商密钥，不在输出中记录原文、Token 或 AUTH；证据保存在私有忽略目录

前置条件：

- 沿用 MAILMOD-T-006 的专用父目录/daemon/固定镜像及冻结 ELF 条件
- MAIL_DMS_NATIVE_INTAKE_QUOTA=1 只将本轮隔离 DMS 每箱降为 1 MiB，finance 正式已确认的 2 GiB 不变
- 仅合成邮件及固定测试过滤脚本，不能对业务 DMS 执行
- MAIL_DMS_NATIVE_PROOF_CRASH=1／MAIL_DMS_NATIVE_PROOF_ENOSPC=1／MAIL_DMS_NATIVE_FILTER_EDITS=1分别独立执行，不混用旧云端／发件模式；均由运行器创建新夹具
- ENOSPC模式只挂载专用64KiB证明tmpfs；过滤修改模式在真实Rspamd判定后注入确定性测试操作，不宣称是Rspamd自行生成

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
- 现有Go控制进程的私有证明监听接入真实过滤与LMTP；按完整私有副本、最终原生逐目标结果和实际GUID封存事实，旧头部回执不授权
- 在33个Go持久化／原生调用／响应边界实际SIGKILL，重启产品控制程序，四路实际Postfix UID LMTP重放；记录两连接容量拒绝，核对副本最多一份、完整内容及不确定时不报成功
- 专用64KiB证明文件系统实际ENOSPC，不产生完成，原文保持；释放后同一来源恢复且只入箱一次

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
- 产品Go证明链真实支持增加／修改／删除邮件头、正文替换并由Sieve按修改后内容处理；未支持操作在完成前临时拒绝
- 原生250结果已持久但completed发布中断时只修复回执；DATA后结果未知禁止再次发送，不猜测成功；开始前未发布intent的容量失败可恢复
- 原生GUID事实绑定可信历史收件地址与完整内容摘要；PG筛选不使用To/Cc，未知事实保持持久可见gap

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
- 覆盖需求：`MAILMOD-R-041`、`MAILMOD-R-052`、`MAILMOD-R-058`
- 需求复核摘要：`sha256:97999f45f029faf6d5f8ba952d0ac34e06276c60340e90cc1107c5075b0c34a7`
- 实现复核摘要：`sha256:da98118718439e6de66200940790c2384082e19d6b00b33193ae448773228da1`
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
- 目标不明确或序号超出绑定区间时不入队，不能与全局准入错误混淆。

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
- 实现复核摘要：`sha256:750978a8732171fe94f0a25746a6643adcc08c2c9243a972b09261b6c30a34a8`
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
- 在只读 CheckReady 阶段核对新来源不可达、容量/留存/通知不符及直接 VPS 不可达；普通 Synchronize 只维护已明确选择且已准入的旧入口，未经明确许可不撤旧、不准备或创建新入口。核验暖缓存不能代替来源独立回读，公开预检只读取受管且精确已知的旧规则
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
- 未经明确许可不撤下旧入口、不准备或创建新入口；已准入且仍被选择的旧入口允许正常维护，旧收件绑定保持。公开 CheckReady 只读预检不修改提供商规则，不能采纳漂移或未知 ID；仅协议与协调器组件子集，不代替正式逐地址切换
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
- 目标证据缺失时保留轮询检查点，后续有效邮件可跨页收取。进程重启不丢失原件，来源身份错误仍整页拒绝。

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
- 实现复核摘要：`sha256:e016c67f215de3674fd65a7bf26157084df9160923cd23ff6b7bee9822df49ff`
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
- 实现复核摘要：`sha256:7ebb473103d938c499f0f13f39852080e8b95a3e2e612579ab8e37d2b02c9824`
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
- 实现复核摘要：`sha256:ecebb109a8a2eb971fb2ae22e7e61749605ae4faf3c59775458b7ec0c9e9a7fa`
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
- 首次创建收到429后记录错误及下次重试时间，重试前先回读。重试写入后丢失响应，重启读回仍只确认原操作和同一条规则。

反例与故障路径：

- 旧备份、未知操作、未确认 DMS、云回执丢失、并发旧请求晚到和目录中途改变
- 模拟源不作为真实 Cloudflare、NAS 全量恢复或 R-068 地址移交通过
- 规则创建先被限流，随后写入成功但响应丢失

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
- 实现复核摘要：`sha256:374898927533939bdaefdfb96c77f2c679643c1fdc0b05ba73368f28b93b7e4b`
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
python3 test-env/scripts/test_mail_runtime_runners.py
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
- 实现复核摘要：`sha256:feeb1f21e21ae7a1dc02ef6a7b9b1f24643b8240726550e2c19d786f1c40b7b6`
- Fixture：目录模型、正式读取/投影、finance 专用 PG 和实际 DMS；目录授权及供应商事实受控，不代表完整管理员移交；覆盖 Cloudflare→VPS 未完成规则阻止移交，及剩余默认地址已确认转发规则的严格匹配；2026-10-30 管理入口改归邮件，本用例仍只验内部移交子集，不证明新增管理员页面已完成；共享withdrawal夹具保留原入口和业务断言；schema40 Union独立使用SQL37历史source经正常迁移建立legacy-unverified，再登记受控deployment facts，不作为新来源E activation。 另登记schema43 NativeDirect零来源受控PG契约：fresh anas_mail_model_1025，管理员/Directory/Portal/Native为明确受控typed输入，仅验证实际PG持久化、当前策略/成员/epoch/CAS、原reservation fence和首次消费；不证明实际DMS、AD、Full、内容迁移或公网最终投递，执行状态由配对计划单列。
- 目标能力：`go`、`postgres`、`ssh`、`private-docker`
- Oracle 来源：`database`、`return-value`、`error-contract`、`api`、`runtime`、`network`
- 有效性证明：`counterexample`
- 有效性证据：配对计划逐轮记录目录、实际 PG 和原生结果；受控事实、原生过滤与真实 AD/供应商不混淆，未运行和失败均不算通过
- 超时：`15m`
- 敏感数据：记录只有 UUID/地址/意图摘要，不含密码、Cookie、Token 或邮件正文；原始日志在私有证据目录

前置条件：

- 只使用合成身份与专用数据库，真实 PG 阶段由既有服务器脚本驱动；普通本机跳过不计实机成功
- 原生拒收分支显式设 MAIL_DMS_TRANSFER_REJECT_TEST=1，其他原生模式均关闭
- 新增schema43 Direct零来源PG入口须先显式设置MAIL_DIRECT_TRANSFER_TEST=1，并通过原MAIL_STORE_TEST_CONFIG提供0600私有配置和fresh anas_mail_model_1025；下列go test命令与必需环境前提共同使用，未设置开关导致的SKIP不计验收通过。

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
go test ./modules/mail/store -run '^TestPostgreSQLDirectAddressTransferZeroSources$' -count=1 -timeout=120s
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
- 实现复核摘要：`sha256:577c342264e6408cce6135e8cfdfc2e90b387c384b80dcb66e0fd179da5d4fec`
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
- 实现复核摘要：`sha256:d1eced2e01abe4ae955fad89e42d771ec74a21660e52bc28bf310c3abb14321e`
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
- 实现复核摘要：`sha256:7405ee1c6d948294afb6fe401ee62f37fc16aeed1276b1e3b0487c017fce78af`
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
- 实现复核摘要：`sha256:88506520ffd236868450a94552e6b0c6f88495902a9ca3a2e3a38e083a1a4f89`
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
- 实现复核摘要：`sha256:b9e44bcfe801a2ab91144cef4319b1ee36b42758fabe740fb798b835514fcd12`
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
- 实现复核摘要：`sha256:a8ad8b56c10dc0bf4e685bb6baab95afc37783b5a8f6cd64d0c8947866e6851a`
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
- 实现复核摘要：`sha256:36aea04d4f7063b7f045ae8cdb9ae49351c2bac4875e744e27b3bb364fd9868f`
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
- 实现复核摘要：`sha256:e1cca2943a2bb1e1fb7947be215ffd61cca16a8a6cac4872d01c70dd52494232`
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
- 实现复核摘要：`sha256:7d8cb0c2e0e0e7ebd160c760ba9526b96918d58b01a6b3d5a82513049acafb64`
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
- 实现复核摘要：`sha256:025aa199af47dd6d0238b59cbfb0f0fba4aae80626fb16e66d6bbf4171b05615`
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
- 实现复核摘要：`sha256:9582ab4959b0ec216fa3341d45ec9ed7570cde32fe8c06466fd3e15f1303b8c5`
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
- 实现复核摘要：`sha256:483cad5155a6f0e39b0567c6e501509656364496da10557cbb2043c330296fa5`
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
- 实现复核摘要：`sha256:b2f7d0a8dda38e438f7ce0f1be85cd9a73480ff2983a0e45ff566839e8e40a29`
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
- SMTP 问候、EHLO 或 STARTTLS 回复截断、超限、多行状态码不一致或带额外响应时，不得确认完整握手。保留 TCP 状态和实际停止的协议阶段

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
- 实现复核摘要：`sha256:152f68119b4286a1ec9e281006e31d27d12dc6d67a8665e9eb8fd02d5585b2d1`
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
- 实现复核摘要：`sha256:804ed8df99e8a1419cd27ea282956d4aebaaa222f33f506c3a19521d23322e0d`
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
- 实现复核摘要：`sha256:5e7fcfa8bea04f4dbbb66f6ba0f9c3f54a211b21ca82ff7df804a5843ed47c78`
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
- 实现复核摘要：`sha256:999bd5644e8c41ee22252e387ae6f8989ca46f642eb9ba7e94d5181e2b8f4365`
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
- 实现复核摘要：`sha256:4cac5381e74c5193c7b10a07ba5bce450e9008d83b655bce9522ab5d2e11a2a6`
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
- 实现复核摘要：`sha256:4cbbd3c003777b7f8185cee41aeaeb6cf17218ac5f3122382be2de55556fa085`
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
- 实现复核摘要：`sha256:88a56f53b15a9c2b42641681c8f8075b459a0f71ddcb584410e632a77953492d`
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
- 实现复核摘要：`sha256:6b90ebd034982ebacc7d32ea3badbabfcd8796d675313c4fa89a23d34d1bf88c`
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
- 实现复核摘要：`sha256:df636473d5d0b7dae8800cdfae5693b7d6013559a366d01d60d391fa1e23457d`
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
- 实现复核摘要：`sha256:09963c4c976a488f83e98211b23e0ec772108f2e9c7fb5442104be08cef73f33`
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
- 实现复核摘要：`sha256:215dbe24a624123df56ac8737f73da9f3c1620430560815e4da16ddecfcaa620`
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
- 实现复核摘要：`sha256:2f916df75d96083544a72acfe372653c02fd2128e06f7c55fab5c36c26b11c34`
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
- 实现复核摘要：`sha256:d982dffa0afcb00db4580fb68c5af93052334d394bc2869b04f06f6e61a9f9ea`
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
- 实现复核摘要：`sha256:63a89b243c6f16c4e11f5301974d9ef0a13f3e75c2bf4f3fd96b8c58d05df757`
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
- 实现复核摘要：`sha256:5dfb0ebc7ebdb4718b3074ce372e5942082234d9d03305a3129496c0db1686cc`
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
- 实现复核摘要：`sha256:584d18e5bb599d8e8baf092a2bf4655ae4c8583837c9c86287a39e80535e4a5a`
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
- systemd凭据兼容服务UID私有文件及root所有的受限ACL；只读内存文件系统、单链接、固定目录与初始化前后同配置核验不可省略
- 普通0440配置、可写文件系统、额外ACL身份、组或其他用户权限、符号链接和配置漂移均不能被systemd兼容路径放行

反例与故障路径：

- 错误数据路径不得启动或改变符号链接目标
- 非法令牌不得读来源状态

清理：

- 停止随机单元并确认停止，删除仅本轮隔离单元及数据；不能确认停止时保留并报告

执行入口：

```bash
go test -race -run '^TestSystemd(Runtime|Credential)' ./modules/mail/cloudrelay
bash test-env/scripts/mail-relay-systemd-isolated.sh BUNDLE_DIRECTORY
```

有效性验证入口：

```bash
go test -race -run '^TestSystemd(Runtime|Credential)' ./modules/mail/cloudrelay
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
- 实现复核摘要：`sha256:29961ba4422a5cdb5ef34d1bbbbe0faa528cad7e7d875a368f966163c245b0cf`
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
- 实现复核摘要：`sha256:34cba5b04df20d907e31291990a0476cff289499818c55b0a318635f9c3bc615`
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
- 实现复核摘要：`sha256:c9944358e87df2a87c0e4f274705bed9e7b08993bedfc00d147a0ff69a54aace`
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
- 实现复核摘要：`sha256:8b20e12875088856c8087fb6ab5fea568c0ba1dfa0d135de65d5bfb29a8e60fc`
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
- 实现复核摘要：`sha256:15cd7619c65d0d41d77e26d6576bbc76c680d59eddebbf64b0ec897d10d713f6`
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
- 覆盖需求：`MAILMOD-R-039`、`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:1e495073923f00887695fa8a99b7c98c13bd7ff78323dc2eeffacdfd4b71e2a4`
- 实现复核摘要：`sha256:643b2c99ac2fd2f363287a339f1dae839500f3068516bc710c15a0a73db84d4a`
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
- 同域转发回环须在发起安装前拒绝，界面显示原因并允许纠正。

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
- 实现复核摘要：`sha256:f50b08a47c658caeafd4da8b50c80226041818287451725f29e522050b127130`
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
- 实现复核摘要：`sha256:a0116b72b3518936b089c85be5e13cb976b8c377c88b1d13589a8bced9775f78`
- Fixture：finance 专用隔离 Docker daemon 的正式 VPS 来源、PostgreSQL、DMS 及 Roundcube；另提供显式启用的 OSA 来源跨主机 TLS 隧道夹具
- 目标能力：`database`、`smtp`、`https`、`docker`、`ssh`
- Oracle 来源：`api`、`database`、`network`、`runtime`
- 有效性证明：`counterexample`
- 有效性证据：邮件使用伪造 To 且对来源重复扫描；可显式关闭通知入口验证定时补取。跨主机子例通过临时 HTTPS 与受限隧道连接隔离组件；它不等同整台 NAS 离线，也不验证 Cloudflare 公开转发或真实 AD。 D80单一显式PG/TLS组件已形成schema39完整输入、严格fresh DB前置和3775/450独立预算；correction-r2仅移除合成owner构造中无关的逐表cleanup注册，原断言逐字保留。direct另两叶已冻结2847输入/2501选入、Linux编译通过并有5245/450独立合同；cutover与direct三项均0实际PG。它们不能替代尚待迁移/执行的native夹具或原全部公开路径。
- 超时：`12m`
- 敏感数据：仅使用合成身份和测试密钥；私有测试结果不含业务邮件

前置条件：

- 显式提供测试制品和专用 daemon，业务容器不参与
- 以合成目录和地址验证主箱、别名和附加箱；普通子例不使用公网邮件 DNS；公网联合子例须显式配置隔离测试域及受限凭据，显式来源切换 PG/TLS 组件须设置 MAIL_INGRESS_EXPLICIT_CUTOVER_TEST=1，并使用0700目录内0600 MAIL_STORE_TEST_CONFIG；JSON同时含私有dsn及anas.mail-T080-owned-fresh-pg/v1精确case/function、数据库/role/OID和实际PG启动时间，拒绝仅有通用DSN的共享夹具
- 跨主机子例须使用已授权的测试包及两台目标；普通子例的 OSA 仅回环监听，公网联合子例使用限时隔离 SMTP 监听，临时 HTTPS 通知只接受签名请求
- 仅 TestPostgreSQLWorkerToForwardCutoverPreservesOldUntilVerified 的独立组件合同为：真实新建空anas_mail_model_1025与随机专用role；原600秒Go、630秒owner、720秒case、10秒内部只读fresh guard均保留；全准入3775秒含正常close1945，post-release450另列，实际bootstrap耗时必须先扣。该预算不替代本例其它native/public子场景。
- 该显式PG/TLS组件采用D80 correction-r2单一helper修正、原compile-r6完整2846输入派生和schema39；仅Linux编译完成，PG仍NOT_EXECUTED。另两个direct PG顶层采用独立冻结两叶及各自fresh夹具；共享native兼容接线仍待验，以上组件不得代替原DMS、IMAP、Roundcube、跨主机或公网全部要求。
- 两个direct PG原函数须MAIL_INGRESS_DIRECT_PG_TEST=1；0700目录内0600严格config同时含dsn与t080_direct_owned_fresh_pg（anas.mail-T080-direct-owned-fresh-pg/v1），function必须等当前精确顶层，每项独立新库/随机role/Go进程。两项完整5245秒加post-release450，单项3775秒；每项原600/630/720秒和10秒内部fresh guard不缩。该owner schema/flag与cutover组件不同，不得互换输入或把两个ELF任意选函数拼组。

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
- 以显式 Reserve/Configure/E 准入和原操作ID步骤，在实际 PG、来源路由处理器与受控 Cloudflare TLS 替身中验证 Worker 与转发 VPS 双向切换、两个转发 VPS 切换、待验证、漂移阻断及删除响应丢失后的只读协调；正常 Synchronize 不再替代显式切换。Core/DNS/publicSMTP/native 前置为有界组件替身，不作为真实公网证明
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
go test ./modules/mail/service -count=1 -timeout=10m -run '^TestPostgreSQLWorkerToForwardCutoverPreservesOldUntilVerified$'
go test ./modules/mail/service -count=1 -timeout=10m -run '^TestPostgreSQLDirectVPSRouteCoordinator$'
go test ./modules/mail/service -count=1 -timeout=10m -run '^TestPostgreSQLLocalReadinessWaitsForAllSources$'
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-dms-runtime-e2e.py
```

## `MAILMOD-T-081` 邮件安装专用 Unix 套接字权限、TLS 与授权边界

- 级别：`contract`
- 覆盖需求：`MAILMOD-R-046`、`MAILMOD-R-072`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:a72b1d6c7279f1787f5d3c487f53e53a4c84fe9346cc9849c32ec3263203b641`
- 实现复核摘要：`sha256:b0ec0af3b585dd60154bf99c4c71b04abdd2d6e95147f70e0f0648859e747ed0`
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
- 实现复核摘要：`sha256:23390cfe4d8c34f21b1d52ae7e6bcc6f8b292c488523cd96a73d84fe518867a8`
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
- 实现复核摘要：`sha256:e702d5fe6623d0cd875671006046626944ea396ec6e330e6e2dad32292157a21`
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
- Compose停止成功后状态短暂仍为running时有限复查；必须观察到所有容器exited／created才捕获，持续运行或异常仍拒绝
- 镜像恢复清单包含未启用profile中的初始化服务；其配置镜像与仍在运行服务相同时使用已捕获的实际旧镜像ID，不能跟随已变动标签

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
go test ./internal/runner -run "^Test(BackupStop|SnapshotImage)" -count=1
```

有效性验证入口：

```bash
go test -race ./internal/runner -run ^TestBackupStop
```

## `MAILMOD-T-084` 真实 LDAPS 附加箱默认地址切换前置及固定 Samba 制品校验

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-003`、`MAILMOD-R-004`、`MAILMOD-R-007`、`MAILMOD-R-014`、`MAILMOD-R-016`、`MAILMOD-R-033`、`MAILMOD-R-068`
- 需求复核摘要：`sha256:73fbd570a8b5d56fbf486a6a071a42d3060bad9f286b2c730b4d4d27a7485794`
- 实现复核摘要：`sha256:cad1fb3ffecdc3521fec3ecfdab1ed32c80911ffb2f3e2e1c7307938fccbbefc`
- Fixture：明确授权隔离 Docker 内新建 MAILSCHEMA.INVALID Samba；原有真实 LDAPS 夹具、当前 portal 测试 ELF、受限地址写入绑定和独立只读 Mail 绑定。仅默认地址切换前置，不包含跨人员旧址移交、真实 IAM、PG/DMS/Roundcube 下游或邮件历史验收。
- 目标能力：`ssh`、`docker`、`tls`、`filesystem`
- Oracle 来源：`database`、`api`、`runtime`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：真实 LDAP 写入后由独立只读 Mail 绑定及原始属性回读；五写边界乘两种中断为十子项，以新连接恢复并核对持久归属。固定镜像负例运行真实脚本但 Docker 为进程替身，范围与实际执行基线在配对计划分别记录。
- 超时：`15m`
- 敏感数据：仅新建合成目录和随机测试凭据；不读取业务邮件、账号或会话，原始日志和秘密不入 Git

前置条件：

- 使用全新 anas-mail-schema-test- 目录、明确隔离 Docker socket/root、合成账号及私有 0600 输入；不连接业务目录
- MAIL_PRIMARY_TEST_BINARY 指向本轮源码冻结后编译的 Linux amd64 portal-primary.test；真实测试缺少配置而 skip 时，本用例记 blocked/unexecuted，不能因进程退出 0 而判通过
- Samba 只接受固定 manifest 1d110032df763dd0ba7d1dbe233f4b4f40468322eb49f779677bbfa89a62333e 或其已验证 amd64 config c89323fcdfd63312bf2429a973e990b7eb780278740f28abb75d2ccad371077f；同名标签的新制品不被接受

执行步骤：

- 沿用真实 schema/ACL/人员建号夹具，新建一个附加箱及同箱个人别名，经 Mail 地址适配器把该别名设为默认地址，回读实际 LDAP 及独立只读绑定
- 重放原操作，确认箱 ID、系统主地址和地址归属稳定；移除降级为别名的旧默认地址后回读保留占用
- 拒绝主箱、当前默认地址、同人其他箱别名、保留地址、他人箱、未占用地址、受保护地址、陈旧版本及受控撤权回调，回读双方目录无变化
- 在五个真实 LDAP 修改边界分别注入写前中断与提交回执丢失；核对持久待恢复操作、拒绝重叠写入，关闭旧连接后用新 LDAPS 绑定重放并收敛
- 运行实际 bootstrap/schema 脚本的进程夹具，固定 manifest/config 均越过身份门槛；新同名镜像、任意 ID、空值和非法值在 build/容器/秘密生成前拒绝

可观察断言：

- 实际附加箱保持原 ID 和 owner，主箱默认及人员 mail 不变；新默认的 claim 为 active/additional，旧默认为同箱 active/alias，proxyAddresses 各一项
- 旧默认作为普通别名移除后仅变 retained，claim 不释放、不转属；新默认继续有效，原操作重放不重复建箱
- 错误箱、受保护/保留/未占用地址、陈旧版本和受控授权拒绝均不能改变当前目录；授权回调反例不等同真实 IAM 权限验收
- 十个故障子项必须实际到达注入边界，并在新的真实 LDAPS 连接上恢复原持久意图；结果 MailReady 始终为 false
- 固定镜像反例必须阻止真实启动；正例只证明固定身份门槛可达，不以进程夹具替代实际 Samba 测试
- 本例只覆盖所列需求的目录前置子集：R-004 投递/历史、R-007 并发全链路、R-014 IAM/CSRF/审计、R-016 下游许可、R-033 下游恢复及 R-068 跨人员移交仍需各自真实证据；R-068 未实现不能因默认切换通过而标完成

反例与故障路径：

- 错误目标或陈旧版本写入成功、箱身份改变、旧默认直接释放、待恢复期间接受其他操作均失败
- 只看测试进程退出码、把 skip 当通过、把 LDAP 保存等同下游就绪或跨人员移交完成均失败
- 同名 Samba 标签漂移、未知或空 inspect 身份不得进入候选构建/容器启动/秘密生成

清理：

- 仅移除本轮命名容器及测试 context 镜像；删除本轮私有 secrets.json/primary-live.json，保留私有证据与固定制品 SHA

执行入口：

```bash
bash test-env/scripts/server-mail-directory-schema-e2e.sh addresses
python3 test-env/scripts/test_mail_runtime_runners.py
```

有效性验证入口：

```bash
bash test-env/scripts/server-mail-directory-schema-e2e.sh addresses
python3 test-env/scripts/test_mail_runtime_runners.py
```

## `MAILMOD-T-085` 正式Core邮件备份的停机失败、实际超时与未知状态拒绝

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-035`
- 需求复核摘要：`sha256:240cfe87748bc9f1110006dc5e0deb5688eab68d7225c55abcdf999f8c45e122`
- 实现复核摘要：`sha256:2fecbae04ffb12c740805c1724b202f94b08602499b5fa353df47ba48443b96e`
- Fixture：明确授权的全新QEMU guest，真实Core安装的Mail/PostgreSQL及IAM/AD工作区；只在自有Docker项目注入stop或只读状态结果
- 目标能力：`ssh`、`docker`、`filesystem`
- Oracle 来源：`filesystem`、`runtime`、`error-contract`
- 有效性证明：`fault-injection`
- 有效性证据：四个负例使用同一真实Core入口、真实Mail工作区与实际Docker；仅指定的stop/查询返回由包装器控制，源码、制品与执行结果记录于配套计划。--help仅用于发现参数，不是验收通过。
- 超时：`20m`
- 敏感数据：合成独立Mail目录；私有inspect、stdout、stderr不入Git，不输出或摘要凭据

前置条件：

- 必须匹配QEMU和cloud-init实例ID、独立Docker socket与data root；工作区限该guest的私有scope，冻结Core ELF SHA256
- 真实Mail三个服务与PostgreSQL运行且声明健康检查通过，没有遗留恢复事务；报告目录必须新建且0700，原始日志私有
- 不缩短产品150秒停机时限，不修改产品、部署文件、业务凭据或物理宿主既有服务

执行步骤：

- 通过真实Core backup plan确认停写策略，冻结容器身份与完整配置、snapshot清单
- 分别使自有Mail Compose stop明确失败、等待真实150秒超时、返回成功但保留实际writer运行、实际停止后查询返回未知
- 每次调用实际Core backup create，等待原有补偿恢复全部原容器健康；恢复后才运行下一负例
- 核对实际错误、未创建备份和快照、容器身份与配置未变及事务清理；保留首轮失败与所有私有原始命令输出

可观察断言：

- 四种注入必须实际到达所选Mail项目，Core退出非0并返回stop_failed，不得用夹具前置失败当通过
- 实际超时必须返回context deadline exceeded且300秒替身自然结束标记不存在；不以测试进程自行失败冒充产品超时
- 失败后目的地仍为空且snapshot集合不变，不能产生complete备份或状态伪成功
- Core正常补偿恢复原容器健康，ID、Config、HostConfig、镜像与逐字段Mounts均保持原值；不遗留停机事务
- 原始inspect含私有环境，仅保存在0700目录；公开摘要不包含凭据、Cookie、其摘要或原始命令输出

反例与故障路径：

- 故障未触达、wrapper自然结束、仅go单元或轻量容器结果均不能替代正式Mail/Core实测
- 任何自有进程外层超时、恢复不完整、未知状态被当作停写或物理宿主基线变化必须保持失败，不回滚非本轮资源

清理：

- Core原有补偿完成后核对服务健康；包装器仅在单次子进程PATH生效，外层owner最终停止本轮工作区与guest并核对物理宿主基线；失败保留证据

执行入口：

```bash
python3 test-env/scripts/server-mail-backup-stop-faults-e2e.py --vm-id OWNED_QEMU_ID --core ABSOLUTE_CORE --core-sha256 EXPECTED_SHA256 --workspace OWNED_WORKSPACE --container-prefix OWNED_PREFIX --docker-socket OWNED_SOCKET --docker-root OWNED_DOCKER_ROOT --report-root NEW_PRIVATE_REPORT_ROOT
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-backup-stop-faults-e2e.py --vm-id OWNED_QEMU_ID --core ABSOLUTE_CORE --core-sha256 EXPECTED_SHA256 --workspace OWNED_WORKSPACE --container-prefix OWNED_PREFIX --docker-socket OWNED_SOCKET --docker-root OWNED_DOCKER_ROOT --report-root NEW_PRIVATE_REPORT_ROOT
```

## `MAILMOD-T-086` 真实空目标恢复的文件、Secret、数据库及身份冲突分层门禁

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-036`
- 需求复核摘要：`sha256:9eff30d00433299d6e7081413f612260fcff8bdd0966a66121e833ea6c609945`
- 实现复核摘要：`sha256:40694395ed827657aa21d3075b8ce566901164524410ea2246195aad61c7e533`
- Fixture：当前冻结正式 Core/Mail 在自有 nan QEMU guest 的真实 Samba、PostgreSQL、DMS、Roundcube 与指定 IAM；原生协议和真实浏览器按分支使用
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`
- Oracle 来源：`api`、`database`、`filesystem`、`network`、`runtime`、`ui`
- 有效性证明：`fault-injection`
- 有效性证据：注入仅作用于原件的独立克隆；实际 Core、PG 和 Mail 分别提供结构错误、激活错误及箱级认证结果。严格 runner 与 Core 结构合同的语义差异须保留并独立审查，不能删除原失败。
- 超时：`45m`
- 敏感数据：仅合成账号；Cookie、协议凭据、服务配置、SQL、LDAP 和 inspect 原始值只保存在 0700/0600 私有证据；公开报告不含秘密及其摘要

前置条件：

- 明确授权的全新 QEMU guest；核对 cloud-init ID、独立 Docker socket/data root、精确工作区、当前 Core/Mail ELF 及固定镜像，不连接业务 daemon
- 私有输入为 owner-only 文件，仅用本轮合成人员和 nan.hlong.wang；同一 runtime owner 串行持有故障/恢复租约，原始响应和凭据不打印
- 实际前置条件、首轮失败及补偿独立保存；--help、语法检查和准备失败均不计为正式验收通过
- 原备份的 data/userdata 为真实只读 Btrfs 子卷；重试使用独立 --attempt 根目录和精确容器前缀，保留首轮失败目录，不删除旧证据重跑

执行步骤：

- 真实 Core 先完成原始冷备份；每个负例保留 metadata 复制与 data/userdata 的独立 Btrfs snapshot 边界，克隆完整内容/类型/模式/owner 先相等，仅注入指定故障后将克隆封回只读
- 依次移除 Secret metadata、损坏 deployment-state、损坏真实 PG_VERSION；保留结构 restore 和正式 apply/start 两层结果及事务保护
- 仅恢复目标的既有附加箱 owner 改为另一实际人员，保持 AD 权威不变；用双方真实 IAM 登录核对受影响箱、新凭据拒绝及未受影响主箱正控
- 数据库激活期间仅只读观察精确目标 PostgreSQL 服务、immutable image 与已恢复数据挂载，在 Core 自动补偿前保存真实版本不兼容日志；不能以通用 credential barrier 失败代替实际损坏证据

可观察断言：

- 缺失 Secret 在 preflight 拒绝且目标保存状态不变；晚期失败保留 data_restore_source 并阻止 start/apply
- 结构安装结果不等于 Mail 可用；数据库加载失败须明确定位且不能开放依赖服务
- 身份不一致的箱保持未就绪、不向原 owner 或错误 owner 签发；其他健康主箱仍可实际登录
- 原始备份逐文件和权限不变，失败不得被改标为完整 Mail 恢复成功
- 原件完整保存树、子卷 ID/UUID/parent UUID 及只读属性前后不变；克隆必须为独立子卷且注入后仅指定故障路径不同
- 数据库分支需同时证明实际 PG_VERSION 损坏已装入、原生版本不兼容、Core 在 PostgreSQL 核验阶段失败以及 Mail 未开放；允许正常补偿已删除失败候选容器，原始失败尝试仍保留

反例与故障路径：

- 错误在夹具准备阶段或数据库未真实损坏不能代替恢复故障
- 不能仅凭未启动或全局 readyz 503 证明箱级权限拒绝

清理：

- 由 sole runtime owner 恢复实际修改的合成目录/配置并解除精确自有容器暂停；故障之间先完成恢复及正控
- 最后通过真实 Core 停止本轮工作区、正常关闭 guest，并全量核对宿主基线；不回滚、停止或删除非本轮资源

执行入口：

```bash
python3 test-env/scripts/server-mail-restore-faults-e2e.py --case CASE --attempt NEW_ATTEMPT --vm-id OWNED_QEMU_ID --core ABSOLUTE_CORE --core-sha256 EXPECTED_CORE_SHA256 --module-root FROZEN_MODULE_ROOT --docker OWNED_DOCKER --docker-sha256 EXPECTED_DOCKER_SHA256 --docker-socket OWNED_SOCKET --backup-dest OWNED_BACKUP_DEST --backup-id ACTUAL_BACKUP_ID --source-pg-info ACTUAL_PRIVATE_PRESTOP_PG_INFO
python3 test-env/scripts/server-mail-restore-faults-e2e.py --case identity --attempt NEW_ATTEMPT --vm-id OWNED_QEMU_ID --core ABSOLUTE_CORE --core-sha256 EXPECTED_CORE_SHA256 --module-root FROZEN_MODULE_ROOT --docker OWNED_DOCKER --docker-sha256 EXPECTED_DOCKER_SHA256 --docker-socket OWNED_SOCKET --backup-dest OWNED_BACKUP_DEST --backup-id ACTUAL_BACKUP_ID --database ACTUAL_MAIL_DATABASE --identity-input ACTUAL_PRIVATE_IDENTITY_INPUT
python3 test-env/scripts/server-mail-restore-faults-e2e.py --case identity --attempt NEW_ATTEMPT --vm-id OWNED_QEMU_ID --core ABSOLUTE_CORE --core-sha256 EXPECTED_CORE_SHA256 --module-root FROZEN_MODULE_ROOT --docker OWNED_DOCKER --docker-sha256 EXPECTED_DOCKER_SHA256 --docker-socket OWNED_SOCKET --backup-dest OWNED_BACKUP_DEST --backup-id ACTUAL_BACKUP_ID --verify-identity --fixture ACTUAL_RESTORED_FIXTURE --owner-state ACTUAL_FRESH_OWNER_PRIMARY_STATE --other-state ACTUAL_FRESH_OTHER_PRIMARY_STATE --source-state ACTUAL_OLD_ADDITIONAL_STATE --replay-helper FROZEN_HELPER --replay-helper-sha256 EXPECTED_HELPER_SHA256
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-restore-faults-e2e.py --case CASE --attempt NEW_ATTEMPT --vm-id OWNED_QEMU_ID --core ABSOLUTE_CORE --core-sha256 EXPECTED_CORE_SHA256 --module-root FROZEN_MODULE_ROOT --docker OWNED_DOCKER --docker-sha256 EXPECTED_DOCKER_SHA256 --docker-socket OWNED_SOCKET --backup-dest OWNED_BACKUP_DEST --backup-id ACTUAL_BACKUP_ID --source-pg-info ACTUAL_PRIVATE_PRESTOP_PG_INFO
python3 test-env/scripts/server-mail-restore-faults-e2e.py --case identity --attempt NEW_ATTEMPT --vm-id OWNED_QEMU_ID --core ABSOLUTE_CORE --core-sha256 EXPECTED_CORE_SHA256 --module-root FROZEN_MODULE_ROOT --docker OWNED_DOCKER --docker-sha256 EXPECTED_DOCKER_SHA256 --docker-socket OWNED_SOCKET --backup-dest OWNED_BACKUP_DEST --backup-id ACTUAL_BACKUP_ID --database ACTUAL_MAIL_DATABASE --identity-input ACTUAL_PRIVATE_IDENTITY_INPUT
python3 test-env/scripts/server-mail-restore-faults-e2e.py --case identity --attempt NEW_ATTEMPT --vm-id OWNED_QEMU_ID --core ABSOLUTE_CORE --core-sha256 EXPECTED_CORE_SHA256 --module-root FROZEN_MODULE_ROOT --docker OWNED_DOCKER --docker-sha256 EXPECTED_DOCKER_SHA256 --docker-socket OWNED_SOCKET --backup-dest OWNED_BACKUP_DEST --backup-id ACTUAL_BACKUP_ID --verify-identity --fixture ACTUAL_RESTORED_FIXTURE --owner-state ACTUAL_FRESH_OWNER_PRIMARY_STATE --other-state ACTUAL_FRESH_OTHER_PRIMARY_STATE --source-state ACTUAL_OLD_ADDITIONAL_STATE --replay-helper FROZEN_HELPER --replay-helper-sha256 EXPECTED_HELPER_SHA256
```

## `MAILMOD-T-087` 真实冷备份恢复与仍有效凭据的生产启动隔离

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-037`
- 需求复核摘要：`sha256:58ddc084d4f4c358b59888f025562c91e5b2ed0ad56f7555a40222f811f8ea90`
- 实现复核摘要：`sha256:7efac8f092c187eee0819be60b5d3729213ee7b8789141c73a40734b424458d6`
- Fixture：当前冻结正式 Core/Mail 在自有 nan QEMU guest 的真实 Samba、PostgreSQL、DMS、Roundcube 与指定 IAM；原生协议和真实浏览器按分支使用
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`
- Oracle 来源：`api`、`database`、`filesystem`、`network`、`runtime`、`ui`
- 有效性证明：`fault-injection`
- 有效性证据：A 使用真实 Core 冷备份/恢复和不可变原行，B 使用同一生产 PG epoch fence 的未过期窗口。两者分开记录及评审覆盖，缺少新登录或原行变化不能关闭要求。
- 超时：`40m`
- 敏感数据：仅合成账号；Cookie、协议凭据、服务配置、SQL、LDAP 和 inspect 原始值只保存在 0700/0600 私有证据；公开报告不含秘密及其摘要

前置条件：

- 明确授权的全新 QEMU guest；核对 cloud-init ID、独立 Docker socket/data root、精确工作区、当前 Core/Mail ELF 及固定镜像，不连接业务 daemon
- 私有输入为 owner-only 文件，仅用本轮合成人员和 nan.hlong.wang；同一 runtime owner 串行持有故障/恢复租约，原始响应和凭据不打印
- 实际前置条件、首轮失败及补偿独立保存；--help、语法检查和准备失败均不计为正式验收通过

执行步骤：

- 真实 IAM/Go/Roundcube 建立 Cookie、未消费交接码及 native access/refresh；实际 IMAP/SMTP 正控，私有保存原持久行
- A 经正式 Core 冷备份、源停止和空目标恢复；只在独立 PG 克隆诊断备份原行，原备份不变，按真实物理捕获时间判断有效期
- 目标首次 Mail 启动后比对生产 fence 持久变化并实际重放旧 Cookie/交接/协议/refresh；当前 IAM 新登录正控
- B 在同制品和健康依赖下实际重启 PG 与 Mail，短窗口内重放所有尚有效凭据并核对精确原行

可观察断言：

- 旧 Go/RC、交接及 access/refresh 不能读取、提交或换新；原始会话撤销和未用交接删除有数据库证据
- B 所有短凭据探测完成时仍未过期，真实 IMAP/SMTP 必须明确拒绝而非网络超时
- A 记录实际 snapshot 时间及每类凭据剩余寿命；自然过期拒绝不能单独当作主动撤销证明
- 新 IAM 准入可正常使用原归属箱，业务投影不因凭据隔离被清空

反例与故障路径：

- 不延长 TTL、不改时钟、不手工创建授权行、不以 Docker save 替身缩短冷备份
- A 捕获有效性不足保留失败及因果限制，B 不伪装成完整冷恢复

清理：

- 由 sole runtime owner 恢复实际修改的合成目录/配置并解除精确自有容器暂停；故障之间先完成恢复及正控
- 最后通过真实 Core 停止本轮工作区、正常关闭 guest，并全量核对宿主基线；不回滚、停止或删除非本轮资源

执行入口：

```bash
node test-env/playwright/mail-restore-replay.mjs
python3 test-env/scripts/server-mail-restore-replay-e2e.py capture --fixture OWNED_FIXTURE --output NEW_PRIVATE_OUTPUT
python3 test-env/scripts/server-mail-restore-replay-e2e.py restart-fence --fixture OWNED_FIXTURE --state ACTUAL_PRIVATE_STATE --output NEW_PRIVATE_OUTPUT
```

有效性验证入口：

```bash
node test-env/playwright/mail-restore-replay.mjs
python3 test-env/scripts/server-mail-restore-replay-e2e.py capture --fixture OWNED_FIXTURE --output NEW_PRIVATE_OUTPUT
python3 test-env/scripts/server-mail-restore-replay-e2e.py restart-fence --fixture OWNED_FIXTURE --state ACTUAL_PRIVATE_STATE --output NEW_PRIVATE_OUTPUT
```

## `MAILMOD-T-088` 两种真实 IAM 原生退出及 IAM 故障期间的本地退出

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-024`、`MAILMOD-R-025`、`MAILMOD-R-032`
- 需求复核摘要：`sha256:b30fa60a4e48cf87e28e9d1191a58ba335aba6e56da2377c536537db5c3ae9da`
- 实现复核摘要：`sha256:88a6d01543afdd3b1a14f62bcf938acb014d2c600e65aae0f24d7f985036de20`
- Fixture：当前冻结正式 Core/Mail 在自有 nan QEMU guest 的真实 Samba、PostgreSQL、DMS、Roundcube 与指定 IAM；原生协议和真实浏览器按分支使用
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`
- Oracle 来源：`api`、`database`、`filesystem`、`network`、`runtime`、`ui`
- 有效性证明：`fault-injection`
- 有效性证据：同人第二个独立实际登录为未受影响正控；精确暂停实际 IAM 为故障反例。双方 provider 单独记录，不复制另一环境结论。
- 超时：`20m`
- 敏感数据：仅合成账号；Cookie、协议凭据、服务配置、SQL、LDAP 和 inspect 原始值只保存在 0700/0600 私有证据；公开报告不含秘密及其摘要

前置条件：

- 明确授权的全新 QEMU guest；核对 cloud-init ID、独立 Docker socket/data root、精确工作区、当前 Core/Mail ELF 及固定镜像，不连接业务 daemon
- 私有输入为 owner-only 文件，仅用本轮合成人员和 nan.hlong.wang；同一 runtime owner 串行持有故障/恢复租约，原始响应和凭据不打印
- 实际前置条件、首轮失败及补偿独立保存；--help、语法检查和准备失败均不计为正式验收通过

执行步骤：

- 每种 provider 由原生密码登录建立同一人的两个独立 IAM/Go/RC 会话，确认人员相同、Go Cookie 不同
- 仅在 IAM 端执行真实 logout，监测不得偷调用 Mail logout；检查旧 Go/RC 和新 IAM 登录
- 单独暂停精确 IAM 容器，再从 Mail 执行本地退出；恢复 IAM 后重放原 Cookie

可观察断言：

- 原生 IAM 退出撤销对应 Mail/RC 会话，新登录要求重新 IAM 认证
- IAM 不可用时本地退出仍成功失效且恢复 IAM 不复活旧 Cookie
- 同人另一独立真实登录保持 Go/RC 可用，不以复制 Cookie 当第二会话
- Roundcube 正控同时检查实际 Cookie、非空 opaque user_id、mail task 和邮件列表，匿名 200 不算认证

反例与故障路径：

- 错误 Cookie 名、数值 user_id 假设或未实际触发退出属于准备错误
- 仅一个 provider 或只测 Mail→IAM 不能替代双 provider 反向链路

清理：

- 由 sole runtime owner 恢复实际修改的合成目录/配置并解除精确自有容器暂停；故障之间先完成恢复及正控
- 最后通过真实 Core 停止本轮工作区、正常关闭 guest，并全量核对宿主基线；不回滚、停止或删除非本轮资源

执行入口：

```bash
node test-env/playwright/mail-formal-sso.mjs --iam-logout
node test-env/playwright/mail-formal-sso.mjs --iam-outage
```

有效性验证入口：

```bash
node test-env/playwright/mail-formal-sso.mjs --iam-logout
node test-env/playwright/mail-formal-sso.mjs --iam-outage
```

## `MAILMOD-T-089` 真实地址管理及 DMS 恢复后的同页邮箱就绪

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-003`、`MAILMOD-R-005`、`MAILMOD-R-006`、`MAILMOD-R-014`、`MAILMOD-R-015`、`MAILMOD-R-017`
- 需求复核摘要：`sha256:c89477af891389414260925439d8bd9ae7410633eadc6db051e83dff28ea3f33`
- 实现复核摘要：`sha256:59023205e5ee9d2bf28283b716a6560f3ac9f3098149d78a8c4b0bf0b80b1abe`
- Fixture：当前冻结正式 Core/Mail 在自有 nan QEMU guest 的真实 Samba、PostgreSQL、DMS、Roundcube 与指定 IAM；原生协议和真实浏览器按分支使用
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`
- Oracle 来源：`api`、`database`、`filesystem`、`network`、`runtime`、`ui`
- 有效性证明：`fault-injection`
- 有效性证据：真实 DMS 暂停加真实 AD 新配置版本构造稳定未就绪状态，恢复后的 DOM/按钮/实际 RC 提供正控；受控接口回归单独标注。
- 超时：`20m`
- 敏感数据：仅合成账号；Cookie、协议凭据、服务配置、SQL、LDAP 和 inspect 原始值只保存在 0700/0600 私有证据；公开报告不含秘密及其摘要

前置条件：

- 明确授权的全新 QEMU guest；核对 cloud-init ID、独立 Docker socket/data root、精确工作区、当前 Core/Mail ELF 及固定镜像，不连接业务 daemon
- 私有输入为 owner-only 文件，仅用本轮合成人员和 nan.hlong.wang；同一 runtime owner 串行持有故障/恢复租约，原始响应和凭据不打印
- 实际前置条件、首轮失败及补偿独立保存；--help、语法检查和准备失败均不计为正式验收通过

执行步骤：

- 真实页面新增本人主箱别名和独立邮箱，核对受保护入口及主地址/伪造 owner 拒绝
- 暂停真实 DMS 后通过实际地址表单生成新目录版本，确认页面 pending 与打开按钮禁用
- 恢复同一 DMS，停留原页面等待实际投影就绪后自动启用并进入 Roundcube，使用可见返回管理入口
- 受控 Chrome 补 pending 轮询及 logout 后在途旧响应不恢复邮箱数据

可观察断言：

- 只有目录和实际下游确认后才开放；同页自动就绪不能靠 reload 或 force click
- 新增附加箱不改变人员主地址，不产生额外登录人员或密码
- 首次实际 UI 缺陷和修复前失败保留；不同故障前提不能混记通过

反例与故障路径：

- 只有一次短暂 API pending 而页面已恢复不构成稳定故障测试
- 退出后的旧 API 响应不能重新渲染邮箱或续开轮询

清理：

- 由 sole runtime owner 恢复实际修改的合成目录/配置并解除精确自有容器暂停；故障之间先完成恢复及正控
- 最后通过真实 Core 停止本轮工作区、正常关闭 guest，并全量核对宿主基线；不回滚、停止或删除非本轮资源

执行入口：

```bash
node test-env/playwright/mail-formal-sso.mjs --management
node test-env/playwright/mail-formal-sso.mjs --management-resume
node test-env/playwright/mail-home-ui.test.mjs
```

有效性验证入口：

```bash
node test-env/playwright/mail-formal-sso.mjs --management
node test-env/playwright/mail-formal-sso.mjs --management-resume
node test-env/playwright/mail-home-ui.test.mjs
```

## `MAILMOD-T-090` 原生凭据轮换、发件身份和真实目录撤权矩阵

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-011`、`MAILMOD-R-012`、`MAILMOD-R-013`、`MAILMOD-R-016`、`MAILMOD-R-023`、`MAILMOD-R-025`
- 需求复核摘要：`sha256:e7023830429ac6c54f3cf45a6952d2e89dc74dd4e137778ae2534893f531f8d9`
- 实现复核摘要：`sha256:e7e87b623c096aad133ae3aba4ecf26ba0b67ade5f58630fa360017a5b248bc7`
- Fixture：当前冻结正式 Core/Mail 在自有 nan QEMU guest 的真实 Samba、PostgreSQL、DMS、Roundcube 与指定 IAM；原生协议和真实浏览器按分支使用
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`
- Oracle 来源：`api`、`database`、`filesystem`、`network`、`runtime`、`ui`
- 有效性证明：`fault-injection`
- 有效性证据：实际 LDAP 网络写入和真实原生连接构成反例；同机未受影响人员是并行正控，持久撤销和恢复后的新旧登录分开证明。
- 超时：`40m`
- 敏感数据：仅合成账号；Cookie、协议凭据、服务配置、SQL、LDAP 和 inspect 原始值只保存在 0700/0600 私有证据；公开报告不含秘密及其摘要

前置条件：

- 明确授权的全新 QEMU guest；核对 cloud-init ID、独立 Docker socket/data root、精确工作区、当前 Core/Mail ELF 及固定镜像，不连接业务 daemon
- 私有输入为 owner-only 文件，仅用本轮合成人员和 nan.hlong.wang；同一 runtime owner 串行持有故障/恢复租约，原始响应和凭据不打印
- 实际前置条件、首轮失败及补偿独立保存；--help、语法检查和准备失败均不计为正式验收通过

执行步骤：

- 以实际 IAM 派生凭据测自然过期和 refresh 轮换，新旧 IMAP/SMTP 认证分别核对
- 真实暂停 Mail 或 PG，验证新认证及已认证 SMTP 连接的新提交拒绝，再恢复正控
- 主地址/本箱别名发送正控；他人地址、同人另一箱和已移除别名分别测试 MAIL FROM 与可见 From
- 仅对专用 APP_mail 人员执行真实 LDAP 禁用、直接退组、嵌套退组与最后删除；保留既有 IMAP/SMTP 连接和另一人正控
- 可逆准入恢复后旧 Cookie/handoff/native 不复活，新的真实 IAM 登录重新正控
- 一个代表性 disable 分支先由专用普通人员通过正常可见表单创建唯一附加箱，再分别实际登录主箱和附加箱，在同一 LDAP commit 下同时核对两箱六条访问通道；其他三个触发保持原矩阵

可观察断言：

- 拒绝来自认证/授权，不把 TLS/连接超时算显式拒绝；按真实 LDAP commit 时刻计算健康依赖下 60 秒撤权
- 同时测 Go、RC、原 IMAP 读取、原 SMTP 新提交及新 IMAP/SMTP 认证，记录票据未过期和依赖 StartedAt
- RC 302 还须原实际 session 行失效，单独跳转不能代替完整撤销
- 未受影响用户旧会话/原连接继续有效；邮件只提交给已确认本轮合成自收地址
- 双箱见证必须同一个真实人员、不同 mailbox_id 和真实会话，两箱凭据在撤权完成时均未过期且持久 parent 授权已失效；不把其他人的正控算成同人第二箱实测

反例与故障路径：

- 目标人员若还经 APP_all/Admins 准入不能作为退组负例
- 不能靠重启依赖、等待凭据过期或新建替身会话冒充目录撤权

清理：

- 由 sole runtime owner 恢复实际修改的合成目录/配置并解除精确自有容器暂停；故障之间先完成恢复及正控
- 最后通过真实 Core 停止本轮工作区、正常关闭 guest，并全量核对宿主基线；不回滚、停止或删除非本轮资源

执行入口：

```bash
python3 test-env/scripts/server-mail-native-authorization-e2e.py --case CASE --fixture OWNED_FIXTURE --state ACTUAL_PRIVATE_STATE --replay-helper FROZEN_HELPER --replay-helper-sha256 EXPECTED_SHA256 --output NEW_PRIVATE_OUTPUT
python3 test-env/scripts/server-mail-sender-policy-e2e.py --case CASE --fixture OWNED_FIXTURE --state ACTUAL_PRIVATE_STATE --replay-helper FROZEN_HELPER --replay-helper-sha256 EXPECTED_SHA256 --native-runner FROZEN_NATIVE_RUNNER --native-runner-sha256 EXPECTED_NATIVE_SHA256 --management-input ACTUAL_MANAGEMENT_INPUT --peer-state ACTUAL_PEER_STATE --output NEW_PRIVATE_OUTPUT
python3 test-env/scripts/server-mail-directory-revocation-e2e.py --case CASE --fixture OWNED_FIXTURE --state ACTUAL_PRIVATE_STATE --replay-helper FROZEN_HELPER --replay-helper-sha256 EXPECTED_SHA256 --native-runner FROZEN_NATIVE_RUNNER --native-runner-sha256 EXPECTED_NATIVE_SHA256 --directory-input ACTUAL_DIRECTORY_INPUT --peer-state ACTUAL_PEER_STATE --output NEW_PRIVATE_OUTPUT
node test-env/playwright/mail-owned-additional-create.mjs ACTUAL_DISPOSABLE_PERSON_BROWSER_INPUT NEW_PRIVATE_OUTPUT
python3 test-env/scripts/server-mail-directory-revocation-e2e.py --case disable --fixture OWNED_FIXTURE --state ACTUAL_PRIVATE_STATE --replay-helper FROZEN_HELPER --replay-helper-sha256 EXPECTED_SHA256 --native-runner FROZEN_NATIVE_RUNNER --native-runner-sha256 EXPECTED_NATIVE_SHA256 --directory-input ACTUAL_DIRECTORY_INPUT --peer-state ACTUAL_PEER_STATE --output NEW_PRIVATE_OUTPUT --additional-state ACTUAL_SAME_PERSON_ADDITIONAL_STATE
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-native-authorization-e2e.py --case CASE --fixture OWNED_FIXTURE --state ACTUAL_PRIVATE_STATE --replay-helper FROZEN_HELPER --replay-helper-sha256 EXPECTED_SHA256 --output NEW_PRIVATE_OUTPUT
python3 test-env/scripts/server-mail-sender-policy-e2e.py --case CASE --fixture OWNED_FIXTURE --state ACTUAL_PRIVATE_STATE --replay-helper FROZEN_HELPER --replay-helper-sha256 EXPECTED_SHA256 --native-runner FROZEN_NATIVE_RUNNER --native-runner-sha256 EXPECTED_NATIVE_SHA256 --management-input ACTUAL_MANAGEMENT_INPUT --peer-state ACTUAL_PEER_STATE --output NEW_PRIVATE_OUTPUT
python3 test-env/scripts/server-mail-directory-revocation-e2e.py --case CASE --fixture OWNED_FIXTURE --state ACTUAL_PRIVATE_STATE --replay-helper FROZEN_HELPER --replay-helper-sha256 EXPECTED_SHA256 --native-runner FROZEN_NATIVE_RUNNER --native-runner-sha256 EXPECTED_NATIVE_SHA256 --directory-input ACTUAL_DIRECTORY_INPUT --peer-state ACTUAL_PEER_STATE --output NEW_PRIVATE_OUTPUT
```

## `MAILMOD-T-091` 真实地址权限、并发占用、历史保留及中断重试

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-002`、`MAILMOD-R-003`、`MAILMOD-R-004`、`MAILMOD-R-005`、`MAILMOD-R-006`、`MAILMOD-R-007`、`MAILMOD-R-014`、`MAILMOD-R-016`、`MAILMOD-R-017`、`MAILMOD-R-033`、`MAILMOD-R-067`
- 需求复核摘要：`sha256:a762ac98a4171ccf7ab3cdff819ef0c27772be800735371507ae88303bce7f1a`
- 实现复核摘要：`sha256:36739c607eb381f1d1798a7e5759e24ba69491234d50ad881050f01665338a71`
- Fixture：当前冻结正式 Core/Mail 在自有 nan QEMU guest 的真实 Samba、PostgreSQL、DMS、Roundcube 与指定 IAM；原生协议和真实浏览器按分支使用
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`
- Oracle 来源：`api`、`database`、`filesystem`、`network`、`runtime`、`ui`
- 有效性证明：`fault-injection`
- 有效性证据：双真实人员并发、故障注入、原生历史逐字节与服务器最终占用共同构成反例；仅丢弃实际收到的成功响应，不能预先 mock 结果。
- 超时：`45m`
- 敏感数据：仅合成账号；Cookie、协议凭据、服务配置、SQL、LDAP 和 inspect 原始值只保存在 0700/0600 私有证据；公开报告不含秘密及其摘要

前置条件：

- 明确授权的全新 QEMU guest；核对 cloud-init ID、独立 Docker socket/data root、精确工作区、当前 Core/Mail ELF 及固定镜像，不连接业务 daemon
- 私有输入为 owner-only 文件，仅用本轮合成人员和 nan.hlong.wang；同一 runtime owner 串行持有故障/恢复租约，原始响应和凭据不打印
- 实际前置条件、首轮失败及补偿独立保存；--help、语法检查和准备失败均不计为正式验收通过

执行步骤：

- 管理员经真实人员搜索明确代办附加箱与别名；普通用户跨人/跨箱、owner、域、CSRF 及主地址删除负例；两人并发抢同址和同操作 ID 重放
- 核对真实 AD→PG→DMS 与不含秘密的审计；使用 native INBOX/Sent/Drafts、附件、UID/UIDVALIDITY/flags 建立双箱历史
- 增加别名、切换附加箱默认地址并移除旧别名，核对旧收发许可拒绝而历史、稳定箱键和 RC 用户不变
- 实际 DMS 故障、真实响应丢失、PG 保留意图及 Mail/DMS 重启后重放同操作，未确认时不签发，不重复占用
- 实际 Portal 测三种冲突类型、普通用户权限、维护链接与返回重查 retained、未知结果及 free 预检后被真实 Mail 抢占的提交拒绝
- T090 删除后以真实 LDAP 新建同名但新 anchor 身份；以独立有效目录密码作真实全新 IAM 登录尝试，核对其不能取得原 Maildir/RC/保留地址，保存活体原值及独立诊断；精确清理后再次运行只读 baseline 并读新anchor资源，与原baseline及活体观察作三时点比对，不把清理后观察称为活体末端检查

可观察断言：

- 目录为地址事实来源，只有一个有效占用，幂等操作不重建箱或转移旧地址
- 新默认地址只影响本附加箱，主箱 mail 不变；Inbox/Sent/Drafts/附件及原 RC 状态保留
- 未知/处理中可见且未就绪不签发，恢复完成才实际进入 RC；审计不含 Cookie/Token/目录密码
- Portal 预检不是最终授权，返回复查和最后并发检查均生效；完整跨人移交仍按 R068 单独未实现记录
- 同名新 anchor 的一般凭据拒绝本身不算隔离通过；须联合活体 LDAP 新密码 bind/APP_mail、旧 IAM 同 ID/anchor forbidden、全部旧邮箱/RC/保留地址/历史字节不变及新 anchor 无旧资源；在原90秒诊断与精确清理后另作只读基线及新anchor资源核对，并明确各观察时点。实际 IAM 文案和 watcher 诊断按观察分类，不以特定内部诊断分支增加 R002 条件或伪称已观察冲突

反例与故障路径：

- 不伪造成功 API、不直接插入邮箱/凭据/邮件表、不将普通删除当地址释放
- 同名新身份若被实际目录/保留占用拒绝需记录隔离事实，不能借此声称新身份已获得邮箱或 R068 完成

清理：

- 由 sole runtime owner 恢复实际修改的合成目录/配置并解除精确自有容器暂停；故障之间先完成恢复及正控
- 最后通过真实 Core 停止本轮工作区、正常关闭 guest，并全量核对宿主基线；不回滚、停止或删除非本轮资源

执行入口：

```bash
node test-env/playwright/mail-address-acceptance.mjs
node test-env/playwright/mail-portal-address-conflict.mjs
python3 test-env/scripts/server-mail-address-e2e.py PHASE --fixture OWNED_FIXTURE --subjects ACTUAL_ROLE_STATES --helper FROZEN_HELPER --helper-sha256 EXPECTED_SHA256 --output NEW_PRIVATE_OUTPUT
python3 test-env/scripts/server-mail-address-history-e2e.py PHASE --fixture OWNED_FIXTURE --helper FROZEN_HELPER --helper-sha256 EXPECTED_SHA256 --management-state ACTUAL_MANAGEMENT_STATE --primary-state ACTUAL_PRIMARY_STATE --owner-state ACTUAL_ADDITIONAL_STATE --peer-state ACTUAL_PEER_STATE --new-address NEW_MANAGED_ADDRESS --output NEW_PRIVATE_OUTPUT
python3 test-env/scripts/server-mail-address-recovery-e2e.py PHASE --fixture OWNED_FIXTURE --helper FROZEN_HELPER --helper-sha256 EXPECTED_SHA256 --owner-state ACTUAL_PRIVATE_STATE --address NEW_MANAGED_ADDRESS --output NEW_PRIVATE_OUTPUT
python3 test-env/scripts/server-mail-recycled-identity-e2e.py PHASE --fixture OWNED_FIXTURE --helper FROZEN_HELPER --helper-sha256 EXPECTED_SHA256 --delete-output ACTUAL_T090_DELETE_OUTPUT --directory-input ACTUAL_DIRECTORY_INPUT --output NEW_PRIVATE_OUTPUT
node test-env/playwright/mail-recycled-identity.mjs ACTUAL_NEW_IDENTITY_INPUT NEW_PRIVATE_OUTPUT
```

有效性验证入口：

```bash
node test-env/playwright/mail-address-acceptance.mjs
node test-env/playwright/mail-portal-address-conflict.mjs
python3 test-env/scripts/server-mail-address-e2e.py PHASE --fixture OWNED_FIXTURE --subjects ACTUAL_ROLE_STATES --helper FROZEN_HELPER --helper-sha256 EXPECTED_SHA256 --output NEW_PRIVATE_OUTPUT
python3 test-env/scripts/server-mail-address-history-e2e.py PHASE --fixture OWNED_FIXTURE --helper FROZEN_HELPER --helper-sha256 EXPECTED_SHA256 --management-state ACTUAL_MANAGEMENT_STATE --primary-state ACTUAL_PRIMARY_STATE --owner-state ACTUAL_ADDITIONAL_STATE --peer-state ACTUAL_PEER_STATE --new-address NEW_MANAGED_ADDRESS --output NEW_PRIVATE_OUTPUT
python3 test-env/scripts/server-mail-address-recovery-e2e.py PHASE --fixture OWNED_FIXTURE --helper FROZEN_HELPER --helper-sha256 EXPECTED_SHA256 --owner-state ACTUAL_PRIVATE_STATE --address NEW_MANAGED_ADDRESS --output NEW_PRIVATE_OUTPUT
python3 test-env/scripts/server-mail-recycled-identity-e2e.py PHASE --fixture OWNED_FIXTURE --helper FROZEN_HELPER --helper-sha256 EXPECTED_SHA256 --delete-output ACTUAL_T090_DELETE_OUTPUT --directory-input ACTUAL_DIRECTORY_INPUT --output NEW_PRIVATE_OUTPUT
node test-env/playwright/mail-recycled-identity.mjs ACTUAL_NEW_IDENTITY_INPUT NEW_PRIVATE_OUTPUT
```

## `MAILMOD-T-092` 真实公司目录资料、嵌套和主组的 Roundcube 收敛

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-019`、`MAILMOD-R-020`、`MAILMOD-R-022`、`MAILMOD-R-026`
- 需求复核摘要：`sha256:6f66349060ecce8171d6c901885d6a3b05a1dfd98017b1c4056cf6b59d5c300c`
- 实现复核摘要：`sha256:57a627c7a8a3d339c660ef0c6e5bb36cad92dcd739c5100c722ec902c0288d09`
- Fixture：当前冻结正式 Core/Mail 在自有 nan QEMU guest 的真实 Samba、PostgreSQL、DMS、Roundcube 与指定 IAM；原生协议和真实浏览器按分支使用
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`
- Oracle 来源：`api`、`database`、`filesystem`、`network`、`runtime`、`ui`
- 有效性证明：`fault-injection`
- 有效性证据：真实 LDAP 资料、直接/嵌套与 primaryGroupID 变更同时由 RC UI/实际请求和 PG cursor 观察；原属性 finally 恢复。
- 超时：`20m`
- 敏感数据：仅合成账号；Cookie、协议凭据、服务配置、SQL、LDAP 和 inspect 原始值只保存在 0700/0600 私有证据；公开报告不含秘密及其摘要

前置条件：

- 明确授权的全新 QEMU guest；核对 cloud-init ID、独立 Docker socket/data root、精确工作区、当前 Core/Mail ELF 及固定镜像，不连接业务 daemon
- 私有输入为 owner-only 文件，仅用本轮合成人员和 nan.hlong.wang；同一 runtime owner 串行持有故障/恢复租约，原始响应和凭据不打印
- 实际前置条件、首轮失败及补偿独立保存；--help、语法检查和准备失败均不计为正式验收通过

执行步骤：

- 在只有三个合成人员的真实源夹具打开 RC 公司目录及收件人补全，核对只含公共主地址
- 从真实 LDAP 修改一名人员资料并新建两个精确标记组，建立直接/嵌套关系；等待生产 anchor worker 赋组 anchor
- 切换真实 primaryGroupID 并移除显式 child member，继续核对两级组筛选
- 在两个本人箱切换并伪造 owner/group/mailbox 参数，权限和公共集合不扩大；恢复原 LDAP 属性和组
- 独立回读实际 APP_mail/APP_all 为组、没有个人地址 claim 或邮箱投影，实际 Postfix 对个人地址有路由而组名地址无路由；分别记录授权提交与匿名入站的 SMTP RCPT 阶段，使用个人收件正控，RSET 不提交 DATA

可观察断言：

- 人员资料、public email 和组关系来自真实权威 LDAP；组 ID 用真实 anasIdentityAnchor，不用 objectGUID 冒充
- 别名、附加箱、服务/系统账号不会出现在公司列表或补全，组不成为投递地址
- 事件只读 mount 和独立持久 cursor 有真实变化，恢复后人员和自有组清理完整
- 组筛选不自动产生邮箱或可投递邮件列表；受认证587允许relay的RCPT接受不等于存在本地组路由，必须按真实入站25的收件边界和持久路由共同判断

反例与故障路径：

- 浏览器自报 owner/组不能改变权限；未知组不会枚举人员
- 缺 anchor 或未收敛不得手工造 anchor/投影来通过
- 不得把授权提交允许中继、未知响应或超时当作自动组投递或明确拒绝；原观察器阶段错误保留且不修改服务配置以迎合判据

清理：

- 由 sole runtime owner 恢复实际修改的合成目录/配置并解除精确自有容器暂停；故障之间先完成恢复及正控
- 最后通过真实 Core 停止本轮工作区、正常关闭 guest，并全量核对宿主基线；不回滚、停止或删除非本轮资源

执行入口：

```bash
node test-env/playwright/mail-formal-sso.mjs --directory-evolution
python3 test-env/scripts/server-mail-directory-evolution-e2e.py --phase PHASE --fixture OWNED_FIXTURE --replay-helper FROZEN_HELPER --replay-helper-sha256 EXPECTED_SHA256 --person-anchor ACTUAL_PEER_ANCHOR --output OWNED_OUTPUT
python3 test-env/scripts/server-mail-company-group-routing-e2e.py --fixture OWNED_FIXTURE --helper FROZEN_HELPER --helper-sha256 EXPECTED_SHA256 --state ACTUAL_PEER_PRIMARY_STATE --output NEW_PRIVATE_OUTPUT
```

有效性验证入口：

```bash
node test-env/playwright/mail-formal-sso.mjs --directory-evolution
python3 test-env/scripts/server-mail-directory-evolution-e2e.py --phase PHASE --fixture OWNED_FIXTURE --replay-helper FROZEN_HELPER --replay-helper-sha256 EXPECTED_SHA256 --person-anchor ACTUAL_PEER_ANCHOR --output OWNED_OUTPUT
```

## `MAILMOD-T-093` 真实目录日志突发、重复、尾记录、轮转与保留缺口

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-026`、`MAILMOD-R-027`
- 需求复核摘要：`sha256:0fba5ebb5510957d99d5bea3834c51f0bee41e5a8d4d8f73d701a79f6d155f85`
- 实现复核摘要：`sha256:9da7a7c8cad764ddcb177cbd034dead35bd25aaad5cbebdf91c2b57b0a4cb1ce`
- Fixture：当前冻结正式 Core/Mail 在自有 nan QEMU guest 的真实 Samba、PostgreSQL、DMS、Roundcube 与指定 IAM；原生协议和真实浏览器按分支使用
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`
- Oracle 来源：`api`、`database`、`filesystem`、`network`、`runtime`、`ui`
- 有效性证明：`fault-injection`
- 有效性证据：全部修改限本轮生产者已真实发出的记录，LDAP事实独立可读；实际 consumer 和持久游标证明恢复，不以受控 mock reader 代替。
- 超时：`30m`
- 敏感数据：仅合成账号；Cookie、协议凭据、服务配置、SQL、LDAP 和 inspect 原始值只保存在 0700/0600 私有证据；公开报告不含秘密及其摘要

前置条件：

- 明确授权的全新 QEMU guest；核对 cloud-init ID、独立 Docker socket/data root、精确工作区、当前 Core/Mail ELF 及固定镜像，不连接业务 daemon
- 私有输入为 owner-only 文件，仅用本轮合成人员和 nan.hlong.wang；同一 runtime owner 串行持有故障/恢复租约，原始响应和凭据不打印
- 实际前置条件、首轮失败及补偿独立保存；--help、语法检查和准备失败均不计为正式验收通过

执行步骤：

- 核对独立 producer 与 Samba LDAP 进程边界；仅冻结精确 producer，保持实际 LDAP 健康
- 实际 LDAP 突发、消费者停止/重启及重复原记录，核对最终目录和持久游标
- 把真实尾记录暂时拆为不完整行，证明游标不越界且周期权威刷新继续；再补全原行
- 真实日志 rename 到 .1 并续写，注入只保留真实最后记录的保留缺口后恢复全量核对
- finally 按真实序号无冲突合并保存原记录和期间所有新记录，恢复日志后新 LDAP 事件正控

可观察断言：

- 不造序号或假事件，不 restart producer 导致 audit open_at_end 跳读
- 不完整或未知记录不能提交完成进度，周期 LDAP 核对不清空全员
- 轮转/重启/缺口恢复后最终人员事实与授权相符，真实新事件仍被消费
- 恢复合并不丢并发新 append，记录冲突必须保持失败并保留现场

反例与故障路径：

- 只暂停 consumer 不等于 LDAP 故障；不能把依赖停机时间算进健康 60 秒承诺
- 只检查日志输出或自动清空游标不能替代实际状态与持久进度

清理：

- 由 sole runtime owner 恢复实际修改的合成目录/配置并解除精确自有容器暂停；故障之间先完成恢复及正控
- 最后通过真实 Core 停止本轮工作区、正常关闭 guest，并全量核对宿主基线；不回滚、停止或删除非本轮资源

执行入口：

```bash
python3 test-env/scripts/server-mail-journal-recovery-e2e.py --case CASE --fixture OWNED_FIXTURE --state ACTUAL_PRIVATE_STATE --helper FROZEN_HELPER --helper-sha256 EXPECTED_SHA256 --output NEW_PRIVATE_OUTPUT
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-journal-recovery-e2e.py --case CASE --fixture OWNED_FIXTURE --state ACTUAL_PRIVATE_STATE --helper FROZEN_HELPER --helper-sha256 EXPECTED_SHA256 --output NEW_PRIVATE_OUTPUT
```

## `MAILMOD-T-094` 正式 Mail 角色凭据、真实 ACL 与保存挂载审计

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-018`、`MAILMOD-R-028`
- 需求复核摘要：`sha256:ff6f6fc062217fa1764798f6a8d196cb2a7fe4be9b22b48daa303779a4b7f509`
- 实现复核摘要：`sha256:0d3c51cf7f78b231c2b800de19fb5f14401d9a43f714a77bd8fd74fedd17b2d1`
- Fixture：当前冻结正式 Core/Mail 在自有 nan QEMU guest 的真实 Samba、PostgreSQL、DMS、Roundcube 与指定 IAM；原生协议和真实浏览器按分支使用
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`
- Oracle 来源：`api`、`database`、`filesystem`、`network`、`runtime`、`ui`
- 有效性证明：`counterexample`
- 有效性证据：真实角色 LDAP 相同字段写入是受限权限反例；实际 inspect 与绑定来源逐项审计，正文/队列等内容由独立案例证明。 临时附件补充由真实浏览器上传和独立只读磁盘字节观察共同证明，界面正常删除/取消，不发送邮件。
- 超时：`20m`
- 敏感数据：仅合成账号；Cookie、协议凭据、服务配置、SQL、LDAP 和 inspect 原始值只保存在 0700/0600 私有证据；公开报告不含秘密及其摘要

前置条件：

- 明确授权的全新 QEMU guest；核对 cloud-init ID、独立 Docker socket/data root、精确工作区、当前 Core/Mail ELF 及固定镜像，不连接业务 daemon
- 私有输入为 owner-only 文件，仅用本轮合成人员和 nan.hlong.wang；同一 runtime owner 串行持有故障/恢复租约，原始响应和凭据不打印
- 实际前置条件、首轮失败及补偿独立保存；--help、语法检查和准备失败均不计为正式验收通过

执行步骤：

- 只读核对实际 Mail/DMS/RC/Portal 私有 binding 与 Samba 三种受限身份，秘密只在内存比较
- 三种角色通过实际 LDAP 网络认证读取合成人员，并尝试同值 displayName 写入，要求权限拒绝
- 检查五个内部服务密钥、Go/RC数据库角色独立，实际容器无特权/宿主 namespace/Docker socket
- 逐个核对正文、状态、日志、DMS配置、ingress 和 webmail temp 的真实 DATA_PATH bind，无匿名持久 volume；只读检查容器差异
- 通过真实 Roundcube compose 的 file input 上传未发送合成附件，owner 只读查实际 webmail-temp bind 唯一匹配原字节；正常 UI 删除/取消，记录没有 send 请求

可观察断言：

- 只读认证身份、地址 writer 与 Portal creator 独立；Portal/DMS/RC 不接收不属于它们的 LDAP writer/admin 密钥
- LDAP读可用但未授权属性写入明确 insufficient access，不授予域管理员权限
- 保存路径必须在精确工作区，类型/读写属性与实际容器挂载相符
- 挂载审计不能冒充未实际物化的临时附件、隔离区或备份内容覆盖；与原生历史及冷恢复证据组合评估
- 临时附件必须由真实 multipart 上传创建，且内容位于实际 DATA_PATH bind；不直接写应用目录伪造材料，不因此声称未配置来源的隔离区已有实物证据

反例与故障路径：

- 只有模板或路径名不算实际 mount，只有同值不变不算写权限拒绝
- 不得通过打印 Secret、原始环境或凭据哈希提供证据

清理：

- 由 sole runtime owner 恢复实际修改的合成目录/配置并解除精确自有容器暂停；故障之间先完成恢复及正控
- 最后通过真实 Core 停止本轮工作区、正常关闭 guest，并全量核对宿主基线；不回滚、停止或删除非本轮资源

执行入口：

```bash
python3 test-env/scripts/server-mail-runtime-audit-e2e.py --fixture OWNED_FIXTURE --replay-helper FROZEN_HELPER --replay-helper-sha256 EXPECTED_SHA256 --output NEW_PRIVATE_OUTPUT
node test-env/playwright/mail-temp-attachment.mjs ACTUAL_PRIVATE_BROWSER_STATE NEW_PRIVATE_OUTPUT
python3 test-env/scripts/server-mail-temp-attachment-e2e.py --fixture OWNED_FIXTURE --helper FROZEN_HELPER --helper-sha256 EXPECTED_SHA256 --browser-upload ACTUAL_PRIVATE_UPLOAD --output NEW_PRIVATE_OUTPUT
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-runtime-audit-e2e.py --fixture OWNED_FIXTURE --replay-helper FROZEN_HELPER --replay-helper-sha256 EXPECTED_SHA256 --output NEW_PRIVATE_OUTPUT
node test-env/playwright/mail-temp-attachment.mjs ACTUAL_PRIVATE_BROWSER_STATE NEW_PRIVATE_OUTPUT
python3 test-env/scripts/server-mail-temp-attachment-e2e.py --fixture OWNED_FIXTURE --helper FROZEN_HELPER --helper-sha256 EXPECTED_SHA256 --browser-upload ACTUAL_PRIVATE_UPLOAD --output NEW_PRIVATE_OUTPUT
```

## `MAILMOD-T-095` 普通用户与 Roundcube 的本地、公网及未知状态

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-071`
- 需求复核摘要：`sha256:18fad132435a98155759f6a92675ae7a193ad0f55e7e1dc8247f9bbc2f458dd1`
- 实现复核摘要：`sha256:4cec99e0b72c875ec6f7545891fba925c52a9051ee21b65b9a26b117e59bf085`
- Fixture：当前冻结正式 Core/Mail 在自有 nan QEMU guest 的真实 Samba、PostgreSQL、DMS、Roundcube 与指定 IAM；原生协议和真实浏览器按分支使用
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`
- Oracle 来源：`api`、`database`、`filesystem`、`network`、`runtime`、`ui`
- 有效性证明：`fault-injection`
- 有效性证据：实际 DMS 暂停/恢复提供状态未知反例；真实普通用户 API权限和页面隐私同时核对。
- 超时：`20m`
- 敏感数据：仅合成账号；Cookie、协议凭据、服务配置、SQL、LDAP 和 inspect 原始值只保存在 0700/0600 私有证据；公开报告不含秘密及其摘要

前置条件：

- 明确授权的全新 QEMU guest；核对 cloud-init ID、独立 Docker socket/data root、精确工作区、当前 Core/Mail ELF 及固定镜像，不连接业务 daemon
- 私有输入为 owner-only 文件，仅用本轮合成人员和 nan.hlong.wang；同一 runtime owner 串行持有故障/恢复租约，原始响应和凭据不打印
- 实际前置条件、首轮失败及补偿独立保存；--help、语法检查和准备失败均不计为正式验收通过

执行步骤：

- 普通用户真实 IAM→Mail→RC 登录并核对可见粗粒度状态与返回管理链接
- 确认 can_configure=false、setup 隐藏及实际 API403，检查无其他人员/内部主机/凭据敏感值
- 暂停精确 DMS 后实际刷新读取失败，显示未知和联系管理员；恢复后实际回读未配置/未验证

可观察断言：

- 本地就绪与公网验证分开，缺端到端证据始终不能显示公网通过
- 无法读取时显示未知，不沿用正常状态；普通用户看不到管理凭据和他人信息
- Mail 与 RC 均用真实已认证页面，不能只靠受控 DOM 接口验证

反例与故障路径：

- 故障状态只允许未知/不可用，恢复不等于公网验证通过
- 无真实普通用户权限检查或把匿名页面当RC成功不算通过

清理：

- 由 sole runtime owner 恢复实际修改的合成目录/配置并解除精确自有容器暂停；故障之间先完成恢复及正控
- 最后通过真实 Core 停止本轮工作区、正常关闭 guest，并全量核对宿主基线；不回滚、停止或删除非本轮资源

执行入口：

```bash
node test-env/playwright/mail-formal-sso.mjs --user-status
```

有效性验证入口：

```bash
node test-env/playwright/mail-formal-sso.mjs --user-status
```

## `MAILMOD-T-096` 实际原生待投递队列阻止管理员出站路由切换

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-047`
- 需求复核摘要：`sha256:94cd354c35595c2be7b84fd27cb3184520f370818161e0426fcaba40f9ace8b7`
- 实现复核摘要：`sha256:c05445ba5d2c4f9584e740d41cad6e6e349e16e42bfa84b37c7df758b027f74f`
- Fixture：当前冻结正式 Core/Mail 在自有 nan QEMU guest 的真实 Samba、PostgreSQL、DMS、Roundcube 与指定 IAM；原生协议和真实浏览器按分支使用
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`
- Oracle 来源：`api`、`database`、`filesystem`、`network`、`runtime`、`ui`
- 有效性证明：`fault-injection`
- 有效性证据：真实 self SMTP 构造持久 held queue；随后执行实际官方配置/部署，必须命中原生DMS队列保护。恢复只能使用同一原队列，正常与失败finally都保留所有阶段。
- 超时：`90m`
- 敏感数据：仅合成账号；Cookie、协议凭据、服务配置、SQL、LDAP 和 inspect 原始值只保存在 0700/0600 私有证据；公开报告不含秘密及其摘要

前置条件：

- 明确授权的全新 QEMU guest；核对 cloud-init ID、独立 Docker socket/data root、精确工作区、当前 Core/Mail ELF 及固定镜像，不连接业务 daemon
- 私有输入为 owner-only 文件，仅用本轮合成人员和 nan.hlong.wang；同一 runtime owner 串行持有故障/恢复租约，原始响应和凭据不打印
- 实际前置条件、首轮失败及补偿独立保存；--help、语法检查和准备失败均不计为正式验收通过
- 只接受本轮正式 source 工作区与初始空 Postfix 队列；测试只向已验证的本人合成邮箱发送
- 原参数未显式设置时，先用官方 config set --defer 和实际 apply 建立等效显式空路由基线，单独记录来源变化并在之后新建实际登录；不直接改 managed 配置
- 仅在本轮 Casdoor source 上执行；固定当前 Core/Mail/compose 与 fixture SHA，原每条 Core 命令 1800 秒上限保持不变，开始前须容纳该上限、1800 秒清理和 owner 余量

执行步骤：

- 核对当前正式配置、原 DMS public route 与队列为空，真实 native IMAP/SMTP 正控
- 短暂以官方 postconf 将 LMTP defer，确认实际 qmgr 已 reload，实际自发自收 SMTP 获取唯一 qid；按该 qid hold 后立即恢复原 native 配置内容、owner、mode与有效值
- 通过实际 postmap 将公共地址映射到当前 credential 的 canonical mailbox；保存原 held queue 文件、正文和 sender/original_recipient/recipient 三个信封字段
- 管理员使用正式 Core config set --defer 显式请求 direct，再 lock/plan/render/apply；只读观察真实候选 DMS guard 及 Core 失败
- 确定 Core 事务已结束后，finally 用官方 CLI 恢复精确显式基线并 apply 健康，分别核对原 route/queue/body/envelope 与元数据后仅释放原 self qid，以实际 IMAP 读取唯一邮件；生命周期超时或 observer 异常则保留精确进程、原日志文件及队列交 owner 检查
- 若正式 PG 生命周期使原会话在恢复后失效，先只读核对实际 epoch、parent revoked、原精确 release结果和原 qid 已离队；保留原 whole FAIL，使用同一真实 owner/box 正常新会话运行独立 READONLY/BODY.PEEK 补证，不再次发送、释放、刷新凭据或执行 Core

可观察断言：

- 真实 Core apply 非零且非 ok，并由实际候选 DMS 的 pending-queue 错误证明失败原因；通用部署失败不算通过
- 未投递原队列完整保留，拒绝切换期间原持久 public route 不变；不自动直投或选择其他上游
- 恢复原有效配置和记录中的显式来源，不能声称恢复到准备前的 unset 表示；不打印配置秘密
- 只释放原自收 qid，不丢弃、不重造或重新提交原信件，实际邮箱只出现一封匹配正文
- 本例仅为真实本地队列保护，不替代外部额度耗尽、未知供应商回执或两家真实服务切换的剩余验收
- 独立收件补证须绑定原实际失败报告 SHA、原三个时点的完整队列字节及同人同箱新授权；实际 IMAP 中原 Message-ID 恰一封，完整 MIME 正文与四个原始头一致，flags前后相同；元数据差异单独记录，组合判定不能改写原 whole FAIL

反例与故障路径：

- 禁止 postsuper ALL、按名字猜测容器、制造伪队列文件或修改非本轮工作区
- 候选服务被正常补偿删除时保留它存在期间的实际日志；日志缺失或未到达queue guard不得伪报通过
- 未知 SMTP 接收结果不能盲目重发，外层超时保持失败并由唯一 owner 收尾
- Core 超时、实时日志 observer 失败或结果不明时不得杀进程后假定事务结束；禁止再次配置写入或 apply，原失败必须保留

清理：

- 由 sole runtime owner 恢复实际修改的合成目录/配置并解除精确自有容器暂停；故障之间先完成恢复及正控
- 最后通过真实 Core 停止本轮工作区、正常关闭 guest，并全量核对宿主基线；不回滚、停止或删除非本轮资源
- 恢复短暂 LMTP defer 后才进行任何 Core recreation；仅在原路线健康且原消息一致后释放那个自收 qid，保留最终持久消息供审计

执行入口：

```bash
python3 test-env/scripts/server-mail-outbound-queue-e2e.py --prepare-baseline --fixture OWNED_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --helper FROZEN_HELPER --helper-sha256 EXPECTED_SHA256 --output NEW_PRIVATE_OUTPUT
python3 test-env/scripts/server-mail-outbound-queue-e2e.py --fixture OWNED_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --helper FROZEN_HELPER --helper-sha256 EXPECTED_SHA256 --state ACTUAL_PRIVATE_STATE --baseline ACTUAL_EXPLICIT_BASELINE --output NEW_PRIVATE_OUTPUT
python3 test-env/scripts/server-mail-outbound-delivery-observe-e2e.py --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --prior-output ACTUAL_PRIOR_T096_OUTPUT --prior-summary-sha256 ACTUAL_PRIOR_SUMMARY_SHA256 --state FRESH_SAME_OWNER_MAILBOX_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --queue-runner FROZEN_T096_QUEUE_RUNNER --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-outbound-queue-e2e.py --prepare-baseline --fixture OWNED_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --helper FROZEN_HELPER --helper-sha256 EXPECTED_SHA256 --output NEW_PRIVATE_OUTPUT
python3 test-env/scripts/server-mail-outbound-queue-e2e.py --fixture OWNED_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --helper FROZEN_HELPER --helper-sha256 EXPECTED_SHA256 --state ACTUAL_PRIVATE_STATE --baseline ACTUAL_EXPLICIT_BASELINE --output NEW_PRIVATE_OUTPUT
python3 test-env/scripts/server-mail-outbound-delivery-observe-e2e.py --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --prior-output ACTUAL_PRIOR_T096_OUTPUT --prior-summary-sha256 ACTUAL_PRIOR_SUMMARY_SHA256 --state FRESH_SAME_OWNER_MAILBOX_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --queue-runner FROZEN_T096_QUEUE_RUNNER --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE
```

## `MAILMOD-T-097` 真实配置页全部收发方案组合、秘密边界与普通人员权限

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-038`、`MAILMOD-R-063`、`MAILMOD-R-064`、`MAILMOD-R-065`、`MAILMOD-R-066`、`MAILMOD-R-076`
- 需求复核摘要：`sha256:2c463e373279f4eb4d8373d856c744f5a755a753dd86477657710ca28f9916bb`
- 实现复核摘要：`sha256:9a546966f3f14267174b4d497314ea51fb1c105aa30908994589817e57e44f05`
- Fixture：当前冻结正式 Core/Mail 的真实 IAM、Samba 与 PostgreSQL；实际管理员和普通人员登录及 240 秒内的 T087 私有浏览器捕获；不访问提供商接口
- 目标能力：`https`、`filesystem`、`browser`
- Oracle 来源：`api`、`filesystem`、`network`、`ui`
- 有效性证明：`counterexample`
- 有效性证据：真实浏览器与正式后端草稿接口逐组往返；合成秘密只验证未泄漏边界，实际外部配置和正向启用仍是独立验收。
- 超时：`12m`
- 敏感数据：实际登录凭据及 Cookie 仅在 0700/0600 私有捕获中；仅向可见秘密框填入合成 canary，公开报告不包含实际秘密及其摘要

前置条件：

- 明确授权的全新 QEMU guest；核对 cloud-init ID、独立 Docker socket/data root、精确工作区、当前 Core/Mail ELF 及固定镜像，不连接业务 daemon
- 私有输入为 owner-only 文件，仅用本轮合成人员和 nan.hlong.wang；同一 runtime owner 串行持有故障/恢复租约，原始响应和凭据不打印
- 实际前置条件、首轮失败及补偿独立保存；--help、语法检查和准备失败均不计为正式验收通过
- 两份捕获必须来自同一实际 provider、精确 Origin、CA/leaf 和当前部署；独立验证管理员可配置与普通人员被拒绝
- 不并行其他草稿写入；记录完整初始草稿与修订，所有改动只通过正常页面或正式草稿 API

执行步骤：

- 真实浏览器遍历 direct、worker-r2、cloud-relay、vps-direct 四种收件与 direct、resend、smtp 三种发件共十二组合，每组保存、重新读取并核对正式 API 的实际持久内容及修订
- 核对方案材料、官方指引和公开套餐核查日期；云存储与账号额度分开判定，未取得账号额度时必须保持 unknown
- 如存在实际可见秘密输入框才输入合成 canary，检查草稿、响应、URL、浏览器持久存储、控制台和保存请求；记录实际观察字段数，未渲染时不得声称完成填入、清除或 pagehide 清除验收
- 真实普通人员访问草稿 GET/PUT 及安装、出站配置端点均须拒绝；管理员提交禁止的真实密码字段或未支持的 domain override 字段须拒绝且不改草稿
- 每组及 finally 使用正常 API 恢复精确显式基线并重新核对；初始 unset 如需通过正常 UI 建立显式基线，单独记录表示变化

可观察断言：

- 十二组必须全部执行并逐组保存结果；单组失败不能提前跳过剩余组合或覆盖原失败
- 只有明确 direct 收件且 direct 发件时 account_quota 为 not-applicable；直接收件配 Resend、SMTP 或未选发件仍为 unknown，cloud_storage 仍独立为 not-applicable
- 普通人员各端点返回 403，禁止字段返回 400，均不改变实际草稿；页面无启用成功或公开就绪承诺
- 只允许已列明的同 Origin 草稿请求和普通人员负例；不得发出安装、DNS、云资源、SMTP 探测或启用写入
- 材料与页面秘密边界测试不替代真实 Secret 部署、域覆盖运行、公网收发、账号额度查询或当前配置绑定的正向启用验收
- 可见临时秘密输入集合为空时该子项明确未执行；不能把空集合上的断言当成实际 Secret 输入/交付通过

反例与故障路径：

- 任一账号额度被误判不适用、原值泄露、权限放行或草稿恢复失败都保留失败
- 不把公开套餐核查日期当成当日官方额度查询；不访问或伪造提供商额度
- 不直接写 SQL，不撤销其他人的并发草稿，不声称显式基线还原为原始 unset 表示

清理：

- 每组与 finally 通过正常草稿 API 恢复精确显式基线，并核对修订和实际内容；只关闭本轮浏览器上下文
- 原始失败、后续修复与新版本复测分别保存；由唯一 runtime owner 最后停止本轮正式工作区并核对宿主基线

执行入口：

```bash
node test-env/playwright/mail-setup-options.mjs ACTUAL_ADMIN_BROWSER_INPUT ACTUAL_ORDINARY_BROWSER_INPUT NEW_PRIVATE_OUTPUT
```

有效性验证入口：

```bash
node test-env/playwright/mail-setup-options.mjs ACTUAL_ADMIN_BROWSER_INPUT ACTUAL_ORDINARY_BROWSER_INPUT NEW_PRIVATE_OUTPUT
```

## `MAILMOD-T-098` 正式 Core 受保护配置与受管 SMTP Secret 经原生默认及发件域路由实际投递

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-038`、`MAILMOD-R-046`、`MAILMOD-R-064`、`MAILMOD-R-069`
- 需求复核摘要：`sha256:f2acbdb52deb963870181a016edb69b3f65b10fb9138720723df81250d6fd6b6`
- 实现复核摘要：`sha256:3e57029c7ac79eaa7a5cc8308b6d08b4b64603f5f741056e897828605e7b8863`
- Fixture：已授权独立 QEMU guest 中当前正式 Core、Mail、真实 IAM/Samba/PostgreSQL 与正常原生 DMS；官方独立 anasd 制品；owner-only 私有输入
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`、`browser`
- Oracle 来源：`api`、`database`、`filesystem`、`network`、`runtime`、`ui`
- 有效性证明：`counterexample`
- 有效性证据：实际 TLS/AUTH SMTP 两端与正式 Core API/原生运行状态共同判定；默认路径先返回一次实际451并由同一持久队列正常重试，域覆盖仍验证独立implicit TLS路径。源码准备、--help或语法检查不计实际通过。
- 超时：`90m`
- 敏感数据：真实 Cookie、人员密码、service token 与合成 SMTP 密码仅写入 0700/0600 私有证据；公开结果不含凭据原值或其摘要

前置条件：

- 由唯一 runtime owner 控制新建隔离 VM，显式固定 VM ID、原始 hard deadline、fixture SHA、Docker socket/data-root、工作区、镜像与 Core/Mail/helper/anasd 制品；旧 VM 不能延长租约
- 只使用 nan.hlong.wang 下本轮合成人员与独立私有目录；初始和结束核对所有 required health、真实 ELF、精确挂载与空原生队列
- 保存完整原配置、strong ETag、Secret set/unset 与必要私有原值；每次写入或恢复前重新比较最后已确认归属，未知写入或结果不明不得覆盖
- Core 生命周期采用原正常 timeout，进入前预留清理时间；超时/不明配置提交保留现场并要求 owner 检查，不用杀外层命令宣称事务已结束
- 每次已知成功的前向Core apply及原健康检查之后，用原有效Go会话经真实signed start、无旧RC Cookie的匿名begin和原b008 capture取得当前授权代数的正常原生凭据；不是失败RPC后的自动重试。每例两次各额外360秒，总准入4650秒=原3780+原90 transport+新增capture720+TLS只读查询60；原90m、原阶段和finally恢复预算保持。 当前DMS原生TLS路径按实际smtpd_tls_chain_files严格解析私钥、证书两个不同规范绝对路径；字段为空才保留旧参数路径。非空未知布局拒绝，原系统CA、准确主机名、TLS版本和公私钥加载检查保持；每次额外查询30秒，两例均保守预留两次。

执行步骤：

- 通过官方 anas console tls/token 与实际 loopback HTTPS、CSRF 和 bootstrap 会话访问 ConfigService，不直接写配置状态或 Secret Store
- 以完整文档、strong ETag 与敏感字段操作保存合成凭据和明确默认 SMTP 路由，再执行正常 Core lock/plan/render/apply
- 在精确自有 DMS 容器内启动两个验证 TLS 与 AUTH 的受控 SMTP 收件端，不公开端口，不转发至外部；实际 OAuth 提交唯一合成正文，证明默认 STARTTLS 路径
- 默认 STARTTLS 收件端在第一次真实 DATA 后返回一次 451；只读确认同一原生队列的 sender/recipient、deferred 状态和精确临时失败原因，再仅对该 qid 执行正常 postqueue -i，复用原信件完成一次 250 接收，不重新提交
- 正常增加 nan.hlong.wang 发件域覆盖并应用，实际 TLS/AUTH 投递选择另一个 implicit TLS 收件端；默认路径保持原 STARTTLS profile
- 独立回读 native postconf、公开配置与 map，检查一次接收、正文/信封精确相等、原生队列排空；受管凭据只在私有 native map 中观察
- 每次切换先停精确 peer 并确认空队列，finally 用同一受保护 API 恢复原 public/Secret set-unset 和原字节，再正常应用、检查健康并停止精确 daemon/peer

可观察断言：

- 必须真实到达正式 ConfigService 保存、Secret 交付、Core 应用及原生 SMTP 两条路由，不以生成文本或 unit mock 代替
- 第三方 SMTP TLS 校验证书与主机名，受控端验证对应真实合成 AUTH 和精确 sender/recipient/body；所有接收目标仅 controlled.invalid sink，不能转发外网
- 默认路由和域覆盖分别接收恰一封，实际队列为空；精确原配置与 Secret 表示和字节恢复
- 空映射 postmap 查询只有 stdout/stderr 空且 exit 0/1 才可作为无映射；非空映射必须 exit 0 且值相等
- 本项只证明原文中默认/域覆盖、受管 Secret 和验证 TLS 的本地生产接线；不据此声称公网 MX 直发、真实提供商账号、费用额度或最终公网启用通过
- 实际 451 后必须持久保留同一队列，并在正常单 qid 重试后仅接受一次相同正文；不改变生产重试计时器，不以此代替管理页完整投递结果流水
- 新授权须与原实际会话、人员、邮箱、Roundcube key、默认地址及username一致且当前授权代数匹配；之后原HTTP200及四身份字段的refresh断言完整执行。原browser Cookie和captured_at不改，产品epoch拒绝不改；public/RPC原响应在断言前只落0600私有证据，未知结果交owner检查且不重放。

反例与故障路径：

- 未经确认的并发配置或 Secret 改变拒绝覆盖；Core/HTTP 不确定结果不自动恢复重试
- 认证拒绝、证书错误、超时、错误路由、重复接收、正文/信封变化及队列未排空均失败；不得删除队列换取清理通过
- 仅按保存的精确容器 ID/image/workspace 与进程 PID/starttime/exe/cmdline 停止本轮进程，不使用全局 prune 或名称前缀清理

清理：

- 原生队列非空时保留其原件并交 sole owner 检查，不删除或自动重发
- 确认原 ConfigService 文档与 Secret 状态精确恢复后停止本轮私有 daemon/peer；最终由 owner 正常关闭工作区/VM 并核宿主基线

执行入口：

```bash
python3 test-env/scripts/server-mail-outbound-core-e2e.py --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state FRESH_NATIVE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --anasd FROZEN_OFFICIAL_ANASD
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-outbound-core-e2e.py --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state FRESH_NATIVE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --anasd FROZEN_OFFICIAL_ANASD
```

## `MAILMOD-T-099` 真实 Full 态宿主服务授权与配置页一次性 Secret 提交、清除和持久交付

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-046`、`MAILMOD-R-064`
- 需求复核摘要：`sha256:f93e3493486df5b52ccdb57be5c7801274ecb7f6e3af70191c28f1cf7a9febc9`
- 实现复核摘要：`sha256:dbba03112cb47bff82f32a2e8e72ceca00b78b2b1913204fbb603e91eb0e8907`
- Fixture：已授权独立 QEMU guest 中当前正式 Core、Mail、真实 IAM/Samba/PostgreSQL 与正常原生 DMS；官方独立 anasd 制品；owner-only 私有输入
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`、`browser`
- Oracle 来源：`api`、`database`、`filesystem`、`network`、`runtime`、`ui`
- 有效性证明：`counterexample`
- 有效性证据：实际浏览器正常提交、真正 Full anasd/serviceauth 与受保护 ConfigService 私有回读三者共同确认，保留失败和不确定结果。
- 超时：`90m`
- 敏感数据：真实 Cookie、人员密码、service token 与合成 SMTP 密码仅写入 0700/0600 私有证据；公开结果不含凭据原值或其摘要

前置条件：

- 由唯一 runtime owner 控制新建隔离 VM，显式固定 VM ID、原始 hard deadline、fixture SHA、Docker socket/data-root、工作区、镜像与 Core/Mail/helper/anasd 制品；旧 VM 不能延长租约
- 只使用 nan.hlong.wang 下本轮合成人员与独立私有目录；初始和结束核对所有 required health、真实 ELF、精确挂载与空原生队列
- 保存完整原配置、strong ETag、Secret set/unset 与必要私有原值；每次写入或恢复前重新比较最后已确认归属，未知写入或结果不明不得覆盖
- Core 生命周期采用原正常 timeout，进入前预留清理时间；超时/不明配置提交保留现场并要求 owner 检查，不用杀外层命令宣称事务已结束

执行步骤：

- 使用正式工作区已有 lego 证书与实际 active deployment 启动独立 loopback anasd，正常自动进入 enrollment，经官方 token、一次性 handoff、owner 密码登记和实际登录进入 full；不改 capability-state 文件
- 由正常 serviceauth Reconcile 发放独立 UID/GID 65532 受限 Mail token 与专用 TLS Unix socket，通过正式 Core ConfigService 配置精确只读凭据/套接字挂载并应用
- guest 写 ready marker 后，owner 以全新实际管理员/普通人员捕获运行 T097 十二组合，核对实际可见 Secret 字段的填入、清除与 pagehide，保存真实可用能力与字段集合
- T099 浏览器在真实页面保存 SMTP 草稿，读取页面自身生成的 hidden operation ID，仅向可见密码框填入合成凭据，通过一次正常按钮提交；普通人员相同端点必须 403
- 正常 Mail handler 经实际 TLS/service grant 保存配置；浏览器必须显示 configured 且 enabled false，密码立即清除，响应/URL/预览/storage/console 不含秘密，重新进入仍为空
- guest 独立核对完整 public 文档只变化预期默认路由、strong ETag 推进、正式 Secret get 字节相等，DMS 容器/启动时间/原生公开路由和队列未因仅保存而改变
- finally 经原 ConfigService/CAS 恢复完整原配置与原 unset Secret 并正常应用，检查全部健康和空队列，精确停止 daemon

可观察断言：

- 真实 Full 态、受限服务授权和受信 TLS 必须来自正常产品路径，不能只填 URL 使 capability 看似可用
- 不能把不可见输入框上的空集合断言算作 Secret 填入/清除通过；owner 交接保存实际 T097 可见字段集合与结果
- 仅一个已绑定真实页面 operation ID/revision 的正常 Secret POST，其他不在许可中的写入或外部请求均失败；不以更改 hidden input 或伪造页面响应制造提交
- 正常配置保存必须保持 enabled false，且原生部署/队列未被隐式操作；这一用例不发送邮件或访问外部供应商
- 原完整配置与 Secret set/unset 必须恢复；未知写入、超时或不明提交不得采用最新 ETag 盲目覆盖

反例与故障路径：

- 普通人员或缺失 service grant 不能绕过后台授权；真实宿主链不通保留失败，不用模拟服务器替代
- 密码出现在响应、URL、可见预览、持久 storage、console 或真实 Go/anasd 日志即失败
- 浏览器和 guest 独立结果必须都通过，original draft 必须恢复；ready marker、准备成功或仅按钮可见不等于验收完成

清理：

- 由 owner 把真实矩阵/浏览器结果以私有 finish marker 交回仍持有租约的 guest controller
- 只用正常 API/CAS 恢复最后已确认归属的配置及 Secret，恢复健康后停止精确私有 daemon；未知状态交 sole owner 检查

执行入口：

```bash
python3 test-env/scripts/server-mail-setup-host-e2e.py --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state FRESH_NATIVE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --anasd FROZEN_OFFICIAL_ANASD --driver FROZEN_T098_DRIVER --driver-sha256 FROZEN_T098_SHA256
node test-env/playwright/mail-setup-secret-submit.mjs FRESH_ADMIN_BROWSER FRESH_ORDINARY_BROWSER PRIVATE_HOST_REQUEST NEW_PRIVATE_BROWSER_OUTPUT
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-setup-host-e2e.py --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state FRESH_NATIVE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --anasd FROZEN_OFFICIAL_ANASD --driver FROZEN_T098_DRIVER --driver-sha256 FROZEN_T098_SHA256
node test-env/playwright/mail-setup-secret-submit.mjs FRESH_ADMIN_BROWSER FRESH_ORDINARY_BROWSER PRIVATE_HOST_REQUEST NEW_PRIVATE_BROWSER_OUTPUT
```

## `MAILMOD-T-100` 真实非空收件来源、单源排空与 Core 冷恢复后的独立当前状态冲突

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-048`、`MAILMOD-R-054`、`MAILMOD-R-058`、`MAILMOD-R-061`、`MAILMOD-R-062`
- 需求复核摘要：`sha256:f73cf6ef3df0c32264927b39e12f3ab8d93bdc720313ce08f96f74f03d96bf75`
- 实现复核摘要：`sha256:7c96f34b47fa99ce8f5dceff7f9b71c40a10d162037d2f3916fe16498bac78e2`
- Fixture：已授权独立 QEMU guest 中当前正式 Core、Mail、真实 IAM/Samba/PostgreSQL 与正常原生 DMS；官方独立 anasd 制品；owner-only 私有输入
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`、`browser`
- Oracle 来源：`api`、`database`、`filesystem`、`network`、`runtime`、`ui`
- 有效性证明：`fault-injection`
- 有效性证据：真实production relay+正常配置+实际PG/DMS原文构成非空保存主体；Core完整冷恢复与独立来源后续凭据/revision变化提供反例，逐阶段原始失败和成功分别保留。
- 超时：`120m`
- 敏感数据：真实 Cookie、人员密码、service token 与合成 SMTP 密码仅写入 0700/0600 私有证据；公开结果不含凭据原值或其摘要

前置条件：

- 由唯一 runtime owner 控制新建隔离 VM，显式固定 VM ID、原始 hard deadline、fixture SHA、Docker socket/data-root、工作区、镜像与 Core/Mail/helper/anasd 制品；旧 VM 不能延长租约
- 只使用 nan.hlong.wang 下本轮合成人员与独立私有目录；初始和结束核对所有 required health、真实 ELF、精确挂载与空原生队列
- 保存完整原配置、strong ETag、Secret set/unset 与必要私有原值；每次写入或恢复前重新比较最后已确认归属，未知写入或结果不明不得覆盖
- Core 生命周期采用原正常 timeout，进入前预留清理时间；超时/不明配置提交保留现场并要求 owner 检查，不用杀外层命令宣称事务已结束
- 该项最后执行；真实 production relay 作为 guest 内独立于 Core 工作区和容器的进程，使用实际 Core CA 签发的私有 HTTPS 端点；不把同机受控来源称为独立公网云环境
- restore target 必须位于实际 formal-r1 Btrfs，使用全新不存在的工作区与正常 Core init；完整保存集离线核对前不得启动恢复服务
- R061独立补充在原120m、原八阶段和正常恢复预留之外另准入最坏230秒：旧真实session只读观察45秒，确有401时独立正常Mail OIDC捕获140秒，再观察45秒；预算不足不得启动或缩短任何原阶段
- 补充helper仅接收0700/0600规范私有输入和精简实际来源/PG元数据；saved模式复用原成功prepare/drain的同次API/DOM，live仅在restored-auth成功至restored-conflict开始前串行观察；不改变旧observer凭据失效不重登录的规则；初始及prepare的正常RC/native捕获门禁保持，drain后的第三次来源状态UI认证单独使用正常Mail-only管理员捕获及其独立schema，不将该次捕获作为RC/native证据；原310秒捕获预留、完整13335秒准入和文件全字段等值断言保持

执行步骤：

- 以正常受保护 ConfigService 保存单个真实 relay 来源和受管 Secret，经 Core apply 后要求生产路由同步出现真实邮箱 binding
- 通过真实 SMTP 给已授权的合成邮箱投递 clean 与 GTUBE 原文，等待生产 pull/import/native 接收：一项最终完成、拒收项保留原文与未完成状态；只读核对真实 API 状态、PG进度及原生文件
- 精确停止 Go consumer，在外部 relay 保存第三封积压邮件；管理员正常将同一来源改为 draining 并 apply，要求既有积压继续导入、所有入站 binding 关闭且邮箱归属和出站配置不变
- 在真实 prepare 或 drain 成功的观察窗口复用同一管理员 Cookie，以只读浏览器打开来源状态卡，比较实际 API 与 UI 的 mode、last_poll、backlog、错误、容量及配额；凭据失效记为未观察，不重新登录或编辑草稿
- 正常 Core backup plan/create/verify、Core stop，然后在同一 Btrfs 的全新空工作区 init/dry-run/restore；逐项离线比较 config/lock/Secret/local-admins 以及完整 data/userdata 节点、字节、mode与owner，包括根目录；独立 relay 进程和真实路由持续存在
- 在 NAS 管理服务全停时，独立 relay 正常轮换 reader，旧reader真实401、新reader200；使用生产控制API使空路由revision向前推进，原closed bindings保持关闭
- 通过正常 Core prefix绑定、lock/plan/render/apply启动恢复工作区；要求真实旧凭据认证失败、生产pull记录source-authentication、原非空状态和唯一正文保留，readyz不得报告启用
- 正常修复恢复工作区的受管reader Secret并apply；要求生产route同步记录source-state-unrecognized，保留当前外部revision/closed bindings，旧快照不得覆盖或复活路由，已完成消息不重复、未完成消息保留

可观察断言：

- 必须实际物化来源路由、进度/去重、完成及未完成项目，再证明真实冷快照和空Btrfs恢复；raw Core ok或准备脚本成功不能代替完整链
- cold controller/main 共同绑定真实VM、source/target、backup/snapshot ID、原drain状态、实际Core结果及完整树比较证据；激活前再次离线复核
- 恢复后读到的来源凭据和revision必须来自独立进程的当前状态；不能以修改SQL、重造状态文件、改时钟或伪造接口回包制造冲突
- 原消息ID仅作为观察标识，生产来源键/target/导入记录才作为去重依据；已完成唯一正文和拒收原文保持字节一致
- R054/061仅覆盖实际管理员API状态、真实生产poll进度及恢复后的来源认证错误；不据此声称完整管理页、分页非空cursor、60秒间隔或限流退避/实际延迟展示已证明
- R062仅覆盖单源active到draining及原有积压，不冒充两个来源完整替换/MX切换；通知并发、两类独立云离线与公网TCP25仍由各自案例验收
- R058仅覆盖生产poll导入记录、完成去重、未完成原文跨冷恢复及当前来源回读；并发/重复/乱序Webhook和确认丢失矩阵仍由其他案例证明
- 只读来源状态收集的 observation_completed 不等于条款通过，结果 passed 必须为 null、requirement_passes 为空；实际缺失保留天数、下次尝试或错误细节仍明确记录，不能用空页面断言补足 R054/R061
- 另列的R061补充以同次真实渲染响应逐项核对18个精确标签和值，明确区分last_poll、last_attempt、实际轮询间隔、next_poll、retry_after、next_attempt、failure_count、错误类别、真实来源留存和当前来源身份；旧八阶段与旧observer的原证据界限保持
- restored-auth自然401时cloud_check为authentication-failed而本地观察仍保留；较旧PG快照只要求身份、稳定last_success与尝试/失败计数单调，不强制可变deadline等于旧值；过去或null的next_poll原样显示并记未来退避未观察gap，不补造或追加刷新
- 新helper的passed仍为null、requirement_passes为空，精确比对或observation_completed不等于整条PASS；真实429继续使用既有T102证据，不在此制造429或触发取信，轮询间隔不冒充投递延迟；R054完整历史和R062双来源替换缺口不因补充观察关闭

反例与故障路径：

- 空来源、空数据库或没有实际原文时不得声称非空冷恢复通过
- 旧凭据401、当前来源revision冲突都不能被恢复快照覆盖或伪报公网就绪
- Core超时保持不确定现场，禁止终止后盲目重放apply；不得删除未完成原件或清空Sources来绕过来源保留保护

清理：

- 保留实际source reservation、未完成消息与备份证据，不以删来源作为清理；由owner最后正常Core stop全工作区
- 确认精确VM/daemon零running后，仅按原PID/starttime/exe/cmdline停止本轮独立relay；正常关机并核对完整宿主基线

执行入口：

```bash
python3 test-env/scripts/server-mail-source-restore-e2e.py --phase prepare --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state ACTUAL_PRIVATE_PHASE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --config-helper FROZEN_CONFIG_SERVICE_HELPER --anasd FROZEN_OFFICIAL_ANASD --relay FROZEN_PRODUCTION_RELAY
python3 test-env/scripts/server-mail-source-restore-e2e.py --phase drain --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state ACTUAL_PRIVATE_PHASE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --config-helper FROZEN_CONFIG_SERVICE_HELPER --anasd FROZEN_OFFICIAL_ANASD --relay FROZEN_PRODUCTION_RELAY
python3 test-env/scripts/server-mail-source-cold-e2e.py --phase capture-restore --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state ACTUAL_PRIVATE_PHASE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --config-helper FROZEN_CONFIG_SERVICE_HELPER --anasd FROZEN_OFFICIAL_ANASD --relay FROZEN_PRODUCTION_RELAY --source-runner FROZEN_SOURCE_RUNNER
python3 test-env/scripts/server-mail-source-restore-e2e.py --phase external-advance --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state ACTUAL_PRIVATE_PHASE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --config-helper FROZEN_CONFIG_SERVICE_HELPER --anasd FROZEN_OFFICIAL_ANASD --relay FROZEN_PRODUCTION_RELAY --cold-state ACTUAL_COLD_CAPTURE_STATE
python3 test-env/scripts/server-mail-source-cold-e2e.py --phase activate --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state ACTUAL_PRIVATE_PHASE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --config-helper FROZEN_CONFIG_SERVICE_HELPER --anasd FROZEN_OFFICIAL_ANASD --relay FROZEN_PRODUCTION_RELAY --source-runner FROZEN_SOURCE_RUNNER --cold-state ACTUAL_COLD_CAPTURE_STATE
python3 test-env/scripts/server-mail-source-restore-e2e.py --phase restored-auth --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state ACTUAL_PRIVATE_PHASE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --config-helper FROZEN_CONFIG_SERVICE_HELPER --anasd FROZEN_OFFICIAL_ANASD --relay FROZEN_PRODUCTION_RELAY --cold-state ACTUAL_ACTIVATED_COLD_STATE
python3 test-env/scripts/server-mail-source-restore-e2e.py --phase restored-conflict --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state ACTUAL_PRIVATE_PHASE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --config-helper FROZEN_CONFIG_SERVICE_HELPER --anasd FROZEN_OFFICIAL_ANASD --relay FROZEN_PRODUCTION_RELAY --cold-state ACTUAL_ACTIVATED_COLD_STATE
python3 test-env/scripts/server-mail-source-restore-e2e.py --phase relay-stop --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state ACTUAL_PRIVATE_PHASE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --config-helper FROZEN_CONFIG_SERVICE_HELPER --anasd FROZEN_OFFICIAL_ANASD --relay FROZEN_PRODUCTION_RELAY
node test-env/playwright/mail-source-status-observe.mjs ACTUAL_PRIVATE_SOURCE_STATUS_INPUT NEW_PRIVATE_BROWSER_OUTPUT
node test-env/playwright/mail-source-status-r061-observe.mjs saved ACTUAL_PRIVATE_R061_SAVED_INPUT NEW_PRIVATE_R061_SAVED_OUTPUT
node test-env/playwright/mail-source-status-r061-observe.mjs live ACTUAL_PRIVATE_R061_LIVE_INPUT NEW_PRIVATE_R061_LIVE_OUTPUT
node test-env/playwright/mail-source-status-r061-admin-capture.mjs ACTUAL_PRIVATE_LLNG_BROWSER_INPUT NEW_PRIVATE_MAIL_ONLY_CAPTURE_OUTPUT
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-source-restore-e2e.py --phase prepare --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state ACTUAL_PRIVATE_PHASE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --config-helper FROZEN_CONFIG_SERVICE_HELPER --anasd FROZEN_OFFICIAL_ANASD --relay FROZEN_PRODUCTION_RELAY
python3 test-env/scripts/server-mail-source-restore-e2e.py --phase drain --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state ACTUAL_PRIVATE_PHASE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --config-helper FROZEN_CONFIG_SERVICE_HELPER --anasd FROZEN_OFFICIAL_ANASD --relay FROZEN_PRODUCTION_RELAY
python3 test-env/scripts/server-mail-source-cold-e2e.py --phase capture-restore --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state ACTUAL_PRIVATE_PHASE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --config-helper FROZEN_CONFIG_SERVICE_HELPER --anasd FROZEN_OFFICIAL_ANASD --relay FROZEN_PRODUCTION_RELAY --source-runner FROZEN_SOURCE_RUNNER
python3 test-env/scripts/server-mail-source-restore-e2e.py --phase external-advance --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state ACTUAL_PRIVATE_PHASE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --config-helper FROZEN_CONFIG_SERVICE_HELPER --anasd FROZEN_OFFICIAL_ANASD --relay FROZEN_PRODUCTION_RELAY --cold-state ACTUAL_COLD_CAPTURE_STATE
python3 test-env/scripts/server-mail-source-cold-e2e.py --phase activate --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state ACTUAL_PRIVATE_PHASE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --config-helper FROZEN_CONFIG_SERVICE_HELPER --anasd FROZEN_OFFICIAL_ANASD --relay FROZEN_PRODUCTION_RELAY --source-runner FROZEN_SOURCE_RUNNER --cold-state ACTUAL_COLD_CAPTURE_STATE
python3 test-env/scripts/server-mail-source-restore-e2e.py --phase restored-auth --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state ACTUAL_PRIVATE_PHASE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --config-helper FROZEN_CONFIG_SERVICE_HELPER --anasd FROZEN_OFFICIAL_ANASD --relay FROZEN_PRODUCTION_RELAY --cold-state ACTUAL_ACTIVATED_COLD_STATE
python3 test-env/scripts/server-mail-source-restore-e2e.py --phase restored-conflict --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state ACTUAL_PRIVATE_PHASE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --config-helper FROZEN_CONFIG_SERVICE_HELPER --anasd FROZEN_OFFICIAL_ANASD --relay FROZEN_PRODUCTION_RELAY --cold-state ACTUAL_ACTIVATED_COLD_STATE
python3 test-env/scripts/server-mail-source-restore-e2e.py --phase relay-stop --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state ACTUAL_PRIVATE_PHASE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --config-helper FROZEN_CONFIG_SERVICE_HELPER --anasd FROZEN_OFFICIAL_ANASD --relay FROZEN_PRODUCTION_RELAY
node test-env/playwright/mail-source-status-observe.mjs ACTUAL_PRIVATE_SOURCE_STATUS_INPUT NEW_PRIVATE_BROWSER_OUTPUT
node test-env/playwright/mail-source-status-r061-observe.mjs saved ACTUAL_PRIVATE_R061_SAVED_INPUT NEW_PRIVATE_R061_SAVED_OUTPUT
node test-env/playwright/mail-source-status-r061-observe.mjs live ACTUAL_PRIVATE_R061_LIVE_INPUT NEW_PRIVATE_R061_LIVE_OUTPUT
node test-env/playwright/mail-source-status-r061-admin-capture.mjs ACTUAL_PRIVATE_LLNG_BROWSER_INPUT NEW_PRIVATE_MAIL_ONLY_CAPTURE_OUTPUT
```

## `MAILMOD-T-101` 正式默认及发件域直投的实际 MX 查询、TCP25、机会式 TLS 与明文

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-069`
- 需求复核摘要：`sha256:6d6f0661f86c170d3c07ed80192b46f3a221db3a47d1ae364f85c026c121e99c`
- 实现复核摘要：`sha256:a8d8ef2db4ec521133b13744bd3472e9587f5f1edc575d056974d72790b77757`
- Fixture：已授权独立 QEMU guest 中当前正式 Core、Mail、真实 IAM/Samba/PostgreSQL 与正常原生 DMS；官方独立 anasd 制品；owner-only 私有输入
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`、`browser`
- Oracle 来源：`api`、`database`、`filesystem`、`network`、`runtime`、`ui`
- 有效性证明：`counterexample`
- 有效性证据：实际原生DMS解析受控MX并走TCP25，分别遇到未受信证书与不提供TLS的真实SMTP端点，验证明确direct路径的区别；不使用公网DNS改写或模拟Core配置成功。
- 超时：`90m`
- 敏感数据：真实 Cookie、人员密码、service token 与合成 SMTP 密码仅写入 0700/0600 私有证据；公开结果不含凭据原值或其摘要

前置条件：

- 由唯一 runtime owner 控制新建隔离 VM，显式固定 VM ID、原始 hard deadline、fixture SHA、Docker socket/data-root、工作区、镜像与 Core/Mail/helper/anasd 制品；旧 VM 不能延长租约
- 只使用 nan.hlong.wang 下本轮合成人员与独立私有目录；初始和结束核对所有 required health、真实 ELF、精确挂载与空原生队列
- 保存完整原配置、strong ETag、Secret set/unset 与必要私有原值；每次写入或恢复前重新比较最后已确认归属，未知写入或结果不明不得覆盖
- Core 生命周期采用原正常 timeout，进入前预留清理时间；超时/不明配置提交保留现场并要求 owner 检查，不用杀外层命令宣称事务已结束
- 只在独立guest的精确自有DMS网络操作；全部bridge成员属于本轮，原容器resolver仅指向Docker DNS，目标均为controlled.invalid及本轮私有bridge地址
- 不得修改宿主resolver、公共DNS、物理宿主端口/防火墙；只对精确DMS的resolv.conf按inode/bytes/mode/owner完整前像作临时修改
- 每次已知成功的前向Core apply及原健康检查之后，用原有效Go会话经真实signed start、无旧RC Cookie的匿名begin和原b008 capture取得当前授权代数的正常原生凭据；不是失败RPC后的自动重试。每例两次各额外360秒，总准入4650秒=原3780+原90 transport+新增capture720+TLS只读查询60；原90m、原阶段和finally恢复预算保持。 当前DMS原生TLS路径按实际smtpd_tls_chain_files严格解析私钥、证书两个不同规范绝对路径；字段为空才保留旧参数路径。非空未知布局拒绝，原系统CA、准确主机名、TLS版本和公私钥加载检查保持；每次额外查询30秒，两例均保守预留两次。

执行步骤：

- 通过正常受保护ConfigService明确保存默认direct且无上游Secret，经Core正常apply并回读native transport/TLS/AUTH与持久路由
- 在精确DMS内运行临时DNS，仅为受控域回答MX和唯一A，其他名字转发该容器原Docker DNS；在该DMS唯一私有bridge网关TCP25启动只接受已知DMS地址与合成信封的SMTP收件端
- 实际OAuth/TLS提交一封邮件，要求原生DMS实际查询MX/A后连接TCP25；对端提供未受信且hostname不匹配的证书，direct may路径实际协商TLS并接受唯一原文
- 正常配置默认verified SMTP并给nan.hlong.wang设置direct发件域覆盖，重新实际投递到不宣告STARTTLS的TCP25收件端，允许明文且不使用上游AUTH；备用默认中继不得记录接受或失败事件
- 精确核对实际信封/正文/唯一接受与空队列；先CAS恢复容器resolver的原bytes/inode/mode/owner，再停止精确临时DNS/SMTP
- finally经同一受保护API恢复原完整配置与Secret set/unset/原字节，正常apply健康并停止本轮精确daemon/peer

可观察断言：

- 必须观测实际MX和A查询、TCP25连接、正确native默认/域覆盖路由与恰一封接收；仅postconf配置文本不能作为投递通过
- direct路径机会式TLS不强制上游证书验证，对方不支持STARTTLS允许明文且不发送AUTH；第三方SMTP的verify验证规则保持原值
- 备用默认peer的空事件只证明无记录到的接受或失败，不推断从未建立TCP连接
- 原resolver必须先完整恢复才停临时DNS；容器ID/image、inode或原像变化禁止盲复原
- 本项证明真实本地native直投链；不声称公网可达、IP信誉、外部供应商或完整公网启用通过，指南/权限/队列与结果规则需合并各自证据
- 新授权须与原实际会话、人员、邮箱、Roundcube key、默认地址及username一致且当前授权代数匹配；之后原HTTP200及四身份字段的refresh断言完整执行。原browser Cookie和captured_at不改，产品epoch拒绝不改；public/RPC原响应在断言前只落0600私有证据，未知结果交owner检查且不重放。

反例与故障路径：

- 错路由、重复收件、正文/信封不符、上游AUTH、DNS错误或有残留队列均失败
- 未知Core/配置事务或非本轮resolver变化时保留证据并停止自动写入，不能删除队列换取通过

清理：

- 先对精确容器resolver做最后归属CAS并恢复原字节/owner/mode/inode，再停准确进程
- 未知配置提交交owner检查；已知事务按完整last-owned preimage恢复原ConfigService与Secret并正常apply，最后正常关闭隔离scope

执行入口：

```bash
python3 test-env/scripts/server-mail-direct-mx-e2e.py --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state FRESH_NATIVE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --anasd FROZEN_OFFICIAL_ANASD --outbound-helper FROZEN_T098_DRIVER
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-direct-mx-e2e.py --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state FRESH_NATIVE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --anasd FROZEN_OFFICIAL_ANASD --outbound-helper FROZEN_T098_DRIVER
```

## `MAILMOD-T-102` 来源限流的真实 PostgreSQL/TLS 跨进程退避与安全状态显示子集

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-054`、`MAILMOD-R-061`
- 需求复核摘要：`sha256:2090cca23c0e33146df1be4d56fd9fe13592fa0df24829e98a336ede54c842db`
- 实现复核摘要：`sha256:1ca322a6ceb3659f4049755a8d721fb5a8913549dd863f5ea032cceacb353d31`
- Fixture：独立自有 VM 的专用 PostgreSQL 测试数据库、冻结 Linux 测试 ELF、实际 TLS 故障源；受控浏览器另列为界面组件证据
- 目标能力：`ssh`、`database`、`filesystem`、`https`、`browser`
- Oracle 来源：`api`、`database`、`network`、`runtime`、`ui`
- 有效性证明：`counterexample`
- 有效性证据：实际TLS429与三个独立进程的真实时间/PG截止对照；另以无效Retry-After、失配generation和不可信错误文本反例检验门禁。原生收发与公网条件不由此替代。
- 超时：`10m`
- 敏感数据：数据库DSN和测试认证值只在0700/0600私有输入/证据中；公开记录不含凭据原值或摘要

前置条件：

- 完整源码与测试 ELF 摘要绑定本次产品，不复用旧代码摘要；唯一 runtime owner 在有足够原预算的自有 VM 执行
- MAIL_STORE_TEST_CONFIG 为 0600 私有 JSON DSN，仅指向独立 anas_mail_model_1025 测试数据库和专用随机角色；数据库名/角色前像必须确认不存在，拒绝触碰正式 Mail/Roundcube 数据库
- v29→v30 专用升级分支必须另设 MAIL_INGRESS_RETRY_UPGRADE=1，并按本轮合同串行使用重新创建、没有 mail schema 的同名专属 anas_mail_model_1025 测试数据库；前一阶段全部进程正常结束并精确清理后才能重建，不得直接复用已迁移schema或触碰其他数据库。每个必需函数必须实际PASS且无SKIP，随后核对迁移版本与行数均为30。
- MAIL_RETRY_EVIDENCE_DIR 为独立0700目录；保留所有真实失败，Go测试skip或未提供数据库不得算真实PG通过
- 不修改生产轮询间隔、Retry-After截止或数据库时钟来通过跨进程案例；策略/CAS测试中的受控数据库时点与自然等待实测分开记载
- 登记命令使用官方目录支持的go/node入口；执行前必须按上述私有文件契约设置MAIL_STORE_TEST_CONFIG/MAIL_RETRY_EVIDENCE_DIR。已执行的浏览器6项定向筛选及其他未执行项在原始证据中逐项标记，不因登记整文件命令声称全部已执行。

执行步骤：

- 应用追加式迁移，验证连续失败60/120/240/480/900秒退避、并发claim门禁、成功后恢复和generation隔离
- 在独立无schema测试数据库建立完整v29和已有poll lease/cursor/revision/error；正常升级到v30后原字段逐项相等，新字段为0/null，活跃lease不可抢，重复迁移不改状态
- 对实际TLS来源返回429，生产Consumer.Poll和SourceClient将截止写入真实PostgreSQL；第一个Consumer进程正常退出
- 以同一冻结ELF启动新进程，验证Poll、Status和通知唤醒均不能在持久截止前发出额外HTTP请求；来源generation变化不能继承游标或绕过门禁
- 启动第三个Consumer进程自然等待原60秒故障退避后恢复；独立TLS端记录请求次数和真实时间差，PG记录两次实际开始轮询的间隔
- 分别验证Retry-After秒/HTTP日期/非法/歧义/超范围输入、全请求族限流及数据库不可用拒绝联系来源；这些HTTP组件结果不冒充完整部署或公网收发
- 受控浏览器核对实际来源留存与草稿的区别、轮询和任务截止、实际轮询间隔、安全错误分类、缺值未知和限流期间本地观测；正式来源卡片另与T100真实API/UI证据组合

可观察断言：

- 真正的三个独立Consumer进程与PostgreSQL证明截止跨进程保留，通知或状态刷新不能绕过HTTP429；恢复请求须等原故障间隔而非缩短计时
- 健康轮询仍沿用60秒；展示的last_interval_seconds是两次真实开始轮询的间隔，不是邮件投递延迟
- error_counts、poll_error、route_error仅返回允许的分类及unknown-error；不回显消息、地址、凭据或原始远程错误
- 只读状态首次429后尽量读取已提交的截止；复读失败保留同一请求已有真实本地观测，不从页面时钟伪造截止
- 该案例的Native入口使用无邮件任务夹具，仅证明来源调度/请求/PG；完整原生交付、冷恢复与公网验收各用其真实证据

反例与故障路径：

- 同一来源更短的截止、失配generation、重复通知、重启或Status请求不得提前访问来源
- 缺少数据库配置而skip、只创建TLS服务器或只编译ELF不能记为实际通过
- 来源不可用、缺失、已过期、认证失败与限流必须区分；未知类别和不可信文本不泄露

清理：

- 各Consumer进程协作式取消并正常退出；不按进程名杀进程
- 已确认无未知测试事务后精确删除本次数据库与角色，核对原数据库/角色清单；正常释放自有VM并核对完整宿主基线

执行入口：

```bash
go test ./modules/mail/store -count=1 -timeout=4m -run '^TestPostgreSQL(IngressPollBackoffIsDurable|Ingress429DeadlineIsMonotonicAndGenerationBound|IngressStatusExposesOnlySafeErrorCounts|SourceRetryAcrossProcesses)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressRetryUpgradeFromV29$'
go test ./modules/mail/ingress -count=1 -timeout=2m -run '^TestSource(RetryAfterDeadlineValidation|HTTP429BlocksAllRequestsAndRecreatedClient|RetryReadFailureDoesNotContactRemote|FailureClassesRemainDistinct|PollWakeCannotShortenBackoff)$'
go test ./modules/mail/service -count=1 -timeout=2m -run '^TestIngressRateLimitRefreshPreservesObservedLocalStatus$'
node test-env/playwright/mail-setup-ui.test.mjs
```

有效性验证入口：

```bash
go test ./modules/mail/store -count=1 -timeout=4m -run '^TestPostgreSQL(IngressPollBackoffIsDurable|Ingress429DeadlineIsMonotonicAndGenerationBound|IngressStatusExposesOnlySafeErrorCounts|SourceRetryAcrossProcesses)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressRetryUpgradeFromV29$'
go test ./modules/mail/ingress -count=1 -timeout=2m -run '^TestSource(RetryAfterDeadlineValidation|HTTP429BlocksAllRequestsAndRecreatedClient|RetryReadFailureDoesNotContactRemote|FailureClassesRemainDistinct|PollWakeCannotShortenBackoff)$'
go test ./modules/mail/service -count=1 -timeout=2m -run '^TestIngressRateLimitRefreshPreservesObservedLocalStatus$'
node test-env/playwright/mail-setup-ui.test.mjs
```

## `MAILMOD-T-103` Mail只读Hook公开结构校验与完整凭据解析边界回归

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-038`、`MAILMOD-R-046`、`MAILMOD-R-064`
- 需求复核摘要：`sha256:c4b677466f74429d53d407f6e53de9ef3f823519f424128232aaffb70b1d8fd2`
- 实现复核摘要：`sha256:fc2ad34490141aafc20e7f120dbfa75894f38981293ea9c04304212eb17725b7`
- Fixture：当前冻结源码；无敏感环境值且Secrets为空的实际Hook请求，以及独立完整部署/恢复请求；真实Core管理API另由T098/T099/T100验收
- 目标能力：`go`、`filesystem`、`process`
- Oracle 来源：`runtime`、`filesystem`
- 有效性证明：`counterexample`
- 有效性证据：合法公开配置在原冻结Hook的无Secret validate中实际失败；新回归同时约束公开校验成功、非法结构拒绝和完整私有阶段缺凭据拒绝。真实管理API失败与修复后验收各自留证。
- 超时：`5m`
- 敏感数据：使用测试内私有输入；断言、日志及诊断不输出凭据值或其摘要，公开校验请求不携带Secret。

前置条件：

- Core validate ABI继续删除敏感环境值并传空Secrets，不扩大权限，也不注入占位凭据或伪造capabilities
- 三个新增测试文件及完整Parse调用点与当前制品源码绑定；原冻结Hook反例和实际T098/T099失败保留
- 仅本地组件/Hook契约回归，不把允许保存公开结构当作秘密已提交、部署已应用、来源已启用或公网收发已通过

执行步骤：

- 向只读validate传入无配置、直接发送以及合法认证SMTP公开路由；在不提供或补造密码时验证公开结构校验
- 校验合法来源描述及标识引用、来源身份与域路由约束、active/draining容量约束；不解析或制造私有来源认证材料
- 对非法路由、来源标识/地址/域/容量等反例保持原公开约束
- 分别调用完整SMTP/source解析和calculate/render_env/runtime_restore路径；对于需认证的中继或来源，缺失其必需凭据仍失败；直接发送保留不要求上游凭据的规则
- 结合实际冻结旧Hook的公开合法配置拒绝反例与修复后的相同输入验证边界修复；正常Core/API和后续部署使用原实际E2E断言补证
- 只读validate同时收到直接收件声明（native_inbound receiving_mode=direct）与云来源时拒绝；同一直接收件声明在无云来源时仍通过

可观察断言：

- validate仅校验公开结构、标识引用和相关约束，不因按ABI缺少Secret而拒绝合法公开配置
- 公开解析结果没有制造认证值；完整Parse/ParseSources及私有部署路径继续要求所选中继或来源实际必需的完整凭据
- 原ID/generation/origin/domain、路由与容量边界保持，不能为通过合法配置而放宽非法配置
- Core秘密隔离、原HTTP/retry/TLS逻辑及E2E验收断言保持；此组件PASS不表示完整来源或公网就绪

反例与故障路径：

- 非法公开路由或来源描述仍明确拒绝
- 需要认证的中继或来源缺少必需Secret时，calculate/render_env/runtime_restore及完整解析仍拒绝
- 不能在validate使用假的占位密码、读取秘密或更改Core权限来通过测试
- 直接收件声明与云来源并存时validate拒绝，配置事务不能保存calculate必然拒绝的组合

清理：

- 仅清理本测试创建的临时目录及子进程，保持工作树既有改动和暂存区
- 不操作远端scope、宿主Docker、DNS或真实服务凭据

执行入口：

```bash
go test ./modules/mail/smtpconfig ./modules/mail/ingress ./modules/mail/hook -count=1 -timeout=5m -run '^Test(PublicRoutingValidation|PublicSourceValidation|HookValidateABIRequiresOnlyPublicConfiguration|HookValidateRejectsDirectDeclarationWithCloudSources|HookPrivatePhasesStillRequireCompleteManagedInputs)'
```

有效性验证入口：

```bash
go test ./modules/mail/smtpconfig ./modules/mail/ingress ./modules/mail/hook -count=1 -timeout=5m -run '^Test(PublicRoutingValidation|PublicSourceValidation|HookValidateABIRequiresOnlyPublicConfiguration|HookValidateRejectsDirectDeclarationWithCloudSources|HookPrivatePhasesStillRequireCompleteManagedInputs)'
```

## `MAILMOD-T-104` 原生DMS重建容器的持久空队列与严格镜像初始形态回归

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-038`、`MAILMOD-R-047`
- 需求复核摘要：`sha256:77fcfba80717fc9419940d09f8d4a8d49d2ffe793d34b874908f16cad2d18374`
- 实现复核摘要：`sha256:8d2fca6278ed1877a7b3028861c72b49ae1b8f18f7c2fcca3d690605fd1a4178`
- Fixture：实际冻结DMS镜像OCI层和挂载/启动顺序已只读取证；临时文件系统复现既有public路由状态、完整持久Postfix队列与仅含空dev的0755镜像spool；不创建真实容器或改远端队列
- 目标能力：`go`、`filesystem`
- Oracle 来源：`filesystem`、`runtime`
- 有效性证明：`counterexample`
- 有效性证据：原冻结生产函数在实际镜像初始形态加完整空持久队列时明确ErrUnavailable；原配置恢复与合法alias均可通过。修复保留原拒绝函数，独立验证窄新增边界及原负例；原实机start_failed和历史日志限制保持。
- 超时：`2m`
- 敏感数据：仅合成测试SMTP输入；失败输出不打印凭据、native私有文件内容或其摘要。

前置条件：

- 以当前冻结outbound.go与新测试文件核对；原queuePending、原virginQueue及已有验收断言逐字保留
- 实际pinned镜像初始spool为0755真目录且唯一项dev也是0755空真目录，持久队列在upstream启动前独立存在；生产fix不移动、创建、删除或chmod队列
- 测试夹具显式恢复image/dev的0755以精确匹配镜像，不依赖进程umask；已知0077边界定向检查须与一般回归分别记录
- 原诊断首次非Linuxclosure缺helper的编译失败、以及旧missing-image行为新增假设FAIL原样保留；失败容器stderr未留存，不把本地反例说成原实例直接日志

执行步骤：

- 保存既有路由并构造已初始化、经完整检查为空的持久队列和实际镜像初始spool形态，原双根检查仍返回ErrUnavailable
- 以真实prepareOutbound调用应用新的认证SMTP路由，要求仅严格例外允许准备，公开路由状态与私有凭据边界正确，两个spool形态保持
- 加入七类实际消息队列文件，验证新例外拒绝、原ErrOutboundQueue保留，原文与所有native配置文件字节/mode不变；原路径仅凭据轮换仍可执行
- 检查25类缺失、部分初始化、链接、文件、未知条目、模式及读取/遍历权限异常，要求拒绝新例外且不改原配置
- 缺少旧路由、无状态目录及非两个不同根均不能取得新例外；明确原queuePending跳过缺失image根的既有行为未由本修复重定义

可观察断言：

- 只有已存在非空旧公开路由、原双根检查出错且原first-boot例外不适用时才可能调用新增准备分支
- 真实持久根及其必要队列目录必须完整、可读遍历、无消息和链接，镜像根必须精确0755且仅含0755空dev；任何未证实状态不能借新分支放行
- 非空队列时原pending=true路径完全不进入新增例外，不自动改投、释放或删除既有消息；失败时native文件与队列字节保持
- 原queuePending、首次初始化、队列API和Core生命周期行为不改；本例只验证原生准备子集，不声称真实SMTP/TLS、Core apply、恢复或整条要求通过
- 本地冻结反例与本修复通过各自留证，后续仍用正常重建制品执行原完整T098；既有T096证据按精确源码路径影响复核，不无理由重跑其完整矩阵

反例与故障路径：

- active/corrupt/deferred/hold/incoming/maildrop/saved非空均拒绝切换
- 持久根、队列子树、旧状态目录或image/dev的缺失/部分/链接/非目录/不可读遍历/未知额外条目均不得获得新例外
- 新例外不接受缺失image根；该情况下原通用queuePending的既有跳过行为另行保留，不把原诊断错误预期改写为历史PASS

清理：

- 只清理本测试临时目录；权限故障夹具恢复权限后由testing清理
- 不操作远端VM/容器、Core、DNS或真实队列；不修改原工作区暂存索引

执行入口：

```bash
go test ./modules/mail/dms -count=1 -timeout=120s -run '^TestOutboundRecreatedImage'
```

有效性验证入口：

```bash
go test ./modules/mail/dms -count=1 -timeout=120s -run '^TestOutboundRecreatedImage'
```

## `MAILMOD-T-105` 真实受管SMTP Secret的完整已交付MIME与同次原生日志观察

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-046`
- 需求复核摘要：`sha256:b9d7e529acafae60da32a094617698ce08f716fdeb607e8a2b3169ba96bdc7b2`
- 实现复核摘要：`sha256:98704303b9bb224a7627d860caa28c6f12f77c1260742bf0065a7aa99a4e916c`
- Fixture：独立自有QEMU guest中的正式Core/Mail/DMS、真实IAM与原生授权；冻结T098只复用正常受保护配置/Secret/TLS/恢复primitive；单路真实受控SMTP接收端保存完整DATA原字节
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`、`browser`
- Oracle 来源：`api`、`database`、`filesystem`、`network`、`runtime`
- 有效性证明：`counterexample`
- 有效性证据：实际SMTP DATA全字节及同次原生投递日志、ConfigService/Secret/Core/TLS正控共同判定。新增纯合同边界验证不能代替本案例实机执行。
- 超时：`90m`
- 敏感数据：实际合成SMTP Secret、AUTH表示、完整MIME和原生日志仅在0700/0600私有证据中处理；公开结果仅给计数/布尔，不输出凭据原值或独立凭据摘要。

前置条件：

- 仅唯一runtime owner控制新独立scope，显式固定VM、不可延长的原deadline、fixture和全部ELF/image/module/helper/peer SHA；不得复活已结束旧VM。
- 先确认前例已完成正常恢复、所有required health及空原生队列；fresh正常IAM/native state来自同一实际scope，输出遵守冻结父helper的scope/r098路径边界。
- 保留完整原ConfigService文档、strong ETag、Secret原set/unset及必要私有原值；未知写入/不明Core结果交owner，不盲目覆盖或重放。
- 测试runner保留父原4650秒保守准入并另加360秒观察为5010秒；owner还保留原fresh capture310秒和完整scope关闭1945秒（单列卸载前stop/controller导出），总剩余准入至少7265秒，临启动重新核对。原阶段/命令/finally timeout不缩短。
- 原生日志仅取精确DMS绑定的mail.log，Docker日志仅精确Go/DMS容器ID与其正式json-file记录；记录inode/原字节前像和UTC窗口，不扫描物理宿主其他服务或项目。
- owner从新bootstrap准确取得自有Docker daemon PID/start ticks；runner只读该进程身份/argv和实际日志配置，socket/data-root须匹配fixture，前后同一进程及配置原bytes不变。拒绝有限轮转、non-blocking与歧义/未知日志选项，不修改daemon配置。
- T098父脚本是不可变共享依赖，SHA256固定18c68392a7e6a06165e6dd85963d65e575fe4524289db95a08b05edc73e5508b，另由runner和owner在实际载入前核对；它仍只声明原T098案例，不改其源码/CASE标记或把它登记为T105新实现。

执行步骤：

- 经正常受保护ConfigService/managed Secret保存单一default STARTTLS配置并正常Core apply，核原生映射、准确系统CA/hostname与服务健康。
- 按冻结父helper正常signed start/begin/capture取得同一人员/会话/邮箱的当前原生凭据，执行原HTTP200与四身份字段refresh断言，不使用失败fallback或伪造票据。
- 冻结受控peer在正常启动前固定源码，只监听STARTTLS并拒绝临时451路径；实际OAuth SMTP提交一次，要求verified TLS/AUTH、正确正文信封、一次250接受与队列排空。
- peer对真实DATA同一去点填充buffer先以0600保存完整MIME，再记录实际长度与raw digest；独立读取该原件并与同次event/唯一投递绑定，不从客户端期望正文重建。
- 在restore重建前，对精确Go/DMS实例采集完整UTC时间窗Docker两流并与实际json-file记录逐字核对；native mail.log须保持原inode和前像、无截断/轮转，且出现本次Message-ID到queue再到status=sent的关联。
- 正常finally精确恢复完整原配置与Secret，服务健康且队列排空，停止精确peer和daemon；对已封口完整MIME、实际日志和公开HTTP在内存扫描本次实际SMTP密码及常见AUTH编码，保留原字节与检查结果。

可观察断言：

- 只执行一次实际单路STARTTLS/AUTH投递；不将复用helper标签计作重新执行T098双路矩阵、451或域覆盖案例。
- 完整MIME来自真实收到的DATA，长度/hash与同次受控事件一致，正文/信封/唯一接受及队列约束保持；只检查摘要或预期正文不算完整邮件秘密边界证据。
- Docker身份、Created/StartedAt、日志driver/path及前后实例保持；CLI两流与关闭时间窗实际记录一致。合法空Go日志如实记零，但不能替代DMS本次投递关联见证。 容器空LogConfig本身不构成完整性证明，必须同时核对精确自有daemon的实际日志默认来源。
- 缺失、轮转、截断、超限、读取失败、实例变化或缺少同次投递见证均使观察不完整，不能把它们算作零匹配PASS。
- 本次实际受管SMTP密码及其常见认证编码在规定的完整MIME/日志/公开响应中匹配计数为0；故意含密的授权private输入和Secret回读不冒充公开泄漏面。
- 原Config/Secret set或unset/必要原字节精确恢复，所需服务健康、队列排空、peer/daemon正常停止；所有此前FAIL与未保存的历史字节仍保留。
- 本例仅证明本次兼容SMTP凭据和明确窗口，须合并既有其他Secret类别/TLS/失效/权限证据评价R046；不声称公网provider授权、全宿主全时间日志扫描或整体Module验收通过。

反例与故障路径：

- 额外或重复提交/接受、错误路由、认证/证书/正文/信封异常、非空队列均失败。
- 实际Secret字面或认证编码出现于规定公开面时失败；仅报告安全分类和计数，原始内容保留在私有证据。
- 日志或MIME完整性无法证明时标观察不完整并正常恢复，不删日志、队列或邮件原件掩盖结果。
- 未知Core/配置事务或非本轮状态变化时停止自动写入并要求唯一owner检查，不自动重试。

清理：

- 通过原受保护CAS/Secret路径精确恢复原public文档与Secret状态，正常Core apply、健康和空队列核对；未知事务保留现场交owner。
- 按精确container ID/image、PID/starttime/exe/cmdline正常停止本轮peer和daemon，私有完整MIME/日志先封口导出。
- 最后由唯一owner正常Core stop、Btrfs/loop/tunnel清理、release、wait55及完整宿主基线核对，不延租或直接强杀。

执行入口：

```bash
python3 test-env/scripts/server-mail-secret-observation-e2e.py --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state FRESH_NATIVE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --anasd FROZEN_OFFICIAL_ANASD --outbound-helper FROZEN_T098_DRIVER --observation-peer FROZEN_OBSERVATION_PEER --docker-daemon-pid OWNED_DAEMON_PID --docker-daemon-start-ticks OWNED_DAEMON_START_TICKS
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-secret-observation-e2e.py --fixture OWNED_FORMAL_FIXTURE --fixture-sha256 FROZEN_FIXTURE_SHA256 --expected-vm-id OWNED_VM_ID --hard-deadline-utc ORIGINAL_OWNER_DEADLINE --state FRESH_NATIVE_STATE --output NEW_PRIVATE_OUTPUT --helper FROZEN_ACTUAL_REPLAY_HELPER --anasd FROZEN_OFFICIAL_ANASD --outbound-helper FROZEN_T098_DRIVER --observation-peer FROZEN_OBSERVATION_PEER --docker-daemon-pid OWNED_DAEMON_PID --docker-daemon-start-ticks OWNED_DAEMON_START_TICKS
```

## `MAILMOD-T-106` 来源故障历史的追加迁移、租约事务、受信清理原因与受控界面子集

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-054`
- 需求复核摘要：`sha256:68e0d5e24094424989b6531ca728b5a95113511bbce5cfa03f6de271b615f607`
- 实现复核摘要：`sha256:6a476ee8d829283c73ac76a46a6a7cc83fad58b0bf64d2727d256d4a96ba6efd`
- Fixture：冻结的 schema31 候选、独立 PostgreSQL 测试数据库、临时文件系统来源回执、受控 Worker/R2 与 HTTP 响应、实际 setup DOM 的合成 API；不包含正常部署或真实来源页面及冷恢复场景
- 目标能力：`go`、`database`、`filesystem`、`process`、`browser`
- Oracle 来源：`api`、`database`、`filesystem`、`runtime`、`ui`
- 有效性证明：`counterexample`
- 有效性证据：严格字段/身份/时间反例，旧lease与迟到成功、history事务触发器失败、unknown ACK不重投、首次清理lost-ack与旧canonical记录，以及真实PG30→31全旧行对照；受控DOM/HTTP组件单独标记。没有正常部署/冷恢复runner或实际公网证明。
- 超时：`20m`
- 敏感数据：DSN及任何实际认证输入仅0600私有文件；公开结果不输出凭据值或值摘要。来源协议中的source/generation与公开构建摘要不冒充秘密证明。

前置条件：

- 经审查的 schema31 实现已正常应用并冻结完整实现与测试摘要；正式 Linux PG 测试 ELF 必须绑定同一源码，不能把仅编译当执行。当前实机仍使用各自冻结制品，禁止热改。
- MAIL_STORE_TEST_CONFIG 为 0600 私有 JSON DSN，只指向唯一 owner 新建的专属 anas_mail_model_1025 和随机角色；数据库/角色前像确认不存在，拒绝正式 Mail/Roundcube 或其他项目数据库。测试帮助函数的其他允许数据库名不扩大本例执行授权。
- 先执行专用 v30→v31 升级分支，必须同时设置 MAIL_INGRESS_OBSERVATION_UPGRADE=1，并确认专属数据库无 mail schema。若任何前阶段曾创建 schema，须在所有精确进程正常退出及事务结果明确后由 owner 串行清理重建专属库，不能跳过 fresh 条件。升级后两个新历史事务测试可在同一专属 v31 库串行运行。
- 三个必需 PG 函数必须逐项真实 PASS 且无 SKIP；缺少配置、缺升级 flag、SKIP 或未运行统一为 NOT_EXECUTED，不能记为 PG 或整例通过。
- 实际执行只筛选本例列出的新增函数。原七迁移矩阵、T102 旧 13 组、T011 自然分钟/429 测试、T099 和已完成场景不因登记同一文件而重跑或冒称已跑。
- 来源文件系统/Worker 的保留期分支使用受控 now 和存储夹具，重新打开 ledger 仅证明该组件保留决定；不是自然等待七天、生产来源部署或 OS/PostgreSQL 重启。PG deadline fixture 的受控时点不当作自然退避证据。
- 受控浏览器使用本机已安装的 Chrome 和已安装依赖；所有页面请求绑定合成 API，禁止写请求并核实际 DOM。它与处理器 httptest 均不替代正式服务/来源 API/UI；新 schema31 的正常部署、真实来源故障恢复、重启和冷恢复另由预留 T108 实现。

执行步骤：

- 验证新增迁移仅 append 第31项，原30个SQL与校验值逐字不变；安全查询参数在访问数据库前拒绝非法值。
- 以严格受控410响应验证 schema/source/generation/message/target八字段、大小/时间/额外字段/重复字段及路径绑定；只有认证metadata/raw的已持久原因可分类，普通404/410和旧无决定保持未知。
- 用 fake source/native/ledger 验证未知ACK及历史事务写失败后继续原确定性回执核对，不产生第二次native导入；区分真实HTTP429和本地截止等待。
- 以实际处理器和受控身份/存储依赖验证管理员前后复核、只读有界分页、撤权、非法查询和不可用结果，不回显原始错误并保留已有本地/来源观测。
- 在临时目录来源和Worker/R2夹具中将首次保留/容量清理原因与原持久意图一同保存；重复读取、重新打开及lost-ack恢复保留原决定，旧 canonical/无原因仍未知，未交付/aborted对象不得伪称保留到期。
- 在真实专属无schema数据库建立完整v30和活跃task/poll lease、cursor/revision、next_poll/retry_after与notice404；正常升级到v31后原表全部行和30校验值不变，新历史为空，原lease/截止仍有效，重复迁移不改新历史。
- 运行两个新真实PG历史事务函数，核相同source/generation/subject/stage与操作开始时间的恢复范围、旧lease拒绝、notice404独立分类、分页/重新打开连接保留记录，以及受控history触发器失败回滚phase而不跳过ACK。
- 仅运行新增Worker5组和新受控UI4组：保持原18状态行，按需读取历史、旧代际分页、固定安全类别/原因、缺值未知、撤权/故障清除历史且不擦除当前观测，并核八语言命名文案。

可观察断言：

- 新31不改原30迁移及任何已有行；迁移前历史明确未知，不从旧当前错误补造过去记录。
- 原lease/CAS拒绝不能写历史，历史故障/恢复与成功的原状态转换同事务；历史写失败回滚该本地转换，后续仍按原确定性DMS键及幂等ACK核对。
- 恢复只关闭同source+generation+subject+stage且早于本次操作开始的观察；排队、同phase和未知ACK均不冒充恢复，旧代际不计入当前代际。
- history采用原26类安全码，retention-window-elapsed/capacity-pressure为独立受信reason；plain410或对象缺失不能推断具体原因。本地retry gate不计为新增远端拒绝。
- 通知提示的404/410分类单列notice_error_counts，不混入邮件任务错误，也不把提示accepted当原生投递。
- 来源首次清理意图中的原因在lost-ack和组件重新打开后不重算；保留原ACK顺序、未交付保护及1024/2048容量界限。
- 数据库历史API只返回有界安全字段；来源/邮箱/消息/通知/队列的内部对象键、原文、任意错误文本和凭据不公开。
- 仅本例列出的组件/PG/受控UI子集可判定；正常schema31来源API/UI、部署、进程重启、非空冷备份恢复和公网收发未包含，不由本例或旧schema30 T100替代。

反例与故障路径：

- 缺少PG私有配置或升级flag、数据库已有schema或非专属库，必须不执行或失败，不能把SKIP记为PASS。
- 过期lease、并发迟到成功、不同generation/subject/stage、同phase queued/ACK未知不得擦除较新的或无关历史。
- 不匹配/不完整/超大/额外/重复/过早或未来typed410字段，不支持的原因及原始错误文本不得获得可信分类或被回显。
- 未确认交付、旧无决定、aborted、陌生target、未认证reader不得得到具体已交付清理原因。
- API撤权、重复参数、非法cursor、重复ID、未知coverage或存储不可用不能显示旧历史为本次新观察。

清理：

- 各测试只清理自己的临时目录、受控浏览器和本例专属数据；PG触发器/函数及source行按测试cleanup精确删除，保留所有原始失败。
- owner仅在所有精确测试进程正常结束、无未知事务后删除本例数据库/角色并核对原清单；不碰正式数据、宿主Docker服务或当前T100 scope。

执行入口：

```bash
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestIngressObservationAppendOnlyMigrationAndSafeInput$'
go test ./modules/mail/ingress -count=1 -timeout=2m -run '^TestSource(CopyFailureRequiresExactAuthenticatedItemShape|UnknownACKAndHistoryFailureReconcileWithoutNativeResubmit|ObservationSeparatesRemote429FromLocalRetryWait)$'
go test ./modules/mail/service -count=1 -timeout=2m -run '^TestIngressHistory(RequiresFreshAdministratorAndReadOnlyBoundedPage|KeepsFailureClassAndCurrentEvidenceSeparate)$'
go test ./modules/mail/cloudrelay -count=1 -timeout=2m -run '^TestSourceRetirement(ReasonSurvivesRestartAndBindsTarget|RecoveryDoesNotReclassifyLegacyOrPressure|RejectsInvalidIntentAndProtectsUnconfirmed|LegacyCanonicalEnvelopeBytes)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressObservationUpgradeFromV30$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressObservation(StatusNoticeAndGenerationHistory|TaskRecoveryDoesNotSkipACK)$'
npm run test:mail-source-history-worker
npm run test:mail-source-history-ui
```

有效性验证入口：

```bash
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestIngressObservationAppendOnlyMigrationAndSafeInput$'
go test ./modules/mail/ingress -count=1 -timeout=2m -run '^TestSource(CopyFailureRequiresExactAuthenticatedItemShape|UnknownACKAndHistoryFailureReconcileWithoutNativeResubmit|ObservationSeparatesRemote429FromLocalRetryWait)$'
go test ./modules/mail/service -count=1 -timeout=2m -run '^TestIngressHistory(RequiresFreshAdministratorAndReadOnlyBoundedPage|KeepsFailureClassAndCurrentEvidenceSeparate)$'
go test ./modules/mail/cloudrelay -count=1 -timeout=2m -run '^TestSourceRetirement(ReasonSurvivesRestartAndBindsTarget|RecoveryDoesNotReclassifyLegacyOrPressure|RejectsInvalidIntentAndProtectsUnconfirmed|LegacyCanonicalEnvelopeBytes)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressObservationUpgradeFromV30$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressObservation(StatusNoticeAndGenerationHistory|TaskRecoveryDoesNotSkipACK)$'
npm run test:mail-source-history-worker
npm run test:mail-source-history-ui
```

## `MAILMOD-T-109` 原最小能力下持久来源目录的重复启动及安全拒绝

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-048`、`MAILMOD-R-058`、`MAILMOD-R-062`
- 需求复核摘要：`sha256:860cc759676212cce6dea7f275e5710ad06c93a4f4f0523adfda9919a9a45a91`
- 实现复核摘要：`sha256:53944977c94a3aa6931be41a734e9bf515f26c9a864eb93c0a8ea9262600276b`
- Fixture：唯一owner的独立Linux VM；新建私有临时树及真实子进程mount namespace/chroot；仅执行固定生产prepareIngressStorage函数，不访问Core/Docker/数据库/邮件服务
- 目标能力：`go`、`filesystem`、`process`
- Oracle 来源：`filesystem`、`runtime`
- 有效性证明：`counterexample`
- 有效性证据：精确能力集下真实EPERM和旧函数负控；新函数首次/重复启动及六类拒绝反例；每子进程后父身份/cap/namespace和guard逐项回读。实际Linux执行与正常交叉编译分开。
- 超时：`7m`
- 敏感数据：本例不读取生产Secret或凭据。真实machine-id仅私有guard保存；公开报告只写身份匹配布尔值和公开构建摘要。

前置条件：

- 只在已授权、实际身份核实的anas-mail-lab独立VM中执行；owner写入0600/root所有的ingress-bootstrap-owner.json，绑定实际hostname、machine-id及本scope规范目录。没有guard或任何必需权限/namespace条件时为NOT_EXECUTED，不得将SKIP记为通过。
- MAIL_INGRESS_BOOTSTRAP_LINUX=1与MAIL_INGRESS_BOOTSTRAP_OWNER_GUARD只指向本VM guard。实际machine-id只保存在私有guard，不输出值或单独摘要。父进程不得改变自己的root、mount namespace或capabilities。
- 新旧两个Linux测试ELF均从同一完整冻结编译输入正常生成；仅原bootstrap_linux.go与已审修复版本不同，测试源码完全相同。交叉编译成功不算Linux执行。
- 本例完整420秒独立准入：stage/guard/hash120、旧负控60、新回归135、导出45、进程/临时树核对45、余量15。若紧接T100，则bootstrap之后真实剩余须至少13755秒，结束本例后再核T100原13335秒；不得缩短原超时或恢复收尾。
- 仅运行本例1顶层/8子例及指定旧源负控，不因同一Go包包含其他测试而重跑已完成案例。原运行失败、缺前提、未知结果和未执行必须分开保存。

执行步骤：

- 逐项核新旧ELF和完整源码摘要；owner建立guard、私有输出与临时树前像。
- 旧源码ELF仅运行TestIngressStorageBootstrapFormalCapabilities/restart-private-nonempty，guest45秒、owner60秒上限；要求child在真实无FOWNER能力下先观察chmod返回EPERM，再以明确产品断言失败退出1。缺setup-ready、SKIP、panic或timeout不能作为有效负控。
- 新源码ELF以guest120秒、owner135秒执行8子例；每个child独立unshare mount namespace并设private，仅在新树内chroot，再在锁定OS线程把effective/permitted精确设为CHOWN/DAC_OVERRIDE/SETUID/SETGID，inheritable为空。
- 核首次创建与带非空原文的既有0700/65532目录均能成功，并在同一子进程再次运行生产函数；原目录inode、owner、mode与保留原文不变。
- 核目标用户拥有的0770、sticky、setuid、setgid目录，以及symlink和regular-file均按原安全边界拒绝且不改该对象身份/模式/所有权。
- 每个child结束后核父进程capabilities、mount namespace、root身份及guard原字节不变；全部真实子例PASS且0SKIP才可判定回归通过。保留完整输出、正常清理临时树及精确进程后态。

可观察断言：

- 已私有持久目录不会因重复chmod所需FOWNER而阻止再次启动；没有给正式容器增加FOWNER、扩大capabilities或更改运行身份。
- 只有完整ModeDir|0700可略过chmod；异常权限和specialbits没有被Perm掩码误认成安全。原Chown与最终权限检查继续执行。
- 首次创建和重复启动最后均为真实目录0700/65532:65532；既有非空原文与inode保持。
- 旧源码负控必须真实到达产品断言并失败，编译失败或setup不足不计；新源码恰1顶层/8子例PASS、0SKIP。
- 父进程与宿主mount/capability边界不变；仅本scope新临时树有写操作，不更改受测Mail持久卷。
- 本例是Linux生产函数回归，不证明镜像部署、Core lifecycle、完整draining、冷备份恢复或公网路径。原T100八阶段及R054历史验收仍单独执行。

反例与故障路径：

- 非Linux、缺guard、guard身份/权限/host/scope不匹配、缺cap或namespace/chroot失败统一NOT_EXECUTED，不记PASS。
- 原0700且服务用户所有的目录上无FOWNER的chmod必须真实EPERM；否则不能认定测试重现了原能力边界。
- 非私有目录、specialbits、symlink或普通文件不能成功启动或被悄悄改变以绕过拒绝。
- 未知进程结果不得重跑；先核实际PID/start_ticks/ELF及临时树，保留全部原始失败。

清理：

- 仅在所有精确子进程已正常结束且结果明确后清理新建ingress-bootstrap-unit-*树；正常test.Cleanup失败必须记录。
- owner核对私有guard、output及本例临时树，导出完整原件；如进程结果未知先检查，不以重放或直接kill替代。VM正常收尾继续遵守原生命周期合同。

执行入口：

```bash
go test ./modules/mail/service -count=1 -timeout=120s -run '^TestIngressStorageBootstrapFormalCapabilities$'
```

有效性验证入口：

```bash
go test ./modules/mail/service -count=1 -timeout=120s -run '^TestIngressStorageBootstrapFormalCapabilities$'
```

## `MAILMOD-T-108` 真实来源认证故障及恢复历史、管理员实际页面与 schema31 非空冷恢复

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-054`
- 需求复核摘要：`sha256:68e0d5e24094424989b6531ca728b5a95113511bbce5cfa03f6de271b615f607`
- 实现复核摘要：`sha256:9ea89607dec7f98e164179101af55366bf59fc647d926711ba6a2844a2749f75`
- Fixture：唯一 owner 新建的独立 LLNG 完整环境、正常冻结 schema31 官方产品/镜像/包、实际 PostgreSQL Mail 数据、独立持久 cloudrelay、真实管理员会话及空 Btrfs 恢复目标；一封自有 clean 消息，不包含公网 Cloudflare 或旧 T100 八阶段全量验收
- 目标能力：`go`、`database`、`filesystem`、`process`、`network`、`browser`、`docker`、`btrfs`
- Oracle 来源：`api`、`database`、`filesystem`、`runtime`、`ui`
- 有效性证明：`fault-injection`
- 有效性证据：正常生产故障/恢复与真实 SQL31 历史和序列、正常只读管理员 API、两次实际 DOM 互证；非空 Core 冷恢复前后原行/全数据对照。source146与cold34原require结构保持，独审仅为静态验证，实际结果仍未执行。
- 超时：`224m30s`
- 敏感数据：实际 credentials、Secret、会话、原 MIME、SQL明细及 HTTP 原件仅0700/0600私有目录；公开只安全类别/计数/时间/布尔与公开制品 SHA，不输出凭据值或摘要。

前置条件：

- 四个经独审 runner 已由 root 正常应用到实际 tracked 路径：source FINAL_INPUTS_FROZEN=True、精确 observer SHA 与 cold 派生 source SHA 已绑定，原146/34 require及两浏览器字节保持。仍须正式登记、最终新scope fixture与唯一owner全链冻结并完成13470秒准入；源码守卫已解除不等于场景已授权或执行。
- 只能在全新独立 scope 执行；旧租期不延长、不复活。实际 bootstrap、正常制品/模块/镜像身份校验和通道准备结束后，唯一 owner 须在首次正常认证前确认原固定截止剩余至少13470秒，并逐阶段重核完整尾项。不得降低内层 timeout 或挪用恢复、导出、关闭预算。
- 真实 schema31 与正式来源存储可启动须有当轮实际证据；旧 schema30 T100、T106 组件或仅编译均不证明本例的实际部署和历史冷恢复。受限能力下的来源目录启动修复也不能仅凭源码认定已成功。
- 初始正常 LLNG/Portal/实际 native 管理员捕获必须满足原 TLS、服务健康、身份及邮箱归属检查；prepare 后及恢复目标启动后分别使用新的正常 Mail-only 管理员捕获，禁止伪造 cookie、签名或能力，禁止复用失效 native grant。
- 仅正常 ConfigService/Secret 强 CAS、实际私有读回与 Core lock/plan/render/apply 配置来源；真实 reader 撤销通过自有生产 relay 的明确正常 stop/config/start 完成，不改数据库制造认证故障。来源 UUID、generation、路由及 mailbox owner 全程准确绑定。
- 完整备份包括真实非空已完成邮件、历史表及 sequence。目标必须是正常初始化的独立空 Btrfs workspace。外部 source 保持在 Core 备份范围外；本例不推进其外部状态来替代原 T100 冲突保护矩阵。
- 第一故障及自然恢复各保留960秒，seal 恢复亦保留960秒；尊重既有最长900秒持久退避及正常60秒节奏，不重置 deadline、不修改时钟、不注入通知或额外 poll。
- 故障期 actual DOM 在 reader 仍撤销时采集。reader 恢复后到冷恢复前的静默段仅允许 DB-only history/只读 SQL；不得打开 setup 或 GET /api/ingress，因为它会形成真实 status 恢复记录。

执行步骤：

- prepare：正常受保护配置与 Secret、独立生产 relay/受管 TLS、正式 Core apply 和十项健康；投递一封 clean canary，证明实际来源写入、消费、确定性 native 完成/ACK、唯一 native 副本及零未完成任务。
- 正常新 Mail-only 管理员捕获后 seed-history：真实 reader 撤销，等待生产 poll/list 的认证失败并执行实际 status 检查；恢复 reader 后真实 status 与自然 poll 恢复只关闭匹配历史；再撤销 reader，形成独立未恢复 status episode。
- 首次实际 DOM：在第二次撤销仍生效时，正常进入 setup，保留自动真实 /api/ingress 响应与明确 history 读取；按同次真实响应逐项核11个历史字段、已恢复及未恢复状态和当前汇总。
- seal-history：正常恢复原 reader，按只读 SQL 等待自然 poll 恢复；保留未经过 status 成功的未恢复 episode。DB-only history 与原始 SQL 两次稳定核对全行、sequence、同来源 generation 与唯一已完成 native 消息。
- capture-restore：正常 Core plan/create(snapshot)/stop/verify，正常初始化空 Btrfs 目标并 dry-run/restore；任何目标服务启动前准确比对完整 config/lock/Secret/local-admins/data/userdata 字节、模式、owner 与对象清单。只有比对后才准备明确标记的 local module fixture view。
- activate：正常目标 prefix/network 绑定、lock/plan/render/apply 和十项健康；任何新 setup/status 页面前，直接读恢复后 PG，核历史全行、sequence、source generation、已完成消息及外部 source 路由与封存值完全一致。
- 正常新 Mail-only 管理员捕获后 restored-history：先使用 DB-only history API 精确比对安全投影及 limit=1 分页；未恢复 episode 与 sequence 必须尚未改变。随后第二次 actual DOM 正常 setup 的真实 status200 才允许关闭匹配 status episode。
- finish：消费第二次实际 DOM 证据，核仅预期目标 episode 的 recovered_at/recovery_stage 改变、其余所有旧列与计数/ID/sequence 不变；正常 Core stop、精确 relay SIGTERM/wait、专属 daemon finally 与完整 owner 关闭及宿主基线。

可观察断言：

- 全链来自实际生产来源、正常受保护配置/Secret、原生 Mail/PG、正常管理员身份及嵌入页面；无合成 HTTP、热改页面、伪造 capabilities 或直接 SQL 写入故障/历史。
- 第一真实认证故障形成持久记录，恢复只关闭同 source/generation/subject/stage 且操作开始顺序允许的 episode；第二次故障形成新未恢复 episode，不覆盖旧故障时间/计数。
- 普通认证失败只记录安全 source-authentication 类别，不推断 retention/capacity 原因；本例无真实429，retry deadline 的 null 必须按实际保持未知，不能补造 Retry-After。
- 故障页面与恢复页面共两次实际 DOM，11行标签与同次实际 API 字段、真实 timezone、恢复状态及当前汇总均逐值一致；不是只匹配标题存在，也不是旧受控 UI 截图。
- GET /api/ingress/history 只读数据库；静默区不调用可记录 status 的 /api/ingress。恢复后的首次有意 status200 才闭合预期未恢复状态，先后证据明确。
- 正常 schema31 非空冷备份/恢复保留全部历史行、sequence last_value/is_called、来源 UUID/generation、native 完成与 ACK/游标事实；启动前原文件与数据全量比较真实成立。
- 恢复后预期状态闭合之外，历史 ID、首次/末次观察、操作开始、计数、原因、原始类别及其他 episode 全部不变；无新 episode/sequence 或其他来源/代际被错误关闭。
- 来源与 relay 独立于 Core workspace，正常 Core 生命周期不修改外部来源；明确额外准备的 fixture view 不能冒充 Core 还原内容。
- 任何未知 Core/配置写/relay 身份或未恢复 reader 都必须留下 owner_inspection_required；原始失败和未执行后续完整保存，无盲目重放。
- 该案例仅为 R054 新持久历史真实链路的补证；不替代原 T100 八阶段、R061 全部状态要求、真实公网收发、自然留存期或来源受信 typed410 原因的实际部署验证。

反例与故障路径：

- 正式目录/owner pin 未冻结、实际 scope/fixture/产品/schema 不符或剩余完整预算不足：不执行，不把输入守卫失败记为功能PASS。
- 来源 UUID/generation/路由/owner 不符，reader 撤销未真实401，恢复未真实成功，或自然退避尚未到期：保持实际失败/未执行，不清 deadline。
- 静默期间发生额外 status 成功、历史/sequence 不稳定、迟到记录或目标状态提前闭合：不得声称精确恢复；留存实际原件定位。
- 备份不含全量 userdata、目标非空、任何字节/mode/owner 不符、外部 source 改变或 target image 不符：原断言失败。
- 分页重复或逆序、未知字段/原因、撤权、实际 DOM 与同次 API 不符、原凭据/任意错误回显：原断言失败且不得用旧画面代替。
- 恢复阶段未知 Core 操作、exact relay 身份丢失、原 reader 未恢复或正常 stop 未确认：保留人工/owner 检查，不强杀或重放。

清理：

- 原 phase 窗口内使用正常专属 daemon finally、实际 reader 恢复及精确 relay SIGTERM20；未知操作只留证交唯一 owner，不重放。
- finish480 内保留原 Core stop300 与 relay stop；此前独立完整 raw 导出300，之后原1405秒完整正常尾项不压缩。
- 只清理本 scope 原已授权对象，Btrfs 卸载/loop解绑、cleanup导出、精确隧道停止、release、wait55、宿主 full/protected 基线依原 owner 顺序完成；不影响宿主既有 Docker/其他项目。
- VM/QEMU/owner 已归零之后，再进行300秒物理报告导出及150秒本地归档完整性核对；此450秒不是延长 lease。

执行入口：

```bash
python3 test-env/scripts/server-mail-source-history-e2e.py --phase prepare --fixture "$MAIL_HISTORY_FIXTURE" --fixture-sha256 "$MAIL_HISTORY_FIXTURE_SHA256" --state "$MAIL_HISTORY_STATE" --output "$MAIL_HISTORY_OUTPUT" --helper "$MAIL_HISTORY_NATIVE_HELPER" --config-helper "$MAIL_HISTORY_CONFIG_HELPER" --anasd "$MAIL_HISTORY_ANASD" --relay "$MAIL_HISTORY_RELAY" --expected-vm-id "$MAIL_HISTORY_VM_ID" --hard-deadline-utc "$MAIL_HISTORY_DEADLINE_UTC"
node test-env/playwright/mail-source-history-admin-capture.mjs "$MAIL_HISTORY_LLNG_INPUT" "$MAIL_HISTORY_BROWSER_OUTPUT"
python3 test-env/scripts/server-mail-source-history-e2e.py --phase seed-history --fixture "$MAIL_HISTORY_FIXTURE" --fixture-sha256 "$MAIL_HISTORY_FIXTURE_SHA256" --state "$MAIL_HISTORY_STATE" --output "$MAIL_HISTORY_OUTPUT" --helper "$MAIL_HISTORY_NATIVE_HELPER" --config-helper "$MAIL_HISTORY_CONFIG_HELPER" --anasd "$MAIL_HISTORY_ANASD" --relay "$MAIL_HISTORY_RELAY" --expected-vm-id "$MAIL_HISTORY_VM_ID" --hard-deadline-utc "$MAIL_HISTORY_DEADLINE_UTC" --admin-browser "$MAIL_HISTORY_ADMIN_BROWSER"
node test-env/playwright/mail-source-history-actual-observe.mjs "$MAIL_HISTORY_FAULT_UI_INPUT" "$MAIL_HISTORY_FAULT_UI_OUTPUT"
python3 test-env/scripts/server-mail-source-history-e2e.py --phase seal-history --fixture "$MAIL_HISTORY_FIXTURE" --fixture-sha256 "$MAIL_HISTORY_FIXTURE_SHA256" --state "$MAIL_HISTORY_STATE" --output "$MAIL_HISTORY_OUTPUT" --helper "$MAIL_HISTORY_NATIVE_HELPER" --config-helper "$MAIL_HISTORY_CONFIG_HELPER" --anasd "$MAIL_HISTORY_ANASD" --relay "$MAIL_HISTORY_RELAY" --expected-vm-id "$MAIL_HISTORY_VM_ID" --hard-deadline-utc "$MAIL_HISTORY_DEADLINE_UTC" --admin-browser "$MAIL_HISTORY_ADMIN_BROWSER" --ui-result "$MAIL_HISTORY_FAULT_UI_RESULT"
python3 test-env/scripts/server-mail-source-history-cold-e2e.py --phase capture-restore --fixture "$MAIL_HISTORY_FIXTURE" --fixture-sha256 "$MAIL_HISTORY_FIXTURE_SHA256" --state "$MAIL_HISTORY_STATE" --output "$MAIL_HISTORY_OUTPUT" --helper "$MAIL_HISTORY_NATIVE_HELPER" --config-helper "$MAIL_HISTORY_CONFIG_HELPER" --anasd "$MAIL_HISTORY_ANASD" --relay "$MAIL_HISTORY_RELAY" --expected-vm-id "$MAIL_HISTORY_VM_ID" --hard-deadline-utc "$MAIL_HISTORY_DEADLINE_UTC" --source-runner "$MAIL_HISTORY_SOURCE_RUNNER"
python3 test-env/scripts/server-mail-source-history-cold-e2e.py --phase activate --fixture "$MAIL_HISTORY_FIXTURE" --fixture-sha256 "$MAIL_HISTORY_FIXTURE_SHA256" --state "$MAIL_HISTORY_STATE" --output "$MAIL_HISTORY_OUTPUT" --helper "$MAIL_HISTORY_NATIVE_HELPER" --config-helper "$MAIL_HISTORY_CONFIG_HELPER" --anasd "$MAIL_HISTORY_ANASD" --relay "$MAIL_HISTORY_RELAY" --expected-vm-id "$MAIL_HISTORY_VM_ID" --hard-deadline-utc "$MAIL_HISTORY_DEADLINE_UTC" --source-runner "$MAIL_HISTORY_SOURCE_RUNNER" --cold-state "$MAIL_HISTORY_COLD_STATE"
node test-env/playwright/mail-source-history-admin-capture.mjs "$MAIL_HISTORY_RESTORED_LLNG_INPUT" "$MAIL_HISTORY_RESTORED_BROWSER_OUTPUT"
python3 test-env/scripts/server-mail-source-history-e2e.py --phase restored-history --fixture "$MAIL_HISTORY_FIXTURE" --fixture-sha256 "$MAIL_HISTORY_FIXTURE_SHA256" --state "$MAIL_HISTORY_STATE" --output "$MAIL_HISTORY_OUTPUT" --helper "$MAIL_HISTORY_NATIVE_HELPER" --config-helper "$MAIL_HISTORY_CONFIG_HELPER" --anasd "$MAIL_HISTORY_ANASD" --relay "$MAIL_HISTORY_RELAY" --expected-vm-id "$MAIL_HISTORY_VM_ID" --hard-deadline-utc "$MAIL_HISTORY_DEADLINE_UTC" --admin-browser "$MAIL_HISTORY_RESTORED_ADMIN_BROWSER" --cold-state "$MAIL_HISTORY_COLD_STATE"
node test-env/playwright/mail-source-history-actual-observe.mjs "$MAIL_HISTORY_RECOVERED_UI_INPUT" "$MAIL_HISTORY_RECOVERED_UI_OUTPUT"
python3 test-env/scripts/server-mail-source-history-e2e.py --phase finish --fixture "$MAIL_HISTORY_FIXTURE" --fixture-sha256 "$MAIL_HISTORY_FIXTURE_SHA256" --state "$MAIL_HISTORY_STATE" --output "$MAIL_HISTORY_OUTPUT" --helper "$MAIL_HISTORY_NATIVE_HELPER" --config-helper "$MAIL_HISTORY_CONFIG_HELPER" --anasd "$MAIL_HISTORY_ANASD" --relay "$MAIL_HISTORY_RELAY" --expected-vm-id "$MAIL_HISTORY_VM_ID" --hard-deadline-utc "$MAIL_HISTORY_DEADLINE_UTC" --admin-browser "$MAIL_HISTORY_RESTORED_ADMIN_BROWSER" --cold-state "$MAIL_HISTORY_COLD_STATE" --ui-result "$MAIL_HISTORY_RECOVERED_UI_RESULT"
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-source-history-e2e.py --phase prepare --fixture "$MAIL_HISTORY_FIXTURE" --fixture-sha256 "$MAIL_HISTORY_FIXTURE_SHA256" --state "$MAIL_HISTORY_STATE" --output "$MAIL_HISTORY_OUTPUT" --helper "$MAIL_HISTORY_NATIVE_HELPER" --config-helper "$MAIL_HISTORY_CONFIG_HELPER" --anasd "$MAIL_HISTORY_ANASD" --relay "$MAIL_HISTORY_RELAY" --expected-vm-id "$MAIL_HISTORY_VM_ID" --hard-deadline-utc "$MAIL_HISTORY_DEADLINE_UTC"
node test-env/playwright/mail-source-history-admin-capture.mjs "$MAIL_HISTORY_LLNG_INPUT" "$MAIL_HISTORY_BROWSER_OUTPUT"
python3 test-env/scripts/server-mail-source-history-e2e.py --phase seed-history --fixture "$MAIL_HISTORY_FIXTURE" --fixture-sha256 "$MAIL_HISTORY_FIXTURE_SHA256" --state "$MAIL_HISTORY_STATE" --output "$MAIL_HISTORY_OUTPUT" --helper "$MAIL_HISTORY_NATIVE_HELPER" --config-helper "$MAIL_HISTORY_CONFIG_HELPER" --anasd "$MAIL_HISTORY_ANASD" --relay "$MAIL_HISTORY_RELAY" --expected-vm-id "$MAIL_HISTORY_VM_ID" --hard-deadline-utc "$MAIL_HISTORY_DEADLINE_UTC" --admin-browser "$MAIL_HISTORY_ADMIN_BROWSER"
node test-env/playwright/mail-source-history-actual-observe.mjs "$MAIL_HISTORY_FAULT_UI_INPUT" "$MAIL_HISTORY_FAULT_UI_OUTPUT"
python3 test-env/scripts/server-mail-source-history-e2e.py --phase seal-history --fixture "$MAIL_HISTORY_FIXTURE" --fixture-sha256 "$MAIL_HISTORY_FIXTURE_SHA256" --state "$MAIL_HISTORY_STATE" --output "$MAIL_HISTORY_OUTPUT" --helper "$MAIL_HISTORY_NATIVE_HELPER" --config-helper "$MAIL_HISTORY_CONFIG_HELPER" --anasd "$MAIL_HISTORY_ANASD" --relay "$MAIL_HISTORY_RELAY" --expected-vm-id "$MAIL_HISTORY_VM_ID" --hard-deadline-utc "$MAIL_HISTORY_DEADLINE_UTC" --admin-browser "$MAIL_HISTORY_ADMIN_BROWSER" --ui-result "$MAIL_HISTORY_FAULT_UI_RESULT"
python3 test-env/scripts/server-mail-source-history-cold-e2e.py --phase capture-restore --fixture "$MAIL_HISTORY_FIXTURE" --fixture-sha256 "$MAIL_HISTORY_FIXTURE_SHA256" --state "$MAIL_HISTORY_STATE" --output "$MAIL_HISTORY_OUTPUT" --helper "$MAIL_HISTORY_NATIVE_HELPER" --config-helper "$MAIL_HISTORY_CONFIG_HELPER" --anasd "$MAIL_HISTORY_ANASD" --relay "$MAIL_HISTORY_RELAY" --expected-vm-id "$MAIL_HISTORY_VM_ID" --hard-deadline-utc "$MAIL_HISTORY_DEADLINE_UTC" --source-runner "$MAIL_HISTORY_SOURCE_RUNNER"
python3 test-env/scripts/server-mail-source-history-cold-e2e.py --phase activate --fixture "$MAIL_HISTORY_FIXTURE" --fixture-sha256 "$MAIL_HISTORY_FIXTURE_SHA256" --state "$MAIL_HISTORY_STATE" --output "$MAIL_HISTORY_OUTPUT" --helper "$MAIL_HISTORY_NATIVE_HELPER" --config-helper "$MAIL_HISTORY_CONFIG_HELPER" --anasd "$MAIL_HISTORY_ANASD" --relay "$MAIL_HISTORY_RELAY" --expected-vm-id "$MAIL_HISTORY_VM_ID" --hard-deadline-utc "$MAIL_HISTORY_DEADLINE_UTC" --source-runner "$MAIL_HISTORY_SOURCE_RUNNER" --cold-state "$MAIL_HISTORY_COLD_STATE"
node test-env/playwright/mail-source-history-admin-capture.mjs "$MAIL_HISTORY_RESTORED_LLNG_INPUT" "$MAIL_HISTORY_RESTORED_BROWSER_OUTPUT"
python3 test-env/scripts/server-mail-source-history-e2e.py --phase restored-history --fixture "$MAIL_HISTORY_FIXTURE" --fixture-sha256 "$MAIL_HISTORY_FIXTURE_SHA256" --state "$MAIL_HISTORY_STATE" --output "$MAIL_HISTORY_OUTPUT" --helper "$MAIL_HISTORY_NATIVE_HELPER" --config-helper "$MAIL_HISTORY_CONFIG_HELPER" --anasd "$MAIL_HISTORY_ANASD" --relay "$MAIL_HISTORY_RELAY" --expected-vm-id "$MAIL_HISTORY_VM_ID" --hard-deadline-utc "$MAIL_HISTORY_DEADLINE_UTC" --admin-browser "$MAIL_HISTORY_RESTORED_ADMIN_BROWSER" --cold-state "$MAIL_HISTORY_COLD_STATE"
node test-env/playwright/mail-source-history-actual-observe.mjs "$MAIL_HISTORY_RECOVERED_UI_INPUT" "$MAIL_HISTORY_RECOVERED_UI_OUTPUT"
python3 test-env/scripts/server-mail-source-history-e2e.py --phase finish --fixture "$MAIL_HISTORY_FIXTURE" --fixture-sha256 "$MAIL_HISTORY_FIXTURE_SHA256" --state "$MAIL_HISTORY_STATE" --output "$MAIL_HISTORY_OUTPUT" --helper "$MAIL_HISTORY_NATIVE_HELPER" --config-helper "$MAIL_HISTORY_CONFIG_HELPER" --anasd "$MAIL_HISTORY_ANASD" --relay "$MAIL_HISTORY_RELAY" --expected-vm-id "$MAIL_HISTORY_VM_ID" --hard-deadline-utc "$MAIL_HISTORY_DEADLINE_UTC" --admin-browser "$MAIL_HISTORY_RESTORED_ADMIN_BROWSER" --cold-state "$MAIL_HISTORY_COLD_STATE" --ui-result "$MAIL_HISTORY_RECOVERED_UI_RESULT"
```

## `MAILMOD-T-107` 原生出站结果的严格解析、有界只读采集、追加迁移、事务汇总与受控界面子集

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-045`
- 需求复核摘要：`sha256:a7f03c86e714b636fa7511e863a2248f386eaf215c1ab62a3981a2e2fd03403c`
- 实现复核摘要：`sha256:84d6b0297ccef8ea35e3ab928ca2d27732a813b7d5a64d9f750a1a386c568294`
- Fixture：冻结 R045/schema32 候选；临时原生日志和私有文件系统元数据；真实受限HTTP/client组件；fake collector/store；每PG顶层独立新建 anas_mail_model_1025/专属role；实际setup DOM配合合成API。无正式SMTP或生产结果管道。
- 目标能力：`go`、`database`、`filesystem`、`process`、`browser`
- Oracle 来源：`api`、`database`、`filesystem`、`runtime`、`ui`
- 有效性证明：`counterexample`
- 有效性证据：原5 parser分阶段PASS；实际old-parser recipient负对照1top+2sub FAIL，新recipient+reader8top+26sub PASS；新backend5top+62sub、UI4PASS。真实PG三项尚待，合成日志/SQL时间/受控UI不当正式SMTP或自然重试证据。
- 超时：`30m`
- 敏感数据：DSN/role凭据仅0600私有输入。原生日志/签名cursor/私有state不打印；公开只安全类别、计数、时间与source/build摘要，绝不输出credential值或hash。

前置条件：

- 主源已整合独立审查后的R045完整实现并追加SQL32，原31SQL逐字和顺序保持。实际执行仍须正常冻结完整source/test、官方产品/镜像/包；当前R8仅使用历史冻结schema31，不将本例混入其预算或借其产品执行。
- 现有纯/受控结果按各自原源摘要和阶段引用，不为了登记重跑。旧5 parser组、随后8 reader/recipient组、5 backend组、4 controlled-UI分列；不能说最终所有函数在同一次源码上全部重新运行。
- MAIL_STORE_TEST_CONFIG为0600私有JSON {dsn:string}；仅sole owner创建的anas_mail_model_1025和本顶层独立随机role。三个顶层都要求fresh、mail schema不存在；每个结束后完整清理并重建，不共享升级后的库。
- 每PG必须设置MAIL_OUTBOUND_OBSERVATION_TEST=1；UpgradeFromV31另设置MAIL_OUTBOUND_OBSERVATION_UPGRADE=1。原数据库context90s、Go测试120s保持。缺配置、缺flag、SKIP或未执行不能当PASS。
- owner逐项核数据库/角色初始不存在、完整清单前后相等；不碰正式Mail/Roundcube库、宿主服务、R8实际工作区或其他项目。
- 测试中的lease过期SQL与历史时间、合成native日志和受控clock只证明组件事务，不是自然Postfix重试或真实日志轮转/进程恢复。
- 浏览器只用已有本机依赖和已安装Chrome，不安装/更新依赖、不访问外部站点；实际DOM的API是受控响应，不能代替新T110正式服务API/UI。
- package.json已登记test:mail-outbound-results-ui=node --test test-env/playwright/mail-outbound-results-ui.test.mjs；原4个受控实际DOM测试已有原始证据，不因登记重跑。所有digest由正常catalog generator生成。

执行步骤：

- 读取原生timestamp/program/recipient/native status/DSN，再有限解析actual peer wrapper；对嵌套host/code/quota和recipient伪造边界保持保守，未知layout显式gap。
- 临时日志验证source/segment/cursor签名和持久prefix、身份丢失/重启/替换/截断/改写、完整记录边界/200事件/256KiB/512MiB上限、私有权限和读失败；不调用队列命令。
- 严格HTTP/client组件核真实TLS身份、既有service授权、固定路径、参数/记录边界及不可信响应拒绝。
- 纯store/collector/API组件核精确batch契约、安全投影、单120s lease、25s工作/20s原生read、每60s仅一次fetch、不因HasMore或UI热循环；管理API只读PG并前后复核同一管理员。
- 第一fresh PG顶层从真实v31旧表/checksum/lease/cursor/history/sequence正常升级32，原数据不变、新观察为空、重复迁移无变化。
- 第二fresh PG顶层验证并发lease拒绝、精确cursor CAS、消费旧claim/过期lease fencing、相同事件重放无重复、同key不同payload事务回滚、失败保留stale记录及新source/segment显式gap。
- 第三fresh PG顶层验证7天与100000记录容量上限的实际SQL裁剪、retained-history-limit持久partial、partial/uncaught-up zero未知、采集失败不伪报新鲜0；这不是实际自然七天或无限去重账本。
- 受控浏览器4组验证明确按钮才发空body同源POST、20行实际DOM、安全枚举/缺值、partial/stale/has_more、account remaining/reset未知、原来源状态不受影响、八语言且语言切换不重复读。

可观察断言：

- 统计单位为保留的native result records，不能称独立邮件或收件人数；重复重试/换segment重读可能形成不同记录。
- 原生status/DSN和可信wrapper决定类别；不可信peer文字不能覆盖原生状态，不凭通用4xx/4.7.x/unknown推断额度或限流。上游明确报告与真实账户额度独立，remaining/reset保持unknown。
- 事件、cursor、coverage原子提交；过期/消费claim不能写状态；同source/segment/offset已保留payload冲突回滚整batch而不覆盖。
- 新source聚合不再计算旧source；新source/segment及普通observer restart有显式gap；未完整caught-up、读取失败或无成功记录不能显示绿色0。
- 清理只涉及诊断记录；原Postfix队列和SMTP提交完全不由collector驱动。裁剪后不冒充永远能核验旧已删payload。
- public summary不含source/segment/cursor/lease、队列ID、地址、原文或任意peer错误文本；upstream accepted不等于收件箱收到。
- 三个真实PG顶层必须全部PASS且0SKIP并逐项有fresh/cleanup证据；任何缺少项使PG验收未完成。
- 本例不关闭R074逐封逐收件人授权台账，不把旧DSN/SMTP场景重计为新reader→PG→API→DOM正式运行；自然retry和正常恢复另见T110。

反例与故障路径：

- 嵌套native分隔符、伪host/错误SMTP family/泛化quota文本、invalidNativeAt、unsupported producer/layout均不得误分类或回显。
- 篡改/超大cursor、私有文件权限/链接/替换/截断/prefix改写、读取失败不能变空且完整的结果。
- 过期lease、并发reader、旧token、cursor不等、缺gap或同key不同payload必须拒绝。
- PG未配置/未fresh/非专属库/缺开关/SKIP不得用已有纯测PASS补齐。
- 管理撤权、错误Origin/query/body、未知类别/超大或不一致counts/账户quota声称不能回显原始值或沿用旧绿色卡片。

清理：

- 每顶层PG结束须精确进程/连接正常退出；测试自身清理后owner删除本例专属DB/role，核完整基线。超时/未知事务先精确检查，不盲删库或重放测试。
- 其余组件只删除自己临时目录、私有日志元数据、受控HTTP/browser进程；失败日志与原负对照保留。

执行入口：

```bash
go test ./modules/mail/dms -count=1 -timeout=2m -run '^(TestOutboundObservationNativeResultsAndReportedLimits|TestOutboundObservationUntrustedReplyCannotClaimQuotaOrDelivery|TestOutboundObservationUnsupportedRecordsRemainPartial|TestOutboundObservationSafeProjectionExcludesPeerAndContent|TestOutboundObservationPeerWrapperCannotConsumeNestedReply)$'
go test ./modules/mail/dms -count=1 -timeout=2m -run '^(TestOutboundObservationRecipientCannotInjectNativeResult|TestOutboundObservationReaderReplayRestartAndSafeRecords|TestOutboundObservationReaderBoundsAndPartialRecord|TestOutboundObservationReaderReplacementTruncationAndRewrite|TestOutboundObservationReaderIdentityLossAndUnsupportedLayout|TestOutboundObservationReaderRejectsUnsafeUnavailableAndForgedInput|TestOutboundObservationPrivateHTTPKeepsExistingServiceBoundary|TestOutboundObservationClientRejectsUnprovenWireRecords)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestOutboundObservationBatchStrictContract|TestOutboundObservationUnknownAndSafeProjection)$'
go test ./modules/mail/service -count=1 -timeout=2m -run '^(TestOutboundObservationCollectorSingleClaimReadAndAtomicCommit|TestOutboundObservationCollectorDoesNotDrainHasMoreOrWakeFromUI|TestOutboundResultsRequiresFreshAdministratorAndOnlyReadsLocalSummary)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestPostgreSQLOutboundObservationUpgradeFromV31)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestPostgreSQLOutboundObservationAtomicLeaseReplayAndSourceIsolation)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestPostgreSQLOutboundObservationRetentionBoundAndHistoryGap)$'
npm run test:mail-outbound-results-ui
```

有效性验证入口：

```bash
go test ./modules/mail/dms -count=1 -timeout=2m -run '^(TestOutboundObservationNativeResultsAndReportedLimits|TestOutboundObservationUntrustedReplyCannotClaimQuotaOrDelivery|TestOutboundObservationUnsupportedRecordsRemainPartial|TestOutboundObservationSafeProjectionExcludesPeerAndContent|TestOutboundObservationPeerWrapperCannotConsumeNestedReply)$'
go test ./modules/mail/dms -count=1 -timeout=2m -run '^(TestOutboundObservationRecipientCannotInjectNativeResult|TestOutboundObservationReaderReplayRestartAndSafeRecords|TestOutboundObservationReaderBoundsAndPartialRecord|TestOutboundObservationReaderReplacementTruncationAndRewrite|TestOutboundObservationReaderIdentityLossAndUnsupportedLayout|TestOutboundObservationReaderRejectsUnsafeUnavailableAndForgedInput|TestOutboundObservationPrivateHTTPKeepsExistingServiceBoundary|TestOutboundObservationClientRejectsUnprovenWireRecords)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestOutboundObservationBatchStrictContract|TestOutboundObservationUnknownAndSafeProjection)$'
go test ./modules/mail/service -count=1 -timeout=2m -run '^(TestOutboundObservationCollectorSingleClaimReadAndAtomicCommit|TestOutboundObservationCollectorDoesNotDrainHasMoreOrWakeFromUI|TestOutboundResultsRequiresFreshAdministratorAndOnlyReadsLocalSummary)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestPostgreSQLOutboundObservationUpgradeFromV31)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestPostgreSQLOutboundObservationAtomicLeaseReplayAndSourceIsolation)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestPostgreSQLOutboundObservationRetentionBoundAndHistoryGap)$'
npm run test:mail-outbound-results-ui
```

## `MAILMOD-T-111` 受限宿主绑定的公开配置、实际运行快照与短期回执组件边界

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-065`、`MAILMOD-R-070`
- 需求复核摘要：`sha256:f035ec7ef4000ef0e1b538071fedade81a2f9e22ff31fa54684b7fcbc05ecb51`
- 实现复核摘要：`sha256:3106485db6dc9585d6d159f84a0a1009791141506f1b9d7d9cf892c9fdc03b4a`
- Fixture：独立冻结的宿主绑定组件源码；临时私有workspace、实际本地共享flock、合成保留部署/Secret/身份配置、受控Docker读取替身、httptest与受控鉴权/审计依赖；不使用真实Docker、VM、PostgreSQL或公网
- 目标能力：`go`、`filesystem`、`process`
- Oracle 来源：`api`、`filesystem`、`runtime`
- 有效性证明：`counterexample`
- 有效性证据：受控配置/身份/时间/实例/权限反例、真实本地flock与不变文件前后像、两次版本读取漂移、终态回执及JSON/copy边界；实际编译与各次逐组执行结果分别保留。Docker/鉴权/审计为明确替身，不冒充真实受管服务或数据库。
- 超时：`15m`
- 敏感数据：使用明确合成私有fixture和受控凭据；报告不输出receipt、真实Secret、值摘要或原始error。源码与公开制品SHA仅用于测试闭包和审查，不当作凭据证据。

前置条件：

- 本例只验证工作包A新增宿主绑定组件。必须先审查并正常集成完整源与OpenAPI契约，或使用逐文件SHA闭合的独立源码目录；不从运行中页面、daemon或镜像热替换文件。
- 仅执行列出的23个顶层函数；登记命令用于精确复现范围，不表示本轮在最终版本一次执行全部函数。已有证据按逐组来源复用，首次编译/夹具失败及各次实际结果保留，不无理由重跑其他Mail案例。
- 固定时钟、确定性熵及Docker命令替身为明确受控组件输入。共享锁和临时文件安全检查实际在本机执行；daemon重启语义用新建内存服务对象验证，不等于OS进程重启或真实部署。
- 测试必须访问匹配候选版本的api/openapi.yaml实体文件；Go overlay不自动保证测试运行时直接读取的文件被替换。不得以旧OpenAPI通过替代当前契约。
- 无数据库或VM前置被本例触发。本例没有实际宿主绑定、正常受限socket端到端、真实容器加载、持久验证账本、激活或公网收发runner；这些边界保留未执行，不能由本例组件PASS补填。

执行步骤：

- 验证新mail.verification.read仅在既有Full Console受限service路径与精确Mail/workspace/client scope中获得能力；配置、资源、socket、私有运行边界与TLS校验保持原限制。
- 用实际处理器与受控身份执行capture/revalidate固定请求形状、前后授权及审计；错误方法、路径、服务权限、资源、scope、内容类型、重复/未知字段和无效操作被拒绝。receipt只进入受限服务响应，审计/日志不记其值；原始私有错误不回显。
- 在私有临时workspace中读取真实fixture文件：仅打开既有受保护lock并取得可取消共享锁；缺layout、错误权限、symlink/hardlink及取消保持未知或拒绝，不创建目录、修复mode、恢复事务或迁移。
- 对照desired cfgv、实际active deployment及其保留Mail artifact、冻结environment、私有身份/Secret和policy；配置未apply、待处理事务、凭据/策略/授权组或部署漂移必须分开拒绝。managed_input.Generation不充当Secret版本。
- 以受控Docker执行器核固定只读命令、有限timeout、精确Mail/DMS实例及字段选择；不读取Env、日志、队列或exec/cp，不把active.yml单独当运行证据。只读bind及私有配置mtime不晚于实际StartedAt构成保守条件，无法确认时unknown。
- 对完整挂载四元组Type/Source/Destination/RW作规范排序并保留重复项；等价挂载排列及容器返回顺序变化保持原回执身份与到期时间，真实挂载字段、重复数或实例变化仍使原回执终态失效。
- 用两次短锁读取夹住有界外部观察，核中途配置/事务/实例改变不能完成绑定；未知与mismatch只使用固定安全原因。
- 验证15分钟不续期、128条容量上限、scope隔离、熵失败、过期/新服务对象失效及每种私有版本改变后的终态；初次同scope重授权/审计失败也使旧回执失效，跨scope拒绝不得撤销别人的回执。
- 核公开Sources/Profiles在capture与revalidate均按既有OpenAPI输出空数组；修改返回的域、来源、出站profile及域覆盖集合不污染观测或缓存。同步核路由/OpenAPI表面，所有输出与格式化不含秘密值、秘密摘要或内部原始错误。

可观察断言：

- complete仅表示本次有界宿主绑定观测完成，不能等同凭据对供应商有效、云来源启用、DNS正确、实际投递、收件箱到达或完整公网ready。
- 公开desired cfgv与活动部署独立绑定；真实保留artifact和私有配置的精确校验不能被desired保存成功或单个generation代替。
- 新读取路径不初始化workspace、不创建lock、不恢复运行状态、不持锁跨长外部调用；未知或中途漂移不能产生有效回执。
- 实际容器证明仅限受控读取契约：严格实例/只读bind/配置mtime约束；不宣称已证明进程内存加载、ELF构建SHA或容器原件实际在本轮读取。
- opaque receipt只留有限寿命进程内缓存，固定scope和到期时间；过期、重启、未知、版本变化或已进入可信同scope handler后的授权/审计失败终态，不被后来的成功读取复活。
- 只有挂载列表排列变化可以保持实例指纹；Type、Source、Destination、RW、重复项数量、容器ID/Started或daemon ID变化仍拒绝，不删除字段、归一化原值或忽略重复项。
- 在body解码前被middleware拒绝的请求不能识别缓存对象；不能宣称所有未认证HTTP包都会撤销某个receipt。另一个scope不能利用失败撤销原scope。
- 空Sources/Profiles是数组，完整公共集合不与缓存共享可变引用；DTO、安全原因、权限边界和私有配置严格比较不因输出形状修复放宽。
- 本例不新增schema或数据库行为；没有实际PG、VM、官方包部署、页面激活、外部邮件或DNS修改，R039/R065/R070完整要求不能仅凭本例收口。

反例与故障路径：

- 非Full Console、禁用client、错误token/权限/资源/socket/private边界、非Mail应用或错误workspace拒绝，不能扩大其他Mail或application权限。
- 缺失、非私有、非当前owner、symlink/hardlink lock或取消读取不得初始化、chmod、O_CREATE或触发recovery。
- 未apply的cfgv、Secret/冻结配置不一致、错误AdmissionGroups或DirectoryEvents/CompanyDirectory、language/PortalURL漂移不得出现false-complete。
- 非本地Docker endpoint、实例歧义、不匹配working_dir/project/compose、oneoff、非只读或错误/重复/缺失bind、unhealthy/restarting及晚于StartedAt的配置重写均拒绝或unknown；未知原始错误不外泄。
- 过期/无熵/容量满、错scope、并发Invalidate、私有版本变化、同scope首次reauth或audit失败均不能复活旧receipt；新capture只能建立新的回执。
- 空集合序列化null或对返回集合的修改影响缓存，必须使新增JSON/隔离回归失败。
- 新增挂载顺序回归独立覆盖四字段变化、重复数变化、容器启动/ID与daemon变化；失败回执后续重校验不得恢复有效，也不再观察Docker。

清理：

- 测试仅清理自身临时目录并释放实际共享锁；模拟回执缓存随测试对象结束，不写当前workspace或运行scope。
- 保留每次编译/测试stdout、stderr、完整源manifest及失败；没有远端Core/Docker/数据库服务需要本例停止，也不删除已封口原件。

执行入口：

```bash
go test ./internal/runner -count=1 -timeout=3m -run '^(TestMailVerificationConcurrentFailureCannotBeRevived|TestMailVerificationDockerEndpointSelectionAndAmbiguity|TestMailVerificationDockerMountOrderKeepsReceiptIdentity|TestMailVerificationDockerRejectsWrongInstanceAndUnprovenLoad|TestMailVerificationDockerUsesBoundedReadonlyFieldSelection|TestMailVerificationObservationRechecksAfterUnlockedProbe|TestMailVerificationPublicCollectionsJSONAndCopy|TestMailVerificationReadLockNeverInitializesOrRepairs|TestMailVerificationReadLockSharesAndCancelsWithoutRecovery|TestMailVerificationReceiptCapacityEntropyAndSafeFormatting|TestMailVerificationReceiptEachPrivateVersionAndUnknownAreTerminal|TestMailVerificationReceiptLifetimeScopeAndRestart|TestMailVerificationRuntimeChecksPrivateCredentialsAndActualPolicy|TestMailVerificationSnapshotRejectsUnmanagedPendingAndDrift|TestMailVerificationSnapshotUsesRetainedArtifactWithoutRecovery)$'
go test ./internal/consoleconfig -count=1 -timeout=3m -run '^(TestMailVerificationGrantConfigAndSocketBoundaries|TestMailVerificationGrantKeepsResolvedPrivateIsolation)$'
go test ./internal/api/httpapi -count=1 -timeout=3m -run '^(TestOpenAPITracksImplementedSurface|TestServiceMailVerificationRestrictedScopeAndShape|TestServiceMailVerificationUnknownAndPostAuthorizationInvalidate)$'
go test ./cmd/anasd -count=1 -timeout=3m -run '^(TestMailVerificationHostAuthorizesAndAuditsWithoutReceipt|TestMailVerificationHostEarlyFailureIsTerminalForExactScope|TestMailVerificationHostFailsClosedBeforeAndAfterObservation)$'
```

有效性验证入口：

```bash
go test ./internal/runner -count=1 -timeout=3m -run '^(TestMailVerificationConcurrentFailureCannotBeRevived|TestMailVerificationDockerEndpointSelectionAndAmbiguity|TestMailVerificationDockerMountOrderKeepsReceiptIdentity|TestMailVerificationDockerRejectsWrongInstanceAndUnprovenLoad|TestMailVerificationDockerUsesBoundedReadonlyFieldSelection|TestMailVerificationObservationRechecksAfterUnlockedProbe|TestMailVerificationPublicCollectionsJSONAndCopy|TestMailVerificationReadLockNeverInitializesOrRepairs|TestMailVerificationReadLockSharesAndCancelsWithoutRecovery|TestMailVerificationReceiptCapacityEntropyAndSafeFormatting|TestMailVerificationReceiptEachPrivateVersionAndUnknownAreTerminal|TestMailVerificationReceiptLifetimeScopeAndRestart|TestMailVerificationRuntimeChecksPrivateCredentialsAndActualPolicy|TestMailVerificationSnapshotRejectsUnmanagedPendingAndDrift|TestMailVerificationSnapshotUsesRetainedArtifactWithoutRecovery)$'
go test ./internal/consoleconfig -count=1 -timeout=3m -run '^(TestMailVerificationGrantConfigAndSocketBoundaries|TestMailVerificationGrantKeepsResolvedPrivateIsolation)$'
go test ./internal/api/httpapi -count=1 -timeout=3m -run '^(TestOpenAPITracksImplementedSurface|TestServiceMailVerificationRestrictedScopeAndShape|TestServiceMailVerificationUnknownAndPostAuthorizationInvalidate)$'
go test ./cmd/anasd -count=1 -timeout=3m -run '^(TestMailVerificationHostAuthorizesAndAuditsWithoutReceipt|TestMailVerificationHostEarlyFailureIsTerminalForExactScope|TestMailVerificationHostFailsClosedBeforeAndAfterObservation)$'
```

## `MAILMOD-T-112` 持久验证账本、严格宿主回执、一次效果标记与延迟恢复事务边界

- 级别：`contract`
- 覆盖需求：`MAILMOD-R-065`、`MAILMOD-R-070`
- 需求复核摘要：`sha256:f035ec7ef4000ef0e1b538071fedade81a2f9e22ff31fa54684b7fcbc05ecb51`
- 实现复核摘要：`sha256:17bc9d5710b734b8e98087ae7b1dc8d859cf13420da53a4ac1db037b2abe1461`
- Fixture：冻结 B/schema33 源码与实际 A DTO；受控宿主HTTP transport和管理员/数据库替身；每PG顶层独立新建 anas_mail_model_1025及随机专用role。没有正式宿主socket、LDAP、SMTP、来源canary、启用或公网场景。
- 目标能力：`go`、`database`、`process`
- Oracle 来源：`api`、`database`、`error-contract`、`return-value`、`runtime`
- 有效性证明：`counterexample`
- 有效性证据：已执行本地受控反例按6+1+1顶层增量保留，共8top78sub；两次compile-only0函数。四项PG源已编译但未运行，其中实际锁图/COMMIT并发和受控epoch fence不能宣称为已观察。现有原失败/旧合同不覆盖；本例不具有真实mail delivery或activation oracle。
- 超时：`40m`
- 敏感数据：DSN/专属role密码仅0600输入，cookie/receipt/claim/真实凭据及其值摘要不得输出。测试仅使用明确合成私有常量，报告给安全布尔/类别/时间/计数与代码或制品SHA；代码SHA不是凭据证明。

前置条件：

- 先经审查正常应用B r3、追加schema33并冻结源/测试闭包及Linux测试ELF；前32迁移SQL/order/checksum不变。登记本例或编译成功不等于执行，草案本身不修改主目录。
- 八个本地顶层合同的既有结果按r1六组、r2 claim一组、r4 arrays一组分别引用，共8top/78sub；r3与r5只编译且0测试函数。不要为了登记把旧八组再跑一遍，也不能说它们都在最终源一次执行。
- 四个真实PG顶层全部仍未执行，每项须独立新建无mail schema的anas_mail_model_1025及随机专属role，运行后正常删除并核完整DB/role清单恢复，才能开始下一项。正式Mail/Roundcube或其他fixture数据库不在本例授权内。
- MAIL_STORE_TEST_CONFIG必须是0600私有JSON {dsn:string}，每PG设置MAIL_SETUP_VERIFICATION_TEST=1；Upgrade32AndRestoreFence另设置MAIL_SETUP_VERIFICATION_UPGRADE=1。测试在任何迁移/seed之前拒绝非model数据库或已存在schema。
- 保留原testDatabase90秒上下文与每次Go2分钟超时；并发门禁中两段10秒等待只观察真实锁图/COMMIT，不用sleep代替时序证明。所有数据库provision、transfer、export、正常清理和scope生命周期须由唯一owner另列完整准入，不能塞进本例40分钟案例预算或缩减。
- 缺配置/flag、SKIP、编译失败或未运行均不是PG PASS。四个PG顶层未全部真实PASS及0SKIP时，整例不完成；旧T10631/T10732冻结制品及旧迁移矩阵结果不能补填新33行为。
- 纯合同使用明确受控依赖和合成私有绑定；服务HTTP测试没有实际LDAP、宿主、容器、网络供应商、发送或源写入。受控epoch/lease元数据、Store对象重建和触发器不等于真实PG重启/正常冷恢复。
- 主目录映射只用当前scope中的R065/R070子句；R039不在当前catalog scope且本例没有公网入站验证，不扩大scope或据此宣称R039通过。

执行步骤：

- 验证公开宿主绑定的固定schema、精确字段/数量/类型/时间/版本与有界私有transport；Sources/Profiles空集合必须[]，null和缺字段拒绝；未知原始错误、receipt与claim不公开。
- 验证不可变operation/draft/目标/授权与每种terminal状态；host claim不能替换action、receipt、binding或expiry，JSON及普通格式化不暴露私有字段。
- 以实际Mail处理器和受控依赖核前后管理员复核、精确Origin/query/body、重复操作不重复host观察、显式recheck/cancel以及verification历史查询不调用host/source/effect。
- 第一fresh PG：并发相同操作创建和version/lease claim仅一个赢家，真实持久记录在Store重建后保持固定receipt截止；较早负向观察可终止较晚只读重验证后的同次操作。
- 第二fresh PG：内部授权意图先planned后原子started，未提交不返回执行标记；重复begin/并发host检查拒绝，受控过期后的未知效果持久且不能重置或重新发送。
- 第三fresh PG：先真实安装原1..32并保存checksum、会话/草稿/投影，再由实际Migrate升级33；历史保持不变。控制runtime_start元数据触发真实deferred fence，核提交前未fence、提交后未知效果及receipt失效，再由实际Migrate恢复当前pg_postmaster_start_time并撤销旧session。
- 第四fresh PG：在无run时准备受控旧epoch；创建绑定和started意图后用精确run行gate，让实际FailSetupVerification先排队，再让实际Migrate进入COMMIT/deferred-trigger锁等待。释放gate，两者均完成且负向reason/未知effect和全部旧step保持；仅一个新终态step，不被postgres-restarted覆盖。
- 全部结果以实际Go JSON与原件/数据库查询核对；记录不同源码修订和未执行边界，不将一次宿主complete或HTTP200标成投递/启用通过。

可观察断言：

- Run/step/effect共用原Mail PG；operation输入、原session/actor/group及地址claim/applied projection/epoch匹配，version/lease控制写入，跨操作或变更目标不得复用。
- 15分钟run、最多60秒claim和原宿主receipt截止均不续期；不同格式时间精度不能放宽原截止，失效/未知终态不能被成功读取复活。容量上限拒绝新工作并保留历史。
- 准备与开始effect要求固定授权和5秒内实际绑定观察；planned→started提交确认后才返回私有marker，未知提交无执行许可，重复或过期/未知effect不能再发。当前没有任何正向canary或启用生产者。
- GET中的Store verification查询为readonly repeatable-read，既不调用A/source/effect也不补造持久观察；外围正常setupAccess/currentPerson仍有真实LDAP及明确ErrAdmission时DenyPerson/撤cookie安全行为，测试替身不证明整个入口零外部IO/零DB写。
- deferred触发器保持session→稳定ID排序的run→step/effect顺序，只更新已锁ID集合；负向writer的终态不被覆盖，不凭随后快照纳入未锁run。并发实际结果须由第四PG证实，当前仅编译。
- 原32迁移字节/order/checksum、迁移32固定index31和历史数据断言不变；本次9文件11处仅适配当前最终计数为33，不扩大原历史切片。
- 所有公开响应只含固定安全状态/原因与观察；receipt/lease/cookie/凭据或其摘要不进入公开JSON、日志或普通格式化。enabled/can_enable保持false。
- 四项PG未全部执行并PASS时不能将本例验收完成；组件通过不替代真实来源存取/分箱/本地交付、原生受理、上游接受/最终收件、首次路由发布、实际LDAP/host授权或正常cold restore。

反例与故障路径：

- null/缺失Sources或Profiles、未知/重复JSON键、非法origin/config version/source/profile/limits/expiry、超大响应、redirect及不受限transport不得返回可信绑定。
- 变更operation/action/receipt/private binding/期限，换人/换session/换组/撤权、旧draft/target/version、重复claim、expired或terminal记录必须拒绝，不能借browser body提交proof/effect/complete/activate。
- host返回之后或记录之后撤权，或较早请求延迟返回负向结果，必须保留终态；数据库失败不伪称持久成功，不触发重发。
- unknown effect、重复started、未提交marker、并发重验证、controlled lease过期不能再授执行；可控负例不当成自然时间或真实邮件效果。
- 源step→run锁反转会令负向writer与deferred Migrate冲突；第四PG应观察真实排队、无死锁和终态保留。原错误SQL尚未实际跑负对照，不将静态finding伪称原始PG FAIL。
- PG缺flag/缺配置/既有schema/非model库/SKIP不能被纯测或编译结果替代；失败、未知SQL ack和清理缺证均保留。

清理：

- 每PG顶层只清理本例行并正常结束自有事务/连接；并发门禁取消并等待其精确writer返回，未知ack不得重放。唯一owner核0clients和本例DB/role身份后正常DROP，不用FORCE或kill-by-name。完整DB/role清单回到前像后才下一fresh项。
- 保留全部原Go stdout/stderr、源manifest、编译与实际执行记录、负向/未知结果及清理记录；不删除失败证据或改写历史PASS。
- 纯合同只释放自己的替身/临时对象；没有远端Core、SMTP、来源或宿主Docker操作需要本例触发或清理。

执行入口：

```bash
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestSetupVerificationTypedBindingAndPrivacy|TestSetupVerificationRequestConsentAndTerminalBoundaries|TestSetupVerificationClaimScopeCannotChange)$'
go test ./modules/mail/service -count=1 -timeout=2m -run '^(TestSetupVerificationHostRejectsAmbiguousPublicWire|TestSetupVerificationHostUsesOnlyPinnedTransportOnce|TestSetupVerificationLedgerHTTPAuthorizationAndNoReplay|TestSetupVerificationHistoryGETIsExactAndReadOnly|TestSetupVerificationHostRequiresExplicitArrays)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestPostgreSQLSetupVerificationCASBindingAndLateAuthorization)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestPostgreSQLSetupVerificationEffectUnknownCannotReplay)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestPostgreSQLSetupVerificationUpgrade32AndRestoreFence)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestPostgreSQLSetupVerificationFenceSerializesNegativeOutcome)$'
```

有效性验证入口：

```bash
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestSetupVerificationTypedBindingAndPrivacy|TestSetupVerificationRequestConsentAndTerminalBoundaries|TestSetupVerificationClaimScopeCannotChange)$'
go test ./modules/mail/service -count=1 -timeout=2m -run '^(TestSetupVerificationHostRejectsAmbiguousPublicWire|TestSetupVerificationHostUsesOnlyPinnedTransportOnce|TestSetupVerificationLedgerHTTPAuthorizationAndNoReplay|TestSetupVerificationHistoryGETIsExactAndReadOnly|TestSetupVerificationHostRequiresExplicitArrays)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestPostgreSQLSetupVerificationCASBindingAndLateAuthorization)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestPostgreSQLSetupVerificationEffectUnknownCannotReplay)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestPostgreSQLSetupVerificationUpgrade32AndRestoreFence)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestPostgreSQLSetupVerificationFenceSerializesNegativeOutcome)$'
```

## `MAILMOD-T-113` 实际只读验证生产者、固定宿主回执边界、持久检查历史与终态响应

- 级别：`contract`
- 覆盖需求：`MAILMOD-R-065`、`MAILMOD-R-070`
- 需求复核摘要：`sha256:f035ec7ef4000ef0e1b538071fedade81a2f9e22ff31fa54684b7fcbc05ecb51`
- 实现复核摘要：`sha256:f32fc5417c80d2deac993292772e7af0ffbc554ef43276e1a35cf4931290edf7`
- Fixture：冻结C/schema34源，受控source/provider TLS HTTP、受控管理员/主机/DMS读取及实际net/http deadline；四PG各全新model库/独立role。没有正式宿主/LDAP、公网投递、canary或启用。
- 目标能力：`go`、`database`、`process`
- Oracle 来源：`api`、`database`、`error-contract`、`return-value`、`runtime`
- 有效性证明：`counterexample`
- 有效性证据：原r1/r2结果保留；r3新增2top30sub/0skip已PASS，两个明确响应/历史反例已覆盖。R19 schema34前三PASS/第四FAIL原存；R21仅补第四PublicHistory，ELF04511真实PG PASS/0SKIP，逐项fresh DB/role、完整库存恢复及scope正常关闭经620fe封存复核。不宣称真实source/DNS公网/LDAP/正常coldrestore完成。 CUI新增仅按冻结修订记录：r1路由1top7sub及UI8top38sub PASS；r2只导航与A理由显示两组2top32sub PASS，并保留原JS负控。未重跑原组，受控页面/实际router不等于真实Full/LDAP或T122实机。
- 超时：`40m`
- 敏感数据：实际DSN与role密码只在0600私有输入；公开结果只固定安全原因、时间/计数与代码SHA。不输出cookie、receipt、lease、凭据或其摘要。

前置条件：

- 先正常应用审定C r3及companion、追加34并冻结完整测试依赖；原33 SQL/order/checksum不变。登记和编译不是执行。
- 本地证据只按已执行修订组合：r1六组6top70sub；r2仅两个受影响组2top35sub并继承四组；r3只新增两组2top30sub。最终定义8top101sub，未在最终源重跑全部8组，不重复原T112/T106/旧迁移矩阵。
- 版本化实际证据：R19 schema34旧ELF f1a89首三函数PASS、第四PublicHistory FAIL原样保留；R21仅以修复后schema34 ELF 04511执行第四函数并PASS/0SKIP，未重跑前三。每项需独立新建无mail schema的anas_mail_model_1025和随机专用role，0600 MAIL_STORE_TEST_CONFIG JSON {dsn:string}，MAIL_SETUP_VERIFICATION_CHECKS_TEST=1；先0clients和正常清理、完整DB/role清单回原像后才下一项。
- 保留testDatabase90s及每Go2m超时，缺flag/config或SKIP不算通过。40m仅案例建议预算；stage/provision/export/清理和完整scope生命周期由唯一owner另冻全准入，不由本草案授权启动。
- GET的验证数据查询readonly/repeatable-read；外围实际LDAP和明确ErrAdmission安全撤销仍保留。受控依赖和epoch故障不冒充真实宿主/LDAP或物理冷恢复。
- 当前catalog合法scope只映射R065/R070相关子句；不扩大R039 scope，不据本例声称R039或整体通过。

执行步骤：

- 以固定实际类型验证同原receipt/source/generation/目标/期限、10项精确层级和安全原因；拒绝浏览器proof与变化绑定。
- 受控source/provider实际GET仅核既有路由/目的地，未知/冲突/未确认拒绝，不adopt、不Prepare/Synchronize/Poll/ACK/通知/发送。
- 实际handler核四次管理员检查、Origin/body/version/前后A、C120lease/135request/140write以及固定native Read与cached dependency时间。
- r3精确核持久latest attempt公开JSON无私有input/receipt/lease；POST只用当前recorded持久数组，A后读到Record前的projection/epoch变化即terminal409无内存passed结果。
- 第一fresh PG核并发唯一claim、原60与新120目的隔离、原receipt期限不续期、早期负向终止晚期结果。
- 第二fresh PG核绑定变化终态及真实Migrate/原deferred fence关闭未完成C attempt，同时保留旧完成结果；受控runtime_start不是物理冷恢复。
- 第三fresh PG核128上限、历史不覆盖和原33迁移checksum。
- 第四fresh PG核无attempt为null、pending空checks、reopen后实际GET精确十项时间/安全值且run/check/step原行不变；同管理员target epoch变化导致terminal且未提交positive不存入当前结果，旧历史仍保留。

可观察断言：

- C只生成固定读取事实，客户端不能提交proof/pass；只有当前transaction确认的input/target/receipt/lease和结果可入历史。
- 原B60/A25/Source30不改；C独立120受原run/receipt截止限制，129成功+3负尾包括原429持久化尾部，不因重启/刷新续期。
- native Read不是收件/导入，source Status不是存储roundtrip；缺expected MX为unknown。notification/canary/最终投递/firstenable保持未知，enabled/can_enable=false。
- 原记录的实际起止时间可由只读GET刷新；latest attempt有界、安全allowlist，不公开privateinput或凭据摘要，失效仅标历史，不制造当前ready。
- terminal/noack不会返回未提交内存positive或重复effect；后置管理员鉴权失败仍触发原负向记录。
- PG验收要求四个命名顶层的真实PASS/0SKIP及完整清理；R19前三与R21修复后的第四按各自精确schema34输入组合记录，不抹去R19第四FAIL，也不外推当前schema39、真实宿主或物理冷恢复

反例与故障路径：

- 私有claim用于错误purpose、换receipt/expiry/target/generation、旧version、超过128、旧lease、terminals不得授权观察或发送。
- 非法/重复/缺失分项、原始敏感reason、未知字段、非UUID公共标识、伪ready、通知未发却pass、反向/未来时间均拒绝公开证明。
- 同管理员在A后读与DB记录之间projection/epoch漂移：DB terminal，HTTP不得泄出原内存passed；未知DB commit、缺持久projection/错attempt/version不能算成功。
- source/provider missing/auth/rate/competingwildcard/未记录ID不得认领；native不Applied/错revision/fp不得通过。
- 缺PGflag/旧schema/非model库/SKIP、实际写ack未知或清理缺证保留，不能用旧schema33/32/31制品填补。

清理：

- 新PG每顶层正常关闭自有tx/连接；唯一owner精确核0clients及本caseDB/role后DROP，完整清单回前像后下一项，不FORCE/kill-by-name/重放未知写。
- 受控本地合同只关闭自己listener/替身；保留所有原stdout/stderr、失败/编译/未执行、fullclosure与原修订。

执行入口：

```bash
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestSetupVerificationChecksProofAndPurposeBoundaries|TestSetupVerificationChecksPublicHistoryJSON)$'
go test ./modules/mail/ingress -count=1 -timeout=2m -run '^(TestVerificationSourceReadOnlyExactScopeAndProviderOwnership|TestVerificationSourceReadDoesNotAdoptCatchallOrPendingDestination)$'
go test ./modules/mail/service -count=1 -timeout=2m -run '^(TestSetupVerificationChecksHTTPAuthorityAndActualProducerBoundary|TestSetupVerificationChecksNativeReadRequiresExactLiveProjection|TestSetupVerificationChecksOverridesOnlyCurrentHTTPWriteDeadline|TestSetupVerificationChecksHTTPReturnsOnlyCommittedAttempt)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLSetupVerificationChecksCASAndHostPurpose$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLSetupVerificationChecksFailureAndRestoreFence$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLSetupVerificationChecksBoundedAttemptsAndHistory$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLSetupVerificationChecksPublicHistory$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestSetupVerificationTargetRequiresLiveMailboxEpoch$'
go test ./modules/mail/service -count=1 -timeout=2m -run '^TestSetupVerificationChecksEmbeddedPageAndAssets$'
npm run test:mail-verification-checks-ui
```

有效性验证入口：

```bash
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestSetupVerificationChecksProofAndPurposeBoundaries|TestSetupVerificationChecksPublicHistoryJSON)$'
go test ./modules/mail/ingress -count=1 -timeout=2m -run '^(TestVerificationSourceReadOnlyExactScopeAndProviderOwnership|TestVerificationSourceReadDoesNotAdoptCatchallOrPendingDestination)$'
go test ./modules/mail/service -count=1 -timeout=2m -run '^(TestSetupVerificationChecksHTTPAuthorityAndActualProducerBoundary|TestSetupVerificationChecksNativeReadRequiresExactLiveProjection|TestSetupVerificationChecksOverridesOnlyCurrentHTTPWriteDeadline|TestSetupVerificationChecksHTTPReturnsOnlyCommittedAttempt)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLSetupVerificationChecksCASAndHostPurpose$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLSetupVerificationChecksFailureAndRestoreFence$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLSetupVerificationChecksBoundedAttemptsAndHistory$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLSetupVerificationChecksPublicHistory$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestSetupVerificationTargetRequiresLiveMailboxEpoch$'
go test ./modules/mail/service -count=1 -timeout=2m -run '^TestSetupVerificationChecksEmbeddedPageAndAssets$'
npm run test:mail-verification-checks-ui
```

## `MAILMOD-T-115` 单次授权canary原生SMTP、持久核验与明确准备发送界面

- 级别：`contract`
- 覆盖需求：`MAILMOD-R-065`、`MAILMOD-R-070`
- 需求复核摘要：`sha256:f035ec7ef4000ef0e1b538071fedade81a2f9e22ff31fa54684b7fcbc05ecb51`
- 实现复核摘要：`sha256:ecb685b154e7cf99e1d1ce450fe03ecb5850b4ff99339f27bddbba3546260350`
- Fixture：已审D r3与共享接线schema36；受控TLS SMTP/当前人员与宿主回执/真实Store方法的受控SQL transport；4PG各全新独立model库。实际宿主、DMS、完整公网来源或first enable另待正式场景。 已审DUI r2真实产品DOM与受控API；共享路由/embed在R06837后按独立hunk合入，保留地址转移与清Secret实现；新组合正式制品尚未实测。
- 目标能力：`go`、`database`、`process`、`browser`
- Oracle 来源：`api`、`database`、`error-contract`、`return-value`、`runtime`、`ui`
- 有效性证明：`counterexample`
- 有效性证据：D r3既有增量8top65sub及新增接线4top34sub PASS，旧r2权限负控FAIL和首次pretest闭包FAIL原存。完整990输入、Linux Mail/DMS/store.test编译成功；R21冻结schema36四PG真实PASS/0SKIP，原owner与guest摘要、每项fresh库/role和完整库存恢复均封存于620fe审件；真实native/正常cold/public/first enable没有由此得到证明，未宣称当前schema39或完整R065/R070通过。 DUI实际r1有13PASS，原JS新合同负控8子FAIL/一个合法unknown投影PASS；r2仅新增10节点PASS。r2独立审7c7880bd08333c372ce27cfb5d1a63229387412678d0c01d04abc30cc0e6451f，原始TAP与全部输入保留；UI本身不提供公网/本地最终交付证据。
- 超时：`40m`
- 敏感数据：实际DSN、role密码、原人员session、宿主receipt和native credential只在专属0600输入/证据。公共结果仅安全类别/时间和源码制品SHA；不输出凭据值或其摘要。

前置条件：

- 真实SQL35必须先于36，旧1—34 SQL字节保持；使用Linux实际依赖闭包冻结的store.test，不添加placeholder。R21冻结schema36、ELF e5cda四个命名PG真实PASS/0SKIP，四项各独立fresh DB/role且完整库存恢复；登记或编译本身仍不构成执行证据。
- 每个PG顶层单独新建无mail schema的anas_mail_model_1025与随机专用role；0600 MAIL_STORE_TEST_CONFIG JSON {dsn:string}，MAIL_SETUP_VERIFICATION_CANARY_TEST=1。原testDatabase90秒、每进程2分钟不变，SKIP不是通过。
- 原D本地8top65sub是r1/r2/r3增量证据，不能称在最终版全部重跑；新接线4top34sub另有完整990输入冻结，旧R07411组/原D8组未为接线重复运行。
- 原r2管理员在A-before期间撤权反例实际FAIL必须保留，r3同一新增测试PASS；首次Go生成testmain分类在测试前FAIL也保留，不冒称产品失败或已有PG结果。
- 40m仅登记预算；唯一runtime_owner须独立冻结stage/provision/export/正常清理及完整租期准入。不得为合并T110或其他场景缩短原预算。
- 此case映射R065/R070相应组件，不新增R039公网正向证明，不授权未明确确认的外部邮件或DNS修改。
- DUI r1受控浏览器8顶层+5子节点为13PASS，r2只执行新增精确effect合同1顶层+9子节点10PASS；原8顶层定义逐字不变但未在r2重跑。旧JS同新合同的8子项真实FAIL及首次依赖路径预检FAIL均保留，不能称最终源全23重跑。

执行步骤：

- 原固定native配置与信任CA构造SMTP目标587；STARTTLS/XOAUTH2单MAIL/单RCPT/单DATA，20秒总上下文、响应上限、取消正常关闭；未知DATA结果不重发。
- 真实管理员Origin/session/当前权限与不可变单收件人同意、服务端固定MIME/随机材料先持久化；A-before之后、Begin之前再次核管理员，原receipt与原期限不更新。
- 真实sender入口顺序保持SenderGrant→freshGrant→实际Store canary门禁→原额度授权→R074 native关联；专用凭据只允许原提交一次，无确认commit没有可用dispatch。
- 正常configuredLogin私有DMS/CA→canary构造、四条精确正式路由、POST140/145与GET25/30 deadline；GET仅当前权限与持久历史，无SMTP/host/source副作用。
- 第一fresh PG核真实凭据与normal introspection、server scan CAS、单dispatch、native250固定事实及一次凭据撤销；历史持久保留，上游与最终投递不借此通过。
- 第二fresh PG核unknown不重放、Migrate重连后历史保留，已有runtime epoch fence关闭未完成effect；受控epoch不是实际冷恢复。
- 第三fresh PG核B目的/回执、过期5秒proof拒绝，两并发Begin仅一有效permit，两个不同scan仅一CAS成功。
- 第四fresh PG以pg_stat_activity/pg_blocking_pids证明Begin实际等owner锁时session仍可撤销；撤权后无dispatch且DenyPerson完成，不用sleep当锁证明。
- 真实/setup/canary页面先准备、再独立明确发送，保存原同意tuple；B历史与D视图精确operation/effect/版本/状态一致，未知发送只读恢复，重载和GET不自动恢复发送；401/403/pagehide清理私有内存且不能撤回已经发出的服务端动作。

可观察断言：

- 外部send须原管理员明确同意，唯一effect持久claim先于网络；同一次已started或unknown不再dispatch，grant/receipt/配置/目标/epoch漂移拒绝。机器凭据不代替当前人员权限。
- 新增管理员复核位于A-before之后，普通SMTP sender grant仍有效也不能绕过当前管理员撤权；原A25/B60/effect60/SMTP20/negative3不缩短。
- native DATA250只代表native SMTP接受；R074 exact proof须同credential/request/owner/mailbox/session/epoch/envelope/from/recipient，不以header、nonce或queueID单独证明归属。
- 材料/专用凭据/receipt/scan/原始错误不公开；GET无副作用、历史与当前效力分开，source storage/local/public/end-to-end未证仍unknown，enabled/can_enable不得伪true。
- 四PG验收须真实PASS/0SKIP与完整清理；R21完成的是冻结schema36的四个命名组件，不外推当前schema39；组件TLS/受控SQL、Linux编译和合成epoch仍不替代正常部署或实机cold验收
- DUI明确两次动作，Send一次不可逆本机状态先于fetch；合法但错误的effect UUID、缺少/重复effect、投影不一致、响应旧version都不能解锁发送或混用历史。仅原B started→D unknown/固定effect-outcome-unknown可作为只读历史，永不允许重发。

反例与故障路径：

- 缺同意、额外收件人/未知字段/客户端proof、错误Origin、同operation变目标、管理员在host观察期间撤权均不发SMTP。
- TLS域名/CA不符、错误native端口、与sender相同service token、AUTH失败、SMTP拒绝/连接中断/取消/响应超限分类保持，未知DATA不重放。
- 错B目的/原receipt、过期proof、原lease或epoch变化、未知DBcommit、重复不同scan、并发Begin均不可产生第二可用许可。
- owner/session锁逆序、仅靠sleep或假的pending数字不能证明并发安全；缺PG配置/flag/SKIP、cleanup不完整保持未通过。
- 正式路由lookalike/错误method/不可用write deadline/缺native构造拒绝；普通sender或freshGrant先拒绝时canary查询和下游授权均不得触发。
- 错effect UUID、B缺失/重复outbound或全局ID冲突、B/D状态冲突、Send回应错effect/降版本均保留unknown；新鲜合法readback只恢复事实，不清除已消费发送标记或重新授权。

清理：

- 仅结束本例受控listener/net.Pipe/连接与临时文件，保留全部原测试失败和原stdout/stderr/input manifests。
- 每PG顶层原连接/事务正常结束，唯一owner核精确0clients和本例DB/role后正常DROP，完整库/role清单回前像后才下一项；不FORCE、不kill-by-name、不重放unknown。

执行入口：

```bash
go test ./modules/mail/service -count=1 -timeout=2m -run '^(TestSetupVerificationCanarySMTPActualTLSAndOnce|TestSetupVerificationCanarySMTPBindingAndBoundedCancellation|TestSetupVerificationCanaryHTTPNoClientProofOrGetEffect|TestSetupVerificationCanaryHTTPCommitAndAuthorityBoundaries|TestSetupVerificationCanaryHTTPAuthorityAfterHostBeforeDispatch)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestSetupVerificationCanaryMaterialAndPrivateDispatch|TestSetupVerificationCanaryResultIsNativeOnly|TestSetupVerificationCanaryExactStartAndFailureClasses)$'
go test ./modules/mail/service -count=1 -timeout=2m -run '^(TestCanaryIntegrationPreparedRuntimeBinding|TestCanaryIntegrationActualRoutesAndDeadlines|TestCanaryIntegrationActualStoreSubmissionGate)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestCanaryIntegrationMigrationOrderAndSafeHistory$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLSetupVerificationCanaryOnceAndNativeReceipt$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLSetupVerificationCanaryUnknownAndRestoreFence$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLSetupVerificationCanaryHostPurposeAndConcurrentBegin$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLSetupVerificationCanaryOwnerLockBeforeSession$'
npm run test:mail-verification-canary-ui
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLSetupReceiverSchema40To41Readiness$'
go test ./modules/mail/service -count=1 -timeout=2m -run '^(TestSetupReceiverFiniteIMAPRequiresUniqueFullReadonlyMessage|TestSetupReceiverCancellationClosesOriginalSocket|TestSetupReceiverCommandRejectsReportsAndUnsafePrivateFiles)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestSetupReceiverRequiresWholeOriginalMIMEAndUniqueHeaders|TestSetupReceiverRejectsLocalOrIncompleteObservation|TestSetupReceiverNeedsExactNativeAssociationInAdditionToReceiverBytes|TestSetupReceiverHistoricalRecordKeepsOriginalBindingAndDeadline|TestSetupReceiverPrivateProjectionAndPersistedRecordOmitAuthorizationSecrets)$'
```

有效性验证入口：

```bash
go test ./modules/mail/service -count=1 -timeout=2m -run '^(TestSetupVerificationCanarySMTPActualTLSAndOnce|TestSetupVerificationCanarySMTPBindingAndBoundedCancellation|TestSetupVerificationCanaryHTTPNoClientProofOrGetEffect|TestSetupVerificationCanaryHTTPCommitAndAuthorityBoundaries|TestSetupVerificationCanaryHTTPAuthorityAfterHostBeforeDispatch)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestSetupVerificationCanaryMaterialAndPrivateDispatch|TestSetupVerificationCanaryResultIsNativeOnly|TestSetupVerificationCanaryExactStartAndFailureClasses)$'
go test ./modules/mail/service -count=1 -timeout=2m -run '^(TestCanaryIntegrationPreparedRuntimeBinding|TestCanaryIntegrationActualRoutesAndDeadlines|TestCanaryIntegrationActualStoreSubmissionGate)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestCanaryIntegrationMigrationOrderAndSafeHistory$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLSetupVerificationCanaryOnceAndNativeReceipt$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLSetupVerificationCanaryUnknownAndRestoreFence$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLSetupVerificationCanaryHostPurposeAndConcurrentBegin$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLSetupVerificationCanaryOwnerLockBeforeSession$'
npm run test:mail-verification-canary-ui
```

## `MAILMOD-T-117` 原生待处理状态不误记来源故障且不提前确认

- 级别：`contract`
- 覆盖需求：`MAILMOD-R-054`
- 需求复核摘要：`sha256:68e0d5e24094424989b6531ca728b5a95113511bbce5cfa03f6de271b615f607`
- 实现复核摘要：`sha256:f2e9c646e906bf509caeba54738a2a1fa14cfcd31e9e9921d8a0548add1a5407`
- Fixture：T108真实prepare失败的独立修复：冻结schema31原产品源加5生产文件，实际Adapter→authenticated Handler→Client→Consumer；受控native命令/SMTP/ledger，真实0700/0600私有证明文件。当前主树schema36集成不等于已实机复测。
- 目标能力：`go`、`filesystem`、`process`
- Oracle 来源：`api`、`filesystem`、`error-contract`、`return-value`、`runtime`
- 有效性证明：`counterexample`
- 有效性证据：T117 validation-summary-r1 1488af25db840d16cb3f5f5a3d708ab62f52a73f9a17bd9a6dbe446e06fa5888及root-review c018fc7caa4fbde712cfaa1abda6e3749ce47a43befdbc096a7cbe9da311a3db；原码相同新测试实际FAIL，5top59sub增量PASS/0SKIP。仅受控组件，非真实TLS/PG/native部署/VM重启，未提升T108验收。
- 超时：`10m`
- 敏感数据：只使用受控测试材料；实际私有证明/原始邮件/native credential均不写公共结果，也不输出个体凭据摘要。公开报告仅固定类别、源码制品SHA与计数。

前置条件：

- 保留R11 T108 prepare真实FAIL、clean场景native-queued历史原始操作数以及整例后续未执行状态；原T108的146/source与34/cold断言和全部预算不改。
- 唯一真实Client的非最终成功观察仍为HTTP503+固定intake-pending+精确ErrIntakePending；nil非终态仅为进程内受信Native抽象契约，不声称已部署其他producer。
- 最终9源/773完整source/selected Linux1989、Mac1879、产品2472输入已冻结；增量5top59sub PASS含r2的17成功子例，不能称在r4全部重跑。
- r1平台输入遗漏、r2/r3新fixture失败与同测试原生产码真实FAIL均保留；仅针对失败或此前未执行的新组补测，没有重跑旧已通过案例。
- 正常schema31制品须重建Mail/DMS/anasd/cloudrelay及mail-hook/官方包/镜像；Core367完整相同输入可复用。完整新T108须全新scope，组件PASS和编译不替代实机。

执行步骤：

- 实际Adapter持久queued/native-delivery/250原receipt，并以当前postqueue/postcat私有token绑定及完整intent/input/filter/ready私有字节验证正常等待；不得依赖queueID、日志或邮件header单独认定。
- 原生调用开始时只为本次已由原durable规则准入的调用加进程内标记；当前调用可观察pending，异常或正常返回清除，新的proof对象不能从磁盘started恢复活跃权威。
- 实际authenticated Handler保留HTTP503并返回固定类别，Client维持长度、未知字段、ID/mailbox/SHA及状态严格解码；旧泛化unavailable或混合/包装pending一律不改判。
- 实际Consumer先精确receipt匹配并执行原native→native CAS，已证pending仅返回空failure给原Release调度，保留任务、原文与原重试；没有新native提交与来源ACK。
- 同一跨层场景完成真实私有完成证明后，再经实际Client与Consumer原逻辑确认stored并唯一ACK/Release，整个过程native提交仍只有一次。
- 以精确原f6生产源码执行同一跨层新测试作负控，必须观察真实native-queued失败而非编译失败；新版本通过不覆盖原失败证据。

可观察断言：

- 精确queued/native-delivery/250/unreleased与当前私有证明链同时成立才允许生产wire typedpending；没有完成证明绝不提前ACK。
- 已存在的故障历史仅由原真实阶段前进恢复，pending读取不伪造恢复，不增加新故障；原lease/backoff/工作90秒与Release3秒不变。
- 真实I/O、quota、拒绝、unknown、私有文件损坏、身份不符与重启后仅剩started记录仍是故障。
- 进程内nil prepared/submitting/queued分支同样先原identity与CAS且仍unfinished；ACK阶段收到任何pending仍拒绝。
- 5个新top、59个不同sub的增量结果与原码FAIL由原Go JSON事件重建，0SKIP；正常实机T108未通过前R054维持未完成。

反例与故障路径：

- queue读取失败/错误私有token、缺intent/ready、input或filtered损坏、宽权限文件、symlink、孤立delivery与损坏completion均不能变成正常等待。
- 原native attempt为unknown/refused/quota/temporary/rejected、取消context或native配置读回失败均保留failure。
- HTTP200/202/500、旧error或空error、错误check/code、released、非queued状态、错ID/mailbox/digest、未知JSON字段和读失败拒绝typedpending。
- wrapped/joined pending、ledger CAS失败、ACK阶段pending及身份漂移不可清除failure或推进ACK。
- 磁盘started没有本进程标记时拒绝；受控panic清除短标记且保持未知，不重新提交。

清理：

- 正常结束本例受控连接/listener及临时文件，保留原JSON事件、全部失败、完整源码与输入摘要。
- 本案例不启动或复活VM、不改宿主服务、不执行Core或DNS操作；后续完整实机场景由唯一runtime_owner按原独立scope和收尾预算另行准入。

执行入口：

```bash
go test ./modules/mail/dms -count=1 -timeout=2m -run '^TestNativePending(RequiresExactPrivateProof|InFlightIsNotRecoveredFromDisk|WireRequiresExactNonfinalCategory|ProducerHTTPClientConsumer)$'
go test ./modules/mail/ingress -count=1 -timeout=2m -run '^TestNativePendingConsumerKeepsFailureAndACKBoundaries$'
```

有效性验证入口：

```bash
go test ./modules/mail/dms -count=1 -timeout=2m -run '^TestNativePending(RequiresExactPrivateProof|InFlightIsNotRecoveredFromDisk|WireRequiresExactNonfinalCategory|ProducerHTTPClientConsumer)$'
go test ./modules/mail/ingress -count=1 -timeout=2m -run '^TestNativePendingConsumerKeepsFailureAndACKBoundaries$'
```

## `MAILMOD-T-110` 真实原生四类出站结果经生产采集、持久状态与实际管理界面验收

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-045`
- 需求复核摘要：`sha256:a7f03c86e714b636fa7511e863a2248f386eaf215c1ab62a3981a2e2fd03403c`
- 实现复核摘要：`sha256:9f8176adc15b8144072018a6158e365c8d890d3236fc734769e13785ff9c1e2d`
- Fixture：冻结schema32正式制品ceaa450b…及公开包f78a1c3a…，独立nan@nans.lan测试VM/唯一owner；真实Core ConfigService/Secret、正常Console与Mail登录、受控TLS SMTP peer、原生Postfix采集timer/reader、真实PG/API/DOM。
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`、`browser`、`process`、`network`
- Oracle 来源：`api`、`database`、`filesystem`、`network`、`runtime`、`ui`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：原完整静态及owner/close审查保留；R13原bridge-construction实际FAIL、guest0，strict-root issuer最小修正已通过真实R14 bridge-ready。R14 guest1在native-master-override-layout实际FAIL，四封提交/两个DOM均0；原finally配置Secret精确恢复/健康/daemonstop与完整正常close均PASS，全部原FAIL保留。真实sealed postconf原输入使旧oracle负控同FAIL；只修正式等号展示/固定loopback service一处regex，31新增定向边界PASS，原57require及其他模块字节、全部timer/4800/队列/DOM/恢复断言不动；只传递guest/bridge pins。该局部验证不是整例PASS，R15新尝试仍须完整冻结与新scope准入。 后续R16 readiness实际FAIL/0提交，独立两种readiness问题经52定向控制和4旧负控修复；R17新scope readiness通过且实际提交permanent一次，在actual-unique-native-acceptance-missing失败，后3封和DOM未执行。原finally配置/Secret/queue/健康/daemon与正常关闭均PASS，四份原始宿主基线逐字一致/all7无排除；不能覆盖case FAIL。新严格cleanup配置选择与精确程序名修复由原sealed native字节证明：旧2实际断言FAIL，新共同10top27sub PASS/0SKIP，全部741个原require保留。新scope完整复测仍待执行；原4800/队列/DOM/恢复门不减。
- 超时：`220m45s`
- 敏感数据：真实会话/收件人/native凭据/DSN与原始邮件仅本scope0600私有输入证据，不公开值或个体凭据摘要；公共结果只固定状态类别、时间、计数与源码制品摘要。

前置条件：

- 原T107三独立真实PostgreSQL组已实际PASS且完整恢复，复用已核证据不重跑。T110已有R14/R16/R17实际失败，原件与分别正常恢复/关闭结果保留；本次解析修复和登记更新不计整例PASS。
- 登记commands是两个实际底层入口的精确签名；必须由当前完整冻结的唯一formal owner先启动同attempt桥并收到ready，再仅一次启动guest，不能按列表顺序手动执行。每个新scope以实际identity/commonSHA与唯一顶层FINAL绑定，guest-owner-contract/bridge-binding由已审生成器产生。
- 完整输入冻结覆盖七个正式案例源码、既有primitive/transport/产品/fixture、唯一owner、初始capture与1945正常close；guest和bridge只顶层FINAL切换，逆向匹配各自reviewed False全字节SHA。实际cleanup程序从原只读postconf精确绑定，明确拒绝任意前缀或缺失配置。
- 新租期仍固定14400秒，任何换窗口不重置；build/bootstrap/tunnel后且初始capture前必须剩13245=310+10990+1945，原90 owner envelope/4800自然窗口不缩短。post-release450仅在已证停止后导出本地核验。
- 旧R11 T108及宿主full/protected基线FAIL保留；新scope独立fresh完整before/running/after，不能忽略fwupd或改物理既有服务。预算不足先正常收尾再全新scope。
- 固定四封可控邮件仅送本例预声明受控peer；没有公网收发、最终收件箱投递、R074逐收件人账本或schema32冷恢复验收声明。

执行步骤：

- 原正常enrollment/Full Console/受限service token/Unix socket/Core apply完成初始native capture；真实旧public config、ETag及Secret set/unset/value状态先密封。
- 只读核原生queue/collector timer展开参数、当前reader身份和submission/submissions所指sender-cleanup及其精确syslog_name；实际日志解析显式使用postfix/sender-cleanup/cleanup。观察生产collector初始游标与健康；同域受控TLS relay仅正常ConfigService配置，无postconf、SQL租期或时钟修改。
- 四封各仅一次初始提交：真实550永久拒绝和相应DSN、peer正常关闭后真实连接失败、真实rate451及quota451。保留每封原queueID/byte-exact DATA/原生事实，不将SMTP250或本地字段冒充最终投递。
- 真实原调度自然重试连接/rate/quota并在原4800观察窗口内等待同queueID的250；不flush/requeue/delete，不保证4800必定完成，超时保持实际未证及原待投队列。
- 运行实际生产collector，读取原private native/PG原始操作数，再在真实同版本repeatable-read前后观察管理API和20行实际DOM；桥只协调固定before-original-restore与after-original-restore两阶段，每阶段一次正常capture与一次observer。
- 长自然等待前正常停止原管理daemon；之后新0700目录、正常30m Console TLS/CSRF/session重新授权，保留新旧grant边界，不延长或复用已到期会话。
- 按原strong ETag与Secret CAS精确恢复配置，原10服务健康/queue空、旧reader事实保留及真实restart gap；再由实际API/UI观察恢复后的持久状态，不伪造状态与响应。
- 原case/guest/bridge与四browser ledger均终态、配置已恢复后，按完整1945依次seal/export、Core正常stop一次、stop证据、Btrfs/loop清理、原tunnel正常stop、release一次、wait55、全量宿主基线与holder身份核对。

可观察断言：

- 各类状态来自实际原生投递事实，经真实生产timer/collector入PG并由实际API/DOM读出；日志、配置、模拟响应或组件PASS单独均不足。
- 同一受控mail original queue incarnation及byte-exact peer DATA保留；自然重试前后qid相同，连接失败/rate/quota/permanent事实不能互相借用。
- 实际20行DOM与同版本PG/API逐项一致，来源/队列/错误摘要保持安全；reader discontinuity显示unknown/restart-gap，不倒填完整历史。
- 每个capture保留140进程+30正常cleanup+20返回共190；每observer保留45+30+20共95；owner 10900观察+原90 envelope，所有原native/finally时间边界不变。
- 原配置与原Secret精确恢复、队列空和健康完成才计case PASS；cleanup未知或peer/daemon未终态时停止后续，绝不重放未知操作或提前宣称PASS。
- 完整新scope最终七项宿主基线和实际进程出生身份核对单独保留，case成功不能覆盖宿主cleanup失败。

反例与故障路径：

- 旧T107任一非PASS/SKIP、产品/fixture/peer/脚本SHA不符、预算不足或旧VM已结束均拒绝启动。
- 原生accepted结果未知、queueID/occurrence混淆、collector discontinuity、同版本窗口漂移、旧reader或伪造UI/native响应不得完成断言。
- 4800内未自然完成、队列仍在、Core/Secret CAS未知、peer停止未确认或管理daemon未归零，保留原始结果并交唯一owner只读inspect，不复跑/强杀。
- 错误nonce/VM/person/mailbox/原请求bytes、过期或被重用的管理员上下文、browser cleanup/原publication未知均不得发布成功handoff。
- 原宿主fwupd或其他字段不相等保留真实FAIL，不用新scope或case成功覆盖。

清理：

- 任何FAIL/unknown立即保留原case/bridge/driver/operation/runner与所有受控peer/daemon ledgers；只有已知状态才制定一次正常收尾，未知Core/SMTP/capture不能重放。
- 成功按1945原close全链执行；先完整原始证据再正常Core stop、Btrfs/loop、tunnel、release、wait55、完整宿主基线。关闭的VM不可复活，不能延长原lease。
- post-release450用于已停止后的physical报告导出与本地逐文件摘要核验；不借此继续VM或场景。

执行入口：

```bash
python3 test-env/scripts/server-mail-outbound-results-e2e.py --fixture "$MAIL_OUTBOUND_RESULTS_FIXTURE" --fixture-sha256 "$MAIL_OUTBOUND_RESULTS_FIXTURE_SHA256" --state "$MAIL_OUTBOUND_RESULTS_STATE" --output "$MAIL_OUTBOUND_RESULTS_OUTPUT" --helper "$MAIL_OUTBOUND_RESULTS_HELPER" --anasd "$MAIL_OUTBOUND_RESULTS_ANASD" --core-primitives "$MAIL_OUTBOUND_RESULTS_CORE_PRIMITIVES" --log-primitives "$MAIL_OUTBOUND_RESULTS_LOG_PRIMITIVES" --oracle "$MAIL_OUTBOUND_RESULTS_ORACLE" --observation-peer "$MAIL_OUTBOUND_RESULTS_OBSERVATION_PEER" --admin-capture "$MAIL_OUTBOUND_RESULTS_ADMIN_CAPTURE" --dom-observer "$MAIL_OUTBOUND_RESULTS_DOM_OBSERVER" --product-manifest "$MAIL_OUTBOUND_RESULTS_PRODUCT_MANIFEST" --owner-contract "$MAIL_OUTBOUND_RESULTS_OWNER_CONTRACT" --owner-contract-sha256 "$MAIL_OUTBOUND_RESULTS_OWNER_CONTRACT_SHA256" --expected-vm-id "$MAIL_OUTBOUND_RESULTS_EXPECTED_VM_ID" --hard-deadline-utc "$MAIL_OUTBOUND_RESULTS_HARD_DEADLINE_UTC"
python3 test-env/scripts/mail-outbound-results-browser-handoff.py --binding "$MAIL_OUTBOUND_RESULTS_BROWSER_BINDING" --binding-sha256 "$MAIL_OUTBOUND_RESULTS_BROWSER_BINDING_SHA256"
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-outbound-results-e2e.py --fixture "$MAIL_OUTBOUND_RESULTS_FIXTURE" --fixture-sha256 "$MAIL_OUTBOUND_RESULTS_FIXTURE_SHA256" --state "$MAIL_OUTBOUND_RESULTS_STATE" --output "$MAIL_OUTBOUND_RESULTS_OUTPUT" --helper "$MAIL_OUTBOUND_RESULTS_HELPER" --anasd "$MAIL_OUTBOUND_RESULTS_ANASD" --core-primitives "$MAIL_OUTBOUND_RESULTS_CORE_PRIMITIVES" --log-primitives "$MAIL_OUTBOUND_RESULTS_LOG_PRIMITIVES" --oracle "$MAIL_OUTBOUND_RESULTS_ORACLE" --observation-peer "$MAIL_OUTBOUND_RESULTS_OBSERVATION_PEER" --admin-capture "$MAIL_OUTBOUND_RESULTS_ADMIN_CAPTURE" --dom-observer "$MAIL_OUTBOUND_RESULTS_DOM_OBSERVER" --product-manifest "$MAIL_OUTBOUND_RESULTS_PRODUCT_MANIFEST" --owner-contract "$MAIL_OUTBOUND_RESULTS_OWNER_CONTRACT" --owner-contract-sha256 "$MAIL_OUTBOUND_RESULTS_OWNER_CONTRACT_SHA256" --expected-vm-id "$MAIL_OUTBOUND_RESULTS_EXPECTED_VM_ID" --hard-deadline-utc "$MAIL_OUTBOUND_RESULTS_HARD_DEADLINE_UTC"
python3 test-env/scripts/mail-outbound-results-browser-handoff.py --binding "$MAIL_OUTBOUND_RESULTS_BROWSER_BINDING" --binding-sha256 "$MAIL_OUTBOUND_RESULTS_BROWSER_BINDING_SHA256"
```

## `MAILMOD-T-116` 跨 Mail/Portal 当前双权限、一次目录移交与持久未知恢复

- 级别：`contract`
- 覆盖需求：`MAILMOD-R-068`
- 需求复核摘要：`sha256:b47d081a1cb29f4e1110ebd339b5dccf7d3ed4cceb9ac2b02a87c1f1a225e65c`
- 实现复核摘要：`sha256:8428c0ee26047448f7e8a45e295718f4ab229929c294fb255deac8a4af019833`
- Fixture：冻结 schema37，现有目录接口模型、真实受控 TLS 及 net/http 权限边界、持久 Portal 私有 journal、受控浏览器；四 PG 顶层各 fresh model DB/独立 role。没有正式 AD/Portal/Mail 服务或公开来源实机。 上述schema37四PG为已保存历史子集；另有私有schema40 native receiving迁移/Union子集，正常基础产品仍schema32。Union独立使用SQL37旧source经正常Migrate38/39/40建立legacy-unverified，再登记受控deployment facts；生产missing-gate拒绝和原业务断言保持，不作为E activation或完整R068证明。 另登记schema43 NativeDirect零来源受控PG契约：fresh anas_mail_model_1025，管理员/Directory/Portal/Native为明确受控typed输入，仅验证实际PG持久化、当前策略/成员/epoch/CAS、原reservation fence和首次消费；不证明实际DMS、AD、Full、内容迁移或公网最终投递，执行状态由配对计划单列。
- 目标能力：`go`、`database`、`filesystem`、`process`、`browser`
- Oracle 来源：`api`、`database`、`error-contract`、`return-value`、`runtime`、`ui`
- 有效性证明：`counterexample`
- 有效性证据：固定实际接口、并发/撤权/失效/未知和完整前像反例。23顶层159子节点为增量组合、5受控UI；R21冻结schema37四PG真实PASS/0SKIP，原owner47f2仍FAIL：实际-test.timeout=120s与采集器预期2m同为120秒，后续a95只读补封/6fe验证视图没有重跑；620fe独审确认fresh DB/role、完整库存与正常关闭。真实AD/公开来源和当前schema39未由此证明，全部原FAIL保留。
- 超时：`40m`
- 敏感数据：真实DSN/role密码只在0600输入，机器票据/person session/CreateBind从不打印或跨端转发；公开审查只代码/文件SHA与安全分类计数。

前置条件：

- 根已独立审定并正常精确CAS合入全部63路径，迁移37已真实存在，旧1—36名称与SQL字节不改；最终组合源的迁移元数据与门禁仍须按实际冻结源更新，登记不等于执行。
- 按已封原始增量组合23个不同Go顶层/159子节点及5项受控UI；没有在最终源重跑所有函数。保留Core config路径、GUID二进制测试夹具、Forward token测试夹具和编译错误原失败。后续实际验收不无理由重复这些已完成测试。
- R21冻结schema37 ELF141d四个PG真实PASS/0SKIP；原owner47f2因120s/2m采集词形断言仍为FAIL，a95只读补封与6fe验证视图仅补齐原始证据、没有重跑或改写owner；各独立新建无mail schema的anas_mail_model_1025和随机专属role；0600 MAIL_STORE_TEST_CONFIG；MAIL_ADDRESS_TRANSFER_TEST=1，升级项额外MAIL_ADDRESS_TRANSFER_UPGRADE=1。
- PG每项原helper90秒/test120秒/进程150秒不缩减；完整stage/provision/export/正常close另由唯一owner冻结，40m案例不授权启动scope。
- 8语言页面仅实际服务器tuple和版本，不信客户端actor/proof/pass。远端403，以及未声明或缺当前完整原生证明的无source/direct-only，不以受控模型填PASS。新增显式NativeDirect的PG局部证据与实机、外部门分开记录。
- 主需求仅R068；本例组件与PG不能代替原人箱内容/Roundcube/旧暂存来源及真实双端点/AD端到端验收。
- 新增schema43 Direct零来源PG入口须先显式设置MAIL_DIRECT_TRANSFER_TEST=1，并通过原MAIL_STORE_TEST_CONFIG提供0600私有配置和fresh anas_mail_model_1025；下列go test命令与必需环境前提共同使用，未设置开关导致的SKIP不计验收通过。

执行步骤：

- 验证Core前向与反向精确source/target/workspace/purpose/body一次票据、两个当前独立grant、Mail Unix/Portal HTTPS方向和控制台权限注册。
- 验证Portal真实当前IAM与目录模型、固定受信回调、原会话/consent和短证明时限；每次LDAP写入前双控制器当前人员权限。
- 目录模型核个人alias和additional默认/精确claim CAS、未知响应仅原操作readback、不重复claim/Add；原其他资源和普通alias.remove语义不改。
- 来源实际HTTP读取模型核精确来源/代际、完整规则分页、旧址关闭和剩余默认存在；通用未知/wildcard/缺页/403/forward intent不匹配拒绝，无provider写入。
- Mail和Portal实际handler/受控浏览器核当前授权、原tuple、明确确认、version冲突、未知回应停写；GET读取持久操作但保留外围真实权限复核。
- 从空Review开始：Mail先保存再绑定同一Review，Portal明确确认后Mail才能确认；提前确认、授权过期/Portal重启、绑定失败/响应丢失、重复/并发、内容不一致及已开始效果均按固定边界处理，重试不更新同意或重复效果。
- 第一fresh PG核并发唯一effect、unknown后重开Store不重发，原address归属保持。
- 第二fresh PG核真实原Withdrawal proof与exact original session/GUID/consent/epoch/effect callback，变更均拒绝。
- 第三fresh PG用实际pg_blocking_pids确认owner先于session/effect，撤权后零effects。
- 第四fresh PG从真实36旧表与授权/history种子升级37，所有旧表/列/完整行/checksum保留，三新表空且重复Migrate不改。

可观察断言：

- 机器票据不能提供人员建号/维护权限；同GUID两当前会话+原明确确认都需要，外部effect前重新核验。
- 只有原持久started赢家执行一次；超时/重启/丢失确认不续期、不重放UserAdd或claim。
- 原默认替换/撤销及RecordAddressWithdrawal严格条件保持，未经适用来源及完整原生下游确认不新开放；旧未声明或缺完整当前Native证据的direct-only、未知及403路径仍拒绝。受保护NativeDirect的零来源分支单独核验当前策略、显式v2历史、真实PG零成员和原reservation fence；局部模型通过不代表公网或完整移交通过。
- 新生产只用真实服务端tuple、来源读取和目录readback；浏览器不能提供证明，私有session/ticket/credential不出public JSON/错误。
- 旧箱/邮件/草稿/附件/contacts/RC与旧接受source任务不移动，本例尚未实际核全内容；目录complete不等ready/publicpass。
- 四PG须真实PASS/0SKIP及完整清理；R21冻结schema37四项达成但原owner47f2 FAIL单独保留，只读补封不得改称owner PASS；编译、模型、受控HTTP/browser和这些PG均不代表当前schema39、双服务实机或完整R068通过

反例与故障路径：

- 错workspace/purpose/body/source/target/grant/Unix方向、过期/重复ticket以及未注册权限拒绝。
- 两端身份不一致/当前管理或create权限移除/原session变化/精确tuple或配置变更/撤权发生在peer后拒绝实际writer。
- 无确认、用新Portal绑定隐式确认旧review、重复操作版本、unknown新Add、晚到响应不能恢复授权。
- 原source/public旧地址仍在、默认缺失、wildcard/未知规则/缺页/重复id/provider403/无forward intent均不得通过。
- 数据库非model/已有mail schema/缺flag/SKIP/未知SQL写或清理未完成，不当PASS。

清理：

- 新PG按精确owner关闭tx/clients、导出私有证据、核ownership后正常DROP专用DB/role；完整清单回原像才下一项，不强杀或盲重放。
- 本地TLS模型/浏览器只关闭自身资源，保留各修订原始日志、编译失败、fixture失败和全部冻结输入。

执行入口：

```bash
go test ./modules/mail/store -run '^TestPostgreSQLAddressTransferClaimRemovalCarriesConsent$' -count=1 -timeout=120s
go test ./internal/serviceauth -count=1 -timeout=2m -run '^(TestMailTransferReverseTicketsBindOriginalExpiryAndCurrentPair|TestMailTransferReviewTicketCannotAuthorize|TestMailTransferTicketConfigAndEnvelopeNarrow|TestMailTransferTicketsBindCurrentDistinctServices|TestMailTransferTicketsOnceExpiryAndBounds)$'
go test ./internal/api/httpapi -count=1 -timeout=2m -run '^(TestOpenAPITracksImplementedSurface|TestServiceMailTransferMachineOnlyRouteBoundaries|TestServiceMailTransferReverseListenerAndPurposeBoundaries)$'
go test ./internal/consoleconfig -count=1 -timeout=2m -run '^(TestMailTransferReverseRegistrationRequiresExactSocketPair|TestMailTransferServiceGrantPairIsExplicit)$'
go test ./internal/directorymail -count=1 -timeout=2m -run '^(TestTransferAuthorityWireRequiresExactStepAndShortActualObservation|TestTransferDirectoryManagementReceiptIsNotCoincidentalState|TestTransferDirectoryOneClaimCASAndUnknownReadback)$'
go test ./modules/mail/service -count=1 -timeout=2m -run '^(TestAddressTransferCallbackRequiresLiveOriginalAuthority|TestAddressTransferHistoryIsLedgerReadWithFreshAuthorization|TestAddressTransferLocalWriteAuthorityIsCheckedAfterPeer|TestAddressTransferReviewConflictsDoNotOverwrite|TestAddressTransferReviewRechecksMailAuthority|TestAddressTransferReviewStoresThenBindsAndRetries)$'
go test ./modules/mail/ingress -count=1 -timeout=2m -run '^(TestTransferForwardObservationReadsEveryPageAndRejectsAmbiguity|TestTransferSourceObservationNeedsExactCurrentReadOnlyProof)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestAddressTransferPrivateMaterialAndPhaseBoundaries$'
go test ./modules/user_portal/portal -count=1 -timeout=2m -run '^(TestPortalTransferCurrentAuthorityUsesIAMAndExactDirectoryPerson|TestPortalTransferEveryLDAPWriteRechecksCurrentAuthority|TestPortalTransferJournalDurableOnceAndCorruptionRefusal|TestPortalTransferReverseCallbackConfinesTicketsAndOriginalExpiry|TestPortalTransferReviewConcurrentAndStartedEffects|TestPortalTransferReviewConsentBindsActualStoredTuple|TestPortalTransferReviewIsPublishedBeforeExplicitConfirmation|TestPortalTransferReviewRejectsUnboundRequests|TestPortalTransferReviewRenewsOnlyUnconfirmedAuthority)$'
npm run test:mail-address-transfer-ui
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLAddressTransferOnceUnknownAndReconnect$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLAddressTransferCallbackExactSessionEpochAndProof$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLAddressTransferOwnerBeforeSessionAndEffect$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLAddressTransferUpgrade36PreservesEveryOldRow$'
go test ./modules/mail/store -run '^TestPostgreSQLDirectAddressTransferZeroSources$' -count=1 -timeout=120s
```

有效性验证入口：

```bash
go test ./internal/serviceauth -count=1 -timeout=2m -run '^(TestMailTransferReverseTicketsBindOriginalExpiryAndCurrentPair|TestMailTransferReviewTicketCannotAuthorize|TestMailTransferTicketConfigAndEnvelopeNarrow|TestMailTransferTicketsBindCurrentDistinctServices|TestMailTransferTicketsOnceExpiryAndBounds)$'
go test ./internal/api/httpapi -count=1 -timeout=2m -run '^(TestOpenAPITracksImplementedSurface|TestServiceMailTransferMachineOnlyRouteBoundaries|TestServiceMailTransferReverseListenerAndPurposeBoundaries)$'
go test ./internal/consoleconfig -count=1 -timeout=2m -run '^(TestMailTransferReverseRegistrationRequiresExactSocketPair|TestMailTransferServiceGrantPairIsExplicit)$'
go test ./internal/directorymail -count=1 -timeout=2m -run '^(TestTransferAuthorityWireRequiresExactStepAndShortActualObservation|TestTransferDirectoryManagementReceiptIsNotCoincidentalState|TestTransferDirectoryOneClaimCASAndUnknownReadback)$'
go test ./modules/mail/service -count=1 -timeout=2m -run '^(TestAddressTransferCallbackRequiresLiveOriginalAuthority|TestAddressTransferHistoryIsLedgerReadWithFreshAuthorization|TestAddressTransferLocalWriteAuthorityIsCheckedAfterPeer|TestAddressTransferReviewConflictsDoNotOverwrite|TestAddressTransferReviewRechecksMailAuthority|TestAddressTransferReviewStoresThenBindsAndRetries)$'
go test ./modules/mail/ingress -count=1 -timeout=2m -run '^(TestTransferForwardObservationReadsEveryPageAndRejectsAmbiguity|TestTransferSourceObservationNeedsExactCurrentReadOnlyProof)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestAddressTransferPrivateMaterialAndPhaseBoundaries$'
go test ./modules/user_portal/portal -count=1 -timeout=2m -run '^(TestPortalTransferCurrentAuthorityUsesIAMAndExactDirectoryPerson|TestPortalTransferEveryLDAPWriteRechecksCurrentAuthority|TestPortalTransferJournalDurableOnceAndCorruptionRefusal|TestPortalTransferReverseCallbackConfinesTicketsAndOriginalExpiry|TestPortalTransferReviewConcurrentAndStartedEffects|TestPortalTransferReviewConsentBindsActualStoredTuple|TestPortalTransferReviewIsPublishedBeforeExplicitConfirmation|TestPortalTransferReviewRejectsUnboundRequests|TestPortalTransferReviewRenewsOnlyUnconfirmedAuthority)$'
npm run test:mail-address-transfer-ui
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLAddressTransferOnceUnknownAndReconnect$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLAddressTransferCallbackExactSessionEpochAndProof$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLAddressTransferOwnerBeforeSessionAndEffect$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLAddressTransferUpgrade36PreservesEveryOldRow$'
```

## `MAILMOD-T-114` 可信原生发信实例、逐收件人持久结果与本人邮箱观察

- 级别：`contract`
- 覆盖需求：`MAILMOD-R-074`
- 需求复核摘要：`sha256:f718386c6e55d10d363bb9bc5d8ac0b15e797078d3d0050c94f7f102a88bf7a9`
- 实现复核摘要：`sha256:1dab3aa637f73c07b1e9dd6793dd45e37e4d0a794e2e73b1a0b50098b49ea550`
- Fixture：冻结 schema35/R074 源；真实本地文件与受控 TLS 的原生日志合同、受控 API 的真实产品 DOM、3 项各全新独立 model PG 库。原生投递/正式权限/正常冷恢复另待完整场景，不由本例纯组件替代。
- 目标能力：`go`、`database`、`filesystem`、`process`、`browser`
- Oracle 来源：`api`、`database`、`error-contract`、`return-value`、`runtime`、`ui`
- 有效性证明：`counterexample`
- 有效性证据：local-validation-r1 冻结 981 个项目输入，新 Go 11top85sub PASS；Linux main/store.test 仅编译；controlled UI r1 环境 FAIL 原存，r2 同源 4/4 PASS。原编译阶段3PG未执行的历史记录保留；随后R21冻结schema35三项真实PG PASS/0SKIP、fresh库/role与完整库存恢复，经620fe审件核定，仍无正式native/cold结果。 最终postgres-coverage-r2只补上述真实旧授权/确定双顺序且Linux ELF编译成功；其三PG后来按原c690bd ELF在R21执行通过，原11组与4UI未为此重跑；不外推当前schema39。
- 超时：`40m`
- 敏感数据：实际 DSN/role/cookie/token/私有 native tuple 只在专属 0600 证据；公共结果只安全状态/原因、必要本人 recipient 与时间。不要输出私有凭据值或摘要；源码 SHA 仅用于制品绑定。

前置条件：

- R07431路径与真实迁移35已经正常合入，旧1—34 SQL字节/顺序不改；随后D36、R06837为真实追加。当前主树与目标冻结源须分别完整绑定；本例三PG使用已封postgres-coverage-r2 schema35 ELF c690bd11fe860d2f0fecb5e8134ad0a323fd4176656576fa781d57a74e51b16f，不将该旧快照组件执行冒称最终组合源整体验收。登记或编译不是PASS。
- 本地新增 11 顶层/85 子例已 PASS、0 SKIP；4 项 controlled UI 首次因默认浏览器不存在而 hookFailed，原件保留，后用本机既有 Chrome 同源 4/4 PASS。不为登记重跑原 T105/T100/T106/T107/T112/T113 或旧迁移矩阵。
- 三 PG 各自使用唯一 owner 新建的无 mail schema 的 anas_mail_model_1025、专属随机 role，0600 MAIL_STORE_TEST_CONFIG JSON {dsn:string}，全部设 MAIL_OUTBOUND_DELIVERY_TEST=1，UpgradeFromV34 另设 MAIL_OUTBOUND_DELIVERY_UPGRADE=1。每函数单独进程，正常关闭/完整 DB 与 role 库存恢复后才下一项。 最终r2合同aaa324cbaa7093f338857f69c5fe85aa4c31e818719a85399cdf4ad5853560f5保留原90/120秒边界，覆盖真实非空旧授权及两个确定采集顺序。
- testDatabase 原 90 秒上下文和每 Go 2 分钟保持；缺 flag/config、SKIP 或仅编译均为 NOT_EXECUTED，不可计 PASS。40 分钟只是案例建议，stage/provision/export/正常关闭/租期完整门槛必须由唯一 owner 单独冻结。
- 受控native DTO/日志只证明解析、关联与事务合同，不是实际DMS投递；正式SASL→Rspamd→qmgr→recipient、正常重启与冷恢复另由T118隔离候选推进，本例仍为组件contract，不借其未执行结果通过。
- 公开数据查询只读并限制本人当前 mailbox 与记录原始 owner；外围真实目录读取与明确拒绝时原安全撤销不改变，管理员身份无越权分支。
- 版本化实际PG：R21使用上述postgres-coverage-r2 schema35 ELF c690bd三项均PASS/0SKIP，含真实非空旧授权与确定双顺序；每顶层独立fresh DB/role、完整库存与精确ELF归零均封存。仅继承该冻结35组件，不称当前schema39、真实native、IAM/LDAP或cold通过。

执行步骤：

- 新 DMS 6 组：从真实临时文件的 SASL birth/qmgr/SMTP/LMTP 固定格式读事件，控制日志替换/改写/重启/截断/旧 qid/重用/缺 birth/无 queue 等反例；私有 TLS 入口和取消严格保留。
- 新 Store 2 组：逐 ordinal reducer 不把重复地址或展开结果提升为唯一成功；batch 精确 source/cursor/sequence/time/allowlist，前 34 SQL SHA 固定，公开 DTO 不含内部身份。
- 新 service 3 组：实际 sender handler 保留 SenderGrant/freshGrant/额度授权，D 专属 guard 与 native 绑定/持久记录按序；本人箱 GET 前后重授权，unknown commit 不重放 SMTP。
- 真实产品 DOM 4 组：逐收件人明确接受/重试/未知，历史 native 事实与新鲜度分离；403 清空旧页，分页保留精确 mailbox，8 语言完整与 textNode 防注入，全部只 GET。
- 第一 fresh PG：实际 IssueCredentials/AuthorizeSubmission→精确 Record，重复操作幂等、租约排他/旧 claim 拒绝；已撤 credential 的可信历史保留、旧 reader session 拒绝、native 代际变化无跨 qid 关联，D 私有 exact proof 不公开。
- 第二 fresh PG：真实并发注册与采集提交，无互相漏关联；8 个独立 occurrence 全部保留，重复地址原 2 ordinal 永久 unknown，整封 qmgr acceptance 单独保留，原授权计数不增加。 r2追加确定的registration-before-native-event-commit和native-event-commit-before-registration两顺序。
- 第三 fresh PG：真实安装 1..34 且写真实 pg_postmaster_start_time 的旧运行状态；旧全部表/行/checksum/活跃 poll lease/history/sequence 完整前后比较，正常 Migrate 到 35 仅新增空 delivery 表，再次 Migrate 不改事实。 r2在升级前按正常StageMailbox/ConfirmMailbox/AdmitSession/IssueCredentials/SenderGrant/AuthorizeSubmission写一条真实旧授权，不先调用新delivery Record。

可观察断言：

- 原始 envelope recipient 向量和实际授权 credential/owner/mailbox/session/epoch 固定；只有同代际真实 native SASL birth 及 qmgr acceptance 才产生对应事实。From/header/Message-ID/latest timestamp 不用于证明归属。
- bound 是 message occurrence 关联，不等于逐收件人成功；重复、alias 展开、缺 queue、事件缺口与冲突保留 unknown。上游接受不证明收件箱/阅读；bounce-created 不证明通知已投递。
- 事件、cursor、lease/version 和持久 projection 同一事务；无确认 commit 不重发，旧 lease 或冲突 payload 不推进。观察器无 SMTP/队列控制能力。
- 本人 mailbox 原 owner 限制、真实当前会话/目录/epoch 前后重核，分页不能切别人的记录；公开 JSON 无 credential/login/qid/scan/occurrence/raw reply。
- 三PG验收须真实PASS/0SKIP及完整清理；R21已按冻结schema35完成三项。该组件结果不能补正式native、实际IAM/LDAP、正常备份恢复、当前schema39或完整R074验收

反例与故障路径：

- 旧日志或 observer 重启、历史 tombstone 丢失、qid 复用/未认证 birth、无 qmgr/收件人数不符、alias 展开、重复收件人不能按最新记录赋正向归属。
- log symlink/替换/截断/同 inode prefix 改写/超限/无法解析，游标跨 source 或 sequence gap，事件 payload/time/category/private raw 注入拒绝或明确缺口。
- 外部请求 header/原始 From 伪造、错 sender/原 credential、canary 不可确认 CAS、native bind/Store commit 未知不得通过 DATA 授权或重复提交。
- 本人读取时会话撤销、目录拒绝、owner/epoch 改变、恶意 pagination、字段缺失/未知 enum 不能保留旧页面或显示伪成功。
- PG 缺 flag/旧库/非 model/cleanup 不完整或未知 SQL 结果不计通过；冻结源码中的受控 PG facts 不冒充实际原生日志。

清理：

- 本地测试仅清理自有文件/TLS listener/浏览器上下文；保留首次 hookFailed 和所有原 Go JSON/stdout/stderr/source manifests。
- 真实 PG 每项正常结束自己的连接/事务，唯一 owner 确认精确 ELF0/0clients、正常 DROP 本例 DB/role 后核完整库存，不 FORCE/kill-by-name，不重放 unknown；之后才准入下一项。

执行入口：

```bash
go test ./modules/mail/dms -count=1 -timeout=2m -run '^(TestOutboundDeliveryRealFileLifecycleAndReplay|TestOutboundDeliveryNeverUsesLatestQueueOrOldLog|TestOutboundDeliveryGapAndAliasSafety|TestOutboundDeliveryBoundedJournalAndRequestVectors|TestOutboundDeliveryPrivateTLSContract|TestOutboundDeliveryDuplicateEnvelopeRetainsOnlyMessageAcceptance)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestOutboundDeliveryReducerRequiresActualAcceptance|TestOutboundDeliveryBatchAndMigrationContract)$'
go test ./modules/mail/service -count=1 -timeout=2m -run '^(TestOutboundDeliverySenderNativeRecordAndCanaryBoundary|TestOutboundDeliveryPublicMailboxReadReauthorizes|TestOutboundDeliveryCollectorDoesNotReplayUnknownCommit)$'
npm run test:mail-outbound-delivery-ui
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLOutboundDeliveryOwnershipReplayAndRestart$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLOutboundDeliveryConcurrentRegistrationAndFacts$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLOutboundDeliveryUpgradeFromV34$'
```

有效性验证入口：

```bash
go test ./modules/mail/dms -count=1 -timeout=2m -run '^(TestOutboundDeliveryRealFileLifecycleAndReplay|TestOutboundDeliveryNeverUsesLatestQueueOrOldLog|TestOutboundDeliveryGapAndAliasSafety|TestOutboundDeliveryBoundedJournalAndRequestVectors|TestOutboundDeliveryPrivateTLSContract|TestOutboundDeliveryDuplicateEnvelopeRetainsOnlyMessageAcceptance)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestOutboundDeliveryReducerRequiresActualAcceptance|TestOutboundDeliveryBatchAndMigrationContract)$'
go test ./modules/mail/service -count=1 -timeout=2m -run '^(TestOutboundDeliverySenderNativeRecordAndCanaryBoundary|TestOutboundDeliveryPublicMailboxReadReauthorizes|TestOutboundDeliveryCollectorDoesNotReplayUnknownCommit)$'
npm run test:mail-outbound-delivery-ui
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLOutboundDeliveryOwnershipReplayAndRestart$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLOutboundDeliveryConcurrentRegistrationAndFacts$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLOutboundDeliveryUpgradeFromV34$'
```

## `MAILMOD-T-118` 本人逐封逐收件人原生发送事实、重启未知与未读DATA回包的三独立scope验收

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-074`
- 需求复核摘要：`sha256:f718386c6e55d10d363bb9bc5d8ac0b15e797078d3d0050c94f7f102a88bf7a9`
- 实现复核摘要：`sha256:8240b78256a0dba8f02f5573a191257c0279f57a7f1eaefe7ed87c62fc739b86`
- Fixture：最终正常schema39完整源码、正常5ELF及官方mail Hook/bundle/public pack；真实产品摘要必须在构建及根审后绑定。CASE4公开禁用源码与运行时绑定副本分开；A/B/C仍各自fresh隔离VM，真实LLNG人员、native授权、ConfigService/Secret、原生Postfix/PG及本人UI。
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`、`browser`、`process`、`network`
- Oracle 来源：`api`、`database`、`filesystem`、`network`、`runtime`、`ui`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：现有隔离harness12新纯组PASS；额外自然等待oracle旧源码负控真实ERROR，修后一新组PASS，旧12未重跑。真实native/PG/API/UI三个scope均NOT_EXECUTED；这些局部合同不替代本e2e。 后续仅新增issuer精确62检查/三旧负控与两case readiness本地52检查/四旧负控；Mac真实FS调度与Linux ABI封装分开记录，Linux系统调用执行0。全部原postconf通过组及完整case未重跑。 原R17真实sealed postconf/native字节用于新的局部解析控制：旧T110/T118 pure parser各一实际断言FAIL，新共同10top27sub PASS/0SKIP；该离线回放只证明精确cleanup身份修复，T118 A/B/C实机仍0，原通过组未重跑。 上述“未执行”只描述各历史修订当时的边界；后续真实A失败及各自正常关闭均留在配套计划，未形成A/B/C三者完整PASS。CASE4另有5top39sub受控工具账本PASS；原5秒关闭诊断的两次本机trial没有复现R29失败，不能称其修复或实机通过。最终正常39制品与实际三scope运行仍须独立绑定取证。
- 超时：`675m5s`
- 敏感数据：真实会话、SMTP凭据、原始MIME/DSN、私有native/PG/queue/owner数据只在专属0700目录/0600原件；公共结果不输出秘密值或个体秘密摘要。

前置条件：

- 八个已审CASE4源码及单一工具模块/manifest均精确冻结；仓库guest/bridge默认为False。唯一owner须按已审逐位置绑定表机械更新实际schema/产品/源摘要及唯一入口声明，保留整文件逆证；原业务断言与窗口不变；官方catalog生成不会生成runner，也不授权将False直接改为True。组件、局部诊断和正常编译不计T118实测。
- A/B/C原完整准入13665/13660/13090秒分别另计唯一工具累计30，得到13695/13690/13120；每scope固定14400。原初始native310、case11410/11405/10835、close1945及所有4650/1200/360/4800窗口保持。目录timeout仅三份完整门之和40505秒，不允许跨scope补同M链。
- 原65秒stage/ready/launch保守余量仍独立保留，最终pre-initial gate为13760/13755/13185；14400下实际bootstrap空间640/645/1215。历史R13实际626秒只作风险参考，绝非上界；不足则按已审真实零初始动作分支正常收尾，不延长租期或缩减原窗口。
- 正常39完整source/selected工具闭包、实际产品/官方包/fixture/角色输入、八案例源、shared module78a7与工具manifest373a及原helper/transport逐项绑定；public源码不等同后构建runtime副本。所有原R074标准及未控条件保留。
- 命令只是实际guest/bridge入口签名；唯一owner须先启动bridge并收到真实ready，再一次common.job启动guest。不得手工按commands顺序运行或用旧VM/cookie/native grant代替fresh前置。
- 只有三场景均实际完整PASS才T118 PASS。仍未具备实际R068移交、受控qid复用或DB commit回包丢失证据，不能自动收口R074。
- 实际guest在首次提交前使用原三项只读postconf结果，精确核submission/submissions cleanup_service_name=sender-cleanup及其syslog_name=postfix/sender-cleanup，并显式选择postfix/sender-cleanup/cleanup；不按前缀接纳任意日志名，不以历史pure parser默认代替实际配置。唯一性、qid/Message-ID/时间/归属断言不变。
- 唯一owner在initial尚未开始时核完整原门+一次共享工具30+原保守65；工具每次完整检查均计同一累计账，未知/漂移/余量不足不派发浏览器。零例仍须初捕/case/bridge/tunnel真实未启动且所有原路径/意图/出生均不存在；已开始或未知结果不得套用。

执行步骤：

- 每scope自己正常bootstrap、实际native capture和空队列/当前PG/原配置Secret基线；真实受保护ConfigService配置默认TLS relay，经正常Core apply及生产collector观察。
- A单次OAuth多收件人M，真实250/451/550；逐收件人native事实与原生qmgr、SASL、credential/owner/occurrence和真实PG绑定。实际永久DSN与伪造入站DSN各自取证，后者不得改账本。
- A在完整4800自然窗口等待同一M队列临时收件人原生重试；不flush/requeue/delete/resubmit，完整DATA和每收件人唯一接受。随后原配置Secret精确恢复，本人、其他本人及独立管理员实际UI/API隔离，再正常SamDB API停用唯一测试人并以原cookie验证撤权401后恢复flags。 恢复 flags 后不再请求旧 cookie；摘要 post_restore_old_cookie_behavior_checked=false，不推断其恢复后的会话行为。
- B同一M两收件人先接受/暂退，实际本人pendingUI；同scope正常Core restart，旧pending标unknown且既有accepted保留，再实际unknownUI。同一M自然退队后原配置恢复/finalUI，原未知不能倒填成功。
- C独立scope正常apply及空队列restart，实际全新source和fresh同主体credential；仅一次DATA提交后不读最终回包，原生真实SASL/qmgr/recipient持久事实解析客户端unknown，不发第二次。自然窗口/恢复/最终本人UI均独立执行。
- 每UI用同次真实render API响应与精确标签和值、两个实际asset SHA；private PG前后事实稳定，正常collector时钟变化按真实窗口，不伪造能力/响应或触发生产collector。
- 每scope保留原private MIME/DSN/log/PG/请求响应/进程出生身份及失败原件；正常peer/daemon/浏览器归零、Config/Secret/queue/健康完成后完整1945 close与独立hostbaseline；关闭后450只导出已停物理报告。

可观察断言：

- A/B/C均实际完成；单scope summary whole_T118_passed/whole_R074_passed保持null，唯一根汇总不能把组件/编译或某子场景成功代替全例。
- 归属只来自真实原授权及native SASL birth/持久source+occurrence；From/MessageID/已发送目录不能证明owner、收件或投递。
- 真实逐收件人accepted/retrying/permanent/unknown和local qmgr时间有对应原件；上游接受不等于收件箱到达。
- B同M queue原子链完整留一scope，不借A/C或新提交；C单独证明新source与未读DATA回包，不谎称DB commit丢失。
- 正常451未终态仅继续原4800窗口；错误SMTP/身份/事件关联仍拒绝，未自然完成保持FAIL/待owner，不把队列等待改成PASS。
- 本人权限、独立peer/admin拒绝及实际停用后的旧会话拒绝均来自当前真实API/DOM，不读取他人私有记录；恢复后事件原字节及安全字段保持。 停用状态下401与恢复flags已分别核，恢复后旧cookie行为未检查，不另添永久拒绝要求。
- 原finally、Secret CAS和180/1200/360/4800等窗口不缩；任何未知不重放，必须留证并由唯一owner核。宿主最终baseline是独立结果，不能由场景PASS覆盖。

反例与故障路径：

- 产品/fixture/source pins不符、owner身份不明、旧VM/lease过期或完整余量不足拒绝启动。
- SASL/credential/owner/envelope/recipient/sequence/SMTP code错误、不唯一qid或recipient扩展不归属当前事实；本次不可控qid复用仍NOT_EXECUTED。
- 别人的箱、管理员无本人授权、已停用原cookie均不返回recipients/message/privatequeue；非真实DSN不得写观察账本。
- 未读DATA回复、Core/Secret/directory CAS或peerstop未知不自动重发/重跑/强杀；自然4800未终结保留原queue和失败。
- nonce/phase/VM/person过期或错配、browser cleanup失败/回包未知不可发布成功。

清理：

- 每scope完整1945正常关闭与postrelease450边界不变。
- 任何unknown保存完整原件交soleowner；原结果未知不能重放，队列未清不得声称成功恢复。
- 源码/制品/历史失败原件均不可覆盖；不修改物理主机既有服务或其他项目。

执行入口：

```bash
python3 test-env/scripts/server-mail-outbound-delivery-e2e.py --fixture "$MAIL_OUTBOUND_DELIVERY_FIXTURE" --fixture-sha256 "$MAIL_OUTBOUND_DELIVERY_FIXTURE_SHA256" --state "$MAIL_OUTBOUND_DELIVERY_STATE" --output "$MAIL_OUTBOUND_DELIVERY_OUTPUT" --helper "$MAIL_OUTBOUND_DELIVERY_HELPER" --anasd "$MAIL_OUTBOUND_DELIVERY_ANASD" --core-primitives "$MAIL_OUTBOUND_DELIVERY_CORE_PRIMITIVES" --native-read-primitives "$MAIL_OUTBOUND_DELIVERY_NATIVE_READ_PRIMITIVES" --log-primitives "$MAIL_OUTBOUND_DELIVERY_LOG_PRIMITIVES" --oracle "$MAIL_OUTBOUND_DELIVERY_ORACLE" --observation-peer "$MAIL_OUTBOUND_DELIVERY_OBSERVATION_PEER" --role-capture "$MAIL_OUTBOUND_DELIVERY_ROLE_CAPTURE" --dom-observer "$MAIL_OUTBOUND_DELIVERY_DOM_OBSERVER" --product-manifest "$MAIL_OUTBOUND_DELIVERY_PRODUCT_MANIFEST" --owner-contract "$MAIL_OUTBOUND_DELIVERY_OWNER_CONTRACT" --owner-contract-sha256 "$MAIL_OUTBOUND_DELIVERY_OWNER_CONTRACT_SHA256" --expected-vm-id "$MAIL_OUTBOUND_DELIVERY_EXPECTED_VM_ID" --hard-deadline-utc "$MAIL_OUTBOUND_DELIVERY_HARD_DEADLINE_UTC" --subcase "$MAIL_OUTBOUND_DELIVERY_SUBCASE"
python3 test-env/scripts/mail-outbound-delivery-browser-handoff.py --binding "$MAIL_OUTBOUND_DELIVERY_BROWSER_BINDING" --binding-sha256 "$MAIL_OUTBOUND_DELIVERY_BROWSER_BINDING_SHA256"
```

有效性验证入口：

```bash
python3 test-env/scripts/server-mail-outbound-delivery-e2e.py --fixture "$MAIL_OUTBOUND_DELIVERY_FIXTURE" --fixture-sha256 "$MAIL_OUTBOUND_DELIVERY_FIXTURE_SHA256" --state "$MAIL_OUTBOUND_DELIVERY_STATE" --output "$MAIL_OUTBOUND_DELIVERY_OUTPUT" --helper "$MAIL_OUTBOUND_DELIVERY_HELPER" --anasd "$MAIL_OUTBOUND_DELIVERY_ANASD" --core-primitives "$MAIL_OUTBOUND_DELIVERY_CORE_PRIMITIVES" --native-read-primitives "$MAIL_OUTBOUND_DELIVERY_NATIVE_READ_PRIMITIVES" --log-primitives "$MAIL_OUTBOUND_DELIVERY_LOG_PRIMITIVES" --oracle "$MAIL_OUTBOUND_DELIVERY_ORACLE" --observation-peer "$MAIL_OUTBOUND_DELIVERY_OBSERVATION_PEER" --role-capture "$MAIL_OUTBOUND_DELIVERY_ROLE_CAPTURE" --dom-observer "$MAIL_OUTBOUND_DELIVERY_DOM_OBSERVER" --product-manifest "$MAIL_OUTBOUND_DELIVERY_PRODUCT_MANIFEST" --owner-contract "$MAIL_OUTBOUND_DELIVERY_OWNER_CONTRACT" --owner-contract-sha256 "$MAIL_OUTBOUND_DELIVERY_OWNER_CONTRACT_SHA256" --expected-vm-id "$MAIL_OUTBOUND_DELIVERY_EXPECTED_VM_ID" --hard-deadline-utc "$MAIL_OUTBOUND_DELIVERY_HARD_DEADLINE_UTC" --subcase "$MAIL_OUTBOUND_DELIVERY_SUBCASE"
python3 test-env/scripts/mail-outbound-delivery-browser-handoff.py --binding "$MAIL_OUTBOUND_DELIVERY_BROWSER_BINDING" --binding-sha256 "$MAIL_OUTBOUND_DELIVERY_BROWSER_BINDING_SHA256"
```

## `MAILMOD-T-119` 来源启用的受信生产者、逐步许可、持久证据及管理界面契约

- 级别：`contract`
- 覆盖需求：`MAILMOD-R-065`、`MAILMOD-R-070`
- 需求复核摘要：`sha256:f035ec7ef4000ef0e1b538071fedade81a2f9e22ff31fa54684b7fcbc05ecb51`
- 实现复核摘要：`sha256:ec6f483fa57c85d43d938f97b5e2f9c273c65ef5894501dfd3a6dfc7a1324e5e`
- Fixture：当前 schema39 集成源中的 E 契约；受控 Core/LDAP/source/provider/DNS/TLS/SMTP、临时 ledger 与真实产品 DOM；六个真实 PG 函数各用独立 model 库。冻结 schema38 六PG输入及其实际结果保持独立，不能冒充当前39或公网启用验收。
- 目标能力：`go`、`database`、`filesystem`、`process`、`browser`
- Oracle 来源：`api`、`database`、`filesystem`、`error-contract`、`return-value`、`runtime`、`ui`
- 有效性证明：`counterexample`
- 有效性证据：命名组件中的严格来源/权限/时间/公共地址/unknown反例、真实event路径旧源负控、post-lock与forward锁序真实PG及真实DOM状态反例均按各冻结修订取证。登记和编译不新增执行证据；旧38与当前39结果不能混同。
- 超时：`45m`
- 敏感数据：配置、DSN、凭据、私有receipt/material和来源原文仅受控私有输入/0600证据；公开结果只安全原因、时间/计数与代码摘要，不输出Secret值或值摘要。

前置条件：

- 应用审定 E 源、当前 schema39 最小测试维护、所有 TEST_CASES 标记及三个精确 npm 脚本后冻结完整源/实际 selected 闭包；本登记是命名子集定义，active 不表示已执行或通过。
- 只选择本例列出的新增函数；原组件结果仅按其准确输入与增量修订继承，不重跑已充分的旧组，也不把分别执行的结果改写成最终组合整例。
- 受控 Go/Worker/UI 夹具不访问真实 Cloudflare、公网 DNS/SMTP、正式LDAP、虚拟机或来源。公网验证事实只能由真实生产者在相同绑定与有效期内产生，不能由浏览器 proof 或合成 API 生成。
- 六个真实 PG 顶层各自新建无 mail schema 的 anas_mail_model_1025 与随机专用 role；MAIL_STORE_TEST_CONFIG 是0700目录内0600 JSON DSN。每项先后完整 DB/role inventory、精确客户端/ELF归零后才正常DROP，不使用FORCE或未知写重试。
- 六项均须 MAIL_INGRESS_ACTIVATION_TEST=1；最后的 TestPostgreSQLIngressForwardTargetsLockBeforeSelectedBinding 还须 MAIL_INGRESS_FORWARD_ORDER_TEST=1。原90秒 context、120秒 test、150秒 owner 单项边界不变。
- 45分钟为案例命名子集的原建议窗口，不能替代完整运行准入；独立六PG frozen38 owner 原8605秒加post-release450保持，当前39必须另绑定真实源/ELF/合同，不能热换旧输入。
- 缺少flag/DSN、SKIP、仅编译或未执行均为 NOT_EXECUTED。独立旧38原件与当前39结果分别记录，本草稿不消费正在运行或尚未审定的输出。
- 浏览器使用已安装 Node/Playwright/Chrome，PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH 指向冻结本地浏览器；仅拦截同源 API，核实际产品 DOM、8语言与离页清理。
- 本例仅映射 R065/R070 的许可、核验、历史和失败边界；R039完整公网部署/e2e、实际provider权限、自然SMTP、冷恢复和最终enable不由此完成。

执行步骤：

- 以实际 Core/HTTP/host 生产者验证原receipt与受限服务权限、精确source/generation/私有配置、前后当前管理员及终态失效；新读取不续期原人类许可。
- 从真实 Worker email 入口与 cloudrelay SMTP 入口的受控调用验证持久 Origin、authenticated SourceMessage、repair保留与容量边界；未知或不匹配来源保持unknown。
- 用固定受控HTTPS/TLS观测公有MX/A/AAAA、规则、目的地、Worker artifact，验证每层完整性、原始expiry和固定peer；后置读取不得换目标或把私网/重定向/任意proxy当公网投递。
- 验证逐步action许可、unknown仅原ID只读核对、borrowed规则只缩减、完整Worker锁/数据库时窗、publication→event reconcile接线以及错误/取消后的无新授权。
- 验证任务确实issued后的历史事实与新许可边界、proof-before-ACK、原epoch/lease和post-lock时钟、raw/metadata容量及退款，精确native receipt而非通知或local250完成公网事实。
- 六个独立freshPG分别覆盖锁后时钟、v37升级到当前终态的全旧表不变、准入/预算/proof、public一次及恢复fence、terminal触发器与consumer串行、完整forward target集合先于selected binding加锁。
- 实际handler/router/embed核13操作、两mode、精确Origin/body、后置权限与只用已提交持久结果；只读历史不启动provider工作。
- 受控真实DOM核server permitted/reconcilable actions、原tuple/expiry和gate版本失效、两次独立明确确认、丢回包后不重发、同页原public-send observed后才可新确认activate、reload仅历史/reconcile/独立关闭，离页清理。

可观察断言：

- 只有原作用域、代际、路由与任务绑定的受信来源事实和全部适用公开观测层才可进入当前证明；普通HTTP成功、local250、来源API保存、legacy字段或单一overall状态均不足。
- 未知结果不重放Issue/Create/Delete/SMTP；已issued事实可持久核对，不能授予新native/post/ACK许可。取消、过期、权限/epoch/版本漂移不能被历史success复活。
- 固定公共地址/peer、TLS trust、无redirect/proxy与原TTL/expiry严格校验；私有receipt/nonce/Secret/原文不进入公共DTO、URL、日志或浏览器存储。
- 旧37前缀SQL及原表行、原lease/epoch/截止必须完整保留；当前39预期明确包含已审39结构，不回写或伪造已冻结38测试证据。
- 只读GET与reconcile显示持久历史，不借其恢复页面旧同意；public-send发出后同页也永久禁止再次发送，activate需要原同意仍在页内且新增确认。
- 关闭activated来源是独立当前权限下的缩减动作，不冒充cancel；未授权/失败/unknown不显示未提交positive。
- 所有列明函数/PG/Worker/UI的适用证据都必须真实具备才可判断本案例；本契约不声明R039或整个Mail模块完成。

反例与故障路径：

- receipt替换/续期、source/generation/binding/route mismatch、非当前管理员、过期lease、锁等待后原时钟过期及原epoch漂移均不得获得新许可。
- 未知entry、损坏Origin、错误authenticated item、plain410、缺raw/native proof、同意tuple变化和原文只靠header匹配不能产生可信来源完成事实。
- 非法/私网地址、redirect、重复/未知JSON字段、DNS无答案/过期/peer变化、borrowed规则变化、未确认destination与错误artifact不得被接受。
- 丢回复、unknown commit、provider429、worker锁等待、取消/失效后的迟到回包只保留安全历史；不得自动发第二封、重复删除、刷新许可或返回内存positive。
- 无PG配置、非新库、SKIP、process未归零或inventory不等不能记PG PASS或强行清理。

清理：

- 本地组件仅关闭自身listener、临时目录和受控浏览器；不操作正式来源、provider资源、宿主服务或用户会话。
- 真实PG仅由唯一owner按每项fresh库/role完整清单与精确process0正常清理；unknown不DROP、不重放，保留原失败和私有完整原件。

执行入口：

```bash
go test ./cmd/anasd -count=1 -timeout=2m -run '^(TestMailPublicationHostFailureBeforeAndAfterObservationIsClosed|TestMailPublicationHostUsesCurrentMachineAuthorityAndSafeAudit)$'
go test ./internal/api/httpapi -count=1 -timeout=2m -run '^(TestServiceMailPublicationRejectsStaleMalformedOrRevokedResult|TestServiceMailPublicationRestrictedRouteAndStrictInput)$'
go test ./internal/runner -count=1 -timeout=2m -run '^(TestMailPublicationConcurrentFailureWinsAgainstMatchingRead|TestMailPublicationContinuesActualObservationWithoutRenewingReceipt|TestMailPublicationEachPrivateDriftAndUnknownAreTerminal|TestMailPublicationRequiresOriginalLiveReceiptAndExactSource|TestMailPublicationScopeInvalidationReplacementAndCapacity|TestMailVerificationPublicIngressRemainsPrivatelyBound)$'
go test ./modules/mail/cloudrelay -count=1 -timeout=2m -run '^(TestRelayActualSMTPOriginThroughAuthenticatedSource|TestRelaySourceOriginRejectsCorruptionWithoutChangingCapacity|TestRelaySourceOriginUnknownEntryAndRecovery)$'
go test ./modules/mail/ingress -count=1 -timeout=2m -run '^(TestIngressActivationBorrowedRuleRemainsExactAcrossAuthority|TestIngressActivationConsumerHoldsWithoutACKOrFalseFailure|TestIngressActivationConsumerPersistsProofBeforeOriginalACK|TestIngressActivationExplicitDBBoundsAndCancelableWorkerLock|TestIngressActivationUnknownWorkerReconciliationIsOriginalGETOnly|TestPublicDNSExpiryDoesNotRestartAfterLaterReads|TestPublicDNSStrictWireAndSamePeer|TestPublicDNSVerifiedLocalTLSAndNoRedirect|TestPublicIngressActualReadChainControlled|TestPublicIngressConfigurationRoleSeparation|TestPublicIngressUnknownAndDriftNeverPositive|TestPublicProviderStrictJSONAndReadOnlyBoundary|TestSourceOriginMessageStrictLegacyAndIdentity)$'
go test ./modules/mail/ingress -count=1 -timeout=2m -run '^(TestPublicWorkerCurrentMetadataKeepsIdentityBoundary|TestPublicWorkerVersionCurrentMetadataAndEnvKeepArtifactBoundary|TestPublicProviderMXZoneTemplateForSubdomain)$'
go test ./modules/mail/service -count=1 -timeout=2m -run '^(TestIngressActivationCancelPreservesCompleteAuthorityWindow|TestIngressActivationDirectoryEventPublicationCycle|TestIngressActivationHTTPAuthorityAndCommittedResponseOnly|TestIngressActivationHTTPNoBrowserProofAndHistoricalReads|TestIngressActivationLocalPendingIsNotPublicReadiness|TestIngressActivationPublicSMTPNoProxyNoPrivateTrustOrReplay|TestSetupIngressEmbeddedPagesReachable|TestSetupPublicationHostUsesPinnedTransportOnceAndValidatesProof)$'
go test ./modules/mail/sourceproof -count=1 -timeout=2m -run '^(TestPublicIngressPrivateDTOAndAddressBoundary|TestSourceOriginStrictWireAndBinding)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestIngressActivationChallengeIsBodyAndOneOriginalMaterial|TestIngressActivationHistoryActionsOnlyCurrentDurableSnapshot|TestIngressActivationMachineProbeCannotRenewHumanOrReceiveRights|TestIngressActivationPostLockCleanupClock|TestIngressActivationPostLockHistoricalACK|TestIngressActivationPostLockNativeIntent|TestIngressActivationPostLockPublicationIssue|TestIngressActivationPublicObservationRequiresEveryActualLayer|TestIngressActivationPublicSMTPIsOnlyAcceptanceAndNeverReplayProof|TestIngressForwardPermissionLocksCompleteTargetsBeforeBinding)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressActivationPostLockClock$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressActivationUpgrade37PreservesAllOldData$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressActivationAdmissionCapsAndProofBeforeACK$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressActivationPublicOnceAndRestoredAuthorityFence$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressActivationTerminalTriggerSerializesConsumer$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressForwardTargetsLockBeforeSelectedBinding$'
npm run test:mail-source-activation-worker
npm run test:mail-verification-inbound-ui
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLSetupReceiverSchema40To41Readiness$'
```

有效性验证入口：

```bash
go test ./cmd/anasd -count=1 -timeout=2m -run '^(TestMailPublicationHostFailureBeforeAndAfterObservationIsClosed|TestMailPublicationHostUsesCurrentMachineAuthorityAndSafeAudit)$'
go test ./internal/api/httpapi -count=1 -timeout=2m -run '^(TestServiceMailPublicationRejectsStaleMalformedOrRevokedResult|TestServiceMailPublicationRestrictedRouteAndStrictInput)$'
go test ./internal/runner -count=1 -timeout=2m -run '^(TestMailPublicationConcurrentFailureWinsAgainstMatchingRead|TestMailPublicationContinuesActualObservationWithoutRenewingReceipt|TestMailPublicationEachPrivateDriftAndUnknownAreTerminal|TestMailPublicationRequiresOriginalLiveReceiptAndExactSource|TestMailPublicationScopeInvalidationReplacementAndCapacity|TestMailVerificationPublicIngressRemainsPrivatelyBound)$'
go test ./modules/mail/cloudrelay -count=1 -timeout=2m -run '^(TestRelayActualSMTPOriginThroughAuthenticatedSource|TestRelaySourceOriginRejectsCorruptionWithoutChangingCapacity|TestRelaySourceOriginUnknownEntryAndRecovery)$'
go test ./modules/mail/ingress -count=1 -timeout=2m -run '^(TestIngressActivationBorrowedRuleRemainsExactAcrossAuthority|TestIngressActivationConsumerHoldsWithoutACKOrFalseFailure|TestIngressActivationConsumerPersistsProofBeforeOriginalACK|TestIngressActivationExplicitDBBoundsAndCancelableWorkerLock|TestIngressActivationUnknownWorkerReconciliationIsOriginalGETOnly|TestPublicDNSExpiryDoesNotRestartAfterLaterReads|TestPublicDNSStrictWireAndSamePeer|TestPublicDNSVerifiedLocalTLSAndNoRedirect|TestPublicIngressActualReadChainControlled|TestPublicIngressConfigurationRoleSeparation|TestPublicIngressUnknownAndDriftNeverPositive|TestPublicProviderStrictJSONAndReadOnlyBoundary|TestSourceOriginMessageStrictLegacyAndIdentity)$'
go test ./modules/mail/ingress -count=1 -timeout=2m -run '^(TestPublicWorkerCurrentMetadataKeepsIdentityBoundary|TestPublicWorkerVersionCurrentMetadataAndEnvKeepArtifactBoundary|TestPublicProviderMXZoneTemplateForSubdomain)$'
go test ./modules/mail/service -count=1 -timeout=2m -run '^(TestIngressActivationCancelPreservesCompleteAuthorityWindow|TestIngressActivationDirectoryEventPublicationCycle|TestIngressActivationHTTPAuthorityAndCommittedResponseOnly|TestIngressActivationHTTPNoBrowserProofAndHistoricalReads|TestIngressActivationLocalPendingIsNotPublicReadiness|TestIngressActivationPublicSMTPNoProxyNoPrivateTrustOrReplay|TestSetupIngressEmbeddedPagesReachable|TestSetupPublicationHostUsesPinnedTransportOnceAndValidatesProof)$'
go test ./modules/mail/sourceproof -count=1 -timeout=2m -run '^(TestPublicIngressPrivateDTOAndAddressBoundary|TestSourceOriginStrictWireAndBinding)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestIngressActivationChallengeIsBodyAndOneOriginalMaterial|TestIngressActivationHistoryActionsOnlyCurrentDurableSnapshot|TestIngressActivationMachineProbeCannotRenewHumanOrReceiveRights|TestIngressActivationPostLockCleanupClock|TestIngressActivationPostLockHistoricalACK|TestIngressActivationPostLockNativeIntent|TestIngressActivationPostLockPublicationIssue|TestIngressActivationPublicObservationRequiresEveryActualLayer|TestIngressActivationPublicSMTPIsOnlyAcceptanceAndNeverReplayProof|TestIngressForwardPermissionLocksCompleteTargetsBeforeBinding)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressActivationPostLockClock$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressActivationUpgrade37PreservesAllOldData$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressActivationAdmissionCapsAndProofBeforeACK$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressActivationPublicOnceAndRestoredAuthorityFence$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressActivationTerminalTriggerSerializesConsumer$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressForwardTargetsLockBeforeSelectedBinding$'
npm run test:mail-source-activation-worker
npm run test:mail-verification-inbound-ui
```

## `MAILMOD-T-120` 逐地址显式来源切换、原操作只读核对与真实管理界面契约

- 级别：`contract`
- 覆盖需求：`MAILMOD-R-062`
- 需求复核摘要：`sha256:c1c21313ecee6762c42f7673409e69caf5d1b346b180f22b0bd5b860c83d82d3`
- 实现复核摘要：`sha256:b3a455a936158eed32f49a3753fded082029086fb4daa86424417df7f6475cfd`
- Fixture：当前schema39显式来源切换Store/normal coordinator/HTTP、受控HTTPS/SQL与真实产品DOM；四PG按各自冻结版本独立fresh model库。测试夹具沿a5c7278目录状态修复，再仅补bdf55a noProvider.Removed字段；生产finish仅b6ad9c显式timestamptz修正。受控输入不当作真实provider、LDAP或物理恢复，版本化实PG事实与原失败另存配套计划。
- 目标能力：`go`、`database`、`process`、`browser`
- Oracle 来源：`api`、`database`、`error-contract`、`return-value`、`runtime`、`ui`
- 有效性证明：`counterexample`
- 有效性证据：固定选择/权限/版本/原ID/unknown/no-implicit-drain/typed-pending反例、旧production-only负控、真实PG全旧行/一次effect/恢复reader反例及受控DOM安全状态。normal最终独立封件记录3top22sub受控PASS与旧prod1top3sub断言FAIL；四PG仅编译未执行。本草稿不新增运行或真实公网证明。 “四PG仅编译未执行”为该草稿初版历史状态。后续R30首项、R31第二项真实PASS已由b96独核其对b6ad9c窄修的适用性；R30/R31各原stage FAIL和真实清理保留，不能据此称整个owner或当前四项完整PASS。 b96只描述此前a5c/b6ad版本；后继bdf55a的正常编译、独立适用性与实际PG须另封，R32第三项FAIL原件保留。
- 超时：`40m`
- 敏感数据：DSN/原权限材料只0600私有输入；公共历史/界面仅固定安全字段与原公开操作ID，不泄露Secret、receipt、nonce、内部provider原始错误或凭据摘要。

前置条件：

- normal coordinator与四PG主体沿原544293冻结；后继T120 fixture仅将不存在的person.enabled更新改为实际directory_state，生产finish仅同一参数两处显式timestamptz。后继bdf55a仅补noProvider.Removed，生产b6ad9c原样。最终整合须额外绑定该后继实际compile与独审；原ELF/FAIL/清理原件不改，登记编译不等于执行。
- 只运行列出的新增组件/四PG/受控UI；已有通过组按精确源继承，不因登记重跑旧组。新组件和原码负控结果仅使用各自最终封件，不填造统一最终执行。
- 公共DTO依赖18e0ac463f1aeb890c6af70b5a152537e546c8b5bafa8f49e004b9db1c722336；Step.readbacks固定数组，reconcile使用原Step.operation_id与当前request_version，不用内部step_id。
- 四个PG顶层各自新建无schema的anas_mail_model_1025与随机role，MAIL_INGRESS_SWITCH_TEST=1和0700/0600 MAIL_STORE_TEST_CONFIG；每项原90秒context/120秒test/150秒owner保持。
- 四PG原完整7165+post450独立保留，40分钟仍为命名子集建议，不能代替bootstrap/stage/export/1945close。R30首项与R31第二项实际PASS按精确源和根审b96适用性分别记录，原两个stage FAIL仍保留；修正后其余函数不得由编译或前项结果推为PASS，后续真实结果由唯一owner另封。 R32第三项原FAIL保留；bdf55a后继适用性与实际PG尚待单独证据，不借前项PASS推断。
- 缺DSN/flag、SKIP、未知commit、清理缺证或未执行均不是PASS；测试只能在唯一owner新建精确PG范围中执行，禁止改正式Mail/Roundcube数据。
- GET25/30、浏览器35；POST80/85、浏览器90保持。mutation worker原300/300/360/360/240/300与只读reconcile独立180保持，入队202不是工作完成也不续旧lease。
- 受控UI仅真实产品DOM/拦截同源API，不访问实际provider/LDAP/SMTP/虚拟机；真实public cutover与T121跨人移交不在此组件定义中，T121预算/公网BLOCKED保持未登记。

执行步骤：

- 验证固定normal选择、完整source/generation/address/owner/claim与当前管理员；无显式请求不自动drain、不选择新来源、不将NAS direct作为故障回退。
- normal coordinator使用真实原执行路径和受控HTTPS/SQL，核旧、新来源选择安全；仅精确已验证typed pending是等待，不吞实际error/unknown/rejected。
- 实际HTTP/router核strict body/Origin、精确版本、原operation/step ID与授权前后；POST只入队一次，lost reply不以新ID重放原effect。
- 只读reconcile核原请求/原step/当前版本，对相同输入返回created=false；history-only记录不推进child，不把观察成功当新mutation许可。
- 四个freshPG分别核v38→39所有旧行/迁移不变、固定选择与当前权限、一次effect/unknown/真实provider身份、只读历史和恢复后旧reader fence。
- 真实页面/embed与受控DOM核显式地址/选择/确认，server allowed_actions，原ID未知状态、缺proof、读回历史、401/403与离页清理；刷新不自动执行mutation。

可观察断言：

- 逐地址状态与固定来源选择持久化，未ready的新来源不能启用；旧来源补取和当前已接受事实保持，切换不复活旧地址、不改变邮箱owner/outbound。
- 请求与step使用服务端当前版本及原client operation ID；相同input只读核对不得产生第二worker，过期/unknown不重做provider effect或续期原许可。
- 读回reading/observed/history-only/failed与advanced_child分开显示；没有真实proof或层不匹配保持未知，私有capability/receipt不得进入浏览器DTO或存储。
- normal coordinator不因本地异步pending误记故障，同时不掩盖真实native/provider错误；原真实队列/ACK完成条件不因UI或目录登记改变。
- 真实PG必须逐顶层独立fresh、完整旧行及原时限/lease保留、全inventory恢复与ELF0；R30首项/R31第二项只能按各自精确冻结及适用性继承，尚缺函数不得以组件PASS补足。
- 本例是R062命名契约子集，不能称真实公网切换、冷恢复、全部R062或T121已通过。

反例与故障路径：

- 伪管理员/浏览器authority、错误source/generation/address/owner/claim、未知字段/重复JSON、错误Origin和旧version拒绝。
- 换原operation或把内部step UUID用作client ID、换tuple、丢回复自动重试、旧许可过期后新effect、未知provider身份或缺proof不得推进。
- history-only/失败读回不能推进child；相同request_version和step再次reconcile不建第二worker，restore后旧reader不能获得新权限。
- native真实error/unknown/rejected不能被pending标记吞掉；无显式切换不得自动drain或fallback NAS direct。
- UI401/403/离页/版本倒退/迟到回包、非法action、敏感字段或HTML注入不恢复确认与旧能力。
- 缺flag/DSN、非fresh库、SKIP、活动进程、inventory不等或unknown commit禁止PASS和强制清理。

清理：

- 组件关闭自身受控HTTPS/listener/SQL driver/浏览器及临时文件，保留失败与原负控；不修改正式来源或宿主服务。
- PG唯一owner逐顶层封口所有原件、精确ELF0及全DB/role清单后正常DROP自有库/role；未知不replay/drop/force，后续例不越过已知失败。

执行入口：

```bash
go test ./modules/mail/service -count=1 -timeout=2m -run '^(TestIngressSwitchHTTPCurrentAdministratorAndSafeErrors|TestIngressSwitchHTTPHistoryAndOriginalOperationProjection|TestIngressSwitchHTTPRealRouterAndDeadlineBoundary|TestIngressSwitchHTTPRejectsClientAuthorityAndAmbiguousInput|TestIngressSwitchPublicationObserverExactReadback|TestIngressSwitchReadbackOriginalHistory|TestIngressSwitchReadbackWorkerLifetime|TestIngressSwitchRuntimeCloseOrdering|TestIngressSwitchRuntimeOnceAndUnknown|TestSetupIngressEmbeddedPagesReachable)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestIngressSwitchExistingReadbackIsNotPublicProof|TestIngressSwitchExistingReadbackPreservesOriginalState|TestIngressSwitchFixedSelectionContract|TestIngressSwitchPrivateCapabilityEncoding|TestIngressSwitchReadbackBindsOriginalStepAndAllApplicableLayers|TestIngressSwitchReadbackInternalValuesDoNotSerialize|TestIngressSwitchSourceLockOrderIsCanonical)$'
go test ./modules/mail/service -count=1 -timeout=2m -run '^(TestIngressNormalCoordinatorNoImplicitDrain|TestIngressNormalCoordinatorSelectionAndSafety|TestIngressNormalCoordinatorPendingNeverMasksFailure)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressSwitchUpgrade38PreservesAllOldData$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressSwitchFixedSelectionAndCurrentAuthority$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressSwitchOnceUnknownAndExactProviderIdentity$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressSwitchReadbackHistoryAndRestoredReaderFence$'
npm run test:mail-ingress-switch-ui
```

有效性验证入口：

```bash
go test ./modules/mail/service -count=1 -timeout=2m -run '^(TestIngressSwitchHTTPCurrentAdministratorAndSafeErrors|TestIngressSwitchHTTPHistoryAndOriginalOperationProjection|TestIngressSwitchHTTPRealRouterAndDeadlineBoundary|TestIngressSwitchHTTPRejectsClientAuthorityAndAmbiguousInput|TestIngressSwitchPublicationObserverExactReadback|TestIngressSwitchReadbackOriginalHistory|TestIngressSwitchReadbackWorkerLifetime|TestIngressSwitchRuntimeCloseOrdering|TestIngressSwitchRuntimeOnceAndUnknown|TestSetupIngressEmbeddedPagesReachable)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^(TestIngressSwitchExistingReadbackIsNotPublicProof|TestIngressSwitchExistingReadbackPreservesOriginalState|TestIngressSwitchFixedSelectionContract|TestIngressSwitchPrivateCapabilityEncoding|TestIngressSwitchReadbackBindsOriginalStepAndAllApplicableLayers|TestIngressSwitchReadbackInternalValuesDoNotSerialize|TestIngressSwitchSourceLockOrderIsCanonical)$'
go test ./modules/mail/service -count=1 -timeout=2m -run '^(TestIngressNormalCoordinatorNoImplicitDrain|TestIngressNormalCoordinatorSelectionAndSafety|TestIngressNormalCoordinatorPendingNeverMasksFailure)$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressSwitchUpgrade38PreservesAllOldData$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressSwitchFixedSelectionAndCurrentAuthority$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressSwitchOnceUnknownAndExactProviderIdentity$'
go test ./modules/mail/store -count=1 -timeout=2m -run '^TestPostgreSQLIngressSwitchReadbackHistoryAndRestoredReaderFence$'
npm run test:mail-ingress-switch-ui
```

## `MAILMOD-T-122` 正常Full Console与当前权限下的检查历史、明确复入和分层结果实机子集

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-065`、`MAILMOD-R-070`
- 需求复核摘要：`sha256:f035ec7ef4000ef0e1b538071fedade81a2f9e22ff31fa54684b7fcbc05ecb51`
- 实现复核摘要：`sha256:995ec7c55f3965a9b60fc5cf96ad82efedf58fd95feacdcf3872b7ee1dd1ad83`
- Fixture：最终正常schema39五ELF/官方Mail包与实际新scope、正常Full Console/mail.verification.read、真实LDAP-backed普通与管理员session、真实Config/Secret/PG/页面；禁用模板须经唯一owner完整绑定后才可运行。无fake capability或public阳性。
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`、`browser`、`process`
- Oracle 来源：`api`、`database`、`filesystem`、`network`、`runtime`、`ui`、`error-contract`
- 有效性证明：`counterexample`
- 有效性证据：源层18top77sub及owner新增5top29sub为分修订受控本地证据，保留旧context两实际断言FAIL；实际浏览器/PG/Full/normal39 runtime均未由这些组件执行。本对象登记不新增任何执行结论。
- 超时：`209m50s`
- 敏感数据：真实session、Config/Secret、private PG/body/receipt只在scope0700/0600；公开结果只固定安全字段，工具只记录固定诊断枚举与耗时，不输出任意异常正文。

前置条件：

- 本用例已登记为 active e2e；最终 SOURCE/CAS/官方 digest 和 normal39 实际产品、镜像、fixture、两角色、工具及全 7 项宿主 baseline 仍须独立绑定和根审，登记不构成运行准入。
- 完整候选12590秒=185stage+10120guest+20最后poll+305导出及返回+15completion+1945正常close，post-release450另列。正常bootstrap先耗租期，14400余量不足不启动；每个原调用完整窗口保持，不借T118或native7785预算。
- 固定ordinary capture→admin capture→actual-checks三任务；原140/140/1775加每项cleanup30/return20，三个任务共享一次CASE4工具30，浏览器2235。工具模块和manifest仅一份，未知或耗尽不派发下一任务。
- 原B900为865动作+35账务，五POST六GET、C135/140、B/History/Cancel及240秒capture freshness保持；刷新/复入不续旧receipt或许可。
- 仓库source默认False。owner默认supervisor是真实入口；不得直接--worker绕过外层回执。MAIL_CHECKS_BOUND_OWNER/CLOSER/BRIDGE须指向经实际scope、产品和完整输入绑定后的独立副本，不是仓库False模板。implementation.commands中的owner/closer仓库路径只用于源码发现，不是实际执行指令；不得直接执行仓库False模板。实际scope绑定后的owner/closer命令是两个独立分阶段签名，不用&&、无条件分号或finally串联；实际外层tool terminal、exit0或1且原stdout normal_close_ready=true齐全后，才允许sole owner显式第二调用。 实际第一阶段完整原签名（默认supervisor）：python3 "$MAIL_CHECKS_BOUND_OWNER" --binding "$MAIL_CHECKS_OWNER_BINDING" --binding-sha256 "$MAIL_CHECKS_OWNER_BINDING_SHA256" --bridge "$MAIL_CHECKS_BROWSER_BRIDGE" --bridge-sha256 "$MAIL_CHECKS_BROWSER_BRIDGE_SHA256"。实际第二阶段完整原签名（仅在前述外层真实终态条件成立后独立调用）：python3 "$MAIL_CHECKS_BOUND_CLOSER" --binding "$MAIL_CHECKS_CLOSE_BINDING" --binding-sha256 "$MAIL_CHECKS_CLOSE_BINDING_SHA256" --helpers-manifest "$MAIL_CHECKS_CLOSE_HELPERS" --helpers-sha256 "$MAIL_CHECKS_CLOSE_HELPERS_SHA256"。
- 四受控测试只在明确原PACKET/source/test-env及candidate/close布局、T122_CONTROL_PACKET/ARTIFACTS/EVENTS私有输入就绪时运行；旧5/29与18/77按原修订继承，本次登记不重跑。
- 本例只覆盖R065/R070检查/历史/明确复入/权限子句；R039首次启用、D/E公网阳性及完整R065/R070仍不能由此收口。

执行步骤：

- 正常Full Console接入真实read集成；保存原Config/Secret、当前镜像/进程/PG身份及完整私有输入。
- 用真实普通与匿名页面/API确认403/401，独立管理员当前身份进入实际/setup/checks。
- 同一操作Start→Checks→导入原ID/明确原目标确认→Recheck→陈旧视图保护→Checks→Cancel；只使用页面生产请求和服务端固定原目标。
- 核十项层级、真实开始/结束/安全原因、latest attempt、历史保留及unknown/failed分层；不从缺字段或requires_revalidation=false推成功。
- 实际reload/history/返回#step-verify，不重放变更；真实draft、Config/Secret正常CAS恢复、Full正常停止、原PG前后固定读验证。
- 完整私有tar成员验证与ACK；唯一执行者观察真实supervisor exit0/1且normal_close_ready=true后才单独调用closer，保留已知FAIL而不造全例PASS。
- 完成原Core240/全部1945尾、post450及全宿主baseline，未知或不完整恢复停止dispatch并保留原件。

可观察断言：

- 全部真实页面/HTTP/PG/人员权限与原操作身份均来自正常producer，浏览器不能提交proof/pass，受控组不代替实机。
- 实际十项结果与同次持久latest attempt一致；recorded/observing/unknown及旧历史独立展示，未知残留positive不当当前通过。
- 复入先GET当前op/version并清确认，再本人明确原目标确认；不得借当前下拉target替原Store tuple或自动POST。
- 实际普通/匿名拒绝、当前管理员前后授权、旧视图冲突均保留；Cookie/Secret/receipt/内部错误正文不进入公共DOM或持久存储。
- 五POST六GET和固定B900/C窗口不续期；缺真实工具回执、出生歧义、浏览器/写入/body/ACK/fsync未知不自动重试或正常close。
- 三个任务及原恢复/导出/外层终态全部已知时，已知FAIL可正常收尾但不得计PASS；少于完整三任务不伪造返回。
- 任何整体要求或公网/最终投递的未执行条件保持具名未完成。

反例与故障路径：

- ordinary403/anonymous401
- 历史导入不恢复旧确认，陈旧version不写新检查
- unknown/failed历史不能合成passed或重放mutation
- capture exit1或缺剩余任务不造三任务完成
- 缺工具结果/活reader/缺外层tool终态/恢复或ACK未知拒绝自动close

清理：

- 原draft/Config/Secret精确CAS恢复和Full正常停止后，完整export/ACK及实际外层终态才能进入close。
- 零例必须真实未派发、路径/意图/精确进程全不存在；unknown不得用空账本兜底、重放或强制清理。
- 单次Core stop及1945完整尾、post450和7项baseline全部保留。

执行入口：

```bash
python3 test-env/scripts/server-mail-verification-checks-owner.py --binding "$MAIL_CHECKS_OWNER_BINDING" --binding-sha256 "$MAIL_CHECKS_OWNER_BINDING_SHA256" --bridge "$MAIL_CHECKS_BROWSER_BRIDGE" --bridge-sha256 "$MAIL_CHECKS_BROWSER_BRIDGE_SHA256"
python3 test-env/fixtures/mail-verification-checks/close_runtime.py --binding "$MAIL_CHECKS_CLOSE_BINDING" --binding-sha256 "$MAIL_CHECKS_CLOSE_BINDING_SHA256" --helpers-manifest "$MAIL_CHECKS_CLOSE_HELPERS" --helpers-sha256 "$MAIL_CHECKS_CLOSE_HELPERS_SHA256"
npm run test:mail-verification-checks-contract
python3 test-env/scripts/mail-verification-checks-runner-contract-test.py
python3 test-env/scripts/mail-verification-checks-owner-contract-test.py
python3 test-env/scripts/mail-verification-checks-prestop-contract-test.py --helper-source "$MAIL_CHECKS_PRESTOP_HELPER_SOURCE" --sha256 "$MAIL_CHECKS_PRESTOP_HELPER_SHA256"
python3 test-env/scripts/mail-verification-checks-timestamp-contract-test.py
```

有效性验证入口：

```bash
npm run test:mail-verification-checks-contract
python3 test-env/scripts/mail-verification-checks-runner-contract-test.py
python3 test-env/scripts/mail-verification-checks-owner-contract-test.py
python3 test-env/scripts/mail-verification-checks-prestop-contract-test.py --helper-source "$MAIL_CHECKS_PRESTOP_HELPER_SOURCE" --sha256 "$MAIL_CHECKS_PRESTOP_HELPER_SHA256"
python3 test-env/scripts/mail-verification-checks-timestamp-contract-test.py
```

## `MAILMOD-T-124` nans正式安装上由直接收件无损切换到Worker/R2并正向启用入站

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-065`、`MAILMOD-R-070`、`MAILMOD-R-077`
- 需求复核摘要：`sha256:99a5a623829a4304b989add052c2bbd506fdc8357ec6a6dbfc7c6cd7cd3b22ee`
- 实现复核摘要：`sha256:88c8d82e3c76ba8378fd4fb98d046f6f3796e6310929fd90aadbb5c265f2f3ac`
- Fixture：nans验收runner的source-enable组：由提交基线启动的一次性VM（Core、控制台、Mail正式安装，基线声明直接收件），开启访客网络；用户确认的Cloudflare测试账号、区域与受限令牌；公开测试收件人nan_mail_user
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`、`process`、`network`
- Oracle 来源：`runtime`、`network`、`database`
- 有效性证明：`counterexample`
- 有效性证据：dc97a7eb基线试跑中，修复前依次因测试配置'{}'凭据导致install-unknown、缺少apply导致来源不生效、DMS拒绝native_inbound变更而失败；断言能区分这些失败
- 超时：`60m`
- 敏感数据：Cloudflare令牌仅经文件传入，请求日志中的*_token字段替换为<redacted>；证据不含令牌、Secret或密码。

前置条件：

- 用户已确认每次运行在其Cloudflare账号新建再删除测试Worker、R2桶与精确路由规则；不修改DNS、既有Worker/桶或catch-all规则
- 令牌只在nans与VM内以0600保存，运行结束删除，日志与证据不含令牌值
- 出站发件未配置，enabled与/readyz仍按设计为未启用

执行步骤：

- 以管理员身份登录Mail，保存Worker/R2草稿；无来源时核验不可启用
- 管理员以anas config set把直接收件声明改为新代次的非直接声明；DMS排空后采用，Mail恢复健康
- Mail经Core服务API安装新Worker与R2（prepare、commit，结果未知时以同一操作ID重试），管理员apply后来源在Mail中active
- 对管理员本人邮箱执行automatic-public-mx-once入站验证直至activated，记录来源链路与公网路径证明及本地交付
- 核验所有入站检查通过、inbound_enabled=true，出站未验证故enabled=false
- runner删除本次创建的路由规则、Worker、R2对象与桶并回读无残留

可观察断言：

- 切换前后无邮件丢失，DMS采用新代次后服务健康
- 来源经Core安装、apply后active，入站验证activated且邮件在本地邮箱
- inbound_enabled=true且各入站检查通过或不适用；未把出站未验证显示为整体启用
- 云资源清理回读无残留

反例与故障路径：

- 无来源时不可启用
- 出站未验证时enabled保持false

清理：

- runner在VM停止后删除本次Worker、R2对象与桶及指向该Worker的路由规则并回读无残留
- 删除VM内令牌文件与一次性VM磁盘

执行入口：

```bash
python3 test-env/scripts/mail-acceptance/run.py group source-enable --commit <FULLSHA>
```

有效性验证入口：

```bash
python3 test-env/scripts/mail-acceptance/run.py group source-enable --commit <FULLSHA>
```

## `MAILMOD-T-125` DMS原生收件声明先排空再切换的启动迁移

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-077`
- 需求复核摘要：`sha256:ca2dbd82a5eb7cfbfeae54d4b0b0cf326c64f8b0a2e19d9ebec2c41a09258d40`
- 实现复核摘要：`sha256:fb6e1f9f93b27c06dea5cdc322aa6c8f1dff7452bebf6d91d20b54d5e6d37347`
- Fixture：临时状态目录与临时Postfix队列目录；已有直接收件声明、已应用邮箱投影及收件绑定的DMS状态；不含真实Postfix或公网
- 目标能力：`go`、`filesystem`
- Oracle 来源：`filesystem`
- 有效性证明：`counterexample`
- 有效性证据：修改前DMS对任何native_inbound变更均拒绝启动（nans试跑20261204T184954Z-source-enable-llng-dc97a7ebe5的DMS日志“native recipient admission unavailable”并由Core回滚）；新回归同时约束排空后采用与未排空/复用代次拒绝
- 超时：`5m`
- 敏感数据：仅使用测试内合成邮箱与收件声明；不读取或输出任何凭据。

前置条件：

- 仅本地DMS状态迁移回归，不表示真实容器重建、Core回滚或公网切换已通过；真实切换由nans的MAILMOD-T-124覆盖

执行步骤：

- 旧声明排空（无保留接收记录、队列为空）后以新代次启动准备：采用新声明、为新代次重建绑定、邮箱状态不变，旧原生状态原样写入native-history/<旧代次>.json，新代次可接收
- 存在保留接收记录、队列有邮件、改配置沿用旧代次、复用已归档代次时启动准备拒绝，状态文件不变且不写归档
- 归档后写新状态前中断，再次启动准备可完成同一切换

可观察断言：

- 仅在旧代次排空时采用新声明，且新声明使用从未用过的代次
- 旧原生状态原样留存，邮箱状态不受影响
- 拒绝时不修改状态、不写归档，便于Core保留原部署后重试

反例与故障路径：

- 保留接收记录或队列非空时拒绝
- 同代次改配置或复用已归档代次时拒绝

清理：

- 仅清理本测试创建的临时状态与队列目录，保持工作树既有改动和暂存区
- 不操作远端scope、宿主Docker、DNS或真实服务凭据

执行入口：

```bash
go test ./modules/mail/dms -count=1 -timeout=5m -run '^TestNativeSwitch'
```

有效性验证入口：

```bash
go test ./modules/mail/dms -count=1 -timeout=5m -run '^TestNativeSwitch'
```

## `MAILMOD-T-126` Worker/R2安装写入公网入口描述与只读观察Token

- 级别：`unit`
- 覆盖需求：`MAILMOD-R-065`
- 需求复核摘要：`sha256:c1aba4ef28ed8652f1322bb11b4a63ba5ee47b04b72288dc98f55eb6c0a97cdf`
- 实现复核摘要：`sha256:6af3602e6595d730e7994a2224d546ff7d92303dcdfbe64444e2b98b5339c5d0`
- Fixture：临时安装日志目录、伪造的Cloudflare读写客户端与HTTP往返；不访问真实Cloudflare或公网
- 目标能力：`go`、`filesystem`
- Oracle 来源：`filesystem`
- 有效性证明：`counterexample`
- 有效性证据：修改前Worker安装从不写public_ingress和观察Token：nans运行20261204T212150Z-source-enable-llng-0184481302的public-send以public ingress observation unavailable返回503；新回归要求两项均被写入且可创建观察器
- 超时：`5m`
- 敏感数据：仅使用测试内合成Token与账号ID；不读取或输出任何凭据。

前置条件：

- 仅安装器单元回归，不表示真实Cloudflare授权或公网入站已通过；真实安装与入站验证由nans的MAILMOD-T-124覆盖

执行步骤：

- 观察Token预检依次读取zone与账号Worker脚本列表：均成功时通过；任一被拒绝返回观察拒绝，zone不符或结果为空返回未知；部署Token不能用作观察Token
- 准备成功后来源描述带public_ingress（账号ID、准备时得到的Worker ID、R2桶），凭据带观察Token；按存储形式解析后可创建公网入口观察器
- 观察预检被拒绝时不创建Worker、R2或端点，缺少观察Token时拒绝准备

可观察断言：

- 真实安装产生的来源可供公网入口观察使用
- 观察Token只读预检先于任何云端写入
- 可写的部署Token不会作为观察Token保存

反例与故障路径：

- zone或脚本读取被拒绝
- zone ID不符或脚本结果为空
- 缺少观察Token或与部署Token相同

清理：

- 仅清理本测试创建的临时目录，保持工作树既有改动和暂存区
- 不操作远端scope、宿主Docker、DNS或真实服务凭据

执行入口：

```bash
go test ./modules/mail/cloudflare/installer -count=1 -timeout=5m -run '^(TestObservationPreflightReadsZoneAndScripts|TestRuntimeHandoffRecordsPublicIngressAndObservation|TestObservationDenialCreatesNoResources)$'
```

有效性验证入口：

```bash
go test ./modules/mail/cloudflare/installer -count=1 -timeout=5m -run '^(TestObservationPreflightReadsZoneAndScripts|TestRuntimeHandoffRecordsPublicIngressAndObservation|TestObservationDenialCreatesNoResources)$'
```

## `MAILMOD-T-127` nans正式安装上两个Worker/R2来源之间按地址显式切换收件

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-062`
- 需求复核摘要：`sha256:c1c21313ecee6762c42f7673409e69caf5d1b346b180f22b0bd5b860c83d82d3`
- 实现复核摘要：`sha256:ddb54d982ad6a39333fe0850599a3f7650146d31b4b6069733b31781a53da9f9`
- Fixture：nans验收runner的source-switch组：由提交基线启动的一次性VM（Core、控制台、Mail正式安装，基线声明直接收件），开启访客网络；用户确认的Cloudflare测试账号、区域与受限令牌；公开测试收件人nan_mail_user
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`、`process`、`network`
- Oracle 来源：`runtime`、`network`、`database`
- 有效性证明：`counterexample`
- 有效性证据：首次正式运行前尚无反例证据；断言分别核对来源ID、步骤状态与HTTP状态，能区分未切换、隐式切换与重复执行
- 超时：`90m`
- 敏感数据：Cloudflare令牌仅经文件传入，请求日志中的*_token字段替换为<redacted>；证据不含令牌、Secret或密码。

前置条件：

- 用户已确认每次运行在其Cloudflare账号新建再删除测试Worker、R2桶与精确路由规则（本案例两套）；不修改DNS、既有Worker/桶或catch-all规则
- 来源B需另一对路由与只读观察Token（同一Token不能被两个来源共用），保存为nans上的cf-routing-b-token与cf-observe-b-token
- 令牌只在nans与VM内以0600保存，运行结束删除，日志与证据不含令牌值
- 测试经公网MX向测试域发送两封真实邮件，发件人与收件人均为测试收件人

执行步骤：

- 按T-124安装并经入站验证激活来源A
- 以drain_ids=[A]安装来源B并apply：A变为draining、B为active未激活，未发生隐式切换
- 管理员给本人邮箱加别名，对该别名执行入站验证激活B
- 经公网MX发往nan_mail_user@的邮件仍经A到达
- 管理员发起nan_mail_user@由A到B的切换：原样重放幂等，同操作ID改内容被拒
- 逐步执行target-local、destination、target-public、close-old-public、verify-public、close-old-local；每步读回，重放步骤操作ID返回原记录，旧版本请求被拒；target-public后该地址仍只有一条启用规则，且是原A规则的同一ID改指向B（原地交接，地址不落到兜底规则），close-old-public后仍是这一条B规则
- 经公网MX发往nan_mail_user@的邮件改经B到达；admin@未被切换；邮箱归属、出站草稿与非直接收件声明不变；A仍为draining
- runner删除本次两套路由规则、Worker、R2对象与桶并回读无残留

可观察断言：

- 切换只由管理员显式请求与逐步动作推进，每步持久记录并读回
- 新来源激活前不能作为切换目标；切换前旧来源继续收信
- 重放请求与步骤幂等，改动请求与过期版本被拒
- 切换后邮件经新来源到达，未切换地址仍由旧来源承接
- 邮箱归属、出站配置与收件声明不变，不自动改为NAS直接收件
- 云资源清理回读无残留

反例与故障路径：

- 同操作ID改地址的启动请求被拒
- 过期版本的步骤请求被拒
- 未列入切换的地址不被隐式切换

清理：

- runner在VM停止前停止Mail，在VM停止后删除本次两个Worker、R2对象与桶及指向它们的路由规则并回读无残留
- 删除VM内令牌文件与一次性VM磁盘

执行入口：

```bash
python3 test-env/scripts/mail-acceptance/run.py group source-switch --commit <FULLSHA>
```

有效性验证入口：

```bash
python3 test-env/scripts/mail-acceptance/run.py group source-switch --commit <FULLSHA>
```

## `MAILMOD-T-128` nans正式安装上来源切换的故障路径：目标未激活、写入中途重启后重新验证续行与部分切换

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-062`
- 需求复核摘要：`sha256:c1c21313ecee6762c42f7673409e69caf5d1b346b180f22b0bd5b860c83d82d3`
- 实现复核摘要：`sha256:1c809f9e5784be8f2fa0779e2de7f1d484531eb3dda0d6e47de62bdd7a3ee2b5`
- Fixture：nans验收runner的source-switch-faults组：同T-127（一次性VM，Core、控制台、Mail正式安装，开启访客网络；用户确认的Cloudflare测试账号、区域与受限令牌；公开测试收件人nan_mail_user）
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`、`process`、`network`
- Oracle 来源：`runtime`、`network`、`database`
- 有效性证明：`counterexample`
- 有效性证据：首次正式运行前尚无反例证据；断言分别核对HTTP状态、步骤状态与读回记录、按来源计数的入库邮件和Cloudflare规则列表，能区分重发写入、隐式切换与重复规则
- 超时：`120m`
- 敏感数据：Cloudflare令牌仅经文件传入，请求日志中的*_token字段替换为<redacted>；证据不含令牌、Secret或密码。

前置条件：

- 用户已确认每次运行在其Cloudflare账号新建再删除测试Worker、R2桶与精确路由规则（本案例两套）；不修改DNS、既有Worker/桶或catch-all规则
- 来源B需另一对路由与只读观察Token（同一Token不能被两个来源共用），保存为nans上的cf-routing-b-token与cf-observe-b-token
- 令牌只在nans与VM内以0600保存，运行结束删除，日志与证据不含令牌值
- 测试经公网MX向测试域发送六封真实邮件（nan_mail_user@三封、admin@三封）

执行步骤：

- 按T-127安装并激活来源A，以drain_ids=[A]安装来源B；B激活前发起到B的切换被拒
- 管理员给本人邮箱加别名并经入站验证激活B；发往nan_mail_user@与admin@的邮件仍经A到达
- 对nan_mail_user@与admin@发起同一次切换，只为nan_mail_user@逐步执行六步；其target-public步（Cloudflare写入）被接受后立即SIGKILL重启Mail容器，回应丢失
- 重启后该步不被自动重发（未发出则记为失败，已发出则只能用显式reconcile读回结算）；Mail重启使B的发布绑定失效，下一步被拒；管理员重新对B做入站验证后，同一切换改绑到B的新绑定并继续余下各步
- 部分切换状态下，发往nan_mail_user@的邮件经B到达，未执行步骤的admin@仍经draining的A到达
- 完成admin@的六步，切换complete；Cloudflare中每个地址只有一条启用的规则且指向B，没有指向A或重复的规则；admin@此后经B到达
- 邮箱归属、出站草稿与非直接收件声明不变
- runner删除本次两套路由规则、Worker、R2对象与桶并回读无残留

可观察断言：

- 新来源激活前不能作为切换目标
- 写入回应丢失与进程重启后，步骤不被自动重发；重启使目标的发布绑定失效时切换不能继续，管理员重新验证目标后同一切换改绑新绑定续行
- 部分切换时已切换地址经新来源到达，未切换地址仍由旧来源接收并补取
- 回应丢失不产生重复规则：每个地址最终只有一条指向新来源的规则
- 邮箱归属、出站配置与收件声明不变，不自动改为NAS直接收件
- 云资源清理回读无残留

反例与故障路径：

- 目标来源未激活时的切换请求被拒
- Mail重启后、重新验证目标前，切换的下一步被拒
- 部分切换中未执行步骤的地址不被隐式切换

清理：

- runner在VM停止前停止Mail，在VM停止后删除本次两个Worker、R2对象与桶及指向它们的路由规则并回读无残留
- 删除VM内令牌文件与一次性VM磁盘

执行入口：

```bash
python3 test-env/scripts/mail-acceptance/run.py group source-switch-faults --commit <FULLSHA>
```

有效性验证入口：

```bash
python3 test-env/scripts/mail-acceptance/run.py group source-switch-faults --commit <FULLSHA>
```

## `MAILMOD-T-129` nans正式安装上Worker/R2逐地址规则、信封分箱、NAS离线保管与最终回执

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-039`、`MAILMOD-R-040`、`MAILMOD-R-041`、`MAILMOD-R-057`、`MAILMOD-R-059`、`MAILMOD-R-060`
- 需求复核摘要：`sha256:8b2f9fb7a03531d83a4fbae6ba4aa611f1d20e9abf7badfd097b2cc7a966356e`
- 实现复核摘要：`sha256:e13d80153bd61eacb12c8a46a8345d6285b00c6a9ef51b6104582517e3b86530`
- Fixture：nans验收runner的cloud-intake组：由提交基线启动的一次性VM（Core、控制台、Mail正式安装，基线声明直接收件），开启访客网络；用户确认的Cloudflare测试账号、区域与受限令牌；公开测试收件人nan_mail_user
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`、`process`、`network`
- Oracle 来源：`runtime`、`network`、`database`
- 有效性证明：`counterexample`
- 有效性证据：首次正式运行前尚无反例证据；断言分别核对规则ID与数量、每箱新增行、Worker元数据和HTTP状态，能区分按头部分箱、遗留规则投递和重复导入
- 超时：`120m`
- 敏感数据：Cloudflare令牌仅经文件传入，请求日志中的*_token字段替换为<redacted>；证据不含令牌、Secret或密码。

前置条件：

- 用户已确认每次运行在其Cloudflare账号新建再删除测试Worker、R2桶与精确路由规则；不修改DNS、既有Worker/桶或catch-all规则
- 测试自建一条模拟清理失败的遗留规则（名称acceptance leftover），用后删除；runner另按Worker清理所有指向测试Worker的规则
- 令牌只在nans与VM内以0600保存，运行结束删除，日志与证据不含令牌值；Worker读取令牌只在VM内从Mail运行时配置文件读取、不写证据
- 测试经公网MX向测试域发送多封真实邮件，信封发件人与收件人均为测试地址

执行步骤：

- 按T-124安装并经入站验证激活Worker/R2来源A，记录该来源未纳管的全部规则
- alias.add与additional.create后各出现一条指向该Worker的受管规则
- 信封发往附加箱地址、To/Cc/Received/Delivered-To写其他地址的邮件只进附加箱；信封发往别名、头部To写附加箱地址（Bcc）的邮件只进本人箱；Worker记录的accepted_address为信封收件人
- alias.remove后受管规则被删除、Worker绑定关闭；测试建一条指向该Worker的遗留规则后，发往已移除别名的公网邮件在SMTP被拒、本人箱无新增，Mail不改动该遗留规则；主地址仍可收件
- 在测试遗留规则仍存在时重新添加别名，核对收件规则冲突、未启用及原规则未变。仅删除本次测试遗留规则，核对新受管规则。旧的验证结果与当前邮箱版本不符时仍不得显示入站就绪。重新经公网验证主地址后核对入站恢复和别名实际收件。
- alias.add后立即重启Mail，核对旧发布绑定失效并记录已有规则。暂停期间再加一个别名，确认本地投影完成但未发布。重新验证主地址后两个别名各有一条启用的规则且指向原Worker，若重启时已有规则则ID不变，一分钟后再次核对
- 停止Mail后先投附加箱（To写主地址）再投主地址，云端保留两封原文和目标180秒，NAS未导入。核对Cloudflare规则未变。仅在一次性VM将附加地址本地绑定的结束序号临时改为首封序号减一。启动后核对隔离、主地址正常入箱和管理页故障记录。恢复原绑定，核对原文摘要、目标邮箱、最终回执及同一记录的恢复时间，再次重启并等两个轮询周期。
- 同一最终回执重放被接受，不同摘要的回执返回409，交付记录不变
- 结束时该来源未纳管的规则不变；runner删除本次规则、Worker、R2对象与桶并回读无残留

可观察断言：

- 受管规则随地址新增、移除、重新加入而创建或删除，重启后收敛为一条，不改动未纳管规则
- 分箱只依据信封收件人，伪造头部与Bcc不改变归属
- 已移除地址即使云端仍有遗留规则也不能投递新邮件，其他地址照常收件
- NAS离线期间云端保留原文与目标且不改路由，恢复后补取、确认且不重复导入
- NAS完成与Worker最终回执分别持久记录，回执幂等，冲突回执被拒
- 目标未确认的原文在来源端可读，不入队、不进任何邮箱、不确认，轮询游标不越过该页。管理员看到source-binding-unconfirmed，后续正常邮件照常投递。恢复后仅按原信封目标入箱一次。
- 未纳管规则与新收件目标冲突时显示cloudflare-rule-conflict，无误接管或重复，冲突解除后恢复

反例与故障路径：

- 伪造To/Cc/Received/Delivered-To头
- Bcc收件
- 发往已移除别名（有遗留规则）
- 冲突摘要的最终回执
- 重启后重复导入
- 投递序号不在目标绑定的有效范围内
- 重新添加的别名已有未纳管规则

清理：

- runner在VM停止前停止Mail，在VM停止后删除本次Worker、R2对象与桶及指向它们的路由规则并回读无残留
- 删除VM内令牌文件与一次性VM磁盘

执行入口：

```bash
python3 test-env/scripts/mail-acceptance/run.py group cloud-intake --commit <FULLSHA>
```

有效性验证入口：

```bash
python3 test-env/scripts/mail-acceptance/run.py group cloud-intake --commit <FULLSHA>
```

## `MAILMOD-T-130` nans正式安装经受限SSH安装自管VPS直接收件、信封分箱、NAS离线保管、最终回执与容量恢复

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-039`、`MAILMOD-R-041`、`MAILMOD-R-057`、`MAILMOD-R-059`、`MAILMOD-R-060`、`MAILMOD-R-075`
- 需求复核摘要：`sha256:c8483b739feff8b7d92a490348a16b9b047d2b28efa584bde625aac4e1f97616`
- 实现复核摘要：`sha256:9bd46c4d28adc8d44f6e5823ff289641af3c6e8325502f695a0863933f564f36`
- Fixture：nans验收runner的vps-intake组：以VPS测试域（--domain vps.nan.hlong.wang）建的提交基线启动的一次性VM，开启访客网络；测试VPS为mm2上以主机网络运行的Debian 12 systemd容器（sshd 2222、SMTP 25、HTTPS 8465），测试域MX指向该VPS并有公网信任证书；公开测试收件人nan_mail_user
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`、`process`、`network`
- Oracle 来源：`runtime`、`network`、`database`
- 有效性证明：`counterexample`
- 有效性证据：首次正式运行前尚无反例证据；断言分别核对安装状态、每箱新增行、VPS元数据和HTTP状态，能区分按头部分箱、拒收失效和重复导入
- 超时：`120m`
- 敏感数据：SSH与证书私钥仅经文件传入，请求日志中的私钥字段替换为<redacted>；证据不含私钥、令牌、Secret或密码。

前置条件：

- 用户已授权在测试区域建立vps.nan.hlong.wang的MX与mx.vps.nan.hlong.wang的A记录，测试结束后删除
- VPS root已执行cloudrelay publish-bootstrap与bootstrap-install-access，为测试公钥安装受限anasmaildeploy账号；VPS防火墙为测试临时放行25、2222、8465
- SSH私钥、证书私钥只在nans与VM内以0600保存，运行结束删除，日志与证据不含其值；VPS读取令牌只在VM内从Mail运行时配置文件读取、不写证据
- 测试经公网MX向测试域发送多封真实邮件，信封发件人与收件人均为测试地址

执行步骤：

- 先验证转发域与收件域相同会在安装前返回forwarding-loop。保存vps-direct草稿（来源地址为VPS HTTPS源站），替换直接收件声明；管理员在内部AD DNS区域添加VPS主机A记录（AD DNS域即邮件域、不转发缺失名称）；Mail经受限SSH依次publish、activate、prepare、commit安装VPS来源，管理员apply后来源生效；入站验证前，配置核验对云端存取、收件路由、本地存入与激活分别显示未核验原因
- 在本人箱以automatic-public-mx-once完成入站验证：Mail向测试域公网MX（VPS 25端口）投信，VPS保存，Mail拉取并存入DMS；入站可启用；在VM内拒绝Mail到VPS HTTPS源站的连接后，来源访问检查不再通过并显示原因，恢复连接后重新通过。核对source-unreachable与恢复后的入站状态。
- alias.add与additional.create后，信封发往附加箱地址、伪造To/Cc/Received/Delivered-To的邮件只进附加箱；信封发往别名、头部To写附加箱地址（Bcc）的邮件只进本人箱；VPS记录的accepted_address为信封收件人
- 从未绑定的地址在SMTP被拒；alias.remove后绑定关闭，VPS拒收该别名，主地址仍可收件
- 停止Mail后先投附加箱（To写主地址）再投主地址，云端保留两封原文和目标180秒，NAS未导入。仅在一次性VM将附加地址本地绑定的结束序号临时改为首封序号减一。启动后核对隔离、主地址正常入箱和管理页故障记录。恢复原绑定，核对原文摘要、目标邮箱、最终回执及同一记录的恢复时间，再次重启并等两个轮询周期。
- 同一最终回执重放被接受，不同摘要的回执返回409，交付记录不变
- VPS总容量5 MiB，控制数据保留4 MiB。停止Mail，投递三封约300 KiB的原文，再投递约192 KiB的第四封。核对DATA阶段451、原文留存和容量告警。启动Mail，前三封入箱并确认后重发第四封，逐封核对摘要、回执和可用空间。重发前后分别核对管理页存储压力提示出现和清除。

可观察断言：

- Mail只经受限SSH账号完成VPS来源安装，安装后来源地址与草稿一致
- 公网MX到VPS、NAS拉取与DMS入库的入站验证链路完成
- 未核验与VPS不可达分别显示具体原因，不以安装成功代替投递证明
- 分箱只依据信封收件人，伪造头部与Bcc不改变归属
- 未绑定和已移除地址在VPS的SMTP阶段被拒，其他地址照常收件
- NAS离线期间VPS保留原文与目标，恢复后补取、确认且不重复导入
- NAS完成与VPS最终回执分别持久记录，回执幂等，冲突回执被拒
- 空间不足时VPS暂拒第四封，已接受的三封均保留。NAS确认后重发成功，每封仅完成一次，剩余空间足够再收一封相同大小的邮件时告警清除
- 目标未确认的原文在来源端可读，不入队、不进任何邮箱、不确认，轮询游标不越过该页。管理员看到source-binding-unconfirmed，后续正常邮件照常投递。恢复后仅按原信封目标入箱一次。
- 同域回环在安装前明确拒绝。连接失败或存储压力均显示具体原因并阻止入站就绪，条件解除后清除对应提示。

反例与故障路径：

- 伪造To/Cc/Received/Delivered-To头
- Bcc收件
- VPS源站不可达
- 发往从未绑定的地址
- 发往已移除别名
- 冲突摘要的最终回执
- 重启后重复导入
- VPS容量不足时在DATA阶段临时拒收
- 投递序号不在目标绑定的有效范围内
- 转发域与收件域相同

清理：

- 删除VM内SSH私钥、证书与VPS描述文件及一次性VM磁盘
- 本次安装的中继留在VPS容器内；下次运行前由VPS root执行/root/anas-acc-vps/reset.sh重建容器；全部VPS测试结束后删除容器、镜像、防火墙放行规则与两条测试DNS记录

执行入口：

```bash
python3 test-env/scripts/mail-acceptance/run.py group vps-intake --commit <FULLSHA> --domain vps.nan.hlong.wang
```

有效性验证入口：

```bash
python3 test-env/scripts/mail-acceptance/run.py group vps-intake --commit <FULLSHA> --domain vps.nan.hlong.wang
```

## `MAILMOD-T-131` nans 验证 Worker/R2 签名通知、轮询补取、迟到通知与离线重试

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-056`、`MAILMOD-R-057`、`MAILMOD-R-059`
- 需求复核摘要：`sha256:a0d728d41e60d2563ee47709a1d7c1c61f9c31bc7f7b14226a00c00ea7ac6c04`
- 实现复核摘要：`sha256:68340f128106d65112fb9031710c0f0e08be9d91d52f64293ce3a17e54c4ccc8`
- Fixture：nans 验收 runner 的 cloud-notify 组使用一次性虚拟机、nan.hlong.wang 的真实公网 MX、Cloudflare 邮件路由、Worker 和 R2、Mail、PostgreSQL 和 DMS。仅用临时 Quick Tunnel 接收通知，测试范围不含标准部署自动提供公网地址。
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`、`process`、`network`
- Oracle 来源：`runtime`、`network`、`database`
- 有效性证明：`counterexample`
- 有效性证据：对照同一来源的即时通知和无通知轮询时间，核对篡改签名与原签名的响应差异。用来源逐次记录、NAS 通知与任务行、原文摘要和 DMS 副本数识别误确认、无限重试或重复投递。
- 超时：`120m`
- 敏感数据：Cloudflare 令牌及来源凭据仅从私有文件读取。签名重放使用的原始请求只保存在内存，证据不写入密钥、签名、密码或邮件正文。

前置条件：

- 用 prepare.py --notification 单独构建 Mail Hook 测试包并保留差异文件，运行 run.py baseline --commit <notification-baseline> 时使用带 -notify 后缀和摘要的独立产物目录。先在虚拟机私域登录，启用来源时让 MAIL_DOMAIN 和 MAIL_URL 使用临时隧道主机名，虚拟机内部证书只额外覆盖此次分配的主机名。虚拟机的 Samba 仅在自己的区域登记原有的 Mail 私域名。Mail 服务、Worker 和 VPS 中继沿用该基线代码。
- 在 runner/../cloudflared 放置可执行的 Linux amd64 版 cloudflared。虚拟机可访问网络，允许通过临时 Quick Tunnel 转发经认证的 POST /api/ingress/notify，其他路径不对外开放。
- 已准备授权的 Cloudflare 测试账号、区域和受限令牌，可在本次测试中新建和删除 Worker、R2 桶及精确路由规则。保留既有 DNS、Worker、桶和其他规则。
- 公网 MX 可向测试域的 nan_mail_user 投递验证信和带唯一标记的测试邮件。凭据经私有文件提供。

执行步骤：

- 启动临时隧道，使用公共加密 DNS 核对入口后在本地域登录管理员账号。保存含通知地址的 Worker/R2 草稿，安装并应用测试来源，经公网 MX 验证主地址并激活收件。
- 在一次成功轮询后投递第一封邮件。核对 v2 签名、来源和代次、通知 ID、消息 ID、邮箱与端点。比对 NAS 持久通知、任务创建和轮询时间，核对来源记录的 HTTP 202、通知时间以及独立的最终交付回执。
- 第二封邮件的通知暂回 HTTP 503。等待正常轮询完成交付，确认 NAS 尚无这条通知。篡改签名后重放，再迟到重放原始签名通知，核对两次响应、通知行数和原交付回执。
- 停止一次性虚拟机内的 Mail，投递第三封邮件。首轮通知返回 HTTP 202 响应头后延迟响应正文直至超时，后两次依次返回 HTTP 429 和 503。逐次回读来源的尝试次数、错误和下一次尝试时间，比较重试前后的原文摘要，耗尽后再观察 75 秒。
- 恢复 Mail，等待轮询取回第三封邮件。逐封核对原文摘要、NAS 任务、DMS 实际邮箱中的副本数和来源最终回执，复查前两条通知记录及第三条通知耗尽状态。

可观察断言：

- 来源通知仅包含经认证的收件提示，不携带原文。第一封的通知持久登记后才唤醒取信，轮询和任务创建均早于上一轮成功后的 60 秒，来源记录一次已送达的通知。
- 通知暂时失败时轮询仍能独立完成收件。第二封在上轮成功至少 59 秒后由轮询取回。篡改签名返回 401 且不入账，原签名迟到重放返回 202，只有一条有效通知，既有交付记录不变。
- 第三封沿用同一通知 ID，首轮记录 timeout，随后两轮记录 http-response。两次重试的计划时间相隔 240 秒，实际发送距首次分别至少 55 秒、295 秒。第三次后状态为 exhausted，无下一次尝试或第四次请求。
- 离线时原文和目标保留，无通知成功或交付标记。恢复后第三封由轮询取回，通知仍为 exhausted，NAS 不补造通知。
- 三封邮件各有一个任务和一份正确邮箱中的 DMS 副本。来源最终回执的 ID、状态、摘要与 NAS 记录一致，来源原文仍可读取。

反例与故障路径：

- 通知暂时返回 HTTP 503
- 签名被篡改
- 原签名通知晚于邮件最终交付
- 收到 HTTP 202 响应头后读取正文超时
- Mail 停机期间连续失败直至耗尽
- 恢复后重复导入或回退既有交付记录

清理：

- 恢复测试虚拟机内的 Mail，停止通知转发和 cloudflared，关闭临时隧道。
- 停止测试 Mail 后删除本次创建的路由规则、Worker、R2 对象和桶，回读确认无残留。
- 移除虚拟机内的临时凭据和一次性虚拟机磁盘，保留脱敏的测试证据。

执行入口：

```bash
python3 test-env/scripts/mail-acceptance/run.py group cloud-notify --commit <notification-baseline>
```

有效性验证入口：

```bash
python3 test-env/scripts/mail-acceptance/run.py group cloud-notify --commit <notification-baseline>
```

## `MAILMOD-T-132` nans 验证自管 VPS 签名通知、轮询补取、迟到通知与离线重试

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-056`、`MAILMOD-R-057`、`MAILMOD-R-059`
- 需求复核摘要：`sha256:a0d728d41e60d2563ee47709a1d7c1c61f9c31bc7f7b14226a00c00ea7ac6c04`
- 实现复核摘要：`sha256:83a9d33665f0b2f8cb1d42a6697d1d51e8aa6f66c3a6411bd240b43be175b835`
- Fixture：nans 验收 runner 的 vps-notify 组使用一次性虚拟机、vps.nan.hlong.wang 的真实公网 MX、受限 SSH 安装的 VPS 中继、Mail、PostgreSQL 和 DMS。仅用临时 Quick Tunnel 接收通知，测试范围不含标准部署自动提供公网地址。
- 目标能力：`ssh`、`docker`、`filesystem`、`https`、`database`、`process`、`network`
- Oracle 来源：`runtime`、`network`、`database`
- 有效性证明：`counterexample`
- 有效性证据：对照同一来源的即时通知和无通知轮询时间，核对篡改签名与原签名的响应差异。用来源逐次记录、NAS 通知与任务行、原文摘要和 DMS 副本数识别误确认、无限重试或重复投递。
- 超时：`120m`
- 敏感数据：SSH 私钥和证书私钥及来源凭据仅从私有文件读取。签名重放使用的原始请求只保存在内存，证据不写入密钥、签名、密码或邮件正文。

前置条件：

- 用 prepare.py --notification 单独构建 Mail Hook 测试包并保留差异文件，运行 run.py baseline --commit <notification-baseline> 时使用带 -notify 后缀和摘要的独立产物目录。先在虚拟机私域登录，启用来源时让 MAIL_DOMAIN 和 MAIL_URL 使用临时隧道主机名，虚拟机内部证书只额外覆盖此次分配的主机名。虚拟机的 Samba 仅在自己的区域登记原有的 Mail 私域名。Mail 服务、Worker 和 VPS 中继沿用该基线代码。
- 在 runner/../cloudflared 放置可执行的 Linux amd64 版 cloudflared。虚拟机可访问网络，允许通过临时 Quick Tunnel 转发经认证的 POST /api/ingress/notify，其他路径不对外开放。
- 测试域 MX 已指向隔离 VPS，已准备受信任的 HTTPS 证书和主机密钥，安装受限的 anasmaildeploy 账号及中继引导程序，开放测试用 SMTP、SSH 和来源 HTTPS 端口。
- 公网 MX 可向测试域的 nan_mail_user 投递验证信和带唯一标记的测试邮件。凭据经私有文件提供。

执行步骤：

- 启动临时隧道，使用公共加密 DNS 核对入口后在本地域登录管理员账号。保存含通知地址的 vps-direct 草稿，经受限 SSH 安装并应用中继，经公网 MX 验证主地址并激活收件。
- 在一次成功轮询后投递第一封邮件。核对 v2 签名、来源和代次、通知 ID、消息 ID、邮箱与端点。比对 NAS 持久通知、任务创建和轮询时间，核对来源记录的 HTTP 202、通知时间以及独立的最终交付回执。
- 第二封邮件的通知暂回 HTTP 503。等待正常轮询完成交付，确认 NAS 尚无这条通知。篡改签名后重放，再迟到重放原始签名通知，核对两次响应、通知行数和原交付回执。
- 停止一次性虚拟机内的 Mail，投递第三封邮件。首轮通知返回 HTTP 202 响应头后延迟响应正文直至超时，后两次依次返回 HTTP 429 和 503。逐次回读来源的尝试次数、错误和下一次尝试时间，比较重试前后的原文摘要，耗尽后再观察 75 秒。
- 恢复 Mail，等待轮询取回第三封邮件。逐封核对原文摘要、NAS 任务、DMS 实际邮箱中的副本数和来源最终回执，复查前两条通知记录及第三条通知耗尽状态。

可观察断言：

- 来源通知仅包含经认证的收件提示，不携带原文。第一封的通知持久登记后才唤醒取信，轮询和任务创建均早于上一轮成功后的 60 秒，来源记录一次已送达的通知。
- 通知暂时失败时轮询仍能独立完成收件。第二封在上轮成功至少 59 秒后由轮询取回。篡改签名返回 401 且不入账，原签名迟到重放返回 202，只有一条有效通知，既有交付记录不变。
- 第三封沿用同一通知 ID，首轮记录 timeout，随后两轮记录 http-response。两次重试的计划时间相隔 240 秒，实际发送距首次分别至少 55 秒、295 秒。第三次后状态为 exhausted，无下一次尝试或第四次请求。
- 离线时原文和目标保留，无通知成功或交付标记。恢复后第三封由轮询取回，通知仍为 exhausted，NAS 不补造通知。
- 三封邮件各有一个任务和一份正确邮箱中的 DMS 副本。来源最终回执的 ID、状态、摘要与 NAS 记录一致，来源原文仍可读取。

反例与故障路径：

- 通知暂时返回 HTTP 503
- 签名被篡改
- 原签名通知晚于邮件最终交付
- 收到 HTTP 202 响应头后读取正文超时
- Mail 停机期间连续失败直至耗尽
- 恢复后重复导入或回退既有交付记录

清理：

- 恢复测试虚拟机内的 Mail，停止通知转发和 cloudflared，关闭临时隧道。
- 按 T-130 的隔离 VPS 清理步骤处理本次中继，在下一次测试前恢复测试容器，保留既有服务。
- 移除虚拟机内的临时凭据和一次性虚拟机磁盘，保留脱敏的测试证据。

执行入口：

```bash
python3 test-env/scripts/mail-acceptance/run.py group vps-notify --commit <notification-baseline> --domain vps.nan.hlong.wang
```

有效性验证入口：

```bash
python3 test-env/scripts/mail-acceptance/run.py group vps-notify --commit <notification-baseline> --domain vps.nan.hlong.wang
```

## `MAILMOD-T-133` 自管中继独立外网逐地址 SMTP 观察与 nans 时效核验

- 级别：`e2e`
- 覆盖需求：`MAILMOD-R-050`
- 需求复核摘要：`sha256:02fd8a18f1d5c2b19a03d91143b463c872c99671253d42ed18b483d2c63645ca`
- 实现复核摘要：`sha256:ab510030daeea9791b344b911557c84862ab809d0d135899a4c99981d7eead71`
- Fixture：nans 作为验收端。另用获准的独立外网主机观察 vps.nan.hlong.wang 的隔离中继 mx.vps.nan.hlong.wang。两端采用同一源码构建的 Mail 命令。
- 目标能力：`network`、`ssh`、`process`、`filesystem`
- Oracle 来源：`runtime`、`network`
- 有效性证明：`counterexample`
- 有效性证据：真实检查逐项核对测试域记录、地址与 SMTP 结果。对照同一接收端拒收本机报告与独立报告，受控结果中改变时间、来源和单个地址时汇总必须随之失效或改变。
- 超时：`5m`
- 敏感数据：不提交身份凭据、邮件或未经筛选的 SMTP 问候。仅在私有证据目录保留主机名与公开路由结果。

前置条件：

- 核对独立节点的身份和网络位置，确认与 NAS 和目标中继不是同一网络。仅在已授权的测试节点执行，不能用 nans 自身的结果代替。
- 测试域预期只有优先级 10 的 MX，指向 mx.vps.nan.hlong.wang，当前仅发布 A 140.238.244.119。按真实记录核验，未经确认的变更不得跳过。

执行步骤：

- 在 nans 运行同版本定向用例和一次本机连接对照。用空输入和本机结果核验未获取独立观察时的状态。
- 通过验证过的连接在独立主机执行一次 anas-mail mail-observe-vps vps.nan.hlong.wang mx.vps.nan.hlong.wang。确认程序正常退出并原样保存输出，单独记录主机名和制品摘要。
- 在有效期内把结果经可信通道交给 nans。用独立取得的主机名设置 MAIL_VPS_OBSERVER，原始结果文件路径设置 MAIL_VPS_REPORT。用同版 go test -c 生成的 service.test 在 nans 运行 TestRelayObservationNansLive，调用 --check 核对实际 MX、每个 A 和 AAAA 地址的握手、时间和状态。两项环境变量缺失导致的跳过不算通过。
- 用受控用例验证 IPv4 与 IPv6 混合结果、拒绝、超时、观察节点故障、过期、身份不符和数据不一致。模拟第 3.152 秒才收齐的 EHLO 回复，对照 3 秒和 12 秒的单地址时限，另验无响应及上级时限更早到期。

可观察断言：

- 独立观察与授权测试域和预期中继匹配，保留时间、逐地址 TCP、SMTP、TLS 结果及协议阶段。核对 TCP 已连接、已到达 TLS 阶段、收到完整问候且证书验证成功。
- 某个地址成功不能覆盖其他地址的失败。拒绝或异常问候与观察节点自身故障区分，未知不冒充公网可达或不可达。
- 无独立节点、结果过期、观察者或目标不匹配、明细与汇总矛盾时不能判为可达。不得通过重新读取延长有效期。

反例与故障路径：

- 本机提交自身的结果，观察者不符或空输入
- 某个地址拒绝，另一地址可达或未知
- 结果过期、未来时间、无效地址、重复地址、非预期 MX、非原始输出
- TCP 已连接后等待问候或 EHLO 超时，TCP 被拒绝却声称 TLS 已验证，缺失协议阶段

清理：

- 移除本轮临时可执行文件，保留主机快照、摘要、真实结果及失败证据。

执行入口：

```bash
go test ./modules/mail/service -run '^TestVPSObservation'
go test ./modules/mail/service -run '^TestRelayObservationNansLive$' -count=1 -v
```

有效性验证入口：

```bash
go test ./modules/mail/service -run '^TestVPSObservation'
```
