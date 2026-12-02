-- New native delivery facts, separate from smtp_submission rate accounting.
-- No existing authorization row is backfilled as acceptance or delivery.
CREATE TABLE mail.outbound_delivery_state (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 source_id uuid,
 source_started_at timestamptz,
 source_started_key text NOT NULL DEFAULT '',
 cursor text NOT NULL DEFAULT '' CHECK(octet_length(cursor)<=128),
 version bigint NOT NULL DEFAULT 0 CHECK(version>=0),
 lease_token uuid,
 lease_until timestamptz,
 last_attempt timestamptz,
 last_success timestamptz,
 last_error text NOT NULL DEFAULT '',
 coverage text NOT NULL DEFAULT 'unknown' CHECK(coverage IN ('unknown','continuous','gap')),
 gap_reason text NOT NULL DEFAULT '',
 has_more boolean NOT NULL DEFAULT false,
 CHECK((lease_token IS NULL)=(lease_until IS NULL)),
 CHECK((source_id IS NULL)=(cursor='')),
 CHECK((source_id IS NULL)=(source_started_at IS NULL)),
 CHECK((source_id IS NULL)=(source_started_key=''))
);
INSERT INTO mail.outbound_delivery_state(singleton) VALUES(true);

CREATE TABLE mail.outbound_delivery_message (
 id uuid PRIMARY KEY,
 request_id text NOT NULL UNIQUE CHECK(request_id ~ '^[a-f0-9]{32}$'),
 -- Immutable original authorization, not a later address/owner lookup.
 owner_anchor uuid NOT NULL,
 mailbox_id uuid NOT NULL,
 session_id uuid NOT NULL,
 authorization_epoch bigint NOT NULL CHECK(authorization_epoch>0),
 credential_id uuid NOT NULL,
 smtp_login text NOT NULL CHECK(smtp_login ~ '^sub_[a-f0-9]{32}$'),
 queue_id text NOT NULL CHECK(queue_id ~ '^[A-Za-z0-9]{5,64}$'),
 envelope text NOT NULL,
 visible_from text NOT NULL,
 authorized_at timestamptz NOT NULL,
 source_id uuid NOT NULL,
 occurrence_id uuid,
 binding_state text NOT NULL CHECK(binding_state IN ('bound','unknown')),
 binding jsonb NOT NULL CHECK(jsonb_typeof(binding)='object'),
 recipients jsonb NOT NULL CHECK(jsonb_typeof(recipients)='array' AND jsonb_array_length(recipients) BETWEEN 1 AND 1000),
 native_accepted_at timestamptz,
 native_removed_at timestamptz,
 bounce_created_at timestamptz,
 coverage text NOT NULL CHECK(coverage IN ('unknown','continuous','gap')),
 reason text NOT NULL,
 last_sequence bigint NOT NULL DEFAULT 0 CHECK(last_sequence>=0),
 CHECK((occurrence_id IS NULL)=(binding_state='unknown'))
);
CREATE UNIQUE INDEX outbound_delivery_occurrence ON mail.outbound_delivery_message(source_id,occurrence_id) WHERE occurrence_id IS NOT NULL;
CREATE INDEX outbound_delivery_owner_box ON mail.outbound_delivery_message(owner_anchor,mailbox_id,authorized_at DESC,id DESC);
CREATE INDEX outbound_delivery_credential ON mail.outbound_delivery_message(credential_id);

CREATE TABLE mail.outbound_delivery_recipient (
 message_id uuid NOT NULL REFERENCES mail.outbound_delivery_message(id) ON DELETE CASCADE,
 ordinal integer NOT NULL CHECK(ordinal BETWEEN 0 AND 999),
 address text NOT NULL CHECK(octet_length(address) BETWEEN 3 AND 320),
 state text NOT NULL CHECK(state IN ('unknown','queued','retrying','upstream-accepted','local-server-accepted','permanent-failure')),
 reason text NOT NULL,
 smtp_code integer CHECK(smtp_code BETWEEN 200 AND 599 AND smtp_code/100 IN(2,4,5)),
 enhanced_status text CHECK(enhanced_status ~ '^[245]\.[0-9]{1,3}\.[0-9]{1,3}$'),
 classification text NOT NULL DEFAULT 'unknown' CHECK(classification IN('unknown','native-lifecycle','native-result','upstream-reported')),
 native_at timestamptz,
 last_sequence bigint NOT NULL DEFAULT 0 CHECK(last_sequence>=0),
 PRIMARY KEY(message_id,ordinal)
);

CREATE TABLE mail.outbound_delivery_event (
 source_id uuid NOT NULL,
 sequence bigint NOT NULL CHECK(sequence>0),
 occurrence_id uuid NOT NULL,
 native_at timestamptz NOT NULL,
 observed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 kind text NOT NULL,
 payload jsonb NOT NULL CHECK(jsonb_typeof(payload)='object'),
 PRIMARY KEY(source_id,sequence)
);
CREATE INDEX outbound_delivery_event_occurrence ON mail.outbound_delivery_event(source_id,occurrence_id,sequence);
