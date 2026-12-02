package fileaccess

import (
	"encoding/json"
	"fmt"
	"strings"
)

const DeclarationSchema = "anas.file-access-declaration/v1"

// Declaration is a Module's frozen intent. It contains no numeric identity,
// host source or preparation command. Core selects the Provider and invokes
// it at activation, after that Provider's own startup/ready barrier.
type Declaration struct {
	Schema             string            `json:"schema" yaml:"schema"`
	PreparationService string            `json:"preparation_service" yaml:"preparation_service"`
	Instances          []InstanceRequest `json:"instances" yaml:"instances"`
}

type InstanceRequest struct {
	ID         string           `json:"id" yaml:"id"`
	Service    string           `json:"service" yaml:"service"`
	IPCTargets []string         `json:"ipc_targets" yaml:"ipc_targets"`
	Resources  []ResourceIntent `json:"resources" yaml:"resources"`
}

type ResourceIntent struct {
	ID   string `json:"id" yaml:"id"`
	Spec Spec   `json:"spec" yaml:"spec"`
}

func ParseDeclaration(body []byte) (*Declaration, error) {
	var result Declaration
	if err := decode(body, &result); err != nil {
		return nil, err
	}
	return &result, result.Validate()
}

func (d *Declaration) Validate() error {
	if d == nil || d.Schema != DeclarationSchema || !servicePattern.MatchString(d.PreparationService) || d.Instances == nil || len(d.Instances) > 512 {
		return fmt.Errorf("%w: file intent declaration", ErrInvalid)
	}
	instances, services, resources := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, instance := range d.Instances {
		if !servicePattern.MatchString(instance.ID) || !servicePattern.MatchString(instance.Service) || instance.Service == d.PreparationService || instances[instance.ID] || services[instance.Service] || len(instance.Resources) == 0 || len(instance.Resources) > 16 {
			return fmt.Errorf("%w: registered file instance", ErrInvalid)
		}
		instances[instance.ID], services[instance.Service] = true, true
		if len(instance.IPCTargets) == 0 || len(instance.IPCTargets) > 4 {
			return fmt.Errorf("%w: application IPC targets", ErrInvalid)
		}
		ipc := map[string]bool{}
		for _, target := range instance.IPCTargets {
			if !validPath(target) || !strings.HasPrefix(target, "/run/") || target == "/run/anas/file-access" || strings.HasPrefix(target, "/run/anas/file-access/") || strings.HasPrefix("/run/anas/file-access", target+"/") || ipc[target] {
				return fmt.Errorf("%w: unsafe application IPC target", ErrInvalid)
			}
			ipc[target] = true
		}
		actor := instance.Resources[0].Spec.Actor
		for _, resource := range instance.Resources {
			if !identifierPattern.MatchString(resource.ID) || resources[resource.ID] || resource.Spec.Validate() != nil || resource.Spec.Service != instance.Service || resource.Spec.Actor != actor {
				return fmt.Errorf("%w: registered file resource", ErrInvalid)
			}
			resources[resource.ID] = true
			for _, reserved := range append([]string{"/state", "/run/anas/file-access", "/proc", "/sys", "/dev"}, instance.IPCTargets...) {
				target := resource.Spec.Target
				if target == reserved || strings.HasPrefix(target, reserved+"/") || strings.HasPrefix(reserved, target+"/") {
					return fmt.Errorf("%w: user files overlap application-private mounts", ErrInvalid)
				}
			}
		}
	}
	return nil
}

func (d *Declaration) Clone() *Declaration {
	if d == nil {
		return nil
	}
	result := *d
	result.Instances = make([]InstanceRequest, len(d.Instances))
	for index, instance := range d.Instances {
		result.Instances[index] = instance
		result.Instances[index].IPCTargets = append([]string(nil), instance.IPCTargets...)
		result.Instances[index].Resources = append([]ResourceIntent(nil), instance.Resources...)
	}
	return &result
}

func (d *Declaration) Marshal() ([]byte, error) {
	if err := d.Validate(); err != nil {
		return nil, err
	}
	body, err := json.Marshal(d)
	if err != nil || len(body) > MaxJSONBytes {
		return nil, ErrInvalid
	}
	return body, nil
}
