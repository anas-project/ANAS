-- Migration 38: explicit source activation. Existing persisted sources retain
-- their receiving behavior, with no claim that legacy state was verified.
CREATE TABLE mail.ingress_source_activation (
  source_id uuid PRIMARY KEY REFERENCES mail.ingress_route_state(source_id) ON DELETE RESTRICT,
  generation uuid NOT NULL,
  policy text NOT NULL CHECK (policy IN ('legacy-unverified','staged','activated')),
  gate_version bigint NOT NULL DEFAULT 1 CHECK (gate_version BETWEEN 1 AND 9007199254740991),
  canary_id uuid,
  active_step_id uuid,
  activated_run_id uuid,
  activated_at timestamptz,
  activated_postgres_at timestamptz,
  activation_binding jsonb,
  publication_handle text CHECK (publication_handle ~ '^mpb-[a-f0-9]{64}$'),
  publication_operation text,
  publication_probe_version bigint NOT NULL DEFAULT 0 CHECK (publication_probe_version BETWEEN 0 AND 9007199254740991),
  publication_state text NOT NULL DEFAULT 'unobserved' CHECK (publication_state IN ('unobserved','observed','terminal')),
  publication_checked_at timestamptz,
  publication_expires_at timestamptz,
  publication_reason text NOT NULL DEFAULT 'publication-unobserved',
  reason text NOT NULL DEFAULT 'source-staged',
  created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  CHECK ((publication_checked_at IS NULL)=(publication_expires_at IS NULL)),
  CHECK (publication_expires_at IS NULL OR publication_expires_at=publication_checked_at+interval '60 seconds'),
  CHECK ((policy='activated')=(activated_at IS NOT NULL)),
  CHECK ((policy='activated')=(activated_postgres_at IS NOT NULL)),
  CHECK ((policy='activated')=(activated_run_id IS NOT NULL)),
  CHECK ((policy='activated')=(activation_binding IS NOT NULL))
);
INSERT INTO mail.ingress_source_activation(source_id,generation,policy,reason)
 SELECT source_id,generation,'legacy-unverified','legacy-provenance-unverified'
 FROM mail.ingress_route_state;

-- This counter deliberately spans every generation and every explicit arm.
-- Closing a canary or losing a source copy never frees accepted work.
CREATE TABLE mail.ingress_source_staged_budget (
  source_id uuid PRIMARY KEY REFERENCES mail.ingress_route_state(source_id) ON DELETE RESTRICT,
  outstanding integer NOT NULL DEFAULT 0 CHECK (outstanding BETWEEN 0 AND 4096),
  raw_bytes bigint NOT NULL DEFAULT 0 CHECK (raw_bytes BETWEEN 0 AND 67108864)
);
INSERT INTO mail.ingress_source_staged_budget(source_id) SELECT source_id FROM mail.ingress_route_state;

CREATE TABLE mail.setup_verification_inbound (
  id uuid PRIMARY KEY REFERENCES mail.setup_verification_effect(id) ON DELETE RESTRICT,
  run_id uuid NOT NULL REFERENCES mail.setup_verification_run(id) ON DELETE RESTRICT,
  source_id uuid NOT NULL REFERENCES mail.ingress_route_state(source_id) ON DELETE RESTRICT,
  generation uuid NOT NULL,
  owner_anchor text NOT NULL,
  mailbox_id uuid NOT NULL,
  address text NOT NULL,
  claim_version uuid NOT NULL,
  projection_revision uuid NOT NULL,
  authorization_epoch bigint NOT NULL CHECK (authorization_epoch>0),
  binding_id text NOT NULL CHECK (binding_id ~ '^[a-f0-9]{64}$'),
  mode text NOT NULL CHECK (mode IN ('automatic-public-mx-once','source-chain-external-eml')),
  sender text NOT NULL,
  nonce text NOT NULL CHECK (nonce ~ '^[a-f0-9]{64}$'),
  raw bytea NOT NULL CHECK (octet_length(raw) BETWEEN 1 AND 4096),
  raw_sha256 text NOT NULL CHECK (raw_sha256 ~ '^[a-f0-9]{64}$'),
  created_at timestamptz NOT NULL,
  expires_at timestamptz NOT NULL,
  postgres_started_at timestamptz NOT NULL,
  state text NOT NULL DEFAULT 'prepared' CHECK (state IN ('prepared','route-pending','waiting','chosen','source-verified','processed','closed','cancelled','unknown','expired','activated')),
  reason text NOT NULL DEFAULT 'canary-prepared',
  chosen_task_id text CHECK (chosen_task_id ~ '^[a-f0-9]{64}$'),
  staged_count integer NOT NULL DEFAULT 0 CHECK (staged_count BETWEEN 0 AND 4096),
  candidate_count integer NOT NULL DEFAULT 0 CHECK (candidate_count BETWEEN 0 AND 32),
  candidate_bytes bigint NOT NULL DEFAULT 0 CHECK (candidate_bytes BETWEEN 0 AND 67108864),
  source_introduced boolean NOT NULL DEFAULT false,
  public_introduced boolean NOT NULL DEFAULT false,
  native_started_at timestamptz,
  source_proof_at timestamptz,
  public_proof_at timestamptz,
  revoked_at timestamptz,
  closed_at timestamptz,
  CHECK (expires_at>created_at AND expires_at<=created_at+interval '15 minutes'),
  CHECK (candidate_count<=staged_count),
  CHECK (chosen_task_id IS NOT NULL OR native_started_at IS NULL),
  UNIQUE(run_id),
  UNIQUE(source_id,generation,id)
);
CREATE UNIQUE INDEX ingress_one_live_canary ON mail.setup_verification_inbound(source_id)
 WHERE closed_at IS NULL;

