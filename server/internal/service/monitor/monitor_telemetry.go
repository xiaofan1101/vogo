package monitor

import (
	"cmp"
	"context"
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"

	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/utility/snowflake"
)

var telemetryDurationUpperBounds = []int64{10, 25, 50, 100, 250, 500, 1000, 2500, 5000, math.MaxInt64}

var (
	telemetryNumericSegment = regexp.MustCompile(`^[0-9]+$`)
	telemetryUUIDSegment    = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	telemetryOpaqueSegment  = regexp.MustCompile(`(?i)^[0-9a-hjkmnp-tv-z]{20,32}$`)
)

const (
	telemetryQueueCapacity = 4096
	telemetryFlushInterval = 10 * time.Second
	telemetrySlowThreshold = 1000 * time.Millisecond
	// telemetryRetryCapacity 是写入失败后等待重试的聚合桶上限，超出部分丢弃，避免内存随失败持续增长。
	telemetryRetryCapacity = 20000
	// telemetryRouteMaxLength 与 monitor_request_bucket.route 字段长度一致。
	telemetryRouteMaxLength = 255
	// telemetryUnmatchedRoute 汇总所有没有匹配到接口的请求。
	telemetryUnmatchedRoute = "/unmatched"
)

var telemetryMethods = map[string]bool{
	"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true, "HEAD": true, "OPTIONS": true,
}

type telemetryObservation struct {
	TenantID string
	Method   string
	Route    string
	Status   int
	Duration time.Duration
	At       time.Time
}

type telemetryBucketKey struct {
	TenantID    string
	BucketAt    time.Time
	Method      string
	Route       string
	StatusClass string
}

type telemetryBucket struct {
	RequestCount  int64
	ErrorCount    int64
	SlowCount     int64
	DurationSumMs int64
	DurationMaxMs int64
	Histogram     []int64
}

type MonitorTelemetryService struct {
	queue     chan telemetryObservation
	startOnce sync.Once
	dropped   atomic.Uint64
}

var monitorTelemetryService = &MonitorTelemetryService{queue: make(chan telemetryObservation, telemetryQueueCapacity)}

func DefaultTelemetry() *MonitorTelemetryService { return monitorTelemetryService }

func (s *MonitorTelemetryService) Start(ctx context.Context) {
	s.startOnce.Do(func() {
		go s.run(ctx)
	})
}

// Observe 记录一次请求。path 应是匹配到的路由模板；为空表示没有匹配到接口，统一记为 telemetryUnmatchedRoute。
func (s *MonitorTelemetryService) Observe(tenantID, method, path string, status int, duration time.Duration) {
	route := telemetryUnmatchedRoute
	if path != "" {
		normalized, ok := normalizeTelemetryRoute(path)
		if !ok {
			return
		}
		route = truncateTelemetryRoute(normalized)
	}
	if strings.TrimSpace(tenantID) == "" {
		tenantID = "default"
	}
	if status <= 0 {
		status = 200
	}
	observation := telemetryObservation{
		TenantID: tenantID,
		Method:   normalizeTelemetryMethod(method),
		Route:    route,
		Status:   status,
		Duration: duration,
		At:       time.Now().UTC(),
	}
	select {
	case s.queue <- observation:
	default:
		s.dropped.Add(1)
	}
}

func normalizeTelemetryMethod(method string) string {
	method = strings.ToUpper(strings.TrimSpace(method))
	if telemetryMethods[method] {
		return method
	}
	return "OTHER"
}

func truncateTelemetryRoute(route string) string {
	runes := []rune(route)
	if len(runes) <= telemetryRouteMaxLength {
		return route
	}
	return string(runes[:telemetryRouteMaxLength])
}

func (s *MonitorTelemetryService) Dropped() uint64 {
	return s.dropped.Load()
}

func (s *MonitorTelemetryService) run(ctx context.Context) {
	ticker := time.NewTicker(telemetryFlushInterval)
	defer ticker.Stop()
	buckets := map[telemetryBucketKey]*telemetryBucket{}
	for {
		select {
		case observation := <-s.queue:
			accumulateTelemetryObservation(buckets, observation)
		case <-ticker.C:
			buckets = flushTelemetryBuckets(gctx.New(), buckets)
		case <-ctx.Done():
			flushTelemetryBuckets(gctx.New(), buckets)
			return
		}
	}
}

