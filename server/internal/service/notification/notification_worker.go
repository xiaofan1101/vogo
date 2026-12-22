package notification

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/notification"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/bot"
	notificationchannel "vogo/internal/service/notification/channel"
	smsservice "vogo/internal/service/sms"
	"vogo/utility/tenantdispatch"
)

var notificationStart sync.Once

const (
	// notificationDispatchConcurrency 是全站同时投递的租户数，与任务中心、系统监控的告警投递调度器一致。
	notificationDispatchConcurrency = 8
	// notificationDispatchInterval 是扫描租户的间隔；每次只启动空闲的租户，不等上一轮的慢租户结束。
	notificationDispatchInterval = time.Second
	// notificationTenantBatch：一个租户一次最多投递 20 条，剩余的留到下一轮（时间预算见 notificationTenantBudget）。
	notificationTenantBatch = 20
	// notificationDeliveryTimeout 是单条投递（领取、发送、收尾）的上限。
	// 机器人私信可能要依次取令牌、按手机号和邮箱查人、发送，每步最多 10 秒。
	notificationDeliveryTimeout = 50 * time.Second
	// notificationSendingLease 要比单条投递的上限长，过期说明进程中途退出。
	notificationSendingLease = 2 * time.Minute
	// notificationRoundAttempts、notificationRetryDelay 与系统监控告警、机器人发送队列一致：一轮最多发 5 次，
	// 间隔 10、20、40、80 秒。发送次数一直累加、从不清零（请求标识里有它，清零会和以前的重复），
	// 所以每满 5 次算一轮；一轮用完后人工重试，从下一次起是新的一轮。
	notificationRoundAttempts = 5
	notificationRetryDelay    = 10 * time.Second

	// deliveryReasonRetryScheduled 是还会自动重试的投递写进记录的原因，参数里带着这次失败的原因。
	deliveryReasonRetryScheduled = "notification.delivery_retry_scheduled"
	// deliveryReasonLimit 是原因里底层文字的长度上限。
	deliveryReasonLimit = 200
)

// notificationTenantBudget 是一个租户一次投递的时间预算：超过后不再开始新的投递，剩余的留到下一轮，
// 一个租户的大量待发消息或很慢的网关不会长期占住名额。测试改成很短的值来验证预算生效。
var notificationTenantBudget = 30 * time.Second

// decryptDeliveryPayload 解开投递内容；测试换成返回指定错误的函数，模拟 KMS 暂时连不上。
var decryptDeliveryPayload = envelope.DecryptJSONObject

// notificationDispatcher 按租户调度外部渠道投递：每个租户同一时间只有一个投递在跑。某个租户把网关配成不响应的地址，
// 只占住它自己的名额，其他租户照常投递。
var notificationDispatcher = tenantdispatch.New("notification delivery", notificationDispatchConcurrency)

func (s *NotificationCenterService) Start(ctx context.Context) {
	notificationStart.Do(func() {
		go s.run(ctx)
	})
}

func (s *NotificationCenterService) run(ctx context.Context) {
	ticker := time.NewTicker(notificationDispatchInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			tenants, err := activeNotificationTenants(ctx)
			if err != nil {
				g.Log().Warningf(ctx, "通知队列租户读取失败 error=%s", safelog.DiagnosticError(err))
				continue
			}
			notificationDispatcher.Start(ctx, tenants, func(ctx context.Context, tenant string) {
				if err := s.drainTenantDeliveries(ctx, tenant, sendNotificationDelivery); err != nil && ctx.Err() == nil {
					g.Log().Errorf(ctx, "投递通知失败 tenant=%s error=%s", tenant, safelog.DiagnosticError(err))
				}
			})
		}
	}
}

// activeNotificationTenants 返回启用的租户，按 ID 排序；调度器在其中轮转，名额长期占满时排在后面的租户也能轮到。
func activeNotificationTenants(ctx context.Context) ([]string, error) {
	values, err := pgmodel.Public(ctx, dao.Tenant).Fields("id").Where(do.Tenant{Status: consts.TenantStatusEnabled}).Where(tenancy.NotInMaintenanceCondition("tenant.id")).Order("id").Array()
	if err != nil {
		return nil, err
	}
	tenants := make([]string, 0, len(values))
	for _, value := range values {
		tenants = append(tenants, value.String())
	}
	return tenants, nil
}

