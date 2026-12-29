package runner

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/anas-project/ANAS/internal/config"
)

// Extensions belong to their Provider release and survive removal of a request.
// Protect every changed PostgreSQL Provider, including after all its consumers
// were removed. The manifest cannot prove its data has no retained extensions.
// The one exception is a package that differs only in harmless environment
// values, see postgresPackageChangeHarmless. An empty base disables it.
func postgresMaintenanceProviders(base string, current, target *deploymentManifest) map[string]bool {
	out := map[string]bool{}
	if current == nil || target == nil {
		return out
	}
	for _, manifest := range []*deploymentManifest{current, target} {
		for provider := range deploymentPostgresProviders(manifest) {
			from, existed := current.Modules[provider]
			to, remains := target.Modules[provider]
			if existed && remains && (from.RenderDigest == "" || to.RenderDigest == "" || from.RenderDigest != to.RenderDigest || from.Version != to.Version || from.Revision != to.Revision) &&
				!postgresPackageChangeHarmless(base, current, target, provider) {
				out[provider] = true
			}
		}
	}
	return out
}

// postgresHarmlessEnvKeys may change without PostgreSQL maintenance. Every key
// needs a reason why an existing data directory cannot notice it.
//
//   - TZ: PostgreSQL takes its time zone settings from postgresql.conf, which
//     initdb wrote once. The container variable only affects the entrypoint and
//     command line tools, never stored data, extensions or the server binary.
//   - ANAS_FORWARD_AUTH_MIDDLEWARE: only names the Traefik middleware in a label
//     of the Adminer container. The database container receives it through
//     env_file, but neither its entrypoint nor PostgreSQL reads it.
//   - POSTGRES_ADMINER_URL: only the console link to Adminer, built from its
//     domain and the Traefik port. No Compose field uses it, and the database
//     entrypoint drops every POSTGRES_ variable before starting the server.
var postgresHarmlessEnvKeys = map[string]bool{
	"TZ":                           true,
	"ANAS_FORWARD_AUTH_MIDDLEWARE": true,
	"POSTGRES_ADMINER_URL":         true,
}

// postgresPackageChangeHarmless compares the two frozen packages on disk. It
// answers true only when the release is the same, neither deployment rebuilt
// images (a rebuild can put another binary behind the same tag), both packages
// still match their recorded digest, and nothing but allowlisted .env values
// differs. Anything it cannot establish counts as maintenance.
func postgresPackageChangeHarmless(base string, current, target *deploymentManifest, provider string) bool {
	from, to := current.Modules[provider], target.Modules[provider]
	if base == "" || from.Version != to.Version || from.Revision != to.Revision || current.ImagesBuilt || target.ImagesBuilt {
		return false
	}
	digests := [2]string{}
	for i, manifest := range []*deploymentManifest{current, target} {
		module := manifest.Modules[provider]
		root, dir := modulePackageDir(base, manifest, provider)
		recorded, err := normalizedModuleDigest(dir, root)
		if err != nil || module.RenderDigest == "" || recorded != module.RenderDigest {
			return false
		}
		if digests[i], err = normalizedModuleDigestIgnoring(dir, root, postgresHarmlessEnvKeys); err != nil {
			return false
		}
	}
	return digests[0] == digests[1]
}

// modulePackageDir locates a Module's rendered package and the deployment that
// owns it, which is an earlier one when the Module did not change since.
func modulePackageDir(base string, manifest *deploymentManifest, name string) (string, string) {
	artifact := manifest.Modules[name].ArtifactDeployment
	if artifact == "" {
		artifact = manifest.ID
	}
	root := deploymentArtifactDir(base, artifact)
	return root, filepath.Join(root, "modules", name)
}

func deploymentPostgresProviders(manifest *deploymentManifest) map[string]bool {
	providers := map[string]bool{}
	if manifest == nil {
		return providers
	}
	for name, module := range manifest.Modules {
		for _, provider := range module.Providers {
			if provider.Name == "relational_database" && provider.Interface == "postgres" {
				providers[name] = true
			}
		}
	}
	for _, resource := range manifest.Resources {
		if resource.Contract == "relational_database" && resource.Interface == "postgres" {
			providers[resource.Provider] = true
		}
	}
	return providers
}

