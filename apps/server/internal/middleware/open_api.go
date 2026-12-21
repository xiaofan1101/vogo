package middleware

import (
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	systemopenapi "vogo/internal/service/system/openapi"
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
	// 开发者中心：会员登录态的站点接口，不是对外集成接口。
	"GET /api/v1/developer/docs":                true,
	"GET /api/v1/developer/docs/detail":         true,
	"GET /api/v1/developer/profile":             true,
	"POST /api/v1/developer/profile/save":       true,
	"GET /api/v1/developer/apps":                true,
	"GET /api/v1/developer/apps/detail":         true,
	"POST /api/v1/developer/apps/create":        true,
	"POST /api/v1/developer/apps/update":        true,
	"POST /api/v1/developer/apps/request":       true,
	"POST /api/v1/developer/apps/delete":        true,
	"GET /api/v1/developer/apps/tokens":         true,
	"POST /api/v1/developer/apps/tokens/create": true,
	"POST /api/v1/developer/apps/tokens/rotate": true,
	"POST /api/v1/developer/apps/tokens/delete": true,
	"GET /api/v1/developer/apps/logs":           true,
	"GET /api/v1/developer/apps/usage":          true,
	"GET /api/v1/docs/tree":                     true, "GET /api/v1/docs/documents": true, "GET /api/v1/docs/search": true, "GET /api/v1/docs/detail": true,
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
var authorizeManagedOpenAPI = systemopenapi.AuthorizeManagedOpenAPI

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
	code := systemopenapi.OpenAPICodeForURL(r.Method, route)
	denied := func() {
		r.SetError(inputerror.New(consts.CodeNoPermission, "access.open_api_forbidden"))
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
	started := time.Now()
	identity, err := authorizeManagedOpenAPI(r.GetCtx(), code, token, r.GetQuery("publicKey").String())
	if err != nil {
		recordOpenAPICall(r, identity, started, err)
		r.SetError(err)
		return
	}
	r.SetCtx(systemopenapi.WithOpenAPIAccess(r.GetCtx(), identity))
	// Prevent caches from retaining data after an API, app or token is revoked.
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Middleware.Next()
	recordOpenAPICall(r, identity, started, r.GetError())
}

// recordOpenAPICall 把这次调用交给调用日志写入器：不知道租户的（验签、定位没过）和租户维护中的不记。
// 业务层的拒绝没有原因编码时，按「请求超出业务范围」记；成功的配置订阅只计入用量统计（D6）。
func recordOpenAPICall(r *ghttp.Request, identity model.OpenAPIAccess, started time.Time, err error) {
	if identity.TenantId == "" || identity.TenantInMaintenance {
		return
	}
	result, reason := systemopenapi.CallResultOK, ""
	if err != nil {
		result, reason = systemopenapi.CallResultError, string(systemopenapi.ReasonOf(err))
		switch {
		case reason == string(systemopenapi.ReasonRateLimited) || reason == string(systemopenapi.ReasonQuotaExceeded):
			result = systemopenapi.CallResultLimited
		case reason != "":
			result = systemopenapi.CallResultDenied
		case gerror.Code(err).Code() == consts.CodeNoPermission:
			result, reason = systemopenapi.CallResultDenied, string(systemopenapi.ReasonScopeMismatch)
		}
	}
	ctx := r.GetCtx()
	systemopenapi.CallLogs().Record(systemopenapi.CallRecord{
		TenantId: identity.TenantId, AppId: identity.AppId, RegistrationId: identity.RegistrationId, TokenKey: tokenKeyOf(identity),
		ApiCode: identity.Code, Method: r.Method, Path: r.URL.Path, ClientIP: identity.ClientIP, UserAgent: r.UserAgent(),
		Result: result, Reason: reason, TraceId: bizctx.TraceID(ctx), HTTPStatus: openAPICallStatus(r, err),
		DurationMs: int(time.Since(started).Milliseconds()), At: started,
		UsageOnly: result == systemopenapi.CallResultOK && identity.Code == systemopenapi.OpenAPIConfigSubscribe,
	})
}

// tokenKeyOf 是调用所用 Token 的 Key ID；公开接口的定位标识不是 Token，不记。
func tokenKeyOf(identity model.OpenAPIAccess) string {
	if identity.Public {
		return ""
	}
	return identity.Key
}

// openAPICallStatus 是这次调用回给调用方的 HTTP 状态：出错时按错误码换算（统一响应还没写出状态）。
func openAPICallStatus(r *ghttp.Request, err error) int {
	if err == nil {
		if status := r.Response.Status; status > 0 {
			return status
		}
		return http.StatusOK
	}
	code := gerror.Code(err).Code()
	if code == consts.CodeTooManyRequests {
		return http.StatusTooManyRequests
	}
	return httpStatusForErrorCode(code)
}
