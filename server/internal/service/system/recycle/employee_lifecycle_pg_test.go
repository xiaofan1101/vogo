package recycle

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	systemorg "vogo/internal/service/system/org"
	systemuser "vogo/internal/service/system/user"
	"vogo/internal/test/bizfixture"
)

func TestEmployeeLocalVisibilityScopeAndAccountLifecyclePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		query := model.EmployeeQuery{Keyword: f.Username, Unassigned: true}
		people, _, _, err := systemorg.NewEmployeeService().List(ctx, query)
		if err != nil {
			return err
		}
		var id, version int64
		for _, person := range people {
			if person.UserId == f.User {
				id, version = person.Id, person.Version
			}
		}
		if id == 0 {
			return fmt.Errorf("local fixture person missing")
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, []string{"system:dept:members"}); err != nil {
			return err
		}
		people, total, canManage, err := systemorg.NewEmployeeService().List(ctx, query)
		if err != nil || total != 1 || len(people) != 1 || people[0].UserId != f.Actor || canManage {
			return fmt.Errorf("self scope exposed another person: %v", err)
		}
		if err = systemorg.NewEmployeeService().SetPrimary(ctx, id, version, 1); err == nil {
			return fmt.Errorf("reader reassigned a person")
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, []string{"system:dept:members", "system:dept:member-edit"}); err != nil {
			return err
		}
		_, total, canManage, err = systemorg.NewEmployeeService().List(ctx, query)
		if err != nil || total != 0 || canManage {
			return fmt.Errorf("department scope leaked unassigned personnel: %v", err)
		}
		if err = systemorg.NewEmployeeService().SetPrimary(ctx, id, version, 1); err == nil {
			return fmt.Errorf("restricted department manager reassigned unassigned person")
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:user:list"}); err != nil {
			return err
		}
		if _, _, _, err = systemorg.NewEmployeeService().List(ctx, query); err == nil {
			return fmt.Errorf("account read permission implicitly grants personnel read")
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:dept:members", "system:dept:member-edit", "system:user:delete", "system:user:deleted:list", "system:user:deleted:restore", "system:user:deleted:purge"}); err != nil {
			return err
		}
		if err = systemuser.Default().Delete(ctx, []int64{f.User}); err != nil {
			return err
		}
		people, _, _, err = systemorg.NewEmployeeService().List(ctx, query)
		if err != nil {
			return err
		}
		for _, person := range people {
			if person.UserId == f.User {
				return fmt.Errorf("deleted local account remained in department list")
			}
		}
		if err = New().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{f.User}}); err != nil {
			return err
		}
		people, _, _, err = systemorg.NewEmployeeService().List(ctx, query)
		if err != nil {
			return err
		}
		found := false
		for _, person := range people {
			if person.UserId == f.User {
				found = person.Id == id
			}
		}
		if !found {
			return fmt.Errorf("restore lost original personnel relationship")
		}
		if err = systemuser.Default().Delete(ctx, []int64{f.User}); err != nil {
			return err
		}
		if err = New().Purge(ctx, &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{f.User}}); err != nil {
			return err
		}
		count, err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: bizctx.TenantID(ctx), Id: id}).Count()
		if err != nil || count != 0 {
			return fmt.Errorf("purge left local personnel orphan: %v", err)
		}
		return nil
	})
}

func TestEmployeeAccountRestoreRequiresActiveOrganizationDepartmentPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		var person entity.AdminEmployee
		if err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, UserId: f.User}).Scan(&person); err != nil {
			return err
		}
		if err := systemorg.NewEmployeeService().SetPrimary(ctx, person.Id, person.Version, 1); err != nil {
			return err
		}
		if err := systemuser.Default().Delete(ctx, []int64{f.User}); err != nil {
			return err
		}
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenant, Id: 1}).Data(do.AdminDept{Status: 0}).Update(); err != nil {
			return err
		}
		input := &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{f.User}}
		if err := New().Restore(ctx, input); err == nil {
			return fmt.Errorf("restored local person into inactive department")
		}
		count, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: f.User}).Count()
		if err != nil || count != 0 {
			return fmt.Errorf("failed personnel validation restored account: %v", err)
		}
		if _, err = dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenant, Id: 1}).Data(do.AdminDept{Status: 1}).Update(); err != nil {
			return err
		}
		return New().Restore(ctx, input)
	})
}
