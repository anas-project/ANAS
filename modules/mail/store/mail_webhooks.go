package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"
)

// A declaration is installation-owned. Browser subscriptions cannot change its
// identity domain, destinations, event version or supported interface set.
type WebhookDeclaration struct {
	InstanceKey           string   `json:"instance_key"`
	DisplayName           string   `json:"display_name"`
	IdentityDomain        string   `json:"identity_domain"`
	WebhookURI            string   `json:"webhook_uri"`
	ConfigurationEntryURI string   `json:"configuration_entry_uri"`
	EventVersion          string   `json:"event_version"`
	DeliveryModes         []string `json:"delivery_modes"`
	RequiredDeliveryMode  string   `json:"required_delivery_mode,omitempty"`
	Interfaces            []string `json:"interfaces"`
	RequiredInterfaces    []string `json:"required_interfaces"`
	SupportsHistory       bool     `json:"supports_history"`
}
type WebhookApplication struct {
	ID          string             `json:"id"`
	ProviderID  string             `json:"provider_id"`
	Declaration WebhookDeclaration `json:"declaration"`
	Revoked     bool               `json:"revoked"`
	Bound       bool               `json:"bound"`
}
type WebhookRegistration struct {
	Application WebhookApplication `json:"application"`
	Secret      string             `json:"application_secret,omitempty"`
	Created     bool               `json:"created"`
}

func (WebhookRegistration) String() string   { return "[private webhook registration]" }
func (WebhookRegistration) GoString() string { return "[private webhook registration]" }

type WebhookLink struct {
	Request string    `json:"link_request"`
	Expires time.Time `json:"expires_at"`
}

func (WebhookLink) String() string   { return "[private webhook link]" }
func (WebhookLink) GoString() string { return "[private webhook link]" }

type WebhookConfiguration struct {
	DeliveryMode string     `json:"delivery_mode"`
	Interfaces   []string   `json:"interfaces"`
	AddressScope string     `json:"address_scope"`
	Addresses    []string   `json:"addresses"`
	History      string     `json:"history"`
	HistorySince *time.Time `json:"history_since,omitempty"`
}
type WebhookSubscription struct {
	ID             string               `json:"id"`
	ProviderID     string               `json:"provider_id"`
	ApplicationID  string               `json:"application_id"`
	IdentityDomain string               `json:"identity_domain"`
	OwnerAnchor    string               `json:"owner_anchor"`
	MailboxID      string               `json:"mailbox_id"`
	Configuration  WebhookConfiguration `json:"configuration"`
	Version        int64                `json:"version"`
	Created        time.Time            `json:"created_at"`
	Revoked        bool                 `json:"revoked"`
	// Saving configuration alone never implies that delivery or content saving completed.
	DeliveryStatus string `json:"delivery_status"`
	BackfillStatus string `json:"backfill_status,omitempty"`
	BackfillError  string `json:"backfill_error,omitempty"`
	PendingEvents  int64  `json:"pending_events,omitempty"`
	StoppedEvents  int64  `json:"stopped_events,omitempty"`
	DeliveryError  string `json:"delivery_error,omitempty"`
	CleanupStatus  string `json:"cleanup_status,omitempty"`
}
type SaveWebhookSubscription struct {
	ID            string               `json:"id,omitempty"`
	Version       int64                `json:"version"`
	ApplicationID string               `json:"application_id"`
	MailboxID     string               `json:"mailbox_id"`
	Configuration WebhookConfiguration `json:"configuration"`
	Boundary      json.RawMessage      `json:"-"` // private DMS observation, never browser input
}

var webhookInterfaces = []string{"message_content", "attachments", "raw_mime", "pagination"}

