package monitor

import (
	"context"
	"errors"
	"fmt"
	"math"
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
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/utility/snowflake"
)

// EvaluateAlerts 评估启用租户的告警规则，再投递告警。停用、过期和宽限期的租户不评估也不投递，
// 与任务中心只处理启用租户一致；它们排队中的投递在租户重新启用后继续。
func (s *MonitorService) EvaluateAlerts(ctx context.Context) error {
	scopes, err := tenancy.ListWritableTenantScopes(ctx, true)
	if err != nil {
		return err
	}
	// 每条规则单独一个事务：一条出错只回滚它自己，其他规则、其他租户和告警投递照常进行，最后汇总报错。
	var errs []error
	for _, scope := range scopes {
		var rules []entity.MonitorAlertRule
		if err := tenancy.WithTenantContext(ctx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
			return dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{TenantId: scope.Id, Status: 1}).
				Order("id ASC").Scan(&rules)
		}); err != nil {
			errs = append(errs, inputerror.Wrap(err, "monitor.alert_rules_load_failed", i18n.Params{"tenant": scope.Id}))
			continue
		}
		for _, rule := range rules {
			if err := tenancy.WithTenantContext(ctx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
				return evaluateMonitorAlertRuleTx(ctx, tx, rule, time.Now().UTC())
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

// evaluateMonitorAlertRuleTx 在 now 时刻评估一条规则：取指标值、累计连续命中；命中够了建告警事件或更新已有事件并通知，
// 不再命中时关闭事件并通知恢复。
func evaluateMonitorAlertRuleTx(ctx context.Context, tx gdb.TX, rule entity.MonitorAlertRule, now time.Time) error {
	rule.ObservedSince = gtime.NewFromTime(monitorObservedSince(rule, now))
	observations, err := monitorAlertObservationsTx(ctx, tx, rule, now)
	if err != nil {
		return err
	}
	evaluated := do.MonitorAlertRule{LastEvaluatedAt: gtime.NewFromTime(now), ObservedSince: rule.ObservedSince}
	if len(observations) == 0 {
		return updateMonitorAlertRuleTx(ctx, tx, rule, evaluated)
	}
	observation, matched := pickMonitorAlertObservation(observations, rule.Threshold, rule.Comparator)
	hits, ready := nextMonitorAlertHits(rule.CurrentHits, rule.ConsecutiveHits, matched)
	evaluated.CurrentHits = hits
	if err = updateMonitorAlertRuleTx(ctx, tx, rule, evaluated); err != nil {
		return err
	}
	if !matched {
		return resolveMonitorIncidentsTx(ctx, tx, rule, observations, now)
	}
	if !ready {
		return nil
	}
	return fireMonitorAlertTx(ctx, tx, rule, observation, now)
}

func updateMonitorAlertRuleTx(ctx context.Context, tx gdb.TX, rule entity.MonitorAlertRule, data do.MonitorAlertRule) error {
	_, err := dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{Id: rule.Id, TenantId: rule.TenantId}).Data(data).Update()
	return err
}

// fireMonitorAlertTx 建告警事件或更新进行中的事件，到了该通知的时候给接收人排投递。
func fireMonitorAlertTx(ctx context.Context, tx gdb.TX, rule entity.MonitorAlertRule, observation monitorAlertObservation, now time.Time) error {
	dedupeKey := fmt.Sprintf("%d:%s", rule.Id, rule.Metric)
	var incident entity.MonitorAlertIncident
	if err := dao.MonitorAlertIncident.Ctx(ctx).TX(tx).Where(do.MonitorAlertIncident{TenantId: rule.TenantId, RuleId: rule.Id, DedupeKey: dedupeKey}).
		WhereIn("status", []string{"firing", "acknowledged"}).Order("created_at DESC").Limit(1).Scan(&incident); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	newIncident := incident.Id == 0
	cooldown := time.Duration(rule.CooldownSeconds) * time.Second
	notified := notifiedAgents(incident.Detail)
	silenced := rule.SilencedUntil != nil && rule.SilencedUntil.Time.After(now)
	var lastNotifiedAt *time.Time
	if rule.LastNotifiedAt != nil {
		lastNotifiedAt = &rule.LastNotifiedAt.Time
	}
	urgent := newIncident || hasNewlyOfflineAgent(observation.Agents, notified, cooldown, now)
	due := monitorAlertNotificationDue(urgent, silenced, lastNotifiedAt, rule.CooldownSeconds, now)
	summaryKey, summaryParams := monitorAlertSummary(rule, observation, !newIncident)
	changes := do.MonitorAlertIncident{Status: "firing", CurrentValue: observation.Value, LastSeenAt: gtime.NewFromTime(now),
		OccurrenceCount: incident.OccurrenceCount + 1, Summary: summaryKey, TextParams: i18n.ParamsJSON(summaryParams),
		Detail: monitorIncidentDetail(rule, observation, nextNotifiedAgents(observation.Agents, notified, due, cooldown, now))}
	if newIncident {
		incident.Id = snowflake.GenID()
		changes.Id, changes.TenantId, changes.RuleId, changes.DedupeKey = incident.Id, rule.TenantId, rule.Id, dedupeKey
		changes.Metric, changes.ThresholdValue, changes.StartedAt = rule.Metric, rule.Threshold, gtime.NewFromTime(now)
		if _, err := dao.MonitorAlertIncident.Ctx(ctx).TX(tx).Data(changes).Insert(); err != nil {
			return err
		}
	} else if _, err := dao.MonitorAlertIncident.Ctx(ctx).TX(tx).Where(do.MonitorAlertIncident{Id: incident.Id, TenantId: rule.TenantId}).
		Data(changes).Update(); err != nil {
		return err
	}
	if !due {
		return nil
	}
	if err := createMonitorAlertDeliveriesTx(ctx, tx, rule, incident.Id, monitorDeliveryFiring); err != nil {
		return err
	}
	return updateMonitorAlertRuleTx(ctx, tx, rule, do.MonitorAlertRule{LastNotifiedAt: gtime.NewFromTime(now)})
}

// monitorIncidentDetail 是事件里给程序用的数据：命中的节点，以及 Agent 离线时每个节点上次触发通知的时间。
func monitorIncidentDetail(rule entity.MonitorAlertRule, observation monitorAlertObservation, notified map[string]time.Time) *gjson.Json {
	detail := map[string]any{"metric": rule.Metric, "value": observation.Value, monitorDetailInstanceKey: observation.InstanceId}
	if len(notified) > 0 {
		detail[monitorDetailNotifiedKey] = notified
	}
	return gjson.New(detail)
}

// monitorAlertSummary 返回告警事件摘要的编码和参数：新事件写明规则条件和当前值，再次命中只更新当前值。
// 按节点取值的指标（主机类、数据库、Redis）写明是哪个节点，几个节点同时命中时是最严重的那个。
// 指标存名称的编码，读出时按查看人的语言显示；阈值和当前值保留 4 位小数，存成文字，渲染时原样代入。
func monitorAlertSummary(rule entity.MonitorAlertRule, observation monitorAlertObservation, repeated bool) (string, i18n.Params) {
	if observation.Summary.Key != "" {
		return observation.Summary.Key, observation.Summary.Params
	}
	params := i18n.Params{"metric": i18n.M(monitorAlertMetrics[rule.Metric]), "value": fmt.Sprintf("%.4f", observation.Value)}
	if observation.InstanceId != "" {
		params["node"] = observation.InstanceId
	}
	if repeated {
		if observation.InstanceId != "" {
			return monitorAlertSummaryRepeatNodeKey, params
		}
		return monitorAlertSummaryRepeatKey, params
	}
	params["comparator"] = rule.Comparator
	params["threshold"] = fmt.Sprintf("%.4f", rule.Threshold)
	if observation.InstanceId != "" {
		return monitorAlertSummaryNodeKey, params
	}
	return monitorAlertSummaryKey, params
}

// monitorAlertObservation 是一次评估取到的一个指标值。主机类和数据库、Redis 可用性按节点各取一个，InstanceId 是节点标识；
// 其他指标只有一个值，InstanceId 为空。
type monitorAlertObservation struct {
	InstanceId string
	Value      float64
	// Summary 是指标自己写的摘要，不为空时代替通用的「指标 比较 阈值」。
	Summary i18n.Message
	// Agents 是离线时长达到阈值的 Agent，只有 Agent 离线时长这个指标有。
	Agents []jobmodel.OfflineAgent
}

// monitorHostAlertMinLookback 是主机类、依赖类指标至少要看的样本时长：两个采集间隔。规则窗口设成 1 分钟时，采样时刻和评估时刻
// 挨得近（或节点之间时钟差几秒），窗口里可能刚好没有某个在线节点的样本，这个节点就会被漏掉、连续命中被清零。
const monitorHostAlertMinLookback = 2 * monitorHostSampleInterval

var (
	monitorHostAlertFields       = map[string]string{"host.cpu_percent": "cpu_percent", "host.memory_percent": "memory_percent", "host.disk_percent": "disk_percent"}
	monitorDependencyAlertFields = map[string]string{"database.available": "database_available", "redis.available": "redis_available"}
)

// monitorAlertObservationsTx 返回这条规则本次要比较的值，没有数据时为空。主机类和依赖类指标每个节点一个值（每台 Server
// 各自采集自己的样本），其他指标一个值。
func monitorAlertObservationsTx(ctx context.Context, tx gdb.TX, rule entity.MonitorAlertRule, now time.Time) ([]monitorAlertObservation, error) {
	if field, ok := monitorHostAlertFields[rule.Metric]; ok {
		// 每个节点取窗口内采集完整的样本里的最大值：采集不完整的样本（available=false）不可信。
		return monitorNodeAlertObservationsTx(ctx, tx, fmt.Sprintf(`SELECT instance_id, MAX(%s)::float8 AS value
			FROM public.monitor_host_sample WHERE sampled_at >= $1 AND available = true
			GROUP BY instance_id ORDER BY instance_id`, field), monitorHostAlertSince(rule, now))
	}
	if field, ok := monitorDependencyAlertFields[rule.Metric]; ok {
		// 每个节点取窗口内最新的一条：1 是可用，0 是不可用，不管这条样本的主机指标是否采集完整。停止上报的节点过了窗口不再参与。
		return monitorNodeAlertObservationsTx(ctx, tx, fmt.Sprintf(`SELECT DISTINCT ON (instance_id) instance_id,
			CASE WHEN %s THEN 1 ELSE 0 END::float8 AS value
			FROM public.monitor_host_sample WHERE sampled_at >= $1
			ORDER BY instance_id, sampled_at DESC`, field), monitorHostAlertSince(rule, now))
	}
	switch rule.Metric {
	case monitorAgentOfflineMetric:
		return agentOfflineObservationsTx(ctx, tx, rule, now)
	case monitorJobQueueMetric:
		return jobQueueObservationsTx(ctx, tx, rule, now)
	}
	value, available, err := monitorAlertMetricValueTx(ctx, tx, rule, now)
	if err != nil || !available {
		return nil, err
	}
	return []monitorAlertObservation{{Value: value}}, nil
}

// monitorHostAlertSince 是主机类、依赖类指标取样本的起点：规则窗口，不足 monitorHostAlertMinLookback 时按它算。
func monitorHostAlertSince(rule entity.MonitorAlertRule, now time.Time) time.Time {
	lookback := time.Duration(rule.WindowMinutes) * time.Minute
	if lookback < monitorHostAlertMinLookback {
		lookback = monitorHostAlertMinLookback
	}
	return now.Add(-lookback)
}

func monitorNodeAlertObservationsTx(ctx context.Context, tx gdb.TX, query string, since time.Time) ([]monitorAlertObservation, error) {
	var rows []struct {
		InstanceId string  `json:"instance_id"`
		Value      float64 `json:"value"`
	}
	if err := tx.Ctx(ctx).Raw(query, since).Scan(&rows); err != nil {
		return nil, err
	}
	observations := make([]monitorAlertObservation, 0, len(rows))
	for _, row := range rows {
		observations = append(observations, monitorAlertObservation{InstanceId: row.InstanceId, Value: row.Value})
	}
	return observations, nil
}

// pickMonitorAlertObservation 判断是否命中：任一个值满足条件就算命中（任一节点超过阈值就告警），返回离阈值最远的那个，
// 几个节点同时命中时报最严重的；一样远时取排在前面的。都不满足时 matched 为 false。
func pickMonitorAlertObservation(observations []monitorAlertObservation, threshold float64, comparator string) (monitorAlertObservation, bool) {
	var picked monitorAlertObservation
	matched := false
	for _, observation := range observations {
		if !compareMonitorAlertValue(observation.Value, threshold, comparator) {
			continue
		}
		if !matched || math.Abs(observation.Value-threshold) > math.Abs(picked.Value-threshold) {
			picked = observation
		}
		matched = true
	}
	return picked, matched
}

// monitorAlertMetricValueTx 取主机类、依赖类以外的指标值；available 为 false 表示窗口内没有数据。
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
