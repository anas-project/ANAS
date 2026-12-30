package runner

// TEST_CASES: TEMP-T-010

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gopkg.in/yaml.v3"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/compose"
)

// NewWorkspaceQueryService binds the live probe used by CLI and HTTP queries,
// so persisted active.yml runtime_status cannot masquerade as current state.
func NewWorkspaceQueryService(workspace string) *application.Service {
	return application.NewService(workspace).WithRuntimeProbe(workspaceRuntimeProbe{})
}

type workspaceRuntimeProbe struct{}

// runtimeInspectionConcurrency bounds the Docker CLI processes one status
// query runs at the same time.
const runtimeInspectionConcurrency = 8

type composePSRecord struct {
	ID        string `json:"ID"`
	ExitCode  *int   `json:"ExitCode"`
	completed bool
	Service   string `json:"Service"`
	State     string `json:"State"`
	Health    string `json:"Health"`
}

func (workspaceRuntimeProbe) InspectRuntime(ctx context.Context, workspace, deploymentID string) (application.RuntimeSummary, error) {
	if ctx == nil {
		return application.RuntimeSummary{}, errors.New("runtime probe context is nil")
	}
	if err := validateDeploymentID(deploymentID); err != nil {
		return application.RuntimeSummary{}, err
	}
	cli, err := compose.DetectContext(ctx, runtimeProbeEnvironment())
	if err != nil {
		return application.RuntimeSummary{}, fmt.Errorf("detect Compose: %w", err)
	}
	app, moduleRoot, _, err := loadDeploymentApp(stateDir(workspace), deploymentID, cli)
	if err != nil {
		return application.RuntimeSummary{}, fmt.Errorf("load active deployment: %w", err)
	}
	app.commandContext = ctx
	app.restrictedProcessEnvironment = true
	temporary, temporaryErr := app.temporaryStorageStatus()
	// Every Module needs its own Compose and Docker process, so asking one after
	// another made the console wait for the sum of all of them. The inspections
	// only read app and each writes its own slot.
	modules := make([]application.ModuleRuntimeStatus, len(app.order))
	inspectionErrors := make([]error, len(app.order))
	slots := make(chan struct{}, runtimeInspectionConcurrency)
	var inspections sync.WaitGroup
	for index, name := range app.order {
		module := app.reg[name]
		if module.RuntimeType != "compose" {
			modules[index] = application.ModuleRuntimeStatus{Module: name, Runtime: "not_applicable", Health: "not_applicable"}
			continue
		}
		inspections.Add(1)
		go func() {
			defer inspections.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			summary, err := app.inspectModuleContainers(ctx, moduleRoot, name)
			summary.TempStorage = summarizeModuleTemporaryStorage(module, temporary, temporaryErr)
			if summary.TempStorage != nil && summary.TempStorage.State != "ok" && summary.TempStorage.State != "not_applicable" {
				summary.Health = "unhealthy"
			}
			modules[index], inspectionErrors[index] = summary, err
		}()
	}
	inspections.Wait()
	return summarizeDeploymentRuntime(modules), errors.Join(inspectionErrors...)
}

// inspectModuleContainers reads one Compose Module's live container state.
func (a *app) inspectModuleContainers(ctx context.Context, moduleRoot, name string) (application.ModuleRuntimeStatus, error) {
	dir := filepath.Join(moduleRoot, name)
	if source := a.reg[name].SourceDir; source != "" {
		dir = source
	}
	env := a.moduleEnv(dir)
	unknown := application.ModuleRuntimeStatus{Module: name, Runtime: "unknown", Health: "none"}
	output, err := a.outputCompose(dir, name, a.releaseComposeFile(name), env, "ps", "--all", "--no-trunc", "--format", "json")
	if err != nil {
		return unknown, fmt.Errorf("inspect module %s containers: %w", name, err)
	}
	records, err := parseComposePSRecords([]byte(output))
	if err != nil {
		return unknown, fmt.Errorf("parse module %s container status: %w", name, err)
	}
	markCompletedServices(name, filepath.Join(dir, a.releaseComposeFile(name)), env, records)
	summary := summarizeModuleRuntime(name, records)
	a.containerHistory(ctx, records, summary.ContainerEvents)
	return summary, nil
}

