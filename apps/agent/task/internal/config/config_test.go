package config

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	agentbundle "vogo-agent-bundle"
	"vogo-task-agent/internal/protocol"
)

func TestLoadContentAppliesDefaultsAndFooterToken(t *testing.T) {
	dir := t.TempDir()
	raw := []byte(`
server:
  url: wss://scheduler.example.test
  bearerTokenFile: ./credentials/bearer-token
  tls:
    certFile: ./client.crt
    keyFile: ./client.key
agent:
  id: agent-a
  slots: 2
  dataDir: ./data
handlers:
  enabled: [command, http]
  allowedCommands: [sh]
`)
	cfg, err := LoadContent(context.Background(), raw, []byte(testRootCertificatePEM), agentbundle.BootstrapConfig{
		TenantID: "tenant-a", Environment: "default", EnrollmentToken: "one-time-ticket",
	}, dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.EnrollmentToken != "one-time-ticket" {
		t.Fatal("footer enrollment ticket was not applied")
	}
	if cfg.Agent.HeartbeatInterval != 10*time.Second || cfg.Agent.PollTimeout != 25*time.Second {
		t.Fatalf("unexpected defaults: heartbeat=%s poll=%s", cfg.Agent.HeartbeatInterval, cfg.Agent.PollTimeout)
	}
	if cfg.Agent.LogChunkBytes <= 0 || cfg.Agent.SpoolMaxBytes <= int64(cfg.Agent.LogChunkBytes) {
		t.Fatalf("invalid log defaults: chunk=%d spool=%d", cfg.Agent.LogChunkBytes, cfg.Agent.SpoolMaxBytes)
	}
	if cfg.Agent.CompletionMaxBytes <= 0 || cfg.Agent.DeadLetterMaxBytes <= 0 {
		t.Fatalf("invalid durable queue defaults: completion=%d deadLetter=%d", cfg.Agent.CompletionMaxBytes, cfg.Agent.DeadLetterMaxBytes)
	}
	wantWorkspace := filepath.Join(dir, "data", "workspace")
	if cfg.Handlers.WorkspaceRoot != wantWorkspace {
		t.Fatalf("workspace root should default under dataDir: got=%q want=%q", cfg.Handlers.WorkspaceRoot, wantWorkspace)
	}
}

func TestLoadContentResolvesExplicitWorkspaceRootRelativeToExecutable(t *testing.T) {
	dir := t.TempDir()
	raw := []byte(`
server:
  url: wss://scheduler.example.test
  bearerTokenFile: ./credentials/bearer-token
  tls:
    certFile: ./client.crt
    keyFile: ./client.key
agent:
  id: agent-a
handlers:
  enabled: [command]
  allowedCommands: [sh]
  workspaceRoot: ./task-workspace
`)
	cfg, err := LoadContent(context.Background(), raw, []byte(testRootCertificatePEM), agentbundle.BootstrapConfig{
		TenantID: "tenant-a", Environment: "default",
	}, dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "task-workspace"); cfg.Handlers.WorkspaceRoot != want {
		t.Fatalf("explicit workspace root was not resolved: got=%q want=%q", cfg.Handlers.WorkspaceRoot, want)
	}
}

func TestLoadContentResolvesAutomaticEnrollmentCredentialPaths(t *testing.T) {
	dir := t.TempDir()
	raw := []byte(`
server:
  url: wss://scheduler.example.test
  bearerTokenFile: ./credentials/bearer-token
  tls:
    certFile: ./credentials/client.crt
    keyFile: ./credentials/client.key
agent:
  machineIdFile: ./identity/machine-id
  idFile: ./identity/task-agent-id
handlers:
  enabled: [command]
  allowedCommands: [sh]
`)
	bootstrap := agentbundle.BootstrapConfig{TenantID: "tenant-a", Environment: "default", EnrollmentToken: "ticket-a"}
	cfg, err := LoadContent(context.Background(), raw, []byte(testRootCertificatePEM), bootstrap, dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.EnrollmentToken != bootstrap.EnrollmentToken {
		t.Fatal("footer ticket not retained in memory")
	}
	if !cfg.Server.AutomaticEnrollmentConfigured() {
		t.Fatal("automatic enrollment should be configured")
	}
	if cfg.Agent.MachineID == "" || cfg.Agent.ID == "" || cfg.Agent.MachineID == cfg.Agent.ID {
		t.Fatalf("durable machine/agent identities were not generated: machine=%q agent=%q", cfg.Agent.MachineID, cfg.Agent.ID)
	}
	firstMachine, firstAgent := cfg.Agent.MachineID, cfg.Agent.ID
	cfg, err = LoadContent(context.Background(), raw, []byte(testRootCertificatePEM), bootstrap, dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Agent.MachineID != firstMachine || cfg.Agent.ID != firstAgent {
		t.Fatalf("durable identities changed across loads: machine=%q agent=%q", cfg.Agent.MachineID, cfg.Agent.ID)
	}
}

func TestValidateAllowsTicketlessPendingEnrollment(t *testing.T) {
	cfg := Default()
	cfg.Server.URL = "wss://scheduler.example.test"
	cfg.Server.BearerTokenFile = "credentials/bearer-token"
	cfg.Server.TLS = TLSConfig{CAPEM: []byte(testRootCertificatePEM), CertFile: "client.crt", KeyFile: "client.key"}
	cfg.Agent.TenantID = "tenant-a"
	cfg.Agent.MachineID = "machine-a"
	cfg.Agent.ID = "task-a"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("ticketless pending enrollment configuration was rejected: %v", err)
	}
}

func TestLoadContentRejectsStaticBearerToken(t *testing.T) {
	raw := []byte(`
server:
  url: wss://scheduler.example.test

  bearerToken: must-not-be-embedded
  tls:
    certFile: ./client.crt
    keyFile: ./client.key
`)
	_, err := LoadContent(context.Background(), raw, []byte(testRootCertificatePEM), agentbundle.BootstrapConfig{
		TenantID: "tenant-a", Environment: "default",
	}, t.TempDir())
	if err == nil {
		t.Fatal("long-lived bearer token was accepted in the immutable base configuration")
	}
}

func TestValidateRejectsIncompleteMutualTLSAndUnsafeDurations(t *testing.T) {
	cfg := Default()
	cfg.Server.URL = "wss://scheduler.example.test"
	cfg.Agent.ID = "agent-a"
	cfg.Agent.Environment = "default"
	cfg.Server.TLS.CertFile = "client.crt"
	cfg.Agent.LeaseRenewInterval = cfg.Agent.HeartbeatInterval * 2

	if err := cfg.Validate(); err == nil {
		t.Fatal("expected incomplete mTLS or unsafe renewal configuration to fail")
	}
}

func TestValidateRejectsInvalidDurableQueueCapacities(t *testing.T) {
	cfg := Default()
	cfg.Server.URL = "wss://scheduler.example.test"
	cfg.Server.BearerTokenFile = "bearer-token"
	cfg.Agent.ID = "agent-a"
	cfg.Agent.CompletionMaxBytes = 0
	if err := cfg.Validate(); err == nil {
		t.Fatal("zero completion backpressure threshold must be rejected")
	}
	cfg.Agent.CompletionMaxBytes = 1
	cfg.Agent.DeadLetterMaxBytes = 0
	if err := cfg.Validate(); err == nil {
		t.Fatal("zero dead-letter capacity must be rejected")
	}
}

func TestValidateRejectsLogChunksAboveProtocolLimit(t *testing.T) {
	cfg := Default()
	cfg.Server.URL = "wss://scheduler.example.test"
	cfg.Server.BearerToken = "token"
	cfg.Agent.ID = "agent-a"
	cfg.Agent.LogChunkBytes = 65537
	cfg.Agent.SpoolMaxBytes = int64(cfg.Agent.LogChunkBytes * 2)
	if err := cfg.Validate(); err == nil {
		t.Fatal("log chunks above the public protocol limit must be rejected")
	}
}

func TestValidateRejectsHandlerOutputAboveCompletionProtocolLimit(t *testing.T) {
	cfg := Default()
	cfg.Server.URL = "wss://scheduler.example.test"
	cfg.Server.BearerTokenFile = "bearer-token"
	cfg.Server.TLS = TLSConfig{CAPEM: []byte(testRootCertificatePEM), CertFile: "client.crt", KeyFile: "client.key"}
	cfg.Agent.ID = "agent-a"
	cfg.Handlers.MaxOutputBytes = protocol.MaxProcessOutputBytes + 1
	if err := cfg.Validate(); err == nil {
		t.Fatal("combined stdout and stderr can exceed the completion output limit")
	}
	cfg.Handlers.MaxOutputBytes = protocol.MaxProcessOutputBytes
	cfg.HTTP.MaxResponseBytes = protocol.MaxHTTPResponseBytes + 1
	if err := cfg.Validate(); err == nil {
		t.Fatal("HTTP response above the completion output limit must be rejected")
	}
	cfg.HTTP.MaxResponseBytes = protocol.MaxHTTPResponseBytes
	if err := cfg.Validate(); err != nil {
		t.Fatalf("exact completion output limits must be accepted: %v", err)
	}
}

func TestValidateRejectsSlotsAboveProtocolLimit(t *testing.T) {
	cfg := Default()
	cfg.Server.URL = "wss://scheduler.example.test"
	cfg.Server.BearerToken = "token"
	cfg.Agent.ID = "agent-a"
	cfg.Agent.Slots = 1001
	if err := cfg.Validate(); err == nil {
		t.Fatal("slots above the heartbeat and renewal batch limit must be rejected")
	}
}

func TestValidateAgentIDMatchesServerHeaderContract(t *testing.T) {
	base := Default()
	base.Server.URL = "wss://scheduler.example.test"
	base.Server.BearerTokenFile = "bearer-token"
	base.Server.TLS = TLSConfig{CAPEM: []byte(testRootCertificatePEM), CertFile: "client.crt", KeyFile: "client.key"}
	for _, invalid := range []string{"", "任务Agent", "agent one", strings.Repeat("a", 129)} {
		cfg := base
		cfg.Agent.ID = invalid
		if err := cfg.Validate(); err == nil {
			t.Fatalf("invalid Agent ID %q accepted", invalid)
		}
	}
	for _, valid := range []string{"a", strings.Repeat("a", 128)} {
		cfg := base
		cfg.Agent.ID = valid
		if err := cfg.Validate(); err != nil {
			t.Fatalf("valid Agent ID length %d rejected: %v", len(valid), err)
		}
	}
}

func TestValidateRejectsRegistrationMetadataAboveProtocolLimits(t *testing.T) {
	cfg := Default()
	cfg.Server.URL = "wss://scheduler.example.test"
	cfg.Server.BearerToken = "token"
	cfg.Agent.ID = "agent-a"
	cfg.Agent.Labels = make(map[string]string, 65)
	for index := 0; index < 65; index++ {
		cfg.Agent.Labels[fmt.Sprintf("label-%d", index)] = "value"
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("Agent labels above the registration limit must be rejected")
	}
	cfg.Agent.Labels = map[string]string{strings.Repeat("k", 129): "value"}
	if err := cfg.Validate(); err == nil {
		t.Fatal("oversized Agent label key must be rejected")
	}
	cfg.Agent.Labels = map[string]string{"key": strings.Repeat("v", 513)}
	if err := cfg.Validate(); err == nil {
		t.Fatal("oversized Agent label value must be rejected")
	}
	cfg.Agent.Labels = map[string]string{"region": "local"}
	cfg.Agent.Capabilities = make([]string, 33)
	for index := range cfg.Agent.Capabilities {
		cfg.Agent.Capabilities[index] = "http"
	}
	cfg.Handlers.Enabled = []string{"http"}
	if err := cfg.Validate(); err == nil {
		t.Fatal("Agent capabilities above the registration limit must be rejected")
	}
}

func TestBearerTokenReadsRotatedFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "token")
	if err := os.WriteFile(path, []byte("first\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := Default()
	cfg.Server.BearerTokenFile = path
	provider := cfg.TokenProvider()
	if got, err := provider(); err != nil || got != "first" {
		t.Fatalf("first token: got=%q err=%v", got, err)
	}
	if err := os.WriteFile(path, []byte("second\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := provider(); err != nil || got != "second" {
		t.Fatalf("rotated token: got=%q err=%v", got, err)
	}
}

func TestValidateRequiresWSSForEveryEnvironment(t *testing.T) {
	cfg := Default()
	cfg.Server.URL = "ws://scheduler.example.test"
	cfg.Server.BearerToken = "token"
	cfg.Agent.ID = "agent-a"
	cfg.Agent.Environment = "default"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected plaintext WebSocket gateway to be rejected")
	}
	cfg.Server.URL = "ws://127.0.0.1:8888"
	if err := cfg.Validate(); err == nil {
		t.Fatal("loopback development must still use WSS")
	}
}

func TestDefaultCapabilitiesUseNodeJSName(t *testing.T) {
	enabled := Default().Handlers.Enabled
	if !slices.Contains(enabled, "nodejs") || slices.Contains(enabled, "node") {
		t.Fatalf("handler capability names are not canonical: %v", enabled)
	}
	if slices.Contains(enabled, "powershell") {
		t.Fatalf("stock defaults must not advertise an omitted runtime: %v", enabled)
	}
	if slices.Contains(enabled, "command") {
		t.Fatalf("default command capability must stay disabled until an allowlist is configured: %v", enabled)
	}
}

func TestValidateRejectsCapabilitiesWithoutEnabledHandlers(t *testing.T) {
	cfg := Default()
	cfg.Server.URL = "wss://scheduler.example.test"
	cfg.Server.BearerToken = "token"
	cfg.Agent.ID = "agent-a"
	cfg.Agent.Environment = "default"
	cfg.Handlers.Enabled = []string{"http"}
	cfg.Agent.Capabilities = []string{"http", "shell"}

	if err := cfg.Validate(); err == nil {
		t.Fatal("agent capabilities must not advertise disabled handlers")
	}
}

func TestValidateRejectsCommandHandlerWithoutAllowlist(t *testing.T) {
	cfg := Default()
	cfg.Server.URL = "wss://scheduler.example.test"
	cfg.Server.BearerToken = "token"
	cfg.Agent.ID = "agent-a"
	cfg.Handlers.Enabled = []string{"command", "http"}
	cfg.Handlers.AllowedCommands = nil

	if err := cfg.Validate(); err == nil {
		t.Fatal("command handler without an allowlist must not start or advertise command capability")
	}
}

func TestValidateRejectsRuntimeLimitsAbovePackagedSafetyBounds(t *testing.T) {
	base := Default()
	base.Server.URL = "wss://scheduler.example.test"
	base.Server.BearerTokenFile = "data/bearer-token"
	base.Server.TLS.CAPEM = []byte("test-ca")
	base.Server.TLS.CertFile = "data/client.crt"
	base.Server.TLS.KeyFile = "data/client.key"
	base.Agent.ID = "agent-a"
	for name, mutate := range map[string]func(*Config){
		"execution":   func(value *Config) { value.Runtime.MaxExecutionSeconds = 24*60*60 + 1 },
		"payload":     func(value *Config) { value.Runtime.MaxPayloadBytes = int(value.Server.MaxMessageBytes) + 1 },
		"arguments":   func(value *Config) { value.Runtime.MaxArguments = 1025 },
		"environment": func(value *Config) { value.Runtime.MaxEnvironmentVariables = 257 },
	} {
		t.Run(name, func(t *testing.T) {
			configuration := base
			mutate(&configuration)
			if err := configuration.Validate(); err == nil {
				t.Fatal("runtime limit above the packaged safety bound was accepted")
			}
		})
	}
}

func TestDefaultLoggerUsesBoundedRollingRetention(t *testing.T) {
	logger := Default().Logger
	if logger.RotateSize <= 0 || logger.RotateBackupLimit <= 0 || logger.RotateBackupExpire <= 0 ||
		logger.RotateBackupCompress < 0 || logger.RotateBackupCompress > 9 {
		t.Fatalf("Agent errors would not use bounded rolling logs: %#v", logger)
	}
}
