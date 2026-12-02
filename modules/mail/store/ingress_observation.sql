-- Durable source fault episodes are diagnostic observations, not delivery grants.
-- Existing ingress tables, leases, cursors, retry deadlines and ACK state are untouched.
-- No historical event is fabricated for rows that existed before this migration.
CREATE TABLE mail.ingress_observation (
  id bigserial PRIMARY KEY,
  source_id uuid NOT NULL,
  generation uuid NOT NULL,
  subject_kind text NOT NULL CHECK (subject_kind IN ('status','poll','task','notice')),
  subject_key text NOT NULL CHECK (subject_key ~ '^[a-z0-9:_-]{1,128}$'),
  stage text NOT NULL CHECK (stage IN ('status','retry-deadline','list','message','download','native','ack','cleanup')),
  category text NOT NULL CHECK (category IN (
    'source-authentication','source-rate-limited','source-missing','source-copy-expired',
    'source-content-changed','source-identity-changed','source-binding-unconfirmed','source-generation-changed',
    'source-unavailable','local-staging-unavailable','local-cleanup-unconfirmed','ledger-unavailable',
    'native-unconfirmed','native-prepared','native-submitting','native-queued','native-unknown',
    'native-retryable','native-rejected','native-cleanup-unconfirmed',
    'source-read-failed','source-state-unrecognized','source-write-unconfirmed','source-readback-failed',
    'source-readback-unconfirmed','unknown-error'
  )),
  reason text NOT NULL DEFAULT 'unknown' CHECK (reason IN ('unknown','retention-window-elapsed','capacity-pressure')),
  source_reason_at timestamptz,
  first_observed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  last_observed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  last_started_at timestamptz,
  retry_until timestamptz,
  observations bigint NOT NULL DEFAULT 1 CHECK (observations BETWEEN 1 AND 9007199254740991),
  count_unit text NOT NULL CHECK (count_unit IN ('checks','attempts','deadline-extensions')),
  recovered_at timestamptz,
  recovery_stage text NOT NULL DEFAULT '' CHECK (recovery_stage IN ('','status','retry-deadline','list','message','download','native','ack','cleanup')),
  CHECK ((reason='unknown')=(source_reason_at IS NULL)),
  CHECK (reason='unknown' OR category='source-copy-expired'),
  CHECK (retry_until IS NULL OR category='source-rate-limited'),
  CHECK (last_observed_at>=first_observed_at),
  CHECK ((recovered_at IS NULL)=(recovery_stage='')),
  CHECK (recovered_at IS NULL OR recovered_at>=last_observed_at),
  CHECK (
    (subject_kind='status' AND subject_key='source' AND stage IN ('status','retry-deadline')) OR
    (subject_kind='poll' AND subject_key='poll' AND stage='list') OR
    (subject_kind='task' AND subject_key ~ '^[a-f0-9]{64}$' AND stage IN ('download','native','ack','cleanup')) OR
    (subject_kind='notice' AND subject_key ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$' AND stage='message')
  )
);
CREATE UNIQUE INDEX ingress_observation_open
  ON mail.ingress_observation(source_id,generation,subject_kind,subject_key,stage,category,reason,
    (COALESCE(source_reason_at,'1970-01-01 00:00:00+00'::timestamptz)))
  WHERE recovered_at IS NULL;
CREATE INDEX ingress_observation_history ON mail.ingress_observation(source_id,generation,id DESC);
CREATE INDEX ingress_observation_open_scope
  ON mail.ingress_observation(source_id,generation,subject_kind,subject_key,stage,last_observed_at)
  WHERE recovered_at IS NULL;

