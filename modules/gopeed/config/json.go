// TEST_CASES: GPD-T-001
package config

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"unicode/utf8"
)

const MaxConfigBytes = 1 << 20

// object decodes exactly one object and checks this level's keys. Nested
// policy/user objects are checked separately by Decode; no raw decoder errors
// (which may include values) escape to callers.
func object(body []byte, allowed, required string) (map[string]json.RawMessage, error) {
	if len(body) == 0 || len(body) > MaxConfigBytes || !utf8.Valid(body) {
		return nil, invalid("JSON object size or encoding")
	}
	d := json.NewDecoder(bytes.NewReader(body))
	start, err := d.Token()
	if err != nil || start != json.Delim('{') {
		return nil, invalid("JSON object")
	}
	keys := map[string]bool{}
	for _, k := range strings.Fields(allowed) {
		keys[k] = true
	}
	out := map[string]json.RawMessage{}
	for d.More() {
		token, err := d.Token()
		key, ok := token.(string)
		if err != nil || !ok {
			return nil, invalid("JSON object key")
		}
		if _, exists := out[key]; exists || (allowed != "" && !keys[key]) {
			return nil, invalid("duplicate or unknown field")
		}
		var value json.RawMessage
		if d.Decode(&value) != nil || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return nil, invalid("null or invalid field")
		}
		out[key] = value
	}
	if end, err := d.Token(); err != nil || end != json.Delim('}') {
		return nil, invalid("JSON object ending")
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, invalid("trailing JSON")
	}
	for _, key := range strings.Fields(required) {
		if _, ok := out[key]; !ok {
			return nil, invalid("missing " + key)
		}
	}
	return out, nil
}
