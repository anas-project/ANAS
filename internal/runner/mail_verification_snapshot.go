package runner

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/anas-project/ANAS/internal/dotenv"
	"github.com/anas-project/ANAS/internal/securefs"
	"github.com/anas-project/ANAS/modules/mail/access"
	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/smtpconfig"
	"gopkg.in/yaml.v3"
)

type mailBindingDisk struct {
	observation mailBindingObservation
	docker      mailBindingDockerPlan
}

func (mailBindingDisk) String() string     { return "[private mail binding snapshot]" }
func (v mailBindingDisk) GoString() string { return v.String() }

func observeMailVerificationBinding(ctx context.Context, workspace string) mailBindingObservation {
	return observeMailVerificationBindingWith(ctx, workspace, readMailBindingDisk, observeMailBindingDocker)
}

func observeMailVerificationBindingWith(ctx context.Context, workspace string,
	read func(context.Context, string) mailBindingDisk,
	probe func(context.Context, mailBindingDockerPlan) ([sha256.Size]byte, string)) mailBindingObservation {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	before := read(ctx, workspace)
	if before.observation.state != "complete" {
		return before.observation
	}
	// No runtime lock is held while waiting on Docker. Normal lifecycle writes
	// take the exclusive lock; a second complete snapshot detects their drift.
	instances, reason := probe(ctx, before.docker)
	if reason != "" {
		state := "unknown"
		if reason == "runtime_binding_mismatch" {
			state = "mismatch"
		}
		return mailBindingFailure(state, reason).observation
	}
	after := read(ctx, workspace)
	if after.observation.state != "complete" {
		return after.observation
	}
	if reason := mailBindingChanged(before.observation.versions, after.observation.versions); reason != "" {
		return mailBindingFailure("mismatch", reason).observation
	}
	if before.docker != after.docker || ctx.Err() != nil {
		return mailBindingFailure("unknown", "observation_unavailable").observation
	}
	after.observation.versions.instances = instances
	return after.observation
}

func mailBindingFailure(state, reason string) mailBindingDisk {
	return mailBindingDisk{observation: mailBindingObservation{state: state, reason: reason}}
}

func readMailBindingDisk(ctx context.Context, workspace string) mailBindingDisk {
	if ctx == nil || !filepath.IsAbs(workspace) || filepath.Clean(workspace) != workspace {
		return mailBindingFailure("unknown", "workspace_unavailable")
	}
	canonical, err := filepath.EvalSymlinks(workspace)
	if err != nil || canonical != workspace {
		return mailBindingFailure("unknown", "workspace_unavailable")
	}
	base := stateDir(workspace)
	// Requiring an existing layout and opening only its existing lock avoids
	// initializing or repairing a workspace as a side effect of this read.
	if !mailBindingDirectory(base) || !mailBindingDirectory(filepath.Join(base, "state")) {
		return mailBindingFailure("unknown", "workspace_unavailable")
	}
	lockCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	unlock, err := acquireMailBindingReadLock(lockCtx, base)
	if err != nil {
		reason := "workspace_unavailable"
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			reason = "workspace_busy"
		}
		return mailBindingFailure("unknown", reason)
	}
	defer unlock()
	return readMailBindingDiskLocked(lockCtx, workspace)
}

