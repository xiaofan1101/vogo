package config

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
	"vogo/internal/model"
	"vogo/internal/tenancy"
	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

func tenantConfigContext(t *testing.T) (context.Context, string) {
	t.Helper()
	tenantID := pgtest.NewTenant(t)
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup tenant config: %v", err)
		}
	})
	return bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: utility.GenID()}), tenantID
}

func TestTenantReadsPlatformStorageConfigPostgres(t *testing.T) {
	ctx, tenantID := tenantConfigContext(t)

	value, err := Config().RuntimeStringStrict(ctx, "upload.localPath", "tenant-fallback")
	if err != nil || value != "./resource/upload" {
		t.Fatalf("tenant must read the platform storage directory, got %q err=%v", value, err)
	}

	err = tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		value, ok, err := Config().RuntimeValueForTenantTx(ctx, tx, tenantID, "upload.localPath")
		if err != nil {
			return err
		}
		if !ok || value != "./resource/upload" {
			t.Fatalf("tenant transaction must read the platform storage directory, got %q ok=%v", value, ok)
		}
		scope, err := tx.GetValue("SELECT current_setting('app.tenant_id', true)")
		if err != nil {
			return err
		}
		if scope.String() != tenantID {
			t.Fatalf("reading platform config must not switch the tenant transaction to %q", scope.String())
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestTenantCannotWritePlatformConfigPostgres(t *testing.T) {
	ctx, tenantID := tenantConfigContext(t)

	err := Config().SaveSettings(ctx, model.ConfigSaveInput{Values: map[string]string{"upload.localPath": "/etc"}})
	if err == nil || !strings.Contains(err.Error(), "平台级配置") {
		t.Fatalf("tenant must not change the platform storage directory, got %v", err)
	}
	count, err := g.DB().GetCount(context.Background(), "SELECT COUNT(*) FROM shared.sys_config WHERE tenant_id=$1 AND key='upload.localPath'", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("rejected platform config must not be stored for the tenant")
	}
}

func TestTenantWritesOwnConfigPostgres(t *testing.T) {
	ctx, _ := tenantConfigContext(t)
	if err := Config().SaveSettings(ctx, model.ConfigSaveInput{Values: map[string]string{"upload.maxSizeMb": "20"}}); err != nil {
		t.Fatalf("tenant must keep maintaining its own config: %v", err)
	}
	value, err := Config().RuntimeStringStrict(ctx, "upload.maxSizeMb", "100")
	if err != nil || value != "20" {
		t.Fatalf("tenant config must be read back, got %q err=%v", value, err)
	}
}
