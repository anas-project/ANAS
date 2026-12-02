package configschema

// REQUIREMENTS: CONSOLEUX-R-030 CONSOLEUX-R-031 CONSOLEUX-R-035
// Presentation is how a console shows one parameter: its name and help in
// every interface language, the settings group it belongs to, a display shape
// and whether it is folded away as advanced. It never changes validation; the
// parameter's type and constraints stay authoritative.

import (
	"bytes"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/anas-project/ANAS/internal/appcatalog"
	"gopkg.in/yaml.v3"
)

// PresentationGroups is the closed, ordered list of settings sections.
var PresentationGroups = []string{
	"access", "identity", "storage", "features", "resources", "schedule",
	"logging", "localization", "credentials", "integration", "other",
}

// Display shapes beyond the validation formats. A display shape only tells the
// console which control to draw; the stored value keeps the parameter's own
// type and constraints.
const (
	DisplayList     = "list"
	DisplaySize     = "size"
	DisplayDuration = "duration"
	DisplayURL      = "url"
	DisplayPort     = "port"
	DisplayPair     = "pair"
)

var displayFormats = map[string]bool{
	DisplayList: true, DisplaySize: true, DisplayDuration: true, DisplayURL: true, DisplayPort: true, DisplayPair: true,
}

var displayUnits = map[string]map[string]bool{
	DisplaySize:     {"B": true, "K": true, "M": true, "G": true, "T": true},
	DisplayDuration: {"seconds": true, "minutes": true, "hours": true, "days": true},
}

type Presentation struct {
	Label  map[string]string `yaml:"label"`
	Help   map[string]string `yaml:"help"`
	Group  string            `yaml:"group"`
	Format string            `yaml:"format"`
	// Units lists the units a console offers, in binary multiples for sizes.
	// For an int parameter the first unit is the one the stored value counts
	// in, so a console converts back to it; a string parameter stores the
	// number followed by the chosen size letter.
	Units    []string `yaml:"units"`
	Advanced bool     `yaml:"advanced"`
	// Values names allowed values for people: value -> language -> text, so
	// a choice reads "Query a URL" instead of the stored token "url".
	Values map[string]map[string]string `yaml:"values"`
}

// PresentationFile is the content of a Module's presentation.yml and of the
// embedded global presentation declarations.
type PresentationFile struct {
	// Module names the Module itself for people: a short title and a
	// one-line summary in every interface language (CONSOLEUX-R-060).
	Module     *ModulePresentation     `yaml:"module"`
	Parameters map[string]Presentation `yaml:"parameters"`
}

// ModulePresentation is the Module's own display name and summary.
type ModulePresentation struct {
	Title   map[string]string `yaml:"title"`
	Summary map[string]string `yaml:"summary"`
}

// Validate checks languages and empty text like a parameter's.
func (m ModulePresentation) Validate() error {
	for field, text := range map[string]map[string]string{"title": m.Title, "summary": m.Summary} {
		for language, value := range text {
			if !appcatalog.SupportedKey(language) {
				return fmt.Errorf("module %s language %q is not an interface language", field, language)
			}
			if strings.TrimSpace(value) == "" {
				return fmt.Errorf("module %s.%s is empty", field, language)
			}
		}
	}
	return nil
}

// MissingLanguages lists the interface languages without a title or summary.
func (m ModulePresentation) MissingLanguages() []string {
	var missing []string
	for _, language := range appcatalog.SupportedLanguages {
		if strings.TrimSpace(m.Title[language]) == "" || strings.TrimSpace(m.Summary[language]) == "" {
			missing = append(missing, language)
		}
	}
	return missing
}

// ParsePresentationFile decodes strictly: unknown keys fail rather than being
// silently ignored, so a misspelt field cannot hide a missing translation.
func ParsePresentationFile(body []byte) (PresentationFile, error) {
	var file PresentationFile
	decoder := yaml.NewDecoder(bytes.NewReader(body))
	decoder.KnownFields(true)
	if err := decoder.Decode(&file); err != nil {
		return PresentationFile{}, err
	}
	return file, nil
}

func isDisplayFormat(format string) bool {
	if displayFormats[format] {
		return true
	}
	_, ok := formats[format]
	return ok
}

// Validate checks one parameter's presentation. Language maps may only use the
// interface languages and may not hold empty text; completeness of built-in
// translations is a release gate, not a load-time rule, so a third-party
// Module with partial text still loads and falls back like the catalog does.
func (p Presentation) Validate() error {
	if p.Group != "" && !slices.Contains(PresentationGroups, p.Group) {
		return fmt.Errorf("group %q is not one of %s", p.Group, strings.Join(PresentationGroups, ", "))
	}
	if p.Format != "" && !isDisplayFormat(p.Format) {
		return fmt.Errorf("format %q is not a known display or validation format", p.Format)
	}
	if len(p.Units) > 0 {
		allowed := displayUnits[p.Format]
		if allowed == nil {
			return fmt.Errorf("units are only valid with format size or duration")
		}
		for _, unit := range p.Units {
			if !allowed[unit] {
				return fmt.Errorf("unit %q is not valid for format %s", unit, p.Format)
			}
		}
	}
	texts := map[string]map[string]string{"label": p.Label, "help": p.Help}
	for value, labels := range p.Values {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("values has an empty value")
		}
		texts["values."+value] = labels
	}
	for field, text := range texts {
		for language, value := range text {
			if !appcatalog.SupportedKey(language) {
				return fmt.Errorf("%s language %q is not an interface language", field, language)
			}
			if strings.TrimSpace(value) == "" {
				return fmt.Errorf("%s.%s is empty", field, language)
			}
		}
	}
	return nil
}

// MissingLanguages lists the interface languages without a label or help text.
func (p Presentation) MissingLanguages() []string {
	var missing []string
	for _, language := range appcatalog.SupportedLanguages {
		if strings.TrimSpace(p.Label[language]) == "" || strings.TrimSpace(p.Help[language]) == "" {
			missing = append(missing, language)
		}
	}
	return missing
}

// GroupOrDefault places an undeclared parameter in the last section.
func (p Presentation) GroupOrDefault() string {
	if p.Group == "" {
		return "other"
	}
	return p.Group
}

// Text picks one language with the catalog's fallback: Traditional Chinese
// falls back to Simplified Chinese first, every other language to English.
func Text(values map[string]string, language string) string {
	return appcatalog.Text(values).Resolve(language)
}

// ValidatePresentationFile checks every entry and that each names a declared
// parameter.
func ValidatePresentationFile(file PresentationFile, declared []string) error {
	if file.Module != nil {
		if err := file.Module.Validate(); err != nil {
			return err
		}
	}
	names := make([]string, 0, len(file.Parameters))
	for name := range file.Parameters {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if !slices.Contains(declared, name) {
			return fmt.Errorf("presentation for undeclared parameter %q", name)
		}
		if err := file.Parameters[name].Validate(); err != nil {
			return fmt.Errorf("parameter %q: %w", name, err)
		}
	}
	return nil
}
