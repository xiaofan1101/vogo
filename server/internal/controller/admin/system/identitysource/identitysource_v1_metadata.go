package identitysource

import (
	"context"

	"vogo/api/admin/system/identitysource/v1"
)

func (c *ControllerV1) Metadata(ctx context.Context, in *v1.MetadataReq) (*v1.MetadataRes, error) {
	data, err := c.identitySourceSvc.Metadata(ctx, in.Id)
	return &v1.MetadataRes{XML: data}, err
}
