package cluster

import (
	"context"

	"vogo/api/admin/configcenter/cluster/v1"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	data, err := c.configCenterSvc.ClusterList(ctx, req.EnvironmentId)
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(data))
	for _, item := range data {
		items = append(items, v1.Item{Id: item.Id, EnvironmentId: item.EnvironmentId, Code: item.Code, Name: item.Name, DataCenter: item.DataCenter, Status: item.Status, Sort: item.Sort})
	}
	return &v1.GetListRes{Items: items}, nil
}
