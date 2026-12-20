package release

import (
	"context"

	"vogo/api/admin/configcenter/release/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Rollback(ctx context.Context, req *v1.RollbackReq) (*v1.RollbackRes, error) {
	id, status, err := c.configCenterSvc.Rollback(ctx, model.ConfigCenterRollbackInput{ReleaseId: req.ReleaseId, Title: req.Title, Comment: req.Comment})
	return &v1.RollbackRes{Id: id, Status: status}, err
}
