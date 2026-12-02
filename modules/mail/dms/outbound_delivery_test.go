// TEST_CASES: MAILMOD-T-114
package dms

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const deliveryTestLogin = "sub_11111111111111111111111111111111"
const deliveryTestQueue = "ABC123456"

func deliveryTestLine(program, message string) []byte {
	return []byte(time.Now().UTC().Format(time.RFC3339Nano) + " controlled " + program + "[42]: " + message + "\n")
}
func deliveryTestBirth(queue, login string) []byte {
	return deliveryTestLine("postfix/submission/smtpd", queue+": client=client.example.invalid[192.0.2.7], sasl_method=XOAUTH2, sasl_username="+login+"@mailboxes.anas.invalid")
}
func deliveryTestResult(queue, recipient, dsn, status, reply string) []byte {
	return deliveryTestLine("postfix/smtp", fmt.Sprintf("%s: to=<%s>, relay=peer.example.invalid[192.0.2.1]:25, delay=0.3, delays=0.21/0.03/0.05/0.01, dsn=%s, status=%s (%s)", queue, recipient, dsn, status, reply))
}
func deliveryTestFixture(t *testing.T, initial []byte) (*OutboundDeliveryObserver, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "mail.log")
	if err := os.WriteFile(path, initial, 0640); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0640); err != nil {
		t.Fatal(err)
	}
	observer, err := newOutboundDeliveryObserver(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = observer.Initialize(t.Context()); err != nil {
		t.Fatal(err)
	}
	return observer, path
}
func deliveryTestInput() OutboundDeliveryBindRequest {
	return OutboundDeliveryBindRequest{RequestID: strings.Repeat("a", 32), QueueID: deliveryTestQueue, SMTPLogin: deliveryTestLogin, Envelope: "sender@example.invalid", Recipients: []string{"one@example.invalid", "two@example.invalid"}}
}
func deliveryAppend(t *testing.T, path string, raw []byte) {
	t.Helper()
	f, e := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if e != nil {
		t.Fatal(e)
	}
	_, e = f.Write(raw)
	closeErr := f.Close()
	if e != nil || closeErr != nil {
		t.Fatal("append failed")
	}
}

func TestOutboundDeliveryRealFileLifecycleAndReplay(t *testing.T) {
	observer, path := deliveryTestFixture(t, nil)
	in := deliveryTestInput()
	deliveryAppend(t, path, deliveryTestBirth(in.QueueID, in.SMTPLogin))
	binding, err := observer.Bind(t.Context(), in)
	if err != nil || !ValidOutboundDeliveryBinding(binding, in) || binding.State != "bound" {
		t.Fatal("actual native birth did not bind", err)
	}
	again, err := observer.Bind(t.Context(), in)
	if err != nil || !reflect.DeepEqual(binding, again) {
		t.Fatal("same scan binding changed")
	}
	again.Recipients[0] = "mutated@example.invalid"
	again.NativeBornAt = nil
	repeated, err := observer.Bind(t.Context(), in)
	if err != nil || !reflect.DeepEqual(binding, repeated) {
		t.Fatal("caller mutated immutable binding")
	}
	deliveryAppend(t, path, deliveryTestLine("postfix/qmgr", in.QueueID+": from=<"+in.Envelope+">, size=400, nrcpt=2 (queue active)"))
	deliveryAppend(t, path, deliveryTestResult(in.QueueID, in.Recipients[0], "4.7.0", "deferred", "host peer[192.0.2.1] said: 451 4.7.0 Try later private-response-marker (in reply to end of DATA command)"))
	deliveryAppend(t, path, deliveryTestResult(in.QueueID, in.Recipients[1], "5.1.1", "bounced", "host peer[192.0.2.1] said: 550 5.1.1 No such user (in reply to RCPT TO command)"))
	deliveryAppend(t, path, deliveryTestResult(in.QueueID, in.Recipients[0], "2.0.0", "sent", "250 2.0.0 Accepted private-response-marker"))
	deliveryAppend(t, path, deliveryTestLine("postfix/bounce", in.QueueID+": sender non-delivery notification: BOUNCE123"))
	deliveryAppend(t, path, deliveryTestLine("postfix/qmgr", in.QueueID+": removed"))
	got, err := observer.Read(t.Context(), "")
	if err != nil || len(got.Events) != 7 || got.HasMore {
		t.Fatal("native lifecycle incomplete", err, len(got.Events))
	}
	wants := []string{"native-born", "queued", "temporary-failure", "permanent-failure", "upstream-accepted", "bounce-created", "removed"}
	for n, event := range got.Events {
		if event.Kind != wants[n] || event.OccurrenceID != binding.OccurrenceID || event.Sequence != int64(n+1) {
			t.Fatal("wrong lifecycle identity")
		}
	}
	raw, _ := json.Marshal(got)
	for _, forbidden := range []string{"private-response-marker", "No such user", in.SMTPLogin, in.QueueID, "192.0.2.1"} {
		if bytes.Contains(raw, []byte(forbidden)) {
			t.Fatal("private diagnostic escaped typed fact")
		}
	}
	replay, err := observer.Read(t.Context(), "")
	if err != nil || !reflect.DeepEqual(got.Events, replay.Events) || got.CursorAfter != replay.CursorAfter {
		t.Fatal("read replay invented events")
	}
	next, err := observer.Read(t.Context(), got.CursorAfter)
	if err != nil || len(next.Events) != 0 || next.Coverage != "continuous" {
		t.Fatal("cursor replay recounted results")
	}
}

