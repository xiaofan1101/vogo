package user

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	systemaccess "vogo/internal/service/system/access"
	systemidentity "vogo/internal/service/system/identity"
	systemorg "vogo/internal/service/system/org"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/pgtest"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 本地账号只有一个部门：用户管理里的部门就是部门管理里的主部门，两边修改互相同步。
func TestLocalAccountDepartmentIsItsPrimaryDepartmentPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		name := fmt.Sprintf("local_person_%d", snowflake.GenID())
		if err := Default().Create(ctx, &model.UserCreateInput{Username: name, Password: "LocalPerson-9274!", RealName: "本地人员", Status: 1, DeptId: 2, RoleIds: []int64{f.Role}}); err != nil {
			return err
		}
		items, total, canManage, err := systemorg.NewEmployeeService().List(ctx, model.EmployeeQuery{Keyword: name})
		if err != nil || total != 1 || len(items) != 1 || !canManage {
			return fmt.Errorf("new local account missing from department members: total=%d error=%v", total, err)
		}
		if items[0].PrimaryDeptId != 2 || items[0].PrimaryMode != "manual" || items[0].PrimaryIdentityId != 0 || !items[0].Local {
			return fmt.Errorf("a new local account must belong to the department chosen in user management, got %+v", items[0])
		}
		_, unassigned, _, err := systemorg.NewEmployeeService().List(ctx, model.EmployeeQuery{Keyword: name, Unassigned: true})
		if err != nil || unassigned != 0 {
			return fmt.Errorf("a local account with a department must not be unassigned: %v", err)
		}
		userID := items[0].UserId

		// 部门管理里调整主部门，账号的部门（数据权限依据）随之改变，旧会话失效。
		version, err := systemsession.EnsureSessionVersionTx(ctx, tx, tenant, systemsession.SessionPrincipalAdmin, userID)
		if err != nil {
			return err
		}
		if err = systemorg.NewEmployeeService().SetPrimary(ctx, items[0].Id, items[0].Version, 1); err != nil {
			return err
		}
		dept, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: userID}).Fields("dept_id").Value()
		if err != nil || dept.Int64() != 1 {
			return fmt.Errorf("setting the primary department must move the account too, got %v %v", dept, err)
		}
		after, err := systemsession.EnsureSessionVersionTx(ctx, tx, tenant, systemsession.SessionPrincipalAdmin, userID)
		if err != nil || after == version {
			return fmt.Errorf("moving the account must invalidate its sessions: %v", err)
		}
		if err = systemorg.NewEmployeeService().SetPrimary(ctx, items[0].Id, items[0].Version, 0); err == nil {
			return fmt.Errorf("stale assignment accepted")
		}

		// 用户管理里改部门或清空部门，部门管理同步。
		for _, deptID := range []int64{3, 0} {
			if err := Default().Update(ctx, &model.UserUpdateInput{Id: userID, UserCreateInput: model.UserCreateInput{Username: name, RealName: "本地人员", Status: 1, DeptId: deptID}}); err != nil {
				return err
			}
			members, _, _, err := systemorg.NewEmployeeService().List(ctx, model.EmployeeQuery{Keyword: name})
			if err != nil {
				return err
			}
			wantMode := map[bool]string{true: "manual", false: "pending"}[deptID > 0]
			if members[0].PrimaryDeptId != deptID || members[0].PrimaryMode != wantMode {
				return fmt.Errorf("changing the account department to %d must move the person too, got %+v", deptID, members[0])
			}
		}
		_, unassigned, _, err = systemorg.NewEmployeeService().List(ctx, model.EmployeeQuery{Keyword: name, Unassigned: true})
		if err != nil || unassigned != 1 {
			return fmt.Errorf("an account without a department must be unassigned: %v", err)
		}
		if err := Default().Update(ctx, &model.UserUpdateInput{Id: userID, UserCreateInput: model.UserCreateInput{Username: name, RealName: "本地人员", Status: 1, DeptId: 1}}); err != nil {
			return err
		}
		// 本地账号与部门管理同一规则：只能选启用的本地部门。
		disabled := snowflake.GenID()
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: disabled, TenantId: tenant, Pid: 1, Level: 2, TreePath: "0/1/", Name: fmt.Sprintf("停用部门%d", disabled), Status: 2}).Insert(); err != nil {
			return err
		}
		err = Default().Update(ctx, &model.UserUpdateInput{Id: userID, UserCreateInput: model.UserCreateInput{Username: name, RealName: "本地人员", Status: 1, DeptId: disabled}})
		if err == nil || !strings.Contains(err.Error(), "本地部门") {
			return fmt.Errorf("a local account must not move into a disabled department, got %v", err)
		}
		if err = systemorg.NewDeptService().Delete(ctx, []int64{1}); err == nil {
			return fmt.Errorf("department with local personnel was deleted")
		}
		return nil
	})
}

