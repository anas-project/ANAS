// TEST_CASES: FILEACCESS-T-014
package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	access "github.com/anas-project/ANAS/internal/fileaccess"
	samba "github.com/anas-project/ANAS/modules/samba_fs/fileaccess"
)

type cliDirectoryFixture struct {
	calls   []string
	fail    bool
	invalid bool
}

func (d *cliDirectoryFixture) observe(name, relative string) (samba.DirectoryObservation, error) {
	d.calls = append(d.calls, name)
	if d.fail {
		return samba.DirectoryObservation{}, errors.New("private-state-secret-marker")
	}
	result := samba.DirectoryObservation{Relative: relative, Source: "/host/samba/" + relative,
		Device: 1, Inode: 17, ACLDigest: "sha256:" + strings.Repeat("a", 64)}
	if d.invalid {
		result.Inode = 0
	}
	return result, nil
}
func (d *cliDirectoryFixture) EnsureHome(context.Context, samba.Candidate) (samba.DirectoryObservation, error) {
	return d.observe("ensure-home", "Home/alice")
}
func (d *cliDirectoryFixture) InspectHome(context.Context, samba.Candidate) (samba.DirectoryObservation, error) {
	return d.observe("inspect-home", "Home/alice")
}
func (d *cliDirectoryFixture) EnsurePersonal(_ context.Context, _ samba.Candidate, purpose string) (samba.DirectoryObservation, error) {
	return d.observe("ensure:"+purpose, "Home/alice/Downloads")
}
func (d *cliDirectoryFixture) InspectPersonal(_ context.Context, _ samba.Candidate, purpose string) (samba.DirectoryObservation, error) {
	return d.observe("inspect:"+purpose, "Home/alice/Downloads")
}

type cliAccountResolver struct{ resolverFunc }

func (r cliAccountResolver) ResolveAccount(ctx context.Context, account string) (samba.Candidate, error) {
	if account != "alice" {
		return samba.Candidate{}, errors.New("unknown account")
	}
	return candidateFixture(), nil
}

func TestCLIPrivatePreparationUsesFixedPathsAndSharedResult(t *testing.T) {
	request, raw := requestFixture(t)
	for _, command := range []string{"ensure", "inspect"} {
		t.Run(command, func(t *testing.T) {
			env := providerEnvironment()
			env["SAMBA_FS_USERDATA_PATH"] = "/host/samba"
			env["ANAS_FILE_ACCESS_DATA_ROOT"] = "/attacker/root"
			env["ANAS_FILE_ACCESS_STATE_ROOT"] = "/attacker/state"
			fixture := &cliDirectoryFixture{}
			var output, diagnostic bytes.Buffer
			code := runWithPreparation(context.Background(), []string{command}, func(k string) string { return env[k] }, bytes.NewReader(raw), &output, &diagnostic,
				func(samba.Config) (identityResolver, error) {
					return resolverFunc(func(context.Context, string) (samba.Candidate, error) { return candidateFixture(), nil }), nil
				},
				func(config samba.PreparationConfig) (samba.DirectoryPreparation, error) {
					if config.DataRoot != "/userdata" || config.StateRoot != "/var/lib/samba/anas-file-access" || config.HostRoot != "/host/samba" {
						t.Fatalf("caller selected preparation paths: %#v", config)
					}
					return fixture, nil
				})
			if code != 0 || diagnostic.Len() != 0 {
				t.Fatalf("command failed: %d %s", code, diagnostic.String())
			}
			result, err := access.ParseResult(output.Bytes(), request)
			if err != nil || result.Stage != access.StagePrepared || result.Binding == nil || result.Binding.Source != "/host/samba/Home/alice/Downloads" {
				t.Fatalf("invalid prepared result: %v %s", err, output.String())
			}
			if len(fixture.calls) != 2 || fixture.calls[0] != command+":downloads" || fixture.calls[1] != "inspect:downloads" {
				t.Fatalf("missing final observation: %v", fixture.calls)
			}
			if strings.Contains(output.String(), env["SAMBA_DC_LDAP_BIND_PASSWORD"]) || strings.Contains(output.String(), "attacker") {
				t.Fatal("configuration escaped into result")
			}
		})
	}
}

