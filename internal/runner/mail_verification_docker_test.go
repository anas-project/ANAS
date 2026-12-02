// TEST_CASES: MAILMOD-T-111
package runner

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func mailBindingContainerFixture() (mailBindingDockerPlan, []mailBindingContainer) {
	stamp := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	plan := mailBindingDockerPlan{project: "owned_mail", artifactDir: "/owned/.anas/deployments/retained/modules/mail", composeFile: "docker-compose.yml", identityDir: "/owned/.anas/runtime-state/deployments/retained/mail/identity", dmsDir: "/owned/.anas/runtime-state/deployments/retained/mail/dms", identityWritten: stamp, dmsWritten: stamp}
	records := make([]mailBindingContainer, 2)
	for i, service := range []string{"anas_mail", "anas_mail_dms"} {
		records[i] = mailBindingContainer{ID: strings.Repeat(string(rune('a'+i)), 64), Image: "sha256:" + strings.Repeat("c", 64), Created: stamp.Add(time.Second).Format(time.RFC3339Nano), Started: stamp.Add(2 * time.Second).Format(time.RFC3339Nano), Running: true, Health: "healthy", Project: plan.project, Service: service, WorkingDir: plan.artifactDir, ConfigFiles: filepath.Join(plan.artifactDir, plan.composeFile), Oneoff: "False"}
		source, destination := plan.identityDir, "/run/anas/mail-identity"
		if i == 1 {
			source, destination = plan.dmsDir, "/run/anas/mail-dms"
		}
		records[i].Mounts = append(records[i].Mounts, struct {
			Type, Source, Destination string
			RW                        bool
		}{Type: "bind", Source: source, Destination: destination})
	}
	return plan, records
}

func TestMailVerificationDockerUsesBoundedReadonlyFieldSelection(t *testing.T) {
	plan, records := mailBindingContainerFixture()
	var calls [][]string
	command := func(ctx context.Context, environment []string, args ...string) ([]byte, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("probe not bounded")
		}
		calls = append(calls, append([]string(nil), args...))
		if !reflect.DeepEqual(environment, []string{"DOCKER_HOST=unix:///owned/docker.sock", "PATH=/bin"}) {
			t.Fatal("deployment or ambient selector reached command")
		}
		switch args[0] {
		case "info":
			return []byte(`"owned-daemon"`), nil
		case "ps":
			return []byte(records[0].ID + " anas_mail\n" + records[1].ID + " anas_mail_dms\n"), nil
		case "inspect":
			if len(args) != 7 || args[1] != "--type" || args[2] != "container" || args[3] != "--format" || args[4] != mailBindingInspectFormat || args[5] != records[0].ID || args[6] != records[1].ID {
				t.Fatal("unbounded or wrong inspect scope")
			}
			var out []byte
			for _, record := range records {
				raw, _ := json.Marshal(record)
				out = append(out, raw...)
				out = append(out, '\n')
			}
			return out, nil
		default:
			t.Fatal("unexpected Docker command")
			return nil, errors.New("unexpected")
		}
	}
	_, reason := observeMailBindingDockerWith(t.Context(), plan, []string{"PATH=/bin", "DOCKER_HOST=unix:///owned/docker.sock"}, command)
	if reason != "" || len(calls) != 3 {
		t.Fatal("fixed readonly observation failed")
	}
	for _, args := range calls {
		for _, arg := range args {
			if strings.Contains(arg, ".Config.Env") || arg == "exec" || arg == "logs" || arg == "cp" || arg == "restart" {
				t.Fatal("private or mutating request")
			}
		}
	}
}

func TestMailVerificationDockerRejectsWrongInstanceAndUnprovenLoad(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*mailBindingDockerPlan, *mailBindingContainer)
		reason string
	}{
		{"owner", func(_ *mailBindingDockerPlan, c *mailBindingContainer) { c.WorkingDir = "/other" }, "runtime_binding_mismatch"},
		{"project", func(_ *mailBindingDockerPlan, c *mailBindingContainer) { c.Project = "other" }, "runtime_binding_mismatch"},
		{"compose", func(_ *mailBindingDockerPlan, c *mailBindingContainer) { c.ConfigFiles += ",/other.yml" }, "runtime_binding_mismatch"},
		{"oneoff", func(_ *mailBindingDockerPlan, c *mailBindingContainer) { c.Oneoff = "true" }, "runtime_binding_mismatch"},
		{"unhealthy", func(_ *mailBindingDockerPlan, c *mailBindingContainer) { c.Health = "unhealthy" }, "runtime_not_healthy"},
		{"restarting", func(_ *mailBindingDockerPlan, c *mailBindingContainer) { c.Restarting = true }, "runtime_not_healthy"},
		{"writable binding", func(_ *mailBindingDockerPlan, c *mailBindingContainer) { c.Mounts[0].RW = true }, "runtime_binding_mismatch"},
		{"wrong binding", func(_ *mailBindingDockerPlan, c *mailBindingContainer) { c.Mounts[0].Source = "/other" }, "runtime_binding_mismatch"},
		{"later rewrite", func(p *mailBindingDockerPlan, _ *mailBindingContainer) {
			p.identityWritten = p.identityWritten.Add(time.Hour)
		}, "runtime_binding_unavailable"},
		{"missing binding", func(_ *mailBindingDockerPlan, c *mailBindingContainer) { c.Mounts = nil }, "runtime_binding_mismatch"},
		{"duplicate binding", func(_ *mailBindingDockerPlan, c *mailBindingContainer) { c.Mounts = append(c.Mounts, c.Mounts[0]) }, "runtime_binding_mismatch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan, records := mailBindingContainerFixture()
			tc.change(&plan, &records[0])
			if got := mailBindingValidateContainer(plan, records[0]); got != tc.reason {
				t.Fatal("unsafe runtime accepted")
			}
		})
	}
	plan, records := mailBindingContainerFixture()
	if got := mailBindingValidateContainer(plan, records[0]); got != "" {
		t.Fatal("valid retained-artifact instance rejected")
	}
}

