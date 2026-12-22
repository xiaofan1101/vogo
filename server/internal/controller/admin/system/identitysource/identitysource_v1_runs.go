package identitysource

import (
	"context"

	"vogo/api/admin/system/identitysource/v1"
)

func (c *ControllerV1) Runs(ctx context.Context, in *v1.RunsReq) (*v1.RunsRes, error) {
	items, total, err := c.identitySourceSvc.Runs(ctx, identityQuery(in.Query))
	if err != nil {
		return nil, err
	}
	return identityRunsResponse(items, total)
}
