package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/lib/pq"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

type deletedDataFixture struct {
	actor, user, role, oldRole int64
	username                   string
}

func withDeletedDataFixture(t *testing.T, test func(context.Context, gdb.TX, deletedDataFixture) error) {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
	rollback := errors.New("rollback deleted-data fixture")
	err := g.DB().Transaction(context.Background(), func(ctx context.Context, tx gdb.TX) error {
		if err := setTenantScopeTx(ctx, tx, consts.DefaultTenantId, "shared"); err != nil {
			return err
		}
		f := deletedDataFixture{actor: utility.GenID(), user: utility.GenID(), role: utility.GenID(), oldRole: utility.GenID()}
		f.username = fmt.Sprintf("deleted_fixture_%d", f.user)
		for _, id := range []int64{f.role, f.oldRole} {
			if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: id, TenantId: consts.DefaultTenantId, Name: "删除回归角色", Code: fmt.Sprintf("deleted_fixture_%d", id), DataScope: DataScopeSelf, Status: 1, CreatedBy: f.actor}).Insert(); err != nil {
				return err
			}
		}
		for _, id := range []int64{f.actor, f.user} {
			name := f.username
			if id == f.actor {
				name += "_actor"
			}
			if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: id, TenantId: consts.DefaultTenantId, Username: name, Password: "unusable-test-hash", RealName: "删除回归用户", Status: 1, CreatedBy: f.actor}).Insert(); err != nil {
				return err
			}
			if err := createLocalEmployeeTx(ctx, tx, consts.DefaultTenantId, id); err != nil {
				return err
			}
		}
		super, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId, Code: consts.RoleCodePlatformSuperAdmin}).Fields("id").One()
		if err != nil {
			return err
		}
		if super.IsEmpty() {
			return errors.New("integration database needs the default superadmin role")
		}
		for _, binding := range [][2]int64{{f.actor, super["id"].Int64()}, {f.user, f.role}, {f.user, f.oldRole}} {
			if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: utility.GenID(), TenantId: consts.DefaultTenantId, UserId: binding[0], RoleId: binding[1]}).Insert(); err != nil {
				return err
			}
		}
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.actor})
		if err := test(ctx, tx, f); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		var pg *pq.Error
		if errors.As(err, &pg) {
			t.Logf("fixture database error: code=%s column=%s message=%s", pg.Code, pg.Column, pg.Message)
		}
		t.Fatalf("deleted-data transaction: %v", err)
	}
}

func TestDeletedDataRestoresOnlyCurrentUserDeletionBatchPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.user, RoleId: f.oldRole}).Delete(); err != nil {
			return err
		}
		if err := User().Delete(ctx, []int64{f.user}); err != nil {
			return err
		}
		input := &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{f.user}}
		preview, err := DeletedData().Preview(ctx, input, "restore")
		if err != nil {
			return err
		}
		if preview.Records != 1 || preview.RelatedCount != 1 {
			return fmt.Errorf("unexpected preview: %+v", preview)
		}
		active, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.user, TenantId: consts.DefaultTenantId}).Count()
		if err != nil {
			return err
		}
		if active != 0 {
			return errors.New("preview must not persist a restoration")
		}
		if err := DeletedData().Restore(ctx, input); err != nil {
			return err
		}
		for _, item := range []struct {
			role int64
			want int
		}{{f.role, 1}, {f.oldRole, 0}} {
			count, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.user, RoleId: item.role}).Count()
			if err != nil {
				return err
			}
			if count != item.want {
				return fmt.Errorf("restored role %d count=%d, want=%d", item.role, count, item.want)
			}
		}
		return nil
	})
}

func TestDeletedDataUniqueConflictRollsBackMainAndBindingsPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		if err := User().Delete(ctx, []int64{f.user}); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: utility.GenID(), TenantId: consts.DefaultTenantId, Username: f.username, Password: "unusable-test-hash", Status: 1}).Insert(); err != nil {
			return err
		}
		err := DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{f.user}})
		if err == nil || !strings.Contains(err.Error(), "占用") {
			return fmt.Errorf("want a safe uniqueness error, got %v", err)
		}
		count, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.user}).Count()
		if err != nil {
			return err
		}
		if count != 0 {
			return errors.New("failed restoration revived bindings")
		}
		return nil
	})
}

