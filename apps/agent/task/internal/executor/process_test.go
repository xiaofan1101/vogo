package executor

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"vogo-task-agent/internal/protocol"
)

func TestCommandHandlerCapturesOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses Unix printf in this test")
	}
	handler := NewCommandHandler(CommandOptions{AllowedCommands: []string{"/bin/sh"}, MaxOutputBytes: 1024, WorkspaceRoot: t.TempDir()})
	payload, _ := json.Marshal(CommandPayload{Command: "/bin/sh", Args: []string{"-c", "printf hello; printf error >&2"}})
	result := handler.Run(context.Background(), protocol.TaskSpec{Payload: payload}, DiscardLogger{})
	if result.Error != "" || result.ExitCode != 0 || result.Output != "helloerror" {
		t.Fatalf("unexpected command result: %#v", result)
	}
}

func TestProcessHandlerConfinesWorkingDirectoryToWorkspace(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses Unix pwd in this test")
	}
	workspace := t.TempDir()
	child := filepath.Join(workspace, "child")
	if err := os.Mkdir(child, 0o700); err != nil {
		t.Fatal(err)
	}
	canonicalWorkspace, err := filepath.EvalSymlinks(workspace)
	if err != nil {
		t.Fatal(err)
	}
	handler := NewCommandHandler(CommandOptions{
		AllowedCommands: []string{"/bin/pwd"},
		MaxOutputBytes:  1024,
		WorkspaceRoot:   workspace,
	})

	for _, tc := range []struct {
		name string
		dir  string
		want string
	}{
		{name: "empty uses root", want: canonicalWorkspace},
		{name: "relative child", dir: "child", want: filepath.Join(canonicalWorkspace, filepath.Base(child))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload, _ := json.Marshal(CommandPayload{Command: "/bin/pwd", Dir: tc.dir})
			result := handler.Run(context.Background(), protocol.TaskSpec{Payload: payload}, DiscardLogger{})
			if result.Error != "" || strings.TrimSpace(result.Output) != tc.want {
				t.Fatalf("unexpected result: %#v want directory %q", result, tc.want)
			}
		})
	}
}

func TestProcessHandlerRejectsWorkspaceEscapesAndMissingDirectories(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses Unix command in this test")
	}
	workspace := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(workspace, "outside-link")); err != nil {
		t.Fatal(err)
	}
	handler := NewCommandHandler(CommandOptions{
		AllowedCommands: []string{"/bin/pwd"},
		MaxOutputBytes:  1024,
		WorkspaceRoot:   workspace,
	})

	for _, tc := range []struct {
		name string
		dir  string
	}{
		{name: "absolute", dir: outside},
		{name: "parent traversal", dir: "../outside"},
		{name: "symlink escape", dir: "outside-link"},
		{name: "missing directory", dir: "does-not-exist"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload, _ := json.Marshal(CommandPayload{Command: "/bin/pwd", Dir: tc.dir})
			result := handler.Run(context.Background(), protocol.TaskSpec{Payload: payload}, DiscardLogger{})
			if result.Error == "" {
				t.Fatalf("unsafe directory %q was accepted: %#v", tc.dir, result)
			}
		})
	}
}

func TestProcessHandlerRejectsWorkspaceRootReplacement(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation may require elevated Windows privileges")
	}
	workspace := t.TempDir()
	outside := t.TempDir()
	handler := NewCommandHandler(CommandOptions{
		AllowedCommands: []string{"/bin/pwd"},
		MaxOutputBytes:  1024,
		WorkspaceRoot:   workspace,
	})
	moved := workspace + "-moved"
	if err := os.Rename(workspace, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, workspace); err != nil {
		t.Fatal(err)
	}

	payload, _ := json.Marshal(CommandPayload{Command: "/bin/pwd"})
	result := handler.Run(context.Background(), protocol.TaskSpec{Payload: payload}, DiscardLogger{})
	if result.Error == "" || !strings.Contains(result.Error, "workspace root changed") {
		t.Fatalf("replaced workspace root was accepted: %#v", result)
	}
}

func TestCommandHandlerRejectsEmptyAllowlist(t *testing.T) {
	handler := NewCommandHandler(CommandOptions{MaxOutputBytes: 1024})
	payload, _ := json.Marshal(CommandPayload{Command: "definitely-not-executed"})
	result := handler.Run(context.Background(), protocol.TaskSpec{Payload: payload}, DiscardLogger{})
	if result.Error == "" {
		t.Fatalf("empty command allowlist must deny execution: %#v", result)
	}
}

