package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"vogo-agent-client/identity"
)

// 由 scripts/vogo/tests/vogo_test.sh 带着发布构建的 -ldflags 运行：-X 的包路径写错时链接器不报错，发布包会用错数据目录。
func TestReleaseBuildUsesFixedDataRoot(t *testing.T) {
	if buildMode == "" {
		t.Skip("needs the release -ldflags of scripts/vogo/vogo.sh")
	}
	want := productRoot
	if runtime.GOOS == "windows" {
		want = windowsProductRoot
	}
	if root, err := DataRoot(); err != nil || root != want {
		t.Fatalf("release data root=%q err=%v want=%q", root, err, want)
	}
}

func TestDevelopmentBuildUsesRunDirectoryDataRoot(t *testing.T) {
	if buildMode != "" {
		t.Skip("built with the release marker")
	}
	root, err := DataRoot()
	if err != nil {
		t.Fatal(err)
	}
	working, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if root != filepath.Join(working, "vogo", "agent") {
		t.Fatalf("development data root must be vogo/agent under the run directory: %q", root)
	}
}

func TestAgentTypesShareTheMachineIDButNotTheirOwnFiles(t *testing.T) {
	root := t.TempDir()
	resolve := func(agentType string) identity.Agent {
		t.Helper()
		agent, err := NewPaths(root, agentType).ResolveIdentity(identity.Agent{TenantID: "tenant-a", Environment: "default", Type: agentType})
		if err != nil {
			t.Fatal(err)
		}
		return agent
	}

	task, collector, restarted := resolve("task"), resolve("collector"), resolve("task")

	if task.MachineID == "" || task.MachineID != collector.MachineID {
		t.Fatalf("Agent types on one host must share the machine ID: %q and %q", task.MachineID, collector.MachineID)
	}
	if task.ID == collector.ID {
		t.Fatalf("Agent types must not share an Agent ID: %q", task.ID)
	}
	if restarted != task {
		t.Fatalf("the identity changed after a restart: %#v then %#v", task, restarted)
	}
	taskPaths, collectorPaths := NewPaths(root, "task"), NewPaths(root, "collector")
	if taskPaths.Credentials == collectorPaths.Credentials || taskPaths.Logs == collectorPaths.Logs {
		t.Fatal("Agent types must not share credentials or logs")
	}
}

func TestResolveIdentityKeepsConfiguredIDs(t *testing.T) {
	configured := identity.Agent{TenantID: "tenant-a", Environment: "default", MachineID: "machine-a", Type: "task", ID: "agent-a"}
	root := t.TempDir()
	resolved, err := NewPaths(root, "task").ResolveIdentity(configured)
	if err != nil || resolved != configured {
		t.Fatalf("configured identity was changed: %#v err=%v", resolved, err)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatalf("identity files were created although both IDs are configured: %v err=%v", entries, err)
	}
}
