package notification

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
)

// 系统提醒和任务告警与公告存在同一张表：公告管理只能查看和操作公告，系统消息只由收件人在自己的收件箱处理。
func TestNoticeManagementOnlyTouchesAnnouncementsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		title := fmt.Sprintf("系统提醒-%d", f.User)
		key := fmt.Sprintf("notice-source-%d", f.User)
		if err := Notice().RecordSystemInbox(ctx, consts.DefaultTenantId, "system", key, f.User, title, "仅收件人可见的内容"); err != nil {
			return err
		}
		value, err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: consts.DefaultTenantId, SourceKind: "system", SourceKey: key}).Fields("id").Value()
		if err != nil {
			return err
		}
		systemID := value.Int64()
		if systemID == 0 {
			return fmt.Errorf("system message fixture was not recorded")
		}

		list, err := Notice().List(ctx, &model.NoticeListInput{Page: 1, PageSize: 20, Title: title})
		if err != nil {
			return err
		}
		if list.Total != 0 || len(list.Items) != 0 {
			return fmt.Errorf("announcement list exposed a personal system message: total=%d", list.Total)
		}
		for name, run := range map[string]func() error{
			"edit": func() error {
				return Notice().Edit(ctx, &model.NoticeEditInput{Id: systemID, Title: "篡改后的标题", Content: "篡改", Type: 1, Status: 2, TargetType: "users", TargetIds: []int64{f.Actor}})
			},
			"status": func() error { return Notice().SetStatus(ctx, systemID, 2) },
			"delete": func() error { return Notice().Delete(ctx, []int64{systemID}) },
		} {
			if err := run(); err == nil || !strings.Contains(err.Error(), "公告不存在") {
				return fmt.Errorf("%s on a system message must answer 公告不存在, got %v", name, err)
			}
		}
		stored, err := dao.AdminNotice.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminNotice{TenantId: consts.DefaultTenantId, Id: systemID}).
			Fields("title,status,target_type,deleted_at").One()
		if err != nil {
			return err
		}
		if stored["title"].String() != title || stored["status"].Int() != 1 || stored["target_type"].String() != "users" || !stored["deleted_at"].IsNil() {
			return fmt.Errorf("rejected management operations changed the system message: %v", stored.Map())
		}

		recipientCtx := bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.User})
		inbox, err := Notice().InboxList(recipientCtx, model.NoticeInboxListInput{Page: 1, PageSize: 20, Keyword: title})
		if err != nil {
			return err
		}
		if inbox.Total != 1 || len(inbox.Items) != 1 || inbox.Items[0].NoticeId != systemID {
			return fmt.Errorf("the recipient must still see the system message, total=%d", inbox.Total)
		}
		if err := Notice().MarkInboxRead(recipientCtx, inbox.Items[0].Id); err != nil {
			return err
		}
		if err := Notice().DismissInboxItem(recipientCtx, inbox.Items[0].Id); err != nil {
			return err
		}

		announcement := fmt.Sprintf("公告-%d", f.User)
		if err := Notice().Edit(ctx, &model.NoticeEditInput{Title: announcement, Content: "公告正文", Type: 2, Status: 2, TargetType: "users", TargetIds: []int64{f.User}}); err != nil {
			return err
		}
		announcements, err := Notice().List(ctx, &model.NoticeListInput{Page: 1, PageSize: 20, Title: announcement})
		if err != nil {
			return err
		}
		if announcements.Total != 1 || len(announcements.Items) != 1 {
			return fmt.Errorf("announcements must stay manageable, total=%d", announcements.Total)
		}
		announcementID := announcements.Items[0].Id
		if err := Notice().SetStatus(ctx, announcementID, 1); err != nil {
			return err
		}
		return Notice().Delete(ctx, []int64{announcementID})
	})
}
