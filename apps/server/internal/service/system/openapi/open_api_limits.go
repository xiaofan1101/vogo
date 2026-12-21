package openapi

import (
	"context"
	"strconv"
	"time"

	"vogo/internal/library/ratelimit"
	"vogo/internal/model"
)

const (
	appMinuteScope = "open-api-app-minute"
	appDailyScope  = "open-api-app-daily"
	// appDailyWindow 是每日配额计数的保存时间：计数键里带 UTC 日期，换日后用新键，旧键 48 小时后过期。
	appDailyWindow = 48 * time.Hour
)

// appLimiter 是按应用计数的限流器，测试可替换。
var appLimiter = ratelimit.Default()

// enforceAppLimits 按应用的每分钟额度和每日配额（UTC 自然日）计数，被拒的请求不计数。
// 配置订阅是长轮询，受外层流式类额度和并发上限约束，不计入每分钟额度，但计入每日配额。
func enforceAppLimits(ctx context.Context, identity model.OpenAPIAccess) error {
	subject := identity.TenantId + ":" + strconv.FormatInt(identity.AppId, 10)
	if identity.Code != OpenAPIConfigSubscribe && identity.RateLimitPerMinute > 0 {
		if !appLimiter.AllowKey(ctx, appMinuteScope, subject, identity.RateLimitPerMinute, time.Minute).Allowed {
			return limited(ReasonRateLimited)
		}
	}
	if identity.DailyQuota > 0 {
		day := subject + ":" + time.Now().UTC().Format(time.DateOnly)
		if !appLimiter.AllowKey(ctx, appDailyScope, day, int(identity.DailyQuota), appDailyWindow).Allowed {
			return limited(ReasonQuotaExceeded)
		}
	}
	return nil
}
