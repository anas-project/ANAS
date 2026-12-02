package runner

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"gopkg.in/yaml.v3"
)

func readFileAccessDeclaration(mod Module, dir string, managed *deployment.ManagedInstances) (*fileaccess.Declaration, error) {
	if mod.FileAccess == nil && mod.FileAccessFile == "" {
		return nil, nil
	}
	if mod.PrivateFiles != nil || mod.PrivateFilesFile != "" {
		return nil, fileaccess.ErrInvalid
	}
	decl := mod.FileAccess.Clone()
	if decl == nil {
		if _, err := normalizeInstancesFile(mod.RuntimeType, mod.FileAccessFile); err != nil {
			return nil, err
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			return nil, err
		}
		defer root.Close()
		info, err := root.Lstat(mod.FileAccessFile)
		if err != nil || !info.Mode().IsRegular() || info.Size() > fileaccess.MaxJSONBytes {
			return nil, fileaccess.ErrInvalid
		}
		body, err := root.ReadFile(mod.FileAccessFile)
		if err != nil {
			return nil, err
		}
		decl, err = fileaccess.ParseDeclaration(body)
		if err != nil {
			return nil, err
		}
	}
	if decl.Validate() != nil {
		return nil, fileaccess.ErrInvalid
	}
	if managed == nil {
		var err error
		managed, err = readManagedInstances(mod, dir)
		if err != nil {
			return nil, err
		}
	}
	if managed == nil || len(managed.Instances) != len(decl.Instances) || managed.ControllerService == decl.PreparationService {
		return nil, fileaccess.ErrInvalid
	}
	services, document, err := temporaryComposeServices(filepath.Join(dir, mod.ComposeFile))
	if err != nil {
		return nil, err
	}
	if temporaryMappingValue(document.Content[0], "include") != nil {
		return nil, fmt.Errorf("file access Compose cannot inherit external include files")
	}
	for _, instance := range decl.Instances {
		if managed.Instances[instance.ID] != instance.Service {
			return nil, fileaccess.ErrInvalid
		}
		service := services[instance.Service]
		if service == nil {
			return nil, fileaccess.ErrInvalid
		}
		entry := temporaryMappingValue(service, "entrypoint")
		if entry == nil || entry.Kind != yaml.SequenceNode || len(entry.Content) < 2 || entry.Content[0].Value != "/file-access-guard" {
			return nil, fmt.Errorf("file consumer must run the verified-mount entrypoint")
		}
		for _, key := range []string{"privileged", "pid", "userns_mode", "cap_add", "group_add", "volumes_from", "devices", "extends", "<<", "scale", "deploy"} {
			if temporaryMappingValue(service, key) != nil {
				return nil, fileaccess.ErrInvalid
			}
		}
		if node := temporaryMappingValue(service, "read_only"); node == nil || node.Value != "true" {
			return nil, fileaccess.ErrInvalid
		}
		if node := temporaryMappingValue(service, "restart"); node == nil || node.Value != "no" {
			return nil, fileaccess.ErrInvalid
		}
		health := temporaryMappingValue(service, "healthcheck")
		if health == nil || health.Kind != yaml.MappingNode || len(health.Content) != 2 || temporaryMappingValue(health, "disable") == nil || temporaryMappingValue(health, "disable").Value != "true" {
			return nil, fmt.Errorf("file consumer must disable pre-verification image healthchecks")
		}
		if !fileAccessSequence(service, "cap_drop", []string{"ALL"}) || !fileAccessSequence(service, "security_opt", []string{"no-new-privileges:true"}) {
			return nil, fileaccess.ErrInvalid
		}
	}
	helper := services[decl.PreparationService]
	if helper == nil || !fileAccessSequence(helper, "entrypoint", []string{"/file-access-prepare"}) || !fileAccessSequence(helper, "cap_drop", []string{"ALL"}) || !fileAccessSequence(helper, "cap_add", []string{"CHOWN", "DAC_OVERRIDE", "FOWNER"}) {
		return nil, fileaccess.ErrInvalid
	}
	if !fileAccessSequence(helper, "security_opt", []string{"no-new-privileges:true"}) || !fileAccessSequence(helper, "command", []string{}) {
		return nil, fileaccess.ErrInvalid
	}
	for key, want := range map[string]string{"user": "0:0", "network_mode": "none", "restart": "no", "read_only": "true"} {
		if node := temporaryMappingValue(helper, key); node == nil || node.Value != want {
			return nil, fileaccess.ErrInvalid
		}
	}
	for _, key := range []string{"volumes", "devices", "privileged", "pid", "ipc", "userns_mode", "ports", "env_file", "extends", "<<", "scale", "deploy"} {
		if temporaryMappingValue(helper, key) != nil {
			return nil, fileaccess.ErrInvalid
		}
	}
	return decl, nil
}

func fileAccessSequence(node *yaml.Node, key string, want []string) bool {
	value := temporaryMappingValue(node, key)
	if value == nil || value.Kind != yaml.SequenceNode || len(value.Content) != len(want) {
		return false
	}
	for index, item := range value.Content {
		if item.Kind != yaml.ScalarNode || item.Value != want[index] {
			return false
		}
	}
	return true
}

func (a *app) fileAccessDeclaredRequests(mod Module, deploymentID string) ([]ResourceRequest, error) {
	if mod.FileAccess.Validate() != nil {
		return nil, fileaccess.ErrInvalid
	}
	bound := a.resolvedBindings[mod.Name]
	provider, iface := bound[fileaccess.Contract], bound[fileaccess.Contract+".interface"]
	if provider == "" || iface != fileaccess.Interface {
		return nil, fmt.Errorf("module %s has no file_access Provider binding", mod.Name)
	}
	result := []ResourceRequest{}
	for _, instance := range mod.FileAccess.Instances {
		for _, intent := range instance.Resources {
			body, _ := json.Marshal(intent.Spec)
			var spec map[string]any
			if json.Unmarshal(body, &spec) != nil {
				return nil, fileaccess.ErrInvalid
			}
			request := ResourceRequest{Consumer: mod.Name, ID: intent.ID, Provider: provider, Contract: fileaccess.Contract, ContractVersion: fileaccess.Version, Interface: iface, Spec: spec}
			if _, err := fileAccessRequest(request, deploymentID); err != nil {
				return nil, err
			}
			found := false
			for _, existing := range a.resourceRequests {
				if existing.Consumer == mod.Name && existing.ID == intent.ID {
					if !reflect.DeepEqual(existing, request) {
						return nil, fmt.Errorf("duplicate or conflicting file Resource")
					}
					found = true
				}
			}
			if !found {
				result = append(result, request)
			}
		}
	}
	return result, nil
}
