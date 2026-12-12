package executor

import (
	"path/filepath"
	"testing"

	"vogo-task-agent/scripts"
)

func testRegistryOptions(t *testing.T, enabled ...string) RegistryOptions {
	t.Helper()
	root := t.TempDir()
	return RegistryOptions{Enabled: enabled, Scripts: ScriptOptions{
		WorkspaceRoot: filepath.Join(root, "workspace"), StateRoot: filepath.Join(root, "state"), MaxOutputBytes: 1024,
	}}
}

func TestRegistryOnlyBuildsHTTPPythonAndGo(t *testing.T) {
	for _, removed := range []string{"command", "shell", "nodejs", "php", "powershell"} {
		if _, err := NewRegistry(testRegistryOptions(t, removed)); err == nil {
			t.Fatalf("removed task type %q was accepted", removed)
		}
	}
}

func TestRegistryReportsTheBuiltInScriptsOfEnabledTypes(t *testing.T) {
	registry, err := NewRegistry(testRegistryOptions(t, "http", "go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, spec := range registry.Scripts() {
		if spec.Type != scripts.TypeGo {
			t.Fatalf("a script of a disabled type was reported: %#v", spec)
		}
	}
	if _, ok := findSpec(registry.Scripts(), scripts.TypeGo, "example_echo"); !ok {
		t.Fatal("the built-in Go example script was not reported")
	}
}

func TestRegistryHotConfigurationCanOnlyNarrowThePackagedSettings(t *testing.T) {
	registry, err := NewRegistry(testRegistryOptions(t, "http", "go"))
	if err != nil {
		t.Fatal(err)
	}
	enabled := []string{"go"}
	output := 512
	if err = registry.Reconfigure(RemoteConfiguration{Enabled: &enabled, MaxOutputBytes: &output}); err != nil {
		t.Fatal(err)
	}
	if _, ok := registry.Get("http"); ok {
		t.Fatal("hot handler disable was not applied")
	}
	for name, remote := range map[string]RemoteConfiguration{
		"enable a type that is not packaged": {Enabled: &[]string{"go", "python"}},
		"raise the output limit":             {MaxOutputBytes: func() *int { value := 2048; return &value }()},
		"raise the payload limit":            {Runtime: &RuntimeLimits{MaxPayloadBytes: 8 * 1024 * 1024}},
	} {
		if err := registry.Reconfigure(remote); err == nil {
			t.Fatalf("remote configuration was allowed to %s", name)
		}
	}
	for _, key := range []string{"scripts", "dataDir", "server"} {
		if err := registry.ValidateImmutableSettings(map[string]any{key: map[string]any{}}); err == nil {
			t.Fatalf("remote setting %q was accepted as a hot update", key)
		}
	}
}

func findSpec(specs []scripts.Spec, scriptType, name string) (scripts.Spec, bool) {
	for _, spec := range specs {
		if spec.Type == scriptType && spec.Name == name {
			return spec, true
		}
	}
	return scripts.Spec{}, false
}
