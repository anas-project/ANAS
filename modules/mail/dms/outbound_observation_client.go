package dms

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"time"
)

var outboundObservationEnhanced = regexp.MustCompile(`^[245]\.[0-9]{1,3}\.[0-9]{1,3}$`)

func validOutboundObservationBatch(batch OutboundObservationBatch, before string) bool {
	if batch.Schema != outboundObservationSchema || !outboundObservationUUID(batch.SourceID) || !outboundObservationUUID(batch.SegmentID) || batch.SourceStartedAt.IsZero() || batch.ReadStartedAt.IsZero() || batch.CheckedAt.IsZero() || batch.SourceStartedAt.After(batch.ReadStartedAt) || batch.ReadStartedAt.After(batch.CheckedAt) || batch.CheckedAt.Sub(batch.ReadStartedAt) > 8*time.Second || batch.CursorBefore != before || len(before) > 2048 || len(batch.CursorAfter) == 0 || len(batch.CursorAfter) > 2048 || batch.Events == nil || len(batch.Events) > outboundObservationEventLimit {
		return false
	}
	if batch.Coverage == "continuous" {
		if batch.GapReason != "" {
			return false
		}
	} else if batch.Coverage == "gap" {
		switch batch.GapReason {
		case "observer-started", "observer-restarted", "observer-source-changed", "native-log-replaced", "native-log-truncated", "native-log-rewritten", "cursor-segment-unavailable", "native-layout-unsupported", "multiple-gaps":
		default:
			return false
		}
	} else {
		return false
	}
	var previous int64 = -1
	for _, event := range batch.Events {
		if event.Offset <= previous || event.Offset > outboundObservationPrefixLimit || event.NativeAt == nil || event.NativeAt.IsZero() || event.Category == "connection-failed" && event.SMTPCode != nil {
			return false
		}
		previous = event.Offset
		family := 0
		switch event.Kind {
		case "upstream-accepted":
			family = 2
			if event.Category != "upstream-accepted" || event.ClassificationSource != "native-result" {
				return false
			}
		case "temporary-failure":
			family = 4
			if event.Category != "temporary-rejection" && event.Category != "connection-failed" && event.Category != "rate-limit-reported" && event.Category != "account-quota-exhausted-reported" {
				return false
			}
		case "permanent-failure":
			family = 5
			if event.Category != "permanent-rejection" && event.Category != "rate-limit-reported" && event.Category != "account-quota-exhausted-reported" {
				return false
			}
		case "unknown-outcome":
			if event.Category != "native-result-inconsistent" || event.ClassificationSource != "unknown" || event.SMTPCode != nil || event.EnhancedStatus != nil {
				return false
			}
		default:
			return false
		}
		if family > 0 {
			reported := event.Category == "rate-limit-reported" || event.Category == "account-quota-exhausted-reported"
			if reported && (event.ClassificationSource != "upstream-reported" || event.SMTPCode == nil) || !reported && event.ClassificationSource != "native-result" {
				return false
			}
			if event.SMTPCode != nil && (*event.SMTPCode < family*100 || *event.SMTPCode > family*100+99) || event.EnhancedStatus == nil || !outboundObservationEnhanced.MatchString(*event.EnhancedStatus) || int((*event.EnhancedStatus)[0]-'0') != family {
				return false
			}
		}
	}
	return true
}

// ReadOutboundObservations reads one fixed native log page on the existing
// validated TLS/service-token boundary. It never sends an email or changes
// Postfix queues. Errors return no usable cursor or invented empty history.
func (c *Client) ReadOutboundObservations(ctx context.Context, cursor string) (OutboundObservationBatch, error) {
	if c == nil || c.http == nil || len(cursor) > 2048 {
		return OutboundObservationBatch{}, ErrConflict
	}
	body, err := json.Marshal(struct {
		Cursor string `json:"cursor"`
	}{Cursor: cursor})
	if err != nil {
		return OutboundObservationBatch{}, ErrConflict
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1/outbound/observations/read", bytes.NewReader(body))
	if err != nil {
		return OutboundObservationBatch{}, ErrUnavailable
	}
	request.Header.Set("Authorization", "Bearer "+c.token)
	request.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return OutboundObservationBatch{}, ErrUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "application/json" {
		return OutboundObservationBatch{}, ErrUnavailable
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 128<<10+1))
	var batch OutboundObservationBatch
	if err != nil || len(data) > 128<<10 || decodeOutboundObservationJSON(data, &batch) != nil || !validOutboundObservationBatch(batch, cursor) {
		return OutboundObservationBatch{}, ErrUnavailable
	}
	// This private endpoint has exactly one Go encoder/DTO producer. Requiring
	// its canonical representation also rejects duplicate or case-folded keys,
	// omitted explicit nullable fields, and unknown content without ignoring it.
	canonical, err := json.Marshal(batch)
	if err != nil || !bytes.Equal(bytes.TrimSpace(data), canonical) {
		return OutboundObservationBatch{}, ErrUnavailable
	}
	return batch, nil
}
