-- A source switch hands one Cloudflare rule over in place: the target source
-- records the same provider rule ID that the old source still records until it
-- closes its public path. A rule ID stays unique within one source.
DROP INDEX mail.forward_rule_provider_id;
CREATE UNIQUE INDEX forward_rule_provider_id ON mail.forward_rule(source_id,rule_id) WHERE rule_id IS NOT NULL;
