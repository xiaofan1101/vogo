package config

import (
	"context"
	"math"
	"slices"
	"strconv"
	"strings"

	"vogo/internal/consts"
	"vogo/internal/library/i18n"
	"vogo/internal/model"
)

// TenantLimit 限定租户能把可继承配置改到什么程度，以平台的值为边界。
type TenantLimit string

const (
	// LimitAtMostPlatform 租户的值不能高于平台，例如令牌有效期、上传上限和保留天数。
	LimitAtMostPlatform TenantLimit = "max"
	// LimitAtLeastPlatform 租户的值不能低于平台；开关按关闭小于开启比较，平台开启后租户不能关闭。
	LimitAtLeastPlatform TenantLimit = "min"
	// LimitSubsetOfPlatform 租户只能从平台允许的文件后缀里选，空表示不限制。
	LimitSubsetOfPlatform TenantLimit = "subset"
)

// limitTenantValue 返回租户值在平台约束下的生效值：取两者中更严的一方。
// 绕过保存校验写入的无效值（例如从备份恢复）按平台的值生效，不当成不限制。
func (d Definition) limitTenantValue(tenantValue, platformValue string) string {
	if d.validateKind(tenantValue) != nil {
		return platformValue
	}
	switch d.TenantLimit {
	case LimitAtMostPlatform:
		if d.rank(tenantValue) > d.rank(platformValue) {
			return platformValue
		}
	case LimitAtLeastPlatform:
		if d.rank(tenantValue) < d.rank(platformValue) {
			return platformValue
		}
	case LimitSubsetOfPlatform:
		return limitExtensions(tenantValue, platformValue)
	}
	return tenantValue
}

// checkTenantLimit 租户保存的值不能比平台宽松，错误信息带上平台的要求。
func (d Definition) checkTenantLimit(tenantValue, platformValue string) error {
	switch d.TenantLimit {
	case LimitAtMostPlatform:
		if d.rank(tenantValue) <= d.rank(platformValue) {
			return nil
		}
		if d.rank(tenantValue) == math.MaxInt64 {
			return d.invalid("config.limit_unlimited_not_allowed", i18n.Params{"value": platformValue})
		}
		return d.invalid("config.limit_at_most_platform", i18n.Params{"value": platformValue})
	case LimitAtLeastPlatform:
		if d.rank(tenantValue) >= d.rank(platformValue) {
			return nil
		}
		if d.Kind == KindBool {
			return d.invalid("config.limit_platform_requires_on")
		}
		return d.invalid("config.limit_at_least_platform", i18n.Params{"value": platformValue})
	case LimitSubsetOfPlatform:
		allowed := normalizeExtensions(platformValue)
		if len(allowed) == 0 {
			return nil
		}
		chosen := normalizeExtensions(tenantValue)
		if len(chosen) > 0 && !slices.ContainsFunc(chosen, func(ext string) bool { return !slices.Contains(allowed, ext) }) {
			return nil
		}
		return d.invalid("config.limit_extensions_subset", i18n.Params{"value": strings.Join(allowed, ",")})
	}
	return nil
}

// constrains 判断平台的值是否真的限制了租户：平台不限制锁定次数、没有开启开关、不限制后缀时没有约束。
func (d Definition) constrains(platformValue string) bool {
	switch d.TenantLimit {
	case LimitAtMostPlatform:
		return d.rank(platformValue) != math.MaxInt64
	case LimitAtLeastPlatform:
		return d.Kind != KindBool || platformValue == "true"
	case LimitSubsetOfPlatform:
		return len(normalizeExtensions(platformValue)) > 0
	}
	return false
}

// withTenantLimit 给租户看的配置填上生效值、按平台值收窄的范围和平台要求；没有实际约束时原样返回。
func (d Definition) withTenantLimit(setting model.ConfigSetting, platformValue string) model.ConfigSetting {
	if !d.constrains(platformValue) {
		return setting
	}
	setting.Value = d.limitTenantValue(setting.Value, platformValue)
	setting.Limit, setting.PlatformValue = string(d.TenantLimit), platformValue
	if d.Kind != KindNumber {
		return setting
	}
	bound, _ := strconv.ParseInt(platformValue, 10, 64)
	if d.TenantLimit == LimitAtLeastPlatform {
		setting.Min = bound
		return setting
	}
	setting.Max = bound
	if d.ZeroUnlimited {
		setting.Min = max(setting.Min, 1)
	}
	return setting
}

// rank 把数字和开关换成可比较的大小：开关按关闭小于开启，0 表示不限制时视为最大。
func (d Definition) rank(value string) int64 {
	if d.Kind == KindBool {
		if value == "true" {
			return 1
		}
		return 0
	}
	number, _ := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if d.ZeroUnlimited && number == 0 {
		return math.MaxInt64
	}
	return number
}

// platformValue 是约束依据的平台值，平台没有设置时用定义的默认值。
func (d Definition) platformValue(platform map[string]string) string {
	if value, ok := platform[d.Key]; ok {
		return value
	}
	return d.Default
}

// limitExtensions 取租户和平台允许后缀的交集。空表示不限制，不能用来表示全部被平台排除，这时按平台允许的后缀生效。
func limitExtensions(tenantValue, platformValue string) string {
	allowed := normalizeExtensions(platformValue)
	if len(allowed) == 0 {
		return tenantValue
	}
	kept := slices.DeleteFunc(normalizeExtensions(tenantValue), func(ext string) bool { return !slices.Contains(allowed, ext) })
	if len(kept) == 0 {
		return strings.Join(allowed, ",")
	}
	return strings.Join(kept, ",")
}

// normalizeExtensions 按上传校验的规则整理后缀：去空格、转小写、补上点号并去重。
func normalizeExtensions(value string) []string {
	result := []string{}
	for _, part := range strings.Split(value, ",") {
		ext := normalizeExtension(part)
		if ext == "" {
			continue
		}
		if !slices.Contains(result, ext) {
			result = append(result, ext)
		}
	}
	return result
}

// limitedTenantValue 租户自己的值按平台约束生效，平台收紧后对已保存的租户值立即生效。
func (s *sConfig) limitedTenantValue(ctx context.Context, tenantId, key, value string) (string, bool, error) {
	def, ok := DefinitionFor(key)
	if !ok || def.TenantLimit == "" || tenantId == consts.DefaultTenantId {
		return value, true, nil
	}
	platform, found, err := s.platformRuntimeValue(ctx, key)
	if err != nil {
		return "", false, err
	}
	if !found {
		platform = def.Default
	}
	return def.limitTenantValue(value, platform), true, nil
}

// checkTenantLimits 租户保存的值不能比平台宽松，按配置键顺序报告第一处；平台自己的值不受约束。
func (s *sConfig) checkTenantLimits(ctx context.Context, tenant string, values map[string]string) error {
	if tenant == consts.DefaultTenantId {
		return nil
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		if def, _ := DefinitionFor(key); def.TenantLimit != "" {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	platform, err := s.platformValues(ctx, keys)
	if err != nil {
		return err
	}
	slices.Sort(keys)
	for _, key := range keys {
		def, _ := DefinitionFor(key)
		if err := def.checkTenantLimit(values[key], def.platformValue(platform)); err != nil {
			return err
		}
	}
	return nil
}
