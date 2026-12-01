package monitor

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/notification"
	"vogo/internal/security/jobpayload"
	"vogo/internal/security/safelog"
	"vogo/internal/service/alertmail"
	notificationservice "vogo/internal/service/notification"
	notificationreceiver "vogo/internal/service/notification/receiver"
	"vogo/internal/tenancy"
	"vogo/utility"
)

const (
	// monitorAlertDispatchConcurrency 是同时投递告警的租户数上限。每个租户在自己的 worker 内串行投递，
	// 一个不响应的接收地址最多占住一个 worker，其他租户照常投递；取值与任务中心告警投递一致。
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
)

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

// ProcessAlertDeliveries 投递启用租户到期的告警。最多 monitorAlertDispatchConcurrency 个租户同时投递，
// 每个租户一轮只在 monitorAlertTenantDispatchBudget 内开始新投递，一个租户的慢接收方拖不住其他租户。
func (s *sMonitor) ProcessAlertDeliveries(ctx context.Context) error {
	scopes, err := tenancy.Service().ListTenantScopes(ctx, true)
	if err != nil {
		return err
	}
	tenantIds := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		tenantIds = append(tenantIds, scope.Id)
	}
	return runMonitorTenantsConcurrently(tenantIds, monitorAlertDispatchConcurrency, func(tenantId string) error {
		return processTenantAlertDeliveries(ctx, tenantId, time.Now().Add(monitorAlertTenantDispatchBudget), deliverMonitorAlert)
	})
}

// runMonitorTenantsConcurrently 最多同时处理 concurrency 个租户，等全部结束后汇总错误。
// 每个租户在自己的 goroutine 里运行，panic 在这里恢复成该租户的错误：定时任务执行器的 recover 管不到这些 goroutine。
func runMonitorTenantsConcurrently(tenantIds []string, concurrency int, fn func(string) error) error {
	concurrency = max(1, min(concurrency, len(tenantIds)))
	failures := make([]error, len(tenantIds))
	slots := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for index, tenantId := range tenantIds {
		slots <- struct{}{}
		wg.Add(1)
		go func(index int, tenantId string) {
			defer func() {
				if recovered := recover(); recovered != nil {
					failures[index] = fmt.Errorf("投递租户 %s 的告警时发生 panic: %v", tenantId, recovered)
				}
				<-slots
				wg.Done()
			}()
			if err := fn(tenantId); err != nil {
				failures[index] = fmt.Errorf("投递租户 %s 的告警失败: %w", tenantId, err)
			}
		}(index, tenantId)
	}
	wg.Wait()
	return errors.Join(failures...)
}

type monitorAlertDeliverer func(context.Context, entity.MonitorAlertDelivery) error

// processTenantAlertDeliveries 串行投递一个租户已领取的投递；到达 deadline 后不再开始新的投递，剩余的放回队列由下一轮继续。
func processTenantAlertDeliveries(ctx context.Context, tenantId string, deadline time.Time, deliver monitorAlertDeliverer) error {
	deliveries, err := claimMonitorAlertDeliveries(ctx, tenantId)
	if err != nil {
		return err
	}
	var errs []error
	for index, delivery := range deliveries {
		if !time.Now().Before(deadline) {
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
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		// 进程在发送途中退出时投递会停在 sending；超时的按失败处理、按重试次数重新排队。测试邮件没有重试，直接取消。
		if _, err := tx.ExecContext(ctx, `UPDATE monitor_alert_delivery
			SET status=CASE WHEN incident_id=$3 THEN 'cancelled' ELSE 'failed' END,
				retry_count=CASE WHEN incident_id=$3 THEN retry_count ELSE retry_count+1 END,
				error=CASE WHEN incident_id=$3 THEN '测试邮件发送超时，结果未知' ELSE '发送超时，已重新排队' END, updated_at=NOW()
			WHERE tenant_id=$1 AND status='sending' AND updated_at < $2`,
			tenantId, time.Now().Add(-monitorAlertSendingTimeout), monitorAlertTestIncidentID); err != nil {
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
				AND retry_count < $2 AND incident_id <> $3 ORDER BY scheduled_at,id FOR UPDATE SKIP LOCKED LIMIT $4)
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

// screenMonitorAlertEmailsTx 按 alertmail.ScreenTx 复核已领取的邮件，不再发送的取消并写明原因；日志只记数量，不记邮箱。
func screenMonitorAlertEmailsTx(ctx context.Context, tx gdb.TX, tenantId string, deliveries []entity.MonitorAlertDelivery, used int) ([]entity.MonitorAlertDelivery, error) {
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return nil, err
	}
	candidates := make([]alertmail.Candidate, 0, len(deliveries))
	for _, delivery := range deliveries {
		if delivery.Channel != "email" {
			continue
		}
		receiver, _, decryptErr := jobpayload.DecryptText(key, tenantId, delivery.Id, jobpayload.PurposeMonitorAlertDeliveryReceiver, delivery.ReceiverCiphertext)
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
		Data(do.MonitorAlertDelivery{Status: "cancelled", Error: reason}).Update()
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
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.MonitorAlertDelivery.Ctx(ctx).TX(tx).Where(do.MonitorAlertDelivery{TenantId: tenantId, Status: "sending"}).WhereIn("id", ids).
			Data(do.MonitorAlertDelivery{Status: "queued"}).Update()
		return err
	})
}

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

// reserveMonitorTestEmail 在租户发信额度锁内复核测试邮件的接收人和本小时额度，并登记一条“发送中”的投递（计入额度），
// 返回登记的 ID。发送在事务外进行，结束后由 finishMonitorTestEmail 改为已发送或已取消。
func reserveMonitorTestEmail(ctx context.Context, tenantId, receiver string) (int64, error) {
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return 0, err
	}
	deliveryId := utility.GenID()
	ciphertext, err := jobpayload.EncryptText(key, tenantId, deliveryId, jobpayload.PurposeMonitorAlertDeliveryReceiver, receiver)
	if err != nil {
		return 0, err
	}
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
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
			return monitorAlertInputError(fmt.Sprintf("本租户本小时的告警邮件已达上限 %d 封，请稍后再试", alertmail.MaxTenantEmailsPerHour))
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
	data := do.MonitorAlertDelivery{Status: "sent", SentAt: gtime.Now(), Error: ""}
	if sendErr != nil {
		data = do.MonitorAlertDelivery{Status: "cancelled", Error: sanitizeMonitorDeliveryError(sendErr)}
	}
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.MonitorAlertDelivery.Ctx(ctx).TX(tx).Where(do.MonitorAlertDelivery{Id: deliveryId, TenantId: tenantId, Status: "sending"}).Data(data).Update()
		return err
	})
}

// sanitizeMonitorDeliveryError 是写入投递记录、展示给前端的错误。外部接收方返回的多行或过长内容可能夹带对方的响应正文，
// 只展示通用文案；其余按 safelog.PublicError 去掉堆栈、SQL 和凭据。
func sanitizeMonitorDeliveryError(err error) string {
	if err == nil {
		return ""
	}
	if raw := strings.TrimSpace(err.Error()); raw == "" || len(raw) > 255 || strings.ContainsAny(raw, "\r\n") {
		return "告警发送失败"
	}
	return safelog.PublicError(err, 255)
}
