# Bookkeeping technical notes

<!-- generated:module-identity:start -->
> Status: current implementation; based on `0.1.0-r1` / `anas.module/v1`.
<!-- generated:module-identity:end -->

Status: internal candidate with an isolated HTTP combination verified on PostgreSQL 18.6 and Dex v2.43.1. A developing Module packaging candidate exists; the isolated AD/Casdoor mail-configuration browser flow passed, while full Core installation and business UI acceptance remain pending.

`ledger/model.go` defines five stable source categories with optional `reference`, `party`, `date` and `amount` fields. Text, dates and monetary values are validated; unknown categories/fields cannot silently extend structure. Money requires a nonnegative decimal string (up to 64 integer and 32 fractional digits) and a 3–12-character uppercase currency code. Validation checks syntax, not external currency registration. Direction belongs to the fund kind; no totals or allocation are computed. Unknown occurrence dates remain empty rather than falling back to arrival time.

`ledger/schema.sql` and `store.go` use exact PostgreSQL `numeric`, JSONB fields and composite foreign keys containing ledger ownership. Transaction, fund, evidence and attachment links are replaced in one transaction with version checks; failure restores the previous version. The v2 `ledger/originals.sql` migration adds exact `bytea` contents, size, SHA-256 and creation time. `SaveOriginal` atomically saves metadata and contents. Existing metadata-only materials are not treated as saved originals. Import cannot silently overwrite material IDs. Detail reads use repeatable-read transactions; lists currently return at most 100 summaries. Full pagination/filtering is later work.

Startup migration checks ordered v1/v2 SQL checksums under a transactional lock and rejects unknown versions, missing history or drift. Tables use the `bk_` prefix in a dedicated database. Fixed errors avoid exposing DSNs or driver diagnostics.

`ledger/session.go` accepts identities already verified by OIDC; HTTP cannot supply arbitrary authenticated identities. Issuer/subject identify the ledger. Sessions store token hashes, sid, ID-token issue time and expiry. Five-minute login flows atomically consume state/browser hashes. Issuer-scoped serialization coordinates session admission and back-channel logout. Ten-minute logout records prevent late callbacks from reviving revoked sessions and reject jti replay. Reconciliation and user-confirmation states are not implemented.

`service/oidc.go` reuses go-oidc RS256 verification with HTTPS, same-origin discovery endpoints and no redirects. It checks signature, issuer, audience/azp, nonce, timing and optional access-token hashes. ANAS mode requires a UUID-shaped identity anchor; standalone mode allows opaque subjects. Callbacks, sessions and content APIs enforce the configured issuer.

`service/http.go` derives ownership only from the protected cookie. Browser sign-out requires Origin and CSRF; back-channel rejects browser cookies/origins. Source locators are returned as data, never fetched or executed. HTML is escaped, APIs return JSON and caching is disabled. Page templates live in `service/pages.go`; texts are named keys in the eight-language dictionaries of `service/i18n.go`, and tests check that every language has the same keys and format verbs. The language comes from the in-app choice (switcher links `?set_lang=`, stored in `__Host-bookkeeping-lang`, effective only in this application, cleared by `?set_lang=portal`), then the portal language (launch links `?lang=`, stored in `__Host-bookkeeping-portal-lang`), then `Accept-Language`, the private `default_language` setting (projected by the Hook from `DEFAULT_LANGUAGE`) and English; both query parameters are removed after reading so strict query checks such as `/settings/mail` are unaffected, and an unsupported explicit choice resolves to English directly. The home page reads at most 100 original summaries (showing "at least" at the cap) and local mail receipts, and calls the same Mail subscription query as `/settings/mail` with a 5-second limit; a failing part only shows a notice in its own card. Failures on HTML routes (`/`, `/materials*`, `/settings/mail*`) render a localized error page with the original status code, while `/api/*` keeps JSON error codes. Times are shown in UTC. The plain HTTP listener belongs behind a controlled HTTPS proxy.

`service/materials.go` implements `GET /materials`, `POST /materials/upload`, `GET /materials/{id}` and confirmation forms. APIs are `GET/POST /api/materials`, `GET /api/materials/{id}/content`, `GET /api/materials/{id}/usage` and `POST /api/materials/{id}/delete`. Multipart uploads accept only `csrf` and `file`; deletion accepts form `csrf` and `confirm` (the original ID). Writes require the configured same-origin Origin and session CSRF. Responses use 201 for saved, 204 for deleted, 400 for invalid format/confirmation, 404 for inaccessible, 409 for referenced, 413 for oversized and 503 for storage/integrity errors.

