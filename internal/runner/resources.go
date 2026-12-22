package runner

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/computeimage"
	"github.com/anas-project/ANAS/internal/computeingress"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"gopkg.in/yaml.v3"
)

const resourceStateAPIVersion = "anas.resource-state/v1"

type resourceActual struct {
	// FileAccess is a verified Provider observation, never a runtime grant.
	FileAccess                  *fileaccess.Result            `yaml:"file_access,omitempty"`
	ApplicationID               string                        `yaml:"application_id,omitempty"`
	ApplicationCredentialSecret string                        `yaml:"application_credential_secret,omitempty"`
	IdentityDomain              string                        `yaml:"identity_domain,omitempty"`
	ComputeIngress              *computeingress.Authorization `yaml:"compute_ingress,omitempty"`
	ComputeImages               *computeimage.Snapshot        `yaml:"compute_images,omitempty"`
	Host                        string                        `yaml:"host,omitempty"`
	Port                        string                        `yaml:"port,omitempty"`
	Database                    string                        `yaml:"database,omitempty"`
	Username                    string                        `yaml:"username,omitempty"`
	PasswordSecret              string                        `yaml:"password_secret,omitempty"`
	Network                     string                        `yaml:"network,omitempty"`
	Endpoint                    string                        `yaml:"endpoint,omitempty"`
	Region                      string                        `yaml:"region,omitempty"`
	Bucket                      string                        `yaml:"bucket,omitempty"`
	AccessKeyID                 string                        `yaml:"access_key_id,omitempty"`
	SecretAccessKeySecret       string                        `yaml:"secret_access_key_secret,omitempty"`
	PathStyle                   bool                          `yaml:"path_style,omitempty"`

	// compute records the fence, never the key material inside it.
	Sandbox                      string `yaml:"sandbox,omitempty"`
	InstancePrefix               string `yaml:"instance_prefix,omitempty"`
	ServerCertificateFingerprint string `yaml:"server_certificate_fingerprint,omitempty"`
	ClientCertificateSecret      string `yaml:"client_certificate_secret,omitempty"`
	LeaseSecret                  string `yaml:"lease_secret,omitempty"`
	MaxInstances                 int    `yaml:"max_instances,omitempty"`
	CPU                          int    `yaml:"cpu,omitempty"`
	MemoryMiB                    int    `yaml:"memory_mib,omitempty"`
	DiskGiB                      int    `yaml:"disk_gib,omitempty"`
	VolumeCount                  int    `yaml:"volume_count,omitempty"`
	VolumeGiB                    int    `yaml:"volume_gib,omitempty"`
	// ComputeNetwork is the lease bridge the Provider reported from ensure.
	ComputeNetwork *computeNetworkState `yaml:"lease_network,omitempty"`
}

type resourceState struct {
	APIVersion      string         `yaml:"api_version"`
	Consumer        string         `yaml:"consumer"`
	ResourceID      string         `yaml:"resource_id"`
	Contract        string         `yaml:"contract"`
	ContractVersion string         `yaml:"contract_version"`
	Provider        string         `yaml:"provider"`
	Interface       string         `yaml:"interface"`
	SpecFingerprint string         `yaml:"spec_fingerprint"`
	Actual          resourceActual `yaml:"actual"`
	Status          string         `yaml:"status"`
	// Revocation records whether a removed compute lease's access grant was
	// withdrawn. Empty for every other resource and for leases still declared.
	Revocation     string `yaml:"revocation,omitempty"`
	DeletionPolicy string `yaml:"deletion_policy"`
	ProvisionedAt  string `yaml:"provisioned_at"`
	ReconciledAt   string `yaml:"last_reconciled_at"`
}

