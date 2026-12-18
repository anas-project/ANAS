# Personal bookkeeping

On phones the originals list groups source, time, size and reference count by file. Pages follow the system theme.

Status: M1 foundation and the M2 original-upload subset verified; the product remains in development. Go entry point, data models, PostgreSQL storage and OIDC code exist; an isolated Linux/amd64 HTTP combination passed with PostgreSQL 18.6 and a real Dex v2.43.1 process. The isolated AD/Casdoor mail-configuration browser flow has also passed; complete business UI acceptance remains pending. A developing Module manifest, Hook, Compose entry and image build recipe now exist. A release image and real ANAS installation are not yet verified.

<!-- generated:module-facts:start -->
| Item | Value |
| --- | --- |
| Module | `bookkeeping` |
| Version / revision | `0.1.0-r2` |
| Status | `developing` |
| Category | `app` |
| Runtime | `compose` |
<!-- generated:module-facts:end -->

## Current scope

Transactions represent expenses, income, refunds, transfers and credit-card repayments. They can contain multiple payments/refunds and multiple pieces of evidence per category. Initial categories are shopping, payment, bank, receipt and invoice. Amounts use decimal strings with explicit currencies; acquisition provenance is separate from business categories.

Pages offer IAM sign-in, a home overview (original count and latest upload, Mail subscription and receipt status, transaction descriptions), original upload/list/download, deletion confirmation and sign-out; each page has empty states and a localized error page, while APIs keep JSON error codes. Pages support the eight interface languages in this order: the in-app choice (the page switcher, kept only in this application's cookie and never written back to the portal; "Follow portal language" clears it), the portal language (passed as `?lang` when the portal opens the application and remembered here), `Accept-Language`, the deployment default language, then English. APIs expose categories, transactions, material metadata and original operations. Internal storage operations support future ingestion and fixtures, not arbitrary user editing. Mail-subscription original preservation has an implementation candidate; general external mailbox synchronization is deferred. Plugins, monetary totals, reconciliation states, reports and AI are not implemented.

## Development execution

Use the repository Go version, a dedicated PostgreSQL database, a trusted HTTPS reverse proxy and an OIDC Provider. Existing `pgx/v5` and `go-oidc/v3` dependencies are reused; no dependency was added. Standalone execution also requires PostgreSQL.

```bash
go build -o /tmp/anas-bookkeeping ./modules/bookkeeping/service
/tmp/anas-bookkeeping /absolute/private/bookkeeping.json
```

Configuration must be a regular private file, such as mode `0600`, with no group/other permissions or symlink. The following is a structural example, not real credentials. Startup creates `bk_*` tables: use a dedicated bookkeeping database.

```json
{
  "listen": "127.0.0.1:8080",
  "url": "https://bookkeeping.example.test",
  "database_url": "postgres://bookkeeping:REPLACE_ME@db.example.test/bookkeeping?sslmode=verify-full",
  "issuer": "https://iam.example.test",
  "client_id": "bookkeeping",
  "client_secret": "REPLACE_ME",
  "token_auth_method": "client_secret_basic",
  "ca_file": "",
  "anas": false,
  "max_original_bytes": 20971520
}
```

`url` is the public HTTPS origin without a path or trailing slash. The HTTP backend must only be reachable through the controlled proxy, which preserves the public Host. Forwarded headers do not define trust. `ca_file` adds an IAM private CA; database TLS uses `database_url` parameters. Token authentication supports `client_secret_basic`, `client_secret_post`, or public-client `none`, which rejects a configured secret.

Register `/oidc/callback` and the logout redirect `/oidc/logout-callback`. `anas: true` requires an ANAS identity anchor in subject; standalone IAM retains opaque subjects. Both modes bind ledgers to issuer and subject, never editable names/emails. Changing issuer does not automatically migrate ownership.

## Original upload

After signing in, use the originals page to save XLSX statements or PDF/JPEG/PNG receipts. Upload saves an unrecognized original without creating a transaction; bank-template parsing and OCR are not implemented. PostgreSQL retains exact bytes; downloads verify SHA-256. The default per-file limit is 20 MiB. Set `max_original_bytes` in bytes: omitted or zero selects the default; a positive value cannot exceed 1073740800. Proxy upload limits must also allow form overhead. The application upload deadline is two minutes.

Deletion displays the file and reference count. Evidence or attachment references block deletion and preserve both bytes and references. Explicit confirmation deletes an unreferenced original and its metadata. The list currently shows at most 100 recent originals. Mail-subscription preservation and recovery follow the technical notes; complete real-host acceptance remains in the paired plan. See the [Chinese ingestion design](docs/architecture/material-ingestion.md).

## Sessions and logout

PostgreSQL sessions use Secure/HttpOnly/SameSite cookies and expire within one hour or the ID token expiry, whichever comes first. Database failures deny access. Sign-out revokes the local session first, then uses the discovered standard IAM logout endpoint when available; otherwise sign-out is local only.

`POST /oidc/backchannel-logout` includes candidate signature, event and replay checks. IAM-initiated logout and administrator revocation require real Provider acceptance. Group-removal and directory-disable notification integration remains unfinished, so this is not release-ready. There is no emergency local login or password administration.

## Validation and limitations

```bash
go test -race ./modules/bookkeeping/...
go vet ./modules/bookkeeping/...
```

OIDC tests use temporary local TLS listeners and synthetic RSA tokens. PostgreSQL tests require `BOOKKEEPING_TEST_CONFIG`, a private `0600` JSON file containing `{"database_url":"..."}`. Its database name must start with `bookkeeping_test_`. Tests create and remove only their own random schema. Without configuration they report `SKIP`, not database acceptance.

The real two-user entry is `bash test-env/scripts/bookkeeping-iam-test.sh`. `BOOKKEEPING_LIVE_CONFIG` must identify a private 0600 JSON file containing `database_url`, the absolute candidate `binary`, TLS `cert`/`key`, `client_secret`, and two `users` with `Email`/`Password`/`ID`. Use a loopback database named `bookkeeping_test_*`, isolated test domains, Dex port 5556, application HTTP 18080 and fixture TLS 19443. The test starts the actual candidate and verifies wrong passwords, cross-user read/write denial and old-cookie rejection after logout. Use only disposable test identities and databases.

The M2 remote run on 2026-11-01 passed 20 top-level tests with no failures or skips. These are standalone Dex/PostgreSQL protocol and API results; browser UI, ANAS installation and the LLNG combination remain unverified.

Mail-original ingestion and persistent recovery have an implementation candidate; complete backup/recovery, upgrade and real deployment acceptance remain pending. Do not use this candidate for real accounts. All confirmed requirements remain in scope; see the [implementation plan](dev-docs/plans/bookkeeping.md), [technical notes](docs/technical.en.md) and [Chinese foundation design](docs/architecture/bookkeeping.md).

## ANAS installation candidate

The Module uses one Go service, a dedicated PostgreSQL Resource, an OIDC Capability and the `mail_access/webhook` Contract. `traefik` is the HTTPS entry. Providers and per-instance credentials are resolved by ANAS; do not copy Mail or database credentials into configuration. Mail configuration is available at `/settings/mail`. Signed webhooks commit pending receipts before complete MIME retrieval; pagination recovers missed events. Configuration and receipt ACKs do not mean content is saved or a bill is created.

```yaml
modules:
  bookkeeping: {}
```

The private runtime file is reconstructed by `render_env`/`runtime_restore` in `state/runtime/<module>/config/config.json` (the actual root is supplied by Runner). It is mounted read-only, with mode 0600; only this Module's Mail Resource is projected. No mail database, Maildir, IMAP or SMTP credential is mounted. The Hook publishes its UID/GID as the container identity, matching the Runner user that writes the private file. All Linux capabilities are dropped and the filesystem is read-only. The managed PostgreSQL connection uses a dedicated internal Provider network with `sslmode=disable`; standalone DSNs may use verified TLS. Database removal retains the Resource. Backup/restore and a real Compose build remain acceptance gates.

## Identity and user management

PKCE uses a public OIDC client `anas-bookkeeping`. ANAS registers fixed login, logout and back-channel callbacks and requests `sub:anasIdentityAnchor:1`. With directory application filtering enabled, admission is restricted to `APP_bookkeeping`, `APP_all` and the configured administrator group. This does not authorize access to another person's ledger. Names and email do not determine ownership. There is no LDAP password writeback or local password store.

| Directory change | Candidate behavior and evidence level |
| --- | --- |
| `sAMAccountName` changes | Inferred from the identity key: unchanged issuer/anchor retains the ledger; no username field is stored. Real directory E2E pending. |
| `mail` changes | Inferred: ignored for account binding; no email uniqueness constraint. Real directory E2E pending. |
| `displayName` or profile changes | Inferred: no profile copy is stored or refreshed. |
| Direct/recursive group membership changes | Inferred: new-login admission is enforced by IAM; existing application sessions have no directory event integration yet. |
| Account disabled | Inferred: existing sessions need verified back-channel logout or expire within one hour/token expiry. No application API keys or SSH/deploy keys exist. |
| Account deleted | Inferred: same session limitation; ledger and originals remain attached to the previous anchor. |
| Identifier reused | Synthetic protocol tests verify subject binding: a different anchor receives a different ledger; real directory E2E pending. |

The persistent identity key is `(issuer, sub)`; ANAS requires the stable directory anchor as `sub`. Real group-disable/delete revocation is unverified. The operational fallback is to stop `anas_bookkeeping` through the workspace's Compose runtime, disable the person in IAM, and keep the service stopped until affected sessions expire or verified revocation is completed; do not delete ledger data to revoke login. There is no per-user administrative revocation CLI yet.

## Administrator access and IAM recovery

Use IAM for daily and administrator login; administrators have their own personal ledger. There is no emergency local administrator or independent password. When IAM fails, restore IAM and its TLS trust before retrying. Application sign-out first revokes the local session and then uses the discovered IAM logout endpoint. The registered `POST /oidc/backchannel-logout` checks signed logout tokens and revokes by issuer plus sid/sub. Real IAM-initiated and administrator session revocation remain unverified; the logout redirect is navigation only.

## Management commands

Use `anas config list bookkeeping -w /srv/anas --json` to inspect configuration and `anas config set bookkeeping.max_original_bytes 20971520 -w /srv/anas --defer` to change the upload limit. Review the normal workspace plan before applying. `anas-bookkeeping healthcheck PRIVATE_CONFIG_JSON` probes the running local HTTP server and database without re-registering IAM. There is no local-user, password lookup or dedicated credential-rotation command. Resource secrets remain in the ANAS Secret Store.

## All configuration parameters

| Path | Type | Constraints | Default | Default source | Environment | Input required | Must resolve | Sensitive | Editability | Effect | Purpose |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `bookkeeping.db_type` | enum (`postgres`) | — | `postgres` | `static` | `BOOKKEEPING_DB_TYPE` | no | no | no | yes | `container_recreate` | Managed PostgreSQL Provider. |
| `bookkeeping.domain_prefix` | string | `length: 1..63`; `pattern: ^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$` | `bookkeeping` | `static` | `BOOKKEEPING_DOMAIN_PREFIX` | no | no | no | yes | `container_recreate` | Public HTTPS hostname prefix. |
| `bookkeeping.iam_protocol` | enum (`oidc`) | — | `oidc` | `static` | `BOOKKEEPING_IAM_PROTOCOL` | no | no | no | yes | `container_recreate` | OIDC authentication Capability. |
| `bookkeeping.mail_interface` | enum (`webhook`) | — | `webhook` | `static` | `BOOKKEEPING_MAIL_INTERFACE` | no | no | no | yes | `container_recreate` | Webhook interface for the Mail subscription Contract. |
| `bookkeeping.max_original_bytes` | int | `1..1073740800` | `20971520` | `static` | `BOOKKEEPING_MAX_ORIGINAL_BYTES` | no | no | no | yes | `container_recreate` | Maximum size of a newly uploaded original in bytes. |