func TestCommandAllowlistRejectsPathMasqueradingAsAllowedBasename(t *testing.T) {
	if commandAllowed("/tmp/sh", []string{"sh"}) {
		t.Fatal("basename allowlist must not permit an arbitrary path")
	}
	if !commandAllowed("sh", []string{"sh"}) || !commandAllowed("/bin/sh", []string{"/bin/sh"}) {
		t.Fatal("exact command allowlist entries should be accepted")
	}
}

func TestProcessEnvironmentDoesNotInheritAgentOrInfrastructureSecrets(t *testing.T) {
	environment := processEnvironment(
		[]string{
			"PATH=/usr/bin", "LANG=C.UTF-8", "SAFE=base",
			"VOGO_AGENT_BEARER_TOKEN=agent-secret", "AWS_SECRET_ACCESS_KEY=cloud-secret",
			"DATABASE_URL=postgres://secret", "CI_JOB_TOKEN=ci-secret",
			"LD_PRELOAD=/tmp/base.so", "DYLD_INSERT_LIBRARIES=/tmp/base.dylib",
		},
		map[string]string{
			"SAFE": "override", "BUSINESS_API_TOKEN": "task-supplied",
			"VOGO_AGENT_BEARER_TOKEN": "forbidden-override",
			"VOGO_TASK_SHARD_INDEX":   "99",
			"LD_LIBRARY_PATH":         "/tmp/lib", "NODE_OPTIONS": "--require=/tmp/hook.js",
		},
		protocol.TaskSpec{ShardIndex: 2, ShardTotal: 5},
	)
	joined := "\x00" + strings.Join(environment, "\x00") + "\x00"
	for _, forbidden := range []string{
		"\x00VOGO_AGENT_BEARER_TOKEN=", "\x00AWS_SECRET_ACCESS_KEY=", "\x00DATABASE_URL=", "\x00CI_JOB_TOKEN=",
		"\x00LD_PRELOAD=", "\x00LD_LIBRARY_PATH=", "\x00DYLD_INSERT_LIBRARIES=", "\x00NODE_OPTIONS=",
	} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("dangerous environment variable was retained: %q in %v", forbidden, environment)
		}
	}
	for _, expected := range []string{
		"\x00PATH=/usr/bin\x00", "\x00LANG=C.UTF-8\x00", "\x00SAFE=override\x00", "\x00BUSINESS_API_TOKEN=task-supplied\x00",
		"\x00VOGO_TASK_SHARD_INDEX=2\x00", "\x00VOGO_TASK_SHARD_TOTAL=5\x00",
	} {
		if !strings.Contains(joined, expected) {
			t.Fatalf("safe environment value missing: %q in %v", expected, environment)
		}
	}
}

func TestProcessHandlerInjectsAuthoritativeShardEnvironment(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses Unix shell in this test")
	}
	handler := NewCommandHandler(CommandOptions{
		AllowedCommands: []string{"/bin/sh"}, MaxOutputBytes: 1024, WorkspaceRoot: t.TempDir(),
	})
	payload, _ := json.Marshal(CommandPayload{
		Command: "/bin/sh",
		Args:    []string{"-c", `printf '%s/%s' "$VOGO_TASK_SHARD_INDEX" "$VOGO_TASK_SHARD_TOTAL"`},
		Env: map[string]string{
			"VOGO_TASK_SHARD_INDEX": "99",
			"VOGO_TASK_SHARD_TOTAL": "99",
		},
	})
	result := handler.Run(context.Background(), protocol.TaskSpec{Payload: payload, ShardIndex: 2, ShardTotal: 5}, DiscardLogger{})
	if result.Error != "" || result.Output != "2/5" {
		t.Fatalf("process handler did not receive authoritative shard coordinates: %#v", result)
	}
}

func TestShellHandlerPreservesUserArgumentsAfterScript(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX shell argument semantics")
	}
	handler := NewScriptHandler("shell", CommandOptions{MaxOutputBytes: 1024, WorkspaceRoot: t.TempDir()})
	payload, _ := json.Marshal(ScriptPayload{
		Script: `printf '%s/%s/%s' "$0" "$1" "$2"`,
		Args:   []string{"A", "B"},
	})
	result := handler.Run(context.Background(), protocol.TaskSpec{Payload: payload}, DiscardLogger{})
	if result.Error != "" || result.Output != "vogo-task/A/B" {
		t.Fatalf("shell handler lost positional arguments: %#v", result)
	}
}

