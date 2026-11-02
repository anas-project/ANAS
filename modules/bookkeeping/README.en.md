# Personal bookkeeping

Status: M1 foundation and the M2 original-upload subset verified; the product remains in development. Go entry point, data models, PostgreSQL storage and OIDC code exist; an isolated Linux/amd64 HTTP combination passed with PostgreSQL 18.6 and a real Dex v2.43.1 process. ANAS Provider combinations and browser UI acceptance remain pending. There is no Module manifest, release image or ANAS installation entry yet.

## Current scope

Transactions represent expenses, income, refunds, transfers and credit-card repayments. They can contain multiple payments/refunds and multiple pieces of evidence per category. Initial categories are shopping, payment, bank, receipt and invoice. Amounts use decimal strings with explicit currencies; acquisition provenance is separate from business categories.

Pages offer IAM sign-in, transaction summaries, original upload/list/download, deletion confirmation and sign-out. APIs expose categories, transactions, material metadata and original operations. Internal storage operations support future ingestion and fixtures, not arbitrary user editing. Mail synchronization, plugins, monetary totals, reconciliation states, reports and AI are not implemented.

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

Deletion displays the file and reference count. Evidence or attachment references block deletion and preserve both bytes and references. Explicit confirmation deletes an unreferenced original and its metadata. The list currently shows at most 100 recent originals. Mail ingestion and source-mail deletion retention still await integration. See the [Chinese ingestion design](docs/architecture/material-ingestion.md).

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

The M2 remote run on 2026-11-01 passed 20 top-level tests with no failures or skips. These are standalone Dex/PostgreSQL protocol and API results; browser UI, ANAS installation and Casdoor/LLNG combinations remain unverified.

Mail-original ingestion, backup/recovery, full upgrade and real deployment acceptance remain pending. Do not use this candidate for real accounts. All confirmed requirements remain in scope; see the [implementation plan](dev-docs/plans/bookkeeping.md), [technical notes](docs/technical.en.md) and [Chinese foundation design](docs/architecture/bookkeeping.md).
