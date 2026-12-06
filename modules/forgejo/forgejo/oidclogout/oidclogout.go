// Package oidclogout is ANAS's OpenID Connect logout logic for Forgejo, which
// has neither a Back-Channel Logout receiver nor RP-Initiated Logout of its own.
//
// It is deliberately standard-library only: these exact files are unit-tested
// in the ANAS repository and copied unchanged into the pinned Forgejo source
// tree (as forgejo.org/modules/oidclogout) by the image build. The Forgejo-side
// glue -- recording the IdP session at login, the HTTP routes, the database
// session deletion and the /user/logout redirect -- lives in
// patches/0001-oidc-logout.patch.
package oidclogout

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Session keys written next to Forgejo's own "uid" at OIDC sign-in. Plain
// strings, so the gob-encoded session needs no type registration.
const (
	SessionProvider = "anas_oidc_provider"
	SessionSID      = "anas_oidc_sid"
	SessionSubject  = "anas_oidc_sub"
	// SessionIDToken keeps the sign-in ID Token as the id_token_hint of a
	// later RP-Initiated Logout.
	SessionIDToken = "anas_oidc_id_token"
	// StateCookie binds one RP-Initiated Logout to the browser that started it.
	StateCookie = "anas_oidc_logout_state"
)

const (
	logoutEvent = "http://schemas.openid.net/event/backchannel-logout"
	// MaxTokenBytes bounds the raw Logout Token before any decoding.
	MaxTokenBytes = 16384
	// MaxAge is the oldest iat accepted; replay protection covers this window.
	MaxAge    = 5 * time.Minute
	clockSkew = 30 * time.Second
	keysTTL   = 5 * time.Minute
	// A token signed with an unknown kid may trigger a refetch, at most this often.
	refetchInterval = 30 * time.Second
	maxDocument     = 1 << 20
	// MaxIDTokenBytes bounds the ID Token kept in the session as a logout hint.
	MaxIDTokenBytes = 8192
	// StateMaxAge is how long the browser has to come back from the IAM.
	StateMaxAge = 5 * time.Minute
)

var (
	// ErrInvalid covers every malformed, unsigned, mis-addressed or stale token.
	ErrInvalid = errors.New("invalid logout token")
	// ErrReplay is a correctly signed token whose jti was already accepted.
	ErrReplay = errors.New("replayed logout token")
	// ErrUnavailable means the provider metadata or keys could not be loaded.
	ErrUnavailable = errors.New("identity provider keys unavailable")
	errUnknownKey  = errors.New("unknown signing key")
)

// Logout is a verified back-channel notification. SID and/or Subject is set.
type Logout struct {
	ID, SID, Subject string
	IssuedAt         time.Time

	replayKey string
}

// KeySet maps a JWK "kid" ("" when absent) to an RSA or P-256 public key.
type KeySet map[string]crypto.PublicKey

