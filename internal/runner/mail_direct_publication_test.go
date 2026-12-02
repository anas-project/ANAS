// TEST_CASES: MAILMOD-T-020, MAILMOD-T-119
package runner

import (
	"github.com/anas-project/ANAS/internal/application"
	"strings"
	"testing"
	"time"
)

func directPublicationFixture(t *testing.T) publicationFixture {
	t.Helper()
	f := newPublicationFixture(t)
	f.actual.public.Sources = nil
	f.actual.public.NativeDirect = &application.MailVerificationNativeDirect{Generation: "11111111-1111-4111-8111-111111111111", SMTPHost: "mx.example.net"}
	capture := f.a.Observe(t.Context(), f.scope, bindingRequest(f.scope, "capture", ""))
	if capture.State != "complete" {
		t.Fatal("original direct A capture")
	}
	f.request.Mode = "nas-direct"
	f.request.SourceID = ""
	f.request.Generation = ""
	f.request.Receipt = capture.Receipt
	return f
}
func TestMailDirectPublicationRequiresActualDeploymentAndNoCloudSource(t *testing.T) {
	for _, mode := range []string{"complete", "missing-declaration", "cloud-source", "invented-source", "unknown-mode", "missing-receipt"} {
		t.Run(mode, func(t *testing.T) {
			f := directPublicationFixture(t)
			switch mode {
			case "missing-declaration":
				f.actual.public.NativeDirect = nil
			case "cloud-source":
				f.actual.public.Sources = []application.MailVerificationSource{{ID: "11111111-1111-4111-8111-111111111111", Generation: "22222222-2222-4222-8222-222222222222"}}
			case "invented-source":
				f.request.SourceID = "11111111-1111-4111-8111-111111111111"
			case "unknown-mode":
				f.request.Mode = "direct"
			case "missing-receipt":
				f.request.Receipt = "mvr-" + strings.Repeat("f", 64)
			}
			if mode == "missing-declaration" || mode == "cloud-source" {
				capture := f.a.Observe(t.Context(), f.scope, bindingRequest(f.scope, "capture", ""))
				if capture.State != "complete" {
					t.Fatal("controlled actual recapture")
				}
				f.request.Receipt = capture.Receipt
			}
			got := f.service.Observe(t.Context(), f.scope, f.request)
			if (got.State == "complete") != (mode == "complete") {
				t.Fatal("direct actual declaration gate", mode, got.State, got.Reason)
			}
		})
	}
}
func TestMailDirectPublicationRetainsOriginalTTLAndNoRevival(t *testing.T) {
	f := directPublicationFixture(t)
	bound := f.bind(t)
	bound.Verification.Binding.NativeDirect.SMTPHost = "mutated.example.net"
	if f.actual.public.NativeDirect.SMTPHost != "mx.example.net" {
		t.Fatal("caller mutated cached native declaration")
	}
	if !bound.ExpiresAt.Equal(bound.CheckedAt.Add(time.Minute)) {
		t.Fatal("direct TTL changed")
	}
	*f.now = f.now.Add(20 * time.Minute)
	if got := f.observe(t, bound.Handle); got.State != "complete" || got.Verification != nil {
		t.Fatal("direct current observation renewed original receipt")
	}
	original := f.actual.public.NativeDirect
	f.actual.public.NativeDirect = nil
	if got := f.observe(t, bound.Handle); got.State == "complete" {
		t.Fatal("removed deployment declaration stayed live")
	}
	f.actual.public.NativeDirect = original
	if got := f.observe(t, bound.Handle); got.State == "complete" {
		t.Fatal("terminal direct handle revived")
	}
}
