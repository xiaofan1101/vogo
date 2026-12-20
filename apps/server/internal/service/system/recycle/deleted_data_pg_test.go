package recycle

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemconfig "vogo/internal/service/system/config"
	systemopenapi "vogo/internal/service/system/openapi"
	systemorg "vogo/internal/service/system/org"
	systemrole "vogo/internal/service/system/role"
	systemuser "vogo/internal/service/system/user"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func TestDeletedDataRestoresOnlyCurrentUserDeletionBatchPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.User, RoleId: f.OldRole}).Delete(); err != nil {
			return err
		}
		if err := systemuser.Default().Delete(ctx, []int64{f.User}); err != nil {
			return err
		}
		input := &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{f.User}}
		preview, err := New().Preview(ctx, input, "restore")
		if err != nil {
			return err
		}
		if preview.Records != 1 || preview.RelatedCount != 1 {
			return fmt.Errorf("unexpected preview: %+v", preview)
		}
		active, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.User, TenantId: consts.DefaultTenantId}).Count()
		if err != nil {
			return err
		}
		if active != 0 {
			return errors.New("preview must not persist a restoration")
		}
		if err := New().Restore(ctx, input); err != nil {
			return err
		}
		for _, item := range []struct {
			role int64
			want int
		}{{f.Role, 1}, {f.OldRole, 0}} {
			count, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.User, RoleId: item.role}).Count()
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
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := systemuser.Default().Delete(ctx, []int64{f.User}); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, Username: f.Username, Password: "unusable-test-hash", Status: 1}).Insert(); err != nil {
			return err
		}
		err := New().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{f.User}})
		if err == nil || !strings.Contains(err.Error(), "占用") {
			return fmt.Errorf("want a safe uniqueness error, got %v", err)
		}
		count, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.User}).Count()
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
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := systemuser.Default().Delete(ctx, []int64{f.User}); err != nil {
			return err
		}
		if err := systemrole.New().Delete(ctx, []int64{f.Role}); err != nil {
			return err
		}
		err := New().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{f.User}})
		if err == nil || !strings.Contains(err.Error(), "关联对象") {
			return fmt.Errorf("want dependency error, got %v", err)
		}
		count, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.User}).Count()
		if err != nil {
			return err
		}
		if count != 0 {
			return errors.New("failed dependency check restored parent")
		}
		return nil
	})
}

func TestDeletedDataRoleGrantAndDataScopePostgres(t *testing.T) {
	t.Cleanup(systemconfig.SetPlatformRuntimeValuesForTest(context.Background(), map[string]string{systemconfig.DeletedDataViewModeKey: "bottom"}))
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := systemuser.Default().Delete(ctx, []int64{f.User}); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:user:deleted:list"}); err != nil {
			return err
		}
		input := &model.DeletedDataListInput{Resource: "system:user", Keyword: f.Username, Page: 1, PageSize: 10}
		list, err := New().List(ctx, input)
		if err != nil {
			return err
		}
		if list.ViewMode != "bottom" || list.Total != 1 || len(list.Items) != 1 {
			return fmt.Errorf("delegated view grant returned %+v", list)
		}
		mutation := &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{f.User}}
		for _, action := range []string{"restore", "purge"} {
			if _, err := New().Preview(ctx, mutation, action); err == nil || !strings.Contains(err.Error(), "权限") {
				return fmt.Errorf("view grant allowed %s: %v", action, err)
			}
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:user:deleted:restore"}); err != nil {
			return err
		}
		if err := New().Restore(ctx, mutation); err == nil || !strings.Contains(err.Error(), "权限") {
			return fmt.Errorf("restore without view permission: %v", err)
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, []string{"system:user:deleted:list", "system:user:deleted:restore"}); err != nil {
			return err
		}
		list, err = New().List(ctx, input)
		if err != nil {
			return err
		}
		if list.Total != 0 {
			return errors.New("self scope leaked another user's deleted record/count")
		}
		if err := New().Restore(ctx, mutation); err == nil {
			return errors.New("self scope restored another user")
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:user:deleted:list", "system:user:deleted:restore"}); err != nil {
			return err
		}
		if err := New().Restore(ctx, mutation); err != nil {
			return fmt.Errorf("explicit ordinary-role grant could not restore: %w", err)
		}
		return nil
	})
}

