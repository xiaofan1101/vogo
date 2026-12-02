package config

import (
	"context"
	"strconv"
)

// 锁屏背景设置：租户管理员在系统配置页统一设定，平台的设置是租户的默认值。
const (
	LockScreenGroup                = "lockScreen"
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

// LockScreenTenantSettings 是租户生效的锁屏背景设置及是否允许用户自行设置。
type LockScreenTenantSettings struct {
	LockScreenSettings
	AllowUserOverride bool
}

// LockScreenSettingsForTenant 读取租户生效的锁屏背景设置：租户没有设置的项沿用平台的值，都没有或不合法时用默认值。
func (s *sConfig) LockScreenSettingsForTenant(ctx context.Context, tenantId string) (LockScreenTenantSettings, error) {
	values, _, err := s.effectiveValuesForTenant(ctx, tenantId, LockScreenGroup, true)
	if err != nil {
		return LockScreenTenantSettings{}, err
	}
	imageID, _ := strconv.ParseInt(values[LockScreenImageIDKey], 10, 64)
	interval, _ := strconv.Atoi(values[LockScreenIntervalSecondsKey])
	return LockScreenTenantSettings{
		LockScreenSettings: LockScreenSettings{
			Mode:            values[LockScreenBackgroundModeKey],
			Color:           values[LockScreenBackgroundColorKey],
			PlayMode:        values[LockScreenPlayModeKey],
			ImageID:         imageID,
			IntervalSeconds: interval,
		},
		AllowUserOverride: values[LockScreenAllowUserOverrideKey] == "true",
	}, nil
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
