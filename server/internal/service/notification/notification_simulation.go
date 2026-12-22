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
	if _, err := normalizeNotificationChannels([]string{channel}); err != nil {
		return "", "", err
	}
	if outcome != "accepted" && outcome != "rejected" && outcome != "timeout" {
		return "", "", inputerror.Invalid("notification.simulation_receipt_invalid")
	}
	if strings.TrimSpace(title) == "" || strings.TrimSpace(content) == "" || utf8.RuneCountInString(title) > 128 || utf8.RuneCountInString(content) > 20000 {
		return "", "", inputerror.Invalid("notification.simulation_content_invalid")
	}
	if notification.IsSharedChannel(channel) {
		return notification.SimulateBot(ctx, channel, title, content, outcome)
	}
	// SMTP and SMS use separate protocol regression tests. This UI preview uses
	// illustrative receivers and never calls their sender or creates an inbox row.
	body, _ := json.MarshalIndent(map[string]any{"channel": channel, "title": title, "content": content, "simulation": true}, "", "  ")
	status := map[string]string{"accepted": "sent", "rejected": "failed", "timeout": "unknown"}[outcome]
	return status, string(body), nil
}
