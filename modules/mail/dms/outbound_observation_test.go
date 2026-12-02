// TEST_CASES: MAILMOD-T-107
package dms

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/securefs"
)

func outboundObservationFixture(t *testing.T, lines []byte) (*OutboundObserver, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "mail.log")
	if err := os.WriteFile(path, lines, 0640); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0640); err != nil {
		t.Fatal(err)
	}
	observer, err := newOutboundObserver(filepath.Join(dir, "private"), path)
	if err != nil {
		t.Fatal(err)
	}
	return observer, path
}

func outboundObservationRead(t *testing.T, observer *OutboundObserver, cursor string) OutboundObservationBatch {
	t.Helper()
	batch, err := observer.Read(context.Background(), cursor)
	if err != nil || !validOutboundObservationBatch(batch, cursor) {
		t.Fatalf("bounded native snapshot unavailable: %v", err)
	}
	return batch
}

func appendOutboundObservationBytes(t *testing.T, path string, data []byte) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write(data); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestOutboundObservationReaderReplayRestartAndSafeRecords(t *testing.T) {
	first := append(outboundTestLine("postfix/smtp", "2.0.0", "sent", "250 queued private-body-marker"), '\n')
	second := append(outboundTestLine("postfix/smtp", "4.7.0", "deferred", "host peer[192.0.2.1] said: 451 Rate limit exceeded (in reply to MAIL FROM command)"), '\n')
	original := append(append([]byte{}, first...), second...)
	observer, path := outboundObservationFixture(t, original)
	batch := outboundObservationRead(t, observer, "")
	if batch.Coverage != "gap" || batch.GapReason != "observer-started" || batch.HasMore || len(batch.Events) != 2 || batch.Events[0].Offset != 0 || batch.Events[1].Offset != int64(len(first)) || batch.Events[0].Kind != "upstream-accepted" || batch.Events[1].Category != "rate-limit-reported" {
		t.Fatal("first bounded page did not preserve actual event identities and initial gap")
	}
	replay := outboundObservationRead(t, observer, "")
	if replay.SourceID != batch.SourceID || replay.SegmentID != batch.SegmentID || replay.CursorAfter != batch.CursorAfter || !reflect.DeepEqual(replay.Events, batch.Events) {
		t.Fatal("lost-response replay assigned new event identities")
	}
	clean := outboundObservationRead(t, observer, batch.CursorAfter)
	if clean.Coverage != "continuous" || clean.HasMore || len(clean.Events) != 0 || clean.SourceID != batch.SourceID {
		t.Fatal("unchanged complete record window was not observed consistently")
	}
	restarted, err := newOutboundObserver(observer.stateDir, observer.logPath)
	if err != nil {
		t.Fatal(err)
	}
	afterRestart := outboundObservationRead(t, restarted, batch.CursorAfter)
	if afterRestart.GapReason != "observer-restarted" || afterRestart.SourceID != batch.SourceID || afterRestart.SegmentID != batch.SegmentID || len(afterRestart.Events) != 0 || !afterRestart.SourceStartedAt.Equal(batch.SourceStartedAt) {
		t.Fatal("ordinary observer restart recounted records or hid its observation gap")
	}
	appendOutboundObservationBytes(t, path, append(outboundTestLine("postfix/smtp", "5.1.1", "bounced", "host peer[192.0.2.1] said: 550 No such user (in reply to RCPT TO command)"), '\n'))
	next := outboundObservationRead(t, restarted, afterRestart.CursorAfter)
	if next.Coverage != "continuous" || len(next.Events) != 1 || next.Events[0].Offset != int64(len(original)) || next.Events[0].Kind != "permanent-failure" {
		t.Fatal("append did not retain the exact next native record offset")
	}
	raw, _ := json.Marshal(next)
	for _, secret := range []string{"private-body-marker", "recipient@example.invalid", "192.0.2.1", "ABC12345", "No such user", path} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatal("private native data escaped the safe DTO")
		}
	}
	for _, name := range []string{"lock", "state.json"} {
		info, err := os.Lstat(filepath.Join(observer.stateDir, name))
		if err != nil || securefs.ValidateFileInfo(info, "test metadata") != nil {
			t.Fatal("observer metadata is not a private single-link file")
		}
	}
}