func TestCLIHomeAdapterPublishesNoResourceResult(t *testing.T) {
	env := providerEnvironment()
	env["SAMBA_FS_USERDATA_PATH"] = "/host/samba"
	id := candidateFixture().Identity
	body := make([]byte, 28)
	copy(body, "ANASSMB1")
	binary.LittleEndian.PutUint32(body[8:12], id.UID)
	binary.LittleEndian.PutUint32(body[12:16], id.GID)
	for i, value := range []string{id.Principal, "alice", "EXAMPLE"} {
		binary.LittleEndian.PutUint32(body[16+i*4:20+i*4], uint32(len(value)))
		body = append(body, []byte(value)...)
	}
	fixture := &cliDirectoryFixture{}
	var output, diagnostic bytes.Buffer
	code := runWithPreparation(t.Context(), []string{"ensure-smb-session"}, func(k string) string { return env[k] }, bytes.NewReader(body), &output, &diagnostic,
		func(samba.Config) (identityResolver, error) { return cliAccountResolver{}, nil }, func(samba.PreparationConfig) (samba.DirectoryPreparation, error) { return fixture, nil })
	if os.Geteuid() != 0 || os.Getegid() != 0 {
		if code == 0 || output.Len() != 0 || len(fixture.calls) != 0 {
			t.Fatal("unprivileged session adapter executed")
		}
		return
	}
	if code != 0 || diagnostic.Len() != 0 || output.Len() < 36 || string(output.Bytes()[:8]) != "ANASHM01" || string(output.Bytes()[36:]) != "/userdata/Home/alice" {
		t.Fatalf("native reply: %d %q %q", code, output.String(), diagnostic.String())
	}
	if strings.Join(fixture.calls, ",") != "ensure-home,inspect-home" {
		t.Fatal("session prepared a Consumer resource", fixture.calls)
	}
}

func TestCLIPreparationFailuresRemainPrivateAndPublishNothing(t *testing.T) {
	_, raw := requestFixture(t)
	for _, mode := range []string{"directory_failure", "invalid_observation", "unsupported_platform"} {
		t.Run(mode, func(t *testing.T) {
			env := providerEnvironment()
			env["SAMBA_FS_USERDATA_PATH"] = "/host/samba"
			var output, diagnostic bytes.Buffer
			code := runWithPreparation(context.Background(), []string{"ensure"}, func(k string) string { return env[k] }, bytes.NewReader(raw), &output, &diagnostic,
				func(samba.Config) (identityResolver, error) {
					return resolverFunc(func(context.Context, string) (samba.Candidate, error) { return candidateFixture(), nil }), nil
				},
				func(samba.PreparationConfig) (samba.DirectoryPreparation, error) {
					if mode == "unsupported_platform" {
						return nil, errors.New("private-state-secret-marker")
					}
					return &cliDirectoryFixture{fail: mode == "directory_failure", invalid: mode == "invalid_observation"}, nil
				})
			if code == 0 || output.Len() != 0 || strings.Contains(diagnostic.String(), "private-state-secret-marker") {
				t.Fatalf("failure leaked/published: %d %q %q", code, output.String(), diagnostic.String())
			}
		})
	}
}

func TestCLIRejectsSharedPreparationAndMixedHomeInputsBeforeConstruction(t *testing.T) {
	_, raw := requestFixture(t)
	cases := []struct {
		args       []string
		input, env string
	}{
		{[]string{"ensure"}, strings.Replace(string(raw), `"scope":"personal"`, `"scope":"shared"`, 1), ""},
		{[]string{"inspect"}, strings.Replace(string(raw), `"scope":"personal"`, `"scope":"shared"`, 1), ""},
		{[]string{"ensure-home", "alice"}, "", string(raw)},
		{[]string{"ensure-home", "alice"}, string(raw), ""},
		{[]string{"ensure-home", "alice"}, strings.Repeat(" ", maxJSONBytes+1), ""},
		{[]string{"ensure-home", "alice", "--uid=0"}, "", ""},
	}
	for i, tc := range cases {
		var output, diagnostic bytes.Buffer
		code := runWithPreparation(context.Background(), tc.args, func(k string) string {
			if k == requestEnvironment {
				return tc.env
			}
			return ""
		}, strings.NewReader(tc.input), &output, &diagnostic,
			func(samba.Config) (identityResolver, error) {
				t.Fatalf("case %d constructed identity resolver", i)
				return nil, nil
			},
			func(samba.PreparationConfig) (samba.DirectoryPreparation, error) {
				t.Fatalf("case %d constructed preparer", i)
				return nil, nil
			})
		if code == 0 || output.Len() != 0 {
			t.Fatalf("case %d accepted invalid inputs", i)
		}
	}
}

