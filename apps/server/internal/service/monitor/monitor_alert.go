package monitor

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/notification"
	"vogo/internal/security/jobpayload"
	"vogo/internal/security/safelog"
	"vogo/internal/service/audituser"
	notificationservice "vogo/internal/service/notification"
	notificationreceiver "vogo/internal/service/notification/receiver"
	"vogo/internal/tenancy"
	"vogo/internal/utility/batchids"
	"vogo/internal/viewtime"
	"vogo/utility"
)

var monitorAlertMetrics = map[string]struct{}{
	"request.error_rate": {}, "request.p95_ms": {}, "host.cpu_percent": {}, "host.memory_percent": {},
	"host.disk_percent": {}, "database.available": {}, "redis.available": {}, "telemetry.dropped": {},
	"cron.failed_count": {}, "queue.backlog_seconds": {},
}

var monitorAlertComparators = map[string]struct{}{">": {}, ">=": {}, "<": {}, "<=": {}, "=": {}, "!=": {}}
var monitorAlertChannels = map[string]struct{}{"inbox": {}, "email": {}, "webhook": {}}

func monitorAlertInputError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), message)
}

func normalizeMonitorAlertTargets(channels, receivers []string) ([]string, []string, error) {
	channelSeen := map[string]struct{}{}
	normalizedChannels := make([]string, 0, len(channels))
	for _, channel := range channels {
		channel = strings.ToLower(strings.TrimSpace(channel))
		if _, ok := monitorAlertChannels[channel]; !ok {
			return nil, nil, monitorAlertInputError("告警渠道不支持")
		}
		if _, ok := channelSeen[channel]; ok {
			continue
		}
		channelSeen[channel] = struct{}{}
		normalizedChannels = append(normalizedChannels, channel)
	}
	if len(normalizedChannels) == 0 {
		return nil, nil, monitorAlertInputError("至少选择一个告警渠道")
	}

	receiverSeen := map[string]struct{}{}
	normalizedReceivers := make([]string, 0, len(receivers))
	matched := map[string]bool{}
	for _, receiver := range receivers {
		receiver = strings.TrimSpace(receiver)
		channel := notificationreceiver.MonitorReceiverChannel(receiver)
		if channel == "" {
			return nil, nil, monitorAlertInputError("告警接收人格式无效")
		}
		if _, selected := channelSeen[channel]; !selected {
			return nil, nil, monitorAlertInputError("接收人与已选择的告警渠道不匹配")
		}
		if err := notification.ValidateReceiver(channel, receiver); err != nil {
			return nil, nil, monitorAlertInputError(err.Error())
		}
		key := channel + "\x00" + strings.ToLower(receiver)
		if _, ok := receiverSeen[key]; ok {
			continue
		}
		receiverSeen[key] = struct{}{}
		matched[channel] = true
		normalizedReceivers = append(normalizedReceivers, receiver)
	}
	for _, channel := range normalizedChannels {
		if !matched[channel] {
			return nil, nil, monitorAlertInputError("每个告警渠道都必须配置至少一个接收人")
		}
	}
	sort.Strings(normalizedChannels)
	sort.Strings(normalizedReceivers)
	return normalizedChannels, normalizedReceivers, nil
}

func parseMonitorAlertTime(value string) (*gtime.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		parsed, err = time.ParseInLocation("2006-01-02 15:04:05", value, time.Local)
	}
	if err != nil {
		return nil, monitorAlertInputError("静默时间格式无效")
	}
	return gtime.NewFromTime(parsed), nil
}

