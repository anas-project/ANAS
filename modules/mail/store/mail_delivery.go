package store

import (
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/anas-project/ANAS/modules/mail/access"
)

var ErrSnapshotCapacity = errors.New("mail snapshot capacity exceeded")
var ErrCursorExpired = errors.New("mail cursor authorization expired")
var ErrDeliveryUnavailable = errors.New("mail delivery projection temporarily unavailable")

type DeliveryScope struct {
	Subscription WebhookSubscription
	Application  WebhookApplication
	Epoch        int64
	Boundary     json.RawMessage
	ScanStatus   string
	ScanError    string
	Through      int64
}
type MessageFacts struct {
	GUID              string   `json:"guid"`
	Addresses         []string `json:"addresses"`
	AddressFactsKnown bool     `json:"address_facts_known"`
	SourceSHA256      string   `json:"source_sha256,omitempty"`
	FolderGUID        string   `json:"folder_guid"`
	UID               uint64   `json:"uid"`
	UIDValidity       uint64   `json:"uidvalidity"`
}
type DeliveryMessage struct {
	ID, MailboxID string
	Received      time.Time
	Facts         MessageFacts
}
type DeliveryEvent struct {
	ID        string
	Sequence  int64
	Message   DeliveryMessage
	Consent   WebhookConfiguration
	Attempts  int
	LastError string
	Created   time.Time
}

func (DeliveryScope) String() string { return "[mail delivery scope]" }

