package jobcenter

import (
	"context"
	"sort"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/notification"
	"vogo/internal/library/safelog"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/alertbot"
	"vogo/internal/service/alertmail"
	"vogo/internal/service/bot"
	notificationservice "vogo/internal/service/notification"
	"vogo/utility/tenantdispatch"
)

const (
	alertStatusQueued    = "queued"
	alertStatusSending   = "sending"
	alertStatusSent      = "sent"
	alertStatusFailed    = "failed"
	alertStatusCancelled = "cancelled"

	// alertDispatchConcurrency 是同时投递告警的租户数上限。每个租户在自己的 goroutine 内串行投递，同一时间只有一个；
	// 一个不响应的接收地址只占住这一个名额，其他租户在下一次扫描时照常开始，不等它结束（见 tenantdispatch）。
	alertDispatchConcurrency = 8
	// alertTenantDispatchBudget 是单个租户在一轮投递中开始新投递的时间窗口。用尽后把已领取未发送的事件
	// 放回队列留给下一轮；单次投递仍受后台配置的告警发送超时约束。
	alertTenantDispatchBudget = 15 * time.Second
	// maxAlertErrorRunes 是投递失败原因里第三方原文（不翻译的报错文字）的字符上限，写入和读出都按它截断或替换。
	maxAlertErrorRunes = 256
)

// 写进 job_alert_event.error_message 的系统原因：存编码（没有参数），读出时按查看人的语言渲染（见 alertEventErrorText）。
const (
	alertReasonSendingInterrupted = "job.alert_sending_interrupted"
	alertReasonStaleCancelled     = "job.alert_stale_cancelled"
	alertReasonCancelledByAdmin   = "job.alert_cancelled_by_admin"
	alertReasonRuleDisabled       = "job.alert_rule_disabled"
	alertReasonRuleDeleted        = "job.alert_rule_deleted"
	alertReasonReceiverRemoved    = "job.alert_receiver_removed"
	alertReasonDeliveryFailed     = "job.alert_delivery_failed"
)

func buildClaimAlertEventsSQL() string {
	return `
		WITH candidate AS (
			SELECT id
			  FROM job_alert_event
			 WHERE tenant_id=$1
			   AND status IN ('queued','failed')
			   AND scheduled_at <= NOW()
			   AND retryable AND retry_count < $2
			 ORDER BY scheduled_at ASC,id ASC
			 FOR UPDATE SKIP LOCKED
			 LIMIT $3
		)
		UPDATE job_alert_event event
		   SET status='sending',updated_at=NOW()
		  FROM candidate
		 WHERE event.id=candidate.id
		RETURNING event.*
	`
}

// alertDeliveryState 是一次投递后的状态。Permanent 表示再发也一样会失败，不再自动重试（写进 retryable）；
// ErrorMessage 是失败原因的编码和参数，分别写进 error_message 和 text_params。
type alertDeliveryState struct {
	Status       string
	RetryCount   int
	ScheduledAt  time.Time
	SentAt       *time.Time
	ErrorMessage i18n.Message
	Permanent    bool
	Terminal     bool
}

func alertRetryBackoff(retryCount int, config alertRuntimeConfig) time.Duration {
	if retryCount < 1 {
		retryCount = 1
	}
	seconds := int64(config.BaseRetrySeconds)
	for step := 1; step < retryCount && seconds < int64(config.MaxRetrySeconds); step++ {
		seconds *= 2
		if seconds > int64(config.MaxRetrySeconds) {
			seconds = int64(config.MaxRetrySeconds)
		}
	}
	return time.Duration(seconds) * time.Second
}

func alertSendingStaleAfter(config alertRuntimeConfig) time.Duration {
	return max(config.SendTimeout*time.Duration(config.BatchSize)*2, 30*time.Second)
}

func nextAlertDeliveryState(currentRetryCount int, deliveryErr error, now time.Time, config alertRuntimeConfig) alertDeliveryState {
	if deliveryErr == nil {
		return alertDeliveryState{Status: alertStatusSent, RetryCount: currentRetryCount, ScheduledAt: now, SentAt: &now}
	}
	if postponed, cancelled := alertbot.Outcome(deliveryErr); postponed != nil {
		// 机器人被限速：放回排队，不占重试次数。
		return alertDeliveryState{Status: alertStatusQueued, RetryCount: currentRetryCount, ScheduledAt: postponed.At}
	} else if cancelled != nil {
		return alertDeliveryState{Status: alertStatusCancelled, RetryCount: currentRetryCount, ScheduledAt: now, ErrorMessage: cancelled.Reason, Terminal: true}
	}
	retryCount := currentRetryCount + 1
	permanent := notification.IsPermanentDelivery(deliveryErr)
	return alertDeliveryState{
		Status: alertStatusFailed, RetryCount: retryCount,
		ScheduledAt:  now.Add(alertRetryBackoff(retryCount, config)),
		ErrorMessage: sanitizeAlertDeliveryError(deliveryErr), Permanent: permanent, Terminal: permanent || retryCount >= config.MaxAttempts,
	}
}

