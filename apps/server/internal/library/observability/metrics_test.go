package observability

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"vogo/internal/library/envelope"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"go.opentelemetry.io/otel/sdk/resource"
)

var (
	testMetricsOnce     sync.Once
	testMetricsRegistry *prometheus.Registry
	testMetricsErr      error
)

// installTestMetrics 把框架指标接到测试用的 Registry 上。框架指标只能初始化一次，整个测试进程共用。
func installTestMetrics(t *testing.T) *prometheus.Registry {
	t.Helper()
	testMetricsOnce.Do(func() {
		registry, provider, err := newMetricsRegistry(resource.Empty())
		if err == nil {
			err = provider.install()
		}
		testMetricsRegistry, testMetricsErr = registry, err
	})
	if testMetricsErr != nil {
		t.Fatal(testMetricsErr)
	}
	return testMetricsRegistry
}

// startTestServer 启动一个随机端口的 GoFrame Server：一个带参数的路由、静态文件目录，
// 以及仿照门户回退的 404 处理（未匹配的路径返回入口页）。
func startTestServer(t *testing.T, register func(s *ghttp.Server)) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "app.js"), []byte("console.info(1)"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := g.Server("observability-test-" + guid.S())
	s.SetAddr("127.0.0.1:0")
	s.SetDumpRouterMap(false)
	s.SetServerRoot(root)
	s.BindStatusHandler(http.StatusNotFound, func(r *ghttp.Request) {
		r.Response.ClearBuffer()
		r.Response.WriteStatus(http.StatusOK, "<html>portal</html>")
	})
	register(s)
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Shutdown() })
	return "127.0.0.1:" + strconv.Itoa(s.GetListenedPort())
}

