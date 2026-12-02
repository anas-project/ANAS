-- Source/generation polling and HTTP 429 deadlines survive process restart.
-- Keep the existing cursor, lease, receipt and routing identity unchanged.
ALTER TABLE mail.ingress_poll
  ADD COLUMN failure_count integer NOT NULL DEFAULT 0 CHECK (failure_count BETWEEN 0 AND 31),
  ADD COLUMN last_attempt timestamptz,
  ADD COLUMN next_poll timestamptz,
  ADD COLUMN retry_after timestamptz,
  ADD COLUMN last_interval_seconds double precision CHECK (last_interval_seconds >= 0);
