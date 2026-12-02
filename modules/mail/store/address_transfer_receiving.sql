-- Original Portal/Mail review and proof identities remain immutable. Only the
-- existing operation receives an explicit current configuration confirmation
-- and its latest independently observed coverage. NULL legacy values authorize
-- no new receiving transfer; exact consumed-proof recovery is unchanged.
ALTER TABLE mail.address_transfer_operation
 ADD COLUMN receiving_base_config_version text CHECK(receiving_base_config_version IS NULL OR receiving_base_config_version~'^[a-f0-9]{64}$'),
 ADD COLUMN receiving_config_version text CHECK(receiving_config_version IS NULL OR receiving_config_version~'^[a-f0-9]{64}$'),
 ADD COLUMN receiving_coverage jsonb CHECK(receiving_coverage IS NULL OR jsonb_typeof(receiving_coverage)='object');
