package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) EmailChange(ctx context.Context, req *v1.EmailChangeReq) (*v1.EmailChangeRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	err = c.memberAuthSvc.ChangeEmail(ctx, model.MemberEmailChangeInput{Auth: a, Grant: req.Grant, Email: req.Email, Code: req.Code})
	return &v1.AuthEmptyRes{}, err
}
