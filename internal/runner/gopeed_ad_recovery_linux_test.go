//go:build linux

package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
)

func adRecoveryFixture() bool { return os.Getenv("ANAS_GOPEED_AD_RECOVERY") == "1" }

// TEST_CASES: GPD-T-012, GPD-T-015, GPD-T-016
// The normal directory/IAM/UI checks run first. This additional scenario uses
// only actual AD changes and the existing native watcher to deliver notices.
func TestGopeedInstalledADRecovery(t *testing.T) {
	if !adRecoveryFixture() || !adUIFixture() || !llngUIFixture() || !multiHTTPFixture() || os.Getenv("ANAS_GOPEED_HTTP_GATEWAY") != "1" {
		t.Skip("new isolated native recovery guest required")
	}
	runGopeedInstalledCoreHostdAdmission(t, true)
}

// Fault injection belongs only to the existing test TLS proxy. It never
// decodes, generates, logs or edits a notification. There is no HTTP control
// endpoint: only this test's local Go code can change the failure flag.
type adRecoveryDelivery struct {
	reject   atomic.Bool
	rejected atomic.Uint64
	accepted atomic.Uint64
}

type adRecoveryStatus struct {
	http.ResponseWriter
	status int
}

func (w *adRecoveryStatus) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
		w.ResponseWriter.WriteHeader(status)
	}
}

func (w *adRecoveryStatus) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(body)
}

func (g *adRecoveryDelivery) handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/oidc/backchannel-logout" {
			next.ServeHTTP(w, r)
			return
		}
		if g.reject.Load() {
			g.rejected.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		observed := &adRecoveryStatus{ResponseWriter: w}
		next.ServeHTTP(observed, r)
		if observed.status == http.StatusOK || observed.status == http.StatusNoContent {
			g.accepted.Add(1)
		}
	})
}

// TEST_CASES: GPD-T-012
func TestADRecoveryFailureScope(t *testing.T) {
	g := &adRecoveryDelivery{}
	var hits int
	h := g.handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("X-Fixture", "untouched")
		w.WriteHeader(http.StatusNoContent)
	}))
	g.reject.Store(true)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "https://fixture/oidc/backchannel-logout", strings.NewReader("opaque-native-payload")))
	if w.Code != 503 || hits != 0 || g.rejected.Load() != 1 || g.accepted.Load() != 0 {
		t.Fatal("outage did not stop only delivery")
	}
	for _, path := range []string{"/api/v1/tasks", "/oidc/login", "/_anas/resume"} {
		w = httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "https://fixture"+path, nil))
		if w.Code != 204 || w.Header().Get("X-Fixture") != "untouched" {
			t.Fatal("test outage altered unrelated route")
		}
	}
	g.reject.Store(false)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "https://fixture/oidc/backchannel-logout", strings.NewReader("same-opaque-native-payload")))
	if w.Code != 204 || hits != 4 || g.accepted.Load() != 1 || g.rejected.Load() != 1 {
		t.Fatal("real receiver acknowledgement not observed")
	}
}

func startFixtureDirectoryWatcher(t *testing.T) {
	t.Helper()
	command := "exec /usr/bin/perl /opt/anas/directory-watch.pl >/tmp/anas-directory-watch.log 2>&1"
	if adRecoveryFixture() {
		command = "umask 077; printf '%s\\n' \"$$\" > /var/lib/anas-dirwatch/fixture-worker.pid; " + command
	}
	adDocker(t, "exec", "--detach", "--user", "33:33", "anas-llng-official-ui-fixture", "/bin/sh", "-c", command)
}

