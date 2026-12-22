package runner

import (
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/configschema"
)

type bundledParameterMetadata struct {
	spec              ParamType
	hasLiteralDefault bool
	inputRequired     bool
	mustResolve       bool
}

type bundledSourceEvidence struct {
	source   configschema.DefaultSource
	evidence string
}

func TestBundledParameterSchemaEvidenceInventory(t *testing.T) {
	inventory := loadBundledParameterMetadata(t)

	if users := inventory["gopeed.users"]; users.inputRequired || !users.hasLiteralDefault {
		t.Error("Gopeed must support first access without an explicit users map")
	}
	minimumOne := 1
	maximumGopeedJSON := 1048576
	maximumGopeedURL := 2048
	maximumGopeedPath := 4096
	maximumGopeedTimeout := 300
	maximumPort := 65535
	minimumDNSLabelLength := 1
	maximumDNSLabelLength := 63
	minimumAccessKeyLength := 3
	maximumCredentialIDLength := 64
	minimumSecretLength := 16
	maximumSecretLength := 128
	zero := 0
	maximumBudgetUSD := 100000
	maximumJobMinutes := 1440
	minimumSweepSeconds := 30
	maximumSweepSeconds := 86400
	maximumImmichJobs := 16
	maximumImmichVideos := 8
	minimumRecentSeconds := 5
	maximumRecentSeconds := 300
	maximumAuditCapacityMB := 1024
	maximumJSONInteger := 9007199254740991
	maximumGroupTeamMapBytes := 65536
	maximumBookkeepingOriginalBytes := 1073740800 // ledger.OriginalByteaLimit, enforced by the bookkeeping Hook and service.
	runtimeListPattern := `^(?:[a-z][a-z0-9_-]{0,31}(?:,[a-z][a-z0-9_-]{0,31})*)?$`
	egressPattern := `^(?:[a-z0-9.*-]{1,253}(?::[0-9]{1,5})?(?:,[a-z0-9.*-]{1,253}(?::[0-9]{1,5})?)*)?$`
	repositoryListPattern := `^(?:[A-Za-z0-9._-]{1,64}/[A-Za-z0-9._-]{1,100}(?:,[A-Za-z0-9._-]{1,64}/[A-Za-z0-9._-]{1,100})*)?$`
	wantConstraints := map[string]configschema.Constraints{
		"hermes.domain_prefix":                 {MinLength: &minimumDNSLabelLength, MaxLength: &maximumDNSLabelLength, Pattern: `^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`},
		"gopeed.domain_prefix":                 {MinLength: &minimumDNSLabelLength, MaxLength: &maximumDNSLabelLength, Pattern: `^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`},
		"gopeed.default_user_policy":           {Format: configschema.FormatJSONObject, MaxLength: &maximumGopeedJSON},
		"gopeed.users":                         {Format: configschema.FormatJSONObject, MaxLength: &maximumGopeedJSON},
		"hermes.service_api_url":               {Pattern: `^https://[^/?#]+/?$`, MaxLength: &maximumGopeedURL},
		"gopeed.service_api_url":               {Pattern: `^https://[^/?#]+/?$`, MaxLength: &maximumGopeedURL},
		"hermes.service_api_workspace":         {Pattern: `^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`},
		"gopeed.service_api_workspace":         {Pattern: `^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`},
		"hermes.service_api_credentials_dir":   {Pattern: `^/[^\r\n]*$`, MaxLength: &maximumGopeedPath},
		"gopeed.service_api_credentials_dir":   {Pattern: `^/[^\r\n]*$`, MaxLength: &maximumGopeedPath},
		"hermes.max_users":                     {Minimum: &minimumOne},
		"hermes.max_running":                   {Minimum: &minimumOne},
		"hermes.idle_seconds":                  {Minimum: &minimumOne},
		"hermes.memory_mib":                    {Minimum: &minimumOne},
		"hermes.controller_mib":                {Minimum: &minimumOne},
		"hermes.budget_mib":                    {Minimum: &minimumOne},
		"hermes.cpu_millis":                    {Minimum: &minimumOne},
		"hermes.revoke_seconds":                {Minimum: &minimumOne},
		"gopeed.max_users":                     {Minimum: &minimumOne},
		"gopeed.max_running_users":             {Minimum: &minimumOne},
		"gopeed.idle_timeout_seconds":          {Minimum: &minimumOne},
		"gopeed.startup_timeout_seconds":       {Minimum: &minimumOne, Maximum: &maximumGopeedTimeout},
		"gopeed.stop_timeout_seconds":          {Minimum: &minimumOne, Maximum: &maximumGopeedTimeout},
		"gopeed.revocation_max_seconds":        {Minimum: &minimumOne},
		"gopeed.runtime_memory_budget_bytes":   {Minimum: &minimumOne},
		"gopeed.controller_memory_limit_bytes": {Minimum: &minimumOne},
		"gopeed.global_file_serve_bps":         {Minimum: &zero},
		"gopeed.min_free_bytes":                {Minimum: &minimumOne},

		"global.temp_path": {Pattern: `^/`},
		// Every one of these lists is empty by default and only has to be
		// populated once ai_agent.enabled is on; the hook is what refuses to
		// apply an enabled deployment with an empty list.
		"ai_agent.agent_runtimes":             {Pattern: runtimeListPattern},
		"ai_agent.agent_runtime_images":       {Format: configschema.FormatJSONObject},
		"ai_agent.daily_budget_usd":           {Minimum: &zero, Maximum: &maximumBudgetUSD},
		"ai_agent.domain_prefix":              {MinLength: &minimumDNSLabelLength, MaxLength: &maximumDNSLabelLength, Pattern: `^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`},
		"ai_agent.egress_allowlist":           {Pattern: egressPattern},
		"ai_agent.job_wallclock_minutes":      {Minimum: &minimumOne, Maximum: &maximumJobMinutes},
		"ai_agent.reconcile_interval_seconds": {Minimum: &minimumSweepSeconds, Maximum: &maximumSweepSeconds},
		"ai_agent.repository_allowlist":       {Pattern: repositoryListPattern},
		"bookkeeping.domain_prefix":           {MinLength: &minimumDNSLabelLength, MaxLength: &maximumDNSLabelLength, Pattern: `^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`},
		"bookkeeping.max_original_bytes":      {Minimum: &minimumOne, Maximum: &maximumBookkeepingOriginalBytes},
		"forgejo.actions_runner_image":        {Format: configschema.FormatJSONObject},
		"forgejo.oidc_group_team_map":         {Format: configschema.FormatJSONObject, MaxLength: &maximumGroupTeamMapBytes},
		"forgejo.domain_prefix":               {MinLength: &minimumDNSLabelLength, MaxLength: &maximumDNSLabelLength, Pattern: `^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`},
		"forgejo.ssh_port":                    {Minimum: &minimumOne, Maximum: &maximumPort},
		"global.base_domain":                  {Format: configschema.FormatDNSName},
		"global.timezone":                     {Format: configschema.FormatIANATimezone},
		"global.default_language":             {Format: configschema.FormatLanguageTag},
		"global.default_locale":               {Format: configschema.FormatLocale},
		"global.host_ip":                      {Format: configschema.FormatIPv4},
		"global.host_lan_ip":                  {Format: configschema.FormatIPv4},
		"global.host_lan_bridge_ip":           {Format: configschema.FormatIPv4},
		"eturnal.port":                        {Minimum: &minimumOne, Maximum: &maximumPort},
		"immich.domain_prefix":                {MinLength: &minimumDNSLabelLength, MaxLength: &maximumDNSLabelLength, Pattern: `^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`},
		"immich.job_concurrency":              {Minimum: &minimumOne, Maximum: &maximumImmichJobs},
		"immich.video_concurrency":            {Minimum: &minimumOne, Maximum: &maximumImmichVideos},
		// Empty is inside the pattern because the parameter ships empty; the
		// incus hook is what refuses to apply until it is actually set.
		"incus.endpoint":     {Pattern: `^https://[A-Za-z0-9.:_-]+$`},
		"incus.storage_pool": {Pattern: `^[a-zA-Z0-9][a-zA-Z0-9._-]{0,62}$`},
		// Character set only; the incus hook parses each CIDR and refuses
		// default, loopback, link-local and multicast ranges.
		"incus.lan_extra_subnets":           {Pattern: `^[0-9A-Fa-f:./, ]*$`},
		"meshcentral.mps_port":              {Minimum: &minimumOne, Maximum: &maximumPort},
		"mail.ingress_capacity_bytes":       {Minimum: &zero, Maximum: &maximumJSONInteger},
		"oauth2_proxy.console_proxy_port":   {Minimum: &minimumOne, Maximum: &maximumPort},
		"traefik.base_port":                 {Minimum: &minimumOne, Maximum: &maximumPort},
		"user_portal.recent_window_seconds": {Minimum: &minimumRecentSeconds, Maximum: &maximumRecentSeconds},
		"user_portal.audit_capacity_mb":     {Minimum: &minimumOne, Maximum: &maximumAuditCapacityMB},
		"versitygw.domain_prefix":           {MinLength: &minimumDNSLabelLength, MaxLength: &maximumDNSLabelLength, Pattern: `^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`},
		"versitygw.region":                  {MinLength: &minimumDNSLabelLength, MaxLength: &maximumCredentialIDLength, Pattern: `^[A-Za-z0-9][A-Za-z0-9._-]*$`},
		"versitygw.root_access_key":         {MinLength: &minimumAccessKeyLength, MaxLength: &maximumCredentialIDLength, Pattern: `^[A-Za-z0-9._-]+$`},
		"versitygw.root_secret_key":         {MinLength: &minimumSecretLength, MaxLength: &maximumSecretLength},
		"samba_dc.max_log_size":             {Minimum: &minimumOne},
		"samba_dc.domain":                   {Format: configschema.FormatDNSName},
		"samba_dc.mail_domain":              {Format: configschema.FormatDNSName},
		"vikunja.domain_prefix":             {MinLength: &minimumDNSLabelLength, MaxLength: &maximumDNSLabelLength, Pattern: `^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`},
	}
	gotConstraints := map[string]configschema.Constraints{}
	for path, metadata := range inventory {
		if constraintsDeclared(metadata.spec.Constraints) {
			gotConstraints[path] = metadata.spec.Constraints
		}
	}
	if !reflect.DeepEqual(gotConstraints, wantConstraints) {
		t.Fatalf("constraint inventory mismatch\n got: %s\nwant: %s", formatConstraintInventory(gotConstraints), formatConstraintInventory(wantConstraints))
	}

	// Each entry names the implementation that supplies an omitted value. The
	// exact map prevents a generic schema from drifting into unsupported claims
	// merely because another parameter has a similar name.
	wantSources := map[string]bundledSourceEvidence{
		"incus.image_architecture":            {configschema.DefaultSourceHost, "incus fixed host bundle or explicit remote configuration"},
		"incus.endpoint":                      {configschema.DefaultSourceHost, "incus fixed host bundle or explicit remote configuration"},
		"incus.server_certificate_b64":        {configschema.DefaultSourceHost, "incus fixed host bundle or explicit remote configuration"},
		"incus.admin_certificate_b64":         {configschema.DefaultSourceHost, "incus fixed host bundle or explicit remote configuration"},
		"incus.admin_key_b64":                 {configschema.DefaultSourceHost, "incus fixed host bundle or explicit remote configuration"},
		"incus.storage_pool":                  {configschema.DefaultSourceRuntime, "incus calculate"},
		"global.timezone":                     {configschema.DefaultSourceHost, "globalSchema.defaultValues"},
		"global.default_language":             {configschema.DefaultSourceHost, "globalSchema.defaultValues"},
		"global.default_locale":               {configschema.DefaultSourceHost, "globalSchema.defaultValues"},
		"global.host_ip":                      {configschema.DefaultSourceRuntime, "app.applyHostNetwork"},
		"global.host_lan_ip":                  {configschema.DefaultSourceRuntime, "app.applyMacvlanPlan"},
		"global.host_lan_bridge_ip":           {configschema.DefaultSourceRuntime, "app.applyMacvlanPlan"},
		"ai_agent.language":                   {configschema.DefaultSourceInherited, "ai_agent calculate"},
		"collabora.admin_password":            {configschema.DefaultSourceGenerated, "ensureCollaboraPassword"},
		"forgejo.language":                    {configschema.DefaultSourceInherited, "forgejo calculate"},
		"lam.admin_password":                  {configschema.DefaultSourceGenerated, "ensureLAMPassword"},
		"lam.language":                        {configschema.DefaultSourceInherited, "calcLAM"},
		"mail.language":                       {configschema.DefaultSourceInherited, "mail deploymentSettings"},
		"mariadb.root_password":               {configschema.DefaultSourceGenerated, "calcMariaDB"},
		"nextcloud.language":                  {configschema.DefaultSourceInherited, "nextcloud calculate"},
		"nextcloud.locale":                    {configschema.DefaultSourceInherited, "nextcloud calculate"},
		"postgres.password":                   {configschema.DefaultSourceGenerated, "calcPostgres"},
		"samba_dc.domain":                     {configschema.DefaultSourceInherited, "validateDomainDNSConfig/calcSambaDC"},
		"samba_dc.mail_domain":                {configschema.DefaultSourceInherited, "calcSambaDC"},
		"samba_dc.realm":                      {configschema.DefaultSourceInherited, "calcSambaDC"},
		"samba_dc.netbios_name":               {configschema.DefaultSourceRuntime, "calcSambaDC"},
		"samba_dc.admin_password":             {configschema.DefaultSourceGenerated, "calcSambaDC"},
		"samba_dc.administrator_password":     {configschema.DefaultSourceGenerated, "calcSambaDC"},
		"samba_dc.ldap_bind_password":         {configschema.DefaultSourceGenerated, "calcSambaDC"},
		"samba_dc.password_bind_password":     {configschema.DefaultSourceGenerated, "calcSambaDC"},
		"samba_dc.anchor_bind_password":       {configschema.DefaultSourceGenerated, "calcSambaDC"},
		"samba_dc.mail_creator_bind_password": {configschema.DefaultSourceGenerated, "calculateMailDirectory when enabled"},
		"samba_dc.mail_address_bind_password": {configschema.DefaultSourceGenerated, "calculateMailDirectory when enabled"},
		"vikunja.language":                    {configschema.DefaultSourceInherited, "vikunja calculate"},
		"user_portal.language":                {configschema.DefaultSourceInherited, "user_portal calculate"},
		"versitygw.root_secret_key":           {configschema.DefaultSourceGenerated, "versitygw calculate"},
	}

	validSources := map[configschema.DefaultSource]bool{}
	for _, source := range configschema.SupportedDefaultSources() {
		validSources[source] = true
	}
	gotSources := map[string]bundledSourceEvidence{}
	for path, metadata := range inventory {
		if metadata.spec.DefaultSource == "" {
			continue
		}
		if !validSources[metadata.spec.DefaultSource] {
			t.Errorf("%s has unsupported default_source %q", path, metadata.spec.DefaultSource)
		}
		want, ok := wantSources[path]
		if !ok {
			gotSources[path] = bundledSourceEvidence{source: metadata.spec.DefaultSource}
			continue
		}
		if strings.TrimSpace(want.evidence) == "" {
			t.Errorf("%s has no implementation evidence", path)
		}
		if metadata.hasLiteralDefault {
			t.Errorf("%s has both a literal default and non-literal default_source %q", path, metadata.spec.DefaultSource)
		}
		gotSources[path] = bundledSourceEvidence{source: metadata.spec.DefaultSource, evidence: want.evidence}
	}
	if !reflect.DeepEqual(gotSources, wantSources) {
		t.Fatalf("default_source inventory mismatch\n got: %s\nwant: %s", formatSourceInventory(gotSources), formatSourceInventory(wantSources))
	}

	wantInputRequired := map[string]bool{
		"hermes.revoke_seconds":                true,
		"hermes.cpu_millis":                    true,
		"hermes.budget_mib":                    true,
		"hermes.controller_mib":                true,
		"hermes.memory_mib":                    true,
		"hermes.max_running":                   true,
		"hermes.max_users":                     true,
		"hermes.service_api_credentials_dir":   true,
		"hermes.service_api_workspace":         true,
		"hermes.service_api_url":               true,
		"gopeed.max_users":                     true,
		"gopeed.max_running_users":             true,
		"gopeed.revocation_max_seconds":        true,
		"gopeed.runtime_memory_budget_bytes":   true,
		"gopeed.controller_memory_limit_bytes": true,
		"gopeed.global_file_serve_bps":         true,
		"gopeed.min_free_bytes":                true,
		"gopeed.default_user_policy":           true,
		"gopeed.service_api_url":               true,
		"gopeed.service_api_workspace":         true,
		"gopeed.service_api_credentials_dir":   true,

		"global.base_domain": true,
		"global.email":       true,
	}
	wantMustResolveOnly := map[string]bool{
		"user_portal.language":            true,
		"incus.storage_pool":              true,
		"ai_agent.language":               true,
		"global.timezone":                 true,
		"global.default_language":         true,
		"global.default_locale":           true,
		"global.host_ip":                  true,
		"collabora.admin_password":        true,
		"ddns_go.dns_provider":            true,
		"ddns_updater.dns_provider":       true,
		"forgejo.language":                true,
		"lam.admin_password":              true,
		"lam.language":                    true,
		"mail.language":                   true,
		"mariadb.root_password":           true,
		"nextcloud.language":              true,
		"nextcloud.locale":                true,
		"postgres.password":               true,
		"samba_dc.domain":                 true,
		"samba_dc.mail_domain":            true,
		"samba_dc.realm":                  true,
		"samba_dc.netbios_name":           true,
		"samba_dc.admin_password":         true,
		"samba_dc.administrator_password": true,
		"samba_dc.ldap_bind_password":     true,
		"samba_dc.password_bind_password": true,
		"samba_dc.anchor_bind_password":   true,
		"vikunja.language":                true,
		"versitygw.root_secret_key":       true,
		"incus.image_architecture":        true,
		"incus.endpoint":                  true,
		"incus.server_certificate_b64":    true,
		"incus.admin_certificate_b64":     true,
		"incus.admin_key_b64":             true,
	}
	gotInputRequired := map[string]bool{}
	gotMustResolveOnly := map[string]bool{}
	// must_resolve parameters that no ANAS code computes. The first two are
	// demanded by their hook only when a provider is actually used; the incus
	// credentials describe a daemon ANAS does not own, so there is nothing to
	// generate or inherit them from and the incus hook refuses to apply until
	// an operator supplies all four.
	conditionalSources := map[string]bool{
		"ddns_go.dns_provider":         true,
		"ddns_updater.dns_provider":    true,
		"incus.image_architecture":     true,
		"incus.endpoint":               true,
		"incus.server_certificate_b64": true,
		"incus.admin_certificate_b64":  true,
		"incus.admin_key_b64":          true,
	}
	for path, metadata := range inventory {
		if metadata.inputRequired {
			gotInputRequired[path] = true
			if !metadata.mustResolve {
				t.Errorf("input-required parameter %s is not in the runtime must-resolve union", path)
			}
		}
		if metadata.mustResolve && !metadata.inputRequired {
			gotMustResolveOnly[path] = true
			if metadata.spec.DefaultSource == "" && !conditionalSources[path] {
				t.Errorf("must_resolve-only parameter %s has no evidenced default_source", path)
			}
		}
	}
	if !reflect.DeepEqual(gotInputRequired, wantInputRequired) {
		t.Errorf("input-required inventory = %s, want %s", formatPathSet(gotInputRequired), formatPathSet(wantInputRequired))
	}
	if !reflect.DeepEqual(gotMustResolveOnly, wantMustResolveOnly) {
		t.Errorf("must_resolve-only inventory = %s, want %s", formatPathSet(gotMustResolveOnly), formatPathSet(wantMustResolveOnly))
	}
}

