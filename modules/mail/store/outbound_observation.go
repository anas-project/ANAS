package store

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// Root appends this migration after ingress observation31. Keeping its embed
// here avoids editing the shared migration registry while candidates coexist.
//
//go:embed outbound_observation.sql
var outboundObservationSchema string

const (
	OutboundObservationSchema         = "anas.mail-native-outbound-read/v1"
	OutboundObservationMaximumEvents  = 200
	OutboundObservationMaximumRecords = 100000
	OutboundObservationRetention      = 7 * 24 * time.Hour
	OutboundObservationLeaseDuration  = 2 * time.Minute
	OutboundObservationFreshFor       = 3 * time.Minute
)

var (
	ErrOutboundObservationInvalid     = errors.New("outbound observation input invalid")
	ErrOutboundObservationBusy        = errors.New("outbound observation collector busy")
	ErrOutboundObservationChanged     = errors.New("outbound observation claim changed")
	ErrOutboundObservationConflict    = errors.New("outbound observation record conflict")
	ErrOutboundObservationUnavailable = errors.New("outbound observation unavailable")
	outboundEnhancedStatus            = regexp.MustCompile(`^[245]\.[0-9]{1,3}\.[0-9]{1,3}$`)
)

// These persistence DTOs intentionally do not import dms: dms already imports
// store. The service converts the authenticated private response explicitly.
// No address, queue ID, message content, peer text or credential is accepted.
type OutboundObservationEvent struct {
	Offset               int64      `json:"offset"`
	NativeAt             *time.Time `json:"native_at"`
	Kind                 string     `json:"kind"`
	Category             string     `json:"category"`
	SMTPCode             *int       `json:"smtp_code"`
	EnhancedStatus       *string    `json:"enhanced_status"`
	ClassificationSource string     `json:"classification_source"`
}
type OutboundObservationBatch struct {
	Schema                    string
	SourceID, SegmentID       string
	SourceStartedAt           time.Time
	CursorBefore, CursorAfter string
	ReadStartedAt, CheckedAt  time.Time
	Coverage, GapReason       string
	HasMore                   bool
	Events                    []OutboundObservationEvent
}

type OutboundObservationClaim struct {
	Token                       string
	Version                     int64
	Cursor, SourceID, SegmentID string
	SourceStartedAt             *time.Time
	LastAttempt, LeaseUntil     time.Time
}

type outboundObservationState struct {
	source, segment, startedKey, cursor  string
	sourceStarted                        *time.Time
	version                              int64
	lease                                string
	leaseUntil, lastAttempt, lastSuccess *time.Time
	lastError                            string
	readStarted, checkedAt, through      *time.Time
	hasMore                              bool
	gap                                  string
	retentionLimited                     bool
	now                                  time.Time
}

const outboundObservationStateSelect = `SELECT COALESCE(source_id::text,''),COALESCE(segment_id::text,''),
 source_started_at,source_started_key,cursor,version,COALESCE(lease_token::text,''),lease_until,
 last_attempt,last_success,last_error,last_read_started_at,last_checked_at,caught_up_through,
 has_more,gap_reason,retention_limited,clock_timestamp()
 FROM mail.outbound_observer_state WHERE singleton`

type outboundObservationScanner interface{ Scan(...any) error }

