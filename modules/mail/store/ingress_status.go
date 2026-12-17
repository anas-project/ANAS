package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type IngressStatus struct {
	LastPoll            *time.Time       `json:"last_poll"`
	PollError           string           `json:"poll_error"`
	LastAttempt         *time.Time       `json:"last_attempt"`
	NextPoll            *time.Time       `json:"next_poll"`
	RetryAfter          *time.Time       `json:"retry_after"`
	FailureCount        int              `json:"failure_count"`
	LastIntervalSeconds *float64         `json:"last_interval_seconds"`
	Backlog             int64            `json:"backlog"`
	Complete            int64            `json:"complete"`
	TaskErrors          int64            `json:"task_errors"`
	ErrorCounts         map[string]int64 `json:"error_counts"`
	NextAttempt         *time.Time       `json:"next_attempt"`
	PendingNotices      int64            `json:"pending_notices"`
	ExpiredNotices      int64            `json:"expired_notices"`
	NoticeErrorCounts   map[string]int64 `json:"notice_error_counts"`
	RouteRevision       int64            `json:"route_revision"`
	RouteObservedAt     *time.Time       `json:"route_observed_at"`
	RouteError          string           `json:"route_error"`
}

// IngressSummary excludes raw metadata, message/owner identities, opaque
// cursors and credentials. Missing observations remain explicitly unknown.
func (s Store) IngressSummary(ctx context.Context, source, generation string) (IngressStatus, error) {
	out := IngressStatus{ErrorCounts: map[string]int64{}, NoticeErrorCounts: map[string]int64{}}
	if !anchorPattern.MatchString(source) || !anchorPattern.MatchString(generation) {
		return out, ErrIngressChanged
	}
	tx, e := s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	var actual string
	e = tx.QueryRowContext(ctx, `SELECT generation,last_success,last_error,last_attempt,
 CASE WHEN GREATEST(next_poll,retry_after)>clock_timestamp() THEN GREATEST(next_poll,retry_after) ELSE NULL END,
 retry_after,failure_count,last_interval_seconds
 FROM mail.ingress_poll WHERE source_id=$1`, source).Scan(&actual, &out.LastPoll, &out.PollError, &out.LastAttempt, &out.NextPoll, &out.RetryAfter, &out.FailureCount, &out.LastIntervalSeconds)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return out, e
	}
	if e == nil && actual != generation {
		return out, ErrIngressChanged
	}
	out.PollError = ingressStatusError(out.PollError)
	e = tx.QueryRowContext(ctx, `SELECT generation,revision,observed_at FROM mail.ingress_route_state WHERE source_id=$1`, source).Scan(&actual, &out.RouteRevision, &out.RouteObservedAt)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return out, e
	}
	if e == nil && actual != generation {
		return out, ErrIngressChanged
	}
	e = tx.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE phase<>'complete'),count(*) FILTER(WHERE phase='complete'),count(*) FILTER(WHERE phase<>'complete' AND last_error<>''),min(next_attempt) FILTER(WHERE phase<>'complete') FROM mail.ingress_message WHERE source_id=$1 AND generation=$2`, source, generation).Scan(&out.Backlog, &out.Complete, &out.TaskErrors, &out.NextAttempt)
	if e != nil {
		return out, e
	}
	rows, e := tx.QueryContext(ctx, `SELECT last_error,count(*) FROM mail.ingress_message
 WHERE source_id=$1 AND generation=$2 AND phase<>'complete' AND last_error<>'' GROUP BY last_error`, source, generation)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var code string
		var count int64
		if e = rows.Scan(&code, &count); e != nil {
			rows.Close()
			return out, e
		}
		out.ErrorCounts[ingressStatusError(code)] += count
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	e = tx.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE state='pending'),count(*) FILTER(WHERE state='expired') FROM mail.ingress_notice WHERE source_id=$1 AND generation=$2`, source, generation).Scan(&out.PendingNotices, &out.ExpiredNotices)
	if e != nil {
		return out, e
	}
	// Keep notices separate from native delivery tasks. A404 hint remains a
	// classified missing-source observation; an expired hint is not delivery.
	rows, e = tx.QueryContext(ctx, `SELECT last_error,count(*) FROM mail.ingress_notice
 WHERE source_id=$1 AND generation=$2 AND state<>'accepted' AND last_error<>'' GROUP BY last_error`, source, generation)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var code string
		var count int64
		if e = rows.Scan(&code, &count); e != nil {
			rows.Close()
			return out, e
		}
		out.NoticeErrorCounts[ingressStatusError(code)] += count
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	e = tx.QueryRowContext(ctx, `SELECT o.last_error FROM mail.ingress_route_operation o JOIN mail.ingress_route_state s ON s.source_id=o.source_id
 WHERE o.source_id=$1 AND o.generation=$2 AND (o.state IN ('prepared','issued') OR o.state='confirmed' AND o.expected_revision=s.revision-1)
 ORDER BY (o.state IN ('prepared','issued')) DESC,o.created_at DESC LIMIT 1`, source, generation).Scan(&out.RouteError)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return out, e
	}
	out.RouteError = ingressRouteStatusError(out.RouteError)
	return out, tx.Commit()
}

// Only route operations use the fixed Cloudflare codes. Poll, notice and
// delivery observations have a separate, schema-constrained vocabulary.
func ingressRouteStatusError(code string) string {
	switch code {
	case "cloudflare-not-configured", "cloudflare-authentication", "cloudflare-rate-limited",
		"cloudflare-outcome-unknown", "cloudflare-rule-missing", "cloudflare-rule-conflict",
		"cloudflare-destination-pending", "cloudflare-batch-pending",
		"cloudflare-request-rejected", "cloudflare-unavailable":
		return code
	default:
		return ingressStatusError(code)
	}
}

// Status never echoes a stored remote error or arbitrary database text.
func ingressStatusError(code string) string {
	switch code {
	case "", "source-authentication", "source-rate-limited", "source-missing", "source-copy-expired",
		"source-content-changed", "source-identity-changed", "source-binding-unconfirmed", "source-generation-changed",
		"source-unavailable", "local-staging-unavailable", "local-cleanup-unconfirmed", "ledger-unavailable",
		"native-unconfirmed", "native-prepared", "native-submitting", "native-queued", "native-unknown",
		"native-retryable", "native-rejected", "native-cleanup-unconfirmed",
		"source-read-failed", "source-state-unrecognized", "source-write-unconfirmed", "source-readback-failed", "source-readback-unconfirmed":
		return code
	default:
		return "unknown-error"
	}
}