func TestShellHandlerKillsProcessGroupOnTimeout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix process group assertion")
	}
	handler := NewScriptHandler("shell", CommandOptions{MaxOutputBytes: 1024, KillGrace: 50 * time.Millisecond, WorkspaceRoot: t.TempDir()})
	payload, _ := json.Marshal(ScriptPayload{Script: "trap '' TERM; sleep 10 & wait"})
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	started := time.Now()
	result := handler.Run(ctx, protocol.TaskSpec{Payload: payload}, DiscardLogger{})
	if time.Since(started) > 2*time.Second {
		t.Fatalf("process group was not terminated promptly: %s", time.Since(started))
	}
	if result.Error == "" {
		t.Fatalf("expected canceled process result: %#v", result)
	}
}

func TestRegistryContainsRequestedHandlers(t *testing.T) {
	registry, err := NewRegistry(RegistryOptions{Enabled: []string{"command", "http"}, AllowedCommands: []string{"sh"}, WorkspaceRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"command", "http"} {
		if _, ok := registry.Get(name); !ok {
			t.Fatalf("handler %q was not registered", name)
		}
	}
}

func TestRegistryRejectsMissingFixedRuntime(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := NewRegistry(RegistryOptions{Enabled: []string{"nodejs"}, WorkspaceRoot: t.TempDir()}); err == nil {
		t.Fatal("enabled script handler with a missing runtime must fail startup")
	}
}

func TestRegistryRejectsMissingAllowedCommandRuntime(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := NewRegistry(RegistryOptions{
		Enabled: []string{"command"}, AllowedCommands: []string{"missing-command"}, WorkspaceRoot: t.TempDir(),
	}); err == nil {
		t.Fatal("command capability with an unavailable allowed executable must fail startup")
	}
}

func TestNodeJSCapabilityUsesNodeRuntime(t *testing.T) {
	command, prefix, err := scriptRuntime("nodejs")
	if err != nil {
		t.Fatal(err)
	}
	if command != "node" || len(prefix) != 1 || prefix[0] != "-e" {
		t.Fatalf("unexpected Node.js runtime mapping: command=%q prefix=%v", command, prefix)
	}
	if _, _, err := scriptRuntime("node"); err == nil {
		t.Fatal("legacy node capability must not be advertised or accepted")
	}
}

func TestRegistryHotConfigurationAppliesHandlersAllowlistLimitsAndSecrets(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX test executables")
	}
	registry, err := NewRegistry(RegistryOptions{
		Enabled: []string{"command", "http"}, AllowedCommands: []string{"/bin/sh", "/bin/echo"},
		WorkspaceRoot: t.TempDir(), MaxOutputBytes: 1024,
	})
	if err != nil {
		t.Fatal(err)
	}
	enabled := []string{"command"}
	allowed := []string{"/bin/sh"}
	maxOutput := 4
	maxArguments := 2
	if err = registry.Reconfigure(RemoteConfiguration{
		Enabled: &enabled, AllowedCommands: &allowed, MaxOutputBytes: &maxOutput,
		Runtime: &RuntimeLimits{MaxArguments: maxArguments}, Secrets: map[string]string{"deployment-token": "runtime-secret"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, ok := registry.Get("http"); ok {
		t.Fatal("disabled HTTP handler remained available after hot configuration")
	}
	handler, ok := registry.Get("command")
	if !ok {
		t.Fatal("command handler was disabled unexpectedly")
	}
	payload, _ := json.Marshal(CommandPayload{
		Command: "/bin/sh", Args: []string{"-c", `printf %.4s "$DEPLOYMENT_TOKEN"`},
		SecretEnv: map[string]string{"DEPLOYMENT_TOKEN": "deployment-token"},
	})
	result := handler.Run(context.Background(), protocol.TaskSpec{Payload: payload}, DiscardLogger{})
	if result.Error != "" || result.Output != "runt" || result.OutputTruncated {
		t.Fatalf("hot process limits or secret mapping were not applied: %#v", result)
	}
	payload, _ = json.Marshal(CommandPayload{Command: "/bin/echo"})
	if result = handler.Run(context.Background(), protocol.TaskSpec{Payload: payload}, DiscardLogger{}); result.Error == "" {
		t.Fatal("removed command allowlist entry was still executable")
	}
	payload, _ = json.Marshal(CommandPayload{Command: "/bin/sh", Args: []string{"a", "b", "c"}})
	if result = handler.Run(context.Background(), protocol.TaskSpec{Payload: payload}, DiscardLogger{}); result.Error == "" {
		t.Fatal("hot runtime argument limit was not enforced")
	}
}

func TestRegistryRejectsHotUpdateOfImmutableWorkspace(t *testing.T) {
	registry, err := NewRegistry(RegistryOptions{Enabled: []string{"http"}, WorkspaceRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if err = registry.ValidateImmutableSettings(map[string]any{"workspaceRoot": "/tmp/attacker"}); err == nil {
		t.Fatal("workspaceRoot was accepted as a hot-update field")
	}
}