func sendRequest(t *testing.T, method, url string, header http.Header) *http.Response {
	t.Helper()
	request, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	for key, values := range header {
		request.Header[key] = values
	}
	if host := header.Get("Host"); host != "" {
		request.Host = host
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	if _, err = io.Copy(io.Discard, response.Body); err != nil {
		t.Fatal(err)
	}
	return response
}

// serverSeries 返回端口为 port 的 GoFrame HTTP Server 指标序列，每个序列以标签串表示。
func serverSeries(t *testing.T, registry *prometheus.Registry, port string) map[string][]map[string]string {
	t.Helper()
	families, err := registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	result := map[string][]map[string]string{}
	for _, family := range families {
		if !strings.HasPrefix(family.GetName(), "http_server_") {
			continue
		}
		for _, metric := range family.GetMetric() {
			labels := labelMap(metric)
			if labels["server_port"] == port && labels["otel_scope_name"] == ghttpServerInstrument {
				result[family.GetName()] = append(result[family.GetName()], labels)
			}
		}
	}
	return result
}

func labelMap(metric *dto.Metric) map[string]string {
	labels := map[string]string{}
	for _, pair := range metric.GetLabel() {
		labels[pair.GetName()] = pair.GetValue()
	}
	return labels
}

// 扫描器会请求大量随机路径、伪造 Host 和方法名。GoFrame 对没有匹配路由的请求把原始路径写进 http.route、
// 把 Host 写进 server.address，不改写时每个随机值都是一个新序列，内存和 Prometheus 存储无限增长。
func TestRandomPathsHostsAndMethodsDoNotCreateNewSeries(t *testing.T) {
	registry := installTestMetrics(t)
	address := startTestServer(t, func(s *ghttp.Server) {
		s.BindHandler("GET:/api/items/{id}", func(r *ghttp.Request) { r.Response.Write("ok") })
	})
	_, port, _ := net.SplitHostPort(address)
	const requestsPerKind = 60

	for i := 0; i < requestsPerKind; i++ {
		unique := guid.S()
		sendRequest(t, http.MethodGet, fmt.Sprintf("http://%s/scan/%s?token=%s", address, unique, unique), http.Header{"Host": {unique + ".example.com"}})
		sendRequest(t, "M"+strconv.Itoa(i), fmt.Sprintf("http://%s/api/items/%d", address, i), nil)
		sendRequest(t, http.MethodGet, fmt.Sprintf("http://%s/api/items/%d", address, i), nil)
		sendRequest(t, http.MethodGet, fmt.Sprintf("http://%s/missing-%s.js", address, unique), nil)
	}
	sendRequest(t, http.MethodGet, "http://"+address+"/app.js", nil)

	series := serverSeries(t, registry, port)
	totals := series["http_server_request_total"]
	if len(totals) == 0 {
		t.Fatalf("没有采集到 http_server_request_total，现有序列: %v", series)
	}
	routes := map[string]bool{}
	for name, list := range series {
		// 路由（3 种）× 方法（2 种）× 状态码，远小于请求数；不改写时至少有 requestsPerKind 个序列。
		if len(list) > 8 {
			t.Errorf("%s 有 %d 个序列，随机路径、Host 或方法名产生了新序列: %v", name, len(list), list)
		}
		for _, labels := range list {
			if _, ok := labels["server_address"]; ok {
				t.Errorf("%s 不应带 server_address 标签: %v", name, labels)
			}
			if method, ok := labels["http_request_method"]; ok && method != http.MethodGet && method != methodOther {
				t.Errorf("%s 的方法标签 %q 未归并为 %s", name, method, methodOther)
			}
			if route, ok := labels["http_route"]; ok {
				routes[route] = true
			}
		}
	}
	for _, want := range []string{"/api/items/{id}", routeUnmatched, routeStatic} {
		if !routes[want] {
			t.Errorf("http_route 缺少 %q，实际 %v", want, routes)
		}
	}
	if len(routes) != 3 {
		t.Errorf("http_route 只应有注册路由、%s、%s，实际 %v", routeUnmatched, routeStatic, routes)
	}
}

func TestMetricsEndpointRequiresTheBearerToken(t *testing.T) {
	url := serveTestMetrics(t, validMetricsToken)

	for name, tc := range map[string]struct {
		authorization string
		want          int
	}{
		"没有令牌":         {want: http.StatusUnauthorized},
		"令牌错误":         {authorization: "Bearer " + strings.Repeat("x", len(validMetricsToken)), want: http.StatusUnauthorized},
		"不是 Bearer 方案": {authorization: "Basic " + validMetricsToken, want: http.StatusUnauthorized},
		"令牌前缀":         {authorization: "Bearer " + validMetricsToken[:16], want: http.StatusUnauthorized},
		"令牌正确":         {authorization: "Bearer " + validMetricsToken, want: http.StatusOK},
	} {
		t.Run(name, func(t *testing.T) {
			header := http.Header{}
			if tc.authorization != "" {
				header.Set("Authorization", tc.authorization)
			}
			if got := sendRequest(t, http.MethodGet, url, header).StatusCode; got != tc.want {
				t.Fatalf("status = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestMetricsEndpointServesPrometheusTextOnlyAtMetricsPath(t *testing.T) {
	url := serveTestMetrics(t, "")

	response, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || !strings.Contains(string(body), "go_goroutines") {
		t.Fatalf("GET /metrics = %d, body 缺少 go_goroutines:\n%.300s", response.StatusCode, body)
	}
	other := strings.TrimSuffix(url, metricsPath) + "/debug/pprof/"
	if got := sendRequest(t, http.MethodGet, other, nil).StatusCode; got != http.StatusNotFound {
		t.Fatalf("GET /debug/pprof/ = %d, want 404", got)
	}
	if got := sendRequest(t, http.MethodPost, url, nil).StatusCode; got != http.StatusMethodNotAllowed {
		t.Fatalf("POST /metrics = %d, want 405", got)
	}
}

// serveTestMetrics 在随机端口上提供与生产相同的 Registry（Go 运行时、进程指标），返回 /metrics 的地址。
func serveTestMetrics(t *testing.T, token string) string {
	t.Helper()
	registry, provider, err := newMetricsRegistry(resource.Empty())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	digest := tokenDigest(token)
	server := serveMetrics(context.Background(), listener, func() *[sha256.Size]byte { return digest }, registry)
	t.Cleanup(func() { _ = server.Close() })
	return "http://" + listener.Addr().String() + metricsPath
}

// 失败轮只保留实际检查过的步骤，最后成功时间不随失败推进。
func TestEncryptionProbeMetrics(t *testing.T) {
	registry := installTestMetrics(t)
	t.Cleanup(func() { probeOK.Reset(); probeLastSuccess.Set(0) })
	at := time.Unix(1797580800, 0)
	RecordEncryptionProbe(envelope.ProbeResult{Status: envelope.ProbeOK, At: at})
	RecordEncryptionProbe(envelope.ProbeResult{Status: envelope.ProbeFail, At: at.Add(time.Minute), Check: "wrap", Reason: "key_file_missing", Ref: "sensitive"})
	families, err := registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	steps := map[string]float64{}
	var last float64
	for _, family := range families {
		for _, metric := range family.Metric {
			switch family.GetName() {
			case "vogo_encryption_probe_ok":
				if len(metric.Label) != 1 || metric.Label[0].GetName() != "check" {
					t.Fatal("unexpected probe labels")
				}
				steps[metric.Label[0].GetValue()] = metric.GetGauge().GetValue()
			case "vogo_encryption_probe_last_success_timestamp_seconds":
				if len(metric.Label) != 0 {
					t.Fatal("unexpected success labels")
				}
				last = metric.GetGauge().GetValue()
			}
		}
	}
	if value, ok := steps["wrap"]; !ok || value != 0 || steps["config"] != 1 || len(steps) != 2 || last != float64(at.Unix()) {
		t.Fatalf("probe steps %v, last successful time %v", steps, last)
	}
}

func TestJobSchedulerMetricsCountAttemptsWithoutTenantLabels(t *testing.T) {
	registry := installTestMetrics(t)
	snapshot := func() map[string]float64 {
		t.Helper()
		families, err := registry.Gather()
		if err != nil {
			t.Fatal(err)
		}
		values := map[string]float64{}
		for _, family := range families {
			name := family.GetName()
			if !strings.HasPrefix(name, "vogo_job_scheduler_") {
				continue
			}
			for _, metric := range family.Metric {
				if len(metric.Label) > 0 {
					t.Fatalf("调度指标意外包含动态标签: %s", name)
				}
				if metric.Histogram != nil {
					values[name] = metric.GetHistogram().GetSampleSum()
				} else {
					values[name] = metric.GetCounter().GetValue()
				}
			}
		}
		return values
	}
	before := snapshot()
	ObserveJobScheduleDelay(1500 * time.Millisecond)
	ObserveJobScheduleDelay(-time.Second)
	RecordJobScheduleDeferred(3)
	RecordJobQuotaSkipped(2)
	ObserveJobCreation(2 * time.Second)
	ObserveJobClaimWait(3 * time.Second)
	ObserveJobClaimWait(-time.Second)
	after := snapshot()
	for name, want := range map[string]float64{"vogo_job_scheduler_delay_seconds": 1.5, "vogo_job_scheduler_creation_seconds": 2, "vogo_job_scheduler_claim_wait_seconds": 3, "vogo_job_scheduler_deferred_total": 3, "vogo_job_scheduler_quota_skipped_total": 2} {
		if got := after[name] - before[name]; got != want {
			t.Fatalf("%s: got %v want %v", name, got, want)
		}
	}
}
