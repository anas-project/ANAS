ALTER TABLE mail.webhook_application ADD COLUMN signing_seed bytea NOT NULL
 DEFAULT (uuid_send(gen_random_uuid()) || uuid_send(gen_random_uuid())) CHECK(octet_length(signing_seed)=32);
ALTER TABLE mail.webhook_application ADD COLUMN previous_signing_seed bytea;
ALTER TABLE mail.webhook_application ADD COLUMN previous_signing_until timestamptz;
ALTER TABLE mail.webhook_subscription ADD COLUMN source_boundary jsonb;
ALTER TABLE mail.webhook_subscription ADD COLUMN scan_status text NOT NULL DEFAULT 'needs_boundary';
ALTER TABLE mail.webhook_subscription ADD COLUMN scan_error text NOT NULL DEFAULT '';
ALTER TABLE mail.webhook_subscription ADD COLUMN committed_sequence bigint NOT NULL DEFAULT 0;
ALTER TABLE mail.webhook_subscription ADD COLUMN cleanup_state text NOT NULL DEFAULT 'complete';
CREATE FUNCTION mail.access_mark_cleanup() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.revoked_at IS DISTINCT FROM OLD.revoked_at OR NEW.version<>OLD.version THEN NEW.cleanup_state='pending'; END IF;
 RETURN NEW;
END;
$$;
CREATE TRIGGER access_mark_cleanup BEFORE UPDATE OF revoked_at,version ON mail.webhook_subscription FOR EACH ROW EXECUTE FUNCTION mail.access_mark_cleanup();
CREATE TABLE mail.access_message (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 mailbox_id uuid NOT NULL REFERENCES mail.mailbox(id),
 backend_guid text NOT NULL,
 received_at timestamptz NOT NULL,
 first_observed timestamptz NOT NULL DEFAULT clock_timestamp(),
 facts jsonb NOT NULL,
 UNIQUE(mailbox_id,backend_guid)
);
CREATE TABLE mail.access_event (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 subscription_id uuid NOT NULL REFERENCES mail.webhook_subscription(id),
 message_id uuid NOT NULL REFERENCES mail.access_message(id),
 sequence bigint NOT NULL CHECK(sequence>0),
 consent jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 retry_started_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 attempts integer NOT NULL DEFAULT 0,
 next_attempt_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 lease_until timestamptz,
 acknowledged_at timestamptz,
 last_error text NOT NULL DEFAULT '',
 stopped_at timestamptz,
 UNIQUE(subscription_id,message_id),
 UNIQUE(subscription_id,sequence)
);
CREATE INDEX access_event_due ON mail.access_event(next_attempt_at) WHERE acknowledged_at IS NULL AND stopped_at IS NULL;
CREATE TABLE mail.access_snapshot (
 application_id uuid NOT NULL REFERENCES mail.webhook_application(id),
 message_id uuid NOT NULL REFERENCES mail.access_message(id),
 content_oid oid,
 size_bytes bigint NOT NULL CHECK(size_bytes>=0),
 sha256 text NOT NULL,
 expires_at timestamptz NOT NULL,
 PRIMARY KEY(application_id,message_id)
);
CREATE TABLE mail.access_scan (
	subscription_id uuid NOT NULL REFERENCES mail.webhook_subscription(id),
 mailbox_id uuid NOT NULL REFERENCES mail.mailbox(id),
 folder_guid text NOT NULL,
 uidvalidity bigint NOT NULL,
 last_uid bigint NOT NULL DEFAULT 0,
 last_complete_at timestamptz,
	 sweeping boolean NOT NULL DEFAULT true,
 PRIMARY KEY(subscription_id,folder_guid)
);
CREATE TABLE mail.access_scan_gap (
 subscription_id uuid NOT NULL REFERENCES mail.webhook_subscription(id),
 message_id uuid NOT NULL REFERENCES mail.access_message(id),
 code text NOT NULL,
 PRIMARY KEY(subscription_id,message_id)
);
