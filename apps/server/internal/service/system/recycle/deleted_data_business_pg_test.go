package recycle

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	contentservice "vogo/internal/service/content"
	notificationservice "vogo/internal/service/notification"
	systemservice "vogo/internal/service/system"
	recyclecatalog "vogo/internal/service/system/recycle/catalog"
	"vogo/internal/tenancy"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

func TestDeletedGlobalConfigRestoresInFixedSharedSchemaPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id := utility.GenID()
		if _, err := dao.AppConfig.Ctx(ctx).TX(tx).Data(do.AppConfig{Id: id, ConfigKey: fmt.Sprintf("deleted-config-%d", id), ConfigValue: "fixture", ValueType: "string", CreatedBy: f.Actor, DeletedAt: gtime.Now()}).Insert(); err != nil {
			return err
		}
		input := &model.DeletedDataMutationInput{Resource: "system:app-config", Ids: []int64{id}}
		if err := DeletedData().Restore(ctx, input); err != nil {
			return err
		}
		count, err := dao.AppConfig.Ctx(ctx).TX(tx).Where("id", id).Count()
		if err != nil {
			return err
		}
		if count != 1 {
			return fmt.Errorf("global configuration was not restored")
		}
		return nil
	})
}

func TestDeletedPlatformEnvironmentUsesExplicitTargetTenantPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenantID := fmt.Sprintf("dd_target_%d", utility.GenID())
		id := utility.GenID()
		if _, err := dbmodel.PublicTX(ctx, tx, dao.Tenant).Data(do.Tenant{Id: tenantID, Name: "deleted target test", Status: 1}).Insert(); err != nil {
			return err
		}
		if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
			_, err := dao.AgentRuntimeEnvironment.Ctx(ctx).TX(tx).Data(do.AgentRuntimeEnvironment{Id: id, TenantId: tenantID, Code: "restore-target", Name: "Restore target", Status: "enabled", DeletedAt: gtime.Now(), DeleteBatchId: utility.GenID()}).Insert()
			return err
		}); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, consts.DefaultTenantId, "shared"); err != nil {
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
		id := fmt.Sprintf("pkg_%d", utility.GenID())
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
		tenantID := fmt.Sprintf("dd_pkg_%d", utility.GenID())
		if _, err := dbmodel.PublicTX(ctx, tx, dao.Tenant).Data(do.Tenant{Id: tenantID, Name: "package reference", PackageId: id, Status: 2}).Insert(); err != nil {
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
		id, receipt, oldReceipt := utility.GenID(), utility.GenID(), utility.GenID()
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
		typeID, dataID := utility.GenID(), utility.GenID()
		key := fmt.Sprintf("deleted_dict_%d", typeID)
		if err := systemservice.DictType().Edit(ctx, &model.DictTypeEditInput{Name: key, Type: key, Status: 1}); err != nil {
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
		if err := systemservice.DictType().Delete(ctx, []int64{typeID}); err == nil {
			t.Fatal("active items must prevent type deletion")
		}
		if err := systemservice.DictData().Delete(ctx, []int64{dataID}); err != nil {
			return err
		}
		if err := systemservice.DictType().Delete(ctx, []int64{typeID}); err != nil {
			return err
		}
		if err := systemservice.DictType().Edit(ctx, &model.DictTypeEditInput{Name: "replacement", Type: key, Status: 1}); err != nil {
			return err
		}
		replacement, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: consts.DefaultTenantId, Type: key}).Fields("id").One()
		if err != nil {
			return err
		}
		if err := DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:dict-data", Ids: []int64{dataID}}); err == nil {
			t.Fatal("item attached to a replacement type with the same natural key")
		}
		if err := systemservice.DictType().Delete(ctx, []int64{replacement["id"].Int64()}); err != nil {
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

func TestDeletedCmsPageCannotPurgeBeforeDeletedBlocksPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		pageID, blockID := utility.GenID(), utility.GenID()
		slug := fmt.Sprintf("deleted-page-%d", pageID)
		if _, err := dao.CmsPage.Ctx(ctx).TX(tx).Data(do.CmsPage{Id: pageID, TenantId: consts.DefaultTenantId, Slug: slug, Title: slug, CreatedBy: f.Actor}).Insert(); err != nil {
			return err
		}
		if _, err := dao.CmsBlock.Ctx(ctx).TX(tx).Data(do.CmsBlock{Id: blockID, TenantId: consts.DefaultTenantId, PageSlug: slug, Code: "intro", Title: "Intro", CreatedBy: f.Actor}).Insert(); err != nil {
			return err
		}
		if err := contentservice.Cms().BlockDelete(ctx, []int64{blockID}); err != nil {
			return err
		}
		if err := contentservice.Cms().PageDelete(ctx, []int64{pageID}); err != nil {
			return err
		}
		if err := DeletedData().Purge(ctx, &model.DeletedDataMutationInput{Resource: "cms:page", Ids: []int64{pageID}}); err == nil {
			t.Fatal("deleted block lost its page")
		}
		if err := DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "cms:block", Ids: []int64{blockID}}); err == nil {
			t.Fatal("restored block with missing page")
		}
		if err := DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "cms:page", Ids: []int64{pageID}}); err != nil {
			return err
		}
		if err := contentservice.Cms().PageEdit(ctx, &model.CmsPageEditInput{Id: pageID, Slug: slug + "-renamed", Title: "Renamed", Status: 1}); err != nil {
			return err
		}
		if err := DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "cms:block", Ids: []int64{blockID}}); err != nil {
			return err
		}
		block, err := dao.CmsBlock.Ctx(ctx).TX(tx).Where(do.CmsBlock{TenantId: consts.DefaultTenantId, Id: blockID}).Fields("page_slug,delete_parent_id").One()
		if err != nil {
			return err
		}
		if block["page_slug"].String() != slug+"-renamed" || !block["delete_parent_id"].IsNil() {
			t.Fatal("restored block did not follow the original renamed page")
		}
		return nil
	})
}
