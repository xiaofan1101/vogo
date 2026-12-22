package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
	"vogo/internal/model"
	"vogo/internal/service/system/protection"
)

func (c *ControllerV1) NotificationPreferencesUpdate(ctx context.Context, req *v1.NotificationPreferencesUpdateReq) (*v1.NotificationPreferencesUpdateRes, error) {
	ctx, verifyErr := protection.Confirm(ctx, req.OperatorCode)
	if verifyErr != nil {
		return nil, verifyErr
	}
	err := c.userSvc.UpdateNotificationPreferences(ctx, model.NotificationPreferences{
		AccountSecurity: req.AccountSecurity,
		SystemMessage:   req.SystemMessage,
		TodoTask:        req.TodoTask,
	})
	return &v1.NotificationPreferencesUpdateRes{}, err
}
