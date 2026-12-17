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
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/notification"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/alertmail"
	"vogo/internal/service/audituser"
	notificationreceiver "vogo/internal/service/notification/receiver"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
	"vogo/utility/viewtime"
)

var monitorAlertMetrics = map[string]struct{}{
	"request.error_rate": {}, "request.p95_ms": {}, "host.cpu_percent": {}, "host.memory_percent": {},
	"host.disk_percent": {}, "database.available": {}, "redis.available": {}, "telemetry.dropped": {},
	"cron.failed_count": {}, "queue.backlog_seconds": {},
}

const (
	// maxTenantMonitorAlertRules 是单个租户未删除的监控告警规则上限（含停用的规则，它们随时可以重新启用）。
	// 规则每分钟逐条评估，数量有界才能让一个租户占用的评估时间有界；取值与任务中心告警规则上限一致。
	maxTenantMonitorAlertRules = 100
	// minMonitorAlertCooldownSeconds 是同一条规则两次通知的最短间隔，防止持续成立的规则每分钟都向全部接收人投递；
	// 取值与任务中心告警的最短冷却一致。
	minMonitorAlertCooldownSeconds = 60
	// monitorAlertDetailDeliveryLimit 是事件详情返回的最近投递条数。持续告警的事件会不断新增投递，详情只看最近的。
	monitorAlertDetailDeliveryLimit = 100
)

// 系统监控告警存数据库的密文绑定的用途：同一份密文换了用途、租户或对象编号就解不开。
const (
	// PurposeMonitorAlertRuleReceiver 是告警规则的接收人列表（monitor_alert_rule.receivers），对象编号是规则编号。
	PurposeMonitorAlertRuleReceiver = "monitor_alert_rule.receivers"
	// PurposeMonitorAlertDeliveryReceiver 是投递的接收人（monitor_alert_delivery.receiver_ciphertext），对象编号是投递编号。
	PurposeMonitorAlertDeliveryReceiver = "monitor_alert_delivery.receiver"
)

func init() {
	envelope.RegisterField(envelope.Field{Table: "shared.monitor_alert_rule", Column: "receivers", JSON: true})
	envelope.RegisterField(envelope.Field{Table: "shared.monitor_alert_delivery", Column: "receiver_ciphertext"})
}

var monitorAlertComparators = map[string]struct{}{">": {}, ">=": {}, "<": {}, "<=": {}, "=": {}, "!=": {}}
var monitorAlertChannels = map[string]struct{}{"inbox": {}, "email": {}, "webhook": {}}

// 告警事件摘要存编码和参数（指标、比较符、阈值、当前值），读出时按查看人的语言渲染。
const (
	monitorAlertSummaryKey       = "monitor.alert_summary"
	monitorAlertSummaryRepeatKey = "monitor.alert_summary_repeat"
)

// 规则停用、删除时取消投递写进投递记录的原因。
const (
	monitorDeliveryRuleDisabledKey = "monitor.delivery_cancelled_rule_disabled"
	monitorDeliveryRuleDeletedKey  = "monitor.delivery_cancelled_rule_deleted"
)

// monitorAlertInputError 创建系统告警的输入报错；key 是翻译表里的编码（monitor.*）。
func monitorAlertInputError(key string) error {
	return inputerror.Invalid(key)
}