// 初始化的平台管理员属于「总部」，部门管理里不显示为未分配。
func TestSeedAdminBelongsToHeadOfficePostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
	row, err := g.DB().GetOne(context.Background(), `SELECT u.dept_id, e.primary_dept_id, e.primary_mode, d.name
		FROM shared.admin_user u
		JOIN shared.admin_employee e ON e.tenant_id=u.tenant_id AND e.user_id=u.id
		JOIN shared.admin_dept d ON d.tenant_id=u.tenant_id AND d.id=u.dept_id
		WHERE u.tenant_id='default' AND u.username='admin'`)
	if err != nil {
		t.Fatal(err)
	}
	if row.IsEmpty() || row["name"].String() != "dept.seed.headquarters" || row["primary_dept_id"].Int64() != row["dept_id"].Int64() || row["primary_mode"].String() != "manual" {
		t.Fatalf("seed admin must belong to 总部 in both user and department management, got %v", row)
	}
}

func TestEmployeeDirectoryBindingRequiresPersonnelAuthorityPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		sourceID, identityID, employeeID := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: sourceID, TenantId: tenant, Kind: "ldap", Name: "人员绑定回归", Status: 1, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
			return err
		}
		if err := pgmodel.RequireOne(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Data(do.AdminExternalIdentity{Id: identityID, TenantId: tenant, SourceId: sourceID, ExternalId: "person", EmployeeId: employeeID, Username: "directory_person"}).Insert()); err != nil {
			return err
		}
		if err := pgmodel.RequireOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Data(do.AdminEmployee{Id: employeeID, TenantId: tenant, PrimaryIdentityId: identityID}).Insert()); err != nil {
			return err
		}
		for _, scope := range []int{systemaccess.DataScopeAll, systemaccess.DataScopeDept} {
			codes := []string{"system:identity-source:bind"}
			if scope == systemaccess.DataScopeDept {
				codes = append(codes, "system:dept:member-edit")
			}
			if err := bizfixture.SetActorPermissions(ctx, tx, f, scope, codes); err != nil {
				return err
			}
			if err := systemidentity.New().Bind(ctx, identityID, f.User); err == nil {
				return fmt.Errorf("binding merged personnel without all-department personnel authority")
			}
			var person entity.AdminEmployee
			if err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, UserId: f.User, MergedIntoId: 0}).Scan(&person); err != nil {
				return err
			}
			if person.Id == 0 || person.PrimaryIdentityId != 0 {
				return fmt.Errorf("rejected binding changed local personnel")
			}
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:identity-source:bind", "system:dept:member-edit"}); err != nil {
			return err
		}
		if err := systemidentity.New().Bind(ctx, identityID, f.User); err != nil {
			return err
		}
		var person entity.AdminEmployee
		if err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, UserId: f.User, MergedIntoId: 0}).Scan(&person); err != nil {
			return err
		}
		if person.Id != employeeID || person.PrimaryIdentityId != identityID {
			return fmt.Errorf("authorized binding did not retain directory personnel")
		}
		return nil
	})
}

