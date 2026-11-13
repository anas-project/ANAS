package ledger

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/anas-project/ANAS/modules/mail/access"
	"github.com/jackc/pgx/v5"
)

type MailReceipt struct {
	Event                   access.Event
	LedgerID, Status, Error string
	Attempts                int
	Received                time.Time
}
type MailSource struct {
	ProviderID, MessageID, MaterialID, SHA256 string
	Size                                      int64
	SavedAt                                   time.Time
}

func enqueueMail(ctx context.Context, tx pgx.Tx, e access.Event) error {
	if e.Validate() != nil {
		return ErrInvalid
	}
	raw, err := json.Marshal(e)
	if err != nil {
		return ErrInvalid
	}
	var owner string
	err = tx.QueryRow(ctx, `SELECT b.ledger_id FROM bk_mail_binding b JOIN bk_ledger l ON l.id=b.ledger_id WHERE b.provider_id=$1 AND b.application_id=$2 AND b.identity_domain=$3 AND b.owner_anchor=$4 AND l.subject=$4 FOR SHARE OF b,l`, e.ProviderID, e.ApplicationID, e.IdentityDomain, e.OwnerAnchor).Scan(&owner)
	if err != nil {
		return authenticationError(err)
	}
	result, err := tx.Exec(ctx, `INSERT INTO bk_mail_inbox(provider_id,event_id,application_id,identity_domain,owner_anchor,ledger_id,subscription_id,message_id,authorization_version,sequence,payload) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) ON CONFLICT(provider_id,event_id) DO UPDATE SET payload=CASE WHEN bk_mail_inbox.authorization_version<=excluded.authorization_version THEN excluded.payload ELSE bk_mail_inbox.payload END,authorization_version=GREATEST(bk_mail_inbox.authorization_version,excluded.authorization_version) WHERE bk_mail_inbox.application_id=excluded.application_id AND bk_mail_inbox.identity_domain=excluded.identity_domain AND bk_mail_inbox.owner_anchor=excluded.owner_anchor AND bk_mail_inbox.ledger_id=excluded.ledger_id AND bk_mail_inbox.message_id=excluded.message_id AND bk_mail_inbox.subscription_id=excluded.subscription_id AND bk_mail_inbox.sequence=excluded.sequence`, e.ProviderID, e.EventID, e.ApplicationID, e.IdentityDomain, e.OwnerAnchor, owner, e.SubscriptionID, e.MessageID, e.AuthorizationVersion, e.Sequence, raw)
	if err != nil {
		return storageError(err)
	}
	if result.RowsAffected() != 1 {
		return ErrUnauthorized
	}
	return nil
}
func (s *Store) EnqueueMail(ctx context.Context, e access.Event) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return storageError(err)
	}
	defer tx.Rollback(ctx)
	if err = enqueueMail(ctx, tx, e); err != nil {
		return err
	}
	return storageError(tx.Commit(ctx))
}
func (s *Store) MailBindings(ctx context.Context) ([]MailBinding, error) {
	rows, err := s.pool.Query(ctx, `SELECT provider_id,application_id,identity_domain,owner_anchor FROM bk_mail_binding ORDER BY provider_id,application_id,owner_anchor`)
	if err != nil {
		return nil, storageError(err)
	}
	defer rows.Close()
	out := []MailBinding{}
	for rows.Next() {
		var b MailBinding
		if err = rows.Scan(&b.ProviderID, &b.ApplicationID, &b.IdentityDomain, &b.OwnerAnchor); err != nil {
			return nil, storageError(err)
		}
		out = append(out, b)
	}
	return out, storageError(rows.Err())
}
func (s *Store) MailProgress(ctx context.Context, b MailBinding, sub string, version int64) (string, int64, error) {
	var cursor string
	var through int64
	err := s.pool.QueryRow(ctx, `SELECT cursor,through_sequence FROM bk_mail_progress WHERE provider_id=$1 AND application_id=$2 AND subscription_id=$3 AND authorization_version=$4 AND owner_anchor=$5`, b.ProviderID, b.ApplicationID, sub, version, b.OwnerAnchor).Scan(&cursor, &through)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, nil
	}
	return cursor, through, storageError(err)
}

