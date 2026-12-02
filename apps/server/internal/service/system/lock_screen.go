package system

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/tenancy"
)

type sLockScreen struct{}

var lockScreenService = &sLockScreen{}

// LockScreen 锁屏背景：租户管理员在系统配置里统一设定；允许用户自行设置时，用户自己的设置优先。
func LockScreen() *sLockScreen {
	return lockScreenService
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

// userSettings 读取当前用户保存的锁屏设置；没有保存过时返回 nil。
func (s *sLockScreen) userSettings(ctx context.Context) (*model.LockScreenSettings, error) {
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
		if dbmodel.IsNoRows(err) {
			return nil, gerror.NewCode(gcode.New(consts.CodeUserNotFound, "", nil), "用户不存在")
		}
		return nil, err
	}
	if row.Preferences == nil || row.Preferences.IsNil() {
		return nil, nil
	}
	var settings model.LockScreenSettings
	if err := row.Preferences.Scan(&settings); err != nil {
		return nil, err
	}
	// 保存后规则收紧或数据被改坏时，不使用这份设置。
	if systemconfig.ValidateLockScreenSettings(lockScreenSettingsToConfig(settings)) != nil {
		return nil, nil
	}
	return &settings, nil
}

// Background 返回当前用户锁屏时使用的背景。图库模式下附带可播放图片的临时地址：
// 固定图片已停用或删除时改为按顺序播放，图库里没有可用图片时改为跟随主题色。
func (s *sLockScreen) Background(ctx context.Context) (*model.LockScreenBackgroundOutput, error) {
	tenantSettings, err := systemconfig.Config().LockScreenSettingsForTenant(ctx, bizctx.TenantIDOrDefault(ctx))
	if err != nil {
		return nil, err
	}
	out := &model.LockScreenBackgroundOutput{
		LockScreenSettings: lockScreenSettingsFromConfig(tenantSettings.LockScreenSettings),
		Source:             "tenant",
		Images:             []model.LockScreenImage{},
	}
	if tenantSettings.AllowUserOverride {
		user, err := s.userSettings(ctx)
		if err != nil {
			return nil, err
		}
		if user != nil {
			out.LockScreenSettings, out.Source = *user, "user"
		}
	}
	if out.Mode != systemconfig.LockScreenModeGallery {
		return out, nil
	}
	images, err := Gallery().enabledImages(ctx)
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
func (s *sLockScreen) Images(ctx context.Context) ([]model.LockScreenImage, error) {
	return Gallery().enabledImages(ctx)
}

// Preferences 返回租户的锁屏设置、是否允许用户自行设置，以及用户自己保存的设置。
func (s *sLockScreen) Preferences(ctx context.Context) (*model.LockScreenPreferencesOutput, error) {
	tenantSettings, err := systemconfig.Config().LockScreenSettingsForTenant(ctx, bizctx.TenantIDOrDefault(ctx))
	if err != nil {
		return nil, err
	}
	out := &model.LockScreenPreferencesOutput{
		AllowUserOverride: tenantSettings.AllowUserOverride,
		Tenant:            lockScreenSettingsFromConfig(tenantSettings.LockScreenSettings),
	}
	if !tenantSettings.AllowUserOverride {
		return out, nil
	}
	if out.User, err = s.userSettings(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

// SavePreferences 保存用户自己的锁屏设置；settings 为 nil 时恢复沿用租户设置。
// 租户未允许用户自行设置时拒绝保存；固定图片必须是当前可用的图库图片。
func (s *sLockScreen) SavePreferences(ctx context.Context, settings *model.LockScreenSettings) error {
	tenantSettings, err := systemconfig.Config().LockScreenSettingsForTenant(ctx, bizctx.TenantIDOrDefault(ctx))
	if err != nil {
		return err
	}
	if !tenantSettings.AllowUserOverride {
		return inputerror.Invalid("管理员没有开启个人锁屏设置，锁屏背景统一由系统配置决定")
	}
	columns := dao.AdminUser.Columns()
	// 显式写入 NULL 才能恢复沿用租户设置，do 结构体会忽略空值。
	data := g.Map{columns.LockScreenPreferences: nil, columns.UpdatedBy: bizctx.UserID(ctx)}
	if settings != nil {
		if err := systemconfig.ValidateLockScreenSettings(lockScreenSettingsToConfig(*settings)); err != nil {
			return err
		}
		if settings.ImageId != 0 {
			images, err := Gallery().enabledImages(ctx)
			if err != nil {
				return err
			}
			if _, ok := findImage(images, settings.ImageId); !ok {
				return inputerror.Invalid("所选图片不存在或已停用，请重新选择")
			}
		}
		data[columns.LockScreenPreferences] = gjson.New(settings).MustToJsonString()
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.AdminUser.Ctx(ctx).TX(tx).
			Where(do.AdminUser{Id: bizctx.UserID(ctx), TenantId: tenant}).
			Data(data).
			Update()
		return err
	})
}
