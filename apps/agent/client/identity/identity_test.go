package identity

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadOrCreateKeepsMachineSharedAndAgentInstanceDistinct(t *testing.T) {
	directory := t.TempDir()
	machinePath := filepath.Join(directory, "machine-id")
	taskPath := filepath.Join(directory, "task", "agent-id")
	monitorPath := filepath.Join(directory, "monitor", "agent-id")

	machineA, err := LoadOrCreate(machinePath, "machine")
	if err != nil {
		t.Fatal(err)
	}
	machineB, err := LoadOrCreate(machinePath, "machine")
	if err != nil {
		t.Fatal(err)
	}
	taskID, err := LoadOrCreate(taskPath, "task")
	if err != nil {
		t.Fatal(err)
	}
	monitorID, err := LoadOrCreate(monitorPath, "monitor")
	if err != nil {
		t.Fatal(err)
	}
	if machineA != machineB || taskID == monitorID || machineA == taskID {
		t.Fatalf("machine=%q/%q task=%q monitor=%q", machineA, machineB, taskID, monitorID)
	}
	for _, path := range []string{machinePath, taskPath, monitorPath} {
		info, statErr := os.Stat(path)
		if statErr != nil {
			t.Fatal(statErr)
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Fatalf("identity file %s is accessible outside its owner: %o", path, info.Mode().Perm())
		}
	}
}

func TestLoadOrCreateRejectsSymlinkIdentityFile(t *testing.T) {
	directory := t.TempDir()
	target := filepath.Join(directory, "target")
	if err := os.WriteFile(target, []byte("machine-existing\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(directory, "machine-id")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks are unavailable: %v", err)
	}
	if _, err := LoadOrCreate(link, "machine"); err == nil {
		t.Fatal("symlink identity file was accepted")
	}
}
