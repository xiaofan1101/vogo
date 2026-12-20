package changes

import (
	"context"

	"vogo/api/admin/system/changes/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/listfilter"
	"vogo/internal/model"
	systemconfig "vogo/internal/service/system/config"
)

// GetList 获取系统配置变更记录
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	return c.listChanges(ctx, systemconfig.SystemPage, req.Key, req.Page, req.PageSize, req.SortBy, req.SortDirection)
}

func (c *ControllerV1) listChanges(ctx context.Context, page, key string, number, size int, sortBy, sortDirection string) (*v1.GetListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "configChange", sortBy, sortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := c.configSvc.PageChanges(ctx, page, model.ConfigChangeListInput{Key: key, Page: number, PageSize: size})
	if err != nil {
		return nil, err
	}
	items := make([]v1.ChangeItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.ChangeItem{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Key: item.Key, Name: item.Name,
			OldValue: item.OldValue, NewValue: item.NewValue, Secret: item.Secret,
		})
	}
	return &v1.GetListRes{Items: items, Total: output.Total}, nil
}
