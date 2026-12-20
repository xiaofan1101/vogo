package member

import (
	"context"
	"net/url"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/api/member/v1"
)

func (c *ControllerV1) AuthCallback(ctx context.Context, req *v1.AuthCallbackReq) (*v1.AuthCallbackRes, error) {
	if _, _, err := c.memberBoundary(ctx, true, false, false); memberPageError(ctx, err) {
		return nil, nil
	}
	if req.Provider == "alipay" && req.Entry != "" {
		cfg, _, err := c.memberAuthSvc.JSAPIEntry(ctx, req.Entry, memberBrowser(ctx))
		if memberPageError(ctx, err) {
			return nil, nil
		}
		u, _ := url.Parse(cfg.CallbackURL)
		if u.Path != ghttp.RequestFromCtx(ctx).URL.Path {
			memberPageError(ctx, memberAuthError())
			return nil, nil
		}
		memberRender(ctx, memberPageData{Mode: "alipay", Ticket: req.Entry, AppID: cfg.ClientID})
		return nil, nil
	}
	code := req.Code
	if req.Provider == "alipay" {
		code = req.AuthCode
	}
	if req.Error != "" {
		code = ""
	}
	location, err := c.memberAuthSvc.Callback(ctx, req.Provider, req.AppRef, req.State, code, memberBrowser(ctx))
	if !memberPageError(ctx, err) {
		memberRedirect(ctx, location)
	}
	return nil, nil
}
