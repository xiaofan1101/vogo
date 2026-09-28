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

func MaskMonitorReceiver(receiver string) string {
	switch MonitorReceiverChannel(receiver) {
	case "inbox":
		if len(receiver) > 4 {
			return "用户 ***" + receiver[len(receiver)-4:]
		}
		return "用户 ***"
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
