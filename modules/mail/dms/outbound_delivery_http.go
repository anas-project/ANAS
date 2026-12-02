package dms

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
)

func (h Handler) serveOutboundDelivery(w http.ResponseWriter, r *http.Request) {
	if h.DeliveryObserver == nil {
		reply(w, 503, map[string]string{"error": "native-delivery-unavailable"})
		return
	}
	if r.Method != http.MethodPost {
		reply(w, 404, map[string]string{"error": "not-found"})
		return
	}
	var result any
	var err error
	switch r.URL.Path {
	case "/v1/outbound/delivery/bind":
		var in OutboundDeliveryBindRequest
		if !decode(w, r, &in) || !ValidOutboundDeliveryBindRequest(in) {
			reply(w, 400, map[string]string{"error": "invalid-native-binding"})
			return
		}
		result, err = h.DeliveryObserver.Bind(r.Context(), in)
	case "/v1/outbound/delivery/read":
		var in struct {
			Cursor string `json:"cursor"`
		}
		if !decode(w, r, &in) || len(in.Cursor) > 128 {
			reply(w, 400, map[string]string{"error": "invalid-native-cursor"})
			return
		}
		result, err = h.DeliveryObserver.Read(r.Context(), in.Cursor)
	default:
		reply(w, 404, map[string]string{"error": "not-found"})
		return
	}
	if errors.Is(err, ErrConflict) {
		reply(w, 409, map[string]string{"error": "native-delivery-conflict"})
		return
	}
	if err != nil {
		reply(w, 503, map[string]string{"error": "native-delivery-unavailable"})
		return
	}
	reply(w, 200, result)
}

func (c *Client) deliveryRequest(ctx context.Context, path string, input, output any) error {
	raw, err := json.Marshal(input)
	if err != nil || len(raw) > 1<<20 {
		return ErrConflict
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(raw))
	if err != nil {
		return ErrConflict
	}
	r.Header.Set("Authorization", "Bearer "+c.token)
	r.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(r)
	if err != nil {
		return ErrUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return ErrUnavailable
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, (1<<20)+1))
	if err != nil || len(data) > 1<<20 || decodeOutboundObservationJSON(data, output) != nil {
		return ErrUnavailable
	}
	return nil
}

func (c *Client) BindOutboundDelivery(ctx context.Context, in OutboundDeliveryBindRequest) (OutboundDeliveryBinding, error) {
	if !ValidOutboundDeliveryBindRequest(in) {
		return OutboundDeliveryBinding{}, ErrConflict
	}
	work, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var out OutboundDeliveryBinding
	if err := c.deliveryRequest(work, "/v1/outbound/delivery/bind", in, &out); err != nil || !ValidOutboundDeliveryBinding(out, in) || out.CheckedAt.After(time.Now().Add(5*time.Second)) {
		return OutboundDeliveryBinding{}, ErrUnavailable
	}
	return out, nil
}

func (c *Client) ReadOutboundDelivery(ctx context.Context, cursor string) (OutboundDeliveryBatch, error) {
	if _, _, ok := parseDeliveryCursor(cursor); !ok {
		return OutboundDeliveryBatch{}, ErrConflict
	}
	work, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var out OutboundDeliveryBatch
	err := c.deliveryRequest(work, "/v1/outbound/delivery/read", struct {
		Cursor string `json:"cursor"`
	}{cursor}, &out)
	if err != nil || out.Schema != OutboundDeliverySchema || !outboundObservationUUID(out.SourceID) || out.CursorBefore != cursor || len(out.Events) > OutboundDeliveryMaximumEvents || out.Events == nil || out.CheckedAt.IsZero() || out.CheckedAt.After(time.Now().Add(5*time.Second)) {
		return OutboundDeliveryBatch{}, ErrUnavailable
	}
	return out, nil
}