func TestDeletedDataMissingDependencyRollsBackRestorePostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		if err := User().Delete(ctx, []int64{f.user}); err != nil {
			return err
		}
		if err := Role().Delete(ctx, []int64{f.role}); err != nil {
			return err
		}
		err := DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{f.user}})
		if err == nil || !strings.Contains(err.Error(), "关联对象") {
			return fmt.Errorf("want dependency error, got %v", err)
		}
		count, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.user}).Count()
		if err != nil {
			return err
		}
		if count != 0 {
			return errors.New("failed dependency check restored parent")
		}
		return nil
	})
}

func setDeletedFixtureActorPermissions(ctx context.Context, tx gdb.TX, f deletedDataFixture, scope int, codes []string) error {
	if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.actor}).Delete(); err != nil {
		return err
	}
	roleID := utility.GenID()
	if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: roleID, TenantId: consts.DefaultTenantId, Name: "删除权限回归", Code: fmt.Sprintf("deleted_permission_%d", roleID), DataScope: scope, Status: 1}).Insert(); err != nil {
		return err
	}
	if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: utility.GenID(), TenantId: consts.DefaultTenantId, UserId: f.actor, RoleId: roleID}).Insert(); err != nil {
		return err
	}
	for _, code := range codes {
		id := utility.GenID()
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{Id: id, TenantId: consts.DefaultTenantId, Name: fmt.Sprintf("DeletedPermission%d", id), Title: "删除权限回归", Type: 3, AuthCode: code, Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: utility.GenID(), TenantId: consts.DefaultTenantId, RoleId: roleID, MenuId: id}).Insert(); err != nil {
			return err
		}
	}
	return nil
}

func TestDeletedDataRoleGrantAndDataScopePostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		if err := User().Delete(ctx, []int64{f.user}); err != nil {
			return err
		}
		if err := setDeletedFixtureActorPermissions(ctx, tx, f, DataScopeAll, []string{"system:user:deleted:list"}); err != nil {
			return err
		}
		input := &model.DeletedDataListInput{Resource: "system:user", Keyword: f.username, Page: 1, PageSize: 10}
		list, err := DeletedData().List(ctx, input)
		if err != nil {
			return err
		}
		if list.Total != 1 || len(list.Items) != 1 {
			return fmt.Errorf("delegated view grant returned %+v", list)
		}
		mutation := &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{f.user}}
		for _, action := range []string{"restore", "purge"} {
			if _, err := DeletedData().Preview(ctx, mutation, action); err == nil || !strings.Contains(err.Error(), "权限") {
				return fmt.Errorf("view grant allowed %s: %v", action, err)
			}
		}
		if err := setDeletedFixtureActorPermissions(ctx, tx, f, DataScopeAll, []string{"system:user:deleted:restore"}); err != nil {
			return err
		}
		if err := DeletedData().Restore(ctx, mutation); err == nil || !strings.Contains(err.Error(), "权限") {
			return fmt.Errorf("restore without view permission: %v", err)
		}
		if err := setDeletedFixtureActorPermissions(ctx, tx, f, DataScopeSelf, []string{"system:user:deleted:list", "system:user:deleted:restore"}); err != nil {
			return err
		}
		list, err = DeletedData().List(ctx, input)
		if err != nil {
			return err
		}
		if list.Total != 0 {
			return errors.New("self scope leaked another user's deleted record/count")
		}
		if err := DeletedData().Restore(ctx, mutation); err == nil {
			return errors.New("self scope restored another user")
		}
		if err := setDeletedFixtureActorPermissions(ctx, tx, f, DataScopeAll, []string{"system:user:deleted:list", "system:user:deleted:restore"}); err != nil {
			return err
		}
		if err := DeletedData().Restore(ctx, mutation); err != nil {
			return fmt.Errorf("explicit ordinary-role grant could not restore: %w", err)
		}
		return nil
	})
}

func TestDeletedDataPurgeRemovesBindingsButPreservesRolesPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		if err := User().Delete(ctx, []int64{f.user}); err != nil {
			return err
		}
		input := &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{f.user}}
		if _, err := DeletedData().Preview(ctx, input, "purge"); err != nil {
			return err
		}
		stored, err := dao.AdminUser.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminUser{Id: f.user, TenantId: consts.DefaultTenantId}).Count()
		if err != nil {
			return err
		}
		if stored != 1 {
			return errors.New("purge preview persisted its deletion")
		}
		if err := DeletedData().Purge(ctx, input); err != nil {
			return err
		}
		for _, query := range []*gdb.Model{
			dao.AdminUser.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminUser{Id: f.user, TenantId: consts.DefaultTenantId}),
			dao.AdminUserRole.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminUserRole{UserId: f.user, TenantId: consts.DefaultTenantId}),
		} {
			count, err := query.Count()
			if err != nil {
				return err
			}
			if count != 0 {
				return errors.New("purge retained the selected user or owned bindings")
			}
		}
		count, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId}).WhereIn("id", []int64{f.role, f.oldRole}).Count()
		if err != nil {
			return err
		}
		if count != 2 {
			return errors.New("purging bindings deleted their role endpoints")
		}
		return nil
	})
}

