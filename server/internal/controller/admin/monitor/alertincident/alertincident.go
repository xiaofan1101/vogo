package alertincident

import (
	alertincidentv1 "vogo/api/admin/monitor/alertincident/v1"
	"vogo/internal/model"
)

func mapMonitorAlertIncident(item model.MonitorAlertIncidentItem) alertincidentv1.MonitorAlertIncidentItem {
	deliveries := make([]alertincidentv1.MonitorAlertDeliveryItem, 0, len(item.Deliveries))
	for _, delivery := range item.Deliveries {
		deliveries = append(deliveries, alertincidentv1.MonitorAlertDeliveryItem{Id: delivery.Id, Kind: delivery.Kind, Channel: delivery.Channel,
			ReceiverMasked: delivery.ReceiverMasked, Status: delivery.Status, RetryCount: delivery.RetryCount,
			ScheduledAt: delivery.ScheduledAt, SentAt: delivery.SentAt, Error: delivery.Error})
	}
	return alertincidentv1.MonitorAlertIncidentItem{Id: item.Id, RuleId: item.RuleId, RuleName: item.RuleName, Metric: item.Metric,
		Status: item.Status, CurrentValue: item.CurrentValue, ThresholdValue: item.ThresholdValue, StartedAt: item.StartedAt,
		LastSeenAt: item.LastSeenAt, AcknowledgedBy: item.AcknowledgedBy, AcknowledgedAt: item.AcknowledgedAt,
		ResolvedBy: item.ResolvedBy, ResolvedAt: item.ResolvedAt, OccurrenceCount: item.OccurrenceCount,
		Summary: item.Summary, CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt, Deliveries: deliveries}
}