func (a *app) ensureResourcesFor(consumer, modulesRoot string) error {
	if mod, ok := a.reg[consumer]; ok && mod.UserInstance != nil && (mod.UserInstance.Guard != nil || mod.UserInstance.OIDC != nil) {
		if err := a.prepareInstanceController(mod); err != nil {
			return err
		}
	}
	if mod, ok := a.reg[consumer]; ok && mod.FileAccess != nil {
		if err := a.prepareFileAccessModule(mod, modulesRoot); err != nil {
			return err
		}
	}
	for _, request := range a.resourceRequests {
		if request.Consumer != consumer {
			continue
		}
		if request.Contract == fileaccess.Contract {
			if mod, ok := a.reg[consumer]; ok && mod.FileAccess != nil {
				continue
			}
			if _, err := a.inspectFileAccessResource(request, modulesRoot); err != nil {
				return err
			}
			// Even a prepared Provider directory does not prove the consuming
			// process credentials or mount. Never let observation start it.
			return fileAccessRuntimePending(request)
		}
		// Frozen deployments can bypass fresh configuration materialization.
		// Recheck the durable engine binding before any Provider write.
		if request.Contract == "relational_database" {
			if err := a.validateDatabaseEngineBinding(consumer, request.ID, request.Interface); err != nil {
				return err
			}
		}
		providerModule, ok := a.reg[request.Provider]
		if !ok {
			return fmt.Errorf("resource %s.%s provider module %s is unavailable", consumer, request.ID, request.Provider)
		}
		provider, ok := providerModule.providedContract(request.Contract, request.Interface)
		if !ok {
			return fmt.Errorf("module %s does not provide %s/%s", request.Provider, request.Contract, request.Interface)
		}
		operation, ok := provider.Operations["ensure"]
		if !ok || operation.Runtime != "compose_run" {
			return fmt.Errorf("provider %s %s/%s has no supported ensure operation", request.Provider, request.Contract, request.Interface)
		}
		providerDir := filepath.Join(modulesRoot, request.Provider)
		if a.useFrozenHooks && providerModule.SourceDir != "" {
			providerDir = providerModule.SourceDir
		}
		env := a.moduleEnv(providerDir)
		switch request.Contract {
		case "mail_access":
			if err := a.validateMailAccessBinding(request); err != nil {
				return err
			}
			if err := a.projectMailAccessProviderEnv(env, request); err != nil {
				return err
			}
		case "relational_database":
			if err := projectRelationalDatabaseProviderEnv(env, request); err != nil {
				return err
			}
		case "object_storage":
			env["ANAS_RESOURCE_BUCKET"], _ = request.Spec["bucket"].(string)
			env["ANAS_RESOURCE_ACCESS_KEY_ID"], _ = request.Spec["access_key_id"].(string)
			env["ANAS_RESOURCE_SECRET_ACCESS_KEY"] = request.Credential
		case "compute":
			if err := projectComputeProviderEnv(env, request); err != nil {
				return err
			}
			lan, addresses, err := a.hostLANAndAddresses()
			if err != nil {
				return fmt.Errorf("resource %s.%s: %w", consumer, request.ID, err)
			}
			env["ANAS_RESOURCE_LAN_SUBNETS"] = strings.Join(lan, ",")
			env["ANAS_RESOURCE_HOST_ADDRESSES"] = strings.Join(addresses, ",")
			if request.ComputeIngress != nil {
				if err := a.prepareComputeHTTPRequestDir(request); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("resource %s.%s contract %s has no runtime projection", consumer, request.ID, request.Contract)
		}
		runOptions := []string{}
		var cleanup func()
		if request.Contract == "compute" {
			mount, release, err := a.prepareComputeImageSupply(providerDir, request)
			if err != nil {
				return err
			}
			cleanup = release
			if mount != nil {
				runOptions = append(runOptions,
					"--volume", mount.hostDescriptor+":"+computeImageSupplyContainerDescriptor+":ro",
					"--volume", mount.hostRoot+":"+computeImageSupplyContainerRoot+":ro",
				)
			}
		}
		if cleanup != nil {
			defer cleanup()
		}
		args := resourceEnsureComposeArgs(operation.Service, operation.Command, runOptions...)
		var network *computeNetworkState
		if request.Contract == "compute" {
			// The compute Provider reports the lease bridge back on stdout;
			// Core records it in the resource state (INCUS-R-159).
			out, err := a.runComposeOutput(providerDir, request.Provider, providerModule.ComposeFile, env, args...)
			if err != nil {
				return fmt.Errorf("ensure resource %s.%s through %s: %w", consumer, request.ID, request.Provider, err)
			}
			if network, err = parseComputeEnsureResult(out); err != nil {
				return fmt.Errorf("ensure resource %s.%s through %s: %w", consumer, request.ID, request.Provider, err)
			}
		} else if err := a.runCompose(providerDir, request.Provider, providerModule.ComposeFile, env, args...); err != nil {
			return fmt.Errorf("ensure resource %s.%s through %s: %w", consumer, request.ID, request.Provider, err)
		}
		if err := a.saveResourceReady(request, env, network); err != nil {
			return err
		}
	}
	return nil
}

func resourceEnsureComposeArgs(service string, command []string, runOptions ...string) []string {
	// Resource providers are one-shot, non-interactive jobs. compose run tries
	// to allocate a TTY by default, but RunFile intentionally does not attach
	// stdin. Tell Compose that explicitly so apply also works from automation,
	// redirected shells, and SSH sessions without a controlling terminal.
	args := []string{"run", "--rm", "--no-deps", "--no-TTY"}
	args = append(args, runOptions...)
	args = append(args, service)
	return append(args, command...)
}

// projectComputeProviderEnv is the lease projection every compute Provider
// operation receives. ensure and revoke read the same fields, so a revocation
// names exactly the certificate and project the ensure registered.
func projectComputeProviderEnv(env map[string]string, request ResourceRequest) error {
	quota, allowlist, err := validateComputeRequest(request)
	if err != nil {
		return err
	}
	if request.ComputeImages == nil || len(request.ComputeImages.Images) == 0 {
		return fmt.Errorf("resource %s.%s has no frozen compute image target", request.Consumer, request.ID)
	}
	// Only the certificate half crosses into the provider. The private key
	// goes straight to the consumer and is never handed to the module that
	// registers the trust entry.
	certPEM, _, err := splitComputeCredential(request.Credential)
	if err != nil {
		return fmt.Errorf("resource %s.%s: %w", request.Consumer, request.ID, err)
	}
	env["ANAS_RESOURCE_CONSUMER"] = request.Consumer
	env["ANAS_RESOURCE_SANDBOX"], _ = request.Spec["sandbox"].(string)
	env["ANAS_RESOURCE_INSTANCE_PREFIX"], _ = request.Spec["instance_prefix"].(string)
	env["ANAS_RESOURCE_MAX_INSTANCES"] = strconv.Itoa(quota.MaxInstances)
	env["ANAS_RESOURCE_CPU"] = strconv.Itoa(quota.CPU)
	env["ANAS_RESOURCE_MEMORY_MIB"] = strconv.Itoa(quota.MemoryMiB)
	env["ANAS_RESOURCE_DISK_GIB"] = strconv.Itoa(quota.DiskGiB)
	env["ANAS_RESOURCE_VOLUME_COUNT"] = strconv.Itoa(quota.VolumeCount)
	env["ANAS_RESOURCE_VOLUME_GIB"] = strconv.Itoa(quota.VolumeGiB)
	env["ANAS_RESOURCE_IMAGE_ALLOWLIST"] = strings.Join(allowlist, ",")
	env["ANAS_RESOURCE_IMAGE_ARCHITECTURE"] = request.ComputeImages.Images[0].Target.Architecture
	env["ANAS_RESOURCE_CLIENT_CERT"] = base64.StdEncoding.EncodeToString([]byte(certPEM))
	env["ANAS_RESOURCE_IMAGE_SUPPLY_FILE"] = computeImageSupplyContainerDescriptor
	network, err := frozenComputeNetwork(request).Encode()
	if err != nil {
		return err
	}
	env["ANAS_RESOURCE_NETWORK"] = network
	return nil
}

func (a *app) saveResourceReady(request ResourceRequest, providerEnv map[string]string, network *computeNetworkState) error {
	deletionPolicy, _ := request.Spec["deletion_policy"].(string)
	spec, err := yaml.Marshal(request.Spec)
	if err != nil {
		return err
	}
	fingerprint := fmt.Sprintf("sha256:%x", sha256.Sum256(spec))
	path := filepath.Join(a.base, "state", "resources", request.Consumer+"."+request.ID+".yml")
	created := ""
	if body, err := os.ReadFile(path); err == nil {
		var previous resourceState
		if yaml.Unmarshal(body, &previous) == nil {
			created = previous.ProvisionedAt
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if created == "" {
		created = now
	}
	state := resourceState{
		APIVersion: resourceStateAPIVersion, Consumer: request.Consumer, ResourceID: request.ID,
		Contract: request.Contract, ContractVersion: request.ContractVersion,
		Provider: request.Provider, Interface: request.Interface,
		SpecFingerprint: fingerprint, Status: "ready", DeletionPolicy: deletionPolicy,
		ProvisionedAt: created, ReconciledAt: now,
	}
	switch request.Contract {
	case "mail_access":
		v, err := a.mailAccessValues(request)
		if err != nil {
			return err
		}
		state.Actual = resourceActual{Endpoint: v["BASE_URL"], IdentityDomain: v["IDENTITY_DOMAIN"], ApplicationID: v["APPLICATION_ID"], ApplicationCredentialSecret: request.SecretKey}
	case "relational_database":
		prefix := defaultEnvPrefix(request.Interface)
		state.Actual = resourceActual{
			Host: providerEnv[prefix+"_HOST"], Port: providerEnv[prefix+"_PORT"],
			Database: stringSpec(request.Spec, "name"), Username: stringSpec(request.Spec, "principal"),
			PasswordSecret: request.SecretKey, Network: providerEnv[prefix+"_NETWORK_NAME"],
		}
		if strings.TrimSpace(state.Actual.Host) == "" || strings.TrimSpace(state.Actual.Network) == "" {
			return fmt.Errorf("provider %s did not publish connection endpoint for %s.%s", request.Provider, request.Consumer, request.ID)
		}
	case "object_storage":
		prefix := "ANAS_OBJECT_STORAGE_" + defaultEnvPrefix(request.Interface) + "_"
		pathStyleValue := providerEnv[prefix+"PATH_STYLE"]
		if pathStyleValue != "true" && pathStyleValue != "false" {
			return fmt.Errorf("provider %s published invalid object storage path-style value for %s.%s", request.Provider, request.Consumer, request.ID)
		}
		state.Actual = resourceActual{
			Endpoint: providerEnv[prefix+"ENDPOINT"], Region: providerEnv[prefix+"REGION"],
			Bucket: stringSpec(request.Spec, "bucket"), AccessKeyID: stringSpec(request.Spec, "access_key_id"),
			SecretAccessKeySecret: request.SecretKey, PathStyle: pathStyleValue == "true",
		}
		if strings.TrimSpace(state.Actual.Endpoint) == "" || strings.TrimSpace(state.Actual.Region) == "" {
			return fmt.Errorf("provider %s did not publish object storage endpoint for %s.%s", request.Provider, request.Consumer, request.ID)
		}
	case "compute":
		prefix := defaultEnvPrefix(request.Provider)
		quota, _, err := validateComputeRequest(request)
		if err != nil {
			return err
		}
		fingerprint, err := computeServerFingerprint(providerEnv[prefix+"_SERVER_CERT_B64"])
		if err != nil {
			return fmt.Errorf("provider %s for %s.%s: %w", request.Provider, request.Consumer, request.ID, err)
		}
		state.Actual = resourceActual{
			Endpoint:       providerEnv[prefix+"_ENDPOINT"],
			ComputeImages:  request.ComputeImages.Clone(),
			ComputeIngress: request.ComputeIngress.Clone(),
			Sandbox:        stringSpec(request.Spec, "sandbox"), InstancePrefix: stringSpec(request.Spec, "instance_prefix"),
			ServerCertificateFingerprint: fingerprint, ClientCertificateSecret: request.SecretKey,
			LeaseSecret:  request.LeaseSecretKey,
			MaxInstances: quota.MaxInstances, CPU: quota.CPU, MemoryMiB: quota.MemoryMiB, DiskGiB: quota.DiskGiB,
			VolumeCount: quota.VolumeCount, VolumeGiB: quota.VolumeGiB,
			ComputeNetwork: network,
		}
		if strings.TrimSpace(state.Actual.Endpoint) == "" {
			return fmt.Errorf("provider %s did not publish compute endpoint for %s.%s", request.Provider, request.Consumer, request.ID)
		}
	default:
		return fmt.Errorf("resource %s.%s contract %s has no state projection", request.Consumer, request.ID, request.Contract)
	}
	return writeYAMLAtomic(path, state, 0600)
}

func stringSpec(spec map[string]any, key string) string {
	value, _ := spec[key].(string)
	return value
}

// retainRemovedResources records the lifecycle transition without deleting
// anything at the provider. Removing a consumer must never implicitly delete
// its persistent database, bucket, objects or lease project; a future explicit
// resource-delete command owns that destructive operation. revocations carries
// the access-grant outcome revokeRemovedComputeLeases already produced.
func retainRemovedResources(base string, current, target *deploymentManifest, revocations map[string]string) error {
	if current == nil {
		return nil
	}
	targetResources := map[string]bool{}
	if target != nil {
		for _, resource := range target.Resources {
			targetResources[resource.Consumer+"."+resource.ID] = true
		}
	}
	for _, resource := range current.Resources {
		identity := resource.Consumer + "." + resource.ID
		if targetResources[identity] {
			continue
		}
		path := filepath.Join(base, "state", "resources", identity+".yml")
		body, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read removed resource %s: %w", identity, err)
		}
		var state resourceState
		if err := yaml.Unmarshal(body, &state); err != nil {
			return fmt.Errorf("decode removed resource %s: %w", identity, err)
		}
		state.Status = "retained"
		state.Revocation = revocations[identity]
		state.ReconciledAt = time.Now().UTC().Format(time.RFC3339)
		if err := writeYAMLAtomic(path, state, 0600); err != nil {
			return fmt.Errorf("retain removed resource %s: %w", identity, err)
		}
	}
	return nil
}
