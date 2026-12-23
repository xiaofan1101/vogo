package monitor

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/notification"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/alertbot"
	"vogo/internal/service/alertmail"
	"vogo/internal/service/bot"
	notificationservice "vogo/internal/service/notification"
	"vogo/internal/service/notification/inbox"
	notificationreceiver "vogo/internal/service/notification/receiver"
	"vogo/utility/snowflake"
	"vogo/utility/tenantdispatch"
)

const (
	// monitorAlertDispatchConcurrency 是同时投递告警的租户数上限。每个租户在自己的 goroutine 内串行投递，同一时间只有一个；
	// 一个不响应的接收地址只占住这一个名额，其他租户照常投递；取值与任务中心告警投递一致。
	monitorAlertDispatchConcurrency = 8
	// monitorAlertTenantDispatchBudget 是单个租户在一轮投递中开始新投递的时间窗口。用尽后把已领取未发送的投递放回队列，
	// 留给下一轮；单次投递仍受渠道自己的超时约束（webhook 10 秒）。取值与任务中心告警投递一致。
	monitorAlertTenantDispatchBudget = 15 * time.Second
	// monitorAlertDispatchBatchSize 是每个租户一轮最多领取的投递数，monitorAlertMaxAttempts 是一条投递最多尝试的次数。
	monitorAlertDispatchBatchSize = 20
	monitorAlertMaxAttempts       = 5
	// monitorAlertSendingTimeout 是一次投递发送的最长时间，超过仍停在 sending 的视为中断。
	monitorAlertSendingTimeout = 10 * time.Minute
	// monitorAlertTestIncidentID 标记测试渠道发出的邮件。测试邮件也经平台发件账户发出，登记成投递记录才能计入发信额度；
	// 它不属于任何告警事件，不会被投递任务领取。
	monitorAlertTestIncidentID = 0
	// monitorDeliveryErrorLimit 是投递失败原因里第三方原文的最大字符数（与原来的错误列上限一致）。
	monitorDeliveryErrorLimit = 255
)

// 投递记录的 error 列存编码、text_params 存参数，读出时按查看人的语言渲染。
const (
	monitorDeliveryFailedKey          = "monitor.delivery_failed"
	monitorTestEmailTimeoutKey        = "monitor.test_email_timeout"
	monitorDeliveryTimeoutRequeuedKey = "monitor.delivery_timeout_requeued"
)

// 系统监控告警和测试通知的站内信编码（标题、正文）。站内信存编码，按查看人的语言显示；
// 邮件、Webhook 发到系统外，收件人的语言无法确定，按默认语言渲染同一段文字。
const (
	monitorAlertTitleKey   = "monitor.inbox_alert_title"
	monitorAlertContentKey = "monitor.inbox_alert_content"
	monitorTestTitleKey    = "monitor.inbox_test_title"
	monitorTestContentKey  = "monitor.inbox_test_content"
)

// createMonitorAlertDeliveriesTx 给规则当前的每个接收人各排一条投递；kind 是告警（monitorDeliveryFiring）或恢复（monitorDeliveryResolved）。
func createMonitorAlertDeliveriesTx(ctx context.Context, tx gdb.TX, rule entity.MonitorAlertRule, incidentID int64, kind string) error {
	receivers, err := decryptMonitorRuleReceivers(ctx, rule)
	if err != nil {
		return err
	}
	channels := jsonStrings(rule.Channels)
	for _, channel := range channels {
		if channel == alertbot.Channel {
			if err := createMonitorBotDeliveriesTx(ctx, tx, rule, incidentID, kind); err != nil {
				return err
			}
			continue
		}
		for _, receiver := range receivers {
			if notificationreceiver.MonitorReceiverChannel(receiver) != channel {
				continue
			}
			deliveryId := snowflake.GenID()
			ciphertext, err := envelope.EncryptText(ctx, rule.TenantId, deliveryId, PurposeMonitorAlertDeliveryReceiver, receiver)
			if err != nil {
				return err
			}
			if _, err = dao.MonitorAlertDelivery.Ctx(ctx).TX(tx).Data(do.MonitorAlertDelivery{Id: deliveryId, TenantId: rule.TenantId,
				IncidentId: incidentID, Kind: kind, Channel: channel, ReceiverCiphertext: ciphertext, ReceiverMasked: notificationreceiver.MaskMonitorReceiver(receiver),
				Status: "queued", ScheduledAt: gtime.Now()}).Insert(); err != nil {
				return err
			}
		}
	}
	return nil
}

