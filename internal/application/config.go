package application

import (
	"context"

	"github.com/anas-project/ANAS/internal/configschema"
)

// ConfigService is the transport-neutral workspace configuration boundary.
// Implementations project the same declarations and validation used by the
// CLI; adapters must not reconstruct schema or configuration rules themselves.
type ConfigService interface {
	GetConfig(context.Context) (ConfigSnapshot, error)
	ValidateConfig(context.Context, ConfigCandidate) (ConfigValidationResult, error)
	PutConfig(context.Context, ConfigPutRequest, ConfigCommitObserver) (ConfigPutResult, error)
}

type ConfigServiceFactory func(workspacePath string) ConfigService

// ConfigDocument is a JSON-compatible desired-state object. It deliberately
// excludes transport envelope fields such as ETag and workspace ID.
type ConfigDocument map[string]any

// ModuleSelected reports whether the document selects the Module. A disabled
// Module keeps its settings under modules.<name> with enabled: false.
func (document ConfigDocument) ModuleSelected(name string) bool {
	modules, _ := document["modules"].(map[string]any)
	raw, present := modules[name]
	module, _ := raw.(map[string]any)
	enabled, set := module["enabled"].(bool)
	return present && (!set || enabled)
}

type ConfigSensitiveOperation string

const (
	ConfigSensitiveUnchanged ConfigSensitiveOperation = "unchanged"
	ConfigSensitiveSet       ConfigSensitiveOperation = "set"
	ConfigSensitiveUnset     ConfigSensitiveOperation = "unset"
)

type ConfigSensitiveMutation struct {
	Operation ConfigSensitiveOperation `json:"operation"`
	Value     *string                  `json:"value,omitempty"`
}

type ConfigCandidate struct {
	// Bootstrap is set by the authenticated console, never the request body.
	Bootstrap bool                               `json:"-"`
	Document  ConfigDocument                     `json:"config"`
	Sensitive map[string]ConfigSensitiveMutation `json:"sensitive"`
}

type ConfigPreconditionMode string

const (
	ConfigPreconditionNone       ConfigPreconditionMode = "none"
	ConfigPreconditionMatch      ConfigPreconditionMode = "match"
	ConfigPreconditionMustCreate ConfigPreconditionMode = "must_create"
)

type ConfigPutRequest struct {
	OperationID       string
	Candidate         ConfigCandidate
	Precondition      ConfigPreconditionMode
	ExpectedValidator string
	// ExpectedStoredInputs is an in-process-only Secret Store precondition.
	// A nil value requires absence; a non-nil value must match the current
	// module-owned managed input exactly. Never serialize or log this map.
	ExpectedStoredInputs map[string]*string `json:"-"`
}

type ConfigField struct {
	Path           string                   `json:"path"`
	DocumentPath   []string                 `json:"document_path"`
	Module         string                   `json:"module"`
	Parameter      string                   `json:"parameter"`
	Type           string                   `json:"type"`
	AllowedValues  []string                 `json:"allowed_values"`
	Default        string                   `json:"default,omitempty"`
	SetupValue     string                   `json:"setup_value,omitempty"`
	HasDefault     bool                     `json:"has_default"`
	DefaultSource  string                   `json:"default_source"`
	InheritsFrom   string                   `json:"inherits_from,omitempty"`
	InputRequired  bool                     `json:"input_required"`
	MustResolve    bool                     `json:"must_resolve"`
	Constraints    configschema.Constraints `json:"constraints"`
	Sensitive      bool                     `json:"sensitive"`
	StoreInput     bool                     `json:"store_input,omitempty"`
	SensitiveState string                   `json:"sensitive_state,omitempty"`
	Editable       bool                     `json:"editable"`
	EditCommand    string                   `json:"edit_command,omitempty"`
	Effect         string                   `json:"effect"`
	Apply          string                   `json:"apply,omitempty"`
	Description    string                   `json:"description,omitempty"`
	// Console presentation. Label and Help carry one language chosen per
	// request by LocalizeConfigFields; Labels and Helps keep every language and
	// never leave the process.
	Label      string            `json:"label,omitempty"`
	Help       string            `json:"help,omitempty"`
	Labels     map[string]string `json:"-"`
	Helps      map[string]string `json:"-"`
	Group      string            `json:"group"`
	FormatHint string            `json:"format_hint,omitempty"`
	Units      []string          `json:"units,omitempty"`
	Advanced   bool              `json:"advanced"`
	// Options names choices for people. For an enum they label the allowed
	// values; for a DNS provider they are the providers ANAS knows, which the
	// console offers as a list.
	Options []ConfigOption `json:"options,omitempty"`
}

