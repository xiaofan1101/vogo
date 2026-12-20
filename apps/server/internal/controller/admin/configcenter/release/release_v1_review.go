package release

import (
	"context"

	"vogo/api/admin/configcenter/release/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Review(ctx context.Context, req *v1.ReviewReq) (*v1.ReviewRes, error) {
	err := c.configCenterSvc.Review(ctx, model.ConfigCenterReviewInput{ReleaseId: req.ReleaseId, Approve: req.Approve, Comment: req.Comment})
	return &v1.ReviewRes{}, err
}
