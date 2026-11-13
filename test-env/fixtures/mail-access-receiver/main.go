// TEST_CASES: MAILACCESS-T-034
// A temporary, private acceptance receiver; never a production mail service.
package main

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/anas-project/ANAS/modules/mail/access"
)

type config struct {
	Root               string   `json:"root"`
	Listen             string   `json:"listen"`
	CaptureListen      string   `json:"capture_listen"`
	Target             string   `json:"target"`
	Provider           string   `json:"provider"`
	ConnectIP          string   `json:"connect_ip"`
	ApplicationID      string   `json:"application_id"`
	ApplicationSecret  string   `json:"application_secret"`
	ProviderID         string   `json:"provider_id"`
	IdentityDomain     string   `json:"identity_domain"`
	OwnerAnchor        string   `json:"owner_anchor"`
	MailboxIDs         []string `json:"mailbox_ids"`
	CAFile             string   `json:"ca_file"`
	CertFile           string   `json:"cert_file"`
	KeyFile            string   `json:"key_file"`
	BadCertFile        string   `json:"bad_cert_file"`
	BadKeyFile         string   `json:"bad_key_file"`
	ControlFile        string   `json:"control_file"`
	StatsFile          string   `json:"stats_file"`
	InboxDir           string   `json:"inbox_dir"`
	CallbackStatesFile string   `json:"callback_states_file"`
}
type control struct {
	BadTLS   bool `json:"bad_tls"`
	Redirect bool `json:"redirect"`
	DropACK  bool `json:"drop_ack"`
}
type stats struct {
	Handshakes             int    `json:"handshakes"`
	Requests               int    `json:"requests"`
	Redirects              int    `json:"redirects"`
	Captures               int    `json:"captures"`
	ValidAttempts          int    `json:"valid_attempts"`
	UniqueEvents           int    `json:"unique_events"`
	DroppedACKs            int    `json:"dropped_acks"`
	Rejected               int    `json:"rejected"`
	ConfigurationCallbacks int    `json:"configuration_callbacks"`
	LastEventID            string `json:"last_event_id"`
	LastKeyID              string `json:"last_key_id"`
	LastMode               string `json:"last_mode"`
	LastBodyPresent        bool   `json:"last_body_present"`
	LastAttachmentCount    int    `json:"last_attachment_count"`
}
type receiver struct {
	path               string
	initial            config
	trusted, untrusted tls.Certificate
	client             *http.Client
	mu                 sync.Mutex
	stats              stats
}
type receipt struct {
	Event   access.Event    `json:"event"`
	Headers http.Header     `json:"headers"`
	Raw     json.RawMessage `json:"raw"`
	SHA256  string          `json:"sha256"`
}

func privateJSON(path string, out any) error {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 65536 {
		return errors.New("private fixture input required")
	}
	file, err := os.Open(path)
	if err != nil {
		return errors.New("fixture input unavailable")
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	var extra any
	if decoder.Decode(out) != nil || decoder.Decode(&extra) != io.EOF {
		return errors.New("fixture JSON invalid")
	}
	return nil
}
func inside(root, path string) bool {
	return filepath.IsAbs(path) && strings.HasPrefix(filepath.Clean(path), filepath.Clean(root)+string(os.PathSeparator))
}
func load(path string) (config, error) {
	var c config
	if err := privateJSON(path, &c); err != nil {
		return c, err
	}
	if !regexp.MustCompile(`^/data/anas-mail-matrix-[0-9]{8}-[a-f0-9]{6}$`).MatchString(c.Root) || !inside(c.Root, path) {
		return c, errors.New("isolated fixture root required")
	}
	if c.ConnectIP != "10.254.94.2" || c.Listen != c.ConnectIP+":29446" || c.CaptureListen != c.ConnectIP+":29447" || c.Target != "https://bookkeeping.mailaccess.test:29446/api/mail/webhook" || c.Provider != "https://mail.mailaccess.test:29445/api/mail/v1" {
		return c, errors.New("isolated fixture endpoints required")
	}
	if !regexp.MustCompile(`^mwa_[a-f0-9]{64}$`).MatchString(c.ApplicationSecret) || !strings.HasPrefix(c.IdentityDomain, "ldap-dn:") || len(c.MailboxIDs) == 0 {
		return c, errors.New("fixture binding invalid")
	}
	for _, id := range append([]string{c.ApplicationID, c.ProviderID, c.OwnerAnchor}, c.MailboxIDs...) {
		if !access.UUID.MatchString(id) {
			return c, errors.New("fixture binding invalid")
		}
	}
	for _, p := range []string{c.CAFile, c.CertFile, c.KeyFile, c.BadCertFile, c.BadKeyFile, c.ControlFile, c.StatsFile, c.InboxDir, c.CallbackStatesFile} {
		if !inside(c.Root, p) {
			return c, errors.New("fixture file outside root")
		}
	}
	return c, nil
}
func atomicJSON(path string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".receiver-")
	if err != nil {
		return err
	}
	temporary := file.Name()
	defer os.Remove(temporary)
	if _, err = file.Write(raw); err == nil {
		err = file.Sync()
	}
	closed := file.Close()
	if err == nil {
		err = closed
	}
	if err != nil {
		return err
	}
	if err = os.Rename(temporary, path); err != nil {
		return err
	}
	directory, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}
