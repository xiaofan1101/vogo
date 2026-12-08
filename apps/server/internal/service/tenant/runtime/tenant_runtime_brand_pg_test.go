package runtime

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/base/bizctx"
	"vogo/internal/consts"
	"vogo/internal/model"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/testutil/pgtest"
	"vogo/utility/snowflake"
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
	tenantCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})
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
	pgtest.RequireDB(t)
	def, _ := systemconfig.DefinitionFor(systemconfig.BrandSystemNameKey)
	platformCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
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

// 登录页和官网读到的是生效的品牌：套餐允许时用租户自己的设置，没设置的项继承平台；套餐不允许时整套用平台品牌。
func TestPublicConfigReturnsEffectiveBrandPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup tenant config: %v", err)
		}
	})
	platform, err := Service().PublicConfig(context.Background(), &model.TenantPublicConfigInput{TenantId: consts.DefaultTenantId})
	if err != nil {
		t.Fatal(err)
	}

	pgtest.AllowCustomBrand(t, tenantID)
	tenantCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})
	if err := systemconfig.Config().SaveSettings(tenantCtx, model.ConfigSaveInput{Values: map[string]string{
		systemconfig.BrandLogoKey: "https://nova.example.com/logo.png", systemconfig.BrandPrimaryColorKey: "#10b981",
		systemconfig.BrandDefaultAppearanceKey: "dark", systemconfig.BrandLoginSloganKey: "Nova 让学习更简单",
		systemconfig.BrandLoginImageKey: "/static/nova-login.png", systemconfig.BrandFaviconKey: "/favicon-nova.ico",
	}}); err != nil {
		t.Fatal(err)
	}
	got, err := Service().PublicConfig(context.Background(), &model.TenantPublicConfigInput{TenantId: tenantID})
	if err != nil {
		t.Fatal(err)
	}
	if got.Logo != "https://nova.example.com/logo.png" || got.PrimaryColor != "#10b981" || got.DefaultAppearance != "dark" ||
		got.LoginSlogan != "Nova 让学习更简单" || got.LoginImage != "/static/nova-login.png" || got.Favicon != "/favicon-nova.ico" {
		t.Fatalf("the tenant brand must be returned, got %+v", got)
	}
	if got.LogoDark != platform.LogoDark || got.SystemName != platform.SystemName {
		t.Fatalf("unset brand settings must inherit the platform, got logoDark=%q systemName=%q", got.LogoDark, got.SystemName)
	}

	// 套餐不再允许自定义品牌：保存过的值不生效，整套用平台品牌。
	if _, err := g.DB().Exec(context.Background(), "UPDATE public.tenant SET package_id=NULL WHERE id=$1", tenantID); err != nil {
		t.Fatal(err)
	}
	// 租户管理里改套餐时会清除这个租户的缓存；这里直接改库，手动清除。
	systemconfig.Config().InvalidatePublicProfile(context.Background(), tenantID)
	if got, err = Service().PublicConfig(context.Background(), &model.TenantPublicConfigInput{TenantId: tenantID}); err != nil {
		t.Fatal(err)
	}
	if got.Logo != platform.Logo || got.PrimaryColor != platform.PrimaryColor || got.LoginSlogan != platform.LoginSlogan {
		t.Fatalf("without the package the platform brand must be used, got %+v", got)
	}
}

// 页脚信息不受白标开关限制：租户没设置时继承平台，版权所有方为空时使用系统名称。
func TestPublicConfigReturnsFooterPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup tenant config: %v", err)
		}
	})
	got, err := Service().PublicConfig(context.Background(), &model.TenantPublicConfigInput{TenantId: tenantID})
	if err != nil {
		t.Fatal(err)
	}
	if got.CopyrightOwner != got.SystemName || got.CopyrightOwner == "" {
		t.Fatalf("an empty copyright owner must fall back to the system name %q, got %q", got.SystemName, got.CopyrightOwner)
	}

	tenantCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})
	if err := systemconfig.Config().SaveSettings(tenantCtx, model.ConfigSaveInput{Values: map[string]string{
		systemconfig.FooterCopyrightOwnerKey: "Nova 教育科技有限公司", systemconfig.FooterICPKey: "京ICP备1号",
		systemconfig.FooterServicePhoneKey: "400-000-0000", systemconfig.FooterServiceEmailKey: "help@nova.example.com",
	}}); err != nil {
		t.Fatalf("a tenant without the custom brand package must still maintain its footer: %v", err)
	}
	if got, err = Service().PublicConfig(context.Background(), &model.TenantPublicConfigInput{TenantId: tenantID}); err != nil {
		t.Fatal(err)
	}
	if got.CopyrightOwner != "Nova 教育科技有限公司" || got.ICP != "京ICP备1号" || got.ServicePhone != "400-000-0000" || got.ServiceEmail != "help@nova.example.com" {
		t.Fatalf("the tenant footer must be returned, got %+v", got)
	}
}

