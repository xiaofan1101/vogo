package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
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
	"GET /admin/dashboard/stats": {codes: []string{"dashboard:stats:view"}},

	"GET /admin/user/list":            {codes: []string{"system:user:list"}},
	"POST /admin/user/edit":           {createCode: "system:user:add", updateCode: "system:user:edit"},
	"POST /admin/user/delete":         {codes: []string{"system:user:delete"}},
	"POST /admin/user/status":         {codes: []string{"system:user:edit"}},
	"POST /admin/user/reset-password": {codes: []string{"system:user:resetPwd"}},

	"GET /admin/role/list":     {codes: []string{"system:role:list"}},
	"GET /admin/role/menu-ids": {codes: []string{"system:role:list"}},
	"POST /admin/role/edit":    {createCode: "system:role:add", updateCode: "system:role:edit"},
	"POST /admin/role/delete":  {codes: []string{"system:role:delete"}},
	"POST /admin/role/status":  {codes: []string{"system:role:edit"}},

	"GET /admin/menu/list":    {codes: []string{"system:menu:list"}},
	"POST /admin/menu/edit":   {createCode: "system:menu:add", updateCode: "system:menu:edit"},
	"POST /admin/menu/delete": {codes: []string{"system:menu:delete"}},

	"GET /admin/dept/list":    {codes: []string{"system:dept:list"}},
	"POST /admin/dept/edit":   {createCode: "system:dept:add", updateCode: "system:dept:edit"},
	"POST /admin/dept/delete": {codes: []string{"system:dept:delete"}},

	"GET /admin/post/list":    {codes: []string{"system:post:list"}},
	"POST /admin/post/edit":   {createCode: "system:post:add", updateCode: "system:post:edit"},
	"POST /admin/post/delete": {codes: []string{"system:post:delete"}},
	"POST /admin/post/status": {codes: []string{"system:post:edit"}},

	"GET /admin/dict-type/list":    {codes: []string{"system:dict-type:list"}},
	"POST /admin/dict-type/edit":   {createCode: "system:dict-type:add", updateCode: "system:dict-type:edit"},
	"POST /admin/dict-type/delete": {codes: []string{"system:dict-type:delete"}},
	"POST /admin/dict-type/status": {codes: []string{"system:dict-type:status"}},

	"GET /admin/dict-data/list":    {codes: []string{"system:dict-data:list"}},
	"GET /admin/dict-data/type":    {codes: []string{"system:dict-data:list"}},
	"POST /admin/dict-data/edit":   {createCode: "system:dict-data:add", updateCode: "system:dict-data:edit"},
	"POST /admin/dict-data/delete": {codes: []string{"system:dict-data:delete"}},
	"POST /admin/dict-data/status": {codes: []string{"system:dict-data:status"}},

	"GET /admin/config/list":    {codes: []string{"system:config:list"}},
	"GET /admin/config/key":     {codes: []string{"system:config:list"}},
	"POST /admin/config/edit":   {createCode: "system:config:add", updateCode: "system:config:edit"},
	"POST /admin/config/delete": {codes: []string{"system:config:delete"}},

	"GET /admin/app-config/list":    {codes: []string{"system:app-config:list"}},
	"GET /admin/app-config/key":     {codes: []string{"system:app-config:list"}},
	"POST /admin/app-config/edit":   {createCode: "system:app-config:add", updateCode: "system:app-config:edit"},
	"POST /admin/app-config/delete": {codes: []string{"system:app-config:delete"}},

	"GET /admin/attachment/list":     {codes: []string{"system:attachment:list"}},
	"GET /admin/attachment/sign-url": {codes: []string{"system:attachment:list"}},
	"POST /admin/attachment/upload":  {codes: []string{"system:attachment:upload"}},
	"POST /admin/attachment/delete":  {codes: []string{"system:attachment:delete"}},

	"GET /admin/app/list":    {codes: []string{"system:app:list"}},
	"POST /admin/app/edit":   {createCode: "system:app:add", updateCode: "system:app:edit"},
	"POST /admin/app/delete": {codes: []string{"system:app:delete"}},
	"POST /admin/app/status": {codes: []string{"system:app:status"}},

	"GET /admin/cron/list":    {codes: []string{"system:cron:list"}},
	"POST /admin/cron/edit":   {createCode: "system:cron:add", updateCode: "system:cron:edit"},
	"POST /admin/cron/delete": {codes: []string{"system:cron:delete"}},
	"POST /admin/cron/status": {codes: []string{"system:cron:status"}},

	"GET /admin/notice/list":    {codes: []string{"system:notice:list"}},
	"POST /admin/notice/edit":   {createCode: "system:notice:add", updateCode: "system:notice:edit"},
	"POST /admin/notice/delete": {codes: []string{"system:notice:delete"}},
	"POST /admin/notice/status": {codes: []string{"system:notice:status"}},

	"GET /admin/strategy/set/list":    {codes: []string{"strategy:set:list"}},
	"POST /admin/strategy/set/edit":   {createCode: "strategy:set:add", updateCode: "strategy:set:edit"},
	"POST /admin/strategy/set/delete": {codes: []string{"strategy:set:delete"}},
	"POST /admin/strategy/set/status": {codes: []string{"strategy:set:status"}},

	"GET /admin/data-integration/source/list":    {codes: []string{"data-integration:source:list"}},
	"POST /admin/data-integration/source/edit":   {createCode: "data-integration:source:add", updateCode: "data-integration:source:edit"},
	"POST /admin/data-integration/source/delete": {codes: []string{"data-integration:source:delete"}},
	"POST /admin/data-integration/source/status": {codes: []string{"data-integration:source:status"}},
	"POST /admin/data-integration/source/test":   {codes: []string{"data-integration:source:test"}},

	"GET /admin/data-integration/clean/list":    {codes: []string{"data-integration:clean:list"}},
	"POST /admin/data-integration/clean/edit":   {createCode: "data-integration:clean:add", updateCode: "data-integration:clean:edit"},
	"POST /admin/data-integration/clean/delete": {codes: []string{"data-integration:clean:delete"}},
	"POST /admin/data-integration/clean/status": {codes: []string{"data-integration:clean:status"}},
	"POST /admin/data-integration/clean/test":   {codes: []string{"data-integration:clean:test"}},
	"POST /admin/data-integration/clean/sample": {codes: []string{"data-integration:clean:sample"}},

	"GET /admin/data-integration/sink/list":    {codes: []string{"data-integration:sink:list"}},
	"POST /admin/data-integration/sink/edit":   {createCode: "data-integration:sink:add", updateCode: "data-integration:sink:edit"},
	"POST /admin/data-integration/sink/delete": {codes: []string{"data-integration:sink:delete"}},
	"POST /admin/data-integration/sink/status": {codes: []string{"data-integration:sink:status"}},
	"POST /admin/data-integration/sink/test":   {codes: []string{"data-integration:sink:test"}},

	"GET /admin/data-integration/field-template/list":    {codes: []string{"data-integration:field-template:list"}},
	"POST /admin/data-integration/field-template/edit":   {createCode: "data-integration:field-template:add", updateCode: "data-integration:field-template:edit"},
	"POST /admin/data-integration/field-template/delete": {codes: []string{"data-integration:field-template:delete"}},
	"POST /admin/data-integration/field-template/status": {codes: []string{"data-integration:field-template:status"}},

	"GET /admin/agent/list":       {codes: []string{"agent:list"}},
	"POST /admin/agent/approve":   {codes: []string{"agent:approve"}},
	"POST /admin/agent/dispatch":  {codes: []string{"agent:dispatch"}},
	"POST /admin/agent/reject":    {codes: []string{"agent:reject"}},
	"GET /admin/agent/field/list": {codes: []string{"agent:field:list"}},
	"GET /admin/agent/task/list":  {codes: []string{"agent:task:list"}},
	"GET /admin/agent/shard/list": {codes: []string{"agent:shard:list"}},

	"GET /admin/strategy/list":                 {codes: []string{"strategy:policy:list"}},
	"POST /admin/strategy/edit":                {createCode: "strategy:policy:add", updateCode: "strategy:policy:edit"},
	"POST /admin/strategy/delete":              {codes: []string{"strategy:policy:delete"}},
	"POST /admin/strategy/status":              {codes: []string{"strategy:policy:status"}},
	"POST /admin/strategy/test":                {codes: []string{"strategy:policy:test"}},
	"GET /admin/strategy/event-schema/list":    {codes: []string{"strategy:event-schema:list"}},
	"POST /admin/strategy/event-schema/edit":   {createCode: "strategy:event-schema:add", updateCode: "strategy:event-schema:edit"},
	"POST /admin/strategy/event-schema/delete": {codes: []string{"strategy:event-schema:delete"}},
	"POST /admin/strategy/event-schema/status": {codes: []string{"strategy:event-schema:status"}},
	"GET /admin/strategy/action/list":          {codes: []string{"strategy:action:list"}},
	"POST /admin/strategy/action/edit":         {createCode: "strategy:action:add", updateCode: "strategy:action:edit"},
	"POST /admin/strategy/action/delete":       {codes: []string{"strategy:action:delete"}},
	"POST /admin/strategy/action/status":       {codes: []string{"strategy:action:status"}},
	"GET /admin/strategy/log/list":             {codes: []string{"strategy:log:list"}},
	"GET /admin/strategy/ingest-log/list":      {codes: []string{"strategy:log:list"}},
	"GET /admin/strategy/output-log/list":      {codes: []string{"strategy:log:list"}},
	"GET /admin/strategy/event-queue/list":     {codes: []string{"strategy:log:list"}},
	"POST /admin/strategy/event-queue/retry":   {codes: []string{"strategy:log:retry"}},
	"GET /admin/strategy/runtime/stats":        {codes: []string{"strategy:log:list"}},

	"GET /admin/security/event/list":       {codes: []string{"security:event:list"}},
	"POST /admin/security/event/status":    {codes: []string{"security:event:status"}},
	"GET /admin/security/block-ip/list":    {codes: []string{"security:block-ip:list"}},
	"POST /admin/security/block-ip/edit":   {createCode: "security:block-ip:add", updateCode: "security:block-ip:edit"},
	"POST /admin/security/block-ip/delete": {codes: []string{"security:block-ip:delete"}},
	"POST /admin/security/account/unlock":  {codes: []string{"security:account:unlock"}},
	"GET /admin/security/stats":            {codes: []string{"security:stats"}},

	"GET /admin/member/list":            {codes: []string{"member:tenant-member:list"}},
	"POST /admin/member/edit":           {createCode: "member:tenant-member:add", updateCode: "member:tenant-member:edit"},
	"POST /admin/member/delete":         {codes: []string{"member:tenant-member:delete"}},
	"POST /admin/member/status":         {codes: []string{"member:tenant-member:status"}},
	"POST /admin/member/reset-password": {codes: []string{"member:tenant-member:reset-password"}},
	"POST /admin/member/points/adjust":  {codes: []string{"member:tenant-member:points"}},
	"GET /admin/member/level/list":      {codes: []string{"member:level:list"}},
	"POST /admin/member/level/edit":     {createCode: "member:level:add", updateCode: "member:level:edit"},
	"POST /admin/member/level/delete":   {codes: []string{"member:level:delete"}},
	"GET /admin/member/points-log/list": {codes: []string{"member:points-log:list"}},
	"GET /admin/member/login-log/list":  {codes: []string{"member:login-log:list"}},

	"GET /admin/cms/category/list":    {codes: []string{"cms:category:list"}},
	"POST /admin/cms/category/edit":   {createCode: "cms:category:add", updateCode: "cms:category:edit"},
	"POST /admin/cms/category/delete": {codes: []string{"cms:category:delete"}},
	"GET /admin/cms/article/list":     {codes: []string{"cms:article:list"}},
	"POST /admin/cms/article/edit":    {createCode: "cms:article:add", updateCode: "cms:article:edit"},
	"POST /admin/cms/article/delete":  {codes: []string{"cms:article:delete"}},
	"POST /admin/cms/article/status":  {codes: []string{"cms:article:edit"}},
	"GET /admin/cms/block/list":       {codes: []string{"cms:block:list"}},
	"POST /admin/cms/block/edit":      {createCode: "cms:block:add", updateCode: "cms:block:edit"},
	"POST /admin/cms/block/delete":    {codes: []string{"cms:block:delete"}},

	"GET /admin/system/cron-log/list":  {codes: []string{"system:cron-log:list"}},
	"GET /admin/system/migration/list": {codes: []string{"system:migration:list"}},
	"GET /admin/system/storage":        {codes: []string{"system:storage:list"}},

	"GET /admin/oper-log/list":     {codes: []string{"monitor:oper-log:list"}},
	"POST /admin/oper-log/delete":  {codes: []string{"monitor:oper-log:delete"}},
	"POST /admin/oper-log/clean":   {codes: []string{"monitor:oper-log:clean"}},
	"GET /admin/login-log/list":    {codes: []string{"monitor:login-log:list"}},
	"POST /admin/login-log/delete": {codes: []string{"monitor:login-log:delete"}},
	"POST /admin/login-log/clean":  {codes: []string{"monitor:login-log:clean"}},
	"GET /admin/online/list":       {codes: []string{"monitor:online:list"}},
	"POST /admin/online/kick":      {codes: []string{"monitor:online:kick"}},
	"GET /admin/monitor/info":      {codes: []string{"monitor:server:view"}},

	"GET /admin/gen/table/list":    {codes: []string{"dev:gen:list"}},
	"GET /admin/gen/schema/list":   {codes: []string{"dev:gen:list"}},
	"GET /admin/gen/column/list":   {codes: []string{"dev:gen:list"}},
	"GET /admin/gen/list":          {codes: []string{"dev:gen:list"}},
	"GET /admin/gen/detail":        {codes: []string{"dev:gen:detail"}},
	"GET /admin/gen/preview":       {codes: []string{"dev:gen:preview"}},
	"GET /admin/gen/selects":       {codes: []string{"dev:gen:list"}},
	"POST /admin/gen/edit":         {codes: []string{"dev:gen:edit"}},
	"POST /admin/gen/delete":       {codes: []string{"dev:gen:delete"}},
	"POST /admin/gen/sync-columns": {codes: []string{"dev:gen:sync"}},
	"POST /admin/gen/execute":      {codes: []string{"dev:gen:execute"}},
	"POST /admin/gen/create-table": {codes: []string{"dev:gen:edit"}},

	"GET /admin/platform/gen/table/list":    {codes: []string{"dev:gen:list"}},
	"GET /admin/platform/gen/schema/list":   {codes: []string{"dev:gen:list"}},
	"GET /admin/platform/gen/column/list":   {codes: []string{"dev:gen:list"}},
	"GET /admin/platform/gen/list":          {codes: []string{"dev:gen:list"}},
	"GET /admin/platform/gen/detail":        {codes: []string{"dev:gen:detail"}},
	"GET /admin/platform/gen/preview":       {codes: []string{"dev:gen:preview"}},
	"GET /admin/platform/gen/selects":       {codes: []string{"dev:gen:list"}},
	"POST /admin/platform/gen/edit":         {codes: []string{"dev:gen:edit"}},
	"POST /admin/platform/gen/delete":       {codes: []string{"dev:gen:delete"}},
	"POST /admin/platform/gen/sync-columns": {codes: []string{"dev:gen:sync"}},
	"POST /admin/platform/gen/execute":      {codes: []string{"dev:gen:execute"}},
	"POST /admin/platform/gen/create-table": {codes: []string{"dev:gen:edit"}},

	"GET /admin/tenant/package/list":         {codes: []string{"tenant:package:list"}},
	"GET /admin/tenant/package/detail":       {codes: []string{"tenant:package:detail"}},
	"GET /admin/tenant/package/sync-preview": {codes: []string{"tenant:package:sync-preview"}},
	"POST /admin/tenant/package/edit":        {codes: []string{"tenant:package:edit"}},
	"POST /admin/tenant/package/delete":      {codes: []string{"tenant:package:delete"}},
	"POST /admin/tenant/package/status":      {codes: []string{"tenant:package:status"}},
	"POST /admin/tenant/package/sync":        {codes: []string{"tenant:package:sync"}},

	"GET /admin/tenant/list":          {codes: []string{"tenant:list"}},
	"GET /admin/tenant/detail":        {codes: []string{"tenant:detail"}},
	"GET /admin/tenant/stats":         {codes: []string{"tenant:stats"}},
	"GET /admin/tenant/renew-records": {codes: []string{"tenant:renew-record:list"}},
	"POST /admin/tenant/edit":         {codes: []string{"tenant:edit"}},
	"POST /admin/tenant/delete":       {codes: []string{"tenant:delete"}},
	"POST /admin/tenant/status":       {codes: []string{"tenant:status"}},
	"POST /admin/tenant/quota":        {codes: []string{"tenant:quota"}},
	"POST /admin/tenant/renew":        {codes: []string{"tenant:renew"}},

	"GET /admin/platform/package/list":         {codes: []string{"tenant:package:list"}},
	"GET /admin/platform/package/detail":       {codes: []string{"tenant:package:detail"}},
	"GET /admin/platform/package/sync-preview": {codes: []string{"tenant:package:sync-preview"}},
	"POST /admin/platform/package/edit":        {codes: []string{"tenant:package:edit"}},
	"POST /admin/platform/package/delete":      {codes: []string{"tenant:package:delete"}},
	"POST /admin/platform/package/status":      {codes: []string{"tenant:package:status"}},
	"POST /admin/platform/package/sync":        {codes: []string{"tenant:package:sync"}},

	"GET /admin/platform/tenant/list":          {codes: []string{"tenant:list"}},
	"GET /admin/platform/tenant/detail":        {codes: []string{"tenant:detail"}},
	"GET /admin/platform/tenant/stats":         {codes: []string{"tenant:stats"}},
	"GET /admin/platform/tenant/renew-records": {codes: []string{"tenant:renew-record:list"}},
	"POST /admin/platform/tenant/edit":         {codes: []string{"tenant:edit"}},
	"POST /admin/platform/tenant/delete":       {codes: []string{"tenant:delete"}},
	"POST /admin/platform/tenant/status":       {codes: []string{"tenant:status"}},
	"POST /admin/platform/tenant/quota":        {codes: []string{"tenant:quota"}},
	"POST /admin/platform/tenant/renew":        {codes: []string{"tenant:renew"}},

	"GET /admin/platform/audit/list": {codes: []string{"platform:audit:list"}},

	"GET /admin/platform/commerce/subscription/list":    {codes: []string{"tenant:commerce:list"}},
	"GET /admin/platform/commerce/order/list":           {codes: []string{"tenant:commerce:list"}},
	"POST /admin/platform/commerce/order/create":        {codes: []string{"tenant:commerce:order"}},
	"POST /admin/platform/commerce/order/pay":           {codes: []string{"tenant:commerce:pay"}},
	"GET /admin/platform/commerce/payment/list":         {codes: []string{"tenant:commerce:list"}},
	"GET /admin/platform/commerce/payment/channel-list": {codes: []string{"tenant:commerce:pay"}},
	"GET /admin/platform/commerce/payment/config":       {codes: []string{"tenant:commerce:config"}},
	"POST /admin/platform/commerce/payment/config/save": {codes: []string{"tenant:commerce:config"}},
	"POST /admin/platform/commerce/payment/reconcile":   {codes: []string{"tenant:commerce:pay"}},
	"GET /admin/platform/commerce/refund/list":          {codes: []string{"tenant:commerce:pay"}},
	"POST /admin/platform/commerce/refund/create":       {codes: []string{"tenant:commerce:pay"}},
	"GET /admin/platform/commerce/invoice/list":         {codes: []string{"tenant:commerce:invoice"}},
	"POST /admin/platform/commerce/invoice/apply":       {codes: []string{"tenant:commerce:invoice"}},
	"POST /admin/platform/commerce/invoice/status":      {codes: []string{"tenant:commerce:invoice"}},
	"GET /admin/platform/commerce/contract/list":        {codes: []string{"tenant:commerce:contract"}},
	"POST /admin/platform/commerce/contract/save":       {codes: []string{"tenant:commerce:contract"}},
	"POST /admin/platform/commerce/contract/status":     {codes: []string{"tenant:commerce:contract"}},

	"GET /admin/platform/backup/list":     {codes: []string{"tenant:backup:list"}},
	"POST /admin/platform/backup/export":  {codes: []string{"tenant:backup:export"}},
	"POST /admin/platform/backup/restore": {codes: []string{"tenant:backup:restore"}},
	"GET /admin/platform/backup/download": {codes: []string{"tenant:backup:download"}},
}

