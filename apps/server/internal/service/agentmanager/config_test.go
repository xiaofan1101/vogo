package agentmanager

import (
	"context"
	"testing"
)

func TestAgentManagerEnvironmentOverridesAndFailClosedValidation(t *testing.T) {
	t.Setenv("VOGO_AGENT_MANAGER_ENABLED", "true")
	t.Setenv("VOGO_AGENT_MANAGER_ADDRESS", "127.0.0.1:9443")
	t.Setenv("VOGO_AGENT_MANAGER_CERT_FILE", "/missing/server.crt")
	t.Setenv("VOGO_AGENT_MANAGER_KEY_FILE", "/missing/server.key")
	t.Setenv("VOGO_AGENT_MANAGER_CLIENT_CA_FILE", "/missing/client-ca.crt")

	config, err := loadConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !config.Enabled || config.Address != "127.0.0.1:9443" || config.CertFile != "/missing/server.crt" {
		t.Fatalf("explicit environment overrides were ignored: %#v", config)
	}
	if _, err = loadMutualTLSConfig(config); err == nil {
		t.Fatal("enabled Agent Manager must fail closed when certificates are missing")
	}
}

func TestDisabledAgentManagerDoesNotRequireCertificates(t *testing.T) {
	t.Setenv("VOGO_AGENT_MANAGER_ENABLED", "false")
	config, err := loadConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if config.Enabled {
		t.Fatalf("disabled env override was ignored: %#v", config)
	}
	service := New()
	if err = service.Start(context.Background()); err != nil {
		t.Fatalf("disabled Agent Manager must not require TLS files: %v", err)
	}
}
