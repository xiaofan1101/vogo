package deliveries

import (
	deliveriesv1 "vogo/api/admin/system/deliveries/v1"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

// mapNotificationDeliveries 逐项转换投递记录；时间转成 UTC 的 RFC 3339（gconv 会转成不带时区的文字）。
func mapNotificationDeliveries(items []model.NotificationDeliveryItem) []deliveriesv1.NotificationDeliveryItem {
	result := make([]deliveriesv1.NotificationDeliveryItem, 0, len(items))
	for _, item := range items {
		result = append(result, deliveriesv1.NotificationDeliveryItem{
			Id: item.Id, NoticeId: item.NoticeId, Title: item.Title, UserName: item.UserName, ReceiverMasked: item.ReceiverMasked,
			Channel: item.Channel, Status: item.Status, Attempts: item.Attempts, Error: item.Error,
			CreatedAt: viewtime.Format(item.CreatedAt), SentAt: viewtime.Format(item.SentAt),
		})
	}
	return result
}
