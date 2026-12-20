package member

import (
	"context"

	"vogo/api/api/member/v1"
)

func (c *ControllerV1) AuthEntry(ctx context.Context, req *v1.AuthEntryReq) (*v1.AuthEntryRes, error) {
	if _, _, err := c.memberBoundary(ctx, true, false, false); memberPageError(ctx, err) {
		return nil, nil
	}
	location, browser, err := c.memberAuthSvc.Entry(ctx, req.Ticket, memberBrowser(ctx))
	if !memberPageError(ctx, err) {
		memberSetBrowser(ctx, browser)
		memberRedirect(ctx, location)
	}
	return nil, nil
}