-- A step is a single selected external effect; an unknown response never
-- grants a second issue. Cleanup uses a fresh current administrator but cannot
-- renew the original admission/send authority.
CREATE TABLE mail.ingress_activation_step (
  id uuid PRIMARY KEY,
  canary_id uuid NOT NULL REFERENCES mail.setup_verification_inbound(id) ON DELETE RESTRICT,
  source_id uuid NOT NULL,
  generation uuid NOT NULL,
  name text NOT NULL CHECK (name IN ('prepare','source-route','destination','public-rule','public-send','activate','close-public-rule','close-source-route','cancel')),
  gate_version bigint NOT NULL CHECK (gate_version>0),
  run_version bigint NOT NULL CHECK (run_version>0),
  administrator_anchor text NOT NULL,
  session_id uuid NOT NULL,
  lease_token uuid NOT NULL,
  started_at timestamptz NOT NULL,
  lease_until timestamptz NOT NULL,
  postgres_started_at timestamptz NOT NULL,
  state text NOT NULL DEFAULT 'prepared' CHECK (state IN ('prepared','issued','observed','failed','unknown','cancelled')),
  reason text NOT NULL DEFAULT 'step-prepared',
  operation_id uuid,
  scope jsonb NOT NULL DEFAULT '{}'::jsonb,
  observed jsonb,
  authorized_at timestamptz,
  issued_at timestamptz,
  finished_at timestamptz,
  CHECK (lease_until>started_at AND lease_until<=started_at+interval '5 minutes'),
  CHECK ((state IN ('issued','observed','unknown')) OR issued_at IS NULL),
  UNIQUE(canary_id,name)
);

CREATE TABLE mail.ingress_admission (
  task_id text PRIMARY KEY REFERENCES mail.ingress_message(id) ON DELETE RESTRICT,
  source_id uuid NOT NULL REFERENCES mail.ingress_source_staged_budget(source_id) ON DELETE RESTRICT,
  generation uuid NOT NULL,
  gate_version bigint NOT NULL CHECK (gate_version>0),
  canary_id uuid REFERENCES mail.setup_verification_inbound(id) ON DELETE RESTRICT,
  state text NOT NULL CHECK (state IN ('held','candidate','chosen','released')),
  reason text NOT NULL,
  charged boolean NOT NULL DEFAULT true,
  raw_charged boolean NOT NULL DEFAULT false,
  raw_sha256 text CHECK (raw_sha256 ~ '^[a-f0-9]{64}$'),
  created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  released_at timestamptz,
  CHECK ((state='released')=(released_at IS NOT NULL)),
  CHECK (state NOT IN ('candidate','chosen') OR canary_id IS NOT NULL),
  CHECK (charged OR state='released')
);
CREATE INDEX ingress_admission_source_state ON mail.ingress_admission(source_id,state,task_id);

-- No foreign key to the B run: the Consumer locks source -> target -> child ->
-- task and must never acquire a run/session lock in reverse order.
CREATE TABLE mail.setup_verification_inbound_proof (
  canary_id uuid PRIMARY KEY REFERENCES mail.setup_verification_inbound(id) ON DELETE RESTRICT,
  task_id text NOT NULL UNIQUE REFERENCES mail.ingress_message(id) ON DELETE RESTRICT,
  source_id uuid NOT NULL,
  generation uuid NOT NULL,
  observation jsonb NOT NULL,
  raw_sha256 text NOT NULL CHECK (raw_sha256 ~ '^[a-f0-9]{64}$'),
  original_lease uuid NOT NULL,
  native_receipt_id text NOT NULL,
  native_mailbox_id uuid NOT NULL,
  native_state text NOT NULL CHECK (native_state IN ('stored','processed')),
  native_check text NOT NULL,
  native_recorded_at timestamptz NOT NULL,
  observed_at timestamptz NOT NULL,
  CHECK (task_id=native_receipt_id)
);
CREATE TABLE mail.setup_verification_public_ingress (
  canary_id uuid PRIMARY KEY REFERENCES mail.setup_verification_inbound(id) ON DELETE RESTRICT,
  step_id uuid NOT NULL REFERENCES mail.ingress_activation_step(id) ON DELETE RESTRICT,
  state text NOT NULL CHECK (state IN ('started','accepted','rejected','not-submitted','unknown')),
  started_at timestamptz NOT NULL,
  finished_at timestamptz,
  before_observation jsonb NOT NULL,
  after_observation jsonb,
  smtp_result jsonb,
  reason text NOT NULL,
  CHECK (state='started' OR finished_at IS NOT NULL)
);

