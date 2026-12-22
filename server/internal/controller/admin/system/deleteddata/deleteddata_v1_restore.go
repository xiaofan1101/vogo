package deleteddata

import (
	"context"

	"vogo/api/admin/system/deleteddata/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Restore(ctx context.Context, req *v1.RestoreReq) (*v1.RestoreRes, error) {
	err := c.deletedDataSvc.Restore(ctx, &model.DeletedDataMutationInput{Resource: req.Resource, TargetTenantId: req.TargetTenantId, Keys: req.Ids})
	return &v1.RestoreRes{}, err
}
