package middleware

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/base/inputerror"
	"vogo/internal/consts"
)

func PlatformOnly(r *ghttp.Request) {
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	if !canAccessPlatformOnly(tenantId) {
		r.SetError(inputerror.New(consts.CodeNoPermission, "tenancy.platform_only"))
		return
	}
	r.Middleware.Next()
}

func canAccessPlatformOnly(tenantId string) bool {
	return tenantId == "default"
}
