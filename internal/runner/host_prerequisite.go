package runner

import (
	"errors"
	"fmt"
	"os"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/incusprovision"
)

const (
	incusModule             = "incus"
	hostPrerequisiteIncus   = "incus"
	hostNotPreparedCode     = "module_host_not_prepared"
	incusEndpointConfigPath = incusModule + ".endpoint"
)

// incusHostBundlePath is a variable so tests can prepare a host.
var incusHostBundlePath = incusprovision.DefaultBundlePath

// moduleHostPrerequisite returns the host preparation a Module still needs, or
// "". The Incus Module takes its connection from the bundle the host actions
// write (incus.enroll) unless the configuration names a daemon itself. Only a
// bundle known to be absent counts: one this process cannot inspect is left to
// the Module's hook, which validates its content.
func moduleHostPrerequisite(module string, endpointSet bool) string {
	if module != incusModule || endpointSet {
		return ""
	}
	if _, err := os.Lstat(incusHostBundlePath); errors.Is(err, os.ErrNotExist) {
		return hostPrerequisiteIncus
	}
	return ""
}

func incusEndpointSet(fields []application.ConfigField) bool {
	for _, field := range fields {
		if field.Path == incusEndpointConfigPath {
			return field.SensitiveState == "set"
		}
	}
	return false
}

func hostNotPreparedMessage(module string) string {
	return fmt.Sprintf("%s needs a prepared host: install, configure and enroll Incus with the host actions first, or set the connection to another Incus daemon", module)
}