func restartFixtureDirectoryWatcher(t *testing.T) {
	t.Helper()
	// Validate both the exact argv and UID before stopping this one fixture
	// process. Do not use pkill, stop the IAM server, or erase durable state.
	const stop = `use strict; use warnings;
die "wrong uid" unless $> == 33;
open my $f,'<','/var/lib/anas-dirwatch/fixture-worker.pid' or die "no pid";
my $pid=<$f>; close $f; chomp $pid; die "bad pid" unless $pid =~ /\A[1-9][0-9]*\z/ && $pid > 1;
open my $c,'<',"/proc/$pid/cmdline" or die "no process"; local $/; my $cmd=<$c>; close $c;
die "wrong worker" unless $cmd eq "/usr/bin/perl\0/opt/anas/directory-watch.pl\0";
die "wrong owner" unless (stat("/proc/$pid"))[4] == 33;
kill 'TERM',$pid or die "stop failed";
for (1..100) { if (! -e "/proc/$pid") { print "EXACT_WATCHER_STOPPED\n"; exit 0; } select undef,undef,undef,0.1; }
die "worker did not exit";`
	before, err := os.ReadFile("/fixture/llng-native/dirwatch/fixture-worker.pid")
	if err != nil {
		t.Fatal("worker identity missing")
	}
	body := adDocker(t, "exec", "--user", "33:33", "anas-llng-official-ui-fixture", "/usr/bin/perl", "-e", stop)
	if !bytes.Contains(body, []byte("EXACT_WATCHER_STOPPED")) {
		t.Fatal("worker exit not confirmed")
	}
	startFixtureDirectoryWatcher(t)
	adRecoveryWait(t, "watcher restart identity", 10*time.Second, func() bool {
		after, err := os.ReadFile("/fixture/llng-native/dirwatch/fixture-worker.pid")
		return err == nil && len(after) > 1 && !bytes.Equal(after, before)
	})
}