// acquireMailBindingReadLock never creates a lock or changes runtime layout.
// The lifecycle helpers intentionally initialize and recover state; this read
// must instead fail closed when the existing private lock is unavailable.
func acquireMailBindingReadLock(ctx context.Context, base string) (func(), error) {
	if ctx == nil {
		return nil, errors.New("mail binding context unavailable")
	}
	checkDirectories := func() error {
		for _, path := range []string{base, filepath.Join(base, "state")} {
			info, err := os.Lstat(path)
			if err != nil {
				return err
			}
			if err := securefs.ValidateDirectoryInfo(info, "mail binding runtime directory"); err != nil {
				return err
			}
		}
		return nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := checkDirectories(); err != nil {
		return nil, err
	}
	path := filepath.Join(base, "state", "lock")
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	if err := securefs.VerifyOpenNamedFile(file, path, "mail binding runtime lock"); err != nil {
		_ = file.Close()
		return nil, err
	}
	for {
		if err = ctx.Err(); err != nil {
			_ = file.Close()
			return nil, err
		}
		err = syscall.Flock(int(file.Fd()), syscall.LOCK_SH|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EAGAIN) {
			_ = file.Close()
			return nil, err
		}
		timer := time.NewTimer(runtimeLockRetryDelay)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			_ = file.Close()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	unlock := func() {
		_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
		_ = file.Close()
	}
	checkErr := securefs.VerifyOpenNamedFile(file, path, "mail binding runtime lock")
	if checkErr == nil {
		checkErr = checkDirectories()
	}
	if checkErr == nil {
		checkErr = ctx.Err()
	}
	if checkErr != nil {
		unlock()
		return nil, checkErr
	}
	return unlock, nil
}

func readMailBindingDiskLocked(ctx context.Context, workspace string) mailBindingDisk {
	base := stateDir(workspace)
	if _, err := os.Lstat(configTransactionDirectory(workspace)); !os.IsNotExist(err) {
		return mailBindingFailure("unknown", "configuration_transaction")
	}
	current, err := readManagedConfigSnapshot(workspace)
	if err != nil || !current.managed || !validManagedConfigValidator(current.validator) {
		return mailBindingFailure("unknown", "managed_configuration_unavailable")
	}
	store, secretBytes, _, err := loadSecretStoreSnapshot(base)
	if err != nil {
		return mailBindingFailure("unknown", "managed_configuration_unavailable")
	}
	defer clear(secretBytes)
	activeRaw, _, err := mailBindingReadFile(ctx, activeStatePath(base), 1<<20, false)
	var active activeDeploymentState
	if err != nil || mailBindingYAML(activeRaw, &active) != nil || active.APIVersion != activeStateVersion ||
		active.ActiveDeployment == "" || validateDeploymentID(active.ActiveDeployment) != nil ||
		active.RuntimeStatus != "running" || active.Transaction != "" {
		return mailBindingFailure("unknown", "runtime_transition")
	}
	if !mailBindingNoContainerTransaction(ctx, base) {
		return mailBindingFailure("unknown", "runtime_transition")
	}
	if pending, err := unfinishedCredentialRotation(base); err != nil || pending != nil {
		return mailBindingFailure("unknown", "credential_rotation")
	}
	deploymentRoot := filepath.Join(base, "deployments", active.ActiveDeployment)
	if !mailBindingDirectories(workspace, deploymentRoot) {
		return mailBindingFailure("unknown", "frozen_artifact_unavailable")
	}
	manifestRaw, _, err := mailBindingReadFile(ctx, filepath.Join(deploymentRoot, "deployment.yml"), 8<<20, false)
	var manifest deploymentManifest
	if err != nil || mailBindingYAML(manifestRaw, &manifest) != nil ||
		!supportedDeploymentVersion(manifest.APIVersion) || manifest.ID != active.ActiveDeployment ||
		deployment.ValidateFileAccessManifest(&manifest) != nil {
		return mailBindingFailure("unknown", "frozen_artifact_unavailable")
	}
	// This digest is an internal exact-byte comparison only. It is neither a
	// Secret version nor an API validator and never leaves this host.
	if manifest.ConfigFingerprint != fmt.Sprintf("sha256:%x", sha256.Sum256(current.configBytes)) {
		return mailBindingFailure("mismatch", "desired_not_applied")
	}
	module, ok := manifest.Modules["mail"]
	if !ok || module.Name != "mail" || module.RuntimeType != "compose" || module.ComposeFile == "" ||
		filepath.Base(module.ComposeFile) != module.ComposeFile || module.ComposeFile == "." ||
		module.Version == "" || module.Revision < 1 {
		return mailBindingFailure("unknown", "frozen_artifact_unavailable")
	}
	artifact := module.ArtifactDeployment
	if artifact == "" {
		artifact = manifest.ID
	}
	if validateDeploymentID(artifact) != nil || requireLocalDeploymentWorkspace(base, manifest.ID) != nil {
		return mailBindingFailure("unknown", "frozen_artifact_unavailable")
	}
	artifactRoot := filepath.Join(base, "deployments", artifact)
	mailRoot := filepath.Join(artifactRoot, "modules", "mail")
	if !mailBindingDirectories(workspace, mailRoot) {
		return mailBindingFailure("unknown", "frozen_artifact_unavailable")
	}
	frozenDigest, err := mailBindingArtifactDigest(ctx, mailRoot, artifactRoot)
	if err != nil || frozenDigest != module.RenderDigest {
		return mailBindingFailure("unknown", "frozen_artifact_unavailable")
	}
	envRaw, _, err := mailBindingReadFile(ctx, filepath.Join(mailRoot, ".env"), 2<<20, true)
	if err != nil {
		return mailBindingFailure("unknown", "frozen_artifact_unavailable")
	}
	defer clear(envRaw)
	env, err := mailBindingParseEnv(envRaw)
	if err != nil || env["MODULE_NAME"] != "mail" || filepath.Clean(env["DATA_PATH"]) != dataDir(workspace) {
		return mailBindingFailure("unknown", "frozen_artifact_unavailable")
	}
	if !mailBindingDesiredInputsManaged(workspace, current, store) {
		return mailBindingFailure("unknown", "managed_configuration_unavailable")
	}
	// Frozen credential projections include provider-neutral aliases. Compare
	// current values privately, never managed_input.Generation or public hashes.
	for _, credential := range manifest.Credentials {
		for _, projection := range credential.Projections {
			if projection.Module != "mail" {
				continue
			}
			value, present := store.values[credential.SecretKey]
			if !present || value == "" || env[projection.EnvKey] != value {
				return mailBindingFailure("mismatch", "secret_not_applied")
			}
		}
	}
	for key, value := range store.values {
		if projected, exists := env[key]; exists && projected != value {
			return mailBindingFailure("mismatch", "secret_not_applied")
		}
	}
	runtimeRoot := filepath.Join(base, "runtime-state", "deployments", artifact, "mail")
	rawPath := env["ANAS_MODULE_RUNTIME_STATE_PATH"]
	if rawPath == "" {
		return mailBindingFailure("unknown", "runtime_binding_unavailable")
	}
	resolved := rawPath
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(mailRoot, resolved)
	}
	if filepath.Clean(resolved) != runtimeRoot || !mailBindingDirectories(workspace, runtimeRoot) {
		return mailBindingFailure("unknown", "runtime_binding_unavailable")
	}
	identityDir, dmsDir := filepath.Join(runtimeRoot, "identity"), filepath.Join(runtimeRoot, "dms")
	if !mailBindingDirectory(identityDir) || !mailBindingDirectory(dmsDir) {
		return mailBindingFailure("unknown", "runtime_binding_unavailable")
	}
	identityRaw, identityInfo, err := mailBindingReadFile(ctx, filepath.Join(identityDir, "config.json"), 65536, true)
	if err != nil {
		return mailBindingFailure("unknown", "runtime_binding_unavailable")
	}
	defer clear(identityRaw)
	dmsRaw, dmsInfo, err := mailBindingReadFile(ctx, filepath.Join(dmsDir, "config.json"), 65536, true)
	if err != nil {
		return mailBindingFailure("unknown", "runtime_binding_unavailable")
	}
	defer clear(dmsRaw)
	public, policyRaw, reason := mailBindingRuntimeFields(env, store, identityRaw, dmsRaw)
	if reason != "" {
		state := "unknown"
		if reason == "secret_not_applied" || reason == "policy_not_applied" {
			state = "mismatch"
		}
		return mailBindingFailure(state, reason)
	}
	project, err := composeProjectName("mail", env)
	if err != nil || ctx.Err() != nil {
		return mailBindingFailure("unknown", "observation_unavailable")
	}
	public.DesiredConfigVersion, public.DeploymentID, public.MailArtifactID = current.validator, manifest.ID, artifact
	public.MailVersion, public.MailRevision = module.Version, module.Revision
	return mailBindingDisk{
		observation: mailBindingObservation{state: "complete", reason: "bound", public: public, versions: mailBindingVersions{
			configVersion: current.validator, deployment: manifest.ID, artifact: artifact,
			config: mailBindingHash(current.configBytes, current.stateBytes), secrets: mailBindingHash(secretBytes),
			frozen: mailBindingHash(activeRaw, manifestRaw, []byte(frozenDigest)),
			policy: mailBindingHash(policyRaw), runtime: mailBindingHash(identityRaw, dmsRaw, []byte(identityInfo.ModTime().UTC().Format(time.RFC3339Nano)), []byte(dmsInfo.ModTime().UTC().Format(time.RFC3339Nano))),
		}},
		docker: mailBindingDockerPlan{project: project, artifactDir: mailRoot, composeFile: module.ComposeFile,
			identityDir: identityDir, dmsDir: dmsDir, identityWritten: identityInfo.ModTime(), dmsWritten: dmsInfo.ModTime()},
	}
}

func mailBindingDesiredInputsManaged(workspace string, current managedConfigSnapshot, store *secretStore) bool {
	service, ok := NewWorkspaceConfigService(workspace).(*workspaceConfigApplication)
	if !ok {
		return false
	}
	reg, err := service.registry()
	if err != nil {
		return false
	}
	_, root, _, err := privateConfigDocument(current.configBytes, reg, store)
	if err != nil {
		return false
	}
	for _, spec := range []struct {
		name, key string
		limit     int
	}{
		{"ingress_credentials", "MAIL_INGRESS_CREDENTIALS", 65536},
		{"outbound_passwords", "MAIL_OUTBOUND_PASSWORDS", 8192},
	} {
		target, err := resolveConfigTarget("mail."+spec.name, reg)
		policy := policyForTarget(target, reg)
		module, exists := reg["mail"]
		if err != nil || !exists || !policy.Sensitive || !policy.StoreInput ||
			moduleParamEnvKey("mail", module.EnvPrefix, module.Exports, target.Parameter) != spec.key {
			return false
		}
		for _, path := range sensitiveConfigYAMLPaths(target, spec.key) {
			if nodeAtYAMLPath(root, path) != nil {
				return false
			}
		}
		if value, present := store.values[spec.key]; present {
			metadata := store.metadata[spec.key]
			if value == "" || len(value) > spec.limit || metadata.Owner != "mail" || metadata.Kind != "managed_input" {
				return false
			}
		}
	}
	for _, key := range []string{"MAIL_INGRESS_SOURCES", "MAIL_INGRESS_CREDENTIALS", "MAIL_INGRESS_CAPACITY_BYTES", "MAIL_OUTBOUND_ROUTING", "MAIL_OUTBOUND_PASSWORDS", "MAIL_NATIVE_INBOUND"} {
		if nodeAtYAMLPath(root, []string{"env", key}) != nil {
			return false
		}
	}
	return true
}

type mailBindingIdentity struct {
	URL, CAFile, Language, PortalURL string
	OIDC                             struct{ Issuer, ClientID, Callback string }
	Directory                        struct{ URL, BindDN, BindPassword, BaseDN, UsersDN, GroupsDN, MailDomain string }
	Webmail                          struct{ URL, ServiceToken string }
	Protocol                         struct {
		InternalURL, CertFile, KeyFile, DovecotToken, SenderToken string
		SendPerMinute                                             int
	}
	DMS                               struct{ URL, ServiceToken string }
	MailAccessLimits                  access.Limits
	DirectoryEvents, CompanyDirectory bool
	AdmissionGroups                   []mailBindingAdmissionGroup
	Sources                           []ingress.RuntimeSource
	IngressCapacityBytes              int64
	NativeInbound                     *dms.NativeInboundConfig
	Addresses                         struct {
		BindDN       string               `json:"bind_dn"`
		BindPassword string               `json:"bind_password"`
		Policy       directorymail.Policy `json:"policy"`
	}
	AllowedDomains []string
}
type mailBindingAdmissionGroup struct {
	Role, DN string
}
type mailBindingDMS struct {
	Host, Token, CertFile, KeyFile string
	CapacityBytes                  int64
	Runtime                        struct{ GoURL, DovecotToken, SenderToken, CAFile string }
	Outbound                       smtpconfig.Config
	NativeInbound                  *dms.NativeInboundConfig
}

func mailBindingRuntimeFields(env map[string]string, store *secretStore, identityRaw, dmsRaw []byte) (application.MailVerificationPublicBinding, []byte, string) {
	var public application.MailVerificationPublicBinding
	var identity mailBindingIdentity
	var native mailBindingDMS
	if mailBindingJSON(identityRaw, &identity) != nil || mailBindingJSON(dmsRaw, &native) != nil {
		return public, nil, "runtime_binding_unavailable"
	}
	policy, err := directorymail.ParsePolicyJSON(env["SAMBA_DC_MAIL_MANAGEMENT_POLICY"])
	if err != nil || !reflect.DeepEqual(identity.Addresses.Policy, policy) ||
		!reflect.DeepEqual(identity.AllowedDomains, policy.Domains) ||
		identity.Protocol.SendPerMinute != policy.SendPerMinute || native.CapacityBytes != policy.CapacityBytes {
		return public, nil, "policy_not_applied"
	}
	nativeInbound, err := dms.ParseNativeInbound(env["MAIL_NATIVE_INBOUND"], policy.Domains)
	if err != nil || !reflect.DeepEqual(nativeInbound, identity.NativeInbound) ||
		!reflect.DeepEqual(nativeInbound, native.NativeInbound) {
		return public, nil, "policy_not_applied"
	}
	limits, err := access.ParseLimits(env["MAIL_ACCESS_LIMITS"])
	if err != nil || !reflect.DeepEqual(identity.MailAccessLimits, limits) {
		return public, nil, "policy_not_applied"
	}
	// These authorization groups and flags are produced by runtimeFiles, not
	// caller-selected policy. Prove the first loaded observation agrees too;
	// later private-byte drift detection alone cannot establish that agreement.
	for _, name := range []string{"SAMBA_DC_BASE_APP_DN", "SAMBA_DC_APP_ALL_DN", "SAMBA_DC_ADMIN_GROUP_DN"} {
		if env[name] == "" {
			return public, nil, "policy_not_applied"
		}
	}
	groups := []mailBindingAdmissionGroup{
		{Role: "application", DN: "CN=APP_mail," + env["SAMBA_DC_BASE_APP_DN"]},
		{Role: "all", DN: env["SAMBA_DC_APP_ALL_DN"]},
		{Role: "administrator", DN: env["SAMBA_DC_ADMIN_GROUP_DN"]},
	}
	if !reflect.DeepEqual(identity.AdmissionGroups, groups) || !identity.DirectoryEvents || !identity.CompanyDirectory {
		return public, nil, "policy_not_applied"
	}
	sources, err := ingress.ParseSources(env["MAIL_INGRESS_SOURCES"], store.values["MAIL_INGRESS_CREDENTIALS"], policy.Domains)
	if err != nil || !reflect.DeepEqual(sources, identity.Sources) ||
		env["MAIL_INGRESS_CREDENTIALS"] != store.values["MAIL_INGRESS_CREDENTIALS"] {
		return public, nil, "secret_not_applied"
	}
	outbound, err := smtpconfig.Parse(env["MAIL_OUTBOUND_ROUTING"], store.values["MAIL_OUTBOUND_PASSWORDS"])
	if err != nil || !reflect.DeepEqual(outbound, native.Outbound) ||
		env["MAIL_OUTBOUND_PASSWORDS"] != store.values["MAIL_OUTBOUND_PASSWORDS"] {
		return public, nil, "secret_not_applied"
	}
	totalValue := env["MAIL_INGRESS_CAPACITY_BYTES"]
	if totalValue == "" {
		totalValue = "0"
	}
	total, err := strconv.ParseInt(totalValue, 10, 64)
	if err != nil || strconv.FormatInt(total, 10) != totalValue || ingress.ValidateCapacity(sources, total) != nil || identity.IngressCapacityBytes != total {
		return public, nil, "policy_not_applied"
	}
	expected := map[string]string{
		"MAIL_WEBMAIL_SERVICE_SECRET": identity.Webmail.ServiceToken,
		"MAIL_DOVECOT_SERVICE_SECRET": identity.Protocol.DovecotToken,
		"MAIL_SENDER_SERVICE_SECRET":  identity.Protocol.SenderToken,
		"MAIL_DMS_SERVICE_SECRET":     identity.DMS.ServiceToken,
	}
	seen := map[string]bool{}
	for key, actual := range expected {
		value := store.values[key]
		if len(value) != 64 || !mailBindingDockerID.MatchString(value) || value != actual || seen[value] {
			return public, nil, "secret_not_applied"
		}
		seen[value] = true
	}
	if native.Token != identity.DMS.ServiceToken || native.Runtime.DovecotToken != identity.Protocol.DovecotToken || native.Runtime.SenderToken != identity.Protocol.SenderToken ||
		identity.Directory.BindPassword != env["SAMBA_DC_LDAP_BIND_PASSWORD"] || identity.Directory.BindPassword == "" ||
		identity.Addresses.BindPassword != env["SAMBA_DC_MAIL_ADDRESS_BIND_PASSWORD"] || identity.Addresses.BindPassword == "" {
		return public, nil, "secret_not_applied"
	}
	for _, name := range []string{"ANAS_TLS_TRUST_BUNDLE_NAME", "LEGO_CERT_NAME", "LEGO_KEY_NAME"} {
		value := env[name]
		if value == "" || filepath.Base(value) != value || value == "." || value == ".." || strings.ContainsAny(value, "\x00\r\n\\\"' $") {
			return public, nil, "runtime_binding_unavailable"
		}
	}
	if identity.URL != env["MAIL_URL"] || identity.URL == "" || identity.Webmail.URL != env["MAIL_WEBMAIL_URL"] ||
		identity.Language != env["MAIL_LANGUAGE"] || identity.Language == "" ||
		identity.PortalURL != env["USER_PORTAL_URL"] || identity.PortalURL == "" ||
		identity.OIDC.Issuer != env["ANAS_IAM_BINDING__MAIL__OIDC_ISSUER_URL"] || identity.OIDC.Issuer == "" ||
		identity.OIDC.ClientID != "anas-mail" || identity.OIDC.Callback != identity.URL+"/oidc/callback" ||
		identity.CAFile != "/certs/"+env["ANAS_TLS_TRUST_BUNDLE_NAME"] ||
		identity.Protocol.CertFile != "/certs/"+env["LEGO_CERT_NAME"] || identity.Protocol.KeyFile != "/certs/"+env["LEGO_KEY_NAME"] ||
		identity.Protocol.InternalURL != "https://"+env["MAIL_DOMAIN"]+":8443" || native.Runtime.GoURL != identity.Protocol.InternalURL ||
		identity.DMS.URL != "https://"+env["MAIL_DMS_HOST"]+":9443" || native.Host != env["MAIL_DMS_HOST"]+":9443" ||
		identity.Directory.URL != env["SAMBA_DC_LDAPS_SERVER_URL_PORT"] || identity.Directory.BindDN != env["SAMBA_DC_LDAP_BIND_DN"] ||
		identity.Directory.BaseDN != env["SAMBA_DC_BASE_DN"] || identity.Directory.UsersDN != env["SAMBA_DC_BASE_USERS_DN"] ||
		identity.Directory.GroupsDN != env["SAMBA_DC_BASE_GROUPS_DN"] || identity.Directory.MailDomain != env["SAMBA_DC_MAIL_DOMAIN"] ||
		identity.Addresses.BindDN != env["SAMBA_DC_MAIL_ADDRESS_BIND_DN"] ||
		native.Runtime.CAFile != identity.CAFile || native.CertFile != identity.Protocol.CertFile || native.KeyFile != identity.Protocol.KeyFile {
		return public, nil, "runtime_binding_unavailable"
	}
	public.MailOrigin, public.WebmailOrigin, public.IngressCapacityBytes = identity.URL, identity.Webmail.URL, total
	public.Limits = application.MailVerificationLimits{Domains: append([]string(nil), policy.Domains...), MaxAdditional: policy.MaxAdditional, MaxAliases: policy.MaxAliases, CapacityBytes: policy.CapacityBytes, SendPerMinute: policy.SendPerMinute}
	if nativeInbound != nil && nativeInbound.ReceivingMode == "direct" {
		if len(sources) != 0 {
			return public, nil, "policy_not_applied"
		}
		public.NativeDirect = &application.MailVerificationNativeDirect{Generation: nativeInbound.Generation, SMTPHost: nativeInbound.SMTPHost}
	}
	public.Sources = make([]application.MailVerificationSource, 0, len(sources))
	for _, source := range sources {
		public.Sources = append(public.Sources, application.MailVerificationSource{ID: source.ID, Generation: source.Generation, Provider: source.Provider, Mode: source.Mode, Origin: source.Origin, Domains: append([]string(nil), source.Domains...), CapacityBytes: source.CapacityBytes, DeliveredDays: source.DeliveredDays, Notifications: source.Notifications})
	}
	public.Outbound.Default, public.Outbound.Domains = outbound.Default, map[string]string{}
	for domain, profile := range outbound.Domains {
		public.Outbound.Domains[domain] = profile
	}
	public.Outbound.Profiles = make([]application.MailVerificationOutboundProfile, 0, len(outbound.Profiles))
	for _, profile := range outbound.Profiles {
		public.Outbound.Profiles = append(public.Outbound.Profiles, application.MailVerificationOutboundProfile{ID: profile.ID, Provider: profile.Provider, Host: profile.Host, Port: profile.Port, TLS: profile.TLS, UsesAuthentication: profile.Username != ""})
	}
	policyRaw, err := json.Marshal(struct {
		Policy  directorymail.Policy
		Access  access.Limits
		Ingress int64
	}{policy, limits, total})
	if err != nil {
		return public, nil, "policy_not_applied"
	}
	return public, policyRaw, ""
}

func mailBindingYAML(raw []byte, value any) error {
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	decoder.KnownFields(true)
	if decoder.Decode(value) != nil {
		return errors.New("mail binding unavailable")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return errors.New("mail binding unavailable")
	}
	return nil
}

func mailBindingJSON(raw []byte, value any) error {
	// Reject duplicate and case-folded duplicate keys at every depth before
	// decoding the exact, bounded private runtime schema.
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var visit func(int) error
	visit = func(depth int) error {
		if depth > 32 {
			return errors.New("mail binding unavailable")
		}
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		delim, composite := token.(json.Delim)
		if !composite {
			return nil
		}
		switch delim {
		case '{':
			seen := map[string]bool{}
			for decoder.More() {
				key, err := decoder.Token()
				if err != nil {
					return err
				}
				text, ok := key.(string)
				if !ok || seen[strings.ToLower(text)] {
					return errors.New("mail binding unavailable")
				}
				seen[strings.ToLower(text)] = true
				if err := visit(depth + 1); err != nil {
					return err
				}
			}
		case '[':
			for decoder.More() {
				if err := visit(depth + 1); err != nil {
					return err
				}
			}
		default:
			return errors.New("mail binding unavailable")
		}
		_, err = decoder.Token()
		return err
	}
	if visit(0) != nil {
		return errors.New("mail binding unavailable")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return errors.New("mail binding unavailable")
	}
	typed := json.NewDecoder(bytes.NewReader(raw))
	typed.DisallowUnknownFields()
	if typed.Decode(value) != nil {
		return errors.New("mail binding unavailable")
	}
	return nil
}

func mailBindingParseEnv(raw []byte) (map[string]string, error) {
	env := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || !envKeyPattern.MatchString(key) {
			return nil, errors.New("mail binding unavailable")
		}
		if _, exists := env[key]; exists {
			return nil, errors.New("mail binding unavailable")
		}
		decoded, err := dotenv.Unquote(value)
		if err != nil {
			return nil, errors.New("mail binding unavailable")
		}
		env[key] = decoded
	}
	return env, nil
}

