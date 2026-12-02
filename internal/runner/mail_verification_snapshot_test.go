// TEST_CASES: MAILMOD-T-111
package runner

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/anas-project/ANAS/modules/mail/access"
	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/smtpconfig"
	"gopkg.in/yaml.v3"
)

func bindingWrite(t *testing.T, path string, raw []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
}
func bindingJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
func bindingYAML(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := yaml.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func bindingRuntimeFixture(t *testing.T) (map[string]string, *secretStore, mailBindingIdentity, mailBindingDMS) {
	t.Helper()
	policy := directorymail.Policy{Domains: []string{"nas.test"}, Protected: []string{}, MaxAdditional: 2, MaxAliases: 3, CapacityBytes: 1 << 20, SendPerMinute: 20}
	if _, err := directorymail.ParsePolicyJSON(string(bindingJSON(t, policy))); err != nil {
		t.Fatal("invalid public policy fixture", err)
	}
	env := map[string]string{
		"MAIL_URL": "https://mail.nas.test", "MAIL_WEBMAIL_URL": "https://webmail.nas.test", "MAIL_DOMAIN": "mail.nas.test", "MAIL_DMS_HOST": "mailstore.nas.test",
		"SAMBA_DC_MAIL_MANAGEMENT_POLICY": string(bindingJSON(t, policy)), "MAIL_ACCESS_LIMITS": "{}", "MAIL_INGRESS_CAPACITY_BYTES": "0",
		"SAMBA_DC_LDAPS_SERVER_URL_PORT": "ldaps://directory.nas.test:636", "SAMBA_DC_LDAP_BIND_DN": "CN=mail-reader,OU=Services,DC=nas,DC=test",
		"SAMBA_DC_LDAP_BIND_PASSWORD": "synthetic-directory-private", "SAMBA_DC_MAIL_ADDRESS_BIND_DN": "CN=mail-writer,OU=Services,DC=nas,DC=test",
		"SAMBA_DC_MAIL_ADDRESS_BIND_PASSWORD": "synthetic-writer-private", "SAMBA_DC_BASE_DN": "DC=nas,DC=test", "SAMBA_DC_BASE_USERS_DN": "OU=Users,DC=nas,DC=test", "SAMBA_DC_BASE_GROUPS_DN": "OU=Groups,DC=nas,DC=test", "SAMBA_DC_MAIL_DOMAIN": "nas.test",
		"ANAS_TLS_TRUST_BUNDLE_NAME": "ca.crt", "LEGO_CERT_NAME": "mail.crt", "LEGO_KEY_NAME": "mail.key", "ANAS_IAM_BINDING__MAIL__OIDC_ISSUER_URL": "https://iam.nas.test",
		"SAMBA_DC_BASE_APP_DN": "OU=Applications,DC=nas,DC=test", "SAMBA_DC_APP_ALL_DN": "CN=all,OU=Groups,DC=nas,DC=test", "SAMBA_DC_ADMIN_GROUP_DN": "CN=admins,OU=Groups,DC=nas,DC=test",
		"MAIL_LANGUAGE": "en", "USER_PORTAL_URL": "https://portal.nas.test",
	}
	store := &secretStore{values: map[string]string{}, metadata: map[string]secretMetadata{}}
	for i, key := range []string{"MAIL_WEBMAIL_SERVICE_SECRET", "MAIL_DOVECOT_SERVICE_SECRET", "MAIL_SENDER_SERVICE_SECRET", "MAIL_DMS_SERVICE_SECRET"} {
		store.values[key] = strings.Repeat(fmt.Sprint(i+1), 64)
		store.metadata[key] = secretMetadata{Owner: "mail", Kind: "generated", Generation: 1}
	}
	var identity mailBindingIdentity
	identity.URL, identity.CAFile = env["MAIL_URL"], "/certs/ca.crt"
	identity.Language, identity.PortalURL = env["MAIL_LANGUAGE"], env["USER_PORTAL_URL"]
	identity.DirectoryEvents, identity.CompanyDirectory = true, true
	// The official empty ParseSources result is a non-nil slice; runtimeFiles
	// writes [] rather than null even when no source has been configured.
	identity.Sources = []ingress.RuntimeSource{}
	identity.AdmissionGroups = []mailBindingAdmissionGroup{
		{Role: "application", DN: "CN=APP_mail," + env["SAMBA_DC_BASE_APP_DN"]},
		{Role: "all", DN: env["SAMBA_DC_APP_ALL_DN"]},
		{Role: "administrator", DN: env["SAMBA_DC_ADMIN_GROUP_DN"]},
	}
	identity.OIDC = struct{ Issuer, ClientID, Callback string }{env["ANAS_IAM_BINDING__MAIL__OIDC_ISSUER_URL"], "anas-mail", env["MAIL_URL"] + "/oidc/callback"}
	identity.Webmail.URL, identity.Webmail.ServiceToken = env["MAIL_WEBMAIL_URL"], store.values["MAIL_WEBMAIL_SERVICE_SECRET"]
	identity.Protocol.InternalURL, identity.Protocol.CertFile, identity.Protocol.KeyFile = "https://mail.nas.test:8443", "/certs/mail.crt", "/certs/mail.key"
	identity.Protocol.DovecotToken, identity.Protocol.SenderToken, identity.Protocol.SendPerMinute = store.values["MAIL_DOVECOT_SERVICE_SECRET"], store.values["MAIL_SENDER_SERVICE_SECRET"], policy.SendPerMinute
	identity.DMS.URL, identity.DMS.ServiceToken = "https://mailstore.nas.test:9443", store.values["MAIL_DMS_SERVICE_SECRET"]
	identity.Addresses.BindDN, identity.Addresses.BindPassword, identity.Addresses.Policy = env["SAMBA_DC_MAIL_ADDRESS_BIND_DN"], env["SAMBA_DC_MAIL_ADDRESS_BIND_PASSWORD"], policy
	identity.AllowedDomains = policy.Domains
	identity.MailAccessLimits, _ = access.ParseLimits("{}")
	identity.Directory.URL, identity.Directory.BindDN, identity.Directory.BindPassword = env["SAMBA_DC_LDAPS_SERVER_URL_PORT"], env["SAMBA_DC_LDAP_BIND_DN"], env["SAMBA_DC_LDAP_BIND_PASSWORD"]
	identity.Directory.BaseDN, identity.Directory.UsersDN, identity.Directory.GroupsDN, identity.Directory.MailDomain = env["SAMBA_DC_BASE_DN"], env["SAMBA_DC_BASE_USERS_DN"], env["SAMBA_DC_BASE_GROUPS_DN"], env["SAMBA_DC_MAIL_DOMAIN"]
	var dms mailBindingDMS
	dms.Host, dms.Token, dms.CapacityBytes = "mailstore.nas.test:9443", identity.DMS.ServiceToken, policy.CapacityBytes
	dms.CertFile, dms.KeyFile = identity.Protocol.CertFile, identity.Protocol.KeyFile
	dms.Runtime.GoURL, dms.Runtime.DovecotToken, dms.Runtime.SenderToken, dms.Runtime.CAFile = identity.Protocol.InternalURL, identity.Protocol.DovecotToken, identity.Protocol.SenderToken, identity.CAFile
	dms.Outbound, _ = smtpconfig.Parse("", "")
	return env, store, identity, dms
}

func bindingWorkspaceFixture(t *testing.T) (string, string) {
	t.Helper()
	workspace, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	base := stateDir(workspace)
	bindingWrite(t, filepath.Join(base, "state", "lock"), nil)
	env, store, identity, dms := bindingRuntimeFixture(t)
	configRaw := []byte("module_source: official\nmodules:\n  mail: {}\nglobal:\n  base_domain: nas.test\n  email: admin@nas.test\n  timezone: UTC\n")
	bindingWrite(t, workspaceConfigPath(workspace), configRaw)
	bindingWrite(t, managedConfigStatePath(base), []byte(fmt.Sprintf("api_version: anas.config/v1\ndigest: sha256:%x\nvalidator: cfgv-%s\nupdated_by: test\n", sha256.Sum256(configRaw), strings.Repeat("1", 64))))
	artifact, active := "retained-artifact", "current-deployment"
	mailRoot := filepath.Join(base, "deployments", artifact, "modules", "mail")
	env["MODULE_NAME"], env["CONTAINER_PREFIX"], env["DATA_PATH"] = "mail", "owned_", dataDir(workspace)
	runtimeRoot := filepath.Join(base, "runtime-state", "deployments", artifact, "mail")
	env["ANAS_MODULE_RUNTIME_STATE_PATH"] = runtimeRoot
	module := []byte(`api_version: anas.module/v1
kind: Module
name: mail
version: 1.0.0
revision: 1
status: release
abi:
  supports: [anas.module-hook/v1]
runtime:
  type: compose
  compose_file: docker-compose.yml
config:
  types: {ingress_sources: string, ingress_credentials: string, outbound_routing: string, outbound_passwords: string}
  defaults: {ingress_sources: '', ingress_credentials: '', outbound_routing: '', outbound_passwords: ''}
  changes:
    ingress_sources: {effect: container_recreate}
    ingress_credentials: {effect: container_recreate, sensitive: true, store_input: true}
    outbound_routing: {effect: container_recreate}
    outbound_passwords: {effect: container_recreate, sensitive: true, store_input: true}
`)
	bindingWrite(t, filepath.Join(mailRoot, "module.yml"), module)
	bindingWrite(t, filepath.Join(mailRoot, "docker-compose.yml"), []byte("services: {}\n"))
	if err := writeEnv(filepath.Join(mailRoot, ".env"), env); err != nil {
		t.Fatal(err)
	}
	digest, err := normalizedModuleDigest(mailRoot, filepath.Dir(filepath.Dir(mailRoot)))
	if err != nil {
		t.Fatal(err)
	}
	manifest := deploymentManifest{APIVersion: deploymentAPIVersion, ID: active, ConfigFingerprint: fmt.Sprintf("sha256:%x", sha256.Sum256(configRaw)), Modules: map[string]deploymentModule{"mail": {Name: "mail", Version: "1.0.0", Revision: 1, RuntimeType: "compose", ComposeFile: "docker-compose.yml", ArtifactDeployment: artifact, RenderDigest: digest}}}
	bindingWrite(t, filepath.Join(base, "deployments", active, "deployment.yml"), bindingYAML(t, manifest))
	if err := writeEnv(filepath.Join(base, "deployments", active, "modules", globalEnvFile), map[string]string{"DATA_PATH": dataDir(workspace)}); err != nil {
		t.Fatal(err)
	}
	bindingWrite(t, activeStatePath(base), bindingYAML(t, activeDeploymentState{APIVersion: activeStateVersion, ActiveDeployment: active, RuntimeStatus: "running"}))
	moduleRoot := filepath.Join(workspace, "fixture-module-view")
	bindingWrite(t, filepath.Join(moduleRoot, "mail", "module.yml"), module)
	bindingWrite(t, filepath.Join(moduleRoot, "mail", "docker-compose.yml"), []byte("services: {}\n"))
	bindingWrite(t, filepath.Join(base, "module-view.json"), bindingJSON(t, map[string]string{"api_version": "anas.module-view/v1", "module_root": moduleRoot}))
	store.path = filepath.Join(base, "secrets.yml")
	bindingWrite(t, store.path, marshalSecretStore(store))
	bindingWrite(t, filepath.Join(runtimeRoot, "identity/config.json"), bindingJSON(t, identity))
	bindingWrite(t, filepath.Join(runtimeRoot, "dms/config.json"), bindingJSON(t, dms))
	return workspace, mailRoot
}

func TestMailVerificationSnapshotUsesRetainedArtifactWithoutRecovery(t *testing.T) {
	workspace, mailRoot := bindingWorkspaceFixture(t)
	beforeConfig, _ := os.ReadFile(workspaceConfigPath(workspace))
	beforeState, _ := os.ReadFile(managedConfigStatePath(stateDir(workspace)))
	disk := readMailBindingDisk(t.Context(), workspace)
	if disk.observation.state != "complete" || disk.observation.public.MailArtifactID != "retained-artifact" ||
		disk.observation.public.DeploymentID != "current-deployment" || disk.docker.artifactDir != mailRoot {
		t.Fatalf("retained snapshot rejected: %s/%s", disk.observation.state, disk.observation.reason)
	}
	if _, err := os.Stat(filepath.Join(stateDir(workspace), "deployments", "current-deployment", "modules", "mail")); !os.IsNotExist(err) {
		t.Fatal("test accidentally provided active module directory")
	}
	afterConfig, _ := os.ReadFile(workspaceConfigPath(workspace))
	afterState, _ := os.ReadFile(managedConfigStatePath(stateDir(workspace)))
	if !bytes.Equal(beforeConfig, afterConfig) || !bytes.Equal(beforeState, afterState) {
		t.Fatal("read mutated managed configuration")
	}
	public, _ := json.Marshal(disk.observation.public)
	for _, value := range []string{"synthetic-directory-private", "synthetic-writer-private", strings.Repeat("1", 64)} {
		if bytes.Contains(public, []byte(value)) && value != strings.Repeat("1", 64) {
			t.Fatal("private field in public binding")
		}
	}
}

func TestMailVerificationSnapshotRejectsUnmanagedPendingAndDrift(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*testing.T, string, string)
		want   string
	}{
		{"legacy cfgv", func(t *testing.T, w, m string) {
			p := managedConfigStatePath(stateDir(w))
			raw, _ := os.ReadFile(p)
			raw = bytes.Replace(raw, []byte("validator: cfgv-"+strings.Repeat("1", 64)+"\n"), nil, 1)
			bindingWrite(t, p, raw)
		}, "managed_configuration_unavailable"},
		{"config transaction", func(t *testing.T, w, m string) {
			if os.Mkdir(configTransactionDirectory(w), 0700) != nil {
				t.Fatal("fixture")
			}
		}, "configuration_transaction"},
		{"desired bytes unapplied", func(t *testing.T, w, m string) {
			raw, _ := os.ReadFile(workspaceConfigPath(w))
			raw = append(raw, []byte("# saved but not deployed\n")...)
			bindingWrite(t, workspaceConfigPath(w), raw)
			bindingWrite(t, managedConfigStatePath(stateDir(w)), []byte(fmt.Sprintf("api_version: anas.config/v1\ndigest: sha256:%x\nvalidator: cfgv-%s\n", sha256.Sum256(raw), strings.Repeat("2", 64))))
		}, "desired_not_applied"},
		{"frozen tamper", func(t *testing.T, w, m string) {
			bindingWrite(t, filepath.Join(m, "docker-compose.yml"), []byte("changed"))
		}, "frozen_artifact_unavailable"},
		{"private runtime symlink", func(t *testing.T, w, m string) {
			p := filepath.Join(stateDir(w), "runtime-state/deployments/retained-artifact/mail/identity/config.json")
			if os.Rename(p, p+".saved") != nil || os.Symlink(p+".saved", p) != nil {
				t.Fatal("fixture")
			}
		}, "runtime_binding_unavailable"},
		{"pending backup", func(t *testing.T, w, m string) {
			bindingWrite(t, transactionPath(stateDir(w), "backup-test"), bindingYAML(t, containerTransaction{Kind: containerTransactionKind, State: containerTransactionCleanupPending, CleanupPending: "mail"}))
		}, "runtime_transition"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, m := bindingWorkspaceFixture(t)
			tc.change(t, w, m)
			before, _ := os.ReadFile(managedConfigStatePath(stateDir(w)))
			got := readMailBindingDisk(context.Background(), w)
			after, _ := os.ReadFile(managedConfigStatePath(stateDir(w)))
			if got.observation.reason != tc.want || got.observation.state == "complete" || !bytes.Equal(before, after) {
				t.Fatalf("invalid snapshot accepted or migrated: %s", got.observation.reason)
			}
		})
	}
}

