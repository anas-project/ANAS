// TEST_CASES: MAILMOD-T-111
package runner

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
)

func bindingReceiptFixture(t *testing.T) (*MailVerificationBindingService, MailVerificationScope, *time.Time, *mailBindingObservation) {
	t.Helper()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	observation := mailBindingObservation{state: "complete", reason: "bound",
		public:   application.MailVerificationPublicBinding{DesiredConfigVersion: "cfgv-test", DeploymentID: "deployment-a"},
		versions: mailBindingVersions{configVersion: "cfgv-test", deployment: "deployment-a", artifact: "artifact-a"}}
	service := NewMailVerificationBindingService()
	service.now = func() time.Time { return now }
	var counter byte
	service.random = func(out []byte) (int, error) {
		counter++
		for i := range out {
			out[i] = counter
		}
		return len(out), nil
	}
	service.observe = func(context.Context, string) mailBindingObservation { return observation }
	return service, MailVerificationScope{WorkspaceID: "main", WorkspacePath: "/owned/workspace", ClientID: "mail-service", Actor: "subject-a"}, &now, &observation
}
func bindingRequest(scope MailVerificationScope, action, receipt string) application.MailVerificationBindingRequest {
	return application.MailVerificationBindingRequest{Action: action, Actor: scope.Actor, OperationID: "verify-" + strings.Repeat("1", 32), Receipt: receipt}
}

func TestMailVerificationReceiptLifetimeScopeAndRestart(t *testing.T) {
	service, scope, now, _ := bindingReceiptFixture(t)
	captured := service.Observe(t.Context(), scope, bindingRequest(scope, "capture", ""))
	if captured.State != "complete" || captured.ExpiresAt == nil || !captured.ExpiresAt.Equal(now.Add(15*time.Minute)) || !mailBindingReceiptPattern.MatchString(captured.Receipt) {
		t.Fatal("capture contract failed")
	}
	*now = now.Add(5 * time.Minute)
	for _, change := range []func(*MailVerificationScope){func(s *MailVerificationScope) { s.WorkspaceID = "other" }, func(s *MailVerificationScope) { s.WorkspacePath = "/owned/other" }, func(s *MailVerificationScope) { s.ClientID = "other" }, func(s *MailVerificationScope) { s.Actor = "subject-b" }} {
		other := scope
		change(&other)
		got := service.Observe(t.Context(), other, bindingRequest(other, "revalidate", captured.Receipt))
		if got.State != "mismatch" || got.Reason != "receipt_scope_mismatch" || got.Receipt != "" {
			t.Fatal("foreign scope accepted")
		}
	}
	valid := service.Observe(t.Context(), scope, bindingRequest(scope, "revalidate", captured.Receipt))
	if valid.State != "complete" || !valid.ExpiresAt.Equal(*captured.ExpiresAt) {
		t.Fatal("revalidation refreshed lifetime or rejected original scope")
	}
	restarted := NewMailVerificationBindingService()
	restarted.now = service.now
	if got := restarted.Observe(t.Context(), scope, bindingRequest(scope, "revalidate", captured.Receipt)); got.Reason != "receipt_unknown" {
		t.Fatal("restart revived receipt")
	}
	*now = *captured.ExpiresAt
	if got := service.Observe(t.Context(), scope, bindingRequest(scope, "revalidate", captured.Receipt)); got.Reason != "receipt_expired" || got.Receipt != "" {
		t.Fatal("expired receipt accepted")
	}
}

