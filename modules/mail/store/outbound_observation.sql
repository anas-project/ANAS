-- Bounded diagnostic observations; these tables never authorize or retry mail.
-- Root registers this new schema only after ingress observation migration31.
CREATE TABLE mail.outbound_observer_state (
 singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
 source_id uuid,
 segment_id uuid,
 source_started_at timestamptz,
 source_started_key text NOT NULL DEFAULT '' CHECK (octet_length(source_started_key)<=40),
 cursor text NOT NULL DEFAULT '' CHECK (octet_length(cursor)<=2048),
 version bigint NOT NULL DEFAULT 0 CHECK (version>=0),
 lease_token uuid,
 lease_until timestamptz,
 last_attempt timestamptz,
 last_success timestamptz,
 last_error text NOT NULL DEFAULT '' CHECK (last_error IN ('','native-read-unavailable','native-response-invalid','observation-conflict','observation-store-unavailable','unknown-error')),
 last_read_started_at timestamptz,
 last_checked_at timestamptz,
 caught_up_through timestamptz,
 has_more boolean NOT NULL DEFAULT false,
 gap_reason text NOT NULL DEFAULT '' CHECK (gap_reason IN ('','observer-started','observer-restarted','observer-source-changed','native-log-replaced','native-log-truncated','native-log-rewritten','cursor-segment-unavailable','native-layout-unsupported','multiple-gaps','retained-history-limit')),
 retention_limited boolean NOT NULL DEFAULT false,
 CHECK ((lease_token IS NULL)=(lease_until IS NULL)),
 CHECK ((source_id IS NULL)=(segment_id IS NULL)),
 CHECK ((source_id IS NULL)=(source_started_at IS NULL)),
 CHECK ((source_id IS NULL)=(source_started_key='')),
 CHECK ((source_id IS NULL)=(cursor='')),
 CHECK (source_id IS NULL OR last_success IS NOT NULL)
);
INSERT INTO mail.outbound_observer_state(singleton) VALUES(true);

CREATE TABLE mail.outbound_observation (
 source_id uuid NOT NULL,
 segment_id uuid NOT NULL,
 byte_offset bigint NOT NULL CHECK (byte_offset>=0),
 native_at timestamptz NOT NULL,
 observed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 kind text NOT NULL CHECK (kind IN ('upstream-accepted','temporary-failure','permanent-failure','unknown-outcome')),
 category text NOT NULL CHECK (category IN ('upstream-accepted','temporary-rejection','permanent-rejection','connection-failed','rate-limit-reported','account-quota-exhausted-reported','native-result-inconsistent')),
 smtp_code integer CHECK (smtp_code BETWEEN 200 AND 599 AND smtp_code/100 IN (2,4,5)),
 enhanced_status text CHECK (enhanced_status ~ '^[245]\.[0-9]{1,3}\.[0-9]{1,3}$'),
 classification_source text NOT NULL CHECK (classification_source IN ('native-result','upstream-reported','unknown')),
 semantic_version integer NOT NULL DEFAULT 1 CHECK (semantic_version=1),
 -- Exact safe semantic payload preserves sub-microsecond timestamps for conflict
 -- checks; native_at is the PostgreSQL-precision query index. It contains no raw line.
 payload jsonb NOT NULL CHECK (jsonb_typeof(payload)='object'),
 PRIMARY KEY(source_id,segment_id,byte_offset)
);
CREATE INDEX outbound_observation_window ON mail.outbound_observation(source_id,native_at);
CREATE INDEX outbound_observation_retention ON mail.outbound_observation(native_at,observed_at);