func TestMailVerificationRuntimeChecksPrivateCredentialsAndActualPolicy(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(map[string]string, *secretStore, *mailBindingIdentity, *mailBindingDMS)
		want   string
	}{
		{"matching", func(map[string]string, *secretStore, *mailBindingIdentity, *mailBindingDMS) {}, ""},
		{"service token", func(e map[string]string, s *secretStore, i *mailBindingIdentity, d *mailBindingDMS) {
			s.values["MAIL_DMS_SERVICE_SECRET"] = strings.Repeat("a", 64)
		}, "secret_not_applied"},
		{"smtp runtime", func(e map[string]string, s *secretStore, i *mailBindingIdentity, d *mailBindingDMS) {
			d.Outbound.Default = "unobserved"
		}, "secret_not_applied"},
		{"source runtime", func(e map[string]string, s *secretStore, i *mailBindingIdentity, d *mailBindingDMS) {
			e["MAIL_INGRESS_SOURCES"] = "[]"
			s.values["MAIL_INGRESS_CREDENTIALS"] = "{}"
		}, "secret_not_applied"},
		{"actual send policy", func(e map[string]string, s *secretStore, i *mailBindingIdentity, d *mailBindingDMS) {
			i.Protocol.SendPerMinute++
		}, "policy_not_applied"},
		{"actual capacity", func(e map[string]string, s *secretStore, i *mailBindingIdentity, d *mailBindingDMS) {
			d.CapacityBytes++
		}, "policy_not_applied"},
		{"native service binding", func(e map[string]string, s *secretStore, i *mailBindingIdentity, d *mailBindingDMS) {
			d.Runtime.SenderToken = "other"
		}, "secret_not_applied"},
		{"wrong origin", func(e map[string]string, s *secretStore, i *mailBindingIdentity, d *mailBindingDMS) {
			i.URL = "https://other.test"
		}, "runtime_binding_unavailable"},
		{"application admission changed", func(e map[string]string, s *secretStore, i *mailBindingIdentity, d *mailBindingDMS) {
			i.AdmissionGroups[0].DN = "CN=other," + e["SAMBA_DC_BASE_APP_DN"]
		}, "policy_not_applied"},
		{"administrator admission changed", func(e map[string]string, s *secretStore, i *mailBindingIdentity, d *mailBindingDMS) {
			i.AdmissionGroups[2].DN = e["SAMBA_DC_APP_ALL_DN"]
		}, "policy_not_applied"},
		{"admission role changed", func(e map[string]string, s *secretStore, i *mailBindingIdentity, d *mailBindingDMS) {
			i.AdmissionGroups[1].Role = "administrator"
		}, "policy_not_applied"},
		{"admission groups absent", func(e map[string]string, s *secretStore, i *mailBindingIdentity, d *mailBindingDMS) {
			i.AdmissionGroups = nil
		}, "policy_not_applied"},
		{"directory events disabled", func(e map[string]string, s *secretStore, i *mailBindingIdentity, d *mailBindingDMS) {
			i.DirectoryEvents = false
		}, "policy_not_applied"},
		{"company directory disabled", func(e map[string]string, s *secretStore, i *mailBindingIdentity, d *mailBindingDMS) {
			i.CompanyDirectory = false
		}, "policy_not_applied"},
		{"missing frozen admission", func(e map[string]string, s *secretStore, i *mailBindingIdentity, d *mailBindingDMS) {
			delete(e, "SAMBA_DC_ADMIN_GROUP_DN")
		}, "policy_not_applied"},
		{"language differs from producer", func(e map[string]string, s *secretStore, i *mailBindingIdentity, d *mailBindingDMS) {
			i.Language = "de"
		}, "runtime_binding_unavailable"},
		{"portal differs from producer", func(e map[string]string, s *secretStore, i *mailBindingIdentity, d *mailBindingDMS) {
			i.PortalURL = "https://other.test"
		}, "runtime_binding_unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, s, i, d := bindingRuntimeFixture(t)
			tc.change(e, s, &i, &d)
			_, _, reason := mailBindingRuntimeFields(e, s, bindingJSON(t, i), bindingJSON(t, d))
			if reason != tc.want {
				t.Fatalf("incorrect runtime reason: %s", reason)
			}
		})
	}
	var target map[string]any
	for _, raw := range []string{`{"a":1,"a":2}`, `{"a":{"b":1,"B":2}}`, `{"a":1}{"a":2}`} {
		if mailBindingJSON([]byte(raw), &target) == nil {
			t.Fatal("ambiguous runtime JSON accepted")
		}
	}
}
