package config

import (
	"context"
	"path/filepath"
	"testing"

	agentbundle "vogo-agent-bundle"
)

func TestLoadContentKeepsSaaSGatewayStaticAndAppliesBootstrapFooter(t *testing.T) {
	base := []byte(`
server:
  url: wss://agents.saas.example.com:8443
  bearerTokenFile: data/credentials/bearer-token
  reconnectMin: 100ms
  reconnectMax: 5s
  pingInterval: 20s
  pongTimeout: 60s
  writeTimeout: 10s
  maxMessageBytes: 4194304
  tls:
    certFile: data/credentials/client.crt
    keyFile: data/credentials/client.key
    serverName: agents.saas.example.com
agent:
  machineIdFile: data/machine-id
  idFile: data/task/agent-id
  slots: 2
  dataDir: data/task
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
	for name, got := range map[string]string{
		"bearer": cfg.Server.BearerTokenFile,
		"cert":   cfg.Server.TLS.CertFile,
		"key":    cfg.Server.TLS.KeyFile,
		"data":   cfg.Agent.DataDir,
	} {
		if !filepath.IsAbs(got) || filepath.Dir(got) == "." {
			t.Fatalf("%s path was not resolved against executable directory: %q", name, got)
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
