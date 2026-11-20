package system

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/tenancy"
)

type sEmployee struct{}

var employeeService = &sEmployee{}

func Employee() *sEmployee { return employeeService }

func employeePermission(ctx context.Context, action string) error {
	if bizctx.TenantID(ctx) == "" || bizctx.UserID(ctx) <= 0 {
		return identityError("缺少人员管理上下文")
	}
	allowed, err := Menu().HasAnyAccessCode(ctx, bizctx.UserID(ctx), []string{"system:dept:" + action})
	if err != nil {
		return err
	}
	if !allowed {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "没有部门人员管理权限")
	}
	return nil
}
func requireEmployeeManager(ctx context.Context, tx gdb.TX) error {
	if err := employeePermission(ctx, "member-edit"); err != nil {
		return err
	}
	scope, err := Role().CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return err
	}
	if scope.Scope != DataScopeAll {
		return identityError("调整人员归属需要全部部门的数据范围")
	}
	return nil
}

// applyEmployeeDataScope 员工记录（别名 e）按主部门判断是否在操作人的数据范围内；
// “仅本人”范围看本人关联的员工，补充部门同样可见，与用户列表一致。
func applyEmployeeDataScope(query *gdb.Model, scope DataScopeContext) *gdb.Model {
	switch scope.Scope {
	case DataScopeAll:
		return query
	case DataScopeSelf:
		if len(scope.DeptTreeIds) > 0 {
			return query.Where("(e.user_id = ? OR e.primary_dept_id IN (?))", scope.UserId, scope.DeptTreeIds)
		}
		return query.Where("e.user_id", scope.UserId)
	}
	depts, _ := employeeVisibleDepts(scope)
	return query.WhereIn("e.primary_dept_id", depts)
}

// employeeVisibleDepts 返回员工任职部门的可见范围；limited 为 false 时不限制（全部数据和“仅本人”范围）。
func employeeVisibleDepts(scope DataScopeContext) ([]int64, bool) {
	if scope.Scope == DataScopeAll || scope.Scope == DataScopeSelf {
		return nil, false
	}
	return MergeDataScopeDeptIds(scope.DeptTreeIds, []int64{scope.DeptId}), true
}