func normalizeMonitorAlertTargets(channels, receivers []string) ([]string, []string, error) {
	channelSeen := map[string]struct{}{}
	normalizedChannels := make([]string, 0, len(channels))
	for _, channel := range channels {
		channel = strings.ToLower(strings.TrimSpace(channel))
		if _, ok := monitorAlertChannels[channel]; !ok {
			return nil, nil, monitorAlertInputError("monitor.channel_unsupported")
		}
		if _, ok := channelSeen[channel]; ok {
			continue
		}
		channelSeen[channel] = struct{}{}
		normalizedChannels = append(normalizedChannels, channel)
	}
	if len(normalizedChannels) == 0 {
		return nil, nil, monitorAlertInputError("monitor.channel_required")
	}

	receiverSeen := map[string]struct{}{}
	normalizedReceivers := make([]string, 0, len(receivers))
	matched := map[string]bool{}
	for _, receiver := range receivers {
		receiver = strings.TrimSpace(receiver)
		channel := notificationreceiver.MonitorReceiverChannel(receiver)
		if channel == "" {
			return nil, nil, monitorAlertInputError("monitor.receiver_invalid")
		}
		if _, selected := channelSeen[channel]; !selected {
			return nil, nil, monitorAlertInputError("monitor.receiver_channel_mismatch")
		}
		if err := notification.ValidateReceiver(channel, receiver); err != nil {
			return nil, nil, err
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
			return nil, nil, monitorAlertInputError("monitor.channel_receiver_missing")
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
		return nil, monitorAlertInputError("monitor.silenced_until_invalid")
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
			query = query.WhereLike("name", pgmodel.LikeContains(strings.TrimSpace(input.Name)))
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
		return 0, monitorAlertInputError("monitor.rule_name_required")
	}
	if _, ok := monitorAlertMetrics[input.Metric]; !ok {
		return 0, monitorAlertInputError("monitor.metric_unsupported")
	}
	if _, ok := monitorAlertComparators[input.Comparator]; !ok {
		return 0, monitorAlertInputError("monitor.comparator_unsupported")
	}
	if input.WindowMinutes < 1 || input.WindowMinutes > 1440 || input.ConsecutiveHits < 1 || input.ConsecutiveHits > 60 ||
		input.CooldownSeconds < minMonitorAlertCooldownSeconds || input.CooldownSeconds > 604800 {
		return 0, monitorAlertInputError("monitor.rule_range_invalid")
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
		return 0, monitorAlertInputError("monitor.rule_status_invalid")
	}

	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	// 与权限中间件的约定一致：id 不大于 0 一律按新建处理，由服务端生成 ID。
	ruleId := input.Id
	if ruleId <= 0 {
		ruleId = snowflake.GenID()
	}
	encrypted, err := envelope.EncryptJSONObject(ctx, tenantId, ruleId, PurposeMonitorAlertRuleReceiver, map[string]any{"values": receivers})
	if err != nil {
		return 0, err
	}
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		data := do.MonitorAlertRule{Name: input.Name, Metric: input.Metric, Comparator: input.Comparator,
			Threshold: input.Threshold, WindowMinutes: input.WindowMinutes, ConsecutiveHits: input.ConsecutiveHits,
			CooldownSeconds: input.CooldownSeconds, Channels: gjson.New(channels), Receivers: gjson.New(encrypted),
			SilencedUntil: silencedUntil, Status: input.Status, Sort: input.Sort, Remark: input.Remark, UpdatedBy: userId}
		if err := alertmail.EnsureTenantUserEmailsTx(ctx, tx, tenantId, monitorEmailReceivers(receivers)); err != nil {
			return err
		}
		if input.Id > 0 {
			result, err := dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{Id: input.Id, TenantId: tenantId}).Data(data).Update()
			if err != nil {
				return err
			}
			affected, _ := result.RowsAffected()
			if affected == 0 {
				return monitorAlertInputError("monitor.rule_not_found")
			}
			if input.Status != 1 {
				return cancelMonitorRuleDeliveriesTx(ctx, tx, tenantId, []int64{input.Id}, monitorDeliveryRuleDisabledKey)
			}
			return nil
		}
		if err := ensureMonitorAlertRuleCapacityTx(ctx, tx, tenantId); err != nil {
			return err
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
			row, err := dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{Id: id, TenantId: tenantId}).Fields("id").LockUpdate().One()
			if err != nil {
				return err
			}
			if row.IsEmpty() {
				return monitorAlertInputError("monitor.rule_not_found")
			}
			// 告警事件是历史引用，不拦；进行中的事件在下面改为已解决。
			if err = relations.ValidateDeletedDataReferences(ctx, tx, "monitor_alert_rule", id, true); err != nil {
				return err
			}
			if _, err = dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{Id: id, TenantId: tenantId}).
				Data(do.MonitorAlertRule{DeletedBy: bizctx.UserID(ctx)}).Update(); err != nil {
				return err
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
		return cancelMonitorRuleDeliveriesTx(ctx, tx, tenantId, ids, monitorDeliveryRuleDeletedKey)
	})
}

