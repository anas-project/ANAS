# ANAS Mail

<!-- generated:module-facts:start -->
| Item | Value |
| --- | --- |
| Module | `mail` |
| Version / revision | `0.1.0-r1` |
| Status | `developing` |
| Category | `app` |
| Runtime | `compose` |
<!-- generated:module-facts:end -->

Current candidates include Go mail management, the fixed DMS control process and the Roundcube plugin. Manifest/Compose wiring declares generic OIDC, read-only Samba access, independent database resources and private managed runtime bindings. **The finance candidate is deployed through HTTPS port 10000, with a real account entering Roundcube without a second login. Phase-one acceptance remains incomplete; cloud ingress and production outbound delivery are not enabled.** The [root plan](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/mail-integration.md) records scope, baselines and blockers; prototypes and isolated subsets do not establish complete acceptance.

## Dependencies and enablement prerequisites

Reuse existing PostgreSQL, IAM OIDC, Samba AD, Traefik and the user portal. No new database or authentication service is introduced. Go uses primary_database and Roundcube uses webmail, with separate databases and non-superuser credentials, both retained on removal. Go uses the AD reader for identity lookup and a separate restricted writer for address management. The portal checks address conflicts during account creation.

Before enablement, ANAS must verify the complete stopped backup and stop external directory writers, then explicitly prepare Samba mail resources and roles. samba_dc.mail_management_policy must specify managed domains, protected addresses, mailbox and alias counts, capacity and sending rate. mail_initial_source_domain identifies the converged old domain and mail_initial_snapshot_id identifies the verified initial snapshot. Completion pins the original baseline and role SIDs; normal restarts never reimport it or adopt replacement accounts. Unmapped legacy SMTP values stop import rather than infer mailbox ownership.

```yaml
modules:
  mail:
    enabled: true
    config:
      domain_prefix: mail
      webmail_domain_prefix: webmail
      iam_protocol: oidc
      db_type: postgres
```

This is a candidate configuration awaiting acceptance. Saving it does not make mail ready. Cloud ingress, Resend/compatible SMTP, Tutorial and consistent recovery still require the root plan’s actual checks before business enablement.

## Personnel, mailboxes and administration

Personnel log in with the IAM-verified anasIdentityAnchor and fresh AD application/all/administrator-group admission. Role anchors are pinned once; renamed groups retain identity and replacements at an old DN inherit nothing. Mailboxes, protocol logins, storage and Roundcube users have independent stable identities rather than public addresses.

Users can open their own additional boxes and manage personal aliases in Mail; authorized administrators may act for others. Go displays only the current owner’s boxes, addresses and confirmed status, with a POST handoff to that Roundcube box. Its default and alias identities exclude other boxes. One-use codes never enter URLs; Go rotates short protocol grants and rechecks new authentication/submissions. Disabling or withdrawal closes access/sending while retaining receiving and history.

Mail-suffix migration preserves the box and old address; sAMAccountName rename remains unavailable. Ordinary deletion retains address ownership. Administrator conflict transfer remains pending under R-068. The company directory exposes only main public addresses and selected contact details, supporting direct/nested and primary groups. Shared sources remain phase two interfaces.

## Administrator access

There is no local administrator or independent mailbox password. Go and the portal use current IAM/AD admission. IAM outages never enable static-password fallback; existing mail logins can still exit locally. Mail checks recent authentication, target authorization and durable audit for address administration. Recovery uses ANAS stopped restoration and the existing IAM recovery entry, never manual mail-database edits or personnel-password distribution.

## All configuration parameters

