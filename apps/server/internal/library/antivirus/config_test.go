package antivirus

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"regexp"
	"strings"
	"testing"
	"time"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/safelog"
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

var hanPattern = regexp.MustCompile(`\p{Han}`)

// 设置校验的报错按编码创建：保存配置时原样返回，页面按请求语言显示。
func TestConfigErrorsAreKeyedForTheRequestLanguage(t *testing.T) {
	for _, tc := range []struct {
		settings Settings
		key      string
		english  string
	}{
		{enabledSettings("clamav:3310", 0, 100), "antivirus.timeout_out_of_range", "The virus scan timeout must be between 1 and 300 seconds."},
		{enabledSettings("clamav:3310", 30, MaxSizeMbLimit+1), "antivirus.max_size_out_of_range", "The virus scan file size limit must be between 1 and 5120 MB."},
		{enabledSettings("unix: ", 30, 100), "antivirus.unix_socket_path_required", "Enter the unix socket path in the clamd address."},
		{enabledSettings("clamav", 30, 100), "antivirus.address_invalid", "The clamd address must be host:port or unix:/path/clamd.ctl."},
	} {
		_, err := NewConfig(tc.settings)
		message, ok := inputerror.Message(err)
		if !ok || message.Key != tc.key {
			t.Fatalf("NewConfig(%+v) = %v, want the keyed error %s", tc.settings, err, tc.key)
		}
		if got := i18n.Text(i18n.EnUS, message.Key, message.Params); got != tc.english {
			t.Errorf("%s English = %q, want %q", tc.key, got, tc.english)
		}
	}
}

// 测试连接失败的报错按编码创建，仍是 ErrUnavailable，底层的系统报错仍可取到；转成待翻译的文字后英文界面不出现中文。
func TestPingFailuresAreKeyedAndStillUnavailable(t *testing.T) {
	address := closedTCPAddress(t)
	err := newTestClamd(t, address, 2*time.Second).Ping(context.Background())
	var opErr *net.OpError
	message, ok := inputerror.Message(err)
	if !errors.Is(err, ErrUnavailable) || !errors.As(err, &opErr) || !ok || message.Key != "antivirus.connect_failed" {
		t.Fatalf("Ping() = %v, want a keyed unavailable error wrapping the dial error", err)
	}
	public := safelog.PublicMessage(err, 500)
	english := i18n.Text(i18n.EnUS, public.Key, public.Params)
	if !strings.HasPrefix(english, "Failed to connect to clamd: dial tcp "+address) || hanPattern.MatchString(english) {
		t.Fatalf("English = %q", english)
	}

	wrong := startFakeClamd(t, "tcp", "127.0.0.1:0", func(conn net.Conn) {
		_, _ = io.WriteString(conn, "UNKNOWN COMMAND\x00")
	})
	err = newTestClamd(t, wrong, 5*time.Second).Ping(context.Background())
	message, ok = inputerror.Message(err)
	if !errors.Is(err, ErrUnavailable) || !ok || message.Key != "antivirus.ping_reply_unexpected" {
		t.Fatalf("Ping() = %v, want a keyed unexpected reply error", err)
	}
	if got := i18n.Text(i18n.EnUS, message.Key, message.Params); got != `clamd did not reply PONG to PING: "UNKNOWN COMMAND"` {
		t.Fatalf("English = %q", got)
	}
}
