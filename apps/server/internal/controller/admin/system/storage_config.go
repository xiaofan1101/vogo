package system

import (
	"context"

	v1 "vogo/api/admin/system"
	"vogo/internal/model"
	systemstorage "vogo/internal/service/system/storage"
)

var StorageConfig = cStorageConfig{}

type cStorageConfig struct{}

// List 获取存储配置列表
func (c *cStorageConfig) List(ctx context.Context, req *v1.StorageConfigListReq) (res *v1.StorageConfigListRes, err error) {
	items, err := systemstorage.StorageConfig().List(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]v1.StorageConfigItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.StorageConfigItem{
			Id: item.Id, Name: item.Name, Driver: item.Driver, LocalPath: item.LocalPath, Endpoint: item.Endpoint,
			Bucket: item.Bucket, Region: item.Region, PublicBaseUrl: item.PublicBaseUrl, AccessKey: item.AccessKey,
			HasSecret: item.HasSecret, IsDefault: item.IsDefault, Status: item.Status, InUse: item.InUse,
			Remark: item.Remark, UpdatedAt: item.UpdatedAt,
		})
	}
	return &v1.StorageConfigListRes{Items: result}, nil
}

// Edit 新建或修改存储配置
func (c *cStorageConfig) Edit(ctx context.Context, req *v1.StorageConfigEditReq) (res *v1.StorageConfigEditRes, err error) {
	id, err := systemstorage.StorageConfig().Edit(ctx, model.StorageConfigEditInput{
		Id: req.Id, Name: req.Name, Driver: req.Driver, LocalPath: req.LocalPath, Endpoint: req.Endpoint,
		Bucket: req.Bucket, Region: req.Region, PublicBaseUrl: req.PublicBaseUrl, AccessKey: req.AccessKey,
		SecretKey: req.SecretKey, Status: req.Status, Remark: req.Remark,
	})
	return &v1.StorageConfigEditRes{Id: id}, err
}

// SetDefault 设为默认存储配置
func (c *cStorageConfig) SetDefault(ctx context.Context, req *v1.StorageConfigDefaultReq) (res *v1.StorageConfigDefaultRes, err error) {
	return &v1.StorageConfigDefaultRes{}, systemstorage.StorageConfig().SetDefault(ctx, req.Id)
}

// Delete 删除存储配置
func (c *cStorageConfig) Delete(ctx context.Context, req *v1.StorageConfigDeleteReq) (res *v1.StorageConfigDeleteRes, err error) {
	return &v1.StorageConfigDeleteRes{}, systemstorage.StorageConfig().Delete(ctx, req.Id)
}

// Test 测试存储连通性
func (c *cStorageConfig) Test(ctx context.Context, req *v1.StorageConfigTestReq) (res *v1.StorageConfigTestRes, err error) {
	return &v1.StorageConfigTestRes{}, systemstorage.StorageConfig().Test(ctx, req.Id)
}

// Usage 按存储配置统计文件
func (c *cStorageConfig) Usage(ctx context.Context, req *v1.StorageConfigUsageReq) (res *v1.StorageConfigUsageRes, err error) {
	items, err := systemstorage.StorageConfig().Usage(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]v1.StorageConfigUsageItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.StorageConfigUsageItem(item))
	}
	return &v1.StorageConfigUsageRes{Items: result}, nil
}

// Migrate 开始存储迁移
func (c *cStorageConfig) Migrate(ctx context.Context, req *v1.StorageConfigMigrateReq) (res *v1.StorageConfigMigrateRes, err error) {
	id, err := systemstorage.StorageConfig().StartMigration(ctx, req.SourceId, req.TargetId)
	if err != nil {
		return nil, err
	}
	return &v1.StorageConfigMigrateRes{Id: id}, nil
}

// Migrations 获取存储迁移进度
func (c *cStorageConfig) Migrations(ctx context.Context, req *v1.StorageMigrationListReq) (res *v1.StorageMigrationListRes, err error) {
	items, err := systemstorage.StorageConfig().Migrations(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]v1.StorageMigrationItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.StorageMigrationItem(item))
	}
	return &v1.StorageMigrationListRes{Items: result}, nil
}

// StopMigration 停止存储迁移
func (c *cStorageConfig) StopMigration(ctx context.Context, req *v1.StorageMigrationStopReq) (res *v1.StorageMigrationStopRes, err error) {
	return &v1.StorageMigrationStopRes{}, systemstorage.StorageConfig().StopMigration(ctx, req.Id)
}
