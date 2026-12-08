package tenant

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/base/bizctx"
	"vogo/internal/consts"
	"vogo/internal/model"
	"vogo/internal/security/ratelimit"
	tenantruntime "vogo/internal/service/tenant/runtime"
	"vogo/internal/testutil/bizfixture"
)

// 平台在租户配额里设置后台限流倍率：保存时校验配额项和取值范围；保存后本进程的缓存立即失效，后台限流马上按新倍率计；
// 删除覆盖值后恢复默认倍率；租户详情的配额列表带出这一项。
func TestRateLimitScaleQuotaIsValidatedAndAppliedImmediatelyPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.User})
		tenantID := consts.DefaultTenantId
		edit := func(key string, value *int64) error {
			return Tenant().QuotaEdit(ctx, &model.TenantQuotaEditInput{TenantId: tenantID, Quotas: []model.TenantQuotaParam{{Key: key, Value: value}}})
		}
		scale := func() int { return tenantruntime.Service().RateLimitScale(ctx, tenantID) }
		if got := scale(); got != ratelimit.DefaultTenantScale {
			return fmt.Errorf("a tenant without an override must use the default scale, got %d", got)
		}
		for _, invalid := range []int64{ratelimit.MinTenantScale - 1, ratelimit.MaxTenantScale + 1, -5} {
			if err := edit(tenantruntime.RateLimitScaleQuotaKey, &invalid); err == nil {
				return fmt.Errorf("a scale of %d must be rejected", invalid)
			}
		}
		negative := int64(-1)
		if err := edit("max_users", &negative); err == nil {
			return errors.New("a negative user quota must be rejected")
		}
		unknown := int64(5)
		if err := edit("rate_limit_bonus", &unknown); err == nil {
			return errors.New("an unknown quota key must be rejected")
		}
		if got := scale(); got != ratelimit.DefaultTenantScale {
			return fmt.Errorf("rejected writes must not change the scale, got %d", got)
		}
		large := int64(50)
		if err := edit(tenantruntime.RateLimitScaleQuotaKey, &large); err != nil {
			return fmt.Errorf("save a valid scale: %w", err)
		}
		if got := scale(); got != int(large) {
			return fmt.Errorf("a saved scale must take effect in this process immediately, got %d", got)
		}
		quotas, err := tenantruntime.Service().GetQuotas(ctx, tenantID, "")
		if err != nil {
			return err
		}
		found := false
		for _, quota := range quotas {
			if quota.Key == tenantruntime.RateLimitScaleQuotaKey {
				found = quota.PackageValue == ratelimit.DefaultTenantScale && quota.OverrideVal != nil && *quota.OverrideVal == large && quota.Limit == large
			}
		}
		if !found {
			return fmt.Errorf("the tenant quotas must list the rate limit scale with its default and override, got %+v", quotas)
		}
		if err := edit(tenantruntime.RateLimitScaleQuotaKey, nil); err != nil {
			return fmt.Errorf("clear the scale override: %w", err)
		}
		if got := scale(); got != ratelimit.DefaultTenantScale {
			return fmt.Errorf("clearing the override must restore the default scale, got %d", got)
		}
		return nil
	})
}
