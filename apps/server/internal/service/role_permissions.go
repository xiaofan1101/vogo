package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/fieldpolicy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility"
)

func permissionConflict() error {
	return gerror.NewCode(gcode.New(consts.CodePermissionConflict, "", nil), "角色配置或授权目录已更新，请重新载入后合并修改；当前草稿已保留")
}

func permissionHash(value any) string {
	data, _ := json.Marshal(value)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func optionalPermissionJSON(values []string) *gjson.Json {
	if values == nil {
		return nil
	}
	values = slices.Clone(values)
	slices.Sort(values)
	return gjson.New(slices.Compact(values))
}

func loadRolePermissionSnapshotTx(ctx context.Context, tx gdb.TX, tenantID string, id int64, lock bool) (*model.RolePermissionSnapshot, error) {
	output := &model.RolePermissionSnapshot{MenuIds: []string{}}
	query := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: tenantID, Id: id}).
		Fields("id,name,code,is_builtin,data_scope,field_permissions,api_permissions,valid_from,valid_until,status,sort,remark,updated_at")
	if lock {
		query = query.LockUpdate()
	}
	if err := query.Scan(&output.Role); err != nil && !isNoRowsError(err) {
		return nil, err
	}
	if output.Role.Id == 0 {
		return nil, gerror.NewCode(gcode.CodeNotFound, "角色不存在或无权访问")
	}
	output.Role.FieldPermissions = fieldpolicy.NormalizeCodes(output.Role.FieldPermissions)
	if output.Role.FieldPermissions == nil {
		output.Role.FieldPermissions = []string{}
	}
	if output.Role.APIPermissions == nil {
		output.Role.APIPermissions = []string{}
	}
	ids, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Where(do.AdminRoleMenu{TenantId: tenantID, RoleId: id}).Fields("menu_id").Order("menu_id").Array()
	if err != nil {
		return nil, err
	}
	for _, value := range ids {
		output.MenuIds = append(output.MenuIds, value.String())
	}
	depts, err := dao.AdminRoleDept.Ctx(ctx).TX(tx).Where(do.AdminRoleDept{TenantId: tenantID, RoleId: id}).Fields("dept_id").Order("dept_id").Array()
	if err != nil {
		return nil, err
	}
	output.Role.DeptIds = []string{}
	for _, value := range depts {
		output.Role.DeptIds = append(output.Role.DeptIds, value.String())
	}
	output.Version = permissionHash(output)
	return output, nil
}

