package middleware

import (
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	"vogo/internal/service"
)

func MaintenanceGuard(r *ghttp.Request) {
	if isMaintenanceExemptRoute(r.Method, r.URL.Path) {
		r.Middleware.Next()
		return
	}
	if !service.Config().RuntimeBool(r.GetCtx(), "system.maintenance.enabled", "", false) {
		r.Middleware.Next()
		return
	}
	message := strings.TrimSpace(service.Config().RuntimeString(r.GetCtx(), "system.maintenance.message", "", "系统维护中，请稍后再试"))
	if message == "" {
		message = "系统维护中，请稍后再试"
	}
	r.SetError(gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), message))
}

func isMaintenanceExemptRoute(method, path string) bool {
	key := strings.ToUpper(method) + " " + normalizePermissionPath(path)
	switch key {
	case "GET /admin/user/info",
		"GET /admin/menu/all",
		"GET /admin/auth/codes",
		"POST /admin/auth/logout",
		"GET /admin/config/list",
		"GET /admin/config/key",
		"POST /admin/config/edit":
		return true
	default:
		return false
	}
}
