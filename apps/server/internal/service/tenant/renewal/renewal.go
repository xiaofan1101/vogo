package renewal

import (
	"fmt"
	"strings"
	"time"

	"vogo/internal/library/inputerror"
)

func ParseTenantTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, nil
	}
	formats := []string{
		time.RFC3339,
		"2006-01-02 15:04:05-07",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	for _, format := range formats {
		if parsed, err := time.Parse(format, value); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("无效的时间格式: %s", value)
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