func (s Store) DeliveryScopes(ctx context.Context) ([]DeliveryScope, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT s.application_id,s.id FROM mail.webhook_subscription s JOIN mail.webhook_application a ON a.id=s.application_id WHERE s.revoked_at IS NULL AND a.revoked_at IS NULL ORDER BY s.id`)
	if err != nil {
		return nil, err
	}
	var ids [][2]string
	for rows.Next() {
		var pair [2]string
		if err = rows.Scan(&pair[0], &pair[1]); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, pair)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	out := []DeliveryScope{}
	for _, pair := range ids {
		v, e := s.DeliveryScope(ctx, pair[0], pair[1])
		if errors.Is(e, ErrMailAPIDenied) || errors.Is(e, ErrDeliveryUnavailable) {
			continue
		}
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, nil
}
func (s Store) DeliveryScope(ctx context.Context, app, id string) (DeliveryScope, error) {
	var out DeliveryScope
	if !anchorPattern.MatchString(app) || !anchorPattern.MatchString(id) {
		return out, ErrMailAPIDenied
	}
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	sub, err := scanWebhookSubscription(tx.QueryRowContext(ctx, webhookSubscriptionSelect+` WHERE s.id=$1 AND s.application_id=$2 AND s.revoked_at IS NULL`, id, app))
	if err != nil {
		return out, err
	}
	a, err := scanWebhookApplication(tx.QueryRowContext(ctx, webhookApplicationSelect+` WHERE a.id=$1 AND a.revoked_at IS NULL`, app))
	if err != nil {
		return out, err
	}
	// Existing v28 subscriptions have no source boundary. Preserve that state
	// for explicit re-consent instead of failing the entire delivery scope list.
	var boundary []byte
	var ready bool
	err = tx.QueryRowContext(ctx, `SELECT m.authorization_epoch,s.source_boundary,s.scan_status,s.scan_error,s.committed_sequence,
 m.state='active' AND COALESCE(x.applied_revision=x.revision AND x.authorization_epoch=m.authorization_epoch,false)
 FROM mail.webhook_subscription s JOIN mail.webhook_binding b ON b.application_id=s.application_id AND b.identity_domain=s.identity_domain AND b.owner_anchor=s.owner_anchor JOIN mail.mailbox m ON m.id=s.mailbox_id AND m.owner_anchor=s.owner_anchor JOIN mail.person p ON p.anchor=s.owner_anchor JOIN mail.mailbox_projection x ON x.mailbox_id=m.id WHERE s.id=$1 AND s.revoked_at IS NULL AND b.revoked_at IS NULL AND p.directory_state='enabled' AND m.state IN ('active','pending')`, id).Scan(&out.Epoch, &boundary, &out.ScanStatus, &out.ScanError, &out.Through, &ready)
	out.Boundary = boundary
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrMailAPIDenied
	}
	if err == nil && !ready {
		err = ErrDeliveryUnavailable
	}
	out.Subscription = sub
	out.Application = a
	if err == nil {
		err = tx.Commit()
	}
	return out, err
}
func (s Store) SetDeliveryBoundary(ctx context.Context, id string, version int64, boundary json.RawMessage) error {
	if !anchorPattern.MatchString(id) || version < 1 || len(boundary) == 0 || !json.Valid(boundary) {
		return ErrMailAPIDenied
	}
	r, err := s.DB.ExecContext(ctx, `UPDATE mail.webhook_subscription SET source_boundary=$3,scan_status='scanning',scan_error='' WHERE id=$1 AND version=$2 AND revoked_at IS NULL`, id, version, boundary)
	if err != nil {
		return err
	}
	n, _ := r.RowsAffected()
	if n != 1 {
		return ErrMailAPIDenied
	}
	return nil
}
func (s Store) SetDeliveryScanStatus(ctx context.Context, id string, version int64, status, code string) error {
	if !slices.Contains([]string{"scanning", "complete", "gap", "needs_boundary"}, status) || !slices.Contains([]string{"", "source_unavailable", "address_facts_unavailable", "identity_unavailable", "capacity_exceeded"}, code) {
		return ErrMailAPIDenied
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE mail.webhook_subscription SET scan_status=$3,scan_error=$4 WHERE id=$1 AND version=$2 AND revoked_at IS NULL`, id, version, status, code)
	return err
}
func (s Store) ObserveDeliveryMessage(ctx context.Context, box string, received time.Time, facts MessageFacts) (DeliveryMessage, error) {
	var m DeliveryMessage
	if !anchorPattern.MatchString(box) || facts.GUID == "" || len(facts.GUID) > 512 || received.IsZero() {
		return m, ErrMailAPIDenied
	}
	raw, err := json.Marshal(facts)
	if err != nil {
		return m, err
	}
	err = s.DB.QueryRowContext(ctx, `INSERT INTO mail.access_message(mailbox_id,backend_guid,received_at,facts) VALUES($1,$2,$3,$4) ON CONFLICT(mailbox_id,backend_guid) DO UPDATE SET facts=CASE WHEN mail.access_message.facts->>'address_facts_known'='true' AND COALESCE(mail.access_message.facts->>'source_sha256','') ~ '^[a-f0-9]{64}$' THEN jsonb_set(jsonb_set(jsonb_set(mail.access_message.facts,'{folder_guid}',excluded.facts->'folder_guid'),'{uid}',excluded.facts->'uid'),'{uidvalidity}',excluded.facts->'uidvalidity') ELSE excluded.facts END RETURNING id,mailbox_id,received_at,facts`, box, facts.GUID, received, raw).Scan(&m.ID, &m.MailboxID, &m.Received, &raw)
	if err == nil {
		err = json.Unmarshal(raw, &m.Facts)
	}
	return m, err
}
func DeliveryMatches(config WebhookConfiguration, m DeliveryMessage) (bool, bool) {
	// Mail before the chosen history boundary is outside this subscription.
	// Missing address proof for excluded history must not keep its scan in gap.
	if config.History == "since" && config.HistorySince != nil && m.Received.Before(*config.HistorySince) {
		return false, true
	}
	if config.AddressScope == "addresses" {
		if !m.Facts.AddressFactsKnown || len(m.Facts.SourceSHA256) != 64 || strings.Trim(m.Facts.SourceSHA256, "abcdef0123456789") != "" {
			return false, false
		}
		found := false
		for _, a := range config.Addresses {
			if slices.Contains(m.Facts.Addresses, a) {
				found = true
			}
		}
		if !found {
			return false, true
		}
	}
	return true, true
}
func (s Store) EnsureDeliveryEvent(ctx context.Context, scope DeliveryScope, m DeliveryMessage) (DeliveryEvent, error) {
	var event DeliveryEvent
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return event, err
	}
	defer tx.Rollback()
	var seq int64
	err = tx.QueryRowContext(ctx, `SELECT committed_sequence FROM mail.webhook_subscription WHERE id=$1 AND version=$2 AND revoked_at IS NULL FOR UPDATE`, scope.Subscription.ID, scope.Subscription.Version).Scan(&seq)
	if errors.Is(err, sql.ErrNoRows) {
		return event, ErrMailAPIDenied
	}
	if err != nil {
		return event, err
	}
	raw, _ := json.Marshal(scope.Subscription.Configuration)
	var id string
	err = tx.QueryRowContext(ctx, `INSERT INTO mail.access_event(subscription_id,message_id,sequence,consent) VALUES($1,$2,$3,$4) ON CONFLICT(subscription_id,message_id) DO NOTHING RETURNING id`, scope.Subscription.ID, m.ID, seq+1, raw).Scan(&id)
	if err == nil {
		_, err = tx.ExecContext(ctx, `UPDATE mail.webhook_subscription SET committed_sequence=$2 WHERE id=$1`, scope.Subscription.ID, seq+1)
	} else if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	if err != nil {
		return event, err
	}
	if err = tx.Commit(); err != nil {
		return event, err
	}
	return s.DeliveryEvent(ctx, scope.Subscription.ID, m.ID, true)
}

