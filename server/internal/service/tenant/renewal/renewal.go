package renewal

import (
	"strings"
	"time"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

// RenewMaxYears 平台一次续费最多续到起算时刻多少年后，防止把年份点错续出几十年。
const RenewMaxYears = 10

// renewLimitSlack 是续费上限多放的一天：页面按天选到期日、取界面时区当天最后一秒，
// 比「起算时刻加 10 年」最多晚将近一天（与时区无关）。
const renewLimitSlack = 24 * time.Hour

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

// RenewBase 续费的起算时刻：还没到期的从原到期时间起算；已过期或原来长期有效的从现在起算。
func RenewBase(currentExpireAt string, now time.Time) (time.Time, error) {
	current, err := ParseTenantTime(currentExpireAt)
	if err != nil {
		return time.Time{}, err
	}
	if !current.IsZero() && current.After(now) {
		return current, nil
	}
	return now, nil
}

// CalculateRenewExpireAt 按月数续费（租户付款的续费订单）：从起算时刻加上月数。
func CalculateRenewExpireAt(currentExpireAt string, months int, now time.Time) (time.Time, error) {
	if months <= 0 {
		return time.Time{}, inputerror.Invalid("tenant.renew_months_not_positive")
	}
	base, err := RenewBase(currentExpireAt, now)
	if err != nil {
		return time.Time{}, err
	}
	return base.AddDate(0, months, 0), nil
}

// ValidateRenewTarget 平台直接给续费后的到期时间：要晚于起算时刻（不能缩短），最多到起算时刻 10 年后的当天。
func ValidateRenewTarget(base, target time.Time) error {
	if target.IsZero() {
		return inputerror.Invalid("tenant.renew_expire_at_required")
	}
	if !target.After(base) {
		return inputerror.Invalid("tenant.renew_expire_at_not_after_current")
	}
	if target.After(base.AddDate(RenewMaxYears, 0, 0).Add(renewLimitSlack)) {
		return inputerror.Invalid("tenant.renew_expire_at_too_far", i18n.Params{"years": RenewMaxYears})
	}
	return nil
}
