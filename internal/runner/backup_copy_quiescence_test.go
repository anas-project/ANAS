package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Source preparation must not restart live writers before the caller transfers
// their files. Snapshot sources can release the same stop transaction early.
func TestBackupSourceKeepsLiveCopyStoppedUntilResume(t *testing.T) {
	for _, snapshot := range []bool{false, true} {
		name := "live copy"
		if snapshot {
			name = "snapshot"
		}
		t.Run(name, func(t *testing.T) {
			workspace, stopped, _ := movingTagSnapshotWorkspace(t)
			source, _, resume, err := prepareBackupSource(workspace, stateDir(workspace), &backupPlan{StopContainers: true, useSnapshot: snapshot}, backupOptions{})
			if err != nil {
				t.Fatal(err)
			}
			defer resume()
			if source == nil || exists(stopped) == snapshot {
				t.Fatalf("wrong stop lifetime: snapshot=%v stopped=%v", snapshot, exists(stopped))
			}
			if !snapshot {
				transactions, err := os.ReadDir(transactionsDir(stateDir(workspace)))
				if err != nil || len(transactions) != 1 {
					t.Fatal("live copy lost durable stop record", transactions, err)
				}
			}
			first := resume()
			second := resume()
			if first != second || exists(stopped) {
				t.Fatal("resume is not idempotent", first, second)
			}
			transactions, err := os.ReadDir(transactionsDir(stateDir(workspace)))
			if err != nil || len(transactions) != 0 {
				t.Fatal("completed copy retained stop record", transactions, err)
			}
		})
	}
}

func TestBackupCopyPreparationFailureResumesWriters(t *testing.T) {
	workspace, stopped, _ := movingTagSnapshotWorkspace(t)
	// Remove the lock only after stopping: admission still succeeds, but source
	// assembly fails while the ordinary restart artifact remains available.
	active, err := loadActiveState(stateDir(workspace))
	if err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(deploymentArtifactDir(stateDir(workspace), active.ActiveDeployment), "lock.yml")
	marker := filepath.Join(workspace, "stopped-once")
	docker := filepath.Join(os.Getenv("PATH"), "docker")
	script, err := os.ReadFile(docker)
	if err != nil {
		t.Fatal(err)
	}
	before := ": > '" + stopped + "';;"
	after := ": > '" + stopped + "'; /bin/rm '" + lock + "'; : > '" + marker + "';;"
	if !strings.Contains(string(script), before) {
		t.Fatal("stop fixture changed")
	}
	if err := os.WriteFile(docker, []byte(strings.Replace(string(script), before, after, 1)), 0700); err != nil {
		t.Fatal(err)
	}
	_, _, _, err = prepareBackupSource(workspace, stateDir(workspace), &backupPlan{StopContainers: true}, backupOptions{})
	if err == nil || exists(stopped) || !exists(marker) {
		t.Fatal("preparation failure failed to restore writers", err)
	}
}

func TestCreateBackupLiveCopyResumesAfterTransferOrFailure(t *testing.T) {
	for _, mode := range []string{"success", "transfer failure", "destination failure"} {
		t.Run(mode, func(t *testing.T) {
			workspace, stopped, _ := movingTagSnapshotWorkspace(t)
			observed := filepath.Join(workspace, "copy-observed-stopped")
			// Real copy subprocess checks the stop marker before every directory read.
			// This exercises createBackup's ownership handoff, not just the callback.
			rsync := filepath.Join(os.Getenv("PATH"), "rsync")
			operation := "case \"$4\" in */data/) /bin/sleep 1.1 ;; esac\n/bin/cp -R \"$4.\" \"$5\""
			if mode == "transfer failure" {
				operation = "exit 23"
			}
			script := "#!/bin/sh\n[ -f '" + stopped + "' ] || exit 91\n: > '" + observed + "'\n" + operation + "\n"
			if err := os.WriteFile(rsync, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			dest := t.TempDir()
			if mode == "destination failure" {
				dest = filepath.Join(dest, "file")
				if err := os.WriteFile(dest, []byte("not a directory"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			outcome, err := createBackup(workspace, &backupPlan{StopContainers: true, Mode: backupModeCopy, Dest: dest}, backupOptions{})
			if (err == nil) != (mode == "success") {
				t.Fatalf("unexpected backup result: %+v %v", outcome, err)
			}
			if exists(stopped) {
				t.Fatal("backup left writers stopped after return", err)
			}
			if mode != "destination failure" && !exists(observed) {
				t.Fatal("transfer never observed stopped writers", err)
			}
			if mode == "success" {
				if outcome.DowntimeSeconds < 1 {
					t.Fatal("copy time excluded from downtime", outcome.DowntimeSeconds)
				}
				payload, err := os.ReadFile(filepath.Join(backupDataPath(backupRoot(dest, outcome.BackupID)), "marker"))
				if err != nil || string(payload) != "before" {
					t.Fatal("backup payload wrong", string(payload), err)
				}
			}
			transactions, err := os.ReadDir(transactionsDir(stateDir(workspace)))
			if err != nil || len(transactions) != 0 {
				t.Fatal("backup did not complete its stop transaction", transactions, err)
			}
		})
	}
}
