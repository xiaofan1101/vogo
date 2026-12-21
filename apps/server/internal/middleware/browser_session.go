package middleware

import (
	"net/http"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/library/browsersession"
	"vogo/internal/library/directory"
	"vogo/internal/library/inputerror"
)

// 只豁免按注册路由精确匹配、以签名或一次性 state 验证的服务商回调。
// 这些回调不能使用浏览器会话，也不向跨域调用方授予读取权限。
func browserProtocolCallback(r *ghttp.Request) bool {
	method, route, ok := boundRoute(r)
	if !ok || method != http.MethodPost || r.Method != http.MethodPost {
		return false
	}
	return BrowserProtocolCallback(route)
}

// BrowserProtocolCallback 返回不采用浏览器会话的 POST 回调模板，供路由防护和 OpenAPI 契约共用。
func BrowserProtocolCallback(route string) bool {
	switch route {
	case directory.SAMLACSPath, "/api/v1/member/oauth/callback/apple/{appRef}",
		"/api/v1/member/oauth/events/apple/{appRef}/{scope}",
		"/api/v1/member/oauth/events/alipay/{appRef}/{scope}":
		return true
	}
	return false
}

func browserGuard(r *ghttp.Request, scope browsersession.Scope) {
	r.Response.Header().Set("Cache-Control", "no-store")
	if browserProtocolCallback(r) {
		r.Header.Del("Cookie")
	} else if !scope.Allows(r.Request) {
		r.Response.Status = http.StatusForbidden
		r.SetError(inputerror.New(gcode.CodeSecurityReason.Code(), "common.untrusted_origin"))
		return
	}
	r.Middleware.Next()
}

func AdminBrowser(r *ghttp.Request)  { browserGuard(r, browsersession.Admin) }
func MemberBrowser(r *ghttp.Request) { browserGuard(r, browsersession.Member) }
