package notification

import (
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/smtp"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"vogo/internal/library/safelog"
)

func TestSMTPDeliveryOutcomes(t *testing.T) {
	for _, outcome := range []string{"sent", "reject", "lost-ack"} {
		t.Run(outcome, func(t *testing.T) {
			local, remote := net.Pipe()
			defer local.Close()
			_ = local.SetDeadline(time.Now().Add(5 * time.Second))
			done := make(chan error, 1)
			go func() {
				defer remote.Close()
				conn := textproto.NewConn(remote)
				if err := conn.PrintfLine("220 smtp.fixture ESMTP"); err != nil {
					done <- err
					return
				}
				for {
					line, err := conn.ReadLine()
					if err != nil {
						done <- err
						return
					}
					switch {
					case strings.HasPrefix(line, "EHLO"), strings.HasPrefix(line, "HELO"), strings.HasPrefix(line, "MAIL FROM:"):
						err = conn.PrintfLine("250 OK")
					case strings.HasPrefix(line, "RCPT TO:"):
						if outcome == "reject" {
							err = conn.PrintfLine("550 recipient refused")
							done <- err
							return
						}
						err = conn.PrintfLine("250 OK")
					case line == "DATA":
						if err = conn.PrintfLine("354 send body"); err == nil {
							var body []byte
							body, err = io.ReadAll(conn.DotReader())
							if err == nil && !strings.Contains(string(body), base64.StdEncoding.EncodeToString([]byte("邮件正文"))) {
								err = fmt.Errorf("message body missing")
							}
							if err == nil && outcome == "lost-ack" {
								done <- nil
								return
							}
							if err == nil {
								err = conn.PrintfLine("250 queued")
							}
						}
					case line == "QUIT":
						done <- conn.PrintfLine("221 bye")
						return
					default:
						err = fmt.Errorf("unexpected SMTP command")
					}
					if err != nil {
						done <- err
						return
					}
				}
			}()
			client, err := smtp.NewClient(local, "smtp.fixture")
			if err != nil {
				t.Fatal(err)
			}
			err = deliverSMTP(client, SMTPConfig{Host: "smtp.fixture", From: "notice@example.invalid"}, "recipient@example.invalid", "测试标题", "邮件正文")
			_ = client.Close()
			if outcome == "sent" && err != nil {
				t.Fatal(err)
			}
			if outcome != "sent" && err == nil {
				t.Fatal("delivery failure reported as success")
			}
			if IsUncertainDelivery(err) != (outcome == "lost-ack") {
				t.Fatalf("wrong uncertainty classification: %v", err)
			}
			// 失败原因写进投递记录时存编码（safelog.PublicMessage），读出时按查看人的语言渲染。
			wantKey := map[string]string{"reject": "notification.smtp_recipient_rejected", "lost-ack": "notification.smtp_submit_unconfirmed"}[outcome]
			if stored := safelog.PublicMessage(err, 255); stored.Key != wantKey {
				t.Fatalf("stored reason = %#v, want key %q", stored, wantKey)
			}
			if serverErr := <-done; serverErr != nil {
				t.Fatal(serverErr)
			}
		})
	}
}
