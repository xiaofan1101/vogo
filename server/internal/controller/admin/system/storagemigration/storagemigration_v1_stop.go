package storagemigration

import (
	"context"

	"vogo/api/admin/system/storagemigration/v1"
)

// Stop 停止存储迁移
func (c *ControllerV1) Stop(ctx context.Context, req *v1.StopReq) (res *v1.StopRes, err error) {
	return &v1.StopRes{}, c.storageConfigSvc.StopMigration(ctx, req.Id)
}
