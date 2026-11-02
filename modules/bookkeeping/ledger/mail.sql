CREATE TABLE bk_mail_flow (
 state_hash text PRIMARY KEY,
 session_hash text NOT NULL REFERENCES bk_session(token_hash) ON DELETE CASCADE,
 provider_id text NOT NULL,
 application_id text NOT NULL,
 identity_domain text NOT NULL,
 expires_at timestamptz NOT NULL
);
CREATE TABLE bk_mail_binding (
 provider_id text NOT NULL,
 application_id text NOT NULL,
 identity_domain text NOT NULL,
 owner_anchor text NOT NULL,
 ledger_id text NOT NULL REFERENCES bk_ledger(id),
 PRIMARY KEY(provider_id,application_id,identity_domain,owner_anchor)
);
