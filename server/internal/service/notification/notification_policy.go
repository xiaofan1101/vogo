package notification

import (
	"slices"

	"vogo/internal/library/inputerror"
)

func normalizeNotificationChannels(channels []string) ([]string, error) {
	seen := map[string]bool{}
	for _, channel := range channels {
		if (channel != "inbox" && !slices.Contains(externalNotificationChannels, channel)) || seen[channel] {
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

// externalNotificationChannels 是站外渠道，顺序与页面一致；中间五个是企业聊天软件，编码与 botplatform 的平台编码相同。
var externalNotificationChannels = []string{"email", "sms", "feishu", "lark", "wecom", "dingtalk", "telegram", "webhook"}
