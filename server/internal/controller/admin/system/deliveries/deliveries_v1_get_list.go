package deliveries

import (
	"context"

	"github.com/gogf/gf/v2/util/gconv"

	"vogo/api/admin/system/deliveries/v1"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "delivery", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	ctx = pgmodel.WithListPosition(ctx, pgmodel.ListPosition{KnownTotal: req.KnownTotal, AnchorId: req.AnchorId, AnchorIndex: req.AnchorIndex})
	var input model.NotificationDeliveryInput
	if err := gconv.Scan(req, &input); err != nil {
		return nil, err
	}
	items, total, totalCapped, err := c.notificationCenterSvc.Deliveries(ctx, input)
	if err != nil {
		return nil, err
	}
	return &v1.GetListRes{Items: mapNotificationDeliveries(items), Total: total, TotalCapped: totalCapped}, nil
}