| Path | Type | Constraints | Default | Default source | Environment | Input required | Must resolve | Sensitive | Editability | Effect | Purpose |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `mail.access_limits` | string | — | `{}` | `static` | `MAIL_ACCESS_LIMITS` | no | no | no | yes | `container_recreate` | Partial JSON overrides for pagination, body push, temporary snapshots, retries and revocation cleanup; empty object uses the confirmed defaults. |
| `mail.db_type` | enum (`postgres`) | — | `postgres` | `static` | `MAIL_DB_TYPE` | no | no | no | yes | `container_recreate` | Uses the PostgreSQL database interface. |
| `mail.domain_prefix` | string | — | `mail` | `static` | `MAIL_DOMAIN_PREFIX` | no | no | no | yes | `container_recreate` | HTTPS subdomain prefix for Go mail management |
| `mail.iam_protocol` | enum (`oidc`) | — | `oidc` | `static` | `MAIL_IAM_PROTOCOL` | no | no | no | yes | `container_recreate` | Generic OIDC binding; both supported providers still require actual acceptance |
| `mail.ingress_capacity_bytes` | int | `0..9007199254740991` | `0` | `static` | `MAIL_INGRESS_CAPACITY_BYTES` | no | no | no | yes | `container_recreate` | Explicit total cloud reservation across active/draining sources; zero allows no bound source and never purchases storage or deletes mail. |
| `mail.ingress_credentials` | string | — | `""` | `static` | `MAIL_INGRESS_CREDENTIALS` | no | no | yes | yes | `container_recreate` | Per-source reader/control/notification/routing/proxy credentials delivered only to private Go configuration. |
| `mail.ingress_sources` | string | — | `""` | `static` | `MAIL_INGRESS_SOURCES` | no | no | no | yes | `container_recreate` | Public source JSON with IDs, generation, domains, capacity, retention and optional Cloudflare rule binding; excludes credentials. |
| `mail.language` | string | — | — | `inherited` | `MAIL_LANGUAGE` | no | yes | no | yes | `container_recreate` | Eight-language default inherited from global settings and mapped to Go and Roundcube |
| `mail.native_inbound` | string | — | `""` | `static` | `MAIL_NATIVE_INBOUND` | no | no | no | yes | `container_recreate` | Native SMTP admission JSON: explicit generation, the complete smtpd service set and bounded durable queue reservations. Unset means unknown coverage; saving configuration alone does not authorize address transfer. |
| `mail.outbound_passwords` | string | — | `""` | `static` | `MAIL_OUTBOUND_PASSWORDS` | no | no | yes | yes | `container_recreate` | SMTP password JSON keyed by profile ID, delivered only to private DMS runtime configuration. |
| `mail.outbound_routing` | string | — | `""` | `static` | `MAIL_OUTBOUND_ROUTING` | no | no | no | yes | `container_recreate` | Default SMTP profile and sender-domain routing JSON; passwords are supplied separately. |
| `mail.service_api_credentials_dir` | string | — | `""` | `static` | `MAIL_SERVICE_API_CREDENTIALS_DIR` | no | no | no | yes | `container_recreate` | Dedicated anasd-issued service-token directory mounted read-only. |
| `mail.service_api_socket_dir` | string | — | `""` | `static` | `MAIL_SERVICE_API_SOCKET_DIR` | no | no | no | yes | `container_recreate` | Optional dedicated anasd mail-install socket directory, mounted read-only. |
| `mail.service_api_url` | string | — | `""` | `static` | `MAIL_SERVICE_API_URL` | no | no | no | yes | `container_recreate` | Optional direct HTTPS origin of anasd for the mail installer. |
| `mail.service_api_workspace` | string | — | `""` | `static` | `MAIL_SERVICE_API_WORKSPACE` | no | no | no | yes | `container_recreate` | Workspace ID for the restricted mail installer grant. |
| `mail.webmail_domain_prefix` | string | — | `webmail` | `static` | `MAIL_WEBMAIL_DOMAIN_PREFIX` | no | no | no | yes | `container_recreate` | Separate Roundcube HTTPS subdomain on the same site with isolated browser sessions |

### Outbound SMTP candidate configuration

`outbound_routing` contains service endpoints, TLS mode, usernames and exact SMTP envelope-sender domain overrides. `outbound_passwords` is secret JSON keyed by service ID; use the existing managed `secrets.MAIL_OUTBOUND_PASSWORDS` input. The hook delivers passwords only to the private DMS binding, excluding Go and Roundcube.

For example, routing can be `{"default":"resend","profiles":[{"id":"resend","provider":"resend","host":"smtp.resend.com","port":587,"tls":"starttls","username":"resend"}],"domains":{}}`. Supply the matching API key separately under that service ID. Compatible SMTP uses `provider: smtp`; implicit TLS uses `tls: tls`, such as eusend on port 465. Sending domains require separate provider verification; saving configuration does not establish public readiness.