func (s *sMonitor) AlertRuleList(ctx context.Context, input *model.MonitorAlertRuleListInput) (*model.MonitorAlertRuleListOutput, error) {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.MonitorAlertRuleListOutput{Items: []model.MonitorAlertRuleItem{}}
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		query := dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{TenantId: tenantId})
		if input.Status > 0 {
			query = query.Where(do.MonitorAlertRule{Status: input.Status})
		}
		if input.Metric != "" {
			query = query.Where(do.MonitorAlertRule{Metric: strings.TrimSpace(input.Metric)})
		}
		if input.Name != "" {
			query = query.WhereLike("name", "%"+strings.TrimSpace(input.Name)+"%")
		}
		total, err := query.Count()
		if err != nil {
			return err
		}
		output.Total = total
		var rows []entity.MonitorAlertRule
		if err = query.Order("sort ASC,id DESC").Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			item, err := monitorAlertRuleItem(ctx, row)
			if err != nil {
				return err
			}
			output.Items = append(output.Items, item)
		}
		if err := audituser.FillTx(ctx, tx, tenantId, output.Items, func(item *model.MonitorAlertRuleItem) *model.AuditInfo {
			return &item.AuditInfo
		}); err != nil {
			return err
		}
		return nil
	})
	return output, err
}

func (s *sMonitor) AlertRuleSave(ctx context.Context, input *model.MonitorAlertRuleSaveInput) (int64, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Metric = strings.TrimSpace(input.Metric)
	input.Comparator = strings.TrimSpace(input.Comparator)
	if input.Name == "" {
		return 0, monitorAlertInputError("规则名称不能为空")
	}
	if _, ok := monitorAlertMetrics[input.Metric]; !ok {
		return 0, monitorAlertInputError("告警指标不支持")
	}
	if _, ok := monitorAlertComparators[input.Comparator]; !ok {
		return 0, monitorAlertInputError("比较符不支持")
	}
	if input.WindowMinutes < 1 || input.WindowMinutes > 1440 || input.ConsecutiveHits < 1 || input.ConsecutiveHits > 60 ||
		input.CooldownSeconds < 0 || input.CooldownSeconds > 604800 {
		return 0, monitorAlertInputError("规则窗口、连续命中或冷却时间超出允许范围")
	}
	channels, receivers, err := normalizeMonitorAlertTargets(input.Channels, input.Receivers)
	if err != nil {
		return 0, err
	}
	silencedUntil, err := parseMonitorAlertTime(input.SilencedUntil)
	if err != nil {
		return 0, err
	}
	if input.Status != 1 && input.Status != 2 {
		return 0, monitorAlertInputError("规则状态无效")
	}

	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	ruleId := input.Id
	if ruleId == 0 {
		ruleId = utility.GenID()
	}
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return 0, err
	}
	encrypted, err := jobpayload.EncryptJSONObject(key, tenantId, ruleId, jobpayload.PurposeMonitorAlertRuleReceiver, map[string]any{"values": receivers})
	if err != nil {
		return 0, err
	}
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		data := do.MonitorAlertRule{Name: input.Name, Metric: input.Metric, Comparator: input.Comparator,
			Threshold: input.Threshold, WindowMinutes: input.WindowMinutes, ConsecutiveHits: input.ConsecutiveHits,
			CooldownSeconds: input.CooldownSeconds, Channels: gjson.New(channels), Receivers: gjson.New(encrypted),
			SilencedUntil: silencedUntil, Status: input.Status, Sort: input.Sort, Remark: input.Remark, UpdatedBy: userId}
		if input.Id > 0 {
			result, err := dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{Id: input.Id, TenantId: tenantId}).Data(data).Update()
			if err != nil {
				return err
			}
			affected, _ := result.RowsAffected()
			if affected == 0 {
				return monitorAlertInputError("告警规则不存在")
			}
			return nil
		}
		data.Id = ruleId
		data.TenantId = tenantId
		data.CreatedBy = userId
		_, err := dao.MonitorAlertRule.Ctx(ctx).TX(tx).Data(data).Insert()
		return err
	})
	return ruleId, err
}

