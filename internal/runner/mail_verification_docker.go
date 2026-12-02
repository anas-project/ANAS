package runner

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type mailBindingDockerPlan struct {
	project, artifactDir, composeFile, identityDir, dmsDir string
	identityWritten, dmsWritten                            time.Time
}

type mailBindingContainer struct {
	ID, Image, Created, Started, Health, Project, Service, WorkingDir, ConfigFiles, Oneoff string
	Running, Restarting, Paused                                                            bool
	Mounts                                                                                 []struct {
		Type, Source, Destination string
		RW                        bool
	}
}

func (mailBindingContainer) String() string     { return "[private mail container observation]" }
func (v mailBindingContainer) GoString() string { return v.String() }

var mailBindingDockerID = regexp.MustCompile(`^[a-f0-9]{64}$`)
var mailBindingImageID = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)

// Fixed fields only: this never asks Docker for Env, full Config, log contents,
// a queue, or a container command. Paths and image identities remain private.
const mailBindingInspectFormat = `{"ID":{{json .Id}},"Image":{{json .Image}},"Created":{{json .Created}},"Started":{{json .State.StartedAt}},"Running":{{json .State.Running}},"Restarting":{{json .State.Restarting}},"Paused":{{json .State.Paused}},"Health":{{if .State.Health}}{{json .State.Health.Status}}{{else}}""{{end}},"Project":{{json (index .Config.Labels "com.docker.compose.project")}},"Service":{{json (index .Config.Labels "com.docker.compose.service")}},"WorkingDir":{{json (index .Config.Labels "com.docker.compose.project.working_dir")}},"ConfigFiles":{{json (index .Config.Labels "com.docker.compose.project.config_files")}},"Oneoff":{{json (index .Config.Labels "com.docker.compose.oneoff")}},"Mounts":{{json .Mounts}}}`
const mailBindingPSFormat = `{{.ID}} {{.Label "com.docker.compose.service"}}`

type mailBindingCommand func(context.Context, []string, ...string) ([]byte, error)

func observeMailBindingDocker(ctx context.Context, plan mailBindingDockerPlan) ([sha256.Size]byte, string) {
	return observeMailBindingDockerWith(ctx, plan, runtimeProbeEnvironment(), runMailBindingDocker)
}

func observeMailBindingDockerWith(ctx context.Context, plan mailBindingDockerPlan, environment []string, command mailBindingCommand) ([sha256.Size]byte, string) {
	var empty [sha256.Size]byte
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	// Resolve the operator's actual endpoint once. Private files on this host
	// cannot attest a remote daemon's mount contents, so remote endpoints fail
	// closed instead of being mistaken for local deployment evidence.
	env, err := mailBindingLocalDockerEnvironment(ctx, environment, command)
	if err != nil {
		return empty, "runtime_not_observed"
	}
	daemon, err := command(ctx, env, "info", "--format", "{{json .ID}}")
	var daemonID string
	if err != nil || json.Unmarshal(bytes.TrimSpace(daemon), &daemonID) != nil || daemonID == "" || len(daemonID) > 256 || strings.ContainsAny(daemonID, "\x00\r\n") {
		return empty, "runtime_not_observed"
	}
	ids, err := command(ctx, env, "ps", "--all", "--no-trunc", "--filter", "label=com.docker.compose.project="+plan.project, "--format", mailBindingPSFormat)
	if err != nil {
		return empty, "runtime_not_observed"
	}
	selected, reason := mailBindingSelectedContainers(ids)
	if reason != "" {
		return empty, reason
	}
	raw, err := command(ctx, env, "inspect", "--type", "container", "--format", mailBindingInspectFormat, selected["anas_mail"], selected["anas_mail_dms"])
	if err != nil {
		return empty, "runtime_not_observed"
	}
	var records []mailBindingContainer
	decoder := json.NewDecoder(bytes.NewReader(raw))
	for {
		var record mailBindingContainer
		err := decoder.Decode(&record)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil || len(records) >= 2 {
			return empty, "runtime_ambiguous"
		}
		records = append(records, record)
	}
	if len(records) != 2 {
		return empty, "runtime_ambiguous"
	}
	seen := map[string]bool{}
	for _, record := range records {
		if seen[record.Service] || selected[record.Service] != record.ID {
			return empty, "runtime_ambiguous"
		}
		seen[record.Service] = true
		if reason := mailBindingValidateContainer(plan, record); reason != "" {
			return empty, reason
		}
	}
	// Docker may report the same mounts in a different order. Preserve every
	// field and duplicate while making only that ordering immaterial.
	for index := range records {
		mounts := records[index].Mounts
		sort.Slice(mounts, func(i, j int) bool {
			a, b := mounts[i], mounts[j]
			switch {
			case a.Type != b.Type:
				return a.Type < b.Type
			case a.Source != b.Source:
				return a.Source < b.Source
			case a.Destination != b.Destination:
				return a.Destination < b.Destination
			default:
				return !a.RW && b.RW
			}
		})
	}
	// Bind IDs, starts, images and mounts as one private observation. A restart
	// of the same container is detected by Started, not just by its ID.
	sort.Slice(records, func(i, j int) bool { return records[i].Service < records[j].Service })
	encoded, err := json.Marshal(struct {
		Daemon     string
		Containers []mailBindingContainer
	}{daemonID, records})
	if err != nil || ctx.Err() != nil {
		return empty, "runtime_not_observed"
	}
	return sha256.Sum256(encoded), ""
}

