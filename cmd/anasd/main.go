package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/anas-project/ANAS/internal/api/httpapi"
	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/audit"
	"github.com/anas-project/ANAS/internal/consoleaudit"
	"github.com/anas-project/ANAS/internal/consoleauth"
	"github.com/anas-project/ANAS/internal/consoleconfig"
	"github.com/anas-project/ANAS/internal/consolejobs"
	"github.com/anas-project/ANAS/internal/consolelistener"
	"github.com/anas-project/ANAS/internal/consolestate"
	"github.com/anas-project/ANAS/internal/consoletls"
	"github.com/anas-project/ANAS/internal/deploymentaudit"
	"github.com/anas-project/ANAS/internal/jobexecutor"
	"github.com/anas-project/ANAS/internal/runner"
	"github.com/anas-project/ANAS/internal/terminalrelay"
	"github.com/anas-project/ANAS/internal/userinstance"
)

const defaultServiceConfigPath = "/etc/anas/anasd.yml"

const consoleBootstrapTransactionID = "bootstrap"

type options struct {
	configPath string
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == runner.OwnerApplyFlag {
		if runner.RunOwnerApply() != nil {
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 3 && os.Args[1] == runner.RegistryWorkerFlag {
		if runner.RunRegistryWorker(os.Args[2]) != nil {
			os.Exit(1)
		}
		return
	}
	logger := log.New(os.Stderr, "anasd: ", log.LstdFlags)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], logger); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintf(os.Stdout, "Usage: anasd [--config %s]\n\nThe service configuration must be root-owned: 0600 or stricter for root; on Linux a provisioned non-root service requires a single-link 0640 file for its primary group and trusted ancestors.\n", defaultServiceConfigPath)
			return
		}
		logger.Printf("%v", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, logger *log.Logger) error {
	opts, err := parseOptions(args)
	if err != nil {
		return err
	}
	config, err := consoleconfig.LoadService(opts.configPath)
	if err != nil {
		return err
	}
	return runConfiguredWithServiceReload(ctx, config, logger, nil, func() (consoleconfig.Config, error) { return consoleconfig.LoadService(opts.configPath) })
}

func parseOptions(args []string) (options, error) {
	opts := options{configPath: defaultServiceConfigPath}
	flags := flag.NewFlagSet("anasd", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&opts.configPath, "config", opts.configPath, "absolute root-owned service configuration path")
	if err := flags.Parse(args); err != nil {
		return options{}, err
	}
	if flags.NArg() != 0 {
		return options{}, fmt.Errorf("unexpected arguments: %v", flags.Args())
	}
	if opts.configPath == "" || opts.configPath[0] != '/' {
		return options{}, errors.New("--config must be an absolute path")
	}
	return opts, nil
}

func runConfigured(ctx context.Context, config consoleconfig.Config, logger *log.Logger) error {
	return runConfiguredWithListener(ctx, config, logger, nil)
}

func runConfiguredWithListener(ctx context.Context, config consoleconfig.Config, logger *log.Logger, listen consolelistener.ListenFunc) (result error) {
	return runConfiguredWithServiceReload(ctx, config, logger, listen, nil)
}

