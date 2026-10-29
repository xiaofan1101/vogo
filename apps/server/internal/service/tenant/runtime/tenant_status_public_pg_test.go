package runtime

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/model"
	"vogo/internal/testutil/pgtest"
)

// 过期和宽限期的租户仍能只读登录，登录页必须能识别它们；停用的租户不能。
func TestPublicConfigResolvesExpiredAndGraceTenantsPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	for _, test := range []struct {
		status  int
		allowed bool
	}{
		{consts.TenantStatusExpired, true},
		{consts.TenantStatusGrace, true},
		{consts.TenantStatusDisabled, false},
	} {
		if _, err := g.DB().Exec(context.Background(), "UPDATE public.tenant SET status=$1 WHERE id=$2", test.status, tenantID); err != nil {
			t.Fatal(err)
		}
		_, err := Service().PublicConfig(context.Background(), &model.TenantPublicConfigInput{TenantId: tenantID})
		if (err == nil) != test.allowed {
			t.Fatalf("tenant status %d: allowed=%v, got %v", test.status, test.allowed, err)
		}
	}
}
