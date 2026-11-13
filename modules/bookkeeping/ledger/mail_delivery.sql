CREATE TABLE bk_mail_inbox (
 provider_id text NOT NULL,
 event_id text NOT NULL,
 application_id text NOT NULL,
 identity_domain text NOT NULL,
 owner_anchor text NOT NULL,
 ledger_id text NOT NULL REFERENCES bk_ledger(id),
 subscription_id text NOT NULL,
 message_id text NOT NULL,
 authorization_version bigint NOT NULL,
 sequence bigint NOT NULL,
 payload jsonb NOT NULL,
 status text NOT NULL DEFAULT 'pending',
 attempts integer NOT NULL DEFAULT 0,
 next_attempt_at timestamptz NOT NULL DEFAULT now(),
 lease_until timestamptz,
 last_error text NOT NULL DEFAULT '',
 received_at timestamptz NOT NULL DEFAULT now(),
 retry_started_at timestamptz NOT NULL DEFAULT now(),
 saved_at timestamptz,
 PRIMARY KEY(provider_id,event_id)
);
CREATE INDEX bk_mail_inbox_due ON bk_mail_inbox(next_attempt_at) WHERE saved_at IS NULL;
CREATE TABLE bk_mail_source (
 ledger_id text NOT NULL REFERENCES bk_ledger(id),
 provider_id text NOT NULL,
 message_id text NOT NULL,
 material_id text NOT NULL,
 content_oid oid NOT NULL,
 size_bytes bigint NOT NULL,
 sha256 text NOT NULL,
 saved_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(ledger_id,provider_id,message_id),
 FOREIGN KEY(ledger_id,material_id) REFERENCES bk_material(ledger_id,id)
);
CREATE TABLE bk_mail_progress (
 provider_id text NOT NULL,
 application_id text NOT NULL,
 subscription_id text NOT NULL,
 ledger_id text NOT NULL REFERENCES bk_ledger(id),
 owner_anchor text NOT NULL,
 authorization_version bigint NOT NULL,
 cursor text NOT NULL DEFAULT '',
 through_sequence bigint NOT NULL DEFAULT 0,
 PRIMARY KEY(provider_id,application_id,subscription_id)
);