func runConfiguredWithServiceReload(ctx context.Context, config consoleconfig.Config, logger *log.Logger, listen consolelistener.ListenFunc, reload func() (consoleconfig.Config, error)) (result error) {
	var gopeed *gopeedBootstrap
	if reload != nil && config.HostActions && config.Mode == consoleconfig.ModeLAN && os.Geteuid() == 0 && len(config.Workspaces) > 0 {
		baseReload := reload
		effective, active, err := loadGopeedRegistration(config)
		if err != nil {
			return fmt.Errorf("load console workspace registration: %w", err)
		}
		gopeed = &gopeedBootstrap{base: config, active: active, reload: baseReload, logger: logger, restart: func() { restartConsoleService(logger) }}
		config = effective
		reload = func() (consoleconfig.Config, error) {
			c, err := baseReload()
			if err != nil {
				return c, err
			}
			updated, _, err := loadGopeedRegistration(c)
			return updated, err
		}
	}
	if err := validateHostActionDaemon(config); err != nil {
		return err
	}
	workspaces := make([]httpapi.Workspace, len(config.Workspaces))
	for index, workspace := range config.Workspaces {
		workspaces[index] = httpapi.Workspace{ID: workspace.ID, Path: workspace.Path}
	}
	registry, err := httpapi.NewRegistry(workspaces)
	if err != nil {
		return fmt.Errorf("configure workspaces: %w", err)
	}

	// Audit, capability state, authentication, and durable jobs are deliberately
	// initialized before any wildcard socket is opened. Security-sensitive
	// operations fail closed when durable state or the audit writer is unavailable.
	auditWriter, err := audit.Open(config.ConsoleStore)
	if err != nil {
		return fmt.Errorf("initialize console audit: %w", err)
	}
	defer auditWriter.Close()
	leaseContext, cancelLease := context.WithTimeout(ctx, consolejobs.DefaultLockTimeout)
	executionLease, err := consolejobs.AcquireExecutionLease(leaseContext, config.ConsoleStore)
	cancelLease()
	if err != nil {
		return fmt.Errorf("acquire console job execution lease: %w", err)
	}
	defer func() {
		if err := executionLease.Close(); err != nil {
			result = errors.Join(result, err)
		}
	}()
	serviceAPI, stopServiceAPI, err := configureServiceAPI(ctx, config, reload, auditWriter, logger)
	if err != nil {
		return fmt.Errorf("configure service API: %w", err)
	}
	defer stopServiceAPI()
	stateStore, err := consolestate.Open(ctx, config.ConsoleStore, consoleaudit.StateSink{Writer: auditWriter})
	if err != nil {
		return fmt.Errorf("initialize console capability state: %w", err)
	}
	currentAuthState := func(ctx context.Context) (consoleauth.ConsoleState, error) {
		state, err := stateStore.Current(ctx)
		if err != nil {
			return "", err
		}
		return authCapabilityState(state)
	}
	authStore, err := consoleauth.Open(config.ConsoleStore, consoleaudit.AuthSink{Writer: auditWriter, Actor: "direct-client"}, consoleauth.StoreOptions{
		CurrentState: currentAuthState,
	})
	if err != nil {
		return fmt.Errorf("initialize console authentication: %w", err)
	}
	if err := authStore.RecoverAdvanceToEnrollment(ctx, currentAuthState); err != nil {
		return fmt.Errorf("recover bootstrap enrollment transaction: %w", err)
	}
	if err := authStore.RecoverInitialOwnerCommit(ctx, currentAuthState); err != nil {
		return fmt.Errorf("recover owner enrollment transaction: %w", err)
	}
	jobOpenContext, cancelJobOpen := context.WithTimeout(ctx, consolejobs.DefaultLockTimeout)
	jobStore, err := consolejobs.OpenContext(jobOpenContext, config.ConsoleStore, consolejobs.Options{})
	cancelJobOpen()
	if err != nil {
		return fmt.Errorf("initialize console jobs: %w", err)
	}
	defer jobStore.Close()
	deploymentAudit := deploymentAuditSink{writer: auditWriter, logger: logger}
	jobRecoveryContext, cancelJobRecovery := context.WithTimeout(ctx, consolejobs.DefaultLockTimeout)
	legacyRecovery := deploymentaudit.ObserveJobCommit(deploymentAudit, deploymentaudit.Event{
		Stage: deploymentaudit.StageJobInterruptedAuthorized, FailureCode: "daemon_restarted",
	})
	hostRecovery := jobexecutor.HostActionRecoveryObserver(auditWriter)
	err = jobStore.RecoverInterruptedJobsObserved(jobRecoveryContext, executionLease, consolejobs.JobCommitObserverFunc(func(ctx context.Context, intent consolejobs.JobCommitIntent) error {
		if intent.Next.Action != nil && intent.Next.Action.Name == "incus.status" {
			return hostRecovery.BeforeJobCommit(ctx, intent)
		}
		return legacyRecovery.BeforeJobCommit(ctx, intent)
	}))
	cancelJobRecovery()
	if err != nil {
		return fmt.Errorf("recover interrupted console jobs: %w", err)
	}
	executorWorkspaces := make([]jobexecutor.Workspace, len(config.Workspaces))
	for index, workspace := range config.Workspaces {
		executorWorkspaces[index] = jobexecutor.Workspace{ID: workspace.ID, Path: workspace.Path}
	}
	backupTargets := make([]application.BackupTarget, len(config.BackupTargets))
	backupTargetIDs := make([]string, len(config.BackupTargets))
	for index, target := range config.BackupTargets {
		backupTargets[index] = application.BackupTarget{ID: target.ID, Path: target.Path}
		backupTargetIDs[index] = target.ID
	}
	maintenanceFactory := runner.NewWorkspaceMaintenanceServiceFactory(backupTargets)
	jobIssuer, jobGroup := "", ""
	if config.TrustedProxy != nil {
		jobIssuer, jobGroup = config.TrustedProxy.OIDCIssuer, config.TrustedProxy.PlatformAdminGroup
	}
	hostService, stopHostService, err := configureHostActions(ctx, config, jobStore, executionLease, auditWriter, authStore, currentAuthState)
	if err != nil {
		return fmt.Errorf("configure host action service: %w", err)
	}
	defer func() {
		if err := stopHostService(); err != nil {
			result = errors.Join(result, err)
		}
	}()
	bindRuntimeLimitsChecks(serviceAPI, config, hostService)
	bindUserdataLimits(serviceAPI, config, hostService, auditWriter)
	if _, ok := hostService.(runtimeLimitsGuard); ok {
		guardContext, cancelGuards := context.WithCancel(ctx)
		guardsDone := make(chan struct{})
		go func() { defer close(guardsDone); runRuntimeGuardHistory(guardContext, hostService) }()
		defer func() { cancelGuards(); <-guardsDone }()
	}

	if hostService != nil && !hostRuntimeOnly(hostService) && len(config.Workspaces) > 0 {
		// The Traefik address set is host-wide; one registered workspace
		// scopes the daemon-owned sync job.
		syncContext, cancelSync := context.WithCancel(ctx)
		syncDone := make(chan struct{})
		go func() {
			defer close(syncDone)
			newTraefikSyncTrigger(hostService, config.Workspaces[0].ID, func(format string, args ...any) {
				if logger != nil {
					logger.Printf(format, args...)
				}
			}).Run(syncContext)
		}()
		defer func() { cancelSync(); <-syncDone }()
		portWorkspaces := make([]portWorkspace, len(config.Workspaces))
		for index, workspace := range config.Workspaces {
			portWorkspaces[index] = portWorkspace{ID: workspace.ID, Path: workspace.Path}
		}
		portContext, cancelPorts := context.WithCancel(ctx)
		portDone := make(chan struct{})
		go func() {
			defer close(portDone)
			newPortBindingWatch(hostService, portWorkspaces, func(format string, args ...any) {
				if logger != nil {
					logger.Printf(format, args...)
				}
			}).Run(portContext)
		}()
		defer func() { cancelPorts(); <-portDone }()
	}
	if len(config.Workspaces) > 0 {
		paths := make([]string, len(config.Workspaces))
		for index, workspace := range config.Workspaces {
			paths[index] = workspace.Path
		}
		mediatorContext, cancelMediator := context.WithCancel(ctx)
		mediatorDone := make(chan struct{})
		go func() {
			defer close(mediatorDone)
			newComputeHTTPMediator(paths, func(format string, args ...any) {
				if logger != nil {
					logger.Printf(format, args...)
				}
			}).Run(mediatorContext)
		}()
		defer func() { cancelMediator(); <-mediatorDone }()
	}
	// Terminal anas commands (docs/architecture/cli-via-anasd.md) run as jobs;
	// the queued ones are handed to the executor below.
	terminal := &terminalService{
		store: jobStore, audit: deploymentAudit, logger: logger, sessions: map[string]*terminalSession{},
		backupTargets: make([]string, len(config.BackupTargets)),
	}
	for _, workspace := range config.Workspaces {
		terminal.workspaces = append(terminal.workspaces, terminalrelay.Workspace{ID: workspace.ID, Path: workspace.Path})
	}
	for index, target := range config.BackupTargets {
		terminal.backupTargets[index] = target.Path
	}
	executor, err := jobexecutor.New(jobexecutor.Options{
		Terminal: terminal.Run,
		Store:    jobStore, Audit: deploymentAudit, Workspaces: executorWorkspaces,
		DeploymentFactory: func(path string, events application.EventSink) application.DeploymentService {
			if gopeed != nil && gopeed.active.Workspace.Path == path {
				return runner.NewOwnerDeploymentService(path, events, gopeed.active.UID, gopeed.active.GID)
			}
			return runner.NewWorkspaceDeploymentServiceWithEvents(path, events)
		},
		ModuleFactory:        runner.NewWorkspaceModuleManagementService,
		MaintenanceFactory:   maintenanceFactory,
		ModuleCommandFactory: application.NewModuleCommandServiceFactory(),
		Authorize:            workspaceJobAuthorizer(authStore, currentAuthState, jobIssuer, jobGroup),
		KeepSession:          bootstrapSessionKeeper(authStore),
		OnError: func(err error) {
			if logger != nil {
				logger.Printf("console job executor: %v", err)
			}
		},
	})
	if err != nil {
		return fmt.Errorf("configure console job executor: %w", err)
	}
	terminal.notify = executor.Notify
	executorContext, cancelExecutor := context.WithCancel(ctx)
	executorDone := make(chan error, 1)
	go func() { executorDone <- executor.Run(executorContext) }()
	defer func() {
		cancelExecutor()
		if executorErr := <-executorDone; executorErr != nil && logger != nil {
			logger.Printf("console job executor stopped: %v", executorErr)
		}
	}()

	tlsManager, err := newTLSManager(config.TLS, logger)
	if err != nil {
		return fmt.Errorf("configure console TLS: %w", err)
	}
	enrollmentOrigin, enrollmentOriginErr := configuredEnrollmentOrigin(config)
	currentEnrollmentTarget := func(ctx context.Context) (httpapi.EnrollmentTarget, error) {
		if enrollmentOriginErr != nil {
			return httpapi.EnrollmentTarget{}, enrollmentOriginErr
		}
		return currentLegoEnrollmentTarget(ctx, tlsManager, enrollmentOrigin)
	}
	// lego writes its internal CA certificate early in the first apply. Leaving
	// bootstrap then would strand a failed apply: enrollment cannot re-run it.
	// Enrollment therefore also waits for a deployment that finished activating.
	enrollmentTarget := func(ctx context.Context) (httpapi.EnrollmentTarget, error) {
		if !anyWorkspaceDeployed(registry) {
			return httpapi.EnrollmentTarget{}, errNoActiveDeployment
		}
		return currentEnrollmentTarget(ctx)
	}
	if enrollmentOriginErr == nil {
		advanced, err := advanceToEnrollmentIfReady(ctx, stateStore, authStore, enrollmentTarget)
		if err != nil {
			return fmt.Errorf("advance console to enrollment: %w", err)
		}
		if advanced && logger != nil {
			logger.Printf("validated lego certificate detected; console entered enrollment at %s", enrollmentOrigin)
		}
	}

	hostMode, err := directHostMode(config.Mode)
	if err != nil {
		return err
	}
	hostPolicy := httpapi.DirectHostPolicy{Mode: hostMode, AllowedDNSHosts: config.AllowedDNSHosts}
	queryFactory := func(workspacePath string) httpapi.QueryService {
		return runner.NewWorkspaceQueryService(workspacePath)
	}
	stateProvider := func(ctx context.Context) (httpapi.ConsoleState, error) {
		state, err := stateStore.Current(ctx)
		if err != nil {
			return "", err
		}
		return httpCapabilityState(state)
	}
	enrollmentOptions := httpapi.EnrollmentOptions{
		Workflow:      authStore,
		CurrentTarget: currentEnrollmentTarget,
		CurrentConnectionTarget: func(ctx context.Context) (httpapi.EnrollmentTarget, error) {
			if enrollmentOriginErr != nil {
				return httpapi.EnrollmentTarget{}, enrollmentOriginErr
			}
			return selectedConnectionEnrollmentTarget(ctx, enrollmentOrigin)
		},
		CompleteTransition: func(ctx context.Context, _ string) error {
			_, err := stateStore.Transition(ctx, consolestate.StateFull, "enrollment-owner")
			return err
		},
	}
	jobOptions := httpapi.JobQueryOptions{Store: jobStore, Cancel: func(ctx context.Context, id string) (consolejobs.Job, error) {
		return cancelConsoleJob(ctx, id, jobStore, hostService, executor.Cancel)
	}}
	configOptions := httpapi.ConfigOptions{Factory: runner.NewWorkspaceConfigService, Audit: configAuditSink{writer: auditWriter, logger: logger}}
	if gopeed != nil {
		configOptions.PrepareGopeed = gopeed.prepare
	}
	deploymentOptions := httpapi.DeploymentOptions{
		PlanFactory: runner.NewWorkspaceDeploymentPlanService, ServiceFactory: runner.NewWorkspaceDeploymentService,
		ModuleFactory:         runner.NewWorkspaceModuleManagementService,
		MaintenanceFactory:    maintenanceFactory,
		ModuleCommandFactory:  application.NewModuleCommandServiceFactory(),
		ComputeNetworkFactory: runner.NewWorkspaceComputeNetworkService,
		Store:                 jobStore, Audit: deploymentAudit,
		StepUp: authStore, Notify: executor.Notify,
	}
	auditOptions := httpapi.AuditQueryOptions{Store: auditWriter}
	consoleStatus, err := runner.ConfiguredConsoleStatus(config, net.InterfaceAddrs)
	if err != nil {
		return fmt.Errorf("discover direct management addresses: %w", err)
	}
	systemOptions := httpapi.SystemOptions{
		CurrentCertificate: func(ctx context.Context) (httpapi.CertificateMaterial, error) {
			return currentConsoleCertificate(ctx, tlsManager)
		},
		CanonicalHTTPSOrigin: func() string {
			if enrollmentOriginErr != nil {
				return ""
			}
			return enrollmentOrigin
		}(),
		DirectRecoveryURLs: consoleStatus.DirectRecoveryURLs,
		ProxyURL:           consoleStatus.ProxyURL,
		BackupTargetIDs:    backupTargetIDs,
	}
	if localSocketDirectoryFromEnv(os.Getenv("RUNTIME_DIRECTORY")) != "" {
		systemOptions.TerminalOwner = workspaceTerminalOwner
	}
	// The direct and trusted-proxy listeners differ only in their security
	// options; every surface below is identical, which is what keeps
	// CONSOLE-R-100 (same capabilities at both gates) true by construction.
	consoleSurfaces := httpapi.Options{
		InstanceAdmin: func(ctx context.Context, workspace, workspaceID, actor string, q userinstance.AdminRequest) ([]userinstance.AdminEntry, error) {
			record := func(outcome string) error {
				_, err := auditWriter.AppendContext(ctx, audit.Event{Type: "console.instance." + q.Action, Actor: actor, WorkspaceID: workspaceID, Outcome: outcome, Details: map[string]any{"module": q.Module, "instance": q.Instance, "deployment_id": q.Deployment}})
				return err
			}
			if err := record("requested"); err != nil {
				return nil, err
			}
			rows, err := runner.AdministerWorkspaceInstances(ctx, workspace, q)
			if err != nil {
				_ = record("failed")
				return nil, err
			}
			return rows, record("completed")
		},
		Registry: registry, Factory: queryFactory, Auth: authStore,
		Enrollment: &enrollmentOptions, Jobs: &jobOptions, Config: &configOptions,
		Deployment: &deploymentOptions, Audit: &auditOptions, System: &systemOptions,
	}
	if hostService != nil {
		consoleSurfaces.HostActions = &httpapi.HostActionOptions{
			InvokePreflight:           hostService.InvokePreflight,
			InvokePlan:                hostService.InvokePlan,
			InvokeImagePrunePlan:      hostService.InvokeImagePrunePlan,
			IssueConfirmation:         hostService.IssueConfirmation,
			InvokeConfirmed:           hostService.InvokeConfirmed,
			InvokeImagePruneConfirmed: hostService.InvokeImagePruneConfirmed,
		}
		bindRuntimeLimitsAdmission(consoleSurfaces.HostActions, hostService)
		consoleSurfaces.Setup = setupOptions(config, reload, hostService, logger)
	}
	directOptions := consoleSurfaces
	directOptions.ServiceAPI = serviceAPI
	directOptions.Security = httpapi.SecurityOptions{
		State:       stateProvider,
		HostAllowed: hostPolicy.Allowed,
		Listener:    httpapi.ListenerDirect,
		Authorize:   httpapi.DirectSessionAuthorizer(authStore),
	}
	handler, err := httpapi.New(directOptions)
	if err != nil {
		return fmt.Errorf("configure HTTP routes: %w", err)
	}
	tlsConfig := dynamicTLSConfig(tlsManager)
	var proxyHandler http.Handler
	var proxyTLSConfig *tls.Config
	if config.TrustedProxy != nil {
		authorizeProxy, authErr := httpapi.TrustedProxyAuthorizer(httpapi.TrustedProxyOptions{
			Authenticator: authStore, ExpectedIssuer: config.TrustedProxy.OIDCIssuer,
			ExpectedDirectoryGroup: config.TrustedProxy.PlatformAdminGroup,
		})
		if authErr != nil {
			return fmt.Errorf("configure trusted proxy authentication: %w", authErr)
		}
		proxyHostPolicy := httpapi.ExactDNSHostPolicy{AllowedDNSHosts: config.TrustedProxy.AllowedDNSHosts}
		proxyOptions := consoleSurfaces
		proxyOptions.Security = httpapi.SecurityOptions{
			State: stateProvider, HostAllowed: proxyHostPolicy.Allowed,
			Listener: httpapi.ListenerTrustedProxy, Authorize: authorizeProxy,
		}
		proxyHandler, err = httpapi.New(proxyOptions)
		if err != nil {
			return fmt.Errorf("configure trusted proxy HTTP routes: %w", err)
		}
		proxyTLSConfig, err = newTrustedProxyTLSConfig(tlsConfig, *config.TrustedProxy)
		if err != nil {
			return fmt.Errorf("configure trusted proxy TLS: %w", err)
		}
	}

	specs, err := consolelistener.Specs(config.Mode, config.Port)
	if err != nil {
		return err
	}
	listeners, err := consolelistener.ListenAll(ctx, specs, listen)
	if err != nil {
		return err
	}
	if logger != nil {
		for _, listener := range listeners {
			logger.Printf("direct management listener %s (%s mode; plaintext bootstrap and TLS share this port)", listener.Addr(), config.Mode)
		}
	}
	if enrollmentOriginErr == nil {
		go monitorEnrollmentCertificate(ctx, stateStore, authStore, enrollmentTarget, logger)
	}
	serveManagement := func(ctx context.Context) error {
		if config.TrustedProxy == nil {
			return serveConsolePort(ctx, listeners, handler, tlsConfig, logger)
		}
		proxyNetwork := "tcp6"
		if net.ParseIP(config.TrustedProxy.BindAddress).To4() != nil {
			proxyNetwork = "tcp4"
		}
		proxyListeners, err := consolelistener.ListenAll(ctx, []consolelistener.Spec{{
			Network: proxyNetwork, Address: net.JoinHostPort(config.TrustedProxy.BindAddress, strconv.Itoa(config.TrustedProxy.Port)),
		}}, listen)
		if err != nil {
			closeRootListeners(listeners)
			return err
		}
		proxyListener := proxyListeners[0]
		if logger != nil {
			logger.Printf("trusted proxy management listener %s (TLS-only mTLS)", proxyListener.Addr())
		}
		serviceContext, cancelServices := context.WithCancel(ctx)
		defer cancelServices()
		results := make(chan error, 2)
		go func() { results <- serveConsolePort(serviceContext, listeners, handler, tlsConfig, logger) }()
		go func() {
			results <- serveTrustedProxyTLS(serviceContext, proxyListener, proxyHandler, proxyTLSConfig, config.TrustedProxy.AllowedSourceIPs, logger)
		}()
		first := <-results
		cancelServices()
		second := <-results
		if first != nil {
			return first
		}
		return second
	}
	if dir := localSocketDirectoryFromEnv(os.Getenv("RUNTIME_DIRECTORY")); dir != "" {
		localOptions := consoleSurfaces
		localOptions.Security = httpapi.SecurityOptions{
			State: stateProvider, HostAllowed: httpapi.LocalSocketHostPolicy,
			Listener: httpapi.ListenerLocal, Authorize: httpapi.LocalPeerAuthorizer(),
		}
		apiHandler, err := httpapi.New(localOptions)
		if err != nil {
			closeRootListeners(listeners)
			return fmt.Errorf("configure terminal socket routes: %w", err)
		}
		localMux := http.NewServeMux()
		localMux.Handle("/", apiHandler)
		if executable, err := terminalExecutable(); err != nil {
			if logger != nil {
				logger.Printf("terminal commands unavailable: %v", err)
			}
		} else {
			terminal.executable = executable
			localMux.Handle(terminalrelay.Path, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !httpapi.LocalSocketHostPolicy(r) {
					writeTerminalProblem(w, http.StatusBadRequest, "invalid_host", "request Host is not allowed")
					return
				}
				terminal.ServeHTTP(w, r)
			}))
		}
		var localHandler http.Handler = localMux
		// The console keeps working without the socket; the terminal then
		// falls back to `sudo anas` (direct mode).
		if localListener, anasGID, err := listenLocalSocket(dir); err != nil {
			if logger != nil {
				logger.Printf("terminal socket unavailable: %v", err)
			}
		} else {
			defer localListener.Close()
			serveConsole := serveManagement
			serveManagement = func(ctx context.Context) error {
				return runTogether(ctx, serveConsole, func(ctx context.Context) error {
					return serveLocalSocket(ctx, localListener, anasGID, localHandler, logger)
				})
			}
		}
	}
	if config.MailInstallSocket == nil {
		return serveManagement(ctx)
	}
	if serviceAPI == nil {
		closeRootListeners(listeners)
		return errors.New("mail install socket requires the service API")
	}
	socketOptions := directOptions
	socketOptions.Security.HostAllowed = (httpapi.MailInstallSocketHostPolicy{Port: config.Port, AllowedDNSHosts: config.AllowedDNSHosts}).Allowed
	socketHandler, err := httpapi.New(socketOptions)
	if err != nil {
		closeRootListeners(listeners)
		return fmt.Errorf("configure mail install socket routes: %w", err)
	}
	mailListener, err := listenMailInstallSocket(config.MailInstallSocket.Directory, uint32(config.MailInstallSocket.GroupID))
	if err != nil {
		closeRootListeners(listeners)
		return fmt.Errorf("configure mail install socket: %w", err)
	}
	defer func() {
		if err := mailListener.Close(); err != nil {
			result = errors.Join(result, err)
		}
	}()
	serviceContext, cancelServices := context.WithCancel(ctx)
	defer cancelServices()
	results := make(chan error, 2)
	go func() { results <- serveManagement(serviceContext) }()
	go func() { results <- serveMailInstallSocket(serviceContext, mailListener, socketHandler, tlsConfig) }()
	first := <-results
	cancelServices()
	second := <-results
	if first != nil {
		return first
	}
	return second
}

