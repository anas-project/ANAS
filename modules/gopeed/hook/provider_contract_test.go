package main

// TEST_CASES: GPD-T-032
import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/anas-project/ANAS/modules/gopeed/gateway"
)

// Core publishes INTERFACE and the real LLNG provider publishes issuer,
// discovery and CAEP support. Client identity/logout choices flow in the
// opposite direction, from this consumer's calculate response to the provider.
func TestHookConsumesActualProviderContract(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("non-root Hook workspace")
	}
	r := fixture(t)
	delete(r.Env, "ANAS_IAM_BINDING__GOPEED__CLIENT_ID")
	delete(r.Env, "ANAS_IAM_BINDING__GOPEED__OIDC_LOGOUT_METHODS")
	r.Phase = "calculate"
	calculated, err := handle(r)
	if err != nil {
		t.Fatal(err)
	}
	r.Secrets = calculated.Secrets
	r.Phase = "render_env"
	result, err := handle(r)
	if err != nil {
		t.Fatal("real provider contract cannot render without invented binding fields", err)
	}
	r.Workdir = t.TempDir()
	for name, value := range result.Files {
		if err := os.WriteFile(filepath.Join(r.Workdir, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r.Phase = "runtime_restore"
	if _, err = handle(r); err != nil {
		t.Fatal("real binding cannot restore runtime", err)
	}
	body, err := os.ReadFile(filepath.Join(r.Env["DATA_PATH"], "gopeed/configs/controller/config.json"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := gateway.Decode(body)
	if err != nil || cfg.OIDC.ClientID != calculated.Env["ANAS_IAM_CLIENT__GOPEED__CLIENT_ID"] || cfg.OIDC.Issuer != r.Env["ANAS_IAM_BINDING__GOPEED__OIDC_ISSUER_URL"] {
		t.Fatal("consumer ID/provider issuer provenance changed", err)
	}
	if calculated.Env["ANAS_IAM_CLIENT__GOPEED__OIDC_LOGOUT_METHODS"] != "backchannel" {
		t.Fatal("consumer logout registration changed")
	}
	var decoded map[string]any
	if json.Unmarshal(body, &decoded) != nil {
		t.Fatal("invalid runtime config")
	}
}

func TestHookStillRequiresProviderPolicyRevocation(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("non-root Hook workspace")
	}
	for _, field := range []string{"INTERFACE", "OIDC_CAEP_EVENTS", "OIDC_ISSUER_URL"} {
		t.Run(field, func(t *testing.T) {
			r := fixture(t)
			r.Phase = "calculate"
			v, e := handle(r)
			if e != nil {
				t.Fatal(e)
			}
			r.Secrets = v.Secrets
			r.Phase = "render_env"
			delete(r.Env, "ANAS_IAM_BINDING__GOPEED__"+field)
			if _, e = handle(r); e == nil {
				t.Fatal("missing real provider requirement was accepted")
			}
		})
	}
}
