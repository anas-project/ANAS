// TEST_CASES: GPD-T-001
package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestCLIValidatesWithoutReflectingPrivateConfiguration(t *testing.T) {
	body, err := os.ReadFile("../../testdata/config.json")
	if err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	if code := run(nil, bytes.NewReader(body), &out, &diag); code != 0 || diag.Len() != 0 {
		t.Fatalf("code=%d diagnostics=%s", code, &diag)
	}
	var result map[string]any
	if json.Unmarshal(out.Bytes(), &result) != nil || result["configured_users"] != float64(2) || result["enabled_users"] != float64(2) || result["valid"] != true {
		t.Fatal("invalid public result", &out)
	}
	if strings.Contains(out.String(), "anchor") || strings.Contains(out.String(), "record_a") || strings.Contains(out.String(), "00000000-") {
		t.Fatal("private config reflected")
	}
	out.Reset()
	diag.Reset()
	if code := run(nil, strings.NewReader(`{"secret-marker":"must-not-reflect"}`), &out, &diag); code != 2 || out.Len() != 0 || strings.Contains(diag.String(), "secret-marker") || strings.Contains(diag.String(), "must-not-reflect") {
		t.Fatal("invalid input reflected or succeeded", code, &out, &diag)
	}
}
