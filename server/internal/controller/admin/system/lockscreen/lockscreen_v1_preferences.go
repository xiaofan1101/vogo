package lockscreen

import (
	"context"

	"vogo/api/admin/system/lockscreen/v1"
)

// Preferences 获取个人锁屏设置
func (c *ControllerV1) Preferences(ctx context.Context, req *v1.PreferencesReq) (res *v1.PreferencesRes, err error) {
	output, err := c.lockScreenSvc.Preferences(ctx)
	if err != nil {
		return nil, err
	}
	res = &v1.PreferencesRes{
		AllowUserOverride: output.AllowUserOverride,
		Tenant:            mapLockScreenSettings(output.Tenant),
		AutoLock: v1.AutoLock{
			Minutes: output.AutoLock.Minutes, TenantMinutes: output.AutoLock.TenantMinutes, UserMinutes: output.AutoLock.UserMinutes,
		},
	}
	if output.User != nil {
		user := mapLockScreenSettings(*output.User)
		res.User = &user
	}
	return res, nil
}
