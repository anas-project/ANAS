package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/anas-project/ANAS/internal/securefs"
)

const RegistryWorkerFlag = "--user-instance-registry"

func registryAccess(ctx context.Context, workspace, module string, change registryChange) ([]byte, error) {
	info, err := os.Lstat(workspace)
	if err != nil {
		return nil, err
	}
	if securefs.ValidateCurrentOwner(info, "workspace") == nil {
		return registryLocal(workspace, module, change)
	}
	f, err := openManagedWorkspaceFile(workspace, filepath.Join(stateDir(workspace), "state/lock"))
	if err != nil {
		return nil, err
	}
	defer f.close()
	opened, err := f.files[0].Stat()
	if err != nil || !os.SameFile(info, opened) || f.before[0].Gid == 0 {
		return nil, errInstanceRegistry
	}
	// Pass the verified directory, not an attacker-replaceable pathname.
	// No daemon environment, supplementary groups, or service tokens survive.
	cmd := exec.CommandContext(ctx, "/proc/self/exe", RegistryWorkerFlag, module)
	cmd.Env = []string{}
	cmd.Dir = "/"
	cmd.ExtraFiles = []*os.File{f.files[0]}
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: f.uid, Gid: f.before[0].Gid, Groups: []uint32{}}, Pdeathsig: syscall.SIGKILL}
	raw, err := json.Marshal(change)
	if err != nil {
		return nil, err
	}
	cmd.Stdin = bytes.NewReader(raw)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	out, err := io.ReadAll(io.LimitReader(pipe, registryLimit+1))
	pipe.Close()
	if waitErr := cmd.Wait(); err != nil || waitErr != nil || len(out) > registryLimit || f.verify() != nil {
		return nil, errInstanceRegistry
	}
	return out, nil
}

// RunRegistryWorker performs one bounded registry exchange on descriptor 3.
// The parent retains the workspace lock and makes all authorization decisions.
func RunRegistryWorker(module string) error {
	if os.Geteuid() == 0 || os.Getuid() != os.Geteuid() {
		return errInstanceRegistry
	}
	dir := os.NewFile(3, "workspace")
	if dir == nil {
		return errInstanceRegistry
	}
	defer dir.Close()
	if err := dir.Chdir(); err != nil {
		return err
	}
	var change registryChange
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, 3*registryLimit+1))
	if err != nil || len(raw) > 3*registryLimit || json.Unmarshal(raw, &change) != nil {
		return errInstanceRegistry
	}
	out, err := registryLocal(".", module, change)
	if err != nil {
		return err
	}
	return securefs.WriteAll(os.Stdout, out)
}
