package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/library/bizctx"
)

func (c *ControllerV1) PortalMemberRegister(ctx context.Context, req *v1.PortalMemberRegisterReq) (res *v1.PortalMemberRegisterRes, err error) {
	err = c.memberSvc.PortalRegister(ctx, mapPortalMemberRegisterInput(req, bizctx.Host(ctx)))
	return &v1.PortalMemberRegisterRes{}, err
}
