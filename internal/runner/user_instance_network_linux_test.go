package runner

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/hermes/config"
)

// A local HTTP fixture tests the real Compose topology independently of IAM.
func TestDashboardNativeIsolation(t *testing.T) {
	if os.Getenv("ANAS_TEST_DASHBOARD_NETWORK") != "1" {
		t.Skip("requires isolated Docker test host")
	}
	const image = "sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc"
	docker := func(args ...string) string {
		out, err := exec.Command("docker", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("docker %s: %v %s", args[0], err, out)
		}
		return strings.TrimSpace(string(out))
	}
	if docker("image", "inspect", "--format", "{{.Id}}", "alpine:latest") != image {
		t.Fatal("unexpected fixture image")
	}
	hermes := os.Getenv("ANAS_TEST_HERMES_IMAGE")
	if hermes != "" && (!strings.HasPrefix(hermes, "sha256:") || !managedContainerID.MatchString(strings.TrimPrefix(hermes, "sha256:")) || docker("image", "inspect", "--format", "{{.Id}}", hermes) != hermes) {
		t.Fatal("expected exact local candidate ID")
	}
	s := workspaceManagedInstances{workspace: t.TempDir()}
	a := &app{}
	var engines, addresses [2]string
	gateway := docker("run", "--pull=never", "-d", "--network", "bridge", "--cap-drop=ALL", "--user", "1000:1000", image, "sleep", "180")
	if !managedContainerID.MatchString(gateway) {
		t.Fatal("missing test gateway")
	}
	defer docker("rm", "-f", gateway)
	for i := range engines {
		id := "u-" + fmt.Sprintf("%x", randomDashboardBytes(t))
		project := "uit" + id[2:]
		u := dashboardTestTemplate()
		dir := instanceRoots(s.workspace, "hermes", id)[0]
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if hermes != "" {
			var err error
			u, err = config.InstanceTemplate(map[string]string{
				"HERMES_DOMAIN_PREFIX": "agent", "BASE_DOMAIN": "example.test", "TRAEFIK_BASE_PORT": "443", "SAMBA_DC_ADMIN_GROUP_NAME": "Admins",
				"ANAS_IAM_BINDING__HERMES__INTERFACE": "oidc", "ANAS_IAM_BINDING__HERMES__OIDC_CAEP_EVENTS": "session-revoked",
				"ANAS_IAM_BINDING__HERMES__OIDC_ISSUER_URL": "https://iam.example.test/",
			}, hermes, 1<<30, 1000, 2, 60)
			if err != nil {
				t.Fatal(err)
			}
		} else {
			u.Image = "alpine:latest"
			u.Command = []string{"/data/listen", "-test.run=^TestDashboardFixtureHTTP", "-test.timeout=90s"}
			bin, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			body, err := os.ReadFile(bin)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(dir, "listen"), body, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(id), 0600); err != nil {
				t.Fatal(err)
			}
		}
		doc, err := s.dashboardCompose("hermes", fmt.Sprintf("11111111-1111-4111-8111-%012d", i+1), id, u, nil)
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(s.workspace, id+".json")
		if err = os.WriteFile(file, doc, 0600); err != nil {
			t.Fatal(err)
		}
		compose := func(args ...string) string {
			return docker(append([]string{"compose", "-p", project, "-f", file}, args...)...)
		}
		defer compose("down", "-t", "1")
		compose("create", "--pull", "never")
		b, _ := dashboardBridges(id)
		safe := func() bool {
			rows, err := a.inspectDashboardBridges(t.Context(), nil, b)
			if err != nil {
				t.Fatal(err)
			}
			return b.safeToStart(rows, gateway)
		}
		if !safe() {
			t.Fatal("clean bridges rejected")
		}
		func() {
			docker("network", "connect", b.Egress, gateway)
			defer docker("network", "disconnect", b.Egress, gateway)
			if safe() {
				t.Fatal("foreign egress member allowed")
			}
		}()
		if !safe() {
			t.Fatal("detached egress was not rechecked")
		}
		compose("start")
		engine := compose("ps", "-q", dashboardService(u, id))
		if !managedContainerID.MatchString(engine) {
			t.Fatal("missing engine", compose("logs", "--tail", "5"))
		}
		engines[i] = engine
		if hermes != "" {
			deadline := time.Now().Add(65 * time.Second)
			for {
				state := docker("inspect", "--format", "{{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}}", engine)
				if state == "running healthy" {
					break
				}
				if state != "running starting" || time.Now().After(deadline) {
					t.Log("launcher", compose("logs", "--tail", "12"))
					t.Log("health", docker("inspect", "--format", "{{range .State.Health.Log}}{{.Output}}{{end}}", engine))
					t.Fatal("candidate not healthy", state)
				}
				time.Sleep(time.Second)
			}
		}
		for attempt := 0; attempt < 2; attempt++ {
			endpoint, err := a.dashboardEndpoint(t.Context(), nil, id, engine, gateway, 9119, true)
			if err != nil {
				t.Log("attempt", attempt, "engine", docker("inspect", "--format", "{{.State.Status}} {{json .NetworkSettings.Networks}}", engine))
				t.Log("bridges", docker("network", "inspect", "--format", "{{.Name}} {{json .Options}} {{json .Containers}}", b.Private, b.Egress))
				t.Log("launcher", compose("logs", "--tail", "5"))
				t.Fatal("attach", err)
			}
			if attempt == 0 {
				defer docker("network", "disconnect", b.Private, gateway)
			}
			if hermes != "" {
				raw := docker("exec", gateway, "wget", "-T", "3", "-qO-", "--header", "Host: agent.example.test", "http://"+endpoint+"/api/auth/providers")
				var reply struct {
					Providers []struct {
						Name     string
						Password bool `json:"supports_password"`
					}
				}
				if json.Unmarshal([]byte(raw), &reply) != nil || len(reply.Providers) != 1 || reply.Providers[0].Name != "self-hosted" || reply.Providers[0].Password {
					t.Fatal("unexpected dashboard providers")
				}
			} else if docker("exec", gateway, "wget", "-T", "3", "-qO-", "http://"+endpoint+"/") != id {
				t.Fatal("wrong owner")
			}
			addresses[i] = endpoint
			if attempt == 0 {
				docker("network", "disconnect", b.Private, gateway)
			}
		}
	}
	for i, engine := range engines {
		cmd := exec.Command("docker", "exec", engine, "wget", "-T", "2", "-O-", "http://"+addresses[1-i]+"/")
		if hermes != "" {
			cmd = exec.Command("docker", "exec", engine, "/opt/hermes/.venv/bin/python", "-c", `import socket,sys,errno
with socket.socket() as s:
    s.settimeout(2)
    err=s.connect_ex((sys.argv[1],9119))
    if err in (errno.EAGAIN,errno.EINPROGRESS,errno.ETIMEDOUT,errno.ENETUNREACH,errno.EHOSTUNREACH,errno.ECONNREFUSED):
        print("blocked")
    else:
        sys.exit(1)`, strings.Split(addresses[1-i], ":")[0])
			out, err := cmd.CombinedOutput()
			if err != nil || strings.TrimSpace(string(out)) != "blocked" {
				t.Fatal("unexpected cross-instance access or missing probe", err)
			}
			continue
		}
		out, err := cmd.CombinedOutput()
		if err == nil || (!strings.Contains(string(out), "timed out") && !strings.Contains(string(out), "refused") && !strings.Contains(string(out), "unreachable")) {
			t.Fatalf("isolation inconclusive: %v %s", err, out)
		}
	}
}

func randomDashboardBytes(t *testing.T) []byte {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}

func TestDashboardFixtureHTTP(t *testing.T) {
	if os.Args[0] != "/data/listen" || os.Getenv("ANAS_INSTANCE_BIND_NAME") == "" {
		t.Skip("only within test instance")
	}
	t.Fatal(http.ListenAndServe(os.Getenv("ANAS_INSTANCE_BIND_NAME")+":9119", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, "/data/index.html") })))
}
