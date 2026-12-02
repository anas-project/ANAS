package sourceproof

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/mail"
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"time"
)

const DirectExternalEML = "nas-direct-external-eml"
const DirectMaximumMessage = 65536

// These private types are carried only on the existing authenticated DMS API or
// in the original private verification ledger. They are not report imports.
// ServerTLS describes the authenticated Postfix observation; it makes no claim
// that the external sender verified a certificate or chose a particular DNS MX.
type DirectPolicy struct {
	Generation          string `json:"generation"`
	ConfigurationSHA256 string `json:"configuration_sha256"`
	SMTPHost            string `json:"smtp_host"`
}

func (p DirectPolicy) Valid() bool {
	return uuid.MatchString(p.Generation) && digest.MatchString(p.ConfigurationSHA256) && PublicHostname(p.SMTPHost)
}

type DirectSMTP struct {
	Peer        string    `json:"peer"`
	PeerPort    uint16    `json:"peer_port"`
	TLSVersion  string    `json:"tls_version"`
	Cipher      string    `json:"cipher"`
	CipherBits  int       `json:"cipher_bits"`
	ConnectedAt time.Time `json:"connected_at"`
	ReceivedAt  time.Time `json:"received_at"`
}

func (s DirectSMTP) Valid() bool {
	ip, err := netip.ParseAddr(s.Peer)
	return err == nil && ip.String() == s.Peer && GloballyRoutable(ip) && s.PeerPort > 0 &&
		(s.TLSVersion == "TLSv1.2" || s.TLSVersion == "TLSv1.3") && len(s.Cipher) > 0 && len(s.Cipher) <= 128 &&
		!strings.ContainsAny(s.Cipher, "\x00\r\n \t") && s.CipherBits >= 128 && s.CipherBits <= 512 &&
		!s.ConnectedAt.IsZero() && !s.ReceivedAt.Before(s.ConnectedAt)
}

type DirectQuery struct {
	Schema    string             `json:"schema"`
	CanaryID  string             `json:"canary_id"`
	Mode      string             `json:"mode"`
	Policy    DirectPolicy       `json:"policy"`
	Pin       NativeRecipientPin `json:"pin"`
	CreatedAt time.Time          `json:"created_at"`
	ExpiresAt time.Time          `json:"expires_at"`
	Raw       []byte             `json:"raw"`
}

func (DirectQuery) String() string     { return "[private direct canary query]" }
func (q DirectQuery) GoString() string { return q.String() }
func (q DirectQuery) Valid() bool {
	if q.Schema != "anas.native-direct-canary-query/v1" || q.Mode != DirectExternalEML || !uuid.MatchString(q.CanaryID) || !q.Policy.Valid() ||
		!q.Pin.ValidManaged(q.Policy.Generation) || q.CreatedAt.IsZero() || !q.ExpiresAt.After(q.CreatedAt) || q.ExpiresAt.Sub(q.CreatedAt) > 15*time.Minute || len(q.Raw) < 1 || len(q.Raw) > 4096 {
		return false
	}
	m, err := mail.ReadMessage(bytes.NewReader(q.Raw))
	if err != nil {
		return false
	}
	return len(m.Header["Message-Id"]) == 1 && m.Header.Get("Message-Id") == "<anas-inbound-"+q.CanaryID+"@verification.invalid>" &&
		m.Header.Get("To") == "<"+q.Pin.Address+">" && DirectMessageMatches(q.Raw, q.Raw)
}
func DirectDigest(raw []byte) string { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }
func DirectBody(raw []byte) ([]byte, error) {
	m, e := mail.ReadMessage(bytes.NewReader(raw))
	if e != nil {
		return nil, ErrInvalid
	}
	b, e := io.ReadAll(io.LimitReader(m.Body, DirectMaximumMessage+1))
	if e != nil || len(b) > DirectMaximumMessage {
		return nil, ErrInvalid
	}
	return b, nil
}

