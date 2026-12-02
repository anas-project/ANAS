package runner

// REQUIREMENTS: CONSOLEUX-R-032 CONSOLEUX-R-033 CONSOLEUX-R-050

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/appcatalog"
	"github.com/anas-project/ANAS/internal/configschema"
)

func TestGlobalPresentationParses(t *testing.T) {
	if _, err := parsePresentation(globalPresentationYAML, globalParameterNames()); err != nil {
		t.Fatal(err)
	}
}

// Every built-in parameter must carry a settings group and a name and help
// text in all eight interface languages. Third-party Modules may omit them;
// built-in ones may not.
func TestBuiltinParametersHaveCompletePresentation(t *testing.T) {
	reg, err := loadRegistry("../..")
	if err != nil {
		t.Fatal(err)
	}
	var problems []string
	check := func(path string, parameters []string, presentation func(string) (bool, []string, string)) {
		for _, parameter := range parameters {
			declared, missing, group := presentation(parameter)
			switch {
			case !declared:
				problems = append(problems, path+"."+parameter+": no presentation")
			case group == "":
				problems = append(problems, path+"."+parameter+": no group")
			case len(missing) > 0:
				problems = append(problems, path+"."+parameter+": missing "+strings.Join(missing, ","))
			}
		}
	}
	check("global", globalParameterNames(), func(parameter string) (bool, []string, string) {
		entry, ok := globalPresentation[parameter]
		return ok, entry.MissingLanguages(), entry.Group
	})
	for name, module := range reg {
		check(name, module.Parameters, func(parameter string) (bool, []string, string) {
			entry, ok := module.Presentation[parameter]
			return ok, entry.MissingLanguages(), entry.Group
		})
	}
	// CONSOLEUX-R-060: every built-in Module also names itself.
	for name, module := range reg {
		switch {
		case module.Display == nil:
			problems = append(problems, name+": no module title and summary")
		case len(module.Display.MissingLanguages()) > 0:
			problems = append(problems, name+": module text missing "+strings.Join(module.Display.MissingLanguages(), ","))
		}
	}
	sort.Strings(problems)
	if len(problems) > 0 {
		t.Fatalf("%d parameters lack complete presentation:\n%s", len(problems), strings.Join(problems, "\n"))
	}
}

// Built-in catalog entries show their name and summary in all eight languages
// in the portal and the console.
func TestBuiltinCatalogEntriesNameAndSummaryInEveryLanguage(t *testing.T) {
	reg, err := loadRegistry("../..")
	if err != nil {
		t.Fatal(err)
	}
	var problems []string
	for name, module := range reg {
		for _, application := range module.Applications {
			for field, text := range map[string]appcatalog.Text{"display_name": application.DisplayName, "summary": application.Summary} {
				for _, language := range appcatalog.SupportedLanguages {
					if strings.TrimSpace(text[language]) == "" {
						problems = append(problems, name+"/"+application.Name+"."+field+"."+language)
					}
				}
			}
		}
	}
	sort.Strings(problems)
	if len(problems) > 0 {
		t.Fatalf("catalog text missing:\n%s", strings.Join(problems, "\n"))
	}
}

func TestModulePresentationRejectsUndeclaredParameters(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, presentationFileName), []byte("parameters:\n  ghost:\n    group: other\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadModulePresentation(dir, "demo", []string{"real"}); err == nil || !strings.Contains(err.Error(), "ghost") {
		t.Fatalf("err = %v", err)
	}
	empty := t.TempDir()
	if presentation, err := loadModulePresentation(empty, "demo", []string{"real"}); err != nil || len(presentation.Parameters) != 0 || presentation.Module != nil {
		t.Fatalf("missing file must load empty: %v %v", presentation, err)
	}
}

// REQUIREMENTS: CONSOLEUX-R-035
// An int size or duration is converted back to the first declared unit, so a
// built-in one without units would leave the console guessing its scale.
func TestBuiltinIntSizesAndDurationsDeclareStoredUnit(t *testing.T) {
	reg, err := loadRegistry("../..")
	if err != nil {
		t.Fatal(err)
	}
	for name, module := range reg {
		for parameter, entry := range module.Presentation {
			if entry.Format != configschema.DisplaySize && entry.Format != configschema.DisplayDuration {
				continue
			}
			if module.Types[parameter].Kind == "int" && len(entry.Units) == 0 {
				t.Errorf("%s.%s is an int %s without units", name, parameter, entry.Format)
			}
		}
	}
}

// REQUIREMENTS: CONSOLEUX-R-036
// The console edits a json_object parameter as key-value rows, so a built-in
// default must be empty or a JSON object, not an array.
func TestBuiltinJSONObjectDefaultsAreObjects(t *testing.T) {
	reg, err := loadRegistry("../..")
	if err != nil {
		t.Fatal(err)
	}
	for name, module := range reg {
		for parameter, entry := range module.Presentation {
			if entry.Format != configschema.FormatJSONObject {
				continue
			}
			value := strings.TrimSpace(module.Defaults[parameter])
			var object map[string]any
			if value != "" && json.Unmarshal([]byte(value), &object) != nil {
				t.Errorf("%s.%s is shown as a JSON object but defaults to %q", name, parameter, value)
			}
		}
	}
}
