package main

import (
	"errors"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
)

func validateServiceAPI(env map[string]string) error {
	origin, workspace, directory := env["USER_PORTAL_SERVICE_API_URL"], env["USER_PORTAL_SERVICE_API_WORKSPACE"], env["USER_PORTAL_SERVICE_API_CREDENTIALS_DIR"]
	if origin == "" && workspace == "" && directory == "" {
		return nil
	}
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" && u.Path != "/" || !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`).MatchString(workspace) {
		return errors.New("service API requires an HTTPS origin and explicit workspace")
	}
	if !filepath.IsAbs(directory) || filepath.Clean(directory) != directory || strings.ContainsAny(directory, ":\r\n$") {
		return errors.New("service API requires an absolute dedicated credentials directory")
	}
	for _, broad := range []string{"/", "/run", "/var", "/var/lib", "/etc", "/tmp", "/home", "/root"} {
		if directory == broad {
			return errors.New("service API must mount only the client's dedicated credentials directory")
		}
	}
	return nil
}

// Keep the disabled mount outside the portal data root. The container
// initializes that root and rejects directories owned by the render user.
func prepareDisabledServiceAPIDirectory(env, files map[string]string) {
	if env["USER_PORTAL_SERVICE_API_URL"] == "" {
		files["disabled-client/disabled"] = ""
	}
}