func mailBindingDirectory(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsDir() && info.Mode()&os.ModeSymlink == 0
}
func mailBindingDirectories(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return false
	}
	if !mailBindingDirectory(root) {
		return false
	}
	for _, part := range strings.Split(rel, string(os.PathSeparator)) {
		if part == "" || part == "." || part == ".." {
			return false
		}
		root = filepath.Join(root, part)
		if !mailBindingDirectory(root) {
			return false
		}
	}
	return true
}
func mailBindingReadFile(ctx context.Context, path string, limit int64, private bool) ([]byte, os.FileInfo, error) {
	if ctx.Err() != nil {
		return nil, nil, errors.New("mail binding unavailable")
	}
	before, err := os.Lstat(path)
	if err != nil || !before.Mode().IsRegular() {
		return nil, nil, errors.New("mail binding unavailable")
	}
	body, _, present, mode, err := readConfigTransactionTarget(path, limit)
	if err != nil || !present || mode&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 || private && mode.Perm()&0077 != 0 {
		return nil, nil, errors.New("mail binding unavailable")
	}
	info, err := os.Lstat(path)
	if err != nil || !configTransactionSameFileVersion(before, info) || !info.Mode().IsRegular() || info.Size() != int64(len(body)) || info.Mode() != mode || ctx.Err() != nil {
		clear(body)
		return nil, nil, errors.New("mail binding unavailable")
	}
	return body, info, nil
}

