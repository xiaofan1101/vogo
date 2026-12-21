package monitor

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility/viewtime"
)

type monitorRangeSpec struct {
	Name      string
	Since     time.Time
	Until     time.Time
	Interval  string
	MaxPoints int
}

type monitorAggregateRow struct {
	RequestCount int64 `json:"request_count"`
	ErrorCount   int64 `json:"error_count"`
	SlowCount    int64 `json:"slow_count"`
	DurationSum  int64 `json:"duration_sum"`
	DurationMax  int64 `json:"duration_max"`
	// Histogram 是 telemetryHistogramSQL 算出的耗时分布（JSON 数组），用 parseTelemetryHistogram 解析。
	Histogram string `json:"histogram"`
}

func resolveMonitorRange(value string, now time.Time) monitorRangeSpec {
	now = now.UTC()
	spec := monitorRangeSpec{Name: "24h", Since: now.Add(-24 * time.Hour), Until: now, Interval: "1 hour", MaxPoints: 24}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1h":
		spec = monitorRangeSpec{Name: "1h", Since: now.Add(-time.Hour), Until: now, Interval: "5 minutes", MaxPoints: 12}
	case "7d":
		spec = monitorRangeSpec{Name: "7d", Since: now.Add(-7 * 24 * time.Hour), Until: now, Interval: "6 hours", MaxPoints: 28}
	case "30d":
		// 点间隔写成小时：趋势按「起点 + 间隔」逐点推，'1 day' 在有夏令时的时区里会是 23 或 25 小时，和 date_bin 的分段对不上。
		spec = monitorRangeSpec{Name: "30d", Since: now.Add(-30 * 24 * time.Hour), Until: now, Interval: "24 hours", MaxPoints: 30}
	}
	return spec
}

func (s *MonitorService) Overview(ctx context.Context, input *model.MonitorRangeInput) (*model.MonitorOverviewOutput, error) {
	spec := resolveMonitorRange(input.Range, time.Now())
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.MonitorOverviewOutput{
		Range: spec.Name,
		Since: spec.Since.Format(time.RFC3339),
		Until: spec.Until.Format(time.RFC3339),
	}
	if err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		source, err := loadMonitorRequestSourceTx(ctx, tx, tenantId, spec)
		if err != nil {
			return err
		}
		var aggregate monitorAggregateRow
		if err := tx.Ctx(ctx).Raw(`
			SELECT COALESCE(SUM(request_count), 0) AS request_count,
			       COALESCE(SUM(error_count), 0) AS error_count,
			       COALESCE(SUM(slow_count), 0) AS slow_count,
			       COALESCE(SUM(duration_sum_ms), 0) AS duration_sum,
			       COALESCE(MAX(duration_max_ms), 0) AS duration_max,
			       `+telemetryHistogramSQL("duration_buckets")+` AS histogram
			  FROM `+monitorRequestSourceSQL+` AS src`, source.args(tenantId)...).Scan(&aggregate); err != nil {
			return err
		}
		histogram, err := parseTelemetryHistogram(aggregate.Histogram)
		if err != nil {
			return err
		}
		output.Summary.RequestCount = aggregate.RequestCount
		output.Summary.SlowCount = aggregate.SlowCount
		output.Summary.ErrorRate = percentage(aggregate.ErrorCount, aggregate.RequestCount)
		output.Summary.P95Ms = telemetryPercentile(histogram, .95)

		activeMembers, err := dao.TenantMember.Ctx(ctx).TX(tx).
			Where(do.TenantMember{TenantId: tenantId}).
			Where("last_login_at >= ?", spec.Since).Count()
		if err != nil {
			return err
		}
		output.Summary.ActiveMemberCount = int64(activeMembers)
		var operational struct {
			Pending int64 `json:"pending"`
			Firing  int64 `json:"firing"`
		}
		if err = tx.Ctx(ctx).Raw(`
			SELECT
			  (SELECT COUNT(*) FROM job_execution WHERE tenant_id=$1 AND status IN ('queued','dispatching','running','cancelling'))
			  + (SELECT COUNT(*) FROM sys_export_task WHERE tenant_id=$1 AND deleted_at IS NULL AND status IN ('queued','running')) AS pending,
			  (SELECT COUNT(*) FROM monitor_alert_incident WHERE tenant_id=$1 AND status IN ('firing','acknowledged')) AS firing`, tenantId).Scan(&operational); err != nil {
			return err
		}
		output.Summary.PendingTaskCount = operational.Pending
		output.Summary.FiringAlertCount = operational.Firing
		output.Hosts, err = latestMonitorHostSamplesTx(ctx, tx, spec.Until.Add(-monitorHostNodeLookback))
		if err != nil {
			return err
		}
		return nil
	}); err != nil {
		return nil, err
	}
	output.Summary.OnlineAdminCount = s.onlineSvc.OnlineCount(ctx, tenantId)
	output.Summary.TelemetryDropped = s.monitorTelemetrySvc.Dropped()
	return output, nil
}

