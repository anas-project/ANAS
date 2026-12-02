package dms

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/anas-project/ANAS/internal/directorymail"

	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

const nativeAdmissionSchema = "anas.mail-native-admission-runtime/v1"
const nativeAdmissionStateSchema = "anas.dms-native-admission/v1"
const nativeAdmissionSocket = "/var/spool/postfix/private/anas-native-admission.sock"
const nativeAdmissionSeal = "/run/anas-native-admission-generation.json"

// NativeInboundConfig is protected module configuration, never an HTTP target.
// Unset means no native admission authority; it does not prove no public native
// listener exists. This descriptor does not establish public reachability.
type NativeInboundConfig struct {
	Schema            string   `json:"schema"`
	Generation        string   `json:"generation"`
	SMTPHost          string   `json:"smtp_host"`
	ReceivingMode     string   `json:"receiving_mode,omitempty"`
	SMTPDServices     []string `json:"smtpd_services"`
	QueueRouteVersion string   `json:"queue_route_version"`
	AdmissionVersion  string   `json:"admission_version"`
	MaxAdmissions     int      `json:"max_admissions"`
	Domains           []string `json:"domains"`
}

func (NativeInboundConfig) String() string     { return "[private native admission configuration]" }
func (c NativeInboundConfig) GoString() string { return c.String() }

var nativeServiceID = regexp.MustCompile(`^[a-zA-Z0-9_.:-]{1,120}/(inet|unix|pass)$`)

func (c *NativeInboundConfig) Validate() error {
	if c == nil {
		return nil
	}
	if c.Schema != nativeAdmissionSchema || !uuid.MatchString(c.Generation) ||
		!sourceproof.PublicHostname(c.SMTPHost) ||
		c.QueueRouteVersion != "protocol-login-target/v1" ||
		c.AdmissionVersion != "rcpt-eom-atomic/v1" ||
		len(c.SMTPDServices) < 1 || len(c.SMTPDServices) > 8 ||
		c.MaxAdmissions < 1 || c.MaxAdmissions > 16384 || len(c.Domains) < 1 || len(c.Domains) > 100 {
		return ErrConflict
	}
	if c.ReceivingMode != "" && (c.ReceivingMode != "direct" || !slices.Contains(c.SMTPDServices, "smtp/inet")) {
		return ErrConflict
	}
	for i, domain := range c.Domains {
		canonical, err := directorymail.Domain(domain, "")
		if err != nil || canonical != domain || domain == ProtocolRealm || i > 0 && c.Domains[i-1] >= domain {
			return ErrConflict
		}
	}
	for i, id := range c.SMTPDServices {
		if !nativeServiceID.MatchString(id) || id == "127.0.0.1:2525/inet" ||
			i > 0 && c.SMTPDServices[i-1] >= id {
			return ErrConflict
		}
	}
	return nil
}

func ParseNativeInbound(value string, domains []string) (*NativeInboundConfig, error) {
	if value == "" {
		return nil, nil
	}
	if len(value) > 4096 || !nativeUniqueJSON([]byte(value)) {
		return nil, ErrConflict
	}
	d := json.NewDecoder(strings.NewReader(value))
	d.DisallowUnknownFields()
	var out NativeInboundConfig
	if d.Decode(&out) != nil {
		return nil, ErrConflict
	}
	managed := slices.Clone(domains)
	slices.Sort(managed)
	if out.Domains != nil && !slices.Equal(out.Domains, managed) {
		return nil, ErrConflict
	}
	out.Domains = managed
	if out.Validate() != nil {
		return nil, ErrConflict
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return nil, ErrConflict
	}
	return &out, nil
}

func nativeUniqueJSON(raw []byte) bool {
	d := json.NewDecoder(bytes.NewReader(raw))
	var value func() bool
	value = func() bool {
		token, err := d.Token()
		if err != nil {
			return false
		}
		switch token {
		case json.Delim('{'):
			seen := map[string]bool{}
			for d.More() {
				key, err := d.Token()
				name, ok := key.(string)
				if err != nil || !ok || seen[strings.ToLower(name)] {
					return false
				}
				seen[strings.ToLower(name)] = true
				if !value() {
					return false
				}
			}
			end, err := d.Token()
			return err == nil && end == json.Delim('}')
		case json.Delim('['):
			for d.More() {
				if !value() {
					return false
				}
			}
			end, err := d.Token()
			return err == nil && end == json.Delim(']')
		default:
			_, delim := token.(json.Delim)
			return !delim
		}
	}
	if !value() {
		return false
	}
	_, err := d.Token()
	return err == io.EOF
}

func nativeConfigDigest(c *NativeInboundConfig) string {
	if c == nil || c.Validate() != nil {
		return ""
	}
	raw, _ := json.Marshal(c)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func cloneNativeConfig(c *NativeInboundConfig) *NativeInboundConfig {
	if c == nil {
		return nil
	}
	copy := *c
	copy.SMTPDServices = slices.Clone(c.SMTPDServices)
	copy.Domains = slices.Clone(c.Domains)
	return &copy
}
