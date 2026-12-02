package runner

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"testing"
)

var errBandwidthEvidence = errors.New("incomplete bandwidth evidence")

// tc is a root-owned tool in the disposable guest. Retain its original JSON
// as evidence, and reject missing/reset/ambiguous counters instead of turning
// those into zero traffic or accepting a different class.
func bandwidthCounters(raw []byte) (map[string]uint64, error) {
	if len(raw) == 0 || len(raw) > 1<<20 {
		return nil, errBandwidthEvidence
	}
	var rows []map[string]json.RawMessage
	if json.Unmarshal(raw, &rows) != nil || len(rows) != 3 {
		return nil, errBandwidthEvidence
	}
	out := map[string]uint64{}
	for _, row := range rows {
		var kind, handle, classid string
		if json.Unmarshal(row["class"], &kind) != nil || kind != "htb" {
			return nil, errBandwidthEvidence
		}
		_ = json.Unmarshal(row["handle"], &handle)
		_ = json.Unmarshal(row["classid"], &classid)
		if handle == "" {
			handle = classid
		} else if classid != "" && handle != classid {
			return nil, errBandwidthEvidence
		}
		if handle != "1:1" && handle != "1:2" && handle != "1:3" {
			return nil, errBandwidthEvidence
		}
		if _, exists := out[handle]; exists {
			return nil, errBandwidthEvidence
		}
		var n uint64
		var stats map[string]json.RawMessage
		if json.Unmarshal(row["stats"], &stats) != nil || len(stats["bytes"]) == 0 || bytes.Equal(bytes.TrimSpace(stats["bytes"]), []byte("null")) || json.Unmarshal(stats["bytes"], &n) != nil {
			return nil, errBandwidthEvidence
		}
		out[handle] = n
	}
	return out, nil
}

func bandwidthRate(before, after uint64, seconds float64, cap int64, saturate bool) (float64, error) {
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 20 || seconds > 90 || cap <= 0 || cap > 1<<30 || after < before {
		return 0, errBandwidthEvidence
	}
	value := float64(after - before)
	if value > float64(cap)*seconds*1.08+32768 || (saturate && value < float64(cap)*seconds*0.70) {
		return value / seconds, fmt.Errorf("bandwidth outside frozen bound: bytes=%d seconds=%.3f cap=%d", after-before, seconds, cap)
	}
	return value / seconds, nil
}

func TestBandwidthEvidenceRejectsMissingResetAndUnsaturatedCounters(t *testing.T) {
	// Exact schema observed from the fixed guest's actual tc command: class
	// identifies HTB and counters live inside stats, not invented flat keys.
	raw := []byte(`[{"class":"htb","handle":"1:1","stats":{"bytes":100}},{"class":"htb","handle":"1:2","stats":{"bytes":70}},{"class":"htb","handle":"1:3","stats":{"bytes":30}}]`)
	if v, e := bandwidthCounters(raw); e != nil || v["1:1"] != 100 || len(v) != 3 {
		t.Fatal(v, e)
	}
	for _, replacement := range [][2]string{
		{`"bytes":100`, `"bytes":null`}, {`"bytes":100`, `"bytes":-1`}, {`"bytes":100`, `"bytes":1.5`},
		{`"bytes":100`, `"packets":100`}, {`"1:3"`, `"1:2"`}, {`"1:3"`, `"1:4"`},
		{`"class":"htb"`, `"class":"other"`}, {`"handle":"1:1"`, `"handle":"1:1","classid":"1:2"`},
		{`"stats":{"bytes":100}`, `"bytes":100`}, {`"stats":{"bytes":100}`, `"stats":null`},
	} {
		v := bytes.Replace(raw, []byte(replacement[0]), []byte(replacement[1]), 1)
		if _, e := bandwidthCounters(v); e == nil {
			t.Fatal("invalid counter accepted", string(v))
		}
	}
	for _, test := range []struct {
		name          string
		before, after uint64
		seconds       float64
		cap           int64
	}{
		{"reset", 100, 50, 20, 1024}, {"short", 0, 100, 1, 1024}, {"slow source", 0, 100, 20, 1024},
		{"two independent global caps", 0, 40 * 262144, 20, 262144},
		{"nan", 0, 100, math.NaN(), 1024}, {"unbounded", 0, 100, 20, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, e := bandwidthRate(test.before, test.after, test.seconds, test.cap, true); e == nil {
				t.Fatal("invalid window accepted")
			}
		})
	}
	if _, e := bandwidthRate(100, 100+20*262144, 20, 262144, true); e != nil {
		t.Fatal(e)
	}
}
