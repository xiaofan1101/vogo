package monitor

import (
	"context"
	"slices"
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

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/botplatform"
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
	"vogo/internal/service/alertbot"
	"vogo/internal/service/alertmail"
	"vogo/internal/service/audituser"
	notificationreceiver "vogo/internal/service/notification/receiver"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
	"vogo/utility/viewtime"
)

// monitorAlertMetrics 是支持的告警指标和指标名称的编码；名称与前端 operations.alert.metrics 一致。
var monitorAlertMetrics = map[string]string{
	"request.error_rate":    "monitor.metric_name_request_error_rate",
	"request.p95_ms":        "monitor.metric_name_request_p95_ms",
	"host.cpu_percent":      "monitor.metric_name_host_cpu_percent",
	"host.memory_percent":   "monitor.metric_name_host_memory_percent",
	"host.disk_percent":     "monitor.metric_name_host_disk_percent",
	"database.available":    "monitor.metric_name_database_available",
	"redis.available":       "monitor.metric_name_redis_available",
	"telemetry.dropped":     "monitor.metric_name_telemetry_dropped",
	"cron.failed_count":     "monitor.metric_name_cron_failed_count",
	"queue.backlog_seconds": "monitor.metric_name_queue_backlog_seconds",
}

// monitorIncidentStatusNames 是告警事件状态到名称编码的对照；名称与前端 operations.alert 一致。
var monitorIncidentStatusNames = map[string]string{
	"firing":       "monitor.incident_status_name_firing",
	"acknowledged": "monitor.incident_status_name_acknowledged",
	"resolved":     "monitor.incident_status_name_resolved",
}

// AlertMetricName 按请求语言返回告警指标的名称。
func AlertMetricName(ctx context.Context, metric string) string {
	return i18n.T(ctx, monitorAlertMetrics[metric], nil)
}