func (s *MonitorService) RequestTrend(ctx context.Context, input *model.MonitorRangeInput) (*model.MonitorRequestTrendOutput, error) {
	spec := resolveMonitorRange(input.Range, time.Now())
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.MonitorRequestTrendOutput{Range: spec.Name, Items: []model.MonitorRequestTrendItem{}}
	if err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var rows []struct {
			At           *gtime.Time `json:"at"`
			RequestCount int64       `json:"request_count"`
			ErrorCount   int64       `json:"error_count"`
			DurationSum  int64       `json:"duration_sum"`
			Histogram    string      `json:"histogram"`
		}
		// 每个点（按 date_bin 对齐的时间段）各按 bucket_at 的范围聚合一次，没有数据的点不返回。不对整段数据按
		// date_bin(...) 分组：分组键是表达式，数据库估不出有几组（按行数估），会把整段数据排序后再分组，
		// 大租户 30 天的数据排序写盘；点最多几十个，逐点按索引取范围不用排序。
		query := fmt.Sprintf(`
			WITH points AS (
				SELECT at, GREATEST(at, $2::timestamptz) AS lo, LEAST(at + INTERVAL '%[1]s', $3::timestamptz) AS hi
				  FROM generate_series(date_bin(INTERVAL '%[1]s', $2::timestamptz, TIMESTAMPTZ '1970-01-01'), $3::timestamptz, INTERVAL '%[1]s') AS at
			)
			SELECT p.at, s.request_count, s.error_count, s.duration_sum, s.histogram
			  FROM points p
			 CROSS JOIN LATERAL (
				SELECT COUNT(*) AS bucket_rows, SUM(request_count) AS request_count, SUM(error_count) AS error_count,
				       SUM(duration_sum_ms) AS duration_sum, %[2]s AS histogram
				  FROM monitor_request_bucket
				 WHERE tenant_id = $1 AND bucket_at >= p.lo AND bucket_at < p.hi
			 ) s
			 WHERE s.bucket_rows > 0
			 ORDER BY p.at`, spec.Interval, telemetryHistogramSQL("duration_buckets"))
		args := []any{tenantId, spec.Since, spec.Until}
		if spec.Name == "30d" {
			// 30 天档一天一个点：汇总过的日子每天几百行，其余时段只有首尾和还没汇总的日子，按点分组不用担心排序写盘。
			source, err := loadMonitorRequestSourceTx(ctx, tx, tenantId, spec)
			if err != nil {
				return err
			}
			query = fmt.Sprintf(`SELECT date_bin(INTERVAL '%s', src.at, TIMESTAMPTZ '1970-01-01') AS at,
				SUM(request_count) AS request_count, SUM(error_count) AS error_count, SUM(duration_sum_ms) AS duration_sum,
				%s AS histogram
				  FROM %s AS src GROUP BY 1 ORDER BY 1`, spec.Interval, telemetryHistogramSQL("duration_buckets"), monitorRequestSourceSQL)
			args = source.args(tenantId)
		}
		if err := tx.Ctx(ctx).Raw(query, args...).Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			histogram, err := parseTelemetryHistogram(row.Histogram)
			if err != nil {
				return err
			}
			output.Items = append(output.Items, model.MonitorRequestTrendItem{
				At: viewtime.Format(row.At), RequestCount: row.RequestCount, ErrorCount: row.ErrorCount,
				ErrorRate: percentage(row.ErrorCount, row.RequestCount), AverageMs: average(row.DurationSum, row.RequestCount),
				P95Ms: telemetryPercentile(histogram, .95),
			})
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return output, nil
}

