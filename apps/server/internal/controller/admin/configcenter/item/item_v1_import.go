package item

import (
	"context"

	"vogo/api/admin/configcenter/item/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Import(ctx context.Context, req *v1.ImportReq) (*v1.ImportRes, error) {
	items := make([]model.ConfigCenterImportItem, 0, len(req.Items))
	for _, item := range req.Items {
		items = append(items, model.ConfigCenterImportItem{Key: item.Key, Value: item.Value, ValueType: item.ValueType, IsSecret: item.IsSecret, Remark: item.Remark})
	}
	strategy := "ignore"
	if req.Replace {
		strategy = "cover"
	}
	count, err := c.configCenterSvc.ItemImport(ctx, req.NamespaceId, strategy, items)
	return &v1.ImportRes{Count: count}, err
}
