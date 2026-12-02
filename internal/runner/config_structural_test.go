package runner

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/config"
)

// yamlFieldType follows yaml tags from typ along path and reports whether the
// path names a decoded field.
func yamlFieldType(typ reflect.Type, path []string) bool {
	for _, name := range path {
		if typ.Kind() == reflect.Pointer {
			typ = typ.Elem()
		}
		if typ.Kind() != reflect.Struct {
			return false
		}
		found := false
		for index := 0; index < typ.NumField(); index++ {
			field := typ.Field(index)
			if strings.Split(field.Tag.Get("yaml"), ",")[0] == name {
				typ, found = field.Type, true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// REQUIREMENTS: CONSOLE-R-027
func TestStructuralSettingsNameDecodedConfigFields(t *testing.T) {
	for path := range structuralSettings {
		if !yamlFieldType(reflect.TypeOf(config.File{}), strings.Split(path, ".")) {
			t.Errorf("structural setting %s is not a config.yml field", path)
		}
	}
	for field := range structuralModuleSettings {
		if !yamlFieldType(reflect.TypeOf(config.ModuleConfig{}), []string{field}) {
			t.Errorf("structural setting modules.<module>.%s is not a config.yml field", field)
		}
	}
}

// REQUIREMENTS: CONSOLE-R-027
func TestWorkspaceConfigStructuralChangePolicy(t *testing.T) {
	setRollback := func(key string, value any) func(application.ConfigCandidate) {
		return func(candidate application.ConfigCandidate) {
			candidate.Document["rollback"] = map[string]any{"snapshot": map[string]any{key: value}}
		}
	}
	for _, test := range []struct {
		name, path, apply string
		mutate            func(application.ConfigCandidate)
	}{
		{"plain", "identity.iam.default_protocol", "render-and-recreate", func(candidate application.ConfigCandidate) {
			candidate.Document["identity"] = map[string]any{"iam": map[string]any{"default_protocol": "saml"}}
		}},
		{"lock-bound", "rollback.snapshot.keep_auto", "update-modules-then-apply", setRollback("keep_auto", 3)},
	} {
		t.Run(test.name, func(t *testing.T) {
			service, _ := newConfigApplicationTestService(t, configApplicationTestBody, false)
			snapshot, err := service.GetConfig(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			candidate := candidateFromConfigSnapshot(t, snapshot)
			test.mutate(candidate)
			validation, err := service.ValidateConfig(context.Background(), candidate)
			if err != nil {
				t.Fatal(err)
			}
			change := configChangeByPath(t, validation.Changes, test.path)
			if change.Effect != "container_recreate" || change.Apply != test.apply || !change.Editable {
				t.Fatalf("change = %+v", change)
			}
		})
	}

	t.Run("undeclared", func(t *testing.T) {
		service, _ := newConfigApplicationTestService(t, configApplicationTestBody, false)
		snapshot, err := service.GetConfig(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		candidate := candidateFromConfigSnapshot(t, snapshot)
		setRollback("root", "/srv/snapshots")(candidate)
		_, err = service.ValidateConfig(context.Background(), candidate)
		requireConfigApplicationError(t, err, application.ErrorKindInvalidArgument, "config_field_read_only")
	})
}
