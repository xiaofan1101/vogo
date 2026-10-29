package runtime

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/model"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

// 系统名称只有一个来源：租户没设置时用平台的名称，设置后用自己的，不影响平台。
func TestPublicConfigSystemNameInheritsPlatformPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup tenant config: %v", err)
		}
	})
	platformName := publicSystemName(t, consts.DefaultTenantId)
	if platformName == "" {
		t.Fatal("the platform must have a system name")
	}
	if got := publicSystemName(t, tenantID); got != platformName {
		t.Fatalf("a tenant without its own name must use the platform name %q, got %q", platformName, got)
	}

	pgtest.AllowCustomBrand(t, tenantID)
	tenantCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: utility.GenID()})
	if err := systemconfig.Config().SaveSettings(tenantCtx, model.ConfigSaveInput{Values: map[string]string{"brand.systemName": "Nova 教育"}}); err != nil {
		t.Fatalf("tenant must be able to set its own system name: %v", err)
	}
	if got := publicSystemName(t, tenantID); got != "Nova 教育" {
		t.Fatalf("a tenant with its own name must use it, got %q", got)
	}
	if got := publicSystemName(t, consts.DefaultTenantId); got != platformName {
		t.Fatalf("a tenant name must not change the platform name, got %q", got)
	}
}

func publicSystemName(t *testing.T, tenantID string) string {
	t.Helper()
	config, err := Service().PublicConfig(context.Background(), &model.TenantPublicConfigInput{TenantId: tenantID})
	if err != nil {
		t.Fatalf("public config of %s: %v", tenantID, err)
	}
	return config.SystemName
}

// 平台把系统名称恢复默认后，登录页和官网显示定义的默认名称，不能变成空白。
func TestPublicConfigSystemNameFallsBackToDefaultPostgres(t *testing.T) {
	def, _ := systemconfig.DefinitionFor(systemconfig.BrandSystemNameKey)
	platformCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: utility.GenID()})
	t.Cleanup(func() {
		if err := systemconfig.Config().SaveSettings(platformCtx, model.ConfigSaveInput{Values: map[string]string{systemconfig.BrandSystemNameKey: def.Default}}); err != nil {
			t.Errorf("restore the platform system name: %v", err)
		}
	})
	if err := systemconfig.Config().SaveSettings(platformCtx, model.ConfigSaveInput{Reset: []string{systemconfig.BrandSystemNameKey}}); err != nil {
		t.Fatal(err)
	}
	tenantID := pgtest.NewTenant(t)
	for _, id := range []string{consts.DefaultTenantId, tenantID} {
		if got := publicSystemName(t, id); got != def.Default {
			t.Fatalf("without any saved name %s must show the default %q, got %q", id, def.Default, got)
		}
	}
}
