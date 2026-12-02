// TEST_CASES: MAILMOD-T-020, MAILMOD-T-119
package runner

import (
	"github.com/anas-project/ANAS/modules/mail/dms"
	"testing"
)

func TestMailDirectSnapshotRequiresProtectedDeploymentAgreement(t *testing.T) {
	for _, mode := range []string{"complete", "declaration-absent", "identity-only", "DMS-mismatch", "cloud-source"} {
		t.Run(mode, func(t *testing.T) {
			env, secrets, identity, native := bindingRuntimeFixture(t)
			if mode == "cloud-source" {
				env, secrets, identity, native = bindingPublicIngressFixture(t)
			}
			cfg := &dms.NativeInboundConfig{Schema: "anas.mail-native-admission-runtime/v1", Generation: "11111111-1111-4111-8111-111111111111", SMTPHost: "mx.example.net", ReceivingMode: "direct", SMTPDServices: []string{"smtp/inet"}, QueueRouteVersion: "protocol-login-target/v1", AdmissionVersion: "rcpt-eom-atomic/v1", MaxAdmissions: 8, Domains: []string{"nas.test"}}
			env["MAIL_NATIVE_INBOUND"] = string(bindingJSON(t, cfg))
			identity.NativeInbound = cfg
			native.NativeInbound = cfg
			switch mode {
			case "declaration-absent":
				cfg.ReceivingMode = ""
				env["MAIL_NATIVE_INBOUND"] = string(bindingJSON(t, cfg))
			case "identity-only":
				delete(env, "MAIL_NATIVE_INBOUND")
				native.NativeInbound = nil
			case "DMS-mismatch":
				other := *cfg
				other.MaxAdmissions++
				native.NativeInbound = &other
			}
			public, _, reason := mailBindingRuntimeFields(env, secrets, bindingJSON(t, identity), bindingJSON(t, native))
			if mode == "complete" {
				if reason != "" || public.NativeDirect == nil || len(public.Sources) != 0 || public.NativeDirect.Generation != cfg.Generation {
					t.Fatal("real descriptor not projected", reason)
				}
			} else if reason == "" && public.NativeDirect != nil {
				t.Fatal("request or partial configuration manufactured direct deployment", mode)
			}
		})
	}
}
