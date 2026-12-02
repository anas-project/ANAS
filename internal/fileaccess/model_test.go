package fileaccess

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func exampleSpec() Spec {
	return Spec{
		Actor: "61308a50-8595-4f7e-aee2-43f9c4e15ba7", Scope: "personal",
		Purpose: "downloads", Access: "read_write", Service: "engine-alice",
		Target: "/downloads", DeletionPolicy: "retain",
	}
}

func exampleRequest(t *testing.T) Request {
	t.Helper()
	spec := exampleSpec()
	digest, err := spec.Digest()
	if err != nil {
		t.Fatal(err)
	}
	request, err := NewRequest(Context{
		DeploymentID: "20261107T120000Z-example", Consumer: "file_example",
		ResourceID: "personal_downloads", Provider: "posix_example", BindingVersion: digest,
	}, spec)
	if err != nil {
		t.Fatal(err)
	}
	return request
}

func exampleResult(t *testing.T) Result {
	t.Helper()
	request := exampleRequest(t)
	digest, err := request.Spec.Digest()
	if err != nil {
		t.Fatal(err)
	}
	return Result{
		APIVersion: APIVersion, Stage: StageIdentityResolved, SpecDigest: digest, Context: request.Context,
		Identity: Identity{Anchor: request.Spec.Actor, Authority: "authority-1", Principal: "person-42",
			UID: 20001, GID: 20000, Groups: []uint32{20000, 20002}},
		Mapping: MappingObservation{UIDMap: "         0          0 4294967295\n", GIDMap: "0 0 4294967295\n"},
	}
}

func exampleBinding() *Binding {
	return &Binding{
		Source: "/srv/anas/userdata/example/alice/Downloads", Device: 37, Inode: 55,
		ACLProfile: "posix_basic", ACLDigest: "sha256:" + strings.Repeat("a", 64),
	}
}

func encode(t *testing.T, value any) []byte {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// TEST_CASES: FILEACCESS-T-001
func TestSpecRejectsAuthorityInjectionAndInvalidIntent(t *testing.T) {
	spec := exampleSpec()
	var original map[string]any
	if err := json.Unmarshal(encode(t, spec), &original); err != nil {
		t.Fatal(err)
	}
	if got, err := ParseSpec(original); err != nil || got != spec {
		t.Fatalf("valid declared intent: %v, %v", got, err)
	}
	tests := []struct {
		name, field string
		value       any
	}{
		{"host_source", "source", "/etc"},
		{"numeric_uid", "uid", 0},
		{"numeric_gid", "gid", 0},
		{"group_injection", "groups", []any{0}},
		{"command", "command", "chown -R 0 /"},
		{"credential", "credential", map[string]any{"policy": "generated"}},
		{"account_name", "actor", "alice"},
		{"nil_anchor", "actor", "00000000-0000-0000-0000-000000000000"},
		{"anchor_case", "actor", strings.ToUpper(spec.Actor)},
		{"other_user_scope", "scope", "all_users"},
		{"database_purpose", "purpose", "database"},
		{"state_purpose", "purpose", "state"},
		{"secret_purpose", "purpose", "credentials"},
		{"invalid_access", "access", "write"},
		{"deletion", "deletion_policy", "delete"},
		{"root_target", "target", "/"},
		{"relative_target", "target", "downloads"},
		{"target_escape", "target", "/downloads/../state"},
		{"target_interpolation", "target", "/" + "$" + "{TARGET}"},
		{"target_newline", "target", "/downloads\nsecret"},
		{"service_command", "service", "engine;id"},
		{"missing_service", "service", nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value := make(map[string]any, len(original)+1)
			for key, item := range original {
				value[key] = item
			}
			value[test.field] = test.value
			if _, err := ParseSpec(value); err == nil {
				t.Fatal("accepted invalid or caller-selected authority")
			}
		})
	}
	delete(original, "deletion_policy")
	if _, err := ParseSpec(original); err == nil {
		t.Fatal("silently defaulted an omitted retention policy")
	}
}

// TEST_CASES: FILEACCESS-T-001
func TestEveryIntentFieldAffectsDigest(t *testing.T) {
	original := exampleSpec()
	before, err := original.Digest()
	if err != nil {
		t.Fatal(err)
	}
	mutations := []func(*Spec){
		func(s *Spec) { s.Actor = "8f166e0a-2487-414f-92f7-8f4ebc3d5df8" },
		func(s *Spec) { s.Scope = "shared" },
		func(s *Spec) { s.Purpose = "media" },
		func(s *Spec) { s.Access = "read_only" },
		func(s *Spec) { s.Service = "another-service" },
		func(s *Spec) { s.Target = "/media" },
	}
	for _, mutate := range mutations {
		spec := original
		mutate(&spec)
		after, err := spec.Digest()
		if err != nil || before == after {
			t.Fatalf("changed intent was not frozen: %v", err)
		}
	}
}