type shortResultWriter struct{}

func (shortResultWriter) Write([]byte) (int, error) { return 0, nil }

func TestCLIReportsIncompleteResultWrite(t *testing.T) {
	var diagnostic bytes.Buffer
	if writeResult(context.Background(), access.Result{}, shortResultWriter{}, &diagnostic) == 0 {
		t.Fatal("short output write reported success")
	}
}

type blockedCLIInput struct {
	io.ReadCloser
	started chan struct{}
	once    sync.Once
}

func (r *blockedCLIInput) Read(body []byte) (int, error) {
	r.once.Do(func() { close(r.started) })
	return r.ReadCloser.Read(body)
}

func TestCLICancellationInterruptsOpenInputPipe(t *testing.T) {
	_, raw := requestFixture(t)
	for _, mode := range []string{"ensure", "ensure-smb-session", "environment"} {
		t.Run(mode, func(t *testing.T) {
			reader, writer := io.Pipe()
			defer reader.Close()
			defer writer.Close()
			input := &blockedCLIInput{ReadCloser: reader, started: make(chan struct{})}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			args := []string{"ensure"}
			if mode == "ensure-smb-session" {
				if os.Geteuid() != 0 || os.Getegid() != 0 {
					t.Skip("native input stream requires root; actual VM covers it")
				}
				args = []string{"ensure-smb-session"}
			}
			var output, diagnostic bytes.Buffer
			finished := make(chan int, 1)
			go func() {
				finished <- runWithPreparation(ctx, args, func(k string) string {
					if mode == "environment" && k == requestEnvironment {
						return string(raw)
					}
					return ""
				}, input, &output, &diagnostic,
					func(samba.Config) (identityResolver, error) {
						return nil, errors.New("unexpected resolver construction")
					},
					func(samba.PreparationConfig) (samba.DirectoryPreparation, error) {
						return nil, errors.New("unexpected preparer construction")
					})
			}()
			select {
			case <-input.started:
			case <-time.After(2 * time.Second):
				t.Fatal("CLI did not enter input acquisition")
			}
			cancel()
			select {
			case code := <-finished:
				if code == 0 || output.Len() != 0 {
					t.Fatalf("canceled input published success: %d %q", code, output.String())
				}
			case <-time.After(2 * time.Second):
				t.Fatal("canceled CLI remained blocked on stdin")
			}
		})
	}
}

type blockedCLIOutput struct {
	io.WriteCloser
	started chan struct{}
	once    sync.Once
}

func (w *blockedCLIOutput) Write(body []byte) (int, error) {
	w.once.Do(func() { close(w.started) })
	return w.WriteCloser.Write(body)
}

func TestCLICancellationInterruptsBlockedResultPipe(t *testing.T) {
	_, raw := requestFixture(t)
	reader, writer := io.Pipe()
	defer reader.Close()
	defer writer.Close()
	output := &blockedCLIOutput{WriteCloser: writer, started: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	env := providerEnvironment()
	env["SAMBA_FS_USERDATA_PATH"] = "/host/samba"
	var diagnostic bytes.Buffer
	finished := make(chan int, 1)
	go func() {
		finished <- runWithPreparation(ctx, []string{"ensure"}, func(k string) string { return env[k] }, bytes.NewReader(raw), output, &diagnostic,
			func(samba.Config) (identityResolver, error) {
				return resolverFunc(func(context.Context, string) (samba.Candidate, error) { return candidateFixture(), nil }), nil
			},
			func(samba.PreparationConfig) (samba.DirectoryPreparation, error) { return &cliDirectoryFixture{}, nil })
	}()
	select {
	case <-output.started:
	case <-time.After(2 * time.Second):
		t.Fatal("CLI did not enter result output")
	}
	cancel()
	select {
	case code := <-finished:
		if code == 0 {
			t.Fatal("canceled result output reported success")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("canceled CLI remained blocked on stdout")
	}
}
