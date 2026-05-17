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
