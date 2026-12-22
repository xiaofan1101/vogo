package notification

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	notificationinbox "vogo/internal/service/notification/inbox"
)

// lockNoticeTx 锁住并读出本租户的一条公告；系统提醒、任务告警按「公告不存在」处理。
func lockNoticeTx(ctx context.Context, tx gdb.TX, tenant string, id int64) (entity.AdminNotice, error) {
	var notice entity.AdminNotice
	err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: tenant, Id: id, SourceKind: noticeSourceAnnouncement}).
		Fields("id,title,content,status,target_type,target_ids,delivery_settings,published_at").LockUpdate().Scan(&notice)
	if err != nil && !pgmodel.IsNoRows(err) {
		return notice, err
	}
	if notice.Id == 0 {
		return notice, noticeNotFoundError()
	}
	return notice, nil
}

// publishNoticeTx 发布一条已启用的公告：按接收范围同步收件人，首次发布时写好外部渠道的投递队列，返回全部接收人。
// 发布过的公告再保存、重新启用时只同步收件人，不重复群发。
func publishNoticeTx(ctx context.Context, tx gdb.TX, tenant string, id int64) ([]int64, error) {
	notice, err := lockNoticeTx(ctx, tx, tenant, id)
	if err != nil {
		return nil, err
	}
	users, err := noticeAudienceTx(ctx, tx, tenant, notice)
	if err != nil {
		return nil, err
	}
	if err := notificationinbox.ReplaceNoticeRecipients(ctx, tx, tenant, id, users); err != nil {
		return nil, err
	}
	if notice.PublishedAt != nil {
		return users, nil
	}
	// 发布时间在写投递之前取：投递记录都不早于它，补发时按它判断记录有没有开始过期清理。
	publishedAt := gtime.Now()
	if err := enqueueNoticeDeliveriesTx(ctx, tx, tenant, notice, users); err != nil {
		return nil, err
	}
	return users, pgmodel.RequireOne(dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{Id: id, TenantId: tenant}).
		Data(do.AdminNotice{PublishedAt: publishedAt}).Update())
}

// noticeAudienceTx 把公告的接收范围展开成此刻启用的账号。首次发布时，指定的账号有失效的、所选部门或角色下没有人的都拒绝，
// 让发布人重新选；发布过的不拦：有人离职、部门撤掉以后也要能改错字、重新启用。
func noticeAudienceTx(ctx context.Context, tx gdb.TX, tenant string, notice entity.AdminNotice) ([]int64, error) {
	targetIds := notificationinbox.Int64sFromJSON(notice.TargetIds)
	users, err := notificationinbox.ResolveNoticeUsers(ctx, tx, tenant, notice.TargetType, targetIds)
	if err != nil || notice.PublishedAt != nil {
		return users, err
	}
	if notice.TargetType == notificationinbox.TargetUsers && len(users) != len(targetIds) {
		return nil, inputerror.Invalid("notification.recipient_unavailable")
	}
	if len(users) == 0 {
		return nil, inputerror.Invalid("notification.recipients_empty")
	}
	return users, nil
}

// enqueueNoticeDeliveriesTx 首次发布时给每个外部渠道的每个目的地写一条投递，与收件记录同一事务。
// 目的地在发布时固定：以后改了渠道配置，排队中的不会改发到别处。
func enqueueNoticeDeliveriesTx(ctx context.Context, tx gdb.TX, tenant string, notice entity.AdminNotice, users []int64) error {
	outbox, err := newNoticeOutboxTx(ctx, tx, tenant, notice)
	if err != nil || outbox == nil {
		return err
	}
	deliveries, err := outbox.deliveriesTx(ctx, tx, users)
	if err != nil {
		return err
	}
	return outbox.insertTx(ctx, tx, deliveries)
}

// notifyNoticeRecipients 在请求事务提交后提醒在线的接收人刷新收件箱：提交前推送，页面立刻查询会看不到这条公告，
// 事务回滚时还会误报。
func notifyNoticeRecipients(ctx context.Context, tenant string, users []int64) {
	if len(users) == 0 {
		return
	}
	tenancy.AfterCommit(ctx, func(context.Context) { inboxNoticeHub.publish(tenant, users) })
}
