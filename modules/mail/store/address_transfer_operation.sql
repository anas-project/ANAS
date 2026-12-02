-- Purpose-specific human-confirmed coordination. No new row authorizes an
-- external effect: real Mail/Portal authority and native/source proof remain
-- required at the trusted producer. Historical transfer proof is unchanged.
CREATE TABLE mail.address_transfer_operation (
 id uuid PRIMARY KEY,
 actor uuid NOT NULL, actor_guid uuid NOT NULL, administrator_group uuid NOT NULL,
 session_id uuid NOT NULL REFERENCES mail.web_session(id),
 version bigint NOT NULL DEFAULT 1 CHECK(version>=1),
 phase text NOT NULL CHECK(phase IN('review','confirmed','default-observed','withdrawn','proof-recorded','claim-transferred','person-observed','account-created','complete','unknown','cancelled')),
 review jsonb NOT NULL CHECK(jsonb_typeof(review)='object'),
 review_sha256 text NOT NULL CHECK(review_sha256~'^[a-f0-9]{64}$'),
 address text NOT NULL, from_owner uuid NOT NULL, from_claim_version uuid NOT NULL,
 preparation_id uuid NOT NULL UNIQUE, to_creation_operation uuid NOT NULL UNIQUE,
 current_fact jsonb NOT NULL CHECK(jsonb_typeof(current_fact)='object'),
 target_intent jsonb NOT NULL CHECK(jsonb_typeof(target_intent)='object'),
 proof jsonb CHECK(proof IS NULL OR jsonb_typeof(proof)='object'),
 portal_state jsonb CHECK(portal_state IS NULL OR jsonb_typeof(portal_state)='object'),
 portal_authority uuid, consent_until timestamptz, portal_until timestamptz,
 consent_epoch bigint NOT NULL DEFAULT 0 CHECK(consent_epoch>=0),
 replacement_revision uuid, replacement_epoch bigint, replacement_observed_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 expires_at timestamptz NOT NULL DEFAULT clock_timestamp()+interval '24 hours',
 postgres_started_at timestamptz NOT NULL DEFAULT pg_postmaster_start_time(),
 CHECK(expires_at>created_at), UNIQUE(address,from_claim_version)
);
CREATE TABLE mail.address_transfer_effect (
 id uuid PRIMARY KEY, operation_id uuid NOT NULL REFERENCES mail.address_transfer_operation(id),
 step text NOT NULL CHECK(step IN('default','withdraw','record-proof','transfer-claim','create','confirm','complete')),
 state text NOT NULL CHECK(state IN('started','observed','unknown')),
 started_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 finished_at timestamptz, expires_at timestamptz NOT NULL,
 reason text NOT NULL DEFAULT '', observation jsonb,
 UNIQUE(operation_id,step), CHECK(expires_at>started_at),
 CHECK((state='started' AND finished_at IS NULL) OR (state<>'started' AND finished_at IS NOT NULL))
);
CREATE TABLE mail.address_transfer_step (
 operation_id uuid NOT NULL REFERENCES mail.address_transfer_operation(id),
 version bigint NOT NULL CHECK(version>=1),
 phase text NOT NULL, reason text NOT NULL,
 observed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(operation_id,version)
);
CREATE INDEX address_transfer_actor ON mail.address_transfer_operation(actor,created_at DESC);