func TestDeletedMemberGroupCannotMakeRestrictedMenuPublicPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		groupID, menuID := utility.GenID(), utility.GenID()
		if _, err := dao.TenantMemberGroup.Ctx(ctx).TX(tx).Data(do.TenantMemberGroup{Id: groupID, TenantId: consts.DefaultTenantId, Name: "权限回归分组", Code: fmt.Sprintf("deleted_group_%d", groupID), Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.TenantMemberMenu.Ctx(ctx).TX(tx).Data(do.TenantMemberMenu{Id: menuID, TenantId: consts.DefaultTenantId, Name: "分组限定菜单", Path: "/fixture", MenuType: "menu", Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.TenantMemberGroupMenu.Ctx(ctx).TX(tx).Data(do.TenantMemberGroupMenu{Id: utility.GenID(), TenantId: consts.DefaultTenantId, GroupId: groupID, MenuId: menuID}).Insert(); err != nil {
			return err
		}
		if err := Member().GroupDelete(ctx, []int64{groupID}); err == nil || !strings.Contains(err.Error(), "菜单") {
			return fmt.Errorf("deleting a group with menu grants must be blocked: %v", err)
		}
		count, err := dao.TenantMemberGroupMenu.Ctx(ctx).TX(tx).Where(do.TenantMemberGroupMenu{TenantId: consts.DefaultTenantId, MenuId: menuID}).Count()
		if err != nil {
			return err
		}
		if count != 1 {
			return errors.New("group deletion removed the menu's visibility restriction")
		}
		if err := Member().MenuDelete(ctx, []int64{menuID}); err != nil {
			return err
		}
		if err := Member().GroupDelete(ctx, []int64{groupID}); err != nil {
			return err
		}
		groupInput := &model.DeletedDataMutationInput{Resource: "member:group", Ids: []int64{groupID}}
		menuInput := &model.DeletedDataMutationInput{Resource: "member:menu", Ids: []int64{menuID}}
		if err := DeletedData().Purge(ctx, groupInput); err == nil {
			return errors.New("purge erased the deleted menu's pending visibility restriction")
		}
		if err := DeletedData().Restore(ctx, menuInput); err == nil {
			return errors.New("restored a restricted menu without its group")
		}
		if err := DeletedData().Restore(ctx, groupInput); err != nil {
			return err
		}
		if err := DeletedData().Restore(ctx, menuInput); err != nil {
			return err
		}
		count, err = dao.TenantMemberGroupMenu.Ctx(ctx).TX(tx).Where(do.TenantMemberGroupMenu{TenantId: consts.DefaultTenantId, MenuId: menuID, GroupId: groupID}).Count()
		if err != nil {
			return err
		}
		if count != 1 {
			return errors.New("menu recovery lost its group visibility restriction")
		}
		return nil
	})
}

func TestDeletedDataRejectsForeignTenantAndActiveRowsPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		otherID := utility.GenID()
		if err := setTenantScopeTx(ctx, tx, "deleted_foreign_fixture", "shared"); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: otherID, TenantId: "deleted_foreign_fixture", Username: f.username, Password: "unusable-test-hash", Status: 1, DeleteBatchId: utility.GenID()}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: otherID, TenantId: "deleted_foreign_fixture"}).Delete(); err != nil {
			return err
		}
		if err := setTenantScopeTx(ctx, tx, consts.DefaultTenantId, "shared"); err != nil {
			return err
		}
		if _, err := tx.Exec("SET LOCAL ROLE vogo_app"); err != nil {
			return err
		}
		list, err := DeletedData().List(ctx, &model.DeletedDataListInput{Resource: "system:user", Keyword: f.username, Page: 1, PageSize: 10})
		if err != nil {
			return err
		}
		if list.Total != 0 || len(list.Items) != 0 {
			return errors.New("deleted list leaked an active row or another tenant")
		}
		for _, id := range []int64{f.user, otherID} {
			for _, action := range []string{"restore", "purge"} {
				if _, err := DeletedData().Preview(ctx, &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{id}}, action); err == nil {
					return fmt.Errorf("%s accepted active/foreign row", action)
				}
			}
		}
		// A query omitting tenant_id must also be isolated by the database role.
		count, err := dao.AdminUser.Ctx(ctx).TX(tx).Unscoped().Where("id", otherID).Count()
		if err != nil {
			return err
		}
		if count != 0 {
			return errors.New("RLS did not hide another tenant")
		}
		return nil
	})
}