func mailBindingArtifactDigest(ctx context.Context, root, deploymentRoot string) (string, error) {
	paths := []string{}
	var total int64
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil || ctx.Err() != nil {
			return errors.New("mail binding unavailable")
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return errors.New("mail binding unavailable")
		}
		if entry.IsDir() {
			return nil
		}
		if len(paths) >= 4096 {
			return errors.New("mail binding unavailable")
		}
		paths = append(paths, path)
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(paths)
	hash := sha256.New()
	for _, path := range paths {
		body, _, err := mailBindingReadFile(ctx, path, 64<<20, false)
		if err != nil {
			return "", err
		}
		total += int64(len(body))
		if total > 128<<20 {
			return "", errors.New("mail binding unavailable")
		}
		rel, _ := filepath.Rel(root, path)
		body = bytes.ReplaceAll(body, []byte(deploymentRoot), []byte("$ANAS_DEPLOYMENT"))
		runtimeState := filepath.ToSlash(filepath.Join("runtime-state", "deployments", filepath.Base(deploymentRoot)))
		body = bytes.ReplaceAll(body, []byte(runtimeState), []byte("runtime-state/deployments/$ANAS_DEPLOYMENT"))
		body = bytes.ReplaceAll(body, []byte(filepath.Base(deploymentRoot)), []byte("$ANAS_DEPLOYMENT_ID"))
		hash.Write([]byte(filepath.ToSlash(rel)))
		hash.Write([]byte{0})
		hash.Write(body)
		hash.Write([]byte{0})
		clear(body)
	}
	return fmt.Sprintf("sha256:%x", hash.Sum(nil)), nil
}

