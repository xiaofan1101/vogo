package item

import (
	"context"

	"vogo/api/admin/configcenter/item/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/listfilter"
	"vogo/internal/model"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "configItem", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	data, total, err := c.configCenterSvc.ItemList(ctx, req.NamespaceId, model.ConfigCenterPageInput{Page: req.Page, PageSize: req.PageSize})
	if err != nil {
		return nil, err
	}
	items := make([]v1.ConfigItem, 0, len(data))
	for _, item := range data {
		items = append(items, v1.ConfigItem{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, Key: item.Key, Value: item.Value, ValueType: item.ValueType,
			IsSecret: item.IsSecret, HasValue: item.HasValue, Status: item.Status,
			Remark: item.Remark, ChangeType: item.ChangeType,
		})
	}
	return &v1.GetListRes{Items: items, Total: total}, nil
}
