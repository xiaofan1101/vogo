package monitor

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/test/pgtest"
)

type monitorRangeOutputs struct {
	Summary model.MonitorOverviewSummary
	Trend   []model.MonitorRequestTrendItem
	Modules []model.MonitorModuleItem
	Slow    []model.MonitorSlowRouteItem
}

func collectMonitorRange(t *testing.T, ctx context.Context, rangeName string) monitorRangeOutputs {
	t.Helper()
	input := &model.MonitorRangeInput{Range: rangeName}
	overview, err := Default().Overview(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	trend, err := Default().RequestTrend(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	modules, err := Default().RequestModules(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	slow, err := Default().SlowRoutes(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	summary := overview.Summary
	summary.OnlineAdminCount, summary.TelemetryDropped = 0, 0
	return monitorRangeOutputs{Summary: summary, Trend: trend.Items, Modules: modules.Items, Slow: slow.Items}
}

// 30 天档读按天汇总过的整天、其余时段（最早那天不满一天的部分、今天、还没汇总的日子）读一分钟聚合桶：汇总前后概览、请求趋势、
// 模块排行和慢接口的结果完全一样。汇总只算已结束超过 1 小时的整天，没有请求的日子也写一行合计；重复汇总不重算。
func TestMonitorRequestDailySummaryMatchesMinuteBucketsPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	now := time.Now().UTC()
	day := func(n int) time.Time { return now.Truncate(monitorDay).Add(-time.Duration(n) * monitorDay) }
	since := now.Add(-30 * monitorDay)
	insertObservabilityBuckets(t, tenant, []observabilityBucket{
		{day(3).Add(10 * time.Hour), "GET", "/admin/a/list", "2xx", 10, 0, 0, 100, 20, "[10,0,0,0,0,0,0,0,0,0]"},
		{day(3).Add(11 * time.Hour), "POST", "/admin/b/save", "5xx", 4, 4, 4, 8000, 3000, "[0,0,0,0,0,0,0,4,0,0]"},
		{day(3).Add(12 * time.Hour), "GET", "/admin/a/list", "2xx", 2, 0, 0, 30, 25, "[0,2,0,0,0,0,0,0,0,0]"},
		{day(5).Add(time.Hour), "GET", "/admin/a/list", "2xx", 6, 1, 0, 60, 40, "[0,6,0,0,0,0,0,0,0,0]"},
		{since.Add(time.Minute).Truncate(time.Minute).Add(time.Minute), "GET", "/admin/c/head", "2xx", 7, 0, 0, 70, 10, "[7,0,0,0,0,0,0,0,0,0]"},
		{now.Add(-10 * time.Minute).Truncate(time.Minute), "GET", "/admin/a/list", "4xx", 3, 3, 0, 30, 10, "[3,0,0,0,0,0,0,0,0,0]"},
		{now.Add(-31 * monitorDay), "GET", "/admin/a/list", "2xx", 1000, 0, 0, 1000, 1, "[1000,0,0,0,0,0,0,0,0,0]"},
	})
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.monitor_request_daily WHERE tenant_id=$1", tenant); err != nil {
			t.Errorf("cleanup daily summary: %v", err)
		}
	})
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant})
	before := collectMonitorRange(t, ctx, "30d")
	if before.Summary.RequestCount != 32 {
		t.Fatalf("the 30-day range must hold the in-range buckets only, got %+v", before.Summary)
	}

	refresh := func() {
		t.Helper()
		if err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
			return RefreshRequestDailyTx(ctx, tx, tenant, now, 30)
		}); err != nil {
			t.Fatal(err)
		}
	}
	refresh()
	var totals []struct {
		StatDate     string `json:"stat_date"`
		RequestCount int64  `json:"request_count"`
	}
	if err := g.DB().Ctx(ctx).Raw(`SELECT to_char(stat_date, 'YYYY-MM-DD') AS stat_date, request_count FROM shared.monitor_request_daily
		WHERE tenant_id = $1 AND route = '' ORDER BY stat_date`, tenant).Scan(&totals); err != nil {
		t.Fatal(err)
	}
	first, latest := monitorDailyWindow(now, 30)
	if want := int(latest.Sub(first)/monitorDay) + 1; len(totals) != want || totals[0].StatDate != first.Format(monitorDateLayout) {
		t.Fatalf("every finished day of the window needs a total row, got %d rows from %v, want %d from %s", len(totals), totals, want, first.Format(monitorDateLayout))
	}
	byDay := map[string]int64{}
	for _, row := range totals {
		byDay[row.StatDate] = row.RequestCount
	}
	if byDay[day(3).Format(monitorDateLayout)] != 16 || byDay[day(4).Format(monitorDateLayout)] != 0 {
		t.Fatalf("day totals = %v, want 16 requests three days ago and a zero row four days ago", byDay)
	}

	after := collectMonitorRange(t, ctx, "30d")
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("reading the daily summary must give the same results as the minute buckets:\nbefore %+v\nafter  %+v", before, after)
	}
	// 中间有一天没汇总（汇总失败、还没补算）：它和更早的日子读一分钟聚合桶，结果不变。
	if _, err := g.DB().Exec(ctx, `DELETE FROM shared.monitor_request_daily WHERE tenant_id = $1 AND stat_date = $2::date`,
		tenant, day(4).Format(monitorDateLayout)); err != nil {
		t.Fatal(err)
	}
	if gap := collectMonitorRange(t, ctx, "30d"); !reflect.DeepEqual(before, gap) {
		t.Fatalf("a gap in the summary must fall back to the minute buckets:\nbefore %+v\ngap    %+v", before, gap)
	}
	refresh()
	// 已汇总的日子不重算：改动汇总行后再刷新，汇总行保持原样。
	if _, err := g.DB().Exec(ctx, `UPDATE shared.monitor_request_daily SET request_count = 99 WHERE tenant_id = $1 AND route = '' AND stat_date = $2::date`,
		tenant, day(4).Format(monitorDateLayout)); err != nil {
		t.Fatal(err)
	}
	refresh()
	if value, err := g.DB().GetValue(ctx, `SELECT request_count FROM shared.monitor_request_daily WHERE tenant_id = $1 AND route = '' AND stat_date = $2::date`,
		tenant, day(4).Format(monitorDateLayout)); err != nil || value.Int64() != 99 {
		t.Fatalf("a summarized day must not be recomputed, got %v err=%v", value, err)
	}
	// 其余档位不读按天汇总。
	if got := collectMonitorRange(t, ctx, "7d"); got.Summary.RequestCount != 25 {
		t.Fatalf("the 7-day range reads the minute buckets, got %+v", got.Summary)
	}
}