Direct delivery can also be explicitly selected, for example `{"default":"direct","profiles":[{"id":"direct","provider":"direct"}],"domains":{}}`, without upstream credentials. Direct delivery prefers TLS, permits plaintext if unsupported, and does not require peer certificate verification. Check outbound port 25, stable IP, PTR, SPF, DKIM, DMARC and actual delivery before claiming public readiness. No automatic direct fallback is configured, and route changes still require resolving the old queue. The current management page saves drafts only and cannot enable them.

Finish the old queue before changing service or domain routes. Pending messages or unconfirmed queue state block a route change instead of silently resubmitting mail through another provider. During normal container recreation with saved routes, the pinned image may retain its exact initial empty directory layout only when the complete persistent queue is independently verified empty. This exception rejects unknown layouts, links and failed checks; it never deletes or resubmits mail. The isolated native TLS subset has passed; the administrator Tutorial and complete cloud acceptance remain in progress.

## Persistence, recovery and limits

Administrators can open the candidate `/setup` guide from Mail home, choose receiving and sending methods, review prerequisites and plan limits, and save a non-secret draft. Drafts contain credential references only and persist in Mail PostgreSQL across browsers; saving a draft does not deploy cloud resources, alter existing routes or enable service. When the host provides the corresponding configuration capability, installation and sending actions have separate temporary secret inputs and hand credentials to the existing ANAS Secret manager. Direct receipt with Resend or generic SMTP also lets the administrator clear the current secret inputs from the “Deploy receiving” step, without exposing cloud-receiving installation forms. Leaving the page clears temporary secrets, and browser storage does not retain their values. Actual cloud verification and final enablement remain in progress.

Read-only configuration validation checks public sending routes, source descriptions and their identifier references. It neither reads nor substitutes managed secrets, and a successful check does not prove that the credentials exist. Preparing deployment or reconstructing private runtime bindings still requires complete, correctly matched credentials. Saving configuration confirms only that it was saved; it does not establish deployment or public sending and receiving readiness.

The verification backend can retain an operation's draft revision, target, individual observations and failure reasons in Mail PostgreSQL, and check the actual runtime binding through the restricted host interface. Repeating the same operation does not automatically perform it again. Invalidated or expired operations, revoked authority and unknown outcomes cannot be revived by a later successful check. Reading verification records does not call the host, source or sending interfaces, but normal directory administrator authorization remains active, including the existing session-revocation response to an explicit denial. The backend also provides durable once-only effect intents and started markers. Explicitly authorized single-message native verification uses the separate page described below. Cloud storage, trusted mailbox assignment, local acceptance, upstream acceptance and final delivery each require their own actual evidence; the first-enable gate and complete acceptance remain unfinished. A saved record or complete host binding does not make the service ready.

Administrators can also explicitly request fixed runtime read checks for deployed policy, source access and current routes, the native mailbox projection, DNS and dependency observations. Each result retains its actual start and completion time and a safe reason. Refreshing the record retrieves the latest persisted attempt; results retained after invalidation remain historical. Reading source status is not a cloud-storage test, and reading a native projection is not message import or delivery. Parts that need real canaries remain unknown and do not enable the service.

The “Verify and enable” step can refresh receiving status to show actual source retention, local backlog and safe error categories, the latest polling attempt and successful retrieval, the polling interval, and separate next-attempt times for polling and mail tasks. Local work remains visible when the source is rate limited; missing observations remain unknown. The polling interval is not message delivery delay, and the cards do not establish public mail acceptance.

The separate “Source fault and recovery records” area reads saved observations from this NAS database on demand, with bounded pages of older records. Notification metadata errors are classified separately from native mail tasks. Records retain the source and generation, safe fault category, actual observation count and times, and a later recovery observed for the same operation; a successful check does not delete earlier records. Authentication failures, rate limits, missing items and expired copies remain distinct. A plain 404/410 cannot prove that a retention period elapsed. A specific retention-window or capacity-pressure reason requires an authenticated source decision bound to the same message and target; old records without that decision remain unknown.