func scanOutboundObservationState(row outboundObservationScanner) (outboundObservationState, error) {
	var v outboundObservationState
	err := row.Scan(&v.source, &v.segment, &v.sourceStarted, &v.startedKey, &v.cursor, &v.version, &v.lease,
		&v.leaseUntil, &v.lastAttempt, &v.lastSuccess, &v.lastError, &v.readStarted, &v.checkedAt, &v.through,
		&v.hasMore, &v.gap, &v.retentionLimited, &v.now)
	if errors.Is(err, sql.ErrNoRows) {
		return v, ErrOutboundObservationChanged
	}
	return v, err
}
func outboundObservationUUID(v string) bool {
	return anchorPattern.MatchString(v) && v != "00000000-0000-0000-0000-000000000000"
}
func outboundCursorValid(v string) bool {
	return len(v) <= 2048 && utf8.ValidString(v) && !strings.ContainsRune(v, 0)
}
func outboundObservationTimeValid(t time.Time, now time.Time) bool {
	return !t.IsZero() && t.Year() >= 1970 && t.Year() <= 9999 && !t.After(now.Add(5*time.Minute))
}
func outboundNativeGap(reason string) bool {
	switch reason {
	case "observer-started", "observer-restarted", "observer-source-changed", "native-log-replaced",
		"native-log-truncated", "native-log-rewritten", "cursor-segment-unavailable", "native-layout-unsupported", "multiple-gaps":
		return true
	}
	return false
}
func outboundGapMerge(previous, next string) string {
	if previous == "" {
		return next
	}
	if next == "" || previous == next {
		return previous
	}
	return "multiple-gaps"
}
func outboundFailureCode(code string) string {
	switch code {
	case "native-read-unavailable", "native-response-invalid", "observation-conflict", "observation-store-unavailable":
		return code
	}
	return "unknown-error"
}
func outboundKindCategoryValid(kind, category string) bool {
	switch kind {
	case "upstream-accepted":
		return category == "upstream-accepted"
	case "temporary-failure":
		return category == "temporary-rejection" || category == "connection-failed" || category == "rate-limit-reported" || category == "account-quota-exhausted-reported"
	case "permanent-failure":
		return category == "permanent-rejection" || category == "rate-limit-reported" || category == "account-quota-exhausted-reported"
	case "unknown-outcome":
		return category == "native-result-inconsistent"
	}
	return false
}
func (e OutboundObservationEvent) valid(now, checked time.Time) bool {
	if !outboundKindCategoryValid(e.Kind, e.Category) {
		return false
	}
	if e.Offset < 0 || e.NativeAt == nil || !outboundObservationTimeValid(*e.NativeAt, now) || e.NativeAt.After(checked.Add(5*time.Minute)) {
		return false
	}
	if e.Kind == "unknown-outcome" {
		return e.Category == "native-result-inconsistent" && e.ClassificationSource == "unknown" && e.SMTPCode == nil && e.EnhancedStatus == nil
	}
	family := 0
	switch e.Kind {
	case "upstream-accepted":
		family = 2
	case "temporary-failure":
		family = 4
	case "permanent-failure":
		family = 5
	default:
		return false
	}
	if e.EnhancedStatus == nil || !outboundEnhancedStatus.MatchString(*e.EnhancedStatus) || int((*e.EnhancedStatus)[0]-'0') != family {
		return false
	}
	if e.SMTPCode != nil && (*e.SMTPCode < 200 || *e.SMTPCode > 599 || *e.SMTPCode/100 != family) {
		return false
	}
	switch e.Category {
	case "upstream-accepted":
		return family == 2 && e.ClassificationSource == "native-result"
	case "temporary-rejection":
		return family == 4 && e.ClassificationSource == "native-result"
	case "permanent-rejection":
		return family == 5 && e.ClassificationSource == "native-result"
	case "connection-failed":
		return family == 4 && e.SMTPCode == nil && e.ClassificationSource == "native-result"
	case "rate-limit-reported", "account-quota-exhausted-reported":
		return family != 2 && e.SMTPCode != nil && e.ClassificationSource == "upstream-reported"
	}
	return false
}
func (b OutboundObservationBatch) valid(now time.Time) bool {
	if b.Schema != OutboundObservationSchema || !outboundObservationUUID(b.SourceID) || !outboundObservationUUID(b.SegmentID) ||
		!outboundCursorValid(b.CursorBefore) || !outboundCursorValid(b.CursorAfter) || b.CursorAfter == "" ||
		!outboundObservationTimeValid(b.SourceStartedAt, now) || !outboundObservationTimeValid(b.ReadStartedAt, now) ||
		!outboundObservationTimeValid(b.CheckedAt, now) || b.SourceStartedAt.After(b.ReadStartedAt) || b.ReadStartedAt.After(b.CheckedAt) || len(b.Events) > OutboundObservationMaximumEvents {
		return false
	}
	if b.Coverage == "continuous" {
		if b.GapReason != "" {
			return false
		}
	} else if b.Coverage != "gap" || !outboundNativeGap(b.GapReason) {
		return false
	}
	previous := int64(-1)
	for _, e := range b.Events {
		if !e.valid(now, b.CheckedAt) || e.Offset <= previous {
			return false
		}
		previous = e.Offset
	}
	return true
}
func (c OutboundObservationClaim) valid() bool {
	return outboundObservationUUID(c.Token) && c.Version > 0 && outboundCursorValid(c.Cursor)
}
func (v outboundObservationState) owns(c OutboundObservationClaim) bool {
	return v.version == c.Version && v.lease == c.Token && v.cursor == c.Cursor && v.leaseUntil != nil && v.leaseUntil.After(v.now)
}

