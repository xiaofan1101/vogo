package runtime

import (
	"context"
	"testing"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/model"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 登录页和官网读到的维护状态是生效值：平台全局维护时租户显示平台的提示，平台自己不受影响。
func TestPublicConfigShowsGlobalMaintenancePostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	platformCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
	t.Cleanup(func() {
		if err := systemconfig.Config().SaveSettings(platformCtx, model.ConfigSaveInput{Values: map[string]string{
			systemconfig.PlatformMaintenanceEnabledKey: "false", systemconfig.PlatformMaintenanceMessageKey: "",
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

	// 没有填写维护提示时按请求语言给默认提示。
	if err := systemconfig.Config().SaveSettings(platformCtx, model.ConfigSaveInput{Values: map[string]string{systemconfig.PlatformMaintenanceMessageKey: ""}}); err != nil {
		t.Fatal(err)
	}
	english := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.EnUS)})
	tenant, err = Service().PublicConfig(english, &model.TenantPublicConfigInput{TenantId: tenantID})
	if err != nil {
		t.Fatal(err)
	}
	if !tenant.MaintenanceEnabled || tenant.MaintenanceMessage != i18n.Text(i18n.EnUS, systemconfig.DefaultMaintenanceMessageKey, nil) {
		t.Fatalf("an unset maintenance message must fall back to the default in the request language, got %q", tenant.MaintenanceMessage)
	}
}