func (s *sEmployee) List(ctx context.Context, q model.EmployeeQuery) ([]model.EmployeeItem, int, bool, error) {
	if err := employeePermission(ctx, "members"); err != nil {
		return nil, 0, false, err
	}
	if q.Unassigned && q.DeptId > 0 {
		return nil, 0, false, identityError("未分配部门不能同时指定部门")
	}
	out := []model.EmployeeItem{}
	total := 0
	canManage := false
	err := tenancy.Service().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		scope, err := Role().CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		fields, err := Role().CurrentFieldPermissions(ctx)
		if err != nil {
			return err
		}
		canManage = scope.Scope == DataScopeAll && employeePermission(ctx, "member-edit") == nil
		query := dao.AdminEmployee.Ctx(ctx).TX(tx).As("e").
			LeftJoin("admin_external_identity i", "i.tenant_id=e.tenant_id AND i.id=e.primary_identity_id AND i.employee_id=e.id").
			LeftJoin("admin_identity_source s", "s.tenant_id=i.tenant_id AND s.id=i.source_id").
			LeftJoin("admin_user u", "u.tenant_id=e.tenant_id AND u.id=e.user_id AND u.deleted_at IS NULL").
			Where("e.tenant_id", tenant).Where("e.merged_into_id", 0).
			Where("(e.primary_identity_id IS NULL AND u.id IS NOT NULL) OR (i.id IS NOT NULL AND s.id IS NOT NULL)")
		query = applyEmployeeDataScope(query, scope)
		if q.DeptId > 0 {
			if scope.Scope != DataScopeAll && scope.Scope != DataScopeSelf && !dataScopeAllowsDept(scope, q.DeptId) {
				return nil
			}
			query = query.Where("(e.primary_identity_id IS NULL AND e.primary_dept_id=?) OR EXISTS (SELECT 1 FROM admin_employee_department m WHERE m.tenant_id=e.tenant_id AND m.employee_id=e.id AND m.dept_id=? AND m.status='active')", q.DeptId, q.DeptId)
		}
		if q.Unassigned {
			query = query.Where("e.primary_dept_id=0 AND NOT EXISTS (SELECT 1 FROM admin_employee_department m WHERE m.tenant_id=e.tenant_id AND m.employee_id=e.id AND m.dept_id>0 AND m.status='active')")
		}
		if q.SourceId > 0 {
			query = query.Where("EXISTS (SELECT 1 FROM admin_external_identity src WHERE src.tenant_id=e.tenant_id AND src.employee_id=e.id AND src.source_id=?)", q.SourceId)
		}
		if q.Pending {
			query = query.Where("e.primary_mode='pending' OR EXISTS (SELECT 1 FROM admin_employee_department m WHERE m.tenant_id=e.tenant_id AND m.employee_id=e.id AND m.status='unresolved')")
		}
		state := "CASE WHEN e.primary_identity_id IS NULL THEN CASE WHEN u.status=1 THEN 'active' ELSE 'disabled' END ELSE i.employment_status END"
		if q.Status != "" {
			query = query.Where(state+"=?", q.Status)
		}
		// Names from local accounts retain their field visibility even when read through the organization page.
		localName := "''"
		if fields.CanView("system:user", "realName") {
			localName = "u.real_name"
		}
		localUsername := "''"
		if fields.CanView("system:user", "username") {
			localUsername = "u.username"
		}
		if q.Keyword != "" {
			query = query.Where("i.username ILIKE ? OR i.display_name ILIKE ? OR (e.primary_identity_id IS NULL AND ("+localUsername+" ILIKE ? OR "+localName+" ILIKE ?))", "%"+q.Keyword+"%", "%"+q.Keyword+"%", "%"+q.Keyword+"%", "%"+q.Keyword+"%")
		}
		total, err = query.Clone().Count()
		if err != nil {
			return err
		}
		page, size := identityPage(model.IdentityQuery{Page: q.Page, PageSize: q.PageSize})
		columns := "e.id,e.version,e.primary_identity_id,e.primary_dept_id,e.primary_mode,COALESCE(u.id,0) AS user_id,(e.primary_identity_id IS NULL) AS local,CASE WHEN e.primary_identity_id IS NULL THEN " + localUsername + " ELSE i.username END AS username,CASE WHEN e.primary_identity_id IS NULL THEN " + localName + " ELSE i.display_name END AS display_name,COALESCE(s.name,'') AS source_name," + state + " AS employment_status"
		if err = query.Fields(columns).Order("e.id").Page(page, size).Scan(&out); err != nil {
			return err
		}
		for n := range out {
			item := &out[n]
			item.Departments = []model.EmployeeDepartment{}
			members := dao.AdminEmployeeDepartment.Ctx(ctx).TX(tx).As("m").InnerJoin("admin_external_identity i", "i.tenant_id=m.tenant_id AND i.id=m.identity_id AND i.employee_id=m.employee_id").InnerJoin("admin_identity_source s", "s.tenant_id=i.tenant_id AND s.id=i.source_id").LeftJoin("admin_dept d", "d.tenant_id=m.tenant_id AND d.id=m.dept_id AND d.deleted_at IS NULL").Where("m.tenant_id", tenant).Where("m.employee_id", item.Id)
			if depts, limited := employeeVisibleDepts(scope); limited {
				members = members.WhereIn("m.dept_id", depts)
			}
			if err = members.Fields("m.identity_id,i.source_id,s.name AS source_name,m.external_dept_id,m.dept_id,d.name AS dept_name,m.status").Order("i.source_id,m.external_dept_id").Scan(&item.Departments); err != nil {
				return err
			}
			if item.Local && item.PrimaryDeptId > 0 {
				name, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenant, Id: item.PrimaryDeptId}).Fields("name").Value()
				if err != nil {
					return err
				}
				item.Departments = append(item.Departments, model.EmployeeDepartment{DeptId: item.PrimaryDeptId, DeptName: name.String(), Status: "active"})
			}
		}
		return nil
	})
	return out, total, canManage, err
}

