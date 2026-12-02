-- Migration 33: verification observations and once-only effect intents.
-- No enabled/ready table and no mail queue are introduced here.
CREATE TABLE mail.setup_verification_run (
  id uuid PRIMARY KEY,
  operation_id text NOT NULL UNIQUE CHECK (operation_id ~ '^verify-[a-f0-9]{32}$'),
  owner_anchor text NOT NULL REFERENCES mail.person(anchor) ON DELETE RESTRICT,
  administrator_anchor text NOT NULL,
  session_id uuid NOT NULL,
  draft_revision bigint NOT NULL CHECK (draft_revision > 0 AND draft_revision < 9007199254740991),
  draft jsonb NOT NULL CHECK (jsonb_typeof(draft)='object'),
  request jsonb NOT NULL CHECK (jsonb_typeof(request)='object'),
  target jsonb NOT NULL CHECK (jsonb_typeof(target)='object'),
  postgres_started_at timestamptz NOT NULL,
  version bigint NOT NULL DEFAULT 1 CHECK (version > 0 AND version < 9007199254740991),
  state text NOT NULL CHECK (state IN ('pending','observing','waiting-producers','failed','unknown','expired','invalidated','cancelled')),
  reason text NOT NULL CHECK (length(reason) BETWEEN 1 AND 80),
  binding jsonb CHECK (binding IS NULL OR jsonb_typeof(binding)='object'),
  binding_checked_at timestamptz,
  binding_receipt text CHECK (binding_receipt IS NULL OR binding_receipt ~ '^mvr-[a-f0-9]{64}$'),
  binding_expires_at timestamptz,
  binding_expires_key text,
  lease_token uuid,
  lease_until timestamptz,
  created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  expires_at timestamptz NOT NULL,
  CHECK ((lease_token IS NULL)=(lease_until IS NULL)),
  CHECK ((binding_receipt IS NULL)=(binding_expires_at IS NULL)),
  CHECK ((binding_receipt IS NULL)=(binding_expires_key IS NULL)),
  CHECK (binding_receipt IS NULL OR binding IS NOT NULL AND binding_checked_at IS NOT NULL),
  CHECK (expires_at>created_at AND expires_at<=created_at+interval '15 minutes'),
  CHECK (binding_expires_at IS NULL OR binding_expires_at<=binding_checked_at+interval '15 minutes'),
  CHECK (state NOT IN ('failed','unknown','expired','invalidated','cancelled') OR binding_receipt IS NULL AND lease_token IS NULL)
);
CREATE INDEX setup_verification_owner ON mail.setup_verification_run(owner_anchor,created_at DESC);
CREATE TABLE mail.setup_verification_step (
  run_id uuid NOT NULL REFERENCES mail.setup_verification_run(id) ON DELETE CASCADE,
  version bigint NOT NULL CHECK (version>0),
  name text NOT NULL CHECK (name IN ('draft','runtime-binding','policy','inbound-route','source-access','cloud-storage','local-processing','local-storage','outbound-acceptance','upstream-acceptance','final-delivery','dns','dependencies','authorization','notification')),
  layer text NOT NULL CHECK (layer IN ('draft','configuration','authorization','connection','source','native','upstream','destination','dns','dependencies','notification')),
  state text NOT NULL CHECK (state IN ('pending','passed','failed','unknown','not-applicable')),
  reason text NOT NULL CHECK (length(reason) BETWEEN 1 AND 80),
  checked_at timestamptz NOT NULL,
  observation_token uuid,
  PRIMARY KEY(run_id,name,version)
);
CREATE TABLE mail.setup_verification_effect (
  run_id uuid NOT NULL REFERENCES mail.setup_verification_run(id) ON DELETE CASCADE,
  id uuid NOT NULL UNIQUE,
  kind text NOT NULL CHECK (kind IN ('inbound-canary','outbound-canary','notification-canary')),
  sender text NOT NULL CHECK (length(sender) BETWEEN 3 AND 254),
  recipient text NOT NULL CHECK (length(recipient) BETWEEN 3 AND 254),
  state text NOT NULL CHECK (state IN ('planned','started','rejected','unknown','cancelled')),
  reason text NOT NULL CHECK (length(reason) BETWEEN 1 AND 80),
  planned_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  started_at timestamptz,
  finished_at timestamptz,
  lease_token uuid,
  lease_until timestamptz,
  PRIMARY KEY(run_id,kind),
  CHECK ((lease_token IS NULL)=(lease_until IS NULL)),
  CHECK (state<>'started' OR started_at IS NOT NULL AND lease_token IS NOT NULL),
  CHECK (state NOT IN ('unknown','rejected','cancelled') OR finished_at IS NOT NULL AND lease_token IS NULL)
);

-- The existing Migrate producer observes PostgreSQL's actual postmaster start,
-- outside the restored database contents. Its transaction also revokes old web
-- sessions. Fence verification receipts/effects in that SAME transaction.
CREATE FUNCTION mail.invalidate_setup_verification_after_postgres_start() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  locked_ids uuid[] := ARRAY[]::uuid[];
  current_id uuid;
BEGIN
  IF OLD.postgres_started_at IS DISTINCT FROM NEW.postgres_started_at THEN
    -- Match every ordinary negative writer's run -> step/effect lock order.
    -- Lock the whole set before inserting ANY step: an INSERT can already own
    -- the next-version unique key while waiting for its parent row's FK lock.
    -- Retain the locked IDs so later READ COMMITTED statements cannot add a
    -- newly visible run that this trigger has not locked.
    FOR current_id IN
      SELECT id FROM mail.setup_verification_run
      WHERE state IN ('pending','observing','waiting-producers') ORDER BY id FOR UPDATE
    LOOP
      locked_ids := array_append(locked_ids,current_id);
    END LOOP;
    INSERT INTO mail.setup_verification_step(run_id,version,name,layer,state,reason,checked_at)
      SELECT id,version+1,'runtime-binding','configuration','unknown','postgres-restarted',clock_timestamp()
      FROM mail.setup_verification_run WHERE id=ANY(locked_ids)
      AND state IN ('pending','observing','waiting-producers');
    UPDATE mail.setup_verification_effect e SET
      state=CASE WHEN e.state='started' THEN 'unknown' ELSE 'cancelled' END,
      reason=CASE WHEN e.state='started' THEN 'effect-outcome-unknown' ELSE 'effect-cancelled' END,
      finished_at=clock_timestamp(),lease_token=NULL,lease_until=NULL
      FROM mail.setup_verification_run r WHERE e.run_id=r.id AND r.id=ANY(locked_ids)
      AND r.state IN ('pending','observing','waiting-producers') AND e.state IN ('planned','started');
    UPDATE mail.setup_verification_run SET state='invalidated',reason='postgres-restarted',version=version+1,
      binding_receipt=NULL,binding_expires_at=NULL,binding_expires_key=NULL,lease_token=NULL,lease_until=NULL,
      updated_at=clock_timestamp() WHERE id=ANY(locked_ids)
      AND state IN ('pending','observing','waiting-producers');
  END IF;
  RETURN NEW;
END;
$$;
-- Defer until Migrate has locked/revoked the original sessions. Verification
-- writes lock session before run; taking run locks before that revocation would
-- invert the existing lock order during a reconnecting PostgreSQL restart.
CREATE CONSTRAINT TRIGGER setup_verification_postgres_start
AFTER UPDATE ON mail.runtime_start DEFERRABLE INITIALLY DEFERRED FOR EACH ROW
EXECUTE FUNCTION mail.invalidate_setup_verification_after_postgres_start();
