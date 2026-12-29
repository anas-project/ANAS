package application

import (
	"context"

	"github.com/anas-project/ANAS/internal/appcatalog"
)

// ModuleManagementService is the transport-neutral boundary shared by the
// CLI, the console HTTP adapter, and durable job execution. Requests name
// Modules and source profiles only; filesystem paths remain adapter-private.
type ModuleManagementService interface {
	ListModules(context.Context) (ModuleListResult, error)
	CatalogModules(context.Context, ModuleCatalogRequest) (ModuleCatalogResult, error)
	SyncModules(context.Context, ModuleSyncRequest) (ModuleSyncResult, error)
	UpdateModules(context.Context, ModuleUpdateRequest) (ModuleUpdateResult, error)
	SetModuleEnabled(context.Context, ModuleEnabledRequest, ConfigCommitObserver) (ModuleEnabledResult, error)
	// ModuleIcon returns the Module's packaged icon, or a not_found error
	// when the package has none.
	ModuleIcon(context.Context, string) (ModuleIcon, error)
}

// ModuleIcon is a Module package's icon file.
type ModuleIcon struct {
	MediaType string
	Body      []byte
}

type ModuleManagementServiceFactory func(workspacePath string, events EventSink) ModuleManagementService

type ModuleManagementSurface struct {
	ID             string `json:"id"`
	URI            string `json:"uri"`
	Authentication string `json:"authentication"`
}

type ModuleState struct {
	Name               string                    `json:"name"`
	ConfigurationState string                    `json:"configuration_state"`
	InstalledRelease   *string                   `json:"installed_release"`
	DesiredRelease     *string                   `json:"desired_release"`
	DeployedRelease    *string                   `json:"deployed_release"`
	Runtime            string                    `json:"runtime"`
	Health             string                    `json:"health"`
	Containers         int                       `json:"containers"`
	ContainerEvents    []ContainerEvent          `json:"container_events,omitempty"`
	Dependencies       []string                  `json:"dependencies"`
	EntryPoints        []ModuleManagementSurface `json:"entry_points"`
	// Applications are the Module's application-catalog entries. Only the
	// text resolved for the console language is serialized (CONSOLEUX-R-051).
	Applications []ModuleApplication `json:"applications"`
	// Title and Description come from module.yml; the selection page shows
	// them when the Module publishes no application entry.
	Title       string `json:"title"`
	Description string `json:"description"`
	// Titles and Summaries hold every language from presentation.yml; the
	// request language replaces Title and Description (CONSOLEUX-R-060).
	Titles    appcatalog.Text `json:"-"`
	Summaries appcatalog.Text `json:"-"`
	Category  string          `json:"category"`
	// Requires lists the Modules this one cannot run without (declared
	// requires plus the default provider of a requires-one choice), so a
	// selection can add them. RequiredCapabilities and Provides name
	// capabilities such as iam that a deployment-level choice satisfies.
	Requires             []string `json:"requires"`
	RequiredCapabilities []string `json:"required_capabilities"`
	Provides             []string `json:"provides"`
	HasIcon              bool     `json:"has_icon"`
	// HostPrerequisite names the host preparation still missing before this
	// Module can be deployed ("incus"), or is empty.
	HostPrerequisite string `json:"host_prerequisite,omitempty"`
	// Lifecycle is the package's release quality: release, or developing
	// and similar for Modules not ready for production.
	Lifecycle string `json:"lifecycle"`
	// Contracts are interchangeable dependencies such as relational_database,
	// met by any Module providing one of the interfaces; ProvidesContracts
	// lists what this Module offers. The selection page picks the default
	// provider unless another selected Module already offers one.
	Contracts         []ModuleContract         `json:"contracts"`
	ProvidesContracts []ModuleContractProvider `json:"provides_contracts"`
}

type ModuleContract struct {
	Name       string   `json:"name"`
	Interfaces []string `json:"interfaces"`
	Default    string   `json:"default"`
	// Optional is true when a parameter of the Module switches the contract
	// on (enabled_by), so it is not needed by default.
	Optional bool `json:"optional"`
}

type ModuleContractProvider struct {
	Name      string `json:"name"`
	Interface string `json:"interface"`
}