func (s *sMonitor) AlertRuleStatus(ctx context.Context, ids []int64, status int) error {
	if status != 1 && status != 2 {
		return monitorAlertInputError("monitor.rule_status_invalid")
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
			return monitorAlertInputError("monitor.rules_partially_missing")
		}
		if status != 1 {
			return cancelMonitorRuleDeliveriesTx(ctx, tx, tenantId, ids, monitorDeliveryRuleDisabledKey)
		}
		return nil
	})
}

func (s *sMonitor) AlertRuleSilence(ctx context.Context, ids []int64, until string) error {
	silencedUntil, err := parseMonitorAlertTime(until)
	if err != nil {
		return err
	}
	ids, err = batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		rules := dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{TenantId: tenant}).WhereIn("id", ids)
		found, err := rules.Clone().Fields("id").OrderAsc("id").LockUpdate().Array()
		if err != nil {
			return err
		}
		if len(found) != len(ids) {
			return monitorAlertInputError("monitor.rule_not_found")
		}
		// do 的时间指针为 nil 时 ORM 会忽略该列。取消静默必须显式清空已有截止时间。
		if silencedUntil == nil {
			columns := dao.MonitorAlertRule.Columns()
			rules = rules.Data(columns.SilencedUntil, gdb.Raw("NULL"), columns.UpdatedBy, bizctx.UserID(ctx))
		} else {
			rules = rules.Data(do.MonitorAlertRule{SilencedUntil: silencedUntil, UpdatedBy: bizctx.UserID(ctx)})
		}
		result, err := rules.Update()
		return pgmodel.RequireAffected(result, err, len(ids), "monitor.rule_not_found")
	})
}

func (s *sMonitor) AlertChannelTest(ctx context.Context, channel, receiver string) (string, error) {
	channels, receivers, err := normalizeMonitorAlertTargets([]string{channel}, []string{receiver})
	if err != nil {
		return "", err
	}
	channel, receiver = channels[0], receivers[0]
	tenantId := bizctx.TenantIDOrDefault(ctx)
	// 站内信存编码，按收信人的语言显示；邮件、Webhook 的收件人不一定是操作人，按默认语言发出。
	text := monitorTestText()
	subject, content := outboundMonitorText(text)
	switch channel {
	case "inbox":
		userID, parseErr := strconv.ParseInt(receiver, 10, 64)
		if parseErr != nil || userID <= 0 {
			return "", monitorAlertInputError("monitor.inbox_receiver_invalid")
		}
		err = createMonitorInboxNotice(ctx, tenantId, userID, text)
	case "email":
		var reserved int64
		if reserved, err = reserveMonitorTestEmail(ctx, tenantId, receiver); err != nil {
			return "", err
		}
		err = notification.SendEmail(ctx, receiver, subject, content)
		// 请求被取消时邮件可能已经发出，结果仍要记下来，否则这封邮件不再计入额度。
		finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		finishErr := finishMonitorTestEmail(finishCtx, tenantId, reserved, err)
		cancel()
		if finishErr != nil {
			g.Log().Warningf(ctx, "记录系统告警测试邮件结果失败 delivery=%d error=%s", reserved, safelog.DiagnosticError(finishErr))
		}
	case "webhook":
		testID := strconv.FormatInt(snowflake.GenID(), 10)
		err = notification.SendWebhook(ctx, receiver, testID, map[string]any{
			"type": "monitor.alert.test", "testId": testID, "message": content,
		})
	}
	if err != nil {
		g.Log().Warningf(ctx, "测试系统告警渠道失败 channel=%s receiver=%s error=%s", channel, notificationreceiver.MaskMonitorReceiver(receiver), safelog.DiagnosticError(err))
		return "", inputerror.New(gcode.CodeInternalError.Code(), "monitor.test_send_failed")
	}
	return notificationreceiver.MaskMonitorReceiver(receiver), nil
}

// monitorEmailReceivers 返回接收人中的邮箱。
func monitorEmailReceivers(receivers []string) []string {
	emails := make([]string, 0, len(receivers))
	for _, receiver := range receivers {
		if notificationreceiver.MonitorReceiverChannel(receiver) == "email" {
			emails = append(emails, receiver)
		}
	}
	return emails
}