-- Old operation records remain historical. A new issue must carry the exact
-- currently authorized version; zero is never a new staged permission.
ALTER TABLE mail.ingress_route_operation ADD COLUMN gate_version bigint NOT NULL DEFAULT 0;
ALTER TABLE mail.ingress_route_operation ADD COLUMN activation_step_id uuid;
ALTER TABLE mail.cloudflare_rule_operation ADD COLUMN gate_version bigint NOT NULL DEFAULT 0;
ALTER TABLE mail.cloudflare_rule_operation ADD COLUMN activation_step_id uuid;
ALTER TABLE mail.forward_destination ADD COLUMN gate_version bigint NOT NULL DEFAULT 0;
ALTER TABLE mail.forward_destination ADD COLUMN activation_step_id uuid;
ALTER TABLE mail.forward_rule ADD COLUMN gate_version bigint NOT NULL DEFAULT 0;
ALTER TABLE mail.forward_rule ADD COLUMN activation_step_id uuid;

-- Captured per operation; a later runtime observation is not the same permit.
ALTER TABLE mail.ingress_route_operation ADD COLUMN publication_probe_version bigint NOT NULL DEFAULT 0;
ALTER TABLE mail.cloudflare_rule_operation ADD COLUMN publication_probe_version bigint NOT NULL DEFAULT 0;
ALTER TABLE mail.forward_destination ADD COLUMN publication_probe_version bigint NOT NULL DEFAULT 0;
ALTER TABLE mail.forward_rule ADD COLUMN publication_probe_version bigint NOT NULL DEFAULT 0;

-- B terminalization revokes only still-live canary admission. Deferred to the
-- original run/session lock order, then source/target/child in the SAME order as
-- management. The Consumer never locks a run or session in the reverse order.
CREATE FUNCTION mail.revoke_terminal_ingress_canary() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE c record;
BEGIN
 IF NEW.state NOT IN ('failed','unknown','expired','invalidated','cancelled') THEN RETURN NULL; END IF;
 FOR c IN SELECT id,source_id,mailbox_id FROM mail.setup_verification_inbound WHERE run_id=NEW.id AND closed_at IS NULL AND revoked_at IS NULL AND state<>'activated' ORDER BY source_id,id LOOP
  PERFORM pg_advisory_xact_lock(hashtextextended('anas-mail-source-routes:'||c.source_id::text,0));
  PERFORM 1 FROM mail.ingress_route_state WHERE source_id=c.source_id FOR UPDATE;
  PERFORM 1 FROM mail.ingress_source_activation WHERE source_id=c.source_id FOR UPDATE;
  PERFORM 1 FROM mail.ingress_source_staged_budget WHERE source_id=c.source_id FOR UPDATE;
  PERFORM 1 FROM mail.mailbox WHERE id=c.mailbox_id FOR SHARE;
  PERFORM 1 FROM mail.mailbox_projection WHERE mailbox_id=c.mailbox_id FOR SHARE;
  PERFORM 1 FROM mail.setup_verification_inbound WHERE id=c.id FOR UPDATE;
  -- Recheck after the serialization locks: a preceding close/revocation may
  -- already have completed while this deferred trigger waited. Increment the
  -- gate only for the first actual revocation; closed activated history is inert.
  UPDATE mail.setup_verification_inbound SET revoked_at=clock_timestamp(),reason='original-verification-terminal' WHERE id=c.id AND run_id=NEW.id AND closed_at IS NULL AND revoked_at IS NULL AND state<>'activated';
  IF FOUND THEN
   UPDATE mail.ingress_source_activation SET gate_version=gate_version+1,reason='original-verification-terminal',updated_at=clock_timestamp() WHERE source_id=c.source_id AND canary_id=c.id;
  END IF;
 END LOOP;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER setup_verification_terminal_ingress AFTER UPDATE OF state ON mail.setup_verification_run
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW WHEN (OLD.state IS DISTINCT FROM NEW.state)
 EXECUTE FUNCTION mail.revoke_terminal_ingress_canary();
