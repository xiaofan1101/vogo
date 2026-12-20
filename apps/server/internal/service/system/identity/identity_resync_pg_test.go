package identity

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/directory"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemorg "vogo/internal/service/system/org"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// insertResyncSourceTx 在当前租户插入一个启用的身份源；组织配置由各测试直接传给 apply 函数，这里不存。
func insertResyncSourceTx(ctx context.Context, tx gdb.TX, kind, name string) (entity.AdminIdentitySource, error) {
	source := entity.AdminIdentitySource{Id: snowflake.GenID(), TenantId: bizctx.TenantID(ctx), Kind: kind, Name: name, Status: 1, Version: 1, StaleSeconds: 600}
	err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: source.Id, TenantId: source.TenantId, Kind: kind, Name: name,
		Status: 1, Settings: gjson.New(map[string]any{})}).Insert())
	return source, err
}

// orgUnitsTx 按外部部门编号返回身份源的组织单元。
func orgUnitsTx(ctx context.Context, tx gdb.TX, source entity.AdminIdentitySource) (map[string]entity.AdminIdentityOrgUnit, error) {
	var rows []entity.AdminIdentityOrgUnit
	if err := dao.AdminIdentityOrgUnit.Ctx(ctx).TX(tx).Where(do.AdminIdentityOrgUnit{TenantId: source.TenantId, SourceId: source.Id}).Scan(&rows); err != nil {
		return nil, err
	}
	units := make(map[string]entity.AdminIdentityOrgUnit, len(rows))
	for _, row := range rows {
		units[row.ExternalId] = row
	}
	return units, nil
}

// deptStatusTx 返回本地部门的状态。
func deptStatusTx(ctx context.Context, tx gdb.TX, id int64) (int, error) {
	value, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: bizctx.TenantID(ctx), Id: id}).Fields("status").Value()
	return value.Int(), err
}

