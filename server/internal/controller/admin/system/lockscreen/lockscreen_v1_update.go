package lockscreen

import (
	"context"

	"vogo/api/admin/system/lockscreen/v1"
	"vogo/internal/model"
)

// Update 保存个人锁屏设置
func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error) {
	input := model.LockScreenPreferencesInput{AutoLockMinutes: req.AutoLockMinutes}
	if req.Settings != nil {
		input.Background = &model.LockScreenSettings{
			Mode: req.Settings.Mode, Color: req.Settings.Color, PlayMode: req.Settings.PlayMode,
			ImageId: req.Settings.ImageId, IntervalSeconds: req.Settings.IntervalSeconds,
		}
	}
	err = c.lockScreenSvc.UpdatePreferences(ctx, input)
	return &v1.UpdateRes{}, err
}
