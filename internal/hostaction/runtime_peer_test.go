package hostaction

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestRuntimeInstallationPeerIsExplicitAndActionScoped(t *testing.T) {
	p := installationPolicy{Schema: runtimeInstallationSchema, Release: installedRelease(), RuntimePeer: &RuntimePeerIdentity{UID: 12345, GID: 12346}}
	body, _ := json.Marshal(p)
	if _, err := decodeInstallation(body, installedRelease()); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		strings.Replace(string(body), `/v4`, `/v3`, 1),
		strings.Replace(string(body), `,"runtime_peer":{"uid":12345,"gid":12346}`, ``, 1),
		strings.Replace(string(body), `"uid":12345`, `"uid":0`, 1),
		strings.Replace(string(body), `"gid":12346`, `"gid":0`, 1),
		strings.Replace(string(body), `"uid":12345`, `"uid":4294967295`, 1),
		strings.Replace(string(body), `"uid":12345`, `"uid":12345,"uid":12345`, 1),
		strings.Replace(string(body), `"uid":12345`, `"uid":"12345"`, 1),
		strings.Replace(string(body), `"uid":12345`, `"UID":12345`, 1),
	} {
		if _, err := decodeInstallation([]byte(raw), installedRelease()); err == nil {
			t.Fatal("ambiguous enrollment accepted", raw)
		}
	}
	ctx := context.Background()
	owner := Peer{pid: 99, uid: 12345, gid: 12346}
	for _, spec := range actionSpecs() {
		want := isWorkspaceAction(spec.Name) || spec.Name == ActionInvocationStatus
		if got := p.peers().authorizesAction(ctx, owner, spec.Name); got != want {
			t.Fatal(spec.Name, got, want)
		}
		if !p.peers().authorizesAction(ctx, Peer{pid: 99}, spec.Name) {
			t.Fatal("root regressed", spec.Name)
		}
	}
	for _, peer := range []Peer{{pid: 99, uid: 12344, gid: 12346}, {pid: 99, uid: 12345, gid: 12347}, {pid: 1, uid: 12345, gid: 12346}} {
		if p.peers().authorizes(ctx, peer) {
			t.Fatal("unregistered kernel identity admitted", peer)
		}
	}
	if (PeerPolicy{}).authorizes(ctx, owner) {
		t.Fatal("legacy root-only policy widened")
	}
	if p.fileMode() != 0640 || p.socketMode() != 0660 || p.socketGroup() != 12346 {
		t.Fatal("installation permissions")
	}
}
