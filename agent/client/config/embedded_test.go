package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
)

type baseConfiguration struct {
	Server ServerConfig `json:"server"`
	Logger LoggerConfig `json:"logger"`
}

func TestDecodeBaseOverlaysTheEmbeddedSettingsOnDefaults(t *testing.T) {
	target := baseConfiguration{Server: DefaultServer(), Logger: DefaultLogger()}
	embedded := Embedded{Base: []byte("server:\n  url: wss://agents.example.test:8443\n  pingInterval: 15s\n  tls:\n    serverName: agents.example.test\n")}
	if _, err := embedded.DecodeBase(t.Context(), &target); err != nil {
		t.Fatal(err)
	}
	want := DefaultServer()
	want.URL, want.PingInterval, want.TLS.ServerName = "wss://agents.example.test:8443", 15_000_000_000, "agents.example.test"
	if target.Server.URL != want.URL || target.Server.PingInterval != want.PingInterval ||
		target.Server.TLS.ServerName != want.TLS.ServerName || target.Server.PongTimeout != want.PongTimeout {
		t.Fatalf("server=%#v want=%#v", target.Server, want)
	}
	if target.Logger != DefaultLogger() {
		t.Fatalf("settings missing from the base lost their defaults: %#v", target.Logger)
	}
}

func TestDecodeBaseRejectsInstallationSpecificSettings(t *testing.T) {
	for _, key := range forbiddenBaseKeys {
		t.Run(key, func(t *testing.T) {
			var base strings.Builder
			for depth, segment := range strings.Split(key, ".") {
				base.WriteString("\n" + strings.Repeat("  ", depth) + segment + ":")
			}
			base.WriteString(" must-not-be-embedded\n")
			var target baseConfiguration
			_, err := Embedded{Base: []byte(base.String())}.DecodeBase(t.Context(), &target)
			if err == nil || !strings.Contains(err.Error(), key) {
				t.Fatalf("%s was accepted in the shared base configuration: %v", key, err)
			}
		})
	}
}

func TestConfigureGoFrameWritesLogsToTheDataDirectory(t *testing.T) {
	previousAdapter, previousLogger := g.Cfg().GetAdapter(), g.Log().GetConfig()
	t.Cleanup(func() {
		g.Cfg().SetAdapter(previousAdapter)
		if err := g.Log().SetConfig(previousLogger); err != nil {
			t.Error(err)
		}
	})
	var target baseConfiguration
	adapter, err := Embedded{Base: []byte("server:\n  url: wss://agents.example.test\n")}.DecodeBase(t.Context(), &target)
	if err != nil {
		t.Fatal(err)
	}
	logger := DefaultLogger()
	logger.Path = filepath.Join(t.TempDir(), "logs")
	if err = ConfigureGoFrame(adapter, logger); err != nil {
		t.Fatal(err)
	}
	g.Log().Info(t.Context(), "started")
	if entries, err := os.ReadDir(logger.Path); err != nil || len(entries) == 0 {
		t.Fatalf("no log file was written to the data directory: %v", err)
	}
	if got := g.Log().GetConfig(); got.RotateSize != logger.RotateSize || got.RotateBackupLimit != logger.RotateBackupLimit {
		t.Fatalf("rolling limits were not applied: %#v", got)
	}
}