func (s *sMonitor) AlertRuleDelete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	now := gtime.Now()
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			result, err := dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{Id: id, TenantId: tenantId}).
				Data(do.MonitorAlertRule{DeletedBy: bizctx.UserID(ctx)}).Update()
			if err != nil {
				return err
			}
			affected, _ := result.RowsAffected()
			if affected == 0 {
				return monitorAlertInputError("告警规则不存在")
			}
			if _, err = dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{Id: id, TenantId: tenantId}).Delete(); err != nil {
				return err
			}
			if _, err = dao.MonitorAlertIncident.Ctx(ctx).TX(tx).
				Where(do.MonitorAlertIncident{TenantId: tenantId, RuleId: id}).WhereIn("status", []string{"firing", "acknowledged"}).
				Data(do.MonitorAlertIncident{Status: "resolved", ResolvedBy: bizctx.UserID(ctx), ResolvedAt: now}).Update(); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *sMonitor) AlertRuleStatus(ctx context.Context, ids []int64, status int) error {
	if status != 1 && status != 2 {
		return monitorAlertInputError("规则状态无效")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		result, err := dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{TenantId: tenantId}).WhereIn("id", ids).
			Data(do.MonitorAlertRule{Status: status, CurrentHits: 0, UpdatedBy: bizctx.UserID(ctx)}).Update()
		if err != nil {
			return err
		}
		affected, _ := result.RowsAffected()
		if affected != int64(len(ids)) {
			return monitorAlertInputError("部分告警规则不存在")
		}
		return nil
	})
}

func (s *sMonitor) AlertRuleSilence(ctx context.Context, id int64, until string) error {
	silencedUntil, err := parseMonitorAlertTime(until)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		result, err := dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{Id: id, TenantId: tenantId}).
			Data(do.MonitorAlertRule{SilencedUntil: silencedUntil, UpdatedBy: bizctx.UserID(ctx)}).Update()
		if err != nil {
			return err
		}
		affected, _ := result.RowsAffected()
		if affected == 0 {
			return monitorAlertInputError("告警规则不存在")
		}
		return nil
	})
}

func (s *sMonitor) AlertChannelTest(ctx context.Context, channel, receiver string) (string, error) {
	channels, receivers, err := normalizeMonitorAlertTargets([]string{channel}, []string{receiver})
	if err != nil {
		return "", err
	}
	channel, receiver = channels[0], receivers[0]
	testID := utility.GenID()
	subject := "[Vogo] 系统监控测试通知"
	content := "这是一条由系统监控告警规则页面发送的测试通知。"
	switch channel {
	case "inbox":
		userID, parseErr := strconv.ParseInt(receiver, 10, 64)
		if parseErr != nil || userID <= 0 {
			return "", monitorAlertInputError("站内信接收人无效")
		}
		err = createMonitorInboxNotice(ctx, bizctx.TenantIDOrDefault(ctx), userID, subject, content)
	case "email":
		err = notification.SendEmail(ctx, receiver, subject, content)
	case "webhook":
		err = notification.SendWebhook(ctx, receiver, strconv.FormatInt(testID, 10), map[string]any{
			"type": "monitor.alert.test", "testId": strconv.FormatInt(testID, 10), "message": content,
		})
	}
	if err != nil {
		g.Log().Warningf(ctx, "测试系统告警渠道失败 channel=%s receiver=%s error=%s", channel, notificationreceiver.MaskMonitorReceiver(receiver), safelog.DiagnosticError(err))
		return "", gerror.NewCode(gcode.CodeInternalError, "测试通知发送失败，请检查渠道配置")
	}
	return notificationreceiver.MaskMonitorReceiver(receiver), nil
}

func monitorAlertRuleItem(ctx context.Context, row entity.MonitorAlertRule) (model.MonitorAlertRuleItem, error) {
	receivers, err := decryptMonitorRuleReceivers(ctx, row)
	if err != nil {
		return model.MonitorAlertRuleItem{}, err
	}
	masked := make([]string, 0, len(receivers))
	for _, receiver := range receivers {
		masked = append(masked, notificationreceiver.MaskMonitorReceiver(receiver))
	}
	return model.MonitorAlertRuleItem{AuditInfo: model.AuditInfo{
		CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy,
		CreatedAt: viewtime.Format(row.CreatedAt), UpdatedAt: viewtime.Format(row.UpdatedAt),
	}, Id: row.Id, Name: row.Name, Metric: row.Metric, Comparator: row.Comparator,
		Threshold: row.Threshold, WindowMinutes: row.WindowMinutes, ConsecutiveHits: row.ConsecutiveHits,
		CooldownSeconds: row.CooldownSeconds, Channels: jsonStrings(row.Channels), Receivers: masked,
		SilencedUntil: viewtime.Format(row.SilencedUntil), Status: row.Status, Sort: row.Sort, Remark: row.Remark}, nil
}

