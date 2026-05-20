package middleware

import (
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	"vogo/internal/service"
)

func SecurityGuard(r *ghttp.Request) {
	decision, err := service.Security().CheckRequest(r.GetCtx(), service.SecuritySignal{
		TenantId:    r.GetCtxVar(consts.CtxKeyTenantId).String(),
		SignalType:  "security.request",
		SourceIp:    r.GetClientIp(),
		Username:    r.GetCtxVar(consts.CtxKeyUsername).String(),
		UserId:      r.GetCtxVar(consts.CtxKeyUserId).Int64(),
		Path:        r.URL.RequestURI(),
		Method:      r.Method,
		UserAgent:   r.UserAgent(),
		RequestBody: r.GetBodyString(),
	})
	if securityCheckShouldFailOpen(err) {
		g.Log().Warningf(r.GetCtx(), "安全检测失败，已按 fail-open 放行: %v", err)
		r.Middleware.Next()
		return
	}
	if decision != nil && decision.Decision == service.RuleDecisionDeny {
		r.SetError(gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), decision.Reason))
		return
	}
	r.Middleware.Next()
}

func securityCheckShouldFailOpen(err error) bool {
	return err != nil
}