func TestBundledParameterConstraintBoundaries(t *testing.T) {
	inventory := loadBundledParameterMetadata(t)

	for _, path := range []string{"eturnal.port", "forgejo.ssh_port", "meshcentral.mps_port", "oauth2_proxy.console_proxy_port", "traefik.base_port"} {
		spec := inventory[path].spec
		for _, value := range []string{"1", "65535"} {
			if err := spec.Validate(value); err != nil {
				t.Errorf("%s rejected boundary %s: %v", path, value, err)
			}
		}
		for _, value := range []string{"0", "65536"} {
			if err := spec.Validate(value); err == nil {
				t.Errorf("%s accepted out-of-range value %s", path, value)
			}
		}
	}

	maxLogSize := inventory["samba_dc.max_log_size"].spec
	if err := maxLogSize.Validate("1"); err != nil {
		t.Errorf("samba_dc.max_log_size rejected minimum 1: %v", err)
	}
	if err := maxLogSize.Validate("0"); err == nil {
		t.Error("samba_dc.max_log_size accepted 0, which disables Samba's reopen-after-rename behavior")
	}

	for _, path := range []string{"forgejo.domain_prefix", "versitygw.domain_prefix", "vikunja.domain_prefix"} {
		domainPrefix := inventory[path].spec
		for _, value := range []string{"a", "tasks", "task-board", strings.Repeat("a", 63)} {
			if err := domainPrefix.Validate(value); err != nil {
				t.Errorf("%s rejected %q: %v", path, value, err)
			}
		}
		for _, value := range []string{"", "Tasks", "-tasks", "tasks-", "task_board", strings.Repeat("a", 64)} {
			if err := domainPrefix.Validate(value); err == nil {
				t.Errorf("%s accepted invalid value %q", path, value)
			}
		}
	}

	region := inventory["versitygw.region"].spec
	for _, value := range []string{"us-east-1", "garage.local", "R1_custom"} {
		if err := region.Validate(value); err != nil {
			t.Errorf("versitygw.region rejected %q: %v", value, err)
		}
	}
	for _, value := range []string{"", "region/name", strings.Repeat("a", 65)} {
		if err := region.Validate(value); err == nil {
			t.Errorf("versitygw.region accepted invalid value %q", value)
		}
	}

	accessKey := inventory["versitygw.root_access_key"].spec
	for _, value := range []string{"ANASROOT", "key_01", "abc"} {
		if err := accessKey.Validate(value); err != nil {
			t.Errorf("versitygw.root_access_key rejected %q: %v", value, err)
		}
	}
	for _, value := range []string{"ab", "key with spaces", strings.Repeat("a", 65)} {
		if err := accessKey.Validate(value); err == nil {
			t.Errorf("versitygw.root_access_key accepted invalid value %q", value)
		}
	}

	secret := inventory["versitygw.root_secret_key"].spec
	if err := secret.Validate(strings.Repeat("s", 16)); err != nil {
		t.Errorf("versitygw.root_secret_key rejected its minimum length: %v", err)
	}
	for _, value := range []string{strings.Repeat("s", 15), strings.Repeat("s", 129)} {
		if err := secret.Validate(value); err == nil {
			t.Errorf("versitygw.root_secret_key accepted invalid length %d", len(value))
		}
	}
}

