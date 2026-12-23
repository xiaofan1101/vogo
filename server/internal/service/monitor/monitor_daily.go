package monitor

import (
	"context"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/trendrange"
)

// 请求统计按天汇总（monitor_request_daily）：「统计汇总刷新」任务每小时把已结束超过 monitorDailySettle 的 UTC 日子从
// 一分钟聚合桶汇总一份。30 天档的请求分析读汇总过的整天，其余时段（首尾不满一天的部分、还没汇总的日子）照旧读一分钟
// 聚合桶，结果和全读一分钟聚合桶一样。1000 万档大租户 30 天的请求趋势、慢接口原来要聚合几十万个一分钟桶。
const (
	// monitorDailySettle 是一天结束后等多久再汇总：遥测每 10 秒写一次，写失败的桶会重试，留出时间让迟到的桶写完。
	monitorDailySettle = time.Hour
	// monitorDailyFullDays 是 30 天档最多用到的整天数（起点不在零点，最早的一天不满一天，读一分钟聚合桶）。
	monitorDailyFullDays = 29
	monitorDay           = 24 * time.Hour
	monitorDateLayout    = "2006-01-02"
)

// RefreshRequestDailyTx 补算这个租户还没汇总的日子：最近 monitorDailyFullDays 个整天里已结束超过 monitorDailySettle 的，
// 跳过开始时间早于一分钟聚合桶保留期的（那一天的桶已开始被删，汇总不全）。每个汇总过的日子写一行合计（没有请求时各项为 0），
// 读取时按合计行认出这一天已经汇总。已汇总的日子不再重算。
func RefreshRequestDailyTx(ctx context.Context, tx gdb.TX, tenantID string, now time.Time, retentionDays int) error {
	first, latest := monitorDailyWindow(now, retentionDays)
	if latest.Before(first) {
		return nil
	}
	done, err := summarizedRequestDaysTx(ctx, tx, tenantID, first, latest.Add(monitorDay))
	if err != nil {
		return err
	}
	for day := first; !day.After(latest); day = day.Add(monitorDay) {
		if done[day.Format(monitorDateLayout)] {
			continue
		}
		if _, err := tx.Ctx(ctx).Exec(requestDailyInsertSQL(), tenantID, day.Format(monitorDateLayout), day, day.Add(monitorDay)); err != nil {
			return err
		}
	}
	return nil
}

// monitorDailyWindow 返回要汇总的第一天和最后一天（UTC 零点）。
func monitorDailyWindow(now time.Time, retentionDays int) (time.Time, time.Time) {
	now = now.UTC()
	latest := now.Add(-monitorDailySettle).Truncate(monitorDay).Add(-monitorDay)
	first := now.Truncate(monitorDay).Add(-monitorDailyFullDays * monitorDay)
	if cutoff := now.Add(-time.Duration(retentionDays) * monitorDay); first.Before(cutoff) {
		first = ceilMonitorDay(cutoff)
	}
	return first, latest
}

func ceilMonitorDay(at time.Time) time.Time {
	day := at.UTC().Truncate(monitorDay)
	if day.Before(at) {
		day = day.Add(monitorDay)
	}
	return day
}

// summarizedRequestDaysTx 返回 [from, to) 里已经汇总的日子（按合计行认）。
func summarizedRequestDaysTx(ctx context.Context, tx gdb.TX, tenantID string, from, to time.Time) (map[string]bool, error) {
	var rows []struct {
		StatDate string `json:"stat_date"`
	}
	if err := tx.Ctx(ctx).Raw(`SELECT to_char(stat_date, 'YYYY-MM-DD') AS stat_date FROM monitor_request_daily
		WHERE tenant_id = $1 AND stat_date >= $2::date AND stat_date < $3::date AND route = ''`,
		tenantID, from.Format(monitorDateLayout), to.Format(monitorDateLayout)).Scan(&rows); err != nil {
		return nil, err
	}
	done := make(map[string]bool, len(rows))
	for _, row := range rows {
		done[row.StatDate] = true
	}
	return done, nil
}

// requestDailyInsertSQL 把一天（$3 到 $4）的一分钟聚合桶按方法、路由、状态类别汇总，再加一行这一天的合计。
func requestDailyInsertSQL() string {
	histogram := telemetryHistogramSQL("duration_buckets")
	return `
		INSERT INTO monitor_request_daily
			(tenant_id, stat_date, method, route, status_class, request_count, error_count, slow_count,
			 duration_sum_ms, duration_max_ms, duration_buckets)
		SELECT $1::varchar, $2::date, method, route, status_class, SUM(request_count), SUM(error_count), SUM(slow_count),
		       SUM(duration_sum_ms), MAX(duration_max_ms), ` + histogram + `
		  FROM monitor_request_bucket
		 WHERE tenant_id = $1 AND bucket_at >= $3 AND bucket_at < $4
		 GROUP BY method, route, status_class
		UNION ALL
		SELECT $1::varchar, $2::date, '', '', '', COALESCE(SUM(request_count), 0), COALESCE(SUM(error_count), 0), COALESCE(SUM(slow_count), 0),
		       COALESCE(SUM(duration_sum_ms), 0), COALESCE(MAX(duration_max_ms), 0), ` + histogram + `
		  FROM monitor_request_bucket
		 WHERE tenant_id = $1 AND bucket_at >= $3 AND bucket_at < $4
		ON CONFLICT (tenant_id, stat_date, method, route, status_class) DO NOTHING`
}

