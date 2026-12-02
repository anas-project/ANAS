-- Migration36: one fixed native SMTP canary for one explicitly consented effect.
-- This is observation bookkeeping, not a queue, retry worker or enable flag.
ALTER TABLE mail.setup_verification_effect DROP CONSTRAINT setup_verification_effect_state_check;
ALTER TABLE mail.setup_verification_effect ADD CONSTRAINT setup_verification_effect_state_check
  CHECK (state IN ('planned','started','observed','rejected','unknown','cancelled'));
ALTER TABLE mail.setup_verification_effect ADD CONSTRAINT setup_verification_effect_observed_check
  CHECK (state<>'observed' OR started_at IS NOT NULL AND finished_at IS NOT NULL AND lease_token IS NULL AND lease_until IS NULL);
ALTER TABLE mail.setup_verification_effect ADD CONSTRAINT setup_verification_effect_run_identity UNIQUE(run_id,id);
CREATE TABLE mail.setup_verification_canary (
  effect_id uuid PRIMARY KEY,
  run_id uuid NOT NULL REFERENCES mail.setup_verification_run(id) ON DELETE CASCADE,
  sender text NOT NULL CHECK(length(sender) BETWEEN 3 AND 254),
  recipient text NOT NULL CHECK(length(recipient) BETWEEN 3 AND 254),
  nonce text NOT NULL CHECK(nonce ~ '^[a-f0-9]{64}$'),
  created_at timestamptz NOT NULL,
  raw bytea NOT NULL CHECK(octet_length(raw) BETWEEN 1 AND 4096),
  raw_sha256 text NOT NULL CHECK(raw_sha256 ~ '^[a-f0-9]{64}$'),
  dispatch_version bigint CHECK(dispatch_version>0),
  dispatch_token uuid UNIQUE,
  started_at timestamptz,
  dispatch_until timestamptz,
  -- Historical identity deliberately survives ordinary credential retention.
  -- The producer obtains it from the actual inserted protocol credential, never
  -- from a header, SMTP username supplied by a browser, Message-ID or queue ID.
  credential_id uuid UNIQUE,
  smtp_login text CHECK(smtp_login ~ '^sub_[a-f0-9]{32}$'),
  credential_expires_at timestamptz,
  submission_request text,
  submission_envelope text,
  submission_visible_from text,
  submission_recipient text,
  submission_reserved_at timestamptz,
  CHECK ((submission_request IS NULL)=(submission_envelope IS NULL)),
  CHECK ((submission_request IS NULL)=(submission_visible_from IS NULL)),
  CHECK ((submission_request IS NULL)=(submission_recipient IS NULL)),
  CHECK ((submission_request IS NULL)=(submission_reserved_at IS NULL)),
  CHECK (submission_request IS NULL OR dispatch_token IS NOT NULL AND length(submission_request) BETWEEN 1 AND 200 AND submission_envelope=sender AND submission_visible_from=sender AND submission_recipient=recipient),
  smtp_result jsonb CHECK(smtp_result IS NULL OR jsonb_typeof(smtp_result)='object' AND octet_length(smtp_result::text)<=2048),
  recorded_at timestamptz,
  after_binding_checked_at timestamptz,
  FOREIGN KEY(run_id,effect_id) REFERENCES mail.setup_verification_effect(run_id,id) ON DELETE CASCADE,
  CHECK ((dispatch_token IS NULL)=(dispatch_version IS NULL)),
  CHECK ((dispatch_token IS NULL)=(started_at IS NULL)),
  CHECK ((dispatch_token IS NULL)=(dispatch_until IS NULL)),
  CHECK ((dispatch_token IS NULL)=(credential_id IS NULL)),
  CHECK ((dispatch_token IS NULL)=(smtp_login IS NULL)),
  CHECK ((dispatch_token IS NULL)=(credential_expires_at IS NULL)),
  CHECK (started_at IS NULL OR started_at>=created_at AND dispatch_until>started_at AND dispatch_until<=started_at+interval '60 seconds' AND dispatch_until<=credential_expires_at),
  CHECK ((smtp_result IS NULL)=(recorded_at IS NULL)),
  CHECK (smtp_result IS NULL OR dispatch_token IS NOT NULL)
);