The records cover observations saved in this database. They do not reconstruct events before upgrade or outside a restored database snapshot, or promise a complete account of offline events. An absent later recovery record does not imply another fresh failure, and waiting for an already known rate-limit deadline is not counted as another remote rejection. History storage failure is reported separately without hiding source/local state already observed. This candidate still requires its migration, actual-source/API/UI and recovery acceptance; it does not establish R054 or complete phase-one acceptance.

DMS content, queues/control state and Webmail temporary attachments use dedicated DATA_PATH/mail bindings. Go identities/addresses/sessions and Roundcube users/preferences use their respective PostgreSQL resources. Recovery must also include AD, IAM and required secrets. Quiescence, consistency checks and invalidation of restored credentials still need complete actual verification. `/readyz` projects current deployment evidence and returns 503 while required checks remain incomplete; starting processes does not complete phase one.

Run go test ./modules/mail/...; actual checks require explicit isolated bindings and skipped tests establish no real-host pass.

<!-- generated:localization:start -->
<!-- generated:localization:end -->

Mail Access content delivery now has a stable-ID, streaming MIME/attachment, Ed25519 delivery and persistent recovery candidate. See the technical guide for limits and exact interfaces, and the paired Mail Access plan for the actual acceptance baseline.

### Runtime checks and recorded history

Administrators can open `/setup/checks` from the last setup step. The original draft verification button keeps its existing meaning. The new page starts a persistent observation run, then offers separate runtime binding revalidation and ten read-only checks. Operations require current administrator authority, the normal Full Console `mail.verification.read` service permission, and server checks of the original session, draft revision, target and version. They do not send mail, change source or public rules, or enable Mail.

The page displays ten actual read layers: applied policy, source authentication, source status and capacity, source routes, provider rules and destinations, native projection, DNS, dependencies, current authority and notification. Each retains its own state, fixed reason and actual check time. Missing evidence stays unknown or not applicable. Runtime binding, a successful connection, SMTP acceptance and final delivery are distinct. Reading back an applied native projection does not prove raw-message storage or delivery.

An operation ID can be reopened later. Import first clears previous confirmation. The user must explicitly confirm the original server-held target identified by that operation, draft revision and run version before separately choosing Recheck, Checks or Cancel. Current form choices cannot replace the historical target; another source or mailbox requires a new run. Each action first reads the current version. A changed record is displayed and requires a new confirmation without an automatic POST. An uncertain POST retains its operation ID and is resolved by reading that original record, never by automatic resubmission. Terminal or expired runs cannot regain authority.

History displays only the latest check attempt for the run and keeps all its recorded observations together. An unknown attempt can retain ten previously committed observations; the unknown state stays visible and those historical items do not establish a current pass. Reading history renews no session, receipt, lease or run. Leaving the page or losing administrator access clears confirmation and aborts outstanding browser requests; that cannot undo an observation already started by the server. Credentials, raw errors and confirmation are not stored in browser storage. Sending checks and source activation continue through their separate pages and explicit actions.

### Send one verification message

Administrators can open `/setup/canary` from the **Send one verification message** link in `/setup`. The page reads saved settings, the current person's available sending addresses and current receiving sources. Direct receiving needs no cloud source. Preparation and sending are two separately confirmed actions:

1. Select your sending address, target source and one recipient, confirm the plan limits in the saved settings, and check the consent to send exactly one verification message.
2. Click **Prepare verification** to fix the operation identifier, saved revision and sending choices, and check the runtime binding. This step sends no mail.
3. After preparation succeeds, review the choices and click **Send one message**. The server checks current authority and runtime binding again and permits one send per operation. Successful preparation, page refresh and history reads never send on your behalf.

If the outcome is unknown, keep the operation identifier and use **Read recorded history**. This action does not recapture a runtime binding, prepare or resend mail. Inconsistent run and sending records remain unknown with sending disabled. Leaving or reopening the page does not restore sending consent from history. **Start a new verification** requires new explicit consent and authorizes another message; it is not a retry of the original send.

