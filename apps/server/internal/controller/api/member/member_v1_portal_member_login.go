package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/library/bizctx"
)

func (c *ControllerV1) PortalMemberLogin(ctx context.Context, req *v1.PortalMemberLoginReq) (res *v1.PortalMemberLoginRes, err error) {
	output, err := c.memberSvc.PortalLogin(ctx, mapPortalMemberLoginInput(req, bizctx.Host(ctx)))
	if err != nil {
		return nil, err
	}
	return mapPortalMemberLoginOutput(output), nil
}
