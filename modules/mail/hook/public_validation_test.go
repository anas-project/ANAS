// TEST_CASES: MAILMOD-T-103
package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/modules/mail/dms"
)

func publicValidationConfig(r *request) {
	r.Env["MAIL_OUTBOUND_ROUTING"] = `{"default":"relay_a","profiles":[{"id":"relay_a","provider":"smtp","host":"mailstore.example.test","port":2587,"tls":"starttls","username":"synthetic-user"},{"id":"relay_b","provider":"smtp","host":"mailstore.example.test","port":2465,"tls":"tls","username":"other-user"}],"domains":{"example.test":"relay_b"}}`
	r.Env["MAIL_INGRESS_SOURCES"] = `[{"id":"11111111-1111-4111-8111-111111111111","generation":"22222222-2222-4222-8222-222222222222","provider":"cloud-relay","mode":"active","origin":"https://source.example.test","domains":["example.test"],"capacity_bytes":2147483648,"delivered_days":7,"notifications":false}]`
	r.Env["MAIL_INGRESS_CAPACITY_BYTES"] = "2147483648"
}

func TestHookValidateABIRequiresOnlyPublicConfiguration(t *testing.T) {
	r := hookFixture()
	publicValidationConfig(&r)
	r.Phase = "validate"
	// Match the Core validate ABI: sensitive env entries are absent and the
	// Secret Store projection is empty, even for a same-transaction Secret set.
	delete(r.Env, "MAIL_OUTBOUND_PASSWORDS")
	delete(r.Env, "MAIL_INGRESS_CREDENTIALS")
	r.Secrets = map[string]string{}
	raw, _ := json.Marshal(r)
	var out bytes.Buffer
	if err := run(bytes.NewReader(raw), &out); err != nil || strings.TrimSpace(out.String()) != "{}" {
		t.Fatal("secretless validation ABI rejected a valid public configuration or mutated state", err)
	}
	for _, tc := range []struct{ key, value string }{
		{"MAIL_OUTBOUND_ROUTING", strings.Replace(r.Env["MAIL_OUTBOUND_ROUTING"], `"default":"relay_a"`, `"default":"missing"`, 1)},
		{"MAIL_INGRESS_SOURCES", strings.Replace(r.Env["MAIL_INGRESS_SOURCES"], "https://source.example.test", "http://source.example.test", 1)},
		{"MAIL_INGRESS_CAPACITY_BYTES", "2147483647"},
	} {
		previous := r.Env[tc.key]
		r.Env[tc.key] = tc.value
		raw, _ := json.Marshal(r)
		out.Reset()
		if err := run(bytes.NewReader(raw), &out); err == nil || out.Len() != 0 {
			t.Fatal("invalid public configuration accepted by Hook ABI", tc.key)
		}
		r.Env[tc.key] = previous
	}
}

func TestHookPrivatePhasesStillRequireCompleteManagedInputs(t *testing.T) {
	for _, phase := range []string{"calculate", "render_env", "runtime_restore"} {
		t.Run(phase, func(t *testing.T) {
			r := projectedFixture(t)
			publicValidationConfig(&r)
			r.Phase = phase
			r.Env["MAIL_OUTBOUND_PASSWORDS"] = `{"relay_a":"synthetic-a","relay_b":"synthetic-b"}`
			r.Env["MAIL_INGRESS_CREDENTIALS"] = `{"11111111-1111-4111-8111-111111111111":{"reader":"` + strings.Repeat("a", 64) + `","control":"` + strings.Repeat("b", 64) + `"}}`
			raw, _ := json.Marshal(r)
			var out bytes.Buffer
			if err := run(bytes.NewReader(raw), &out); err != nil {
				t.Fatal("complete private binding rejected", err)
			}
			for _, key := range []string{"MAIL_OUTBOUND_PASSWORDS", "MAIL_INGRESS_CREDENTIALS"} {
				previous := r.Env[key]
				delete(r.Env, key)
				raw, _ := json.Marshal(r)
				out.Reset()
				if err := run(bytes.NewReader(raw), &out); err == nil || out.Len() != 0 {
					t.Fatal("private phase accepted missing managed input", key)
				}
				r.Env[key] = previous
			}
		})
	}
}

func TestHookValidateRejectsDirectDeclarationWithCloudSources(t *testing.T) {
	r := hookFixture()
	r.Phase = "validate"
	r.Secrets = map[string]string{}
	direct, _ := json.Marshal(&dms.NativeInboundConfig{Schema: "anas.mail-native-admission-runtime/v1", Generation: "11111111-1111-4111-8111-111111111111", SMTPHost: "mx.example.net", ReceivingMode: "direct", SMTPDServices: []string{"smtp/inet"}, QueueRouteVersion: "protocol-login-target/v1", AdmissionVersion: "rcpt-eom-atomic/v1", MaxAdmissions: 8, Domains: []string{"example.test"}})
	r.Env["MAIL_NATIVE_INBOUND"] = string(direct)
	validate := func() error {
		raw, _ := json.Marshal(r)
		var out bytes.Buffer
		return run(bytes.NewReader(raw), &out)
	}
	if err := validate(); err != nil {
		t.Fatal("direct declaration without cloud sources rejected", err)
	}
	publicValidationConfig(&r)
	delete(r.Env, "MAIL_OUTBOUND_PASSWORDS")
	delete(r.Env, "MAIL_INGRESS_CREDENTIALS")
	if err := validate(); err == nil {
		t.Fatal("validate accepted a direct declaration mixed with cloud sources")
	}
}
