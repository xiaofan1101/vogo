package storageconfig

import (
	"context"

	"vogo/api/admin/system/storageconfig/v1"
)

// Migrate 开始存储迁移
func (c *ControllerV1) Migrate(ctx context.Context, req *v1.MigrateReq) (res *v1.MigrateRes, err error) {
	id, err := c.storageConfigSvc.StartMigration(ctx, req.SourceId, req.TargetId)
	if err != nil {
		return nil, err
	}
	return &v1.MigrateRes{Id: id}, nil
}