`max_original_bytes` defaults to 20971520; omitted/zero uses the default, while positive values cannot exceed 1073740800. Bounded reading allows 64 KiB form overhead and two minutes without temporary files. Only a complete multipart request can save a material; interruptions, unknown fields and duplicate files fail. Filenames are display/download data, never paths. XLSX validation checks OOXML workbook/worksheet relationships and types; PDF checks its signature/end marker; PNG/JPEG checks image headers. These are preliminary format checks, not complete parsing, bank-template interpretation or OCR. Relationship targets are never fetched. See [Microsoft SpreadsheetML structure](https://learn.microsoft.com/en-us/office/open-xml/spreadsheet/structure-of-a-spreadsheetml-document).

Original lists, downloads and deletion filter by the session ledger. Downloads verify size/digest and force attachment delivery. Existing evidence/attachment foreign keys reject deletion while referenced, including concurrent link/delete races. Unreferenced deletion cascades contents; failures roll back. Lists show at most 100 recent originals; counts represent evidence and attachment relationships.

`service/config.go` provides a private configuration boundary for both deployments. Private configuration may include the optional `mail_access` connection (see below); the Module Hook now projects the managed database, verified IAM and private Mail Resource into a runtime-only JSON file. Code and pages do not establish real IAM logout, directory revocation or standalone deployment acceptance.

Run `go test -race ./modules/bookkeeping/...` and `go vet ./modules/bookkeeping/...`. Models and synthetic TLS Provider tests run locally; PostgreSQL tests in `store_test.go` and `originals_test.go` require explicit test configuration and otherwise skip. `service/live_test.go` additionally starts the actual candidate with real Dex password identities, verified TLS and real PostgreSQL. It checks login, ownership, access denial, rejected-write rollback and logout; a private live configuration is required, otherwise it skips. The M2 Linux/amd64 run on 2026-11-01 passed 20 tests with no failures/skips; browser UI and ANAS Provider combinations were not exercised. Requirement results, source digests, evidence locations and blockers belong to the [plan](../dev-docs/plans/bookkeeping.md).


## Mail configuration and identity binding (2026-11-02 candidate)

Private JSON accepts `mail_access: {base_url, identity_domain, application_id, application_secret}`, corresponding to Core's `ANAS_MAIL_ACCESS_RESOURCE__BOOKKEEPING__<RESOURCE>__*` projection. Secrets remain server-side. This requires `anas=true` and a verified directory anchor; standalone OIDC subjects are not automatically treated as ANAS users.

Authenticated `/settings/mail` verifies discovery version, Provider identity domain and fixed HTTPS configuration URL. A same-origin CSRF form creates a one-use link for the current session owner. After the user saves their mailbox, filters and history in Mail, the callback verifies its original session and five-minute state, then reads back and checks subscription Provider/application/domain/owner before persisting a ledger binding. PostgreSQL migration v3 adds pending flows and bindings. State is hashed; logout deletes pending flows; account switching, expiry and concurrent replay cannot bind another ledger.

Configuration status and redirects are available. Signed reception, full MIME preservation and pagination recovery follow the candidate rules below. Acknowledgment requires a committed event and retrieval obligation; parsing mail into business transactions remains pending. The developing Module manifest/Hook/Compose packaging uses the same private configuration reader and fixes `/api/mail/webhook` and `/settings/mail` as declaration paths and declares body/MIME/attachment/pagination requirements. Actual user scope is chosen in Mail.

## Runtime topology

<!-- generated:compose-topology:start -->
| Service | Image/build | Networks | Volumes |
| --- | --- | --- | --- |
| `anas_bookkeeping` | `${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/anas-bookkeeping:0.1.0-r1` | `proxy, database` | 2 |
<!-- generated:compose-topology:end -->

The `validate` Hook checks declared configuration without requiring upstream calculated directory roles or uncreated Resources; `calculate` still requires the actual directory role. The Hook never returns database or Mail secrets in its environment patch. `render_env` and `runtime_restore` require the complete private Resource projection and produce identical configuration for unchanged bindings. Login uses the public OIDC client with PKCE, a fixed anchor claim, a fixed callback and registered back-channel logout. Startup validates the generated JSON using the same strict reader as standalone execution. The service image uses the repository Go toolchain and existing dependencies. The `/health` probe uses loopback with the public Host and checks the existing HTTP process/database; a redirect, stopped process or failed database returns failure. No IAM discovery or mail request is performed by the probe.

The application catalog currently uses ANAS's generated placeholder icon. Signed delivery, MIME ingestion and persistent recovery are implemented as a candidate; the paired plan records actual acceptance. Directory event consumption remains pending. The Resource declaration specifies body, pagination, MIME and attachment interfaces.

## Configuration contract

| Path | Type | Constraints | Default | Default source | Environment | Input required | Must resolve | Sensitive | Editability | Effect | Purpose |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `bookkeeping.db_type` | enum (`postgres`) | — | `postgres` | `static` | `BOOKKEEPING_DB_TYPE` | no | no | no | yes | `container_recreate` | Managed PostgreSQL Provider. |
| `bookkeeping.domain_prefix` | string | `length: 1..63`; `pattern: ^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$` | `bookkeeping` | `static` | `BOOKKEEPING_DOMAIN_PREFIX` | no | no | no | yes | `container_recreate` | Public HTTPS hostname prefix. |
| `bookkeeping.iam_protocol` | enum (`oidc`) | — | `oidc` | `static` | `BOOKKEEPING_IAM_PROTOCOL` | no | no | no | yes | `container_recreate` | OIDC authentication Capability. |
| `bookkeeping.mail_interface` | enum (`webhook`) | — | `webhook` | `static` | `BOOKKEEPING_MAIL_INTERFACE` | no | no | no | yes | `container_recreate` | Webhook interface for the Mail subscription Contract. |
| `bookkeeping.max_original_bytes` | int | `1..1073740800` | `20971520` | `static` | `BOOKKEEPING_MAX_ORIGINAL_BYTES` | no | no | no | yes | `container_recreate` | Maximum size of a newly uploaded original in bytes. |

Browser forms use `Referrer-Policy: same-origin`: this preserves the Origin required by the existing same-origin and CSRF checks, while omitting cross-origin referrers. `no-referrer` serializes the Origin of ordinary form POST navigation as null, so it is incompatible with those checks. See the [Fetch Origin-header algorithm](https://fetch.spec.whatwg.org/#append-a-request-origin-header). The native configuration browser test submits the actual form rather than injecting a synthetic Origin.

`form-action` permits the application itself and the HTTPS origins of its private IAM/Mail bindings, allowing the fixed configuration/login/logout redirects. It never grants arbitrary destinations, script sources or connect sources. Endpoints with credentials, query parameters or CSP delimiter characters cannot expand this policy. Native Chrome acceptance covers the cross-application form redirect.


### Signed mail and recovery candidate (2026-11-03)

`POST /api/mail/webhook` verifies Ed25519 signature, target, lifetime, current Provider authorization and an existing trusted local user mapping. Browser cookies, Origin and Basic credentials are rejected. 202 follows a durable `(provider_id,event_id)` pending receipt; it never means the original has been saved. Unknown mappings do not create users or write another user's ledger.

The worker polls pages and pending work every five seconds. Each page cursor commits atomically with all its pending receipts. After current authorization, full MIME is saved once per `(ledger_id,provider_id,message_id)`, including overlapping subscriptions. A fetch attempt has a two-minute lease/deadline and never commits partial bytes. Authoritative denial becomes blocked; transient failures back off and stop automatic retries after seven days while retaining manual recovery. Business copies remain independent of Provider snapshot expiry.

The existing configurable `max_original_bytes` / `BOOKKEEPING_MAX_ORIGINAL_BYTES` policy still limits this consumer's originals (20 MiB by default). It is separate from Mail's lack of a new fixed retrieval cap. Overflow remains visible as `original_size_limit`; raise the consumer configuration and retry rather than accepting truncated content. `/settings/mail` displays scan, pending, saved and failure states. Saved MIME downloads under the user's own session at `/api/mail/received/{provider}/{message}/raw` verify stored size/hash before streaming. Saving material does not automatically create a bill; business parsing and directory event consumption retain their own outstanding scope.

The consumer mounts only the public TLS trust bundle file, not the certificate directory, so matching the runtime UID to private configuration ownership never exposes CA or service private keys.
