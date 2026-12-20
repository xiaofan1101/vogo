package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) AccountDelete(ctx context.Context, req *v1.AccountDeleteReq) (*v1.AccountDeleteRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	err = c.memberAuthSvc.DeleteAccount(ctx, model.MemberAccountDeleteInput{Auth: a, Grant: req.Grant, Username: req.Username})
	return &v1.AuthEmptyRes{}, err
}