func decryptMonitorRuleReceivers(ctx context.Context, row entity.MonitorAlertRule) ([]string, error) {
	if row.Receivers == nil {
		return []string{}, nil
	}
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return nil, err
	}
	plain, _, err := jobpayload.DecryptJSONObject(key, row.TenantId, row.Id, jobpayload.PurposeMonitorAlertRuleReceiver, row.Receivers.Map())
	if err != nil {
		return nil, err
	}
	return gconv.Strings(plain["values"]), nil
}

func jsonStrings(value *gjson.Json) []string {
	if value == nil {
		return []string{}
	}
	return gconv.Strings(value.Array())
}

func (s *sMonitor) AlertIncidentList(ctx context.Context, input *model.MonitorAlertIncidentListInput) (*model.MonitorAlertIncidentListOutput, error) {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.MonitorAlertIncidentListOutput{Items: []model.MonitorAlertIncidentItem{}}
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		query := dao.MonitorAlertIncident.Ctx(ctx).TX(tx).As("i").LeftJoin("monitor_alert_rule r", "r.id=i.rule_id AND r.tenant_id=i.tenant_id").
			Where("i.tenant_id", tenantId).WhereNull("i.deleted_at")
		if input.Status != "" {
			query = query.Where("i.status", strings.TrimSpace(input.Status))
		}
		if input.Metric != "" {
			query = query.Where("i.metric", strings.TrimSpace(input.Metric))
		}
		if input.RuleId > 0 {
			query = query.Where("i.rule_id", input.RuleId)
		}
		total, err := query.Count()
		if err != nil {
			return err
		}
		output.Total = total
		var rows []struct {
			entity.MonitorAlertIncident
			RuleName string `json:"rule_name"`
		}
		if err = query.Fields("i.*,COALESCE(r.name,'') AS rule_name").Order("i.created_at DESC,i.id DESC").
			Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			output.Items = append(output.Items, monitorIncidentItem(row.MonitorAlertIncident, row.RuleName))
		}
		return nil
	})
	return output, err
}

func (s *sMonitor) AlertIncidentDetail(ctx context.Context, id int64) (*model.MonitorAlertIncidentItem, error) {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	var item model.MonitorAlertIncidentItem
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var row struct {
			entity.MonitorAlertIncident
			RuleName string `json:"rule_name"`
		}
		if err := dao.MonitorAlertIncident.Ctx(ctx).TX(tx).As("i").LeftJoin("monitor_alert_rule r", "r.id=i.rule_id AND r.tenant_id=i.tenant_id").
			Fields("i.*,COALESCE(r.name,'') AS rule_name").Where("i.id", id).Where("i.tenant_id", tenantId).WhereNull("i.deleted_at").Scan(&row); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if row.Id == 0 {
			return monitorAlertInputError("告警事件不存在")
		}
		item = monitorIncidentItem(row.MonitorAlertIncident, row.RuleName)
		var deliveries []entity.MonitorAlertDelivery
		if err := dao.MonitorAlertDelivery.Ctx(ctx).TX(tx).Where(do.MonitorAlertDelivery{TenantId: tenantId, IncidentId: id}).
			Order("created_at DESC").Scan(&deliveries); err != nil {
			return err
		}
		for _, delivery := range deliveries {
			item.Deliveries = append(item.Deliveries, model.MonitorAlertDeliveryItem{Id: delivery.Id, Channel: delivery.Channel,
				ReceiverMasked: delivery.ReceiverMasked, Status: delivery.Status, RetryCount: delivery.RetryCount,
				ScheduledAt: viewtime.Format(delivery.ScheduledAt), SentAt: viewtime.Format(delivery.SentAt), Error: delivery.Error})
		}
		return nil
	})
	return &item, err
}

