package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/audit"
)

// AuditQueryStore is the verified read boundary consumed by the HTTP adapter.
// *audit.Writer implements it without exposing the journal path or encoding.
type AuditQueryStore interface {
	List(context.Context) ([]audit.Event, error)
}

type AuditQueryOptions struct {
	Store AuditQueryStore
}

type auditHTTPState struct {
	store AuditQueryStore
}

func newAuditHTTPState(options AuditQueryOptions) (*auditHTTPState, error) {
	if options.Store == nil {
		return nil, errors.New("audit query store is required")
	}
	return &auditHTTPState{store: options.Store}, nil
}

type auditEventListResponse struct {
	APIVersion string          `json:"api_version"`
	Items      []auditEventDTO `json:"items"`
	NextCursor *string         `json:"next_cursor"`
}

type auditEventDTO struct {
	Sequence    uint64         `json:"sequence"`
	Timestamp   time.Time      `json:"timestamp"`
	Type        string         `json:"type"`
	Actor       string         `json:"actor,omitempty"`
	WorkspaceID string         `json:"workspace_id,omitempty"`
	Outcome     string         `json:"outcome,omitempty"`
	Details     map[string]any `json:"details,omitempty"`
}

type auditCursor struct {
	Version  int    `json:"v"`
	Sequence uint64 `json:"sequence"`
}

func (h *handler) listAuditEvents(w http.ResponseWriter, r *http.Request, _ map[string]string) {
	if h.audit == nil || h.audit.store == nil {
		writeProblem(w, http.StatusServiceUnavailable, "audit_unavailable", "audit history is unavailable")
		return
	}
	limit, cursor, filter, ok := parseAuditQuery(w, r)
	if !ok {
		return
	}
	principal, state, ok := auditRequestPrincipal(w, r)
	if !ok {
		return
	}
	events, err := h.audit.store.List(r.Context())
	if err != nil {
		writeAuditStoreError(w, err)
		return
	}
	visible := make([]audit.Event, 0, len(events))
	for _, event := range events {
		if h.canReadAuditEvent(state, principal, event) && filter.matches(event) {
			visible = append(visible, event)
		}
	}
	sort.Slice(visible, func(left, right int) bool {
		return visible[left].Sequence > visible[right].Sequence
	})
	start := 0
	if cursor != nil {
		found := false
		for index := range visible {
			if visible[index].Sequence == cursor.Sequence {
				start = index + 1
				found = true
				break
			}
		}
		if !found {
			writeProblem(w, http.StatusBadRequest, "invalid_cursor", "cursor is invalid or no longer visible")
			return
		}
	}
	end := start + limit
	if end > len(visible) {
		end = len(visible)
	}
	items := make([]auditEventDTO, 0, end-start)
	for _, event := range visible[start:end] {
		items = append(items, auditEventDTO{
			Sequence: event.Sequence, Timestamp: event.Timestamp, Type: event.Type,
			Actor: event.Actor, WorkspaceID: event.WorkspaceID, Outcome: event.Outcome, Details: event.Details,
		})
	}
	var next *string
	if end < len(visible) && end > start {
		encoded, err := encodeAuditCursor(visible[end-1].Sequence)
		if err != nil {
			writeProblem(w, http.StatusInternalServerError, "response_encoding_failed", "audit cursor could not be encoded")
			return
		}
		next = &encoded
	}
	writeJSON(w, http.StatusOK, auditEventListResponse{APIVersion: APIVersion, Items: items, NextCursor: next})
}

func auditRequestPrincipal(w http.ResponseWriter, r *http.Request) (Principal, ConsoleState, bool) {
	principal, principalOK := PrincipalFromContext(r.Context())
	state, stateOK := ConsoleStateFromContext(r.Context())
	if !principalOK || !stateOK || state != StateFull || principal.ID == "" || principal.Role != "owner" || principal.Source == "" {
		writeProblem(w, http.StatusForbidden, "forbidden", "request is not permitted")
		return Principal{}, "", false
	}
	return principal, state, true
}

func (h *handler) canReadAuditEvent(state ConsoleState, principal Principal, event audit.Event) bool {
	if h == nil || h.registry == nil || state != StateFull || principal.ID == "" || principal.Role != "owner" || principal.Source == "" {
		return false
	}
	if event.Sequence == 0 || event.Timestamp.IsZero() || event.Type == "" {
		return false
	}
	if event.WorkspaceID == "" {
		return true
	}
	_, registered := h.registry.Resolve(event.WorkspaceID)
	return registered
}

const maximumAuditOutcomes = 16

// auditFilter narrows the visible events before pagination (CONSOLEUX-R-029),
// so a page and its cursor mean the same thing for the same filters.
type auditFilter struct {
	// eventType and actor are lower case and match anywhere in the value.
	eventType string
	actor     string
	outcomes  []string
	since     time.Time
	until     time.Time
}

