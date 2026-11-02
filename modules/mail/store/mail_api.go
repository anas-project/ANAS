package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	ErrMailAPIDenied   = errors.New("mail API access denied")
	ErrMailAPIConflict = errors.New("mail API application registration conflicts")
	apiInstance        = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$`)
	apiChallenge       = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	apiVerifier        = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)
)

type APIApplication struct {
	ID          string `json:"id"`
	InstanceKey string `json:"instance_key"`
	DisplayName string `json:"display_name"`
	RedirectURI string `json:"redirect_uri"`
	Revoked     bool   `json:"revoked"`
}
type APIRegistration struct {
	Application APIApplication `json:"application"`
	Secret      string         `json:"application_secret,omitempty"`
	Created     bool           `json:"created"`
}
type APIGrant struct {
	ID            string    `json:"id"`
	ApplicationID string    `json:"application_id"`
	OwnerAnchor   string    `json:"owner_anchor"`
	MailboxID     string    `json:"mailbox_id"`
	Scope         string    `json:"scope"`
	Epoch         int64     `json:"-"`
	Created       time.Time `json:"created_at"`
	Revoked       bool      `json:"revoked"`
}
type APICode struct {
	Code    string    `json:"code"`
	Expires time.Time `json:"expires_at"`
}
type APIToken struct {
	AccessToken string    `json:"access_token"`
	TokenType   string    `json:"token_type"`
	Grant       APIGrant  `json:"grant"`
	Expires     time.Time `json:"expires_at"`
}

// Keep accidental formatted logging from exposing one-time credentials.
func (APIRegistration) String() string   { return "[private mail API registration]" }
func (APIRegistration) GoString() string { return "[private mail API registration]" }
func (APICode) String() string           { return "[private mail API code]" }
func (APICode) GoString() string         { return "[private mail API code]" }
func (APIToken) String() string          { return "[private mail API token]" }
func (APIToken) GoString() string        { return "[private mail API token]" }

func validAPIRedirect(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && u.Path != "" && len(raw) <= 2048 && !strings.ContainsAny(raw, "\x00\r\n")
}

// RegisterAPIApplication is a trusted installation operation, never a public
// browser endpoint. Retry returns metadata only, not the original secret.
func (s Store) RegisterAPIApplication(ctx context.Context, instance, name, redirect string) (APIRegistration, error) {
	if !apiInstance.MatchString(instance) || name == "" || strings.TrimSpace(name) != name || len(name) > 100 || strings.ContainsAny(name, "\x00\r\n") || !validAPIRedirect(redirect) {
		return APIRegistration{}, ErrMailAPIDenied
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return APIRegistration{}, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "anas-mail-api-app:"+instance); err != nil {
		return APIRegistration{}, err
	}
	var out APIRegistration
	err = tx.QueryRowContext(ctx, `SELECT id,instance_key,display_name,redirect_uri,revoked_at IS NOT NULL FROM mail.api_application WHERE instance_key=$1`, instance).Scan(&out.Application.ID, &out.Application.InstanceKey, &out.Application.DisplayName, &out.Application.RedirectURI, &out.Application.Revoked)
	if err == nil {
		if out.Application.DisplayName != name || out.Application.RedirectURI != redirect || out.Application.Revoked {
			return APIRegistration{}, ErrMailAPIConflict
		}
		return out, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return APIRegistration{}, err
	}
	id, err := mailboxID()
	if err != nil {
		return APIRegistration{}, err
	}
	secret, hash, err := protocolSecret("map_")
	if err != nil {
		return APIRegistration{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO mail.api_application(id,instance_key,display_name,redirect_uri,secret_hash) VALUES($1,$2,$3,$4,$5)`, id, instance, name, redirect, hash); err != nil {
		return APIRegistration{}, err
	}
	out = APIRegistration{Application: APIApplication{ID: id, InstanceKey: instance, DisplayName: name, RedirectURI: redirect}, Secret: secret, Created: true}
	return out, tx.Commit()
}
func (s Store) APIApplication(ctx context.Context, id string) (APIApplication, error) {
	if !anchorPattern.MatchString(id) {
		return APIApplication{}, ErrMailAPIDenied
	}
	var out APIApplication
	err := s.DB.QueryRowContext(ctx, `SELECT id,instance_key,display_name,redirect_uri,revoked_at IS NOT NULL FROM mail.api_application WHERE id=$1 AND revoked_at IS NULL`, id).Scan(&out.ID, &out.InstanceKey, &out.DisplayName, &out.RedirectURI, &out.Revoked)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrMailAPIDenied
	}
	return out, err
}

