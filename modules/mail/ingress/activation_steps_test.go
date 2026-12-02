// TEST_CASES: MAILMOD-T-119
package ingress

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type activationWorkerFixture struct {
	activationReadbackLedger
	bindings    []store.CloudflareRuleBinding
	operation   store.CloudflareRuleOperation
	responseID  string
	response    store.CloudflareRuleFact
	responseErr error
	records     int
}

func (f *activationWorkerFixture) CloudflareRuleBindings(context.Context, string, string) ([]store.CloudflareRuleBinding, error) {
	return f.bindings, nil
}
func (f *activationWorkerFixture) IngressActivationWorkerOperation(context.Context, store.SetupVerificationInboundClaim) (store.CloudflareRuleOperation, error) {
	return f.operation, nil
}
func (f *activationWorkerFixture) IngressActivationRuleResponse(context.Context, store.SetupVerificationInboundClaim) (string, store.CloudflareRuleFact, error) {
	return f.responseID, f.response, f.responseErr
}
func (f *activationWorkerFixture) RecordIngressActivationWorkerRead(context.Context, store.SetupVerificationInboundClaim, store.CloudflareRuleOperation, string, store.CloudflareRuleFact) error {
	f.records++
	return nil
}

type activationForwardFixture struct {
	activationForwardLedger
	destination store.ForwardDestinationIntent
	rule        store.ForwardRuleIntent
}

func (f *activationForwardFixture) ReadForwardDestination(context.Context, string, string, string, string, string, Route) (store.ForwardDestinationIntent, error) {
	return f.destination, nil
}
func (f *activationForwardFixture) ForwardRules(context.Context, string, string, string, string, string) ([]store.ForwardRuleIntent, error) {
	return []store.ForwardRuleIntent{f.rule}, nil
}