// AlertIncidentStatusName 按请求语言返回告警事件状态的名称。
func AlertIncidentStatusName(ctx context.Context, status string) string {
	return i18n.T(ctx, monitorIncidentStatusNames[status], nil)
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
var monitorAlertChannels = map[string]struct{}{"inbox": {}, "email": {}, "webhook": {}, alertbot.Channel: {}}

// 告警事件摘要存编码和参数（指标、比较符、阈值、当前值），读出时按查看人的语言渲染。
const (
	monitorAlertSummaryKey           = "monitor.alert_summary"
	monitorAlertSummaryNodeKey       = "monitor.alert_summary_node"
	monitorAlertSummaryRepeatKey     = "monitor.alert_summary_repeat"
	monitorAlertSummaryRepeatNodeKey = "monitor.alert_summary_repeat_node"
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
	// 机器人渠道的接收方另外选（bot_ids、bot_user_ids），不在这份接收人里。
	_, usesBot := channelSeen[alertbot.Channel]
	if len(receivers) == 0 && (!usesBot || len(normalizedChannels) > 1) {
		return nil, nil, monitorAlertInputError("monitor.receiver_required")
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
		if channel == "webhook" && botplatform.IsGroupBotURL(receiver) {
			return nil, nil, monitorAlertInputError("alert_bot.webhook_is_group_bot")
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
		if channel != alertbot.Channel && !matched[channel] {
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

func (s *MonitorService) AlertRuleList(ctx context.Context, input *model.MonitorAlertRuleListInput) (*model.MonitorAlertRuleListOutput, error) {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.MonitorAlertRuleListOutput{Items: []model.MonitorAlertRuleItem{}}
	err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		query := dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{TenantId: tenantId})
		if input.Status > 0 {
			query = query.Where(do.MonitorAlertRule{Status: input.Status})
		}
		if input.Metric != "" {
			query = query.Where(do.MonitorAlertRule{Metric: strings.TrimSpace(input.Metric)})
		}
		if input.Name != "" {
			query = query.Where("name ILIKE ?", pgmodel.LikeContains(strings.TrimSpace(input.Name)))
		}
		total, err := query.Count()
		if err != nil {
			return err
		}
		output.Total = total
		var rows []entity.MonitorAlertRule
		if err = query.Order("id DESC").Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&rows); err != nil {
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

func prepareMonitorAlertRule(ctx context.Context, tenantId string, ruleId int64, input *model.MonitorAlertRuleCreateInput) (do.MonitorAlertRule, []string, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Metric = strings.TrimSpace(input.Metric)
	input.Comparator = strings.TrimSpace(input.Comparator)
	if input.Name == "" {
		return do.MonitorAlertRule{}, nil, monitorAlertInputError("monitor.rule_name_required")
	}
	if _, ok := monitorAlertMetrics[input.Metric]; !ok {
		return do.MonitorAlertRule{}, nil, monitorAlertInputError("monitor.metric_unsupported")
	}
	if _, ok := monitorAlertComparators[input.Comparator]; !ok {
		return do.MonitorAlertRule{}, nil, monitorAlertInputError("monitor.comparator_unsupported")
	}
	if input.WindowMinutes < 1 || input.WindowMinutes > 1440 || input.ConsecutiveHits < 1 || input.ConsecutiveHits > 60 ||
		input.CooldownSeconds < minMonitorAlertCooldownSeconds || input.CooldownSeconds > 604800 {
		return do.MonitorAlertRule{}, nil, monitorAlertInputError("monitor.rule_range_invalid")
	}
	channels, receivers, err := normalizeMonitorAlertTargets(input.Channels, input.Receivers)
	if err != nil {
		return do.MonitorAlertRule{}, nil, err
	}
	silencedUntil, err := parseMonitorAlertTime(input.SilencedUntil)
	if err != nil {
		return do.MonitorAlertRule{}, nil, err
	}
	if input.Status != 1 && input.Status != 2 {
		return do.MonitorAlertRule{}, nil, monitorAlertInputError("monitor.rule_status_invalid")
	}

	encrypted, err := envelope.EncryptJSONObject(ctx, tenantId, ruleId, PurposeMonitorAlertRuleReceiver, map[string]any{"values": receivers})
	if err != nil {
		return do.MonitorAlertRule{}, nil, err
	}
	data := do.MonitorAlertRule{Name: input.Name, Metric: input.Metric, Comparator: input.Comparator,
		Threshold: input.Threshold, WindowMinutes: input.WindowMinutes, ConsecutiveHits: input.ConsecutiveHits,
		CooldownSeconds: input.CooldownSeconds, Channels: gjson.New(channels), Receivers: gjson.New(encrypted),
		SilencedUntil: silencedUntil, Status: input.Status, Remark: input.Remark, UpdatedBy: bizctx.UserID(ctx)}
	return data, receivers, nil
}

// setMonitorRuleBotsTx 校验规则选的告警机器人和私信人员；没选机器人渠道时清空。
func setMonitorRuleBotsTx(ctx context.Context, tx gdb.TX, tenantId string, input *model.MonitorAlertRuleCreateInput, data *do.MonitorAlertRule) error {
	var selection alertbot.Selection
	if slices.Contains(jsonStrings(data.Channels), alertbot.Channel) {
		var err error
		if selection, err = alertbot.ValidateSelectionTx(ctx, tx, tenantId, alertbot.Selection{BotIDs: input.BotIds, UserIDs: input.BotUserIds}); err != nil {
			return err
		}
	}
	data.BotIds, data.BotUserIds = alertbot.IDsJSON(selection.BotIDs), alertbot.IDsJSON(selection.UserIDs)
	return nil
}

func (s *MonitorService) AlertRuleCreate(ctx context.Context, input *model.MonitorAlertRuleCreateInput) (int64, error) {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	ruleId := snowflake.GenID()
	data, receivers, err := prepareMonitorAlertRule(ctx, tenantId, ruleId, input)
	if err != nil {
		return 0, err
	}
	err = tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := ensureMonitorAlertReceiversTx(ctx, tx, tenantId, receivers); err != nil {
			return err
		}
		if err := setMonitorRuleBotsTx(ctx, tx, tenantId, input, &data); err != nil {
			return err
		}

		if err := ensureMonitorAlertRuleCapacityTx(ctx, tx, tenantId); err != nil {
			return err
		}
		data.Id = ruleId
		data.TenantId = tenantId
		data.CreatedBy = bizctx.UserID(ctx)
		_, err := dao.MonitorAlertRule.Ctx(ctx).TX(tx).Data(data).Insert()
		return err
	})
	return ruleId, err
}

func (s *MonitorService) AlertRuleUpdate(ctx context.Context, input *model.MonitorAlertRuleUpdateInput) (int64, error) {
	if input.Id <= 0 {
		return 0, inputerror.Invalid("common.id_required")
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	ruleId := input.Id
	fields := input.MonitorAlertRuleCreateInput
	if input.KeepReceivers {
		stored, err := storedMonitorRuleReceivers(ctx, tenantId, ruleId)
		if err != nil {
			return 0, err
		}
		fields.Receivers = stored
	}
	data, receivers, err := prepareMonitorAlertRule(ctx, tenantId, ruleId, &fields)
	if err != nil {
		return 0, err
	}
	err = tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := ensureMonitorAlertReceiversTx(ctx, tx, tenantId, receivers); err != nil {
			return err
		}
		if err := setMonitorRuleBotsTx(ctx, tx, tenantId, &fields, &data); err != nil {
			return err
		}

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
	})
	return ruleId, err
}

func (s *MonitorService) AlertRuleDelete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	now := gtime.Now()
	return tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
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

func (s *MonitorService) AlertRuleStatus(ctx context.Context, ids []int64, status int) error {
	if status != 1 && status != 2 {
		return monitorAlertInputError("monitor.rule_status_invalid")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	return tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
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

func (s *MonitorService) AlertRuleSilence(ctx context.Context, ids []int64, until string) error {
	silencedUntil, err := parseMonitorAlertTime(until)
	if err != nil {
		return err
	}
	ids, err = batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	return tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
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

func (s *MonitorService) AlertChannelTest(ctx context.Context, channel, receiver string) (string, error) {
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

// ensureMonitorAlertReceiversTx 要求邮件接收人是本租户启用用户的邮箱，站内信接收人是本租户启用的用户（和任务中心的告警规则一样）：
// 填了别的租户或已停用的用户编号，告警站内信就悄悄发不出去。
func ensureMonitorAlertReceiversTx(ctx context.Context, tx gdb.TX, tenantId string, receivers []string) error {
	if err := alertmail.EnsureTenantUserEmailsTx(ctx, tx, tenantId, monitorEmailReceivers(receivers)); err != nil {
		return err
	}
	var ids []int64
	for _, receiver := range receivers {
		if notificationreceiver.MonitorReceiverChannel(receiver) == "inbox" {
			id, _ := strconv.ParseInt(receiver, 10, 64)
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenantId, Status: consts.StatusEnabled}).WhereIn("id", ids).Fields("id").LockShared().Array()
	if err != nil {
		return err
	}
	if len(rows) != len(ids) {
		return monitorAlertInputError("monitor.receiver_user_unavailable")
	}
	return nil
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
		BotIds: alertbot.ParseIDs(row.BotIds), BotUserIds: alertbot.ParseIDs(row.BotUserIds),
		SilencedUntil: viewtime.Format(row.SilencedUntil), Status: row.Status, Remark: row.Remark}, nil
}

// storedMonitorRuleReceivers 读出规则现有的接收人（明文），编辑时沿用。
func storedMonitorRuleReceivers(ctx context.Context, tenantId string, ruleId int64) ([]string, error) {
	var row entity.MonitorAlertRule
	err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		return dao.MonitorAlertRule.Ctx(ctx).TX(tx).Fields("id,tenant_id,receivers").Where(do.MonitorAlertRule{Id: ruleId, TenantId: tenantId}).Scan(&row)
	})
	if err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	if row.Id == 0 {
		return nil, monitorAlertInputError("monitor.rule_not_found")
	}
	return decryptMonitorRuleReceivers(ctx, row)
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
