package runner

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/deployment"
)

func dashboardTestTemplate() *deployment.UserInstanceTemplate {
	u := &deployment.UserInstanceTemplate{Controller: "gateway", Service: "dashboard", Image: "example:1", StateTarget: "/data", Port: 9119, HealthPath: "/health", Auth: "oidc", DefaultPolicy: "always", Policies: []string{"always"}, MemoryBytes: 128 << 20, CPUMillis: 250, MaxUsers: 2, RevokeSeconds: 60}
	u.OIDC = &deployment.InstanceOIDC{Issuer: "https://iam.example.test/", PublicURL: "https://agent.example.test", ClientID: "anas-hermes"}
	return u
}

func TestUserInstanceDashboardBridges(t *testing.T) {
	id, owner := "u-11111111111111111111111111111111", "11111111-1111-4111-8111-111111111111"
	u := dashboardTestTemplate()
	clone := u.Clone()
	clone.OIDC.PublicURL = "http://bad.test"
	if clone.Validate() == nil || u.Validate() != nil {
		t.Fatal("mutable or invalid OIDC binding")
	}
	s := workspaceManagedInstances{workspace: t.TempDir()}
	env := map[string]string{"ANAS_TLS_CERTS_DIR": "/certs", "ANAS_TLS_TRUST_BUNDLE_NAME": "trust.pem", "LOCAL_DNS_SERVER": "192.0.2.1"}
	body, err := s.dashboardCompose("hermes", owner, id, u, env)
	env["ANAS_TLS_TRUST_BUNDLE_NAME"] = "../other"
	if _, e := s.dashboardCompose("hermes", owner, id, u, env); e == nil {
		t.Fatal("accepted untrusted CA path")
	}
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Services map[string]struct {
			Environment map[string]string
			Networks    map[string]any
			Ports       []any
			DNS         []string
			Volumes     []struct {
				Source, Target string
				ReadOnly       bool `json:"read_only"`
			}
		}
		Networks map[string]struct{ Internal bool }
	}
	if json.Unmarshal(body, &spec) != nil || len(spec.Services) != 1 || !spec.Networks["private"].Internal || spec.Networks["egress"].Internal {
		t.Fatal(string(body))
	}
	app := spec.Services[dashboardService(u, id)]
	if len(app.DNS) != 1 || app.DNS[0] != "192.0.2.1" || len(app.Volumes) != 2 || !app.Volumes[1].ReadOnly || app.Volumes[1].Source != "/certs/trust.pem" || app.Volumes[1].Target != app.Environment["SSL_CERT_FILE"] {
		t.Fatal("dashboard trust")
	}
	if egress, ok := app.Networks["egress"].(map[string]any); !ok || len(egress) != 0 || app.Networks["private"] == nil {
		t.Fatal("expected one unqualified egress and an internal network")
	}
	if len(app.Ports) != 0 || len(app.Networks) != 2 || app.Environment["ANAS_INSTANCE_OWNER"] != owner || app.Environment["ANAS_INSTANCE_BIND_NAME"] != id+"-private" {
		t.Fatal(app)
	}
	b, _ := dashboardBridges(id)
	engine, gateway := strings.Repeat("a", 64), strings.Repeat("b", 64)
	type member = struct{ IPv4Address string }
	valid := func() []instanceNetwork {
		rows := []instanceNetwork{{Name: b.Private, Internal: true, ID: strings.Repeat("d", 64), Options: map[string]string{"com.docker.network.bridge.gateway_mode_ipv4": "isolated"}, Containers: map[string]member{engine: {"172.25.0.2/16"}, gateway: {"172.25.0.3/16"}}}, {Name: b.Egress, ID: strings.Repeat("c", 64), Containers: map[string]member{engine: {"172.26.0.2/16"}}}}
		for i := range rows {
			rows[i].Driver = "bridge"
			rows[i].Scope = "local"
			rows[i].Labels = map[string]string{"anas.instance": id}
		}
		return rows
	}
	if endpoint, e := b.endpoint(valid(), engine, gateway, 9119, false); e != nil || endpoint != "172.25.0.2:9119" {
		t.Fatal(endpoint, e)
	}
	cold := valid()
	delete(cold[0].Containers, engine)
	delete(cold[1].Containers, engine)
	if !b.safeToStart(cold, gateway) {
		t.Fatal("verified gateway denied")
	}
	cold[0].Containers["other"] = member{"172.25.0.9/16"}
	if b.safeToStart(cold, gateway) {
		t.Fatal("unrelated member accepted before start")
	}
	delete(cold[0].Containers, "other")
	cold[1].Containers[gateway] = member{"172.26.0.9/16"}
	if b.safeToStart(cold, gateway) {
		t.Fatal("gateway accepted on egress")
	}
	rows := valid()
	delete(rows[0].Containers, gateway)
	if endpoint, e := b.endpoint(rows, engine, gateway, 9119, true); e != nil || endpoint != "" {
		t.Fatal("detached gateway must not receive a route")
	}
	if _, e := b.endpoint(rows, engine, gateway, 9119, false); e == nil {
		t.Fatal("missing gateway")
	}
	for _, bad := range []func([]instanceNetwork){
		func(n []instanceNetwork) { n[0].Containers["other"] = member{"172.25.0.4/16"} },
		func(n []instanceNetwork) { n[1].Containers[gateway] = member{"172.26.0.5/16"} },
		func(n []instanceNetwork) { n[1].Labels["anas.instance"] = "another" },
		func(n []instanceNetwork) { n[0].Internal = false },
		func(n []instanceNetwork) { n[0].Options = nil },
		func(n []instanceNetwork) { n[1].Containers[engine] = member{"172.25.0.2/16"} },
	} {
		v := valid()
		bad(v)
		if _, e := b.endpoint(v, engine, gateway, 9119, false); e == nil {
			t.Fatal("unsafe network accepted")
		}
	}
}
