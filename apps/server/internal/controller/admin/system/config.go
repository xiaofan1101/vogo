package system

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	v1 "vogo/api/admin/system"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/clientip"
	"vogo/internal/library/i18n"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/observability"
	"vogo/internal/model"
	systemconfig "vogo/internal/service/system/config"
	"vogo/utility/viewtime"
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
		options := make([]v1.ConfigOption, 0, len(item.Options))
		for _, option := range item.Options {
			options = append(options, v1.ConfigOption{Value: option.Value, Label: option.Label})
		}
		items = append(items, v1.ConfigSetting{
			Key: item.Key, Group: item.Group, Name: item.Name, Remark: item.Remark, Kind: item.Kind,
			Value: item.Value, DefaultValue: item.DefaultValue, Min: item.Min, Max: item.Max,
			Options: options, Inherit: item.Inherit, Source: item.Source,
			Limit: item.Limit, PlatformValue: item.PlatformValue, Locked: item.Locked, SecretSet: item.SecretSet,
		})
	}
	groups := make([]v1.ConfigGroup, 0)
	for _, group := range systemconfig.Config().Groups(ctx, settings) {
		groups = append(groups, v1.ConfigGroup{Key: group.Key, Title: group.Title})
	}
	return &v1.ConfigSettingsRes{
		Items:         items,
		Groups:        groups,
		Observability: mapObservabilityStatus(ctx, systemconfig.Config().ObservabilityStatus(ctx)),
		ClientIP:      bizctx.ClientIP(ctx),
	}, nil
}

func mapObservabilityStatus(ctx context.Context, status *observability.Status) *v1.ObservabilityStatus {
	if status == nil {
		return nil
	}
	metrics, tracing := status.Metrics, status.Tracing
	res := &v1.ObservabilityStatus{
		Metrics: v1.MetricsEndpointStatus{Running: metrics.Running, Address: metrics.Address, TokenRequired: metrics.TokenRequired, Error: statusErrorText(ctx, metrics.Error)},
		Tracing: v1.TracingExportStatus{
			Running: tracing.Running, Collector: tracing.Collector, SamplePercent: tracing.SamplePercent,
			Error: statusErrorText(ctx, tracing.Error), LastExportError: tracing.LastExportError,
		},
	}
	if !tracing.LastExportErrorAt.IsZero() {
		res.Tracing.LastExportErrorAt = viewtime.Format(gtime.New(tracing.LastExportErrorAt))
	}
	return res
}

// Save 保存系统配置
func (c *cConfig) Save(ctx context.Context, req *v1.ConfigSaveReq) (res *v1.ConfigSaveRes, err error) {
	in := model.ConfigSaveInput{Values: req.Values, Reset: req.Reset}
	if request := g.RequestFromCtx(ctx); request != nil {
		in.ResolveClientIPWithProxies = func(cidrs []string) (string, error) {
			resolver, err := clientip.New(cidrs)
			if err != nil {
				return "", err
			}
			return resolver.Resolve(request.Request), nil
		}
	}
	err = systemconfig.Config().SaveSettings(ctx, in)
	return &v1.ConfigSaveRes{}, err
}

// Changes 获取系统配置变更记录
func (c *cConfig) Changes(ctx context.Context, req *v1.ConfigChangeListReq) (res *v1.ConfigChangeListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "configChange", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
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

// statusErrorText 按请求语言渲染监控状态里的失败原因；没有失败时为空。
func statusErrorText(ctx context.Context, message i18n.Message) string {
	if message.Key == "" {
		return ""
	}
	return i18n.Render(ctx, message)
}
