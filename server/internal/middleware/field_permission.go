package middleware

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/library/fieldpolicy"
	systemaccess "vogo/internal/service/system/access"
)

// FieldPermission executes after identity, tenant, action and account guards.
// Runtime scopes are always resolved from effective server-side roles.
// The guard reads submitted values from GetRequestMap, so it first rejects
// parameter spellings that GoFrame would bind differently (see ambiguousRequestParams);
// the guard itself expands object parameters submitted as JSON strings the way
// GoFrame decodes them (fieldpolicy.ExpandParams).
func FieldPermission(r *ghttp.Request) {
	if err := ambiguousRequestParams(r); err != nil {
		r.SetError(err)
		return
	}
	ctx := r.GetCtx()
	key := r.Method + " " + normalizePermissionPath(r.URL.Path)
	route, registered := fieldpolicy.Catalog.Routes[key]
	policy, err := systemaccess.FieldPolicyForResource(ctx, route.Resource)
	if err != nil {
		r.SetError(err)
		return
	}
	r.SetCtx(fieldpolicy.With(ctx, policy, route.Resource))
	if registered {
		restored, err := systemaccess.PrepareFieldParams(r.GetCtx(), route, r.GetRequestMap())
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
