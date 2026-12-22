package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/fileaccess"
	"gopkg.in/yaml.v3"
)

const fileAccessRequestEnv = "ANAS_FILE_ACCESS_REQUEST"
const fileAccessProviderRootEnv = "ANAS_FILE_ACCESS_LOCAL_POSIX_ROOT"
const fileAccessOutputLimit = 64 << 10

var fileAccessServicePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

func validateFileAccessResourceRequest(request ResourceRequest) (fileaccess.Spec, error) {
	if request.Contract != fileaccess.Contract || request.Interface != fileaccess.Interface || request.ContractVersion != fileaccess.Version {
		return fileaccess.Spec{}, fmt.Errorf("resource %s.%s has an unsupported file_access contract or interface", request.Consumer, request.ID)
	}
	for _, value := range []string{request.Consumer, request.ID, request.Provider} {
		if !resourceIdentifierPattern.MatchString(value) {
			return fileaccess.Spec{}, fmt.Errorf("file_access resource identity is invalid")
		}
	}
	if request.SecretKey != "" || request.Credential != "" || request.LeaseSecretKey != "" || request.LeaseSecret != "" || request.HTTPRequestOwner != "" || request.ComputeIngress != nil || request.ComputeNetwork != nil || request.ComputeImages != nil {
		return fileaccess.Spec{}, fmt.Errorf("resource %s.%s contains fields outside file_access", request.Consumer, request.ID)
	}
	spec, err := fileaccess.ParseSpec(request.Spec)
	if err != nil {
		return fileaccess.Spec{}, fmt.Errorf("resource %s.%s: %w", request.Consumer, request.ID, err)
	}
	return spec, nil
}

func fileAccessRequest(request ResourceRequest, deploymentID string) (fileaccess.Request, error) {
	spec, err := validateFileAccessResourceRequest(request)
	if err != nil {
		return fileaccess.Request{}, err
	}
	if err := validateDeploymentID(deploymentID); err != nil {
		return fileaccess.Request{}, fmt.Errorf("file_access requires a valid frozen deployment identity: %w", err)
	}
	digest, err := spec.Digest()
	if err != nil {
		return fileaccess.Request{}, err
	}
	return fileaccess.NewRequest(fileaccess.Context{
		DeploymentID: deploymentID, Consumer: request.Consumer, ResourceID: request.ID,
		Provider: request.Provider, BindingVersion: digest,
	}, spec)
}

// Only Core selects the application-group check. The provider echoes the
// context so a legacy implementation cannot silently omit the check.
func (a *app) scopedFileAccessRequest(request ResourceRequest, deploymentID string) (fileaccess.Request, error) {
	r, err := fileAccessRequest(request, deploymentID)
	if err != nil {
		return fileaccess.Request{}, err
	}
	r.Context.RequireApplicationGroup = a.reg[request.Consumer].UserInstance != nil
	return r, nil
}

func fileAccessRuntimePending(request ResourceRequest) error {
	return fmt.Errorf("resource %s.%s: file_access runtime identity and mount projection are not implemented; a Provider observation does not authorize Consumer access", request.Consumer, request.ID)
}

// fileAccessOperationComposeArgs contains only a declared service and fixed
// operation command. Request data travels in a single named environment value,
// not shell text or command-line arguments. exec queries the existing identity
// service without re-running the Provider's container initialization.
func fileAccessOperationComposeArgs(operation ProviderOperation) ([]string, error) {
	if !fileAccessServicePattern.MatchString(operation.Service) || len(operation.Command) == 0 {
		return nil, fmt.Errorf("file_access operation requires a declared service and fixed command")
	}
	for i, arg := range operation.Command {
		if strings.ContainsAny(arg, "\x00\r\n") || (i == 0 && (strings.TrimSpace(arg) == "" || strings.HasPrefix(arg, "-"))) {
			return nil, fmt.Errorf("file_access operation has an invalid fixed command")
		}
	}
	var args []string
	switch operation.Runtime {
	case "compose_run":
		args = []string{"run", "--rm", "--no-deps", "--no-TTY", "--env", fileAccessRequestEnv}
	case "compose_exec":
		// The request is environment-only. Disabling the TTY alone leaves
		// stdin attached and a Provider checking for a second input can block.
		args = []string{"exec", "--no-TTY", "--interactive=false", "--env", fileAccessRequestEnv}
	default:
		return nil, fmt.Errorf("file_access operation has unsupported runtime %q", operation.Runtime)
	}
	args = append(args, operation.Service)
	return append(args, operation.Command...), nil
}

