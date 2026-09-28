package member

import (
	"context"
	"net/http"
	"strings"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/api/member/v1"
	memberservice "vogo/internal/service/member"
)

func (c *cMember) AppleNotification(ctx context.Context, req *v1.AppleNotificationReq) (*v1.AuthEmptyRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	if err := memberservice.MemberAuth().ValidateHTTPBoundary(ctx, "", true, false); err != nil {
		return nil, err
	}
	if r.ContentLength > 65536 || !strings.HasPrefix(r.GetHeader("Content-Type"), "application/json") {
		return nil, memberAuthError()
	}
	if err := memberservice.MemberAuth().AppleNotification(ctx, req.AppRef, req.Scope, req.Payload); err != nil {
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
	if err := memberservice.MemberAuth().ValidateHTTPBoundary(ctx, "", true, false); err != nil {
		return nil, err
	}
	if r.ContentLength > 65536 || !strings.HasPrefix(r.GetHeader("Content-Type"), "application/x-www-form-urlencoded") {
		return nil, memberAuthError()
	}
	if err := r.Request.ParseForm(); err != nil {
		return nil, memberAuthError()
	}
	if err := memberservice.MemberAuth().AlipayNotification(ctx, req.AppRef, req.Scope, r.Request.PostForm); err != nil {
		return nil, err
	}
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Header().Set("Content-Type", "text/plain")
	r.Response.Write("success")
	return nil, nil
}