// Permission 按菜单按钮权限码拦截后台写操作。
func Permission(r *ghttp.Request) {
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	if !canAccessPlatformControlPath(tenantId, r.URL.Path) {
		r.SetError(gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "无平台管理权限"))
		return
	}

	if isPermissionExemptRoute(r.Method, r.URL.Path) {
		r.Middleware.Next()
		return
	}

	codes, ok := permissionCodesForRoute(r.Method, r.URL.Path, isUpdatePermissionRequest(r))
	if !ok {
		service.Security().RecordPermissionDenied(r.GetCtx(), r.URL.Path, r.Method)
		r.SetError(gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "接口未配置权限规则"))
		return
	}

	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	allowed, err := service.Menu().HasAnyAccessCode(r.GetCtx(), userId, codes)
	if err != nil {
		r.SetError(gerror.NewCode(gcode.New(consts.CodeDbError, "", nil), "权限校验失败"))
		return
	}
	if !allowed {
		service.Security().RecordPermissionDenied(r.GetCtx(), r.URL.Path, r.Method)
		r.SetError(gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "无操作权限"))
		return
	}

	r.Middleware.Next()
}

func isPermissionExemptRoute(method, path string) bool {
	key := strings.ToUpper(method) + " " + normalizePermissionPath(path)
	switch key {
	case "POST /admin/auth/logout",
		"GET /admin/auth/codes",
		"GET /admin/user/info",
		"POST /admin/user/change-password",
		"GET /admin/menu/all":
		return true
	default:
		return false
	}
}

