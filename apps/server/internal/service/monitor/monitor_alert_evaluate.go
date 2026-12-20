package monitor

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility/snowflake"
)

// EvaluateAlerts 评估启用租户的告警规则，再投递告警。停用、过期和宽限期的租户不评估也不投递，
// 与任务中心只处理启用租户一致；它们排队中的投递在租户重新启用后继续。
func (s *MonitorService) EvaluateAlerts(ctx context.Context) error {
	scopes, err := tenancy.Service().ListWritableTenantScopes(ctx, true)
	if err != nil {
		return err
	}
	// 每条规则单独一个事务：一条出错只回滚它自己，其他规则、其他租户和告警投递照常进行，最后汇总报错。
	var errs []error
	for _, scope := range scopes {
		var rules []entity.MonitorAlertRule
		if err := tenancy.Service().WithTenantContext(ctx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
			return dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{TenantId: scope.Id, Status: 1}).
				Order("id ASC").Scan(&rules)
		}); err != nil {
			errs = append(errs, inputerror.Wrap(err, "monitor.alert_rules_load_failed", i18n.Params{"tenant": scope.Id}))
			continue
		}
		for _, rule := range rules {
			if err := tenancy.Service().WithTenantContext(ctx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
				return evaluateMonitorAlertRuleTx(ctx, tx, rule)
			}); err != nil {
				errs = append(errs, inputerror.Wrap(err, "monitor.alert_rule_evaluate_failed", i18n.Params{"rule": rule.Id}))
			}
		}
	}
	errs = append(errs, s.ProcessAlertDeliveries(ctx))
	return errors.Join(errs...)
}

func nextMonitorAlertHits(currentHits, requiredHits int, matched bool) (int, bool) {
	if !matched {
		return 0, false
	}
	if requiredHits < 1 {
		requiredHits = 1
	}
	if currentHits < 0 {
		currentHits = 0
	}
	if currentHits < requiredHits {
		currentHits++
	}
	return currentHits, currentHits >= requiredHits
}

func monitorAlertNotificationDue(newIncident, silenced bool, lastNotifiedAt *time.Time, cooldownSeconds int, now time.Time) bool {
	if silenced {
		return false
	}
	if newIncident || lastNotifiedAt == nil || cooldownSeconds <= 0 {
		return true
	}
	return now.Sub(*lastNotifiedAt) >= time.Duration(cooldownSeconds)*time.Second
}

