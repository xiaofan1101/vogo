package exporttask

import (
	"context"

	"vogo/api/admin/system/exporttask/v1"
)

func (c *ControllerV1) GetOne(ctx context.Context, req *v1.GetOneReq) (*v1.GetOneRes, error) {
	item, err := c.exportTaskSvc.Detail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.GetOneRes{Item: mapExportTaskItem(*item)}, nil
}
