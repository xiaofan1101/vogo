package middleware

import (
	"time"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/bizctx"
	monitorservice "vogo/internal/service/monitor"
)

// Telemetry records bounded request metadata after the response has been
// finalized. It never reads request or response bodies.
func Telemetry(r *ghttp.Request) {
	startedAt := time.Now()
	r.Middleware.Next()
	requestContext := bizctx.Current(r.GetCtx())
	monitorservice.MonitorTelemetry().Observe(
		requestContext.TenantID,
		r.Method,
		r.URL.Path,
		r.Response.Status,
		time.Since(startedAt),
	)
}
