package contract

import (
	"context"

	"vogo/api/admin/commerce/contract/v1"
)

func (c *ControllerV1) BatchReview(ctx context.Context, req *v1.BatchReviewReq) (*v1.BatchReviewRes, error) {
	if err := c.commerceSvc.ContractBatchReview(ctx, req.Ids); err != nil {
		return nil, err
	}
	return &v1.BatchReviewRes{}, nil
}
