package receiver

import (
	"net/url"
	"strconv"
	"strings"
)

func MonitorReceiverChannel(receiver string) string {
	receiver = strings.TrimSpace(receiver)
	if id, err := strconv.ParseInt(receiver, 10, 64); err == nil && id > 0 {
		return "inbox"
	}
	if parsed, err := url.Parse(receiver); err == nil && parsed.Scheme != "" {
		return "webhook"
	}
	if strings.Contains(receiver, "@") {
		return "email"
	}
	return ""
}

// MaskMonitorReceiver 返回接收人的脱敏写法，写进投递记录并直接返回给页面。写法与语言无关（站内信接收人写成
// 「ID ***」加用户 ID 末 4 位），不用翻译，业务队列也能按它原样搜索。
func MaskMonitorReceiver(receiver string) string {
	switch MonitorReceiverChannel(receiver) {
	case "inbox":
		if len(receiver) > 4 {
			return "ID ***" + receiver[len(receiver)-4:]
		}
		return "ID ***"
	case "email":
		parts := strings.SplitN(receiver, "@", 2)
		if len(parts) == 2 {
			return "***@" + parts[1]
		}
	case "webhook":
		if parsed, err := url.Parse(receiver); err == nil {
			return parsed.Scheme + "://" + parsed.Host + "/***"
		}
	}
	return "***"
}
