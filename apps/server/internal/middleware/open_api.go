package middleware

import (
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	systemservice "vogo/internal/service/system"
)

// These are first-party protocols, not externally registered integration APIs.
// The exact allowlist prevents a newly bound external handler from bypassing the gate.
var firstPartyAPIRoutes = map[string]bool{
	"GET /api/v1/member/auth/options":              true,
	"POST /api/v1/member/oauth/start":              true,
	"GET /api/v1/member/oauth/entry":               true,
	"GET /api/v1/member/oauth/resume":              true,
	"POST /api/v1/member/oauth/jsapi/code":         true,
	"POST /api/v1/member/oauth/complete":           true,
	"POST /api/v1/member/oauth/register/confirm":   true,
	"GET /api/v1/member/security":                  true,
	"POST /api/v1/member/security/reauth/password": true,
	"POST /api/v1/member/identities/bind/confirm":  true,
	"POST /api/v1/member/identities/unbind":        true,
	"POST /api/v1/member/password/set":             true,
	"POST /api/v1/member/logout":                   true,
	"POST /api/v1/member/sms/send":                 true,
	"POST /api/v1/member/sms/verify":               true,
	"GET /api/v1/member/mfa":                       true,
	"POST /api/v1/member/mfa/setup":                true,
	"POST /api/v1/member/mfa/enable":               true,
	"POST /api/v1/member/mfa/disable":              true,
	"POST /api/v1/member/mfa/recovery-codes":       true,
	"POST /api/v1/member/mfa/verify":               true,
	"POST /api/v1/member/sms/register/confirm":     true,
	"POST /api/v1/member/phone/bind":               true,
	"POST /api/v1/member/phone/change":             true,
	"POST /api/v1/member/phone/unbind":             true,
	"POST /api/v1/member/email/code":               true,
	"POST /api/v1/member/email/change":             true,
	"POST /api/v1/member/email/unbind":             true,
	"POST /api/v1/member/account/delete":           true,
	"POST /api/v1/member/qr/start":                 true,
	"GET /api/v1/member/qr/scan":                   true,
	"POST /api/v1/member/qr/mobile/start":          true,
	"GET /api/v1/member/qr/confirm":                true,
	"POST /api/v1/member/qr/approve":               true,
	"GET /api/v1/member/qr/status":                 true,
	"POST /api/v1/member/qr/cancel":                true,
	"POST /api/v1/member/qr/complete":              true,
	"POST /api/v1/member/qr/register/confirm":      true,
	"GET /api/v1/member/password/forgot/options":   true,
	"POST /api/v1/member/password/forgot/send":     true,
	"POST /api/v1/member/password/forgot/reset":    true,

	"GET /api/v1/health": true, "GET /api/v1/health/live": true, "GET /api/v1/attachment/download": true, "GET /api/v1/captcha": true,
	"GET /api/v1/tenant/config":     true,
	"POST /api/v1/payment/callback": true, "POST /api/v1/payment/alipay/callback": true, "POST /api/v1/payment/wechat-pay/callback": true,
	"GET /api/v1/site/config": true, "GET /api/v1/site/legal": true, "GET /api/v1/site/legal/versions": true, "GET /api/v1/cms/home": true, "GET /api/v1/cms/articles": true, "GET /api/v1/cms/article/detail": true,
	"POST /api/v1/member/register": true, "POST /api/v1/member/login": true, "GET /api/v1/member/profile": true,
	"POST /api/v1/member/profile/update": true, "POST /api/v1/member/password/change": true, "POST /api/v1/member/checkin": true,
	"GET /api/v1/member/checkin/status": true, "GET /api/v1/member/points/logs": true, "GET /api/v1/member/balance/logs": true,
	"GET /api/v1/member/notices": true, "POST /api/v1/member/notices/read": true, "GET /api/v1/member/menus": true,
	"GET /api/v1/docs/tree": true, "GET /api/v1/docs/search": true, "GET /api/v1/docs/detail": true,
}

var memberOAuthGETCallback = regexp.MustCompile(`^/api/v1/member/oauth/callback/(wechat_open|wechat_mp|qq|douyin|alipay|github|google)/[1-9][0-9]{0,18}$`)
var memberOAuthPOSTCallback = regexp.MustCompile(`^/api/v1/member/oauth/callback/apple/[1-9][0-9]{0,18}$`)

var memberOAuthEventRoute = regexp.MustCompile(`^/api/v1/member/oauth/events/(apple|alipay)/[1-9][0-9]{0,18}/[A-Za-z0-9_-]{1,32}$`)

func memberOAuthCallbackRoute(method, path string) bool {
	return (method == "POST" && memberOAuthEventRoute.MatchString(path)) || (method == "GET" && memberOAuthGETCallback.MatchString(path)) || (method == "POST" && memberOAuthPOSTCallback.MatchString(path))
}

// openAPIBearerToken 读取开放接口的 Bearer Token；没有 Authorization 时返回空 Token，格式不对时 ok 为 false。
func openAPIBearerToken(r *ghttp.Request) (string, bool) {
	authorization := r.GetHeader("Authorization")
	if authorization == "" {
		return "", true
	}
	parts := strings.Fields(authorization)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", false
	}
	return parts[1], true
}

// authorizeManagedOpenAPI 是门禁的凭据校验（查库），测试可替换。
var authorizeManagedOpenAPI = systemservice.AuthorizeManagedOpenAPI

func OpenAPIGuard(r *ghttp.Request) {
	route := r.URL.Path
	if !strings.HasPrefix(route, "/api/") {
		r.Middleware.Next()
		return
	}
	if strings.HasPrefix(route, "/api/v1/admin/") || firstPartyAPIRoutes[r.Method+" "+route] || memberOAuthCallbackRoute(r.Method, route) {
		r.Middleware.Next()
		return
	}
	code := systemservice.OpenAPICodeForURL(r.Method, route)
	denied := func() {
		r.SetError(gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "API 未开放或当前调用未获授权"))
	}
	if code == "" {
		denied()
		return
	}
	token, ok := openAPIBearerToken(r)
	if !ok {
		denied()
		return
	}
	identity, err := authorizeManagedOpenAPI(r.GetCtx(), code, token, r.GetQuery("publicKey").String())
	if err != nil {
		r.SetError(err)
		return
	}
	r.SetCtx(systemservice.WithOpenAPIAccess(r.GetCtx(), identity))
	// Prevent caches from retaining data after an API, role or token is revoked.
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Middleware.Next()
}
