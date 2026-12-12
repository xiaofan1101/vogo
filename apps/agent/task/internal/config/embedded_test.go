package config

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	agentbundle "vogo-agent-bundle"
)

func TestLoadContentKeepsSaaSGatewayStaticAndAppliesBootstrapFooter(t *testing.T) {
	base := []byte(`
server:
  url: wss://agents.saas.example.com:8443
  reconnectMin: 100ms
  reconnectMax: 5s
  pingInterval: 20s
  pongTimeout: 60s
  writeTimeout: 10s
  maxMessageBytes: 4194304
  tls:
    serverName: agents.saas.example.com
agent:
  slots: 2
handlers:
  enabled: [http]
http:
  timeout: 30s
  maxResponseBytes: 1048576
`)
	bootstrap := agentbundle.BootstrapConfig{
		TenantID:        "tenant-a",
		Environment:     "production-a",
		EnrollmentToken: "one-time-ticket",
	}
	directory := t.TempDir()
	cfg, err := LoadContent(context.Background(), base, []byte(testRootCertificatePEM), bootstrap, directory)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.URL != "wss://agents.saas.example.com:8443" {
		t.Fatalf("SaaS gateway changed: %q", cfg.Server.URL)
	}
	if cfg.Agent.TenantID != bootstrap.TenantID || cfg.Agent.Environment != bootstrap.Environment {
		t.Fatalf("bootstrap identity not applied: tenant=%q environment=%q", cfg.Agent.TenantID, cfg.Agent.Environment)
	}
	if cfg.Server.EnrollmentToken != bootstrap.EnrollmentToken {
		t.Fatal("one-time ticket was not loaded from the binary footer")
	}
	if string(cfg.Server.TLS.CAPEM) != testRootCertificatePEM {
		t.Fatal("embedded Server trust root was not loaded")
	}
	credentials := filepath.Join(directory, "task", "credentials")
	for name, got := range map[string]string{
		"bearer": cfg.Server.BearerTokenFile,
		"cert":   cfg.Server.TLS.CertFile,
		"key":    cfg.Server.TLS.KeyFile,
	} {
		if filepath.Dir(got) != credentials {
			t.Fatalf("%s path is not in the fixed credentials directory: %q", name, got)
		}
	}
}

func TestLoadContentRejectsDynamicIdentityInStaticConfig(t *testing.T) {
	base := []byte(`
server:
  url: wss://agents.saas.example.com:8443
agent:
  tenantId: must-not-be-static
  environment: must-not-be-static
`)
	_, err := LoadContent(context.Background(), base, []byte(testRootCertificatePEM), agentbundle.BootstrapConfig{
		TenantID: "tenant-a", Environment: "default",
	}, t.TempDir())
	if err == nil {
		t.Fatal("tenant identity in the static Agent configuration was accepted")
	}
}

const testRootCertificatePEM = "-----BEGIN CERTIFICATE-----\nTEST ROOT\n-----END CERTIFICATE-----\n"

func TestSampleBaseConfigurationLoads(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "manifest", "config", "config.example.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadContent(context.Background(), raw, []byte(testRootCertificatePEM), agentbundle.BootstrapConfig{
		TenantID: "tenant-a", Environment: "default",
	}, t.TempDir())
	if err != nil {
		t.Fatalf("the documented base configuration must load: %v", err)
	}
	if len(cfg.Handlers.Enabled) != 3 {
		t.Fatalf("the sample must enable http, python and go: %v", cfg.Handlers.Enabled)
	}
}
