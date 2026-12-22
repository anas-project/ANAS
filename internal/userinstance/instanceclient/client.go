// Package instanceclient consumes the anasd managed-instance service API on
// behalf of one Module. It may request provisioning for an authenticated
// subject but cannot choose the template or access Docker.
package instanceclient

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/actionabi"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/userinstance"
	"github.com/anas-project/ANAS/internal/userinstance/auth"
)

var (
	ErrConfig         = errors.New("invalid user instance client configuration")
	ErrRequest        = errors.New("invalid user instance request")
	ErrDenied         = errors.New("user instance service permission denied")
	ErrUnknown        = errors.New("user instance outcome is unconfirmed")
	modulePattern     = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	workspacePattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)
	generationPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

type Result struct {
	DashboardEndpoint string `json:"dashboard_endpoint,omitempty"`
	DeploymentID      string `json:"deployment_id"`
	Instance          string `json:"instance"`
	State             string `json:"state"`
	Health            string `json:"health"`
	Generation        string `json:"generation"`
	LimitsPrepared    bool   `json:"limits_prepared,omitempty"`
	LimitsReady       bool   `json:"limits_ready,omitempty"`
	LimitsProblem     string `json:"limits_problem,omitempty"`
}

func (r Result) Stopped() bool { return r.State == "created" || r.State == "exited" }
func (r Result) Ready() bool {
	return r.State == "running" && (r.Health == "healthy" || r.Health == "none") && (r.LimitsReady || userinstance.ValidDashboardEndpoint(r.DashboardEndpoint))
}

// API is implemented by Client; test doubles do not prove real Docker state.
type API interface {
	Control(context.Context, string, string, string, int64) (Result, error)
}

// Options come only from trusted deployment wiring, never from browser fields.
// Module is the manifest name of the Module whose instances are controlled.
// TokenFile must be inside an administrator-delivered read-only directory so
// atomic token replacement remains visible. A file bind mount pins old tokens.
type Options struct {
	Dashboard                                  bool
	Origin, Workspace, DeploymentID, TokenFile string
	Module                                     string
	DeploymentFile                             string
	HTTPClient                                 *http.Client
}

type Client struct {
	dashboard                       bool
	endpoint, deployment, tokenFile string
	deploymentFile                  string
	client                          http.Client
}

