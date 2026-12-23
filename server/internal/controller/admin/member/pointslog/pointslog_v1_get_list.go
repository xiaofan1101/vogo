package pointslog

import (
	"context"

	"vogo/api/admin/member/pointslog/v1"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "memberPointsLog", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	ctx = pgmodel.WithListPosition(ctx, pgmodel.ListPosition{KnownTotal: req.KnownTotal, AnchorId: req.AnchorId, AnchorIndex: req.AnchorIndex})
	output, err := c.memberSvc.PointsLogList(ctx, mapMemberPointsLogListInput(req))
	if err != nil {
		return nil, err
	}
	return mapMemberPointsLogListOutput(output), nil
}