// inspectFileAccessResource records a read-only Provider observation through
// the frozen operation. Neither identity_resolved nor prepared is a running
// service authorization; activation remains closed until M3 verifies reality.
func (a *app) inspectFileAccessResource(request ResourceRequest, modulesRoot string) (fileaccess.Result, error) {
	return a.callFileAccessResource(request, modulesRoot, "inspect")
}

func (a *app) callFileAccessResource(request ResourceRequest, modulesRoot, operationName string) (fileaccess.Result, error) {
	return a.fileAccessResourceOperation(request, modulesRoot, operationName, true)
}

// A runtime check may run as the root service daemon, whereas the deployment
// lifecycle and its resource records belong to the non-root workspace owner.
// Revalidate the Provider without replacing that owner's private state file.
func (a *app) observeFileAccessResource(request ResourceRequest, modulesRoot string) (fileaccess.Result, error) {
	return a.fileAccessResourceOperation(request, modulesRoot, "inspect", false)
}

func (a *app) fileAccessResourceOperation(request ResourceRequest, modulesRoot, operationName string, recordObservation bool) (fileaccess.Result, error) {
	return a.fileAccessResourceAtDeployment(request, modulesRoot, operationName, recordObservation, a.temporaryDeploymentID())
}

func (a *app) fileAccessResourceAtDeployment(request ResourceRequest, modulesRoot, operationName string, recordObservation bool, deploymentID string) (fileaccess.Result, error) {
	identityOnly := operationName == "inspect_identity" || operationName == "reconcile_home"
	if identityOnly {
		if recordObservation || a.reg[request.Consumer].UserInstance == nil {
			return fileaccess.Result{}, fileaccess.ErrInvalid
		}
	} else if operationName != "inspect" && operationName != "ensure" {
		return fileaccess.Result{}, fileaccess.ErrInvalid
	}
	expected, err := a.scopedFileAccessRequest(request, deploymentID)
	if err != nil {
		return fileaccess.Result{}, err
	}
	providerModule, ok := a.reg[request.Provider]
	if !ok {
		return fileaccess.Result{}, fmt.Errorf("file_access provider %s is unavailable", request.Provider)
	}
	provider, ok := providerModule.providedContract(request.Contract, request.Interface)
	if !ok || provider.Version != request.ContractVersion {
		return fileaccess.Result{}, fmt.Errorf("module %s does not provide the requested file_access version", request.Provider)
	}
	operation, ok := provider.Operations[operationName]
	if !ok {
		return fileaccess.Result{}, fmt.Errorf("file_access provider %s has no %s operation", request.Provider, operationName)
	}
	if operationName == "reconcile_home" && (operation.Runtime != "compose_exec" || operation.Service != provider.Operations["inspect_identity"].Service || expected.Spec.Scope != "personal" || !expected.Context.RequireApplicationGroup) {
		return fileaccess.Result{}, fileaccess.ErrInvalid
	}
	args, err := fileAccessOperationComposeArgs(operation)
	if err != nil {
		return fileaccess.Result{}, err
	}
	providerDir := filepath.Join(modulesRoot, request.Provider)
	if a.useFrozenHooks && providerModule.SourceDir != "" {
		providerDir = providerModule.SourceDir
	}
	env := cloneMap(a.moduleEnv(providerDir))
	encoded, err := json.Marshal(expected)
	if err != nil {
		return fileaccess.Result{}, err
	}
	env[fileAccessRequestEnv] = string(encoded)
	out, err := a.runFileAccessProvider(providerDir, request.Provider, providerModule.ComposeFile, env, args)
	if err != nil {
		return fileaccess.Result{}, fmt.Errorf("inspect file_access resource %s.%s through %s: %w", request.Consumer, request.ID, request.Provider, err)
	}
	observed, err := fileaccess.ParseResult(out, expected)
	if err != nil {
		return fileaccess.Result{}, fmt.Errorf("inspect file_access resource %s.%s returned an invalid observation: %w", request.Consumer, request.ID, err)
	}
	if identityOnly && observed.Stage != fileaccess.StageIdentityResolved {
		return fileaccess.Result{}, fileaccess.ErrUnverified
	}
	// Source authorization applies to both read-only verification and stored
	// administrative observations; skipping a write must not skip this check.
	if observed.Binding != nil {
		if err := fileaccess.ValidateSourcePath(observed.Binding.Source, env[fileAccessProviderRootEnv]); err != nil {
			return fileaccess.Result{}, fmt.Errorf("file_access prepared source is outside the Provider root: %w", err)
		}
	}
	if recordObservation {
		if err := a.saveFileAccessObservation(request, expected, observed, env[fileAccessProviderRootEnv]); err != nil {
			return fileaccess.Result{}, err
		}
	}
	return observed, nil
}

