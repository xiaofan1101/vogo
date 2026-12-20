package member

import (
	"context"

	"vogo/api/api/member/v1"
)

func (c *ControllerV1) AuthJSAPI(ctx context.Context, req *v1.AuthJSAPIReq) (*v1.AuthJSAPIRes, error) {
	if _, _, err := c.memberBoundary(ctx, true, true, false); err != nil {
		return nil, err
	}
	location, err := c.memberAuthSvc.JSAPICode(ctx, req.Entry, req.Code, memberBrowser(ctx))
	return &v1.AuthJSAPIRes{URL: location}, err
}
