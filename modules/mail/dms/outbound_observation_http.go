package dms

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
)

func (h Handler) serveOutboundObservations(w http.ResponseWriter, r *http.Request) {
	if h.OutboundObserver == nil {
		reply(w, http.StatusServiceUnavailable, map[string]string{"error": "outbound-observation-unavailable"})
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 {
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalid-observation-cursor"})
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	var input struct {
		Cursor string `json:"cursor"`
	}
	if err != nil || decodeOutboundObservationJSON(data, &input) != nil || len(input.Cursor) > 2048 {
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalid-observation-cursor"})
		return
	}
	canonical, err := json.Marshal(input)
	if err != nil || !bytes.Equal(bytes.TrimSpace(data), canonical) {
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalid-observation-cursor"})
		return
	}
	batch, err := h.OutboundObserver.Read(r.Context(), input.Cursor)
	if errors.Is(err, ErrConflict) {
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalid-observation-cursor"})
		return
	}
	if err != nil || !validOutboundObservationBatch(batch, input.Cursor) {
		reply(w, http.StatusServiceUnavailable, map[string]string{"error": "outbound-observation-unavailable"})
		return
	}
	reply(w, http.StatusOK, batch)
}