// createMonitorBotDeliveriesTx 给规则选的告警机器人要发到的每一处各写一条投递。
func createMonitorBotDeliveriesTx(ctx context.Context, tx gdb.TX, rule entity.MonitorAlertRule, incidentID int64, kind string) error {
	planned, err := alertbot.PlanTx(ctx, tx, rule.TenantId, alertbot.Selection{BotIDs: alertbot.ParseIDs(rule.BotIds), UserIDs: alertbot.ParseIDs(rule.BotUserIds)})
	if err != nil {
		return err
	}
	for _, target := range planned {
		id := snowflake.GenID()
		ciphertext, err := envelope.EncryptText(ctx, rule.TenantId, id, PurposeMonitorAlertDeliveryReceiver, target.Receiver)
		if err != nil {
			return err
		}
		if _, err = dao.MonitorAlertDelivery.Ctx(ctx).TX(tx).Data(do.MonitorAlertDelivery{Id: id, TenantId: rule.TenantId, IncidentId: incidentID, Kind: kind,
			Channel: alertbot.Channel, ReceiverCiphertext: ciphertext, ReceiverMasked: target.Name, Status: "queued", ScheduledAt: gtime.Now()}).Insert(); err != nil {
			return err
		}
	}
	return nil
}

// ProcessAlertDeliveries 为当前没有在投递的启用租户启动一次投递，立即返回，不等任何租户结束（见 tenantdispatch）。
// 最多 monitorAlertDispatchConcurrency 个租户同时投递，每个租户一次只在 monitorAlertTenantDispatchBudget 内开始新投递；
// 一个租户的慢接收方只占住它自己的名额，其他租户在下一次调用时照常开始。投递在定时任务返回后继续，
// 因此脱离调用方的取消，并以 monitorAlertSendingTimeout 为上限；错误记录日志。
func (s *MonitorService) ProcessAlertDeliveries(ctx context.Context) error {
	scopes, err := tenancy.ListWritableTenantScopes(ctx, true)
	if err != nil {
		return err
	}
	tenantIds := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		tenantIds = append(tenantIds, scope.Id)
	}
	monitorAlertDispatcher.Start(context.WithoutCancel(ctx), tenantIds, func(ctx context.Context, tenantId string) {
		runCtx, cancel := context.WithTimeout(ctx, monitorAlertSendingTimeout)
		defer cancel()
		if err := processTenantAlertDeliveries(runCtx, tenantId, time.Now, deliverMonitorAlert); err != nil {
			g.Log().Errorf(ctx, "投递监控告警失败 tenant=%s error=%s", tenantId, safelog.DiagnosticError(err))
		}
	})
	return nil
}

// monitorAlertDispatcher 记录正在投递监控告警的租户。
var monitorAlertDispatcher = tenantdispatch.New("monitor alert", monitorAlertDispatchConcurrency)

type monitorAlertDeliverer func(context.Context, entity.MonitorAlertDelivery) error

