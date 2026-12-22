package config

import (
	"context"

	"github.com/gogf/gf/v2/os/gtime"

	configv1 "vogo/api/admin/system/config/v1"
	"vogo/internal/library/i18n"
	"vogo/internal/library/observability"
	"vogo/utility/viewtime"
)

func MapObservabilityStatus(ctx context.Context, status *observability.Status) *configv1.ObservabilityStatus {
	if status == nil {
		return nil
	}
	metrics, tracing := status.Metrics, status.Tracing
	res := &configv1.ObservabilityStatus{
		Metrics: configv1.MetricsEndpointStatus{Running: metrics.Running, Address: metrics.Address, TokenRequired: metrics.TokenRequired, Error: statusErrorText(ctx, metrics.Error)},
		Tracing: configv1.TracingExportStatus{
			Running: tracing.Running, Collector: tracing.Collector, SamplePercent: tracing.SamplePercent,
			Error: statusErrorText(ctx, tracing.Error), LastExportError: tracing.LastExportError,
		},
	}
	if !tracing.LastExportErrorAt.IsZero() {
		res.Tracing.LastExportErrorAt = viewtime.Format(gtime.New(tracing.LastExportErrorAt))
	}
	return res
}

// statusErrorText 按请求语言渲染监控状态里的失败原因；没有失败时为空。
func statusErrorText(ctx context.Context, message i18n.Message) string {
	if message.Key == "" {
		return ""
	}
	return i18n.Render(ctx, message)
}
