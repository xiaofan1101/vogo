package environment

import (
	"context"

	"vogo/api/admin/configcenter/environment/v1"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	data, err := c.configCenterSvc.EnvironmentList(ctx, req.AppId)
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(data))
	for _, item := range data {
		items = append(items, v1.Item{Id: item.Id, AppId: item.AppId, Code: item.Code, Name: item.Name, RequireApproval: item.RequireApproval, Status: item.Status, Sort: item.Sort})
	}
	return &v1.GetListRes{Items: items}, nil
}