func accumulateTelemetryObservation(buckets map[telemetryBucketKey]*telemetryBucket, observation telemetryObservation) {
	bucketAt := observation.At.UTC().Truncate(time.Minute)
	statusClass := telemetryStatusClass(observation.Status)
	key := telemetryBucketKey{
		TenantID: observation.TenantID, BucketAt: bucketAt, Method: observation.Method,
		Route: observation.Route, StatusClass: statusClass,
	}
	bucket := buckets[key]
	if bucket == nil {
		bucket = &telemetryBucket{Histogram: make([]int64, len(telemetryDurationUpperBounds))}
		buckets[key] = bucket
	}
	durationMs := observation.Duration.Milliseconds()
	if durationMs < 0 {
		durationMs = 0
	}
	bucket.RequestCount++
	if observation.Status >= 500 {
		bucket.ErrorCount++
	}
	if observation.Duration >= telemetrySlowThreshold {
		bucket.SlowCount++
	}
	bucket.DurationSumMs += durationMs
	if durationMs > bucket.DurationMaxMs {
		bucket.DurationMaxMs = durationMs
	}
	bucket.Histogram[telemetryHistogramIndex(observation.Duration)]++
}

func flushTelemetryBuckets(ctx context.Context, buckets map[telemetryBucketKey]*telemetryBucket) map[telemetryBucketKey]*telemetryBucket {
	if len(buckets) == 0 {
		return buckets
	}
	byTenant := make(map[string]map[telemetryBucketKey]*telemetryBucket)
	for key, bucket := range buckets {
		if byTenant[key.TenantID] == nil {
			byTenant[key.TenantID] = map[telemetryBucketKey]*telemetryBucket{}
		}
		byTenant[key.TenantID][key] = bucket
	}
	retry := map[telemetryBucketKey]*telemetryBucket{}
	// 租户在维护中时它的聚合桶先留在重试队列里：恢复事务锁着遥测表的行，现在写要等恢复提交，会卡住全部租户的写入。
	inMaintenance, err := tenancy.LoadMaintenanceTenants(ctx)
	if err != nil {
		g.Log().Warningf(ctx, "读取租户维护状态失败，请求遥测下次再写 error=%s", safelog.DiagnosticError(err))
		retainTelemetryRetry(retry, buckets, telemetryRetryCapacity)
		return retry
	}
	for tenantID, tenantBuckets := range byTenant {
		if inMaintenance.Has(tenantID) {
			retainTelemetryRetry(retry, tenantBuckets, telemetryRetryCapacity)
			continue
		}
		err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
			for _, key := range sortedTelemetryKeys(tenantBuckets) {
				bucket := tenantBuckets[key]
				histogram, err := json.Marshal(bucket.Histogram)
				if err != nil {
					return err
				}
				if _, err = tx.ExecContext(ctx, monitorTelemetryUpsertSQL(),
					snowflake.GenID(), key.TenantID, key.BucketAt, key.Method, key.Route, key.StatusClass,
					bucket.RequestCount, bucket.ErrorCount, bucket.SlowCount,
					bucket.DurationSumMs, bucket.DurationMaxMs, string(histogram),
				); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			dropped := retainTelemetryRetry(retry, tenantBuckets, telemetryRetryCapacity)
			g.Log().Errorf(ctx, "写入请求遥测聚合失败 tenant=%s dropped=%d error=%s", tenantID, dropped, safelog.DiagnosticError(err))
		}
	}
	return retry
}

// sortedTelemetryKeys 按唯一键 (bucket_at, method, route, status_class) 排好写入顺序。多个 Server 节点同时写同一分钟的桶时，
// 各事务按同一顺序加行锁，只会排队等待；按 map 的随机顺序写会互相锁住对方要的行，被 PostgreSQL 判定死锁。
func sortedTelemetryKeys(buckets map[telemetryBucketKey]*telemetryBucket) []telemetryBucketKey {
	keys := make([]telemetryBucketKey, 0, len(buckets))
	for key := range buckets {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(left, right telemetryBucketKey) int {
		return cmp.Or(left.BucketAt.Compare(right.BucketAt), cmp.Compare(left.Method, right.Method),
			cmp.Compare(left.Route, right.Route), cmp.Compare(left.StatusClass, right.StatusClass))
	})
	return keys
}

// retainTelemetryRetry 把写入失败的聚合桶放回重试队列，队列最多保留 capacity 个，返回丢弃的数量。
func retainTelemetryRetry(retry, failed map[telemetryBucketKey]*telemetryBucket, capacity int) int {
	dropped := 0
	for key, bucket := range failed {
		if len(retry) >= capacity {
			dropped++
			continue
		}
		retry[key] = bucket
	}
	return dropped
}

