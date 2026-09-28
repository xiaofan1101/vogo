package system

import (
	"context"

	v1 "vogo/api/admin/system"
	systemconfig "vogo/internal/service/system/config"
)

var Config = cConfig{}

type cConfig struct{}

// List 获取系统配置列表
func (c *cConfig) List(ctx context.Context, req *v1.ConfigListReq) (res *v1.ConfigListRes, err error) {
	output, err := systemconfig.Config().List(ctx, mapConfigListInput(req))
	if err != nil {
		return nil, err
	}
	return mapConfigListOutput(output), nil
}

// Edit 创建或更新系统配置
func (c *cConfig) Edit(ctx context.Context, req *v1.ConfigEditReq) (res *v1.ConfigEditRes, err error) {
	err = systemconfig.Config().Edit(ctx, mapConfigEditInput(req))
	return &v1.ConfigEditRes{}, err
}

// Delete 删除系统配置
func (c *cConfig) Delete(ctx context.Context, req *v1.ConfigDeleteReq) (res *v1.ConfigDeleteRes, err error) {
	err = systemconfig.Config().Delete(ctx, req.Ids)
	return &v1.ConfigDeleteRes{}, err
}

// GetByKey 根据键获取配置值
func (c *cConfig) GetByKey(ctx context.Context, req *v1.ConfigGetByKeyReq) (res *v1.ConfigGetByKeyRes, err error) {
	value, err := systemconfig.Config().GetByKey(ctx, req.Key)
	if err != nil {
		return nil, err
	}
	return &v1.ConfigGetByKeyRes{Value: value}, nil
}