const deliveryEventSelect = `SELECT e.id,e.sequence,e.consent,e.attempts,e.created_at,e.last_error,m.id,m.mailbox_id,m.received_at,m.facts FROM mail.access_event e JOIN mail.access_message m ON m.id=e.message_id`

func scanDeliveryEvent(row interface{ Scan(...any) error }) (DeliveryEvent, error) {
	var e DeliveryEvent
	var consent, facts []byte
	err := row.Scan(&e.ID, &e.Sequence, &consent, &e.Attempts, &e.Created, &e.LastError, &e.Message.ID, &e.Message.MailboxID, &e.Message.Received, &facts)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrMailAPIDenied
	}
	if err != nil {
		return e, err
	}
	if json.Unmarshal(consent, &e.Consent) != nil || json.Unmarshal(facts, &e.Message.Facts) != nil {
		return e, ErrSchemaMismatch
	}
	return e, nil
}
func (s Store) DeliveryEvent(ctx context.Context, sub, id string, byMessage bool) (DeliveryEvent, error) {
	if !anchorPattern.MatchString(sub) || !anchorPattern.MatchString(id) {
		return DeliveryEvent{}, ErrMailAPIDenied
	}
	key := "e.id"
	if byMessage {
		key = "e.message_id"
	}
	return scanDeliveryEvent(s.DB.QueryRowContext(ctx, deliveryEventSelect+` WHERE e.subscription_id=$1 AND `+key+`=$2`, sub, id))
}

type DeliveryPage struct {
	Items   []DeliveryEvent
	Next    string
	Resume  string
	Through int64
}
type deliveryCursor struct {
	Application  string `json:"application"`
	Owner        string `json:"owner"`
	Subscription string `json:"subscription"`
	Version      int64  `json:"version"`
	After        int64  `json:"after"`
	Through      int64  `json:"through"`
	Expires      int64  `json:"expires"`
}

