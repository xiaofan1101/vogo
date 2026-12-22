package botplatform

import (
	"strings"
	"time"
	"unicode/utf8"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

// Message 是一条文字消息。内容里可能有用户填写的文字，一律当普通文字发，不解析 Markdown、链接和 @。
type Message struct {
	Title   string
	Content string
	// OccurredAt 是事件发生的时间，写在正文末尾；排队晚到时能看出是什么时候的事，也让两次不同的消息内容不同。
	OccurredAt time.Time
}

// 各平台一条消息的长度上限，单位字节（Telegram 是字符）。
const (
	weComTextLimit    = 2048
	webhookTextLimit  = 20000
	dingTalkTextLimit = 15000
	feishuTextLimit   = 30000
	telegramTextLimit = 4096
	// payloadReserve 是 JSON 转义和外层字段的余量，平台按整个消息体计算长度。
	payloadReserve = 1000
)

func textLimit(platform, kind string) int {
	switch {
	case platform == WeCom:
		return weComTextLimit
	case platform == Telegram:
		return telegramTextLimit
	case kind == TargetWebhook:
		return webhookTextLimit - payloadReserve
	case platform == DingTalk:
		return dingTalkTextLimit - payloadReserve
	default:
		return feishuTextLimit - payloadReserve
	}
}

// textLength 按平台的计算方式返回长度。
func textLength(platform, text string) int {
	if platform == Telegram {
		return utf8.RuneCountInString(text)
	}
	return len(text)
}

// plainText 让平台把内容当普通文字：企业微信的文本会识别 <a>、<@用户>，把尖括号换成全角。
func plainText(platform, text string) string {
	if platform == WeCom {
		return strings.ReplaceAll(text, "<", "＜")
	}
	return text
}

func occurredText(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return "\n\n" + at.Format("2006-01-02 15:04:05") + " (UTC" + at.Format("-07:00") + ")"
}

// ValidateContent 校验消息不为空、没有超过平台的长度。公告在发布时调用，超长时拒绝发布；告警和提醒由发送时截断。
func ValidateContent(platform, kind string, message Message) error {
	if strings.TrimSpace(message.Content) == "" {
		return inputerror.Invalid("bot.message_content_required")
	}
	text := plainText(platform, message.Title) + "\n\n" + plainText(platform, message.Content) + occurredText(message.OccurredAt)
	if textLength(platform, text) > textLimit(platform, kind) {
		return inputerror.Invalid("bot.message_too_long")
	}
	return nil
}

// renderBody 返回正文加时间，超过平台长度时截断正文并注明；标题的长度也算在内。
func renderBody(platform, kind string, message Message) string {
	content, tail := plainText(platform, message.Content), occurredText(message.OccurredAt)
	available := textLimit(platform, kind) - textLength(platform, plainText(platform, message.Title)+"\n\n"+tail)
	if textLength(platform, content) <= available {
		return content + tail
	}
	notice := "\n" + i18n.Text(i18n.Default, "bot.content_truncated", nil)
	available -= textLength(platform, notice)
	return truncateText(platform, content, max(available, 0)) + notice + tail
}

// truncateText 截到 limit 以内，不切断字符。
func truncateText(platform, text string, limit int) string {
	used := 0
	for index, char := range text {
		size := utf8.RuneLen(char)
		if platform == Telegram {
			size = 1
		}
		if used+size > limit {
			return text[:index]
		}
		used += size
	}
	return text
}

// renderText 返回标题和正文合在一起的文字，用于没有单独标题的平台。
func renderText(platform, kind string, message Message) string {
	return plainText(platform, message.Title) + "\n\n" + renderBody(platform, kind, message)
}