func TestMailVerificationPublicCollectionsJSONAndCopy(t *testing.T) {
	for _, empty := range []bool{false, true} {
		name := "nil optional collections"
		if empty {
			name = "empty optional collections"
		}
		t.Run(name, func(t *testing.T) {
			service, scope, _, observation := bindingReceiptFixture(t)
			observation.public.Limits.Domains = []string{"example.test"}
			if empty {
				observation.public.Sources = []application.MailVerificationSource{}
				observation.public.Outbound.Profiles = []application.MailVerificationOutboundProfile{}
			}
			receipt := ""
			for _, action := range []string{"capture", "revalidate"} {
				result := service.Observe(t.Context(), scope, bindingRequest(scope, action, receipt))
				if result.State != "complete" || result.Binding == nil {
					t.Fatal("public collection observation failed")
				}
				raw, err := json.Marshal(result)
				if err != nil {
					t.Fatal("public response serialization failed")
				}
				var decoded struct {
					Binding struct {
						Sources  json.RawMessage `json:"sources"`
						Outbound struct {
							Profiles json.RawMessage `json:"profiles"`
						} `json:"outbound"`
					} `json:"binding"`
				}
				if json.Unmarshal(raw, &decoded) != nil || string(decoded.Binding.Sources) != "[]" || string(decoded.Binding.Outbound.Profiles) != "[]" {
					t.Fatal("optional public collections must serialize as arrays")
				}
				receipt = result.Receipt
			}
		})
	}
	t.Run("populated response does not mutate receipt", func(t *testing.T) {
		service, scope, _, observation := bindingReceiptFixture(t)
		observation.public.Limits.Domains = []string{"example.test"}
		observation.public.Sources = []application.MailVerificationSource{{ID: "source-one", Domains: []string{"example.test"}}}
		observation.public.Outbound.Profiles = []application.MailVerificationOutboundProfile{{ID: "profile-one", Provider: "direct"}}
		observation.public.Outbound.Domains = map[string]string{"example.test": "profile-one"}
		captured := service.Observe(t.Context(), scope, bindingRequest(scope, "capture", ""))
		if captured.State != "complete" || captured.Binding == nil {
			t.Fatal("populated capture failed")
		}
		captured.Binding.Limits.Domains[0] = "changed.test"
		captured.Binding.Sources[0].ID = "changed-source"
		captured.Binding.Sources[0].Domains[0] = "changed.test"
		captured.Binding.Outbound.Profiles[0].ID = "changed-profile"
		captured.Binding.Outbound.Domains["example.test"] = "changed-profile"
		actual := service.Observe(t.Context(), scope, bindingRequest(scope, "revalidate", captured.Receipt))
		if actual.State != "complete" || actual.Binding == nil {
			t.Fatal("populated revalidation failed")
		}
		for _, binding := range []*application.MailVerificationPublicBinding{actual.Binding, &observation.public} {
			if binding.Limits.Domains[0] != "example.test" || binding.Sources[0].ID != "source-one" || binding.Sources[0].Domains[0] != "example.test" || binding.Outbound.Profiles[0].ID != "profile-one" || binding.Outbound.Domains["example.test"] != "profile-one" {
				t.Fatal("response mutation reached observed or cached public collections")
			}
		}
	})
}

func TestMailVerificationReceiptEachPrivateVersionAndUnknownAreTerminal(t *testing.T) {
	tests := []struct {
		name, reason string
		change       func(*mailBindingObservation)
	}{
		{"cfgv", "configuration_changed", func(o *mailBindingObservation) { o.versions.configVersion = "cfgv-other" }},
		{"config-bytes", "configuration_changed", func(o *mailBindingObservation) { o.versions.config = sha256.Sum256([]byte("different")) }},
		{"secret-bytes", "secret_changed", func(o *mailBindingObservation) { o.versions.secrets = sha256.Sum256([]byte("private-different")) }},
		{"deployment", "deployment_changed", func(o *mailBindingObservation) { o.versions.deployment = "different" }},
		{"artifact-id", "deployment_changed", func(o *mailBindingObservation) { o.versions.artifact = "different" }},
		{"artifact-bytes", "artifact_changed", func(o *mailBindingObservation) { o.versions.frozen = sha256.Sum256([]byte("different")) }},
		{"policy", "policy_changed", func(o *mailBindingObservation) { o.versions.policy = sha256.Sum256([]byte("different")) }},
		{"runtime-json", "runtime_binding_changed", func(o *mailBindingObservation) { o.versions.runtime = sha256.Sum256([]byte("different")) }},
		{"instance-start", "runtime_changed", func(o *mailBindingObservation) { o.versions.instances = sha256.Sum256([]byte("different")) }},
		{"unknown", "runtime_not_observed", func(o *mailBindingObservation) { o.state, o.reason = "unknown", "runtime_not_observed" }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			service, scope, _, observation := bindingReceiptFixture(t)
			original := *observation
			captured := service.Observe(t.Context(), scope, bindingRequest(scope, "capture", ""))
			tc.change(observation)
			got := service.Observe(t.Context(), scope, bindingRequest(scope, "revalidate", captured.Receipt))
			if got.Reason != tc.reason || got.State == "complete" || got.Receipt != "" || got.Binding != nil {
				t.Fatal("changed state accepted")
			}
			*observation = original
			again := service.Observe(t.Context(), scope, bindingRequest(scope, "revalidate", captured.Receipt))
			if again.State != got.State || again.Reason != got.Reason {
				t.Fatal("later success revived invalid receipt")
			}
			fresh := service.Observe(t.Context(), scope, bindingRequest(scope, "capture", ""))
			if fresh.State != "complete" || fresh.Receipt == captured.Receipt {
				t.Fatal("explicit new capture unavailable")
			}
		})
	}
}