// EnqueueMailPage commits the traversal cursor together with a durable receipt
// for every item. Neither an empty page nor webhook ACK means originals saved.
func (s *Store) EnqueueMailPage(ctx context.Context, b MailBinding, sub string, version int64, items []access.Event, cursor string, through int64) error {
	if !ValidMailID(sub) || version < 1 || through < 0 {
		return ErrInvalid
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return storageError(err)
	}
	defer tx.Rollback(ctx)
	for _, e := range items {
		if e.ProviderID != b.ProviderID || e.ApplicationID != b.ApplicationID || e.IdentityDomain != b.IdentityDomain || e.OwnerAnchor != b.OwnerAnchor || e.SubscriptionID != sub || e.AuthorizationVersion != version || e.Sequence > through {
			return ErrUnauthorized
		}
		if err = enqueueMail(ctx, tx, e); err != nil {
			return err
		}
	}
	r, err := tx.Exec(ctx, `INSERT INTO bk_mail_progress(provider_id,application_id,subscription_id,ledger_id,owner_anchor,authorization_version,cursor,through_sequence) SELECT $1,$2,$3,ledger_id,$4,$5,$6,$7 FROM bk_mail_binding WHERE provider_id=$1 AND application_id=$2 AND owner_anchor=$4 AND identity_domain=$8 ON CONFLICT(provider_id,application_id,subscription_id) DO UPDATE SET authorization_version=excluded.authorization_version,cursor=excluded.cursor,through_sequence=excluded.through_sequence WHERE bk_mail_progress.ledger_id=excluded.ledger_id AND bk_mail_progress.owner_anchor=excluded.owner_anchor`, b.ProviderID, b.ApplicationID, sub, b.OwnerAnchor, version, cursor, through, b.IdentityDomain)
	if err != nil {
		return storageError(err)
	}
	if r.RowsAffected() != 1 {
		return ErrUnauthorized
	}
	return storageError(tx.Commit(ctx))
}
func (s *Store) ResetMailProgress(ctx context.Context, b MailBinding, sub string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM bk_mail_progress WHERE provider_id=$1 AND application_id=$2 AND owner_anchor=$3 AND subscription_id=$4`, b.ProviderID, b.ApplicationID, b.OwnerAnchor, sub)
	return storageError(err)
}
func (s *Store) ClaimMail(ctx context.Context) (MailReceipt, error) {
	if _, err := s.pool.Exec(ctx, `UPDATE bk_mail_inbox SET status='stopped',last_error='retry_window_elapsed',lease_until=NULL WHERE saved_at IS NULL AND status IN ('pending','retry') AND retry_started_at <= now()-$1*interval '1 second' AND (lease_until IS NULL OR lease_until<now())`, access.DefaultLimits().RetryStopSeconds); err != nil {
		return MailReceipt{}, storageError(err)
	}
	var r MailReceipt
	var raw []byte
	err := s.pool.QueryRow(ctx, `UPDATE bk_mail_inbox SET attempts=attempts+1,lease_until=now()+interval '2 minutes' WHERE (provider_id,event_id)=(SELECT provider_id,event_id FROM bk_mail_inbox WHERE saved_at IS NULL AND status IN ('pending','retry') AND next_attempt_at<=now() AND (lease_until IS NULL OR lease_until<now()) ORDER BY received_at FOR UPDATE SKIP LOCKED LIMIT 1) RETURNING payload,ledger_id,status,last_error,attempts,received_at`).Scan(&raw, &r.LedgerID, &r.Status, &r.Error, &r.Attempts, &r.Received)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	if err != nil {
		return r, storageError(err)
	}
	if access.Decode(raw, &r.Event) != nil {
		return r, ErrInvalid
	}
	return r, nil
}
func (s *Store) FinishMail(ctx context.Context, r MailReceipt, code string) error {
	if code == "" {
		_, err := s.pool.Exec(ctx, `UPDATE bk_mail_inbox SET status='saved',saved_at=now(),last_error='',lease_until=NULL WHERE provider_id=$1 AND event_id=$2`, r.Event.ProviderID, r.Event.EventID)
		return storageError(err)
	}
	l := access.DefaultLimits()
	status := "retry"
	if code == "authorization_denied" || code == "raw_not_authorized" {
		status = "blocked"
	}
	_, err := s.pool.Exec(ctx, `UPDATE bk_mail_inbox SET status=$3,last_error=$4,lease_until=NULL,next_attempt_at=now()+$5*interval '1 second' WHERE provider_id=$1 AND event_id=$2`, r.Event.ProviderID, r.Event.EventID, status, code, int64(l.RetryDelay(r.Attempts)/time.Second))
	return storageError(err)
}
func (s *Store) MailSourceExists(ctx context.Context, owner, provider, message string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM bk_mail_source WHERE ledger_id=$1 AND provider_id=$2 AND message_id=$3)`, owner, provider, message).Scan(&ok)
	return ok, storageError(err)
}
func (s *Store) SaveMailSource(ctx context.Context, r MailReceipt, raw io.Reader, max int64, label string) error {
	if max < 1 {
		return ErrInvalid
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return storageError(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, r.LedgerID+"/"+r.Event.ProviderID+"/"+r.Event.MessageID); err != nil {
		return storageError(err)
	}
	var ok bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM bk_mail_binding WHERE ledger_id=$1 AND provider_id=$2 AND application_id=$3 AND identity_domain=$4 AND owner_anchor=$5)`, r.LedgerID, r.Event.ProviderID, r.Event.ApplicationID, r.Event.IdentityDomain, r.Event.OwnerAnchor).Scan(&ok)
	if err != nil {
		return storageError(err)
	}
	if !ok {
		return ErrUnauthorized
	}
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM bk_mail_source WHERE ledger_id=$1 AND provider_id=$2 AND message_id=$3)`, r.LedgerID, r.Event.ProviderID, r.Event.MessageID).Scan(&ok)
	if err != nil {
		return storageError(err)
	}
	if ok {
		return storageError(tx.Commit(ctx))
	}
	objects := tx.LargeObjects()
	oid, err := objects.Create(ctx, 0)
	if err != nil {
		return storageError(err)
	}
	object, err := objects.Open(ctx, oid, pgx.LargeObjectModeWrite)
	if err != nil {
		return storageError(err)
	}
	hash := sha256.New()
	size, err := io.CopyBuffer(io.MultiWriter(object, hash), io.LimitReader(raw, max+1), make([]byte, 64<<10))
	closeErr := object.Close()
	if err != nil {
		return storageError(err)
	}
	if closeErr != nil {
		return storageError(closeErr)
	}
	if size > max {
		return ErrTooLarge
	}
	// The message copy is one material, regardless of overlapping subscriptions.
	id := NewID()
	material := Material{ID: id, Origin: "mail", MailboxID: r.Event.MailboxID, MailboxAlias: label, Name: r.Event.MessageID + ".eml", MediaType: "message/rfc822", SourceLocator: "anas-mail:" + r.Event.ProviderID + "/" + r.Event.MailboxID + "/" + r.Event.MessageID}
	if err = material.Validate(); err != nil {
		return err
	}
	meta, _ := json.Marshal(material)
	_, err = tx.Exec(ctx, `INSERT INTO bk_material(ledger_id,id,metadata) VALUES($1,$2,$3)`, r.LedgerID, id, meta)
	if err != nil {
		return storageError(err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO bk_mail_source(ledger_id,provider_id,message_id,material_id,content_oid,size_bytes,sha256) VALUES($1,$2,$3,$4,$5,$6,$7)`, r.LedgerID, r.Event.ProviderID, r.Event.MessageID, id, oid, size, hex.EncodeToString(hash.Sum(nil)))
	if err != nil {
		return storageError(err)
	}
	return storageError(tx.Commit(ctx))
}

type mailSourceReader struct {
	tx     pgx.Tx
	object *pgx.LargeObject
	ctx    context.Context
	closed bool
}

func (r *mailSourceReader) Read(p []byte) (int, error) { return r.object.Read(p) }
func (r *mailSourceReader) Close() error {
	if r.closed {
		return nil
	}
	r.closed = true
	_ = r.object.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return r.tx.Rollback(ctx)
}
func (s *Store) OpenMailSource(ctx context.Context, owner, provider, message string) (io.ReadCloser, MailSource, error) {
	var info MailSource
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, info, storageError(err)
	}
	var oid uint32
	err = tx.QueryRow(ctx, `SELECT provider_id,message_id,material_id,content_oid,size_bytes,sha256,saved_at FROM bk_mail_source WHERE ledger_id=$1 AND provider_id=$2 AND message_id=$3`, owner, provider, message).Scan(&info.ProviderID, &info.MessageID, &info.MaterialID, &oid, &info.Size, &info.SHA256, &info.SavedAt)
	if err != nil {
		tx.Rollback(ctx)
		return nil, info, authenticationError(err)
	}
	objects := tx.LargeObjects()
	object, err := objects.Open(ctx, oid, pgx.LargeObjectModeRead)
	if err != nil {
		tx.Rollback(ctx)
		return nil, info, storageError(err)
	}
	hash := sha256.New()
	size, err := io.CopyBuffer(hash, object, make([]byte, 64<<10))
	if err != nil || size != info.Size || hex.EncodeToString(hash.Sum(nil)) != info.SHA256 {
		object.Close()
		tx.Rollback(ctx)
		return nil, info, ErrInvalid
	}
	if _, err = object.Seek(0, io.SeekStart); err != nil {
		object.Close()
		tx.Rollback(ctx)
		return nil, info, storageError(err)
	}
	return &mailSourceReader{tx: tx, object: object, ctx: ctx}, info, nil
}
func (s *Store) MailReceipts(ctx context.Context, owner string) ([]MailReceipt, error) {
	rows, err := s.pool.Query(ctx, `SELECT payload,status,last_error,attempts,received_at FROM bk_mail_inbox WHERE ledger_id=$1 ORDER BY received_at DESC LIMIT 200`, owner)
	if err != nil {
		return nil, storageError(err)
	}
	defer rows.Close()
	out := []MailReceipt{}
	for rows.Next() {
		var r MailReceipt
		var raw []byte
		if err = rows.Scan(&raw, &r.Status, &r.Error, &r.Attempts, &r.Received); err != nil {
			return nil, storageError(err)
		}
		if access.Decode(raw, &r.Event) != nil {
			return nil, ErrInvalid
		}
		r.LedgerID = owner
		out = append(out, r)
	}
	return out, storageError(rows.Err())
}
func (s *Store) RetryMail(ctx context.Context, owner, provider, event string) error {
	result, err := s.pool.Exec(ctx, `UPDATE bk_mail_inbox SET status='pending',last_error='',next_attempt_at=now(),retry_started_at=now(),lease_until=NULL WHERE ledger_id=$1 AND provider_id=$2 AND event_id=$3 AND saved_at IS NULL`, owner, provider, event)
	if err != nil {
		return storageError(err)
	}
	if result.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}
