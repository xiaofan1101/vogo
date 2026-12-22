package notification

import (
	"context"
	"strings"
	"testing"

	"vogo/internal/model"
	notificationchannel "vogo/internal/service/notification/channel"
)

func TestNotificationReadBatchRetainsItemCountLimit(t *testing.T) {
	ids := make([]int64, 101)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	err := NewNoticeService().MarkInboxReadBatch(context.Background(), ids)
	if err == nil || !strings.Contains(err.Error(), "100") {
		t.Fatalf("expected the item-count limit before any database mutation, got %v", err)
	}
}

func TestNotificationChannelsAndRetryBoundaries(t *testing.T) {
	for _, invalid := range [][]string{{"email", "email"}, {"unknown"}, {"sms", "inbox", "email", "sms"}} {
		if _, err := normalizeNotificationChannels(invalid); err == nil {
			t.Fatalf("accepted channels %v", invalid)
		}
	}
	channels, err := normalizeNotificationChannels(nil)
	if err != nil || len(channels) != 1 || channels[0] != "inbox" {
		t.Fatal("legacy announcements must remain inbox-only")
	}
	for _, status := range []string{"queued", "sending", "unknown", "sent", "cancelled"} {
		if notificationRetryAllowed(status) {
			t.Fatalf("must not blindly resend %s", status)
		}
	}
	if !notificationRetryAllowed("failed") {
		t.Fatal("explicit failures should be retryable")
	}
}

func TestNotificationChannelConfigurationValidation(t *testing.T) {
	valid := model.NotificationChannelInput{Channel: "email", Status: 1, Host: "smtp.example.com", Port: 587, From: "notice@example.com", TLSMode: "starttls"}
	if err := notificationchannel.ValidateNotificationChannel(valid); err != nil {
		t.Fatal(err)
	}
	valid.TLSMode = "none"
	if err := notificationchannel.ValidateNotificationChannel(valid); err == nil {
		t.Fatal("unencrypted SMTP accepted")
	}
	if err := notificationchannel.ValidateNotificationChannel(model.NotificationChannelInput{Channel: "sms", Status: 1, Provider: "http", Endpoint: "http://example.com"}); err == nil {
		t.Fatal("insecure SMS gateway accepted")
	}
}