// processTenantAlertDeliveries 从领取前开始计时，预算耗尽后把尚未投递的记录放回队列。
func processTenantAlertDeliveries(ctx context.Context, tenantId string, now func() time.Time, deliver monitorAlertDeliverer) error {
	deadline := now().Add(monitorAlertTenantDispatchBudget)
	deliveries, err := claimMonitorAlertDeliveries(ctx, tenantId)
	if err != nil {
		return err
	}
	var errs []error
	for index, delivery := range deliveries {
		if !now().Before(deadline) {
			errs = append(errs, releaseMonitorAlertDeliveries(ctx, tenantId, deliveries[index:]))
			break
		}
		if err := updateMonitorAlertDelivery(ctx, tenantId, delivery, deliver(ctx, delivery)); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// claimMonitorAlertDeliveries 领取一批到期投递并按计划时间排序，再在同一事务内复核邮件的接收人和租户发信额度；
// 返回的是仍需投递的记录。
func claimMonitorAlertDeliveries(ctx context.Context, tenantId string) ([]entity.MonitorAlertDelivery, error) {
	var deliveries []entity.MonitorAlertDelivery
	err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		// 进程在发送途中退出时投递会停在 sending；超时的按失败处理、按重试次数重新排队。测试邮件没有重试，直接取消。
		if _, err := tx.ExecContext(ctx, `UPDATE monitor_alert_delivery
			SET status=CASE WHEN incident_id=$3 THEN 'cancelled' ELSE 'failed' END,
				retry_count=CASE WHEN incident_id=$3 THEN retry_count ELSE retry_count+1 END,
				error=CASE WHEN incident_id=$3 THEN $4 ELSE $5 END, text_params='{}'::jsonb, updated_at=NOW()
			WHERE tenant_id=$1 AND status='sending' AND updated_at < $2`,
			tenantId, time.Now().Add(-monitorAlertSendingTimeout), monitorAlertTestIncidentID,
			monitorTestEmailTimeoutKey, monitorDeliveryTimeoutRequeuedKey); err != nil {
			return err
		}
		if err := alertmail.LockTenantBudgetTx(ctx, tx, tenantId); err != nil {
			return err
		}
		used, err := alertmail.UsedTx(ctx, tx, tenantId, time.Now())
		if err != nil {
			return err
		}
		if err = tx.Ctx(ctx).GetScan(&deliveries, `WITH candidate AS (
				SELECT id FROM monitor_alert_delivery WHERE tenant_id=$1 AND status IN ('queued','failed') AND scheduled_at <= NOW()
				AND retryable AND retry_count < $2 AND incident_id <> $3 ORDER BY scheduled_at,id FOR UPDATE SKIP LOCKED LIMIT $4)
				UPDATE monitor_alert_delivery delivery SET status='sending',updated_at=NOW() FROM candidate
				WHERE delivery.id=candidate.id RETURNING delivery.*`,
			tenantId, monitorAlertMaxAttempts, monitorAlertTestIncidentID, monitorAlertDispatchBatchSize); err != nil {
			return err
		}
		sortMonitorAlertDeliveries(deliveries)
		deliveries, err = screenMonitorAlertEmailsTx(ctx, tx, tenantId, deliveries, used)
		return err
	})
	return deliveries, err
}

// sortMonitorAlertDeliveries 按计划时间排序：UPDATE ... RETURNING 不保证顺序，邮件额度和投递时间都先给最早到期的投递。
func sortMonitorAlertDeliveries(deliveries []entity.MonitorAlertDelivery) {
	sort.SliceStable(deliveries, func(left, right int) bool {
		leftAt, rightAt := deliveries[left].ScheduledAt, deliveries[right].ScheduledAt
		if leftAt != nil && rightAt != nil && !leftAt.Equal(rightAt) {
			return leftAt.Before(rightAt)
		}
		return deliveries[left].Id < deliveries[right].Id
	})
}

