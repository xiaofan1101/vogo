package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility"
)

func TestEmployeeLocalAccountIsVisibleWithoutGrantingDepartmentAccessPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		name := fmt.Sprintf("local_person_%d", utility.GenID())
		if err := User().Edit(ctx, &model.UserEditInput{Username: name, Password: "LocalPerson-9274!", RealName: "本地人员", Status: 1, DeptId: 2, RoleIds: []int64{f.role}}); err != nil {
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

func TestEmployeeLocalVisibilityScopeAndAccountLifecyclePostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		query := model.EmployeeQuery{Keyword: f.username, Unassigned: true}
		people, _, _, err := Employee().List(ctx, query)
		if err != nil {
			return err
		}
		var id, version int64
		for _, person := range people {
			if person.UserId == f.user {
				id, version = person.Id, person.Version
			}
		}
		if id == 0 {
			return fmt.Errorf("local fixture person missing")
		}
		if err = setDeletedFixtureActorPermissions(ctx, tx, f, DataScopeSelf, []string{"system:dept:members"}); err != nil {
			return err
		}
		people, total, canManage, err := Employee().List(ctx, query)
		if err != nil || total != 1 || len(people) != 1 || people[0].UserId != f.actor || canManage {
			return fmt.Errorf("self scope exposed another person: %v", err)
		}
		if err = Employee().SetPrimary(ctx, id, version, 1); err == nil {
			return fmt.Errorf("reader reassigned a person")
		}
		if err = setDeletedFixtureActorPermissions(ctx, tx, f, DataScopeDept, []string{"system:dept:members", "system:dept:member-edit"}); err != nil {
			return err
		}
		_, total, canManage, err = Employee().List(ctx, query)
		if err != nil || total != 0 || canManage {
			return fmt.Errorf("department scope leaked unassigned personnel: %v", err)
		}
		if err = Employee().SetPrimary(ctx, id, version, 1); err == nil {
			return fmt.Errorf("restricted department manager reassigned unassigned person")
		}
		if err = setDeletedFixtureActorPermissions(ctx, tx, f, DataScopeAll, []string{"system:user:list"}); err != nil {
			return err
		}
		if _, _, _, err = Employee().List(ctx, query); err == nil {
			return fmt.Errorf("account read permission implicitly grants personnel read")
		}
		if err = setDeletedFixtureActorPermissions(ctx, tx, f, DataScopeAll, []string{"system:dept:members", "system:dept:member-edit", "system:user:delete", "system:user:deleted:list", "system:user:deleted:restore", "system:user:deleted:purge"}); err != nil {
			return err
		}
		if err = User().Delete(ctx, []int64{f.user}); err != nil {
			return err
		}
		people, _, _, err = Employee().List(ctx, query)
		if err != nil {
			return err
		}
		for _, person := range people {
			if person.UserId == f.user {
				return fmt.Errorf("deleted local account remained in department list")
			}
		}
		if err = DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{f.user}}); err != nil {
			return err
		}
		people, _, _, err = Employee().List(ctx, query)
		if err != nil {
			return err
		}
		found := false
		for _, person := range people {
			if person.UserId == f.user {
				found = person.Id == id
			}
		}
		if !found {
			return fmt.Errorf("restore lost original personnel relationship")
		}
		if err = User().Delete(ctx, []int64{f.user}); err != nil {
			return err
		}
		if err = DeletedData().Purge(ctx, &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{f.user}}); err != nil {
			return err
		}
		count, err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: bizctx.TenantID(ctx), Id: id}).Count()
		if err != nil || count != 0 {
			return fmt.Errorf("purge left local personnel orphan: %v", err)
		}
		return nil
	})
}

