package apps

import (
	"context"

	"vogo/api/admin/system/apps/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Review(ctx context.Context, req *v1.ReviewReq) (*v1.ReviewRes, error) {
	err := c.openAPIManagementSvc.ReviewApp(ctx, model.OpenAPIAppReviewInput{Id: req.Id, Approve: req.Approve, ReviewRemark: req.ReviewRemark, OpenAPIAppGrant: mapGrant(req.GrantInput)})
	return &v1.ReviewRes{}, err
}