// screenMonitorAlertEmailsTx 按 alertmail.ScreenTx 复核已领取的邮件，不再发送的取消并写明原因（alertmail 给的原因原样写入，
// 读出时按编码渲染，没登记的原样显示）；日志只记数量，不记邮箱。
func screenMonitorAlertEmailsTx(ctx context.Context, tx gdb.TX, tenantId string, deliveries []entity.MonitorAlertDelivery, used int) ([]entity.MonitorAlertDelivery, error) {
	candidates := make([]alertmail.Candidate, 0, len(deliveries))
	for _, delivery := range deliveries {
		if delivery.Channel != "email" {
			continue
		}
		// 只有密文本身解不开才算接收人无效、取消投递；主密钥未配置、KMS 不可达时整批放弃，等恢复后再处理。
		receiver, decryptErr := envelope.DecryptText(ctx, tenantId, delivery.Id, PurposeMonitorAlertDeliveryReceiver, delivery.ReceiverCiphertext)
		if decryptErr != nil && !errors.Is(decryptErr, envelope.ErrMalformed) {
			return nil, decryptErr
		}
		candidates = append(candidates, alertmail.Candidate{ID: delivery.Id, Receiver: receiver, Decrypted: decryptErr == nil})
	}
	screening, err := alertmail.ScreenTx(ctx, tx, tenantId, candidates, used)
	if err != nil {
		return nil, err
	}
	deliverable := make([]entity.MonitorAlertDelivery, 0, len(deliveries))
	for _, delivery := range deliveries {
		if !screening.Skipped(delivery.Id) {
			deliverable = append(deliverable, delivery)
		}
	}
	for reason, ids := range map[string]map[int64]struct{}{
		alertmail.ReceiverInvalidReason: screening.Invalid, alertmail.BudgetExceededReason: screening.OverBudget,
	} {
		if len(ids) == 0 {
			continue
		}
		if err = cancelClaimedMonitorDeliveriesTx(ctx, tx, tenantId, ids, reason); err != nil {
			return nil, err
		}
		g.Log().Warningf(ctx, "系统告警邮件已取消 tenant=%s reason=%s deliveries=%d", tenantId, reason, len(ids))
	}
	return deliverable, nil
}

func cancelClaimedMonitorDeliveriesTx(ctx context.Context, tx gdb.TX, tenantId string, idSet map[int64]struct{}, reason string) error {
	ids := make([]int64, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	_, err := dao.MonitorAlertDelivery.Ctx(ctx).TX(tx).Where(do.MonitorAlertDelivery{TenantId: tenantId, Status: "sending"}).WhereIn("id", ids).
		Data(do.MonitorAlertDelivery{Status: "cancelled", Error: reason, TextParams: i18n.ParamsJSON(nil)}).Update()
	return err
}

// releaseMonitorAlertDeliveries 把本轮已领取但没来得及发送的投递放回队列。
func releaseMonitorAlertDeliveries(ctx context.Context, tenantId string, deliveries []entity.MonitorAlertDelivery) error {
	if len(deliveries) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(deliveries))
	for _, delivery := range deliveries {
		ids = append(ids, delivery.Id)
	}
	return tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.MonitorAlertDelivery.Ctx(ctx).TX(tx).Where(do.MonitorAlertDelivery{TenantId: tenantId, Status: "sending"}).WhereIn("id", ids).
			Data(do.MonitorAlertDelivery{Status: "queued"}).Update()
		return err
	})
}

func deliverMonitorAlert(ctx context.Context, delivery entity.MonitorAlertDelivery) error {
	receiver, err := envelope.DecryptText(ctx, delivery.TenantId, delivery.Id, PurposeMonitorAlertDeliveryReceiver, delivery.ReceiverCiphertext)
	if err != nil {
		return err
	}
	var incident entity.MonitorAlertIncident
	if err = tenancy.WithTenantContext(ctx, delivery.TenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := dao.MonitorAlertIncident.Ctx(ctx).TX(tx).Where(do.MonitorAlertIncident{Id: delivery.IncidentId, TenantId: delivery.TenantId}).Scan(&incident); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		return nil
	}); err != nil {
		return err
	}
	if incident.Id == 0 {
		return inputerror.Internal("monitor.incident_not_found")
	}
	text := monitorAlertText(incident)
	if delivery.Kind == monitorDeliveryResolved {
		text = monitorResolvedText(incident)
	}
	switch delivery.Channel {
	case "inbox":
		userId, err := strconv.ParseInt(receiver, 10, 64)
		if err != nil || userId <= 0 {
			return inputerror.Internal("monitor.inbox_receiver_invalid")
		}
		return createMonitorInboxNotice(ctx, delivery.TenantId, userId, text)
	case "email":
		subject, content := outboundMonitorText(text)
		return notification.SendEmail(ctx, receiver, subject, content)
	case "webhook":
		return notification.SendWebhook(ctx, receiver, strconv.FormatInt(delivery.Id, 10), map[string]any{
			"incidentId": strconv.FormatInt(incident.Id, 10), "metric": incident.Metric, "status": incident.Status,
			"currentValue": incident.CurrentValue, "threshold": incident.ThresholdValue,
			"summary": i18n.Text(i18n.Default, incident.Summary, storedParams(incident.TextParams)),
		})
	case alertbot.Channel:
		title, content := outboundMonitorText(text)
		return alertbot.Deliver(ctx, delivery.TenantId, receiver, bot.Message{Title: title, Content: content, OccurredAt: delivery.CreatedAt.Time},
			bot.SendKey("monitor", delivery.Id), delivery.CreatedAt.Time)
	default:
		return inputerror.Internal("monitor.channel_unsupported")
	}
}

