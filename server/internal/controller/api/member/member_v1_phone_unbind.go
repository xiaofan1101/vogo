package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) PhoneUnbind(ctx context.Context, req *v1.PhoneUnbindReq) (*v1.PhoneUnbindRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	_ = a

	err = c.memberAuthSvc.PhoneChange(ctx, model.MemberCredentialInput{Auth: a, Grant: req.Grant, Action: "unbind_phone"})
	return &v1.AuthEmptyRes{}, err
}