func TestOutboundObservationReaderBoundsAndPartialRecord(t *testing.T) {
	line := append(outboundTestLine("postfix/smtp", "2.0.0", "sent", "250 queued"), '\n')
	partial := outboundTestLine("postfix/smtp", "4.4.1", "deferred", "connect to peer[192.0.2.1]:25: Connection refused")
	data := append(bytes.Repeat(line, 205), partial[:len(partial)/2]...)
	observer, path := outboundObservationFixture(t, data)
	first := outboundObservationRead(t, observer, "")
	if len(first.Events) != 200 || !first.HasMore {
		t.Fatal("native event bound was not enforced")
	}
	second := outboundObservationRead(t, observer, first.CursorAfter)
	if len(second.Events) != 5 || second.HasMore || second.Events[0].Offset != int64(200*len(line)) {
		t.Fatal("partial native record was consumed or a complete event was skipped")
	}
	appendOutboundObservationBytes(t, path, append(partial[len(partial)/2:], '\n'))
	third := outboundObservationRead(t, observer, second.CursorAfter)
	if len(third.Events) != 1 || third.Events[0].Offset != int64(205*len(line)) || third.Events[0].Category != "connection-failed" {
		t.Fatal("trailing partial record did not resume at its original start")
	}
}

func TestOutboundObservationReaderReplacementTruncationAndRewrite(t *testing.T) {
	for _, mode := range []string{"replace", "truncate", "rewrite"} {
		t.Run(mode, func(t *testing.T) {
			line := append(outboundTestLine("postfix/smtp", "2.0.0", "sent", "250 queued"), '\n')
			original := bytes.Repeat(line, 2)
			observer, path := outboundObservationFixture(t, original)
			first := outboundObservationRead(t, observer, "")
			wanted := "native-log-replaced"
			switch mode {
			case "replace":
				if err := os.Rename(path, path+".old"); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, original, 0640); err != nil {
					t.Fatal(err)
				}
			case "truncate":
				wanted = "native-log-truncated"
				if err := os.Truncate(path, int64(len(line))); err != nil {
					t.Fatal(err)
				}
			case "rewrite":
				wanted = "native-log-rewritten"
				changed := bytes.Replace(original, []byte("queued"), []byte("stored"), 1)
				if err := os.WriteFile(path, changed, 0640); err != nil {
					t.Fatal(err)
				}
			}
			next := outboundObservationRead(t, observer, first.CursorAfter)
			if next.GapReason != wanted || next.SourceID != first.SourceID || next.SegmentID == first.SegmentID || len(next.Events) == 0 || next.Events[0].Offset != 0 {
				t.Fatal("changed native bytes reused an old segment or concealed the gap")
			}
		})
	}
}

func TestOutboundObservationReaderIdentityLossAndUnsupportedLayout(t *testing.T) {
	observer, path := outboundObservationFixture(t, append(outboundTestLine("postfix/smtp", "2.0.0", "sent", "250 queued"), '\n'))
	first := outboundObservationRead(t, observer, "")
	if err := os.Remove(filepath.Join(observer.stateDir, "state.json")); err != nil {
		t.Fatal(err)
	}
	next := outboundObservationRead(t, observer, first.CursorAfter)
	if next.SourceID == first.SourceID || next.SegmentID == first.SegmentID || next.Coverage != "gap" || len(next.Events) != 1 {
		t.Fatal("lost private identity reused an old source or trusted its offset")
	}
	appendOutboundObservationBytes(t, path, []byte("unsupported native layout\n"))
	unsupported := outboundObservationRead(t, observer, next.CursorAfter)
	if unsupported.GapReason != "native-layout-unsupported" || len(unsupported.Events) != 0 {
		t.Fatal("unrecognized producer became a successful empty observation")
	}
}

func TestOutboundObservationReaderRejectsUnsafeUnavailableAndForgedInput(t *testing.T) {
	for _, mode := range []string{"missing", "symlink", "hardlink", "mode", "huge"} {
		t.Run(mode, func(t *testing.T) {
			observer, path := outboundObservationFixture(t, nil)
			switch mode {
			case "missing":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				if err := os.Rename(path, path+".other"); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(path+".other", path); err != nil {
					t.Fatal(err)
				}
			case "hardlink":
				if err := os.Link(path, path+".other"); err != nil {
					t.Fatal(err)
				}
			case "mode":
				if err := os.Chmod(path, 0666); err != nil {
					t.Fatal(err)
				}
			case "huge":
				if err := os.Truncate(path, outboundObservationPrefixLimit+1); err != nil {
					t.Fatal(err)
				}
			}
			if batch, err := observer.Read(context.Background(), ""); err == nil || batch.CursorAfter != "" {
				t.Fatal("unsafe or unavailable log produced a usable empty cursor")
			}
		})
	}
	observer, _ := outboundObservationFixture(t, []byte("unsupported\n"))
	first := outboundObservationRead(t, observer, "")
	parts := strings.Split(first.CursorAfter, ".")
	if parts[1][0] == 'A' {
		parts[1] = "B" + parts[1][1:]
	} else {
		parts[1] = "A" + parts[1][1:]
	}
	if _, err := observer.Read(context.Background(), strings.Join(parts, ".")); err != ErrConflict {
		t.Fatal("forged cursor accepted")
	}
	lock, _, err := securefs.OpenNamedFileForRandomAccess(filepath.Join(observer.stateDir, "lock"), "test lock")
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := securefs.Lock(context.Background(), nil, lock, ErrUnavailable); err != nil {
		t.Fatal(err)
	}
	defer securefs.Unlock(lock)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	started := time.Now()
	if _, err := observer.Read(ctx, first.CursorAfter); err == nil || time.Since(started) > time.Second {
		t.Fatal("metadata lock ignored the bounded request context")
	}
}

