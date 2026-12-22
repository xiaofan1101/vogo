package storageconfig

import (
	"context"

	"vogo/api/admin/system/storageconfig/v1"
	"vogo/internal/model"
)

// Create 新建或修改存储配置
func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error) {
	id, err := c.storageConfigSvc.Create(ctx, model.StorageConfigCreateInput{
		Name: req.Name, Driver: req.Driver, LocalPath: req.LocalPath, Endpoint: req.Endpoint,
		Bucket: req.Bucket, Region: req.Region, PublicBaseUrl: req.PublicBaseUrl, AccessKey: req.AccessKey,
		SecretKey: req.SecretKey, Status: req.Status, Remark: req.Remark,
	})
	return &v1.CreateRes{Id: id}, err
}
