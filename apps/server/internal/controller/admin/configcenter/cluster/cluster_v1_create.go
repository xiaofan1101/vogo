package cluster

import (
	"context"

	"vogo/api/admin/configcenter/cluster/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	id, err := c.configCenterSvc.ClusterCreate(ctx, model.ConfigCenterClusterCreateInput{
		EnvironmentId: req.EnvironmentId, Code: req.Code, Name: req.Name,
		DataCenter: req.DataCenter, Status: req.Status, Sort: req.Sort,
	})
	return &v1.CreateRes{Id: id}, err
}