func normalizeSet(values []string, allowed []string) ([]string, bool) {
	out := slices.Clone(values)
	if out == nil {
		out = []string{}
	}
	slices.Sort(out)
	for i, value := range out {
		if !slices.Contains(allowed, value) || (i > 0 && out[i-1] == value) {
			return nil, false
		}
	}
	return out, true
}
func containsSet(have, required []string) bool {
	for _, item := range required {
		if !slices.Contains(have, item) {
			return false
		}
	}
	return true
}
func (d WebhookDeclaration) normalized() (WebhookDeclaration, error) {
	if !apiInstance.MatchString(d.InstanceKey) || strings.TrimSpace(d.DisplayName) != d.DisplayName || d.DisplayName == "" || len(d.DisplayName) > 100 || strings.ContainsAny(d.DisplayName, "\x00\r\n") || !validIdentityDomain(d.IdentityDomain) || !validAPIRedirect(d.WebhookURI) || !validAPIRedirect(d.ConfigurationEntryURI) || d.EventVersion != "anas.mail.event/v1" {
		return d, ErrMailAPIDenied
	}
	// Installation decides the fixed module origin; a user cannot supply another host.
	hook, _ := url.Parse(d.WebhookURI)
	entry, _ := url.Parse(d.ConfigurationEntryURI)
	if hook.Host != entry.Host {
		return d, ErrMailAPIDenied
	}
	var ok bool
	if d.DeliveryModes, ok = normalizeSet(d.DeliveryModes, []string{"notification", "body"}); !ok || len(d.DeliveryModes) == 0 {
		return d, ErrMailAPIDenied
	}
	if d.RequiredDeliveryMode != "" && !slices.Contains(d.DeliveryModes, d.RequiredDeliveryMode) {
		return d, ErrMailAPIDenied
	}
	if d.Interfaces, ok = normalizeSet(d.Interfaces, webhookInterfaces); !ok {
		return d, ErrMailAPIDenied
	}
	if d.RequiredInterfaces, ok = normalizeSet(d.RequiredInterfaces, webhookInterfaces); !ok || !containsSet(d.Interfaces, d.RequiredInterfaces) {
		return d, ErrMailAPIDenied
	}
	return d, nil
}
func validIdentityDomain(v string) bool {
	return strings.HasPrefix(v, "ldap-dn:") && len(v) > 8 && len(v) <= 512 && strings.TrimSpace(v) == v && !strings.ContainsAny(v, "\x00\r\n")
}
func (c WebhookConfiguration) normalized(d WebhookDeclaration) (WebhookConfiguration, error) {
	if !slices.Contains(d.DeliveryModes, c.DeliveryMode) || (d.RequiredDeliveryMode != "" && c.DeliveryMode != d.RequiredDeliveryMode) {
		return c, ErrMailAPIDenied
	}
	var ok bool
	if c.Interfaces, ok = normalizeSet(c.Interfaces, d.Interfaces); !ok || !containsSet(c.Interfaces, d.RequiredInterfaces) {
		return c, ErrMailAPIDenied
	}
	if c.Addresses == nil {
		c.Addresses = []string{}
	}
	if (c.AddressScope != "mailbox" && c.AddressScope != "addresses") || (c.AddressScope == "mailbox" && len(c.Addresses) != 0) || (c.AddressScope == "addresses" && (len(c.Addresses) == 0 || len(c.Addresses) > 100)) {
		return c, ErrMailAPIDenied
	}
	for i, a := range c.Addresses {
		normalized, err := primaryAddress(a)
		if err != nil || normalized != a {
			return c, ErrMailAPIDenied
		}
		if slices.Contains(c.Addresses[:i], a) {
			return c, ErrMailAPIDenied
		}
	}
	slices.Sort(c.Addresses)
	switch c.History {
	case "none", "all":
		if c.HistorySince != nil {
			return c, ErrMailAPIDenied
		}
	case "since":
		if c.HistorySince == nil || c.HistorySince.IsZero() || c.HistorySince.After(time.Now()) {
			return c, ErrMailAPIDenied
		}
	default:
		return c, ErrMailAPIDenied
	}
	if c.History != "none" && !d.SupportsHistory {
		return c, ErrMailAPIDenied
	}
	return c, nil
}