func TestIngressActivationBorrowedRuleRemainsExactAcrossAuthority(t *testing.T) {
	for _, kind := range []string{"worker", "forward"} {
		for _, mode := range []string{"preserved", "changed-after-authority", "missing", "authority-denied"} {
			t.Run(kind+"/"+mode, func(t *testing.T) {
				var source *SourceClient
				var worker *CloudflareRules
				var forward *CloudflareForwardRules
				var rule CloudflareRule
				var route Route
				var ledgerWorker *activationWorkerFixture
				var ledgerForward *activationForwardFixture
				if kind == "worker" {
					source, worker, rule = cloudRuleFixture(t)
					route = Route{Address: "alice@example.test", MailboxID: "30000000-0000-4000-8000-000000000003", OwnerAnchor: "40000000-0000-4000-8000-000000000004", ClaimVersion: "50000000-0000-4000-8000-000000000005"}
					ledgerWorker = &activationWorkerFixture{bindings: []store.CloudflareRuleBinding{{Address: route.Address, Fact: ruleFact(rule)}}}
				} else {
					var target, id string
					source, forward, route, target, id = forwardFixture(t)
					rule = CloudflareRule{ID: strings.Repeat("4", 32), Name: forward.rules.name(route.Address), Enabled: true, Source: "api", Actions: []CloudflareAction{{Type: "forward", Value: []string{target}}}, Matchers: []CloudflareMatcher{{Type: "literal", Field: "to", Value: route.Address}}}
					destination := store.ForwardDestinationIntent{Source: source.cfg.ID, Generation: source.cfg.Generation, Account: forward.account, Zone: forward.rules.zone, Domain: forward.domain, Route: route, Target: target, DestinationID: id, State: "created", BindingID: strings.Repeat("a", 64)}
					ledgerForward = &activationForwardFixture{destination: destination, rule: store.ForwardRuleIntent{Destination: destination, State: "created", Fact: ruleFact(rule)}}
				}
				gets, authority := 0, 0
				after := false
				source.http.Transport = routeTransport(func(r *http.Request) (*http.Response, error) {
					if r.Method != http.MethodGet {
						t.Fatal("borrowed entry caused mutation")
					}
					gets++
					if mode == "missing" {
						return routeResponse(404, nil), nil
					}
					v := rule
					if after && mode == "changed-after-authority" {
						v.Enabled = false
					}
					return routeResponse(200, map[string]any{"success": true, "result": v}), nil
				})
				claim := store.SetupVerificationInboundClaim{SourceID: source.cfg.ID, Generation: source.cfg.Generation, Owner: route.OwnerAnchor, Action: "close-public-rule", Target: store.SetupVerificationTarget{Address: route.Address, MailboxID: route.MailboxID, ClaimVersion: route.ClaimVersion}, PublicIntroduced: false}
				authorize := func(context.Context) error {
					authority++
					after = true
					if mode == "authority-denied" {
						return store.ErrSetupVerificationTerminal
					}
					return nil
				}
				var got store.IngressActivationExternalResult
				var e error
				if kind == "worker" {
					sync := CloudflareRuleSync{Client: worker}
					got, e = sync.ApplyActivationRule(t.Context(), ledgerWorker, claim, nil, authorize)
				} else {
					got, e = forward.ApplyActivationForward(t.Context(), ledgerForward, claim, authorize)
				}
				if mode == "preserved" {
					if e != nil || !got.Preserved || got.Removed || got.Rule == nil || *got.Rule != ruleFact(rule) || gets != 2 || authority != 1 {
						t.Fatal("borrowed rule was not actually preserved", e)
					}
				} else {
					if e == nil || got.Preserved || got.Removed {
						t.Fatal("unknown/changed original became successful cleanup")
					}
					if mode == "changed-after-authority" && gets != 2 {
						t.Fatal("no same-operation post-authority read")
					}
				}
			})
		}
	}
}
func TestIngressActivationUnknownWorkerReconciliationIsOriginalGETOnly(t *testing.T) {
	for _, mode := range []string{"exact-create", "exact-delete", "no-original-response", "another-operation", "changed-actual", "not-found-create"} {
		t.Run(mode, func(t *testing.T) {
			source, worker, rule := cloudRuleFixture(t)
			id := "30000000-0000-4000-8000-000000000003"
			ledger := &activationWorkerFixture{operation: store.CloudflareRuleOperation{ID: id, Action: "create", Expected: store.CloudflareRuleFact{}}, responseID: id, response: ruleFact(rule)}
			if mode == "exact-delete" {
				ledger.operation.Action = "delete"
				ledger.operation.Expected = ruleFact(rule)
			}
			if mode == "no-original-response" {
				ledger.responseErr = store.ErrIngressChanged
			}
			if mode == "another-operation" {
				ledger.responseID = "40000000-0000-4000-8000-000000000004"
			}
			gets := 0
			source.http.Transport = routeTransport(func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodGet || !strings.HasSuffix(r.URL.Path, "/"+rule.ID) {
					t.Fatal("unknown result issued mutation or discovered another rule")
				}
				gets++
				if mode == "exact-delete" || mode == "not-found-create" {
					return routeResponse(404, nil), nil
				}
				v := rule
				if mode == "changed-actual" {
					v.Enabled = false
				}
				return routeResponse(200, map[string]any{"success": true, "result": v}), nil
			})
			c := store.SetupVerificationInboundClaim{Host: store.SetupVerificationClaim{Action: "reconcile-read-only"}, SourceID: source.cfg.ID, Generation: source.cfg.Generation, Action: "public-rule"}
			if mode == "exact-delete" {
				c.Action = "close-public-rule"
			}
			got, e := ReadActivationReconciliation(t.Context(), source, worker, nil, ledger, c)
			want := mode == "exact-create" || mode == "exact-delete"
			if want {
				if e != nil || ledger.records != 1 || gets != 1 || got.Removed != (mode == "exact-delete") {
					t.Fatal("exact original readback not retained", e)
				}
			} else if e == nil || ledger.records != 0 {
				t.Fatal("unknown outcome adopted or falsely confirmed")
			}
			if (mode == "no-original-response" || mode == "another-operation") && gets != 0 {
				t.Fatal("missing original identity reached provider")
			}
		})
	}
}

type activationTaskLedger struct {
	*historyTaskLedger
	admission                        store.IngressAdmission
	recordErr                        error
	proofCalls, beginCalls, releases int
	proofBeforeACK                   *bool
}

func (l *activationTaskLedger) IngressTaskAdmission(context.Context, store.IngressTask) (store.IngressAdmission, error) {
	return l.admission, nil
}
func (l *activationTaskLedger) ChooseIngressCanary(context.Context, store.IngressTask, io.Reader) (store.IngressAdmission, error) {
	return l.admission, nil
}
func (l *activationTaskLedger) BeginIngressCanaryNative(context.Context, store.IngressTask) (time.Time, error) {
	l.beginCalls++
	return time.Time{}, store.ErrIngressHeld
}
func (l *activationTaskLedger) RecordIngressCanaryDelivery(_ context.Context, t store.IngressTask, p store.IngressCanaryNativeObservation) error {
	l.proofCalls++
	if p.ID != t.ID || p.MailboxID != t.Observation.MailboxID || p.SHA256 != t.SHA256 || p.ObservedAt.Before(p.StartedAt) {
		return store.ErrIngressChanged
	}
	if l.recordErr == nil && l.proofBeforeACK != nil {
		*l.proofBeforeACK = true
	}
	return l.recordErr
}
func (l *activationTaskLedger) ReleaseIngressHeldRaw(context.Context, store.IngressTask) error {
	l.releases++
	return nil
}

