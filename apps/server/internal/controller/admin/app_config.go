package admin

import (
	"context"

	v1 "vogo/api/admin/v1"
	"vogo/internal/service"
)

var AppConfig = cAppConfig{}

type cAppConfig struct{}

// List 获取应用配置列表
func (c *cAppConfig) List(ctx context.Context, req *v1.AppConfigListReq) (res *v1.AppConfigListRes, err error) {
	return service.AppConfig().List(ctx, req)
}

// Edit 创建或更新应用配置项
func (c *cAppConfig) Edit(ctx context.Context, req *v1.AppConfigEditReq) (res *v1.AppConfigEditRes, err error) {
	err = service.AppConfig().Edit(ctx, req)
	return &v1.AppConfigEditRes{}, err
}

// Delete 删除应用配置项
func (c *cAppConfig) Delete(ctx context.Context, req *v1.AppConfigDeleteReq) (res *v1.AppConfigDeleteRes, err error) {
	err = service.AppConfig().Delete(ctx, req.Ids)
	return &v1.AppConfigDeleteRes{}, err
}

// GetByKey 根据键获取应用配置值
func (c *cAppConfig) GetByKey(ctx context.Context, req *v1.AppConfigGetByKeyReq) (res *v1.AppConfigGetByKeyRes, err error) {
	value, err := service.AppConfig().GetByKey(ctx, req.ConfigKey)
	if err != nil {
		return nil, err
	}
	return &v1.AppConfigGetByKeyRes{Value: value}, nil
}
