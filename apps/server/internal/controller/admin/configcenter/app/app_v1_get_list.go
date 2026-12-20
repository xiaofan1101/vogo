package app

import (
	"context"

	"vogo/api/admin/configcenter/app/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/listfilter"
	"vogo/internal/model"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "configApp", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	data, err := c.configCenterSvc.AppList(ctx, model.ConfigCenterAppListInput{
		ConfigCenterPageInput: model.ConfigCenterPageInput{Page: req.Page, PageSize: req.PageSize},
		Keyword:               req.Keyword, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.Item{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, AppId: item.AppId, Name: item.Name, Owner: item.Owner, Description: item.Description, Status: item.Status})
	}
	return &v1.GetListRes{Items: items, Total: data.Total}, nil
}