func (s Store) DeliveryPage(ctx context.Context, scope DeliveryScope, cursor string, limit int) (DeliveryPage, error) {
	result := DeliveryPage{Items: []DeliveryEvent{}}
	key, _, err := s.DeliverySigningKeys(ctx, scope.Application.ID)
	if err != nil {
		return result, err
	}
	c := deliveryCursor{Application: scope.Application.ID, Owner: scope.Subscription.OwnerAnchor, Subscription: scope.Subscription.ID, Version: scope.Subscription.Version, Through: scope.Through, Expires: time.Now().Add(24 * time.Hour).Unix()}
	if cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil || len(raw) < sha256.Size {
			return result, ErrCursorExpired
		}
		payload, mac := raw[:len(raw)-32], raw[len(raw)-32:]
		h := hmac.New(sha256.New, key)
		h.Write(payload)
		if !hmac.Equal(mac, h.Sum(nil)) || access.Decode(payload, &c) != nil || c.Application != scope.Application.ID || c.Owner != scope.Subscription.OwnerAnchor || c.Subscription != scope.Subscription.ID || c.Version != scope.Subscription.Version || c.Expires < time.Now().Unix() || c.After < 0 {
			return result, ErrCursorExpired
		}
		if c.Through == 0 {
			c.Through = scope.Through
		}
		if c.Through < c.After || c.Through > scope.Through {
			return result, ErrCursorExpired
		}
	}
	if limit < 1 || limit > 10000 {
		return result, ErrMailAPIDenied
	}
	rows, err := s.DB.QueryContext(ctx, deliveryEventSelect+` WHERE e.subscription_id=$1 AND e.sequence>$2 AND e.sequence<=$3 ORDER BY e.sequence LIMIT $4`, scope.Subscription.ID, c.After, c.Through, limit+1)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		e, err := scanDeliveryEvent(rows)
		if err != nil {
			return result, err
		}
		result.Items = append(result.Items, e)
	}
	if err = rows.Err(); err != nil {
		return result, err
	}
	result.Through = c.Through
	if len(result.Items) > limit {
		result.Items = result.Items[:limit]
		c.After = result.Items[len(result.Items)-1].Sequence
		raw, _ := json.Marshal(c)
		h := hmac.New(sha256.New, key)
		h.Write(raw)
		result.Next = base64.RawURLEncoding.EncodeToString(append(raw, h.Sum(nil)...))
	} else {
		c.After = c.Through
		c.Through = 0
		c.Expires = time.Now().Add(24 * time.Hour).Unix()
		raw, _ := json.Marshal(c)
		h := hmac.New(sha256.New, key)
		h.Write(raw)
		result.Resume = base64.RawURLEncoding.EncodeToString(append(raw, h.Sum(nil)...))
	}
	return result, nil
}
func (s Store) DeliverySigningKeys(ctx context.Context, app string) (ed25519.PrivateKey, map[string]string, error) {
	var seed, old []byte
	var until sql.NullTime
	err := s.DB.QueryRowContext(ctx, `SELECT signing_seed,previous_signing_seed,previous_signing_until FROM mail.webhook_application WHERE id=$1 AND revoked_at IS NULL`, app).Scan(&seed, &old, &until)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrMailAPIDenied
	}
	if err != nil {
		return nil, nil, err
	}
	if len(seed) != 32 {
		return nil, nil, ErrSchemaMismatch
	}
	private := ed25519.NewKeyFromSeed(seed)
	keys := map[string]string{}
	pub := private.Public().(ed25519.PublicKey)
	keys[access.KeyID(pub)] = base64.RawURLEncoding.EncodeToString(pub)
	if until.Valid && until.Time.After(time.Now()) && len(old) == 32 {
		pub = ed25519.NewKeyFromSeed(old).Public().(ed25519.PublicKey)
		keys[access.KeyID(pub)] = base64.RawURLEncoding.EncodeToString(pub)
	}
	return private, keys, nil
}

// StoreDeliverySnapshot streams bounded chunks into a PostgreSQL large object.
// Quota, publication and the blob are committed together; interrupted streams
// roll back the large object as well as its row. No full MIME is held in RAM.
func (s Store) StoreDeliverySnapshot(ctx context.Context, app, message string, body io.Reader, limits access.Limits) error {
	if limits.Validate() != nil || !anchorPattern.MatchString(app) || !anchorPattern.MatchString(message) {
		return ErrMailAPIDenied
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var live bool
	err = tx.QueryRowContext(ctx, `SELECT true FROM mail.webhook_application WHERE id=$1 AND revoked_at IS NULL FOR UPDATE`, app).Scan(&live)
	if err != nil {
		return ErrMailAPIDenied
	}
	var exists bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.access_snapshot WHERE application_id=$1 AND message_id=$2 AND expires_at>clock_timestamp() AND content_oid IS NOT NULL)`, app, message).Scan(&exists)
	if err != nil {
		return err
	}
	if exists {
		return tx.Commit()
	}
	if _, err = tx.ExecContext(ctx, `SELECT lo_unlink(content_oid) FROM mail.access_snapshot WHERE application_id=$1 AND expires_at<=clock_timestamp()`, app); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE mail.access_snapshot SET content_oid=NULL WHERE application_id=$1 AND expires_at<=clock_timestamp()`, app); err != nil {
		return err
	}
	var used int64
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(sum(size_bytes),0) FROM mail.access_snapshot WHERE application_id=$1 AND content_oid IS NOT NULL`, app).Scan(&used); err != nil {
		return err
	}
	remaining := limits.SnapshotBytes - used
	if remaining <= 0 {
		return ErrSnapshotCapacity
	}
	var oid int64
	if err = tx.QueryRowContext(ctx, `SELECT lo_create(0)`).Scan(&oid); err != nil {
		return err
	}
	buffer := make([]byte, 64<<10)
	var size int64
	hash := sha256.New()
	for {
		n, e := body.Read(buffer)
		if n > 0 {
			if int64(n) > remaining-size {
				return ErrSnapshotCapacity
			}
			if _, err = tx.ExecContext(ctx, `SELECT lo_put($1::oid,$2,$3)`, oid, size, buffer[:n]); err != nil {
				return err
			}
			hash.Write(buffer[:n])
			size += int64(n)
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
		if err = ctx.Err(); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO mail.access_snapshot(application_id,message_id,content_oid,size_bytes,sha256,expires_at) VALUES($1,$2,$3::oid,$4,$5,clock_timestamp()+$6*interval '1 second') ON CONFLICT(application_id,message_id) DO UPDATE SET content_oid=excluded.content_oid,size_bytes=excluded.size_bytes,sha256=excluded.sha256,expires_at=excluded.expires_at`, app, message, oid, size, hex.EncodeToString(hash.Sum(nil)), limits.SnapshotSeconds)
	if err != nil {
		return err
	}
	return tx.Commit()
}

