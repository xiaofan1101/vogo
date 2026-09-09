package member

import (
	"context"
	"github.com/gogf/gf/v2/net/ghttp"
	"net/http"
	"strings"
	v1 "vogo/api/api/member/v1"
	"vogo/internal/service"
)

func (c *cMember) AppleNotification(ctx context.Context, req *v1.AppleNotificationReq) (*v1.AuthEmptyRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	if err := service.MemberAuth().ValidateHTTPBoundary(ctx, "", true, false); err != nil {
		return nil, err
	}
	if r.ContentLength > 65536 || !strings.HasPrefix(r.GetHeader("Content-Type"), "application/json") {
		return nil, memberAuthError()
	}
	if err := service.MemberAuth().AppleNotification(ctx, req.AppRef, req.Scope, req.Payload); err != nil {
		return nil, err
	}
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Header().Set("Content-Type", "text/plain")
	r.Response.WriteStatus(http.StatusOK)
	r.Response.Write("success")
	return nil, nil
}
func (c *cMember) AlipayNotification(ctx context.Context, req *v1.AlipayNotificationReq) (*v1.AuthEmptyRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	if err := service.MemberAuth().ValidateHTTPBoundary(ctx, "", true, false); err != nil {
		return nil, err
	}
	if r.ContentLength > 65536 || !strings.HasPrefix(r.GetHeader("Content-Type"), "application/x-www-form-urlencoded") {
		return nil, memberAuthError()
	}
	if err := r.Request.ParseForm(); err != nil {
		return nil, memberAuthError()
	}
	if err := service.MemberAuth().AlipayNotification(ctx, req.AppRef, req.Scope, r.Request.PostForm); err != nil {
		return nil, err
	}
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Header().Set("Content-Type", "text/plain")
	r.Response.Write("success")
	return nil, nil
}
