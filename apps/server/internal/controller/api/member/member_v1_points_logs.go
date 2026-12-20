package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/utility/viewtime"
)

func (c *ControllerV1) PointsLogs(ctx context.Context, req *v1.PointsLogsReq) (*v1.PointsLogsRes, error) {
	ctx, auth, err := c.memberAuthInput(ctx)
	if err != nil {
		return nil, err
	}
	output, err := c.memberSvc.PortalPointsLogs(ctx, auth, req.Page, req.PageSize)
	if err != nil {
		return nil, err
	}
	items := make([]v1.PointsLogItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.PointsLogItem{Id: item.Id, ChangeType: item.ChangeType, Points: item.Points,
			Balance: item.Balance, Reason: item.Reason, CreatedAt: viewtime.Format(item.CreatedAt)})
	}
	return &v1.PointsLogsRes{Items: items, Total: output.Total}, nil
}
