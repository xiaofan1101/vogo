package jobcenter

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/jobpayload"
)

const (
	// maxTenantAlertRules 是单个租户未删除的告警规则上限（含停用的规则，它们随时可以重新启用）。
	// 每条规则最多 20 个接收人、同一接收人冷却不少于 60 秒，规则数有界才能让一次失败产生的事件数有界；
	// 100 条足够按任务逐个配置常用告警，覆盖面更大的需求应使用全局规则。
	maxTenantAlertRules = 100
	// maxTenantAlertEmailsPerHour 是单个租户每小时经平台 SMTP 发出的告警邮件上限。一条规则对一个接收人在最短冷却下
	// 每小时最多 60 封，100 封留出少量余量；超出的邮件事件按 alertEmailBudgetExceededReason 取消并记录日志，
	// 不再发送，避免平台发件账户被单个租户用来刷信。
	maxTenantAlertEmailsPerHour = 100
	// alertEmailBudgetWindow 是统计租户邮件发送量的滑动窗口。
	alertEmailBudgetWindow = time.Hour

	alertEmailBudgetExceededReason  = "超过租户每小时告警邮件上限，已丢弃"
	alertEmailReceiverInvalidReason = "接收人已不是本租户启用用户的邮箱，已丢弃"
)

// ensureTenantAlertRuleCapacityTx 在多出一条有效告警规则（新建或回收站恢复）前检查租户规则数。
// 统计和写入按租户串行化；保存和恢复都在锁定关联任务行之后才取这把锁，两条路径的加锁顺序一致。
func ensureTenantAlertRuleCapacityTx(ctx context.Context, tx gdb.TX, tenantID string) error {
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", tenantID+":job-alert-rule-quota"); err != nil {
		return err
	}
	count, err := tx.Model(dao.JobAlertRule.Table()).Ctx(ctx).Where(do.JobAlertRule{TenantId: tenantID}).Count()
	if err != nil {
		return err
	}
	if count >= maxTenantAlertRules {
		return businessErrorf("租户告警规则已达上限 %d 条，请删除不再使用的规则或改用全局规则", maxTenantAlertRules)
	}
	return nil
}

// lockTenantAlertEmailBudgetTx 串行化同一租户的告警领取，使邮件发送量的“统计后领取”不会被多个投递进程并发突破。
// 只有领取事务取这把锁，领取事务只锁告警事件行，不会与任务执行的结算事务形成锁环。
func lockTenantAlertEmailBudgetTx(ctx context.Context, tx gdb.TX, tenantID string) error {
	_, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", tenantID+":job-alert-email-budget")
	return err
}

// countTenantAlertEmailsInWindowTx 统计租户在 alertEmailBudgetWindow 内已发出和正在发送的告警邮件。
// 投递成功时 scheduled_at 与 sent_at 一起写为发送时刻（updateAlertDeliveryState），按 scheduled_at 统计可走
// idx_job_alert_event_dispatch。
func countTenantAlertEmailsInWindowTx(ctx context.Context, tx gdb.TX, tenantID string, now time.Time) (int, error) {
	return tx.Model(dao.JobAlertEvent.Table()).Ctx(ctx).
		Where(do.JobAlertEvent{TenantId: tenantID, Channel: alertChannelEmail}).
		Where("((status=? AND scheduled_at >= ?) OR status=?)", alertStatusSent, gtime.New(now.Add(-alertEmailBudgetWindow)), alertStatusSending).
		Count()
}

// screenClaimedAlertEmailsTx 在领取事务内复核已领取的邮件事件（events 已按计划时间排序）：接收人必须仍是本租户启用用户的邮箱；
// 本窗口内已发送和正在发送的邮件（used）加上本批达到 maxTenantAlertEmailsPerHour 后，其余邮件事件不再发送。
// 不满足的事件取消并写明原因，日志只记录数量，不记录邮箱；返回仍需投递的事件。
func screenClaimedAlertEmailsTx(ctx context.Context, tx gdb.TX, tenantID string, events []entity.JobAlertEvent, used int) ([]entity.JobAlertEvent, error) {
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return nil, err
	}
	receivers := make(map[int64]string)
	for _, event := range events {
		if event.Channel != alertChannelEmail {
			continue
		}
		// 解密失败的事件留给投递按失败处理，与其他渠道一致。
		if receiver, _, decryptErr := jobpayload.DecryptText(key, tenantID, event.Id, jobpayload.PurposeAlertEventReceiver, event.Receiver); decryptErr == nil {
			receivers[event.Id] = receiver
		}
	}
	addresses := make([]string, 0, len(receivers))
	for _, receiver := range receivers {
		addresses = append(addresses, receiver)
	}
	enabled, err := enabledTenantUserEmailsTx(ctx, tx, tenantID, addresses)
	if err != nil {
		return nil, err
	}
	remaining := maxTenantAlertEmailsPerHour - used
	deliverable := make([]entity.JobAlertEvent, 0, len(events))
	invalid, overBudget := make([]int64, 0), make([]int64, 0)
	for _, event := range events {
		if event.Channel != alertChannelEmail {
			deliverable = append(deliverable, event)
			continue
		}
		if receiver, decrypted := receivers[event.Id]; decrypted {
			if _, ok := enabled[normalizeAlertEmail(receiver)]; !ok {
				invalid = append(invalid, event.Id)
				continue
			}
		}
		if remaining <= 0 {
			overBudget = append(overBudget, event.Id)
			continue
		}
		remaining--
		deliverable = append(deliverable, event)
	}
	if err = cancelClaimedAlertEventsTx(ctx, tx, tenantID, invalid, alertEmailReceiverInvalidReason); err != nil {
		return nil, err
	}
	if err = cancelClaimedAlertEventsTx(ctx, tx, tenantID, overBudget, alertEmailBudgetExceededReason); err != nil {
		return nil, err
	}
	if len(invalid) > 0 {
		g.Log().Warningf(ctx, "任务中心告警邮件接收人已不是本租户启用用户的邮箱，已取消 tenant=%s events=%d", tenantID, len(invalid))
	}
	if len(overBudget) > 0 {
		g.Log().Warningf(ctx, "任务中心告警邮件超过租户每小时上限，已取消 tenant=%s limit=%d events=%d", tenantID, maxTenantAlertEmailsPerHour, len(overBudget))
	}
	return deliverable, nil
}

func cancelClaimedAlertEventsTx(ctx context.Context, tx gdb.TX, tenantID string, ids []int64, reason string) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := tx.Model(dao.JobAlertEvent.Table()).Ctx(ctx).
		Where(do.JobAlertEvent{TenantId: tenantID, Status: alertStatusSending}).WhereIn("id", ids).
		Data(do.JobAlertEvent{Status: alertStatusCancelled, ErrorMessage: reason}).Update()
	return err
}
