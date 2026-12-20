package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
)

func (c *ControllerV1) NotificationPreferences(ctx context.Context, req *v1.NotificationPreferencesReq) (*v1.NotificationPreferencesRes, error) {
	preferences, err := c.userSvc.GetNotificationPreferences(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.NotificationPreferencesRes{
		AccountSecurity: preferences.AccountSecurity,
		SystemMessage:   preferences.SystemMessage,
		TodoTask:        preferences.TodoTask,
	}, nil
}