// Full original MIME fields and full body must match. Delivery may prepend
// transport headers; neither a visible marker nor Message-ID alone is proof.
func DirectMessageMatches(original, actual []byte) bool {
	if len(original) < 1 || len(original) > 4096 || len(actual) < 1 || len(actual) > DirectMaximumMessage {
		return false
	}
	a, e := mail.ReadMessage(bytes.NewReader(original))
	if e != nil {
		return false
	}
	b, e := mail.ReadMessage(bytes.NewReader(actual))
	if e != nil {
		return false
	}
	for _, k := range []string{"From", "To", "Date", "Message-Id", "Mime-Version", "Content-Type", "Content-Transfer-Encoding", "Subject"} {
		if len(a.Header[k]) != 1 || len(b.Header[k]) != 1 || a.Header[k][0] != b.Header[k][0] {
			return false
		}
	}
	if len(b.Header["Cc"]) != 0 || len(b.Header["Bcc"]) != 0 {
		return false
	}
	want, e := io.ReadAll(io.LimitReader(a.Body, 4097))
	if e != nil || len(want) > 4096 {
		return false
	}
	got, e := io.ReadAll(io.LimitReader(b.Body, 4097))
	return e == nil && bytes.Equal(bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n")), bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")))
}

type DirectReceipt struct {
	Schema               string          `json:"schema"`
	Query                DirectQuery     `json:"query"`
	QueueID              string          `json:"queue_id"`
	Sequence             int64           `json:"sequence"`
	AdmissionNonceSHA256 string          `json:"admission_nonce_sha256"`
	WireSHA256           string          `json:"wire_sha256"`
	Peer                 NativeQueuePeer `json:"native_peer"`
	ServerTLS            DirectSMTP      `json:"server_tls"`
	GUID                 string          `json:"guid"`
	Raw                  []byte          `json:"raw"`
	RawSHA256            string          `json:"raw_sha256"`
	CheckedAt            time.Time       `json:"checked_at"`
}

func (DirectReceipt) String() string     { return "[private actual native direct canary receipt]" }
func (v DirectReceipt) GoString() string { return v.String() }
func (r DirectReceipt) ValidAt(now time.Time) bool {
	q := r.Query
	return r.Schema == "anas.native-direct-stored-receipt/v1" && q.Valid() && nativeProofQueue.MatchString(r.QueueID) && r.Sequence > 0 &&
		digest.MatchString(r.AdmissionNonceSHA256) && digest.MatchString(r.WireSHA256) && nativeProofProcess(r.Peer.Process, "smtpd") &&
		nativeProofProcess(r.Peer.Master, "master") && strings.HasPrefix(r.Peer.Instance, "pid:[") && len(r.Peer.Instance) < 128 &&
		r.Peer.Service == "smtp/inet" && digest.MatchString(r.Peer.RuntimeSHA256) && r.ServerTLS.Valid() &&
		!r.ServerTLS.ReceivedAt.Before(q.CreatedAt) && r.ServerTLS.ReceivedAt.Before(q.ExpiresAt) &&
		len(r.GUID) > 0 && len(r.GUID) <= 512 && !strings.ContainsAny(r.GUID, "\x00\r\n\t /\\\"*") && !strings.HasPrefix(r.GUID, "-") && r.GUID != "." && r.GUID != ".." &&
		r.RawSHA256 == DirectDigest(r.Raw) && DirectMessageMatches(q.Raw, r.Raw) && !r.CheckedAt.Before(r.ServerTLS.ReceivedAt) &&
		!r.CheckedAt.After(now) && now.Sub(r.CheckedAt) <= 20*time.Second && r.CheckedAt.Before(q.ExpiresAt)
}

type DirectMX struct {
	Host       string `json:"host"`
	Preference uint16 `json:"preference"`
	TTL        uint32 `json:"ttl"`
}
type DirectAddress struct {
	Address   string    `json:"address"`
	TTL       uint32    `json:"ttl"`
	SMTP      string    `json:"smtp"`
	TLS       string    `json:"tls"`
	CheckedAt time.Time `json:"checked_at"`
}
type DirectPublic struct {
	Domain    string          `json:"domain"`
	Host      string          `json:"host"`
	MX        []DirectMX      `json:"mx"`
	Addresses []DirectAddress `json:"addresses"`
	StartedAt time.Time       `json:"started_at"`
	CheckedAt time.Time       `json:"checked_at"`
	ExpiresAt time.Time       `json:"expires_at"`
}

