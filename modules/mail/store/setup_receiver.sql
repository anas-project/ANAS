-- Migration41: the trusted, read-only receiver producer records one original
-- final-receipt observation for an existing, explicitly consented SMTP canary.
-- It creates no new send permission, retry queue or persistent ready flag.
ALTER TABLE mail.setup_verification_canary
 ADD COLUMN receiver_result jsonb,
 ADD COLUMN receiver_recorded_at timestamptz,
 ADD CONSTRAINT setup_verification_receiver_pair CHECK ((receiver_result IS NULL)=(receiver_recorded_at IS NULL)),
 ADD CONSTRAINT setup_verification_receiver_result CHECK (receiver_result IS NULL OR
   jsonb_typeof(receiver_result)='object' AND octet_length(receiver_result::text)<=200000
   AND smtp_result IS NOT NULL AND submission_request IS NOT NULL);