// Read classifications are explicit metadata. Unknown/new actions remain
// opt-in and never enter the bulk "grant read" set by a name heuristic.
var roleReadActions = map[string]bool{
	"agent-manager:ca:deleted:list":            true,
	"agent-manager:certificate:deleted:list":   true,
	"agent-manager:configuration:deleted:list": true,
	"agent-manager:configuration:list":         true,
	"agent-manager:connection:list":            true,
	"agent-manager:diagnostic:list":            true,
	"agent-manager:enrollment:deleted:list":    true,
	"agent-manager:environment:deleted:list":   true,
	"agent-manager:environment:list":           true,
	"agent-manager:node:deleted:list":          true,
	"agent-manager:node:list":                  true,
	"cms:article:deleted:list":                 true,
	"cms:article:list":                         true,
	"cms:block:deleted:list":                   true,
	"cms:block:list":                           true,
	"cms:category:deleted:list":                true,
	"cms:category:list":                        true,
	"cms:doc-category:deleted:list":            true,
	"cms:doc:deleted:list":                     true,
	"cms:doc:list":                             true,
	"cms:page:deleted:list":                    true,
	"cms:page:list":                            true,
	"config-center:access:deleted:list":        true,
	"config-center:access:list":                true,
	"config-center:app:deleted:list":           true,
	"config-center:app:list":                   true,
	"config-center:cluster:deleted:list":       true,
	"config-center:environment:deleted:list":   true,
	"config-center:instance:list":              true,
	"config-center:item:deleted:list":          true,
	"config-center:item:list":                  true,
	"config-center:link:deleted:list":          true,
	"config-center:namespace:deleted:list":     true,
	"config-center:release:list":               true,
	"dev:gen:deleted:list":                     true,
	"dev:gen:detail":                           true,
	"dev:gen:list":                             true,
	"dev:gen:preview":                          true,
	"job-center:alert-event:deleted:list":      true,
	"job-center:alert:deleted:list":            true,
	"job-center:alert:list":                    true,
	"job-center:attempt:deleted:list":          true,
	"job-center:configuration:list":            true,
	"job-center:dependency:deleted:list":       true,
	"job-center:execution:deleted:list":        true,
	"job-center:execution:list":                true,
	"job-center:job:deleted:list":              true,
	"job-center:job:list":                      true,
	"job-center:log:deleted:list":              true,
	"job-center:shard:deleted:list":            true,
	"member:balance:list":                      true,
	"member:checkin:list":                      true,
	"member:group:deleted:list":                true,
	"member:group:list":                        true,
	"member:level:deleted:list":                true,
	"member:level:list":                        true,
	"member:login-log:list":                    true,
	"member:menu:deleted:list":                 true,
	"member:menu:list":                         true,
	"member:notice:deleted:list":               true,
	"member:notice:list":                       true,
	"member:points-log:list":                   true,
	"member:tenant-member:deleted:list":        true,
	"member:tenant-member:list":                true,
	"monitor:alert-incident:deleted:list":      true,
	"monitor:alert-rule:deleted:list":          true,
	"monitor:alert-rule:list":                  true,
	"monitor:alert:list":                       true,
	"monitor:login-log:list":                   true,
	"monitor:online:list":                      true,
	"monitor:oper-log:list":                    true,
	"platform:audit:list":                      true,
	"sms:log:list":                             true,
	"sms:template:deleted:list":                true,
	"sms:template:list":                        true,
	"sms:variable:deleted:list":                true,
	"sms:variable:list":                        true,
	"system:app-config:deleted:list":           true,
	"system:app-config:list":                   true,
	"system:attachment:deleted:list":           true,
	"system:attachment:list":                   true,
	"system:config:deleted:list":               true,
	"system:config:list":                       true,
	"system:cron:deleted:list":                 true,
	"system:cron:list":                         true,
	"system:dept:deleted:list":                 true,
	"system:dept:list":                         true,
	"system:dict-data:deleted:list":            true,
	"system:dict-data:list":                    true,
	"system:dict-type:deleted:list":            true,
	"system:dict-type:list":                    true,
	"system:export-task:deleted:list":          true,
	"system:menu:deleted:list":                 true,
	"system:menu:list":                         true,
	"system:migration:list":                    true,
	"system:notice:deleted:list":               true,
	"system:notice:list":                       true,
	"system:post:deleted:list":                 true,
	"system:post:list":                         true,
	"system:queue:list":                        true,
	"system:role:deleted:list":                 true,
	"system:role:list":                         true,
	"system:storage:list":                      true,
	"system:user:deleted:list":                 true,
	"system:user:list":                         true,
	"tenant:backup:list":                       true,
	"tenant:commerce:list":                     true,
	"tenant:contract:deleted:list":             true,
	"tenant:deleted:list":                      true,
	"tenant:detail":                            true,
	"tenant:invoice:deleted:list":              true,
	"tenant:list":                              true,
	"tenant:order:deleted:list":                true,
	"tenant:package:deleted:list":              true,
	"tenant:package:detail":                    true,
	"tenant:package:list":                      true,
	"tenant:quota:deleted:list":                true,
	"tenant:renew-record:list":                 true,
	"tenant:stats":                             true,
	"tenant:subscription:deleted:list":         true,
}