func TestMailVerificationDockerEndpointSelectionAndAmbiguity(t *testing.T) {
	command := func(_ context.Context, env []string, args ...string) ([]byte, error) {
		if !reflect.DeepEqual(args, []string{"context", "inspect", "--format", "{{json .Endpoints.docker.Host}}", "owned"}) {
			t.Fatal("wrong endpoint resolution")
		}
		return []byte(`"unix:///owned/actual.sock"`), nil
	}
	env, err := mailBindingLocalDockerEnvironment(t.Context(), []string{"DOCKER_HOST=unix:///ignored.sock", "DOCKER_CONTEXT=owned", "DOCKER_TLS_VERIFY=1", "PATH=/bin"}, command)
	if err != nil || !reflect.DeepEqual(env, []string{"DOCKER_HOST=unix:///owned/actual.sock", "PATH=/bin"}) {
		t.Fatal("effective endpoint not frozen")
	}
	if _, err := mailBindingLocalDockerEnvironment(t.Context(), []string{"DOCKER_HOST=tcp://other:2375"}, command); err == nil {
		t.Fatal("remote mount falsely treated as local")
	}
	if _, reason := mailBindingSelectedContainers([]byte(strings.Repeat("a", 64) + " anas_mail\n" + strings.Repeat("b", 64) + " anas_mail\n")); reason != "runtime_ambiguous" {
		t.Fatal("ambiguous service accepted")
	}
	var out mailBindingOutput
	if _, err := out.Write(make([]byte, 128<<10)); err != nil {
		t.Fatal(err)
	}
	if _, err := out.Write([]byte{1}); err == nil {
		t.Fatal("output limit ignored")
	}
}

