package runtime

import (
	"context"
	"testing"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/model"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

// 登录页和官网读到的维护状态是生效值：平台全局维护时租户显示平台的提示，平台自己不受影响。
func TestPublicConfigShowsGlobalMaintenancePostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	platformCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: utility.GenID()})
	t.Cleanup(func() {
		if err := systemconfig.Config().SaveSettings(platformCtx, model.ConfigSaveInput{Values: map[string]string{
			systemconfig.PlatformMaintenanceEnabledKey: "false", systemconfig.PlatformMaintenanceMessageKey: "系统维护中，请稍后再试",
		}}); err != nil {
			t.Errorf("turn global maintenance off: %v", err)
		}
	})
	if err := systemconfig.Config().SaveSettings(platformCtx, model.ConfigSaveInput{Values: map[string]string{
		systemconfig.PlatformMaintenanceEnabledKey: "true", systemconfig.PlatformMaintenanceMessageKey: "平台升级中",
	}}); err != nil {
		t.Fatal(err)
	}

	tenant, err := Service().PublicConfig(context.Background(), &model.TenantPublicConfigInput{TenantId: tenantID})
	if err != nil {
		t.Fatal(err)
	}
	if !tenant.MaintenanceEnabled || tenant.MaintenanceMessage != "平台升级中" {
		t.Fatalf("a tenant must show the global maintenance, got enabled=%v message=%q", tenant.MaintenanceEnabled, tenant.MaintenanceMessage)
	}
	platform, err := Service().PublicConfig(context.Background(), &model.TenantPublicConfigInput{TenantId: consts.DefaultTenantId})
	if err != nil {
		t.Fatal(err)
	}
	if platform.MaintenanceEnabled {
		t.Fatal("global maintenance must not stop the platform tenant")
	}
}
