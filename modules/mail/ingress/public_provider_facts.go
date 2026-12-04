package ingress

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/anas-project/ANAS/modules/mail/cloudflare"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

func sourcePublicRoute(s sourceproof.Scope) Route {
	return Route{Address: s.Address, MailboxID: s.MailboxID, OwnerAnchor: s.OwnerAnchor, ClaimVersion: s.ClaimVersion}
}
func publicRuleName(s sourceproof.Scope) string {
	digest := sha256.Sum256([]byte(s.Address))
	return "ANAS Mail " + s.SourceID + "/" + s.Generation + "/" + hex.EncodeToString(digest[:])
}
func decodePublicRule(raw json.RawMessage) (CloudflareRule, error) {
	var rule CloudflareRule
	fields, err := publicObject(raw, "id", "tag", "name", "enabled", "actions", "matchers", "priority", "source")
	if err != nil || json.Unmarshal(raw, &rule) != nil || !normalizeRule(&rule) {
		return rule, providerUnknown()
	}
	for _, name := range []string{"name", "enabled", "actions", "matchers", "priority", "source"} {
		if _, ok := fields[name]; !ok {
			return rule, providerUnknown()
		}
	}
	var actions, matchers []json.RawMessage
	if json.Unmarshal(fields["actions"], &actions) != nil || actions == nil || len(actions) > 4 ||
		json.Unmarshal(fields["matchers"], &matchers) != nil || matchers == nil || len(matchers) > 8 {
		return rule, providerUnknown()
	}
	for _, item := range actions {
		if _, err := publicObject(item, "type", "value"); err != nil {
			return rule, err
		}
	}
	for _, item := range matchers {
		if _, err := publicObject(item, "type", "field", "value"); err != nil {
			return rule, err
		}
	}
	return rule, nil
}
func publicRuleCouldMatch(rule CloudflareRule, address string) bool {
	if !rule.Enabled {
		return false
	}
	if len(rule.Matchers) == 1 && rule.Matchers[0].Type == "literal" && rule.Matchers[0].Field == "to" {
		return rule.Matchers[0].Value == address
	}
	// Regex, catch-all and compound predicates are not guessed to be disjoint.
	return true
}
func (p *publicProvider) rule(ctx context.Context, source RuntimeSource, scope sourceproof.Scope) (sourceproof.RuleObservation, error) {
	start := time.Now().UTC()
	result := sourceproof.RuleObservation{ID: scope.RuleID, Address: scope.Address}
	ctx, cancel := context.WithTimeout(ctx, publicProviderListTimeout)
	defer cancel()
	fail := func(err error) (sourceproof.RuleObservation, error) {
		result.Fact = providerFailure(start, err)
		return result, err
	}
	if !cloudflareID.MatchString(scope.RuleID) || len(scope.Address) > 90 {
		return fail(publicReadError{"unconfigured", "public-unconfigured"})
	}
	var zone, action, target string
	switch scope.Path {
	case sourceproof.PathWorker:
		if source.Cloudflare == nil {
			return fail(providerUnknown())
		}
		zone, action, target = source.Cloudflare.ZoneID, "worker", source.Cloudflare.Worker
	case sourceproof.PathCloudflareForward:
		if source.CloudflareForward == nil {
			return fail(providerUnknown())
		}
		zone, action = source.CloudflareForward.ZoneID, "forward"
		var err error
		target, err = ForwardTarget(source.ID, source.Generation, sourcePublicRoute(scope), source.CloudflareForward.Domain)
		if err != nil {
			return fail(providerUnknown())
		}
	default:
		return fail(providerUnknown())
	}
	result.Action, result.Target = action, target
	path := "zones/" + zone + "/email/routing/rules"
	rows, err := p.list(ctx, path, source.Credentials.Routing)
	if err != nil {
		return fail(err)
	}
	var selected *CloudflareRule
	for _, raw := range rows {
		rule, err := decodePublicRule(raw)
		if err != nil {
			return fail(err)
		}
		if rule.ID == scope.RuleID {
			copy := rule
			selected = &copy
			continue
		}
		if publicRuleCouldMatch(rule, scope.Address) {
			return fail(providerConflict())
		}
	}
	if selected == nil {
		return fail(publicReadError{"missing", "provider-missing"})
	}
	exact, err := p.get(ctx, path+"/"+scope.RuleID, source.Credentials.Routing, 64<<10)
	if err != nil {
		return fail(err)
	}
	rule, err := decodePublicRule(exact.result)
	if err != nil {
		return fail(err)
	}
	if !reflect.DeepEqual(*selected, rule) || rule.ID != scope.RuleID || !rule.Enabled || rule.Name != publicRuleName(scope) ||
		rule.Source != "api" || rule.Priority != 0 || len(rule.Actions) != 1 || rule.Actions[0].Type != action ||
		len(rule.Actions[0].Value) != 1 || rule.Actions[0].Value[0] != target || len(rule.Matchers) != 1 ||
		rule.Matchers[0].Type != "literal" || rule.Matchers[0].Field != "to" || rule.Matchers[0].Value != scope.Address {
		return fail(providerConflict())
	}
	result.Fact = observedFact(start, time.Now().UTC(), 300)
	return result, nil
}
func (p *publicProvider) destination(ctx context.Context, source RuntimeSource, scope sourceproof.Scope) (sourceproof.DestinationObservation, error) {
	start := time.Now().UTC()
	result := sourceproof.DestinationObservation{ID: scope.DestinationID}
	fail := func(err error) (sourceproof.DestinationObservation, error) {
		result.Fact = providerFailure(start, err)
		return result, err
	}
	if source.CloudflareForward == nil || !cloudflareID.MatchString(scope.DestinationID) {
		return fail(publicReadError{"unconfigured", "public-unconfigured"})
	}
	target, err := ForwardTarget(source.ID, source.Generation, sourcePublicRoute(scope), source.CloudflareForward.Domain)
	if err != nil {
		return fail(providerUnknown())
	}
	result.Address = target
	response, err := p.get(ctx, "accounts/"+source.CloudflareForward.AccountID+"/email/routing/addresses/"+scope.DestinationID, source.Credentials.Destination, 64<<10)
	if err != nil {
		return fail(err)
	}
	fields, err := publicObject(response.result, "id", "tag", "email", "created", "modified", "verified", "status")
	if err != nil {
		return fail(err)
	}
	id, e1 := publicString(fields, "id")
	email, e2 := publicString(fields, "email")
	stamp, e3 := publicString(fields, "verified")
	if e1 != nil || e2 != nil || e3 != nil {
		return fail(providerUnknown())
	}
	status, ok := destinationStatus(fields)
	if !ok || status == "unverified" {
		return fail(providerConflict())
	}
	if id != scope.DestinationID || email != target {
		return fail(providerConflict())
	}
	if _, exists := fields["tag"]; exists {
		tag, err := publicString(fields, "tag")
		if err != nil || tag != "" && tag != id {
			return fail(providerConflict())
		}
	}
	when, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil || when.IsZero() || when.After(time.Now().UTC()) {
		return fail(providerUnknown())
	}
	result.Fact = observedFact(start, time.Now().UTC(), 300)
	return result, nil
}