// activationRuntimeCheckTimeout bounds the whole check, not each Module.
const activationRuntimeCheckTimeout = 15 * time.Second

// warnUnstableModules reports Modules whose containers are failing right after
// activation. It is one observation, not a readiness gate: the deployment stays
// active, and a container still starting or not observable is not reported.
func (a *app) warnUnstableModules(moduleRoot string, jsonMode bool) {
	ctx, cancel := context.WithTimeout(a.subprocessContext(), activationRuntimeCheckTimeout)
	defer cancel()
	// The copy keeps this activation's Docker endpoint; the restricted mode is
	// what makes Compose queries honour the deadline.
	probe := *a
	probe.commandContext = ctx
	probe.restrictedProcessEnvironment = true
	var unstable, unchecked []string
	running := a.order
	if active, err := loadActiveState(a.base); err == nil {
		running, _ = splitStoppedModules(a.order, active.StoppedModules)
	}
	for _, name := range running {
		if a.reg[name].RuntimeType != "compose" {
			continue
		}
		summary, err := probe.inspectModuleContainers(ctx, moduleRoot, name)
		if err != nil {
			unchecked = append(unchecked, name)
			continue
		}
		if problem := unstableContainers(summary.ContainerEvents); problem != "" {
			unstable = append(unstable, name+": "+problem)
		}
	}
	if len(unchecked) > 0 && a.events != nil {
		// Raw Docker errors can carry deployment values, so only name Modules.
		a.events.Log(application.LogEvent{Level: "info", Message: "container state could not be checked after activation: " + strings.Join(unchecked, ", ")})
	}
	if len(unstable) > 0 {
		deploymentWarning(a.events, jsonMode, "module_containers_unstable",
			"the deployment is active, but these Modules have failing containers:\n  %s\n"+
				"they may be unavailable. Check the container logs, then restart the Module or deploy again.",
			strings.Join(unstable, "\n  "))
	}
}

// unstableContainers describes containers that are restarting, unhealthy, or
// gave up after restarting. A one-shot container that simply exited is normal.
func unstableContainers(events []application.ContainerEvent) string {
	var problems []string
	for _, event := range events {
		problem := ""
		switch {
		case event.State == "restarting":
			problem = "restarting"
		case event.State == "exited" && event.Restarts > 0 && event.ExitCode != nil && *event.ExitCode != 0:
			problem = "exited after repeated restarts"
		case event.State == "running" && event.Health == "unhealthy":
			problem = "unhealthy"
		default:
			continue
		}
		problems = append(problems, event.Service+" ("+problem+")")
	}
	return strings.Join(problems, ", ")
}

// Runtime queries use the operator's Docker endpoint while keeping ambient
// process values restricted. Deployment values cannot select another daemon.
func runtimeProbeEnvironment() []string {
	environment := restrictedBaseProcessEnvironment()
	for _, key := range []string{"DOCKER_HOST", "DOCKER_CONTEXT", "DOCKER_CONFIG", "DOCKER_TLS_VERIFY", "DOCKER_CERT_PATH"} {
		if value, present := os.LookupEnv(key); present {
			environment = append(environment, key+"="+value)
		}
	}
	return environment
}

