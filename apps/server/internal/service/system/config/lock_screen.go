package config

import (
	"context"
	"strconv"
	"vogo/internal/library/i18n"
)

// 锁屏设置：租户管理员在系统配置页统一设定，平台的设置是租户的默认值。
const (
	LockScreenGroup                = "lockScreen"
	LockScreenAutoLockMinutesKey   = "lockScreen.autoLockMinutes"
	LockScreenBackgroundModeKey    = "lockScreen.backgroundMode"
	LockScreenBackgroundColorKey   = "lockScreen.backgroundColor"
	LockScreenPlayModeKey          = "lockScreen.playMode"
	LockScreenImageIDKey           = "lockScreen.imageId"
	LockScreenIntervalSecondsKey   = "lockScreen.intervalSeconds"
	LockScreenAllowUserOverrideKey = "lockScreen.allowUserOverride"
)

// 锁屏背景类型与图库播放方式的取值。
const (
	LockScreenModeTheme      = "theme"
	LockScreenModeColor      = "color"
	LockScreenModeGallery    = "gallery"
	LockScreenPlayFixed      = "fixed"
	LockScreenPlaySequential = "sequential"
	LockScreenPlayRandom     = "random"
)

// LockScreenSettings 是一套锁屏背景设置；ImageID 为 0 表示未指定固定图片。
type LockScreenSettings struct {
	Mode            string
	Color           string
	PlayMode        string
	ImageID         int64
	IntervalSeconds int
}

// LockScreenTenantSettings 是租户生效的锁屏设置：背景、是否允许用户自行设置背景，以及无操作自动锁屏的分钟数（0 表示不自动锁屏）。
type LockScreenTenantSettings struct {
	LockScreenSettings
	AllowUserOverride bool
	AutoLockMinutes   int
}

// LockScreenSettingsForTenant 读取租户生效的锁屏设置：租户没有设置的项沿用平台的值，都没有或不合法时用默认值。
func (s *sConfig) LockScreenSettingsForTenant(ctx context.Context, tenantId string) (LockScreenTenantSettings, error) {
	values, _, err := s.effectiveValuesForTenant(ctx, tenantId, LockScreenGroup, true)
	if err != nil {
		return LockScreenTenantSettings{}, err
	}
	imageID, _ := strconv.ParseInt(values[LockScreenImageIDKey], 10, 64)
	interval, _ := strconv.Atoi(values[LockScreenIntervalSecondsKey])
	autoLock, _ := strconv.Atoi(values[LockScreenAutoLockMinutesKey])
	return LockScreenTenantSettings{
		LockScreenSettings: LockScreenSettings{
			Mode:            values[LockScreenBackgroundModeKey],
			Color:           values[LockScreenBackgroundColorKey],
			PlayMode:        values[LockScreenPlayModeKey],
			ImageID:         imageID,
			IntervalSeconds: interval,
		},
		AllowUserOverride: values[LockScreenAllowUserOverrideKey] == "true",
		AutoLockMinutes:   autoLock,
	}, nil
}

// AutoLockMinutesAllowed 判断用户能否把自动锁屏设为 minutes 分钟：取值必须是配置项的选项之一；
// 租户设了自动锁屏时，用户只能选不超过它的时间，不能关闭；租户不自动锁屏时，用户可以任选。
func AutoLockMinutesAllowed(tenantMinutes, minutes int) bool {
	if definitionByKey[LockScreenAutoLockMinutesKey].Validate(strconv.Itoa(minutes)) != nil {
		return false
	}
	return tenantMinutes == 0 || (minutes > 0 && minutes <= tenantMinutes)
}

// AutoLockDuration 把自动锁屏分钟数写成待翻译的时长，与配置选项的写法一致：
// 2 小时及以上的整小时写成小时（如 480 分钟写成 8 小时），更短的写成分钟。用作提示参数，按请求语言翻译。
func AutoLockDuration(minutes int) i18n.Message {
	const minutesPerHour = 60
	if minutes >= 2*minutesPerHour && minutes%minutesPerHour == 0 {
		return i18n.M("config.duration_hours", i18n.Params{"value": minutes / minutesPerHour})
	}
	return i18n.M("config.duration_minutes", i18n.Params{"value": minutes})
}

// ValidateLockScreenSettings 用系统配置页的同一套规则校验用户自己的锁屏背景设置。
func ValidateLockScreenSettings(settings LockScreenSettings) error {
	imageID := ""
	if settings.ImageID != 0 {
		imageID = strconv.FormatInt(settings.ImageID, 10)
	}
	for _, item := range []struct{ key, value string }{
		{LockScreenBackgroundModeKey, settings.Mode},
		{LockScreenBackgroundColorKey, settings.Color},
		{LockScreenPlayModeKey, settings.PlayMode},
		{LockScreenImageIDKey, imageID},
		{LockScreenIntervalSecondsKey, strconv.Itoa(settings.IntervalSeconds)},
	} {
		if err := definitionByKey[item.key].Validate(item.value); err != nil {
			return err
		}
	}
	return nil
}