type ModuleApplication struct {
	Name         string          `json:"name"`
	DisplayName  string          `json:"display_name"`
	Summary      string          `json:"summary"`
	DisplayNames appcatalog.Text `json:"-"`
	Summaries    appcatalog.Text `json:"-"`
}

// LocalizeModuleApplications resolves catalog text with the catalog's own
// fallback order (APPCAT-R-041), so the console keeps no text of its own.
func LocalizeModuleApplications(modules []ModuleState, language string) {
	for i := range modules {
		if title := modules[i].Titles.Resolve(language); title != "" {
			modules[i].Title = title
		}
		if summary := modules[i].Summaries.Resolve(language); summary != "" {
			modules[i].Description = summary
		}
		if modules[i].Applications == nil {
			modules[i].Applications = []ModuleApplication{}
		}
		for j := range modules[i].Applications {
			app := &modules[i].Applications[j]
			app.DisplayName = app.DisplayNames.Resolve(language)
			app.Summary = app.Summaries.Resolve(language)
		}
	}
}

type ModuleListResult struct {
	Workspace        string        `json:"workspace"`
	ConfigValidator  string        `json:"-"`
	ActiveDeployment *string       `json:"active_deployment"`
	Modules          []ModuleState `json:"modules"`
	// Capabilities are the runner's provider-selection rules.
	Capabilities []ModuleCapabilityRule `json:"capabilities"`
}

// ModuleCapabilityRule says how a capability's provider is chosen.
type ModuleCapabilityRule struct {
	Name string `json:"name"`
	// Selection is "explicit" (named in config) or "auto" (resolved).
	Selection string `json:"selection"`
	// Exclusive: a deployment has exactly one provider.
	Exclusive bool `json:"exclusive"`
	// ConfigPath is where an explicit provider is written.
	ConfigPath []string `json:"config_path"`
	// Providers lists the Modules that can serve a deployment-level capability
	// no Module consumes (dynamic DNS); empty when providers declare it.
	Providers []string `json:"providers"`
	// AutoValue is written at ConfigPath when one of Providers is selected
	// and the value is unset, letting the runner pick among them.
	AutoValue string `json:"auto_value,omitempty"`
}

type ModuleCatalogRequest struct {
	Source   string `json:"-"`
	CacheDir string `json:"-"`
}

type ModuleCatalogEntry struct {
	Module     string   `json:"module"`
	Release    string   `json:"release"`
	Repository string   `json:"repository"`
	Platforms  []string `json:"platforms"`
}

type ModuleCatalogResult struct {
	Source           string               `json:"source"`
	CatalogReference string               `json:"catalog_reference"`
	CatalogDigest    string               `json:"catalog_digest"`
	SourceCommit     string               `json:"source_commit"`
	Modules          []ModuleCatalogEntry `json:"modules"`
}

type ModuleInstallation struct {
	Name          string `json:"name"`
	Release       string `json:"release"`
	OCIDigest     string `json:"oci_digest"`
	ContentDigest string `json:"content_digest"`
}

type ModuleSyncRequest struct {
	Source   string `json:"-"`
	CacheDir string `json:"-"`
}

type ModuleSyncResult struct {
	Workspace  string               `json:"workspace"`
	Source     string               `json:"source"`
	ViewDigest string               `json:"view_digest"`
	Modules    []ModuleInstallation `json:"modules"`
	ModuleRoot string               `json:"-"`
}

type ModuleUpdateRequest struct {
	Modules  []string `json:"modules"`
	Source   string   `json:"-"`
	CacheDir string   `json:"-"`
}

type ModuleUpdateResult struct {
	Workspace  string               `json:"workspace"`
	Source     string               `json:"source"`
	ViewDigest string               `json:"view_digest"`
	Modules    []ModuleInstallation `json:"modules"`
	LockPath   string               `json:"-"`
	ModuleRoot string               `json:"-"`
}

type ModuleEnabledRequest struct {
	Module                  string `json:"module"`
	Enabled                 bool   `json:"enabled"`
	ExpectedConfigValidator string `json:"expected_config_validator"`
	OperationID             string `json:"operation_id"`
}

type ModuleEnabledResult struct {
	Workspace         string         `json:"workspace"`
	Module            string         `json:"module"`
	Enabled           bool           `json:"enabled"`
	PreviousValidator string         `json:"previous_validator"`
	ConfigValidator   string         `json:"config_validator"`
	Changes           []ConfigChange `json:"changes"`
}
