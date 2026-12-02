package deployment

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path"
	"strings"

	"github.com/anas-project/ANAS/internal/actionabi"
)

const RuntimeLimitsSchema = "anas.runtime-limits/v1"

var ErrRuntimeLimits = errors.New("runtime limits unavailable or invalid")

// Speed limits are not host limits: the engine applies personal limits and
// the module applies the global one. The host keeps only network isolation,
// the free-space floor and the personal directory quota.
type InstanceLimits struct {
	Service    string `json:"service" yaml:"service"`
	FileTarget string `json:"file_target" yaml:"file_target"`
	QuotaBytes int64  `json:"quota_bytes" yaml:"quota_bytes"`
}
type RuntimeLimits struct {
	Schema       string                    `json:"schema" yaml:"schema"`
	MinFreeBytes int64                     `json:"min_free_bytes" yaml:"min_free_bytes"`
	Instances    map[string]InstanceLimits `json:"instances" yaml:"instances"`
}

func (d *RuntimeLimits) Validate() error {
	if d == nil || d.Schema != RuntimeLimitsSchema || d.MinFreeBytes < 1 || d.Instances == nil {
		return ErrRuntimeLimits
	}
	services := map[string]bool{}
	for id, v := range d.Instances {
		if !ValidManagedInstanceID(id) || !managedServiceName.MatchString(v.Service) || services[v.Service] || !path.IsAbs(v.FileTarget) || v.FileTarget == "/" || path.Clean(v.FileTarget) != v.FileTarget || strings.ContainsAny(v.FileTarget, "\\\x00\r\n$") || v.QuotaBytes < 0 {
			return ErrRuntimeLimits
		}
		services[v.Service] = true
	}
	return nil
}
func ParseRuntimeLimits(raw []byte) (*RuntimeLimits, error) {
	var d RuntimeLimits
	if actionabi.DecodeTypedObject(raw, &d) != nil || d.Validate() != nil {
		return nil, ErrRuntimeLimits
	}
	return &d, nil
}
func (d *RuntimeLimits) Clone() *RuntimeLimits {
	if d == nil {
		return nil
	}
	out := *d
	out.Instances = map[string]InstanceLimits{}
	for k, v := range d.Instances {
		out.Instances[k] = v
	}
	return &out
}
func (d *RuntimeLimits) Digest() (string, error) {
	if d.Validate() != nil {
		return "", ErrRuntimeLimits
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return "", ErrRuntimeLimits
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// InstanceDigest binds the fence to everything that can affect this engine
// and nothing about other users, so adding or changing another user never
// invalidates a running engine. Administrative requests use the full Digest.
func (d *RuntimeLimits) InstanceDigest(id string) (string, error) {
	if d.Validate() != nil {
		return "", ErrRuntimeLimits
	}
	value, ok := d.Instances[id]
	if !ok {
		return "", ErrRuntimeLimits
	}
	raw, err := json.Marshal(struct {
		Schema, Instance string
		Free             int64
		Limits           InstanceLimits
	}{"anas.instance-limits/v2", id, d.MinFreeBytes, value})
	if err != nil {
		return "", ErrRuntimeLimits
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}
