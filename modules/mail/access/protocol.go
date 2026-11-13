// Package access contains the versioned Mail Access wire format. It has no
// database, directory, filesystem or application identity authority.
package access

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const Version = "anas.mail.event/v1"
const SignatureLifetime = 5 * time.Minute

var ErrInvalid = errors.New("invalid mail access message")
var UUID = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)

type Limits struct {
	PageSize            int   `json:"page_size"`
	MaxPageSize         int   `json:"max_page_size"`
	BodyPushBytes       int64 `json:"body_push_bytes"`
	SnapshotBytes       int64 `json:"snapshot_bytes"`
	SnapshotSeconds     int64 `json:"snapshot_seconds"`
	RetryInitialSeconds int64 `json:"retry_initial_seconds"`
	RetryMaxSeconds     int64 `json:"retry_max_seconds"`
	RetryStopSeconds    int64 `json:"retry_stop_seconds"`
	RevocationSeconds   int64 `json:"revocation_seconds"`
}

func DefaultLimits() Limits {
	return Limits{PageSize: 50, MaxPageSize: 200, BodyPushBytes: 1 << 20, SnapshotBytes: 1 << 30, SnapshotSeconds: 7 * 86400, RetryInitialSeconds: 30, RetryMaxSeconds: 3600, RetryStopSeconds: 7 * 86400, RevocationSeconds: 30}
}
func (l Limits) Validate() error {
	if l.PageSize < 1 || l.MaxPageSize < l.PageSize || l.MaxPageSize > 10000 || l.BodyPushBytes < 1 || l.BodyPushBytes > 64<<20 || l.SnapshotBytes < 1 || l.SnapshotSeconds < 1 || l.RetryInitialSeconds < 1 || l.RetryMaxSeconds < l.RetryInitialSeconds || l.RetryStopSeconds < l.RetryMaxSeconds || l.RevocationSeconds < 1 {
		return ErrInvalid
	}
	for _, seconds := range []int64{l.SnapshotSeconds, l.RetryInitialSeconds, l.RetryMaxSeconds, l.RetryStopSeconds, l.RevocationSeconds} {
		if seconds > int64((1<<63-1)/time.Second) {
			return ErrInvalid
		}
	}
	return nil
}
func (l Limits) RetryDelay(attempt int) time.Duration {
	seconds := l.RetryInitialSeconds
	for i := 1; i < attempt && seconds < l.RetryMaxSeconds; i++ {
		if seconds > l.RetryMaxSeconds/2 {
			seconds = l.RetryMaxSeconds
		} else {
			seconds *= 2
		}
	}
	return time.Duration(seconds) * time.Second
}

