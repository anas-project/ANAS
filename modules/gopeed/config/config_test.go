// TEST_CASES: GPD-T-001
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"os"
	"strings"
	"testing"
)

func fixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("../testdata/config.json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func configObject(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(fixture(t), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func encoded(t *testing.T, value any) []byte {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestEffectivePolicyInheritanceExplicitZeroAndRecordRename(t *testing.T) {
	m := configObject(t)
	users := m["users"].(map[string]any)
	users["record_b"].(map[string]any)["overrides"] = map[string]any{"file_serve_bps": 0, "storage_quota_bytes": 0}
	c, err := Decode(encoded(t, m))
	if err != nil {
		t.Fatal(err)
	}
	p, enabled, found := c.EffectivePolicy("00000000-0000-4000-8000-000000000002")
	if !found || !enabled || p.FileServeBPS != 0 || p.StorageQuotaBytes != 0 || p.MaxRunningTasks != 2 || p.MemoryLimitBytes != 536870912 {
		t.Fatalf("wrong effective policy: %+v", p)
	}
	if c.DefaultUserPolicy.FileServeBPS != 4194304 || c.GlobalFileServeBPS != 8388608 {
		t.Fatal("user override changed defaults or global pool")
	}
	a, _, _ := c.EffectivePolicy("00000000-0000-4000-8000-000000000001")
	if a.StorageQuotaBytes != 214748364800 {
		t.Fatal("personal quota override lost")
	}
	c.Users["renamed"] = c.Users["record_b"]
	delete(c.Users, "record_b")
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	again, _, found := c.EffectivePolicy("00000000-0000-4000-8000-000000000002")
	if !found || again != p {
		t.Fatal("record name changed ownership")
	}
}

func TestAllCapacityChoicesMustBeExplicit(t *testing.T) {
	for _, key := range strings.Fields(configKeys) {
		t.Run(key, func(t *testing.T) {
			m := configObject(t)
			delete(m, key)
			if _, err := Decode(encoded(t, m)); !errors.Is(err, ErrInvalid) {
				t.Fatal("missing field accepted", err)
			}
		})
	}
	for _, key := range strings.Fields(policyKeys) {
		t.Run("default/"+key, func(t *testing.T) {
			m := configObject(t)
			delete(m["default_user_policy"].(map[string]any), key)
			if _, err := Decode(encoded(t, m)); !errors.Is(err, ErrInvalid) {
				t.Fatal("missing policy accepted", err)
			}
		})
	}
	for _, key := range []string{"anchor", "enabled", "overrides"} {
		t.Run("entry/"+key, func(t *testing.T) {
			m := configObject(t)
			delete(m["users"].(map[string]any)["record_a"].(map[string]any), key)
			if _, err := Decode(encoded(t, m)); err == nil {
				t.Fatal("missing user field accepted")
			}
		})
	}
}

func TestRejectAmbiguousOrUnsafeJSON(t *testing.T) {
	base := fixture(t)
	cases := map[string][]byte{
		"unknown":          bytes.Replace(base, []byte(`"max_users": 4`), []byte(`"untrusted": "secret-marker", "max_users": 4`), 1),
		"case alias":       bytes.Replace(base, []byte(`"max_users"`), []byte(`"MAX_USERS"`), 1),
		"duplicate":        bytes.Replace(base, []byte(`"max_users": 4`), []byte(`"max_users": 4, "max_users": 8`), 1),
		"nested duplicate": bytes.Replace(base, []byte(`"overrides": {}`), []byte(`"overrides": {"upload_bps":1,"upload_bps":0}`), 1),
		"nested alias":     bytes.Replace(base, []byte(`"overrides": {}`), []byte(`"overrides": {"Upload_bps":0}`), 1),
		"null override":    bytes.Replace(base, []byte(`"overrides": {}`), []byte(`"overrides": {"upload_bps":null}`), 1),
		"null enabled":     bytes.Replace(base, []byte(`"enabled": true`), []byte(`"enabled": null`), 1),
		"fraction":         bytes.Replace(base, []byte(`"max_users": 4`), []byte(`"max_users": 4.5`), 1),
		"string number":    bytes.Replace(base, []byte(`"max_users": 4`), []byte(`"max_users": "4"`), 1),
		"overflow":         bytes.Replace(base, []byte(`"max_users": 4`), []byte(`"max_users": 9223372036854775808`), 1),
		"trailing":         append(append([]byte{}, base...), []byte(` {}`)...),
		"null":             []byte("null"), "array": []byte("[]"), "encoding": {0xff},
		"oversize": bytes.Repeat([]byte(" "), MaxConfigBytes+1),
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode(body); !errors.Is(err, ErrInvalid) || strings.Contains(err.Error(), "secret-marker") {
				t.Fatal("unsafe input accepted or reflected", err)
			}
		})
	}
}

