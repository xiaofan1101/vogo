package storageconfig

import (
	"context"

	"vogo/api/admin/system/storageconfig/v1"
)

// Delete 删除存储配置
func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error) {
	return &v1.DeleteRes{}, c.storageConfigSvc.Delete(ctx, req.Id)
}
