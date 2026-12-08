package system

import (
	"context"

	v1 "vogo/api/admin/system"
	"vogo/internal/model"
	systemgallery "vogo/internal/service/system/gallery"
)

var LockScreen = cLockScreen{}

type cLockScreen struct{}

func mapLockScreenSettings(settings model.LockScreenSettings) v1.LockScreenSettings {
	return v1.LockScreenSettings{
		Mode: settings.Mode, Color: settings.Color, PlayMode: settings.PlayMode,
		ImageId: settings.ImageId, IntervalSeconds: settings.IntervalSeconds,
	}
}

func mapLockScreenImages(images []model.LockScreenImage) []v1.LockScreenImage {
	items := make([]v1.LockScreenImage, 0, len(images))
	for _, image := range images {
		items = append(items, v1.LockScreenImage{Id: image.Id, Name: image.Name, Source: image.Source, Url: image.Url, ExpiresAt: image.ExpiresAt})
	}
	return items
}

// Background 获取锁屏背景
func (c *cLockScreen) Background(ctx context.Context, req *v1.LockScreenBackgroundReq) (res *v1.LockScreenBackgroundRes, err error) {
	output, err := systemgallery.LockScreen().Background(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.LockScreenBackgroundRes{
		LockScreenSettings: mapLockScreenSettings(output.LockScreenSettings),
		Source:             output.Source,
		Images:             mapLockScreenImages(output.Images),
	}, nil
}

// Images 获取可选的锁屏图片
func (c *cLockScreen) Images(ctx context.Context, req *v1.LockScreenImagesReq) (res *v1.LockScreenImagesRes, err error) {
	images, err := systemgallery.LockScreen().Images(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.LockScreenImagesRes{Items: mapLockScreenImages(images)}, nil
}

// Preferences 获取个人锁屏设置
func (c *cLockScreen) Preferences(ctx context.Context, req *v1.LockScreenPreferencesReq) (res *v1.LockScreenPreferencesRes, err error) {
	output, err := systemgallery.LockScreen().Preferences(ctx)
	if err != nil {
		return nil, err
	}
	res = &v1.LockScreenPreferencesRes{
		AllowUserOverride: output.AllowUserOverride,
		Tenant:            mapLockScreenSettings(output.Tenant),
		AutoLock: v1.LockScreenAutoLock{
			Minutes: output.AutoLock.Minutes, TenantMinutes: output.AutoLock.TenantMinutes, UserMinutes: output.AutoLock.UserMinutes,
		},
	}
	if output.User != nil {
		user := mapLockScreenSettings(*output.User)
		res.User = &user
	}
	return res, nil
}

// SavePreferences 保存个人锁屏设置
func (c *cLockScreen) SavePreferences(ctx context.Context, req *v1.LockScreenPreferencesSaveReq) (res *v1.LockScreenPreferencesSaveRes, err error) {
	input := model.LockScreenPreferencesInput{AutoLockMinutes: req.AutoLockMinutes}
	if req.Settings != nil {
		input.Background = &model.LockScreenSettings{
			Mode: req.Settings.Mode, Color: req.Settings.Color, PlayMode: req.Settings.PlayMode,
			ImageId: req.Settings.ImageId, IntervalSeconds: req.Settings.IntervalSeconds,
		}
	}
	err = systemgallery.LockScreen().SavePreferences(ctx, input)
	return &v1.LockScreenPreferencesSaveRes{}, err
}