// ForcePasswordChange 在初始密码未修改前限制后台功能访问。
func ForcePasswordChange(r *ghttp.Request) {
	if isForcePasswordChangeExemptRoute(r.Method, r.URL.Path) {
		r.Middleware.Next()
		return
	}

	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	if tenantId == "" || userId == 0 {
		r.Middleware.Next()
		return
	}

	var row struct {
		MustChangePassword bool `json:"must_change_password"`
	}
	if err := service.Tenant().WithTenantContext(r.GetCtx(), tenantId, func(ctx context.Context) error {
		return g.DB().Ctx(ctx).Raw(
			`SELECT must_change_password FROM admin_user WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL`,
			userId, tenantId,
		).Scan(&row)
	}); err != nil {
		r.SetError(gerror.NewCode(gcode.New(consts.CodeDbError, "", nil), "校验初始密码状态失败"))
		return
	}
	if row.MustChangePassword {
		r.SetError(gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "请先修改初始密码"))
		return
	}
	r.Middleware.Next()
}

func isForcePasswordChangeExemptRoute(method, path string) bool {
	key := strings.ToUpper(method) + " " + normalizePermissionPath(path)
	switch key {
	case "POST /admin/auth/logout",
		"GET /admin/auth/codes",
		"GET /admin/user/info",
		"POST /admin/user/change-password",
		"GET /admin/menu/all":
		return true
	default:
		return false
	}
}

func requiresPermissionRule(method, path string) bool {
	return !isPermissionExemptRoute(method, path)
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
	if path == "/api/v1" {
		return "/"
	}
	if strings.HasPrefix(path, "/api/v1/") {
		path = strings.TrimPrefix(path, "/api/v1")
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
		strings.HasPrefix(path, "/admin/gen/") ||
		path == "/admin/platform" ||
		strings.HasPrefix(path, "/admin/platform/")
}

func canAccessPlatformControlPath(tenantId, path string) bool {
	return !isPlatformControlPath(path) || tenantId == "default"
}
