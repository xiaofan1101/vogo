package config

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func tenantConfigContext(t *testing.T) (context.Context, string) {
	t.Helper()
	tenantID := pgtest.NewTenant(t)
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup tenant config: %v", err)
		}
	})
	return bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()}), tenantID
}

func TestTenantReadsPlatformConfigPostgres(t *testing.T) {
	ctx, tenantID := tenantConfigContext(t)

	value, err := Config().RuntimeStringStrict(ctx, "system.timezone", "tenant-fallback")
	if err != nil || value != "Asia/Shanghai" {
		t.Fatalf("tenant must read the platform timezone, got %q err=%v", value, err)
	}

	err = tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		value, ok, err := Config().RuntimeValueForTenantTx(ctx, tx, tenantID, "system.timezone")
		if err != nil {
			return err
		}
		if !ok || value != "Asia/Shanghai" {
			t.Fatalf("tenant transaction must read the platform timezone, got %q ok=%v", value, ok)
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

// 没有保存过的配置项读取定义里的默认值，与系统配置页显示的值一致；调用方的兜底值只用于没有定义的配置项。
func TestUnsavedConfigReadsDefinitionDefaultPostgres(t *testing.T) {
	ctx, tenantID := tenantConfigContext(t)

	value, err := Config().RuntimeStringForTenantStrict(ctx, tenantID, "tenant.defaultHomePath", "caller-fallback")
	if err != nil || value != "/analytics" {
		t.Fatalf("an unsaved setting must read its definition default, got %q err=%v", value, err)
	}
	value, err = Config().RuntimeStringForTenantStrict(ctx, tenantID, "no.such.key", "caller-fallback")
	if err != nil || value != "caller-fallback" {
		t.Fatalf("an undefined key must keep the caller fallback, got %q err=%v", value, err)
	}
}

func TestTenantCannotWritePlatformConfigPostgres(t *testing.T) {
	ctx, tenantID := tenantConfigContext(t)

	err := Config().SaveSettings(ctx, model.ConfigSaveInput{Values: map[string]string{"system.timezone": "UTC"}})
	if err == nil || !strings.Contains(err.Error(), "平台级配置") {
		t.Fatalf("tenant must not change the platform timezone, got %v", err)
	}
	count, err := g.DB().GetCount(context.Background(), "SELECT COUNT(*) FROM shared.sys_config WHERE tenant_id=$1 AND key='system.timezone'", tenantID)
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
