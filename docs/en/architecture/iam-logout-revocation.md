# IAM logout and revocation contract

> Status (2026-12-05): **normative**. Implemented by LLNG; the remaining consumers are being adapted. On 2026-12-06 the user decided to delete the Casdoor and Authelia modules.
> The [Chinese original](/architecture/iam-logout-revocation) is the source text.

This page fixes the format of "logout" and "revocation" notices between an IAM provider and an OIDC consumer
module, and the obligations of both sides. It was originally distilled from the now-deleted Casdoor module design. **Every
existing and future IAM provider (including LLNG) and every application module must follow it.** Acceptance
criteria stay in the bidirectional-logout and IAM-provider requirement documents under `dev-docs/requirements/`;
this page is their technical contract. Fix the documents first if the two disagree.

"Must", "must not" and "should" are normative.

## 1. Two kinds of notice

| Kind | Sent when | Scope | What the consumer revokes |
| --- | --- | --- | --- |
| **Ordinary logout** | The user logs out of the IAM; the IAM tells the other apps in the same SSO session after an app-initiated logout; an administrator ends one session | The one authorization behind a `sid` | Only the app session of that `sid`; API keys, share links, PATs and other credentials the user created stay valid |
| **Policy revocation** | In the directory the account is disabled or deleted, removed from the app's admission groups (`APP_<app>`, `APP_all`, the admin group), or loses the administrator role | All of that user's (`sub`) access to that app | Every session and credential of the user issued or created at or before `event_timestamp`, including API keys, shares, PATs and established long-lived connections |

