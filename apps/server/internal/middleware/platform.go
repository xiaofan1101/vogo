package middleware

import (
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
)

func PlatformOnly(r *ghttp.Request) {
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	if !canAccessPlatformOnly(tenantId) {
		r.SetError(gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "仅平台租户可访问"))
		return
	}
	r.Middleware.Next()
}

func canAccessPlatformOnly(tenantId string) bool {
	return tenantId == "default"
}
