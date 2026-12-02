package store

import (
	"context"
	"database/sql"
	"strconv"
	"time"
)

// IngressFailureDetails carries already classified observations beside a leased
// task. It never changes the immutable accepted-message observation or its key.
// A local retry gate is a wait, not another remote rejection.
type IngressFailureDetails struct {
	Reason         string
	OccurredAt     *time.Time
	StartedAt      *time.Time
	RetryUntil     *time.Time
	LocalRetryWait bool
}

type ingressObservationSubject struct {
	SourceID, Generation, Kind, Key, Stage string
}

func (s ingressObservationSubject) valid() bool {
	if !anchorPattern.MatchString(s.SourceID) || !anchorPattern.MatchString(s.Generation) {
		return false
	}
	switch s.Kind {
	case "status":
		return s.Key == "source" && (s.Stage == "status" || s.Stage == "retry-deadline")
	case "poll":
		return s.Key == "poll" && s.Stage == "list"
	case "task":
		return ingressDigest.MatchString(s.Key) &&
			(s.Stage == "download" || s.Stage == "native" || s.Stage == "ack" || s.Stage == "cleanup")
	case "notice":
		return anchorPattern.MatchString(s.Key) && s.Stage == "message"
	}
	return false
}

func (s ingressObservationSubject) countUnit() string {
	if s.Kind == "status" {
		if s.Stage == "retry-deadline" {
			return "deadline-extensions"
		}
		return "checks"
	}
	return "attempts"
}

func ingressObservationTime(value *time.Time, now time.Time) *time.Time {
	if value == nil || value.IsZero() || value.Year() < 1970 || value.Year() > 9999 || value.After(now.Add(5*time.Minute)) {
		return nil
	}
	out := value.UTC()
	return &out
}

// The caller supplies only a reason verified against the authenticated source.
// Unknown/legacy responses cannot manufacture a source decision timestamp.
func ingressObservationReason(detail IngressFailureDetails, now time.Time) (string, *time.Time) {
	at := ingressObservationTime(detail.OccurredAt, now)
	if at == nil || detail.Reason != "retention-window-elapsed" && detail.Reason != "capacity-pressure" {
		return "unknown", nil
	}
	return detail.Reason, at
}

