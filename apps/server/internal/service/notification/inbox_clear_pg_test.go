package notification

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	notificationinbox "vogo/internal/service/notification/inbox"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
)

// 清空收件箱只在账号上记清空时间：清空前的消息在列表、未读数里都不算，详情和批量已读按已移除的消息报错，单条、全部已读不改它们；
// 清空之后新到的消息照常显示、能标记已读；同租户的别的账号、别的租户里同一个账号编号的用户不受影响；清空时间只往后挪。
func TestInboxClearHidesOnlyEarlierMessagesPostgres(t *testing.T) {
	other := pgtest.NewTenant(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		userCtx := bizctx.WithValues(ctx, bizctx.Values{TenantID: tenant, UserID: f.User})
		before, err := recordInboxClearFixtures(ctx, tx, tenant, f.User, "before", 2)
		if err != nil {
			return err
		}
		if err := NewNoticeService().MarkInboxRead(userCtx, before[1]); err != nil {
			return err
		}
		actorItems, err := recordInboxClearFixtures(ctx, tx, tenant, f.Actor, "actor", 1)
		if err != nil {
			return err
		}
		otherItems, err := recordOtherTenantInboxFixture(ctx, tx, other, f)
		if err != nil {
			return err
		}
		if err := expectInbox(userCtx, 1, before[0], before[1]); err != nil {
			return fmt.Errorf("before clearing: %w", err)
		}

		updatedAt, err := userUpdatedAt(ctx, tx, f.User)
		if err != nil {
			return err
		}
		if err := NewNoticeService().ClearInbox(userCtx); err != nil {
			return err
		}
		if err := expectClearOnlyStampsAccount(ctx, tx, f.User, updatedAt); err != nil {
			return err
		}
		if err := expectInbox(userCtx, 0); err != nil {
			return fmt.Errorf("after clearing: %w", err)
		}
		if err := expectClearedMessageUntouchable(userCtx, tx, before[0]); err != nil {
			return err
		}

		after, err := recordInboxClearFixtures(ctx, tx, tenant, f.User, "after", 2)
		if err != nil {
			return err
		}
		if err := expectInbox(userCtx, 2, after...); err != nil {
			return fmt.Errorf("messages after clearing: %w", err)
		}
		if detail, err := NewNoticeService().InboxDetail(userCtx, after[0]); err != nil || detail.Id != after[0] {
			return fmt.Errorf("a message after clearing must open, got %v", err)
		}
		if err := NewNoticeService().MarkInboxReadBatch(userCtx, after[:1]); err != nil {
			return fmt.Errorf("a message after clearing must be markable: %w", err)
		}
		if err := NewNoticeService().MarkAllInboxRead(userCtx); err != nil {
			return err
		}
		if err := expectInbox(userCtx, 0, after...); err != nil {
			return fmt.Errorf("read all after clearing: %w", err)
		}
		if read, err := recipientRead(ctx, tx, before[0]); err != nil || read {
			return fmt.Errorf("read all must not touch a cleared message, read=%v err=%v", read, err)
		}

		actorCtx := bizctx.WithValues(ctx, bizctx.Values{TenantID: tenant, UserID: f.Actor})
		if err := expectInbox(actorCtx, 1, actorItems...); err != nil {
			return fmt.Errorf("another account in the tenant: %w", err)
		}
		if err := expectOtherTenantInbox(ctx, tx, other, f.User, otherItems); err != nil {
			return err
		}
		return expectClearNeverMovesBack(userCtx, tx, f.User)
	})
}

// recordInboxClearFixtures 给账号写 count 条系统站内信，返回收件记录编号（按写入顺序）。
func recordInboxClearFixtures(ctx context.Context, tx gdb.TX, tenant string, userID int64, label string, count int) ([]int64, error) {
	ids := make([]int64, 0, count)
	for index := range count {
		key := fmt.Sprintf("inbox-clear-%s-%d-%d", label, userID, index)
		text := notificationinbox.SystemText{TitleKey: "inbox.password_reset_title", ContentKey: "inbox.password_reset_content"}
		if err := NewNoticeService().RecordSystemInbox(ctx, tenant, "system", key, userID, text); err != nil {
			return nil, err
		}
		notice, err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: tenant, SourceKind: "system", SourceKey: key}).Value("id")
		if err != nil {
			return nil, err
		}
		recipient, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: tenant, NoticeId: notice.Int64(), UserId: userID}).Value("id")
		if err != nil {
			return nil, err
		}
		if recipient.Int64() == 0 {
			return nil, fmt.Errorf("inbox fixture %s was not recorded", key)
		}
		ids = append(ids, recipient.Int64())
	}
	return ids, nil
}

// recordOtherTenantInboxFixture 在别的租户里建一个和 f.User 同编号的账号并给它写一条站内信，之后切回默认租户。
func recordOtherTenantInboxFixture(ctx context.Context, tx gdb.TX, other string, f bizfixture.Fixture) ([]int64, error) {
	var ids []int64
	err := inTenantScope(ctx, tx, other, func() error {
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: f.User, TenantId: other, Username: f.Username, Password: "unusable-test-hash",
			RealName: "别的租户的同编号账号", Status: consts.StatusEnabled}).Insert(); err != nil {
			return err
		}
		var err error
		ids, err = recordInboxClearFixtures(ctx, tx, other, f.User, "other-tenant", 1)
		return err
	})
	return ids, err
}

