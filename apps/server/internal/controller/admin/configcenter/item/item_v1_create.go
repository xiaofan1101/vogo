package item

import (
	"context"

	"vogo/api/admin/configcenter/item/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	id, err := c.configCenterSvc.ItemCreate(ctx, model.ConfigCenterItemCreateInput{
		NamespaceId: req.NamespaceId, Key: req.Key, Value: req.Value,
		ValueType: req.ValueType, IsSecret: req.IsSecret, KeepSecret: req.KeepSecret,
		Status: req.Status, Remark: req.Remark,
	})
	return &v1.CreateRes{Id: id}, err
}
