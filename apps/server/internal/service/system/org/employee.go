package org

import (
	"context"
	"fmt"
	"slices"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	systemsession "vogo/internal/service/system/session"
)

type EmployeeService struct{}

func NewEmployeeService() *EmployeeService { return &EmployeeService{} }

func employeePermission(ctx context.Context, action string) error {
	if bizctx.TenantID(ctx) == "" || bizctx.UserID(ctx) <= 0 {
		return inputerror.Invalid("employee.context_missing")
	}
	allowed, err := systemaccess.HasAnyAccessCode(ctx, bizctx.UserID(ctx), []string{"system:dept:" + action})
	if err != nil {
		return err
	}
	if !allowed {
		return inputerror.New(consts.CodeNoPermission, "employee.manage_denied")
	}
	return nil
}
func requireEmployeeManager(ctx context.Context, tx gdb.TX) error {
	if err := employeePermission(ctx, "member-edit"); err != nil {
		return err
	}
	scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return err
	}
	if scope.Scope != systemaccess.DataScopeAll {
		return inputerror.Invalid("employee.reassign_requires_all")
	}
	return nil
}

// ApplyEmployeeDataScope 员工记录（别名 e）按主部门判断是否在操作人的数据范围内；
// “仅本人”范围看本人关联的员工，补充部门同样可见，与用户列表一致。
func ApplyEmployeeDataScope(query *gdb.Model, scope systemaccess.DataScopeContext) *gdb.Model {
	switch scope.Scope {
	case systemaccess.DataScopeAll:
		return query
	case systemaccess.DataScopeSelf:
		if len(scope.DeptTreeIds) > 0 {
			return query.Where("(e.user_id = ? OR e.primary_dept_id IN (?))", scope.UserId, scope.DeptTreeIds)
		}
		return query.Where("e.user_id", scope.UserId)
	}
	depts, _ := EmployeeVisibleDepts(scope)
	return query.WhereIn("e.primary_dept_id", depts)
}

// EmployeeVisibleDepts 返回员工任职部门的可见范围，与部门列表一致（ScopedVisibleDeptIds：本人所在部门加数据范围内的部门，
// “仅本人”范围即本人部门和补充部门）；limited 为 false 时不限制（全部数据范围）。
func EmployeeVisibleDepts(scope systemaccess.DataScopeContext) ([]int64, bool) {
	if scope.Scope == systemaccess.DataScopeAll {
		return nil, false
	}
	return ScopedVisibleDeptIds(scope), true
}

