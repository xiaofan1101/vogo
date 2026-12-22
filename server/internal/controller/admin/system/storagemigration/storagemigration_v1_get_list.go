package storagemigration

import (
	"context"

	"vogo/api/admin/system/storagemigration/v1"
)

// GetList 获取存储迁移进度
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	items, err := c.storageConfigSvc.Migrations(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]v1.Item, 0, len(items))
	for _, item := range items {
		result = append(result, v1.Item(item))
	}
	return &v1.GetListRes{Items: result}, nil
}
