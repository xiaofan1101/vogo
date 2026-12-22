package storageconfig

import (
	"context"

	"vogo/api/admin/system/storageconfig/v1"
)

// GetList 获取存储配置列表
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	items, err := c.storageConfigSvc.List(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]v1.Item, 0, len(items))
	for _, item := range items {
		result = append(result, v1.Item{
			Id: item.Id, Name: item.Name, Driver: item.Driver, LocalPath: item.LocalPath, Endpoint: item.Endpoint,
			Bucket: item.Bucket, Region: item.Region, PublicBaseUrl: item.PublicBaseUrl, AccessKey: item.AccessKey,
			HasSecret: item.HasSecret, IsDefault: item.IsDefault, Status: item.Status, InUse: item.InUse,
			Remark: item.Remark, UpdatedAt: item.UpdatedAt,
		})
	}
	return &v1.GetListRes{Items: result}, nil
}
