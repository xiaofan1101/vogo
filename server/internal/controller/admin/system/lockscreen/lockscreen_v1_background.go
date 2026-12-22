package lockscreen

import (
	"context"

	"vogo/api/admin/system/lockscreen/v1"
)

// Background 获取锁屏背景
func (c *ControllerV1) Background(ctx context.Context, req *v1.BackgroundReq) (res *v1.BackgroundRes, err error) {
	output, err := c.lockScreenSvc.Background(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.BackgroundRes{
		Settings: mapLockScreenSettings(output.LockScreenSettings),
		Source:   output.Source,
		Images:   mapLockScreenImages(output.Images),
	}, nil
}
