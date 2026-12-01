package jobcenter

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/jobpayload"
	"vogo/internal/service/alertmail"
)

// maxTenantAlertRules 是单个租户未删除的告警规则上限（含停用的规则，它们随时可以重新启用）。
// 每条规则最多 20 个接收人、同一接收人冷却不少于 60 秒，规则数有界才能让一次失败产生的事件数有界；
// 100 条足够按任务逐个配置常用告警，覆盖面更大的需求应使用全局规则。
const maxTenantAlertRules = 100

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

// screenClaimedAlertEmailsTx 在领取事务内按 alertmail.ScreenTx 复核已领取的邮件事件（events 已按计划时间排序），
// 不再发送的事件取消并写明原因，日志只记录数量，不记录邮箱；返回仍需投递的事件。调用方须已持有 alertmail.LockTenantBudgetTx。
func screenClaimedAlertEmailsTx(ctx context.Context, tx gdb.TX, tenantID string, events []entity.JobAlertEvent, used int) ([]entity.JobAlertEvent, error) {
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return nil, err
	}
	candidates := make([]alertmail.Candidate, 0, len(events))
	for _, event := range events {
		if event.Channel != alertChannelEmail {
			continue
		}
		receiver, _, decryptErr := jobpayload.DecryptText(key, tenantID, event.Id, jobpayload.PurposeAlertEventReceiver, event.Receiver)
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
		Data(do.JobAlertEvent{Status: alertStatusCancelled, ErrorMessage: reason}).Update()
	return err
}
