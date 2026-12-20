package item

import (
	"context"

	"vogo/api/admin/configcenter/item/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Sync(ctx context.Context, req *v1.SyncReq) (*v1.SyncRes, error) {
	strategy := req.Strategy
	if strategy == "" {
		strategy = "cover"
	}
	data, err := c.configCenterSvc.ItemSync(ctx, model.ConfigCenterItemSyncInput{
		SourceNamespaceId: req.SourceNamespaceId,
		TargetClusterIds:  req.TargetClusterIds,
		ItemIds:           req.ItemIds,
		Strategy:          strategy,
	})
	if err != nil {
		return nil, err
	}
	return &v1.SyncRes{TargetCount: data.TargetCount, ChangedCount: data.ChangedCount}, nil
}
