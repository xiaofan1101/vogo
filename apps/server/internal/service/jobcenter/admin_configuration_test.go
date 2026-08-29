package jobcenter

import (
	"testing"

	"github.com/gogf/gf/v2/encoding/gjson"

	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/security/agentsecret"
)

func TestTaskAgentConfigurationValidationAndManagedSettingIsolation(t *testing.T) {
	valid := jobmodel.TaskAgentConfigurationSaveInput{
		Id: 1, RouteStrategy: "round_robin", BlockStrategy: "serial", MaxConcurrency: 100,
		Settings: map[string]any{"diagnosticIntervalSeconds": 30, "diagnosticRetentionDays": 30},
	}
	if err := validateTaskAgentConfiguration(valid); err != nil {
		t.Fatalf("valid Task Agent configuration was rejected: %v", err)
	}
	invalid := valid
	invalid.Settings = map[string]any{"__vogoCertificateAuthorityId": "1"}
	if err := validateTaskAgentConfiguration(invalid); err == nil {
		t.Fatal("Server-managed setting was accepted from the Task Center API")
	}
	invalid.Settings = map[string]any{"maxConcurrency": 999}
	if err := validateTaskAgentConfiguration(invalid); err == nil {
		t.Fatal("Task Center raw settings were allowed to override server-managed maxConcurrency")
	}

	stored := map[string]any{
		"diagnosticIntervalSeconds":    60,
		"__vogoCertificateAuthorityId": "9",
		agentsecret.ConfigurationSecretSettingsKey: map[string]any{
			"version": 1,
			"items":   []any{map[string]any{"key": "API_TOKEN"}},
		},
	}
	public, err := taskPublicSettings(gjson.New(stored))
	if err != nil {
		t.Fatal(err)
	}
	if len(public) != 1 || public["diagnosticIntervalSeconds"] != float64(60) {
		t.Fatalf("public Task settings were not isolated: %#v", public)
	}
	merged := mergeTaskAgentSettings(map[string]any{"diagnosticIntervalSeconds": 45}, stored)
	if merged["__vogoCertificateAuthorityId"] != "9" || merged[agentsecret.ConfigurationSecretSettingsKey] == nil {
		t.Fatalf("common Agent security settings were not preserved: %#v", merged)
	}
	if err = validateTaskSecretCollisions(map[string]any{"API_TOKEN": "public"}, stored); err == nil {
		t.Fatal("remote setting was allowed to shadow an encrypted sensitive setting")
	}
}

func TestTaskAgentRemoteSettingsMatchAgentHotConfigurationContract(t *testing.T) {
	base := jobmodel.TaskAgentConfigurationSaveInput{
		Id: 1, RouteStrategy: "round_robin", BlockStrategy: "serial", MaxConcurrency: 4,
		Settings: map[string]any{
			"diagnosticIntervalSeconds": 30, "diagnosticRetentionDays": 30,
			"handlers": map[string]any{"enabled": []any{"command", "http"}, "allowedCommands": []any{"/bin/echo"}, "maxOutputBytes": 2048, "killGraceSeconds": 1},
			"http":     map[string]any{"timeoutSeconds": 5, "maxResponseBytes": 4096, "allowedCidrs": []any{"127.0.0.0/8"}},
			"runtime":  map[string]any{"maxExecutionSeconds": 60, "maxPayloadBytes": 4096, "maxArguments": 8, "maxEnvironmentVariables": 4},
		},
	}
	if err := validateTaskAgentConfiguration(base); err != nil {
		t.Fatalf("valid Agent hot configuration was rejected: %v", err)
	}
	for name, settings := range map[string]map[string]any{
		"unknown top level":         {"server": map[string]any{"url": "wss://other"}},
		"unknown nested":            {"handlers": map[string]any{"workspaceRoot": "/tmp"}},
		"wrong handler type":        {"handlers": map[string]any{"enabled": true}},
		"empty handlers":            {"handlers": map[string]any{"enabled": []any{}}},
		"command without allowlist": {"handlers": map[string]any{"enabled": []any{"command"}, "allowedCommands": []any{}}},
		"invalid cidr":              {"http": map[string]any{"allowedCidrs": []any{"not-a-cidr"}}},
		"non-positive limit":        {"runtime": map[string]any{"maxArguments": 0}},
	} {
		invalid := base
		invalid.Settings = settings
		if err := validateTaskAgentConfiguration(invalid); err == nil {
			t.Fatalf("%s was accepted: %#v", name, settings)
		}
	}
	withoutCommand := base
	withoutCommand.Settings = map[string]any{"handlers": map[string]any{"enabled": []any{"http"}, "allowedCommands": []any{}}}
	if err := validateTaskAgentConfiguration(withoutCommand); err != nil {
		t.Fatalf("empty command allowlist should be valid when the command handler is explicitly disabled: %v", err)
	}
}
