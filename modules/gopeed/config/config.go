// TEST_CASES: GPD-T-001
// Package config owns Gopeed's desired policy. It performs no identity lookup,
// filesystem allocation, runtime operation or host mutation.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	ErrInvalid       = errors.New("invalid Gopeed configuration")
	anchorPattern    = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	recordPattern    = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	labelPattern     = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
	workspacePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)
)

// Rates are bytes/second; CPU is millicores. Zero means explicitly unlimited
// only for rates and the download-directory quota, never for resource limits.
// Engine speed limits are not here: they belong to the module's own policy
// store and are applied by the engine, not the host.
type Policy struct {
	MaxRunningTasks    int64 `json:"max_running_tasks"`
	MemoryLimitBytes   int64 `json:"memory_limit_bytes"`
	CPULimitMillicores int64 `json:"cpu_limit_millicores"`
	PidsLimit          int64 `json:"pids_limit"`
	StorageQuotaBytes  int64 `json:"storage_quota_bytes"`
	FileServeBPS       int64 `json:"file_serve_bps"`
}

// Pointers distinguish omission/inheritance from an administrator's explicit 0.
type Overrides struct {
	MaxRunningTasks    *int64 `json:"max_running_tasks,omitempty"`
	MemoryLimitBytes   *int64 `json:"memory_limit_bytes,omitempty"`
	CPULimitMillicores *int64 `json:"cpu_limit_millicores,omitempty"`
	PidsLimit          *int64 `json:"pids_limit,omitempty"`
	StorageQuotaBytes  *int64 `json:"storage_quota_bytes,omitempty"`
	FileServeBPS       *int64 `json:"file_serve_bps,omitempty"`
}

type User struct {
	Anchor          string    `json:"anchor"`
	Enabled         bool      `json:"enabled"`
	Overrides       Overrides `json:"overrides"`
	SharedDownloads string    `json:"shared_downloads,omitempty"`
}

type Config struct {
	DomainPrefix               string          `json:"domain_prefix"`
	IAMProtocol                string          `json:"iam_protocol"`
	ServiceAPIURL              string          `json:"service_api_url"`
	ServiceAPIWorkspace        string          `json:"service_api_workspace"`
	ServiceAPICredentialsDir   string          `json:"service_api_credentials_dir"`
	MaxUsers                   int64           `json:"max_users"`
	MaxRunningUsers            int64           `json:"max_running_users"`
	IdleTimeoutSeconds         int64           `json:"idle_timeout_seconds"`
	StartupTimeoutSeconds      int64           `json:"startup_timeout_seconds"`
	StopTimeoutSeconds         int64           `json:"stop_timeout_seconds"`
	RevocationMaxSeconds       int64           `json:"revocation_max_seconds"`
	RuntimeMemoryBudgetBytes   int64           `json:"runtime_memory_budget_bytes"`
	ControllerMemoryLimitBytes int64           `json:"controller_memory_limit_bytes"`
	GlobalFileServeBPS         int64           `json:"global_file_serve_bps"`
	MinFreeBytes               int64           `json:"min_free_bytes"`
	DefaultUserPolicy          Policy          `json:"default_user_policy"`
	Users                      map[string]User `json:"users"`
}

const policyKeys = "max_running_tasks memory_limit_bytes cpu_limit_millicores pids_limit storage_quota_bytes file_serve_bps"
const configKeys = "domain_prefix iam_protocol service_api_url service_api_workspace service_api_credentials_dir max_users max_running_users idle_timeout_seconds startup_timeout_seconds stop_timeout_seconds revocation_max_seconds runtime_memory_budget_bytes controller_memory_limit_bytes global_file_serve_bps min_free_bytes default_user_policy users"

