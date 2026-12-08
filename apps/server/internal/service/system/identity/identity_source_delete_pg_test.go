package identity

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

func TestIdentitySourceDeleteOnlyRemovesUnusedDisabledSourcesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		insertSource := func(status int) (int64, error) {
			id := snowflake.GenID()
			_, err := dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: id, TenantId: tenant, Name: "删除测试", Kind: "oidc", Status: status}).Insert()
			return id, err
		}

		unused, err := insertSource(2)
		if err != nil {
			return err
		}
		runId := snowflake.GenID()
		if _, err := dao.AdminIdentityMapping.Ctx(ctx).TX(tx).Data(do.AdminIdentityMapping{Id: snowflake.GenID(), TenantId: tenant, SourceId: unused, ExternalGroup: "ops", RoleId: f.Role}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Data(do.AdminIdentitySyncRun{Id: runId, TenantId: tenant, SourceId: unused, SourceVersion: 1, Mode: "preview", Status: "failed"}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminIdentitySyncItem.Ctx(ctx).TX(tx).Data(do.AdminIdentitySyncItem{Id: snowflake.GenID(), TenantId: tenant, RunId: runId, ObjectType: "user", ExternalId: "u1", Action: "skip"}).Insert(); err != nil {
			return err
		}
		if err := IdentitySource().Delete(ctx, unused); err != nil {
			return err
		}
		for table, column := range map[string]string{"admin_identity_source": "id", "admin_identity_mapping": "source_id", "admin_identity_sync_run": "source_id"} {
			count, err := tx.Model(table).Where("tenant_id", tenant).Where(column, unused).Count()
			if err != nil {
				return err
			}
			if count != 0 {
				t.Fatalf("%s rows of the deleted source remain: %d", table, count)
			}
		}
		if count, err := tx.Model("admin_identity_sync_item").Where("tenant_id", tenant).Where("run_id", runId).Count(); err != nil || count != 0 {
			t.Fatalf("sync items of the deleted source remain: %d, %v", count, err)
		}

		enabled, err := insertSource(1)
		if err != nil {
			return err
		}
		if err := IdentitySource().Delete(ctx, enabled); err == nil || !strings.Contains(err.Error(), "请先停用") {
			t.Fatalf("an enabled source must be disabled before deletion, got %v", err)
		}

		synced, err := insertSource(2)
		if err != nil {
			return err
		}
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: snowflake.GenID(), TenantId: tenant, IdentitySourceId: synced, Name: "同步部门", Status: 1}).Insert(); err != nil {
			return err
		}
		if err := IdentitySource().Delete(ctx, synced); err == nil || !strings.Contains(err.Error(), "不能删除") {
			t.Fatalf("a source that synced data must be kept, got %v", err)
		}
		if err := IdentitySource().Delete(ctx, snowflake.GenID()); err == nil || !strings.Contains(err.Error(), "身份源不存在") {
			t.Fatalf("a missing source must be reported, got %v", err)
		}
		return nil
	})
}