func monitorTelemetryUpsertSQL() string {
	return `
		INSERT INTO monitor_request_bucket
			(id, tenant_id, bucket_at, method, route, status_class, request_count, error_count,
			 slow_count, duration_sum_ms, duration_max_ms, duration_buckets, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12::jsonb, NOW(), NOW())
		ON CONFLICT (tenant_id, bucket_at, method, route, status_class)
		DO UPDATE SET
			request_count = monitor_request_bucket.request_count + EXCLUDED.request_count,
			error_count = monitor_request_bucket.error_count + EXCLUDED.error_count,
			slow_count = monitor_request_bucket.slow_count + EXCLUDED.slow_count,
			duration_sum_ms = monitor_request_bucket.duration_sum_ms + EXCLUDED.duration_sum_ms,
			duration_max_ms = GREATEST(monitor_request_bucket.duration_max_ms, EXCLUDED.duration_max_ms),
			duration_buckets = (
				SELECT jsonb_agg((old_bucket.value::bigint + new_bucket.value::bigint) ORDER BY old_bucket.ordinality)
				FROM jsonb_array_elements_text(monitor_request_bucket.duration_buckets) WITH ORDINALITY AS old_bucket(value, ordinality)
				JOIN jsonb_array_elements_text(EXCLUDED.duration_buckets) WITH ORDINALITY AS new_bucket(value, ordinality)
				  ON new_bucket.ordinality = old_bucket.ordinality
			),
			updated_at = NOW()`
}

func telemetryStatusClass(status int) string {
	switch {
	case status >= 500:
		return "5xx"
	case status >= 400:
		return "4xx"
	case status >= 300:
		return "3xx"
	default:
		return "2xx"
	}
}

func telemetryHistogramIndex(duration time.Duration) int {
	durationMs := duration.Milliseconds()
	for index, upperBound := range telemetryDurationUpperBounds {
		if durationMs <= upperBound {
			return index
		}
	}
	return len(telemetryDurationUpperBounds) - 1
}

func telemetryPercentile(histogram []int64, percentile float64) float64 {
	if len(histogram) == 0 || percentile <= 0 {
		return 0
	}
	var total int64
	for _, count := range histogram {
		if count > 0 {
			total += count
		}
	}
	if total == 0 {
		return 0
	}
	rank := int64(math.Ceil(float64(total) * math.Min(percentile, 1)))
	var cumulative int64
	for index, count := range histogram {
		cumulative += count
		if cumulative >= rank {
			if index >= len(telemetryDurationUpperBounds)-1 {
				return float64(telemetryDurationUpperBounds[len(telemetryDurationUpperBounds)-2])
			}
			return float64(telemetryDurationUpperBounds[index])
		}
	}
	return float64(telemetryDurationUpperBounds[len(telemetryDurationUpperBounds)-2])
}

func normalizeTelemetryRoute(path string) (string, bool) {
	path = strings.TrimSpace(strings.SplitN(path, "?", 2)[0])
	path = strings.TrimPrefix(path, "/api/v1")
	if path == "" {
		path = "/"
	}
	// 下载和长连接的耗时取决于文件大小、连接开了多久，不代表接口快慢，按路径末段统一不计（新加的下载、推送接口也自动排除）；
	// 健康检查、监控页和性能诊断页自己的定时刷新也不计，免得它们把请求耗时的统计拉高、误触发告警。
	if strings.HasSuffix(path, "/download") || strings.HasSuffix(path, "/stream") {
		return "", false
	}
	for _, excluded := range []string{"/health", "/admin/monitor", "/admin/profiling", "/admin/agent-manager/profiling"} {
		if path == excluded || strings.HasPrefix(path, excluded+"/") {
			return "", false
		}
	}
	segments := strings.Split(strings.Trim(path, "/"), "/")
	for index, segment := range segments {
		if telemetryNumericSegment.MatchString(segment) || telemetryUUIDSegment.MatchString(segment) || telemetryOpaqueSegment.MatchString(segment) {
			segments[index] = ":id"
		}
	}
	return "/" + strings.Join(segments, "/"), true
}

func compareMonitorAlertValue(value, threshold float64, comparator string) bool {
	switch strings.TrimSpace(comparator) {
	case ">":
		return value > threshold
	case ">=":
		return value >= threshold
	case "<":
		return value < threshold
	case "<=":
		return value <= threshold
	case "=":
		return value == threshold
	case "!=":
		return value != threshold
	default:
		return false
	}
}
