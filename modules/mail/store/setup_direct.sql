-- Migration 43: independent NAS direct manual canary and actual native receipt.
-- Migrations 1--41 remain byte-for-byte unchanged; notification owns 42.
-- No cloud source, enabled bit, queue or user-imported evidence is introduced.
CREATE TABLE mail.setup_verification_direct (
 id uuid PRIMARY KEY REFERENCES mail.setup_verification_effect(id) ON DELETE RESTRICT,
 run_id uuid NOT NULL UNIQUE REFERENCES mail.setup_verification_run(id) ON DELETE RESTRICT,
 query jsonb NOT NULL CHECK(jsonb_typeof(query)='object' AND octet_length(query::text)<=20000),
 before_public jsonb NOT NULL CHECK(jsonb_typeof(before_public)='object' AND octet_length(before_public::text)<=20000),
 created_at timestamptz NOT NULL,
 expires_at timestamptz NOT NULL,
 postgres_started_at timestamptz NOT NULL,
 state text NOT NULL CHECK(state IN('prepared','observing','observed','unknown')),
 observation_token uuid,
 observation_deadline timestamptz,
 proof jsonb CHECK(proof IS NULL OR jsonb_typeof(proof)='object' AND octet_length(proof::text)<=400000),
 recorded_at timestamptz,
 publication_handle text CHECK(publication_handle IS NULL OR publication_handle ~ '^mpb-[a-f0-9]{64}$'),
 publication_version bigint NOT NULL DEFAULT 1 CHECK(publication_version>0),
 publication_state text NOT NULL DEFAULT 'unbound' CHECK(publication_state IN('unbound','observed','terminal')),
 current_public jsonb CHECK(current_public IS NULL OR jsonb_typeof(current_public)='object' AND octet_length(current_public::text)<=20000),
 current_native jsonb CHECK(current_native IS NULL OR jsonb_typeof(current_native)='object' AND octet_length(current_native::text)<=30000),
 publication_checked_at timestamptz,
 publication_expires_at timestamptz,
 CHECK(expires_at>created_at AND expires_at<=created_at+interval '15 minutes'),
 CHECK((observation_token IS NULL)=(observation_deadline IS NULL)),
 CHECK((proof IS NULL)=(recorded_at IS NULL)),
 CHECK(state<>'observing' OR observation_token IS NOT NULL),
 CHECK(state<>'observed' OR proof IS NOT NULL AND publication_handle IS NOT NULL),
 CHECK(publication_state<>'observed' OR current_public IS NOT NULL AND current_native IS NOT NULL AND publication_checked_at IS NOT NULL AND publication_expires_at=publication_checked_at+interval '60 seconds')
);