func (s *MonitorService) RequestModules(ctx context.Context, input *model.MonitorRangeInput) (*model.MonitorModuleOutput, error) {
	spec := resolveMonitorRange(input.Range, time.Now())
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.MonitorModuleOutput{Items: []model.MonitorModuleItem{}}
	moduleExpression := "CASE WHEN route LIKE '/admin/%' THEN COALESCE(NULLIF(split_part(route,'/',3),''),'admin') WHEN route LIKE '/api/%' THEN COALESCE(NULLIF(split_part(route,'/',3),''),'api') ELSE COALESCE(NULLIF(split_part(route,'/',2),''),'root') END"
	if err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var rows []struct {
			Module       string `json:"module"`
			RequestCount int64  `json:"request_count"`
			ErrorCount   int64  `json:"error_count"`
			DurationSum  int64  `json:"duration_sum"`
			Histogram    string `json:"histogram"`
		}
		// 模块是接口路径的第一段，只有几十个，耗时分布和请求数在同一次分组里算。
		source, err := loadMonitorRequestSourceTx(ctx, tx, tenantId, spec)
		if err != nil {
			return err
		}
		query := fmt.Sprintf(`SELECT %s AS module, SUM(request_count) AS request_count, SUM(error_count) AS error_count,
			SUM(duration_sum_ms) AS duration_sum, %s AS histogram FROM %s AS src GROUP BY 1 ORDER BY request_count DESC LIMIT 20`,
			moduleExpression, telemetryHistogramSQL("duration_buckets"), monitorRequestSourceSQL)
		if err := tx.Ctx(ctx).Raw(query, source.args(tenantId)...).Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			histogram, err := parseTelemetryHistogram(row.Histogram)
			if err != nil {
				return err
			}
			output.Items = append(output.Items, model.MonitorModuleItem{Module: row.Module, RequestCount: row.RequestCount,
				ErrorCount: row.ErrorCount, ErrorRate: percentage(row.ErrorCount, row.RequestCount),
				AverageMs: average(row.DurationSum, row.RequestCount), P95Ms: telemetryPercentile(histogram, .95)})
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return output, nil
}

func (s *MonitorService) SlowRoutes(ctx context.Context, input *model.MonitorRangeInput) (*model.MonitorSlowRouteOutput, error) {
	spec := resolveMonitorRange(input.Range, time.Now())
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.MonitorSlowRouteOutput{Items: []model.MonitorSlowRouteItem{}}
	if err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var rows []struct {
			Method       string `json:"method"`
			Route        string `json:"route"`
			RequestCount int64  `json:"request_count"`
			SlowCount    int64  `json:"slow_count"`
			DurationSum  int64  `json:"duration_sum"`
			MaximumMs    int64  `json:"maximum_ms"`
			Histogram    string `json:"histogram"`
		}
		source, err := loadMonitorRequestSourceTx(ctx, tx, tenantId, spec)
		if err != nil {
			return err
		}
		// 先按接口分组取慢请求最多的 50 个，耗时分布只给这 50 个接口算：接口多时不为用不上的接口逐个算分布。
		if err := tx.Ctx(ctx).Raw(`
			WITH src AS NOT MATERIALIZED `+monitorRequestSourceSQL+`, top AS (
				SELECT method, route, SUM(request_count) AS request_count, SUM(slow_count) AS slow_count,
				       SUM(duration_sum_ms) AS duration_sum, MAX(duration_max_ms) AS maximum_ms
				  FROM src
				 GROUP BY method, route
				 ORDER BY slow_count DESC, maximum_ms DESC
				 LIMIT 50
			)
			SELECT top.method, top.route, top.request_count, top.slow_count, top.duration_sum, top.maximum_ms, h.histogram
			  FROM top
			  LEFT JOIN (
				SELECT method, route, `+telemetryHistogramSQL("duration_buckets")+` AS histogram
				  FROM src
				 WHERE (method, route) IN (SELECT method, route FROM top)
				 GROUP BY method, route
			  ) h ON h.method = top.method AND h.route = top.route
			 ORDER BY top.slow_count DESC, top.maximum_ms DESC`, source.args(tenantId)...).Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			histogram, err := parseTelemetryHistogram(row.Histogram)
			if err != nil {
				return err
			}
			output.Items = append(output.Items, model.MonitorSlowRouteItem{Method: row.Method, Route: row.Route,
				RequestCount: row.RequestCount, SlowCount: row.SlowCount, AverageMs: average(row.DurationSum, row.RequestCount),
				MaximumMs: row.MaximumMs, P95Ms: telemetryPercentile(histogram, .95)})
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return output, nil
}

