package middleware

import (
	"math"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/security/ratelimit"
	systemservice "vogo/internal/service/system"
	tenantruntime "vogo/internal/service/tenant/runtime"
)

// rateLimiter 是全站请求限流器，测试可替换。
var rateLimiter = ratelimit.Default()

// rateLimitTenantScale 返回租户的后台额度倍率（进程内缓存；查询失败时按默认倍率，不放行也不报错），测试可替换。
var rateLimitTenantScale = tenantruntime.Service().RateLimitScale

// PublicRateLimit 是全局中间件，位于开放接口门禁之前：在校验凭据、查库之前按路由类别计数。
// 开放接口先检查来源 IP 桶和网络桶的鉴权失败次数（门禁每次拒绝凭据时记一次），达到上限时直接拒绝，不再进入门禁查库。
// 后台已登录接口交给 AdminRateLimit（需要先认证出租户和账号），这里只处理后台未登录的认证入口和其他 /api 路由。
func PublicRateLimit(r *ghttp.Request) {
	method, route, ok := boundAPIRoute(r)
	if !ok {
		r.Middleware.Next()
		return
	}
	class := ratelimit.ClassFor(method, route)
	if class == ratelimit.ClassExempt || ratelimit.IsAdminRoute(route) && class != ratelimit.ClassAdminAuth {
		r.Middleware.Next()
		return
	}
	subject := ratelimit.Subject{ClientIP: bizctx.ClientIP(r.GetCtx())}
	if class == ratelimit.ClassOpenAPI || class == ratelimit.ClassOpenStream {
		subject.CredentialKind, subject.Credential = openAPICredential(r)
	}
	enforceRateLimit(r, class, subject)
}

// AdminRateLimit 紧跟在后台认证之后：按“租户 + 账号”和“租户”两级计数，租户额度按租户的后台额度倍率缩放；
// 限流拒绝的请求不再进入操作日志、租户解析和权限查询。
func AdminRateLimit(r *ghttp.Request) {
	method, route, ok := boundAPIRoute(r)
	if !ok {
		r.Middleware.Next()
		return
	}
	subject := ratelimit.Subject{
		TenantID: r.GetCtxVar(consts.CtxKeyTenantId).String(),
		UserID:   r.GetCtxVar(consts.CtxKeyUserId).Int64(),
		ClientIP: bizctx.ClientIP(r.GetCtx()),
	}
	if subject.TenantID != "" {
		subject.TenantScale = rateLimitTenantScale(r.GetCtx(), subject.TenantID)
	}
	enforceRateLimit(r, ratelimit.ClassFor(method, route), subject)
}

func enforceRateLimit(r *ghttp.Request, class ratelimit.Class, subject ratelimit.Subject) {
	decision := rateLimiter.Allow(r.GetCtx(), class, subject)
	if decision.Allowed {
		r.Middleware.Next()
		return
	}
	seconds := int(math.Ceil(decision.RetryAfter.Seconds()))
	r.Response.Header().Set("Retry-After", strconv.Itoa(max(1, seconds)))
	r.SetError(gerror.NewCode(gcode.New(consts.CodeTooManyRequests, "", nil), "请求过于频繁，请稍后再试"))
}

// recordInvalidOpenAPICredential 为来源 IP 桶和网络桶记一次开放接口鉴权失败，供 PublicRateLimit 在门禁之前拒绝反复失败的来源。
func recordInvalidOpenAPICredential(r *ghttp.Request) {
	rateLimiter.RecordInvalidCredential(r.GetCtx(), bizctx.ClientIP(r.GetCtx()))
}

// boundAPIRoute 返回本次请求匹配到的 /api 路由注册的方法和模板（如 GET /api/v1/configs/{appId}/{cluster}/{namespace}）。
// 方法取路由注册的方法而不是请求方法：GoFrame 为 OPTIONS 请求按 Access-Control-Request-Method 选路由；
// 只有注册为任意方法（ALL）的路由才用请求方法。
func boundAPIRoute(r *ghttp.Request) (method, route string, ok bool) {
	handler := r.GetServeHandler()
	if handler == nil || handler.Handler == nil || handler.Handler.Router == nil {
		return "", "", false
	}
	router := handler.Handler.Router
	method = router.Method
	if method == "" || strings.EqualFold(method, anyRouteMethod) {
		method = r.Method
	}
	return strings.ToUpper(method), router.Uri, strings.HasPrefix(router.Uri, "/api/")
}

// anyRouteMethod 是 GoFrame 对未指定方法的路由登记的方法名。
const anyRouteMethod = "ALL"

// openAPICredential 取出开放接口凭据的定位标识（Token 的 Key ID 或 publicKey）；格式不对时只按 IP 计数。
func openAPICredential(r *ghttp.Request) (ratelimit.CredentialKind, string) {
	token, ok := openAPIBearerToken(r)
	if !ok {
		return ratelimit.CredentialNone, ""
	}
	public, locator, ok := systemservice.ManagedAPICredentialLocator(token, r.GetQuery("publicKey").String())
	switch {
	case !ok:
		return ratelimit.CredentialNone, ""
	case public:
		return ratelimit.CredentialPublic, locator
	default:
		return ratelimit.CredentialToken, locator
	}
}
