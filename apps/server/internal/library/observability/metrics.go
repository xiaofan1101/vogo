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

	"github.com/gogf/gf/v2/frame/g"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	otelprom "go.opentelemetry.io/otel/exporters/prometheus"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"

	"vogo/internal/library/envelope"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/safelog"
)

const (
	metricsPath              = "/metrics"
	metricsReadHeaderTimeout = 5 * time.Second
	metricsReadTimeout       = 10 * time.Second
	metricsWriteTimeout      = 30 * time.Second
	metricsIdleTimeout       = 60 * time.Second
)

// newMetricsRegistry 创建专用 Registry（不用 prometheus 的全局默认 Registry，第三方库注册的指标不会混进来），
// 注册 Go 运行时、进程指标和 OpenTelemetry 导出器。
func newMetricsRegistry(res *resource.Resource) (*prometheus.Registry, *gmetricProvider, error) {
	registry := prometheus.NewRegistry()
	for _, collector := range []prometheus.Collector{
		probeOK, probeLastSuccess,
		jobScheduleDelay, jobScheduleCreation, jobClaimWait, jobScheduleDeferred, jobQuotaSkipped,
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	} {
		if err := registry.Register(collector); err != nil {
			return nil, nil, inputerror.Wrap(err, "observability.runtime_metrics_register_failed")
		}
	}
	exporter, err := otelprom.New(otelprom.WithRegisterer(registry))
	if err != nil {
		return nil, nil, inputerror.Wrap(err, "observability.prometheus_exporter_failed")
	}
	provider := &gmetricProvider{sdk: sdkmetric.NewMeterProvider(sdkmetric.WithReader(exporter), sdkmetric.WithResource(res))}
	return registry, provider, nil
}

// serveMetrics 在单独的 net/http 监听上提供 GET /metrics，不挂在主 Server 上，因此不经过反向代理。
// token 每次请求时取当前的令牌摘要，改令牌不用重新监听。
func serveMetrics(ctx context.Context, listener net.Listener, token func() *[sha256.Size]byte, gatherer prometheus.Gatherer) *http.Server {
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
func requireBearerToken(token func() *[sha256.Size]byte, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want := token()
		if want == nil {
			next.ServeHTTP(w, r)
			return
		}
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

// tokenDigest 返回令牌的 SHA-256 摘要，空令牌返回 nil（不校验）。
func tokenDigest(token string) *[sha256.Size]byte {
	if token == "" {
		return nil
	}
	digest := sha256.Sum256([]byte(token))
	return &digest
}

var (
	probeOK          = prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "vogo_encryption_probe_ok", Help: "Whether this step of the latest master key probe passed."}, []string{"check"})
	probeLastSuccess = prometheus.NewGauge(prometheus.GaugeOpts{Name: "vogo_encryption_probe_last_success_timestamp_seconds", Help: "Unix timestamp of the most recent successful master key probe."})
)

// RecordEncryptionProbe 只使用固定检查项作标签。未配置时不产生失败序列。
func RecordEncryptionProbe(p envelope.ProbeResult) {
	if p.Status == envelope.ProbeUnconfigured {
		probeOK.Reset()
		return
	}
	for _, step := range envelope.ProbeChecks() {
		switch p.CheckStatus(step) {
		case envelope.ProbeOK:
			probeOK.WithLabelValues(step).Set(1)
		case envelope.ProbeFail:
			probeOK.WithLabelValues(step).Set(0)
		default:
			probeOK.DeleteLabelValues(step)
		}
	}
	if p.Status == envelope.ProbeOK {
		probeLastSuccess.Set(float64(p.At.Unix()))
	}
}

// 仅统计调度决定，不包含任务名、租户 ID 等动态标签。租户内的当前队列长度由任务概览按权限读取。
var (
	jobScheduleDelay = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "vogo_job_scheduler_delay_seconds",
		Help:    "Time from the earliest due timestamp of a job to its scheduling attempt.",
		Buckets: []float64{0.1, 0.5, 1, 2, 5, 10, 30, 60, 300, 1800, 3600},
	})
	jobScheduleCreation = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name: "vogo_job_scheduler_creation_seconds", Help: "Time from a scheduled trigger to insertion of its execution.",
		Buckets: []float64{0.01, 0.05, 0.1, 0.5, 1, 2, 5, 10, 30, 60, 300, 1800, 3600},
	})
	jobClaimWait = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name: "vogo_job_scheduler_claim_wait_seconds", Help: "Time from attempt availability to successful assignment.",
		Buckets: []float64{0.01, 0.05, 0.1, 0.5, 1, 2, 5, 10, 30, 60, 300, 1800, 3600, 86400},
	})
	jobScheduleDeferred = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "vogo_job_scheduler_deferred_total",
		Help: "Due jobs in a selected batch deferred by the tenant scheduling budget.",
	})
	jobQuotaSkipped = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "vogo_job_scheduler_quota_skipped_total",
		Help: "Scheduled triggers skipped because of quota, including remaining catch-up triggers.",
	})
)

func ObserveJobScheduleDelay(delay time.Duration) {
	jobScheduleDelay.Observe(max(0, delay.Seconds()))
}

func ObserveJobCreation(delay time.Duration) {
	jobScheduleCreation.Observe(max(0, delay.Seconds()))
}

func ObserveJobClaimWait(wait time.Duration) {
	jobClaimWait.Observe(max(0, wait.Seconds()))
}

func RecordJobScheduleDeferred(count int) {
	if count > 0 {
		jobScheduleDeferred.Add(float64(count))
	}
}

func RecordJobQuotaSkipped(count int) {
	if count > 0 {
		jobQuotaSkipped.Add(float64(count))
	}
}