func rolePermissionCatalogTx(ctx context.Context, tx gdb.TX, tenantID string) (*model.RolePermissionWorkspace, error) {
	output := &model.RolePermissionWorkspace{Menus: []model.RolePermissionMenu{}, Departments: []model.RolePermissionDept{}, Fields: Role().FieldPermissionCatalog().Resources, APIs: []model.OpenAPIPermission{}}
	apis, apiErr := managedRoleAPIsTx(ctx, tx, tenantID)
	if apiErr != nil {
		return nil, apiErr
	}
	output.APIs = apis
	var rows []entity.AdminMenu
	if err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantID}).
		Fields("id,pid,title,name,path,auth_code,type,status,sort").Order("sort,id").Limit(10000).Scan(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		allowed, reason := true, ""
		if tenantID != consts.DefaultTenantId && isProtectedPlatformMenuRow(row.AuthCode, row.Path) {
			allowed, reason = false, "platformOnly"
		}
		if row.Status != 1 {
			allowed, reason = false, "disabledMenu"
		}
		output.Menus = append(output.Menus, model.RolePermissionMenu{Id: strconv.FormatInt(row.Id, 10), Pid: strconv.FormatInt(row.Pid, 10), Title: row.Title, Name: row.Name, Path: row.Path, AuthCode: row.AuthCode, Type: row.Type, Status: row.Status, Assignable: allowed, Reason: reason, ReadOnly: isRegisteredReadAction(row.AuthCode)})
	}
	allowedResource := func(resource model.FieldPermissionResource) bool {
		for _, permission := range resource.Permissions {
			for _, menu := range output.Menus {
				if menu.Assignable && menu.AuthCode == permission {
					return true
				}
			}
		}
		return false
	}
	if tenantID != consts.DefaultTenantId {
		visible := []model.FieldPermissionResource{}
		for _, resource := range output.Fields {
			if allowedResource(resource) {
				visible = append(visible, resource)
			}
		}
		output.Fields = visible
		apis := []model.OpenAPIPermission{}
		for _, api := range output.APIs {
			prefix := "config-center:"
			if api.Code == OpenAPIJobTrigger {
				prefix = "job-center:"
			}
			for _, menu := range output.Menus {
				if menu.Assignable && strings.HasPrefix(menu.AuthCode, prefix) {
					apis = append(apis, api)
					break
				}
			}
		}
		output.APIs = apis
	}
	scope, err := Role().currentDataScopeTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	output.CanGrantAllData = scope.Scope == DataScopeAll
	var depts []struct {
		Id, Pid int64
		Name    string
	}
	if err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenantID}).Fields("id,pid,name").Order("sort,id").Limit(10000).Scan(&depts); err != nil {
		return nil, err
	}
	for _, dept := range depts {
		output.Departments = append(output.Departments, model.RolePermissionDept{Id: strconv.FormatInt(dept.Id, 10), Pid: strconv.FormatInt(dept.Pid, 10), Name: dept.Name, Assignable: scope.Scope == DataScopeAll || dataScopeAllowsDept(scope, dept.Id)})
	}
	output.CatalogVersion = permissionHash(output)
	return output, nil
}

func isRegisteredReadAction(code string) bool { return roleReadActions[code] }

func (s *sRole) PermissionWorkspace(ctx context.Context, id int64) (*model.RolePermissionWorkspace, error) {
	var output *model.RolePermissionWorkspace
	err := Tenant().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		var err error
		output, err = rolePermissionCatalogTx(ctx, tx, bizctx.TenantID(ctx))
		if err != nil {
			return err
		}
		if id == 0 {
			output.Snapshot = model.RolePermissionSnapshot{Role: model.RoleItem{Status: 1, DataScope: DataScopeSelf, DeptIds: []string{}, FieldPermissions: []string{}, APIPermissions: []string{}}, MenuIds: []string{}}
			return nil
		}
		snapshot, err := loadRolePermissionSnapshotTx(ctx, tx, bizctx.TenantID(ctx), id, true)
		if err != nil {
			return err
		}
		output.Snapshot = *snapshot
		return nil
	})
	return output, err
}

