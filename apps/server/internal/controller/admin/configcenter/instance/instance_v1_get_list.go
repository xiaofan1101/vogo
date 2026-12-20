package instance

import (
	"context"

	"vogo/api/admin/configcenter/instance/v1"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	data, err := c.configCenterSvc.InstanceList(ctx, model.ConfigCenterInstanceListInput{
		ConfigCenterPageInput: model.ConfigCenterPageInput{Page: req.Page, PageSize: req.PageSize},
		AppId:                 req.AppId, EnvironmentId: req.EnvironmentId, Keyword: req.Keyword,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.Item{
			Id: item.Id, AppId: item.AppId, AppCode: item.AppCode, EnvironmentCode: item.EnvironmentCode,
			ClusterName: item.ClusterName, DataCenter: item.DataCenter, NamespaceName: item.NamespaceName, KeyId: item.KeyId,
			ClientIp: item.ClientIp, Labels: item.Labels, ReleaseKey: item.ReleaseKey, LastSeenAt: viewtime.Format(item.LastSeenAt),
		})
	}
	return &v1.GetListRes{Items: items, Total: data.Total, TotalCapped: data.TotalCapped}, nil
}
