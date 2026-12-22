package notification

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	notificationinbox "vogo/internal/service/notification/inbox"
	systemaccess "vogo/internal/service/system/access"
)

// noticeResendPlan 是一次补发要做的事。
type noticeResendPlan struct {
	added    []noticeDelivery         // 还没有投递记录，要新建的
	requeued map[int64]noticeDelivery // 失败或已取消，要重新排队的，键是投递编号
	stuck    []noticeDelivery         // 失败或已取消，但地址仍不可用，保持原样
	skipped  map[string]int           // 各渠道已发送、发送中、排队中和结果待确认的条数，一律不动
}

// sendable 是真正会发出去的投递。
func (p noticeResendPlan) sendable() []noticeDelivery {
	result := make([]noticeDelivery, 0, len(p.added)+len(p.requeued))
	for _, d := range p.added {
		if d.Problem == "" {
			result = append(result, d)
		}
	}
	for _, d := range p.requeued {
		result = append(result, d)
	}
	return result
}

// Resend 补发一条已启用且发布过的公告，返回会发出的条数。接收人按当前名单重新展开；给还没有记录的「接收人 × 渠道」新建投递，
// 失败和已取消的用当前正文和当前地址重新排队，其余记录不动，避免重复发送。
func (s *NoticeService) Resend(ctx context.Context, id int64) (int, error) {
	tenant := bizctx.TenantIDOrDefault(ctx)
	sent, users := 0, []int64(nil)
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var outbox *noticeOutbox
		var plan noticeResendPlan
		var err error
		if outbox, users, plan, err = planNoticeResendTx(ctx, tx, tenant, id); err != nil {
			return err
		}
		if sent = len(plan.sendable()); sent == 0 {
			return inputerror.Invalid("notification.resend_nothing")
		}
		if err := notificationinbox.ReplaceNoticeRecipients(ctx, tx, tenant, id, users); err != nil {
			return err
		}
		if err := outbox.insertTx(ctx, tx, plan.added); err != nil {
			return err
		}
		return outbox.requeueTx(ctx, tx, plan.requeued)
	})
	if err != nil {
		return 0, err
	}
	notifyNoticeRecipients(ctx, tenant, users)
	return sent, nil
}

// ResendPreview 返回补发会发给哪些渠道、各多少条，不写任何数据。
func (s *NoticeService) ResendPreview(ctx context.Context, id int64) (*model.NoticeSendPreview, error) {
	tenant := bizctx.TenantIDOrDefault(ctx)
	var preview *model.NoticeSendPreview
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		outbox, users, plan, err := planNoticeResendTx(ctx, tx, tenant, id)
		if err != nil {
			return err
		}
		preview = summarizeNoticeDeliveries(outbox.settings.Channels, append(append(plan.sendable(), unsendable(plan.added)...), plan.stuck...))
		preview.RecipientCount = len(users)
		for index := range preview.Channels {
			preview.Channels[index].SkippedCount = plan.skipped[preview.Channels[index].Channel]
		}
		return nil
	})
	return preview, err
}

func unsendable(deliveries []noticeDelivery) []noticeDelivery {
	result := make([]noticeDelivery, 0)
	for _, d := range deliveries {
		if d.Problem != "" {
			result = append(result, d)
		}
	}
	return result
}

// planNoticeResendTx 锁住公告，核对能不能补发，并把要发的地方和已有的投递记录逐条比对。
func planNoticeResendTx(ctx context.Context, tx gdb.TX, tenant string, id int64) (*noticeOutbox, []int64, noticeResendPlan, error) {
	var plan noticeResendPlan
	if err := systemaccess.RequireAccessCode(ctx, "system:notice:status", "notification.notice_status_forbidden"); err != nil {
		return nil, nil, plan, err
	}
	notice, err := lockNoticeTx(ctx, tx, tenant, id)
	if err != nil {
		return nil, nil, plan, err
	}
	if err := ensureNoticeResendable(notice); err != nil {
		return nil, nil, plan, err
	}
	outbox, err := newNoticeOutboxTx(ctx, tx, tenant, notice)
	if err != nil {
		return nil, nil, plan, err
	}
	if outbox == nil {
		return nil, nil, plan, inputerror.Invalid("notification.resend_no_channel")
	}
	users, err := noticeAudienceTx(ctx, tx, tenant, notice)
	if err != nil {
		return nil, nil, plan, err
	}
	deliveries, err := outbox.deliveriesTx(ctx, tx, users)
	if err != nil {
		return nil, nil, plan, err
	}
	var records []entity.NotificationDelivery
	if err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: tenant, NoticeId: id}).
		Fields("id,user_id,channel,target_key,status").Scan(&records); err != nil && !pgmodel.IsNoRows(err) {
		return nil, nil, plan, err
	}
	return outbox, users, compareNoticeDeliveries(deliveries, records), nil
}

// ensureNoticeResendable：只有启用中的、发布过的公告能补发。发布太久的公告，投递记录已经开始按保留期清理，
// 分不清谁收到过，补发会重复打扰，所以拒绝。
func ensureNoticeResendable(notice entity.AdminNotice) error {
	if notice.Status != noticeActive || notice.PublishedAt == nil {
		return inputerror.Invalid("notification.resend_published_only")
	}
	if notice.PublishedAt.Time.Before(time.Now().AddDate(0, 0, -deliveryRetentionDays)) {
		return inputerror.Invalid("notification.resend_expired", i18n.Params{"days": deliveryRetentionDays})
	}
	return nil
}

func compareNoticeDeliveries(deliveries []noticeDelivery, records []entity.NotificationDelivery) noticeResendPlan {
	existing := make(map[noticeDeliveryKey]entity.NotificationDelivery, len(records))
	for _, record := range records {
		existing[noticeDeliveryKey{record.Channel, record.UserId, record.TargetKey}] = record
	}
	plan := noticeResendPlan{requeued: map[int64]noticeDelivery{}, skipped: map[string]int{}}
	for _, d := range deliveries {
		record, found := existing[d.key()]
		switch {
		case !found:
			plan.added = append(plan.added, d)
		case record.Status != "failed" && record.Status != "cancelled":
			plan.skipped[d.Channel]++
		case d.Problem != "":
			plan.stuck = append(plan.stuck, d)
		default:
			plan.requeued[record.Id] = d
		}
	}
	return plan
}
