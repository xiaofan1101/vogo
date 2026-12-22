package notification

import (
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"vogo/internal/library/inputerror"
	"vogo/internal/library/notification"
)

func (s *NotificationCenterService) Simulate(ctx context.Context, channel, title, content, outcome string) (string, string, error) {
	if err := requireNotificationPermission(ctx, "notification:channel:manage"); err != nil {
		return "", "", err
	}
	// 机器人渠道在配置页发真实的测试消息，不做模拟。
	if _, err := normalizeNotificationChannels([]string{channel}); err != nil || isBotChannel(channel) {
		return "", "", inputerror.Invalid("notification.channel_unsupported")
	}
	if outcome != "accepted" && outcome != "rejected" && outcome != "timeout" {
		return "", "", inputerror.Invalid("notification.simulation_receipt_invalid")
	}
	if strings.TrimSpace(title) == "" || strings.TrimSpace(content) == "" || utf8.RuneCountInString(title) > 128 || utf8.RuneCountInString(content) > 20000 {
		return "", "", inputerror.Invalid("notification.simulation_content_invalid")
	}
	if channel == "webhook" {
		return notification.SimulateEvent(ctx, title, content, outcome)
	}
	// SMTP and SMS use separate protocol regression tests. This UI preview uses
	// illustrative receivers and never calls their sender or creates an inbox row.
	body, _ := json.MarshalIndent(map[string]any{"channel": channel, "title": title, "content": content, "simulation": true}, "", "  ")
	status := map[string]string{"accepted": "sent", "rejected": "failed", "timeout": "unknown"}[outcome]
	return status, string(body), nil
}
