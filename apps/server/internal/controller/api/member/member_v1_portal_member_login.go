package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/browsersession"
)

func (c *ControllerV1) PortalMemberLogin(ctx context.Context, req *v1.PortalMemberLoginReq) (res *v1.PortalMemberLoginRes, err error) {
	if err := c.credentialSite(ctx, req.TenantId, true); err != nil {
		return nil, err
	}
	output, err := c.memberSvc.PortalLogin(ctx, mapPortalMemberLoginInput(req, bizctx.Host(ctx)))
	if err != nil {
		return nil, err
	}
	if !output.MfaRequired {
		if err = browsersession.Member.Issue(ctx, output.AccessToken); err != nil {
			return nil, err
		}
	}
	return mapPortalMemberLoginOutput(output), nil
}