// 映射模式的第二轮同步：已有的组织单元原地更新（改名照抄、仍映射到同一个本地部门），目录里删掉的部门标成 missing，
// 不重复建单元。之后主目录想改成映射到另一个目录时，人事源还映射在主目录的部门上，必须拒绝（identity.org_still_mapped）：
// 否则主目录不再维护这些部门，人事源的映射指向一棵没人维护的树。
func TestMappedOrganizationResyncUpdatesUnitsAndKeepsMappedTreeOwnedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		primary, err := insertResyncSourceTx(ctx, tx, "ldap", "主目录")
		if err != nil {
			return err
		}
		org, err := applyIdentityDepartmentsTx(ctx, tx, &primary, directory.Snapshot{Departments: []directory.Department{{ID: "a", Name: "研发"}, {ID: "b", Name: "支持"}}}, nil)
		if err != nil {
			return err
		}
		hr, err := insertResyncSourceTx(ctx, tx, "moka", "人事")
		if err != nil {
			return err
		}
		mapped := directory.Config{Kind: "moka", Organization: &directory.OrganizationConfig{Mode: "mapped", RootDeptID: primary.RootDeptId,
			Mappings: []directory.OrganizationMapping{{ExternalID: "a", DeptID: org["a"]}, {ExternalID: "b", DeptID: org["b"]}}}}
		snap := directory.Snapshot{Departments: []directory.Department{{ID: "a", Name: "人事研发"}, {ID: "b", Name: "人事支持"}}}
		if _, err = applyMappedOrganizationTx(ctx, tx, &hr, mapped, snap, nil); err != nil {
			return err
		}
		first, err := orgUnitsTx(ctx, tx, hr)
		if err != nil {
			return err
		}

		_, existing, err := identityRowsTx(ctx, tx, hr)
		if err != nil {
			return err
		}
		snap.Departments = []directory.Department{{ID: "a", Name: "人事研发中心"}}
		ids, err := applyMappedOrganizationTx(ctx, tx, &hr, mapped, snap, existing)
		if err != nil {
			return err
		}

		if len(ids) != 1 || ids["a"] != org["a"] {
			return fmt.Errorf("the second sync mapped %v, want only a mapped to %d", ids, org["a"])
		}
		units, err := orgUnitsTx(ctx, tx, hr)
		if err != nil {
			return err
		}
		if len(units) != 2 {
			return fmt.Errorf("the second sync left %d organization units, want the two existing ones updated in place", len(units))
		}
		if a := units["a"]; a.Id != first["a"].Id || a.DeptId != org["a"] || a.Status != "active" || a.ExternalName != "人事研发中心" {
			return fmt.Errorf("the renamed department's unit = %+v, want unit %d still mapped to %d with the new name", a, first["a"].Id, org["a"])
		}
		if b := units["b"]; b.Id != first["b"].Id || b.Status != "missing" {
			return fmt.Errorf("the removed department's unit = %+v, want unit %d marked missing", b, first["b"].Id)
		}

		other, err := insertResyncSourceTx(ctx, tx, "ldap", "其他目录")
		if err != nil {
			return err
		}
		otherOrg, err := applyIdentityDepartmentsTx(ctx, tx, &other, directory.Snapshot{Departments: []directory.Department{{ID: "x", Name: "其他部门"}}}, nil)
		if err != nil {
			return err
		}
		ownRoot := primary.RootDeptId
		remap := directory.Config{Kind: "ldap", Organization: &directory.OrganizationConfig{Mode: "mapped", RootDeptID: other.RootDeptId,
			Mappings: []directory.OrganizationMapping{{ExternalID: "a", DeptID: otherOrg["x"]}}}}
		_, primaryUnits, err := identityRowsTx(ctx, tx, primary)
		if err != nil {
			return err
		}
		_, err = applyMappedOrganizationTx(ctx, tx, &primary, remap, directory.Snapshot{Departments: []directory.Department{{ID: "a", Name: "研发"}}}, primaryUnits)
		if message, _ := inputerror.Message(err); message.Key != "identity.org_still_mapped" {
			return fmt.Errorf("remapping a directory whose departments other sources still map into got %v, want identity.org_still_mapped", err)
		}
		root, err := dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: primary.TenantId, Id: primary.Id}).Fields("root_dept_id").Value()
		if err != nil {
			return err
		}
		if root.Int64() != ownRoot {
			return fmt.Errorf("the rejected remap moved the directory root to %d, want it kept at %d", root.Int64(), ownRoot)
		}
		return nil
	})
}

// 独立组织模式的再次同步：目录里删掉的部门把本地部门停用（不删除，人员和历史记录还引用它）、组织单元标成 missing；
// 这个部门之后又回到目录里时，沿用原来的本地部门并重新启用，不另建一个同名部门。
func TestIndependentOrganizationResyncDisablesRemovedDepartmentsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		source, err := insertResyncSourceTx(ctx, tx, "ldap", "组织")
		if err != nil {
			return err
		}
		all := []directory.Department{{ID: "a", Name: "A"}, {ID: "b", Name: "B"}, {ID: "c", Name: "C", ParentID: "a"}}
		ids, err := applyIdentityDepartmentsTx(ctx, tx, &source, directory.Snapshot{Departments: all}, nil)
		if err != nil {
			return err
		}
		_, existing, err := identityRowsTx(ctx, tx, source)
		if err != nil {
			return err
		}

		if _, err = applyIdentityDepartmentsTx(ctx, tx, &source, directory.Snapshot{Departments: all[:2]}, existing); err != nil {
			return err
		}

		for external, want := range map[string]int{"a": 1, "b": 1, "c": 2} {
			status, err := deptStatusTx(ctx, tx, ids[external])
			if err != nil {
				return err
			}
			if status != want {
				return fmt.Errorf("department %s has status %d after c left the directory, want %d", external, status, want)
			}
		}
		units, err := orgUnitsTx(ctx, tx, source)
		if err != nil {
			return err
		}
		if units["c"].Status != "missing" || units["a"].Status != "active" {
			return fmt.Errorf("organization units after c left the directory: a=%s c=%s, want a active and c missing", units["a"].Status, units["c"].Status)
		}

		_, existing, err = identityRowsTx(ctx, tx, source)
		if err != nil {
			return err
		}
		back, err := applyIdentityDepartmentsTx(ctx, tx, &source, directory.Snapshot{Departments: all}, existing)
		if err != nil {
			return err
		}
		if back["c"] != ids["c"] {
			return fmt.Errorf("the returning department got a new local department %d, want %d reused", back["c"], ids["c"])
		}
		status, err := deptStatusTx(ctx, tx, ids["c"])
		if err != nil {
			return err
		}
		if units, err = orgUnitsTx(ctx, tx, source); err != nil {
			return err
		}
		if status != 1 || units["c"].Status != "active" {
			return fmt.Errorf("the returning department has status %d and unit %s, want it enabled and active again", status, units["c"].Status)
		}
		return nil
	})
}

