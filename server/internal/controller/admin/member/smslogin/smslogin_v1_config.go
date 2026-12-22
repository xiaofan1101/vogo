package smslogin

import (
	"context"

	"vogo/api/admin/member/smslogin/v1"
)

func (c *ControllerV1) Config(ctx context.Context, req *v1.ConfigReq) (*v1.ConfigRes, error) {
	out, err := c.memberAuthSvc.SMSConfig(ctx)
	response := v1.ConfigRes(out)
	return &response, err
}
