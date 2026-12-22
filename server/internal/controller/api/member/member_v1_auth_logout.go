package member

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/api/member/v1"
	"vogo/internal/library/browsersession"
)

func (c *ControllerV1) AuthLogout(ctx context.Context, req *v1.AuthLogoutReq) (*v1.AuthLogoutRes, error) {
	browsersession.Member.Clear(ghttp.RequestFromCtx(ctx))
	ctx, a, err := c.memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	_ = a

	err = c.memberAuthSvc.Logout(ctx, a)
	return &v1.AuthEmptyRes{}, err
}