func monitorIncidentItem(row entity.MonitorAlertIncident, ruleName string) model.MonitorAlertIncidentItem {
	return model.MonitorAlertIncidentItem{Id: row.Id, RuleId: row.RuleId, RuleName: ruleName, Metric: row.Metric,
		Status: row.Status, CurrentValue: row.CurrentValue, ThresholdValue: row.ThresholdValue,
		StartedAt: viewtime.Format(row.StartedAt), LastSeenAt: viewtime.Format(row.LastSeenAt), AcknowledgedBy: row.AcknowledgedBy,
		AcknowledgedAt: viewtime.Format(row.AcknowledgedAt), ResolvedBy: row.ResolvedBy, ResolvedAt: viewtime.Format(row.ResolvedAt),
		OccurrenceCount: row.OccurrenceCount, Summary: row.Summary, CreatedAt: viewtime.Format(row.CreatedAt), UpdatedAt: viewtime.Format(row.UpdatedAt),
		Deliveries: []model.MonitorAlertDeliveryItem{}}
}

func (s *sMonitor) AlertIncidentAcknowledge(ctx context.Context, id int64) error {
	return s.updateAlertIncidentStatus(ctx, id, "acknowledged")
}

func (s *sMonitor) AlertIncidentResolve(ctx context.Context, id int64) error {
	return s.updateAlertIncidentStatus(ctx, id, "resolved")
}

func (s *sMonitor) updateAlertIncidentStatus(ctx context.Context, id int64, status string) error {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		data := do.MonitorAlertIncident{Status: status}
		if status == "acknowledged" {
			data.AcknowledgedBy = bizctx.UserID(ctx)
			data.AcknowledgedAt = gtime.Now()
		} else {
			data.ResolvedBy = bizctx.UserID(ctx)
			data.ResolvedAt = gtime.Now()
		}
		result, err := dao.MonitorAlertIncident.Ctx(ctx).TX(tx).Where(do.MonitorAlertIncident{Id: id, TenantId: tenantId}).
			WhereIn("status", []string{"firing", "acknowledged"}).Data(data).Update()
		if err != nil {
			return err
		}
		affected, _ := result.RowsAffected()
		if affected == 0 {
			return monitorAlertInputError("告警事件不存在或状态已变化")
		}
		return nil
	})
}