func loadBundledParameterMetadata(t *testing.T) map[string]bundledParameterMetadata {
	t.Helper()
	reg, err := loadRegistry("../..")
	if err != nil {
		t.Fatal(err)
	}

	out := map[string]bundledParameterMetadata{}
	for _, parameter := range globalConfig.Parameters {
		envKey := parameterEnvKey(globalModuleName, parameter, reg)
		_, hasDefault := globalConfig.Defaults[envKey]
		out[globalModuleName+"."+parameter] = bundledParameterMetadata{
			spec:              globalConfig.Types[parameter],
			hasLiteralDefault: hasDefault,
			inputRequired:     contains(globalConfig.InputRequired, envKey),
			mustResolve:       parameterMustResolve(globalModuleName, parameter, reg),
		}
	}
	for name, module := range reg {
		for _, parameter := range module.Parameters {
			envKey := parameterEnvKey(name, parameter, reg)
			_, hasDefault := module.Defaults[envKey]
			out[name+"."+parameter] = bundledParameterMetadata{
				spec:              module.Types[parameter],
				hasLiteralDefault: hasDefault,
				inputRequired:     contains(module.InputRequired, envKey),
				mustResolve:       parameterMustResolve(module.Name, parameter, reg),
			}
		}
	}
	return out
}

