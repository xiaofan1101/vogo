package observability

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	otelprom "go.opentelemetry.io/otel/exporters/prometheus"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"

	"vogo/internal/security/safelog"
)

const (
	metricsPath              = "/metrics"
	metricsReadHeaderTimeout = 5 * time.Second
	metricsReadTimeout       = 10 * time.Second
	metricsWriteTimeout      = 30 * time.Second
	metricsIdleTimeout       = 60 * time.Second
)

// startMetrics 先监听指标端点（端口被占用时启动失败），再把 GoFrame 框架指标接到专用的 Prometheus Registry。
func startMetrics(ctx context.Context, config MetricsConfig, res *resource.Resource) (func(context.Context) error, error) {
	registry, provider, err := newMetricsRegistry(res)
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", config.Address)
	if err != nil {
		return nil, errors.Join(gerror.Wrapf(err, "指标端点监听 %s 失败", config.Address), provider.Shutdown(ctx))
	}
	server := serveMetrics(ctx, listener, config.token, registry)
	if err = provider.install(); err != nil {
		return nil, errors.Join(err, server.Close(), provider.Shutdown(ctx))
	}
	g.Log().Infof(ctx, "Prometheus 指标端点已启动 address=%s path=%s bearerToken=%t", config.Address, metricsPath, config.token != "")
	return func(ctx context.Context) error {
		return errors.Join(server.Shutdown(ctx), provider.Shutdown(ctx))
	}, nil
}

// newMetricsRegistry 创建专用 Registry（不用 prometheus 的全局默认 Registry，第三方库注册的指标不会混进来），
// 注册 Go 运行时、进程指标和 OpenTelemetry 导出器。
func newMetricsRegistry(res *resource.Resource) (*prometheus.Registry, *gmetricProvider, error) {
	registry := prometheus.NewRegistry()
	for _, collector := range []prometheus.Collector{
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	} {
		if err := registry.Register(collector); err != nil {
			return nil, nil, gerror.Wrap(err, "注册 Go 运行时与进程指标失败")
		}
	}
	exporter, err := otelprom.New(otelprom.WithRegisterer(registry))
	if err != nil {
		return nil, nil, gerror.Wrap(err, "创建 Prometheus 导出器失败")
	}
	provider := &gmetricProvider{sdk: sdkmetric.NewMeterProvider(sdkmetric.WithReader(exporter), sdkmetric.WithResource(res))}
	return registry, provider, nil
}

// serveMetrics 在单独的 net/http 监听上提供 GET /metrics，不挂在主 Server 上，因此不经过反向代理。
func serveMetrics(ctx context.Context, listener net.Listener, token string, gatherer prometheus.Gatherer) *http.Server {
	mux := http.NewServeMux()
	mux.Handle("GET "+metricsPath, requireBearerToken(token, promhttp.HandlerFor(gatherer, promhttp.HandlerOpts{})))
	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: metricsReadHeaderTimeout,
		ReadTimeout:       metricsReadTimeout,
		WriteTimeout:      metricsWriteTimeout,
		IdleTimeout:       metricsIdleTimeout,
	}
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			g.Log().Errorf(ctx, "Prometheus 指标端点异常退出 error=%s", safelog.DiagnosticError(err))
		}
	}()
	return server
}

// requireBearerToken 在设置了令牌时要求 Authorization: Bearer <令牌>。比较的是两边的 SHA-256 摘要，
// 耗时与令牌内容和长度无关。
func requireBearerToken(token string, next http.Handler) http.Handler {
	if token == "" {
		return next
	}
	want := sha256.Sum256([]byte(token))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		presented, isBearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		got := sha256.Sum256([]byte(presented))
		if !isBearer || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="metrics"`)
			http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