func TestEmployeeDirectoryBindingRequiresPersonnelAuthorityPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		tenant := bizctx.TenantID(ctx)
		sourceID, identityID, employeeID := utility.GenID(), utility.GenID(), utility.GenID()
		if err := identityOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: sourceID, TenantId: tenant, Kind: "ldap", Name: "人员绑定回归", Status: 1, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
			return err
		}
		if err := identityOne(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Data(do.AdminExternalIdentity{Id: identityID, TenantId: tenant, SourceId: sourceID, ExternalId: "person", EmployeeId: employeeID, Username: "directory_person"}).Insert()); err != nil {
			return err
		}
		if err := identityOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Data(do.AdminEmployee{Id: employeeID, TenantId: tenant, PrimaryIdentityId: identityID}).Insert()); err != nil {
			return err
		}
		for _, scope := range []int{DataScopeAll, DataScopeDept} {
			codes := []string{"system:identity-source:bind"}
			if scope == DataScopeDept {
				codes = append(codes, "system:dept:member-edit")
			}
			if err := setDeletedFixtureActorPermissions(ctx, tx, f, scope, codes); err != nil {
				return err
			}
			if err := IdentitySource().Bind(ctx, identityID, f.user); err == nil {
				return fmt.Errorf("binding merged personnel without all-department personnel authority")
			}
			var person entity.AdminEmployee
			if err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, UserId: f.user, MergedIntoId: 0}).Scan(&person); err != nil {
				return err
			}
			if person.Id == 0 || person.PrimaryIdentityId != 0 {
				return fmt.Errorf("rejected binding changed local personnel")
			}
		}
		if err := setDeletedFixtureActorPermissions(ctx, tx, f, DataScopeAll, []string{"system:identity-source:bind", "system:dept:member-edit"}); err != nil {
			return err
		}
		if err := IdentitySource().Bind(ctx, identityID, f.user); err != nil {
			return err
		}
		var person entity.AdminEmployee
		if err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, UserId: f.user, MergedIntoId: 0}).Scan(&person); err != nil {
			return err
		}
		if person.Id != employeeID || person.PrimaryIdentityId != identityID {
			return fmt.Errorf("authorized binding did not retain directory personnel")
		}
		return nil
	})
}

func TestEmployeeAccountRestoreRequiresActiveOrganizationDepartmentPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		tenant := bizctx.TenantID(ctx)
		var person entity.AdminEmployee
		if err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, UserId: f.user}).Scan(&person); err != nil {
			return err
		}
		if err := Employee().SetPrimary(ctx, person.Id, person.Version, 1); err != nil {
			return err
		}
		if err := User().Delete(ctx, []int64{f.user}); err != nil {
			return err
		}
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenant, Id: 1}).Data(do.AdminDept{Status: 0}).Update(); err != nil {
			return err
		}
		input := &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{f.user}}
		if err := DeletedData().Restore(ctx, input); err == nil {
			return fmt.Errorf("restored local person into inactive department")
		}
		count, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: f.user}).Count()
		if err != nil || count != 0 {
			return fmt.Errorf("failed personnel validation restored account: %v", err)
		}
		if _, err = dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenant, Id: 1}).Data(do.AdminDept{Status: 1}).Update(); err != nil {
			return err
		}
		return DeletedData().Restore(ctx, input)
	})
}

func TestEmployeeRejectsForeignPeopleAndDepartmentsPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		tenant, foreign := bizctx.TenantID(ctx), "employee_foreign_fixture"
		userID, deptID := utility.GenID(), utility.GenID()
		name := fmt.Sprintf("foreign_person_%d", userID)
		if err := setTenantScopeTx(ctx, tx, foreign, "shared"); err != nil {
			return err
		}
		if err := identityOne(dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: deptID, TenantId: foreign, Name: name, Status: 1}).Insert()); err != nil {
			return err
		}
		if err := identityOne(dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: userID, TenantId: foreign, Username: name, Password: "unusable-test-hash", Status: 1}).Insert()); err != nil {
			return err
		}
		if err := createLocalEmployeeTx(ctx, tx, foreign, userID); err != nil {
			return err
		}
		var other entity.AdminEmployee
		if err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: foreign, UserId: userID}).Scan(&other); err != nil {
			return err
		}
		if err := setTenantScopeTx(ctx, tx, tenant, "shared"); err != nil {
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
		if err = dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, UserId: f.user}).Scan(&person); err != nil {
			return err
		}
		if err = Employee().SetPrimary(ctx, person.Id, person.Version, deptID); err == nil {
			return fmt.Errorf("assigned local person to another tenant's department")
		}
		return nil
	})
}
