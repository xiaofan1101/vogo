package validation

import (
	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
)

// 平台租户 default 承载平台控制面：没有套餐、没有到期时间、始终启用（数据库约束 chk_tenant_platform 兜底）。
// 续费、改状态、绑定套餐、下单付款、创建备份和恢复备份都不能作用于它。平台租户的数据用数据库级备份保护。

// MaxGraceDays 是租户到期后的最长宽限天数。默认 7 天，一年足够覆盖线下续约；有上限才能让
// 到期任务里的 expire_at + grace_days 不越界。
const MaxGraceDays = 365

// IsPlatformTenant 判断是否为平台租户。
func IsPlatformTenant(tenantId string) bool {
	return tenantId == consts.DefaultTenantId
}

// RejectPlatformTenant 在租户是平台租户时返回错误；key 是整句提示的编码（tenant.platform_tenant_cannot_*），
// 说明被拒绝的操作。
func RejectPlatformTenant(tenantId, key string) error {
	if IsPlatformTenant(tenantId) {
		return inputerror.Invalid(key)
	}
	return nil
}

// ValidateGraceDays 校验宽限天数在 0 到 MaxGraceDays 之间。
func ValidateGraceDays(days int) error {
	if days < 0 || days > MaxGraceDays {
		return inputerror.Invalid("tenant.grace_days_out_of_range")
	}
	return nil
}
