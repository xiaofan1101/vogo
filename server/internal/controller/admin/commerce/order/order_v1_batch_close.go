package order

import (
	"context"

	"vogo/api/admin/commerce/order/v1"
)

func (c *ControllerV1) BatchClose(ctx context.Context, req *v1.BatchCloseReq) (*v1.BatchCloseRes, error) {
	items, err := c.commerceSvc.OrderBatchClose(ctx, req.Ids)
	if err != nil {
		return nil, err
	}
	res := &v1.BatchCloseRes{Items: make([]v1.BatchCloseItem, len(items))}
	for i, item := range items {
		res.Items[i] = v1.BatchCloseItem(item)
	}
	return res, nil
}
