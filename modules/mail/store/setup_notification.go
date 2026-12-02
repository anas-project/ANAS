package store

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"time"

	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

//go:embed setup_notification.sql
var setupNotificationSchema string

type setupNotificationRow struct {
	source, generation, id, message, mailbox, endpoint, digest, state, failure string
	received                                                                   time.Time
	completed, signed                                                          *time.Time
}

// The unique original canary and its actual native proof select the source
// message. No "latest notification", mailbox counter, report import, or legacy
// v1 row may manufacture the original canary-to-message association.
const setupNotificationSelect = `SELECT n.source_id::text,n.generation::text,n.notification_id::text,
 n.message_id,n.mailbox_id::text,COALESCE(n.endpoint,''),n.body_sha256,n.state,n.last_error,
 n.received_at,n.completed_at,n.endpoint_signed_at
 FROM mail.setup_verification_inbound c
 JOIN mail.setup_verification_run v ON v.id=c.run_id
 JOIN mail.ingress_source_activation g ON g.activated_run_id=v.id AND g.source_id=c.source_id
 JOIN mail.setup_draft d ON d.singleton
 JOIN mail.setup_verification_inbound_proof p ON p.canary_id=c.id AND p.task_id=c.chosen_task_id
 JOIN mail.ingress_message m ON m.id=p.task_id AND m.observation=p.observation
 JOIN mail.ingress_notice n ON n.source_id=p.source_id AND n.generation=p.generation
  AND n.mailbox_id=p.native_mailbox_id AND n.message_id=p.observation->>'message_id'
 WHERE c.id=$1 AND c.chosen_task_id=$2 AND c.source_id=$3 AND c.generation=$4
 AND c.mailbox_id=$5 AND c.binding_id=$6 AND c.state='activated' AND c.mode='automatic-public-mx-once'
 AND c.revoked_at IS NULL AND c.closed_at IS NOT NULL AND c.postgres_started_at=pg_postmaster_start_time()
 AND p.source_id=$3 AND p.generation=$4 AND p.native_state='stored' AND p.native_receipt_id=p.task_id
 AND p.native_mailbox_id=$5 AND p.native_recorded_at=$11 AND m.sha256=p.raw_sha256
 AND m.source_id=$3 AND m.generation=$4 AND m.mailbox_id=$5 AND m.binding_id=$6
 AND v.binding=$7::jsonb AND v.draft_revision=$8 AND v.draft=$9::jsonb
 AND v.state NOT IN ('failed','unknown','expired','invalidated','cancelled')
 AND v.postgres_started_at=pg_postmaster_start_time()
 AND d.revision=$8 AND d.draft=$9::jsonb
 AND g.generation=$4 AND g.activation_binding=$7::jsonb AND g.gate_version=$10
 AND g.policy='activated' AND g.publication_state='observed'
 AND g.activated_postgres_at=pg_postmaster_start_time()
 AND g.publication_expires_at>clock_timestamp()
 AND n.received_at>=$12 AND n.received_at<=$13 AND n.message_id=$14
 ORDER BY n.received_at DESC,n.notification_id DESC LIMIT 1`

func setupNotificationEndpoint(e SetupReadinessEvidence) (string, bool) {
	d := e.Setup.Draft
	if d.Inbound == "direct" || d.NotificationURL == "" || d.NotificationSecretRef == "" || e.Binding == nil {
		return "", false
	}
	want, err := sourceproof.NotificationEndpoint(d.NotificationURL)
	deployed, deploymentErr := sourceproof.NotificationEndpoint(e.Binding.MailOrigin)
	return want, err == nil && deploymentErr == nil && want == deployed
}

func projectSetupNotificationRow(e *SetupReadinessEvidence, n setupNotificationRow) {
	e.NotificationProofAt = nil
	e.NotificationState, e.NotificationReason = "unknown", "notification-delivery-unverified"
	want, ok := setupNotificationEndpoint(*e)
	if !ok || n.endpoint != want || !verificationUUID(n.id) ||
		n.source != e.SourceID || n.generation != e.Generation || n.mailbox != e.Public.Scope.MailboxID ||
		!ingressMessageID.MatchString(n.message) || n.message != e.notificationMessageID || !ingressDigest.MatchString(n.digest) ||
		n.signed == nil || n.signed.IsZero() || n.received.IsZero() ||
		n.received.Before(e.notificationCreatedAt) || n.received.After(e.CheckedAt) ||
		n.signed.Before(n.received.Add(-300*time.Second)) || n.signed.After(n.received.Add(300*time.Second)) {
		return
	}
	e.NotificationEndpoint = n.endpoint
	switch n.state {
	case "accepted":
		if n.failure != "" || n.completed == nil || n.completed.Before(n.received) || n.completed.After(e.CheckedAt) {
			return
		}
		at := n.received
		e.NotificationProofAt = &at
		e.NotificationState, e.NotificationReason = "passed", "authenticated-notification-received"
	case "expired":
		if n.completed != nil && !n.completed.Before(n.received) && !n.completed.After(e.CheckedAt) {
			e.NotificationState, e.NotificationReason = "failed", "notification-expired"
		}
	case "pending":
		if n.completed == nil {
			e.NotificationReason = "notification-processing-pending"
		}
	}
}

// This optional observation uses its own bounded read AFTER the inbound/receiver
// transaction commits. Notification errors cannot abort that proved transaction.
// It fits inside the caller's unchanged 3s deadline and reserves time to return.
func (s Store) observeSetupNotification(ctx context.Context, e *SetupReadinessEvidence) {
	e.NotificationState, e.NotificationReason = "unknown", "notification-delivery-unverified"
	if !e.Current(e.Setup, e.CheckedAt) || !verificationUUID(e.notificationCanaryID) ||
		!ingressDigest.MatchString(e.notificationTaskID) || !ingressMessageID.MatchString(e.notificationMessageID) || e.notificationCreatedAt.IsZero() {
		return
	}
	if _, ok := setupNotificationEndpoint(*e); !ok {
		return
	}
	budget := 250 * time.Millisecond
	if until, ok := ctx.Deadline(); ok {
		remaining := time.Until(until) - 100*time.Millisecond
		if remaining <= 0 {
			return
		}
		if remaining < budget {
			budget = remaining
		}
	}
	work, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	binding, err := json.Marshal(e.Binding)
	if err != nil {
		return
	}
	draft, err := json.Marshal(e.Setup.Draft)
	if err != nil {
		return
	}
	var n setupNotificationRow
	err = s.DB.QueryRowContext(work, setupNotificationSelect,
		e.notificationCanaryID, e.notificationTaskID, e.SourceID, e.Generation,
		e.Public.Scope.MailboxID, e.Public.Scope.BindingID, binding, e.Setup.Revision, draft,
		e.GateVersion, e.NativeProofAt, e.notificationCreatedAt, e.CheckedAt, e.notificationMessageID).
		Scan(&n.source, &n.generation, &n.id, &n.message, &n.mailbox, &n.endpoint,
			&n.digest, &n.state, &n.failure, &n.received, &n.completed, &n.signed)
	if errors.Is(err, sql.ErrNoRows) {
		return
	}
	if err != nil {
		e.NotificationReason = "notification-observation-unavailable"
		return
	}
	projectSetupNotificationRow(e, n)
}
