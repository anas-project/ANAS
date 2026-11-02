package ledger

import (
	"context"
	"regexp"
	"time"
)

var mailIDPattern = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)

func ValidMailID(id string) bool { return mailIDPattern.MatchString(id) }

type MailBinding struct {
	ProviderID     string `json:"provider_id"`
	ApplicationID  string `json:"application_id"`
	IdentityDomain string `json:"identity_domain"`
	OwnerAnchor    string `json:"owner_anchor"`
}

func (s *Store) BeginMailFlow(ctx context.Context, token string, b MailBinding) (string, error) {
	if !secretValid(token) || !ValidMailID(b.ProviderID) || !ValidMailID(b.ApplicationID) || !ValidMailID(b.OwnerAnchor) || b.IdentityDomain == "" {
		return "", ErrUnauthorized
	}
	state := Secret()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", storageError(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `DELETE FROM bk_mail_flow WHERE expires_at<=now()`); err != nil {
		return "", storageError(err)
	}
	result, err := tx.Exec(ctx, `INSERT INTO bk_mail_flow SELECT $1,s.token_hash,$3,$4,$5,$6 FROM bk_session s JOIN bk_ledger l ON l.id=s.ledger_id WHERE s.token_hash=$2 AND s.expires_at>now() AND l.subject=$7`, digest(state), digest(token), b.ProviderID, b.ApplicationID, b.IdentityDomain, time.Now().Add(5*time.Minute), b.OwnerAnchor)
	if err != nil {
		return "", storageError(err)
	}
	if result.RowsAffected() != 1 {
		return "", ErrUnauthorized
	}
	return state, storageError(tx.Commit(ctx))
}
func (s *Store) CompleteMailFlow(ctx context.Context, token, state string, b MailBinding) error {
	if !secretValid(token) || !secretValid(state) {
		return ErrUnauthorized
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return storageError(err)
	}
	defer tx.Rollback(ctx)
	// A callback remains bound to the original session, even if another account
	// with a valid session opens it. Logout deletes pending flows through the FK.
	var owner string
	err = tx.QueryRow(ctx, `DELETE FROM bk_mail_flow f USING bk_session s,bk_ledger l WHERE f.state_hash=$1 AND f.session_hash=$2 AND f.provider_id=$3 AND f.application_id=$4 AND f.identity_domain=$5 AND f.expires_at>now() AND s.token_hash=f.session_hash AND s.expires_at>now() AND l.id=s.ledger_id AND l.subject=$6 RETURNING l.id`, digest(state), digest(token), b.ProviderID, b.ApplicationID, b.IdentityDomain, b.OwnerAnchor).Scan(&owner)
	if err != nil {
		return authenticationError(err)
	}
	result, err := tx.Exec(ctx, `INSERT INTO bk_mail_binding VALUES($1,$2,$3,$4,$5) ON CONFLICT(provider_id,application_id,identity_domain,owner_anchor) DO UPDATE SET ledger_id=EXCLUDED.ledger_id WHERE bk_mail_binding.ledger_id=EXCLUDED.ledger_id`, b.ProviderID, b.ApplicationID, b.IdentityDomain, b.OwnerAnchor, owner)
	if err != nil {
		return storageError(err)
	}
	if result.RowsAffected() != 1 {
		return ErrUnauthorized
	}
	return storageError(tx.Commit(ctx))
}
