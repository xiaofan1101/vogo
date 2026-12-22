package notification

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/smtp"
	"strings"
	"testing"
	"time"

	"vogo/internal/library/outboundhttp"
	"vogo/internal/library/safelog"
)

// scriptedSMTP 按命令前缀回复，没有列出的回 250；回复为空时直接断开连接。
func scriptedSMTP(remote net.Conn, replies map[string]string) {
	defer remote.Close()
	reader := bufio.NewReader(remote)
	if _, err := io.WriteString(remote, "220 smtp.fixture ESMTP\r\n"); err != nil {
		return
	}
	inBody := false
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		command := strings.TrimSpace(line)
		if inBody {
			if command != "." {
				continue
			}
			inBody, command = false, "BODY"
		}
		reply := "250 OK"
		for prefix, scripted := range replies {
			if strings.HasPrefix(command, prefix) {
				reply = scripted
			}
		}
		if command == "DATA" && reply == "250 OK" {
			inBody, reply = true, "354 send body"
		}
		if reply == "" {
			return
		}
		if _, err = io.WriteString(remote, reply+"\r\n"); err != nil {
			return
		}
	}
}

func TestSMTPFailureClassification(t *testing.T) {
	for name, test := range map[string]struct {
		replies              map[string]string
		key                  string
		temporary, uncertain bool
	}{
		"收件人稍后再试":  {map[string]string{"RCPT": "450 mailbox busy at 10.1.2.3"}, "notification.smtp_recipient_rejected", true, false},
		"收件人被拒":    {map[string]string{"RCPT": "550 no such user"}, "notification.smtp_recipient_rejected", false, false},
		"发件人稍后再试":  {map[string]string{"MAIL": "421 too many connections"}, "notification.smtp_sender_rejected", true, false},
		"提交前断开":    {map[string]string{"RCPT": ""}, "notification.smtp_recipient_rejected", true, false},
		"正文被拒":     {map[string]string{"BODY": "554 rejected as spam"}, "notification.smtp_message_rejected", false, false},
		"正文稍后再试":   {map[string]string{"BODY": "452 insufficient storage"}, "notification.smtp_message_rejected", true, false},
		"提交后没等到回复": {map[string]string{"BODY": ""}, "notification.smtp_submit_unconfirmed", false, true},
	} {
		t.Run(name, func(t *testing.T) {
			local, remote := net.Pipe()
			defer local.Close()
			_ = local.SetDeadline(time.Now().Add(5 * time.Second))
			go scriptedSMTP(remote, test.replies)
			client, err := smtp.NewClient(local, "smtp.fixture")
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			err = deliverSMTP(client, SMTPConfig{Host: "smtp.fixture", From: "notice@example.invalid"}, "recipient@example.invalid", "标题", "正文")
			assertFailure(t, err, test.key, test.temporary, test.uncertain)
			if strings.Contains(err.Error(), "10.1.2.3") {
				t.Fatalf("the server's reply leaked into the reason: %v", err)
			}
		})
	}
}

func assertFailure(t *testing.T, err error, key string, temporary, uncertain bool) {
	t.Helper()
	if reason := safelog.PublicMessage(err, 200); reason.Key != key {
		t.Fatalf("reason = %#v, want %s (%v)", reason, key, err)
	}
	if IsTemporaryDelivery(err) != temporary || IsUncertainDelivery(err) != uncertain {
		t.Fatalf("temporary=%v uncertain=%v, want %v %v", IsTemporaryDelivery(err), IsUncertainDelivery(err), temporary, uncertain)
	}
}

func policyResolvingTo(t *testing.T, address string, lookupErr error) outboundhttp.Policy {
	t.Helper()
	policy, err := outboundhttp.NewPolicyWithResolver(nil, nil, func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP(address)}}, lookupErr
	})
	if err != nil {
		t.Fatal(err)
	}
	return policy
}

