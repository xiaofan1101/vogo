package item

import (
	"context"

	"vogo/api/admin/configcenter/item/v1"
)

func (c *ControllerV1) Export(ctx context.Context, req *v1.ExportReq) (*v1.ExportRes, error) {
	data, err := c.configCenterSvc.ItemExport(ctx, req.NamespaceId)
	if err != nil {
		return nil, err
	}
	items := make([]v1.ImportItem, 0, len(data))
	for _, item := range data {
		items = append(items, v1.ImportItem{Key: item.Key, Value: item.Value, ValueType: item.ValueType, IsSecret: item.IsSecret, Remark: item.Remark})
	}
	return &v1.ExportRes{Items: items}, nil
}