func advanceToEnrollmentIfReady(
	ctx context.Context,
	stateStore *consolestate.Store,
	authStore *consoleauth.Store,
	currentTarget func(context.Context) (httpapi.EnrollmentTarget, error),
) (bool, error) {
	if currentTarget == nil {
		return false, errors.New("enrollment target provider is required")
	}
	state, err := stateStore.Current(ctx)
	if err != nil {
		return false, err
	}
	if state != consolestate.StateBootstrap {
		return false, nil
	}
	if _, err := currentTarget(ctx); err != nil {
		return false, nil
	}
	transactionID := consoleBootstrapTransactionID
	if current, err := authStore.CurrentBootstrapTransaction(ctx, consoleauth.StateBootstrap); err == nil {
		transactionID = current
	} else if !errors.Is(err, consoleauth.ErrSessionUnauthorized) && !errors.Is(err, consoleauth.ErrCredentialExpired) {
		return false, err
	}
	err = authStore.AdvanceToEnrollment(ctx, transactionID, consoleauth.EnrollmentRecoveryRoutePatterns(), func(ctx context.Context) error {
		_, err := stateStore.Transition(ctx, consolestate.StateEnrollment, "lego-certificate-monitor")
		return err
	})
	return err == nil, err
}

var errNoActiveDeployment = errors.New("no workspace has finished a deployment")