// Decode accepts the normalized modules.gopeed.config JSON object, not an
// entire ANAS workspace document. Every capacity choice must be explicit.
// Errors contain field names only, never values or directory anchors.
func Decode(body []byte) (Config, error) {
	var c Config
	fields, err := object(body, configKeys, configKeys)
	if err != nil {
		return c, err
	}
	if err = json.Unmarshal(body, &c); err != nil {
		return Config{}, invalid("scalar type or range")
	}
	if _, err = object(fields["default_user_policy"], policyKeys, policyKeys); err != nil {
		return Config{}, invalid("default_user_policy")
	}
	users, err := object(fields["users"], "", "")
	if err != nil {
		return Config{}, invalid("users")
	}
	for _, raw := range users {
		entry, err := object(raw, "anchor enabled overrides shared_downloads", "anchor enabled overrides")
		if err != nil {
			return Config{}, invalid("users entry")
		}
		if _, err = object(entry["overrides"], policyKeys, ""); err != nil {
			return Config{}, invalid("users overrides")
		}
		if value, exists := entry["shared_downloads"]; exists {
			var access string
			if json.Unmarshal(value, &access) != nil || access == "" {
				return Config{}, invalid("shared_downloads")
			}
		}
	}
	if err = c.Validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

func invalid(field string) error { return fmt.Errorf("%w: %s", ErrInvalid, field) }

func (p Policy) Validate() error {
	if p.MaxRunningTasks <= 0 {
		return invalid("max_running_tasks")
	}
	if p.MemoryLimitBytes <= 0 {
		return invalid("memory_limit_bytes")
	}
	// Docker represents CPU quota as nanocpus; reject conversion overflow.
	if p.CPULimitMillicores <= 0 || p.CPULimitMillicores > math.MaxInt64/1000000 {
		return invalid("cpu_limit_millicores")
	}
	if p.PidsLimit <= 0 {
		return invalid("pids_limit")
	}
	if p.StorageQuotaBytes < 0 || p.FileServeBPS < 0 {
		return invalid("negative quota or rate")
	}
	return nil
}

func (o Overrides) Apply(p Policy) Policy {
	for _, pair := range []struct {
		override *int64
		target   *int64
	}{
		{o.MaxRunningTasks, &p.MaxRunningTasks}, {o.MemoryLimitBytes, &p.MemoryLimitBytes},
		{o.CPULimitMillicores, &p.CPULimitMillicores}, {o.PidsLimit, &p.PidsLimit},
		{o.StorageQuotaBytes, &p.StorageQuotaBytes}, {o.FileServeBPS, &p.FileServeBPS},
	} {
		if pair.override != nil {
			*pair.target = *pair.override
		}
	}
	return p
}

// Validate also protects typed callers. Directory membership is deliberately
// not inferred from UUID syntax: provisioning must verify it with IAM.
func (c Config) Validate() error {
	if !labelPattern.MatchString(c.DomainPrefix) || c.IAMProtocol != "oidc" {
		return invalid("domain_prefix or iam_protocol")
	}
	u, err := url.Parse(c.ServiceAPIURL)
	if err != nil || len(c.ServiceAPIURL) > 2048 || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawPath != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || !workspacePattern.MatchString(c.ServiceAPIWorkspace) {
		return invalid("service API binding")
	}
	dir := c.ServiceAPICredentialsDir
	if len(dir) > 4096 || !filepath.IsAbs(dir) || filepath.Clean(dir) != dir || dir == string(filepath.Separator) || strings.ContainsAny(dir, "\x00\r\n$") {
		return invalid("service credential directory")
	}
	if c.MaxUsers <= 0 || c.MaxRunningUsers <= 0 || c.MaxRunningUsers > c.MaxUsers || int64(len(c.Users)) > c.MaxUsers {
		return invalid("user capacity")
	}
	for _, seconds := range []int64{c.IdleTimeoutSeconds, c.StartupTimeoutSeconds, c.StopTimeoutSeconds, c.RevocationMaxSeconds} {
		if seconds <= 0 || seconds > math.MaxInt64/int64(time.Second) {
			return invalid("timeout seconds")
		}
	}
	if c.StartupTimeoutSeconds > 300 || c.StopTimeoutSeconds > 300 {
		return invalid("startup or stop timeout exceeds runtime boundary")
	}
	if c.ControllerMemoryLimitBytes <= 0 || c.RuntimeMemoryBudgetBytes <= c.ControllerMemoryLimitBytes {
		return invalid("memory budget")
	}
	if c.GlobalFileServeBPS < 0 || c.MinFreeBytes <= 0 {
		return invalid("global rate or free space")
	}
	if c.Users == nil {
		return invalid("users")
	}
	if err := c.DefaultUserPolicy.Validate(); err != nil {
		return err
	}
	if c.DefaultUserPolicy.MemoryLimitBytes > c.RuntimeMemoryBudgetBytes-c.ControllerMemoryLimitBytes {
		return invalid("default memory exceeds runtime budget")
	}
	seen := map[string]bool{}
	for _, key := range sortedKeys(c.Users) {
		u := c.Users[key]
		if !recordPattern.MatchString(key) || !ValidAnchor(u.Anchor) || seen[u.Anchor] {
			return invalid("user record or duplicate anchor")
		}
		seen[u.Anchor] = true
		if u.SharedDownloads != "" && u.SharedDownloads != "none" && u.SharedDownloads != "read_only" && u.SharedDownloads != "read_write" {
			return invalid("shared_downloads")
		}
		p := u.Overrides.Apply(c.DefaultUserPolicy)
		if err := p.Validate(); err != nil {
			return err
		}
		if p.MemoryLimitBytes > c.RuntimeMemoryBudgetBytes-c.ControllerMemoryLimitBytes {
			return invalid("user memory exceeds runtime budget")
		}
	}
	return nil
}

func ValidAnchor(value string) bool {
	return anchorPattern.MatchString(value) && value != "00000000-0000-0000-0000-000000000000"
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// EffectivePolicy returns an independent value, keyed by the permanent anchor.
// A disabled user's policy is inspectable but is never an admission grant.
func (c Config) EffectivePolicy(anchor string) (Policy, bool, bool) {
	for _, u := range c.Users {
		if u.Anchor == anchor {
			return u.Overrides.Apply(c.DefaultUserPolicy), u.Enabled, true
		}
	}
	return Policy{}, false, false
}
