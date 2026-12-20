package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) EmailCode(ctx context.Context, req *v1.EmailCodeReq) (*v1.EmailCodeRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	out, err := c.memberAuthSvc.SendEmailCode(ctx, model.MemberEmailCodeInput{Auth: a, Grant: req.Grant, Email: req.Email})
	if err != nil {
		return nil, err
	}
	return &v1.EmailCodeRes{RetryAfter: out.RetryAfter, ExpiresIn: out.ExpiresIn}, nil
}
