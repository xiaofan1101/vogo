package gallery

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemconfig "vogo/internal/service/system/config"
)

type LockScreenService struct {
	configSvc  *systemconfig.Service
	gallerySvc *GalleryService
}

func NewLockScreenService() *LockScreenService {
	return &LockScreenService{
		configSvc:  systemconfig.New(),
		gallerySvc: NewGalleryService(),
	}
}

func lockScreenSettingsFromConfig(settings systemconfig.LockScreenSettings) model.LockScreenSettings {
	return model.LockScreenSettings{
		Mode: settings.Mode, Color: settings.Color, PlayMode: settings.PlayMode,
		ImageId: settings.ImageID, IntervalSeconds: settings.IntervalSeconds,
	}
}

func lockScreenSettingsToConfig(settings model.LockScreenSettings) systemconfig.LockScreenSettings {
	return systemconfig.LockScreenSettings{
		Mode: settings.Mode, Color: settings.Color, PlayMode: settings.PlayMode,
		ImageID: settings.ImageId, IntervalSeconds: settings.IntervalSeconds,
	}
}

// lockScreenStored 是保存在 admin_user.lock_screen_preferences 里的个人锁屏设置；字段为 nil 表示该项沿用租户设置。
type lockScreenStored struct {
	Background      *model.LockScreenSettings `json:"background,omitempty"`
	AutoLockMinutes *int                      `json:"autoLockMinutes,omitempty"`
}

// storedPreferences 读取当前用户保存的锁屏设置；保存后规则收紧或数据被改坏时，不合法的锁屏背景按没有保存处理。
func (s *LockScreenService) storedPreferences(ctx context.Context) (lockScreenStored, error) {
	var row struct {
		Preferences *gjson.Json `json:"lock_screen_preferences"`
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	// 显式进入租户事务：有请求事务时加入它，没有时（如服务直接调用）也有租户上下文。
	if err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		return dao.AdminUser.Ctx(ctx).TX(tx).
			Fields("lock_screen_preferences").
			Where(do.AdminUser{Id: bizctx.UserID(ctx), TenantId: tenant}).
			Scan(&row)
	}); err != nil {
		if pgmodel.IsNoRows(err) {
			return lockScreenStored{}, inputerror.New(consts.CodeUserNotFound, "user.not_found")
		}
		return lockScreenStored{}, err
	}
	var stored lockScreenStored
	if row.Preferences == nil || row.Preferences.IsNil() {
		return stored, nil
	}
	if err := row.Preferences.Scan(&stored); err != nil {
		return lockScreenStored{}, err
	}
	if stored.Background != nil && systemconfig.ValidateLockScreenSettings(lockScreenSettingsToConfig(*stored.Background)) != nil {
		stored.Background = nil
	}
	return stored, nil
}

// autoLockFor 算出用户实际生效的自动锁屏时间：个人的时间超出租户允许的范围时（如管理员后来缩短了时间）沿用租户的时间。
func autoLockFor(tenantMinutes int, userMinutes *int) model.LockScreenAutoLock {
	out := model.LockScreenAutoLock{Minutes: tenantMinutes, TenantMinutes: tenantMinutes}
	if userMinutes != nil && systemconfig.AutoLockMinutesAllowed(tenantMinutes, *userMinutes) {
		out.Minutes, out.UserMinutes = *userMinutes, userMinutes
	}
	return out
}

// Background 返回当前用户锁屏时使用的背景。图库模式下附带可播放图片的临时地址：
// 固定图片已停用或删除时改为按顺序播放，图库里没有可用图片时改为跟随主题色。
func (s *LockScreenService) Background(ctx context.Context) (*model.LockScreenBackgroundOutput, error) {
	tenantSettings, err := s.configSvc.LockScreenSettingsForTenant(ctx, bizctx.TenantIDOrDefault(ctx))
	if err != nil {
		return nil, err
	}
	out := &model.LockScreenBackgroundOutput{
		LockScreenSettings: lockScreenSettingsFromConfig(tenantSettings.LockScreenSettings),
		Source:             "tenant",
		Images:             []model.LockScreenImage{},
	}
	if tenantSettings.AllowUserOverride {
		stored, err := s.storedPreferences(ctx)
		if err != nil {
			return nil, err
		}
		if stored.Background != nil {
			out.LockScreenSettings, out.Source = *stored.Background, "user"
		}
	}
	if out.Mode != systemconfig.LockScreenModeGallery {
		return out, nil
	}
	images, err := s.gallerySvc.enabledImages(ctx)
	if err != nil {
		return nil, err
	}
	if out.PlayMode == systemconfig.LockScreenPlayFixed {
		if image, ok := findImage(images, out.ImageId); ok {
			images = []model.LockScreenImage{image}
		} else {
			out.PlayMode = systemconfig.LockScreenPlaySequential
		}
	}
	if len(images) == 0 {
		out.Mode = systemconfig.LockScreenModeTheme
	}
	out.Images = images
	return out, nil
}