// anyWorkspaceDeployed reports whether a registered workspace has an active
// deployment; an unreadable state counts as not deployed.
func anyWorkspaceDeployed(registry *httpapi.Registry) bool {
	for _, id := range registry.IDs() {
		path, ok := registry.Resolve(id)
		if !ok {
			continue
		}
		if deployed, err := runner.WorkspaceHasActiveDeployment(path); err == nil && deployed {
			return true
		}
	}
	return false
}

func monitorEnrollmentCertificate(
	ctx context.Context,
	stateStore *consolestate.Store,
	authStore *consoleauth.Store,
	currentTarget func(context.Context) (httpapi.EnrollmentTarget, error),
	logger *log.Logger,
) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			state, err := stateStore.Current(ctx)
			if err != nil {
				if logger != nil {
					logger.Printf("read console state for certificate monitor: %v", err)
				}
				return
			}
			if state != consolestate.StateBootstrap {
				return
			}
			advanced, err := advanceToEnrollmentIfReady(ctx, stateStore, authStore, currentTarget)
			if err != nil {
				if logger != nil {
					logger.Printf("console enrollment transition failed: %v", err)
				}
				return
			}
			if advanced {
				if logger != nil {
					logger.Printf("validated lego certificate detected; console entered enrollment")
				}
				return
			}
		}
	}
}