func TestOutboundDeliveryNeverUsesLatestQueueOrOldLog(t *testing.T) {
	for _, mode := range []string{"historical", "unowned", "auth-mismatch", "already-queued", "reused", "restarted", "lost-tombstone"} {
		t.Run(mode, func(t *testing.T) {
			in := deliveryTestInput()
			var old []byte
			if mode == "historical" {
				old = deliveryTestBirth(in.QueueID, in.SMTPLogin)
			}
			o, path := deliveryTestFixture(t, old)
			if mode != "historical" {
				birth := deliveryTestBirth(in.QueueID, in.SMTPLogin)
				if mode == "unowned" {
					birth = deliveryTestLine("postfix/smtpd", in.QueueID+": client=foreign.example.invalid[192.0.2.8]")
				}
				if mode == "auth-mismatch" {
					birth = deliveryTestBirth(in.QueueID, "sub_22222222222222222222222222222222")
				}
				deliveryAppend(t, path, birth)
			}
			if mode == "already-queued" {
				deliveryAppend(t, path, deliveryTestLine("postfix/qmgr", in.QueueID+": from=<"+in.Envelope+">, size=400, nrcpt=2 (queue active)"))
			}
			if mode == "reused" {
				first, e := o.Bind(t.Context(), in)
				if e != nil || first.State != "bound" {
					t.Fatal("first bind")
				}
				deliveryAppend(t, path, deliveryTestBirth(in.QueueID, in.SMTPLogin))
				in.RequestID = strings.Repeat("b", 32)
			}
			if mode == "restarted" {
				var e error
				o, e = newOutboundDeliveryObserver(path)
				if e != nil || o.Initialize(t.Context()) != nil {
					t.Fatal("restart setup")
				}
			}
			if mode == "lost-tombstone" {
				var e error
				o, e = newOutboundDeliveryObserver(path)
				if e != nil || o.Initialize(t.Context()) != nil {
					t.Fatal("restart setup")
				}
				deliveryAppend(t, path, deliveryTestResult(in.QueueID, in.Recipients[0], "2.0.0", "sent", "250 accepted"))
			}
			b, e := o.Bind(t.Context(), in)
			if e != nil || b.State != "unknown" || b.OccurrenceID != "" || b.NativeBornAt != nil {
				t.Fatal("uncertain identity became native fact", e)
			}
		})
	}
}