func NewClient(o Options) (*Client, error) {
	u, err := url.Parse(o.Origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawPath != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		!workspacePattern.MatchString(o.Workspace) || !modulePattern.MatchString(o.Module) || deployment.ValidateID(o.DeploymentID) != nil ||
		len(o.DeploymentID) > 256 || strings.ContainsAny(o.DeploymentID, "\r\n") ||
		!filepath.IsAbs(o.TokenFile) || o.DeploymentFile != "" && !filepath.IsAbs(o.DeploymentFile) || o.HTTPClient == nil {
		return nil, ErrConfig
	}
	c := *o.HTTPClient
	// A caller's cookie jar is unrelated to the service identity. Never forward
	// its cookies or the bearer token through redirects, even to the same host.
	c.Jar = nil
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if c.Timeout <= 0 || c.Timeout > 310*time.Second {
		c.Timeout = 310 * time.Second
	}
	return &Client{dashboard: o.Dashboard, endpoint: strings.TrimRight(o.Origin, "/") + "/api/v1/service/workspaces/" + url.PathEscape(o.Workspace) + "/applications/" + o.Module + "/instances/", deployment: o.DeploymentID, deploymentFile: o.DeploymentFile, tokenFile: o.TokenFile, client: c}, nil
}

// Control makes one attempt only. A lost reply to a mutation must be resolved
// by inspect, never by blindly replaying start/stop with an old generation.
// Request IDs correlate audits; they are not durable idempotency keys.
func (c *Client) Control(ctx context.Context, instance, action, generation string, timeout int64) (Result, error) {
	if !deployment.ValidManagedInstanceID(instance) || (action != "inspect" && action != "start" && action != "stop") ||
		timeout < 1 || timeout > 300 || (action != "inspect" && !generationPattern.MatchString(generation)) || (generation != "" && !generationPattern.MatchString(generation)) {
		return Result{}, ErrRequest
	}
	currentDeployment, err := c.currentDeployment()
	if err != nil {
		return Result{}, err
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return Result{}, ErrUnknown
	}
	body, err := json.Marshal(struct {
		Deployment string `json:"deployment_id"`
		Request    string `json:"request_id"`
		Timeout    int64  `json:"timeout_seconds"`
		Generation string `json:"expected_generation,omitempty"`
	}{currentDeployment, hex.EncodeToString(random[:]), timeout, generation})
	if err != nil {
		return Result{}, ErrRequest
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(timeout+5)*time.Second)
	defer cancel()
	raw, err := c.post(ctx, instance+"/actions/"+action, body)
	if err != nil {
		return Result{}, err
	}
	var out Result
	if actionabi.DecodeTypedObject(raw, &out) != nil ||
		out.DeploymentID != currentDeployment || out.Instance != instance || !ValidResult(out) || out.State == "running" && c.dashboard != (out.DashboardEndpoint != "") {
		return Result{}, ErrUnknown
	}
	return out, nil
}

func ValidResult(r Result) bool {
	if r.DashboardEndpoint != "" && (!userinstance.ValidDashboardEndpoint(r.DashboardEndpoint) || r.State != "running" || r.LimitsReady || r.LimitsPrepared || r.LimitsProblem != "") {
		return false
	}
	if r.LimitsReady && (!r.LimitsPrepared || r.State != "running" || r.LimitsProblem != "") {
		return false
	}
	if r.LimitsProblem != "" && r.LimitsProblem != "space_low" && r.LimitsProblem != "limits_unavailable" {
		return false
	}

	if !generationPattern.MatchString(r.Generation) {
		return false
	}
	switch r.State {
	case "created", "running", "paused", "restarting", "removing", "exited", "dead":
	default:
		return false
	}
	switch r.Health {
	case "none", "starting", "healthy", "unhealthy":
		return true
	default:
		return false
	}
}

func readToken(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return "", ErrDenied
	}
	f, err := os.Open(path)
	if err != nil {
		return "", ErrDenied
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return "", ErrDenied
	}
	b, err := io.ReadAll(io.LimitReader(f, 4097))
	token := strings.TrimSpace(string(b))
	if err != nil || len(b) > 4096 || token == "" || strings.IndexFunc(token, func(r rune) bool { return r <= 32 || r >= 127 }) >= 0 {
		return "", ErrDenied
	}
	return token, nil
}

// Provision derives the subject from the gateway session. Request headers,
// query parameters and browser-supplied instance IDs cannot select a person.
func (c *Client) Provision(ctx context.Context) (string, error) {
	current, ok := auth.Current(ctx)
	if !ok || !userinstance.ValidAnchor(current.Anchor) {
		return "", ErrDenied
	}
	return c.provision(ctx, current.Anchor)
}

func (c *Client) provision(ctx context.Context, anchor string) (string, error) {
	body, err := json.Marshal(map[string]string{"anchor": anchor})
	if err != nil {
		return "", ErrRequest
	}
	raw, err := c.post(ctx, "provision", body)
	if err != nil {
		return "", err
	}
	var out struct {
		Instance string `json:"instance"`
	}
	if actionabi.DecodeTypedObject(raw, &out) != nil || !userinstance.ValidID(out.Instance) {
		return "", ErrUnknown
	}
	return out.Instance, nil
}