type snapshotReader struct {
	ctx               context.Context
	tx                *sql.Tx
	oid, size, offset int64
	hash              string
	closed            bool
	buffer            []byte
}

func (r *snapshotReader) Read(p []byte) (int, error) {
	if r.closed {
		return 0, os.ErrClosed
	}
	if len(p) == 0 {
		return 0, nil
	}
	if r.offset == r.size {
		return 0, io.EOF
	}
	n := int64(len(p))
	if n > 64<<10 {
		n = 64 << 10
	}
	if n > r.size-r.offset {
		n = r.size - r.offset
	}
	var b []byte
	if err := r.tx.QueryRowContext(r.ctx, `SELECT lo_get($1::oid,$2,$3::integer)`, r.oid, r.offset, n).Scan(&b); err != nil {
		return 0, err
	}
	if int64(len(b)) != n {
		return 0, io.ErrUnexpectedEOF
	}
	copy(p, b)
	r.offset += n
	return int(n), nil
}
func (r *snapshotReader) Close() error {
	if r.closed {
		return nil
	}
	r.closed = true
	return r.tx.Rollback()
}
func (s Store) OpenDeliverySnapshot(ctx context.Context, app, message string) (io.ReadCloser, int64, string, time.Time, error) {
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, 0, "", time.Time{}, err
	}
	r := &snapshotReader{ctx: ctx, tx: tx}
	var expires time.Time
	err = tx.QueryRowContext(ctx, `SELECT content_oid,size_bytes,sha256,expires_at FROM mail.access_snapshot WHERE application_id=$1 AND message_id=$2 AND expires_at>clock_timestamp() AND content_oid IS NOT NULL`, app, message).Scan(&r.oid, &r.size, &r.hash, &expires)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, sql.ErrNoRows) {
			err = os.ErrNotExist
		}
		return nil, 0, "", time.Time{}, err
	}
	return r, r.size, r.hash, expires, nil
}
func (s Store) ClaimDelivery(ctx context.Context, sub string) (DeliveryEvent, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return DeliveryEvent{}, err
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRowContext(ctx, `SELECT id FROM mail.access_event WHERE subscription_id=$1 AND acknowledged_at IS NULL AND stopped_at IS NULL AND next_attempt_at<=clock_timestamp() AND (lease_until IS NULL OR lease_until<clock_timestamp()) ORDER BY sequence FOR UPDATE SKIP LOCKED LIMIT 1`, sub).Scan(&id)
	if err != nil {
		return DeliveryEvent{}, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE mail.access_event SET lease_until=clock_timestamp()+interval '30 seconds',attempts=attempts+1 WHERE id=$1`, id)
	if err != nil {
		return DeliveryEvent{}, err
	}
	if err = tx.Commit(); err != nil {
		return DeliveryEvent{}, err
	}
	return s.DeliveryEvent(ctx, sub, id, false)
}
func (s Store) FinishDelivery(ctx context.Context, event DeliveryEvent, success bool, code string, limits access.Limits) error {
	if !slices.Contains([]string{"", "transport_failed", "receiver_failed", "authorization_changed", "content_unavailable", "capacity_exceeded"}, code) {
		return ErrMailAPIDenied
	}
	if success {
		_, err := s.DB.ExecContext(ctx, `UPDATE mail.access_event SET acknowledged_at=clock_timestamp(),lease_until=NULL,last_error=$2 WHERE id=$1`, event.ID, code)
		return err
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE mail.access_event SET lease_until=NULL,next_attempt_at=clock_timestamp()+$2*interval '1 second',last_error=$3,stopped_at=CASE WHEN retry_started_at<clock_timestamp()-$4*interval '1 second' THEN clock_timestamp() ELSE stopped_at END WHERE id=$1`, event.ID, int64(limits.RetryDelay(event.Attempts)/time.Second), code, limits.RetryStopSeconds)
	return err
}