func httpCapabilityState(state consolestate.State) (httpapi.ConsoleState, error) {
	switch state {
	case consolestate.StateBootstrap:
		return httpapi.StateBootstrap, nil
	case consolestate.StateEnrollment:
		return httpapi.StateEnrollment, nil
	case consolestate.StateFull:
		return httpapi.StateFull, nil
	default:
		return "", fmt.Errorf("unsupported persisted console state %q", state)
	}
}

func authCapabilityState(state consolestate.State) (consoleauth.ConsoleState, error) {
	switch state {
	case consolestate.StateBootstrap:
		return consoleauth.StateBootstrap, nil
	case consolestate.StateEnrollment:
		return consoleauth.StateEnrollment, nil
	case consolestate.StateFull:
		return consoleauth.StateFull, nil
	default:
		return "", fmt.Errorf("unsupported persisted console state %q", state)
	}
}

func directHostMode(mode consoleconfig.Mode) (httpapi.DirectMode, error) {
	switch mode {
	case consoleconfig.ModeLAN:
		return httpapi.DirectModeLAN, nil
	case consoleconfig.ModeLoopback:
		return httpapi.DirectModeLoopback, nil
	default:
		return "", fmt.Errorf("unsupported direct-listener mode %q", mode)
	}
}

func newTLSManager(config consoleconfig.TLSConfig, logger *log.Logger) (*consoletls.Manager, error) {
	options := consoletls.Options{
		CheckFile: consoletls.RootOwnedFileSecurityCheck,
		OnReloadError: func(err error) {
			if logger != nil {
				logger.Printf("console TLS reload failed; a previously validated certificate remains available: %v", err)
			}
		},
	}
	if config.Lego != nil {
		options.Lego = &consoletls.Candidate{
			CertificatePath:  config.Lego.Certificate,
			PrivateKeyPath:   config.Lego.PrivateKey,
			IssuerPath:       config.Lego.Issuer,
			TrustBundlePath:  config.Lego.TrustBundle,
			InternalCAPath:   config.Lego.InternalCA,
			IssuerMarkerPath: config.Lego.IssuerMark,
			BaseDomain:       config.Lego.BaseDomain,
		}
	}
	if config.Temporary != nil {
		options.Temporary = &consoletls.Candidate{
			CertificatePath:     config.Temporary.Certificate,
			PrivateKeyPath:      config.Temporary.PrivateKey,
			IssuerPath:          config.Temporary.Certificate,
			TrustBundlePath:     config.Temporary.Certificate,
			Source:              consoletls.SourceTemporary,
			RequiredDNSNames:    config.Temporary.DNSNames,
			RequiredIPAddresses: config.Temporary.IPAddresses,
		}
	}
	if options.Lego == nil && options.Temporary == nil {
		return nil, nil
	}
	manager, err := consoletls.NewManager(options)
	if err != nil {
		return nil, err
	}
	if err := manager.Reload(); err != nil && logger != nil {
		if current, ok := manager.Current(); ok {
			logger.Printf("preferred console TLS certificate is unavailable; starting with validated %s material: %v", current.Source(), err)
		} else {
			logger.Printf("no validated console TLS certificate is available yet: %v", err)
		}
	}
	return manager, nil
}