func mailBindingNoContainerTransaction(ctx context.Context, base string) bool {
	directory := transactionsDir(base)
	if _, err := os.Lstat(directory); os.IsNotExist(err) {
		return true
	}
	if !mailBindingDirectory(directory) {
		return false
	}
	entries, err := os.ReadDir(directory)
	if os.IsNotExist(err) {
		return true
	}
	if err != nil || len(entries) > 4096 {
		return false
	}
	var total int
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yml") {
			continue
		}
		raw, _, err := mailBindingReadFile(ctx, filepath.Join(directory, entry.Name()), 1<<20, false)
		total += len(raw)
		if err != nil || total > 16<<20 {
			return false
		}
		if strings.HasPrefix(entry.Name(), "credential-") {
			continue
		}
		var txn containerTransaction
		if err != nil || yaml.Unmarshal(raw, &txn) != nil {
			return false
		}
		if txn.Kind == containerTransactionKind && (txn.State != containerTransactionRestored || txn.CleanupPending != "") {
			return false
		}
	}
	return true
}

func mailBindingHash(parts ...[]byte) [sha256.Size]byte {
	hash := sha256.New()
	for _, part := range parts {
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(part)))
		hash.Write(size[:])
		hash.Write(part)
	}
	var out [sha256.Size]byte
	copy(out[:], hash.Sum(nil))
	return out
}