func mxSetEqual(a, b []sourceproof.MXRecord) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	key := func(rows []sourceproof.MXRecord) []string {
		keys := make([]string, len(rows))
		for i, r := range rows {
			keys[i] = r.Host + "\x00" + strconv.Itoa(int(r.Preference))
		}
		sort.Strings(keys)
		return keys
	}
	return reflect.DeepEqual(key(a), key(b))
}
func publicProviderHost(text string) (string, bool) {
	host := strings.TrimSuffix(text, ".")
	return host, sourceproof.PublicHostname(host)
}
func decodeProviderMX(raw json.RawMessage, domain string, record bool) (sourceproof.MXRecord, bool, error) {
	names := []string{"content", "name", "priority", "ttl", "type"}
	if record {
		names = append(names, "id", "zone_id", "zone_name", "proxiable", "proxied", "settings", "meta", "comment", "tags", "created_on", "modified_on", "comment_modified_on", "tags_modified_on")
	}
	fields, err := publicObject(raw, names...)
	if err != nil {
		return sourceproof.MXRecord{}, false, err
	}
	kind, e1 := publicString(fields, "type")
	name, e2 := publicString(fields, "name")
	content, e3 := publicString(fields, "content")
	if e1 != nil || e2 != nil || e3 != nil {
		return sourceproof.MXRecord{}, false, providerUnknown()
	}
	if kind != "MX" {
		// Email Routing also describes SPF/TXT prerequisites. This layer is
		// explicitly an MX observation, never a claim about SPF/DKIM/DMARC.
		if !record && kind == "TXT" {
			return sourceproof.MXRecord{}, false, nil
		}
		return sourceproof.MXRecord{}, false, providerUnknown()
	}
	host, ok := publicProviderHost(content)
	canonical, valid := publicProviderHost(name)
	priority, e4 := publicInt(fields, "priority")
	ttl, e5 := publicInt(fields, "ttl")
	if !ok || !valid || canonical != domain || e4 != nil || priority < 0 || priority > 65535 || e5 != nil || ttl < 1 || ttl > publicDNSMaxTTL {
		return sourceproof.MXRecord{}, false, providerUnknown()
	}
	if record {
		id, err := publicString(fields, "id")
		if err != nil || !cloudflareID.MatchString(id) {
			return sourceproof.MXRecord{}, false, providerUnknown()
		}
		if _, exists := fields["proxied"]; exists {
			proxied, err := publicBool(fields, "proxied")
			if err != nil || proxied {
				return sourceproof.MXRecord{}, false, providerConflict()
			}
		}
	}
	return sourceproof.MXRecord{Host: host, Preference: uint16(priority), TTL: uint32(ttl)}, true, nil
}
func (p *publicProvider) mx(ctx context.Context, source RuntimeSource, scope sourceproof.Scope) (sourceproof.Fact, []sourceproof.MXRecord, error) {
	start := time.Now().UTC()
	fail := func(err error) (sourceproof.Fact, []sourceproof.MXRecord, error) {
		return providerFailure(start, err), nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, publicProviderListTimeout)
	defer cancel()
	_, domain, ok := strings.Cut(scope.Address, "@")
	var zone string
	if source.Cloudflare != nil {
		zone = source.Cloudflare.ZoneID
	} else if source.CloudflareForward != nil {
		zone = source.CloudflareForward.ZoneID
	}
	if !ok || !cloudflareID.MatchString(zone) {
		return fail(providerUnknown())
	}
	response, err := p.get(ctx, "zones/"+zone, source.Credentials.Observation, 64<<10)
	if err != nil {
		return fail(err)
	}
	fields, err := publicObject(response.result, "id", "name", "status", "paused", "type", "development_mode", "name_servers", "original_name_servers",
		"original_registrar", "original_dnshost", "modified_on", "created_on", "activated_on", "meta", "owner", "account", "tenant", "tenant_unit",
		"permissions", "plan", "betas", "verification_key", "vanity_name_servers", "vanity_name_servers_ips", "cname_suffix")
	if err != nil {
		return fail(err)
	}
	id, e1 := publicString(fields, "id")
	name, e2 := publicString(fields, "name")
	status, e3 := publicString(fields, "status")
	kind, e4 := publicString(fields, "type")
	paused, e5 := publicBool(fields, "paused")
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil || id != zone || !sourceproof.PublicHostname(name) ||
		domain != name && !strings.HasSuffix(domain, "."+name) || status != "active" || kind != "full" || paused {
		return fail(providerConflict())
	}
	expected, err := p.get(ctx, "zones/"+zone+"/email/routing/dns", source.Credentials.Routing, 64<<10)
	if err != nil {
		return fail(err)
	}
	var rawRows []json.RawMessage
	if json.Unmarshal(expected.result, &rawRows) != nil || rawRows == nil || len(rawRows) == 0 || len(rawRows) > 64 {
		return fail(providerUnknown())
	}
	var wanted []sourceproof.MXRecord
	seen := map[string]bool{}
	for _, raw := range rawRows {
		// The no-query Email Routing endpoint returns the verified zone's
		// template. Actual DNS records below remain bound to the Mail domain.
		row, include, err := decodeProviderMX(raw, name, false)
		if err != nil {
			return fail(err)
		}
		if include {
			if seen[row.Host] {
				return fail(providerUnknown())
			}
			seen[row.Host] = true
			wanted = append(wanted, row)
		}
	}
	if len(wanted) == 0 {
		return fail(providerUnknown())
	}
	actual, err := p.list(ctx, "zones/"+zone+"/dns_records?type=MX&name="+url.QueryEscape(domain), source.Credentials.Observation)
	if err != nil {
		return fail(err)
	}
	var observed []sourceproof.MXRecord
	seen = map[string]bool{}
	for _, raw := range actual {
		row, include, err := decodeProviderMX(raw, domain, true)
		if err != nil || !include {
			if err == nil {
				err = providerUnknown()
			}
			return fail(err)
		}
		if seen[row.Host] {
			return fail(providerConflict())
		}
		seen[row.Host] = true
		observed = append(observed, row)
	}
	if !mxSetEqual(wanted, observed) {
		return fail(providerConflict())
	}
	return observedFact(start, time.Now().UTC(), 300), observed, nil
}