Both kinds use the same standard [OIDC Back-Channel Logout](https://openid.net/specs/openid-connect-backchannel-1_0.html)
receiver and are told apart by the logout token's `events`: a policy revocation also carries the
[CAEP `session-revoked`](https://openid.net/specs/openid-caep-1_0.html) event member. This is an event extension
chosen by ANAS, not a full SSF (Shared Signals Framework) deployment; there is no stream management API.

## 2. Subject identifier

- The `sub` of every ID token, UserInfo response and logout token, and the SAML NameID, must be the permanent
  directory anchor `anasIdentityAnchor`, independent of username, email, display name and the IdP's internal ID.
- Applications find the local user by `iss` + `sub`. A rename keeps `sub`; a new account with the same name gets a new `sub`.
- A consumer requesting policy revocation must declare `sub:<SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE>:1` in its
  registered `ATTRIBUTES`. Providers must refuse at render time a registration without it, or one that maps `sub`
  to another attribute.

## 3. Registration and negotiation

The existing generic IAM registration fields are reused; no new request interface is added:

| Field | Written by | Meaning |
| --- | --- | --- |
| `ANAS_IAM_CLIENT__<APP>__OIDC_LOGOUT_URI` | Consumer | HTTPS back-channel receiver URL |
| `ANAS_IAM_CLIENT__<APP>__OIDC_LOGOUT_METHODS` | Consumer | Contains `backchannel` |
| `ANAS_IAM_CLIENT__<APP>__OIDC_LOGOUT_SESSION_REQUIRED` | Consumer | `true` for ordinary logout only; must be `false` when requesting policy revocation (allows `sub`-only notices) |
| `ANAS_IAM_BINDING__<APP>__OIDC_CAEP_EVENTS` | Provider | Events the provider supports; currently only `session-revoked` |
| `ANAS_IAM_CLIENT__<APP>__OIDC_CAEP_EVENTS` | Consumer | Set to the same value only when the provider binding offers `session-revoked`; otherwise removed |

Rules:

1. A consumer may request only events the provider published. The Runner and provider hooks must refuse,
   before rendering, unknown values, non-OIDC protocols, a missing back-channel URL, or `SESSION_REQUIRED` other than `false`.
2. When the upstream application has no back-channel logout, the module must omit every `OIDC_LOGOUT_*` and
   `OIDC_CAEP_EVENTS` field and state "local logout only" in its README. An ordinary logout page must not be
   registered as a receiver.
3. Only applications that negotiated it receive policy revocations; others receive ordinary logouts only.

## 4. Logout token format

Common to both kinds: signed with RS256 (or another asymmetric algorithm the provider publishes); `iss` is the
provider issuer; `aud` is the app's client ID; `iat`, `exp` (a few minutes at most) and a unique `jti`; no
`nonce`; `events` contains `http://schemas.openid.net/event/backchannel-logout` with an empty object.

**Ordinary logout:**

```json
{
  "iss": "https://auth.example", "aud": "client-id", "iat": 1796401000, "exp": 1796401120,
  "jti": "…", "sub": "<anchor>", "sid": "<sid of that authorization>",
  "events": { "http://schemas.openid.net/event/backchannel-logout": {} }
}
```

**Policy revocation:**

```json
{
  "iss": "https://auth.example", "aud": "client-id", "iat": 1796401000, "exp": 1796401120,
  "jti": "…", "sub": "<anchor>",
  "sub_id": { "format": "iss_sub", "iss": "https://auth.example", "sub": "<anchor>" },
  "events": {
    "http://schemas.openid.net/event/backchannel-logout": {},
    "https://schemas.openid.net/secevent/caep/event-type/session-revoked": {
      "initiating_entity": "policy",
      "event_timestamp": 1796400990
    }
  }
}
```

- A policy revocation must not carry `sid`; `events` has exactly these two members; `sub_id` must match `iss` and `sub`.
- `event_timestamp` is when the provider first captured the directory change (Unix seconds). It stays the same
  across retries and must not be more than 30 seconds after `iat`.

## 5. Provider obligations

1. **Per-authorization `sid`**: each authorization code issuance gets its own `sid`, placed in the ID token and kept
   on refresh. An ordinary logout notifies only the app holding that `sid`; logging out of one app must not revoke
   other apps' independent authorizations in the same browser session.
2. **Follow the directory**: consume the [directory event journal](/architecture/directory-event-journal) and detect
   every case in section 1. Waiting for the user's next login is not enough; disable, delete and admission-group
   removal must all trigger.
3. **Persist before delivering**: on revocation, first write "user anchor, target apps, `event_timestamp`, `sid`s to
   notify" atomically to a durable queue (fsync), then revoke the provider's own sessions and tokens, then deliver.
   After a restart, continue from the queue.
4. **Retry**: on a non-2xx answer or connection failure, retry with back-off until it succeeds. Each retry signs a
   new logout token (new `jti`, `iat`, `exp`) with the same `event_timestamp`. One failing app must not block other
   apps or the directory cursor.
5. **Notify without active tokens**: when the user has already left the IAM or holds no active token, still deliver
   policy revocations by anchor to every negotiated app, because the app's own sessions and credentials may live on.
   Exception: a provider that keeps no copy of the user directory (such as LLNG) may limit "every negotiated app" to
   users who have authorized any app through that provider. Such a provider must register a user as a recipient for
   every negotiated app the first time the user authorizes any app through it. Users whose app credentials came only
   from an earlier IAM and who never authorized through this provider are not covered.
6. **Re-check admission**: at code exchange and refresh, re-check the user's state and the app's admission groups;
   refuse revoked requests.
7. **Readmission**: new authorizations after readmission are not affected by an old event; a new revocation gets a
   new `event_timestamp`.
8. **Observability**: expose queue length, oldest pending time and last error as health status; never log whole tokens.

## 6. Consumer obligations

1. **Receiver**: accept HTTPS `POST` with an `application/x-www-form-urlencoded` `logout_token`; no dependency on
   cookies, CSRF or a browser; limit the body size.
2. **Validation**: verify the signature with the discovery JWKS; check `iss`, `aud` (`azp` when `aud` has several
   values), the `iat` window, `exp`, `jti` replay and the `events` structure; reject tokens with `nonce` or not
   matching section 4. Rejections answer 4xx and change no session.
3. **Ordinary logout**: end only the app session of that `sid` (including connections derived from it); keep
   independent credentials.
4. **Policy revocation**: revoke every session and credential of that `sub` issued or created at or before
   `event_timestamp`. Keep anything created later, so retries never hit logins made after readmission.
5. **Persist before answering**: answer 200 only after the revocation is durable across restarts; answer 503 when
   local storage fails so the provider retries. Repeated delivery must be idempotent.
6. **Do not widen the scope**: the same user's sessions in other apps and other users' sessions are untouched;
   failed validation or an ordinary logout never revokes independent credentials.
7. **Registration and documentation**: register the section 3 fields only when the receiver really works, and
   document which credentials are revoked, which are not, and the acceptance record.

## 7. Reference implementations

- Provider: the LLNG module — the authorization-code session `sid` patch `modules/llng/llng/patches/0001-oidc-authorization-sid.patch`,
  the OIDC revocation extension `AnasOIDC.pm`, the directory event watcher `DirectoryWatch.pm`, revocation delivery
  `DirectoryRevoke.pm`, and per-application recipient calculation `PolicyRecipients.pm` (all under `modules/llng/llng/`);
  see the [LLNG technical documentation](/en/reference/modules/llng/technical).
- Consumer receivers: the oauth2_proxy gateway (`modules/oauth2_proxy/oauth2_proxy/logout.go`), MeshCentral
  (`modules/meshcentral/meshcentral/oidc-session.js`), and the Immich and Gopeed modules.
- Any other provider must implement this contract and must not substitute provider-private fields or formats.

## 8. Relation to standards

Ordinary logout is plain OIDC Back-Channel Logout. Policy revocation adds a standard CAEP event member to the same
logout token, because the standard protocol cannot express "directory revocation" versus "user logout",
per-application revocation, or the original event time. LLNG and the applications ANAS integrates have
no SSF implementation; moving to full SSF would need more patches and is not adopted.