func configuredEnrollmentOrigin(config consoleconfig.Config) (string, error) {
	if config.TLS.Lego == nil {
		return "", errors.New("lego TLS is not configured")
	}
	host := "anas." + config.TLS.Lego.BaseDomain
	if config.Port == 443 {
		return consoleauth.NormalizeOrigin("https://" + host)
	}
	return consoleauth.NormalizeOrigin("https://" + net.JoinHostPort(host, strconv.Itoa(config.Port)))
}

func currentLegoEnrollmentTarget(ctx context.Context, manager *consoletls.Manager, origin string) (httpapi.EnrollmentTarget, error) {
	if err := ctx.Err(); err != nil {
		return httpapi.EnrollmentTarget{}, err
	}
	if manager == nil {
		return httpapi.EnrollmentTarget{}, consoletls.ErrNoCertificate
	}
	reloadErr := manager.Reload()
	snapshot, ok := manager.Current()
	if !ok || snapshot.Source() != consoletls.SourceInternal && snapshot.Source() != consoletls.SourceACME {
		if reloadErr != nil {
			return httpapi.EnrollmentTarget{}, reloadErr
		}
		return httpapi.EnrollmentTarget{}, errors.New("validated lego certificate is not ready")
	}
	return httpapi.EnrollmentTarget{Origin: origin, SPKISHA256: snapshot.SPKISHA256Hex()}, nil
}