Leaving clears current consent, recipient and operation identifier and aborts outstanding browser requests. These values are not written to browser storage. Leaving cannot withdraw a submission already started by the server. A local 250 after DATA proves native submission acceptance only, not next-hop acceptance or final recipient delivery. The page separately links to subsequent per-recipient results for your own mailbox; public sending/receiving remain unverified and first enablement is not completed. The page implementation and controlled UI results do not establish acceptance of new artifacts, the actual native path or the complete module.

### Native outgoing result records

Administrators can use **Refresh observed results** in the outbound step to read locally persisted native SMTP result records. Refreshing this card does not send mail, check a recipient inbox, or retry a Postfix queue entry. A background collector reads one bounded page from the fixed DMS log on a one-minute schedule; Postfix retains ownership of normal delivery and retries.

The numbers count **native log result records** in the displayed time window, not unique messages or recipients. A retry can produce another record. After a log replacement, rewrite, or restore creates a gap, different log segments can also contain repeated records. Upstream acceptance proves only acceptance by the next SMTP hop, not inbox arrival. Temporary, permanent, and connection failures retain their distinct meanings; a native failure without an observed SMTP reply is not described as a verified remote rejection. Rate limits and account quota exhaustion are classified only as upstream-reported conditions. Remaining account allowance and reset time stay unknown.

The card shows the latest collection attempt and successful observation, available time window, unread records, and fresh, stale, or unknown state. Initial observation, observer restart, replaced/truncated/rewritten logs, unsupported formats, and history pruning leave explicit gaps. Counts remain unknown when the reader has not caught up, no reliable observation exists, or a partial window contains no result records. A failed read preserves earlier actual records as stale instead of replacing them with a healthy-looking zero.

Diagnostic records are limited to seven days and 100000 retained rows in total. The displayed window never starts before the current observation source was created. Reaching a retention boundary marks history as incomplete; the feature does not promise unlimited retention or complete offline observation. Only fixed categories, times, and protocol status are retained in the public projection. Raw logs, addresses, queue identifiers, credentials, and private cursors are not returned to the administrator page. This is not a trusted per-recipient acceptance ledger and does not replace its separate acceptance criteria.

### Per-recipient sending observations for your mailbox

Open **Sending results** from **Your mailboxes** for a mailbox you still own. Each native envelope recipient has a separate result: local queue acceptance, native retry pending, acceptance by the next SMTP server, acceptance by the local delivery server, permanent failure, or unknown. The page also shows observed local queue acceptance, removal, and native non-delivery notice creation times. SMTP acceptance, notice creation, and the Sent folder do not prove inbox arrival or reading.

Only submissions registered through the new observation channel appear. Older authorization/rate records are never backfilled as successful delivery. Repeated or expanded recipients without unique attribution, queue ID reuse, gaps, and observer restarts retain unknown results; proven historical facts retain their original meaning. Refresh reads persisted observations and does not deliver, retry, or resend mail. Administrator privileges do not grant access to another person's mailbox results.

### Explicit address transfer and portal account creation

Administrators can open the separate **Address transfer** page from address management and prepare the new person in the corresponding portal page. Both current administrative sessions must belong to the same real directory person. Mail administration does not grant portal account-creation permission, and the portal never gives its creation credential to Mail. Each page displays the server-held old ownership, proposed person and retained default address and requires explicit confirmation. Browser input cannot supply a passing proof or choose directory identities.

Prepare the new account in Portal, review the transfer in Mail, confirm in Portal, then return to Mail and confirm. If Portal authority expires before the Mail review, select **Continue authorization** in Portal; this is not confirmation. If Mail reports that Portal has not saved the review, read the current state and retry saving it without creating a new operation ID.

The workflow first confirms a replacement default when required, then withdraws the old address from active routing and sending authorization. The address claim moves only after actual native projection, every registered source and public-rule reads confirm that the old address is closed and the old mailbox retains a working default. The portal then performs its normal account creation once. Ordinary alias removal still retains ownership; it never releases or transfers an address automatically. The old mailbox, messages, drafts, Roundcube state and previously accepted source tasks stay with their original owner.

