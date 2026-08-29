package agentmanager

import "testing"

func TestServerManagedTaskSettingsOverrideRawMaxConcurrency(t *testing.T) {
	settings := map[string]any{"maxConcurrency": float64(999), "diagnosticRetentionDays": 14, "handlers": map[string]any{"enabled": true}}
	injectServerManagedTaskSettings(settings, 42)
	if settings["maxConcurrency"] != 42 {
		t.Fatalf("config.get did not use the server-managed max concurrency: %#v", settings)
	}
	if _, leaked := settings["diagnosticRetentionDays"]; leaked {
		t.Fatal("Server-only diagnostic retention setting was sent as Agent hot configuration")
	}
}