// Removing a Provider leaves its shared data behind. The current manifest can
// no longer qualify that data against a reintroduced binary, including when the
// module has a new name. Use existing resource records and deployment history;
// absence from current is never proof of a fresh PG data directory. The one
// exception is retrying a failed first deployment on its own data. Restoring an
// ANAS point with the Provider and matching images establishes an active PG
// manifest again, so ordinary starts and later controlled upgrades remain valid.
func postgresProviderReadditionAllowed(base string, active *activeDeploymentState, current, target *deploymentManifest) error {
	currentProviders := deploymentPostgresProviders(current)
	added := []string{}
	for name := range deploymentPostgresProviders(target) {
		if !currentProviders[name] {
			added = append(added, name)
		}
	}
	if len(added) == 0 {
		return nil
	}
	sort.Strings(added)
	blocked := func(source string) error {
		return preconditionErrorf("postgres_restore_required", "PostgreSQL provider %s cannot be added over unqualified retained shared data (%s); restore an ANAS recovery point containing its matching data and provider images before starting it", strings.Join(added, ","), source)
	}
	if len(currentProviders) > 0 {
		return blocked("an existing PostgreSQL provider does not prove the added provider has an empty data directory")
	}
	entries, err := os.ReadDir(filepath.Join(base, "state", "resources"))
	if err != nil && !os.IsNotExist(err) {
		return blocked("resource records are unreadable")
	}
	recorded := []resourceState{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yml") {
			continue
		}
		var state resourceState
		if err := readYAML(filepath.Join(base, "state", "resources", entry.Name()), &state); err != nil || state.APIVersion != resourceStateAPIVersion {
			return blocked("resource history cannot be qualified")
		}
		if state.Contract == "relational_database" && state.Interface == "postgres" {
			recorded = append(recorded, state)
		}
	}
	if len(recorded) > 0 {
		first := recorded[0].Consumer + "." + recorded[0].ResourceID
		if active != nil && active.ActiveDeployment != "" || workspaceSettingsApplied(workspaceOf(base)) {
			return blocked("PostgreSQL resource " + first + " remains recorded")
		}
		// Nothing was ever active, so no recovery point can exist. Failed first
		// attempts may still be retried on the data they wrote themselves.
		if err := postgresFirstAttemptRetryAllowed(base, target, added, recorded); err != nil {
			return preconditionErrorf("postgres_restore_required", "PostgreSQL resource %s was recorded before any deployment succeeded, and its data cannot be matched to a failed first deployment: %v", first, err)
		}
	}
	if active != nil {
		for _, id := range active.PreviousDeployments {
			if err := validateDeploymentID(id); err != nil {
				return blocked("deployment history cannot be qualified")
			}
			previous, err := loadDeploymentManifest(deploymentArtifactDir(base, id))
			if err != nil {
				return blocked("previous deployment " + id + " is unavailable")
			}
			if len(deploymentPostgresProviders(previous)) > 0 {
				return blocked("previous PostgreSQL deployment " + id)
			}
		}
	}
	return nil
}

// postgresFirstAttemptRetryAllowed accepts PostgreSQL data only when failed
// first attempts account for every recorded resource and the candidate runs the
// same Provider at the same major version, no older than any attempt. An
// attempt is marked failed only after passing the admission check itself. The
// Provider still inspects extensions read-only before consumers start.
func postgresFirstAttemptRetryAllowed(base string, target *deploymentManifest, added []string, recorded []resourceState) error {
	attempts, err := failedFirstAttempts(base)
	if err != nil {
		return err
	}
	attempted, declared := map[string]bool{}, map[string]bool{}
	for _, attempt := range attempts {
		providers := map[string]bool{}
		for name := range deploymentPostgresProviders(attempt) {
			attempted[name] = true
			if _, remains := target.Modules[name]; remains {
				providers[name] = true
			}
		}
		if err := postgresMaintenanceTransitionAllowed(attempt, target, providers); err != nil {
			return fmt.Errorf("failed deployment %s used a newer or different major PostgreSQL release", attempt.ID)
		}
		for _, resource := range attempt.Resources {
			if resource.Contract == "relational_database" && resource.Interface == "postgres" {
				declared[resource.Provider+"/"+resource.Consumer+"/"+resource.ID] = true
			}
		}
	}
	for _, name := range added {
		if !attempted[name] {
			return fmt.Errorf("no failed deployment used PostgreSQL provider %s", name)
		}
	}
	for _, state := range recorded {
		if !declared[state.Provider+"/"+state.Consumer+"/"+state.ResourceID] {
			return fmt.Errorf("no failed deployment declared %s.%s", state.Consumer, state.ResourceID)
		}
	}
	return nil
}

