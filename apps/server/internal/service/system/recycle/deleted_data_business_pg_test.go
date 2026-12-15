package recycle

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	recyclecatalog "vogo/internal/library/recyclecatalog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	notificationservice "vogo/internal/service/notification"
	systemdict "vogo/internal/service/system/dict"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func TestDeletedPlatformEnvironmentUsesExplicitTargetTenantPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenantID := fmt.Sprintf("dd_target_%d", snowflake.GenID())
		id := snowflake.GenID()
		if err := pgtest.CreateTenantTx(ctx, tx, tenantID); err != nil {
			return err
		}
		if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
			_, err := dao.AgentRuntimeEnvironment.Ctx(ctx).TX(tx).Data(do.AgentRuntimeEnvironment{Id: id, TenantId: tenantID, Code: "restore-target", Name: "Restore target", Status: "enabled", DeletedAt: gtime.Now(), DeleteBatchId: snowflake.GenID()}).Insert()
			return err
		}); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, consts.DefaultTenantId); err != nil {
			return err
		}
		out, err := DeletedData().List(ctx, &model.DeletedDataListInput{Resource: "agent-manager:environment", TargetTenantId: tenantID, Page: 1, PageSize: 10})
		if err != nil {
			return err
		}
		if len(out.Items) != 1 || out.Items[0].Id != fmt.Sprint(id) {
			t.Fatal("platform query used the wrong tenant")
		}
		if err := DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "agent-manager:environment", TargetTenantId: tenantID, Ids: []int64{id}}); err != nil {
			return err
		}
		current, err := tx.GetValue("SELECT current_setting('app.tenant_id')")
		if err != nil {
			return err
		}
		if current.String() != consts.DefaultTenantId {
			t.Fatal("target query leaked its RLS context")
		}
		if _, err := DeletedData().List(ctx, &model.DeletedDataListInput{Resource: "system:user", TargetTenantId: tenantID, Page: 1, PageSize: 10}); err == nil {
			t.Fatal("generic resource accepted a cross-tenant target")
		}
		foreignCtx := bizctx.WithValues(ctx, bizctx.Values{TenantID: tenantID})
		if _, err := DeletedData().List(foreignCtx, &model.DeletedDataListInput{Resource: "agent-manager:environment", TargetTenantId: consts.DefaultTenantId, Page: 1, PageSize: 10}); err == nil {
			t.Fatal("ordinary tenant used the platform target option")
		}
		return nil
	})
}

func TestDeletedPublicPackageRestoresStringIdentityAndRejectsReferencesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id := fmt.Sprintf("pkg_%d", snowflake.GenID())
		if _, err := dao.TenantPackage.Ctx(ctx).TX(tx).Data(do.TenantPackage{Id: id, Name: "restore package", Code: id, Status: 1, CreatedBy: f.Actor, DeletedAt: gtime.Now()}).Insert(); err != nil {
			return err
		}
		input := &model.DeletedDataMutationInput{Resource: "tenant:package", Keys: []string{id}}
		if _, err := DeletedData().Preview(ctx, input, "restore"); err != nil {
			return err
		}
		if err := DeletedData().Restore(ctx, input); err != nil {
			return err
		}
		if _, err := tx.Ctx(ctx).Exec(`UPDATE public.tenant_package SET deleted_at=now() WHERE id=$1`, id); err != nil {
			return err
		}
		tenantID := fmt.Sprintf("dd_pkg_%d", snowflake.GenID())
		if _, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Data(do.Tenant{Id: tenantID, Name: "package reference", PackageId: id, Status: 2}).Insert(); err != nil {
			return err
		}
		if err := DeletedData().Purge(ctx, input); err == nil {
			t.Fatal("purged package referenced by a disabled tenant")
		}
		return nil
	})
}

func TestDeletedEveryRegisteredResourceCanQueryPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		for key := range recyclecatalog.DeletedDataResources {
			if _, err := DeletedData().List(ctx, &model.DeletedDataListInput{Resource: key, Page: 1, PageSize: 1}); err != nil {
				return fmt.Errorf("resource %s: %w", key, err)
			}
		}
		return nil
	})
}

func TestDeletedNoticePreservesReadStateAndIndependentDismissalPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id, receipt, oldReceipt := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		if _, err := dao.AdminNotice.Ctx(ctx).TX(tx).Data(do.AdminNotice{Id: id, TenantId: consts.DefaultTenantId, Title: "notice recovery", Content: "content", Status: 1, CreatedBy: f.Actor, PublishedAt: gtime.Now()}).Insert(); err != nil {
			return err
		}
		for _, item := range []do.AdminNoticeRecipient{{Id: receipt, TenantId: consts.DefaultTenantId, NoticeId: id, UserId: f.User, IsRead: true, ReadAt: gtime.Now()}, {Id: oldReceipt, TenantId: consts.DefaultTenantId, NoticeId: id, UserId: f.Actor, IsRead: false}} {
			if _, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Data(item).Insert(); err != nil {
				return err
			}
		}
		if _, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: consts.DefaultTenantId, Id: oldReceipt}).Delete(); err != nil {
			return err
		}
		if err := notificationservice.Notice().Delete(ctx, []int64{id}); err != nil {
			return err
		}
		preview, err := DeletedData().Preview(ctx, &model.DeletedDataMutationInput{Resource: "system:notice", Ids: []int64{id}}, "restore")
		if err != nil {
			return err
		}
		if preview.RelatedCount != 1 {
			t.Fatalf("restoration includes independently deleted receipts: %+v", preview)
		}
		if err := DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:notice", Ids: []int64{id}}); err != nil {
			return err
		}
		rows, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: consts.DefaultTenantId, NoticeId: id}).Fields("id,is_read,read_at").All()
		if err != nil {
			return err
		}
		if len(rows) != 1 || rows[0]["id"].Int64() != receipt || !rows[0]["is_read"].Bool() || rows[0]["read_at"].IsNil() {
			t.Fatalf("notice receipt state changed: %+v", rows)
		}
		return nil
	})
}

