package client

import (
	"bytes"
	"context"
	"encoding/json"
)

// Rates are bytes per second. Zero means unlimited only for a configured cap.
type Rates struct {
	Download int64 `json:"download"`
	Upload   int64 `json:"upload"`
}

func (r Rates) Valid() bool {
	return r.Download >= 0 && r.Upload >= 0 && r.Download <= 1<<50 && r.Upload <= 1<<50
}
func readRates(m map[string]json.RawMessage, down, up string) (Rates, bool) {
	var r Rates
	if field(m, down, &r.Download) != nil || field(m, up, &r.Upload) != nil || !r.Valid() {
		return Rates{}, false
	}
	return r, true
}
func hasSpeedFields(m map[string]json.RawMessage) bool {
	_, ok := readRates(m, "downloadSpeedLimit", "uploadSpeedLimit")
	return ok
}
func (r Rates) matches(m map[string]json.RawMessage) bool {
	got, ok := readRates(m, "downloadSpeedLimit", "uploadSpeedLimit")
	return ok && got == r
}

// Throughput reads payload speed, including upload from completed BT tasks.
func (c *Client) Throughput(ctx context.Context) (Rates, error) {
	speed, _, err := c.TransferSummary(ctx)
	return speed, err
}

// TransferSummary exposes only aggregate speed and active download count.
func (c *Client) TransferSummary(ctx context.Context) (Rates, int, error) {
	running := 0
	raw, err := c.get(ctx, "tasks")
	var rows []json.RawMessage
	if err != nil || json.Unmarshal(raw, &rows) != nil || rows == nil {
		return Rates{}, 0, ErrObservation
	}
	var total Rates
	for _, row := range rows {
		task, err := object(row)
		var status string
		var uploading bool
		if err != nil || field(task, "status", &status) != nil || field(task, "uploading", &uploading) != nil {
			return Rates{}, 0, ErrObservation
		}
		if !uploading && (status == "done" || status == "pause" || status == "error" || status == "wait" || status == "ready") {
			continue
		}
		progress, err := object(bytes.TrimSpace(task["progress"]))
		rate, ok := readRates(progress, "speed", "uploadSpeed")
		if err != nil || !ok {
			return Rates{}, 0, ErrObservation
		}
		if status == "running" {
			running++
			total.Download += rate.Download
		}
		if uploading || status == "running" {
			total.Upload += rate.Upload
		}
		if !total.Valid() {
			return Rates{}, 0, ErrObservation
		}
	}
	return total, running, nil
}