// monitorRequestSource 是一次请求分析要读的数据：[dayFrom, dayTo) 的日子读按天汇总，[lo1, hi1)、[lo2, hi2) 读一分钟聚合桶。
// 汇总只用截至最近一个汇总日的一段连续的日子（汇总任务每小时补算，正常就是从最早那天到昨天或前天一整段）；更早的、中间漏掉的
// 日子照旧读一分钟聚合桶。固定成前后两段时段，规划器按 bucket_at 的索引分别取两段；按时段数组逐段连接时，它估不出每段多大，
// 会把这个租户的一分钟聚合桶整表扫一遍再逐行比时段（1000 万档大租户 100 万行，约 470 毫秒）。
type monitorRequestSource struct {
	dayFrom, dayTo     string
	lo1, hi1, lo2, hi2 time.Time
}

// loadMonitorRequestSourceTx 只在 30 天档用按天汇总；其余档位的点间隔不到一天，全读一分钟聚合桶。
func loadMonitorRequestSourceTx(ctx context.Context, tx gdb.TX, tenantID string, spec trendrange.Range) (monitorRequestSource, error) {
	firstDay, endDay := ceilMonitorDay(spec.Since), spec.Until.UTC().Truncate(monitorDay)
	source := monitorRequestSource{lo1: spec.Since, hi1: spec.Until, lo2: spec.Until, hi2: spec.Until}
	source.dayFrom, source.dayTo = firstDay.Format(monitorDateLayout), firstDay.Format(monitorDateLayout)
	if spec.Name != "30d" || !firstDay.Before(endDay) {
		return source, nil
	}
	done, err := summarizedRequestDaysTx(ctx, tx, tenantID, firstDay, endDay)
	if err != nil {
		return monitorRequestSource{}, err
	}
	blockEnd := endDay
	for !done[blockEnd.Add(-monitorDay).Format(monitorDateLayout)] && blockEnd.After(firstDay) {
		blockEnd = blockEnd.Add(-monitorDay)
	}
	blockStart := blockEnd
	for blockStart.After(firstDay) && done[blockStart.Add(-monitorDay).Format(monitorDateLayout)] {
		blockStart = blockStart.Add(-monitorDay)
	}
	if !blockStart.Before(blockEnd) {
		return source, nil
	}
	source.dayFrom, source.dayTo = blockStart.Format(monitorDateLayout), blockEnd.Format(monitorDateLayout)
	source.lo1, source.hi1, source.lo2, source.hi2 = spec.Since, blockStart, blockEnd, spec.Until
	return source, nil
}

func (s monitorRequestSource) summarized() bool {
	return s.dayFrom < s.dayTo
}

// sql 是请求统计的数据来源（作 FROM 子查询或 CTE 用），列和一分钟聚合桶一样，at 是所在时段的开始。没有汇总过的日子时
// 就是按时段读一分钟聚合桶（数据库把子查询展开，计划和直接查一分钟聚合桶一样）；有时汇总过的日子读按天汇总的明细行
// （不含合计行），前后两段时段读一分钟聚合桶。两种写法用 args 配套的参数。
func (s monitorRequestSource) sql() string {
	if !s.summarized() {
		return monitorMinuteSourceSQL
	}
	return monitorMixedSourceSQL
}

func (s monitorRequestSource) args(tenantID string) []any {
	if !s.summarized() {
		return []any{tenantID, s.lo1, s.hi1}
	}
	return []any{tenantID, s.dayFrom, s.dayTo, s.lo1, s.hi1, s.lo2, s.hi2}
}

var monitorMinuteSourceSQL = fmt.Sprintf(`(
	SELECT bucket_at AS at, %[1]s
	  FROM monitor_request_bucket
	 WHERE tenant_id = $1 AND bucket_at >= $2 AND bucket_at < $3
)`, monitorRequestSourceColumns)

var monitorMixedSourceSQL = fmt.Sprintf(`(
	SELECT d.stat_date::timestamp AT TIME ZONE 'UTC' AS at, %[1]s
	  FROM monitor_request_daily d
	 WHERE d.tenant_id = $1 AND d.stat_date >= $2::date AND d.stat_date < $3::date AND d.route <> ''
	UNION ALL
	SELECT bucket_at AS at, %[1]s
	  FROM monitor_request_bucket
	 WHERE tenant_id = $1 AND ((bucket_at >= $4 AND bucket_at < $5) OR (bucket_at >= $6 AND bucket_at < $7))
)`, monitorRequestSourceColumns)

const monitorRequestSourceColumns = "method, route, status_class, request_count, error_count, slow_count, duration_sum_ms, duration_max_ms, duration_buckets"
