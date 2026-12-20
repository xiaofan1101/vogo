package storageconfig

import (
	"context"

	"vogo/api/admin/system/storageconfig/v1"
)

// Usage 按存储配置统计文件
func (c *ControllerV1) Usage(ctx context.Context, req *v1.UsageReq) (res *v1.UsageRes, err error) {
	items, err := c.storageConfigSvc.Usage(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]v1.UsageItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.UsageItem(item))
	}
	return &v1.UsageRes{Items: result}, nil
}