// ensureMonitorAlertRuleCapacityTx 在多出一条有效规则（新建或回收站恢复）之前检查租户的未删除规则数。
// 先取租户级事务锁再计数，并发的新建和恢复不会一起越过上限；锁随事务结束释放。
func ensureMonitorAlertRuleCapacityTx(ctx context.Context, tx gdb.TX, tenantId string) error {
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", tenantId+":monitor-alert-rule-quota"); err != nil {
		return err
	}
	count, err := dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{TenantId: tenantId}).Count()
	if err != nil {
		return err
	}
	if count >= maxTenantMonitorAlertRules {
		return inputerror.Invalid("monitor.rule_limit_reached", i18n.Params{"max": maxTenantMonitorAlertRules})
	}
	return nil
}

// cancelMonitorRuleDeliveriesTx 取消规则排队中和等待重试的投递：规则删除或停用后不再对外发送。正在发送的投递不动。
// reasonKey 是写进投递记录的原因编码。
func cancelMonitorRuleDeliveriesTx(ctx context.Context, tx gdb.TX, tenantId string, ruleIds []int64, reasonKey string) error {
	incidents := dao.MonitorAlertIncident.Ctx(ctx).TX(tx).Fields("id").
		Where(do.MonitorAlertIncident{TenantId: tenantId}).WhereIn("rule_id", ruleIds)
	_, err := dao.MonitorAlertDelivery.Ctx(ctx).TX(tx).Where(do.MonitorAlertDelivery{TenantId: tenantId}).
		WhereIn("status", []string{"queued", "failed"}).WhereIn("incident_id", incidents).
		Data(do.MonitorAlertDelivery{Status: "cancelled", Error: reasonKey, TextParams: i18n.ParamsJSON(nil)}).Update()
	return err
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
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}, Id: row.Id, Name: row.Name, Metric: row.Metric, Comparator: row.Comparator,
		Threshold: row.Threshold, WindowMinutes: row.WindowMinutes, ConsecutiveHits: row.ConsecutiveHits,
		CooldownSeconds: row.CooldownSeconds, Channels: jsonStrings(row.Channels), Receivers: masked,
		SilencedUntil: viewtime.Format(row.SilencedUntil), Status: row.Status, Sort: row.Sort, Remark: row.Remark}, nil
}

func decryptMonitorRuleReceivers(ctx context.Context, row entity.MonitorAlertRule) ([]string, error) {
	if row.Receivers == nil {
		return []string{}, nil
	}
	plain, err := envelope.DecryptJSONObject(ctx, row.TenantId, row.Id, PurposeMonitorAlertRuleReceiver, row.Receivers.Map())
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
	// 页面列表：总数只数到 pgmodel.ListTotalCap 条，只能翻看前面这些（告警事件只增不减，一个租户能有几百万条）。
	ctx = pgmodel.WithCappedListTotal(ctx)
	if err := pgmodel.CheckListPage(ctx, input.Page, input.PageSize); err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.MonitorAlertIncidentListOutput{Items: []model.MonitorAlertIncidentItem{}}
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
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
		if err = query.Fields("i.*,COALESCE(r.name,'') AS rule_name").Order("i.created_at DESC,i.id DESC").
			Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			output.Items = append(output.Items, monitorIncidentItem(ctx, row.MonitorAlertIncident, row.RuleName))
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
			item.Deliveries = append(item.Deliveries, model.MonitorAlertDeliveryItem{Id: delivery.Id, Channel: delivery.Channel,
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

func (s *sMonitor) AlertIncidentAcknowledge(ctx context.Context, id int64) error {
	return s.updateAlertIncidentStatus(ctx, id, "acknowledged")
}

func (s *sMonitor) AlertIncidentResolve(ctx context.Context, id int64) error {
	return s.updateAlertIncidentStatus(ctx, id, "resolved")
}

func (s *sMonitor) updateAlertIncidentStatus(ctx context.Context, id int64, status string) error {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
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

// EvaluateAlerts 评估启用租户的告警规则，再投递告警。停用、过期和宽限期的租户不评估也不投递，
// 与任务中心只处理启用租户一致；它们排队中的投递在租户重新启用后继续。
func (s *sMonitor) EvaluateAlerts(ctx context.Context) error {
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
				Order("sort ASC,id ASC").Scan(&rules)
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
	return Monitor().EvaluateAlerts(ctx)
}

func (s *sMonitor) BatchAlertIncidentAcknowledge(ctx context.Context, ids []int64) error {
	return tenancy.Service().Batch(ctx, ids, s.AlertIncidentAcknowledge)
}