func (a *app) runFileAccessProvider(dir, module, composeFile string, env map[string]string, args []string) ([]byte, error) {
	// Observation must not provision temporary storage or mutate global runtime
	// settings. The operation itself is nevertheless ownership-checked because
	// a declared exec command has the power of its Provider container.
	env, err := a.composeTemporaryEnvironment(module, env, true)
	if err != nil {
		return nil, err
	}
	project, err := composeProjectName(module, env)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(a.subprocessContext(), 30*time.Second)
	defer cancel()
	if err := a.ensureComposeProjectOwnerBounded(ctx, project); err != nil {
		return nil, err
	}
	output := &fileAccessOutput{cancel: cancel}
	err = a.compose.RunFileContext(ctx, dir, project, composeFile, a.commandEnvironment(env), output, io.Discard, args...)
	if output.exceeded {
		return nil, fmt.Errorf("file_access Provider output exceeds %d bytes", fileAccessOutputLimit)
	}
	if ctx.Err() != nil {
		// Context errors are fixed local values, unlike Provider diagnostics.
		// Preserve this cause so callers can distinguish a bounded deadline
		// from rejected input without exposing stdout/stderr or credentials.
		return nil, fmt.Errorf("file_access Provider observation canceled or timed out: %w", ctx.Err())
	}
	if err != nil {
		// Never relay Provider stdout or stderr, which can include LDAP
		// credentials or raw directory diagnostics on an upstream failure.
		return nil, fmt.Errorf("file_access Provider operation failed")
	}
	return output.buffer.Bytes(), nil
}

type fileAccessOutput struct {
	buffer   bytes.Buffer
	exceeded bool
	cancel   context.CancelFunc
}

func (w *fileAccessOutput) Write(p []byte) (int, error) {
	if w.exceeded {
		return len(p), nil
	}
	if len(p) > fileAccessOutputLimit-w.buffer.Len() {
		w.exceeded = true
		w.cancel()
		return len(p), nil
	}
	return w.buffer.Write(p)
}

func (a *app) saveFileAccessObservation(request ResourceRequest, expected fileaccess.Request, observed fileaccess.Result, allowedRoot string) error {
	if _, err := validateFileAccessResourceRequest(request); err != nil {
		return err
	}
	canonical, err := a.scopedFileAccessRequest(request, expected.Context.DeploymentID)
	if err != nil {
		return err
	}
	if canonical != expected {
		return fmt.Errorf("file_access expected request does not match its resource")
	}
	if err := observed.Validate(expected); err != nil {
		return fmt.Errorf("file_access observation cannot be stored: %w", err)
	}
	if observed.Binding != nil {
		if err := fileaccess.ValidateSourcePath(observed.Binding.Source, allowedRoot); err != nil {
			return fmt.Errorf("file_access prepared source is outside the Provider root: %w", err)
		}
	}
	path := filepath.Join(a.base, "state", "resources", request.Consumer+"."+request.ID+".yml")
	created := ""
	if body, err := os.ReadFile(path); err == nil {
		var previous resourceState
		if err := yaml.Unmarshal(body, &previous); err != nil || previous.Contract != fileaccess.Contract || previous.Consumer != request.Consumer || previous.ResourceID != request.ID || previous.Provider != request.Provider || previous.Interface != request.Interface {
			return fmt.Errorf("file_access previous resource state has incompatible ownership")
		}
		created = previous.ProvisionedAt
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("read previous file_access observation: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if created == "" {
		created = now
	}
	state := resourceState{
		APIVersion: resourceStateAPIVersion, Consumer: request.Consumer, ResourceID: request.ID,
		Contract: request.Contract, ContractVersion: request.ContractVersion, Provider: request.Provider,
		Interface: request.Interface, SpecFingerprint: observed.SpecDigest,
		Actual: resourceActual{FileAccess: &observed}, Status: observed.Stage,
		DeletionPolicy: "retain", ProvisionedAt: created, ReconciledAt: now,
	}
	return writeYAMLAtomic(path, state, 0600)
}
