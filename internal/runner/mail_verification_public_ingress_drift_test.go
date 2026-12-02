// TEST_CASES: MAILMOD-T-119
package runner

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/modules/mail/ingress"
)

func bindingPublicIngressFixture(t *testing.T) (map[string]string, *secretStore, mailBindingIdentity, mailBindingDMS) {
	t.Helper()
	env, secrets, identity, native := bindingRuntimeFixture(t)
	source := ingress.RuntimeSource{
		SourceSpec: ingress.SourceSpec{
			ID: "11111111-1111-4111-8111-111111111111", Generation: "22222222-2222-4222-8222-222222222222",
			Provider: "worker-r2", Mode: "active", Origin: "https://source.nas.test", Domains: []string{"nas.test"},
			CapacityBytes: 1 << 20, DeliveredDays: 7,
			Cloudflare:    &ingress.CloudflareRuleSpec{ZoneID: strings.Repeat("c", 32), Worker: "anas-source"},
			PublicIngress: &ingress.PublicIngressSpec{AccountID: strings.Repeat("d", 32), WorkerID: strings.Repeat("e", 32), Bucket: "anas-source"},
		},
		Credentials: ingress.SourceCredentials{Reader: strings.Repeat("a", 64), Control: strings.Repeat("b", 64), Routing: strings.Repeat("r", 32), Observation: strings.Repeat("o", 32)},
	}
	env["MAIL_INGRESS_SOURCES"] = string(bindingJSON(t, []ingress.SourceSpec{source.SourceSpec}))
	env["MAIL_INGRESS_CREDENTIALS"] = string(bindingJSON(t, map[string]ingress.SourceCredentials{source.ID: source.Credentials}))
	env["MAIL_INGRESS_CAPACITY_BYTES"] = "1048576"
	secrets.values["MAIL_INGRESS_CREDENTIALS"] = env["MAIL_INGRESS_CREDENTIALS"]
	secrets.metadata["MAIL_INGRESS_CREDENTIALS"] = secretMetadata{Owner: "mail", Kind: "managed_input", Generation: 1}
	sources, err := ingress.ParseSources(env["MAIL_INGRESS_SOURCES"], env["MAIL_INGRESS_CREDENTIALS"], []string{"nas.test"})
	if err != nil {
		t.Fatal("new configured producer fixture is invalid")
	}
	identity.Sources = sources
	identity.IngressCapacityBytes = 1 << 20
	return env, secrets, identity, native
}