type activationTaskSource struct {
	historyTaskSource
	proof *bool
	t     *testing.T
}

func (s *activationTaskSource) Acknowledge(ctx context.Context, m SourceMessage, r dms.IntakeReceipt) error {
	if s.proof == nil || !*s.proof {
		s.t.Fatal("cloud ACK preceded durable source/native proof")
	}
	return s.historyTaskSource.Acknowledge(ctx, m, r)
}
func TestIngressActivationConsumerHoldsWithoutACKOrFalseFailure(t *testing.T) {
	for _, phase := range []string{"download", "native"} {
		t.Run(phase, func(t *testing.T) {
			o := store.IngressObservation{SourceID: "10000000-0000-4000-8000-000000000001", Generation: "20000000-0000-4000-8000-000000000002", MessageID: "one", MailboxID: "30000000-0000-4000-8000-000000000003"}
			task := store.IngressTask{ID: o.Key(), Lease: "40000000-0000-4000-8000-000000000004", Phase: phase, Observation: o}
			ledger := &activationTaskLedger{historyTaskLedger: &historyTaskLedger{task: task}, admission: store.IngressAdmission{State: "held"}}
			source := &historyTaskSource{}
			native := &historyTaskNative{}
			c := Consumer{Ledger: ledger, Source: source, Native: native, Directory: t.TempDir()}
			got, code, e := c.runTask(t.Context(), task)
			if e != nil || code != "" || got.Phase != phase || native.imports != 0 || len(source.acknowledgements) != 0 || ledger.proofCalls != 0 {
				t.Fatal("held cloud copy was consumed or counted as a fault", e)
			}
		})
	}
	t.Run("exact-private-raw-only", func(t *testing.T) {
		raw := []byte("held message\r\n")
		sum := store.IngressObservation{SourceID: "10000000-0000-4000-8000-000000000001", Generation: "20000000-0000-4000-8000-000000000002", MessageID: "two", MailboxID: "30000000-0000-4000-8000-000000000003", Bytes: int64(len(raw))}
		dir := t.TempDir()
		task := store.IngressTask{ID: sum.Key(), Lease: "40000000-0000-4000-8000-000000000004", Phase: "download", Observation: sum}
		path := filepath.Join(dir, task.ID+".eml")
		if e := os.WriteFile(path, raw, 0600); e != nil {
			t.Fatal(e)
		}
		ledger := &activationTaskLedger{historyTaskLedger: &historyTaskLedger{task: task}}
		c := Consumer{Ledger: ledger, Directory: dir}
		if e := c.discardHeldRaw(t.Context(), task, store.IngressAdmission{DiscardRaw: true, RawSHA256: strings.Repeat("a", 64)}); e == nil || ledger.releases != 0 {
			t.Fatal("unverified raw cleanup released credit")
		}
		if _, e := os.Stat(path); e != nil {
			t.Fatal("changed raw deleted")
		}
	})
}
func TestIngressActivationConsumerPersistsProofBeforeOriginalACK(t *testing.T) {
	o := store.IngressObservation{SourceID: "10000000-0000-4000-8000-000000000001", Generation: "20000000-0000-4000-8000-000000000002", MessageID: "stable-one", MailboxID: "30000000-0000-4000-8000-000000000003"}
	task := store.IngressTask{ID: o.Key(), Lease: "40000000-0000-4000-8000-000000000004", SHA256: strings.Repeat("a", 64), Phase: "native", NativeState: "stored", Observation: o}
	proved := false
	ledger := &activationTaskLedger{historyTaskLedger: &historyTaskLedger{task: task}, admission: store.IngressAdmission{State: "chosen", Native: true}, recordErr: errors.New("controlled durable observation unavailable"), proofBeforeACK: &proved}
	native := &historyTaskNative{receipt: dms.IntakeReceipt{ID: task.ID, MailboxID: o.MailboxID, SHA256: task.SHA256, State: "stored"}}
	source := &activationTaskSource{proof: &proved, t: t}
	c := Consumer{Ledger: ledger, Native: native, Source: source, Directory: t.TempDir()}
	if _, code, e := c.runTask(t.Context(), task); e == nil || code != "ledger-unavailable" || len(source.acknowledgements) != 0 || ledger.task.Phase != "native" || native.imports != 0 {
		t.Fatal("failed proof write did not stop ACK")
	}
	ledger.recordErr = nil
	got, code, e := c.runTask(t.Context(), ledger.task)
	if e != nil || code != "" || got.Phase != "complete" || !proved || len(source.acknowledgements) != 1 || native.imports != 0 || ledger.beginCalls != 0 || ledger.proofCalls != 3 {
		t.Fatal("reconciliation bypassed original proof/receipt ordering", e)
	}
}