func constraintsDeclared(constraints configschema.Constraints) bool {
	return constraints.Minimum != nil || constraints.Maximum != nil ||
		constraints.MinLength != nil || constraints.MaxLength != nil ||
		constraints.Pattern != "" || constraints.Format != ""
}

func formatConstraintInventory(in map[string]configschema.Constraints) string {
	paths := make([]string, 0, len(in))
	for path := range in {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	parts := make([]string, 0, len(paths))
	for _, path := range paths {
		parts = append(parts, path+"="+formatConstraints(in[path]))
	}
	return strings.Join(parts, ", ")
}

func formatConstraints(constraints configschema.Constraints) string {
	parts := []string{}
	if constraints.Minimum != nil {
		parts = append(parts, "minimum:"+strconv.Itoa(*constraints.Minimum))
	}
	if constraints.Maximum != nil {
		parts = append(parts, "maximum:"+strconv.Itoa(*constraints.Maximum))
	}
	if constraints.MinLength != nil {
		parts = append(parts, "min_length:"+strconv.Itoa(*constraints.MinLength))
	}
	if constraints.MaxLength != nil {
		parts = append(parts, "max_length:"+strconv.Itoa(*constraints.MaxLength))
	}
	if constraints.Pattern != "" {
		parts = append(parts, "pattern:"+constraints.Pattern)
	}
	if constraints.Format != "" {
		parts = append(parts, "format:"+constraints.Format)
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func formatSourceInventory(in map[string]bundledSourceEvidence) string {
	paths := make([]string, 0, len(in))
	for path := range in {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	parts := make([]string, 0, len(paths))
	for _, path := range paths {
		parts = append(parts, path+"="+string(in[path].source))
	}
	return strings.Join(parts, ", ")
}

func formatPathSet(in map[string]bool) string {
	paths := make([]string, 0, len(in))
	for path := range in {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return strings.Join(paths, ", ")
}
