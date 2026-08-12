package main

import (
	"os"
	"path/filepath"
	"testing"

	"vogo-agent/internal/config"
)

func TestHealthCheckValidatesCredentialsAndWritableDataDirectory(t *testing.T) {
	cfg := config.Default()
	cfg.Server.URL = "https://scheduler.example.test"
	cfg.Server.BearerToken = "test-token"
	cfg.Agent.ID = "agent-a"
	cfg.Agent.ExecutorGroup = "default"
	cfg.Agent.DataDir = t.TempDir()
	cfg.Handlers.Enabled = []string{"http"}
	if err := healthCheck(cfg); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(cfg.Agent.DataDir, "workspace")); err != nil || !info.IsDir() {
		t.Fatalf("health check did not create default workspace: info=%v err=%v", info, err)
	}
}

func TestHealthCheckRejectsMissingEnabledRuntime(t *testing.T) {
	cfg := config.Default()
	cfg.Server.URL = "https://scheduler.example.test"
	cfg.Server.BearerToken = "test-token"
	cfg.Agent.ID = "agent-a"
	cfg.Agent.DataDir = t.TempDir()
	cfg.Handlers.Enabled = []string{"nodejs"}
	t.Setenv("PATH", t.TempDir())
	if err := healthCheck(cfg); err == nil {
		t.Fatal("health check must reject an enabled handler whose runtime is missing")
	}
}
