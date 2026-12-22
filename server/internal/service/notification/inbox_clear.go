package notification

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model/do"
)

// 清空收件箱只在账号上记一个清空时间（admin_user.inbox_cleared_at），不逐条改收件记录：逐条写 dismissed_at 的耗时和条数成正比，
// 一个账号 9 万多条时要 0.6 秒，几乎都花在写新版本、维护索引上。收件箱的列表、未读数、详情和标记已读都只认消息时间晚于清空时间的
// 收件记录，清空前的记录对这个账号就和单条移除（dismissed_at）的一样；它们不回头补写 dismissed_at（收件记录没有保留期清理，补写只是把
// 同样的写入挪到后台，读的时候照样要按清空时间过滤）。
//
// 消息时间用收件箱排序的 COALESCE(n.published_at, n.created_at)，也是 idx_admin_notice_inbox 的排序列。所以清空之后才发给这个账号、
// 消息时间却在清空之前的消息（如清空后才把这个账号加进一条旧公告的接收人）也算已清空。

// ClearInbox 清空当前账号的收件箱：把账号的清空时间记成现在，不改收件记录。清空时间只往后挪：已有的更晚（几台实例的时钟有偏差）时
// 不改。Unscoped 免得自动刷新修改时间，清空收件箱不算修改账号。
func (s *NoticeService) ClearInbox(ctx context.Context) error {
	columns := dao.AdminUser.Columns()
	now := gtime.Now()
	_, err := dao.AdminUser.Ctx(ctx).Unscoped().
		Where(do.AdminUser{TenantId: bizctx.TenantIDOrDefault(ctx), Id: bizctx.UserID(ctx)}).
		Where("("+columns.InboxClearedAt+" IS NULL OR "+columns.InboxClearedAt+" < ?)", now).
		Data(do.AdminUser{InboxClearedAt: now}).
		Update()
	return err
}

// inboxClearedAt 读账号最近一次清空收件箱的时间，没清空过时返回 nil。users 是 dao.AdminUser 的查询，在事务里调用时先绑定 tx。
func inboxClearedAt(users *gdb.Model, tenantId string, userId int64) (*gtime.Time, error) {
	value, err := users.Where(do.AdminUser{TenantId: tenantId, Id: userId}).Value(dao.AdminUser.Columns().InboxClearedAt)
	if err != nil || value.IsEmpty() {
		return nil, err
	}
	return value.GTime(), nil
}

// currentInboxClearedAt 是当前账号的清空时间，用请求的事务。
func currentInboxClearedAt(ctx context.Context) (*gtime.Time, error) {
	return inboxClearedAt(dao.AdminUser.Ctx(ctx), bizctx.TenantIDOrDefault(ctx), bizctx.UserID(ctx))
}

// whereNoticeAfterInboxClear 给连了 admin_notice n 的收件箱查询加上「消息时间晚于清空时间」；clearedAt 为 nil（没清空过）时不加。
func whereNoticeAfterInboxClear(query *gdb.Model, clearedAt *gtime.Time) *gdb.Model {
	if clearedAt == nil {
		return query
	}
	return query.Where("COALESCE(n.published_at, n.created_at) > ?", clearedAt)
}

// whereRecipientAfterInboxClear 同 whereNoticeAfterInboxClear，用在不连表、不起别名的 admin_notice_recipient 语句（标记已读）上。
func whereRecipientAfterInboxClear(query *gdb.Model, clearedAt *gtime.Time) *gdb.Model {
	if clearedAt == nil {
		return query
	}
	return query.Where("EXISTS (SELECT 1 FROM admin_notice n WHERE n.tenant_id = admin_notice_recipient.tenant_id"+
		" AND n.id = admin_notice_recipient.notice_id AND COALESCE(n.published_at, n.created_at) > ?)", clearedAt)
}