// ClaimOutboundObservation grants only one bounded diagnostic read. Its token
// and version fence overlaps and restarts; it is never a native delivery lease.
func (s Store) ClaimOutboundObservation(ctx context.Context) (OutboundObservationClaim, error) {
	if s.DB == nil {
		return OutboundObservationClaim{}, ErrOutboundObservationUnavailable
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return OutboundObservationClaim{}, err
	}
	defer tx.Rollback()
	state, err := scanOutboundObservationState(tx.QueryRowContext(ctx, outboundObservationStateSelect+` FOR UPDATE`))
	if err != nil {
		return OutboundObservationClaim{}, err
	}
	if state.leaseUntil != nil && state.leaseUntil.After(state.now) {
		return OutboundObservationClaim{}, ErrOutboundObservationBusy
	}
	if state.version == math.MaxInt64 || !outboundCursorValid(state.cursor) {
		return OutboundObservationClaim{}, ErrOutboundObservationChanged
	}
	token, err := mailboxID()
	if err != nil {
		return OutboundObservationClaim{}, err
	}
	out := OutboundObservationClaim{Token: token, Cursor: state.cursor, SourceID: state.source, SegmentID: state.segment}
	if state.source != "" {
		at, e := time.Parse(time.RFC3339Nano, state.startedKey)
		if e != nil {
			return OutboundObservationClaim{}, ErrOutboundObservationChanged
		}
		out.SourceStartedAt = &at
	}
	err = tx.QueryRowContext(ctx, `UPDATE mail.outbound_observer_state
 SET version=version+1,lease_token=$1,lease_until=clock_timestamp()+make_interval(secs=>$2),last_attempt=clock_timestamp()
 WHERE singleton RETURNING version,lease_until,last_attempt`, token, int(OutboundObservationLeaseDuration/time.Second)).Scan(&out.Version, &out.LeaseUntil, &out.LastAttempt)
	if err != nil {
		return OutboundObservationClaim{}, err
	}
	if err = tx.Commit(); err != nil {
		return OutboundObservationClaim{}, err
	}
	return out, nil
}

func insertOutboundObservation(ctx context.Context, tx *sql.Tx, source, segment string, e OutboundObservationEvent) error {
	// Preserve exact UTC semantic time in payload so SQL's microsecond storage
	// cannot hide different payloads sharing a native event key.
	at := e.NativeAt.UTC()
	e.NativeAt = &at
	payload, err := json.Marshal(e)
	if err != nil {
		return ErrOutboundObservationInvalid
	}
	r, err := tx.ExecContext(ctx, `INSERT INTO mail.outbound_observation
 (source_id,segment_id,byte_offset,native_at,kind,category,smtp_code,enhanced_status,classification_source,payload)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb)
 ON CONFLICT(source_id,segment_id,byte_offset) DO NOTHING`, source, segment, e.Offset, at, e.Kind, e.Category, e.SMTPCode, e.EnhancedStatus, e.ClassificationSource, string(payload))
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n == 1 {
		return nil
	}
	var same bool
	err = tx.QueryRowContext(ctx, `SELECT payload=$4::jsonb FROM mail.outbound_observation
 WHERE source_id=$1 AND segment_id=$2 AND byte_offset=$3`, source, segment, e.Offset, string(payload)).Scan(&same)
	if err != nil {
		return err
	}
	if !same {
		return ErrOutboundObservationConflict
	}
	return nil
}