func evaluateMonitorAlertRuleTx(ctx context.Context, tx gdb.TX, rule entity.MonitorAlertRule) error {
	now := time.Now().UTC()
	value, available, err := monitorAlertMetricValueTx(ctx, tx, rule, now)
	if err != nil {
		return err
	}
	if !available {
		_, err = dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{Id: rule.Id, TenantId: rule.TenantId}).
			Data(do.MonitorAlertRule{LastEvaluatedAt: gtime.NewFromTime(now)}).Update()
		return err
	}
	matched := compareMonitorAlertValue(value, rule.Threshold, rule.Comparator)
	hits, ready := nextMonitorAlertHits(rule.CurrentHits, rule.ConsecutiveHits, matched)
	if !matched {
		if _, err = dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{Id: rule.Id, TenantId: rule.TenantId}).
			Data(do.MonitorAlertRule{CurrentHits: 0, LastEvaluatedAt: gtime.NewFromTime(now)}).Update(); err != nil {
			return err
		}
		_, err = dao.MonitorAlertIncident.Ctx(ctx).TX(tx).Where(do.MonitorAlertIncident{TenantId: rule.TenantId, RuleId: rule.Id}).
			WhereIn("status", []string{"firing", "acknowledged"}).Data(do.MonitorAlertIncident{Status: "resolved", ResolvedAt: gtime.NewFromTime(now)}).Update()
		return err
	}

	if _, err = dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{Id: rule.Id, TenantId: rule.TenantId}).
		Data(do.MonitorAlertRule{CurrentHits: hits, LastEvaluatedAt: gtime.NewFromTime(now)}).Update(); err != nil {
		return err
	}
	if !ready {
		return nil
	}
	dedupeKey := fmt.Sprintf("%d:%s", rule.Id, rule.Metric)
	var incident entity.MonitorAlertIncident
	if err = dao.MonitorAlertIncident.Ctx(ctx).TX(tx).Where(do.MonitorAlertIncident{TenantId: rule.TenantId, RuleId: rule.Id, DedupeKey: dedupeKey}).
		WhereIn("status", []string{"firing", "acknowledged"}).Order("created_at DESC").Limit(1).Scan(&incident); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	newIncident := incident.Id == 0
	summaryKey, summaryParams := monitorAlertSummary(rule, value, !newIncident)
	if newIncident {
		incident = entity.MonitorAlertIncident{Id: snowflake.GenID(), TenantId: rule.TenantId, RuleId: rule.Id, DedupeKey: dedupeKey,
			Metric: rule.Metric, Status: "firing", CurrentValue: value, ThresholdValue: rule.Threshold,
			StartedAt: gtime.NewFromTime(now), LastSeenAt: gtime.NewFromTime(now), OccurrenceCount: 1,
			Summary: summaryKey, TextParams: i18n.ParamsJSON(summaryParams)}
		if _, err = dao.MonitorAlertIncident.Ctx(ctx).TX(tx).Data(do.MonitorAlertIncident{Id: incident.Id, TenantId: incident.TenantId,
			RuleId: incident.RuleId, DedupeKey: incident.DedupeKey, Metric: incident.Metric, Status: incident.Status,
			CurrentValue: incident.CurrentValue, ThresholdValue: incident.ThresholdValue, StartedAt: incident.StartedAt,
			LastSeenAt: incident.LastSeenAt, OccurrenceCount: incident.OccurrenceCount, Summary: incident.Summary, TextParams: incident.TextParams,
			Detail: gjson.New(map[string]any{"metric": rule.Metric, "value": value})}).Insert(); err != nil {
			return err
		}
	} else {
		status := incident.Status
		if status == "acknowledged" {
			status = "firing"
		}
		if _, err = dao.MonitorAlertIncident.Ctx(ctx).TX(tx).Where(do.MonitorAlertIncident{Id: incident.Id, TenantId: rule.TenantId}).
			Data(do.MonitorAlertIncident{Status: status, CurrentValue: value, LastSeenAt: gtime.NewFromTime(now),
				OccurrenceCount: incident.OccurrenceCount + 1, Summary: summaryKey, TextParams: i18n.ParamsJSON(summaryParams)}).Update(); err != nil {
			return err
		}
	}
	silenced := rule.SilencedUntil != nil && rule.SilencedUntil.Time.After(now)
	var lastNotifiedAt *time.Time
	if rule.LastNotifiedAt != nil {
		lastNotifiedAt = &rule.LastNotifiedAt.Time
	}
	if !monitorAlertNotificationDue(newIncident, silenced, lastNotifiedAt, rule.CooldownSeconds, now) {
		return nil
	}
	if err = createMonitorAlertDeliveriesTx(ctx, tx, rule, incident); err != nil {
		return err
	}
	_, err = dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{Id: rule.Id, TenantId: rule.TenantId}).
		Data(do.MonitorAlertRule{LastNotifiedAt: gtime.NewFromTime(now)}).Update()
	return err
}

// monitorAlertSummary 返回告警事件摘要的编码和参数：新事件写明规则条件和当前值，再次命中只更新当前值。
// 阈值和当前值保留 4 位小数，存成文字，渲染时原样代入。
func monitorAlertSummary(rule entity.MonitorAlertRule, value float64, repeated bool) (string, i18n.Params) {
	current := fmt.Sprintf("%.4f", value)
	if repeated {
		return monitorAlertSummaryRepeatKey, i18n.Params{"metric": rule.Metric, "value": current}
	}
	return monitorAlertSummaryKey, i18n.Params{"metric": rule.Metric, "comparator": rule.Comparator,
		"threshold": fmt.Sprintf("%.4f", rule.Threshold), "value": current}
}

