package control

import "testing"

func TestConsoleOwnerOperations(t *testing.T) {
	f := fakeInstances()
	l := lifecycle(t, settings(t), f, admitted)
	for _, item := range [][2]string{{"status", "stopped"}, {"start", "running"}, {"restart", "running"}, {"stop", "stopped"}, {"status", "stopped"}} {
		if got, err := l.OwnerAction(t.Context(), a, item[0]); err != nil || got != item[1] {
			t.Fatal(item, got, err)
		}
	}
	if f.count("start") != 2 || f.count("stop") != 2 {
		t.Fatal("unexpected mutations")
	}
	for _, c := range f.calls {
		if c.instance != "private-1" && c.action != "inspect" {
			t.Fatal("other user mutated")
		}
	}
	if err := l.Revoke(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	if _, err := l.OwnerAction(t.Context(), a, "start"); err != ErrDenied {
		t.Fatal("revoked owner action")
	}
}
