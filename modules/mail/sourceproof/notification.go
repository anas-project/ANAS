package sourceproof

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/idna"
)

const NotificationSchemaV2 = "anas.mail-notification/v2"
const NotificationPath = "/api/ingress/notify"

var notificationMessage = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)
var ErrNotification = errors.New("notification proof invalid")

// NotificationEndpoint is used for BOTH the signed destination and the actual
// HTTPS request. It never takes Host/Forwarded headers as deployment authority.
func NotificationEndpoint(origin string) (string, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Opaque != "" || u.User != nil ||
		u.Hostname() == "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		u.RawFragment != "" || u.RawPath != "" || u.Path != "" && u.Path != "/" ||
		len(origin) > 300 || strings.ContainsAny(origin, "\x00\r\n") || strings.HasSuffix(u.Host, ":") {
		return "", ErrNotification
	}
	host := strings.ToLower(u.Hostname())
	if strings.Contains(host, "%") {
		return "", ErrNotification
	}
	if ip := net.ParseIP(host); ip != nil {
		host = ip.String()
	} else {
		host, err = idna.Lookup.ToASCII(host)
		if err != nil || host == "" || strings.ContainsAny(host, "/\\@: ") {
			return "", ErrNotification
		}
		host = strings.ToLower(host)
	}
	port := u.Port()
	if port != "" {
		n, e := strconv.Atoi(port)
		if e != nil || n < 1 || n > 65535 {
			return "", ErrNotification
		}
		port = strconv.Itoa(n)
		if port == "443" {
			port = ""
		}
	}
	if port != "" {
		host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return "https://" + host + NotificationPath, nil
}

type notificationWire struct {
	Schema     string `json:"schema"`
	SourceID   string `json:"source_id"`
	Generation string `json:"generation"`
	ID         string `json:"notification_id"`
	MessageID  string `json:"message_id"`
	MailboxID  string `json:"mailbox_id"`
	Endpoint   string `json:"endpoint"`
}

// NotificationReceipt has no JSON-importable proof fields. Only the actual
// signature verifier can issue it. It proves an authenticated hint, never
// source storage, native delivery, or final outbound receipt.
type NotificationReceipt struct {
	fields   NotificationReceiptFields
	verified bool
}

type NotificationReceiptFields struct {
	SourceID, Generation, ID, MessageID, MailboxID string
	Endpoint, BodySHA256, LegacyBodySHA256         string
	SignedAt, CheckedAt                            time.Time
}

func (NotificationReceipt) String() string     { return "[private authenticated notification receipt]" }
func (r NotificationReceipt) GoString() string { return r.String() }
func (r NotificationReceipt) Fields() (NotificationReceiptFields, bool) {
	return r.fields, r.verified
}

func notificationV2Fields(raw []byte) bool {
	d := json.NewDecoder(bytes.NewReader(raw))
	open, err := d.Token()
	if err != nil || open != json.Delim('{') {
		return false
	}
	keys := map[string]bool{"schema": false, "source_id": false, "generation": false, "notification_id": false, "message_id": false, "mailbox_id": false, "endpoint": false}
	for d.More() {
		key, e := d.Token()
		name, ok := key.(string)
		seen, exists := keys[name]
		var value string
		if e != nil || !ok || !exists || seen || d.Decode(&value) != nil {
			return false
		}
		keys[name] = true
	}
	end, err := d.Token()
	if err != nil || end != json.Delim('}') {
		return false
	}
	if _, err = d.Token(); err != io.EOF {
		return false
	}
	for _, seen := range keys {
		if !seen {
			return false
		}
	}
	return true
}

// expectedEndpoint comes from protected deployment configuration. Neither
// request headers nor a caller-supplied report can choose this destination.
func AuthenticateNotificationV2(raw []byte, timestamp, signature, secret, expectedEndpoint string, now time.Time) (NotificationReceipt, error) {
	var zero NotificationReceipt
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	canonical, endpointErr := NotificationEndpoint(strings.TrimSuffix(expectedEndpoint, NotificationPath))
	if len(raw) == 0 || len(raw) > 4096 || !notificationV2Fields(raw) ||
		err != nil || strconv.FormatInt(ts, 10) != timestamp || now.IsZero() ||
		ts < now.Unix()-300 || ts > now.Unix()+300 ||
		endpointErr != nil || canonical != expectedEndpoint ||
		len(secret) != 64 || len(signature) != 64 {
		return zero, ErrNotification
	}
	key, keyErr := hex.DecodeString(secret)
	sig, sigErr := hex.DecodeString(signature)
	if keyErr != nil || sigErr != nil || hex.EncodeToString(key) != secret || hex.EncodeToString(sig) != signature {
		return zero, ErrNotification
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(timestamp + "."))
	_, _ = mac.Write(raw)
	if !hmac.Equal(mac.Sum(nil), sig) {
		return zero, ErrNotification
	}
	var wire notificationWire
	if json.Unmarshal(raw, &wire) != nil || wire.Schema != NotificationSchemaV2 ||
		wire.Endpoint != expectedEndpoint || !uuid.MatchString(wire.SourceID) ||
		!uuid.MatchString(wire.Generation) || !uuid.MatchString(wire.ID) ||
		!uuid.MatchString(wire.MailboxID) || !notificationMessage.MatchString(wire.MessageID) {
		return zero, ErrNotification
	}
	sum := sha256.Sum256(raw)
	// A lost v1 ACK may be retried as v2 without changing the original durable
	// row or retroactively qualifying that old row as endpoint-bound evidence.
	var old struct {
		Schema     string `json:"schema"`
		SourceID   string `json:"source_id"`
		Generation string `json:"generation"`
		ID         string `json:"notification_id"`
		MessageID  string `json:"message_id"`
		MailboxID  string `json:"mailbox_id"`
	}
	old.Schema, old.SourceID, old.Generation, old.ID, old.MessageID, old.MailboxID = "anas.mail-notification/v1", wire.SourceID, wire.Generation, wire.ID, wire.MessageID, wire.MailboxID
	legacy, _ := json.Marshal(old)
	oldSum := sha256.Sum256(legacy)
	return NotificationReceipt{verified: true, fields: NotificationReceiptFields{
		SourceID: wire.SourceID, Generation: wire.Generation, ID: wire.ID,
		MessageID: wire.MessageID, MailboxID: wire.MailboxID, Endpoint: wire.Endpoint,
		BodySHA256: hex.EncodeToString(sum[:]), LegacyBodySHA256: hex.EncodeToString(oldSum[:]),
		SignedAt: time.Unix(ts, 0).UTC(), CheckedAt: now.UTC(),
	}}, nil
}