func TestDeletedDictionaryRequiresParentAndPreservesRecoverableReferencesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		typeID, dataID := snowflake.GenID(), snowflake.GenID()
		key := fmt.Sprintf("deleted_dict_%d", typeID)
		if err := systemdict.DictType().Edit(ctx, &model.DictTypeEditInput{Name: key, Type: key, Status: 1}); err != nil {
			return err
		}
		row, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: consts.DefaultTenantId, Type: key}).Fields("id").One()
		if err != nil {
			return err
		}
		typeID = row["id"].Int64()
		if _, err = dao.SysDictData.Ctx(ctx).TX(tx).Data(do.SysDictData{Id: dataID, TenantId: consts.DefaultTenantId, DictType: key, Label: "test", Value: "test", CreatedBy: f.Actor}).Insert(); err != nil {
			return err
		}
		if err := systemdict.DictType().Delete(ctx, []int64{typeID}); err == nil {
			t.Fatal("active items must prevent type deletion")
		}
		if err := systemdict.DictData().Delete(ctx, []int64{dataID}); err != nil {
			return err
		}
		if err := systemdict.DictType().Delete(ctx, []int64{typeID}); err != nil {
			return err
		}
		if err := systemdict.DictType().Edit(ctx, &model.DictTypeEditInput{Name: "replacement", Type: key, Status: 1}); err != nil {
			return err
		}
		replacement, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: consts.DefaultTenantId, Type: key}).Fields("id").One()
		if err != nil {
			return err
		}
		if err := DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:dict-data", Ids: []int64{dataID}}); err == nil {
			t.Fatal("item attached to a replacement type with the same natural key")
		}
		if err := systemdict.DictType().Delete(ctx, []int64{replacement["id"].Int64()}); err != nil {
			return err
		}
		if err := DeletedData().Purge(ctx, &model.DeletedDataMutationInput{Resource: "system:dict-type", Ids: []int64{replacement["id"].Int64()}}); err != nil {
			return fmt.Errorf("unreferenced replacement retained another parent's child: %w", err)
		}
		if err := DeletedData().Purge(ctx, &model.DeletedDataMutationInput{Resource: "system:dict-type", Ids: []int64{typeID}}); err == nil {
			t.Fatal("purge lost a recoverable item's natural-key dependency")
		}
		if err := DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:dict-type", Ids: []int64{typeID}}); err != nil {
			return err
		}
		return DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:dict-data", Ids: []int64{dataID}})
	})
}

// 平台在回收站恢复套餐时，套餐里的菜单要按当前平台菜单重新核对：菜单都还在、都能分给租户的照常恢复；菜单已删除的
// 报 recycle.plan_menus_deleted；菜单是平台专属（权限码 platform: 开头）的报 menu.platform_permission_denied，和保存
// 套餐时同一个判断。被拒的套餐留在回收站。防的是借恢复旧套餐把已删除或平台专属的菜单重新下发给租户。
func TestDeletedPackageRestoreRechecksItsMenusPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		assignable, protected, removed := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		for id, code := range map[int64]string{assignable: "restore-plan:list", protected: "platform:restore-plan:list", removed: "restore-plan:removed"} {
			if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{Id: id, TenantId: consts.DefaultTenantId, Name: fmt.Sprintf("RestorePlan%d", id), Title: "恢复套餐菜单",
				Type: 3, AuthCode: fmt.Sprintf("%s:%d", code, id), Status: 1, Level: 1, TreePath: "0/"}).Insert(); err != nil {
				return err
			}
		}
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: consts.DefaultTenantId, Id: removed}).Delete(); err != nil {
			return err
		}
		packages := map[int64]string{}
		for _, menu := range []int64{assignable, protected, removed} {
			id := fmt.Sprintf("pkg_%d", snowflake.GenID())
			packages[menu] = id
			if _, err := dao.TenantPackage.Ctx(ctx).TX(tx).Data(do.TenantPackage{Id: id, Name: id, Code: id, Status: 1, MenuIds: gjson.New([]int64{menu, menu}), CreatedBy: f.Actor, DeletedAt: gtime.Now()}).Insert(); err != nil {
				return err
			}
		}
		restore := func(menu int64) error {
			return DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "tenant:package", Keys: []string{packages[menu]}})
		}
		if err := restore(assignable); err != nil {
			return fmt.Errorf("a package whose menus are all assignable was not restored: %w", err)
		}
		if err := bizfixture.ExpectClientError(restore(protected), "menu.platform_permission_denied"); err != nil {
			return fmt.Errorf("a package with a platform-only menu: %w", err)
		}
		if err := bizfixture.ExpectClientError(restore(removed), "recycle.plan_menus_deleted"); err != nil {
			return fmt.Errorf("a package with a deleted menu: %w", err)
		}
		for menu, wantDeleted := range map[int64]bool{assignable: false, protected: true, removed: true} {
			deletedAt, err := dao.TenantPackage.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantPackage{Id: packages[menu]}).Value("deleted_at")
			if err != nil {
				return err
			}
			if deletedAt.IsEmpty() == wantDeleted {
				return fmt.Errorf("package %s deleted=%v after the restore attempt, want %v", packages[menu], !deletedAt.IsEmpty(), wantDeleted)
			}
		}
		return nil
	})
}
