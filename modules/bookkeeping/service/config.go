package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/anas-project/ANAS/modules/bookkeeping/ledger"
)

type Config struct {
	MailAccess       *MailAccessConfig `json:"mail_access,omitempty"`
	Listen           string            `json:"listen"`
	URL              string            `json:"url"`
	DatabaseURL      string            `json:"database_url"`
	Issuer           string            `json:"issuer"`
	ClientID         string            `json:"client_id"`
	ClientSecret     string            `json:"client_secret,omitempty"`
	TokenAuthMethod  string            `json:"token_auth_method"`
	CAFile           string            `json:"ca_file,omitempty"`
	ANAS             bool              `json:"anas"`
	MaxOriginalBytes int64             `json:"max_original_bytes,omitempty"`
	// DefaultLanguage is the ANAS deployment default (DEFAULT_LANGUAGE), used
	// only when neither ?lang, a remembered choice nor Accept-Language applies.
	DefaultLanguage string `json:"default_language,omitempty"`
}

var errConfig = errors.New("invalid private bookkeeping configuration")

func secureURL(value string) (*url.URL, bool) {
	u, err := url.Parse(value)
	return u, err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && len(value) <= 2048 && !strings.ContainsAny(value, "\x00\r\n")
}
func (c Config) validate() error {
	if c.MailAccess != nil && (!c.ANAS || c.MailAccess.validate() != nil) {
		return errConfig
	}
	if len(c.DefaultLanguage) > 64 || strings.ContainsAny(c.DefaultLanguage, "\x00\r\n") {
		return errConfig
	}
	if c.MaxOriginalBytes < 0 || c.MaxOriginalBytes > ledger.OriginalByteaLimit {
		return errConfig
	}
	u, ok := secureURL(c.URL)
	if !ok || u.Path != "" || u.RawPath != "" {
		return errConfig
	}
	if _, ok = secureURL(c.Issuer); !ok || c.DatabaseURL == "" || c.ClientID == "" || len(c.ClientID) > 256 || strings.ContainsAny(c.ClientID+c.ClientSecret, "\x00\r\n") {
		return errConfig
	}
	host, port, err := net.SplitHostPort(c.Listen)
	if err != nil || net.ParseIP(host) == nil || port == "" {
		return errConfig
	}
	switch c.TokenAuthMethod {
	case "none":
		if c.ClientSecret != "" {
			return errConfig
		}
	case "client_secret_basic", "client_secret_post":
		if c.ClientSecret == "" {
			return errConfig
		}
	default:
		return errConfig
	}
	return nil
}

func (c Config) originalLimit() int64 {
	if c.MaxOriginalBytes == 0 {
		return ledger.DefaultOriginalMaxBytes
	}
	return c.MaxOriginalBytes
}
func loadConfig(path string) (Config, error) {
	var c Config
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 65536 {
		return c, errConfig
	}
	f, err := os.Open(path)
	if err != nil {
		return c, errConfig
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) || !opened.Mode().IsRegular() || opened.Mode().Perm()&0077 != 0 || opened.Size() > 65536 {
		return c, errConfig
	}
	d := json.NewDecoder(io.LimitReader(f, 65537))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil {
		return Config{}, errConfig
	}
	var extra any
	if d.Decode(&extra) != io.EOF || c.validate() != nil {
		return Config{}, errConfig
	}
	return c, nil
}
func identityClient(c Config) (*http.Client, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	if c.CAFile != "" {
		pem, err := os.ReadFile(c.CAFile)
		if err != nil {
			return nil, errConfig
		}
		roots, err := x509.SystemCertPool()
		if err != nil {
			roots = x509.NewCertPool()
		}
		if !roots.AppendCertsFromPEM(pem) {
			return nil, errConfig
		}
		transport.TLSClientConfig.RootCAs = roots
	}
	return &http.Client{Transport: transport, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, nil
}
