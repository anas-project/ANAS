package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	access "github.com/anas-project/ANAS/internal/fileaccess"
	samba "github.com/anas-project/ANAS/modules/samba_fs/fileaccess"
)

const testAnchor = "12345678-1234-5678-9abc-def012345678"

type resolverFunc func(context.Context, string) (samba.Candidate, error)

func (f resolverFunc) Resolve(ctx context.Context, anchor string) (samba.Candidate, error) {
	return f(ctx, anchor)
}

func requestFixture(t *testing.T) (access.Request, []byte) {
	t.Helper()
	spec := access.Spec{
		Actor: testAnchor, Scope: "personal", Purpose: "downloads", Access: "read_write",
		Service: "engine-alice", Target: "/downloads", DeletionPolicy: "retain",
	}
	digest, err := spec.Digest()
	if err != nil {
		t.Fatal(err)
	}
	request, err := access.NewRequest(access.Context{
		DeploymentID: "20261107T120000Z-example", Consumer: "file_example",
		ResourceID: "personal_downloads", Provider: "samba_fs", BindingVersion: digest,
	}, spec)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	return request, raw
}

func providerEnvironment() map[string]string {
	return map[string]string{
		"SAMBA_DC_ADMIN_GROUP_NAME":      "Admins",
		"SAMBA_DC_LDAPS_SERVER_URL_PORT": "ldaps://dc.example.test:636",
		"SAMBA_DC_LDAP_BIND_DN":          "CN=svc_ldap,OU=Service Accounts,DC=example,DC=test",
		"SAMBA_DC_LDAP_BIND_PASSWORD":    "never-print-provider-password",
		"SAMBA_DC_BASE_DN":               "DC=example,DC=test", "SAMBA_DC_BASE_USERS_DN": "OU=People,DC=example,DC=test",
		"SAMBA_DC_WORKGROUP": "EXAMPLE", "SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE": "anasIdentityAnchor",
		"SAMBA_DC_IDENTITY_ANCHOR_BINARY_ATTRIBUTE": "mS-DS-ConsistencyGuid",
	}
}

func candidateFixture() samba.Candidate {
	return samba.Candidate{
		Identity: access.Identity{
			Anchor: testAnchor, Authority: "S-1-5-21-111-222-333", Principal: "S-1-5-21-111-222-333-1100",
			UID: 22005, GID: 23001, Groups: []uint32{23001, 23002},
		},
		Mapping:     access.MappingObservation{UIDMap: "0 0 4294967295\n", GIDMap: "0 0 4294967295\n"},
		AccountName: "alice", HomeRelative: "Home/alice",
	}
}

// TEST_CASES: FILEACCESS-T-009
func TestCLIUsesSharedRequestAndReturnsIdentityOnly(t *testing.T) {
	request, raw := requestFixture(t)
	request.Context.RequireApplicationGroup = true
	raw, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{"stdin", "environment"} {
		t.Run(source, func(t *testing.T) {
			env := providerEnvironment()
			input := raw
			if source == "environment" {
				env[requestEnvironment] = string(raw)
				input = nil
			}
			var output, diagnostic bytes.Buffer
			calls := 0
			code := run(context.Background(), []string{"inspect-identity"}, func(key string) string { return env[key] },
				bytes.NewReader(input), &output, &diagnostic, func(config samba.Config) (identityResolver, error) {
					if config.ApplicationConsumer != request.Context.Consumer || config.PlatformAdminGroup != "Admins" {
						t.Fatal("application group not propagated")
					}
					if config.BindPassword != env["SAMBA_DC_LDAP_BIND_PASSWORD"] {
						t.Fatal("resolver did not receive the scoped bind credential")
					}
					return resolverFunc(func(_ context.Context, anchor string) (samba.Candidate, error) {
						calls++
						if anchor != testAnchor {
							t.Fatal("wrong subject reached resolver")
						}
						return candidateFixture(), nil
					}), nil
				})
			if code != 0 || diagnostic.Len() != 0 || calls != 1 {
				t.Fatalf("CLI failed: code=%d calls=%d stderr=%q", code, calls, diagnostic.String())
			}
			result, err := access.ParseResult(output.Bytes(), request)
			if err != nil || result.Stage != access.StageIdentityResolved || result.Binding != nil ||
				result.Context != request.Context || strings.Contains(output.String(), "Home/alice") ||
				strings.Contains(output.String(), "never-print-provider-password") {
				t.Fatalf("identity output became an authorization or leaked data: %s %v", output.Bytes(), err)
			}
		})
	}
}

