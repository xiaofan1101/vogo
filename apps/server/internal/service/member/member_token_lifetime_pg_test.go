package member

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/base/bizctx"
	"vogo/internal/model"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/testutil/pgtest"
	"vogo/utility/snowflake"
)

// 会员登录有效期来自系统参数，租户可以在平台上限内设置更短的时间。
func TestMemberAccessTokenLifetimeFollowsSystemConfigPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup tenant config: %v", err)
		}
	})
	ctx := context.Background()
	if got := memberAccessTokenMaxAgeSeconds(ctx, tenantID); got != 7200 {
		t.Fatalf("the default member login lifetime must be 120 minutes, got %d seconds", got)
	}
	tenantCtx := bizctx.WithValues(ctx, bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})
	if err := systemconfig.Config().SaveSettings(tenantCtx, model.ConfigSaveInput{Values: map[string]string{systemconfig.MemberAccessTokenExpireMinutesKey: "30"}}); err != nil {
		t.Fatal(err)
	}
	if got := memberAccessTokenMaxAgeSeconds(ctx, tenantID); got != 1800 {
		t.Fatalf("the tenant member login lifetime must take effect, got %d seconds", got)
	}
}