func TestMailVerificationReceiptCapacityEntropyAndSafeFormatting(t *testing.T) {
	service, scope, now, observation := bindingReceiptFixture(t)
	for i := 0; i < mailBindingCapacity; i++ {
		if service.Observe(t.Context(), scope, bindingRequest(scope, "capture", "")).State != "complete" {
			t.Fatal("bounded capture failed early")
		}
	}
	if got := service.Observe(t.Context(), scope, bindingRequest(scope, "capture", "")); got.Reason != "receipt_capacity" {
		t.Fatal("unbounded receipt allocation")
	}
	*now = now.Add(mailBindingLifetime)
	if service.Observe(t.Context(), scope, bindingRequest(scope, "capture", "")).State != "complete" {
		t.Fatal("expired entries not reclaimed")
	}
	service.random = func([]byte) (int, error) { return 0, errors.New("private-entropy-detail") }
	if got := service.Observe(t.Context(), scope, bindingRequest(scope, "capture", "")); got.Reason != "observation_unavailable" {
		t.Fatal("entropy failure accepted")
	}
	observation.versions.secrets = sha256.Sum256([]byte("private-marker"))
	for _, value := range []any{observation.versions, mailBindingDisk{observation: *observation}, bindingRequest(scope, "revalidate", "mvr-"+strings.Repeat("a", 64))} {
		raw, _ := json.Marshal(value)
		if strings.Contains(fmt.Sprintf("%+v %#v", value, value), "private-marker") || strings.Contains(string(raw), "private-marker") {
			t.Fatal("private value escaped")
		}
	}
}

func TestMailVerificationObservationRechecksAfterUnlockedProbe(t *testing.T) {
	baseline := mailBindingDisk{observation: mailBindingObservation{state: "complete", reason: "bound", versions: mailBindingVersions{configVersion: "one"}}}
	for _, tc := range []struct {
		name  string
		after mailBindingDisk
		want  string
	}{
		{"same", baseline, "bound"},
		{"config changed", mailBindingDisk{observation: mailBindingObservation{state: "complete", reason: "bound", versions: mailBindingVersions{configVersion: "two"}}}, "configuration_changed"},
		{"transaction opened", mailBindingFailure("unknown", "configuration_transaction"), "configuration_transaction"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reads, probes := 0, 0
			got := observeMailVerificationBindingWith(t.Context(), "/workspace", func(context.Context, string) mailBindingDisk {
				reads++
				if reads == 1 {
					return baseline
				}
				if probes != 1 {
					t.Fatal("second read did not follow probe")
				}
				return tc.after
			}, func(context.Context, mailBindingDockerPlan) ([32]byte, string) {
				probes++
				if reads != 1 {
					t.Fatal("probe ordering")
				}
				return sha256.Sum256([]byte("instance")), ""
			})
			if got.reason != tc.want || reads != 2 || probes != 1 {
				t.Fatal("optimistic observation accepted drift or repeated probe")
			}
		})
	}
}

func TestMailVerificationConcurrentFailureCannotBeRevived(t *testing.T) {
	service, scope, _, _ := bindingReceiptFixture(t)
	captured := service.Observe(t.Context(), scope, bindingRequest(scope, "capture", ""))
	entered, release := make(chan struct{}), make(chan struct{})
	service.observe = func(context.Context, string) mailBindingObservation {
		close(entered)
		<-release
		return mailBindingObservation{state: "complete", reason: "bound"}
	}
	done := make(chan application.MailVerificationBindingResult, 1)
	go func() {
		done <- service.Observe(context.Background(), scope, bindingRequest(scope, "revalidate", captured.Receipt))
	}()
	<-entered
	service.Invalidate(scope, captured.Receipt)
	close(release)
	if got := <-done; got.State != "unknown" || got.Reason != "authorization_changed" {
		t.Fatal("concurrent invalidation lost")
	}
}
