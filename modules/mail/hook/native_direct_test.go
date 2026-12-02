// TEST_CASES: MAILMOD-T-020, MAILMOD-T-021
package main

import (
	"encoding/json"
	"github.com/anas-project/ANAS/modules/mail/dms"
	"reflect"
	"testing"
)

func TestHookDirectDeclarationUsesNormalManagedRuntimeFiles(t *testing.T) {
	request := projectedFixture(t)
	request.Phase = "render_env"
	cfg := &dms.NativeInboundConfig{Schema: "anas.mail-native-admission-runtime/v1", Generation: "11111111-1111-4111-8111-111111111111", SMTPHost: "mx.example.net", ReceivingMode: "direct", SMTPDServices: []string{"smtp/inet"}, QueueRouteVersion: "protocol-login-target/v1", AdmissionVersion: "rcpt-eom-atomic/v1", MaxAdmissions: 8, Domains: []string{"example.test"}}
	raw, _ := json.Marshal(cfg)
	request.Env["MAIL_NATIVE_INBOUND"] = string(raw)
	out, e := handle(request)
	if e != nil {
		t.Fatal("normal managed declaration rejected", e)
	}
	for _, path := range []string{"identity/config.json", "dms/config.json"} {
		var actual struct{ NativeInbound *dms.NativeInboundConfig }
		if json.Unmarshal([]byte(out.RuntimeFiles[path]), &actual) != nil || !reflect.DeepEqual(actual.NativeInbound, cfg) {
			t.Fatal("deployed direct descriptor not delivered", path)
		}
	}
	request.Phase = "runtime_restore"
	restored, e := handle(request)
	if e != nil || !reflect.DeepEqual(out.RuntimeFiles, restored.RuntimeFiles) {
		t.Fatal("normal restore changed direct descriptor", e)
	}
	publicValidationConfig(&request)
	if _, e := handle(request); e == nil {
		t.Fatal("direct declaration mixed with cloud source")
	}
}
