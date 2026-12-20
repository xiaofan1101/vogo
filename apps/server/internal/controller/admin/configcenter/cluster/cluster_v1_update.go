package cluster

import (
	"context"

	"vogo/api/admin/configcenter/cluster/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	id, err := c.configCenterSvc.ClusterUpdate(ctx, model.ConfigCenterClusterUpdateInput{Id: req.Id, ConfigCenterClusterCreateInput: model.ConfigCenterClusterCreateInput{EnvironmentId: req.EnvironmentId, Code: req.Code, Name: req.Name, DataCenter: req.DataCenter, Status: req.Status, Sort: req.Sort}})
	return &v1.UpdateRes{Id: id}, err
}