Each step records its own outcome. An uncertain network or database response remains unknown and requires reading the original operation before any further action. Account creation must not be blindly retried, and an initial password cannot be recovered from an unknown outcome; use normal password reset for the new account. Directory completion does not establish mail readiness, public send/receive acceptance or first activation. Transfer remains blocked when sources cannot be verified, public rules cannot be read or permissions are insufficient.

### Verify a receiving source and its public path

Administrators can open `/setup/inbound` through **Verify a receiving source** in `/setup`, then select a saved source, their own available receiving address and a verification mode. Starting fixes this consent and observes the managed runtime binding. Preparing the message, authorizing a source route, checking a destination, authorizing a public rule, sending and activating each require a separate explicit action. Buttons come only from the server's current permitted actions. A successful save or one observed layer never replaces authorization.

**One public MX attempt** sends one message only after a separate send confirmation. Public MX acceptance, receipt and processing through the source chain, and public-path proof remain distinct. Native `processed` does not mean stored in the mailbox. **Source chain using an external EML** offers a private attachment only after an explicit download; send that exact file through the intended source. This mode cannot activate the public path. The attachment contains verification material and must remain private; the page neither displays nor stores its challenge value.

An unknown outcome must not be probed by resending or recreating a rule. History displays stored facts; when the server allows it, reconciliation only reads back the original action. If the same still-open page retains its original consent and later history explicitly observes the original public send with unchanged target and expiry, the server may offer a separate activation confirmation. The original send can never be repeated. Reloading or entering an old operation identifier does not restore consent to create, send or activate.

Cancel withdraws local permission. Close actions use current administrator authority to withdraw this verification's owned routing changes while retaining borrowed existing rules. The server may offer independent closure after the original operation expires; an activated source cannot be cancelled here. Leaving clears page consent and temporary attachment URLs and stops browser waiting, without claiming that a remote operation was cancelled. This page and component tests do not replace actual public-path, source, native receipt, recovery or overall acceptance.

### Explicit source switching by address

`/setup/source-switch` separately manages a switch from an old receiving source to a target. First deploy the old source in draining mode and the target in active mode through normal configuration, then read the actual sources, enter exact addresses and confirm. This page writes no configuration or credentials and does not treat source ordering, a saved configuration or a history read as switch permission.

Until a switch is explicitly advanced, background synchronization maintains the valid receiving scope that was already open. Setting the old source to draining and the target to active does not automatically close the old entry or expand the target. Incomplete source facts or a difference between local receiving scope and confirmed public rules hold public changes. Authentication, network and storage errors still remain actual failures.

Each address shows the original request, version, step operation IDs, actors and outcomes. Target local routing, destination, target public entry, closure of the old public entry, public-path verification and closure of the old local route each require separate confirmation, in that order (the target public entry takes over the old Cloudflare rule in place, keeping its ID, before the old entry is closed, so the address never falls through to the domain catch-all rule). Only the server’s current allowed actions are offered, and the original record is read again before submission. HTTP acceptance does not establish completion of a background effect. Reading history does not continue work.

An unknown reply retains the original operation and step IDs. Only an explicit read or reconciliation of that original step is allowed; no replacement step is generated to retry it. Readback history distinguishes a historical observation from advancement of the address and never extends the original mutation permission. Mail already accepted by the old source retains its original recipient binding. There is no old-message migration or shortcut around missing public proof. Leaving clears local confirmations and stops browser waiting without claiming server-side cancellation.

Before checks are recorded, the same projection read also verifies the mailbox’s current authorization epoch: a mismatch preserves successful history, leaves the current attempt unknown and exposes no uncommitted positive result. This page and boundary wiring provide no new real PostgreSQL, public-path or deployed acceptance result; original failures and incomplete criteria remain.


### Independent checks and history runtime candidate (MAILMOD-T-122)

T122 uses the normal Full Console and `mail.verification.read` integration, current personnel authority and the real `/setup/checks` page. Its proposed sequence covers Start, two Checks, explicit reentry followed by Recheck, a stale-view guard and Cancel on one operation. History grants no new authority, and the browser cannot submit successful proof. Existing T113 component/PostgreSQL selectors and windows remain unchanged.

