package safelog

import (
	"net/url"
	"strings"
)

// RedactedPayloadValue 是操作日志（请求参数、变更前后）里被脱敏的值。
const RedactedPayloadValue = "***"

// RedactPayload 返回脱敏后的 JSON 值副本，不修改入参：命中敏感键名的值、带签名或令牌参数的链接
// 替换为 RedactedPayloadValue，嵌套对象和数组逐层处理。extraSensitive 判断模块专有的敏感键，
// 入参是 NormalizeKey 处理后的键名，可为 nil。
func RedactPayload(value any, extraSensitive func(normalizedKey string) bool) any {
	switch data := value.(type) {
	case map[string]any:
		redacted := make(map[string]any, len(data))
		for key, item := range data {
			normalized := NormalizeKey(key)
			if IsSensitivePayloadKey(normalized) || (extraSensitive != nil && extraSensitive(normalized)) || IsSignedURLValue(item) {
				redacted[key] = RedactedPayloadValue
				continue
			}
			redacted[key] = RedactPayload(item, extraSensitive)
		}
		return redacted
	case []any:
		redacted := make([]any, len(data))
		for index, item := range data {
			if IsSignedURLValue(item) {
				redacted[index] = RedactedPayloadValue
				continue
			}
			redacted[index] = RedactPayload(item, extraSensitive)
		}
		return redacted
	default:
		return value
	}
}

// NormalizeKey 把键名转成小写并去掉 _ 和 -，client_secret、clientSecret、client-secret 视为同一个键。
func NormalizeKey(key string) string {
	return strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(key, "_", ""), "-", ""))
}

// IsSensitivePayloadKey 判断任何模块都不能记录原值的键，入参是 NormalizeKey 处理后的键名。
func IsSensitivePayloadKey(normalizedKey string) bool {
	privateKey := (normalizedKey == "privatekeypem" || strings.HasSuffix(normalizedKey, "privatekey")) &&
		!strings.HasSuffix(normalizedKey, "configured")
	return strings.Contains(normalizedKey, "password") ||
		strings.Contains(normalizedKey, "token") ||
		(strings.Contains(normalizedKey, "secret") && normalizedKey != "issecret") ||
		privateKey ||
		isAlertReceiverKey(normalizedKey) ||
		normalizedKey == "apiv3key" || normalizedKey == "samlresponse" || normalizedKey == "relaystate"
}

// isAlertReceiverKey 告警接收人可能是自带凭据的 Webhook 地址（监控告警、任务中心告警都用 receiver/receivers），
// 业务侧加密保存，日志在任何路径都不保留。
func isAlertReceiverKey(normalizedKey string) bool {
	return normalizedKey == "receiver" || normalizedKey == "receivers" || strings.Contains(normalizedKey, "webhook")
}

// IsSignedURLValue 识别带签名或令牌参数的链接；这类链接在有效期内可免登录访问文件。
func IsSignedURLValue(value any) bool {
	text, ok := value.(string)
	if !ok || !strings.Contains(text, "?") {
		return false
	}
	parsed, err := url.Parse(text)
	if err != nil {
		return false
	}
	for key := range parsed.Query() {
		normalized := NormalizeKey(key)
		if strings.Contains(normalized, "token") || strings.Contains(normalized, "signature") ||
			strings.Contains(normalized, "credential") || strings.Contains(normalized, "secret") || normalized == "sig" {
			return true
		}
	}
	return false
}