func (c *Client) post(ctx context.Context, suffix string, body []byte) ([]byte, error) {
	token, err := readToken(c.tokenFile)
	if err != nil {
		return nil, ErrDenied
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint+suffix, bytes.NewReader(body))
	if err != nil {
		return nil, ErrRequest
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, ErrUnknown
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return nil, ErrDenied
	}
	if suffix == "provision" && resp.StatusCode == http.StatusConflict {
		var problem struct {
			Status int    `json:"status"`
			Code   string `json:"code"`
		}
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 4097))
		if err == nil && len(raw) <= 4096 && json.Unmarshal(raw, &problem) == nil && problem.Status == http.StatusConflict && problem.Code == "instance_enrollment_limit" {
			return nil, userinstance.ErrEnrollmentLimit
		}
	}
	if resp.StatusCode != http.StatusOK {
		return nil, ErrUnknown
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4097))

	if err != nil || len(raw) > 4096 {
		return nil, ErrUnknown
	}
	return raw, nil
}

// Preferences permits startup to read a registered policy without a browser.
// All mutations require the live session's own verified subject.
func (c *Client) Preferences(ctx context.Context, anchor, action string) (userinstance.Preferences, error) {
	var out userinstance.Preferences
	if !userinstance.ValidAnchor(anchor) || !userinstance.ValidPreferenceAction(action) {
		return out, ErrRequest
	}
	current, ok := auth.Current(ctx)
	if (!ok && action != "read") || (ok && current.Anchor != anchor) {
		return out, ErrDenied
	}
	id, err := c.currentDeployment()
	if err != nil {
		return out, err
	}
	body, _ := json.Marshal(userinstance.PreferenceRequest{Anchor: anchor, Deployment: id, Action: action})
	raw, err := c.post(ctx, "preferences", body)
	if err != nil {
		return out, err
	}
	if actionabi.DecodeTypedObject(raw, &out) != nil || !out.Valid() {
		return userinstance.Preferences{}, ErrUnknown
	}
	return out, nil
}

// VerifyAdministrator deliberately has no caller-supplied subject or cache.
func (c *Client) VerifyAdministrator(ctx context.Context) error {
	a, ok := auth.Current(ctx)
	if !ok || !userinstance.ValidAnchor(a.Anchor) {
		return ErrDenied
	}
	id, e := c.currentDeployment()
	if e != nil {
		return e
	}
	body, _ := json.Marshal(map[string]string{"anchor": a.Anchor, "deployment": id})
	raw, e := c.post(ctx, "administrator", body)
	if e != nil {
		return e
	}
	var result struct {
		Allowed bool `json:"allowed"`
	}
	if actionabi.DecodeTypedObject(raw, &result) != nil || !result.Allowed {
		return ErrDenied
	}
	return nil
}

// Re-read the atomic projection on every operation, including role checks.
func (c *Client) currentDeployment() (string, error) {
	if c.deploymentFile == "" {
		return c.deployment, nil
	}
	id, e := readToken(c.deploymentFile)
	if e != nil || len(id) > 256 || deployment.ValidateID(id) != nil {
		return "", ErrUnknown
	}
	return id, nil
}

// HomeUsage cannot act on an asserted username or an arbitrary host path.
func (c *Client) HomeUsage(ctx context.Context, instance string) (userinstance.HomeUsage, error) {
	a, ok := auth.Current(ctx)
	if !ok || !userinstance.ValidAnchor(a.Anchor) || !userinstance.ValidID(instance) {
		return userinstance.HomeUsage{}, ErrDenied
	}
	id, e := c.currentDeployment()
	if e != nil {
		return userinstance.HomeUsage{}, e
	}
	body, _ := json.Marshal(userinstance.UsageRequest{Anchor: a.Anchor, Deployment: id, Instance: instance})
	raw, e := c.post(ctx, "usage", body)
	if e != nil {
		return userinstance.HomeUsage{}, e
	}
	var u userinstance.HomeUsage
	if actionabi.DecodeTypedObject(raw, &u) != nil || !u.Valid() {
		return userinstance.HomeUsage{}, ErrUnknown
	}
	return u, nil
}