// ParseKeySet reads the signature keys of a JWKS document. Keys for other
// uses, algorithms or curves are skipped rather than rejected, so a provider
// may publish encryption keys alongside signing keys.
func ParseKeySet(data []byte) (KeySet, error) {
	var doc struct {
		Keys []struct {
			Kty, Kid, Use, Alg, Crv, N, E, X, Y string
		} `json:"keys"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, ErrUnavailable
	}
	keys := KeySet{}
	for _, k := range doc.Keys {
		if (k.Use != "" && k.Use != "sig") || (k.Alg != "" && k.Alg != "RS256" && k.Alg != "ES256") {
			continue
		}
		var key crypto.PublicKey
		switch k.Kty {
		case "RSA":
			n, errN := b64(k.N)
			e, errE := b64(k.E)
			if errN != nil || errE != nil || len(e) == 0 || len(e) > 4 {
				continue
			}
			exponent := new(big.Int).SetBytes(e).Int64()
			modulus := new(big.Int).SetBytes(n)
			if exponent < 3 || exponent%2 == 0 || modulus.BitLen() < 2048 {
				continue
			}
			key = &rsa.PublicKey{N: modulus, E: int(exponent)}
		case "EC":
			x, errX := b64(k.X)
			y, errY := b64(k.Y)
			if k.Crv != "P-256" || errX != nil || errY != nil || len(x) != 32 || len(y) != 32 {
				continue
			}
			parsed, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append(append([]byte{4}, x...), y...))
			if err != nil {
				continue
			}
			key = parsed
		default:
			continue
		}
		if _, duplicate := keys[k.Kid]; duplicate {
			// Ambiguous key selection is a provider error; refuse to guess.
			return nil, ErrUnavailable
		}
		keys[k.Kid] = key
	}
	if len(keys) == 0 {
		return nil, ErrUnavailable
	}
	return keys, nil
}

// Verify checks one compact-serialized Logout Token: signature (RS256/ES256
// only), iss, aud/azp, iat age, optional exp, jti, the back-channel event, the
// absence of nonce, and a usable sid and/or sub. It does not check replay.
func Verify(raw string, keys KeySet, issuer, clientID string, now time.Time) (Logout, error) {
	if raw == "" || len(raw) > MaxTokenBytes || issuer == "" || clientID == "" {
		return Logout{}, ErrInvalid
	}
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return Logout{}, ErrInvalid
	}
	headerJSON, err1 := b64(parts[0])
	payload, err2 := b64(parts[1])
	signature, err3 := b64(parts[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return Logout{}, ErrInvalid
	}
	var header map[string]json.RawMessage
	if strictJSON(headerJSON, &header) != nil {
		return Logout{}, ErrInvalid
	}
	alg, kid, typ := stringMember(header, "alg"), stringMember(header, "kid"), stringMember(header, "typ")
	if _, critical := header["crit"]; critical || (typ != "" && !strings.EqualFold(typ, "logout+jwt") &&
		!strings.EqualFold(typ, "application/logout+jwt") && !strings.EqualFold(typ, "JWT")) {
		return Logout{}, ErrInvalid
	}
	key, err := selectKey(keys, kid, alg)
	if err != nil {
		return Logout{}, err
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	switch alg {
	case "RS256":
		if rsa.VerifyPKCS1v15(key.(*rsa.PublicKey), crypto.SHA256, digest[:], signature) != nil {
			return Logout{}, ErrInvalid
		}
	case "ES256":
		if len(signature) != 64 || !ecdsa.Verify(key.(*ecdsa.PublicKey), digest[:],
			new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])) {
			return Logout{}, ErrInvalid
		}
	default:
		return Logout{}, ErrInvalid
	}
	return verifyClaims(payload, issuer, clientID, now)
}

func verifyClaims(payload []byte, issuer, clientID string, now time.Time) (Logout, error) {
	var claims map[string]json.RawMessage
	if strictJSON(payload, &claims) != nil {
		return Logout{}, ErrInvalid
	}
	if _, hasNonce := claims["nonce"]; hasNonce {
		return Logout{}, ErrInvalid
	}
	var audience []string
	if raw := claims["aud"]; len(raw) > 0 && raw[0] == '"' {
		var single string
		if json.Unmarshal(raw, &single) != nil {
			return Logout{}, ErrInvalid
		}
		audience = []string{single}
	} else if json.Unmarshal(raw, &audience) != nil {
		return Logout{}, ErrInvalid
	}
	_, hasAZP := claims["azp"]
	azp := stringMember(claims, "azp")
	if !contains(audience, clientID) || (len(audience) > 1 && azp != clientID) || (hasAZP && azp != clientID) {
		return Logout{}, ErrInvalid
	}
	if stringMember(claims, "iss") != issuer {
		return Logout{}, ErrInvalid
	}
	issued, okIssued := numericDate(claims["iat"])
	if !okIssued || issued.After(now.Add(clockSkew)) || issued.Before(now.Add(-MaxAge)) {
		return Logout{}, ErrInvalid
	}
	if raw, hasExpiry := claims["exp"]; hasExpiry {
		expiry, ok := numericDate(raw)
		if !ok || !expiry.After(now) || !expiry.After(issued) {
			return Logout{}, ErrInvalid
		}
	}
	var events map[string]json.RawMessage
	if json.Unmarshal(claims["events"], &events) != nil || len(events) != 1 {
		return Logout{}, ErrInvalid
	}
	var event map[string]json.RawMessage
	if json.Unmarshal(events[logoutEvent], &event) != nil || event == nil || len(event) != 0 {
		return Logout{}, ErrInvalid
	}
	out := Logout{ID: stringMember(claims, "jti"), SID: stringMember(claims, "sid"), Subject: stringMember(claims, "sub"), IssuedAt: issued}
	if !reference(out.ID, 256) || (out.SID == "" && out.Subject == "") ||
		(hasMember(claims, "sid") && !reference(out.SID, 1024)) || (hasMember(claims, "sub") && !reference(out.Subject, 512)) {
		return Logout{}, ErrInvalid
	}
	return out, nil
}

func selectKey(keys KeySet, kid, alg string) (crypto.PublicKey, error) {
	compatible := func(key crypto.PublicKey) bool {
		switch k := key.(type) {
		case *rsa.PublicKey:
			return alg == "RS256"
		case *ecdsa.PublicKey:
			return alg == "ES256" && k.Curve == elliptic.P256()
		}
		return false
	}
	if alg != "RS256" && alg != "ES256" {
		return nil, ErrInvalid
	}
	if kid != "" {
		key, ok := keys[kid]
		if !ok {
			return nil, errUnknownKey
		}
		if !compatible(key) {
			return nil, ErrInvalid
		}
		return key, nil
	}
	var found crypto.PublicKey
	for _, key := range keys {
		if compatible(key) {
			if found != nil {
				return nil, ErrInvalid // no kid and more than one candidate
			}
			found = key
		}
	}
	if found == nil {
		return nil, errUnknownKey
	}
	return found, nil
}

// Provider verifies Logout Tokens for one OIDC client, loading the issuer and
// signing keys from the same discovery document Forgejo signs in with.
type Provider struct {
	DiscoveryURL, ClientID string
	Client                 *http.Client
	Now                    func() time.Time

	mu         sync.Mutex
	issuer     string
	endSession string
	keys       KeySet
	fetched    time.Time
	replay     *ReplayCache
}

// NewProvider returns a Provider with a bounded HTTP client and replay cache.
func NewProvider(discoveryURL, clientID string) *Provider {
	return &Provider{
		DiscoveryURL: discoveryURL, ClientID: clientID,
		Client: &http.Client{Timeout: 10 * time.Second},
		replay: NewReplayCache(10000),
	}
}

// Accept verifies the token and reserves its jti. A caller whose revocation
// then fails must call Release so the provider's retry is not seen as replay.
func (p *Provider) Accept(ctx context.Context, raw string) (Logout, error) {
	now := p.now()
	issuer, keys, err := p.material(ctx, now, false)
	if err != nil {
		return Logout{}, err
	}
	logout, err := Verify(raw, keys, issuer, p.ClientID, now)
	if errors.Is(err, errUnknownKey) {
		// Key rotation: refetch once (rate limited), then decide for good.
		if issuer, keys, err = p.material(ctx, now, true); err != nil {
			return Logout{}, err
		}
		logout, err = Verify(raw, keys, issuer, p.ClientID, now)
	}
	if err != nil {
		return Logout{}, ErrInvalid
	}
	logout.replayKey = issuer + "\x00" + logout.ID
	if !p.replayCache().Reserve(logout.replayKey, logout.IssuedAt.Add(MaxAge+clockSkew), now) {
		return Logout{}, ErrReplay
	}
	return logout, nil
}

// Release forgets a reserved jti after a failed revocation.
func (p *Provider) Release(logout Logout) {
	if logout.replayKey != "" {
		p.replayCache().Release(logout.replayKey)
	}
}

func (p *Provider) replayCache() *ReplayCache {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.replay == nil {
		p.replay = NewReplayCache(10000)
	}
	return p.replay
}

func (p *Provider) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

func (p *Provider) material(ctx context.Context, now time.Time, unknownKey bool) (string, KeySet, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fresh := p.keys != nil && now.Sub(p.fetched) < keysTTL
	if fresh && (!unknownKey || now.Sub(p.fetched) < refetchInterval) {
		return p.issuer, p.keys, nil
	}
	var meta struct {
		Issuer     string `json:"issuer"`
		JWKSURI    string `json:"jwks_uri"`
		EndSession string `json:"end_session_endpoint"`
	}
	if err := p.getJSON(ctx, p.DiscoveryURL, &meta); err != nil || !httpsURL(meta.Issuer) || !httpsURL(meta.JWKSURI) {
		return p.stale(now)
	}
	if !httpsURL(meta.EndSession) {
		meta.EndSession = "" // absent or unusable: logout stays local
	}
	body, err := p.get(ctx, meta.JWKSURI)
	if err != nil {
		return p.stale(now)
	}
	keys, err := ParseKeySet(body)
	if err != nil {
		return p.stale(now)
	}
	p.issuer, p.endSession, p.keys, p.fetched = meta.Issuer, meta.EndSession, keys, now
	return p.issuer, p.keys, nil
}

// EndSession returns the provider's discovery end_session_endpoint, or "" when
// it publishes none. An error means the metadata could not be loaded.
func (p *Provider) EndSession(ctx context.Context) (string, error) {
	if _, _, err := p.material(ctx, p.now(), false); err != nil {
		return "", err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.endSession, nil
}

// LogoutURL builds the OpenID Connect RP-Initiated Logout request: the
// endpoint's own query is kept and id_token_hint, client_id,
// post_logout_redirect_uri and state are set.
func LogoutURL(endpoint, clientID, idToken, postLogoutRedirect, state string) (string, error) {
	target, err := url.Parse(endpoint)
	if err != nil || !httpsURL(endpoint) || clientID == "" || !httpsURL(postLogoutRedirect) || !reference(state, 128) {
		return "", ErrInvalid
	}
	query := target.Query()
	if idToken != "" {
		query.Set("id_token_hint", idToken)
	}
	query.Set("client_id", clientID)
	query.Set("post_logout_redirect_uri", postLogoutRedirect)
	query.Set("state", state)
	target.RawQuery = query.Encode()
	return target.String(), nil
}

// NewState returns a fresh unguessable logout state.
func NewState() (string, error) {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(random), nil
}

// StateMatches reports whether the state the IAM returned equals the one the
// browser's cookie carries. Both must be present.
func StateMatches(returned, cookie string) bool {
	return reference(returned, 128) && reference(cookie, 128) &&
		subtle.ConstantTimeCompare([]byte(returned), []byte(cookie)) == 1
}

// stale keeps serving the last good keys through a brief provider outage
// within their TTL; with none it fails closed.
func (p *Provider) stale(now time.Time) (string, KeySet, error) {
	if p.keys != nil && now.Sub(p.fetched) < keysTTL {
		return p.issuer, p.keys, nil
	}
	return "", nil, ErrUnavailable
}

func (p *Provider) getJSON(ctx context.Context, target string, out any) error {
	body, err := p.get(ctx, target)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

func (p *Provider) get(ctx context.Context, target string) ([]byte, error) {
	if !httpsURL(target) {
		return nil, ErrUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, ErrUnavailable
	}
	req.Header.Set("Accept", "application/json")
	client := p.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, ErrUnavailable
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDocument+1))
	if err != nil || len(body) > maxDocument {
		return nil, ErrUnavailable
	}
	return body, nil
}

// ReplayCache remembers accepted jti values until their token can no longer
// pass the iat age check. It is in memory: after a restart a token already
// processed may be accepted once more within MaxAge, which can only end
// sessions carrying an IdP session id that has already been logged out.
type ReplayCache struct {
	mu   sync.Mutex
	seen map[string]time.Time
	max  int
}

// NewReplayCache bounds the number of live entries.
func NewReplayCache(max int) *ReplayCache {
	return &ReplayCache{seen: map[string]time.Time{}, max: max}
}

// Reserve records id until the given time. It returns false when the id is
// already live, or when the cache is full of live entries (fail closed).
func (c *ReplayCache) Reserve(id string, until, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if expiry, ok := c.seen[id]; ok && expiry.After(now) {
		return false
	}
	if len(c.seen) >= c.max {
		for key, expiry := range c.seen {
			if !expiry.After(now) {
				delete(c.seen, key)
			}
		}
		if len(c.seen) >= c.max {
			return false
		}
	}
	c.seen[id] = until
	return true
}

// Release forgets id.
func (c *ReplayCache) Release(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.seen, id)
}

// LoginSession returns the session values to store at OIDC sign-in, taken from
// the ID Token the token endpoint just returned to Forgejo (goth has already
// checked its iss, aud and exp). Nothing is returned without a sid or sub. The
// raw token is kept, when small enough, as the later id_token_hint.
func LoginSession(provider, idToken string) map[string]any {
	parts := strings.Split(idToken, ".")
	if provider == "" || len(parts) != 3 {
		return nil
	}
	payload, err := b64(parts[1])
	if err != nil {
		return nil
	}
	var claims struct {
		SID string `json:"sid"`
		Sub string `json:"sub"`
	}
	if json.Unmarshal(payload, &claims) != nil {
		return nil
	}
	values := map[string]any{SessionProvider: provider}
	if reference(claims.SID, 1024) {
		values[SessionSID] = claims.SID
	}
	if reference(claims.Sub, 512) {
		values[SessionSubject] = claims.Sub
	}
	if len(values) == 1 {
		return nil
	}
	if len(idToken) <= MaxIDTokenBytes {
		values[SessionIDToken] = idToken
	}
	return values
}

// Matches reports whether one decoded Forgejo session must end.
//
// With a sid only the sessions recorded with that IdP session id (and the same
// sub when the token carries one) match: other browsers of the same user stay
// signed in. A sub-only token means every session of that user at this client,
// so sessions recorded with the sub match, and so do sessions of uid -- the
// Forgejo account linked to that sub, or 0 when there is none -- which covers
// sessions established before this receiver recorded anything.
func Matches(data map[any]any, provider string, logout Logout, uid int64) bool {
	recorded, _ := data[SessionProvider].(string)
	sid, _ := data[SessionSID].(string)
	sub, _ := data[SessionSubject].(string)
	if logout.SID != "" {
		return recorded == provider && sid == logout.SID && (logout.Subject == "" || sub == logout.Subject)
	}
	if logout.Subject == "" {
		return false
	}
	if recorded == provider && sub == logout.Subject {
		return true
	}
	id, _ := data["uid"].(int64)
	return uid > 0 && id == uid
}

// Fingerprint is a short non-reversible label for logs; never log a raw sid.
func Fingerprint(value string) string {
	if value == "" {
		return "-"
	}
	sum := sha256.Sum256([]byte(value))
	return fmt.Sprintf("%x", sum[:6])
}

func b64(value string) ([]byte, error) {
	if strings.ContainsAny(value, "=+/") {
		return nil, ErrInvalid
	}
	return base64.RawURLEncoding.DecodeString(value)
}

// strictJSON decodes exactly one JSON value and rejects trailing data.
func strictJSON(data []byte, out any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(out); err != nil {
		return err
	}
	if decoder.More() {
		return ErrInvalid
	}
	return nil
}

func hasMember(object map[string]json.RawMessage, name string) bool {
	_, ok := object[name]
	return ok
}

func stringMember(object map[string]json.RawMessage, name string) string {
	var value string
	if raw, ok := object[name]; !ok || json.Unmarshal(raw, &value) != nil {
		return ""
	}
	return value
}

func numericDate(raw json.RawMessage) (time.Time, bool) {
	var value float64
	if len(raw) == 0 || json.Unmarshal(raw, &value) != nil || value <= 0 || math.IsInf(value, 0) || math.IsNaN(value) {
		return time.Time{}, false
	}
	seconds, fraction := math.Modf(value)
	return time.Unix(int64(seconds), int64(fraction*1e9)), true
}

func reference(value string, max int) bool {
	return value != "" && len(value) <= max && !strings.ContainsAny(value, "\x00\r\n")
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func httpsURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && u.Fragment == ""
}
