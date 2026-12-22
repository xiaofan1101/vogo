package middleware

import (
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/library/directory"
	"vogo/internal/library/i18n"
	"vogo/internal/library/requestorigin"
	systemopenapi "vogo/internal/service/system/openapi"
)

// CORS 跨域资源共享中间件
func CORS(r *ghttp.Request) {
	// This exact route accepts signed IdP form posts, never cookie authentication.
	// No credentialed CORS response is granted; all session APIs retain origin checks.
	if r.Method == http.MethodPost && r.URL.Path == directory.SAMLACSPath {
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/x-www-form-urlencoded" || r.URL.RawQuery != "" {
			r.Response.WriteStatus(http.StatusUnsupportedMediaType)
			r.ExitAll()
			return
		}
		r.Body = http.MaxBytesReader(r.Response.BufferWriter, r.Body, 3*directory.MaxSAMLResponse+512)
		r.Middleware.Next()
		return
	}
	if browserProtocolCallback(r) {
		r.Middleware.Next()
		return
	}
	origin := r.GetHeader("Origin")
	// OPTIONS 请求一律在这里结束，永不进入后续中间件和处理器：GoFrame 按 Access-Control-Request-Method 为 OPTIONS 选中
	// 真实路由并照常执行处理器，而权限、租户只读判断、操作日志等按请求方法判断，放行就能用 OPTIONS 执行一个按别的方法检查的接口。
	preflight := r.Method == http.MethodOptions
	method := r.Method
	if preflight {
		method = r.GetHeader("Access-Control-Request-Method")
	}
	if origin != "" && systemopenapi.OpenAPICodeForURL(method, r.URL.Path) != "" {
		// Managed APIs never authenticate with ambient cookies. Explicit Bearer tokens
		// and public publications can be consumed by browser-based external clients.
		r.Response.Header().Set("Access-Control-Allow-Origin", "*")
		r.Response.Header().Set("Access-Control-Allow-Methods", method)
		r.Response.Header().Set("Access-Control-Allow-Headers", "Authorization,Content-Type,Accept,X-Request-Id")
		r.Response.Header().Set("Access-Control-Expose-Headers", corsExposeHeaders)
		if preflight {
			endOptionsRequest(r, http.StatusNoContent)
			return
		}
		r.Middleware.Next()
		return
	}
	if origin == "" {
		if preflight {
			// 没有 Origin 的 OPTIONS 不是浏览器预检，不需要任何 CORS 响应头。
			endOptionsRequest(r, http.StatusNoContent)
			return
		}
		r.Middleware.Next()
		return
	}
	if !allowRequestOrigin(r) {
		r.Response.Status = http.StatusForbidden
		r.Response.WriteJson(JsonResponse{
			Code:      gcode.CodeSecurityReason.Code(),
			Reason:    "common.untrusted_origin",
			Message:   i18n.T(r.GetCtx(), "common.untrusted_origin", nil),
			Timestamp: time.Now().UnixMilli(),
			TraceId:   responseTraceId(r),
		})
		r.ExitAll()
		return
	}

	r.Response.Header().Add("Vary", "Origin")
	r.Response.CORS(ghttp.CORSOptions{
		AllowOrigin:      origin,
		AllowCredentials: "true",
		ExposeHeaders:    corsExposeHeaders,
		MaxAge:           600,
		AllowMethods:     "GET,POST,PUT,PATCH,DELETE,OPTIONS",
		AllowHeaders:     "Authorization,Content-Type,Accept,Accept-Language,X-Tenant-Id,X-Request-Id,X-Device-Id",
	})
	if preflight {
		// GoFrame 的 CORS 对 OPTIONS 已经以 200 结束请求；这里显式结束，不依赖框架行为。
		r.ExitAll()
		return
	}
	r.Middleware.Next()
}

// 浏览器会话接口在预检和实际请求中都只接受同源来源。其他接口仍按平台 CORS 设置判断。
func allowRequestOrigin(r *ghttp.Request) bool {
	_, route, ok := boundRoute(r)
	if ok && (strings.HasPrefix(route, "/api/v1/admin/") || strings.HasPrefix(route, "/api/v1/member/")) {
		return requestorigin.AllowsBrowserSession(r.Request) && requestorigin.IsSameOrigin(r.Request)
	}
	return requestorigin.IsTrustedRequest(r.GetCtx(), r.Request)
}

// corsExposeHeaders 是跨域响应允许前端读取的响应头：请求号，以及限流 429 的 Retry-After（前端按它退避重试）。
const corsExposeHeaders = requestIDHeader + ",Retry-After"

// endOptionsRequest 以给定状态结束 OPTIONS 请求，不写响应体、不进入后续中间件和处理器。
func endOptionsRequest(r *ghttp.Request, status int) {
	r.Response.WriteHeader(status)
	r.ExitAll()
}
