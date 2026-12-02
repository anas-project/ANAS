package fileaccess

import (
	"bytes"
	"strings"
	"testing"
)

// TEST_CASES: FILEACCESS-T-002
func TestStrictRequestEnvelope(t *testing.T) {
	request := exampleRequest(t)
	body := encode(t, request)
	if got, err := ParseRequest(append(body, '\n')); err != nil || got != request {
		t.Fatalf("valid request: %v", err)
	}
	tests := map[string][]byte{
		"duplicate":  bytes.Replace(body, []byte(`"actor":`), []byte(`"actor":"8f166e0a-2487-414f-92f7-8f4ebc3d5df8","actor":`), 1),
		"case_alias": bytes.Replace(body, []byte(`"actor":`), []byte(`"Actor":`), 1),
		"unknown":    bytes.Replace(body, []byte(`"context":`), []byte(`"uid":0,"context":`), 1),
		"null":       []byte("null"),
		"trailing":   append(append([]byte{}, body...), []byte("\n{}")...),
		"oversized":  []byte(strings.Repeat(" ", MaxJSONBytes) + "{}"),
		"encoding":   append(append([]byte{}, body...), 0xff),
	}
	for name, value := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseRequest(value); err == nil {
				t.Fatal("accepted non-contract JSON")
			}
		})
	}
}

// TEST_CASES: FILEACCESS-T-002
func TestStrictProviderResult(t *testing.T) {
	result := exampleResult(t)
	result.Stage, result.Binding = StagePrepared, exampleBinding()
	body := encode(t, result)
	tests := map[string][]byte{
		"duplicate_uid":   bytes.Replace(body, []byte(`"uid":20001`), []byte(`"uid":30001,"uid":20001`), 1),
		"case_alias":      bytes.Replace(body, []byte(`"uid":20001`), []byte(`"UID":20001`), 1),
		"ready_boolean":   bytes.Replace(body, []byte(`"stage":`), []byte(`"ready":true,"stage":`), 1),
		"missing_ro":      bytes.Replace(body, []byte(`"read_only":false,`), nil, 1),
		"missing_device":  bytes.Replace(body, []byte(`"device":37,`), nil, 1),
		"null_ro":         bytes.Replace(body, []byte(`"read_only":false`), []byte(`"read_only":null`), 1),
		"negative_uid":    bytes.Replace(body, []byte(`"uid":20001`), []byte(`"uid":-1`), 1),
		"float_uid":       bytes.Replace(body, []byte(`"uid":20001`), []byte(`"uid":20001.0`), 1),
		"overflow_uid":    bytes.Replace(body, []byte(`"uid":20001`), []byte(`"uid":4294967296`), 1),
		"null_groups":     bytes.Replace(body, []byte(`"groups":[20000,20002]`), []byte(`"groups":null`), 1),
		"stdout_preamble": append([]byte("provider log\n"), body...),
		"trailing_result": append(append([]byte{}, body...), body...),
	}
	for name, value := range tests {
		t.Run(name, func(t *testing.T) {
			if bytes.Equal(value, body) {
				t.Fatal("invalid-result fixture did not mutate the wire value")
			}
			if _, err := ParseResult(value, exampleRequest(t)); err == nil {
				t.Fatal("accepted ambiguous or incomplete Provider observation")
			}
		})
	}
}
