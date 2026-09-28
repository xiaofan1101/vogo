package middleware

import (
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	"vogo/internal/security/safelog"
	systemconfig "vogo/internal/service/system/config"
)

func MaintenanceGuard(r *ghttp.Request) {
	if isMaintenanceExemptRoute(r.Method, r.URL.Path) {
		r.Middleware.Next()
		return
	}
	enabled, err := systemconfig.Config().RuntimeBoolStrict(r.GetCtx(), "system.maintenance.enabled", false)
	if err != nil {
		g.Log().Errorf(r.GetCtx(), "读取系统维护配置失败 key=system.maintenance.enabled error=%s", safelog.DiagnosticError(err))
		r.SetError(gerror.NewCode(gcode.New(consts.CodeDbError, "", nil), "系统配置暂时不可用，请稍后重试"))
		return
	}
	if !enabled {
		r.Middleware.Next()
		return
	}
	messageValue, err := systemconfig.Config().RuntimeStringStrict(r.GetCtx(), "system.maintenance.message", "系统维护中，请稍后再试")
	if err != nil {
		g.Log().Errorf(r.GetCtx(), "读取系统维护配置失败 key=system.maintenance.message error=%s", safelog.DiagnosticError(err))
		messageValue = "系统维护中，请稍后再试"
	}
	message := strings.TrimSpace(messageValue)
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