func (s Store) DeliveryScanPosition(ctx context.Context, sub, folder string, validity uint64) (uint64, error) {
	var next uint64
	err := s.DB.QueryRowContext(ctx, `INSERT INTO mail.access_scan(subscription_id,mailbox_id,folder_guid,uidvalidity) SELECT id,mailbox_id,$2,$3 FROM mail.webhook_subscription WHERE id=$1 AND revoked_at IS NULL ON CONFLICT(subscription_id,folder_guid) DO UPDATE SET last_uid=CASE WHEN mail.access_scan.uidvalidity<>excluded.uidvalidity OR (NOT mail.access_scan.sweeping AND mail.access_scan.last_complete_at<clock_timestamp()-interval '5 minutes') THEN 0 ELSE mail.access_scan.last_uid END,sweeping=mail.access_scan.sweeping OR mail.access_scan.uidvalidity<>excluded.uidvalidity OR mail.access_scan.last_complete_at<clock_timestamp()-interval '5 minutes',uidvalidity=excluded.uidvalidity RETURNING last_uid+1`, sub, folder, validity).Scan(&next)
	return next, err
}
func (s Store) AdvanceDeliveryScan(ctx context.Context, sub, box, folder string, validity, last, next uint64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE mail.access_scan SET last_uid=$5::bigint,last_complete_at=CASE WHEN sweeping AND $5::bigint+1>=$6::bigint THEN clock_timestamp() ELSE last_complete_at END,sweeping=CASE WHEN $5::bigint+1>=$6::bigint THEN false ELSE sweeping END WHERE subscription_id=$1 AND mailbox_id=$2 AND folder_guid=$3 AND uidvalidity=$4`, sub, box, folder, validity, last, next)
	return err
}
func (s Store) DeliveryScanGap(ctx context.Context, sub, message string, known bool) error {
	if known {
		_, err := s.DB.ExecContext(ctx, `DELETE FROM mail.access_scan_gap WHERE subscription_id=$1 AND message_id=$2`, sub, message)
		return err
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO mail.access_scan_gap(subscription_id,message_id,code) VALUES($1,$2,'address_facts_unavailable') ON CONFLICT DO NOTHING`, sub, message)
	return err
}
func (s Store) DeliveryHasScanGap(ctx context.Context, sub string) (bool, error) {
	var gap bool
	err := s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.access_scan_gap WHERE subscription_id=$1)`, sub).Scan(&gap)
	return gap, err
}

func (s Store) CleanupDeliverySnapshots(ctx context.Context) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `WITH expired AS (SELECT x.application_id,x.message_id,x.content_oid FROM mail.access_snapshot x WHERE x.content_oid IS NOT NULL AND (x.expires_at<=clock_timestamp() OR NOT EXISTS(SELECT 1 FROM mail.access_event e JOIN mail.webhook_subscription s ON s.id=e.subscription_id JOIN mail.webhook_application a ON a.id=s.application_id WHERE e.message_id=x.message_id AND s.application_id=x.application_id AND s.revoked_at IS NULL AND a.revoked_at IS NULL)) FOR UPDATE) UPDATE mail.access_snapshot x SET content_oid=NULL FROM expired old WHERE x.application_id=old.application_id AND x.message_id=old.message_id RETURNING old.content_oid`)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err = tx.ExecContext(ctx, `SELECT lo_unlink($1::oid)`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type DeliveryCleanup struct {
	ID      string
	Version int64
	Revoked bool
}

func (s Store) DeliveryCleanups(ctx context.Context) ([]DeliveryCleanup, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,version,revoked_at IS NOT NULL FROM mail.webhook_subscription WHERE cleanup_state='pending' ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DeliveryCleanup{}
	for rows.Next() {
		var c DeliveryCleanup
		if err = rows.Scan(&c.ID, &c.Version, &c.Revoked); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
func (s Store) CompleteDeliveryCleanup(ctx context.Context, id string, version int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE mail.webhook_subscription SET cleanup_state='complete' WHERE id=$1 AND version=$2`, id, version)
	return err
}
func (s Store) RetryDelivery(ctx context.Context, owner, sub string, version int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var ok bool
	err = tx.QueryRowContext(ctx, `SELECT true FROM mail.webhook_subscription WHERE id=$1 AND owner_anchor=$2 AND version=$3 AND revoked_at IS NULL FOR SHARE`, sub, owner, version).Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrMailAPIDenied
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE mail.access_event SET stopped_at=NULL,acknowledged_at=NULL,next_attempt_at=clock_timestamp(),retry_started_at=clock_timestamp() WHERE subscription_id=$1 AND (acknowledged_at IS NULL OR last_error='capacity_exceeded')`, sub)
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (s Store) DescribeDelivery(ctx context.Context, sub *WebhookSubscription) error {
	if err := s.DB.QueryRowContext(ctx, `SELECT scan_status,scan_error,cleanup_state FROM mail.webhook_subscription WHERE id=$1`, sub.ID).Scan(&sub.BackfillStatus, &sub.BackfillError, &sub.CleanupStatus); err != nil {
		return err
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE acknowledged_at IS NULL),count(*) FILTER(WHERE stopped_at IS NOT NULL),COALESCE((array_agg(last_error ORDER BY sequence DESC) FILTER(WHERE last_error<>''))[1],'') FROM mail.access_event WHERE subscription_id=$1`, sub.ID).Scan(&sub.PendingEvents, &sub.StoppedEvents, &sub.DeliveryError); err != nil {
		return err
	}
	if !sub.Revoked {
		if sub.BackfillStatus == "needs_boundary" {
			sub.DeliveryStatus = "needs_boundary"
		} else {
			sub.DeliveryStatus = "active"
		}
	}
	return nil
}