func summarizeModuleTemporaryStorage(module Module, storage TemporaryStorageStatus, inspectionErr error) *application.ModuleTemporaryStorageStatus {
	if len(module.TemporaryDirectories) == 0 {
		return nil
	}
	result := &application.ModuleTemporaryStorageStatus{State: "ok", Issues: []application.ModuleTemporaryStorageIssue{}}
	if inspectionErr != nil {
		result.State = "unknown"
		result.Issues = append(result.Issues, application.ModuleTemporaryStorageIssue{Code: "temp_inspection_failed", Name: ""})
		return result
	}
	appliedRoot := storage.AppliedRoot
	if appliedRoot == "" {
		appliedRoot = storage.DesiredRoot
	}
	expected := map[string]TemporaryDirectory{}
	for _, declaration := range module.TemporaryDirectories {
		expected[declaration.Service+"\x00"+declaration.Name] = declaration
	}
	present := map[string]bool{}
	active := map[string]bool{}
	for _, directory := range storage.Directories {
		if directory.Module != module.Name || (directory.State != "active" && directory.State != "reserved") || directory.Root != appliedRoot {
			continue
		}
		key := directory.Service + "\x00" + directory.Name
		if _, declared := expected[key]; !declared {
			continue
		}
		active[directory.ID] = true
		present[key] = true
		if directory.FreeBytes != nil && (result.FreeBytes == nil || *directory.FreeBytes < *result.FreeBytes) {
			result.FreeBytes = directory.FreeBytes
		}
		if directory.FreeInodes != nil && (result.FreeInodes == nil || *directory.FreeInodes < *result.FreeInodes) {
			result.FreeInodes = directory.FreeInodes
		}
	}
	for _, issue := range storage.Issues {
		if issue.Module != module.Name || !active[issue.LeaseID] {
			continue
		}
		name := ""
		for _, declaration := range module.TemporaryDirectories {
			if declaration.Name == issue.Name {
				name = declaration.Name
				break
			}
		}
		result.Issues = append(result.Issues, application.ModuleTemporaryStorageIssue{Code: issue.Code, Name: name})
		switch issue.Code {
		case "temp_low_space":
			if result.State == "ok" {
				result.State = "low_space"
			}
		default:
			result.State = "unavailable"
		}
	}
	for _, declaration := range module.TemporaryDirectories {
		if !present[declaration.Service+"\x00"+declaration.Name] {
			result.State = "unavailable"
			result.Issues = append(result.Issues, application.ModuleTemporaryStorageIssue{Code: "temp_lease_missing", Name: declaration.Name})
		}
	}
	return result
}

func parseComposePSRecords(body []byte) ([]composePSRecord, error) {
	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		return []composePSRecord{}, nil
	}
	if body[0] == '[' {
		var records []composePSRecord
		decoder := json.NewDecoder(bytes.NewReader(body))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&records); err != nil {
			// Compose adds fields over time. Retry without rejecting fields while
			// retaining strict shape validation for the fields ANAS consumes.
			if err := json.Unmarshal(body, &records); err != nil {
				return nil, err
			}
		}
		if records == nil {
			records = []composePSRecord{}
		}
		return records, nil
	}
	records := []composePSRecord{}
	for _, line := range bytes.Split(body, []byte{'\n'}) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var record composePSRecord
		if err := json.Unmarshal(line, &record); err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	return records, nil
}

func summarizeModuleRuntime(module string, records []composePSRecord) application.ModuleRuntimeStatus {
	result := application.ModuleRuntimeStatus{Module: module, Runtime: "stopped", Health: "none", Containers: len(records)}
	if len(records) == 0 {
		return result
	}
	running, completed := 0, 0
	restarting := false
	healthSeen, healthy, starting, unhealthy := false, 0, 0, 0
	for _, record := range records {
		event := application.ContainerEvent{Service: record.Service, State: record.State, Health: record.Health}
		switch record.State {
		case "restarting":
			restarting = true
			fallthrough
		case "exited", "dead":
			event.ExitCode = record.ExitCode
		}
		if record.completed {
			event.State = "completed"
			completed++
		}
		result.ContainerEvents = append(result.ContainerEvents, event)
		if record.completed {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(record.State), "running") {
			running++
		}
		switch strings.ToLower(strings.TrimSpace(record.Health)) {
		case "healthy":
			healthSeen, healthy = true, healthy+1
		case "starting":
			healthSeen, starting = true, starting+1
		case "unhealthy":
			healthSeen, unhealthy = true, unhealthy+1
		}
	}
	switch {
	case completed == len(records):
		result.Runtime = "not_applicable"
	case restarting:
		result.Runtime = "degraded"
	case running+completed == len(records):
		result.Runtime = "running"
	case running == 0:
		result.Runtime = "stopped"
	default:
		result.Runtime = "degraded"
	}
	switch {
	case unhealthy > 0:
		result.Health = "unhealthy"
	case starting > 0:
		result.Health = "starting"
	case healthSeen && healthy > 0:
		result.Health = "healthy"
	}
	return result
}