// monitorAlertText 是告警通知的标题和正文：正文是事件摘要（编码和参数，见 monitorAlertSummary）。
func monitorAlertText(incident entity.MonitorAlertIncident) inbox.SystemText {
	summary := i18n.M(incident.Summary, storedParams(incident.TextParams))
	return inbox.SystemText{TitleKey: monitorAlertTitleKey, ContentKey: monitorAlertContentKey, Params: i18n.Params{"summary": summary}}
}

// monitorResolvedText 是恢复通知的标题和正文：持续了多久、恢复前最后一次的告警摘要。
func monitorResolvedText(incident entity.MonitorAlertIncident) inbox.SystemText {
	var lasted time.Duration
	if incident.StartedAt != nil && incident.ResolvedAt != nil {
		lasted = incident.ResolvedAt.Time.Sub(incident.StartedAt.Time)
	}
	return inbox.SystemText{TitleKey: monitorAlertResolvedTitleKey, ContentKey: monitorAlertResolvedContentKey, Params: i18n.Params{
		"minutes": wholeMinutes(lasted), "summary": i18n.M(incident.Summary, storedParams(incident.TextParams))}}
}

// monitorTestText 是告警规则页「测试」发出的通知。
func monitorTestText() inbox.SystemText {
	return inbox.SystemText{TitleKey: monitorTestTitleKey, ContentKey: monitorTestContentKey}
}

// outboundMonitorText 按默认语言渲染发到系统外（邮件、Webhook）的标题和正文：收件人的语言无法确定。
func outboundMonitorText(text inbox.SystemText) (subject, content string) {
	return i18n.Text(i18n.Default, text.TitleKey, text.Params), i18n.Text(i18n.Default, text.ContentKey, text.Params)
}

// storedParams 取出写在 text_params 列里的参数，列为空时返回 nil。
func storedParams(params *gjson.Json) i18n.Params {
	return i18n.DecodeParams(storedParamsJSON(params))
}

// storedParamsJSON 返回 text_params 列的 JSON 文本，交给 i18n.Stored 渲染；列为空时返回空串。
func storedParamsJSON(params *gjson.Json) string {
	if params == nil {
		return ""
	}
	return params.MustToJsonString()
}

func createMonitorInboxNotice(ctx context.Context, tenantId string, userId int64, text inbox.SystemText) error {
	return noticeSvc.RecordSystemInbox(ctx, tenantId, "system", "", userId, text)
}

func updateMonitorAlertDelivery(ctx context.Context, tenantId string, delivery entity.MonitorAlertDelivery, deliveryErr error) error {
	return tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		data := do.MonitorAlertDelivery{Status: "sent", SentAt: gtime.Now(), Error: "", TextParams: i18n.ParamsJSON(nil)}
		if postponed, cancelled := alertbot.Outcome(deliveryErr); postponed != nil {
			// 机器人被限速：放回排队，不占重试次数。
			data = do.MonitorAlertDelivery{Status: "queued", ScheduledAt: gtime.New(postponed.At), Error: "", TextParams: i18n.ParamsJSON(nil)}
		} else if cancelled != nil {
			data = do.MonitorAlertDelivery{Status: "cancelled", Error: cancelled.Reason.Key, TextParams: i18n.ParamsJSON(cancelled.Reason.Params)}
		} else if deliveryErr != nil {
			retryCount, reason := delivery.RetryCount+1, monitorDeliveryError(deliveryErr)
			// 再发也一样会失败的（如接收方要求跳转）不再自动重试；没有送达，不写发送时间。
			data = do.MonitorAlertDelivery{Status: "failed", RetryCount: retryCount, Retryable: !notification.IsPermanentDelivery(deliveryErr),
				ScheduledAt: gtime.NewFromTime(time.Now().Add(time.Duration(min(900, 10*(1<<min(retryCount-1, 6)))) * time.Second)),
				Error:       reason.Key, TextParams: i18n.ParamsJSON(reason.Params)}
		}
		_, err := dao.MonitorAlertDelivery.Ctx(ctx).TX(tx).Where(do.MonitorAlertDelivery{Id: delivery.Id, TenantId: tenantId, Status: "sending"}).Data(data).Update()
		return err
	})
}