// inTenantScope 把夹具事务切到 tenant 执行 fn，之后切回默认租户。
func inTenantScope(ctx context.Context, tx gdb.TX, tenant string, fn func() error) error {
	if err := tenancy.SetTenantScopeTx(ctx, tx, tenant); err != nil {
		return err
	}
	err := fn()
	if restoreErr := tenancy.SetTenantScopeTx(ctx, tx, consts.DefaultTenantId); restoreErr != nil && err == nil {
		err = restoreErr
	}
	return err
}

// expectInbox 检查收件箱列表正好是 items（新的在前）、未读数是 unread。
func expectInbox(ctx context.Context, unread int, items ...int64) error {
	inbox, err := NewNoticeService().InboxList(ctx, model.NoticeInboxListInput{Page: 1, PageSize: 20})
	if err != nil {
		return err
	}
	if inbox.Total != len(items) || len(inbox.Items) != len(items) || inbox.UnreadCount != unread {
		return fmt.Errorf("want %d items with %d unread, got total=%d items=%d unread=%d", len(items), unread, inbox.Total, len(inbox.Items), inbox.UnreadCount)
	}
	for index, item := range inbox.Items {
		if want := items[len(items)-1-index]; item.Id != want {
			return fmt.Errorf("item %d: want %d, got %d", index, want, item.Id)
		}
	}
	unreadOnly, err := NewNoticeService().InboxList(ctx, model.NoticeInboxListInput{Page: 1, PageSize: 20, UnreadOnly: true})
	if err != nil {
		return err
	}
	if unreadOnly.Total != unread {
		return fmt.Errorf("unread-only list: want %d, got %d", unread, unreadOnly.Total)
	}
	return nil
}

func userUpdatedAt(ctx context.Context, tx gdb.TX, userID int64) (*gtime.Time, error) {
	value, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: userID}).Value("updated_at")
	if err != nil {
		return nil, err
	}
	return value.GTime(), nil
}

// expectClearOnlyStampsAccount：清空记下了清空时间，没有逐条改收件记录，也不算修改账号。
func expectClearOnlyStampsAccount(ctx context.Context, tx gdb.TX, userID int64, updatedAt *gtime.Time) error {
	user, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: userID}).Fields("inbox_cleared_at, updated_at").One()
	if err != nil {
		return err
	}
	if user["inbox_cleared_at"].IsNil() || !user["updated_at"].GTime().Equal(updatedAt) {
		return fmt.Errorf("clearing must stamp the account without counting as an edit: %v", user.Map())
	}
	dismissed, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: consts.DefaultTenantId, UserId: userID}).WhereNotNull("dismissed_at").Count()
	if err != nil {
		return err
	}
	if dismissed != 0 {
		return fmt.Errorf("clearing must not rewrite inbox rows, %d were dismissed", dismissed)
	}
	return nil
}

// expectClearedMessageUntouchable：清空前的消息打不开、不能批量标记已读（和已移除的一样报错），单条标记已读不报错也不改它。
func expectClearedMessageUntouchable(ctx context.Context, tx gdb.TX, id int64) error {
	_, detailErr := NewNoticeService().InboxDetail(ctx, id)
	if err := bizfixture.ExpectClientError(detailErr, "notification.inbox_item_not_found"); err != nil {
		return fmt.Errorf("detail of a cleared message: %w", err)
	}
	if err := bizfixture.ExpectClientError(NewNoticeService().MarkInboxReadBatch(ctx, []int64{id}), "notification.inbox_items_invalid"); err != nil {
		return fmt.Errorf("batch read of a cleared message: %w", err)
	}
	if err := NewNoticeService().MarkInboxRead(ctx, id); err != nil {
		return err
	}
	if read, err := recipientRead(ctx, tx, id); err != nil || read {
		return fmt.Errorf("marking a cleared message read must not change it, read=%v err=%v", read, err)
	}
	return nil
}

func recipientRead(ctx context.Context, tx gdb.TX, id int64) (bool, error) {
	value, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: consts.DefaultTenantId, Id: id}).Value("is_read")
	if err != nil {
		return false, err
	}
	return value.Bool(), nil
}

// expectOtherTenantInbox：别的租户里同编号的账号照样看得到自己的消息。
func expectOtherTenantInbox(ctx context.Context, tx gdb.TX, other string, userID int64, items []int64) error {
	return inTenantScope(ctx, tx, other, func() error {
		if err := expectInbox(bizctx.WithValues(ctx, bizctx.Values{TenantID: other, UserID: userID}), 1, items...); err != nil {
			return fmt.Errorf("the same account id in another tenant: %w", err)
		}
		return nil
	})
}

// expectClearNeverMovesBack：已有的清空时间比现在晚时，再清空不把它改早。
func expectClearNeverMovesBack(ctx context.Context, tx gdb.TX, userID int64) error {
	later := gtime.New(time.Now().Add(time.Hour).Truncate(time.Second))
	users := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: userID})
	if _, err := users.Data(do.AdminUser{InboxClearedAt: later}).Update(); err != nil {
		return err
	}
	if err := NewNoticeService().ClearInbox(ctx); err != nil {
		return err
	}
	stored, err := inboxClearedAt(dao.AdminUser.Ctx(ctx).TX(tx), consts.DefaultTenantId, userID)
	if err != nil {
		return err
	}
	if stored == nil || !stored.Equal(later) {
		return fmt.Errorf("clearing moved a later clear time back: want %v, got %v", later, stored)
	}
	return nil
}
