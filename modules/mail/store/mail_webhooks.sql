-- Webhook configuration is separate from the historical mailbox.read grants.
CREATE TABLE mail.webhook_provider (
 singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
 id uuid NOT NULL UNIQUE DEFAULT gen_random_uuid()
);
INSERT INTO mail.webhook_provider(singleton) VALUES(true);
CREATE TABLE mail.webhook_application (
 id uuid PRIMARY KEY,
 instance_key text NOT NULL UNIQUE,
 declaration jsonb NOT NULL,
 secret_hash bytea NOT NULL CHECK(octet_length(secret_hash)=32),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 revoked_at timestamptz
);
CREATE TABLE mail.webhook_link (
 request_hash bytea PRIMARY KEY CHECK(octet_length(request_hash)=32),
 application_id uuid NOT NULL REFERENCES mail.webhook_application(id),
 identity_domain text NOT NULL,
 owner_anchor text NOT NULL,
 state text NOT NULL,
 expires_at timestamptz NOT NULL
);
CREATE INDEX webhook_link_expiry ON mail.webhook_link(expires_at);
CREATE TABLE mail.webhook_binding (
 application_id uuid NOT NULL REFERENCES mail.webhook_application(id),
 identity_domain text NOT NULL,
 owner_anchor text NOT NULL REFERENCES mail.person(anchor),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 revoked_at timestamptz,
 PRIMARY KEY(application_id,identity_domain,owner_anchor)
);
CREATE TABLE mail.webhook_subscription (
 id uuid PRIMARY KEY,
 application_id uuid NOT NULL,
 identity_domain text NOT NULL,
 owner_anchor text NOT NULL,
 mailbox_id uuid NOT NULL REFERENCES mail.mailbox(id),
 configuration jsonb NOT NULL,
 version bigint NOT NULL DEFAULT 1 CHECK(version>0),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 revoked_at timestamptz,
 FOREIGN KEY(application_id,identity_domain,owner_anchor) REFERENCES mail.webhook_binding(application_id,identity_domain,owner_anchor)
);
CREATE UNIQUE INDEX webhook_subscription_active ON mail.webhook_subscription(application_id,owner_anchor,mailbox_id) WHERE revoked_at IS NULL;
-- Revocation is a tombstone. Re-enabling a person, mailbox or app cannot undo it.
CREATE FUNCTION mail.webhook_revoke_person() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.directory_state<>'enabled' THEN
  UPDATE mail.webhook_binding SET revoked_at=clock_timestamp() WHERE owner_anchor=NEW.anchor AND revoked_at IS NULL;
  UPDATE mail.webhook_subscription SET revoked_at=clock_timestamp(),version=version+1,updated_at=clock_timestamp() WHERE owner_anchor=NEW.anchor AND revoked_at IS NULL;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER webhook_person_revocation AFTER UPDATE OF directory_state ON mail.person FOR EACH ROW EXECUTE FUNCTION mail.webhook_revoke_person();
CREATE FUNCTION mail.webhook_revoke_mailbox() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.state IN ('disabled','retained') OR NEW.owner_anchor IS DISTINCT FROM OLD.owner_anchor THEN
  UPDATE mail.webhook_subscription SET revoked_at=clock_timestamp(),version=version+1,updated_at=clock_timestamp() WHERE mailbox_id=NEW.id AND revoked_at IS NULL;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER webhook_mailbox_revocation AFTER UPDATE OF state,owner_anchor ON mail.mailbox FOR EACH ROW EXECUTE FUNCTION mail.webhook_revoke_mailbox();
CREATE FUNCTION mail.webhook_revoke_application() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.revoked_at IS NOT NULL THEN
  DELETE FROM mail.webhook_link WHERE application_id=NEW.id;
  UPDATE mail.webhook_binding SET revoked_at=clock_timestamp() WHERE application_id=NEW.id AND revoked_at IS NULL;
  UPDATE mail.webhook_subscription SET revoked_at=clock_timestamp(),version=version+1,updated_at=clock_timestamp() WHERE application_id=NEW.id AND revoked_at IS NULL;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER webhook_application_revocation AFTER UPDATE OF revoked_at ON mail.webhook_application FOR EACH ROW EXECUTE FUNCTION mail.webhook_revoke_application();
