package antivirus

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func enabledSettings(address string, timeoutSeconds, maxSizeMb int64) Settings {
	return Settings{Enabled: true, Address: address, TimeoutSeconds: timeoutSeconds, MaxSizeMb: maxSizeMb}
}

// 后台没有保存过时扫描关闭，地址、超时和上限取默认值。
func TestDefaultSettingsKeepScanningOff(t *testing.T) {
	got := DefaultSettings()

	if got != (Settings{Address: DefaultAddress, TimeoutSeconds: DefaultTimeoutSeconds, MaxSizeMb: DefaultMaxSizeMb}) {
		t.Fatalf("DefaultSettings() = %+v", got)
	}
	if config, err := NewConfig(got); err != nil || config.Enabled {
		t.Fatalf("默认设置不扫描, got %+v err=%v", config, err)
	}
}

func TestNewConfigIgnoresOtherSettingsWhenDisabled(t *testing.T) {
	config, err := NewConfig(Settings{})

	if err != nil || config.Enabled {
		t.Fatalf("disabled scanning must not validate other settings, got %+v err=%v", config, err)
	}
}

func TestNewConfigConvertsEnabledSettings(t *testing.T) {
	config, err := NewConfig(enabledSettings("clamav:3310", 30, 100))

	if err != nil {
		t.Fatal(err)
	}
	if !config.Enabled || config.Address != "clamav:3310" || config.Timeout != 30*time.Second || config.MaxBytes != 100*bytesPerMegabyte {
		t.Fatalf("NewConfig() = %+v", config)
	}
}

func TestNewConfigRejectsInvalidSettings(t *testing.T) {
	for name, settings := range map[string]Settings{
		"missing address":        enabledSettings("", 30, 100),
		"address without port":   enabledSettings("clamav", 30, 100),
		"empty unix socket path": enabledSettings("unix:", 30, 100),
		"zero timeout":           enabledSettings("clamav:3310", 0, 100),
		"timeout above limit":    enabledSettings("clamav:3310", MaxTimeoutSeconds+1, 100),
		"zero size":              enabledSettings("clamav:3310", 30, 0),
		"size above upload max":  enabledSettings("clamav:3310", 30, MaxSizeMbLimit+1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := NewConfig(settings); err == nil {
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
	if _, ok := checkStartup(context.Background(), Config{}, nil, false); ok {
		t.Fatal("development mode must not log anything when scanning is disabled")
	}
	note, ok := checkStartup(context.Background(), Config{}, nil, true)
	if !ok || note.warning || !strings.Contains(note.message, "未开启") {
		t.Fatalf("production must note that scanning is disabled, got %+v %v", note, ok)
	}
}

func TestStartupCheckPingsClamdAndOnlyWarnsOnFailure(t *testing.T) {
	pong := startFakeClamd(t, "tcp", "127.0.0.1:0", func(conn net.Conn) {
		if command, err := bufio.NewReader(conn).ReadString(0); err == nil && command == commandPing {
			_, _ = io.WriteString(conn, "PONG\x00")
		}
	})
	reachable, err := NewConfig(enabledSettings(pong, 5, 100))
	if err != nil {
		t.Fatal(err)
	}
	if note, ok := checkStartup(context.Background(), reachable, nil, true); !ok || note.warning {
		t.Fatalf("a reachable clamd must not warn, got %+v %v", note, ok)
	}

	unreachable, err := NewConfig(enabledSettings(closedTCPAddress(t), 2, 100))
	if err != nil {
		t.Fatal(err)
	}
	if note, ok := checkStartup(context.Background(), unreachable, nil, true); !ok || !note.warning || !strings.Contains(note.message, "clamd 不可用") {
		t.Fatalf("an unreachable clamd must only warn, got %+v %v", note, ok)
	}

	if note, ok := checkStartup(context.Background(), Config{}, errors.New("读取系统配置失败"), false); !ok || !note.warning || !strings.Contains(note.message, "配置无效") {
		t.Fatalf("a settings error must only warn, got %+v %v", note, ok)
	}
}