func (s *EmployeeService) List(ctx context.Context, q model.EmployeeQuery) ([]model.EmployeeItem, int, bool, error) {
	if err := employeePermission(ctx, "members"); err != nil {
		return nil, 0, false, err
	}
	if q.Unassigned && q.DeptId > 0 {
		return nil, 0, false, inputerror.Invalid("employee.unassigned_with_dept")
	}
	out := []model.EmployeeItem{}
	total := 0
	canManage := false
	err := tenancy.WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		fields, err := systemaccess.CurrentFieldPermissions(ctx)
		if err != nil {
			return err
		}
		canManage = scope.Scope == systemaccess.DataScopeAll && employeePermission(ctx, "member-edit") == nil
		query := dao.AdminEmployee.Ctx(ctx).TX(tx).As("e").
			LeftJoin("admin_external_identity i", "i.tenant_id=e.tenant_id AND i.id=e.primary_identity_id AND i.employee_id=e.id").
			LeftJoin("admin_identity_source s", "s.tenant_id=i.tenant_id AND s.id=i.source_id").
			LeftJoin("admin_user u", "u.tenant_id=e.tenant_id AND u.id=e.user_id AND u.deleted_at IS NULL").
			Where("e.tenant_id", tenant).Where("e.merged_into_id", 0).
			Where("(e.primary_identity_id IS NULL AND u.id IS NOT NULL) OR (i.id IS NOT NULL AND s.id IS NOT NULL)")
		query = ApplyEmployeeDataScope(query, scope)
		if q.DeptId > 0 {
			depts := dao.AdminDept.Ctx(ctx).TX(tx).Fields("id").Where(do.AdminDept{TenantId: tenant})
			if q.DeptOnly {
				depts = depts.Where("id", q.DeptId)
			} else {
				depts = depts.Where("(id = ? OR tree_path LIKE ?)", q.DeptId, fmt.Sprintf("%%/%d/%%", q.DeptId))
			}
			// 员工可见不代表他的任职部门都可见，筛选范围也要与部门树取交集。
			if visible, limited := EmployeeVisibleDepts(scope); limited {
				if !slices.Contains(visible, q.DeptId) {
					return nil
				}
				depts = depts.WhereIn("id", visible)
			}
			// 本地员工按主部门、目录员工按有效任职分别走部门索引。外层按员工编号匹配，多部门任职只计一次。
			query = query.Where(`e.id IN (
				WITH selected_depts AS (?)
				SELECT d.id FROM admin_employee d
				 JOIN selected_depts sd ON sd.id=d.primary_dept_id
				 WHERE d.tenant_id=? AND d.merged_into_id=0 AND d.primary_identity_id IS NULL
				UNION ALL
				SELECT m.employee_id FROM admin_employee_department m
				 JOIN selected_depts sd ON sd.id=m.dept_id
				 WHERE m.tenant_id=? AND m.status='active')`, depts, tenant, tenant)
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
		// 本地账号和目录员工的用户名、姓名都按操作人对账号用户名、姓名字段的权限输出；看不到的列输出空串，
		// 也不参与关键字搜索。
		username := "''"
		if fields.CanView("system:user", "username") {
			username = "CASE WHEN e.primary_identity_id IS NULL THEN u.username ELSE i.username END"
		}
		displayName := "''"
		if fields.CanView("system:user", "realName") {
			displayName = "CASE WHEN e.primary_identity_id IS NULL THEN u.real_name ELSE i.display_name END"
		}
		if q.Keyword != "" {
			condition, args := employeeKeywordCondition(tenant, pgmodel.LikeContains(q.Keyword), username != "''", displayName != "''")
			query = query.Where(condition, args...)
		}
		total, err = query.Clone().Count()
		if err != nil {
			return err
		}
		page, size := IdentityPage(model.IdentityQuery{Page: q.Page, PageSize: q.PageSize})
		columns := "e.id,e.version,e.primary_identity_id,e.primary_dept_id,e.primary_mode,COALESCE(u.id,0) AS user_id,(e.primary_identity_id IS NULL) AS local," + username + " AS username," + displayName + " AS display_name,COALESCE(s.name,'') AS source_name," + state + " AS employment_status"
		if err = query.Fields(columns).Order("e.id").Page(page, size).Scan(&out); err != nil {
			return err
		}
		for n := range out {
			item := &out[n]
			item.Departments = []model.EmployeeDepartment{}
			members := dao.AdminEmployeeDepartment.Ctx(ctx).TX(tx).As("m").InnerJoin("admin_external_identity i", "i.tenant_id=m.tenant_id AND i.id=m.identity_id AND i.employee_id=m.employee_id").InnerJoin("admin_identity_source s", "s.tenant_id=i.tenant_id AND s.id=i.source_id").LeftJoin("admin_dept d", "d.tenant_id=m.tenant_id AND d.id=m.dept_id AND d.deleted_at IS NULL").Where("m.tenant_id", tenant).Where("m.employee_id", item.Id)
			if depts, limited := EmployeeVisibleDepts(scope); limited {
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

func (s *EmployeeService) SetPrimary(ctx context.Context, id, version, deptID int64) error {
	if id <= 0 || version <= 0 || deptID < 0 {
		return inputerror.Invalid("employee.params_invalid")
	}
	var movedAccount int64
	err := tenancy.WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		if err := requireEmployeeManager(ctx, tx); err != nil {
			return err
		}
		if err := LockEmployeeDirectoryTx(ctx, tx); err != nil {
			return err
		}
		tenant := bizctx.TenantID(ctx)
		var employee entity.AdminEmployee
		if err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: id, MergedIntoId: 0}).LockUpdate().Scan(&employee); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if employee.Id == 0 || employee.Version != version {
			return inputerror.Invalid("employee.record_changed")
		}
		if employee.PrimaryIdentityId == 0 {
			// 本地人员的主部门就是账号的部门，也是数据权限的依据：两者一起改，账号旧会话失效。
			account, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: employee.UserId}).Fields("id,dept_id").LockUpdate().One()
			if err != nil {
				return err
			}
			if account.IsEmpty() {
				return inputerror.Invalid("employee.account_deleted")
			}
			if account["dept_id"].Int64() != deptID {
				if err := EnsureAccountDeptChangeAllowedTx(ctx, tx, tenant, employee.UserId); err != nil {
					return err
				}
			}
			if err := ensureLocalEmployeeDeptTx(ctx, tx, tenant, deptID); err != nil {
				return err
			}
			if err := pgmodel.RequireOne(dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: employee.UserId}).Data(do.AdminUser{DeptId: deptID, UpdatedBy: bizctx.UserID(ctx)}).Update()); err != nil {
				return err
			}
			if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, tenant, employee.UserId); err != nil {
				return err
			}
			movedAccount = employee.UserId
		} else if deptID > 0 {
			count, err := dao.AdminEmployeeDepartment.Ctx(ctx).TX(tx).As("m").InnerJoin("admin_dept d", "d.tenant_id=m.tenant_id AND d.id=m.dept_id AND d.deleted_at IS NULL AND d.status=1").Where("m.tenant_id", tenant).Where("m.employee_id", id).Where("m.dept_id", deptID).Where("m.status", "active").Count()
			if err != nil {
				return err
			}
			if count == 0 {
				return inputerror.Invalid("employee.primary_dept_invalid")
			}
		}
		return pgmodel.RequireOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: id, Version: version}).Data(do.AdminEmployee{PrimaryDeptId: deptID, PrimaryMode: localEmployeePrimaryMode(deptID), Version: version + 1, UpdatedBy: bizctx.UserID(ctx)}).Update())
	})
	if err == nil && movedAccount > 0 {
		systemsession.CleanupAdminSessionCache(ctx, bizctx.TenantID(ctx), movedAccount)
	}
	return err
}

