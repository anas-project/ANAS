package deployment

import (
	"strings"
	"testing"
)

func TestManagedInstancesRejectAmbiguousDeclarations(t *testing.T) {
	base := `{"schema":"anas.managed-instances/v1","controller_service":"gateway","instances":{"opaque_a":"engine_a","opaque_b":"engine_b"}}`
	d, err := ParseManagedInstances([]byte(base))
	if err != nil {
		t.Fatal(err)
	}
	clone := d.Clone()
	clone.Instances["opaque_a"] = "changed"
	if d.Instances["opaque_a"] != "engine_a" {
		t.Fatal("clone aliases registry")
	}
	for name, body := range map[string]string{
		"duplicate":           strings.Replace(base, `"schema":`, `"schema":"other","schema":`, 1),
		"alias":               strings.Replace(base, `"schema":`, `"Schema":`, 1),
		"missing":             `{"schema":"anas.managed-instances/v1","controller_service":"gateway"}`,
		"null":                strings.Replace(base, `"opaque_a":"engine_a"`, `"opaque_a":null`, 1),
		"duplicate id":        strings.Replace(base, `"opaque_b"`, `"opaque_a"`, 1),
		"duplicate service":   strings.Replace(base, `"engine_b"`, `"engine_a"`, 1),
		"controller exposure": strings.Replace(base, `"engine_a"`, `"gateway"`, 1),
		"path":                strings.Replace(base, `"opaque_a"`, `"../../other"`, 1),
		"option":              strings.Replace(base, `"engine_a"`, `"--all"`, 1),
		"trailing":            base + ` {}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseManagedInstances([]byte(body)); err == nil {
				t.Fatal("unsafe registry accepted")
			}
		})
	}
}