func TestEmployeeRejectsForeignPeopleAndDepartmentsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant, foreign := bizctx.TenantID(ctx), "employee_foreign_fixture"
		userID, deptID := snowflake.GenID(), snowflake.GenID()
		name := fmt.Sprintf("foreign_person_%d", userID)
		if err := pgtest.CreateTenantTx(ctx, tx, foreign); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, foreign); err != nil {
			return err
		}
		if err := pgmodel.RequireOne(dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: deptID, TenantId: foreign, Name: name, Status: 1}).Insert()); err != nil {
			return err
		}
		if err := pgmodel.RequireOne(dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: userID, TenantId: foreign, Username: name, Password: "unusable-test-hash", Status: 1}).Insert()); err != nil {
			return err
		}
		if err := systemorg.CreateLocalEmployeeTx(ctx, tx, foreign, userID); err != nil {
			return err
		}
		var other entity.AdminEmployee
		if err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: foreign, UserId: userID}).Scan(&other); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, tenant); err != nil {
			return err
		}
		people, total, _, err := systemorg.NewEmployeeService().List(ctx, model.EmployeeQuery{Keyword: name})
		if err != nil || total != 0 || len(people) != 0 {
			return fmt.Errorf("personnel search leaked another tenant: %v", err)
		}
		if err = systemorg.NewEmployeeService().SetPrimary(ctx, other.Id, other.Version, 1); err == nil {
			return fmt.Errorf("assigned another tenant's person")
		}
		var person entity.AdminEmployee
		if err = dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, UserId: f.User}).Scan(&person); err != nil {
			return err
		}
		if err = systemorg.NewEmployeeService().SetPrimary(ctx, person.Id, person.Version, deptID); err == nil {
			return fmt.Errorf("assigned local person to another tenant's department")
		}
		return nil
	})
}

// 部门管理改本地人员的部门会改账号部门，授权与用户编辑一致：受字段权限约束，不能改平台超级管理员。
func TestSettingLocalPrimaryDeptFollowsAccountEditAuthorizationPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		name := fmt.Sprintf("guarded_person_%d", snowflake.GenID())
		if err := Default().Create(ctx, &model.UserCreateInput{Username: name, Password: "LocalPerson-9274!", RealName: "本地人员", Status: 1, DeptId: 2, RoleIds: []int64{f.Role}}); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:dept:members", "system:dept:member-edit"}); err != nil {
			return err
		}
		person, _, _, err := systemorg.NewEmployeeService().List(ctx, model.EmployeeQuery{Keyword: name})
		if err != nil || len(person) != 1 {
			return fmt.Errorf("local person missing: %v", err)
		}
		admin, _, _, err := systemorg.NewEmployeeService().List(ctx, model.EmployeeQuery{Keyword: "admin"})
		if err != nil {
			return err
		}
		var seedAdmin *model.EmployeeItem
		for n := range admin {
			if admin[n].Username == "admin" {
				seedAdmin = &admin[n]
			}
		}
		if seedAdmin == nil {
			return fmt.Errorf("seed admin missing from department members")
		}
		if err := systemorg.NewEmployeeService().SetPrimary(ctx, seedAdmin.Id, seedAdmin.Version, 3); err == nil {
			return fmt.Errorf("a manager who is not a platform super administrator moved the super administrator")
		}

		role, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: tenant, UserId: f.Actor}).Fields("role_id").Value()
		if err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: tenant, Id: role.Int64()}).Data(do.AdminRole{FieldPermissions: gjson.New([]string{"system:user.deptId:readonly"})}).Update(); err != nil {
			return err
		}
		err = systemorg.NewEmployeeService().SetPrimary(ctx, person[0].Id, person[0].Version, 3)
		if err == nil || !strings.Contains(err.Error(), "deptId") {
			return fmt.Errorf("a manager who cannot edit the account department must not change it here, got %v", err)
		}
		return nil
	})
}
