package config

import (
	"context"
	"strings"
	"testing"

	"vogo/internal/base/bizctx"
	"vogo/internal/consts"
	"vogo/internal/model"
	"vogo/internal/testutil/pgtest"
	"vogo/utility/snowflake"
)

// 租户自己的维护只影响自己；平台开启全局维护后，平台租户以外的所有租户都进入维护，且只有平台能关闭。
func TestGlobalMaintenanceStopsEveryTenantButThePlatformPostgres(t *testing.T) {
	ctx, tenantID := tenantConfigContext(t)
	otherTenant := pgtest.NewTenant(t)
	platformCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
	t.Cleanup(func() {
		if err := Config().SaveSettings(platformCtx, model.ConfigSaveInput{Values: map[string]string{PlatformMaintenanceEnabledKey: "false"}, Reset: []string{PlatformMaintenanceMessageKey}}); err != nil {
			t.Errorf("turn global maintenance off: %v", err)
		}
	})

	if err := Config().SaveSettings(ctx, model.ConfigSaveInput{Values: map[string]string{TenantMaintenanceEnabledKey: "true", TenantMaintenanceMessageKey: "租户维护中"}}); err != nil {
		t.Fatal(err)
	}
	assertMaintenance(t, tenantID, Maintenance{Enabled: true, Message: "租户维护中"})
	assertMaintenance(t, otherTenant, Maintenance{})
	assertMaintenance(t, consts.DefaultTenantId, Maintenance{})

	if err := Config().SaveSettings(platformCtx, model.ConfigSaveInput{Values: map[string]string{PlatformMaintenanceEnabledKey: "true", PlatformMaintenanceMessageKey: "平台升级中"}}); err != nil {
		t.Fatal(err)
	}
	assertMaintenance(t, otherTenant, Maintenance{Enabled: true, Global: true, Message: "平台升级中"})
	assertMaintenance(t, tenantID, Maintenance{Enabled: true, Global: true, Message: "平台升级中"})
	assertMaintenance(t, consts.DefaultTenantId, Maintenance{})

	err := Config().SaveSettings(ctx, model.ConfigSaveInput{Values: map[string]string{PlatformMaintenanceEnabledKey: "false"}})
	if err == nil || !strings.Contains(err.Error(), "平台级配置") {
		t.Fatalf("a tenant must not turn global maintenance off, got %v", err)
	}
}

func assertMaintenance(t *testing.T, tenantID string, want Maintenance) {
	t.Helper()
	got, err := Config().MaintenanceStrict(context.Background(), tenantID)
	if err != nil {
		t.Fatalf("maintenance of %s: %v", tenantID, err)
	}
	if got != want {
		t.Fatalf("maintenance of %s = %+v, want %+v", tenantID, got, want)
	}
}
