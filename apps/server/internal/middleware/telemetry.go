package middleware

import (
	"net/http"
	"time"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/library/bizctx"
	monitorservice "vogo/internal/service/monitor"
)

// Telemetry records bounded request metadata after the response has been
// finalized. It never reads request or response bodies. Requests are labelled
// by the matched route template rather than the raw path, so arbitrary paths
// cannot inflate the statistics; unmatched requests share one label.
func Telemetry(r *ghttp.Request) {
	startedAt := time.Now()
	r.Middleware.Next()
	requestContext := bizctx.Current(r.GetCtx())
	route := ""
	if r.Router != nil && r.Response.Status != http.StatusNotFound {
		route = r.Router.Uri
	}
	monitorservice.MonitorTelemetry().Observe(
		requestContext.TenantID,
		r.Method,
		route,
		r.Response.Status,
		time.Since(startedAt),
	)
}
