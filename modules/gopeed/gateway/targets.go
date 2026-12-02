package gateway

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"path"
	"strings"

	"github.com/anas-project/ANAS/internal/actionabi"
	"github.com/anas-project/ANAS/modules/gopeed/config"
)

// Users may save to a writable container root or a bounded folder below it.
// This preflight rejects read-only/ungranted writes before waking an engine;
// the native whitelist (same depth bound) and kernel mounts remain
// authoritative for actual file access, including BT.
func validateTaskTargets(r *http.Request, targets []config.DownloadTarget) error {
	raw, err := io.ReadAll(io.LimitReader(r.Body, actionabi.MaxFrameBytes+1))
	if err != nil || len(raw) > actionabi.MaxFrameBytes {
		return ErrConfig
	}
	r.Body.Close()
	r.Body = io.NopCloser(bytes.NewReader(raw))
	var body map[string]json.RawMessage
	if actionabi.DecodeTypedObject(raw, &body) != nil || body == nil {
		return ErrConfig
	}
	options := func(m map[string]json.RawMessage, fallback string) (string, error) {
		for key := range m {
			if strings.EqualFold(key, "opts") && key != "opts" || strings.EqualFold(key, "reqs") && key != "reqs" {
				return "", ErrConfig
			}
		}
		value, exists := m["opts"]
		if !exists || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fallback, nil
		}
		var opts map[string]json.RawMessage
		if actionabi.DecodeTypedObject(value, &opts) != nil || opts == nil {
			return "", ErrConfig
		}
		for key := range opts {
			if strings.EqualFold(key, "path") && key != "path" {
				return "", ErrConfig
			}
		}
		value, exists = opts["path"]
		if !exists {
			return fallback, nil
		}
		var selected string
		if json.Unmarshal(value, &selected) != nil || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return "", ErrConfig
		}
		if selected == "" {
			return fallback, nil
		}
		return selected, nil
	}
	writable := func(selected string) bool {
		if !path.IsAbs(selected) || path.Clean(selected) != selected || strings.ContainsAny(selected, "\\\x00\r\n") {
			return false
		}
		for _, target := range targets {
			if target.Access == "read_write" && target.Contains(selected) {
				return true
			}
		}
		return false
	}
	selected, err := options(body, config.PersonalDownloadTarget)
	if err != nil || !writable(selected) {
		return ErrConfig
	}
	if r.URL.Path == "/api/v1/tasks/batch" {
		var requests []map[string]json.RawMessage
		if json.Unmarshal(body["reqs"], &requests) != nil || len(requests) == 0 || len(requests) > 1024 {
			return ErrConfig
		}
		for _, request := range requests {
			item, err := options(request, selected)
			if err != nil || !writable(item) {
				return ErrConfig
			}
		}
	}
	return nil
}