func (s *sMonitor) EvaluateAlerts(ctx context.Context) error {
	scopes, err := tenancy.Service().ListTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	// 每条规则单独一个事务：一条出错只回滚它自己，其他规则、其他租户和告警投递照常进行，最后汇总报错。
	var errs []error
	for _, scope := range scopes {
		var rules []entity.MonitorAlertRule
		if err := tenancy.Service().WithTenantContext(ctx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
			return dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{TenantId: scope.Id, Status: 1}).
				Order("sort ASC,id ASC").Scan(&rules)
		}); err != nil {
			errs = append(errs, fmt.Errorf("读取租户 %s 的告警规则失败: %w", scope.Id, err))
			continue
		}
		for _, rule := range rules {
			if err := tenancy.Service().WithTenantContext(ctx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
				return evaluateMonitorAlertRuleTx(ctx, tx, rule)
			}); err != nil {
				errs = append(errs, fmt.Errorf("评估规则 %d 失败: %w", rule.Id, err))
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
		WhereIn("status", []string{"firing", "acknowledged"}).Order("created_at DESC").Limit(1).Scan(&incident); err != nil && !dbmodel.IsNoRows(err) {
		return err
	}
	newIncident := incident.Id == 0
	if newIncident {
		incident = entity.MonitorAlertIncident{Id: utility.GenID(), TenantId: rule.TenantId, RuleId: rule.Id, DedupeKey: dedupeKey,
			Metric: rule.Metric, Status: "firing", CurrentValue: value, ThresholdValue: rule.Threshold,
			StartedAt: gtime.NewFromTime(now), LastSeenAt: gtime.NewFromTime(now), OccurrenceCount: 1,
			Summary: fmt.Sprintf("%s %s %.4f，当前值 %.4f", rule.Metric, rule.Comparator, rule.Threshold, value)}
		if _, err = dao.MonitorAlertIncident.Ctx(ctx).TX(tx).Data(do.MonitorAlertIncident{Id: incident.Id, TenantId: incident.TenantId,
			RuleId: incident.RuleId, DedupeKey: incident.DedupeKey, Metric: incident.Metric, Status: incident.Status,
			CurrentValue: incident.CurrentValue, ThresholdValue: incident.ThresholdValue, StartedAt: incident.StartedAt,
			LastSeenAt: incident.LastSeenAt, OccurrenceCount: incident.OccurrenceCount, Summary: incident.Summary,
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
				OccurrenceCount: incident.OccurrenceCount + 1, Summary: fmt.Sprintf("%s 当前值 %.4f", rule.Metric, value)}).Update(); err != nil {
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
		histograms, err := monitorHistogramTx(ctx, tx, `SELECT '' AS key,bucket.ordinality::int AS ord,SUM(bucket.value::bigint) AS count
			FROM monitor_request_bucket source CROSS JOIN LATERAL jsonb_array_elements_text(source.duration_buckets) WITH ORDINALITY AS bucket(value,ordinality)
			WHERE source.tenant_id=$1 AND source.bucket_at >= $2 GROUP BY bucket.ordinality`, rule.TenantId, since)
		if err != nil {
			return 0, false, err
		}
		histogram := histograms[""]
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
		var row struct {
			Available *bool `json:"available"`
		}
		query := fmt.Sprintf("SELECT %s AS available FROM public.monitor_host_sample ORDER BY sampled_at DESC LIMIT 1", field)
		if err := tx.Ctx(ctx).Raw(query).Scan(&row); err != nil && !dbmodel.IsNoRows(err) {
			return 0, false, err
		}
		if row.Available == nil {
			return 0, false, nil
		}
		if *row.Available {
			return 1, true, nil
		}
		return 0, true, nil
	case "telemetry.dropped":
		return float64(MonitorTelemetry().Dropped()), true, nil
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
		return 0, false, monitorAlertInputError("告警指标不支持")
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

func createMonitorAlertDeliveriesTx(ctx context.Context, tx gdb.TX, rule entity.MonitorAlertRule, incident entity.MonitorAlertIncident) error {
	receivers, err := decryptMonitorRuleReceivers(ctx, rule)
	if err != nil {
		return err
	}
	channels := jsonStrings(rule.Channels)
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return err
	}
	for _, channel := range channels {
		for _, receiver := range receivers {
			if notificationreceiver.MonitorReceiverChannel(receiver) != channel {
				continue
			}
			deliveryId := utility.GenID()
			ciphertext, err := jobpayload.EncryptText(key, rule.TenantId, deliveryId, jobpayload.PurposeMonitorAlertDeliveryReceiver, receiver)
			if err != nil {
				return err
			}
			if _, err = dao.MonitorAlertDelivery.Ctx(ctx).TX(tx).Data(do.MonitorAlertDelivery{Id: deliveryId, TenantId: rule.TenantId,
				IncidentId: incident.Id, Channel: channel, ReceiverCiphertext: ciphertext, ReceiverMasked: notificationreceiver.MaskMonitorReceiver(receiver),
				Status: "queued", ScheduledAt: gtime.Now()}).Insert(); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *sMonitor) ProcessAlertDeliveries(ctx context.Context) error {
	scopes, err := tenancy.Service().ListTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	var errs []error
	for _, scope := range scopes {
		var deliveries []entity.MonitorAlertDelivery
		if err := tenancy.Service().WithTenantContext(ctx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
			// 进程在发送途中退出时投递会停在 sending；超时的按失败处理，按重试次数重新排队。
			if _, err := tx.ExecContext(ctx, `UPDATE monitor_alert_delivery SET status='failed', retry_count=retry_count+1,
				error='发送超时，已重新排队', updated_at=NOW() WHERE tenant_id=$1 AND status='sending' AND updated_at < $2`,
				scope.Id, time.Now().Add(-monitorAlertSendingTimeout)); err != nil {
				return err
			}
			return tx.Ctx(ctx).GetScan(&deliveries, `WITH candidate AS (
				SELECT id FROM monitor_alert_delivery WHERE tenant_id=$1 AND status IN ('queued','failed') AND scheduled_at <= NOW()
				AND retry_count < 5 ORDER BY scheduled_at,id FOR UPDATE SKIP LOCKED LIMIT 20)
				UPDATE monitor_alert_delivery delivery SET status='sending',updated_at=NOW() FROM candidate
				WHERE delivery.id=candidate.id RETURNING delivery.*`, scope.Id)
		}); err != nil {
			errs = append(errs, err)
			continue
		}
		for _, delivery := range deliveries {
			deliveryErr := deliverMonitorAlert(ctx, delivery)
			if err := updateMonitorAlertDelivery(ctx, scope.Id, delivery, deliveryErr); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// monitorAlertSendingTimeout 是一次投递发送的最长时间，超过仍停在 sending 的视为中断。
const monitorAlertSendingTimeout = 10 * time.Minute

func deliverMonitorAlert(ctx context.Context, delivery entity.MonitorAlertDelivery) error {
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return err
	}
	receiver, _, err := jobpayload.DecryptText(key, delivery.TenantId, delivery.Id, jobpayload.PurposeMonitorAlertDeliveryReceiver, delivery.ReceiverCiphertext)
	if err != nil {
		return err
	}
	var incident entity.MonitorAlertIncident
	if err = tenancy.Service().WithTenantContext(ctx, delivery.TenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := dao.MonitorAlertIncident.Ctx(ctx).TX(tx).Where(do.MonitorAlertIncident{Id: delivery.IncidentId, TenantId: delivery.TenantId}).Scan(&incident); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		return nil
	}); err != nil {
		return err
	}
	if incident.Id == 0 {
		return fmt.Errorf("告警事件不存在")
	}
	subject := "[Vogo] 系统监控告警"
	content := incident.Summary
	switch delivery.Channel {
	case "inbox":
		userId, err := strconv.ParseInt(receiver, 10, 64)
		if err != nil || userId <= 0 {
			return fmt.Errorf("站内信接收人无效")
		}
		return createMonitorInboxNotice(ctx, delivery.TenantId, userId, subject, content)
	case "email":
		return notification.SendEmail(ctx, receiver, subject, content)
	case "webhook":
		return notification.SendWebhook(ctx, receiver, strconv.FormatInt(delivery.Id, 10), map[string]any{
			"incidentId": strconv.FormatInt(incident.Id, 10), "metric": incident.Metric, "status": incident.Status,
			"currentValue": incident.CurrentValue, "threshold": incident.ThresholdValue, "summary": incident.Summary,
		})
	default:
		return fmt.Errorf("不支持的告警渠道")
	}
}

func createMonitorInboxNotice(ctx context.Context, tenantId string, userId int64, title, content string) error {
	return notificationservice.Notice().RecordSystemInbox(ctx, tenantId, "system", "", userId, title, content)
}

func updateMonitorAlertDelivery(ctx context.Context, tenantId string, delivery entity.MonitorAlertDelivery, deliveryErr error) error {
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		data := do.MonitorAlertDelivery{Status: "sent", SentAt: gtime.Now(), Error: ""}
		if deliveryErr != nil {
			retryCount := delivery.RetryCount + 1
			data.Status = "failed"
			data.RetryCount = retryCount
			data.ScheduledAt = gtime.NewFromTime(time.Now().Add(time.Duration(min(900, 10*(1<<min(retryCount-1, 6)))) * time.Second))
			data.Error = sanitizeMonitorDeliveryError(deliveryErr)
		}
		_, err := dao.MonitorAlertDelivery.Ctx(ctx).TX(tx).Where(do.MonitorAlertDelivery{Id: delivery.Id, TenantId: tenantId, Status: "sending"}).Data(data).Update()
		return err
	})
}

func sanitizeMonitorDeliveryError(err error) string {
	if err == nil {
		return ""
	}
	message := strings.TrimSpace(safelog.DiagnosticError(err))
	if message == "" || len(message) > 255 || strings.ContainsAny(message, "\r\n") {
		return "告警发送失败"
	}
	return message
}

func EvaluateMonitorAlertsCron(ctx context.Context) error {
	return Monitor().EvaluateAlerts(ctx)
}
