package middleware

import (
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/safelog"
	systemconfig "vogo/internal/service/system/config"
)

// MaintenanceGuard 在维护期间拦截后台请求：平台租户以外先看平台的全局维护，再看租户自己的维护。
// 读取维护配置失败时拒绝请求，不在状态未知时放行。
func MaintenanceGuard(r *ghttp.Request) {
	if isMaintenanceBootstrapRoute(r.Method, r.URL.Path) {
		r.Middleware.Next()
		return
	}
	state, err := systemconfig.Config().MaintenanceStrict(r.GetCtx(), bizctx.TenantIDOrDefault(r.GetCtx()))
	if err != nil {
		g.Log().Errorf(r.GetCtx(), "读取系统维护配置失败 error=%s", safelog.DiagnosticError(err))
		r.SetError(inputerror.New(consts.CodeDbError, "access.config_unavailable"))
		return
	}
	if maintenanceAllows(state, r.Method, r.URL.Path) {
		r.Middleware.Next()
		return
	}
	r.SetError(maintenanceError(state))
}

// maintenanceError 是维护期间拒绝请求的报错：管理员填写的提示是数据，原样返回；没有填写时返回按请求语言翻译的默认提示。
func maintenanceError(state systemconfig.Maintenance) error {
	if state.Message == "" {
		return inputerror.New(consts.CodeNoPermission, systemconfig.DefaultMaintenanceMessageKey)
	}
	return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), state.Message)
}

// maintenanceAllows 判断维护期间这个请求能否继续：页面初始化和退出始终放行；
// 租户维护时还放行系统参数，管理员才能关掉维护；全局维护只能由平台关闭，租户的系统参数也不放行。
func maintenanceAllows(state systemconfig.Maintenance, method, path string) bool {
	if !state.Enabled || isMaintenanceBootstrapRoute(method, path) {
		return true
	}
	return !state.Global && isMaintenanceSettingsRoute(method, path)
}

func isMaintenanceBootstrapRoute(method, path string) bool {
	switch strings.ToUpper(method) + " " + normalizePermissionPath(path) {
	case "GET /admin/user/info",
		"GET /admin/menu/all",
		"GET /admin/auth/codes",
		"POST /admin/auth/logout",
		// 维护期间锁屏的管理员要能解锁，否则只能退出重登。
		"POST /admin/auth/unlock",
		// 必须先改初始密码的管理员不改密就打不开系统参数，也就关不掉租户维护。
		"POST /admin/user/change-password":
		return true
	default:
		return false
	}
}

func isMaintenanceSettingsRoute(method, path string) bool {
	switch strings.ToUpper(method) + " " + normalizePermissionPath(path) {
	case "GET /admin/config/settings", "POST /admin/config/settings":
		return true
	default:
		return false
	}
}