// drainTenantDeliveries 串行投递一个租户的待发消息，到达批量上限或时间预算后返回，剩余的由下一轮继续。
func (s *NotificationCenterService) drainTenantDeliveries(ctx context.Context, tenant string, sender notificationDeliverySender) error {
	deadline := time.Now().Add(notificationTenantBudget)
	for range notificationTenantBatch {
		if !time.Now().Before(deadline) {
			return nil
		}
		child, cancel := context.WithTimeout(bizctx.WithValues(ctx, bizctx.Values{TenantID: tenant}), notificationDeliveryTimeout)
		found, err := s.processOne(child, tenant, sender)
		cancel()
		if err != nil {
			return gerror.Newf("通知队列处理失败: %s", safelog.DiagnosticError(err))
		}
		if !found {
			return nil
		}
	}
	return nil
}

type notificationDeliverySender func(context.Context, entity.NotificationDelivery, model.NotificationChannelInput, map[string]any) (string, error)

// claimNotificationDeliveryTx 领取租户下一条排队的投递：可以投递的改成「发送中」后返回；父记录已失效、接收人关闭了「系统消息」的改成已取消，
// 返回的 Status 是 cancelled，调用方不发送、接着领下一条；队列空了返回零值。
func claimNotificationDeliveryTx(ctx context.Context, tx gdb.TX, tenant string) (entity.NotificationDelivery, error) {
	var row entity.NotificationDelivery
	// A lease expiry cannot prove non-delivery. Never return it to the queue.
	// 状态条件写成字面值：部分索引 notification_delivery_lease_idx 只收 status='sending' 的行，数据库在规划时要看得出
	// 条件和索引的 WHERE 一致才用它（同 consts.TenantDomainCondition 的做法），写成参数时只有按实际参数规划才用得上。
	stale, err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: tenant}).Where("status='sending'").WhereLT("lease_until", gtime.Now()).Fields("id").Order("lease_until,id").Limit(100).Array()
	if err != nil {
		return row, err
	}
	if len(stale) > 0 {
		if _, err = dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: tenant, Status: "sending"}).WhereIn("id", stale).Data(do.NotificationDelivery{Status: "unknown", Error: deliveryReasonSendingInterrupted}).Update(); err != nil {
			return row, err
		}
	}
	row, err = nextNotificationDeliveryTx(ctx, tx, tenant)
	if err != nil && !pgmodel.IsNoRows(err) {
		return row, err
	}
	if row.Id == 0 {
		return row, cleanupNotificationDeliveriesTx(ctx, tx, tenant)
	}
	if err := validateNotificationDeliveryParentTx(ctx, tx, row); err != nil {
		if gerror.Code(err).Code() != consts.CodeParamInvalid {
			return row, err
		}
		result, updateErr := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: tenant, Id: row.Id, Status: "queued"}).Data(do.NotificationDelivery{Status: "cancelled", Error: deliveryReasonTargetInactive}).Update()
		if updateErr != nil {
			return row, updateErr
		}
		if err := pgmodel.RequireSingleRow(result, "notification.claim_changed"); err != nil {
			return row, err
		}
		row.Status = "cancelled"
		return row, nil
	}
	if row, optedOut, err := cancelOptedOutDeliveryTx(ctx, tx, row); err != nil || optedOut {
		return row, err
	}
	row.Attempts++
	result, err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: tenant, Id: row.Id, Status: "queued"}).Data(do.NotificationDelivery{Status: "sending", Attempts: row.Attempts, LeaseUntil: gtime.New(time.Now().Add(notificationSendingLease))}).Update()
	if err != nil {
		return row, err
	}
	return row, pgmodel.RequireSingleRow(result, "notification.claim_changed")
}
func (s *NotificationCenterService) processOne(ctx context.Context, tenant string, sender notificationDeliverySender) (bool, error) {
	if gdb.TXFromCtx(ctx, g.DB().GetGroup()) != nil {
		return false, gerror.New("notification delivery cannot run inside a transaction")
	}
	var row entity.NotificationDelivery
	var channel entity.NotificationChannel
	var config model.NotificationChannelInput
	var payload map[string]any
	var unreadable error
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var err error
		row, err = claimNotificationDeliveryTx(ctx, tx, tenant)
		if err != nil || row.Id == 0 || row.Status == "cancelled" {
			return err
		}
		// 机器人渠道的配置由公共发送能力在发送时读，这里只取渠道编号。
		if isBotChannel(row.Channel) {
			channel, err = channelRowTx(ctx, tx, tenant, row.Channel)
		} else {
			_, config, err = notificationchannel.NotificationChannelTx(ctx, tx, tenant, row.Channel)
		}
		if err == nil {
			payload, err = decryptDeliveryPayload(ctx, tenant, row.Id, notificationchannel.NotificationPayloadPurpose, row.Payload.Map())
		}
		if err == nil || !deliveryContentUnreadable(err) {
			// 没配主密钥、KMS 暂时连不上、本节点还没有主密钥文件、查库失败：后面的投递一样解不开，整轮停下等恢复，
			// 不把排队的投递一条条标成失败。
			return err
		}
		// 这一条（或这个渠道的配置）确定解不开：标成失败（可以在投递记录里重试），接着领下一条。整个事务回滚的话
		// 它还是排队状态，下一秒按编号又先领到它，后面的通知全被堵住。
		unreadable = err
		row.Status = "failed"
		return pgmodel.RequireOne(dao.NotificationDelivery.Ctx(ctx).TX(tx).
			Where(do.NotificationDelivery{TenantId: tenant, Id: row.Id, Status: "sending", Attempts: row.Attempts}).
			Data(do.NotificationDelivery{Status: "failed", Error: deliveryReasonPayloadUnreadable}).Update())
	})
	if err != nil || row.Id == 0 {
		return false, err
	}
	if unreadable != nil {
		g.Log().Errorf(ctx, "通知投递的渠道配置或内容解不开，已标为失败 tenant=%s id=%d channel=%s error=%s", tenant, row.Id, row.Channel, safelog.DiagnosticError(unreadable))
		return true, nil
	}
	// 领取时已取消（父记录失效）：不发送，但队列里可能还有有效的投递，本轮接着领下一条，不当成队列已空结束这一轮。
	if row.Status == "cancelled" {
		return true, nil
	}
	// Transaction has committed. No external transport call runs under a row lock.
	if isBotChannel(row.Channel) {
		config.Channel, payload["channelId"] = row.Channel, channel.Id
	}
	status, sendErr := sender(ctx, row, config, payload)
	data := deliveryOutcome(row, status, sendErr)
	if sendErr != nil {
		// 只写原因的编码和文案：报错原文可能带有接收地址或对方返回的内容。
		reason, _ := deliveryFailureReason(status, sendErr)
		g.Log().Warningf(ctx, "通知渠道投递失败 tenant=%s id=%d channel=%s attempt=%d status=%s next_status=%v reason=%s %s",
			tenant, row.Id, row.Channel, row.Attempts, status, data.Status, reason.Key, i18n.Text(i18n.Default, reason.Key, reason.Params))
	}
	finishCtx, cancel := context.WithTimeout(bizctx.WithValues(context.WithoutCancel(ctx), bizctx.Values{TenantID: tenant}), 10*time.Second)
	defer cancel()
	err = tenancy.WithTenantContext(finishCtx, tenant, func(ctx context.Context, tx gdb.TX) error {
		result, err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: tenant, Id: row.Id, Status: "sending", Attempts: row.Attempts}).Data(data).Update()
		if err != nil {
			return err
		}
		return pgmodel.RequireSingleRow(result, "notification.delivery_timed_out")
	})
	return true, err
}

