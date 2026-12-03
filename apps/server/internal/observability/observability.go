package observability

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/resource"

	"vogo/internal/buildinfo"
	"vogo/internal/security/safelog"
)

// shutdownTimeout 是退出时关闭指标端点、发完剩余 span 的时限，小于 vogo-server.service 的 TimeoutStopSec。
const shutdownTimeout = 5 * time.Second

// Start 按 metrics、tracing 配置开启 Prometheus 指标端点和 OpenTelemetry 链路追踪，两项都关闭时什么也不做。
// 返回的 stop 在 Server 退出时调用：关闭指标端点，把还没发出的 span 发完。
func Start(ctx context.Context) (stop func(), err error) {
	config, err := LoadConfig(ctx)
	if err != nil {
		return nil, err
	}
	res := resource.NewSchemaless(
		attribute.String("service.name", config.Tracing.ServiceName),
		attribute.String("service.version", buildinfo.Version),
	)
	var stops []func(context.Context) error
	stopAll := func() {
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()
		for i := len(stops) - 1; i >= 0; i-- {
			if err := stops[i](shutdownCtx); err != nil {
				g.Log().Warningf(ctx, "关闭指标或链路追踪失败 error=%s", safelog.DiagnosticError(err))
			}
		}
	}
	if config.Metrics.Enabled {
		stopMetrics, err := startMetrics(ctx, config.Metrics, res)
		if err != nil {
			return nil, err
		}
		stops = append(stops, stopMetrics)
	}
	if config.Tracing.Enabled {
		stopTracing, err := startTracing(ctx, config.Tracing, res)
		if err != nil {
			stopAll()
			return nil, err
		}
		stops = append(stops, stopTracing)
	}
	return stopAll, nil
}