func TestOutboundDeliveryGapAndAliasSafety(t *testing.T) {
	for _, mode := range []string{"rewrite", "replace", "truncate", "symlink", "missing", "unsupported", "partial", "wrong-count", "result-before-queue", "header-only", "expanded"} {
		t.Run(mode, func(t *testing.T) {
			in := deliveryTestInput()
			o, path := deliveryTestFixture(t, nil)
			deliveryAppend(t, path, deliveryTestBirth(in.QueueID, in.SMTPLogin))
			b, e := o.Bind(t.Context(), in)
			if e != nil || b.State != "bound" {
				t.Fatal("bind")
			}
			initial, _ := o.Read(t.Context(), "")
			switch mode {
			case "rewrite":
				data, _ := os.ReadFile(path)
				data = bytes.Replace(data, []byte("client.example"), []byte("forged.example"), 1)
				if e = os.WriteFile(path, data, 0640); e != nil {
					t.Fatal(e)
				}
			case "replace":
				if e = os.Rename(path, path+".old"); e != nil {
					t.Fatal(e)
				}
				if e = os.WriteFile(path, nil, 0640); e != nil {
					t.Fatal(e)
				}
			case "truncate":
				if e = os.Truncate(path, 0); e != nil {
					t.Fatal(e)
				}
			case "symlink":
				if e = os.Rename(path, path+".old"); e != nil {
					t.Fatal(e)
				}
				if e = os.Symlink(path+".old", path); e != nil {
					t.Fatal(e)
				}
			case "missing":
				if e = os.Remove(path); e != nil {
					t.Fatal(e)
				}
			case "unsupported":
				deliveryAppend(t, path, []byte("untrusted unframed payload\n"))
			case "partial":
				deliveryAppend(t, path, []byte("partial record"))
			case "wrong-count":
				deliveryAppend(t, path, deliveryTestLine("postfix/qmgr", in.QueueID+": from=<"+in.Envelope+">, size=400, nrcpt=3 (queue active)"))
			case "result-before-queue":
				deliveryAppend(t, path, deliveryTestResult(in.QueueID, in.Recipients[0], "2.0.0", "sent", "250 accepted"))
			case "header-only":
				deliveryAppend(t, path, deliveryTestLine("postfix/cleanup", in.QueueID+": message-id=<pretend-delivered@example.invalid>"))
			case "expanded":
				deliveryAppend(t, path, deliveryTestLine("postfix/qmgr", in.QueueID+": from=<"+in.Envelope+">, size=400, nrcpt=2 (queue active)"))
				line := deliveryTestResult(in.QueueID, "expanded@example.invalid", "2.0.0", "sent", "250 accepted")
				line = bytes.Replace(line, []byte(">, relay="), []byte(">, orig_to=<one@example.invalid>, relay="), 1)
				deliveryAppend(t, path, line)
			}
			got, err := o.Read(t.Context(), initial.CursorAfter)
			switch mode {
			case "rewrite", "symlink", "missing", "unsupported":
				if err == nil {
					t.Fatal("unsafe gap returned success")
				}
			case "replace", "truncate":
				if err != nil || got.SourceID == b.SourceID || got.Coverage != "gap" || len(got.Events) != 0 {
					t.Fatal("new log resumed old occurrence")
				}
			case "partial":
				if err != nil || len(got.Events) != 0 || !got.HasMore {
					t.Fatal("partial record treated as complete")
				}
			case "wrong-count", "result-before-queue":
				if err != nil || len(got.Events) != 1 || got.Events[0].Kind != "uncertain" || got.Events[0].Recipient != "" || got.Events[0].SMTPCode != nil {
					t.Fatal("lifecycle ambiguity promoted")
				}
			case "header-only":
				if err != nil || len(got.Events) != 0 {
					t.Fatal("header created evidence")
				}
			case "expanded":
				if err != nil || len(got.Events) != 2 || got.Events[1].OriginalRecipient != in.Recipients[0] || got.Events[1].Recipient == got.Events[1].OriginalRecipient {
					t.Fatal("alias expansion lost provenance")
				}
			}
		})
	}
}

