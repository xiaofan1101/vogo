package service

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

func (s *sIdentitySource) Employees(ctx context.Context, q model.IdentityQuery) ([]model.EmployeeItem, int, bool, error) {
	if err := identityPermission(ctx, "list"); err != nil {
		return nil, 0, false, err
	}
	out := []model.EmployeeItem{}
	total := 0
	canManage := false
	err := Tenant().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		scope, err := Role().currentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		canManage = scope.Scope == DataScopeAll && identityPermission(ctx, "mapping") == nil
		query := dao.AdminEmployee.Ctx(ctx).TX(tx).As("e").InnerJoin("admin_external_identity i", "i.tenant_id=e.tenant_id AND i.id=e.primary_identity_id AND i.employee_id=e.id").InnerJoin("admin_identity_source s", "s.tenant_id=i.tenant_id AND s.id=i.source_id").Where("e.tenant_id", tenant).Where("e.merged_into_id", 0)
		if scope.Scope == DataScopeSelf {
			query = query.Where("EXISTS (SELECT 1 FROM admin_external_identity self WHERE self.tenant_id=e.tenant_id AND self.employee_id=e.id AND self.user_id=?)", scope.UserId)
		} else if scope.Scope != DataScopeAll {
			query = query.WhereIn("e.primary_dept_id", mergeDataScopeDeptIds(scope.DeptTreeIds, []int64{scope.DeptId}))
		}
		if q.DeptId > 0 {
			if scope.Scope != DataScopeAll && !dataScopeAllowsDept(scope, q.DeptId) {
				return nil
			}
			query = query.Where("EXISTS (SELECT 1 FROM admin_employee_department m WHERE m.tenant_id=e.tenant_id AND m.employee_id=e.id AND m.dept_id=? AND m.status='active')", q.DeptId)
		}
		if q.SourceId > 0 {
			query = query.Where("EXISTS (SELECT 1 FROM admin_external_identity src WHERE src.tenant_id=e.tenant_id AND src.employee_id=e.id AND src.source_id=?)", q.SourceId)
		}
		if q.Pending {
			query = query.Where("e.primary_mode='pending' OR EXISTS (SELECT 1 FROM admin_employee_department m WHERE m.tenant_id=e.tenant_id AND m.employee_id=e.id AND m.status='unresolved')")
		}
		if q.Status != "" {
			query = query.Where("i.employment_status", q.Status)
		}
		if q.Keyword != "" {
			query = query.Where("i.username ILIKE ? OR i.display_name ILIKE ?", "%"+q.Keyword+"%", "%"+q.Keyword+"%")
		}
		total, err = query.Clone().Count()
		if err != nil {
			return err
		}
		page, size := identityPage(q)
		if err = query.Fields("e.id,e.version,e.primary_identity_id,e.primary_dept_id,e.primary_mode,i.username,i.display_name,i.employment_status,s.name AS source_name").Order("e.id").Page(page, size).Scan(&out); err != nil {
			return err
		}
		for i := range out {
			item := &out[i]
			item.Departments = []model.EmployeeDepartment{}
			item.UserIds = []string{}
			members := dao.AdminEmployeeDepartment.Ctx(ctx).TX(tx).As("m").InnerJoin("admin_external_identity i", "i.tenant_id=m.tenant_id AND i.id=m.identity_id AND i.employee_id=m.employee_id").InnerJoin("admin_identity_source s", "s.tenant_id=i.tenant_id AND s.id=i.source_id").LeftJoin("admin_dept d", "d.tenant_id=m.tenant_id AND d.id=m.dept_id AND d.deleted_at IS NULL").Where("m.tenant_id", tenant).Where("m.employee_id", item.Id)
			if scope.Scope != DataScopeAll {
				members = members.WhereIn("m.dept_id", mergeDataScopeDeptIds(scope.DeptTreeIds, []int64{scope.DeptId}))
			}
			if err = members.Fields("m.identity_id,i.source_id,s.name AS source_name,m.external_dept_id,m.dept_id,d.name AS dept_name,m.status").Order("i.source_id,m.external_dept_id").Scan(&item.Departments); err != nil {
				return err
			}
			ids, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, EmployeeId: item.Id}).WhereNotNull("user_id").Fields("user_id").Array()
			if err != nil {
				return err
			}
			for _, id := range ids {
				item.UserIds = append(item.UserIds, id.String())
			}
		}
		return nil
	})
	return out, total, canManage, err
}

func (s *sIdentitySource) SetEmployeePrimary(ctx context.Context, id, version, deptID int64) error {
	return Tenant().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		if err := requireOrganizationManager(ctx, tx); err != nil {
			return err
		}
		if err := lockEmployeeDirectoryTx(ctx, tx); err != nil {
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
		if deptID > 0 {
			count, err := dao.AdminEmployeeDepartment.Ctx(ctx).TX(tx).As("m").InnerJoin("admin_dept d", "d.tenant_id=m.tenant_id AND d.id=m.dept_id AND d.deleted_at IS NULL AND d.status=1").Where("m.tenant_id", tenant).Where("m.employee_id", id).Where("m.dept_id", deptID).Where("m.status", "active").Count()
			if err != nil {
				return err
			}
			if count == 0 {
				return identityError("主部门必须来自员工当前有效的任职关系")
			}
		}
		mode := "manual"
		if deptID == 0 {
			mode = "pending"
		}
		return identityOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: id, Version: version}).Data(do.AdminEmployee{PrimaryDeptId: deptID, PrimaryMode: mode, Version: version + 1, UpdatedBy: bizctx.UserID(ctx)}).Update())
	})
}

func (s *sIdentitySource) AssociateEmployee(ctx context.Context, from, to, fromVersion, toVersion int64) error {
	if from == to || from <= 0 || to <= 0 {
		return identityError("请选择两个不同的员工记录")
	}
	return Tenant().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		if err := requireOrganizationManager(ctx, tx); err != nil {
			return err
		}
		if err := lockEmployeeDirectoryTx(ctx, tx); err != nil {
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
		for _, e := range employees {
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
		if err := identityOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: from, Version: fromVersion}).Data(do.AdminEmployee{MergedIntoId: to, Version: fromVersion + 1, UpdatedBy: bizctx.UserID(ctx)}).Update()); err != nil {
			return err
		}
		return identityOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: to, Version: toVersion}).Data(do.AdminEmployee{Version: toVersion + 1, UpdatedBy: bizctx.UserID(ctx)}).Update())
	})
}

func (s *sIdentitySource) OrganizationUnits(ctx context.Context, id int64) ([]model.IdentityOrgUnit, error) {
	if err := identityPermission(ctx, "list"); err != nil {
		return nil, err
	}
	out := []model.IdentityOrgUnit{}
	err := Tenant().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		if _, err := sourceTx(ctx, tx, id, false); err != nil {
			return err
		}
		return dao.AdminIdentityOrgUnit.Ctx(ctx).TX(tx).Where(do.AdminIdentityOrgUnit{TenantId: bizctx.TenantID(ctx), SourceId: id}).Fields("external_id,parent_external_id,external_name,dept_id,status").Order("external_id").Limit(20000).Scan(&out)
	})
	return out, err
}
