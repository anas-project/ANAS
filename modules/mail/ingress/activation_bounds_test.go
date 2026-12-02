// TEST_CASES: MAILMOD-T-119
package ingress

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/store"
)

type activationBoundWorkerLedger struct {
	activationWorkerLedger
	bindings func(context.Context) ([]store.CloudflareRuleBinding, error)
	observe  func(context.Context) error
}

func (l *activationBoundWorkerLedger) CloudflareRuleBindings(ctx context.Context, _, _ string) ([]store.CloudflareRuleBinding, error) {
	return l.bindings(ctx)
}
func (l *activationBoundWorkerLedger) ObserveCloudflareRule(ctx context.Context, _, _, _, _ string, _ store.CloudflareRuleFact) error {
	return l.observe(ctx)
}

type activationBoundForwardLedger struct {
	activationForwardLedger
	destination func(context.Context) (store.ForwardDestinationIntent, error)
	rules       func(context.Context) ([]store.ForwardRuleIntent, error)
}

func (l *activationBoundForwardLedger) ReadForwardDestination(ctx context.Context, _, _, _, _, _ string, _ Route) (store.ForwardDestinationIntent, error) {
	return l.destination(ctx)
}
func (l *activationBoundForwardLedger) ForwardRules(ctx context.Context, _, _, _, _, _ string) ([]store.ForwardRuleIntent, error) {
	return l.rules(ctx)
}

func activationBoundClaim(c *SourceClient, r Route, action string) store.SetupVerificationInboundClaim {
	return store.SetupVerificationInboundClaim{SourceID: c.cfg.ID, Generation: c.cfg.Generation, Owner: r.OwnerAnchor, Action: action, Target: store.SetupVerificationTarget{Address: r.Address, MailboxID: r.MailboxID, ClaimVersion: r.ClaimVersion}}
}
func activationAssertDBBound(t *testing.T, ctx context.Context) {
	t.Helper()
	deadline, ok := ctx.Deadline()
	if !ok || time.Until(deadline) <= 0 || time.Until(deadline) > 3*time.Second {
		t.Error("ledger call did not receive its own live maximum three-second deadline")
	}
}

