package system

import (
	"context"

	v1 "vogo/api/admin/system"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
	systemService "vogo/internal/service/system"
)

var AppConfig = cAppConfig{}

type cAppConfig struct{}

// List 获取应用配置列表
func (c *cAppConfig) List(ctx context.Context, req *v1.AppConfigListReq) (res *v1.AppConfigListRes, err error) {
	data, err := systemService.AppConfig().List(ctx, model.AppConfigListInput{
		Page:      req.Page,
		PageSize:  req.PageSize,
		ConfigKey: req.ConfigKey,
	})
	if err != nil {
		return nil, err
	}
	return &v1.AppConfigListRes{Items: toApiAppConfigItems(data.Items), Total: data.Total}, nil
}

// Edit 创建或更新应用配置项
func (c *cAppConfig) Edit(ctx context.Context, req *v1.AppConfigEditReq) (res *v1.AppConfigEditRes, err error) {
	err = systemService.AppConfig().Edit(ctx, model.AppConfigEditInput{
		Id:          req.Id,
		ConfigKey:   req.ConfigKey,
		ConfigValue: req.ConfigValue,
		ValueType:   req.ValueType,
		Status:      req.Status,
		Sort:        req.Sort,
		Remark:      req.Remark,
	})
	return &v1.AppConfigEditRes{}, err
}

// Delete 删除应用配置项
func (c *cAppConfig) Delete(ctx context.Context, req *v1.AppConfigDeleteReq) (res *v1.AppConfigDeleteRes, err error) {
	err = systemService.AppConfig().Delete(ctx, req.Ids)
	return &v1.AppConfigDeleteRes{}, err
}

// SetStatus 修改应用配置状态
func (c *cAppConfig) SetStatus(ctx context.Context, req *v1.AppConfigStatusReq) (res *v1.AppConfigStatusRes, err error) {
	err = systemService.AppConfig().SetStatus(ctx, req.Ids, req.Status)
	return &v1.AppConfigStatusRes{}, err
}

// GetByKey 根据键获取应用配置值
func (c *cAppConfig) GetByKey(ctx context.Context, req *v1.AppConfigGetByKeyReq) (res *v1.AppConfigGetByKeyRes, err error) {
	value, err := systemService.AppConfig().GetByKey(ctx, req.ConfigKey)
	if err != nil {
		return nil, err
	}
	return &v1.AppConfigGetByKeyRes{Value: value}, nil
}

func toApiAppConfigItems(items []model.AppConfigItem) []v1.AppConfigItem {
	result := make([]v1.AppConfigItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.AppConfigItem{
			AuditInfo:   commonController.MapAuditInfo(item.AuditInfo),
			Id:          item.Id,
			ConfigKey:   item.ConfigKey,
			ConfigValue: item.ConfigValue,
			ValueType:   item.ValueType,
			Status:      item.Status,
			Sort:        item.Sort,
			Remark:      item.Remark,
		})
	}
	return result
}