func writeBindingPublicIngressFixture(t *testing.T, workspace, mailRoot string, env map[string]string, secrets *secretStore, identity mailBindingIdentity, native mailBindingDMS) {
	t.Helper()
	// This is a controlled file-backed snapshot fixture. It never invokes Core,
	// Docker, an ingress provider, or the managed configuration write service.
	raw, err := os.ReadFile(filepath.Join(mailRoot, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := mailBindingParseEnv(raw)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range env {
		loaded[key] = value
	}
	if err := writeEnv(filepath.Join(mailRoot, ".env"), loaded); err != nil {
		t.Fatal(err)
	}
	base := stateDir(workspace)
	bindingWrite(t, filepath.Join(base, "secrets.yml"), marshalSecretStore(secrets))
	runtime := filepath.Join(base, "runtime-state", "deployments", "retained-artifact", "mail")
	bindingWrite(t, filepath.Join(runtime, "identity", "config.json"), bindingJSON(t, identity))
	bindingWrite(t, filepath.Join(runtime, "dms", "config.json"), bindingJSON(t, native))
	path := filepath.Join(base, "deployments", "current-deployment", "deployment.yml")
	raw, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var manifest deploymentManifest
	if err := mailBindingYAML(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	digest, err := normalizedModuleDigest(mailRoot, filepath.Dir(filepath.Dir(mailRoot)))
	if err != nil {
		t.Fatal(err)
	}
	module := manifest.Modules["mail"]
	module.RenderDigest = digest
	manifest.Modules["mail"] = module
	bindingWrite(t, path, bindingYAML(t, manifest))
}

func TestMailVerificationPublicIngressRemainsPrivatelyBound(t *testing.T) {
	t.Run("configured fields agree without public credential or artifact descriptor", func(t *testing.T) {
		env, secrets, identity, native := bindingPublicIngressFixture(t)
		public, _, reason := mailBindingRuntimeFields(env, secrets, bindingJSON(t, identity), bindingJSON(t, native))
		if reason != "" || len(public.Sources) != 1 {
			t.Fatalf("matching producer rejected: %s", reason)
		}
		raw := bindingJSON(t, public)
		for _, forbidden := range []string{"public_ingress", "observation", strings.Repeat("d", 32), strings.Repeat("e", 32), strings.Repeat("o", 32), strings.Repeat("r", 32)} {
			if bytes.Contains(raw, []byte(forbidden)) {
				t.Fatal("private source binding leaked to public observation")
			}
		}
	})
	for _, tc := range []struct {
		name   string
		change func(map[string]string, *secretStore, *mailBindingIdentity)
	}{
		{"runtime account drift", func(_ map[string]string, _ *secretStore, i *mailBindingIdentity) {
			i.Sources[0].PublicIngress.AccountID = strings.Repeat("f", 32)
		}},
		{"runtime worker drift", func(_ map[string]string, _ *secretStore, i *mailBindingIdentity) {
			i.Sources[0].PublicIngress.WorkerID = strings.Repeat("f", 32)
		}},
		{"runtime bucket drift", func(_ map[string]string, _ *secretStore, i *mailBindingIdentity) {
			i.Sources[0].PublicIngress.Bucket = "other-bucket"
		}},
		{"runtime descriptor missing", func(_ map[string]string, _ *secretStore, i *mailBindingIdentity) { i.Sources[0].PublicIngress = nil }},
		{"runtime observation role drift", func(_ map[string]string, _ *secretStore, i *mailBindingIdentity) {
			i.Sources[0].Credentials.Observation = strings.Repeat("v", 32)
		}},
		{"SecretStore changed without runtime projection", func(e map[string]string, s *secretStore, i *mailBindingIdentity) {
			credentials := i.Sources[0].Credentials
			credentials.Observation = strings.Repeat("v", 32)
			s.values["MAIL_INGRESS_CREDENTIALS"] = string(bindingJSON(t, map[string]ingress.SourceCredentials{i.Sources[0].ID: credentials}))
		}},
		{"SecretStore and environment changed without loaded identity", func(e map[string]string, s *secretStore, i *mailBindingIdentity) {
			credentials := i.Sources[0].Credentials
			credentials.Observation = strings.Repeat("v", 32)
			s.values["MAIL_INGRESS_CREDENTIALS"] = string(bindingJSON(t, map[string]ingress.SourceCredentials{i.Sources[0].ID: credentials}))
			e["MAIL_INGRESS_CREDENTIALS"] = s.values["MAIL_INGRESS_CREDENTIALS"]
		}},
		{"frozen descriptor changed without loaded identity", func(e map[string]string, _ *secretStore, i *mailBindingIdentity) {
			spec := i.Sources[0].SourceSpec
			copy := *spec.PublicIngress
			copy.WorkerID = strings.Repeat("f", 32)
			spec.PublicIngress = &copy
			e["MAIL_INGRESS_SOURCES"] = string(bindingJSON(t, []ingress.SourceSpec{spec}))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env, secrets, identity, native := bindingPublicIngressFixture(t)
			tc.change(env, secrets, &identity)
			_, _, reason := mailBindingRuntimeFields(env, secrets, bindingJSON(t, identity), bindingJSON(t, native))
			if reason != "secret_not_applied" {
				t.Fatalf("new source field mismatch was accepted: %s", reason)
			}
		})
	}
	for _, kind := range []string{"observation credential", "worker descriptor"} {
		t.Run("fully applied "+kind+" changes private snapshot despite equal public binding", func(t *testing.T) {
			workspace, mailRoot := bindingWorkspaceFixture(t)
			env, secrets, identity, native := bindingPublicIngressFixture(t)
			writeBindingPublicIngressFixture(t, workspace, mailRoot, env, secrets, identity, native)
			before := readMailBindingDisk(t.Context(), workspace)
			if before.observation.state != "complete" {
				t.Fatalf("configured file snapshot unavailable: %s", before.observation.reason)
			}
			if kind == "observation credential" {
				identity.Sources[0].Credentials.Observation = strings.Repeat("v", 32)
				env["MAIL_INGRESS_CREDENTIALS"] = string(bindingJSON(t, map[string]ingress.SourceCredentials{identity.Sources[0].ID: identity.Sources[0].Credentials}))
				secrets.values["MAIL_INGRESS_CREDENTIALS"] = env["MAIL_INGRESS_CREDENTIALS"]
			} else {
				identity.Sources[0].PublicIngress.WorkerID = strings.Repeat("f", 32)
				env["MAIL_INGRESS_SOURCES"] = string(bindingJSON(t, []ingress.SourceSpec{identity.Sources[0].SourceSpec}))
			}
			writeBindingPublicIngressFixture(t, workspace, mailRoot, env, secrets, identity, native)
			after := readMailBindingDisk(t.Context(), workspace)
			if after.observation.state != "complete" || !reflect.DeepEqual(before.observation.public, after.observation.public) {
				t.Fatalf("fully applied controlled drift changed public binding or was not read: %s", after.observation.reason)
			}
			if before.observation.versions.runtime == after.observation.versions.runtime || mailBindingChanged(before.observation.versions, after.observation.versions) == "" {
				t.Fatal("private new-source drift disappeared behind an equal public binding")
			}
			if kind == "observation credential" && (before.observation.versions.secrets == after.observation.versions.secrets || mailBindingChanged(before.observation.versions, after.observation.versions) != "secret_changed") {
				t.Fatal("actual whole SecretStore drift was not retained privately")
			}
		})
	}
}
