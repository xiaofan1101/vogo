package member

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/api/member/v1"
)

func (c *ControllerV1) AuthAppleCallback(ctx context.Context, req *v1.AuthAppleCallbackReq) (*v1.AuthAppleCallbackRes, error) {
	// Apple is cross-origin form_post; signature/code and state bind the receipt. A following GET verifies the Lax cookie.
	if _, _, err := c.memberBoundary(ctx, true, false, false); memberPageError(ctx, err) {
		return nil, nil
	}
	r := ghttp.RequestFromCtx(ctx)
	if r.ContentLength > 16384 {
		memberPageError(ctx, memberAuthError())
		return nil, nil
	}
	location, err := c.memberAuthSvc.AppleReceive(ctx, req.State, req.Code, req.AppRef)
	if !memberPageError(ctx, err) {
		memberRedirect(ctx, location)
	}
	return nil, nil
}