func adRecoveryWait(t *testing.T, reason string, timeout time.Duration, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !check() {
		if time.Now().After(deadline) || t.Context().Err() != nil {
			t.Fatal(reason)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func adRecoveryEvent(after uint64, dn, attribute string) uint64 {
	body, err := os.ReadFile(adFixtureRoot + "/events/events.jsonl")
	if err != nil {
		return 0
	}
	var seq uint64
	for _, line := range bytes.Split(body, []byte{'\n'}) {
		var row struct {
			Seq        uint64   `json:"seq"`
			DN         string   `json:"dn"`
			Op         string   `json:"op"`
			Attributes []string `json:"attributes"`
		}
		if json.Unmarshal(line, &row) != nil || row.Seq <= after || row.Op != "Modify" || !strings.EqualFold(row.DN, dn) {
			continue
		}
		for _, a := range row.Attributes {
			if strings.EqualFold(a, attribute) && row.Seq > seq {
				seq = row.Seq
			}
		}
	}
	return seq
}

func adRecoveryCursor() (uint64, uint64, bool) {
	body, err := os.ReadFile("/fixture/llng-native/dirwatch/health.json")
	var health struct {
		Cursor  json.Number `json:"cursor"`
		Pending uint64      `json:"pending"`
	}
	if err != nil || json.Unmarshal(body, &health) != nil {
		return 0, 0, false
	}
	cursor, err := strconv.ParseUint(health.Cursor.String(), 10, 64)
	return cursor, health.Pending, err == nil
}

func adRecoveryPolicy(anchor string) bool {
	body, err := os.ReadFile("/fixture/llng-native/dirwatch/policy-recipients.json")
	return err == nil && adRecoveryPolicyValue(body, anchor)
}

func adRecoveryPending(anchor string) (string, int) {
	body, err := os.ReadFile("/fixture/llng-native/dirwatch/pending.json")
	var ledger struct {
		Pending map[string]struct {
			Type    string      `json:"type"`
			Client  string      `json:"client"`
			Cutoff  json.Number `json:"policy_cutoff"`
			Session struct {
				Anchor string `json:"anasIdentityAnchor"`
			} `json:"session"`
		} `json:"pending"`
	}
	if err != nil || json.Unmarshal(body, &ledger) != nil {
		return "", 0
	}
	for _, record := range ledger.Pending {
		if record.Type == "notify" && record.Client == "anas-gopeed" && record.Session.Anchor == anchor {
			v, err := strconv.ParseFloat(record.Cutoff.String(), 64)
			if err == nil && v > 0 && !math.IsNaN(v) && !math.IsInf(v, 0) {
				return record.Cutoff.String(), len(ledger.Pending)
			}
		}
	}
	return "", len(ledger.Pending)
}

const adRecoverySchema = "anas-isolated-ad-recovery/v1"

func publishADRecovery(t *testing.T, name, phase string, value map[string]any) {
	t.Helper()
	if value == nil {
		value = map[string]any{}
	}
	value["schema"], value["phase"] = adRecoverySchema, phase
	body, err := json.Marshal(value)
	if err != nil || writeFileAtomic("/fixture/"+name+".json", body, 0600) != nil {
		t.Fatal("recovery checkpoint publication")
	}
}

func awaitADRecovery(t *testing.T, name, phase string) {
	t.Helper()
	adRecoveryWait(t, "browser recovery checkpoint "+phase, 140*time.Second, func() bool {
		body, err := os.ReadFile("/fixture/" + name + ".json")
		if os.IsNotExist(err) {
			return false
		}
		var result struct {
			Schema string `json:"schema"`
			Phase  string `json:"phase"`
			Passed bool   `json:"passed"`
		}
		if err != nil || json.Unmarshal(body, &result) != nil || result.Schema != adRecoverySchema || result.Phase != phase || !result.Passed {
			t.Fatal("failed or invalid browser recovery checkpoint", phase)
		}
		return true
	})
}

func exerciseADRecovery(t *testing.T, workspace string, api *engineRuntime.Client, ready map[string]any, delivery *adRecoveryDelivery) {
	t.Helper()
	if delivery == nil {
		t.Fatal("recovery injection not wired")
	}
	defer delivery.reject.Store(false)
	t.Cleanup(func() {
		if !t.Failed() {
			return
		}
		// Keep the native observation that caused a failed comparison. No
		// token is generated or parsed here, and this evidence stays private.
		observations := map[string]json.RawMessage{}
		for _, name := range []string{"health", "cursor", "pending", "policy-recipients"} {
			body, err := os.ReadFile("/fixture/llng-native/dirwatch/" + name + ".json")
			if err == nil && json.Valid(body) {
				observations[name] = body
			}
		}
		body, err := json.Marshal(observations)
		if err == nil {
			_ = os.WriteFile("/fixture/logs/ad-recovery-state-private.json", body, 0600)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		log, _ := fileInstallDocker(ctx, nil, "exec", "anas-llng-official-ui-fixture", "cat", "/tmp/anas-directory-watch.log")
		_ = os.WriteFile("/fixture/logs/ad-watcher-private.log", log, 0600)
	})
	// These are observations, not test-originated stop/start operations.
	observe := func(id string) engineRuntime.Result {
		t.Helper()
		state, err := api.Control(t.Context(), id, "inspect", "", 30)
		if err != nil {
			t.Fatal("actual recovery runtime observation", err)
		}
		return state
	}
	ids := []string{httpFixtureInstance, multiHTTPInstance}
	stopped := map[string]engineRuntime.Result{}
	for _, id := range ids {
		state := observe(id)
		if !state.Stopped() {
			t.Fatal("initial directory stop not settled")
		}
		stopped[id] = state
	}
	previous, _, ok := adRecoveryCursor()
	if !ok {
		t.Fatal("initial native cursor missing")
	}
	adDocker(t, "exec", adFixtureDC, "python3", "/fixture-input/change.py", "add-alice")
	adDocker(t, "exec", adFixtureDC, "python3", "/fixture-input/change.py", "enable-bob")
	groupDN := "CN=Gopeed Users,CN=Users,DC=fileaccess,DC=test"
	userDN := "CN=bob,OU=People,DC=fileaccess,DC=test"
	adRecoveryWait(t, "actual directory readmission not reconciled", 60*time.Second, func() bool {
		a, b := adRecoveryEvent(previous, groupDN, "member"), adRecoveryEvent(previous, userDN, "userAccountControl")
		cursor, pending, ok := adRecoveryCursor()
		return ok && a > previous && b > previous && cursor >= a && cursor >= b && pending == 0 && adRecoveryPolicy(fileAccessTestAnchor) && adRecoveryPolicy(multiHTTPAnchor)
	})
	assertStopped := func() {
		t.Helper()
		for _, id := range ids {
			state := observe(id)
			if !state.Stopped() || state.Generation != stopped[id].Generation {
				t.Fatal("readmission or explicit resume started work")
			}
		}
	}
	assertStopped()
	initial, err := os.ReadFile("/fixture/iam-ui-browser-result.json")
	if err != nil {
		t.Fatal(err)
	}
	var browser struct {
		Tasks   json.RawMessage `json:"tasks"`
		Partial json.RawMessage `json:"partial_tasks"`
		BT      json.RawMessage `json:"bt_tasks"`
	}
	if json.Unmarshal(initial, &browser) != nil || len(browser.Tasks) == 0 {
		t.Fatal("original browser task witnesses missing")
	}
	names := []string{"partial-active.bin", "partial-paused.bin"}
	content := func(_ string) []byte { return partialSourceContent() }
	sourceRoot := partialSourceRoot
	if btRecoveryFixture() {
		names = btFixtureNames
		content = btFixtureContent
		sourceRoot = btFixtureSourceRoot
		browser.Partial = browser.BT
	}
	if len(browser.Partial) == 0 {
		t.Fatal("original incomplete task witnesses missing")
	}
	partialBefore := map[string][]byte{}
	partialObjects := map[string]os.FileInfo{}
	btFiles := map[string]any{}
	if btRecoveryFixture() {
		t.Cleanup(func() {
			body, err := json.Marshal(btFiles)
			if err == nil {
				_ = os.WriteFile("/fixture/logs/bt-file-observations.json", body, 0600)
			}
		})
	}
	for _, name := range names {
		path := filepath.Join(workspace, "userdata/sample_files/Home/alice/Downloads", name)
		if btRecoveryFixture() {
			// The pinned anacrolix storage writes an incomplete payload as
			// .part and promotes that same inode only after all pieces pass.
			// Never "repair" its filename or disable the native part files.
			if _, err := os.Lstat(path); !os.IsNotExist(err) {
				t.Fatal("unfinished BT file was already promoted", name)
			}
			path += ".part"
		}
		body, e := os.ReadFile(path)
		object, statErr := os.Stat(path)
		if e != nil || statErr != nil || len(body) < 64<<10 || !bytes.Equal(body[:64<<10], content(name)[:64<<10]) || bytes.Equal(body, content(name)) {
			t.Fatalf("not a genuine incomplete download: file=%s read_ok=%v stat_ok=%v bytes=%d", name, e == nil, statErr == nil, len(body))
		}
		if btRecoveryFixture() && btVerifiedPieces(name, body) != 2 {
			t.Fatal("BT stop did not preserve the two actual verified pieces", name)
		}
		if btRecoveryFixture() {
			stat := object.Sys().(*syscall.Stat_t)
			identity := actualADBinding(t, workspace, httpFixtureInstance).Result.Identity
			if stat.Uid != identity.UID || stat.Gid != identity.GID || object.Mode().Perm() != 0600 {
				t.Fatal("BT partial file has wrong actual ownership")
			}
			btFiles[name+".before"] = map[string]any{"inode": stat.Ino, "uid": stat.Uid, "gid": stat.Gid, "mode": "0600", "bytes": len(body), "verified_pieces": 2, "path_suffix": ".part"}
		}
		partialBefore[name], partialObjects[name] = body, object
	}
	publication := map[string]any{"origin": ready["origin"], "issuer": ready["issuer"], "spki": ready["spki"], "people": []string{"alice", "bob"}, "tasks": browser.Tasks, "partial_tasks": browser.Partial}
	if btRecoveryFixture() {
		publication["transfer_kind"] = "bt"
	}
	publishADRecovery(t, "ad-recovery-ready", "ready", publication)
	awaitADRecovery(t, "ad-recovery-resumed", "resumed")
	assertStopped()
	t.Log("REAL_AD_EXPLICIT_READMISSION_NO_AUTOSTART_VERIFIED")
	if os.WriteFile(filepath.Join(sourceRoot, "release"), nil, 0600) != nil {
		t.Fatal("release only the bounded fixture source")
	}
	publishADRecovery(t, "ad-recovery-wake", "wake", nil)
	awaitADRecovery(t, "ad-recovery-woke", "woke")
	running := map[string]engineRuntime.Result{}
	for _, id := range ids {
		state := observe(id)
		if !state.Ready() || state.Generation == stopped[id].Generation {
			t.Fatal("authenticated request did not create a new running generation")
		}
		running[id] = state
	}
	for index, name := range names {
		path := filepath.Join(workspace, "userdata/sample_files/Home/alice/Downloads", name)
		if btRecoveryFixture() && index == 1 {
			path += ".part"
		}
		body, e := os.ReadFile(path)
		object, statErr := os.Stat(path)
		wantMode := os.FileMode(0600)
		if e != nil || statErr != nil || !os.SameFile(partialObjects[name], object) || object.Mode().Perm() != wantMode {
			t.Fatal("partial recovery changed the original file object", name)
		}
		if index == 0 {
			resumed := partialResumeObserved(partialSourceRoot)
			if btRecoveryFixture() {
				resumed = btFixtureResumeProof(sourceRoot, name)
			}
			if !bytes.Equal(body, content(name)) || !resumed {
				t.Fatal("task did not continue its verified original data")
			}
			if btRecoveryFixture() {
				if _, err := os.Lstat(path + ".part"); !os.IsNotExist(err) {
					t.Fatal("completed BT part file not promoted")
				}
				verifyBTPersonalReadBoundary(t, workspace, name)
			}
		} else if !bytes.Equal(body, partialBefore[name]) {
			t.Fatal("manually paused task wrote data after restart")
		}
		if btRecoveryFixture() {
			stat := object.Sys().(*syscall.Stat_t)
			btFiles[name+".after_first_resume"] = map[string]any{"inode": stat.Ino, "uid": stat.Uid, "gid": stat.Gid, "mode": fmt.Sprintf("%04o", wantMode), "bytes": len(body), "verified_pieces": btVerifiedPieces(name, body)}
		}
	}
	if btRecoveryFixture() {
		t.Logf("REAL_BT_RECOVERY_VERIFIED bytes=%d original_inodes=true verified_pieces_retained=2 manual_pause_unchanged=true", btFixtureSize)
		// The paused magnet task must remain untouched until this separate,
		// explicit browser action. The source and kernel file check are
		// independent of the native API's task-status claim.
		publishADRecovery(t, "bt-recovery-continue-paused", "bt-continue-paused", nil)
		awaitADRecovery(t, "bt-recovery-paused-result", "bt-paused-complete")
		path := filepath.Join(workspace, "userdata/sample_files/Home/alice/Downloads", names[1])
		body, err := os.ReadFile(path)
		object, statErr := os.Stat(path)
		if err != nil || statErr != nil || !os.SameFile(partialObjects[names[1]], object) || object.Mode().Perm() != 0600 || !bytes.Equal(body, content(names[1])) || !btFixtureResumeProof(sourceRoot, names[1]) {
			t.Fatal("explicit magnet continuation failed original-file verification")
		}
		if _, err := os.Lstat(path + ".part"); !os.IsNotExist(err) {
			t.Fatal("completed magnet part file not promoted")
		}
		stat := object.Sys().(*syscall.Stat_t)
		btFiles[names[1]+".after_explicit_continue"] = map[string]any{"inode": stat.Ino, "uid": stat.Uid, "gid": stat.Gid, "mode": "0600", "bytes": len(body), "verified_pieces": btVerifiedPieces(names[1], body)}
		verifyBTPersonalReadBoundary(t, workspace, names[1])
		log, _ := os.ReadFile(filepath.Join(sourceRoot, "requests.jsonl"))
		metadata := false
		for _, line := range bytes.Split(log, []byte{'\n'}) {
			var row struct{ Kind, File string }
			if json.Unmarshal(line, &row) == nil && row.Kind == "metadata" && row.File == names[1] {
				metadata = true
			}
		}
		if !metadata {
			t.Fatal("magnet metadata was not obtained from actual BT peer")
		}
		t.Logf("REAL_MAGNET_EXPLICIT_RESUME_VERIFIED bytes=%d original_inode=true metadata_from_peer=true", btFixtureSize)
	} else {
		t.Logf("REAL_PARTIAL_HTTP_RECOVERY_VERIFIED bytes=%d original_inodes=true nonzero_range=true manual_pause_unchanged=true", partialFileSize)
	}

	// Drop only actual native callbacks at the TLS delivery boundary. The
	// old sessions/running instances are deliberately still present until a
	// real signed notification is eventually acknowledged.
	delivery.reject.Store(true)
	beforeRejected := delivery.rejected.Load()
	previous, _, ok = adRecoveryCursor()
	if !ok {
		t.Fatal("cursor before outage missing")
	}
	adDocker(t, "exec", adFixtureDC, "python3", "/fixture-input/change.py", "remove-alice")
	// A durable notification owns the retry. A failed receiver must not block the directory cursor.
	var cutoff string
	var event uint64
	adRecoveryWait(t, "failed native callback was not retained durably", 45*time.Second, func() bool {
		event = adRecoveryEvent(previous, groupDN, "member")
		cutoff, _ = adRecoveryPending(fileAccessTestAnchor)
		cursor, pending, ok := adRecoveryCursor()
		return ok && event > previous && cutoff != "" && pending > 0 && cursor >= event && delivery.rejected.Load() > beforeRejected
	})
	oldRejected := delivery.rejected.Load()
	restartFixtureDirectoryWatcher(t)
	adRecoveryWait(t, "watcher restart lost or changed pending cutoff", 20*time.Second, func() bool {
		current, n := adRecoveryPending(fileAccessTestAnchor)
		cursor, pending, ok := adRecoveryCursor()
		return ok && current == cutoff && n > 0 && pending > 0 && cursor >= event && delivery.rejected.Load() > oldRejected
	})
	adDocker(t, "exec", adFixtureDC, "python3", "/fixture-input/change.py", "add-alice")
	var regrantEvent uint64
	adRecoveryWait(t, "readmission overwrote a pending revocation", 30*time.Second, func() bool {
		regrantEvent = adRecoveryEvent(event, groupDN, "member")
		current, _ := adRecoveryPending(fileAccessTestAnchor)
		cursor, pending, ok := adRecoveryCursor()
		return ok && regrantEvent > event && cursor >= regrantEvent && pending > 0 && current == cutoff && adRecoveryPolicy(fileAccessTestAnchor)
	})
	t.Logf("REAL_AD_RETRY_RESTART_RETAINED event_seq=%d rejected_attempts=%d", event, delivery.rejected.Load()-beforeRejected)
	publishADRecovery(t, "ad-recovery-reauth", "reauth", nil)
	awaitADRecovery(t, "ad-recovery-reauthenticated", "reauthenticated")
	var authState struct {
		Authorizations map[string]time.Time `json:"authorizations"`
	}
	body, err := os.ReadFile(filepath.Join(workspace, "data/gopeed/control/auth/revocations.json"))
	boundary, parseErr := strconv.ParseFloat(cutoff, 64)
	if err != nil || json.Unmarshal(body, &authState) != nil || parseErr != nil || float64(authState.Authorizations[fileAccessTestAnchor].UnixNano())/1e9 <= boundary {
		t.Fatal("reauthentication was not newer than the captured revocation")
	}
	accepted := delivery.accepted.Load()
	delivery.reject.Store(false)
	adRecoveryWait(t, "restarted watcher did not acknowledge real delayed notifications", 60*time.Second, func() bool {
		cursor, pending, ok := adRecoveryCursor()
		_, remaining := adRecoveryPending(fileAccessTestAnchor)
		return ok && cursor >= regrantEvent && pending == 0 && remaining == 0 && delivery.accepted.Load() > accepted
	})
	for _, id := range ids {
		state := observe(id)
		if !state.Ready() || state.Generation != running[id].Generation {
			t.Fatal("late old revocation stopped a freshly authorized or unrelated instance")
		}
	}
	publishADRecovery(t, "ad-recovery-delivered", "delivered", nil)
	awaitADRecovery(t, "ad-recovery-result", "complete")
	for _, entry := range []struct{ home, name string }{{"alice", "admission.bin"}, {"bob", "bob-ui.bin"}} {
		body, err := os.ReadFile(filepath.Join(workspace, "userdata/sample_files/Home", entry.home, "Downloads", entry.name))
		if err != nil || !bytes.Equal(body, admissionContent()) {
			t.Fatal("recovery changed original download")
		}
	}
	t.Logf("REAL_AD_RECOVERY_AND_RETRY_VERIFIED event_seq=%d committed_regrant=%d callbacks_acknowledged=%d", event, regrantEvent, delivery.accepted.Load()-accepted)
}
