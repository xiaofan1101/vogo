package member

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/api/member/v1"
	"vogo/internal/library/browsersession"
	"vogo/internal/model"
)

func (c *ControllerV1) AccountDelete(ctx context.Context, req *v1.AccountDeleteReq) (*v1.AccountDeleteRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	err = c.memberAuthSvc.DeleteAccount(ctx, model.MemberAccountDeleteInput{Auth: a, Grant: req.Grant, Username: req.Username})
	if err == nil {
		browsersession.Member.Clear(ghttp.RequestFromCtx(ctx))
	}
	return &v1.AuthEmptyRes{}, err
}