// recordIngressObservationTx must share the successful lease/CAS update's
// transaction. A rejected or expired worker therefore cannot write history.
func recordIngressObservationTx(ctx context.Context, tx *sql.Tx, subject ingressObservationSubject, code string, detail IngressFailureDetails) error {
	if tx == nil || !subject.valid() || code == "" {
		return ErrIngressChanged
	}
	if detail.LocalRetryWait {
		return nil
	}
	now := time.Now().UTC()
	reason, occurred := ingressObservationReason(detail, now)
	if code != "source-copy-expired" {
		reason, occurred = "unknown", nil
	}
	started := ingressObservationTime(detail.StartedAt, now)
	var retryUntil *time.Time
	if code == "source-rate-limited" && detail.RetryUntil != nil && !detail.RetryUntil.IsZero() &&
		detail.RetryUntil.Year() >= 1970 && detail.RetryUntil.Year() <= 9999 {
		value := detail.RetryUntil.UTC()
		retryUntil = &value
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO mail.ingress_observation
 (source_id,generation,subject_kind,subject_key,stage,category,reason,source_reason_at,last_started_at,count_unit,retry_until)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
 ON CONFLICT(source_id,generation,subject_kind,subject_key,stage,category,reason,
 (COALESCE(source_reason_at,'1970-01-01 00:00:00+00'::timestamptz))) WHERE recovered_at IS NULL
 DO UPDATE SET last_observed_at=GREATEST(mail.ingress_observation.last_observed_at,clock_timestamp()),
 last_started_at=GREATEST(mail.ingress_observation.last_started_at,EXCLUDED.last_started_at),
 retry_until=GREATEST(mail.ingress_observation.retry_until,EXCLUDED.retry_until),
 observations=LEAST(9007199254740991,mail.ingress_observation.observations+1)`,
		subject.SourceID, subject.Generation, subject.Kind, subject.Key, subject.Stage,
		ingressStatusError(code), reason, occurred, started, subject.countUnit(), retryUntil)
	return err
}

// A status success can resolve only failures observed before that real request
// began. A late response must not erase a newer concurrent failure. Leased
// operations additionally hold their original ingress row's successful CAS.
func recoverIngressObservationsTx(ctx context.Context, tx *sql.Tx, subject ingressObservationSubject, started *time.Time) error {
	if tx == nil || !subject.valid() {
		return ErrIngressChanged
	}
	cutoff := ingressObservationTime(started, time.Now().UTC())
	if started != nil && cutoff == nil {
		return ErrIngressChanged
	}
	_, err := tx.ExecContext(ctx, `UPDATE mail.ingress_observation
 SET recovered_at=GREATEST(clock_timestamp(),last_observed_at),recovery_stage=$5
 WHERE source_id=$1 AND generation=$2 AND subject_kind=$3 AND subject_key=$4 AND stage=$5
 AND recovered_at IS NULL AND last_observed_at<=COALESCE($6,clock_timestamp())`,
		subject.SourceID, subject.Generation, subject.Kind, subject.Key, subject.Stage, cutoff)
	return err
}

// RecordIngressStatus persists only the actual current source check. It does
// not make a public SMTP probe, change retry state, or declare delivery.
// The caller keeps its already observed local/cloud result if recording fails.
func (s Store) RecordIngressStatus(ctx context.Context, source, generation string, started time.Time, code string, detail IngressFailureDetails) error {
	subject := ingressObservationSubject{source, generation, "status", "source", "status"}
	if !subject.valid() || started.IsZero() {
		return ErrIngressChanged
	}
	if detail.LocalRetryWait {
		return nil
	}
	detail.StartedAt = &started
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if code != "" {
		err = recordIngressObservationTx(ctx, tx, subject, code, detail)
	} else {
		err = recoverIngressObservationsTx(ctx, tx, subject, &started)
		if err == nil {
			subject.Stage = "retry-deadline"
			err = recoverIngressObservationsTx(ctx, tx, subject, &started)
		}
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// IngressHistoryEntry intentionally omits subject_key, recipient, message,
// notice and queue identifiers, raw errors, body data and credentials.
type IngressHistoryEntry struct {
	ID              string     `json:"id"`
	SourceID        string     `json:"source_id"`
	Generation      string     `json:"generation"`
	SubjectKind     string     `json:"subject_kind"`
	Stage           string     `json:"stage"`
	Category        string     `json:"category"`
	Reason          string     `json:"reason"`
	SourceReasonAt  *time.Time `json:"source_reason_at"`
	FirstObservedAt time.Time  `json:"first_observed_at"`
	LastObservedAt  time.Time  `json:"last_observed_at"`
	LastStartedAt   *time.Time `json:"last_started_at"`
	RetryUntil      *time.Time `json:"retry_until"`
	Observations    int64      `json:"observations"`
	CountUnit       string     `json:"count_unit"`
	RecoveredAt     *time.Time `json:"recovered_at"`
	RecoveryStage   string     `json:"recovery_stage"`
}

type IngressHistoryFilter struct {
	SourceID, Generation, Before string
	Limit                        int
}

type IngressHistoryPage struct {
	Entries                    []IngressHistoryEntry `json:"entries"`
	NextBefore                 string                `json:"next_before"`
	PreMigrationHistoryUnknown bool                  `json:"pre_migration_history_unknown"`
}

// Counts describe retained episodes for one exact source generation, not
// lifetime delivery totals or the current health of every request.
type IngressHistorySummary struct {
	Episodes                   int64      `json:"episodes"`
	RecoveryUnobserved         int64      `json:"recovery_unobserved"`
	RecoveryObserved           int64      `json:"recovery_observed"`
	LastObservation            *time.Time `json:"last_observation"`
	LastRecovery               *time.Time `json:"last_recovery"`
	PreMigrationHistoryUnknown bool       `json:"pre_migration_history_unknown"`
}

func (s Store) IngressHistorySummary(ctx context.Context, source, generation string) (IngressHistorySummary, error) {
	out := IngressHistorySummary{PreMigrationHistoryUnknown: true}
	if !anchorPattern.MatchString(source) || !anchorPattern.MatchString(generation) {
		return out, ErrIngressChanged
	}
	err := s.DB.QueryRowContext(ctx, `SELECT count(*),count(*) FILTER(WHERE recovered_at IS NULL),
 count(*) FILTER(WHERE recovered_at IS NOT NULL),max(last_observed_at),max(recovered_at)
 FROM mail.ingress_observation WHERE source_id=$1 AND generation=$2`, source, generation).Scan(
		&out.Episodes, &out.RecoveryUnobserved, &out.RecoveryObserved, &out.LastObservation, &out.LastRecovery)
	return out, err
}

func (f IngressHistoryFilter) valid() bool {
	if f.Limit < 1 || f.Limit > 100 || f.SourceID != "" && !anchorPattern.MatchString(f.SourceID) ||
		f.Generation != "" && (f.SourceID == "" || !anchorPattern.MatchString(f.Generation)) {
		return false
	}
	if f.Before != "" {
		before, err := strconv.ParseInt(f.Before, 10, 64)
		return err == nil && before > 0 && strconv.FormatInt(before, 10) == f.Before
	}
	return true
}

// IngressHistory returns stable bounded keyset pages. Old generations may be
// inspected explicitly; the current-source counters never aggregate them.
func (s Store) IngressHistory(ctx context.Context, filter IngressHistoryFilter) (IngressHistoryPage, error) {
	out := IngressHistoryPage{Entries: []IngressHistoryEntry{}, PreMigrationHistoryUnknown: true}
	if !filter.valid() {
		return out, ErrIngressChanged
	}
	var before any
	if filter.Before != "" {
		value, _ := strconv.ParseInt(filter.Before, 10, 64)
		before = value
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id::text,source_id::text,generation::text,subject_kind,stage,
 category,reason,source_reason_at,first_observed_at,last_observed_at,last_started_at,retry_until,
 observations,count_unit,recovered_at,recovery_stage FROM mail.ingress_observation
 WHERE ($1='' OR source_id::text=$1) AND ($2='' OR generation::text=$2)
 AND ($3::bigint IS NULL OR id<$3) ORDER BY id DESC LIMIT $4`,
		filter.SourceID, filter.Generation, before, filter.Limit+1)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var row IngressHistoryEntry
		if err = rows.Scan(&row.ID, &row.SourceID, &row.Generation, &row.SubjectKind, &row.Stage,
			&row.Category, &row.Reason, &row.SourceReasonAt, &row.FirstObservedAt, &row.LastObservedAt,
			&row.LastStartedAt, &row.RetryUntil, &row.Observations, &row.CountUnit, &row.RecoveredAt, &row.RecoveryStage); err != nil {
			return out, err
		}
		row.Category = ingressStatusError(row.Category)
		if row.Reason != "retention-window-elapsed" && row.Reason != "capacity-pressure" {
			row.Reason, row.SourceReasonAt = "unknown", nil
		}
		out.Entries = append(out.Entries, row)
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	if len(out.Entries) > filter.Limit {
		out.Entries = out.Entries[:filter.Limit]
		out.NextBefore = out.Entries[len(out.Entries)-1].ID
	}
	return out, nil
}