func TestDeletedDataPurgeRemovesBindingsButPreservesRolesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := systemuser.Default().Delete(ctx, []int64{f.User}); err != nil {
			return err
		}
		input := &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{f.User}}
		if _, err := New().Preview(ctx, input, "purge"); err != nil {
			return err
		}
		stored, err := dao.AdminUser.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminUser{Id: f.User, TenantId: consts.DefaultTenantId}).Count()
		if err != nil {
			return err
		}
		if stored != 1 {
			return errors.New("purge preview persisted its deletion")
		}
		if err := New().Purge(ctx, input); err != nil {
			return err
		}
		for _, query := range []*gdb.Model{
			dao.AdminUser.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminUser{Id: f.User, TenantId: consts.DefaultTenantId}),
			dao.AdminUserRole.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminUserRole{UserId: f.User, TenantId: consts.DefaultTenantId}),
		} {
			count, err := query.Count()
			if err != nil {
				return err
			}
			if count != 0 {
				return errors.New("purge retained the selected user or owned bindings")
			}
		}
		count, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId}).WhereIn("id", []int64{f.Role, f.OldRole}).Count()
		if err != nil {
			return err
		}
		if count != 2 {
			return errors.New("purging bindings deleted their role endpoints")
		}
		return nil
	})
}

func TestDeletedDataRejectsForeignTenantAndActiveRowsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		otherID := snowflake.GenID()
		if err := pgtest.CreateTenantTx(ctx, tx, "deleted_foreign_fixture"); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, "deleted_foreign_fixture"); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: otherID, TenantId: "deleted_foreign_fixture", Username: f.Username, Password: "unusable-test-hash", Status: 1, DeleteBatchId: snowflake.GenID()}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: otherID, TenantId: "deleted_foreign_fixture"}).Delete(); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, consts.DefaultTenantId); err != nil {
			return err
		}
		if _, err := tx.Exec("SET LOCAL ROLE vogo_app"); err != nil {
			return err
		}
		list, err := New().List(ctx, &model.DeletedDataListInput{Resource: "system:user", Keyword: f.Username, Page: 1, PageSize: 10})
		if err != nil {
			return err
		}
		if list.Total != 0 || len(list.Items) != 0 {
			return errors.New("deleted list leaked an active row or another tenant")
		}
		for _, id := range []int64{f.User, otherID} {
			for _, action := range []string{"restore", "purge"} {
				if _, err := New().Preview(ctx, &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{id}}, action); err == nil {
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
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		deptID, postID := snowflake.GenID(), snowflake.GenID()
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: deptID, TenantId: consts.DefaultTenantId, Name: "删除依赖部门", Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminPost.Ctx(ctx).TX(tx).Data(do.AdminPost{Id: postID, TenantId: consts.DefaultTenantId, Name: "删除依赖岗位", Code: fmt.Sprintf("deleted_%d", postID), Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.User, TenantId: consts.DefaultTenantId}).Data(do.AdminUser{DeptId: deptID, PostIds: fmt.Sprintf(" %d ", postID)}).Update(); err != nil {
			return err
		}
		if err := systemorg.NewDeptService().Delete(ctx, []int64{deptID}); err == nil {
			return errors.New("deleted a department with an active user")
		}
		if err := systemorg.NewPostService().Delete(ctx, []int64{postID}); err == nil {
			return errors.New("deleted a post with an active user")
		}
		if err := systemuser.Default().Delete(ctx, []int64{f.User}); err != nil {
			return err
		}
		if err := systemorg.NewPostService().Delete(ctx, []int64{postID}); err != nil {
			return err
		}
		if err := New().Purge(ctx, &model.DeletedDataMutationInput{Resource: "system:post", Ids: []int64{postID}}); err == nil {
			return errors.New("purged the post needed by a recoverable user")
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminUser{Id: f.User, TenantId: consts.DefaultTenantId}).Data(do.AdminUser{DeleteBatchId: gdb.Raw("NULL")}).Update(); err != nil {
			return err
		}
		list, err := New().List(ctx, &model.DeletedDataListInput{Resource: "system:user", Keyword: f.Username, Page: 1, PageSize: 10})
		if err != nil {
			return err
		}
		if len(list.Items) != 1 || list.Items[0].RestoreBlockedReason != "missingDeletionBatch" {
			return errors.New("incomplete restore metadata missing from list")
		}
		if err := New().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{f.User}}); err == nil {
			return errors.New("restored a user with missing deletion metadata without a complete binding batch")
		}
		return nil
	})
}

