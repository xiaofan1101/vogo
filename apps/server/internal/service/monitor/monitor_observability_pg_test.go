package monitor

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/entity"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// observabilityBucket 是一行请求遥测桶：某一分钟里一个接口、一类状态码的请求数和耗时分布（各档请求数）。
type observabilityBucket struct {
	at                                        time.Time
	method, route, statusClass                string
	requests, errors, slow, durationSum, peak int64
	histogram                                 string
}

func insertObservabilityBuckets(t *testing.T, tenant string, buckets []observabilityBucket) {
	t.Helper()
	ctx := context.Background()
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.monitor_request_bucket WHERE tenant_id=$1", tenant); err != nil {
			t.Errorf("cleanup request buckets: %v", err)
		}
	})
	for _, bucket := range buckets {
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.monitor_request_bucket
			(id, tenant_id, bucket_at, method, route, status_class, request_count, error_count, slow_count, duration_sum_ms, duration_max_ms, duration_buckets)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12::jsonb)`,
			snowflake.GenID(), tenant, bucket.at, bucket.method, bucket.route, bucket.statusClass,
			bucket.requests, bucket.errors, bucket.slow, bucket.durationSum, bucket.peak, bucket.histogram); err != nil {
			t.Fatal(err)
		}
	}
}

func sameFloat(got, want float64) bool { return math.Abs(got-want) < 1e-9 }

// 监控总览、请求趋势、模块排行、慢接口排行和 P95 告警指标按时间范围汇总请求遥测：请求数、错误率、平均耗时按范围内各行相加，
// P95 按各行耗时分布逐档相加后的分布算；趋势每个时间点只算落在这一点里的行，没有数据的点不返回；范围外的行不算。
// 防的是改了汇总的写法（逐点按范围聚合、耗时分布逐档相加）后，点和行对错、分布错档或把范围外的数据算进来。
func TestMonitorObservabilitySummarizesRequestBucketsPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	now := time.Now().UTC()
	recent := now.Add(-30 * time.Minute).Truncate(time.Minute)
	earlier := now.Add(-150 * time.Minute).Truncate(time.Minute)
	insertObservabilityBuckets(t, tenant, []observabilityBucket{
		// 30 分钟前：/admin/a 10 个都在第 1 档（≤10ms），/admin/b 10 个都在第 8 档（≤2500ms）且全部出错、全部慢。
		{recent, "GET", "/admin/a/list", "2xx", 10, 0, 0, 100, 20, "[10,0,0,0,0,0,0,0,0,0]"},
		{recent, "POST", "/admin/b/save", "5xx", 10, 10, 10, 20000, 3000, "[0,0,0,0,0,0,0,10,0,0]"},
		// 150 分钟前：/admin/a 5 个在第 2 档（≤25ms）。
		{earlier, "GET", "/admin/a/list", "2xx", 5, 0, 0, 50, 20, "[0,5,0,0,0,0,0,0,0,0]"},
		// 25 小时前：不在 24 小时范围内。
		{now.Add(-25 * time.Hour), "GET", "/admin/a/list", "2xx", 1000, 1000, 1000, 9000000, 9000, "[0,0,0,0,0,0,0,0,0,1000]"},
	})
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant})
	rangeInput := &model.MonitorRangeInput{Range: "24h"}

	overview, err := Default().Overview(ctx, rangeInput)
	if err != nil {
		t.Fatal(err)
	}
	// 25 个请求，10 个出错；合起来的分布 [10,5,0,0,0,0,0,10,0,0]，第 24 个（25 × 0.95 向上取整）落在第 8 档。
	if summary := overview.Summary; summary.RequestCount != 25 || summary.SlowCount != 10 || !sameFloat(summary.ErrorRate, 40) || summary.P95Ms != 2500 {
		t.Fatalf("overview summary = %+v, want 25 requests, 10 slow, 40%% errors, p95 2500", summary)
	}

	trend, err := Default().RequestTrend(ctx, rangeInput)
	if err != nil {
		t.Fatal(err)
	}
	if len(trend.Items) != 2 {
		t.Fatalf("trend points = %+v, want the two hours that have requests", trend.Items)
	}
	first, second := trend.Items[0], trend.Items[1]
	if first.At != earlier.Truncate(time.Hour).Format(time.RFC3339) || first.RequestCount != 5 || first.ErrorCount != 0 ||
		!sameFloat(first.AverageMs, 10) || first.P95Ms != 25 {
		t.Fatalf("earlier point = %+v, want 5 requests at %s with p95 25", first, earlier.Truncate(time.Hour).Format(time.RFC3339))
	}
	if second.At != recent.Truncate(time.Hour).Format(time.RFC3339) || second.RequestCount != 20 || second.ErrorCount != 10 ||
		!sameFloat(second.ErrorRate, 50) || !sameFloat(second.AverageMs, 1005) || second.P95Ms != 2500 {
		t.Fatalf("recent point = %+v, want 20 requests at %s with 10 errors and p95 2500", second, recent.Truncate(time.Hour).Format(time.RFC3339))
	}

	modules, err := Default().RequestModules(ctx, rangeInput)
	if err != nil {
		t.Fatal(err)
	}
	if len(modules.Items) != 2 || modules.Items[0].Module != "a" || modules.Items[0].RequestCount != 15 || modules.Items[0].P95Ms != 25 ||
		modules.Items[1].Module != "b" || modules.Items[1].RequestCount != 10 || !sameFloat(modules.Items[1].ErrorRate, 100) || modules.Items[1].P95Ms != 2500 {
		t.Fatalf("modules = %+v, want a (15 requests, p95 25) before b (10 requests, all errors, p95 2500)", modules.Items)
	}

	routes, err := Default().SlowRoutes(ctx, rangeInput)
	if err != nil {
		t.Fatal(err)
	}
	if len(routes.Items) != 2 || routes.Items[0].Route != "/admin/b/save" || routes.Items[0].SlowCount != 10 || routes.Items[0].MaximumMs != 3000 ||
		routes.Items[0].P95Ms != 2500 || routes.Items[1].Route != "/admin/a/list" || routes.Items[1].RequestCount != 15 || routes.Items[1].P95Ms != 25 {
		t.Fatalf("slow routes = %+v, want /admin/b/save (10 slow, p95 2500) before /admin/a/list (15 requests, p95 25)", routes.Items)
	}

	// P95 告警只看规则窗口（60 分钟）里的行：只有 30 分钟前那两行。
	err = tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		value, available, err := monitorAlertMetricValueTx(ctx, tx, entity.MonitorAlertRule{TenantId: tenant, Metric: "request.p95_ms", WindowMinutes: 60}, now)
		if err != nil {
			return err
		}
		if !available || value != 2500 {
			return fmt.Errorf("p95 alert metric = %v (available %v), want 2500 from the window's buckets", value, available)
		}
		value, available, err = monitorAlertMetricValueTx(ctx, tx, entity.MonitorAlertRule{TenantId: tenant, Metric: "request.p95_ms", WindowMinutes: 10}, now)
		if err != nil {
			return err
		}
		if available || value != 0 {
			return fmt.Errorf("p95 alert metric over an empty window = %v (available %v), want no data", value, available)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