func (s *EmployeeService) Associate(ctx context.Context, from, to, fromVersion, toVersion int64) error {
	if from == to || from <= 0 || to <= 0 {
		return inputerror.Invalid("employee.link_same_record")
	}
	return tenancy.WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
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
			return inputerror.Invalid("employee.link_unavailable")
		}
		var fromEmployee, toEmployee entity.AdminEmployee
		for _, e := range employees {
			if e.PrimaryIdentityId == 0 {
				return inputerror.Invalid("employee.local_use_binding")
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
				return inputerror.Invalid("employee.record_changed")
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
				return inputerror.Invalid("employee.same_source_link")
			}
			sources[i.SourceId] = true
		}
		if len(users) > 1 {
			return inputerror.Invalid("employee.accounts_conflict")
		}
		if _, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, EmployeeId: from}).Data(do.AdminExternalIdentity{EmployeeId: to}).Update(); err != nil {
			return err
		}
		if _, err := dao.AdminEmployeeDepartment.Ctx(ctx).TX(tx).Where(do.AdminEmployeeDepartment{TenantId: tenant, EmployeeId: from}).Data(do.AdminEmployeeDepartment{EmployeeId: to}).Update(); err != nil {
			return err
		}
		if err := pgmodel.RequireOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: from, Version: fromVersion}).Data(do.AdminEmployee{MergedIntoId: to, UserId: gdb.Raw("NULL"), Version: fromVersion + 1, UpdatedBy: bizctx.UserID(ctx)}).Update()); err != nil {
			return err
		}
		update := do.AdminEmployee{Version: toVersion + 1, UpdatedBy: bizctx.UserID(ctx)}
		if toEmployee.UserId == 0 && fromEmployee.UserId > 0 {
			update.UserId = fromEmployee.UserId
		}
		return pgmodel.RequireOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: to, Version: toVersion}).Data(update).Update())
	})
}

// Serialize employee association and snapshot membership writes within one tenant.
// This avoids cross-source races without coupling employee association to auth grants.
func LockEmployeeDirectoryTx(ctx context.Context, tx gdb.TX) error {
	_, err := tx.GetValue("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "directory-employee:"+bizctx.TenantID(ctx))
	return err
}

func IdentityPage(q model.IdentityQuery) (int, int) {
	page, size := q.Page, q.PageSize
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	return page, size
}