func TestOutboundDeliveryBoundedJournalAndRequestVectors(t *testing.T) {
	o, path := deliveryTestFixture(t, nil)
	in := deliveryTestInput()
	deliveryAppend(t, path, deliveryTestBirth(in.QueueID, in.SMTPLogin))
	b, e := o.Bind(t.Context(), in)
	if e != nil || b.State != "bound" {
		t.Fatal("bind")
	}
	altered := in
	altered.Recipients = []string{"foreign@example.invalid"}
	if _, e = o.Bind(t.Context(), altered); e == nil {
		t.Fatal("scan tuple changed")
	}
	for n := 0; n < deliveryJournalLimit+5; n++ {
		o.append(OutboundDeliveryEvent{OccurrenceID: b.OccurrenceID, NativeAt: time.Now().UTC(), Kind: "uncertain", Category: "native-lifecycle-conflict", Classification: "native-lifecycle"})
	}
	read, e := o.Read(t.Context(), deliveryCursor(o.source, 0))
	if e != nil || len(read.Events) != OutboundDeliveryMaximumEvents || !read.HasMore || read.Reason != "native-event-gap" {
		t.Fatal("bounded journal gap hidden")
	}
	for _, bad := range []string{"delivery1:" + o.source + ":01", "delivery1:" + o.source + ":-1", "delivery1:" + o.source + ":9007199254740991", "raw-private-cursor"} {
		if _, e = o.Read(t.Context(), bad); e == nil {
			t.Fatal("noncanonical cursor accepted")
		}
	}
	for _, change := range []func(*OutboundDeliveryBindRequest){func(v *OutboundDeliveryBindRequest) { v.Recipients = nil }, func(v *OutboundDeliveryBindRequest) { v.Recipients = make([]string, 1001) }, func(v *OutboundDeliveryBindRequest) { v.Recipients = []string{"Injected <one@example.invalid>"} }, func(v *OutboundDeliveryBindRequest) { v.QueueID = "NOQUEUE" }, func(v *OutboundDeliveryBindRequest) { v.SMTPLogin = "mailbox_not_credential" }} {
		v := in
		change(&v)
		if ValidOutboundDeliveryBindRequest(v) {
			t.Fatal("invalid request accepted")
		}
	}
}

func TestOutboundDeliveryPrivateTLSContract(t *testing.T) {
	o, path := deliveryTestFixture(t, nil)
	in := deliveryTestInput()
	deliveryAppend(t, path, deliveryTestBirth(in.QueueID, in.SMTPLogin))
	key := strings.Repeat("a", 64)
	h := Handler{Adapter: &Adapter{}, Token: key, DeliveryObserver: o}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h.ServeHTTP(w, r) }))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	h.Host = u.Host
	client := &Client{base: server.URL, token: key, http: server.Client()}
	b, e := client.BindOutboundDelivery(t.Context(), in)
	if e != nil || b.State != "bound" {
		t.Fatal("verified controlled TLS failed", e)
	}
	read, e := client.ReadOutboundDelivery(t.Context(), "")
	if e != nil || len(read.Events) != 1 {
		t.Fatal("private read failed")
	}
	raw, _ := json.Marshal(in)
	for _, mode := range []string{"cookie", "origin", "wrong-token", "no-tls", "query", "duplicate-auth"} {
		t.Run(mode, func(t *testing.T) {
			r := httptest.NewRequest("POST", server.URL+"/v1/outbound/delivery/bind", bytes.NewReader(raw))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Authorization", "Bearer "+key)
			r.TLS = &tls.ConnectionState{}
			switch mode {
			case "cookie":
				r.Header.Set("Cookie", "private=synthetic")
			case "origin":
				r.Header.Set("Origin", server.URL)
			case "wrong-token":
				r.Header.Set("Authorization", "Bearer wrong")
			case "no-tls":
				r.TLS = nil
			case "query":
				r.URL.RawQuery = "path=elsewhere"
			case "duplicate-auth":
				r.Header.Add("Authorization", "Bearer "+key)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != 401 {
				t.Fatal("unauthorized native read", w.Code)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e = client.ReadOutboundDelivery(ctx, ""); e == nil {
		t.Fatal("cancelled read succeeded")
	}
}

func TestOutboundDeliveryDuplicateEnvelopeRetainsOnlyMessageAcceptance(t *testing.T) {
	o, path := deliveryTestFixture(t, nil)
	in := deliveryTestInput()
	in.Recipients = []string{"same@example.invalid", "same@example.invalid"}
	deliveryAppend(t, path, deliveryTestBirth(in.QueueID, in.SMTPLogin))
	binding, e := o.Bind(t.Context(), in)
	if e != nil || binding.State != "bound" || len(binding.Recipients) != 2 {
		t.Fatal("original duplicate vector lost")
	}
	deliveryAppend(t, path, deliveryTestLine("postfix/qmgr", in.QueueID+": from=<"+in.Envelope+">, size=400, nrcpt=1 (queue active)"))
	b, e := o.Read(t.Context(), "")
	if e != nil || len(b.Events) != 2 || b.Events[1].Kind != "queued" || b.Events[1].RecipientCount != 1 || b.Events[1].Recipient != "" {
		t.Fatal("message acceptance was expanded into recipient outcomes")
	}
}
