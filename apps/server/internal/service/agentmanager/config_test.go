package agentmanager

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"
)

// useAgentManagerConfig 把默认配置换成只含 agentManager 段的配置，测试结束后恢复原配置。
func useAgentManagerConfig(t *testing.T, agentManager map[string]any) {
	t.Helper()
	content, err := json.Marshal(map[string]any{"agentManager": agentManager})
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := gcfg.NewAdapterContent(string(content))
	if err != nil {
		t.Fatal(err)
	}
	previous := g.Cfg().GetAdapter()
	g.Cfg().SetAdapter(adapter)
	t.Cleanup(func() { g.Cfg().SetAdapter(previous) })
}

func TestAgentManagerConfigFileValuesAndFailClosedValidation(t *testing.T) {
	useAgentManagerConfig(t, map[string]any{
		"enabled": true,
		"address": "127.0.0.1:9443",
		"tls":     map[string]any{"certFile": "/missing/server.crt", "keyFile": "/missing/server.key"},
	})

	config, err := loadConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !config.Enabled || config.Address != "127.0.0.1:9443" || config.CertFile != "/missing/server.crt" ||
		config.KeyFile != "/missing/server.key" {
		t.Fatalf("config file values were ignored: %#v", config)
	}
	if _, err = loadMutualTLSConfig(config); err == nil {
		t.Fatal("enabled Agent Manager must fail closed when certificates are missing")
	}
}

func TestDisabledAgentManagerDoesNotRequireCertificates(t *testing.T) {
	useAgentManagerConfig(t, map[string]any{"enabled": false})
	config, err := loadConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if config.Enabled {
		t.Fatalf("disabled config value was ignored: %#v", config)
	}
	service := New()
	if err = service.Start(context.Background()); err != nil {
		t.Fatalf("disabled Agent Manager must not require TLS files: %v", err)
	}
}
