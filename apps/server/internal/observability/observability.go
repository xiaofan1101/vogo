// Package observability 提供 Prometheus 指标端点和 OpenTelemetry 链路追踪。
//
// 指标：GoFrame 内置的 HTTP Server 指标（请求数、耗时、请求与响应字节数，按路由）经 OpenTelemetry SDK 转成
// Prometheus 格式，连同 Go 运行时和进程指标，由单独监听的 /metrics 提供，不经过主 Server 和反向代理。
// 链路追踪：只采样 HTTP 请求链路，经 OTLP/HTTP 发给本机的 OpenTelemetry Collector 或 Jaeger，导出前按白名单脱敏。
//
// 两项的设置由后台「系统配置 → 监控」维护（平台级），系统配置在启动时和定时刷新时调用 Apply，
// 读取失败而本进程还没应用过设置时用 DefaultSettings。设置可以在运行中修改，不用重启。
package observability

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"go.opentelemetry.io/otel"

	"vogo/internal/security/safelog"
)

// shutdownTimeout 是退出或换掉旧设置时关闭指标端点、发完剩余 span 的时限，小于 vogo-server.service 的 TimeoutStopSec。
const shutdownTimeout = 5 * time.Second

var processRuntime = newRuntime()

// Start 把全局 TracerProvider 设为可切换的实现（之后由 Apply 开关链路追踪），返回的 stop 在 Server 退出时调用：
// 关闭指标端点，把还没发出的 span 发完。指标端点和链路追踪要等 Apply 或 ApplyDefaultsIfUnset 才开启。
func Start(ctx context.Context) (stop func()) {
	processRuntime.installGlobals(ctx)
	return func() {
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()
		processRuntime.shutdown(shutdownCtx)
	}
}

// Apply 按设置开关指标端点和链路追踪，只改动有变化的部分。设置无效时不做任何改动；
// 新的监听地址或上报地址失败时保留原来的，错误同时记在 CurrentStatus 里。
func Apply(ctx context.Context, settings Settings) error {
	return processRuntime.apply(ctx, settings)
}

// ApplyDefaultsIfUnset 在本进程还没应用过设置时按 DefaultSettings 开启；读取后台设置失败时调用。
func ApplyDefaultsIfUnset(ctx context.Context) error {
	return processRuntime.applyDefaultsIfUnset(ctx)
}

// CurrentStatus 返回本进程指标端点和链路追踪的实际状态。
func CurrentStatus() Status {
	return processRuntime.status()
}

// installGlobals 设置全局 TracerProvider、传播器和导出错误处理；只在进程启动时调用一次（测试里每个运行时各调一次）。
func (r *runtime) installGlobals(ctx context.Context) {
	otel.SetTracerProvider(r.tracing.global)
	otel.SetTextMapPropagator(outboundTraceContext{})
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		r.recordExportError(err)
		g.Log().Warningf(ctx, "OpenTelemetry 链路导出失败 error=%s", safelog.DiagnosticError(err))
	}))
}
