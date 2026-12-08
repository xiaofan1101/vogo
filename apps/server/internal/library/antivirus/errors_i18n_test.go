package antivirus

import (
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
