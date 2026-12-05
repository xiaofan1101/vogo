package notification

import (
	"context"

	notificationinbox "vogo/internal/service/notification/inbox"
	systemservice "vogo/internal/service/system"
)

// 账号安全事件（如管理员重置二次验证）通过站内消息通知本人；system 不能反向依赖本模块，在这里注册。
func init() {
	systemservice.RegisterAccountSecurityNotifier(func(ctx context.Context, tenantId string, userId int64, sourceKey string, text notificationinbox.SystemText) error {
		return Notice().RecordSystemInbox(ctx, tenantId, "system", sourceKey, userId, text)
	})
}
