package monitor

import (
	"context"

	v1 "vogo/api/admin/monitor"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	monitorservice "vogo/internal/service/monitor"
)

func (c *cMonitor) Overview(ctx context.Context, req *v1.OverviewReq) (*v1.OverviewRes, error) {
	output, err := monitorservice.Monitor().Overview(ctx, &model.MonitorRangeInput{Range: req.Range})
	if err != nil {
		return nil, err
	}
	summary := output.Summary
	return &v1.OverviewRes{Range: output.Range, Since: output.Since, Until: output.Until,
		Summary: v1.MonitorOverviewSummary{RequestCount: summary.RequestCount, ErrorRate: summary.ErrorRate, P95Ms: summary.P95Ms,
			SlowCount: summary.SlowCount, ActiveMemberCount: summary.ActiveMemberCount, OnlineAdminCount: summary.OnlineAdminCount,
			PendingTaskCount: summary.PendingTaskCount, UnavailableServices: summary.UnavailableServices,
			FiringAlertCount: summary.FiringAlertCount, TelemetryDropped: summary.TelemetryDropped}}, nil
}

func (c *cMonitor) RequestTrend(ctx context.Context, req *v1.RequestTrendReq) (*v1.RequestTrendRes, error) {
	output, err := monitorservice.Monitor().RequestTrend(ctx, &model.MonitorRangeInput{Range: req.Range})
	if err != nil {
		return nil, err
	}
	items := make([]v1.MonitorRequestTrendItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.MonitorRequestTrendItem{At: item.At, RequestCount: item.RequestCount, ErrorCount: item.ErrorCount,
			ErrorRate: item.ErrorRate, AverageMs: item.AverageMs, P95Ms: item.P95Ms})
	}
	return &v1.RequestTrendRes{Range: output.Range, Items: items}, nil
}

func (c *cMonitor) RequestModules(ctx context.Context, req *v1.RequestModulesReq) (*v1.RequestModulesRes, error) {
	output, err := monitorservice.Monitor().RequestModules(ctx, &model.MonitorRangeInput{Range: req.Range})
	if err != nil {
		return nil, err
	}
	items := make([]v1.MonitorModuleItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.MonitorModuleItem{Module: item.Module, RequestCount: item.RequestCount, ErrorCount: item.ErrorCount,
			ErrorRate: item.ErrorRate, AverageMs: item.AverageMs, P95Ms: item.P95Ms})
	}
	return &v1.RequestModulesRes{Items: items}, nil
}

func (c *cMonitor) SlowRoutes(ctx context.Context, req *v1.SlowRoutesReq) (*v1.SlowRoutesRes, error) {
	output, err := monitorservice.Monitor().SlowRoutes(ctx, &model.MonitorRangeInput{Range: req.Range})
	if err != nil {
		return nil, err
	}
	items := make([]v1.MonitorSlowRouteItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.MonitorSlowRouteItem{Method: item.Method, Route: item.Route, RequestCount: item.RequestCount,
			SlowCount: item.SlowCount, AverageMs: item.AverageMs, MaximumMs: item.MaximumMs, P95Ms: item.P95Ms})
	}
	return &v1.SlowRoutesRes{Items: items}, nil
}

func (c *cMonitor) HostTrend(ctx context.Context, req *v1.HostTrendReq) (*v1.HostTrendRes, error) {
	output, err := monitorservice.Monitor().HostTrend(ctx, &model.MonitorRangeInput{Range: req.Range})
	if err != nil {
		return nil, err
	}
	items := make([]v1.MonitorHostTrendItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.MonitorHostTrendItem{At: item.At, InstanceId: item.InstanceId, Available: item.Available,
			CpuPercent: item.CpuPercent, MemoryPercent: item.MemoryPercent, DiskPercent: item.DiskPercent,
			ProcessCpuPercent: item.ProcessCpuPercent, ProcessMemory: item.ProcessMemory,
			DatabaseAvailable: item.DatabaseAvailable, RedisAvailable: item.RedisAvailable, Message: item.Message})
	}
	return &v1.HostTrendRes{Range: output.Range, Items: items}, nil
}

func (c *cMonitor) AlertRuleList(ctx context.Context, req *v1.AlertRuleListReq) (*v1.AlertRuleListRes, error) {
	output, err := monitorservice.Monitor().AlertRuleList(ctx, &model.MonitorAlertRuleListInput{Page: req.Page, PageSize: req.PageSize,
		Status: req.Status, Metric: req.Metric, Name: req.Name})
	if err != nil {
		return nil, err
	}
	items := make([]v1.MonitorAlertRuleItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, mapMonitorAlertRule(item))
	}
	return &v1.AlertRuleListRes{Items: items, Total: output.Total}, nil
}

func (c *cMonitor) AlertRuleSave(ctx context.Context, req *v1.AlertRuleSaveReq) (*v1.AlertRuleSaveRes, error) {
	id, err := monitorservice.Monitor().AlertRuleSave(ctx, &model.MonitorAlertRuleSaveInput{Id: req.Id, Name: req.Name, Metric: req.Metric,
		Comparator: req.Comparator, Threshold: req.Threshold, WindowMinutes: req.WindowMinutes, ConsecutiveHits: req.ConsecutiveHits,
		CooldownSeconds: req.CooldownSeconds, Channels: req.Channels, Receivers: req.Receivers, SilencedUntil: req.SilencedUntil,
		Status: req.Status, Sort: req.Sort, Remark: req.Remark})
	if err != nil {
		return nil, err
	}
	return &v1.AlertRuleSaveRes{Id: id}, nil
}

