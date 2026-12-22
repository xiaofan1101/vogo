package member

import (
	"context"

	"vogo/api/api/member/v1"
)

func (c *ControllerV1) AuthResume(ctx context.Context, req *v1.AuthResumeReq) (*v1.AuthResumeRes, error) {
	if _, _, err := c.memberBoundary(ctx, true, false, false); memberPageError(ctx, err) {
		return nil, nil
	}
	location, err := c.memberAuthSvc.Resume(ctx, req.Ticket, memberBrowser(ctx))
	if !memberPageError(ctx, err) {
		memberRedirect(ctx, location)
	}
	return nil, nil
}
