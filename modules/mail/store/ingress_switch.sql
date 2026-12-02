-- Source descriptions are observed from the normal immutable deployed runtime.
-- They are not administrator intent and cannot authorize a cutover on their own.
CREATE TABLE mail.ingress_cutover_source (
 source_id uuid PRIMARY KEY REFERENCES mail.ingress_route_state(source_id) ON DELETE RESTRICT,
 generation uuid NOT NULL,
 mode text NOT NULL CHECK(mode IN ('unobserved','active','draining')),
 domains jsonb NOT NULL DEFAULT '[]'::jsonb CHECK(jsonb_typeof(domains)='array'),
 structural_fingerprint text CHECK(structural_fingerprint ~ '^[a-f0-9]{64}$'),
 provenance text NOT NULL CHECK(provenance IN ('legacy-unverified','deployed-runtime')),
 observed_at timestamptz,
 CHECK((mode='unobserved')=(structural_fingerprint IS NULL)),
 CHECK((mode='unobserved')=(observed_at IS NULL))
);
-- Preserve the original route/operation/message tables verbatim. Neither a
-- guessed active/draining pair nor a fabricated historical request is inserted.
INSERT INTO mail.ingress_cutover_source(source_id,generation,mode,provenance)
 SELECT source_id,generation,'unobserved','legacy-unverified' FROM mail.ingress_route_state;

CREATE TABLE mail.ingress_switch_request (
 id uuid PRIMARY KEY,
 operation_id text NOT NULL UNIQUE,
 request_fingerprint text NOT NULL CHECK(request_fingerprint ~ '^[a-f0-9]{64}$'),
 original_actor text NOT NULL,
 original_group text NOT NULL,
 original_session uuid NOT NULL,
 from_source uuid NOT NULL REFERENCES mail.ingress_route_state(source_id) ON DELETE RESTRICT,
 from_generation uuid NOT NULL,
 target_source uuid NOT NULL REFERENCES mail.ingress_route_state(source_id) ON DELETE RESTRICT,
 target_generation uuid NOT NULL,
 from_structure text NOT NULL CHECK(from_structure ~ '^[a-f0-9]{64}$'),
 target_structure text NOT NULL CHECK(target_structure ~ '^[a-f0-9]{64}$'),
 target_gate_version bigint NOT NULL CHECK(target_gate_version>0),
 target_activation_run uuid NOT NULL,
 target_publication_operation text NOT NULL,
 target_publication_handle text NOT NULL CHECK(target_publication_handle ~ '^mpb-[a-f0-9]{64}$'),
 observed_binding jsonb NOT NULL,
 postgres_started_at timestamptz NOT NULL,
 version bigint NOT NULL DEFAULT 1 CHECK(version BETWEEN 1 AND 9007199254740991),
 state text NOT NULL DEFAULT 'pending' CHECK(state IN ('pending','complete','blocked')),
 reason text NOT NULL DEFAULT 'explicit-switch-pending',
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 CHECK(from_source<>target_source)
);
CREATE TABLE mail.ingress_switch_child (
 id uuid PRIMARY KEY,
 request_id uuid NOT NULL REFERENCES mail.ingress_switch_request(id) ON DELETE RESTRICT,
 address text NOT NULL,
 mailbox_id uuid NOT NULL REFERENCES mail.mailbox(id) ON DELETE RESTRICT,
 owner_anchor text NOT NULL,
 claim_version uuid NOT NULL,
 projection_revision uuid NOT NULL,
 authorization_epoch bigint NOT NULL CHECK(authorization_epoch>0),
 state text NOT NULL DEFAULT 'pending' CHECK(state IN ('pending','target-local-confirmed','destination-confirmed','old-public-closed','target-public-confirmed','public-path-confirmed','complete','conflict')),
 reason text NOT NULL DEFAULT 'target-local-pending',
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 completed_at timestamptz,
 UNIQUE(request_id,address),
 CHECK((state='complete')=(completed_at IS NOT NULL))
);
CREATE TABLE mail.ingress_switch_step (
 id uuid PRIMARY KEY,
 client_operation_id text NOT NULL UNIQUE,
 request_id uuid NOT NULL REFERENCES mail.ingress_switch_request(id) ON DELETE RESTRICT,
 child_id uuid NOT NULL REFERENCES mail.ingress_switch_child(id) ON DELETE RESTRICT,
 action text NOT NULL CHECK(action IN ('target-local','destination','close-old-public','target-public','verify-public','close-old-local')),
 actor text NOT NULL,
 administrator_group text NOT NULL,
 session_id uuid NOT NULL,
 request_version bigint NOT NULL CHECK(request_version>0),
 lease_token uuid NOT NULL,
 started_at timestamptz NOT NULL,
 lease_until timestamptz NOT NULL,
 postgres_started_at timestamptz NOT NULL,
 from_gate_version bigint NOT NULL CHECK(from_gate_version>0),
 target_gate_version bigint NOT NULL CHECK(target_gate_version>0),
 target_probe_version bigint NOT NULL CHECK(target_probe_version>0),
 state text NOT NULL DEFAULT 'prepared' CHECK(state IN ('prepared','issued','observed','failed','unknown')),
 reason text NOT NULL DEFAULT 'step-prepared',
 authorized_at timestamptz,
 issued_at timestamptz,
 finished_at timestamptz,
 operation_id text,
 readback_kind text NOT NULL DEFAULT 'mutation' CHECK(readback_kind IN ('mutation','existing-state')),
 expected_readback jsonb NOT NULL DEFAULT '{}'::jsonb,
 issued_readback jsonb NOT NULL DEFAULT '{}'::jsonb,
 provider_response jsonb,
 observed jsonb,
 CHECK(lease_until>started_at AND lease_until<=started_at+interval '10 minutes'),
 CHECK(issued_at IS NULL OR operation_id IS NOT NULL),
 CHECK(state<>'prepared' OR issued_at IS NULL),
 UNIQUE(request_id,id)
);
CREATE UNIQUE INDEX ingress_switch_one_pending_child_step ON mail.ingress_switch_step(child_id)
 WHERE state IN ('prepared','issued','unknown');
