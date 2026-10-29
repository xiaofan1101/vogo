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
