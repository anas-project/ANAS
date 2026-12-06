// Package instanceclient consumes the anasd managed-instance service API on
// behalf of one Module. It has no Docker access and cannot register, create,
// remove or reconfigure an instance.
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
	DeploymentID   string `json:"deployment_id"`
	Instance       string `json:"instance"`
	State          string `json:"state"`
	Health         string `json:"health"`
	Generation     string `json:"generation"`
	LimitsPrepared bool   `json:"limits_prepared,omitempty"`
	LimitsReady    bool   `json:"limits_ready,omitempty"`
	LimitsProblem  string `json:"limits_problem,omitempty"`
}

func (r Result) Stopped() bool { return r.State == "created" || r.State == "exited" }
func (r Result) Ready() bool {
	return r.State == "running" && (r.Health == "healthy" || r.Health == "none") && r.LimitsReady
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
	Origin, Workspace, DeploymentID, TokenFile string
	Module                                     string
	DeploymentFile                             string
	HTTPClient                                 *http.Client
}

type Client struct {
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
	return &Client{endpoint: strings.TrimRight(o.Origin, "/") + "/api/v1/service/workspaces/" + url.PathEscape(o.Workspace) + "/applications/" + o.Module + "/instances/", deployment: o.DeploymentID, deploymentFile: o.DeploymentFile, tokenFile: o.TokenFile, client: c}, nil
}

// Control makes one attempt only. A lost reply to a mutation must be resolved
// by inspect, never by blindly replaying start/stop with an old generation.
// Request IDs correlate audits; they are not durable idempotency keys.
func (c *Client) Control(ctx context.Context, instance, action, generation string, timeout int64) (Result, error) {
	if !deployment.ValidManagedInstanceID(instance) || (action != "inspect" && action != "start" && action != "stop") ||
		timeout < 1 || timeout > 300 || (action != "inspect" && !generationPattern.MatchString(generation)) || (generation != "" && !generationPattern.MatchString(generation)) {
		return Result{}, ErrRequest
	}
	token, err := readToken(c.tokenFile)
	if err != nil {
		return Result{}, ErrDenied
	}
	currentDeployment := c.deployment
	if c.deploymentFile != "" {
		currentDeployment, err = readToken(c.deploymentFile)
		if err != nil || len(currentDeployment) > 256 || deployment.ValidateID(currentDeployment) != nil {
			return Result{}, ErrUnknown
		}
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
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint+instance+"/actions/"+action, bytes.NewReader(body))
	if err != nil {
		return Result{}, ErrRequest
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return Result{}, ErrUnknown
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return Result{}, ErrDenied
	}
	if resp.StatusCode != http.StatusOK {
		return Result{}, ErrUnknown
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4097))
	var out Result
	if err != nil || len(raw) > 4096 || actionabi.DecodeTypedObject(raw, &out) != nil ||
		out.DeploymentID != currentDeployment || out.Instance != instance || !ValidResult(out) {
		return Result{}, ErrUnknown
	}
	return out, nil
}

func ValidResult(r Result) bool {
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