// HostTrend 按时间段列出每个节点：一个节点一个时间段一行（时间段同请求趋势，24 小时档每小时一段），没有样本的不列。
// 各项取这一段里采集完整的样本的峰值（采集不完整的样本不可信，告警取值也这样）；这一段里有一次采集不完整就记为不可用，
// 数据库、Redis 有一次不可用就记为不可用，说明取最近一条有说明的样本。不按「最新若干条样本」截断：每台 Server
// 每分钟各采一条，节点一多，截断后「24 小时」只剩最近几十分钟。
func (s *MonitorService) HostTrend(ctx context.Context, input *model.MonitorRangeInput) (*model.MonitorHostTrendOutput, error) {
	spec := resolveMonitorRange(input.Range, time.Now())
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.MonitorHostTrendOutput{Range: spec.Name, Items: []model.MonitorHostTrendItem{}}
	if err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var rows []monitorHostSampleRow
		// 和请求趋势一样逐个时间段按索引取范围聚合，不对整段数据按 date_bin(...) 分组排序。
		query := fmt.Sprintf(`
			WITH points AS (
				SELECT at, GREATEST(at, $1::timestamptz) AS lo, LEAST(at + INTERVAL '%[1]s', $2::timestamptz) AS hi
				  FROM generate_series(date_bin(INTERVAL '%[1]s', $1::timestamptz, TIMESTAMPTZ '1970-01-01'), $2::timestamptz, INTERVAL '%[1]s') AS at
			)
			SELECT p.at AS sampled_at, s.instance_id, s.available, s.cpu_percent, s.memory_percent, s.disk_percent,
			       s.process_cpu_percent, s.process_memory_bytes, s.database_available, s.redis_available,
			       COALESCE(s.message, '') AS message, COALESCE(s.text_params, '{}'::jsonb) AS text_params
			  FROM points p
			 CROSS JOIN LATERAL (
				SELECT instance_id, bool_and(available) AS available,
				       COALESCE(MAX(cpu_percent) FILTER (WHERE available), 0) AS cpu_percent,
				       COALESCE(MAX(memory_percent) FILTER (WHERE available), 0) AS memory_percent,
				       COALESCE(MAX(disk_percent) FILTER (WHERE available), 0) AS disk_percent,
				       COALESCE(MAX(process_cpu_percent) FILTER (WHERE available), 0) AS process_cpu_percent,
				       COALESCE(MAX(process_memory_bytes) FILTER (WHERE available), 0) AS process_memory_bytes,
				       bool_and(database_available) AS database_available, bool_and(redis_available) AS redis_available,
				       (array_agg(message ORDER BY sampled_at DESC) FILTER (WHERE message <> ''))[1] AS message,
				       (array_agg(text_params ORDER BY sampled_at DESC) FILTER (WHERE message <> ''))[1] AS text_params
				  FROM public.monitor_host_sample
				 WHERE sampled_at >= p.lo AND sampled_at < p.hi
				 GROUP BY instance_id
			 ) s
			 ORDER BY p.at, s.instance_id`, spec.Interval)
		if err := tx.Ctx(ctx).Raw(query, spec.Since, spec.Until).Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			output.Items = append(output.Items, row.item(ctx))
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return output, nil
}

const (
	// monitorHostNodeLookback：总览只列这段时间里上报过样本的节点，停掉的节点过了这段时间不再显示。
	monitorHostNodeLookback = time.Hour
	// monitorHostNodeLimit 是总览最多列出的节点数。
	monitorHostNodeLimit = 100
	// monitorHostSampleFields 是趋势和总览读样本的列，和 monitorHostSampleRow 对应。
	monitorHostSampleFields = "sampled_at,instance_id,available,cpu_percent,memory_percent,disk_percent,process_cpu_percent,process_memory_bytes,database_available,redis_available,message,text_params"
)