func mailBindingSelectedContainers(raw []byte) (map[string]string, string) {
	out := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if line == "" {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) != 2 || !mailBindingDockerID.MatchString(parts[0]) {
			return nil, "runtime_ambiguous"
		}
		if parts[1] != "anas_mail" && parts[1] != "anas_mail_dms" {
			continue
		}
		if out[parts[1]] != "" {
			return nil, "runtime_ambiguous"
		}
		out[parts[1]] = parts[0]
	}
	if len(out) != 2 {
		return nil, "runtime_not_observed"
	}
	return out, ""
}

func mailBindingValidateContainer(plan mailBindingDockerPlan, record mailBindingContainer) string {
	if !mailBindingDockerID.MatchString(record.ID) || !mailBindingImageID.MatchString(record.Image) ||
		record.Project != plan.project || filepath.Clean(record.WorkingDir) != plan.artifactDir ||
		record.ConfigFiles != filepath.Join(plan.artifactDir, plan.composeFile) ||
		!strings.EqualFold(record.Oneoff, "false") {
		return "runtime_binding_mismatch"
	}
	if !record.Running || record.Restarting || record.Paused || record.Health != "healthy" {
		return "runtime_not_healthy"
	}
	created, err := time.Parse(time.RFC3339Nano, record.Created)
	if err != nil {
		return "runtime_binding_mismatch"
	}
	started, err := time.Parse(time.RFC3339Nano, record.Started)
	if err != nil || created.IsZero() || started.Before(created) {
		return "runtime_binding_mismatch"
	}
	source, destination, written := plan.identityDir, "/run/anas/mail-identity", plan.identityWritten
	if record.Service == "anas_mail_dms" {
		source, destination, written = plan.dmsDir, "/run/anas/mail-dms", plan.dmsWritten
	} else if record.Service != "anas_mail" {
		return "runtime_binding_mismatch"
	}
	// The service reads private config once at startup. A later file write is
	// not proof that the existing process loaded it, even if a host read agrees.
	if written.IsZero() || started.Before(written) {
		return "runtime_binding_unavailable"
	}
	found := false
	for _, mount := range record.Mounts {
		if mount.Destination != destination {
			continue
		}
		if found || mount.Type != "bind" || mount.RW || filepath.Clean(mount.Source) != source {
			return "runtime_binding_mismatch"
		}
		found = true
	}
	if !found {
		return "runtime_binding_mismatch"
	}
	return ""
}

func mailBindingLocalDockerEnvironment(ctx context.Context, environment []string, command mailBindingCommand) ([]string, error) {
	values := map[string]string{}
	for _, entry := range environment {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			values[key] = value
		}
	}
	host := values["DOCKER_HOST"]
	if contextName := values["DOCKER_CONTEXT"]; contextName != "" || host == "" {
		args := []string{"context", "inspect", "--format", "{{json .Endpoints.docker.Host}}"}
		if contextName != "" {
			args = append(args, contextName)
		}
		raw, err := command(ctx, environment, args...)
		if err != nil || json.Unmarshal(bytes.TrimSpace(raw), &host) != nil {
			return nil, errors.New("mail runtime endpoint unavailable")
		}
	}
	endpoint, err := url.Parse(host)
	if err != nil || endpoint.Scheme != "unix" || endpoint.Host != "" || endpoint.User != nil ||
		!filepath.IsAbs(endpoint.Path) || endpoint.RawQuery != "" || endpoint.Fragment != "" {
		return nil, errors.New("mail runtime endpoint unavailable")
	}
	// Docker context has precedence over host; remove it after resolving so a
	// concurrently changed default context cannot select a different daemon.
	delete(values, "DOCKER_CONTEXT")
	delete(values, "DOCKER_TLS_VERIFY")
	delete(values, "DOCKER_CERT_PATH")
	values["DOCKER_HOST"] = host
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		out = append(out, key+"="+values[key])
	}
	return out, nil
}

type mailBindingOutput struct{ bytes.Buffer }

func (out *mailBindingOutput) Write(p []byte) (int, error) {
	if len(p) > (128<<10)-out.Len() {
		return 0, errors.New("mail runtime observation exceeds limit")
	}
	return out.Buffer.Write(p)
}

func runMailBindingDocker(ctx context.Context, environment []string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	command := externalCommandContext(ctx, "docker", args...)
	command.Env = append([]string(nil), environment...)
	var out mailBindingOutput
	command.Stdout, command.Stderr = &out, io.Discard
	if command.Run() != nil || ctx.Err() != nil {
		return nil, errors.New("mail runtime observation unavailable")
	}
	return out.Bytes(), nil
}