// Pruning affects diagnostics only. Past pruned payloads cannot provide an
// indefinite idempotence/conflict proof; retained-history-limit stays explicit.
func pruneOutboundObservations(ctx context.Context, tx *sql.Tx, now time.Time) (bool, error) {
	r, err := tx.ExecContext(ctx, `DELETE FROM mail.outbound_observation WHERE native_at<$1`, now.Add(-OutboundObservationRetention))
	if err != nil {
		return false, err
	}
	deleted, err := r.RowsAffected()
	if err != nil {
		return false, err
	}
	var count int64
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM mail.outbound_observation`).Scan(&count); err != nil {
		return false, err
	}
	if count > OutboundObservationMaximumRecords {
		r, err = tx.ExecContext(ctx, `DELETE FROM mail.outbound_observation WHERE (source_id,segment_id,byte_offset) IN
 (SELECT source_id,segment_id,byte_offset FROM mail.outbound_observation
 ORDER BY native_at,observed_at,source_id,segment_id,byte_offset LIMIT $1)`, count-OutboundObservationMaximumRecords)
		if err != nil {
			return false, err
		}
		n, e := r.RowsAffected()
		if e != nil {
			return false, e
		}
		deleted += n
	}
	return deleted > 0, nil
}

// CommitOutboundObservation atomically stores immutable event payloads, the
// next exact cursor and coverage. An expired claim cannot commit even when the
// deadline passed during insertion/pruning. No operation touches a mail queue.
func (s Store) CommitOutboundObservation(ctx context.Context, claim OutboundObservationClaim, batch OutboundObservationBatch) error {
	if !claim.valid() || !batch.valid(time.Now().UTC()) {
		return ErrOutboundObservationInvalid
	}
	if batch.CursorBefore != claim.Cursor {
		return ErrOutboundObservationChanged
	}
	if s.DB == nil {
		return ErrOutboundObservationUnavailable
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	state, err := scanOutboundObservationState(tx.QueryRowContext(ctx, outboundObservationStateSelect+` FOR UPDATE`))
	if err != nil {
		return err
	}
	if !state.owns(claim) {
		return ErrOutboundObservationChanged
	}
	if !batch.valid(state.now) {
		return ErrOutboundObservationInvalid
	}
	sameSource := state.source == batch.SourceID
	startedKey := batch.SourceStartedAt.UTC().Format(time.RFC3339Nano)
	if sameSource && state.startedKey != startedKey {
		return ErrOutboundObservationChanged
	}
	if (!sameSource || state.segment != batch.SegmentID) && batch.Coverage != "gap" {
		return ErrOutboundObservationChanged
	}
	if sameSource && state.readStarted != nil && batch.ReadStartedAt.Before(*state.readStarted) {
		return ErrOutboundObservationChanged
	}
	for _, event := range batch.Events {
		if err = insertOutboundObservation(ctx, tx, batch.SourceID, batch.SegmentID, event); err != nil {
			return err
		}
	}
	pruned, err := pruneOutboundObservations(ctx, tx, state.now)
	if err != nil {
		return err
	}
	gap := state.gap
	through := state.through
	if !sameSource {
		gap = ""
		through = nil
	}
	if batch.Coverage == "gap" {
		gap = outboundGapMerge(gap, batch.GapReason)
	}
	limited := state.retentionLimited || pruned
	if limited {
		gap = outboundGapMerge(gap, "retained-history-limit")
	}
	if !batch.HasMore && (through == nil || batch.ReadStartedAt.After(*through)) {
		at := batch.ReadStartedAt.UTC()
		through = &at
	}
	r, err := tx.ExecContext(ctx, `UPDATE mail.outbound_observer_state SET source_id=$3,segment_id=$4,
 source_started_at=$5,source_started_key=$6,cursor=$7,last_success=clock_timestamp(),last_error='',
 last_read_started_at=$8,last_checked_at=$9,caught_up_through=$10,has_more=$11,gap_reason=$12,
 retention_limited=$13,lease_token=NULL,lease_until=NULL
 WHERE singleton AND version=$1 AND lease_token=$2 AND lease_until>clock_timestamp()`,
		claim.Version, claim.Token, batch.SourceID, batch.SegmentID, batch.SourceStartedAt.UTC(), startedKey, batch.CursorAfter,
		batch.ReadStartedAt.UTC(), batch.CheckedAt.UTC(), through, batch.HasMore, gap, limited)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrOutboundObservationChanged
	}
	return tx.Commit()
}

// FailOutboundObservation preserves the committed cursor, source, events and
// caught-up cutoff. Unknown implementation errors collapse to a safe code.
func (s Store) FailOutboundObservation(ctx context.Context, claim OutboundObservationClaim, code string) error {
	if !claim.valid() || code == "" {
		return ErrOutboundObservationInvalid
	}
	if s.DB == nil {
		return ErrOutboundObservationUnavailable
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	state, err := scanOutboundObservationState(tx.QueryRowContext(ctx, outboundObservationStateSelect+` FOR UPDATE`))
	if err != nil {
		return err
	}
	if !state.owns(claim) {
		return ErrOutboundObservationChanged
	}
	r, err := tx.ExecContext(ctx, `UPDATE mail.outbound_observer_state SET last_error=$3,lease_token=NULL,lease_until=NULL
 WHERE singleton AND version=$1 AND lease_token=$2 AND lease_until>clock_timestamp()`, claim.Version, claim.Token, outboundFailureCode(code))
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrOutboundObservationChanged
	}
	return tx.Commit()
}

type OutboundObservationCounts struct {
	NativeResultRecords int64 `json:"native_result_records"`
	UpstreamAccepted    int64 `json:"upstream_accepted"`
	TemporaryFailure    int64 `json:"temporary_failure"`
	PermanentFailure    int64 `json:"permanent_failure"`
	UnknownOutcome      int64 `json:"unknown_outcome"`
}
type OutboundObservationCoverage struct {
	State            string     `json:"state"`
	From             *time.Time `json:"from"`
	Through          *time.Time `json:"through"`
	GapReason        string     `json:"gap_reason"`
	RetentionLimited bool       `json:"retention_limited"`
}
type OutboundObservationSummary struct {
	CheckedAt             time.Time                   `json:"checked_at"`
	LastAttempt           *time.Time                  `json:"last_attempt"`
	LastSuccess           *time.Time                  `json:"last_success"`
	SourceID, SegmentID   string                      `json:"-"`
	SourceStartedAt       *time.Time                  `json:"source_started_at"`
	LastError             string                      `json:"last_error"`
	Freshness             string                      `json:"freshness"`
	Coverage              OutboundObservationCoverage `json:"coverage"`
	HasMore               bool                        `json:"has_more"`
	Counts                *OutboundObservationCounts  `json:"counts"`
	ErrorCounts           map[string]int64            `json:"error_counts"`
	Scope                 string                      `json:"scope"`
	RetryOwner            string                      `json:"retry_owner"`
	RecipientInboxArrival string                      `json:"recipient_inbox_arrival"`
}

// OutboundObservationSummary is a read-only, consistent snapshot. Numbers are
// retained native result records in the current source's bounded time window,
// never unique messages/recipients or proof of inbox arrival. Partial coverage
// with no observed records remains null rather than an apparently healthy zero.
func (s Store) OutboundObservationSummary(ctx context.Context) (OutboundObservationSummary, error) {
	out := OutboundObservationSummary{Freshness: "unknown", Coverage: OutboundObservationCoverage{State: "unknown"},
		Scope: "native-smtp-egress-attempt-events", RetryOwner: "postfix", RecipientInboxArrival: "unverified"}
	if s.DB == nil {
		return out, ErrOutboundObservationUnavailable
	}
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	state, err := scanOutboundObservationState(tx.QueryRowContext(ctx, outboundObservationStateSelect))
	if err != nil {
		return out, err
	}
	out.CheckedAt = state.now.UTC()
	out.LastAttempt = state.lastAttempt
	out.LastSuccess = state.lastSuccess
	out.SourceID = state.source
	out.SegmentID = state.segment
	out.HasMore = state.hasMore
	if state.lastError != "" {
		out.LastError = outboundFailureCode(state.lastError)
	}
	out.Coverage.GapReason = state.gap
	out.Coverage.RetentionLimited = state.retentionLimited
	out.Coverage.Through = state.through
	if state.source == "" || state.lastSuccess == nil {
		return out, tx.Commit()
	}
	started, err := time.Parse(time.RFC3339Nano, state.startedKey)
	if err != nil {
		return out, ErrOutboundObservationChanged
	}
	started = started.UTC()
	out.SourceStartedAt = &started
	from := state.now.Add(-OutboundObservationRetention).UTC()
	if started.After(from) {
		from = started
	}
	out.Coverage.From = &from
	out.Coverage.State = "continuous"
	if state.gap != "" || state.retentionLimited {
		out.Coverage.State = "partial"
	}
	if state.through == nil || state.through.Before(from) || state.through.After(state.now) {
		return out, tx.Commit()
	}
	out.Freshness = "fresh"
	if state.lastError != "" || state.hasMore || state.now.Sub(*state.through) > OutboundObservationFreshFor {
		out.Freshness = "stale"
	}
	if state.hasMore {
		return out, tx.Commit()
	}
	rows, err := tx.QueryContext(ctx, `SELECT kind,category,count(*) FROM mail.outbound_observation
 WHERE source_id=$1 AND native_at>=$2 AND native_at<=$3 GROUP BY kind,category`, state.source, from, *state.through)
	if err != nil {
		return out, err
	}
	counts := &OutboundObservationCounts{}
	categories := map[string]int64{}
	for rows.Next() {
		var kind, category string
		var count int64
		if err = rows.Scan(&kind, &category, &count); err != nil {
			rows.Close()
			return out, err
		}
		if !outboundKindCategoryValid(kind, category) || count <= 0 || count > OutboundObservationMaximumRecords-counts.NativeResultRecords {
			rows.Close()
			return out, ErrOutboundObservationChanged
		}
		counts.NativeResultRecords += count
		switch kind {
		case "upstream-accepted":
			counts.UpstreamAccepted += count
		case "temporary-failure":
			counts.TemporaryFailure += count
		case "permanent-failure":
			counts.PermanentFailure += count
		case "unknown-outcome":
			counts.UnknownOutcome += count
		default:
			rows.Close()
			return out, ErrOutboundObservationChanged
		}
		if kind != "upstream-accepted" {
			categories[category] += count
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	if counts.NativeResultRecords > 0 || out.Coverage.State == "continuous" && out.Freshness == "fresh" {
		out.Counts = counts
		out.ErrorCounts = categories
	}
	return out, tx.Commit()
}
