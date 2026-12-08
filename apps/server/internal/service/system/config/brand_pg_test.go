package config

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/i18n"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/test/pgtest"
)

const tenantLogo = "https://tenant.example.com/logo.png"

// 能否自定义品牌由套餐决定：没开通时保存被拒、已有的值不生效、设置页锁定；开通后正常保存和生效。
func TestCustomBrandRequiresPackagePostgres(t *testing.T) {
	ctx, tenantID := tenantConfigContext(t)

	err := Config().SaveSettings(ctx, model.ConfigSaveInput{Values: map[string]string{"brand.logo": tenantLogo}})
	if err == nil || !strings.Contains(err.Error(), "套餐") {
		t.Fatalf("a tenant without the custom brand package must not save brand settings, got %v", err)
	}
	// 套餐降级前保存的值：不再生效，改用平台的品牌。
	err = tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		def, _ := DefinitionFor("brand.logo")
		return Config().UpsertForTenantTx(ctx, tx, UpsertRuntimeValueInput{TenantId: tenantID, Key: def.Key, Value: tenantLogo, Name: i18n.Text(i18n.Default, NameKey(def.Key), nil), Group: def.Group, Type: string(def.Kind)})
	})
	if err != nil {
		t.Fatal(err)
	}
	platformLogo := Config().RuntimeStringForTenant(context.Background(), "default", "brand.logo", "unset")
	if got := Config().RuntimeStringForTenant(ctx, tenantID, "brand.logo", "unset"); got != platformLogo {
		t.Fatalf("without the package the platform logo %q must be used, got %q", platformLogo, got)
	}
	settings, err := Config().Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if logo, _ := settingByKey(t, settings, "brand.logo"); !logo.Locked || logo.Value != platformLogo {
		t.Fatalf("brand settings must be locked to the platform value, got %+v", logo)
	}
	if home, _ := settingByKey(t, settings, "tenant.defaultHomePath"); home.Locked {
		t.Fatal("settings outside the brand group must not be locked")
	}

	pgtest.AllowCustomBrand(t, tenantID)
	if err := Config().SaveSettings(ctx, model.ConfigSaveInput{Values: map[string]string{"brand.logo": tenantLogo}}); err != nil {
		t.Fatalf("a tenant with the custom brand package must save brand settings: %v", err)
	}
	if got := Config().RuntimeStringForTenant(ctx, tenantID, "brand.logo", "unset"); got != tenantLogo {
		t.Fatalf("the tenant logo must take effect, got %q", got)
	}
	if settings, err = Config().Settings(ctx); err != nil {
		t.Fatal(err)
	}
	if logo, _ := settingByKey(t, settings, "brand.logo"); logo.Locked || logo.Value != tenantLogo {
		t.Fatalf("brand settings must be editable with the package, got %+v", logo)
	}
}
