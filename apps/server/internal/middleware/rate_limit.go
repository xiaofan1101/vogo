package middleware

import (
	"math"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/clientip"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/ratelimit"
	systemopenapi "vogo/internal/service/system/openapi"
	tenantruntime "vogo/internal/service/tenant/runtime"
)

// rateLimiter 是全站请求限流器，测试可替换。
var rateLimiter = ratelimit.Default()

// rateLimitTenantScale 返回租户的后台额度倍率（进程内缓存；查询失败时按默认倍率，不放行也不报错），测试可替换。
var rateLimitTenantScale = tenantRuntimeSvc.RateLimitScale

// PublicRateLimit 是全局中间件，位于开放接口门禁之前：在校验凭据、查库之前按路由类别计数。
// 开放接口的凭据先在进程内验签，伪造或改动过的凭据只按 IP 计入“没有有效凭据”的额度，不计到任何凭据名下。
// 后台已登录接口交给 AdminRateLimit（需要先认证出租户和账号），除上传 IP 额度外这里只处理后台未登录的认证入口、其他 /api 路由，
// 以及站点根路径下动态生成的站点文件（robots.txt、sitemap.xml）。
func PublicRateLimit(r *ghttp.Request) {
	method, route, ok := boundRoute(r)
	if !ok || !strings.HasPrefix(route, "/api/") && !ratelimit.IsSiteFileRoute(route) {
		r.Middleware.Next()
		return
	}
	class := ratelimit.ClassFor(method, route)
	// 在认证和表单解析之前按可信来源限流；已注册上传路由不依赖客户端声明的内容类型。
	upload := uploadClass(r, method, route, class)
	if upload != "" {
		limits, _ := ratelimit.LimitsFor(upload, ratelimit.CredentialNone)
		scope, maxRequests := "source.api.upload", limits.PerUser
		if ratelimit.IsAdminRoute(route) {
			// 办公网络可共用出口，认证后继续按账号和租户收紧。
			scope, maxRequests = "source."+string(upload), limits.PerTenant
		}
		ip := clientip.Bucket(bizctx.ClientIP(r.GetCtx()))
		if !allowRateLimit(r, rateLimiter.AllowKey(r.GetCtx(), scope, ip, maxRequests, ratelimit.Window)) {
			return
		}
	}
	if class == ratelimit.ClassExempt || ratelimit.IsAdminRoute(route) && class != ratelimit.ClassAdminAuth {
		r.Middleware.Next()
		return
	}
	subject := ratelimit.Subject{ClientIP: bizctx.ClientIP(r.GetCtx())}
	if class == ratelimit.ClassOpenAPI || class == ratelimit.ClassOpenStream {
		subject.CredentialKind, subject.Credential = openAPICredential(r)
		if upload != "" && subject.Credential != "" {
			limits, _ := ratelimit.LimitsFor(upload, ratelimit.CredentialNone)
			if !allowRateLimit(r, rateLimiter.AllowKey(r.GetCtx(), "credential."+string(upload), subject.Credential, limits.PerUser, ratelimit.Window)) {
				return
			}
		}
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
	class := ratelimit.ClassFor(method, route)
	if upload := uploadClass(r, method, route, class); upload != "" && upload != class {
		if !allowRateLimit(r, rateLimiter.Allow(r.GetCtx(), upload, subject)) {
			return
		}
	}
	enforceRateLimit(r, class, subject)
}

// uploadClass 对分片单独计数。新增加的 multipart 入口（含门户和开放 API）也先受上传频率限制。
func uploadClass(r *ghttp.Request, method, route string, class ratelimit.Class) ratelimit.Class {
	if class == ratelimit.ClassAdminChunk || class == ratelimit.ClassAdminUpload {
		return class
	}
	mediaType, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";")
	key := method + " " + normalizePermissionPath(route)
	if uploadRoutes[key] || csvImportRoutes[key] || strings.EqualFold(strings.TrimSpace(mediaType), "multipart/form-data") {
		return ratelimit.ClassAdminUpload
	}
	return ""
}

func enforceRateLimit(r *ghttp.Request, class ratelimit.Class, subject ratelimit.Subject) {
	if allowRateLimit(r, rateLimiter.Allow(r.GetCtx(), class, subject)) {
		r.Middleware.Next()
	}
}

func allowRateLimit(r *ghttp.Request, decision ratelimit.Decision) bool {
	if decision.Allowed {
		return true
	}
	seconds := int(math.Ceil(decision.RetryAfter.Seconds()))
	r.Response.Header().Set("Retry-After", strconv.Itoa(max(1, seconds)))
	r.SetError(inputerror.New(consts.CodeTooManyRequests, "access.too_many_requests"))
	return false
}

// boundAPIRoute 返回本次请求匹配到的 /api 路由注册的方法和模板（如 GET /api/v1/configs/{appId}/{cluster}/{namespace}）。
// 方法取路由注册的方法而不是请求方法：GoFrame 为 OPTIONS 请求按 Access-Control-Request-Method 选路由；
// 只有注册为任意方法（ALL）的路由才用请求方法。
func boundAPIRoute(r *ghttp.Request) (method, route string, ok bool) {
	method, route, ok = boundRoute(r)
	return method, route, ok && strings.HasPrefix(route, "/api/")
}

// boundRoute 返回本次请求匹配到的路由注册的方法和模板，不限于 /api；没有匹配到路由处理器时 ok 为 false。
func boundRoute(r *ghttp.Request) (method, route string, ok bool) {
	handler := r.GetServeHandler()
	if handler == nil || handler.Handler == nil || handler.Handler.Router == nil {
		return "", "", false
	}
	router := handler.Handler.Router
	method = router.Method
	if method == "" || strings.EqualFold(method, anyRouteMethod) {
		method = r.Method
	}
	return strings.ToUpper(method), router.Uri, true
}

// anyRouteMethod 是 GoFrame 对未指定方法的路由登记的方法名。
const anyRouteMethod = "ALL"

// openAPICredential 取出开放接口凭据的定位标识（Token 的 Key ID 或 publicKey）；格式或签名不对时只按 IP 计数。
func openAPICredential(r *ghttp.Request) (ratelimit.CredentialKind, string) {
	token, ok := openAPIBearerToken(r)
	if !ok {
		return ratelimit.CredentialNone, ""
	}
	public, locator, ok := systemopenapi.ManagedAPICredentialLocator(r.GetCtx(), token, r.GetQuery("publicKey").String())
	switch {
	case !ok:
		return ratelimit.CredentialNone, ""
	case public:
		return ratelimit.CredentialPublic, locator
	default:
		return ratelimit.CredentialToken, locator
	}
}

var tenantRuntimeSvc = tenantruntime.New()
