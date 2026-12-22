package notification

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

const (
	// smtpMaxLineBytes 是 RFC 5321 规定的单行上限（不含行尾的 CRLF）。
	smtpMaxLineBytes = 998
	// encodedHeaderMaxLineBytes 是 RFC 2047 对含编码字的标题行规定的上限。
	encodedHeaderMaxLineBytes = 76
)

// receiveRawMail 用真实的 SMTP 会话发一封邮件，返回服务器在 DATA 阶段收到的原始字节（只去掉结尾的点行）。
func receiveRawMail(t *testing.T, subject, content string) []byte {
	t.Helper()
	local, remote := net.Pipe()
	defer local.Close()
	_ = local.SetDeadline(time.Now().Add(5 * time.Second))
	received := make(chan []byte, 1)
	go func() {
		defer remote.Close()
		reader := bufio.NewReader(remote)
		reply := func(line string) { _, _ = io.WriteString(remote, line+"\r\n") }
		reply("220 smtp.fixture ESMTP")
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			switch {
			case strings.HasPrefix(line, "DATA"):
				reply("354 send body")
				var raw bytes.Buffer
				for {
					data, err := reader.ReadBytes('\n')
					if err != nil {
						return
					}
					if string(data) == ".\r\n" {
						break
					}
					raw.Write(data)
				}
				received <- raw.Bytes()
				reply("250 queued")
			case strings.HasPrefix(line, "QUIT"):
				reply("221 bye")
				return
			default:
				reply("250 OK")
			}
		}
	}()
	client, err := smtp.NewClient(local, "smtp.fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if err := deliverSMTP(client, SMTPConfig{Host: "smtp.fixture", From: "notice@example.invalid"}, "recipient@example.invalid", subject, content); err != nil {
		t.Fatal(err)
	}
	return <-received
}

func TestEmailMessageStaysWithinLineLimitsAndRestoresText(t *testing.T) {
	cases := map[string]struct{ subject, content string }{
		"长标题和长段落": {strings.Repeat("标", 128), strings.Repeat("这是一段没有换行的公告正文。", 500)},
		"英文和换行":   {"Password reset", "first line\nsecond line\n\n.starts with a dot\n"},
		"长英文标题":   {strings.Repeat("maintenance window ", 80), strings.Repeat("a", 5000)},
		"四字节字符":   {strings.Repeat("🎉通知", 40), strings.Repeat("🎉", 2000)},
		"像编码字的标题": {"=?UTF-8?B?5L2g?= literal", "正文"},
		"标题带换行":   {"第一行\r\nBcc: other@example.invalid", "正文"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			raw := receiveRawMail(t, test.subject, test.content)

			head, _, found := bytes.Cut(raw, []byte("\r\n\r\n"))
			if !found {
				t.Fatal("message has no blank line between the headers and the body")
			}
			for _, line := range strings.Split(strings.TrimSuffix(string(raw), "\r\n"), "\r\n") {
				if len(line) > smtpMaxLineBytes || strings.ContainsAny(line, "\r\n") {
					t.Fatalf("line of %d bytes breaks the SMTP line rules", len(line))
				}
			}
			for _, line := range strings.Split(string(head), "\r\n") {
				if strings.Contains(line, "=?UTF-8?") && len(line) > encodedHeaderMaxLineBytes {
					t.Fatalf("encoded header line has %d bytes: %s", len(line), line)
				}
			}
			message, err := mail.ReadMessage(bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			if message.Header.Get("Bcc") != "" {
				t.Fatal("the subject injected a header")
			}
			subject, err := new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject"))
			if err != nil || subject != test.subject {
				t.Fatalf("subject = %q (%v), want %q", subject, err, test.subject)
			}
			if encoding := message.Header.Get("Content-Transfer-Encoding"); encoding != "base64" {
				t.Fatalf("Content-Transfer-Encoding = %q", encoding)
			}
			body, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, message.Body))
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.ReplaceAll(string(body), "\r\n", "\n"); got != test.content {
				t.Fatalf("content differs after decoding: %d bytes, want %d", len(got), len(test.content))
			}
		})
	}
}

func TestEmailMessageCarriesDateAndUniqueMessageID(t *testing.T) {
	ids := map[string]bool{}
	for range 2 {
		reader := textproto.NewReader(bufio.NewReader(bytes.NewReader(receiveRawMail(t, "标题", "正文"))))
		header, err := reader.ReadMIMEHeader()
		if err != nil {
			t.Fatal(err)
		}
		sentAt, err := mail.ParseDate(header.Get("Date"))
		if err != nil || time.Since(sentAt).Abs() > time.Minute {
			t.Fatalf("Date = %q (%v)", header.Get("Date"), err)
		}
		id := header.Get("Message-Id")
		if !strings.HasPrefix(id, "<") || !strings.HasSuffix(id, "@example.invalid>") {
			t.Fatalf("Message-ID = %q", id)
		}
		ids[id] = true
	}
	if len(ids) != 2 {
		t.Fatal("two messages share one Message-ID")
	}
}
