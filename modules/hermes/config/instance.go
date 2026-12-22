package config

import (
	"github.com/anas-project/ANAS/internal/deployment"
)

// InstanceTemplate uses the same registration as the gateway. Only the IAM
// binding can supply the issuer. The workspace supplies finite resource limits.
func InstanceTemplate(env map[string]string, image string, memoryBytes, cpuMillis int64, maxUsers, revokeSeconds int) (*deployment.UserInstanceTemplate, error) {
	registration, err := Registration(env)
	if err != nil {
		return nil, err
	}
	const binding = "ANAS_IAM_BINDING__HERMES__"
	if env[binding+"INTERFACE"] != "oidc" || env[binding+"OIDC_CAEP_EVENTS"] != "session-revoked" {
		return nil, errRegistration
	}
	u := &deployment.UserInstanceTemplate{
		Controller: "gateway", Service: "dashboard", Image: image, StateTarget: "/opt/data", Port: 9119, HealthPath: "/api/health", Auth: "oidc",
		DefaultPolicy: "always", Policies: []string{"always", "idle"}, MemoryBytes: memoryBytes, CPUMillis: cpuMillis, MaxUsers: maxUsers, RevokeSeconds: revokeSeconds,
		OIDC: &deployment.InstanceOIDC{Issuer: env[binding+"OIDC_ISSUER_URL"], PublicURL: registration["HERMES_URL"], ClientID: registration["ANAS_IAM_CLIENT__HERMES__CLIENT_ID"]},
	}
	if err = u.Validate(); err != nil {
		return nil, err
	}
	return u, nil
}