// TEST_CASES: FILEACCESS-T-009
func TestCLIRejectsMalformedRequestsAndUnimplementedCommands(t *testing.T) {
	_, raw := requestFixture(t)
	tests := []struct{ name, command, input, env string }{
		{"empty", "inspect-identity", "", ""},
		{"unknown_operation", "unknown-operation", string(raw), ""},
		{"dual_input", "inspect-identity", string(raw), string(raw)},
		{"unknown_uid", "inspect-identity", strings.Replace(string(raw), "{", "{\"uid\":0,", 1), ""},
		{"duplicate_field", "inspect-identity", strings.Replace(string(raw), "{", "{\"api_version\":\"anas.file-access/v1\",", 1), ""},
		{"trailing_json", "inspect-identity", string(raw) + "{}", ""},
		{"oversized_stdin", "inspect-identity", strings.Repeat(" ", maxJSONBytes+1), ""},
		{"oversized_env", "inspect-identity", "", strings.Repeat(" ", maxJSONBytes+1)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			env := providerEnvironment()
			env[requestEnvironment] = test.env
			var output, diagnostic bytes.Buffer
			code := run(context.Background(), []string{test.command}, func(key string) string { return env[key] },
				strings.NewReader(test.input), &output, &diagnostic, func(samba.Config) (identityResolver, error) {
					t.Fatal("invalid request reached resolver construction")
					return nil, nil
				})
			if code == 0 || output.Len() != 0 {
				t.Fatalf("invalid request produced success: %d %q", code, output.String())
			}
		})
	}
}

// TEST_CASES: FILEACCESS-T-009
func TestCLIFailureAndInvalidObservationNeverLeakOrPublish(t *testing.T) {
	_, raw := requestFixture(t)
	for _, mode := range []string{"directory_error", "wrong_subject", "remapped_namespace", "missing_readonly_bind"} {
		t.Run(mode, func(t *testing.T) {
			env := providerEnvironment()
			if mode == "missing_readonly_bind" {
				delete(env, "SAMBA_DC_LDAP_BIND_PASSWORD")
				env["SAMBA_DC_ADMIN_PASSWORD"] = "never-print-provider-password"
			}
			var output, diagnostic bytes.Buffer
			code := run(context.Background(), []string{"inspect-identity"}, func(key string) string { return env[key] },
				bytes.NewReader(raw), &output, &diagnostic, func(samba.Config) (identityResolver, error) {
					if mode == "missing_readonly_bind" {
						t.Fatal("missing read-only bind reached resolver")
					}
					return resolverFunc(func(context.Context, string) (samba.Candidate, error) {
						candidate := candidateFixture()
						switch mode {
						case "directory_error":
							return samba.Candidate{}, errors.New("LDAP diagnostic: never-print-provider-password")
						case "wrong_subject":
							candidate.Identity.Anchor = "61308a50-8595-4f7e-aee2-43f9c4e15ba7"
						case "remapped_namespace":
							candidate.Mapping.UIDMap = "0 100000 65536"
						}
						return candidate, nil
					}), nil
				})
			if code == 0 || output.Len() != 0 || strings.Contains(diagnostic.String(), "never-print-provider-password") {
				t.Fatalf("failure leaked or published: %d stdout=%q stderr=%q", code, output.String(), diagnostic.String())
			}
		})
	}
}

// TEST_CASES: FILEACCESS-T-015
func TestCLIProviderRevocationNeedsNoLiveIdentityOrDirectoryMutation(t *testing.T) {
	_, raw := requestFixture(t)
	var output, diagnostic bytes.Buffer
	code := run(context.Background(), []string{"revoke"}, func(string) string { return "" }, bytes.NewReader(raw), &output, &diagnostic,
		func(samba.Config) (identityResolver, error) {
			t.Fatal("Provider revocation queried an enabled AD account")
			return nil, nil
		})
	request, err := access.ParseRequest(raw)
	if err != nil {
		t.Fatal(err)
	}
	ack, err := access.ParseProviderRevocation(output.Bytes(), request)
	if code != 0 || diagnostic.Len() != 0 || err != nil || ack.Stage != "provider_revoked" {
		t.Fatalf("Provider acknowledgement: code=%d err=%v diagnostic=%q", code, err, diagnostic.String())
	}
}

