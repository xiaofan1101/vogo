package identity

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/directory"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	systemorg "vogo/internal/service/system/org"
)

// identityAccountsInScope 企业登录账号列表按操作人的数据范围过滤。人事源的每一行就是一名员工，按员工模块的规则看员工主部门；
// 登录源的行已绑定账号时按账号判断，绑定到范围外账号的行不返回；未绑定的行保留，绑定时要从中选择。
func identityAccountsInScope(ctx context.Context, tx gdb.TX, query *gdb.Model, scope systemaccess.DataScopeContext, hr bool) *gdb.Model {
	if scope.Scope == systemaccess.DataScopeAll {
		return query
	}
	tenant := bizctx.TenantID(ctx)
	if hr {
		employees := systemorg.ApplyEmployeeDataScope(dao.AdminEmployee.Ctx(ctx).TX(tx).As("e").Fields("e.id").Where("e.tenant_id", tenant).Where("e.merged_into_id", 0), scope)
		return query.Where("employee_id IN (?)", employees)
	}
	users := systemaccess.ApplyDataScopeModelCondition(dao.AdminUser.Ctx(ctx).TX(tx).As("u").Fields("u.id").Where("u.tenant_id", tenant), systemaccess.DataScopeColumns{
		Alias:        "u",
		UserIdColumn: "id",
		DeptIdColumn: "dept_id",
	}, scope)
	return query.Where("(user_id IS NULL OR user_id IN (?))", users)
}

// identitySyncItemsInScope 同步明细（含目录人员姓名、外部 ID、离职等变更）按操作人的数据范围过滤，规则与账号列表一致：
// 人员明细按外部 ID 找到同一身份源的身份记录，再按 identityAccountsInScope 判断；部门明细按组织单元映射到的本地部门判断。
// 找不到身份记录的人员（新出现、尚未落库）和没有映射的部门归属不到部门，只有全部数据范围能看到。
func identitySyncItemsInScope(ctx context.Context, tx gdb.TX, query *gdb.Model, scope systemaccess.DataScopeContext, source entity.AdminIdentitySource) *gdb.Model {
	if scope.Scope == systemaccess.DataScopeAll {
		return query
	}
	tenant := bizctx.TenantID(ctx)
	hr := (directory.Config{Kind: source.Kind}).DataOnly()
	identities := identityAccountsInScope(ctx, tx, dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Fields("external_id").
		Where(do.AdminExternalIdentity{TenantId: tenant, SourceId: source.Id}), scope, hr)
	units := identityOrgUnitsInScope(dao.AdminIdentityOrgUnit.Ctx(ctx).TX(tx).As("o").Fields("o.external_id").
		Where("o.tenant_id", tenant).Where("o.source_id", source.Id), scope)
	return query.Where("((object_type = 'user' AND external_id IN (?)) OR (object_type = 'department' AND external_id IN (?)))", identities, units)
}

// identityOrgUnitsInScope 组织单元（别名 o）只保留映射到操作人可见部门的，可见部门与部门列表一致：范围内的部门加上自己所在的部门。
func identityOrgUnitsInScope(query *gdb.Model, scope systemaccess.DataScopeContext) *gdb.Model {
	if scope.Scope == systemaccess.DataScopeAll {
		return query
	}
	depts := systemorg.ScopedVisibleDeptIds(scope)
	if len(depts) == 0 {
		return query.Where("1 = 0")
	}
	return query.WhereIn("o.dept_id", depts)
}

// identityAccountNames 外部用户名、显示名就是账号的用户名、姓名，按操作人对这两个字段的权限输出；
// 看不到的列置空，也不参与关键字搜索，与员工列表一致。
type identityAccountNames struct {
	username, displayName bool
}

func identityAccountNamesFor(fields systemaccess.FieldPermissionSet) identityAccountNames {
	return identityAccountNames{username: fields.CanView("system:user", "username"), displayName: fields.CanView("system:user", "realName")}
}

// whereKeyword 只在看得到的列里按关键字搜索；两列都看不到时不命中任何行。
func (n identityAccountNames) whereKeyword(query *gdb.Model, keyword string) *gdb.Model {
	if keyword == "" {
		return query
	}
	pattern := pgmodel.LikeContains(keyword)
	switch {
	case n.username && n.displayName:
		return query.Where("(username LIKE ? OR display_name LIKE ?)", pattern, pattern)
	case n.username:
		return query.Where("username LIKE ?", pattern)
	case n.displayName:
		return query.Where("display_name LIKE ?", pattern)
	default:
		return query.Where("1 = 0")
	}
}

// present 置空看不到的用户名、显示名。
func (n identityAccountNames) present(item model.IdentityAccount) model.IdentityAccount {
	if !n.username {
		item.Username = ""
	}
	if !n.displayName {
		item.DisplayName = ""
	}
	return item
}

// presentEmployeeAccountsTx 人事源的行带出员工的联系方式和任职部门：联系方式按账号字段权限脱敏，
// 任职部门只保留映射到操作人数据范围内部门的，与员工列表一致。
func presentEmployeeAccountsTx(ctx context.Context, tx gdb.TX, items []model.IdentityAccount, scope systemaccess.DataScopeContext, fields systemaccess.FieldPermissionSet) ([]model.IdentityAccount, error) {
	visible, limited, err := visibleEmployeeDepartmentsTx(ctx, tx, items, scope)
	if err != nil {
		return nil, err
	}
	canViewEmail, canViewPhone := fields.CanView("system:user", "email"), fields.CanView("system:user", "phone")
	out := make([]model.IdentityAccount, 0, len(items))
	for _, item := range items {
		if !canViewEmail {
			item.Email = ""
		}
		if !canViewPhone {
			item.Phone = ""
		}
		if limited {
			item.DepartmentIDs = keepVisibleDepartments(item.DepartmentIDs, visible[item.Id])
		}
		out = append(out, item)
	}
	return out, nil
}

// visibleEmployeeDepartmentsTx 返回每条人事身份映射到操作人数据范围内部门的外部部门；limited 为 false 时不限制。
func visibleEmployeeDepartmentsTx(ctx context.Context, tx gdb.TX, items []model.IdentityAccount, scope systemaccess.DataScopeContext) (map[int64]map[string]bool, bool, error) {
	depts, limited := systemorg.EmployeeVisibleDepts(scope)
	if !limited || len(items) == 0 {
		return nil, limited, nil
	}
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.Id)
	}
	var rows []struct {
		IdentityId     int64  `json:"identity_id"`
		ExternalDeptId string `json:"external_dept_id"`
	}
	if err := dao.AdminEmployeeDepartment.Ctx(ctx).TX(tx).Where(do.AdminEmployeeDepartment{TenantId: bizctx.TenantID(ctx)}).
		WhereIn("identity_id", ids).WhereIn("dept_id", depts).Fields("identity_id,external_dept_id").Scan(&rows); err != nil {
		return nil, true, err
	}
	visible := make(map[int64]map[string]bool, len(rows))
	for _, row := range rows {
		if visible[row.IdentityId] == nil {
			visible[row.IdentityId] = map[string]bool{}
		}
		visible[row.IdentityId][row.ExternalDeptId] = true
	}
	return visible, true, nil
}

func keepVisibleDepartments(departments []string, visible map[string]bool) []string {
	kept := make([]string, 0, len(departments))
	for _, department := range departments {
		if visible[department] {
			kept = append(kept, department)
		}
	}
	return kept
}
