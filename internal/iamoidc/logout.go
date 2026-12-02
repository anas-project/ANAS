package iamoidc

import (
	"context"
	"encoding/json"
	"math"
	"net/url"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

func (o *OIDC) LogoutURL(state, callback string) (string, error) {
	u, ok := httpsURL(o.endSession)
	to, valid := httpsURL(callback)
	original, _ := url.Parse(o.config.Callback)
	if !ok || !valid || !flowPattern.MatchString(state) || to.Host != original.Host || to.Path != "/oidc/logout-callback" {
		return "", ErrAuthentication
	}
	q := u.Query()
	q.Set("client_id", o.config.ClientID)
	q.Set("post_logout_redirect_uri", callback)
	q.Set("state", state)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// Logout is a verified back-channel notification, never a browser identity.
type Logout struct {
	Issuer, ID, Anchor, SID string
	IssuedAt                time.Time
	// PolicyCutoff is set only for a verified CAEP policy revocation bound to
	// the same issuer/subject. Ordinary IAM logout must not stop background work.
	PolicyCutoff time.Time
}

func (o *OIDC) VerifyLogout(ctx context.Context, raw string) (Logout, error) {
	if raw == "" || len(raw) > 16384 {
		return Logout{}, ErrAuthentication
	}
	token, err := o.logoutVerifier.Verify(oidc.ClientContext(ctx, o.client), raw)
	if err != nil {
		return Logout{}, ErrAuthentication
	}
	var claims struct {
		ID      string                            `json:"jti"`
		SID     string                            `json:"sid"`
		AZP     string                            `json:"azp"`
		Issued  int64                             `json:"iat"`
		Expiry  *int64                            `json:"exp"`
		Nonce   json.RawMessage                   `json:"nonce"`
		Events  map[string]json.RawMessage        `json:"events"`
		Subject struct{ Format, Iss, Sub string } `json:"sub_id"`
	}
	if token.Claims(&claims) != nil || claims.ID == "" || len(claims.ID) > 256 || len(claims.SID) > 1024 || strings.ContainsAny(claims.ID+claims.SID, "\x00\r\n") ||
		(token.Subject == "" && claims.SID == "") || (token.Subject != "" && !validAnchor(token.Subject)) ||
		len(claims.Nonce) != 0 || (len(token.Audience) > 1 && claims.AZP != o.config.ClientID) || (claims.AZP != "" && claims.AZP != o.config.ClientID) {
		return Logout{}, ErrAuthentication
	}
	var event map[string]json.RawMessage
	if json.Unmarshal(claims.Events["http://schemas.openid.net/event/backchannel-logout"], &event) != nil || event == nil || len(event) != 0 {
		return Logout{}, ErrAuthentication
	}
	now, issued := time.Now(), time.Unix(claims.Issued, 0)
	if claims.Issued <= 0 || issued.After(now.Add(30*time.Second)) || issued.Before(now.Add(-5*time.Minute)) ||
		(claims.Expiry != nil && (*claims.Expiry <= now.Unix() || *claims.Expiry <= claims.Issued)) {
		return Logout{}, ErrAuthentication
	}
	out := Logout{Issuer: o.config.Issuer, ID: claims.ID, Anchor: token.Subject, SID: claims.SID, IssuedAt: issued}
	if raw, exists := claims.Events["https://schemas.openid.net/secevent/caep/event-type/session-revoked"]; exists {
		var policy struct {
			Entity    string  `json:"initiating_entity"`
			Timestamp float64 `json:"event_timestamp"`
		}
		if json.Unmarshal(raw, &policy) != nil || policy.Entity != "policy" || policy.Timestamp <= 0 ||
			math.IsNaN(policy.Timestamp) || math.IsInf(policy.Timestamp, 0) || policy.Timestamp > float64(issued.Unix()+5) ||
			token.Subject == "" || claims.SID != "" || claims.Subject.Format != "iss_sub" || claims.Subject.Iss != o.config.Issuer || claims.Subject.Sub != token.Subject {
			return Logout{}, ErrAuthentication
		}
		seconds, fraction := math.Modf(policy.Timestamp)
		out.PolicyCutoff = time.Unix(int64(seconds), int64(fraction*1e9))
	}
	return out, nil
}