func (h *receiver) current() (config, error) {
	c, err := load(h.path)
	if err != nil {
		return c, err
	}
	check := c
	check.ApplicationSecret = h.initial.ApplicationSecret
	left, _ := json.Marshal(check)
	right, _ := json.Marshal(h.initial)
	if string(left) != string(right) {
		return c, errors.New("fixture identity changed")
	}
	return c, nil
}
func (h *receiver) change(update func(*stats)) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	update(&h.stats)
	return atomicJSON(h.initial.StatsFile, h.stats)
}
func (h *receiver) readControl() (control, error) {
	var c control
	err := privateJSON(h.initial.ControlFile, &c)
	return c, err
}
func (h *receiver) provider(ctx context.Context, c config, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", c.Provider+path, nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.ApplicationID, c.ApplicationSecret)
	response, err := h.client.Do(req)
	if err != nil {
		return errors.New("provider unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return errors.New("provider request rejected")
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return err
	}
	return access.Decode(raw, out)
}
func equalIdentity(a, b access.Event) bool {
	return a.ProviderID == b.ProviderID && a.ApplicationID == b.ApplicationID && a.SubscriptionID == b.SubscriptionID && a.IdentityDomain == b.IdentityDomain && a.OwnerAnchor == b.OwnerAnchor && a.MailboxID == b.MailboxID && a.MessageID == b.MessageID && a.EventID == b.EventID && a.AuthorizationVersion == b.AuthorizationVersion && a.Sequence == b.Sequence
}
func (h *receiver) reject(w http.ResponseWriter, status int) {
	_ = h.change(func(s *stats) { s.Rejected++ })
	http.Error(w, "event rejected", status)
}
func (h *receiver) configured(w http.ResponseWriter, r *http.Request) {
	c, err := h.current()
	if err != nil {
		h.reject(w, 503)
		return
	}
	query := r.URL.Query()
	state, sub := query.Get("state"), query.Get("subscription_id")
	if len(query) != 2 || len(query["state"]) != 1 || len(query["subscription_id"]) != 1 || !regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`).MatchString(state) || !access.UUID.MatchString(sub) {
		h.reject(w, 401)
		return
	}
	digest := sha256.Sum256([]byte(state))
	key := hex.EncodeToString(digest[:])
	var pending map[string]int64
	if privateJSON(c.CallbackStatesFile, &pending) != nil || pending[key] < time.Now().Unix() {
		h.reject(w, 401)
		return
	}
	body, _ := json.Marshal(map[string]string{"identity_domain": c.IdentityDomain, "owner_anchor": c.OwnerAnchor})
	request, err := http.NewRequestWithContext(r.Context(), "POST", c.Provider+"/application/subscriptions", strings.NewReader(string(body)))
	if err != nil {
		h.reject(w, 503)
		return
	}
	request.SetBasicAuth(c.ApplicationID, c.ApplicationSecret)
	request.Header.Set("Content-Type", "application/json")
	response, err := h.client.Do(request)
	if err != nil {
		h.reject(w, 503)
		return
	}
	defer response.Body.Close()
	var view struct {
		Subscriptions []struct {
			ID             string `json:"id"`
			ProviderID     string `json:"provider_id"`
			ApplicationID  string `json:"application_id"`
			IdentityDomain string `json:"identity_domain"`
			OwnerAnchor    string `json:"owner_anchor"`
			MailboxID      string `json:"mailbox_id"`
			Revoked        bool   `json:"revoked"`
		} `json:"subscriptions"`
	}
	if response.StatusCode != 200 || json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&view) != nil {
		h.reject(w, 401)
		return
	}
	found := false
	for _, current := range view.Subscriptions {
		if current.ID == sub && current.ProviderID == c.ProviderID && current.ApplicationID == c.ApplicationID && current.IdentityDomain == c.IdentityDomain && current.OwnerAnchor == c.OwnerAnchor && slices.Contains(c.MailboxIDs, current.MailboxID) && !current.Revoked {
			found = true
		}
	}
	if !found {
		h.reject(w, 401)
		return
	}
	h.mu.Lock()
	pending = nil
	if privateJSON(c.CallbackStatesFile, &pending) != nil || pending[key] < time.Now().Unix() {
		h.mu.Unlock()
		h.reject(w, 401)
		return
	}
	delete(pending, key)
	err = atomicJSON(c.CallbackStatesFile, pending)
	if err == nil {
		h.stats.ConfigurationCallbacks++
		err = atomicJSON(c.StatsFile, h.stats)
	}
	h.mu.Unlock()
	if err != nil {
		h.reject(w, 503)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'")
	_, _ = io.WriteString(w, "<!doctype html><meta charset=utf-8><p>配置已保存</p>")
}

func (h *receiver) serve(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" && r.URL.Path == "/configured" {
		h.configured(w, r)
		return
	}
	if r.Method != "POST" || r.URL.Path != "/api/mail/webhook" || r.URL.RawQuery != "" {
		http.NotFound(w, r)
		return
	}
	if err := h.change(func(s *stats) { s.Requests++ }); err != nil {
		http.Error(w, "fixture persistence failed", 503)
		return
	}
	ctl, err := h.readControl()
	if err != nil {
		h.reject(w, 503)
		return
	}
	if ctl.Redirect {
		_ = h.change(func(s *stats) { s.Redirects++ })
		w.Header().Set("Location", "https://bookkeeping.mailaccess.test:29447/capture")
		w.WriteHeader(http.StatusTemporaryRedirect)
		return
	}
	if len(r.Header.Values("Authorization")) != 0 || len(r.Header.Values("Cookie")) != 0 || len(r.Header.Values("Origin")) != 0 {
		h.reject(w, 401)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		h.reject(w, 400)
		return
	}
	var event access.Event
	if access.Decode(raw, &event) != nil || event.Validate() != nil || event.Mode != "notification" || event.Body != nil || len(event.Attachments) != 0 {
		h.reject(w, 400)
		return
	}
	c, err := h.current()
	if err != nil {
		h.reject(w, 503)
		return
	}
	if event.ProviderID != c.ProviderID || event.ApplicationID != c.ApplicationID || event.IdentityDomain != c.IdentityDomain || event.OwnerAnchor != c.OwnerAnchor || !slices.Contains(c.MailboxIDs, event.MailboxID) {
		h.reject(w, 401)
		return
	}
	var keys struct {
		ProviderID    string            `json:"provider_id"`
		ApplicationID string            `json:"application_id"`
		Keys          map[string]string `json:"keys"`
	}
	if h.provider(r.Context(), c, "/application/signing-keys", &keys) != nil || keys.ProviderID != c.ProviderID || keys.ApplicationID != c.ApplicationID {
		h.reject(w, 503)
		return
	}
	public, err := base64.RawURLEncoding.DecodeString(keys.Keys[r.Header.Get("X-ANAS-Mail-Key")])
	if err != nil {
		h.reject(w, 401)
		return
	}
	if _, err = access.Verify(r.Header, c.Target, time.Now(), ed25519.PublicKey(public), raw); err != nil {
		h.reject(w, 401)
		return
	}
	var current access.Event
	if h.provider(r.Context(), c, strings.TrimPrefix(access.EventPath(event.SubscriptionID, event.EventID), "/api/mail/v1")+"/status", &current) != nil || !equalIdentity(event, current) {
		h.reject(w, 401)
		return
	}
	sum := sha256.Sum256(raw)
	entry := receipt{Event: event, Raw: raw, SHA256: hex.EncodeToString(sum[:]), Headers: http.Header{}}
	for _, key := range []string{"X-ANAS-Mail-Key", "X-ANAS-Mail-Time", "X-ANAS-Mail-Attempt", "X-ANAS-Mail-Signature"} {
		entry.Headers.Set(key, r.Header.Get(key))
	}
	h.mu.Lock()
	path := filepath.Join(c.InboxDir, event.EventID+".json")
	unique := false
	if old, err := os.ReadFile(path); err == nil {
		var existing receipt
		if json.Unmarshal(old, &existing) != nil || !equalIdentity(existing.Event, event) {
			h.mu.Unlock()
			h.reject(w, 401)
			return
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		h.mu.Unlock()
		h.reject(w, 503)
		return
	} else {
		unique = true
	}
	if err = atomicJSON(path, entry); err != nil {
		h.mu.Unlock()
		h.reject(w, 503)
		return
	}
	h.stats.ValidAttempts++
	if unique {
		h.stats.UniqueEvents++
	}
	h.stats.LastEventID = event.EventID
	h.stats.LastKeyID = entry.Headers.Get("X-ANAS-Mail-Key")
	h.stats.LastMode = event.Mode
	h.stats.LastBodyPresent = event.Body != nil
	h.stats.LastAttachmentCount = len(event.Attachments)
	drop := false
	if ctl.DropACK {
		marker, err := os.OpenFile(filepath.Join(c.InboxDir, event.EventID+".ack-discarded"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			err = marker.Sync()
			closed := marker.Close()
			if err == nil {
				err = closed
			}
			if err != nil {
				h.mu.Unlock()
				h.reject(w, 503)
				return
			}
			h.stats.DroppedACKs++
			drop = true
		} else if !errors.Is(err, os.ErrExist) {
			h.mu.Unlock()
			h.reject(w, 503)
			return
		}
	}
	err = atomicJSON(c.StatsFile, h.stats)
	h.mu.Unlock()
	if err != nil {
		h.reject(w, 503)
		return
	}
	if drop {
		connection, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			_ = connection.Close()
		}
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_, _ = io.WriteString(w, `{"status":"durably_received","original_status":"not_downloaded"}`)
}
func run() error {
	if len(os.Args) != 2 {
		return errors.New("private receiver configuration required")
	}
	c, err := load(os.Args[1])
	if err != nil {
		return err
	}
	ca, err := os.ReadFile(c.CAFile)
	if err != nil {
		return errors.New("fixture CA unavailable")
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		return errors.New("fixture CA invalid")
	}
	trusted, err := tls.LoadX509KeyPair(c.CertFile, c.KeyFile)
	if err != nil {
		return errors.New("fixture TLS identity invalid")
	}
	untrusted, err := tls.LoadX509KeyPair(c.BadCertFile, c.BadKeyFile)
	if err != nil {
		return errors.New("fixture negative TLS identity invalid")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		u, _ := url.Parse(c.Provider)
		if address != u.Host {
			return nil, errors.New("unexpected provider target")
		}
		return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, network, net.JoinHostPort(c.ConnectIP, u.Port()))
	}
	h := &receiver{path: os.Args[1], initial: c, trusted: trusted, untrusted: untrusted, client: &http.Client{Transport: transport, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if err = os.MkdirAll(c.InboxDir, 0o700); err != nil {
		return err
	}
	if _, statErr := os.Stat(c.StatsFile); statErr == nil {
		if err = privateJSON(c.StatsFile, &h.stats); err != nil {
			return err
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return statErr
	}
	if err = h.change(func(*stats) {}); err != nil {
		return err
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		ctl, err := h.readControl()
		if err != nil {
			return nil, err
		}
		_ = h.change(func(s *stats) { s.Handshakes++ })
		if ctl.BadTLS {
			return &h.untrusted, nil
		}
		return &h.trusted, nil
	}}
	listeners := []net.Listener{}
	defer func() {
		for _, listener := range listeners {
			_ = listener.Close()
		}
	}()
	main, err := net.Listen("tcp", c.Listen)
	if err != nil {
		return errors.New("fixture listener unavailable")
	}
	listeners = append(listeners, main)
	capture, err := net.Listen("tcp", c.CaptureListen)
	if err != nil {
		return errors.New("fixture capture listener unavailable")
	}
	listeners = append(listeners, capture)
	logger := log.New(io.Discard, "", 0)
	servers := []*http.Server{{Handler: http.HandlerFunc(h.serve), ReadHeaderTimeout: 10 * time.Second, ErrorLog: logger}, {Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = h.change(func(s *stats) { s.Captures++ })
		w.WriteHeader(202)
	}), ReadHeaderTimeout: 10 * time.Second, ErrorLog: logger}}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	done := make(chan error, 2)
	for i, listener := range listeners {
		go func(server *http.Server, listener net.Listener) {
			done <- server.Serve(tls.NewListener(listener, tlsConfig))
		}(servers[i], listener)
	}
	select {
	case <-ctx.Done():
		for _, server := range servers {
			shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			_ = server.Shutdown(shutdown)
			cancel()
		}
		return nil
	case <-done:
		return errors.New("fixture listener stopped unexpectedly")
	}
}
func main() {
	if err := run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}
