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
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	systemorg "vogo/internal/service/system/org"
	systemsession "vogo/internal/service/system/session"
	systemuser "vogo/internal/service/system/user"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func TestIdentityEmployeeMembershipAndOrganizationOwnershipPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		source := entity.AdminIdentitySource{Id: snowflake.GenID(), TenantId: tenant, Kind: "ldap", Name: "主目录", Status: 1, Version: 1, StaleSeconds: 600}
		if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: source.Id, TenantId: tenant, Kind: source.Kind, Name: source.Name, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
			return err
		}
		snap := directory.Snapshot{Departments: []directory.Department{{ID: "a", Name: "研发"}, {ID: "b", Name: "支持"}}, Users: []directory.User{{ID: "person", Username: "directory_only", Name: "同步员工", Active: true, DepartmentIDs: []string{"b", "a"}}}}
		org, err := applyIdentityDepartmentsTx(ctx, tx, &source, snap, nil)
		if err != nil {
			return err
		}
		cfg := directory.Config{Kind: "ldap", AllowedGroups: []string{"not-admitted"}}
		if _, err = applyIdentityUserTx(ctx, tx, source, cfg, snap.Users[0], org, nil, false); err != nil {
			return err
		}
		var identity entity.AdminExternalIdentity
		if err = dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, SourceId: source.Id}).Scan(&identity); err != nil {
			return err
		}
		if identity.EmployeeId == 0 || identity.UserId != 0 || identity.EmploymentStatus != "active" {
			return fmt.Errorf("unadmitted employee lost: %+v", identity)
		}
		var employee entity.AdminEmployee
		if err = dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: identity.EmployeeId}).Scan(&employee); err != nil {
			return err
		}
		if employee.PrimaryDeptId != 0 || employee.PrimaryMode != "pending" {
			return fmt.Errorf("primary guessed")
		}
		count, err := dao.AdminEmployeeDepartment.Ctx(ctx).TX(tx).Where(do.AdminEmployeeDepartment{TenantId: tenant, EmployeeId: employee.Id, Status: "active"}).Count()
		if err != nil {
			return err
		}
		if count != 2 {
			return fmt.Errorf("multi membership lost: %d", count)
		}
		// A directory identity always has an employee from its first write. Missing
		// linkage is invalid state, not an invitation to backfill another employee.
		broken := identity
		broken.EmployeeId = 0
		if err = persistDirectoryEmployeeTx(ctx, tx, source, &broken, snap.Users[0], org); err == nil {
			return fmt.Errorf("directory identity without employee was silently backfilled")
		}
		secondary := entity.AdminIdentitySource{Id: snowflake.GenID(), TenantId: tenant, Kind: "moka", Name: "辅助", Status: 1, Version: 1}
		if err = pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: secondary.Id, TenantId: tenant, Kind: secondary.Kind, Name: secondary.Name, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
			return err
		}
		mapped := directory.Config{Kind: "moka", Organization: &directory.OrganizationConfig{Mode: "mapped", RootDeptID: source.RootDeptId, Mappings: []directory.OrganizationMapping{{ExternalID: "a", DeptID: org["a"]}}}}
		snap.Departments[0].Name = "不应覆盖主目录"
		mappedIDs, err := applyMappedOrganizationTx(ctx, tx, &secondary, mapped, snap, nil)
		if err != nil {
			return err
		}
		name, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenant, Id: org["a"]}).Fields("name").Value()
		if err != nil {
			return err
		}
		if name.String() != "研发" {
			return fmt.Errorf("secondary changed hierarchy owner")
		}
		if _, err = applyIdentityUserTx(ctx, tx, secondary, mapped, snap.Users[0], mappedIDs, nil, false); err != nil {
			return err
		}
		var other entity.AdminExternalIdentity
		if err = dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, SourceId: secondary.Id}).Scan(&other); err != nil {
			return err
		}
		if other.EmployeeId == identity.EmployeeId {
			return fmt.Errorf("same external ID auto merged across sources")
		}
		unresolved, err := dao.AdminEmployeeDepartment.Ctx(ctx).TX(tx).Where(do.AdminEmployeeDepartment{TenantId: tenant, EmployeeId: other.EmployeeId, Status: "unresolved"}).Count()
		if err != nil {
			return err
		}
		if unresolved != 1 {
			return fmt.Errorf("unmapped membership not visible")
		}
		items, total, canManage, err := systemorg.NewEmployeeService().List(ctx, model.EmployeeQuery{SourceId: source.Id})
		if err != nil || total != 1 || len(items) != 1 || !canManage || len(items[0].Departments) != 2 {
			return fmt.Errorf("employee list failed: %v", err)
		}
		if err = systemorg.NewEmployeeService().SetPrimary(ctx, employee.Id, items[0].Version, org["b"]); err != nil {
			return err
		}
		if err = systemorg.NewEmployeeService().SetPrimary(ctx, employee.Id, items[0].Version, org["a"]); err == nil {
			return fmt.Errorf("stale primary change accepted")
		}
		items, _, _, err = systemorg.NewEmployeeService().List(ctx, model.EmployeeQuery{SourceId: source.Id})
		if err != nil {
			return err
		}
		others, _, _, err := systemorg.NewEmployeeService().List(ctx, model.EmployeeQuery{SourceId: secondary.Id})
		if err != nil || len(others) != 1 {
			return fmt.Errorf("secondary employee missing: %v", err)
		}
		if err = systemorg.NewEmployeeService().Associate(ctx, other.EmployeeId, employee.Id, others[0].Version, items[0].Version); err != nil {
			return err
		}
		items, total, _, err = systemorg.NewEmployeeService().List(ctx, model.EmployeeQuery{SourceId: secondary.Id})
		if err != nil || total != 1 || items[0].Id != employee.Id || len(items[0].Departments) != 4 || items[0].PrimaryDeptId != org["b"] {
			return fmt.Errorf("explicit association lost canonical data: %v", err)
		}
		before, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: f.User}).Fields("dept_id").Value()
		if err != nil {
			return err
		}
		// Removing a confirmed membership must not guess a replacement or mutate backend authorization.
		u := snap.Users[0]
		u.DepartmentIDs = []string{"a"}
		if _, err = applyIdentityUserTx(ctx, tx, source, cfg, u, org, nil, false); err != nil {
			return err
		}
		items, _, _, err = systemorg.NewEmployeeService().List(ctx, model.EmployeeQuery{SourceId: source.Id})
		if err != nil || items[0].PrimaryDeptId != 0 || items[0].PrimaryMode != "pending" {
			return fmt.Errorf("removed manual primary retained: %v", err)
		}
		after, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: f.User}).Fields("dept_id").Value()
		if err != nil || before.Int64() != after.Int64() {
			return fmt.Errorf("employee association changed authorization department")
		}
		// Explicit backend account editing is a separate authorization operation.
		if _, err = dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: tenant, Id: source.Id}).Data(do.AdminIdentitySource{Status: 1}).Update(); err != nil {
			return err
		}
		if err = New().Bind(ctx, identity.Id, f.User); err != nil {
			return err
		}
		people, _, _, err := systemorg.NewEmployeeService().List(ctx, model.EmployeeQuery{})
		if err != nil {
			return err
		}
		occurrences := 0
		for _, person := range people {
			if person.UserId == f.User {
				occurrences++
				if person.Local || person.Id != employee.Id {
					return fmt.Errorf("binding did not retain the directory personnel record")
				}
			}
		}
		if occurrences != 1 {
			return fmt.Errorf("binding duplicated the person: %d", occurrences)
		}

		var account entity.AdminUser
		if err = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: f.User}).Scan(&account); err != nil {
			return err
		}
		versionBefore, err := systemsession.EnsureSessionVersionTx(ctx, tx, tenant, systemsession.SessionPrincipalAdmin, f.User)
		if err != nil {
			return err
		}
		input := &model.UserUpdateInput{Id: f.User, UserCreateInput: model.UserCreateInput{Username: account.Username, RealName: account.RealName, Email: account.Email, Phone: account.Phone, Status: account.Status, DeptId: org["a"]}}
		if err = systemuser.Default().Update(ctx, input); err != nil {
			return err
		}
		versionAfter, err := systemsession.EnsureSessionVersionTx(ctx, tx, tenant, systemsession.SessionPrincipalAdmin, f.User)
		if err != nil || versionAfter <= versionBefore {
			return fmt.Errorf("authorization department change did not invalidate sessions")
		}
		third := entity.AdminIdentitySource{Id: snowflake.GenID(), TenantId: tenant, Kind: "ldap", Name: "其他目录", Status: 1, Version: 1, StaleSeconds: 600}
		if err = pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: third.Id, TenantId: tenant, Kind: third.Kind, Name: third.Name, Status: 1, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
			return err
		}
		if _, err = applyIdentityUserTx(ctx, tx, third, cfg, u, org, nil, false); err != nil {
			return err
		}
		var thirdIdentity entity.AdminExternalIdentity
		if err = dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, SourceId: third.Id}).Scan(&thirdIdentity); err != nil {
			return err
		}
		otherUser := snowflake.GenID()
		// 本地账号只能归属本地部门，绑定目录人员前先不分配部门。
		if err = pgmodel.RequireOne(dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: otherUser, TenantId: tenant, Username: fmt.Sprintf("other_account_%d", otherUser), Password: "unusable-test-hash", Status: 1}).Insert()); err != nil {
			return err
		}
		if err = systemorg.CreateLocalEmployeeTx(ctx, tx, tenant, otherUser); err != nil {
			return err
		}
		if err = New().Bind(ctx, thirdIdentity.Id, otherUser); err != nil {
			return err
		}
		from, _, _, err := systemorg.NewEmployeeService().List(ctx, model.EmployeeQuery{SourceId: third.Id})
		if err != nil {
			return err
		}
		to, _, _, err := systemorg.NewEmployeeService().List(ctx, model.EmployeeQuery{SourceId: source.Id})
		if err != nil {
			return err
		}
		if err = systemorg.NewEmployeeService().Associate(ctx, thirdIdentity.EmployeeId, employee.Id, from[0].Version, to[0].Version); err == nil {
			return fmt.Errorf("different backend accounts merged")
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, []string{"system:dept:members", "system:dept:member-edit"}); err != nil {
			return err
		}
		_, total, canManage, err = systemorg.NewEmployeeService().List(ctx, model.EmployeeQuery{DeptId: org["a"]})
		if err != nil || total != 0 || canManage {
			return fmt.Errorf("department filter bypasses data scope: %v", err)
		}
		if err = systemorg.NewEmployeeService().SetPrimary(ctx, employee.Id, items[0].Version, org["a"]); err == nil {
			return fmt.Errorf("restricted manager can reassign employee")
		}
		return nil
	})
}