func (c *cMonitor) AlertRuleDelete(ctx context.Context, req *v1.AlertRuleDeleteReq) (*v1.AlertRuleDeleteRes, error) {
	return &v1.AlertRuleDeleteRes{}, monitorservice.Monitor().AlertRuleDelete(ctx, req.Ids)
}

func (c *cMonitor) AlertRuleStatus(ctx context.Context, req *v1.AlertRuleStatusReq) (*v1.AlertRuleStatusRes, error) {
	return &v1.AlertRuleStatusRes{}, monitorservice.Monitor().AlertRuleStatus(ctx, req.Ids, req.Status)
}

func (c *cMonitor) AlertRuleSilence(ctx context.Context, req *v1.AlertRuleSilenceReq) (*v1.AlertRuleSilenceRes, error) {
	return &v1.AlertRuleSilenceRes{}, monitorservice.Monitor().AlertRuleSilence(ctx, req.Ids, req.Until)
}

func (c *cMonitor) AlertChannelTest(ctx context.Context, req *v1.AlertChannelTestReq) (*v1.AlertChannelTestRes, error) {
	receiverMasked, err := monitorservice.Monitor().AlertChannelTest(ctx, req.Channel, req.Receiver)
	if err != nil {
		return nil, err
	}
	return &v1.AlertChannelTestRes{ReceiverMasked: receiverMasked}, nil
}

func (c *cMonitor) AlertIncidentList(ctx context.Context, req *v1.AlertIncidentListReq) (*v1.AlertIncidentListRes, error) {
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	output, err := monitorservice.Monitor().AlertIncidentList(ctx, &model.MonitorAlertIncidentListInput{Page: req.Page, PageSize: req.PageSize,
		Status: req.Status, Metric: req.Metric, RuleId: req.RuleId})
	if err != nil {
		return nil, err
	}
	items := make([]v1.MonitorAlertIncidentItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, mapMonitorAlertIncident(item))
	}
	return &v1.AlertIncidentListRes{Items: items, Total: output.Total, TotalCapped: output.TotalCapped}, nil
}

func (c *cMonitor) AlertIncidentDetail(ctx context.Context, req *v1.AlertIncidentDetailReq) (*v1.AlertIncidentDetailRes, error) {
	item, err := monitorservice.Monitor().AlertIncidentDetail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.AlertIncidentDetailRes{Item: mapMonitorAlertIncident(*item)}, nil
}

func (c *cMonitor) AlertIncidentAcknowledge(ctx context.Context, req *v1.AlertIncidentAcknowledgeReq) (*v1.AlertIncidentAcknowledgeRes, error) {
	return &v1.AlertIncidentAcknowledgeRes{}, monitorservice.Monitor().BatchAlertIncidentAcknowledge(ctx, req.Ids)
}

func (c *cMonitor) AlertIncidentResolve(ctx context.Context, req *v1.AlertIncidentResolveReq) (*v1.AlertIncidentResolveRes, error) {
	return &v1.AlertIncidentResolveRes{}, monitorservice.Monitor().AlertIncidentResolve(ctx, req.Id)
}

func mapMonitorAlertRule(item model.MonitorAlertRuleItem) v1.MonitorAlertRuleItem {
	return v1.MonitorAlertRuleItem{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Name: item.Name, Metric: item.Metric, Comparator: item.Comparator,
		Threshold: item.Threshold, WindowMinutes: item.WindowMinutes, ConsecutiveHits: item.ConsecutiveHits,
		CooldownSeconds: item.CooldownSeconds, Channels: item.Channels, Receivers: item.Receivers,
		SilencedUntil: item.SilencedUntil, Status: item.Status, Sort: item.Sort, Remark: item.Remark}
}

func mapMonitorAlertIncident(item model.MonitorAlertIncidentItem) v1.MonitorAlertIncidentItem {
	deliveries := make([]v1.MonitorAlertDeliveryItem, 0, len(item.Deliveries))
	for _, delivery := range item.Deliveries {
		deliveries = append(deliveries, v1.MonitorAlertDeliveryItem{Id: delivery.Id, Channel: delivery.Channel,
			ReceiverMasked: delivery.ReceiverMasked, Status: delivery.Status, RetryCount: delivery.RetryCount,
			ScheduledAt: delivery.ScheduledAt, SentAt: delivery.SentAt, Error: delivery.Error})
	}
	return v1.MonitorAlertIncidentItem{Id: item.Id, RuleId: item.RuleId, RuleName: item.RuleName, Metric: item.Metric,
		Status: item.Status, CurrentValue: item.CurrentValue, ThresholdValue: item.ThresholdValue, StartedAt: item.StartedAt,
		LastSeenAt: item.LastSeenAt, AcknowledgedBy: item.AcknowledgedBy, AcknowledgedAt: item.AcknowledgedAt,
		ResolvedBy: item.ResolvedBy, ResolvedAt: item.ResolvedAt, OccurrenceCount: item.OccurrenceCount,
		Summary: item.Summary, CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt, Deliveries: deliveries}
}
