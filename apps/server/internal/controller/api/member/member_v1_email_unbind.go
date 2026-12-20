package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) EmailUnbind(ctx context.Context, req *v1.EmailUnbindReq) (*v1.EmailUnbindRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	err = c.memberAuthSvc.UnbindEmail(ctx, model.MemberCredentialInput{Auth: a, Grant: req.Grant})
	return &v1.AuthEmptyRes{}, err
}
