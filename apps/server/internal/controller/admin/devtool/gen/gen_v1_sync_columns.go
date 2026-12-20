package gen

import (
	"context"

	"vogo/api/admin/devtool/gen/v1"
	"vogo/internal/model"
)

// SyncColumns 同步表字段
func (c *ControllerV1) SyncColumns(ctx context.Context, req *v1.SyncColumnsReq) (res *v1.SyncColumnsRes, err error) {
	err = c.genSvc.SyncColumns(ctx, model.GenSyncColumnsInput{Id: req.Id, Reset: req.Reset})
	return &v1.SyncColumnsRes{}, err
}