func TestSMTPConnectionFailures(t *testing.T) {
	config := SMTPConfig{Host: "smtp.example", Port: 587, From: "notice@example.invalid", TLSMode: "starttls"}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		if remote, err := listener.Accept(); err == nil {
			scriptedSMTP(remote, map[string]string{"EHLO": ""})
		}
	}()
	hangUp := func(ctx context.Context, network, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, network, listener.Addr().String())
	}
	noStartTLS := func(context.Context, string, string) (net.Conn, error) {
		local, remote := net.Pipe()
		go scriptedSMTP(remote, nil)
		return local, nil
	}
	for name, test := range map[string]struct {
		dial      func(context.Context, string, string) (net.Conn, error)
		key       string
		temporary bool
	}{
		"域名解析失败":       {policyResolvingTo(t, "", errors.New("no such host")).DialContext, "notification.smtp_connect_failed", true},
		"被出站策略拦下":      {policyResolvingTo(t, "10.0.0.1", nil).DialContext, "notification.smtp_address_blocked", false},
		"问候时断开":        {hangUp, "notification.smtp_session_failed", true},
		"不支持 STARTTLS": {noStartTLS, "notification.smtp_starttls_unsupported", false},
	} {
		t.Run(name, func(t *testing.T) {
			err := sendEmail(context.Background(), config, "recipient@example.invalid", "标题", "正文", test.dial)
			assertFailure(t, err, test.key, test.temporary, false)
		})
	}
}

type timeoutError struct{}

func (timeoutError) Error() string   { return "timeout with secret" }
func (timeoutError) Timeout() bool   { return true }
func (timeoutError) Temporary() bool { return true }

func TestEventWebhookFailureReasons(t *testing.T) {
	webhook := EventWebhook{Endpoint: "https://receiver.example/hook", Token: "fixture-token"}
	answer := func(code int, err error) *http.Client {
		return &http.Client{Transport: eventRoundTrip(func(*http.Request) (*http.Response, error) {
			if err != nil {
				return nil, err
			}
			return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader("secret reply")), Header: http.Header{}}, nil
		})}
	}
	for name, test := range map[string]struct {
		client    *http.Client
		status    string
		key       string
		code      any
		temporary bool
	}{
		"域名解析失败":  {outboundhttp.NewClient(policyResolvingTo(t, "", errors.New("no such host")), time.Second), "failed", "notification.webhook_unreachable", nil, true},
		"被出站策略拦下": {outboundhttp.NewClient(policyResolvingTo(t, "10.0.0.1", nil), time.Second), "failed", "notification.webhook_unsafe", nil, false},
		"接收方拒绝":   {answer(403, nil), "failed", "notification.webhook_rejected", 403, false},
		"请求太频繁":   {answer(429, nil), "failed", "notification.webhook_rejected", 429, true},
		"接收方出错":   {answer(502, nil), "unknown", "notification.webhook_status_unconfirmed", 502, false},
		"发出后超时":   {answer(0, timeoutError{}), "unknown", "notification.webhook_timeout", nil, false},
		"发出后断开":   {answer(0, errors.New("reset with secret")), "unknown", "notification.webhook_disconnected", nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			status, err := sendEvent(context.Background(), test.client, webhook, "notification-1-1", "标题", "正文", time.Now())
			if status != test.status {
				t.Fatalf("status = %s, want %s (%v)", status, test.status, err)
			}
			reason := safelog.PublicMessage(err, 200)
			if reason.Key != test.key || reason.Params["status"] != test.code {
				t.Fatalf("reason = %#v, want %s %v", reason, test.key, test.code)
			}
			if IsTemporaryDelivery(err) != test.temporary {
				t.Fatalf("temporary = %v", IsTemporaryDelivery(err))
			}
			for _, leaked := range []string{"secret", "receiver.example", "fixture"} {
				if strings.Contains(err.Error(), leaked) {
					t.Fatalf("the reason leaks %q: %v", leaked, err)
				}
			}
		})
	}
}
