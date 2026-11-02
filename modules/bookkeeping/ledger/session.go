package ledger

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"
)

var ErrUnauthorized = errors.New("bookkeeping authentication required")

type Flow struct {
	State, Browser, Nonce, Verifier string
	Expires                         time.Time
}
type Authentication struct {
	Issuer, Subject, SID string
	IssuedAt, Expires    time.Time
}
type Session struct {
	LedgerID string    `json:"ledger_id"`
	Issuer   string    `json:"issuer"`
	Subject  string    `json:"subject"`
	Expires  time.Time `json:"expires_at"`
}
type Logout struct {
	Issuer, JTI, Subject, SID string
	IssuedAt                  time.Time
}

func Secret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func secretValid(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}
func digest(s string) string    { sum := sha256.Sum256([]byte(s)); return hex.EncodeToString(sum[:]) }
func CSRF(secret string) string { return digest("bookkeeping-csrf:" + secret) }

func (s *Store) BeginFlow(ctx context.Context) (Flow, error) {
	f := Flow{State: Secret(), Browser: Secret(), Nonce: Secret(), Verifier: Secret(), Expires: time.Now().Add(5 * time.Minute)}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Flow{}, storageError(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `DELETE FROM bk_flow WHERE expires_at<=now()`); err != nil {
		return Flow{}, storageError(err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO bk_flow VALUES ($1,$2,$3,$4,$5)`, digest(f.State), digest(f.Browser), f.Nonce, f.Verifier, f.Expires)
	if err != nil {
		return Flow{}, storageError(err)
	}
	return f, storageError(tx.Commit(ctx))
}
func (s *Store) ConsumeFlow(ctx context.Context, state, browser string) (Flow, error) {
	f := Flow{State: state, Browser: browser}
	if !secretValid(state) || !secretValid(browser) {
		return Flow{}, ErrUnauthorized
	}
	err := s.pool.QueryRow(ctx, `DELETE FROM bk_flow WHERE state_hash=$1 AND browser_hash=$2 AND expires_at>now() RETURNING nonce,verifier,expires_at`, digest(state), digest(browser)).Scan(&f.Nonce, &f.Verifier, &f.Expires)
	if err != nil {
		return Flow{}, authenticationError(err)
	}
	return f, nil
}
func authenticationError(err error) error {
	result := storageError(err)
	if errors.Is(result, ErrNotFound) {
		return ErrUnauthorized
	}
	return result
}

// CreateSession accepts only an identity already verified by the OIDC adapter.
// An issuer lock serializes login admission with logout, including late callbacks.
func (s *Store) CreateSession(ctx context.Context, a Authentication) (string, Session, error) {
	var out Session
	if a.Issuer == "" || a.Subject == "" || !textValid(a.Issuer, 2048) || !textValid(a.Subject, 256) || !textValid(a.SID, 1024) || a.IssuedAt.IsZero() || a.IssuedAt.After(time.Now().Add(30*time.Second)) || !a.Expires.After(time.Now()) || !a.Expires.After(a.IssuedAt) {
		return "", out, ErrUnauthorized
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", out, storageError(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, a.Issuer); err != nil {
		return "", out, storageError(err)
	}
	var revoked bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM bk_logout WHERE issuer=$1 AND (subject='' OR subject=$2) AND (sid='' OR sid=$3) AND issued_at >= $4 AND expires_at>now())`, a.Issuer, a.Subject, a.SID, a.IssuedAt).Scan(&revoked)
	if err != nil {
		return "", out, storageError(err)
	}
	if revoked {
		return "", out, ErrUnauthorized
	}
	err = tx.QueryRow(ctx, `INSERT INTO bk_ledger VALUES ($1,$2,$3) ON CONFLICT(issuer,subject) DO UPDATE SET subject=EXCLUDED.subject RETURNING id`, NewID(), a.Issuer, a.Subject).Scan(&out.LedgerID)
	if err != nil {
		return "", out, storageError(err)
	}
	out.Issuer = a.Issuer
	out.Subject = a.Subject
	out.Expires = a.Expires
	if cap := time.Now().Add(time.Hour); out.Expires.After(cap) {
		out.Expires = cap
	}
	token := Secret()
	if _, err = tx.Exec(ctx, `DELETE FROM bk_session WHERE expires_at<=now()`); err != nil {
		return "", Session{}, storageError(err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO bk_session(token_hash,ledger_id,sid,authenticated_at,expires_at) VALUES ($1,$2,$3,$4,$5)`, digest(token), out.LedgerID, a.SID, a.IssuedAt, out.Expires)
	if err != nil {
		return "", Session{}, storageError(err)
	}
	if err = tx.Commit(ctx); err != nil {
		return "", Session{}, storageError(err)
	}
	return token, out, nil
}
func (s *Store) CurrentSession(ctx context.Context, token string) (Session, error) {
	var out Session
	if !secretValid(token) {
		return out, ErrUnauthorized
	}
	err := s.pool.QueryRow(ctx, `SELECT l.id,l.issuer,l.subject,s.expires_at FROM bk_session s JOIN bk_ledger l ON l.id=s.ledger_id WHERE token_hash=$1 AND expires_at>now()`, digest(token)).Scan(&out.LedgerID, &out.Issuer, &out.Subject, &out.Expires)
	return out, authenticationError(err)
}
func (s *Store) RevokeSession(ctx context.Context, token string) error {
	if !secretValid(token) {
		return ErrUnauthorized
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM bk_session WHERE token_hash=$1`, digest(token))
	return storageError(err)
}
func (s *Store) ApplyLogout(ctx context.Context, l Logout) error {
	now := time.Now()
	if l.Issuer == "" || l.JTI == "" || (l.Subject == "" && l.SID == "") || !textValid(l.JTI, 256) || !textValid(l.Issuer, 2048) || !textValid(l.Subject, 256) || !textValid(l.SID, 1024) || l.IssuedAt.Before(now.Add(-5*time.Minute)) || l.IssuedAt.After(now.Add(30*time.Second)) {
		return ErrUnauthorized
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return storageError(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, l.Issuer); err != nil {
		return storageError(err)
	}
	if _, err = tx.Exec(ctx, `DELETE FROM bk_logout WHERE expires_at<=now()`); err != nil {
		return storageError(err)
	}
	tag, err := tx.Exec(ctx, `INSERT INTO bk_logout VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, l.Issuer, l.JTI, l.Subject, l.SID, l.IssuedAt, now.Add(10*time.Minute))
	if err != nil {
		return storageError(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrUnauthorized
	}
	_, err = tx.Exec(ctx, `DELETE FROM bk_session s USING bk_ledger l WHERE s.ledger_id=l.id AND l.issuer=$1 AND ($2='' OR l.subject=$2) AND ($3='' OR s.sid=$3) AND s.authenticated_at<=$4`, l.Issuer, l.Subject, l.SID, l.IssuedAt)
	if err != nil {
		return storageError(err)
	}
	return storageError(tx.Commit(ctx))
}
