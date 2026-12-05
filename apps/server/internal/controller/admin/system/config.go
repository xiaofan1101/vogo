package system

import (
	"context"

	"github.com/gogf/gf/v2/os/gtime"

	v1 "vogo/api/admin/system"
	"vogo/internal/bizctx"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
	"vogo/internal/observability"
	systemconfig "vogo/internal/service/system/config"
)

var Config = cConfig{}

type cConfig struct{}

// Settings 获取系统配置
func (c *cConfig) Settings(ctx context.Context, req *v1.ConfigSettingsReq) (res *v1.ConfigSettingsRes, err error) {
	settings, err := systemconfig.Config().Settings(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]v1.ConfigSetting, 0, len(settings))
	for _, item := range settings {
		items = append(items, v1.ConfigSetting{
			Key: item.Key, Group: item.Group, Name: item.Name, Remark: item.Remark, Kind: item.Kind,
			Value: item.Value, DefaultValue: item.DefaultValue, Min: item.Min, Max: item.Max,
			Options: item.Options, Inherit: item.Inherit, Source: item.Source,
			Limit: item.Limit, PlatformValue: item.PlatformValue, Locked: item.Locked, SecretSet: item.SecretSet,
		})
	}
	return &v1.ConfigSettingsRes{
		Items:         items,
		Observability: mapObservabilityStatus(systemconfig.Config().ObservabilityStatus(ctx)),
		ClientIP:      bizctx.ClientIP(ctx),
	}, nil
}

func mapObservabilityStatus(status *observability.Status) *v1.ObservabilityStatus {
	if status == nil {
		return nil
	}
	metrics, tracing := status.Metrics, status.Tracing
	res := &v1.ObservabilityStatus{
		Metrics: v1.MetricsEndpointStatus{Running: metrics.Running, Address: metrics.Address, TokenRequired: metrics.TokenRequired, Error: metrics.Error},
		Tracing: v1.TracingExportStatus{
			Running: tracing.Running, Collector: tracing.Collector, SamplePercent: tracing.SamplePercent,
			Error: tracing.Error, LastExportError: tracing.LastExportError,
		},
	}
	if !tracing.LastExportErrorAt.IsZero() {
		res.Tracing.LastExportErrorAt = gtime.New(tracing.LastExportErrorAt)
	}
	return res
}

// Save 保存系统配置
func (c *cConfig) Save(ctx context.Context, req *v1.ConfigSaveReq) (res *v1.ConfigSaveRes, err error) {
	err = systemconfig.Config().SaveSettings(ctx, model.ConfigSaveInput{Values: req.Values, Reset: req.Reset})
	return &v1.ConfigSaveRes{}, err
}

// Changes 获取系统配置变更记录
func (c *cConfig) Changes(ctx context.Context, req *v1.ConfigChangeListReq) (res *v1.ConfigChangeListRes, err error) {
	output, err := systemconfig.Config().Changes(ctx, model.ConfigChangeListInput{Key: req.Key, Page: req.Page, PageSize: req.PageSize})
	if err != nil {
		return nil, err
	}
	items := make([]v1.ConfigChangeItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.ConfigChangeItem{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Key: item.Key, Name: item.Name,
			OldValue: item.OldValue, NewValue: item.NewValue, Secret: item.Secret,
		})
	}
	return &v1.ConfigChangeListRes{Items: items, Total: output.Total}, nil
}
