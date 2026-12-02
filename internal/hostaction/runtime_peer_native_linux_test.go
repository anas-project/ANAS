//go:build linux

package hostaction

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/actionabi"
	"github.com/anas-project/ANAS/internal/consoleconfig"
)

// Opt in only inside a freshly created root-owned fixture. No installed
// configuration, systemd unit, network rule, account or container is changed.
func TestRuntimePeerNative(t *testing.T) {
	if os.Getenv("ANAS_RUNTIME_PEER_CHILD") == "1" {
		path := os.Getenv("ANAS_RUNTIME_PEER_SOCKET")
		c, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(5 * time.Second))
		raw, err := io.ReadAll(os.Stdin)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = c.Write(raw); err != nil {
			t.Fatal(err)
		}
		c.CloseWrite()
		// A denial may reset a stream without reading the untrusted payload.
		reply, _ := io.ReadAll(c)
		os.Stdout.Write(reply)
		return
	}
	base := os.Getenv("ANAS_RUNTIME_PEER_NATIVE_DIR")
	if base == "" {
		t.Skip("fresh root private peer fixture required")
	}
	if os.Geteuid() != 0 || !regexp.MustCompile(`^/tmp/anas-gopeed-peer-[A-Za-z0-9]{6}$`).MatchString(base) {
		t.Fatal("unexpected fixture")
	}
	st, err := os.Lstat(base)
	if err != nil || !st.IsDir() || st.Mode().Perm() != 0755 || st.Sys().(*syscall.Stat_t).Uid != 0 {
		t.Fatal("untrusted fixture")
	}
	if marker, err := os.ReadFile(filepath.Join(base, "fixture")); err != nil || string(marker) != "anas runtime peer fixture v1\n" {
		t.Fatal("missing marker")
	}
	const uid = 12345
	const gid = 12346
	for _, dir := range []string{"etc/anas", "run/anas", "workspace", "foreign"} {
		if err := os.MkdirAll(filepath.Join(base, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	workspace := filepath.Join(base, "workspace")
	foreign := filepath.Join(base, "foreign")
	if os.Chown(workspace, uid, gid) != nil || os.Chmod(workspace, 0700) != nil || os.Chown(foreign, 23456, gid) != nil || os.Chmod(foreign, 0700) != nil {
		t.Fatal("fixture ownership")
	}
	prevConfig, prevRun := runtimeServiceConfig, runRuntimeLimits
	defer func() { runtimeServiceConfig = prevConfig; runRuntimeLimits = prevRun }()
	registered := true
	runtimeServiceConfig = func() (consoleconfig.Config, error) {
		c := consoleconfig.Config{HostActions: true}
		if registered {
			c.Workspaces = []consoleconfig.Workspace{{ID: "main", Path: workspace}, {ID: "foreign", Path: foreign}}
		}
		return c, nil
	}
	calls := 0
	runRuntimeLimits = func(ctx context.Context, action string, p RuntimeLimitsParameters) (RuntimeLimitsResult, error) {
		peer, ok := ctx.Value(runtimePeerContextKey{}).(Peer)
		guard, guardOK := ctx.Value(runtimeGuardContextKey{}).(func() error)
		if !ok || !guardOK || peer.uid != uid || peer.gid != gid || guard() != nil {
			return RuntimeLimitsResult{}, ErrDenied
		}
		if err := authorizeRuntimeWorkspace(p.WorkspaceID, peer.uid); err != nil {
			return RuntimeLimitsResult{}, err
		}
		if p.WorkspaceID == "foreign" {
			t.Fatal("foreign owner passed")
		}
		calls++
		return RuntimeLimitsResult{Schema: RuntimeLimitsActionSchema, DeploymentID: p.DeploymentID, Instance: p.Instance, Generation: p.Generation, LimitsDigest: p.LimitsDigest}, nil
	}
	policy := installationPolicy{Schema: runtimeInstallationSchema, Release: installedRelease(), RuntimePeer: &RuntimePeerIdentity{UID: uid, GID: gid}}
	policyPath := filepath.Join(base, "etc/anas/hostd.json")
	raw, _ := json.Marshal(policy)
	if os.WriteFile(policyPath, raw, 0640) != nil || os.Chmod(policyPath, 0640) != nil || os.Chown(policyPath, 0, gid) != nil {
		t.Fatal("policy")
	}
	socket := filepath.Join(base, "run/anas/hostd.sock")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if os.Chmod(socket, 0660) != nil || os.Chown(socket, 0, gid) != nil {
		t.Fatal("socket")
	}
	root, err := os.Open(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	ledger, _ := testFileLedger(t)
	journal := &memoryAudit{}
	exchange := func(r actionabi.Request, peerUID, peerGID uint32, expectOpen bool) ([]byte, error) {
		t.Helper()
		body, err := actionabi.EncodeRequest(r)
		if err != nil {
			t.Fatal(err)
		}
		command := exec.Command(os.Args[0], "-test.run=^TestRuntimePeerNative$", "-test.count=1")
		command.Env = append(os.Environ(), "ANAS_RUNTIME_PEER_CHILD=1", "ANAS_RUNTIME_PEER_SOCKET="+socket)
		command.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: peerUID, Gid: peerGID, Groups: []uint32{gid}}}
		command.Stdin = bytes.NewReader(body)
		var out, stderr bytes.Buffer
		command.Stdout = &out
		command.Stderr = &stderr
		if err := command.Start(); err != nil {
			t.Fatal(err)
		}
		listener.SetDeadline(time.Now().Add(5 * time.Second))
		conn, err := listener.AcceptUnix()
		if err != nil {
			command.Process.Kill()
			command.Wait()
			t.Fatal(err, stderr.String())
		}
		fd, err := conn.File()
		conn.Close()
		if err != nil {
			t.Fatal(err)
		}
		activation, err := openActivationAt(t.Context(), int(root.Fd()), fd, installedRelease(), 0, installationPath, activationSocketPath, socket)
		fd.Close()
		if err == nil {
			err = activation.Serve(t.Context(), journal, ledger)
			activation.Close()
		} else {
			conn.Close()
		}
		if childErr := command.Wait(); childErr != nil {
			t.Fatal(childErr, stderr.String(), out.String())
		}
		if !expectOpen && err == nil {
			t.Fatal("invalid installation accepted")
		}
		return out.Bytes(), err
	}
	parameters := runtimeParametersFixture()
	wire, _ := json.Marshal(parameters)
	request := actionabi.Request{ABI: actionabi.Version, JobID: "job-runtime", InvocationID: strings.Repeat("a", 32), Action: ActionRuntimeLimitsCheck, Parameters: wire}
	reply, err := exchange(request, uid, gid, true)
	if err != nil || !bytes.Contains(reply, []byte(`"outcome":"succeeded"`)) || calls != 1 {
		t.Fatal("enrolled runtime peer failed", string(reply), err, calls)
	}
	// Query is scoped by original peer, runtime action, and current registration.
	query := request
	query.Action = ActionInvocationStatus
	query.Parameters = []byte(`{}`)
	if reply, err = exchange(query, uid, gid, true); err != nil || !bytes.Contains(reply, []byte(`"state":"finished"`)) {
		t.Fatal("own query", string(reply), err)
	}
	for _, identity := range [][2]uint32{{23456, gid}, {uid, 23457}} {
		if _, err = exchange(query, identity[0], identity[1], true); !errors.Is(err, ErrDenied) {
			t.Fatal("different kernel identity admitted", identity, err)
		}
	}
	rootRequest := ledgerRequest(strings.Repeat("b", 32))
	if _, err = exchange(rootRequest, uid, gid, true); !errors.Is(err, ErrDenied) {
		t.Fatal("non-root Incus action", err)
	}
	entry, err := ledger.Begin(t.Context(), rootRequest, installedRelease(), PeerIdentity{PID: 99})
	if err != nil {
		t.Fatal(err)
	}
	changed := false
	entry.Finish(actionabi.Event{ABI: actionabi.Version, JobID: rootRequest.JobID, InvocationID: rootRequest.InvocationID, Type: "result", Result: &actionabi.Result{Outcome: actionabi.Succeeded, Changed: &changed, Value: []byte(`{}`)}})
	oldQuery := rootRequest
	oldQuery.Action = ActionInvocationStatus
	if _, err = exchange(oldQuery, uid, gid, true); !errors.Is(err, ErrDenied) {
		t.Fatal("root record query leaked", err)
	}
	foreignParameters := parameters
	foreignParameters.WorkspaceID = "foreign"
	foreignWire, _ := json.Marshal(foreignParameters)
	ctx := context.WithValue(t.Context(), runtimePeerContextKey{}, Peer{pid: 99, uid: uid, gid: gid, verified: true})
	if _, err = openRuntimeScope(ctx, foreignParameters); !errors.Is(err, ErrDenied) {
		t.Fatal("actual scope admitted foreign owner", err)
	}
	foreignRequest := request
	foreignRequest.InvocationID = strings.Repeat("c", 32)
	foreignRequest.Parameters = foreignWire
	if reply, err = exchange(foreignRequest, uid, gid, true); err == nil || !bytes.Contains(reply, []byte(`"code":"runtime_limits_failed"`)) || calls != 1 {
		t.Fatal("foreign workspace executed", string(reply), err, calls)
	}
	registered = false
	if _, err = exchange(query, uid, gid, true); !errors.Is(err, ErrDenied) {
		t.Fatal("revoked workspace query", err)
	}
	for _, bad := range []string{"../escape", strings.Repeat("a", 31), strings.Repeat("a", 33)} {
		if _, err := ledger.RuntimeStatus(t.Context(), request.JobID, bad, PeerIdentity{UID: uid, GID: gid}); !errors.Is(err, ErrDenied) {
			t.Fatal("unsafe record selector", bad, err)
		}
	}
	// Installation drift is refused before peer execution.
	os.Chmod(policyPath, 0660)
	if _, err = exchange(query, uid, gid, false); err == nil {
		t.Fatal("writable policy")
	}
	os.Chmod(policyPath, 0640)
	os.Chmod(socket, 0666)
	if _, err = exchange(query, uid, gid, false); err == nil {
		t.Fatal("world socket")
	}
	if calls != 1 {
		t.Fatal("unexpected backend effects", calls)
	}
	t.Log("real kernel peer: enrolled runtime/query passed; same group, wrong primary group, Incus, root ledger, foreign/revoked workspace, unsafe selector, policy/socket drift refused")
}
