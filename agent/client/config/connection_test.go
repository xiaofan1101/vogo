package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// validServer 返回一份能通过 Validate 的连接配置，各测试只改要验证的那一项。
func validServer(t *testing.T) ServerConfig {
	t.Helper()
	server := DefaultServer().WithCredentialsIn(t.TempDir())
	server.URL = "wss://scheduler.example.test"
	server.TLS.CAPEM = []byte("root")
	if err := server.Validate(); err != nil {
		t.Fatalf("baseline connection must be valid: %v", err)
	}
	return server
}

func TestServerValidateRejectsUnsafeConnections(t *testing.T) {
	for name, mutate := range map[string]func(*ServerConfig){
		"plaintext gateway":       func(c *ServerConfig) { c.URL = "ws://scheduler.example.test" },
		"relative gateway":        func(c *ServerConfig) { c.URL = "scheduler.example.test" },
		"missing trust root":      func(c *ServerConfig) { c.TLS.CAPEM = nil },
		"missing client cert":     func(c *ServerConfig) { c.TLS.CertFile = "" },
		"two token sources":       func(c *ServerConfig) { c.BearerToken = "inline" },
		"reconnect range":         func(c *ServerConfig) { c.ReconnectMax = c.ReconnectMin / 2 },
		"pong before ping":        func(c *ServerConfig) { c.PongTimeout = c.PingInterval },
		"unbounded message bytes": func(c *ServerConfig) { c.MaxMessageBytes = 0 },
	} {
		t.Run(name, func(t *testing.T) {
			server := validServer(t)
			mutate(&server)
			if err := server.Validate(); err == nil {
				t.Fatal("an unsafe connection was accepted")
			}
		})
	}
}

func TestBearerTokenReadsRotatedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte("first\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	provider := ServerConfig{BearerTokenFile: path}.TokenProvider()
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
	logger := DefaultLogger()
	if logger.RotateSize <= 0 || logger.RotateBackupLimit <= 0 || logger.RotateBackupExpire <= 0 ||
		logger.RotateBackupCompress < 0 || logger.RotateBackupCompress > 9 || logger.RotateBackupExpire > 30*24*time.Hour {
		t.Fatalf("Agent errors would not use bounded rolling logs: %#v", logger)
	}
}