-- Existing provider ledgers remain the only provider-operation authority.
-- This reference joins an operation to its one explicit administrator step.
ALTER TABLE mail.ingress_route_operation ADD COLUMN cutover_step_id uuid;
ALTER TABLE mail.cloudflare_rule_operation ADD COLUMN cutover_step_id uuid;
ALTER TABLE mail.forward_destination ADD COLUMN cutover_step_id uuid;
ALTER TABLE mail.forward_rule ADD COLUMN cutover_step_id uuid;

-- An explicit read of one ORIGINAL operation has a separate finite lifetime.
-- It is never a renewed mutation claim or a source/provider write permission.
CREATE TABLE mail.ingress_switch_readback (
 id uuid PRIMARY KEY,
 request_id uuid NOT NULL REFERENCES mail.ingress_switch_request(id) ON DELETE RESTRICT,
 step_id uuid NOT NULL REFERENCES mail.ingress_switch_step(id) ON DELETE RESTRICT,
 input_version bigint NOT NULL CHECK(input_version BETWEEN 1 AND 9007199254740991),
 actor text NOT NULL,
 administrator_group text NOT NULL,
 session_id uuid NOT NULL,
 started_at timestamptz NOT NULL,
 deadline timestamptz NOT NULL,
 state text NOT NULL DEFAULT 'reading' CHECK(state IN ('reading','observed','history-only','failed')),
 reason text NOT NULL DEFAULT 'readback-pending',
 expected jsonb NOT NULL,
 observed jsonb,
 advanced_child boolean NOT NULL DEFAULT false,
 finished_at timestamptz,
 CHECK(deadline=started_at+interval '180 seconds'),
 CHECK((state='reading')=(finished_at IS NULL)),
 CHECK(NOT advanced_child OR state='observed'),
 UNIQUE(step_id,input_version)
);
CREATE UNIQUE INDEX ingress_switch_one_reading_step ON mail.ingress_switch_readback(step_id) WHERE state='reading';
