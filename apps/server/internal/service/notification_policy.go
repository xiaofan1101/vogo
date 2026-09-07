package service

import (
	"net"
	"net/url"
	"strings"
	"vogo/internal/model"
	"vogo/internal/notification"
)

func normalizeNotificationChannels(channels []string) ([]string, error) {
	seen := map[string]bool{}
	for _, channel := range channels {
		if (channel != "inbox" && channel != "email" && channel != "sms") || seen[channel] {
			return nil, deletedDataInputError("通知渠道无效或重复")
		}
		seen[channel] = true
	}
	result := []string{"inbox"}
	for _, channel := range []string{"email", "sms"} {
		if seen[channel] {
			result = append(result, channel)
		}
	}
	return result, nil
}

func notificationRetryAllowed(status string) bool { return status == "failed" }

func validateNotificationChannel(in model.NotificationChannelInput) error {
	if in.Status != 1 && in.Status != 2 {
		return deletedDataInputError("渠道状态无效")
	}
	switch in.Channel {
	case "email":
		if in.Host == "" || strings.ContainsAny(in.Host, "/\r\n\t ") || in.Port < 1 || in.Port > 65535 || (in.TLSMode != "tls" && in.TLSMode != "starttls") {
			return deletedDataInputError("请填写有效的 SMTP 主机、端口与 TLS 模式")
		}
		if err := notification.ValidateReceiver("email", in.From); err != nil {
			return deletedDataInputError("发件邮箱无效")
		}
		if strings.ContainsAny(in.Username, "\r\n") {
			return deletedDataInputError("SMTP 用户名无效")
		}
	case "sms":
		u, err := url.Parse(in.Endpoint)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
			return deletedDataInputError("短信网关必须使用 HTTPS 地址")
		}
		if ip := net.ParseIP(u.Hostname()); ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified()) {
			return deletedDataInputError("短信网关不能使用内网地址")
		}
	default:
		return deletedDataInputError("不支持的通知渠道")
	}
	return nil
}