// sanitizeAlertDeliveryError 把投递失败转成可写进表的原因：按编码创建的报错存编码和参数，第三方原文去敏、截断后
// 作为不翻译的参数，数据库错误换成通用提示（见 safelog.PublicMessage）；没有可显示的内容时用通用的「告警发送失败」。
func sanitizeAlertDeliveryError(err error) i18n.Message {
	message := safelog.PublicMessage(err, maxAlertErrorRunes)
	if message.Key == "" || (message.Key == safelog.RawTextKey && message.Params["text"] == "") {
		return i18n.M(alertReasonDeliveryFailed)
	}
	return message
}

func (s *Service) dispatchAlertEvents(ctx context.Context) error {
	config := currentAlertRuntimeConfig()
	tenantIDs, err := activeTenantIds(ctx)
	if err != nil {
		return err
	}
	alertDispatcher.Start(ctx, tenantIDs, func(ctx context.Context, tenantID string) {
		err := s.dispatchTenantAlertEvents(ctx, tenantID, config, time.Now, deliverAlertEvent)
		if err != nil && ctx.Err() == nil {
			g.Log().Errorf(ctx, "投递任务中心告警失败 tenant=%s error=%s", tenantID, safelog.DiagnosticError(err))
		}
	})
	return nil
}

// alertDispatcher 记录正在投递告警的租户：每次扫描只启动空闲的租户，不等上一轮的慢租户结束。
var alertDispatcher = tenantdispatch.New("job-center alert", alertDispatchConcurrency)

type alertDeliverer func(context.Context, entity.JobAlertEvent, alertRuntimeConfig) error

// dispatchTenantAlertEvents 从领取前开始计时，预算耗尽后不再开始新的投递，
// 剩余事件放回队列，由下一轮继续，避免一个租户的慢接收方占满整轮。
func (s *Service) dispatchTenantAlertEvents(
	ctx context.Context,
	tenantID string,
	config alertRuntimeConfig,
	now func() time.Time,
	deliver alertDeliverer,
) error {
	deadline := now().Add(alertTenantDispatchBudget)
	events, err := s.claimAlertEvents(ctx, tenantID, config)
	if err != nil {
		return err
	}
	for index, event := range events {
		if !now().Before(deadline) {
			return s.releaseClaimedAlertEvents(ctx, tenantID, events[index:])
		}
		deliveryErr := deliver(ctx, event, config)
		state := nextAlertDeliveryState(event.RetryCount, deliveryErr, now(), config)
		if updateErr := s.updateAlertDeliveryState(ctx, tenantID, event, state); updateErr != nil {
			return updateErr
		}
	}
	return nil
}

func (s *Service) releaseClaimedAlertEvents(ctx context.Context, tenantID string, events []entity.JobAlertEvent) error {
	if len(events) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(events))
	for _, event := range events {
		ids = append(ids, event.Id)
	}
	return s.withTenant(ctx, tenantID, func(tenantCtx context.Context, tx gdb.TX) error {
		_, err := tx.Model(dao.JobAlertEvent.Table()).Ctx(tenantCtx).
			Where(do.JobAlertEvent{TenantId: tenantID, Status: alertStatusSending}).WhereIn("id", ids).
			Data(do.JobAlertEvent{Status: alertStatusQueued}).Update()
		return err
	})
}

