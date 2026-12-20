package member

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/api/member/v1"
)

func (c *ControllerV1) AlipayNotification(ctx context.Context, req *v1.AlipayNotificationReq) (*v1.AlipayNotificationRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	if err := c.memberAuthSvc.ValidateHTTPBoundary(ctx, "", true, false); err != nil {
		return nil, err
	}
	if r.ContentLength > 65536 || !strings.HasPrefix(r.GetHeader("Content-Type"), "application/x-www-form-urlencoded") {
		return nil, memberAuthError()
	}
	if err := r.Request.ParseForm(); err != nil {
		return nil, memberAuthError()
	}
	if err := c.memberAuthSvc.AlipayNotification(ctx, req.AppRef, req.Scope, r.Request.PostForm); err != nil {
		return nil, err
	}
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Header().Set("Content-Type", "text/plain")
	r.Response.Write("success")
	return nil, nil
}
