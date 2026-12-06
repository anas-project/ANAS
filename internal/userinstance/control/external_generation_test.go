package control

// TEST_CASES: GPD-T-005, GPD-T-029
import (
	"context"
	"strings"
	"testing"

	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
)

// An administrator may start and stop the registered engine after controller
// startup. Its cached 'created' observation is not the current stopped
// generation. First access must observe the actual host state before mutation.
func TestLifecycleObservesExternalGenerationBeforeWake(t *testing.T) {
	for _, state := range []string{"exited", "running", "unavailable"} {
		t.Run(state, func(t *testing.T) {
			f := fakeInstances()
			l := lifecycle(t, settings(t), f, admitted)
			f.mu.Lock()
			r := f.state["private-1"]
			r.Generation = strings.Repeat("c", 64)
			r.State, r.Health = "exited", "none"
			if state == "running" {
				r.State, r.Health, r.LimitsReady = "running", "healthy", true
			}
			f.state["private-1"] = r
			f.fail["inspect"] = state == "unavailable"
			before := len(f.calls)
			f.mu.Unlock()
			lease, err := l.Acquire(context.Background(), a)
			if lease != nil {
				lease.Close()
			}
			if state == "unavailable" {
				if err == nil || lease != nil || l.Snapshot().RunningUsers != 1 {
					t.Fatal("unknown host state must fail closed and reserve capacity", err)
				}
			} else if err != nil || lease == nil {
				t.Fatal("fresh external generation was not reconciled on first access", err)
			}
			f.mu.Lock()
			calls := append([]runtimeCall(nil), f.calls[before:]...)
			f.mu.Unlock()
			want := 1
			if state == "exited" {
				want = 2
			}
			if len(calls) != want || calls[0].action != "inspect" || calls[0].instance != "private-1" {
				t.Fatal("wake must observe only the selected instance once", calls)
			}
			if state == "exited" && (calls[1].action != "start" || calls[1].generation != r.Generation) {
				t.Fatal("wake used stale generation or replayed a mutation", calls)
			}
			if state == "running" && (!engineRuntime.ValidResult(r) || l.Snapshot().RunningUsers != 1) {
				t.Fatal("external running generation was not counted")
			}
		})
	}
}
