package storageconfig

import (
	"context"

	"vogo/api/admin/system/storageconfig/v1"
)

// TestConnection 测试存储连通性
func (c *ControllerV1) TestConnection(ctx context.Context, req *v1.TestConnectionReq) (res *v1.TestConnectionRes, err error) {
	return &v1.TestConnectionRes{}, c.storageConfigSvc.Test(ctx, req.Id)
}
