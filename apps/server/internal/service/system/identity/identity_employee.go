package identity

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/directory"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

func persistDirectoryEmployeeTx(ctx context.Context, tx gdb.TX, source entity.AdminIdentitySource, row *entity.AdminExternalIdentity, u directory.User, orgMap map[string]int64) error {
	tenant := source.TenantId
	if row.Id > 0 && row.EmployeeId <= 0 {
		return inputerror.Invalid("identity.employee_link_missing_sync")
	}
	validMap := map[string]int64{}
	ids := []int64{}
	for _, external := range u.DepartmentIDs {
		id := orgMap[external]
		if id > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) > 0 {
		var depts []entity.AdminDept
		if err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenant}).WhereIn("id", batchids.UniqueInt64s(ids)).Scan(&depts); err != nil {
			return err
		}
		if len(depts) != len(batchids.UniqueInt64s(ids)) {
			return inputerror.Invalid("identity.employee_dept_mapping_stale")
		}
		active := map[int64]bool{}
		for _, d := range depts {
			active[d.Id] = d.Status == 1
		}
		for _, external := range u.DepartmentIDs {
			id := orgMap[external]
			if active[id] {
				validMap[external] = id
			}
		}
	}
	var employee entity.AdminEmployee
	if row.Id == 0 {
		row.Id = snowflake.GenID()
		row.SourceId = source.Id
		row.Status = "active"
		employee = entity.AdminEmployee{Id: snowflake.GenID(), TenantId: tenant, PrimaryIdentityId: row.Id, PrimaryMode: "pending", Version: 1}
		row.EmployeeId = employee.Id
		if err := pgmodel.RequireOne(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Data(do.AdminExternalIdentity{Id: row.Id, TenantId: tenant, SourceId: source.Id, ExternalId: u.ID, EmployeeId: employee.Id, Username: u.Username, DisplayName: u.Name, Status: row.Status}).Insert()); err != nil {
			return err
		}
		if err := pgmodel.RequireOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Data(do.AdminEmployee{Id: employee.Id, TenantId: tenant, PrimaryIdentityId: row.Id, CreatedBy: bizctx.UserID(ctx)}).Insert()); err != nil {
			return err
		}
	} else {
		if err := identityOptional(dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: row.EmployeeId, MergedIntoId: 0}).LockUpdate().Scan(&employee)); err != nil {
			return err
		}
		if employee.Id == 0 {
			return inputerror.Invalid("identity.employee_record_missing")
		}
	}
	payload, err := identityJSON(ctx, tenant, row.Id, IdentityEmployeePurpose, u)
	if err != nil {
		return err
	}
	status := "active"
	if !u.Active {
		status = "disabled"
	}
	values := do.AdminExternalIdentity{EmployeeId: employee.Id, EmploymentStatus: status, Username: u.Username, DisplayName: u.Name, Snapshot: payload, VerifiedAt: gtime.Now()}
	if (directory.Config{Kind: source.Kind}).DataOnly() {
		values.Status = status
		values.SourceVersion = source.Version
		values.Reason = ""
	}
	if err = pgmodel.RequireOne(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, Id: row.Id, SourceId: source.Id}).Data(values).Update()); err != nil {
		return err
	}
	var prior []entity.AdminEmployeeDepartment
	if err = dao.AdminEmployeeDepartment.Ctx(ctx).TX(tx).Where(do.AdminEmployeeDepartment{TenantId: tenant, IdentityId: row.Id}).Scan(&prior); err != nil {
		return err
	}
	known := map[string]entity.AdminEmployeeDepartment{}
	for _, m := range prior {
		known[m.ExternalDeptId] = m
	}
	members := map[string]int64{}
	for _, id := range u.DepartmentIDs {
		members[id] = orgMap[id]
	}
	for _, id := range u.UnresolvedDepartmentIDs {
		if _, ok := members[id]; !ok {
			members[id] = 0
		}
	}
	for external, dept := range members {
		state := "active"
		if dept == 0 {
			state = "unresolved"
		} else if validMap[external] == 0 {
			state = "missing"
		}
		m := do.AdminEmployeeDepartment{EmployeeId: employee.Id, DeptId: dept, Status: state}
		if old := known[external]; old.Id > 0 {
			err = pgmodel.RequireOne(dao.AdminEmployeeDepartment.Ctx(ctx).TX(tx).Where(do.AdminEmployeeDepartment{TenantId: tenant, Id: old.Id}).Data(m).Update())
		} else {
			m.Id = snowflake.GenID()
			m.TenantId = tenant
			m.IdentityId = row.Id
			m.ExternalDeptId = external
			err = pgmodel.RequireOne(dao.AdminEmployeeDepartment.Ctx(ctx).TX(tx).Data(m).Insert())
		}
		if err != nil {
			return err
		}
	}
	for _, old := range prior {
		if _, ok := members[old.ExternalDeptId]; !ok {
			if err = pgmodel.RequireOne(dao.AdminEmployeeDepartment.Ctx(ctx).TX(tx).Where(do.AdminEmployeeDepartment{TenantId: tenant, Id: old.Id}).Data(do.AdminEmployeeDepartment{Status: "missing"}).Update()); err != nil {
				return err
			}
		}
	}
	dept, mode := employee.PrimaryDeptId, employee.PrimaryMode
	if mode == "manual" {
		count, e := dao.AdminEmployeeDepartment.Ctx(ctx).TX(tx).Where(do.AdminEmployeeDepartment{TenantId: tenant, EmployeeId: employee.Id, DeptId: dept, Status: "active"}).Count()
		if e != nil {
			return e
		}
		if count == 0 {
			dept, mode = 0, "pending"
		}
	} else if employee.PrimaryIdentityId == row.Id {
		dept, mode = directory.EmployeePrimary(u, 0, validMap)
	}
	return pgmodel.RequireOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: employee.Id}).Data(do.AdminEmployee{PrimaryDeptId: dept, PrimaryMode: mode, Version: employee.Version + 1}).Update())
}

