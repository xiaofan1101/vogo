package middleware

import (
	"strings"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
)

// BusinessContext copies transport metadata into the standard context used by
// business services. Authentication and tenant resolution enrich it later.
func BusinessContext(r *ghttp.Request) {
	syncBusinessContext(r, businessContextValues(r))
	r.Middleware.Next()
}

func businessContextValues(r *ghttp.Request) bizctx.Values {
	return bizctx.Values{
		TraceID:   strings.TrimSpace(r.GetCtxVar(consts.CtxKeyTraceId).String()),
		ClientIP:  clientIPResolver.Load().Resolve(r.Request),
		UserAgent: strings.TrimSpace(r.UserAgent()),
		Host:      strings.TrimSpace(r.Host),
	}
}

func syncBusinessContext(r *ghttp.Request, values bizctx.Values) {
	r.SetCtx(bizctx.WithValues(r.GetCtx(), values))
}