// claimAlertEvents 领取一批到期事件并按计划时间排序，再在同一事务内按 screenClaimedAlertEmailsTx 复核邮件事件；
// 返回的是仍需投递的事件。
func (s *Service) claimAlertEvents(ctx context.Context, tenantID string, config alertRuntimeConfig) ([]entity.JobAlertEvent, error) {
	var events []entity.JobAlertEvent
	err := s.withTenant(ctx, tenantID, func(tenantCtx context.Context, tx gdb.TX) error {
		staleAfterSeconds := int(alertSendingStaleAfter(config) / time.Second)
		if _, err := tx.ExecContext(tenantCtx, `UPDATE job_alert_event
			SET status='failed',retry_count=retry_count+1,
				scheduled_at=NOW()+(LEAST($4, $5*POWER(2,retry_count)) * INTERVAL '1 second'),
				error_message=$6,text_params='{}'::jsonb,updated_at=NOW()
			WHERE tenant_id=$1 AND status='sending' AND updated_at<NOW()-($2*INTERVAL '1 second')
			AND retry_count<$3`, tenantID, staleAfterSeconds, config.MaxAttempts, config.MaxRetrySeconds, config.BaseRetrySeconds,
			alertReasonSendingInterrupted); err != nil {
			return err
		}
		if err := alertmail.LockTenantBudgetTx(tenantCtx, tx, tenantID); err != nil {
			return err
		}
		usedEmails, err := alertmail.UsedTx(tenantCtx, tx, tenantID, time.Now())
		if err != nil {
			return err
		}
		if err = tx.Ctx(tenantCtx).GetScan(&events, buildClaimAlertEventsSQL(), tenantID, config.MaxAttempts, config.BatchSize); err != nil {
			return err
		}
		sortAlertEventsBySchedule(events)
		events, err = screenClaimedAlertEmailsTx(tenantCtx, tx, tenantID, events, usedEmails)
		return err
	})
	return events, err
}

// sortAlertEventsBySchedule 按计划时间排序：UPDATE ... RETURNING 不保证顺序，邮件额度和投递预算都应先给最早到期的事件，
// 预算用尽时放回的是最晚到期的事件。
func sortAlertEventsBySchedule(events []entity.JobAlertEvent) {
	sort.SliceStable(events, func(left, right int) bool {
		if events[left].ScheduledAt == nil || events[right].ScheduledAt == nil {
			return events[left].Id < events[right].Id
		}
		if !events[left].ScheduledAt.Equal(events[right].ScheduledAt) {
			return events[left].ScheduledAt.Before(events[right].ScheduledAt)
		}
		return events[left].Id < events[right].Id
	})
}

func deliverAlertEvent(ctx context.Context, event entity.JobAlertEvent, config alertRuntimeConfig) error {
	receiver, err := envelope.DecryptText(ctx, event.TenantId, event.Id, PurposeAlertEventReceiver, event.Receiver)
	if err != nil {
		return err
	}
	event.Receiver = receiver
	if !alertReceiverMatchesChannel(event.Channel, event.Receiver) {
		return internalError("job.alert_target_invalid")
	}
	switch event.Channel {
	case alertChannelInbox:
		userID, _ := strconv.ParseInt(event.Receiver, 10, 64)
		return noticeSvc.RecordSystemInbox(ctx, event.TenantId, "task", "job-alert:"+strconv.FormatInt(event.Id, 10), userID, alertMessageFromEvent(event).inboxText())
	case alertChannelEmail:
		return sendSMTPAlert(ctx, event, config)
	case alertChannelWebhook:
		return sendWebhookAlert(ctx, event, config)
	case alertChannelBot:
		return sendBotAlert(ctx, event)
	default:
		return internalError("job.alert_channel_unsupported")
	}
}

// sendBotAlert 经告警机器人发送。收件人的语言无从得知，与邮件一样按默认语言渲染。
func sendBotAlert(ctx context.Context, event entity.JobAlertEvent) error {
	text := alertMessageFromEvent(event).inboxText()
	message := bot.Message{Title: i18n.Text(i18n.Default, text.TitleKey, text.Params), Content: i18n.Text(i18n.Default, text.ContentKey, text.Params), OccurredAt: event.CreatedAt.Time}
	return alertbot.Deliver(ctx, event.TenantId, event.Receiver, message, bot.SendKey("job", event.Id), event.CreatedAt.Time)
}

func (s *Service) updateAlertDeliveryState(ctx context.Context, tenantID string, event entity.JobAlertEvent, state alertDeliveryState) error {
	return s.withTenant(ctx, tenantID, func(tenantCtx context.Context, tx gdb.TX) error {
		result, err := tx.ExecContext(tenantCtx, `UPDATE job_alert_event
			SET status=$4,retry_count=$5,scheduled_at=$6,sent_at=$7,error_message=$8,text_params=$9::jsonb,retryable=$10,updated_at=NOW()
			WHERE tenant_id=$1 AND id=$2 AND status='sending' AND retry_count=$3`,
			tenantID, event.Id, event.RetryCount, state.Status, state.RetryCount, gtime.New(state.ScheduledAt), state.SentAt,
			state.ErrorMessage.Key, i18n.ParamsJSON(state.ErrorMessage.Params).MustToJsonString(), !state.Permanent)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected != 1 {
			return gerror.New("告警事件状态已变化")
		}
		return nil
	})
}

var noticeSvc = notificationservice.NewNoticeService()