// These cases call the actual activation adapters. A ledger sentinel stops the
// operation at the exact audited call; the borrowed-rule case uses the normal
// strict two-GET parser and no network/mutation. The lock cases exercise the
// same mutex held by the ordinary synchronizer and always release it on failure.
func TestIngressActivationExplicitDBBoundsAndCancelableWorkerLock(t *testing.T) {
	sentinel := errors.New("controlled ledger stop")
	t.Run("worker-bindings-deadline", func(t *testing.T) {
		source, client, _ := cloudRuleFixture(t)
		calls := 0
		ledger := &activationBoundWorkerLedger{bindings: func(ctx context.Context) ([]store.CloudflareRuleBinding, error) {
			calls++
			activationAssertDBBound(t, ctx)
			return nil, sentinel
		}}
		sync := CloudflareRuleSync{Client: client}
		_, e := sync.ApplyActivationRule(t.Context(), ledger, activationBoundClaim(source, Route{Address: "alice@example.test"}, "public-rule"), nil, func(context.Context) error { t.Error("authority reached after failed read"); return nil })
		if !errors.Is(e, sentinel) || calls != 1 {
			t.Fatal("ledger error was not returned exactly once", e)
		}
	})
	t.Run("worker-observation-deadline", func(t *testing.T) {
		source, client, rule := cloudRuleFixture(t)
		gets, authority, observed := 0, 0, 0
		source.http.Transport = routeTransport(func(r *http.Request) (*http.Response, error) {
			if r.Method != http.MethodGet {
				t.Error("borrowed observation sent mutation")
				return nil, sentinel
			}
			gets++
			return routeResponse(200, map[string]any{"success": true, "result": []CloudflareRule{rule}, "result_info": map[string]any{"page": 1, "per_page": 50, "count": 1, "total_count": 1}}), nil
		})
		ledger := &activationBoundWorkerLedger{bindings: func(ctx context.Context) ([]store.CloudflareRuleBinding, error) {
			activationAssertDBBound(t, ctx)
			return []store.CloudflareRuleBinding{{Address: "alice@example.test", Fact: ruleFact(rule)}}, nil
		}, observe: func(ctx context.Context) error { observed++; activationAssertDBBound(t, ctx); return sentinel }}
		sync := CloudflareRuleSync{Client: client}
		_, e := sync.ApplyActivationRule(t.Context(), ledger, activationBoundClaim(source, Route{Address: "alice@example.test"}, "public-rule"), nil, func(context.Context) error { authority++; return nil })
		if !errors.Is(e, sentinel) || gets != 2 || authority != 1 || observed != 1 {
			t.Fatal("same borrowed-rule observations or ledger error changed", e)
		}
	})
	for _, action := range []string{"destination", "public-rule"} {
		t.Run("forward-"+action+"-destination-deadline", func(t *testing.T) {
			source, client, route, _, _ := forwardFixture(t)
			calls := 0
			ledger := &activationBoundForwardLedger{destination: func(ctx context.Context) (store.ForwardDestinationIntent, error) {
				calls++
				activationAssertDBBound(t, ctx)
				return store.ForwardDestinationIntent{}, sentinel
			}}
			claim := activationBoundClaim(source, route, action)
			deny := func(context.Context) error { t.Error("authority reached after failed read"); return sentinel }
			var e error
			if action == "destination" {
				_, e = client.ApplyActivationDestination(t.Context(), ledger, claim, deny)
			} else {
				_, e = client.ApplyActivationForward(t.Context(), ledger, claim, deny)
			}
			if !errors.Is(e, sentinel) || calls != 1 {
				t.Fatal("destination ledger error was not returned exactly once", e)
			}
		})
	}
	t.Run("forward-rules-deadline", func(t *testing.T) {
		source, client, route, _, id := forwardFixture(t)
		reads, rules := 0, 0
		ledger := &activationBoundForwardLedger{destination: func(ctx context.Context) (store.ForwardDestinationIntent, error) {
			reads++
			activationAssertDBBound(t, ctx)
			return store.ForwardDestinationIntent{State: "created", DestinationID: id}, nil
		}, rules: func(ctx context.Context) ([]store.ForwardRuleIntent, error) {
			rules++
			activationAssertDBBound(t, ctx)
			return nil, sentinel
		}}
		_, e := client.ApplyActivationForward(t.Context(), ledger, activationBoundClaim(source, route, "close-public-rule"), func(context.Context) error { t.Error("authority reached after failed read"); return sentinel })
		if !errors.Is(e, sentinel) || reads != 1 || rules != 1 {
			t.Fatal("rule ledger error was not returned exactly once", e)
		}
	})
	for _, mode := range []string{"parent-canceled", "own-three-second-cap"} {
		t.Run("worker-lock-"+mode, func(t *testing.T) {
			source, client, _ := cloudRuleFixture(t)
			sync := CloudflareRuleSync{Client: client}
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()
			if mode == "parent-canceled" {
				cancel()
			}
			ledger := &activationBoundWorkerLedger{bindings: func(context.Context) ([]store.CloudflareRuleBinding, error) { return nil, sentinel }}
			sync.mu.Lock()
			locked := true
			defer func() {
				if locked {
					sync.mu.Unlock()
				}
			}()
			done := make(chan error, 1)
			started := time.Now()
			go func() {
				_, e := sync.ApplyActivationRule(ctx, ledger, activationBoundClaim(source, Route{Address: "alice@example.test"}, "public-rule"), nil, func(context.Context) error { return sentinel })
				done <- e
			}()
			bound := 4 * time.Second
			if mode == "parent-canceled" {
				bound = 200 * time.Millisecond
			}
			timer := time.NewTimer(bound)
			defer timer.Stop()
			var e error
			completed := false
			select {
			case e = <-done:
				completed = true
			case <-timer.C:
				t.Error("activation lock ignored its own cancellation/bounded waiting contract")
			}
			// Always release the ordinary lock, including on the old-source counterexample.
			sync.mu.Unlock()
			locked = false
			if !completed {
				select {
				case e = <-done:
				case <-time.After(time.Second):
					t.Fatal("controlled adapter did not return after lock release")
				}
			}
			want := context.DeadlineExceeded
			if mode == "parent-canceled" {
				want = context.Canceled
			}
			if !errors.Is(e, want) {
				t.Error("waiting request was not canceled before ledger/provider work", e)
			}
			if completed && mode == "own-three-second-cap" && time.Since(started) < 2900*time.Millisecond {
				t.Error("activation's new three-second atom was silently shortened")
			}
		})
	}
}