// Images 返回当前用户可选作锁屏背景的图片（本租户与平台内置的启用图片）。
func (s *LockScreenService) Images(ctx context.Context) ([]model.LockScreenImage, error) {
	return s.gallerySvc.enabledImages(ctx)
}

// Preferences 返回租户的锁屏设置、是否允许用户自行设置背景、用户自己保存的背景，以及自动锁屏时间。
func (s *LockScreenService) Preferences(ctx context.Context) (*model.LockScreenPreferencesOutput, error) {
	tenantSettings, err := s.configSvc.LockScreenSettingsForTenant(ctx, bizctx.TenantIDOrDefault(ctx))
	if err != nil {
		return nil, err
	}
	stored, err := s.storedPreferences(ctx)
	if err != nil {
		return nil, err
	}
	out := &model.LockScreenPreferencesOutput{
		AllowUserOverride: tenantSettings.AllowUserOverride,
		Tenant:            lockScreenSettingsFromConfig(tenantSettings.LockScreenSettings),
		AutoLock:          autoLockFor(tenantSettings.AutoLockMinutes, stored.AutoLockMinutes),
	}
	if tenantSettings.AllowUserOverride {
		out.User = stored.Background
	}
	return out, nil
}

// UpdatePreferences 保存用户自己的锁屏设置，字段为 nil 的项恢复沿用租户设置。
// 锁屏背景：租户未允许用户自行设置时不能提交，已保存的背景原样保留；固定图片必须是当前可用的图库图片。
// 自动锁屏：租户设了时间时只能选不超过它的时间。
func (s *LockScreenService) UpdatePreferences(ctx context.Context, input model.LockScreenPreferencesInput) error {
	tenantSettings, err := s.configSvc.LockScreenSettingsForTenant(ctx, bizctx.TenantIDOrDefault(ctx))
	if err != nil {
		return err
	}
	if err := s.validateBackground(ctx, tenantSettings.AllowUserOverride, input.Background); err != nil {
		return err
	}
	if minutes := input.AutoLockMinutes; minutes != nil && !systemconfig.AutoLockMinutesAllowed(tenantSettings.AutoLockMinutes, *minutes) {
		if tenantSettings.AutoLockMinutes > 0 {
			return inputerror.Invalid("lock_screen.auto_lock_exceeds_limit", i18n.Params{"duration": systemconfig.AutoLockDuration(tenantSettings.AutoLockMinutes)})
		}
		return inputerror.Invalid("lock_screen.auto_lock_invalid")
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		stored := lockScreenStored{Background: input.Background, AutoLockMinutes: input.AutoLockMinutes}
		if !tenantSettings.AllowUserOverride {
			current, err := s.storedPreferences(ctx)
			if err != nil {
				return err
			}
			stored.Background = current.Background
		}
		columns := dao.AdminUser.Columns()
		// 显式写入 NULL 才能恢复沿用租户设置，do 结构体会忽略空值。
		data := g.Map{columns.LockScreenPreferences: nil, columns.UpdatedBy: bizctx.UserID(ctx)}
		if stored.Background != nil || stored.AutoLockMinutes != nil {
			data[columns.LockScreenPreferences] = gjson.New(stored).MustToJsonString()
		}
		_, err := dao.AdminUser.Ctx(ctx).TX(tx).
			Where(do.AdminUser{Id: bizctx.UserID(ctx), TenantId: tenant}).
			Data(data).
			Update()
		return err
	})
}

// validateBackground 校验用户提交的锁屏背景；background 为 nil 表示沿用租户设置，总是允许。
func (s *LockScreenService) validateBackground(ctx context.Context, allowed bool, background *model.LockScreenSettings) error {
	if background == nil {
		return nil
	}
	if !allowed {
		return inputerror.Invalid("lock_screen.background_override_disabled")
	}
	if err := systemconfig.ValidateLockScreenSettings(lockScreenSettingsToConfig(*background)); err != nil {
		return err
	}
	if background.ImageId == 0 {
		return nil
	}
	images, err := s.gallerySvc.enabledImages(ctx)
	if err != nil {
		return err
	}
	if _, ok := findImage(images, background.ImageId); !ok {
		return inputerror.Invalid("lock_screen.image_unavailable")
	}
	return nil
}