// 备案号跟着域名走：没有绑定自有域名的租户在平台域名下访问，未填写时显示平台的备案号；
// 绑定了自有域名的租户不显示平台的备案号，需要填写自己域名的备案号。
func TestPublicConfigICPFollowsTheDomainPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	platformCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
	t.Cleanup(func() {
		if err := systemconfig.Config().SaveSettings(platformCtx, model.ConfigSaveInput{Values: map[string]string{systemconfig.FooterICPKey: ""}}); err != nil {
			t.Errorf("restore the platform ICP: %v", err)
		}
	})
	if err := systemconfig.Config().SaveSettings(platformCtx, model.ConfigSaveInput{Values: map[string]string{systemconfig.FooterICPKey: "平台ICP备1号"}}); err != nil {
		t.Fatal(err)
	}
	tenantID := pgtest.NewTenant(t)
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup tenant config: %v", err)
		}
	})
	if got := publicICP(t, tenantID); got != "平台ICP备1号" {
		t.Fatalf("a tenant under the platform domain must show the platform ICP, got %q", got)
	}

	domain := tenantID + ".example.com"
	if _, err := g.DB().Exec(context.Background(), "UPDATE public.tenant SET domain=$1 WHERE id=$2", domain, tenantID); err != nil {
		t.Fatal(err)
	}
	systemconfig.Config().InvalidatePublicProfile(context.Background(), tenantID)
	if got := publicICP(t, tenantID); got != "" {
		t.Fatalf("a tenant with its own domain must not show the platform ICP, got %q", got)
	}
	tenantCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})
	if err := systemconfig.Config().SaveSettings(tenantCtx, model.ConfigSaveInput{Values: map[string]string{systemconfig.FooterICPKey: "租户ICP备2号"}}); err != nil {
		t.Fatal(err)
	}
	if got := publicICP(t, tenantID); got != "租户ICP备2号" {
		t.Fatalf("a tenant with its own domain must show its own ICP, got %q", got)
	}
}

// 品牌与页脚按租户缓存：绕过保存接口直接改库不会立即生效，通过系统参数保存后立即生效。
func TestPublicConfigCachesBrandUntilSettingsChangePostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup tenant config: %v", err)
		}
	})
	tenantCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})
	if err := systemconfig.Config().SaveSettings(tenantCtx, model.ConfigSaveInput{Values: map[string]string{systemconfig.FooterServicePhoneKey: "400-000-0001"}}); err != nil {
		t.Fatal(err)
	}
	if got := publicServicePhone(t, tenantID); got != "400-000-0001" {
		t.Fatalf("service phone = %q", got)
	}
	if _, err := g.DB().Exec(context.Background(), "UPDATE shared.sys_config SET value='400-000-0002' WHERE tenant_id=$1 AND key=$2", tenantID, systemconfig.FooterServicePhoneKey); err != nil {
		t.Fatal(err)
	}
	if got := publicServicePhone(t, tenantID); got != "400-000-0001" {
		t.Fatalf("the public profile must be served from the cache, got %q", got)
	}
	if err := systemconfig.Config().SaveSettings(tenantCtx, model.ConfigSaveInput{Values: map[string]string{systemconfig.FooterServicePhoneKey: "400-000-0003"}}); err != nil {
		t.Fatal(err)
	}
	if got := publicServicePhone(t, tenantID); got != "400-000-0003" {
		t.Fatalf("saving settings must refresh the cache, got %q", got)
	}
}

func publicICP(t *testing.T, tenantID string) string {
	t.Helper()
	config, err := Service().PublicConfig(context.Background(), &model.TenantPublicConfigInput{TenantId: tenantID})
	if err != nil {
		t.Fatal(err)
	}
	return config.ICP
}

func publicServicePhone(t *testing.T, tenantID string) string {
	t.Helper()
	config, err := Service().PublicConfig(context.Background(), &model.TenantPublicConfigInput{TenantId: tenantID})
	if err != nil {
		t.Fatal(err)
	}
	return config.ServicePhone
}
