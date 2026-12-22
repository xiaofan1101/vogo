package notification

import (
	"vogo/internal/library/inputerror"
	"vogo/internal/library/notification"
)

func normalizeNotificationChannels(channels []string) ([]string, error) {
	seen := map[string]bool{}
	for _, channel := range channels {
		if (channel != "inbox" && channel != "email" && channel != "sms" && !notification.IsSharedChannel(channel)) || seen[channel] {
			return nil, inputerror.Invalid("notification.channels_invalid")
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

var externalNotificationChannels = []string{"email", "sms", "telegram", "lark", "wecom", "dingtalk", "webhook"}
