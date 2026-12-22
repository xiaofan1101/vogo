package channels

import (
	"context"

	"vogo/api/admin/system/channels/v1"
	"vogo/internal/library/i18n"
	"vogo/internal/model"
)

func (c *ControllerV1) TestEmail(ctx context.Context, req *v1.TestEmailReq) (*v1.TestEmailRes, error) {
	result, err := c.notificationCenterSvc.TestEmail(ctx, model.NotificationChannelInput{
		Host: req.Host, Port: req.Port, Username: req.Username, Password: req.Password, From: req.From, TLSMode: req.TLSMode,
	})
	if err != nil {
		return nil, err
	}
	res := &v1.TestEmailRes{Status: result.Status, Receiver: result.Receiver}
	if result.Reason.Key != "" {
		res.Reason = i18n.Render(ctx, result.Reason)
	}
	return res, nil
}
