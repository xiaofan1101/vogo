package member

import (
	"context"
	"net/http"
	"strings"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/api/member/v1"
)

func (c *ControllerV1) AppleNotification(ctx context.Context, req *v1.AppleNotificationReq) (*v1.AppleNotificationRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	if err := c.memberAuthSvc.ValidateHTTPBoundary(ctx, "", true, false); err != nil {
		return nil, err
	}
	if r.ContentLength > 65536 || !strings.HasPrefix(r.GetHeader("Content-Type"), "application/json") {
		return nil, memberAuthError()
	}
	if err := c.memberAuthSvc.AppleNotification(ctx, req.AppRef, req.Scope, req.Payload); err != nil {
		return nil, err
	}
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Header().Set("Content-Type", "text/plain")
	r.Response.WriteStatus(http.StatusOK)
	r.Response.Write("success")
	return nil, nil
}
