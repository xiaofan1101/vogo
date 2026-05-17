package middleware

import (
	"net/http"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	"vogo/internal/service"
)

type permissionRule struct {
	codes      []string
	createCode string
	updateCode string
}

var permissionRules = map[string]permissionRule{
	"POST /admin/user/edit":           {createCode: "system:user:add", updateCode: "system:user:edit"},
	"POST /admin/user/delete":         {codes: []string{"system:user:delete"}},
	"POST /admin/user/status":         {codes: []string{"system:user:edit"}},
	"POST /admin/user/reset-password": {codes: []string{"system:user:resetPwd"}},

	"POST /admin/role/edit":   {createCode: "system:role:add", updateCode: "system:role:edit"},
	"POST /admin/role/delete": {codes: []string{"system:role:delete"}},
	"POST /admin/role/status": {codes: []string{"system:role:edit"}},

	"POST /admin/menu/edit":   {createCode: "system:menu:add", updateCode: "system:menu:edit"},
	"POST /admin/menu/delete": {codes: []string{"system:menu:delete"}},

	"POST /admin/dept/edit":   {createCode: "system:dept:add", updateCode: "system:dept:edit"},
	"POST /admin/dept/delete": {codes: []string{"system:dept:delete"}},

	"POST /admin/post/edit":   {createCode: "system:post:add", updateCode: "system:post:edit"},
	"POST /admin/post/delete": {codes: []string{"system:post:delete"}},
	"POST /admin/post/status": {codes: []string{"system:post:edit"}},

	"POST /admin/dict-type/edit":   {createCode: "system:dict-type:add", updateCode: "system:dict-type:edit"},
	"POST /admin/dict-type/delete": {codes: []string{"system:dict-type:delete"}},
	"POST /admin/dict-type/status": {codes: []string{"system:dict-type:status"}},

	"POST /admin/dict-data/edit":   {createCode: "system:dict-data:add", updateCode: "system:dict-data:edit"},
	"POST /admin/dict-data/delete": {codes: []string{"system:dict-data:delete"}},
	"POST /admin/dict-data/status": {codes: []string{"system:dict-data:status"}},

	"POST /admin/config/edit":   {createCode: "system:config:add", updateCode: "system:config:edit"},
	"POST /admin/config/delete": {codes: []string{"system:config:delete"}},

	"POST /admin/attachment/upload": {codes: []string{"system:attachment:upload"}},
	"POST /admin/attachment/delete": {codes: []string{"system:attachment:delete"}},

	"POST /admin/cron/edit":   {createCode: "system:cron:add", updateCode: "system:cron:edit"},
	"POST /admin/cron/delete": {codes: []string{"system:cron:delete"}},
	"POST /admin/cron/status": {codes: []string{"system:cron:status"}},

	"POST /admin/notice/edit":   {createCode: "system:notice:add", updateCode: "system:notice:edit"},
	"POST /admin/notice/delete": {codes: []string{"system:notice:delete"}},
	"POST /admin/notice/status": {codes: []string{"system:notice:status"}},

	"POST /admin/oper-log/delete":  {codes: []string{"monitor:oper-log:delete"}},
	"POST /admin/oper-log/clean":   {codes: []string{"monitor:oper-log:clean"}},
	"POST /admin/login-log/delete": {codes: []string{"monitor:login-log:delete"}},
	"POST /admin/login-log/clean":  {codes: []string{"monitor:login-log:clean"}},
	"POST /admin/online/kick":      {codes: []string{"monitor:online:kick"}},

	"POST /admin/gen/edit":         {codes: []string{"dev:gen:edit"}},
	"POST /admin/gen/delete":       {codes: []string{"dev:gen:delete"}},
	"POST /admin/gen/sync-columns": {codes: []string{"dev:gen:sync"}},
	"POST /admin/gen/execute":      {codes: []string{"dev:gen:execute"}},

	"POST /admin/tenant/package/edit":   {codes: []string{"tenant:package:edit"}},
	"POST /admin/tenant/package/delete": {codes: []string{"tenant:package:delete"}},
	"POST /admin/tenant/package/status": {codes: []string{"tenant:package:status"}},

	"POST /admin/tenant/edit":   {codes: []string{"tenant:edit"}},
	"POST /admin/tenant/delete": {codes: []string{"tenant:delete"}},
	"POST /admin/tenant/status": {codes: []string{"tenant:status"}},
	"POST /admin/tenant/quota":  {codes: []string{"tenant:quota"}},
}

// Permission 按菜单按钮权限码拦截后台写操作。
func Permission(r *ghttp.Request) {
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	if !canAccessPlatformControlPath(tenantId, r.URL.Path) {
		r.SetError(gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "无平台管理权限"))
		return
	}

	codes, ok := permissionCodesForRoute(r.Method, r.URL.Path, isUpdatePermissionRequest(r))
	if !ok {
		r.Middleware.Next()
		return
	}

	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	allowed, err := service.Menu().HasAnyAccessCode(r.GetCtx(), userId, codes)
	if err != nil {
		r.SetError(gerror.NewCode(gcode.New(consts.CodeDbError, "", nil), "权限校验失败"))
		return
	}
	if !allowed {
		r.SetError(gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "无操作权限"))
		return
	}

	r.Middleware.Next()
}

func permissionCodesForRoute(method, path string, isUpdate bool) ([]string, bool) {
	key := strings.ToUpper(method) + " " + normalizePermissionPath(path)
	rule, ok := permissionRules[key]
	if !ok {
		return nil, false
	}

	if rule.createCode != "" || rule.updateCode != "" {
		if isUpdate {
			return []string{rule.updateCode}, true
		}
		return []string{rule.createCode}, true
	}

	return rule.codes, len(rule.codes) > 0
}

func normalizePermissionPath(path string) string {
	if path == "" {
		return "/"
	}
	if path != "/" {
		path = strings.TrimRight(path, "/")
	}
	return path
}

func isUpdatePermissionRequest(r *ghttp.Request) bool {
	if r.Method != http.MethodPost {
		return false
	}

	id := strings.TrimSpace(r.Get("id").String())
	return id != "" && id != "0"
}

func isPlatformControlPath(path string) bool {
	path = normalizePermissionPath(path)
	return path == "/admin/tenant" ||
		strings.HasPrefix(path, "/admin/tenant/") ||
		path == "/admin/gen" ||
		strings.HasPrefix(path, "/admin/gen/")
}

func canAccessPlatformControlPath(tenantId, path string) bool {
	return !isPlatformControlPath(path) || tenantId == "default"
}