func TestDeletedDataHiddenFieldsCannotBeSearchedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		hidden := fmt.Sprintf("hidden_name_%d", f.User)
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.User, TenantId: consts.DefaultTenantId}).Data(do.AdminUser{RealName: hidden}).Update(); err != nil {
			return err
		}
		if err := systemuser.Default().Delete(ctx, []int64{f.User}); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:user:deleted:list"}); err != nil {
			return err
		}
		roles, err := systemaccess.RoleIdsForUserTx(ctx, tx, consts.DefaultTenantId, f.Actor)
		if err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId}).WhereIn("id", roles).Data(do.AdminRole{FieldPermissions: gjson.New([]string{"system:user.realName:hidden"})}).Update(); err != nil {
			return err
		}
		list, err := New().List(ctx, &model.DeletedDataListInput{Resource: "system:user", Keyword: f.Username, Page: 1, PageSize: 10})
		if err != nil {
			return err
		}
		if len(list.Items) != 1 || list.Items[0].Values["real_name"] != "" {
			return errors.New("hidden real name leaked in deleted list")
		}
		list, err = New().List(ctx, &model.DeletedDataListInput{Resource: "system:user", Keyword: hidden, Page: 1, PageSize: 10})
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
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenantID := fmt.Sprintf("deleted_%d", snowflake.GenID())
		packageID := fmt.Sprint(snowflake.GenID())
		templateID := snowflake.GenID()
		code := fmt.Sprintf("fixture:package:%d", templateID)
		if _, err := dao.TenantPackage.Ctx(ctx).TX(tx).Data(do.TenantPackage{Id: packageID, Name: "删除套餐回归", Code: packageID, Status: 1, MenuIds: gjson.New([]int64{})}).Insert(); err != nil {
			return err
		}
		if _, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Data(do.Tenant{Id: tenantID, Name: "删除范围回归", Status: 1, PackageId: packageID}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{Id: templateID, TenantId: consts.DefaultTenantId, Name: code, Title: "套餐菜单回归", Type: 3, AuthCode: code, Status: 1}).Insert(); err != nil {
			return err
		}
		tenantCtx := bizctx.WithValues(ctx, bizctx.Values{TenantID: tenantID, UserID: f.Actor})
		if err := tenancy.SetTenantScopeTx(tenantCtx, tx, tenantID); err != nil {
			return err
		}
		if _, err := tx.Exec("SET LOCAL ROLE vogo_app"); err != nil {
			return err
		}
		// Use the exact persisted identifying fields, as a real restore does.
		row, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Where("id", tenantID).Fields("id AS name").One()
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
		if err := tenancy.SetTenantScopeTx(ctx, tx, consts.DefaultTenantId); err != nil {
			return err
		}
		return nil
	})
}

