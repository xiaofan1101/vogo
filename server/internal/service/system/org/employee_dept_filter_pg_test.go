package org

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// insertDirectoryEmployee 在每个指定的部门给同一个目录员工添加一条任职。
func insertDirectoryEmployee(ctx context.Context, tx gdb.TX, tenant string, sourceID int64, status string, deptIDs ...int64) (int64, error) {
	identityID, employeeID := snowflake.GenID(), snowflake.GenID()
	if err := pgmodel.RequireOne(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Data(do.AdminExternalIdentity{Id: identityID, TenantId: tenant, SourceId: sourceID,
		ExternalId: fmt.Sprintf("p%d", identityID), EmployeeId: employeeID, Username: fmt.Sprintf("dept_filter_%d", identityID), DisplayName: "部门筛选"}).Insert()); err != nil {
		return 0, err
	}
	if err := pgmodel.RequireOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Data(do.AdminEmployee{Id: employeeID, TenantId: tenant, PrimaryIdentityId: identityID}).Insert()); err != nil {
		return 0, err
	}
	for _, deptID := range deptIDs {
		if err := pgmodel.RequireOne(dao.AdminEmployeeDepartment.Ctx(ctx).TX(tx).Data(do.AdminEmployeeDepartment{Id: snowflake.GenID(), TenantId: tenant,
			EmployeeId: employeeID, IdentityId: identityID, ExternalDeptId: fmt.Sprint(deptID), DeptId: deptID, Status: status}).Insert()); err != nil {
			return 0, err
		}
	}
	return employeeID, nil
}

// 同一人同时在父、孙部门任职，跨页只出现一次。无效任职和其他分支的员工不计入总数。
func TestEmployeeDeptFilterListsPrimaryLocalsAndActiveMembersPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:dept:members"}); err != nil {
			return err
		}
		dept, child, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		otherDept, _, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		grandchild, sourceID := snowflake.GenID(), snowflake.GenID()
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{
			TenantId: tenant, Id: grandchild, Pid: child, Level: 3, TreePath: fmt.Sprintf("0/%d/%d/", dept, child), Name: "三级部门",
		}).Insert(); err != nil {
			return err
		}
		if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: sourceID, TenantId: tenant, Kind: "ldap",
			Name: "部门筛选回归", Status: 1, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
			return err
		}
		var local struct {
			Id int64 `json:"id"`
		}
		if err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, UserId: f.User}).Fields("id").Scan(&local); err != nil {
			return err
		}
		if _, err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: local.Id}).Data(do.AdminEmployee{PrimaryDeptId: child, PrimaryMode: "manual"}).Update(); err != nil {
			return err
		}
		if _, err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, UserId: f.Actor}).Data(do.AdminEmployee{PrimaryDeptId: otherDept, PrimaryMode: "manual"}).Update(); err != nil {
			return err
		}
		member, err := insertDirectoryEmployee(ctx, tx, tenant, sourceID, "active", dept, grandchild, otherDept)
		if err != nil {
			return err
		}
		if _, err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: member}).Data(do.AdminEmployee{PrimaryDeptId: otherDept, PrimaryMode: "manual"}).Update(); err != nil {
			return err
		}
		nested, err := insertDirectoryEmployee(ctx, tx, tenant, sourceID, "active", grandchild)
		if err != nil {
			return err
		}
		if _, err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: nested}).Data(do.AdminEmployee{PrimaryDeptId: grandchild, PrimaryMode: "manual"}).Update(); err != nil {
			return err
		}
		if _, err := insertDirectoryEmployee(ctx, tx, tenant, sourceID, "missing", child); err != nil {
			return err
		}
		check := func(q model.EmployeeQuery, wantTotal int, want ...int64) error {
			items, total, _, err := NewEmployeeService().List(ctx, q)
			if err != nil {
				return err
			}
			got := make([]int64, 0, len(items))
			for _, item := range items {
				got = append(got, item.Id)
			}
			if total != wantTotal || !slices.Equal(got, want) {
				return fmt.Errorf("query %+v: want total=%d %v, got total=%d %v", q, wantTotal, want, total, got)
			}
			return nil
		}
		if err := check(model.EmployeeQuery{DeptId: dept, Page: 1, PageSize: 2}, 3, local.Id, member); err != nil {
			return err
		}
		if err := check(model.EmployeeQuery{DeptId: dept, Page: 2, PageSize: 2}, 3, nested); err != nil {
			return err
		}
		if err := check(model.EmployeeQuery{DeptId: grandchild}, 2, member, nested); err != nil {
			return err
		}
		if err := check(model.EmployeeQuery{DeptId: dept, DeptOnly: true}, 1, member); err != nil {
			return err
		}
		if err := check(model.EmployeeQuery{DeptId: child, DeptOnly: true}, 1, local.Id); err != nil {
			return err
		}
		if err := check(model.EmployeeQuery{DeptId: dept, Keyword: f.Username}, 1, local.Id); err != nil {
			return err
		}

		// 只能看子部门和另一分支。多部门员工的主部门可见，但不能根据他在不可见孙部门的任职筛出他。
		if err := bizfixture.SetActorDept(ctx, tx, f, child); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, []string{"system:dept:members"}); err != nil {
			return err
		}
		if _, err := dao.AdminUserDataScope.Ctx(ctx).TX(tx).Data(do.AdminUserDataScope{Id: snowflake.GenID(), TenantId: tenant, UserId: f.Actor, DeptId: otherDept}).Insert(); err != nil {
			return err
		}
		if err := check(model.EmployeeQuery{DeptId: dept}, 0); err != nil {
			return err
		}
		return check(model.EmployeeQuery{DeptId: child}, 1, local.Id)
	})
}
