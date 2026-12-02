package ingress

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/anas-project/ANAS/modules/mail/store"
)

const sourceFailureSchema = "anas.mail-source-error/v1"

// SourceCopyFailure is a reason authenticated and bound to one exact source
// generation and requested item. Its Error method never reflects remote text.
type SourceCopyFailure struct {
	Reason     string
	OccurredAt *time.Time
}

func (e *SourceCopyFailure) Error() string { return "mail source copy unavailable" }
func (e *SourceCopyFailure) Unwrap() error { return ErrGone }

// FailureDetails exposes only fixed classifications and validated times. A
// remembered local retry deadline must not become another claimed HTTP429.
func FailureDetails(err error, started time.Time) store.IngressFailureDetails {
	out := store.IngressFailureDetails{}
	if !started.IsZero() {
		at := started.UTC()
		out.StartedAt = &at
	}
	var copyFailure *SourceCopyFailure
	if errors.As(err, &copyFailure) {
		out.Reason, out.OccurredAt = copyFailure.Reason, copyFailure.OccurredAt
	}
	var limited *SourceRateLimit
	if errors.As(err, &limited) {
		out.LocalRetryWait = !limited.RemoteObserved
		if limited.RemoteObserved {
			until := limited.Until.UTC()
			out.RetryUntil = &until
		}
	}
	return out
}

// sourceResponseError preserves legacy HTTP classification. A specific cleanup
// reason is accepted only from strict, bounded JSON for the fixed metadata/raw
// request and the already authenticated source. Unknown/invalid detail remains
// an unknown cause; it cannot change ACK handling or confer recipient authority.
func (c *SourceClient) sourceResponseError(response *http.Response, path string) error {
	fallback := sourceStatus(response.StatusCode)
	if response.StatusCode != http.StatusGone {
		return fallback
	}
	media, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return fallback
	}
	u, err := url.ParseRequestURI(path)
	if err != nil || u.IsAbs() || u.Host != "" {
		return fallback
	}
	parts := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query) != 1 || len(query["target"]) != 1 ||
		!idPattern.MatchString(query.Get("target")) || len(parts) < 3 || len(parts) > 4 ||
		parts[0] != "v1" || parts[1] != "messages" || !messagePattern.MatchString(parts[2]) ||
		len(parts) == 4 && parts[3] != "raw" {
		return fallback
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, 2049))
	if err != nil || len(raw) > 2048 {
		return fallback
	}
	keys := map[string]bool{"schema": true, "source_id": true, "generation": true,
		"message_id": true, "mailbox_id": true, "error": true, "reason": true, "occurred_at": true}
	fields, ok := strictObject(raw, keys)
	if !ok || len(fields) != len(keys) {
		return fallback
	}
	var failure struct {
		Schema     string     `json:"schema"`
		SourceID   string     `json:"source_id"`
		Generation string     `json:"generation"`
		MessageID  string     `json:"message_id"`
		MailboxID  string     `json:"mailbox_id"`
		Error      string     `json:"error"`
		Reason     string     `json:"reason"`
		OccurredAt *time.Time `json:"occurred_at"`
	}
	if json.Unmarshal(raw, &failure) != nil || failure.Schema != sourceFailureSchema ||
		failure.SourceID != c.cfg.ID || failure.Generation != c.cfg.Generation ||
		failure.MessageID != parts[2] || failure.MailboxID != query.Get("target") ||
		failure.Error != "copy-expired" {
		return fallback
	}
	if failure.Reason == "unknown" {
		if failure.OccurredAt != nil {
			return fallback
		}
		return &SourceCopyFailure{Reason: "unknown"}
	}
	if failure.Reason != "retention-window-elapsed" && failure.Reason != "capacity-pressure" ||
		failure.OccurredAt == nil || failure.OccurredAt.IsZero() || failure.OccurredAt.Year() < 1970 ||
		failure.OccurredAt.Year() > 9999 || failure.OccurredAt.After(time.Now().Add(5*time.Minute)) {
		return fallback
	}
	at := failure.OccurredAt.UTC()
	return &SourceCopyFailure{Reason: failure.Reason, OccurredAt: &at}
}
