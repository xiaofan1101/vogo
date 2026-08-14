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