// deliveryOutcome 把发送结果转成要写回投递记录的内容。机器人被限速时放回排队，不计入发送次数；确定没有发出的暂时性失败
// 放回排队，按间隔自动重试到这一轮用完；其他失败和「结果待确认」不再自动发送。
func deliveryOutcome(row entity.NotificationDelivery, status string, sendErr error) do.NotificationDelivery {
	if status == "sent" {
		return do.NotificationDelivery{Status: status, SentAt: gtime.Now(), Error: "", TextParams: i18n.ParamsJSON(nil)}
	}
	reason, temporary := deliveryFailureReason(status, sendErr)
	data := do.NotificationDelivery{Status: status}
	var botErr *botDeliveryError
	attempt := (row.Attempts-1)%notificationRoundAttempts + 1
	switch {
	case status == bot.StatusRetry && errors.As(sendErr, &botErr):
		data.Status, data.Attempts, data.ScheduledAt = "queued", row.Attempts-1, gtime.New(time.Now().Add(botErr.result.RetryAfter))
	case status == bot.StatusFailed && temporary && attempt < notificationRoundAttempts:
		data.Status, data.ScheduledAt = "queued", gtime.New(time.Now().Add(notificationRetryDelay<<(attempt-1)))
		reason = i18n.M(deliveryReasonRetryScheduled, i18n.Params{"attempt": attempt, "max": notificationRoundAttempts, "reason": reason})
	case status == bot.StatusFailed, status == bot.StatusCancelled:
	default:
		data.Status = "unknown"
	}
	data.Error, data.TextParams = reason.Key, i18n.ParamsJSON(reason.Params)
	return data
}