func (DirectPublic) String() string     { return "[private direct DNS and NAS certificate observation]" }
func (p DirectPublic) GoString() string { return p.String() }
func (p DirectPublic) ValidAt(domain, host string, now time.Time) bool {
	if p.Domain != domain || p.Host != host || !PublicHostname(domain) || !PublicHostname(host) || len(p.MX) < 1 || len(p.MX) > 8 || len(p.Addresses) < 1 || len(p.Addresses) > 8 ||
		p.StartedAt.IsZero() || p.CheckedAt.Before(p.StartedAt) || p.CheckedAt.After(now) || !now.Before(p.ExpiresAt) || p.ExpiresAt.After(p.CheckedAt.Add(PublicObservationMaxAge)) {
		return false
	}
	seen := map[string]bool{}
	for _, m := range p.MX {
		if m.Host != host || m.TTL == 0 || p.ExpiresAt.After(p.CheckedAt.Add(time.Duration(m.TTL)*time.Second)) {
			return false
		}
	}
	for _, a := range p.Addresses {
		ip, e := netip.ParseAddr(a.Address)
		if e != nil || ip.String() != a.Address || !GloballyRoutable(ip) || seen[a.Address] || a.TTL == 0 || a.SMTP != "smtp-greeting" || a.TLS != "verified" ||
			a.CheckedAt.Before(p.StartedAt) || a.CheckedAt.After(p.CheckedAt) || p.ExpiresAt.After(p.CheckedAt.Add(time.Duration(a.TTL)*time.Second)) {
			return false
		}
		seen[a.Address] = true
	}
	return true
}
func (p DirectPublic) RejectsKnownLocalPeer(peer string) bool {
	ip, err := netip.ParseAddr(peer)
	if err != nil {
		return true
	}
	return slices.ContainsFunc(p.Addresses, func(a DirectAddress) bool {
		known, e := netip.ParseAddr(a.Address)
		return e != nil || known.Unmap() == ip.Unmap()
	})
}

// Runtime continuity is a separate present-tense observation. It never gives
// the old SMTP receipt, GUID or MIME a new delivery time.
type DirectRuntimeQuery struct {
	Query                DirectQuery     `json:"query"`
	QueueID              string          `json:"queue_id"`
	Sequence             int64           `json:"sequence"`
	AdmissionNonceSHA256 string          `json:"admission_nonce_sha256"`
	WireSHA256           string          `json:"wire_sha256"`
	Peer                 NativeQueuePeer `json:"native_peer"`
}

func (DirectRuntimeQuery) String() string     { return "[private direct runtime query]" }
func (q DirectRuntimeQuery) GoString() string { return q.String() }
func (r DirectReceipt) RuntimeQuery() DirectRuntimeQuery {
	return DirectRuntimeQuery{Query: r.Query, QueueID: r.QueueID, Sequence: r.Sequence, AdmissionNonceSHA256: r.AdmissionNonceSHA256, WireSHA256: r.WireSHA256, Peer: r.Peer}
}
func (q DirectRuntimeQuery) Valid() bool {
	return q.Query.Valid() && nativeProofQueue.MatchString(q.QueueID) && q.Sequence > 0 && digest.MatchString(q.AdmissionNonceSHA256) && digest.MatchString(q.WireSHA256) && nativeProofProcess(q.Peer.Process, "smtpd") && nativeProofProcess(q.Peer.Master, "master") && strings.HasPrefix(q.Peer.Instance, "pid:[") && len(q.Peer.Instance) < 128 && q.Peer.Service == "smtp/inet" && digest.MatchString(q.Peer.RuntimeSHA256)
}

type DirectRuntimeObservation struct {
	Schema    string             `json:"schema"`
	Query     DirectRuntimeQuery `json:"query"`
	CheckedAt time.Time          `json:"checked_at"`
}

func (DirectRuntimeObservation) String() string {
	return "[private direct runtime continuity observation]"
}
func (r DirectRuntimeObservation) GoString() string { return r.String() }
func (r DirectRuntimeObservation) ValidAt(q DirectRuntimeQuery, now time.Time) bool {
	return r.Schema == "anas.native-direct-runtime-observation/v1" && q.Valid() && reflect.DeepEqual(r.Query, q) && !r.CheckedAt.IsZero() && !r.CheckedAt.After(now) && now.Sub(r.CheckedAt) <= time.Minute
}
