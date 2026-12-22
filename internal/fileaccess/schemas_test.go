package fileaccess

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type schemaFields struct {
	Type                 string         `yaml:"type"`
	AdditionalProperties *bool          `yaml:"additional_properties"`
	Required             []string       `yaml:"required"`
	Properties           map[string]any `yaml:"properties"`
}

func contractSchema(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("..", "..", "contracts", Contract, "schemas", name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// TEST_CASES: FILEACCESS-T-001
func TestSchemaRequiredFieldsMatchWireTypes(t *testing.T) {
	tests := []struct {
		schema string
		value  any
		stage  string
	}{
		{"resource.yml", Spec{}, ""},
		{"context.yml", Context{}, ""},
		{"request.yml", Request{}, ""},
		{"application-request.yml", ApplicationQuery{}, ""}, {"application-result.yml", ApplicationAccess{}, ""},
		{"identity.yml", Identity{}, ""},
		{"mapping-observation.yml", MappingObservation{}, ""},
		{"binding.yml", Binding{}, ""},
		{"identity-result.yml", Result{}, StageIdentityResolved},
		{"prepared-result.yml", Result{}, StagePrepared},
	}
	for _, test := range tests {
		t.Run(test.schema, func(t *testing.T) {
			var schema schemaFields
			if err := yaml.Unmarshal(contractSchema(t, test.schema), &schema); err != nil {
				t.Fatal(err)
			}
			if schema.Type != "object" || schema.AdditionalProperties == nil || *schema.AdditionalProperties {
				t.Fatal("wire schema must be a closed object")
			}
			var expected []string
			typ := reflect.TypeOf(test.value)
			for i := 0; i < typ.NumField(); i++ {
				name := strings.Split(typ.Field(i).Tag.Get("json"), ",")[0]
				if test.stage == StageIdentityResolved && name == "binding" || test.stage == StagePrepared && name == "home_label" {
					continue
				}
				expected = append(expected, name)
			}
			var actual []string
			for name := range schema.Properties {
				actual = append(actual, name)
			}
			slices.Sort(expected)
			slices.Sort(actual)
			slices.Sort(schema.Required)
			required := expected
			if test.stage == StageIdentityResolved {
				required = slices.DeleteFunc(slices.Clone(expected), func(k string) bool { return k == "home_label" })
			}
			if test.schema == "context.yml" {
				required = slices.DeleteFunc(slices.Clone(expected), func(k string) bool { return k == "require_application_group" })
			}
			if !slices.Equal(expected, actual) || !slices.Equal(required, schema.Required) {
				t.Fatalf("schema properties=%v required=%v want properties=%v required=%v", actual, schema.Required, expected, required)
			}
			if test.stage != "" {
				field, ok := schema.Properties["stage"].(map[string]any)
				values, valid := field["enum"].([]any)
				if !ok || !valid || len(values) != 1 || values[0] != test.stage {
					t.Fatal("result branch does not pin its stage")
				}
			}
		})
	}
}

// TEST_CASES: FILEACCESS-T-001
func TestSchemaAnchorsAcceptCanonicalIdentityAndRejectLabels(t *testing.T) {
	for file, field := range map[string]string{"resource.yml": "actor", "identity.yml": "anchor", "application-request.yml": "anchor"} {
		var schema schemaFields
		if err := yaml.Unmarshal(contractSchema(t, file), &schema); err != nil {
			t.Fatal(err)
		}
		properties, ok := schema.Properties[field].(map[string]any)
		pattern, present := properties["pattern"].(string)
		if !ok || !present {
			t.Fatalf("%s missing anchor format", file)
		}
		expression, err := regexp.Compile(pattern)
		if err != nil || !expression.MatchString(exampleSpec().Actor) ||
			expression.MatchString("alice") || expression.MatchString(strings.ToUpper(exampleSpec().Actor)) {
			t.Fatalf("%s anchor schema does not match the protocol: %v", file, err)
		}
	}
}
