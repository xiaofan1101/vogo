package tenant

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 改套餐的「允许自定义品牌」或给租户换套餐后，租户的品牌立即按新设置生效，不等缓存过期。
func TestPackageChangesRefreshTenantBrandPostgres(t *testing.T) {
	const tenantLogo = "https://tenant.example.com/logo.png"
	tenantID := pgtest.NewTenant(t)
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup tenant config: %v", err)
		}
	})
	packageID := pgtest.AllowCustomBrand(t, tenantID)
	tenantCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})
	if err := systemconfig.New().UpdateSettings(tenantCtx, model.ConfigUpdateInput{Values: map[string]string{systemconfig.BrandLogoKey: tenantLogo}}); err != nil {
		t.Fatal(err)
	}
	if got := profileLogo(t, tenantID); got != tenantLogo {
		t.Fatalf("logo = %q, want the tenant logo", got)
	}

	platformCtx := withOperationLog(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()}))
	if err := NewTenantPackageService().Update(platformCtx, &model.TenantPackageUpdateInput{Id: packageID, TenantPackageCreateInput: model.TenantPackageCreateInput{Name: "custom brand regression", Code: packageID, AllowCustomBrand: false, Status: 1}}); err != nil {
		t.Fatal(err)
	}
	platformLogo := profileLogo(t, consts.DefaultTenantId)
	if got := profileLogo(t, tenantID); got != platformLogo {
		t.Fatalf("after the package stops allowing custom branding the platform logo %q must be used, got %q", platformLogo, got)
	}

	otherPackage := pgtest.AllowCustomBrand(t, tenantID)
	if _, err := g.DB().Exec(context.Background(), "UPDATE public.tenant SET package_id=$1 WHERE id=$2", packageID, tenantID); err != nil {
		t.Fatal(err)
	}
	systemconfig.New().InvalidatePublicProfile(context.Background(), tenantID)
	if got := profileLogo(t, tenantID); got != platformLogo {
		t.Fatalf("setup: logo = %q", got)
	}
	if _, err := Default().Update(platformCtx, &model.TenantUpdateInput{Id: tenantID, TenantCreateInput: model.TenantCreateInput{Name: "empty result regression", PackageId: otherPackage, Status: 1, GraceDays: 7}}); err != nil {
		t.Fatal(err)
	}
	if got := profileLogo(t, tenantID); got != tenantLogo {
		t.Fatalf("after switching to a package that allows custom branding the tenant logo must be used, got %q", got)
	}
}

func profileLogo(t *testing.T, tenantID string) string {
	t.Helper()
	profile, err := systemconfig.New().PublicProfileForTenant(context.Background(), tenantID)
	if err != nil {
		t.Fatal(err)
	}
	return profile.Brand.Logo
}
