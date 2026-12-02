-- Migration 34: bounded trusted read-only verification attempts.
-- This is an observation ledger, not a source/route/send/activation producer.
CREATE TABLE mail.setup_verification_checks (
  run_id uuid NOT NULL REFERENCES mail.setup_verification_run(id) ON DELETE CASCADE,
  attempt integer NOT NULL CHECK (attempt BETWEEN 1 AND 128),
  version bigint NOT NULL CHECK (version>0),
  lease_token uuid NOT NULL UNIQUE,
  started_at timestamptz NOT NULL,
  lease_until timestamptz NOT NULL,
  state text NOT NULL CHECK (state IN ('observing','recorded','unknown')),
  reason text NOT NULL CHECK (length(reason) BETWEEN 1 AND 80),
  input jsonb NOT NULL CHECK (jsonb_typeof(input)='object' AND octet_length(input::text)<=32768),
  results jsonb CHECK (results IS NULL OR jsonb_typeof(results)='array' AND jsonb_array_length(results)=10 AND octet_length(results::text)<=32768),
  host_before_at timestamptz,
  host_after_at timestamptz,
  finished_at timestamptz,
  PRIMARY KEY(run_id,attempt),
  UNIQUE(run_id,version),
  CHECK (lease_until>started_at AND lease_until<=started_at+interval '120 seconds'),
  CHECK ((state='observing')=(finished_at IS NULL)),
  CHECK (state<>'recorded' OR results IS NOT NULL AND host_before_at IS NOT NULL AND host_after_at>=host_before_at)
);

-- Run locks are already held by all terminal writers (including migration33's
-- deferred restart fence). Close only unfinished C attempts in that same txn.
CREATE FUNCTION mail.close_setup_verification_checks() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.state IN ('failed','unknown','expired','invalidated','cancelled') THEN
    UPDATE mail.setup_verification_checks SET state='unknown',reason=NEW.reason,
      finished_at=clock_timestamp() WHERE run_id=NEW.id AND state='observing';
  END IF;
  RETURN NEW;
END;
$$;
CREATE TRIGGER setup_verification_checks_terminal AFTER UPDATE ON mail.setup_verification_run
FOR EACH ROW EXECUTE FUNCTION mail.close_setup_verification_checks();
