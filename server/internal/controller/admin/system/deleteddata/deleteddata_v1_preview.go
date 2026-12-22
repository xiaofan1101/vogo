package deleteddata

import (
	"context"

	"vogo/api/admin/system/deleteddata/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Preview(ctx context.Context, req *v1.PreviewReq) (*v1.PreviewRes, error) {
	output, err := c.deletedDataSvc.Preview(ctx, &model.DeletedDataMutationInput{Resource: req.Resource, TargetTenantId: req.TargetTenantId, Keys: req.Ids}, req.Action)
	if err != nil {
		return nil, err
	}
	return &v1.PreviewRes{Records: output.Records, RelatedCount: output.RelatedCount, Deferred: output.Deferred}, nil
}
