package role

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gcode"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	systemguard "vogo/internal/service/system/guard"
	systemopenapi "vogo/internal/service/system/openapi"
	systemorg "vogo/internal/service/system/org"
)

func permissionConflict() error {
	return inputerror.New(consts.CodePermissionConflict, "role_permission.conflict")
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

func LoadRolePermissionSnapshotTx(ctx context.Context, tx gdb.TX, tenantID string, id int64, lock bool) (*model.RolePermissionSnapshot, error) {
	output := &model.RolePermissionSnapshot{MenuIds: []string{}}
	query := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: tenantID, Id: id}).
		Fields("id,name,code,is_builtin,data_scope,field_permissions,api_permissions,valid_from,valid_until,status,sort,remark,updated_at")
	if lock {
		query = query.LockUpdate()
	}
	if err := query.Scan(&output.Role); err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	if output.Role.Id == 0 {
		return nil, inputerror.New(gcode.CodeNotFound.Code(), "role_permission.role_unavailable")
	}
	if err := fieldpolicy.Validate(output.Role.FieldPermissions); err != nil {
		return nil, err
	}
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
	"agent-manager:profiling:list":             true,
	"agent-manager:enrollment:deleted:list":    true,
	"agent-manager:environment:deleted:list":   true,
	"agent-manager:environment:list":           true,
	"agent-manager:node:deleted:list":          true,
	"agent-manager:node:list":                  true,
	"cms:article:deleted:list":                 true,
	"cms:article:list":                         true,
	"cms:doc-category:deleted:list":            true,
	"cms:doc:deleted:list":                     true,
	"cms:doc:list":                             true,
	"cms:site:view":                            true,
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
	"job-center:alert:deleted:list":            true,
	"job-center:alert:list":                    true,
	"job-center:configuration:list":            true,
	"job-center:dependency:deleted:list":       true,
	"job-center:execution:list":                true,
	"job-center:job:deleted:list":              true,
	"job-center:job:list":                      true,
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
	"monitor:alert-rule:deleted:list":          true,
	"monitor:alert-rule:list":                  true,
	"monitor:alert:list":                       true,
	"server-center:profiling:list":             true,
	"server-center:node:list":                  true,
	"security:admin-alert:list":                true,
	"security:member-alert:list":               true,
	"security:login-policy:list":               true,
	"security:ip-allowlist:list":               true,
	"platform:ip-blocklist:list":               true,
	"platform:network-security:list":           true,
	"system:log-forward:list":                  true,
	"security:login-log:list":                  true,
	"security:online:list":                     true,
	"security:oper-log:list":                   true,
	"sms:log:list":                             true,
	"sms:template:deleted:list":                true,
	"sms:template:list":                        true,
	"system:attachment:deleted:list":           true,
	"system:attachment:list":                   true,
	"system:config:list":                       true,
	"system:cron:deleted:list":                 true,
	"system:cron:list":                         true,
	"system:dept:deleted:list":                 true,
	"system:dept:list":                         true,
	"system:dept:members":                      true,
	"system:dict-data:deleted:list":            true,
	"system:dict-data:list":                    true,
	"system:dict-type:deleted:list":            true,
	"system:dict-type:list":                    true,
	"system:menu:deleted:list":                 true,
	"system:menu:list":                         true,
	"system:notice:deleted:list":               true,
	"system:notice:list":                       true,
	"system:post:deleted:list":                 true,
	"system:post:list":                         true,
	"system:queue:list":                        true,
	"system:role:deleted:list":                 true,
	"system:role:list":                         true,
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
	"tenant:renew-record:list":                 true,
	"tenant:stats":                             true,
}

func rolePermissionCatalogTx(ctx context.Context, tx gdb.TX, tenantID string) (*model.RolePermissionWorkspace, error) {
	output := &model.RolePermissionWorkspace{Menus: []model.RolePermissionMenu{}, Fields: systemaccess.LocalizeFieldResources(ctx, systemaccess.FieldPermissionCatalog().Resources), APIs: []model.OpenAPIPermission{}}
	apis, apiErr := systemopenapi.ManagedRoleAPIsTx(ctx, tx, tenantID)
	if apiErr != nil {
		return nil, apiErr
	}
	output.APIs = apis
	var rows []entity.AdminMenu
	if err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantID}).
		Fields("id,pid,title,name,path,auth_code,type,status,sort").Order("sort,id").Limit(10000).Scan(&rows); err != nil {
		return nil, err
	}
	owned, unrestricted, err := systemguard.ActorGrantableMenusTx(ctx, tx, tenantID)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		allowed, reason := true, ""
		if !unrestricted && !owned[row.Id] {
			allowed, reason = false, "notOwned"
		}
		if tenantID != consts.DefaultTenantId && systemaccess.IsProtectedPlatformMenuRow(row.AuthCode, row.Path) {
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
		// 租户套餐里有对应的业务权限，才能把开放 API 授给角色。
		apis := []model.OpenAPIPermission{}
		for _, api := range output.APIs {
			for _, menu := range output.Menus {
				if menu.Assignable && menu.AuthCode == systemopenapi.OpenAPIBusinessPermissions[api.Code] {
					apis = append(apis, api)
					break
				}
			}
		}
		output.APIs = apis
	}
	scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	output.CanGrantAllData = scope.Scope == systemaccess.DataScopeAll
	output.CatalogVersion = permissionHash(output)
	return output, nil
}

