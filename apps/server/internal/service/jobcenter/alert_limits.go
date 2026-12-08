package jobcenter

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/alertmail"
)

// maxTenantAlertRules 是单个租户未删除的告警规则上限（含停用的规则，它们随时可以重新启用）。
// 每条规则最多 20 个接收人、同一接收人冷却不少于 60 秒，规则数有界才能让一次失败产生的事件数有界；
// 100 条足够按任务逐个配置常用告警，覆盖面更大的需求应使用全局规则。
const maxTenantAlertRules = 100

// maxTenantPendingAlertEvents 是单个租户待投递告警事件（排队中、发送中、失败但还会重试）的上限。一次失败最多产生
// 100 条规则 × 20 个接收人 = 2000 条事件，上限够 5 次满额失败的积压；Webhook 和站内信没有发送额度，接收方持续不可用时
// 积压到上限就不再生成新事件，并记录告警日志。
const maxTenantPendingAlertEvents = 10000

// staleAlertEventAge 是告警事件从创建起最多等待投递的时间，与执行排队过期（queuedAttemptExpiry）相同。
// 超过后维护任务把还没发出的事件取消，随后按保留期清理，所属执行也能被回收。
const staleAlertEventAge = 24 * time.Hour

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
		return businessError("job.tenant_alert_rule_limit", i18n.Params{"max": maxTenantAlertRules})
	}
	return nil
}

// screenClaimedAlertEmailsTx 在领取事务内按 alertmail.ScreenTx 复核已领取的邮件事件（events 已按计划时间排序），
// 不再发送的事件取消并写明原因，日志只记录数量，不记录邮箱；返回仍需投递的事件。调用方须已持有 alertmail.LockTenantBudgetTx。
func screenClaimedAlertEmailsTx(ctx context.Context, tx gdb.TX, tenantID string, events []entity.JobAlertEvent, used int) ([]entity.JobAlertEvent, error) {
	candidates := make([]alertmail.Candidate, 0, len(events))
	for _, event := range events {
		if event.Channel != alertChannelEmail {
			continue
		}
		// 只有密文本身解不开才算接收人无效、取消事件；主密钥未配置、KMS 不可达时整批放弃，等恢复后再处理。
		receiver, decryptErr := envelope.DecryptText(ctx, tenantID, event.Id, PurposeAlertEventReceiver, event.Receiver)
		if decryptErr != nil && !payloadUndecryptable(decryptErr) {
			return nil, decryptErr
		}
		candidates = append(candidates, alertmail.Candidate{ID: event.Id, Receiver: receiver, Decrypted: decryptErr == nil})
	}
	screening, err := alertmail.ScreenTx(ctx, tx, tenantID, candidates, used)
	if err != nil {
		return nil, err
	}
	deliverable := make([]entity.JobAlertEvent, 0, len(events))
	for _, event := range events {
		if !screening.Skipped(event.Id) {
			deliverable = append(deliverable, event)
		}
	}
	if err = cancelClaimedAlertEventsTx(ctx, tx, tenantID, screening.Invalid, alertmail.ReceiverInvalidReason); err != nil {
		return nil, err
	}
	if err = cancelClaimedAlertEventsTx(ctx, tx, tenantID, screening.OverBudget, alertmail.BudgetExceededReason); err != nil {
		return nil, err
	}
	if len(screening.Invalid) > 0 {
		g.Log().Warningf(ctx, "任务中心告警邮件接收人已不是本租户启用用户的邮箱，已取消 tenant=%s events=%d", tenantID, len(screening.Invalid))
	}
	if len(screening.OverBudget) > 0 {
		g.Log().Warningf(ctx, "任务中心告警邮件超过租户每小时上限，已取消 tenant=%s limit=%d events=%d", tenantID, alertmail.MaxTenantEmailsPerHour, len(screening.OverBudget))
	}
	return deliverable, nil
}

// cancelClaimedAlertEventsTx 取消已领取的事件，reason 是取消原因的编码（alertmail.*Reason）。
func cancelClaimedAlertEventsTx(ctx context.Context, tx gdb.TX, tenantID string, idSet map[int64]struct{}, reason string) error {
	if len(idSet) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	_, err := tx.Model(dao.JobAlertEvent.Table()).Ctx(ctx).
		Where(do.JobAlertEvent{TenantId: tenantID, Status: alertStatusSending}).WhereIn("id", ids).
		Data(do.JobAlertEvent{Status: alertStatusCancelled, ErrorMessage: reason, TextParams: i18n.ParamsJSON(nil)}).Update()
	return err
}

// remainingAlertEventCapacityTx 返回租户还能新增的待投递告警事件数（见 maxTenantPendingAlertEvents）。计数最多扫描上限条数。
func remainingAlertEventCapacityTx(ctx context.Context, tx gdb.TX, tenantID string, maxAttempts int) (int, error) {
	pending, err := tx.Ctx(ctx).GetValue(`SELECT count(*) FROM (SELECT 1 FROM job_alert_event
		WHERE tenant_id=? AND deleted_at IS NULL AND (status IN ('queued','sending') OR (status='failed' AND retry_count < ?))
		LIMIT ?) pending`, tenantID, maxAttempts, maxTenantPendingAlertEvents)
	if err != nil {
		return 0, err
	}
	return maxTenantPendingAlertEvents - pending.Int(), nil
}