func (s *sEmployee) SetPrimary(ctx context.Context, id, version, deptID int64) error {
	if id <= 0 || version <= 0 || deptID < 0 {
		return identityError("人员或部门参数无效")
	}
	var movedAccount int64
	err := tenancy.Service().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		if err := requireEmployeeManager(ctx, tx); err != nil {
			return err
		}
		if err := LockEmployeeDirectoryTx(ctx, tx); err != nil {
			return err
		}
		tenant := bizctx.TenantID(ctx)
		var employee entity.AdminEmployee
		if err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: id, MergedIntoId: 0}).LockUpdate().Scan(&employee); err != nil {
			return err
		}
		if employee.Id == 0 || employee.Version != version {
			return identityError("员工记录已变化，请刷新后重试")
		}
		if employee.PrimaryIdentityId == 0 {
			// 本地人员的主部门就是账号的部门，也是数据权限的依据：两者一起改，账号旧会话失效。
			account, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: employee.UserId}).Fields("id,dept_id").LockUpdate().One()
			if err != nil {
				return err
			}
			if account.IsEmpty() {
				return identityError("账号已删除，不能调整人员归属")
			}
			if account["dept_id"].Int64() != deptID {
				if err := ensureAccountDeptChangeAllowedTx(ctx, tx, tenant, employee.UserId); err != nil {
					return err
				}
			}
			if err := ensureLocalEmployeeDeptTx(ctx, tx, tenant, deptID); err != nil {
				return err
			}
			if err := dbmodel.RequireOne(dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: employee.UserId}).Data(do.AdminUser{DeptId: deptID, UpdatedBy: bizctx.UserID(ctx)}).Update()); err != nil {
				return err
			}
			if err := BumpAdminSessionVersionTx(ctx, tx, tenant, employee.UserId); err != nil {
				return err
			}
			movedAccount = employee.UserId
		} else if deptID > 0 {
			count, err := dao.AdminEmployeeDepartment.Ctx(ctx).TX(tx).As("m").InnerJoin("admin_dept d", "d.tenant_id=m.tenant_id AND d.id=m.dept_id AND d.deleted_at IS NULL AND d.status=1").Where("m.tenant_id", tenant).Where("m.employee_id", id).Where("m.dept_id", deptID).Where("m.status", "active").Count()
			if err != nil {
				return err
			}
			if count == 0 {
				return identityError("主部门必须来自员工当前有效的任职关系")
			}
		}
		return dbmodel.RequireOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: id, Version: version}).Data(do.AdminEmployee{PrimaryDeptId: deptID, PrimaryMode: localEmployeePrimaryMode(deptID), Version: version + 1, UpdatedBy: bizctx.UserID(ctx)}).Update())
	})
	if err == nil && movedAccount > 0 {
		CleanupAdminSessionCache(ctx, bizctx.TenantID(ctx), movedAccount)
	}
	return err
}

func (s *sEmployee) Associate(ctx context.Context, from, to, fromVersion, toVersion int64) error {
	if from == to || from <= 0 || to <= 0 {
		return identityError("请选择两个不同的员工记录")
	}
	return tenancy.Service().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		if err := requireEmployeeManager(ctx, tx); err != nil {
			return err
		}
		if err := LockEmployeeDirectoryTx(ctx, tx); err != nil {
			return err
		}
		tenant := bizctx.TenantID(ctx)
		var employees []entity.AdminEmployee
		if err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, MergedIntoId: 0}).WhereIn("id", []int64{from, to}).Order("id").LockUpdate().Scan(&employees); err != nil {
			return err
		}
		if len(employees) != 2 {
			return identityError("员工不存在、已关联或不属于当前租户")
		}
		var fromEmployee, toEmployee entity.AdminEmployee
		for _, e := range employees {
			if e.PrimaryIdentityId == 0 {
				return identityError("本地人员请通过身份源的账号绑定建立关联")
			}
			if e.Id == from {
				fromEmployee = e
			} else {
				toEmployee = e
			}
			expected := fromVersion
			if e.Id == to {
				expected = toVersion
			}
			if e.Version != expected {
				return identityError("员工记录已变化，请刷新后重试")
			}
		}
		var identities []entity.AdminExternalIdentity
		if err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant}).WhereIn("employee_id", []int64{from, to}).Order("id").LockUpdate().Scan(&identities); err != nil {
			return err
		}
		users := map[int64]bool{}
		for _, employee := range employees {
			if employee.UserId > 0 {
				users[employee.UserId] = true
			}
		}
		sources := map[int64]bool{}
		for _, i := range identities {
			if i.UserId > 0 {
				users[i.UserId] = true
			}
			if sources[i.SourceId] {
				return identityError("同一来源的两个身份不能关联为同一员工")
			}
			sources[i.SourceId] = true
		}
		if len(users) > 1 {
			return identityError("这两个员工已关联不同的后台账号，请先人工处理账号绑定")
		}
		if _, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, EmployeeId: from}).Data(do.AdminExternalIdentity{EmployeeId: to}).Update(); err != nil {
			return err
		}
		if _, err := dao.AdminEmployeeDepartment.Ctx(ctx).TX(tx).Where(do.AdminEmployeeDepartment{TenantId: tenant, EmployeeId: from}).Data(do.AdminEmployeeDepartment{EmployeeId: to}).Update(); err != nil {
			return err
		}
		if err := dbmodel.RequireOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: from, Version: fromVersion}).Data(do.AdminEmployee{MergedIntoId: to, UserId: gdb.Raw("NULL"), Version: fromVersion + 1, UpdatedBy: bizctx.UserID(ctx)}).Update()); err != nil {
			return err
		}
		update := do.AdminEmployee{Version: toVersion + 1, UpdatedBy: bizctx.UserID(ctx)}
		if toEmployee.UserId == 0 && fromEmployee.UserId > 0 {
			update.UserId = fromEmployee.UserId
		}
		return dbmodel.RequireOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: to, Version: toVersion}).Data(update).Update())
	})
}
