package monitor

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility/viewtime"
)

func (s *MonitorService) AlertIncidentList(ctx context.Context, input *model.MonitorAlertIncidentListInput) (*model.MonitorAlertIncidentListOutput, error) {
	// 页面列表：总数先数到 pgmodel.ListTotalCap 条，真实总数由页面再请求一次（告警事件只增不减，一个租户能有几百万条）。
	ctx = pgmodel.WithCappedListTotal(ctx)
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.MonitorAlertIncidentListOutput{Items: []model.MonitorAlertIncidentItem{}}
	err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		query := dao.MonitorAlertIncident.Ctx(ctx).TX(tx).As("i").LeftJoin("monitor_alert_rule r", "r.id=i.rule_id AND r.tenant_id=i.tenant_id").
			Where("i.tenant_id", tenantId)
		if input.Status != "" {
			query = query.Where("i.status", strings.TrimSpace(input.Status))
		}
		if input.Metric != "" {
			query = query.Where("i.metric", strings.TrimSpace(input.Metric))
		}
		if input.RuleId > 0 {
			query = query.Where("i.rule_id", input.RuleId)
		}
		total, totalCapped, err := pgmodel.ListTotal(ctx, query)
		if err != nil {
			return err
		}
		output.Total, output.TotalCapped = total, totalCapped
		var rows []struct {
			entity.MonitorAlertIncident
			RuleName string `json:"rule_name"`
		}
		page, err := pgmodel.LargePage(query, "i.id", "i.created_at DESC, i.id DESC", pgmodel.ListPage{Page: input.Page, Size: input.PageSize, Total: total, TotalCapped: totalCapped})
		if err != nil {
			return err
		}
		if err = page.Fields("i.*,COALESCE(r.name,'') AS rule_name").Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			output.Items = append(output.Items, monitorIncidentItem(ctx, row.MonitorAlertIncident, row.RuleName))
		}
		return nil
	})
	return output, err
}

func (s *MonitorService) AlertIncidentDetail(ctx context.Context, id int64) (*model.MonitorAlertIncidentItem, error) {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	var item model.MonitorAlertIncidentItem
	err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var row struct {
			entity.MonitorAlertIncident
			RuleName string `json:"rule_name"`
		}
		if err := dao.MonitorAlertIncident.Ctx(ctx).TX(tx).As("i").LeftJoin("monitor_alert_rule r", "r.id=i.rule_id AND r.tenant_id=i.tenant_id").
			Fields("i.*,COALESCE(r.name,'') AS rule_name").Where("i.id", id).Where("i.tenant_id", tenantId).Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if row.Id == 0 {
			return monitorAlertInputError("monitor.incident_not_found")
		}
		item = monitorIncidentItem(ctx, row.MonitorAlertIncident, row.RuleName)
		var deliveries []entity.MonitorAlertDelivery
		if err := dao.MonitorAlertDelivery.Ctx(ctx).TX(tx).Where(do.MonitorAlertDelivery{TenantId: tenantId, IncidentId: id}).
			Order("created_at DESC,id DESC").Limit(monitorAlertDetailDeliveryLimit).Scan(&deliveries); err != nil {
			return err
		}
		for _, delivery := range deliveries {
			item.Deliveries = append(item.Deliveries, model.MonitorAlertDeliveryItem{Id: delivery.Id, Kind: delivery.Kind, Channel: delivery.Channel,
				ReceiverMasked: delivery.ReceiverMasked, Status: delivery.Status, RetryCount: delivery.RetryCount,
				ScheduledAt: viewtime.Format(delivery.ScheduledAt), SentAt: viewtime.Format(delivery.SentAt),
				Error: i18n.Stored(ctx, delivery.Error, storedParamsJSON(delivery.TextParams))})
		}
		return nil
	})
	return &item, err
}

// monitorIncidentItem 组装告警事件，摘要按查看人的语言渲染。
func monitorIncidentItem(ctx context.Context, row entity.MonitorAlertIncident, ruleName string) model.MonitorAlertIncidentItem {
	return model.MonitorAlertIncidentItem{Id: row.Id, RuleId: row.RuleId, RuleName: ruleName, Metric: row.Metric,
		Status: row.Status, CurrentValue: row.CurrentValue, ThresholdValue: row.ThresholdValue,
		StartedAt: viewtime.Format(row.StartedAt), LastSeenAt: viewtime.Format(row.LastSeenAt), AcknowledgedBy: row.AcknowledgedBy,
		AcknowledgedAt: viewtime.Format(row.AcknowledgedAt), ResolvedBy: row.ResolvedBy, ResolvedAt: viewtime.Format(row.ResolvedAt),
		OccurrenceCount: row.OccurrenceCount, Summary: i18n.Stored(ctx, row.Summary, storedParamsJSON(row.TextParams)), CreatedAt: viewtime.Format(row.CreatedAt), UpdatedAt: viewtime.Format(row.UpdatedAt),
		Deliveries: []model.MonitorAlertDeliveryItem{}}
}

func (s *MonitorService) AlertIncidentAcknowledge(ctx context.Context, id int64) error {
	return s.updateAlertIncidentStatus(ctx, id, "acknowledged")
}

func (s *MonitorService) AlertIncidentResolve(ctx context.Context, id int64) error {
	return s.updateAlertIncidentStatus(ctx, id, "resolved")
}

func (s *MonitorService) updateAlertIncidentStatus(ctx context.Context, id int64, status string) error {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	return tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		states := []string{"firing"}
		data := do.MonitorAlertIncident{Status: status}
		if status == "acknowledged" {
			data.AcknowledgedBy = bizctx.UserID(ctx)
			data.AcknowledgedAt = gtime.Now()
		} else {
			states = append(states, "acknowledged")
			data.ResolvedBy = bizctx.UserID(ctx)
			data.ResolvedAt = gtime.Now()
		}
		result, err := dao.MonitorAlertIncident.Ctx(ctx).TX(tx).Where(do.MonitorAlertIncident{Id: id, TenantId: tenantId}).
			WhereIn("status", states).Data(data).Update()
		if err != nil {
			return err
		}
		affected, _ := result.RowsAffected()
		if affected == 0 {
			return monitorAlertInputError("monitor.incident_changed")
		}
		return nil
	})
}

func (s *MonitorService) BatchAlertIncidentAcknowledge(ctx context.Context, ids []int64) error {
	return tenancy.Batch(ctx, ids, s.AlertIncidentAcknowledge)
}
