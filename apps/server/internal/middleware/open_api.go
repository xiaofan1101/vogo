package middleware

import (
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"
	"strings"
	"vogo/internal/consts"
	"vogo/internal/service"
)

// These are first-party protocols, not externally registered integration APIs.
// The exact allowlist prevents a newly bound external handler from bypassing the gate.
var firstPartyAPIRoutes = map[string]bool{
	"GET /api/v1/health": true, "GET /api/v1/attachment/download": true,
	"GET /api/v1/tenant/config":     true,
	"POST /api/v1/payment/callback": true, "POST /api/v1/payment/alipay/callback": true, "POST /api/v1/payment/wechat-pay/callback": true,
	"GET /api/v1/site/config": true, "GET /api/v1/cms/home": true, "GET /api/v1/cms/articles": true, "GET /api/v1/cms/article/detail": true,
	"POST /api/v1/member/register": true, "POST /api/v1/member/login": true, "GET /api/v1/member/profile": true,
	"POST /api/v1/member/profile/update": true, "POST /api/v1/member/password/change": true, "POST /api/v1/member/checkin": true,
	"GET /api/v1/member/checkin/status": true, "GET /api/v1/member/points/logs": true, "GET /api/v1/member/balance/logs": true,
	"GET /api/v1/member/notices": true, "POST /api/v1/member/notices/read": true, "GET /api/v1/member/menus": true,
	"GET /api/v1/docs/tree": true, "GET /api/v1/docs/search": true, "GET /api/v1/docs/detail": true,
}

func OpenAPIGuard(r *ghttp.Request) {
	route := r.URL.Path
	if !strings.HasPrefix(route, "/api/") {
		r.Middleware.Next()
		return
	}
	if strings.HasPrefix(route, "/api/v1/admin/") || firstPartyAPIRoutes[r.Method+" "+route] {
		r.Middleware.Next()
		return
	}
	code := service.OpenAPICodeForURL(r.Method, route)
	denied := func() {
		r.SetError(gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "API 未开放或当前调用未获授权"))
	}
	if code == "" {
		denied()
		return
	}
	authorization := r.GetHeader("Authorization")
	token := ""
	if authorization != "" {
		parts := strings.Fields(authorization)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			denied()
			return
		}
		token = parts[1]
	}
	identity, err := service.AuthorizeManagedOpenAPI(r.GetCtx(), code, token, r.GetQuery("publicKey").String())
	if err != nil {
		r.SetError(err)
		return
	}
	r.SetCtx(service.WithOpenAPIAccess(r.GetCtx(), identity))
	// Prevent caches from retaining data after an API, role or token is revoked.
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Middleware.Next()
}
