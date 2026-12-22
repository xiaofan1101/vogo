package notification

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// encodedLineChars 是 base64 正文每行的字符数，RFC 2045 规定的上限。
	encodedLineChars = 76
	// plainSubjectMaxChars 是标题原样写出时的上限：加上「Subject: 」不超过一行 78 个字符（RFC 5322 的建议值）。
	plainSubjectMaxChars = 69
	// subjectWordBytes 是标题每个编码字装的原文字节数：39 字节编成 52 个字符，加上「=?UTF-8?B?」「?=」和「Subject: 」
	// 共 73 个字符，不超过 RFC 2047 规定的一行 76 个字符。
	subjectWordBytes = 39
)

// EmailMessage 是一封纯文本邮件。
type EmailMessage struct {
	From    string
	To      string
	Subject string
	Content string
	// ID 是 Message-ID，不含尖括号；留空时随机生成。
	ID string
}

// Encode 生成符合 RFC 5322 的原始报文。正文用 base64、标题按编码字折行：SMTP 一行最多 998 字节，
// 中文一段不换行的正文或较长的标题原样写出就会超过，会被一些邮件服务器拒收或截断。
func (m EmailMessage) Encode(now time.Time) []byte {
	id := m.ID
	if id == "" {
		_, domain, _ := strings.Cut(m.From, "@")
		id = rand.Text() + "@" + domain
	}
	var message bytes.Buffer
	for _, header := range [][2]string{
		{"From", m.From},
		{"To", m.To},
		{"Subject", encodeSubject(m.Subject)},
		{"Date", now.Format(time.RFC1123Z)},
		{"Message-ID", "<" + id + ">"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=UTF-8"},
		{"Content-Transfer-Encoding", "base64"},
	} {
		message.WriteString(header[0] + ": " + header[1] + "\r\n")
	}
	message.WriteString("\r\n")
	// 文本的换行在编码前统一成 CRLF（RFC 2045）。
	content := strings.ReplaceAll(strings.ReplaceAll(m.Content, "\r\n", "\n"), "\n", "\r\n")
	encoded := base64.StdEncoding.EncodeToString([]byte(content))
	for len(encoded) > 0 {
		size := min(len(encoded), encodedLineChars)
		message.WriteString(encoded[:size] + "\r\n")
		encoded = encoded[size:]
	}
	return message.Bytes()
}

// encodeSubject 返回标题头的内容。短的英文标题原样写出，其余编成一个或多个编码字，每行一个。
// 标题里的换行也会被编码，不会多出邮件头。
func encodeSubject(subject string) string {
	if len(subject) <= plainSubjectMaxChars && !strings.Contains(subject, "=?") && isPrintableASCII(subject) {
		return subject
	}
	subject = strings.ToValidUTF8(subject, string(utf8.RuneError))
	var words []string
	for len(subject) > 0 {
		size := min(len(subject), subjectWordBytes)
		// 一个字符不能拆到两个编码字里。
		for size < len(subject) && !utf8.RuneStart(subject[size]) {
			size--
		}
		words = append(words, "=?UTF-8?B?"+base64.StdEncoding.EncodeToString([]byte(subject[:size]))+"?=")
		subject = subject[size:]
	}
	return strings.Join(words, "\r\n ")
}

func isPrintableASCII(text string) bool {
	for _, char := range []byte(text) {
		if char < ' ' || char > '~' {
			return false
		}
	}
	return true
}
