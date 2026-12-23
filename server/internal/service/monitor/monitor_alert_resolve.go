package monitor

import (
	"context"
	"slices"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

// 投递记录的 kind：告警通知和恢复通知。
const (
	monitorDeliveryFiring   = "firing"
	monitorDeliveryResolved = "resolved"
)

const (
	monitorAlertNodeGoneKey        = "monitor.alert_summary_node_gone"
	monitorDeliveryRecoveredKey    = "monitor.delivery_cancelled_recovered"
	monitorAlertResolvedTitleKey   = "monitor.inbox_resolved_title"
	monitorAlertResolvedContentKey = "monitor.inbox_resolved_content"
)

// resolveMonitorIncidentsTx 在规则不再命中时关闭它进行中的事件，并通知恢复。
func resolveMonitorIncidentsTx(ctx context.Context, tx gdb.TX, rule entity.MonitorAlertRule, observations []monitorAlertObservation, now time.Time) error {
	var incidents []entity.MonitorAlertIncident
	if err := dao.MonitorAlertIncident.Ctx(ctx).TX(tx).Where(do.MonitorAlertIncident{TenantId: rule.TenantId, RuleId: rule.Id}).
		WhereIn("status", []string{"firing", "acknowledged"}).OrderAsc("id").Scan(&incidents); err != nil {
		return err
	}
	for _, incident := range incidents {
		changes := do.MonitorAlertIncident{Status: "resolved", ResolvedAt: gtime.NewFromTime(now)}
		// 触发告警的节点停止上报时指标也会「不再命中」，这不是恢复：关闭事件并写明，不通知恢复。
		gone, isGone := goneMonitorNode(incident, observations)
		if isGone {
			changes.Summary = monitorAlertNodeGoneKey
			changes.TextParams = i18n.ParamsJSON(i18n.Params{"node": gone, "summary": i18n.M(incident.Summary, storedParams(incident.TextParams))})
		}
		if _, err := dao.MonitorAlertIncident.Ctx(ctx).TX(tx).Where(do.MonitorAlertIncident{Id: incident.Id, TenantId: rule.TenantId}).
			Data(changes).Update(); err != nil {
			return err
		}
		alerted, err := closeFiringDeliveriesTx(ctx, tx, rule.TenantId, incident.Id)
		if err != nil {
			return err
		}
		silenced := rule.SilencedUntil != nil && rule.SilencedUntil.Time.After(now)
		// 规则改了指标后，旧指标留下的事件也在这里关闭，它是不是恢复了并不知道。
		if !alerted || isGone || silenced || incident.Metric != rule.Metric {
			continue
		}
		if err = createMonitorAlertDeliveriesTx(ctx, tx, rule, incident.Id, monitorDeliveryResolved); err != nil {
			return err
		}
	}
	return nil
}

// goneMonitorNode 返回触发告警、现在已经不上报的节点；按节点取值的指标才有。
func goneMonitorNode(incident entity.MonitorAlertIncident, observations []monitorAlertObservation) (string, bool) {
	if incident.Detail == nil {
		return "", false
	}
	node := incident.Detail.Get(monitorDetailInstanceKey).String()
	if node == "" {
		return "", false
	}
	reporting := slices.ContainsFunc(observations, func(item monitorAlertObservation) bool { return item.InstanceId == node })
	return node, !reporting
}

// closeFiringDeliveriesTx 取消事件还没发出去的告警，返回有没有告警已经发出（或正在发）。
// 没有人收到过告警就不用通知恢复；排队中的告警也不能在恢复通知之后才发出去。
func closeFiringDeliveriesTx(ctx context.Context, tx gdb.TX, tenantID string, incidentID int64) (bool, error) {
	firing := func() *gdb.Model {
		return dao.MonitorAlertDelivery.Ctx(ctx).TX(tx).Where(do.MonitorAlertDelivery{TenantId: tenantID, IncidentId: incidentID, Kind: monitorDeliveryFiring})
	}
	if _, err := firing().Where("status='queued' OR (status='failed' AND retryable AND retry_count < ?)", monitorAlertMaxAttempts).
		Data(do.MonitorAlertDelivery{Status: "cancelled", Error: monitorDeliveryRecoveredKey, TextParams: i18n.ParamsJSON(nil)}).Update(); err != nil {
		return false, err
	}
	count, err := firing().WhereIn("status", []string{"sent", "sending"}).Count()
	return count > 0, err
}
