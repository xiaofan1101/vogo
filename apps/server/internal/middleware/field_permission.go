package middleware

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/fieldpolicy"
	systemservice "vogo/internal/service/system"
)

// FieldPermission executes after identity, tenant, action and account guards.
// Runtime scopes are always resolved from effective server-side roles.
func FieldPermission(r *ghttp.Request) {
	ctx := r.GetCtx()
	policy, err := systemservice.Role().CurrentFieldPolicy(ctx)
	if err != nil {
		r.SetError(err)
		return
	}
	key := r.Method + " " + normalizePermissionPath(r.URL.Path)
	route, registered := fieldpolicy.Catalog.Routes[key]
	r.SetCtx(fieldpolicy.With(ctx, policy, route.Resource))
	if registered {
		restored, err := systemservice.PrepareFieldParams(r.GetCtx(), route, r.GetRequestMap())
		if err != nil {
			r.SetError(err)
			return
		}
		for key, value := range restored {
			r.SetParam(key, value)
		}
	}
	r.Middleware.Next()
}