// deliveryFailureReason 返回没有送达的原因，以及是不是确定没有发出、过一会儿再发可能成功。没有编码的报错是程序内部或第三方的原文，
// 只记通用原因。
func deliveryFailureReason(status string, sendErr error) (i18n.Message, bool) {
	var botErr *botDeliveryError
	if errors.As(sendErr, &botErr) {
		return botErr.result.Reason, botErr.result.Temporary
	}
	if _, coded := inputerror.Message(sendErr); coded {
		return safelog.PublicMessage(sendErr, deliveryReasonLimit), notification.IsTemporaryDelivery(sendErr)
	}
	if status == bot.StatusFailed {
		return i18n.M(deliveryReasonChannelFailed), false
	}
	return i18n.M(deliveryReasonUnconfirmed), false
}

func sendNotificationDelivery(ctx context.Context, row entity.NotificationDelivery, config model.NotificationChannelInput, payload map[string]any) (string, error) {
	if isBotChannel(row.Channel) {
		return sendBotDelivery(ctx, row, gconv.Int64(payload["channelId"]), payload)
	}
	if row.Channel == "webhook" {
		var snapshot model.NotificationChannelInput
		if err := gconv.Scan(payload["webhook"], &snapshot); err != nil || snapshot.Channel != row.Channel {
			return "failed", gerror.New("通知渠道快照无效")
		}
		return notification.SendEvent(ctx, notificationchannel.EventWebhook(snapshot), fmt.Sprintf("notification-%d-%d", row.Id, row.Attempts), row.Title, gconv.String(payload["content"]))
	}
	receiver := gconv.String(payload["receiver"])
	if row.Channel == "email" {
		if err := notification.SendEmailWithConfig(ctx, smtpConfig(config), receiver, row.Title, gconv.String(payload["content"])); err != nil {
			return emailFailureStatus(err), err
		}
		return "sent", nil
	}
	input := model.SmsSendInput{TemplateId: gconv.Int64(payload["smsTemplateId"]), RequestId: smsservice.SystemSmsRequestID("notification", row.Id, int64(row.Attempts)), Phone: receiver, Variables: gconv.MapStrStr(payload["smsVariables"])}
	result, err := smsSvc.SendForNotification(ctx, &input, &config)
	if result != nil {
		if err != nil && result.Reason.Key != "" {
			err = inputerror.Internal(result.Reason.Key, result.Reason.Params)
		}
		if result.Temporary {
			err = notification.TemporaryDelivery(err)
		}
		switch result.Status {
		case "sent", "failed", "unknown":
			return result.Status, err
		}
	}
	// A missing SMS result may mean its final database write failed after provider acceptance.
	if err != nil {
		return "unknown", err
	}
	return "unknown", gerror.New("SMS outcome unavailable")
}

func nextNotificationDeliveryTx(ctx context.Context, tx gdb.TX, tenant string) (entity.NotificationDelivery, error) {
	var row entity.NotificationDelivery
	err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: tenant, Status: "queued"}).WhereLTE("scheduled_at", gtime.Now()).
		Fields("id,tenant_id,notice_id,user_id,user_name,title,channel,target_key,payload,status,attempts").Order("id").Limit(1).LockUpdateSkipLocked().Scan(&row)
	if pgmodel.IsNoRows(err) {
		err = nil
	}
	return row, err
}

var smsSvc = smsservice.New()

// deliveryContentUnreadable 判断渠道配置或投递内容是不是确定解不开（信封损坏、被篡改、换了绑定对象、算法不认识）：
// 这种重试也解不开。其余错误（没配主密钥、KMS 暂时连不上、本节点没有主密钥文件等）恢复后就能解开，不算。
func deliveryContentUnreadable(err error) bool {
	return errors.Is(err, envelope.ErrMalformed) || errors.Is(err, envelope.ErrUnsupported)
}
