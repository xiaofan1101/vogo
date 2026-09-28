package middleware

import (
	"mime"
	"net/http"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/security/directory"
	"vogo/internal/security/requestorigin"
	systemservice "vogo/internal/service/system"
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
	origin := r.GetHeader("Origin")
	method := r.Method
	if method == http.MethodOptions {
		method = r.GetHeader("Access-Control-Request-Method")
	}
	if origin != "" && systemservice.OpenAPICodeForURL(method, r.URL.Path) != "" {
		// Managed APIs never authenticate with ambient cookies. Explicit Bearer tokens
		// and public publications can be consumed by browser-based external clients.
		r.Response.Header().Set("Access-Control-Allow-Origin", "*")
		r.Response.Header().Set("Access-Control-Allow-Methods", method)
		r.Response.Header().Set("Access-Control-Allow-Headers", "Authorization,Content-Type,Accept,X-Request-Id")
		r.Response.Header().Set("Access-Control-Expose-Headers", requestIDHeader)
		if r.Method == http.MethodOptions {
			r.Response.WriteStatus(http.StatusNoContent)
			r.ExitAll()
			return
		}
		r.Middleware.Next()
		return
	}
	if origin == "" {
		r.Middleware.Next()
		return
	}
	if !requestorigin.IsTrustedRequest(r.GetCtx(), r.Request) {
		r.Response.Status = http.StatusForbidden
		r.Response.WriteJson(JsonResponse{
			Code:      gcode.CodeSecurityReason.Code(),
			Message:   "跨域来源不受信任",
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
		ExposeHeaders:    requestIDHeader,
		MaxAge:           600,
		AllowMethods:     "GET,POST,PUT,PATCH,DELETE,OPTIONS",
		AllowHeaders:     "Authorization,Content-Type,Accept,Accept-Language,X-Tenant-Id,X-Request-Id",
	})
	r.Middleware.Next()
}
