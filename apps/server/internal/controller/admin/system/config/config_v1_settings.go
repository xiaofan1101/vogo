package config

import (
	"context"

	"vogo/api/admin/system/config/v1"
	"vogo/internal/model"
	systemconfig "vogo/internal/service/system/config"
)

// Settings 获取系统配置
func (c *ControllerV1) Settings(ctx context.Context, req *v1.SettingsReq) (res *v1.SettingsRes, err error) {
	settings, err := c.configSvc.PageSettings(ctx, systemconfig.SystemPage)
	if err != nil {
		return nil, err
	}
	groups := make([]v1.Group, 0)
	for _, group := range c.configSvc.Groups(ctx, settings) {
		groups = append(groups, v1.Group{Key: group.Key, Title: group.Title})
	}
	return &v1.SettingsRes{
		Items:         mapSettings(settings),
		Groups:        groups,
		Observability: MapObservabilityStatus(ctx, c.configSvc.ObservabilityStatus(ctx)),
	}, nil
}

func mapSettings(settings []model.ConfigSetting) []v1.Setting {
	items := make([]v1.Setting, 0, len(settings))
	for _, item := range settings {
		options := make([]v1.Option, 0, len(item.Options))
		for _, option := range item.Options {
			options = append(options, v1.Option{Value: option.Value, Label: option.Label})
		}
		items = append(items, v1.Setting{
			Key: item.Key, Group: item.Group, Name: item.Name, Remark: item.Remark, Kind: item.Kind,
			Value: item.Value, DefaultValue: item.DefaultValue, Min: item.Min, Max: item.Max,
			Options: options, Inherit: item.Inherit, Source: item.Source,
			Limit: item.Limit, PlatformValue: item.PlatformValue, Locked: item.Locked, SecretSet: item.SecretSet,
		})
	}
	return items
}