func normalizeRoleMenuIdsTx(ctx context.Context, tx gdb.TX, tenantID string, ids []int64) ([]int64, error) {
	var rows []struct{ Id, Pid int64 }
	if err := dao.AdminMenu.Ctx(ctx).TX(tx).Fields("id,pid").Where(do.AdminMenu{TenantId: tenantID}).Limit(10000).Scan(&rows); err != nil {
		return nil, err
	}
	parents := make(map[int64]int64, len(rows))
	for _, row := range rows {
		parents[row.Id] = row.Pid
	}
	return normalizeRoleMenuIds(ids, parents)
}

func normalizeRoleMenuIds(ids []int64, parents map[int64]int64) ([]int64, error) {
	all := map[int64]bool{}
	for _, id := range ids {
		visited := map[int64]bool{}
		for id != 0 {
			parent, ok := parents[id]
			if !ok || visited[id] {
				return nil, fieldPermissionInputError("菜单不存在或层级关系无效")
			}
			visited[id], all[id] = true, true
			id = parent
		}
	}
	result := make([]int64, 0, len(all))
	for id := range all {
		result = append(result, id)
	}
	slices.Sort(result)
	return result, nil
}

func recordRolePermissionAuditTx(ctx context.Context, tx gdb.TX, before, after *model.RolePermissionSnapshot) error {
	change := struct {
		TraceID       string `json:"traceId"`
		Before, After *model.RolePermissionSnapshot
	}{bizctx.Current(ctx).TraceID, before, after}
	data, err := json.Marshal(change)
	if err != nil {
		return err
	}
	_, err = dao.SysLog.Ctx(ctx).TX(tx).Data(do.SysLog{Id: utility.GenID(), TenantId: bizctx.TenantID(ctx), UserId: bizctx.UserID(ctx), Username: bizctx.Current(ctx).Username, Title: "角色权限变更", Method: "POST", Url: "/admin/role/permissions", RequestBody: string(data), Status: 1}).Insert()
	return err
}

func (s *sRole) APIRoleOptions(ctx context.Context) ([]model.APIRoleOption, error) {
	output := []model.APIRoleOption{}
	err := Tenant().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		return dao.AdminRole.Ctx(ctx).TX(tx).Fields("id,name,api_permissions").Where(do.AdminRole{TenantId: bizctx.TenantID(ctx), Status: 1}).Where("(valid_from IS NULL OR valid_from <= NOW()) AND (valid_until IS NULL OR valid_until >= NOW())").Order("sort,id").Limit(1000).Scan(&output)
	})
	return output, err
}

func validateWorkspaceGrants(catalog *model.RolePermissionWorkspace, before *model.RolePermissionSnapshot, input *model.RoleEditInput) error {
	allowedFields := map[string]bool{}
	for _, r := range catalog.Fields {
		for _, f := range r.Fields {
			for _, mode := range f.AllowedModes {
				allowedFields[r.Code+"."+f.Code+":"+mode] = true
			}
		}
	}
	for _, code := range input.FieldPermissions {
		if code != "*" && !allowedFields[code] {
			return fieldPermissionInputError("字段不在当前租户可授权范围")
		}
	}
	allowedAPIs := map[string]bool{}
	for _, api := range catalog.APIs {
		allowedAPIs[api.Code] = true
	}
	for _, code := range input.APIPermissions {
		if !allowedAPIs[code] && (before == nil || !slices.Contains(before.Role.APIPermissions, code)) {
			return fieldPermissionInputError("开放 API 不在当前租户可授权范围")
		}
	}
	previous := map[string]bool{}
	if before != nil {
		for _, id := range before.MenuIds {
			previous[id] = true
		}
	}
	for _, id := range input.MenuIds {
		for _, menu := range catalog.Menus {
			if menu.Id == strconv.FormatInt(id, 10) && !menu.Assignable && !previous[menu.Id] {
				return fieldPermissionInputError("菜单已停用或不允许授权")
			}
		}
	}
	return nil
}