func summarizeDeploymentRuntime(modules []application.ModuleRuntimeStatus) application.RuntimeSummary {
	result := application.RuntimeSummary{Status: "not_applicable", Modules: append([]application.ModuleRuntimeStatus{}, modules...)}
	composeModules, runningModules, stoppedModules := 0, 0, 0
	healthSeen, allHealthy := false, true
	for _, module := range modules {
		if module.Runtime == "not_applicable" {
			continue
		}
		composeModules++
		switch module.Runtime {
		case "running":
			runningModules++
		case "stopped":
			stoppedModules++
		}
		switch module.Health {
		case "healthy":
			healthSeen = true
		case "unhealthy", "starting":
			healthSeen, allHealthy = true, false
		}
	}
	switch {
	case composeModules == 0:
		result.Status = "not_applicable"
	case runningModules == composeModules:
		result.Status = "running"
	case stoppedModules == composeModules:
		result.Status = "stopped"
	default:
		result.Status = "degraded"
	}
	if healthSeen {
		value := allHealthy
		result.Healthy = &value
	}
	return result
}

// Only a declared completion dependency or an explicitly disabled controller
// may exit successfully without reducing availability.
func markCompletedServices(module, path string, env map[string]string, records []composePSRecord) {
	var file struct {
		Services map[string]struct {
			Depends yaml.Node `yaml:"depends_on"`
		}
	}
	var tasks map[string]bool
	for i, r := range records {
		if r.State != "exited" || r.ExitCode == nil || *r.ExitCode != 0 {
			continue
		}
		if tasks == nil {
			tasks = map[string]bool{}
			if b, err := os.ReadFile(path); err == nil && yaml.Unmarshal(b, &file) == nil {
				for _, s := range file.Services {
					var deps map[string]struct{ Condition string }
					if s.Depends.Kind != yaml.MappingNode || s.Depends.Decode(&deps) != nil {
						continue
					}
					for key, d := range deps {
						if d.Condition == "service_completed_successfully" {
							tasks[key] = true
						}
					}
				}
			}
		}
		records[i].completed = tasks[r.Service] || (module == "forgejo" && r.Service == "anas_forgejo_actions_controller" && env["FORGEJO_ACTIONS_ENABLED"] == "false")
	}
}

var runtimeContainerID = regexp.MustCompile("^[0-9a-f]{64}$")

// Fetch only lifecycle metadata. Never read container logs, health output,
// arguments or environment variables into a console response.
func (a *app) containerHistory(ctx context.Context, records []composePSRecord, events []application.ContainerEvent) {
	args := []string{"inspect", "--type", "container", "--format", "{{.Id}} {{.State.StartedAt}} {{.State.FinishedAt}} {{.RestartCount}} {{.State.OOMKilled}}"}
	byID := map[string]*application.ContainerEvent{}
	for i, r := range records {
		if runtimeContainerID.MatchString(r.ID) {
			args = append(args, r.ID)
			byID[r.ID] = &events[i]
		}
	}
	if len(byID) == 0 {
		return
	}
	data, _ := a.managedDockerOutput(ctx, nil, args...)
	for _, line := range strings.Split(string(data), "\n") {
		var id, start, end string
		var count int
		var oom bool
		if _, err := fmt.Sscan(line, &id, &start, &end, &count, &oom); err != nil {
			continue
		}
		e := byID[id]
		if e == nil {
			continue
		}
		e.Restarts = count
		e.OOMKilled = oom
		if t, err := time.Parse(time.RFC3339Nano, start); err == nil && !t.IsZero() {
			e.StartedAt = start
		}
		if t, err := time.Parse(time.RFC3339Nano, end); err == nil && !t.IsZero() {
			e.FinishedAt = end
		}
	}
}