const webhookApplicationSelect = `SELECT a.id,p.id,a.declaration,a.revoked_at IS NOT NULL FROM mail.webhook_application a CROSS JOIN mail.webhook_provider p`

func scanWebhookApplication(row projectionScanner) (WebhookApplication, error) {
	var a WebhookApplication
	var raw []byte
	err := row.Scan(&a.ID, &a.ProviderID, &raw, &a.Revoked)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrMailAPIDenied
	}
	if err == nil {
		err = json.Unmarshal(raw, &a.Declaration)
	}
	return a, err
}
func (s Store) WebhookProviderID(ctx context.Context) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM mail.webhook_provider`).Scan(&id)
	return id, err
}
func (s Store) RegisterWebhookApplication(ctx context.Context, d WebhookDeclaration) (WebhookRegistration, error) {
	return s.registerWebhookApplication(ctx, d, "", "")
}

// EnsureWebhookApplication registers Core's stable installation credential.
// Retries must prove possession of that exact credential; they cannot revive
// a revoked application, replace its destinations or undo a later rotation.
func (s Store) EnsureWebhookApplication(ctx context.Context, d WebhookDeclaration, id, secret string) (WebhookRegistration, error) {
	if _, ok := protocolHash(secret, "mwa_"); !ok || !anchorPattern.MatchString(id) {
		return WebhookRegistration{}, ErrMailAPIDenied
	}
	return s.registerWebhookApplication(ctx, d, id, secret)
}

func (s Store) registerWebhookApplication(ctx context.Context, d WebhookDeclaration, id, secret string) (WebhookRegistration, error) {
	managed := id != ""
	d, err := d.normalized()
	if err != nil {
		return WebhookRegistration{}, err
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return WebhookRegistration{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return WebhookRegistration{}, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "anas-mail-webhook-app:"+d.InstanceKey); err != nil {
		return WebhookRegistration{}, err
	}
	a, err := scanWebhookApplication(tx.QueryRowContext(ctx, webhookApplicationSelect+` WHERE a.instance_key=$1`, d.InstanceKey))
	if err == nil {
		existing, _ := json.Marshal(a.Declaration)
		if a.Revoked || string(existing) != string(raw) {
			return WebhookRegistration{}, ErrMailAPIConflict
		}
		if managed {
			hash, _ := protocolHash(secret, "mwa_")
			var matches bool
			if err = tx.QueryRowContext(ctx, `SELECT id=$2 AND secret_hash=$3 FROM mail.webhook_application WHERE id=$1`, a.ID, id, hash).Scan(&matches); err != nil || !matches {
				return WebhookRegistration{}, ErrMailAPIConflict
			}
		}
		return WebhookRegistration{Application: a}, tx.Commit()
	}
	if !errors.Is(err, ErrMailAPIDenied) {
		return WebhookRegistration{}, err
	}
	if !managed {
		id, err = mailboxID()
		if err != nil {
			return WebhookRegistration{}, err
		}
		secret, _, err = protocolSecret("mwa_")
		if err != nil {
			return WebhookRegistration{}, err
		}
	}
	hash, _ := protocolHash(secret, "mwa_")
	if _, err = tx.ExecContext(ctx, `INSERT INTO mail.webhook_application(id,instance_key,declaration,secret_hash) VALUES($1,$2,$3,$4)`, id, d.InstanceKey, raw, hash); err != nil {
		return WebhookRegistration{}, err
	}
	a, err = scanWebhookApplication(tx.QueryRowContext(ctx, webhookApplicationSelect+` WHERE a.id=$1`, id))
	if err != nil {
		return WebhookRegistration{}, err
	}
	if managed {
		secret = ""
	}
	return WebhookRegistration{Application: a, Secret: secret, Created: true}, tx.Commit()
}
func (s Store) WebhookApplication(ctx context.Context, id string) (WebhookApplication, error) {
	if !anchorPattern.MatchString(id) {
		return WebhookApplication{}, ErrMailAPIDenied
	}
	return scanWebhookApplication(s.DB.QueryRowContext(ctx, webhookApplicationSelect+` WHERE a.id=$1`, id))
}
func (s Store) AuthenticateWebhookApplication(ctx context.Context, id, secret string) (WebhookApplication, error) {
	hash, ok := protocolHash(secret, "mwa_")
	if !ok || !anchorPattern.MatchString(id) {
		return WebhookApplication{}, ErrMailAPIDenied
	}
	return scanWebhookApplication(s.DB.QueryRowContext(ctx, webhookApplicationSelect+` WHERE a.id=$1 AND a.secret_hash=$2 AND a.revoked_at IS NULL`, id, hash))
}
func (s Store) RotateWebhookApplicationSecret(ctx context.Context, id string) (WebhookRegistration, error) {
	if !anchorPattern.MatchString(id) {
		return WebhookRegistration{}, ErrMailAPIDenied
	}
	secret, hash, err := protocolSecret("mwa_")
	if err != nil {
		return WebhookRegistration{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return WebhookRegistration{}, err
	}
	defer tx.Rollback()
	var found string
	err = tx.QueryRowContext(ctx, `UPDATE mail.webhook_application SET secret_hash=$2,previous_signing_seed=signing_seed,previous_signing_until=clock_timestamp()+interval '5 minutes',signing_seed=uuid_send(gen_random_uuid())||uuid_send(gen_random_uuid()) WHERE id=$1 AND revoked_at IS NULL RETURNING id`, id, hash).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrMailAPIDenied
	}
	if err != nil {
		return WebhookRegistration{}, err
	}
	// Invalidate pending requests from a potentially compromised old credential.
	if _, err = tx.ExecContext(ctx, `DELETE FROM mail.webhook_link WHERE application_id=$1`, id); err != nil {
		return WebhookRegistration{}, err
	}
	a, err := scanWebhookApplication(tx.QueryRowContext(ctx, webhookApplicationSelect+` WHERE a.id=$1`, id))
	if err != nil {
		return WebhookRegistration{}, err
	}
	return WebhookRegistration{Application: a, Secret: secret}, tx.Commit()
}
func (s Store) RevokeWebhookApplication(ctx context.Context, id string) error {
	if !anchorPattern.MatchString(id) {
		return ErrMailAPIDenied
	}
	var found string
	err := s.DB.QueryRowContext(ctx, `UPDATE mail.webhook_application SET revoked_at=COALESCE(revoked_at,clock_timestamp()) WHERE id=$1 RETURNING id`, id).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrMailAPIDenied
	}
	return err
}
func (s Store) CreateWebhookLink(ctx context.Context, app, secret, domain, owner, state string) (WebhookLink, error) {
	hash, ok := protocolHash(secret, "mwa_")
	if !ok || !anchorPattern.MatchString(app) || !anchorPattern.MatchString(owner) || !validIdentityDomain(domain) || !apiVerifier.MatchString(state) {
		return WebhookLink{}, ErrMailAPIDenied
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return WebhookLink{}, err
	}
	defer tx.Rollback()
	a, err := scanWebhookApplication(tx.QueryRowContext(ctx, webhookApplicationSelect+` WHERE a.id=$1 AND a.secret_hash=$2 AND a.revoked_at IS NULL FOR SHARE OF a`, app, hash))
	if err != nil {
		return WebhookLink{}, err
	}
	if a.Declaration.IdentityDomain != domain {
		return WebhookLink{}, ErrMailAPIDenied
	}
	request, requestHash, err := protocolSecret("mwl_")
	if err != nil {
		return WebhookLink{}, err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM mail.webhook_link WHERE expires_at<=clock_timestamp()`); err != nil {
		return WebhookLink{}, err
	}
	var out WebhookLink
	out.Request = request
	err = tx.QueryRowContext(ctx, `INSERT INTO mail.webhook_link(request_hash,application_id,identity_domain,owner_anchor,state,expires_at) VALUES($1,$2,$3,$4,$5,clock_timestamp()+interval '5 minutes') RETURNING expires_at`, requestHash, app, domain, owner, state).Scan(&out.Expires)
	if err != nil {
		return WebhookLink{}, err
	}
	return out, tx.Commit()
}
func (s Store) WebhookLinkApplication(ctx context.Context, request, domain, owner string) (WebhookApplication, error) {
	hash, ok := protocolHash(request, "mwl_")
	if !ok || !anchorPattern.MatchString(owner) || !validIdentityDomain(domain) {
		return WebhookApplication{}, ErrMailAPIDenied
	}
	return scanWebhookApplication(s.DB.QueryRowContext(ctx, webhookApplicationSelect+` JOIN mail.webhook_link l ON l.application_id=a.id WHERE l.request_hash=$1 AND l.owner_anchor=$2 AND l.identity_domain=$3 AND l.expires_at>clock_timestamp() AND a.revoked_at IS NULL`, hash, owner, domain))
}
func (s Store) WebhookApplications(ctx context.Context, domain, owner string) ([]WebhookApplication, error) {
	if !anchorPattern.MatchString(owner) || !validIdentityDomain(domain) {
		return nil, ErrMailAPIDenied
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT a.id,p.id,a.declaration,a.revoked_at IS NOT NULL, EXISTS(SELECT 1 FROM mail.webhook_binding b WHERE b.application_id=a.id AND b.owner_anchor=$1 AND b.identity_domain=$2 AND b.revoked_at IS NULL) FROM mail.webhook_application a CROSS JOIN mail.webhook_provider p WHERE a.revoked_at IS NULL AND a.declaration->>'identity_domain'=$2 ORDER BY a.instance_key`, owner, domain)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WebhookApplication{}
	for rows.Next() {
		var a WebhookApplication
		var raw []byte
		if err = rows.Scan(&a.ID, &a.ProviderID, &raw, &a.Revoked, &a.Bound); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &a.Declaration); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

const webhookSubscriptionSelect = `SELECT s.id,p.id,s.application_id,s.identity_domain,s.owner_anchor,s.mailbox_id,s.configuration,s.version,s.created_at,s.revoked_at IS NOT NULL FROM mail.webhook_subscription s CROSS JOIN mail.webhook_provider p`

func scanWebhookSubscription(row projectionScanner) (WebhookSubscription, error) {
	var s WebhookSubscription
	var raw []byte
	err := row.Scan(&s.ID, &s.ProviderID, &s.ApplicationID, &s.IdentityDomain, &s.OwnerAnchor, &s.MailboxID, &raw, &s.Version, &s.Created, &s.Revoked)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrMailAPIDenied
	}
	if err == nil {
		err = json.Unmarshal(raw, &s.Configuration)
	}
	s.DeliveryStatus = "pending_implementation"
	if s.Revoked {
		s.DeliveryStatus = "revoked"
	}
	return s, err
}
func (s Store) WebhookSubscriptions(ctx context.Context, domain, owner, app string) ([]WebhookSubscription, error) {
	if !anchorPattern.MatchString(owner) || !validIdentityDomain(domain) || (app != "" && !anchorPattern.MatchString(app)) {
		return nil, ErrMailAPIDenied
	}
	q := webhookSubscriptionSelect + ` WHERE s.owner_anchor=$1 AND s.identity_domain=$2`
	args := []any{owner, domain}
	if app != "" {
		q += ` AND s.application_id=$3`
		args = append(args, app)
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY s.created_at,s.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WebhookSubscription{}
	for rows.Next() {
		v, err := scanWebhookSubscription(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// SaveWebhookSubscription is the user's consent action. All trusted dimensions
// are rechecked in one transaction. Updates cannot retarget the person/app/box.
// A link is consumed only by a successful save, never by a GET or wrong account.
func (s Store) SaveWebhookSubscription(ctx context.Context, g MailboxGrant, domain, link string, req SaveWebhookSubscription) (WebhookSubscription, string, error) {
	deny := func(err error) (WebhookSubscription, string, error) { return WebhookSubscription{}, "", err }
	if !validGrant(g) || !validIdentityDomain(domain) || !anchorPattern.MatchString(req.ApplicationID) || req.MailboxID != g.MailboxID || (req.ID == "" && req.Version != 0) || (req.ID != "" && (!anchorPattern.MatchString(req.ID) || req.Version < 1)) {
		return deny(ErrMailAPIDenied)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return deny(err)
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "anas-mail-owner:"+g.OwnerAnchor); err != nil {
		return deny(err)
	}
	a, err := scanWebhookApplication(tx.QueryRowContext(ctx, webhookApplicationSelect+` WHERE a.id=$1 AND a.revoked_at IS NULL FOR SHARE OF a`, req.ApplicationID))
	if err != nil {
		return deny(err)
	}
	if a.Declaration.IdentityDomain != domain {
		return deny(ErrMailAPIDenied)
	}
	config, err := req.Configuration.normalized(a.Declaration)
	if err != nil {
		return deny(err)
	}
	var matched bool
	err = tx.QueryRowContext(ctx, `SELECT true FROM mail.web_session ws JOIN mail.person p ON p.anchor=ws.owner_anchor JOIN mail.mailbox m ON m.owner_anchor=p.anchor JOIN mail.mailbox_projection x ON x.mailbox_id=m.id WHERE ws.id=$1 AND p.anchor=$2 AND m.id=$3 AND ws.iam_issuer=$4 AND m.authorization_epoch=$5 AND ws.revoked_at IS NULL AND ws.expires_at>clock_timestamp() AND p.directory_state='enabled' AND m.state='active' AND x.applied_revision=x.revision AND x.authorization_epoch=m.authorization_epoch FOR SHARE OF ws,p,m,x`, g.SessionID, g.OwnerAnchor, g.MailboxID, g.Issuer, g.AuthorizationEpoch).Scan(&matched)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrMailAPIDenied
	}
	if err != nil {
		return deny(err)
	}
	for _, address := range config.Addresses {
		err = tx.QueryRowContext(ctx, `SELECT true FROM mail.address WHERE mailbox_id=$1 AND address=$2 AND state='active' FOR SHARE`, g.MailboxID, address).Scan(&matched)
		if errors.Is(err, sql.ErrNoRows) {
			err = ErrMailAPIDenied
		}
		if err != nil {
			return deny(err)
		}
	}
	state := ""
	if link != "" {
		hash, ok := protocolHash(link, "mwl_")
		if !ok {
			return deny(ErrMailAPIDenied)
		}
		err = tx.QueryRowContext(ctx, `DELETE FROM mail.webhook_link WHERE request_hash=$1 AND application_id=$2 AND owner_anchor=$3 AND identity_domain=$4 AND expires_at>clock_timestamp() RETURNING state`, hash, a.ID, g.OwnerAnchor, domain).Scan(&state)
		if errors.Is(err, sql.ErrNoRows) {
			err = ErrMailAPIDenied
		}
		if err != nil {
			return deny(err)
		}
		// A new verified link may establish a new binding after person readmission;
		// old subscription tombstones remain revoked.
		_, err = tx.ExecContext(ctx, `INSERT INTO mail.webhook_binding(application_id,identity_domain,owner_anchor) VALUES($1,$2,$3) ON CONFLICT(application_id,identity_domain,owner_anchor) DO UPDATE SET revoked_at=NULL,created_at=clock_timestamp()`, a.ID, domain, g.OwnerAnchor)
		if err != nil {
			return deny(err)
		}
	} else {
		err = tx.QueryRowContext(ctx, `SELECT true FROM mail.webhook_binding WHERE application_id=$1 AND identity_domain=$2 AND owner_anchor=$3 AND revoked_at IS NULL FOR SHARE`, a.ID, domain, g.OwnerAnchor).Scan(&matched)
		if errors.Is(err, sql.ErrNoRows) {
			err = ErrMailAPIDenied
		}
		if err != nil {
			return deny(err)
		}
	}
	raw, err := json.Marshal(config)
	if err != nil {
		return deny(err)
	}
	id := req.ID
	if id == "" {
		id, err = mailboxID()
		if err != nil {
			return deny(err)
		}
		var inserted string
		err = tx.QueryRowContext(ctx, `INSERT INTO mail.webhook_subscription(id,application_id,identity_domain,owner_anchor,mailbox_id,configuration,source_boundary,scan_status) VALUES($1,$2,$3,$4,$5,$6,$7,CASE WHEN $7::jsonb IS NULL THEN 'needs_boundary' ELSE 'scanning' END) ON CONFLICT(application_id,owner_anchor,mailbox_id) WHERE revoked_at IS NULL DO NOTHING RETURNING id`, id, a.ID, domain, g.OwnerAnchor, g.MailboxID, raw, []byte(req.Boundary)).Scan(&inserted)
	} else {
		var updated string
		err = tx.QueryRowContext(ctx, `UPDATE mail.webhook_subscription SET configuration=$6,version=version+1,updated_at=clock_timestamp(),source_boundary=CASE WHEN configuration->>'history'=($6::jsonb)->>'history' AND configuration->'history_since' IS NOT DISTINCT FROM ($6::jsonb)->'history_since' AND source_boundary IS NOT NULL AND (configuration->>'history'<>'none' OR jsonb_typeof(source_boundary->'existing_guids')='array') THEN source_boundary ELSE $8 END,scan_status=CASE WHEN $8::jsonb IS NULL THEN 'needs_boundary' ELSE 'scanning' END,scan_error='' WHERE id=$1 AND application_id=$2 AND identity_domain=$3 AND owner_anchor=$4 AND mailbox_id=$5 AND version=$7 AND revoked_at IS NULL RETURNING id`, id, a.ID, domain, g.OwnerAnchor, g.MailboxID, raw, req.Version, []byte(req.Boundary)).Scan(&updated)
	}
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrMailAPIConflict
	}
	if err != nil {
		return deny(err)
	}
	out, err := scanWebhookSubscription(tx.QueryRowContext(ctx, webhookSubscriptionSelect+` WHERE s.id=$1`, id))
	if err != nil {
		return deny(err)
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM mail.access_scan WHERE subscription_id=$1`, id); err != nil {
		return deny(err)
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM mail.access_scan_gap WHERE subscription_id=$1`, id); err != nil {
		return deny(err)
	}
	return out, state, tx.Commit()
}
func (s Store) RevokeWebhookSubscription(ctx context.Context, owner, id string, version int64) error {
	if !anchorPattern.MatchString(owner) || !anchorPattern.MatchString(id) || version < 1 {
		return ErrMailAPIDenied
	}
	var found string
	err := s.DB.QueryRowContext(ctx, `UPDATE mail.webhook_subscription SET revoked_at=clock_timestamp(),version=version+1,updated_at=clock_timestamp() WHERE owner_anchor=$1 AND id=$2 AND version=$3 AND revoked_at IS NULL RETURNING id`, owner, id, version).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrMailAPIConflict
	}
	return err
}

// InspectManagedWebhookApplication also accepts a revoked record so teardown
// retries can prove they revoked the same registration without reviving it.
func (s Store) InspectManagedWebhookApplication(ctx context.Context, d WebhookDeclaration, id, secret string) (WebhookApplication, error) {
	d, err := d.normalized()
	hash, ok := protocolHash(secret, "mwa_")
	if err != nil || !ok || !anchorPattern.MatchString(id) {
		return WebhookApplication{}, ErrMailAPIDenied
	}
	a, err := scanWebhookApplication(s.DB.QueryRowContext(ctx, webhookApplicationSelect+` WHERE a.id=$1 AND a.secret_hash=$2`, id, hash))
	expected, _ := json.Marshal(d)
	actual, _ := json.Marshal(a.Declaration)
	if err != nil || string(expected) != string(actual) {
		return WebhookApplication{}, ErrMailAPIDenied
	}
	return a, nil
}
