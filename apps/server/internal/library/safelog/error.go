package safelog

import (
	"fmt"
	"regexp"
	"strings"
)

const redactedValue = "[REDACTED]"

var (
	privateKeyPattern  = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`)
	urlPasswordPattern = regexp.MustCompile(`(?i)(://[^:/\s]+:)[^@\s/]+(@)`)
	bearerPattern      = regexp.MustCompile(`(?i)(\bBearer\s+)[A-Za-z0-9._~+/=-]+`)
	secretFieldPattern = regexp.MustCompile(`(?i)(((?:^|[\s,{;&?])"?(?:password|passwd|pass|authorization|proxy-authorization|access[_-]?key(?:[_-]?(?:id|secret))?|accesskeyid|accesskeysecret|secret(?:access)?key|secret[_-]?(?:id|hash)|secretid|security[_-]?token|session[_-]?token|webidentitytoken|token(?:[_-]?id)?|private[_-]?key(?:pem|ciphertext)?|ciphertext|plaintext|client[_-]?secret|api[_-]?key|account[_-]?key|aes[_-]?key|ak|sk|credential|signature|sig|sas[_-]?token|x[_-]?amz[_-]?(?:credential|signature|security[_-]?token)|x[_-]?goog[_-]?(?:credential|signature))"?)\s*[:=]\s*)(?:"(?:\\.|[^"])*"|'(?:''|[^'])*'|[^\s,;]+)`)
	sqlLiteralPattern  = regexp.MustCompile(`'(?:''|[^'])*'`)
)

// DiagnosticError keeps the original wrapped error chain for server-side
// troubleshooting while removing credential material that must never enter
// logs. Callers must still avoid adding request payloads, ciphertext, or
// decrypted values as separate log fields.
func DiagnosticError(err error) string {
	if err == nil {
		return ""
	}
	return redactCredentials(fmt.Sprintf("%+v", err))
}

// redactCredentials 去掉文本中的私钥、URL 口令、Bearer 令牌、密钥字段值和 SQL 引号字面量。
func redactCredentials(detail string) string {
	detail = strings.ReplaceAll(detail, "\x00", `\x00`)
	detail = privateKeyPattern.ReplaceAllString(detail, "[REDACTED PRIVATE KEY]")
	detail = urlPasswordPattern.ReplaceAllString(detail, `${1}`+redactedValue+`${2}`)
	detail = bearerPattern.ReplaceAllString(detail, `${1}`+redactedValue)
	detail = secretFieldPattern.ReplaceAllString(detail, `${1}`+redactedValue)
	detail = sqlLiteralPattern.ReplaceAllString(detail, redactedValue)
	return detail
}
