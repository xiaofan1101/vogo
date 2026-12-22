package config

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	agentbundle "vogo-agent-bundle"
	"vogo-task-agent/internal/protocol"
)

const minimalBase = `
server:
  url: wss://scheduler.example.test
agent:
  id: agent-a
handlers:
  enabled: [http]
`

// validConfig 返回一份能通过 Validate 的配置，各测试只改要验证的那一项。
func validConfig(t *testing.T) Config {
	t.Helper()
	cfg := Default()
	cfg.Server.URL = "wss://scheduler.example.test"
	cfg.Server.TLS.CAPEM = []byte(testRootCertificatePEM)
	cfg.applyPaths(NewPaths(t.TempDir()))
	cfg.Agent.TenantID = "tenant-a"
	cfg.Agent.MachineID = "machine-a"
	cfg.Agent.ID = "task-a"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("baseline configuration must be valid: %v", err)
	}
	return cfg
}

func TestLoadContentPlacesEverythingUnderTheFixedDataDirectory(t *testing.T) {
	root := t.TempDir()
	cfg, err := LoadContent(context.Background(), []byte(minimalBase), []byte(testRootCertificatePEM), agentbundle.BootstrapConfig{
		TenantID: "tenant-a", Environment: "default", EnrollmentToken: "one-time-ticket",
	}, root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.EnrollmentToken != "one-time-ticket" {
		t.Fatal("footer enrollment ticket was not applied")
	}
	task := filepath.Join(root, "task")
	for name, got := range map[string]string{
		"bearer token": cfg.Server.BearerTokenFile, "client cert": cfg.Server.TLS.CertFile, "client key": cfg.Server.TLS.KeyFile,
		"logs": cfg.Logger.Path, "spool": cfg.Paths.Spool, "completions": cfg.Paths.Completions,
		"workspace": cfg.Paths.Workspace, "state": cfg.Paths.State, "agent id": cfg.Paths.AgentIDFile,
	} {
		if !strings.HasPrefix(got, task+string(filepath.Separator)) {
			t.Fatalf("%s is outside <data root>/task: %q", name, got)
		}
	}
	if cfg.Paths.MachineIDFile != filepath.Join(root, "machine-id") {
		t.Fatalf("machine id must be shared by every Agent type on the host: %q", cfg.Paths.MachineIDFile)
	}
	if cfg.Scripts.Python.Interpreter != DefaultPythonInterpreter {
		t.Fatalf("missing interpreter must use the absolute default: %q", cfg.Scripts.Python.Interpreter)
	}
}

func TestLoadContentRejectsConfiguredPaths(t *testing.T) {
	for _, line := range []string{
		"agent:\n  dataDir: ./data", "logger:\n  path: ./logs", "server:\n  bearerTokenFile: ./token",
		"agent:\n  machineIdFile: ./machine-id", "server:\n  tls:\n    certFile: ./client.crt",
	} {
		t.Run(strings.SplitN(line, "\n", 2)[1], func(t *testing.T) {
			raw := "server:\n  url: wss://scheduler.example.test\n" + line + "\n"
			_, err := LoadContent(context.Background(), []byte(raw), []byte(testRootCertificatePEM), agentbundle.BootstrapConfig{
				TenantID: "tenant-a", Environment: "default",
			}, t.TempDir())
			if err == nil {
				t.Fatal("a path inside the fixed data directory was accepted from the base configuration")
			}
		})
	}
}

func TestLoadContentKeepsGeneratedIdentitiesAcrossLoads(t *testing.T) {
	root := t.TempDir()
	raw := []byte("server:\n  url: wss://scheduler.example.test\nhandlers:\n  enabled: [http]\n")
	bootstrap := agentbundle.BootstrapConfig{TenantID: "tenant-a", Environment: "default", EnrollmentToken: "ticket-a"}
	cfg, err := LoadContent(context.Background(), raw, []byte(testRootCertificatePEM), bootstrap, root)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Server.AutomaticEnrollmentConfigured() {
		t.Fatal("automatic enrollment should be configured")
	}
	if cfg.Agent.MachineID == "" || cfg.Agent.ID == "" || cfg.Agent.MachineID == cfg.Agent.ID {
		t.Fatalf("durable machine/agent identities were not generated: machine=%q agent=%q", cfg.Agent.MachineID, cfg.Agent.ID)
	}
	firstMachine, firstAgent := cfg.Agent.MachineID, cfg.Agent.ID
	cfg, err = LoadContent(context.Background(), raw, []byte(testRootCertificatePEM), bootstrap, root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Agent.MachineID != firstMachine || cfg.Agent.ID != firstAgent {
		t.Fatalf("durable identities changed across loads: machine=%q agent=%q", cfg.Agent.MachineID, cfg.Agent.ID)
	}
}

func TestLoadContentRejectsStaticBearerToken(t *testing.T) {
	raw := []byte("server:\n  url: wss://scheduler.example.test\n  bearerToken: must-not-be-embedded\n")
	_, err := LoadContent(context.Background(), raw, []byte(testRootCertificatePEM), agentbundle.BootstrapConfig{
		TenantID: "tenant-a", Environment: "default",
	}, t.TempDir())
	if err == nil {
		t.Fatal("long-lived bearer token was accepted in the immutable base configuration")
	}
}

func TestDevelopmentBuildUsesRunDirectoryDataRoot(t *testing.T) {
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

func TestValidateRejectsUnsafeSettings(t *testing.T) {
	for name, mutate := range map[string]func(*Config){
		"plaintext gateway":       func(c *Config) { c.Server.URL = "ws://scheduler.example.test" },
		"loopback plaintext":      func(c *Config) { c.Server.URL = "ws://127.0.0.1:8888" },
		"missing client cert":     func(c *Config) { c.Server.TLS.CertFile = "" },
		"renew after heartbeat":   func(c *Config) { c.Agent.LeaseRenewInterval = c.Agent.HeartbeatInterval * 2 },
		"zero completion queue":   func(c *Config) { c.Agent.CompletionMaxBytes = 0 },
		"zero dead letter queue":  func(c *Config) { c.Agent.DeadLetterMaxBytes = 0 },
		"log chunk over protocol": func(c *Config) { c.Agent.LogChunkBytes = 65537; c.Agent.SpoolMaxBytes = 65537 * 2 },
		"output over protocol":    func(c *Config) { c.Handlers.MaxOutputBytes = protocol.MaxProcessOutputBytes + 1 },
		"HTTP over protocol":      func(c *Config) { c.HTTP.MaxResponseBytes = protocol.MaxHTTPResponseBytes + 1 },
		"slots over protocol":     func(c *Config) { c.Agent.Slots = protocol.MaxAgentSlots + 1 },
		"execution over 24h":      func(c *Config) { c.Runtime.MaxExecutionSeconds = 24*60*60 + 1 },
		"payload over message":    func(c *Config) { c.Runtime.MaxPayloadBytes = int(c.Server.MaxMessageBytes) + 1 },
		"relative data root":      func(c *Config) { c.Paths.TaskDir = "vogo/agent/task" },
		"relative interpreter":    func(c *Config) { c.Scripts.Python.Interpreter = "python3" },
		"capability not enabled": func(c *Config) {
			c.Handlers.Enabled = []string{"http"}
			c.Agent.Capabilities = []string{"http", "python"}
		},
		"too many labels": func(c *Config) {
			c.Agent.Labels = make(map[string]string, 65)
			for index := 0; index < 65; index++ {
				c.Agent.Labels[fmt.Sprintf("label-%d", index)] = "value"
			}
		},
		"label key too long":   func(c *Config) { c.Agent.Labels = map[string]string{strings.Repeat("k", 129): "value"} },
		"label value too long": func(c *Config) { c.Agent.Labels = map[string]string{"key": strings.Repeat("v", 513)} },
	} {
		t.Run(name, func(t *testing.T) {
			cfg := validConfig(t)
			mutate(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatal("unsafe configuration was accepted")
			}
		})
	}
}

func TestValidateAcceptsExactProtocolLimits(t *testing.T) {
	cfg := validConfig(t)
	cfg.Handlers.MaxOutputBytes = protocol.MaxProcessOutputBytes
	cfg.HTTP.MaxResponseBytes = protocol.MaxHTTPResponseBytes
	cfg.Agent.Slots = protocol.MaxAgentSlots
	if err := cfg.Validate(); err != nil {
		t.Fatalf("exact protocol limits must be accepted: %v", err)
	}
}

func TestValidateAgentIDMatchesServerHeaderContract(t *testing.T) {
	for _, invalid := range []string{"", "任务Agent", "agent one", strings.Repeat("a", 129)} {
		cfg := validConfig(t)
		cfg.Agent.ID = invalid
		if err := cfg.Validate(); err == nil {
			t.Fatalf("invalid Agent ID %q accepted", invalid)
		}
	}
	for _, valid := range []string{"a", strings.Repeat("a", 128)} {
		cfg := validConfig(t)
		cfg.Agent.ID = valid
		if err := cfg.Validate(); err != nil {
			t.Fatalf("valid Agent ID length %d rejected: %v", len(valid), err)
		}
	}
}

func TestBearerTokenReadsRotatedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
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

func TestDefaultLoggerUsesBoundedRollingRetention(t *testing.T) {
	logger := Default().Logger
	if logger.RotateSize <= 0 || logger.RotateBackupLimit <= 0 || logger.RotateBackupExpire <= 0 ||
		logger.RotateBackupCompress < 0 || logger.RotateBackupCompress > 9 || logger.RotateBackupExpire > 30*24*time.Hour {
		t.Fatalf("Agent errors would not use bounded rolling logs: %#v", logger)
	}
}