type Attachment struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	MediaType string `json:"media_type"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	URL       string `json:"url,omitempty"`
}
type Body struct {
	Text string `json:"text"`
	HTML string `json:"html"`
}
type Event struct {
	Version              string       `json:"version"`
	ProviderID           string       `json:"provider_id"`
	ApplicationID        string       `json:"application_id"`
	SubscriptionID       string       `json:"subscription_id"`
	AuthorizationVersion int64        `json:"authorization_version"`
	IdentityDomain       string       `json:"identity_domain"`
	OwnerAnchor          string       `json:"owner_anchor"`
	MailboxID            string       `json:"mailbox_id"`
	MessageID            string       `json:"message_id"`
	EventID              string       `json:"event_id"`
	Sequence             int64        `json:"sequence"`
	Mode                 string       `json:"mode"`
	ContentStatus        string       `json:"content_status"`
	ContentURL           string       `json:"content_url,omitempty"`
	BodyURL              string       `json:"body_url,omitempty"`
	RawURL               string       `json:"raw_url,omitempty"`
	SourceURL            string       `json:"source_url,omitempty"`
	ExpiresAt            *time.Time   `json:"expires_at,omitempty"`
	Body                 *Body        `json:"body,omitempty"`
	Attachments          []Attachment `json:"attachments,omitempty"`
}

func (e Event) Validate() error {
	for _, id := range []string{e.ProviderID, e.ApplicationID, e.SubscriptionID, e.OwnerAnchor, e.MailboxID, e.MessageID, e.EventID} {
		if !UUID.MatchString(id) {
			return ErrInvalid
		}
	}
	if e.Version != Version || e.AuthorizationVersion < 1 || e.Sequence < 1 || len(e.IdentityDomain) > 1024 || len(e.IdentityDomain) < 9 || (e.Mode != "body" && e.Mode != "notification") {
		return ErrInvalid
	}
	if e.Mode == "notification" && (e.Body != nil || len(e.Attachments) > 0) {
		return ErrInvalid
	}
	if e.ContentStatus != "available" && e.ContentStatus != "pending_fetch" && e.ContentStatus != "capacity_exceeded" && e.ContentStatus != "expired" && e.ContentStatus != "source_unavailable" {
		return ErrInvalid
	}
	return nil
}

// Decode rejects duplicate fields as well as unknown fields and trailing JSON.
func Decode(raw []byte, out any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	var value func() error
	value = func() error {
		t, err := d.Token()
		if err != nil {
			return err
		}
		if t == json.Delim('{') {
			seen := map[string]bool{}
			for d.More() {
				k, err := d.Token()
				if err != nil {
					return err
				}
				key, ok := k.(string)
				if !ok || key != strings.ToLower(key) || seen[key] {
					return ErrInvalid
				}
				seen[key] = true
				if err = value(); err != nil {
					return err
				}
			}
			t, err = d.Token()
			if err != nil || t != json.Delim('}') {
				return ErrInvalid
			}
		} else if t == json.Delim('[') {
			for d.More() {
				if err = value(); err != nil {
					return err
				}
			}
			t, err = d.Token()
			if err != nil || t != json.Delim(']') {
				return ErrInvalid
			}
		} else if _, ok := t.(json.Delim); ok {
			return ErrInvalid
		}
		return nil
	}
	if err := value(); err != nil {
		return ErrInvalid
	}
	if _, err := d.Token(); err != io.EOF {
		return ErrInvalid
	}
	d = json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(out) != nil {
		return ErrInvalid
	}
	return nil
}

func ParseLimits(raw string) (Limits, error) {
	l := DefaultLimits()
	if raw == "" {
		raw = "{}"
	}
	if Decode([]byte(raw), &l) != nil || l.Validate() != nil {
		return Limits{}, ErrInvalid
	}
	return l, nil
}

func KeyID(public ed25519.PublicKey) string {
	sum := sha256.Sum256(public)
	return hex.EncodeToString(sum[:])
}
func signatureInput(target, stamp, attempt string, raw []byte) []byte {
	sum := sha256.Sum256(raw)
	return []byte("anas.mail.signature/v1\n" + target + "\n" + stamp + "\n" + attempt + "\n" + hex.EncodeToString(sum[:]))
}
func Sign(headers http.Header, target, attempt string, now time.Time, private ed25519.PrivateKey, raw []byte) error {
	u, err := url.Parse(target)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || !UUID.MatchString(attempt) || len(private) != ed25519.PrivateKeySize {
		return ErrInvalid
	}
	stamp := strconv.FormatInt(now.Unix(), 10)
	headers.Set("X-ANAS-Mail-Key", KeyID(private.Public().(ed25519.PublicKey)))
	headers.Set("X-ANAS-Mail-Time", stamp)
	headers.Set("X-ANAS-Mail-Attempt", attempt)
	headers.Set("X-ANAS-Mail-Signature", base64.RawURLEncoding.EncodeToString(ed25519.Sign(private, signatureInput(target, stamp, attempt, raw))))
	return nil
}
func Verify(headers http.Header, target string, now time.Time, public ed25519.PublicKey, raw []byte) (string, error) {
	for _, k := range []string{"X-ANAS-Mail-Key", "X-ANAS-Mail-Time", "X-ANAS-Mail-Attempt", "X-ANAS-Mail-Signature"} {
		if len(headers.Values(k)) != 1 {
			return "", ErrInvalid
		}
	}
	stamp := headers.Get("X-ANAS-Mail-Time")
	seconds, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil || strconv.FormatInt(seconds, 10) != stamp || now.Sub(time.Unix(seconds, 0)) > SignatureLifetime || time.Unix(seconds, 0).Sub(now) > time.Minute {
		return "", ErrInvalid
	}
	attempt := headers.Get("X-ANAS-Mail-Attempt")
	sig, err := base64.RawURLEncoding.DecodeString(headers.Get("X-ANAS-Mail-Signature"))
	if err != nil || !UUID.MatchString(attempt) || len(public) != ed25519.PublicKeySize || headers.Get("X-ANAS-Mail-Key") != KeyID(public) || !ed25519.Verify(public, signatureInput(target, stamp, attempt, raw), sig) {
		return "", ErrInvalid
	}
	return attempt, nil
}

func EventPath(subscription, event string) string {
	return fmt.Sprintf("/api/mail/v1/subscriptions/%s/events/%s", subscription, event)
}
