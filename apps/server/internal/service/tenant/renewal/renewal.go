package renewal

import (
	"strings"
	"time"

	"vogo/internal/library/inputerror"
)

// ParseTenantTime 解析租户到期时间；空值表示长期有效。只接受带 Z 或时区偏移的 RFC 3339：
// 不带时区的时间无法确定是哪个时刻（浏览器、服务器、数据库的时区可能各不相同）。
func ParseTenantTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, inputerror.Invalid("tenant.expire_at_format_invalid")
	}
	return parsed, nil
}

func CalculateRenewExpireAt(currentExpireAt string, months int, now time.Time) (time.Time, error) {
	if months <= 0 {
		return time.Time{}, inputerror.Invalid("tenant.renew_months_not_positive")
	}
	base := now
	current, err := ParseTenantTime(currentExpireAt)
	if err != nil {
		return time.Time{}, err
	}
	if !current.IsZero() && current.After(now) {
		base = current
	}
	return base.AddDate(0, months, 0), nil
}