func TestInspectApplicationAccess(t *testing.T) {
	q := access.ApplicationQuery{Schema: access.ApplicationAccessSchema, Deployment: "deploy-1", Consumer: "hermes", Provider: "samba_fs", Anchor: testAnchor}
	raw, _ := json.Marshal(q)
	for _, scenario := range []string{"allowed", "revoked", "wrong-owner", "wrong-operation"} {
		t.Run(scenario, func(t *testing.T) {
			var out, diag bytes.Buffer
			op := "inspect-application"
			if scenario == "wrong-operation" {
				op = "ensure"
			}
			env := providerEnvironment()
			code := run(context.Background(), []string{op}, func(k string) string { return env[k] }, bytes.NewReader(raw), &out, &diag, func(cfg samba.Config) (identityResolver, error) {
				if cfg.ApplicationConsumer != "hermes" || op != "inspect-application" {
					t.Fatal("wrong application")
				}
				return resolverFunc(func(_ context.Context, a string) (samba.Candidate, error) {
					if a != testAnchor {
						t.Fatal("wrong anchor")
					}
					c := candidateFixture()
					if scenario == "revoked" {
						return c, errors.New("revoked")
					}
					if scenario == "wrong-owner" {
						c.Identity.Anchor = "22345678-1234-5678-9abc-def012345678"
					}
					return c, nil
				}), nil
			})
			if scenario != "allowed" {
				if code == 0 || out.Len() != 0 {
					t.Fatal("authorized")
				}
				return
			}
			if code != 0 || q.Verify(out.Bytes()) != nil {
				t.Fatal(diag.String())
			}
			other := q
			other.Consumer = "gopeed"
			if other.Verify(out.Bytes()) == nil || q.Verify(raw) == nil {
				t.Fatal("accepted unrelated observation")
			}
		})
	}
}

func TestInspectAdministratorAccess(t *testing.T) {
	q := access.ApplicationQuery{Schema: access.AdministratorSchema, Deployment: "deploy-1", Consumer: "gopeed", Provider: "samba_fs", Anchor: testAnchor}
	raw, _ := json.Marshal(q)
	var out, diag bytes.Buffer
	env := providerEnvironment()
	code := run(context.Background(), []string{"inspect-application"}, func(k string) string { return env[k] }, bytes.NewReader(raw), &out, &diag, func(cfg samba.Config) (identityResolver, error) {
		if !cfg.AdministratorOnly || cfg.ApplicationConsumer != "gopeed" {
			t.Fatal("role downgraded")
		}
		return resolverFunc(func(context.Context, string) (samba.Candidate, error) { return candidateFixture(), nil }), nil
	})
	if code != 0 || q.Verify(out.Bytes()) != nil {
		t.Fatal(code, diag.String())
	}
	ordinary := q
	ordinary.Schema = access.ApplicationAccessSchema
	plain, _ := json.Marshal(access.ApplicationAccess{Query: ordinary, Allowed: true})
	if q.Verify(plain) == nil || ordinary.Verify(out.Bytes()) == nil {
		t.Fatal("role and application receipts interchangeable")
	}
}

type renameFixture struct{ cliDirectoryFixture }

func (d *renameFixture) ReconcileHome(_ context.Context, c samba.Candidate) error {
	d.calls = append(d.calls, c.AccountName)
	return nil
}

// TEST_CASES: FILEACCESS-T-009
func TestReconcileHomeScopeAndIdentityRecheck(t *testing.T) {
	for _, mode := range []string{"no-group", "shared", "changed", "ok"} {
		t.Run(mode, func(t *testing.T) {
			r, _ := requestFixture(t)
			r.Context.RequireApplicationGroup = mode != "no-group"
			if mode == "shared" {
				r.Spec.Scope = "shared"
				r.Context.BindingVersion, _ = r.Spec.Digest()
			}
			raw, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			env := providerEnvironment()
			var out, diag bytes.Buffer
			d := &renameFixture{}
			reads := 0
			code := runWithPreparation(t.Context(), []string{"reconcile-home"}, func(k string) string { return env[k] }, bytes.NewReader(raw), &out, &diag, func(config samba.Config) (identityResolver, error) {
				return resolverFunc(func(context.Context, string) (samba.Candidate, error) {
					reads++
					c := candidateFixture()
					if mode == "changed" && reads > 1 {
						c.Identity.UID++
					}
					return c, nil
				}), nil
			}, func(samba.PreparationConfig) (samba.DirectoryPreparation, error) { return d, nil })
			if mode == "ok" {
				v, e := access.ParseResult(out.Bytes(), r)
				if code != 0 || e != nil || v.HomeLabel != "alice" || v.Binding != nil || reads != 2 || len(d.calls) != 1 {
					t.Fatal("unverified rename response", diag.String(), e)
				}
			} else if code == 0 || out.Len() != 0 || mode == "changed" && (reads != 2 || len(d.calls) != 1) || mode != "changed" && len(d.calls) != 0 {
				t.Fatal("invalid rename scope or identity change accepted")
			}
		})
	}
}
