package deployment

import (
	"errors"
	"regexp"

	"github.com/anas-project/ANAS/internal/actionabi"
)

const ManagedInstancesSchema = "anas.managed-instances/v1"

func SupportedManifestVersion(version string) bool {
	return version == ManifestAPIVersion || version == ManagedInstancesManifestAPIVersion || version == PrivateFilesManifestAPIVersion || version == RuntimeLimitsManifestAPIVersion || version == FileAccessManifestAPIVersion || version == SelectiveManagedManifestAPIVersion || version == UserInstanceManifestAPIVersion
}

var ErrManagedInstances = errors.New("invalid managed Compose instance declaration")
var managedInstanceID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
var managedServiceName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

// ManagedInstances is frozen by administrator apply from a rendered Module
// file. It identifies existing services, never executable commands or paths.
type ManagedInstances struct {
	Schema            string            `json:"schema" yaml:"schema"`
	ControllerService string            `json:"controller_service" yaml:"controller_service"`
	Instances         map[string]string `json:"instances" yaml:"instances"`
	// ConfigurationDigests commits the trusted Hook's effective per-instance
	// application policy, including values not visible in Compose or tc.
	// An absent map opts out of selective retention; it is never inferred.
	ConfigurationDigests map[string]string `json:"configuration_digests,omitempty" yaml:"configuration_digests,omitempty"`
}

func ParseManagedInstances(body []byte) (*ManagedInstances, error) {
	var d ManagedInstances
	if actionabi.DecodeTypedObject(body, &d) != nil || d.Validate() != nil {
		return nil, ErrManagedInstances
	}
	return &d, nil
}

func ValidManagedInstanceID(value string) bool { return managedInstanceID.MatchString(value) }

func (d *ManagedInstances) Validate() error {
	if d == nil || d.Schema != ManagedInstancesSchema || !managedServiceName.MatchString(d.ControllerService) || d.Instances == nil {
		return ErrManagedInstances
	}
	seen := map[string]bool{d.ControllerService: true}
	for id, service := range d.Instances {
		if !ValidManagedInstanceID(id) || !managedServiceName.MatchString(service) || seen[service] {
			return ErrManagedInstances
		}
		seen[service] = true
	}
	if d.ConfigurationDigests != nil {
		if len(d.ConfigurationDigests) != len(d.Instances) {
			return ErrManagedInstances
		}
		for id, digest := range d.ConfigurationDigests {
			if d.Instances[id] == "" || !managedDigest.MatchString(digest) {
				return ErrManagedInstances
			}
		}
	}
	return nil
}

func (d *ManagedInstances) Clone() *ManagedInstances {
	if d == nil {
		return nil
	}
	out := *d
	out.Instances = make(map[string]string, len(d.Instances))
	for id, service := range d.Instances {
		out.Instances[id] = service
	}
	if d.ConfigurationDigests != nil {
		out.ConfigurationDigests = make(map[string]string, len(d.ConfigurationDigests))
		for id, value := range d.ConfigurationDigests {
			out.ConfigurationDigests[id] = value
		}
	}
	return &out
}

var managedDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)
var dynamicOriginID = regexp.MustCompile(`^u-[0-9a-f]{32}$`)
var originDeploymentID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

// InstanceOrigin is written only by Core into its sealed manifest, never
// accepted from a Module's instance declaration. Artifact identifies Docker's
// original Compose owner; Deployment identifies the unchanged root receipt.
type InstanceOrigin struct {
	Deployment string `json:"deployment" yaml:"deployment"`
	Artifact   string `json:"artifact" yaml:"artifact"`
}

func (m Module) InstanceOrigin(deploymentID, instance string) InstanceOrigin {
	if origin, ok := m.InstanceOrigins[instance]; ok {
		return origin
	}
	artifact := m.ArtifactDeployment
	if artifact == "" {
		artifact = deploymentID
	}
	return InstanceOrigin{Deployment: deploymentID, Artifact: artifact}
}

func CloneInstanceOrigins(in map[string]InstanceOrigin) map[string]InstanceOrigin {
	if in == nil {
		return nil
	}
	out := make(map[string]InstanceOrigin, len(in))
	for id, value := range in {
		out[id] = value
	}
	return out
}

func ValidateInstanceOrigins(manifest *Manifest) error {
	if manifest == nil {
		return ErrManagedInstances
	}
	for _, m := range manifest.Modules {
		if m.UserInstance != nil && (manifest.APIVersion != UserInstanceManifestAPIVersion || m.RuntimeType != "compose" || m.UserInstance.Validate() != nil || m.ManagedInstances != nil || m.PrivateFiles != nil || m.RuntimeLimits != nil || m.FileAccess != nil) {
			return ErrUserInstance
		}
		if len(m.InstanceOrigins) == 0 {
			continue
		}
		if u := m.UserInstance; u != nil {
			if u.Guard == nil || len(m.InstanceOrigins) > u.MaxUsers {
				return ErrUserInstance
			}
			for id, origin := range m.InstanceOrigins {
				if !dynamicOriginID.MatchString(id) || !originDeploymentID.MatchString(origin.Deployment) || !originDeploymentID.MatchString(origin.Artifact) || origin.Deployment == manifest.ID {
					return ErrUserInstance
				}
			}
			continue
		}
		if (manifest.APIVersion != SelectiveManagedManifestAPIVersion && manifest.APIVersion != UserInstanceManifestAPIVersion) || m.ManagedInstances.Validate() != nil || m.ManagedInstances.ConfigurationDigests == nil || m.FileAccess == nil || m.RuntimeLimits.Validate() != nil {
			return ErrManagedInstances
		}
		for id, origin := range m.InstanceOrigins {
			if m.ManagedInstances.Instances[id] == "" || !originDeploymentID.MatchString(origin.Deployment) || !originDeploymentID.MatchString(origin.Artifact) || origin.Deployment == manifest.ID {
				return ErrManagedInstances
			}
		}
	}
	return nil
}
