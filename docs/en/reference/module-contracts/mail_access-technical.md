> This page is generated from the Contract technical documentation. Do not edit it directly.

# Mail Access technical guide

## Installation

Core keeps a stable application UUID and `mwa_` credential per `(consumer, resource_id)` in Secret Store. Retries reuse it. Mail stores only its hash and never returns the supplied secret. Resource state holds an `application_credential_secret` reference. Only the owning consumer receives `ANAS_MAIL_ACCESS_RESOURCE__<CONSUMER>__<RESOURCE>__{INTERFACE,BASE_URL,IDENTITY_DOMAIN,APPLICATION_ID,APPLICATION_SECRET}`.

The declaration fixes callback paths, display name, event version `anas.mail.event/v1`, supported/required modes and interfaces, and history support. The consumer Hook publishes its HTTPS `<MODULE>_URL` origin. Core combines this origin with fixed paths. Mail's private directory BaseDN supplies the identity domain; browser values, email addresses and arbitrary OIDC issuers cannot define it.

`ensure/inspect/revoke` run a private one-shot Compose Provider job. Core supplies `ANAS_MAIL_ACCESS_REQUEST` through the job environment. Output contains registration metadata only. Ensure creates no user binding or subscription. Retries must match the original identity, declaration and credential; they cannot change a destination, undo rotation or revive revocation.

Removal revokes access while the previous Mail/database services are running. Failure blocks removal. Metadata and revoked subscriptions are retained for audit. Reconnection requires a fresh resource ID and user subscription; rollback does not revive old grants. Automated Core rotation is pending. A private administrative rotation must also update the consumer; an old installation credential cannot restore a previous secret.

## User configuration

The consumer verifies discovery version, identity domain and the fixed HTTPS configuration URL. Its server creates a five-minute link request from the authenticated ANAS anchor and redirects to the returned URL. Browser-provided owners, email addresses and unverified OIDC subjects are never identity evidence.

The user selects a mailbox, filters, mode, interfaces and `none/since/all` history in Mail. The declaration advertises history support; the subscription stores the actual user choice. Saving grants the subscription without a second consent dialog. On return, the consumer checks the original session and one-use state, then reads back and verifies Provider, application, domain and owner before persisting its ledger binding.

Delivery/content capabilities remain false. Configuration is not delivery. Consumers must not acknowledge events they have not durably processed. Future event handling must deduplicate stable message IDs. Full body payloads carry attachment metadata; attachment bytes and raw MIME use scoped revocable URLs. Delivery, pagination, historical recovery and real deployment acceptance remain in the topic plan.
