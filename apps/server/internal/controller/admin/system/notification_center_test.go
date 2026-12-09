package system

import (
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/model"
)

// 投递记录以前用 gconv 整体转换，时间会变成不带时区的 "2006-01-02 15:04:05"；接口统一返回 UTC 的 RFC 3339，没发出的为空。
func TestNotificationDeliveryTimesAreUTCRFC3339(t *testing.T) {
	at := gtime.NewFromTime(time.Date(2026, 12, 9, 11, 30, 47, 0, time.FixedZone("", 8*3600)))
	items := mapNotificationDeliveries([]model.NotificationDeliveryItem{
		{Id: 1, NoticeId: 2, Title: "Notice", Channel: "email", Status: "sent", Attempts: 1, CreatedAt: at, SentAt: at},
		{Id: 3, Status: "queued", CreatedAt: at},
	})
	if len(items) != 2 || items[0].Id != 1 || items[0].NoticeId != 2 || items[0].Title != "Notice" || items[0].Attempts != 1 {
		t.Fatalf("delivery mapping lost fields: %+v", items)
	}
	assertJSONTimes(t, "sent delivery", items[0], []string{"createdAt", "sentAt"}, "2026-12-09T03:30:47Z")
	assertJSONTimes(t, "queued delivery", items[1], []string{"sentAt"}, "")
	if empty := mapNotificationDeliveries(nil); empty == nil || len(empty) != 0 {
		t.Fatalf("no deliveries must serialize as an empty array, got %#v", empty)
	}
}