The T122 runner, Mac owner, browser bridge and normal closer remain disabled candidates. The earlier source layer's 18 top-level/77 subchecks and the owner's new 5 top-level/29 subchecks are incremental controlled local evidence, not a real UI, PostgreSQL, final schema39 product or complete requirement pass. The complete 12590-second proposal and separate 450-second post-release allowance await actual admission. Normal foundation builds and health checks retain their full original windows; admission uses actual remaining time after the real normal39 foundation.


### Current receiving and sending status

“Check saved configuration” distinguishes active receiving, final receipt in an independent mailbox, and completion of all required checks. The selected source needs its original complete message round trip, trusted recipient routing, native mailbox storage and explicit activation, with the current deployment, source generation, address ownership and unexpired runtime publication observation still matching. Historical verification retains its original timestamps; a status read neither resends mail nor renews consent.

An unverified external receiver does not hide an already proved active receiving path. Sending additionally requires the original verification message to be observed in full in an independent receiving mailbox under the same configuration and owner. Native SMTP or upstream acceptance cannot substitute for that observation. A selected notification without delivery proof remains unverified independently of receiving.

The notification v2 candidate signs the complete HTTPS destination used for delivery and refuses redirects. The NAS checks it against the fixed endpoint from its trusted deployment configuration. The page reports notification receipt and processing separately only when the original verification message, current source generation and target all match; expired, pending and unavailable observations have distinct explanations. Legacy v1 notices remain retrieval hints and cannot become this proof. Notification success cannot replace native mailbox storage or independent final receipt, and notification failure does not revoke proved receiving. The new durable migration and real public v2 delivery still await acceptance; an existing v1 deployment needs the corresponding artifact update and a separate observation.

`/readyz` exposes coarse `inbound_enabled`, `outbound_verified` and overall `enabled/can_enable` fields. HTTP 200 requires every overall required check and explicit activation; other states return 503. `/healthz` remains local liveness. The page, component tests and isolated candidate do not establish deployment or full acceptance. See the [technical documentation](docs/technical.en.md) for the restricted maintenance entry and actual independent receiver observation.

### Explicit verification of pure NAS direct receiving (schema43 candidate)

`native_inbound` gains the optional field `receiving_mode: "direct"`. An administrator sets it through the existing ANAS configuration, validation and publication flow. The deployment must have no cloud receiving sources and must declare its complete original native SMTP service set including `smtp/inet`. Normal publication writes the descriptor into the protected Go and DMS runtime files; Core reads that actual deployment to produce its binding. The field does not open TCP 25, change DNS or grant configuration write access. A wizard draft cannot replace this deployment declaration.

A normal direct deployment converts the verified managed DMS 16 `postscreen → smtpd/pass` service layout to `smtp/inet smtpd` before Postfix starts, preserving other native services and existing smtpd arguments. An unknown service set or configuration drift blocks installation.

An administrator who explicitly selected direct receiving can prepare one message through the existing private maintenance command boundary, send that unchanged message manually from an external network to the selected owned mailbox, and then observe its actual delivery. The command requires a current administrator session, original directory authorization, the exact draft revision and current mailbox ownership. It sends no email, accepts no success reports and does not borrow the cloud source’s automatic public canary qualification. The prepared message expires under the original deployment binding and original DNS TTL; an expired or uncertain attempt requires fresh explicit authorization.

The wizard separates deployed configuration, public SMTP receipt, TLS/certificate checks, recipient routing and unique complete mailbox delivery. Receiving becomes active only with the authenticated DMS observation of a public peer on `smtp/inet` using TLS, the original random message read back as a unique GUID and full MIME, the exact current mailbox projection, and independent current observations of configuration and process continuity. Separately, the NAS performs the original T037 system-CA and hostname checks at every current public MX address. This does not attest certificate validation by the external sender. Cloud source and cloud storage remain not applicable; independent final outbound receipt remains a separate verification.

This section describes candidate production behavior. Local tests do not establish actual public delivery, Postfix EOM TLS macro interoperability, failure recovery or schema43 PostgreSQL migration acceptance. Those facts require subsequent controlled runtime evidence.