func currentConsoleCertificate(ctx context.Context, manager *consoletls.Manager) (httpapi.CertificateMaterial, error) {
	if err := ctx.Err(); err != nil {
		return httpapi.CertificateMaterial{}, err
	}
	if manager == nil {
		return httpapi.CertificateMaterial{Issuer: httpapi.CertificateIssuerNone}, nil
	}
	snapshot, ok := manager.Current()
	if !ok {
		return httpapi.CertificateMaterial{Issuer: httpapi.CertificateIssuerNone}, nil
	}
	material := httpapi.CertificateMaterial{InternalCAPEM: snapshot.InternalCAPEM(), NotAfter: snapshot.NotAfter()}
	switch snapshot.Source() {
	case consoletls.SourceInternal:
		material.Issuer = httpapi.CertificateIssuerInternal
	case consoletls.SourceACME:
		material.Issuer = httpapi.CertificateIssuerACME
	case consoletls.SourceTemporary:
		material.Issuer = httpapi.CertificateIssuerTemporary
	default:
		return httpapi.CertificateMaterial{}, fmt.Errorf("unsupported console certificate source %q", snapshot.Source())
	}
	return material, nil
}

func selectedConnectionEnrollmentTarget(ctx context.Context, origin string) (httpapi.EnrollmentTarget, error) {
	digest, err := selectedConnectionSPKI(ctx)
	if err != nil {
		return httpapi.EnrollmentTarget{}, err
	}
	return httpapi.EnrollmentTarget{Origin: origin, SPKISHA256: digest}, nil
}

func dynamicTLSConfig(manager *consoletls.Manager) *tls.Config {
	return &tls.Config{
		MinVersion:             tls.VersionTLS12,
		NextProtos:             []string{"http/1.1"},
		SessionTicketsDisabled: true,
		GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			if manager == nil {
				return nil, consoletls.ErrNoCertificate
			}
			certificate, err := manager.GetCertificate(hello)
			if err != nil {
				return nil, err
			}
			if err := recordSelectedCertificate(hello, certificate); err != nil {
				return nil, err
			}
			return certificate, nil
		},
	}
}

func newHTTPServer(address string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
}
