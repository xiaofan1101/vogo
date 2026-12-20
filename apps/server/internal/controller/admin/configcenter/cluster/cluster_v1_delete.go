package cluster

import (
	"context"

	"vogo/api/admin/configcenter/cluster/v1"
)

func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (*v1.DeleteRes, error) {
	err := c.configCenterSvc.ClusterDelete(ctx, req.Id)
	return &v1.DeleteRes{}, err
}
