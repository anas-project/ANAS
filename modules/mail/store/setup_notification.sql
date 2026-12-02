-- v1 hints retain NULL endpoint facts. Only the v2 signature-verified writer
-- may add endpoint facts on a new row; retries never upgrade historical hints.
ALTER TABLE mail.ingress_notice ADD COLUMN endpoint text;
ALTER TABLE mail.ingress_notice ADD COLUMN endpoint_signed_at timestamptz;
ALTER TABLE mail.ingress_notice ADD CONSTRAINT ingress_notice_endpoint_pair CHECK (
  (endpoint IS NULL AND endpoint_signed_at IS NULL) OR
  (endpoint IS NOT NULL AND endpoint_signed_at IS NOT NULL AND
   octet_length(endpoint) BETWEEN 28 AND 512 AND
   endpoint ~ '^https://[^[:space:]]+/api/ingress/notify$' AND
   endpoint !~ '[?#]')
);
CREATE INDEX ingress_notice_message_observation ON mail.ingress_notice
  (source_id,generation,message_id,mailbox_id,received_at DESC,notification_id);
