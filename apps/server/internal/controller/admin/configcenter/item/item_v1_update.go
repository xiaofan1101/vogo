package item

import (
	"context"

	"vogo/api/admin/configcenter/item/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	id, err := c.configCenterSvc.ItemUpdate(ctx, model.ConfigCenterItemUpdateInput{Id: req.Id, ConfigCenterItemCreateInput: model.ConfigCenterItemCreateInput{NamespaceId: req.NamespaceId, Key: req.Key, Value: req.Value, ValueType: req.ValueType, IsSecret: req.IsSecret, KeepSecret: req.KeepSecret, Status: req.Status, Remark: req.Remark}})
	return &v1.UpdateRes{Id: id}, err
}
