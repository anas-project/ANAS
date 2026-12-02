// TEST_CASES: MAILMOD-T-119 (source activation integration pending)
package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
)

func publicationHostFixture(action string) (application.MailPublicationBindingRequest, application.MailPublicationBindingResult) {
	v := ledgerHostResult()
	source := application.MailVerificationSource{ID: "11111111-1111-1111-1111-111111111111", Generation: "22222222-2222-2222-2222-222222222222", Provider: "worker-r2", Mode: "active", Origin: "https://source.example.test", Domains: []string{"example.test"}, CapacityBytes: 1024, DeliveredDays: 7}
	v.Binding.Sources = []application.MailVerificationSource{source}
	v.Binding.IngressCapacityBytes = 1024
	r := application.MailPublicationBindingRequest{Action: action, OperationID: "verify-" + strings.Repeat("a", 32), SourceID: source.ID, Generation: source.Generation}
	e := v.CheckedAt.Add(60 * time.Second)
	result := application.MailPublicationBindingResult{Schema: "anas.mail-publication-binding/v1", State: "complete", Reason: "bound", CheckedAt: v.CheckedAt, ExpiresAt: &e, Handle: "mpb-" + strings.Repeat("c", 64), Binding: v.Binding}
	if action == "bind" {
		r.Actor = fixtureAnchor
		r.Receipt = v.Receipt
		result.Verification = &v
	} else {
		r.Handle = result.Handle
	}
	return r, result
}

func TestSetupPublicationHostUsesPinnedTransportOnceAndValidatesProof(t *testing.T) {
	for _, mode := range []string{"observe", "bind", "unknown", "denied", "redirect", "oversize", "duplicate", "case-alias", "stale", "wrong-handle", "foreign-source", "receipt-on-observe", "invalid-public-binding"} {
		t.Run(mode, func(t *testing.T) {
			action := "observe"
			if mode == "bind" {
				action = "bind"
			}
			input, result := publicationHostFixture(action)
			status := 200
			switch mode {
			case "unknown":
				result.State = "unknown"
				result.Reason = "runtime_not_observed"
				result.Handle = ""
				result.Binding = nil
				result.ExpiresAt = nil
			case "denied":
				status = 403
			case "redirect":
				status = 302
			case "stale":
				result.CheckedAt = result.CheckedAt.Add(-6 * time.Second)
			case "wrong-handle":
				result.Handle = "mpb-" + strings.Repeat("d", 64)
			case "foreign-source":
				result.Binding.Sources[0].Generation = "44444444-4444-4444-4444-444444444444"
			case "receipt-on-observe":
				v := ledgerHostResult()
				result.Verification = &v
			case "invalid-public-binding":
				result.Binding.Limits.CapacityBytes = 0
			}
			raw, _ := json.Marshal(result)
			switch mode {
			case "oversize":
				raw = []byte(strings.Repeat(" ", 65537))
			case "duplicate":
				raw = []byte(strings.Replace(string(raw), `"state":`, `"state":"complete","state":`, 1))
			case "case-alias":
				raw = []byte(strings.Replace(string(raw), `"schema":`, `"SCHEMA":`, 1))
			}
			file := filepath.Join(t.TempDir(), "token")
			if err := os.WriteFile(file, []byte("synthetic-service-token"), 0600); err != nil {
				t.Fatal(err)
			}
			calls := 0
			c := &hostWorkerInstaller{origin: "https://core.example.test", workspace: "main", tokenFile: file, client: &http.Client{Transport: verificationRoundTripper(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.Method != "POST" || req.URL.String() != "https://core.example.test/api/v1/service/workspaces/main/applications/mail/mail-publication-binding" || req.Header.Get("Authorization") != "Bearer synthetic-service-token" {
					t.Fatal("transport or credential scope changed")
				}
				if deadline, ok := req.Context().Deadline(); !ok || time.Until(deadline) > 25*time.Second {
					t.Fatal("host deadline absent")
				}
				return &http.Response{StatusCode: status, Header: http.Header{"Location": []string{"https://other.invalid"}}, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
			})}}
			got, err := c.ObserveMailPublicationBinding(t.Context(), input)
			want := mode == "observe" || mode == "bind" || mode == "unknown"
			if calls != 1 || (err == nil) != want {
				t.Fatalf("mode=%s calls=%d success=%t expected=%t", mode, calls, err == nil, want)
			}
			if !want && (got.Handle != "" || got.Binding != nil) {
				t.Fatal("failed response exposed usable proof")
			}
		})
	}
}
