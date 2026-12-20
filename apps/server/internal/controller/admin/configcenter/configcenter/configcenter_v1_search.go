package configcenter

import (
	"context"

	"vogo/api/admin/configcenter/configcenter/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Search(ctx context.Context, req *v1.SearchReq) (*v1.SearchRes, error) {
	data, err := c.configCenterSvc.Search(ctx, model.ConfigCenterSearchInput{
		ConfigCenterPageInput: model.ConfigCenterPageInput{Page: req.Page, PageSize: req.PageSize},
		Keyword:               req.Keyword, AppId: req.AppId,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.SearchItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.SearchItem{
			AppId: item.AppId, AppName: item.AppName, Environment: item.Environment, Cluster: item.Cluster,
			NamespaceId: item.NamespaceId, Namespace: item.Namespace, Key: item.Key, Value: item.Value,
			ValueType: item.ValueType, IsSecret: item.IsSecret, LastModified: item.LastModified,
		})
	}
	return &v1.SearchRes{Items: items, Total: data.Total}, nil
}
