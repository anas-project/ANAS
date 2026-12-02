// TEST_CASES: MAILMOD-T-102
package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/store"
)

func TestIngressRateLimitRefreshPreservesObservedLocalStatus(t *testing.T) {
	for _, err := range []error{context.DeadlineExceeded, errors.New("temporary database failure")} {
		checked := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
		last := checked.Add(-time.Minute)
		initial := store.IngressStatus{LastPoll: &last, Backlog: 7, TaskErrors: 2, ErrorCounts: map[string]int64{"source-copy-expired": 2}}
		report := ingressReport{LocalCheck: "unavailable", CheckedAt: checked}
		setIngressLocalObservation(&report, initial, nil)
		original := report.Local
		report.CloudCheck = "rate-limited"
		setIngressLocalObservation(&report, store.IngressStatus{}, err)
		if report.Local != original || report.LocalCheck != "observed" || report.Local.Backlog != 7 || report.Local.TaskErrors != 2 || report.Local.RetryAfter != nil || !report.CheckedAt.Equal(checked) {
			t.Fatal("failed deadline refresh erased or invented a local observation")
		}
		unknown := ingressReport{LocalCheck: "unavailable", CloudCheck: "rate-limited", CheckedAt: checked}
		setIngressLocalObservation(&unknown, store.IngressStatus{}, err)
		if unknown.Local != nil || unknown.LocalCheck != "unavailable" {
			t.Fatal("failed first observation invented local state")
		}
		until := checked.Add(2 * time.Minute)
		fresh := initial
		fresh.RetryAfter = &until
		fresh.NextPoll = &until
		setIngressLocalObservation(&report, fresh, nil)
		if report.Local.RetryAfter == nil || !report.Local.RetryAfter.Equal(until) || report.Local.Backlog != 7 {
			t.Fatal("committed deadline was not refreshed")
		}
	}
}
