package config

import (
	"context"
	"testing"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func platformBackupStorageContext(t *testing.T) context.Context {
	t.Helper()
	pgtest.RequireDB(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
	t.Cleanup(func() {
		if err := New().UpdateSettings(ctx, model.ConfigUpdateInput{Reset: []string{TenantBackupStorageKey}}); err != nil {
			t.Errorf("reset backup storage setting: %v", err)
		}
	})
	return ctx
}

// 没有选过时，备份和数据导出只存本地备份目录。
func TestBackupStorageDefaultsToTheLocalDirectoryPostgres(t *testing.T) {
	ctx := platformBackupStorageContext(t)

	id, err := New().TenantBackupStorageConfigId(ctx)

	if err != nil || id != 0 {
		t.Fatalf("TenantBackupStorageConfigId() = %d, %v; want 0 (local)", id, err)
	}
}

func TestTenantsCannotChooseTheBackupStoragePostgres(t *testing.T) {
	ctx, _ := tenantConfigContext(t)

	settings, err := New().settings(ctx, SystemPage)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := settingByKey(t, settings, TenantBackupStorageKey); ok {
		t.Fatal("租户不应看到备份存放位置")
	}
}