func (s Store) ExpireDeliveryRetries(ctx context.Context, seconds int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE mail.access_event SET stopped_at=clock_timestamp(),last_error=CASE WHEN last_error='' THEN 'retry_window_expired' ELSE last_error END WHERE acknowledged_at IS NULL AND stopped_at IS NULL AND retry_started_at<clock_timestamp()-$1*interval '1 second' AND (lease_until IS NULL OR lease_until<clock_timestamp())`, seconds)
	return err
}
func (s Store) DeliverySnapshotState(ctx context.Context, app, message string) (string, *time.Time, error) {
	var expires time.Time
	var present bool
	err := s.DB.QueryRowContext(ctx, `SELECT expires_at,content_oid IS NOT NULL AND expires_at>clock_timestamp() FROM mail.access_snapshot WHERE application_id=$1 AND message_id=$2`, app, message).Scan(&expires, &present)
	if errors.Is(err, sql.ErrNoRows) {
		return "pending_fetch", nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	state := "expired"
	if present {
		state = "available"
	}
	return state, &expires, nil
}

// Include previously observed (including currently expunged) deliveries in a
// new-only baseline so cached old events cannot become newly authorized merely
// because they disappeared from the live Maildir before consent.
func (s Store) DeliveryKnownGUIDs(ctx context.Context, box string) ([]string, error) {
	if !anchorPattern.MatchString(box) {
		return nil, ErrMailAPIDenied
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT backend_guid FROM mail.access_message WHERE mailbox_id=$1`, box)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var guid string
		if err = rows.Scan(&guid); err != nil {
			return nil, err
		}
		out = append(out, guid)
	}
	return out, rows.Err()
}
