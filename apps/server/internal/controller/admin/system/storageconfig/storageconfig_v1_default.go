package storageconfig

import (
	"context"

	"vogo/api/admin/system/storageconfig/v1"
)

// Default 设为默认存储配置
func (c *ControllerV1) Default(ctx context.Context, req *v1.DefaultReq) (res *v1.DefaultRes, err error) {
	return &v1.DefaultRes{}, c.storageConfigSvc.SetDefault(ctx, req.Id)
}