func markEmployeeMissingTx(ctx context.Context, tx gdb.TX, row entity.AdminExternalIdentity) error {
	tenant := bizctx.TenantID(ctx)
	if row.EmployeeId <= 0 {
		return inputerror.Invalid("identity.employee_link_missing_status")
	}
	if _, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, Id: row.Id}).Data(do.AdminExternalIdentity{EmploymentStatus: "missing"}).Update(); err != nil {
		return err
	}
	if _, err := dao.AdminEmployeeDepartment.Ctx(ctx).TX(tx).Where(do.AdminEmployeeDepartment{TenantId: tenant, IdentityId: row.Id}).Data(do.AdminEmployeeDepartment{Status: "missing"}).Update(); err != nil {
		return err
	}
	var employee entity.AdminEmployee
	if err := identityOptional(dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: row.EmployeeId, MergedIntoId: 0}).LockUpdate().Scan(&employee)); err != nil {
		return err
	}
	if employee.Id == 0 {
		return inputerror.Invalid("identity.employee_record_missing_status")
	}
	clear := employee.PrimaryIdentityId == row.Id
	if employee.PrimaryMode == "manual" {
		n, err := dao.AdminEmployeeDepartment.Ctx(ctx).TX(tx).Where(do.AdminEmployeeDepartment{TenantId: tenant, EmployeeId: employee.Id, DeptId: employee.PrimaryDeptId, Status: "active"}).Count()
		if err != nil {
			return err
		}
		clear = n == 0
	}
	values := do.AdminEmployee{Version: employee.Version + 1}
	if clear {
		values.PrimaryDeptId = 0
		values.PrimaryMode = "pending"
	}
	return pgmodel.RequireOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: employee.Id}).Data(values).Update())
}
