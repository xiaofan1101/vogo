package monitor

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemsession "vogo/internal/service/system/session"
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
}

type monitorHistogramRow struct {
	Key   string `json:"key"`
	Ord   int    `json:"ord"`
	Count int64  `json:"count"`
}

func optionalMonitorSampleError(err error) error {
	if pgmodel.IsNoRows(err) {
		return nil
	}
	return err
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
		spec = monitorRangeSpec{Name: "30d", Since: now.Add(-30 * 24 * time.Hour), Until: now, Interval: "1 day", MaxPoints: 30}
	}
	return spec
}

func (s *sMonitor) Overview(ctx context.Context, input *model.MonitorRangeInput) (*model.MonitorOverviewOutput, error) {
	spec := resolveMonitorRange(input.Range, time.Now())
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.MonitorOverviewOutput{
		Range: spec.Name,
		Since: spec.Since.Format(time.RFC3339),
		Until: spec.Until.Format(time.RFC3339),
	}
	if err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var aggregate monitorAggregateRow
		if err := tx.Ctx(ctx).Raw(`
			SELECT COALESCE(SUM(request_count), 0) AS request_count,
			       COALESCE(SUM(error_count), 0) AS error_count,
			       COALESCE(SUM(slow_count), 0) AS slow_count,
			       COALESCE(SUM(duration_sum_ms), 0) AS duration_sum,
			       COALESCE(MAX(duration_max_ms), 0) AS duration_max
			  FROM monitor_request_bucket
			 WHERE tenant_id = $1 AND bucket_at >= $2 AND bucket_at < $3`, tenantId, spec.Since, spec.Until).Scan(&aggregate); err != nil {
			return err
		}
		histogram, err := monitorHistogramTx(ctx, tx, `
			SELECT '' AS key, bucket.ordinality::int AS ord, COALESCE(SUM(bucket.value::bigint), 0) AS count
			  FROM monitor_request_bucket source
			 CROSS JOIN LATERAL jsonb_array_elements_text(source.duration_buckets) WITH ORDINALITY AS bucket(value, ordinality)
			 WHERE source.tenant_id = $1 AND source.bucket_at >= $2 AND source.bucket_at < $3
			 GROUP BY bucket.ordinality ORDER BY bucket.ordinality`, tenantId, spec.Since, spec.Until)
		if err != nil {
			return err
		}
		output.Summary.RequestCount = aggregate.RequestCount
		output.Summary.SlowCount = aggregate.SlowCount
		output.Summary.ErrorRate = percentage(aggregate.ErrorCount, aggregate.RequestCount)
		output.Summary.P95Ms = telemetryPercentile(histogram[""], .95)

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
			  (SELECT COUNT(*) FROM job_execution WHERE tenant_id=$1 AND deleted_at IS NULL AND status IN ('queued','dispatching','running','cancelling'))
			  + (SELECT COUNT(*) FROM sys_export_task WHERE tenant_id=$1 AND deleted_at IS NULL AND status IN ('queued','running')) AS pending,
			  (SELECT COUNT(*) FROM monitor_alert_incident WHERE tenant_id=$1 AND deleted_at IS NULL AND status IN ('firing','acknowledged')) AS firing`, tenantId).Scan(&operational); err != nil {
			return err
		}
		output.Summary.PendingTaskCount = operational.Pending
		output.Summary.FiringAlertCount = operational.Firing
		var latest struct {
			Id                int64 `json:"id"`
			DatabaseAvailable bool  `json:"database_available"`
			RedisAvailable    bool  `json:"redis_available"`
			Available         bool  `json:"available"`
		}
		if err = optionalMonitorSampleError(tx.Model("public." + dao.MonitorHostSample.Table()).Ctx(ctx).
			Fields("id,available,database_available,redis_available").
			Order("sampled_at DESC").Limit(1).Scan(&latest)); err != nil {
			return err
		}
		if latest.Id > 0 {
			if !latest.Available {
				output.Summary.UnavailableServices++
			}
			if !latest.DatabaseAvailable {
				output.Summary.UnavailableServices++
			}
			if !latest.RedisAvailable {
				output.Summary.UnavailableServices++
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	output.Summary.OnlineAdminCount = systemsession.Online().OnlineCount(ctx, tenantId)
	output.Summary.TelemetryDropped = MonitorTelemetry().Dropped()
	return output, nil
}

func (s *sMonitor) RequestTrend(ctx context.Context, input *model.MonitorRangeInput) (*model.MonitorRequestTrendOutput, error) {
	spec := resolveMonitorRange(input.Range, time.Now())
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.MonitorRequestTrendOutput{Range: spec.Name, Items: []model.MonitorRequestTrendItem{}}
	pointExpression := fmt.Sprintf("date_bin(INTERVAL '%s', bucket_at, TIMESTAMPTZ '1970-01-01')", spec.Interval)
	if err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var rows []struct {
			At           *gtime.Time `json:"at"`
			RequestCount int64       `json:"request_count"`
			ErrorCount   int64       `json:"error_count"`
			DurationSum  int64       `json:"duration_sum"`
		}
		query := fmt.Sprintf(`SELECT %s AS at, SUM(request_count) AS request_count, SUM(error_count) AS error_count,
			SUM(duration_sum_ms) AS duration_sum FROM monitor_request_bucket
			WHERE tenant_id=$1 AND bucket_at >= $2 AND bucket_at < $3 GROUP BY 1 ORDER BY 1`, pointExpression)
		if err := tx.Ctx(ctx).Raw(query, tenantId, spec.Since, spec.Until).Scan(&rows); err != nil {
			return err
		}
		histogramQuery := fmt.Sprintf(`SELECT to_char((%s) AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') AS key, bucket.ordinality::int AS ord, SUM(bucket.value::bigint) AS count
			FROM monitor_request_bucket source CROSS JOIN LATERAL jsonb_array_elements_text(source.duration_buckets) WITH ORDINALITY AS bucket(value, ordinality)
			WHERE source.tenant_id=$1 AND source.bucket_at >= $2 AND source.bucket_at < $3 GROUP BY 1,2 ORDER BY 1,2`, strings.ReplaceAll(pointExpression, "bucket_at", "source.bucket_at"))
		histograms, err := monitorHistogramTx(ctx, tx, histogramQuery, tenantId, spec.Since, spec.Until)
		if err != nil {
			return err
		}
		for _, row := range rows {
			at := viewtime.Format(row.At)
			output.Items = append(output.Items, model.MonitorRequestTrendItem{
				At: at, RequestCount: row.RequestCount, ErrorCount: row.ErrorCount,
				ErrorRate: percentage(row.ErrorCount, row.RequestCount), AverageMs: average(row.DurationSum, row.RequestCount),
				P95Ms: telemetryPercentile(histograms[at], .95),
			})
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return output, nil
}

func (s *sMonitor) RequestModules(ctx context.Context, input *model.MonitorRangeInput) (*model.MonitorModuleOutput, error) {
	spec := resolveMonitorRange(input.Range, time.Now())
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.MonitorModuleOutput{Items: []model.MonitorModuleItem{}}
	moduleExpression := "CASE WHEN route LIKE '/admin/%' THEN COALESCE(NULLIF(split_part(route,'/',3),''),'admin') WHEN route LIKE '/api/%' THEN COALESCE(NULLIF(split_part(route,'/',3),''),'api') ELSE COALESCE(NULLIF(split_part(route,'/',2),''),'root') END"
	if err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var rows []struct {
			Module       string `json:"module"`
			RequestCount int64  `json:"request_count"`
			ErrorCount   int64  `json:"error_count"`
			DurationSum  int64  `json:"duration_sum"`
		}
		query := fmt.Sprintf(`SELECT %s AS module, SUM(request_count) AS request_count, SUM(error_count) AS error_count,
			SUM(duration_sum_ms) AS duration_sum FROM monitor_request_bucket
			WHERE tenant_id=$1 AND bucket_at >= $2 AND bucket_at < $3 GROUP BY 1 ORDER BY request_count DESC LIMIT 20`, moduleExpression)
		if err := tx.Ctx(ctx).Raw(query, tenantId, spec.Since, spec.Until).Scan(&rows); err != nil {
			return err
		}
		histogramQuery := fmt.Sprintf(`SELECT (%s) AS key, bucket.ordinality::int AS ord, SUM(bucket.value::bigint) AS count
			FROM monitor_request_bucket source CROSS JOIN LATERAL jsonb_array_elements_text(source.duration_buckets) WITH ORDINALITY AS bucket(value, ordinality)
			WHERE source.tenant_id=$1 AND source.bucket_at >= $2 AND source.bucket_at < $3 GROUP BY 1,2`, strings.ReplaceAll(moduleExpression, "route", "source.route"))
		histograms, err := monitorHistogramTx(ctx, tx, histogramQuery, tenantId, spec.Since, spec.Until)
		if err != nil {
			return err
		}
		for _, row := range rows {
			output.Items = append(output.Items, model.MonitorModuleItem{Module: row.Module, RequestCount: row.RequestCount,
				ErrorCount: row.ErrorCount, ErrorRate: percentage(row.ErrorCount, row.RequestCount),
				AverageMs: average(row.DurationSum, row.RequestCount), P95Ms: telemetryPercentile(histograms[row.Module], .95)})
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return output, nil
}

func (s *sMonitor) SlowRoutes(ctx context.Context, input *model.MonitorRangeInput) (*model.MonitorSlowRouteOutput, error) {
	spec := resolveMonitorRange(input.Range, time.Now())
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.MonitorSlowRouteOutput{Items: []model.MonitorSlowRouteItem{}}
	if err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var rows []struct {
			Method       string `json:"method"`
			Route        string `json:"route"`
			RequestCount int64  `json:"request_count"`
			SlowCount    int64  `json:"slow_count"`
			DurationSum  int64  `json:"duration_sum"`
			MaximumMs    int64  `json:"maximum_ms"`
		}
		if err := tx.Ctx(ctx).Raw(`SELECT method,route,SUM(request_count) AS request_count,SUM(slow_count) AS slow_count,
			SUM(duration_sum_ms) AS duration_sum,MAX(duration_max_ms) AS maximum_ms FROM monitor_request_bucket
			WHERE tenant_id=$1 AND bucket_at >= $2 AND bucket_at < $3 GROUP BY method,route
			ORDER BY slow_count DESC, maximum_ms DESC LIMIT 50`, tenantId, spec.Since, spec.Until).Scan(&rows); err != nil {
			return err
		}
		histograms, err := monitorHistogramTx(ctx, tx, `SELECT (source.method || ' ' || source.route) AS key,
			bucket.ordinality::int AS ord,SUM(bucket.value::bigint) AS count FROM monitor_request_bucket source
			CROSS JOIN LATERAL jsonb_array_elements_text(source.duration_buckets) WITH ORDINALITY AS bucket(value, ordinality)
			WHERE source.tenant_id=$1 AND source.bucket_at >= $2 AND source.bucket_at < $3 GROUP BY 1,2`, tenantId, spec.Since, spec.Until)
		if err != nil {
			return err
		}
		for _, row := range rows {
			key := row.Method + " " + row.Route
			output.Items = append(output.Items, model.MonitorSlowRouteItem{Method: row.Method, Route: row.Route,
				RequestCount: row.RequestCount, SlowCount: row.SlowCount, AverageMs: average(row.DurationSum, row.RequestCount),
				MaximumMs: row.MaximumMs, P95Ms: telemetryPercentile(histograms[key], .95)})
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return output, nil
}

func (s *sMonitor) HostTrend(ctx context.Context, input *model.MonitorRangeInput) (*model.MonitorHostTrendOutput, error) {
	spec := resolveMonitorRange(input.Range, time.Now())
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.MonitorHostTrendOutput{Range: spec.Name, Items: []model.MonitorHostTrendItem{}}
	if err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var rows []struct {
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
		limit := spec.MaxPoints * 4
		if limit < 120 {
			limit = 120
		}
		if err := tx.Model("public."+dao.MonitorHostSample.Table()).Ctx(ctx).
			Where("sampled_at >= ? AND sampled_at < ?", spec.Since, spec.Until).
			Fields("sampled_at,instance_id,available,cpu_percent,memory_percent,disk_percent,process_cpu_percent,process_memory_bytes,database_available,redis_available,message,text_params").
			Order("sampled_at DESC").Limit(limit).Scan(&rows); err != nil {
			return err
		}
		sort.Slice(rows, func(i, j int) bool { return timeFromGTime(rows[i].SampledAt).Before(timeFromGTime(rows[j].SampledAt)) })
		for _, row := range rows {
			output.Items = append(output.Items, model.MonitorHostTrendItem{At: viewtime.Format(row.SampledAt), InstanceId: row.InstanceId,
				Available: row.Available, CpuPercent: row.CpuPercent, MemoryPercent: row.MemoryPercent, DiskPercent: row.DiskPercent,
				ProcessCpuPercent: row.ProcessCpuPercent, ProcessMemory: row.ProcessMemoryBytes,
				DatabaseAvailable: row.DatabaseAvailable, RedisAvailable: row.RedisAvailable,
				Message: i18n.Stored(ctx, row.Message, row.TextParams)})
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return output, nil
}

func monitorHistogramTx(ctx context.Context, tx gdb.TX, query string, args ...any) (map[string][]int64, error) {
	var rows []monitorHistogramRow
	if err := tx.Ctx(ctx).Raw(query, args...).Scan(&rows); err != nil {
		return nil, err
	}
	result := map[string][]int64{}
	for _, row := range rows {
		if row.Ord < 1 || row.Ord > len(telemetryDurationUpperBounds) {
			continue
		}
		if result[row.Key] == nil {
			result[row.Key] = make([]int64, len(telemetryDurationUpperBounds))
		}
		result[row.Key][row.Ord-1] = row.Count
	}
	return result, nil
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