func isRegisteredReadAction(code string) bool { return roleReadActions[code] }

// PermissionDepartments 角色授权按上级分批选部门：可见范围与部门管理相同（数据范围受限时上级不可见的部门当作顶层），
// Assignable 表示部门连同全部下级都在操作人范围内、可以授出，与保存时的校验一致。
func (s *Service) PermissionDepartments(ctx context.Context, input model.DeptListInput) (*model.RolePermissionDeptOutput, error) {
	output := &model.RolePermissionDeptOutput{Items: []model.RolePermissionDept{}}
	tenantID := bizctx.TenantID(ctx)
	err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		nodes, total, err := systemorg.DeptNodesTx(ctx, tx, tenantID, scope, input)
		if err != nil {
			return err
		}
		ids := make([]int64, len(nodes))
		for i, node := range nodes {
			ids[i] = node.Id
		}
		assignable, err := systemaccess.AssignableDeptTreesTx(ctx, tx, tenantID, scope, ids)
		if err != nil {
			return err
		}
		output.Total = total
		for _, node := range nodes {
			item := model.RolePermissionDept{Id: strconv.FormatInt(node.Id, 10), Pid: strconv.FormatInt(node.Pid, 10), Name: node.Name, Assignable: assignable[node.Id], HasChildren: node.HasChildren}
			for _, parent := range node.TreePath {
				item.TreePath = append(item.TreePath, model.RolePermissionDeptNode{Id: strconv.FormatInt(parent.Id, 10), Name: parent.Name})
			}
			output.Items = append(output.Items, item)
		}
		return nil
	})
	return output, err
}

func (s *Service) PermissionWorkspace(ctx context.Context, id int64) (*model.RolePermissionWorkspace, error) {
	var output *model.RolePermissionWorkspace
	err := tenancy.WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		var err error
		output, err = rolePermissionCatalogTx(ctx, tx, bizctx.TenantID(ctx))
		if err != nil {
			return err
		}
		if id == 0 {
			output.Snapshot = model.RolePermissionSnapshot{Role: model.RoleItem{Status: 1, DataScope: systemaccess.DataScopeSelf, DeptIds: []string{}, FieldPermissions: []string{}, APIPermissions: []string{}}, MenuIds: []string{}}
			return nil
		}
		snapshot, err := LoadRolePermissionSnapshotTx(ctx, tx, bizctx.TenantID(ctx), id, true)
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
				return nil, systemaccess.FieldPermissionInputError("role_permission.menu_invalid")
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

func validateWorkspaceGrants(catalog *model.RolePermissionWorkspace, before *model.RolePermissionSnapshot, input *model.RoleCreateInput) error {
	allowedFields := map[string]bool{}
	for _, r := range catalog.Fields {
		for _, f := range r.Fields {
			for _, mode := range f.AllowedModes {
				allowedFields[r.Code+"."+f.Code+":"+mode] = true
			}
		}
	}
	for _, code := range input.FieldPermissions {
		// 已有的规则可能由更大权限的管理员配置、不在操作人目录里，原样保留；只校验新增的规则。
		if code != "*" && !allowedFields[code] && (before == nil || !slices.Contains(before.Role.FieldPermissions, code)) {
			return systemaccess.FieldPermissionInputError("role_permission.field_not_grantable")
		}
	}
	allowedAPIs := map[string]bool{}
	for _, api := range catalog.APIs {
		allowedAPIs[api.Code] = true
	}
	for _, code := range input.APIPermissions {
		if !allowedAPIs[code] && (before == nil || !slices.Contains(before.Role.APIPermissions, code)) {
			return systemaccess.FieldPermissionInputError("role_permission.api_not_grantable")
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
				return systemaccess.FieldPermissionInputError("role_permission.menu_not_grantable")
			}
		}
	}
	return nil
}
