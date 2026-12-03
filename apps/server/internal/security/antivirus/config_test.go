package antivirus

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"
)

// useConfig 把启动配置换成 content（JSON），测试结束后恢复。
func useConfig(t *testing.T, content string) {
	t.Helper()
	adapter, err := gcfg.NewAdapterContent(content)
	if err != nil {
		t.Fatal(err)
	}
	previous := g.Cfg().GetAdapter()
	g.Cfg().SetAdapter(adapter)
	t.Cleanup(func() { g.Cfg().SetAdapter(previous) })
}

func antivirusConfig(enabled bool, address string, timeoutSeconds, maxSizeMb int) string {
	return fmt.Sprintf(`{"upload":{"antivirus":{"enabled":%t,"address":%q,"timeoutSeconds":%d,"maxSizeMb":%d}}}`, enabled, address, timeoutSeconds, maxSizeMb)
}

func TestLoadConfigIgnoresOtherSettingsWhenDisabled(t *testing.T) {
	useConfig(t, antivirusConfig(false, "", 0, 0))

	config, err := LoadConfig(context.Background())

	if err != nil || config.Enabled {
		t.Fatalf("disabled scanning must not validate other settings, got %+v err=%v", config, err)
	}
}

func TestLoadConfigUsesDefaultsForMissingTimeoutAndSize(t *testing.T) {
	useConfig(t, `{"upload":{"antivirus":{"enabled":true,"address":"clamav:3310"}}}`)

	config, err := LoadConfig(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if config.Timeout != DefaultTimeoutSeconds*time.Second || config.MaxBytes != DefaultMaxSizeMb*bytesPerMegabyte {
		t.Fatalf("missing settings must fall back to 30s and 100 MB, got %+v", config)
	}
}

func TestLoadConfigRejectsInvalidSettings(t *testing.T) {
	for name, content := range map[string]string{
		"missing address":        antivirusConfig(true, "", 30, 100),
		"address without port":   antivirusConfig(true, "clamav", 30, 100),
		"empty unix socket path": antivirusConfig(true, "unix:", 30, 100),
		"zero timeout":           antivirusConfig(true, "clamav:3310", 0, 100),
		"zero size":              antivirusConfig(true, "clamav:3310", 30, 0),
		"size above upload max":  antivirusConfig(true, "clamav:3310", 30, maxSizeMbLimit+1),
	} {
		t.Run(name, func(t *testing.T) {
			useConfig(t, content)
			if _, err := LoadConfig(context.Background()); err == nil {
				t.Fatal("invalid settings must be rejected")
			}
		})
	}
}

func TestParseAddress(t *testing.T) {
	for address, want := range map[string][2]string{
		"127.0.0.1:3310":             {"tcp", "127.0.0.1:3310"},
		"clamav:3310":                {"tcp", "clamav:3310"},
		"[::1]:3310":                 {"tcp", "[::1]:3310"},
		"unix:/run/clamav/clamd.ctl": {"unix", "/run/clamav/clamd.ctl"},
	} {
		network, target, err := parseAddress(address)
		if err != nil || network != want[0] || target != want[1] {
			t.Fatalf("parseAddress(%q) = %s %s %v, want %v", address, network, target, err, want)
		}
	}
}

func TestStartupCheckNotesDisabledScanningOnlyInProduction(t *testing.T) {
	useConfig(t, antivirusConfig(false, "", 30, 100))

	if _, ok := checkStartup(context.Background(), false); ok {
		t.Fatal("development mode must not log anything when scanning is disabled")
	}
	note, ok := checkStartup(context.Background(), true)
	if !ok || note.warning || !strings.Contains(note.message, "未启用") {
		t.Fatalf("production must note that scanning is disabled, got %+v %v", note, ok)
	}
}

func TestStartupCheckPingsClamdAndOnlyWarnsOnFailure(t *testing.T) {
	pong := startFakeClamd(t, "tcp", "127.0.0.1:0", func(conn net.Conn) {
		if command, err := bufio.NewReader(conn).ReadString(0); err == nil && command == commandPing {
			_, _ = io.WriteString(conn, "PONG\x00")
		}
	})
	useConfig(t, antivirusConfig(true, pong, 5, 100))
	if note, ok := checkStartup(context.Background(), true); !ok || note.warning {
		t.Fatalf("a reachable clamd must not warn, got %+v %v", note, ok)
	}

	useConfig(t, antivirusConfig(true, closedTCPAddress(t), 2, 100))
	if note, ok := checkStartup(context.Background(), true); !ok || !note.warning || !strings.Contains(note.message, "clamd 不可用") {
		t.Fatalf("an unreachable clamd must only warn, got %+v %v", note, ok)
	}

	useConfig(t, antivirusConfig(true, "clamav", 30, 100))
	if note, ok := checkStartup(context.Background(), false); !ok || !note.warning || !strings.Contains(note.message, "配置无效") {
		t.Fatalf("invalid settings must only warn, got %+v %v", note, ok)
	}
}