func monitorAlertMetricValueTx(ctx context.Context, tx gdb.TX, rule entity.MonitorAlertRule, now time.Time) (float64, bool, error) {
	since := now.Add(-time.Duration(rule.WindowMinutes) * time.Minute)
	switch rule.Metric {
	case "request.error_rate":
		var row monitorAggregateRow
		if err := tx.Ctx(ctx).Raw(`SELECT COALESCE(SUM(request_count),0) AS request_count,COALESCE(SUM(error_count),0) AS error_count
			FROM monitor_request_bucket WHERE tenant_id=$1 AND bucket_at >= $2`, rule.TenantId, since).Scan(&row); err != nil {
			return 0, false, err
		}
		return percentage(row.ErrorCount, row.RequestCount), row.RequestCount > 0, nil
	case "request.p95_ms":
		var row monitorAggregateRow
		if err := tx.Ctx(ctx).Raw(`SELECT `+telemetryHistogramSQL("duration_buckets")+` AS histogram
			FROM monitor_request_bucket WHERE tenant_id=$1 AND bucket_at >= $2`, rule.TenantId, since).Scan(&row); err != nil {
			return 0, false, err
		}
		histogram, err := parseTelemetryHistogram(row.Histogram)
		if err != nil {
			return 0, false, err
		}
		return telemetryPercentile(histogram, .95), histogramCount(histogram) > 0, nil
	case "host.cpu_percent", "host.memory_percent", "host.disk_percent":
		field := map[string]string{"host.cpu_percent": "cpu_percent", "host.memory_percent": "memory_percent", "host.disk_percent": "disk_percent"}[rule.Metric]
		var row struct {
			Value *float64 `json:"value"`
		}
		query := fmt.Sprintf("SELECT MAX(%s)::float8 AS value FROM public.monitor_host_sample WHERE sampled_at >= $1 AND available=true", field)
		if err := tx.Ctx(ctx).Raw(query, since).Scan(&row); err != nil {
			return 0, false, err
		}
		if row.Value == nil {
			return 0, false, nil
		}
		return *row.Value, true, nil
	case "database.available", "redis.available":
		field := map[string]string{"database.available": "database_available", "redis.available": "redis_available"}[rule.Metric]
		// 原样执行这条 SQL：经 Raw(...).Scan 取一行时 GoFrame 会再补一个 LIMIT 1，和这里的 LIMIT 1 叠在一起成了语法错误。
		query := fmt.Sprintf("SELECT %s FROM public.monitor_host_sample ORDER BY sampled_at DESC LIMIT 1", field)
		available, err := tx.Ctx(ctx).GetValue(query)
		if err != nil {
			return 0, false, err
		}
		if available.IsNil() {
			return 0, false, nil
		}
		if available.Bool() {
			return 1, true, nil
		}
		return 0, true, nil
	case "telemetry.dropped":
		return float64(DefaultTelemetry().Dropped()), true, nil
	case "cron.failed_count":
		// 窗口内确认失败和结果未知的系统任务执行都需要人工处理。
		value, err := tx.Ctx(ctx).Raw(`SELECT COUNT(*) FROM sys_cron_log WHERE tenant_id=$1 AND status IN (2,5) AND finished_at >= $2`, rule.TenantId, since).Value()
		if err != nil {
			return 0, false, err
		}
		return value.Float64(), true, nil
	case "queue.backlog_seconds":
		return monitorQueueBacklogSecondsTx(ctx, tx, rule.TenantId, now)
	default:
		return 0, false, monitorAlertInputError("monitor.metric_unsupported")
	}
}

// monitorQueueBacklogSecondsTx 返回业务队列里等待最久的一项已等待的秒数，没有积压时为 0。
// 等待从开始排队算起：人工重试会重新计时，告警投递从到期时间算起，尚未到期的不算积压。
func monitorQueueBacklogSecondsTx(ctx context.Context, tx gdb.TX, tenantID string, now time.Time) (float64, bool, error) {
	value, err := tx.Ctx(ctx).Raw(`SELECT MIN(waiting_since) FROM (
			SELECT queued_at AS waiting_since FROM sys_attachment_delete_queue WHERE tenant_id=$1 AND status IN ('pending','provisioning')
			UNION ALL SELECT queued_at FROM sys_export_task WHERE tenant_id=$1 AND status='queued' AND deleted_at IS NULL
			UNION ALL SELECT scheduled_at FROM monitor_alert_delivery WHERE tenant_id=$1 AND status='queued' AND scheduled_at<=$2
		) waiting`, tenantID, now).Value()
	if err != nil {
		return 0, false, err
	}
	if value.IsNil() || value.IsEmpty() {
		return 0, true, nil
	}
	return now.Sub(value.Time()).Seconds(), true, nil
}

func histogramCount(values []int64) int64 {
	var total int64
	for _, value := range values {
		total += value
	}
	return total
}

func EvaluateMonitorAlertsCron(ctx context.Context) error {
	return Default().EvaluateAlerts(ctx)
}
