-- App grants have their own lifetime; ordinary Webmail logout never revokes them.
CREATE TABLE mail.api_application (
 id uuid PRIMARY KEY,
 instance_key text NOT NULL UNIQUE CHECK (length(instance_key) BETWEEN 1 AND 128),
 display_name text NOT NULL CHECK (length(display_name) BETWEEN 1 AND 100),
 redirect_uri text NOT NULL,
 secret_hash bytea NOT NULL CHECK (octet_length(secret_hash)=32),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 revoked_at timestamptz
);
CREATE TABLE mail.api_grant (
 id uuid PRIMARY KEY,
 application_id uuid NOT NULL REFERENCES mail.api_application(id),
 owner_anchor text NOT NULL REFERENCES mail.person(anchor),
 mailbox_id uuid NOT NULL REFERENCES mail.mailbox(id),
 authorization_epoch bigint NOT NULL CHECK (authorization_epoch>0),
 scope text NOT NULL CHECK (scope='mailbox.read'),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 revoked_at timestamptz
);
CREATE UNIQUE INDEX api_grant_active ON mail.api_grant(application_id,owner_anchor,mailbox_id,scope) WHERE revoked_at IS NULL;
CREATE TABLE mail.api_code (
 code_hash bytea PRIMARY KEY CHECK (octet_length(code_hash)=32),
 grant_id uuid NOT NULL REFERENCES mail.api_grant(id),
 challenge text NOT NULL CHECK (challenge ~ '^[A-Za-z0-9_-]{43}$'),
 redirect_uri text NOT NULL,
 expires_at timestamptz NOT NULL
);
CREATE TABLE mail.api_token (
 token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash)=32),
 authorization_epoch bigint NOT NULL CHECK (authorization_epoch>0),
 grant_id uuid NOT NULL REFERENCES mail.api_grant(id),
 expires_at timestamptz NOT NULL
);
CREATE INDEX api_code_expiry ON mail.api_code(expires_at);
CREATE INDEX api_token_expiry ON mail.api_token(expires_at);

-- Revocation is permanent even when an identity/mailbox is later re-enabled.
CREATE FUNCTION mail.api_revoke_person() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.directory_state<>'enabled' THEN
  UPDATE mail.api_grant SET revoked_at=COALESCE(revoked_at,clock_timestamp()) WHERE owner_anchor=NEW.anchor AND revoked_at IS NULL;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER api_person_revocation AFTER UPDATE OF directory_state ON mail.person FOR EACH ROW EXECUTE FUNCTION mail.api_revoke_person();
CREATE FUNCTION mail.api_revoke_mailbox() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.state IN ('disabled','retained') OR NEW.owner_anchor IS DISTINCT FROM OLD.owner_anchor THEN
  UPDATE mail.api_grant SET revoked_at=COALESCE(revoked_at,clock_timestamp()) WHERE mailbox_id=NEW.id AND revoked_at IS NULL;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER api_mailbox_revocation AFTER UPDATE OF state,owner_anchor ON mail.mailbox FOR EACH ROW EXECUTE FUNCTION mail.api_revoke_mailbox();