func postgresMaintenanceConsumers(current, target *deploymentManifest, providers map[string]bool) []string {
	seen := map[string]bool{}
	for _, manifest := range []*deploymentManifest{current, target} {
		if manifest == nil {
			continue
		}
		for _, resource := range manifest.Resources {
			if resource.Contract == "relational_database" && providers[resource.Provider] {
				seen[resource.Consumer] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func postgresMaintenanceTransitionAllowed(current, target *deploymentManifest, providers map[string]bool) error {
	for provider := range providers {
		from, fromErr := parseSemver(current.Modules[provider].Version)
		to, toErr := parseSemver(target.Modules[provider].Version)
		if fromErr != nil || toErr != nil || from.Major() != to.Major() || to.LessThan(from) || (to.Equal(from) && target.Modules[provider].Revision < current.Modules[provider].Revision) {
			return preconditionErrorf("postgres_restore_required", "PostgreSQL provider %s major migration or downgrade requires an ANAS matching-data restore; an older image cannot open the current data", provider)
		}
		if target.CreatedAt != "" && current.CreatedAt != "" && target.CreatedAt < current.CreatedAt {
			return preconditionErrorf("postgres_restore_required", "an older PostgreSQL artifact cannot open current extension data; restore its ANAS recovery point")
		}
	}
	return nil
}

func verifyPostgresMaintenanceRecoveryPoint(base, from, to string) error {
	all, err := listSnapshots(workspaceOf(base))
	if err != nil {
		return err
	}
	for _, snapshot := range all {
		if snapshot.Complete && snapshot.FromDeployment == from && snapshot.ToDeployment == to && snapshot.capturedTree(snapshotTreeData) && len(verifySnapshot(workspaceOf(base), snapshot)) == 0 && verifyRequiredSnapshotImages(snapshotRoot(workspaceOf(base), snapshot.ID)) == nil {
			return nil
		}
	}
	return preconditionErrorf("postgres_recovery_point_required", "the ANAS recovery point for %s -> %s is missing or incomplete; restore verified data before continuing maintenance", from, to)
}

// Keep the uncertain-data guard in the existing deployment failure record. It
// survives a crash; only retrying the exact frozen candidate or restoring an
// ANAS recovery point can cross it. No background maintenance state is added.
func postgresMaintenancePending(base, activeID string) (string, error) {
	guards, err := dataRestoreGuards(base)
	if err != nil {
		return "", err
	}
	if len(guards) != 0 {
		source, _ := guards[0].FailureDetail[dataRestoreGuardKey].(string)
		return "restore:" + source, nil
	}
	if activeID == "" {
		return "", nil
	}
	state, err := loadDeploymentState(base, activeID)
	if err != nil {
		return "", err
	}
	target, _ := state.FailureDetail[postgresMaintenanceTargetKey].(string)
	return target, nil
}

func postgresMaintenanceBlocked(target string) error {
	if strings.HasPrefix(target, "restore:") {
		return preconditionErrorf("data_restore_incomplete", "ANAS data restoration is incomplete; retry or complete the matching snapshot/backup restore before starting or applying a deployment")
	}
	return preconditionErrorf("postgres_recovery_required", "PostgreSQL maintenance may have changed shared data; retry frozen deployment %s or restore its ANAS recovery point before starting another artifact", target)
}

const (
	postgresMaintenanceTargetKey     = "postgres_maintenance_target"
	postgresMaintenanceIntentFailure = "PostgreSQL maintenance requires qualification before consumers resume"
)

func recordPostgresMaintenanceIntent(base string, active *activeDeploymentState, target string) error {
	state, err := loadDeploymentState(base, active.ActiveDeployment)
	if err != nil {
		return err
	}
	state.Failure = postgresMaintenanceIntentFailure
	state.FailureDetail = map[string]any{
		postgresMaintenanceTargetKey: target,
		"primary":                    map[string]any{"code": "postgres_recovery_required", "message": state.Failure},
	}
	if err := saveDeploymentState(base, state); err != nil {
		return err
	}
	active.RuntimeStatus = "stopped"
	return saveActiveState(base, active)
}

// clearCompletedPostgresMaintenance removes intents whose target was activated
// and verified. Call it only after the active selection and the target's state
// are saved: until then the intent is what blocks the previous artifact. It
// looks at every replaced deployment, so records left by an interrupted cleanup
// or an earlier version go away too. Other failure details stay.
func clearCompletedPostgresMaintenance(base, activeID string) error {
	states, err := listDeploymentStates(base)
	if err != nil {
		return err
	}
	verified := map[string]bool{}
	for _, state := range states {
		verified[state.ID] = state.VerifiedAt != ""
	}
	for _, state := range states {
		target, _ := state.FailureDetail[postgresMaintenanceTargetKey].(string)
		if state.ID == activeID || !verified[target] {
			continue
		}
		delete(state.FailureDetail, postgresMaintenanceTargetKey)
		if primary, _ := state.FailureDetail["primary"].(map[string]any); primary["code"] == "postgres_recovery_required" {
			delete(state.FailureDetail, "primary")
		}
		if state.Failure == postgresMaintenanceIntentFailure {
			state.Failure = ""
		}
		if err := saveDeploymentState(base, state); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) postgresMaintenanceHookEnv(name string, env map[string]string) map[string]string {
	out := cloneMap(env)
	delete(out, "ANAS_POSTGRES_EXTENSION_MAINTENANCE")
	if a.postgresMaintenance[name] {
		out["ANAS_POSTGRES_EXTENSION_MAINTENANCE"] = "true"
	}
	return out
}

func (a *app) addPostgresMaintenancePlan(plans map[string]map[string]string) {
	consumers := map[string][]string{}
	for _, name := range a.order {
		mod := a.reg[name]
		for _, provider := range mod.ContractProviders {
			if provider.Name == "relational_database" && provider.Interface == "postgres" {
				consumers[name] = []string{}
			}
		}
	}
	for _, name := range a.order {
		mod := a.reg[name]
		binding := a.resolvedBindings[name]
		if binding["relational_database.interface"] != "postgres" {
			continue
		}
		provider := binding["relational_database"]
		for _, resource := range mod.Resources {
			if resource.Contract != "relational_database" || !a.contractRequired(name, mod, resource.EnabledBy) {
				continue
			}
			consumers[provider] = append(consumers[provider], name)
		}
	}
	for provider := range consumers {
		if plans[provider] == nil {
			plans[provider] = map[string]string{}
		}
		sort.Strings(consumers[provider])
		plans[provider]["database_consumers"] = strings.Join(uniqueStrings(consumers[provider]), ",")
		plans[provider]["extension_upgrade"] = fmt.Sprintf("provider artifact changes require a full workspace stop, ANAS recovery point, and provider qualification before consumers start; stop/restart scope=%s", strings.Join(a.order, ","))
	}
}

// Values of the postgres_maintenance plan entry. postgresMaintenance in
// web/src/deployment/model.ts matches them.
const (
	postgresMaintenanceRequired = "all Modules will be stopped and a recovery point created"
	postgresMaintenancePossible = "all Modules may be stopped and a recovery point created"
)

// announcePostgresMaintenance tells the operator before confirmation that an
// apply will be PostgreSQL maintenance. Nothing is rendered yet, so it compares
// the inputs of the Provider package with the active deployment. A change in
// another Module that can pass values to the Provider can only be reported as
// possible, see postgresPlanInputs. Apply still decides from the rendered
// package.
//
// Three cases stay unannounced, and apply still runs full maintenance: changed
// host network values, a change of a postgresHarmlessEnvKeys value combined with
// `apply --build`, and such a change while the deployed package no longer
// matches its digest.
func (a *app) announcePostgresMaintenance(plans map[string]map[string]string) error {
	active, err := loadActiveState(a.base)
	if err != nil || active.ActiveDeployment == "" {
		return err
	}
	root := deploymentArtifactDir(a.base, active.ActiveDeployment)
	current, err := loadDeploymentManifest(root)
	if err != nil {
		return err
	}
	lock, err := loadModuleLockFile(filepath.Join(root, "lock.yml"))
	if err != nil {
		return err
	}
	settings, err := config.Settings(a.cfgPath)
	if err != nil {
		return err
	}
	for provider := range deploymentPostgresProviders(current) {
		if _, existed := current.Modules[provider]; !existed || !contains(a.order, provider) {
			continue
		}
		verdict, err := a.plannedPostgresMaintenance(current, lock, settings, provider)
		if err != nil {
			return err
		}
		if verdict == "" {
			continue
		}
		if plans[provider] == nil {
			plans[provider] = map[string]string{}
		}
		plans[provider]["postgres_maintenance"] = verdict
	}
	return nil
}

func (a *app) plannedPostgresMaintenance(current *deploymentManifest, lock *moduleLock, settings map[string]string, provider string) (string, error) {
	from, to := current.Modules[provider], a.reg[provider]
	if from.Version != to.Version || from.Revision != to.Revision || !maps.Equal(current.Bindings[provider], a.resolvedBindings[provider]) {
		return postgresMaintenanceRequired, nil
	}
	if a.lock != nil && lock.Modules[provider].Digest != a.lock.Modules[provider].Digest {
		return postgresMaintenanceRequired, nil
	}
	_, dir := modulePackageDir(a.base, current, provider)
	deployed, err := parseEnvFile(filepath.Join(dir, ".env"))
	if err != nil {
		return "", err
	}
	planned := a.scopedEnv(provider)
	inputs, inputsChanged := a.postgresPlanInputs(current, lock, provider)
	paths := map[string]bool{}
	for path := range settings {
		paths[path] = true
	}
	for path := range current.Settings {
		paths[path] = true
	}
	changed := func(key string) bool {
		return planned[key] != deployed[key] && (!postgresHarmlessEnvKeys[key] || current.ImagesBuilt)
	}
	// Defaults and derived global values can change without a changed setting.
	// Host network values are still incomplete while planning.
	for key, value := range planned {
		if a.envOwner[key] == globalScope && value != "" && !contains(hostEnvKeys, key) && changed(key) {
			return postgresMaintenanceRequired, nil
		}
	}
	verdict := ""
	if inputsChanged {
		verdict = postgresMaintenancePossible
	}
	for path := range paths {
		value, configured := settings[path]
		if previous, applied := current.Settings[path]; configured && applied && previous.Fingerprint == hashSetting(value) {
			continue
		}
		target := targetForSettingPath(path, a.reg)
		var key string
		switch {
		case target.Module == globalModuleName:
			key = paramEnvKey(globalScope, "", target.Parameter)
		case target.Module == provider:
			key = moduleParamEnvKey(provider, to.EnvPrefix, to.Exports, target.Parameter)
		case inputs[target.Module]:
			verdict = postgresMaintenancePossible
			continue
		default:
			continue
		}
		if changed(key) {
			return postgresMaintenanceRequired, nil
		}
	}
	return verdict, nil
}

// postgresPlanInputs returns the Modules whose values can reach the Provider's
// .env: the Modules it depends on, the Modules that can publish a variable it
// claims in config.consumes or that carries its prefix, and what those depend
// on. A Module that can only supply postgresHarmlessEnvKeys is not an input,
// unless the deployment built its images, which disables that exception.
// changed reports that this set, or the release of a member, differs from the
// active deployment. Defaults and Hook results may then differ too, which
// only rendering can tell.
func (a *app) postgresPlanInputs(current *deploymentManifest, lock *moduleLock, provider string) (inputs map[string]bool, changed bool) {
	sameRelease := func(name string) bool {
		from, existed := current.Modules[name]
		to := a.reg[name]
		return existed && contains(a.order, name) && from.Version == to.Version && from.Revision == to.Revision &&
			(a.lock == nil || lock.Modules[name].Digest == a.lock.Modules[name].Digest)
	}
	mod := a.reg[provider]
	relevant := func(prefix, name string, declared []string) []string {
		patterns := []string{prefix + "_*", defaultEnvPrefix(name) + "_*"}
		for _, pattern := range declared {
			if current.ImagesBuilt || !postgresHarmlessEnvKeys[pattern] {
				patterns = append(patterns, pattern)
			}
		}
		return patterns
	}
	accepted := relevant(mod.EnvPrefix, provider, mod.Consumes)
	publishes := func(source Module) bool {
		return envPatternsOverlap(accepted, relevant(source.EnvPrefix, source.Name, source.Exports))
	}

	planned := a.depClosure(provider)
	for _, name := range a.order {
		if name != provider && publishes(a.reg[name]) {
			maps.Copy(planned, a.depClosure(name))
		}
	}
	dependencies := func(name string) []string { return current.Modules[name].Dependencies }
	deployed := dependencyClosure(dependencies, provider)
	for name := range current.Modules {
		if name == provider {
			continue
		}
		source := a.reg[name]
		if !sameRelease(name) {
			// The deployed release may have published something else. If its
			// frozen manifest cannot be read, assume it did.
			_, dir := modulePackageDir(a.base, current, name)
			var err error
			if source, err = loadModuleManifest(dir, name); err != nil {
				deployed[name] = true
				continue
			}
		}
		if publishes(source) {
			maps.Copy(deployed, dependencyClosure(dependencies, name))
		}
	}

	changed = !maps.Equal(planned, deployed)
	maps.Copy(planned, deployed)
	for name := range planned {
		changed = changed || !sameRelease(name)
	}
	return planned, changed
}
