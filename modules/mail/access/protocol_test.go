// TEST_CASES: MAILACCESS-T-011
package access

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestSignatureBindsExactBytesTargetTimeAndAttempt(t *testing.T) {
	pub, private, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Now()
	const attempt = "11111111-1111-4111-8111-111111111111"
	const target = "https://books.example.test/api/mail/webhook"
	raw := []byte(`{"event":"mail"}`)
	h := http.Header{}
	if Sign(h, target, attempt, now, private, raw) != nil {
		t.Fatal("sign")
	}
	if got, e := Verify(h, target, now, pub, raw); e != nil || got != attempt {
		t.Fatal("verify", e)
	}
	for _, c := range []struct {
		target string
		when   time.Time
		raw    []byte
	}{{target + "/else", now, raw}, {target, now.Add(6 * time.Minute), raw}, {target, now.Add(-2 * time.Minute), raw}, {target, now, []byte(`{"event":"other"}`)}} {
		if _, e := Verify(h, c.target, c.when, pub, c.raw); e == nil {
			t.Fatal("forged signature accepted")
		}
	}
	h.Add("X-ANAS-Mail-Time", h.Get("X-ANAS-Mail-Time"))
	if _, e := Verify(h, target, now, pub, raw); e == nil {
		t.Fatal("duplicate header accepted")
	}
}
func TestConfirmedDefaultsAndStrictJSON(t *testing.T) {
	l := DefaultLimits()
	if l.Validate() != nil || l.PageSize != 50 || l.MaxPageSize != 200 || l.BodyPushBytes != 1<<20 || l.SnapshotBytes != 1<<30 || l.SnapshotSeconds != 604800 || l.RetryDelay(1) != 30*time.Second || l.RetryDelay(100) != time.Hour || l.RevocationSeconds != 30 {
		t.Fatal("defaults")
	}
	var b Body
	for _, raw := range []string{`{"text":"a","text":"b","html":""}`, `{"text":"a","html":"","extra":true}`, `{"text":"a","html":""} {}`} {
		if Decode([]byte(raw), &b) == nil {
			t.Fatal("ambiguous JSON accepted")
		}
	}
}
func TestFullMIMEBodyAndAttachmentNeverTruncated(t *testing.T) {
	text := strings.Repeat("中文 body\n", 180000)
	attachment := strings.Repeat("binary", 4<<20)
	// The attachment exceeds the old proposed 20 MiB cap. This exercises
	// streaming readers/writers with exact digests and no fixture service.
	raw := "MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=x\r\n\r\n--x\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + text + "\r\n--x\r\nContent-Type: application/octet-stream\r\nContent-Disposition: attachment; filename=a.bin\r\n\r\n" + attachment + "\r\n--x--\r\n"
	v, e := InspectMIME(strings.NewReader(raw), 1<<20)
	if e != nil || v.BodyComplete || v.Body != nil || len(v.Attachments) != 1 || v.Attachments[0].Size != int64(len(attachment)) {
		t.Fatal("inspection truncated or failed", e)
	}
	var out bytes.Buffer
	if e = WriteMIMEPart(strings.NewReader(raw), v.Attachments[0].ID, &out); e != nil || out.String() != attachment {
		t.Fatal("attachment changed", e)
	}
	out.Reset()
	if e = WriteMIMEBody(func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(raw)), nil }, &out); e != nil {
		t.Fatal(e)
	}
	var b Body
	if json.Unmarshal(out.Bytes(), &b) != nil || b.Text != text {
		t.Fatal("large body changed")
	}
}