func TestOutboundObservationPrivateHTTPKeepsExistingServiceBoundary(t *testing.T) {
	observer, _ := outboundObservationFixture(t, append(outboundTestLine("postfix/smtp", "2.0.0", "sent", "250 queued"), '\n'))
	token := strings.Repeat("b", 64)
	handler := &Handler{Adapter: &Adapter{}, Token: token, OutboundObserver: observer}
	server := httptest.NewUnstartedServer(handler)
	handler.Host = server.Listener.Addr().String()
	server.StartTLS()
	defer server.Close()
	client := &Client{base: server.URL, token: token, http: server.Client()}
	first, err := client.ReadOutboundObservations(context.Background(), "")
	if err != nil || len(first.Events) != 1 {
		t.Fatal("actual private TLS handler/client contract failed")
	}
	for _, mode := range []string{"missing-token", "origin", "cookie", "wrong-host", "query", "duplicate-cursor", "extra-path", "wrong-case", "missing-key"} {
		t.Run(mode, func(t *testing.T) {
			body := `{"cursor":""}`
			u := server.URL + "/v1/outbound/observations/read"
			if mode == "query" {
				u += "?path=/etc/passwd"
			}
			if mode == "duplicate-cursor" {
				body = `{"cursor":"","cursor":""}`
			}
			if mode == "extra-path" {
				body = `{"cursor":"","path":"/etc/passwd"}`
			}
			if mode == "wrong-case" {
				body = `{"Cursor":""}`
			}
			if mode == "missing-key" {
				body = `{}`
			}
			request, _ := http.NewRequest(http.MethodPost, u, strings.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Authorization", "Bearer "+token)
			if mode == "missing-token" {
				request.Header.Del("Authorization")
			}
			if mode == "origin" {
				request.Header.Set("Origin", "https://untrusted.invalid")
			}
			if mode == "cookie" {
				request.Header.Set("Cookie", "session=fixture")
			}
			if mode == "wrong-host" {
				request.Host = "untrusted.invalid"
			}
			response, err := server.Client().Do(request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if response.StatusCode != 400 && response.StatusCode != 401 {
				t.Fatal("untrusted caller or request-selected input reached native observation")
			}
		})
	}
	// A TLS-free request is rejected by the unchanged outer service guard.
	request := httptest.NewRequest(http.MethodPost, "http://"+handler.Host+"/v1/outbound/observations/read", strings.NewReader(`{"cursor":""}`))
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != 401 {
		t.Fatal("cleartext observer request accepted")
	}
}

func TestOutboundObservationClientRejectsUnprovenWireRecords(t *testing.T) {
	observer, _ := outboundObservationFixture(t, append(outboundTestLine("postfix/smtp", "2.0.0", "sent", "250 queued"), '\n'))
	batch := outboundObservationRead(t, observer, "")
	valid, _ := json.Marshal(batch)
	for _, mode := range []string{"duplicate", "unknown-field", "wrong-cursor", "null-events", "null-time", "reported-without-reply", "wrong-family"} {
		t.Run(mode, func(t *testing.T) {
			data := append([]byte(nil), valid...)
			var changed OutboundObservationBatch
			if err := json.Unmarshal(valid, &changed); err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "duplicate":
				data = bytes.Replace(data, []byte(`"schema":`), []byte(`"schema":"anas.mail-native-outbound-read/v1","schema":`), 1)
			case "unknown-field":
				data = append([]byte(`{"raw_reply":"private",`), data[1:]...)
			case "wrong-cursor":
				changed.CursorBefore = "wrong"
			case "null-events":
				changed.Events = nil
			case "null-time":
				changed.Events[0].NativeAt = nil
			case "reported-without-reply":
				changed.Events[0].Kind = "temporary-failure"
				changed.Events[0].Category = "rate-limit-reported"
				changed.Events[0].ClassificationSource = "upstream-reported"
				changed.Events[0].SMTPCode = nil
			case "wrong-family":
				code := 550
				changed.Events[0].SMTPCode = &code
			}
			if mode != "duplicate" && mode != "unknown-field" {
				data, _ = json.Marshal(changed)
			}
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(data)
			}))
			defer server.Close()
			client := &Client{base: server.URL, token: strings.Repeat("b", 64), http: server.Client()}
			if result, err := client.ReadOutboundObservations(context.Background(), ""); err == nil || result.CursorAfter != "" {
				t.Fatal("invalid private response supplied a usable observation cursor")
			}
		})
	}
}
