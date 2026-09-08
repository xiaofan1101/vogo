package service

import (
	"strings"
	"vogo/internal/model"
	"vogo/internal/notification"
)

func normalizeNotificationChannels(channels []string) ([]string, error) {
	seen := map[string]bool{}
	for _, channel := range channels {
		if (channel != "inbox" && channel != "email" && channel != "sms" && !notification.IsSharedChannel(channel)) || seen[channel] {
			return nil, deletedDataInputError("通知渠道无效或重复")
		}
		seen[channel] = true
	}
	result := []string{"inbox"}
	for _, channel := range externalNotificationChannels {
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
		if err := notification.ValidateHTTPSAddress(in.Endpoint); err != nil {
			return deletedDataInputError(err.Error())
		}
	case "telegram", "lark", "wecom", "dingtalk", "webhook":
		if strings.TrimSpace(in.TargetName) == "" {
			return deletedDataInputError("请填写共享接收目标名称")
		}
		if err := notification.ValidateBotConfig(notificationBotConfig(in)); err != nil {
			return deletedDataInputError(err.Error())
		}
	default:
		return deletedDataInputError("不支持的通知渠道")
	}
	return nil
}

var externalNotificationChannels = []string{"email", "sms", "telegram", "lark", "wecom", "dingtalk", "webhook"}

func notificationBotConfig(in model.NotificationChannelInput) notification.BotConfig {
	return notification.BotConfig{Channel: in.Channel, Endpoint: in.Endpoint, Token: in.Token, Secret: in.Secret, ChatID: in.ChatID}
}
