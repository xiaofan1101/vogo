package smslogin

import (
	"context"

	memberapi "vogo/api/admin/member"
	"vogo/api/admin/member/smslogin/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	err := c.memberAuthSvc.SMSUpdate(ctx, model.MemberSMSConfig(req.Config))
	return &memberapi.OAuthEmptyRes{}, err
}