// RevokeAPIApplication is an authenticated installation teardown operation.
func (s Store) RevokeAPIApplication(ctx context.Context, id string) error {
	if !anchorPattern.MatchString(id) {
		return ErrMailAPIDenied
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var found string
	err = tx.QueryRowContext(ctx, `UPDATE mail.api_application SET revoked_at=COALESCE(revoked_at,clock_timestamp()) WHERE id=$1 RETURNING id`, id).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrMailAPIDenied
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE mail.api_grant SET revoked_at=COALESCE(revoked_at,clock_timestamp()) WHERE application_id=$1 AND revoked_at IS NULL`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// AuthorizeAPIApplication consumes a server-verified, freshly rechecked mailbox
// grant. The session is used to authorize consent, never as the grant lifetime.
func (s Store) AuthorizeAPIApplication(ctx context.Context, g MailboxGrant, app, redirect, challenge string) (APICode, error) {
	if !validGrant(g) || !anchorPattern.MatchString(app) || !validAPIRedirect(redirect) || !apiChallenge.MatchString(challenge) {
		return APICode{}, ErrMailAPIDenied
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return APICode{}, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "anas-mail-owner:"+g.OwnerAnchor); err != nil {
		return APICode{}, err
	}
	var matched bool
	err = tx.QueryRowContext(ctx, `SELECT true FROM mail.api_application WHERE id=$1 AND redirect_uri=$2 AND revoked_at IS NULL FOR SHARE`, app, redirect).Scan(&matched)
	if errors.Is(err, sql.ErrNoRows) {
		return APICode{}, ErrMailAPIDenied
	}
	if err != nil {
		return APICode{}, err
	}
	err = tx.QueryRowContext(ctx, `SELECT true FROM mail.web_session s JOIN mail.person p ON p.anchor=s.owner_anchor
 JOIN mail.mailbox m ON m.owner_anchor=p.anchor JOIN mail.mailbox_projection x ON x.mailbox_id=m.id
 JOIN mail.address a ON a.mailbox_id=m.id AND a.is_default AND a.state='active'
 WHERE s.id=$1 AND p.anchor=$2 AND m.id=$3 AND s.iam_issuer=$4 AND m.authorization_epoch=$5
 AND s.revoked_at IS NULL AND s.expires_at>clock_timestamp() AND p.directory_state='enabled' AND m.state='active'
 AND x.applied_revision=x.revision AND x.authorization_epoch=m.authorization_epoch FOR SHARE OF s,p,m,x,a`, g.SessionID, g.OwnerAnchor, g.MailboxID, g.Issuer, g.AuthorizationEpoch).Scan(&matched)
	if errors.Is(err, sql.ErrNoRows) {
		return APICode{}, ErrMailAPIDenied
	}
	if err != nil {
		return APICode{}, err
	}
	id, err := mailboxID()
	if err != nil {
		return APICode{}, err
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO mail.api_grant(id,application_id,owner_anchor,mailbox_id,authorization_epoch,scope)
 VALUES($1,$2,$3,$4,$5,'mailbox.read') ON CONFLICT(application_id,owner_anchor,mailbox_id,scope) WHERE revoked_at IS NULL
 DO UPDATE SET application_id=EXCLUDED.application_id RETURNING id`, id, app, g.OwnerAnchor, g.MailboxID, g.AuthorizationEpoch).Scan(&id)
	if err != nil {
		return APICode{}, err
	}
	code, hash, err := protocolSecret("mac_")
	if err != nil {
		return APICode{}, err
	}
	out := APICode{Code: code}
	if _, err = tx.ExecContext(ctx, `DELETE FROM mail.api_code WHERE expires_at<=clock_timestamp()`); err != nil {
		return APICode{}, err
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO mail.api_code(code_hash,grant_id,challenge,redirect_uri,expires_at) VALUES($1,$2,$3,$4,clock_timestamp()+interval '2 minutes') RETURNING expires_at`, hash, id, challenge, redirect).Scan(&out.Expires)
	if err != nil {
		return APICode{}, err
	}
	return out, tx.Commit()
}

const apiGrantSelect = `SELECT g.id,g.application_id,g.owner_anchor,g.mailbox_id,g.scope,m.authorization_epoch,g.created_at,g.revoked_at IS NOT NULL
 FROM mail.api_grant g JOIN mail.api_application app ON app.id=g.application_id
 JOIN mail.person p ON p.anchor=g.owner_anchor JOIN mail.mailbox m ON m.id=g.mailbox_id AND m.owner_anchor=p.anchor
 JOIN mail.mailbox_projection x ON x.mailbox_id=m.id
 WHERE app.revoked_at IS NULL AND g.revoked_at IS NULL AND p.directory_state='enabled' AND m.state='active'
 AND x.authorization_epoch=m.authorization_epoch AND x.applied_revision=x.revision`

func scanAPIGrant(row projectionScanner) (APIGrant, error) {
	var g APIGrant
	err := row.Scan(&g.ID, &g.ApplicationID, &g.OwnerAnchor, &g.MailboxID, &g.Scope, &g.Epoch, &g.Created, &g.Revoked)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrMailAPIDenied
	}
	return g, err
}

// APIGrantForApplication authenticates the service and resolves its current
// scope. Public callers must also perform a live directory/projection check.
func (s Store) APIGrantForApplication(ctx context.Context, app, secret, id string) (APIGrant, error) {
	hash, ok := protocolHash(secret, "map_")
	if !ok || !anchorPattern.MatchString(app) || !anchorPattern.MatchString(id) {
		return APIGrant{}, ErrMailAPIDenied
	}
	return scanAPIGrant(s.DB.QueryRowContext(ctx, apiGrantSelect+` AND app.id=$1 AND app.secret_hash=$2 AND g.id=$3`, app, hash, id))
}
func (s Store) ExchangeAPICode(ctx context.Context, app, secret, code, redirect, verifier string) (APIToken, error) {
	appHash, ok := protocolHash(secret, "map_")
	if !ok || !anchorPattern.MatchString(app) || !apiVerifier.MatchString(verifier) || !validAPIRedirect(redirect) {
		return APIToken{}, ErrMailAPIDenied
	}
	codeHash, ok := protocolHash(code, "mac_")
	if !ok {
		return APIToken{}, ErrMailAPIDenied
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return APIToken{}, err
	}
	defer tx.Rollback()
	// Check binding before consuming: another app or wrong verifier cannot burn a code.
	var grant string
	err = tx.QueryRowContext(ctx, `DELETE FROM mail.api_code c USING mail.api_grant g,mail.api_application a
 WHERE c.code_hash=$1 AND c.grant_id=g.id AND g.application_id=a.id AND a.id=$2 AND a.secret_hash=$3 AND a.revoked_at IS NULL
 AND c.challenge=$4 AND c.redirect_uri=$5 AND a.redirect_uri=c.redirect_uri AND c.expires_at>clock_timestamp() RETURNING c.grant_id`, codeHash, app, appHash, challenge, redirect).Scan(&grant)
	if errors.Is(err, sql.ErrNoRows) {
		return APIToken{}, ErrMailAPIDenied
	}
	if err != nil {
		return APIToken{}, err
	}
	out, err := issueAPIToken(ctx, tx, app, appHash, grant)
	if err != nil {
		return APIToken{}, err
	}
	return out, tx.Commit()
}
func (s Store) IssueAPIToken(ctx context.Context, app, secret, grant string) (APIToken, error) {
	hash, ok := protocolHash(secret, "map_")
	if !ok || !anchorPattern.MatchString(app) || !anchorPattern.MatchString(grant) {
		return APIToken{}, ErrMailAPIDenied
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return APIToken{}, err
	}
	defer tx.Rollback()
	out, err := issueAPIToken(ctx, tx, app, hash, grant)
	if err != nil {
		return APIToken{}, err
	}
	return out, tx.Commit()
}
func issueAPIToken(ctx context.Context, tx *sql.Tx, app string, hash []byte, id string) (APIToken, error) {
	g, err := scanAPIGrant(tx.QueryRowContext(ctx, apiGrantSelect+` AND app.id=$1 AND app.secret_hash=$2 AND g.id=$3 FOR SHARE OF app,g,p,m,x`, app, hash, id))
	if err != nil {
		return APIToken{}, err
	}
	token, digest, err := protocolSecret("mat_")
	if err != nil {
		return APIToken{}, err
	}
	out := APIToken{AccessToken: token, TokenType: "Bearer", Grant: g}
	if _, err = tx.ExecContext(ctx, `DELETE FROM mail.api_token WHERE expires_at<=clock_timestamp()`); err != nil {
		return APIToken{}, err
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO mail.api_token(token_hash,grant_id,authorization_epoch,expires_at) VALUES($1,$2,$3,clock_timestamp()+interval '5 minutes') RETURNING expires_at`, digest, g.ID, g.Epoch).Scan(&out.Expires)
	return out, err
}
func (s Store) CheckAPIToken(ctx context.Context, secret string) (APIGrant, error) {
	hash, ok := protocolHash(secret, "mat_")
	if !ok {
		return APIGrant{}, ErrMailAPIDenied
	}
	return scanAPIGrant(s.DB.QueryRowContext(ctx, apiGrantSelect+` AND EXISTS(SELECT 1 FROM mail.api_token t WHERE t.grant_id=g.id AND t.token_hash=$1 AND t.authorization_epoch=m.authorization_epoch AND t.expires_at>clock_timestamp())`, hash))
}
func (s Store) APIGrants(ctx context.Context, owner string) ([]APIGrant, error) {
	if !anchorPattern.MatchString(owner) {
		return nil, ErrMailAPIDenied
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id,application_id,owner_anchor,mailbox_id,scope,authorization_epoch,created_at,revoked_at IS NOT NULL FROM mail.api_grant WHERE owner_anchor=$1 ORDER BY created_at,id`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []APIGrant{}
	for rows.Next() {
		g, err := scanAPIGrant(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}
func (s Store) RevokeAPIGrant(ctx context.Context, owner, id string) error {
	if !anchorPattern.MatchString(owner) || !anchorPattern.MatchString(id) {
		return ErrMailAPIDenied
	}
	var found string
	err := s.DB.QueryRowContext(ctx, `UPDATE mail.api_grant SET revoked_at=COALESCE(revoked_at,clock_timestamp()) WHERE id=$1 AND owner_anchor=$2 RETURNING id`, id, owner).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrMailAPIDenied
	}
	return err
}

// RotateAPIApplicationSecret is an installation-only recovery operation. All
// earlier codes/tokens are invalidated; explicitly approved grants are retained.
func (s Store) RotateAPIApplicationSecret(ctx context.Context, id string) (APIRegistration, error) {
	if !anchorPattern.MatchString(id) {
		return APIRegistration{}, ErrMailAPIDenied
	}
	secret, hash, err := protocolSecret("map_")
	if err != nil {
		return APIRegistration{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return APIRegistration{}, err
	}
	defer tx.Rollback()
	out := APIRegistration{Secret: secret}
	err = tx.QueryRowContext(ctx, `UPDATE mail.api_application SET secret_hash=$2 WHERE id=$1 AND revoked_at IS NULL RETURNING id,instance_key,display_name,redirect_uri`, id, hash).Scan(&out.Application.ID, &out.Application.InstanceKey, &out.Application.DisplayName, &out.Application.RedirectURI)
	if errors.Is(err, sql.ErrNoRows) {
		return APIRegistration{}, ErrMailAPIDenied
	}
	if err != nil {
		return APIRegistration{}, err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM mail.api_code WHERE grant_id IN(SELECT id FROM mail.api_grant WHERE application_id=$1)`, id); err != nil {
		return APIRegistration{}, err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM mail.api_token WHERE grant_id IN(SELECT id FROM mail.api_grant WHERE application_id=$1)`, id); err != nil {
		return APIRegistration{}, err
	}
	return out, tx.Commit()
}

// APICodeGrant performs authenticated preflight without consuming the code so a
// temporary directory outage does not force the user to consent again.
func (s Store) APICodeGrant(ctx context.Context, app, secret, code, redirect, verifier string) (APIGrant, error) {
	appHash, ok := protocolHash(secret, "map_")
	if !ok || !anchorPattern.MatchString(app) || !apiVerifier.MatchString(verifier) || !validAPIRedirect(redirect) {
		return APIGrant{}, ErrMailAPIDenied
	}
	codeHash, ok := protocolHash(code, "mac_")
	if !ok {
		return APIGrant{}, ErrMailAPIDenied
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	return scanAPIGrant(s.DB.QueryRowContext(ctx, apiGrantSelect+` AND app.id=$1 AND app.secret_hash=$2
 AND EXISTS(SELECT 1 FROM mail.api_code c WHERE c.grant_id=g.id AND c.code_hash=$3 AND c.challenge=$4 AND c.redirect_uri=$5 AND app.redirect_uri=c.redirect_uri AND c.expires_at>clock_timestamp())`, app, appHash, codeHash, challenge, redirect))
}
