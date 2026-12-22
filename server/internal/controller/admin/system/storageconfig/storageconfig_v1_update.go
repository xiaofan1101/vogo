package storageconfig

import (
	"context"

	"vogo/api/admin/system/storageconfig/v1"
	"vogo/internal/model"
)

// Update 新建或修改存储配置
func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error) {
	id, err := c.storageConfigSvc.Update(ctx, model.StorageConfigUpdateInput{Id: req.Id, StorageConfigCreateInput: model.StorageConfigCreateInput{Name: req.Name, Driver: req.Driver, LocalPath: req.LocalPath, Endpoint: req.Endpoint, Bucket: req.Bucket, Region: req.Region, PublicBaseUrl: req.PublicBaseUrl, AccessKey: req.AccessKey, SecretKey: req.SecretKey, Status: req.Status, Remark: req.Remark}})
	return &v1.UpdateRes{Id: id}, err
}
