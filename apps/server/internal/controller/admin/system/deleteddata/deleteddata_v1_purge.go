package deleteddata

import (
	"context"

	"vogo/api/admin/system/deleteddata/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Purge(ctx context.Context, req *v1.PurgeReq) (*v1.PurgeRes, error) {
	err := c.deletedDataSvc.Purge(ctx, &model.DeletedDataMutationInput{Resource: req.Resource, TargetTenantId: req.TargetTenantId, Keys: req.Ids})
	return &v1.PurgeRes{}, err
}