func TestDeletedDataMissingBatchAndIndependentChildrenPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		deptID, postID := utility.GenID(), utility.GenID()
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: deptID, TenantId: consts.DefaultTenantId, Name: "删除依赖部门", Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminPost.Ctx(ctx).TX(tx).Data(do.AdminPost{Id: postID, TenantId: consts.DefaultTenantId, Name: "删除依赖岗位", Code: fmt.Sprintf("deleted_%d", postID), Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.user, TenantId: consts.DefaultTenantId}).Data(do.AdminUser{DeptId: deptID, PostIds: fmt.Sprintf(" %d ", postID)}).Update(); err != nil {
			return err
		}
		if err := Dept().Delete(ctx, []int64{deptID}); err == nil {
			return errors.New("deleted a department with an active user")
		}
		if err := Post().Delete(ctx, []int64{postID}); err == nil {
			return errors.New("deleted a post with an active user")
		}
		if err := User().Delete(ctx, []int64{f.user}); err != nil {
			return err
		}
		if err := Post().Delete(ctx, []int64{postID}); err != nil {
			return err
		}
		if err := DeletedData().Purge(ctx, &model.DeletedDataMutationInput{Resource: "system:post", Ids: []int64{postID}}); err == nil {
			return errors.New("purged the post needed by a recoverable user")
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminUser{Id: f.user, TenantId: consts.DefaultTenantId}).Data(do.AdminUser{DeleteBatchId: gdb.Raw("NULL")}).Update(); err != nil {
			return err
		}
		list, err := DeletedData().List(ctx, &model.DeletedDataListInput{Resource: "system:user", Keyword: f.username, Page: 1, PageSize: 10})
		if err != nil {
			return err
		}
		if len(list.Items) != 1 || list.Items[0].RestoreBlockedReason != "missingDeletionBatch" {
			return errors.New("incomplete restore metadata missing from list")
		}
		if err := DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{f.user}}); err == nil {
			return errors.New("restored a user with missing deletion metadata without a complete binding batch")
		}
		return nil
	})
}

func TestDeletedDataHiddenFieldsCannotBeSearchedPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		hidden := fmt.Sprintf("hidden_name_%d", f.user)
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.user, TenantId: consts.DefaultTenantId}).Data(do.AdminUser{RealName: hidden}).Update(); err != nil {
			return err
		}
		if err := User().Delete(ctx, []int64{f.user}); err != nil {
			return err
		}
		if err := setDeletedFixtureActorPermissions(ctx, tx, f, DataScopeAll, []string{"system:user:deleted:list"}); err != nil {
			return err
		}
		roles, err := roleIdsForUserTx(ctx, tx, consts.DefaultTenantId, f.actor)
		if err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId}).WhereIn("id", roles).Data(do.AdminRole{FieldPermissions: gjson.New([]string{"system:user.realName:hidden"})}).Update(); err != nil {
			return err
		}
		list, err := DeletedData().List(ctx, &model.DeletedDataListInput{Resource: "system:user", Keyword: f.username, Page: 1, PageSize: 10})
		if err != nil {
			return err
		}
		if len(list.Items) != 1 || list.Items[0].Values["real_name"] != "" {
			return errors.New("hidden real name leaked in deleted list")
		}
		list, err = DeletedData().List(ctx, &model.DeletedDataListInput{Resource: "system:user", Keyword: hidden, Page: 1, PageSize: 10})
		if err != nil {
			return err
		}
		if list.Total != 0 {
			return errors.New("hidden real name leaked through search/count")
		}
		return nil
	})
}

