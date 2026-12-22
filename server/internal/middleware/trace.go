package middleware

import (
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/consts"
)

const requestIDHeader = "X-Request-Id"

var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)

// TraceID accepts a bounded caller-supplied request id or creates a safe one.
// The canonical value is available to downstream code through both context
// and the response header.
func TraceID(r *ghttp.Request) {
	responseTraceId(r)
	r.Middleware.Next()
}

func responseTraceId(r *ghttp.Request) string {
	traceID := strings.TrimSpace(r.GetCtxVar(consts.CtxKeyTraceId).String())
	if !requestIDPattern.MatchString(traceID) {
		traceID = normalizeOrGenerateTraceID(r.GetHeader(requestIDHeader))
	}
	r.Header.Set(requestIDHeader, traceID)
	r.Response.Header().Set(requestIDHeader, traceID)
	r.SetCtxVar(consts.CtxKeyTraceId, traceID)
	return traceID
}

func normalizeOrGenerateTraceID(value string) string {
	value = strings.TrimSpace(value)
	if requestIDPattern.MatchString(value) {
		return value
	}
	return guid.S()
}