func (p *publicProvider) workerMatches(ctx context.Context, source RuntimeSource) error {
	cfg := source.PublicIngress
	response, err := p.get(ctx, "accounts/"+cfg.AccountID+"/workers/workers/"+cfg.WorkerID, source.Credentials.Observation, 64<<10)
	if err != nil {
		return err
	}
	// Current Workers metadata is informational; the immutable ID and name
	// below remain the identity check. Other top-level fields stay rejected.
	fields, err := publicObject(response.result, "id", "name", "created_on", "updated_on", "deployed_on", "logpush", "observability", "references", "subdomain", "tags", "tail_consumers")
	if err != nil {
		return err
	}
	id, e1 := publicString(fields, "id")
	name, e2 := publicString(fields, "name")
	if e1 != nil || e2 != nil || id != cfg.WorkerID || name != source.Cloudflare.Worker {
		return providerConflict()
	}
	return nil
}
func (p *publicProvider) activeVersion(ctx context.Context, source RuntimeSource) (string, error) {
	response, err := p.get(ctx, "accounts/"+source.PublicIngress.AccountID+"/workers/scripts/"+source.Cloudflare.Worker+"/deployments?per_page=100&page=1", source.Credentials.Observation, 256<<10)
	if err != nil {
		return "", err
	}
	info, err := publicObject(response.info, "page", "per_page", "count", "total_pages", "total_count")
	if err != nil {
		return "", err
	}
	pages, e1 := publicInt(info, "total_pages")
	count, e2 := publicInt(info, "total_count")
	if e1 != nil || e2 != nil || pages != 1 || count < 1 || count > 100 {
		return "", providerUnknown()
	}
	fields, err := publicObject(response.result, "deployments")
	if err != nil {
		return "", err
	}
	var rows []json.RawMessage
	if json.Unmarshal(fields["deployments"], &rows) != nil || int64(len(rows)) != count {
		return "", providerUnknown()
	}
	latest := time.Time{}
	var latestVersions []json.RawMessage
	seen := map[string]bool{}
	for _, raw := range rows {
		fields, err := publicObject(raw, "id", "created_on", "versions", "source", "strategy", "author_email", "annotations")
		if err != nil {
			return "", err
		}
		id, e1 := publicString(fields, "id")
		stamp, e2 := publicString(fields, "created_on")
		when, e3 := time.Parse(time.RFC3339Nano, stamp)
		if e1 != nil || e2 != nil || e3 != nil || !idPattern.MatchString(id) || seen[id] || when.IsZero() || when.After(time.Now().UTC()) || when.Equal(latest) {
			return "", providerUnknown()
		}
		seen[id] = true
		var versions []json.RawMessage
		if json.Unmarshal(fields["versions"], &versions) != nil || len(versions) == 0 || len(versions) > 2 {
			return "", providerUnknown()
		}
		if when.After(latest) {
			latest, latestVersions = when, versions
		}
	}
	if len(latestVersions) != 1 {
		return "", providerConflict()
	}
	v, err := publicObject(latestVersions[0], "version_id", "percentage")
	if err != nil {
		return "", err
	}
	value, e1 := publicString(v, "version_id")
	percent, e2 := publicInt(v, "percentage")
	if e1 != nil || e2 != nil || !idPattern.MatchString(value) || percent != 100 {
		return "", providerConflict()
	}
	return value, nil
}
func (p *publicProvider) workerVersion(ctx context.Context, source RuntimeSource, mailOrigin, versionID string) error {
	response, err := p.get(ctx, "accounts/"+source.PublicIngress.AccountID+"/workers/workers/"+source.PublicIngress.WorkerID+"/versions/"+versionID+"?include=modules", source.Credentials.Observation, 2<<20)
	if err != nil {
		return err
	}
	// Current responses include metadata and an optional duplicate env projection.
	// The exact version, modules and canonical bindings remain authoritative.
	fields, err := publicObject(response.result, "id", "main_module", "compatibility_date", "annotations", "modules", "bindings", "metadata", "author_email", "author_id", "created_on", "env", "number", "source", "startup_time_ms", "urls", "usage_model")
	if err != nil {
		return err
	}
	id, e1 := publicString(fields, "id")
	main, e2 := publicString(fields, "main_module")
	compat, e3 := publicString(fields, "compatibility_date")
	if e1 != nil || e2 != nil || e3 != nil || id != versionID || main != "worker.mjs" || compat != "2026-07-01" {
		return providerConflict()
	}
	var modules, bindings []json.RawMessage
	if json.Unmarshal(fields["modules"], &modules) != nil || len(modules) != 2 || json.Unmarshal(fields["bindings"], &bindings) != nil {
		return providerUnknown()
	}
	expectedModules := map[string]string{"worker.mjs": cloudflare.WorkerSource(), "notification.mjs": cloudflare.NotificationSource()}
	for _, raw := range modules {
		m, err := publicObject(raw, "name", "content_type", "content_base64")
		if err != nil {
			return err
		}
		name, e1 := publicString(m, "name")
		kind, e2 := publicString(m, "content_type")
		encoded, e3 := publicString(m, "content_base64")
		expected, ok := expectedModules[name]
		decoded, e4 := base64.StdEncoding.Strict().DecodeString(encoded)
		if !ok || e1 != nil || e2 != nil || e3 != nil || e4 != nil || kind != "application/javascript+module" || string(decoded) != expected {
			return publicReadError{"conflict", "worker-artifact-unconfirmed"}
		}
		delete(expectedModules, name)
	}
	expectedBindings := 8
	if source.Notifications {
		expectedBindings = 10
	}
	if len(bindings) != expectedBindings {
		return providerConflict()
	}
	var env map[string]json.RawMessage
	if raw, present := fields["env"]; present {
		if json.Unmarshal(raw, &env) != nil || len(env) != expectedBindings {
			return providerUnknown()
		}
	}
	domains, _ := json.Marshal(source.Domains)
	plain := map[string]string{"SOURCE_ID": source.ID, "GENERATION": source.Generation, "DOMAINS": string(domains),
		"CAPACITY_BYTES": strconv.FormatInt(source.CapacityBytes, 10), "DELIVERED_DAYS": strconv.Itoa(source.DeliveredDays)}
	if source.Notifications {
		plain["NOTIFY_ORIGIN"] = mailOrigin
	}
	seen := map[string]bool{}
	for _, raw := range bindings {
		b, err := publicObject(raw, "name", "type", "text", "bucket_name")
		if err != nil {
			return err
		}
		name, e1 := publicString(b, "name")
		kind, e2 := publicString(b, "type")
		if e1 != nil || e2 != nil || seen[name] {
			return providerUnknown()
		}
		seen[name] = true
		switch name {
		case "MAIL":
			bucket, err := publicString(b, "bucket_name")
			if err != nil || kind != "r2_bucket" || bucket != source.PublicIngress.Bucket || len(b) != 3 {
				return providerConflict()
			}
		case "READER_TOKEN", "CONTROL_TOKEN", "NOTIFY_TOKEN":
			// Read-only observation never requests, compares or exports secret
			// values. Their presence/type is only one artifact prerequisite.
			if kind != "secret_text" || name == "NOTIFY_TOKEN" && !source.Notifications || len(b) != 2 {
				return providerConflict()
			}
		default:
			value, ok := plain[name]
			text, err := publicString(b, "text")
			if !ok || err != nil || kind != "plain_text" || text != value || len(b) != 3 {
				return providerConflict()
			}
			delete(plain, name)
		}
		if env != nil {
			mirror, err := publicObject(env[name], "type", "text", "bucket_name")
			if err != nil {
				return err
			}
			if len(mirror) != len(b)-1 {
				return providerConflict()
			}
			for key := range b {
				if key == "name" {
					continue
				}
				want, e1 := publicString(b, key)
				got, e2 := publicString(mirror, key)
				if e1 != nil || e2 != nil || got != want {
					return providerConflict()
				}
			}
		}
	}
	if len(expectedModules) != 0 || len(plain) != 0 || !seen["MAIL"] || !seen["READER_TOKEN"] || !seen["CONTROL_TOKEN"] || source.Notifications && !seen["NOTIFY_TOKEN"] {
		return providerConflict()
	}
	return nil
}
func (p *publicProvider) artifact(ctx context.Context, source RuntimeSource, mailOrigin string) (sourceproof.ArtifactObservation, error) {
	start := time.Now().UTC()
	result := sourceproof.ArtifactObservation{WorkerID: source.PublicIngress.WorkerID, Bucket: source.PublicIngress.Bucket, EntryVersion: sourceproof.WorkerEmailVersion}
	fail := func(err error) (sourceproof.ArtifactObservation, error) {
		result.Fact = providerFailure(start, err)
		return result, err
	}
	ctx, cancel := context.WithTimeout(ctx, publicProviderReadTimeout)
	defer cancel()
	if err := p.workerMatches(ctx, source); err != nil {
		return fail(err)
	}
	version, err := p.activeVersion(ctx, source)
	if err != nil {
		return fail(err)
	}
	if err = p.workerVersion(ctx, source, mailOrigin, version); err != nil {
		return fail(err)
	}
	current, err := p.activeVersion(ctx, source)
	if err != nil {
		return fail(err)
	}
	if current != version {
		return fail(providerConflict())
	}
	if err = p.workerMatches(ctx, source); err != nil {
		return fail(err)
	}
	result.VersionID = version
	result.WorkerName = source.Cloudflare.Worker
	result.Fact = observedFact(start, time.Now().UTC(), 300)
	return result, nil
}