func TestDeletedMenuPackageValidationPreservesTenantScopePostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		tenantID := fmt.Sprintf("deleted_%d", utility.GenID())
		packageID := fmt.Sprint(utility.GenID())
		templateID := utility.GenID()
		code := fmt.Sprintf("fixture:package:%d", templateID)
		if _, err := dao.TenantPackage.Ctx(ctx).TX(tx).Data(do.TenantPackage{Id: packageID, Name: "删除套餐回归", Code: packageID, Status: 1, MenuIds: gjson.New([]int64{})}).Insert(); err != nil {
			return err
		}
		if _, err := dbmodel.PublicTX(ctx, tx, dao.Tenant).Data(do.Tenant{Id: tenantID, Name: "删除范围回归", SchemaMode: "shared", Status: 1, PackageId: packageID}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{Id: templateID, TenantId: consts.DefaultTenantId, Name: code, Title: "套餐菜单回归", Type: 3, AuthCode: code, Status: 1}).Insert(); err != nil {
			return err
		}
		tenantCtx := bizctx.WithValues(ctx, bizctx.Values{TenantID: tenantID, UserID: f.actor})
		if err := setTenantScopeTx(tenantCtx, tx, tenantID, "shared"); err != nil {
			return err
		}
		if _, err := tx.Exec("SET LOCAL ROLE vogo_app"); err != nil {
			return err
		}
		// Use the exact persisted identifying fields, as a real restore does.
		row, err := dbmodel.PublicTX(ctx, tx, dao.Tenant).Where("id", tenantID).Fields("id AS name").One()
		if err != nil {
			return err
		}
		row["auth_code"] = g.NewVar(code)
		row["path"] = g.NewVar("")
		if err := validateDeletedMenuPackageTx(tenantCtx, tx, row); err == nil || !strings.Contains(err.Error(), "套餐授权") {
			return fmt.Errorf("expected package authorization rejection: %w", err)
		}
		current, err := tx.GetValue("SELECT current_setting('app.tenant_id')")
		if err != nil {
			return err
		}
		if current.String() != tenantID {
			return errors.New("package read leaked platform RLS scope")
		}
		if _, err := dao.TenantPackage.Ctx(ctx).TX(tx).Where(do.TenantPackage{Id: packageID}).Data(do.TenantPackage{MenuIds: gjson.New([]int64{templateID})}).Update(); err != nil {
			return err
		}
		if err := validateDeletedMenuPackageTx(tenantCtx, tx, row); err != nil {
			return err
		}
		current, err = tx.GetValue("SELECT current_setting('app.tenant_id')")
		if err != nil {
			return err
		}
		if current.String() != tenantID {
			return errors.New("successful package read leaked platform RLS scope")
		}
		if err := setTenantScopeTx(ctx, tx, consts.DefaultTenantId, "shared"); err != nil {
			return err
		}
		return nil
	})
}

func TestDeletedUserRestoreRespectsQuotaPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		if err := User().Delete(ctx, []int64{f.user}); err != nil {
			return err
		}
		usage, err := Tenant().getQuotaUsage(ctx, consts.DefaultTenantId, "max_users")
		if err != nil {
			return err
		}
		override, err := dbmodel.PublicTX(ctx, tx, dao.TenantQuota).Where(do.TenantQuota{TenantId: consts.DefaultTenantId, QuotaKey: "max_users"}).One()
		if err != nil {
			return err
		}
		if override.IsEmpty() {
			if _, err := dbmodel.PublicTX(ctx, tx, dao.TenantQuota).Data(do.TenantQuota{Id: fmt.Sprint(utility.GenID()), TenantId: consts.DefaultTenantId, QuotaKey: "max_users", QuotaValue: usage}).Insert(); err != nil {
				return err
			}
		} else {
			if _, err := dbmodel.PublicTX(ctx, tx, dao.TenantQuota).Where(do.TenantQuota{Id: override["id"].String()}).Data(do.TenantQuota{QuotaValue: usage}).Update(); err != nil {
				return err
			}
		}
		if err := DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{f.user}}); err == nil || !strings.Contains(err.Error(), "配额") {
			return fmt.Errorf("restoration ignored quota: %v", err)
		}
		count, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.user, TenantId: consts.DefaultTenantId}).Count()
		if err != nil {
			return err
		}
		if count != 0 {
			return errors.New("quota rejection changed user state")
		}
		return nil
	})
}

