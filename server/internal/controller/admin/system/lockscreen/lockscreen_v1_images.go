package lockscreen

import (
	"context"

	"vogo/api/admin/system/lockscreen/v1"
)

// Images 获取可选的锁屏图片
func (c *ControllerV1) Images(ctx context.Context, req *v1.ImagesReq) (res *v1.ImagesRes, err error) {
	images, err := c.lockScreenSvc.Images(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.ImagesRes{Items: mapLockScreenImages(images)}, nil
}
