package operlog

import (
	"context"

	"vogo/api/admin/monitor/operlog/v1"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
)

// GetList 获取操作日志列表
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "operLog", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	ctx = pgmodel.WithListPosition(ctx, pgmodel.ListPosition{KnownTotal: req.KnownTotal, AnchorId: req.AnchorId, AnchorIndex: req.AnchorIndex})
	output, err := c.operLogSvc.List(ctx, mapOperLogListInput(req))
	if err != nil {
		return nil, err
	}
	return mapOperLogListOutput(output), nil
}