// reserveMonitorTestEmail 在租户发信额度锁内复核测试邮件的接收人和本小时额度，并登记一条“发送中”的投递（计入额度），
// 返回登记的 ID。发送在事务外进行，结束后由 finishMonitorTestEmail 改为已发送或已取消。
func reserveMonitorTestEmail(ctx context.Context, tenantId, receiver string) (int64, error) {
	deliveryId := snowflake.GenID()
	ciphertext, err := envelope.EncryptText(ctx, tenantId, deliveryId, PurposeMonitorAlertDeliveryReceiver, receiver)
	if err != nil {
		return 0, err
	}
	err = tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := alertmail.EnsureTenantUserEmailsTx(ctx, tx, tenantId, []string{receiver}); err != nil {
			return err
		}
		if err := alertmail.LockTenantBudgetTx(ctx, tx, tenantId); err != nil {
			return err
		}
		used, err := alertmail.UsedTx(ctx, tx, tenantId, time.Now())
		if err != nil {
			return err
		}
		if used >= alertmail.MaxTenantEmailsPerHour {
			return inputerror.Invalid("monitor.email_hourly_limit", i18n.Params{"max": alertmail.MaxTenantEmailsPerHour})
		}
		_, err = dao.MonitorAlertDelivery.Ctx(ctx).TX(tx).Data(do.MonitorAlertDelivery{Id: deliveryId, TenantId: tenantId,
			IncidentId: monitorAlertTestIncidentID, Channel: "email", ReceiverCiphertext: ciphertext,
			ReceiverMasked: notificationreceiver.MaskMonitorReceiver(receiver), Status: "sending", ScheduledAt: gtime.Now()}).Insert()
		return err
	})
	return deliveryId, err
}

// finishMonitorTestEmail 记录测试邮件的发送结果：成功计为已发送（计入额度），失败计为已取消。
func finishMonitorTestEmail(ctx context.Context, tenantId string, deliveryId int64, sendErr error) error {
	data := do.MonitorAlertDelivery{Status: "sent", SentAt: gtime.Now(), Error: "", TextParams: i18n.ParamsJSON(nil)}
	if sendErr != nil {
		reason := monitorDeliveryError(sendErr)
		data = do.MonitorAlertDelivery{Status: "cancelled", Error: reason.Key, TextParams: i18n.ParamsJSON(reason.Params)}
	}
	return tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.MonitorAlertDelivery.Ctx(ctx).TX(tx).Where(do.MonitorAlertDelivery{Id: deliveryId, TenantId: tenantId, Status: "sending"}).Data(data).Update()
		return err
	})
}

// monitorDeliveryError 把投递失败转成写进投递记录的编码和参数，读出时按查看人的语言渲染。按编码创建的报错
// 由 safelog.PublicMessage 转换（其中的底层原文去掉堆栈、SQL 和凭据）；其余是外部接收方或底层库的原文，
// 多行或过长时可能夹带对方的响应正文，只记通用原因。
func monitorDeliveryError(err error) i18n.Message {
	if err == nil {
		return i18n.Message{}
	}
	if _, coded := inputerror.Message(err); !coded {
		if raw := strings.TrimSpace(err.Error()); raw == "" || len(raw) > monitorDeliveryErrorLimit || strings.ContainsAny(raw, "\r\n") {
			return i18n.M(monitorDeliveryFailedKey)
		}
	}
	return safelog.PublicMessage(err, monitorDeliveryErrorLimit)
}

var noticeSvc = notificationservice.NewNoticeService()