// ConfigOption is one choice: the stored value and its display name in the
// request language (Labels keeps every language and never leaves the process).
type ConfigOption struct {
	Value  string            `json:"value"`
	Label  string            `json:"label"`
	Labels map[string]string `json:"-"`
	// Credentials are the workspace secrets a DNS provider needs for this
	// engine. The console writes them through the sensitive operation map
	// under secrets.<KEY>; values never leave the server.
	Credentials []ConfigCredential `json:"credentials,omitempty"`
	// RequiredParameters are parameters of the same Module that must be set
	// while this choice applies, chosen here or inherited.
	RequiredParameters []string `json:"required_parameters,omitempty"`
}

// ConfigCredential is one secret a choice needs and whether it is stored.
type ConfigCredential struct {
	Key      string `json:"key"`
	Path     string `json:"path"`
	Optional bool   `json:"optional"`
	State    string `json:"state"`
}

// LocalizeConfigFields picks each field's label and help for one interface
// language, with the application catalog's fallback order.
func LocalizeConfigFields(fields []ConfigField, language string) []ConfigField {
	out := make([]ConfigField, len(fields))
	for i, field := range fields {
		field.Label = configschema.Text(field.Labels, language)
		field.Help = configschema.Text(field.Helps, language)
		if len(field.Options) > 0 {
			options := make([]ConfigOption, len(field.Options))
			for j, option := range field.Options {
				option.Label = configschema.Text(option.Labels, language)
				if option.Label == "" {
					option.Label = option.Value
				}
				options[j] = option
			}
			field.Options = options
		}
		out[i] = field
	}
	return out
}

type ConfigSnapshot struct {
	Managed          bool           `json:"managed"`
	Validator        string         `json:"-"`
	Config           ConfigDocument `json:"config"`
	AvailableModules []string       `json:"available_modules"`
	Fields           []ConfigField  `json:"fields"`
}

type ConfigChange struct {
	Path      string `json:"path"`
	Change    string `json:"change"`
	Effect    string `json:"effect"`
	Apply     string `json:"apply,omitempty"`
	Sensitive bool   `json:"sensitive"`
	Editable  bool   `json:"editable"`
}

type ConfigValidationResult struct {
	BaseValidator string         `json:"base_validator,omitempty"`
	Config        ConfigDocument `json:"config"`
	Changes       []ConfigChange `json:"changes"`
}

type ConfigCommitIntent struct {
	OperationID        string
	CurrentValidator   string
	CandidateValidator string
	Changes            []ConfigChange
}

// ConfigCommitObserver runs while the workspace runtime lock is held, after
// candidate validation and CAS but before any transaction is published. A
// failure vetoes the write, which lets anasd fail closed when durable audit is
// unavailable without coupling the runner to HTTP or the audit package.
type ConfigCommitObserver interface {
	BeforeConfigCommit(context.Context, ConfigCommitIntent) error
}

type ConfigPutResult struct {
	PreviousValidator string         `json:"previous_validator,omitempty"`
	Validator         string         `json:"-"`
	Config            ConfigDocument `json:"config"`
	AvailableModules  []string       `json:"available_modules"`
	Fields            []ConfigField  `json:"fields"`
	Changes           []ConfigChange `json:"changes"`
}