func (f auditFilter) matches(event audit.Event) bool {
	if f.eventType != "" && !strings.Contains(strings.ToLower(event.Type), f.eventType) {
		return false
	}
	if f.actor != "" && !strings.Contains(strings.ToLower(event.Actor), f.actor) {
		return false
	}
	if len(f.outcomes) > 0 && !slices.Contains(f.outcomes, event.Outcome) {
		return false
	}
	if !f.since.IsZero() && event.Timestamp.Before(f.since) {
		return false
	}
	if !f.until.IsZero() && !event.Timestamp.Before(f.until) {
		return false
	}
	return true
}

func parseAuditQuery(w http.ResponseWriter, r *http.Request) (int, *auditCursor, auditFilter, bool) {
	limit, cursor, ok := parseAuditPagination(w, r)
	if !ok {
		return 0, nil, auditFilter{}, false
	}
	query := r.URL.Query()
	single := func(name string, maxLen int) (string, bool) {
		values, present := query[name]
		if !present {
			return "", true
		}
		if len(values) != 1 || values[0] == "" || len(values[0]) > maxLen {
			writeProblem(w, http.StatusBadRequest, "invalid_audit_filter", name+" must be a single non-empty value")
			return "", false
		}
		return values[0], true
	}
	instant := func(name string) (time.Time, bool) {
		value, ok := single(name, 64)
		if !ok || value == "" {
			return time.Time{}, ok
		}
		parsed, err := time.Parse(time.RFC3339, value)
		if err != nil {
			writeProblem(w, http.StatusBadRequest, "invalid_audit_filter", name+" must be an RFC 3339 timestamp")
			return time.Time{}, false
		}
		return parsed, true
	}
	var filter auditFilter
	eventType, ok := single("type", 128)
	if !ok {
		return 0, nil, auditFilter{}, false
	}
	filter.eventType = strings.ToLower(eventType)
	actor, ok := single("actor", 256)
	if !ok {
		return 0, nil, auditFilter{}, false
	}
	filter.actor = strings.ToLower(actor)
	if values, present := query["outcome"]; present {
		if len(values) > maximumAuditOutcomes || slices.ContainsFunc(values, func(value string) bool { return value == "" || len(value) > 64 }) {
			writeProblem(w, http.StatusBadRequest, "invalid_audit_filter", "outcome must be 1 to 16 non-empty values")
			return 0, nil, auditFilter{}, false
		}
		filter.outcomes = values
	}
	if filter.since, ok = instant("since"); !ok {
		return 0, nil, auditFilter{}, false
	}
	if filter.until, ok = instant("until"); !ok {
		return 0, nil, auditFilter{}, false
	}
	return limit, cursor, filter, true
}

func parseAuditPagination(w http.ResponseWriter, r *http.Request) (int, *auditCursor, bool) {
	query, ok := supportedQuery(w, r, "limit", "cursor", "type", "actor", "outcome", "since", "until")
	if !ok {
		return 0, nil, false
	}
	limit := defaultPageLimit
	if values, present := query["limit"]; present {
		if len(values) != 1 || values[0] == "" {
			writeProblem(w, http.StatusBadRequest, "invalid_limit", "limit must be a single integer between 1 and 100")
			return 0, nil, false
		}
		parsed, err := strconv.Atoi(values[0])
		if err != nil || parsed < 1 || parsed > maximumPageLimit {
			writeProblem(w, http.StatusBadRequest, "invalid_limit", "limit must be an integer between 1 and 100")
			return 0, nil, false
		}
		limit = parsed
	}
	var cursor *auditCursor
	if values, present := query["cursor"]; present {
		if len(values) != 1 || values[0] == "" || len(values[0]) > maximumCursorLen {
			writeProblem(w, http.StatusBadRequest, "invalid_cursor", "cursor must be a single non-empty opaque value")
			return 0, nil, false
		}
		parsed, err := decodeAuditCursor(values[0])
		if err != nil {
			writeProblem(w, http.StatusBadRequest, "invalid_cursor", "cursor is invalid")
			return 0, nil, false
		}
		cursor = &parsed
	}
	return limit, cursor, true
}

func encodeAuditCursor(sequence uint64) (string, error) {
	body, err := json.Marshal(auditCursor{Version: 1, Sequence: sequence})
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(body), nil
}

func decodeAuditCursor(value string) (auditCursor, error) {
	body, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || base64.RawURLEncoding.EncodeToString(body) != value {
		return auditCursor{}, errors.New("cursor encoding is invalid")
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	var cursor auditCursor
	if err := decoder.Decode(&cursor); err != nil {
		return auditCursor{}, err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return auditCursor{}, errors.New("cursor has trailing data")
	}
	if cursor.Version != 1 || cursor.Sequence == 0 {
		return auditCursor{}, errors.New("cursor fields are invalid")
	}
	return cursor, nil
}

func writeAuditStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, context.Canceled):
		writeProblem(w, http.StatusRequestTimeout, "request_canceled", "request was canceled")
	case errors.Is(err, context.DeadlineExceeded):
		writeProblem(w, http.StatusGatewayTimeout, "deadline_exceeded", "request deadline was exceeded")
	case errors.Is(err, audit.ErrUnavailable):
		writeProblem(w, http.StatusServiceUnavailable, "audit_unavailable", "audit history is unavailable")
	default:
		writeProblem(w, http.StatusInternalServerError, "audit_unavailable", "audit history is unavailable")
	}
}