func TestDeletedDataRestoreRebuildsHierarchyAndValidatesRoleFieldsPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		root, parent, child := utility.GenID(), utility.GenID(), utility.GenID()
		for _, id := range []int64{root, parent, child} {
			values := do.AdminDept{Id: id, TenantId: consts.DefaultTenantId, Name: fmt.Sprintf("恢复层级%d", id), Level: 1, TreePath: "0/", CreatedBy: f.actor}
			if id == child {
				values.Pid = parent
				values.Level = 2
				values.TreePath = fmt.Sprintf("0/%d/", parent)
			}
			if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(values).Insert(); err != nil {
				return err
			}
		}
		if err := Dept().Delete(ctx, []int64{child}); err != nil {
			return err
		}
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{Id: parent, TenantId: consts.DefaultTenantId}).Data(do.AdminDept{Pid: root, Level: 2, TreePath: fmt.Sprintf("0/%d/", root)}).Update(); err != nil {
			return err
		}
		if err := DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:dept", Ids: []int64{child}}); err != nil {
			return err
		}
		row, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{Id: child, TenantId: consts.DefaultTenantId}).Fields("level,tree_path").One()
		if err != nil {
			return err
		}
		if row["level"].Int() != 3 || row["tree_path"].String() != fmt.Sprintf("0/%d/%d/", root, parent) {
			return errors.New("restored department retained obsolete ancestry")
		}
		if err := Role().Delete(ctx, []int64{f.role}); err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminRole{Id: f.role, TenantId: consts.DefaultTenantId}).Data(do.AdminRole{FieldPermissions: gjson.New([]string{"*"})}).Update(); err != nil {
			return err
		}
		if err := DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:role", Ids: []int64{f.role}}); err == nil {
			return errors.New("role restoration bypassed wildcard field-permission protection")
		}
		return nil
	})
}

func TestDeletedDataPurgePreservesOtherRecoveryBatchesPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		if err := User().Delete(ctx, []int64{f.user}); err != nil {
			return err
		}
		if err := Role().Delete(ctx, []int64{f.role}); err != nil {
			return err
		}
		roleInput := &model.DeletedDataMutationInput{Resource: "system:role", Ids: []int64{f.role}}
		if err := DeletedData().Purge(ctx, roleInput); err == nil {
			return errors.New("role purge erased bindings needed by a deleted user's batch")
		}
		if err := DeletedData().Restore(ctx, roleInput); err != nil {
			return err
		}
		if err := DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{f.user}}); err != nil {
			return err
		}
		count, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.user}).Count()
		if err != nil {
			return err
		}
		if count != 2 {
			return errors.New("recovering the user silently lost a role binding")
		}
		return nil
	})
}

func TestDeletedDepartmentScopeIncludesOnlyAuthorizedDeletedDescendantsPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		root, child, outside, other := utility.GenID(), utility.GenID(), utility.GenID(), utility.GenID()
		prefix := fmt.Sprintf("deleted_scope_fixture_%d", f.user)
		for _, id := range []int64{root, child, outside, other} {
			values := do.AdminDept{Id: id, TenantId: consts.DefaultTenantId, Name: fmt.Sprintf("%s_%d", prefix, id), Level: 1, TreePath: "0/", CreatedBy: f.actor}
			if id == child {
				values.Pid = root
				values.Level = 2
				values.TreePath = fmt.Sprintf("0/%d/", root)
			}
			if id == other {
				values.Pid = outside
				values.Level = 2
				values.TreePath = fmt.Sprintf("0/%d/", outside)
			}
			if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(values).Insert(); err != nil {
				return err
			}
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.actor, TenantId: consts.DefaultTenantId}).Data(do.AdminUser{DeptId: root}).Update(); err != nil {
			return err
		}
		if err := Dept().Delete(ctx, []int64{child, other}); err != nil {
			return err
		}
		if err := setDeletedFixtureActorPermissions(ctx, tx, f, DataScopeDeptAndChildren, []string{"system:dept:deleted:list", "system:dept:deleted:restore"}); err != nil {
			return err
		}
		list, err := DeletedData().List(ctx, &model.DeletedDataListInput{Resource: "system:dept", Keyword: prefix, Page: 1, PageSize: 10})
		if err != nil {
			return err
		}
		if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Id != fmt.Sprint(child) {
			return errors.New("department scope omitted an authorized deleted descendant or leaked another subtree")
		}
		if err := DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:dept", Ids: []int64{other}}); err == nil {
			return errors.New("restored a deleted department outside current subtree")
		}
		return DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:dept", Ids: []int64{child}})
	})
}