// TEST_CASES: FILEACCESS-T-002
func TestResultCannotCrossRequestBoundary(t *testing.T) {
	request := exampleRequest(t)
	result := exampleResult(t)
	if _, err := ParseResult(encode(t, result), request); err != nil {
		t.Fatal(err)
	}
	tests := map[string]func(*Result){
		"deployment": func(r *Result) { r.Context.DeploymentID = "different-deployment" },
		"consumer":   func(r *Result) { r.Context.Consumer = "another_app" },
		"resource":   func(r *Result) { r.Context.ResourceID = "other_files" },
		"provider":   func(r *Result) { r.Context.Provider = "other_provider" },
		"version":    func(r *Result) { r.Context.BindingVersion = "sha256:" + strings.Repeat("0", 64) },
		"spec":       func(r *Result) { r.SpecDigest = "sha256:" + strings.Repeat("0", 64) },
		"actor":      func(r *Result) { r.Identity.Anchor = "8f166e0a-2487-414f-92f7-8f4ebc3d5df8" },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			candidate := exampleResult(t)
			mutate(&candidate)
			if _, err := ParseResult(encode(t, candidate), request); !errors.Is(err, ErrUnverified) {
				t.Fatalf("cross-request observation: %v", err)
			}
		})
	}
}

// TEST_CASES: FILEACCESS-T-003
func TestIdentityAndPreparedStagesRemainDistinct(t *testing.T) {
	request := exampleRequest(t)
	result := exampleResult(t)
	result.Binding = exampleBinding()
	if err := result.Validate(request); err == nil {
		t.Fatal("identity resolution acquired a directory binding")
	}
	result.Stage = StagePrepared
	if err := result.Validate(request); err != nil {
		t.Fatal(err)
	}
	tests := map[string]func(*Result){
		"ready_stage":     func(r *Result) { r.Stage = "ready" },
		"missing_object":  func(r *Result) { r.Binding = nil },
		"unknown_acl":     func(r *Result) { r.Binding.ACLProfile = "windows_custom" },
		"missing_acl":     func(r *Result) { r.Binding.ACLDigest = "" },
		"missing_inode":   func(r *Result) { r.Binding.Inode = 0 },
		"silent_ro":       func(r *Result) { r.Binding.ReadOnly = true },
		"root_identity":   func(r *Result) { r.Identity.UID = 0 },
		"root_group":      func(r *Result) { r.Identity.Groups = []uint32{0} },
		"duplicate_group": func(r *Result) { r.Identity.Groups = []uint32{20000, 20000} },
		"missing_groups":  func(r *Result) { r.Identity.Groups = nil },
		"sentinel_uid":    func(r *Result) { r.Identity.UID = ^uint32(0) },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			candidate := exampleResult(t)
			candidate.Stage, candidate.Binding = StagePrepared, exampleBinding()
			mutate(&candidate)
			if _, err := ParseResult(encode(t, candidate), request); err == nil {
				t.Fatal("accepted unsupported preparation or file identity")
			}
		})
	}
	roRequest := request
	roRequest.Spec.Access = "read_only"
	roResult := result
	roResult.SpecDigest, _ = roRequest.Spec.Digest()
	if err := roResult.Validate(roRequest); err == nil {
		t.Fatal("read-only request acquired a writable result")
	}
	roResult.Binding = exampleBinding()
	roResult.Binding.ReadOnly = true
	if err := roResult.Validate(roRequest); err != nil {
		t.Fatal(err)
	}
}

// TEST_CASES: FILEACCESS-T-003
func TestMappingObservationRequiresSupportedHostNumbers(t *testing.T) {
	if err := (MappingObservation{UIDMap: "0 0 4294967295", GIDMap: " 0\t0 4294967295\n"}).Validate(); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"", "0 100000 65536", "0 0 1", "0 0 65536\n65536 65536 65536", "true"} {
		if err := (MappingObservation{UIDMap: value, GIDMap: "0 0 4294967295"}).Validate(); !errors.Is(err, ErrUnsupported) {
			t.Fatalf("unsupported UID map: %v", err)
		}
		if err := (MappingObservation{UIDMap: "0 0 4294967295", GIDMap: value}).Validate(); !errors.Is(err, ErrUnsupported) {
			t.Fatalf("unsupported GID map: %v", err)
		}
	}
}

// TEST_CASES: FILEACCESS-T-003
func TestObservationStatePreservesExplicitFieldsAndLargeInodes(t *testing.T) {
	result := exampleResult(t)
	result.Stage, result.Binding = StagePrepared, exampleBinding()
	result.Binding.Device = 0 // An explicit device number is not an omitted field.
	result.Binding.Inode = uint64(1)<<63 + 1
	parsed, err := ParseResult(encode(t, result), exampleRequest(t))
	if err != nil || !reflect.DeepEqual(result, parsed) {
		t.Fatalf("JSON lost evidence: %v", err)
	}
	body, err := yaml.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"api_version:", "spec_digest:", "deployment_id:", "resource_id:", "binding_version:", "uid_map:", "read_only:", "acl_digest:"} {
		if !strings.Contains(string(body), field) {
			t.Fatalf("state does not preserve %s", field)
		}
	}
	var restored Result
	if err := yaml.Unmarshal(body, &restored); err != nil || !reflect.DeepEqual(result, restored) {
		t.Fatalf("YAML lost evidence: %v", err)
	}
}