func TestDeletedUserRestoreRespectsQuotaPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := systemuser.Default().Delete(ctx, []int64{f.User}); err != nil {
			return err
		}
		usage, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId}).Count()
		if err != nil {
			return err
		}
		if _, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: consts.DefaultTenantId}).Data(do.Tenant{QuotaMaxUsers: usage}).Update(); err != nil {
			return err
		}
		if err := New().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{f.User}}); err == nil || !strings.Contains(err.Error(), "配额") {
			return fmt.Errorf("restoration ignored quota: %v", err)
		}
		count, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.User, TenantId: consts.DefaultTenantId}).Count()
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
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		root, parent, child := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		for _, id := range []int64{root, parent, child} {
			values := do.AdminDept{Id: id, TenantId: consts.DefaultTenantId, Name: fmt.Sprintf("恢复层级%d", id), Level: 1, TreePath: "0/", CreatedBy: f.Actor}
			if id == child {
				values.Pid = parent
				values.Level = 2
				values.TreePath = fmt.Sprintf("0/%d/", parent)
			}
			if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(values).Insert(); err != nil {
				return err
			}
		}
		if err := systemorg.NewDeptService().Delete(ctx, []int64{child}); err != nil {
			return err
		}
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{Id: parent, TenantId: consts.DefaultTenantId}).Data(do.AdminDept{Pid: root, Level: 2, TreePath: fmt.Sprintf("0/%d/", root)}).Update(); err != nil {
			return err
		}
		if err := New().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:dept", Ids: []int64{child}}); err != nil {
			return err
		}
		row, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{Id: child, TenantId: consts.DefaultTenantId}).Fields("level,tree_path").One()
		if err != nil {
			return err
		}
		if row["level"].Int() != 3 || row["tree_path"].String() != fmt.Sprintf("0/%d/%d/", root, parent) {
			return errors.New("restored department retained obsolete ancestry")
		}
		if err := systemrole.New().Delete(ctx, []int64{f.Role}); err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminRole{Id: f.Role, TenantId: consts.DefaultTenantId}).Data(do.AdminRole{FieldPermissions: gjson.New([]string{"*"})}).Update(); err != nil {
			return err
		}
		if err := New().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:role", Ids: []int64{f.Role}}); err == nil {
			return errors.New("role restoration bypassed wildcard field-permission protection")
		}
		return nil
	})
}

func TestDeletedDataPurgePreservesOtherRecoveryBatchesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := systemuser.Default().Delete(ctx, []int64{f.User}); err != nil {
			return err
		}
		if err := systemrole.New().Delete(ctx, []int64{f.Role}); err != nil {
			return err
		}
		roleInput := &model.DeletedDataMutationInput{Resource: "system:role", Ids: []int64{f.Role}}
		if err := New().Purge(ctx, roleInput); err == nil {
			return errors.New("role purge erased bindings needed by a deleted user's batch")
		}
		if err := New().Restore(ctx, roleInput); err != nil {
			return err
		}
		if err := New().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{f.User}}); err != nil {
			return err
		}
		count, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.User}).Count()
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
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		root, child, outside, other := snowflake.GenID(), snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		prefix := fmt.Sprintf("deleted_scope_fixture_%d", f.User)
		for _, id := range []int64{root, child, outside, other} {
			values := do.AdminDept{Id: id, TenantId: consts.DefaultTenantId, Name: fmt.Sprintf("%s_%d", prefix, id), Level: 1, TreePath: "0/", CreatedBy: f.Actor}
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
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor, TenantId: consts.DefaultTenantId}).Data(do.AdminUser{DeptId: root}).Update(); err != nil {
			return err
		}
		if err := systemorg.NewDeptService().Delete(ctx, []int64{child, other}); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDeptAndChildren, []string{"system:dept:deleted:list", "system:dept:deleted:restore"}); err != nil {
			return err
		}
		list, err := New().List(ctx, &model.DeletedDataListInput{Resource: "system:dept", Keyword: prefix, Page: 1, PageSize: 10})
		if err != nil {
			return err
		}
		if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Id != fmt.Sprint(child) {
			return errors.New("department scope omitted an authorized deleted descendant or leaked another subtree")
		}
		if err := New().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:dept", Ids: []int64{other}}); err == nil {
			return errors.New("restored a deleted department outside current subtree")
		}
		return New().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:dept", Ids: []int64{child}})
	})
}

// 恢复角色会让绑定它的 Token 重新得到开放 API 能力，与重新启用角色一样要求操作人有对应的业务权限。
func TestDeletedRoleRestoreChecksOpenAPIGrantsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		roleID := snowflake.GenID()
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: roleID, TenantId: consts.DefaultTenantId, Name: "开放接口角色", Code: fmt.Sprintf("restore_api_%d", roleID), DataScope: systemaccess.DataScopeSelf, Status: 1, ApiPermissions: gjson.New([]string{systemopenapi.OpenAPIJobTrigger})}).Insert(); err != nil {
			return err
		}
		if err := systemrole.New().Delete(ctx, []int64{roleID}); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:role:deleted:list", "system:role:deleted:restore"}); err != nil {
			return err
		}
		err := New().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:role", Ids: []int64{roleID}})
		if err == nil || !strings.Contains(err.Error(), "开放 API") {
			return fmt.Errorf("restoring a role with open API grants beyond the operator must be rejected, got %v", err)
		}
		return nil
	})
}