func TestMailVerificationDockerMountOrderKeepsReceiptIdentity(t *testing.T) {
	for _, tc := range []struct {
		name      string
		change    func([]mailBindingContainer, *string)
		unchanged bool
	}{
		{"mount permutation", func(records []mailBindingContainer, _ *string) {
			for i := range records {
				mounts := records[i].Mounts
				for left, right := 0, len(mounts)-1; left < right; left, right = left+1, right-1 {
					mounts[left], mounts[right] = mounts[right], mounts[left]
				}
			}
		}, true},
		{"container and mount permutation", func(records []mailBindingContainer, _ *string) {
			for i := range records {
				mounts := records[i].Mounts
				first := mounts[0]
				copy(mounts, mounts[1:])
				mounts[len(mounts)-1] = first
			}
			records[0], records[1] = records[1], records[0]
		}, true},
		{"mount type", func(records []mailBindingContainer, _ *string) { records[0].Mounts[1].Type = "volume" }, false},
		{"mount source", func(records []mailBindingContainer, _ *string) { records[0].Mounts[1].Source = "/owned/data/changed" }, false},
		{"mount destination", func(records []mailBindingContainer, _ *string) {
			records[0].Mounts[1].Destination = "/var/lib/mail/changed"
		}, false},
		{"mount writable", func(records []mailBindingContainer, _ *string) { records[0].Mounts[1].RW = true }, false},
		{"mount duplicate count", func(records []mailBindingContainer, _ *string) {
			records[0].Mounts = append(records[0].Mounts, records[0].Mounts[1])
		}, false},
		{"container start", func(records []mailBindingContainer, _ *string) {
			records[0].Started = time.Date(2026, 1, 1, 0, 0, 3, 0, time.UTC).Format(time.RFC3339Nano)
		}, false},
		{"container ID", func(records []mailBindingContainer, _ *string) { records[0].ID = strings.Repeat("d", 64) }, false},
		{"daemon ID", func(_ []mailBindingContainer, daemon *string) { *daemon = "different-owned-daemon" }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan, before := mailBindingContainerFixture()
			_, after := mailBindingContainerFixture()
			// Each tuple field distinguishes mounts after the preceding fields tie.
			// These extra mounts do not replace either required private binding.
			for _, records := range [][]mailBindingContainer{before, after} {
				for i := range records {
					extra := records[i].Mounts[0]
					extra.Source = "/owned/data/" + records[i].Service + "/a"
					extra.Destination = "/var/lib/mail/a"
					records[i].Mounts = append(records[i].Mounts, extra)
					extra.RW = true
					records[i].Mounts = append(records[i].Mounts, extra)
					extra.RW = false
					extra.Destination = "/var/lib/mail/b"
					records[i].Mounts = append(records[i].Mounts, extra)
					extra.Destination = "/var/lib/mail/a"
					extra.Source = "/owned/data/" + records[i].Service + "/b"
					records[i].Mounts = append(records[i].Mounts, extra)
					extra.Source = "/owned/data/" + records[i].Service + "/a"
					extra.Type = "volume"
					records[i].Mounts = append(records[i].Mounts, extra)
				}
			}
			afterDaemon := "owned-daemon"
			tc.change(after, &afterDaemon)
			service, scope, now, base := bindingReceiptFixture(t)
			observations := 0
			service.observe = func(ctx context.Context, workspace string) mailBindingObservation {
				if workspace != scope.WorkspacePath || observations >= 2 {
					t.Fatal("unexpected receipt observation")
				}
				records, daemon := before, "owned-daemon"
				if observations == 1 {
					records, daemon = after, afterDaemon
				}
				observations++
				selected := map[string]string{}
				for _, record := range records {
					selected[record.Service] = record.ID
				}
				if len(selected) != 2 || selected["anas_mail"] == "" || selected["anas_mail_dms"] == "" {
					t.Fatal("fixture must contain exactly the two Mail services")
				}
				wantCommands := [][]string{
					{"info", "--format", "{{json .ID}}"},
					{"ps", "--all", "--no-trunc", "--filter", "label=com.docker.compose.project=" + plan.project, "--format", mailBindingPSFormat},
					{"inspect", "--type", "container", "--format", mailBindingInspectFormat, selected["anas_mail"], selected["anas_mail_dms"]},
				}
				calls := 0
				command := func(ctx context.Context, environment []string, args ...string) ([]byte, error) {
					deadline, bounded := ctx.Deadline()
					if !bounded || ctx.Err() != nil || time.Until(deadline) > 12*time.Second {
						t.Fatal("Docker observation lost its original bound")
					}
					if !reflect.DeepEqual(environment, []string{"DOCKER_HOST=unix:///owned/docker.sock", "PATH=/bin"}) || calls >= len(wantCommands) || !reflect.DeepEqual(args, wantCommands[calls]) {
						t.Fatal("Docker command, order, environment, or service scope changed")
					}
					index := calls
					calls++
					switch index {
					case 0:
						return json.Marshal(daemon)
					case 1:
						return []byte(selected["anas_mail"] + " anas_mail\n" + selected["anas_mail_dms"] + " anas_mail_dms\n"), nil
					case 2:
						var out []byte
						for _, record := range records {
							raw, err := json.Marshal(record)
							if err != nil {
								t.Fatal("could not encode synthetic Docker observation")
							}
							out = append(out, raw...)
							out = append(out, '\n')
						}
						return out, nil
					default:
						return nil, errors.New("unexpected Docker command")
					}
				}
				instances, reason := observeMailBindingDockerWith(ctx, plan, []string{"PATH=/bin", "DOCKER_HOST=unix:///owned/docker.sock"}, command)
				if reason != "" || calls != len(wantCommands) {
					t.Fatal("synthetic valid Docker observation was not completed")
				}
				observation := *base
				observation.versions.instances = instances
				return observation
			}
			captured := service.Observe(t.Context(), scope, bindingRequest(scope, "capture", ""))
			if captured.State != "complete" || captured.Reason != "bound" || captured.Binding == nil || captured.ExpiresAt == nil || !mailBindingReceiptPattern.MatchString(captured.Receipt) {
				t.Fatal("valid initial Docker observation did not capture a receipt")
			}
			*now = now.Add(time.Second)
			result := service.Observe(t.Context(), scope, bindingRequest(scope, "revalidate", captured.Receipt))
			if observations != 2 {
				t.Fatal("receipt did not use both Docker observations")
			}
			if tc.unchanged {
				if result.State != "complete" || result.Reason != "bound" || result.Receipt != captured.Receipt || result.ExpiresAt == nil || !result.ExpiresAt.Equal(*captured.ExpiresAt) || !reflect.DeepEqual(result.Binding, captured.Binding) {
					t.Fatal("equivalent mount order changed the receipt identity or lifetime")
				}
			} else {
				if result.State != "mismatch" || result.Reason != "runtime_changed" || result.Receipt != "" || result.Binding != nil {
					t.Fatal("changed runtime instance retained an effective receipt")
				}
				terminal := service.Observe(t.Context(), scope, bindingRequest(scope, "revalidate", captured.Receipt))
				if terminal.State != "mismatch" || terminal.Reason != "runtime_changed" || terminal.Receipt != "" || observations != 2 {
					t.Fatal("failed runtime receipt was revived or observed again")
				}
			}
		})
	}
}