type monitorHostSampleRow struct {
	SampledAt          *gtime.Time `json:"sampled_at"`
	InstanceId         string      `json:"instance_id"`
	Available          bool        `json:"available"`
	CpuPercent         float64     `json:"cpu_percent"`
	MemoryPercent      float64     `json:"memory_percent"`
	DiskPercent        float64     `json:"disk_percent"`
	ProcessCpuPercent  float64     `json:"process_cpu_percent"`
	ProcessMemoryBytes int64       `json:"process_memory_bytes"`
	DatabaseAvailable  bool        `json:"database_available"`
	RedisAvailable     bool        `json:"redis_available"`
	Message            string      `json:"message"`
	TextParams         string      `json:"text_params"`
}

func (row monitorHostSampleRow) item(ctx context.Context) model.MonitorHostTrendItem {
	return model.MonitorHostTrendItem{At: viewtime.Format(row.SampledAt), InstanceId: row.InstanceId,
		Available: row.Available, CpuPercent: row.CpuPercent, MemoryPercent: row.MemoryPercent, DiskPercent: row.DiskPercent,
		ProcessCpuPercent: row.ProcessCpuPercent, ProcessMemory: row.ProcessMemoryBytes,
		DatabaseAvailable: row.DatabaseAvailable, RedisAvailable: row.RedisAvailable,
		Message: i18n.Stored(ctx, row.Message, row.TextParams)}
}

// latestMonitorHostSamplesTx 返回 since 以来上报过样本的节点各自最新的一条，按节点标识排序：每台 Server 各自采集，
// 总览按节点分别显示，不只看全表最新的一条。
func latestMonitorHostSamplesTx(ctx context.Context, tx gdb.TX, since time.Time) ([]model.MonitorHostTrendItem, error) {
	var rows []monitorHostSampleRow
	if err := tx.Ctx(ctx).Raw(`SELECT DISTINCT ON (instance_id) `+monitorHostSampleFields+`
		  FROM public.monitor_host_sample
		 WHERE sampled_at >= $1
		 ORDER BY instance_id, sampled_at DESC
		 LIMIT $2`, since, monitorHostNodeLimit).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]model.MonitorHostTrendItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.item(ctx))
	}
	return items, nil
}

// telemetryHistogramSQL 返回把 column（每行的耗时分布数组，第 i 个数是落在 telemetryDurationUpperBounds 第 i 档的请求数）
// 逐档相加的聚合表达式，结果是同样档数的 JSON 数组，用 parseTelemetryHistogram 解析。按位置取数相加，不把数组展开成
// 每档一行再分组：展开后行数是原来的 10 倍，再按时间点、接口分组时要把这些行全部排序（大租户排序写盘）。
// 数组里超出档数的部分不计。
func telemetryHistogramSQL(column string) string {
	parts := make([]string, len(telemetryDurationUpperBounds))
	for index := range telemetryDurationUpperBounds {
		parts[index] = fmt.Sprintf("COALESCE(SUM((%s->>%d)::bigint), 0)", column, index)
	}
	return "jsonb_build_array(" + strings.Join(parts, ", ") + ")"
}

// parseTelemetryHistogram 解析 telemetryHistogramSQL 的结果；空值（没有匹配的行）按各档都是 0。
func parseTelemetryHistogram(raw string) ([]int64, error) {
	histogram := make([]int64, len(telemetryDurationUpperBounds))
	if strings.TrimSpace(raw) == "" {
		return histogram, nil
	}
	if err := json.Unmarshal([]byte(raw), &histogram); err != nil {
		return nil, gerror.Wrap(err, "parse telemetry histogram")
	}
	return histogram, nil
}

func percentage(part, total int64) float64 {
	if total <= 0 {
		return 0
	}
	return float64(part) * 100 / float64(total)
}

func average(sum, count int64) float64 {
	if count <= 0 {
		return 0
	}
	return float64(sum) / float64(count)
}

func timeFromGTime(value *gtime.Time) time.Time {
	if value == nil {
		return time.Time{}
	}
	return value.Time
}
