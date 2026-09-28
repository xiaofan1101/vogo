package system

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/tenancy"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

func TestEmployeeLocalAccountIsVisibleWithoutGrantingDepartmentAccessPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		name := fmt.Sprintf("local_person_%d", utility.GenID())
		if err := User().Edit(ctx, &model.UserEditInput{Username: name, Password: "LocalPerson-9274!", RealName: "本地人员", Status: 1, DeptId: 2, RoleIds: []int64{f.Role}}); err != nil {
			return err
		}
		items, total, canManage, err := Employee().List(ctx, model.EmployeeQuery{Keyword: name})
		if err != nil || total != 1 || len(items) != 1 || !canManage {
			return fmt.Errorf("new local account missing from department members: total=%d error=%v", total, err)
		}
		if items[0].PrimaryDeptId != 0 || items[0].PrimaryIdentityId != 0 {
			return fmt.Errorf("local account must start without an organization department or external identity")
		}
		_, unassigned, _, err := Employee().List(ctx, model.EmployeeQuery{Keyword: name, Unassigned: true})
		if err != nil || unassigned != 1 || !items[0].Local || items[0].UserId <= 0 {
			return fmt.Errorf("unassigned local person or account link missing: %v", err)
		}
		version, err := ensureSessionVersionTx(ctx, tx, bizctx.TenantID(ctx), sessionPrincipalAdmin, items[0].UserId)
		if err != nil {
			return err
		}
		if err = Employee().SetPrimary(ctx, items[0].Id, items[0].Version, 1); err != nil {
			return err
		}
		dept, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: bizctx.TenantID(ctx), Username: name}).Fields("dept_id").Value()
		if err != nil || dept.Int64() != 2 {
			return fmt.Errorf("organization assignment changed account authorization: %v", err)
		}
		members, count, _, err := Employee().List(ctx, model.EmployeeQuery{DeptId: 1, Keyword: name})
		if err != nil || count != 1 || members[0].PrimaryDeptId != 1 {
			return fmt.Errorf("local membership was not saved: %v", err)
		}
		after, err := ensureSessionVersionTx(ctx, tx, bizctx.TenantID(ctx), sessionPrincipalAdmin, items[0].UserId)
		if err != nil || after != version {
			return fmt.Errorf("organization assignment invalidated account session: %v", err)
		}
		_, unassigned, _, err = Employee().List(ctx, model.EmployeeQuery{Keyword: name, Unassigned: true})
		if err != nil || unassigned != 0 {
			return fmt.Errorf("assigned local person remained unassigned: %v", err)
		}
		if err = Employee().SetPrimary(ctx, items[0].Id, items[0].Version, 0); err == nil {
			return fmt.Errorf("stale assignment accepted")
		}
		if err = Dept().Delete(ctx, []int64{1}); err == nil {
			return fmt.Errorf("department with local personnel was deleted")
		}
		return nil
	})
}

func TestEmployeeDirectoryBindingRequiresPersonnelAuthorityPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		sourceID, identityID, employeeID := utility.GenID(), utility.GenID(), utility.GenID()
		if err := dbmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: sourceID, TenantId: tenant, Kind: "ldap", Name: "人员绑定回归", Status: 1, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
			return err
		}
		if err := dbmodel.RequireOne(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Data(do.AdminExternalIdentity{Id: identityID, TenantId: tenant, SourceId: sourceID, ExternalId: "person", EmployeeId: employeeID, Username: "directory_person"}).Insert()); err != nil {
			return err
		}
		if err := dbmodel.RequireOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Data(do.AdminEmployee{Id: employeeID, TenantId: tenant, PrimaryIdentityId: identityID}).Insert()); err != nil {
			return err
		}
		for _, scope := range []int{DataScopeAll, DataScopeDept} {
			codes := []string{"system:identity-source:bind"}
			if scope == DataScopeDept {
				codes = append(codes, "system:dept:member-edit")
			}
			if err := bizfixture.SetActorPermissions(ctx, tx, f, scope, codes); err != nil {
				return err
			}
			if err := IdentitySource().Bind(ctx, identityID, f.User); err == nil {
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
		if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeAll, []string{"system:identity-source:bind", "system:dept:member-edit"}); err != nil {
			return err
		}
		if err := IdentitySource().Bind(ctx, identityID, f.User); err != nil {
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
		userID, deptID := utility.GenID(), utility.GenID()
		name := fmt.Sprintf("foreign_person_%d", userID)
		if err := tenancy.SetTenantScopeTx(ctx, tx, foreign, "shared"); err != nil {
			return err
		}
		if err := dbmodel.RequireOne(dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: deptID, TenantId: foreign, Name: name, Status: 1}).Insert()); err != nil {
			return err
		}
		if err := dbmodel.RequireOne(dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: userID, TenantId: foreign, Username: name, Password: "unusable-test-hash", Status: 1}).Insert()); err != nil {
			return err
		}
		if err := CreateLocalEmployeeTx(ctx, tx, foreign, userID); err != nil {
			return err
		}
		var other entity.AdminEmployee
		if err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: foreign, UserId: userID}).Scan(&other); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, tenant, "shared"); err != nil {
			return err
		}
		people, total, _, err := Employee().List(ctx, model.EmployeeQuery{Keyword: name})
		if err != nil || total != 0 || len(people) != 0 {
			return fmt.Errorf("personnel search leaked another tenant: %v", err)
		}
		if err = Employee().SetPrimary(ctx, other.Id, other.Version, 1); err == nil {
			return fmt.Errorf("assigned another tenant's person")
		}
		var person entity.AdminEmployee
		if err = dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, UserId: f.User}).Scan(&person); err != nil {
			return err
		}
		if err = Employee().SetPrimary(ctx, person.Id, person.Version, deptID); err == nil {
			return fmt.Errorf("assigned local person to another tenant's department")
		}
		return nil
	})
}
