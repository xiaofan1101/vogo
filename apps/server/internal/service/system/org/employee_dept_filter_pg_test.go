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

// insertDirectoryEmployee 建一个目录员工，在 deptID 下有一条 status 状态的任职，返回员工编号。
func insertDirectoryEmployee(ctx context.Context, tx gdb.TX, tenant string, sourceID, deptID int64, status string) (int64, error) {
	identityID, employeeID := snowflake.GenID(), snowflake.GenID()
	if err := pgmodel.RequireOne(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Data(do.AdminExternalIdentity{Id: identityID, TenantId: tenant, SourceId: sourceID,
		ExternalId: fmt.Sprintf("p%d", identityID), EmployeeId: employeeID, Username: fmt.Sprintf("dept_filter_%d", identityID), DisplayName: "部门筛选"}).Insert()); err != nil {
		return 0, err
	}
	if err := pgmodel.RequireOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Data(do.AdminEmployee{Id: employeeID, TenantId: tenant, PrimaryIdentityId: identityID}).Insert()); err != nil {
		return 0, err
	}
	return employeeID, pgmodel.RequireOne(dao.AdminEmployeeDepartment.Ctx(ctx).TX(tx).Data(do.AdminEmployeeDepartment{Id: snowflake.GenID(), TenantId: tenant,
		EmployeeId: employeeID, IdentityId: identityID, ExternalDeptId: "d", DeptId: deptID, Status: status}).Insert())
}

// 按部门筛选人员：主属部门是这个部门的本地员工和在这个部门有有效任职的目录员工都列出来；任职已失效的、主属别的部门的
// 本地员工不列。总数和这一页一致。
func TestEmployeeDeptFilterListsPrimaryLocalsAndActiveMembersPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:dept:members"}); err != nil {
			return err
		}
		dept, otherDept, sourceID := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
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
		if _, err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: local.Id}).Data(do.AdminEmployee{PrimaryDeptId: dept, PrimaryMode: "manual"}).Update(); err != nil {
			return err
		}
		if _, err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, UserId: f.Actor}).Data(do.AdminEmployee{PrimaryDeptId: otherDept, PrimaryMode: "manual"}).Update(); err != nil {
			return err
		}
		member, err := insertDirectoryEmployee(ctx, tx, tenant, sourceID, dept, "active")
		if err != nil {
			return err
		}
		if _, err := insertDirectoryEmployee(ctx, tx, tenant, sourceID, dept, "missing"); err != nil {
			return err
		}

		items, total, _, err := NewEmployeeService().List(ctx, model.EmployeeQuery{DeptId: dept, PageSize: 100})
		if err != nil {
			return err
		}
		got := make([]int64, 0, len(items))
		for _, item := range items {
			got = append(got, item.Id)
		}
		slices.Sort(got)
		want := []int64{local.Id, member}
		slices.Sort(want)
		if total != len(want) || !slices.Equal(got, want) {
			return fmt.Errorf("department members: want %v, got total=%d %v", want, total, got)
		}
		return nil
	})
}