// 人员离开目录：管理员给他手动设的主部门来自这个目录的任职，任职随身份一起标成 missing 后，主部门清空、回到待定，
// 不能停在一个他已不再任职的部门上（主部门决定员工在组织架构里显示在哪）。
func TestEmployeeLeavingTheDirectoryReleasesTheManualPrimaryDepartmentPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		source, err := insertResyncSourceTx(ctx, tx, "ldap", "主目录")
		if err != nil {
			return err
		}
		snap := directory.Snapshot{Departments: []directory.Department{{ID: "a", Name: "研发"}, {ID: "b", Name: "支持"}},
			Users: []directory.User{{ID: "person", Username: "leaving_person", Name: "离职员工", Active: true, DepartmentIDs: []string{"a", "b"}}}}
		org, err := applyIdentityDepartmentsTx(ctx, tx, &source, snap, nil)
		if err != nil {
			return err
		}
		cfg := directory.Config{Kind: "ldap", AllowedGroups: []string{"not-admitted"}}
		if _, err = applyIdentityUserTx(ctx, tx, source, cfg, snap.Users[0], org, nil, false); err != nil {
			return err
		}
		var identity entity.AdminExternalIdentity
		if err = dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: source.TenantId, SourceId: source.Id}).Scan(&identity); err != nil {
			return err
		}
		items, _, _, err := systemorg.NewEmployeeService().List(ctx, model.EmployeeQuery{SourceId: source.Id})
		if err != nil {
			return err
		}
		if len(items) != 1 {
			return fmt.Errorf("the directory has %d employees, want 1", len(items))
		}
		if err = systemorg.NewEmployeeService().SetPrimary(ctx, identity.EmployeeId, items[0].Version, org["b"]); err != nil {
			return err
		}
		mode, err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: source.TenantId, Id: identity.EmployeeId}).Fields("primary_mode").Value()
		if err != nil {
			return err
		}
		if mode.String() != "manual" {
			return fmt.Errorf("the primary department set by an administrator is %s, want manual", mode)
		}

		if err = markEmployeeMissingTx(ctx, tx, identity); err != nil {
			return err
		}

		var employee entity.AdminEmployee
		if err = dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: source.TenantId, Id: identity.EmployeeId}).Scan(&employee); err != nil {
			return err
		}
		if employee.PrimaryMode != "pending" || employee.PrimaryDeptId != 0 {
			return fmt.Errorf("the employee who left keeps primary %d (%s), want it cleared to pending", employee.PrimaryDeptId, employee.PrimaryMode)
		}
		active, err := dao.AdminEmployeeDepartment.Ctx(ctx).TX(tx).Where(do.AdminEmployeeDepartment{TenantId: source.TenantId, EmployeeId: employee.Id, Status: "active"}).Count()
		if err != nil {
			return err
		}
		status, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: source.TenantId, Id: identity.Id}).Fields("employment_status").Value()
		if err != nil {
			return err
		}
		if active != 0 || status.String() != "missing" {
			return fmt.Errorf("after leaving the directory the employee has %d active memberships and status %s, want none and missing", active, status)
		}
		return nil
	})
}