// 身份源映射在角色删除后仍保留：恢复被映射的角色会让映射重新把它授给命中的所有账号，与新增映射一样要求全部数据范围。
func TestDeletedMappedRoleRestoreRequiresAllDataScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		roleID := snowflake.GenID()
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: roleID, TenantId: consts.DefaultTenantId, Name: "映射角色", Code: fmt.Sprintf("restore_mapped_%d", roleID), DataScope: systemaccess.DataScopeSelf, Status: 1, CreatedBy: f.Actor}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminIdentityMapping.Ctx(ctx).TX(tx).Data(do.AdminIdentityMapping{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, SourceId: snowflake.GenID(), ExternalGroup: "ops", RoleId: roleID}).Insert(); err != nil {
			return err
		}
		if err := systemrole.New().Delete(ctx, []int64{roleID}); err != nil {
			return err
		}
		// 操作人只能看到自己创建的角色，回收站里看得到这个角色。
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, []string{"system:role:deleted:list", "system:role:deleted:restore"}); err != nil {
			return err
		}
		restore := &model.DeletedDataMutationInput{Resource: "system:role", Ids: []int64{roleID}}
		if err := New().Restore(ctx, restore); err == nil || !strings.Contains(err.Error(), "全部数据范围") {
			return fmt.Errorf("restoring a mapped role without the all-data scope must be rejected, got %v", err)
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:role:deleted:list", "system:role:deleted:restore"}); err != nil {
			return err
		}
		if err := New().Restore(ctx, restore); err != nil {
			return fmt.Errorf("an operator with the all-data scope must restore the mapped role, got %v", err)
		}
		return nil
	})
}

// 恢复后台用户时逐个核对它的岗位还在：岗位都在时连岗位一起恢复；用户删除后岗位也被删了，恢复报 recycle.post_missing，
// 用户留在回收站。防的是恢复出一个挂着已删除岗位的账号（岗位列表、按岗位授权都会算错）。
func TestDeletedUserRestoreRequiresItsPostsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		kept, removed := snowflake.GenID(), snowflake.GenID()
		for _, id := range []int64{kept, removed} {
			if _, err := dao.AdminPost.Ctx(ctx).TX(tx).Data(do.AdminPost{Id: id, TenantId: consts.DefaultTenantId, Name: fmt.Sprintf("恢复岗位%d", id), Code: fmt.Sprintf("restore_post_%d", id), Status: 1}).Insert(); err != nil {
				return err
			}
		}
		postIds := fmt.Sprintf("%d,%d", kept, removed)
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.User, TenantId: consts.DefaultTenantId}).Data(do.AdminUser{PostIds: postIds}).Update(); err != nil {
			return err
		}
		input := &model.DeletedDataMutationInput{Resource: "system:user", Ids: []int64{f.User}}
		if err := systemuser.Default().Delete(ctx, []int64{f.User}); err != nil {
			return err
		}
		if err := New().Restore(ctx, input); err != nil {
			return fmt.Errorf("a user whose posts all exist was not restored: %w", err)
		}
		restored, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.User, TenantId: consts.DefaultTenantId}).Value("post_ids")
		if err != nil || restored.String() != postIds {
			return fmt.Errorf("restored post ids = %q (err=%v), want %q", restored.String(), err, postIds)
		}

		if err := systemuser.Default().Delete(ctx, []int64{f.User}); err != nil {
			return err
		}
		if err := systemorg.NewPostService().Delete(ctx, []int64{removed}); err != nil {
			return err
		}
		if err := bizfixture.ExpectClientError(New().Restore(ctx, input), "recycle.post_missing"); err != nil {
			return fmt.Errorf("restoring a user whose post was deleted: %w", err)
		}
		active, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.User, TenantId: consts.DefaultTenantId}).Count()
		if err != nil || active != 0 {
			return fmt.Errorf("the rejected restoration left %d active rows (err=%v)", active, err)
		}
		return nil
	})
}