func TestRejectInvalidPolicyAndCapacity(t *testing.T) {
	cases := map[string]func(map[string]any){
		"zero low water":        func(m map[string]any) { m["min_free_bytes"] = 0 },
		"runtime stop bound":    func(m map[string]any) { m["stop_timeout_seconds"] = 301 },
		"runtime startup bound": func(m map[string]any) { m["startup_timeout_seconds"] = 301 },
		"disabled still counts": func(m map[string]any) {
			m["max_users"] = 1
			m["max_running_users"] = 1
			m["users"].(map[string]any)["record_b"].(map[string]any)["enabled"] = false
		},
		"running exceeds total":  func(m map[string]any) { m["max_running_users"] = 5 },
		"zero running":           func(m map[string]any) { m["max_running_users"] = 0 },
		"no controller":          func(m map[string]any) { m["controller_memory_limit_bytes"] = 0 },
		"budget only controller": func(m map[string]any) { m["runtime_memory_budget_bytes"] = 268435456 },
		"user cannot fit":        func(m map[string]any) { m["runtime_memory_budget_bytes"] = 536870912 },
		"negative global":        func(m map[string]any) { m["global_file_serve_bps"] = -1 },
		"bad timeout":            func(m map[string]any) { m["idle_timeout_seconds"] = int64(math.MaxInt64) },
		"local password":         func(m map[string]any) { m["iam_protocol"] = "password" },
		"path as domain":         func(m map[string]any) { m["domain_prefix"] = "../secret-marker" },
		"duplicate anchor": func(m map[string]any) {
			u := m["users"].(map[string]any)
			u["record_b"].(map[string]any)["anchor"] = u["record_a"].(map[string]any)["anchor"]
		},
		"name as anchor": func(m map[string]any) {
			m["users"].(map[string]any)["record_a"].(map[string]any)["anchor"] = "secret-marker"
		},
	}
	for _, field := range strings.Fields(policyKeys) {
		key := field
		cases["negative/"+key] = func(m map[string]any) {
			m["users"].(map[string]any)["record_a"].(map[string]any)["overrides"] = map[string]any{key: -1}
		}
	}
	for _, field := range []string{"memory_limit_bytes", "cpu_limit_millicores", "max_running_tasks", "pids_limit"} {
		key := field
		cases["zero/"+key] = func(m map[string]any) {
			m["users"].(map[string]any)["record_a"].(map[string]any)["overrides"] = map[string]any{key: 0}
		}
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			m := configObject(t)
			edit(m)
			if _, err := Decode(encoded(t, m)); !errors.Is(err, ErrInvalid) || strings.Contains(err.Error(), "secret-marker") {
				t.Fatal("invalid value accepted or reflected", err)
			}
		})
	}
}

func FuzzDecode(f *testing.F) {
	f.Add([]byte(`{}`))
	f.Add([]byte(`null`))
	f.Add([]byte(`{"users":{"x":null}}`))
	f.Fuzz(func(t *testing.T, body []byte) {
		c, err := Decode(body)
		if err == nil && c.Validate() != nil {
			t.Fatal("decoder returned invalid typed config")
		}
	})
}
