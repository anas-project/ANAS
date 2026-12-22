package runner

import (
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/userinstance"
)

func TestUserInstanceAdminConfirmation(t *testing.T) {
	r := userinstance.Record{ID: "u-" + strings.Repeat("2", 32), Stage: "container", Failure: "container_failed", TokenDigest: strings.Repeat("a", 64)}
	var o managedContainerObservation
	command := func(action string) userinstance.AdminRequest {
		return userinstance.AdminRequest{Action: action, Instance: r.ID, Generation: adminGeneration(r, o)}
	}
	reject := func(q userinstance.AdminRequest) {
		t.Helper()
		if got, err := adminTransition(r, o, q); err == nil || got != r {
			t.Fatal("unconfirmed mutation", q.Action)
		}
	}
	apply := func(action string) {
		t.Helper()
		got, err := adminTransition(r, o, command(action))
		if err != nil || got.TokenDigest != r.TokenDigest || got.ID != r.ID || got.Failure != r.Failure {
			t.Fatal("registration changed", action, err)
		}
		r = got
	}
	reject(command("stop"))
	stale := command("enable")
	apply("disable")
	if !r.Disabled || !r.ManualStop {
		t.Fatal("not suspended")
	}
	reject(stale)
	apply("enable")
	if r.Disabled || !r.ManualStop {
		t.Fatal("unexpected automatic resume")
	}
	r.Stage, r.Failure, r.Policy = "ready", "", "always"
	o.State, o.ID = "running", "a"
	stale = command("stop")
	o.ID = "b"
	reject(stale)
	reject(command("restrict"))
	o.State = "exited"
	apply("restrict")
	if !r.DefaultOnly || r.Policy != "" {
		t.Fatal("unrestricted")
	}
	apply("unrestrict")
	if r.DefaultOnly || r.Policy != "" {
		t.Fatal("stale choice restored")
	}
	reject(command("delete"))
}

func TestUserInstanceDeleteConfirmation(t *testing.T) {
	r := userinstance.Record{ID: "u-" + strings.Repeat("a", 32), Disabled: true, ManualStop: true, Stage: "ready", Engine: &userinstance.EngineOrigin{Container: strings.Repeat("c", 64)}}
	o := managedContainerObservation{State: "exited", ID: r.Engine.Container}
	request := func() userinstance.AdminRequest {
		return userinstance.AdminRequest{Module: "gopeed", Deployment: "current", Action: "delete", Instance: r.ID, ConfirmInstance: r.ID, Generation: adminGeneration(r, o)}
	}
	reject := func(q userinstance.AdminRequest) {
		t.Helper()
		if got, err := adminTransition(r, o, q); err == nil || got != r {
			t.Fatal("unsafe transition")
		}
	}
	q := request()
	q.ConfirmInstance = ""
	reject(q)
	stale := request()
	o.ID = "other"
	reject(stale)
	reject(request())
	o.ID = r.Engine.Container
	o.PID = 1
	reject(request())
	o.PID = 0
	r.Disabled = false
	reject(request())
	r.Disabled = true
	var err error
	r, err = adminTransition(r, o, request())
	if err != nil || r.Stage != "deleting" {
		t.Fatal(err)
	}
	o = managedContainerObservation{}
	reject(stale)
	q = request()
	q.Action = "enable"
	q.ConfirmInstance = ""
	reject(q)
	if got, err := adminTransition(r, o, request()); err != nil || got != r {
		t.Fatal("retry", err)
	}
}
